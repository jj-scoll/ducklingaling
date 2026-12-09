package engine

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Pre-compiled regex patterns
var (
	// Pattern to extract table name from lake.tablename
	tablePattern = regexp.MustCompile(`\blake\.(\w+)\b`)
)

// asyncCountSemaphore limits concurrent async COUNT queries to prevent goroutine explosion
// When many preview queries run simultaneously, this bounds resource usage
// Limited to 2 to reduce PostgreSQL catalog connection pressure (DuckLake has 64 conn max)
var asyncCountSemaphore = make(chan struct{}, 2) // Allow up to 2 concurrent COUNT queries

// rowBufferPool provides reusable slices for row scanning to reduce GC pressure
// Each pool entry is a []interface{} that can hold column values
var rowBufferPool = sync.Pool{
	New: func() interface{} {
		// Start with capacity for typical column count
		return make([]interface{}, 0, 32)
	},
}

// getRowBuffer gets a row buffer from the pool, sized for the given column count
func getRowBuffer(columnCount int) []interface{} {
	buf := rowBufferPool.Get().([]interface{})
	if cap(buf) < columnCount {
		// Need larger buffer, let the old one be GC'd
		return make([]interface{}, columnCount)
	}
	return buf[:columnCount]
}

// putRowBuffer returns a row buffer to the pool
func putRowBuffer(buf []interface{}) {
	// Clear references to allow GC of values
	for i := range buf {
		buf[i] = nil
	}
	rowBufferPool.Put(buf[:0])
}

// Query represents a SQL query with metadata
type Query struct {
	SQL       string
	StartTime time.Time
}

// ColumnDesc describes a column in a query result
type ColumnDesc struct {
	Name     string
	TypeOID  uint32
	TypeName string
	Length   int
	Nullable bool
}

// QueryResult represents the result of a query execution
type QueryResult struct {
	Columns      []ColumnDesc
	Rows         [][]interface{}
	RowsAffected int64
	CommandTag   string
	TotalRows    int64 // Total rows in table (set when preview limit applied)
	PreviewMode  bool  // True if result was limited by preview mode
}

// PreviewDisplayLimit is the maximum rows fetched for unbounded SELECT queries
// DuckDB-style: we only fetch enough rows for top+bottom preview display
// Users can override with explicit LIMIT for full results
const PreviewDisplayLimit = 41 // 20 top + 1 separator + 20 bottom

