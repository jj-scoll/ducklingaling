package pgwire

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// PostgreSQL type OIDs for basic types
const (
	OidBool    uint32 = 16
	OidBytea   uint32 = 17
	OidInt8    uint32 = 20
	OidInt2    uint32 = 21
	OidInt4    uint32 = 23
	OidText    uint32 = 25
	OidJson    uint32 = 114
	OidFloat4  uint32 = 700
	OidFloat8  uint32 = 701
	OidDate    uint32 = 1082
	OidTime    uint32 = 1083
	OidNumeric uint32 = 1700
	OidUuid    uint32 = 2950
	OidJsonb   uint32 = 3802
)

// EncodeNumeric encodes a numeric value to PostgreSQL text format.
// Uses string representation for arbitrary precision support.
//
// Parameters:
//   - value: The numeric value as a string (e.g., "123.456", "1.23e10")
//
// Returns:
//   - []byte: The encoded numeric value as bytes
//   - error: An error if encoding fails
//
// Example:
//
//	encoded, err := EncodeNumeric("123.456")
func EncodeNumeric(value string) ([]byte, error) {
	// Validate that the string is a valid numeric representation
	if value == "" {
		return nil, fmt.Errorf("numeric value cannot be empty")
	}

	// For now, pass through the string representation
	// In a production system, you might want to validate the format
	return []byte(value), nil
}

// DecodeNumeric decodes a PostgreSQL numeric value from text format.
// Returns the numeric value as a string for arbitrary precision support.
//
// Parameters:
//   - data: The encoded numeric data
//
// Returns:
//   - string: The decoded numeric value as a string
//   - error: An error if decoding fails
//
// Example:
//
//	value, err := DecodeNumeric([]byte("123.456"))
func DecodeNumeric(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("numeric data cannot be empty")
	}

	return string(data), nil
}

// EncodeDate encodes a time.Time value to PostgreSQL date format (2006-01-02).
//
// Parameters:
//   - value: The time.Time value to encode
//
// Returns:
//   - []byte: The encoded date in YYYY-MM-DD format
//   - error: An error if encoding fails
//
// Example:
//
//	date := time.Date(2024, 12, 10, 0, 0, 0, 0, time.UTC)
//	encoded, err := EncodeDate(date)
func EncodeDate(value time.Time) ([]byte, error) {
	formatted := value.Format("2006-01-02")
	return []byte(formatted), nil
}

// DecodeDate decodes a PostgreSQL date value from text format (2006-01-02).
//
// Parameters:
//   - data: The encoded date data in YYYY-MM-DD format
//
// Returns:
//   - time.Time: The decoded date value
//   - error: An error if decoding fails
//
// Example:
//
//	date, err := DecodeDate([]byte("2024-12-10"))
func DecodeDate(data []byte) (time.Time, error) {
	if len(data) == 0 {
		return time.Time{}, fmt.Errorf("date data cannot be empty")
	}

	return time.Parse("2006-01-02", string(data))
}

// EncodeTime encodes a time.Time value to PostgreSQL time format (15:04:05).
//
// Parameters:
//   - value: The time.Time value to encode (only time portion is used)
//
// Returns:
//   - []byte: The encoded time in HH:MM:SS format
//   - error: An error if encoding fails
//
// Example:
//
//	t := time.Date(2024, 12, 10, 14, 30, 45, 0, time.UTC)
//	encoded, err := EncodeTime(t)
func EncodeTime(value time.Time) ([]byte, error) {
	formatted := value.Format("15:04:05")
	return []byte(formatted), nil
}

// DecodeTime decodes a PostgreSQL time value from text format (15:04:05).
//
// Parameters:
//   - data: The encoded time data in HH:MM:SS format
//
// Returns:
//   - time.Time: The decoded time value (date will be zero value)
//   - error: An error if decoding fails
//
// Example:
//
//	t, err := DecodeTime([]byte("14:30:45"))
func DecodeTime(data []byte) (time.Time, error) {
	if len(data) == 0 {
		return time.Time{}, fmt.Errorf("time data cannot be empty")
	}

	// Parse time only - the date portion will be zero
	return time.Parse("15:04:05", string(data))
}

