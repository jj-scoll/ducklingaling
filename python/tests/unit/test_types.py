"""Unit tests for types module."""

import datetime

from ducklingaling.types import (
    DATETIME,
    NUMBER,
    STRING,
    Binary,
    Date,
    DateFromTicks,
    DBAPITypeObject,
    Time,
    TimeFromTicks,
    Timestamp,
    TimestampFromTicks,
)


class TestDBAPITypeObject:
    """Tests for DBAPITypeObject class."""

    def test_type_object_equal(self):
        """Test type object equality."""
        type_obj = DBAPITypeObject(25, 1042, 1043)  # text, char, varchar
        assert type_obj == 25
        assert type_obj == 1042
        assert type_obj == 1043

    def test_type_object_not_equal(self):
        """Test type object inequality."""
        type_obj = DBAPITypeObject(25, 1042, 1043)
        assert type_obj != 23  # integer
        assert type_obj != "text"


class TestTypeObjects:
    """Tests for predefined type objects."""

    def test_string_type(self):
        """Test STRING type object."""
        # VARCHAR OID
        assert STRING == 1043
        # TEXT OID
        assert STRING == 25

    def test_number_type(self):
        """Test NUMBER type object."""
        # INTEGER OID
        assert NUMBER == 23
        # BIGINT OID
        assert NUMBER == 20
        # FLOAT8 OID
        assert NUMBER == 701

    def test_datetime_type(self):
        """Test DATETIME type object."""
        # TIMESTAMP OID
        assert DATETIME == 1114
        # DATE OID
        assert DATETIME == 1082


class TestTypeConstructors:
    """Tests for type constructor functions."""

    def test_date(self):
        """Test Date constructor."""
        d = Date(2024, 1, 15)
        assert isinstance(d, datetime.date)
        assert d.year == 2024
        assert d.month == 1
        assert d.day == 15

    def test_time(self):
        """Test Time constructor."""
        t = Time(14, 30, 45)
        assert isinstance(t, datetime.time)
        assert t.hour == 14
        assert t.minute == 30
        assert t.second == 45

    def test_timestamp(self):
        """Test Timestamp constructor."""
        ts = Timestamp(2024, 1, 15, 14, 30, 45)
        assert isinstance(ts, datetime.datetime)
        assert ts.year == 2024
        assert ts.hour == 14

    def test_date_from_ticks(self):
        """Test DateFromTicks constructor."""
        ticks = 1705320000  # 2024-01-15 approx
        d = DateFromTicks(ticks)
        assert isinstance(d, datetime.date)

    def test_time_from_ticks(self):
        """Test TimeFromTicks constructor."""
        ticks = 1705320000
        t = TimeFromTicks(ticks)
        assert isinstance(t, datetime.time)

    def test_timestamp_from_ticks(self):
        """Test TimestampFromTicks constructor."""
        ticks = 1705320000
        ts = TimestampFromTicks(ticks)
        assert isinstance(ts, datetime.datetime)

    def test_binary(self):
        """Test Binary constructor."""
        b = Binary(b"hello")
        assert isinstance(b, bytes)
        assert b == b"hello"
