# Implementation Plan: Admin Web UI

**Branch**: `002-admin-webui` | **Date**: 2025-12-16 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/002-admin-webui/spec.md`

## Summary

Add a simple admin web UI to DuckDBLayer that provides server status dashboard, table/schema browsing, read-only SQL query execution, and configuration viewing. The UI will be built using Go's standard library with embedded static assets, sharing the main server's authentication system and running on an optional HTTP port.

## Technical Context

**Language/Version**: Go 1.25+ (CGO enabled for DuckDB)
**Primary Dependencies**: Standard library (net/http, html/template, embed), existing internal packages (engine, config, metrics)
**Storage**: N/A (reads from existing engine and config)
**Testing**: Go test with httptest for HTTP handlers
**Target Platform**: Linux server (same as main DuckDBLayer)
**Project Type**: Single project - new internal/admin package
**Performance Goals**: Dashboard <2s, Tables <3s, Query results <5s (per spec SC-001/002/003)
**Constraints**: Disabled by default (opt-in via config), read-only queries only, 30min session timeout
**Scale/Scope**: Admin-only access (low traffic, single concurrent admin assumed)

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Parquet-Native Storage | ✅ N/A | Admin UI reads data, doesn't affect storage format |
| II. Data Durability | ✅ N/A | Read-only queries, no write operations in admin UI |
| III. Cost Efficiency | ✅ PASS | Zero additional dependencies, uses Go stdlib; minimal operational overhead |
| IV. CLI-First Interface | ✅ COMPATIBLE | Admin UI supplements CLI, doesn't replace it; disabled by default |
| V. Migration Safety | ✅ N/A | Admin UI is independent of migration tooling |
| VI. Postgres Wire Compatibility | ✅ N/A | Admin UI uses HTTP, doesn't affect pgwire |

**Gate Result**: PASS - All principles satisfied or not applicable.

## Project Structure

### Documentation (this feature)

```text
specs/002-admin-webui/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output (HTTP API contracts)
└── tasks.md             # Phase 2 output (/speckit.tasks command)
```

### Source Code (repository root)

```text
internal/
├── admin/                 # NEW: Admin web UI package
│   ├── server.go          # HTTP server, router, middleware
│   ├── handlers.go        # HTTP handlers (dashboard, tables, query, config)
│   ├── session.go         # Cookie-based session management
│   ├── query.go           # Query validation (read-only enforcement)
│   └── templates/         # Go templates (embedded)
│       ├── layout.html    # Base layout with navigation
│       ├── dashboard.html # Server status dashboard
│       ├── tables.html    # Table list view
│       ├── table.html     # Single table schema view
│       ├── query.html     # Query editor + results
│       ├── config.html    # Configuration viewer
│       └── login.html     # Login form
├── config/
│   └── config.go          # MODIFY: Add AdminConfig struct
└── ... (existing packages unchanged)

cmd/duckdblayer/
└── serve.go               # MODIFY: Start admin server when enabled

tests/
└── integration/
    └── admin_test.go      # NEW: Admin UI integration tests
```

**Structure Decision**: Single internal package (`internal/admin`) follows existing patterns. Templates embedded via Go's `embed` package for single-binary deployment.

## Complexity Tracking

> No constitution violations requiring justification. Design uses minimal dependencies and follows existing patterns.

## Design Decisions

### Authentication Integration

Reuse existing `users.yaml` credentials and authentication logic. The admin UI will:
1. Present a login form at `/admin/login`
2. Validate credentials against `config.UsersConfig`
3. Create a session cookie (HTTP-only, secure in production)
4. Session expires after 30 minutes of inactivity

### Query Validation

Read-only enforcement implemented via SQL parsing:
1. Normalize query (lowercase, trim)
2. Check if query starts with allowed prefixes: `SELECT`, `SHOW`, `DESCRIBE`, `EXPLAIN`
3. Reject all other queries with clear error message
4. Log rejected query attempts for security auditing

### Configuration Security

Sensitive fields masked in config view:
- Passwords → `****`
- AWS credentials → `****`
- Connection strings → mask password portion only

### HTTP Port Strategy

- New config field: `admin.enabled` (default: false)
- New config field: `admin.port` (required when enabled)
- Admin server starts alongside pgwire server if enabled
- Separate goroutine with graceful shutdown

## Implementation Phases

### Phase 0: Research
- Go html/template best practices
- Session cookie security patterns
- SQL read-only validation approaches

### Phase 1: Design
- Data model for view structs
- HTTP API contracts
- Template structure

### Phase 2: Implementation (via /speckit.tasks)
- Core HTTP server + router
- Authentication + sessions
- Dashboard handler
- Tables browser
- Query executor
- Config viewer
- Static assets + styling
