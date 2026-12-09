package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// MigrationState tracks the progress of a migration operation
// This allows migrations to be resumed after interruptions
type MigrationState struct {
	// StartedAt is when the migration began
	StartedAt time.Time `json:"started_at"`

	// UpdatedAt is when the state was last updated
	UpdatedAt time.Time `json:"updated_at"`

	// SourceURI is the connection string for the source database
	SourceURI string `json:"source_uri"`

	// TablesCompleted tracks which tables have been fully migrated
	TablesCompleted []string `json:"tables_completed"`

	// CurrentTable is the table currently being migrated
	CurrentTable string `json:"current_table,omitempty"`

	// CurrentOffset is the row offset in the current table
	// This allows resuming from the last batch
	CurrentOffset int64 `json:"current_offset"`

	// TotalTables is the total number of tables to migrate
	TotalTables int `json:"total_tables"`

	// TotalRows is the total number of rows migrated so far
	TotalRows int64 `json:"total_rows"`

	// Errors tracks any errors encountered during migration
	Errors []MigrationError `json:"errors,omitempty"`

	// Metadata stores additional migration information
	Metadata map[string]string `json:"metadata,omitempty"`
}

// MigrationError records an error that occurred during migration
type MigrationError struct {
	// Timestamp when the error occurred
	Timestamp time.Time `json:"timestamp"`

	// Table where the error occurred
	Table string `json:"table"`

	// Offset (row number) where the error occurred
	Offset int64 `json:"offset"`

	// Error message
	Message string `json:"message"`

	// Fatal indicates if this error stopped the migration
	Fatal bool `json:"fatal"`
}

// NewMigrationState creates a new migration state
func NewMigrationState(sourceURI string, totalTables int) *MigrationState {
	now := time.Now()
	return &MigrationState{
		StartedAt:       now,
		UpdatedAt:       now,
		SourceURI:       sourceURI,
		TablesCompleted: make([]string, 0),
		TotalTables:     totalTables,
		TotalRows:       0,
		Errors:          make([]MigrationError, 0),
		Metadata:        make(map[string]string),
	}
}

// IsTableCompleted checks if a table has been fully migrated
func (s *MigrationState) IsTableCompleted(table string) bool {
	for _, t := range s.TablesCompleted {
		if t == table {
			return true
		}
	}
	return false
}

// MarkTableCompleted marks a table as fully migrated
func (s *MigrationState) MarkTableCompleted(table string) {
	if !s.IsTableCompleted(table) {
		s.TablesCompleted = append(s.TablesCompleted, table)
	}
	s.CurrentTable = ""
	s.CurrentOffset = 0
	s.UpdatedAt = time.Now()
}

// SetCurrentProgress updates the current migration position
func (s *MigrationState) SetCurrentProgress(table string, offset int64) {
	s.CurrentTable = table
	s.CurrentOffset = offset
	s.UpdatedAt = time.Now()
}

// AddRows increments the total row count
func (s *MigrationState) AddRows(count int64) {
	s.TotalRows += count
	s.UpdatedAt = time.Now()
}

// AddError records an error encountered during migration
func (s *MigrationState) AddError(table string, offset int64, err error, fatal bool) {
	migErr := MigrationError{
		Timestamp: time.Now(),
		Table:     table,
		Offset:    offset,
		Message:   err.Error(),
		Fatal:     fatal,
	}
	s.Errors = append(s.Errors, migErr)
	s.UpdatedAt = time.Now()
}

// Progress returns the migration progress as a percentage (0-100)
func (s *MigrationState) Progress() float64 {
	if s.TotalTables == 0 {
		return 0
	}
	completed := len(s.TablesCompleted)
	return (float64(completed) / float64(s.TotalTables)) * 100
}

// HasErrors returns true if any errors were encountered
func (s *MigrationState) HasErrors() bool {
	return len(s.Errors) > 0
}

// HasFatalErrors returns true if any fatal errors were encountered
func (s *MigrationState) HasFatalErrors() bool {
	for _, err := range s.Errors {
		if err.Fatal {
			return true
		}
	}
	return false
}

// Save persists the migration state to a JSON file
func (s *MigrationState) Save(path string) error {
	// Ensure the directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create state directory: %w", err)
	}

	// Update the timestamp
	s.UpdatedAt = time.Now()

	// Marshal to JSON with indentation for readability
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	// Write to temporary file first
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	// Atomically rename to final path
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("failed to finalize state file: %w", err)
	}

	return nil
}

// Load reads the migration state from a JSON file
func LoadMigrationState(path string) (*MigrationState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("state file not found: %s", path)
		}
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	var state MigrationState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to unmarshal state: %w", err)
	}

	return &state, nil
}

// StateExists checks if a state file exists at the given path
func StateExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// DeleteState removes a migration state file
func DeleteState(path string) error {
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to delete state file: %w", err)
	}
	return nil
}
