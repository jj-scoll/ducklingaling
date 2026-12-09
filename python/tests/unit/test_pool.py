"""Unit tests for ConnectionPool class."""

from unittest.mock import MagicMock, patch

import pytest

from ducklingaling.exceptions import InterfaceError
from ducklingaling.pool import ConnectionPool


class TestConnectionPool:
    """Tests for ConnectionPool class."""

    @patch("ducklingaling.connection.psycopg2")
    def test_pool_init(self, mock_psycopg2):
        """Test pool initialization."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=10, host="localhost")

        assert pool.min_size == 2
        assert pool.max_size == 10
        assert pool.size == 2  # min_size connections created

    def test_pool_invalid_sizes(self):
        """Test pool raises on invalid sizes."""
        with pytest.raises(InterfaceError):
            ConnectionPool(min_size=-1, max_size=5)

        with pytest.raises(InterfaceError):
            ConnectionPool(min_size=0, max_size=0)

        with pytest.raises(InterfaceError):
            ConnectionPool(min_size=10, max_size=5)

    @patch("ducklingaling.connection.psycopg2")
    def test_getconn(self, mock_psycopg2):
        """Test getting connection from pool."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=1, max_size=5, host="localhost")
        conn = pool.getconn()

        assert conn is not None
        assert pool.available == 0
        assert pool.in_use == 1

    @patch("ducklingaling.connection.psycopg2")
    def test_putconn(self, mock_psycopg2):
        """Test returning connection to pool."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=1, max_size=5, host="localhost")
        conn = pool.getconn()
        pool.putconn(conn)

        assert pool.available == 1
        assert pool.in_use == 0

    @patch("ducklingaling.connection.psycopg2")
    def test_closeall(self, mock_psycopg2):
        """Test closing all connections."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=5, host="localhost")
        pool.closeall()

        assert pool.closed is True

    @patch("ducklingaling.connection.psycopg2")
    def test_context_manager(self, mock_psycopg2):
        """Test pool as context manager."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        with ConnectionPool(min_size=1, max_size=5, host="localhost") as pool:
            conn = pool.getconn()
            pool.putconn(conn)

        assert pool.closed is True

    @patch("ducklingaling.connection.psycopg2")
    def test_connection_context_manager(self, mock_psycopg2):
        """Test pool.connection() context manager."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=1, max_size=5, host="localhost")

        with pool.connection() as conn:
            assert conn is not None

        # Connection should be returned to pool
        assert pool.available == 1

    @patch("ducklingaling.connection.psycopg2")
    def test_resize(self, mock_psycopg2):
        """Test pool resize."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=1, max_size=5, host="localhost")
        pool.resize(min_size=3)

        assert pool.min_size == 3
        assert pool.size >= 3

    @patch("ducklingaling.connection.psycopg2")
    def test_stats(self, mock_psycopg2):
        """Test pool stats method."""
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
        assert stats["utilization"] == 0.1  # 1/10

        pool.putconn(conn)

    @patch("ducklingaling.connection.psycopg2")
    def test_stats_after_close(self, mock_psycopg2):
        """Test stats after pool is closed."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        pool = ConnectionPool(min_size=2, max_size=10, host="localhost")
        pool.closeall()

        stats = pool.stats()
        assert stats["closed"] is True
