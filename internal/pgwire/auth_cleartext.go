package pgwire

import (
	"context"
	"fmt"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// CleartextAuthenticator implements cleartext password authentication.
// WARNING: This is for development and testing only! Use SCRAM-SHA-256 in production.
type CleartextAuthenticator struct {
	users map[string]*config.User
}

// NewCleartextAuthenticator creates a new cleartext password authenticator.
// Users are stored in a map keyed by username for fast lookup.
func NewCleartextAuthenticator(users []config.User) *CleartextAuthenticator {
	userMap := make(map[string]*config.User, len(users))
	for i := range users {
		userMap[users[i].Username] = &users[i]
	}
	return &CleartextAuthenticator{
		users: userMap,
	}
}

// Method returns AuthCleartext to indicate cleartext password authentication.
func (a *CleartextAuthenticator) Method() AuthMethod {
	return AuthCleartext
}

// Authenticate verifies the user's password by direct comparison.
// WARNING: This compares passwords in cleartext - use only for development!
//
// credentials should contain the password as a byte slice.
// Returns an error if the user doesn't exist or the password doesn't match.
func (a *CleartextAuthenticator) Authenticate(ctx context.Context, user, database, remoteAddr string, credentials []byte) error {
	u, exists := a.users[user]
	if !exists {
		reason := fmt.Sprintf("user %q does not exist", user)
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// In cleartext mode, use PasswordCleartext field, falling back to PasswordHash
	// for backwards compatibility (dev/test only - production should use SCRAM-SHA-256)
	password := string(credentials)
	expectedPassword := u.PasswordCleartext
	if expectedPassword == "" {
		// Fallback to PasswordHash if PasswordCleartext not set
		expectedPassword = u.PasswordHash
	}
	if expectedPassword != password {
		reason := "invalid password"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s for user %q", reason, user)
	}

	// Log successful authentication
	LogAuthSuccess(user, database, remoteAddr)

	return nil
}

// Authorize checks if the authenticated user has access to the requested database.
// Returns an error if the user is not authorized to access the database.
func (a *CleartextAuthenticator) Authorize(user, database string) error {
	u, exists := a.users[user]
	if !exists {
		return fmt.Errorf("authorization failed: user %q does not exist", user)
	}

	// Check if user has access to the requested database
	// Empty databases list means access to all databases
	if len(u.Databases) == 0 {
		return nil
	}

	for _, db := range u.Databases {
		if db == database {
			return nil
		}
	}

	return fmt.Errorf("authorization failed: user %q does not have access to database %q", user, database)
}

// Requires2FA returns true if the user has 2FA enabled with at least one registered credential.
// NOTE: Connection 2FA is currently disabled. Set to true to enable.
func (a *CleartextAuthenticator) Requires2FA(user string) bool {
	return false // Disabled for now - skeleton code preserved
	// TODO: Enable when ready:
	// u, exists := a.users[user]
	// if !exists {
	// 	return false
	// }
	// return u.WebAuthnEnabled && len(u.WebAuthnCreds) > 0
}
