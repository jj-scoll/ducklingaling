"""Unit tests for new library features.

Tests for:
- parse_dsn: Connection string URL parsing
- connection.ping(): Health check
- Error context: Query information in exceptions
- Query logging hooks
- pool.stats(): Pool metrics
"""

from unittest.mock import MagicMock, call, patch

import pytest

import ducklingaling
from ducklingaling import parse_dsn
from ducklingaling.connection import Connection
from ducklingaling.cursor import Cursor, QueryHook
from ducklingaling.exceptions import (
    DatabaseError,
    Error,
    IntegrityError,
    OperationalError,
    ProgrammingError,
    map_psycopg2_exception,
)
from ducklingaling.pool import ConnectionPool


class TestParseDsn:
    """Tests for parse_dsn function."""

    def test_parse_basic_url(self):
        """Test parsing basic PostgreSQL URL."""
        result = parse_dsn("postgresql://localhost/mydb")
        assert result["host"] == "localhost"
        assert result["database"] == "mydb"

    def test_parse_full_url(self):
        """Test parsing URL with all components."""
        result = parse_dsn("postgresql://user:password@localhost:5432/mydb")
        assert result["host"] == "localhost"
        assert result["port"] == 5432
        assert result["database"] == "mydb"
        assert result["user"] == "user"
        assert result["password"] == "password"

    def test_parse_postgres_scheme(self):
        """Test postgres:// scheme is accepted."""
        result = parse_dsn("postgres://localhost/mydb")
        assert result["host"] == "localhost"
        assert result["database"] == "mydb"

    def test_parse_with_query_params(self):
        """Test parsing URL with query parameters."""
        result = parse_dsn("postgresql://localhost/mydb?connect_timeout=10&sslmode=require")
        assert result["host"] == "localhost"
        assert result["database"] == "mydb"
        assert result["timeout"] == 10.0
        assert result["sslmode"] == "require"

    def test_parse_with_dbname_param(self):
        """Test dbname query parameter overrides path."""
        result = parse_dsn("postgresql://localhost?dbname=otherdb")
        assert result["database"] == "otherdb"

    def test_parse_special_characters_in_password(self):
        """Test parsing URL with special characters in password."""
        result = parse_dsn("postgresql://user:p%40ssw0rd@localhost/mydb")
        assert result["password"] == "p@ssw0rd"

    def test_parse_ipv4_host(self):
        """Test parsing URL with IPv4 address."""
        result = parse_dsn("postgresql://192.168.1.100:5432/mydb")
        assert result["host"] == "192.168.1.100"
        assert result["port"] == 5432

    def test_parse_no_database(self):
        """Test parsing URL without database."""
        result = parse_dsn("postgresql://localhost:5432")
        assert result["host"] == "localhost"
        assert result["port"] == 5432
        assert "database" not in result

    def test_parse_invalid_scheme_raises(self):
        """Test invalid scheme raises ValueError."""
        with pytest.raises(ValueError, match="Invalid DSN format"):
            parse_dsn("mysql://localhost/mydb")

    def test_parse_empty_string_raises(self):
        """Test empty string raises ValueError."""
        with pytest.raises(ValueError, match="Invalid DSN format"):
            parse_dsn("")

    def test_parse_no_scheme_raises(self):
        """Test missing scheme raises ValueError."""
        with pytest.raises(ValueError, match="Invalid DSN format"):
            parse_dsn("localhost/mydb")


