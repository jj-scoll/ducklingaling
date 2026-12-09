package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/migrate"
)

var (
	migrateFrom      string
	migrateTables    string
	migrateExclude   string
	migrateSchema    string
	migrateBatchSize int
	migrateResume    bool
	migrateDryRun    bool
	migrateRowByRow  bool
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Migrate data from PostgreSQL",
	Long: `Migrate data from a PostgreSQL database to DuckDB Layer.

This command connects to a PostgreSQL database and copies table schemas
and data to DuckDB using the DuckLake storage format.

By default, uses DuckDB's postgres_scanner for fast bulk migration (10-100x faster).
Falls back to row-by-row mode if postgres extension is unavailable.

Examples:
  # Migrate all tables from PostgreSQL (fast bulk mode)
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb"

  # Migrate specific tables
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb" --tables "users,orders"

  # Migrate all tables except certain ones
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb" --exclude "audit_log,temp_data"

  # Force row-by-row mode (slower but resumable)
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb" --row-by-row

  # Resume interrupted row-by-row migration
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb" --resume

  # Dry run to see what would be migrated
  ducklingaling migrate --from "postgresql://user:pass@localhost/mydb" --dry-run`,
	RunE: runMigrate,
}

func init() {
	rootCmd.AddCommand(migrateCmd)

	// Migration-specific flags
	migrateCmd.Flags().StringVar(&migrateFrom, "from", "", "PostgreSQL connection URL (required)")
	migrateCmd.Flags().StringVar(&migrateTables, "tables", "", "Comma-separated table list to include (default: all)")
	migrateCmd.Flags().StringVar(&migrateExclude, "exclude", "", "Comma-separated table list to exclude")
	migrateCmd.Flags().StringVar(&migrateSchema, "schema", "public", "Schema to migrate")
	migrateCmd.Flags().IntVar(&migrateBatchSize, "batch-size", 10000, "Rows per batch (row-by-row mode)")
	migrateCmd.Flags().BoolVar(&migrateResume, "resume", false, "Resume interrupted migration (row-by-row only)")
	migrateCmd.Flags().BoolVar(&migrateDryRun, "dry-run", false, "Show what would be migrated")
	migrateCmd.Flags().BoolVar(&migrateRowByRow, "row-by-row", false, "Use slower row-by-row migration (resumable)")

	// Mark required flags
	migrateCmd.MarkFlagRequired("from")
}

