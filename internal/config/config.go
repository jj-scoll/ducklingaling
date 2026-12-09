package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the complete server configuration
type Config struct {
	Server      ServerConfig      `yaml:"server"`
	Auth        AuthConfig        `yaml:"auth"`
	Storage     StorageConfig     `yaml:"storage"`
	Catalog     CatalogConfig     `yaml:"catalog"`
	Cache       CacheConfig       `yaml:"cache"`
	DuckDB      DuckDBConfig      `yaml:"duckdb"`
	Maintenance MaintenanceConfig `yaml:"maintenance"`
	Admin       AdminConfig       `yaml:"admin"`
	WriteBuffer WriteBufferConfig `yaml:"write_buffer"`
}

// ServerConfig contains server settings
type ServerConfig struct {
	Port           int           `yaml:"port"`
	Host           string        `yaml:"host"`
	MaxConnections int           `yaml:"max_connections"`
	QueryTimeout   time.Duration `yaml:"query_timeout"`

	// MaxResultRows limits the number of rows returned by SELECT queries.
	// If a SELECT query doesn't have a LIMIT clause, this limit is automatically applied.
	// 0 means no limit (dangerous for large tables).
	// Default: 10000
	MaxResultRows int `yaml:"max_result_rows"`
}

// AuthConfig contains authentication settings
type AuthConfig struct {
	Method    string `yaml:"method"`     // cleartext, md5, scram-sha-256
	UsersFile string `yaml:"users_file"` // Path to users.yaml
}

// StorageConfig contains storage backend settings
type StorageConfig struct {
	Type string    `yaml:"type"` // local, s3
	Path string    `yaml:"path"` // Local filesystem path or S3 path
	S3   *S3Config `yaml:"s3,omitempty"`
}

// S3Config contains S3-specific settings
type S3Config struct {
	Bucket   string `yaml:"bucket"`
	Prefix   string `yaml:"prefix"`
	Region   string `yaml:"region"`
	Endpoint string `yaml:"endpoint,omitempty"` // For MinIO, etc.

	// CredentialSource specifies how to obtain AWS credentials.
	// Options: "env" (environment variables), "profile" (AWS profile), "sso" (AWS SSO), "iam" (IAM role/instance profile)
	// Default: "env"
	CredentialSource string `yaml:"credential_source,omitempty"`

	// Profile specifies the AWS profile name to use when credential_source is "profile" or "sso".
	// If empty, uses the default profile from ~/.aws/credentials
	Profile string `yaml:"profile,omitempty"`

	// Refresh enables automatic credential refresh for SSO/temporary credentials.
	// Default: true
	Refresh *bool `yaml:"refresh,omitempty"`

	// HTTPTimeout sets the timeout for HTTP requests to S3.
	// Default: 30s
	HTTPTimeout time.Duration `yaml:"http_timeout,omitempty"`

	// HTTPRetries sets the number of retries for failed HTTP requests.
	// Default: 3
	HTTPRetries int `yaml:"http_retries,omitempty"`

	// S3Parallelism sets the number of parallel S3 requests.
	// Default: 8
	S3Parallelism int `yaml:"s3_parallelism,omitempty"`
}

// CatalogConfig contains DuckLake catalog settings
type CatalogConfig struct {
	Type             string `yaml:"type"`                        // sqlite, postgres
	Path             string `yaml:"path,omitempty"`              // For sqlite
	ConnectionString string `yaml:"connection_string,omitempty"` // For postgres

	// AWSSecret specifies an AWS Secrets Manager secret containing PostgreSQL credentials.
	// When set, the secret is fetched and used to build the connection string.
	// The secret should contain JSON with keys: username, password, host, port, dbname
	// Example secret JSON: {"username":"myuser","password":"mypass","host":"localhost","port":5432,"dbname":"mydb"}
	AWSSecret *AWSSecretConfig `yaml:"aws_secret,omitempty"`

	// ConnectionPoolLimit sets the maximum PostgreSQL connections for the DuckLake catalog.
	// Default is 64 (DuckLake's default) which is too low for catalogs with many tables
	// (~1.5 connections per table). Increase for better concurrency.
	// Default: 256
	ConnectionPoolLimit int `yaml:"connection_pool_limit,omitempty"`

	// DataInliningRowLimit sets the maximum rows to inline in catalog metadata.
	// Small INSERTs (≤ this limit) are stored in the catalog instead of Parquet files.
	// Lower values reduce catalog bloat, higher values reduce file count.
	// Default: 20
	DataInliningRowLimit int `yaml:"data_inlining_row_limit,omitempty"`
}

