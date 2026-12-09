package pgwire

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// Server represents a PostgreSQL wire protocol server
type Server struct {
	config        *Config
	listener      net.Listener
	authenticator Authenticator
	engine        *engine.Engine

	// Connection tracking
	connections map[uint32]*Connection
	connMu      sync.RWMutex
	nextConnID  uint32

	// 2FA pending connections manager
	pending2FA *Pending2FAManager

	// Lifecycle
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// Logger
	logger *slog.Logger
}

// Config holds server configuration
type Config struct {
	// MaxConnections is the maximum number of concurrent connections
	MaxConnections int
	// ReadTimeout is the timeout for reading from connections
	ReadTimeout time.Duration
	// WriteTimeout is the timeout for writing to connections
	WriteTimeout time.Duration
	// IdleTimeout is the timeout for idle connections
	IdleTimeout time.Duration
}

// DefaultConfig returns a Config with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		MaxConnections: 100,
		ReadTimeout:    30 * time.Second,
		WriteTimeout:   30 * time.Second,
		IdleTimeout:    5 * time.Minute,
	}
}

// NewServer creates a new PostgreSQL wire protocol server
func NewServer(cfg *Config, eng *engine.Engine) *Server {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Server{
		config:      cfg,
		engine:      eng,
		connections: make(map[uint32]*Connection),
		nextConnID:  1,
		pending2FA:  NewPending2FAManager(5 * time.Minute),
		ctx:         ctx,
		cancel:      cancel,
		logger:      slog.Default().With(slog.String("component", "pgwire_server")),
	}
}

// Engine returns the server's engine
func (s *Server) Engine() *engine.Engine {
	return s.engine
}

// Pending2FA returns the pending 2FA manager for connection approval
func (s *Server) Pending2FA() *Pending2FAManager {
	return s.pending2FA
}

// SetAuthenticator sets the authenticator for the server
func (s *Server) SetAuthenticator(auth Authenticator) {
	s.authenticator = auth
}

// ListenAndServe starts the server listening on the specified address
func (s *Server) ListenAndServe(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	s.listener = listener
	defer s.listener.Close()

	fmt.Printf("PostgreSQL wire protocol server listening on %s\n", addr)

	return s.acceptLoop()
}

// acceptLoop handles incoming connections
func (s *Server) acceptLoop() error {
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		default:
		}

		// Set accept deadline to allow checking context periodically
		if tcpListener, ok := s.listener.(*net.TCPListener); ok {
			tcpListener.SetDeadline(time.Now().Add(1 * time.Second))
		}

		conn, err := s.listener.Accept()
		if err != nil {
			// Check if this is a timeout error
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}

			// Check if server is shutting down
			select {
			case <-s.ctx.Done():
				return s.ctx.Err()
			default:
				return fmt.Errorf("accept error: %w", err)
			}
		}

		// Check connection limit before accepting
		s.connMu.RLock()
		currentConnections := len(s.connections)
		if currentConnections >= s.config.MaxConnections {
			s.connMu.RUnlock()

			// Send proper PostgreSQL error before closing
			s.sendConnectionRejectedError(conn)
			conn.Close()

			s.logger.Warn("connection rejected: max connections reached",
				slog.Int("current_connections", currentConnections),
				slog.Int("max_connections", s.config.MaxConnections),
			)
			continue
		}
		s.connMu.RUnlock()

		// Handle connection in a new goroutine
		s.wg.Add(1)
		go s.handleConnection(conn)
	}
}

// handleConnection processes a single client connection
func (s *Server) handleConnection(netConn net.Conn) {
	defer s.wg.Done()

	// Get next connection ID
	s.connMu.Lock()
	connID := s.nextConnID
	s.nextConnID++
	s.connMu.Unlock()

	// Apply TCP socket tuning for better performance
	if tcpConn, ok := netConn.(*net.TCPConn); ok {
		// Disable Nagle's algorithm for lower latency
		if err := tcpConn.SetNoDelay(true); err != nil {
			s.logger.Warn("failed to set TCP NoDelay",
				slog.Uint64("conn_id", uint64(connID)),
				slog.String("error", err.Error()),
			)
		}

		// Enable TCP keep-alive to detect dead connections
		if err := tcpConn.SetKeepAlive(true); err != nil {
			s.logger.Warn("failed to set TCP KeepAlive",
				slog.Uint64("conn_id", uint64(connID)),
				slog.String("error", err.Error()),
			)
		}

		// Set keep-alive period to 30 seconds
		if err := tcpConn.SetKeepAlivePeriod(30 * time.Second); err != nil {
			s.logger.Warn("failed to set TCP KeepAlive period",
				slog.Uint64("conn_id", uint64(connID)),
				slog.String("error", err.Error()),
			)
		}

		// Set read buffer to 64KB
		if err := tcpConn.SetReadBuffer(64 * 1024); err != nil {
			s.logger.Warn("failed to set TCP read buffer",
				slog.Uint64("conn_id", uint64(connID)),
				slog.String("error", err.Error()),
			)
		}

		// Set write buffer to 64KB
		if err := tcpConn.SetWriteBuffer(64 * 1024); err != nil {
			s.logger.Warn("failed to set TCP write buffer",
				slog.Uint64("conn_id", uint64(connID)),
				slog.String("error", err.Error()),
			)
		}
	}

	// Create connection wrapper
	conn := NewConnection(s, netConn, connID)

	// Track connection
	s.addConnection(conn)
	defer s.removeConnection(conn)

	// Increment connection metrics
	metrics.GlobalMetrics.IncConnections()
	defer metrics.GlobalMetrics.DecConnections()

	// Set initial timeouts
	if s.config.ReadTimeout > 0 {
		netConn.SetReadDeadline(time.Now().Add(s.config.ReadTimeout))
	}

	s.logger.Info("new connection accepted",
		slog.Uint64("conn_id", uint64(connID)),
		slog.String("remote_addr", netConn.RemoteAddr().String()),
		slog.Int64("active_connections", metrics.GlobalMetrics.ConnectionsActive),
		slog.Int64("total_connections", metrics.GlobalMetrics.ConnectionsTotal),
	)

	// Handle the connection protocol
	if err := conn.Handle(); err != nil {
		s.logger.Error("connection error",
			slog.Uint64("conn_id", uint64(connID)),
			slog.String("remote_addr", netConn.RemoteAddr().String()),
			slog.String("error", err.Error()),
		)
	}
}

