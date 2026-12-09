# Feature Specification: ducklingaling Python Client Library

**Feature Branch**: `003-python-library`
**Created**: 2025-12-16
**Status**: Draft
**Input**: User description: "I'd like to add python library/interface for this layer to interact with is that possible? what would that look like"

## Clarifications

### Session 2025-12-16

- Q: What should the library be named? → A: ducklingaling
- Q: Implementation approach (thin wrapper vs native protocol)? → A: Hybrid - wrapper around psycopg2/asyncpg for MVP (P1-P2), native implementation later if performance needs dictate
- Q: DB-API 2.0 compliance level? → A: Full DB-API 2.0 compliance (Connection, Cursor, standard methods, exception hierarchy)

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Connect and Query Data (Priority: P1)

A Python developer wants to connect to DuckDBLayer from their Python application and execute SQL queries to analyze data stored in Parquet files. They should be able to use familiar Pythonic patterns similar to standard database libraries.

**Why this priority**: This is the core functionality - without the ability to connect and query, the library has no value. Every other feature depends on this working correctly.

**Independent Test**: Can be fully tested by connecting to a running DuckDBLayer instance, executing a SELECT query, and verifying the results are returned as expected Python data structures.

**Acceptance Scenarios**:

1. **Given** a running DuckDBLayer server and valid credentials, **When** a developer creates a connection using the Python library, **Then** the connection is established successfully and ready for queries
2. **Given** an active connection, **When** a developer executes a SELECT query, **Then** results are returned as an iterable of rows with appropriate Python types
3. **Given** an active connection, **When** a developer executes a query with parameters, **Then** parameters are properly bound and the query executes safely

---

### User Story 2 - Write Data Operations (Priority: P2)

A data engineer wants to insert, update, and delete data through the Python library, with proper transaction support and error handling.

**Why this priority**: After reading data, writing is the next essential operation. Many analytical workflows involve ETL processes that need to write data.

**Independent Test**: Can be tested by inserting rows, verifying they appear in subsequent queries, updating them, and confirming changes persist.

**Acceptance Scenarios**:

1. **Given** an active connection, **When** a developer executes an INSERT statement, **Then** the data is persisted and the affected row count is returned
2. **Given** an active connection with a transaction started, **When** a developer executes multiple statements and commits, **Then** all changes are atomically applied
3. **Given** an active connection with a transaction started, **When** a developer executes statements and rolls back, **Then** no changes are persisted

---

### User Story 3 - DataFrame Integration (Priority: P3)

A data scientist wants to query DuckDBLayer and receive results directly as pandas DataFrames, and also wants to insert data from DataFrames into tables.

**Why this priority**: DataFrame integration is a quality-of-life feature that significantly improves the developer experience for data science workflows, but the core functionality can work without it.

**Independent Test**: Can be tested by executing a query with `.to_dataframe()` and verifying the result is a valid pandas DataFrame with correct column types.

**Acceptance Scenarios**:

1. **Given** an active connection, **When** a developer executes a query with DataFrame output requested, **Then** results are returned as a pandas DataFrame with appropriate dtypes
2. **Given** an active connection and a pandas DataFrame, **When** a developer calls an insert method with the DataFrame, **Then** all rows are inserted into the specified table
3. **Given** a query with NULL values, **When** results are converted to DataFrame, **Then** NULLs are properly represented as pandas NA values

---

### User Story 4 - Connection Pooling (Priority: P4)

An application developer building a web service wants to efficiently manage multiple database connections using a connection pool to handle concurrent requests.

**Why this priority**: Connection pooling improves performance for production applications but is not required for basic functionality or development use cases.

**Independent Test**: Can be tested by creating a pool, acquiring multiple connections concurrently, executing queries, and verifying connections are reused.

**Acceptance Scenarios**:

1. **Given** a configured connection pool, **When** multiple threads request connections simultaneously, **Then** connections are provided without blocking beyond pool capacity
2. **Given** an exhausted connection pool, **When** a connection is returned, **Then** waiting requests receive the freed connection
3. **Given** a connection pool, **When** connections are idle beyond a timeout, **Then** they are automatically cleaned up

---

### User Story 5 - Async Support (Priority: P5)

A developer building an async Python application wants to use the library with asyncio for non-blocking database operations.

**Why this priority**: Async support enables modern Python applications but adds complexity. The synchronous API covers most use cases.

**Independent Test**: Can be tested by creating an async connection, executing queries with `await`, and verifying event loop integration works correctly.

**Acceptance Scenarios**:

1. **Given** an async context, **When** a developer creates an async connection, **Then** the connection process does not block the event loop
2. **Given** an async connection, **When** a developer awaits a query, **Then** results are returned without blocking other coroutines

---

### User Story 6 - DuckLake Integration (Priority: P2)

A data engineer wants to access DuckLake-specific features through the Python library, including catalog management, time travel queries, change data feed (CDC), and maintenance operations.

**Why this priority**: DuckLake features are core differentiators of DuckDBLayer. While basic SQL works without them, full value requires exposing these capabilities through a Pythonic API.

**Independent Test**: Can be tested by attaching a catalog, making writes, querying snapshots, and using `table_changes()` to track what changed.

**Acceptance Scenarios**:

1. **Given** a DuckLake catalog path, **When** a developer calls `attach_catalog()`, **Then** the DuckLake extension is loaded and catalog attached
2. **Given** a table with multiple snapshots, **When** a developer calls `table_changes(table, start, end)`, **Then** all changes are returned with change_type (insert/delete/update_preimage/update_postimage)
3. **Given** a table with history, **When** a developer calls `query_at_version(table, version)`, **Then** data as it existed at that snapshot version is returned
4. **Given** an active connection, **When** a developer calls `list_snapshots()`, **Then** all snapshot metadata (id, timestamp, table_count) is returned
5. **Given** an active connection, **When** a developer calls `checkpoint()` or maintenance methods, **Then** DuckLake maintenance procedures execute successfully

