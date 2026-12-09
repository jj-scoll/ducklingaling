package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile string
	format  string
	verbose bool
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "ducklingaling",
	Short: "Ducklingaling - A PostgreSQL-compatible server for DuckLake",
	Long: `Ducklingaling is a PostgreSQL wire protocol server that provides access to
DuckLake catalogs with time travel, caching, and automatic maintenance.

It enables any PostgreSQL client to query DuckLake tables stored in
local filesystems or S3-compatible object storage.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return initConfig()
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "", "config file (default is $HOME/.ducklingaling.yaml)")
	rootCmd.PersistentFlags().StringVarP(&format, "format", "f", "text", "output format (text or json)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")

	// Bind flags to viper
	viper.BindPFlag("format", rootCmd.PersistentFlags().Lookup("format"))
	viper.BindPFlag("verbose", rootCmd.PersistentFlags().Lookup("verbose"))
}

// initConfig reads in config file and ENV variables if set.
func initConfig() error {
	if cfgFile != "" {
		// Use config file from the flag
		viper.SetConfigFile(cfgFile)
	} else {
		// First, check if config.yaml exists in current directory (most common case)
		if _, err := os.Stat("config.yaml"); err == nil {
			viper.SetConfigFile("config.yaml")
		} else {
			// Find home directory
			home, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("failed to get user home directory: %w", err)
			}

			// Search config in home directory with name ".ducklingaling" (without extension)
			viper.AddConfigPath(home)
			viper.AddConfigPath(".")
			viper.SetConfigType("yaml")
			viper.SetConfigName(".ducklingaling")
		}
	}

	// Read in environment variables that match
	viper.SetEnvPrefix("DUCKLINGALING")
	viper.AutomaticEnv()

	// If a config file is found, read it in
	if err := viper.ReadInConfig(); err == nil {
		if verbose {
			fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
		}
	} else {
		// Config file not found; ignore error if it's just not found
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return fmt.Errorf("failed to read config file: %w", err)
		}
	}

	return nil
}

func main() {
	Execute()
}
