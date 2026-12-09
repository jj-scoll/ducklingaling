package pgwire

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// uuidBufferPool provides reusable 36-byte buffers for UUID string formatting
// This reduces allocations in the hot path of formatting query results
var uuidBufferPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, 36)
		return &buf
	},
}

// PreparedStatement represents a prepared statement on a connection
type PreparedStatement struct {
	Name       string
	Query      string
	ParamTypes []uint32 // PostgreSQL type OIDs
}

// Portal represents a cursor/portal on a connection
type Portal struct {
	Name      string
	Statement *PreparedStatement
	Params    [][]byte
}

// Connection represents a single client connection to the server
type Connection struct {
	ID      uint32
	server  *Server
	conn    net.Conn
	backend *pgproto3.Backend

	// Authentication state
	user          string
	database      string
	authenticated bool

	// Two-factor authentication state
	twoFAPending     bool   // True if 2FA verification is required before queries are allowed
	twoFAChallengeID string // Unique ID for the pending 2FA challenge

	// Transaction state
	txState TxState
	txMu    sync.RWMutex

	// Extended query protocol state
	statements map[string]*PreparedStatement
	portals    map[string]*Portal
	stmtMu     sync.RWMutex

	// Cancellation support
	processID uint32
	secretKey uint32

	// Context for cancellation
	ctx    context.Context
	cancel context.CancelFunc

	// Connection tracking
	connectedAt  time.Time
	lastActivity time.Time
	currentQuery string
	queryMu      sync.RWMutex

	// Logger
	logger *slog.Logger
}

// NewConnection creates a new connection handler
func NewConnection(server *Server, netConn net.Conn, id uint32) *Connection {
	ctx, cancel := context.WithCancel(server.ctx)
	now := time.Now()

	// Note: We use unbuffered I/O here because pgproto3.Backend.Flush() doesn't
	// propagate to underlying bufio.Writer, causing hangs with proxies (AWS NLB, etc.)
	// The TCP socket buffers (64KB) set in server.go provide sufficient batching.

	conn := &Connection{
		ID:           id,
		server:       server,
		conn:         netConn,
		backend:      pgproto3.NewBackend(netConn, netConn),
		txState:      TxIdle,
		statements:   make(map[string]*PreparedStatement),
		portals:      make(map[string]*Portal),
		processID:    id,
		secretKey:    id * 1000, // Simple secret for now
		ctx:          ctx,
		cancel:       cancel,
		connectedAt:  now,
		lastActivity: now,
		logger: server.logger.With(
			slog.Uint64("conn_id", uint64(id)),
			slog.String("remote_addr", netConn.RemoteAddr().String()),
		),
	}

	return conn
}

// Handle is the main message loop for a connection
func (c *Connection) Handle() error {
	defer c.Close()

	c.logger.Info("connection started")

	// Step 1: Handle startup/SSL negotiation using special startup message receiver
	// PostgreSQL clients may send SSLRequest first, then StartupMessage
	if err := c.handleStartupPhase(); err != nil {
		return err
	}

	// Step 2: Main message processing loop (only after successful authentication)
	for {
		select {
		case <-c.ctx.Done():
			c.logger.Info("connection context cancelled")
			return c.ctx.Err()
		default:
		}

		// Reset read deadline to IdleTimeout while waiting for next command
		// This allows clients to stay connected while idle (e.g., typing in psql)
		if c.server.config.IdleTimeout > 0 {
			c.conn.SetReadDeadline(time.Now().Add(c.server.config.IdleTimeout))
		}

		msg, err := c.ReceiveMessage()
		if err != nil {
			if err == io.EOF {
				c.logger.Info("client closed connection")
				return nil
			}
			c.logger.Error("failed to receive message", slog.String("error", err.Error()))
			return err
		}

		if err := c.handleMessage(msg); err != nil {
			c.logger.Error("failed to handle message",
				slog.String("msg_type", fmt.Sprintf("%T", msg)),
				slog.String("error", err.Error()),
			)

			// Try to send error to client
			if sendErr := c.SendError(err); sendErr != nil {
				c.logger.Error("failed to send error to client", slog.String("error", sendErr.Error()))
			}

			// Continue processing unless it's a fatal error
			if !c.isFatalError(err) {
				continue
			}

			return err
		}
	}
}

