package admin

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// connectionsHandler displays the active connections page
func (s *AdminServer) connectionsHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Get connections from pgwire server
	var connections []ConnectionView
	if s.pgwire != nil {
		rawConns := s.pgwire.ListConnections()
		connections = make([]ConnectionView, len(rawConns))
		for i, conn := range rawConns {
			connections[i] = ConnectionView{
				ID:                    conn.ID,
				Username:              conn.Username,
				Database:              conn.Database,
				RemoteAddr:            conn.RemoteAddr,
				ConnectedAt:           conn.ConnectedAt,
				ConnectedAtFormatted:  formatTimeAgo(conn.ConnectedAt),
				LastActivity:          conn.LastActivity,
				LastActivityFormatted: formatTimeAgo(conn.LastActivity),
				CurrentQuery:          conn.CurrentQuery,
				TxState:               conn.TxState,
				TwoFAPending:          conn.TwoFAPending,
			}
		}
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "connections",
		"PageTitle":    "Connections",
		"PageSubtitle": "Active database connections",
		"Username":     username,
		"Connections":  connections,
	}

	// Render template
	err := s.templates["connections.html"].ExecuteTemplate(w, "connections.html", data)
	if err != nil {
		slog.Error("Failed to render connections page", "error", err)
		http.Error(w, "Failed to render connections page", http.StatusInternalServerError)
	}
}

// connectionsAPIHandler returns JSON with current connection list for AJAX refresh
func (s *AdminServer) connectionsAPIHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get connections from pgwire server
	var connections []map[string]interface{}
	if s.pgwire != nil {
		rawConns := s.pgwire.ListConnections()
		connections = make([]map[string]interface{}, len(rawConns))
		for i, conn := range rawConns {
			connections[i] = map[string]interface{}{
				"id":             conn.ID,
				"username":       conn.Username,
				"database":       conn.Database,
				"remote_addr":    conn.RemoteAddr,
				"connected_at":   conn.ConnectedAt,
				"last_activity":  conn.LastActivity,
				"current_query":  conn.CurrentQuery,
				"tx_state":       conn.TxState,
				"two_fa_pending": conn.TwoFAPending,
			}
		}
	} else {
		connections = []map[string]interface{}{}
	}

	response := map[string]interface{}{
		"connections": connections,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// connectionsTableFragment returns just the connections table HTML for HTMX updates
func (s *AdminServer) connectionsTableFragment(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get connections from pgwire server
	var connections []ConnectionView
	if s.pgwire != nil {
		rawConns := s.pgwire.ListConnections()
		connections = make([]ConnectionView, len(rawConns))
		for i, conn := range rawConns {
			connections[i] = ConnectionView{
				ID:                    conn.ID,
				Username:              conn.Username,
				Database:              conn.Database,
				RemoteAddr:            conn.RemoteAddr,
				ConnectedAt:           conn.ConnectedAt,
				ConnectedAtFormatted:  formatTimeAgo(conn.ConnectedAt),
				LastActivity:          conn.LastActivity,
				LastActivityFormatted: formatTimeAgo(conn.LastActivity),
				CurrentQuery:          conn.CurrentQuery,
				TxState:               conn.TxState,
				TwoFAPending:          conn.TwoFAPending,
			}
		}
	}

	// Render just the fragment template
	err := s.templates["fragments/connections-table.html"].Execute(w, connections)
	if err != nil {
		slog.Error("Failed to render connections table fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// killConnectionHandler terminates a specific connection
func (s *AdminServer) killConnectionHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract connection ID from URL path
	// URL format: /admin/api/connections/{id}/kill
	path := strings.TrimPrefix(r.URL.Path, "/admin/api/connections/")
	path = strings.TrimSuffix(path, "/kill")

	connID, err := strconv.ParseUint(path, 10, 32)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": "Invalid connection ID",
		})
		return
	}

	// Kill the connection via pgwire server
	if s.pgwire == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": "pgwire server not available",
		})
		return
	}

	if err := s.pgwire.KillConnection(uint32(connID)); err != nil {
		slog.Error("Failed to kill connection", "conn_id", connID, "error", err)

		// Check if this is an HTMX request
		if r.Header.Get("HX-Request") == "true" {
			// Return empty response to remove the row
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(""))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	slog.Info("Connection killed via admin UI",
		"conn_id", connID,
		"killed_by", s.getSessionUsername(r),
	)

	// Check if this is an HTMX request
	if r.Header.Get("HX-Request") == "true" {
		// Return empty response to remove the row
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(""))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}

// formatTimeAgo formats a time as a relative time string (e.g., "2m ago")
// formatTimeAgo is defined in handlers_sessions.go
