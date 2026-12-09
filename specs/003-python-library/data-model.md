# Data Model: ducklingaling Python Client Library

**Feature Branch**: `003-python-library`
**Created**: 2025-12-16
**Status**: Design Phase
**Spec**: [spec.md](./spec.md)

## Overview

This document defines the data model for the `ducklingaling` Python client library - a DB-API 2.0 compliant interface for connecting to DuckDBLayer servers. The library wraps psycopg2 (synchronous) and asyncpg (asynchronous) to provide battle-tested PostgreSQL wire protocol support.

## Entity Relationship Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                         Client Application                       │
└────────────┬────────────────────────────────┬───────────────────┘
             │                                │
             │ creates                        │ creates
             ▼                                ▼
    ┌────────────────┐              ┌──────────────────┐
    │   Connection   │              │ ConnectionPool   │
    │   (sync)       │◄─────────────┤                  │
    └────────┬───────┘   acquires   └──────────────────┘
             │                                │
             │ creates                        │ manages
             ▼                                │
    ┌────────────────┐                       │
    │     Cursor     │                       │
    │     (sync)     │                       │
    └────────┬───────┘                       │
             │                                │
             │ produces                       │
             ▼                                │
    ┌────────────────┐                       │
    │  QueryResult   │                       │
    │                │                       │
    └────────────────┘                       │
                                              │
    ┌─────────────────────────────────────────┘
    │
    │ optional: to_dataframe()
    ▼
┌───────────────┐
│   DataFrame   │
│   (pandas)    │
└───────────────┘

Async Variants (parallel hierarchy):

    ┌──────────────────┐
    │ AsyncConnection  │
    │                  │
    └────────┬─────────┘
             │ creates
             ▼
    ┌──────────────────┐
    │   AsyncCursor    │
    │                  │
    └────────┬─────────┘
             │ produces
             ▼
    ┌──────────────────┐
    │   QueryResult    │  (shared with sync)
    └──────────────────┘
```

## Core Entities

### 1. Connection

**Purpose**: Represents a live connection to a DuckDBLayer server. Manages authentication state, transaction state, and cursor lifecycle. Fully DB-API 2.0 compliant.

**Implementation**: Wraps `psycopg2.connection`

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `closed` | `bool` | Yes | `False` | Whether the connection has been closed |
| `autocommit` | `bool` | Yes | `False` | Whether to auto-commit after each statement |
| `isolation_level` | `str \| None` | Yes | `"READ COMMITTED"` | Transaction isolation level (PostgreSQL values) |
| `_conn` | `psycopg2.connection` | Yes | N/A | Internal wrapped connection (private) |
| `_server_version` | `str` | Yes | N/A | Server version string (cached on connect) |

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `__init__()` | `dsn: str, host: str, port: int, database: str, user: str, password: str, timeout: float = 30.0` | `Connection` | Creates new connection (calls `psycopg2.connect()`) |
| `cursor()` | `name: str \| None = None` | `Cursor` | Creates a new cursor for executing queries |
| `commit()` | None | `None` | Commits the current transaction |
| `rollback()` | None | `None` | Rolls back the current transaction |
| `close()` | None | `None` | Closes the connection and releases resources |
| `__enter__()` | None | `Connection` | Context manager entry (returns self) |
| `__exit__()` | `exc_type, exc_val, exc_tb` | `bool` | Context manager exit (auto-close) |

#### State Transitions

```
     [Disconnected]
           |
           | connect()
           ▼
     [Connected]
           |
           ├──> cursor() ──> [Has Active Cursor]
           |                       |
           |                       | execute()
           |                       ▼
           |                 [In Transaction]
           |                       |
           |                       ├──> commit() ──> [Connected]
           |                       └──> rollback() ─> [Connected]
           |
           | close()
           ▼
      [Closed]
