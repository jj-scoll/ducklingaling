// Package admin provides administrative utilities for the DuckDB layer,
// including query validation to ensure security and prevent unauthorized
// data modifications.
//
// The query validation functions in this package are designed to restrict
// administrative operations to read-only queries only, preventing accidental
// or malicious data modification through the admin interface.
package admin

import (
	"strings"
)

// IsReadOnlyQuery validates whether a SQL query is read-only by checking
// if it starts with an allowed read-only prefix after normalization.
//
// The function performs the following validation steps:
//  1. Strips SQL comments (both line comments -- and block comments /* */)
//  2. Trims whitespace
//  3. Converts to lowercase for case-insensitive comparison
//  4. Checks if the query starts with an allowed read-only prefix
//
// Allowed query prefixes (case-insensitive):
//   - SELECT: Standard data retrieval queries
//   - SHOW: DuckDB SHOW commands (tables, databases, etc.)
//   - DESCRIBE: Table/schema description commands
//   - EXPLAIN: Query execution plan analysis
//   - WITH: Common Table Expressions (CTEs) that lead to SELECT statements
//
// Returns true if the query is read-only, false otherwise.
// Empty queries or queries with only comments return false.
//
// Example usage:
//
//	IsReadOnlyQuery("SELECT * FROM users")           // true
//	IsReadOnlyQuery("-- comment\nSELECT id FROM t")  // true
//	IsReadOnlyQuery("INSERT INTO users VALUES (1)")  // false
//	IsReadOnlyQuery("")                              // false
func IsReadOnlyQuery(sql string) bool {
	// Strip comments first
	normalized := stripSQLComments(sql)

	// Trim whitespace
	normalized = strings.TrimSpace(normalized)

	// Return false for empty queries
	if normalized == "" {
		return false
	}

	// Convert to lowercase for case-insensitive comparison
	normalized = strings.ToLower(normalized)

	// Allowed read-only query prefixes
	allowedPrefixes := []string{
		"select",
		"show",
		"describe",
		"explain",
		"with",
	}

	// Check if the query starts with any allowed prefix
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}

	return false
}

// stripSQLComments removes SQL comments from a query string.
// It handles both line comments (-- comment) and block comments (/* comment */).
//
// The function processes the input character by character to correctly handle:
//   - Line comments: Everything from -- to the end of the line
//   - Block comments: Everything between /* and */
//   - Nested scenarios and edge cases
//
// Returns the query string with all comments removed.
func stripSQLComments(sql string) string {
	var result strings.Builder
	result.Grow(len(sql))

	i := 0
	for i < len(sql) {
		// Check for line comment: --
		if i < len(sql)-1 && sql[i] == '-' && sql[i+1] == '-' {
			// Skip until end of line or end of string
			i += 2
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			// Include the newline character if present
			if i < len(sql) && sql[i] == '\n' {
				result.WriteByte('\n')
				i++
			}
			continue
		}

		// Check for block comment: /* */
		if i < len(sql)-1 && sql[i] == '/' && sql[i+1] == '*' {
			// Skip until we find */
			i += 2
			for i < len(sql)-1 {
				if sql[i] == '*' && sql[i+1] == '/' {
					i += 2
					break
				}
				i++
			}
			// Add a space to replace the comment block
			result.WriteByte(' ')
			continue
		}

		// Regular character - add to result
		result.WriteByte(sql[i])
		i++
	}

	return result.String()
}
