package engine

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// WriteBuffer collects INSERT statements in fast file-backed staging tables
// and periodically flushes them to DuckLake in batches.
// This dramatically improves concurrent write throughput by avoiding
// per-INSERT Parquet file operations.
// File-backed staging is faster than in-memory for DuckDB writes.
type WriteBuffer struct {
	engine        *Engine
	mu            sync.RWMutex
	buffers       map[string]*TableBuffer // tableName -> buffer
	flushSize     int                     // rows before auto-flush
	flushInterval time.Duration           // time between background flushes
	dbPath        string                  // path to staging database file
	schemaName    string                  // schema name for staging tables (e.g., "staging.main")
	stopCh        chan struct{}
	wg            sync.WaitGroup
	flushSem      chan struct{} // semaphore to limit concurrent flushes (prevents catalog connection exhaustion)

	// Statistics
	totalBuffered int64 // total rows buffered (atomic)
	totalFlushed  int64 // total rows flushed to lake (atomic)
	flushCount    int64 // number of flush operations (atomic)
}

// TableBuffer tracks buffered writes for a single table
type TableBuffer struct {
	tableName   string     // lake table name (without prefix)
	stagingName string     // memory.main.staging_{table}
	rowCount    int64      // current rows in staging table
	lastFlush   time.Time  // last successful flush
	mu          sync.Mutex // per-table lock for serialized writes
	created     bool       // whether staging table has been created
}

// NewWriteBuffer creates a new WriteBuffer with the given configuration
func NewWriteBuffer(engine *Engine, cfg config.WriteBufferConfig) *WriteBuffer {
	wb := &WriteBuffer{
		engine:        engine,
		buffers:       make(map[string]*TableBuffer),
		flushSize:     cfg.FlushSize,
		flushInterval: cfg.FlushInterval,
		dbPath:        cfg.Path,
		schemaName:    "staging.main", // Default schema name
		stopCh:        make(chan struct{}),
		flushSem:      make(chan struct{}, 1), // Only 1 flush at a time to prevent catalog connection exhaustion
	}

	// Attach file-backed staging database (faster than in-memory for DuckDB)
	if err := wb.attachDatabase(); err != nil {
		fmt.Printf("[WRITE_BUFFER] Warning: failed to attach staging database, using memory: %v\n", err)
		wb.schemaName = "memory.main" // Fallback to in-memory
	}

	return wb
}

// attachDatabase attaches the staging database file to DuckDB
func (wb *WriteBuffer) attachDatabase() error {
	// First, try to detach if already attached (from previous run)
	wb.engine.db.Exec("DETACH DATABASE IF EXISTS staging")

	// Attach the staging database file
	attachSQL := fmt.Sprintf("ATTACH DATABASE '%s' AS staging", wb.dbPath)
	if _, err := wb.engine.db.Exec(attachSQL); err != nil {
		return fmt.Errorf("failed to attach staging database: %w", err)
	}

	fmt.Printf("[WRITE_BUFFER] Attached file-backed staging database: %s\n", wb.dbPath)

	// Clear any leftover staging tables from previous runs
	wb.clearStagingTables()

	return nil
}

// clearStagingTables removes any leftover staging tables from previous runs
func (wb *WriteBuffer) clearStagingTables() {
	// Query for existing staging tables
	rows, err := wb.engine.db.Query(`
		SELECT table_name FROM information_schema.tables
		WHERE table_catalog = 'staging' AND table_schema = 'main'
	`)
	if err != nil {
		return
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err == nil {
			tables = append(tables, tableName)
		}
	}

	// Drop leftover tables
	for _, table := range tables {
		dropSQL := fmt.Sprintf("DROP TABLE IF EXISTS staging.main.%s", table)
		wb.engine.db.Exec(dropSQL)
		fmt.Printf("[WRITE_BUFFER] Cleared leftover staging table: %s\n", table)
	}
}

// Start begins the background flush worker
func (wb *WriteBuffer) Start() {
	wb.wg.Add(1)
	go wb.flushWorker()
	fmt.Printf("[WRITE_BUFFER] Started with flush_size=%d, flush_interval=%s\n",
		wb.flushSize, wb.flushInterval)
}

