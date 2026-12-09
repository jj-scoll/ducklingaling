"""
Type stubs for ducklingaling.cursor - Cursor interface.

Provides the DB-API 2.0 Cursor class for query execution and result fetching.
"""

from __future__ import annotations

from typing import Any, Callable, Generator, Sequence, TypeVar

from .connection import Connection

_T = TypeVar("_T")

# Type alias for column description tuples
ColumnDescription = tuple[
    str,  # name
    int,  # type_code
    int | None,  # display_size
    int | None,  # internal_size
    int | None,  # precision
    int | None,  # scale
    bool | None,  # null_ok
]

class Cursor:
    """
    Database cursor for query execution (DB-API 2.0 compliant).

    Cursors are created from connections and used to execute queries and
    fetch results. Each cursor maintains its own result set.

    Attributes:
        description: Column metadata for current result set
        rowcount: Number of rows affected/returned by last query
        arraysize: Default number of rows to fetch in fetchmany()
        connection: Parent connection object
        closed: Whether the cursor is closed
        query: Last executed query string

    Example:
        >>> cursor = conn.cursor()
        >>> cursor.execute("SELECT id, name FROM users WHERE id > %s", (100,))
        >>> cursor.description
        [('id', 23, None, None, None, None, None), ('name', 25, None, None, None, None, None)]
        >>> cursor.rowcount
        42
        >>> for row in cursor:
        ...     print(row)
    """

    # Cursor attributes
    description: Sequence[ColumnDescription] | None
    rowcount: int
    arraysize: int
    connection: Connection
    closed: bool
    query: str | None
    statusmessage: str | None

    def __init__(self, connection: Connection) -> None:
        """
        Initialize a cursor (prefer using Connection.cursor()).

        Args:
            connection: Parent connection object
        """
        ...

    def close(self) -> None:
        """
        Close the cursor.

        Closes the cursor and releases resources. The cursor becomes unusable
        after calling this method.

        Raises:
            InterfaceError: If cursor is already closed

        Example:
            >>> cursor.close()
            >>> cursor.closed
            True
        """
        ...

    def execute(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
    ) -> Cursor:
        """
        Execute a database query.

        Args:
            query: SQL query string (may contain parameter placeholders)
            parameters: Query parameters as sequence or mapping

        Returns:
            Self for method chaining

        Raises:
            ProgrammingError: If query has syntax errors
            DataError: If parameters don't match query placeholders
            OperationalError: If query execution fails
            InterfaceError: If cursor is closed

        Example:
            >>> cursor.execute("SELECT * FROM users WHERE id = %s", (1,))
            >>> cursor.execute("SELECT * FROM users WHERE name = %(name)s", {"name": "Alice"})
        """
        ...

    def executemany(
        self,
        query: str,
        parameters_seq: Sequence[Sequence[Any] | dict[str, Any]],
    ) -> Cursor:
        """
        Execute a query multiple times with different parameter sets.

        Useful for bulk INSERT, UPDATE, or DELETE operations.

        Args:
            query: SQL query string
            parameters_seq: Sequence of parameter sets

        Returns:
            Self for method chaining

        Raises:
            ProgrammingError: If query has syntax errors
            DataError: If parameters don't match query
            OperationalError: If execution fails
            InterfaceError: If cursor is closed

        Example:
            >>> users = [(1, "Alice"), (2, "Bob"), (3, "Charlie")]
            >>> cursor.executemany("INSERT INTO users (id, name) VALUES (%s, %s)", users)
        """
        ...

    def fetchone(self) -> tuple[Any, ...] | None:
        """
        Fetch the next row from the result set.

        Returns:
            Next row as a tuple, or None if no more rows

        Raises:
            InterfaceError: If cursor is closed or no query executed
            OperationalError: If fetching fails

        Example:
            >>> cursor.execute("SELECT id, name FROM users")
            >>> row = cursor.fetchone()
            >>> if row:
            ...     print(f"ID: {row[0]}, Name: {row[1]}")
        """
        ...

    def fetchmany(self, size: int | None = None) -> list[tuple[Any, ...]]:
        """
        Fetch the next set of rows from the result set.

        Args:
            size: Number of rows to fetch (defaults to arraysize)

        Returns:
            List of rows (may be empty if no more rows)

        Raises:
            InterfaceError: If cursor is closed or no query executed
            OperationalError: If fetching fails

        Example:
            >>> cursor.arraysize = 100
            >>> cursor.execute("SELECT * FROM large_table")
            >>> while True:
            ...     rows = cursor.fetchmany()
            ...     if not rows:
            ...         break
            ...     process_batch(rows)
        """
        ...

    def fetchall(self) -> list[tuple[Any, ...]]:
        """
        Fetch all remaining rows from the result set.

        Warning: This loads all rows into memory. For large result sets,
        consider using fetchmany() or iterating over the cursor.

        Returns:
            List of all remaining rows

        Raises:
            InterfaceError: If cursor is closed or no query executed
            OperationalError: If fetching fails
            MemoryError: If result set is too large

        Example:
            >>> cursor.execute("SELECT * FROM users")
            >>> all_users = cursor.fetchall()
        """
        ...

    def __iter__(self) -> Generator[tuple[Any, ...], None, None]:
        """
        Iterate over result rows.

        Yields:
            Result rows one at a time

        Example:
            >>> cursor.execute("SELECT * FROM users")
            >>> for row in cursor:
            ...     print(row)
        """
        ...

    def __next__(self) -> tuple[Any, ...]:
        """
        Get next row in iteration.

        Returns:
            Next row

        Raises:
            StopIteration: If no more rows
        """
        ...

    def setinputsizes(self, sizes: Sequence[int | None]) -> None:
        """
        Set input parameter sizes (optional, for DB-API 2.0 compatibility).

        This method is provided for DB-API 2.0 compliance but has no effect
        in this implementation.

        Args:
            sizes: Sequence of parameter sizes
        """
        ...

    def setoutputsize(self, size: int, column: int | None = None) -> None:
        """
        Set output column buffer size (optional, for DB-API 2.0 compatibility).

        This method is provided for DB-API 2.0 compliance but has no effect
        in this implementation.

        Args:
            size: Buffer size
            column: Column index (None for all columns)
        """
        ...

    def scroll(self, value: int, mode: str = "relative") -> None:
        """
        Scroll the cursor in the result set.

        Args:
            value: Number of rows to scroll
            mode: "relative" (from current) or "absolute" (from start)

        Raises:
            NotSupportedError: If scrolling is not supported
            IndexError: If scroll position is invalid
            InterfaceError: If cursor is closed

        Example:
            >>> cursor.execute("SELECT * FROM users")
            >>> cursor.scroll(5)  # Skip 5 rows
            >>> row = cursor.fetchone()
        """
        ...

    def nextset(self) -> bool | None:
        """
        Skip to the next result set (for multiple result queries).

        Returns:
            True if another result set is available, None otherwise

        Raises:
            InterfaceError: If cursor is closed

        Note:
            Most queries return a single result set. This is primarily
            useful for stored procedures returning multiple results.
        """
        ...

    # Extension methods (non-DB-API)

    def copy_from(
        self,
        file: Any,
        table: str,
        *,
        sep: str = "\t",
        null: str = "\\N",
        size: int = 8192,
        columns: Sequence[str] | None = None,
    ) -> None:
        """
        Copy data from a file-like object to a table.

        Args:
            file: File-like object to read from
            table: Target table name
            sep: Column separator character
            null: String representing NULL
            size: Buffer size for reading
            columns: List of column names (None for all columns)

        Raises:
            ProgrammingError: If table doesn't exist
            DataError: If data format is invalid
            InterfaceError: If cursor is closed

        Example:
            >>> with open("users.csv") as f:
            ...     cursor.copy_from(f, "users", sep=",", columns=["id", "name"])
        """
        ...

    def copy_to(
        self,
        file: Any,
        table: str,
        *,
        sep: str = "\t",
        null: str = "\\N",
        columns: Sequence[str] | None = None,
    ) -> None:
        """
        Copy data from a table to a file-like object.

        Args:
            file: File-like object to write to
            table: Source table name
            sep: Column separator character
            null: String representing NULL
            columns: List of column names (None for all columns)

        Raises:
            ProgrammingError: If table doesn't exist
            InterfaceError: If cursor is closed

        Example:
            >>> with open("users.csv", "w") as f:
            ...     cursor.copy_to(f, "users", sep=",")
        """
        ...

    def mogrify(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
    ) -> str:
        """
        Return query string with parameters bound.

        Useful for debugging parameterized queries.

        Args:
            query: SQL query string
            parameters: Query parameters

        Returns:
            Query string with parameters substituted

        Example:
            >>> sql = cursor.mogrify("SELECT * FROM users WHERE id = %s", (1,))
            >>> print(sql)
            "SELECT * FROM users WHERE id = 1"
        """
        ...

    @property
    def name(self) -> str | None:
        """
        Get cursor name (for server-side cursors).

        Returns:
            Cursor name or None for client-side cursors
        """
        ...

    def __enter__(self) -> Cursor:
        """Enter cursor context (returns self)."""
        ...

    def __exit__(
        self,
        exc_type: type[BaseException] | None,
        exc_val: BaseException | None,
        exc_tb: Any,
    ) -> None:
        """Exit cursor context (closes cursor)."""
        ...

__all__ = ["Cursor", "ColumnDescription"]