```

#### Validation Rules

- **VR-C001**: `host` must be a valid hostname or IP address
- **VR-C002**: `port` must be in range 1-65535
- **VR-C003**: `timeout` must be positive (> 0)
- **VR-C004**: Cannot call methods on closed connection (raises `InterfaceError`)
- **VR-C005**: `isolation_level` must be one of: `None`, `"READ UNCOMMITTED"`, `"READ COMMITTED"`, `"REPEATABLE READ"`, `"SERIALIZABLE"`

---

### 2. Cursor

**Purpose**: Provides the interface for executing SQL statements and fetching results. Supports both immediate execution and server-side cursors for large result sets.

**Implementation**: Wraps `psycopg2.cursor`

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `description` | `Sequence[Column] \| None` | Yes | `None` | Column metadata after query execution (name, type_code, display_size, internal_size, precision, scale, null_ok) |
| `rowcount` | `int` | Yes | `-1` | Number of rows affected by last DML statement |
| `arraysize` | `int` | Yes | `1` | Default number of rows to fetch with `fetchmany()` |
| `lastrowid` | `int \| None` | Yes | `None` | Last inserted row ID (if supported) |
| `_cursor` | `psycopg2.cursor` | Yes | N/A | Internal wrapped cursor (private) |
| `_result_iter` | `Iterator \| None` | Yes | `None` | Internal iterator for result streaming (private) |

**Column Type**: `namedtuple` with fields: `(name, type_code, display_size, internal_size, precision, scale, null_ok)`

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `execute()` | `query: str, params: Sequence \| Mapping \| None = None` | `Cursor` | Executes a SQL query with optional parameters |
| `executemany()` | `query: str, params_seq: Sequence[Sequence \| Mapping]` | `Cursor` | Executes a query multiple times with different parameters |
| `fetchone()` | None | `Row \| None` | Fetches next row or None if exhausted |
| `fetchmany()` | `size: int \| None = None` | `list[Row]` | Fetches up to `size` rows (defaults to `arraysize`) |
| `fetchall()` | None | `list[Row]` | Fetches all remaining rows |
| `close()` | None | `None` | Closes the cursor and releases resources |
| `__iter__()` | None | `Iterator[Row]` | Returns self for iteration protocol |
| `__next__()` | None | `Row` | Returns next row (raises `StopIteration` when exhausted) |

**Row Type**: `tuple` (standard DB-API 2.0) or optionally `dict` / `namedtuple` via configuration

#### State Transitions

```
     [Created]
          |
          | execute()
          ▼
    [Executed]
          |
          ├──> fetchone() ──> [Fetching]
          ├──> fetchmany() ─> [Fetching]
          └──> fetchall() ──> [Exhausted]
          |
          | execute() (again)
          ▼
    [Executed]
          |
          | close()
          ▼
     [Closed]
```

#### Validation Rules

- **VR-CU001**: Cannot execute on closed cursor (raises `InterfaceError`)
- **VR-CU002**: `params` must match query placeholders (raises `ProgrammingError`)
- **VR-CU003**: `arraysize` must be positive integer
- **VR-CU004**: Cannot fetch before executing query (raises `ProgrammingError`)
- **VR-CU005**: Parameters must be sequence or mapping, not scalar (unless single placeholder)

---

### 3. ConnectionPool

**Purpose**: Thread-safe pool of reusable connections. Manages connection lifecycle, handles connection limits, and provides efficient connection acquisition/release.

**Implementation**: Custom implementation using `queue.Queue` for thread safety

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `min_size` | `int` | Yes | `1` | Minimum number of connections to maintain |
| `max_size` | `int` | Yes | `10` | Maximum number of connections allowed |
| `timeout` | `float` | Yes | `30.0` | Timeout in seconds for acquiring connection |
| `_pool` | `queue.Queue[Connection]` | Yes | N/A | Internal queue of available connections (private) |
| `_size` | `int` | Yes | `0` | Current total number of connections (private) |
| `_lock` | `threading.Lock` | Yes | N/A | Lock for thread-safe size management (private) |
| `_conn_params` | `dict` | Yes | N/A | Connection parameters for creating new connections (private) |

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `__init__()` | `min_size: int, max_size: int, timeout: float, **conn_params` | `ConnectionPool` | Creates pool and pre-warms with min_size connections |
| `acquire()` | `timeout: float \| None = None` | `Connection` | Acquires connection from pool (blocks if none available) |
| `release()` | `conn: Connection` | `None` | Returns connection to pool for reuse |
| `close()` | None | `None` | Closes all connections and shuts down pool |
| `__enter__()` | None | `ConnectionPool` | Context manager entry |
| `__exit__()` | `exc_type, exc_val, exc_tb` | `bool` | Context manager exit (auto-close) |

#### State Transitions

```
     [Uninitialized]
           |
           | __init__()
           ▼
     [Active] ──────────────┐
        |   ▲               │
        |   │               │
        |   │ release()     │ acquire()
        |   │               │
        |   └───[In Use]────┘
        |
        | close()
        ▼
     [Closed]