// handleStartupPhase handles the initial connection startup including SSL negotiation
// and authentication. This must be called before the main message loop.
func (c *Connection) handleStartupPhase() error {
	for {
		// Use ReceiveStartupMessage which handles both SSLRequest and StartupMessage
		startupMsg, err := c.backend.ReceiveStartupMessage()
		if err != nil {
			c.logger.Error("failed to receive startup message", slog.String("error", err.Error()))
			return fmt.Errorf("failed to receive startup message: %w", err)
		}

		switch msg := startupMsg.(type) {
		case *pgproto3.SSLRequest:
			// Client is requesting SSL - we don't support SSL yet, send 'N' to decline
			c.logger.Debug("SSL requested, declining")
			_, err := c.conn.Write([]byte{'N'})
			if err != nil {
				return fmt.Errorf("failed to send SSL rejection: %w", err)
			}
			// Continue to receive the next startup message (client will retry without SSL)
			continue

		case *pgproto3.StartupMessage:
			c.logger.Info("startup message received",
				slog.String("user", msg.Parameters["user"]),
				slog.String("database", msg.Parameters["database"]),
			)

			// Store connection parameters
			c.user = msg.Parameters["user"]
			c.database = msg.Parameters["database"]

			// Get authenticator from server
			if c.server.authenticator == nil {
				return fmt.Errorf("server authenticator not configured")
			}

			// Perform authentication
			if err := c.HandleStartup(c.server.authenticator); err != nil {
				return err
			}

			// Startup phase complete, ready for query messages
			return nil

		case *pgproto3.CancelRequest:
			c.logger.Info("cancel request received",
				slog.Uint64("process_id", uint64(msg.ProcessID)),
				slog.Uint64("secret_key", uint64(msg.SecretKey)),
			)
			// Cancel requests don't get responses, just close the connection
			return fmt.Errorf("cancel request received")

		default:
			return fmt.Errorf("unexpected startup message type: %T", startupMsg)
		}
	}
}

