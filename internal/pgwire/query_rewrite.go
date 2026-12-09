package pgwire

import (
	"regexp"
	"strings"
)

// PsqlMetaCommandRewriter intercepts and replaces psql meta-command queries
// with DuckDB-compatible equivalents. Since DuckDB's pg_catalog has different
// schema than PostgreSQL, we need to completely replace certain queries rather
// than just rewriting function calls.
//
// Supported psql meta-commands:
//   \l, \l+          - List databases
//   \dt, \dt+        - List tables
//   \dv, \dv+        - List views
//   \di, \di+        - List indexes
//   \ds, \ds+        - List sequences
//   \dn, \dn+        - List schemas
//   \du, \du+        - List roles/users
//   \db, \db+        - List tablespaces
//   \df, \df+        - List functions
//   \dT, \dT+        - List data types
//   \dx, \dx+        - List extensions
//   \dp, \z          - List privileges
//   \d <table>       - Describe table
//   \dC              - List casts
//   \dD              - List domains
//   \dE              - List foreign tables
//   \dF              - List text search configurations
//   \dg              - List roles (same as \du)
//   \dm              - List materialized views
//   \do              - List operators
//   \dO              - List collations
//   \drds            - List per-database role settings
//   \des             - List foreign servers
//   \deu             - List user mappings
//   \dew             - List foreign-data wrappers
//   \dy              - List event triggers
//   \conninfo        - Connection info

type PsqlMetaCommandRewriter struct{}

// NewPsqlMetaCommandRewriter creates a new rewriter
func NewPsqlMetaCommandRewriter() *PsqlMetaCommandRewriter {
	return &PsqlMetaCommandRewriter{}
}

// RewriteForPsql is the main entry point for query rewriting.
// It first checks if the query is a known psql meta-command query and
// replaces it entirely, then falls back to function-level rewrites.
func RewriteForPsql(sql string) string {
	sqlLower := strings.ToLower(sql)

	// Check for complete query replacements first (psql meta-commands)
	if replacement := getMetaCommandReplacement(sqlLower, sql); replacement != "" {
		return replacement
	}

	// Fall back to function-level rewrites for other pg_catalog queries
	return rewritePgCatalogFunctions(sql)
}

// getMetaCommandReplacement checks if the query matches a psql meta-command
// and returns a complete replacement query for DuckDB
func getMetaCommandReplacement(sqlLower, original string) string {
	// \l, \l+ - List databases (detected by pg_database query)
	if strings.Contains(sqlLower, "pg_catalog.pg_database") {
		return listDatabasesQuery()
	}

	// \dt, \dv, \di, \ds, \dm, \dE - List relations (detected by pg_class)
	if strings.Contains(sqlLower, "pg_catalog.pg_class") &&
		strings.Contains(sqlLower, "pg_catalog.pg_namespace") {
		return handleRelationListQuery(sqlLower)
	}

	// \d <table> - Describe specific table (detected by pg_attribute query)
	if strings.Contains(sqlLower, "pg_catalog.pg_attribute") {
		return describeTableQuery()
	}

	// \dn, \dn+ - List schemas (detected by pg_namespace query without pg_class)
	if strings.Contains(sqlLower, "pg_catalog.pg_namespace") &&
		!strings.Contains(sqlLower, "pg_catalog.pg_class") {
		return listSchemasQuery()
	}

	// \du, \du+, \dg - List roles/users
	if strings.Contains(sqlLower, "pg_catalog.pg_roles") ||
		(strings.Contains(sqlLower, "pg_catalog.pg_user") && !strings.Contains(sqlLower, "pg_get_userbyid")) ||
		strings.Contains(sqlLower, "pg_catalog.pg_authid") {
		return listRolesQuery()
	}

	// \db, \db+ - List tablespaces
	if strings.Contains(sqlLower, "pg_catalog.pg_tablespace") {
		return listTablespacesQuery()
	}

	// \df, \df+ - List functions
	if strings.Contains(sqlLower, "pg_catalog.pg_proc") {
		return listFunctionsQuery()
	}

	// \dT, \dT+ - List data types
	if strings.Contains(sqlLower, "pg_catalog.pg_type") &&
		!strings.Contains(sqlLower, "pg_catalog.pg_class") &&
		!strings.Contains(sqlLower, "pg_catalog.pg_attribute") {
		return listTypesQuery()
	}

	// \dx, \dx+ - List extensions
	if strings.Contains(sqlLower, "pg_catalog.pg_extension") {
		return listExtensionsQuery()
	}

	// \dp, \z - List privileges (access control)
	if strings.Contains(sqlLower, "relacl") ||
		(strings.Contains(sqlLower, "pg_catalog.pg_class") && strings.Contains(sqlLower, "aclexplode")) {
		return listPrivilegesQuery()
	}

	// \dC - List casts
	if strings.Contains(sqlLower, "pg_catalog.pg_cast") {
		return listCastsQuery()
	}

	// \dD - List domains
	if strings.Contains(sqlLower, "pg_catalog.pg_type") &&
		strings.Contains(sqlLower, "typtype") &&
		strings.Contains(sqlLower, "'d'") {
		return listDomainsQuery()
	}

	// \do - List operators
	if strings.Contains(sqlLower, "pg_catalog.pg_operator") {
		return listOperatorsQuery()
	}

	// \dO - List collations
	if strings.Contains(sqlLower, "pg_catalog.pg_collation") {
		return listCollationsQuery()
	}

	// \dF - List text search configurations
	if strings.Contains(sqlLower, "pg_catalog.pg_ts_config") {
		return listTextSearchConfigsQuery()
	}

	// \des - List foreign servers
	if strings.Contains(sqlLower, "pg_catalog.pg_foreign_server") {
		return listForeignServersQuery()
	}

	// \dew - List foreign-data wrappers
	if strings.Contains(sqlLower, "pg_catalog.pg_foreign_data_wrapper") {
		return listForeignDataWrappersQuery()
	}

	// \dy - List event triggers
	if strings.Contains(sqlLower, "pg_catalog.pg_event_trigger") {
		return listEventTriggersQuery()
	}

	// \dL - List procedural languages
	if strings.Contains(sqlLower, "pg_catalog.pg_language") {
		return listLanguagesQuery()
	}

	// \dAc - List access methods
	if strings.Contains(sqlLower, "pg_catalog.pg_am") {
		return listAccessMethodsQuery()
	}

	// \dconfig - List configuration parameters (SHOW ALL)
	if strings.Contains(sqlLower, "pg_catalog.pg_settings") {
		return listSettingsQuery()
	}

	// \encoding - Show client encoding
	if strings.Contains(sqlLower, "pg_catalog.pg_encoding") {
		return showEncodingQuery()
	}

	return ""
}