// Execute executes a SQL query and returns the result
// It automatically determines whether to use ExecuteQuery or ExecuteExec
func (e *Engine) Execute(ctx context.Context, sql string) (*QueryResult, error) {
	// Rewrite SQL to route DDL/DML through DuckLake catalog
	// This ensures CREATE TABLE, INSERT, etc. go to the lake catalog
	rewrittenSQL := sql
	if e.catalog != nil {
		attachName := e.catalog.GetAttachName()
		rewrittenSQL = RewriteSQL(sql, attachName)
		if rewrittenSQL != sql {
			fmt.Printf("[DEBUG] SQL rewritten: catalog=%s\n  FROM: %s\n  TO:   %s\n", attachName, truncateSQL(sql, 100), truncateSQL(rewrittenSQL, 100))
		}
	}

	// Write buffer interception: Route bufferable INSERTs to staging tables
	// This dramatically improves concurrent write throughput by avoiding
	// per-INSERT Parquet operations
	if e.writeBuffer != nil {
		if tableName, bufferable := IsBufferableInsert(rewrittenSQL); bufferable {
			fmt.Printf("[WRITE_BUFFER] Buffering INSERT for table %s\n", tableName)
			return e.writeBuffer.BufferInsert(ctx, rewrittenSQL, tableName)
		}
	}

	// DuckDB-style preview: For SELECT without LIMIT, only fetch PreviewDisplayLimit rows
	// This dramatically improves performance for "SELECT * FROM big_table" queries
	// Users can add explicit LIMIT to get more rows
	displayLimit := PreviewDisplayLimit
	if e.config.Server.MaxResultRows > 0 && e.config.Server.MaxResultRows < displayLimit {
		displayLimit = e.config.Server.MaxResultRows
	}

	// Check if this is an unbounded SELECT (will have preview limit applied)
	previewApplied := false
	originalSQL := rewrittenSQL
	limitedSQL := AddDefaultLimit(rewrittenSQL, displayLimit)
	if limitedSQL != rewrittenSQL {
		previewApplied = true
		rewrittenSQL = limitedSQL
	}

	// Acquire locks for write operations
	// Strategy: Try row-level locking first (finer granularity), fall back to table-level
	writeTables := ExtractWriteTables(rewrittenSQL)
	var rowUnlock func()
	useTableLock := false

	if len(writeTables) > 0 {
		// Try to extract row-level lock info
		if e.rowLocks != nil {
			table, id, applicable := ExtractRowLockInfo(rewrittenSQL)
			if applicable && id != nil {
				// Row-level lock available - use it
				var err error
				rowUnlock, err = e.rowLocks.LockRow(ctx, table, id)
				if err != nil {
					return nil, fmt.Errorf("failed to acquire row lock: %w", err)
				}
				fmt.Printf("[QUERY] Using row-level lock: table=%q id=%v\n", table, id)
			} else {
				// Can't extract row ID - fall back to table-level lock
				useTableLock = true
				fmt.Printf("[QUERY] No row ID extracted, using table lock: tables=%v\n", writeTables)
			}
		} else {
			useTableLock = true
		}

		// Fall back to table-level locking if row-level not applicable
		if useTableLock && e.tableLocks != nil {
			if err := e.tableLocks.AcquireMultipleLocks(ctx, writeTables); err != nil {
				return nil, fmt.Errorf("failed to acquire table locks: %w", err)
			}
			defer e.tableLocks.ReleaseMultipleLocks(writeTables)
		}
	}

	// Ensure row lock is released after execution
	if rowUnlock != nil {
		defer rowUnlock()
	}

	// Invalidate cache and write buffer for tables being written to
	if len(writeTables) > 0 {
		sqlUpper := strings.ToUpper(strings.TrimSpace(rewrittenSQL))
		isDropTable := strings.HasPrefix(sqlUpper, "DROP TABLE")

		for _, table := range writeTables {
			// Extract table name from lake.tablename format
			tableName := table
			if strings.HasPrefix(table, "lake.") {
				tableName = strings.TrimPrefix(table, "lake.")
			}

			// Invalidate cache
			if e.cache != nil {
				e.cache.Invalidate(tableName)
			}

			// Handle write buffer: flush before DROP, invalidate after
			if e.writeBuffer != nil {
				if isDropTable {
					// Flush pending data before dropping table, then invalidate buffer
					e.writeBuffer.FlushTable(ctx, tableName)
					e.writeBuffer.InvalidateBuffer(tableName)
				}
			}
		}
	}

	// Try to use cache for simple SELECT queries
	if e.cache != nil && isSimpleSelect(rewrittenSQL) {
		if cachedSQL, hit := e.tryCache(rewrittenSQL); hit {
			rewrittenSQL = cachedSQL
		}
	}

	query := &Query{
		SQL:       rewrittenSQL,
		StartTime: time.Now(),
	}

	// Try to execute as a query first (SELECT, SHOW, DESCRIBE, etc.)
	result, err := e.ExecuteQuery(ctx, query)
	if err == nil {
		// If preview limit was applied and we got results at the limit,
		// fire off COUNT(*) async to get total rows for display
		if previewApplied && len(result.Rows) >= displayLimit {
			result.PreviewMode = true
			// Start async COUNT query - don't block on it
			go e.getCountForQueryAsync(ctx, originalSQL, result)
		}
		return result, nil
	}

	// If that fails, try as an exec (INSERT, UPDATE, DELETE, etc.)
	return e.ExecuteExec(ctx, query)
}

// getCountForQueryAsync wraps a SELECT query in COUNT(*) to get total rows asynchronously
// This runs in a goroutine and updates the result when complete
// Uses a semaphore to limit concurrent COUNT queries
func (e *Engine) getCountForQueryAsync(ctx context.Context, sql string, result *QueryResult) {
	// Try to acquire semaphore slot (non-blocking)
	select {
	case asyncCountSemaphore <- struct{}{}:
		// Acquired - ensure we release when done
		defer func() { <-asyncCountSemaphore }()
	default:
		// Too many concurrent COUNT queries, skip this one
		fmt.Printf("[DEBUG] Async COUNT skipped: too many concurrent queries\n")
		return
	}

	// Wrap the original query in a COUNT(*) subquery
	// This is fast in DuckDB as it can use Parquet metadata
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM (%s) AS __count_subquery", strings.TrimSuffix(strings.TrimSpace(sql), ";"))

	var count int64
	err := e.db.QueryRowContext(ctx, countSQL).Scan(&count)
	if err != nil {
		fmt.Printf("[DEBUG] Async COUNT query failed: %v\n", err)
		// Leave TotalRows as 0, which signals count is unavailable
		return
	}

	// Update result with count using atomic store (safe for concurrent reads)
	atomic.StoreInt64(&result.TotalRows, count)
	fmt.Printf("[DEBUG] Async COUNT complete: %d rows\n", count)
}

