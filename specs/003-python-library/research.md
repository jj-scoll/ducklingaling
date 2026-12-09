# Research: asyncpg Integration Best Practices

**Phase**: Phase 0 - Research
**Date**: 2025-12-16
**Topic**: asyncpg integration patterns for Python database library
**Context**: Building `ducklingaling`, a Python client for DuckDBLayer (PostgreSQL wire protocol compatible)

---

## 1. asyncpg API Patterns - Differences from DB-API 2.0

### Decision

**DO NOT attempt to make asyncpg wrapper DB-API 2.0 compliant.** Provide a separate async API that follows asyncpg's native patterns and async Python conventions.

### Rationale

asyncpg **explicitly does not follow DB-API 2.0** (PEP 249) for several fundamental reasons:

1. **No Cursor Abstraction**: asyncpg eliminates the cursor concept entirely. Methods like `fetch()`, `fetchrow()`, `execute()` are directly on the `Connection` object. This reduces overhead and simplifies the API for async contexts.

2. **Different Execution Model**:
   - DB-API 2.0: `cursor.execute(sql, params)` then `cursor.fetchone()/fetchall()`
   - asyncpg: `await conn.fetch(sql, *args)` - single operation returns all rows
   - asyncpg also provides: `fetchrow()` (single row), `fetchval()` (single value), `execute()` (no results)

3. **Type System**: asyncpg uses its own type codec system that's optimized for performance, not the DB-API 2.0 type objects (Date, Time, Binary, etc.)

4. **Transaction API**: asyncpg provides `async with conn.transaction()` context manager instead of explicit `commit()`/`rollback()` methods (though those exist too)

5. **Performance-Oriented**: asyncpg is designed for high-performance async operations. DB-API 2.0 patterns add unnecessary abstraction layers that hurt performance.

**Key API Differences**:

```python
# DB-API 2.0 (psycopg2)
cursor = conn.cursor()
cursor.execute("SELECT * FROM users WHERE id = %s", (user_id,))
rows = cursor.fetchall()
cursor.close()

# asyncpg
rows = await conn.fetch("SELECT * FROM users WHERE id = $1", user_id)
# Note: $1 parameterization instead of %s
```

### Alternatives Considered

1. **Create DB-API 2.0 compliant async wrapper**: Rejected because it would require implementing a cursor abstraction that doesn't exist in asyncpg, adding overhead and complexity while losing performance benefits.

2. **Use aiopg instead of asyncpg**: aiopg is DB-API 2.0 compliant but significantly slower (2-3x in benchmarks) and less actively maintained. asyncpg is the de facto standard for async PostgreSQL.

3. **Implement custom wire protocol handler**: Rejected for MVP. asyncpg is battle-tested, highly optimized, and handles all PostgreSQL protocol edge cases.

---

## 2. Dual API Design - Sync and Async Coexistence

### Decision

Provide **two distinct APIs** under separate namespaces:
- `ducklingaling` - sync API (DB-API 2.0 compliant, wraps psycopg2)
- `ducklingaling.asyncpg` or `ducklingaling.aio` - async API (asyncpg-style, wraps asyncpg)

### Rationale

**Separation is cleaner than unification** for several reasons:

1. **Different User Expectations**: Sync users expect DB-API 2.0. Async users expect asyncpg-style APIs. Trying to satisfy both with one API leads to awkward compromises.

2. **Import Clarity**: Users know what they're getting:
   ```python
   # Sync
   import ducklingaling
   conn = ducklingaling.connect("postgresql://...")

   # Async
   from ducklingaling.aio import connect
   conn = await connect("postgresql://...")
   ```

3. **Optional asyncpg Dependency**: asyncpg can be an optional dependency. Users who only need sync API don't install asyncio-related dependencies:
   ```toml
   [project.optional-dependencies]
   async = ["asyncpg>=0.29.0"]
   ```

4. **Documentation Split**: Easier to document separately. Sync docs show DB-API 2.0 patterns, async docs show async/await patterns.

5. **No Runtime Overhead**: No need for runtime checks like `if asyncio.iscoroutinefunction()`. Each API is optimized for its use case.

**Namespace Options**:
- `ducklingaling.aio` - Short, common convention (sqlalchemy uses this)
- `ducklingaling.asyncpg` - Explicit, indicates underlying library
- `ducklingaling.async_` - Clear but awkward (async is keyword)

