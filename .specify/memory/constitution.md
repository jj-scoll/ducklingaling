<!--
Sync Impact Report
==================
Version change: 3.1.0 → 3.2.0 (MINOR - two-tier storage architecture with temp table caching)

Modified Sections:
- Technical Constraints: Changed from third-party pgwire library to custom implementation
- Updated Architecture Stack diagram
- Updated Required Dependencies table
- Added Custom pgwire Implementation section with security requirements

Templates requiring updates:
- .specify/templates/plan-template.md: ✅ Compatible
- .specify/templates/spec-template.md: ✅ Compatible
- .specify/templates/tasks-template.md: ✅ Compatible

Follow-up TODOs: None
==================
-->

# DuckDB Layer Constitution

## Project Vision

A Postgres-compatible database server that stores data as Parquet files, using DuckDB as the query engine and DuckLake for metadata/multi-writer coordination. Drop-in replacement for Postgres with dramatically lower storage costs.

## Core Principles

### I. Parquet-Native Storage

All data is stored as Parquet files. DuckLake manages metadata in a SQL catalog. This replaces traditional database storage entirely.

**Non-negotiables:**
- Data files MUST be Parquet format (columnar, compressed, portable)
- Metadata MUST be managed by DuckLake (SQL-based catalog)
- Local caching MUST be supported for performance
- S3/object storage MUST be supported for production
- No proprietary storage formats

**Rationale:** Parquet on object storage is 10-100x cheaper than managed Postgres. Files are portable and queryable by any tool. DuckLake eliminates the operational complexity of Iceberg/Delta while enabling multi-writer concurrency.

### II. Data Durability

The system MUST provide strong durability guarantees appropriate for a primary data store.

**Non-negotiables:**
- All writes MUST be durable before acknowledgment
- DuckLake snapshots MUST enable point-in-time recovery
- Write failures MUST be immediately visible and never silently dropped
- Catalog database (Postgres/SQLite) MUST use standard backup practices
- Parquet files on S3 inherit S3's 11-9s durability

**Rationale:** As the sole data store, durability expectations match or exceed traditional databases.

### III. Cost Efficiency

The primary goal is eliminating Postgres hosting costs. All features MUST serve this goal.

**Non-negotiables:**
- Storage costs MUST be reduced vs equivalent Postgres deployment
- Compute costs MUST be comparable or better
- Operational overhead MUST be manageable by existing team
- Features adding complexity without measurable cost benefit MUST be rejected

**Rationale:** This project exists to save money. Simplicity reduces operational cost.

### IV. CLI-First Interface

All functionality MUST be accessible via CLI with text-based I/O.

**Non-negotiables:**
- Input via stdin/args, output to stdout, errors to stderr
- Support both JSON and human-readable output formats (`--format json|text`)
- Exit codes MUST follow conventions: 0=success, 1=error, 2=usage
- No interactive prompts in normal operation

**Rationale:** CLI-first enables scripting, CI/CD integration, and straightforward testing.

### V. Migration Safety

The system MUST provide a safe migration path from Postgres.

**Non-negotiables:**
- Migration tooling MUST validate data integrity post-migration
- Schema translation from Postgres MUST handle common types and constraints
- Rollback path to Postgres MUST be documented (even if manual)
- Migration MUST be resumable and idempotent

**Rationale:** Teams need confidence to migrate. A clear, tested migration path reduces risk.

### VI. Postgres Wire Compatibility

The system MUST speak PostgreSQL wire protocol for drop-in replacement.

**Non-negotiables:**
- MUST implement pgwire protocol for client connections
- Standard Postgres drivers (psycopg2, pgx, JDBC) MUST work without modification
- Common Postgres SQL syntax MUST be supported (via DuckDB compatibility)
- Unsupported features MUST return clear error messages, not silent failures
- Basic `information_schema` views MUST be available for tool compatibility

**Rationale:** Drop-in replacement means existing applications connect unchanged. The ecosystem of Postgres tooling becomes available immediately.

## Technical Constraints

### Architecture Stack

