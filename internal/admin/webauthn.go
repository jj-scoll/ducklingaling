package admin

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jj-scoll/ducklingaling/internal/config"
)

// WebAuthnUser implements webauthn.User interface for our config.User
type WebAuthnUser struct {
	user *config.User
}

// WebAuthnID returns the user's unique ID (username as bytes)
func (u *WebAuthnUser) WebAuthnID() []byte {
	return []byte(u.user.Username)
}

// WebAuthnName returns the user's username
func (u *WebAuthnUser) WebAuthnName() string {
	return u.user.Username
}

// WebAuthnDisplayName returns a display name for the user
func (u *WebAuthnUser) WebAuthnDisplayName() string {
	return u.user.Username
}

// WebAuthnCredentials returns the user's registered WebAuthn credentials
func (u *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	creds := make([]webauthn.Credential, 0, len(u.user.WebAuthnCreds))
	for _, c := range u.user.WebAuthnCreds {
		credID, _ := base64.StdEncoding.DecodeString(c.ID)
		pubKey, _ := base64.StdEncoding.DecodeString(c.PublicKey)
		aaguid, _ := base64.StdEncoding.DecodeString(c.AAGUID)

		creds = append(creds, webauthn.Credential{
			ID:              credID,
			PublicKey:       pubKey,
			AttestationType: c.AttestationType,
			Authenticator: webauthn.Authenticator{
				AAGUID:    aaguid,
				SignCount: c.SignCount,
			},
		})
	}
	return creds
}

// WebAuthnIcon returns an icon URL (not used but required by interface)
func (u *WebAuthnUser) WebAuthnIcon() string {
	return ""
}

// webAuthnSessions stores pending registration/login sessions
type webAuthnSessions struct {
	mu       sync.RWMutex
	sessions map[string]*webauthn.SessionData
}

func newWebAuthnSessions() *webAuthnSessions {
	return &webAuthnSessions{
		sessions: make(map[string]*webauthn.SessionData),
	}
}

func (s *webAuthnSessions) Set(username string, session *webauthn.SessionData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[username] = session
}

func (s *webAuthnSessions) Get(username string) *webauthn.SessionData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[username]
}

func (s *webAuthnSessions) Delete(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, username)
}

// initWebAuthn initializes the WebAuthn configuration
func (s *AdminServer) initWebAuthn() error {
	// Get the host from config or use default
	rpID := s.config.Server.Host
	if rpID == "" || rpID == "0.0.0.0" {
		rpID = "localhost"
	}

	// Determine the origin based on admin port
	origin := fmt.Sprintf("http://%s:%d", rpID, s.config.Admin.Port)

	wconfig := &webauthn.Config{
		RPDisplayName: "DuckLingALing Admin",
		RPID:          rpID,
		RPOrigins:     []string{origin},
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    time.Minute * 2,
				TimeoutUVD: time.Minute * 2,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    time.Minute * 2,
				TimeoutUVD: time.Minute * 2,
			},
		},
	}

	w, err := webauthn.New(wconfig)
	if err != nil {
		return fmt.Errorf("failed to create webauthn: %w", err)
	}

	s.webAuthn = w
	s.webAuthnSessions = newWebAuthnSessions()
	return nil
}