---

### Edge Cases

- What happens when the server is unreachable? (Connection should timeout with clear error message)
- How does the library handle server-initiated disconnection during a query? (Raise appropriate exception, allow reconnection)
- What happens when query results exceed available memory? (Support streaming/chunked results)
- How are DuckDB-specific types (e.g., HUGEINT, LIST, STRUCT) mapped to Python? (Use appropriate Python types or custom wrapper classes)
- What happens when credentials are invalid? (Clear authentication error before any query attempt)
- How does the library handle network interruption mid-transaction? (Transaction automatically rolled back, exception raised)

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Library MUST provide a fully DB-API 2.0 compliant (PEP 249) interface that connects to DuckDBLayer using PostgreSQL wire protocol
- **FR-002**: Library MUST support username/password authentication compatible with DuckDBLayer's auth methods (cleartext, MD5, SCRAM-SHA-256)
- **FR-003**: Library MUST execute SQL queries and return results with proper Python type mapping
- **FR-004**: Library MUST support parameterized queries to prevent SQL injection
- **FR-005**: Library MUST provide transaction control (begin, commit, rollback)
- **FR-006**: Library MUST properly handle connection lifecycle (open, close, context managers)
- **FR-007**: Library MUST convert PostgreSQL types to appropriate Python types (int, float, str, bool, datetime, etc.)
- **FR-008**: Library MUST raise descriptive exceptions for connection, authentication, and query errors
- **FR-009**: Library MUST support fetching results in configurable batch sizes for large result sets
- **FR-010**: Library SHOULD provide optional pandas DataFrame integration for query results
- **FR-011**: Library SHOULD provide optional connection pooling for multi-threaded applications
- **FR-012**: Library SHOULD provide an async API for asyncio applications
- **FR-013**: Library MUST be installable via `pip install ducklingaling` from PyPI or a wheel file
- **FR-014**: Library MUST work with Python 3.9 and above
- **FR-015**: Library MUST provide type hints for IDE autocompletion and static type checking
- **FR-016**: Library MUST provide DuckLake catalog management methods (attach_catalog, detach_catalog, use_catalog)
- **FR-017**: Library MUST provide DuckLake snapshot methods (list_snapshots, get_current_snapshot)
- **FR-018**: Library MUST provide DuckLake time travel methods (query_at_version, query_at_timestamp)
- **FR-019**: Library MUST provide DuckLake change data feed via table_changes() returning change_type for each row
- **FR-020**: Library MUST provide DuckLake maintenance methods (checkpoint, expire_snapshots, cleanup_files, etc.)
- **FR-021**: Library MUST provide metadata introspection methods (list_tables, list_views, describe_table, list_schemas, list_extensions)
- **FR-022**: Library SHOULD provide S3 configuration methods (configure_s3, create_s3_secret)
- **FR-023**: Library SHOULD provide extension management methods (install_extension, load_extension)

### Key Entities

- **Connection**: Represents an active connection to DuckDBLayer; manages authentication state, transaction state, and query execution; inherits from DuckLakeMixin
- **Cursor**: Provides query execution interface with methods for fetching results (fetchone, fetchall, fetchmany)
- **ConnectionPool**: Manages a pool of reusable connections with configurable min/max sizes and timeout behavior
- **QueryResult**: Encapsulates query results including column metadata, rows, and affected row count
- **DuckLakeMixin**: Mixin class providing DuckLake-specific methods for catalog management, snapshots, time travel, change tracking, metadata introspection, and maintenance
- **Exception Hierarchy**: DB-API 2.0 compliant exceptions - Error (base), DatabaseError, InterfaceError, DataError, OperationalError, IntegrityError, InternalError, ProgrammingError, NotSupportedError

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Developers can install the library and execute their first query within 5 minutes using the quickstart documentation
- **SC-002**: Library connects and executes a simple SELECT query within 100ms on localhost (excluding network latency)
- **SC-003**: Library successfully maps all DuckDB/PostgreSQL standard types to Python equivalents without data loss
- **SC-004**: Memory usage for streaming large result sets stays bounded regardless of total result size
- **SC-005**: Connection pool maintains stable connection count under sustained concurrent load (no connection leaks)
- **SC-006**: All public APIs have complete type hints that pass mypy strict mode
- **SC-007**: Library handles 100 concurrent connections without deadlocks or resource exhaustion
- **SC-008**: Error messages include sufficient context to diagnose connection, authentication, and query issues without accessing server logs

## Assumptions

- DuckDBLayer server is running and accessible over TCP
- Standard PostgreSQL wire protocol is sufficient (no DuckDB-specific extensions to the wire protocol)
- Users have basic familiarity with Python database interfaces (DB-API 2.0 patterns)
- pandas is an optional dependency; core functionality works without it
- asyncio support follows patterns established by asyncpg for consistency with ecosystem
- MVP implementation wraps psycopg2 (sync) and asyncpg (async) for battle-tested protocol handling; native protocol implementation may be added later if performance requirements dictate

## Out of Scope

- Direct embedding of DuckDB engine (this is a client library for the DuckDBLayer server)
- ORM functionality (users can use SQLAlchemy with the library as a driver)
- GUI tools or CLI interface (library is programmatic only)
- Automatic schema migration tools
- Query building DSL (users write SQL directly)