// handleMessage dispatches messages to appropriate handlers
// Note: StartupMessage is handled in handleStartupPhase before this loop
func (c *Connection) handleMessage(msg pgproto3.FrontendMessage) error {
	c.logger.Debug("received message", slog.String("type", fmt.Sprintf("%T", msg)))

	switch msg := msg.(type) {
	case *pgproto3.Query:
		return c.handleQuery(msg)
	case *pgproto3.Terminate:
		c.logger.Info("client requested termination")
		return io.EOF
	case *pgproto3.Parse:
		return c.handleParse(msg)
	case *pgproto3.Bind:
		return c.handleBind(msg)
	case *pgproto3.Describe:
		return c.handleDescribe(msg)
	case *pgproto3.Execute:
		return c.handleExecute(msg)
	case *pgproto3.Sync:
		return c.handleSync(msg)
	case *pgproto3.Close:
		return c.handleClose(msg)
	case *pgproto3.Flush:
		return c.backend.Flush()
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// ReceiveMessage reads and decodes the next frontend message
func (c *Connection) ReceiveMessage() (pgproto3.FrontendMessage, error) {
	msg, err := c.backend.Receive()
	if err != nil {
		return nil, err
	}
	return msg, nil
}

// SendMessage sends a backend message to the client
func (c *Connection) SendMessage(msg pgproto3.BackendMessage) error {
	c.logger.Debug("sending message", slog.String("type", fmt.Sprintf("%T", msg)))
	c.backend.Send(msg)
	return c.backend.Flush()
}

// SendError sends an error message to the client
func (c *Connection) SendError(err error) error {
	errMsg := &pgproto3.ErrorResponse{
		Severity: "ERROR",
		Code:     "XX000", // internal_error (default)
		Message:  err.Error(),
	}

	c.backend.Send(errMsg)
	return c.backend.Flush()
}

// SendReadyForQuery sends a ReadyForQuery message with current transaction state
func (c *Connection) SendReadyForQuery() error {
	c.txMu.RLock()
	state := c.txState
	c.txMu.RUnlock()

	msg := &pgproto3.ReadyForQuery{
		TxStatus: byte(state),
	}
	return c.SendMessage(msg)
}

// Close closes the connection and cleans up resources
func (c *Connection) Close() error {
	c.logger.Info("closing connection")

	// Cancel context
	c.cancel()

	// Clean up prepared statements and portals
	c.stmtMu.Lock()
	c.statements = make(map[string]*PreparedStatement)
	c.portals = make(map[string]*Portal)
	c.stmtMu.Unlock()

	// Close network connection
	if c.conn != nil {
		return c.conn.Close()
	}

	return nil
}

// GetTxState returns the current transaction state
func (c *Connection) GetTxState() TxState {
	c.txMu.RLock()
	defer c.txMu.RUnlock()
	return c.txState
}

// SetTxState sets the transaction state
func (c *Connection) SetTxState(state TxState) {
	c.txMu.Lock()
	defer c.txMu.Unlock()
	c.txState = state
	c.logger.Debug("transaction state changed", slog.String("state", string(state)))
}

// GetStatement retrieves a prepared statement by name
func (c *Connection) GetStatement(name string) (*PreparedStatement, bool) {
	c.stmtMu.RLock()
	defer c.stmtMu.RUnlock()
	stmt, ok := c.statements[name]
	return stmt, ok
}

// SetStatement stores a prepared statement
func (c *Connection) SetStatement(name string, stmt *PreparedStatement) {
	c.stmtMu.Lock()
	defer c.stmtMu.Unlock()
	c.statements[name] = stmt
	c.logger.Debug("prepared statement stored", slog.String("name", name))
}

// DeleteStatement removes a prepared statement
func (c *Connection) DeleteStatement(name string) {
	c.stmtMu.Lock()
	defer c.stmtMu.Unlock()
	delete(c.statements, name)
	c.logger.Debug("prepared statement deleted", slog.String("name", name))
}

// GetPortal retrieves a portal by name
func (c *Connection) GetPortal(name string) (*Portal, bool) {
	c.stmtMu.RLock()
	defer c.stmtMu.RUnlock()
	portal, ok := c.portals[name]
	return portal, ok
}

// SetPortal stores a portal
func (c *Connection) SetPortal(name string, portal *Portal) {
	c.stmtMu.Lock()
	defer c.stmtMu.Unlock()
	c.portals[name] = portal
	c.logger.Debug("portal stored", slog.String("name", name))
}

// DeletePortal removes a portal
func (c *Connection) DeletePortal(name string) {
	c.stmtMu.Lock()
	defer c.stmtMu.Unlock()
	delete(c.portals, name)
	c.logger.Debug("portal deleted", slog.String("name", name))
}

// AddStatement is an alias for SetStatement (stores a prepared statement)
func (c *Connection) AddStatement(name string, stmt *PreparedStatement) {
	c.SetStatement(name, stmt)
}

// RemoveStatement is an alias for DeleteStatement (removes a prepared statement)
func (c *Connection) RemoveStatement(name string) {
	c.DeleteStatement(name)
}

// AddPortal is an alias for SetPortal (stores a portal)
func (c *Connection) AddPortal(name string, portal *Portal) {
	c.SetPortal(name, portal)
}

// RemovePortal is an alias for DeletePortal (removes a portal)
func (c *Connection) RemovePortal(name string) {
	c.DeletePortal(name)
}

// GetCurrentQuery returns the currently executing query
func (c *Connection) GetCurrentQuery() string {
	c.queryMu.RLock()
	defer c.queryMu.RUnlock()
	return c.currentQuery
}

// GetLastActivity returns the time of the last activity on this connection
func (c *Connection) GetLastActivity() time.Time {
	c.queryMu.RLock()
	defer c.queryMu.RUnlock()
	return c.lastActivity
}

// isFatalError determines if an error should terminate the connection
func (c *Connection) isFatalError(err error) bool {
	if err == nil {
		return false
	}

	// EOF and context cancellation are expected termination cases
	if err == io.EOF || err == context.Canceled {
		return true
	}

	// Network errors are typically fatal
	if _, ok := err.(net.Error); ok {
		return true
	}

	return false
}

// Placeholder handlers for protocol messages
// These will be implemented in subsequent tasks

func (c *Connection) handleQuery(msg *pgproto3.Query) error {
	c.logger.Debug("query received", slog.String("sql", msg.String))

	// Update last activity and current query
	c.queryMu.Lock()
	c.lastActivity = time.Now()
	c.currentQuery = msg.String
	c.queryMu.Unlock()

	// Clear current query when done
	defer func() {
		c.queryMu.Lock()
		c.currentQuery = ""
		c.queryMu.Unlock()
	}()

	// Check if 2FA verification is pending
	if c.twoFAPending {
		// Only allow verify_2fa() queries
		if c.isVerify2FAQuery(msg.String) {
			return c.handleVerify2FA(msg.String)
		}

		// Block all other queries until 2FA is complete
		c.backend.Send(&pgproto3.ErrorResponse{
			Severity: "ERROR",
			Code:     "28000", // invalid_authorization_specification
			Message:  "Two-factor authentication required. Run SELECT verify_2fa() to get your approval URL.",
		})
		c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
		return c.backend.Flush()
	}

	// Track query execution time for \timing support
	queryStart := time.Now()

	// Get engine from server
	eng := c.server.Engine()
	if eng == nil {
		return fmt.Errorf("database engine not configured")
	}

	// Check for COPY TO STDOUT - handle with special COPY protocol
	if isCopyToStdout(msg.String) {
		return c.handleCopyToStdout(eng, msg.String)
	}

	// Rewrite query for PostgreSQL compatibility (psql meta-commands use pg_catalog functions)
	sql := RewriteForPsql(msg.String)
	if sql != msg.String {
		c.logger.Info("query rewritten for psql compatibility",
			slog.String("original_snippet", truncate(msg.String, 200)),
			slog.String("rewritten_snippet", truncate(sql, 200)))
	} else if strings.Contains(strings.ToLower(msg.String), "pg_catalog") {
		c.logger.Warn("pg_catalog query NOT rewritten",
			slog.String("query", truncate(msg.String, 300)))
	}

	// Execute the query
	result, err := eng.Execute(c.ctx, sql)
	if err != nil {
		// Send error to client and ReadyForQuery
		c.backend.Send(BuildErrorResponse(NewError(SQLStateInternalError, err.Error())))
		c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
		return c.backend.Flush()
	}

	// For queries with columns (SELECT), send RowDescription and DataRows
	if len(result.Columns) > 0 {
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

		// Send all rows - the engine already limits unbounded SELECT queries
		// to PreviewDisplayLimit (41 rows) for DuckDB-style fast preview
		rowCount := len(result.Rows)
		for _, row := range result.Rows {
			c.backend.Send(&pgproto3.DataRow{Values: formatRowWithTypes(row, result.Columns)})
		}

		// If preview mode was applied, show total row count
		// Use atomic load since COUNT may be updating asynchronously
		if result.PreviewMode {
			totalRows := atomic.LoadInt64(&result.TotalRows)
			if totalRows > 0 {
				c.backend.Send(&pgproto3.NoticeResponse{
					Severity: "NOTICE",
					Code:     "00000",
					Message:  fmt.Sprintf("Showing %d of %d rows (preview mode). Use LIMIT for more.", rowCount, totalRows),
				})
			}
		}
	}

	// Calculate query execution time for \timing support
	queryDuration := time.Since(queryStart)

	// Send CommandComplete
	var cmdTag string
	if result.CommandTag == "SELECT" {
		cmdTag = fmt.Sprintf("SELECT %d", len(result.Rows))
	} else {
		cmdTag = fmt.Sprintf("%s %d", result.CommandTag, result.RowsAffected)
	}
	c.backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(cmdTag)})

	// Send timing notice for \timing support in psql
	// psql displays this when \timing is enabled
	c.backend.Send(&pgproto3.NoticeResponse{
		Severity: "INFO",
		Code:     "00000",
		Message:  fmt.Sprintf("Time: %.3f ms", float64(queryDuration.Microseconds())/1000.0),
	})

	// Send ReadyForQuery
	c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})

	return c.backend.Flush()
}

