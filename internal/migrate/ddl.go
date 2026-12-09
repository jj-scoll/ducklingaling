package migrate

import (
	"fmt"
	"regexp"
	"strings"
)

// DDLColumnDef represents a column definition in a CREATE TABLE statement
// This is separate from ColumnInfo which is used for reading existing schemas
type DDLColumnDef struct {
	Name        string
	Type        string
	Nullable    bool
	Default     string
	PrimaryKey  bool
	Unique      bool
	Constraints []string
}

// DDLTableSchema represents a complete table schema for DDL generation
// This is separate from TableSchema which is used for reading existing schemas
type DDLTableSchema struct {
	Name        string
	Schema      string
	Columns     []DDLColumnDef
	PrimaryKeys []string
	Constraints []string
}

// TranslateDDL translates a Postgres DDL statement to DuckDB DDL
// Supports CREATE TABLE, CREATE INDEX, and simple type conversions
func TranslateDDL(pgDDL string) (string, error) {
	// Normalize whitespace
	ddl := strings.TrimSpace(pgDDL)

	if ddl == "" {
		return "", fmt.Errorf("empty DDL statement")
	}

	// Check if it's a CREATE TABLE statement
	if strings.HasPrefix(strings.ToUpper(ddl), "CREATE TABLE") {
		return translateCreateTable(ddl)
	}

	// Check if it's a CREATE INDEX statement
	if strings.HasPrefix(strings.ToUpper(ddl), "CREATE INDEX") ||
		strings.HasPrefix(strings.ToUpper(ddl), "CREATE UNIQUE INDEX") {
		return translateCreateIndex(ddl)
	}

	return "", fmt.Errorf("unsupported DDL statement type")
}

// translateCreateTable translates a CREATE TABLE statement
func translateCreateTable(ddl string) (string, error) {
	// Simple regex-based translation for basic CREATE TABLE statements
	// This handles common patterns but may need enhancement for complex DDL

	result := ddl

	// Translate serial types (no auto-increment in DuckDB, becomes plain INTEGER)
	result = regexp.MustCompile(`(?i)\bSERIAL\b`).ReplaceAllString(result, "INTEGER")
	result = regexp.MustCompile(`(?i)\bBIGSERIAL\b`).ReplaceAllString(result, "INTEGER")
	result = regexp.MustCompile(`(?i)\bSMALLSERIAL\b`).ReplaceAllString(result, "INTEGER")

	// Translate text to VARCHAR
	result = regexp.MustCompile(`(?i)\bTEXT\b`).ReplaceAllString(result, "VARCHAR")

	// JSONB → JSON
	result = regexp.MustCompile(`(?i)\bJSONB\b`).ReplaceAllString(result, "JSON")

	// BYTEA → BLOB
	result = regexp.MustCompile(`(?i)\bBYTEA\b`).ReplaceAllString(result, "BLOB")

	// Check for unsupported types
	unsupportedTypes := []string{
		"MONEY", "POINT", "LINE", "LSEG", "BOX", "PATH", "POLYGON", "CIRCLE",
		"INET", "CIDR", "MACADDR", "MACADDR8", "BIT", "VARBIT", "TSVECTOR", "TSQUERY",
		"XML", "PG_LSN", "TXID_SNAPSHOT", "INT4RANGE", "INT8RANGE", "NUMRANGE",
		"TSRANGE", "TSTZRANGE", "DATERANGE",
	}

	upperResult := strings.ToUpper(result)
	for _, unsupportedType := range unsupportedTypes {
		if strings.Contains(upperResult, unsupportedType) {
			return "", fmt.Errorf("unsupported PostgreSQL type: %s", unsupportedType)
		}
	}

	return result, nil
}

// translateCreateIndex translates a CREATE INDEX statement
func translateCreateIndex(ddl string) (string, error) {
	// DuckDB supports basic indexes but syntax is similar to Postgres
	// Most simple CREATE INDEX statements should work as-is
	return ddl, nil
}

