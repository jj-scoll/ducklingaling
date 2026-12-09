"""
Type stubs for ducklingaling.async_ - Async/await interface.

Provides async/await support for asyncio applications using DuckDBLayer.
"""

from __future__ import annotations

from types import TracebackType
from typing import Any, AsyncContextManager, AsyncGenerator, Awaitable, Literal, Sequence, Type, TypeVar, overload

_T = TypeVar("_T")
_AsyncCursorT = TypeVar("_AsyncCursorT", bound="AsyncCursor")

# Type alias for column description
ColumnDescription = tuple[
    str,  # name
    int,  # type_code
    int | None,  # display_size
    int | None,  # internal_size
    int | None,  # precision
    int | None,  # scale
    bool | None,  # null_ok
]

# Async connection function
async def connect(
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float | None = None,
    *,
    application_name: str | None = None,
    server_settings: dict[str, str] | None = None,
    command_timeout: float | None = None,
    **kwargs: Any,
) -> AsyncConnection:
    """
    Create a new async database connection.

    Args:
        host: Server hostname or IP address
        port: Server port number
        database: Database name
        user: Username for authentication
        password: Password for authentication
        timeout: Connection timeout in seconds
        application_name: Application name for server logs
        server_settings: Server configuration parameters
        command_timeout: Default timeout for commands
        **kwargs: Additional connection parameters

    Returns:
        A new AsyncConnection object

    Raises:
        InterfaceError: If connection parameters are invalid
        OperationalError: If connection to the database fails

    Example:
        >>> import asyncio
        >>> import ducklingaling.async_ as ducklingaling
        >>>
        >>> async def main():
        ...     conn = await ducklingaling.connect(
        ...         host="localhost",
        ...         database="main",
        ...         user="admin",
        ...         password="admin"
        ...     )
        ...     cursor = await conn.cursor()
        ...     await cursor.execute("SELECT 1")
        ...     result = await cursor.fetchone()
        ...     print(result)
        ...     await conn.close()
        >>>
        >>> asyncio.run(main())
        (1,)
    """
    ...

# Async pool function
async def create_pool(
    min_size: int = 1,
    max_size: int = 10,
    *,
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float | None = None,
    max_idle_time: float = 600.0,
    max_lifetime: float | None = None,
    **kwargs: Any,
) -> AsyncConnectionPool:
    """
    Create an async connection pool.

    Args:
        min_size: Minimum number of connections to maintain
        max_size: Maximum number of connections allowed
        host: Database host
        port: Database port
        database: Database name
        user: Username for authentication
        password: Password for authentication
        timeout: Default timeout for acquiring connections
        max_idle_time: Maximum idle time for connections
        max_lifetime: Maximum lifetime of connections
        **kwargs: Additional connection parameters

    Returns:
        A new AsyncConnectionPool object

    Example:
        >>> async def main():
        ...     pool = await ducklingaling.create_pool(
        ...         min_size=2,
        ...         max_size=10,
        ...         host="localhost",
        ...         database="main"
        ...     )
        ...     async with pool.acquire() as conn:
        ...         cursor = await conn.cursor()
        ...         await cursor.execute("SELECT 1")
        ...     await pool.close()
    """
    ...

