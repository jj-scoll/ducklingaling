package migrate

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jj-scoll/ducklingaling/internal/engine"
)

// Migration orchestrates the migration of data from PostgreSQL to DuckDB
type Migration struct {
	source     *PostgresSource
	engine     *engine.Engine
	state      *MigrationState
	statePath  string
	progressFn func(table string, rows, total int64)
	autoSave   bool
	saveEveryN int64 // Save state every N rows
}

// MigrationOption configures migration behavior
type MigrationOption func(*Migration)

// WithProgress sets a progress callback function
// The callback is called periodically with the current table name,
// number of rows migrated for that table, and total rows migrated
func WithProgress(fn func(table string, rows, total int64)) MigrationOption {
	return func(m *Migration) {
		m.progressFn = fn
	}
}

// WithStatePath sets the path where migration state will be saved
// Defaults to ".ducklingaling-migration.json" in the current directory
func WithStatePath(path string) MigrationOption {
	return func(m *Migration) {
		m.statePath = path
	}
}

// WithAutoSave enables automatic state saving every N rows
// This allows resuming migrations if they are interrupted
func WithAutoSave(saveEveryN int64) MigrationOption {
	return func(m *Migration) {
		m.autoSave = true
		m.saveEveryN = saveEveryN
	}
}

// NewMigration creates a new Migration instance
// The source must be connected before calling this function
// The engine must be initialized and ready to accept writes
func NewMigration(source *PostgresSource, eng *engine.Engine, opts ...MigrationOption) *Migration {
	m := &Migration{
		source:     source,
		engine:     eng,
		statePath:  ".ducklingaling-migration.json",
		autoSave:   true,
		saveEveryN: 10000, // Default: save every 10k rows
	}

	// Apply options
	for _, opt := range opts {
		opt(m)
	}

	return m
}

// Run executes the migration for the specified tables
// If tables is empty, all tables in the source database will be migrated
// batchSize controls how many rows are read and written at a time (only used for row-by-row fallback)
// Prefer RunBulk() for better performance.
func (m *Migration) Run(tables []string, batchSize int) error {
	// If no tables specified, get all tables from source
	if len(tables) == 0 {
		allTables, err := m.source.ListTables("public")
		if err != nil {
			return fmt.Errorf("failed to list tables: %w", err)
		}
		tables = allTables
	}

	// Create new migration state
	m.state = NewMigrationState(m.source.connString, len(tables))
	m.state.Metadata["batch_size"] = fmt.Sprintf("%d", batchSize)

	// Save initial state
	if m.autoSave {
		if err := m.state.Save(m.statePath); err != nil {
			return fmt.Errorf("failed to save initial state: %w", err)
		}
	}

	// Migrate each table
	for _, table := range tables {
		if err := m.migrateTable(table, batchSize, 0); err != nil {
			// Record fatal error and save state
			m.state.AddError(table, 0, err, true)
			if m.autoSave {
				_ = m.state.Save(m.statePath)
			}
			return fmt.Errorf("failed to migrate table %s: %w", table, err)
		}

		// Mark table as completed
		m.state.MarkTableCompleted(table)

		// Save state after each table
		if m.autoSave {
			if err := m.state.Save(m.statePath); err != nil {
				return fmt.Errorf("failed to save state after table %s: %w", table, err)
			}
		}
	}

	// Final state save
	if m.autoSave {
		if err := m.state.Save(m.statePath); err != nil {
			return fmt.Errorf("failed to save final state: %w", err)
		}
	}

	return nil
}

