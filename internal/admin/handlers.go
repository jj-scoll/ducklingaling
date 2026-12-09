package admin

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// =============================================================================
// Health Check Handlers
// =============================================================================

// healthHandler returns 200 OK if the server is running (liveness check)
func (s *AdminServer) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status":"ok","timestamp":"%s"}`, time.Now().UTC().Format(time.RFC3339))
}

// readyHandler returns 200 OK if the server can handle requests (readiness check)
func (s *AdminServer) readyHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Check database connectivity
	if err := s.engine.HealthCheck(ctx); err != nil {
		slog.Warn("Readiness check failed", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintf(w, `{"status":"unavailable","error":"%s","timestamp":"%s"}`, err.Error(), time.Now().UTC().Format(time.RFC3339))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status":"ok","timestamp":"%s"}`, time.Now().UTC().Format(time.RFC3339))
}

// =============================================================================
// Authentication Handlers
// =============================================================================

// T012: GET /admin/login handler - render login form
// This handler is implemented in server.go as loginPageHandler

// T013: POST /admin/login handler - validate credentials, create session, redirect
func (s *AdminServer) loginHandler(w http.ResponseWriter, r *http.Request) {
	// Parse form data
	if err := r.ParseForm(); err != nil {
		slog.Error("Failed to parse login form", "error", err)
		s.renderLoginError(w, "Invalid form data")
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	// Validate credentials against config users
	if !s.validateCredentials(username, password) {
		slog.Warn("Failed login attempt", "username", username, "ip", r.RemoteAddr)
		// Audit log: failed login
		s.auditLogger.Log(username, AuditActionLoginFailed, fmt.Sprintf("Failed login attempt"), getClientIP(r))
		s.renderLoginError(w, "Invalid username or password")
		return
	}

	// Check if user has 2FA enabled
	user, err := s.loadUserByUsername(username)
	if err == nil && user.WebAuthnEnabled && len(user.WebAuthnCreds) > 0 {
		// Redirect to 2FA challenge page
		slog.Info("Password verified, redirecting to 2FA challenge", "username", username)
		http.Redirect(w, r, "/admin/2fa-challenge?username="+username, http.StatusSeeOther)
		return
	}

	// Log successful authentication (no 2FA)
	slog.Info("Successful login (no 2FA)", "username", username, "ip", r.RemoteAddr)

	// Audit log: successful login
	s.auditLogger.Log(username, AuditActionLoginSuccess, "Successful login (no 2FA)", getClientIP(r))

	// Get user role (default to admin if not set for backwards compatibility)
	userRole := "admin"
	if user != nil {
		userRole = user.GetRole()
	}

	// Create session
	sessionID := s.sessions.Create(username, userRole, r.RemoteAddr)

	// Set session cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Path:     "/admin/",
		MaxAge:   int(s.config.Admin.SessionTimeout.Seconds()),
		HttpOnly: true,
		Secure:   s.config.Admin.SecureCookies,
		SameSite: http.SameSiteStrictMode,
	})

	// Redirect to dashboard
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

// validateCredentials checks if the username and password are valid
func (s *AdminServer) validateCredentials(username, password string) bool {
	// Load users from database or file
	slog.Info("[AUTH DEBUG] validateCredentials called", "username", username, "using_db", s.configStore != nil)
	usersConfig, err := s.loadUsers()
	if err != nil {
		slog.Error("Failed to load users config", "error", err)
		return false
	}

	slog.Info("[AUTH DEBUG] Loaded users", "count", len(usersConfig.Users))

	// Find user by username
	for _, user := range usersConfig.Users {
		if user.Username == username {
			slog.Info("[AUTH DEBUG] Found user", "username", username, "has_cleartext", user.PasswordCleartext != "", "has_hash", user.PasswordHash != "")
			// For cleartext authentication
			if user.PasswordCleartext != "" {
				match := user.PasswordCleartext == password
				slog.Info("[AUTH DEBUG] Cleartext auth", "match", match)
				return match
			}
			// For MD5 authentication
			// MD5 hash format is md5(password + username)
			if user.PasswordHash != "" {
				expectedHash := computeMD5Hash(password, username)
				match := user.PasswordHash == expectedHash
				slog.Info("[AUTH DEBUG] MD5 auth", "stored_hash", user.PasswordHash, "computed_hash", expectedHash, "match", match)
				return match
			}
			slog.Info("[AUTH DEBUG] No password configured for user")
			return false
		}
	}

	slog.Info("[AUTH DEBUG] User not found", "username", username)
	return false
}

// computeMD5Hash computes the MD5 hash for password verification
// Format: md5(password + username) as hex string
func computeMD5Hash(password, username string) string {
	h := md5.New()
	h.Write([]byte(password))
	h.Write([]byte(username))
	return hex.EncodeToString(h.Sum(nil))
}

// renderLoginError re-renders the login page with an error message
func (s *AdminServer) renderLoginError(w http.ResponseWriter, errorMsg string) {
	data := map[string]interface{}{
		"Error": errorMsg,
	}
	err := s.templates["login.html"].ExecuteTemplate(w, "login.html", data)
	if err != nil {
		slog.Error("Failed to render login error page", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// T014: POST /admin/logout handler
// This handler is already implemented in server.go

// T021, T022, T023: Dashboard handlers
func (s *AdminServer) dashboardHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Collect server status
	status := s.collectServerStatus()

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "dashboard",
		"PageTitle":    "Dashboard",
		"PageSubtitle": "Server status and performance metrics",
		"Username":     username,
		"Status": map[string]interface{}{
			"Uptime":            status.UptimeFormatted,
			"ActiveConnections": status.ActiveConnections,
			"TotalConnections":  status.TotalConnections,
			"TotalQueries":      status.TotalQueries,
			"AvgLatency":        fmt.Sprintf("%d ms", status.AvgLatencyMs),
		},
		"Storage": map[string]interface{}{
			"Type": status.StorageType,
			"Path": status.StoragePath,
		},
		"Cache": map[string]interface{}{
			"Enabled":   status.CacheEnabled,
			"MaxMemory": status.CacheMaxMemory,
		},
		"Version": map[string]interface{}{
			"DuckDB":   status.DuckDBVersion,
			"DuckLake": status.DuckLakeVersion,
			"Platform": status.Platform,
		},
	}

	// Render template
	err := s.templates["dashboard.html"].ExecuteTemplate(w, "dashboard.html", data)
	if err != nil {
		slog.Error("Failed to render dashboard", "error", err)
		http.Error(w, "Failed to render dashboard", http.StatusInternalServerError)
	}
}

// dashboardStatsFragment returns just the stats grid HTML for HTMX updates
func (s *AdminServer) dashboardStatsFragment(w http.ResponseWriter, r *http.Request) {
	// Get server status
	status := s.collectServerStatus()

	// Prepare data for fragment
	data := map[string]interface{}{
		"Status": map[string]interface{}{
			"Uptime":            status.UptimeFormatted,
			"ActiveConnections": status.ActiveConnections,
			"TotalConnections":  status.TotalConnections,
			"TotalQueries":      status.TotalQueries,
			"AvgLatency":        fmt.Sprintf("%d ms", status.AvgLatencyMs),
		},
	}

	// Render just the fragment template
	err := s.templates["fragments/dashboard-stats.html"].Execute(w, data)
	if err != nil {
		slog.Error("Failed to render dashboard stats fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// T022: collectServerStatus gathers server status information
func (s *AdminServer) collectServerStatus() ServerStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status := ServerStatus{
		StartTime:       s.startTime,
		Uptime:          time.Since(s.startTime),
		UptimeFormatted: formatUptime(time.Since(s.startTime)),
	}

	// Collect metrics from GlobalMetrics
	metricsStats := metrics.GlobalMetrics.GetStats()
	status.ActiveConnections = metricsStats["connections_active"]
	status.TotalConnections = metricsStats["connections_total"]
	status.TotalQueries = metricsStats["queries_total"]
	status.AvgLatencyMs = metricsStats["query_latency_avg_ms"]

	// Collect storage info from config
	status.StorageType = s.config.Storage.Type
	if s.config.Storage.Type == "local" {
		status.StoragePath = s.config.Storage.Path
	} else if s.config.Storage.Type == "s3" && s.config.Storage.S3 != nil {
		status.StoragePath = fmt.Sprintf("s3://%s/%s", s.config.Storage.S3.Bucket, s.config.Storage.S3.Prefix)
	}

	// Collect catalog info
	status.CatalogType = s.config.Catalog.Type

	// Collect cache info
	status.CacheEnabled = s.config.Cache.Enabled
	status.CacheMaxMemory = s.config.Cache.MaxMemory

	// Get version info from engine
	if versionInfo, err := s.engine.GetVersionInfo(ctx); err == nil {
		status.DuckDBVersion = versionInfo.DuckDBVersion
		status.DuckLakeVersion = versionInfo.DuckLakeVersion
		status.Platform = versionInfo.Platform
	} else {
		status.DuckDBVersion = "unknown"
		status.DuckLakeVersion = "unknown"
		status.Platform = "unknown"
	}

	return status
}

// T023: formatUptime formats a duration as a human-readable uptime string
func formatUptime(d time.Duration) string {
	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

// T029, T030, T031, T032, T033: Table handlers

// T029: tablesHandler lists all tables
func (s *AdminServer) tablesHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Use cached table list for fast page loads
	tables, cacheTime := s.getTableCache()

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":     "tables",
		"PageTitle":      "Tables",
		"PageSubtitle":   "Browse and explore database tables",
		"Username":       username,
		"Tables":         tables,
		"CacheTime":      cacheTime.Format("15:04:05"),
		"CacheTimestamp": cacheTime.UnixMilli(),
	}

	// Render template
	err := s.templates["tables.html"].ExecuteTemplate(w, "tables.html", data)
	if err != nil {
		slog.Error("Failed to render tables page", "error", err)
		http.Error(w, "Failed to render tables page", http.StatusInternalServerError)
	}
}

// T030: tableDetailHandler shows details for a specific table
func (s *AdminServer) tableDetailHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Extract schema and table name from URL path
	// URL format: /admin/tables/{schema}/{name}
	path := strings.TrimPrefix(r.URL.Path, "/admin/tables/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		http.Error(w, "Invalid table path", http.StatusBadRequest)
		return
	}

	schema := parts[0]
	tableName := parts[1]

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Fetch table detail
	tableDetail, err := s.fetchTableDetail(ctx, schema, tableName)
	if err != nil {
		slog.Error("Failed to fetch table detail", "error", err, "schema", schema, "table", tableName)
		http.Error(w, "Failed to fetch table detail", http.StatusInternalServerError)
		return
	}

	// Fetch sample rows
	sampleCols, sampleRows, err := s.fetchSampleRows(ctx, schema, tableName, 5)
	if err != nil {
		slog.Warn("Failed to fetch sample rows", "error", err, "schema", schema, "table", tableName)
		// Continue without sample data
	} else {
		tableDetail.SampleCols = sampleCols
		tableDetail.SampleRows = sampleRows
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "tables",
		"PageTitle":    fmt.Sprintf("%s.%s", schema, tableName),
		"PageSubtitle": "Table structure and sample data",
		"Username":     username,
		"Schema":       tableDetail.Schema,
		"Name":         tableDetail.Name,
		"Columns":      convertColumnsForTemplate(tableDetail.Columns),
		"RowCount":     tableDetail.RowCount,
		"SampleData":   tableDetail.SampleRows,
	}

	// Render template
	err = s.templates["table.html"].ExecuteTemplate(w, "table.html", data)
	if err != nil {
		slog.Error("Failed to render table detail page", "error", err)
		http.Error(w, "Failed to render table detail page", http.StatusInternalServerError)
	}
}

// convertColumnsForTemplate converts ColumnInfo to a format suitable for templates
func convertColumnsForTemplate(columns []ColumnInfo) []map[string]interface{} {
	result := make([]map[string]interface{}, len(columns))
	for i, col := range columns {
		result[i] = map[string]interface{}{
			"Name":     col.Name,
			"Type":     col.DataType,
			"Nullable": col.IsNullable,
			"Default":  col.DefaultValue,
		}
	}
	return result
}

// T031: fetchTableList retrieves list of all tables using duckdb_tables()
// This matches the \dt psql command behavior
func (s *AdminServer) fetchTableList(ctx context.Context) ([]TableInfo, error) {
	// Query all table info with column counts in a single query
	sql := `
SELECT
    t.database_name,
    t.schema_name,
    t.table_name,
    (SELECT COUNT(*) FROM duckdb_columns() c
     WHERE c.database_name = t.database_name
       AND c.schema_name = t.schema_name
       AND c.table_name = t.table_name) as column_count
FROM duckdb_tables() t
WHERE t.schema_name NOT IN ('information_schema', 'pg_catalog')
  AND t.internal = false
ORDER BY t.database_name, t.schema_name, t.table_name`

	result, err := s.engine.QueryInformationSchemaTables(ctx, sql)
	if err != nil {
		slog.Error("Failed to fetch tables", "error", err)
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}

	slog.Info("Tables query returned", "row_count", len(result.Rows))

	// Build initial table list (without row counts)
	type tableWithMeta struct {
		dbName      string
		schema      string
		name        string
		columnCount int
		index       int
	}
	var tableMetas []tableWithMeta

	for _, row := range result.Rows {
		if len(row) < 4 {
			continue
		}

		dbName, _ := row[0].(string)
		schema, _ := row[1].(string)
		name, _ := row[2].(string)

		// Skip memory database tables (temporary tables)
		if dbName == "memory" || dbName == "system" || dbName == "temp" {
			continue
		}

		// Get column count from subquery
		var columnCount int
		switch v := row[3].(type) {
		case int64:
			columnCount = int(v)
		case int32:
			columnCount = int(v)
		}

		tableMetas = append(tableMetas, tableWithMeta{
			dbName:      dbName,
			schema:      schema,
			name:        name,
			columnCount: columnCount,
			index:       len(tableMetas),
		})
	}

	// Fetch row counts in parallel
	tables := make([]TableInfo, len(tableMetas))
	var wg sync.WaitGroup

	for _, meta := range tableMetas {
		wg.Add(1)
		go func(m tableWithMeta) {
			defer wg.Done()
			rowCount := s.getTableRowCount(ctx, m.dbName, m.schema, m.name)
			tables[m.index] = TableInfo{
				Schema:      m.schema,
				Name:        m.name,
				RowCount:    rowCount,
				ColumnCount: m.columnCount,
			}
		}(meta)
	}

	wg.Wait()

	slog.Info("Returning tables", "count", len(tables))
	return tables, nil
}

// findTableDatabase finds the database name for a given schema/table
func (s *AdminServer) findTableDatabase(ctx context.Context, schema, tableName string) string {
	sql := fmt.Sprintf(`
		SELECT database_name
		FROM duckdb_tables()
		WHERE schema_name = '%s' AND table_name = '%s'
		  AND internal = false
		LIMIT 1`,
		schema, tableName)

	result, err := s.engine.QueryInformationSchemaTables(ctx, sql)
	if err != nil || len(result.Rows) == 0 || len(result.Rows[0]) == 0 {
		return "lake" // Default fallback
	}

	if dbName, ok := result.Rows[0][0].(string); ok {
		return dbName
	}

	return "lake"
}

// getTableColumnCount gets the column count for a specific table
func (s *AdminServer) getTableColumnCount(ctx context.Context, dbName, schema, tableName string) int {
	sql := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM duckdb_columns()
		WHERE database_name = '%s'
		  AND schema_name = '%s'
		  AND table_name = '%s'`,
		dbName, schema, tableName)

	result, err := s.engine.QueryInformationSchemaTables(ctx, sql)
	if err != nil {
		return 0
	}

	if len(result.Rows) > 0 && len(result.Rows[0]) > 0 {
		if count, ok := result.Rows[0][0].(int64); ok {
			return int(count)
		}
	}

	return 0
}

// getTableRowCount gets the row count for a specific table
func (s *AdminServer) getTableRowCount(ctx context.Context, dbName, schema, tableName string) int64 {
	// Use the actual database name from duckdb_tables()
	sql := fmt.Sprintf("SELECT COUNT(*) FROM %s.%s.%s", dbName, schema, tableName)
	result, err := s.engine.QueryInformationSchemaTables(ctx, sql)
	if err != nil {
		slog.Debug("Row count query failed, trying fallback", "error", err, "db", dbName, "schema", schema, "table", tableName)
		// Fallback: try without database prefix
		sql = fmt.Sprintf("SELECT COUNT(*) FROM %s.%s", schema, tableName)
		result, err = s.engine.QueryInformationSchemaTables(ctx, sql)
		if err != nil {
			slog.Warn("Row count fallback also failed", "error", err, "schema", schema, "table", tableName)
			return 0
		}
	}

	if len(result.Rows) > 0 && len(result.Rows[0]) > 0 {
		switch v := result.Rows[0][0].(type) {
		case int64:
			return v
		case int32:
			return int64(v)
		case uint64:
			return int64(v)
		case float64:
			return int64(v)
		default:
			slog.Warn("Unexpected type for row count", "type", fmt.Sprintf("%T", result.Rows[0][0]), "value", result.Rows[0][0])
		}
	}

	return 0
}

// T032: fetchTableDetail retrieves detailed information about a specific table
func (s *AdminServer) fetchTableDetail(ctx context.Context, schema, tableName string) (*TableDetail, error) {
	// First, find the database name for this table
	dbName := s.findTableDatabase(ctx, schema, tableName)

	// Use duckdb_columns() to get column details
	sql := fmt.Sprintf(`
		SELECT
			column_name,
			data_type,
			is_nullable,
			column_default,
			column_index
		FROM duckdb_columns()
		WHERE schema_name = '%s' AND table_name = '%s'
		  AND database_name = '%s'
		ORDER BY column_index
	`, schema, tableName, dbName)

	result, err := s.engine.QueryInformationSchemaColumns(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns: %w", err)
	}

	columns := make([]ColumnInfo, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) < 5 {
			continue
		}

		name, _ := row[0].(string)
		dataType, _ := row[1].(string)
		isNullable := false
		if nullable, ok := row[2].(bool); ok {
			isNullable = nullable
		}
		defaultValue := ""
		if row[3] != nil {
			defaultValue = fmt.Sprintf("%v", row[3])
		}
		ordinalPos := 0
		if pos, ok := row[4].(int64); ok {
			ordinalPos = int(pos)
		} else if pos, ok := row[4].(int32); ok {
			ordinalPos = int(pos)
		}

		columns = append(columns, ColumnInfo{
			Name:         name,
			DataType:     dataType,
			IsNullable:   isNullable,
			DefaultValue: defaultValue,
			OrdinalPos:   ordinalPos,
		})
	}

	// Get row count
	rowCount := s.getTableRowCount(ctx, dbName, schema, tableName)

	return &TableDetail{
		Schema:   schema,
		Name:     tableName,
		Columns:  columns,
		RowCount: rowCount,
	}, nil
}

// T033: fetchSampleRows retrieves sample rows from a table
func (s *AdminServer) fetchSampleRows(ctx context.Context, schema, tableName string, limit int) ([]string, [][]interface{}, error) {
	// Find the database name for this table
	dbName := s.findTableDatabase(ctx, schema, tableName)

	// Use the actual database name
	sql := fmt.Sprintf("SELECT * FROM %s.%s.%s LIMIT %d", dbName, schema, tableName, limit)

	result, err := s.engine.QueryInformationSchemaTables(ctx, sql)
	if err != nil {
		// Fallback: try without database prefix
		sql = fmt.Sprintf("SELECT * FROM %s.%s LIMIT %d", schema, tableName, limit)
		result, err = s.engine.QueryInformationSchemaTables(ctx, sql)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to query sample rows: %w", err)
		}
	}

	// Extract column names
	columnNames := make([]string, len(result.Columns))
	for i, col := range result.Columns {
		columnNames[i] = col.Name
	}

	return columnNames, result.Rows, nil
}

// T038, T039, T040: Query handlers

// T038: queryPageHandler renders the query page
// This handler is already implemented in server.go

// T039: queryHandler executes a SQL query
func (s *AdminServer) queryHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Parse form data
	if err := r.ParseForm(); err != nil {
		slog.Error("Failed to parse query form", "error", err)
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	sql := r.FormValue("sql")
	limitStr := r.FormValue("limit")
	if limitStr == "" {
		limitStr = "100"
	}

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit < 1 {
		limit = 100
	}

	// Validate query is read-only
	if !IsReadOnlyQuery(sql) {
		slog.Warn("Rejected non-read-only query attempt", "sql", sql, "ip", r.RemoteAddr)

		data := map[string]interface{}{
			"ActivePage":   "query",
			"PageTitle":    "Query",
			"PageSubtitle": "Execute SQL queries against your database",
			"Username":     username,
			"SQL":          sql,
			"Result": &QueryResult{
				Error: "Only read-only queries (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH) are allowed in the admin interface",
			},
		}

		err := s.templates["query.html"].ExecuteTemplate(w, "query.html", data)
		if err != nil {
			slog.Error("Failed to render query page", "error", err)
			http.Error(w, "Failed to render query page", http.StatusInternalServerError)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Execute query
	queryResult := s.executeQuery(ctx, sql, limit)

	// Record query in history
	historyEntry := QueryHistoryEntry{
		SQL:           sql,
		Username:      username,
		Timestamp:     time.Now(),
		ExecutionTime: queryResult.ExecutionTime,
		RowCount:      queryResult.RowCount,
		Success:       queryResult.Error == "",
		ErrorMessage:  queryResult.Error,
	}
	s.queryHistory.Add(historyEntry)

	// Get recent history for display
	historyEntries := s.queryHistory.GetRecent(20) // Show last 20 queries
	historyViews := s.formatQueryHistory(historyEntries)

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "query",
		"PageTitle":    "Query",
		"PageSubtitle": "Execute SQL queries against your database",
		"Username":     username,
		"SQL":          sql,
		"Result":       queryResult,
		"History":      historyViews,
	}

	// Render template
	err = s.templates["query.html"].ExecuteTemplate(w, "query.html", data)
	if err != nil {
		slog.Error("Failed to render query page", "error", err)
		http.Error(w, "Failed to render query page", http.StatusInternalServerError)
	}
}

// T040: executeQuery executes a SQL query and returns the result
func (s *AdminServer) executeQuery(ctx context.Context, sql string, limit int) *QueryResult {
	startTime := time.Now()

	// Add limit to query if not already present
	sqlWithLimit := sql
	if !strings.Contains(strings.ToUpper(sql), "LIMIT") {
		sqlWithLimit = fmt.Sprintf("%s LIMIT %d", sql, limit)
	}

	// Execute query via engine
	result, err := s.engine.Execute(ctx, sqlWithLimit)
	executionTime := time.Since(startTime)

	if err != nil {
		return &QueryResult{
			Error:         err.Error(),
			ExecutionTime: executionTime,
		}
	}

	// Convert engine.QueryResult to admin.QueryResult
	columns := make([]string, len(result.Columns))
	for i, col := range result.Columns {
		columns[i] = col.Name
	}

	return &QueryResult{
		Columns:       columns,
		Rows:          result.Rows,
		RowCount:      len(result.Rows),
		TruncatedAt:   limit,
		ExecutionTime: executionTime,
	}
}

// exportCSVHandler executes a query and returns results as CSV file download
func (s *AdminServer) exportCSVHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse form data
	if err := r.ParseForm(); err != nil {
		slog.Error("Failed to parse export form", "error", err)
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	sql := r.FormValue("sql")

	// Validate query is read-only
	if !IsReadOnlyQuery(sql) {
		slog.Warn("Rejected non-read-only query export attempt", "sql", sql, "ip", r.RemoteAddr)
		http.Error(w, "Only read-only queries (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH) are allowed", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Execute query (without limit for full export)
	result, err := s.engine.Execute(ctx, sql)
	if err != nil {
		slog.Error("Export query failed", "error", err, "sql", sql)
		http.Error(w, fmt.Sprintf("Query failed: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	// Set headers for CSV download
	timestamp := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("query_export_%s.csv", timestamp)
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	// Write CSV header
	for i, col := range result.Columns {
		if i > 0 {
			w.Write([]byte(","))
		}
		// Quote column names if they contain special characters
		colName := col.Name
		if strings.ContainsAny(colName, ",\"\n\r") {
			colName = fmt.Sprintf(`"%s"`, strings.ReplaceAll(colName, `"`, `""`))
		}
		w.Write([]byte(colName))
	}
	w.Write([]byte("\n"))

	// Write CSV rows
	for _, row := range result.Rows {
		for j, val := range row {
			if j > 0 {
				w.Write([]byte(","))
			}
			if val == nil {
				// NULL values are empty in CSV
			} else {
				strVal := fmt.Sprintf("%v", val)
				// Quote values if they contain special characters
				if strings.ContainsAny(strVal, ",\"\n\r") {
					strVal = fmt.Sprintf(`"%s"`, strings.ReplaceAll(strVal, `"`, `""`))
				}
				w.Write([]byte(strVal))
			}
		}
		w.Write([]byte("\n"))
	}

	slog.Info("CSV export complete", "rows", len(result.Rows), "ip", r.RemoteAddr)
}

