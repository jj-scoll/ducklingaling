package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ApplyEnvOverrides applies environment variable overrides to the config.
// Environment variables follow the pattern: DUCKLINGALING_SECTION_KEY
// Examples:
//   - DUCKLINGALING_SERVER_PORT=5433
//   - DUCKLINGALING_SERVER_HOST=0.0.0.0
//   - DUCKLINGALING_AUTH_METHOD=scram-sha-256
//   - DUCKLINGALING_STORAGE_TYPE=s3
//   - DUCKLINGALING_STORAGE_S3_BUCKET=my-bucket
//   - DUCKLINGALING_CACHE_ENABLED=true
//   - DUCKLINGALING_CACHE_MAX_MEMORY=2GB
func ApplyEnvOverrides(cfg *Config) error {
	// Server section
	if err := applyServerOverrides(&cfg.Server); err != nil {
		return fmt.Errorf("server config override error: %w", err)
	}

	// Auth section
	if err := applyAuthOverrides(&cfg.Auth); err != nil {
		return fmt.Errorf("auth config override error: %w", err)
	}

	// Storage section
	if err := applyStorageOverrides(&cfg.Storage); err != nil {
		return fmt.Errorf("storage config override error: %w", err)
	}

	// Catalog section
	if err := applyCatalogOverrides(&cfg.Catalog); err != nil {
		return fmt.Errorf("catalog config override error: %w", err)
	}

	// Cache section
	if err := applyCacheOverrides(&cfg.Cache); err != nil {
		return fmt.Errorf("cache config override error: %w", err)
	}

	// DuckDB section
	if err := applyDuckDBOverrides(&cfg.DuckDB); err != nil {
		return fmt.Errorf("duckdb config override error: %w", err)
	}

	// Maintenance section
	if err := applyMaintenanceOverrides(&cfg.Maintenance); err != nil {
		return fmt.Errorf("maintenance config override error: %w", err)
	}

	return nil
}

// applyServerOverrides applies environment variable overrides to ServerConfig
func applyServerOverrides(cfg *ServerConfig) error {
	if val := os.Getenv("DUCKLINGALING_SERVER_PORT"); val != "" {
		port, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_SERVER_PORT: %w", err)
		}
		cfg.Port = port
	}

	if val := os.Getenv("DUCKLINGALING_SERVER_HOST"); val != "" {
		cfg.Host = val
	}

	if val := os.Getenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS"); val != "" {
		maxConn, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_SERVER_MAX_CONNECTIONS: %w", err)
		}
		cfg.MaxConnections = maxConn
	}

	if val := os.Getenv("DUCKLINGALING_SERVER_QUERY_TIMEOUT"); val != "" {
		timeout, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_SERVER_QUERY_TIMEOUT: %w", err)
		}
		cfg.QueryTimeout = timeout
	}

	if val := os.Getenv("DUCKLINGALING_SERVER_MAX_RESULT_ROWS"); val != "" {
		maxRows, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_SERVER_MAX_RESULT_ROWS: %w", err)
		}
		cfg.MaxResultRows = maxRows
	}

	return nil
}

// applyAuthOverrides applies environment variable overrides to AuthConfig
func applyAuthOverrides(cfg *AuthConfig) error {
	if val := os.Getenv("DUCKLINGALING_AUTH_METHOD"); val != "" {
		cfg.Method = val
	}

	if val := os.Getenv("DUCKLINGALING_AUTH_USERS_FILE"); val != "" {
		cfg.UsersFile = val
	}

	return nil
}

