package migrate

import (
	"context"
	"fmt"
	"strings"

	"github.com/jj-scoll/ducklingaling/internal/engine"
)

// ValidationResult represents the result of a table validation
type ValidationResult struct {
	Table          string
	SourceRows     int64
	TargetRows     int64
	Match          bool
	Checksum       string // For backward compatibility (same as SourceChecksum)
	SourceChecksum string
	TargetChecksum string
}

// ValidateRowCount validates that the row count matches between source and target
func ValidateRowCount(source *PostgresSource, engine *engine.Engine, table string) (*ValidationResult, error) {
	if source == nil {
		return nil, fmt.Errorf("source cannot be nil")
	}
	if engine == nil {
		return nil, fmt.Errorf("engine cannot be nil")
	}
	if table == "" {
		return nil, fmt.Errorf("table name cannot be empty")
	}

	// Parse schema.table if provided
	schema := "public"
	tableName := table
	if strings.Contains(table, ".") {
		parts := strings.SplitN(table, ".", 2)
		schema = parts[0]
		tableName = parts[1]
	}

	// Get source row count from PostgreSQL
	sourceRows, err := getPostgresRowCount(source, schema, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get source row count: %w", err)
	}

	// Get target row count from DuckDB
	targetRows, err := getDuckDBRowCount(engine, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get target row count: %w", err)
	}

	// Create validation result
	result := &ValidationResult{
		Table:      tableName,
		SourceRows: sourceRows,
		TargetRows: targetRows,
		Match:      sourceRows == targetRows,
	}

	return result, nil
}

// ValidateChecksum validates that the data checksum matches between source and target
func ValidateChecksum(source *PostgresSource, engine *engine.Engine, table string) (*ValidationResult, error) {
	if source == nil {
		return nil, fmt.Errorf("source cannot be nil")
	}
	if engine == nil {
		return nil, fmt.Errorf("engine cannot be nil")
	}
	if table == "" {
		return nil, fmt.Errorf("table name cannot be empty")
	}

	// Parse schema.table if provided
	schema := "public"
	tableName := table
	if strings.Contains(table, ".") {
		parts := strings.SplitN(table, ".", 2)
		schema = parts[0]
		tableName = parts[1]
	}

	// Get table schema to know column order
	tableSchema, err := source.GetTableSchema(table)
	if err != nil {
		return nil, fmt.Errorf("failed to get table schema: %w", err)
	}

	// Get source row count and checksum from PostgreSQL
	sourceRows, sourceChecksum, err := getPostgresChecksum(source, schema, tableName, tableSchema.Columns)
	if err != nil {
		return nil, fmt.Errorf("failed to get source checksum: %w", err)
	}

	// Get target row count and checksum from DuckDB
	targetRows, targetChecksum, err := getDuckDBChecksum(engine, tableName, tableSchema.Columns)
	if err != nil {
		return nil, fmt.Errorf("failed to get target checksum: %w", err)
	}

	// Create validation result
	result := &ValidationResult{
		Table:          tableName,
		SourceRows:     sourceRows,
		TargetRows:     targetRows,
		SourceChecksum: sourceChecksum,
		TargetChecksum: targetChecksum,
		Checksum:       sourceChecksum, // For backward compatibility
		Match:          sourceRows == targetRows && sourceChecksum == targetChecksum,
	}

	return result, nil
}

// ValidateAll validates all tables in the list
func ValidateAll(source *PostgresSource, engine *engine.Engine, tables []string, useChecksum bool) ([]ValidationResult, error) {
	if source == nil {
		return nil, fmt.Errorf("source cannot be nil")
	}
	if engine == nil {
		return nil, fmt.Errorf("engine cannot be nil")
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("tables list cannot be empty")
	}

	results := make([]ValidationResult, 0, len(tables))

	for _, table := range tables {
		var result *ValidationResult
		var err error

		if useChecksum {
			result, err = ValidateChecksum(source, engine, table)
		} else {
			result, err = ValidateRowCount(source, engine, table)
		}

		if err != nil {
			return nil, fmt.Errorf("failed to validate table %s: %w", table, err)
		}

		results = append(results, *result)
	}

	return results, nil
}

