package pgwire

import (
	"fmt"
	"strings"

	"github.com/jackc/pgproto3/v2"
)

// Common PostgreSQL SQLSTATE error codes
// Reference: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	// Class 00 - Successful Completion
	SQLStateSuccessfulCompletion = "00000"

	// Class 08 - Connection Exception
	SQLStateConnectionException        = "08000"
	SQLStateConnectionDoesNotExist     = "08003"
	SQLStateConnectionFailure          = "08006"
	SQLStateSQLClientUnableToEstablish = "08001"
	SQLStateProtocolViolation          = "08P01"

	// Class 22 - Data Exception
	SQLStateDataException             = "22000"
	SQLStateStringDataRightTruncation = "22001"
	SQLStateNumericValueOutOfRange    = "22003"
	SQLStateInvalidDatetimeFormat     = "22007"
	SQLStateDivisionByZero            = "22012"
	SQLStateInvalidTextRepresentation = "22P02"
	SQLStateInvalidParameterValue     = "22023"

	// Class 23 - Integrity Constraint Violation
	SQLStateIntegrityConstraintViolation = "23000"
	SQLStateRestrictViolation            = "23001"
	SQLStateNotNullViolation             = "23502"
	SQLStateForeignKeyViolation          = "23503"
	SQLStateUniqueViolation              = "23505"
	SQLStateCheckViolation               = "23514"

	// Class 25 - Invalid Transaction State
	SQLStateInvalidTransactionState                         = "25000"
	SQLStateActiveSQLTransaction                            = "25001"
	SQLStateBranchTransactionAlreadyActive                  = "25002"
	SQLStateInappropriateAccessModeForBranchTransaction     = "25003"
	SQLStateInappropriateIsolationLevelForBranchTransaction = "25004"
	SQLStateNoActiveSQLTransactionForBranchTransaction      = "25005"
	SQLStateReadOnlySQLTransaction                          = "25006"
	SQLStateSchemaAndDataStatementMixingNotSupported        = "25007"
	SQLStateHeldCursorRequiresSameIsolationLevel            = "25008"
	SQLStateNoActiveSQLTransaction                          = "25P01"
	SQLStateInFailedSQLTransaction                          = "25P02"

	// Class 26 - Invalid SQL Statement Name
	SQLStateInvalidSQLStatementName = "26000"

	// Class 28 - Invalid Authorization Specification
	SQLStateInvalidAuthorizationSpecification = "28000"
	SQLStateInvalidPassword                   = "28P01"

	// Class 2D - Invalid Transaction Termination
	SQLStateInvalidTransactionTermination = "2D000"

	// Class 3D - Invalid Catalog Name
	SQLStateInvalidCatalogName = "3D000"

	// Class 3F - Invalid Schema Name
	SQLStateInvalidSchemaName = "3F000"

	// Class 40 - Transaction Rollback
	SQLStateTransactionRollback                     = "40000"
	SQLStateTransactionIntegrityConstraintViolation = "40002"
	SQLStateSerializationFailure                    = "40001"
	SQLStateStatementCompletionUnknown              = "40003"
	SQLStateDeadlockDetected                        = "40P01"

	// Class 42 - Syntax Error or Access Rule Violation
	SQLStateSyntaxErrorOrAccessRuleViolation = "42000"
	SQLStateSyntaxError                      = "42601"
	SQLStateInsufficientPrivilege            = "42501"
	SQLStateCannotCoerce                     = "42846"
	SQLStateGroupingError                    = "42803"
	SQLStateWindowingError                   = "42P20"
	SQLStateInvalidRecursion                 = "42P19"
	SQLStateInvalidForeignKey                = "42830"
	SQLStateInvalidName                      = "42602"
	SQLStateNameTooLong                      = "42622"
	SQLStateDuplicateColumn                  = "42701"
	SQLStateAmbiguousColumn                  = "42702"
	SQLStateUndefinedColumn                  = "42703"
	SQLStateUndefinedFunction                = "42883"
	SQLStateUndefinedTable                   = "42P01"
	SQLStateUndefinedParameter               = "42P02"
	SQLStateDuplicateAlias                   = "42712"
	SQLStateDuplicateObject                  = "42710"
	SQLStateReservedName                     = "42939"
	SQLStateDatatypeMismatch                 = "42804"
	SQLStateIndeterminateDatatype            = "42P18"
	SQLStateWrongObjectType                  = "42809"

	// Class 53 - Insufficient Resources
	SQLStateInsufficientResources      = "53000"
	SQLStateDiskFull                   = "53100"
	SQLStateOutOfMemory                = "53200"
	SQLStateTooManyConnections         = "53300"
	SQLStateConfigurationLimitExceeded = "53400"

	// Class 54 - Program Limit Exceeded
	SQLStateProgramLimitExceeded = "54000"
	SQLStateStatementTooComplex  = "54001"
	SQLStateTooManyColumns       = "54011"
	SQLStateTooManyArguments     = "54023"

	// Class 55 - Object Not In Prerequisite State
	SQLStateObjectNotInPrerequisiteState = "55000"
	SQLStateObjectInUse                  = "55006"
	SQLStateCantChangeRuntimeParam       = "55P02"
	SQLStateLockNotAvailable             = "55P03"

	// Class 57 - Operator Intervention
	SQLStateOperatorIntervention = "57000"
	SQLStateQueryCanceled        = "57014"
	SQLStateAdminShutdown        = "57P01"
	SQLStateCrashShutdown        = "57P02"
	SQLStateCannotConnectNow     = "57P03"
	SQLStateDatabaseDropped      = "57P04"

	// Class 58 - System Error
	SQLStateSystemError   = "58000"
	SQLStateIOError       = "58030"
	SQLStateUndefinedFile = "58P01"
	SQLStateDuplicateFile = "58P02"

	// Class F0 - Configuration File Error
	SQLStateConfigFileError = "F0000"
	SQLStateLockFileExists  = "F0001"

	// Class XX - Internal Error
	SQLStateInternalError  = "XX000"
	SQLStateDataCorrupted  = "XX001"
	SQLStateIndexCorrupted = "XX002"
)

