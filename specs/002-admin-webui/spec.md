# Feature Specification: Admin Web UI

**Feature Branch**: `002-admin-webui`
**Created**: 2025-12-16
**Status**: Draft
**Input**: User description: "I'd like to add a simple admin webui for this project. I'd like to just be go as we are already using this."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - View Server Status Dashboard (Priority: P1)

As a DuckDBLayer administrator, I want to see an at-a-glance overview of the server status so I can quickly assess system health and performance.

**Why this priority**: The dashboard is the entry point for all administrative tasks and provides immediate value by surfacing system state without requiring command-line access.

**Independent Test**: Can be fully tested by starting the server, navigating to the admin UI URL, and verifying that status information (uptime, connections, storage info) is displayed correctly.

**Acceptance Scenarios**:

1. **Given** DuckDBLayer is running, **When** I navigate to the admin UI root URL, **Then** I see a dashboard showing server uptime, active connections count, storage backend type, and cache status
2. **Given** the dashboard is displayed, **When** I refresh the page, **Then** I see updated metrics reflecting current server state
3. **Given** the server has been running for several hours, **When** I view the dashboard, **Then** uptime is displayed in human-readable format (e.g., "2h 34m")

---

### User Story 2 - Browse Tables and Schemas (Priority: P2)

As a DuckDBLayer administrator, I want to browse the list of tables and view their schema definitions so I can understand the data structure without running SQL queries.

**Why this priority**: Schema visibility is essential for database administration and enables informed decision-making for queries and maintenance tasks.

**Independent Test**: Can be tested by creating test tables via psql, then navigating to the tables section of the admin UI and verifying table names and column definitions appear correctly.

**Acceptance Scenarios**:

1. **Given** I am on the admin UI, **When** I navigate to the Tables section, **Then** I see a list of all tables in the database
2. **Given** I see the tables list, **When** I click on a table name, **Then** I see the table's column names, data types, and nullable status
3. **Given** a table has been created via psql, **When** I navigate to the Tables section, **Then** the new table appears in the list

---

### User Story 3 - Execute SQL Queries (Priority: P3)

As a DuckDBLayer administrator, I want to execute SQL queries through the web interface so I can inspect data and run administrative commands without needing a separate database client.

**Why this priority**: Query execution provides flexibility for ad-hoc administration tasks, but users already have psql access for this purpose.

**Independent Test**: Can be tested by entering a SELECT query in the query editor, executing it, and verifying results display in a tabular format.

**Acceptance Scenarios**:

1. **Given** I am on the Query page, **When** I enter a valid SELECT query and click Execute, **Then** I see query results displayed in a table format
2. **Given** I enter an invalid SQL query, **When** I click Execute, **Then** I see a clear error message describing the problem
3. **Given** I execute a query returning many rows, **When** results are displayed, **Then** results are paginated or limited to prevent browser overload

---

### User Story 4 - View Configuration (Priority: P4)

As a DuckDBLayer administrator, I want to view the current server configuration so I can verify settings without examining config files.

**Why this priority**: Configuration visibility is useful for debugging and verification but is less frequently needed than status or schema browsing.

**Independent Test**: Can be tested by comparing the displayed configuration values against the config.yaml file.

**Acceptance Scenarios**:

1. **Given** I am on the admin UI, **When** I navigate to the Configuration section, **Then** I see current server settings (port, storage type, cache settings, auth method)
2. **Given** configuration is displayed, **When** viewing sensitive fields (passwords, secrets), **Then** they are masked or hidden for security

---

### Edge Cases

- What happens when the admin UI is accessed while the server is under heavy load?
  - The UI should remain responsive; status metrics may show degraded performance indicators
- How does the system handle very long query results?
  - Results are limited to a configurable maximum (default: 1000 rows) with a message indicating truncation
- What happens if the database catalog is inaccessible?
  - Dashboard shows an error state with a clear message; basic server status is still displayed

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST serve the admin web UI on a configurable HTTP port; admin UI is disabled by default and must be explicitly enabled in configuration
- **FR-002**: System MUST display server status including uptime, active connections, and storage backend on the dashboard
- **FR-003**: System MUST list all tables in the database with their schema information
- **FR-004**: System MUST provide a query execution interface limited to read-only queries (SELECT, SHOW, DESCRIBE, EXPLAIN) that displays results in tabular format; architecture should support future extension to additional query types
- **FR-005**: System MUST display current server configuration with sensitive values masked
- **FR-006**: System MUST limit query result rows to prevent browser memory issues
- **FR-007**: System MUST handle errors gracefully and display user-friendly error messages
- **FR-008**: Admin UI MUST be built using Go's standard library (net/http, html/template) with embedded static assets
- **FR-009**: System MUST require authentication to access the admin UI using existing user credentials from users.yaml, with cookie-based sessions that expire after 30 minutes of inactivity

### Key Entities

- **ServerStatus**: Represents current server health (uptime, connection count, cache hit rate, storage info)
- **TableInfo**: Represents a database table (name, column definitions, row count estimate)
- **QueryResult**: Represents executed query output (columns, rows, execution time, row count)
- **ConfigView**: Represents displayable configuration (settings with sensitive values masked)

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Administrator can view server status within 2 seconds of page load
- **SC-002**: Table list and schema information loads within 3 seconds for databases with up to 100 tables
- **SC-003**: Query results display within 5 seconds for queries returning up to 1000 rows
- **SC-004**: Admin UI is accessible on 95% of connection attempts when server is running
- **SC-005**: All admin UI functionality works in modern web browsers (Chrome, Firefox, Safari, Edge - latest 2 versions)
- **SC-006**: Administrator can complete basic administration tasks (view status, browse tables, run query) without external documentation

## Clarifications

### Session 2025-12-16

- Q: Should query execution allow destructive operations (DROP, DELETE, TRUNCATE)? → A: Read-only queries initially (SELECT, SHOW, DESCRIBE, EXPLAIN), with architecture supporting future extension.
- Q: How should admin sessions be managed after login? → A: Cookie-based session with inactivity timeout (30 minutes).
- Q: How should the admin UI HTTP port be configured? → A: Disabled by default; must be explicitly enabled with a port in configuration.

## Assumptions

- The admin UI will run alongside the PostgreSQL wire protocol server as part of the same process
- Static assets (HTML, CSS, JavaScript) will be embedded in the Go binary using `embed` package
- The UI will be server-rendered using Go templates with minimal client-side JavaScript for interactivity
- Authentication will reuse the existing users.yaml credential store
- The admin UI is intended for administrative use, not high-traffic public access
- Modern CSS features (flexbox, grid) can be used without legacy browser support requirements