// AWSSecretConfig contains settings for fetching credentials from AWS Secrets Manager
type AWSSecretConfig struct {
	// Name is the secret name or ARN in AWS Secrets Manager
	Name string `yaml:"name"`

	// Region is the AWS region where the secret is stored (optional, uses default if empty)
	Region string `yaml:"region,omitempty"`

	// Profile is the AWS profile to use for fetching the secret (optional)
	// If empty, uses the default credential chain
	Profile string `yaml:"profile,omitempty"`
}

// CacheConfig contains temp table cache settings
type CacheConfig struct {
	Enabled   bool   `yaml:"enabled"`
	MaxMemory string `yaml:"max_memory"` // e.g., "1GB"
	Path      string `yaml:"path"`       // Path to cache database file (e.g., "cache.db")
}

// MaintenanceConfig contains DuckLake automatic maintenance settings
type MaintenanceConfig struct {
	// Enabled controls whether automatic maintenance runs.
	// When enabled, the server periodically executes maintenance operations.
	Enabled bool `yaml:"enabled"`

	// CheckpointInterval is how often to run CHECKPOINT (all-in-one maintenance).
	// CHECKPOINT flushes inlined data, expires snapshots, compacts files,
	// rewrites heavily-deleted files, and cleans up old/orphaned files.
	// Set to 0 to disable CHECKPOINT and use individual operations instead.
	// Examples: "1h", "24h", "168h" (1 week)
	CheckpointInterval time.Duration `yaml:"checkpoint_interval"`

	// ExpireSnapshotsInterval is how often to expire old snapshots.
	// Only used if CheckpointInterval is 0.
	// Examples: "24h", "168h" (1 week)
	ExpireSnapshotsInterval time.Duration `yaml:"expire_snapshots_interval"`

	// ExpireSnapshotsOlderThan specifies the age threshold for snapshot expiration.
	// Snapshots older than this are expired.
	// Examples: "168h" (1 week), "720h" (30 days)
	ExpireSnapshotsOlderThan time.Duration `yaml:"expire_snapshots_older_than"`

	// CleanupFilesInterval is how often to clean up files scheduled for deletion.
	// Only used if CheckpointInterval is 0.
	// Examples: "24h", "168h" (1 week)
	CleanupFilesInterval time.Duration `yaml:"cleanup_files_interval"`

	// CleanupFilesOlderThan specifies how long to wait before deleting scheduled files.
	// Files scheduled for deletion older than this are removed.
	// Should be longer than your longest-running read transactions.
	// Examples: "168h" (1 week), "336h" (2 weeks)
	CleanupFilesOlderThan time.Duration `yaml:"cleanup_files_older_than"`

	// OrphanCleanupInterval is how often to clean up orphaned (untracked) files.
	// Only used if CheckpointInterval is 0.
	// Examples: "168h" (1 week), "720h" (30 days)
	OrphanCleanupInterval time.Duration `yaml:"orphan_cleanup_interval"`

	// MergeFilesInterval is how often to merge small adjacent Parquet files.
	// Only used if CheckpointInterval is 0.
	// Examples: "24h", "168h" (1 week)
	MergeFilesInterval time.Duration `yaml:"merge_files_interval"`

	// RewriteFilesInterval is how often to rewrite heavily-deleted data files.
	// DuckLake uses delete files to track deletions; heavily-deleted tables benefit
	// from rewriting to improve read performance.
	// Only used if CheckpointInterval is 0.
	// Examples: "24h", "168h" (1 week)
	RewriteFilesInterval time.Duration `yaml:"rewrite_files_interval"`

	// RewriteDeleteThreshold controls when files are rewritten due to deletions.
	// Value between 0 and 1 representing the fraction of deleted rows.
	// 0.5 = rewrite files with 50%+ deleted rows
	// 0.95 = rewrite only files with 95%+ deleted rows (default, conservative)
	// Lower values = more aggressive rewriting, better read performance, more I/O
	RewriteDeleteThreshold float64 `yaml:"rewrite_delete_threshold"`

	// DryRun logs what would be cleaned without actually deleting files.
	// Useful for testing maintenance configuration before enabling actual cleanup.
	DryRun bool `yaml:"dry_run"`
}

