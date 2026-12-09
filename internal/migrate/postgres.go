package migrate

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresSource represents a PostgreSQL database source for migration
type PostgresSource struct {
	connString string
	pool       *pgxpool.Pool
}

// ColumnInfo represents metadata about a column from schema introspection
type ColumnInfo struct {
	Name         string
	DataType     string // PostgreSQL type name
	IsNullable   bool
	DefaultValue *string
	IsPrimaryKey bool
	Position     int // Ordinal position in table (1-based)
}

// TableSchema represents the schema of a database table
// Uses DDLTableSchema structure for compatibility with migration code
type TableSchema = DDLTableSchema

// ColumnDef represents a column definition
// Uses DDLColumnDef structure for compatibility with migration code
type ColumnDef = DDLColumnDef

// Row represents a single row of data
// Each value is stored as an interface{} which can be nil
type Row map[string]interface{}

// NewPostgresSource creates a new PostgreSQL source connector
func NewPostgresSource(connString string) (*PostgresSource, error) {
	if connString == "" {
		return nil, fmt.Errorf("connection string cannot be empty")
	}

	return &PostgresSource{
		connString: connString,
	}, nil
}

// Connect establishes a connection to the PostgreSQL database
func (p *PostgresSource) Connect() error {
	ctx := context.Background()

	// Parse connection string and create pool config
	poolConfig, err := pgxpool.ParseConfig(p.connString)
	if err != nil {
		return fmt.Errorf("failed to parse connection string: %w", err)
	}

	// Configure pool for migration workloads
	// Use more connections for parallel table reading
	poolConfig.MaxConns = 10
	poolConfig.MinConns = 2

	// Create connection pool
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Verify connection works
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("failed to ping database: %w", err)
	}

	p.pool = pool
	return nil
}

// Close closes the database connection pool
func (p *PostgresSource) Close() error {
	if p.pool == nil {
		return nil
	}

	p.pool.Close()
	p.pool = nil
	return nil
}

// ListTables returns a list of tables in the specified schema
func (p *PostgresSource) ListTables(schema string) ([]string, error) {
	if p.pool == nil {
		return nil, fmt.Errorf("not connected to database")
	}

	if schema == "" {
		schema = "public"
	}

	ctx := context.Background()

	// Query to list all user tables in the schema
	// Excludes system tables, views, and sequences
	query := `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = $1
		  AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`

	rows, err := p.pool.Query(ctx, query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, fmt.Errorf("failed to scan table name: %w", err)
		}
		tables = append(tables, tableName)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tables: %w", err)
	}

	return tables, nil
}

