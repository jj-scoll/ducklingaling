// Package loadtest provides load testing utilities for ducklingaling.
// This package contains shared types and functions used by both the
// load test CLI tool and the test suite.
package loadtest

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// =============================================================================
// Configuration
// =============================================================================

// Config holds load test configuration
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string

	// Load test parameters
	Clients   int           // Number of concurrent clients
	Duration  time.Duration // Test duration
	RampUp    time.Duration // Ramp-up period for gradual client addition
	ThinkTime time.Duration // Simulated think time between queries
}

// DefaultConfig returns default load test configuration
func DefaultConfig() Config {
	return Config{
		Host:      getEnvOrDefault("DUCKLINGALING_TEST_HOST", "127.0.0.1"),
		Port:      getEnvInt("DUCKLINGALING_TEST_PORT", 5432),
		User:      getEnvOrDefault("DUCKLINGALING_TEST_USER", "admin"),
		Password:  getEnvOrDefault("DUCKLINGALING_TEST_PASSWORD", "admin"),
		Database:  getEnvOrDefault("DUCKLINGALING_TEST_DATABASE", "main"),
		Clients:   getEnvInt("LOADTEST_CLIENTS", 10),
		Duration:  getEnvDuration("LOADTEST_DURATION", 30*time.Second),
		RampUp:    getEnvDuration("LOADTEST_RAMPUP", 5*time.Second),
		ThinkTime: getEnvDuration("LOADTEST_THINKTIME", 0),
	}
}

// ConnString returns a PostgreSQL connection string
func (c Config) ConnString() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		c.User, c.Password, c.Host, c.Port, c.Database)
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return time.Duration(i) * time.Second
		}
	}
	return defaultValue
}

// =============================================================================
// Metrics Collection
// =============================================================================

// Metrics tracks load test statistics
type Metrics struct {
	TotalQueries  int64
	TotalErrors   int64
	TotalDuration int64 // nanoseconds

	mu           sync.Mutex
	latencies    []time.Duration
	errorSamples []string // Sample of unique errors for debugging
}

// NewMetrics creates a new Metrics instance
func NewMetrics() *Metrics {
	return &Metrics{
		latencies:    make([]time.Duration, 0, 100000),
		errorSamples: make([]string, 0, 10),
	}
}

// RecordQuery records a query execution
func (m *Metrics) RecordQuery(duration time.Duration, err error) {
	atomic.AddInt64(&m.TotalQueries, 1)
	atomic.AddInt64(&m.TotalDuration, int64(duration))

	if err != nil {
		atomic.AddInt64(&m.TotalErrors, 1)
	}

	m.mu.Lock()
	m.latencies = append(m.latencies, duration)
	// Capture unique error samples (up to 10) for debugging
	if err != nil && len(m.errorSamples) < 10 {
		errStr := err.Error()
		// Check if this error is already captured
		isNew := true
		for _, existing := range m.errorSamples {
			if existing == errStr {
				isNew = false
				break
			}
		}
		if isNew {
			m.errorSamples = append(m.errorSamples, errStr)
		}
	}
	m.mu.Unlock()
}

