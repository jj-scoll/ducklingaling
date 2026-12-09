package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/jj-scoll/ducklingaling/internal/admin"
	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/pgwire"
)

var (
	serverPort int
	serverHost string
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the DuckDB Layer server",
	Long: `Start the DuckDB Layer server with the PostgreSQL wire protocol.

The server will listen for PostgreSQL client connections and provide
access to DuckDB databases with connection pooling, caching, and
observability features.`,
	RunE: runServe,
}

func init() {
	rootCmd.AddCommand(serveCmd)

	// Server-specific flags
	serveCmd.Flags().IntVarP(&serverPort, "port", "p", 0, "server port (default from config or 5432)")
	serveCmd.Flags().StringVar(&serverHost, "host", "", "server host (default from config or 0.0.0.0)")

	// Bind flags to viper
	viper.BindPFlag("server.port", serveCmd.Flags().Lookup("port"))
	viper.BindPFlag("server.host", serveCmd.Flags().Lookup("host"))
}

func runServe(cmd *cobra.Command, args []string) error {
	// Load configuration
	cfg, configPath, configStore, err := loadServerConfig()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}
	// Close config store on exit
	if configStore != nil {
		defer configStore.Close()
	}

	// Apply flag overrides
	if serverPort != 0 {
		cfg.Server.Port = serverPort
	}
	if serverHost != "" {
		cfg.Server.Host = serverHost
	}

	// Print startup message
	printStartupMessage(cfg)

	// Set up signal handling for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start server in a goroutine (placeholder for now)
	errChan := make(chan error, 1)
	go func() {
		errChan <- startServer(ctx, cfg, configPath, configStore)
	}()

	// Wait for either an error or a shutdown signal
	select {
	case err := <-errChan:
		if err != nil {
			return fmt.Errorf("server error: %w", err)
		}
		return nil
	case sig := <-sigChan:
		fmt.Fprintf(os.Stderr, "\nReceived signal %v, shutting down gracefully...\n", sig)
		cancel()

		// Wait for server to finish shutting down
		if err := <-errChan; err != nil && err != context.Canceled {
			return fmt.Errorf("error during shutdown: %w", err)
		}

		fmt.Fprintln(os.Stderr, "Server stopped")
		return nil
	}
}

// loadServerConfig returns the config, config file path (if any), and config store (if using DB).
// Priority:
// 1. Config file (--config flag or found config.yaml)
// 2. Database-backed config (if DUCKLINGALING_CATALOG_CONNECTION_STRING is set)
// 3. Default config with env var overrides
func loadServerConfig() (*config.Config, string, *config.ConfigStore, error) {
	// If a config file was specified or found, load it
	if cfgFile != "" || viper.ConfigFileUsed() != "" {
		configPath := cfgFile
		if configPath == "" {
			configPath = viper.ConfigFileUsed()
		}
		cfg, err := config.LoadConfig(configPath)
		return cfg, configPath, nil, err
	}

	// Check for database-backed configuration
	catalogConnString := os.Getenv("DUCKLINGALING_CATALOG_CONNECTION_STRING")
	if catalogConnString != "" {
		fmt.Println("[CONFIG] Database-backed configuration enabled")

		// Connect to config store
		store, err := config.NewConfigStore(catalogConnString)
		if err != nil {
			return nil, "", nil, fmt.Errorf("failed to connect to config database: %w", err)
		}

		// Bootstrap if needed (creates default config/users from env vars)
		if err := config.Bootstrap(store); err != nil {
			store.Close()
			return nil, "", nil, fmt.Errorf("failed to bootstrap config: %w", err)
		}

		// Load config from database
		cfg, err := store.GetConfig()
		if err != nil {
			store.Close()
			return nil, "", nil, fmt.Errorf("failed to load config from database: %w", err)
		}

		if cfg == nil {
			store.Close()
			return nil, "", nil, fmt.Errorf("no config found in database after bootstrap")
		}

		// Ensure catalog connection string is set (it might not be in stored config)
		cfg.Catalog.ConnectionString = catalogConnString

		// Validate the configuration
		if err := cfg.Validate(); err != nil {
			store.Close()
			return nil, "", nil, fmt.Errorf("invalid configuration: %w", err)
		}

		fmt.Println("[CONFIG] Configuration loaded from database")
		return cfg, "", store, nil
	}

	// Otherwise, create default config and apply viper overrides
	cfg := config.DefaultConfig()

	// Apply viper settings (from env vars or flags)
	if viper.IsSet("server.port") {
		cfg.Server.Port = viper.GetInt("server.port")
	}
	if viper.IsSet("server.host") {
		cfg.Server.Host = viper.GetString("server.host")
	}

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, "", nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, "", nil, nil
}