class AsyncConnection:
    """
    Async database connection.

    Attributes:
        closed: Whether the connection is closed
        autocommit: Whether to automatically commit
    """

    closed: bool
    autocommit: bool

    async def close(self) -> None:
        """
        Close the connection.

        Example:
            >>> await conn.close()
        """
        ...

    async def commit(self) -> None:
        """
        Commit the current transaction.

        Example:
            >>> await conn.commit()
        """
        ...

    async def rollback(self) -> None:
        """
        Rollback the current transaction.

        Example:
            >>> await conn.rollback()
        """
        ...

    @overload
    async def cursor(self) -> AsyncCursor:
        """Create a cursor with default row factory."""
        ...

    @overload
    async def cursor(self, cursor_factory: Type[_AsyncCursorT]) -> _AsyncCursorT:
        """Create a cursor with custom cursor class."""
        ...

    async def cursor(
        self,
        cursor_factory: Type[_AsyncCursorT] | None = None,
    ) -> AsyncCursor | _AsyncCursorT:
        """
        Create a new cursor for this connection.

        Args:
            cursor_factory: Optional custom cursor class

        Returns:
            A new AsyncCursor object

        Example:
            >>> cursor = await conn.cursor()
        """
        ...

    async def execute(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
    ) -> AsyncCursor:
        """
        Execute a query and return a cursor.

        Args:
            query: SQL query string
            parameters: Query parameters

        Returns:
            AsyncCursor with results

        Example:
            >>> cursor = await conn.execute("SELECT * FROM users WHERE id = $1", (1,))
        """
        ...

    async def executemany(
        self,
        query: str,
        parameters_seq: Sequence[Sequence[Any] | dict[str, Any]],
    ) -> AsyncCursor:
        """
        Execute a query multiple times.

        Args:
            query: SQL query string
            parameters_seq: Sequence of parameter sets

        Returns:
            AsyncCursor after execution

        Example:
            >>> users = [(1, "Alice"), (2, "Bob")]
            >>> await conn.executemany("INSERT INTO users VALUES ($1, $2)", users)
        """
        ...

    async def fetch(
        self,
        query: str,
        *args: Any,
        timeout: float | None = None,
    ) -> list[tuple[Any, ...]]:
        """
        Execute a query and fetch all results.

        Args:
            query: SQL query string
            *args: Query parameters
            timeout: Query timeout

        Returns:
            List of result rows

        Example:
            >>> rows = await conn.fetch("SELECT * FROM users WHERE id > $1", 100)
        """
        ...

    async def fetchrow(
        self,
        query: str,
        *args: Any,
        timeout: float | None = None,
    ) -> tuple[Any, ...] | None:
        """
        Execute a query and fetch one row.

        Args:
            query: SQL query string
            *args: Query parameters
            timeout: Query timeout

        Returns:
            First result row or None

        Example:
            >>> row = await conn.fetchrow("SELECT * FROM users WHERE id = $1", 1)
        """
        ...

    async def fetchval(
        self,
        query: str,
        *args: Any,
        column: int = 0,
        timeout: float | None = None,
    ) -> Any:
        """
        Execute a query and fetch a single value.

        Args:
            query: SQL query string
            *args: Query parameters
            column: Column index to return
            timeout: Query timeout

        Returns:
            Single value from first row

        Example:
            >>> count = await conn.fetchval("SELECT COUNT(*) FROM users")
        """
        ...

    async def set_type_codec(
        self,
        typename: str,
        *,
        encoder: Any = None,
        decoder: Any = None,
        schema: str = "public",
        format: str = "text",
    ) -> None:
        """
        Set custom encoder/decoder for a type.

        Args:
            typename: PostgreSQL type name
            encoder: Encoder function
            decoder: Decoder function
            schema: Schema name
            format: 'text' or 'binary'
        """
        ...

    async def reset(self) -> None:
        """Reset connection to initial state."""
        ...

    def transaction(
        self,
        *,
        isolation: Literal["read_uncommitted", "read_committed", "repeatable_read", "serializable"] | None = None,
        readonly: bool = False,
        deferrable: bool = False,
    ) -> AsyncTransaction:
        """
        Create a transaction context.

        Args:
            isolation: Transaction isolation level
            readonly: Whether transaction is read-only
            deferrable: Whether transaction is deferrable

        Returns:
            AsyncTransaction context manager

        Example:
            >>> async with conn.transaction():
            ...     await conn.execute("INSERT INTO users VALUES (1, 'Alice')")
            ...     await conn.execute("INSERT INTO logs VALUES ('user created')")
        """
        ...

    async def __aenter__(self) -> AsyncConnection:
        """Enter async context."""
        ...

    async def __aexit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Exit async context (closes connection)."""
        ...

class AsyncCursor:
    """
    Async database cursor.

    Attributes:
        description: Column metadata
        rowcount: Number of rows affected
        closed: Whether cursor is closed
    """

    description: Sequence[ColumnDescription] | None
    rowcount: int
    closed: bool

    async def close(self) -> None:
        """Close the cursor."""
        ...

    async def execute(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
    ) -> AsyncCursor:
        """
        Execute a query.

        Args:
            query: SQL query string
            parameters: Query parameters

        Returns:
            Self for chaining

        Example:
            >>> await cursor.execute("SELECT * FROM users WHERE id = $1", (1,))
        """
        ...

    async def executemany(
        self,
        query: str,
        parameters_seq: Sequence[Sequence[Any] | dict[str, Any]],
    ) -> AsyncCursor:
        """
        Execute a query multiple times.

        Args:
            query: SQL query string
            parameters_seq: Sequence of parameter sets

        Returns:
            Self for chaining
        """
        ...

    async def fetchone(self) -> tuple[Any, ...] | None:
        """
        Fetch the next row.

        Returns:
            Next row or None

        Example:
            >>> row = await cursor.fetchone()
        """
        ...

    async def fetchmany(self, size: int | None = None) -> list[tuple[Any, ...]]:
        """
        Fetch the next batch of rows.

        Args:
            size: Number of rows to fetch

        Returns:
            List of rows

        Example:
            >>> rows = await cursor.fetchmany(100)
        """
        ...

    async def fetchall(self) -> list[tuple[Any, ...]]:
        """
        Fetch all remaining rows.

        Returns:
            List of all rows

        Example:
            >>> all_rows = await cursor.fetchall()
        """
        ...

    def __aiter__(self) -> AsyncGenerator[tuple[Any, ...], None]:
        """
        Iterate over result rows asynchronously.

        Example:
            >>> async for row in cursor:
            ...     print(row)
        """
        ...

    async def __anext__(self) -> tuple[Any, ...]:
        """Get next row in async iteration."""
        ...

    async def __aenter__(self) -> AsyncCursor:
        """Enter async context."""
        ...

    async def __aexit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Exit async context (closes cursor)."""
        ...