// Report generates a summary report
func (m *Metrics) Report(testDuration time.Duration) string {
	queries := atomic.LoadInt64(&m.TotalQueries)
	errors := atomic.LoadInt64(&m.TotalErrors)

	m.mu.Lock()
	latencies := make([]time.Duration, len(m.latencies))
	copy(latencies, m.latencies)
	errorSamples := make([]string, len(m.errorSamples))
	copy(errorSamples, m.errorSamples)
	m.mu.Unlock()

	// Sort for percentile calculation
	sort.Slice(latencies, func(i, j int) bool {
		return latencies[i] < latencies[j]
	})

	throughput := float64(queries) / testDuration.Seconds()
	errorRate := float64(0)
	if queries > 0 {
		errorRate = float64(errors) / float64(queries) * 100
	}

	var p50, p95, p99, avg time.Duration
	if len(latencies) > 0 {
		p50 = latencies[len(latencies)*50/100]
		p95 = latencies[len(latencies)*95/100]
		p99 = latencies[len(latencies)*99/100]

		var total time.Duration
		for _, l := range latencies {
			total += l
		}
		avg = total / time.Duration(len(latencies))
	}

	report := fmt.Sprintf(`
================================================================================
Load Test Results
================================================================================
Total Queries:     %d
Total Errors:      %d
Error Rate:        %.2f%%
Throughput:        %.2f queries/second

Latency Percentiles:
  Average:         %v
  P50 (median):    %v
  P95:             %v
  P99:             %v
`, queries, errors, errorRate, throughput, avg, p50, p95, p99)

	// Add error samples if any
	if len(errorSamples) > 0 {
		report += "\nError Samples:\n"
		for i, errStr := range errorSamples {
			// Truncate long errors for readability
			if len(errStr) > 200 {
				errStr = errStr[:200] + "..."
			}
			report += fmt.Sprintf("  %d. %s\n", i+1, errStr)
		}
	}

	report += "================================================================================\n"
	return report
}

// GetStats returns raw statistics for programmatic access
func (m *Metrics) GetStats(testDuration time.Duration) (queries, errors int64, throughput, errorRate float64, latencies []time.Duration) {
	queries = atomic.LoadInt64(&m.TotalQueries)
	errors = atomic.LoadInt64(&m.TotalErrors)

	m.mu.Lock()
	latencies = make([]time.Duration, len(m.latencies))
	copy(latencies, m.latencies)
	m.mu.Unlock()

	throughput = float64(queries) / testDuration.Seconds()
	if queries > 0 {
		errorRate = float64(errors) / float64(queries) * 100
	}
	return
}

// GetErrorSamples returns captured error samples for debugging
func (m *Metrics) GetErrorSamples() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	samples := make([]string, len(m.errorSamples))
	copy(samples, m.errorSamples)
	return samples
}

// =============================================================================
// Query Generators
// =============================================================================

// QueryGenerator generates SQL queries for load testing
type QueryGenerator interface {
	Generate(rng *rand.Rand) string
	Name() string
}

// ReadQueryGenerator generates read-only queries
type ReadQueryGenerator struct{}

// Name returns the generator name
func (g *ReadQueryGenerator) Name() string { return "read" }

// Generate creates a random read query
func (g *ReadQueryGenerator) Generate(rng *rand.Rand) string {
	queries := []string{
		// Point lookup
		fmt.Sprintf("SELECT * FROM loadtest_users WHERE id = %d", 1+rng.Intn(1000)),
		// Range scan
		fmt.Sprintf("SELECT * FROM loadtest_users WHERE id BETWEEN %d AND %d", 1+rng.Intn(900), 100+rng.Intn(900)),
		// Aggregation
		"SELECT COUNT(*), AVG(score), MAX(score) FROM loadtest_users WHERE status = 'active'",
		// Join query
		"SELECT u.username, o.total_price, p.name FROM loadtest_orders o JOIN loadtest_users u ON o.user_id = u.id JOIN loadtest_products p ON o.product_id = p.id LIMIT 50",
		// Group by
		"SELECT category, COUNT(*), AVG(price) FROM loadtest_products GROUP BY category",
		// Order by with limit
		"SELECT * FROM loadtest_users ORDER BY score DESC LIMIT 20",
		// Subquery
		"SELECT * FROM loadtest_users WHERE id IN (SELECT user_id FROM loadtest_orders WHERE status = 'delivered' LIMIT 10)",
		// LIKE query
		"SELECT * FROM loadtest_users WHERE username LIKE 'user_1%' LIMIT 20",
		// Window function
		"SELECT username, score, RANK() OVER (ORDER BY score DESC) as rank FROM loadtest_users LIMIT 20",
		// CTE
		"WITH top_users AS (SELECT * FROM loadtest_users ORDER BY score DESC LIMIT 50) SELECT COUNT(*) FROM top_users WHERE status = 'active'",
	}
	return queries[rng.Intn(len(queries))]
}