// exportJSONHandler executes a query and returns results as JSON file download
func (s *AdminServer) exportJSONHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse form data
	if err := r.ParseForm(); err != nil {
		slog.Error("Failed to parse export form", "error", err)
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	sql := r.FormValue("sql")

	// Validate query is read-only
	if !IsReadOnlyQuery(sql) {
		slog.Warn("Rejected non-read-only query export attempt", "sql", sql, "ip", r.RemoteAddr)
		http.Error(w, "Only read-only queries (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH) are allowed", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Execute query (without limit for full export)
	result, err := s.engine.Execute(ctx, sql)
	if err != nil {
		slog.Error("Export query failed", "error", err, "sql", sql)
		http.Error(w, fmt.Sprintf("Query failed: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	// Set headers for JSON download
	timestamp := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("query_export_%s.json", timestamp)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	// Build JSON structure
	type JSONRow map[string]interface{}
	jsonData := make([]JSONRow, 0, len(result.Rows))

	for _, row := range result.Rows {
		jsonRow := make(JSONRow)
		for i, val := range row {
			if i < len(result.Columns) {
				jsonRow[result.Columns[i].Name] = val
			}
		}
		jsonData = append(jsonData, jsonRow)
	}

	// Encode and write JSON
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(jsonData); err != nil {
		slog.Error("Failed to encode JSON", "error", err)
		return
	}

	slog.Info("JSON export complete", "rows", len(result.Rows), "ip", r.RemoteAddr)
}

// --- User storage abstraction helpers ---
// These functions abstract away whether users are stored in a database or file.

// loadUsers loads all users from the database or file, depending on config
func (s *AdminServer) loadUsers() (*config.UsersConfig, error) {
	if s.configStore != nil {
		return s.configStore.GetUsers()
	}
	return config.LoadUsers(s.config.Auth.UsersFile)
}

// saveUsers saves all users to the database or file
func (s *AdminServer) saveUsers(users *config.UsersConfig) error {
	if s.configStore != nil {
		return s.configStore.SaveUsers(users)
	}
	return config.SaveUsers(s.config.Auth.UsersFile, users)
}

// saveUser saves a single user to the database or file
func (s *AdminServer) saveUser(user *config.User) error {
	if s.configStore != nil {
		return s.configStore.SaveUser(user)
	}
	// For file-based storage, need to load all users, update, and save
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return err
	}
	// Find and update or append
	found := false
	for i := range usersConfig.Users {
		if usersConfig.Users[i].Username == user.Username {
			usersConfig.Users[i] = *user
			found = true
			break
		}
	}
	if !found {
		usersConfig.Users = append(usersConfig.Users, *user)
	}
	return config.SaveUsers(s.config.Auth.UsersFile, usersConfig)
}

// deleteUserByUsername deletes a user by username from the database or file
func (s *AdminServer) deleteUserByUsername(username string) error {
	if s.configStore != nil {
		return s.configStore.DeleteUser(username)
	}
	// For file-based storage, need to load all users, remove, and save
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return err
	}
	newUsers := make([]config.User, 0, len(usersConfig.Users))
	for _, user := range usersConfig.Users {
		if user.Username != username {
			newUsers = append(newUsers, user)
		}
	}
	usersConfig.Users = newUsers
	return config.SaveUsers(s.config.Auth.UsersFile, usersConfig)
}

// --- End user storage abstraction helpers ---

// T045, T046, T047: Config handlers

// T045: configHandler displays and saves server configuration
func (s *AdminServer) configHandler(w http.ResponseWriter, r *http.Request) {
	// Handle POST request to save configuration
	if r.Method == http.MethodPost {
		s.saveConfigHandler(w, r)
		return
	}

	// Only allow GET requests for display
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Check for success/error message from redirect
	successMsg := r.URL.Query().Get("success")
	errorMsg := r.URL.Query().Get("error")

	// Build configuration view
	configView := s.buildConfigView()

	// Determine if saving is possible (DB-backed or file-based)
	canSave := s.configStore != nil || s.configPath != ""
	configSource := "file"
	if s.configStore != nil {
		configSource = "database"
	}

	// Prepare data for template with page context
	data := map[string]interface{}{
		"ActivePage":    "config",
		"PageTitle":     "Configuration",
		"PageSubtitle":  "Server settings and configuration",
		"Username":      username,
		"Config":        configView,
		"CanSave":       canSave,
		"ConfigPath":    s.configPath,
		"ConfigSource":  configSource,
		"UsingDatabase": s.configStore != nil,
		"SuccessMsg":    successMsg,
		"ErrorMsg":      errorMsg,
	}

	// Render template
	err := s.templates["config.html"].ExecuteTemplate(w, "config.html", data)
	if err != nil {
		slog.Error("Failed to render config page", "error", err)
		http.Error(w, "Failed to render config page", http.StatusInternalServerError)
	}
}

// saveConfigHandler handles POST requests to save configuration changes
func (s *AdminServer) saveConfigHandler(w http.ResponseWriter, r *http.Request) {
	// Check if we can save (DB-backed or file-based)
	if s.configStore == nil && s.configPath == "" {
		http.Redirect(w, r, "/admin/config?error=Cannot+save:+no+config+storage+available", http.StatusSeeOther)
		return
	}

	// Parse form data
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/admin/config?error=Failed+to+parse+form+data", http.StatusSeeOther)
		return
	}

	// Update config from form values
	cfg := s.config

	// Server settings
	if port := r.FormValue("server_port"); port != "" {
		if p, err := strconv.Atoi(port); err == nil && p > 0 && p <= 65535 {
			cfg.Server.Port = p
		}
	}
	if host := r.FormValue("server_host"); host != "" {
		cfg.Server.Host = host
	}
	if maxConns := r.FormValue("server_max_connections"); maxConns != "" {
		if m, err := strconv.Atoi(maxConns); err == nil && m > 0 {
			cfg.Server.MaxConnections = m
		}
	}
	if timeout := r.FormValue("server_query_timeout"); timeout != "" {
		if d, err := time.ParseDuration(timeout); err == nil && d > 0 {
			cfg.Server.QueryTimeout = d
		}
	}
	if maxRows := r.FormValue("server_max_result_rows"); maxRows != "" {
		if m, err := strconv.Atoi(maxRows); err == nil && m >= 0 {
			cfg.Server.MaxResultRows = m
		}
	}

	// Auth settings
	if method := r.FormValue("auth_method"); method != "" {
		cfg.Auth.Method = method
	}
	if usersFile := r.FormValue("auth_users_file"); usersFile != "" {
		cfg.Auth.UsersFile = usersFile
	}

	// Storage settings
	if storageType := r.FormValue("storage_type"); storageType != "" {
		cfg.Storage.Type = storageType
	}
	if storagePath := r.FormValue("storage_path"); storagePath != "" {
		cfg.Storage.Path = storagePath
	}

	// S3 settings (only if storage type is s3 or fields are provided)
	s3Bucket := r.FormValue("storage_s3_bucket")
	s3Region := r.FormValue("storage_s3_region")
	if s3Bucket != "" || s3Region != "" {
		if cfg.Storage.S3 == nil {
			cfg.Storage.S3 = &config.S3Config{}
		}
		cfg.Storage.S3.Bucket = s3Bucket
		cfg.Storage.S3.Prefix = r.FormValue("storage_s3_prefix")
		cfg.Storage.S3.Region = s3Region
		cfg.Storage.S3.Endpoint = r.FormValue("storage_s3_endpoint")
		cfg.Storage.S3.CredentialSource = r.FormValue("storage_s3_credential_source")
		cfg.Storage.S3.Profile = r.FormValue("storage_s3_profile")
		refresh := r.FormValue("storage_s3_refresh") == "on"
		cfg.Storage.S3.Refresh = &refresh
	}

	// Catalog settings
	if catalogType := r.FormValue("catalog_type"); catalogType != "" {
		cfg.Catalog.Type = catalogType
	}
	cfg.Catalog.Path = r.FormValue("catalog_path")
	if connStr := r.FormValue("catalog_connection_string"); connStr != "" {
		cfg.Catalog.ConnectionString = connStr
	}

	// Catalog AWS Secret settings
	awsSecretName := r.FormValue("catalog_aws_secret_name")
	if awsSecretName != "" {
		if cfg.Catalog.AWSSecret == nil {
			cfg.Catalog.AWSSecret = &config.AWSSecretConfig{}
		}
		cfg.Catalog.AWSSecret.Name = awsSecretName
		cfg.Catalog.AWSSecret.Region = r.FormValue("catalog_aws_secret_region")
		cfg.Catalog.AWSSecret.Profile = r.FormValue("catalog_aws_secret_profile")
	} else {
		cfg.Catalog.AWSSecret = nil
	}

	// Cache settings
	cfg.Cache.Enabled = r.FormValue("cache_enabled") == "on"
	if maxMem := r.FormValue("cache_max_memory"); maxMem != "" {
		cfg.Cache.MaxMemory = maxMem
	}
	cfg.Cache.Path = r.FormValue("cache_path")

	// DuckDB settings
	if threads := r.FormValue("duckdb_threads"); threads != "" {
		if t, err := strconv.Atoi(threads); err == nil && t >= 0 {
			cfg.DuckDB.Threads = t
		}
	}
	cfg.DuckDB.MemoryLimit = r.FormValue("duckdb_memory_limit")
	if compression := r.FormValue("duckdb_parquet_compression"); compression != "" {
		cfg.DuckDB.ParquetCompression = compression
	}
	if compressionLevel := r.FormValue("duckdb_parquet_compression_level"); compressionLevel != "" {
		if l, err := strconv.Atoi(compressionLevel); err == nil && l >= 1 && l <= 22 {
			cfg.DuckDB.ParquetCompressionLevel = l
		}
	}
	if rowGroupSize := r.FormValue("duckdb_parquet_row_group_size"); rowGroupSize != "" {
		if s, err := strconv.Atoi(rowGroupSize); err == nil && s >= 0 {
			cfg.DuckDB.ParquetRowGroupSize = s
		}
	}
	if dictRatio := r.FormValue("duckdb_parquet_dictionary_ratio"); dictRatio != "" {
		if f, err := strconv.ParseFloat(dictRatio, 64); err == nil {
			cfg.DuckDB.ParquetDictionaryRatioThreshold = f
		}
	}

	// Maintenance settings
	cfg.Maintenance.Enabled = r.FormValue("maintenance_enabled") == "on"
	cfg.Maintenance.DryRun = r.FormValue("maintenance_dry_run") == "on"
	if checkpointInterval := r.FormValue("maintenance_checkpoint_interval"); checkpointInterval != "" {
		if d, err := time.ParseDuration(checkpointInterval); err == nil {
			cfg.Maintenance.CheckpointInterval = d
		}
	}
	if expireSnapshotsInterval := r.FormValue("maintenance_expire_snapshots_interval"); expireSnapshotsInterval != "" {
		if d, err := time.ParseDuration(expireSnapshotsInterval); err == nil {
			cfg.Maintenance.ExpireSnapshotsInterval = d
		}
	}
	if expireSnapshotsOlderThan := r.FormValue("maintenance_expire_snapshots_older_than"); expireSnapshotsOlderThan != "" {
		if d, err := time.ParseDuration(expireSnapshotsOlderThan); err == nil {
			cfg.Maintenance.ExpireSnapshotsOlderThan = d
		}
	}
	if cleanupFilesInterval := r.FormValue("maintenance_cleanup_files_interval"); cleanupFilesInterval != "" {
		if d, err := time.ParseDuration(cleanupFilesInterval); err == nil {
			cfg.Maintenance.CleanupFilesInterval = d
		}
	}
	if cleanupFilesOlderThan := r.FormValue("maintenance_cleanup_files_older_than"); cleanupFilesOlderThan != "" {
		if d, err := time.ParseDuration(cleanupFilesOlderThan); err == nil {
			cfg.Maintenance.CleanupFilesOlderThan = d
		}
	}
	if orphanCleanupInterval := r.FormValue("maintenance_orphan_cleanup_interval"); orphanCleanupInterval != "" {
		if d, err := time.ParseDuration(orphanCleanupInterval); err == nil {
			cfg.Maintenance.OrphanCleanupInterval = d
		}
	}
	if mergeFilesInterval := r.FormValue("maintenance_merge_files_interval"); mergeFilesInterval != "" {
		if d, err := time.ParseDuration(mergeFilesInterval); err == nil {
			cfg.Maintenance.MergeFilesInterval = d
		}
	}
	if rewriteFilesInterval := r.FormValue("maintenance_rewrite_files_interval"); rewriteFilesInterval != "" {
		if d, err := time.ParseDuration(rewriteFilesInterval); err == nil {
			cfg.Maintenance.RewriteFilesInterval = d
		}
	}
	if rewriteDeleteThreshold := r.FormValue("maintenance_rewrite_delete_threshold"); rewriteDeleteThreshold != "" {
		if f, err := strconv.ParseFloat(rewriteDeleteThreshold, 64); err == nil && f >= 0 && f <= 1 {
			cfg.Maintenance.RewriteDeleteThreshold = f
		}
	}

	// Admin settings
	cfg.Admin.Enabled = r.FormValue("admin_enabled") == "on"
	if adminPort := r.FormValue("admin_port"); adminPort != "" {
		if p, err := strconv.Atoi(adminPort); err == nil && p > 0 && p <= 65535 {
			cfg.Admin.Port = p
		}
	}
	if sessionTimeout := r.FormValue("admin_session_timeout"); sessionTimeout != "" {
		if d, err := time.ParseDuration(sessionTimeout); err == nil && d > 0 {
			cfg.Admin.SessionTimeout = d
		}
	}
	cfg.Admin.SecureCookies = r.FormValue("admin_secure_cookies") == "on"

	// Save config to database or file
	var saveErr error
	if s.configStore != nil {
		saveErr = s.configStore.SaveConfig(cfg)
		if saveErr == nil {
			slog.Info("Configuration saved to database")
		}
	} else {
		saveErr = cfg.SaveConfig(s.configPath)
		if saveErr == nil {
			slog.Info("Configuration saved", "path", s.configPath)
		}
	}

	if saveErr != nil {
		slog.Error("Failed to save config", "error", saveErr)
		http.Redirect(w, r, "/admin/config?error=Failed+to+save:+"+url.QueryEscape(saveErr.Error()), http.StatusSeeOther)
		return
	}

	// Audit log: configuration changed
	changedBy := s.getSessionUsername(r)
	details := "Configuration updated via admin UI"
	s.auditLogger.Log(changedBy, AuditActionConfigChanged, details, getClientIP(r))

	http.Redirect(w, r, "/admin/config?success=Configuration+saved+successfully", http.StatusSeeOther)
}

// T046: buildConfigView builds a configuration view for display
func (s *AdminServer) buildConfigView() ConfigView {
	cfg := s.config

	view := ConfigView{
		Server: ServerConfigView{
			Port:           cfg.Server.Port,
			Host:           cfg.Server.Host,
			MaxConnections: cfg.Server.MaxConnections,
			QueryTimeout:   cfg.Server.QueryTimeout.String(),
			MaxResultRows:  cfg.Server.MaxResultRows,
		},
		Auth: AuthConfigView{
			Method:    cfg.Auth.Method,
			UsersFile: cfg.Auth.UsersFile,
		},
		Storage: StorageConfigView{
			Type: cfg.Storage.Type,
			Path: cfg.Storage.Path,
		},
		Catalog: CatalogConfigView{
			Type: cfg.Catalog.Type,
			Path: cfg.Catalog.Path,
		},
		Cache: CacheConfigView{
			Enabled:   cfg.Cache.Enabled,
			MaxMemory: cfg.Cache.MaxMemory,
			Path:      cfg.Cache.Path,
		},
		DuckDB: DuckDBConfigView{
			Threads:                         cfg.DuckDB.Threads,
			MemoryLimit:                     cfg.DuckDB.MemoryLimit,
			ParquetCompression:              cfg.DuckDB.ParquetCompression,
			ParquetCompressionLevel:         cfg.DuckDB.ParquetCompressionLevel,
			ParquetRowGroupSize:             cfg.DuckDB.ParquetRowGroupSize,
			ParquetDictionaryRatioThreshold: cfg.DuckDB.ParquetDictionaryRatioThreshold,
		},
		Maintenance: MaintenanceConfigView{
			Enabled:                  cfg.Maintenance.Enabled,
			CheckpointInterval:       formatDuration(cfg.Maintenance.CheckpointInterval),
			ExpireSnapshotsInterval:  formatDuration(cfg.Maintenance.ExpireSnapshotsInterval),
			ExpireSnapshotsOlderThan: formatDuration(cfg.Maintenance.ExpireSnapshotsOlderThan),
			CleanupFilesInterval:     formatDuration(cfg.Maintenance.CleanupFilesInterval),
			CleanupFilesOlderThan:    formatDuration(cfg.Maintenance.CleanupFilesOlderThan),
			OrphanCleanupInterval:    formatDuration(cfg.Maintenance.OrphanCleanupInterval),
			MergeFilesInterval:       formatDuration(cfg.Maintenance.MergeFilesInterval),
			RewriteFilesInterval:     formatDuration(cfg.Maintenance.RewriteFilesInterval),
			RewriteDeleteThreshold:   cfg.Maintenance.RewriteDeleteThreshold,
			DryRun:                   cfg.Maintenance.DryRun,
		},
		Admin: AdminConfigView{
			Enabled:        cfg.Admin.Enabled,
			Port:           cfg.Admin.Port,
			SessionTimeout: formatDuration(cfg.Admin.SessionTimeout),
			SecureCookies:  cfg.Admin.SecureCookies,
		},
	}

	// Handle S3 configuration if present
	if cfg.Storage.S3 != nil {
		view.Storage.S3 = &S3ConfigView{
			Bucket:           cfg.Storage.S3.Bucket,
			Prefix:           cfg.Storage.S3.Prefix,
			Region:           cfg.Storage.S3.Region,
			Endpoint:         cfg.Storage.S3.Endpoint,
			CredentialSource: cfg.Storage.S3.CredentialSource,
			Profile:          cfg.Storage.S3.Profile,
			Refresh:          cfg.Storage.S3.Refresh != nil && *cfg.Storage.S3.Refresh,
		}
	}

	// Handle catalog connection string masking
	if cfg.Catalog.ConnectionString != "" {
		view.Catalog.ConnectionString = maskPassword(cfg.Catalog.ConnectionString)
	}

	// Handle AWS Secret configuration if present
	if cfg.Catalog.AWSSecret != nil {
		view.Catalog.AWSSecret = &AWSSecretConfigView{
			Name:    cfg.Catalog.AWSSecret.Name,
			Region:  cfg.Catalog.AWSSecret.Region,
			Profile: cfg.Catalog.AWSSecret.Profile,
		}
	}

	return view
}

// formatDuration formats a time.Duration as a human-readable string
func formatDuration(d time.Duration) string {
	if d == 0 {
		return "disabled"
	}
	return d.String()
}

// T047: maskPassword masks password in connection strings
func maskPassword(connStr string) string {
	if connStr == "" {
		return ""
	}

	// Handle URI format: postgres://user:password@host:port/db
	if strings.Contains(connStr, "://") {
		re := regexp.MustCompile(`(://[^:]+:)[^@]+(@)`)
		return re.ReplaceAllString(connStr, "${1}****${2}")
	}

	// Handle libpq format: dbname=db user=user password=pass host=host
	re := regexp.MustCompile(`password=\S+`)
	return re.ReplaceAllString(connStr, "password=****")
}

// T052, T053: Logging
// Authentication logging is implemented in loginHandler
// Query rejection logging is implemented in queryHandler

// usersHandler displays and manages configured users
func (s *AdminServer) usersHandler(w http.ResponseWriter, r *http.Request) {
	// Get username from session for display
	sessionUsername := s.getSessionUsername(r)
	var successMsg, errorMsg string

	// Handle POST requests for user management
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			errorMsg = "Invalid form data"
		} else {
			action := r.FormValue("action")
			switch action {
			case "save":
				errorMsg = s.handleUserSave(r)
				if errorMsg == "" {
					successMsg = "User updated successfully"
				}
			case "add":
				errorMsg = s.handleUserAdd(r)
				if errorMsg == "" {
					successMsg = "User added successfully"
				}
			case "delete":
				errorMsg = s.handleUserDelete(r)
				if errorMsg == "" {
					successMsg = "User deleted successfully"
				}
			default:
				errorMsg = "Unknown action"
			}
		}
	}

	// Load users from database or file
	usersConfig, err := s.loadUsers()
	if err != nil {
		slog.Error("Failed to load users config", "error", err)
	}

	// Convert to view models with editable fields
	users := make([]UserView, 0)
	if usersConfig != nil {
		for _, user := range usersConfig.Users {
			authMethod := "cleartext"
			if user.PasswordHash != "" && user.PasswordCleartext == "" {
				authMethod = "md5"
			}
			users = append(users, UserView{
				Username:          user.Username,
				AuthMethod:        authMethod,
				PasswordCleartext: user.PasswordCleartext,
				Databases:         user.Databases,
				DatabasesStr:      strings.Join(user.Databases, ", "),
				Role:              user.GetRole(),
			})
		}
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "users",
		"PageTitle":    "Users",
		"PageSubtitle": "Manage database users and authentication",
		"Username":     sessionUsername,
		"Users":        users,
		"AuthMethod":   s.config.Auth.Method,
		"UsersFile":    s.config.Auth.UsersFile,
		"Success":      successMsg,
		"Error":        errorMsg,
	}

	// Render template
	err = s.templates["users.html"].ExecuteTemplate(w, "users.html", data)
	if err != nil {
		slog.Error("Failed to render users page", "error", err)
		http.Error(w, "Failed to render users page", http.StatusInternalServerError)
	}
}

