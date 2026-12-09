package engine

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// TableLockManager provides table-level locking for write operations.
// DuckDB is optimized for OLAP workloads and doesn't handle concurrent
// writes to the same table well. This manager serializes writes per-table
// while allowing concurrent writes to different tables.
type TableLockManager struct {
	mu    sync.Mutex
	locks map[string]*tableLock

	// Configuration
	lockTimeout time.Duration
}

// tableLock represents a lock on a specific table
type tableLock struct {
	mu      sync.Mutex
	table   string
	holders int
	waiters int
}

// NewTableLockManager creates a new table lock manager
func NewTableLockManager(lockTimeout time.Duration) *TableLockManager {
	if lockTimeout <= 0 {
		lockTimeout = 30 * time.Second
	}
	return &TableLockManager{
		locks:       make(map[string]*tableLock),
		lockTimeout: lockTimeout,
	}
}

// AcquireLock acquires a write lock on the specified table.
// Blocks until the lock is acquired or context is cancelled.
func (m *TableLockManager) AcquireLock(ctx context.Context, table string) error {
	// Normalize table name (lowercase for consistency)
	table = normalizeTableName(table)

	// Get or create the lock for this table
	m.mu.Lock()
	lock, ok := m.locks[table]
	if !ok {
		lock = &tableLock{table: table}
		m.locks[table] = lock
	}
	lock.waiters++
	m.mu.Unlock()

	// Try to acquire the lock with timeout
	done := make(chan struct{})
	var acquireErr error

	go func() {
		lock.mu.Lock()
		lock.holders++
		close(done)
	}()

	select {
	case <-done:
		// Lock acquired
		m.mu.Lock()
		lock.waiters--
		m.mu.Unlock()
		return nil
	case <-ctx.Done():
		acquireErr = ctx.Err()
	case <-time.After(m.lockTimeout):
		acquireErr = fmt.Errorf("lock timeout waiting for table %q", table)
	}

	// Failed to acquire - need to clean up
	m.mu.Lock()
	lock.waiters--
	m.mu.Unlock()

	return acquireErr
}

// ReleaseLock releases a write lock on the specified table
func (m *TableLockManager) ReleaseLock(table string) {
	table = normalizeTableName(table)

	m.mu.Lock()
	lock, ok := m.locks[table]
	m.mu.Unlock()

	if !ok {
		return // Lock doesn't exist, nothing to release
	}

	lock.holders--
	lock.mu.Unlock()

	// Clean up if no one is using or waiting for this lock
	m.mu.Lock()
	if lock.holders <= 0 && lock.waiters <= 0 {
		delete(m.locks, table)
	}
	m.mu.Unlock()
}

// AcquireMultipleLocks acquires locks on multiple tables.
// Tables are sorted to prevent deadlocks.
func (m *TableLockManager) AcquireMultipleLocks(ctx context.Context, tables []string) error {
	if len(tables) == 0 {
		return nil
	}

	// Normalize and deduplicate
	tableSet := make(map[string]bool)
	for _, t := range tables {
		tableSet[normalizeTableName(t)] = true
	}

	// Sort tables to prevent deadlocks (always acquire in same order)
	sortedTables := make([]string, 0, len(tableSet))
	for t := range tableSet {
		sortedTables = append(sortedTables, t)
	}
	// Simple sort
	for i := 0; i < len(sortedTables)-1; i++ {
		for j := i + 1; j < len(sortedTables); j++ {
			if sortedTables[i] > sortedTables[j] {
				sortedTables[i], sortedTables[j] = sortedTables[j], sortedTables[i]
			}
		}
	}

	// Acquire locks in order
	acquired := make([]string, 0, len(sortedTables))
	for _, table := range sortedTables {
		if err := m.AcquireLock(ctx, table); err != nil {
			// Release any locks we've already acquired
			for _, t := range acquired {
				m.ReleaseLock(t)
			}
			return err
		}
		acquired = append(acquired, table)
	}

	return nil
}

// ReleaseMultipleLocks releases locks on multiple tables
func (m *TableLockManager) ReleaseMultipleLocks(tables []string) {
	for _, table := range tables {
		m.ReleaseLock(table)
	}
}

// normalizeTableName normalizes a table name for consistent locking
func normalizeTableName(table string) string {
	return strings.ToLower(strings.TrimSpace(table))
}

// SQL parsing patterns for extracting table names
var (
	// Write operation patterns
	insertTablePattern     = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+(\w+(?:\.\w+)?)`)
	updateTablePattern     = regexp.MustCompile(`(?i)\bUPDATE\s+(\w+(?:\.\w+)?)\s+SET`)
	deleteTablePattern     = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+(\w+(?:\.\w+)?)`)
	createTablePatternLock = regexp.MustCompile(`(?i)\bCREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+(?:\.\w+)?)`)
	dropTablePatternLock   = regexp.MustCompile(`(?i)\bDROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?(\w+(?:\.\w+)?)`)
	alterTablePatternLock  = regexp.MustCompile(`(?i)\bALTER\s+TABLE\s+(\w+(?:\.\w+)?)`)
	truncateTablePattern   = regexp.MustCompile(`(?i)\bTRUNCATE\s+(?:TABLE\s+)?(\w+(?:\.\w+)?)`)
)

// ExtractWriteTables extracts table names from SQL that will be written to.
// Returns nil if the SQL is read-only.
func ExtractWriteTables(sql string) []string {
	sql = strings.TrimSpace(sql)

	var tables []string

	// INSERT INTO
	if matches := insertTablePattern.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// UPDATE
	if matches := updateTablePattern.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// DELETE FROM
	if matches := deleteTablePattern.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// CREATE TABLE
	if matches := createTablePatternLock.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// DROP TABLE
	if matches := dropTablePatternLock.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// ALTER TABLE
	if matches := alterTablePatternLock.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	// TRUNCATE
	if matches := truncateTablePattern.FindStringSubmatch(sql); matches != nil {
		tables = append(tables, matches[1])
	}

	return tables
}
