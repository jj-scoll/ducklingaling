"""Unit tests for pandas DataFrame integration."""

from unittest.mock import MagicMock, patch

import pytest

from ducklingaling.cursor import Cursor
from ducklingaling.exceptions import InterfaceError, ProgrammingError


class TestFetchdf:
    """Tests for cursor.fetchdf() method."""

    def _make_mock_cursor(self, description=None, fetchall_return=None):
        """Create a mock cursor with specified description and fetchall return value."""
        mock_conn = MagicMock()
        mock_psycopg2_cursor = MagicMock()
        mock_psycopg2_cursor.description = description
        mock_psycopg2_cursor.fetchall.return_value = fetchall_return or []
        mock_conn._conn.cursor.return_value = mock_psycopg2_cursor

        cursor = Cursor(mock_conn)
        return cursor, mock_psycopg2_cursor

    @patch("ducklingaling._pandas.pd")
    def test_fetchdf_returns_dataframe_with_correct_columns(self, mock_pd):
        """Test fetchdf() returns DataFrame with correct columns."""
        # Setup
        description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
        ]
        rows = [(1, "Alice"), (2, "Bob")]
        cursor, mock_pg_cursor = self._make_mock_cursor(description, rows)

        # Create a mock DataFrame
        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = cursor.fetchdf()

        # Verify
        mock_pd.DataFrame.assert_called_once_with(rows, columns=["id", "name"])
        assert df is mock_dataframe

    @patch("ducklingaling._pandas.pd")
    def test_fetchdf_empty_result_returns_empty_dataframe(self, mock_pd):
        """Test fetchdf() with empty result returns empty DataFrame with correct columns."""
        # Setup
        description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
        ]
        rows = []
        cursor, mock_pg_cursor = self._make_mock_cursor(description, rows)

        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = cursor.fetchdf()

        # Verify - pandas creates empty DataFrame with columns
        mock_pd.DataFrame.assert_called_once_with([], columns=["id", "name"])
        assert df is mock_dataframe

    @patch("ducklingaling._pandas.pd")
    def test_fetchdf_single_column(self, mock_pd):
        """Test fetchdf() with single column result."""
        # Setup
        description = [("count", 20, None, None, None, None, None)]
        rows = [(5,), (10,), (15,)]
        cursor, mock_pg_cursor = self._make_mock_cursor(description, rows)

        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = cursor.fetchdf()

        # Verify
        mock_pd.DataFrame.assert_called_once_with(rows, columns=["count"])
        assert df is mock_dataframe

    @patch("ducklingaling._pandas.pd")
    def test_fetchdf_with_null_values(self, mock_pd):
        """Test fetchdf() handles NULL values correctly."""
        # Setup
        description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
            ("email", 25, None, None, None, None, None),
        ]
        rows = [(1, "Alice", "alice@example.com"), (2, "Bob", None), (3, None, None)]
        cursor, mock_pg_cursor = self._make_mock_cursor(description, rows)

        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = cursor.fetchdf()

        # Verify - pandas handles None naturally
        mock_pd.DataFrame.assert_called_once_with(rows, columns=["id", "name", "email"])
        assert df is mock_dataframe

    @patch("ducklingaling._pandas.pd")
    def test_fetchdf_type_preservation(self, mock_pd):
        """Test fetchdf() preserves various data types."""
        # Setup
        description = [
            ("int_col", 23, None, None, None, None, None),
            ("str_col", 25, None, None, None, None, None),
            ("float_col", 701, None, None, None, None, None),
            ("bool_col", 16, None, None, None, None, None),
        ]
        rows = [(42, "test", 3.14, True), (100, "hello", 2.71, False)]
        cursor, mock_pg_cursor = self._make_mock_cursor(description, rows)

        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = cursor.fetchdf()

        # Verify - pandas DataFrame is called with the rows as-is
        mock_pd.DataFrame.assert_called_once_with(
            rows, columns=["int_col", "str_col", "float_col", "bool_col"]
        )

    def test_fetchdf_no_description_raises_interface_error(self):
        """Test fetchdf() raises InterfaceError when cursor has no description."""
        # Setup - cursor with no description (no query executed)
        cursor, _ = self._make_mock_cursor(description=None, fetchall_return=[])

        # Execute & Verify
        with pytest.raises(InterfaceError, match="No results to fetch"):
            cursor.fetchdf()

    def test_fetchdf_closed_cursor_raises_interface_error(self):
        """Test fetchdf() raises InterfaceError when cursor is closed."""
        # Setup
        description = [("id", 23, None, None, None, None, None)]
        cursor, _ = self._make_mock_cursor(description, [(1,)])
        cursor.close()

        # Execute & Verify
        with pytest.raises(InterfaceError, match="closed"):
            cursor.fetchdf()

    def test_fetchdf_raises_import_error_when_pandas_not_installed(self):
        """Test fetchdf() raises ImportError when pandas is not installed."""
        # Setup cursor
        description = [("id", 23, None, None, None, None, None)]
        cursor, _ = self._make_mock_cursor(description, [(1,)])

        # Mock pandas import to fail
        with patch.dict("sys.modules", {"pandas": None}):
            with patch("ducklingaling._pandas.pd", None):
                # Force re-import to trigger ImportError
                with patch(
                    "builtins.__import__", side_effect=ImportError("No module named 'pandas'")
                ):
                    with pytest.raises(ImportError, match="pandas is required"):
                        cursor.fetchdf()