func printStartupMessage(cfg *config.Config) {
	// Print a nice ASCII banner
	fmt.Println()
	fmt.Println("  ╔═══════════════════════════════════════════════════════════╗")
	fmt.Println("  ║                                                           ║")
	fmt.Println("  ║   DuckDB Layer - PostgreSQL Wire Protocol for DuckDB      ║")
	fmt.Println("  ║                                                           ║")
	fmt.Println("  ╚═══════════════════════════════════════════════════════════╝")
	fmt.Println()
}

// printVersionInfo prints version information after engine initialization
func printVersionInfo(versionInfo *engine.VersionInfo) {
	fmt.Println("  Versions:")
	fmt.Printf("    DuckDB:   %s\n", versionInfo.DuckDBVersion)
	fmt.Printf("    DuckLake: %s\n", versionInfo.DuckLakeVersion)
	fmt.Printf("    Platform: %s\n", versionInfo.Platform)
	fmt.Println()
}

// printConfigSummary prints configuration summary
func printConfigSummary(cfg *config.Config) {
	fmt.Println("  Configuration:")
	fmt.Printf("    Listen:     %s:%d\n", cfg.Server.Host, cfg.Server.Port)
	fmt.Printf("    Storage:    %s", cfg.Storage.Type)
	if cfg.Storage.Type == "local" {
		fmt.Printf(" (%s)", cfg.Storage.Path)
	} else if cfg.Storage.Type == "s3" && cfg.Storage.S3 != nil {
		fmt.Printf(" (s3://%s)", cfg.Storage.S3.Bucket)
	}
	fmt.Println()
	fmt.Printf("    Catalog:    %s", cfg.Catalog.Type)
	if cfg.Catalog.Type == "sqlite" {
		fmt.Printf(" (%s)", cfg.Catalog.Path)
	} else if cfg.Catalog.Type == "postgres" {
		fmt.Printf(" (PostgreSQL)")
	}
	fmt.Println()
	fmt.Printf("    Auth:       %s\n", cfg.Auth.Method)
	fmt.Printf("    Cache:      ")
	if cfg.Cache.Enabled {
		fmt.Printf("enabled (%s, %s)\n", cfg.Cache.MaxMemory, cfg.Cache.Path)
	} else {
		fmt.Println("disabled")
	}
	fmt.Printf("    Max Conns:  %d\n", cfg.Server.MaxConnections)
	fmt.Printf("    Timeout:    %s\n", cfg.Server.QueryTimeout)
	if cfg.Admin.Enabled {
		fmt.Printf("    Admin UI:   http://%s:%d/admin/\n", cfg.Server.Host, cfg.Admin.Port)
	} else {
		fmt.Println("    Admin UI:   disabled")
	}

	// Show DuckDB resource limits if configured
	if cfg.DuckDB.Threads > 0 || cfg.DuckDB.MemoryLimit != "" {
		fmt.Println()
		fmt.Println("  DuckDB Limits:")
		if cfg.DuckDB.Threads > 0 {
			fmt.Printf("    Threads:    %d\n", cfg.DuckDB.Threads)
		}
		if cfg.DuckDB.MemoryLimit != "" {
			fmt.Printf("    Memory:     %s\n", cfg.DuckDB.MemoryLimit)
		}
	}

	// Show maintenance config if enabled
	if cfg.Maintenance.Enabled {
		fmt.Println()
		fmt.Println("  Maintenance:")
		if cfg.Maintenance.CheckpointInterval > 0 {
			fmt.Printf("    Checkpoint: every %s\n", cfg.Maintenance.CheckpointInterval)
		}
		if cfg.Maintenance.DryRun {
			fmt.Println("    Mode:       DRY RUN (no actual cleanup)")
		}
	}

	fmt.Println()
	fmt.Println("  ─────────────────────────────────────────────────────────────")
	fmt.Println("  Ready to accept connections. Press Ctrl+C to stop.")
	fmt.Println()
}