// mapDuckDBTypeToOID maps DuckDB type names to PostgreSQL OIDs
func mapDuckDBTypeToOID(typeName string) uint32 {
	switch typeName {
	case "BOOLEAN", "BOOL":
		return OidBool
	case "TINYINT", "SMALLINT", "INT16":
		return OidInt2
	case "INTEGER", "INT", "INT32":
		return OidInt4
	case "BIGINT", "INT64":
		return OidInt8
	case "FLOAT", "REAL", "FLOAT4":
		return OidFloat4
	case "DOUBLE", "FLOAT8":
		return OidFloat8
	case "VARCHAR", "TEXT", "STRING":
		return OidText
	case "BLOB", "BYTEA":
		return OidBytea
	case "DATE":
		return OidDate
	case "TIME":
		return OidTime
	case "DECIMAL", "NUMERIC":
		return OidNumeric
	case "UUID":
		return OidUuid
	case "JSON":
		return OidJson
	default:
		return OidText // Default to text for unknown types
	}
}

func (c *Connection) handleParse(msg *pgproto3.Parse) error {
	return HandleParse(c, msg)
}

func (c *Connection) handleBind(msg *pgproto3.Bind) error {
	return HandleBind(c, msg)
}

func (c *Connection) handleDescribe(msg *pgproto3.Describe) error {
	return HandleDescribe(c, msg)
}

