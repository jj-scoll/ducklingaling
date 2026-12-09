package engine

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
	"github.com/jj-scoll/ducklingaling/internal/config"
)

// Engine represents the DuckDB query engine with DuckLake integration
type Engine struct {
	db      *sql.DB
	catalog *Catalog
	cache   *Cache
	config  *config.Config

	// Storage paths
	dataPath    string
	catalogPath string

	// Table-level locking for write operations
	// DuckDB doesn't handle concurrent writes well, so we serialize writes per-table
	tableLocks *TableLockManager

	// Row-level locking for finer-grained concurrency control
	// Reduces contention by locking specific rows instead of entire tables
	rowLocks *RowLockManager

	// Automatic DuckLake maintenance scheduler
	// Handles periodic CHECKPOINT, snapshot expiration, file cleanup, etc.
	maintenance *MaintenanceScheduler

	// Write buffer for batching concurrent INSERTs
	// Collects writes in fast staging tables and flushes to DuckLake periodically
	writeBuffer *WriteBuffer
}

// NewEngine creates and initializes a new Engine instance
func NewEngine(cfg *config.Config) (*Engine, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Determine the data path based on storage type
	dataPath := cfg.Storage.Path
	if cfg.Storage.Type == "s3" && cfg.Storage.S3 != nil {
		// For S3 storage, construct the S3 URL for DuckLake's DATA_PATH
		// Format: s3://bucket/prefix/
		dataPath = fmt.Sprintf("s3://%s/", cfg.Storage.S3.Bucket)
		if cfg.Storage.S3.Prefix != "" {
			// Ensure prefix ends with /
			prefix := cfg.Storage.S3.Prefix
			if !strings.HasSuffix(prefix, "/") {
				prefix += "/"
			}
			dataPath = fmt.Sprintf("s3://%s/%s", cfg.Storage.S3.Bucket, prefix)
		}
		fmt.Printf("[ENGINE] Using S3 data path: %s\n", dataPath)
	}

	// Determine the catalog path based on catalog type
	// SQLite uses Path, PostgreSQL uses ConnectionString or AWS Secret (converted to libpq format)
	catalogPath := cfg.Catalog.Path
	if cfg.Catalog.Type == "postgres" {
		// Check if AWS Secrets Manager is configured
		if cfg.Catalog.AWSSecret != nil && cfg.Catalog.AWSSecret.Name != "" {
			fmt.Printf("[ENGINE] Fetching PostgreSQL credentials from AWS Secrets Manager: %s\n", cfg.Catalog.AWSSecret.Name)
			connStr, err := FetchAndBuildConnectionString(cfg.Catalog.AWSSecret)
			if err != nil {
				return nil, fmt.Errorf("failed to fetch database secret: %w", err)
			}
			catalogPath = connStr
			fmt.Printf("[ENGINE] Using PostgreSQL catalog from AWS secret: %s\n", maskConnectionString(catalogPath))
		} else {
			// Convert postgres:// URI to libpq format for DuckLake
			// DuckLake expects: postgres:dbname=mydb user=myuser host=localhost port=5432
			catalogPath = convertToLibpqFormat(cfg.Catalog.ConnectionString)
			fmt.Printf("[ENGINE] Using PostgreSQL catalog: %s\n", maskConnectionString(catalogPath))
		}
	} else {
		fmt.Printf("[ENGINE] Using SQLite catalog: %s\n", catalogPath)
	}

	// Create the engine instance
	engine := &Engine{
		config:      cfg,
		dataPath:    dataPath,
		catalogPath: catalogPath,
		tableLocks:  NewTableLockManager(cfg.Server.QueryTimeout),
		rowLocks:    NewRowLockManager(cfg.Server.QueryTimeout),
	}

	// Open DuckDB connection
	if err := engine.open(); err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Initialize DuckLake extension
	if err := LoadDuckLake(engine.db); err != nil {
		engine.Close()
		return nil, fmt.Errorf("failed to load DuckLake: %w", err)
	}

	// Configure S3 BEFORE attaching catalog (DuckLake needs S3 access to write files)
	if cfg.Storage.Type == "s3" && cfg.Storage.S3 != nil {
		if err := engine.ConfigureS3Storage(cfg.Storage.S3); err != nil {
			engine.Close()
			return nil, fmt.Errorf("failed to configure S3: %w", err)
		}
	}

	// Attach DuckLake catalog
	if err := AttachCatalog(engine.db, engine.catalogPath, engine.dataPath,
		cfg.Catalog.ConnectionPoolLimit, cfg.Catalog.DataInliningRowLimit); err != nil {
		engine.Close()
		return nil, fmt.Errorf("failed to attach catalog: %w", err)
	}

	// Configure DuckLake Parquet compression settings
	if err := ConfigureDuckLakeCompression(
		engine.db,
		cfg.DuckDB.ParquetCompression,
		cfg.DuckDB.ParquetCompressionLevel,
		cfg.DuckDB.ParquetRowGroupSize,
	); err != nil {
		engine.Close()
		return nil, fmt.Errorf("failed to configure DuckLake compression: %w", err)
	}

	// Install PostgreSQL compatibility shims for psql and other PG clients
	if err := InstallPGCompatShims(engine.db); err != nil {
		engine.Close()
		return nil, fmt.Errorf("failed to install PostgreSQL compatibility shims: %w", err)
	}

	// Initialize catalog tracking
	engine.catalog = NewCatalog("lake", "")

	// Initialize cache if enabled
	if cfg.Cache.Enabled {
		maxMemory, err := parseMemorySize(cfg.Cache.MaxMemory)
		if err != nil {
			engine.Close()
			return nil, fmt.Errorf("invalid cache max_memory: %w", err)
		}
		engine.cache = NewCache(engine, maxMemory, cfg.Cache.Path)
	}

	// Initialize and start automatic maintenance scheduler
	engine.maintenance = NewMaintenanceScheduler(engine.db, engine.catalog.GetAttachName(), &cfg.Maintenance)
	engine.maintenance.Start()

	// Initialize write buffer if enabled
	if cfg.WriteBuffer.Enabled {
		engine.writeBuffer = NewWriteBuffer(engine, cfg.WriteBuffer)
		engine.writeBuffer.Start()
	}

	return engine, nil
}

