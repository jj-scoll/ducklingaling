package engine

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
)

// RowLockManager provides pseudo row-level locking for write operations.
// Instead of locking entire tables, it locks specific rows identified by
// "table:id" keys. This allows concurrent writes to different rows while
// serializing writes to the same row.
type RowLockManager struct {
	locks       sync.Map // key = "table:id" -> *rowLock
	lockTimeout time.Duration

	// Stats for monitoring
	totalLocks    int64
	totalWaits    int64
	totalTimeouts int64
	activeLocks   int64
}

// rowLock represents a lock on a specific row
type rowLock struct {
	mu      sync.Mutex
	key     string
	holders int32
	created time.Time
}

// NewRowLockManager creates a new row lock manager
func NewRowLockManager(lockTimeout time.Duration) *RowLockManager {
	if lockTimeout <= 0 {
		lockTimeout = 10 * time.Second
	}
	fmt.Printf("[ROW_LOCK] Initialized row lock manager: timeout=%v\n", lockTimeout)
	return &RowLockManager{
		lockTimeout: lockTimeout,
	}
}

// LockRow acquires a lock on a specific row identified by table and id.
// Returns an unlock function that must be called when done.
func (m *RowLockManager) LockRow(ctx context.Context, table string, id interface{}) (func(), error) {
	key := fmt.Sprintf("%s:%v", table, id)
	startTime := time.Now()

	// Get or create lock for this row
	actual, loaded := m.locks.LoadOrStore(key, &rowLock{
		key:     key,
		created: time.Now(),
	})
	lock := actual.(*rowLock)

	if !loaded {
		fmt.Printf("[ROW_LOCK] NEW lock created: key=%q\n", key)
	}

	atomic.AddInt64(&m.totalLocks, 1)

	// Try to acquire with timeout
	done := make(chan struct{})
	go func() {
		lock.mu.Lock()
		atomic.AddInt32(&lock.holders, 1)
		close(done)
	}()

	select {
	case <-done:
		// Lock acquired
		waitTime := time.Since(startTime)
		active := atomic.AddInt64(&m.activeLocks, 1)

		if waitTime > 10*time.Millisecond {
			atomic.AddInt64(&m.totalWaits, 1)
			fmt.Printf("[ROW_LOCK] ACQUIRED (waited): key=%q wait=%v active=%d\n",
				key, waitTime.Round(time.Microsecond), active)
		} else {
			fmt.Printf("[ROW_LOCK] ACQUIRED: key=%q active=%d\n", key, active)
		}

		// Return unlock function
		return func() {
			atomic.AddInt32(&lock.holders, -1)
			lock.mu.Unlock()
			active := atomic.AddInt64(&m.activeLocks, -1)
			fmt.Printf("[ROW_LOCK] RELEASED: key=%q active=%d\n", key, active)
		}, nil

	case <-ctx.Done():
		atomic.AddInt64(&m.totalTimeouts, 1)
		fmt.Printf("[ROW_LOCK] CANCELLED: key=%q reason=context_done wait=%v\n",
			key, time.Since(startTime).Round(time.Microsecond))
		return nil, ctx.Err()

	case <-time.After(m.lockTimeout):
		atomic.AddInt64(&m.totalTimeouts, 1)
		fmt.Printf("[ROW_LOCK] TIMEOUT: key=%q timeout=%v\n", key, m.lockTimeout)
		return nil, fmt.Errorf("row lock timeout waiting for %q", key)
	}
}

// LockRows acquires locks on multiple rows. Returns a single unlock function.
func (m *RowLockManager) LockRows(ctx context.Context, table string, ids []interface{}) (func(), error) {
	if len(ids) == 0 {
		return func() {}, nil
	}

	fmt.Printf("[ROW_LOCK] MULTI_LOCK: table=%q ids=%v\n", table, ids)

	unlocks := make([]func(), 0, len(ids))

	for _, id := range ids {
		unlock, err := m.LockRow(ctx, table, id)
		if err != nil {
			// Release any locks we already acquired
			for _, u := range unlocks {
				u()
			}
			fmt.Printf("[ROW_LOCK] MULTI_LOCK failed: table=%q error=%v\n", table, err)
			return nil, err
		}
		unlocks = append(unlocks, unlock)
	}

	// Return combined unlock function
	return func() {
		for _, u := range unlocks {
			u()
		}
		fmt.Printf("[ROW_LOCK] MULTI_UNLOCK: table=%q count=%d\n", table, len(unlocks))
	}, nil
}

// Stats returns current lock statistics
func (m *RowLockManager) Stats() (total, waits, timeouts, active int64) {
	return atomic.LoadInt64(&m.totalLocks),
		atomic.LoadInt64(&m.totalWaits),
		atomic.LoadInt64(&m.totalTimeouts),
		atomic.LoadInt64(&m.activeLocks)
}

