# Implementation Tasks: ducklingaling Python Client Library

> Generated from spec.md, data-model.md, plan.md, and contract stubs
> Feature: 003-python-library

## Task Legend

- `[TaskID]` - Unique identifier (T001, T002, etc.)
- `[P1-P5]` - Priority level matching user story
- `[US#]` - Associated user story
- `[DEP: T###]` - Task dependencies
- `||` - Tasks can run in parallel

---

## Phase 1: Project Setup

**Goal**: Initialize Python package structure with modern tooling

- [x] T001 [P1] Create `python/` directory and `pyproject.toml` with Hatchling build system
  - Include project metadata, Python 3.9+ requirement
  - Define dependencies: psycopg2-binary (required), asyncpg (optional), pandas (optional)
  - Configure optional extras: `[async]`, `[pandas]`, `[all]`
  - Path: `python/pyproject.toml`

- [x] T002 [P1] [DEP: T001] Create package structure `src/ducklingaling/`
  - Create `__init__.py` with module-level exports
  - Add `py.typed` marker for PEP 561 compliance
  - Path: `python/src/ducklingaling/__init__.py`, `python/src/ducklingaling/py.typed`

- [x] T003 [P1] [DEP: T001] Configure development tooling
  - Add pytest, pytest-asyncio to dev dependencies
  - Configure mypy strict mode in pyproject.toml
  - Add ruff configuration for linting
  - Path: `python/pyproject.toml`

---

## Phase 2: Foundational Components (Blocking)

**Goal**: Build exception hierarchy and type system that all other components depend on

### T004-T005 can run in parallel ||

- [x] T004 [P1] Implement DB-API 2.0 exception hierarchy
  - `Error` base class
  - `InterfaceError`, `DatabaseError` (both inherit Error)
  - `DataError`, `OperationalError`, `IntegrityError`, `InternalError`, `ProgrammingError`, `NotSupportedError` (inherit DatabaseError)
  - Include psycopg2 error code mapping
  - Path: `python/src/ducklingaling/exceptions.py`

- [x] T005 [P1] Implement type system and type objects
  - DB-API 2.0 type objects: `STRING`, `BINARY`, `NUMBER`, `DATETIME`, `ROWID`
  - Type constructors: `Date`, `Time`, `Timestamp`, `DateFromTicks`, `TimeFromTicks`, `TimestampFromTicks`, `Binary`
  - PostgreSQL OID to Python type mapping table
  - Path: `python/src/ducklingaling/types.py`

- [x] T006 [P1] [DEP: T004, T005] Update `__init__.py` with module-level attributes
  - `apilevel = "2.0"`
  - `threadsafety = 2`
  - `paramstyle = "pyformat"`
  - Export all exceptions and type objects
  - Path: `python/src/ducklingaling/__init__.py`

---

## Phase 3: US1 - Connect and Query Data [P1 MVP]

**Story Goal**: As a developer, I can connect to DuckDBLayer and execute read queries using familiar Python database patterns

**Success Criteria**: SC-001 (connect and query), SC-002 (DB-API cursor), SC-006 (type hints)

### Connection Implementation

- [x] T007 [P1] [US1] [DEP: T004] Implement `Connection` class wrapping psycopg2
  - Constructor accepting host, port, database, user, password
  - `close()` method with proper cleanup
  - `closed` property
  - Context manager (`__enter__`, `__exit__`) with auto-close
  - Path: `python/src/ducklingaling/connection.py`

- [x] T008 [P1] [US1] [DEP: T007] Add `cursor()` factory method to Connection
  - Returns new Cursor instance bound to connection
  - Track open cursors for cleanup
  - Path: `python/src/ducklingaling/connection.py`

### Cursor Implementation

- [x] T009 [P1] [US1] [DEP: T004, T005] Implement `Cursor` class wrapping psycopg2.cursor
  - `description` property (7-tuple per DB-API 2.0)
  - `rowcount` property
  - `arraysize` attribute (default 1)
  - `close()` method
  - Context manager support
  - Path: `python/src/ducklingaling/cursor.py`

