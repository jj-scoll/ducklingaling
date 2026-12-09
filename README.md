# Ducklingaling

A Postgres-compatible database server that stores data as Parquet files. Connect with any PostgreSQL client (psql, pgx, psycopg2) while benefiting from columnar storage and dramatically lower costs.

## Why Ducklingaling?

| Feature | PostgreSQL | Ducklingaling |
|---------|------------|-------------|
| Storage Format | Row-based (heap) | Columnar (Parquet) |
| Storage Cost (S3) | N/A | ~$0.023/GB/month |
| Analytical Queries | Slow | Fast (columnar) |
| Client Compatibility | Native | Full wire protocol |
| Multi-writer | Yes | Yes (via DuckLake) |

**Use Cases:**
- Replace Postgres for analytical workloads
- Store data cheaply on S3 while keeping Postgres compatibility
- Query Parquet files with standard SQL tools
- Migrate from Postgres without changing application code

## Quick Start

### Prerequisites

- Go 1.21+ with CGO enabled
- psql or any PostgreSQL client

### Build

```bash
git clone https://github.com/jj-scoll/ducklingaling.git
cd ducklingaling

# Using Task (recommended)
task build

# Or manually
CGO_ENABLED=1 go build -o bin/ducklingaling ./cmd/ducklingaling
```

### Configure

```bash
# Copy example configs
cp config.example.yaml config.yaml
cp users.example.yaml users.yaml

# Edit as needed (defaults work for local development)
```

### Run

```bash
# Using Task
task serve:dev

# Or directly
./bin/ducklingaling serve --config config.yaml
```

### Connect

```bash
psql -h localhost -p 5432 -U admin -d main
# Password: admin
```

```sql
CREATE TABLE users (id INTEGER, name TEXT, email TEXT);
INSERT INTO users VALUES (1, 'Alice', 'alice@example.com');
SELECT * FROM users;
```

## Features

### PostgreSQL Wire Protocol

Full compatibility with PostgreSQL clients:

- **Simple Query Protocol** - Direct SQL execution
- **Extended Query Protocol** - Prepared statements, parameterized queries
- **Transaction Support** - BEGIN, COMMIT, ROLLBACK
- **Type System** - INTEGER, TEXT, BOOLEAN, TIMESTAMP, JSON, UUID, and more

### Storage

- **Local Filesystem** - Development and single-node deployments
- **S3/Compatible** - Production deployments (MinIO, DigitalOcean Spaces, etc.)
- **Parquet Format** - Efficient columnar storage with compression

### Caching

Two-tier architecture for optimal performance:

1. **Write Path** - Goes directly to DuckLake/Parquet (durable)
2. **Read Path** - Uses in-memory cache (fast)
3. **Invalidation** - Threshold-based (15s quiet period)

### Concurrency

- **Row-level Locking** - Fine-grained locks for concurrent writes
- **Table-level Fallback** - When row ID can't be extracted
- **DuckLake Coordination** - Multi-instance write safety

### Security

- **Authentication** - Cleartext (dev), MD5 (prod)
- **Connection Limits** - Configurable max connections
- **Query Timeouts** - Prevent runaway queries

## Configuration

### Server (`config.yaml`)

```yaml
server:
  port: 5432
  host: "0.0.0.0"
  max_connections: 100
  query_timeout: "30s"

auth:
  method: "cleartext"  # or "md5"
  users_file: "users.yaml"

storage:
  type: "local"  # or "s3"
  path: "./data"

  # S3 configuration (when type: s3)
  # s3:
  #   bucket: "my-bucket"
  #   prefix: "ducklingaling/"
  #   region: "us-east-1"
  #   endpoint: ""  # For MinIO/compatible

catalog:
  type: "sqlite"  # or "postgres"
  path: "./catalog.db"

cache:
  enabled: true
  max_memory: "512MB"

duckdb:
  threads: 0         # 0 = all cores, or set specific number
  memory_limit: ""   # e.g., "4GB", "8GB" (empty = no limit)
```

### Users (`users.yaml`)

```yaml
users:
  - username: admin
    password_hash: admin  # cleartext mode
    databases: ["main"]

  - username: readonly
    password_hash: secret  # cleartext mode
    databases: ["main"]
```

#### MD5 Authentication (Recommended for Production)

When using `auth.method: "md5"`, you must store the MD5 hash of `password + username`:

```bash
# Generate MD5 hash: echo -n "PASSWORD_USERNAME" | md5sum
# Note: password comes FIRST, then username, with no separator

# Example for username "admin" with password "mySecretPass":
echo -n "mySecretPassadmin" | md5sum
# Output: a1b2c3d4e5f6...  (use this as password_hash)
```

Then configure your users.yaml:

```yaml
users:
  - username: admin
    password_hash: a1b2c3d4e5f6...  # md5(password + username)
    databases: ["main"]
```

