package config

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// ConfigStore provides database-backed storage for configuration and users.
// When a PostgreSQL catalog is configured, config and users are stored in the
// database for persistence across container restarts.
type ConfigStore struct {
	db *sql.DB
}

// Schema for config store tables
const schemaSQL = `
CREATE TABLE IF NOT EXISTS ducklingaling_config (
    key VARCHAR(255) PRIMARY KEY,
    value JSONB NOT NULL,
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ducklingaling_users (
    username VARCHAR(255) PRIMARY KEY,
    password_hash VARCHAR(255),
    password_cleartext VARCHAR(255),
    databases TEXT[],
    role VARCHAR(50) DEFAULT 'admin',
    webauthn_enabled BOOLEAN DEFAULT FALSE,
    webauthn_credentials JSONB DEFAULT '[]'::jsonb,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ducklingaling_saved_queries (
    id VARCHAR(255) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    sql_text TEXT NOT NULL,
    description TEXT,
    created_by VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    is_public BOOLEAN DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS ducklingaling_alerts (
    id VARCHAR(255) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    condition VARCHAR(500) NOT NULL,
    action VARCHAR(500),
    enabled BOOLEAN DEFAULT TRUE,
    created_by VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ducklingaling_audit_log (
    id BIGSERIAL PRIMARY KEY,
    timestamp TIMESTAMP DEFAULT NOW(),
    username VARCHAR(255) NOT NULL,
    action VARCHAR(50) NOT NULL,
    details TEXT,
    ip_address VARCHAR(50),
    created_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ducklingaling_config_updated ON ducklingaling_config(updated_at);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_users_updated ON ducklingaling_users(updated_at);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_saved_queries_created_by ON ducklingaling_saved_queries(created_by);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_saved_queries_public ON ducklingaling_saved_queries(is_public);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_alerts_enabled ON ducklingaling_alerts(enabled);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_audit_log_timestamp ON ducklingaling_audit_log(timestamp);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_audit_log_username ON ducklingaling_audit_log(username);
CREATE INDEX IF NOT EXISTS idx_ducklingaling_audit_log_action ON ducklingaling_audit_log(action);
`

// NewConfigStore creates a new database-backed config store.
// Returns nil if the connection string is empty (fall back to file-based config).
func NewConfigStore(connectionString string) (*ConfigStore, error) {
	if connectionString == "" {
		return nil, nil
	}

	db, err := sql.Open("postgres", connectionString)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to config database: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping config database: %w", err)
	}

	store := &ConfigStore{db: db}

	// Initialize schema
	if err := store.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize config schema: %w", err)
	}

	return store, nil
}

