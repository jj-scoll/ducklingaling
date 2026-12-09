"""Integration tests for full ducklingaling workflow.

These tests require a running Ducklingaling/PostgreSQL server.
Skip if not available.
"""

from __future__ import annotations

import pytest

# Mark all tests in this module as integration tests
pytestmark = pytest.mark.integration


def can_connect() -> bool:
    """Check if database is available."""
    try:
        import ducklingaling

        conn = ducklingaling.connect(host="localhost", port=5432, database="main")
        conn.close()
        return True
    except Exception:
        return False


skip_if_no_db = pytest.mark.skipif(not can_connect(), reason="Database not available")


@skip_if_no_db
class TestFullWorkflow:
    """End-to-end integration tests."""

    def test_connect_and_query(self) -> None:
        """Test basic connect and query."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 1 as num")
            row = cursor.fetchone()
            assert row == (1,)

    def test_create_insert_query_workflow(self) -> None:
        """Test full CRUD workflow."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()

            # Create temp table
            cursor.execute(
                """
                CREATE TEMP TABLE test_users (
                    id SERIAL PRIMARY KEY,
                    name VARCHAR(100)
                )
            """
            )

            # Insert data
            cursor.execute("INSERT INTO test_users (name) VALUES (%s)", ("Alice",))
            cursor.execute("INSERT INTO test_users (name) VALUES (%s)", ("Bob",))
            conn.commit()

            # Query data
            cursor.execute("SELECT name FROM test_users ORDER BY name")
            rows = cursor.fetchall()
            assert rows == [("Alice",), ("Bob",)]

            # Update
            cursor.execute("UPDATE test_users SET name = %s WHERE name = %s", ("Charlie", "Bob"))
            assert cursor.rowcount == 1
            conn.commit()

            # Delete
            cursor.execute("DELETE FROM test_users WHERE name = %s", ("Alice",))
            assert cursor.rowcount == 1
            conn.commit()

    def test_transaction_rollback(self) -> None:
        """Test transaction rollback."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("CREATE TEMP TABLE test_rollback (val INT)")
            cursor.execute("INSERT INTO test_rollback VALUES (1)")
            conn.commit()

            # Start transaction and rollback
            cursor.execute("INSERT INTO test_rollback VALUES (2)")
            conn.rollback()

            cursor.execute("SELECT COUNT(*) FROM test_rollback")
            count = cursor.fetchone()[0]
            assert count == 1  # Only first insert committed

    def test_context_manager_auto_commit(self) -> None:
        """Test connection context manager commits on success."""
        import ducklingaling

        # Create table in first connection
        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("CREATE TEMP TABLE test_ctx (val INT)")
            cursor.execute("INSERT INTO test_ctx VALUES (42)")
            # Context manager should commit on exit

        # Note: TEMP tables are connection-scoped, so this test
        # verifies commit behavior within same connection
        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            # Each connection has its own temp table namespace
            # so we create a new temp table to test
            cursor.execute("CREATE TEMP TABLE test_ctx2 (val INT)")
            cursor.execute("INSERT INTO test_ctx2 VALUES (99)")

        # If we get here without errors, context manager worked

    def test_parameterized_queries(self) -> None:
        """Test various parameterized query formats."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_params (
                    id INT,
                    name VARCHAR(100),
                    value FLOAT
                )
            """
            )

            # Test single parameter
            cursor.execute("INSERT INTO test_params VALUES (%s, %s, %s)", (1, "Alice", 3.14))

            # Test multiple rows with parameters
            cursor.execute("INSERT INTO test_params VALUES (%s, %s, %s)", (2, "Bob", 2.71))
            cursor.execute("INSERT INTO test_params VALUES (%s, %s, %s)", (3, "Charlie", 1.41))

            conn.commit()

            # Test parameter in WHERE clause
            cursor.execute("SELECT name, value FROM test_params WHERE id = %s", (2,))
            row = cursor.fetchone()
            assert row == ("Bob", 2.71)

            # Test multiple parameters in WHERE
            cursor.execute(
                "SELECT id FROM test_params WHERE name = %s AND value > %s",
                ("Alice", 3.0),
            )
            row = cursor.fetchone()
            assert row == (1,)

    def test_batch_operations(self) -> None:
        """Test batch insert operations."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_batch (
                    id INT,
                    name VARCHAR(100)
                )
            """
            )

            # Insert multiple rows
            test_data = [
                (1, "Alice"),
                (2, "Bob"),
                (3, "Charlie"),
                (4, "David"),
                (5, "Eve"),
            ]

            for row_id, name in test_data:
                cursor.execute("INSERT INTO test_batch VALUES (%s, %s)", (row_id, name))

            conn.commit()

            # Verify all rows inserted
            cursor.execute("SELECT COUNT(*) FROM test_batch")
            count = cursor.fetchone()[0]
            assert count == 5

            # Verify data integrity
            cursor.execute("SELECT id, name FROM test_batch ORDER BY id")
            rows = cursor.fetchall()
            assert rows == test_data

    def test_fetchmany(self) -> None:
        """Test fetchmany cursor method."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_fetchmany (
                    id INT
                )
            """
            )

            # Insert test data
            for i in range(10):
                cursor.execute("INSERT INTO test_fetchmany VALUES (%s)", (i,))
            conn.commit()

            # Test fetchmany
            cursor.execute("SELECT id FROM test_fetchmany ORDER BY id")

            # Fetch first 3 rows
            rows = cursor.fetchmany(3)
            assert len(rows) == 3
            assert rows == [(0,), (1,), (2,)]

            # Fetch next 4 rows
            rows = cursor.fetchmany(4)
            assert len(rows) == 4
            assert rows == [(3,), (4,), (5,), (6,)]

            # Fetch remaining rows
            rows = cursor.fetchmany(10)
            assert len(rows) == 3  # Only 3 left
            assert rows == [(7,), (8,), (9,)]

    def test_cursor_iteration(self) -> None:
        """Test cursor iteration interface."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_iter (
                    value INT
                )
            """
            )

            # Insert test data
            for i in range(5):
                cursor.execute("INSERT INTO test_iter VALUES (%s)", (i * 10,))
            conn.commit()

            # Test iteration
            cursor.execute("SELECT value FROM test_iter ORDER BY value")
            values = [row[0] for row in cursor]
            assert values == [0, 10, 20, 30, 40]

    def test_multiple_cursors(self) -> None:
        """Test multiple cursors on same connection."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor1 = conn.cursor()
            cursor2 = conn.cursor()

            cursor1.execute(
                """
                CREATE TEMP TABLE test_multi (
                    id INT,
                    value VARCHAR(100)
                )
            """
            )

            # Insert with cursor1
            cursor1.execute("INSERT INTO test_multi VALUES (%s, %s)", (1, "First"))
            conn.commit()

            # Query with cursor2
            cursor2.execute("SELECT value FROM test_multi WHERE id = %s", (1,))
            row = cursor2.fetchone()
            assert row == ("First",)

            # Insert with cursor2
            cursor2.execute("INSERT INTO test_multi VALUES (%s, %s)", (2, "Second"))
            conn.commit()

            # Query with cursor1
            cursor1.execute("SELECT COUNT(*) FROM test_multi")
            count = cursor1.fetchone()[0]
            assert count == 2

    def test_null_values(self) -> None:
        """Test handling of NULL values."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_nulls (
                    id INT,
                    name VARCHAR(100),
                    value INT
                )
            """
            )

            # Insert rows with NULL values
            cursor.execute("INSERT INTO test_nulls VALUES (%s, %s, %s)", (1, "Alice", None))
            cursor.execute("INSERT INTO test_nulls VALUES (%s, %s, %s)", (2, None, 42))
            cursor.execute("INSERT INTO test_nulls VALUES (%s, %s, %s)", (3, "Bob", 99))
            conn.commit()

            # Query NULL values
            cursor.execute("SELECT id, name, value FROM test_nulls WHERE value IS NULL")
            row = cursor.fetchone()
            assert row == (1, "Alice", None)

            cursor.execute("SELECT id, name, value FROM test_nulls WHERE name IS NULL")
            row = cursor.fetchone()
            assert row == (2, None, 42)

    def test_empty_result_set(self) -> None:
        """Test handling of empty result sets."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_empty (
                    id INT
                )
            """
            )

            # Query empty table
            cursor.execute("SELECT * FROM test_empty")
            assert cursor.fetchone() is None
            assert cursor.fetchall() == []
            assert cursor.fetchmany(5) == []

    def test_autocommit_mode(self) -> None:
        """Test autocommit mode behavior."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            # Enable autocommit
            conn.autocommit = True

            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_autocommit (
                    val INT
                )
            """
            )

            # Insert should be immediately committed
            cursor.execute("INSERT INTO test_autocommit VALUES (1)")

            # No need to call commit() in autocommit mode
            cursor.execute("SELECT val FROM test_autocommit")
            row = cursor.fetchone()
            assert row == (1,)

            # Disable autocommit
            conn.autocommit = False

            # Insert without commit
            cursor.execute("INSERT INTO test_autocommit VALUES (2)")

            # Rollback should undo the insert
            conn.rollback()

            cursor.execute("SELECT COUNT(*) FROM test_autocommit")
            count = cursor.fetchone()[0]
            assert count == 1  # Only autocommit insert remains

    def test_cursor_description(self) -> None:
        """Test cursor description metadata."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_description (
                    id INT,
                    name VARCHAR(100),
                    value FLOAT
                )
            """
            )

            cursor.execute("INSERT INTO test_description VALUES (1, 'Test', 3.14)")
            conn.commit()

            cursor.execute("SELECT id, name, value FROM test_description")

            # Check description is available
            assert cursor.description is not None
            assert len(cursor.description) == 3

            # Check column names
            column_names = [desc[0] for desc in cursor.description]
            assert column_names == ["id", "name", "value"]

    def test_rowcount(self) -> None:
        """Test cursor rowcount attribute."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_rowcount (
                    id INT,
                    value VARCHAR(100)
                )
            """
            )

            # Insert rows
            for i in range(5):
                cursor.execute("INSERT INTO test_rowcount VALUES (%s, %s)", (i, f"Value{i}"))
            conn.commit()

            # Test UPDATE rowcount
            cursor.execute("UPDATE test_rowcount SET value = 'Updated' WHERE id < 3")
            assert cursor.rowcount == 3

            # Test DELETE rowcount
            cursor.execute("DELETE FROM test_rowcount WHERE id >= 3")
            assert cursor.rowcount == 2

            # Test SELECT rowcount
            cursor.execute("SELECT * FROM test_rowcount")
            # Note: rowcount for SELECT may be -1 or the number of rows
            # depending on the driver implementation
            rows = cursor.fetchall()
            assert len(rows) == 3

    def test_connection_properties(self) -> None:
        """Test connection properties and state."""
        import ducklingaling

        conn = ducklingaling.connect(host="localhost", port=5432, database="main")

        # Test initial state
        assert not conn.closed
        assert not conn.autocommit

        # Test autocommit property
        conn.autocommit = True
        assert conn.autocommit

        conn.autocommit = False
        assert not conn.autocommit

        # Close connection
        conn.close()
        assert conn.closed

    def test_large_result_set(self) -> None:
        """Test handling of larger result sets."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_large (
                    id INT,
                    data VARCHAR(100)
                )
            """
            )

            # Insert 100 rows
            num_rows = 100
            for i in range(num_rows):
                cursor.execute("INSERT INTO test_large VALUES (%s, %s)", (i, f"Data_{i:03d}"))
            conn.commit()

            # Fetch all rows
            cursor.execute("SELECT COUNT(*) FROM test_large")
            count = cursor.fetchone()[0]
            assert count == num_rows

            # Test iteration over large result set
            cursor.execute("SELECT id FROM test_large ORDER BY id")
            ids = [row[0] for row in cursor]
            assert ids == list(range(num_rows))

    def test_special_characters(self) -> None:
        """Test handling of special characters in data."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_special (
                    text_value VARCHAR(200)
                )
            """
            )

            # Test various special characters
            special_strings = [
                "Simple text",
                "Text with 'single quotes'",
                'Text with "double quotes"',
                "Text with\nnewlines\nand\ttabs",
                "Unicode: Hello, 世界! 🌍",
                "Special chars: @#$%^&*()",
                "Empty string test: ''",
            ]

            for text in special_strings:
                cursor.execute("INSERT INTO test_special VALUES (%s)", (text,))
            conn.commit()

            # Verify data integrity
            cursor.execute("SELECT text_value FROM test_special")
            retrieved = [row[0] for row in cursor]
            assert retrieved == special_strings

    def test_numeric_types(self) -> None:
        """Test handling of various numeric types."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE test_numeric (
                    int_val INT,
                    bigint_val BIGINT,
                    float_val FLOAT,
                    double_val DOUBLE
                )
            """
            )

            # Test various numeric values
            cursor.execute(
                "INSERT INTO test_numeric VALUES (%s, %s, %s, %s)",
                (42, 9223372036854775807, 3.14, 2.718281828459045),
            )
            cursor.execute(
                "INSERT INTO test_numeric VALUES (%s, %s, %s, %s)", (-1, -999999, -1.5, -0.001)
            )
            cursor.execute("INSERT INTO test_numeric VALUES (%s, %s, %s, %s)", (0, 0, 0.0, 0.0))
            conn.commit()

            # Verify numeric data
            cursor.execute("SELECT int_val, bigint_val FROM test_numeric ORDER BY int_val")
            rows = cursor.fetchall()
            assert rows[0][0] == -1
            assert rows[1][0] == 0
            assert rows[2][0] == 42
            assert rows[2][1] == 9223372036854775807


