"""Unit tests for AsyncConnection class using asyncpg mocks."""

from unittest.mock import AsyncMock, MagicMock, patch

import pytest


# Create mock exception classes that behave properly
class MockPostgresError(Exception):
    """Mock PostgresError for testing."""

    def __init__(self, message, sqlstate=None):
        super().__init__(message)
        self.sqlstate = sqlstate


class MockInterfaceError(Exception):
    """Mock InterfaceError for testing."""

    pass


def create_mock_asyncpg():
    """Create a properly configured mock asyncpg module."""
    mock_asyncpg = MagicMock()
    mock_asyncpg.PostgresError = MockPostgresError
    mock_asyncpg.InterfaceError = MockInterfaceError
    return mock_asyncpg


def create_mock_connection():
    """Create a mock asyncpg connection with proper sync/async methods."""
    mock_conn = MagicMock()
    # Sync method - returns bool directly
    mock_conn.is_closed = MagicMock(return_value=False)
    # Async methods
    mock_conn.close = AsyncMock()
    mock_conn.fetch = AsyncMock(return_value=[])
    mock_conn.fetchrow = AsyncMock(return_value=None)
    mock_conn.fetchval = AsyncMock(return_value=None)
    mock_conn.execute = AsyncMock(return_value="OK")
    mock_conn.transaction = MagicMock()
    return mock_conn


class TestAsyncConnect:
    """Tests for async connect() function."""

    @pytest.mark.asyncio
    async def test_connect_creates_async_connection(self):
        """Test connect() creates AsyncConnection."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect(host="localhost", port=5432, database="test")

                    mock_asyncpg.connect.assert_called_once()
                    call_kwargs = mock_asyncpg.connect.call_args[1]
                    assert call_kwargs["host"] == "localhost"
                    assert call_kwargs["port"] == 5432
                    assert call_kwargs["database"] == "test"

    @pytest.mark.asyncio
    async def test_connect_with_dsn(self):
        """Test connect() with DSN string."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    dsn = "postgresql://user:pass@localhost:5432/testdb"
                    await connect(dsn=dsn)

                    call_kwargs = mock_asyncpg.connect.call_args[1]
                    assert call_kwargs["dsn"] == dsn


class TestAsyncConnectionProperties:
    """Tests for AsyncConnection properties."""

    @pytest.mark.asyncio
    async def test_closed_property_false_when_open(self):
        """Test closed property returns False for open connection."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.is_closed.return_value = False
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    assert conn.closed is False

    @pytest.mark.asyncio
    async def test_closed_property_true_when_closed(self):
        """Test closed property returns True for closed connection."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.is_closed.return_value = True
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    assert conn.closed is True

    @pytest.mark.asyncio
    async def test_closed_property_true_after_close(self):
        """Test closed property returns True after close()."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    await conn.close()
                    assert conn.closed is True


class TestAsyncConnectionClose:
    """Tests for AsyncConnection.close() method."""

    @pytest.mark.asyncio
    async def test_close_closes_underlying_connection(self):
        """Test close() closes underlying asyncpg connection."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    await conn.close()

                    mock_conn.close.assert_called_once()

    @pytest.mark.asyncio
    async def test_close_sets_closed_flag(self):
        """Test close() sets internal closed flag."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    assert conn._closed is False
                    await conn.close()
                    assert conn._closed is True


class TestAsyncConnectionFetch:
    """Tests for AsyncConnection.fetch() method."""

    @pytest.mark.asyncio
    async def test_fetch_returns_list_of_tuples(self):
        """Test fetch() returns list of tuples."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()

        mock_record1 = MagicMock()
        mock_record1.values.return_value = [1, "Alice"]
        mock_record2 = MagicMock()
        mock_record2.values.return_value = [2, "Bob"]
        mock_conn.fetch = AsyncMock(return_value=[mock_record1, mock_record2])

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.fetch("SELECT id, name FROM users")

                    assert result == [(1, "Alice"), (2, "Bob")]

    @pytest.mark.asyncio
    async def test_fetch_with_parameters(self):
        """Test fetch() with query parameters."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()

        mock_record = MagicMock()
        mock_record.values.return_value = [1, "Alice"]
        mock_conn.fetch = AsyncMock(return_value=[mock_record])

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.fetch("SELECT * FROM users WHERE id = $1", 1)

                    assert result == [(1, "Alice")]


class TestAsyncConnectionFetchrow:
    """Tests for AsyncConnection.fetchrow() method."""

    @pytest.mark.asyncio
    async def test_fetchrow_returns_single_tuple(self):
        """Test fetchrow() returns single tuple."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()

        mock_record = MagicMock()
        mock_record.values.return_value = [1, "Alice"]
        mock_conn.fetchrow = AsyncMock(return_value=mock_record)

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.fetchrow("SELECT * FROM users WHERE id = $1", 1)

                    assert result == (1, "Alice")

    @pytest.mark.asyncio
    async def test_fetchrow_returns_none_when_no_result(self):
        """Test fetchrow() returns None when no result."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetchrow = AsyncMock(return_value=None)

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.fetchrow("SELECT * FROM users WHERE id = $1", 999)

                    assert result is None


class TestAsyncConnectionFetchval:
    """Tests for AsyncConnection.fetchval() method."""

    @pytest.mark.asyncio
    async def test_fetchval_returns_single_value(self):
        """Test fetchval() returns single value."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetchval = AsyncMock(return_value=42)

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.fetchval("SELECT COUNT(*) FROM users")

                    assert result == 42


