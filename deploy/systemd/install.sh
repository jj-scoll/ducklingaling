#!/bin/bash
set -euo pipefail

# Ducklingaling systemd installation script
# Run as root or with sudo

VERSION="${1:-latest}"
INSTALL_DIR="/opt/ducklingaling"
SERVICE_USER="ducklingaling"
REPO="jj-scoll/ducklingaling"

echo "==> Installing Ducklingaling ${VERSION}"

# Check if running as root
if [[ $EUID -ne 0 ]]; then
   echo "Error: This script must be run as root (use sudo)"
   exit 1
fi

# Detect architecture
ARCH=$(uname -m)
case $ARCH in
    x86_64)  BINARY="ducklingaling-linux-amd64" ;;
    aarch64) BINARY="ducklingaling-linux-arm64" ;;
    *)       echo "Error: Unsupported architecture: $ARCH"; exit 1 ;;
esac

# Create system user if it doesn't exist
if ! id "$SERVICE_USER" &>/dev/null; then
    echo "==> Creating system user: $SERVICE_USER"
    useradd -r -s /bin/false -d "$INSTALL_DIR" "$SERVICE_USER"
fi

# Create directories
echo "==> Creating directories"
mkdir -p "$INSTALL_DIR"/{data,logs}

# Download binary
echo "==> Downloading binary"
if [[ "$VERSION" == "latest" ]]; then
    DOWNLOAD_URL="https://github.com/${REPO}/releases/latest/download/${BINARY}"
else
    DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${VERSION}/${BINARY}"
fi

curl -fsSL "$DOWNLOAD_URL" -o "$INSTALL_DIR/ducklingaling"
chmod +x "$INSTALL_DIR/ducklingaling"

# Create default config if it doesn't exist
if [[ ! -f "$INSTALL_DIR/config.yaml" ]]; then
    echo "==> Creating default config"
    cat > "$INSTALL_DIR/config.yaml" << 'YAML'
server:
  port: 5432
  host: "0.0.0.0"
  max_connections: 100
  query_timeout: "30s"

auth:
  method: "md5"
  users_file: "/opt/ducklingaling/users.yaml"

storage:
  type: "local"
  path: "/opt/ducklingaling/data"

catalog:
  type: "sqlite"
  path: "/opt/ducklingaling/catalog.db"

cache:
  enabled: true
  max_memory: "512MB"

admin:
  enabled: true
  port: 8080
  host: "127.0.0.1"

duckdb:
  threads: 0
  memory_limit: ""
  parquet_compression: "zstd"
  parquet_compression_level: 3

maintenance:
  enabled: true
  checkpoint_interval: "24h"
YAML
fi

# Create default users file if it doesn't exist
if [[ ! -f "$INSTALL_DIR/users.yaml" ]]; then
    echo "==> Creating default users file"
    # Generate random password
    ADMIN_PASS=$(openssl rand -base64 12)
    cat > "$INSTALL_DIR/users.yaml" << YAML
users:
  - username: admin
    password: "${ADMIN_PASS}"
    databases: ["main"]
YAML
    echo ""
    echo "============================================"
    echo "  Default admin password: ${ADMIN_PASS}"
    echo "  (Change this in /opt/ducklingaling/users.yaml)"
    echo "============================================"
    echo ""
fi

# Set permissions
echo "==> Setting permissions"
chown -R "$SERVICE_USER:$SERVICE_USER" "$INSTALL_DIR"
chmod 600 "$INSTALL_DIR/users.yaml"
chmod 640 "$INSTALL_DIR/config.yaml"

# Install systemd service
echo "==> Installing systemd service"
cp "$(dirname "$0")/ducklingaling.service" /etc/systemd/system/
systemctl daemon-reload

# Enable and start service
echo "==> Enabling service"
systemctl enable ducklingaling

echo ""
echo "==> Installation complete!"
echo ""
echo "Commands:"
echo "  sudo systemctl start ducklingaling    # Start the service"
echo "  sudo systemctl status ducklingaling   # Check status"
echo "  sudo journalctl -u ducklingaling -f   # View logs"
echo ""
echo "Connect with:"
echo "  psql -h localhost -p 5432 -U admin -d main"
echo ""
echo "Admin UI (local only by default):"
echo "  http://localhost:8080/admin"
echo ""
