package config_test

import (
	"fmt"
	"os"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// Example demonstrates using environment variable overrides with config
func Example() {
	// Set environment variables
	os.Setenv("DUCKLINGALING_SERVER_PORT", "5433")
	os.Setenv("DUCKLINGALING_SERVER_HOST", "127.0.0.1")
	os.Setenv("DUCKLINGALING_AUTH_METHOD", "scram-sha-256")
	defer func() {
		os.Unsetenv("DUCKLINGALING_SERVER_PORT")
		os.Unsetenv("DUCKLINGALING_SERVER_HOST")
		os.Unsetenv("DUCKLINGALING_AUTH_METHOD")
	}()

	// Start with default config
	cfg := config.DefaultConfig()

	// Apply environment variable overrides
	if err := config.ApplyEnvOverrides(cfg); err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	// Config values are now overridden
	fmt.Printf("Port: %d\n", cfg.Server.Port)
	fmt.Printf("Host: %s\n", cfg.Server.Host)
	fmt.Printf("Auth Method: %s\n", cfg.Auth.Method)

	// Output:
	// Port: 5433
	// Host: 127.0.0.1
	// Auth Method: scram-sha-256
}

// Example_s3Storage demonstrates configuring S3 storage via environment variables
func Example_s3Storage() {
	os.Setenv("DUCKLINGALING_STORAGE_TYPE", "s3")
	os.Setenv("DUCKLINGALING_STORAGE_S3_BUCKET", "my-duckdb-data")
	os.Setenv("DUCKLINGALING_STORAGE_S3_REGION", "us-west-2")
	os.Setenv("DUCKLINGALING_STORAGE_S3_PREFIX", "prod/")
	defer func() {
		os.Unsetenv("DUCKLINGALING_STORAGE_TYPE")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_BUCKET")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_REGION")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_PREFIX")
	}()

	cfg := config.DefaultConfig()
	if err := config.ApplyEnvOverrides(cfg); err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("Storage Type: %s\n", cfg.Storage.Type)
	fmt.Printf("S3 Bucket: %s\n", cfg.Storage.S3.Bucket)
	fmt.Printf("S3 Region: %s\n", cfg.Storage.S3.Region)
	fmt.Printf("S3 Prefix: %s\n", cfg.Storage.S3.Prefix)

	// Output:
	// Storage Type: s3
	// S3 Bucket: my-duckdb-data
	// S3 Region: us-west-2
	// S3 Prefix: prod/
}

// Example_listOverrides demonstrates listing all configured environment overrides
func Example_listOverrides() {
	os.Setenv("DUCKLINGALING_SERVER_PORT", "5433")
	os.Setenv("DUCKLINGALING_CACHE_ENABLED", "false")
	defer func() {
		os.Unsetenv("DUCKLINGALING_SERVER_PORT")
		os.Unsetenv("DUCKLINGALING_CACHE_ENABLED")
	}()

	overrides := config.ListEnvOverrides()
	fmt.Printf("Found %d DUCKLINGALING environment variables\n", len(overrides))
	for _, override := range overrides {
		fmt.Println(override)
	}

	// Output will include:
	// DUCKLINGALING_SERVER_PORT=5433
	// DUCKLINGALING_CACHE_ENABLED=false
}