class TestAsyncConnectionExecute:
    """Tests for AsyncConnection.execute() method."""

    @pytest.mark.asyncio
    async def test_execute_returns_status_string(self):
        """Test execute() returns status string."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.execute = AsyncMock(return_value="INSERT 0 1")

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    result = await conn.execute("INSERT INTO users VALUES ($1, $2)", 1, "Alice")

                    assert result == "INSERT 0 1"


class TestAsyncConnectionContextManager:
    """Tests for AsyncConnection async context manager."""

    @pytest.mark.asyncio
    async def test_async_with_context_manager(self):
        """Test async with context manager."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    async with await connect() as conn:
                        assert conn._conn == mock_conn

                    mock_conn.close.assert_called_once()

    @pytest.mark.asyncio
    async def test_context_manager_closes_on_exception(self):
        """Test context manager closes connection on exception."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    with pytest.raises(ValueError):
                        async with await connect() as conn:
                            raise ValueError("Test error")

                    mock_conn.close.assert_called_once()


class TestAsyncExceptionMapping:
    """Tests for exception mapping from asyncpg to ducklingaling."""

    @pytest.mark.asyncio
    async def test_maps_postgres_error_connection_exception(self):
        """Test mapping PostgresError with SQLSTATE 08xxx to OperationalError."""
        from ducklingaling.exceptions import OperationalError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetch = AsyncMock(side_effect=MockPostgresError("Connection failed", "08006"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(OperationalError) as exc_info:
                        await conn.fetch("SELECT 1")

                    assert exc_info.value.sqlstate == "08006"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_data_exception(self):
        """Test mapping PostgresError with SQLSTATE 22xxx to DataError."""
        from ducklingaling.exceptions import DataError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.execute = AsyncMock(side_effect=MockPostgresError("Invalid data", "22001"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(DataError) as exc_info:
                        await conn.execute("INSERT INTO users VALUES ($1)", "x" * 1000)

                    assert exc_info.value.sqlstate == "22001"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_integrity_constraint(self):
        """Test mapping PostgresError with SQLSTATE 23xxx to IntegrityError."""
        from ducklingaling.exceptions import IntegrityError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.execute = AsyncMock(side_effect=MockPostgresError("Duplicate key", "23505"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(IntegrityError) as exc_info:
                        await conn.execute("INSERT INTO users VALUES ($1, $2)", 1, "Alice")

                    assert exc_info.value.sqlstate == "23505"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_syntax_error(self):
        """Test mapping PostgresError with SQLSTATE 42xxx to ProgrammingError."""
        from ducklingaling.exceptions import ProgrammingError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetch = AsyncMock(side_effect=MockPostgresError("Syntax error", "42601"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(ProgrammingError) as exc_info:
                        await conn.fetch("SELCT * FROM users")

                    assert exc_info.value.sqlstate == "42601"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_internal_error(self):
        """Test mapping PostgresError with SQLSTATE XXxxx to InternalError."""
        from ducklingaling.exceptions import InternalError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.execute = AsyncMock(side_effect=MockPostgresError("Internal error", "XX000"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(InternalError) as exc_info:
                        await conn.execute("SELECT 1")

                    assert exc_info.value.sqlstate == "XX000"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_not_supported(self):
        """Test mapping PostgresError with SQLSTATE 0Axxx to NotSupportedError."""
        from ducklingaling.exceptions import NotSupportedError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetchrow = AsyncMock(
            side_effect=MockPostgresError("Feature not supported", "0A000")
        )

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(NotSupportedError) as exc_info:
                        await conn.fetchrow("SELECT 1")

                    assert exc_info.value.sqlstate == "0A000"

    @pytest.mark.asyncio
    async def test_maps_postgres_error_default_to_database_error(self):
        """Test mapping PostgresError with unknown SQLSTATE to DatabaseError."""
        from ducklingaling.exceptions import DatabaseError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetchval = AsyncMock(side_effect=MockPostgresError("Unknown error", "99999"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(DatabaseError) as exc_info:
                        await conn.fetchval("SELECT 1")

                    assert exc_info.value.sqlstate == "99999"

    @pytest.mark.asyncio
    async def test_maps_asyncpg_interface_error(self):
        """Test mapping asyncpg InterfaceError to ducklingaling InterfaceError."""
        from ducklingaling.exceptions import InterfaceError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_conn.fetch = AsyncMock(side_effect=MockInterfaceError("Interface problem"))

        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    with pytest.raises(InterfaceError):
                        await conn.fetch("SELECT 1")


class TestAsyncConnectionCursor:
    """Tests for AsyncConnection.cursor() method."""

    @pytest.mark.asyncio
    async def test_cursor_creates_async_cursor(self):
        """Test cursor() creates AsyncCursor."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import AsyncCursor, connect

                    conn = await connect()
                    cursor = conn.cursor()

                    assert isinstance(cursor, AsyncCursor)

    @pytest.mark.asyncio
    async def test_cursor_raises_when_connection_closed(self):
        """Test cursor() raises InterfaceError when connection is closed."""
        from ducklingaling.exceptions import InterfaceError

        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import connect

                    conn = await connect()
                    await conn.close()

                    with pytest.raises(InterfaceError, match="Connection is closed"):
                        conn.cursor()


class TestAsyncConnectionTransaction:
    """Tests for AsyncConnection.transaction() method."""

    @pytest.mark.asyncio
    async def test_transaction_creates_async_transaction(self):
        """Test transaction() creates AsyncTransaction."""
        mock_asyncpg = create_mock_asyncpg()
        mock_conn = create_mock_connection()
        mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

        with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
            with patch("ducklingaling._async.asyncpg", mock_asyncpg):
                with patch("ducklingaling._async.HAS_ASYNCPG", True):
                    from ducklingaling._async import AsyncTransaction, connect

                    conn = await connect()
                    txn = conn.transaction()

                    assert isinstance(txn, AsyncTransaction)