```

#### Validation Rules

- **VR-P001**: `min_size` must be >= 0
- **VR-P002**: `max_size` must be >= `min_size` and > 0
- **VR-P003**: `timeout` must be positive or `None` (infinite)
- **VR-P004**: Cannot acquire from closed pool (raises `InterfaceError`)
- **VR-P005**: Released connection must have been acquired from this pool
- **VR-P006**: Unhealthy connections (closed or in error state) are discarded, not returned to pool

---

### 4. AsyncConnection

**Purpose**: Asynchronous version of Connection for use with asyncio. Provides non-blocking database operations.

**Implementation**: Wraps `asyncpg.Connection`

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `closed` | `bool` | Yes | `False` | Whether the connection has been closed |
| `_conn` | `asyncpg.Connection` | Yes | N/A | Internal wrapped connection (private) |
| `_transaction` | `asyncpg.Transaction \| None` | Yes | `None` | Active transaction object (private) |

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `connect()` | `host: str, port: int, database: str, user: str, password: str, timeout: float = 30.0` | `AsyncConnection` | Class method to create async connection |
| `cursor()` | None | `AsyncCursor` | Creates a new async cursor |
| `execute()` | `query: str, *params` | `str` | Executes query without returning results (returns status) |
| `fetch()` | `query: str, *params` | `list[Record]` | Executes query and returns all rows |
| `fetchrow()` | `query: str, *params` | `Record \| None` | Executes query and returns first row |
| `close()` | None | `None` | Async method to close connection |
| `__aenter__()` | None | `AsyncConnection` | Async context manager entry |
| `__aexit__()` | `exc_type, exc_val, exc_tb` | `bool` | Async context manager exit |

**Record Type**: `asyncpg.Record` (dict-like interface with column access)

#### State Transitions

Same as Connection, but all transitions are async operations.

#### Validation Rules

Same as Connection (VR-C001 through VR-C005).

---

### 5. AsyncCursor

**Purpose**: Asynchronous cursor for streaming query results without blocking event loop.

**Implementation**: Wrapper around `asyncpg.Connection.cursor()` protocol

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `_cursor` | `asyncpg.cursor.CursorFactory` | Yes | N/A | Internal async cursor (private) |
| `_query` | `str` | Yes | N/A | Query string (private) |
| `_params` | `tuple` | Yes | `()` | Query parameters (private) |

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `execute()` | `query: str, *params` | `AsyncCursor` | Prepares query for async iteration |
| `fetch()` | `n: int` | `list[Record]` | Async fetch next n records |
| `fetchrow()` | None | `Record \| None` | Async fetch next single record |
| `__aiter__()` | None | `AsyncIterator[Record]` | Returns self for async iteration |
| `__anext__()` | None | `Record` | Async returns next record (raises `StopAsyncIteration`) |

#### State Transitions

Same as Cursor, but all transitions are async.

#### Validation Rules

Same as Cursor (VR-CU001 through VR-CU005).

---

## Supporting Entities

### 6. QueryResult

**Purpose**: Encapsulates query results with metadata. Provides optional conversion to pandas DataFrame.

#### Attributes

| Name | Type | Required | Default | Description |
|------|------|----------|---------|-------------|
| `rows` | `list[Row]` | Yes | N/A | Result rows |
| `columns` | `list[str]` | Yes | N/A | Column names in order |
| `rowcount` | `int` | Yes | N/A | Number of rows returned or affected |
| `description` | `Sequence[Column]` | Yes | N/A | Full column metadata |

#### Methods

| Method | Parameters | Returns | Description |
|--------|------------|---------|-------------|
| `to_dataframe()` | `index_col: str \| None = None` | `pandas.DataFrame` | Converts result to DataFrame (requires pandas) |
| `to_dict()` | `orient: str = "records"` | `list[dict] \| dict` | Converts to dict (records/columns/index) |

---

### 7. Exception Hierarchy

**Purpose**: DB-API 2.0 compliant exception hierarchy for error handling.

```
BaseException
    └── Exception
            └── Warning                    # Non-fatal issues
            └── Error                      # Base for all DB errors
                    ├── InterfaceError     # Client-side errors (bad usage)
                    └── DatabaseError      # Server-side errors
                            ├── DataError          # Data processing error
                            ├── OperationalError   # DB operational error
                            ├── IntegrityError     # Constraint violation
                            ├── InternalError      # Internal DB error
                            ├── ProgrammingError   # SQL syntax/semantic error
                            └── NotSupportedError  # Unsupported operation
