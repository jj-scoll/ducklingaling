# CLI Contract: duckdblayer

## Overview

`duckdblayer` is a single binary with subcommands following standard Unix conventions.

## Global Flags

```
--config, -c    Path to config file (default: ./config.yaml)
--format, -f    Output format: text, json (default: text)
--verbose, -v   Verbose output
--help, -h      Show help
```

## Commands

### `serve`

Start the duckdblayer server.

```
duckdblayer serve [flags]
```

**Flags:**
```
--port, -p      Override server port (default: from config or 5432)
--host          Override bind host (default: from config or 0.0.0.0)
```

**Exit Codes:**
- 0: Clean shutdown (SIGINT/SIGTERM)
- 1: Startup failure (port in use, config error, etc.)

**Output (text):**
```
duckdblayer starting...
  Port: 5432
  Storage: local (./data)
  Catalog: sqlite (./catalog.db)
  Cache: enabled (512MB)
Ready to accept connections
```

**Output (json):**
```json
{"level":"info","msg":"starting","port":5432,"storage":"local","catalog":"sqlite"}
{"level":"info","msg":"ready"}
```

---

### `migrate`

Migrate data from PostgreSQL to duckdblayer.

```
duckdblayer migrate --from <postgres-url> [flags]
```

**Flags:**
```
--from          PostgreSQL connection URL (required)
--tables        Comma-separated list of tables (default: all)
--schema        Schema to migrate (default: public)
--batch-size    Rows per batch (default: 10000)
--resume        Resume interrupted migration
--dry-run       Show what would be migrated without doing it
```

**Exit Codes:**
- 0: Migration successful
- 1: Migration failed
- 2: Invalid arguments

**Output (text):**
```
Connecting to postgres://...
Found 5 tables to migrate

Migrating users... 10000/10000 rows [====] 100%
Migrating orders... 50000/50000 rows [====] 100%
...

Migration complete:
  Tables: 5
  Rows: 150000
  Duration: 45s
```

**Output (json):**
```json
{"level":"info","msg":"migration_start","tables":5}
{"level":"info","msg":"table_progress","table":"users","rows":10000,"total":10000}
{"level":"info","msg":"migration_complete","tables":5,"rows":150000,"duration_ms":45000}
```

---

### `validate`

Validate data integrity.

```
duckdblayer validate [flags]
```

**Flags:**
```
--checksum      Compute checksums (slower but thorough)
--table         Validate specific table only
--compare       Compare against source Postgres URL
```

**Exit Codes:**
- 0: Validation passed
- 1: Validation failed
- 2: Invalid arguments

**Output (text):**
```
Validating duckdblayer data...

Table: users
  Rows: 10000
  Checksum: a1b2c3d4 ✓

Table: orders
  Rows: 50000
  Checksum: e5f6g7h8 ✓

Validation passed: 5 tables, 150000 rows
```

---

### `config`

Configuration management.

```
duckdblayer config <subcommand>
```

**Subcommands:**

#### `config show`

Show current configuration.

```
duckdblayer config show
```

**Output (text):**
```
Configuration (from ./config.yaml):

server:
  port: 5432
  host: 0.0.0.0
  max_connections: 100

auth:
  method: md5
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
```

#### `config validate`

Validate configuration file.

```
duckdblayer config validate [--config path]
```

**Exit Codes:**
- 0: Config valid
- 1: Config invalid

---

### `version`

Show version information.

```
duckdblayer version
```

**Output (text):**
```
duckdblayer v0.1.0
  Go: go1.25.5
  DuckDB: v1.4.3
  DuckLake: v0.3
  Built: 2025-12-10
```

**Output (json):**
```json
{
  "version": "0.1.0",
  "go_version": "go1.25.5",
  "duckdb_version": "1.4.3",
  "ducklake_version": "0.3",
  "build_date": "2025-12-10"
}
```

---

## Configuration File Schema

**config.yaml:**

```yaml
# Server configuration
server:
  port: 5432                    # TCP port (default: 5432)
  host: "0.0.0.0"               # Bind address (default: 0.0.0.0)
  max_connections: 100          # Max concurrent connections (default: 100)
  query_timeout: "30s"          # Query timeout (default: 30s)

# Authentication
auth:
  method: "md5"                 # cleartext, md5, scram-sha-256 (default: md5)
  users_file: "users.yaml"      # Path to users file

# Storage backend
storage:
  type: "local"                 # local, s3 (default: local)
  path: "./data"                # Local path (for type: local)

  # S3 configuration (for type: s3)
  s3:
    bucket: "my-bucket"
    prefix: "duckdblayer/"
    region: "us-east-1"
    endpoint: ""                # Custom endpoint for MinIO, etc.

# DuckLake catalog
catalog:
  type: "sqlite"                # sqlite, postgres (default: sqlite)
  path: "./catalog.db"          # SQLite path (for type: sqlite)
  connection_string: ""         # Postgres URL (for type: postgres)

# Query cache
cache:
  enabled: true                 # Enable temp table cache (default: true)
  max_memory: "512MB"           # Max cache memory (default: 512MB)
```

**users.yaml:**

```yaml
users:
  - username: "admin"
    password_hash: "md5..."     # MD5 or SCRAM hash
    databases: []               # Allowed databases (empty = all)

  - username: "readonly"
    password_hash: "md5..."
    databases: ["analytics"]
```

---

## Environment Variables

All config values can be overridden via environment:

```bash
DUCKDBLAYER_SERVER_PORT=5433
DUCKDBLAYER_STORAGE_TYPE=s3
DUCKDBLAYER_STORAGE_S3_BUCKET=my-bucket
DUCKDBLAYER_CATALOG_TYPE=postgres
DUCKDBLAYER_CATALOG_CONNECTION_STRING=postgres://...
```

Format: `DUCKDBLAYER_<SECTION>_<KEY>` (nested with underscores)

---

## Signals

- `SIGINT` / `SIGTERM`: Graceful shutdown (finish active queries, close connections)
- `SIGHUP`: Reload configuration (users file only, not storage/catalog)
