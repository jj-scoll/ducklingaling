"""
Type stubs for ducklingaling - Main module interface.

This module provides a DB-API 2.0 compliant interface for connecting to DuckDBLayer.
"""

from __future__ import annotations

from typing import Any, Literal, Type

from .connection import Connection
from .pool import ConnectionPool

# DB-API 2.0 module-level attributes
apilevel: Literal["2.0"]
threadsafety: Literal[2]  # Threads may share the module and connections
paramstyle: Literal["pyformat"]  # Python extended format codes, e.g. ...WHERE name=%(name)s

# DB-API 2.0 Type Objects
class DBAPITypeObject:
    """Type object for DB-API 2.0 type comparison."""

    def __init__(self, *values: int) -> None: ...
    def __eq__(self, other: object) -> bool: ...
    def __ne__(self, other: object) -> bool: ...

# Type objects for DB-API 2.0 compliance
STRING: DBAPITypeObject
BINARY: DBAPITypeObject
NUMBER: DBAPITypeObject
DATETIME: DBAPITypeObject
ROWID: DBAPITypeObject

# DB-API 2.0 Exception Hierarchy
class Error(Exception):
    """Base class for all database exceptions."""
    pass

class Warning(Exception):
    """Exception raised for important warnings."""
    pass

class InterfaceError(Error):
    """Exception raised for errors related to the database interface."""
    pass

class DatabaseError(Error):
    """Exception raised for errors related to the database."""
    pass

class DataError(DatabaseError):
    """Exception raised for errors due to problems with processed data."""
    pass

class OperationalError(DatabaseError):
    """Exception raised for database operational errors."""
    pass

class IntegrityError(DatabaseError):
    """Exception raised when database integrity is affected."""
    pass

class InternalError(DatabaseError):
    """Exception raised when the database encounters an internal error."""
    pass

class ProgrammingError(DatabaseError):
    """Exception raised for programming errors."""
    pass

class NotSupportedError(DatabaseError):
    """Exception raised when using an unsupported database feature."""
    pass

# Connection factory function
def connect(
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float | None = None,
    connect_timeout: float | None = None,
    *,
    # Additional connection parameters
    application_name: str | None = None,
    keepalives: bool = True,
    keepalives_idle: int | None = None,
    keepalives_interval: int | None = None,
    keepalives_count: int | None = None,
    sslmode: Literal["disable", "allow", "prefer", "require", "verify-ca", "verify-full"] = "prefer",
    sslcert: str | None = None,
    sslkey: str | None = None,
    sslrootcert: str | None = None,
    # Additional options
    options: str | None = None,
    **kwargs: Any,
) -> Connection:
    """
    Create a new database connection.

    Args:
        host: Server hostname or IP address
        port: Server port number
        database: Database name
        user: Username for authentication
        password: Password for authentication
        timeout: Deprecated, use connect_timeout instead
        connect_timeout: Maximum time to wait for connection (seconds)
        application_name: Application name for server logs
        keepalives: Enable TCP keepalives
        keepalives_idle: Seconds before starting keepalives
        keepalives_interval: Seconds between keepalive probes
        keepalives_count: Number of keepalives before giving up
        sslmode: SSL mode for connection
        sslcert: Client certificate file
        sslkey: Client private key file
        sslrootcert: Root certificate file
        options: Additional connection options
        **kwargs: Additional driver-specific parameters

    Returns:
        A new Connection object

    Raises:
        InterfaceError: If connection parameters are invalid
        OperationalError: If connection to the database fails

    Example:
        >>> import ducklingaling
        >>> conn = ducklingaling.connect(
        ...     host="localhost",
        ...     port=5432,
        ...     database="main",
        ...     user="admin",
        ...     password="admin"
        ... )
        >>> cursor = conn.cursor()
        >>> cursor.execute("SELECT 1")
        >>> cursor.fetchone()
        (1,)
    """
    ...

# Connection pool factory
def create_pool(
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
) -> ConnectionPool:
    """
    Create a connection pool.

    Args:
        min_size: Minimum number of connections to maintain
        max_size: Maximum number of connections allowed
        host: Server hostname or IP address
        port: Server port number
        database: Database name
        user: Username for authentication
        password: Password for authentication
        timeout: Maximum time to wait when acquiring a connection (seconds)
        max_idle_time: Maximum time a connection can be idle before cleanup (seconds)
        max_lifetime: Maximum lifetime of a connection (seconds)
        **kwargs: Additional connection parameters passed to connect()

    Returns:
        A new ConnectionPool object

    Raises:
        InterfaceError: If pool configuration is invalid
        OperationalError: If initial connections cannot be established

    Example:
        >>> pool = ducklingaling.create_pool(
        ...     min_size=2,
        ...     max_size=10,
        ...     host="localhost",
        ...     database="main"
        ... )
        >>> with pool.acquire() as conn:
        ...     cursor = conn.cursor()
        ...     cursor.execute("SELECT 1")
    """
    ...

__all__ = [
    # Module attributes
    "apilevel",
    "threadsafety",
    "paramstyle",
    # Type objects
    "STRING",
    "BINARY",
    "NUMBER",
    "DATETIME",
    "ROWID",
    "DBAPITypeObject",
    # Exceptions
    "Error",
    "Warning",
    "InterfaceError",
    "DatabaseError",
    "DataError",
    "OperationalError",
    "IntegrityError",
    "InternalError",
    "ProgrammingError",
    "NotSupportedError",
    # Connection factory
    "connect",
    "create_pool",
    # Classes (re-exported for convenience)
    "Connection",
    "ConnectionPool",
]