```

#### Exception Attributes

All exceptions inherit from `Error` base class with:

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `message` | `str` | Yes | Human-readable error message |
| `sqlstate` | `str \| None` | No | PostgreSQL SQLSTATE code (5 characters) |
| `details` | `dict \| None` | No | Additional error context |

#### Exception Mapping

| Condition | Exception | SQLSTATE Pattern |
|-----------|-----------|------------------|
| Invalid connection parameters | `InterfaceError` | N/A (client-side) |
| Connection timeout | `OperationalError` | `08xxx` |
| Authentication failure | `OperationalError` | `28xxx` |
| SQL syntax error | `ProgrammingError` | `42601` |
| Undefined table | `ProgrammingError` | `42P01` |
| Undefined column | `ProgrammingError` | `42703` |
| Type mismatch | `DataError` | `22xxx` |
| Unique constraint violation | `IntegrityError` | `23505` |
| Foreign key violation | `IntegrityError` | `23503` |
| Not null violation | `IntegrityError` | `23502` |
| Feature not supported | `NotSupportedError` | `0A000` |

---

### 8. Type System

**Purpose**: Maps PostgreSQL OID types to Python types for automatic conversion.

#### Type Mapping Table

| PostgreSQL Type | OID | Python Type | Notes |
|-----------------|-----|-------------|-------|
| `BOOLEAN` | 16 | `bool` | |
| `SMALLINT` | 21 | `int` | |
| `INTEGER` | 23 | `int` | |
| `BIGINT` | 20 | `int` | |
| `REAL` | 700 | `float` | |
| `DOUBLE PRECISION` | 701 | `float` | |
| `NUMERIC` | 1700 | `decimal.Decimal` | Preserves precision |
| `TEXT` | 25 | `str` | |
| `VARCHAR` | 1043 | `str` | |
| `CHAR` | 1042 | `str` | |
| `BYTEA` | 17 | `bytes` | |
| `DATE` | 1082 | `datetime.date` | |
| `TIME` | 1083 | `datetime.time` | |
| `TIMESTAMP` | 1114 | `datetime.datetime` | Without timezone |
| `TIMESTAMPTZ` | 1184 | `datetime.datetime` | With timezone (UTC) |
| `INTERVAL` | 1186 | `datetime.timedelta` | |
| `UUID` | 2950 | `uuid.UUID` | |
| `JSON` | 114 | `dict \| list` | Automatically parsed |
| `JSONB` | 3802 | `dict \| list` | Automatically parsed |
| `ARRAY` | varies | `list` | Recursive type mapping |
| `NULL` | N/A | `None` | |

#### Type Objects (DB-API 2.0)

Module-level constants for type comparison:

```python
STRING = TypeObject([25, 1043, 1042])      # TEXT, VARCHAR, CHAR
BINARY = TypeObject([17])                   # BYTEA
NUMBER = TypeObject([20, 21, 23, 700, 701, 1700])  # All numeric types
DATETIME = TypeObject([1082, 1083, 1114, 1184, 1186])  # Date/time types
ROWID = TypeObject([26])                    # OID (if exposed)
```

---

## Module-Level API

### Connection Factory Functions

```python
def connect(
    dsn: str | None = None,
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float = 30.0,
    **kwargs
) -> Connection:
    """Create synchronous connection to DuckDBLayer."""
    ...

async def async_connect(
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float = 30.0,
    **kwargs
) -> AsyncConnection:
    """Create asynchronous connection to DuckDBLayer."""
    ...

def create_pool(
    min_size: int = 1,
    max_size: int = 10,
    timeout: float = 30.0,
    **conn_params
) -> ConnectionPool:
    """Create connection pool."""
    ...
