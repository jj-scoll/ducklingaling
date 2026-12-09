package config

import (
	"os"
	"testing"
	"time"
)

func TestApplyEnvOverrides_ServerConfig(t *testing.T) {
	// Setup
	cfg := DefaultConfig()

	// Set environment variables
	os.Setenv("DUCKLINGALING_SERVER_PORT", "5433")
	os.Setenv("DUCKLINGALING_SERVER_HOST", "127.0.0.1")
	os.Setenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS", "200")
	os.Setenv("DUCKLINGALING_SERVER_QUERY_TIMEOUT", "60s")
	defer func() {
		os.Unsetenv("DUCKLINGALING_SERVER_PORT")
		os.Unsetenv("DUCKLINGALING_SERVER_HOST")
		os.Unsetenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS")
		os.Unsetenv("DUCKLINGALING_SERVER_QUERY_TIMEOUT")
	}()

	// Apply overrides
	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	// Verify
	if cfg.Server.Port != 5433 {
		t.Errorf("Expected port 5433, got %d", cfg.Server.Port)
	}
	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("Expected host 127.0.0.1, got %s", cfg.Server.Host)
	}
	if cfg.Server.MaxConnections != 200 {
		t.Errorf("Expected max connections 200, got %d", cfg.Server.MaxConnections)
	}
	if cfg.Server.QueryTimeout != 60*time.Second {
		t.Errorf("Expected query timeout 60s, got %v", cfg.Server.QueryTimeout)
	}
}

func TestApplyEnvOverrides_AuthConfig(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_AUTH_METHOD", "scram-sha-256")
	os.Setenv("DUCKLINGALING_AUTH_USERS_FILE", "/etc/duckdblayer/users.yaml")
	defer func() {
		os.Unsetenv("DUCKLINGALING_AUTH_METHOD")
		os.Unsetenv("DUCKLINGALING_AUTH_USERS_FILE")
	}()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	if cfg.Auth.Method != "scram-sha-256" {
		t.Errorf("Expected auth method scram-sha-256, got %s", cfg.Auth.Method)
	}
	if cfg.Auth.UsersFile != "/etc/duckdblayer/users.yaml" {
		t.Errorf("Expected users file /etc/duckdblayer/users.yaml, got %s", cfg.Auth.UsersFile)
	}
}

func TestApplyEnvOverrides_StorageConfig(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_STORAGE_TYPE", "local")
	os.Setenv("DUCKLINGALING_STORAGE_PATH", "/var/lib/duckdblayer")
	defer func() {
		os.Unsetenv("DUCKLINGALING_STORAGE_TYPE")
		os.Unsetenv("DUCKLINGALING_STORAGE_PATH")
	}()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	if cfg.Storage.Type != "local" {
		t.Errorf("Expected storage type local, got %s", cfg.Storage.Type)
	}
	if cfg.Storage.Path != "/var/lib/duckdblayer" {
		t.Errorf("Expected storage path /var/lib/duckdblayer, got %s", cfg.Storage.Path)
	}
}

func TestApplyEnvOverrides_S3Config(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_STORAGE_TYPE", "s3")
	os.Setenv("DUCKLINGALING_STORAGE_S3_BUCKET", "my-bucket")
	os.Setenv("DUCKLINGALING_STORAGE_S3_PREFIX", "duckdb/")
	os.Setenv("DUCKLINGALING_STORAGE_S3_REGION", "us-east-1")
	os.Setenv("DUCKLINGALING_STORAGE_S3_ENDPOINT", "https://s3.example.com")
	defer func() {
		os.Unsetenv("DUCKLINGALING_STORAGE_TYPE")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_BUCKET")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_PREFIX")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_REGION")
		os.Unsetenv("DUCKLINGALING_STORAGE_S3_ENDPOINT")
	}()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	if cfg.Storage.Type != "s3" {
		t.Errorf("Expected storage type s3, got %s", cfg.Storage.Type)
	}
	if cfg.Storage.S3 == nil {
		t.Fatal("Expected S3 config to be initialized")
	}
	if cfg.Storage.S3.Bucket != "my-bucket" {
		t.Errorf("Expected bucket my-bucket, got %s", cfg.Storage.S3.Bucket)
	}
	if cfg.Storage.S3.Prefix != "duckdb/" {
		t.Errorf("Expected prefix duckdb/, got %s", cfg.Storage.S3.Prefix)
	}
	if cfg.Storage.S3.Region != "us-east-1" {
		t.Errorf("Expected region us-east-1, got %s", cfg.Storage.S3.Region)
	}
	if cfg.Storage.S3.Endpoint != "https://s3.example.com" {
		t.Errorf("Expected endpoint https://s3.example.com, got %s", cfg.Storage.S3.Endpoint)
	}
}

