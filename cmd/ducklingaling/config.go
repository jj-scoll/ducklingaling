package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration",
	Long:  "Display and validate configuration files for ducklingaling",
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Display current configuration",
	Long:  "Display the current configuration loaded from the config file",
	RunE:  runConfigShow,
}

var configValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate configuration file",
	Long:  "Validate the configuration file for syntax and semantic errors. Exits with code 0 if valid, 1 if invalid.",
	RunE:  runConfigValidate,
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configValidateCmd)
}

func runConfigShow(cmd *cobra.Command, args []string) error {
	// Get the config file path
	configFile := viper.ConfigFileUsed()
	if configFile == "" {
		return fmt.Errorf("no config file loaded")
	}

	// Load the config using the internal package
	cfg, err := config.LoadConfig(configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Get the format flag from the persistent flags
	format, _ := cmd.Flags().GetString("format")

	switch format {
	case "json":
		return printConfigJSON(cfg)
	default:
		return printConfigText(cfg)
	}
}

func runConfigValidate(cmd *cobra.Command, args []string) error {
	// Get the config file path
	configFile := viper.ConfigFileUsed()
	if configFile == "" {
		// Check if config file flag was specified
		if cfgFile != "" {
			configFile = cfgFile
		} else {
			return fmt.Errorf("no config file specified")
		}
	}

	// Load and validate the config
	cfg, err := config.LoadConfig(configFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration validation failed: %v\n", err)
		os.Exit(1)
	}

	// If we got here, config is valid
	format, _ := cmd.Flags().GetString("format")

	switch format {
	case "json":
		result := map[string]interface{}{
			"valid":       true,
			"config_file": configFile,
			"message":     "Configuration is valid",
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			return fmt.Errorf("error encoding JSON: %w", err)
		}
	default:
		fmt.Printf("Configuration is valid: %s\n", configFile)
	}

	// Suppress unused variable warning
	_ = cfg

	return nil
}

func printConfigJSON(cfg *config.Config) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(cfg); err != nil {
		return fmt.Errorf("error encoding JSON: %w", err)
	}
	return nil
}

func printConfigText(cfg *config.Config) error {
	// Convert to YAML for human-readable output
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("error marshaling config: %w", err)
	}

	fmt.Println("Current configuration:")
	fmt.Println("---")
	fmt.Print(string(data))

	return nil
}
