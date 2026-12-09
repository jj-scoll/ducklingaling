# Integration Tests

This directory contains integration tests for the ducklingaling library that require a running Ducklingaling/PostgreSQL server.

## Running Integration Tests

Integration tests are marked with `@pytest.mark.integration` and will be automatically skipped if no database connection is available.

### Run all tests (including integration tests):
```bash
cd python
pytest
```

### Run only integration tests:
```bash
cd python
pytest -m integration
```

### Run all tests except integration tests:
```bash
cd python
pytest -m "not integration"
```

### Run only unit tests:
```bash
cd python
pytest tests/unit/
```

## Test Requirements

Integration tests expect a Ducklingaling or PostgreSQL-compatible server running at:
- **Host**: localhost
- **Port**: 5432
- **Database**: main

The tests will automatically detect if the database is available and skip if it's not.

## Test Coverage

The integration test suite (`test_full_workflow.py`) covers:

### Basic Operations
- Connection and basic queries
- CRUD operations (Create, Read, Update, Delete)
- Transaction management (commit, rollback)
- Context manager behavior

### Data Types and Handling
- Parameterized queries with various formats
- NULL value handling
- Special characters and Unicode
- Various numeric types
- Empty result sets

### Cursor Operations
- `fetchone()`, `fetchall()`, `fetchmany()`
- Cursor iteration
- Multiple cursors on same connection
- Cursor description metadata
- Rowcount tracking

### Advanced Features
- Batch operations
- Connection pooling
- Autocommit mode
- Large result sets
- Connection properties and state

### Error Handling
- SQL syntax errors
- Table not found errors
- Constraint violations

## Adding New Integration Tests

1. Add your test to `test_full_workflow.py` or create a new test file
2. Use the `@skip_if_no_db` decorator on test classes or methods
3. Ensure the test is marked with `pytestmark = pytest.mark.integration` at module level
4. Use TEMP tables for any database objects to avoid conflicts
5. Follow the existing patterns for connection management and cleanup

Example:
```python
@skip_if_no_db
class TestMyFeature:
    """Integration tests for my feature."""

    def test_my_feature(self) -> None:
        """Test description."""
        import ducklingaling

        with ducklingaling.connect() as conn:
            cursor = conn.cursor()
            cursor.execute("CREATE TEMP TABLE ...")
            # Your test logic here
```

## CI/CD Integration

In CI/CD pipelines, you can:
- Skip integration tests if no database is configured: `pytest -m "not integration"`
- Run integration tests only when a test database is available: `pytest -m integration`
- Control test execution based on environment variables or CI/CD configuration