// Resume continues an interrupted migration from saved state
// This reads the state file and resumes from where it left off
func (m *Migration) Resume() error {
	// Load existing state
	state, err := LoadMigrationState(m.statePath)
	if err != nil {
		return fmt.Errorf("failed to load migration state: %w", err)
	}

	m.state = state

	// Check for fatal errors in previous run
	if m.state.HasFatalErrors() {
		return fmt.Errorf("previous migration had fatal errors, cannot resume. Check state file: %s", m.statePath)
	}

	// Determine which tables still need to be migrated
	// We'll need to get the full list of tables from metadata or reconstruct it
	allTables := make([]string, 0)

	// If we have a current table in progress, start with that
	if m.state.CurrentTable != "" {
		allTables = append(allTables, m.state.CurrentTable)
	}

	// Get all tables from source to determine what's left
	sourceTables, err := m.source.ListTables("public")
	if err != nil {
		return fmt.Errorf("failed to list tables for resume: %w", err)
	}

	// Add tables that haven't been completed yet
	for _, table := range sourceTables {
		if !m.state.IsTableCompleted(table) && table != m.state.CurrentTable {
			allTables = append(allTables, table)
		}
	}

	if len(allTables) == 0 {
		return fmt.Errorf("no tables to resume - migration appears to be complete")
	}

	// Get batch size from metadata
	batchSize := 10000 // default
	if batchSizeStr, ok := m.state.Metadata["batch_size"]; ok {
		fmt.Sscanf(batchSizeStr, "%d", &batchSize)
	}

	// Resume migration
	for _, table := range allTables {
		// Determine offset to resume from
		offset := int64(0)
		if table == m.state.CurrentTable {
			offset = m.state.CurrentOffset
		}

		if err := m.migrateTable(table, batchSize, offset); err != nil {
			// Record fatal error and save state
			m.state.AddError(table, offset, err, true)
			if m.autoSave {
				_ = m.state.Save(m.statePath)
			}
			return fmt.Errorf("failed to resume migration for table %s: %w", table, err)
		}

		// Mark table as completed
		m.state.MarkTableCompleted(table)

		// Save state after each table
		if m.autoSave {
			if err := m.state.Save(m.statePath); err != nil {
				return fmt.Errorf("failed to save state after table %s: %w", table, err)
			}
		}
	}

	return nil
}

// migrateTable migrates a single table from source to destination
// offset allows resuming from a specific row (used by Resume)
func (m *Migration) migrateTable(table string, batchSize int, offset int64) error {
	ctx := context.Background()

	// Update state to show we're working on this table
	m.state.SetCurrentProgress(table, offset)

	// Get table schema from source
	schema, err := m.source.GetTableSchema(table)
	if err != nil {
		return fmt.Errorf("failed to get schema for table %s: %w", table, err)
	}

	// Create table in DuckDB if it doesn't exist
	// Note: This is a simplified version. A real implementation would use
	// DDL translation (task T078) to properly convert PostgreSQL types to DuckDB
	if err := m.createTable(ctx, schema); err != nil {
		return fmt.Errorf("failed to create table %s: %w", table, err)
	}

	// Read and insert data in batches
	rowsChan, err := m.source.ReadRows(table, batchSize)
	if err != nil {
		return fmt.Errorf("failed to start reading rows: %w", err)
	}

	tableRowCount := int64(0)
	currentOffset := offset

	for batch := range rowsChan {
		// Skip batches until we reach the resume offset
		if currentOffset > 0 {
			skipRows := int64(len(batch))
			if currentOffset >= skipRows {
				currentOffset -= skipRows
				continue
			}
			// Partial skip - take only the rows after the offset
			batch = batch[currentOffset:]
			currentOffset = 0
		}

		// Insert batch into DuckDB
		if err := m.insertBatch(ctx, table, schema, batch); err != nil {
			return fmt.Errorf("failed to insert batch: %w", err)
		}

		// Update counters
		rowsInBatch := int64(len(batch))
		tableRowCount += rowsInBatch
		m.state.AddRows(rowsInBatch)
		m.state.SetCurrentProgress(table, tableRowCount)

		// Call progress callback if provided
		if m.progressFn != nil {
			m.progressFn(table, tableRowCount, m.state.TotalRows)
		}

		// Auto-save state periodically
		if m.autoSave && m.state.TotalRows%m.saveEveryN == 0 {
			if err := m.state.Save(m.statePath); err != nil {
				// Log warning but don't fail the migration
				fmt.Printf("warning: failed to auto-save state: %v\n", err)
			}
		}
	}

	return nil
}

// createTable creates a table in DuckDB based on PostgreSQL schema
// This is a simplified implementation - full DDL translation is in T078
func (m *Migration) createTable(ctx context.Context, schema *TableSchema) error {
	// Build CREATE TABLE statement
	var columns []string
	for _, col := range schema.Columns {
		colDef := fmt.Sprintf("%s %s", col.Name, m.mapType(col.Type))

		if !col.Nullable {
			colDef += " NOT NULL"
		}

		columns = append(columns, colDef)
	}

	// Use CREATE OR REPLACE to overwrite existing tables during migration
	// Explicitly use lake. prefix for clarity
	createSQL := fmt.Sprintf(
		"CREATE OR REPLACE TABLE lake.%s (%s)",
		schema.Name,
		strings.Join(columns, ", "),
	)

	_, err := m.engine.DB().ExecContext(ctx, createSQL)
	if err != nil {
		return fmt.Errorf("failed to execute CREATE TABLE: %w", err)
	}

	return nil
}