- [x] T010 [P1] [US1] [DEP: T009] Implement `execute()` and `executemany()`
  - `execute(operation, parameters=None)` - single query
  - `executemany(operation, seq_of_parameters)` - batch execution
  - Parameter style: `%s` positional, `%(name)s` named
  - Wrap psycopg2 exceptions into ducklingaling exceptions
  - Path: `python/src/ducklingaling/cursor.py`

- [x] T011 [P1] [US1] [DEP: T010] Implement fetch methods
  - `fetchone()` - single row or None
  - `fetchmany(size=None)` - uses arraysize if size not provided
  - `fetchall()` - all remaining rows
  - Return tuples for rows
  - Path: `python/src/ducklingaling/cursor.py`

- [x] T012 [P1] [US1] [DEP: T011] Implement iterator protocol
  - `__iter__` returning self
  - `__next__` delegating to fetchone()
  - Support `for row in cursor:` pattern
  - Path: `python/src/ducklingaling/cursor.py`

### Module-Level connect()

- [x] T013 [P1] [US1] [DEP: T007] Implement module-level `connect()` function
  - Accept connection parameters as kwargs
  - Return Connection instance
  - Export from `__init__.py`
  - Path: `python/src/ducklingaling/__init__.py`

### US1 Tests

- [ ] T014 [P1] [US1] [DEP: T013] Write connection tests
  - Test successful connection
  - Test connection with invalid credentials (expect OperationalError)
  - Test context manager cleanup
  - Test double-close is safe
  - Path: `python/tests/test_connection.py`

- [ ] T015 [P1] [US1] [DEP: T011] Write cursor query tests
  - Test SELECT with fetchone/fetchmany/fetchall
  - Test description attribute after query
  - Test parameterized queries (positional and named)
  - Test empty result set
  - Test iterator protocol
  - Path: `python/tests/test_cursor.py`

---

## Phase 4: US2 - Write Data Operations [P2]

**Story Goal**: As a developer, I can insert, update, and delete data with proper transaction support

**Success Criteria**: SC-003 (write operations), SC-004 (transactions)

- [x] T016 [P2] [US2] [DEP: T007] Implement transaction control on Connection
  - `commit()` method
  - `rollback()` method
  - `autocommit` property (get/set)
  - Path: `python/src/ducklingaling/connection.py`

- [ ] T017 [P2] [US2] [DEP: T016] Add convenience execute methods to Connection
  - `execute(operation, parameters=None)` - creates cursor, executes, returns cursor
  - `executemany(operation, seq_of_parameters)` - batch convenience
  - Path: `python/src/ducklingaling/connection.py`

- [ ] T018 [P2] [US2] [DEP: T010] Ensure Cursor handles INSERT/UPDATE/DELETE
  - Verify rowcount is set correctly after write operations
  - Test with RETURNING clause
  - Path: `python/src/ducklingaling/cursor.py`

- [ ] T019 [P2] [US2] [DEP: T017] Write transaction tests
  - Test commit persists changes
  - Test rollback reverts changes
  - Test autocommit mode
  - Test transaction with context manager (rollback on exception)
  - Path: `python/tests/test_transactions.py`

- [ ] T020 [P2] [US2] [DEP: T018] Write write operation tests
  - Test INSERT with rowcount
  - Test UPDATE with rowcount
  - Test DELETE with rowcount
  - Test INSERT...RETURNING
  - Test executemany batch insert
  - Path: `python/tests/test_write_operations.py`

---

## Phase 5: US3 - DataFrame Integration [P3]

**Story Goal**: As a data analyst, I can convert query results to pandas DataFrames for analysis

**Success Criteria**: SC-005 (DataFrame conversion)

- [x] T021 [P3] [US3] [DEP: T011] Implement `_pandas.py` module
  - Lazy import of pandas (raise ImportError with helpful message if missing)
  - `fetch_dataframe(cursor)` function - converts cursor results to DataFrame
  - Use cursor.description for column names
  - Path: `python/src/ducklingaling/_pandas.py`

- [x] T022 [P3] [US3] [DEP: T021] Add `fetchdf()` method to Cursor
  - Returns pandas DataFrame
  - Raises ImportError if pandas not installed
  - Path: `python/src/ducklingaling/cursor.py`