// DuckDBConfig contains DuckDB engine settings
type DuckDBConfig struct {
	// Threads controls the number of threads DuckDB uses for query execution.
	// 0 or negative means use all available CPU cores (default behavior).
	// Useful for limiting CPU usage in shared environments.
	Threads int `yaml:"threads"`

	// MemoryLimit sets the maximum memory DuckDB can use.
	// Examples: "4GB", "512MB", "8GB"
	// Empty string means no limit (uses available system memory).
	MemoryLimit string `yaml:"memory_limit"`

	// ParquetCompression sets the compression algorithm for Parquet files.
	// Options: "snappy" (default, fast), "zstd" (smaller files), "gzip", "lz4", "uncompressed"
	// ZSTD typically produces 40-60% smaller files than Snappy.
	ParquetCompression string `yaml:"parquet_compression"`

	// ParquetCompressionLevel sets the compression level (for zstd: 1-22, default ~3).
	// Higher values = smaller files but slower writes.
	// Only applies when parquet_compression is set.
	ParquetCompressionLevel int `yaml:"parquet_compression_level"`

	// ParquetRowGroupSize sets the number of rows per row group in Parquet files.
	// Default is 122880. Larger values improve compression but use more memory.
	// Smaller values allow better parallelism for reads.
	ParquetRowGroupSize int `yaml:"parquet_row_group_size"`

	// ParquetDictionaryRatioThreshold controls when dictionary encoding is applied.
	// 0 = always use dictionary, -1 = never use dictionary
	// 1.0 = use if compression ratio > 1 (default)
	// 2.0 = use only if dictionary is 2x smaller (more aggressive)
	// Higher values = smaller files for high-cardinality columns.
	ParquetDictionaryRatioThreshold float64 `yaml:"parquet_dictionary_ratio_threshold"`
}

// AdminConfig contains admin web UI settings
type AdminConfig struct {
	// Enabled controls whether the admin web UI is available.
	// Default: false
	Enabled bool `yaml:"enabled"`

	// Port is the port the admin web UI listens on.
	// Required when enabled is true. Must be between 1 and 65535.
	Port int `yaml:"port"`

	// SessionTimeout is the duration before inactive sessions expire.
	// Default: 30 minutes
	SessionTimeout time.Duration `yaml:"session_timeout"`

	// SecureCookies controls whether to use secure cookies (HTTPS only).
	// Default: true
	SecureCookies bool `yaml:"secure_cookies"`
}

// WriteBufferConfig contains write buffering settings for concurrent INSERT optimization.
// When enabled, INSERTs are collected in fast file-backed staging tables and periodically
// flushed to DuckLake in batches. This dramatically improves concurrent write throughput
// at the cost of eventual consistency (data may not be immediately visible in lake tables).
type WriteBufferConfig struct {
	// Enabled controls whether write buffering is active.
	// When false, INSERTs go directly to DuckLake (original behavior).
	// Default: false
	Enabled bool `yaml:"enabled"`

	// FlushSize is the number of rows accumulated before triggering an automatic flush.
	// Lower values = more frequent, smaller batches; higher values = fewer, larger batches.
	// Default: 1000
	FlushSize int `yaml:"flush_size"`

	// FlushInterval is how often to flush buffered data regardless of row count.
	// This ensures data doesn't stay buffered indefinitely during low write activity.
	// Examples: "5s", "10s", "30s"
	// Default: 5s
	FlushInterval time.Duration `yaml:"flush_interval"`

	// Path is the path to the staging database file.
	// File-backed staging is faster than in-memory for DuckDB writes.
	// Default: "staging.db"
	Path string `yaml:"path"`
}

// LoadConfig reads and parses a YAML configuration file
func LoadConfig(path string) (*Config, error) {
	// Read the file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse YAML
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config YAML: %w", err)
	}

	// Apply defaults for any missing values
	cfg.applyDefaults()

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &cfg, nil
}

