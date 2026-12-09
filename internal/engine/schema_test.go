package engine

import (
	"strings"
	"testing"
)

func TestIsInformationSchemaQuery(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		expected bool
	}{
		{
			name:     "information_schema.tables query",
			sql:      "SELECT * FROM information_schema.tables",
			expected: true,
		},
		{
			name:     "information_schema.columns query",
			sql:      "SELECT * FROM information_schema.columns WHERE table_name = 'users'",
			expected: true,
		},
		{
			name:     "information_schema.schemata query",
			sql:      "SELECT schema_name FROM information_schema.schemata",
			expected: true,
		},
		{
			name:     "JOIN with information_schema",
			sql:      "SELECT t.* FROM mytable t JOIN information_schema.tables ist ON t.name = ist.table_name",
			expected: true,
		},
		{
			name:     "regular table query",
			sql:      "SELECT * FROM users WHERE id = 1",
			expected: false,
		},
		{
			name:     "INSERT statement",
			sql:      "INSERT INTO users (name) VALUES ('test')",
			expected: false,
		},
		{
			name:     "CREATE TABLE statement",
			sql:      "CREATE TABLE test_table (id INTEGER, name VARCHAR)",
			expected: false,
		},
		{
			name:     "case insensitive - uppercase",
			sql:      "SELECT * FROM INFORMATION_SCHEMA.TABLES",
			expected: true,
		},
		{
			name:     "case insensitive - mixed case",
			sql:      "Select * From Information_Schema.Columns",
			expected: true,
		},
		{
			name:     "with leading/trailing whitespace",
			sql:      "  \n  SELECT * FROM information_schema.tables  \t  ",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsInformationSchemaQuery(tt.sql)
			if result != tt.expected {
				t.Errorf("IsInformationSchemaQuery(%q) = %v, expected %v", tt.sql, result, tt.expected)
			}
		})
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected string
	}{
		{
			name:     "nil value",
			value:    nil,
			expected: "NULL",
		},
		{
			name:     "string value",
			value:    "test_table",
			expected: "test_table",
		},
		{
			name:     "byte slice",
			value:    []byte("test_data"),
			expected: "test_data",
		},
		{
			name:     "integer",
			value:    42,
			expected: "42",
		},
		{
			name:     "int32",
			value:    int32(123),
			expected: "123",
		},
		{
			name:     "int64",
			value:    int64(999),
			expected: "999",
		},
		{
			name:     "float64",
			value:    3.14159,
			expected: "3.14159",
		},
		{
			name:     "bool true",
			value:    true,
			expected: "YES",
		},
		{
			name:     "bool false",
			value:    false,
			expected: "NO",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatValue(tt.value)
			if result != tt.expected {
				t.Errorf("formatValue(%v) = %q, expected %q", tt.value, result, tt.expected)
			}
		})
	}
}

func TestFormatTablesResult(t *testing.T) {
	// Test with empty result
	emptyResult := &QueryResult{
		Rows: [][]interface{}{},
	}
	output := formatTablesResult(emptyResult)
	if !strings.Contains(output, "No tables found") {
		t.Errorf("Expected 'No tables found' for empty result, got: %s", output)
	}

	// Test with actual data
	result := &QueryResult{
		Rows: [][]interface{}{
			{"mydb", "public", "users", "BASE TABLE"},
			{"mydb", "public", "posts", "BASE TABLE"},
			{"mydb", "lake", "analytics", "BASE TABLE"},
		},
	}
	output = formatTablesResult(result)

	// Check header is present
	if !strings.Contains(output, "TABLE_CATALOG") {
		t.Error("Expected header to contain TABLE_CATALOG")
	}
	if !strings.Contains(output, "TABLE_SCHEMA") {
		t.Error("Expected header to contain TABLE_SCHEMA")
	}
	if !strings.Contains(output, "TABLE_NAME") {
		t.Error("Expected header to contain TABLE_NAME")
	}
	if !strings.Contains(output, "TABLE_TYPE") {
		t.Error("Expected header to contain TABLE_TYPE")
	}

	// Check data is present
	if !strings.Contains(output, "users") {
		t.Error("Expected output to contain 'users' table")
	}
	if !strings.Contains(output, "posts") {
		t.Error("Expected output to contain 'posts' table")
	}
	if !strings.Contains(output, "analytics") {
		t.Error("Expected output to contain 'analytics' table")
	}

	// Check row count
	if !strings.Contains(output, "(3 rows)") {
		t.Error("Expected output to show '(3 rows)'")
	}
}

