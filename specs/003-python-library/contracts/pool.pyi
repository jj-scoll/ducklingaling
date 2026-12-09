"""
Type stubs for ducklingaling.pool - Connection pooling interface.

Provides connection pooling for efficient management of database connections
in multi-threaded applications.
"""

from __future__ import annotations

from types import TracebackType
from typing import Any, ContextManager, Type

from .connection import Connection

class PoolAcquireContext(ContextManager[Connection]):
    """Context manager for acquiring connections from a pool."""

    def __init__(self, pool: ConnectionPool, timeout: float | None = None) -> None:
        """
        Initialize pool acquire context.

        Args:
            pool: Connection pool to acquire from
            timeout: Maximum time to wait for a connection (seconds)
        """
        ...

    def __enter__(self) -> Connection:
        """
        Acquire a connection from the pool.

        Returns:
            A connection from the pool

        Raises:
            PoolTimeout: If no connection is available within timeout
            PoolClosed: If pool is closed
        """
        ...

    def __exit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """
        Release the connection back to the pool.

        Args:
            exc_type: Exception type if an error occurred
            exc_val: Exception value if an error occurred
            exc_tb: Exception traceback if an error occurred
        """
        ...

class ConnectionPool:
    """
    Connection pool for managing database connections.

    Maintains a pool of reusable database connections to improve performance
    in applications that make frequent database connections.

    Attributes:
        min_size: Minimum number of connections to maintain
        max_size: Maximum number of connections allowed
        size: Current number of connections in pool
        free_size: Number of idle connections available
        closed: Whether the pool is closed

    Example:
        >>> pool = ducklingaling.create_pool(
        ...     min_size=2,
        ...     max_size=10,
        ...     host="localhost",
        ...     database="main"
        ... )
        >>> with pool.acquire() as conn:
        ...     cursor = conn.cursor()
        ...     cursor.execute("SELECT * FROM users")
        ...     rows = cursor.fetchall()
        >>> pool.close()
    """

    # Pool attributes
    min_size: int
    max_size: int
    size: int
    free_size: int
    closed: bool
    max_idle_time: float
    max_lifetime: float | None

    def __init__(
        self,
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
    ) -> None:
        """
        Initialize a connection pool.

        Args:
            min_size: Minimum number of connections to maintain
            max_size: Maximum number of connections allowed
            host: Database host
            port: Database port
            database: Database name
            user: Username for authentication
            password: Password for authentication
            timeout: Default timeout for acquiring connections (seconds)
            max_idle_time: Maximum time a connection can be idle (seconds)
            max_lifetime: Maximum lifetime of a connection (seconds)
            **kwargs: Additional connection parameters

        Raises:
            ValueError: If min_size > max_size or sizes are negative
            OperationalError: If initial connections cannot be established
        """
        ...

    def acquire(self, timeout: float | None = None) -> PoolAcquireContext:
        """
        Acquire a connection from the pool.

        Returns a context manager that provides a connection. The connection
        is automatically returned to the pool when the context exits.

        Args:
            timeout: Maximum time to wait (seconds, overrides pool default)

        Returns:
            Context manager that yields a Connection

        Raises:
            PoolTimeout: If no connection available within timeout
            PoolClosed: If pool is closed

        Example:
            >>> with pool.acquire() as conn:
            ...     cursor = conn.cursor()
            ...     cursor.execute("SELECT 1")
        """
        ...

    def release(self, connection: Connection) -> None:
        """
        Release a connection back to the pool.

        Normally called automatically when using acquire() context manager.

        Args:
            connection: Connection to release

        Raises:
            PoolError: If connection doesn't belong to this pool
            PoolClosed: If pool is closed

        Example:
            >>> conn = pool.acquire().__enter__()
            >>> try:
            ...     cursor = conn.cursor()
            ...     cursor.execute("SELECT 1")
            ... finally:
            ...     pool.release(conn)
        """
        ...

    def close(self) -> None:
        """
        Close the pool and all connections.

        Closes all connections in the pool and prevents new acquisitions.
        Any connections currently in use will be closed when returned.

        Raises:
            PoolError: If pool is already closed

        Example:
            >>> pool.close()
            >>> pool.closed
            True
        """
        ...

    def terminate(self) -> None:
        """
        Immediately terminate all connections.

        More aggressive than close() - immediately closes all connections
        without waiting for them to be returned to the pool.

        Warning:
            This may cause errors for active queries. Use close() for
            graceful shutdown.

        Example:
            >>> pool.terminate()
        """
        ...

    def resize(self, min_size: int | None = None, max_size: int | None = None) -> None:
        """
        Resize the pool.

        Args:
            min_size: New minimum pool size (None to keep current)
            max_size: New maximum pool size (None to keep current)

        Raises:
            ValueError: If new min_size > max_size
            PoolClosed: If pool is closed

        Example:
            >>> pool.resize(min_size=5, max_size=20)
        """
        ...

    def clear(self) -> None:
        """
        Close all idle connections.

        Reduces the pool to the minimum size by closing idle connections.
        Active connections are not affected.

        Raises:
            PoolClosed: If pool is closed

        Example:
            >>> pool.clear()  # Close all idle connections
        """
        ...

    def get_stats(self) -> PoolStats:
        """
        Get pool statistics.

        Returns:
            PoolStats object with usage statistics

        Example:
            >>> stats = pool.get_stats()
            >>> print(f"Connections: {stats.size}, Available: {stats.free_size}")
        """
        ...

    def __enter__(self) -> ConnectionPool:
        """Enter pool context (returns self)."""
        ...

    def __exit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """Exit pool context (closes pool)."""
        ...

    def __len__(self) -> int:
        """Get current pool size."""
        ...

class PoolStats:
    """
    Connection pool statistics.

    Attributes:
        size: Current number of connections
        free_size: Number of idle connections
        min_size: Minimum pool size
        max_size: Maximum pool size
        acquired: Number of times connections were acquired
        released: Number of times connections were released
        timeouts: Number of acquisition timeouts
        connections_created: Total connections created
        connections_closed: Total connections closed
    """

    size: int
    free_size: int
    min_size: int
    max_size: int
    acquired: int
    released: int
    timeouts: int
    connections_created: int
    connections_closed: int

    def __init__(
        self,
        size: int,
        free_size: int,
        min_size: int,
        max_size: int,
        acquired: int = 0,
        released: int = 0,
        timeouts: int = 0,
        connections_created: int = 0,
        connections_closed: int = 0,
    ) -> None: ...

# Pool exceptions

class PoolError(Exception):
    """Base exception for pool-related errors."""
    pass

class PoolTimeout(PoolError):
    """Raised when connection acquisition times out."""
    pass

class PoolClosed(PoolError):
    """Raised when attempting to use a closed pool."""
    pass

class PoolExhausted(PoolError):
    """Raised when pool has reached maximum capacity."""
    pass

__all__ = [
    "ConnectionPool",
    "PoolAcquireContext",
    "PoolStats",
    "PoolError",
    "PoolTimeout",
    "PoolClosed",
    "PoolExhausted",
]