**Recommendation**: Use `ducklingaling.aio` for brevity and convention.

### Alternatives Considered

1. **Single Unified API**: Some libraries (like `databases`) try to provide a unified interface. Rejected because:
   - Adds complexity (runtime type checking)
   - Forces lowest common denominator API
   - Confuses users about sync vs async behavior

2. **Separate Packages**: `ducklingaling` and `ducklingaling-async` as separate PyPI packages. Rejected because:
   - More maintenance overhead
   - Harder to share common code (exceptions, types)
   - Users might not discover async option

3. **Sync Wrapper Around asyncpg**: Use asyncpg for both, wrap async with sync shims for sync API. Rejected because:
   - Performance penalty for sync users
   - Requires running event loop for sync operations (complex)
   - psycopg2 is already battle-tested for sync use

---

## 3. Async Connection and Cursor Design

### Decision

**Follow asyncpg's native patterns**, no cursor abstraction:

```python
class AsyncConnection:
    async def connect(dsn: str) -> "AsyncConnection": ...
    async def close(self) -> None: ...

    # Query methods (no cursor)
    async def fetch(self, query: str, *args) -> list[Record]: ...
    async def fetchrow(self, query: str, *args) -> Optional[Record]: ...
    async def fetchval(self, query: str, *args, column: int = 0) -> Any: ...
    async def execute(self, query: str, *args) -> str: ...  # Returns status like "INSERT 0 1"

    # Transaction context manager
    def transaction(self) -> AsyncTransaction: ...

    # Async context manager support
    async def __aenter__(self) -> "AsyncConnection": ...
    async def __aexit__(self, *args) -> None: ...
```

**Record objects** (returned by fetch operations):
```python
class Record:
    """Dict-like object for row data"""
    def __getitem__(self, key: Union[str, int]) -> Any: ...
    def keys(self) -> list[str]: ...
    def values(self) -> list[Any]: ...
    def items(self) -> list[tuple[str, Any]]: ...
```

### Rationale

1. **No Cursor Needed**: In async contexts, the cursor abstraction adds no value. You typically fetch all results immediately or stream them, which connection methods handle well.

2. **Clear Intent**: Method names make intent obvious:
   - `fetch()` - get multiple rows
   - `fetchrow()` - get one row (or None)
   - `fetchval()` - get single value
   - `execute()` - no return data expected

3. **Pythonic Async**: Uses `async with` for resource management:
   ```python
   async with connect(dsn) as conn:
       async with conn.transaction():
           await conn.execute("INSERT INTO users VALUES ($1, $2)", name, email)
           await conn.execute("UPDATE stats SET count = count + 1")
   ```

4. **Records Over Tuples**: asyncpg returns `Record` objects that support both dict-like (`row['name']`) and positional (`row[0]`) access. More ergonomic than plain tuples.

5. **Parameter Style**: asyncpg uses `$1, $2, $3` (PostgreSQL native) instead of `%s` or `?`. More explicit, prevents confusion about parameter types.

### Alternatives Considered

1. **Create Async Cursor Class**: Would look like:
   ```python
   cursor = await conn.cursor()
   await cursor.execute("SELECT * FROM users")
   rows = await cursor.fetchall()
   await cursor.close()
   ```
   Rejected because:
   - Extra object allocation overhead
   - Doesn't match asyncpg ecosystem conventions
   - No benefit over connection methods

2. **Use Plain Tuples**: Return `list[tuple]` instead of `list[Record]`. Rejected because:
   - Loses column name information (needs separate metadata fetch)
   - Less ergonomic for users
   - asyncpg already provides Records efficiently

3. **Support Both Styles**: Allow cursor creation as optional. Rejected because:
   - Confusing to have two ways to do the same thing
   - More code to maintain
   - Dilutes the "one obvious way" principle

---

## 4. Connection Pooling with asyncpg

### Decision

**Use asyncpg's built-in connection pool** (`asyncpg.create_pool`) as the foundation, with a thin wrapper for consistency:

```python
class AsyncConnectionPool:
    """Thin wrapper around asyncpg.Pool"""

    @staticmethod
    async def create(
        dsn: str,
        min_size: int = 10,
        max_size: int = 10,
        max_queries: int = 50000,
        max_inactive_connection_lifetime: float = 300.0,
        **connect_kwargs
    ) -> "AsyncConnectionPool":
        pool = await asyncpg.create_pool(dsn, min_size=min_size, ...)
        return AsyncConnectionPool(pool)

    async def acquire(self) -> AsyncConnection:
        """Get connection from pool"""
        conn = await self._pool.acquire()
        return AsyncConnection(conn)

    async def release(self, conn: AsyncConnection) -> None:
        """Return connection to pool"""
        await self._pool.release(conn._conn)

    async def close(self) -> None:
        """Close all connections in pool"""
        await self._pool.close()

    # Context manager for acquiring connections
    def __call__(self) -> "PoolAcquireContext": ...
```

**Usage pattern**:
```python
pool = await AsyncConnectionPool.create("postgresql://...")

# Pattern 1: Explicit acquire/release
conn = await pool.acquire()
try:
    await conn.fetch("SELECT * FROM users")
finally:
    await pool.release(conn)

# Pattern 2: Context manager (preferred)
async with pool.acquire() as conn:
    await conn.fetch("SELECT * FROM users")

# Pattern 3: Execute on pool directly
await pool.fetch("SELECT * FROM users")  # Gets conn, executes, releases
```

### Rationale

1. **asyncpg's Pool is Production-Ready**:
   - Handles connection lifecycle (creation, validation, recycling)
   - Configurable min/max sizes
   - Automatic statement cache per connection
   - Query count-based recycling (prevents memory leaks from prepared statements)
   - Timeout-based recycling (prevents stale connections)

2. **Built-in Features**:
   - `max_queries`: Recycle connection after N queries (default 50000)
   - `max_inactive_connection_lifetime`: Close idle connections (default 300s)
   - `command_timeout`: Per-command timeout
   - `setup` hook: Run initialization on each new connection

3. **Performance**: asyncpg pool is highly optimized with C extensions for hot paths

4. **Thin Wrapper Benefits**:
   - Consistent with our API (returns our `AsyncConnection` not raw asyncpg connection)
   - Can add instrumentation/logging hooks
   - Can map exceptions to our exception hierarchy
   - Doesn't reinvent the wheel

### Alternatives Considered

1. **Custom Pool Implementation**: Rejected because:
   - asyncpg's pool is already excellent
   - Hard to match performance (C extensions)
   - Would need to handle: connection validation, recycling, timeout, statement caching
   - High complexity, low value-add

2. **No Pool at All**: Just expose connection creation. Rejected because:
   - Connection pooling is essential for production async applications
   - Users would implement ad-hoc solutions (worse performance, bugs)
   - Standard feature in async database libraries

3. **Third-party Pool**: Use generic pool like `aiojobs.Scheduler`. Rejected because:
   - asyncpg's pool is PostgreSQL-aware (statement caching, protocol state)
   - Extra dependency
   - Less integrated with asyncpg internals

4. **Shared Pool with Sync API**: Single pool for both sync and async. Rejected because:
   - Can't mix asyncpg and psycopg2 connections
   - Different connection lifecycle requirements
   - Would need complex adapter layer

---

## 5. Error Handling - Mapping asyncpg Exceptions

### Decision

**Create a custom exception hierarchy** that maps asyncpg exceptions while maintaining DB-API 2.0 compatibility for the sync API:

```python
# ducklingaling/exceptions.py

class Error(Exception):
    """Base class for all ducklingaling exceptions (DB-API 2.0)"""
    pass

class InterfaceError(Error):
    """Database interface errors (connection issues)"""
    pass

class DatabaseError(Error):
    """Database-related errors"""
    pass

class DataError(DatabaseError):
    """Data processing errors (invalid data)"""
    pass

class OperationalError(DatabaseError):
    """Operational errors (disconnect, memory, etc)"""
    pass

class IntegrityError(DatabaseError):
    """Constraint violations"""
    pass

class InternalError(DatabaseError):
    """Database internal errors"""
    pass

class ProgrammingError(DatabaseError):
    """SQL programming errors (syntax, etc)"""
    pass

class NotSupportedError(DatabaseError):
    """Feature not supported"""
    pass

# Map asyncpg exceptions
_ASYNCPG_EXCEPTION_MAP = {
    asyncpg.PostgresError: DatabaseError,
    asyncpg.InterfaceError: InterfaceError,
    asyncpg.DataError: DataError,
    asyncpg.IntegrityConstraintViolationError: IntegrityError,
    asyncpg.SyntaxOrAccessError: ProgrammingError,
    asyncpg.InternalClientError: InternalError,
    # ... more mappings
}

def _map_asyncpg_exception(exc: Exception) -> Error:
    """Convert asyncpg exception to ducklingaling exception"""
    for asyncpg_type, our_type in _ASYNCPG_EXCEPTION_MAP.items():
        if isinstance(exc, asyncpg_type):
            return our_type(str(exc)) from exc
    return Error(str(exc)) from exc
```