func TestFormatColumnsResult(t *testing.T) {
	// Test with empty result
	emptyResult := &QueryResult{
		Rows: [][]interface{}{},
	}
	output := formatColumnsResult(emptyResult)
	if !strings.Contains(output, "No columns found") {
		t.Errorf("Expected 'No columns found' for empty result, got: %s", output)
	}

	// Test with actual data
	// Row format: table_catalog, table_schema, table_name, column_name,
	//             ordinal_position, column_default, is_nullable, data_type, ...
	result := &QueryResult{
		Rows: [][]interface{}{
			{"mydb", "public", "users", "id", 1, nil, "NO", "INTEGER", nil, nil, nil},
			{"mydb", "public", "users", "name", 2, nil, "YES", "VARCHAR", 255, nil, nil},
			{"mydb", "public", "users", "created_at", 3, nil, "NO", "TIMESTAMP", nil, nil, nil},
		},
	}
	output = formatColumnsResult(result)

	// Check header is present
	if !strings.Contains(output, "TABLE_SCHEMA") {
		t.Error("Expected header to contain TABLE_SCHEMA")
	}
	if !strings.Contains(output, "TABLE_NAME") {
		t.Error("Expected header to contain TABLE_NAME")
	}
	if !strings.Contains(output, "COLUMN_NAME") {
		t.Error("Expected header to contain COLUMN_NAME")
	}
	if !strings.Contains(output, "DATA_TYPE") {
		t.Error("Expected header to contain DATA_TYPE")
	}
	if !strings.Contains(output, "IS_NULLABLE") {
		t.Error("Expected header to contain IS_NULLABLE")
	}

	// Check data is present
	if !strings.Contains(output, "id") {
		t.Error("Expected output to contain 'id' column")
	}
	if !strings.Contains(output, "name") {
		t.Error("Expected output to contain 'name' column")
	}
	if !strings.Contains(output, "created_at") {
		t.Error("Expected output to contain 'created_at' column")
	}
	if !strings.Contains(output, "INTEGER") {
		t.Error("Expected output to contain 'INTEGER' data type")
	}
	if !strings.Contains(output, "VARCHAR") {
		t.Error("Expected output to contain 'VARCHAR' data type")
	}

	// Check row count
	if !strings.Contains(output, "(3 rows)") {
		t.Error("Expected output to show '(3 rows)'")
	}
}

func TestSQLTemplates(t *testing.T) {
	// Test that SQL templates are valid and contain expected clauses
	tests := []struct {
		name        string
		template    string
		mustContain []string
	}{
		{
			name:     "TemplateInformationSchemaTables",
			template: TemplateInformationSchemaTables,
			mustContain: []string{
				"SELECT",
				"table_catalog",
				"table_schema",
				"table_name",
				"table_type",
				"FROM information_schema.tables",
				"WHERE table_schema NOT IN",
				"information_schema",
				"pg_catalog",
			},
		},
		{
			name:     "TemplateInformationSchemaColumns",
			template: TemplateInformationSchemaColumns,
			mustContain: []string{
				"SELECT",
				"table_catalog",
				"table_schema",
				"table_name",
				"column_name",
				"ordinal_position",
				"is_nullable",
				"data_type",
				"FROM information_schema.columns",
				"WHERE table_schema NOT IN",
			},
		},
		{
			name:     "TemplateInformationSchemaSchemata",
			template: TemplateInformationSchemaSchemata,
			mustContain: []string{
				"SELECT",
				"catalog_name",
				"schema_name",
				"FROM information_schema.schemata",
				"WHERE schema_name NOT IN",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, mustContain := range tt.mustContain {
				if !strings.Contains(tt.template, mustContain) {
					t.Errorf("Template %s missing expected clause: %q", tt.name, mustContain)
				}
			}
		})
	}
}
