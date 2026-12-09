# Data Model: Admin Web UI

**Feature**: 002-admin-webui
**Date**: 2025-12-16

## Overview

The admin UI is read-only and doesn't introduce persistent data models. All entities are view models populated from existing system state.

## View Models

### ServerStatus

Represents the server dashboard data.

```go
type ServerStatus struct {
    // Server info
    Uptime          time.Duration
    UptimeFormatted string // "2h 34m"
    StartTime       time.Time

    // Connection metrics (from metrics.GlobalMetrics)
    ActiveConnections int64
    TotalConnections  int64

    // Query metrics
    TotalQueries    int64
    AvgLatencyMs    int64

    // Storage info (from config)
    StorageType     string // "local" or "s3"
    StoragePath     string // Local path or S3 bucket
    CatalogType     string // "sqlite" or "postgres"

    // Cache status
    CacheEnabled    bool
    CacheMaxMemory  string

    // Version info (from engine)
    DuckDBVersion   string
    DuckLakeVersion string
    Platform        string
}
```

**Source**: Aggregated from `metrics.GlobalMetrics`, `config.Config`, `engine.VersionInfo`

---

### TableInfo

Represents a database table in the list view.

```go
type TableInfo struct {
    Schema      string
    Name        string
    RowCount    int64  // Approximate, from catalog
    ColumnCount int
}
```

**Source**: Query `information_schema.tables` via engine

---

### ColumnInfo

Represents a table column in the detail view.

```go
type ColumnInfo struct {
    Name         string
    DataType     string
    IsNullable   bool
    DefaultValue *string // nil if no default
    OrdinalPos   int
}
```

**Source**: Query `information_schema.columns` via engine

---

### TableDetail

Full table schema for detail view.

```go
type TableDetail struct {
    Schema      string
    Name        string
    Columns     []ColumnInfo
    RowCount    int64
    SampleRows  [][]interface{} // First 5 rows preview
}
```

**Source**: Combined from `information_schema.columns` and `SELECT * FROM table LIMIT 5`

---

### QueryRequest

Input for query execution.

```go
type QueryRequest struct {
    SQL   string
    Limit int // Default 1000, max configurable
}
```

**Validation Rules**:
- SQL must pass read-only check (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH)
- Limit must be between 1 and MaxResultRows (default 10000)

---

### QueryResult

Output from query execution.

```go
type QueryResult struct {
    Columns       []string
    Rows          [][]interface{}
    RowCount      int
    TruncatedAt   int  // 0 if not truncated
    ExecutionTime time.Duration
    Error         string // Empty if success
}
```

**Business Rules**:
- If RowCount > Limit, set TruncatedAt = Limit
- ExecutionTime measured from query start to results received
- Error populated with user-friendly message on failure

---

### ConfigView

Sanitized configuration for display.

```go
type ConfigView struct {
    Server      ServerConfigView
    Auth        AuthConfigView
    Storage     StorageConfigView
    Catalog     CatalogConfigView
    Cache       CacheConfigView
    DuckDB      DuckDBConfigView
    Maintenance MaintenanceConfigView
}

type ServerConfigView struct {
    Port           int
    Host           string
    MaxConnections int
    QueryTimeout   string
    MaxResultRows  int
}

type AuthConfigView struct {
    Method    string
    UsersFile string
}

type StorageConfigView struct {
    Type     string
    Path     string
    S3Bucket string // Masked if applicable
}

type CatalogConfigView struct {
    Type             string
    Path             string
    ConnectionString string // Password masked
}

type CacheConfigView struct {
    Enabled   bool
    MaxMemory string
    Path      string
}

type DuckDBConfigView struct {
    Threads     int
    MemoryLimit string
}

type MaintenanceConfigView struct {
    Enabled            bool
    CheckpointInterval string
}
```

**Masking Rules**:
- `CatalogConfigView.ConnectionString`: Replace password with `****`
- AWS credentials: Never displayed
- S3 secret keys: Never displayed

---

### Session

User session for authentication.

```go
type Session struct {
    ID        string
    Username  string
    CreatedAt time.Time
    LastSeen  time.Time
}
```

**Lifecycle**:
- Created on successful login
- Updated (LastSeen) on each authenticated request
- Deleted after 30 minutes of inactivity
- Deleted on explicit logout

**Validation Rules**:
- ID: 32 bytes, base64-encoded (cryptographically random)
- Username: Must exist in users.yaml
- LastSeen: Must be within 30 minutes of current time

---

### LoginRequest

Input for authentication.

```go
type LoginRequest struct {
    Username string
    Password string
}
```

**Validation Rules**:
- Username: Required, non-empty
- Password: Required, non-empty
- Rate limiting: 5 failed attempts per IP per minute (future enhancement)

---

## State Transitions

### Session State Machine

```
[No Session] --login success--> [Active Session]
[Active Session] --request--> [Active Session] (update LastSeen)
[Active Session] --timeout (30min)--> [Expired] --> [No Session]
[Active Session] --logout--> [No Session]
```

---

## Data Flow

### Dashboard Request

```
1. HTTP GET /admin/
2. Middleware: Validate session cookie
3. Handler: Collect ServerStatus
   - Read metrics.GlobalMetrics.GetStats()
   - Read cached config
   - Query engine for version info
4. Render: Execute dashboard.html template
```

### Query Execution

```
1. HTTP POST /admin/query
2. Middleware: Validate session cookie
3. Handler:
   a. Parse QueryRequest from form
   b. Validate: IsReadOnlyQuery(SQL)
   c. If invalid: Return QueryResult with Error
   d. Execute: engine.Query(SQL)
   e. Format: Build QueryResult with rows
   f. Truncate: If rows > Limit
4. Render: Execute query.html template
```

---

## Entity Relationships

```
                    ┌─────────────┐
                    │   Session   │
                    └──────┬──────┘
                           │ authenticates
                           ▼
┌───────────────────────────────────────────────────┐
│                  Admin UI Views                    │
├───────────────┬───────────────┬───────────────────┤
│ ServerStatus  │  TableInfo[]  │   ConfigView      │
│ (dashboard)   │  (tables)     │   (config)        │
└───────────────┴───────────────┴───────────────────┘
                           │
              reads from   │
                           ▼
┌───────────────────────────────────────────────────┐
│              Existing System State                 │
├───────────────┬───────────────┬───────────────────┤
│ metrics.      │ engine.       │ config.           │
│ GlobalMetrics │ Engine        │ Config            │
└───────────────┴───────────────┴───────────────────┘
```
