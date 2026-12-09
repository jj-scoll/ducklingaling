package admin

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/pgwire"
)

//go:embed templates/*.html templates/fragments/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

// AdminServer manages the admin web UI HTTP server
// Task T008: Create AdminServer struct
type AdminServer struct {
	config      *config.Config
	configPath  string              // Path to config file for saving changes
	configStore *config.ConfigStore // Database-backed config store (optional)
	engine      *engine.Engine
	pgwire      *pgwire.Server // Reference to pgwire server for 2FA connection approval
	sessions    *SessionStore
	templates   map[string]*template.Template // One template per page
	httpServer  *http.Server
	mux         *http.ServeMux
	startTime   time.Time

	// Table cache for faster page loads
	tableCache     []TableInfo
	tableCacheMu   sync.RWMutex
	tableCacheTime time.Time
	tableCacheStop chan struct{}

	// WebAuthn/FIDO2 for 2FA
	webAuthn         *webauthn.WebAuthn
	webAuthnSessions *webAuthnSessions

	// Query history tracking
	queryHistory *QueryHistory

	// Audit logging
	auditLogger *AuditLogger

	// In-memory saved queries (fallback when configStore is nil)
	savedQueries   []SavedQuery
	savedQueriesMu sync.RWMutex

	// Alert manager
	alertManager *AlertManager
}