// DefaultConfig returns a Config with sensible default values
func DefaultConfig() *Config {
	cfg := &Config{
		Server: ServerConfig{
			Port:           5432,
			Host:           "0.0.0.0",
			MaxConnections: 100,
			QueryTimeout:   30 * time.Second,
			MaxResultRows:  10000, // Protect against SELECT * on large tables
		},
		Auth: AuthConfig{
			Method:    "md5",
			UsersFile: "users.yaml",
		},
		Storage: StorageConfig{
			Type: "local",
			Path: "./data",
			S3:   nil,
		},
		Catalog: CatalogConfig{
			Type: "sqlite",
			Path: "catalog.db",
		},
		Cache: CacheConfig{
			Enabled:   true,
			MaxMemory: "50GB",
			Path:      "cache.db", // Persistent cache database file
		},
		DuckDB: DuckDBConfig{
			Threads:                         0,      // 0 = use all available cores
			MemoryLimit:                     "",     // empty = no limit
			ParquetCompression:              "zstd", // zstd for better compression
			ParquetCompressionLevel:         3,      // balanced speed/size
			ParquetRowGroupSize:             0,      // 0 = use DuckDB default (122880)
			ParquetDictionaryRatioThreshold: 0,      // 0 = always use dictionary encoding
		},
		Maintenance: MaintenanceConfig{
			Enabled:                  true,            // Maintenance enabled by default
			CheckpointInterval:       24 * time.Hour,  // Daily CHECKPOINT (all-in-one)
			ExpireSnapshotsInterval:  168 * time.Hour, // Weekly (only if CHECKPOINT disabled)
			ExpireSnapshotsOlderThan: 168 * time.Hour, // Expire snapshots older than 1 week
			CleanupFilesInterval:     168 * time.Hour, // Weekly (only if CHECKPOINT disabled)
			CleanupFilesOlderThan:    168 * time.Hour, // Delete files scheduled 1+ week ago
			OrphanCleanupInterval:    720 * time.Hour, // Monthly (30 days)
			MergeFilesInterval:       168 * time.Hour, // Weekly
			RewriteFilesInterval:     168 * time.Hour, // Weekly (only if CHECKPOINT disabled)
			RewriteDeleteThreshold:   0.95,            // Rewrite files with 95%+ deleted rows
			DryRun:                   false,           // Actually perform cleanup
		},
		Admin: AdminConfig{
			Enabled:        false,            // Admin UI disabled by default
			Port:           0,                // Must be set when enabled
			SessionTimeout: 30 * time.Minute, // 30 minute session timeout
			SecureCookies:  true,             // Use secure cookies by default
		},
		WriteBuffer: WriteBufferConfig{
			Enabled:       false,           // Write buffering disabled by default
			FlushSize:     1000,            // Flush after 1000 rows
			FlushInterval: 5 * time.Second, // Flush every 5 seconds
			Path:          "staging.db",    // File-backed staging database
		},
	}
	return cfg
}

// applyDefaults fills in any missing configuration values with defaults
func (c *Config) applyDefaults() {
	defaults := DefaultConfig()

	// Server defaults
	if c.Server.Port == 0 {
		c.Server.Port = defaults.Server.Port
	}
	if c.Server.Host == "" {
		c.Server.Host = defaults.Server.Host
	}
	if c.Server.MaxConnections == 0 {
		c.Server.MaxConnections = defaults.Server.MaxConnections
	}
	if c.Server.QueryTimeout == 0 {
		c.Server.QueryTimeout = defaults.Server.QueryTimeout
	}
	if c.Server.MaxResultRows == 0 {
		c.Server.MaxResultRows = defaults.Server.MaxResultRows
	}

	// Auth defaults
	if c.Auth.Method == "" {
		c.Auth.Method = defaults.Auth.Method
	}
	if c.Auth.UsersFile == "" {
		c.Auth.UsersFile = defaults.Auth.UsersFile
	}

	// Storage defaults
	if c.Storage.Type == "" {
		c.Storage.Type = defaults.Storage.Type
	}
	if c.Storage.Path == "" {
		c.Storage.Path = defaults.Storage.Path
	}

	// S3 defaults - apply performance tuning defaults if S3 storage is configured
	if c.Storage.Type == "s3" && c.Storage.S3 != nil {
		if c.Storage.S3.HTTPTimeout == 0 {
			c.Storage.S3.HTTPTimeout = 30 * time.Second
		}
		if c.Storage.S3.HTTPRetries == 0 {
			c.Storage.S3.HTTPRetries = 3
		}
		if c.Storage.S3.S3Parallelism == 0 {
			c.Storage.S3.S3Parallelism = 8
		}
	}

	// Catalog defaults
	if c.Catalog.Type == "" {
		c.Catalog.Type = defaults.Catalog.Type
	}
	if c.Catalog.Type == "sqlite" && c.Catalog.Path == "" {
		c.Catalog.Path = defaults.Catalog.Path
	}

	// Cache defaults
	if c.Cache.MaxMemory == "" {
		c.Cache.MaxMemory = defaults.Cache.MaxMemory
	}
	if c.Cache.Path == "" {
		c.Cache.Path = defaults.Cache.Path
	}

	// Maintenance defaults - apply if maintenance is enabled but intervals not set
	if c.Maintenance.Enabled {
		if c.Maintenance.CheckpointInterval == 0 && c.Maintenance.ExpireSnapshotsInterval == 0 {
			// Neither CHECKPOINT nor individual operations configured, use defaults
			c.Maintenance.CheckpointInterval = defaults.Maintenance.CheckpointInterval
		}
		if c.Maintenance.ExpireSnapshotsOlderThan == 0 {
			c.Maintenance.ExpireSnapshotsOlderThan = defaults.Maintenance.ExpireSnapshotsOlderThan
		}
		if c.Maintenance.CleanupFilesOlderThan == 0 {
			c.Maintenance.CleanupFilesOlderThan = defaults.Maintenance.CleanupFilesOlderThan
		}
	}

	// Admin defaults - apply if admin is enabled but values not set
	if c.Admin.Enabled {
		if c.Admin.SessionTimeout == 0 {
			c.Admin.SessionTimeout = defaults.Admin.SessionTimeout
		}
		// Note: SecureCookies is a bool, so we can't detect if it was explicitly set to false
		// The default value (true) is applied in DefaultConfig and will be used if not specified
	}

	// WriteBuffer defaults - apply if write buffer is enabled but values not set
	if c.WriteBuffer.Enabled {
		if c.WriteBuffer.FlushSize == 0 {
			c.WriteBuffer.FlushSize = defaults.WriteBuffer.FlushSize
		}
		if c.WriteBuffer.FlushInterval == 0 {
			c.WriteBuffer.FlushInterval = defaults.WriteBuffer.FlushInterval
		}
		if c.WriteBuffer.Path == "" {
			c.WriteBuffer.Path = defaults.WriteBuffer.Path
		}
	}
}