// GetTableSchema retrieves the schema information for a table
func (p *PostgresSource) GetTableSchema(table string) (*TableSchema, error) {
	if p.pool == nil {
		return nil, fmt.Errorf("not connected to database")
	}

	if table == "" {
		return nil, fmt.Errorf("table name cannot be empty")
	}

	ctx := context.Background()

	// Parse schema.table if provided, otherwise use public schema
	schema := "public"
	tableName := table
	if strings.Contains(table, ".") {
		parts := strings.SplitN(table, ".", 2)
		schema = parts[0]
		tableName = parts[1]
	}

	// Query to get column information
	// Includes data type, nullability, default values, and ordinal position
	query := `
		SELECT
			c.column_name,
			c.data_type,
			c.is_nullable,
			c.column_default,
			c.ordinal_position,
			CASE
				WHEN pk.column_name IS NOT NULL THEN true
				ELSE false
			END AS is_primary_key
		FROM information_schema.columns c
		LEFT JOIN (
			SELECT ku.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage ku
				ON tc.constraint_name = ku.constraint_name
				AND tc.table_schema = ku.table_schema
				AND tc.table_name = ku.table_name
			WHERE tc.constraint_type = 'PRIMARY KEY'
				AND tc.table_schema = $1
				AND tc.table_name = $2
		) pk ON c.column_name = pk.column_name
		WHERE c.table_schema = $1
			AND c.table_name = $2
		ORDER BY c.ordinal_position
	`

	rows, err := p.pool.Query(ctx, query, schema, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query table schema: %w", err)
	}
	defer rows.Close()

	var columnsInfo []ColumnInfo
	var columnDefs []ColumnDef
	var primaryKeys []string

	for rows.Next() {
		var col ColumnInfo
		var isNullable string
		var defaultValue *string

		err := rows.Scan(
			&col.Name,
			&col.DataType,
			&isNullable,
			&defaultValue,
			&col.Position,
			&col.IsPrimaryKey,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan column info: %w", err)
		}

		col.IsNullable = (isNullable == "YES")
		col.DefaultValue = defaultValue

		columnsInfo = append(columnsInfo, col)

		// Convert ColumnInfo to ColumnDef for TableSchema
		colDef := ColumnDef{
			Name:       col.Name,
			Type:       col.DataType,
			Nullable:   col.IsNullable,
			PrimaryKey: col.IsPrimaryKey,
		}
		if col.DefaultValue != nil {
			colDef.Default = *col.DefaultValue
		}
		columnDefs = append(columnDefs, colDef)

		if col.IsPrimaryKey {
			primaryKeys = append(primaryKeys, col.Name)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating columns: %w", err)
	}

	if len(columnDefs) == 0 {
		return nil, fmt.Errorf("table not found or has no columns: %s.%s", schema, tableName)
	}

	return &TableSchema{
		Name:        tableName,
		Schema:      schema,
		Columns:     columnDefs,
		PrimaryKeys: primaryKeys,
		Constraints: []string{},
	}, nil
}

// ReadRows reads rows from a table in batches and returns a channel
// The channel will be closed when all rows have been read or an error occurs
func (p *PostgresSource) ReadRows(table string, batchSize int) (<-chan []Row, error) {
	if p.pool == nil {
		return nil, fmt.Errorf("not connected to database")
	}

	if table == "" {
		return nil, fmt.Errorf("table name cannot be empty")
	}

	if batchSize <= 0 {
		batchSize = 10000 // Default batch size
	}

	// Parse schema.table if provided
	schema := "public"
	tableName := table
	if strings.Contains(table, ".") {
		parts := strings.SplitN(table, ".", 2)
		schema = parts[0]
		tableName = parts[1]
	}

	// Create channel for streaming rows
	rowsChan := make(chan []Row, 1)

	// Start goroutine to read and stream rows
	go func() {
		defer close(rowsChan)

		ctx := context.Background()

		// Get table schema first to know column names
		tableSchema, err := p.GetTableSchema(table)
		if err != nil {
			// Can't return error from goroutine, so we just close the channel
			// Caller should check if channel is closed prematurely
			return
		}

		// Build column names for SELECT query
		var columnNames []string
		for _, col := range tableSchema.Columns {
			columnNames = append(columnNames, pgx.Identifier{col.Name}.Sanitize())
		}

		// Build the SELECT query
		// Use quoted identifiers to handle special characters and reserved words
		query := fmt.Sprintf(
			"SELECT %s FROM %s",
			strings.Join(columnNames, ", "),
			pgx.Identifier{schema, tableName}.Sanitize(),
		)

		// Execute query
		rows, err := p.pool.Query(ctx, query)
		if err != nil {
			return
		}
		defer rows.Close()

		// Read rows in batches
		batch := make([]Row, 0, batchSize)
		for rows.Next() {
			// Get row values
			values, err := rows.Values()
			if err != nil {
				return
			}

			// Create row map
			row := make(Row)
			for i, col := range tableSchema.Columns {
				row[col.Name] = values[i]
			}

			batch = append(batch, row)

			// Send batch when full
			if len(batch) >= batchSize {
				rowsChan <- batch
				batch = make([]Row, 0, batchSize)
			}
		}

		// Send remaining rows
		if len(batch) > 0 {
			rowsChan <- batch
		}

		// Check for errors during iteration
		if err := rows.Err(); err != nil {
			return
		}
	}()

	return rowsChan, nil
}
