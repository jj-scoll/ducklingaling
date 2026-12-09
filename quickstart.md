# ducklingaling Python Client - Quick Start Guide

**ducklingaling** is a Python client library for connecting to Ducklingaling, a PostgreSQL-compatible database server that stores data as Parquet files. The library is fully DB-API 2.0 compliant and provides both synchronous and asynchronous interfaces.

## Installation

### Basic Installation

```bash
pip install ducklingaling
```

### With Async Support

```bash
pip install ducklingaling[async]
```

### With pandas Integration

```bash
pip install ducklingaling[pandas]
```

### Full Installation (All Features)

```bash
pip install ducklingaling[all]
```

## Prerequisites

- Python 3.9 or higher
- A running Ducklingaling server (see [main README](README.md) for setup)

## Quick Start - Basic Query

The simplest way to connect and query:

```python
import ducklingaling

# Connect to Ducklingaling
conn = ducklingaling.connect(
    host="localhost",
    port=5432,
    user="admin",
    password="secret",
    database="main"
)

# Create a cursor
cursor = conn.cursor()

# Execute a query
cursor.execute("SELECT * FROM users WHERE id = %s", [1])

# Fetch results
row = cursor.fetchone()
print(row)

# Clean up
cursor.close()
conn.close()
```

## Context Manager Pattern (Recommended)

Use context managers for automatic resource cleanup:

```python
import ducklingaling

with ducklingaling.connect(
    host="localhost",
    port=5432,
    user="admin",
    password="secret",
    database="main"
) as conn:
    with conn.cursor() as cur:
        cur.execute("SELECT * FROM users")
        for row in cur:
            print(row)
# Connection automatically closed
```

## Basic Operations

### Fetching Data

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Execute query
        cur.execute("SELECT id, name, email FROM users")

        # Fetch one row
        row = cur.fetchone()
        print(row)  # (1, 'Alice', 'alice@example.com')

        # Fetch many rows
        cur.execute("SELECT * FROM users")
        rows = cur.fetchmany(size=10)

        # Fetch all rows
        cur.execute("SELECT * FROM users")
        all_rows = cur.fetchall()
```

### Parameterized Queries

Always use parameterized queries to prevent SQL injection:

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Single parameter
        cur.execute("SELECT * FROM users WHERE id = %s", [42])

        # Multiple parameters
        cur.execute(
            "SELECT * FROM products WHERE price > %s AND category = %s",
            [100.0, "electronics"]
        )

        # Named parameters (if supported)
        cur.execute(
            "SELECT * FROM users WHERE name = %(name)s",
            {"name": "Alice"}
        )
```

### Inserting Data

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Insert single row (auto-committed with default autocommit=True)
        cur.execute(
            "INSERT INTO users (id, name, email) VALUES (%s, %s, %s)",
            [1, "Alice", "alice@example.com"]
        )

        # Insert multiple rows (executemany)
        users = [
            (2, "Bob", "bob@example.com"),
            (3, "Charlie", "charlie@example.com"),
            (4, "Diana", "diana@example.com")
        ]
        cur.executemany(
            "INSERT INTO users (id, name, email) VALUES (%s, %s, %s)",
            users
        )

        # Get affected row count
        print(f"Inserted {cur.rowcount} rows")
        # No need to call conn.commit() - autocommit is enabled by default
```

### Updating and Deleting Data

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Update (auto-committed)
        cur.execute(
            "UPDATE users SET email = %s WHERE id = %s",
            ["newemail@example.com", 1]
        )
        print(f"Updated {cur.rowcount} rows")

        # Delete (auto-committed)
        cur.execute("DELETE FROM users WHERE id = %s", [5])
        print(f"Deleted {cur.rowcount} rows")
```

## Transaction Management

By default, connections use `autocommit=True`, meaning each statement is automatically committed. This is ideal for most use cases.

### Autocommit Mode (Default)

```python
import ducklingaling

# autocommit=True is the default
conn = ducklingaling.connect(host="localhost", user="admin", password="secret")

cur = conn.cursor()
cur.execute("INSERT INTO users (id, name) VALUES (%s, %s)", [10, "Eve"])
# Automatically committed - no need to call conn.commit()

cur.close()
conn.close()
```

