package admin

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// Session represents an authenticated user session
type Session struct {
	ID        string
	Username  string
	Role      string // User role: "admin" or "viewer"
	IPAddress string
	CreatedAt time.Time
	LastSeen  time.Time
}

// SessionStore manages active user sessions
type SessionStore struct {
	mu          sync.RWMutex
	sessions    map[string]*Session
	timeout     time.Duration
	ticker      *time.Ticker
	stopCleanup chan struct{}
}

// NewSessionStore creates a new session store with the given timeout
func NewSessionStore(timeout time.Duration) *SessionStore {
	return &SessionStore{
		sessions:    make(map[string]*Session),
		timeout:     timeout,
		stopCleanup: make(chan struct{}),
	}
}

// generateSecureID generates a cryptographically secure session ID
func generateSecureID() (string, error) {
	bytes := make([]byte, 32)
	_, err := rand.Read(bytes)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

// Create creates a new session for the given username and returns the session ID
func (s *SessionStore) Create(username, role, ipAddress string) string {
	id, err := generateSecureID()
	if err != nil {
		// In case of error, generate a fallback ID (should rarely happen)
		// In production, you might want to handle this differently
		id = base64.URLEncoding.EncodeToString([]byte(username + time.Now().String()))
	}

	now := time.Now()
	session := &Session{
		ID:        id,
		Username:  username,
		Role:      role,
		IPAddress: ipAddress,
		CreatedAt: now,
		LastSeen:  now,
	}

	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()

	return id
}

// Get retrieves a session by ID, returning nil if not found or expired
func (s *SessionStore) Get(id string) *Session {
	s.mu.RLock()
	session, exists := s.sessions[id]
	s.mu.RUnlock()

	if !exists {
		return nil
	}

	// Check if session is expired
	if session.LastSeen.Add(s.timeout).Before(time.Now()) {
		// Session is expired, remove it
		s.Delete(id)
		return nil
	}

	return session
}

// Delete removes a session by ID
func (s *SessionStore) Delete(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

// Touch updates the LastSeen timestamp for a session
func (s *SessionStore) Touch(id string) {
	s.mu.Lock()
	if session, exists := s.sessions[id]; exists {
		session.LastSeen = time.Now()
	}
	s.mu.Unlock()
}

// Cleanup removes all expired sessions
func (s *SessionStore) Cleanup() {
	now := time.Now()
	s.mu.Lock()
	for id, session := range s.sessions {
		if session.LastSeen.Add(s.timeout).Before(now) {
			delete(s.sessions, id)
		}
	}
	s.mu.Unlock()
}

// StartCleanup starts a background goroutine that periodically cleans up expired sessions
func (s *SessionStore) StartCleanup(interval time.Duration) {
	s.ticker = time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-s.ticker.C:
				s.Cleanup()
			case <-s.stopCleanup:
				return
			}
		}
	}()
}

// StopCleanup stops the background cleanup goroutine
func (s *SessionStore) StopCleanup() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.stopCleanup)
}

// GetAllSessions returns a list of all active sessions
func (s *SessionStore) GetAllSessions() []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sessions := make([]*Session, 0, len(s.sessions))
	now := time.Now()

	for _, session := range s.sessions {
		// Only include non-expired sessions
		if !session.LastSeen.Add(s.timeout).Before(now) {
			sessions = append(sessions, session)
		}
	}

	return sessions
}

// DeleteAllExcept removes all sessions except the one with the given ID
func (s *SessionStore) DeleteAllExcept(keepID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for id := range s.sessions {
		if id != keepID {
			delete(s.sessions, id)
			count++
		}
	}

	return count
}
