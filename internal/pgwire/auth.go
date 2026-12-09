package pgwire

import (
	"context"
	"log/slog"
)

// AuthMethod represents the authentication method to use
type AuthMethod int

const (
	// AuthCleartext uses cleartext password authentication
	AuthCleartext AuthMethod = iota
	// AuthMD5 uses MD5 password authentication
	AuthMD5
	// AuthSCRAM uses SCRAM-SHA-256 authentication
	AuthSCRAM
)

// Authenticator handles authentication and authorization for PostgreSQL connections
type Authenticator interface {
	// Method returns the authentication method to use
	Method() AuthMethod

	// Authenticate verifies user credentials
	// remoteAddr is the IP address of the client connection for audit logging
	Authenticate(ctx context.Context, user, database, remoteAddr string, credentials []byte) error

	// Authorize checks if the user has access to the database
	Authorize(user, database string) error

	// Requires2FA returns true if the user has 2FA enabled and requires verification
	Requires2FA(user string) bool
}

// LogAuthFailure logs authentication failures with relevant context.
// This should be called whenever authentication fails for any reason.
// IMPORTANT: Never pass passwords or credentials to this function.
func LogAuthFailure(user, database, remoteAddr string, reason string) {
	slog.Warn("authentication failed",
		"user", user,
		"database", database,
		"remote_addr", remoteAddr,
		"reason", reason,
	)
}

// LogAuthSuccess logs successful authentications with relevant context.
// This provides an audit trail of successful login attempts.
func LogAuthSuccess(user, database, remoteAddr string) {
	slog.Info("authentication successful",
		"user", user,
		"database", database,
		"remote_addr", remoteAddr,
	)
}