// webAuthnRegisterBeginHandler starts the WebAuthn registration process
func (s *AdminServer) webAuthnRegisterBeginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the logged-in user
	username := s.getSessionUsername(r)
	if username == "" {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	// Load user from config
	user, err := s.loadUserByUsername(username)
	if err != nil {
		slog.Error("Failed to load user for WebAuthn registration", "error", err, "username", username)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Generate registration options with discoverable credential (passkey) support
	residentKey := protocol.ResidentKeyRequirementRequired
	options, session, err := s.webAuthn.BeginRegistration(
		webAuthnUser,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: protocol.CrossPlatform,
			UserVerification:        protocol.VerificationPreferred,
			ResidentKey:             residentKey,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		slog.Error("Failed to begin WebAuthn registration", "error", err)
		http.Error(w, "Failed to start registration", http.StatusInternalServerError)
		return
	}

	// Store session for verification
	s.webAuthnSessions.Set(username, session)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(options)
}

// webAuthnRegisterFinishHandler completes the WebAuthn registration process
func (s *AdminServer) webAuthnRegisterFinishHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the logged-in user
	username := s.getSessionUsername(r)
	if username == "" {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	// Get the pending session
	session := s.webAuthnSessions.Get(username)
	if session == nil {
		http.Error(w, "No pending registration", http.StatusBadRequest)
		return
	}

	// Load user
	user, err := s.loadUserByUsername(username)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Parse and verify the response
	credential, err := s.webAuthn.FinishRegistration(webAuthnUser, *session, r)
	if err != nil {
		slog.Error("Failed to finish WebAuthn registration", "error", err)
		http.Error(w, "Registration failed: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Clean up session
	s.webAuthnSessions.Delete(username)

	// Parse key name from request body
	var reqBody struct {
		KeyName string `json:"keyName"`
	}
	// Try to get key name, default if not provided
	keyName := "Security Key"
	if r.URL.Query().Get("name") != "" {
		keyName = r.URL.Query().Get("name")
	}

	// Create credential config
	newCred := config.WebAuthnCredential{
		ID:              base64.StdEncoding.EncodeToString(credential.ID),
		PublicKey:       base64.StdEncoding.EncodeToString(credential.PublicKey),
		AttestationType: credential.AttestationType,
		AAGUID:          base64.StdEncoding.EncodeToString(credential.Authenticator.AAGUID),
		SignCount:       credential.Authenticator.SignCount,
		Name:            keyName,
		CreatedAt:       time.Now().Format(time.RFC3339),
	}

	// Save credential to user config
	if err := s.addWebAuthnCredential(username, newCred); err != nil {
		slog.Error("Failed to save WebAuthn credential", "error", err)
		http.Error(w, "Failed to save credential", http.StatusInternalServerError)
		return
	}

	slog.Info("WebAuthn credential registered", "username", username, "keyName", keyName)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Security key registered successfully",
		"keyName": reqBody.KeyName,
	})
}

// webAuthnLoginBeginHandler starts the WebAuthn login challenge
func (s *AdminServer) webAuthnLoginBeginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var reqBody struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Load user
	user, err := s.loadUserByUsername(reqBody.Username)
	if err != nil || len(user.WebAuthnCreds) == 0 {
		http.Error(w, "User not found or no security keys registered", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Generate login options
	options, session, err := s.webAuthn.BeginLogin(webAuthnUser)
	if err != nil {
		slog.Error("Failed to begin WebAuthn login", "error", err)
		http.Error(w, "Failed to start login", http.StatusInternalServerError)
		return
	}

	// Store session for verification
	s.webAuthnSessions.Set(reqBody.Username, session)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(options)
}

// webAuthnLoginFinishHandler completes the WebAuthn login verification
func (s *AdminServer) webAuthnLoginFinishHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	username := r.URL.Query().Get("username")
	if username == "" {
		http.Error(w, "Username required", http.StatusBadRequest)
		return
	}

	// Get the pending session
	session := s.webAuthnSessions.Get(username)
	if session == nil {
		http.Error(w, "No pending login challenge", http.StatusBadRequest)
		return
	}

	// Load user
	user, err := s.loadUserByUsername(username)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Verify the response
	credential, err := s.webAuthn.FinishLogin(webAuthnUser, *session, r)
	if err != nil {
		slog.Error("Failed to finish WebAuthn login", "error", err, "username", username)
		http.Error(w, "Login failed: "+err.Error(), http.StatusUnauthorized)
		return
	}

	// Clean up session
	s.webAuthnSessions.Delete(username)

	// Update sign count
	if err := s.updateWebAuthnSignCount(username, credential.ID, credential.Authenticator.SignCount); err != nil {
		slog.Warn("Failed to update sign count", "error", err)
	}

	// Get user role for session
	user, userErr := s.loadUserByUsername(username)
	userRole := "admin"
	if userErr == nil && user != nil {
		userRole = user.GetRole()
	}

	// Create login session
	sessionID := s.sessions.Create(username, userRole, r.RemoteAddr)

	slog.Info("WebAuthn login successful", "username", username, "ip", r.RemoteAddr)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"sessionID": sessionID,
	})
}

