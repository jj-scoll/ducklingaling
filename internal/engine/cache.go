package engine

import (
	"fmt"
	"runtime"
	"sync"
	"time"
)

// CacheQuietPeriod is how long a table must be write-free before it's eligible for caching
const CacheQuietPeriod = 15 * time.Second

// MaxCacheableTableSize is the maximum size of a single table that can be cached
// Tables larger than this are skipped to avoid OOM errors during cache population
const MaxCacheableTableSize = 1 * 1024 * 1024 * 1024 // 1 GiB

// Cache represents a temp table cache for read performance
// Cache tables are stored in a persistent DuckDB database file (cache.db)
// to survive restarts and reduce memory pressure
type Cache struct {
	engine     *Engine
	tables     map[string]*CachedTable
	lastWrite  map[string]time.Time // Track last write time per table
	mu         sync.RWMutex         // Protects tables map and memory counters
	tableLocks sync.Map             // Per-table locks for fine-grained locking (map[string]*sync.Mutex)
	maxMemory  int64
	usedMemory int64
	dbPath     string // Path to cache database file
	schemaName string // Schema name for cache tables (e.g., "cache.main")

	// Async eviction support
	evictChan chan struct{}  // Channel to trigger async eviction
	stopChan  chan struct{}  // Channel to signal shutdown
	wg        sync.WaitGroup // Wait group for background goroutines
}

// CachedTable represents a cached table in DuckDB temp storage
type CachedTable struct {
	Name       string
	TempName   string
	SnapshotID int64
	RowCount   int64
	SizeBytes  int64
	LastAccess time.Time
}

// NewCache creates a new Cache instance with a persistent database file
func NewCache(engine *Engine, maxMemory int64, dbPath string) *Cache {
	fmt.Printf("[CACHE] Initializing persistent cache: path=%s maxMemory=%s quietPeriod=%v\n",
		dbPath, formatBytes(maxMemory), CacheQuietPeriod)

	cache := &Cache{
		engine:     engine,
		tables:     make(map[string]*CachedTable),
		lastWrite:  make(map[string]time.Time),
		maxMemory:  maxMemory,
		usedMemory: 0,
		dbPath:     dbPath,
		schemaName: "cache.main",
		evictChan:  make(chan struct{}, 100), // Buffered channel to avoid blocking
		stopChan:   make(chan struct{}),
	}

	// Attach the cache database file
	if err := cache.attachDatabase(); err != nil {
		fmt.Printf("[CACHE] Warning: failed to attach cache database, using memory: %v\n", err)
		cache.schemaName = "memory.main" // Fallback to in-memory
	}

	// Start background eviction worker
	cache.wg.Add(1)
	go cache.evictionWorker()
	fmt.Printf("[CACHE] Started background eviction worker\n")

	return cache
}

// attachDatabase attaches the cache database file to DuckDB
func (c *Cache) attachDatabase() error {
	// First, try to detach if already attached (from previous run)
	c.engine.db.Exec("DETACH DATABASE IF EXISTS cache")

	// Attach the cache database file
	attachSQL := fmt.Sprintf("ATTACH DATABASE '%s' AS cache", c.dbPath)
	if _, err := c.engine.db.Exec(attachSQL); err != nil {
		return fmt.Errorf("failed to attach cache database: %w", err)
	}

	fmt.Printf("[CACHE] Attached persistent cache database: %s\n", c.dbPath)

	// Configure performance settings for cache operations
	// These help speed up bulk inserts during warmup
	c.engine.db.Exec("SET preserve_insertion_order = false") // Faster bulk inserts
	c.engine.db.Exec("SET checkpoint_threshold = '1GB'")     // Less frequent checkpoints during bulk ops

	// Load existing cache tables from previous runs
	// This restores cache metadata so we can reuse cached data across restarts
	if err := c.loadExistingTables(); err != nil {
		fmt.Printf("[CACHE] Warning: failed to load existing tables: %v\n", err)
	}

	return nil
}