// WriteQueryGenerator generates write queries
type WriteQueryGenerator struct {
	clientID int
	counter  int64
}

// NewWriteQueryGenerator creates a new write query generator
func NewWriteQueryGenerator(clientID int) *WriteQueryGenerator {
	return &WriteQueryGenerator{clientID: clientID}
}

// Name returns the generator name
func (g *WriteQueryGenerator) Name() string { return "write" }

// Generate creates a random write query
func (g *WriteQueryGenerator) Generate(rng *rand.Rand) string {
	counter := atomic.AddInt64(&g.counter, 1)
	uniqueID := int64(g.clientID)*1000000 + counter + 10000000

	queries := []string{
		// Insert
		fmt.Sprintf("INSERT INTO loadtest_users (id, username, email, score) VALUES (%d, 'test_user_%d', 'test%d@example.com', %d)",
			uniqueID, uniqueID, uniqueID, rng.Intn(1000)),
		// Update existing
		fmt.Sprintf("UPDATE loadtest_users SET score = %d WHERE id = %d", rng.Intn(1000), 1+rng.Intn(1000)),
		// Update orders
		fmt.Sprintf("UPDATE loadtest_orders SET status = 'processing' WHERE id = %d AND status = 'pending'", 1+rng.Intn(5000)),
		// Increment score
		fmt.Sprintf("UPDATE loadtest_users SET score = score + 1 WHERE id = %d", 1+rng.Intn(1000)),
	}
	return queries[rng.Intn(len(queries))]
}

// MixedQueryGenerator generates a mix of read and write queries
type MixedQueryGenerator struct {
	readGen   *ReadQueryGenerator
	writeGen  *WriteQueryGenerator
	ReadRatio int // Percentage of reads (0-100)
}

// NewMixedQueryGenerator creates a new mixed query generator (70% read, 30% write)
func NewMixedQueryGenerator(clientID int) *MixedQueryGenerator {
	return &MixedQueryGenerator{
		readGen:   &ReadQueryGenerator{},
		writeGen:  NewWriteQueryGenerator(clientID),
		ReadRatio: 70,
	}
}

// Name returns the generator name
func (g *MixedQueryGenerator) Name() string { return "mixed" }

// Generate creates a random mixed query
func (g *MixedQueryGenerator) Generate(rng *rand.Rand) string {
	if rng.Intn(100) < g.ReadRatio {
		return g.readGen.Generate(rng)
	}
	return g.writeGen.Generate(rng)
}

// StressQueryGenerator generates complex, resource-intensive queries
type StressQueryGenerator struct{}

// Name returns the generator name
func (g *StressQueryGenerator) Name() string { return "stress" }

// Generate creates a random stress query
func (g *StressQueryGenerator) Generate(rng *rand.Rand) string {
	queries := []string{
		// Large result set
		"SELECT * FROM generate_series(1, 5000)",
		// Complex join with aggregation
		"SELECT u.username, COUNT(o.id) as order_count, SUM(o.total_price) as total_spent FROM loadtest_users u LEFT JOIN loadtest_orders o ON u.id = o.user_id GROUP BY u.id, u.username ORDER BY total_spent DESC NULLS LAST LIMIT 100",
		// Multiple aggregations
		"SELECT category, COUNT(*) as cnt, AVG(price) as avg_price, MIN(price) as min_price, MAX(price) as max_price, SUM(stock) as total_stock FROM loadtest_products GROUP BY category",
		// Nested subquery
		"SELECT * FROM loadtest_users WHERE score > (SELECT AVG(score) FROM loadtest_users) AND id IN (SELECT user_id FROM loadtest_orders WHERE total_price > 100)",
		// Multiple window functions
		"SELECT username, score, RANK() OVER (ORDER BY score DESC) as rank, LAG(score) OVER (ORDER BY score DESC) as prev_score, LEAD(score) OVER (ORDER BY score DESC) as next_score FROM loadtest_users ORDER BY rank LIMIT 100",
		// Cross join (limited)
		"SELECT p1.name, p2.name FROM loadtest_products p1 CROSS JOIN loadtest_products p2 WHERE p1.category = p2.category AND p1.id < p2.id LIMIT 100",
	}
	return queries[rng.Intn(len(queries))]
}