// loadUserByUsername loads a user from the database or users config file
func (s *AdminServer) loadUserByUsername(username string) (*config.User, error) {
	// Use database-backed store if available
	if s.configStore != nil {
		return s.configStore.GetUser(username)
	}

	// Fall back to file-based storage
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return nil, err
	}

	for i := range usersConfig.Users {
		if usersConfig.Users[i].Username == username {
			return &usersConfig.Users[i], nil
		}
	}

	return nil, fmt.Errorf("user not found: %s", username)
}

// addWebAuthnCredential adds a WebAuthn credential to a user
func (s *AdminServer) addWebAuthnCredential(username string, cred config.WebAuthnCredential) error {
	// Use database-backed store if available
	if s.configStore != nil {
		user, err := s.configStore.GetUser(username)
		if err != nil {
			return err
		}
		if user == nil {
			return fmt.Errorf("user not found: %s", username)
		}
		user.WebAuthnCreds = append(user.WebAuthnCreds, cred)
		user.WebAuthnEnabled = true
		return s.configStore.SaveUser(user)
	}

	// Fall back to file-based storage
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return err
	}

	for i := range usersConfig.Users {
		if usersConfig.Users[i].Username == username {
			usersConfig.Users[i].WebAuthnCreds = append(usersConfig.Users[i].WebAuthnCreds, cred)
			usersConfig.Users[i].WebAuthnEnabled = true
			return config.SaveUsers(s.config.Auth.UsersFile, usersConfig)
		}
	}

	return fmt.Errorf("user not found: %s", username)
}

// updateWebAuthnSignCount updates the sign count for a credential
func (s *AdminServer) updateWebAuthnSignCount(username string, credID []byte, signCount uint32) error {
	credIDStr := base64.StdEncoding.EncodeToString(credID)

	// Use database-backed store if available
	if s.configStore != nil {
		user, err := s.configStore.GetUser(username)
		if err != nil {
			return err
		}
		if user == nil {
			return nil // User not found, silently ignore
		}
		for i := range user.WebAuthnCreds {
			if user.WebAuthnCreds[i].ID == credIDStr {
				user.WebAuthnCreds[i].SignCount = signCount
				return s.configStore.SaveUser(user)
			}
		}
		return nil
	}

	// Fall back to file-based storage
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return err
	}

	for i := range usersConfig.Users {
		if usersConfig.Users[i].Username == username {
			for j := range usersConfig.Users[i].WebAuthnCreds {
				if usersConfig.Users[i].WebAuthnCreds[j].ID == credIDStr {
					usersConfig.Users[i].WebAuthnCreds[j].SignCount = signCount
					return config.SaveUsers(s.config.Auth.UsersFile, usersConfig)
				}
			}
		}
	}

	return nil
}

// removeWebAuthnCredential removes a WebAuthn credential from a user
func (s *AdminServer) removeWebAuthnCredential(username string, credID string) error {
	// Use database-backed store if available
	if s.configStore != nil {
		user, err := s.configStore.GetUser(username)
		if err != nil {
			return err
		}
		if user == nil {
			return fmt.Errorf("user not found: %s", username)
		}
		newCreds := make([]config.WebAuthnCredential, 0)
		for _, c := range user.WebAuthnCreds {
			if c.ID != credID {
				newCreds = append(newCreds, c)
			}
		}
		user.WebAuthnCreds = newCreds
		// Disable 2FA if no credentials left
		if len(newCreds) == 0 {
			user.WebAuthnEnabled = false
		}
		return s.configStore.SaveUser(user)
	}

	// Fall back to file-based storage
	usersConfig, err := config.LoadUsers(s.config.Auth.UsersFile)
	if err != nil {
		return err
	}

	for i := range usersConfig.Users {
		if usersConfig.Users[i].Username == username {
			newCreds := make([]config.WebAuthnCredential, 0)
			for _, c := range usersConfig.Users[i].WebAuthnCreds {
				if c.ID != credID {
					newCreds = append(newCreds, c)
				}
			}
			usersConfig.Users[i].WebAuthnCreds = newCreds
			// Disable 2FA if no credentials left
			if len(newCreds) == 0 {
				usersConfig.Users[i].WebAuthnEnabled = false
			}
			return config.SaveUsers(s.config.Auth.UsersFile, usersConfig)
		}
	}

	return fmt.Errorf("user not found: %s", username)
}

