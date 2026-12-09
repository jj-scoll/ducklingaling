package pgwire

import (
	"sync"
	"time"
)

// Pending2FAConnection represents a connection waiting for 2FA approval
type Pending2FAConnection struct {
	ChallengeID string
	Connection  *Connection
	Username    string
	Database    string
	RemoteAddr  string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// Pending2FAManager manages connections waiting for 2FA approval
type Pending2FAManager struct {
	pending map[string]*Pending2FAConnection
	mu      sync.RWMutex
	timeout time.Duration
}

// NewPending2FAManager creates a new pending 2FA manager
func NewPending2FAManager(timeout time.Duration) *Pending2FAManager {
	if timeout == 0 {
		timeout = 5 * time.Minute // Default 5 minute timeout
	}
	mgr := &Pending2FAManager{
		pending: make(map[string]*Pending2FAConnection),
		timeout: timeout,
	}
	// Start background cleanup
	go mgr.cleanupLoop()
	return mgr
}

// Add registers a connection as pending 2FA verification
func (m *Pending2FAManager) Add(challengeID string, conn *Connection) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	m.pending[challengeID] = &Pending2FAConnection{
		ChallengeID: challengeID,
		Connection:  conn,
		Username:    conn.user,
		Database:    conn.database,
		RemoteAddr:  conn.conn.RemoteAddr().String(),
		CreatedAt:   now,
		ExpiresAt:   now.Add(m.timeout),
	}
}

// Get retrieves a pending connection by challenge ID
func (m *Pending2FAManager) Get(challengeID string) *Pending2FAConnection {
	m.mu.RLock()
	defer m.mu.RUnlock()

	pending, exists := m.pending[challengeID]
	if !exists {
		return nil
	}

	// Check if expired
	if time.Now().After(pending.ExpiresAt) {
		return nil
	}

	return pending
}

// Approve marks a connection as 2FA verified and removes it from pending
func (m *Pending2FAManager) Approve(challengeID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	pending, exists := m.pending[challengeID]
	if !exists {
		return false
	}

	// Check if expired
	if time.Now().After(pending.ExpiresAt) {
		delete(m.pending, challengeID)
		return false
	}

	// Clear the 2FA pending state on the connection
	if pending.Connection != nil {
		pending.Connection.twoFAPending = false
		pending.Connection.twoFAChallengeID = ""
	}

	delete(m.pending, challengeID)
	return true
}

// Remove removes a pending connection (e.g., when connection is closed)
func (m *Pending2FAManager) Remove(challengeID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pending, challengeID)
}

// List returns all pending connections (for admin UI)
func (m *Pending2FAManager) List() []*Pending2FAConnection {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := time.Now()
	result := make([]*Pending2FAConnection, 0, len(m.pending))
	for _, p := range m.pending {
		if now.Before(p.ExpiresAt) {
			result = append(result, p)
		}
	}
	return result
}

// cleanupLoop removes expired pending connections
func (m *Pending2FAManager) cleanupLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		m.cleanup()
	}
}

func (m *Pending2FAManager) cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for id, p := range m.pending {
		if now.After(p.ExpiresAt) {
			delete(m.pending, id)
		}
	}
}
