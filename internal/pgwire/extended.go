package pgwire

import (
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgproto3"
)

// HandleParse processes a Parse message for the extended query protocol.
// Parse messages create named prepared statements that can be reused.
//
// The Parse message contains:
//   - Name: The name of the prepared statement (empty string for unnamed)
//   - Query: The SQL query text with optional parameter placeholders ($1, $2, etc.)
//   - ParameterOIDs: PostgreSQL type OIDs for parameters (optional, can be empty)
//
// On success, sends ParseComplete message.
// On error, sends ErrorResponse message.
//
// This implements T056 from US3.
func HandleParse(conn *Connection, msg *pgproto3.Parse) error {
	conn.logger.Debug("handling parse message",
		slog.String("name", msg.Name),
		slog.String("query", msg.Query),
		slog.Int("param_count", len(msg.ParameterOIDs)),
	)

	// Create prepared statement
	stmt := &PreparedStatement{
		Name:       msg.Name,
		Query:      msg.Query,
		ParamTypes: msg.ParameterOIDs,
	}

	// Store the prepared statement
	conn.SetStatement(msg.Name, stmt)

	// Send ParseComplete response
	parseComplete := &pgproto3.ParseComplete{}
	conn.backend.Send(parseComplete)

	conn.logger.Debug("parse complete",
		slog.String("name", msg.Name),
	)

	return nil
}

// HandleBind processes a Bind message for the extended query protocol.
// Bind messages create portals by binding parameter values to prepared statements.
//
// The Bind message contains:
//   - DestinationPortal: The name of the portal to create (empty string for unnamed)
//   - PreparedStatement: The name of the prepared statement to bind to
//   - ParameterFormatCodes: Format codes for parameters (0=text, 1=binary)
//   - Parameters: The actual parameter values as byte arrays
//   - ResultFormatCodes: Format codes for result columns (0=text, 1=binary)
//
// On success, sends BindComplete message.
// On error, sends ErrorResponse message.
//
// This implements T057 from US3.
func HandleBind(conn *Connection, msg *pgproto3.Bind) error {
	conn.logger.Debug("handling bind message",
		slog.String("portal", msg.DestinationPortal),
		slog.String("statement", msg.PreparedStatement),
		slog.Int("param_count", len(msg.Parameters)),
	)

	// Retrieve the prepared statement
	stmt, ok := conn.GetStatement(msg.PreparedStatement)
	if !ok {
		return &PgError{
			Severity: "ERROR",
			Code:     "26000", // invalid_sql_statement_name
			Message:  fmt.Sprintf("prepared statement %q does not exist", msg.PreparedStatement),
		}
	}

	// Validate parameter count
	expectedParamCount := len(stmt.ParamTypes)
	actualParamCount := len(msg.Parameters)

	// Note: For simple queries without explicit parameter types,
	// ParamTypes may be empty even when parameters are expected.
	// We only validate if ParamTypes is non-empty.
	if expectedParamCount > 0 && actualParamCount != expectedParamCount {
		return &PgError{
			Severity: "ERROR",
			Code:     "08P01", // protocol_violation
			Message: fmt.Sprintf("bind message supplies %d parameters, but prepared statement %q requires %d",
				actualParamCount, msg.PreparedStatement, expectedParamCount),
		}
	}

	// Create portal with bound parameters
	portal := &Portal{
		Name:      msg.DestinationPortal,
		Statement: stmt,
		Params:    msg.Parameters,
	}

	// Store the portal
	conn.SetPortal(msg.DestinationPortal, portal)

	// Send BindComplete response
	bindComplete := &pgproto3.BindComplete{}
	conn.backend.Send(bindComplete)

	conn.logger.Debug("bind complete",
		slog.String("portal", msg.DestinationPortal),
		slog.String("statement", msg.PreparedStatement),
	)

	return nil
}