// =============================================================================
// Load Test Runner
// =============================================================================

// Worker represents a single load test worker (client)
type Worker struct {
	ID         int
	Conn       *pgx.Conn
	ConnString string // For reconnection
	Gen        QueryGenerator
	Metrics    *Metrics
	Duration   time.Duration
	Think      time.Duration
	Rng        *rand.Rand
}

// isConnectionError checks if an error indicates a broken connection
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return errStr == "conn closed" ||
		errStr == "unexpected EOF" ||
		errStr == "EOF" ||
		// Check for common connection error patterns
		len(errStr) > 0 && (errStr[0:min(len(errStr), 20)] == "read tcp" ||
			errStr[0:min(len(errStr), 20)] == "write tcp" ||
			errStr == "connection reset by peer")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Run executes the worker's workload
func (w *Worker) Run(ctx context.Context) {
	deadline := time.Now().Add(w.Duration)
	reconnectAttempts := 0
	maxReconnectAttempts := 5
	reconnectDelay := 100 * time.Millisecond

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Check if connection is still valid
		if w.Conn == nil || w.Conn.IsClosed() {
			// Try to reconnect
			if reconnectAttempts >= maxReconnectAttempts {
				fmt.Printf("[WORKER %d] Max reconnect attempts reached, stopping\n", w.ID)
				return
			}

			reconnectAttempts++
			fmt.Printf("[WORKER %d] Connection lost, attempting reconnect (%d/%d)...\n",
				w.ID, reconnectAttempts, maxReconnectAttempts)

			time.Sleep(reconnectDelay)
			reconnectDelay *= 2 // Exponential backoff
			if reconnectDelay > 5*time.Second {
				reconnectDelay = 5 * time.Second
			}

			newConn, err := pgx.Connect(ctx, w.ConnString)
			if err != nil {
				fmt.Printf("[WORKER %d] Reconnect failed: %v\n", w.ID, err)
				continue
			}
			w.Conn = newConn
			reconnectAttempts = 0
			reconnectDelay = 100 * time.Millisecond
			fmt.Printf("[WORKER %d] Reconnected successfully\n", w.ID)
		}

		query := w.Gen.Generate(w.Rng)
		start := time.Now()

		rows, err := w.Conn.Query(ctx, query)
		elapsed := time.Since(start)

		if rows != nil {
			// Consume all rows
			for rows.Next() {
			}
			rows.Close()
		}

		w.Metrics.RecordQuery(elapsed, err)

		// If we got a connection error, mark connection as needing reconnect
		if isConnectionError(err) {
			if w.Conn != nil {
				w.Conn.Close(ctx)
			}
			w.Conn = nil
		}

		if w.Think > 0 {
			time.Sleep(w.Think)
		}
	}
}

// Runner coordinates load test execution
type Runner struct {
	Cfg     Config
	Metrics *Metrics
}

// NewRunner creates a new load test runner
func NewRunner(cfg Config) *Runner {
	return &Runner{
		Cfg:     cfg,
		Metrics: NewMetrics(),
	}
}

