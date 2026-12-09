"""Integration tests for pandas DataFrame functionality.

These tests require a running database and pandas installed.
"""

import pytest

# Mark all tests as integration tests
pytestmark = pytest.mark.integration


def can_connect():
    """Check if database is available."""
    try:
        import ducklingaling

        conn = ducklingaling.connect(host="localhost", port=5432, database="main")
        conn.close()
        return True
    except Exception:
        return False


def has_pandas():
    """Check if pandas is available."""
    try:
        import pandas

        return True
    except ImportError:
        return False


skip_if_no_db = pytest.mark.skipif(not can_connect(), reason="Database not available")
skip_if_no_pandas = pytest.mark.skipif(not has_pandas(), reason="pandas not installed")


@skip_if_no_db
@skip_if_no_pandas
class TestDataFrameIntegration:
    """Integration tests for DataFrame functionality."""

    def test_fetchdf_basic(self):
        """Test fetchdf returns DataFrame."""
        import pandas as pd

        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 1 as num, 'hello' as text")
            df = cursor.fetchdf()

            assert isinstance(df, pd.DataFrame)
            assert list(df.columns) == ["num", "text"]
            assert len(df) == 1
            assert df.iloc[0]["num"] == 1
            assert df.iloc[0]["text"] == "hello"

    def test_fetchdf_empty_result(self):
        """Test fetchdf with empty result set."""
        import pandas as pd

        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 1 WHERE FALSE")
            df = cursor.fetchdf()

            assert isinstance(df, pd.DataFrame)
            assert len(df) == 0

    def test_fetchdf_type_preservation(self):
        """Test that types are preserved in DataFrame."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("""
                SELECT
                    42 as int_col,
                    3.14 as float_col,
                    'text' as str_col,
                    TRUE as bool_col,
                    CURRENT_DATE as date_col
            """)
            df = cursor.fetchdf()

            assert df.iloc[0]["int_col"] == 42
            assert abs(df.iloc[0]["float_col"] - 3.14) < 0.01
            assert df.iloc[0]["str_col"] == "text"

    def test_fetchdf_with_nulls(self):
        """Test fetchdf handles NULL values."""
        import pandas as pd

        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT NULL as null_col, 1 as int_col")
            df = cursor.fetchdf()

            assert pd.isna(df.iloc[0]["null_col"])
            assert df.iloc[0]["int_col"] == 1

    def test_fetchdf_multiple_rows(self):
        """Test fetchdf with multiple rows."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("""
                SELECT * FROM (VALUES (1, 'a'), (2, 'b'), (3, 'c')) AS t(num, letter)
            """)
            df = cursor.fetchdf()

            assert len(df) == 3
            assert list(df["num"]) == [1, 2, 3]