// open establishes a connection to DuckDB
func (e *Engine) open() error {
	// Open in-memory DuckDB database
	// DuckLake extension handles persistent storage via Parquet files
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return fmt.Errorf("failed to open DuckDB connection: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(e.config.Server.MaxConnections)
	db.SetMaxIdleConns(e.config.Server.MaxConnections / 2)
	db.SetConnMaxLifetime(1 * time.Hour)
	db.SetConnMaxIdleTime(10 * time.Minute)

	e.db = db

	// Apply DuckDB engine settings
	if err := e.configureDuckDB(); err != nil {
		db.Close()
		return fmt.Errorf("failed to configure DuckDB: %w", err)
	}

	return nil
}

// configureDuckDB applies user-configured DuckDB settings (threads, memory)
func (e *Engine) configureDuckDB() error {
	// Set thread count if specified (> 0)
	if e.config.DuckDB.Threads > 0 {
		sql := fmt.Sprintf("SET threads = %d", e.config.DuckDB.Threads)
		if _, err := e.db.Exec(sql); err != nil {
			return fmt.Errorf("failed to set threads: %w", err)
		}
		fmt.Printf("[ENGINE] DuckDB threads set to %d\n", e.config.DuckDB.Threads)
	}

	// Set memory limit if specified
	if e.config.DuckDB.MemoryLimit != "" {
		sql := fmt.Sprintf("SET memory_limit = '%s'", e.config.DuckDB.MemoryLimit)
		if _, err := e.db.Exec(sql); err != nil {
			return fmt.Errorf("failed to set memory_limit: %w", err)
		}
		fmt.Printf("[ENGINE] DuckDB memory_limit set to %s\n", e.config.DuckDB.MemoryLimit)
	}

	// Performance optimization: disable insertion order preservation
	// This allows DuckDB to reorder rows for better parallelism and memory locality
	// Safe for analytical workloads that don't depend on insertion order
	if _, err := e.db.Exec("SET preserve_insertion_order = false"); err != nil {
		// Non-fatal - log and continue
		fmt.Printf("[ENGINE] Warning: failed to disable preserve_insertion_order: %v\n", err)
	}

	// Enable HTTP metadata caching for S3 operations
	// Reduces HEAD requests by caching object existence and size information
	if _, err := e.db.Exec("SET enable_http_metadata_cache = true"); err != nil {
		// Non-fatal - log and continue
		fmt.Printf("[ENGINE] Warning: failed to enable http_metadata_cache: %v\n", err)
	}

	return nil
}

// Close closes the database connection and cleans up resources
func (e *Engine) Close() error {
	if e.db == nil {
		return nil
	}

	// Stop write buffer first (flushes all pending data to lake)
	if e.writeBuffer != nil {
		e.writeBuffer.Stop()
	}

	// Stop maintenance scheduler (gracefully waits for running operations)
	if e.maintenance != nil {
		e.maintenance.Stop()
	}

	// Detach catalog if attached
	if e.catalog != nil {
		if err := DetachCatalog(e.db, e.catalog.GetAttachName()); err != nil {
			// Log error but continue with cleanup
			fmt.Printf("warning: failed to detach catalog: %v\n", err)
		}
	}

	// Close cache if initialized
	if e.cache != nil {
		e.cache.InvalidateAll()
	}

	// Close database connection
	if err := e.db.Close(); err != nil {
		return fmt.Errorf("failed to close database connection: %w", err)
	}

	e.db = nil
	return nil
}

// Ping performs a health check on the database connection
func (e *Engine) Ping(ctx context.Context) error {
	if e.db == nil {
		return fmt.Errorf("database connection is not initialized")
	}

	// Use context with timeout for ping
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := e.db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("database ping failed: %w", err)
	}

	return nil
}

// HealthCheck performs a comprehensive health check
func (e *Engine) HealthCheck(ctx context.Context) error {
	// Check database connection
	if err := e.Ping(ctx); err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	// Verify DuckLake catalog is accessible
	query := "SELECT count(*) FROM information_schema.schemata WHERE schema_name = 'lake'"
	var count int
	if err := e.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return fmt.Errorf("failed to verify catalog: %w", err)
	}

	if count == 0 {
		return fmt.Errorf("DuckLake catalog 'lake' is not attached")
	}

	return nil
}

