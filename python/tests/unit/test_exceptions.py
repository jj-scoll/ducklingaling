"""Unit tests for exceptions module."""


from ducklingaling.exceptions import (
    DatabaseError,
    DataError,
    Error,
    IntegrityError,
    InterfaceError,
    InternalError,
    NotSupportedError,
    OperationalError,
    ProgrammingError,
    map_psycopg2_exception,
)


class TestExceptionHierarchy:
    """Tests for exception hierarchy."""

    def test_error_is_exception(self):
        """Test Error inherits from Exception."""
        assert issubclass(Error, Exception)

    def test_interface_error_inherits_error(self):
        """Test InterfaceError inherits from Error."""
        assert issubclass(InterfaceError, Error)

    def test_database_error_inherits_error(self):
        """Test DatabaseError inherits from Error."""
        assert issubclass(DatabaseError, Error)

    def test_data_error_inherits_database_error(self):
        """Test DataError inherits from DatabaseError."""
        assert issubclass(DataError, DatabaseError)

    def test_operational_error_inherits_database_error(self):
        """Test OperationalError inherits from DatabaseError."""
        assert issubclass(OperationalError, DatabaseError)

    def test_integrity_error_inherits_database_error(self):
        """Test IntegrityError inherits from DatabaseError."""
        assert issubclass(IntegrityError, DatabaseError)

    def test_internal_error_inherits_database_error(self):
        """Test InternalError inherits from DatabaseError."""
        assert issubclass(InternalError, DatabaseError)

    def test_programming_error_inherits_database_error(self):
        """Test ProgrammingError inherits from DatabaseError."""
        assert issubclass(ProgrammingError, DatabaseError)

    def test_not_supported_error_inherits_database_error(self):
        """Test NotSupportedError inherits from DatabaseError."""
        assert issubclass(NotSupportedError, DatabaseError)


class TestExceptionAttributes:
    """Tests for exception attributes."""

    def test_error_message(self):
        """Test exception message."""
        e = Error("test message")
        assert str(e) == "test message"

    def test_sqlstate_attribute(self):
        """Test SQLSTATE attribute on DatabaseError."""
        e = DatabaseError("test", sqlstate="42P01")
        assert e.sqlstate == "42P01"

    def test_sqlstate_default_none(self):
        """Test SQLSTATE defaults to None."""
        e = DatabaseError("test")
        assert e.sqlstate is None

    def test_query_attribute(self):
        """Test query attribute on Error."""
        e = Error("table not found", query="SELECT * FROM missing")
        assert e.query == "SELECT * FROM missing"
        assert "Query: SELECT * FROM missing" in str(e)

    def test_params_attribute(self):
        """Test params attribute on Error."""
        e = Error("invalid value", query="SELECT * FROM t WHERE id = %s", params=(42,))
        assert e.params == (42,)
        assert "Params: (42,)" in str(e)

    def test_query_default_none(self):
        """Test query defaults to None."""
        e = Error("test")
        assert e.query is None
        assert e.params is None

    def test_message_property(self):
        """Test message property returns original message."""
        e = Error("original", query="SELECT 1")
        assert e.message == "original"
        # str(e) includes query context
        assert "Query:" in str(e)

    def test_long_query_truncated_in_message(self):
        """Test long queries are truncated in exception message."""
        long_query = "SELECT " + "x, " * 100 + "y FROM t"
        e = Error("syntax error", query=long_query)
        # Full query preserved in attribute
        assert e.query == long_query
        # Message is truncated
        assert "..." in str(e)


class TestExceptionMapping:
    """Tests for exception mapping function."""

    def test_map_psycopg2_operational_error(self):
        """Test mapping psycopg2 OperationalError."""
        # Import psycopg2 to create real exceptions
        import psycopg2

        pg_error = psycopg2.OperationalError("connection failed")
        result = map_psycopg2_exception(pg_error)

        assert isinstance(result, OperationalError)

    def test_map_psycopg2_programming_error(self):
        """Test mapping psycopg2 ProgrammingError."""
        import psycopg2

        pg_error = psycopg2.ProgrammingError("syntax error")
        result = map_psycopg2_exception(pg_error)

        assert isinstance(result, ProgrammingError)

    def test_map_unknown_returns_database_error(self):
        """Test unknown exceptions are mapped to DatabaseError."""
        result = map_psycopg2_exception(ValueError("unknown"))
        assert isinstance(result, DatabaseError)
        assert str(result) == "unknown"