- [x] T023 [P3] [US3] [DEP: T017, T021] Add `execute_df()` convenience to Connection
  - Executes query and returns DataFrame directly
  - Path: `python/src/ducklingaling/connection.py`

- [ ] T024 [P3] [US3] [DEP: T022] Write DataFrame integration tests
  - Test fetchdf() returns DataFrame with correct columns
  - Test empty result returns empty DataFrame
  - Test type preservation (dates, numbers, strings)
  - Test ImportError when pandas missing (mock import)
  - Path: `python/tests/test_pandas.py`

---

## Phase 6: US4 - Connection Pooling [P4]

**Story Goal**: As a developer building web services, I can efficiently manage database connections with pooling

**Success Criteria**: SC-007 (connection pooling)

- [x] T025 [P4] [US4] [DEP: T007] Implement `ConnectionPool` class
  - Constructor: `minconn`, `maxconn`, connection parameters
  - Thread-safe using `threading.Lock` and `queue.Queue`
  - Path: `python/src/ducklingaling/pool.py`

- [x] T026 [P4] [US4] [DEP: T025] Implement pool connection lifecycle
  - `getconn()` - get connection from pool (block if exhausted until timeout)
  - `putconn(conn)` - return connection to pool
  - `closeall()` - close all connections
  - Path: `python/src/ducklingaling/pool.py`

- [x] T027 [P4] [US4] [DEP: T026] Add context manager for pool connections
  - `pool.connection()` returns context manager
  - Auto-returns connection on exit
  - Rolls back on exception
  - Path: `python/src/ducklingaling/pool.py`

- [ ] T028 [P4] [US4] [DEP: T025] Add module-level `create_pool()` function
  - Factory function for ConnectionPool
  - Export from `__init__.py`
  - Path: `python/src/ducklingaling/__init__.py`

- [ ] T029 [P4] [US4] [DEP: T027] Write connection pool tests
  - Test pool respects min/max connections
  - Test concurrent access from multiple threads
  - Test connection reuse
  - Test pool exhaustion behavior
  - Test closeall() cleanup
  - Path: `python/tests/test_pool.py`

---

## Phase 7: US5 - Async Support [P5]

**Story Goal**: As a developer building async applications, I can use non-blocking database operations

**Success Criteria**: SC-008 (async operations)

### Async Foundation

- [x] T030 [P5] [US5] [DEP: T004] Create `_async/` subpackage
  - Create `_async/__init__.py`
  - Import guards for asyncpg (raise ImportError if missing)
  - Path: `python/src/ducklingaling/_async/__init__.py`

- [x] T031 [P5] [US5] [DEP: T030] Implement async exception mapping
  - Map asyncpg exceptions to ducklingaling exception hierarchy
  - Decorator/utility for wrapping async calls
  - Path: `python/src/ducklingaling/_async/__init__.py`

### AsyncConnection

- [x] T032 [P5] [US5] [DEP: T031] Implement `AsyncConnection` class
  - Wrap asyncpg.Connection
  - `close()` async method
  - `async with` context manager support
  - Path: `python/src/ducklingaling/_async/connection.py`

- [x] T033 [P5] [US5] [DEP: T032] Implement asyncpg-style query methods on AsyncConnection
  - `fetch(query, *args)` - returns list of Record
  - `fetchrow(query, *args)` - returns single Record or None
  - `fetchval(query, *args, column=0)` - returns single value
  - `execute(query, *args)` - returns status string
  - Parameter style: `$1, $2, $3`
  - Path: `python/src/ducklingaling/_async/connection.py`

### AsyncCursor (Optional DB-API-like interface)

- [x] T034 [P5] [US5] [DEP: T032] Implement `AsyncCursor` class
  - Provides cursor-like interface over asyncpg results
  - `execute()`, `fetchone()`, `fetchmany()`, `fetchall()` as async methods
  - `description` property
  - Path: `python/src/ducklingaling/_async/cursor.py`

### Async Transactions

- [x] T035 [P5] [US5] [DEP: T032] Implement `AsyncTransaction` class
  - `start()`, `commit()`, `rollback()` async methods
  - `async with` context manager (commit on success, rollback on exception)
  - Path: `python/src/ducklingaling/_async/connection.py`

