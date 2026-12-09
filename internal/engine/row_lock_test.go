package engine

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestExtractRowLockInfo(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantTable string
		wantID    interface{}
		wantApply bool
	}{
		{
			name:      "UPDATE with WHERE id",
			sql:       "UPDATE lake.orders SET status = 'shipped' WHERE id = 123",
			wantTable: "orders",
			wantID:    "123",
			wantApply: true,
		},
		{
			name:      "UPDATE without WHERE id",
			sql:       "UPDATE lake.orders SET status = 'shipped' WHERE customer_id = 456",
			wantTable: "orders",
			wantID:    nil,
			wantApply: false,
		},
		{
			name:      "INSERT with ID as first value",
			sql:       "INSERT INTO lake.orders VALUES (789, 'pending', 100.00)",
			wantTable: "orders",
			wantID:    "789",
			wantApply: true,
		},
		{
			name:      "DELETE with WHERE id",
			sql:       "DELETE FROM lake.orders WHERE id = 456",
			wantTable: "orders",
			wantID:    "456",
			wantApply: true,
		},
		{
			name:      "DELETE without WHERE id",
			sql:       "DELETE FROM lake.orders WHERE status = 'cancelled'",
			wantTable: "orders",
			wantID:    nil,
			wantApply: false,
		},
		{
			name:      "SELECT (not a write)",
			sql:       "SELECT * FROM lake.orders WHERE id = 123",
			wantTable: "",
			wantID:    nil,
			wantApply: false,
		},
		{
			name:      "UPDATE unqualified table",
			sql:       "UPDATE orders SET status = 'done' WHERE id = 999",
			wantTable: "orders",
			wantID:    "999",
			wantApply: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, id, applicable := ExtractRowLockInfo(tt.sql)

			if table != tt.wantTable {
				t.Errorf("table = %q, want %q", table, tt.wantTable)
			}
			if id != tt.wantID {
				t.Errorf("id = %v, want %v", id, tt.wantID)
			}
			if applicable != tt.wantApply {
				t.Errorf("applicable = %v, want %v", applicable, tt.wantApply)
			}
		})
	}
}

func TestRowLockManager_LockRow(t *testing.T) {
	manager := NewRowLockManager(5 * time.Second)

	ctx := context.Background()

	// Test basic lock and unlock
	unlock, err := manager.LockRow(ctx, "orders", 123)
	if err != nil {
		t.Fatalf("LockRow failed: %v", err)
	}
	if unlock == nil {
		t.Fatal("unlock function is nil")
	}

	// Stats should show 1 active lock
	total, _, _, active := manager.Stats()
	if total != 1 {
		t.Errorf("total locks = %d, want 1", total)
	}
	if active != 1 {
		t.Errorf("active locks = %d, want 1", active)
	}

	// Release the lock
	unlock()

	// Stats should show 0 active locks
	_, _, _, active = manager.Stats()
	if active != 0 {
		t.Errorf("active locks after unlock = %d, want 0", active)
	}
}

func TestRowLockManager_ConcurrentDifferentRows(t *testing.T) {
	manager := NewRowLockManager(5 * time.Second)
	ctx := context.Background()

	// Two goroutines locking different rows should not block each other
	var wg sync.WaitGroup
	wg.Add(2)

	errors := make(chan error, 2)

	go func() {
		defer wg.Done()
		unlock, err := manager.LockRow(ctx, "orders", 1)
		if err != nil {
			errors <- err
			return
		}
		time.Sleep(50 * time.Millisecond)
		unlock()
	}()

	go func() {
		defer wg.Done()
		unlock, err := manager.LockRow(ctx, "orders", 2)
		if err != nil {
			errors <- err
			return
		}
		time.Sleep(50 * time.Millisecond)
		unlock()
	}()

	// Both should complete quickly (not serialized)
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Success - both completed
	case <-time.After(200 * time.Millisecond):
		t.Error("concurrent locks on different rows should not block each other")
	}

	close(errors)
	for err := range errors {
		t.Errorf("lock error: %v", err)
	}
}

func TestRowLockManager_ConcurrentSameRow(t *testing.T) {
	manager := NewRowLockManager(5 * time.Second)
	ctx := context.Background()

	// Track when each goroutine acquires the lock
	var acquireTimes []time.Time
	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(2)

	// First goroutine gets lock and holds it
	go func() {
		defer wg.Done()
		unlock, err := manager.LockRow(ctx, "orders", 1)
		if err != nil {
			return
		}
		mu.Lock()
		acquireTimes = append(acquireTimes, time.Now())
		mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		unlock()
	}()

	// Give first goroutine time to acquire
	time.Sleep(10 * time.Millisecond)

	// Second goroutine tries same row - should wait
	go func() {
		defer wg.Done()
		unlock, err := manager.LockRow(ctx, "orders", 1)
		if err != nil {
			return
		}
		mu.Lock()
		acquireTimes = append(acquireTimes, time.Now())
		mu.Unlock()
		unlock()
	}()

	wg.Wait()

	// Second acquisition should be at least 90ms after first (held for 100ms)
	if len(acquireTimes) == 2 {
		diff := acquireTimes[1].Sub(acquireTimes[0])
		if diff < 80*time.Millisecond {
			t.Errorf("same-row locks should serialize, but only %v between acquisitions", diff)
		}
	}
}

func TestRowLockManager_Timeout(t *testing.T) {
	// Very short timeout for testing
	manager := NewRowLockManager(50 * time.Millisecond)
	ctx := context.Background()

	// First goroutine holds lock
	unlock, err := manager.LockRow(ctx, "orders", 1)
	if err != nil {
		t.Fatalf("first LockRow failed: %v", err)
	}

	// Second goroutine should timeout
	_, err = manager.LockRow(ctx, "orders", 1)
	if err == nil {
		t.Error("expected timeout error, got nil")
	}

	unlock()
}