func runMigrate(cmd *cobra.Command, args []string) error {
	// Validate flags
	if migrateFrom == "" {
		return fmt.Errorf("--from flag is required")
	}

	if migrateBatchSize <= 0 {
		return fmt.Errorf("--batch-size must be greater than 0")
	}

	// Load configuration for DuckDB Layer
	cfg, err := loadMigrateConfig()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Create PostgreSQL source connection
	source, err := migrate.NewPostgresSource(migrateFrom)
	if err != nil {
		return fmt.Errorf("failed to create PostgreSQL source: %w", err)
	}

	// Connect to PostgreSQL
	fmt.Println("Connecting to PostgreSQL...")
	if err := source.Connect(); err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL: %w", err)
	}
	defer source.Close()

	// Get list of tables to migrate
	var tables []string
	if migrateTables != "" {
		// Parse comma-separated list
		tables = strings.Split(migrateTables, ",")
		for i := range tables {
			tables[i] = strings.TrimSpace(tables[i])
		}
	} else {
		// List all tables in the schema
		fmt.Printf("Discovering tables in schema '%s'...\n", migrateSchema)
		tables, err = source.ListTables(migrateSchema)
		if err != nil {
			return fmt.Errorf("failed to list tables: %w", err)
		}
	}

	// Apply exclusion filter if specified
	if migrateExclude != "" {
		excludeSet := make(map[string]bool)
		for _, t := range strings.Split(migrateExclude, ",") {
			excludeSet[strings.TrimSpace(t)] = true
		}

		var filtered []string
		var excluded []string
		for _, t := range tables {
			if excludeSet[t] {
				excluded = append(excluded, t)
			} else {
				filtered = append(filtered, t)
			}
		}
		if len(excluded) > 0 {
			fmt.Printf("Excluding %d tables: %s\n", len(excluded), strings.Join(excluded, ", "))
		}
		tables = filtered
	}

	if len(tables) == 0 {
		return fmt.Errorf("no tables found to migrate")
	}

	// Dry run mode
	if migrateDryRun {
		return runDryRun(source, tables)
	}

	// Initialize DuckDB engine
	fmt.Println("Initializing DuckDB engine...")
	eng, err := engine.NewEngine(cfg)
	if err != nil {
		return fmt.Errorf("failed to initialize engine: %w", err)
	}
	defer eng.Close()

	// Create migration instance
	migration := migrate.NewMigration(
		source,
		eng,
		migrate.WithProgress(printProgress),
		migrate.WithAutoSave(int64(migrateBatchSize)),
	)

	// Resume or start new migration
	if migrateResume {
		fmt.Println("Resuming migration (row-by-row mode)...")
		if err := migration.Resume(); err != nil {
			return fmt.Errorf("failed to resume migration: %w", err)
		}
	} else if migrateRowByRow {
		fmt.Printf("Starting row-by-row migration of %d tables...\n", len(tables))
		if err := migration.Run(tables, migrateBatchSize); err != nil {
			return fmt.Errorf("migration failed: %w", err)
		}
	} else {
		// Default: use bulk migration (much faster)
		fmt.Printf("Starting bulk migration of %d tables (using postgres_scanner)...\n", len(tables))
		if err := migration.RunBulk(tables); err != nil {
			return fmt.Errorf("migration failed: %w", err)
		}
	}

	// Print final summary
	state := migration.GetState()
	fmt.Println()
	fmt.Println("Migration completed successfully!")
	fmt.Printf("Total tables migrated: %d\n", len(state.TablesCompleted))
	fmt.Printf("Total rows migrated: %d\n", state.TotalRows)
	fmt.Printf("Duration: %s\n", state.UpdatedAt.Sub(state.StartedAt).Round(1e9))

	// Cleanup state file on success
	if err := migration.CleanupState(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to cleanup state file: %v\n", err)
	}

	return nil
}

func runDryRun(source *migrate.PostgresSource, tables []string) error {
	fmt.Println("Dry run mode - showing what would be migrated:")
	fmt.Println()

	totalRows := int64(0)

	for _, table := range tables {
		// Get table schema
		schema, err := source.GetTableSchema(table)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to get schema for table %s: %v\n", table, err)
			continue
		}

		fmt.Printf("Table: %s\n", table)
		fmt.Printf("  Columns: %d\n", len(schema.Columns))
		fmt.Print("  Schema:\n")
		for _, col := range schema.Columns {
			nullability := "NOT NULL"
			if col.Nullable {
				nullability = "NULL"
			}
			pkIndicator := ""
			if col.PrimaryKey {
				pkIndicator = " [PK]"
			}
			fmt.Printf("    - %s: %s %s%s\n", col.Name, col.Type, nullability, pkIndicator)
		}
		fmt.Println()
	}

	fmt.Printf("Total tables to migrate: %d\n", len(tables))
	if totalRows > 0 {
		fmt.Printf("Estimated total rows: %d\n", totalRows)
	}
	fmt.Println()
	fmt.Println("Note: Run without --dry-run to perform the actual migration")

	return nil
}

func printProgress(table string, rows, total int64) {
	// Print progress update
	fmt.Printf("\r[%s] Migrated %d rows (total: %d)", table, rows, total)
	os.Stdout.Sync()
}

func loadMigrateConfig() (*config.Config, error) {
	// If a config file was specified or found, load it
	if cfgFile != "" {
		return config.LoadConfig(cfgFile)
	}

	// Otherwise, create default config with migration-friendly settings
	cfg := config.DefaultConfig()

	// Ensure we have reasonable defaults for migration
	if cfg.Storage.Type == "" {
		cfg.Storage.Type = "local"
		cfg.Storage.Path = "./data"
	}

	if cfg.Catalog.Type == "" {
		cfg.Catalog.Type = "sqlite"
		cfg.Catalog.Path = "./catalog.db"
	}

	// Disable cache during migration for better performance
	cfg.Cache.Enabled = false

	// Increase connection limit for migration workload
	if cfg.Server.MaxConnections == 0 {
		cfg.Server.MaxConnections = 50
	}

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}
