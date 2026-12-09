package main

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

var (
	installDir     string
	installUser    string
	installGroup   string
	forceInstall   bool
	skipUserCreate bool
	noSystemd      bool

	// Config options
	cfgServerPort           int
	cfgServerHost           string
	cfgAdminPort            int
	cfgAdminHost            string
	storageType             string
	storagePath             string
	s3Bucket                string
	s3Prefix                string
	s3Region                string
	s3Endpoint              string
	s3CredentialSource      string
	s3Refresh               bool
	s3Profile               string
	catalogType             string
	catalogConnectionString string
	authMethod              string
	adminPassword           string
)

const systemdServiceTemplate = `[Unit]
Description=Ducklingaling - Postgres-compatible Parquet database server
Documentation=https://github.com/jj-scoll/ducklingaling
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User={{.User}}
Group={{.Group}}
WorkingDirectory={{.InstallDir}}

ExecStart={{.InstallDir}}/ducklingaling serve --config {{.InstallDir}}/config.yaml
ExecReload=/bin/kill -HUP $MAINPID

Restart=always
RestartSec=5
TimeoutStartSec=30
TimeoutStopSec=30

# Logging
StandardOutput=journal
StandardError=journal
SyslogIdentifier=ducklingaling

# Security hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
RestrictRealtime=true

# Allow write access to data directory
ReadWritePaths={{.InstallDir}}/data {{.InstallDir}}/catalog.db

# Resource limits
LimitNOFILE=65535
LimitNPROC=4096

# Environment
Environment="GOMAXPROCS=0"

[Install]
WantedBy=multi-user.target
`

const defaultConfigTemplate = `server:
  port: {{.ServerPort}}
  host: "{{.ServerHost}}"
  max_connections: 100
  query_timeout: "30s"

auth:
  method: "{{.AuthMethod}}"
  users_file: "{{.InstallDir}}/users.yaml"

storage:
  type: "{{.StorageType}}"
{{- if eq .StorageType "local"}}
  path: "{{.StoragePath}}"
{{- else}}
  s3:
    bucket: "{{.S3Bucket}}"
    prefix: "{{.S3Prefix}}"
    region: "{{.S3Region}}"
{{- if .S3Endpoint}}
    endpoint: "{{.S3Endpoint}}"
{{- end}}
{{- if .S3CredentialSource}}	
    credential_source: "{{.S3CredentialSource}}"
{{- end}}
{{- if .S3Profile}}
    profile: "{{.S3Profile}}"
{{- end}}
{{- if .S3Refresh}}
    refresh: true
{{- end}}

{{- end}}

catalog:
  type: "{{.CatalogType}}"
  {{- if eq .CatalogType "postgres"}}
  connection_string: "{{.CatalogConnectionString}}"
  {{- end}}
  {{- if eq .CatalogType "sqlite"}}
  path: "{{.InstallDir}}/catalog.db"
  {{- end}}

cache:
  enabled: true
  max_memory: "25GB"
  path: "{{.InstallDir}}/cache.db"

admin:
  enabled: true
  port: {{.AdminPort}}
  host: "{{.AdminHost}}"

duckdb:
  threads: 0
  memory_limit: "8GB"

maintenance:
  enabled: true
  checkpoint_interval: "24h"
`

const defaultUsersTemplate = `users:
  - username: admin
    password_hash: "{{.PasswordHash}}"
    databases:
      - main
`