class TestConnectWithDsn:
    """Tests for connect() with DSN parameter."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connect_with_dsn(self, mock_connect):
        """Test connecting with DSN string."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = ducklingaling.connect("postgresql://testuser:testpass@testhost:5433/testdb")

        call_kwargs = mock_connect.call_args[1]
        assert call_kwargs["host"] == "testhost"
        assert call_kwargs["port"] == 5433
        assert call_kwargs["dbname"] == "testdb"
        assert call_kwargs["user"] == "testuser"
        assert call_kwargs["password"] == "testpass"

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connect_dsn_with_override(self, mock_connect):
        """Test DSN with explicit parameter override."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        # Database in DSN should be overridden
        conn = ducklingaling.connect(
            "postgresql://localhost/original_db",
            database="override_db",
        )

        call_kwargs = mock_connect.call_args[1]
        assert call_kwargs["dbname"] == "override_db"


class TestConnectionPing:
    """Tests for connection.ping() method."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_returns_true_when_alive(self, mock_connect):
        """Test ping returns True for healthy connection."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=False)
        mock_connect.return_value = mock_conn

        conn = Connection()
        result = conn.ping()

        assert result is True
        mock_cursor.execute.assert_called_once_with("SELECT 1")

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_returns_false_when_closed(self, mock_connect):
        """Test ping returns False for closed connection."""
        mock_conn = MagicMock()
        mock_conn.closed = 1  # Connection is closed
        mock_connect.return_value = mock_conn

        conn = Connection()
        result = conn.ping()

        assert result is False

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_returns_false_on_error(self, mock_connect):
        """Test ping returns False when query fails."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_cursor.execute.side_effect = Exception("Connection lost")
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=False)
        mock_connect.return_value = mock_conn

        conn = Connection()
        result = conn.ping()

        assert result is False


class TestErrorContext:
    """Tests for query context in exceptions."""

    def test_error_with_query(self):
        """Test Error includes query in message."""
        e = Error("table not found", query="SELECT * FROM missing")
        assert "Query: SELECT * FROM missing" in str(e)
        assert e.query == "SELECT * FROM missing"

    def test_error_with_query_and_params(self):
        """Test Error includes params in message."""
        e = Error("invalid value", query="INSERT INTO t VALUES (%s)", params=(123,))
        assert "Query: INSERT INTO t VALUES (%s)" in str(e)
        assert "Params: (123,)" in str(e)
        assert e.params == (123,)

    def test_error_truncates_long_query(self):
        """Test long queries are truncated in message."""
        long_query = "SELECT " + "x, " * 100 + "y FROM t"
        e = Error("syntax error", query=long_query)

        # Message should be truncated
        assert len(str(e)) < len(long_query) + 100
        assert "..." in str(e)

        # But full query preserved in attribute
        assert e.query == long_query

    def test_error_message_property(self):
        """Test message property returns original message."""
        e = Error("original message", query="SELECT 1")
        assert e.message == "original message"
        assert "Query:" in str(e)

    def test_map_exception_with_query(self):
        """Test map_psycopg2_exception includes query context."""
        import psycopg2

        pg_error = psycopg2.ProgrammingError("relation does not exist")
        result = map_psycopg2_exception(
            pg_error,
            query="SELECT * FROM nonexistent",
            params=None,
        )

        assert isinstance(result, ProgrammingError)
        assert result.query == "SELECT * FROM nonexistent"
        assert "Query:" in str(result)

    def test_all_exception_types_support_query(self):
        """Test all exception types accept query parameter."""
        for exc_class in [
            DatabaseError,
            OperationalError,
            ProgrammingError,
            IntegrityError,
        ]:
            e = exc_class("test", query="SELECT 1", params=(1,))
            assert e.query == "SELECT 1"
            assert e.params == (1,)