// DB returns the underlying sql.DB instance
// Exposed for query execution in other components
func (e *Engine) DB() *sql.DB {
	return e.db
}

// GetCatalog returns the catalog instance
func (e *Engine) GetCatalog() *Catalog {
	return e.catalog
}

// GetCache returns the cache instance
func (e *Engine) GetCache() *Cache {
	return e.cache
}

// GetMaintenance returns the maintenance scheduler instance
func (e *Engine) GetMaintenance() *MaintenanceScheduler {
	return e.maintenance
}

// GetWriteBuffer returns the write buffer instance
func (e *Engine) GetWriteBuffer() *WriteBuffer {
	return e.writeBuffer
}

// WarmupCache pre-populates the cache with all lake tables
// This ensures fast query performance from the first request after startup
func (e *Engine) WarmupCache() error {
	if e.cache == nil {
		return fmt.Errorf("cache not initialized")
	}
	return e.cache.Warmup()
}

// RunMaintenance executes maintenance operations immediately.
// This can be used for on-demand cleanup via admin endpoints.
func (e *Engine) RunMaintenance(ctx context.Context) error {
	if e.maintenance == nil {
		return fmt.Errorf("maintenance scheduler not initialized")
	}
	return e.maintenance.RunManualMaintenance(ctx)
}

// VersionInfo contains version information for DuckDB and extensions
type VersionInfo struct {
	DuckDBVersion   string
	DuckLakeVersion string
	Platform        string
}

// GetVersionInfo queries DuckDB for version information
func (e *Engine) GetVersionInfo(ctx context.Context) (*VersionInfo, error) {
	info := &VersionInfo{}

	// Query DuckDB version
	row := e.db.QueryRowContext(ctx, "SELECT version()")
	if err := row.Scan(&info.DuckDBVersion); err != nil {
		info.DuckDBVersion = "unknown"
	}

	// Query DuckLake extension version from duckdb_extensions()
	row = e.db.QueryRowContext(ctx,
		"SELECT extension_version FROM duckdb_extensions() WHERE extension_name = 'ducklake' AND loaded = true")
	if err := row.Scan(&info.DuckLakeVersion); err != nil {
		info.DuckLakeVersion = "unknown"
	}

	// Query platform info
	row = e.db.QueryRowContext(ctx, "SELECT platform FROM pragma_platform()")
	if err := row.Scan(&info.Platform); err != nil {
		info.Platform = "unknown"
	}

	return info, nil
}

// parseMemorySize converts a memory size string (e.g., "1GB") to bytes
func parseMemorySize(size string) (int64, error) {
	if size == "" {
		return 0, fmt.Errorf("memory size cannot be empty")
	}

	var value int64
	var unit string

	// Parse the value and unit
	_, err := fmt.Sscanf(size, "%d%s", &value, &unit)
	if err != nil {
		return 0, fmt.Errorf("invalid memory size format: %s", size)
	}

	// Convert to bytes based on unit
	switch unit {
	case "B", "b":
		return value, nil
	case "KB", "kb", "K", "k":
		return value * 1024, nil
	case "MB", "mb", "M", "m":
		return value * 1024 * 1024, nil
	case "GB", "gb", "G", "g":
		return value * 1024 * 1024 * 1024, nil
	case "TB", "tb", "T", "t":
		return value * 1024 * 1024 * 1024 * 1024, nil
	default:
		return 0, fmt.Errorf("unsupported memory unit: %s", unit)
	}
}

// maskConnectionString masks the password in a PostgreSQL connection string for safe logging
// Input: postgres://user:password@host:5432/db or postgresql://user:password@host:5432/db
// Output: postgres://user:***@host:5432/db
func maskConnectionString(connStr string) string {
	if connStr == "" {
		return ""
	}

	// Use regex to find and mask the password
	// Pattern: (postgres(ql)?://[^:]+:)([^@]+)(@.*)
	if connStrURIPattern.MatchString(connStr) {
		return connStrURIPattern.ReplaceAllString(connStr, "${1}***${3}")
	}

	// For libpq format, mask password=xxx
	if connStrLibPQPattern.MatchString(connStr) {
		return connStrLibPQPattern.ReplaceAllString(connStr, "${1}***")
	}

	// If not a standard URI format, return as-is (might be a different format)
	return connStr
}

