"""
ducklingaling - DB-API 2.0 compliant client for Ducklingaling

A Python client library that provides both synchronous and asynchronous interfaces
for connecting to Ducklingaling, a PostgreSQL-compatible server that exposes DuckDB
through the PostgreSQL wire protocol.

This library follows the Python DB-API 2.0 specification (PEP 249) and provides:
- Synchronous connections using psycopg2
- Asynchronous connections using asyncpg
- Optional pandas integration for DataFrame support
- Full compatibility with PostgreSQL clients

Example:
    Synchronous usage:
        >>> import ducklingaling
        >>> conn = ducklingaling.connect(host='localhost', port=5432)
        >>> cursor = conn.cursor()
        >>> cursor.execute("SELECT * FROM my_table")
        >>> results = cursor.fetchall()

    Asynchronous usage:
        >>> import asyncio
        >>> import ducklingaling.aio
        >>> async def main():
        ...     conn = await ducklingaling.aio.connect(host='localhost', port=5432)
        ...     cursor = await conn.cursor()
        ...     await cursor.execute("SELECT * FROM my_table")
        ...     results = await cursor.fetchall()
"""

from __future__ import annotations

from typing import Any
from urllib.parse import parse_qs, urlparse

# Import aio submodule for async support
from . import aio

# Import Connection class
from .connection import Connection

# Import DuckLake mixin
from .ducklake import DuckLakeMixin

# Import exceptions
from .exceptions import (
    DatabaseError,
    DataError,
    Error,
    IntegrityError,
    InterfaceError,
    InternalError,
    NotSupportedError,
    OperationalError,
    ProgrammingError,
    Warning,
)

# Import ConnectionPool class
from .pool import ConnectionPool

# Import type objects and constructors
from .types import (
    BINARY,
    DATETIME,
    NUMBER,
    ROWID,
    STRING,
    Binary,
    Date,
    DateFromTicks,
    DBAPITypeObject,
    Time,
    TimeFromTicks,
    Timestamp,
    TimestampFromTicks,
)

__version__ = "0.0.3"  # Keep in sync with pyproject.toml

# DB-API 2.0 required module-level attributes
apilevel = "2.0"
threadsafety = 2  # Threads may share the module and connections
paramstyle = "pyformat"  # Python extended format codes, e.g. ...WHERE name=%(name)s


def parse_dsn(dsn: str) -> dict[str, Any]:
    """
    Parse a PostgreSQL-style connection string (DSN) into connection parameters.

    Supports standard PostgreSQL connection URL format:
        postgresql://[user[:password]@][host][:port][/database][?param=value&...]

    Args:
        dsn: Connection string URL

    Returns:
        Dictionary of connection parameters suitable for passing to connect()

    Raises:
        ValueError: If the DSN format is invalid

    Example:
        >>> params = parse_dsn("postgresql://user:pass@localhost:5432/mydb")
        >>> params
        {'host': 'localhost', 'port': 5432, 'database': 'mydb', 'user': 'user', 'password': 'pass'}

        >>> params = parse_dsn("postgresql://localhost/mydb?connect_timeout=10")
        >>> params
        {'host': 'localhost', 'database': 'mydb', 'timeout': 10}
    """
    # Accept postgres:// or postgresql://
    if dsn.startswith("postgres://"):
        dsn = "postgresql://" + dsn[11:]

    if not dsn.startswith("postgresql://"):
        raise ValueError(
            f"Invalid DSN format. Expected postgresql://... or postgres://..., got: {dsn[:20]}..."
        )

    parsed = urlparse(dsn)
    params: dict[str, Any] = {}

    # Extract host
    if parsed.hostname:
        params["host"] = parsed.hostname

    # Extract port
    if parsed.port:
        params["port"] = parsed.port

    # Extract database (path without leading /)
    if parsed.path and parsed.path != "/":
        params["database"] = parsed.path.lstrip("/")

    # Extract credentials
    if parsed.username:
        params["user"] = parsed.username
    if parsed.password:
        params["password"] = parsed.password

    # Parse query string parameters
    if parsed.query:
        query_params = parse_qs(parsed.query)
        for key, values in query_params.items():
            value = values[0] if len(values) == 1 else values
            # Map common parameter names
            if key == "connect_timeout":
                params["timeout"] = float(value) if isinstance(value, str) else value
            elif key == "dbname":
                params["database"] = value
            elif key == "sslmode":
                params["sslmode"] = value
            else:
                params[key] = value

    return params


