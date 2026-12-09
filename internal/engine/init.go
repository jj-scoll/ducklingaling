package engine

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// InitDatabase performs first-run database initialization
// Checks if DuckLake catalog exists and creates initial setup if needed
// Note: DuckLake extension loading and catalog attachment is handled by NewEngine()
// This function only handles schema initialization and first-run setup
func InitDatabase(e *Engine) error {
	if e == nil {
		return fmt.Errorf("engine cannot be nil")
	}
	if e.db == nil {
		return fmt.Errorf("database connection is not initialized")
	}

	// Create default schema if needed
	// The catalog is already attached by NewEngine()
	if err := ensureDefaultSchema(e.db); err != nil {
		return fmt.Errorf("failed to ensure default schema: %w", err)
	}

	return nil
}

// EnsureExtensions loads required DuckDB extensions
func EnsureExtensions(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database connection cannot be nil")
	}

	// List of required extensions
	// DuckLake extension will be loaded separately via LoadDuckLake
	requiredExtensions := []string{
		"httpfs",  // For remote file access (S3, HTTP)
		"parquet", // For Parquet file support
		"json",    // For JSON data handling
	}

	// Install and load each extension (only if not already loaded)
	for _, ext := range requiredExtensions {
		if err := ensureExtensionLoaded(db, ext); err != nil {
			return fmt.Errorf("failed to ensure %s extension: %w", ext, err)
		}
	}

	return nil
}

// ensureExtensionLoaded checks if an extension is already loaded before installing/loading
// This avoids unnecessary network checks for INSTALL on already-loaded extensions
func ensureExtensionLoaded(db *sql.DB, extName string) error {
	// Check if extension is already loaded
	var loaded bool
	err := db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM duckdb_extensions()
			WHERE extension_name = ? AND loaded = true
		)
	`, extName).Scan(&loaded)

	if err == nil && loaded {
		// Extension already loaded, nothing to do
		return nil
	}

	// Install the extension (idempotent but may check network)
	installQuery := fmt.Sprintf("INSTALL %s", extName)
	if _, err := db.Exec(installQuery); err != nil {
		return fmt.Errorf("failed to install: %w", err)
	}

	// Load the extension
	loadQuery := fmt.Sprintf("LOAD %s", extName)
	if _, err := db.Exec(loadQuery); err != nil {
		return fmt.Errorf("failed to load: %w", err)
	}

	return nil
}

// catalogFileExists checks if a catalog file exists on disk
func catalogFileExists(catalogPath string) (bool, error) {
	if catalogPath == "" {
		return false, fmt.Errorf("catalog path cannot be empty")
	}

	// For SQLite catalogs, check if the file exists
	if _, err := os.Stat(catalogPath); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to stat catalog file: %w", err)
	}

	return true, nil
}

// createInitialSetup creates the necessary directory structure and files
func createInitialSetup(e *Engine) error {
	// Create catalog directory if it doesn't exist
	catalogDir := filepath.Dir(e.catalogPath)
	if catalogDir != "" && catalogDir != "." {
		if err := os.MkdirAll(catalogDir, 0755); err != nil {
			return fmt.Errorf("failed to create catalog directory: %w", err)
		}
	}

	// Create data directory if it doesn't exist
	if e.dataPath != "" {
		if err := os.MkdirAll(e.dataPath, 0755); err != nil {
			return fmt.Errorf("failed to create data directory: %w", err)
		}
	}

	return nil
}

// ensureDefaultSchema creates a default schema if it doesn't exist
func ensureDefaultSchema(db *sql.DB) error {
	// Check if the 'main' schema exists in the lake catalog
	// DuckDB automatically creates a 'main' schema, but we verify it's accessible
	query := "SELECT count(*) FROM lake.information_schema.schemata WHERE schema_name = 'main'"
	var count int
	if err := db.QueryRow(query).Scan(&count); err != nil {
		// If information_schema is not available yet, try to create the schema
		// This might happen on first initialization
		if _, createErr := db.Exec("CREATE SCHEMA IF NOT EXISTS lake.main"); createErr != nil {
			return fmt.Errorf("failed to create default schema: %w", createErr)
		}
		return nil
	}

	// If main schema doesn't exist, create it
	if count == 0 {
		if _, err := db.Exec("CREATE SCHEMA IF NOT EXISTS lake.main"); err != nil {
			return fmt.Errorf("failed to create default schema: %w", err)
		}
	}

	return nil
}