// convertToLibpqFormat converts a PostgreSQL URI to libpq key=value format for DuckLake
// DuckLake requires: postgres:dbname=mydb user=myuser host=localhost port=5432
// Input formats supported:
//   - postgres://user:password@host:port/dbname
//   - postgresql://user:password@host:port/dbname
//   - Already in libpq format (returned as-is with postgres: prefix)
func convertToLibpqFormat(connStr string) string {
	if connStr == "" {
		return ""
	}

	// Check if already in libpq format (contains key=value pairs, no ://)
	if !strings.Contains(connStr, "://") {
		// Already libpq format, ensure it has postgres: prefix for DuckLake
		if strings.HasPrefix(connStr, "postgres:") {
			return connStr
		}
		return "postgres:" + connStr
	}

	// Parse URI format: postgres://user:password@host:port/dbname
	// Remove the protocol prefix
	connStr = strings.TrimPrefix(connStr, "postgresql://")
	connStr = strings.TrimPrefix(connStr, "postgres://")

	var user, password, host, port, dbname string
	port = "5432" // default

	// Split by @ to get credentials and host parts
	atIndex := strings.LastIndex(connStr, "@")
	if atIndex == -1 {
		// No credentials, just host/db
		hostPart := connStr
		parseHostPart(hostPart, &host, &port, &dbname)
	} else {
		credPart := connStr[:atIndex]
		hostPart := connStr[atIndex+1:]

		// Parse credentials (user:password or just user)
		if colonIndex := strings.Index(credPart, ":"); colonIndex != -1 {
			user = credPart[:colonIndex]
			password = credPart[colonIndex+1:]
		} else {
			user = credPart
		}

		// URL decode the user and password (handle %40 -> @, etc.)
		if decoded, err := urlDecode(user); err == nil {
			user = decoded
		}
		if decoded, err := urlDecode(password); err == nil {
			password = decoded
		}

		parseHostPart(hostPart, &host, &port, &dbname)
	}

	// Build libpq format string
	var parts []string
	if dbname != "" {
		parts = append(parts, fmt.Sprintf("dbname=%s", dbname))
	}
	if user != "" {
		parts = append(parts, fmt.Sprintf("user=%s", user))
	}
	if password != "" {
		parts = append(parts, fmt.Sprintf("password=%s", password))
	}
	if host != "" {
		parts = append(parts, fmt.Sprintf("host=%s", host))
	}
	if port != "" {
		parts = append(parts, fmt.Sprintf("port=%s", port))
	}

	return "postgres:" + strings.Join(parts, " ")
}

// parseHostPart parses the host:port/dbname part of a PostgreSQL URI
func parseHostPart(hostPart string, host, port, dbname *string) {
	// Split by / to get host:port and dbname
	if slashIndex := strings.Index(hostPart, "/"); slashIndex != -1 {
		*dbname = hostPart[slashIndex+1:]
		// Remove query params if any
		if qIndex := strings.Index(*dbname, "?"); qIndex != -1 {
			*dbname = (*dbname)[:qIndex]
		}
		hostPart = hostPart[:slashIndex]
	}

	// Split host:port
	if colonIndex := strings.LastIndex(hostPart, ":"); colonIndex != -1 {
		*host = hostPart[:colonIndex]
		*port = hostPart[colonIndex+1:]
	} else {
		*host = hostPart
	}
}

// urlDecode decodes URL-encoded strings (e.g., %40 -> @)
func urlDecode(s string) (string, error) {
	var result strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			// Parse hex value
			hex := s[i+1 : i+3]
			var val int
			if _, err := fmt.Sscanf(hex, "%x", &val); err == nil {
				result.WriteByte(byte(val))
				i += 2
				continue
			}
		}
		result.WriteByte(s[i])
	}
	return result.String(), nil
}

// SQL Rewriting for DuckLake routing

var (
	// DDL statement patterns - matches unqualified or qualified table names
	createTablePattern = regexp.MustCompile(`(?i)\bCREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+(?:\.\w+)?)`)
	dropTablePattern   = regexp.MustCompile(`(?i)\bDROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?(\w+(?:\.\w+)?)`)
	alterTablePattern  = regexp.MustCompile(`(?i)\bALTER\s+TABLE\s+(\w+(?:\.\w+)?)`)

	// DML statement patterns - matches unqualified or qualified table names
	insertPattern = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+(\w+(?:\.\w+)?)`)
	updatePattern = regexp.MustCompile(`(?i)\bUPDATE\s+(\w+(?:\.\w+)?)`)
	deletePattern = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+(\w+(?:\.\w+)?)`)
	selectPattern = regexp.MustCompile(`(?i)\bFROM\s+(\w+(?:\.\w+)?)`)

	// Table reference pattern (for JOIN clauses, etc.)
	joinPattern = regexp.MustCompile(`(?i)\bJOIN\s+(\w+(?:\.\w+)?)`)

	// Connection string masking patterns
	connStrURIPattern   = regexp.MustCompile(`(postgres(?:ql)?://[^:]+:)([^@]+)(@.*)`)
	connStrLibPQPattern = regexp.MustCompile(`(password=)([^\s]+)`)

	// CASCADE/RESTRICT stripping patterns for DROP statements
	cascadeEndPattern  = regexp.MustCompile(`(?i)\s+CASCADE\s*;?\s*$`)
	cascadeMidPattern  = regexp.MustCompile(`(?i)\s+CASCADE\s+`)
	restrictEndPattern = regexp.MustCompile(`(?i)\s+RESTRICT\s*;?\s*$`)
	restrictMidPattern = regexp.MustCompile(`(?i)\s+RESTRICT\s+`)

	// CTE extraction pattern
	ctePattern = regexp.MustCompile(`(?i)(?:WITH|,)\s+(\w+)\s+AS\s*\(`)
)

