# Quickstart: Admin Web UI

**Feature**: 002-admin-webui
**Date**: 2025-12-16

## Overview

This guide covers enabling and using the DuckDBLayer admin web UI.

## Prerequisites

- DuckDBLayer built and running
- Users configured in `users.yaml`

## Configuration

### Enable Admin UI

Add the following to your `config.yaml`:

```yaml
admin:
  enabled: true
  port: 8080
```

The admin UI is **disabled by default** for security.

### Full Configuration Options

```yaml
admin:
  # Enable the admin web UI (default: false)
  enabled: true

  # HTTP port for admin UI (required when enabled)
  port: 8080

  # Session timeout in seconds (default: 1800 = 30 minutes)
  session_timeout: 1800

  # Enable secure cookies (default: true, set false for local dev without HTTPS)
  secure_cookies: true
```

## Starting the Server

```bash
# Start with admin UI enabled
./bin/duckdblayer serve --config config.yaml

# Output will show:
# PostgreSQL wire protocol server listening on 0.0.0.0:5432
# Admin web UI listening on 0.0.0.0:8080
```

## Accessing the Admin UI

### Login

1. Navigate to `http://localhost:8080/admin/`
2. You'll be redirected to the login page
3. Enter credentials from `users.yaml`
4. Click "Login"

### Dashboard

The dashboard shows:
- **Server Status**: Uptime, versions
- **Connections**: Active and total
- **Queries**: Total executed, average latency
- **Storage**: Type and path
- **Cache**: Status and memory allocation

### Browsing Tables

1. Click "Tables" in navigation
2. See list of all tables with row counts
3. Click a table name for schema details
4. View column names, types, and nullable status
5. See a preview of the first 5 rows

### Running Queries

1. Click "Query" in navigation
2. Enter a SELECT, SHOW, DESCRIBE, or EXPLAIN query
3. Click "Execute"
4. Results display in a table below

**Note**: Only read-only queries are allowed. INSERT, UPDATE, DELETE, DROP, etc. will be rejected.

### Viewing Configuration

1. Click "Config" in navigation
2. See current server configuration
3. Passwords and secrets are masked for security

### Logging Out

Click "Logout" in the top-right corner. Your session will be invalidated.

## Security Notes

1. **Always use HTTPS in production** - Set `secure_cookies: true` and run behind a reverse proxy with TLS
2. **Restrict network access** - The admin port should not be exposed to the public internet
3. **Sessions expire** - After 30 minutes of inactivity, you'll need to log in again
4. **Read-only queries** - The query interface only allows SELECT, SHOW, DESCRIBE, and EXPLAIN

## Example Workflow

```bash
# 1. Configure
cat >> config.yaml << 'EOF'
admin:
  enabled: true
  port: 8080
EOF

# 2. Start server
./bin/duckdblayer serve --config config.yaml

# 3. Open browser
open http://localhost:8080/admin/

# 4. Login with credentials from users.yaml
# 5. Browse tables, run queries, check status
```

## Troubleshooting

### "Admin UI not starting"

- Check `admin.enabled: true` in config
- Verify `admin.port` is set and available
- Check logs for bind errors

### "Login failed"

- Verify username exists in `users.yaml`
- Check password matches (cleartext or md5 hash depending on auth method)
- Try restarting server to reload users

### "Query rejected"

- Only SELECT, SHOW, DESCRIBE, EXPLAIN queries allowed
- Check for typos (e.g., accidental SELCT)
- WITH clauses (CTEs) are allowed

### "Session expired"

- Sessions timeout after 30 minutes of inactivity
- Simply log in again
- Consider increasing `session_timeout` if needed