// applyStorageOverrides applies environment variable overrides to StorageConfig
func applyStorageOverrides(cfg *StorageConfig) error {
	if val := os.Getenv("DUCKLINGALING_STORAGE_TYPE"); val != "" {
		cfg.Type = val
	}

	if val := os.Getenv("DUCKLINGALING_STORAGE_PATH"); val != "" {
		cfg.Path = val
	}

	// S3 nested configuration
	if cfg.Type == "s3" || os.Getenv("DUCKLINGALING_STORAGE_TYPE") == "s3" {
		// Initialize S3Config if it doesn't exist
		if cfg.S3 == nil {
			cfg.S3 = &S3Config{}
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_BUCKET"); val != "" {
			cfg.S3.Bucket = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_PREFIX"); val != "" {
			cfg.S3.Prefix = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_REGION"); val != "" {
			cfg.S3.Region = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_ENDPOINT"); val != "" {
			cfg.S3.Endpoint = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_CREDENTIAL_SOURCE"); val != "" {
			cfg.S3.CredentialSource = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_PROFILE"); val != "" {
			cfg.S3.Profile = val
		}

		if val := os.Getenv("DUCKLINGALING_STORAGE_S3_REFRESH"); val != "" {
			refresh, err := strconv.ParseBool(val)
			if err != nil {
				return fmt.Errorf("invalid DUCKLINGALING_STORAGE_S3_REFRESH: %w", err)
			}
			cfg.S3.Refresh = &refresh
		}
	}

	return nil
}

// applyCatalogOverrides applies environment variable overrides to CatalogConfig
func applyCatalogOverrides(cfg *CatalogConfig) error {
	if val := os.Getenv("DUCKLINGALING_CATALOG_TYPE"); val != "" {
		cfg.Type = val
	}

	if val := os.Getenv("DUCKLINGALING_CATALOG_PATH"); val != "" {
		cfg.Path = val
	}

	if val := os.Getenv("DUCKLINGALING_CATALOG_CONNECTION_STRING"); val != "" {
		cfg.ConnectionString = val
	}

	// AWS Secrets Manager configuration for PostgreSQL credentials
	if val := os.Getenv("DUCKLINGALING_CATALOG_AWS_SECRET_NAME"); val != "" {
		if cfg.AWSSecret == nil {
			cfg.AWSSecret = &AWSSecretConfig{}
		}
		cfg.AWSSecret.Name = val
	}

	if val := os.Getenv("DUCKLINGALING_CATALOG_AWS_SECRET_REGION"); val != "" {
		if cfg.AWSSecret == nil {
			cfg.AWSSecret = &AWSSecretConfig{}
		}
		cfg.AWSSecret.Region = val
	}

	if val := os.Getenv("DUCKLINGALING_CATALOG_AWS_SECRET_PROFILE"); val != "" {
		if cfg.AWSSecret == nil {
			cfg.AWSSecret = &AWSSecretConfig{}
		}
		cfg.AWSSecret.Profile = val
	}

	return nil
}

// applyCacheOverrides applies environment variable overrides to CacheConfig
func applyCacheOverrides(cfg *CacheConfig) error {
	if val := os.Getenv("DUCKLINGALING_CACHE_ENABLED"); val != "" {
		enabled, err := strconv.ParseBool(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_CACHE_ENABLED: %w", err)
		}
		cfg.Enabled = enabled
	}

	if val := os.Getenv("DUCKLINGALING_CACHE_MAX_MEMORY"); val != "" {
		cfg.MaxMemory = val
	}

	if val := os.Getenv("DUCKLINGALING_CACHE_PATH"); val != "" {
		cfg.Path = val
	}

	return nil
}

// applyDuckDBOverrides applies environment variable overrides to DuckDBConfig
func applyDuckDBOverrides(cfg *DuckDBConfig) error {
	if val := os.Getenv("DUCKLINGALING_DUCKDB_THREADS"); val != "" {
		threads, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_DUCKDB_THREADS: %w", err)
		}
		cfg.Threads = threads
	}

	if val := os.Getenv("DUCKLINGALING_DUCKDB_MEMORY_LIMIT"); val != "" {
		cfg.MemoryLimit = val
	}

	if val := os.Getenv("DUCKLINGALING_DUCKDB_PARQUET_COMPRESSION"); val != "" {
		cfg.ParquetCompression = val
	}

	if val := os.Getenv("DUCKLINGALING_DUCKDB_PARQUET_COMPRESSION_LEVEL"); val != "" {
		level, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_DUCKDB_PARQUET_COMPRESSION_LEVEL: %w", err)
		}
		cfg.ParquetCompressionLevel = level
	}

	if val := os.Getenv("DUCKLINGALING_DUCKDB_PARQUET_ROW_GROUP_SIZE"); val != "" {
		size, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_DUCKDB_PARQUET_ROW_GROUP_SIZE: %w", err)
		}
		cfg.ParquetRowGroupSize = size
	}

	return nil
}