// SaveConfig writes the configuration to a YAML file
func (c *Config) SaveConfig(path string) error {
	// Validate before saving
	if err := c.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Marshal to YAML
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config to YAML: %w", err)
	}

	// Write to file with reasonable permissions (readable by owner only for security)
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// Validate checks the configuration for errors
func (c *Config) Validate() error {
	// Validate server config
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}
	if c.Server.MaxConnections < 1 {
		return fmt.Errorf("server.max_connections must be at least 1")
	}
	if c.Server.QueryTimeout < 0 {
		return fmt.Errorf("server.query_timeout must be non-negative")
	}

	// Validate auth config
	validAuthMethods := map[string]bool{
		"cleartext":     true,
		"md5":           true,
		"scram-sha-256": true,
	}
	if !validAuthMethods[c.Auth.Method] {
		return fmt.Errorf("auth.method must be one of: cleartext, md5, scram-sha-256")
	}

	// Validate storage config
	validStorageTypes := map[string]bool{
		"local": true,
		"s3":    true,
	}
	if !validStorageTypes[c.Storage.Type] {
		return fmt.Errorf("storage.type must be one of: local, s3")
	}
	if c.Storage.Type == "s3" && c.Storage.S3 == nil {
		return fmt.Errorf("storage.s3 configuration required when storage.type is s3")
	}
	if c.Storage.Type == "s3" {
		if c.Storage.S3.Bucket == "" {
			return fmt.Errorf("storage.s3.bucket is required")
		}
		if c.Storage.S3.Region == "" {
			return fmt.Errorf("storage.s3.region is required")
		}
	}

	// Validate catalog config
	validCatalogTypes := map[string]bool{
		"sqlite":   true,
		"postgres": true,
	}
	if !validCatalogTypes[c.Catalog.Type] {
		return fmt.Errorf("catalog.type must be one of: sqlite, postgres")
	}
	if c.Catalog.Type == "sqlite" && c.Catalog.Path == "" {
		return fmt.Errorf("catalog.path is required when catalog.type is sqlite")
	}
	if c.Catalog.Type == "postgres" && c.Catalog.ConnectionString == "" {
		return fmt.Errorf("catalog.connection_string is required when catalog.type is postgres")
	}

	// Validate admin config
	if c.Admin.Enabled {
		if c.Admin.Port < 1 || c.Admin.Port > 65535 {
			return fmt.Errorf("admin.port must be between 1 and 65535 when admin is enabled")
		}
		if c.Admin.SessionTimeout <= 0 {
			return fmt.Errorf("admin.session_timeout must be positive when admin is enabled")
		}
	}

	return nil
}
