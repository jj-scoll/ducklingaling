package pgwire

import (
	"github.com/jackc/pgx/v5/pgproto3"
)

// ColumnDesc describes a column in a query result.
// This matches the PostgreSQL wire protocol FieldDescription format.
type ColumnDesc struct {
	Name      string // Column name
	TableOID  uint32 // OID of the table (0 if not a table column)
	ColumnNum uint16 // Column number in the table (0 if not a table column)
	TypeOID   uint32 // PostgreSQL type OID
	TypeSize  int16  // Size of the type (-1 for variable-length types)
	TypeMod   int32  // Type modifier (-1 for no modifier)
	Format    int16  // Format code: 0=text, 1=binary
}

// BuildRowDescription creates a RowDescription message from column metadata.
// This message describes the structure of rows that will be returned in a query result.
//
// The RowDescription message is sent before DataRow messages in the PostgreSQL
// wire protocol to inform the client about the columns in the result set.
//
// Parameters:
//   - columns: Slice of ColumnDesc containing metadata for each column
//
// Returns:
//   - *pgproto3.RowDescription: The constructed RowDescription message ready to send
//
// Example:
//
//	columns := []ColumnDesc{
//	    {Name: "id", TypeOID: 23, TypeSize: 4, TypeMod: -1, Format: 0},
//	    {Name: "name", TypeOID: 25, TypeSize: -1, TypeMod: -1, Format: 0},
//	}
//	rowDesc := BuildRowDescription(columns)
func BuildRowDescription(columns []ColumnDesc) *pgproto3.RowDescription {
	// Create the field descriptions for each column
	fields := make([]pgproto3.FieldDescription, len(columns))

	for i, col := range columns {
		fields[i] = pgproto3.FieldDescription{
			Name:                 []byte(col.Name),
			TableOID:             col.TableOID,
			TableAttributeNumber: col.ColumnNum,
			DataTypeOID:          col.TypeOID,
			DataTypeSize:         col.TypeSize,
			TypeModifier:         col.TypeMod,
			Format:               col.Format,
		}
	}

	return &pgproto3.RowDescription{
		Fields: fields,
	}
}

// BuildCommandComplete creates a CommandComplete message with the specified tag.
// This message indicates successful completion of a SQL command in the PostgreSQL
// wire protocol.
//
// The tag format follows PostgreSQL conventions:
//   - SELECT n: where n is the number of rows retrieved
//   - INSERT 0 n: where n is the number of rows inserted (0 is the OID, always 0 in modern PostgreSQL)
//   - UPDATE n: where n is the number of rows updated
//   - DELETE n: where n is the number of rows deleted
//   - CREATE TABLE: for DDL commands that don't return a row count
//   - BEGIN, COMMIT, ROLLBACK: for transaction control commands
//
// Parameters:
//   - tag: The command completion tag (e.g., "SELECT 5", "INSERT 0 1", "BEGIN")
//
// Returns:
//   - *pgproto3.CommandComplete: The constructed CommandComplete message ready to send
//
// Example:
//
//	// For a SELECT that returned 10 rows
//	msg := BuildCommandComplete("SELECT 10")
//
//	// For an INSERT that added 3 rows
//	msg := BuildCommandComplete("INSERT 0 3")
//
//	// For a DDL command
//	msg := BuildCommandComplete("CREATE TABLE")
func BuildCommandComplete(tag string) *pgproto3.CommandComplete {
	return &pgproto3.CommandComplete{
		CommandTag: []byte(tag),
	}
}