// SetupSQL creates tables (uses IF NOT EXISTS to avoid DROP/CREATE cycles
// which accumulate DuckLake snapshots and cause OOM errors)
// Note: DuckLake limitations:
//   - No PRIMARY KEY/UNIQUE constraints
//   - No function defaults (like CURRENT_TIMESTAMP)
const SetupSQL = `
-- Users table (IF NOT EXISTS avoids snapshot accumulation)
CREATE TABLE IF NOT EXISTS loadtest_users (
    id INTEGER NOT NULL,
    username VARCHAR(100) NOT NULL,
    email VARCHAR(255),
    created_at TIMESTAMP,
    status VARCHAR(20) DEFAULT 'active',
    score INTEGER DEFAULT 0
);

-- Orders table
CREATE TABLE IF NOT EXISTS loadtest_orders (
    id INTEGER NOT NULL,
    user_id INTEGER,
    product_id INTEGER,
    quantity INTEGER DEFAULT 1,
    total_price DECIMAL(10,2),
    order_date TIMESTAMP,
    status VARCHAR(20) DEFAULT 'pending'
);

-- Products table
CREATE TABLE IF NOT EXISTS loadtest_products (
    id INTEGER NOT NULL,
    name VARCHAR(200) NOT NULL,
    category VARCHAR(100),
    price DECIMAL(10,2),
    stock INTEGER DEFAULT 0
);
`

// SeedSQL populates test tables with initial data
const SeedSQL = `
-- Seed users
INSERT INTO loadtest_users (id, username, email, score)
SELECT
    i,
    'user_' || i,
    'user_' || i || '@example.com',
    (i * 17) % 1000
FROM generate_series(1, 1000) AS s(i);

-- Seed products
INSERT INTO loadtest_products (id, name, category, price, stock)
SELECT
    i,
    'Product ' || i,
    CASE (i % 5)
        WHEN 0 THEN 'Electronics'
        WHEN 1 THEN 'Books'
        WHEN 2 THEN 'Clothing'
        WHEN 3 THEN 'Home'
        ELSE 'Sports'
    END,
    10.00 + (i % 100),
    100 + (i % 500)
FROM generate_series(1, 500) AS s(i);

-- Seed orders
INSERT INTO loadtest_orders (id, user_id, product_id, quantity, total_price, status)
SELECT
    i,
    1 + (i % 1000),
    1 + (i % 500),
    1 + (i % 5),
    (1 + (i % 5)) * (10.00 + ((1 + (i % 500)) % 100)),
    CASE (i % 4)
        WHEN 0 THEN 'pending'
        WHEN 1 THEN 'processing'
        WHEN 2 THEN 'shipped'
        ELSE 'delivered'
    END
FROM generate_series(1, 5000) AS s(i);
`

// SetupTables creates and seeds test tables using a pgx connection.
// Uses CREATE TABLE IF NOT EXISTS to avoid DROP/CREATE cycles that
// accumulate DuckLake snapshots and cause OOM errors.
func (r *Runner) SetupTables(ctx context.Context, conn *pgx.Conn) error {
	// Create tables (IF NOT EXISTS - no snapshots if already exist)
	if _, err := conn.Exec(ctx, SetupSQL); err != nil {
		return fmt.Errorf("failed to create tables: %w", err)
	}

	// Check if tables already have data
	var userCount int
	err := conn.QueryRow(ctx, "SELECT COUNT(*) FROM loadtest_users").Scan(&userCount)
	if err == nil && userCount >= 1000 {
		// Tables already seeded, skip
		return nil
	}

	// Seed tables with initial data
	if _, err := conn.Exec(ctx, SeedSQL); err != nil {
		return fmt.Errorf("failed to seed tables: %w", err)
	}

	return nil
}

// SetupTablesWithPool creates and seeds test tables using a pool.
// Uses CREATE TABLE IF NOT EXISTS to avoid DROP/CREATE cycles.
func (r *Runner) SetupTablesWithPool(ctx context.Context, pool *pgxpool.Pool) error {
	// Create tables (IF NOT EXISTS - no snapshots if already exist)
	if _, err := pool.Exec(ctx, SetupSQL); err != nil {
		return fmt.Errorf("failed to create tables: %w", err)
	}

	// Check if tables already have data
	var userCount int
	err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM loadtest_users").Scan(&userCount)
	if err == nil && userCount >= 1000 {
		// Tables already seeded, skip
		return nil
	}

	// Seed tables with initial data
	if _, err := pool.Exec(ctx, SeedSQL); err != nil {
		return fmt.Errorf("failed to seed tables: %w", err)
	}

	return nil
}