// handleRelationListQuery determines which type of relation listing query this is
func handleRelationListQuery(sqlLower string) string {
	// Extract the WHERE clause to check what's being filtered
	// The psql queries have CASE statements with all relkinds for display,
	// but the WHERE clause determines what's actually being listed
	whereIdx := strings.Index(sqlLower, "where")
	whereClause := ""
	if whereIdx >= 0 {
		whereClause = sqlLower[whereIdx:]
	}

	// Check for specific relkind patterns in WHERE clause
	// \dt - tables: WHERE c.relkind IN ('r','p','') or WHERE c.relkind = 'r'
	if strings.Contains(whereClause, "relkind") {
		// Check for table-specific patterns
		if regexp.MustCompile(`relkind\s*(in\s*\(\s*'r'|=\s*'r')`).MatchString(whereClause) {
			// Check if it also includes 'p' (partitioned) or 's' (sequence) - still tables
			if !strings.Contains(whereClause, "'v'") && !strings.Contains(whereClause, "'m'") {
				return listTablesQuery()
			}
		}

		// \dv - views: WHERE c.relkind IN ('v','')
		if regexp.MustCompile(`relkind\s*(in\s*\(\s*'v'|=\s*'v')`).MatchString(whereClause) {
			return listViewsQuery()
		}

		// \dm - materialized views: WHERE c.relkind = 'm'
		if regexp.MustCompile(`relkind\s*=\s*'m'`).MatchString(whereClause) {
			return listMaterializedViewsQuery()
		}

		// \di - indexes: WHERE c.relkind = 'i'
		if regexp.MustCompile(`relkind\s*=\s*'i'`).MatchString(whereClause) {
			return listIndexesQuery()
		}

		// \ds - sequences: WHERE c.relkind = 'S'
		if regexp.MustCompile(`(?i)relkind\s*=\s*'s'`).MatchString(whereClause) {
			return listSequencesQuery()
		}

		// \dE - foreign tables: WHERE c.relkind = 'f'
		if regexp.MustCompile(`relkind\s*=\s*'f'`).MatchString(whereClause) {
			return listForeignTablesQuery()
		}

		// \dP - partitioned tables: WHERE c.relkind = 'p' (without 'r')
		if regexp.MustCompile(`relkind\s*=\s*'p'`).MatchString(whereClause) &&
			!strings.Contains(whereClause, "'r'") {
			return listPartitionedTablesQuery()
		}

		// Combined tables and views
		if strings.Contains(whereClause, "'r'") && strings.Contains(whereClause, "'v'") {
			return listTablesAndViewsQuery()
		}
	}

	// Default to listing tables
	return listTablesQuery()
}