// Error severity levels
const (
	SeverityError   = "ERROR"
	SeverityFatal   = "FATAL"
	SeverityPanic   = "PANIC"
	SeverityWarning = "WARNING"
	SeverityNotice  = "NOTICE"
	SeverityDebug   = "DEBUG"
	SeverityInfo    = "INFO"
	SeverityLog     = "LOG"
)

// PgError represents a PostgreSQL wire protocol error with all fields
type PgError struct {
	Severity   string // ERROR, FATAL, PANIC, WARNING, NOTICE, etc.
	Code       string // SQLSTATE code (5-character)
	Message    string // Primary error message
	Detail     string // Optional detailed error description
	Hint       string // Optional hint for fixing the error
	Position   string // Optional position in query where error occurred
	Where      string // Optional context where error occurred
	Schema     string // Optional schema name
	Table      string // Optional table name
	Column     string // Optional column name
	DataType   string // Optional data type name
	Constraint string // Optional constraint name
	File       string // Optional source file name (internal)
	Line       string // Optional source line number (internal)
	Routine    string // Optional source routine name (internal)
}

// Error implements the error interface for PgError
func (e *PgError) Error() string {
	if e.Detail != "" {
		return e.Message + ": " + e.Detail
	}
	return e.Message
}

// BuildErrorResponse converts a PgError into a pgproto3.ErrorResponse
func BuildErrorResponse(err PgError) *pgproto3.ErrorResponse {
	response := &pgproto3.ErrorResponse{}

	// Severity is required
	if err.Severity == "" {
		err.Severity = SeverityError
	}
	response.Severity = err.Severity

	// Code is required
	if err.Code == "" {
		err.Code = SQLStateInternalError
	}
	response.Code = err.Code

	// Message is required
	if err.Message == "" {
		err.Message = "unknown error"
	}
	response.Message = err.Message

	// Optional fields - only include if non-empty
	if err.Detail != "" {
		response.Detail = err.Detail
	}
	if err.Hint != "" {
		response.Hint = err.Hint
	}
	if err.Position != "" {
		// Position is a string in PgError but int32 in ErrorResponse
		// Parse the string to int32, ignore errors (use 0 as default)
		var pos int32
		fmt.Sscanf(err.Position, "%d", &pos)
		response.Position = pos
	}
	if err.Where != "" {
		response.Where = err.Where
	}
	if err.Schema != "" {
		response.SchemaName = err.Schema
	}
	if err.Table != "" {
		response.TableName = err.Table
	}
	if err.Column != "" {
		response.ColumnName = err.Column
	}
	if err.DataType != "" {
		response.DataTypeName = err.DataType
	}
	if err.Constraint != "" {
		response.ConstraintName = err.Constraint
	}
	if err.File != "" {
		response.File = err.File
	}
	if err.Line != "" {
		// Line is a string in PgError but int32 in ErrorResponse
		// Parse the string to int32, ignore errors (use 0 as default)
		var line int32
		fmt.Sscanf(err.Line, "%d", &line)
		response.Line = line
	}
	if err.Routine != "" {
		response.Routine = err.Routine
	}

	return response
}

