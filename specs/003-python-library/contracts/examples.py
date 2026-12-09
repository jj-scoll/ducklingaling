"""
Example usage of ducklingaling library with full type annotations.

This file demonstrates how the type stubs provide complete type safety
and IDE autocompletion for all common use cases.

Run mypy on this file to verify type safety:
    mypy --strict examples.py
"""

from __future__ import annotations

import asyncio
from typing import Any

import ducklingaling
from ducklingaling import Connection, ConnectionPool, Cursor


def basic_connection() -> None:
    """Basic connection and query example."""
    # Connect to database
    conn: Connection = ducklingaling.connect(
        host="localhost",
        port=5432,
        database="main",
        user="admin",
        password="admin"
    )

    # Create cursor
    cursor: Cursor = conn.cursor()

    # Execute query
    cursor.execute("SELECT id, name, email FROM users WHERE id > %s", (100,))

    # Fetch results
    row: tuple[Any, ...] | None = cursor.fetchone()
    if row:
        user_id: int = row[0]
        name: str = row[1]
        email: str = row[2]
        print(f"User {user_id}: {name} ({email})")

    # Close resources
    cursor.close()
    conn.close()


def context_manager_example() -> None:
    """Using context managers for automatic cleanup."""
    with ducklingaling.connect(
        host="localhost",
        database="main"
    ) as conn:
        with conn.cursor() as cursor:
            # Insert data
            cursor.execute(
                "INSERT INTO users (id, name, email) VALUES (%s, %s, %s)",
                (1, "Alice", "alice@example.com")
            )
            conn.commit()

            # Query data
            cursor.execute("SELECT * FROM users")
            rows: list[tuple[Any, ...]] = cursor.fetchall()
            for row in rows:
                print(row)


def transaction_example() -> None:
    """Transaction handling with commit/rollback."""
    conn = ducklingaling.connect(host="localhost", database="main")

    try:
        cursor = conn.cursor()

        # Begin transaction (implicit)
        cursor.execute("INSERT INTO users VALUES (1, 'Alice', 'alice@example.com')")
        cursor.execute("INSERT INTO users VALUES (2, 'Bob', 'bob@example.com')")

        # Commit transaction
        conn.commit()

    except ducklingaling.DatabaseError as e:
        # Rollback on error
        conn.rollback()
        print(f"Transaction failed: {e}")

    finally:
        conn.close()


def parameterized_queries() -> None:
    """Using parameterized queries to prevent SQL injection."""
    conn = ducklingaling.connect(host="localhost", database="main")
    cursor = conn.cursor()

    # Positional parameters
    cursor.execute(
        "SELECT * FROM users WHERE id = %s AND active = %s",
        (1, True)
    )

    # Named parameters
    cursor.execute(
        "SELECT * FROM users WHERE name = %(name)s AND email = %(email)s",
        {"name": "Alice", "email": "alice@example.com"}
    )

    # Batch insert
    users = [
        (1, "Alice", "alice@example.com"),
        (2, "Bob", "bob@example.com"),
        (3, "Charlie", "charlie@example.com"),
    ]
    cursor.executemany(
        "INSERT INTO users (id, name, email) VALUES (%s, %s, %s)",
        users
    )
    conn.commit()

    cursor.close()
    conn.close()


def iterator_example() -> None:
    """Iterating over results."""
    conn = ducklingaling.connect(host="localhost", database="main")
    cursor = conn.cursor()

    cursor.execute("SELECT id, name FROM users")

    # Iterate over cursor
    for row in cursor:
        user_id: int = row[0]
        name: str = row[1]
        print(f"{user_id}: {name}")

    cursor.close()
    conn.close()


def batch_fetching() -> None:
    """Fetching results in batches."""
    conn = ducklingaling.connect(host="localhost", database="main")
    cursor = conn.cursor()

    # Set batch size
    cursor.arraysize = 100

    cursor.execute("SELECT * FROM large_table")

    # Fetch in batches
    while True:
        rows: list[tuple[Any, ...]] = cursor.fetchmany()
        if not rows:
            break
        print(f"Processing batch of {len(rows)} rows")
        # Process batch...

    cursor.close()
    conn.close()


def connection_pool_example() -> None:
    """Using connection pool for concurrent access."""
    # Create pool
    pool: ConnectionPool = ducklingaling.create_pool(
        min_size=2,
        max_size=10,
        host="localhost",
        database="main",
        user="admin",
        password="admin"
    )

    # Acquire connection from pool
    with pool.acquire() as conn:
        cursor = conn.cursor()
        cursor.execute("SELECT COUNT(*) FROM users")
        result = cursor.fetchone()
        if result:
            count: int = result[0]
            print(f"User count: {count}")

    # Pool statistics
    stats = pool.get_stats()
    print(f"Pool size: {stats.size}, Available: {stats.free_size}")

    # Close pool
    pool.close()


def exception_handling() -> None:
    """Handling different exception types."""
    try:
        conn = ducklingaling.connect(
            host="invalid-host",
            database="main"
        )

    except ducklingaling.OperationalError as e:
        print(f"Connection failed: {e}")

    try:
        conn = ducklingaling.connect(host="localhost", database="main")
        cursor = conn.cursor()

        # Syntax error
        cursor.execute("INVALID SQL")

    except ducklingaling.ProgrammingError as e:
        print(f"SQL syntax error: {e}")

    except ducklingaling.DatabaseError as e:
        print(f"Database error: {e}")

    except ducklingaling.Error as e:
        print(f"Generic database error: {e}")


