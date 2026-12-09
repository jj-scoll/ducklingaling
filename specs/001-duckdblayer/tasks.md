# Tasks: DuckDB Layer

**Input**: Design documents from `/specs/001-duckdblayer/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cli.md, quickstart.md

**Tests**: Integration tests will be added after Phase 4 (MVP validation). Unit tests co-located with code.

**Organization**: Tasks grouped by user story to enable independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story (US1, US2, US3, US4, US5)
- Exact file paths included in descriptions

## Path Conventions (from plan.md)

```
cmd/duckdblayer/         # CLI entry point
internal/pgwire/         # Postgres wire protocol
internal/engine/         # DuckDB + DuckLake
internal/storage/        # Storage backends
internal/migrate/        # Migration tooling
internal/config/         # Configuration
tests/integration/       # Integration tests
tests/fixtures/          # Test data
```

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization, Go module setup, basic CLI structure

- [x] T001 Create Go module with `go mod init github.com/jj-scoll/ducklingaling`
- [x] T002 Create project directory structure per plan.md
- [x] T003 [P] Create Makefile with build, test, lint targets
- [x] T004 [P] Add .gitignore for Go project (binaries, vendor, .env)
- [x] T005 Add core dependencies to go.mod: pgx/v5, duckdb-go/v2, cobra, viper, yaml.v3

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that ALL user stories depend on

**CRITICAL**: No user story work can begin until this phase is complete

### Configuration System

- [x] T006 Implement Config struct with YAML parsing in internal/config/config.go
- [x] T007 [P] Implement environment variable overrides in internal/config/env.go
- [x] T008 [P] Create default config.yaml template in configs/config.example.yaml

### CLI Framework

- [x] T009 Setup Cobra CLI root command in cmd/duckdblayer/main.go
- [x] T010 [P] Implement `version` subcommand in cmd/duckdblayer/version.go
- [x] T011 [P] Implement `config show` subcommand in cmd/duckdblayer/config.go
- [x] T012 Implement `serve` subcommand skeleton in cmd/duckdblayer/serve.go

### DuckDB Engine Core

- [x] T013 Initialize DuckDB connection pool in internal/engine/engine.go
- [x] T014 Load DuckLake extension and configure in internal/engine/ducklake.go
- [x] T015 [P] Implement basic query execution wrapper in internal/engine/query.go

### Storage Abstraction

- [x] T016 Define StorageBackend interface in internal/storage/storage.go
- [x] T017 [P] Implement LocalStorage backend in internal/storage/local.go

### Basic Authentication

- [x] T018 Define Authenticator interface in internal/pgwire/auth.go
- [x] T019 [P] Implement cleartext password authenticator in internal/pgwire/auth_cleartext.go
- [x] T020 [P] Implement user config loader (users.yaml) in internal/config/users.go

**Checkpoint**: Foundation ready - user story implementation can begin

---

## Phase 3: User Story 1 - Connect with psql and Run Queries (Priority: P1) MVP

**Goal**: Connect with psql, run basic CRUD, transactions work

**Independent Test**: `psql -h localhost -p 5432 -U admin -d main` connects, `SELECT 1;` returns 1

### pgwire Protocol Implementation

- [x] T021 [US1] Create TCP server with connection accept loop in internal/pgwire/server.go
- [x] T022 [US1] Implement pgproto3 Backend wrapper in internal/pgwire/conn.go
- [x] T023 [US1] Handle Startup message and authentication flow in internal/pgwire/startup.go
- [x] T024 [P] [US1] Define Postgres error codes in internal/pgwire/errors.go
- [x] T025 [P] [US1] Define connection state machine (TxState) in internal/pgwire/state.go

### Simple Query Protocol

- [x] T026 [US1] Implement Query message handler (simple query) in internal/pgwire/messages.go
- [x] T027 [US1] Implement RowDescription message builder in internal/pgwire/messages.go
- [x] T028 [US1] Implement DataRow message builder in internal/pgwire/messages.go
- [x] T029 [US1] Implement CommandComplete message builder in internal/pgwire/messages.go
- [x] T030 [US1] Implement ReadyForQuery message builder in internal/pgwire/messages.go

### Type Mapping (Core Types)

- [x] T031 [P] [US1] Create type registry with OID mappings in internal/pgwire/types.go
- [x] T032 [US1] Implement INTEGER/BIGINT/SMALLINT encoding in internal/pgwire/types.go
- [x] T033 [P] [US1] Implement TEXT/VARCHAR encoding in internal/pgwire/types.go
- [x] T034 [P] [US1] Implement BOOLEAN encoding in internal/pgwire/types.go
- [x] T035 [P] [US1] Implement FLOAT/DOUBLE encoding in internal/pgwire/types.go
- [x] T036 [P] [US1] Implement TIMESTAMP encoding in internal/pgwire/types.go

### Transaction Support

- [x] T037 [US1] Handle BEGIN command in internal/pgwire/messages.go
- [x] T038 [US1] Handle COMMIT command in internal/pgwire/messages.go
- [x] T039 [US1] Handle ROLLBACK command in internal/pgwire/messages.go
- [x] T040 [US1] Track transaction state per connection in internal/pgwire/conn.go

### Server Lifecycle

- [x] T041 [US1] Implement graceful shutdown with context cancellation in internal/pgwire/server.go
- [x] T042 [US1] Wire up serve command to start pgwire server in cmd/duckdblayer/serve.go

**Checkpoint**: User Story 1 complete - psql connects, basic SQL works, transactions work

---

## Phase 4: User Story 2 - Data Persists as Parquet Files (Priority: P1) MVP

**Goal**: All data stored as Parquet via DuckLake, verifiable with standalone DuckDB

**Independent Test**: Insert via duckdblayer, query Parquet files with `duckdb` CLI

### DuckLake Integration

- [x] T043 [US2] Implement DuckLake ATTACH with DATA_PATH in internal/engine/ducklake.go
- [x] T044 [US2] Create database initialization (first-run setup) in internal/engine/init.go
- [x] T045 [US2] Route DDL (CREATE TABLE) through DuckLake schema in internal/engine/engine.go
- [x] T046 [US2] Route DML (INSERT/UPDATE/DELETE) through DuckLake in internal/engine/engine.go

### Snapshot Tracking

- [x] T047 [US2] Query current snapshot ID from DuckLake in internal/engine/snapshot.go
- [x] T048 [US2] Track snapshot changes for cache invalidation in internal/engine/snapshot.go

### Temp Table Cache (Read Path)

- [x] T049 [US2] Implement Cache struct with table tracking in internal/engine/cache.go
- [x] T050 [US2] Implement cache lookup (Get) in internal/engine/cache.go
- [x] T051 [US2] Implement cache population from Parquet in internal/engine/cache.go
- [x] T052 [US2] Implement cache invalidation on snapshot change in internal/engine/cache.go
- [x] T053 [P] [US2] Implement LRU eviction for memory pressure in internal/engine/cache.go

### Write Path (Durability)

- [x] T054 [US2] Ensure writes go to DuckLake before acknowledgment in internal/engine/engine.go
- [x] T055 [US2] Add write confirmation logging in internal/engine/engine.go

**Checkpoint**: User Story 2 complete - data persists as Parquet, cache accelerates reads

---

## Phase 5: User Story 3 - Connect with Application Drivers (Priority: P2)

**Goal**: Go pgx and Python psycopg2 work with prepared statements

**Independent Test**: Go program using pgx connects and runs parameterized queries

### Extended Query Protocol

- [x] T056 [US3] Implement Parse message handler in internal/pgwire/extended.go
- [x] T057 [US3] Implement Bind message handler in internal/pgwire/extended.go
- [x] T058 [US3] Implement Describe message handler in internal/pgwire/extended.go
- [x] T059 [US3] Implement Execute message handler in internal/pgwire/extended.go
- [x] T060 [US3] Implement Sync message handler in internal/pgwire/extended.go
- [x] T061 [US3] Implement Close message handler in internal/pgwire/extended.go

### Prepared Statement Management

- [x] T062 [US3] Store PreparedStatement per connection in internal/pgwire/conn.go
- [x] T063 [US3] Store Portal per connection in internal/pgwire/conn.go
- [x] T064 [US3] Implement parameter binding (positional $1, $2) in internal/pgwire/extended.go

### Extended Type Support

- [x] T065 [P] [US3] Add NUMERIC/DECIMAL encoding in internal/pgwire/types.go
- [x] T066 [P] [US3] Add DATE encoding in internal/pgwire/types.go
- [x] T067 [P] [US3] Add TIME encoding in internal/pgwire/types.go
- [x] T068 [P] [US3] Add BYTEA encoding in internal/pgwire/types.go
- [x] T069 [P] [US3] Add JSON encoding in internal/pgwire/types.go
- [x] T070 [P] [US3] Add UUID encoding in internal/pgwire/types.go

### Information Schema

- [x] T071 [US3] Implement information_schema.tables view in internal/engine/schema.go
- [x] T072 [US3] Implement information_schema.columns view in internal/engine/schema.go

**Checkpoint**: User Story 3 complete - pgx and psycopg2 work with extended protocol

---

## Phase 6: User Story 4 - Migrate Data from Postgres (Priority: P2)

**Goal**: Migrate existing Postgres database with validation

**Independent Test**: Migrate from Postgres, verify row counts and checksums match

### Migration Infrastructure

- [x] T073 [US4] Create PostgresSource connector in internal/migrate/postgres.go
- [x] T074 [US4] Implement schema introspection (tables, columns, types) in internal/migrate/postgres.go
- [x] T075 [US4] Implement batched row reading in internal/migrate/postgres.go

### Migration Orchestration

- [x] T076 [US4] Implement migration state tracking (resumable) in internal/migrate/state.go
- [x] T077 [US4] Implement table-by-table migration loop in internal/migrate/migrate.go
- [x] T078 [US4] Implement DDL translation (Postgres → DuckDB) in internal/migrate/ddl.go
- [x] T079 [US4] Implement progress reporting (rows migrated) in internal/migrate/migrate.go

### Validation

- [x] T080 [US4] Implement row count validation in internal/migrate/validate.go
- [x] T081 [US4] Implement checksum validation in internal/migrate/validate.go
- [x] T082 [US4] Implement `duckdblayer migrate` CLI command in cmd/duckdblayer/migrate.go
- [x] T083 [P] [US4] Implement `duckdblayer validate` CLI command in cmd/duckdblayer/validate.go

**Checkpoint**: User Story 4 complete - can migrate from Postgres with verification

---

## Phase 7: User Story 5 - Multiple Writers Concurrently (Priority: P3)

**Goal**: Multiple duckdblayer instances share DuckLake without corruption

**Independent Test**: Two instances insert concurrently, all rows present

### Multi-Writer Coordination

- [x] T084 [US5] Configure DuckLake with Postgres catalog backend in internal/engine/ducklake.go
- [x] T085 [US5] Test concurrent write handling in internal/engine/engine.go
- [x] T086 [US5] Implement conflict detection and clear error messaging in internal/engine/engine.go

### S3 Storage Backend

- [x] T087 [P] [US5] Implement S3Storage backend in internal/storage/s3.go
- [x] T088 [US5] Configure DuckDB httpfs/S3 credentials in internal/engine/engine.go
- [x] T089 [US5] Test S3 + Postgres catalog configuration in internal/engine/ducklake.go

### Connection Limits

- [x] T090 [US5] Implement max_connections limit in internal/pgwire/server.go
- [x] T091 [US5] Implement query timeout enforcement in internal/pgwire/conn.go

**Checkpoint**: User Story 5 complete - multi-instance deployment works

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Hardening, observability, security

### Security (MD5 Auth)

- [x] T092 [P] Implement MD5 password authenticator in internal/pgwire/auth_md5.go
- [x] T093 Log authentication failures with source IP in internal/pgwire/auth.go

### Observability

- [x] T094 [P] Add structured logging throughout (slog) in internal/
- [x] T095 [P] Add connection metrics (active, total) in internal/pgwire/server.go
- [x] T096 [P] Add query latency metrics in internal/pgwire/conn.go

### Error Handling

- [x] T097 Map DuckDB errors to Postgres error codes in internal/pgwire/errors.go
- [x] T098 Return clear errors for unsupported Postgres features in internal/pgwire/messages.go

### Documentation

- [x] T099 [P] Validate quickstart.md instructions work end-to-end
- [x] T100 [P] Document known Postgres incompatibilities in docs/compatibility.md

---

## Dependencies & Execution Order

### Phase Dependencies

```
Phase 1: Setup ─────────────────────────────────────────────┐
                                                            │
