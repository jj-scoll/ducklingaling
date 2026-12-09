"""
Pytest configuration and shared fixtures for ducklingaling tests.

This module provides common fixtures for testing the ducklingaling library,
including database connection parameters and mock connection objects.
"""

from typing import Any, Dict

import pytest


@pytest.fixture
def db_connection_params() -> Dict[str, Any]:
    """
    Provide test database connection parameters.

    Returns a dictionary of connection parameters suitable for testing
    against a Ducklingaling instance. These parameters can be used with
    both synchronous (psycopg2) and asynchronous (asyncpg) connections.

    Returns:
        Dict[str, Any]: Connection parameters including:
            - host: Database host (default: localhost)
            - port: Database port (default: 5432)
            - database: Database name (default: test_db)
            - user: Database user (default: test_user)
            - password: Database password (default: test_password)

    Example:
        >>> def test_connection(db_connection_params):
        ...     conn = ducklingaling.connect(**db_connection_params)
        ...     assert conn is not None
    """
    return {
        "host": "localhost",
        "port": 5432,
        "database": "test_db",
        "user": "test_user",
        "password": "test_password",
    }


@pytest.fixture
def db_connection_string(db_connection_params: Dict[str, Any]) -> str:
    """
    Provide a PostgreSQL connection string for testing.

    Constructs a PostgreSQL-compatible connection string from the
    db_connection_params fixture.

    Args:
        db_connection_params: Connection parameters fixture

    Returns:
        str: PostgreSQL connection string in the format:
            postgresql://user:password@host:port/database

    Example:
        >>> def test_connection_string(db_connection_string):
        ...     conn = ducklingaling.connect(db_connection_string)
        ...     assert conn is not None
    """
    params = db_connection_params
    return (
        f"postgresql://{params['user']}:{params['password']}"
        f"@{params['host']}:{params['port']}/{params['database']}"
    )