// TranslateType translates a single Postgres type to DuckDB equivalent
func TranslateType(pgType string) string {
	// Normalize type (trim whitespace, uppercase for comparison)
	normalized := strings.TrimSpace(pgType)
	upper := strings.ToUpper(normalized)

	// Handle types with parameters (e.g., VARCHAR(255), NUMERIC(10,2))
	// Extract base type and parameters
	baseType := upper
	params := ""
	if idx := strings.Index(upper, "("); idx != -1 {
		baseType = upper[:idx]
		params = normalized[idx:] // Keep original case for parameters
	}

	// Map Postgres types to DuckDB types
	switch baseType {
	// Integer types
	case "SERIAL", "SMALLSERIAL":
		return "INTEGER" // Note: no auto-increment
	case "BIGSERIAL":
		return "INTEGER" // Note: no auto-increment
	case "SMALLINT", "INT2":
		return "SMALLINT"
	case "INTEGER", "INT", "INT4":
		return "INTEGER"
	case "BIGINT", "INT8":
		return "BIGINT"

	// Floating point types
	case "REAL", "FLOAT4":
		return "REAL"
	case "DOUBLE PRECISION", "FLOAT8", "FLOAT":
		return "DOUBLE"

	// Numeric/Decimal
	case "NUMERIC", "DECIMAL":
		return "DECIMAL" + params

	// String types
	case "VARCHAR", "CHARACTER VARYING":
		return "VARCHAR" + params
	case "CHAR", "CHARACTER":
		return "CHAR" + params
	case "TEXT":
		return "VARCHAR" // DuckDB VARCHAR is unlimited like TEXT

	// Boolean
	case "BOOLEAN", "BOOL":
		return "BOOLEAN"

	// Date/Time types
	case "DATE":
		return "DATE"
	case "TIME", "TIME WITHOUT TIME ZONE":
		return "TIME"
	case "TIMETZ", "TIME WITH TIME ZONE":
		return "TIMETZ"
	case "TIMESTAMP", "TIMESTAMP WITHOUT TIME ZONE":
		return "TIMESTAMP"
	case "TIMESTAMPTZ", "TIMESTAMP WITH TIME ZONE":
		return "TIMESTAMPTZ"
	case "INTERVAL":
		return "INTERVAL"

	// Binary types
	case "BYTEA":
		return "BLOB"

	// JSON types
	case "JSON":
		return "JSON"
	case "JSONB":
		return "JSON" // DuckDB has single JSON type

	// UUID
	case "UUID":
		return "UUID"

	// Arrays (DuckDB supports arrays with different syntax)
	default:
		// Handle array types (e.g., INTEGER[], TEXT[])
		if strings.HasSuffix(baseType, "[]") {
			elementType := baseType[:len(baseType)-2]
			translatedElement := TranslateType(elementType)
			return translatedElement + "[]"
		}

		// Return as-is for unknown types (may fail at runtime)
		return normalized
	}
}

// TranslateColumnDef translates a column definition to DuckDB DDL syntax
func TranslateColumnDef(col *DDLColumnDef) string {
	if col == nil {
		return ""
	}

	parts := []string{col.Name}

	// Translate type
	translatedType := TranslateType(col.Type)
	parts = append(parts, translatedType)

	// Handle constraints
	if col.PrimaryKey {
		parts = append(parts, "PRIMARY KEY")
	}

	if col.Unique && !col.PrimaryKey {
		parts = append(parts, "UNIQUE")
	}

	if !col.Nullable {
		parts = append(parts, "NOT NULL")
	}

	if col.Default != "" {
		// Translate DEFAULT value if needed
		defaultValue := translateDefaultValue(col.Default, translatedType)
		if defaultValue != "" {
			parts = append(parts, "DEFAULT", defaultValue)
		}
	}

	// Add any additional constraints
	for _, constraint := range col.Constraints {
		parts = append(parts, constraint)
	}

	return strings.Join(parts, " ")
}

