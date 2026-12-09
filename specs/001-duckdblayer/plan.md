# Implementation Plan: DuckDB Layer

**Branch**: `001-duckdblayer` | **Date**: 2025-12-10 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/001-duckdblayer/spec.md`

## Summary

Build a Postgres-compatible database server ("duckdblayer") that stores data as Parquet files using DuckDB as the query engine and DuckLake for metadata/multi-writer coordination. Custom pgwire implementation built on `jackc/pgx/v5/pgproto3` for full control over security. Two-tier storage: writes go directly to DuckLake/Parquet (durable), reads hit DuckDB temp tables (fast cache) with snapshot-driven invalidation.

## Technical Context

**Language/Version**: Go 1.25+ (latest: 1.25.5, Dec 2025)
**Primary Dependencies**:
- `github.com/jackc/pgx/v5/pgproto3` v5.7.5+ - Postgres wire protocol encoding
- `github.com/duckdb/duckdb-go/v2` v2.5.0+ - DuckDB query engine (requires CGO)
- DuckDB 1.4.3 LTS (Dec 9, 2025)
- DuckLake extension v0.3+ (auto-loaded in DuckDB)

**Storage**:
- Durable: DuckLake + Parquet files (local filesystem or S3)
- Cache: DuckDB temp tables (in-memory)
- Catalog: SQLite (dev) or PostgreSQL (prod)

**Testing**: Go standard testing + integration tests with real psql/pgx/psycopg2
**Target Platform**: Linux server (primary), macOS (dev)
**Project Type**: Single project (CLI + server)
**Performance Goals**: 100+ concurrent connections, query latency within 2x of Postgres
**Constraints**: Zero data loss on writes, <500ms p95 for simple queries
**Scale/Scope**: Replace Postgres for cost savings, handle typical web app workloads

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Requirement | Status |
|-----------|-------------|--------|
| I. Parquet-Native Storage | Data in Parquet, metadata in DuckLake | ✅ PASS |
| II. Data Durability | Writes durable before ack, snapshots for recovery | ✅ PASS |
| III. Cost Efficiency | Parquet on S3 = 10-100x cheaper than Postgres | ✅ PASS |
| IV. CLI-First Interface | `duckdblayer serve`, `duckdblayer migrate` | ✅ PASS |
| V. Migration Safety | Migration tool with validation, resumable | ✅ PASS |
| VI. Postgres Wire Compatibility | Custom pgwire on pgproto3, drivers work unchanged | ✅ PASS |

**Custom pgwire Security Requirements:**
- [x] TLS 1.2+ supported (Phase 2)
- [x] Password auth (Phase 1), SCRAM-SHA-256 (Phase 3)
- [x] Connection limits configurable
- [x] Query timeouts enforced
- [x] Auth failures logged with source IP
- [x] No credentials in logs

**Two-tier Storage Model:**
- [x] Writes → DuckLake/Parquet (durable)
- [x] Reads → Temp tables (cache)
- [x] Snapshot-driven cache invalidation

## Project Structure

### Documentation (this feature)

```text
specs/001-duckdblayer/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output (CLI interface)
└── tasks.md             # Phase 2 output
```

### Source Code (repository root)

```text
cmd/
└── duckdblayer/
    └── main.go              # CLI entry point

internal/
├── pgwire/                  # Custom Postgres wire protocol server
│   ├── server.go            # TCP listener, connection management
│   ├── conn.go              # Per-connection state machine
│   ├── auth.go              # Authentication (password, SCRAM)
│   ├── messages.go          # Message handlers (Query, Parse, Bind, etc.)
│   ├── types.go             # Postgres ↔ DuckDB type mapping
│   └── errors.go            # Postgres error codes
│
├── engine/                  # DuckDB + DuckLake integration
│   ├── engine.go            # DuckDB connection management
│   ├── ducklake.go          # DuckLake extension setup
│   ├── cache.go             # Temp table cache management
│   └── snapshot.go          # Snapshot tracking for cache invalidation
│
├── storage/                 # Storage backends
│   ├── storage.go           # Interface
│   ├── local.go             # Local filesystem
│   └── s3.go                # S3/compatible object storage
│
├── migrate/                 # Migration tooling
│   ├── migrate.go           # Migration orchestration
│   ├── postgres.go          # Postgres source connector
│   └── validate.go          # Data integrity validation
│
└── config/                  # Configuration
    └── config.go            # Config parsing, defaults

tests/
├── integration/             # Full stack tests
│   ├── psql_test.go         # psql compatibility
│   ├── pgx_test.go          # Go pgx driver
│   └── psycopg2_test.py     # Python psycopg2 driver
├── unit/                    # Unit tests (co-located with code)
└── fixtures/                # Test data

go.mod
go.sum
Makefile
```

**Structure Decision**: Single project with `cmd/` for CLI entry and `internal/` for packages. This matches Go conventions and keeps the codebase simple. The `internal/` directory prevents external import of implementation details.

## Complexity Tracking

| Potential Concern | Justification | Simpler Alternative Rejected |
|-------------------|---------------|------------------------------|
| Custom pgwire | Full security control required by constitution | Third-party libs lack security guarantees |
| Two-tier storage | Needed for read performance + durability | Single-tier would be slow (cold Parquet reads) |
| DuckLake alpha | Only option for multi-writer Parquet | Iceberg too complex, Delta read-only in DuckDB |

## Implementation Phases

### Phase 1: MVP (Tier 1 pgwire)

**Goal**: Connect with psql, run basic CRUD, data persists as Parquet

**Scope**:
- Simple Query Protocol only
- Password authentication (cleartext initially, then md5)
- Core types: INT, BIGINT, TEXT, VARCHAR, FLOAT, DOUBLE, BOOLEAN, TIMESTAMP
- Transactions: BEGIN, COMMIT, ROLLBACK
- DuckLake integration for persistence
- Local filesystem storage
- Basic CLI: `duckdblayer serve`

**Success Criteria**:
- `psql` connects and runs `SELECT 1;`
- `CREATE TABLE`, `INSERT`, `SELECT`, `UPDATE`, `DELETE` work
- Data visible in Parquet files after commit
- Server restarts without data loss

### Phase 2: Production Ready (Tier 2 pgwire)

**Goal**: Real applications work, TLS enabled, S3 storage

**Scope**:
- Extended Query Protocol (prepared statements)
- TLS 1.2+ support
- More types: NUMERIC, DATE, TIME, BYTEA, JSON, UUID
- `information_schema.tables`, `information_schema.columns`
- S3 storage backend
- Temp table caching with snapshot invalidation
- Connection pooling compatibility
- CLI: `duckdblayer migrate`

**Success Criteria**:
- Go pgx driver works with prepared statements
- Python psycopg2 works with parameterized queries
- Data stored in S3, queries fast via cache
- Migration from Postgres succeeds

### Phase 3: Hardened (Tier 3 pgwire)

**Goal**: Full security, bulk operations, advanced compatibility

**Scope**:
- SCRAM-SHA-256 authentication
- COPY protocol for bulk import/export
- More `pg_catalog` tables for tool compatibility
- Connection limits and query timeouts
- Metrics and observability
- Multi-instance coordination testing

**Success Criteria**:
- Security audit passes
- COPY loads data 10x faster than INSERT
- Grafana/DBeaver connect and browse schema
- Multiple duckdblayer instances share same DuckLake safely