// Close closes the database connection.
func (s *ConfigStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// initSchema creates the necessary tables if they don't exist.
func (s *ConfigStore) initSchema() error {
	_, err := s.db.Exec(schemaSQL)
	return err
}

// --- Config Methods ---

// GetConfig retrieves the full configuration from the database.
// Returns nil if no config exists.
func (s *ConfigStore) GetConfig() (*Config, error) {
	var valueJSON []byte
	err := s.db.QueryRow(`SELECT value FROM ducklingaling_config WHERE key = 'config'`).Scan(&valueJSON)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(valueJSON, &cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

// SaveConfig stores the configuration in the database.
func (s *ConfigStore) SaveConfig(cfg *Config) error {
	valueJSON, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	_, err = s.db.Exec(`
		INSERT INTO ducklingaling_config (key, value, updated_at)
		VALUES ('config', $1, NOW())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_at = NOW()
	`, valueJSON)
	if err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	return nil
}

// --- User Methods ---

// GetUsers retrieves all users from the database.
func (s *ConfigStore) GetUsers() (*UsersConfig, error) {
	rows, err := s.db.Query(`
		SELECT username, password_hash, password_cleartext, databases, role,
		       webauthn_enabled, webauthn_credentials
		FROM ducklingaling_users
		ORDER BY username
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		var passwordHash, passwordCleartext, role sql.NullString
		var databases []string
		var webauthnCredsJSON []byte

		err := rows.Scan(
			&u.Username,
			&passwordHash,
			&passwordCleartext,
			(*pqStringArray)(&databases),
			&role,
			&u.WebAuthnEnabled,
			&webauthnCredsJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}

		u.PasswordHash = passwordHash.String
		u.PasswordCleartext = passwordCleartext.String
		u.Databases = databases
		u.Role = role.String

		if len(webauthnCredsJSON) > 0 {
			if err := json.Unmarshal(webauthnCredsJSON, &u.WebAuthnCreds); err != nil {
				return nil, fmt.Errorf("failed to unmarshal webauthn credentials: %w", err)
			}
		}

		users = append(users, u)
	}

	return &UsersConfig{Users: users}, nil
}

// SaveUser creates or updates a user in the database.
func (s *ConfigStore) SaveUser(u *User) error {
	webauthnCredsJSON, err := json.Marshal(u.WebAuthnCreds)
	if err != nil {
		return fmt.Errorf("failed to marshal webauthn credentials: %w", err)
	}

	_, err = s.db.Exec(`
		INSERT INTO ducklingaling_users
		    (username, password_hash, password_cleartext, databases, role, webauthn_enabled, webauthn_credentials, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
		ON CONFLICT (username) DO UPDATE SET
		    password_hash = $2,
		    password_cleartext = $3,
		    databases = $4,
		    role = $5,
		    webauthn_enabled = $6,
		    webauthn_credentials = $7,
		    updated_at = NOW()
	`, u.Username, nullString(u.PasswordHash), nullString(u.PasswordCleartext),
		pqStringArray(u.Databases), nullString(u.GetRole()), u.WebAuthnEnabled, webauthnCredsJSON)
	if err != nil {
		return fmt.Errorf("failed to save user: %w", err)
	}

	return nil
}

// DeleteUser removes a user from the database.
func (s *ConfigStore) DeleteUser(username string) error {
	result, err := s.db.Exec(`DELETE FROM ducklingaling_users WHERE username = $1`, username)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("user not found: %s", username)
	}

	return nil
}

// GetUser retrieves a single user by username.
func (s *ConfigStore) GetUser(username string) (*User, error) {
	var u User
	var passwordHash, passwordCleartext, role sql.NullString
	var databases []string
	var webauthnCredsJSON []byte

	err := s.db.QueryRow(`
		SELECT username, password_hash, password_cleartext, databases, role,
		       webauthn_enabled, webauthn_credentials
		FROM ducklingaling_users
		WHERE username = $1
	`, username).Scan(
		&u.Username,
		&passwordHash,
		&passwordCleartext,
		(*pqStringArray)(&databases),
		&role,
		&u.WebAuthnEnabled,
		&webauthnCredsJSON,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	u.PasswordHash = passwordHash.String
	u.PasswordCleartext = passwordCleartext.String
	u.Databases = databases
	u.Role = role.String

	if len(webauthnCredsJSON) > 0 {
		if err := json.Unmarshal(webauthnCredsJSON, &u.WebAuthnCreds); err != nil {
			return nil, fmt.Errorf("failed to unmarshal webauthn credentials: %w", err)
		}
	}

	return &u, nil
}

// SaveUsers saves all users (replaces existing).
func (s *ConfigStore) SaveUsers(users *UsersConfig) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Get existing usernames
	existingUsers := make(map[string]bool)
	rows, err := tx.Query(`SELECT username FROM ducklingaling_users`)
	if err != nil {
		return fmt.Errorf("failed to query existing users: %w", err)
	}
	for rows.Next() {
		var username string
		rows.Scan(&username)
		existingUsers[username] = true
	}
	rows.Close()

	// Upsert all users
	newUsernames := make(map[string]bool)
	for _, u := range users.Users {
		newUsernames[u.Username] = true
		webauthnCredsJSON, _ := json.Marshal(u.WebAuthnCreds)

		_, err = tx.Exec(`
			INSERT INTO ducklingaling_users
			    (username, password_hash, password_cleartext, databases, role, webauthn_enabled, webauthn_credentials, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (username) DO UPDATE SET
			    password_hash = $2,
			    password_cleartext = $3,
			    databases = $4,
			    role = $5,
			    webauthn_enabled = $6,
			    webauthn_credentials = $7,
			    updated_at = NOW()
		`, u.Username, nullString(u.PasswordHash), nullString(u.PasswordCleartext),
			pqStringArray(u.Databases), nullString(u.GetRole()), u.WebAuthnEnabled, webauthnCredsJSON)
		if err != nil {
			return fmt.Errorf("failed to save user %s: %w", u.Username, err)
		}
	}

	// Delete users that are no longer in the list
	for username := range existingUsers {
		if !newUsernames[username] {
			_, err = tx.Exec(`DELETE FROM ducklingaling_users WHERE username = $1`, username)
			if err != nil {
				return fmt.Errorf("failed to delete user %s: %w", username, err)
			}
		}
	}

	return tx.Commit()
}

// UserCount returns the number of users in the database.
func (s *ConfigStore) UserCount() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM ducklingaling_users`).Scan(&count)
	return count, err
}

// --- Helpers ---

// pqStringArray is a helper for scanning PostgreSQL text arrays
type pqStringArray []string

func (a *pqStringArray) Scan(src interface{}) error {
	if src == nil {
		*a = nil
		return nil
	}

	switch v := src.(type) {
	case []byte:
		return a.scanBytes(v)
	case string:
		return a.scanBytes([]byte(v))
	default:
		return fmt.Errorf("cannot scan %T into pqStringArray", src)
	}
}

func (a *pqStringArray) scanBytes(src []byte) error {
	// Parse PostgreSQL array format: {val1,val2,val3}
	if len(src) < 2 || src[0] != '{' || src[len(src)-1] != '}' {
		*a = nil
		return nil
	}

	inner := string(src[1 : len(src)-1])
	if inner == "" {
		*a = []string{}
		return nil
	}

	// Simple split - doesn't handle quoted strings with commas
	var result []string
	for _, s := range splitArray(inner) {
		// Remove quotes if present
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			s = s[1 : len(s)-1]
		}
		result = append(result, s)
	}
	*a = result
	return nil
}

func splitArray(s string) []string {
	var result []string
	var current string
	inQuote := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuote = !inQuote
			current += string(c)
		} else if c == ',' && !inQuote {
			result = append(result, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

// ConfigStoreAware is an interface for components that can use a config store.
type ConfigStoreAware interface {
	SetConfigStore(store *ConfigStore)
}

// LastUpdated returns when the config was last modified.
func (s *ConfigStore) LastUpdated() (time.Time, error) {
	var updatedAt time.Time
	err := s.db.QueryRow(`SELECT updated_at FROM ducklingaling_config WHERE key = 'config'`).Scan(&updatedAt)
	if err == sql.ErrNoRows {
		return time.Time{}, nil
	}
	return updatedAt, err
}

// --- Saved Query Methods ---

// SavedQuery represents a saved query stored in the database.
type SavedQuery struct {
	ID          string
	Name        string
	SQL         string
	Description string
	CreatedBy   string
	CreatedAt   time.Time
	IsPublic    bool
}

// GetSavedQueries retrieves all saved queries visible to the specified user.
// Returns public queries and queries created by the user.
func (s *ConfigStore) GetSavedQueries(username string) ([]SavedQuery, error) {
	rows, err := s.db.Query(`
		SELECT id, name, sql_text, description, created_by, created_at, is_public
		FROM ducklingaling_saved_queries
		WHERE is_public = true OR created_by = $1
		ORDER BY created_at DESC
	`, username)
	if err != nil {
		return nil, fmt.Errorf("failed to query saved queries: %w", err)
	}
	defer rows.Close()

	var queries []SavedQuery
	for rows.Next() {
		var q SavedQuery
		var description sql.NullString

		err := rows.Scan(
			&q.ID,
			&q.Name,
			&q.SQL,
			&description,
			&q.CreatedBy,
			&q.CreatedAt,
			&q.IsPublic,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan saved query: %w", err)
		}

		q.Description = description.String
		queries = append(queries, q)
	}

	return queries, nil
}

// SaveQuery creates a new saved query in the database.
func (s *ConfigStore) SaveQuery(q *SavedQuery) error {
	_, err := s.db.Exec(`
		INSERT INTO ducklingaling_saved_queries
		    (id, name, sql_text, description, created_by, created_at, is_public)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, q.ID, q.Name, q.SQL, nullString(q.Description), q.CreatedBy, q.CreatedAt, q.IsPublic)
	if err != nil {
		return fmt.Errorf("failed to save query: %w", err)
	}

	return nil
}

// GetSavedQuery retrieves a single saved query by ID.
func (s *ConfigStore) GetSavedQuery(id string) (*SavedQuery, error) {
	var q SavedQuery
	var description sql.NullString

	err := s.db.QueryRow(`
		SELECT id, name, sql_text, description, created_by, created_at, is_public
		FROM ducklingaling_saved_queries
		WHERE id = $1
	`, id).Scan(
		&q.ID,
		&q.Name,
		&q.SQL,
		&description,
		&q.CreatedBy,
		&q.CreatedAt,
		&q.IsPublic,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get saved query: %w", err)
	}

	q.Description = description.String
	return &q, nil
}

// DeleteSavedQuery removes a saved query from the database.
// Only the creator can delete their queries.
func (s *ConfigStore) DeleteSavedQuery(id, username string) error {
	result, err := s.db.Exec(`
		DELETE FROM ducklingaling_saved_queries
		WHERE id = $1 AND created_by = $2
	`, id, username)
	if err != nil {
		return fmt.Errorf("failed to delete saved query: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("saved query not found or permission denied")
	}

	return nil
}

// --- Alert Rule Methods ---

// AlertRule represents an alert rule stored in the database.
// This is defined here to avoid circular imports with admin package.
type AlertRule struct {
	ID        string
	Name      string
	Condition string
	Action    string
	Enabled   bool
	CreatedBy string
	CreatedAt time.Time
}

// GetAlertRules retrieves all alert rules from the database.
func (s *ConfigStore) GetAlertRules() ([]*AlertRule, error) {
	rows, err := s.db.Query(`
		SELECT id, name, condition, action, enabled, created_by, created_at
		FROM ducklingaling_alerts
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query alert rules: %w", err)
	}
	defer rows.Close()

	var rules []*AlertRule
	for rows.Next() {
		var r AlertRule
		var action sql.NullString

		err := rows.Scan(
			&r.ID,
			&r.Name,
			&r.Condition,
			&action,
			&r.Enabled,
			&r.CreatedBy,
			&r.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan alert rule: %w", err)
		}

		r.Action = action.String
		rules = append(rules, &r)
	}

	return rules, nil
}

// SaveAlertRule creates or updates an alert rule in the database.
func (s *ConfigStore) SaveAlertRule(r interface{}) error {
	// Use type assertion to handle different AlertRule types
	// This is a bit awkward but avoids circular imports
	type alertRuleInterface interface {
		GetID() string
		GetName() string
		GetCondition() string
		GetAction() string
		GetEnabled() bool
		GetCreatedBy() string
		GetCreatedAt() time.Time
	}

	// Try to extract fields via reflection or JSON marshaling
	ruleJSON, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("failed to marshal alert rule: %w", err)
	}

	var rule AlertRule
	if err := json.Unmarshal(ruleJSON, &rule); err != nil {
		return fmt.Errorf("failed to unmarshal alert rule: %w", err)
	}

	_, err = s.db.Exec(`
		INSERT INTO ducklingaling_alerts
		    (id, name, condition, action, enabled, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET
		    name = $2,
		    condition = $3,
		    action = $4,
		    enabled = $5
	`, rule.ID, rule.Name, rule.Condition, nullString(rule.Action), rule.Enabled, rule.CreatedBy, rule.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save alert rule: %w", err)
	}

	return nil
}

// DeleteAlertRule removes an alert rule from the database.
func (s *ConfigStore) DeleteAlertRule(id string) error {
	result, err := s.db.Exec(`
		DELETE FROM ducklingaling_alerts
		WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("failed to delete alert rule: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("alert rule not found: %s", id)
	}

	return nil
}

// --- Audit Log Methods ---

// AuditEntry represents an audit log entry in the database.
// This mirrors the admin.AuditEntry type but lives here to avoid circular imports.
type AuditEntry struct {
	ID        int64
	Timestamp time.Time
	Username  string
	Action    string
	Details   string
	IPAddress string
}

// AuditFilter represents filter criteria for querying audit logs.
type AuditFilter struct {
	Action    string
	Username  string
	StartDate time.Time
	EndDate   time.Time
	Limit     int
}

// LogAuditEntry stores an audit log entry in the database.
func (s *ConfigStore) LogAuditEntry(entry interface{}) error {
	// Use JSON marshaling to convert from admin.AuditEntry to config.AuditEntry
	entryJSON, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("failed to marshal audit entry: %w", err)
	}

	var ae AuditEntry
	if err := json.Unmarshal(entryJSON, &ae); err != nil {
		return fmt.Errorf("failed to unmarshal audit entry: %w", err)
	}

	// If timestamp is not set, use current time
	if ae.Timestamp.IsZero() {
		ae.Timestamp = time.Now()
	}

	_, err = s.db.Exec(`
		INSERT INTO ducklingaling_audit_log
		    (timestamp, username, action, details, ip_address)
		VALUES ($1, $2, $3, $4, $5)
	`, ae.Timestamp, ae.Username, ae.Action, ae.Details, ae.IPAddress)
	if err != nil {
		return fmt.Errorf("failed to log audit entry: %w", err)
	}

	return nil
}

// GetAuditEntries retrieves audit log entries based on the provided filter.
func (s *ConfigStore) GetAuditEntries(ctx context.Context, filter interface{}) ([]interface{}, error) {
	// Convert filter to our local type
	filterJSON, err := json.Marshal(filter)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal filter: %w", err)
	}

	var af AuditFilter
	if err := json.Unmarshal(filterJSON, &af); err != nil {
		return nil, fmt.Errorf("failed to unmarshal filter: %w", err)
	}

	// Build query with filters
	query := `
		SELECT id, timestamp, username, action, details, ip_address
		FROM ducklingaling_audit_log
		WHERE 1=1
	`
	args := []interface{}{}
	argPos := 1

	if af.Action != "" {
		query += fmt.Sprintf(" AND action = $%d", argPos)
		args = append(args, af.Action)
		argPos++
	}

	if af.Username != "" {
		query += fmt.Sprintf(" AND username = $%d", argPos)
		args = append(args, af.Username)
		argPos++
	}

	if !af.StartDate.IsZero() {
		query += fmt.Sprintf(" AND timestamp >= $%d", argPos)
		args = append(args, af.StartDate)
		argPos++
	}

	if !af.EndDate.IsZero() {
		query += fmt.Sprintf(" AND timestamp <= $%d", argPos)
		args = append(args, af.EndDate)
		argPos++
	}

	query += " ORDER BY timestamp DESC"

	if af.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argPos)
		args = append(args, af.Limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit entries: %w", err)
	}
	defer rows.Close()

	var entries []interface{}
	for rows.Next() {
		var ae AuditEntry

		err := rows.Scan(
			&ae.ID,
			&ae.Timestamp,
			&ae.Username,
			&ae.Action,
			&ae.Details,
			&ae.IPAddress,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan audit entry: %w", err)
		}

		entries = append(entries, ae)
	}

	return entries, nil
}

// GetAuditEntryCount returns the total number of audit log entries.
func (s *ConfigStore) GetAuditEntryCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ducklingaling_audit_log`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count audit entries: %w", err)
	}
	return count, nil
}
