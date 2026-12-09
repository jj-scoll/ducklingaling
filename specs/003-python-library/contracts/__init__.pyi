"""
Type stubs for ducklingaling package.

This file re-exports the main public API for convenient imports.
"""

from __future__ import annotations

from .connection import Connection as Connection
from .cursor import ColumnDescription as ColumnDescription
from .cursor import Cursor as Cursor
from .pool import ConnectionPool as ConnectionPool
from .pool import PoolAcquireContext as PoolAcquireContext
from .pool import PoolClosed as PoolClosed
from .pool import PoolError as PoolError
from .pool import PoolExhausted as PoolExhausted
from .pool import PoolStats as PoolStats
from .pool import PoolTimeout as PoolTimeout

# Re-export main module interface
from .ducklingaling import (
    BINARY as BINARY,
    DATETIME as DATETIME,
    NUMBER as NUMBER,
    ROWID as ROWID,
    STRING as STRING,
    DatabaseError as DatabaseError,
    DataError as DataError,
    DBAPITypeObject as DBAPITypeObject,
    Error as Error,
    IntegrityError as IntegrityError,
    InterfaceError as InterfaceError,
    InternalError as InternalError,
    NotSupportedError as NotSupportedError,
    OperationalError as OperationalError,
    ProgrammingError as ProgrammingError,
    Warning as Warning,
    apilevel as apilevel,
    connect as connect,
    create_pool as create_pool,
    paramstyle as paramstyle,
    threadsafety as threadsafety,
)

__version__: str

__all__ = [
    # Version
    "__version__",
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
    # Classes
    "Connection",
    "Cursor",
    "ColumnDescription",
    "ConnectionPool",
    "PoolAcquireContext",
    "PoolStats",
    "PoolError",
    "PoolTimeout",
    "PoolClosed",
    "PoolExhausted",
]
