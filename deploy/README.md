# Deployment

This directory contains deployment configurations for running Ducklingaling in production.

## systemd (Linux)

The recommended way to run Ducklingaling on Linux servers.

### Quick Install

```bash
# Download and run the installer
curl -fsSL https://raw.githubusercontent.com/jj-scoll/ducklingaling/master/deploy/systemd/install.sh -o install.sh
curl -fsSL https://raw.githubusercontent.com/jj-scoll/ducklingaling/master/deploy/systemd/ducklingaling.service -o ducklingaling.service
sudo bash install.sh v0.0.1
```

### Manual Install

```bash
# 1. Create system user
sudo useradd -r -s /bin/false ducklingaling

# 2. Create directories
sudo mkdir -p /opt/ducklingaling/data
sudo chown -R ducklingaling:ducklingaling /opt/ducklingaling

# 3. Download binary
sudo curl -fsSL https://github.com/jj-scoll/ducklingaling/releases/download/v0.0.1/ducklingaling-linux-amd64 \
  -o /opt/ducklingaling/ducklingaling
sudo chmod +x /opt/ducklingaling/ducklingaling

# 4. Copy config files
sudo cp config.yaml /opt/ducklingaling/
sudo cp users.yaml /opt/ducklingaling/
sudo chown ducklingaling:ducklingaling /opt/ducklingaling/*.yaml

# 5. Install systemd service
sudo cp deploy/systemd/ducklingaling.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable ducklingaling
sudo systemctl start ducklingaling
```

### Management Commands

```bash
# Start/stop/restart
sudo systemctl start ducklingaling
sudo systemctl stop ducklingaling
sudo systemctl restart ducklingaling

# Check status
sudo systemctl status ducklingaling

# View logs
sudo journalctl -u ducklingaling -f

# View recent logs
sudo journalctl -u ducklingaling --since "1 hour ago"
```

### Uninstall

```bash
sudo bash deploy/systemd/uninstall.sh
```

## Configuration

The default installation places files at:

| File | Purpose |
|------|---------|
| `/opt/ducklingaling/ducklingaling` | Binary |
| `/opt/ducklingaling/config.yaml` | Server configuration |
| `/opt/ducklingaling/users.yaml` | User credentials |
| `/opt/ducklingaling/data/` | Parquet data files |
| `/opt/ducklingaling/catalog.db` | DuckLake catalog |

### Security Notes

- The `users.yaml` file is created with `600` permissions (owner-only read)
- The admin UI binds to `127.0.0.1:8080` by default (localhost only)
- Use a reverse proxy (nginx, caddy) for external admin access with TLS
- Consider enabling WebAuthn/2FA for admin users

### Resource Limits

Edit the service file to adjust resource limits:

```ini
# /etc/systemd/system/ducklingaling.service
[Service]
# Max open files (for many concurrent connections)
LimitNOFILE=65535

# Memory limit (optional)
MemoryMax=4G

# CPU quota (optional, percentage of one core)
CPUQuota=200%
```

After editing:
```bash
sudo systemctl daemon-reload
sudo systemctl restart ducklingaling
```
