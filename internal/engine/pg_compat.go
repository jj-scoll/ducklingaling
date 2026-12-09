package engine

import (
	"database/sql"
	"fmt"
)

// PostgreSQL compatibility shims for DuckDB
// These macros provide stub implementations of pg_catalog functions
// that PostgreSQL clients (like psql) expect but DuckDB doesn't provide.

// pgCompatShims defines SQL statements to create PostgreSQL-compatible functions
// These are implemented as DuckDB macros that return sensible defaults
var pgCompatShims = []string{
	// pg_get_userbyid - Returns the name of a user given their ID
	// Used by psql's \dt, \l, and other commands to show table/database owners
	// Since DuckDB doesn't have the same user model, we return 'duckdb' as a placeholder
	`CREATE OR REPLACE MACRO pg_catalog.pg_get_userbyid(userid) AS 'duckdb'`,

	// pg_encoding_to_char - Converts encoding ID to encoding name
	// Used by psql's \l command to show database encoding
	`CREATE OR REPLACE MACRO pg_catalog.pg_encoding_to_char(encoding) AS 'UTF8'`,

	// pg_database_size - Returns the size of a database
	// Used by psql's \l+ command
	`CREATE OR REPLACE MACRO pg_catalog.pg_database_size(dbname) AS 0`,

	// pg_size_pretty - Formats a byte size as human-readable string
	// Used with pg_database_size and other size functions
	`CREATE OR REPLACE MACRO pg_catalog.pg_size_pretty(size) AS
		CASE
			WHEN size < 1024 THEN size || ' bytes'
			WHEN size < 1048576 THEN round(size / 1024.0, 1) || ' kB'
			WHEN size < 1073741824 THEN round(size / 1048576.0, 1) || ' MB'
			ELSE round(size / 1073741824.0, 1) || ' GB'
		END`,

	// pg_table_size - Returns the size of a table
	`CREATE OR REPLACE MACRO pg_catalog.pg_table_size(tbl) AS 0`,

	// pg_indexes_size - Returns the size of indexes on a table
	`CREATE OR REPLACE MACRO pg_catalog.pg_indexes_size(tbl) AS 0`,

	// pg_total_relation_size - Returns total size of table including indexes
	`CREATE OR REPLACE MACRO pg_catalog.pg_total_relation_size(tbl) AS 0`,

	// has_table_privilege - Checks if user has privilege on table
	// Always return true since DuckDB doesn't enforce privileges the same way
	`CREATE OR REPLACE MACRO pg_catalog.has_table_privilege(user_id, tbl, priv) AS true`,

	// has_schema_privilege - Checks if user has privilege on schema
	`CREATE OR REPLACE MACRO pg_catalog.has_schema_privilege(user_id, schema, priv) AS true`,

	// has_database_privilege - Checks if user has privilege on database
	`CREATE OR REPLACE MACRO pg_catalog.has_database_privilege(user_id, db, priv) AS true`,

	// current_schemas - Returns list of schemas in search path
	`CREATE OR REPLACE MACRO pg_catalog.current_schemas(include_implicit) AS ['main', 'pg_catalog']`,

	// pg_is_in_recovery - Returns whether server is in recovery mode
	`CREATE OR REPLACE MACRO pg_catalog.pg_is_in_recovery() AS false`,

	// obj_description - Returns description of a database object
	// Used by psql for showing comments on objects
	`CREATE OR REPLACE MACRO pg_catalog.obj_description(oid, catalog) AS NULL`,

	// col_description - Returns description of a column
	`CREATE OR REPLACE MACRO pg_catalog.col_description(table_oid, column_num) AS NULL`,

	// shobj_description - Returns description of a shared object
	`CREATE OR REPLACE MACRO pg_catalog.shobj_description(oid, catalog) AS NULL`,

	// format_type - Formats a type OID and modifier as a type name
	// This is complex in PostgreSQL; we return a simplified version
	`CREATE OR REPLACE MACRO pg_catalog.format_type(type_oid, typemod) AS
		CASE type_oid
			WHEN 16 THEN 'boolean'
			WHEN 20 THEN 'bigint'
			WHEN 21 THEN 'smallint'
			WHEN 23 THEN 'integer'
			WHEN 25 THEN 'text'
			WHEN 700 THEN 'real'
			WHEN 701 THEN 'double precision'
			WHEN 1043 THEN 'character varying'
			WHEN 1082 THEN 'date'
			WHEN 1114 THEN 'timestamp without time zone'
			WHEN 1184 THEN 'timestamp with time zone'
			ELSE 'unknown'
		END`,

	// pg_get_constraintdef - Gets the definition of a constraint
	`CREATE OR REPLACE MACRO pg_catalog.pg_get_constraintdef(constraint_oid, pretty) AS ''`,

	// pg_get_indexdef - Gets the definition of an index
	`CREATE OR REPLACE MACRO pg_catalog.pg_get_indexdef(index_oid, column_num, pretty) AS ''`,

	// array_to_string - Converts array to string (DuckDB has this but psql might expect pg_catalog version)
	`CREATE OR REPLACE MACRO pg_catalog.array_to_string(arr, delim) AS array_to_string(arr, delim)`,
}

