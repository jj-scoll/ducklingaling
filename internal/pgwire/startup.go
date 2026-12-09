package pgwire

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgproto3"
)

// HandleStartup processes the PostgreSQL startup message and performs authentication.
// This implements the complete startup flow:
//  1. Receive and validate StartupMessage (user/database parameters)
//  2. Send authentication request (cleartext or MD5)
//  3. Receive and validate PasswordMessage
//  4. Send AuthenticationOk on success
//  5. Send ParameterStatus messages
//  6. Send BackendKeyData for cancellation
//  7. Send ReadyForQuery
//
// This function is called from handleStartup in conn.go when a StartupMessage is received.
func (c *Connection) HandleStartup(authenticator Authenticator) error {
	c.logger.Info("processing startup",
		slog.String("user", c.user),
		slog.String("database", c.database),
	)

	// Validate that we have required parameters (already extracted in handleStartup)
	if c.user == "" {
		err := ProtocolViolationError("user parameter is required in startup message")
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return fmt.Errorf("user parameter missing")
	}

	if c.database == "" {
		// Default to username if database not specified (PostgreSQL behavior)
		c.database = c.user
		c.logger.Debug("database not specified, defaulting to username",
			slog.String("database", c.database),
		)
	}

	// Step 1: Send authentication request based on configured method
	authMethod := authenticator.Method()
	c.logger.Debug("sending authentication request", slog.String("method", authMethodString(authMethod)))

	switch authMethod {
	case AuthCleartext:
		// Send AuthenticationCleartextPassword request
		authMsg := &pgproto3.AuthenticationCleartextPassword{}
		c.backend.Send(authMsg)
		if err := c.backend.Flush(); err != nil {
			return fmt.Errorf("failed to send authentication request: %w", err)
		}

	case AuthMD5:
		// Generate random 4-byte salt for MD5 authentication
		var salt [4]byte
		if _, err := rand.Read(salt[:]); err != nil {
			return fmt.Errorf("failed to generate MD5 salt: %w", err)
		}

		authMsg := &pgproto3.AuthenticationMD5Password{
			Salt: salt,
		}
		c.backend.Send(authMsg)
		if err := c.backend.Flush(); err != nil {
			return fmt.Errorf("failed to send authentication request: %w", err)
		}

		// Store salt in context for the authenticator to use during validation
		c.ctx = context.WithValue(c.ctx, "md5_salt", salt)

	case AuthSCRAM:
		// SCRAM-SHA-256 authentication (Phase 3 - not yet implemented)
		err := FeatureNotSupportedError("SCRAM-SHA-256 authentication")
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return fmt.Errorf("SCRAM authentication not yet implemented")

	default:
		err := InternalError(fmt.Sprintf("unknown authentication method: %v", authMethod))
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return fmt.Errorf("unknown authentication method")
	}

	// Step 2: Receive PasswordMessage from client
	msg, err := c.backend.Receive()
	if err != nil {
		c.logger.Error("failed to receive password message", slog.String("error", err.Error()))
		return fmt.Errorf("failed to receive password message: %w", err)
	}

	passwordMsg, ok := msg.(*pgproto3.PasswordMessage)
	if !ok {
		err := ProtocolViolationError(fmt.Sprintf("expected PasswordMessage, got %T", msg))
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return fmt.Errorf("expected PasswordMessage, got %T", msg)
	}

	c.logger.Debug("received password message")

	// Step 3: Authenticate user with provided credentials
	// Note: Authentication logging is handled within the Authenticate implementation
	remoteAddr := c.conn.RemoteAddr().String()
	authErr := authenticator.Authenticate(c.ctx, c.user, c.database, remoteAddr, []byte(passwordMsg.Password))
	if authErr != nil {
		// Send authentication failure error
		err := AuthError(fmt.Sprintf("authentication failed for user %q", c.user))
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return authErr
	}

	// Step 4: Authorize user for the requested database
	authzErr := authenticator.Authorize(c.user, c.database)
	if authzErr != nil {
		c.logger.Warn("authorization failed",
			slog.String("user", c.user),
			slog.String("database", c.database),
			slog.String("remote_addr", remoteAddr),
			slog.String("error", authzErr.Error()),
		)

		// Send authorization failure error
		err := NewFatalError(SQLStateInsufficientPrivilege,
			fmt.Sprintf("user %q does not have access to database %q", c.user, c.database))
		c.backend.Send(BuildErrorResponse(err))
		c.backend.Flush()
		return authzErr
	}

	// Mark connection as authenticated
	// Note: Authentication success is logged within the Authenticate implementation
	c.authenticated = true

	// Step 4a: Check if user requires 2FA
	if authenticator.Requires2FA(c.user) {
		c.twoFAPending = true
		c.twoFAChallengeID = generateChallengeID()
		c.logger.Info("2FA required for connection",
			slog.String("user", c.user),
			slog.String("challenge_id", c.twoFAChallengeID),
		)

		// Register this pending connection with the server's 2FA manager
		if c.server.pending2FA != nil {
			c.server.pending2FA.Add(c.twoFAChallengeID, c)
		}
	}

	// Step 5: Send AuthenticationOk
	c.backend.Send(&pgproto3.AuthenticationOk{})

	// Step 6: Send ParameterStatus messages
	// These inform the client about server configuration
	c.sendParameterStatus("server_version", "16.0 (ducklingaling)")
	c.sendParameterStatus("server_encoding", "UTF8")
	c.sendParameterStatus("client_encoding", "UTF8")
	c.sendParameterStatus("DateStyle", "ISO, MDY")
	c.sendParameterStatus("TimeZone", "UTC")
	c.sendParameterStatus("integer_datetimes", "on")
	c.sendParameterStatus("standard_conforming_strings", "on")
	c.sendParameterStatus("application_name", "")

	// Step 7: Send BackendKeyData for query cancellation
	// This provides the client with a process ID and secret key
	// that can be used to cancel queries via a CancelRequest
	backendKeyData := &pgproto3.BackendKeyData{
		ProcessID: c.processID,
		SecretKey: c.secretKey,
	}
	c.backend.Send(backendKeyData)

	// Step 8: Send ReadyForQuery to indicate we're ready to receive queries
	readyMsg := &pgproto3.ReadyForQuery{
		TxStatus: byte(TxIdle),
	}
	c.backend.Send(readyMsg)

	// Flush all messages to the client
	if err := c.backend.Flush(); err != nil {
		return fmt.Errorf("failed to flush startup messages: %w", err)
	}

	c.logger.Info("startup sequence complete, connection ready")

	return nil
}