// getPostgresRowCount gets the row count from PostgreSQL
func getPostgresRowCount(source *PostgresSource, schema, table string) (int64, error) {
	if source.pool == nil {
		return 0, fmt.Errorf("not connected to database")
	}

	ctx := context.Background()

	// Build the COUNT query with proper identifier quoting
	query := fmt.Sprintf(
		"SELECT COUNT(*) FROM %s.%s",
		quoteIdentifier(schema),
		quoteIdentifier(table),
	)

	var count int64
	err := source.pool.QueryRow(ctx, query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count rows: %w", err)
	}

	return count, nil
}

// getDuckDBRowCount gets the row count from DuckDB
func getDuckDBRowCount(engine *engine.Engine, table string) (int64, error) {
	db := engine.DB()
	if db == nil {
		return 0, fmt.Errorf("engine database is nil")
	}

	ctx := context.Background()

	// Query from the lake schema
	query := fmt.Sprintf("SELECT COUNT(*) FROM lake.%s", quoteIdentifier(table))

	var count int64
	err := db.QueryRowContext(ctx, query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count rows: %w", err)
	}

	return count, nil
}

// getPostgresChecksum gets the row count and checksum from PostgreSQL
func getPostgresChecksum(source *PostgresSource, schema, table string, columns []ColumnDef) (int64, string, error) {
	if source.pool == nil {
		return 0, "", fmt.Errorf("not connected to database")
	}

	ctx := context.Background()

	// Build column list - use the order from schema
	// Build concatenated column expression
	// Use COALESCE to handle NULL values consistently
	// Convert all values to text for consistent hashing
	columnExprs := make([]string, len(columns))
	for i, col := range columns {
		columnExprs[i] = fmt.Sprintf("COALESCE(CAST(%s AS TEXT), 'NULL')", quoteIdentifier(col.Name))
	}

	// Build the checksum query
	// We concatenate all column values per row, then aggregate MD5 hashes
	// This approach ensures consistent ordering and handling of NULLs
	query := fmt.Sprintf(`
		SELECT
			COUNT(*) AS row_count,
			MD5(STRING_AGG(row_hash, '' ORDER BY row_hash)) AS checksum
		FROM (
			SELECT MD5(%s) AS row_hash
			FROM %s.%s
		) AS row_hashes
	`,
		strings.Join(columnExprs, " || '|' || "),
		quoteIdentifier(schema),
		quoteIdentifier(table),
	)

	var count int64
	var checksum string
	err := source.pool.QueryRow(ctx, query).Scan(&count, &checksum)
	if err != nil {
		return 0, "", fmt.Errorf("failed to compute checksum: %w", err)
	}

	return count, checksum, nil
}

// getDuckDBChecksum gets the row count and checksum from DuckDB
func getDuckDBChecksum(engine *engine.Engine, table string, columns []ColumnDef) (int64, string, error) {
	db := engine.DB()
	if db == nil {
		return 0, "", fmt.Errorf("engine database is nil")
	}

	ctx := context.Background()

	// Build concatenated column expression
	// Use COALESCE to handle NULL values consistently
	// Convert all values to text for consistent hashing
	columnExprs := make([]string, len(columns))
	for i, col := range columns {
		columnExprs[i] = fmt.Sprintf("COALESCE(CAST(%s AS VARCHAR), 'NULL')", quoteIdentifier(col.Name))
	}

	// Build the checksum query
	// DuckDB uses MD5 function and STRING_AGG for aggregation
	query := fmt.Sprintf(`
		SELECT
			COUNT(*) AS row_count,
			MD5(STRING_AGG(row_hash, '' ORDER BY row_hash)) AS checksum
		FROM (
			SELECT MD5(%s) AS row_hash
			FROM lake.%s
		) AS row_hashes
	`,
		strings.Join(columnExprs, " || '|' || "),
		quoteIdentifier(table),
	)

	var count int64
	var checksum string
	err := db.QueryRowContext(ctx, query).Scan(&count, &checksum)
	if err != nil {
		return 0, "", fmt.Errorf("failed to compute checksum: %w", err)
	}

	return count, checksum, nil
}

// quoteIdentifier quotes a SQL identifier for safe use in queries
func quoteIdentifier(name string) string {
	// Replace any double quotes with escaped double quotes
	escaped := strings.ReplaceAll(name, `"`, `""`)
	return fmt.Sprintf(`"%s"`, escaped)
}
