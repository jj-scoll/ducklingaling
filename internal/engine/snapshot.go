package engine

import (
	"database/sql"
	"fmt"
	"sync"
)

// SnapshotTracker tracks DuckLake snapshot changes for cache invalidation
type SnapshotTracker struct {
	db         *sql.DB
	attachName string
	currentID  int64
	mu         sync.RWMutex
	onChange   func(oldID, newID int64)
}

// SnapshotInfo represents snapshot metadata from ducklake_snapshots()
type SnapshotInfo struct {
	SnapshotID int64
	Timestamp  string
	TableCount int
}

// NewSnapshotTracker creates a new SnapshotTracker instance
func NewSnapshotTracker(db *sql.DB, attachName string) *SnapshotTracker {
	return &SnapshotTracker{
		db:         db,
		attachName: attachName,
		currentID:  0,
	}
}

// GetCurrentSnapshot queries the current snapshot ID from DuckLake
// Uses the ducklake_snapshots() function to get snapshot metadata
func (st *SnapshotTracker) GetCurrentSnapshot() (int64, error) {
	if st.db == nil {
		return 0, fmt.Errorf("database connection is nil")
	}

	// Query snapshot information from DuckLake
	// ducklake_snapshots() returns: snapshot_id, timestamp, table_count
	query := fmt.Sprintf("SELECT snapshot_id FROM ducklake_snapshots('%s') ORDER BY snapshot_id DESC LIMIT 1", st.attachName)

	var snapshotID int64
	err := st.db.QueryRow(query).Scan(&snapshotID)
	if err != nil {
		if err == sql.ErrNoRows {
			// No snapshots yet, return 0
			return 0, nil
		}
		return 0, fmt.Errorf("failed to query snapshot ID: %w", err)
	}

	return snapshotID, nil
}

// GetSnapshotInfo retrieves full snapshot metadata from DuckLake
func (st *SnapshotTracker) GetSnapshotInfo() (*SnapshotInfo, error) {
	if st.db == nil {
		return nil, fmt.Errorf("database connection is nil")
	}

	query := fmt.Sprintf("SELECT snapshot_id, timestamp, table_count FROM ducklake_snapshots('%s') ORDER BY snapshot_id DESC LIMIT 1", st.attachName)

	var info SnapshotInfo
	err := st.db.QueryRow(query).Scan(&info.SnapshotID, &info.Timestamp, &info.TableCount)
	if err != nil {
		if err == sql.ErrNoRows {
			// No snapshots yet, return zero values
			return &SnapshotInfo{SnapshotID: 0, Timestamp: "", TableCount: 0}, nil
		}
		return nil, fmt.Errorf("failed to query snapshot info: %w", err)
	}

	return &info, nil
}

// CheckAndUpdate checks if the snapshot has changed and updates the tracker
// Returns: (changed, newID, error)
// - changed: true if snapshot ID has changed since last check
// - newID: the new snapshot ID
// - error: any error that occurred during the check
func (st *SnapshotTracker) CheckAndUpdate() (bool, int64, error) {
	// Get the current snapshot ID from DuckLake
	newID, err := st.GetCurrentSnapshot()
	if err != nil {
		return false, 0, fmt.Errorf("failed to get current snapshot: %w", err)
	}

	st.mu.Lock()
	oldID := st.currentID
	changed := newID != oldID

	// Update the current snapshot ID
	if changed {
		st.currentID = newID
	}
	st.mu.Unlock()

	// Call the onChange callback if snapshot changed and callback is registered
	if changed && st.onChange != nil {
		st.onChange(oldID, newID)
	}

	return changed, newID, nil
}

// SetOnChange registers a callback function to be called when snapshot changes
// The callback receives the old and new snapshot IDs
func (st *SnapshotTracker) SetOnChange(callback func(oldID, newID int64)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.onChange = callback
}

// GetCurrentID returns the currently tracked snapshot ID without querying the database
func (st *SnapshotTracker) GetCurrentID() int64 {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.currentID
}

// Initialize performs the initial snapshot query to set the baseline
// Should be called once when the tracker is first created
func (st *SnapshotTracker) Initialize() error {
	snapshotID, err := st.GetCurrentSnapshot()
	if err != nil {
		return fmt.Errorf("failed to initialize snapshot tracker: %w", err)
	}

	st.mu.Lock()
	st.currentID = snapshotID
	st.mu.Unlock()

	return nil
}

// Reset resets the tracker to snapshot ID 0
// Useful for testing or recovery scenarios
func (st *SnapshotTracker) Reset() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.currentID = 0
}