func init() {
	rootCmd.AddCommand(installCmd)
	rootCmd.AddCommand(uninstallCmd)

	installCmd.Flags().StringVar(&installDir, "dir", "/opt/ducklingaling", "installation directory")
	installCmd.Flags().StringVar(&installUser, "user", "ducklingaling", "system user to run the service")
	installCmd.Flags().StringVar(&installGroup, "group", "", "system group (defaults to user name)")
	installCmd.Flags().BoolVar(&forceInstall, "force", false, "overwrite existing installation")
	installCmd.Flags().BoolVar(&skipUserCreate, "skip-user", false, "skip creating system user")
	installCmd.Flags().BoolVar(&noSystemd, "no-systemd", false, "skip systemd service installation (for Docker/containers)")

	// Server options
	installCmd.Flags().IntVar(&cfgServerPort, "port", 5432, "PostgreSQL wire protocol port")
	installCmd.Flags().StringVar(&cfgServerHost, "host", "0.0.0.0", "server bind address")
	installCmd.Flags().IntVar(&cfgAdminPort, "admin-port", 8080, "admin UI port")
	installCmd.Flags().StringVar(&cfgAdminHost, "admin-host", "127.0.0.1", "admin UI bind address")

	// Storage options
	installCmd.Flags().StringVar(&storageType, "storage", "local", "storage type (local or s3)")
	installCmd.Flags().StringVar(&storagePath, "storage-path", "", "local storage path (default: <dir>/data)")
	installCmd.Flags().StringVar(&s3Bucket, "s3-bucket", "", "S3 bucket name")
	installCmd.Flags().StringVar(&s3Prefix, "s3-prefix", "ducklingaling/", "S3 key prefix")
	installCmd.Flags().StringVar(&s3Region, "s3-region", "us-east-1", "S3 region")
	installCmd.Flags().StringVar(&s3CredentialSource, "s3-credential-source", "sso", "S3 credential source (sso or iam)")
	installCmd.Flags().StringVar(&s3Profile, "s3-profile", "", "S3 profile (for iam credential source)")
	installCmd.Flags().StringVar(&s3Endpoint, "s3-endpoint", "", "S3 endpoint (for MinIO/compatible)")

	installCmd.Flags().BoolVar(&s3Refresh, "s3-refresh", true, "S3 refresh (true or false)")
	// Other options
	installCmd.Flags().StringVar(&catalogType, "catalog", "sqlite", "catalog type (sqlite or postgres)")
	installCmd.Flags().StringVar(&catalogConnectionString, "catalog-connection-string", "", "catalog connection string (for postgres)")
	installCmd.Flags().StringVar(&authMethod, "auth", "md5", "auth method (cleartext or md5)")
	installCmd.Flags().StringVar(&adminPassword, "admin-password", "", "admin password (generated if not set)")

	uninstallCmd.Flags().StringVar(&installDir, "dir", "/opt/ducklingaling", "installation directory")
	uninstallCmd.Flags().StringVar(&installUser, "user", "ducklingaling", "system user to remove")
	uninstallCmd.Flags().BoolP("remove-data", "r", false, "remove data directory")
	uninstallCmd.Flags().BoolP("remove-user", "u", false, "remove system user")
}

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install ducklingaling as a systemd service",
	Long: `Install ducklingaling as a systemd service.

This command will:
  - Create a system user (unless --skip-user)
  - Create the installation directory
  - Copy the binary to the installation directory
  - Generate default config and users files
  - Install and enable the systemd service (unless --no-systemd)

Requires root privileges.`,
	Example: `  # Basic installation
  sudo ducklingaling install

  # Custom port and directory
  sudo ducklingaling install --port 15432 --dir /var/lib/ducklingaling

  # With S3 storage
  sudo ducklingaling install --storage s3 --s3-bucket my-bucket --s3-region us-west-2

  # Docker/container mode (no systemd)
  ./ducklingaling install --no-systemd --skip-user --dir /app

  # Full custom setup
  ./ducklingaling install --no-systemd --skip-user --dir /app \
    --port 5432 --admin-port 8080 --admin-host 0.0.0.0 \
    --storage s3 --s3-bucket my-data --s3-prefix prod/`,
	RunE: runInstall,
}

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Uninstall ducklingaling systemd service",
	Long: `Uninstall ducklingaling systemd service.

This command will:
  - Stop and disable the systemd service
  - Remove the systemd service file
  - Optionally remove data directory (--remove-data)
  - Optionally remove system user (--remove-user)

Requires root privileges.`,
	Example: `  # Basic uninstall (keeps data)
  sudo ducklingaling uninstall

  # Full uninstall including data
  sudo ducklingaling uninstall --remove-data --remove-user`,
	RunE: runUninstall,
}