class AsyncTransaction:
    """
    Async transaction context manager.

    Example:
        >>> async with conn.transaction():
        ...     await conn.execute("INSERT INTO users VALUES (1, 'Alice')")
    """

    async def start(self) -> None:
        """Start the transaction."""
        ...

    async def commit(self) -> None:
        """Commit the transaction."""
        ...

    async def rollback(self) -> None:
        """Rollback the transaction."""
        ...

    async def __aenter__(self) -> AsyncTransaction:
        """Enter transaction context."""
        ...

    async def __aexit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Exit transaction context (commits on success, rolls back on error)."""
        ...

class AsyncPoolAcquireContext(AsyncContextManager[AsyncConnection]):
    """Async context manager for pool connection acquisition."""

    async def __aenter__(self) -> AsyncConnection:
        """Acquire connection from pool."""
        ...

    async def __aexit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Release connection back to pool."""
        ...

class AsyncConnectionPool:
    """
    Async connection pool.

    Attributes:
        min_size: Minimum pool size
        max_size: Maximum pool size
        size: Current pool size
        free_size: Number of idle connections
        closed: Whether pool is closed
    """

    min_size: int
    max_size: int
    size: int
    free_size: int
    closed: bool

    def acquire(self, timeout: float | None = None) -> AsyncPoolAcquireContext:
        """
        Acquire a connection from the pool.

        Args:
            timeout: Acquisition timeout

        Returns:
            Async context manager yielding connection

        Example:
            >>> async with pool.acquire() as conn:
            ...     await conn.execute("SELECT 1")
        """
        ...

    async def release(self, connection: AsyncConnection) -> None:
        """
        Release a connection back to the pool.

        Args:
            connection: Connection to release
        """
        ...

    async def close(self) -> None:
        """Close the pool and all connections."""
        ...

    async def terminate(self) -> None:
        """Immediately terminate all connections."""
        ...

    async def clear(self) -> None:
        """Close all idle connections."""
        ...

    async def __aenter__(self) -> AsyncConnectionPool:
        """Enter pool context."""
        ...

    async def __aexit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Exit pool context (closes pool)."""
        ...

__all__ = [
    "connect",
    "create_pool",
    "AsyncConnection",
    "AsyncCursor",
    "AsyncTransaction",
    "AsyncConnectionPool",
    "AsyncPoolAcquireContext",
]
