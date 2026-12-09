package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"
)

// Build-time variables set via ldflags
var (
	version         = "dev"
	duckdbVersion   = "unknown"
	ducklakeVersion = "unknown"
	buildDate       = "unknown"
)

type versionInfo struct {
	Version         string `json:"version"`
	GoVersion       string `json:"go_version"`
	DuckDBVersion   string `json:"duckdb_version"`
	DucklakeVersion string `json:"ducklake_version"`
	BuildDate       string `json:"build_date"`
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version information",
	Long:  "Display version information for ducklingaling, Go, DuckDB, DuckLake, and build date",
	Run:   runVersion,
}

func init() {
	rootCmd.AddCommand(versionCmd)
}

func runVersion(cmd *cobra.Command, args []string) {
	info := versionInfo{
		Version:         version,
		GoVersion:       runtime.Version(),
		DuckDBVersion:   duckdbVersion,
		DucklakeVersion: ducklakeVersion,
		BuildDate:       buildDate,
	}

	format, _ := cmd.Flags().GetString("format")

	switch format {
	case "json":
		printJSON(info)
	default:
		printText(info)
	}
}

func printText(info versionInfo) {
	fmt.Printf("ducklingaling v%s\n", info.Version)
	fmt.Printf("  Go: %s\n", info.GoVersion)
	fmt.Printf("  DuckDB: v%s\n", info.DuckDBVersion)
	fmt.Printf("  DuckLake: v%s\n", info.DucklakeVersion)
	fmt.Printf("  Built: %s\n", info.BuildDate)
}

func printJSON(info versionInfo) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(info); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
	}
}