// PendingConnectionInfo represents a pending connection for the template
type PendingConnectionInfo struct {
	Username   string
	Database   string
	RemoteAddr string
	ExpiresIn  string
}

// approveConnectionHandler displays the connection approval page
func (s *AdminServer) approveConnectionHandler(w http.ResponseWriter, r *http.Request) {
	challengeID := r.URL.Query().Get("challenge")

	// Get username from session
	username := s.getSessionUsername(r)

	data := map[string]interface{}{
		"ActivePage":   "security",
		"PageTitle":    "Approve Connection",
		"PageSubtitle": "Verify your identity to approve this database connection",
		"Username":     username,
		"ChallengeID":  challengeID,
	}

	if challengeID == "" {
		data["Error"] = "No challenge ID provided"
	} else if s.pgwire == nil {
		data["Error"] = "Connection approval not available"
	} else {
		// Look up the pending connection
		pending := s.pgwire.Pending2FA().Get(challengeID)
		if pending == nil {
			data["Error"] = "Connection not found or expired"
		} else {
			// Calculate time remaining
			remaining := time.Until(pending.ExpiresAt)
			expiresIn := "expired"
			if remaining > 0 {
				if remaining > time.Minute {
					expiresIn = fmt.Sprintf("%d minutes", int(remaining.Minutes()))
				} else {
					expiresIn = fmt.Sprintf("%d seconds", int(remaining.Seconds()))
				}
			}

			data["PendingConnection"] = PendingConnectionInfo{
				Username:   pending.Username,
				Database:   pending.Database,
				RemoteAddr: pending.RemoteAddr,
				ExpiresIn:  expiresIn,
			}
		}
	}

	err := s.templates["approve-connection.html"].ExecuteTemplate(w, "approve-connection.html", data)
	if err != nil {
		slog.Error("Failed to render approve-connection page", "error", err)
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
	}
}

// webAuthnApproveBeginHandler starts the WebAuthn challenge for connection approval
func (s *AdminServer) webAuthnApproveBeginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	challengeID := r.URL.Query().Get("challenge")
	if challengeID == "" {
		http.Error(w, "Challenge ID required", http.StatusBadRequest)
		return
	}

	if s.pgwire == nil {
		http.Error(w, "Connection approval not available", http.StatusServiceUnavailable)
		return
	}

	// Get the pending connection
	pending := s.pgwire.Pending2FA().Get(challengeID)
	if pending == nil {
		http.Error(w, "Connection not found or expired", http.StatusNotFound)
		return
	}

	// Load the user who owns the pending connection
	user, err := s.loadUserByUsername(pending.Username)
	if err != nil || len(user.WebAuthnCreds) == 0 {
		http.Error(w, "User not found or no security keys registered", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Generate login options for verification
	options, session, err := s.webAuthn.BeginLogin(webAuthnUser)
	if err != nil {
		slog.Error("Failed to begin WebAuthn approval", "error", err)
		http.Error(w, "Failed to start verification", http.StatusInternalServerError)
		return
	}

	// Store session using the challenge ID as key
	s.webAuthnSessions.Set("approve:"+challengeID, session)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(options)
}

// webAuthnApproveFinishHandler completes the WebAuthn verification and approves the connection
func (s *AdminServer) webAuthnApproveFinishHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	challengeID := r.URL.Query().Get("challenge")
	if challengeID == "" {
		http.Error(w, "Challenge ID required", http.StatusBadRequest)
		return
	}

	if s.pgwire == nil {
		http.Error(w, "Connection approval not available", http.StatusServiceUnavailable)
		return
	}

	// Get the pending connection
	pending := s.pgwire.Pending2FA().Get(challengeID)
	if pending == nil {
		http.Error(w, "Connection not found or expired", http.StatusNotFound)
		return
	}

	// Get the pending session
	session := s.webAuthnSessions.Get("approve:" + challengeID)
	if session == nil {
		http.Error(w, "No pending verification challenge", http.StatusBadRequest)
		return
	}

	// Load user
	user, err := s.loadUserByUsername(pending.Username)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Verify the response
	credential, err := s.webAuthn.FinishLogin(webAuthnUser, *session, r)
	if err != nil {
		slog.Error("Failed to finish WebAuthn approval", "error", err, "username", pending.Username)
		http.Error(w, "Verification failed: "+err.Error(), http.StatusUnauthorized)
		return
	}

	// Clean up session
	s.webAuthnSessions.Delete("approve:" + challengeID)

	// Update sign count
	if err := s.updateWebAuthnSignCount(pending.Username, credential.ID, credential.Authenticator.SignCount); err != nil {
		slog.Warn("Failed to update sign count", "error", err)
	}

	// Approve the connection!
	if !s.pgwire.Pending2FA().Approve(challengeID) {
		http.Error(w, "Failed to approve connection", http.StatusInternalServerError)
		return
	}

	slog.Info("Database connection approved via WebAuthn",
		"username", pending.Username,
		"database", pending.Database,
		"remote_addr", pending.RemoteAddr,
	)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Connection approved",
	})
}