def type_objects_example() -> None:
    """Using DB-API 2.0 type objects."""
    conn = ducklingaling.connect(host="localhost", database="main")
    cursor = conn.cursor()

    cursor.execute("SELECT id, name, created_at FROM users LIMIT 1")

    # Check column types
    if cursor.description:
        for col in cursor.description:
            name: str = col[0]
            type_code: int = col[1]

            if type_code == ducklingaling.NUMBER.values[0]:  # type: ignore
                print(f"{name} is a number")
            elif type_code == ducklingaling.STRING.values[0]:  # type: ignore
                print(f"{name} is a string")
            elif type_code == ducklingaling.DATETIME.values[0]:  # type: ignore
                print(f"{name} is a datetime")

    cursor.close()
    conn.close()


def pandas_integration() -> None:
    """Using pandas DataFrame integration (requires pandas)."""
    try:
        import ducklingaling.pandas_ext as duck_pandas
        import pandas as pd

        # Connect with pandas support
        conn = duck_pandas.connect(host="localhost", database="main")

        # Query to DataFrame
        df: pd.DataFrame = conn.read_sql(
            "SELECT * FROM users WHERE active = %s",
            (True,),
            index_col='id',
            parse_dates=['created_at']
        )
        print(df.head())
        print(df.dtypes)

        # DataFrame to table
        new_users = pd.DataFrame({
            'id': [1, 2, 3],
            'name': ['Alice', 'Bob', 'Charlie'],
            'email': ['alice@ex.com', 'bob@ex.com', 'charlie@ex.com']
        })
        conn.to_sql(
            new_users,
            'users',
            if_exists='append',
            index=False
        )

        conn.close()

    except ImportError:
        print("pandas not installed, skipping pandas examples")


async def async_example() -> None:
    """Using async/await interface."""
    try:
        import ducklingaling.async_ as duck_async

        # Create async connection
        conn = await duck_async.connect(
            host="localhost",
            database="main",
            user="admin",
            password="admin"
        )

        # Execute query
        cursor = await conn.cursor()
        await cursor.execute("SELECT id, name FROM users")

        # Fetch results
        rows = await cursor.fetchall()
        for row in rows:
            print(row)

        # Async iteration
        await cursor.execute("SELECT * FROM users")
        async for row in cursor:
            print(row)

        await cursor.close()
        await conn.close()

    except ImportError:
        print("Async support not available")


async def async_pool_example() -> None:
    """Using async connection pool."""
    try:
        import ducklingaling.async_ as duck_async

        # Create async pool
        pool = await duck_async.create_pool(
            min_size=2,
            max_size=10,
            host="localhost",
            database="main"
        )

        # Acquire connection
        async with pool.acquire() as conn:
            result = await conn.fetchval("SELECT COUNT(*) FROM users")
            print(f"User count: {result}")

        await pool.close()

    except ImportError:
        print("Async support not available")


async def async_transaction_example() -> None:
    """Using async transactions."""
    try:
        import ducklingaling.async_ as duck_async

        conn = await duck_async.connect(host="localhost", database="main")

        # Transaction context manager
        async with conn.transaction():
            await conn.execute(
                "INSERT INTO users VALUES ($1, $2, $3)",
                1, "Alice", "alice@example.com"
            )
            await conn.execute(
                "INSERT INTO logs VALUES ($1)",
                "User created"
            )
            # Automatically commits on success

        await conn.close()

    except ImportError:
        print("Async support not available")


def module_attributes() -> None:
    """Accessing module-level attributes."""
    # DB-API 2.0 module attributes
    api_level: str = ducklingaling.apilevel
    thread_safety: int = ducklingaling.threadsafety
    param_style: str = ducklingaling.paramstyle

    print(f"API Level: {api_level}")
    print(f"Thread Safety: {thread_safety}")
    print(f"Parameter Style: {param_style}")


def connection_info() -> None:
    """Getting connection information."""
    conn = ducklingaling.connect(host="localhost", database="main")

    # Connection parameters
    params = conn.get_dsn_parameters()
    print(f"Host: {params.get('host')}")
    print(f"Database: {params.get('dbname')}")

    # Server version
    version: int = conn.server_version
    print(f"Server version: {version}")

    # Server parameter
    tz = conn.get_parameter_status("TimeZone")
    print(f"Server timezone: {tz}")

    conn.close()


def main() -> None:
    """Run all examples."""
    print("Running ducklingaling examples...\n")

    print("1. Basic connection")
    basic_connection()

    print("\n2. Context managers")
    context_manager_example()

    print("\n3. Transactions")
    transaction_example()

    print("\n4. Parameterized queries")
    parameterized_queries()

    print("\n5. Iterator")
    iterator_example()

    print("\n6. Batch fetching")
    batch_fetching()

    print("\n7. Connection pool")
    connection_pool_example()

    print("\n8. Exception handling")
    exception_handling()

    print("\n9. Type objects")
    type_objects_example()

    print("\n10. Module attributes")
    module_attributes()

    print("\n11. Connection info")
    connection_info()

    print("\n12. Pandas integration")
    pandas_integration()

    print("\n13. Async examples")
    asyncio.run(async_example())
    asyncio.run(async_pool_example())
    asyncio.run(async_transaction_example())


if __name__ == "__main__":
    main()
