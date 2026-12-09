"""
Type stubs for ducklingaling.pandas_ext - Pandas integration extensions.

Provides pandas DataFrame integration for convenient data analysis workflows.
This module is optional and requires pandas to be installed.
"""

from __future__ import annotations

from typing import TYPE_CHECKING, Any, Literal, Sequence

if TYPE_CHECKING:
    import pandas as pd

from .connection import Connection
from .cursor import Cursor

# Pandas-enabled cursor extension
class PandasCursor(Cursor):
    """
    Cursor with pandas DataFrame support.

    Extends the standard Cursor with methods to fetch results as pandas
    DataFrames for convenient data analysis.

    Example:
        >>> cursor = conn.cursor(cursor_factory=PandasCursor)
        >>> cursor.execute("SELECT * FROM users")
        >>> df = cursor.to_dataframe()
        >>> print(df.dtypes)
    """

    def to_dataframe(
        self,
        *,
        index_col: str | int | Sequence[str | int] | None = None,
        coerce_float: bool = False,
        parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
        columns: Sequence[str] | None = None,
        dtype: dict[str, Any] | None = None,
    ) -> pd.DataFrame:
        """
        Convert current result set to a pandas DataFrame.

        Args:
            index_col: Column(s) to use as index
            coerce_float: Convert numeric columns to float
            parse_dates: Parse date/time columns
            columns: Subset of columns to include
            dtype: Data type for columns

        Returns:
            pandas DataFrame with query results

        Raises:
            ImportError: If pandas is not installed
            InterfaceError: If no query has been executed
            ValueError: If column specifications are invalid

        Example:
            >>> cursor.execute("SELECT id, name, created_at FROM users")
            >>> df = cursor.to_dataframe(
            ...     index_col='id',
            ...     parse_dates=['created_at']
            ... )
            >>> print(df.head())
        """
        ...

    def fetchall_dataframe(
        self,
        *,
        index_col: str | int | Sequence[str | int] | None = None,
        coerce_float: bool = False,
        parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
        columns: Sequence[str] | None = None,
        dtype: dict[str, Any] | None = None,
    ) -> pd.DataFrame:
        """
        Fetch all results as a DataFrame (alias for to_dataframe).

        This is an alias for to_dataframe() for backward compatibility
        and convenience.

        Args:
            index_col: Column(s) to use as index
            coerce_float: Convert numeric columns to float
            parse_dates: Parse date/time columns
            columns: Subset of columns to include
            dtype: Data type for columns

        Returns:
            pandas DataFrame with query results
        """
        ...

# Extension methods for standard Connection
class PandasConnection(Connection):
    """
    Connection with pandas DataFrame support.

    Extends the standard Connection with convenience methods for working
    with pandas DataFrames.

    Example:
        >>> import ducklingaling.pandas_ext as ducklingaling
        >>> conn = ducklingaling.connect(host="localhost", database="main")
        >>> df = conn.read_sql("SELECT * FROM users")
    """

    def read_sql(
        self,
        query: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
        *,
        index_col: str | int | Sequence[str | int] | None = None,
        coerce_float: bool = False,
        parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
        columns: Sequence[str] | None = None,
        dtype: dict[str, Any] | None = None,
        chunksize: int | None = None,
    ) -> pd.DataFrame:
        """
        Execute a query and return results as a DataFrame.

        Args:
            query: SQL query string
            parameters: Query parameters
            index_col: Column(s) to use as index
            coerce_float: Convert numeric columns to float
            parse_dates: Parse date/time columns
            columns: Subset of columns to include
            dtype: Data type for columns
            chunksize: Not supported, raises NotImplementedError

        Returns:
            pandas DataFrame with query results

        Raises:
            ImportError: If pandas is not installed
            NotImplementedError: If chunksize is specified

        Example:
            >>> df = conn.read_sql(
            ...     "SELECT * FROM users WHERE active = %s",
            ...     (True,),
            ...     index_col='id',
            ...     parse_dates=['created_at']
            ... )
        """
        ...

    def read_sql_query(
        self,
        sql: str,
        parameters: Sequence[Any] | dict[str, Any] | None = None,
        *,
        index_col: str | int | Sequence[str | int] | None = None,
        coerce_float: bool = False,
        parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
        columns: Sequence[str] | None = None,
        dtype: dict[str, Any] | None = None,
    ) -> pd.DataFrame:
        """
        Execute a query and return results as a DataFrame (alias for read_sql).

        Args:
            sql: SQL query string
            parameters: Query parameters
            index_col: Column(s) to use as index
            coerce_float: Convert numeric columns to float
            parse_dates: Parse date/time columns
            columns: Subset of columns to include
            dtype: Data type for columns

        Returns:
            pandas DataFrame with query results
        """
        ...

    def to_sql(
        self,
        df: pd.DataFrame,
        name: str,
        *,
        schema: str | None = None,
        if_exists: Literal["fail", "replace", "append"] = "fail",
        index: bool = True,
        index_label: str | Sequence[str] | None = None,
        chunksize: int | None = None,
        dtype: dict[str, Any] | None = None,
        method: Literal["multi"] | None = None,
    ) -> None:
        """
        Write DataFrame to a database table.

        Args:
            df: pandas DataFrame to write
            name: Target table name
            schema: Schema name (optional)
            if_exists: Action if table exists ('fail', 'replace', 'append')
            index: Write DataFrame index as column
            index_label: Column label for index
            chunksize: Rows per batch (optional)
            dtype: Column data types
            method: Insert method ('multi' for batch inserts)

        Raises:
            ImportError: If pandas is not installed
            ValueError: If table exists and if_exists='fail'
            ProgrammingError: If table creation fails

        Example:
            >>> df = pd.DataFrame({
            ...     'id': [1, 2, 3],
            ...     'name': ['Alice', 'Bob', 'Charlie']
            ... })
            >>> conn.to_sql(df, 'users', if_exists='append', index=False)
        """
        ...

