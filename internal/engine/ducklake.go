package engine

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
)

// Catalog represents a DuckLake catalog configuration
type Catalog struct {
	attachName string
	snapshotID string
	mutex      sync.RWMutex
}

// NewCatalog creates a new Catalog instance
func NewCatalog(attachName, snapshotID string) *Catalog {
	return &Catalog{
		attachName: attachName,
		snapshotID: snapshotID,
	}
}

// GetAttachName returns the catalog attach name
func (c *Catalog) GetAttachName() string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return c.attachName
}

// GetSnapshotID returns the catalog snapshot ID
func (c *Catalog) GetSnapshotID() string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return c.snapshotID
}

// SetSnapshotID updates the catalog snapshot ID
func (c *Catalog) SetSnapshotID(snapshotID string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.snapshotID = snapshotID
}

// LoadDuckLake installs and loads the DuckLake extension
func LoadDuckLake(db *sql.DB) error {
	// Install the ducklake extension
	if _, err := db.Exec("INSTALL ducklake"); err != nil {
		return fmt.Errorf("failed to install ducklake extension: %w", err)
	}

	// Load the ducklake extension
	if _, err := db.Exec("LOAD ducklake"); err != nil {
		return fmt.Errorf("failed to load ducklake extension: %w", err)
	}

	return nil
}

// AttachDuckLake attaches a DuckLake catalog to the database with proper ATTACH SQL
// Supports both SQLite (dev) and Postgres (prod) catalog paths
// connectionPoolLimit: max PostgreSQL connections (default 256 if 0)
// dataInliningRowLimit: max rows to inline in catalog (default 20 if 0)
func AttachDuckLake(db *sql.DB, catalogPath, dataPath, attachName string, connectionPoolLimit, dataInliningRowLimit int) error {
	// Validate inputs
	if catalogPath == "" {
		return fmt.Errorf("catalog path cannot be empty")
	}
	if dataPath == "" {
		return fmt.Errorf("data path cannot be empty")
	}
	if attachName == "" {
		return fmt.Errorf("attach name cannot be empty")
	}

	// Apply defaults
	if connectionPoolLimit <= 0 {
		connectionPoolLimit = 256
	}
	if dataInliningRowLimit <= 0 {
		dataInliningRowLimit = 20
	}

	// Increase PostgreSQL connection pool limit BEFORE attaching DuckLake
	// Default is 64 which is too low for catalogs with many tables (~1.5 connections per table)
	// This must be set before the postgres extension creates its connection pool
	setPoolSQL := fmt.Sprintf("SET pg_connection_limit = %d", connectionPoolLimit)
	if _, err := db.Exec(setPoolSQL); err != nil {
		// Log but don't fail - setting may not exist in older versions
		fmt.Printf("[DUCKLAKE] Warning: failed to set pg_connection_limit: %v\n", err)
	} else {
		fmt.Printf("[DUCKLAKE] PostgreSQL connection pool limit set to %d\n", connectionPoolLimit)
	}

	// Build the ATTACH SQL statement
	// Format: ATTACH 'ducklake:catalog.db' AS lake (DATA_PATH 'data/')
	// Supports both SQLite paths (catalog.db) and Postgres URIs (postgresql://...)
	attachSQL := buildAttachSQL(catalogPath, dataPath, attachName)

	// Execute the ATTACH statement
	if _, err := db.Exec(attachSQL); err != nil {
		return fmt.Errorf("failed to attach catalog: %w", err)
	}

	// Set the lake catalog as the default so users don't need to qualify table names
	useSQL := fmt.Sprintf("USE %s", attachName)
	if _, err := db.Exec(useSQL); err != nil {
		return fmt.Errorf("failed to set default catalog: %w", err)
	}

	// Configure data inlining row limit
	// Small values reduce metadata overhead for small inserts
	setInliningSQL := fmt.Sprintf("CALL ducklake.set_option('data_inlining_row_limit', '%d')", dataInliningRowLimit)
	if _, err := db.Exec(setInliningSQL); err != nil {
		fmt.Printf("[DUCKLAKE] Warning: failed to set data_inlining_row_limit: %v\n", err)
	} else {
		fmt.Printf("[DUCKLAKE] Data inlining row limit set to %d\n", dataInliningRowLimit)
	}

	return nil
}

