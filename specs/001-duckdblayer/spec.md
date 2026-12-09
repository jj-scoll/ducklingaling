# Feature Specification: DuckDB Layer

**Feature Branch**: `001-duckdblayer`
**Created**: 2025-12-10
**Status**: Draft
**Input**: User description: "A Postgres drop-in replacement using DuckDB + DuckLake + Parquet, with custom pgwire implementation"

## User Scenarios & Testing

### User Story 1 - Connect with psql and Run Queries (Priority: P1)

As a developer, I can connect to duckdblayer using `psql` or any Postgres client and run SQL queries, so that I can use my existing tools without modification.

**Why this priority**: This is the core value proposition - Postgres compatibility. Without this, nothing else matters.

**Independent Test**: Start duckdblayer, connect with `psql postgresql://localhost:5432/mydb`, run `SELECT 1;` and get result.

**Acceptance Scenarios**:

1. **Given** duckdblayer is running on port 5432, **When** I connect with `psql -h localhost -p 5432 -U user -d mydb`, **Then** I get a SQL prompt
2. **Given** I'm connected via psql, **When** I run `SELECT 1 + 1;`, **Then** I receive `2` as the result
3. **Given** I'm connected via psql, **When** I run `CREATE TABLE users (id INT, name TEXT);`, **Then** the table is created
4. **Given** a table exists, **When** I run `INSERT INTO users VALUES (1, 'Alice');`, **Then** the row is inserted
5. **Given** data exists, **When** I run `SELECT * FROM users;`, **Then** I see the data
6. **Given** I'm connected, **When** I run `BEGIN; INSERT ...; COMMIT;`, **Then** the transaction completes

---

### User Story 2 - Data Persists as Parquet Files (Priority: P1)

As an operator, I can see that all data is stored as Parquet files on disk (or S3), so that I can verify storage costs are reduced and data is portable.

**Why this priority**: This is the cost-saving mechanism - the reason this project exists.

**Independent Test**: Insert data via psql, then use DuckDB CLI directly to query the same Parquet files.

**Acceptance Scenarios**:

1. **Given** I've inserted data via duckdblayer, **When** I list files in the data directory, **Then** I see `.parquet` files
2. **Given** Parquet files exist, **When** I query them with standalone DuckDB, **Then** I see the same data
3. **Given** I configure S3 storage, **When** I insert data, **Then** Parquet files appear in S3
4. **Given** data is in S3, **When** I query via duckdblayer, **Then** local caching improves repeated query performance

---

### User Story 3 - Connect with Application Drivers (Priority: P2)

As a developer, I can connect using standard Postgres drivers (Go pgx, Python psycopg2, Node pg) without code changes, so that existing applications work immediately.

**Why this priority**: Real-world applications use drivers, not just psql. This validates drop-in replacement claim.

**Independent Test**: Write a simple Go program using pgx, connect to duckdblayer, run CRUD operations.

**Acceptance Scenarios**:

1. **Given** duckdblayer is running, **When** I connect with Go pgx driver, **Then** connection succeeds
2. **Given** I'm connected with pgx, **When** I use prepared statements, **Then** they execute correctly
3. **Given** duckdblayer is running, **When** I connect with Python psycopg2, **Then** connection succeeds
4. **Given** I'm connected with psycopg2, **When** I use parameterized queries, **Then** they execute correctly
5. **Given** any driver connection, **When** I query `information_schema.tables`, **Then** I see my tables

---

### User Story 4 - Migrate Data from Postgres (Priority: P2)

As an operator, I can migrate an existing Postgres database to duckdblayer, so that I can switch without data loss.

**Why this priority**: Without migration, adoption requires starting fresh - major barrier.

**Independent Test**: Export schema and data from Postgres, import into duckdblayer, verify row counts match.

**Acceptance Scenarios**:

1. **Given** a Postgres database with tables, **When** I run `duckdblayer migrate --from postgres://...`, **Then** tables are created in duckdblayer
2. **Given** migration is running, **When** it completes, **Then** row counts match source
3. **Given** a large table, **When** migration is interrupted, **Then** I can resume from where it stopped
4. **Given** migration completed, **When** I run validation, **Then** checksums match source

---

### User Story 5 - Multiple Writers Concurrently (Priority: P3)

As an operator running multiple application instances, I can have concurrent writers without corruption, so that I can scale horizontally.

**Why this priority**: Production workloads have multiple writers. DuckLake enables this.

**Independent Test**: Run two duckdblayer instances, have both insert to same table concurrently, verify no data loss.

**Acceptance Scenarios**:

1. **Given** two duckdblayer instances sharing same DuckLake catalog, **When** both insert concurrently, **Then** all rows are persisted
2. **Given** concurrent writes, **When** I query total count, **Then** it matches sum of both writers' inserts
3. **Given** write conflicts, **When** they occur, **Then** one succeeds and other gets clear error (not corruption)

---

### Edge Cases

- What happens when DuckLake catalog database is unavailable? → Clear error, no data corruption
- What happens with unsupported Postgres SQL (e.g., stored procedures)? → Clear error message listing unsupported feature
- What happens when S3 is unreachable? → Graceful degradation if local cache available, clear error otherwise
- What happens with very large result sets? → Streaming results, configurable limits

## Requirements

### Functional Requirements

- **FR-001**: System MUST accept connections on configurable TCP port using Postgres wire protocol v3
- **FR-002**: System MUST authenticate users via password (md5 initially, SCRAM-SHA-256 later)
- **FR-003**: System MUST execute SQL queries via DuckDB engine
- **FR-004**: System MUST store all table data as Parquet files
- **FR-005**: System MUST use DuckLake for metadata catalog and multi-writer coordination
- **FR-006**: System MUST support transactions (BEGIN, COMMIT, ROLLBACK)
- **FR-007**: System MUST return Postgres-compatible error codes for failures
- **FR-008**: System MUST provide `information_schema` views for tool compatibility
- **FR-009**: System MUST support local filesystem and S3 storage backends
- **FR-010**: System MUST provide CLI for server management (`duckdblayer serve`, `duckdblayer migrate`)

### Key Entities

- **Connection**: Client connection state (authenticated user, current database, transaction state)
- **Database**: DuckLake-managed database with schema, tables, snapshots
- **Table**: Logical table backed by Parquet files, managed by DuckLake
- **Query**: Incoming SQL query from client, executed by DuckDB

## Success Criteria

### Measurable Outcomes

- **SC-001**: `psql` can connect and run basic CRUD operations within first milestone
- **SC-002**: At least 2 Postgres drivers (pgx, psycopg2) work without modification
- **SC-003**: Storage costs are <20% of equivalent Postgres RDS deployment (measured in benchmarks)
- **SC-004**: Query latency for simple SELECTs is within 2x of native Postgres (acceptable trade-off)
- **SC-005**: System handles 100+ concurrent connections without degradation
- **SC-006**: Migration tool successfully migrates 1GB test database with data integrity verified