// RewriteSQL rewrites SQL to route DDL and DML through DuckLake catalog.
// Rewrites CREATE/DROP/ALTER TABLE and INSERT/UPDATE/DELETE/SELECT to use the lake catalog.
// This is necessary because USE <catalog> doesn't persist across pooled connections.
// Handles multi-statement SQL by splitting on semicolons.
func RewriteSQL(sql string, attachName string) string {
	if attachName == "" {
		// If no attach name provided, return SQL unchanged
		return sql
	}

	// Check if this is multi-statement SQL (contains semicolons not in strings)
	if strings.Contains(sql, ";") {
		return rewriteMultiStatement(sql, attachName)
	}

	return rewriteSingleStatement(sql, attachName)
}

// rewriteMultiStatement handles SQL with multiple statements
func rewriteMultiStatement(sql string, attachName string) string {
	// Split by semicolons (simple split - doesn't handle semicolons in strings)
	statements := strings.Split(sql, ";")
	var rewritten []string

	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		rewritten = append(rewritten, rewriteSingleStatement(stmt, attachName))
	}

	return strings.Join(rewritten, ";\n")
}

// rewriteSingleStatement handles a single SQL statement
func rewriteSingleStatement(sql string, attachName string) string {
	// Trim whitespace
	sql = strings.TrimSpace(sql)

	// Strip leading comments to check statement type
	sqlNoComments := stripSQLComments(sql)

	// Rewrite DDL statements to route to lake catalog
	if isDDL(sqlNoComments) {
		return rewriteDDL(sql, attachName)
	}

	// Rewrite DML statements to route to lake catalog
	if isDML(sqlNoComments) {
		return rewriteDML(sql, attachName)
	}

	// Not a statement we need to rewrite
	return sql
}

// stripSQLComments removes SQL comments for statement type detection
func stripSQLComments(sql string) string {
	// Remove single-line comments (-- ...)
	lines := strings.Split(sql, "\n")
	var cleaned []string
	for _, line := range lines {
		// Remove -- comments
		if idx := strings.Index(line, "--"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	result := strings.Join(cleaned, " ")

	// Remove block comments (/* ... */)
	for {
		start := strings.Index(result, "/*")
		if start == -1 {
			break
		}
		end := strings.Index(result[start:], "*/")
		if end == -1 {
			break
		}
		result = result[:start] + result[start+end+2:]
	}

	return strings.TrimSpace(result)
}

// isDDL checks if the SQL statement is a DDL command
func isDDL(sql string) bool {
	sqlUpper := strings.ToUpper(strings.TrimSpace(sql))
	return strings.HasPrefix(sqlUpper, "CREATE TABLE") ||
		strings.HasPrefix(sqlUpper, "DROP TABLE") ||
		strings.HasPrefix(sqlUpper, "ALTER TABLE")
}

// isDML checks if the SQL statement is a DML command
func isDML(sql string) bool {
	sqlUpper := strings.ToUpper(strings.TrimSpace(sql))
	return strings.HasPrefix(sqlUpper, "INSERT") ||
		strings.HasPrefix(sqlUpper, "UPDATE") ||
		strings.HasPrefix(sqlUpper, "DELETE") ||
		strings.HasPrefix(sqlUpper, "SELECT") ||
		strings.HasPrefix(sqlUpper, "WITH") // CTEs
}

// rewriteDDL rewrites DDL statements to use the attach name
func rewriteDDL(sql string, attachName string) string {
	// CREATE TABLE
	if match := createTablePattern.FindStringSubmatch(sql); match != nil {
		tableName := match[1]
		// Don't rewrite if already qualified
		if !strings.Contains(tableName, ".") {
			qualifiedName := attachName + "." + tableName
			sql = createTablePattern.ReplaceAllString(sql, "${0}")
			sql = strings.Replace(sql, " "+tableName, " "+qualifiedName, 1)
		}
		return sql
	}

	// DROP TABLE
	if match := dropTablePattern.FindStringSubmatch(sql); match != nil {
		tableName := match[1]
		if !strings.Contains(tableName, ".") {
			qualifiedName := attachName + "." + tableName
			sql = strings.Replace(sql, " "+tableName, " "+qualifiedName, 1)
		}
		// DuckLake doesn't support CASCADE - strip it
		sql = stripCascade(sql)
		return sql
	}

	// ALTER TABLE
	if match := alterTablePattern.FindStringSubmatch(sql); match != nil {
		tableName := match[1]
		if !strings.Contains(tableName, ".") {
			qualifiedName := attachName + "." + tableName
			sql = strings.Replace(sql, " "+tableName, " "+qualifiedName, 1)
		}
		return sql
	}

	return sql
}

// stripCascade removes CASCADE and RESTRICT keywords from DROP statements
// DuckLake doesn't support these options
func stripCascade(sql string) string {
	// Remove CASCADE (case-insensitive)
	sql = cascadeEndPattern.ReplaceAllString(sql, "")
	sql = cascadeMidPattern.ReplaceAllString(sql, " ")
	// Remove RESTRICT as well
	sql = restrictEndPattern.ReplaceAllString(sql, "")
	sql = restrictMidPattern.ReplaceAllString(sql, " ")
	return strings.TrimSpace(sql)
}

// rewriteDML rewrites DML statements to use the attach name
func rewriteDML(sql string, attachName string) string {
	result := sql

	// Extract CTE names to avoid rewriting them as tables
	cteNames := extractCTENames(sql)

	// INSERT INTO
	result = insertPattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := insertPattern.FindStringSubmatch(match)
		if len(parts) > 1 {
			tableName := parts[1]
			if !strings.Contains(tableName, ".") && !cteNames[strings.ToLower(tableName)] {
				qualifiedName := attachName + "." + tableName
				return strings.Replace(match, tableName, qualifiedName, 1)
			}
		}
		return match
	})

	// UPDATE
	result = updatePattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := updatePattern.FindStringSubmatch(match)
		if len(parts) > 1 {
			tableName := parts[1]
			if !strings.Contains(tableName, ".") && !cteNames[strings.ToLower(tableName)] {
				qualifiedName := attachName + "." + tableName
				return strings.Replace(match, tableName, qualifiedName, 1)
			}
		}
		return match
	})

	// DELETE FROM
	result = deletePattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := deletePattern.FindStringSubmatch(match)
		if len(parts) > 1 {
			tableName := parts[1]
			if !strings.Contains(tableName, ".") && !cteNames[strings.ToLower(tableName)] {
				qualifiedName := attachName + "." + tableName
				return strings.Replace(match, tableName, qualifiedName, 1)
			}
		}
		return match
	})

	// SELECT ... FROM
	// Skip function calls (e.g., duckdb_databases(), information_schema.tables)
	result = selectPattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := selectPattern.FindStringSubmatch(match)
		if len(parts) > 1 {
			tableName := parts[1]
			// Skip if already qualified, or if it's a function call, system object, or CTE name
			if !strings.Contains(tableName, ".") && !isSystemObject(tableName, result) && !cteNames[strings.ToLower(tableName)] {
				qualifiedName := attachName + "." + tableName
				return strings.Replace(match, tableName, qualifiedName, 1)
			}
		}
		return match
	})

	// JOIN clauses
	result = joinPattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := joinPattern.FindStringSubmatch(match)
		if len(parts) > 1 {
			tableName := parts[1]
			if !strings.Contains(tableName, ".") && !cteNames[strings.ToLower(tableName)] {
				qualifiedName := attachName + "." + tableName
				return strings.Replace(match, tableName, qualifiedName, 1)
			}
		}
		return match
	})

	return result
}