// DuckDB-compatible replacement queries for psql meta-commands

func listDatabasesQuery() string {
	// DuckDB equivalent of \l - list attached databases
	return `SELECT
    database_name as "Name",
    'duckdb' as "Owner",
    'UTF8' as "Encoding",
    'en_US.UTF-8' as "Collate",
    'en_US.UTF-8' as "Ctype",
    '' as "Access privileges"
FROM duckdb_databases()
ORDER BY 1`
}

func listTablesQuery() string {
	// DuckDB equivalent of \dt - list tables using duckdb_tables()
	return `SELECT
    schema_name as "Schema",
    table_name as "Name",
    'table' as "Type",
    'duckdb' as "Owner"
FROM duckdb_tables()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
ORDER BY 1, 2`
}

func listViewsQuery() string {
	// DuckDB equivalent of \dv - list views using duckdb_views()
	return `SELECT
    schema_name as "Schema",
    view_name as "Name",
    'view' as "Type",
    'duckdb' as "Owner"
FROM duckdb_views()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
ORDER BY 1, 2`
}

func listIndexesQuery() string {
	// DuckDB equivalent of \di - list indexes
	return `SELECT
    schema_name as "Schema",
    index_name as "Name",
    'index' as "Type",
    'duckdb' as "Owner",
    table_name as "Table"
FROM duckdb_indexes()
ORDER BY 1, 2`
}

func listSequencesQuery() string {
	// DuckDB equivalent of \ds - list sequences using duckdb_sequences()
	return `SELECT
    schema_name as "Schema",
    sequence_name as "Name",
    'sequence' as "Type",
    'duckdb' as "Owner"
FROM duckdb_sequences()
WHERE database_name IN ('lake', 'memory')
ORDER BY 1, 2`
}

func listSchemasQuery() string {
	// DuckDB equivalent of \dn - list schemas using duckdb_schemas()
	return `SELECT
    schema_name as "Name",
    'duckdb' as "Owner"
FROM duckdb_schemas()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
ORDER BY 1`
}

func listRolesQuery() string {
	// DuckDB doesn't have roles - return a placeholder
	return `SELECT
    'duckdb' as "Role name",
    '' as "Attributes",
    '' as "Member of"`
}

func listTablespacesQuery() string {
	// DuckDB doesn't have tablespaces - return default
	return `SELECT
    'duckdb_default' as "Name",
    'duckdb' as "Owner",
    '' as "Location"`
}

func listFunctionsQuery() string {
	// DuckDB equivalent of \df - list functions
	return `SELECT
    schema_name as "Schema",
    function_name as "Name",
    return_type as "Result data type",
    parameters as "Argument data types"
FROM duckdb_functions()
WHERE schema_name NOT IN ('pg_catalog')
ORDER BY 1, 2
LIMIT 100`
}

func listTypesQuery() string {
	// DuckDB equivalent of \dT - list types
	return `SELECT
    type_name as "Name",
    '' as "Schema",
    'duckdb' as "Owner"
FROM duckdb_types()
ORDER BY 1
LIMIT 100`
}

func listExtensionsQuery() string {
	// DuckDB equivalent of \dx - list extensions
	return `SELECT
    extension_name as "Name",
    installed_version as "Version",
    '' as "Schema",
    description as "Description"
FROM duckdb_extensions()
WHERE installed = true
ORDER BY 1`
}

func listPrivilegesQuery() string {
	// DuckDB equivalent of \dp/\z - list access privileges
	// DuckDB doesn't have PostgreSQL-style ACLs, return table info using duckdb_tables()
	return `SELECT
    schema_name as "Schema",
    table_name as "Name",
    'table' as "Type",
    '' as "Access privileges",
    '' as "Column privileges",
    '' as "Policies"
FROM duckdb_tables()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
ORDER BY 1, 2`
}

func listCastsQuery() string {
	// DuckDB equivalent of \dC - list casts
	// DuckDB handles casts internally, return common ones
	return `SELECT
    'implicit' as "Source type",
    'implicit' as "Target type",
    '' as "Function",
    'implicit' as "Implicit?"
LIMIT 0`
}

func listDomainsQuery() string {
	// DuckDB equivalent of \dD - list domains
	// DuckDB doesn't have domains
	return `SELECT
    '' as "Schema",
    '' as "Name",
    '' as "Type",
    '' as "Collation",
    '' as "Nullable",
    '' as "Default",
    '' as "Check"
LIMIT 0`
}