// EncodeBytea encodes binary data to PostgreSQL bytea hex format (\x...).
//
// Parameters:
//   - data: The binary data to encode
//
// Returns:
//   - []byte: The encoded data in \xHEXSTRING format
//   - error: An error if encoding fails
//
// Example:
//
//	encoded, err := EncodeBytea([]byte{0x01, 0x02, 0x03})
//	// Returns: []byte("\\x010203")
func EncodeBytea(data []byte) ([]byte, error) {
	if data == nil {
		return []byte("\\x"), nil
	}

	// Encode as hex with \x prefix
	hexStr := hex.EncodeToString(data)
	result := make([]byte, 2+len(hexStr))
	result[0] = '\\'
	result[1] = 'x'
	copy(result[2:], hexStr)

	return result, nil
}

// DecodeBytea decodes PostgreSQL bytea data from hex format (\x...).
//
// Parameters:
//   - data: The encoded bytea data in \xHEXSTRING format
//
// Returns:
//   - []byte: The decoded binary data
//   - error: An error if decoding fails
//
// Example:
//
//	decoded, err := DecodeBytea([]byte("\\x010203"))
//	// Returns: []byte{0x01, 0x02, 0x03}
func DecodeBytea(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("bytea data cannot be empty")
	}

	dataStr := string(data)

	// Handle \x hex format
	if strings.HasPrefix(dataStr, "\\x") {
		hexStr := dataStr[2:]
		if hexStr == "" {
			return []byte{}, nil
		}
		return hex.DecodeString(hexStr)
	}

	return nil, fmt.Errorf("unsupported bytea format: expected \\x prefix")
}

// EncodeJson encodes a JSON string to PostgreSQL json format.
// This is a pass-through function as JSON is stored as text in PostgreSQL.
//
// Parameters:
//   - value: The JSON string to encode
//
// Returns:
//   - []byte: The encoded JSON data
//   - error: An error if encoding fails
//
// Example:
//
//	encoded, err := EncodeJson(`{"key": "value"}`)
func EncodeJson(value string) ([]byte, error) {
	if value == "" {
		return nil, fmt.Errorf("json value cannot be empty")
	}

	// Pass through the JSON string as-is
	return []byte(value), nil
}

// DecodeJson decodes a PostgreSQL json value from text format.
// This is a pass-through function as JSON is stored as text in PostgreSQL.
//
// Parameters:
//   - data: The encoded JSON data
//
// Returns:
//   - string: The decoded JSON string
//   - error: An error if decoding fails
//
// Example:
//
//	value, err := DecodeJson([]byte(`{"key": "value"}`))
func DecodeJson(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("json data cannot be empty")
	}

	return string(data), nil
}

// EncodeUuid encodes a UUID string to PostgreSQL uuid format.
// Accepts standard UUID format: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
//
// Parameters:
//   - value: The UUID string in standard format
//
// Returns:
//   - []byte: The encoded UUID data
//   - error: An error if encoding fails
//
// Example:
//
//	encoded, err := EncodeUuid("550e8400-e29b-41d4-a716-446655440000")
func EncodeUuid(value string) ([]byte, error) {
	if value == "" {
		return nil, fmt.Errorf("uuid value cannot be empty")
	}

	// Validate UUID format (basic check)
	// Standard UUID format: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx (36 characters)
	if len(value) != 36 {
		return nil, fmt.Errorf("invalid uuid format: expected 36 characters, got %d", len(value))
	}

	// Check for hyphens at correct positions
	if value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return nil, fmt.Errorf("invalid uuid format: hyphens not at correct positions")
	}

	// Pass through the UUID string (PostgreSQL stores UUIDs as text in wire protocol)
	return []byte(value), nil
}

// DecodeUuid decodes a PostgreSQL uuid value from text format.
// Returns the UUID in standard format: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
//
// Parameters:
//   - data: The encoded UUID data
//
// Returns:
//   - string: The decoded UUID string in standard format
//   - error: An error if decoding fails
//
// Example:
//
//	value, err := DecodeUuid([]byte("550e8400-e29b-41d4-a716-446655440000"))
func DecodeUuid(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("uuid data cannot be empty")
	}

	value := string(data)

	// Validate UUID format
	if len(value) != 36 {
		return "", fmt.Errorf("invalid uuid format: expected 36 characters, got %d", len(value))
	}

	return value, nil
}
