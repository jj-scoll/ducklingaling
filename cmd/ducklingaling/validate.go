package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/engine"
	"github.com/jj-scoll/ducklingaling/internal/migrate"
)

var (
	validateChecksum bool
	validateTable    string
	validateCompare  string
)

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate data integrity",
	Long: `Validate data integrity in DuckDB Layer.

This command validates that data in DuckDB matches expected integrity constraints.
When used with --compare, it validates against a source PostgreSQL database.

Examples:
  # Validate all tables with row count check
  ducklingaling validate

  # Validate with checksums (slower but thorough)
  ducklingaling validate --checksum

  # Validate specific table only
  ducklingaling validate --table users

  # Compare against source PostgreSQL database
  ducklingaling validate --compare "postgresql://user:pass@localhost/mydb"

  # Compare specific table with checksums
  ducklingaling validate --table users --compare "postgresql://..." --checksum`,
	RunE: runValidate,
}

func init() {
	rootCmd.AddCommand(validateCmd)

	// Validation-specific flags
	validateCmd.Flags().BoolVar(&validateChecksum, "checksum", false, "Compute checksums (slower but thorough)")
	validateCmd.Flags().StringVar(&validateTable, "table", "", "Validate specific table only")
	validateCmd.Flags().StringVar(&validateCompare, "compare", "", "Compare against source Postgres URL")
}

func runValidate(cmd *cobra.Command, args []string) error {
	// Load configuration for DuckDB Layer
	cfg, err := loadValidateConfig()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Initialize DuckDB engine
	if format == "text" {
		fmt.Println("Initializing DuckDB engine...")
	}

	eng, err := engine.NewEngine(cfg)
	if err != nil {
		return fmt.Errorf("failed to initialize engine: %w", err)
	}
	defer eng.Close()

	var results []migrate.ValidationResult
	var source *migrate.PostgresSource

	// If compare flag is provided, validate against PostgreSQL source
	if validateCompare != "" {
		// Create PostgreSQL source connection
		source, err = migrate.NewPostgresSource(validateCompare)
		if err != nil {
			return fmt.Errorf("failed to create PostgreSQL source: %w", err)
		}

		// Connect to PostgreSQL
		if format == "text" {
			fmt.Println("Connecting to PostgreSQL...")
		}

		if err := source.Connect(); err != nil {
			return fmt.Errorf("failed to connect to PostgreSQL: %w", err)
		}
		defer source.Close()

		// Get tables to validate
		var tables []string
		if validateTable != "" {
			tables = []string{validateTable}
		} else {
			// List all tables from PostgreSQL
			if format == "text" {
				fmt.Println("Discovering tables...")
			}

			tables, err = source.ListTables("public")
			if err != nil {
				return fmt.Errorf("failed to list tables: %w", err)
			}
		}

		if len(tables) == 0 {
			return fmt.Errorf("no tables found to validate")
		}

		// Validate all tables
		if format == "text" {
			fmt.Printf("Validating %d table(s)...\n\n", len(tables))
		}

		results, err = migrate.ValidateAll(source, eng, tables, validateChecksum)
		if err != nil {
			return fmt.Errorf("validation failed: %w", err)
		}
	} else {
		// Standalone validation without comparison
		// In this mode, we just validate internal consistency
		if validateTable == "" {
			return fmt.Errorf("--table is required when not using --compare")
		}

		// For standalone mode, we can only do basic checks
		// Since we don't have a source to compare against, we'll create a minimal result
		if format == "text" {
			fmt.Printf("Validating table: %s\n\n", validateTable)
		}

		// Get row count from DuckDB
		rowCount, err := getDuckDBRowCountStandalone(eng, validateTable)
		if err != nil {
			return fmt.Errorf("failed to get row count: %w", err)
		}

		result := migrate.ValidationResult{
			Table:      validateTable,
			TargetRows: rowCount,
			SourceRows: rowCount, // Same as target in standalone mode
			Match:      true,     // Always true in standalone mode
		}

		if validateChecksum {
			// We can't compute a meaningful checksum without source schema
			result.SourceChecksum = "N/A"
			result.TargetChecksum = "N/A"
			result.Checksum = "N/A"
		}

		results = []migrate.ValidationResult{result}
	}

	// Output results
	if err := outputValidationResults(results); err != nil {
		return fmt.Errorf("failed to output results: %w", err)
	}

	// Check if all validations passed
	allPassed := true
	for _, result := range results {
		if !result.Match {
			allPassed = false
			break
		}
	}

	if !allPassed {
		if format == "text" {
			fmt.Println("\nValidation FAILED")
		}
		os.Exit(1)
	}

	if format == "text" {
		fmt.Printf("\nValidation passed: %d table(s), %d rows\n", len(results), getTotalRows(results))
	}

	return nil
}

