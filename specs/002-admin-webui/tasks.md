# Tasks: Admin Web UI

**Input**: Design documents from `/specs/002-admin-webui/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Not explicitly requested in specification. Tests omitted.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Project type**: Single Go project - adding `internal/admin/` package
- **Templates**: Embedded via `embed.FS` in `internal/admin/templates/`
- **Static assets**: Embedded via `embed.FS` in `internal/admin/static/`

---

## Phase 1: Setup

**Purpose**: Create package structure and configuration foundation

- [ ] T001 Create admin package directory structure at internal/admin/
- [ ] T002 [P] Add AdminConfig struct to internal/config/config.go (enabled, port, session_timeout, secure_cookies fields)
- [ ] T003 [P] Add admin config validation in internal/config/config.go (port required when enabled)
- [ ] T004 [P] Create internal/admin/static/styles.css with base CSS (flexbox layout, table styles, form styles)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T005 Create Session struct and SessionStore with in-memory map in internal/admin/session.go
- [ ] T006 Implement generateSecureID() using crypto/rand in internal/admin/session.go
- [ ] T007 Implement SessionStore.Create(), Get(), Delete(), Cleanup() methods in internal/admin/session.go
- [ ] T008 Create AdminServer struct with http.ServeMux router in internal/admin/server.go
- [ ] T009 [P] Implement authentication middleware (requireAuth) in internal/admin/server.go
- [ ] T010 [P] Create base layout template with navigation in internal/admin/templates/layout.html
- [ ] T011 [P] Create login page template in internal/admin/templates/login.html
- [ ] T012 Implement GET /admin/login handler (render login form) in internal/admin/handlers.go
- [ ] T013 Implement POST /admin/login handler (validate credentials, create session, redirect) in internal/admin/handlers.go
- [ ] T014 Implement POST /admin/logout handler (destroy session, redirect) in internal/admin/handlers.go
- [ ] T015 Setup template embedding with embed.FS in internal/admin/server.go
- [ ] T016 Setup static file serving for /admin/static/ in internal/admin/server.go
- [ ] T017 Implement AdminServer.ListenAndServe() and Shutdown() methods in internal/admin/server.go
- [ ] T018 Integrate admin server startup in cmd/duckdblayer/serve.go (start when config.Admin.Enabled)

**Checkpoint**: Foundation ready - user story implementation can now begin

---

## Phase 3: User Story 1 - View Server Status Dashboard (Priority: P1) 🎯 MVP

**Goal**: Display at-a-glance server status showing uptime, connections, storage, and cache status

**Independent Test**: Start server with admin enabled, navigate to /admin/, verify dashboard displays uptime, connection count, storage type, and cache status

### Implementation for User Story 1

- [ ] T019 [P] [US1] Create ServerStatus view model struct in internal/admin/models.go
- [ ] T020 [P] [US1] Create dashboard template in internal/admin/templates/dashboard.html
- [ ] T021 [US1] Implement collectServerStatus() function to aggregate metrics, config, and version info in internal/admin/handlers.go
- [ ] T022 [US1] Implement formatUptime() helper for human-readable duration in internal/admin/handlers.go
- [ ] T023 [US1] Implement GET /admin/ dashboard handler in internal/admin/handlers.go
- [ ] T024 [US1] Register dashboard route with auth middleware in internal/admin/server.go

**Checkpoint**: User Story 1 complete - dashboard is fully functional and testable independently

---

## Phase 4: User Story 2 - Browse Tables and Schemas (Priority: P2)

**Goal**: List all database tables and view column definitions without running SQL

**Independent Test**: Create test tables via psql, navigate to /admin/tables, verify tables appear with correct column information

### Implementation for User Story 2

- [ ] T025 [P] [US2] Create TableInfo and ColumnInfo view model structs in internal/admin/models.go
- [ ] T026 [P] [US2] Create TableDetail view model struct in internal/admin/models.go
- [ ] T027 [P] [US2] Create tables list template in internal/admin/templates/tables.html
- [ ] T028 [P] [US2] Create table detail template in internal/admin/templates/table.html
- [ ] T029 [US2] Implement fetchTableList() using information_schema.tables query in internal/admin/handlers.go
- [ ] T030 [US2] Implement fetchTableDetail() using information_schema.columns query in internal/admin/handlers.go
- [ ] T031 [US2] Implement fetchSampleRows() for table preview (LIMIT 5) in internal/admin/handlers.go
- [ ] T032 [US2] Implement GET /admin/tables handler (list all tables) in internal/admin/handlers.go
- [ ] T033 [US2] Implement GET /admin/tables/{schema}/{name} handler (table detail) in internal/admin/handlers.go
- [ ] T034 [US2] Register table routes with auth middleware in internal/admin/server.go

**Checkpoint**: User Stories 1 AND 2 complete - both work independently

---

## Phase 5: User Story 3 - Execute SQL Queries (Priority: P3)

**Goal**: Execute read-only SQL queries through web interface with tabular results

**Independent Test**: Navigate to /admin/query, enter SELECT query, verify results display in table format; try INSERT query, verify rejection

### Implementation for User Story 3

- [ ] T035 [P] [US3] Create QueryRequest and QueryResult view model structs in internal/admin/models.go
- [ ] T036 [P] [US3] Create query page template with textarea and results table in internal/admin/templates/query.html
- [ ] T037 [US3] Implement IsReadOnlyQuery() validation function in internal/admin/query.go
- [ ] T038 [US3] Implement executeQuery() with result limiting and timing in internal/admin/handlers.go
- [ ] T039 [US3] Implement GET /admin/query handler (empty query form) in internal/admin/handlers.go
- [ ] T040 [US3] Implement POST /admin/query handler (validate, execute, display results) in internal/admin/handlers.go
- [ ] T041 [US3] Add error display for rejected queries in internal/admin/templates/query.html
- [ ] T042 [US3] Register query routes with auth middleware in internal/admin/server.go

**Checkpoint**: User Stories 1, 2, AND 3 complete - all work independently

---

## Phase 6: User Story 4 - View Configuration (Priority: P4)

**Goal**: Display current server configuration with sensitive values masked

**Independent Test**: Navigate to /admin/config, verify settings display matches config.yaml, verify passwords show as ****

### Implementation for User Story 4

- [ ] T043 [P] [US4] Create ConfigView and sub-structs in internal/admin/models.go
- [ ] T044 [P] [US4] Create config display template in internal/admin/templates/config.html
- [ ] T045 [US4] Implement maskPassword() helper function in internal/admin/handlers.go
- [ ] T046 [US4] Implement buildConfigView() to create sanitized config view in internal/admin/handlers.go
- [ ] T047 [US4] Implement GET /admin/config handler in internal/admin/handlers.go
- [ ] T048 [US4] Register config route with auth middleware in internal/admin/server.go

**Checkpoint**: All user stories complete - full admin UI functionality available

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories

- [ ] T049 [P] Add error page template for 404/500 errors in internal/admin/templates/error.html
- [ ] T050 [P] Implement error handler middleware in internal/admin/server.go
- [ ] T051 Add session cleanup goroutine (remove expired sessions) in internal/admin/session.go
- [ ] T052 Add logging for authentication attempts in internal/admin/handlers.go
- [ ] T053 Add logging for rejected query attempts in internal/admin/handlers.go
- [ ] T054 Update config.example.yaml with admin section documentation
- [ ] T055 Run quickstart.md validation (manual test of full workflow)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3-6)**: All depend on Foundational phase completion
  - User stories can proceed in priority order (P1 → P2 → P3 → P4)
  - Or in parallel if multiple developers available
- **Polish (Phase 7)**: Depends on all user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 2 (P2)**: Can start after Foundational (Phase 2) - Independent of US1
- **User Story 3 (P3)**: Can start after Foundational (Phase 2) - Independent of US1/US2
- **User Story 4 (P4)**: Can start after Foundational (Phase 2) - Independent of US1/US2/US3

### Within Each User Story

- Models before handlers
- Templates can be created in parallel with models
- Handlers depend on models and templates
- Route registration last

### Parallel Opportunities

- T002, T003, T004 (Setup phase - different files)
- T009, T010, T011 (Foundational - different files)
- T019, T020 (US1 - model and template)
- T025, T026, T027, T028 (US2 - models and templates)
- T035, T036 (US3 - model and template)
- T043, T044 (US4 - model and template)
- T049, T050 (Polish - different files)

---

## Parallel Example: User Story 2

```bash
# Launch all models and templates for User Story 2 together:
Task: "Create TableInfo and ColumnInfo view model structs in internal/admin/models.go"
Task: "Create TableDetail view model struct in internal/admin/models.go"
Task: "Create tables list template in internal/admin/templates/tables.html"
Task: "Create table detail template in internal/admin/templates/table.html"