```
┌─────────────────────────────────────────────────────────┐
│                    Go CLI / Server                      │
│                      (duckdblayer)                      │
└─────────────────┬───────────────────────────────────────┘
                  │
┌─────────────────▼───────────────────────────────────────┐
│              Custom pgwire Server Layer                 │
│         (built on jackc/pgproto3 primitives)            │
│  - Connection handling, auth, TLS                       │
│  - Simple & Extended Query Protocol                     │
│  - Type mapping (Postgres ↔ DuckDB)                     │
└─────────────────┬───────────────────────────────────────┘
                  │
┌─────────────────▼───────────────────────────────────────┐
│                    DuckDB Engine                        │
│              (github.com/duckdb/duckdb-go/v2)           │
└─────────────────┬───────────────────────────────────────┘
                  │
┌─────────────────▼───────────────────────────────────────┐
│                  DuckLake Extension                     │
│              (metadata + multi-writer coordination)     │
└────────┬────────────────────────────────┬───────────────┘
         │                                │
┌────────▼────────┐              ┌────────▼────────┐
│ Metadata Catalog│              │  Data Storage   │
│ (Postgres/SQLite)              │ (Parquet on S3) │
│ - schemas       │              │ - actual data   │
│ - file pointers │              │ - partitioned   │
│ - snapshots     │              │ - compressed    │
└─────────────────┘              └─────────────────┘
```

### Required Dependencies

| Component | Package | Version | Purpose |
|-----------|---------|---------|---------|
| Go | `go` | 1.25+ | Language runtime |
| pgproto3 | `github.com/jackc/pgx/v5/pgproto3` | v5.7.5+ | Low-level Postgres protocol encoding/decoding |
| DuckDB | `github.com/duckdb/duckdb-go/v2` | v2.5.0+ | Query engine (DuckDB 1.4.3 LTS) |
| DuckLake | DuckDB extension (auto-loaded) | v0.3+ | Metadata catalog + multi-writer |

### Custom pgwire Implementation

We build our own pgwire server layer for full control over security and compatibility.

**Why custom instead of third-party:**
- Full control over authentication and TLS implementation
- No third-party code in critical security path
- Tailored type mapping for DuckDB
- Ability to optimize for our specific use case

**Built on battle-tested primitives:**
- `jackc/pgproto3` - Low-level protocol encoding (10k+ stars, powers pgx driver)
- Postgres wire protocol v3 specification (stable since 2003)

**Security requirements for our implementation:**
- TLS 1.2+ MUST be supported and default in production
- Authentication MUST support md5 and scram-sha-256
- Connection limits MUST be configurable
- Query timeouts MUST be enforced
- All auth failures MUST be logged with source IP
- No credentials in logs or error messages

**Implementation phases:**
1. **Phase 1 (MVP):** Simple Query Protocol, password auth, core types
2. **Phase 2:** Extended Query Protocol (prepared statements), TLS
3. **Phase 3:** SCRAM-SHA-256, COPY protocol, connection pooling compatibility

### Storage Architecture

**Two-tier storage model:**

```
WRITES (Durable Path):              READS (Fast Path):
┌─────────────┐                     ┌─────────────┐
│   Client    │                     │   Client    │
└──────┬──────┘                     └──────┬──────┘
       │ INSERT/UPDATE/DELETE              │ SELECT
       ▼                                   ▼
┌─────────────┐                     ┌─────────────┐
│  DuckLake   │ ──snapshot change──▶│ Temp Tables │
│  (Parquet)  │    invalidates      │  (Memory)   │
│  DURABLE    │                     │  EPHEMERAL  │
└─────────────┘                     └─────────────┘
```

**Write path (durability guaranteed):**
- All writes go directly to DuckLake/Parquet
- No write-back caching - zero data loss risk
- DuckLake handles multi-writer coordination
- Small writes inlined to catalog (DuckLake feature)

**Read path (performance optimized):**
- DuckDB temp tables mirror DuckLake data
- Queries hit in-memory cache when valid
- Cache miss = load from Parquet, populate temp table