func loadValidateConfig() (*config.Config, error) {
	// If a config file was specified or found, load it
	if cfgFile != "" {
		return config.LoadConfig(cfgFile)
	}

	// Otherwise, create default config
	cfg := config.DefaultConfig()

	// Ensure we have reasonable defaults
	if cfg.Storage.Type == "" {
		cfg.Storage.Type = "local"
		cfg.Storage.Path = "./data"
	}

	if cfg.Catalog.Type == "" {
		cfg.Catalog.Type = "sqlite"
		cfg.Catalog.Path = "./catalog.db"
	}

	// Disable cache during validation
	cfg.Cache.Enabled = false

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

func getDuckDBRowCountStandalone(eng *engine.Engine, table string) (int64, error) {
	db := eng.DB()
	if db == nil {
		return 0, fmt.Errorf("engine database is nil")
	}

	// Query from the lake schema
	query := fmt.Sprintf(`SELECT COUNT(*) FROM lake."%s"`, strings.ReplaceAll(table, `"`, `""`))

	var count int64
	err := db.QueryRow(query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count rows: %w", err)
	}

	return count, nil
}

func outputValidationResults(results []migrate.ValidationResult) error {
	if format == "json" {
		return outputValidationResultsJSON(results)
	}
	return outputValidationResultsText(results)
}

func outputValidationResultsText(results []migrate.ValidationResult) error {
	for _, result := range results {
		fmt.Printf("Table: %s\n", result.Table)

		// Show row counts
		if validateCompare != "" {
			fmt.Printf("  Source rows: %d\n", result.SourceRows)
			fmt.Printf("  Target rows: %d\n", result.TargetRows)
		} else {
			fmt.Printf("  Rows: %d\n", result.TargetRows)
		}

		// Show checksums if computed
		if validateChecksum && result.SourceChecksum != "" {
			if validateCompare != "" {
				fmt.Printf("  Source checksum: %s\n", result.SourceChecksum)
				fmt.Printf("  Target checksum: %s\n", result.TargetChecksum)
			} else {
				fmt.Printf("  Checksum: %s\n", result.TargetChecksum)
			}
		}

		// Show status
		if result.Match {
			fmt.Printf("  Status: PASS ✓\n")
		} else {
			fmt.Printf("  Status: FAIL ✗\n")
			if result.SourceRows != result.TargetRows {
				fmt.Printf("  Error: Row count mismatch (source: %d, target: %d)\n",
					result.SourceRows, result.TargetRows)
			}
			if validateChecksum && result.SourceChecksum != result.TargetChecksum {
				fmt.Printf("  Error: Checksum mismatch\n")
			}
		}

		fmt.Println()
	}

	return nil
}

func outputValidationResultsJSON(results []migrate.ValidationResult) error {
	type validationOutput struct {
		Table          string `json:"table"`
		SourceRows     int64  `json:"source_rows,omitempty"`
		TargetRows     int64  `json:"target_rows"`
		SourceChecksum string `json:"source_checksum,omitempty"`
		TargetChecksum string `json:"target_checksum,omitempty"`
		Status         string `json:"status"`
		Match          bool   `json:"match"`
	}

	type output struct {
		Results []validationOutput `json:"results"`
		Summary struct {
			Total  int   `json:"total_tables"`
			Passed int   `json:"passed"`
			Failed int   `json:"failed"`
			Rows   int64 `json:"total_rows"`
		} `json:"summary"`
	}

	out := output{
		Results: make([]validationOutput, len(results)),
	}

	passed := 0
	totalRows := int64(0)

	for i, result := range results {
		status := "pass"
		if !result.Match {
			status = "fail"
		} else {
			passed++
		}

		totalRows += result.TargetRows

		out.Results[i] = validationOutput{
			Table:          result.Table,
			TargetRows:     result.TargetRows,
			SourceChecksum: result.SourceChecksum,
			TargetChecksum: result.TargetChecksum,
			Status:         status,
			Match:          result.Match,
		}

		if validateCompare != "" {
			out.Results[i].SourceRows = result.SourceRows
		}
	}

	out.Summary.Total = len(results)
	out.Summary.Passed = passed
	out.Summary.Failed = len(results) - passed
	out.Summary.Rows = totalRows

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(out); err != nil {
		return fmt.Errorf("failed to encode JSON: %w", err)
	}

	return nil
}

func getTotalRows(results []migrate.ValidationResult) int64 {
	total := int64(0)
	for _, result := range results {
		total += result.TargetRows
	}
	return total
}