```

### Module Constants

```python
# DB-API 2.0 required module attributes
apilevel: str = "2.0"
threadsafety: int = 2  # Threads may share module and connections
paramstyle: str = "pyformat"  # %(name)s style parameters

# Version info
__version__: str = "0.1.0"
```

---

## Usage Patterns

### Pattern 1: Basic Query (Context Manager)

```python
import ducklingaling

with ducklingaling.connect(host="localhost", user="admin", password="admin") as conn:
    with conn.cursor() as cur:
        cur.execute("SELECT id, name FROM users WHERE age > %(age)s", {"age": 25})
        for row in cur:
            print(f"ID: {row[0]}, Name: {row[1]}")
```

**State Flow**: `[Disconnected] -> [Connected] -> [Has Cursor] -> [Fetching] -> [Closed]`

### Pattern 2: Transaction Control

```python
conn = ducklingaling.connect(host="localhost", user="admin", password="admin")
try:
    cur = conn.cursor()
    cur.execute("INSERT INTO users (name, age) VALUES (%s, %s)", ("Alice", 30))
    cur.execute("UPDATE accounts SET balance = balance - 100 WHERE user = %s", ("Alice",))
    conn.commit()  # Atomic commit
except Exception:
    conn.rollback()  # Rollback on error
finally:
    conn.close()
```

**State Flow**: `[Connected] -> [In Transaction] -> [Connected (committed)] -> [Closed]`

### Pattern 3: Connection Pooling

```python
pool = ducklingaling.create_pool(min_size=2, max_size=10, host="localhost", user="admin", password="admin")

# In request handler (thread-safe)
conn = pool.acquire(timeout=5.0)
try:
    cur = conn.cursor()
    cur.execute("SELECT * FROM products WHERE category = %s", (category,))
    results = cur.fetchall()
finally:
    pool.release(conn)  # Return to pool

# Cleanup
pool.close()
```

**State Flow**: `[Active Pool] -> [Connection In Use] -> [Active Pool (connection returned)]`

### Pattern 4: Async Operations

```python
import asyncio
import ducklingaling

async def query_data():
    conn = await ducklingaling.async_connect(host="localhost", user="admin", password="admin")
    try:
        # Method 1: Direct fetch
        rows = await conn.fetch("SELECT * FROM users WHERE active = $1", True)

        # Method 2: Cursor streaming
        async with conn.cursor() as cur:
            await cur.execute("SELECT * FROM large_table")
            async for row in cur:
                await process_row(row)
    finally:
        await conn.close()

asyncio.run(query_data())
```

**State Flow**: (Async) `[Disconnected] -> [Connected] -> [Fetching] -> [Closed]`

### Pattern 5: DataFrame Integration

```python
import ducklingaling

conn = ducklingaling.connect(host="localhost", user="admin", password="admin")
cur = conn.cursor()

# Query to DataFrame
cur.execute("SELECT * FROM sales WHERE year = 2024")
df = cur.to_dataframe()  # Returns pandas.DataFrame

# DataFrame to table (batch insert)
import pandas as pd
df = pd.DataFrame({"name": ["Alice", "Bob"], "age": [25, 30]})
cur.insert_dataframe("users", df)
conn.commit()
```

---

## Constraints and Invariants

### Global Invariants

- **INV-001**: A Connection cannot have more than 100 active cursors simultaneously
- **INV-002**: A ConnectionPool size never exceeds `max_size`
- **INV-003**: Closed connections cannot be reopened (must create new connection)
- **INV-004**: Transaction state is connection-specific (not cursor-specific)
- **INV-005**: Type mapping is deterministic (same OID always maps to same Python type)

### Performance Constraints

- **PERF-001**: Connection establishment completes within `timeout` seconds or raises `OperationalError`
- **PERF-002**: Cursor iteration uses lazy evaluation (doesn't fetch all rows into memory)
- **PERF-003**: Pool acquisition blocks at most `timeout` seconds before raising `OperationalError`
- **PERF-004**: Type conversion overhead < 5% of query execution time for typical workloads

### Security Constraints

- **SEC-001**: Passwords never logged or exposed in exception messages
- **SEC-002**: All queries use parameterized execution (no string interpolation)
- **SEC-003**: Connection string passwords masked in repr/str output

---

## Extension Points

### Custom Type Adapters

```python
from ducklingaling.types import register_adapter, register_loader

