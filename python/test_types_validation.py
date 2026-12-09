#!/usr/bin/env python3
"""Quick validation script for types.py implementation."""

import sys
from pathlib import Path

# Add src to path
sys.path.insert(0, str(Path(__file__).parent / "src"))

from datetime import date, datetime
from datetime import time as time_type

from ducklingaling import types


def test_dbapi_type_object():
    """Test DBAPITypeObject comparison."""
    print("Testing DBAPITypeObject...")

    # Test equality with integer (OID)
    assert types.STRING == 25  # TEXT
    assert types.STRING == 25
    assert types.STRING == 1043  # VARCHAR

    # Test with NUMBER type
    assert types.NUMBER == 23  # INTEGER
    assert types.NUMBER == 700  # REAL

    # Test inequality
    assert types.NUMBER != 25
    assert types.BINARY != 25

    # Test hash
    assert hash(types.STRING) == hash(types.STRING)

    # Test repr
    repr_str = repr(types.STRING)
    assert "DBAPITypeObject" in repr_str

    print("✓ DBAPITypeObject tests passed")


def test_type_constructors():
    """Test DB-API 2.0 type constructors."""
    print("Testing type constructors...")

    # Date
    d = types.Date(2025, 12, 16)
    assert isinstance(d, date)
    assert d.year == 2025
    assert d.month == 12
    assert d.day == 16

    # Time
    t = types.Time(14, 30, 45)
    assert isinstance(t, time_type)
    assert t.hour == 14
    assert t.minute == 30
    assert t.second == 45

    # Timestamp
    ts = types.Timestamp(2025, 12, 16, 14, 30, 45)
    assert isinstance(ts, datetime)
    assert ts.year == 2025
    assert ts.hour == 14

    # DateFromTicks (approximately 2024-12-16)
    d_ticks = types.DateFromTicks(1734364800.0)
    assert isinstance(d_ticks, date)

    # TimeFromTicks
    t_ticks = types.TimeFromTicks(1734364800.0)
    assert isinstance(t_ticks, time_type)

    # TimestampFromTicks
    ts_ticks = types.TimestampFromTicks(1734364800.0)
    assert isinstance(ts_ticks, datetime)

    # Binary
    b = types.Binary(b"hello")
    assert b == b"hello"

    b_str = types.Binary("hello")
    assert b_str == b"hello"

    print("✓ Type constructor tests passed")


def test_pg_type_map():
    """Test PostgreSQL OID mapping."""
    print("Testing PG_TYPE_MAP...")

    # Basic types
    assert types.PG_TYPE_MAP[16] == bool
    assert types.PG_TYPE_MAP[17] == bytes
    assert types.PG_TYPE_MAP[23] == int
    assert types.PG_TYPE_MAP[25] == str
    assert types.PG_TYPE_MAP[700] == float
    assert types.PG_TYPE_MAP[1082] == date

    # Test get_python_type
    assert types.get_python_type(23) == int
    assert types.get_python_type(25) == str
    assert types.get_python_type(9999) == str  # Unknown defaults to str

    print("✓ PG_TYPE_MAP tests passed")


def test_exports():
    """Test __all__ exports."""
    print("Testing module exports...")

    expected_exports = {
        "DBAPITypeObject",
        "STRING",
        "BINARY",
        "NUMBER",
        "DATETIME",
        "ROWID",
        "Date",
        "Time",
        "Timestamp",
        "DateFromTicks",
        "TimeFromTicks",
        "TimestampFromTicks",
        "Binary",
        "PG_TYPE_MAP",
        "get_python_type",
    }

    actual_exports = set(types.__all__)
    assert expected_exports == actual_exports, (
        f"Missing: {expected_exports - actual_exports}, Extra: {actual_exports - expected_exports}"
    )

    # Verify all exports are actually defined
    for name in types.__all__:
        assert hasattr(types, name), f"Export {name} not found in module"

    print("✓ Module exports tests passed")


def main():
    """Run all validation tests."""
    print("=" * 60)
    print("Validating types.py implementation")
    print("=" * 60)

    try:
        test_dbapi_type_object()
        test_type_constructors()
        test_pg_type_map()
        test_exports()

        print("\n" + "=" * 60)
        print("✓ ALL TESTS PASSED")
        print("=" * 60)
        return 0
    except AssertionError as e:
        print(f"\n✗ TEST FAILED: {e}")
        return 1
    except Exception as e:
        print(f"\n✗ ERROR: {e}")
        import traceback

        traceback.print_exc()
        return 1


if __name__ == "__main__":
    sys.exit(main())