**Cache invalidation (DuckLake snapshot-driven):**
- DuckLake snapshots serve as cache version keys
- Snapshot change triggers temp table invalidation
- Temp tables rebuild lazily on next query
- Crash recovery = rebuild from Parquet (no corruption risk)

**Development/Testing:**
- Catalog: Local SQLite or DuckDB file
- Data: Local filesystem Parquet files
- Cache: Same temp table model, smaller scale

**Production:**
- Catalog: PostgreSQL (with standard HA/backup)
- Data: S3/GCS Parquet files
- Cache: DuckDB temp tables in memory

### Concurrency Model

DuckLake enables multi-writer coordination via SQL catalog:
- Thousands of concurrent writes per second (vs ~1/sec for Iceberg)
- Catalog database handles transaction coordination
- Small writes inlined to catalog (no small file problem)
- Concurrent reads never blocked by writes

### pgwire Compatibility Tiers

**Tier 1 - Must Work (MVP):**
- Simple Query Protocol (SELECT, INSERT, UPDATE, DELETE)
- Basic authentication (password)
- Core data types (INT, TEXT, FLOAT, BOOLEAN, TIMESTAMP)
- Transaction basics (BEGIN, COMMIT, ROLLBACK)

**Tier 2 - Should Work (Production):**
- Extended Query Protocol (prepared statements)
- More data types (NUMERIC, DATE, BYTEA, JSON)
- Basic `information_schema` views
- Connection pooling compatibility

**Tier 3 - Nice to Have:**
- COPY protocol for bulk operations
- Advanced `pg_catalog` tables
- SSL/TLS connections

### SQL Compatibility

DuckDB provides strong Postgres SQL compatibility. Document gaps explicitly:
- Supported: Most SELECT syntax, JOINs, CTEs, window functions, JSON
- Limited: Some Postgres-specific functions, extensions
- Unsupported: Stored procedures, triggers, foreign keys (DuckLake limitation)

## Risk Acknowledgments

### DuckLake Alpha Status

DuckLake is v0.3 (alpha) as of December 2025. Acknowledged risks:

- **Breaking changes possible** - API/format may change before 1.0
- **Limited production validation** - fewer battle-tested deployments
- **Smaller community** - less Stack Overflow answers, fewer examples

**Mitigation:**
- Design abstraction layer around DuckLake for potential swap-out
- Monitor DuckLake releases closely
- Contribute bug reports upstream
- Have fallback plan (direct Parquet + custom catalog)

### Timeline Pressure

3-month production timeline with alpha dependency requires:
- Aggressive testing from day one
- Clear scope limitation (Tier 1 pgwire only for MVP)
- Acceptance of some rough edges in v1

## Development Workflow

### Testing Requirements

Tests are required but may be written during or after implementation.

**Quality Gates:**
- All write operations MUST have durability tests
- pgwire compatibility MUST have driver tests (psycopg2, pgx at minimum)
- Migration tooling MUST have end-to-end tests with real Postgres data
- Performance benchmarks MUST compare against Postgres baseline

### Code Review Standards

- Changes to write path require explicit review of durability implications
- Changes to pgwire layer require testing with multiple client drivers
- All PRs must include updated metrics/observability if behavior changes

### Documentation Requirements

- All CLI commands MUST have `--help` documentation
- pgwire compatibility matrix MUST be maintained
- Migration process MUST have step-by-step runbook
- Known Postgres incompatibilities MUST be documented

## Governance

This constitution defines the non-negotiable principles for the DuckDB Layer project. All implementation decisions, code reviews, and feature proposals MUST comply.

**Amendment Process:**
1. Proposed changes require written justification with impact analysis
2. Changes affecting data durability (Principle II) require extended review
3. All amendments must update version and sync dependent templates
4. Version follows semantic versioning

**Compliance:**
- All PRs must verify compliance with relevant principles
- Complexity must be justified against cost efficiency goals (Principle III)
- When in doubt, prefer simplicity

**Version**: 3.2.0 | **Ratified**: 2025-12-10 | **Last Amended**: 2025-12-10