// extractCTENames extracts CTE names from a WITH clause
// e.g., "WITH foo AS (...), bar AS (...) SELECT ..." returns {"foo": true, "bar": true}
func extractCTENames(sql string) map[string]bool {
	cteNames := make(map[string]bool)

	// Pattern to match CTE definitions: WITH name AS or , name AS
	matches := ctePattern.FindAllStringSubmatch(sql, -1)
	for _, match := range matches {
		if len(match) > 1 {
			cteNames[strings.ToLower(match[1])] = true
		}
	}

	return cteNames
}

// isSystemObject checks if a table name is a DuckDB system function or schema
// These should not be prefixed with the catalog name
func isSystemObject(tableName, fullSQL string) bool {
	// Check if it's a function call (followed by parenthesis in the SQL)
	// Simple check: look for "tableName(" (case-insensitive) in the SQL
	// This is faster than compiling a regex on every call
	lowerSQL := strings.ToLower(fullSQL)
	lowerTableName := strings.ToLower(tableName)
	// Look for tableName followed by optional whitespace and (
	if idx := strings.Index(lowerSQL, lowerTableName); idx != -1 {
		// Check if followed by ( (with optional whitespace)
		afterTable := strings.TrimLeft(lowerSQL[idx+len(lowerTableName):], " \t\n\r")
		if strings.HasPrefix(afterTable, "(") {
			return true
		}
	}

	// System schemas and tables that should not be rewritten
	systemObjects := map[string]bool{
		"information_schema":     true,
		"pg_catalog":             true,
		"duckdb_databases":       true,
		"duckdb_tables":          true,
		"duckdb_columns":         true,
		"duckdb_indexes":         true,
		"duckdb_functions":       true,
		"duckdb_types":           true,
		"duckdb_settings":        true,
		"duckdb_extensions":      true,
		"duckdb_views":           true,
		"duckdb_schemas":         true,
		"duckdb_sequences":       true,
		"duckdb_constraints":     true,
		"duckdb_keywords":        true,
		"duckdb_temporary_files": true,
	}

	return systemObjects[strings.ToLower(tableName)]
}

// AddDefaultLimit adds a LIMIT clause to SELECT queries that don't have one.
// This prevents accidental memory exhaustion from unbounded queries like "SELECT * FROM large_table".
// Returns the original SQL unchanged if:
// - It's not a SELECT statement
// - It already has a LIMIT clause
// - maxRows is 0 (disabled)
func AddDefaultLimit(sql string, maxRows int) string {
	if maxRows <= 0 {
		return sql
	}

	// Trim and check if it's a SELECT
	trimmed := strings.TrimSpace(sql)
	upper := strings.ToUpper(trimmed)

	// Only apply to SELECT statements (including WITH ... SELECT CTEs)
	isSelect := strings.HasPrefix(upper, "SELECT") || strings.HasPrefix(upper, "WITH")
	if !isSelect {
		return sql
	}

	// Skip if already has LIMIT (case-insensitive check)
	// Look for LIMIT that's not inside a subquery
	// Simple heuristic: check if LIMIT appears after the last closing paren or at end
	if hasTopLevelLimit(upper) {
		return sql
	}

	// Remove trailing semicolon if present
	hasSemicolon := strings.HasSuffix(trimmed, ";")
	if hasSemicolon {
		trimmed = strings.TrimSuffix(trimmed, ";")
	}

	// Add LIMIT clause
	result := fmt.Sprintf("%s LIMIT %d", trimmed, maxRows)
	if hasSemicolon {
		result += ";"
	}

	return result
}