// NewError creates a new PgError with the specified code and message
func NewError(code, message string) PgError {
	return PgError{
		Severity: SeverityError,
		Code:     code,
		Message:  message,
	}
}

// NewFatalError creates a new fatal PgError
func NewFatalError(code, message string) PgError {
	return PgError{
		Severity: SeverityFatal,
		Code:     code,
		Message:  message,
	}
}

// AuthError creates an authentication error
func AuthError(message string) PgError {
	if message == "" {
		message = "authentication failed"
	}
	return PgError{
		Severity: SeverityFatal,
		Code:     SQLStateInvalidPassword,
		Message:  message,
	}
}

// SyntaxError creates a syntax error
func SyntaxError(message string) PgError {
	if message == "" {
		message = "syntax error"
	}
	return PgError{
		Severity: SeverityError,
		Code:     SQLStateSyntaxError,
		Message:  message,
	}
}

// ProtocolViolationError creates a protocol violation error
func ProtocolViolationError(message string) PgError {
	if message == "" {
		message = "protocol violation"
	}
	return PgError{
		Severity: SeverityFatal,
		Code:     SQLStateProtocolViolation,
		Message:  message,
	}
}

// InternalError creates an internal error
func InternalError(message string) PgError {
	if message == "" {
		message = "internal error"
	}
	return PgError{
		Severity: SeverityError,
		Code:     SQLStateInternalError,
		Message:  message,
	}
}

// FeatureNotSupportedError creates a feature not supported error
func FeatureNotSupportedError(feature string) PgError {
	message := "feature not supported"
	if feature != "" {
		message = "feature not supported: " + feature
	}
	return PgError{
		Severity: SeverityError,
		Code:     "0A000", // feature_not_supported
		Message:  message,
	}
}

