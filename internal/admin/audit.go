package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// AuditAction represents the type of action being audited
type AuditAction string

// Audit action constants
const (
	AuditActionLoginSuccess      AuditAction = "login_success"
	AuditActionLoginFailed       AuditAction = "login_failed"
	AuditActionLogout            AuditAction = "logout"
	AuditActionUserCreated       AuditAction = "user_created"
	AuditActionUserUpdated       AuditAction = "user_updated"
	AuditActionUserDeleted       AuditAction = "user_deleted"
	AuditActionConfigChanged     AuditAction = "config_changed"
	AuditActionSessionRevoked    AuditAction = "session_revoked"
	AuditAction2FAEnabled        AuditAction = "2fa_enabled"
	AuditAction2FADisabled       AuditAction = "2fa_disabled"
	AuditActionCredentialAdded   AuditAction = "credential_added"
	AuditActionCredentialRemoved AuditAction = "credential_removed"
)

// GetAllActionTypes returns all possible audit action types for filtering
func GetAllActionTypes() []string {
	return []string{
		string(AuditActionLoginSuccess),
		string(AuditActionLoginFailed),
		string(AuditActionLogout),
		string(AuditActionUserCreated),
		string(AuditActionUserUpdated),
		string(AuditActionUserDeleted),
		string(AuditActionConfigChanged),
		string(AuditActionSessionRevoked),
		string(AuditAction2FAEnabled),
		string(AuditAction2FADisabled),
		string(AuditActionCredentialAdded),
		string(AuditActionCredentialRemoved),
	}
}

// AuditEntry represents a single audit log entry
type AuditEntry struct {
	ID        int64       // Auto-incrementing ID (for DB storage)
	Timestamp time.Time   // When the action occurred
	Username  string      // Who performed the action
	Action    AuditAction // What action was performed
	Details   string      // Additional details about the action
	IPAddress string      // IP address of the client
}

// ToView converts an AuditEntry to an AuditEntryView for template rendering
func (e *AuditEntry) ToView() AuditEntryView {
	return AuditEntryView{
		Timestamp:     e.Timestamp.Format("3:04 PM"),
		TimestampFull: e.Timestamp.Format("2006-01-02 3:04:05 PM"),
		Username:      e.Username,
		Action:        string(e.Action),
		ActionLabel:   formatActionLabel(e.Action),
		Details:       e.Details,
		IPAddress:     e.IPAddress,
	}
}

// formatActionLabel converts an audit action to a human-readable label
func formatActionLabel(action AuditAction) string {
	switch action {
	case AuditActionLoginSuccess:
		return "Login Success"
	case AuditActionLoginFailed:
		return "Login Failed"
	case AuditActionLogout:
		return "Logout"
	case AuditActionUserCreated:
		return "User Created"
	case AuditActionUserUpdated:
		return "User Updated"
	case AuditActionUserDeleted:
		return "User Deleted"
	case AuditActionConfigChanged:
		return "Config Changed"
	case AuditActionSessionRevoked:
		return "Session Revoked"
	case AuditAction2FAEnabled:
		return "2FA Enabled"
	case AuditAction2FADisabled:
		return "2FA Disabled"
	case AuditActionCredentialAdded:
		return "Credential Added"
	case AuditActionCredentialRemoved:
		return "Credential Removed"
	default:
		return string(action)
	}
}

// AuditEntryView represents an audit entry formatted for display in templates
type AuditEntryView struct {
	Timestamp     string // Formatted time (e.g., "2:04 PM")
	TimestampFull string // Full timestamp for tooltips
	Username      string
	Action        string // Action type as string
	ActionLabel   string // Human-readable action label
	Details       string
	IPAddress     string
}

// AuditFilter represents filter criteria for querying audit logs
type AuditFilter struct {
	Action    string    // Filter by action type (empty = all)
	Username  string    // Filter by username (empty = all)
	StartDate time.Time // Filter by start date (zero = no lower bound)
	EndDate   time.Time // Filter by end date (zero = no upper bound)
	Limit     int       // Maximum number of entries to return
}