**Wrapper pattern in async connection**:
```python
async def fetch(self, query: str, *args):
    try:
        return await self._conn.fetch(query, *args)
    except asyncpg.PostgresError as e:
        raise _map_asyncpg_exception(e)
    except asyncpg.InterfaceError as e:
        raise InterfaceError(str(e)) from e
```

### Rationale

1. **Consistent Exception API**: Users can catch same exception types regardless of sync vs async:
   ```python
   # Sync
   try:
       cursor.execute("INSERT ...")
   except ducklingaling.IntegrityError:
       handle_constraint_violation()

   # Async
   try:
       await conn.execute("INSERT ...")
   except ducklingaling.IntegrityError:
       handle_constraint_violation()
   ```

2. **DB-API 2.0 Compliance**: Sync API must have these exception types for PEP 249 compliance. Extending them to async API provides consistency.

3. **Preserve Original Exception**: Using `from exc` preserves the exception chain for debugging. Users can access original asyncpg exception if needed.

4. **PostgreSQL Error Codes**: Enhance exceptions with PostgreSQL SQLSTATE codes:
   ```python
   class DatabaseError(Error):
       def __init__(self, message: str, sqlstate: Optional[str] = None):
           super().__init__(message)
           self.sqlstate = sqlstate
   ```
   asyncpg provides these via `exc.sqlstate` attribute.

5. **Rich Error Context**: Include query, parameters, and connection info in error messages:
   ```python
   raise ProgrammingError(
       f"Syntax error in query: {query}\n"
       f"Error: {exc.message}\n"
       f"Position: {exc.position}"
   ) from exc
   ```

### Alternatives Considered

1. **Expose asyncpg Exceptions Directly**: Rejected because:
   - Leaks implementation detail (what if we switch from asyncpg?)
   - Inconsistent with sync API (psycopg2 exceptions)
   - Users would need to import asyncpg to catch exceptions

2. **Separate Exception Hierarchies**: Different exceptions for sync vs async. Rejected because:
   - Forces users to remember two different sets
   - Makes it harder to write code that works with both APIs
   - No real benefit

3. **Minimal Exceptions**: Just `DucklingalingError` as base. Rejected because:
   - DB-API 2.0 requires specific exception types
   - Users can't selectively catch (e.g., only integrity errors)
   - Less informative

4. **Subclass asyncpg Exceptions**: Make our exceptions inherit from asyncpg. Rejected because:
   - Creates tight coupling to asyncpg
   - Doesn't help sync API
   - Weird inheritance for non-asyncpg errors

---

## 6. Context Manager Patterns for Async Connections

### Decision

**Implement full async context manager support** at multiple levels:

**Level 1: Connection Context Manager**
```python
async with ducklingaling.aio.connect(dsn) as conn:
    await conn.fetch("SELECT * FROM users")
# Connection automatically closed on exit
```

**Level 2: Transaction Context Manager**
```python
conn = await ducklingaling.aio.connect(dsn)
async with conn.transaction():
    await conn.execute("INSERT INTO users VALUES ($1)", name)
    await conn.execute("UPDATE stats SET count = count + 1")
# Auto-commit on success, auto-rollback on exception
```

**Level 3: Pool Context Manager**
```python
pool = await AsyncConnectionPool.create(dsn)
async with pool.acquire() as conn:
    await conn.fetch("SELECT * FROM users")
# Connection automatically released back to pool
```