# Then sequentially:
Task: "Implement fetchTableList() using information_schema.tables query"
Task: "Implement fetchTableDetail() using information_schema.columns query"
# ...
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (4 tasks)
2. Complete Phase 2: Foundational (14 tasks)
3. Complete Phase 3: User Story 1 (6 tasks)
4. **STOP and VALIDATE**: Test dashboard independently
5. Deploy/demo if ready - admin can view server status

### Incremental Delivery

1. Setup + Foundational → Foundation ready (18 tasks)
2. Add User Story 1 → Test independently → Deploy/Demo (**MVP!**)
3. Add User Story 2 → Test independently → Deploy/Demo (table browsing)
4. Add User Story 3 → Test independently → Deploy/Demo (query execution)
5. Add User Story 4 → Test independently → Deploy/Demo (config viewing)
6. Polish phase → Final cleanup

### Suggested MVP Scope

**Minimum viable admin UI**: Setup + Foundational + User Story 1 = **24 tasks**

This delivers:
- Working login/logout
- Dashboard with server status
- Session management

---

## Notes

- All templates use Go's html/template (auto-escaping enabled)
- Static assets embedded via embed.FS for single-binary deployment
- Session store is in-memory (acceptable for admin-only use case)
- Query validation uses prefix-based approach (simple, secure)
- No external dependencies - Go standard library only