func listOperatorsQuery() string {
	// DuckDB equivalent of \do - list operators
	return `SELECT
    'pg_catalog' as "Schema",
    function_name as "Name",
    return_type as "Result type",
    parameters as "Argument types",
    '' as "Description"
FROM duckdb_functions()
WHERE function_type = 'scalar'
  AND function_name IN ('+', '-', '*', '/', '=', '<>', '<', '>', '<=', '>=', 'AND', 'OR', 'NOT')
ORDER BY 2
LIMIT 50`
}

func listCollationsQuery() string {
	// DuckDB equivalent of \dO - list collations
	return `SELECT
    'pg_catalog' as "Schema",
    'default' as "Name",
    'libc' as "Provider",
    'no' as "Deterministic?",
    'en_US.UTF-8' as "Collate",
    'en_US.UTF-8' as "Ctype"`
}

func listTextSearchConfigsQuery() string {
	// DuckDB equivalent of \dF - list text search configurations
	// DuckDB doesn't have full-text search configs
	return `SELECT
    '' as "Schema",
    '' as "Name",
    '' as "Description"
LIMIT 0`
}

func listForeignServersQuery() string {
	// DuckDB equivalent of \des - list foreign servers
	// DuckDB doesn't have foreign servers in the PostgreSQL sense
	return `SELECT
    '' as "Name",
    '' as "Owner",
    '' as "Foreign-data wrapper"
LIMIT 0`
}

func listForeignDataWrappersQuery() string {
	// DuckDB equivalent of \dew - list foreign-data wrappers
	return `SELECT
    '' as "Name",
    '' as "Owner",
    '' as "Handler",
    '' as "Validator"
LIMIT 0`
}

func listEventTriggersQuery() string {
	// DuckDB equivalent of \dy - list event triggers
	return `SELECT
    '' as "Name",
    '' as "Event",
    '' as "Owner",
    '' as "Enabled",
    '' as "Function",
    '' as "Tags"
LIMIT 0`
}

func listLanguagesQuery() string {
	// DuckDB equivalent of \dL - list procedural languages
	return `SELECT
    'sql' as "Name",
    'duckdb' as "Owner",
    'yes' as "Trusted",
    '' as "Description"`
}

func listAccessMethodsQuery() string {
	// DuckDB equivalent of \dAc - list access methods
	return `SELECT
    'heap' as "Name",
    'TABLE' as "Type",
    '' as "Handler",
    '' as "Description"`
}

func listSettingsQuery() string {
	// DuckDB equivalent of \dconfig / SHOW ALL
	return `SELECT
    name as "Setting",
    value as "Value",
    description as "Description"
FROM duckdb_settings()
ORDER BY 1`
}

func showEncodingQuery() string {
	// DuckDB equivalent of \encoding
	return `SELECT 'UTF8' as "server_encoding"`
}

func listMaterializedViewsQuery() string {
	// DuckDB equivalent of \dm - list materialized views
	// DuckDB doesn't have materialized views as a separate type
	return `SELECT
    table_schema as "Schema",
    table_name as "Name",
    'materialized view' as "Type",
    'duckdb' as "Owner"
FROM information_schema.tables
WHERE table_type = 'VIEW'
  AND table_schema NOT IN ('information_schema', 'pg_catalog')
LIMIT 0`
}

func listForeignTablesQuery() string {
	// DuckDB equivalent of \dE - list foreign tables
	return `SELECT
    '' as "Schema",
    '' as "Name",
    '' as "Server",
    '' as "FDW options"
LIMIT 0`
}

func listPartitionedTablesQuery() string {
	// DuckDB equivalent of \dP - list partitioned tables
	// DuckDB doesn't have PostgreSQL-style partitioning
	return `SELECT
    '' as "Schema",
    '' as "Name",
    '' as "Owner",
    '' as "Partitioning"
LIMIT 0`
}

func listTablesAndViewsQuery() string {
	// Combined listing of tables and views using duckdb_tables() and duckdb_views()
	return `SELECT
    schema_name as "Schema",
    table_name as "Name",
    'table' as "Type",
    'duckdb' as "Owner"
FROM duckdb_tables()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
UNION ALL
SELECT
    schema_name as "Schema",
    view_name as "Name",
    'view' as "Type",
    'duckdb' as "Owner"
FROM duckdb_views()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
  AND internal = false
ORDER BY 1, 2`
}