// handleUserSave updates an existing user's password and database access
func (s *AdminServer) handleUserSave(r *http.Request) string {
	username := r.FormValue("username")
	password := r.FormValue("password")
	role := r.FormValue("role")
	databasesStr := r.FormValue("databases")

	if username == "" {
		return "Username is required"
	}

	// Validate role
	if role != "" && role != "admin" && role != "viewer" {
		return "Invalid role specified"
	}

	usersConfig, err := s.loadUsers()
	if err != nil {
		slog.Error("Failed to load users for save", "error", err)
		return "Failed to load users"
	}

	// Find and update the user
	found := false
	for i, user := range usersConfig.Users {
		if user.Username == username {
			found = true
			if password != "" {
				usersConfig.Users[i].PasswordCleartext = password
				// Clear MD5 hash when setting cleartext password
				usersConfig.Users[i].PasswordHash = ""
			}
			if role != "" {
				usersConfig.Users[i].Role = role
			}
			usersConfig.Users[i].Databases = parseDatabaseList(databasesStr)
			break
		}
	}

	if !found {
		return "User not found"
	}

	if err := s.saveUsers(usersConfig); err != nil {
		slog.Error("Failed to save users config", "error", err)
		return "Failed to save users"
	}

	slog.Info("User updated via admin UI", "username", username, "updated_by", s.getSessionUsername(r))

	// Audit log: user updated
	updatedBy := s.getSessionUsername(r)
	details := fmt.Sprintf("User '%s' updated by '%s'", username, updatedBy)
	if password != "" {
		details += " (password changed)"
	}
	if databasesStr != "" {
		details += fmt.Sprintf(" (databases: %s)", databasesStr)
	}
	s.auditLogger.Log(updatedBy, AuditActionUserUpdated, details, getClientIP(r))

	return ""
}