// Stop gracefully shuts down the write buffer, flushing all pending data
func (wb *WriteBuffer) Stop() {
	close(wb.stopCh)
	wb.wg.Wait()

	// Final statistics
	fmt.Printf("[WRITE_BUFFER] Stopped. Total buffered: %d, flushed: %d, flush operations: %d\n",
		atomic.LoadInt64(&wb.totalBuffered),
		atomic.LoadInt64(&wb.totalFlushed),
		atomic.LoadInt64(&wb.flushCount))
}

// flushWorker runs in the background and periodically flushes all tables
func (wb *WriteBuffer) flushWorker() {
	defer wb.wg.Done()

	ticker := time.NewTicker(wb.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			wb.FlushAll(context.Background())
		case <-wb.stopCh:
			// Final flush on shutdown
			fmt.Println("[WRITE_BUFFER] Shutting down, flushing all pending data...")
			wb.FlushAll(context.Background())
			return
		}
	}
}

// BufferInsert buffers an INSERT statement for later batch execution.
// The INSERT is executed against an in-memory staging table.
// Returns immediately after the staging table insert completes.
func (wb *WriteBuffer) BufferInsert(ctx context.Context, sql string, tableName string) (*QueryResult, error) {
	buf := wb.getOrCreateBuffer(tableName)

	buf.mu.Lock()
	defer buf.mu.Unlock()

	// Ensure staging table exists
	if !buf.created {
		if err := wb.createStagingTable(ctx, buf); err != nil {
			return nil, fmt.Errorf("failed to create staging table: %w", err)
		}
		buf.created = true
	}

	// Rewrite INSERT to target staging table instead of lake table
	stagingSQL := wb.rewriteToStaging(sql, tableName, buf.stagingName)

	// Execute against staging table (fast, in-memory)
	result, err := wb.engine.db.ExecContext(ctx, stagingSQL)
	if err != nil {
		return nil, fmt.Errorf("staging insert failed: %w", err)
	}

	// Update row count
	affected, _ := result.RowsAffected()
	buf.rowCount += affected
	atomic.AddInt64(&wb.totalBuffered, affected)

	// Check if flush needed (size threshold)
	if buf.rowCount >= int64(wb.flushSize) {
		fmt.Printf("[WRITE_BUFFER] Size threshold reached for %s (%d rows), flushing...\n",
			tableName, buf.rowCount)
		if err := wb.flushTable(ctx, buf); err != nil {
			// Log error but don't fail the INSERT - data is safe in staging
			fmt.Printf("[WRITE_BUFFER] Flush failed for %s: %v\n", tableName, err)
		}
	}

	return &QueryResult{
		RowsAffected: affected,
		CommandTag:   "INSERT",
	}, nil
}

// getOrCreateBuffer returns the buffer for a table, creating it if needed
func (wb *WriteBuffer) getOrCreateBuffer(tableName string) *TableBuffer {
	// Fast path: check if buffer exists with read lock
	wb.mu.RLock()
	buf, exists := wb.buffers[tableName]
	wb.mu.RUnlock()

	if exists {
		return buf
	}

	// Slow path: create buffer with write lock
	wb.mu.Lock()
	defer wb.mu.Unlock()

	// Double-check after acquiring write lock
	if buf, exists = wb.buffers[tableName]; exists {
		return buf
	}

	buf = &TableBuffer{
		tableName:   tableName,
		stagingName: fmt.Sprintf("%s.%s", wb.schemaName, tableName),
		lastFlush:   time.Now(),
	}
	wb.buffers[tableName] = buf
	return buf
}

// createStagingTable creates a file-backed staging table matching the lake table schema
func (wb *WriteBuffer) createStagingTable(ctx context.Context, buf *TableBuffer) error {
	// Create staging table with same schema as lake table
	// Using CREATE TABLE AS SELECT ... WHERE 1=0 to clone schema without data
	createSQL := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s AS SELECT * FROM lake.%s WHERE 1=0",
		buf.stagingName, buf.tableName,
	)

	_, err := wb.engine.db.ExecContext(ctx, createSQL)
	if err != nil {
		return fmt.Errorf("failed to create staging table %s: %w", buf.stagingName, err)
	}

	fmt.Printf("[WRITE_BUFFER] Created staging table %s\n", buf.stagingName)
	return nil
}

