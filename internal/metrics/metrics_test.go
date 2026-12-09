package metrics

import (
	"sync"
	"testing"
)

func TestMetrics_IncDecConnections(t *testing.T) {
	m := &Metrics{}

	// Test increment
	m.IncConnections()
	if m.ConnectionsActive != 1 {
		t.Errorf("expected ConnectionsActive = 1, got %d", m.ConnectionsActive)
	}
	if m.ConnectionsTotal != 1 {
		t.Errorf("expected ConnectionsTotal = 1, got %d", m.ConnectionsTotal)
	}

	// Test multiple increments
	m.IncConnections()
	m.IncConnections()
	if m.ConnectionsActive != 3 {
		t.Errorf("expected ConnectionsActive = 3, got %d", m.ConnectionsActive)
	}
	if m.ConnectionsTotal != 3 {
		t.Errorf("expected ConnectionsTotal = 3, got %d", m.ConnectionsTotal)
	}

	// Test decrement
	m.DecConnections()
	if m.ConnectionsActive != 2 {
		t.Errorf("expected ConnectionsActive = 2, got %d", m.ConnectionsActive)
	}
	if m.ConnectionsTotal != 3 {
		t.Errorf("expected ConnectionsTotal to remain 3, got %d", m.ConnectionsTotal)
	}
}

func TestMetrics_RecordQuery(t *testing.T) {
	m := &Metrics{}

	// Test single query
	m.RecordQuery(100)
	if m.QueriesTotal != 1 {
		t.Errorf("expected QueriesTotal = 1, got %d", m.QueriesTotal)
	}
	if m.QueryLatencySum != 100 {
		t.Errorf("expected QueryLatencySum = 100, got %d", m.QueryLatencySum)
	}
	if m.QueryLatencyCount != 1 {
		t.Errorf("expected QueryLatencyCount = 1, got %d", m.QueryLatencyCount)
	}

	// Test multiple queries
	m.RecordQuery(200)
	m.RecordQuery(300)
	if m.QueriesTotal != 3 {
		t.Errorf("expected QueriesTotal = 3, got %d", m.QueriesTotal)
	}
	if m.QueryLatencySum != 600 {
		t.Errorf("expected QueryLatencySum = 600, got %d", m.QueryLatencySum)
	}
	if m.QueryLatencyCount != 3 {
		t.Errorf("expected QueryLatencyCount = 3, got %d", m.QueryLatencyCount)
	}
}

func TestMetrics_GetStats(t *testing.T) {
	m := &Metrics{}

	// Record some data
	m.IncConnections()
	m.IncConnections()
	m.DecConnections()
	m.RecordQuery(100)
	m.RecordQuery(200)
	m.RecordQuery(300)

	stats := m.GetStats()

	// Verify all stats
	expectedStats := map[string]int64{
		"connections_active":   1,
		"connections_total":    2,
		"queries_total":        3,
		"query_latency_sum_ms": 600,
		"query_latency_count":  3,
		"query_latency_avg_ms": 200,
	}

	for key, expected := range expectedStats {
		if actual, ok := stats[key]; !ok {
			t.Errorf("missing stat key: %s", key)
		} else if actual != expected {
			t.Errorf("stat %s: expected %d, got %d", key, expected, actual)
		}
	}
}

func TestMetrics_GetStats_NoQueries(t *testing.T) {
	m := &Metrics{}

	stats := m.GetStats()

	// Average should be 0 when no queries
	if avg := stats["query_latency_avg_ms"]; avg != 0 {
		t.Errorf("expected avg latency = 0 when no queries, got %d", avg)
	}
}

func TestMetrics_Reset(t *testing.T) {
	m := &Metrics{}

	// Set some data
	m.IncConnections()
	m.RecordQuery(100)

	// Reset
	m.Reset()

	// Verify all fields are zero
	if m.ConnectionsActive != 0 {
		t.Errorf("expected ConnectionsActive = 0 after reset, got %d", m.ConnectionsActive)
	}
	if m.ConnectionsTotal != 0 {
		t.Errorf("expected ConnectionsTotal = 0 after reset, got %d", m.ConnectionsTotal)
	}
	if m.QueriesTotal != 0 {
		t.Errorf("expected QueriesTotal = 0 after reset, got %d", m.QueriesTotal)
	}
	if m.QueryLatencySum != 0 {
		t.Errorf("expected QueryLatencySum = 0 after reset, got %d", m.QueryLatencySum)
	}
	if m.QueryLatencyCount != 0 {
		t.Errorf("expected QueryLatencyCount = 0 after reset, got %d", m.QueryLatencyCount)
	}
}

func TestMetrics_Concurrency(t *testing.T) {
	m := &Metrics{}
	var wg sync.WaitGroup

	// Simulate concurrent connection and query activity
	numGoroutines := 100
	operationsPerGoroutine := 1000

	// Connection increments
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < operationsPerGoroutine; j++ {
				m.IncConnections()
			}
		}()
	}

	// Connection decrements
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < operationsPerGoroutine; j++ {
				m.DecConnections()
			}
		}()
	}

	// Query recording
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < operationsPerGoroutine; j++ {
				m.RecordQuery(int64(j))
			}
		}()
	}

	wg.Wait()

	// Verify metrics are consistent
	expectedConnections := int64(numGoroutines * operationsPerGoroutine)
	expectedQueries := int64(numGoroutines * operationsPerGoroutine)

	stats := m.GetStats()

	if stats["connections_active"] != 0 {
		t.Errorf("expected ConnectionsActive = 0 (balanced inc/dec), got %d", stats["connections_active"])
	}
	if stats["connections_total"] != expectedConnections {
		t.Errorf("expected ConnectionsTotal = %d, got %d", expectedConnections, stats["connections_total"])
	}
	if stats["queries_total"] != expectedQueries {
		t.Errorf("expected QueriesTotal = %d, got %d", expectedQueries, stats["queries_total"])
	}
}