func describeTableQuery() string {
	// DuckDB equivalent of \d <table> - describe table structure using duckdb_columns()
	// This is a fallback; ideally we'd parse the table name from the original query
	return `SELECT
    column_name as "Column",
    data_type as "Type",
    CASE WHEN is_nullable THEN 'yes' ELSE 'no' END as "Nullable",
    column_default as "Default"
FROM duckdb_columns()
WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
  AND database_name IN ('lake', 'memory')
ORDER BY table_name, column_index`
}

// rewritePgCatalogFunctions handles function-level rewrites for queries
// that weren't completely replaced
func rewritePgCatalogFunctions(sql string) string {
	sqlLower := strings.ToLower(sql)

	// Quick check - if no pg_catalog functions, return as-is
	if !strings.Contains(sqlLower, "pg_get_userbyid") &&
		!strings.Contains(sqlLower, "pg_encoding_to_char") &&
		!strings.Contains(sqlLower, "has_database_privilege") &&
		!strings.Contains(sqlLower, "has_table_privilege") &&
		!strings.Contains(sqlLower, "has_schema_privilege") &&
		!strings.Contains(sqlLower, "pg_tablespace_location") &&
		!strings.Contains(sqlLower, "shobj_description") &&
		!strings.Contains(sqlLower, "obj_description") &&
		!strings.Contains(sqlLower, "col_description") &&
		!strings.Contains(sqlLower, "pg_is_in_recovery") &&
		!strings.Contains(sqlLower, "pg_table_size") &&
		!strings.Contains(sqlLower, "pg_size_pretty") &&
		!strings.Contains(sqlLower, "pg_indexes_size") &&
		!strings.Contains(sqlLower, "pg_total_relation_size") &&
		!strings.Contains(sqlLower, "current_setting") &&
		!strings.Contains(sqlLower, "array_to_string") {
		return sql
	}

	result := sql

	// pg_get_userbyid -> 'duckdb'
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_get_userbyid\s*\([^)]+\)`).
		ReplaceAllString(result, "'duckdb'")
	result = regexp.MustCompile(`(?i)\bpg_get_userbyid\s*\([^)]+\)`).
		ReplaceAllString(result, "'duckdb'")

	// pg_encoding_to_char -> 'UTF8'
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_encoding_to_char\s*\([^)]+\)`).
		ReplaceAllString(result, "'UTF8'")
	result = regexp.MustCompile(`(?i)\bpg_encoding_to_char\s*\([^)]+\)`).
		ReplaceAllString(result, "'UTF8'")

	// Size functions -> 0 or '0 bytes'
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_table_size\s*\([^)]+\)`).
		ReplaceAllString(result, "0")
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_indexes_size\s*\([^)]+\)`).
		ReplaceAllString(result, "0")
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_total_relation_size\s*\([^)]+\)`).
		ReplaceAllString(result, "0")
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_size_pretty\s*\(\s*0\s*\)`).
		ReplaceAllString(result, "'0 bytes'")
	result = regexp.MustCompile(`(?i)pg_catalog\.pg_size_pretty\s*\([^)]+\)`).
		ReplaceAllString(result, "'0 bytes'")

	// Privilege checks -> true
	result = regexp.MustCompile(`(?i)has_database_privilege\s*\([^)]+\)`).
		ReplaceAllString(result, "true")
	result = regexp.MustCompile(`(?i)has_table_privilege\s*\([^)]+\)`).
		ReplaceAllString(result, "true")
	result = regexp.MustCompile(`(?i)has_schema_privilege\s*\([^)]+\)`).
		ReplaceAllString(result, "true")

	// Location/description functions -> NULL or empty
	result = regexp.MustCompile(`(?i)pg_tablespace_location\s*\([^)]+\)`).
		ReplaceAllString(result, "''")
	result = regexp.MustCompile(`(?i)shobj_description\s*\([^)]+\)`).
		ReplaceAllString(result, "NULL")
	result = regexp.MustCompile(`(?i)obj_description\s*\([^)]+\)`).
		ReplaceAllString(result, "NULL")
	result = regexp.MustCompile(`(?i)col_description\s*\([^)]+\)`).
		ReplaceAllString(result, "NULL")

	// Recovery status -> false
	result = regexp.MustCompile(`(?i)pg_is_in_recovery\s*\(\s*\)`).
		ReplaceAllString(result, "false")

	// current_setting for tablespace -> empty
	result = regexp.MustCompile(`(?i)current_setting\s*\(\s*'[^']*'\s*\)`).
		ReplaceAllString(result, "''")

	// array_to_string with datacl (access privileges) -> empty string
	result = regexp.MustCompile(`(?i)pg_catalog\.array_to_string\s*\([^)]+\)`).
		ReplaceAllString(result, "''")

	return result
}
