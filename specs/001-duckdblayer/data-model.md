# Data Model: DuckDB Layer

**Date**: 2025-12-10
**Input**: Feature specification entities and research.md

## Overview

This document defines the internal data structures for duckdblayer. These are Go structs and interfaces, not database schemas - the actual data is stored in DuckLake/Parquet.

---

## Core Entities

### 1. Server

The main server managing connections and configuration.

```go
type Server struct {
    config     *Config
    listener   net.Listener
    engine     *Engine

    // Connection tracking
    connections map[uint32]*Connection
    connMu      sync.RWMutex
    nextConnID  uint32

    // Lifecycle
    ctx        context.Context
    cancel     context.CancelFunc
    wg         sync.WaitGroup
}
```

**Responsibilities:**
- Accept TCP connections
- Spawn connection handlers
- Graceful shutdown
- Connection limits

---

### 2. Connection

Per-client connection state machine.

```go
type Connection struct {
    ID           uint32
    server       *Server
    conn         net.Conn
    backend      *pgproto3.Backend

    // Authentication
    user         string
    database     string
    authenticated bool

    // Transaction state
    txState      TxState  // Idle, InTransaction, Failed

    // Prepared statements (connection-scoped)
    statements   map[string]*PreparedStatement
    portals      map[string]*Portal

    // Cancellation
    processID    uint32
    secretKey    uint32
}

type TxState byte
const (
    TxIdle         TxState = 'I'
    TxInTransaction TxState = 'T'
    TxFailed        TxState = 'E'
)

type PreparedStatement struct {
    Name       string
    Query      string
    ParamTypes []uint32  // OIDs
}

type Portal struct {
    Name      string
    Statement *PreparedStatement
    Params    [][]byte
}
```

**State Machine:**
```
                    ┌──────────┐
     ───Startup────▶│  Idle    │◀────COMMIT/ROLLBACK────┐
                    └────┬─────┘                        │
                         │ BEGIN                        │
                         ▼                              │
                    ┌──────────┐                   ┌────┴─────┐
                    │InTransaction│───Error───────▶│  Failed  │
                    └──────────┘                   └──────────┘
                         │
                    Query/Execute
                         │
                         ▼
                    (stays in InTransaction)
```

---

### 3. Engine

DuckDB + DuckLake integration layer.

```go
type Engine struct {
    db          *sql.DB          // DuckDB connection
    catalog     *Catalog         // DuckLake catalog reference
    cache       *Cache           // Temp table cache

    // Configuration
    dataPath    string           // Parquet storage path
    catalogPath string           // DuckLake catalog connection
}

type Catalog struct {
    attachName  string           // DuckLake ATTACH name
    snapshotID  int64            // Current snapshot for cache invalidation
    mu          sync.RWMutex
}
```

**Responsibilities:**
- Initialize DuckDB with DuckLake extension
- Execute queries
- Manage temp table cache
- Track snapshots for invalidation

---

### 4. Cache

Temp table cache for read performance.

```go
type Cache struct {
    engine     *Engine
    tables     map[string]*CachedTable
    mu         sync.RWMutex

    // Limits
    maxMemory  int64
    usedMemory int64
}

type CachedTable struct {
    Name        string
    TempName    string           // DuckDB temp table name
    SnapshotID  int64            // Snapshot when cached
    RowCount    int64
    SizeBytes   int64
    LastAccess  time.Time
}
```

**Cache Operations:**
- `Get(table) -> (tempTableName, hit)`
- `Invalidate(table)` - called on snapshot change
- `InvalidateAll()` - called on connection close or error
- `Evict()` - LRU eviction when memory pressure

---

### 5. Query

Represents an incoming query for execution.

```go
type Query struct {
    SQL        string
    Connection *Connection
    StartTime  time.Time

    // For prepared statements
    Statement  *PreparedStatement
    Params     []interface{}
}

type QueryResult struct {
    Columns    []ColumnDesc
    Rows       *sql.Rows        // For streaming
    RowsAffected int64          // For INSERT/UPDATE/DELETE
    CommandTag string           // e.g., "SELECT 5", "INSERT 0 1"
}

type ColumnDesc struct {
    Name       string
    TableOID   uint32
    ColumnNum  uint16
    TypeOID    uint32
    TypeSize   int16
    TypeMod    int32
    Format     int16            // 0=text, 1=binary
}
```

---

### 6. Config

Server configuration.

