#!/bin/bash
set -euo pipefail

# Ducklingaling uninstallation script
# Run as root or with sudo

INSTALL_DIR="/opt/ducklingaling"
SERVICE_USER="ducklingaling"

echo "==> Uninstalling Ducklingaling"

# Check if running as root
if [[ $EUID -ne 0 ]]; then
   echo "Error: This script must be run as root (use sudo)"
   exit 1
fi

# Stop and disable service
echo "==> Stopping service"
systemctl stop ducklingaling 2>/dev/null || true
systemctl disable ducklingaling 2>/dev/null || true

# Remove systemd service
echo "==> Removing systemd service"
rm -f /etc/systemd/system/ducklingaling.service
systemctl daemon-reload

# Ask about data removal
echo ""
read -p "Remove data directory ($INSTALL_DIR/data)? [y/N] " -n 1 -r
echo ""
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "==> Removing installation directory"
    rm -rf "$INSTALL_DIR"
else
    echo "==> Removing binary only (keeping data)"
    rm -f "$INSTALL_DIR/ducklingaling"
fi

# Remove user
read -p "Remove system user ($SERVICE_USER)? [y/N] " -n 1 -r
echo ""
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "==> Removing system user"
    userdel "$SERVICE_USER" 2>/dev/null || true
fi

echo ""
echo "==> Uninstallation complete"