// CleanupTables removes test tables using a pgx connection
func (r *Runner) CleanupTables(ctx context.Context, conn *pgx.Conn) error {
	_, err := conn.Exec(ctx, `
		DROP TABLE IF EXISTS loadtest_users;
		DROP TABLE IF EXISTS loadtest_orders;
		DROP TABLE IF EXISTS loadtest_products;
	`)
	return err
}

// CleanupTablesWithPool removes test tables using a pool
func (r *Runner) CleanupTablesWithPool(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS loadtest_users;
		DROP TABLE IF EXISTS loadtest_orders;
		DROP TABLE IF EXISTS loadtest_products;
	`)
	return err
}

// Run executes the load test with the specified query generator factory
func (r *Runner) Run(ctx context.Context, genFactory func(clientID int) QueryGenerator) error {
	// Verify test data exists before starting
	verifyConn, err := pgx.Connect(ctx, r.Cfg.ConnString())
	if err != nil {
		return fmt.Errorf("failed to verify test data: %w", err)
	}
	var userCount int
	if err := verifyConn.QueryRow(ctx, "SELECT COUNT(*) FROM loadtest_users").Scan(&userCount); err != nil {
		verifyConn.Close(ctx)
		return fmt.Errorf("test tables not ready: %w", err)
	}
	verifyConn.Close(ctx)
	if userCount < 1000 {
		return fmt.Errorf("insufficient test data: expected 1000 users, got %d", userCount)
	}

	// Create connections for each client
	conns := make([]*pgx.Conn, r.Cfg.Clients)
	for i := 0; i < r.Cfg.Clients; i++ {
		conn, err := pgx.Connect(ctx, r.Cfg.ConnString())
		if err != nil {
			// Cleanup already opened connections
			for j := 0; j < i; j++ {
				conns[j].Close(ctx)
			}
			return fmt.Errorf("failed to create connection %d: %w", i, err)
		}
		conns[i] = conn
	}

	// Ensure cleanup
	defer func() {
		for _, conn := range conns {
			conn.Close(ctx)
		}
	}()

	// Create and start workers
	var wg sync.WaitGroup
	rampUpDelay := time.Duration(0)
	if r.Cfg.RampUp > 0 && r.Cfg.Clients > 0 {
		rampUpDelay = r.Cfg.RampUp / time.Duration(r.Cfg.Clients)
	}

	for i := 0; i < r.Cfg.Clients; i++ {
		// Gradual ramp-up
		if r.Cfg.RampUp > 0 {
			time.Sleep(rampUpDelay)
		}

		wg.Add(1)
		go func(clientID int) {
			defer wg.Done()

			worker := &Worker{
				ID:         clientID,
				Conn:       conns[clientID],
				ConnString: r.Cfg.ConnString(), // For reconnection
				Gen:        genFactory(clientID),
				Metrics:    r.Metrics,
				Duration:   r.Cfg.Duration,
				Think:      r.Cfg.ThinkTime,
				Rng:        rand.New(rand.NewSource(time.Now().UnixNano() + int64(clientID))),
			}
			worker.Run(ctx)
		}(i)
	}

	wg.Wait()
	return nil
}

// GetMetrics returns the collected metrics
func (r *Runner) GetMetrics() *Metrics {
	return r.Metrics
}

// Connect creates a single pgx connection for setup/cleanup
func (r *Runner) Connect(ctx context.Context) (*pgx.Conn, error) {
	return pgx.Connect(ctx, r.Cfg.ConnString())
}
