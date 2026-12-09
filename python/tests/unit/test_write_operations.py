"""Unit tests for INSERT/UPDATE/DELETE operations.

This module tests write operations (INSERT, UPDATE, DELETE) with proper
rowcount verification and exception mapping.
"""

from unittest.mock import MagicMock, patch

import pytest

from ducklingaling.connection import Connection
from ducklingaling.exceptions import (
    DataError,
    IntegrityError,
    ProgrammingError,
)


class TestInsertOperations:
    """Tests for INSERT operations."""

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_single_row_rowcount(self, mock_psycopg2):
        """Test INSERT with single row returns rowcount=1."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES (%s)", ("Alice",))

        # Verify
        assert cursor.rowcount == 1
        mock_cursor.execute.assert_called_once_with(
            "INSERT INTO users (name) VALUES (%s)", ("Alice",)
        )

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_multi_row_rowcount(self, mock_psycopg2):
        """Test INSERT with multiple rows returns correct rowcount."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 3
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES ('Alice'), ('Bob'), ('Charlie')")

        # Verify
        assert cursor.rowcount == 3

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_returning_fetchone(self, mock_psycopg2):
        """Test INSERT...RETURNING returns data via fetchone."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.fetchone.return_value = (42, "Alice")
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT...RETURNING
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES (%s) RETURNING id, name", ("Alice",))

        # Verify
        assert cursor.rowcount == 1
        row = cursor.fetchone()
        assert row == (42, "Alice")
        mock_cursor.fetchone.assert_called_once()

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_returning_multiple_rows(self, mock_psycopg2):
        """Test INSERT...RETURNING with multiple rows."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 2
        mock_cursor.fetchall.return_value = [(1, "Alice"), (2, "Bob")]
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT...RETURNING
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES ('Alice'), ('Bob') RETURNING id, name")

        # Verify
        assert cursor.rowcount == 2
        rows = cursor.fetchall()
        assert len(rows) == 2
        assert rows[0] == (1, "Alice")
        assert rows[1] == (2, "Bob")

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_no_rows(self, mock_psycopg2):
        """Test INSERT with no rows affected (edge case)."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 0
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES (%s)", ("Alice",))

        # Verify
        assert cursor.rowcount == 0


class TestUpdateOperations:
    """Tests for UPDATE operations."""

    @patch("ducklingaling.connection.psycopg2")
    def test_update_single_row_rowcount(self, mock_psycopg2):
        """Test UPDATE with single row returns rowcount=1."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute UPDATE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("UPDATE users SET active = true WHERE id = %s", (1,))

        # Verify
        assert cursor.rowcount == 1
        mock_cursor.execute.assert_called_once_with(
            "UPDATE users SET active = true WHERE id = %s", (1,)
        )

    @patch("ducklingaling.connection.psycopg2")
    def test_update_multiple_rows_rowcount(self, mock_psycopg2):
        """Test UPDATE affecting 5 rows returns rowcount=5."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 5
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute UPDATE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("UPDATE users SET active = true WHERE age > %s", (18,))

        # Verify
        assert cursor.rowcount == 5

    @patch("ducklingaling.connection.psycopg2")
    def test_update_no_matching_rows(self, mock_psycopg2):
        """Test UPDATE with no matching rows returns rowcount=0."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 0
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute UPDATE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("UPDATE users SET active = true WHERE id = %s", (999,))

        # Verify
        assert cursor.rowcount == 0

    @patch("ducklingaling.connection.psycopg2")
    def test_update_returning(self, mock_psycopg2):
        """Test UPDATE...RETURNING returns updated data."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.fetchone.return_value = (1, "Alice", True)
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute UPDATE...RETURNING
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute(
            "UPDATE users SET active = true WHERE id = %s RETURNING id, name, active",
            (1,),
        )

        # Verify
        assert cursor.rowcount == 1
        row = cursor.fetchone()
        assert row == (1, "Alice", True)


class TestDeleteOperations:
    """Tests for DELETE operations."""

    @patch("ducklingaling.connection.psycopg2")
    def test_delete_single_row_rowcount(self, mock_psycopg2):
        """Test DELETE with single row returns rowcount=1."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute DELETE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("DELETE FROM users WHERE id = %s", (1,))

        # Verify
        assert cursor.rowcount == 1
        mock_cursor.execute.assert_called_once_with("DELETE FROM users WHERE id = %s", (1,))

    @patch("ducklingaling.connection.psycopg2")
    def test_delete_multiple_rows_rowcount(self, mock_psycopg2):
        """Test DELETE affecting multiple rows returns correct rowcount."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 10
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute DELETE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("DELETE FROM users WHERE active = false")

        # Verify
        assert cursor.rowcount == 10

    @patch("ducklingaling.connection.psycopg2")
    def test_delete_no_matching_rows(self, mock_psycopg2):
        """Test DELETE affecting 0 rows returns rowcount=0."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 0
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute DELETE
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("DELETE FROM users WHERE id = %s", (999,))

        # Verify
        assert cursor.rowcount == 0

    @patch("ducklingaling.connection.psycopg2")
    def test_delete_returning(self, mock_psycopg2):
        """Test DELETE...RETURNING returns deleted data."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 2
        mock_cursor.fetchall.return_value = [(1, "Alice"), (2, "Bob")]
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute DELETE...RETURNING
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("DELETE FROM users WHERE active = false RETURNING id, name")

        # Verify
        assert cursor.rowcount == 2
        rows = cursor.fetchall()
        assert len(rows) == 2


class TestExecutemanyOperations:
    """Tests for executemany() batch operations."""

    @patch("ducklingaling.connection.psycopg2")
    def test_executemany_batch_insert(self, mock_psycopg2):
        """Test executemany with 10 items for batch insert."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 10
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute executemany
        conn = Connection()
        cursor = conn.cursor()
        users = [
            (1, "Alice"),
            (2, "Bob"),
            (3, "Charlie"),
            (4, "David"),
            (5, "Eve"),
            (6, "Frank"),
            (7, "Grace"),
            (8, "Henry"),
            (9, "Iris"),
            (10, "Jack"),
        ]
        cursor.executemany("INSERT INTO users (id, name) VALUES (%s, %s)", users)

        # Verify
        assert cursor.rowcount == 10
        mock_cursor.executemany.assert_called_once_with(
            "INSERT INTO users (id, name) VALUES (%s, %s)", users
        )

    @patch("ducklingaling.connection.psycopg2")
    def test_executemany_batch_update(self, mock_psycopg2):
        """Test executemany with batch updates."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 5
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute executemany
        conn = Connection()
        cursor = conn.cursor()
        updates = [
            (True, 1),
            (True, 2),
            (False, 3),
            (True, 4),
            (False, 5),
        ]
        cursor.executemany("UPDATE users SET active = %s WHERE id = %s", updates)

        # Verify
        assert cursor.rowcount == 5

    @patch("ducklingaling.connection.psycopg2")
    def test_executemany_empty_list(self, mock_psycopg2):
        """Test executemany with empty parameter list."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 0
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Execute executemany
        conn = Connection()
        cursor = conn.cursor()
        cursor.executemany("INSERT INTO users (id, name) VALUES (%s, %s)", [])

        # Verify
        assert cursor.rowcount == 0