// HandleDescribe processes a Describe message for the extended query protocol.
// Describe messages request information about a prepared statement or portal.
//
// The Describe message contains:
//   - ObjectType: 'S' for prepared statement, 'P' for portal
//   - Name: The name of the object to describe
//
// For prepared statements ('S'):
//   - Sends ParameterDescription with parameter type OIDs
//   - Sends RowDescription or NoData depending on whether the statement returns rows
//
// For portals ('P'):
//   - Sends RowDescription or NoData depending on whether the portal returns rows
//
// On error, sends ErrorResponse message.
//
// This implements T058 from US3.
func HandleDescribe(conn *Connection, msg *pgproto3.Describe) error {
	conn.logger.Debug("handling describe message",
		slog.String("type", string(msg.ObjectType)),
		slog.String("name", msg.Name),
	)

	switch msg.ObjectType {
	case 'S': // Prepared statement
		return conn.describeStatement(msg.Name)
	case 'P': // Portal
		return conn.describePortal(msg.Name)
	default:
		return &PgError{
			Severity: "ERROR",
			Code:     "08P01", // protocol_violation
			Message:  fmt.Sprintf("invalid describe object type: %c", msg.ObjectType),
		}
	}
}

// describeStatement sends description for a prepared statement
func (c *Connection) describeStatement(name string) error {
	stmt, ok := c.GetStatement(name)
	if !ok {
		return &PgError{
			Severity: "ERROR",
			Code:     "26000", // invalid_sql_statement_name
			Message:  fmt.Sprintf("prepared statement %q does not exist", name),
		}
	}

	// Send ParameterDescription
	paramDesc := &pgproto3.ParameterDescription{
		ParameterOIDs: stmt.ParamTypes,
	}
	c.backend.Send(paramDesc)

	// For now, we send NoData since we don't have full query analysis yet.
	// In a complete implementation, we would parse the query to determine
	// if it returns rows and what columns it would return.
	//
	// TODO: Implement query analysis to determine row descriptions
	// This will be enhanced when simple query protocol (T026) is fully implemented.
	noData := &pgproto3.NoData{}
	c.backend.Send(noData)

	c.logger.Debug("statement description sent",
		slog.String("name", name),
		slog.Int("param_count", len(stmt.ParamTypes)),
	)

	return nil
}

// describePortal sends description for a portal
func (c *Connection) describePortal(name string) error {
	portal, ok := c.GetPortal(name)
	if !ok {
		return &PgError{
			Severity: "ERROR",
			Code:     "34000", // invalid_cursor_name
			Message:  fmt.Sprintf("portal %q does not exist", name),
		}
	}

	// Get the engine to analyze the query
	eng := c.server.Engine()
	if eng == nil {
		// No engine available, send NoData
		c.backend.Send(&pgproto3.NoData{})
		return nil
	}

	// Substitute parameters and execute to determine column types
	sql := substituteParams(portal.Statement.Query, portal.Params)
	sql = RewriteForPsql(sql)

	// Execute the query to get column info
	result, err := eng.Execute(c.ctx, sql)
	if err != nil || len(result.Columns) == 0 {
		// Query doesn't return columns or failed, send NoData
		c.backend.Send(&pgproto3.NoData{})
		c.logger.Debug("portal description sent (no data)",
			slog.String("name", name),
		)
		return nil
	}

	// Build RowDescription
	fields := make([]pgproto3.FieldDescription, len(result.Columns))
	for i, col := range result.Columns {
		fields[i] = pgproto3.FieldDescription{
			Name:                 []byte(col.Name),
			TableOID:             0,
			TableAttributeNumber: 0,
			DataTypeOID:          mapDuckDBTypeToOID(col.TypeName),
			DataTypeSize:         int16(col.Length),
			TypeModifier:         -1,
			Format:               0, // Text format
		}
	}
	c.backend.Send(&pgproto3.RowDescription{Fields: fields})

	c.logger.Debug("portal description sent",
		slog.String("name", name),
		slog.Int("field_count", len(fields)),
	)

	return nil
}