func runInstall(cmd *cobra.Command, args []string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("install command is only supported on Linux")
	}

	// Root required unless --no-systemd is set
	if os.Geteuid() != 0 && !noSystemd {
		return fmt.Errorf("install command requires root privileges (use sudo, or --no-systemd for containers)")
	}

	if installGroup == "" {
		installGroup = installUser
	}

	if noSystemd {
		fmt.Printf("==> Installing ducklingaling to %s (no systemd)\n", installDir)
	} else {
		fmt.Printf("==> Installing ducklingaling to %s\n", installDir)
	}

	// Check if already installed
	if _, err := os.Stat(filepath.Join(installDir, "ducklingaling")); err == nil && !forceInstall {
		return fmt.Errorf("ducklingaling is already installed at %s (use --force to overwrite)", installDir)
	}

	// Create system user
	if !skipUserCreate {
		if err := createSystemUser(installUser); err != nil {
			return fmt.Errorf("failed to create system user: %w", err)
		}
	}

	// Create directories
	fmt.Println("==> Creating directories")
	dirs := []string{installDir, filepath.Join(installDir, "data")}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	// Copy binary
	fmt.Println("==> Copying binary")
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}
	destBinary := filepath.Join(installDir, "ducklingaling")
	if err := copyFile(execPath, destBinary); err != nil {
		return fmt.Errorf("failed to copy binary: %w", err)
	}
	if err := os.Chmod(destBinary, 0755); err != nil {
		return fmt.Errorf("failed to set binary permissions: %w", err)
	}

	// Set defaults for storage path
	if storagePath == "" {
		storagePath = filepath.Join(installDir, "data")
	}

	// Validate S3 config if using S3 storage
	if storageType == "s3" && s3Bucket == "" {
		return fmt.Errorf("--s3-bucket is required when using S3 storage")
	}

	// Generate config files
	configPath := filepath.Join(installDir, "config.yaml")
	usersPath := filepath.Join(installDir, "users.yaml")

	var generatedPassword string
	if _, err := os.Stat(configPath); os.IsNotExist(err) || forceInstall {
		fmt.Println("==> Generating config.yaml")
		if err := writeTemplateAny(configPath, defaultConfigTemplate, map[string]any{
			"InstallDir":              installDir,
			"ServerPort":              cfgServerPort,
			"ServerHost":              cfgServerHost,
			"AdminPort":               cfgAdminPort,
			"AdminHost":               cfgAdminHost,
			"StorageType":             storageType,
			"StoragePath":             storagePath,
			"S3Bucket":                s3Bucket,
			"S3Prefix":                s3Prefix,
			"S3Region":                s3Region,
			"S3Endpoint":              s3Endpoint,
			"S3CredentialSource":      s3CredentialSource,
			"S3Profile":               s3Profile,
			"S3Refresh":               s3Refresh,
			"CatalogType":             catalogType,
			"CatalogConnectionString": catalogConnectionString,
			"AuthMethod":              authMethod,
		}); err != nil {
			return fmt.Errorf("failed to write config.yaml: %w", err)
		}
	}

	if _, err := os.Stat(usersPath); os.IsNotExist(err) || forceInstall {
		fmt.Println("==> Generating users.yaml")
		if adminPassword == "" {
			generatedPassword = generatePassword(16)
		} else {
			generatedPassword = adminPassword
		}
		// Generate MD5 hash: "md5" + md5(password + username)
		passwordHash := hashPassword(generatedPassword, "admin")
		if err := writeTemplate(usersPath, defaultUsersTemplate, map[string]string{
			"PasswordHash": passwordHash,
		}); err != nil {
			return fmt.Errorf("failed to write users.yaml: %w", err)
		}
		// Secure permissions for users file
		if err := os.Chmod(usersPath, 0600); err != nil {
			return fmt.Errorf("failed to set users.yaml permissions: %w", err)
		}
	}

	// Set ownership if user exists
	if _, err := user.Lookup(installUser); err == nil {
		fmt.Println("==> Setting ownership to", installUser)
		if err := chownRecursive(installDir, installUser, installGroup); err != nil {
			return fmt.Errorf("failed to set ownership: %w", err)
		}
	} else if !skipUserCreate {
		// User doesn't exist and we didn't skip creation - something went wrong
		return fmt.Errorf("user %s not found for ownership: %w", installUser, err)
	}

	// Write systemd service (skip in no-systemd mode)
	if !noSystemd {
		fmt.Println("==> Installing systemd service")
		servicePath := "/etc/systemd/system/ducklingaling.service"
		if err := writeTemplate(servicePath, systemdServiceTemplate, map[string]string{
			"InstallDir": installDir,
			"User":       installUser,
			"Group":      installGroup,
		}); err != nil {
			return fmt.Errorf("failed to write systemd service: %w", err)
		}

		// Reload systemd and enable service
		fmt.Println("==> Enabling service")
		if err := runCommand("systemctl", "daemon-reload"); err != nil {
			return fmt.Errorf("failed to reload systemd: %w", err)
		}
		if err := runCommand("systemctl", "enable", "ducklingaling"); err != nil {
			return fmt.Errorf("failed to enable service: %w", err)
		}
	}

	fmt.Println()
	fmt.Println("==> Installation complete!")
	fmt.Println()
	if generatedPassword != "" && adminPassword == "" {
		fmt.Println("============================================")
		fmt.Printf("  Admin password: %s\n", generatedPassword)
		fmt.Printf("  (Stored in %s/users.yaml)\n", installDir)
		fmt.Println("============================================")
		fmt.Println()
	}

	if noSystemd {
		fmt.Println("Run with:")
		fmt.Printf("  %s/ducklingaling serve --config %s/config.yaml\n", installDir, installDir)
	} else {
		fmt.Println("Commands:")
		fmt.Println("  sudo systemctl start ducklingaling    # Start the service")
		fmt.Println("  sudo systemctl status ducklingaling   # Check status")
		fmt.Println("  sudo journalctl -u ducklingaling -f   # View logs")
	}
	fmt.Println()
	fmt.Println("Connect with:")
	fmt.Println("  psql -h localhost -p 5432 -U admin -d main")
	fmt.Println()
	fmt.Println("Admin UI (local only by default):")
	fmt.Println("  http://localhost:8080/admin")
	fmt.Println()

	return nil
}

