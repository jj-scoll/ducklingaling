"""Stress tests for connection pooling.

These tests verify pool behavior under concurrent load.
"""

import threading

import pytest

# Mark all tests as stress tests
pytestmark = pytest.mark.stress


def can_connect():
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
class TestSyncPoolStress:
    """Stress tests for synchronous connection pool."""

    def test_concurrent_pool_access(self):
        """Test pool under concurrent thread access."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=2, maxconn=5)
        results = []
        errors = []

        def worker(worker_id):
            try:
                with pool.connection() as conn:
                    cursor = conn.cursor()
                    cursor.execute("SELECT %s", (worker_id,))
                    row = cursor.fetchone()
                    results.append(row[0])
            except Exception as e:
                errors.append(str(e))

        # Launch 20 workers with only 5 max connections
        threads = []
        for i in range(20):
            t = threading.Thread(target=worker, args=(i,))
            threads.append(t)
            t.start()

        for t in threads:
            t.join(timeout=30)

        pool.closeall()

        assert len(errors) == 0, f"Errors: {errors}"
        assert len(results) == 20

    def test_pool_no_connection_leak(self):
        """Test that connections are properly returned to pool."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=1, maxconn=3)

        # Use connections repeatedly
        for _ in range(10):
            with pool.connection() as conn:
                cursor = conn.cursor()
                cursor.execute("SELECT 1")
                cursor.fetchone()

        # Pool should have connections available
        assert pool.available >= 1

        pool.closeall()

    def test_pool_with_exceptions(self):
        """Test pool handles exceptions correctly."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=1, maxconn=2)

        def worker_with_error():
            try:
                with pool.connection() as conn:
                    cursor = conn.cursor()
                    cursor.execute("SELECT 1")
                    raise ValueError("Intentional error")
            except ValueError:
                pass  # Expected

        # Run many iterations - connections should be returned
        for _ in range(10):
            worker_with_error()

        # Pool should still be usable
        with pool.connection() as conn:
            cursor = conn.cursor()
            cursor.execute("SELECT 1")
            assert cursor.fetchone() == (1,)

        pool.closeall()

    def test_pool_resize_under_load(self):
        """Test pool grows under load."""
        import ducklingaling

        pool = ducklingaling.create_pool(minconn=1, maxconn=5)

        # Initially should have min connections
        initial_size = pool.size

        # Acquire multiple connections
        conns = []
        for _ in range(3):
            conn = pool.getconn()
            conns.append(conn)

        # Pool should have grown
        assert pool.size >= 3

        # Return connections
        for conn in conns:
            pool.putconn(conn)

        pool.closeall()


@skip_if_no_db
class TestAsyncPoolStress:
    """Stress tests for async connection pool."""

    @pytest.mark.asyncio
    async def test_concurrent_async_pool_access(self):
        """Test async pool under concurrent access."""
        import asyncio

        try:
            from ducklingaling import aio
        except ImportError:
            pytest.skip("asyncpg not installed")

        pool = await aio.create_pool(min_size=2, max_size=5)
        results = []
        errors = []

        async def worker(worker_id):
            try:
                async with pool.acquire() as conn:
                    row = await conn.fetchrow("SELECT $1::int as num", worker_id)
                    results.append(row[0])
            except Exception as e:
                errors.append(str(e))

        # Launch 20 concurrent tasks with only 5 max connections
        tasks = [worker(i) for i in range(20)]
        await asyncio.gather(*tasks)

        await pool.close()

        assert len(errors) == 0, f"Errors: {errors}"
        assert len(results) == 20

    @pytest.mark.asyncio
    async def test_async_pool_no_leak(self):
        """Test async pool doesn't leak connections."""
        try:
            from ducklingaling import aio
        except ImportError:
            pytest.skip("asyncpg not installed")

        pool = await aio.create_pool(min_size=1, max_size=3)

        # Use connections repeatedly
        for _ in range(10):
            async with pool.acquire() as conn:
                await conn.fetch("SELECT 1")

        # Pool should have connections available
        assert pool.free_size >= 1

        await pool.close()
