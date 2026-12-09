"""Unit tests for Connection class."""

from unittest.mock import MagicMock, patch

import pytest

from ducklingaling.connection import Connection
from ducklingaling.exceptions import InterfaceError


class TestConnection:
    """Tests for Connection class."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_init(self, mock_connect):
        """Test connection initialization."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection(host="localhost", port=5432, database="test")

        mock_connect.assert_called_once()
        call_kwargs = mock_connect.call_args[1]
        assert call_kwargs["host"] == "localhost"
        assert call_kwargs["port"] == 5432
        assert call_kwargs["dbname"] == "test"

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_closed_property(self, mock_connect):
        """Test closed property."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.closed is False

        mock_conn.closed = 1
        assert conn.closed is True

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_close(self, mock_connect):
        """Test close method."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.close()

        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_close_already_closed_raises(self, mock_connect):
        """Test closing already closed connection raises InterfaceError."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(InterfaceError, match="already closed"):
            conn.close()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_commit(self, mock_connect):
        """Test commit method."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.commit()

        mock_conn.commit.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_rollback(self, mock_connect):
        """Test rollback method."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.rollback()

        mock_conn.rollback.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_autocommit_property(self, mock_connect):
        """Test autocommit property."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_conn.autocommit = False
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.autocommit is False

        conn.autocommit = True
        assert mock_conn.autocommit is True

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_context_manager(self, mock_connect):
        """Test connection as context manager."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with Connection() as conn:
            pass

        mock_conn.commit.assert_called_once()
        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_context_manager_with_exception(self, mock_connect):
        """Test context manager rolls back on exception."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with pytest.raises(ValueError), Connection() as conn:
            raise ValueError("test error")

        mock_conn.rollback.assert_called_once()
        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_healthy_connection(self, mock_connect):
        """Test ping returns True for healthy connection."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=False)
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.ping() is True
        mock_cursor.execute.assert_called_with("SELECT 1")

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_closed_connection(self, mock_connect):
        """Test ping returns False for closed connection."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.ping() is False

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_ping_failed_query(self, mock_connect):
        """Test ping returns False when query fails."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_cursor.execute.side_effect = Exception("Connection lost")
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=False)
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.ping() is False