// MapDuckDBError maps DuckDB errors to PostgreSQL SQLSTATE codes
// It parses DuckDB error messages and returns an appropriate PgError
// with helpful hints suggesting DuckDB alternatives for PostgreSQL features
func MapDuckDBError(err error) *PgError {
	if err == nil {
		return nil
	}

	errMsg := err.Error()
	errMsgLower := strings.ToLower(errMsg)

	var pgErr PgError

	// Map common DuckDB errors to PostgreSQL SQLSTATE codes
	switch {
	case strings.Contains(errMsgLower, "table") && (strings.Contains(errMsgLower, "not found") || strings.Contains(errMsgLower, "does not exist")):
		// Table not found → 42P01 (undefined_table)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateUndefinedTable,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "column") && (strings.Contains(errMsgLower, "not found") || strings.Contains(errMsgLower, "does not exist")):
		// Column not found → 42703 (undefined_column)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateUndefinedColumn,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "syntax error") || strings.Contains(errMsgLower, "parser error"):
		// Syntax error → 42601 (syntax_error)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateSyntaxError,
			Message:  errMsg,
		}
		// Add hints for common PostgreSQL syntax not supported in DuckDB
		pgErr.Hint = getDuckDBSyntaxHint(errMsgLower)

	case strings.Contains(errMsgLower, "division by zero") || strings.Contains(errMsgLower, "divide by zero"):
		// Division by zero → 22012 (division_by_zero)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateDivisionByZero,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "invalid input") || strings.Contains(errMsgLower, "invalid type") ||
		strings.Contains(errMsgLower, "could not convert") || strings.Contains(errMsgLower, "conversion error"):
		// Invalid input → 22P02 (invalid_text_representation)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateInvalidTextRepresentation,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "database") && (strings.Contains(errMsgLower, "not found") || strings.Contains(errMsgLower, "does not exist")):
		// Database not found → 3D000 (invalid_catalog_name)
		pgErr = PgError{
			Severity: SeverityFatal,
			Code:     SQLStateInvalidCatalogName,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "schema") && (strings.Contains(errMsgLower, "not found") || strings.Contains(errMsgLower, "does not exist")):
		// Schema not found → 3F000 (invalid_schema_name)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateInvalidSchemaName,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "function") && (strings.Contains(errMsgLower, "not found") || strings.Contains(errMsgLower, "does not exist")):
		// Function not found → 42883 (undefined_function)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateUndefinedFunction,
			Message:  errMsg,
		}
		// Add hints for PostgreSQL functions with DuckDB equivalents
		pgErr.Hint = getDuckDBFunctionHint(errMsgLower)

	case strings.Contains(errMsgLower, "unique") && strings.Contains(errMsgLower, "constraint"):
		// Unique constraint violation → 23505 (unique_violation)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateUniqueViolation,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "foreign key") && strings.Contains(errMsgLower, "constraint"):
		// Foreign key violation → 23503 (foreign_key_violation)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateForeignKeyViolation,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "not null") && strings.Contains(errMsgLower, "constraint"):
		// Not null violation → 23502 (not_null_violation)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateNotNullViolation,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "check") && strings.Contains(errMsgLower, "constraint"):
		// Check constraint violation → 23514 (check_violation)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateCheckViolation,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "out of memory") || strings.Contains(errMsgLower, "memory limit"):
		// Out of memory → 53200 (out_of_memory)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateOutOfMemory,
			Message:  errMsg,
			Hint:     "Try increasing duckdb.memory_limit in config or use DUCKLINGALING_DUCKDB_MEMORY_LIMIT environment variable",
		}

	case strings.Contains(errMsgLower, "io error") || strings.Contains(errMsgLower, "file error"):
		// I/O error → 58030 (io_error)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateIOError,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "type mismatch") || strings.Contains(errMsgLower, "datatype mismatch"):
		// Datatype mismatch → 42804 (datatype_mismatch)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateDatatypeMismatch,
			Message:  errMsg,
		}

	case strings.Contains(errMsgLower, "not supported") || strings.Contains(errMsgLower, "unsupported"):
		// Feature not supported → 0A000 (feature_not_supported)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     "0A000",
			Message:  errMsg,
		}
		// Add hints for unsupported PostgreSQL features
		pgErr.Hint = getDuckDBFeatureHint(errMsgLower)

	default:
		// Unknown error → XX000 (internal_error)
		pgErr = PgError{
			Severity: SeverityError,
			Code:     SQLStateInternalError,
			Message:  fmt.Sprintf("DuckDB error: %s", errMsg),
		}
	}

	return &pgErr
}

// getDuckDBSyntaxHint returns helpful hints for PostgreSQL syntax not supported in DuckDB
func getDuckDBSyntaxHint(errMsgLower string) string {
	switch {
	case strings.Contains(errMsgLower, "returning"):
		return "DuckDB supports RETURNING clause. Check column names match the table schema."
	case strings.Contains(errMsgLower, "::"):
		return "DuckDB supports PostgreSQL cast syntax (::). Use CAST(x AS type) if issues persist."
	case strings.Contains(errMsgLower, "ilike"):
		return "DuckDB supports ILIKE. Ensure the pattern uses % or _ wildcards correctly."
	case strings.Contains(errMsgLower, "array"):
		return "For arrays, use DuckDB's list syntax: [1, 2, 3] or LIST_VALUE(1, 2, 3)"
	case strings.Contains(errMsgLower, "json"):
		return "DuckDB has built-in JSON support. Use json_extract() or -> operator for access."
	default:
		return ""
	}
}