func (c *Connection) handleExecute(msg *pgproto3.Execute) error {
	return HandleExecute(c, msg)
}

func (c *Connection) handleSync(msg *pgproto3.Sync) error {
	return HandleSync(c, msg)
}

func (c *Connection) handleClose(msg *pgproto3.Close) error {
	return HandleClose(c, msg)
}

// executeWithTimeout executes a SQL query with a timeout
// This enforces query execution time limits and cancels long-running queries
func (c *Connection) executeWithTimeout(ctx context.Context, eng *engine.Engine, sql string, timeout time.Duration) (*engine.QueryResult, error) {
	// Track query start time for metrics
	startTime := time.Now()

	// Create a context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Create a channel to receive the result
	type result struct {
		queryResult *engine.QueryResult
		err         error
	}
	resultChan := make(chan result, 1)

	// Execute query in a goroutine
	go func() {
		queryResult, err := eng.Execute(timeoutCtx, sql)
		resultChan <- result{queryResult: queryResult, err: err}
	}()

	// Wait for either completion or timeout
	select {
	case res := <-resultChan:
		// Query completed - record latency
		latencyMs := time.Since(startTime).Milliseconds()
		metrics.GlobalMetrics.RecordQuery(latencyMs)

		c.logger.Debug("query executed",
			slog.String("sql", sql),
			slog.Int64("latency_ms", latencyMs),
		)

		return res.queryResult, res.err

	case <-timeoutCtx.Done():
		// Query timed out
		latencyMs := time.Since(startTime).Milliseconds()

		c.logger.Warn("query execution timeout",
			slog.String("sql", sql),
			slog.Duration("timeout", timeout),
			slog.Int64("latency_ms", latencyMs),
		)

		// Send error to client
		errMsg := &pgproto3.ErrorResponse{
			Severity: "ERROR",
			Code:     "57014", // query_canceled
			Message:  fmt.Sprintf("canceling statement due to statement timeout (%s)", timeout),
		}
		c.backend.Send(errMsg)
		c.backend.Flush()

		return nil, fmt.Errorf("query execution timeout after %s", timeout)
	}
}

