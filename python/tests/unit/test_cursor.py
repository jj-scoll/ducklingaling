"""Unit tests for Cursor class."""

from unittest.mock import MagicMock

import pytest

from ducklingaling.cursor import Cursor
from ducklingaling.exceptions import InterfaceError


class TestCursor:
    """Tests for Cursor class."""

    def _make_mock_connection(self):
        """Create a mock connection with mock psycopg2 cursor."""
        mock_conn = MagicMock()
        mock_psycopg2_cursor = MagicMock()
        mock_conn._conn.cursor.return_value = mock_psycopg2_cursor
        return mock_conn, mock_psycopg2_cursor

    def test_cursor_init(self):
        """Test cursor initialization."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn)

        assert cursor.connection is mock_conn
        assert cursor.arraysize == 1
        assert cursor.closed is False

    def test_cursor_close(self):
        """Test cursor close."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn)
        cursor.close()

        mock_pg_cursor.close.assert_called_once()
        assert cursor.closed is True

    def test_close_already_closed_raises(self):
        """Test closing already closed cursor raises InterfaceError."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn)
        cursor.close()

        with pytest.raises(InterfaceError, match="closed"):
            cursor.close()

    def test_execute(self):
        """Test execute method."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn)
        result = cursor.execute("SELECT * FROM users WHERE id = %s", (1,))

        mock_pg_cursor.execute.assert_called_once_with("SELECT * FROM users WHERE id = %s", (1,))
        assert result is cursor  # Returns self for chaining

    def test_executemany(self):
        """Test executemany method."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn)
        params = [(1, "Alice"), (2, "Bob")]
        result = cursor.executemany("INSERT INTO users VALUES (%s, %s)", params)

        mock_pg_cursor.executemany.assert_called_once()
        assert result is cursor

    def test_fetchone(self):
        """Test fetchone method."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.fetchone.return_value = (1, "Alice")

        cursor = Cursor(mock_conn)
        row = cursor.fetchone()

        assert row == (1, "Alice")
        mock_pg_cursor.fetchone.assert_called_once()

    def test_fetchmany(self):
        """Test fetchmany method."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.fetchmany.return_value = [(1, "Alice"), (2, "Bob")]

        cursor = Cursor(mock_conn)
        cursor.arraysize = 10
        rows = cursor.fetchmany()

        mock_pg_cursor.fetchmany.assert_called_once_with(10)
        assert len(rows) == 2

    def test_fetchmany_with_size(self):
        """Test fetchmany with explicit size."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.fetchmany.return_value = [(1, "Alice")]

        cursor = Cursor(mock_conn)
        rows = cursor.fetchmany(size=5)

        mock_pg_cursor.fetchmany.assert_called_once_with(5)

    def test_fetchall(self):
        """Test fetchall method."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.fetchall.return_value = [(1, "Alice"), (2, "Bob"), (3, "Charlie")]

        cursor = Cursor(mock_conn)
        rows = cursor.fetchall()

        assert len(rows) == 3
        mock_pg_cursor.fetchall.assert_called_once()

    def test_description(self):
        """Test description property."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
        ]

        cursor = Cursor(mock_conn)
        desc = cursor.description

        assert len(desc) == 2
        assert desc[0][0] == "id"

    def test_rowcount(self):
        """Test rowcount property."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.rowcount = 42

        cursor = Cursor(mock_conn)
        assert cursor.rowcount == 42

    def test_context_manager(self):
        """Test cursor as context manager."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        with Cursor(mock_conn) as cursor:
            cursor.execute("SELECT 1")

        mock_pg_cursor.close.assert_called_once()

    def test_iteration(self):
        """Test cursor iteration."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()
        mock_pg_cursor.__iter__ = MagicMock(return_value=iter([(1,), (2,), (3,)]))

        cursor = Cursor(mock_conn)
        rows = list(cursor)

        assert len(rows) == 3

    def test_execute_with_post_hook(self):
        """Test execute calls post_execute hook with timing."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        hook_calls = []

        def capture_hook(query, params, duration_ms):
            hook_calls.append((query, params, duration_ms))

        cursor = Cursor(mock_conn, post_execute_hook=capture_hook)
        cursor.execute("SELECT 1")

        assert len(hook_calls) == 1
        assert hook_calls[0][0] == "SELECT 1"
        assert hook_calls[0][2] is not None  # Duration should be set
        assert hook_calls[0][2] >= 0

    def test_execute_with_pre_hook(self):
        """Test execute calls pre_execute hook before query."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        hook_calls = []

        def capture_hook(query, params, duration_ms):
            hook_calls.append((query, params, duration_ms))

        cursor = Cursor(mock_conn, pre_execute_hook=capture_hook)
        cursor.execute("SELECT %s", (42,))

        assert len(hook_calls) == 1
        assert hook_calls[0][0] == "SELECT %s"
        assert hook_calls[0][1] == (42,)
        assert hook_calls[0][2] is None  # Duration is None for pre-hook

    def test_log_queries_flag(self):
        """Test log_queries flag is stored on cursor."""
        mock_conn, mock_pg_cursor = self._make_mock_connection()

        cursor = Cursor(mock_conn, log_queries=True)
        assert cursor._log_queries is True

        cursor2 = Cursor(mock_conn, log_queries=False)
        assert cursor2._log_queries is False