**Level 4: Nested Transactions (Savepoints)**
```python
async with conn.transaction():
    await conn.execute("INSERT INTO users VALUES ($1)", name)
    async with conn.transaction():  # Creates SAVEPOINT
        await conn.execute("INSERT INTO logs VALUES ($1)", log_entry)
    # Savepoint released or rolled back
# Outer transaction committed
```

### Implementation

```python
class AsyncConnection:
    async def __aenter__(self) -> "AsyncConnection":
        # Connection already established in connect()
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb) -> None:
        try:
            await self.close()
        except Exception:
            # Log but don't raise - exit exceptions take precedence
            pass

class AsyncTransaction:
    def __init__(self, conn: AsyncConnection):
        self._conn = conn
        self._managed = False

    async def __aenter__(self) -> "AsyncTransaction":
        await self.start()
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb) -> None:
        if exc_type is None:
            await self.commit()
        else:
            await self.rollback()

    async def start(self) -> None:
        await self._conn.execute("BEGIN")
        self._managed = True

    async def commit(self) -> None:
        if self._managed:
            await self._conn.execute("COMMIT")
            self._managed = False

    async def rollback(self) -> None:
        if self._managed:
            await self._conn.execute("ROLLBACK")
            self._managed = False
```

### Rationale

1. **Resource Safety**: Context managers ensure connections and transactions are properly cleaned up even if exceptions occur. This is critical for async code where it's easy to forget cleanup.

2. **Pythonic**: `async with` is the standard Python pattern for async resource management. Users expect this.

3. **Transaction Safety**: Auto-commit on success, auto-rollback on error is the safest default:
   ```python
   async with conn.transaction():
       await do_operation1()
       await do_operation2()  # If this raises, auto-rollback
   ```

4. **Savepoint Support**: Nested transactions (savepoints) allow partial rollbacks:
   ```python
   async with conn.transaction():
       await critical_operation()
       try:
           async with conn.transaction():  # SAVEPOINT
               await risky_operation()
       except Exception:
           pass  # Rolled back to savepoint, can continue
       await final_operation()
   ```

5. **Explicit Alternative**: Users who want manual control can skip context managers:
   ```python
   conn = await ducklingaling.aio.connect(dsn)
   await conn.execute("BEGIN")
   try:
       await conn.execute("INSERT ...")
       await conn.execute("COMMIT")
   except:
       await conn.execute("ROLLBACK")
       raise
   finally:
       await conn.close()
   ```

### Alternatives Considered

1. **No Context Managers**: Force manual close/commit. Rejected because:
   - Easy to leak connections
   - Not Pythonic for async code
   - Every user would implement their own context managers

2. **Only Connection Context Manager**: No transaction context manager. Rejected because:
   - Transaction scope is common pattern
   - Manual BEGIN/COMMIT is error-prone
   - Missing benefit of auto-rollback on exception

3. **Auto-Transaction**: Every connection has implicit transaction. Rejected because:
   - Some operations don't need transactions
   - Surprising behavior (autocommit vs explicit)
   - Doesn't match PostgreSQL default

4. **Separate Connect and Context**: `connect()` returns connection, separate `connect_ctx()` returns context manager. Rejected because:
   - Connection itself can be context manager
   - Extra API surface for same functionality
   - Confusing which to use when

---

## Summary of Recommendations

### Key Decisions

1. **Dual API Strategy**: Separate `ducklingaling` (sync, DB-API 2.0) and `ducklingaling.aio` (async, asyncpg-style)

2. **No Cursor for Async**: Follow asyncpg pattern - methods directly on connection (fetch, fetchrow, fetchval, execute)

3. **Built-in Pool**: Wrap asyncpg's `create_pool()` with thin abstraction for consistency

4. **Unified Exceptions**: Single exception hierarchy for both sync and async, mapping asyncpg exceptions

5. **Full Context Manager Support**: Connection, transaction, pool acquisition, and nested transactions all support `async with`

### API Surface