- [x] T036 [P5] [US5] [DEP: T035] Add `transaction()` method to AsyncConnection
  - Returns AsyncTransaction bound to connection
  - Path: `python/src/ducklingaling/_async/connection.py`

### Async Connection Pooling

- [ ] T037 [P5] [US5] [DEP: T032] Implement `AsyncConnectionPool`
  - Wrap asyncpg.create_pool()
  - `acquire()` async method
  - `release(conn)` method
  - `close()` async method
  - Path: `python/src/ducklingaling/_async/pool.py`

- [ ] T038 [P5] [US5] [DEP: T037] Add async pool context manager
  - `async with pool.acquire() as conn:` pattern
  - Path: `python/src/ducklingaling/_async/pool.py`

### Async Module Exports

- [ ] T039 [P5] [US5] [DEP: T032, T037] Implement async module-level functions
  - `async def connect(...)` - returns AsyncConnection
  - `async def create_pool(...)` - returns AsyncConnectionPool
  - Path: `python/src/ducklingaling/_async/__init__.py`

- [ ] T040 [P5] [US5] [DEP: T039] Export async API from `ducklingaling.aio`
  - Create `aio.py` that re-exports from `_async`
  - Or configure `_async` as `aio` submodule
  - Path: `python/src/ducklingaling/aio.py`

### Async Tests

- [ ] T041 [P5] [US5] [DEP: T033] Write async connection tests
  - Test async connect and close
  - Test fetch/fetchrow/fetchval
  - Test async context manager
  - Path: `python/tests/test_async_connection.py`

- [ ] T042 [P5] [US5] [DEP: T036] Write async transaction tests
  - Test commit and rollback
  - Test context manager behavior
  - Path: `python/tests/test_async_transactions.py`

- [ ] T043 [P5] [US5] [DEP: T038] Write async pool tests
  - Test pool acquire/release
  - Test concurrent async operations
  - Test pool cleanup
  - Path: `python/tests/test_async_pool.py`

---

## Phase 8: Polish & Cross-Cutting

**Goal**: Documentation, type stubs validation, and integration testing

### T044-T046 can run in parallel ||

- [ ] T044 [P1] [DEP: T006] Validate type hints with mypy strict mode
  - Run `mypy --strict src/ducklingaling`
  - Fix any type errors
  - Path: all `.py` files

- [ ] T045 [P2] [DEP: T020] Create integration test suite
  - End-to-end test against running DuckDBLayer
  - Test full workflow: connect, create table, insert, query, close
  - Path: `python/tests/integration/test_full_workflow.py`

- [ ] T046 [P3] [DEP: T024] Add DataFrame integration test
  - Test with real DuckDBLayer and pandas
  - Verify type fidelity through round-trip
  - Path: `python/tests/integration/test_pandas_integration.py`

- [ ] T047 [P4] [DEP: T029, T043] Add stress tests for pooling
  - Test sync pool under concurrent load
  - Test async pool under concurrent load
  - Verify no connection leaks
  - Path: `python/tests/stress/test_pool_stress.py`

---

## Parallel Execution Opportunities

The following task groups can be executed in parallel:

1. **Phase 2**: T004 || T005 (exceptions and types)
2. **Phase 3**: T014 || T015 (connection and cursor tests) after T013
3. **Phase 4**: T019 || T020 (transaction and write tests) after T018
4. **Phase 7**: T041 || T042 || T043 (async tests) after respective implementations
5. **Phase 8**: T044 || T045 || T046 (polish tasks)

---

## Summary

| Phase | User Story | Tasks | Priority |
|-------|------------|-------|----------|
| 1 | Setup | T001-T003 | P1 |
| 2 | Foundational | T004-T006 | P1 |
| 3 | US1: Connect & Query | T007-T015 | P1 |
| 4 | US2: Write Operations | T016-T020 | P2 |
| 5 | US3: DataFrame | T021-T024 | P3 |
| 6 | US4: Connection Pool | T025-T029 | P4 |
| 7 | US5: Async Support | T030-T043 | P5 |
| 8 | Polish | T044-T047 | Mixed |

**Total Tasks**: 47
**Critical Path**: T001 → T002 → T004/T005 → T006 → T007 → T009 → T010 → T011 → T013 (MVP complete)