// sendParameterStatus sends a ParameterStatus message to the client.
// This is a helper function used during startup to send server configuration parameters.
func (c *Connection) sendParameterStatus(name, value string) {
	msg := &pgproto3.ParameterStatus{
		Name:  name,
		Value: value,
	}
	c.backend.Send(msg)
}

// authMethodString returns a human-readable string for an AuthMethod.
func authMethodString(method AuthMethod) string {
	switch method {
	case AuthCleartext:
		return "cleartext"
	case AuthMD5:
		return "md5"
	case AuthSCRAM:
		return "scram-sha-256"
	default:
		return fmt.Sprintf("unknown(%d)", method)
	}
}

// generateProcessID generates a unique process ID for this connection.
// In a real implementation, this would use a server-wide counter or similar mechanism.
// For now, we use the connection ID directly.
func generateProcessID() uint32 {
	var buf [4]byte
	rand.Read(buf[:])
	return binary.BigEndian.Uint32(buf[:])
}

// generateSecretKey generates a random secret key for query cancellation.
// This is used in combination with the process ID to identify and cancel queries.
func generateSecretKey() uint32 {
	var buf [4]byte
	rand.Read(buf[:])
	return binary.BigEndian.Uint32(buf[:])
}

// generateChallengeID generates a unique ID for 2FA challenges.
// This ID is used to link database connections to web-based approval flows.
func generateChallengeID() string {
	var buf [16]byte
	rand.Read(buf[:])
	return fmt.Sprintf("%x", buf)
}