func runUninstall(cmd *cobra.Command, args []string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("uninstall command is only supported on Linux")
	}

	if os.Geteuid() != 0 {
		return fmt.Errorf("uninstall command requires root privileges (use sudo)")
	}

	fmt.Println("==> Uninstalling ducklingaling")

	// Stop and disable service
	fmt.Println("==> Stopping service")
	_ = runCommand("systemctl", "stop", "ducklingaling")
	_ = runCommand("systemctl", "disable", "ducklingaling")

	// Remove systemd service
	fmt.Println("==> Removing systemd service")
	servicePath := "/etc/systemd/system/ducklingaling.service"
	if err := os.Remove(servicePath); err != nil && !os.IsNotExist(err) {
		fmt.Printf("Warning: failed to remove service file: %v\n", err)
	}
	_ = runCommand("systemctl", "daemon-reload")

	// Remove data if requested
	removeData, _ := cmd.Flags().GetBool("remove-data")
	if removeData {
		fmt.Println("==> Removing installation directory")
		if err := os.RemoveAll(installDir); err != nil {
			fmt.Printf("Warning: failed to remove directory: %v\n", err)
		}
	} else {
		// Just remove the binary
		fmt.Println("==> Removing binary (keeping data)")
		_ = os.Remove(filepath.Join(installDir, "ducklingaling"))
	}

	// Remove user if requested
	removeUser, _ := cmd.Flags().GetBool("remove-user")
	if removeUser {
		fmt.Printf("==> Removing system user: %s\n", installUser)
		_ = runCommand("userdel", installUser)
	}

	fmt.Println()
	fmt.Println("==> Uninstallation complete")

	return nil
}

func createSystemUser(username string) error {
	// Check if user already exists
	if _, err := user.Lookup(username); err == nil {
		fmt.Printf("==> System user %s already exists\n", username)
		return nil
	}

	fmt.Printf("==> Creating system user: %s\n", username)
	return runCommand("useradd", "-r", "-s", "/bin/false", "-d", installDir, username)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0755)
}

func writeTemplate(path, tmpl string, data map[string]string) error {
	t, err := template.New("").Parse(tmpl)
	if err != nil {
		return err
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return t.Execute(f, data)
}

func writeTemplateAny(path, tmpl string, data map[string]any) error {
	t, err := template.New("").Parse(tmpl)
	if err != nil {
		return err
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return t.Execute(f, data)
}

func chownRecursive(path, username, group string) error {
	u, err := user.Lookup(username)
	if err != nil {
		return fmt.Errorf("user %s not found: %w", username, err)
	}

	var uid, gid int
	fmt.Sscanf(u.Uid, "%d", &uid)
	fmt.Sscanf(u.Gid, "%d", &gid)

	return filepath.Walk(path, func(name string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		return os.Chown(name, uid, gid)
	})
}

func runCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func generatePassword(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	// Use URL-safe base64 and trim to desired length
	s := base64.URLEncoding.EncodeToString(b)
	// Remove special chars that might cause issues in YAML
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	if len(s) > length {
		s = s[:length]
	}
	return s
}

// hashPassword generates PostgreSQL MD5 password hash: "md5" + md5hex(password + username)
func hashPassword(password, username string) string {
	hash := md5.Sum([]byte(password + username))
	return hex.EncodeToString(hash[:])
}