// handleUserAdd creates a new user
func (s *AdminServer) handleUserAdd(r *http.Request) string {
	username := r.FormValue("new_username")
	password := r.FormValue("new_password")
	role := r.FormValue("new_role")
	databasesStr := r.FormValue("new_databases")

	if username == "" {
		return "Username is required"
	}
	if password == "" {
		return "Password is required"
	}

	// Validate and default role
	if role == "" {
		role = "admin"
	}
	if role != "admin" && role != "viewer" {
		return "Invalid role specified"
	}

	usersConfig, err := s.loadUsers()
	if err != nil {
		slog.Error("Failed to load users for add", "error", err)
		return "Failed to load users"
	}

	// Check for duplicate username
	for _, user := range usersConfig.Users {
		if user.Username == username {
			return "User already exists"
		}
	}

	// Add new user
	newUser := config.User{
		Username:          username,
		PasswordCleartext: password,
		Role:              role,
		Databases:         parseDatabaseList(databasesStr),
	}

	// Use saveUser for efficiency when DB-backed, or saveUsers for file-backed
	if s.configStore != nil {
		if err := s.saveUser(&newUser); err != nil {
			slog.Error("Failed to save new user", "error", err)
			return "Failed to save user"
		}
	} else {
		usersConfig.Users = append(usersConfig.Users, newUser)
		if err := s.saveUsers(usersConfig); err != nil {
			slog.Error("Failed to save new user", "error", err)
			return "Failed to save user"
		}
	}

	slog.Info("User added via admin UI", "username", username, "added_by", s.getSessionUsername(r))

	// Audit log: user created
	addedBy := s.getSessionUsername(r)
	details := fmt.Sprintf("User '%s' created by '%s'", username, addedBy)
	if databasesStr != "" {
		details += fmt.Sprintf(" with databases: %s", databasesStr)
	}
	s.auditLogger.Log(addedBy, AuditActionUserCreated, details, getClientIP(r))

	return ""
}