// LogStats logs current statistics
func (m *RowLockManager) LogStats() {
	total, waits, timeouts, active := m.Stats()
	fmt.Printf("[ROW_LOCK] STATS: total=%d waits=%d timeouts=%d active=%d\n",
		total, waits, timeouts, active)
}

// =============================================================================
// SQL Parsing for Row IDs - Dynamic Column Detection
// =============================================================================

var (
	// Pattern to extract table name from UPDATE
	updateTablePatternRowLock = regexp.MustCompile(`(?i)\bUPDATE\s+(\w+(?:\.\w+)?)`)

	// Pattern to extract table name from INSERT
	insertTablePatternRowLock = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+(\w+(?:\.\w+)?)`)

	// Pattern to extract table name from DELETE
	deleteTablePatternRowLock = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+(\w+(?:\.\w+)?)`)

	// Pattern to extract WHERE clause
	whereClausePattern = regexp.MustCompile(`(?i)\bWHERE\s+(.+?)(?:\s+ORDER\s+|\s+LIMIT\s+|\s+GROUP\s+|\s+HAVING\s+|\s*;?\s*$)`)

	// Pattern to extract column = value conditions (handles numbers, strings, and quoted identifiers)
	// Matches: column = 123, column = 'string', column = "string", "column" = value
	conditionPattern = regexp.MustCompile(`(?i)["']?(\w+)["']?\s*=\s*(?:'([^']*)'|"([^"]*)"|(\d+(?:\.\d+)?)|(\w+))`)

	// Pattern to extract INSERT column names
	insertColumnsPattern = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+\w+(?:\.\w+)?\s*\(([^)]+)\)`)

	// Pattern to extract INSERT VALUES
	insertValuesPattern = regexp.MustCompile(`(?i)\bVALUES\s*\(([^)]+)\)`)
)

// ExtractRowLockInfo extracts table name and lock key from a write SQL statement.
// Returns table, lockKey (composite of all WHERE conditions), and whether a row lock is applicable.
func ExtractRowLockInfo(sql string) (table string, id interface{}, applicable bool) {
	// Try UPDATE
	if matches := updateTablePatternRowLock.FindStringSubmatch(sql); matches != nil {
		table = normalizeTableNameForRowLock(matches[1])
		if lockKey := extractWhereConditions(sql); lockKey != "" {
			fmt.Printf("[ROW_LOCK] EXTRACT UPDATE: table=%q key=%s\n", table, lockKey)
			return table, lockKey, true
		}
		fmt.Printf("[ROW_LOCK] EXTRACT UPDATE: table=%q key=none (no WHERE conditions)\n", table)
		return table, nil, false
	}

	// Try INSERT
	if matches := insertTablePatternRowLock.FindStringSubmatch(sql); matches != nil {
		table = normalizeTableNameForRowLock(matches[1])
		if lockKey := extractInsertKey(sql); lockKey != "" {
			fmt.Printf("[ROW_LOCK] EXTRACT INSERT: table=%q key=%s\n", table, lockKey)
			return table, lockKey, true
		}
		fmt.Printf("[ROW_LOCK] EXTRACT INSERT: table=%q key=none (couldn't parse)\n", table)
		return table, nil, false
	}

	// Try DELETE
	if matches := deleteTablePatternRowLock.FindStringSubmatch(sql); matches != nil {
		table = normalizeTableNameForRowLock(matches[1])
		if lockKey := extractWhereConditions(sql); lockKey != "" {
			fmt.Printf("[ROW_LOCK] EXTRACT DELETE: table=%q key=%s\n", table, lockKey)
			return table, lockKey, true
		}
		fmt.Printf("[ROW_LOCK] EXTRACT DELETE: table=%q key=none (no WHERE conditions)\n", table)
		return table, nil, false
	}

	return "", nil, false
}

// extractWhereConditions parses column = value conditions from WHERE clause.
// Uses a priority system to find the best unique identifier:
//  1. record_id (highest priority - the actual row identifier)
//  2. id (generic primary key)
//  3. Other *_id, uuid, pk columns
//  4. Any other columns as fallback
//
// Filters out NULL values since they don't uniquely identify rows.
func extractWhereConditions(sql string) string {
	whereMatch := whereClausePattern.FindStringSubmatch(sql)
	if whereMatch == nil {
		return ""
	}

	whereClause := whereMatch[1]
	conditions := conditionPattern.FindAllStringSubmatch(whereClause, -1)
	if len(conditions) == 0 {
		return ""
	}

	// Categorize columns by priority
	var recordIdPart string           // Priority 1: record_id
	var idPart string                 // Priority 2: id
	otherIdParts := make([]string, 0) // Priority 3: other *_id columns
	otherParts := make([]string, 0)   // Priority 4: non-id columns

	for _, cond := range conditions {
		col := cond[1]
		// Value is in one of the capture groups: single-quoted, double-quoted, numeric, or identifier
		var val string
		switch {
		case cond[2] != "": // single-quoted string
			val = cond[2]
		case cond[3] != "": // double-quoted string
			val = cond[3]
		case cond[4] != "": // numeric
			val = cond[4]
		case cond[5] != "": // identifier/keyword
			val = cond[5]
		}

		// Skip NULL values - they don't uniquely identify rows
		if val == "" || toLower(val) == "null" {
			continue
		}

		part := fmt.Sprintf("%s=%s", col, val)
		colLower := toLower(col)

		// Categorize by priority
		switch {
		case colLower == "record_id":
			recordIdPart = part
		case colLower == "id":
			idPart = part
		case hasSuffix(colLower, "_id") || colLower == "uuid" || colLower == "pk" || hasPrefix(colLower, "pk_"):
			otherIdParts = append(otherIdParts, part)
		default:
			otherParts = append(otherParts, part)
		}
	}

	// Return by priority: record_id > id > other IDs > other columns
	if recordIdPart != "" {
		return recordIdPart
	}
	if idPart != "" {
		return idPart
	}
	if len(otherIdParts) > 0 {
		sortStrings(otherIdParts)
		return joinStrings(otherIdParts, ",")
	}
	if len(otherParts) > 0 {
		sortStrings(otherParts)
		return joinStrings(otherParts, ",")
	}

	return ""
}

// extractInsertKey extracts a lock key from INSERT statement.
// Uses priority system: record_id > id > other *_id columns > first column.
// Filters out NULL values.
func extractInsertKey(sql string) string {
	// Extract column names
	colMatch := insertColumnsPattern.FindStringSubmatch(sql)
	if colMatch == nil {
		return ""
	}
	columns := splitAndTrim(colMatch[1])

	// Extract values
	valMatch := insertValuesPattern.FindStringSubmatch(sql)
	if valMatch == nil {
		return ""
	}
	values := splitAndTrim(valMatch[1])

	if len(columns) != len(values) {
		return ""
	}

	// Categorize by priority
	var recordIdPart string
	var idPart string
	otherIdParts := make([]string, 0)
	var firstColPart string

	for i, col := range columns {
		val := trimQuotes(values[i])

		// Skip NULL values
		if val == "" || toLower(val) == "null" {
			continue
		}

		part := fmt.Sprintf("%s=%s", col, val)
		colLower := toLower(col)

		// Save first non-NULL column as fallback
		if firstColPart == "" {
			firstColPart = part
		}

		// Categorize by priority
		switch {
		case colLower == "record_id":
			recordIdPart = part
		case colLower == "id":
			idPart = part
		case hasSuffix(colLower, "_id") || colLower == "uuid" || colLower == "pk" || hasPrefix(colLower, "pk_"):
			otherIdParts = append(otherIdParts, part)
		}
	}

	// Return by priority: record_id > id > other IDs > first column
	if recordIdPart != "" {
		return recordIdPart
	}
	if idPart != "" {
		return idPart
	}
	if len(otherIdParts) > 0 {
		sortStrings(otherIdParts)
		return joinStrings(otherIdParts, ",")
	}
	if firstColPart != "" {
		return firstColPart
	}

	return ""
}

// Helper functions to avoid importing strings/sort packages
func sortStrings(s []string) {
	for i := 0; i < len(s)-1; i++ {
		for j := i + 1; j < len(s); j++ {
			if s[i] > s[j] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

func joinStrings(s []string, sep string) string {
	if len(s) == 0 {
		return ""
	}
	result := s[0]
	for i := 1; i < len(s); i++ {
		result += sep + s[i]
	}
	return result
}

func splitAndTrim(s string) []string {
	var result []string
	current := ""
	inQuote := false
	quoteChar := byte(0)

	for i := 0; i < len(s); i++ {
		c := s[i]
		if !inQuote && (c == '\'' || c == '"') {
			inQuote = true
			quoteChar = c
			current += string(c)
		} else if inQuote && c == quoteChar {
			inQuote = false
			current += string(c)
		} else if !inQuote && c == ',' {
			trimmed := trimSpace(current)
			if trimmed != "" {
				result = append(result, trimmed)
			}
			current = ""
		} else {
			current += string(c)
		}
	}
	if trimmed := trimSpace(current); trimmed != "" {
		result = append(result, trimmed)
	}
	return result
}

func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

func trimQuotes(s string) string {
	s = trimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + 32
		} else {
			result[i] = c
		}
	}
	return string(result)
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

// normalizeTableNameForRowLock removes catalog/schema prefixes
func normalizeTableNameForRowLock(table string) string {
	// Remove lake. or memory.main. prefixes
	if idx := lastIndex(table, '.'); idx >= 0 {
		return table[idx+1:]
	}
	return table
}

func lastIndex(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}