// HandleExecute processes an Execute message for the extended query protocol.
// Execute messages run a bound portal and return results.
//
// The Execute message contains:
//   - Portal: The name of the portal to execute
//   - MaxRows: Maximum number of rows to return (0 = unlimited)
//
// On success:
//   - Sends RowDescription (if query returns rows)
//   - Sends DataRow messages for each result row
//   - Sends CommandComplete when execution finishes
//
// For partial execution (MaxRows > 0):
//   - Sends PortalSuspended instead of CommandComplete if more rows are available
//
// On error, sends ErrorResponse message.
//
// This implements T059 from US3.
func HandleExecute(conn *Connection, msg *pgproto3.Execute) error {
	conn.logger.Debug("handling execute message",
		slog.String("portal", msg.Portal),
		slog.Uint64("max_rows", uint64(msg.MaxRows)),
	)

	// Retrieve the portal
	portal, ok := conn.GetPortal(msg.Portal)
	if !ok {
		return &PgError{
			Severity: "ERROR",
			Code:     "34000", // invalid_cursor_name
			Message:  fmt.Sprintf("portal %q does not exist", msg.Portal),
		}
	}

	// Get the engine from connection's server
	eng := conn.server.Engine()
	if eng == nil {
		return &PgError{
			Severity: "ERROR",
			Code:     "XX000", // internal_error
			Message:  "database engine not configured",
		}
	}

	// Substitute parameters into the query
	sql := substituteParams(portal.Statement.Query, portal.Params)

	conn.logger.Debug("executing query",
		slog.String("original", portal.Statement.Query),
		slog.String("substituted", sql),
		slog.Int("param_count", len(portal.Params)),
	)

	// Rewrite query for PostgreSQL compatibility
	sql = RewriteForPsql(sql)

	// Execute the query
	result, err := eng.Execute(conn.ctx, sql)
	if err != nil {
		return &PgError{
			Severity: "ERROR",
			Code:     "XX000", // internal_error
			Message:  err.Error(),
		}
	}

	// For queries with columns (SELECT), send DataRows (RowDescription already sent by Describe)
	if len(result.Columns) > 0 {
		maxRows := int(msg.MaxRows)
		rowCount := len(result.Rows)

		// If MaxRows is specified (cursor mode), send up to MaxRows
		if maxRows > 0 {
			rowsSent := 0
			for i, row := range result.Rows {
				if rowsSent >= maxRows {
					conn.backend.Send(&pgproto3.PortalSuspended{})
					return nil
				}
				conn.backend.Send(&pgproto3.DataRow{Values: formatRow(row)})
				rowsSent++

				// Flush periodically
				if (i+1)%1000 == 0 && i < rowCount-1 {
					if err := conn.backend.Flush(); err != nil {
						return fmt.Errorf("failed to flush during result streaming: %w", err)
					}
				}
			}
		} else {
			// Send all rows - engine already limits unbounded SELECT to preview limit
			for _, row := range result.Rows {
				conn.backend.Send(&pgproto3.DataRow{Values: formatRow(row)})
			}

			// If preview mode was applied, show total row count
			// Use atomic load since COUNT may be updating asynchronously
			if result.PreviewMode {
				totalRows := atomic.LoadInt64(&result.TotalRows)
				if totalRows > 0 {
					conn.backend.Send(&pgproto3.NoticeResponse{
						Severity: "NOTICE",
						Code:     "00000",
						Message:  fmt.Sprintf("Showing %d of %d rows (preview mode). Use LIMIT for more.", rowCount, totalRows),
					})
				}
			}
		}
	}

	// Send CommandComplete
	var cmdTag string
	if result.CommandTag == "SELECT" {
		cmdTag = fmt.Sprintf("SELECT %d", len(result.Rows))
	} else {
		cmdTag = fmt.Sprintf("%s %d", result.CommandTag, result.RowsAffected)
	}
	conn.backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(cmdTag)})

	conn.logger.Debug("execute complete",
		slog.String("portal", msg.Portal),
		slog.String("command_tag", cmdTag),
	)

	return nil
}

// substituteParams replaces $1, $2, etc. placeholders with actual parameter values
func substituteParams(query string, params [][]byte) string {
	result := query
	for i, param := range params {
		placeholder := fmt.Sprintf("$%d", i+1)
		var value string
		if param == nil {
			value = "NULL"
		} else {
			// Quote string values, handle numeric and other types
			strVal := string(param)
			// Simple heuristic: if it looks like a number, don't quote it
			if isNumeric(strVal) {
				value = strVal
			} else if strVal == "true" || strVal == "false" {
				value = strVal
			} else {
				// Escape single quotes and wrap in quotes for strings
				value = "'" + escapeString(strVal) + "'"
			}
		}
		// Replace all occurrences of this placeholder
		for {
			idx := findPlaceholder(result, placeholder)
			if idx == -1 {
				break
			}
			result = result[:idx] + value + result[idx+len(placeholder):]
		}
	}
	return result
}