### Explicit Transactions

For multi-statement transactions that need atomicity, disable autocommit:

```python
import ducklingaling

conn = ducklingaling.connect(..., autocommit=False)

try:
    cur = conn.cursor()

    # Multiple operations in a transaction
    cur.execute("INSERT INTO users (id, name) VALUES (%s, %s)", [10, "Eve"])
    cur.execute("UPDATE accounts SET balance = balance - %s WHERE user_id = %s", [100, 10])
    cur.execute("INSERT INTO transactions (user_id, amount) VALUES (%s, %s)", [10, -100])

    # Commit all changes atomically
    conn.commit()
    print("Transaction successful")

except Exception as e:
    # Roll back on error
    conn.rollback()
    print(f"Transaction failed: {e}")
    raise

finally:
    cur.close()
    conn.close()
```

### Transaction Context Manager

```python
with ducklingaling.connect(..., autocommit=False) as conn:
    try:
        with conn.cursor() as cur:
            cur.execute("INSERT INTO ...")
            cur.execute("UPDATE ...")
        conn.commit()
    except:
        conn.rollback()
        raise
```

## Async Usage

For asyncio-based applications, use the async interface:

```python
import asyncio
from ducklingaling import aio

async def main():
    # Async connection
    async with aio.connect(
        host="localhost",
        port=5432,
        user="admin",
        password="secret",
        database="main"
    ) as conn:
        # Execute and fetch
        result = await conn.fetch("SELECT * FROM users WHERE id = $1", 1)
        print(result)

        # Execute without fetching
        await conn.execute(
            "INSERT INTO users (id, name) VALUES ($1, $2)",
            2, "Bob"
        )

        # Fetch single row
        row = await conn.fetchrow("SELECT * FROM users WHERE id = $1", 1)
        print(row)

        # Fetch single value
        count = await conn.fetchval("SELECT COUNT(*) FROM users")
        print(f"Total users: {count}")

# Run the async function
asyncio.run(main())
```

### Async Transactions

```python
async def transfer_funds(from_user, to_user, amount):
    async with aio.connect(...) as conn:
        async with conn.transaction():
            # All operations in this block are atomic
            await conn.execute(
                "UPDATE accounts SET balance = balance - $1 WHERE user_id = $2",
                amount, from_user
            )
            await conn.execute(
                "UPDATE accounts SET balance = balance + $1 WHERE user_id = $2",
                amount, to_user
            )
            # Automatically committed if no exception
            # Automatically rolled back if exception occurs
```

## DataFrame Integration

Work seamlessly with pandas DataFrames (requires `pandas` extra):

```python
import ducklingaling

with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Query and fetch as DataFrame
        cur.execute("SELECT * FROM sales WHERE year = 2024")
        df = cur.fetchdf()

        # Now you have a pandas DataFrame
        print(df.head())
        print(df.describe())

        # Perform pandas operations
        top_products = df.groupby('product')['revenue'].sum().sort_values(ascending=False)
        print(top_products)
```

### Insert DataFrame into Table

Use `executemany` with DataFrame rows:

```python
import pandas as pd
import ducklingaling

# Create a DataFrame
df = pd.DataFrame({
    'id': [1, 2, 3],
    'name': ['Alice', 'Bob', 'Charlie'],
    'score': [95.5, 87.3, 92.1]
})

# Insert into database (auto-committed)
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        # Convert DataFrame to list of tuples for executemany
        cur.executemany(
            "INSERT INTO students (id, name, score) VALUES (%s, %s, %s)",
            df.values.tolist()
        )
```

## Connection Pooling

For multi-threaded applications, use connection pooling:

