package pgwire

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// MD5Authenticator implements MD5 password authentication following PostgreSQL's protocol.
// The authentication flow works as follows:
// 1. Server sends AuthenticationMD5Password message with a 4-byte salt
// 2. Client computes: "md5" + md5(md5(password + username) + salt)
// 3. Server verifies by computing the same hash and comparing
//
// The password_hash stored in users.yaml should be: md5(password + username)
type MD5Authenticator struct {
	users map[string]*config.User
}

// NewMD5Authenticator creates a new MD5 password authenticator.
// Users are stored in a map keyed by username for fast lookup.
// The users' PasswordHash field should contain md5(password + username).
func NewMD5Authenticator(users []config.User) *MD5Authenticator {
	userMap := make(map[string]*config.User, len(users))
	for i := range users {
		userMap[users[i].Username] = &users[i]
	}
	return &MD5Authenticator{
		users: userMap,
	}
}

// Method returns AuthMD5 to indicate MD5 password authentication.
func (a *MD5Authenticator) Method() AuthMethod {
	return AuthMD5
}

// GenerateSalt generates a cryptographically random 4-byte salt for MD5 authentication.
// This salt is sent to the client in the AuthenticationMD5Password message.
func (a *MD5Authenticator) GenerateSalt() [4]byte {
	var salt [4]byte
	if _, err := rand.Read(salt[:]); err != nil {
		// In the unlikely event that random generation fails, use a zero salt
		// This is a degraded security state but allows the connection to proceed
		return [4]byte{0, 0, 0, 0}
	}
	return salt
}

// Authenticate verifies the user's MD5-hashed password.
//
// The credentials parameter should contain the client's response in the format:
// "md5" + md5(md5(password + username) + salt)
//
// The server verifies this by:
// 1. Looking up the stored hash: md5(password + username)
// 2. Computing: "md5" + md5(stored_hash + salt)
// 3. Comparing with the client's credentials
//
// Returns an error if the user doesn't exist or the password hash doesn't match.
func (a *MD5Authenticator) Authenticate(ctx context.Context, user, database, remoteAddr string, credentials []byte) error {
	u, exists := a.users[user]
	if !exists {
		reason := fmt.Sprintf("user %q does not exist", user)
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// The credentials should be in the format: "md5" + hex(md5(md5(password+user)+salt))
	// Since we don't have the salt in this method, we need to extract it from the context
	// or have it passed separately. For now, we'll validate the format.

	if len(credentials) < 3 {
		reason := "invalid MD5 response format"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// Check for "md5" prefix
	if string(credentials[:3]) != "md5" {
		reason := "invalid MD5 response format (missing 'md5' prefix)"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// The remaining part should be a 32-character hex string (MD5 hash)
	if len(credentials) != 35 { // "md5" + 32 hex chars
		reason := "invalid MD5 response length"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	clientHash := string(credentials[3:])

	// Validate that the client hash is a valid hex string
	if _, err := hex.DecodeString(clientHash); err != nil {
		reason := "invalid MD5 hash format"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// Get the salt from context (should be set by the connection handler)
	salt, ok := ctx.Value("md5_salt").([4]byte)
	if !ok {
		reason := "no salt found in context"
		LogAuthFailure(user, database, remoteAddr, reason)
		return fmt.Errorf("authentication failed: %s", reason)
	}

	// Compute the expected hash:
	// expected = "md5" + md5(md5(password + username) + salt)
	// We have md5(password + username) stored in u.PasswordHash
	expectedHash := computeMD5Auth(u.PasswordHash, salt)

	if string(credentials) != expectedHash {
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
func (a *MD5Authenticator) Authorize(user, database string) error {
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
func (a *MD5Authenticator) Requires2FA(user string) bool {
	return false // Disabled for now - skeleton code preserved
	// TODO: Enable when ready:
	// u, exists := a.users[user]
	// if !exists {
	// 	return false
	// }
	// return u.WebAuthnEnabled && len(u.WebAuthnCreds) > 0
}

// computeMD5Auth computes the final MD5 authentication hash.
// It takes the stored password hash (md5(password + username)) and the salt,
// and returns "md5" + md5(stored_hash + salt).
func computeMD5Auth(storedHash string, salt [4]byte) string {
	h := md5.New()
	h.Write([]byte(storedHash))
	h.Write(salt[:])
	return "md5" + hex.EncodeToString(h.Sum(nil))
}

// ComputePasswordHash is a helper function to compute the stored password hash
// for MD5 authentication. This is used when creating users.
// Returns md5(password + username) as a hex string.
func ComputePasswordHash(password, username string) string {
	h := md5.New()
	h.Write([]byte(password))
	h.Write([]byte(username))
	return hex.EncodeToString(h.Sum(nil))
}