# Register custom type conversion
register_adapter(MyCustomClass, lambda obj: obj.to_json())
register_loader(1234, lambda data: MyCustomClass.from_json(data))  # OID 1234
```

### Connection Hooks

```python
def on_connect(conn: Connection) -> None:
    """Called after connection established."""
    conn.cursor().execute("SET application_name = 'myapp'")

conn = ducklingaling.connect(..., on_connect=on_connect)
```

---

## Testing Contracts

### DB-API 2.0 Compliance

All required DB-API 2.0 features must pass the standard compliance test suite:

- Module attributes: `apilevel`, `threadsafety`, `paramstyle`
- Connection interface: `cursor()`, `commit()`, `rollback()`, `close()`
- Cursor interface: `execute()`, `executemany()`, `fetchone()`, `fetchmany()`, `fetchall()`
- Exception hierarchy: All 7 standard exceptions
- Type objects: `STRING`, `BINARY`, `NUMBER`, `DATETIME`, `ROWID`

### Type Mapping Tests

For each PostgreSQL type:
1. INSERT value from Python
2. SELECT and verify round-trip equality
3. Verify type precision maintained (for NUMERIC, TIMESTAMP)

### Concurrency Tests

- 100 threads acquiring/releasing pool connections without deadlock
- Async operations don't block event loop
- Connection state isolated between threads

---

## Migration Notes

### From psycopg2

```python
# Before (direct psycopg2)
import psycopg2
conn = psycopg2.connect("postgresql://user:pass@host/db")

# After (ducklingaling)
import ducklingaling
conn = ducklingaling.connect(host="host", user="user", password="pass", database="db")

# API is identical for basic operations
cur = conn.cursor()
cur.execute("SELECT * FROM users")
rows = cur.fetchall()
```

**Compatibility**: 100% compatible for standard DB-API 2.0 operations.

### From asyncpg

```python
# Before (direct asyncpg)
import asyncpg
conn = await asyncpg.connect(host="host", user="user", password="pass", database="db")

# After (ducklingaling)
import ducklingaling
conn = await ducklingaling.async_connect(host="host", user="user", password="pass", database="db")

# API closely matches asyncpg
rows = await conn.fetch("SELECT * FROM users")
```

**Compatibility**: High compatibility, minor API differences in method naming.

---

## Appendix

### Full Type Hint Examples

```python
from typing import Any, Iterator, Sequence, Mapping
from ducklingaling import Connection, Cursor, AsyncConnection

# Type-safe connection
conn: Connection = ducklingaling.connect(host="localhost")

# Parameterized query with type hints
params: Mapping[str, Any] = {"age": 25, "name": "Alice"}
cur: Cursor = conn.cursor()
cur.execute("SELECT * FROM users WHERE age > %(age)s", params)

# Type-safe iteration
row: tuple[Any, ...] | None = cur.fetchone()
rows: list[tuple[Any, ...]] = cur.fetchall()

# Async variant
async_conn: AsyncConnection = await ducklingaling.async_connect(host="localhost")
```

### Error Handling Best Practices

```python
import ducklingaling
from ducklingaling import OperationalError, ProgrammingError, IntegrityError

try:
    conn = ducklingaling.connect(host="localhost", user="admin", password="admin", timeout=10.0)
    cur = conn.cursor()
    cur.execute("INSERT INTO users (id, name) VALUES (%s, %s)", (1, "Alice"))
    conn.commit()

except OperationalError as e:
    # Connection/network issues
    logger.error(f"Database unavailable: {e.message}, SQLSTATE: {e.sqlstate}")

except ProgrammingError as e:
    # SQL syntax/schema errors
    logger.error(f"Invalid query: {e.message}")

except IntegrityError as e:
    # Constraint violations
    logger.warning(f"Data integrity issue: {e.message}")
    conn.rollback()

except ducklingaling.Error as e:
    # Catch-all for any database error
    logger.exception("Unexpected database error")
    conn.rollback()

finally:
    if 'conn' in locals() and not conn.closed:
        conn.close()
```

---

**Document Status**: Complete - Ready for implementation phase
**Review Date**: 2025-12-16
**Next Phase**: contracts/ API specifications and tasks.md
