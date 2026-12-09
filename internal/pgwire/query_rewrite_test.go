package pgwire

import (
	"strings"
	"testing"
)

func TestRewriteForPsql_ListDatabases(t *testing.T) {
	// Test query similar to what psql sends for \l
	testSQL := `SELECT d.datname as "Name",
  pg_catalog.pg_get_userbyid(d.datdba) as "Owner",
  pg_catalog.pg_encoding_to_char(d.encoding) as "Encoding"
FROM pg_catalog.pg_database d`

	result := RewriteForPsql(testSQL)

	t.Logf("Original:\n%s", testSQL)
	t.Logf("Rewritten:\n%s", result)

	// Should be completely replaced with DuckDB query
	if strings.Contains(result, "pg_catalog.pg_database") {
		t.Error("pg_catalog.pg_database should be replaced")
	}
	if !strings.Contains(result, "duckdb_databases()") {
		t.Error("Expected duckdb_databases() in replacement query")
	}
}

func TestRewriteForPsql_ListTables(t *testing.T) {
	// Test query similar to what psql sends for \dt
	testSQL := `SELECT n.nspname as "Schema",
  c.relname as "Name",
  CASE c.relkind WHEN 'r' THEN 'table' END as "Type",
  pg_catalog.pg_get_userbyid(c.relowner) as "Owner"
FROM pg_catalog.pg_class c
LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r','')
ORDER BY 1,2`

	result := RewriteForPsql(testSQL)

	t.Logf("Original:\n%s", testSQL)
	t.Logf("Rewritten:\n%s", result)

	// Should be completely replaced with DuckDB query
	if strings.Contains(result, "pg_catalog.pg_class") {
		t.Error("pg_catalog.pg_class should be replaced")
	}
	if !strings.Contains(result, "duckdb_tables()") {
		t.Error("Expected duckdb_tables() in replacement query")
	}
}

func TestRewriteForPsql_ListSchemas(t *testing.T) {
	// Test query for \dn
	testSQL := `SELECT n.nspname AS "Name",
  pg_catalog.pg_get_userbyid(n.nspowner) AS "Owner"
FROM pg_catalog.pg_namespace n
WHERE n.nspname !~ '^pg_'
ORDER BY 1`

	result := RewriteForPsql(testSQL)

	t.Logf("Original:\n%s", testSQL)
	t.Logf("Rewritten:\n%s", result)

	if strings.Contains(result, "pg_catalog.pg_namespace") {
		t.Error("pg_catalog.pg_namespace should be replaced")
	}
	if !strings.Contains(result, "duckdb_schemas()") {
		t.Error("Expected duckdb_schemas() in replacement query")
	}
}

func TestRewriteForPsql_NoChange(t *testing.T) {
	// Regular query should not be modified
	testSQL := `SELECT * FROM users WHERE id = 1`
	result := RewriteForPsql(testSQL)

	if result != testSQL {
		t.Errorf("Query was modified when it shouldn't be:\nOriginal: %s\nResult: %s", testSQL, result)
	}
}

func TestRewriteForPsql_FunctionRewrite(t *testing.T) {
	// Test function-level rewrite for queries that aren't meta-commands
	testSQL := `SELECT pg_catalog.pg_get_userbyid(123) as owner`

	result := RewriteForPsql(testSQL)

	t.Logf("Original: %s", testSQL)
	t.Logf("Rewritten: %s", result)

	if strings.Contains(result, "pg_get_userbyid") {
		t.Error("pg_get_userbyid should be replaced")
	}
	if !strings.Contains(result, "'duckdb'") {
		t.Error("Expected 'duckdb' replacement")
	}
}
