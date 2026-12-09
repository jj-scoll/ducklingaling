# Research: Admin Web UI

**Feature**: 002-admin-webui
**Date**: 2025-12-16

## Research Areas

### 1. Go html/template Best Practices

**Decision**: Use Go's standard `html/template` package with template inheritance via `{{define}}` and `{{template}}` directives.

**Rationale**:
- Part of Go standard library (zero dependencies)
- Auto-escapes HTML, preventing XSS vulnerabilities
- Template inheritance via `{{define "content"}}` and `{{template "layout"}}` patterns
- Supports embedding via `embed.FS` for single-binary deployment

**Alternatives Considered**:
- **templ** (type-safe templates): Adds build complexity, unnecessary for simple admin UI
- **External template engines** (Jet, Pongo2): Violates zero-dependency constraint
- **Client-side rendering** (htmx, Alpine.js): Adds JavaScript complexity, not needed for admin use case

**Implementation Pattern**:
```go
//go:embed templates/*.html
var templateFS embed.FS

var templates = template.Must(template.ParseFS(templateFS, "templates/*.html"))

func renderTemplate(w http.ResponseWriter, name string, data interface{}) {
    templates.ExecuteTemplate(w, name, data)
}
```

---

### 2. Session Cookie Security

**Decision**: Use `crypto/rand` for session ID generation with HTTP-only, SameSite=Strict cookies. Store sessions in-memory with periodic cleanup.

**Rationale**:
- Go's `crypto/rand` provides cryptographically secure random bytes
- HTTP-only flag prevents JavaScript access (XSS mitigation)
- SameSite=Strict prevents CSRF attacks
- In-memory storage is acceptable for low-traffic admin use case
- Server restart clears sessions (acceptable - just re-login)

**Alternatives Considered**:
- **JWT tokens**: Stateless but can't be revoked; complex for simple use case
- **Database-backed sessions**: Overkill for single-admin scenario
- **Third-party session packages** (gorilla/sessions): Adds dependency, unnecessary

**Implementation Pattern**:
```go
type Session struct {
    ID        string
    Username  string
    CreatedAt time.Time
    LastSeen  time.Time
}

type SessionStore struct {
    mu       sync.RWMutex
    sessions map[string]*Session
    timeout  time.Duration
}

func (s *SessionStore) Create(username string) string {
    id := generateSecureID(32) // 32 bytes = 256 bits
    s.sessions[id] = &Session{
        ID:        id,
        Username:  username,
        CreatedAt: time.Now(),
        LastSeen:  time.Now(),
    }
    return id
}
```

**Cookie Configuration**:
```go
http.SetCookie(w, &http.Cookie{
    Name:     "admin_session",
    Value:    sessionID,
    Path:     "/admin",
    HttpOnly: true,
    Secure:   true,  // Set based on config (false for dev)
    SameSite: http.SameSiteStrictMode,
    MaxAge:   1800,  // 30 minutes
})
```

---

### 3. SQL Read-Only Validation

**Decision**: Use prefix-based validation with case-insensitive matching. Validate before execution, not after.

**Rationale**:
- Simple and fast (no SQL parsing library needed)
- Covers the required commands: SELECT, SHOW, DESCRIBE, EXPLAIN
- DuckDB supports all four command types
- False positives (blocking valid queries) are acceptable; false negatives (allowing writes) are not

**Alternatives Considered**:
- **Full SQL parser** (e.g., sqlparser): Heavy dependency, complex for simple whitelist
- **Post-execution rollback**: Dangerous - some statements can't be rolled back
- **Database role-based permissions**: DuckDB doesn't support roles like PostgreSQL

**Implementation Pattern**:
```go
var allowedPrefixes = []string{
    "select",
    "show",
    "describe",
    "explain",
    "with",  // CTEs that lead to SELECT
}

func IsReadOnlyQuery(sql string) bool {
    normalized := strings.TrimSpace(strings.ToLower(sql))

    // Handle comments at start
    for strings.HasPrefix(normalized, "--") || strings.HasPrefix(normalized, "/*") {
        if strings.HasPrefix(normalized, "--") {
            if idx := strings.Index(normalized, "\n"); idx != -1 {
                normalized = strings.TrimSpace(normalized[idx+1:])
            } else {
                return false // Just a comment
            }
        } else {
            if idx := strings.Index(normalized, "*/"); idx != -1 {
                normalized = strings.TrimSpace(normalized[idx+2:])
            } else {
                return false // Unclosed comment
            }
        }
    }

    for _, prefix := range allowedPrefixes {
        if strings.HasPrefix(normalized, prefix) {
            return true
        }
    }
    return false
}
```

**Edge Cases Handled**:
- Leading whitespace: trimmed
- Mixed case: lowercased
- SQL comments: stripped (both `--` and `/* */`)
- WITH clauses: allowed (CTEs are read-only)
- Empty queries: rejected

---

### 4. Embedding Static Assets

**Decision**: Use Go 1.16+ `embed` package to bundle templates and static files (CSS) into the binary.

**Rationale**:
- Single binary deployment (no external file dependencies)
- Part of Go standard library
- Templates and CSS changes require rebuild (acceptable for admin UI)
- Simplifies deployment and reduces operational surface area

**Implementation Pattern**:
```go
//go:embed templates/*.html static/*.css
var content embed.FS

func setupRoutes(mux *http.ServeMux) {
    // Serve static files
    mux.Handle("/admin/static/", http.StripPrefix("/admin/static/",
        http.FileServer(http.FS(content))))

    // Template handlers use same FS
}
```

---

### 5. Graceful Shutdown Integration

**Decision**: Admin HTTP server follows same shutdown pattern as pgwire server - context cancellation with timeout.

**Rationale**:
- Consistent with existing server lifecycle in `serve.go`
- Uses Go's built-in `http.Server.Shutdown()` for graceful drain
- Allows in-flight requests to complete

**Implementation Pattern**:
```go
func (s *AdminServer) ListenAndServe(addr string) error {
    s.httpServer = &http.Server{
        Addr:    addr,
        Handler: s.router,
    }
    return s.httpServer.ListenAndServe()
}

func (s *AdminServer) Shutdown(ctx context.Context) error {
    return s.httpServer.Shutdown(ctx)
}
```

---

## Summary

All research questions resolved with decisions favoring:
1. **Zero external dependencies** - Uses only Go standard library
2. **Security by default** - HTTP-only cookies, SameSite strict, read-only validation
3. **Simplicity** - In-memory sessions, prefix-based SQL validation, embedded assets
4. **Consistency** - Follows existing codebase patterns for configuration and lifecycle

No NEEDS CLARIFICATION items remain. Ready for Phase 1 design.
