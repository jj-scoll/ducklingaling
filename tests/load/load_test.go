// Package load provides comprehensive load testing for ducklingaling.
// These tests stress test the database under various workload patterns
// and concurrent connection scenarios.
//
// Run load tests:
//
//	go test -v -run TestLoad -timeout 10m
//
// Run with custom configuration:
//
//	LOADTEST_CLIENTS=50 LOADTEST_DURATION=60 go test -v -run TestLoad
package load

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jj-scoll/ducklingaling/internal/loadtest"
)

// =============================================================================
// Test Setup
// =============================================================================

func setupLoadTest(t *testing.T) (*loadtest.Runner, *pgx.Conn, func()) {
	t.Helper()

	cfg := loadtest.DefaultConfig()
	runner := loadtest.NewRunner(cfg)

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, cfg.ConnString())
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	// Setup tables
	if err := runner.SetupTables(ctx, conn); err != nil {
		conn.Close(ctx)
		t.Fatalf("Failed to setup tables: %v", err)
	}

	cleanup := func() {
		ctx := context.Background()
		runner.CleanupTables(ctx, conn)
		conn.Close(ctx)
	}

	return runner, conn, cleanup
}

// =============================================================================
// Load Tests
// =============================================================================

// TestLoadReadHeavy tests read-heavy workload
func TestLoadReadHeavy(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	runner, _, cleanup := setupLoadTest(t)
	defer cleanup()

	t.Logf("Running read-heavy load test with %d clients for %v", runner.Cfg.Clients, runner.Cfg.Duration)

	ctx := context.Background()
	start := time.Now()

	err := runner.Run(ctx, func(clientID int) loadtest.QueryGenerator {
		return &loadtest.ReadQueryGenerator{}
	})

	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Load test failed: %v", err)
	}

	t.Log(runner.GetMetrics().Report(elapsed))
}

// TestLoadWriteHeavy tests write-heavy workload
func TestLoadWriteHeavy(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	runner, _, cleanup := setupLoadTest(t)
	defer cleanup()

	t.Logf("Running write-heavy load test with %d clients for %v", runner.Cfg.Clients, runner.Cfg.Duration)

	ctx := context.Background()
	start := time.Now()

	err := runner.Run(ctx, func(clientID int) loadtest.QueryGenerator {
		return loadtest.NewWriteQueryGenerator(clientID)
	})

	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Load test failed: %v", err)
	}

	t.Log(runner.GetMetrics().Report(elapsed))
}

// TestLoadMixed tests mixed read/write workload
func TestLoadMixed(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	runner, _, cleanup := setupLoadTest(t)
	defer cleanup()

	t.Logf("Running mixed load test with %d clients for %v", runner.Cfg.Clients, runner.Cfg.Duration)

	ctx := context.Background()
	start := time.Now()

	err := runner.Run(ctx, func(clientID int) loadtest.QueryGenerator {
		return loadtest.NewMixedQueryGenerator(clientID)
	})

	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Load test failed: %v", err)
	}

	t.Log(runner.GetMetrics().Report(elapsed))
}

// TestLoadStress tests with complex, resource-intensive queries
func TestLoadStress(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	runner, _, cleanup := setupLoadTest(t)
	defer cleanup()

	t.Logf("Running stress load test with %d clients for %v", runner.Cfg.Clients, runner.Cfg.Duration)

	ctx := context.Background()
	start := time.Now()

	err := runner.Run(ctx, func(clientID int) loadtest.QueryGenerator {
		return &loadtest.StressQueryGenerator{}
	})

	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Load test failed: %v", err)
	}

	t.Log(runner.GetMetrics().Report(elapsed))
}

// TestLoadConnectionStorm tests rapid connection creation/teardown
func TestLoadConnectionStorm(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	cfg := loadtest.DefaultConfig()
	const iterations = 100

	t.Logf("Running connection storm test with %d rapid connections", iterations)

	var wg sync.WaitGroup
	errors := int64(0)
	start := time.Now()

	for i := 0; i < iterations; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			conn, err := pgx.Connect(ctx, cfg.ConnString())
			if err != nil {
				atomic.AddInt64(&errors, 1)
				return
			}
			defer conn.Close(ctx)

			var result int
			err = conn.QueryRow(ctx, "SELECT 1").Scan(&result)
			if err != nil {
				atomic.AddInt64(&errors, 1)
				return
			}
		}()
	}

	wg.Wait()
	elapsed := time.Since(start)

	t.Logf("Completed %d connections in %v (%d errors)", iterations, elapsed, errors)

	if errors > 0 {
		t.Errorf("Connection storm had %d errors", errors)
	}
}

// TestLoadScalability tests how throughput scales with client count
func TestLoadScalability(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping load test in short mode")
	}

	clientCounts := []int{1, 5, 10, 20, 50}
	testDuration := 10 * time.Second

	cfg := loadtest.DefaultConfig()

	// Setup tables once
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, cfg.ConnString())
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close(ctx)

	runner := loadtest.NewRunner(cfg)
	if err := runner.SetupTables(ctx, conn); err != nil {
		t.Fatalf("Failed to setup tables: %v", err)
	}
	defer runner.CleanupTables(ctx, conn)

	t.Log("\n=== Scalability Test ===")
	t.Log("Clients | Throughput (q/s) | Avg Latency | P99 Latency")
	t.Log("--------|------------------|-------------|------------")

	for _, clients := range clientCounts {
		cfg.Clients = clients
		cfg.Duration = testDuration
		runner := loadtest.NewRunner(cfg)

		ctx := context.Background()
		start := time.Now()

		err := runner.Run(ctx, func(clientID int) loadtest.QueryGenerator {
			return &loadtest.ReadQueryGenerator{}
		})

		elapsed := time.Since(start)

		if err != nil {
			t.Logf("%7d | ERROR: %v", clients, err)
			continue
		}

		metrics := runner.GetMetrics()
		queries, _, throughput, _, latencies := metrics.GetStats(elapsed)

		sort.Slice(latencies, func(i, j int) bool {
			return latencies[i] < latencies[j]
		})

		var avg, p99 time.Duration
		if len(latencies) > 0 {
			var total time.Duration
			for _, l := range latencies {
				total += l
			}
			avg = total / time.Duration(len(latencies))
			p99 = latencies[len(latencies)*99/100]
		}

		t.Logf("%7d | %16.2f | %11v | %v (queries: %d)", clients, throughput, avg, p99, queries)
	}
}
