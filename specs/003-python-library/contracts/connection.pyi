"""
Type stubs for ducklingaling.connection - Connection interface.

Provides the DB-API 2.0 Connection class for managing database connections.
"""

from __future__ import annotations

from types import TracebackType
from typing import Any, Callable, Literal, Sequence, Type, TypeVar, overload

from .cursor import Cursor

_T = TypeVar("_T")
_CursorT = TypeVar("_CursorT", bound=Cursor)

class Connection:
    """
    Database connection object (DB-API 2.0 compliant).

    Represents an active connection to a DuckDBLayer server. Connections manage
    transaction state and provide cursors for query execution.

    Attributes:
        autocommit: Whether to automatically commit after each statement
        isolation_level: Transaction isolation level
        encoding: Character encoding for text
        closed: Whether the connection is closed
        info: Connection information dictionary

    Example:
        >>> conn = ducklingaling.connect(host="localhost", database="main")
        >>> cursor = conn.cursor()
        >>> try:
        ...     cursor.execute("INSERT INTO users VALUES (%s, %s)", (1, "Alice"))
        ...     conn.commit()
        ... except Exception:
        ...     conn.rollback()
        ...     raise
        ... finally:
        ...     conn.close()
    """

    # Connection attributes
    autocommit: bool
    isolation_level: Literal["READ UNCOMMITTED", "READ COMMITTED", "REPEATABLE READ", "SERIALIZABLE"] | None
    encoding: str
    closed: bool
    info: dict[str, Any]

    def __init__(
        self,
        host: str = "localhost",
        port: int = 5432,
        database: str = "main",
        user: str | None = None,
        password: str | None = None,
        timeout: float | None = None,
        **kwargs: Any,
    ) -> None:
        """
        Initialize a connection (prefer using ducklingaling.connect()).

        Args:
            host: Server hostname or IP address
            port: Server port number
            database: Database name
            user: Username for authentication
            password: Password for authentication
            timeout: Connection timeout in seconds
            **kwargs: Additional connection parameters
        """
        ...

    def close(self) -> None:
        """
        Close the connection.

        Closes the connection and releases all associated resources. Any
        uncommitted transaction will be rolled back. Cursors created from
        this connection become unusable.

        Raises:
            InterfaceError: If connection is already closed

        Example:
            >>> conn = ducklingaling.connect()
            >>> conn.close()
            >>> conn.closed
            True
        """
        ...

    def commit(self) -> None:
        """
        Commit the current transaction.

        Commits all pending changes to the database. Has no effect if
        autocommit is enabled.

        Raises:
            DatabaseError: If commit fails
            InterfaceError: If connection is closed

        Example:
            >>> conn.cursor().execute("INSERT INTO users VALUES (1, 'Alice')")
            >>> conn.commit()
        """
        ...

    def rollback(self) -> None:
        """
        Rollback the current transaction.

        Discards all pending changes since the last commit. Has no effect
        if autocommit is enabled.

        Raises:
            DatabaseError: If rollback fails
            InterfaceError: If connection is closed

        Example:
            >>> try:
            ...     conn.cursor().execute("INSERT INTO users VALUES (1, 'Alice')")
            ...     raise ValueError("Something went wrong")
            ... except ValueError:
            ...     conn.rollback()
        """
        ...

    @overload
    def cursor(self) -> Cursor:
        """Create a cursor with default row factory."""
        ...

    @overload
    def cursor(self, cursor_factory: Type[_CursorT]) -> _CursorT:
        """Create a cursor with custom cursor class."""
        ...

    @overload
    def cursor(
        self,
        cursor_factory: None = None,
        *,
        row_factory: Callable[[Cursor, tuple[Any, ...]], _T],
    ) -> Cursor:
        """Create a cursor with custom row factory."""
        ...

    def cursor(
        self,
        cursor_factory: Type[_CursorT] | None = None,
        *,
        row_factory: Callable[[Cursor, tuple[Any, ...]], _T] | None = None,
    ) -> Cursor | _CursorT:
        """
        Create a new cursor for this connection.

        Args:
            cursor_factory: Optional custom cursor class
            row_factory: Optional callable to convert rows

        Returns:
            A new Cursor object

        Raises:
            InterfaceError: If connection is closed

        Example:
            >>> cursor = conn.cursor()
            >>> cursor.execute("SELECT * FROM users")
            >>> rows = cursor.fetchall()
        """
        ...

    def execute(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
    ) -> Cursor:
        """
        Execute a query and return a cursor (convenience method).

        Equivalent to cursor().execute(query, parameters).

        Args:
            query: SQL query string
            parameters: Query parameters (sequence or mapping)

        Returns:
            Cursor with query results

        Raises:
            ProgrammingError: If query has syntax errors
            DataError: If parameters don't match query
            InterfaceError: If connection is closed

        Example:
            >>> cursor = conn.execute("SELECT * FROM users WHERE id = %s", (1,))
            >>> row = cursor.fetchone()
        """
        ...

    def executemany(
        self,
        query: str,
        parameters_seq: Sequence[Sequence[Any] | dict[str, Any]],
    ) -> Cursor:
        """
        Execute a query multiple times with different parameters.

        Equivalent to cursor().executemany(query, parameters_seq).

        Args:
            query: SQL query string
            parameters_seq: Sequence of parameter sets

        Returns:
            Cursor after execution

        Raises:
            ProgrammingError: If query has syntax errors
            DataError: If parameters don't match query
            InterfaceError: If connection is closed

        Example:
            >>> users = [(1, "Alice"), (2, "Bob"), (3, "Charlie")]
            >>> conn.executemany("INSERT INTO users VALUES (%s, %s)", users)
        """
        ...

    def __enter__(self) -> Connection:
        """Enter connection context (returns self)."""
        ...

    def __exit__(
        self,
        exc_type: Type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: TracebackType | None,
    ) -> None:
        """
        Exit connection context.

        Commits on success, rolls back on exception, then closes connection.

        Args:
            exc_type: Exception type if an error occurred
            exc_val: Exception value if an error occurred
            exc_tb: Exception traceback if an error occurred
        """
        ...

    # Extension methods (non-DB-API)

    def get_parameter_status(self, name: str) -> str | None:
        """
        Get server parameter value.

        Args:
            name: Parameter name (e.g., "server_version", "TimeZone")

        Returns:
            Parameter value or None if not available

        Example:
            >>> version = conn.get_parameter_status("server_version")
        """
        ...

    def get_dsn_parameters(self) -> dict[str, str]:
        """
        Get connection parameters as a dictionary.

        Returns:
            Dictionary of DSN parameters

        Example:
            >>> params = conn.get_dsn_parameters()
            >>> params["host"]
            'localhost'
        """
        ...

    def reset(self) -> None:
        """
        Reset connection to initial state.

        Aborts any pending transaction and resets session state.

        Raises:
            OperationalError: If reset fails
            InterfaceError: If connection is closed
        """
        ...

    def cancel(self) -> None:
        """
        Cancel currently executing query.

        Sends a cancellation request to the server for any query currently
        executing on this connection.

        Raises:
            OperationalError: If cancellation fails
        """
        ...

    @property
    def server_version(self) -> int:
        """
        Get server version as an integer.

        Returns:
            Server version (e.g., 130000 for version 13.0)

        Example:
            >>> conn.server_version
            130000
        """
        ...

    def set_session(
        self,
        *,
        isolation_level: Literal["READ UNCOMMITTED", "READ COMMITTED", "REPEATABLE READ", "SERIALIZABLE"] | None = None,
        readonly: bool | None = None,
        deferrable: bool | None = None,
        autocommit: bool | None = None,
    ) -> None:
        """
        Set session characteristics.

        Args:
            isolation_level: Transaction isolation level
            readonly: Whether session is read-only
            deferrable: Whether constraints are deferrable
            autocommit: Enable/disable autocommit mode

        Raises:
            ProgrammingError: If settings are invalid
            InterfaceError: If connection is closed

        Example:
            >>> conn.set_session(isolation_level="SERIALIZABLE", readonly=True)
        """
        ...

    def notices(self) -> list[str]:
        """
        Get server notices/warnings.

        Returns:
            List of notice messages

        Example:
            >>> notices = conn.notices()
        """
        ...

__all__ = ["Connection"]