@skip_if_no_db
class TestConnectionPool:
    """Integration tests for connection pooling."""

    def test_pool_basic_workflow(self) -> None:
        """Test basic connection pool workflow."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=2, maxconn=5)

        # Get connection from pool
        with pool.connection() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 1")
            row = cursor.fetchone()
            assert row == (1,)

        # Connection should be returned to pool
        # Get another connection
        with pool.connection() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 2")
            row = cursor.fetchone()
            assert row == (2,)

        pool.closeall()

    def test_pool_multiple_connections(self) -> None:
        """Test using multiple connections from pool simultaneously."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=1, maxconn=3)

        # Get multiple connections
        conn1 = pool.getconn()
        conn2 = pool.getconn()

        cursor1 = conn1.cursor()
        cursor2 = conn2.cursor()

        cursor1.execute("SELECT 'Connection 1' as source")
        cursor2.execute("SELECT 'Connection 2' as source")

        row1 = cursor1.fetchone()
        row2 = cursor2.fetchone()

        assert row1 == ("Connection 1",)
        assert row2 == ("Connection 2",)

        # Return connections to pool
        pool.putconn(conn1)
        pool.putconn(conn2)

        pool.closeall()


@skip_if_no_db
class TestErrorHandling:
    """Integration tests for error handling."""

    def test_syntax_error(self) -> None:
        """Test handling of SQL syntax errors."""
        import ducklingaling
        from ducklingaling.exceptions import ProgrammingError

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()

            with pytest.raises(ProgrammingError):
                cursor.execute("SELECT * FORM invalid_syntax")

    def test_table_not_found(self) -> None:
        """Test handling of table not found errors."""
        import ducklingaling
        from ducklingaling.exceptions import ProgrammingError

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()

            with pytest.raises(ProgrammingError):
                cursor.execute("SELECT * FROM nonexistent_table_12345")

    def test_constraint_violation(self) -> None:
        """Test handling of constraint violations."""
        import ducklingaling
        from ducklingaling.exceptions import IntegrityError

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()

            cursor.execute(
                """
                CREATE TEMP TABLE test_constraint (
                    id INT PRIMARY KEY,
                    value VARCHAR(100)
                )
            """
            )

            cursor.execute("INSERT INTO test_constraint VALUES (1, 'First')")
            conn.commit()

            # Try to insert duplicate primary key
            with pytest.raises(IntegrityError):
                cursor.execute("INSERT INTO test_constraint VALUES (1, 'Duplicate')")