Phase 2: Foundational (BLOCKS all user stories) ◄───────────┘
         │
         ├─► Phase 3: US1 (psql connection) ────┬─► Phase 5: US3 (drivers)
         │                                      │
         └─► Phase 4: US2 (Parquet storage) ────┴─► Phase 6: US4 (migration)
                                                │
                                                └─► Phase 7: US5 (multi-writer)
                                                            │
Phase 8: Polish ◄───────────────────────────────────────────┘
```

### User Story Dependencies

| Story | Depends On | Parallel With |
|-------|------------|---------------|
| US1 (psql) | Phase 2 only | US2 |
| US2 (Parquet) | Phase 2 only | US1 |
| US3 (drivers) | US1 (pgwire foundation) | US4, US5 |
| US4 (migrate) | US2 (storage works) | US3, US5 |
| US5 (multi-writer) | US2 (DuckLake works) | US3, US4 |

### Within Each User Story

1. Core infrastructure first
2. Protocol/storage implementation
3. Integration and wiring
4. Validation and testing

### Parallel Opportunities

**Phase 1 (all parallel):**
```
T003 Makefile  |  T004 .gitignore
```

**Phase 2:**
```
T007 env.go  |  T008 config.yaml  |  T010 version.go  |  T011 config.go
T015 query.go  |  T017 local.go  |  T019 auth_cleartext.go  |  T020 users.go
```

**Phase 3 (US1) - Types parallel:**
```
T031 type registry  |  T033 TEXT  |  T034 BOOLEAN  |  T035 FLOAT  |  T036 TIMESTAMP
```

**Phase 5 (US3) - Extended types parallel:**
```
T065 NUMERIC  |  T066 DATE  |  T067 TIME  |  T068 BYTEA  |  T069 JSON  |  T070 UUID
```

---

## Implementation Strategy

### MVP First (US1 + US2)

1. **Complete Phase 1**: Setup (~1 session)
2. **Complete Phase 2**: Foundation (~2 sessions)
3. **Complete Phase 3**: US1 - psql connects (~3 sessions)
4. **Complete Phase 4**: US2 - Parquet storage (~2 sessions)
5. **VALIDATE**: Start duckdblayer, connect with psql, INSERT data, verify .parquet files

**MVP Deliverable**: Postgres-compatible server storing data as Parquet

### Incremental Delivery

| Milestone | User Stories | Value |
|-----------|--------------|-------|
| MVP | US1 + US2 | psql works, Parquet storage |
| Beta | + US3 + US4 | Drivers work, can migrate |
| Production | + US5 | Multi-writer, S3 ready |

### Parallel Team Strategy

With 2+ developers after Phase 2:

- **Dev A**: US1 (pgwire) → US3 (extended protocol)
- **Dev B**: US2 (DuckLake/cache) → US4 (migration)

---

## Task Summary

| Phase | Tasks | Parallelizable |
|-------|-------|----------------|
| Phase 1: Setup | 5 | 2 |
| Phase 2: Foundational | 15 | 7 |
| Phase 3: US1 (psql) | 22 | 7 |
| Phase 4: US2 (Parquet) | 13 | 1 |
| Phase 5: US3 (drivers) | 18 | 6 |
| Phase 6: US4 (migrate) | 11 | 1 |
| Phase 7: US5 (multi-writer) | 8 | 1 |
| Phase 8: Polish | 9 | 5 |
| **TOTAL** | **100** | **30** |

---

## Notes

- [P] tasks can run in parallel (different files, no deps)
- [USn] labels trace tasks to user stories
- Each phase has a checkpoint for validation
- Commit after each task or logical group
- US1 + US2 = MVP (stop here for initial validation)
