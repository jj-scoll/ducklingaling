# HTTP API Contract: Admin Web UI

**Feature**: 002-admin-webui
**Date**: 2025-12-16

## Base URL

All admin endpoints are prefixed with `/admin`.

When enabled, the admin UI runs on a separate HTTP port (configurable).

---

## Authentication

### POST /admin/login

Authenticate user and create session.

**Request**:
- Content-Type: `application/x-www-form-urlencoded`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| username | string | Yes | Username from users.yaml |
| password | string | Yes | Password (cleartext in form, compared against hash) |

**Response (Success)**:
- Status: `303 See Other`
- Location: `/admin/`
- Set-Cookie: `admin_session=<token>; Path=/admin; HttpOnly; SameSite=Strict`

**Response (Failure)**:
- Status: `200 OK` (re-render login page with error)
- Body: HTML with error message "Invalid username or password"

---

### POST /admin/logout

Destroy session and redirect to login.

**Request**:
- Cookie: `admin_session=<token>`

**Response**:
- Status: `303 See Other`
- Location: `/admin/login`
- Set-Cookie: `admin_session=; Path=/admin; Max-Age=0`

---

## Dashboard

### GET /admin/

Display server status dashboard.

**Request**:
- Cookie: `admin_session=<token>` (required)

**Response (Authenticated)**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Dashboard HTML with ServerStatus data

**Response (Unauthenticated)**:
- Status: `303 See Other`
- Location: `/admin/login`

**Data Displayed**:
- Server uptime (human-readable)
- Active connections
- Total connections since start
- Total queries executed
- Average query latency
- Storage type and path
- Cache status
- DuckDB/DuckLake versions

---

## Tables

### GET /admin/tables

List all tables in the database.

**Request**:
- Cookie: `admin_session=<token>` (required)

**Response**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Table list HTML

**Data Displayed**:
- Table name (linked to detail view)
- Schema name
- Approximate row count
- Column count

---

### GET /admin/tables/{schema}/{name}

Display table schema details.

**Request**:
- Cookie: `admin_session=<token>` (required)
- Path parameters:
  - `schema`: Table schema (e.g., "lake", "main")
  - `name`: Table name

**Response (Found)**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Table detail HTML

**Response (Not Found)**:
- Status: `404 Not Found`
- Body: Error page "Table not found"

**Data Displayed**:
- Full table name (schema.name)
- Column details (name, type, nullable, default)
- Approximate row count
- Sample data (first 5 rows)

---

## Query

### GET /admin/query

Display query editor (empty).

**Request**:
- Cookie: `admin_session=<token>` (required)

**Response**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Query editor HTML (textarea + execute button)

---

### POST /admin/query

Execute a SQL query.

**Request**:
- Cookie: `admin_session=<token>` (required)
- Content-Type: `application/x-www-form-urlencoded`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| sql | string | Yes | SQL query to execute |

**Response (Success)**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Query page with results table

**Response (Validation Error)**:
- Status: `200 OK`
- Body: Query page with error: "Only read-only queries are allowed (SELECT, SHOW, DESCRIBE, EXPLAIN)"

**Response (Execution Error)**:
- Status: `200 OK`
- Body: Query page with error message from DuckDB

**Result Limits**:
- Maximum rows: 1000 (configurable via server.max_result_rows)
- If truncated, message displayed: "Results truncated to 1000 rows"

---

## Configuration

### GET /admin/config

Display current server configuration.

**Request**:
- Cookie: `admin_session=<token>` (required)

**Response**:
- Status: `200 OK`
- Content-Type: `text/html`
- Body: Configuration display HTML

**Data Displayed**:
- Server settings (port, host, max connections, timeouts)
- Auth method and users file path
- Storage type and path (sensitive parts masked)
- Catalog type and path (passwords masked)
- Cache settings
- DuckDB resource limits
- Maintenance configuration

**Security**:
- Passwords displayed as `****`
- AWS credentials never displayed
- Connection strings have password portion masked

---

## Static Assets

### GET /admin/static/{path}

Serve static files (CSS, images).

**Response**:
- Status: `200 OK`
- Content-Type: Appropriate MIME type
- Cache-Control: `max-age=3600` (1 hour)

---

## Error Handling

### Unauthenticated Requests

All protected endpoints redirect to login:
- Status: `303 See Other`
- Location: `/admin/login`

### Session Expired

Same as unauthenticated - redirect to login.

### Server Errors

- Status: `500 Internal Server Error`
- Body: Simple error page with message
- Sensitive details logged server-side only

---

## Cookie Specification

**Name**: `admin_session`

| Attribute | Value |
|-----------|-------|
| Path | `/admin` |
| HttpOnly | true |
| Secure | true (configurable, false for dev) |
| SameSite | Strict |
| Max-Age | 1800 (30 minutes) |

---

## Rate Limiting (Future)

Not implemented in initial version. Future enhancement:
- 5 failed login attempts per IP per minute
- 429 Too Many Requests response
