package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// WebAuthnCredential stores a WebAuthn/FIDO2 credential for 2FA
type WebAuthnCredential struct {
	ID              string `yaml:"id"`               // Base64-encoded credential ID
	PublicKey       string `yaml:"public_key"`       // Base64-encoded public key
	AttestationType string `yaml:"attestation_type"` // Attestation type (e.g., "none", "packed")
	AAGUID          string `yaml:"aaguid"`           // Authenticator AAGUID
	SignCount       uint32 `yaml:"sign_count"`       // Signature counter for replay protection
	Name            string `yaml:"name"`             // User-friendly name for this key
	CreatedAt       string `yaml:"created_at"`       // ISO8601 timestamp
}

// User represents a user configuration with authentication and database access.
type User struct {
	Username          string               `yaml:"username"`
	PasswordHash      string               `yaml:"password_hash,omitempty"`      // MD5 hash: md5(password + username)
	PasswordCleartext string               `yaml:"password_cleartext,omitempty"` // Plain password for cleartext auth
	Databases         []string             `yaml:"databases,omitempty"`
	Role              string               `yaml:"role,omitempty"`                 // Role: "admin" or "viewer" (default: "admin")
	WebAuthnEnabled   bool                 `yaml:"webauthn_enabled,omitempty"`     // Whether 2FA is required for this user
	WebAuthnCreds     []WebAuthnCredential `yaml:"webauthn_credentials,omitempty"` // Registered security keys
}

// UsersConfig represents the users configuration file structure.
type UsersConfig struct {
	Users []User `yaml:"users"`
}

// GetRole returns the user's role, defaulting to "admin" if not set
func (u *User) GetRole() string {
	if u.Role == "" {
		return "admin"
	}
	return u.Role
}

// LoadUsers loads and parses a users configuration file from the given path.
// If the file doesn't exist and DUCKLINGALING_ADMIN_PASSWORD is set, creates
// a default config with an admin user.
// Returns a UsersConfig containing all configured users, or an error if the file
// cannot be read or parsed.
func LoadUsers(path string) (*UsersConfig, error) {
	// First check if we should bootstrap from env var
	adminPassword := os.Getenv("DUCKLINGALING_ADMIN_PASSWORD")

	data, err := os.ReadFile(path)
	if err != nil {
		// File doesn't exist or can't be read - try to bootstrap from env var
		if adminPassword != "" {
			fmt.Printf("[CONFIG] users.yaml not found at %s, bootstrapping admin user from DUCKLINGALING_ADMIN_PASSWORD\n", path)
			config := &UsersConfig{
				Users: []User{
					{
						Username:          "admin",
						PasswordCleartext: adminPassword,
						Databases:         []string{"*"}, // Access to all databases
					},
				},
			}
			// Try to save the file for persistence (ignore errors for read-only filesystems)
			if saveErr := SaveUsers(path, config); saveErr != nil {
				fmt.Printf("[CONFIG] Could not persist users.yaml (read-only filesystem?): %v\n", saveErr)
			}
			return config, nil
		}
		return nil, fmt.Errorf("failed to read users config file: %w (hint: set DUCKLINGALING_ADMIN_PASSWORD to auto-create admin user)", err)
	}

	var config UsersConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse users config: %w", err)
	}

	return &config, nil
}

// SaveUsers writes the users configuration to the specified YAML file.
// The file is written atomically to prevent corruption on crash.
func SaveUsers(path string, config *UsersConfig) error {
	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal users config: %w", err)
	}

	// Write atomically by writing to temp file first
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write users config: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath) // Clean up temp file on failure
		return fmt.Errorf("failed to save users config: %w", err)
	}

	return nil
}
