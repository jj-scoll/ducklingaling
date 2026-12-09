# Architecture Overview

This document describes the internal architecture of Ducklingaling, explaining how components interact to provide a PostgreSQL-compatible interface over Parquet storage.

## High-Level Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           PostgreSQL Clients                                 │
│                    (psql, pgx, psycopg2, JDBC, etc.)                        │
└─────────────────────────────────┬───────────────────────────────────────────┘
                                  │
                                  │ PostgreSQL Wire Protocol (TCP :5432)
                                  │
┌─────────────────────────────────▼───────────────────────────────────────────┐
│                              Ducklingaling                                     │
│                                                                              │
│  ┌──────────────────────────────────────────────────────────────────────┐  │
│  │                         pgwire (Protocol Layer)                       │  │
│  │  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐    │  │
│  │  │ server  │  │  conn   │  │  auth   │  │messages │  │  types  │    │  │
│  │  │  .go    │  │  .go    │  │  .go    │  │  .go    │  │  .go    │    │  │
│  │  └────┬────┘  └────┬────┘  └────┬────┘  └────┬────┘  └────┬────┘    │  │
│  └───────┼───────────┼───────────┼───────────┼───────────┼─────────────┘  │
│          │           │           │           │           │                 │
│  ┌───────▼───────────▼───────────▼───────────▼───────────▼─────────────┐  │
│  │                         engine (Query Engine)                         │  │
│  │  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐    │  │
│  │  │ engine  │  │ducklake │  │  cache  │  │row_lock │  │table_lock│   │  │
│  │  │  .go    │  │  .go    │  │  .go    │  │  .go    │  │  .go    │    │  │
│  │  └────┬────┘  └────┬────┘  └────┬────┘  └────┬────┘  └────┬────┘    │  │
│  └───────┼───────────┼───────────┼───────────┼───────────┼─────────────┘  │
│          │           │           │           │           │                 │
└──────────┼───────────┼───────────┼───────────┼───────────┼─────────────────┘
           │           │           │           │           │
           │           │           │           │           │
┌──────────▼───────────▼───────────▼───────────▼───────────▼─────────────────┐
│                           Storage Layer                                      │
│                                                                              │
│  ┌────────────────────────────┐     ┌────────────────────────────────────┐ │
│  │        DuckDB Engine        │     │          DuckLake Catalog          │ │
│  │   (In-memory processing)    │     │    (SQLite or PostgreSQL)          │ │
│  └─────────────┬───────────────┘     └─────────────────┬──────────────────┘ │
│                │                                       │                     │
│  ┌─────────────▼───────────────────────────────────────▼──────────────────┐ │
│  │                         Parquet Files                                   │ │
│  │                    (Local filesystem or S3)                             │ │
│  └─────────────────────────────────────────────────────────────────────────┘ │
└──────────────────────────────────────────────────────────────────────────────┘
```

## Component Details

### 1. pgwire (Protocol Layer)

The `internal/pgwire` package implements the PostgreSQL wire protocol.

#### server.go - TCP Server

```go
type Server struct {
    listener     net.Listener
    engine       *engine.Engine
    auth         Authenticator
    config       *config.Config
    connections  sync.Map        // Active connections
    metrics      *ServerMetrics  // Connection counters
}
```

**Responsibilities:**
- Accept TCP connections on configured port
- Spawn connection handlers (goroutines)
- Track active connections
- Enforce max_connections limit
- Handle graceful shutdown

#### conn.go - Connection State Machine

```go
type Conn struct {
    netConn      net.Conn
    backend      *pgproto3.Backend
    engine       *engine.Engine
    txState      TxState              // idle, inTransaction, failed
    preparedStmts map[string]*PreparedStatement
    portals      map[string]*Portal
}
```

**State Machine:**
```
                    ┌──────────────┐
                    │    idle      │◄───────────────────┐
                    └──────┬───────┘                    │
                           │ BEGIN                     │
                    ┌──────▼───────┐                   │
             ┌──────│inTransaction │──────┐            │
             │      └──────────────┘      │            │
       error │                            │ COMMIT/    │
             │                            │ ROLLBACK   │
      ┌──────▼───────┐                    │            │
      │    failed    │────────────────────┴────────────┘
      └──────────────┘  ROLLBACK
```

#### auth.go - Authentication

```go
type Authenticator interface {
    Authenticate(username, password, database string) error
}

