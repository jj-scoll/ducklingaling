# ducklingaling Python API Contracts (Type Stubs)

This directory contains Python type stubs (.pyi files) that define the complete API contract for the ducklingaling library.

## Overview

The ducklingaling library provides a DB-API 2.0 compliant interface for connecting to DuckDBLayer servers. These type stubs ensure full type safety and IDE support for Python 3.9+.

## Files

### Core Modules

- **`ducklingaling.pyi`** - Main module interface
  - Module-level attributes (`apilevel`, `threadsafety`, `paramstyle`)
  - Connection factory function (`connect()`)
  - Pool factory function (`create_pool()`)
  - DB-API 2.0 type objects (STRING, BINARY, NUMBER, DATETIME, ROWID)
  - Complete exception hierarchy

- **`connection.pyi`** - Connection class
  - DB-API 2.0 Connection interface
  - Transaction control (commit, rollback)
  - Cursor creation
  - Context manager protocol
  - Extension methods (get_parameter_status, reset, cancel, etc.)

- **`cursor.pyi`** - Cursor class
  - DB-API 2.0 Cursor interface
  - Query execution (execute, executemany)
  - Result fetching (fetchone, fetchmany, fetchall)
  - Iterator protocol
  - Extension methods (copy_from, copy_to, mogrify)

### Optional Modules

- **`pool.pyi`** - Connection pooling
  - ConnectionPool class for managing connection pools
  - Acquire/release operations with context managers
  - Pool statistics and monitoring
  - Pool-specific exceptions

- **`async_.pyi`** - Async/await support
  - AsyncConnection and AsyncCursor classes
  - AsyncConnectionPool for async applications
  - Transaction context managers
  - Full asyncio integration

- **`pandas_ext.pyi`** - Pandas DataFrame integration
  - PandasCursor with to_dataframe() method
  - PandasConnection with read_sql() and to_sql()
  - Async pandas support
  - Type mapping utilities

### Package Files

- **`__init__.pyi`** - Package interface
  - Re-exports main public API
  - Version string

- **`py.typed`** - PEP 561 marker
  - Indicates the package includes inline type hints

## Type Safety Features

### Modern Python Typing

All stubs use modern Python typing features:

```python
from __future__ import annotations  # PEP 563 - Postponed evaluation
```

### Generic Types

Type variables for flexible row type handling:

```python
_T = TypeVar("_T")
_CursorT = TypeVar("_CursorT", bound=Cursor)
```

### Overloads

Multiple signatures for flexible APIs:

```python
@overload
def cursor(self) -> Cursor: ...

@overload
def cursor(self, cursor_factory: Type[_CursorT]) -> _CursorT: ...
```

### Literal Types

Fixed value types for better validation:

```python
sslmode: Literal["disable", "allow", "prefer", "require", "verify-ca", "verify-full"]
```

### Optional Types

Clear nullable types:

```python
def fetchone(self) -> tuple[Any, ...] | None: ...
```

## DB-API 2.0 Compliance

These type stubs ensure full compliance with PEP 249 (DB-API 2.0):

- **Module attributes**: apilevel, threadsafety, paramstyle
- **Connection interface**: close, commit, rollback, cursor
- **Cursor interface**: execute, executemany, fetchone, fetchmany, fetchall
- **Type objects**: STRING, BINARY, NUMBER, DATETIME, ROWID
- **Exception hierarchy**: Error, DatabaseError, InterfaceError, etc.

## Usage Examples

### Basic Query

```python
import ducklingaling

conn = ducklingaling.connect(
    host="localhost",
    database="main",
    user="admin",
    password="admin"
)

cursor = conn.cursor()
cursor.execute("SELECT id, name FROM users WHERE id > %s", (100,))

for row in cursor:
    user_id: int = row[0]
    name: str = row[1]
    print(f"{user_id}: {name}")

conn.close()
```

### Context Managers