func TestApplyEnvOverrides_CatalogConfig(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_CATALOG_TYPE", "postgres")
	os.Setenv("DUCKLINGALING_CATALOG_CONNECTION_STRING", "postgresql://localhost/catalog")
	defer func() {
		os.Unsetenv("DUCKLINGALING_CATALOG_TYPE")
		os.Unsetenv("DUCKLINGALING_CATALOG_CONNECTION_STRING")
	}()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	if cfg.Catalog.Type != "postgres" {
		t.Errorf("Expected catalog type postgres, got %s", cfg.Catalog.Type)
	}
	if cfg.Catalog.ConnectionString != "postgresql://localhost/catalog" {
		t.Errorf("Expected connection string postgresql://localhost/catalog, got %s", cfg.Catalog.ConnectionString)
	}
}

func TestApplyEnvOverrides_CacheConfig(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_CACHE_ENABLED", "false")
	os.Setenv("DUCKLINGALING_CACHE_MAX_MEMORY", "2GB")
	defer func() {
		os.Unsetenv("DUCKLINGALING_CACHE_ENABLED")
		os.Unsetenv("DUCKLINGALING_CACHE_MAX_MEMORY")
	}()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	if cfg.Cache.Enabled != false {
		t.Errorf("Expected cache enabled false, got %v", cfg.Cache.Enabled)
	}
	if cfg.Cache.MaxMemory != "2GB" {
		t.Errorf("Expected max memory 2GB, got %s", cfg.Cache.MaxMemory)
	}
}

func TestApplyEnvOverrides_InvalidPort(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_SERVER_PORT", "invalid")
	defer os.Unsetenv("DUCKLINGALING_SERVER_PORT")

	err := ApplyEnvOverrides(cfg)
	if err == nil {
		t.Error("Expected error for invalid port, got nil")
	}
}

func TestApplyEnvOverrides_InvalidMaxConnections(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS", "not-a-number")
	defer os.Unsetenv("DUCKLINGALING_SERVER_MAX_CONNECTIONS")

	err := ApplyEnvOverrides(cfg)
	if err == nil {
		t.Error("Expected error for invalid max connections, got nil")
	}
}

func TestApplyEnvOverrides_InvalidTimeout(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_SERVER_QUERY_TIMEOUT", "invalid-duration")
	defer os.Unsetenv("DUCKLINGALING_SERVER_QUERY_TIMEOUT")

	err := ApplyEnvOverrides(cfg)
	if err == nil {
		t.Error("Expected error for invalid timeout, got nil")
	}
}

func TestApplyEnvOverrides_InvalidCacheEnabled(t *testing.T) {
	cfg := DefaultConfig()

	os.Setenv("DUCKLINGALING_CACHE_ENABLED", "yes")
	defer os.Unsetenv("DUCKLINGALING_CACHE_ENABLED")

	err := ApplyEnvOverrides(cfg)
	if err == nil {
		t.Error("Expected error for invalid cache enabled value, got nil")
	}
}

func TestListEnvOverrides(t *testing.T) {
	// Set some test environment variables
	os.Setenv("DUCKLINGALING_SERVER_PORT", "5433")
	os.Setenv("DUCKLINGALING_AUTH_METHOD", "scram-sha-256")
	os.Setenv("OTHER_VAR", "should-not-appear")
	defer func() {
		os.Unsetenv("DUCKLINGALING_SERVER_PORT")
		os.Unsetenv("DUCKLINGALING_AUTH_METHOD")
		os.Unsetenv("OTHER_VAR")
	}()

	overrides := ListEnvOverrides()

	// Should contain DUCKLINGALING_ vars
	found := make(map[string]bool)
	for _, override := range overrides {
		if override == "DUCKLINGALING_SERVER_PORT=5433" {
			found["port"] = true
		}
		if override == "DUCKLINGALING_AUTH_METHOD=scram-sha-256" {
			found["method"] = true
		}
	}

	if !found["port"] {
		t.Error("Expected to find DUCKLINGALING_SERVER_PORT in overrides")
	}
	if !found["method"] {
		t.Error("Expected to find DUCKLINGALING_AUTH_METHOD in overrides")
	}

	// Should not contain OTHER_VAR
	for _, override := range overrides {
		if override == "OTHER_VAR=should-not-appear" {
			t.Error("Should not include non-DUCKLINGALING variables")
		}
	}
}

func TestApplyEnvOverrides_NoOverrides(t *testing.T) {
	// Ensure no DUCKLINGALING_ env vars are set
	for _, env := range os.Environ() {
		if len(env) > 12 && env[:12] == "DUCKLINGALING_" {
			parts := []byte(env)
			for i := 0; i < len(parts); i++ {
				if parts[i] == '=' {
					os.Unsetenv(string(parts[:i]))
					break
				}
			}
		}
	}

	original := DefaultConfig()
	cfg := DefaultConfig()

	err := ApplyEnvOverrides(cfg)
	if err != nil {
		t.Fatalf("ApplyEnvOverrides failed: %v", err)
	}

	// Config should remain unchanged
	if cfg.Server.Port != original.Server.Port {
		t.Errorf("Port should not change when no env override set")
	}
	if cfg.Server.Host != original.Server.Host {
		t.Errorf("Host should not change when no env override set")
	}
}