class TestFetchDataframe:
    """Tests for fetch_dataframe() function."""

    def _make_mock_cursor(self, description=None, fetchall_return=None):
        """Create a mock cursor with specified description and fetchall return value."""
        mock_cursor = MagicMock()
        mock_cursor.description = description
        mock_cursor.fetchall.return_value = fetchall_return or []
        return mock_cursor

    @patch("ducklingaling._pandas.pd")
    def test_fetch_dataframe_basic(self, mock_pd):
        """Test fetch_dataframe() basic functionality."""
        from ducklingaling._pandas import fetch_dataframe

        # Setup
        description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
        ]
        rows = [(1, "Alice"), (2, "Bob")]
        mock_cursor = self._make_mock_cursor(description, rows)

        mock_dataframe = MagicMock()
        mock_pd.DataFrame.return_value = mock_dataframe

        # Execute
        df = fetch_dataframe(mock_cursor)

        # Verify
        mock_cursor.fetchall.assert_called_once()
        mock_pd.DataFrame.assert_called_once_with(rows, columns=["id", "name"])
        assert df is mock_dataframe

    @patch("ducklingaling._pandas.pd")
    def test_fetch_dataframe_no_description_raises_programming_error(self, mock_pd):
        """Test fetch_dataframe() raises ProgrammingError when cursor has no description."""
        from ducklingaling._pandas import fetch_dataframe

        # Setup
        mock_cursor = self._make_mock_cursor(description=None)

        # Execute & Verify
        with pytest.raises(ProgrammingError, match="no description"):
            fetch_dataframe(mock_cursor)


class TestExecuteDF:
    """Tests for execute_df() function."""

    @patch("ducklingaling._pandas.pd")
    def test_execute_df_basic(self, mock_pd):
        """Test execute_df() basic functionality."""
        from ducklingaling._pandas import execute_df

        # Setup mock DataFrame
        mock_df = MagicMock()
        mock_df.itertuples.return_value = [
            (1, "Alice"),
            (2, "Bob"),
            (3, "Charlie"),
        ]

        # Setup mock cursor
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 3

        # Execute
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", mock_df)

        # Verify
        mock_df.itertuples.assert_called_once_with(index=False, name=None)
        mock_cursor.executemany.assert_called_once()
        assert result == 3

    @patch("ducklingaling._pandas.pd")
    def test_execute_df_with_batching(self, mock_pd):
        """Test execute_df() with batch_size parameter."""
        from ducklingaling._pandas import execute_df

        # Setup mock DataFrame with 5 rows
        mock_df = MagicMock()
        mock_df.itertuples.return_value = [(i, f"User{i}") for i in range(1, 6)]

        # Setup mock cursor
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 2  # Will be called multiple times

        # Execute with batch_size=2
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", mock_df, batch_size=2)

        # Verify - should be called 3 times (2+2+1)
        assert mock_cursor.executemany.call_count == 3
        # Total rows: 2 (first batch) + 2 (second batch) + 2 (third batch, but only 1 row)
        # Since rowcount is 2 for first two batches, and 1 for last
        assert result == 6  # 2 + 2 + 2 (default to len(batch) if rowcount > 0)

    @patch("ducklingaling._pandas.pd")
    def test_execute_df_empty_dataframe(self, mock_pd):
        """Test execute_df() with empty DataFrame."""
        from ducklingaling._pandas import execute_df

        # Setup empty DataFrame
        mock_df = MagicMock()
        mock_df.itertuples.return_value = []

        # Setup mock cursor
        mock_cursor = MagicMock()

        # Execute
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", mock_df)

        # Verify
        assert result == 0
        # executemany should not be called if no rows
        mock_cursor.executemany.assert_not_called()

    @patch("ducklingaling._pandas.pd")
    def test_execute_df_single_row(self, mock_pd):
        """Test execute_df() with single row DataFrame."""
        from ducklingaling._pandas import execute_df

        # Setup DataFrame with one row
        mock_df = MagicMock()
        mock_df.itertuples.return_value = [(1, "Alice")]

        # Setup mock cursor
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 1

        # Execute
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", mock_df)

        # Verify
        assert result == 1
        mock_cursor.executemany.assert_called_once()

    @patch("ducklingaling._pandas.pd")
    def test_execute_df_rowcount_negative(self, mock_pd):
        """Test execute_df() when cursor.rowcount is -1."""
        from ducklingaling._pandas import execute_df

        # Setup DataFrame
        mock_df = MagicMock()
        mock_df.itertuples.return_value = [(1, "Alice"), (2, "Bob")]

        # Setup mock cursor with rowcount -1
        mock_cursor = MagicMock()
        mock_cursor.rowcount = -1

        # Execute
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", mock_df)

        # Verify - should use len(batch) when rowcount <= 0
        assert result == 2
        mock_cursor.executemany.assert_called_once()