// AuditLogger manages audit log entries with support for both in-memory
// and database-backed storage
type AuditLogger struct {
	configStore *config.ConfigStore // Optional database storage
	mu          sync.RWMutex        // Protects in-memory storage
	entries     []AuditEntry        // In-memory storage (fallback)
	nextID      int64               // Next ID for in-memory entries
	maxEntries  int                 // Maximum entries to keep in memory
}

// NewAuditLogger creates a new audit logger
// If configStore is nil, uses in-memory storage (last 500 entries)
func NewAuditLogger(configStore *config.ConfigStore) *AuditLogger {
	return &AuditLogger{
		configStore: configStore,
		entries:     make([]AuditEntry, 0, 500),
		nextID:      1,
		maxEntries:  500,
	}
}

// Log records an audit log entry
func (a *AuditLogger) Log(username string, action AuditAction, details string, ipAddress string) {
	entry := AuditEntry{
		Timestamp: time.Now(),
		Username:  username,
		Action:    action,
		Details:   details,
		IPAddress: ipAddress,
	}

	if a.configStore != nil {
		// Store in database
		if err := a.configStore.LogAuditEntry(&entry); err != nil {
			// Log error but don't fail - fall back to in-memory
			fmt.Printf("Failed to store audit entry in database: %v\n", err)
			a.logInMemory(entry)
		}
	} else {
		// Store in memory
		a.logInMemory(entry)
	}
}

// logInMemory stores an entry in the in-memory buffer
func (a *AuditLogger) logInMemory(entry AuditEntry) {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry.ID = a.nextID
	a.nextID++

	a.entries = append(a.entries, entry)

	// Trim to max entries (keep most recent)
	if len(a.entries) > a.maxEntries {
		a.entries = a.entries[len(a.entries)-a.maxEntries:]
	}
}

// GetEntries retrieves audit log entries based on the provided filter
func (a *AuditLogger) GetEntries(ctx context.Context, filter AuditFilter) ([]AuditEntry, error) {
	if a.configStore != nil {
		// Query from database
		interfaceEntries, err := a.configStore.GetAuditEntries(ctx, filter)
		if err != nil {
			return nil, err
		}

		// Convert from interface{} back to AuditEntry
		entries := make([]AuditEntry, 0, len(interfaceEntries))
		for _, ie := range interfaceEntries {
			// Use JSON marshaling to convert
			entryJSON, err := json.Marshal(ie)
			if err != nil {
				continue
			}
			var entry AuditEntry
			if err := json.Unmarshal(entryJSON, &entry); err != nil {
				continue
			}
			entries = append(entries, entry)
		}
		return entries, nil
	}

	// Query from in-memory storage
	a.mu.RLock()
	defer a.mu.RUnlock()

	filtered := make([]AuditEntry, 0)
	for i := len(a.entries) - 1; i >= 0; i-- {
		entry := a.entries[i]

		// Apply filters
		if filter.Action != "" && string(entry.Action) != filter.Action {
			continue
		}
		if filter.Username != "" && entry.Username != filter.Username {
			continue
		}
		if !filter.StartDate.IsZero() && entry.Timestamp.Before(filter.StartDate) {
			continue
		}
		if !filter.EndDate.IsZero() && entry.Timestamp.After(filter.EndDate) {
			continue
		}

		filtered = append(filtered, entry)

		// Apply limit
		if filter.Limit > 0 && len(filtered) >= filter.Limit {
			break
		}
	}

	return filtered, nil
}

// GetStats returns statistics about the audit log
func (a *AuditLogger) GetStats(ctx context.Context) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	if a.configStore != nil {
		// Get stats from database
		count, err := a.configStore.GetAuditEntryCount(ctx)
		if err != nil {
			return nil, err
		}
		stats["total_entries"] = count
		stats["storage_type"] = "database"
	} else {
		// Get stats from in-memory storage
		a.mu.RLock()
		defer a.mu.RUnlock()
		stats["total_entries"] = len(a.entries)
		stats["storage_type"] = "memory"
		stats["max_entries"] = a.maxEntries
	}

	return stats, nil
}