```python
with ducklingaling.connect(host="localhost", database="main") as conn:
    with conn.cursor() as cursor:
        cursor.execute("SELECT COUNT(*) FROM users")
        count = cursor.fetchone()
```

### Connection Pooling

```python
pool = ducklingaling.create_pool(
    min_size=2,
    max_size=10,
    host="localhost",
    database="main"
)

with pool.acquire() as conn:
    cursor = conn.cursor()
    cursor.execute("SELECT 1")

pool.close()
```

### Async Support

```python
import asyncio
import ducklingaling.async_ as ducklingaling

async def main():
    conn = await ducklingaling.connect(
        host="localhost",
        database="main"
    )

    cursor = await conn.cursor()
    await cursor.execute("SELECT * FROM users")

    async for row in cursor:
        print(row)

    await conn.close()

asyncio.run(main())
```

### Pandas Integration

```python
import ducklingaling.pandas_ext as ducklingaling

conn = ducklingaling.connect(host="localhost", database="main")

# Query to DataFrame
df = conn.read_sql(
    "SELECT * FROM users WHERE active = %s",
    (True,),
    index_col='id',
    parse_dates=['created_at']
)

# DataFrame to table
import pandas as pd
new_users = pd.DataFrame({
    'id': [1, 2, 3],
    'name': ['Alice', 'Bob', 'Charlie']
})
conn.to_sql(new_users, 'users', if_exists='append', index=False)
```

## Type Checking

### mypy Configuration

For strict type checking, use this mypy configuration:

```ini
[mypy]
python_version = 3.9
strict = True
warn_return_any = True
warn_unused_configs = True
disallow_untyped_defs = True
disallow_any_generics = True
disallow_subclassing_any = True
disallow_untyped_calls = True
disallow_incomplete_defs = True
check_untyped_defs = True
disallow_untyped_decorators = True
no_implicit_optional = True
warn_redundant_casts = True
warn_unused_ignores = True
warn_no_return = True
warn_unreachable = True
strict_equality = True
```

### Running mypy

```bash
# Check a single file
mypy --strict my_script.py

# Check a package
mypy --strict my_package/

# Generate coverage report
mypy --strict --html-report mypy-report my_package/
```

## Testing Type Stubs

### Using stubtest

The `stubtest` tool (part of mypy) can verify that stubs match the implementation:

```bash
# Install stubtest
pip install mypy

# Test stubs against implementation
stubtest ducklingaling
```

### Using pytest with type hints

```python
# test_types.py
from typing import TYPE_CHECKING

import ducklingaling

if TYPE_CHECKING:
    # These assertions are checked by mypy
    reveal_type(ducklingaling.apilevel)  # Revealed type is 'Literal["2.0"]'
    reveal_type(ducklingaling.threadsafety)  # Revealed type is 'Literal[2]'

    conn = ducklingaling.connect()
    reveal_type(conn)  # Revealed type is 'ducklingaling.Connection'

    cursor = conn.cursor()
    reveal_type(cursor)  # Revealed type is 'ducklingaling.Cursor'

    row = cursor.fetchone()
    reveal_type(row)  # Revealed type is 'tuple[Any, ...] | None'
```

## Version Compatibility

- **Python**: 3.9+
- **Typing Extensions**: Required for Python < 3.10
- **mypy**: 0.900+ recommended
- **pandas** (optional): 1.3.0+ for pandas_ext module

## Standards Compliance

- **PEP 249**: DB-API 2.0 specification
- **PEP 484**: Type Hints
- **PEP 561**: Distributing and Packaging Type Information
- **PEP 563**: Postponed Evaluation of Annotations
- **PEP 585**: Type Hinting Generics In Standard Collections

## Contributing

When updating these type stubs:

1. Ensure compatibility with Python 3.9+
2. Run mypy in strict mode: `mypy --strict contracts/`
3. Test with stubtest: `stubtest ducklingaling`
4. Update examples if API changes
5. Maintain DB-API 2.0 compliance

## License

MIT License - see LICENSE file for details.
