# Research: DuckDB Layer

**Date**: 2025-12-10
**Input**: Technical Context from plan.md

## Research Summary

This document captures key technical decisions made during the planning phase, based on extensive research into pgwire implementations, lakehouse formats, and storage architectures.

---

## 1. Postgres Wire Protocol Implementation

### Decision: Custom implementation using `github.com/jackc/pgx/v5/pgproto3`

### Rationale:
- **Full security control**: Authentication and TLS in our code, no third-party in critical path
- **Tailored for DuckDB**: Type mapping optimized for DuckDB's type system
- **Battle-tested foundation**: pgproto3 powers pgx (10k+ stars), most popular Go Postgres driver
- **MIT License**: Fully permissive, no legal concerns

### Alternatives Considered:

| Option | Pros | Cons | Verdict |
|--------|------|------|---------|
| `jeroenrinzema/psql-wire` | Higher-level API, faster start | Less control, 206 stars | Rejected - want security control |
| CockroachDB pgwire | Production-grade | Proprietary license (Nov 2024), 26+ internal deps | Rejected - legal blocker |
| DuckDB httpserver extension | Working, official | Not Postgres-compatible, requires app changes | Rejected - need drop-in |

### Key Implementation Details:
- pgproto3 is now part of pgx v5 (not deprecated, just consolidated)
- Import: `github.com/jackc/pgx/v5/pgproto3`
- Provides: `Backend` (server-side), all message types, encoding/decoding
- We implement: connection handling, auth, query execution, type mapping

---

## 2. Lakehouse Format / Write Model

### Decision: DuckLake (SQL-based catalog + Parquet files)

### Rationale:
- **Multi-writer support**: 1000s concurrent writes/sec (vs ~1/sec for Iceberg)
- **SQL-native metadata**: Uses Postgres/SQLite for catalog (we already know how to operate these)
- **Small file handling**: Data inlining eliminates small file problem
- **Native DuckDB integration**: First-class extension, standard SQL interface
- **Simpler operations**: No manifest files, no compaction jobs

### Alternatives Considered:

| Option | Pros | Cons | Verdict |
|--------|------|------|---------|
| Delta Lake | Battle-tested, time travel | DuckDB read-only, Spark-centric, Go support immature | Rejected |
| Apache Iceberg | Wide ecosystem, schema evolution | ~1 write/sec, complex (catalogs, compaction), overkill | Rejected |
| Raw Parquet | Simplest | No transactions, no multi-writer, no metadata | Rejected |

### Risk Acknowledgment:
DuckLake is v0.3 (alpha). Mitigations:
- Design abstraction layer for potential swap-out
- Monitor releases, contribute bug reports
- Fallback plan: direct Parquet + custom catalog

---

## 3. Storage Architecture

### Decision: Two-tier model (DuckLake durable + temp table cache)

### Rationale:
- **Zero data loss**: Writes go directly to DuckLake/Parquet
- **Fast reads**: Temp tables serve queries from memory
- **Simple invalidation**: DuckLake snapshots as cache keys
- **Crash-safe**: Cache is ephemeral, rebuild from Parquet on restart

### Write Path:
```
Client INSERT/UPDATE/DELETE
        ↓
    DuckLake (Parquet) ← DURABLE, acknowledged only after write
        ↓
    Snapshot ID changes
        ↓
    Cache invalidation triggered
```

### Read Path:
```
Client SELECT
        ↓
    Check temp table cache
        ↓ (hit)              ↓ (miss)
    Return from memory    Load from Parquet → populate temp table → return
```

### Cache Invalidation:
- Track current DuckLake snapshot ID
- On read, compare snapshot ID
- If changed, invalidate temp table, lazy rebuild on next query

---

## 4. Type Mapping (Postgres ↔ DuckDB)

### Decision: Map common types, fail clearly on unsupported

### Core Types (Phase 1):

| Postgres | DuckDB | OID | Notes |
|----------|--------|-----|-------|
| INTEGER | INTEGER | 23 | Direct |
| BIGINT | BIGINT | 20 | Direct |
| SMALLINT | SMALLINT | 21 | Direct |
| TEXT | VARCHAR | 25 | DuckDB VARCHAR unlimited |
| VARCHAR(n) | VARCHAR | 1043 | Length ignored by DuckDB |
| BOOLEAN | BOOLEAN | 16 | Direct |
| REAL | FLOAT | 700 | Direct |
| DOUBLE PRECISION | DOUBLE | 701 | Direct |
| TIMESTAMP | TIMESTAMP | 1114 | Direct |
| TIMESTAMPTZ | TIMESTAMPTZ | 1184 | Direct |

