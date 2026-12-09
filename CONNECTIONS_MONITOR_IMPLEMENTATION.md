# Connection Monitor Implementation

This document describes the connection monitor feature added to the DuckLingALing admin UI.

## Overview

The connection monitor allows administrators to view active database connections in real-time, see connection details, and terminate connections if needed.

## Changes Made

### 1. PGWire Server Updates (`internal/pgwire/server.go`)

Added connection tracking infrastructure:

**New Types:**
- `ConnectionInfo` struct with fields:
  - `ID`: Connection identifier
  - `Username`: Authenticated user
  - `Database`: Connected database
  - `RemoteAddr`: Client IP address
  - `ConnectedAt`: Connection start time
  - `LastActivity`: Last query/activity time
  - `CurrentQuery`: Currently executing query
  - `TxState`: Transaction state (I=Idle, T=In Transaction, E=Error)
  - `TwoFAPending`: Whether 2FA approval is pending

**New Methods:**
- `ListConnections()`: Returns slice of all active connections with their info
- `KillConnection(connID uint32)`: Terminates a specific connection by ID

### 2. Connection Updates (`internal/pgwire/conn.go`)

Enhanced `Connection` struct with tracking fields:
- `connectedAt time.Time`: When connection was established
- `lastActivity time.Time`: Last activity timestamp
- `currentQuery string`: Currently executing query (protected by mutex)
- `queryMu sync.RWMutex`: Mutex for thread-safe query tracking

**New Methods:**
- `GetCurrentQuery()`: Thread-safe getter for current query
- `GetLastActivity()`: Thread-safe getter for last activity time

**Updated Methods:**
- `NewConnection()`: Initialize tracking fields
- `handleQuery()`: Update `lastActivity` and `currentQuery` on each query

### 3. Admin UI Models (`internal/admin/models.go`)

Added `ConnectionView` struct for displaying connection information in templates:
```go
type ConnectionView struct {
    ID                    uint32
    Username              string
    Database              string
    RemoteAddr            string
    ConnectedAt           time.Time
    ConnectedAtFormatted  string  // "2m ago" format
    LastActivity          time.Time
    LastActivityFormatted string  // "5s ago" format
    CurrentQuery          string
    TxState               string
    TwoFAPending          bool
}
```

### 4. Connection Handlers (`internal/admin/connections_handlers.go`)

New file with three handlers:

**`connectionsHandler()`**:
- Renders the connections page
- Fetches active connections from pgwire server
- Formats timestamps as relative time ("2m ago")
- Passes data to `connections.html` template

**`connectionsAPIHandler()`**:
- JSON API endpoint for AJAX refresh
- Returns connection list in JSON format
- Used by auto-refresh every 3 seconds

**`killConnectionHandler()`**:
- POST endpoint to terminate a connection
- Extracts connection ID from URL path
- Calls `pgwire.KillConnection()`
- Returns success/error as JSON
- Logs who killed which connection

**`formatTimeAgo()`**:
- Helper function to format timestamps
- Returns relative time strings (e.g., "2m ago", "5h ago")
- Falls back to absolute time for old connections

### 5. Connections Template (`internal/admin/templates/connections.html`)

New HTML template with:

**Features:**
- Table displaying all active connections
- Connection details: ID, username, database, IP, timestamps, state, current query
- Color-coded state badges (Idle=green, In Transaction=blue, 2FA Pending=yellow, Error=red)
- "Kill" button for each connection
- Auto-refresh every 3 seconds using JavaScript
- Countdown timer showing seconds until next refresh
- Visual refresh indicator

**Security:**
- Uses safe DOM manipulation (no innerHTML)
- All user data escaped via `textContent`
- Confirmation dialog before killing connections

**JavaScript Features:**
- Auto-refresh with countdown timer
- AJAX calls to `/admin/api/connections` for updates
- Dynamic table updates without page reload
- Relative time formatting ("2m ago")
- Connection kill functionality with confirmation

### 6. Server Routes (`internal/admin/server.go`)

**Template Registration:**
- Added `"connections.html"` to `pageTemplates` list

**Route Registration** (needs to be applied manually):
```go
server.mux.HandleFunc("/admin/connections", server.requireAuth(server.connectionsHandler))
server.mux.HandleFunc("/admin/api/connections", server.requireAuth(server.connectionsAPIHandler))
server.mux.HandleFunc("/admin/api/connections/", server.requireAuth(server.killConnectionHandler))
```

### 7. Navigation Update (`internal/admin/templates/layout.html`)

Added "Connections" link to sidebar navigation:
```html
<li>
    <a href="/admin/connections" class="nav-link{{if eq .ActivePage "connections"}} active{{end}}">
        <span class="nav-icon">🔌</span>
        <span>Connections</span>
    </a>
</li>
```

## Manual Steps Required

1. **Apply route registration patch** (`add_connections_routes.patch`):
   - Adds three route handlers to `server.go`
   - Can be applied with: `cd /home/jeff/ducklingaling && patch -p1 < add_connections_routes.patch`

2. **Verify pgwire server reference**:
   - Ensure `AdminServer.pgwire` is set during initialization
   - Should be done via `SetPgwireServer()` method

## Usage

1. Navigate to `/admin/connections` in the admin UI
2. View all active connections with real-time updates every 3 seconds
3. Click "Kill" button to terminate a connection
4. Connection kills are logged with admin username

## Testing

To test the feature:
1. Start the server
2. Create multiple connections using `psql` or other PostgreSQL clients
3. Navigate to the Connections page in admin UI
4. Verify connections appear with correct information
5. Test killing a connection
6. Verify the connection is terminated and removed from the list

## Files Created

- `/home/jeff/ducklingaling/internal/admin/templates/connections.html` - UI template
- `/home/jeff/ducklingaling/internal/admin/connections_handlers.go` - Handler functions
- `/home/jeff/ducklingaling/add_connections_routes.patch` - Route registration patch

## Files Modified

- `/home/jeff/ducklingaling/internal/pgwire/server.go` - Added ConnectionInfo, ListConnections(), KillConnection()
- `/home/jeff/ducklingaling/internal/pgwire/conn.go` - Added tracking fields and methods
- `/home/jeff/ducklingaling/internal/admin/models.go` - Added ConnectionView struct
- `/home/jeff/ducklingaling/internal/admin/server.go` - Added template registration
- `/home/jeff/ducklingaling/internal/admin/templates/layout.html` - Added navigation link

## Architecture Notes

- Connection tracking is thread-safe using mutexes
- Auto-refresh uses AJAX to avoid full page reloads
- Kill operation returns JSON for better UX
- All timestamps formatted as relative time for readability
- Current query field truncated in UI for long queries
- 2FA pending connections clearly marked