class TestPandasModule:
    """Tests for _pandas module functions."""

    def test_ensure_pandas_available(self):
        """Test _ensure_pandas() when pandas is available."""
        from ducklingaling._pandas import _ensure_pandas

        # This should not raise if pandas is installed
        pd = _ensure_pandas()
        assert pd is not None
        assert hasattr(pd, "DataFrame")

    def test_ensure_pandas_not_available(self):
        """Test _ensure_pandas() raises ImportError when pandas is unavailable."""
        from ducklingaling._pandas import _ensure_pandas

        # Mock pandas import failure
        with patch.dict("sys.modules", {"pandas": None}):
            with patch("builtins.__import__", side_effect=ImportError("No module named 'pandas'")):
                with pytest.raises(ImportError, match="pandas is required"):
                    _ensure_pandas()


class TestIntegrationWithRealPandas:
    """Integration tests using real pandas library if available."""

    @pytest.mark.skipif(
        not pytest.importorskip("pandas", reason="pandas not installed"),
        reason="pandas not installed",
    )
    def test_fetchdf_creates_real_dataframe(self):
        """Test fetchdf() creates a real pandas DataFrame."""
        import pandas as pd

        # Setup
        description = [
            ("id", 23, None, None, None, None, None),
            ("name", 25, None, None, None, None, None),
        ]
        rows = [(1, "Alice"), (2, "Bob")]

        mock_conn = MagicMock()
        mock_psycopg2_cursor = MagicMock()
        mock_psycopg2_cursor.description = description
        mock_psycopg2_cursor.fetchall.return_value = rows
        mock_conn._conn.cursor.return_value = mock_psycopg2_cursor

        cursor = Cursor(mock_conn)

        # Execute - uses real pandas
        df = cursor.fetchdf()

        # Verify
        assert isinstance(df, pd.DataFrame)
        assert list(df.columns) == ["id", "name"]
        assert len(df) == 2
        assert df.iloc[0]["id"] == 1
        assert df.iloc[0]["name"] == "Alice"
        assert df.iloc[1]["id"] == 2
        assert df.iloc[1]["name"] == "Bob"

    @pytest.mark.skipif(
        not pytest.importorskip("pandas", reason="pandas not installed"),
        reason="pandas not installed",
    )
    def test_execute_df_with_real_dataframe(self):
        """Test execute_df() with real pandas DataFrame."""
        import pandas as pd

        from ducklingaling._pandas import execute_df

        # Setup real DataFrame
        df = pd.DataFrame({"id": [1, 2, 3], "name": ["Alice", "Bob", "Charlie"]})

        # Setup mock cursor
        mock_cursor = MagicMock()
        mock_cursor.rowcount = 3

        # Execute
        result = execute_df(mock_cursor, "INSERT INTO users VALUES (%s, %s)", df)

        # Verify
        assert result == 3
        mock_cursor.executemany.assert_called_once()

        # Verify the actual data passed to executemany
        call_args = mock_cursor.executemany.call_args
        actual_query = call_args[0][0]
        actual_data = call_args[0][1]

        assert actual_query == "INSERT INTO users VALUES (%s, %s)"
        assert len(actual_data) == 3
        assert actual_data[0] == (1, "Alice")
        assert actual_data[1] == (2, "Bob")
        assert actual_data[2] == (3, "Charlie")