// TranslateColumnInfo converts a ColumnInfo (from schema introspection) to DuckDB DDL syntax
func TranslateColumnInfo(col *ColumnInfo) string {
	if col == nil {
		return ""
	}

	parts := []string{col.Name}

	// Translate type
	translatedType := TranslateType(col.DataType)
	parts = append(parts, translatedType)

	// Handle constraints
	if col.IsPrimaryKey {
		parts = append(parts, "PRIMARY KEY")
	}

	if !col.IsNullable {
		parts = append(parts, "NOT NULL")
	}

	if col.DefaultValue != nil && *col.DefaultValue != "" {
		// Translate DEFAULT value if needed
		defaultValue := translateDefaultValue(*col.DefaultValue, translatedType)
		if defaultValue != "" {
			parts = append(parts, "DEFAULT", defaultValue)
		}
	}

	return strings.Join(parts, " ")
}

// translateDefaultValue translates a Postgres DEFAULT value to DuckDB
func translateDefaultValue(defaultValue, columnType string) string {
	// Handle common Postgres default patterns
	upper := strings.ToUpper(defaultValue)

	// SERIAL defaults (nextval) are not supported in DuckDB
	if strings.Contains(upper, "NEXTVAL") {
		return "" // Remove auto-increment defaults
	}

	// Current timestamp functions
	if upper == "NOW()" || upper == "CURRENT_TIMESTAMP" {
		return "CURRENT_TIMESTAMP"
	}

	// UUID generation
	if strings.Contains(upper, "UUID_GENERATE") || strings.Contains(upper, "GEN_RANDOM_UUID") {
		return "uuid()" // DuckDB's UUID function
	}

	// Return as-is for most cases
	return defaultValue
}

// GenerateCreateTable generates a CREATE TABLE statement from a DDLTableSchema
func GenerateCreateTable(schema *DDLTableSchema, targetSchema string) string {
	if schema == nil {
		return ""
	}

	var builder strings.Builder

	// Build table name with schema if provided
	tableName := schema.Name
	if targetSchema != "" {
		tableName = targetSchema + "." + tableName
	} else if schema.Schema != "" {
		tableName = schema.Schema + "." + schema.Name
	}

	builder.WriteString("CREATE TABLE ")
	builder.WriteString(tableName)
	builder.WriteString(" (\n")

	// Add column definitions
	columnDefs := make([]string, 0, len(schema.Columns))
	for _, col := range schema.Columns {
		colDef := TranslateColumnDef(&col)
		if colDef != "" {
			columnDefs = append(columnDefs, "  "+colDef)
		}
	}

	builder.WriteString(strings.Join(columnDefs, ",\n"))

	// Add table-level constraints
	if len(schema.PrimaryKeys) > 0 {
		builder.WriteString(",\n  PRIMARY KEY (")
		builder.WriteString(strings.Join(schema.PrimaryKeys, ", "))
		builder.WriteString(")")
	}

	for _, constraint := range schema.Constraints {
		builder.WriteString(",\n  ")
		builder.WriteString(constraint)
	}

	builder.WriteString("\n);")

	return builder.String()
}

// GenerateCreateTableFromSchema generates a CREATE TABLE statement from a TableSchema (from introspection)
func GenerateCreateTableFromSchema(schema *TableSchema, targetSchema string) string {
	if schema == nil {
		return ""
	}

	var builder strings.Builder

	// Build table name with schema if provided
	tableName := schema.Name
	if targetSchema != "" {
		tableName = targetSchema + "." + tableName
	} else if schema.Schema != "" {
		tableName = schema.Schema + "." + schema.Name
	}

	builder.WriteString("CREATE TABLE ")
	builder.WriteString(tableName)
	builder.WriteString(" (\n")

	// Add column definitions using TranslateColumnDef for DDLColumnDef
	columnDefs := make([]string, 0, len(schema.Columns))
	for _, col := range schema.Columns {
		colCopy := col // Create copy to avoid pointer issues
		colDef := TranslateColumnDef(&colCopy)
		if colDef != "" {
			columnDefs = append(columnDefs, "  "+colDef)
		}
	}

	builder.WriteString(strings.Join(columnDefs, ",\n"))

	builder.WriteString("\n);")

	return builder.String()
}