// NewAdminServer creates and initializes a new admin web server
// Task T008: Create AdminServer constructor
// configPath is optional - if provided, enables saving config changes via the UI
func NewAdminServer(cfg *config.Config, eng *engine.Engine, configPath string) (*AdminServer, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}
	if eng == nil {
		return nil, fmt.Errorf("engine cannot be nil")
	}

	// Task T015: Parse HTML templates from embedded filesystem
	// Parse each page template separately with layout to avoid "content" block conflicts
	templates := make(map[string]*template.Template)
	pageTemplates := []string{
		"dashboard.html",
		"tables.html",
		"table.html",
		"query.html",
		"users.html",
		"config.html",
		"login.html",
		"security.html",
		"2fa-challenge.html",
		"approve-connection.html",
		"audit.html",
		"stats.html",
		"connections.html",
		"sessions.html",
		"schema.html",
		"alerts.html",
	}

	for _, page := range pageTemplates {
		tmpl, err := template.ParseFS(templateFS, "templates/layout.html", "templates/"+page)
		if err != nil {
			return nil, fmt.Errorf("failed to parse template %s: %w", page, err)
		}
		templates[page] = tmpl
	}

	// Parse fragment templates (for HTMX partial updates)
	fragmentTemplates := []string{
		"fragments/connections-table.html",
		"fragments/dashboard-stats.html",
		"fragments/stats-cards.html",
		"fragments/sessions-list.html",
		"fragments/query-history.html",
		"fragments/audit-log.html",
	}

	for _, fragment := range fragmentTemplates {
		tmpl, err := template.ParseFS(templateFS, "templates/"+fragment)
		if err != nil {
			return nil, fmt.Errorf("failed to parse fragment template %s: %w", fragment, err)
		}
		templates[fragment] = tmpl
	}

	// Create session store with configured timeout
	sessionTimeout := cfg.Admin.SessionTimeout
	if sessionTimeout == 0 {
		sessionTimeout = 30 * time.Minute
	}
	sessions := NewSessionStore(sessionTimeout)

	// Create server instance
	server := &AdminServer{
		config:         cfg,
		configPath:     configPath,
		engine:         eng,
		sessions:       sessions,
		templates:      templates,
		mux:            http.NewServeMux(),
		startTime:      time.Now(),
		tableCacheStop: make(chan struct{}),
		queryHistory:   NewQueryHistory(100), // Keep last 100 queries
		auditLogger:    NewAuditLogger(nil),  // Initialize with in-memory storage, will be updated if configStore is set
		alertManager:   NewAlertManager(nil), // Initialize with no config store, will be updated if configStore is set
	}

	// Initialize WebAuthn for 2FA
	if err := server.initWebAuthn(); err != nil {
		return nil, fmt.Errorf("failed to initialize WebAuthn: %w", err)
	}

	// Root path redirects to admin dashboard
	server.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/admin/", http.StatusSeeOther)
			return
		}
		// Let other handlers deal with non-root paths
		http.NotFound(w, r)
	})

	// Health check endpoints (no auth required, for Docker/K8s)
	server.mux.HandleFunc("/health", server.healthHandler)
	server.mux.HandleFunc("/ready", server.readyHandler)

	// Task T016: Setup static file serving
	// Serve static files (CSS, JS, images) from embedded filesystem
	staticHandler := http.FileServer(http.FS(staticFS))
	server.mux.Handle("/admin/static/", http.StripPrefix("/admin/", staticHandler))

	// Task T024: Register authentication routes (no auth required)
	server.mux.HandleFunc("/admin/login", server.loginPageHandler)
	server.mux.HandleFunc("/admin/logout", server.logoutHandler)
	server.mux.HandleFunc("/admin/2fa-challenge", server.twoFactorChallengeHandler)

	// WebAuthn API routes (some need auth, some don't)
	server.mux.HandleFunc("/admin/api/webauthn/login/begin", server.webAuthnLoginBeginHandler)
	server.mux.HandleFunc("/admin/api/webauthn/login/finish", server.webAuthnLoginFinishHandler)
	server.mux.HandleFunc("/admin/api/webauthn/register/begin", server.requireAuth(server.webAuthnRegisterBeginHandler))
	server.mux.HandleFunc("/admin/api/webauthn/register/finish", server.requireAuth(server.webAuthnRegisterFinishHandler))

	// Passwordless passkey routes (no auth required - this IS the auth)
	server.mux.HandleFunc("/admin/api/webauthn/passkey/begin", server.webAuthnPasskeyBeginHandler)
	server.mux.HandleFunc("/admin/api/webauthn/passkey/finish", server.webAuthnPasskeyFinishHandler)

	// Connection approval routes (require auth - user must be logged in to approve)
	server.mux.HandleFunc("/admin/approve-connection", server.requireAuth(server.approveConnectionHandler))
	server.mux.HandleFunc("/admin/api/webauthn/approve/begin", server.requireAuth(server.webAuthnApproveBeginHandler))
	server.mux.HandleFunc("/admin/api/webauthn/approve/finish", server.requireAuth(server.webAuthnApproveFinishHandler))

	// Task T034, T042, T048: Register authenticated routes
	server.mux.HandleFunc("/admin/", server.requireAuth(server.dashboardHandler))
	server.mux.HandleFunc("/admin/tables", server.requireAuth(server.tablesHandler))
	server.mux.HandleFunc("/admin/tables/", server.requireAuth(server.tableDetailHandler))
	server.mux.HandleFunc("/admin/schema", server.requireAuth(server.schemaHandler))
	server.mux.HandleFunc("/admin/query", server.requireAuth(server.queryPageHandler))
	server.mux.HandleFunc("/admin/query/export/csv", server.requireAuth(server.exportCSVHandler))
	server.mux.HandleFunc("/admin/query/export/json", server.requireAuth(server.exportJSONHandler))
	server.mux.HandleFunc("/admin/users", server.requireAuth(server.usersHandler))
	server.mux.HandleFunc("/admin/config", server.requireAuth(server.configHandler))
	server.mux.HandleFunc("/admin/security", server.requireAuth(server.securityHandler))
	server.mux.HandleFunc("/admin/sessions", server.requireAuth(server.sessionsHandler))
	server.mux.HandleFunc("/admin/connections", server.requireAuth(server.connectionsHandler))
	server.mux.HandleFunc("/admin/audit", server.requireAuth(server.auditHandler))
	server.mux.HandleFunc("/admin/stats", server.requireAuth(server.statsHandler))
	server.mux.HandleFunc("/admin/alerts", server.requireAuth(server.alertsHandler))
	server.mux.HandleFunc("/admin/alerts/", server.requireAuth(server.alertActionsHandler))

	// API endpoint for table cache status (for auto-refresh)
	server.mux.HandleFunc("/admin/api/tables/status", server.requireAuth(server.tableCacheStatusHandler))

	// API endpoint for schema information (JSON)
	server.mux.HandleFunc("/admin/api/schema", server.requireAuth(server.schemaAPIHandler))

	// API endpoint for query history (JSON - for AJAX refresh)
	server.mux.HandleFunc("/admin/api/query/history/json", server.requireAuth(server.queryHistoryHandler))
	// API endpoint for query history fragment (HTML - for HTMX)
	server.mux.HandleFunc("/admin/api/query/history", server.requireAuth(server.queryHistoryFragment))

	// API endpoints for saved queries
	server.mux.HandleFunc("/admin/api/queries/saved", server.requireAuth(server.savedQueriesHandler))

	// API endpoints for connections monitoring
	server.mux.HandleFunc("/admin/api/connections", server.requireAuth(server.connectionsAPIHandler))
	server.mux.HandleFunc("/admin/api/connections/table", server.requireAuth(server.connectionsTableFragment))
	server.mux.HandleFunc("/admin/api/connections/", server.requireAuth(server.killConnectionHandler))

	// API endpoints for HTMX fragments (auto-refresh)
	server.mux.HandleFunc("/admin/api/dashboard/stats", server.requireAuth(server.dashboardStatsFragment))
	server.mux.HandleFunc("/admin/api/stats", server.requireAuth(server.statsAPIHandler))
	server.mux.HandleFunc("/admin/api/stats/cards", server.requireAuth(server.statsCardsFragment))
	server.mux.HandleFunc("/admin/api/sessions/list", server.requireAuth(server.sessionsListAPIHandler))
	server.mux.HandleFunc("/admin/api/audit/entries", server.requireAuth(server.auditEntriesFragment))

	// Wrap all routes with error handler for 404/500
	// Task T050: Error handler middleware
	wrappedMux := server.errorHandler(server.mux)
	server.httpServer = &http.Server{
		Handler:      wrappedMux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return server, nil
}