// printDuckDBCommands prints equivalent DuckDB CLI commands for direct access
func printDuckDBCommands(cfg *config.Config) {
	fmt.Println("  ─────────────────────────────────────────────────────────────")
	fmt.Println("  Direct DuckDB Access (without this service):")
	fmt.Println()
	fmt.Println("  # Start DuckDB CLI")
	fmt.Println("  duckdb")
	fmt.Println()
	fmt.Println("  # Load DuckLake extension")
	fmt.Println("  INSTALL ducklake; LOAD ducklake;")
	fmt.Println()

	// S3 configuration if using S3 storage
	if cfg.Storage.Type == "s3" && cfg.Storage.S3 != nil {
		fmt.Println("  # Configure S3 access")
		fmt.Println("  INSTALL httpfs; LOAD httpfs;")
		fmt.Println("  INSTALL aws; LOAD aws;")
		fmt.Println()
		switch cfg.Storage.S3.CredentialSource {
		case "sso":
			fmt.Printf("  # First, login to AWS SSO:\n")
			fmt.Printf("  # aws sso login --profile %s\n", cfg.Storage.S3.Profile)
			fmt.Println()
			fmt.Println("  CREATE SECRET s3_secret (")
			fmt.Println("    TYPE S3,")
			fmt.Printf("    PROVIDER CREDENTIAL_CHAIN,\n")
			fmt.Printf("    CHAIN 'sso',\n")
			fmt.Printf("    PROFILE '%s',\n", cfg.Storage.S3.Profile)
			fmt.Printf("    REGION '%s'\n", cfg.Storage.S3.Region)
			fmt.Println("  );")
		case "profile":
			fmt.Println("  CREATE SECRET s3_secret (")
			fmt.Println("    TYPE S3,")
			fmt.Printf("    PROVIDER CREDENTIAL_CHAIN,\n")
			fmt.Printf("    PROFILE '%s',\n", cfg.Storage.S3.Profile)
			fmt.Printf("    REGION '%s'\n", cfg.Storage.S3.Region)
			fmt.Println("  );")
		case "env":
			fmt.Println("  CREATE SECRET s3_secret (")
			fmt.Println("    TYPE S3,")
			fmt.Println("    KEY_ID '<your-access-key>',")
			fmt.Println("    SECRET '<your-secret-key>',")
			fmt.Printf("    REGION '%s'\n", cfg.Storage.S3.Region)
			fmt.Println("  );")
		case "iam":
			fmt.Println("  CREATE SECRET s3_secret (")
			fmt.Println("    TYPE S3,")
			fmt.Println("    PROVIDER CREDENTIAL_CHAIN,")
			fmt.Printf("    REGION '%s'\n", cfg.Storage.S3.Region)
			fmt.Println("  );")
		default:
			fmt.Printf("  SET s3_region = '%s';\n", cfg.Storage.S3.Region)
		}
		if cfg.Storage.S3.Endpoint != "" {
			fmt.Printf("  SET s3_endpoint = '%s';\n", cfg.Storage.S3.Endpoint)
		}
		fmt.Println()
	}

	// Build the ATTACH command
	fmt.Println("  # Attach DuckLake catalog")
	var dataPath string
	if cfg.Storage.Type == "s3" && cfg.Storage.S3 != nil {
		dataPath = fmt.Sprintf("s3://%s/", cfg.Storage.S3.Bucket)
		if cfg.Storage.S3.Prefix != "" {
			dataPath = fmt.Sprintf("s3://%s/%s", cfg.Storage.S3.Bucket, cfg.Storage.S3.Prefix)
		}
	} else {
		dataPath = cfg.Storage.Path
	}

	if cfg.Catalog.Type == "sqlite" {
		fmt.Printf("  ATTACH 'ducklake:%s' AS lake (DATA_PATH '%s');\n",
			cfg.Catalog.Path, dataPath)
	} else if cfg.Catalog.Type == "postgres" {
		// For postgres, show how to get the connection string
		// DuckLake requires libpq format: postgres:dbname=x user=x password=x host=x port=x
		// DATA_PATH must be specified separately with parentheses syntax
		if cfg.Catalog.AWSSecret != nil && cfg.Catalog.AWSSecret.Name != "" {
			fmt.Println("  # Fetch credentials from AWS Secrets Manager:")
			fmt.Printf("  # SECRET=$(aws secretsmanager get-secret-value --secret-id '%s'", cfg.Catalog.AWSSecret.Name)
			if cfg.Catalog.AWSSecret.Region != "" {
				fmt.Printf(" --region '%s'", cfg.Catalog.AWSSecret.Region)
			}
			if cfg.Catalog.AWSSecret.Profile != "" {
				fmt.Printf(" --profile '%s'", cfg.Catalog.AWSSecret.Profile)
			}
			fmt.Println(" --query SecretString --output text)")
			fmt.Println("  # Parse JSON: echo $SECRET | jq -r '.username, .password, .host, .port, .dbname'")
			fmt.Println()
			fmt.Println("  # DuckLake uses libpq format (NOT URI format):")
			fmt.Println("  ATTACH 'ducklake:postgres:dbname=<dbname> user=<user> password=<pass> host=<host> port=<port>'")
			fmt.Printf("    AS lake (DATA_PATH '%s');\n", dataPath)
		} else if cfg.Catalog.ConnectionString != "" {
			// Convert to libpq format for display
			libpqConn := convertToLibpqForDisplay(cfg.Catalog.ConnectionString)
			fmt.Println("  # DuckLake uses libpq format (NOT URI format):")
			fmt.Printf("  ATTACH 'ducklake:%s'\n", maskPassword(libpqConn))
			fmt.Printf("    AS lake (DATA_PATH '%s');\n", dataPath)
		} else {
			fmt.Println("  # DuckLake uses libpq format (NOT URI format):")
			fmt.Println("  ATTACH 'ducklake:postgres:dbname=<db> user=<user> password=<pass> host=<host> port=5432'")
			fmt.Printf("    AS lake (DATA_PATH '%s');\n", dataPath)
		}
	}
	fmt.Println()

	fmt.Println("  # Query your data")
	fmt.Println("  SELECT * FROM lake.your_table LIMIT 10;")
	fmt.Println()

	// Show AWS Secrets Manager setup if using postgres with AWS secret
	if cfg.Catalog.Type == "postgres" && cfg.Catalog.AWSSecret != nil && cfg.Catalog.AWSSecret.Name != "" {
		printAWSSecretSetup(cfg)
	}
}