// loadExistingTables loads metadata for any existing cache tables from the database
// This allows the cache to survive restarts
func (c *Cache) loadExistingTables() error {
	// List all tables in the cache database with their row counts
	rows, err := c.engine.db.Query(`
		SELECT table_name
		FROM duckdb_tables()
		WHERE database_name = 'cache' AND schema_name = 'main'
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	loadedCount := 0
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			continue
		}

		// Extract original table name from cache table name (temp_tablename_timestamp)
		originalName := c.extractOriginalTableName(tableName)
		if originalName == "" {
			continue
		}

		// Get table stats
		qualifiedName := c.schemaName + "." + tableName
		rowCount, sizeBytes, err := c.getTableStats(qualifiedName)
		if err != nil {
			fmt.Printf("[CACHE] Warning: failed to get stats for %s: %v\n", tableName, err)
			continue
		}

		// Add to in-memory cache metadata
		c.tables[originalName] = &CachedTable{
			Name:       originalName,
			TempName:   qualifiedName,
			SnapshotID: 0, // Will be validated on first access
			RowCount:   rowCount,
			SizeBytes:  sizeBytes,
			LastAccess: time.Now(),
		}
		c.usedMemory += sizeBytes
		loadedCount++

		fmt.Printf("[CACHE] Loaded existing cache table: %s -> %s (rows=%d, size=%s)\n",
			originalName, qualifiedName, rowCount, formatBytes(sizeBytes))
	}

	if loadedCount > 0 {
		fmt.Printf("[CACHE] Restored %d cached tables from %s (total=%s)\n",
			loadedCount, c.dbPath, formatBytes(c.usedMemory))
	}

	return nil
}

// extractOriginalTableName extracts the original table name from a cache table name
// Cache tables are named: temp_{originalname}_{timestamp}
func (c *Cache) extractOriginalTableName(cacheName string) string {
	// Pattern: temp_tablename_20060102150405
	if len(cacheName) < 20 { // temp_ + at least 1 char + _ + 14 digit timestamp
		return ""
	}
	if cacheName[:5] != "temp_" {
		return ""
	}
	// Find the last underscore (before timestamp)
	lastUnderscore := -1
	for i := len(cacheName) - 1; i >= 5; i-- {
		if cacheName[i] == '_' {
			lastUnderscore = i
			break
		}
	}
	if lastUnderscore <= 5 {
		return ""
	}
	return cacheName[5:lastUnderscore]
}

// getTableLock returns the lock for a specific table, creating one if needed
func (c *Cache) getTableLock(tableName string) *sync.Mutex {
	lock, _ := c.tableLocks.LoadOrStore(tableName, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// estimateTableSize estimates the size of a lake table before caching
// Uses Parquet metadata for fast estimation without reading all data
func (c *Cache) estimateTableSize(tableName string) (int64, error) {
	// Use DuckDB's parquet_metadata or table stats to estimate size
	// First try to get row count from the lake table
	var rowCount int64
	err := c.engine.db.QueryRow("SELECT COUNT(*) FROM lake." + tableName).Scan(&rowCount)
	if err != nil {
		return 0, fmt.Errorf("failed to get row count: %w", err)
	}

	// If table is empty, no need to cache
	if rowCount == 0 {
		return 0, nil
	}

	// Estimate size based on row count
	// DuckDB doesn't have a simple way to estimate row size without reading data
	// Use conservative estimate: 100 bytes per row for small tables, 500 for larger ones
	var avgRowSize int64 = 100
	if rowCount > 10000 {
		avgRowSize = 500 // Larger tables tend to have more columns/data
	}
	estimatedSize := rowCount * avgRowSize

	fmt.Printf("[CACHE] Size estimate for %s: rows=%d avg_row=%dB estimated=%s\n",
		tableName, rowCount, avgRowSize, formatBytes(estimatedSize))

	return estimatedSize, nil
}

// formatBytes converts bytes to human-readable format
func formatBytes(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2fGB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.2fMB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.2fKB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}

// Get retrieves a cached table if it exists and is valid
// Validates against current snapshot ID to ensure cache consistency
func (c *Cache) Get(tableName string) (tempTableName string, hit bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cached, exists := c.tables[tableName]
	if !exists {
		fmt.Printf("[CACHE] MISS table=%q reason=not_cached entries=%d used=%s/%s\n",
			tableName, len(c.tables), formatBytes(c.usedMemory), formatBytes(c.maxMemory))
		return "", false
	}

	// Validate snapshot - compare cached snapshot with current catalog snapshot
	currentSnapshotID := c.getCurrentSnapshotID()
	if cached.SnapshotID != currentSnapshotID {
		// Cache is stale - snapshot has changed
		fmt.Printf("[CACHE] MISS table=%q reason=stale_snapshot cached_snapshot=%d current_snapshot=%d\n",
			tableName, cached.SnapshotID, currentSnapshotID)
		return "", false
	}

	// Update last access time
	cached.LastAccess = time.Now()
	fmt.Printf("[CACHE] HIT table=%q temp=%q rows=%d size=%s age=%s\n",
		tableName, cached.TempName, cached.RowCount, formatBytes(cached.SizeBytes),
		time.Since(cached.LastAccess).Round(time.Millisecond))
	return cached.TempName, true
}

// getCurrentSnapshotID retrieves the current snapshot ID from the catalog
// For now, we use a simple approach - this will be enhanced when snapshot tracking is implemented
func (c *Cache) getCurrentSnapshotID() int64 {
	// TODO: Query DuckLake snapshot table when snapshot.go is implemented
	// For now, return a placeholder that will be replaced with actual snapshot tracking
	if c.engine.catalog != nil {
		// Parse snapshot ID from catalog (currently stored as string)
		// This is a temporary implementation until proper snapshot tracking is added
		return 0 // Default snapshot
	}
	return 0
}

// Put populates a temp table from the Parquet-backed lake table
// Creates a temp table and loads data from the lake schema
// Uses per-table locking to avoid blocking unrelated operations
func (c *Cache) Put(tableName string, snapshotID int64) error {
	// Get per-table lock first (fine-grained, won't block other tables)
	tableLock := c.getTableLock(tableName)
	tableLock.Lock()
	defer tableLock.Unlock()

	fmt.Printf("[CACHE] PUT starting table=%q snapshot=%d\n", tableName, snapshotID)

	// Quick check with read lock if already cached
	c.mu.RLock()
	if existing, exists := c.tables[tableName]; exists {
		c.mu.RUnlock()
		fmt.Printf("[CACHE] PUT skipped table=%q reason=already_cached temp=%q\n",
			tableName, existing.TempName)
		return nil // Already cached
	}
	c.mu.RUnlock()

	// Check table size before attempting to cache (avoid OOM on huge tables)
	estimatedSize, err := c.estimateTableSize(tableName)
	if err != nil {
		fmt.Printf("[CACHE] PUT skipped table=%q reason=size_check_failed error=%v\n", tableName, err)
		return nil // Don't fail, just skip caching
	}
	if estimatedSize > MaxCacheableTableSize {
		fmt.Printf("[CACHE] PUT skipped table=%q reason=too_large estimated_size=%s max=%s\n",
			tableName, formatBytes(estimatedSize), formatBytes(MaxCacheableTableSize))
		return nil // Skip caching large tables
	}

	// Generate unique temp table name
	tempTableName := c.generateTempTableName(tableName)
	fmt.Printf("[CACHE] PUT creating cache table=%q from lake.%s (estimated_size=%s)\n",
		tempTableName, tableName, formatBytes(estimatedSize))

	// Create cache table in the persistent cache database
	// This is the expensive operation - runs WITHOUT holding the global lock
	startTime := time.Now()
	qualifiedName := c.schemaName + "." + tempTableName
	sql := "CREATE TABLE " + qualifiedName + " AS SELECT * FROM lake." + tableName
	fmt.Printf("[CACHE] PUT executing SQL: %s\n", sql)
	if _, err := c.engine.db.Exec(sql); err != nil {
		fmt.Printf("[CACHE] PUT failed table=%q error=%v\n", tableName, err)
		return err
	}
	fmt.Printf("[CACHE] PUT cache table created successfully: %s\n", qualifiedName)

	// Verify the cache table exists
	verifySQL := "SELECT COUNT(*) FROM " + qualifiedName
	var count int64
	if err := c.engine.db.QueryRow(verifySQL).Scan(&count); err != nil {
		fmt.Printf("[CACHE] PUT verification failed table=%q error=%v\n", qualifiedName, err)
		return err
	}
	fmt.Printf("[CACHE] PUT verified cache table %s has %d rows\n", qualifiedName, count)
	loadDuration := time.Since(startTime)

	// Query table statistics (use qualified name)
	rowCount, sizeBytes, err := c.getTableStats(qualifiedName)
	if err != nil {
		fmt.Printf("[CACHE] PUT stats failed table=%q error=%v (cleaning up)\n", tableName, err)
		// Clean up cache table on error
		c.engine.db.Exec("DROP TABLE IF EXISTS " + qualifiedName)
		return err
	}

	// Now take global lock briefly to update metadata
	c.mu.Lock()

	// Double-check another goroutine didn't cache this while we were working
	if existing, exists := c.tables[tableName]; exists {
		c.mu.Unlock()
		// Clean up our duplicate
		c.engine.db.Exec("DROP TABLE IF EXISTS " + qualifiedName)
		fmt.Printf("[CACHE] PUT skipped table=%q reason=race_condition temp=%q\n",
			tableName, existing.TempName)
		return nil
	}

	// Check if adding this table would exceed capacity
	// If we're over 100% (hard limit), do synchronous eviction to make space
	// Otherwise, if we're over 90% (high-water mark), trigger async eviction
	highWaterMark := int64(float64(c.maxMemory) * 0.90)
	evictionCount := 0

	if c.usedMemory+sizeBytes > c.maxMemory {
		// Over hard limit - must evict synchronously before adding
		fmt.Printf("[CACHE] PUT over capacity, evicting synchronously: need=%s current=%s max=%s\n",
			formatBytes(sizeBytes), formatBytes(c.usedMemory), formatBytes(c.maxMemory))
		for c.usedMemory+sizeBytes > c.maxMemory && len(c.tables) > 0 {
			c.evictLRU()
			evictionCount++
		}
	}

	// Add to cache - store the fully qualified name
	c.tables[tableName] = &CachedTable{
		Name:       tableName,
		TempName:   qualifiedName, // Store memory.main.temp_xxx
		SnapshotID: snapshotID,
		RowCount:   rowCount,
		SizeBytes:  sizeBytes,
		LastAccess: time.Now(),
	}

	c.usedMemory += sizeBytes

	// After adding, check if we've crossed the high-water mark (90%)
	// If so, trigger async background eviction
	if c.usedMemory > highWaterMark {
		select {
		case c.evictChan <- struct{}{}:
			fmt.Printf("[CACHE] PUT triggered async eviction: used=%s/%s (%.1f%%)\n",
				formatBytes(c.usedMemory), formatBytes(c.maxMemory),
				float64(c.usedMemory)/float64(c.maxMemory)*100)
		default:
			// Channel is full, eviction already pending
		}
	}

	c.mu.Unlock()

	fmt.Printf("[CACHE] PUT complete table=%q temp=%q rows=%d size=%s load_time=%s evictions=%d used=%s/%s entries=%d\n",
		tableName, tempTableName, rowCount, formatBytes(sizeBytes), loadDuration.Round(time.Millisecond),
		evictionCount, formatBytes(c.usedMemory), formatBytes(c.maxMemory), len(c.tables))

	return nil
}

// generateTempTableName creates a unique temp table name
func (c *Cache) generateTempTableName(tableName string) string {
	// Simple implementation: temp_{tablename}_{timestamp}
	return "temp_" + tableName + "_" + time.Now().Format("20060102150405")
}

// getTableStats queries row count and estimated size for a table
func (c *Cache) getTableStats(tableName string) (rowCount int64, sizeBytes int64, err error) {
	// Query row count
	var count int64
	err = c.engine.db.QueryRow("SELECT COUNT(*) FROM " + tableName).Scan(&count)
	if err != nil {
		return 0, 0, err
	}

	// Query actual storage size using DuckDB's pragma_storage_info
	// This returns the number of blocks used multiplied by block size for accurate sizing
	// See: https://duckdb.org/docs/stable/configuration/pragmas
	var blockSize int64
	var numBlocks int64

	// First get the block size from the database
	err = c.engine.db.QueryRow("SELECT block_size FROM pragma_database_size()").Scan(&blockSize)
	if err != nil {
		// Fallback to rough estimate if pragma fails (e.g., in-memory tables)
		fmt.Printf("[CACHE] Warning: failed to get block_size for %s, using estimate: %v\n", tableName, err)
		estimatedSize := count * 100
		return count, estimatedSize, nil
	}

	// Get the number of distinct blocks used by this table
	err = c.engine.db.QueryRow(
		"SELECT COUNT(DISTINCT block_id) FROM pragma_storage_info(?)",
		tableName,
	).Scan(&numBlocks)
	if err != nil {
		// Fallback to rough estimate if storage_info fails (e.g., temp tables)
		fmt.Printf("[CACHE] Warning: failed to get storage_info for %s, using estimate: %v\n", tableName, err)
		estimatedSize := count * 100
		return count, estimatedSize, nil
	}

	// Calculate actual size: blocks * block_size
	actualSize := numBlocks * blockSize

	// If we got 0 size but have rows, fall back to estimate
	// This can happen with in-memory temp tables
	if actualSize == 0 && count > 0 {
		fmt.Printf("[CACHE] Warning: storage_info returned 0 for %s with %d rows, using estimate\n", tableName, count)
		estimatedSize := count * 100
		return count, estimatedSize, nil
	}

	return count, actualSize, nil
}

// evictionWorker runs in the background and processes eviction requests
func (c *Cache) evictionWorker() {
	defer c.wg.Done()
	fmt.Printf("[CACHE] Eviction worker started\n")

	for {
		select {
		case <-c.evictChan:
			// Perform eviction - evict until we're below 80% of max memory
			targetMemory := int64(float64(c.maxMemory) * 0.80)

			c.mu.Lock()
			evicted := 0
			for c.usedMemory > targetMemory && len(c.tables) > 0 {
				c.evictLRU()
				evicted++
			}
			c.mu.Unlock()

			if evicted > 0 {
				fmt.Printf("[CACHE] Background eviction complete: evicted=%d used=%s/%s\n",
					evicted, formatBytes(c.GetUsedMemory()), formatBytes(c.maxMemory))
			}

		case <-c.stopChan:
			fmt.Printf("[CACHE] Eviction worker stopping\n")
			return
		}
	}
}

// evictLRU performs LRU eviction (internal, must hold lock)
func (c *Cache) evictLRU() {
	// Find the least recently used table
	var oldestTable string
	var oldestTime time.Time

	for name, cached := range c.tables {
		if oldestTable == "" || cached.LastAccess.Before(oldestTime) {
			oldestTable = name
			oldestTime = cached.LastAccess
		}
	}

	// Remove the oldest table if found
	if oldestTable != "" {
		if cached, exists := c.tables[oldestTable]; exists {
			age := time.Since(cached.LastAccess)
			fmt.Printf("[CACHE] EVICT table=%q temp=%q size=%s rows=%d age=%s reason=lru\n",
				oldestTable, cached.TempName, formatBytes(cached.SizeBytes), cached.RowCount,
				age.Round(time.Second))
			// Drop the temp table
			c.engine.db.Exec("DROP TABLE IF EXISTS " + cached.TempName)
			c.usedMemory -= cached.SizeBytes
			delete(c.tables, oldestTable)
			fmt.Printf("[CACHE] EVICT complete used=%s/%s entries=%d\n",
				formatBytes(c.usedMemory), formatBytes(c.maxMemory), len(c.tables))
		}
	} else {
		fmt.Printf("[CACHE] EVICT skipped reason=no_tables\n")
	}
}

// Invalidate removes a specific table from the cache and records write time
// Called when a write operation occurs to ensure cache consistency
// Uses per-table locking to avoid blocking unrelated cache operations
func (c *Cache) Invalidate(tableName string) {
	// Get per-table lock (won't block other tables)
	tableLock := c.getTableLock(tableName)
	tableLock.Lock()
	defer tableLock.Unlock()

	// Take global lock briefly to update metadata
	c.mu.Lock()

	// Record write time for threshold-based caching
	c.lastWrite[tableName] = time.Now()

	cached, exists := c.tables[tableName]
	if !exists {
		c.mu.Unlock()
		return
	}

	// Remove from metadata first
	tempName := cached.TempName
	sizeBytes := cached.SizeBytes
	rowCount := cached.RowCount
	c.usedMemory -= sizeBytes
	delete(c.tables, tableName)
	c.mu.Unlock()

	// Drop the cache table from DuckDB (outside global lock)
	fmt.Printf("[CACHE] INVALIDATE table=%q temp=%q size=%s rows=%d\n",
		tableName, tempName, formatBytes(sizeBytes), rowCount)
	c.engine.db.Exec("DROP TABLE IF EXISTS " + tempName)
	fmt.Printf("[CACHE] INVALIDATE complete used=%s/%s\n",
		formatBytes(c.GetUsedMemory()), formatBytes(c.maxMemory))
}

// IsCacheable returns true if a table is eligible for caching
// A table is cacheable if it hasn't been written to within the quiet period
func (c *Cache) IsCacheable(tableName string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	lastWrite, exists := c.lastWrite[tableName]
	if !exists {
		// Never written to - cacheable
		return true
	}

	timeSinceWrite := time.Since(lastWrite)
	cacheable := timeSinceWrite >= CacheQuietPeriod

	if !cacheable {
		fmt.Printf("[CACHE] SKIP table=%q reason=recent_write age=%v threshold=%v\n",
			tableName, timeSinceWrite.Round(time.Millisecond), CacheQuietPeriod)
	}

	return cacheable
}

// InvalidateAll clears the entire cache
// Drops all temp tables and resets memory tracking
func (c *Cache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()

	tableCount := len(c.tables)
	prevUsed := c.usedMemory
	fmt.Printf("[CACHE] INVALIDATE_ALL starting entries=%d used=%s\n",
		tableCount, formatBytes(prevUsed))

	// Drop all temp tables
	for name, cached := range c.tables {
		fmt.Printf("[CACHE] INVALIDATE_ALL dropping table=%q temp=%q size=%s\n",
			name, cached.TempName, formatBytes(cached.SizeBytes))
		c.engine.db.Exec("DROP TABLE IF EXISTS " + cached.TempName)
	}

	c.tables = make(map[string]*CachedTable)
	c.usedMemory = 0

	fmt.Printf("[CACHE] INVALIDATE_ALL complete dropped=%d freed=%s\n",
		tableCount, formatBytes(prevUsed))
}

// Evict performs LRU eviction when memory pressure is detected
// Public method that can be called externally to free up cache space
func (c *Cache) Evict() {
	c.mu.Lock()
	defer c.mu.Unlock()

	fmt.Printf("[CACHE] EVICT (manual) entries=%d used=%s/%s\n",
		len(c.tables), formatBytes(c.usedMemory), formatBytes(c.maxMemory))
	c.evictLRU()
}

// GetUsedMemory returns the current memory usage
func (c *Cache) GetUsedMemory() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.usedMemory
}

// GetMaxMemory returns the maximum allowed memory
func (c *Cache) GetMaxMemory() int64 {
	return c.maxMemory
}

// Stats logs current cache statistics
func (c *Cache) Stats() {
	c.mu.RLock()
	defer c.mu.RUnlock()

	fmt.Printf("[CACHE] STATS entries=%d used=%s/%s (%.1f%%)\n",
		len(c.tables), formatBytes(c.usedMemory), formatBytes(c.maxMemory),
		float64(c.usedMemory)/float64(c.maxMemory)*100)

	if len(c.tables) > 0 {
		fmt.Printf("[CACHE] STATS entries:\n")
		for name, cached := range c.tables {
			age := time.Since(cached.LastAccess)
			fmt.Printf("[CACHE]   - %s: temp=%s rows=%d size=%s snapshot=%d age=%s\n",
				name, cached.TempName, cached.RowCount, formatBytes(cached.SizeBytes),
				cached.SnapshotID, age.Round(time.Second))
		}
	}
}

// getWarmupWorkers returns the number of parallel workers for cache warmup
// Scales with available CPU cores for optimal startup performance
// Minimum 2 workers, maximum 16 to avoid overwhelming S3/network
func getWarmupWorkers() int {
	numCPU := runtime.NumCPU()
	workers := numCPU
	if workers < 2 {
		workers = 2
	}
	if workers > 16 {
		workers = 16
	}
	return workers
}

// Shutdown gracefully stops the cache's background workers
func (c *Cache) Shutdown() {
	fmt.Printf("[CACHE] Shutting down cache...\n")
	close(c.stopChan)
	c.wg.Wait()
	fmt.Printf("[CACHE] Shutdown complete\n")
}

// Warmup pre-populates the cache with all tables from the lake schema
// This is called on startup to ensure fast query performance from the first request
// Uses parallel workers to speed up cache population
func (c *Cache) Warmup() error {
	warmupWorkers := getWarmupWorkers()
	fmt.Printf("[CACHE] WARMUP starting - pre-populating cache for all lake tables (workers=%d, cpus=%d)\n", warmupWorkers, runtime.NumCPU())
	startTime := time.Now()

	// List all tables in the lake schema
	rows, err := c.engine.db.Query(`
		SELECT table_name
		FROM duckdb_tables()
		WHERE database_name = 'lake' AND schema_name = 'main'
	`)
	if err != nil {
		return fmt.Errorf("failed to list lake tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			continue
		}
		tables = append(tables, tableName)
	}

	if len(tables) == 0 {
		fmt.Printf("[CACHE] WARMUP complete - no tables found in lake schema\n")
		return nil
	}

	// Filter out already cached tables
	var tablesToCache []string
	skipped := 0
	for _, tableName := range tables {
		c.mu.RLock()
		_, exists := c.tables[tableName]
		c.mu.RUnlock()

		if exists {
			fmt.Printf("[CACHE] WARMUP skipping %s - already cached\n", tableName)
			skipped++
			continue
		}
		tablesToCache = append(tablesToCache, tableName)
	}

	if len(tablesToCache) == 0 {
		fmt.Printf("[CACHE] WARMUP complete - all %d tables already cached\n", len(tables))
		return nil
	}

	fmt.Printf("[CACHE] WARMUP caching %d tables (%d already cached)\n", len(tablesToCache), skipped)

	// Use a worker pool for parallel cache population
	// DuckDB handles internal parallelism well, but we can parallelize across tables
	type result struct {
		table string
		err   error
	}

	jobs := make(chan string, len(tablesToCache))
	results := make(chan result, len(tablesToCache))

	// Start workers (use warmupWorkers from earlier in function)
	numWorkers := warmupWorkers
	if numWorkers > len(tablesToCache) {
		numWorkers = len(tablesToCache)
	}

	for w := 0; w < numWorkers; w++ {
		go func() {
			for tableName := range jobs {
				err := c.Put(tableName, 0)
				results <- result{table: tableName, err: err}
			}
		}()
	}

	// Send jobs
	for _, tableName := range tablesToCache {
		jobs <- tableName
	}
	close(jobs)

	// Collect results
	cached := 0
	failed := 0
	for i := 0; i < len(tablesToCache); i++ {
		r := <-results
		if r.err != nil {
			fmt.Printf("[CACHE] WARMUP failed to cache %s: %v\n", r.table, r.err)
			failed++
		} else {
			cached++
		}
	}

	duration := time.Since(startTime)
	fmt.Printf("[CACHE] WARMUP complete - cached=%d skipped=%d failed=%d total=%d duration=%s used=%s/%s\n",
		cached, skipped, failed, len(tables), duration.Round(time.Millisecond),
		formatBytes(c.usedMemory), formatBytes(c.maxMemory))

	return nil
}