### Extended Types (Phase 2):

| Postgres | DuckDB | OID | Notes |
|----------|--------|-----|-------|
| NUMERIC | DECIMAL | 1700 | Precision preserved |
| DATE | DATE | 1082 | Direct |
| TIME | TIME | 1083 | Direct |
| BYTEA | BLOB | 17 | Direct |
| JSON | JSON | 114 | Via DuckDB JSON extension |
| JSONB | JSON | 3802 | Treated as JSON |
| UUID | UUID | 2950 | Direct |

### Unsupported (fail with clear error):

| Postgres | Reason |
|----------|--------|
| SERIAL/BIGSERIAL | Use INTEGER + sequence simulation |
| ARRAY types | DuckDB arrays differ |
| Composite types | Not supported |
| Range types | Not supported |
| Geometric types | Not supported |

---

## 5. Authentication

### Decision: Phased approach (password → SCRAM-SHA-256)

### Phase 1 (MVP):
- Cleartext password (for testing only)
- MD5 password authentication

### Phase 2:
- TLS required in production
- Connection over TLS only for password auth

### Phase 3:
- SCRAM-SHA-256 (standard, secure)
- Client certificate authentication (optional)

### User Storage:
- Simple config file initially (users.yaml or similar)
- Future: DuckLake table for users (self-hosted metadata)

---

## 6. CLI Design

### Decision: Single binary with subcommands

### Commands:

```bash
# Start server
duckdblayer serve [--port 5432] [--config config.yaml]

# Migrate from Postgres
duckdblayer migrate --from postgres://... [--tables table1,table2]

# Validate data integrity
duckdblayer validate [--checksum]

# Show version and config
duckdblayer version
duckdblayer config show
```

### Configuration (config.yaml):
```yaml
server:
  port: 5432
  host: 0.0.0.0
  max_connections: 100
  query_timeout: 30s

auth:
  method: md5  # cleartext, md5, scram-sha-256
  users_file: users.yaml

storage:
  type: local  # local, s3
  path: ./data
  # s3:
  #   bucket: my-bucket
  #   prefix: duckdblayer/
  #   region: us-east-1

catalog:
  type: sqlite  # sqlite, postgres
  path: ./catalog.db
  # postgres:
  #   connection_string: postgres://...

cache:
  enabled: true
  max_memory: 1GB
```

---

## 7. Testing Strategy

### Unit Tests:
- Type mapping functions
- Protocol message encoding/decoding
- Cache invalidation logic

### Integration Tests:
- Full server with psql
- Go pgx driver compatibility
- Python psycopg2 compatibility
- Transaction semantics (BEGIN/COMMIT/ROLLBACK)

### Fixtures:
- Sample Postgres database for migration testing
- Various data types for type mapping tests

### Tools:
- Go standard `testing` package
- `testcontainers-go` for real Postgres in tests
- Python pytest for psycopg2 tests

---

## 8. Performance Considerations

### Connection Handling:
- Goroutine per connection (Go's standard model)
- Connection pool for DuckDB (single writer, multiple readers)

### Query Execution:
- Simple queries: Parse → Execute → Stream results
- Prepared statements: Cache parsed statements per connection

### Memory Management:
- Temp table size limits (configurable)
- LRU eviction for cache under pressure
- Streaming results for large result sets

### Benchmarks Needed:
- Simple SELECT latency vs Postgres
- INSERT throughput (single row, batch)
- Concurrent connection scaling
- Cache hit ratio impact

---

## Sources

- [pgx v5 pgproto3 package](https://pkg.go.dev/github.com/jackc/pgx/v5/pgproto3) - v5.7.5+
- [DuckLake documentation](https://ducklake.select/) - v0.3
- [DuckDB Go driver](https://github.com/duckdb/duckdb-go) - v2.5.0+ (DuckDB 1.4.3 LTS)
- [Go 1.25 Release Notes](https://go.dev/doc/go1.25)
- [PostgreSQL wire protocol v3](https://www.postgresql.org/docs/current/protocol.html)
- [PostgreSQL type OIDs](https://www.postgresql.org/docs/current/datatype-oid.html)