// maskPassword masks password in a connection string for safe display
func maskPassword(connStr string) string {
	// Handle both URI and libpq formats
	// URI: postgres://user:pass@host:port/db
	// libpq: dbname=db user=user password=pass host=host port=port
	if strings.Contains(connStr, "://") {
		// URI format - mask between : and @
		return regexp.MustCompile(`(://[^:]+:)[^@]+(@)`).ReplaceAllString(connStr, "${1}****${2}")
	}
	// libpq format - mask password=value
	return regexp.MustCompile(`password=\S+`).ReplaceAllString(connStr, "password=****")
}

// convertToLibpqForDisplay converts a PostgreSQL URI to libpq format for display
// DuckLake requires: postgres:dbname=mydb user=myuser host=localhost port=5432
func convertToLibpqForDisplay(connStr string) string {
	if connStr == "" {
		return ""
	}

	// Already in libpq format
	if !strings.Contains(connStr, "://") {
		if strings.HasPrefix(connStr, "postgres:") {
			return connStr
		}
		return "postgres:" + connStr
	}

	// Parse URI format: postgres://user:password@host:port/dbname
	connStr = strings.TrimPrefix(connStr, "postgresql://")
	connStr = strings.TrimPrefix(connStr, "postgres://")

	var user, password, host, port, dbname string
	port = "5432" // default

	// Split on @ to get credentials and host parts
	if atIdx := strings.LastIndex(connStr, "@"); atIdx != -1 {
		credentials := connStr[:atIdx]
		hostPart := connStr[atIdx+1:]

		// Parse credentials (user:password or just user)
		if colonIdx := strings.Index(credentials, ":"); colonIdx != -1 {
			user = credentials[:colonIdx]
			password = credentials[colonIdx+1:]
		} else {
			user = credentials
		}

		// URL decode the user (e.g., %40 -> @)
		if decoded, err := urlDecode(user); err == nil {
			user = decoded
		}

		// Parse host:port/dbname
		if slashIdx := strings.Index(hostPart, "/"); slashIdx != -1 {
			dbname = hostPart[slashIdx+1:]
			hostPart = hostPart[:slashIdx]
		}

		if colonIdx := strings.LastIndex(hostPart, ":"); colonIdx != -1 {
			host = hostPart[:colonIdx]
			port = hostPart[colonIdx+1:]
		} else {
			host = hostPart
		}
	}

	// Build libpq format
	var parts []string
	if dbname != "" {
		parts = append(parts, "dbname="+dbname)
	}
	if user != "" {
		parts = append(parts, "user="+user)
	}
	if password != "" {
		parts = append(parts, "password="+password)
	}
	if host != "" {
		parts = append(parts, "host="+host)
	}
	if port != "" {
		parts = append(parts, "port="+port)
	}

	return "postgres:" + strings.Join(parts, " ")
}