// handleUserDelete removes a user
func (s *AdminServer) handleUserDelete(r *http.Request) string {
	username := r.FormValue("username")

	if username == "" {
		return "Username is required"
	}

	// Use deleteUserByUsername which handles both DB and file backends
	if err := s.deleteUserByUsername(username); err != nil {
		slog.Error("Failed to delete user", "error", err)
		if err.Error() == "user not found: "+username {
			return "User not found"
		}
		return "Failed to delete user"
	}

	slog.Info("User deleted via admin UI", "username", username, "deleted_by", s.getSessionUsername(r))

	// Audit log: user deleted
	deletedBy := s.getSessionUsername(r)
	details := fmt.Sprintf("User '%s' deleted by '%s'", username, deletedBy)
	s.auditLogger.Log(deletedBy, AuditActionUserDeleted, details, getClientIP(r))

	return ""
}

// parseDatabaseList parses a comma-separated list of database names
func parseDatabaseList(s string) []string {
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

// getSessionUsername retrieves the username from the current session
func (s *AdminServer) getSessionUsername(r *http.Request) string {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return ""
	}
	session := s.sessions.Get(cookie.Value)
	if session == nil {
		return ""
	}
	return session.Username
}

// securityHandler manages 2FA/WebAuthn settings for the current user
func (s *AdminServer) securityHandler(w http.ResponseWriter, r *http.Request) {
	username := s.getSessionUsername(r)
	if username == "" {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}

	var successMsg, errorMsg string

	// Handle POST requests for credential management
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			errorMsg = "Invalid form data"
		} else {
			action := r.FormValue("action")
			switch action {
			case "remove_key":
				credID := r.FormValue("credential_id")
				if err := s.removeWebAuthnCredential(username, credID); err != nil {
					errorMsg = "Failed to remove security key: " + err.Error()
				} else {
					successMsg = "Security key removed successfully"
				}
			}
		}
	}

	// Load user to get current 2FA status
	user, err := s.loadUserByUsername(username)
	if err != nil {
		slog.Error("Failed to load user for security page", "error", err)
		http.Error(w, "Failed to load user", http.StatusInternalServerError)
		return
	}

	// Prepare credentials for display
	type credentialView struct {
		ID        string
		Name      string
		CreatedAt string
	}
	credentials := make([]credentialView, 0, len(user.WebAuthnCreds))
	for _, c := range user.WebAuthnCreds {
		credentials = append(credentials, credentialView{
			ID:        c.ID,
			Name:      c.Name,
			CreatedAt: c.CreatedAt,
		})
	}

	data := map[string]interface{}{
		"ActivePage":       "security",
		"PageTitle":        "Security",
		"PageSubtitle":     "Manage two-factor authentication",
		"Username":         username,
		"TwoFactorEnabled": user.WebAuthnEnabled,
		"Credentials":      credentials,
		"Success":          successMsg,
		"Error":            errorMsg,
	}

	err = s.templates["security.html"].ExecuteTemplate(w, "security.html", data)
	if err != nil {
		slog.Error("Failed to render security page", "error", err)
		http.Error(w, "Failed to render security page", http.StatusInternalServerError)
	}
}

