"""Unit tests for AsyncConnectionPool class."""

from unittest.mock import AsyncMock, MagicMock, patch

import pytest


def create_mock_asyncpg():
    """Create a properly configured mock asyncpg module."""
    mock_asyncpg = MagicMock()
    return mock_asyncpg


def create_mock_pool():
    """Create a mock asyncpg pool with proper sync/async methods."""
    mock_pool = MagicMock()
    # Sync methods - return values directly
    mock_pool.get_size = MagicMock(return_value=2)
    mock_pool.get_idle_size = MagicMock(return_value=2)
    mock_pool.terminate = MagicMock()
    # Async methods
    mock_pool.acquire = AsyncMock()
    mock_pool.release = AsyncMock()
    mock_pool.close = AsyncMock()
    return mock_pool


def create_mock_connection():
    """Create a mock asyncpg connection."""
    mock_conn = MagicMock()
    mock_conn.is_closed = MagicMock(return_value=False)
    mock_conn.close = AsyncMock()
    return mock_conn


@pytest.mark.asyncio
async def test_create_pool():
    """Test create_pool() creates AsyncConnectionPool."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_pool.get_size.return_value = 5
    mock_pool.get_idle_size.return_value = 3
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)

                mock_asyncpg.create_pool.assert_called_once()
                assert pool.min_size == 2
                assert pool.max_size == 10


@pytest.mark.asyncio
async def test_create_pool_with_connection_params():
    """Test create_pool() passes connection parameters."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                await create_pool(
                    min_size=2,
                    max_size=10,
                    host="localhost",
                    port=5432,
                    database="testdb",
                    user="testuser",
                    password="testpass",
                )

                call_kwargs = mock_asyncpg.create_pool.call_args[1]
                assert call_kwargs["min_size"] == 2
                assert call_kwargs["max_size"] == 10
                assert call_kwargs["host"] == "localhost"


@pytest.mark.asyncio
async def test_pool_acquire_returns_connection():
    """Test pool.acquire() returns connection."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_conn = create_mock_connection()
    mock_pool.acquire = AsyncMock(return_value=mock_conn)
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool()

                async with pool.acquire() as conn:
                    assert conn is not None
                    assert conn._conn == mock_conn


@pytest.mark.asyncio
async def test_pool_close_closes_all_connections():
    """Test pool.close() closes all connections."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                await pool.close()

                mock_pool.close.assert_called_once()
                assert pool.closed is True


@pytest.mark.asyncio
async def test_pool_context_manager():
    """Test pool context manager (async with pool:)."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                async with await create_pool(min_size=2, max_size=10) as pool:
                    assert pool is not None
                    assert pool.closed is False

                mock_pool.close.assert_called_once()


@pytest.mark.asyncio
async def test_pool_properties_min_size():
    """Test pool.min_size property."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                assert pool.min_size == 2


@pytest.mark.asyncio
async def test_pool_properties_max_size():
    """Test pool.max_size property."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                assert pool.max_size == 10


@pytest.mark.asyncio
async def test_pool_properties_size():
    """Test pool.size property returns current pool size."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_pool.get_size.return_value = 5
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                assert pool.size == 5


@pytest.mark.asyncio
async def test_pool_properties_free_size():
    """Test pool.free_size property returns idle connections count."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_pool.get_idle_size.return_value = 3
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                assert pool.free_size == 3


@pytest.mark.asyncio
async def test_pool_properties_closed():
    """Test pool.closed property."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool()
                assert pool.closed is False

                await pool.close()
                assert pool.closed is True


@pytest.mark.asyncio
async def test_pool_terminate_closes_immediately():
    """Test pool.terminate() closes connections immediately."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool(min_size=2, max_size=10)
                await pool.terminate()

                mock_pool.terminate.assert_called_once()
                assert pool.closed is True


@pytest.mark.asyncio
async def test_pool_acquire_releases_on_exception():
    """Test acquire context manager releases connection even on exception."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_conn = create_mock_connection()
    mock_pool.acquire = AsyncMock(return_value=mock_conn)
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool()

                with pytest.raises(ValueError):
                    async with pool.acquire() as conn:
                        raise ValueError("test error")

                mock_pool.release.assert_called_once()


@pytest.mark.asyncio
async def test_pool_idempotent_close():
    """Test that calling close() multiple times is safe (idempotent)."""
    mock_asyncpg = create_mock_asyncpg()
    mock_pool = create_mock_pool()
    mock_asyncpg.create_pool = AsyncMock(return_value=mock_pool)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import create_pool

                pool = await create_pool()

                await pool.close()
                await pool.close()
                await pool.close()

                mock_pool.close.assert_called_once()
                assert pool.closed is True