class TestExceptionMapping:
    """Tests for proper exception mapping during write operations.

    Note: psycopg2 exception classes have readonly pgcode attributes, so we
    create mock exceptions that inherit from psycopg2.Error to test the
    exception mapping properly.
    """

    def _create_mock_pg_exception(self, pgcode: str, message: str):
        """Create a mock psycopg2-like exception with specified pgcode."""
        import psycopg2

        class MockPgException(psycopg2.Error):
            def __init__(self, msg, code):
                super().__init__(msg)
                self._pgcode = code

            @property
            def pgcode(self):
                return self._pgcode

        return MockPgException(message, pgcode)

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_unique_violation_maps_to_integrity_error(self, mock_psycopg2):
        """Test unique constraint violation maps to IntegrityError."""
        import psycopg2

        # Setup mock to raise unique violation
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for unique violation (23505)
        exc = self._create_mock_pg_exception("23505", "duplicate key value")
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute INSERT and expect IntegrityError
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(IntegrityError) as exc_info:
            cursor.execute("INSERT INTO users (id, name) VALUES (%s, %s)", (1, "Alice"))

        assert exc_info.value.sqlstate == "23505"

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_foreign_key_violation_maps_to_integrity_error(self, mock_psycopg2):
        """Test foreign key violation maps to IntegrityError."""
        import psycopg2

        # Setup mock to raise foreign key violation
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for foreign key violation (23503)
        exc = self._create_mock_pg_exception("23503", "foreign key constraint")
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute INSERT and expect IntegrityError
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(IntegrityError) as exc_info:
            cursor.execute("INSERT INTO posts (user_id) VALUES (%s)", (999,))

        assert exc_info.value.sqlstate == "23503"

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_not_null_violation_maps_to_integrity_error(self, mock_psycopg2):
        """Test not null violation maps to IntegrityError."""
        import psycopg2

        # Setup mock to raise not null violation
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for not null violation (23502)
        exc = self._create_mock_pg_exception("23502", "null value in column")
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute INSERT and expect IntegrityError
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(IntegrityError) as exc_info:
            cursor.execute("INSERT INTO users (name) VALUES (%s)", (None,))

        assert exc_info.value.sqlstate == "23502"

    @patch("ducklingaling.connection.psycopg2")
    def test_syntax_error_maps_to_programming_error(self, mock_psycopg2):
        """Test SQL syntax error maps to ProgrammingError."""
        import psycopg2

        # Setup mock to raise syntax error
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for syntax error (42601)
        exc = self._create_mock_pg_exception("42601", "syntax error at or near")
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute invalid SQL and expect ProgrammingError
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(ProgrammingError) as exc_info:
            cursor.execute("INSRT INTO users VALUES (1, 'Alice')")

        assert exc_info.value.sqlstate == "42601"

    @patch("ducklingaling.connection.psycopg2")
    def test_undefined_table_maps_to_programming_error(self, mock_psycopg2):
        """Test undefined table maps to ProgrammingError."""
        import psycopg2

        # Setup mock to raise undefined table error
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for undefined table (42P01)
        exc = self._create_mock_pg_exception("42P01", 'relation "nonexistent" does not exist')
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute INSERT on nonexistent table and expect ProgrammingError
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(ProgrammingError) as exc_info:
            cursor.execute("INSERT INTO nonexistent VALUES (1)")

        assert exc_info.value.sqlstate == "42P01"

    @patch("ducklingaling.connection.psycopg2")
    def test_data_error_maps_correctly(self, mock_psycopg2):
        """Test data processing error maps to DataError."""
        import psycopg2

        # Setup mock to raise data error
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0

        # Create exception with pgcode for division by zero (22012)
        exc = self._create_mock_pg_exception("22012", "division by zero")
        mock_cursor.execute.side_effect = exc

        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn
        mock_psycopg2.Error = psycopg2.Error

        # Execute query that causes data error
        conn = Connection()
        cursor = conn.cursor()

        with pytest.raises(DataError) as exc_info:
            cursor.execute("UPDATE users SET ratio = amount / %s", (0,))

        assert exc_info.value.sqlstate == "22012"