// mapType maps PostgreSQL types to DuckDB types
// This is a simplified mapping - full type mapping is in internal/pgwire/types.go
func (m *Migration) mapType(pgType string) string {
	// Convert to lowercase for comparison
	pgType = strings.ToLower(pgType)

	// Common type mappings
	switch pgType {
	case "integer", "int", "int4":
		return "INTEGER"
	case "bigint", "int8":
		return "BIGINT"
	case "smallint", "int2":
		return "SMALLINT"
	case "serial":
		return "INTEGER"
	case "bigserial":
		return "BIGINT"
	case "text":
		return "TEXT"
	case "varchar", "character varying":
		return "VARCHAR"
	case "char", "character":
		return "VARCHAR"
	case "boolean", "bool":
		return "BOOLEAN"
	case "real", "float4":
		return "REAL"
	case "double precision", "float8":
		return "DOUBLE"
	case "numeric", "decimal":
		return "DECIMAL"
	case "date":
		return "DATE"
	case "timestamp", "timestamp without time zone":
		return "TIMESTAMP"
	case "timestamp with time zone", "timestamptz":
		return "TIMESTAMP WITH TIME ZONE"
	case "time", "time without time zone":
		return "TIME"
	case "bytea":
		return "BLOB"
	case "json", "jsonb":
		return "JSON"
	case "uuid":
		return "UUID"
	default:
		// Default to TEXT for unknown types
		return "TEXT"
	}
}

// insertBatch inserts a batch of rows into DuckDB
func (m *Migration) insertBatch(ctx context.Context, table string, schema *TableSchema, rows []Row) error {
	if len(rows) == 0 {
		return nil
	}

	// Begin transaction for batch insert
	tx, err := m.engine.DB().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Build column list
	var columnNames []string
	for _, col := range schema.Columns {
		columnNames = append(columnNames, col.Name)
	}

	// Build INSERT statement with placeholders
	placeholders := make([]string, len(columnNames))
	for i := range placeholders {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}

	insertSQL := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		table,
		strings.Join(columnNames, ", "),
		strings.Join(placeholders, ", "),
	)

	// Prepare statement
	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		return fmt.Errorf("failed to prepare insert statement: %w", err)
	}
	defer stmt.Close()

	// Insert each row
	for _, row := range rows {
		values := make([]interface{}, len(columnNames))
		for i, colName := range columnNames {
			values[i] = row[colName]
		}

		if _, err := stmt.ExecContext(ctx, values...); err != nil {
			return fmt.Errorf("failed to insert row: %w", err)
		}
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit batch: %w", err)
	}

	return nil
}

// GetState returns the current migration state
// This can be used to check progress or errors
func (m *Migration) GetState() *MigrationState {
	return m.state
}

// GetStatePath returns the path to the state file
func (m *Migration) GetStatePath() string {
	return m.statePath
}

// CleanupState removes the migration state file
// Should be called after a successful migration
func (m *Migration) CleanupState() error {
	return DeleteState(m.statePath)
}

// DefaultStatePath returns the default state file path for a given database
// This can be used to check if a previous migration exists
func DefaultStatePath(dbName string) string {
	if dbName == "" {
		dbName = "default"
	}
	return filepath.Join(".", fmt.Sprintf(".ducklingaling-migration-%s.json", dbName))
}

// RunBulk executes migration using DuckDB's postgres_scanner extension for bulk copying.
// This is significantly faster than row-by-row migration (10-100x for large tables).
// Falls back to Run() if postgres extension cannot be loaded.
func (m *Migration) RunBulk(tables []string) error {
	ctx := context.Background()

	// Install and load postgres extension
	if err := m.loadPostgresExtension(ctx); err != nil {
		fmt.Printf("[MIGRATE] postgres extension unavailable, falling back to row-by-row: %v\n", err)
		return m.Run(tables, 10000)
	}

	// If no tables specified, get all tables from source
	if len(tables) == 0 {
		allTables, err := m.source.ListTables("public")
		if err != nil {
			return fmt.Errorf("failed to list tables: %w", err)
		}
		tables = allTables
	}

	// Create new migration state
	m.state = NewMigrationState(m.source.connString, len(tables))
	m.state.Metadata["method"] = "bulk"

	// Save initial state
	if m.autoSave {
		if err := m.state.Save(m.statePath); err != nil {
			return fmt.Errorf("failed to save initial state: %w", err)
		}
	}

	// Migrate each table using bulk INSERT ... SELECT
	for _, table := range tables {
		if err := m.migrateTableBulk(ctx, table); err != nil {
			// Record fatal error and save state
			m.state.AddError(table, 0, err, true)
			if m.autoSave {
				_ = m.state.Save(m.statePath)
			}
			return fmt.Errorf("failed to bulk migrate table %s: %w", table, err)
		}

		// Mark table as completed
		m.state.MarkTableCompleted(table)

		// Save state after each table
		if m.autoSave {
			if err := m.state.Save(m.statePath); err != nil {
				return fmt.Errorf("failed to save state after table %s: %w", table, err)
			}
		}
	}

	// Final state save
	if m.autoSave {
		if err := m.state.Save(m.statePath); err != nil {
			return fmt.Errorf("failed to save final state: %w", err)
		}
	}

	return nil
}