// rewriteToStaging rewrites an INSERT statement to target the staging table
// Example: "INSERT INTO lake.users (id, name) VALUES (1, 'foo')"
//
//	-> "INSERT INTO memory.main.staging_users (id, name) VALUES (1, 'foo')"
func (wb *WriteBuffer) rewriteToStaging(sql, tableName, stagingName string) string {
	// Pattern matches INSERT INTO with optional schema prefix
	// Handles: INSERT INTO tablename, INSERT INTO lake.tablename
	patterns := []string{
		fmt.Sprintf(`(?i)INSERT\s+INTO\s+lake\.%s\b`, regexp.QuoteMeta(tableName)),
		fmt.Sprintf(`(?i)INSERT\s+INTO\s+%s\b`, regexp.QuoteMeta(tableName)),
	}

	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if re.MatchString(sql) {
			return re.ReplaceAllString(sql, "INSERT INTO "+stagingName)
		}
	}

	// Fallback: simple string replacement
	sql = strings.Replace(sql, "lake."+tableName, stagingName, 1)
	sql = strings.Replace(sql, "INTO "+tableName, "INTO "+stagingName, 1)
	return sql
}

// flushTable moves data from staging table to lake table
// Uses a semaphore to serialize flushes and prevent catalog connection exhaustion
func (wb *WriteBuffer) flushTable(ctx context.Context, buf *TableBuffer) error {
	if buf.rowCount == 0 {
		return nil
	}

	// Acquire flush semaphore (only 1 flush at a time)
	select {
	case wb.flushSem <- struct{}{}:
		defer func() { <-wb.flushSem }()
	case <-ctx.Done():
		return ctx.Err()
	}

	startTime := time.Now()
	rowsToFlush := buf.rowCount

	// Batch INSERT from staging to lake
	flushSQL := fmt.Sprintf(
		"INSERT INTO lake.%s SELECT * FROM %s",
		buf.tableName, buf.stagingName,
	)

	_, err := wb.engine.db.ExecContext(ctx, flushSQL)
	if err != nil {
		return fmt.Errorf("flush to lake failed: %w", err)
	}

	// Clear staging table
	truncateSQL := fmt.Sprintf("DELETE FROM %s", buf.stagingName)
	_, err = wb.engine.db.ExecContext(ctx, truncateSQL)
	if err != nil {
		// Log but don't fail - data is already in lake
		fmt.Printf("[WRITE_BUFFER] Warning: failed to truncate staging table %s: %v\n",
			buf.stagingName, err)
	}

	// Update statistics
	buf.rowCount = 0
	buf.lastFlush = time.Now()
	atomic.AddInt64(&wb.totalFlushed, rowsToFlush)
	atomic.AddInt64(&wb.flushCount, 1)

	// Invalidate cache for this table
	if wb.engine.cache != nil {
		wb.engine.cache.Invalidate(buf.tableName)
	}

	fmt.Printf("[WRITE_BUFFER] Flushed %d rows to lake.%s in %v\n",
		rowsToFlush, buf.tableName, time.Since(startTime))

	return nil
}

// FlushAll flushes all buffered data to the lake
func (wb *WriteBuffer) FlushAll(ctx context.Context) {
	wb.mu.RLock()
	tables := make([]*TableBuffer, 0, len(wb.buffers))
	for _, buf := range wb.buffers {
		tables = append(tables, buf)
	}
	wb.mu.RUnlock()

	for _, buf := range tables {
		buf.mu.Lock()
		if buf.rowCount > 0 {
			if err := wb.flushTable(ctx, buf); err != nil {
				fmt.Printf("[WRITE_BUFFER] Flush failed for %s: %v\n", buf.tableName, err)
			}
		}
		buf.mu.Unlock()
	}
}

// FlushTable flushes buffered data for a specific table
func (wb *WriteBuffer) FlushTable(ctx context.Context, tableName string) error {
	wb.mu.RLock()
	buf, exists := wb.buffers[tableName]
	wb.mu.RUnlock()

	if !exists {
		return nil // No buffer for this table
	}

	buf.mu.Lock()
	defer buf.mu.Unlock()

	return wb.flushTable(ctx, buf)
}

