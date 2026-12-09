package pgwire

import "fmt"

// TxState represents the transaction state of a PostgreSQL connection.
// This follows the PostgreSQL wire protocol transaction status indicator.
type TxState byte

const (
	// TxIdle indicates the connection is idle (not in a transaction block).
	TxIdle TxState = 'I'

	// TxInTransaction indicates the connection is in a transaction block.
	TxInTransaction TxState = 'T'

	// TxFailed indicates the connection is in a failed transaction block.
	// Queries will be rejected until the transaction is rolled back.
	TxFailed TxState = 'E'
)

// Byte returns the byte representation of the transaction state.
// This is used in PostgreSQL wire protocol messages (ReadyForQuery).
func (s TxState) Byte() byte {
	return byte(s)
}

// String returns a human-readable string representation of the transaction state.
func (s TxState) String() string {
	switch s {
	case TxIdle:
		return "Idle"
	case TxInTransaction:
		return "InTransaction"
	case TxFailed:
		return "Failed"
	default:
		return fmt.Sprintf("Unknown(%c)", s)
	}
}

// BeginTx transitions the state to TxInTransaction.
// This should be called when a BEGIN statement is executed.
// Returns the new state and an error if the transition is invalid.
func (s TxState) BeginTx() (TxState, error) {
	switch s {
	case TxIdle:
		return TxInTransaction, nil
	case TxInTransaction:
		// PostgreSQL allows nested BEGIN, but it's a no-op with a warning
		return TxInTransaction, nil
	case TxFailed:
		return s, fmt.Errorf("cannot begin transaction: current transaction is aborted")
	default:
		return s, fmt.Errorf("cannot begin transaction from unknown state: %v", s)
	}
}

// CommitTx transitions the state to TxIdle.
// This should be called when a COMMIT statement is executed successfully.
// Returns the new state and an error if the transition is invalid.
func (s TxState) CommitTx() (TxState, error) {
	switch s {
	case TxIdle:
		// PostgreSQL allows COMMIT outside a transaction (no-op with warning)
		return TxIdle, nil
	case TxInTransaction:
		return TxIdle, nil
	case TxFailed:
		return s, fmt.Errorf("cannot commit: current transaction is aborted")
	default:
		return s, fmt.Errorf("cannot commit from unknown state: %v", s)
	}
}

// RollbackTx transitions the state to TxIdle.
// This should be called when a ROLLBACK statement is executed.
// Returns the new state and an error if the transition is invalid.
func (s TxState) RollbackTx() (TxState, error) {
	switch s {
	case TxIdle:
		// PostgreSQL allows ROLLBACK outside a transaction (no-op with warning)
		return TxIdle, nil
	case TxInTransaction, TxFailed:
		// ROLLBACK works from both InTransaction and Failed states
		return TxIdle, nil
	default:
		return s, fmt.Errorf("cannot rollback from unknown state: %v", s)
	}
}

// FailTx transitions the state to TxFailed.
// This should be called when an error occurs during a transaction.
// Returns the new state and an error if the transition is invalid.
func (s TxState) FailTx() (TxState, error) {
	switch s {
	case TxIdle:
		// Cannot fail a transaction when not in one
		return s, fmt.Errorf("cannot fail transaction: not in a transaction")
	case TxInTransaction:
		return TxFailed, nil
	case TxFailed:
		// Already failed, stay failed
		return TxFailed, nil
	default:
		return s, fmt.Errorf("cannot fail transaction from unknown state: %v", s)
	}
}