// InstallPGCompatShims installs PostgreSQL compatibility macros/functions
// Call this during engine initialization to enable psql compatibility
func InstallPGCompatShims(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database connection cannot be nil")
	}

	for _, shimSQL := range pgCompatShims {
		if _, err := db.Exec(shimSQL); err != nil {
			// Log warning but continue - some shims may fail if already defined
			// or if DuckDB version doesn't support certain syntax
			fmt.Printf("Warning: failed to install pg_compat shim: %v\nSQL: %s\n", err, shimSQL)
		}
	}

	return nil
}

// DropPGCompatShims removes the PostgreSQL compatibility shims
// This is primarily useful for testing
func DropPGCompatShims(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database connection cannot be nil")
	}

	// Drop each macro - note: DuckDB uses DROP MACRO
	dropStatements := []string{
		`DROP MACRO IF EXISTS pg_catalog.pg_get_userbyid`,
		`DROP MACRO IF EXISTS pg_catalog.pg_encoding_to_char`,
		`DROP MACRO IF EXISTS pg_catalog.pg_database_size`,
		`DROP MACRO IF EXISTS pg_catalog.pg_size_pretty`,
		`DROP MACRO IF EXISTS pg_catalog.pg_table_size`,
		`DROP MACRO IF EXISTS pg_catalog.pg_indexes_size`,
		`DROP MACRO IF EXISTS pg_catalog.pg_total_relation_size`,
		`DROP MACRO IF EXISTS pg_catalog.has_table_privilege`,
		`DROP MACRO IF EXISTS pg_catalog.has_schema_privilege`,
		`DROP MACRO IF EXISTS pg_catalog.has_database_privilege`,
		`DROP MACRO IF EXISTS pg_catalog.current_schemas`,
		`DROP MACRO IF EXISTS pg_catalog.pg_is_in_recovery`,
		`DROP MACRO IF EXISTS pg_catalog.obj_description`,
		`DROP MACRO IF EXISTS pg_catalog.col_description`,
		`DROP MACRO IF EXISTS pg_catalog.shobj_description`,
		`DROP MACRO IF EXISTS pg_catalog.format_type`,
		`DROP MACRO IF EXISTS pg_catalog.pg_get_constraintdef`,
		`DROP MACRO IF EXISTS pg_catalog.pg_get_indexdef`,
		`DROP MACRO IF EXISTS pg_catalog.array_to_string`,
	}

	for _, dropSQL := range dropStatements {
		if _, err := db.Exec(dropSQL); err != nil {
			// Ignore errors - macro may not exist
			continue
		}
	}

	return nil
}