```go
type Config struct {
    Server   ServerConfig   `yaml:"server"`
    Auth     AuthConfig     `yaml:"auth"`
    Storage  StorageConfig  `yaml:"storage"`
    Catalog  CatalogConfig  `yaml:"catalog"`
    Cache    CacheConfig    `yaml:"cache"`
}

type ServerConfig struct {
    Port           int           `yaml:"port"`
    Host           string        `yaml:"host"`
    MaxConnections int           `yaml:"max_connections"`
    QueryTimeout   time.Duration `yaml:"query_timeout"`
}

type AuthConfig struct {
    Method    string `yaml:"method"`    // cleartext, md5, scram-sha-256
    UsersFile string `yaml:"users_file"`
}

type StorageConfig struct {
    Type   string       `yaml:"type"`   // local, s3
    Path   string       `yaml:"path"`
    S3     *S3Config    `yaml:"s3,omitempty"`
}

type S3Config struct {
    Bucket   string `yaml:"bucket"`
    Prefix   string `yaml:"prefix"`
    Region   string `yaml:"region"`
    Endpoint string `yaml:"endpoint,omitempty"`  // For MinIO, etc.
}

type CatalogConfig struct {
    Type             string `yaml:"type"`              // sqlite, postgres
    Path             string `yaml:"path,omitempty"`    // For sqlite
    ConnectionString string `yaml:"connection_string,omitempty"` // For postgres
}

type CacheConfig struct {
    Enabled   bool   `yaml:"enabled"`
    MaxMemory string `yaml:"max_memory"`  // e.g., "1GB"
}
```

---

### 7. User (Authentication)

User credentials for authentication.

```go
type User struct {
    Username     string   `yaml:"username"`
    PasswordHash string   `yaml:"password_hash"`  // MD5 or SCRAM
    Databases    []string `yaml:"databases"`      // Allowed databases, empty = all
}

type UsersConfig struct {
    Users []User `yaml:"users"`
}
```

**users.yaml example:**
```yaml
users:
  - username: admin
    password_hash: md5abc123...  # md5(password + username)
    databases: []  # all databases
  - username: readonly
    password_hash: md5def456...
    databases: [analytics]
```

---

## Interfaces

### StorageBackend

Abstraction for different storage backends.

```go
type StorageBackend interface {
    // Initialize storage
    Init(ctx context.Context) error

    // Get DuckDB-compatible path/URI for ATTACH
    GetDataPath() string

    // Health check
    Ping(ctx context.Context) error

    // Close resources
    Close() error
}
```

**Implementations:**
- `LocalStorage` - local filesystem
- `S3Storage` - S3-compatible object storage

---

### Authenticator

Pluggable authentication.

```go
type Authenticator interface {
    // Get auth method to send to client
    Method() AuthMethod

    // Authenticate user
    Authenticate(ctx context.Context, user, database string, credentials []byte) error

    // Check if user can access database
    Authorize(user, database string) error
}

type AuthMethod int
const (
    AuthCleartext AuthMethod = iota
    AuthMD5
    AuthSCRAM
)
```

---

## Relationships

```
┌─────────────────────────────────────────────────────────────────┐
│                           Server                                │
│  ┌─────────┐  ┌─────────┐  ┌─────────┐                         │
│  │ Config  │  │ Engine  │  │ Auth    │                         │
│  └─────────┘  └────┬────┘  └─────────┘                         │
│                    │                                            │
│               ┌────┴────┐                                       │
│               │ Catalog │◀──────DuckLake                        │
│               │ Cache   │◀──────Temp Tables                     │
│               └─────────┘                                       │
│                                                                 │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                    Connections[]                          │  │
│  │  ┌────────────┐  ┌────────────┐  ┌────────────┐          │  │
│  │  │ Connection │  │ Connection │  │ Connection │  ...     │  │
│  │  │ - user     │  │ - user     │  │ - user     │          │  │
│  │  │ - txState  │  │ - txState  │  │ - txState  │          │  │
│  │  │ - stmts    │  │ - stmts    │  │ - stmts    │          │  │
│  │  └────────────┘  └────────────┘  └────────────┘          │  │
│  └──────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

---

## DuckLake Schema (Managed by DuckLake)

DuckLake manages its own metadata schema. We interact via SQL:

```sql
-- Attach DuckLake database
ATTACH 'ducklake:catalog.db' AS lake (DATA_PATH './data/');

-- Create table (stored as Parquet)
CREATE TABLE lake.users (id INTEGER, name VARCHAR);

-- DuckLake tracks snapshots automatically
-- Query current snapshot (for cache invalidation)
SELECT * FROM ducklake_snapshots('lake');
```

We don't create these tables directly - DuckLake handles metadata internally.