**Important:** The hash is tied to the username! If you rename a user, you must regenerate the hash.

## CLI Reference

```bash
# Start the server
ducklingaling serve [--config config.yaml] [--verbose]

# Migrate from PostgreSQL
ducklingaling migrate --from postgres://user:pass@host:5432/db [--tables t1,t2]

# Validate data integrity
ducklingaling validate [--checksum]

# Show configuration
ducklingaling config show

# Version information
ducklingaling version
```

## Development

### Task Commands

```bash
# Build
task build              # Build all binaries
task build:server       # Build server only
task build:loadtest     # Build load test tool

# Test
task test               # Run all tests
task test:v             # Verbose output
task test:race          # With race detector
task test:coverage      # Generate coverage report

# Development
task serve:dev          # Run with go run
task serve:verbose      # With verbose logging
task dev                # Full check: fmt, lint, test, build

# Load Testing
task loadtest           # Default: mixed workload, 10 clients, 30s
task loadtest:read      # Read-only workload
task loadtest:write     # Write-heavy workload
task loadtest:quick     # Quick smoke test (5 clients, 10s)
task loadtest:heavy     # Heavy load (20 clients, 60s)

# Lint
task lint               # Run golangci-lint
task lint:fix           # Auto-fix issues
task fmt                # Format code
```

### Project Structure

```
cmd/
└── ducklingaling/        # CLI entry point
    └── main.go

internal/
├── pgwire/             # PostgreSQL wire protocol
│   ├── server.go       # TCP listener, connection management
│   ├── conn.go         # Per-connection state machine
│   ├── auth.go         # Authentication
│   ├── messages.go     # Simple query protocol
│   ├── extended.go     # Extended query protocol
│   └── types.go        # Type encoding/decoding
│
├── engine/             # DuckDB + DuckLake integration
│   ├── engine.go       # Connection management
│   ├── ducklake.go     # DuckLake extension
│   ├── cache.go        # Query result caching
│   ├── row_lock.go     # Row-level locking
│   └── table_lock.go   # Table-level locking
│
├── storage/            # Storage backends
│   ├── local.go        # Local filesystem
│   └── s3.go           # S3/compatible
│
├── migrate/            # Migration tooling
│   ├── migrate.go      # Orchestration
│   ├── postgres.go     # Postgres source
│   └── validate.go     # Data validation
│
├── config/             # Configuration
│   └── config.go
│
└── loadtest/           # Load testing
    └── loadtest.go
```

## PostgreSQL Compatibility

### Supported

- Basic SQL: SELECT, INSERT, UPDATE, DELETE
- DDL: CREATE TABLE, DROP TABLE, ALTER TABLE
- Transactions: BEGIN, COMMIT, ROLLBACK
- Types: INTEGER, BIGINT, TEXT, VARCHAR, BOOLEAN, FLOAT, DOUBLE, TIMESTAMP, DATE, TIME, NUMERIC, JSON, UUID, BYTEA
- Prepared statements and parameterized queries
- information_schema.tables, information_schema.columns

### Not Supported

- Stored procedures and functions
- Triggers
- Foreign keys (DuckLake limitation)
- LISTEN/NOTIFY
- Logical replication
- Some pg_catalog tables

See [docs/compatibility.md](docs/compatibility.md) for details.

## Querying DuckLake Metadata

DuckLake stores metadata in a catalog (SQLite or PostgreSQL) while data lives as Parquet files. You can query this metadata directly through any PostgreSQL client.

### List Tables and Columns

```sql
-- List all user tables
SELECT table_schema, table_name
FROM information_schema.tables
WHERE table_schema NOT IN ('information_schema', 'pg_catalog');

-- List columns for a specific table
SELECT column_name, data_type, is_nullable
FROM information_schema.columns
WHERE table_name = 'your_table';
```

### Query Snapshots (Time-Travel History)

```sql
-- View all snapshots
SELECT * FROM lake.snapshots();

-- Filter snapshots by table name
SELECT snapshot_id, snapshot_time, changes
FROM lake.snapshots()
WHERE changes::VARCHAR LIKE '%users%';

-- When was a table last modified?
SELECT MAX(snapshot_time) AS last_modified
FROM lake.snapshots()
WHERE changes::VARCHAR LIKE '%my_table%';
```

Snapshot columns: `snapshot_id`, `snapshot_time`, `schema_version`, `changes`, `author`, `commit_message`.

### List Files for a Table

```sql
-- Get all Parquet files for a table
SELECT * FROM ducklake_list_files('lake', 'users');

-- Files at a specific snapshot version
SELECT * FROM ducklake_list_files('lake', 'users', snapshot_version => 5);

-- Files at a point in time
SELECT * FROM ducklake_list_files('lake', 'users',
    snapshot_time => '2024-12-01 10:00:00');
```

