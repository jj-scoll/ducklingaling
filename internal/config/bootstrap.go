package config

import (
	"crypto/md5"
	"fmt"
	"os"
	"strconv"
)

// Bootstrap initializes the config store with default configuration from environment
// variables if the database is empty. This is called on first startup.
func Bootstrap(store *ConfigStore) error {
	if store == nil {
		return nil
	}

	// Check if config already exists
	existingCfg, err := store.GetConfig()
	if err != nil {
		return fmt.Errorf("failed to check existing config: %w", err)
	}

	if existingCfg == nil {
		fmt.Println("[BOOTSTRAP] No config found in database, initializing from environment variables")
		cfg := buildConfigFromEnv()
		if err := store.SaveConfig(cfg); err != nil {
			return fmt.Errorf("failed to save initial config: %w", err)
		}
		fmt.Println("[BOOTSTRAP] Configuration saved to database")
	}

	// Check if users exist
	userCount, err := store.UserCount()
	if err != nil {
		return fmt.Errorf("failed to check existing users: %w", err)
	}

	if userCount == 0 {
		fmt.Println("[BOOTSTRAP] No users found in database, creating admin user")
		if err := bootstrapAdminUser(store); err != nil {
			return fmt.Errorf("failed to create admin user: %w", err)
		}
		fmt.Println("[BOOTSTRAP] Admin user created")
	}

	return nil
}

// buildConfigFromEnv creates a Config from environment variables.
func buildConfigFromEnv() *Config {
	cfg := DefaultConfig()

	// Server settings
	if v := os.Getenv("DUCKLINGALING_SERVER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}
	if v := os.Getenv("DUCKLINGALING_SERVER_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Server.MaxConnections = n
		}
	}

	// Admin settings
	if v := os.Getenv("DUCKLINGALING_ADMIN_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Admin.Port = port
		}
	}
	cfg.Admin.Enabled = true

	// Auth settings
	if v := os.Getenv("DUCKLINGALING_AUTH_METHOD"); v != "" {
		cfg.Auth.Method = v
	} else {
		cfg.Auth.Method = "md5"
	}

	// Storage settings
	if v := os.Getenv("DUCKLINGALING_STORAGE_TYPE"); v != "" {
		cfg.Storage.Type = v
	}
	if v := os.Getenv("DUCKLINGALING_STORAGE_PATH"); v != "" {
		cfg.Storage.Path = v
	}

	// S3 settings
	if v := os.Getenv("DUCKLINGALING_S3_BUCKET"); v != "" {
		cfg.Storage.S3.Bucket = v
	}
	if v := os.Getenv("DUCKLINGALING_S3_PREFIX"); v != "" {
		cfg.Storage.S3.Prefix = v
	}
	if v := os.Getenv("DUCKLINGALING_S3_REGION"); v != "" {
		cfg.Storage.S3.Region = v
	}
	if v := os.Getenv("DUCKLINGALING_S3_ENDPOINT"); v != "" {
		cfg.Storage.S3.Endpoint = v
	}
	cfg.Storage.S3.CredentialSource = "iam"
	refreshTrue := true
	cfg.Storage.S3.Refresh = &refreshTrue

	// Catalog settings
	if v := os.Getenv("DUCKLINGALING_CATALOG_TYPE"); v != "" {
		cfg.Catalog.Type = v
	}
	if v := os.Getenv("DUCKLINGALING_CATALOG_CONNECTION_STRING"); v != "" {
		cfg.Catalog.ConnectionString = v
	}

	// Cache settings
	cfg.Cache.Enabled = true
	if v := os.Getenv("DUCKLINGALING_CACHE_MAX_MEMORY"); v != "" {
		cfg.Cache.MaxMemory = v
	}
	if v := os.Getenv("DUCKLINGALING_CACHE_PATH"); v != "" {
		cfg.Cache.Path = v
	}

	// DuckDB settings
	if v := os.Getenv("DUCKLINGALING_DUCKDB_THREADS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.DuckDB.Threads = n
		}
	}
	if v := os.Getenv("DUCKLINGALING_DUCKDB_MEMORY_LIMIT"); v != "" {
		cfg.DuckDB.MemoryLimit = v
	}

	return cfg
}

// bootstrapAdminUser creates the initial admin user from environment variables.
func bootstrapAdminUser(store *ConfigStore) error {
	password := os.Getenv("DUCKLINGALING_ADMIN_PASSWORD")
	if password == "" {
		password = "admin" // Default password, should be changed
		fmt.Println("[BOOTSTRAP] WARNING: Using default admin password. Please change it via the admin UI!")
	}

	// Generate MD5 hash: md5(password + username)
	hash := md5.Sum([]byte(password + "admin"))
	passwordHash := fmt.Sprintf("md5%x", hash)

	user := &User{
		Username:     "admin",
		PasswordHash: passwordHash,
		Databases:    []string{"*"},
	}

	return store.SaveUser(user)
}

// BootstrapMinimal is used when we only have a catalog connection string.
// It returns the minimal config needed to start, with the expectation that
// full config will be loaded from the database.
type BootstrapConfig struct {
	CatalogConnectionString string
	AdminPassword           string
}

// GetBootstrapConfig reads the minimal bootstrap config from environment.
func GetBootstrapConfig() *BootstrapConfig {
	return &BootstrapConfig{
		CatalogConnectionString: os.Getenv("DUCKLINGALING_CATALOG_CONNECTION_STRING"),
		AdminPassword:           os.Getenv("DUCKLINGALING_ADMIN_PASSWORD"),
	}
}