// urlDecode decodes URL-encoded strings (e.g., %40 -> @)
func urlDecode(s string) (string, error) {
	var result strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			// Parse hex digits
			hex := s[i+1 : i+3]
			var val int
			_, err := fmt.Sscanf(hex, "%x", &val)
			if err == nil {
				result.WriteByte(byte(val))
				i += 2
				continue
			}
		}
		result.WriteByte(s[i])
	}
	return result.String(), nil
}

// printAWSSecretSetup prints AWS Secrets Manager setup instructions
func printAWSSecretSetup(cfg *config.Config) {
	fmt.Println("  ─────────────────────────────────────────────────────────────")
	fmt.Println("  AWS Secrets Manager Setup:")
	fmt.Println()
	fmt.Printf("  # Secret name: %s\n", cfg.Catalog.AWSSecret.Name)
	if cfg.Catalog.AWSSecret.Region != "" {
		fmt.Printf("  # Region: %s\n", cfg.Catalog.AWSSecret.Region)
	}
	if cfg.Catalog.AWSSecret.Profile != "" {
		fmt.Printf("  # Profile: %s\n", cfg.Catalog.AWSSecret.Profile)
	}
	fmt.Println()
	fmt.Println("  # Create the secret with AWS CLI:")
	fmt.Printf("  aws secretsmanager create-secret \\\n")
	fmt.Printf("    --name '%s' \\\n", cfg.Catalog.AWSSecret.Name)
	if cfg.Catalog.AWSSecret.Region != "" {
		fmt.Printf("    --region '%s' \\\n", cfg.Catalog.AWSSecret.Region)
	}
	fmt.Println("    --secret-string '{")
	fmt.Println("      \"username\": \"your_db_user\",")
	fmt.Println("      \"password\": \"your_db_password\",")
	fmt.Println("      \"host\": \"your-rds-endpoint.amazonaws.com\",")
	fmt.Println("      \"port\": 5432,")
	fmt.Println("      \"dbname\": \"ducklake_catalog\"")
	fmt.Println("    }'")
	fmt.Println()
	fmt.Println("  # Or update an existing secret:")
	fmt.Printf("  aws secretsmanager put-secret-value \\\n")
	fmt.Printf("    --secret-id '%s' \\\n", cfg.Catalog.AWSSecret.Name)
	if cfg.Catalog.AWSSecret.Region != "" {
		fmt.Printf("    --region '%s' \\\n", cfg.Catalog.AWSSecret.Region)
	}
	fmt.Println("    --secret-string '{...}'")
	fmt.Println()
	fmt.Println("  # Retrieve the secret (for verification):")
	fmt.Printf("  aws secretsmanager get-secret-value \\\n")
	fmt.Printf("    --secret-id '%s'", cfg.Catalog.AWSSecret.Name)
	if cfg.Catalog.AWSSecret.Region != "" {
		fmt.Printf(" \\\n    --region '%s'", cfg.Catalog.AWSSecret.Region)
	}
	if cfg.Catalog.AWSSecret.Profile != "" {
		fmt.Printf(" \\\n    --profile '%s'", cfg.Catalog.AWSSecret.Profile)
	}
	fmt.Println()
	fmt.Println()
}

