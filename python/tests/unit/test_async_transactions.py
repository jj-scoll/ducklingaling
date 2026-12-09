"""Unit tests for async transaction functionality."""

from unittest.mock import AsyncMock, MagicMock, patch

import pytest


def create_mock_asyncpg():
    """Create a properly configured mock asyncpg module."""
    mock_asyncpg = MagicMock()
    return mock_asyncpg


def create_mock_connection():
    """Create a mock asyncpg connection with proper sync/async methods."""
    mock_conn = MagicMock()
    mock_conn.is_closed = MagicMock(return_value=False)
    mock_conn.close = AsyncMock()
    mock_conn.execute = AsyncMock(return_value="OK")
    mock_conn.fetch = AsyncMock(return_value=[])
    return mock_conn


def create_mock_transaction():
    """Create a mock asyncpg transaction."""
    mock_txn = MagicMock()
    mock_txn.start = AsyncMock()
    mock_txn.commit = AsyncMock()
    mock_txn.rollback = AsyncMock()
    return mock_txn


@pytest.mark.asyncio
async def test_transaction_start():
    """Test that AsyncTransaction.start() begins a transaction."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()
                txn = conn.transaction()
                await txn.start()

                mock_txn.start.assert_called_once()


@pytest.mark.asyncio
async def test_transaction_commit():
    """Test that commit() commits the transaction."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()
                txn = conn.transaction()
                await txn.start()
                await txn.commit()

                mock_txn.commit.assert_called_once()


@pytest.mark.asyncio
async def test_transaction_rollback():
    """Test that rollback() rolls back the transaction."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()
                txn = conn.transaction()
                await txn.start()
                await txn.rollback()

                mock_txn.rollback.assert_called_once()


@pytest.mark.asyncio
async def test_transaction_context_manager_commits():
    """Test that context manager commits on success."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()

                async with conn.transaction():
                    pass  # Success

                mock_txn.start.assert_called_once()
                mock_txn.commit.assert_called_once()
                mock_txn.rollback.assert_not_called()


@pytest.mark.asyncio
async def test_transaction_context_manager_rollback_on_exception():
    """Test that context manager rolls back on exception."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()

                with pytest.raises(ValueError):
                    async with conn.transaction():
                        raise ValueError("test")

                mock_txn.rollback.assert_called_once()


@pytest.mark.asyncio
async def test_transaction_method_on_connection():
    """Test that transaction() method on AsyncConnection returns AsyncTransaction."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import AsyncTransaction, connect

                conn = await connect()
                txn = conn.transaction()

                assert isinstance(txn, AsyncTransaction)


@pytest.mark.asyncio
async def test_transaction_context_manager_multiple_operations():
    """Test that context manager handles multiple operations within transaction."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()

                async with conn.transaction():
                    await conn.execute("INSERT INTO users (name) VALUES ($1)", "Alice")
                    await conn.execute("INSERT INTO users (name) VALUES ($1)", "Bob")

                mock_txn.start.assert_called_once()
                mock_txn.commit.assert_called_once()
                mock_txn.rollback.assert_not_called()


@pytest.mark.asyncio
async def test_transaction_rollback_does_not_commit():
    """Test that explicit rollback prevents commit."""
    mock_asyncpg = create_mock_asyncpg()
    mock_conn = create_mock_connection()
    mock_txn = create_mock_transaction()
    mock_conn.transaction = MagicMock(return_value=mock_txn)
    mock_asyncpg.connect = AsyncMock(return_value=mock_conn)

    with patch.dict("sys.modules", {"asyncpg": mock_asyncpg}):
        with patch("ducklingaling._async.asyncpg", mock_asyncpg):
            with patch("ducklingaling._async.HAS_ASYNCPG", True):
                from ducklingaling._async import connect

                conn = await connect()
                txn = conn.transaction()
                await txn.start()
                await txn.rollback()

                mock_txn.rollback.assert_called_once()
                mock_txn.commit.assert_not_called()
