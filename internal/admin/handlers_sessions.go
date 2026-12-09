package admin

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// =============================================================================
// Session Management Handlers
// =============================================================================

// sessionsHandler displays and manages active sessions
func (s *AdminServer) sessionsHandler(w http.ResponseWriter, r *http.Request) {
	// Get current session ID for highlighting
	currentSessionID := ""
	if cookie, err := r.Cookie("session_id"); err == nil {
		currentSessionID = cookie.Value
	}

	// Get username from session for display
	sessionUsername := s.getSessionUsername(r)
	var successMsg, errorMsg string

	// Handle POST requests for session management
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			errorMsg = "Invalid form data"
		} else {
			action := r.FormValue("action")
			switch action {
			case "revoke":
				sessionID := r.FormValue("session_id")
				if sessionID == "" {
					errorMsg = "Session ID is required"
				} else if sessionID == currentSessionID {
					errorMsg = "Cannot revoke your current session"
				} else {
					s.sessions.Delete(sessionID)
					successMsg = "Session revoked successfully"
					slog.Info("Session revoked via admin UI", "session_id", sessionID, "revoked_by", sessionUsername)
				}
			case "revoke_all":
				if currentSessionID == "" {
					errorMsg = "Cannot determine current session"
				} else {
					count := s.sessions.DeleteAllExcept(currentSessionID)
					successMsg = fmt.Sprintf("Revoked %d session(s) successfully", count)
					slog.Info("All other sessions revoked via admin UI", "count", count, "revoked_by", sessionUsername)
				}
			default:
				errorMsg = "Unknown action"
			}
		}

		// If this is an HTMX request, return the fragment
		if r.Header.Get("HX-Request") == "true" {
			s.sessionsListFragment(w, r, currentSessionID, sessionUsername, successMsg, errorMsg)
			return
		}
	}

	// Get all active sessions
	allSessions := s.sessions.GetAllSessions()

	// Convert to view models
	sessionViews := make([]SessionView, 0, len(allSessions))
	for _, session := range allSessions {
		sessionViews = append(sessionViews, SessionView{
			ID:            session.ID,
			Username:      session.Username,
			IPAddress:     session.IPAddress,
			CreatedAt:     formatTimeAgo(session.CreatedAt),
			LastSeen:      formatTimeAgo(session.LastSeen),
			IsCurrent:     session.ID == currentSessionID,
			CreatedAtUnix: session.CreatedAt.Unix(),
			LastSeenUnix:  session.LastSeen.Unix(),
		})
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":     "sessions",
		"PageTitle":      "Sessions",
		"PageSubtitle":   "Manage active login sessions",
		"Username":       sessionUsername,
		"Sessions":       sessionViews,
		"SessionTimeout": formatDuration(s.config.Admin.SessionTimeout),
		"Success":        successMsg,
		"Error":          errorMsg,
	}

	// Render template
	err := s.templates["sessions.html"].ExecuteTemplate(w, "sessions.html", data)
	if err != nil {
		slog.Error("Failed to render sessions page", "error", err)
		http.Error(w, "Failed to render sessions page", http.StatusInternalServerError)
	}
}

// sessionsListAPIHandler handles HTMX requests for sessions list auto-refresh
func (s *AdminServer) sessionsListAPIHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get current session ID for highlighting
	currentSessionID := ""
	if cookie, err := r.Cookie("session_id"); err == nil {
		currentSessionID = cookie.Value
	}

	// Get username from session for display
	sessionUsername := s.getSessionUsername(r)

	// Call the fragment renderer with no messages (auto-refresh doesn't show messages)
	s.sessionsListFragment(w, r, currentSessionID, sessionUsername, "", "")
}

// sessionsListFragment returns just the sessions list HTML for HTMX updates
func (s *AdminServer) sessionsListFragment(w http.ResponseWriter, r *http.Request, currentSessionID, sessionUsername, successMsg, errorMsg string) {
	// Get all active sessions
	allSessions := s.sessions.GetAllSessions()

	// Convert to view models
	sessionViews := make([]SessionView, 0, len(allSessions))
	for _, session := range allSessions {
		sessionViews = append(sessionViews, SessionView{
			ID:            session.ID,
			Username:      session.Username,
			IPAddress:     session.IPAddress,
			CreatedAt:     formatTimeAgo(session.CreatedAt),
			LastSeen:      formatTimeAgo(session.LastSeen),
			IsCurrent:     session.ID == currentSessionID,
			CreatedAtUnix: session.CreatedAt.Unix(),
			LastSeenUnix:  session.LastSeen.Unix(),
		})
	}

	// Prepare data for fragment
	data := map[string]interface{}{
		"Sessions":       sessionViews,
		"SessionTimeout": formatDuration(s.config.Admin.SessionTimeout),
		"Success":        successMsg,
		"Error":          errorMsg,
	}

	// Render just the fragment template
	err := s.templates["fragments/sessions-list.html"].Execute(w, data)
	if err != nil {
		slog.Error("Failed to render sessions list fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// formatTimeAgo formats a time as a relative time string (e.g., "2 minutes ago")
func formatTimeAgo(t time.Time) string {
	duration := time.Since(t)

	if duration < time.Minute {
		return "just now"
	}
	if duration < time.Hour {
		minutes := int(duration.Minutes())
		if minutes == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", minutes)
	}
	if duration < 24*time.Hour {
		hours := int(duration.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	}

	days := int(duration.Hours() / 24)
	if days == 1 {
		return "1 day ago"
	}
	if days < 7 {
		return fmt.Sprintf("%d days ago", days)
	}

	// For older dates, show the actual date
	return t.Format("Jan 2, 2006 15:04")
}
