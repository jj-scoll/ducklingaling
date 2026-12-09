"""Unit tests for transaction handling."""

from unittest.mock import MagicMock, patch

import pytest

from ducklingaling.connection import Connection, TransactionContext
from ducklingaling.exceptions import InterfaceError


class TestTransactions:
    """Tests for transaction methods."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_commit(self, mock_connect):
        """Test commit() calls underlying psycopg2 commit."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.commit()

        mock_conn.commit.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_commit_closed_connection_raises(self, mock_connect):
        """Test commit on closed connection raises InterfaceError."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(InterfaceError, match="Cannot commit on closed connection"):
            conn.commit()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_rollback(self, mock_connect):
        """Test rollback() calls underlying psycopg2 rollback."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.rollback()

        mock_conn.rollback.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_rollback_closed_connection_raises(self, mock_connect):
        """Test rollback on closed connection raises InterfaceError."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(InterfaceError, match="Cannot rollback on closed connection"):
            conn.rollback()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_autocommit_get(self, mock_connect):
        """Test autocommit property getter."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_conn.autocommit = False
        mock_connect.return_value = mock_conn

        conn = Connection()
        assert conn.autocommit is False

        mock_conn.autocommit = True
        assert conn.autocommit is True

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_autocommit_set(self, mock_connect):
        """Test autocommit property setter."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_conn.autocommit = False
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.autocommit = True

        assert mock_conn.autocommit is True

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_autocommit_set_closed_connection_raises(self, mock_connect):
        """Test setting autocommit on closed connection raises InterfaceError."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(InterfaceError, match="Cannot set autocommit on closed connection"):
            conn.autocommit = True

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_begin(self, mock_connect):
        """Test begin() method starts a transaction."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.begin()

        # Verify cursor was created and BEGIN was executed
        mock_conn.cursor.assert_called_once()
        mock_cursor.execute.assert_called_once_with("BEGIN")

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_begin_closed_connection_raises(self, mock_connect):
        """Test begin() on closed connection raises InterfaceError."""
        mock_conn = MagicMock()
        mock_conn.closed = 1
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(InterfaceError, match="Cannot begin transaction on closed connection"):
            conn.begin()


class TestTransactionContextManager:
    """Tests for transaction() context manager."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_transaction_commits_on_success(self, mock_connect):
        """Test transaction context manager commits on successful exit."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        with conn.transaction():
            pass

        # Verify begin was called (via cursor.execute("BEGIN"))
        mock_cursor.execute.assert_called_once_with("BEGIN")
        # Verify commit was called
        mock_conn.commit.assert_called_once()
        # Verify rollback was NOT called
        mock_conn.rollback.assert_not_called()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_transaction_rolls_back_on_exception(self, mock_connect):
        """Test transaction context manager rolls back on exception."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(ValueError), conn.transaction():
            raise ValueError("test error")

        # Verify begin was called
        mock_cursor.execute.assert_called_once_with("BEGIN")
        # Verify rollback was called
        mock_conn.rollback.assert_called_once()
        # Verify commit was NOT called
        mock_conn.commit.assert_not_called()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_transaction_returns_context_object(self, mock_connect):
        """Test transaction() returns TransactionContext instance."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        tx = conn.transaction()

        assert isinstance(tx, TransactionContext)

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_transaction_multiple_operations(self, mock_connect):
        """Test transaction context with multiple operations."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        with conn.transaction():
            # Simulate multiple operations
            cursor = conn.cursor()
            # Operations would happen here

        # Should only call begin once and commit once
        assert mock_cursor.execute.call_count == 1
        mock_conn.commit.assert_called_once()