// webAuthnPasskeyBeginHandler starts passwordless login with discoverable credentials
func (s *AdminServer) webAuthnPasskeyBeginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// For discoverable credentials, we don't specify allowCredentials
	// The authenticator will present all credentials for this RP
	options, session, err := s.webAuthn.BeginDiscoverableLogin()
	if err != nil {
		slog.Error("Failed to begin passkey login", "error", err)
		http.Error(w, "Failed to start passkey login", http.StatusInternalServerError)
		return
	}

	// Store session with a fixed key since we don't know the user yet
	s.webAuthnSessions.Set("passkey_login", session)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(options)
}

// webAuthnPasskeyFinishHandler completes passwordless login
func (s *AdminServer) webAuthnPasskeyFinishHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the pending session
	session := s.webAuthnSessions.Get("passkey_login")
	if session == nil {
		http.Error(w, "No pending passkey login", http.StatusBadRequest)
		return
	}

	// Parse the response to get userHandle
	parsedResponse, err := protocol.ParseCredentialRequestResponse(r)
	if err != nil {
		slog.Error("Failed to parse passkey response", "error", err)
		http.Error(w, "Invalid response", http.StatusBadRequest)
		return
	}

	// The userHandle contains the username (we set it as WebAuthnID)
	if parsedResponse.Response.UserHandle == nil || len(parsedResponse.Response.UserHandle) == 0 {
		http.Error(w, "No user handle in response - credential may not be discoverable", http.StatusBadRequest)
		return
	}

	username := string(parsedResponse.Response.UserHandle)

	// Load the user
	user, err := s.loadUserByUsername(username)
	if err != nil {
		slog.Error("Failed to load user from passkey", "error", err, "username", username)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	webAuthnUser := &WebAuthnUser{user: user}

	// Verify the credential
	credential, err := s.webAuthn.ValidateDiscoverableLogin(
		func(rawID, userHandle []byte) (webauthn.User, error) {
			uname := string(userHandle)
			u, err := s.loadUserByUsername(uname)
			if err != nil {
				return nil, err
			}
			return &WebAuthnUser{user: u}, nil
		},
		*session,
		parsedResponse,
	)
	if err != nil {
		slog.Error("Failed to validate passkey", "error", err, "username", username)
		http.Error(w, "Passkey verification failed: "+err.Error(), http.StatusUnauthorized)
		return
	}

	// Clean up session
	s.webAuthnSessions.Delete("passkey_login")

	// Update sign count
	if err := s.updateWebAuthnSignCount(username, credential.ID, credential.Authenticator.SignCount); err != nil {
		slog.Warn("Failed to update sign count", "error", err)
	}

	// Get user role for session
	user, userErr := s.loadUserByUsername(username)
	userRole := "admin"
	if userErr == nil && user != nil {
		userRole = user.GetRole()
	}

	// Create login session
	sessionID := s.sessions.Create(webAuthnUser.WebAuthnName(), userRole, r.RemoteAddr)

	slog.Info("Passkey login successful", "username", username, "ip", r.RemoteAddr)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"sessionID": sessionID,
	})
}
