# Quickstart: DuckDB Layer

Get duckdblayer running in 5 minutes.

## Prerequisites

- Go 1.25+ (latest: 1.25.5)
- CGO enabled (`CGO_ENABLED=1`)
- psql or any Postgres client (for testing)

## Build

```bash
# Clone the repo
git clone git@github.com:jj-scoll/ducklingaling.git
cd ducklingaling

# Build
CGO_ENABLED=1 go build -o duckdblayer ./cmd/duckdblayer

# Verify
./duckdblayer version
```

## Quick Start (Local Development)

### 1. Create config file

```bash
cat > config.yaml << 'EOF'
server:
  port: 5432
  host: 127.0.0.1
  max_connections: 100
  query_timeout: 30s

auth:
  method: cleartext
  users_file: users.yaml

storage:
  type: local
  path: ./data

catalog:
  type: sqlite
  path: ./catalog.db

cache:
  enabled: true
  max_memory: 512MB
EOF
```

### 2. Create users file

```bash
cat > users.yaml << 'EOF'
users:
  - username: admin
    password_hash: admin  # cleartext for dev only!
    databases: []
EOF
```

### 3. Start the server

```bash
./duckdblayer serve --config config.yaml
```

You should see:
```
duckdblayer starting...
  Port: 5432
  Storage: local (./data)
  Catalog: sqlite (./catalog.db)
  Cache: enabled (512MB)
Ready to accept connections
```

### 4. Connect with psql

```bash
psql -h localhost -p 5432 -U admin -d main
```

Password: `admin`

### 5. Run some queries

```sql
-- Create a table
CREATE TABLE users (
    id INTEGER,
    name TEXT,
    email TEXT,
    created_at TIMESTAMP
);

-- Insert data
INSERT INTO users VALUES
    (1, 'Alice', 'alice@example.com', '2025-01-01 00:00:00'),
    (2, 'Bob', 'bob@example.com', '2025-01-02 00:00:00');

-- Query
SELECT * FROM users;

-- Verify Parquet files exist
\! ls -la ./data/
```

## Verify Parquet Storage

Data is stored as Parquet files. You can query them directly with DuckDB:

```bash
# Install DuckDB CLI if needed
# brew install duckdb  (macOS)
# apt install duckdb   (Ubuntu)

# Query the Parquet files directly
duckdb -c "SELECT * FROM './data/**/*.parquet'"
```

## Production Setup

### 1. Use S3 storage

```yaml
storage:
  type: s3
  s3:
    bucket: my-duckdblayer-bucket
    prefix: data/
    region: us-east-1
```

### 2. Use PostgreSQL catalog

```yaml
catalog:
  type: postgres
  connection_string: postgres://user:pass@localhost:5432/duckdblayer_catalog
```

### 3. Enable TLS (Phase 2)

```yaml
server:
  tls:
    cert_file: /path/to/cert.pem
    key_file: /path/to/key.pem
```

### 4. Use MD5 authentication

```yaml
auth:
  method: md5
  users_file: users.yaml
```

Generate MD5 hash:
```bash
# MD5 hash = md5(password + username)
echo -n "secretadmin" | md5sum
# Use this hash in users.yaml
```

## Migrate from Postgres

```bash
# Export from existing Postgres and import to duckdblayer
./duckdblayer migrate \
    --from postgres://user:pass@localhost:5432/mydb \
    --tables users,orders,products

# Validate migration
./duckdblayer validate --checksum
```

## CLI Reference

```bash
# Start server
./duckdblayer serve [--config config.yaml] [--port 5432]

# Migrate from Postgres
./duckdblayer migrate --from <postgres-url> [--tables table1,table2]

# Validate data integrity
./duckdblayer validate [--checksum]

# Show configuration
./duckdblayer config show

# Version info
./duckdblayer version
```

## Troubleshooting

### "connection refused"
- Check if server is running: `ps aux | grep duckdblayer`
- Check port is not in use: `lsof -i :5432`

### "authentication failed"
- Verify username/password in users.yaml
- Check auth method matches (cleartext vs md5)

### "table not found" after restart
- DuckLake catalog might not be attached
- Check catalog.db exists and is readable

### Slow queries
- Check if cache is enabled in config
- Monitor cache hit rate in logs
- Verify data files are on fast storage

## Next Steps

- Read the [Architecture Overview](./plan.md)
- Check [Type Mapping](./research.md#4-type-mapping-postgres--duckdb) for supported types
- Review [Data Model](./data-model.md) for internal structures