```python
import ducklingaling
from concurrent.futures import ThreadPoolExecutor, as_completed

# Create a connection pool
pool = ducklingaling.create_pool(
    minconn=5,       # Minimum number of connections
    maxconn=20,      # Maximum number of connections
    host="localhost",
    port=5432,
    user="admin",
    password="secret",
    database="main"
)

def process_user(user_id):
    """Each thread gets its own connection from the pool."""
    with pool.connection() as conn:
        with conn.cursor() as cur:
            cur.execute(
                "SELECT * FROM users WHERE id = %s",
                [user_id]
            )
            return cur.fetchone()

# Process multiple users concurrently
user_ids = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]

with ThreadPoolExecutor(max_workers=5) as executor:
    futures = {executor.submit(process_user, uid): uid for uid in user_ids}

    for future in as_completed(futures):
        user_id = futures[future]
        try:
            result = future.result()
            print(f"User {user_id}: {result}")
        except Exception as e:
            print(f"User {user_id} failed: {e}")

# Close the pool when done
pool.closeall()
```

For simpler single-threaded usage:

```python
# Acquire and use a connection
with pool.connection() as conn:
    with conn.cursor() as cur:
        cur.execute("SELECT * FROM users")
        results = cur.fetchall()
# Connection automatically returned to pool
```

### Async Connection Pool

```python
import asyncio
from ducklingaling import aio

async def main():
    pool = await aio.create_pool(
        host="localhost",
        port=5432,
        user="admin",
        password="secret",
        database="main",
        min_size=5,
        max_size=20
    )

    async with pool.acquire() as conn:
        result = await conn.fetch("SELECT * FROM users")
        print(result)

    await pool.close()

asyncio.run(main())
```

## Error Handling

The library follows DB-API 2.0 exception hierarchy:

```python
from ducklingaling import (
    Error,              # Base exception
    DatabaseError,      # Database-related errors
    InterfaceError,     # Interface/client errors
    DataError,          # Data processing errors
    OperationalError,   # Connection, server errors
    IntegrityError,     # Constraint violations
    InternalError,      # Internal database errors
    ProgrammingError,   # SQL syntax, programming errors
    NotSupportedError   # Unsupported operations
)

try:
    with ducklingaling.connect(...) as conn:
        with conn.cursor() as cur:
            cur.execute("INVALID SQL SYNTAX")

except ProgrammingError as e:
    print(f"SQL syntax error: {e}")

except OperationalError as e:
    print(f"Connection or server error: {e}")

except IntegrityError as e:
    print(f"Constraint violation: {e}")

except DatabaseError as e:
    print(f"Database error: {e}")

except Error as e:
    print(f"General error: {e}")
```

### Connection Error Handling

```python
import ducklingaling
from ducklingaling import OperationalError

try:
    conn = ducklingaling.connect(
        host="nonexistent.host",
        port=5432,
        user="admin",
        password="secret",
        timeout=5  # Connection timeout in seconds
    )
except OperationalError as e:
    print(f"Could not connect to database: {e}")
    # Handle connection failure (retry, fallback, etc.)
```

## Advanced Features

### Column Metadata

Access column information from query results:

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        cur.execute("SELECT id, name, email FROM users")

        # Get column descriptions (DB-API 2.0 7-tuple format)
        # (name, type_code, display_size, internal_size, precision, scale, null_ok)
        for column in cur.description:
            print(f"Column: {column[0]}, Type code: {column[1]}")

        # Fetch results
        results = cur.fetchall()
```

### Streaming Large Results

For large result sets, fetch in batches to avoid memory issues:

```python
with ducklingaling.connect(...) as conn:
    with conn.cursor() as cur:
        cur.execute("SELECT * FROM large_table")

        # Process in batches
        while True:
            rows = cur.fetchmany(size=1000)
            if not rows:
                break

            # Process this batch
            for row in rows:
                process_row(row)
```

## Connection String Format (Async Only)

The async interface supports connection strings:

```python
import asyncio
from ducklingaling import aio

async def main():
    # PostgreSQL-style connection string
    async with aio.connect("postgresql://admin:secret@localhost:5432/main") as conn:
        result = await conn.fetch("SELECT 1")
        print(result)