// truncate shortens a string to maxLen characters, adding "..." if truncated
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// formatRow converts a row of values to PostgreSQL text format.
// Pre-allocates the values slice with exact size to avoid resizing.
// Note: We cannot pool the [][]byte slice because it's passed to pgproto3.DataRow
// and we don't control when it's done being used.
func formatRow(row []any) [][]byte {
	values := make([][]byte, len(row))
	for j, val := range row {
		values[j] = formatValue(val)
	}
	return values
}

// formatRowWithTypes formats a row using column type information for proper encoding.
// This ensures types like UUID are formatted correctly for PostgreSQL clients.
// Pre-allocates the values slice with exact size to avoid resizing.
// Note: We cannot pool the [][]byte slice because it's passed to pgproto3.DataRow
// and we don't control when it's done being used.
func formatRowWithTypes(row []any, columns []engine.ColumnDesc) [][]byte {
	values := make([][]byte, len(row))
	for j, val := range row {
		if j < len(columns) {
			values[j] = formatValueWithType(val, columns[j].TypeName)
		} else {
			values[j] = formatValue(val)
		}
	}
	return values
}

// formatValueWithType formats a value based on its column type.
func formatValueWithType(val any, typeName string) []byte {
	if val == nil {
		return nil
	}

	// Handle UUID type specially - DuckDB returns as 16-byte []byte
	if strings.ToUpper(typeName) == "UUID" {
		if bytes, ok := val.([]byte); ok && len(bytes) == 16 {
			return formatUUIDBytes(bytes)
		}
	}

	// Fall back to standard formatting
	return formatValue(val)
}

// formatUUIDBytes converts a 16-byte UUID to standard string format.
// Format: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
func formatUUIDBytes(b []byte) []byte {
	if len(b) != 16 {
		return b
	}
	// Preallocate exactly 36 bytes for UUID string
	uuid := make([]byte, 36)
	hex.Encode(uuid[0:8], b[0:4])
	uuid[8] = '-'
	hex.Encode(uuid[9:13], b[4:6])
	uuid[13] = '-'
	hex.Encode(uuid[14:18], b[6:8])
	uuid[18] = '-'
	hex.Encode(uuid[19:23], b[8:10])
	uuid[23] = '-'
	hex.Encode(uuid[24:36], b[10:16])
	return uuid
}