// isSimpleSelect checks if this is a simple SELECT that could benefit from caching
// Only caches single-table SELECTs from lake.* tables
func isSimpleSelect(sql string) bool {
	sqlUpper := strings.ToUpper(strings.TrimSpace(sql))
	// Must be a SELECT
	if !strings.HasPrefix(sqlUpper, "SELECT") {
		return false
	}
	// Must reference lake.tablename
	if !strings.Contains(sql, "lake.") {
		return false
	}
	// Skip time travel queries - they need DuckLake catalog directly
	// DuckLake syntax: AT (VERSION => n) or AT (TIMESTAMP => ...)
	if strings.Contains(sqlUpper, "AT (VERSION") || strings.Contains(sqlUpper, "AT(VERSION") ||
		strings.Contains(sqlUpper, "AT (TIMESTAMP") || strings.Contains(sqlUpper, "AT(TIMESTAMP") {
		return false
	}
	// Skip complex queries (JOINs, subqueries, CTEs)
	if strings.Contains(sqlUpper, " JOIN ") ||
		strings.Contains(sqlUpper, "WITH ") ||
		strings.Count(sqlUpper, "SELECT") > 1 {
		return false
	}
	return true
}

// tryCache attempts to serve query from cache, returns modified SQL if cache hit
func (e *Engine) tryCache(sql string) (string, bool) {
	// Extract table name from lake.tablename pattern
	matches := tablePattern.FindStringSubmatch(sql)
	if len(matches) < 2 {
		return sql, false
	}
	tableName := matches[1]

	// Check if table is cacheable (no recent writes)
	if !e.cache.IsCacheable(tableName) {
		return sql, false
	}

	// Check cache
	tempTable, hit := e.cache.Get(tableName)
	if hit {
		// Replace lake.tablename with memory.main.temp_table_name
		cachedSQL := tablePattern.ReplaceAllString(sql, tempTable)
		fmt.Printf("[CACHE] Query redirected: lake.%s -> %s\n", tableName, tempTable)
		return cachedSQL, true
	}

	// Cache miss - try to populate cache for next time
	// Do this async to not block the current query
	go func() {
		// Double-check cacheability before populating
		if e.cache.IsCacheable(tableName) {
			if err := e.cache.Put(tableName, 0); err != nil {
				fmt.Printf("[CACHE] Failed to populate cache for %s: %v\n", tableName, err)
			}
		}
	}()

	return sql, false
}

// ExecuteQuery executes a SELECT query and returns rows
func (e *Engine) ExecuteQuery(ctx context.Context, query *Query) (*QueryResult, error) {
	if e.db == nil {
		return nil, fmt.Errorf("database connection not initialized")
	}

	rows, err := e.db.QueryContext(ctx, query.SQL)
	if err != nil {
		return nil, fmt.Errorf("query execution failed: %w", err)
	}
	defer rows.Close()

	// Get column information
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, fmt.Errorf("failed to get column types: %w", err)
	}

	columns := make([]ColumnDesc, len(columnTypes))
	for i, ct := range columnTypes {
		length, _ := ct.Length()
		nullable, _ := ct.Nullable()

		columns[i] = ColumnDesc{
			Name:     ct.Name(),
			TypeName: ct.DatabaseTypeName(),
			TypeOID:  0, // DuckDB doesn't use PostgreSQL OIDs, set to 0
			Length:   int(length),
			Nullable: nullable,
		}
	}

	// Fetch all rows using pooled pointer buffer to reduce allocations
	var allRows [][]interface{}
	numCols := len(columns)

	// Get a reusable buffer for scan pointers (reduces allocation per row)
	valuePtrs := getRowBuffer(numCols)
	defer putRowBuffer(valuePtrs)

	for rows.Next() {
		// Create a slice of interface{} to hold the values (must be unique per row)
		values := make([]interface{}, numCols)
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		allRows = append(allRows, values)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return &QueryResult{
		Columns:      columns,
		Rows:         allRows,
		RowsAffected: int64(len(allRows)),
		CommandTag:   "SELECT",
	}, nil
}

// ExecuteExec executes an INSERT, UPDATE, DELETE or other non-SELECT statement
func (e *Engine) ExecuteExec(ctx context.Context, query *Query) (*QueryResult, error) {
	if e.db == nil {
		return nil, fmt.Errorf("database connection not initialized")
	}

	result, err := e.db.ExecContext(ctx, query.SQL)
	if err != nil {
		return nil, fmt.Errorf("exec execution failed: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to get rows affected: %w", err)
	}

	// Determine command tag from SQL statement
	commandTag := determineCommandTag(query.SQL)

	return &QueryResult{
		Columns:      []ColumnDesc{},
		Rows:         [][]interface{}{},
		RowsAffected: rowsAffected,
		CommandTag:   commandTag,
	}, nil
}

// truncateSQL truncates SQL for logging
func truncateSQL(sql string, maxLen int) string {
	if len(sql) <= maxLen {
		return sql
	}
	return sql[:maxLen] + "..."
}

// determineCommandTag extracts the command type from SQL
func determineCommandTag(sql string) string {
	// Simple implementation - extract first word
	for i, c := range sql {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if i > 0 {
				return sql[:i]
			}
		}
	}
	return "UNKNOWN"
}