// getDuckDBFunctionHint returns DuckDB alternatives for PostgreSQL functions
func getDuckDBFunctionHint(errMsgLower string) string {
	// Map PostgreSQL functions to DuckDB equivalents
	functionHints := map[string]string{
		"now()":            "Use current_timestamp or now() - both work in DuckDB",
		"current_date":     "current_date works in DuckDB",
		"to_char":          "Use strftime(timestamp, 'format') in DuckDB",
		"to_timestamp":     "Use strptime(string, 'format') in DuckDB",
		"string_agg":       "Use string_agg() or list_string_agg() in DuckDB",
		"array_agg":        "Use list() or array_agg() in DuckDB",
		"generate_series":  "Use generate_series() or range() in DuckDB",
		"regexp_matches":   "Use regexp_extract() or regexp_matches() in DuckDB",
		"regexp_replace":   "Use regexp_replace() in DuckDB",
		"pg_":              "pg_* catalog functions are not available. Use information_schema or SHOW commands instead.",
		"pg_database_size": "Use PRAGMA database_size; for database info",
		"pg_table_size":    "DuckDB doesn't track table sizes. Query parquet metadata for file sizes.",
		"currval":          "DuckDB doesn't support sequences. Use UUID or auto-increment columns.",
		"nextval":          "DuckDB doesn't support sequences. Use UUID or auto-increment columns.",
		"setval":           "DuckDB doesn't support sequences. Use UUID or auto-increment columns.",
	}

	for pgFunc, hint := range functionHints {
		if strings.Contains(errMsgLower, pgFunc) {
			return hint
		}
	}

	return "Check DuckDB function reference at https://duckdb.org/docs/sql/functions/overview"
}

// getDuckDBFeatureHint returns hints for PostgreSQL features not available in DuckDB
func getDuckDBFeatureHint(errMsgLower string) string {
	switch {
	case strings.Contains(errMsgLower, "trigger"):
		return "DuckDB doesn't support triggers. Consider using application-level logic or views."
	case strings.Contains(errMsgLower, "stored procedure") || strings.Contains(errMsgLower, "procedure"):
		return "DuckDB doesn't support stored procedures. Use macros: CREATE MACRO name(args) AS expression"
	case strings.Contains(errMsgLower, "foreign key"):
		return "DuckLake doesn't enforce foreign keys across files. Use application-level validation."
	case strings.Contains(errMsgLower, "listen") || strings.Contains(errMsgLower, "notify"):
		return "DuckDB doesn't support LISTEN/NOTIFY. Consider polling or external message queues."
	case strings.Contains(errMsgLower, "cursor"):
		return "DuckDB supports cursors via the PostgreSQL wire protocol, but not server-side cursors."
	case strings.Contains(errMsgLower, "temporary table"):
		return "DuckDB supports temporary tables: CREATE TEMP TABLE or CREATE TEMPORARY TABLE"
	case strings.Contains(errMsgLower, "materialized view"):
		return "DuckDB doesn't support materialized views. Create a regular table and refresh it with INSERT...SELECT."
	case strings.Contains(errMsgLower, "partition"):
		return "DuckDB supports Hive-style partitioning for Parquet files. See: https://duckdb.org/docs/data/partitioning"
	case strings.Contains(errMsgLower, "index"):
		return "DuckDB uses ART indexes automatically. Manual indexes on Parquet files are not supported."
	case strings.Contains(errMsgLower, "vacuum"):
		return "DuckLake uses CHECKPOINT for maintenance. Run: CHECKPOINT"
	case strings.Contains(errMsgLower, "analyze"):
		return "DuckDB automatically collects statistics. No manual ANALYZE needed."
	case strings.Contains(errMsgLower, "replication"):
		return "DuckLake provides multi-writer coordination. True replication is not supported."
	default:
		return "This PostgreSQL feature may not be available in DuckDB. Check https://duckdb.org/docs for alternatives."
	}
}