// formatValue converts a value to PostgreSQL text format efficiently.
// Uses type-specific formatting instead of slow reflection-based fmt.Sprintf.
// This is critical for performance with large result sets.
//
// Note: For numeric types, we use strconv.Append* with nil as the first argument.
// This is more efficient than pooling buffers because:
// 1. strconv allocates exactly the right size in one allocation
// 2. Pooling would require get+append+copy+put operations (4 steps vs 1)
// 3. The returned []byte is passed to pgproto3.DataRow, so we can't reuse it
func formatValue(val any) []byte {
	if val == nil {
		return nil
	}

	switch v := val.(type) {
	case string:
		return []byte(v)
	case []byte:
		return v
	case int:
		return strconv.AppendInt(nil, int64(v), 10)
	case int8:
		return strconv.AppendInt(nil, int64(v), 10)
	case int16:
		return strconv.AppendInt(nil, int64(v), 10)
	case int32:
		return strconv.AppendInt(nil, int64(v), 10)
	case int64:
		return strconv.AppendInt(nil, v, 10)
	case uint:
		return strconv.AppendUint(nil, uint64(v), 10)
	case uint8:
		return strconv.AppendUint(nil, uint64(v), 10)
	case uint16:
		return strconv.AppendUint(nil, uint64(v), 10)
	case uint32:
		return strconv.AppendUint(nil, uint64(v), 10)
	case uint64:
		return strconv.AppendUint(nil, v, 10)
	case float32:
		return strconv.AppendFloat(nil, float64(v), 'g', -1, 32)
	case float64:
		return strconv.AppendFloat(nil, v, 'g', -1, 64)
	case bool:
		if v {
			return []byte("t")
		}
		return []byte("f")
	case time.Time:
		// PostgreSQL timestamp format
		return []byte(v.Format("2006-01-02 15:04:05.999999"))
	case map[string]any, []any:
		// JSON types - marshal to JSON string
		jsonBytes, err := json.Marshal(v)
		if err != nil {
			return []byte(fmt.Sprintf("%v", v))
		}
		return jsonBytes
	default:
		// Fallback for unknown types - try JSON first for complex types
		jsonBytes, err := json.Marshal(v)
		if err != nil {
			return []byte(fmt.Sprintf("%v", v))
		}
		return jsonBytes
	}
}

// isVerify2FAQuery checks if a query is a verify_2fa() call
func (c *Connection) isVerify2FAQuery(sql string) bool {
	normalized := strings.ToLower(strings.TrimSpace(sql))
	return strings.HasPrefix(normalized, "select verify_2fa") ||
		strings.HasPrefix(normalized, "select * from verify_2fa") ||
		strings.Contains(normalized, "verify_2fa()")
}

// handleVerify2FA handles the verify_2fa() function call
// Blocks until the connection is approved via WebAuthn or times out
func (c *Connection) handleVerify2FA(sql string) error {
	c.logger.Info("verify_2fa() called, waiting for approval",
		slog.String("user", c.user),
		slog.String("challenge_id", c.twoFAChallengeID),
	)

	// Build the approval URL
	approvalURL := fmt.Sprintf("/admin/approve-connection?challenge=%s", c.twoFAChallengeID)

	// Send a notice with the approval URL
	c.backend.Send(&pgproto3.NoticeResponse{
		Severity: "NOTICE",
		Code:     "00000",
		Message:  fmt.Sprintf("Open this URL to approve: %s", approvalURL),
	})
	c.backend.Send(&pgproto3.NoticeResponse{
		Severity: "NOTICE",
		Code:     "00000",
		Message:  "Waiting for security key approval... (timeout: 5 minutes)",
	})
	c.backend.Flush()

	// Poll for approval (check every second for up to 5 minutes)
	timeout := time.After(5 * time.Minute)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()

		case <-timeout:
			// Timeout - send error
			c.backend.Send(&pgproto3.ErrorResponse{
				Severity: "ERROR",
				Code:     "28000",
				Message:  "2FA approval timeout. Run SELECT verify_2fa() to try again.",
			})
			c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
			return c.backend.Flush()

		case <-ticker.C:
			// Check if still pending
			if !c.twoFAPending {
				// Approved! Send success response
				c.logger.Info("2FA approved, connection now active",
					slog.String("user", c.user),
				)

				// Send row description
				c.backend.Send(&pgproto3.RowDescription{
					Fields: []pgproto3.FieldDescription{
						{
							Name:         []byte("status"),
							DataTypeOID:  OidText,
							DataTypeSize: -1,
							TypeModifier: -1,
							Format:       0,
						},
					},
				})

				// Send success row
				c.backend.Send(&pgproto3.DataRow{
					Values: [][]byte{
						[]byte("approved"),
					},
				})

				c.backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
				c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
				return c.backend.Flush()
			}
		}
	}
}