// applyMaintenanceOverrides applies environment variable overrides to MaintenanceConfig
// Environment variables:
//   - DUCKLINGALING_MAINTENANCE_ENABLED: true/false
//   - DUCKLINGALING_MAINTENANCE_CHECKPOINT_INTERVAL: duration (e.g., "24h", "1h")
//   - DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_INTERVAL: duration
//   - DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_OLDER_THAN: duration
//   - DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_INTERVAL: duration
//   - DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_OLDER_THAN: duration
//   - DUCKLINGALING_MAINTENANCE_ORPHAN_CLEANUP_INTERVAL: duration
//   - DUCKLINGALING_MAINTENANCE_MERGE_FILES_INTERVAL: duration
//   - DUCKLINGALING_MAINTENANCE_DRY_RUN: true/false
func applyMaintenanceOverrides(cfg *MaintenanceConfig) error {
	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_ENABLED"); val != "" {
		enabled, err := strconv.ParseBool(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_ENABLED: %w", err)
		}
		cfg.Enabled = enabled
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_CHECKPOINT_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_CHECKPOINT_INTERVAL: %w", err)
		}
		cfg.CheckpointInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_INTERVAL: %w", err)
		}
		cfg.ExpireSnapshotsInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_OLDER_THAN"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_EXPIRE_SNAPSHOTS_OLDER_THAN: %w", err)
		}
		cfg.ExpireSnapshotsOlderThan = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_INTERVAL: %w", err)
		}
		cfg.CleanupFilesInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_OLDER_THAN"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_CLEANUP_FILES_OLDER_THAN: %w", err)
		}
		cfg.CleanupFilesOlderThan = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_ORPHAN_CLEANUP_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_ORPHAN_CLEANUP_INTERVAL: %w", err)
		}
		cfg.OrphanCleanupInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_MERGE_FILES_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_MERGE_FILES_INTERVAL: %w", err)
		}
		cfg.MergeFilesInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_REWRITE_FILES_INTERVAL"); val != "" {
		interval, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_REWRITE_FILES_INTERVAL: %w", err)
		}
		cfg.RewriteFilesInterval = interval
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_REWRITE_DELETE_THRESHOLD"); val != "" {
		threshold, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_REWRITE_DELETE_THRESHOLD: %w", err)
		}
		if threshold < 0 || threshold > 1 {
			return fmt.Errorf("DUCKLINGALING_MAINTENANCE_REWRITE_DELETE_THRESHOLD must be between 0 and 1")
		}
		cfg.RewriteDeleteThreshold = threshold
	}

	if val := os.Getenv("DUCKLINGALING_MAINTENANCE_DRY_RUN"); val != "" {
		dryRun, err := strconv.ParseBool(val)
		if err != nil {
			return fmt.Errorf("invalid DUCKLINGALING_MAINTENANCE_DRY_RUN: %w", err)
		}
		cfg.DryRun = dryRun
	}

	return nil
}

// getEnv retrieves an environment variable with the DUCKLINGALING prefix.
// This is a helper function for custom environment variable patterns.
// Example: getEnv("server", "port") returns DUCKLINGALING_SERVER_PORT
func getEnv(parts ...string) string {
	// Convert parts to uppercase and join with underscores
	upperParts := make([]string, len(parts))
	for i, part := range parts {
		upperParts[i] = strings.ToUpper(part)
	}
	envKey := "DUCKLINGALING_" + strings.Join(upperParts, "_")
	return os.Getenv(envKey)
}

// ListEnvOverrides returns a list of all DUCKLINGALING_* environment variables
// currently set, useful for debugging and logging.
func ListEnvOverrides() []string {
	var overrides []string
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "DUCKLINGALING_") {
			overrides = append(overrides, env)
		}
	}
	return overrides
}
