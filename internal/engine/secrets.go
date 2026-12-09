package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	appconfig "github.com/jj-scoll/ducklingaling/internal/config"
)

// DatabaseSecret represents the JSON structure stored in AWS Secrets Manager
// This matches the standard RDS secret format
type DatabaseSecret struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	DBName   string `json:"dbname"`
	Engine   string `json:"engine,omitempty"` // Optional: postgres, mysql, etc.
}

// FetchDatabaseSecret retrieves a database secret from AWS Secrets Manager
// and returns a DatabaseSecret struct
func FetchDatabaseSecret(ctx context.Context, secretCfg *appconfig.AWSSecretConfig) (*DatabaseSecret, error) {
	if secretCfg == nil || secretCfg.Name == "" {
		return nil, fmt.Errorf("secret name is required")
	}

	// Build AWS config options
	var optFns []func(*config.LoadOptions) error

	// Use specified region if provided
	if secretCfg.Region != "" {
		optFns = append(optFns, config.WithRegion(secretCfg.Region))
	}

	// Use specified profile if provided
	if secretCfg.Profile != "" {
		optFns = append(optFns, config.WithSharedConfigProfile(secretCfg.Profile))
	}

	// Load AWS config
	cfg, err := config.LoadDefaultConfig(ctx, optFns...)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create Secrets Manager client
	client := secretsmanager.NewFromConfig(cfg)

	// Get the secret value
	result, err := client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretCfg.Name),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get secret '%s': %w", secretCfg.Name, err)
	}

	// Parse the secret JSON
	if result.SecretString == nil {
		return nil, fmt.Errorf("secret '%s' has no string value (binary secrets not supported)", secretCfg.Name)
	}

	var secret DatabaseSecret
	if err := json.Unmarshal([]byte(*result.SecretString), &secret); err != nil {
		return nil, fmt.Errorf("failed to parse secret JSON: %w", err)
	}

	// Validate required fields
	if secret.Host == "" {
		return nil, fmt.Errorf("secret missing required field: host")
	}
	if secret.DBName == "" {
		return nil, fmt.Errorf("secret missing required field: dbname")
	}

	// Set defaults
	if secret.Port == 0 {
		secret.Port = 5432
	}

	return &secret, nil
}

// BuildConnectionStringFromSecret constructs a PostgreSQL connection string from a DatabaseSecret
// Returns a libpq format string: postgres:dbname=mydb user=myuser password=mypass host=localhost port=5432
func BuildConnectionStringFromSecret(secret *DatabaseSecret) string {
	var parts []string

	if secret.DBName != "" {
		parts = append(parts, fmt.Sprintf("dbname=%s", secret.DBName))
	}
	if secret.Username != "" {
		parts = append(parts, fmt.Sprintf("user=%s", secret.Username))
	}
	if secret.Password != "" {
		parts = append(parts, fmt.Sprintf("password=%s", secret.Password))
	}
	if secret.Host != "" {
		parts = append(parts, fmt.Sprintf("host=%s", secret.Host))
	}
	if secret.Port != 0 {
		parts = append(parts, fmt.Sprintf("port=%d", secret.Port))
	}

	return "postgres:" + joinWithSpace(parts)
}

// joinWithSpace joins strings with a space separator
func joinWithSpace(parts []string) string {
	result := ""
	for i, part := range parts {
		if i > 0 {
			result += " "
		}
		result += part
	}
	return result
}

// FetchAndBuildConnectionString is a convenience function that fetches a secret
// and returns the connection string ready for DuckLake
func FetchAndBuildConnectionString(secretCfg *appconfig.AWSSecretConfig) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	secret, err := FetchDatabaseSecret(ctx, secretCfg)
	if err != nil {
		return "", err
	}

	return BuildConnectionStringFromSecret(secret), nil
}