def connect(
    dsn: str | None = None,
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    timeout: float | None = None,
    autocommit: bool = True,
    **kwargs: Any,
) -> Connection:
    """
    Create a new database connection.

    This is the main entry point for connecting to a Ducklingaling server.
    You can connect using either a connection string (DSN) or individual parameters.

    Args:
        dsn: PostgreSQL-style connection string (e.g., "postgresql://user:pass@host:port/db")
        host: Server hostname or IP address (default: "localhost")
        port: Server port number (default: 5432)
        database: Database name (default: "main")
        user: Username for authentication
        password: Password for authentication
        timeout: Connection timeout in seconds
        autocommit: Enable autocommit mode (default: True)
        **kwargs: Additional connection parameters

    Returns:
        A new Connection object

    Raises:
        OperationalError: If connection fails
        ValueError: If DSN format is invalid

    Example:
        Using individual parameters:
        >>> import ducklingaling
        >>> conn = ducklingaling.connect(host="localhost", database="main")
        >>> cursor = conn.cursor()
        >>> cursor.execute("SELECT 1")
        >>> print(cursor.fetchone())
        (1,)
        >>> conn.close()

        Using a connection string:
        >>> conn = ducklingaling.connect("postgresql://user:pass@localhost:5432/mydb")
        >>> conn = ducklingaling.connect("postgres://localhost/main")  # Also works
    """
    # If DSN provided, parse it and merge with explicit parameters
    if dsn is not None:
        dsn_params = parse_dsn(dsn)
        # Explicit parameters override DSN values
        if host != "localhost":
            dsn_params["host"] = host
        if port != 5432:
            dsn_params["port"] = port
        if database != "main":
            dsn_params["database"] = database
        if user is not None:
            dsn_params["user"] = user
        if password is not None:
            dsn_params["password"] = password
        if timeout is not None:
            dsn_params["timeout"] = timeout
        dsn_params["autocommit"] = autocommit
        dsn_params.update(kwargs)
        return Connection(**dsn_params)

    return Connection(
        host=host,
        port=port,
        database=database,
        user=user,
        password=password,
        timeout=timeout,
        autocommit=autocommit,
        **kwargs,
    )


def create_pool(
    minconn: int = 1,
    maxconn: int = 10,
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    **kwargs: Any,
) -> ConnectionPool:
    """
    Create a connection pool for managing database connections.

    This function provides a convenient way to create a ConnectionPool instance
    for thread-safe connection pooling. The pool maintains a minimum number of
    connections and can grow up to a maximum number as needed.

    Args:
        minconn: Minimum number of connections to maintain (default: 1)
        maxconn: Maximum number of connections allowed (default: 10)
        host: Server hostname or IP address (default: "localhost")
        port: Server port number (default: 5432)
        database: Database name (default: "main")
        user: Username for authentication
        password: Password for authentication
        **kwargs: Additional connection parameters

    Returns:
        A new ConnectionPool object

    Raises:
        InterfaceError: If minconn < 0, maxconn <= 0, or maxconn < minconn
        OperationalError: If initial connection creation fails

    Example:
        >>> import ducklingaling
        >>> pool = ducklingaling.create_pool(
        ...     minconn=2,
        ...     maxconn=10,
        ...     host="localhost",
        ...     database="main"
        ... )
        >>> with pool.connection() as conn:
        ...     cursor = conn.cursor()
        ...     cursor.execute("SELECT 1")
        ...     print(cursor.fetchone())
        (1,)
        >>> pool.closeall()
    """
    return ConnectionPool(
        min_size=minconn,
        max_size=maxconn,
        host=host,
        port=port,
        database=database,
        user=user,
        password=password,
        **kwargs,
    )


__all__ = [
    # Connection function and class
    "connect",
    "parse_dsn",
    "Connection",
    # Connection pool function and class
    "create_pool",
    "ConnectionPool",
    # DuckLake mixin
    "DuckLakeMixin",
    # Async submodule
    "aio",
    # DB-API 2.0 exceptions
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
    # DB-API 2.0 type objects
    "STRING",
    "BINARY",
    "NUMBER",
    "DATETIME",
    "ROWID",
    "DBAPITypeObject",
    # DB-API 2.0 type constructors
    "Date",
    "Time",
    "Timestamp",
    "DateFromTicks",
    "TimeFromTicks",
    "TimestampFromTicks",
    "Binary",
    # Module metadata
    "__version__",
    "apilevel",
    "threadsafety",
    "paramstyle",
]