// hasTopLevelLimit checks if the SQL has a LIMIT clause at the top level (not in a subquery)
func hasTopLevelLimit(upperSQL string) bool {
	// Find the last occurrence of LIMIT
	limitIndex := strings.LastIndex(upperSQL, "LIMIT")
	if limitIndex == -1 {
		return false
	}

	// Get text after LIMIT keyword and trim
	afterLimitTrimmed := strings.TrimSpace(upperSQL[limitIndex+5:]) // 5 = len("LIMIT")

	// Check if it looks like a valid LIMIT clause (number, possibly OFFSET)
	// Valid patterns: "10", "10 OFFSET 5", "10;", etc.
	if len(afterLimitTrimmed) == 0 {
		return false // LIMIT with no number isn't valid
	}

	// If first char after LIMIT is a digit, it's likely a real LIMIT clause
	if afterLimitTrimmed[0] >= '0' && afterLimitTrimmed[0] <= '9' {
		// Extra check: make sure we're not deeply nested in a subquery
		beforeLimit := upperSQL[:limitIndex]
		openBefore := strings.Count(beforeLimit, "(")
		closeBefore := strings.Count(beforeLimit, ")")
		// If balanced, we're at top level
		return openBefore == closeBefore
	}

	return false
}

// ConfigureS3Storage configures DuckDB's S3 access using the specified credential source.
// Supports: "env" (environment variables), "profile" (AWS profile), "iam" (IAM role/instance profile)
func (e *Engine) ConfigureS3Storage(s3cfg *config.S3Config) error {
	if e.db == nil {
		return fmt.Errorf("database connection not initialized")
	}

	// Install and load httpfs extension for S3 support
	if _, err := e.db.Exec("INSTALL httpfs"); err != nil {
		return fmt.Errorf("failed to install httpfs extension: %w", err)
	}
	if _, err := e.db.Exec("LOAD httpfs"); err != nil {
		return fmt.Errorf("failed to load httpfs extension: %w", err)
	}

	// Determine credential source (default to "env" for backwards compatibility)
	credSource := s3cfg.CredentialSource
	if credSource == "" {
		credSource = "env"
	}

	// Default refresh to true
	refresh := true
	if s3cfg.Refresh != nil {
		refresh = *s3cfg.Refresh
	}

	switch credSource {
	case "sso":
		// Use AWS SSO credentials
		if err := e.configureS3WithSSO(s3cfg.Region, s3cfg.Profile, refresh); err != nil {
			return err
		}
		fmt.Printf("[ENGINE] S3 configured using AWS SSO profile: %s\n", s3cfg.Profile)

	case "profile":
		// Use AWS profile from ~/.aws/credentials
		if err := e.configureS3WithProfile(s3cfg.Region, s3cfg.Profile, refresh); err != nil {
			return err
		}
		fmt.Printf("[ENGINE] S3 configured using AWS profile: %s\n", s3cfg.Profile)

	case "iam":
		// Use IAM role / instance profile (credential chain)
		if err := e.configureS3WithIAM(s3cfg.Region); err != nil {
			return err
		}
		fmt.Println("[ENGINE] S3 configured using IAM role/instance profile")

	case "env":
		fallthrough
	default:
		// Use environment variables (original behavior)
		accessKey := os.Getenv("AWS_ACCESS_KEY_ID")
		secretKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
		if err := e.ConfigureS3(s3cfg.Region, accessKey, secretKey, s3cfg.Endpoint); err != nil {
			return err
		}
		fmt.Println("[ENGINE] S3 configured using environment variables")
	}

	// Set endpoint for S3-compatible services (MinIO, R2, etc.)
	if s3cfg.Endpoint != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_endpoint='%s'", s3cfg.Endpoint)); err != nil {
			return fmt.Errorf("failed to set S3 endpoint: %w", err)
		}
		if _, err := e.db.Exec("SET s3_url_style='path'"); err != nil {
			return fmt.Errorf("failed to set S3 URL style: %w", err)
		}
	}

	// Set S3 region if configured
	if s3cfg.Region != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_region='%s'", s3cfg.Region)); err != nil {
			return fmt.Errorf("failed to set S3 region: %w", err)
		}
		fmt.Printf("[ENGINE] S3 region set to %s\n", s3cfg.Region)
	}

	// Set HTTP timeout if configured (default: 30s)
	httpTimeout := s3cfg.HTTPTimeout
	if httpTimeout == 0 {
		httpTimeout = 30 * time.Second
	}
	timeoutMs := int(httpTimeout.Milliseconds())
	if _, err := e.db.Exec(fmt.Sprintf("SET http_timeout=%d", timeoutMs)); err != nil {
		return fmt.Errorf("failed to set http_timeout: %w", err)
	}
	fmt.Printf("[ENGINE] HTTP timeout set to %s\n", httpTimeout)

	// Set HTTP retries if configured (default: 3)
	httpRetries := s3cfg.HTTPRetries
	if httpRetries == 0 {
		httpRetries = 3
	}
	if _, err := e.db.Exec(fmt.Sprintf("SET http_retries=%d", httpRetries)); err != nil {
		return fmt.Errorf("failed to set http_retries: %w", err)
	}
	fmt.Printf("[ENGINE] HTTP retries set to %d\n", httpRetries)

	// Set S3 parallelism if configured (default: 8)
	s3Parallelism := s3cfg.S3Parallelism
	if s3Parallelism == 0 {
		s3Parallelism = 8
	}
	if _, err := e.db.Exec(fmt.Sprintf("SET s3_uploader_max_parts_per_file=%d", s3Parallelism)); err != nil {
		return fmt.Errorf("failed to set s3_uploader_max_parts_per_file: %w", err)
	}
	if _, err := e.db.Exec(fmt.Sprintf("SET s3_uploader_thread_limit=%d", s3Parallelism)); err != nil {
		return fmt.Errorf("failed to set s3_uploader_thread_limit: %w", err)
	}
	fmt.Printf("[ENGINE] S3 parallelism set to %d\n", s3Parallelism)

	return nil
}