func startServer(ctx context.Context, cfg *config.Config, configPath string, configStore *config.ConfigStore) error {
	// Initialize DuckDB engine
	eng, err := engine.NewEngine(cfg)
	if err != nil {
		return fmt.Errorf("failed to initialize engine: %w", err)
	}
	defer eng.Close()

	// Initialize database (load DuckLake, create schema if needed)
	if err := engine.InitDatabase(eng); err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}

	// Query and print version information
	if versionInfo, err := eng.GetVersionInfo(ctx); err == nil {
		printVersionInfo(versionInfo)
	}

	// Print configuration summary
	printConfigSummary(cfg)

	// Print equivalent DuckDB commands for direct access
	printDuckDBCommands(cfg)

	// Warmup cache with all lake tables for fast first queries
	// Run async so it doesn't block server startup or user queries
	if cfg.Cache.Enabled {
		go func() {
			fmt.Printf("[STARTUP] Starting async cache warmup...\n")
			if err := eng.WarmupCache(); err != nil {
				fmt.Printf("[STARTUP] Warning: cache warmup failed: %v\n", err)
			}
			fmt.Printf("[STARTUP] Cache warmup complete\n")
		}()
	}

	// Load users for authentication
	var usersConfig *config.UsersConfig
	if configStore != nil {
		// Load users from database
		usersConfig, err = configStore.GetUsers()
		if err != nil {
			return fmt.Errorf("failed to load users from database: %w", err)
		}
		fmt.Printf("[AUTH] Loaded %d users from database\n", len(usersConfig.Users))
	} else {
		// Fall back to file-based users
		usersConfig, err = config.LoadUsers(cfg.Auth.UsersFile)
		if err != nil {
			return fmt.Errorf("failed to load users: %w", err)
		}
	}

	// Create authenticator based on configured method
	var authenticator pgwire.Authenticator
	switch cfg.Auth.Method {
	case "md5":
		authenticator = pgwire.NewMD5Authenticator(usersConfig.Users)
	case "cleartext":
		authenticator = pgwire.NewCleartextAuthenticator(usersConfig.Users)
	default:
		return fmt.Errorf("unsupported authentication method: %s", cfg.Auth.Method)
	}

	// Create pgwire server
	serverCfg := pgwire.DefaultConfig()
	serverCfg.MaxConnections = cfg.Server.MaxConnections
	serverCfg.ReadTimeout = cfg.Server.QueryTimeout
	serverCfg.WriteTimeout = cfg.Server.QueryTimeout

	server := pgwire.NewServer(serverCfg, eng)
	server.SetAuthenticator(authenticator)

	// Start listening
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)

	// Run server in goroutine so we can handle shutdown
	errChan := make(chan error, 1)
	go func() {
		errChan <- server.ListenAndServe(addr)
	}()

	// Start admin server if enabled
	var adminServer *admin.AdminServer
	if cfg.Admin.Enabled {
		var err error
		adminServer, err = admin.NewAdminServer(cfg, eng, configPath)
		if err != nil {
			return fmt.Errorf("failed to create admin server: %w", err)
		}
		// Link pgwire server for 2FA connection approval
		adminServer.SetPgwireServer(server)
		// Link config store for DB-backed user/config management
		if configStore != nil {
			adminServer.SetConfigStore(configStore)
		}
		adminAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Admin.Port)
		go func() {
			fmt.Printf("Admin web UI listening on %s\n", adminAddr)
			if err := adminServer.ListenAndServe(adminAddr); err != nil && err != http.ErrServerClosed {
				fmt.Printf("Admin server error: %v\n", err)
			}
		}()
	}

	// Wait for shutdown signal or server error
	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		// Graceful shutdown
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.QueryTimeout)
		defer cancel()
		if adminServer != nil {
			adminServer.Shutdown(shutdownCtx)
		}
		return server.Shutdown(shutdownCtx)
	}
}