**Async Module** (`ducklingaling.aio`):
```python
# Connection
async def connect(dsn: str, **kwargs) -> AsyncConnection

class AsyncConnection:
    async def fetch(query, *args) -> list[Record]
    async def fetchrow(query, *args) -> Optional[Record]
    async def fetchval(query, *args, column=0) -> Any
    async def execute(query, *args) -> str
    def transaction() -> AsyncTransaction
    async def close()

# Pool
class AsyncConnectionPool:
    @staticmethod
    async def create(dsn, min_size=10, max_size=10) -> AsyncConnectionPool
    async def acquire() -> AsyncConnection
    async def release(conn)
    async def close()
    async def fetch(query, *args) -> list[Record]  # Convenience

# Exceptions (shared with sync)
class Error(Exception)
class InterfaceError(Error)
class DatabaseError(Error)
class DataError(DatabaseError)
class OperationalError(DatabaseError)
class IntegrityError(DatabaseError)
class InternalError(DatabaseError)
class ProgrammingError(DatabaseError)
class NotSupportedError(DatabaseError)
```

### Performance Characteristics

Based on asyncpg benchmarks and design:

- **Connection Creation**: ~1-5ms on localhost
- **Simple Query**: ~0.1-0.5ms (includes parsing, execution, result fetch)
- **Pooled Connection Acquire**: ~0.01-0.05ms (from warm pool)
- **Transaction Overhead**: ~0.05ms for BEGIN + COMMIT
- **Memory**: Records are C structs, very efficient (~40 bytes base + field data)

### Testing Strategy

1. **Unit Tests**: Mock asyncpg, test exception mapping, context managers
2. **Integration Tests**: Real DuckDBLayer server, test queries, transactions, pooling
3. **DB-API Compliance**: Test suite for PEP 249 (sync API only)
4. **Async Patterns**: Test concurrent operations, pool exhaustion, cancellation
5. **Type Checking**: mypy strict mode on all code

### Migration Path

Users of other libraries can migrate gradually:

**From psycopg2 (sync to sync)**:
```python
# Old: psycopg2
import psycopg2
conn = psycopg2.connect("postgresql://...")
cursor = conn.cursor()

# New: ducklingaling (minimal changes)
import ducklingaling
conn = ducklingaling.connect("postgresql://...")
cursor = conn.cursor()
```

**From aiopg (async DB-API to asyncpg-style)**:
```python
# Old: aiopg
async with aiopg.connect(dsn) as conn:
    async with conn.cursor() as cur:
        await cur.execute("SELECT * FROM users")
        rows = await cur.fetchall()

# New: ducklingaling.aio (simpler)
async with ducklingaling.aio.connect(dsn) as conn:
    rows = await conn.fetch("SELECT * FROM users")
```

**From raw asyncpg**:
```python
# Old: asyncpg
import asyncpg
conn = await asyncpg.connect("postgresql://...")

# New: ducklingaling.aio (nearly identical)
from ducklingaling.aio import connect
conn = await connect("postgresql://...")
```

---

## References

- **PEP 249**: Python Database API Specification v2.0
- **asyncpg Documentation**: https://magicstack.github.io/asyncpg/
- **asyncpg GitHub**: https://github.com/MagicStack/asyncpg
- **psycopg2 Documentation**: https://www.psycopg.org/docs/
- **PEP 492**: Coroutines with async and await syntax
- **PostgreSQL Wire Protocol**: https://www.postgresql.org/docs/current/protocol.html

---

## Open Questions

1. **Type Hints for Records**: Should we create TypedDict for specific tables or use generic Record type?
   - **Recommendation**: Generic Record[str, Any] for MVP. Users can use mypy plugins for table-specific types later.

2. **Prepared Statement Caching**: Expose asyncpg's prepared statement API?
   - **Recommendation**: No for MVP. asyncpg auto-caches. Advanced users can access via `conn._conn.prepare()` if needed.

3. **Copy Protocol**: Support PostgreSQL COPY for bulk operations?
   - **Recommendation**: Yes, but as separate methods `copy_from_table()`, `copy_to_table()`. Common for data loading.

4. **Listen/Notify**: Support PostgreSQL pub/sub?
   - **Recommendation**: Not for MVP (spec says out of scope). Can add in v2 if users request.

5. **Connection String Format**: Support both PostgreSQL DSN and kwargs?
   - **Recommendation**: Both. DSN for simplicity, kwargs for programmatic construction:
     ```python
     await connect("postgresql://user:pass@host/db")
     await connect(host="localhost", port=5432, user="admin", password="secret", database="main")
     ```