// Task T009: Authentication middleware
// requireAuth wraps HTTP handlers to require a valid session
// Redirects to /admin/login if session is invalid or missing
func (s *AdminServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get session cookie
		cookie, err := r.Cookie("session_id")
		if err != nil {
			// No session cookie, redirect to login
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}

		// Validate session
		session := s.sessions.Get(cookie.Value)
		if session == nil {
			// Invalid or expired session, redirect to login
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}

		// Update session LastSeen timestamp
		s.sessions.Touch(cookie.Value)

		// Session valid, proceed to handler
		next(w, r)
	}
}

// requireRole wraps HTTP handlers to require a specific role
// Returns 403 Forbidden if user doesn't have the required role
func (s *AdminServer) requireRole(role string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
			// Get session (we know it exists from requireAuth)
			cookie, _ := r.Cookie("session_id")
			session := s.sessions.Get(cookie.Value)

			// Check if user has required role
			if session.Role != role {
				// User doesn't have required role, show 403 error
				http.Error(w, "Forbidden: You do not have permission to access this page", http.StatusForbidden)
				return
			}

			// User has required role, proceed to handler
			next(w, r)
		})
	}
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxied requests)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP in the list
		ips := strings.Split(xff, ",")
		if len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Fall back to RemoteAddr
	// RemoteAddr is typically "IP:port", so we need to strip the port
	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	return ip
}

// SetPgwireServer sets the pgwire server reference for 2FA connection approval
func (s *AdminServer) SetPgwireServer(pgwireServer *pgwire.Server) {
	s.pgwire = pgwireServer
}

// SetConfigStore sets the database-backed config store for persisting changes
func (s *AdminServer) SetConfigStore(store *config.ConfigStore) {
	s.configStore = store
	// Initialize or update audit logger with the config store
	s.auditLogger = NewAuditLogger(store)
	// Update alert manager with the config store
	s.alertManager = NewAlertManager(store)
}

// HasConfigStore returns true if a database-backed config store is available
func (s *AdminServer) HasConfigStore() bool {
	return s.configStore != nil
}

// Task T017: Server lifecycle - ListenAndServe
// ListenAndServe starts the admin HTTP server on the specified address
func (s *AdminServer) ListenAndServe(addr string) error {
	if addr == "" {
		return fmt.Errorf("address cannot be empty")
	}

	s.httpServer.Addr = addr

	// Start background session cleanup
	s.sessions.StartCleanup(5 * time.Minute)

	// Pre-load table cache and start background refresh
	s.refreshTableCache()
	go s.startTableCacheRefresh(30 * time.Second)

	// Start alert manager checking every 30 seconds
	s.alertManager.Start(30 * time.Second)

	fmt.Printf("[ADMIN] Starting admin web UI on http://%s/admin/\n", addr)
	return s.httpServer.ListenAndServe()
}

// Task T017: Server lifecycle - Shutdown
// Shutdown gracefully shuts down the admin HTTP server
func (s *AdminServer) Shutdown(ctx context.Context) error {
	// Stop session cleanup
	s.sessions.StopCleanup()

	// Stop table cache refresh
	close(s.tableCacheStop)

	// Stop alert manager
	s.alertManager.Stop()

	// Shutdown HTTP server
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}

	return nil
}