// GetStats returns current buffer statistics
func (wb *WriteBuffer) GetStats() WriteBufferStats {
	wb.mu.RLock()
	tableCount := len(wb.buffers)
	var pendingRows int64
	for _, buf := range wb.buffers {
		pendingRows += buf.rowCount
	}
	wb.mu.RUnlock()

	return WriteBufferStats{
		TableCount:    tableCount,
		PendingRows:   pendingRows,
		TotalBuffered: atomic.LoadInt64(&wb.totalBuffered),
		TotalFlushed:  atomic.LoadInt64(&wb.totalFlushed),
		FlushCount:    atomic.LoadInt64(&wb.flushCount),
	}
}

// WriteBufferStats contains buffer statistics
type WriteBufferStats struct {
	TableCount    int   // Number of tables with active buffers
	PendingRows   int64 // Rows waiting to be flushed
	TotalBuffered int64 // Total rows ever buffered
	TotalFlushed  int64 // Total rows flushed to lake
	FlushCount    int64 // Number of flush operations
}

// IsBufferableInsert checks if an INSERT statement can be buffered.
// Returns the target table name if bufferable, empty string otherwise.
func IsBufferableInsert(sql string) (string, bool) {
	sqlUpper := strings.ToUpper(strings.TrimSpace(sql))

	// Must be INSERT INTO (not REPLACE, UPSERT, etc.)
	if !strings.HasPrefix(sqlUpper, "INSERT INTO") {
		return "", false
	}

	// Skip INSERT ... ON CONFLICT (needs immediate conflict detection)
	if strings.Contains(sqlUpper, "ON CONFLICT") {
		return "", false
	}

	// Skip INSERT ... SELECT (subquery may have side effects)
	// Allow INSERT ... VALUES but not INSERT ... SELECT
	if strings.Contains(sqlUpper, " SELECT ") && !strings.Contains(sqlUpper, "VALUES") {
		return "", false
	}

	// Extract table name
	// Pattern: INSERT INTO [schema.]tablename
	insertPattern := regexp.MustCompile(`(?i)INSERT\s+INTO\s+(?:lake\.)?(\w+)`)
	matches := insertPattern.FindStringSubmatch(sql)
	if len(matches) < 2 {
		return "", false
	}

	tableName := matches[1]

	// Skip system tables
	if isSystemTable(tableName) {
		return "", false
	}

	return tableName, true
}

// isSystemTable checks if a table is a system table that shouldn't be buffered
func isSystemTable(tableName string) bool {
	systemTables := map[string]bool{
		"information_schema": true,
		"pg_catalog":         true,
		"duckdb_tables":      true,
		"duckdb_columns":     true,
	}
	return systemTables[strings.ToLower(tableName)]
}

// InvalidateBuffer drops the staging table for a table (e.g., after DROP TABLE)
func (wb *WriteBuffer) InvalidateBuffer(tableName string) {
	wb.mu.Lock()
	buf, exists := wb.buffers[tableName]
	if exists {
		delete(wb.buffers, tableName)
	}
	wb.mu.Unlock()

	if exists && buf.created {
		// Drop the staging table
		dropSQL := fmt.Sprintf("DROP TABLE IF EXISTS %s", buf.stagingName)
		_, err := wb.engine.db.Exec(dropSQL)
		if err != nil {
			fmt.Printf("[WRITE_BUFFER] Warning: failed to drop staging table %s: %v\n",
				buf.stagingName, err)
		} else {
			fmt.Printf("[WRITE_BUFFER] Dropped staging table %s\n", buf.stagingName)
		}
	}
}

// GetPendingRowCount returns the number of rows pending flush for a table
func (wb *WriteBuffer) GetPendingRowCount(tableName string) int64 {
	wb.mu.RLock()
	buf, exists := wb.buffers[tableName]
	wb.mu.RUnlock()

	if !exists {
		return 0
	}

	return buf.rowCount
}

// DB returns the underlying database connection (for testing)
func (wb *WriteBuffer) DB() *sql.DB {
	return wb.engine.db
}