### Inspect Maintenance Operations

Use `dry_run => true` to preview what would be cleaned up without making changes:

```sql
-- Preview expired snapshots
CALL ducklake_expire_snapshots('lake',
    dry_run => true,
    older_than => now() - INTERVAL '1 week');

-- Preview files scheduled for deletion
CALL ducklake_cleanup_old_files('lake',
    dry_run => true,
    older_than => now() - INTERVAL '1 week');

-- Preview orphaned files
CALL ducklake_delete_orphaned_files('lake',
    dry_run => true,
    older_than => now() - INTERVAL '1 week');
```

### DuckLake Configuration Options

```sql
-- Set Parquet compression
CALL ducklake.set_option('parquet_compression', 'zstd');
CALL ducklake.set_option('parquet_compression_level', '3');

-- Set maintenance thresholds
CALL lake.set_option('expire_older_than', '168h');
CALL lake.set_option('rewrite_delete_threshold', '0.95');
```

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                      PostgreSQL Clients                      │
│              (psql, pgx, psycopg2, JDBC, etc.)              │
└─────────────────────────┬───────────────────────────────────┘
                          │ PostgreSQL Wire Protocol
                          ▼
┌─────────────────────────────────────────────────────────────┐
│                       Ducklingaling                            │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐  │
│  │   pgwire    │  │   engine    │  │       cache         │  │
│  │  (protocol) │──│  (DuckDB)   │──│  (memory tables)    │  │
│  └─────────────┘  └──────┬──────┘  └─────────────────────┘  │
└──────────────────────────┼──────────────────────────────────┘
                           │ DuckLake
                           ▼
┌─────────────────────────────────────────────────────────────┐
│                      Storage Layer                           │
│  ┌─────────────────┐              ┌─────────────────────┐   │
│  │  Parquet Files  │              │  Catalog (SQLite/PG) │   │
│  │  (S3 or Local)  │              │                      │   │
│  └─────────────────┘              └─────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

## Performance

See [BENCHMARKS.md](BENCHMARKS.md) for an e-commerce analytics benchmark against PostgreSQL 16 (up to 150M line items: 2x to 57x faster on analytical queries, 6.5x smaller on disk).

### Load Test Results (10 clients, 30s, mixed workload)

| Metric | Value |
|--------|-------|
| Throughput | ~1,000-5,000 qps |
| P50 Latency | ~1-5ms |
| P99 Latency | ~10-50ms |

Performance varies based on:
- Query complexity
- Cache hit rate
- Storage backend (local vs S3)
- Concurrent writers

Run your own benchmarks:
```bash
task loadtest CLIENTS=20 DURATION=60
```

## Troubleshooting

### Connection Issues

```bash
# Check if server is running
ps aux | grep ducklingaling

# Check port availability
lsof -i :5432

# Test connection
psql -h localhost -p 5432 -U admin -d main -c "SELECT 1"
```

### Authentication Failures

- Verify username/password in `users.yaml`
- Check auth method matches config (cleartext vs md5)
- Check server logs for details

### Slow Queries

- Verify cache is enabled: `cache.enabled: true`
- Check cache hit rate in logs
- For writes, ensure row-level locking is extracting IDs

### Data Not Persisting

- Check `storage.path` is writable
- Verify DuckLake catalog is attached
- Check for errors in server logs

## Contributing

1. Fork the repository
2. Create a feature branch
3. Run tests: `task test`
4. Run linter: `task lint`
5. Submit a pull request

## License

MIT License - see [LICENSE](LICENSE) for details.

## Python Client Library

A full-featured Python client with DuckLake integration:

```bash
pip install ducklingaling
```

```python
import ducklingaling

conn = ducklingaling.connect(host="localhost", user="admin", password="secret")

# Attach a DuckLake catalog
conn.attach_catalog("/data/my_catalog.db", "/data/files")

# Standard DB-API 2.0 operations
cursor = conn.cursor()
cursor.execute("SELECT * FROM users")
rows = cursor.fetchall()

# DuckLake-specific features
snapshots = conn.list_snapshots()
changes = conn.table_changes('users', start=1, end=5)  # CDC-style change feed
old_data = conn.query_at_version('users', version=3)   # Time travel

# Metadata introspection
tables = conn.list_tables()
columns = conn.describe_table('users')

# Maintenance
conn.checkpoint()
conn.expire_snapshots(older_than_days=7)

conn.close()
```

See [quickstart.md](quickstart.md) for full Python documentation.

## Acknowledgments

- [DuckDB](https://duckdb.org/) - The embedded analytical database
- [DuckLake](https://ducklake.select/) - Multi-writer Parquet coordination
- [pgx](https://github.com/jackc/pgx) - PostgreSQL driver and protocol library