class TestQueryLoggingHooks:
    """Tests for query logging hooks."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_post_execute_hook_called(self, mock_connect):
        """Test post_execute hook is called with timing."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_pg_cursor = MagicMock()
        mock_conn.cursor.return_value = mock_pg_cursor
        mock_connect.return_value = mock_conn

        hook_calls = []

        def capture_hook(query, params, duration_ms):
            hook_calls.append((query, params, duration_ms))

        conn = Connection()
        cursor = Cursor(conn, post_execute_hook=capture_hook)
        cursor.execute("SELECT 1")

        assert len(hook_calls) == 1
        assert hook_calls[0][0] == "SELECT 1"
        assert hook_calls[0][1] is None  # No params
        assert hook_calls[0][2] is not None  # Duration should be set
        assert hook_calls[0][2] >= 0  # Duration should be non-negative

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_pre_execute_hook_called(self, mock_connect):
        """Test pre_execute hook is called before query."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_pg_cursor = MagicMock()
        mock_conn.cursor.return_value = mock_pg_cursor
        mock_connect.return_value = mock_conn

        hook_calls = []

        def capture_hook(query, params, duration_ms):
            hook_calls.append((query, params, duration_ms))

        conn = Connection()
        cursor = Cursor(conn, pre_execute_hook=capture_hook)
        cursor.execute("SELECT %s", (42,))

        assert len(hook_calls) == 1
        assert hook_calls[0][0] == "SELECT %s"
        assert hook_calls[0][1] == (42,)
        assert hook_calls[0][2] is None  # Duration is None for pre-hook

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_global_hooks(self, mock_connect):
        """Test global hooks apply to all cursors."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_pg_cursor = MagicMock()
        mock_conn.cursor.return_value = mock_pg_cursor
        mock_connect.return_value = mock_conn

        hook_calls = []

        def capture_hook(query, params, duration_ms):
            hook_calls.append(query)

        # Set global hook
        Cursor.set_global_hooks(post_execute=capture_hook)

        try:
            conn = Connection()
            cursor1 = Cursor(conn)
            cursor1.execute("SELECT 1")

            cursor2 = Cursor(conn)
            cursor2.execute("SELECT 2")

            assert len(hook_calls) == 2
            assert "SELECT 1" in hook_calls
            assert "SELECT 2" in hook_calls
        finally:
            # Clean up global hooks
            Cursor.set_global_hooks(post_execute=None)

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_log_queries_flag(self, mock_connect):
        """Test log_queries flag enables logging."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_pg_cursor = MagicMock()
        mock_conn.cursor.return_value = mock_pg_cursor
        mock_connect.return_value = mock_conn

        conn = Connection()

        # This should not raise - just verify the flag is stored
        cursor = Cursor(conn, log_queries=True)
        assert cursor._log_queries is True

        cursor2 = Cursor(conn, log_queries=False)
        assert cursor2._log_queries is False


class TestPoolStats:
    """Tests for pool.stats() method."""

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_initial_state(self, mock_psycopg2):
        """Test stats for new pool."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=10, host="localhost")
        stats = pool.stats()

        assert stats["min_size"] == 2
        assert stats["max_size"] == 10
        assert stats["size"] == 2
        assert stats["available"] == 2
        assert stats["in_use"] == 0
        assert stats["utilization"] == 0.0
        assert stats["closed"] is False

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_with_connections_in_use(self, mock_psycopg2):
        """Test stats when connections are checked out."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=10, host="localhost")
        conn = pool.getconn()

        stats = pool.stats()

        assert stats["available"] == 1
        assert stats["in_use"] == 1
        assert stats["utilization"] == 0.1  # 1/10 = 0.1

        pool.putconn(conn)

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_utilization_calculation(self, mock_psycopg2):
        """Test utilization is calculated correctly."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=0, max_size=4, host="localhost")

        # Get 2 connections
        conn1 = pool.getconn()
        conn2 = pool.getconn()

        stats = pool.stats()

        assert stats["in_use"] == 2
        assert stats["utilization"] == 0.5  # 2/4 = 0.5

        pool.putconn(conn1)
        pool.putconn(conn2)

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_after_closeall(self, mock_psycopg2):
        """Test stats after pool is closed."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=10, host="localhost")
        pool.closeall()

        stats = pool.stats()

        assert stats["closed"] is True
        assert stats["size"] == 0
        assert stats["available"] == 0

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_returns_dict(self, mock_psycopg2):
        """Test stats returns correct type."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=1, max_size=5, host="localhost")
        stats = pool.stats()

        assert isinstance(stats, dict)
        assert all(
            key in stats
            for key in ["min_size", "max_size", "size", "available", "in_use", "utilization", "closed"]
        )


class TestQueryHookType:
    """Tests for QueryHook type alias."""

    def test_query_hook_callable(self):
        """Test QueryHook is properly defined."""
        def my_hook(query: str, params, duration_ms: float | None) -> None:
            pass

        # Should be usable as a type hint (runtime check)
        hook: QueryHook = my_hook
        assert callable(hook)