// configureS3WithSSO creates a DuckDB secret using AWS SSO credentials
func (e *Engine) configureS3WithSSO(region, profile string, refresh bool) error {
	refreshStr := "auto"
	if !refresh {
		refreshStr = "false"
	}

	query := fmt.Sprintf(`
		CREATE OR REPLACE SECRET aws_s3_secret (
			TYPE S3,
			PROVIDER credential_chain,
			CHAIN 'sso',
			PROFILE '%s',
			REGION '%s',
			REFRESH %s
		)`, profile, region, refreshStr)

	if _, err := e.db.Exec(query); err != nil {
		return fmt.Errorf("failed to create S3 secret from SSO: %w", err)
	}
	return nil
}

// configureS3WithProfile creates a DuckDB secret using AWS profile credentials
func (e *Engine) configureS3WithProfile(region, profile string, refresh bool) error {
	refreshStr := "auto"
	if !refresh {
		refreshStr = "false"
	}

	var query string
	if profile != "" {
		query = fmt.Sprintf(`
			CREATE OR REPLACE SECRET aws_s3_secret (
				TYPE S3,
				PROVIDER credential_chain,
				CHAIN 'config',
				PROFILE '%s',
				REGION '%s',
				REFRESH %s
			)`, profile, region, refreshStr)
	} else {
		query = fmt.Sprintf(`
			CREATE OR REPLACE SECRET aws_s3_secret (
				TYPE S3,
				PROVIDER credential_chain,
				REGION '%s',
				REFRESH %s
			)`, region, refreshStr)
	}

	if _, err := e.db.Exec(query); err != nil {
		return fmt.Errorf("failed to create S3 secret from profile: %w", err)
	}
	return nil
}

// configureS3WithIAM creates a DuckDB secret using IAM role/instance profile
func (e *Engine) configureS3WithIAM(region string) error {
	query := fmt.Sprintf(`
		CREATE OR REPLACE SECRET aws_s3_secret (
			TYPE S3,
			PROVIDER credential_chain,
			REGION '%s',
			REFRESH auto
		)`, region)

	if _, err := e.db.Exec(query); err != nil {
		return fmt.Errorf("failed to create S3 secret from IAM: %w", err)
	}
	return nil
}

// ConfigureS3 configures DuckDB's S3 extension for object storage access
// This enables DuckDB to read and write Parquet files from/to S3-compatible storage
// Deprecated: Use ConfigureS3Storage instead for more flexible credential options
func (e *Engine) ConfigureS3(region, accessKey, secretKey, endpoint string) error {
	if e.db == nil {
		return fmt.Errorf("database connection not initialized")
	}

	// Set S3 region
	if region != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_region='%s'", region)); err != nil {
			return fmt.Errorf("failed to set S3 region: %w", err)
		}
	}

	// Set S3 access key ID
	if accessKey != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_access_key_id='%s'", accessKey)); err != nil {
			return fmt.Errorf("failed to set S3 access key: %w", err)
		}
	}

	// Set S3 secret access key
	if secretKey != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_secret_access_key='%s'", secretKey)); err != nil {
			return fmt.Errorf("failed to set S3 secret key: %w", err)
		}
	}

	// Set S3 endpoint for S3-compatible services (e.g., MinIO)
	if endpoint != "" {
		if _, err := e.db.Exec(fmt.Sprintf("SET s3_endpoint='%s'", endpoint)); err != nil {
			return fmt.Errorf("failed to set S3 endpoint: %w", err)
		}
		// Use path style for S3-compatible services
		if _, err := e.db.Exec("SET s3_url_style='path'"); err != nil {
			return fmt.Errorf("failed to set S3 URL style: %w", err)
		}
	}

	return nil
}