type CleartextAuth struct { users map[string]User }
type MD5Auth struct { users map[string]User }
```

**Flow:**
1. Client sends StartupMessage
2. Server sends AuthenticationRequest
3. Client sends PasswordMessage
4. Server validates and sends AuthenticationOk or ErrorResponse

#### messages.go - Simple Query Protocol

Handles the `Query` message type for direct SQL execution:

```
Client: Query("SELECT * FROM users")
Server: RowDescription(columns...)
Server: DataRow(row1...)
Server: DataRow(row2...)
Server: CommandComplete("SELECT 2")
Server: ReadyForQuery(idle)
```

#### extended.go - Extended Query Protocol

Handles prepared statements:

```
Client: Parse(name, sql, paramTypes)
Server: ParseComplete

Client: Bind(portal, stmt, params)
Server: BindComplete

Client: Execute(portal, maxRows)
Server: DataRow(...)
Server: CommandComplete(...)

Client: Sync
Server: ReadyForQuery(...)
```

#### types.go - Type Encoding

Maps between PostgreSQL OIDs and DuckDB types:

```go
var TypeRegistry = map[uint32]TypeHandler{
    23:   IntegerHandler{},    // INT4
    25:   TextHandler{},       // TEXT
    16:   BooleanHandler{},    // BOOL
    1114: TimestampHandler{},  // TIMESTAMP
    // ...
}
```

### 2. engine (Query Engine)

The `internal/engine` package manages DuckDB and query execution.

#### engine.go - Core Engine

```go
type Engine struct {
    db          *sql.DB          // DuckDB connection pool
    catalog     *Catalog         // DuckLake catalog info
    cache       *Cache           // Query result cache
    tableLocks  *TableLockManager
    rowLocks    *RowLockManager
    config      *config.Config
}
```

**Query Execution Flow:**
1. Receive SQL from pgwire
2. Rewrite SQL (add `lake.` prefix for DuckLake routing)
3. Check cache for SELECT queries
4. Acquire locks for write operations
5. Execute via DuckDB
6. Invalidate cache on writes
7. Return results

#### ducklake.go - DuckLake Integration

```go
func LoadDuckLake(db *sql.DB) error {
    // Install and load extension
    db.Exec("INSTALL ducklake")
    db.Exec("LOAD ducklake")
}

func AttachCatalog(db *sql.DB, catalogPath, dataPath string) error {
    // Attach DuckLake catalog
    db.Exec(fmt.Sprintf(
        "ATTACH '%s' AS lake (TYPE ducklake, DATA_PATH '%s')",
        catalogPath, dataPath,
    ))
}
```

#### cache.go - Query Cache

```go
type Cache struct {
    engine     *Engine
    tables     map[string]*CachedTable
    lastWrite  map[string]time.Time
    maxMemory  int64
    usedMemory int64
}

type CachedTable struct {
    name       string
    tempTable  string           // memory.main.temp_xxx
    createdAt  time.Time
    rowCount   int64
    memoryUsed int64
}
```

**Caching Strategy:**
- Tables cached in `memory.main.*` (visible across connections)
- Threshold-based: Only cache if no writes in last 15 seconds
- LRU eviction when memory limit reached
- Automatic invalidation on writes

#### row_lock.go - Row-Level Locking

```go
type RowLockManager struct {
    locks       sync.Map  // "table:id" -> *rowLock
    lockTimeout time.Duration
}

func (m *RowLockManager) LockRow(ctx context.Context, table string, id interface{}) (unlock func(), err error)
```

**Lock Key Format:** `"tablename:rowid"` (e.g., `"users:123"`)

**SQL Parsing:**
- UPDATE with `WHERE id = N` → Lock `table:N`
- INSERT with `VALUES (N, ...)` → Lock `table:N`
- DELETE with `WHERE id = N` → Lock `table:N`

#### table_lock.go - Table-Level Locking

Fallback when row ID can't be extracted:

```go
type TableLockManager struct {
    locks       map[string]*tableLock
    lockTimeout time.Duration
}

func (m *TableLockManager) AcquireLock(ctx context.Context, table string) error
func (m *TableLockManager) ReleaseLock(table string)
```

### 3. Storage Layer

#### Local Storage

```go
type LocalStorage struct {
    basePath string
}

