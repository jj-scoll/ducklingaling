package admin

import (
	"sync"
	"time"
)

// QueryHistoryEntry represents a single query execution in the history
type QueryHistoryEntry struct {
	SQL           string        // The SQL query text
	Username      string        // Who ran the query
	Timestamp     time.Time     // When the query was executed
	ExecutionTime time.Duration // How long it took to execute
	RowCount      int           // Number of rows returned
	Success       bool          // Whether the query succeeded
	ErrorMessage  string        // Error message if it failed (empty if success)
}

// QueryHistory maintains a ring buffer of recent query executions
type QueryHistory struct {
	entries []QueryHistoryEntry
	index   int
	size    int
	mu      sync.RWMutex
}

// NewQueryHistory creates a new query history with the specified capacity
// Capacity defines how many queries to keep in memory (default: 100)
func NewQueryHistory(capacity int) *QueryHistory {
	if capacity <= 0 {
		capacity = 100
	}
	return &QueryHistory{
		entries: make([]QueryHistoryEntry, 0, capacity),
		index:   0,
		size:    capacity,
	}
}

// Add records a new query execution to the history
// Uses a ring buffer pattern: when capacity is reached, oldest entries are overwritten
func (qh *QueryHistory) Add(entry QueryHistoryEntry) {
	qh.mu.Lock()
	defer qh.mu.Unlock()

	// If we haven't filled the buffer yet, just append
	if len(qh.entries) < qh.size {
		qh.entries = append(qh.entries, entry)
		qh.index = len(qh.entries)
		return
	}

	// Buffer is full - overwrite oldest entry (ring buffer pattern)
	qh.entries[qh.index%qh.size] = entry
	qh.index++
}

// GetRecent returns the most recent N queries, ordered from newest to oldest
// If n is 0 or negative, returns all entries
// If n exceeds the number of stored entries, returns all entries
func (qh *QueryHistory) GetRecent(n int) []QueryHistoryEntry {
	qh.mu.RLock()
	defer qh.mu.RUnlock()

	if len(qh.entries) == 0 {
		return []QueryHistoryEntry{}
	}

	// Determine how many entries to return
	count := len(qh.entries)
	if n > 0 && n < count {
		count = n
	}

	// Build result slice in reverse chronological order
	result := make([]QueryHistoryEntry, count)

	// Calculate the starting index for most recent entries
	startIdx := qh.index - 1
	if startIdx < 0 {
		startIdx = len(qh.entries) - 1
	}

	for i := 0; i < count; i++ {
		// Calculate actual index in circular buffer
		actualIdx := (startIdx - i) % len(qh.entries)
		if actualIdx < 0 {
			actualIdx += len(qh.entries)
		}
		result[i] = qh.entries[actualIdx]
	}

	return result
}

// GetAll returns all stored query history entries, ordered from newest to oldest
func (qh *QueryHistory) GetAll() []QueryHistoryEntry {
	return qh.GetRecent(0)
}

// Clear removes all entries from the history
func (qh *QueryHistory) Clear() {
	qh.mu.Lock()
	defer qh.mu.Unlock()

	qh.entries = make([]QueryHistoryEntry, 0, qh.size)
	qh.index = 0
}

// Count returns the current number of entries in the history
func (qh *QueryHistory) Count() int {
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	return len(qh.entries)
}