// findPlaceholder finds the index of a parameter placeholder
// Returns -1 if not found
func findPlaceholder(s, placeholder string) int {
	for i := 0; i <= len(s)-len(placeholder); i++ {
		if s[i:i+len(placeholder)] == placeholder {
			// Make sure it's not followed by another digit (e.g., $10 vs $1)
			if i+len(placeholder) < len(s) {
				next := s[i+len(placeholder)]
				if next >= '0' && next <= '9' {
					continue
				}
			}
			return i
		}
	}
	return -1
}

// isNumeric checks if a string represents a numeric value
func isNumeric(s string) bool {
	if len(s) == 0 {
		return false
	}
	start := 0
	if s[0] == '-' || s[0] == '+' {
		start = 1
	}
	hasDigit := false
	hasDot := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '.' && !hasDot {
			hasDot = true
		} else {
			return false
		}
	}
	return hasDigit
}

// escapeString escapes single quotes for SQL
func escapeString(s string) string {
	result := ""
	for _, c := range s {
		if c == '\'' {
			result += "''"
		} else {
			result += string(c)
		}
	}
	return result
}

// HandleSync processes a Sync message for the extended query protocol.
// Sync messages mark the end of an extended query cycle and request
// ready-for-query status.
//
// The Sync message has no parameters.
//
// On success:
//   - Sends ReadyForQuery with current transaction status
//
// The Sync message also serves as an error recovery point. Any errors
// that occurred since the last Sync are cleared, and the connection
// is ready for new commands.
//
// This implements T060 from US3.
func HandleSync(conn *Connection, msg *pgproto3.Sync) error {
	conn.logger.Debug("handling sync message")

	// Sync marks the end of an extended query cycle.
	// Send ReadyForQuery to indicate the server is ready for more commands.
	if err := conn.SendReadyForQuery(); err != nil {
		return fmt.Errorf("failed to send ready for query: %w", err)
	}

	conn.logger.Debug("sync complete")

	return nil
}

// HandleClose processes a Close message for the extended query protocol.
// Close messages destroy a prepared statement or portal.
//
// The Close message contains:
//   - ObjectType: 'S' for prepared statement, 'P' for portal
//   - Name: The name of the object to close
//
// On success:
//   - Removes the object from the connection's state
//   - Sends CloseComplete message
//
// Note: Closing a non-existent object is not an error (PostgreSQL behavior).
// This allows clients to safely close objects without checking if they exist.
//
// On error, sends ErrorResponse message.
//
// This implements T061 from US3.
func HandleClose(conn *Connection, msg *pgproto3.Close) error {
	conn.logger.Debug("handling close message",
		slog.String("type", string(msg.ObjectType)),
		slog.String("name", msg.Name),
	)

	switch msg.ObjectType {
	case 'S': // Prepared statement
		// Delete the prepared statement
		// Note: PostgreSQL doesn't error if the statement doesn't exist
		conn.DeleteStatement(msg.Name)
		conn.logger.Debug("prepared statement closed",
			slog.String("name", msg.Name),
		)

	case 'P': // Portal
		// Delete the portal
		// Note: PostgreSQL doesn't error if the portal doesn't exist
		conn.DeletePortal(msg.Name)
		conn.logger.Debug("portal closed",
			slog.String("name", msg.Name),
		)

	default:
		return &PgError{
			Severity: "ERROR",
			Code:     "08P01", // protocol_violation
			Message:  fmt.Sprintf("invalid close object type: %c", msg.ObjectType),
		}
	}

	// Send CloseComplete response
	closeComplete := &pgproto3.CloseComplete{}
	conn.backend.Send(closeComplete)

	conn.logger.Debug("close complete",
		slog.String("type", string(msg.ObjectType)),
		slog.String("name", msg.Name),
	)

	return nil
}