// addConnection adds a connection to the tracking map
func (s *Server) addConnection(conn *Connection) {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	s.connections[conn.ID] = conn
}

// removeConnection removes a connection from the tracking map
func (s *Server) removeConnection(conn *Connection) {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	delete(s.connections, conn.ID)
}

// sendConnectionRejectedError sends a PostgreSQL error message when max connections is reached
func (s *Server) sendConnectionRejectedError(conn net.Conn) {
	// Create a minimal backend to send the error
	backend := pgproto3.NewBackend(conn, conn)

	// Send ErrorResponse with SQLSTATE 53300 (too_many_connections)
	errMsg := &pgproto3.ErrorResponse{
		Severity: "FATAL",
		Code:     "53300", // too_many_connections
		Message:  fmt.Sprintf("sorry, too many clients already (max: %d)", s.config.MaxConnections),
	}

	backend.Send(errMsg)
	backend.Flush()
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down server")

	// Cancel server context to stop accepting new connections
	s.cancel()

	// Close the listener to stop accepting
	if s.listener != nil {
		s.listener.Close()
	}

	// Close all active connections
	s.connMu.Lock()
	for _, conn := range s.connections {
		conn.Close()
	}
	s.connMu.Unlock()

	// Wait for all handlers to complete or context to expire
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		s.logger.Info("server shutdown complete")
		return nil
	case <-ctx.Done():
		return fmt.Errorf("shutdown timeout: %w", ctx.Err())
	}
}

// Close immediately closes the server and all connections
func (s *Server) Close() error {
	s.cancel()

	if s.listener != nil {
		s.listener.Close()
	}

	s.connMu.Lock()
	for _, conn := range s.connections {
		conn.Close()
	}
	s.connMu.Unlock()

	return nil
}

// ConnectionCount returns the current number of active connections
func (s *Server) ConnectionCount() int {
	s.connMu.RLock()
	defer s.connMu.RUnlock()
	return len(s.connections)
}

// ConnectionInfo holds information about an active connection
type ConnectionInfo struct {
	ID           uint32    `json:"id"`
	Username     string    `json:"username"`
	Database     string    `json:"database"`
	RemoteAddr   string    `json:"remote_addr"`
	ConnectedAt  time.Time `json:"connected_at"`
	LastActivity time.Time `json:"last_activity"`
	CurrentQuery string    `json:"current_query"`
	TxState      string    `json:"tx_state"`
	TwoFAPending bool      `json:"two_fa_pending"`
}

// ListConnections returns information about all active connections
func (s *Server) ListConnections() []ConnectionInfo {
	s.connMu.RLock()
	defer s.connMu.RUnlock()

	result := make([]ConnectionInfo, 0, len(s.connections))
	for _, conn := range s.connections {
		info := ConnectionInfo{
			ID:           conn.ID,
			Username:     conn.user,
			Database:     conn.database,
			RemoteAddr:   conn.conn.RemoteAddr().String(),
			ConnectedAt:  conn.connectedAt,
			LastActivity: conn.GetLastActivity(),
			CurrentQuery: conn.GetCurrentQuery(),
			TxState:      string(conn.GetTxState()),
			TwoFAPending: conn.twoFAPending,
		}
		result = append(result, info)
	}

	return result
}

// KillConnection terminates a connection by ID
func (s *Server) KillConnection(connID uint32) error {
	s.connMu.RLock()
	conn, exists := s.connections[connID]
	s.connMu.RUnlock()

	if !exists {
		return fmt.Errorf("connection %d not found", connID)
	}

	s.logger.Info("killing connection",
		slog.Uint64("conn_id", uint64(connID)),
		slog.String("user", conn.user),
		slog.String("remote_addr", conn.conn.RemoteAddr().String()),
	)

	// Close the connection
	conn.Close()

	return nil
}
