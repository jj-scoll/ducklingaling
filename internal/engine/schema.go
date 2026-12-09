package engine

import (
	"context"
	"fmt"
	"strings"
)

// IsInformationSchemaQuery detects if a query is accessing information_schema
// This helps route queries appropriately and potentially apply special handling
func IsInformationSchemaQuery(sql string) bool {
	// Normalize the SQL for easier matching
	normalized := strings.ToLower(strings.TrimSpace(sql))

	// Check for information_schema references
	return strings.Contains(normalized, "information_schema.tables") ||
		strings.Contains(normalized, "information_schema.columns") ||
		strings.Contains(normalized, "information_schema.schemata") ||
		strings.Contains(normalized, "from information_schema") ||
		strings.Contains(normalized, "join information_schema")
}

// QueryInformationSchemaTables executes a custom query against information_schema.tables
// This is used when clients send their own queries to information_schema
func (e *Engine) QueryInformationSchemaTables(ctx context.Context, sql string) (*QueryResult, error) {
	// Execute the query directly - DuckDB's information_schema is compatible
	result, err := e.ExecuteQuery(ctx, &Query{SQL: sql})
	if err != nil {
		return nil, fmt.Errorf("information_schema.tables query failed: %w", err)
	}

	return result, nil
}

// QueryInformationSchemaColumns executes a custom query against information_schema.columns
// This is used when clients send their own queries to information_schema
func (e *Engine) QueryInformationSchemaColumns(ctx context.Context, sql string) (*QueryResult, error) {
	// Execute the query directly - DuckDB's information_schema is compatible
	result, err := e.ExecuteQuery(ctx, &Query{SQL: sql})
	if err != nil {
		return nil, fmt.Errorf("information_schema.columns query failed: %w", err)
	}

	return result, nil
}

// formatTablesResult converts QueryResult to a human-readable string
// This is primarily for debugging and CLI output
func formatTablesResult(result *QueryResult) string {
	if len(result.Rows) == 0 {
		return "No tables found"
	}

	var sb strings.Builder

	// Header
	sb.WriteString("TABLE_CATALOG | TABLE_SCHEMA | TABLE_NAME | TABLE_TYPE\n")
	sb.WriteString(strings.Repeat("-", 80))
	sb.WriteString("\n")

	// Rows
	for _, row := range result.Rows {
		if len(row) >= 4 {
			catalog := formatValue(row[0])
			schema := formatValue(row[1])
			name := formatValue(row[2])
			tableType := formatValue(row[3])

			sb.WriteString(fmt.Sprintf("%-13s | %-12s | %-10s | %s\n",
				catalog, schema, name, tableType))
		}
	}

	sb.WriteString(fmt.Sprintf("\n(%d rows)\n", len(result.Rows)))
	return sb.String()
}

// formatColumnsResult converts QueryResult to a human-readable string
// This is primarily for debugging and CLI output
func formatColumnsResult(result *QueryResult) string {
	if len(result.Rows) == 0 {
		return "No columns found"
	}

	var sb strings.Builder

	// Header
	sb.WriteString("TABLE_SCHEMA | TABLE_NAME | COLUMN_NAME | DATA_TYPE | IS_NULLABLE\n")
	sb.WriteString(strings.Repeat("-", 100))
	sb.WriteString("\n")

	// Rows
	for _, row := range result.Rows {
		if len(row) >= 8 {
			schema := formatValue(row[1])
			table := formatValue(row[2])
			column := formatValue(row[3])
			dataType := formatValue(row[7])
			nullable := formatValue(row[6])

			sb.WriteString(fmt.Sprintf("%-12s | %-10s | %-11s | %-9s | %s\n",
				schema, table, column, dataType, nullable))
		}
	}

	sb.WriteString(fmt.Sprintf("\n(%d rows)\n", len(result.Rows)))
	return sb.String()
}

// formatValue converts an interface{} value to a string for display
func formatValue(val interface{}) string {
	if val == nil {
		return "NULL"
	}

	switch v := val.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%d", v)
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%v", v)
	case bool:
		if v {
			return "YES"
		}
		return "NO"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// GetInformationSchemaTablesForSchema returns tables for a specific schema
// This is useful for clients that query by schema
func (e *Engine) GetInformationSchemaTablesForSchema(ctx context.Context, schemaName string) (*QueryResult, error) {
	query := fmt.Sprintf(`
		SELECT
			table_catalog,
			table_schema,
			table_name,
			table_type
		FROM information_schema.tables
		WHERE table_schema = '%s'
		ORDER BY table_name
	`, schemaName)

	result, err := e.ExecuteQuery(ctx, &Query{SQL: query})
	if err != nil {
		return nil, fmt.Errorf("failed to query tables for schema %s: %w", schemaName, err)
	}

	return result, nil
}

// GetInformationSchemaColumnsForTable returns columns for a specific table
// This is useful for clients that query by table name
func (e *Engine) GetInformationSchemaColumnsForTable(ctx context.Context, schemaName, tableName string) (*QueryResult, error) {
	query := fmt.Sprintf(`
		SELECT
			table_catalog,
			table_schema,
			table_name,
			column_name,
			ordinal_position,
			column_default,
			is_nullable,
			data_type,
			character_maximum_length,
			numeric_precision,
			numeric_scale
		FROM information_schema.columns
		WHERE table_schema = '%s' AND table_name = '%s'
		ORDER BY ordinal_position
	`, schemaName, tableName)

	result, err := e.ExecuteQuery(ctx, &Query{SQL: query})
	if err != nil {
		return nil, fmt.Errorf("failed to query columns for table %s.%s: %w", schemaName, tableName, err)
	}

	return result, nil
}

// Information schema SQL templates
// These can be used by pgwire layer for direct query substitution

const (
	// TemplateInformationSchemaTables is the SQL template for querying information_schema.tables
	TemplateInformationSchemaTables = `
SELECT
	table_catalog,
	table_schema,
	table_name,
	table_type
FROM information_schema.tables
WHERE table_schema NOT IN ('information_schema', 'pg_catalog')
ORDER BY table_schema, table_name
`

	// TemplateInformationSchemaColumns is the SQL template for querying information_schema.columns
	TemplateInformationSchemaColumns = `
SELECT
	table_catalog,
	table_schema,
	table_name,
	column_name,
	ordinal_position,
	column_default,
	is_nullable,
	data_type,
	character_maximum_length,
	numeric_precision,
	numeric_scale
FROM information_schema.columns
WHERE table_schema NOT IN ('information_schema', 'pg_catalog')
ORDER BY table_schema, table_name, ordinal_position
`

	// TemplateInformationSchemaSchemata is the SQL template for querying information_schema.schemata
	TemplateInformationSchemaSchemata = `
SELECT
	catalog_name,
	schema_name
FROM information_schema.schemata
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
ORDER BY schema_name
`
)