asyncio.run(main())
```

For synchronous connections, use keyword arguments instead.

## Type Mapping

Ducklingaling/PostgreSQL types are automatically mapped to Python types:

| PostgreSQL Type  | Python Type       |
| ---------------- | ----------------- |
| INTEGER, BIGINT  | int               |
| FLOAT, DOUBLE    | float             |
| NUMERIC, DECIMAL | decimal.Decimal   |
| TEXT, VARCHAR    | str               |
| BOOLEAN          | bool              |
| TIMESTAMP        | datetime.datetime |
| DATE             | datetime.date     |
| TIME             | datetime.time     |
| JSON, JSONB      | dict or list      |
| UUID             | uuid.UUID         |
| BYTEA            | bytes             |

## Performance Tips

1. **Use connection pooling** for multi-threaded applications
2. **Fetch in batches** for large result sets (use `fetchmany()`)
3. **Use parameterized queries** - they're safer and can be more efficient
4. **Reuse connections** - creating connections is expensive
5. **Use async interface** for I/O-bound applications
6. **Use transactions** - batch multiple writes in a single transaction
7. **Close resources** - always close cursors and connections when done

## DuckLake Integration

The Python client includes built-in support for DuckLake features including catalog management, snapshots, time travel, and change tracking.

### Catalog Management

```python
import ducklingaling

conn = ducklingaling.connect(host="localhost", user="admin", password="secret")

# Attach a DuckLake catalog (installs/loads extension automatically)
conn.attach_catalog(
    catalog_path="/data/my_catalog.db",
    data_path="/data/parquet_files",
    name="lake"
)

# Switch between catalogs
conn.use_catalog("lake")

# Detach when done
conn.detach_catalog("lake")
```

### Snapshots & Time Travel

DuckLake automatically creates snapshots on every write. Query historical data:

```python
# List all snapshots (default limit: 1000)
snapshots = conn.list_snapshots()
snapshots = conn.list_snapshots(limit=100)  # custom limit

for snap in snapshots:
    print(f"Snapshot {snap['snapshot_id']} at {snap['snapshot_time']}")
    print(f"  Changes: {snap['changes']}")  # e.g., {'tables_inserted_into': [1]}
    if snap['commit_message']:
        print(f"  Message: {snap['commit_message']}")

# Snapshot fields:
#   snapshot_id: Unique snapshot identifier
#   snapshot_time: When the snapshot was created
#   changes: Map of what changed (e.g., {'tables_inserted_into': [1, 2]})
#   commit_message: Optional commit message
#   commit_extra_info: Optional extra metadata

# Get current snapshot ID
current = conn.get_current_snapshot()

# Query table at a specific version (with optional limit)
old_users = conn.query_at_version('users', version=3)
old_users = conn.query_at_version('users', version=3, limit=100)  # limit rows

# Query table at a specific timestamp (with optional limit)
yesterday_data = conn.query_at_timestamp(
    'users',
    timestamp="2025-01-15 10:30:00",
    limit=1000
)
```

### Change Data Feed (CDC)

Track what changed between snapshots - perfect for ETL, auditing, and sync:

```python
# Get changes between two snapshot IDs (default limit: 10000)
changes = conn.table_changes('users', start=1, end=5)
changes = conn.table_changes('users', start=1, end=5, limit=1000)  # custom limit

for change in changes:
    print(f"{change['change_type']}: {change}")
    # change_type is one of:
    #   'insert' - new row added
    #   'delete' - row removed
    #   'update_preimage' - row before update
    #   'update_postimage' - row after update

# Get changes from the last week using timestamps
recent_changes = conn.table_changes(
    'orders',
    start="now() - INTERVAL '1 week'",
    end="now()"
)

# Process inserts only
inserts = [c for c in changes if c['change_type'] == 'insert']

# Track updates (before/after pairs)
updates = [c for c in changes if 'update' in c['change_type']]
```

### Metadata Introspection

Query database metadata without writing SQL:

```python
# List all tables
tables = conn.list_tables()
for t in tables:
    print(f"{t['schema_name']}.{t['table_name']}")

# List tables in a specific schema
lake_tables = conn.list_tables(schema="lake")

# Describe table columns
columns = conn.describe_table('users')
for col in columns:
    print(f"  {col['column_name']}: {col['data_type']}")

# List all schemas
schemas = conn.list_schemas()

# List all views
views = conn.list_views()

# List installed extensions
extensions = conn.list_extensions()
for ext in extensions:
    print(f"{ext['extension_name']}: loaded={ext.get('loaded', False)}")