// loadPostgresExtension installs and loads DuckDB's postgres extension
func (m *Migration) loadPostgresExtension(ctx context.Context) error {
	// Install postgres extension
	if _, err := m.engine.DB().ExecContext(ctx, "INSTALL postgres"); err != nil {
		return fmt.Errorf("failed to install postgres extension: %w", err)
	}

	// Load postgres extension
	if _, err := m.engine.DB().ExecContext(ctx, "LOAD postgres"); err != nil {
		return fmt.Errorf("failed to load postgres extension: %w", err)
	}

	fmt.Println("[MIGRATE] postgres_scanner extension loaded for bulk migration")
	return nil
}

// migrateTableBulk migrates a single table using bulk INSERT ... SELECT FROM postgres_scan
func (m *Migration) migrateTableBulk(ctx context.Context, table string) error {
	fmt.Printf("[MIGRATE] Bulk migrating table: %s\n", table)

	// Update state to show we're working on this table
	m.state.SetCurrentProgress(table, 0)

	// Get table schema from source for DDL
	schema, err := m.source.GetTableSchema(table)
	if err != nil {
		return fmt.Errorf("failed to get schema for table %s: %w", table, err)
	}

	// Create table in DuckDB/DuckLake first
	if err := m.createTable(ctx, schema); err != nil {
		return fmt.Errorf("failed to create table %s: %w", table, err)
	}

	// Determine schema name (default to 'public')
	schemaName := schema.Schema
	if schemaName == "" {
		schemaName = "public"
	}

	// Build column list for ORDER BY (improves Parquet compression)
	// Sort by primary keys first - clusters similar data together
	var orderCols []string
	for _, col := range schema.Columns {
		if col.PrimaryKey {
			orderCols = append(orderCols, col.Name)
		}
	}
	// If no primary keys, use first few columns for ordering
	if len(orderCols) == 0 && len(schema.Columns) > 0 {
		// Use up to first 3 columns for ordering
		maxCols := 3
		if len(schema.Columns) < maxCols {
			maxCols = len(schema.Columns)
		}
		for i := 0; i < maxCols; i++ {
			orderCols = append(orderCols, schema.Columns[i].Name)
		}
	}

	// Build ORDER BY clause with NULLS LAST for better compression
	orderByClause := ""
	if len(orderCols) > 0 {
		var orderParts []string
		for _, col := range orderCols {
			orderParts = append(orderParts, fmt.Sprintf("%s NULLS LAST", col))
		}
		orderByClause = " ORDER BY " + strings.Join(orderParts, ", ")
	}

	// Build the bulk INSERT query using postgres_scan
	// Sorting data improves Parquet compression (clusters similar values, better dictionary/RLE encoding)
	insertSQL := fmt.Sprintf(
		"INSERT INTO lake.%s SELECT * FROM postgres_scan('%s', '%s', '%s')%s",
		table,
		m.source.connString,
		schemaName,
		table,
		orderByClause,
	)

	// Execute the bulk copy
	_, err = m.engine.DB().ExecContext(ctx, insertSQL)
	if err != nil {
		return fmt.Errorf("failed to execute bulk insert: %w", err)
	}

	// Get actual row count from destination table (RowsAffected doesn't work reliably for INSERT...SELECT)
	var rowCount int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM lake.%s", table)
	if err := m.engine.DB().QueryRowContext(ctx, countSQL).Scan(&rowCount); err != nil {
		// Non-fatal - just use 0 for display
		rowCount = 0
	}

	m.state.AddRows(rowCount)
	m.state.SetCurrentProgress(table, rowCount)

	// Call progress callback if provided
	if m.progressFn != nil {
		m.progressFn(table, rowCount, m.state.TotalRows)
	}

	fmt.Printf("[MIGRATE] Bulk migrated %d rows from table: %s\n", rowCount, table)
	return nil
}
