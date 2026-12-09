package engine

import (
	"testing"
)

func TestRewriteSQL(t *testing.T) {
	tests := []struct {
		name       string
		sql        string
		attachName string
		want       string
	}{
		// DDL Tests
		{
			name:       "CREATE TABLE",
			sql:        "CREATE TABLE users (id INT, name TEXT)",
			attachName: "lake",
			want:       "CREATE TABLE lake.users (id INT, name TEXT)",
		},
		{
			name:       "CREATE TABLE IF NOT EXISTS",
			sql:        "CREATE TABLE IF NOT EXISTS products (id INT)",
			attachName: "lake",
			want:       "CREATE TABLE IF NOT EXISTS lake.products (id INT)",
		},
		{
			name:       "DROP TABLE",
			sql:        "DROP TABLE users",
			attachName: "lake",
			want:       "DROP TABLE lake.users",
		},
		{
			name:       "DROP TABLE IF EXISTS",
			sql:        "DROP TABLE IF EXISTS products",
			attachName: "lake",
			want:       "DROP TABLE IF EXISTS lake.products",
		},
		{
			name:       "ALTER TABLE",
			sql:        "ALTER TABLE users ADD COLUMN email TEXT",
			attachName: "lake",
			want:       "ALTER TABLE lake.users ADD COLUMN email TEXT",
		},

		// DML Tests - DML is rewritten to use lake catalog
		{
			name:       "INSERT INTO",
			sql:        "INSERT INTO users (id, name) VALUES (1, 'Alice')",
			attachName: "lake",
			want:       "INSERT INTO lake.users (id, name) VALUES (1, 'Alice')",
		},
		{
			name:       "UPDATE",
			sql:        "UPDATE users SET name = 'Bob' WHERE id = 1",
			attachName: "lake",
			want:       "UPDATE lake.users SET name = 'Bob' WHERE id = 1",
		},
		{
			name:       "DELETE FROM",
			sql:        "DELETE FROM users WHERE id = 1",
			attachName: "lake",
			want:       "DELETE FROM lake.users WHERE id = 1",
		},
		{
			name:       "SELECT FROM",
			sql:        "SELECT * FROM users",
			attachName: "lake",
			want:       "SELECT * FROM lake.users",
		},
		{
			name:       "SELECT with JOIN",
			sql:        "SELECT u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id",
			attachName: "lake",
			want:       "SELECT u.name, o.total FROM lake.users u JOIN lake.orders o ON u.id = o.user_id",
		},

		// Already qualified tables (should not rewrite)
		{
			name:       "Already qualified CREATE TABLE",
			sql:        "CREATE TABLE lake.users (id INT)",
			attachName: "lake",
			want:       "CREATE TABLE lake.users (id INT)",
		},
		{
			name:       "Already qualified SELECT",
			sql:        "SELECT * FROM lake.users",
			attachName: "lake",
			want:       "SELECT * FROM lake.users",
		},

		// Empty attach name (should not rewrite)
		{
			name:       "Empty attach name",
			sql:        "SELECT * FROM users",
			attachName: "",
			want:       "SELECT * FROM users",
		},

		// Non-DDL/DML statements (should not rewrite)
		{
			name:       "SHOW statement",
			sql:        "SHOW TABLES",
			attachName: "lake",
			want:       "SHOW TABLES",
		},
		{
			name:       "DESCRIBE statement",
			sql:        "DESCRIBE users",
			attachName: "lake",
			want:       "DESCRIBE users",
		},

		// System functions and tables (should not rewrite)
		{
			name:       "DuckDB function duckdb_databases()",
			sql:        "SELECT * FROM duckdb_databases()",
			attachName: "lake",
			want:       "SELECT * FROM duckdb_databases()",
		},
		{
			name:       "DuckDB function duckdb_tables()",
			sql:        "SELECT * FROM duckdb_tables()",
			attachName: "lake",
			want:       "SELECT * FROM duckdb_tables()",
		},
		{
			name:       "information_schema.tables",
			sql:        "SELECT * FROM information_schema.tables",
			attachName: "lake",
			want:       "SELECT * FROM information_schema.tables",
		},
		{
			name:       "DuckDB function duckdb_functions()",
			sql:        "SELECT * FROM duckdb_functions() WHERE function_name = 'test'",
			attachName: "lake",
			want:       "SELECT * FROM duckdb_functions() WHERE function_name = 'test'",
		},

		// CTE Tests - CTE names should NOT be rewritten
		{
			name:       "CTE simple",
			sql:        "WITH top_users AS (SELECT * FROM users) SELECT * FROM top_users",
			attachName: "lake",
			want:       "WITH top_users AS (SELECT * FROM lake.users) SELECT * FROM top_users",
		},
		{
			name:       "CTE with WHERE clause",
			sql:        "WITH top_users AS (SELECT * FROM users ORDER BY score DESC LIMIT 50) SELECT COUNT(*) FROM top_users WHERE status = 'active'",
			attachName: "lake",
			want:       "WITH top_users AS (SELECT * FROM lake.users ORDER BY score DESC LIMIT 50) SELECT COUNT(*) FROM top_users WHERE status = 'active'",
		},
		{
			name:       "Multiple CTEs",
			sql:        "WITH cte1 AS (SELECT * FROM users), cte2 AS (SELECT * FROM orders) SELECT * FROM cte1 JOIN cte2 ON cte1.id = cte2.user_id",
			attachName: "lake",
			want:       "WITH cte1 AS (SELECT * FROM lake.users), cte2 AS (SELECT * FROM lake.orders) SELECT * FROM cte1 JOIN cte2 ON cte1.id = cte2.user_id",
		},

		// DROP TABLE CASCADE - should strip CASCADE
		{
			name:       "DROP TABLE CASCADE",
			sql:        "DROP TABLE users CASCADE",
			attachName: "lake",
			want:       "DROP TABLE lake.users",
		},
		{
			name:       "DROP TABLE IF EXISTS CASCADE",
			sql:        "DROP TABLE IF EXISTS users CASCADE",
			attachName: "lake",
			want:       "DROP TABLE IF EXISTS lake.users",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RewriteSQL(tt.sql, tt.attachName)
			if got != tt.want {
				t.Errorf("RewriteSQL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsDDL(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"CREATE TABLE", "CREATE TABLE users (id INT)", true},
		{"create table lowercase", "create table users (id INT)", true},
		{"DROP TABLE", "DROP TABLE users", true},
		{"ALTER TABLE", "ALTER TABLE users ADD COLUMN email TEXT", true},
		{"SELECT", "SELECT * FROM users", false},
		{"INSERT", "INSERT INTO users VALUES (1)", false},
		{"SHOW", "SHOW TABLES", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDDL(tt.sql); got != tt.want {
				t.Errorf("isDDL() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsDML(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"SELECT", "SELECT * FROM users", true},
		{"INSERT", "INSERT INTO users VALUES (1)", true},
		{"UPDATE", "UPDATE users SET name = 'Bob'", true},
		{"DELETE", "DELETE FROM users WHERE id = 1", true},
		{"CREATE TABLE", "CREATE TABLE users (id INT)", false},
		{"DROP TABLE", "DROP TABLE users", false},
		{"SHOW", "SHOW TABLES", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDML(tt.sql); got != tt.want {
				t.Errorf("isDML() = %v, want %v", got, tt.want)
			}
		})
	}
}