// Task T050: Error handler middleware for 404/500
// errorHandler wraps the main handler to catch panics and handle 404s
func (s *AdminServer) errorHandler(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Catch panics and return 500
		defer func() {
			if err := recover(); err != nil {
				fmt.Printf("[ADMIN] Panic recovered: %v\n", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()

		// Create a custom ResponseWriter to capture the status code
		crw := &captureResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Call the actual handler
		handler.ServeHTTP(crw, r)

		// If status is 404 and path starts with /admin/, show custom 404
		if crw.statusCode == http.StatusNotFound && strings.HasPrefix(r.URL.Path, "/admin/") {
			s.render404(w, r)
		}
	})
}

// captureResponseWriter wraps http.ResponseWriter to capture status codes
type captureResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (crw *captureResponseWriter) WriteHeader(code int) {
	crw.statusCode = code
	crw.ResponseWriter.WriteHeader(code)
}

// render404 renders a custom 404 page
func (s *AdminServer) render404(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head>
    <title>404 - Not Found</title>
    <link rel="stylesheet" href="/admin/static/css/style.css">
</head>
<body>
    <div class="container">
        <h1>404 - Page Not Found</h1>
        <p>The page you're looking for doesn't exist.</p>
        <p><a href="/admin/">Return to Dashboard</a></p>
    </div>
</body>
</html>`)
}

// Handler method declarations (implementations in handlers.go)
// These methods handle the actual HTTP requests after authentication

// Task T024: Login handlers
func (s *AdminServer) loginPageHandler(w http.ResponseWriter, r *http.Request) {
	// GET /admin/login - Show login form
	// POST /admin/login - Process login credentials
	if r.Method == http.MethodPost {
		s.loginHandler(w, r)
		return
	}

	// Check if already logged in
	if cookie, err := r.Cookie("session_id"); err == nil {
		if session := s.sessions.Get(cookie.Value); session != nil {
			// Already logged in, redirect to dashboard
			http.Redirect(w, r, "/admin/", http.StatusSeeOther)
			return
		}
	}

	// Render login page
	err := s.templates["login.html"].ExecuteTemplate(w, "login.html", nil)
	if err != nil {
		http.Error(w, "Failed to render login page", http.StatusInternalServerError)
	}
}

// loginHandler processes login form submission
// Implementation in handlers.go

// Task T024: Logout handler
func (s *AdminServer) logoutHandler(w http.ResponseWriter, r *http.Request) {
	// POST /admin/logout - Destroy session and redirect to login
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username before destroying session
	username := ""
	if cookie, err := r.Cookie("session_id"); err == nil {
		if session := s.sessions.Get(cookie.Value); session != nil {
			username = session.Username
		}
		s.sessions.Delete(cookie.Value)
	}

	// Audit log: logout
	if username != "" {
		s.auditLogger.Log(username, AuditActionLogout, "User logged out", getClientIP(r))
	}

	// Clear session cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/admin/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.config.Admin.SecureCookies,
	})

	// Redirect to login
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// Task T034: Dashboard handler
// Implementation in handlers.go

// Task T042: Tables handlers
// Implementations in handlers.go

// Task T048: Query handlers
func (s *AdminServer) queryPageHandler(w http.ResponseWriter, r *http.Request) {
	// GET /admin/query - Show query interface
	// POST /admin/query - Execute SQL query
	if r.Method == http.MethodPost {
		s.queryHandler(w, r)
		return
	}

	// Get username from session
	username := ""
	if cookie, err := r.Cookie("session_id"); err == nil {
		if session := s.sessions.Get(cookie.Value); session != nil {
			username = session.Username
		}
	}

	// Get recent history for display
	historyEntries := s.queryHistory.GetRecent(20) // Show last 20 queries
	historyViews := s.formatQueryHistory(historyEntries)

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "query",
		"PageTitle":    "Query",
		"PageSubtitle": "Execute SQL queries against your database",
		"Username":     username,
		"History":      historyViews,
	}

	// Render query page
	err := s.templates["query.html"].ExecuteTemplate(w, "query.html", data)
	if err != nil {
		http.Error(w, "Failed to render query page", http.StatusInternalServerError)
	}
}

// queryHandler and configHandler implementations in handlers.go

// Table cache methods

// refreshTableCache fetches fresh table data and updates the cache
func (s *AdminServer) refreshTableCache() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tables, err := s.fetchTableList(ctx)
	if err != nil {
		slog.Error("Failed to refresh table cache", "error", err)
		return
	}

	s.tableCacheMu.Lock()
	s.tableCache = tables
	s.tableCacheTime = time.Now()
	s.tableCacheMu.Unlock()

	slog.Info("Table cache refreshed", "count", len(tables))
}

// startTableCacheRefresh runs a background goroutine that refreshes the cache periodically
func (s *AdminServer) startTableCacheRefresh(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.refreshTableCache()
		case <-s.tableCacheStop:
			return
		}
	}
}

// getTableCache returns the cached table list
func (s *AdminServer) getTableCache() ([]TableInfo, time.Time) {
	s.tableCacheMu.RLock()
	defer s.tableCacheMu.RUnlock()
	return s.tableCache, s.tableCacheTime
}

// tableCacheStatusHandler returns JSON with cache status for auto-refresh
func (s *AdminServer) tableCacheStatusHandler(w http.ResponseWriter, r *http.Request) {
	s.tableCacheMu.RLock()
	cacheTime := s.tableCacheTime
	tableCount := len(s.tableCache)
	s.tableCacheMu.RUnlock()

	response := struct {
		LastUpdated string `json:"lastUpdated"`
		Timestamp   int64  `json:"timestamp"`
		TableCount  int    `json:"tableCount"`
	}{
		LastUpdated: cacheTime.Format(time.RFC3339),
		Timestamp:   cacheTime.UnixMilli(),
		TableCount:  tableCount,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