class TestTransactionContext:
    """Tests for write operations within transaction context."""

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_commit_in_transaction(self, mock_psycopg2):
        """Test INSERT followed by commit within transaction."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_conn.autocommit = False
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT and commit
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES (%s)", ("Alice",))
        conn.commit()

        # Verify
        assert cursor.rowcount == 1
        mock_conn.commit.assert_called_once()

    @patch("ducklingaling.connection.psycopg2")
    def test_insert_rollback_on_error(self, mock_psycopg2):
        """Test INSERT followed by rollback on error."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_conn.autocommit = False
        mock_psycopg2.connect.return_value = mock_conn

        # Execute INSERT and rollback
        conn = Connection()
        cursor = conn.cursor()
        cursor.execute("INSERT INTO users (name) VALUES (%s)", ("Alice",))
        conn.rollback()

        # Verify
        assert cursor.rowcount == 1
        mock_conn.rollback.assert_called_once()

    @patch("ducklingaling.connection.psycopg2")
    def test_multiple_writes_same_cursor(self, mock_psycopg2):
        """Test multiple write operations using the same cursor."""
        # Setup mock
        mock_conn = MagicMock()
        mock_cursor = MagicMock()
        mock_cursor.closed = 0
        mock_conn.cursor.return_value = mock_cursor
        mock_conn.closed = 0
        mock_psycopg2.connect.return_value = mock_conn

        # Setup different rowcounts for each operation
        mock_cursor.rowcount = 1

        # Execute multiple operations
        conn = Connection()
        cursor = conn.cursor()

        cursor.execute("INSERT INTO users (name) VALUES (%s)", ("Alice",))
        assert cursor.rowcount == 1

        mock_cursor.rowcount = 1
        cursor.execute("UPDATE users SET active = true WHERE name = %s", ("Alice",))
        assert cursor.rowcount == 1

        mock_cursor.rowcount = 1
        cursor.execute("DELETE FROM users WHERE name = %s", ("Alice",))
        assert cursor.rowcount == 1

        # Verify all operations were executed
        assert mock_cursor.execute.call_count == 3