func (s *LocalStorage) Write(path string, data []byte) error
func (s *LocalStorage) Read(path string) ([]byte, error)
```

Parquet files stored at: `{basePath}/lake/main/{table}/*.parquet`

#### S3 Storage

```go
type S3Storage struct {
    bucket   string
    prefix   string
    region   string
    endpoint string  // For MinIO/compatible
}
```

DuckDB handles S3 I/O via the `httpfs` extension.

## Data Flow

### Write Path

```
1. Client sends INSERT/UPDATE/DELETE
           │
2. pgwire.Conn receives Query message
           │
3. engine.Execute() called
           │
4. SQL rewritten: "INSERT INTO users" → "INSERT INTO lake.users"
           │
5. Lock acquired (row-level or table-level)
           │
6. Cache invalidated for affected table
           │
7. DuckDB executes against DuckLake
           │
8. DuckLake writes to Parquet + updates catalog
           │
9. Lock released
           │
10. CommandComplete sent to client
```

### Read Path (Cache Miss)

```
1. Client sends SELECT
           │
2. pgwire.Conn receives Query message
           │
3. engine.Execute() called
           │
4. Cache.IsCacheable() checks if table eligible
           │
5. If eligible: CREATE TABLE memory.main.temp_xxx AS SELECT * FROM lake.table
           │
6. Query executed against cache table
           │
7. Results streamed to client via DataRow messages
```

### Read Path (Cache Hit)

```
1. Client sends SELECT
           │
2. engine.tryCache() finds cached table
           │
3. SQL rewritten to use cached table
           │
4. Query executed against memory table (fast)
           │
5. Results streamed to client
```

## Concurrency Model

### Connection Handling

Each client connection runs in its own goroutine:

```go
func (s *Server) handleConnection(conn net.Conn) {
    pgConn := NewConn(conn, s.engine, s.auth)
    defer pgConn.Close()

    for {
        msg, err := pgConn.backend.Receive()
        if err != nil {
            return
        }
        pgConn.handleMessage(msg)
    }
}
```

### Lock Hierarchy

To prevent deadlocks, locks are acquired in order:

1. Row locks (for specific rows)
2. Table locks (fallback)
3. Cache locks (internal mutex)

### DuckDB Connection Pool

DuckDB connections are pooled via `database/sql`:

```go
db.SetMaxOpenConns(config.MaxConnections)
db.SetMaxIdleConns(config.MaxConnections / 2)
db.SetConnMaxLifetime(1 * time.Hour)
```

## Configuration

### Runtime Configuration

```yaml
server:
  port: 5432
  host: "0.0.0.0"
  max_connections: 100
  query_timeout: "30s"

cache:
  enabled: true
  max_memory: "512MB"

storage:
  type: "local"  # or "s3"
  path: "./data"
```

### Constants

```go
// cache.go
const CacheQuietPeriod = 15 * time.Second

// row_lock.go
const DefaultLockTimeout = 30 * time.Second
```

## Error Handling

### Error Flow

```
DuckDB Error
     │
     ▼
engine.Execute() returns error
     │
     ▼
pgwire maps to PostgreSQL error code
     │
     ▼
ErrorResponse sent to client
     │
     ▼
ReadyForQuery(error/idle) sent
```

### Error Categories

| Source | Handling |
|--------|----------|
| SQL syntax | Return 42601 (syntax_error) |
| Table not found | Return 42P01 (undefined_table) |
| Lock timeout | Return 55P03 (lock_not_available) |
| DuckLake conflict | Return 40001 (serialization_failure) |
| Internal error | Return XX000 with message |

## Observability

### Logging

Uses Go's `slog` for structured logging:

```go
slog.Info("query executed",
    "sql", truncatedSQL,
    "duration", elapsed,
    "rows", rowCount,
)
```

### Metrics

```go
type ServerMetrics struct {
    ActiveConnections int64
    TotalConnections  int64
    QueryCount        int64
    ErrorCount        int64
}
```

### Connection Logging

```
INFO new connection accepted conn_id=5 remote_addr=127.0.0.1:54321
INFO authentication successful user=admin database=main
INFO query executed sql="SELECT * FROM users" duration=1.5ms rows=100
INFO connection closed conn_id=5
```

## Extension Points

### Adding New Type Support

1. Add OID mapping in `types.go`
2. Implement `TypeHandler` interface
3. Add encoding/decoding logic
4. Update type registry

### Adding New Authentication Method

1. Implement `Authenticator` interface
2. Add auth message handling in `startup.go`
3. Register in configuration

### Adding New Storage Backend

1. Implement storage interface
2. Add DuckDB configuration (credentials, endpoints)
3. Register in configuration
