# Implementation Plan: ducklingaling Python Client Library

**Branch**: `003-python-library` | **Date**: 2025-12-16 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/003-python-library/spec.md`

## Summary

Create a Python client library named `ducklingaling` that provides DB-API 2.0 compliant access to DuckDBLayer. The MVP wraps psycopg2 (sync) and asyncpg (async) for battle-tested PostgreSQL wire protocol handling, with optional native implementation later. Supports connection pooling, DataFrame integration, and full type hints.

## Technical Context

**Language/Version**: Python 3.9+ (supporting 3.9, 3.10, 3.11, 3.12, 3.13)
**Primary Dependencies**: psycopg2-binary (sync), asyncpg (async), pandas (optional)
**Storage**: N/A (client library connecting to DuckDBLayer server)
**Testing**: pytest, pytest-asyncio, mypy (strict mode)
**Target Platform**: Cross-platform (Linux, macOS, Windows)
**Project Type**: single (Python library/package)
**Performance Goals**: <100ms connection + simple query on localhost, streaming for large results
**Constraints**: Full DB-API 2.0 (PEP 249) compliance, type hints pass mypy strict
**Scale/Scope**: Support 100 concurrent connections, memory-bounded streaming

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Parquet-Native Storage | N/A | Client library doesn't manage storage |
| II. Data Durability | PASS | Client relies on server durability guarantees |
| III. Cost Efficiency | PASS | Pure Python, minimal dependencies, wraps existing drivers |
| IV. CLI-First Interface | N/A | Library, not CLI (but supports CLI tools using it) |
| V. Migration Safety | PASS | Standard PostgreSQL interface aids migration |
| VI. Postgres Wire Compatibility | PASS | Uses psycopg2/asyncpg which are battle-tested PG drivers |

**Gate Status**: ✅ PASS - All applicable principles satisfied.

## Project Structure

### Documentation (this feature)

```text
specs/003-python-library/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output (Python API contracts)
└── tasks.md             # Phase 2 output (/speckit.tasks)
```

### Source Code (repository root)

```text
python/
├── pyproject.toml       # Project metadata, dependencies
├── src/
│   └── ducklingaling/
│       ├── __init__.py          # Public API exports
│       ├── connection.py        # Connection class (DB-API 2.0)
│       ├── cursor.py            # Cursor class (DB-API 2.0)
│       ├── pool.py              # ConnectionPool
│       ├── exceptions.py        # DB-API 2.0 exception hierarchy
│       ├── types.py             # Type mapping (PG OID → Python)
│       ├── _async/              # Async implementations
│       │   ├── __init__.py
│       │   ├── connection.py
│       │   └── cursor.py
│       └── _pandas.py           # Optional pandas integration
└── tests/
    ├── conftest.py              # Fixtures, test server setup
    ├── unit/
    │   ├── test_connection.py
    │   ├── test_cursor.py
    │   ├── test_types.py
    │   └── test_exceptions.py
    ├── integration/
    │   ├── test_queries.py
    │   ├── test_transactions.py
    │   └── test_pooling.py
    └── contract/
        └── test_dbapi2.py       # PEP 249 compliance tests
```

**Structure Decision**: Single Python package under `python/` directory at repository root, following standard src-layout for proper package isolation.

## Complexity Tracking

No violations to justify - design follows simplest approach (wrapper pattern).

## Phase 0: Research Topics

1. **psycopg2 wrapper patterns** - How to wrap psycopg2 while maintaining DB-API 2.0 compliance
2. **asyncpg integration patterns** - Best practices for async PostgreSQL in Python
3. **DB-API 2.0 compliance** - Full PEP 249 requirements and testing strategies
4. **Python packaging** - Modern pyproject.toml, optional dependencies, type stubs

## Phase 1: Design Artifacts

Pending research completion:
- data-model.md: Entity definitions for Connection, Cursor, Pool, Exceptions
- contracts/: Python type stubs (.pyi) and API surface documentation
- quickstart.md: Installation and first query examples