```

### Maintenance Operations

Keep your DuckLake catalog healthy:

```python
# Checkpoint - flush all pending writes (all-in-one maintenance)
conn.checkpoint()

# Expire old snapshots (dry_run=True to preview)
expired = conn.expire_snapshots(older_than_days=7, dry_run=True)
print(f"Would expire {len(expired)} snapshots")
conn.expire_snapshots(older_than_days=7)  # Actually expire

# Clean up unreferenced files
cleaned = conn.cleanup_files(older_than_days=7, dry_run=True)
conn.cleanup_files(older_than_days=7)

# Delete orphaned files (not in catalog metadata)
orphans = conn.delete_orphaned_files(older_than_days=7, dry_run=True)
conn.delete_orphaned_files(older_than_days=7)

# Optimize storage
conn.merge_adjacent_files()      # Combine small files
conn.rewrite_data_files()        # Rewrite for better compression
```

### S3 Configuration

Configure S3 access for cloud storage:

```python
# Set S3 region and endpoint
conn.configure_s3(region="us-west-2")
conn.configure_s3(region="us-east-1", endpoint="https://s3.custom.com")

# Create S3 secret using SSO
conn.create_s3_secret(
    credential_source="sso",
    region="us-west-2",
    profile="my-sso-profile"
)

# Create S3 secret using AWS profile
conn.create_s3_secret(
    credential_source="profile",
    region="us-west-2",
    profile="default"
)

# Create S3 secret using explicit credentials
conn.create_s3_secret(
    credential_source="env",
    region="us-west-2",
    key_id="AKIAIOSFODNN7EXAMPLE",
    secret="wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
)

# Create S3 secret using IAM role (EC2/ECS/Lambda)
conn.create_s3_secret(
    credential_source="iam",
    region="us-west-2"
)
```

### Extension Management

Install and load DuckDB extensions:

```python
# Install an extension
conn.install_extension("httpfs")
conn.install_extension("json")

# Load an extension
conn.load_extension("httpfs")
```

### Complete DuckLake Example

```python
import ducklingaling

# Connect (autocommit=True by default)
conn = ducklingaling.connect(
    host="localhost",
    port=5432,
    user="admin",
    password="secret"
)

# Configure S3 for cloud storage
conn.create_s3_secret("profile", region="us-west-2", profile="default")

# Attach catalog stored in S3
conn.attach_catalog(
    "s3://my-bucket/catalog.db",
    "s3://my-bucket/data/",
    name="lake"
)

# Create and populate a table (each statement auto-commits)
cursor = conn.cursor()
cursor.execute("""
    CREATE TABLE lake.events (
        id INTEGER,
        event_type TEXT,
        payload JSON,
        created_at TIMESTAMP DEFAULT now()
    )
""")
cursor.execute("INSERT INTO lake.events VALUES (1, 'click', '{\"page\": \"/home\"}', now())")
cursor.execute("INSERT INTO lake.events VALUES (2, 'view', '{\"page\": \"/products\"}', now())")

# Check snapshot after writes
print(f"Current snapshot: {conn.get_current_snapshot()}")

# More writes...
cursor.execute("UPDATE lake.events SET payload = '{\"page\": \"/home\", \"duration\": 5}' WHERE id = 1")

# See what changed - each snapshot captures table modifications
changes = conn.table_changes('events', start=1, end=conn.get_current_snapshot(), limit=100)
for change in changes:
    print(f"{change['change_type']}: id={change['id']}")

# List snapshots to see history
for snap in conn.list_snapshots(limit=10):
    print(f"Snapshot {snap['snapshot_id']} at {snap['snapshot_time']}: {snap['changes']}")

# Query historical data
v1_data = conn.query_at_version('events', version=1, limit=100)
print(f"Data at version 1: {v1_data}")

# Maintenance
conn.checkpoint()
conn.expire_snapshots(older_than_days=30)

# Cleanup
cursor.close()
conn.close()
```

## Next Steps

- Check out [Ducklingaling architecture](docs/architecture.md)
- Review [PostgreSQL compatibility notes](docs/compatibility.md)

## Getting Help

- GitHub Issues: https://github.com/jj-scoll/ducklingaling/issues
