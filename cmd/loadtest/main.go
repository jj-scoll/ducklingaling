// Command loadtest provides a CLI for running ducklingaling load tests.
//
// Usage:
//
//	go run ./cmd/loadtest [flags]
//
// Examples:
//
//	# Run default mixed workload (10 clients, 30 seconds)
//	go run ./cmd/loadtest
//
//	# Run read-heavy workload with 50 clients for 60 seconds
//	go run ./cmd/loadtest -workload read -clients 50 -duration 60
//
//	# Run stress test against custom host
//	go run ./cmd/loadtest -host 192.168.1.100 -port 5432 -workload stress
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/loadtest"
)

// WorkloadType represents the type of workload to run
type WorkloadType string

const (
	WorkloadRead   WorkloadType = "read"
	WorkloadWrite  WorkloadType = "write"
	WorkloadMixed  WorkloadType = "mixed"
	WorkloadStress WorkloadType = "stress"
)

func main() {
	// Parse flags
	host := flag.String("host", getEnvOrDefault("DUCKLINGALING_TEST_HOST", "127.0.0.1"), "Database host")
	port := flag.Int("port", getEnvInt("DUCKLINGALING_TEST_PORT", 5432), "Database port")
	user := flag.String("user", getEnvOrDefault("DUCKLINGALING_TEST_USER", "admin"), "Database user")
	password := flag.String("password", getEnvOrDefault("DUCKLINGALING_TEST_PASSWORD", "admin"), "Database password")
	database := flag.String("database", getEnvOrDefault("DUCKLINGALING_TEST_DATABASE", "main"), "Database name")
	clients := flag.Int("clients", 10, "Number of concurrent clients")
	duration := flag.Int("duration", 30, "Test duration in seconds")
	workload := flag.String("workload", "mixed", "Workload type: read, write, mixed, stress")
	rampup := flag.Int("rampup", 5, "Ramp-up time in seconds")
	thinktime := flag.Int("thinktime", 0, "Think time between queries in milliseconds")
	setup := flag.Bool("setup", true, "Setup test tables before running")
	cleanup := flag.Bool("cleanup", true, "Cleanup test tables after running")
	verbose := flag.Bool("verbose", false, "Enable verbose output")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "DuckDBLayer Load Test Tool\n\n")
		fmt.Fprintf(os.Stderr, "Usage: loadtest [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nWorkload Types:\n")
		fmt.Fprintf(os.Stderr, "  read    - Read-only queries (SELECT, aggregations, joins)\n")
		fmt.Fprintf(os.Stderr, "  write   - Write operations (INSERT, UPDATE)\n")
		fmt.Fprintf(os.Stderr, "  mixed   - 70%% reads, 30%% writes (default)\n")
		fmt.Fprintf(os.Stderr, "  stress  - Complex resource-intensive queries\n")
	}

	flag.Parse()

	// Validate workload type
	wt := WorkloadType(*workload)
	switch wt {
	case WorkloadRead, WorkloadWrite, WorkloadMixed, WorkloadStress:
		// Valid
	default:
		fmt.Fprintf(os.Stderr, "Invalid workload type: %s\n", *workload)
		fmt.Fprintf(os.Stderr, "Valid types: read, write, mixed, stress\n")
		os.Exit(1)
	}

	// Build config
	cfg := loadtest.Config{
		Host:      *host,
		Port:      *port,
		User:      *user,
		Password:  *password,
		Database:  *database,
		Clients:   *clients,
		Duration:  time.Duration(*duration) * time.Second,
		RampUp:    time.Duration(*rampup) * time.Second,
		ThinkTime: time.Duration(*thinktime) * time.Millisecond,
	}

	// Print banner
	printBanner()

	// Print configuration
	fmt.Println("Configuration:")
	fmt.Printf("  Host:       %s:%d\n", cfg.Host, cfg.Port)
	fmt.Printf("  Database:   %s\n", cfg.Database)
	fmt.Printf("  Clients:    %d\n", cfg.Clients)
	fmt.Printf("  Duration:   %v\n", cfg.Duration)
	fmt.Printf("  Workload:   %s\n", wt)
	fmt.Printf("  Ramp-up:    %v\n", cfg.RampUp)
	if cfg.ThinkTime > 0 {
		fmt.Printf("  Think Time: %v\n", cfg.ThinkTime)
	}
	fmt.Println()

	// Create runner
	runner := loadtest.NewRunner(cfg)

	// Create context with cancel
	ctx, cancel := context.WithCancel(context.Background())

	// Connect to database
	conn, err := runner.Connect(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ Database connection successful")

	// Setup tables if requested
	if *setup {
		fmt.Print("Setting up test tables... ")
		if err := runner.SetupTables(ctx, conn); err != nil {
			conn.Close(ctx)
			fmt.Fprintf(os.Stderr, "\nFailed to setup tables: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("✓")
	}

	// Close setup connection
	conn.Close(ctx)

	// Cleanup on exit if requested
	if *cleanup {
		defer func() {
			fmt.Print("Cleaning up test tables... ")
			cleanupCtx := context.Background()
			cleanupConn, err := runner.Connect(cleanupCtx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "\nFailed to connect for cleanup: %v\n", err)
				return
			}
			defer cleanupConn.Close(cleanupCtx)

			if err := runner.CleanupTables(cleanupCtx, cleanupConn); err != nil {
				fmt.Fprintf(os.Stderr, "\nFailed to cleanup: %v\n", err)
			} else {
				fmt.Println("✓")
			}
		}()
	}

	// Handle signals for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println("\nReceived interrupt signal, stopping...")
		cancel()
	}()

	// Run the load test
	fmt.Println("\nStarting load test...")
	fmt.Printf("Running %s workload with %d clients for %v\n\n", wt, cfg.Clients, cfg.Duration)

	// Progress indicator
	progressDone := make(chan struct{})
	if !*verbose {
		go showProgress(cfg.Duration, progressDone)
	}

	start := time.Now()
	var genFactory func(clientID int) loadtest.QueryGenerator

	switch wt {
	case WorkloadRead:
		genFactory = func(clientID int) loadtest.QueryGenerator {
			return &loadtest.ReadQueryGenerator{}
		}
	case WorkloadWrite:
		genFactory = func(clientID int) loadtest.QueryGenerator {
			return loadtest.NewWriteQueryGenerator(clientID)
		}
	case WorkloadMixed:
		genFactory = func(clientID int) loadtest.QueryGenerator {
			return loadtest.NewMixedQueryGenerator(clientID)
		}
	case WorkloadStress:
		genFactory = func(clientID int) loadtest.QueryGenerator {
			return &loadtest.StressQueryGenerator{}
		}
	}

	err = runner.Run(ctx, genFactory)
	elapsed := time.Since(start)

	close(progressDone)
	time.Sleep(100 * time.Millisecond) // Let progress goroutine cleanup

	if err != nil {
		fmt.Fprintf(os.Stderr, "\nLoad test failed: %v\n", err)
		os.Exit(1)
	}

	// Print results
	fmt.Println(runner.GetMetrics().Report(elapsed))
	fmt.Println("✓ Load test completed successfully")
}

func printBanner() {
	fmt.Print(`
╔═══════════════════════════════════════════════════════════════╗
║           DuckDBLayer Load Testing Tool                       ║
╚═══════════════════════════════════════════════════════════════╝
`)
}

func showProgress(duration time.Duration, done chan struct{}) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	elapsed := 0
	total := int(duration.Seconds())

	for {
		select {
		case <-done:
			fmt.Print("\r" + "                                        " + "\r")
			return
		case <-ticker.C:
			elapsed++
			pct := float64(elapsed) / float64(total) * 100
			bar := progressBar(pct, 30)
			fmt.Printf("\rProgress: [%s] %d/%ds (%.0f%%)", bar, elapsed, total, pct)
		}
	}
}

func progressBar(pct float64, width int) string {
	filled := int(pct / 100 * float64(width))
	bar := ""
	for i := 0; i < width; i++ {
		if i < filled {
			bar += "█"
		} else {
			bar += "░"
		}
	}
	return bar
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var i int
		if _, err := fmt.Sscanf(value, "%d", &i); err == nil {
			return i
		}
	}
	return defaultValue
}