// buildAttachSQL constructs the ATTACH SQL statement for DuckLake
// Handles both SQLite and Postgres catalog paths
func buildAttachSQL(catalogPath, dataPath, attachName string) string {
	// The ducklake: prefix indicates DuckLake catalog
	// DATA_PATH specifies where Parquet files are stored
	return fmt.Sprintf("ATTACH 'ducklake:%s' AS %s (DATA_PATH '%s')",
		catalogPath, attachName, dataPath)
}

// AttachCatalog attaches a DuckLake catalog to the database
// Deprecated: Use AttachDuckLake instead for more explicit naming
func AttachCatalog(db *sql.DB, catalogPath, dataPath string, connectionPoolLimit, dataInliningRowLimit int) error {
	return AttachDuckLake(db, catalogPath, dataPath, "lake", connectionPoolLimit, dataInliningRowLimit)
}

// DetachCatalog detaches a DuckLake catalog from the database
func DetachCatalog(db *sql.DB, attachName string) error {
	if attachName == "" {
		return fmt.Errorf("attach name cannot be empty")
	}

	query := fmt.Sprintf("DETACH %s", attachName)
	if _, err := db.Exec(query); err != nil {
		return fmt.Errorf("failed to detach catalog: %w", err)
	}

	return nil
}

// ConfigureDuckLakeCompression configures Parquet compression settings for DuckLake writes.
// These settings are persisted in the DuckLake catalog and applied to all subsequent writes.
// If ducklake.set_option is not available (older DuckLake versions), settings are skipped gracefully.
func ConfigureDuckLakeCompression(db *sql.DB, compression string, compressionLevel, rowGroupSize int) error {
	// Helper to try setting an option, returns false if set_option doesn't exist
	trySetOption := func(option, value string) (bool, error) {
		query := fmt.Sprintf("CALL ducklake.set_option('%s', '%s')", option, value)
		_, err := db.Exec(query)
		if err != nil {
			// Check if it's because set_option doesn't exist
			errStr := err.Error()
			if strings.Contains(errStr, "set_option does not exist") ||
				strings.Contains(errStr, "Table Function with name set_option") {
				return false, nil // Function doesn't exist, not an error
			}
			return false, err // Real error
		}
		return true, nil
	}

	// Set compression algorithm if specified
	if compression != "" {
		ok, err := trySetOption("parquet_compression", compression)
		if err != nil {
			return fmt.Errorf("failed to set parquet_compression: %w", err)
		}
		if ok {
			fmt.Printf("[DUCKLAKE] Parquet compression set to %s\n", compression)
		} else {
			fmt.Printf("[DUCKLAKE] ducklake.set_option not available, using default compression settings\n")
			return nil // Skip remaining settings since set_option isn't available
		}
	}

	// Set compression level if specified (and compression is set)
	if compressionLevel > 0 && compression != "" {
		ok, err := trySetOption("parquet_compression_level", fmt.Sprintf("%d", compressionLevel))
		if err != nil {
			return fmt.Errorf("failed to set parquet_compression_level: %w", err)
		}
		if ok {
			fmt.Printf("[DUCKLAKE] Parquet compression level set to %d\n", compressionLevel)
		}
	}

	// Set row group size if specified
	if rowGroupSize > 0 {
		ok, err := trySetOption("parquet_row_group_size", fmt.Sprintf("%d", rowGroupSize))
		if err != nil {
			return fmt.Errorf("failed to set parquet_row_group_size: %w", err)
		}
		if ok {
			fmt.Printf("[DUCKLAKE] Parquet row group size set to %d\n", rowGroupSize)
		}
	}

	return nil
}