// twoFactorChallengeHandler shows the 2FA challenge page after password login
func (s *AdminServer) twoFactorChallengeHandler(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	if username == "" {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}

	// Verify user exists and has 2FA enabled
	user, err := s.loadUserByUsername(username)
	if err != nil || !user.WebAuthnEnabled {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}

	data := map[string]interface{}{
		"PageTitle": "Two-Factor Authentication",
		"Username":  username,
	}

	err = s.templates["2fa-challenge.html"].ExecuteTemplate(w, "2fa-challenge.html", data)
	if err != nil {
		slog.Error("Failed to render 2FA challenge page", "error", err)
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
	}
}

// =============================================================================
// Query History Handlers
// =============================================================================

// queryHistoryHandler returns JSON with recent query history for AJAX refresh
func (s *AdminServer) queryHistoryHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get recent history
	historyEntries := s.queryHistory.GetRecent(20) // Last 20 queries
	historyViews := s.formatQueryHistory(historyEntries)

	// Return as JSON
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(historyViews); err != nil {
		slog.Error("Failed to encode query history", "error", err)
		http.Error(w, "Failed to encode history", http.StatusInternalServerError)
	}
}

// queryHistoryFragment returns just the query history HTML for HTMX updates
func (s *AdminServer) queryHistoryFragment(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get recent history
	historyEntries := s.queryHistory.GetRecent(20) // Last 20 queries
	historyViews := s.formatQueryHistory(historyEntries)

	// Prepare data for fragment
	data := map[string]interface{}{
		"History": historyViews,
	}

	// Render just the fragment template
	err := s.templates["fragments/query-history.html"].Execute(w, data)
	if err != nil {
		slog.Error("Failed to render query history fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// formatQueryHistory converts QueryHistoryEntry slice to QueryHistoryView slice for templates
func (s *AdminServer) formatQueryHistory(entries []QueryHistoryEntry) []QueryHistoryView {
	views := make([]QueryHistoryView, len(entries))

	for i, entry := range entries {
		// Format timestamp
		timestamp := entry.Timestamp.Format("3:04 PM")
		timestampFull := entry.Timestamp.Format("2006-01-02 3:04:05 PM")

		// Format execution time
		execTime := formatExecutionTime(entry.ExecutionTime)

		// Truncate SQL for display (first 100 chars)
		truncatedSQL := entry.SQL
		isTruncated := false
		if len(entry.SQL) > 100 {
			truncatedSQL = entry.SQL[:100] + "..."
			isTruncated = true
		}

		// Determine status class
		statusClass := "success"
		if !entry.Success {
			statusClass = "error"
		}

		views[i] = QueryHistoryView{
			SQL:           entry.SQL,
			Username:      entry.Username,
			Timestamp:     timestamp,
			TimestampFull: timestampFull,
			ExecutionTime: execTime,
			RowCount:      entry.RowCount,
			Success:       entry.Success,
			ErrorMessage:  entry.ErrorMessage,
			StatusClass:   statusClass,
			TruncatedSQL:  truncatedSQL,
			IsTruncated:   isTruncated,
		}
	}

	return views
}

// formatExecutionTime formats a duration for display (e.g., "123ms", "1.5s")
func formatExecutionTime(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

// =============================================================================
// Audit Log Handlers
// =============================================================================

// auditHandler displays the audit log page
func (s *AdminServer) auditHandler(w http.ResponseWriter, r *http.Request) {
	// Get username from session
	username := s.getSessionUsername(r)

	// Parse filter parameters from query string
	filter := AuditFilter{
		Action:   r.URL.Query().Get("action"),
		Username: r.URL.Query().Get("username"),
		Limit:    100, // Default limit
	}

	// Parse date filters
	if startDate := r.URL.Query().Get("start_date"); startDate != "" {
		if t, err := time.Parse("2006-01-02", startDate); err == nil {
			filter.StartDate = t
		}
	}
	if endDate := r.URL.Query().Get("end_date"); endDate != "" {
		if t, err := time.Parse("2006-01-02", endDate); err == nil {
			// Set to end of day
			filter.EndDate = t.Add(24*time.Hour - time.Second)
		}
	}

	// Parse custom limit
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 1000 {
			filter.Limit = limit
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Fetch audit entries
	entries, err := s.auditLogger.GetEntries(ctx, filter)
	if err != nil {
		slog.Error("Failed to fetch audit log entries", "error", err)
		http.Error(w, "Failed to fetch audit log", http.StatusInternalServerError)
		return
	}

	// Convert to view models
	entryViews := make([]AuditEntryView, 0, len(entries))
	for _, entry := range entries {
		entryViews = append(entryViews, entry.ToView())
	}

	// Get stats
	stats, _ := s.auditLogger.GetStats(ctx)
	totalEntries := 0
	if count, ok := stats["total_entries"].(int64); ok {
		totalEntries = int(count)
	} else if count, ok := stats["total_entries"].(int); ok {
		totalEntries = count
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":     "audit",
		"PageTitle":      "Audit Log",
		"PageSubtitle":   "Security and activity audit trail",
		"Username":       username,
		"Entries":        entryViews,
		"Filter":         filter,
		"TotalEntries":   totalEntries,
		"UsingDatabase":  s.configStore != nil,
		"ActionTypes":    GetAllActionTypes(),
		"FilterAction":   filter.Action,
		"FilterUsername": filter.Username,
		"FilterStartDate": func() string {
			if !filter.StartDate.IsZero() {
				return filter.StartDate.Format("2006-01-02")
			}
			return ""
		}(),
		"FilterEndDate": func() string {
			if !filter.EndDate.IsZero() {
				return filter.EndDate.Format("2006-01-02")
			}
			return ""
		}(),
	}

	// Render template
	err = s.templates["audit.html"].ExecuteTemplate(w, "audit.html", data)
	if err != nil {
		slog.Error("Failed to render audit page", "error", err)
		http.Error(w, "Failed to render audit page", http.StatusInternalServerError)
	}
}

// auditEntriesFragment returns just the audit log entries HTML for HTMX updates
func (s *AdminServer) auditEntriesFragment(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse filter parameters from query string (same as auditHandler)
	filter := AuditFilter{
		Action:   r.URL.Query().Get("action"),
		Username: r.URL.Query().Get("username"),
		Limit:    100, // Default limit
	}

	// Parse date filters
	if startDate := r.URL.Query().Get("start_date"); startDate != "" {
		if t, err := time.Parse("2006-01-02", startDate); err == nil {
			filter.StartDate = t
		}
	}
	if endDate := r.URL.Query().Get("end_date"); endDate != "" {
		if t, err := time.Parse("2006-01-02", endDate); err == nil {
			// Set to end of day
			filter.EndDate = t.Add(24*time.Hour - time.Second)
		}
	}

	// Parse custom limit
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 1000 {
			filter.Limit = limit
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Fetch audit entries
	entries, err := s.auditLogger.GetEntries(ctx, filter)
	if err != nil {
		slog.Error("Failed to fetch audit log entries", "error", err)
		http.Error(w, "Failed to fetch audit log", http.StatusInternalServerError)
		return
	}

	// Convert to view models
	entryViews := make([]AuditEntryView, 0, len(entries))
	for _, entry := range entries {
		entryViews = append(entryViews, entry.ToView())
	}

	// Prepare data for fragment
	data := map[string]interface{}{
		"Entries":        entryViews,
		"FilterAction":   filter.Action,
		"FilterUsername": filter.Username,
		"FilterStartDate": func() string {
			if !filter.StartDate.IsZero() {
				return filter.StartDate.Format("2006-01-02")
			}
			return ""
		}(),
		"FilterEndDate": func() string {
			if !filter.EndDate.IsZero() {
				return filter.EndDate.Format("2006-01-02")
			}
			return ""
		}(),
	}

	// Render just the fragment template
	err = s.templates["fragments/audit-log.html"].Execute(w, data)
	if err != nil {
		slog.Error("Failed to render audit log fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// =============================================================================
// Saved Queries Handlers
// =============================================================================

// savedQueriesHandler handles all saved queries operations
// GET - list saved queries
// POST - save a new query
// DELETE - delete a saved query
func (s *AdminServer) savedQueriesHandler(w http.ResponseWriter, r *http.Request) {
	username := s.getSessionUsername(r)

	switch r.Method {
	case http.MethodGet:
		s.listSavedQueries(w, r, username)
	case http.MethodPost:
		s.saveQuery(w, r, username)
	case http.MethodDelete:
		s.deleteQuery(w, r, username)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// listSavedQueries returns all saved queries visible to the user
func (s *AdminServer) listSavedQueries(w http.ResponseWriter, r *http.Request, username string) {
	var queries []SavedQuery

	if s.configStore != nil {
		// Load from database
		dbQueries, err := s.configStore.GetSavedQueries(username)
		if err != nil {
			slog.Error("Failed to load saved queries from database", "error", err)
			http.Error(w, "Failed to load saved queries", http.StatusInternalServerError)
			return
		}
		// Convert config.SavedQuery to admin.SavedQuery
		queries = make([]SavedQuery, len(dbQueries))
		for i, q := range dbQueries {
			queries[i] = SavedQuery{
				ID:          q.ID,
				Name:        q.Name,
				SQL:         q.SQL,
				Description: q.Description,
				CreatedBy:   q.CreatedBy,
				CreatedAt:   q.CreatedAt,
				IsPublic:    q.IsPublic,
			}
		}
	} else {
		// Load from memory
		s.savedQueriesMu.RLock()
		// Filter to public queries and user's own queries
		for _, q := range s.savedQueries {
			if q.IsPublic || q.CreatedBy == username {
				queries = append(queries, q)
			}
		}
		s.savedQueriesMu.RUnlock()
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(queries); err != nil {
		slog.Error("Failed to encode saved queries", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// saveQuery creates a new saved query
func (s *AdminServer) saveQuery(w http.ResponseWriter, r *http.Request, username string) {
	var req struct {
		Name        string `json:"name"`
		SQL         string `json:"sql"`
		Description string `json:"description"`
		IsPublic    bool   `json:"isPublic"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate request
	if req.Name == "" {
		http.Error(w, "Query name is required", http.StatusBadRequest)
		return
	}
	if req.SQL == "" {
		http.Error(w, "SQL query is required", http.StatusBadRequest)
		return
	}

	// Generate UUID for the query
	id := generateUUID()

	query := SavedQuery{
		ID:          id,
		Name:        req.Name,
		SQL:         req.SQL,
		Description: req.Description,
		CreatedBy:   username,
		CreatedAt:   time.Now(),
		IsPublic:    req.IsPublic,
	}

	if s.configStore != nil {
		// Save to database
		dbQuery := config.SavedQuery{
			ID:          query.ID,
			Name:        query.Name,
			SQL:         query.SQL,
			Description: query.Description,
			CreatedBy:   query.CreatedBy,
			CreatedAt:   query.CreatedAt,
			IsPublic:    query.IsPublic,
		}
		if err := s.configStore.SaveQuery(&dbQuery); err != nil {
			slog.Error("Failed to save query to database", "error", err)
			http.Error(w, "Failed to save query", http.StatusInternalServerError)
			return
		}
	} else {
		// Save to memory
		s.savedQueriesMu.Lock()
		s.savedQueries = append(s.savedQueries, query)
		s.savedQueriesMu.Unlock()
	}

	slog.Info("Saved query created", "name", req.Name, "created_by", username, "public", req.IsPublic)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(query)
}

// deleteQuery deletes a saved query (only if user owns it)
func (s *AdminServer) deleteQuery(w http.ResponseWriter, r *http.Request, username string) {
	queryID := r.URL.Query().Get("id")
	if queryID == "" {
		http.Error(w, "Query ID is required", http.StatusBadRequest)
		return
	}

	if s.configStore != nil {
		// Delete from database
		if err := s.configStore.DeleteSavedQuery(queryID, username); err != nil {
			slog.Error("Failed to delete saved query", "error", err, "id", queryID)
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
	} else {
		// Delete from memory
		s.savedQueriesMu.Lock()
		found := false
		newQueries := make([]SavedQuery, 0, len(s.savedQueries))
		for _, q := range s.savedQueries {
			if q.ID == queryID {
				if q.CreatedBy != username {
					s.savedQueriesMu.Unlock()
					http.Error(w, "Permission denied", http.StatusForbidden)
					return
				}
				found = true
				continue // Skip this query (delete it)
			}
			newQueries = append(newQueries, q)
		}
		s.savedQueries = newQueries
		s.savedQueriesMu.Unlock()

		if !found {
			http.Error(w, "Query not found", http.StatusNotFound)
			return
		}
	}

	slog.Info("Saved query deleted", "id", queryID, "deleted_by", username)

	w.WriteHeader(http.StatusNoContent)
}

// generateUUID generates a simple UUID-like string
func generateUUID() string {
	// Simple UUID generation using timestamp and random number
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), time.Now().Unix())
}

// =============================================================================
// Alert Handlers
// =============================================================================

// alertsHandler displays the alerts management page
func (s *AdminServer) alertsHandler(w http.ResponseWriter, r *http.Request) {
	username := s.getSessionUsername(r)
	var successMsg, errorMsg string

	// Handle POST requests for alert management
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			errorMsg = "Invalid form data"
		} else {
			name := r.FormValue("name")
			condition := r.FormValue("condition")
			action := r.FormValue("action")

			if name == "" || condition == "" {
				errorMsg = "Name and condition are required"
			} else {
				rule := &AlertRule{
					Name:      name,
					Condition: condition,
					Action:    action,
					Enabled:   true,
					CreatedBy: username,
				}

				if err := s.alertManager.AddRule(rule); err != nil {
					errorMsg = "Failed to create alert: " + err.Error()
				} else {
					successMsg = "Alert rule created successfully"
				}
			}
		}
	}

	// Get all rules and recent firings
	rules := s.alertManager.ListRules()
	firings := s.alertManager.GetRecentFirings(20)

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "alerts",
		"PageTitle":    "Alerts",
		"PageSubtitle": "Monitor and alert on system metrics",
		"Username":     username,
		"Rules":        rules,
		"Firings":      firings,
		"Success":      successMsg,
		"Error":        errorMsg,
	}

	// Render template
	err := s.templates["alerts.html"].ExecuteTemplate(w, "alerts.html", data)
	if err != nil {
		slog.Error("Failed to render alerts page", "error", err)
		http.Error(w, "Failed to render alerts page", http.StatusInternalServerError)
	}
}

// alertToggleHandler enables or disables an alert rule
func (s *AdminServer) alertToggleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract alert ID from URL path
	// URL format: /admin/alerts/{id}/toggle
	path := strings.TrimPrefix(r.URL.Path, "/admin/alerts/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "toggle" {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	alertID := parts[0]

	// Get current rule
	rule, err := s.alertManager.GetRule(alertID)
	if err != nil {
		slog.Error("Failed to get alert rule", "error", err, "alert_id", alertID)
		http.Redirect(w, r, "/admin/alerts?error=Alert+not+found", http.StatusSeeOther)
		return
	}

	// Toggle enabled state
	if err := s.alertManager.ToggleRule(alertID, !rule.Enabled); err != nil {
		slog.Error("Failed to toggle alert rule", "error", err, "alert_id", alertID)
		http.Redirect(w, r, "/admin/alerts?error=Failed+to+toggle+alert", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/admin/alerts?success=Alert+rule+updated", http.StatusSeeOther)
}

// alertDeleteHandler deletes an alert rule
func (s *AdminServer) alertDeleteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract alert ID from URL path
	// URL format: /admin/alerts/{id}/delete
	path := strings.TrimPrefix(r.URL.Path, "/admin/alerts/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "delete" {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	alertID := parts[0]

	// Delete the rule
	if err := s.alertManager.DeleteRule(alertID); err != nil {
		slog.Error("Failed to delete alert rule", "error", err, "alert_id", alertID)
		http.Redirect(w, r, "/admin/alerts?error=Failed+to+delete+alert", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/admin/alerts?success=Alert+rule+deleted", http.StatusSeeOther)
}

// alertActionsHandler routes to toggle or delete handlers based on URL
func (s *AdminServer) alertActionsHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/admin/alerts/")
	if strings.HasSuffix(path, "/toggle") {
		s.alertToggleHandler(w, r)
	} else if strings.HasSuffix(path, "/delete") {
		s.alertDeleteHandler(w, r)
	} else {
		http.Error(w, "Not found", http.StatusNotFound)
	}
}
