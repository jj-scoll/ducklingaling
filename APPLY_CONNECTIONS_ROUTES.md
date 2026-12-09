# Apply Connection Monitor Routes

The connection monitor feature is almost complete. You just need to register the routes in `internal/admin/server.go`.

## Quick Instructions

Add these three lines to `internal/admin/server.go` around line 177 (after the `stats` handler):

```go
server.mux.HandleFunc("/admin/connections", server.requireAuth(server.connectionsHandler))
```

And add these two lines after the other API endpoints (around line 189):

```go
// API endpoints for connections (for AJAX refresh and kill)
server.mux.HandleFunc("/admin/api/connections", server.requireAuth(server.connectionsAPIHandler))
server.mux.HandleFunc("/admin/api/connections/", server.requireAuth(server.killConnectionHandler))
```

## Using the Patch File

Alternatively, apply the patch file:

```bash
cd /home/jeff/ducklingaling
patch -p1 < add_connections_routes.patch
```

## Verification

After applying, the routes should be registered around these lines in `server.go`:

```go
// Line ~177
server.mux.HandleFunc("/admin/connections", server.requireAuth(server.connectionsHandler))

// Line ~191-192
server.mux.HandleFunc("/admin/api/connections", server.requireAuth(server.connectionsAPIHandler))
server.mux.HandleFunc("/admin/api/connections/", server.requireAuth(server.killConnectionHandler))
```

## Testing

1. Rebuild and start the server
2. Navigate to `http://localhost:8080/admin/connections`
3. Open a few database connections with `psql`
4. Verify they appear in the connections monitor
5. Test killing a connection

That's it!