# Type mapping utilities
def get_pandas_dtype_map() -> dict[str, str]:
    """
    Get mapping from PostgreSQL types to pandas dtypes.

    Returns:
        Dictionary mapping PostgreSQL type names to pandas dtype strings

    Example:
        >>> dtype_map = get_pandas_dtype_map()
        >>> dtype_map['integer']
        'Int64'
        >>> dtype_map['text']
        'string'
    """
    ...

def infer_sql_type(dtype: Any) -> str:
    """
    Infer SQL type from pandas dtype.

    Args:
        dtype: pandas dtype object

    Returns:
        SQL type name

    Example:
        >>> import pandas as pd
        >>> infer_sql_type(pd.Int64Dtype())
        'BIGINT'
        >>> infer_sql_type(pd.StringDtype())
        'TEXT'
    """
    ...

# Async pandas support
if TYPE_CHECKING:
    from .async_ import AsyncConnection, AsyncCursor

    class AsyncPandasCursor(AsyncCursor):
        """Async cursor with pandas DataFrame support."""

        async def to_dataframe(
            self,
            *,
            index_col: str | int | Sequence[str | int] | None = None,
            coerce_float: bool = False,
            parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
            columns: Sequence[str] | None = None,
            dtype: dict[str, Any] | None = None,
        ) -> pd.DataFrame:
            """Convert result set to DataFrame asynchronously."""
            ...

    class AsyncPandasConnection(AsyncConnection):
        """Async connection with pandas DataFrame support."""

        async def read_sql(
            self,
            query: str,
            *args: Any,
            index_col: str | int | Sequence[str | int] | None = None,
            coerce_float: bool = False,
            parse_dates: bool | Sequence[str] | dict[str, str | dict[str, Any]] = False,
            columns: Sequence[str] | None = None,
            dtype: dict[str, Any] | None = None,
            timeout: float | None = None,
        ) -> pd.DataFrame:
            """Execute query and return DataFrame asynchronously."""
            ...

        async def to_sql(
            self,
            df: pd.DataFrame,
            name: str,
            *,
            schema: str | None = None,
            if_exists: Literal["fail", "replace", "append"] = "fail",
            index: bool = True,
            index_label: str | Sequence[str] | None = None,
            chunksize: int | None = None,
            dtype: dict[str, Any] | None = None,
            method: Literal["multi"] | None = None,
            timeout: float | None = None,
        ) -> None:
            """Write DataFrame to table asynchronously."""
            ...

# Convenience connect function with pandas support
def connect(
    host: str = "localhost",
    port: int = 5432,
    database: str = "main",
    user: str | None = None,
    password: str | None = None,
    **kwargs: Any,
) -> PandasConnection:
    """
    Create connection with pandas support.

    Args:
        host: Server hostname
        port: Server port
        database: Database name
        user: Username
        password: Password
        **kwargs: Additional connection parameters

    Returns:
        PandasConnection object

    Example:
        >>> import ducklingaling.pandas_ext as ducklingaling
        >>> conn = ducklingaling.connect(host="localhost", database="main")
        >>> df = conn.read_sql("SELECT * FROM users")
    """
    ...

__all__ = [
    "PandasCursor",
    "PandasConnection",
    "connect",
    "get_pandas_dtype_map",
    "infer_sql_type",
    "AsyncPandasCursor",
    "AsyncPandasConnection",
]