class TestConnectionContextManager:
    """Tests for Connection context manager (with conn:)."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_commits_on_success(self, mock_connect):
        """Test Connection context manager commits on successful exit."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with Connection() as conn:
            # Simulate some work
            pass

        # Verify commit was called
        mock_conn.commit.assert_called_once()
        # Verify rollback was NOT called
        mock_conn.rollback.assert_not_called()
        # Verify close was called
        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_rolls_back_on_exception(self, mock_connect):
        """Test Connection context manager rolls back on exception."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with pytest.raises(ValueError), Connection() as conn:
            raise ValueError("test error")

        # Verify rollback was called
        mock_conn.rollback.assert_called_once()
        # Verify commit was NOT called
        mock_conn.commit.assert_not_called()
        # Verify close was called
        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_closes_on_exit(self, mock_connect):
        """Test Connection context manager closes connection on exit."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with Connection() as conn:
            assert conn.closed is False

        # Verify close was called
        mock_conn.close.assert_called_once()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_closes_after_rollback(self, mock_connect):
        """Test Connection context manager closes even after rollback."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with pytest.raises(RuntimeError), Connection() as conn:
            raise RuntimeError("unexpected error")

        # Verify rollback was called before close
        assert mock_conn.rollback.called
        assert mock_conn.close.called

        # Verify order: rollback then close
        calls = [c for c in mock_conn.method_calls if c[0] in ("rollback", "close")]
        assert calls[0][0] == "rollback"
        assert calls[1][0] == "close"

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_returns_connection(self, mock_connect):
        """Test Connection context manager returns Connection instance."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with Connection() as conn:
            assert isinstance(conn, Connection)

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_handles_already_closed(self, mock_connect):
        """Test Connection context manager handles already closed connection gracefully."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        # Simulate connection getting closed within the context
        def close_conn():
            mock_conn.closed = 1

        with Connection() as conn:
            mock_conn.close.side_effect = close_conn
            # Connection will be marked closed after this context

        # Should have attempted to commit and close
        mock_conn.commit.assert_called_once()
        mock_conn.close.assert_called_once()


class TestTransactionEdgeCases:
    """Tests for transaction edge cases and error handling."""

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_nested_transactions_not_supported(self, mock_connect):
        """Test that nested transactions call begin multiple times (no savepoint support)."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        with conn.transaction(), conn.transaction():
            pass

        # Both transactions will call BEGIN (no savepoint logic)
        assert mock_cursor.execute.call_count == 2
        assert all(call[0][0] == "BEGIN" for call in mock_cursor.execute.call_args_list)

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_commit_multiple_times(self, mock_connect):
        """Test calling commit multiple times."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.commit()
        conn.commit()
        conn.commit()

        assert mock_conn.commit.call_count == 3

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_rollback_multiple_times(self, mock_connect):
        """Test calling rollback multiple times."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        conn = Connection()
        conn.rollback()
        conn.rollback()
        conn.rollback()

        assert mock_conn.rollback.call_count == 3

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_transaction_context_with_keyboard_interrupt(self, mock_connect):
        """Test transaction context manager with KeyboardInterrupt."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_cursor = MagicMock()
        mock_conn.cursor.return_value.__enter__ = MagicMock(return_value=mock_cursor)
        mock_conn.cursor.return_value.__exit__ = MagicMock(return_value=None)
        mock_connect.return_value = mock_conn

        conn = Connection()
        with pytest.raises(KeyboardInterrupt), conn.transaction():
            raise KeyboardInterrupt()

        # Should rollback on KeyboardInterrupt
        mock_conn.rollback.assert_called_once()
        mock_conn.commit.assert_not_called()

    @patch("ducklingaling.connection.psycopg2.connect")
    def test_connection_context_with_system_exit(self, mock_connect):
        """Test connection context manager with SystemExit."""
        mock_conn = MagicMock()
        mock_conn.closed = 0
        mock_connect.return_value = mock_conn

        with pytest.raises(SystemExit), Connection() as conn:
            raise SystemExit(1)

        # Should rollback and close on SystemExit
        mock_conn.rollback.assert_called_once()
        mock_conn.close.assert_called_once()
