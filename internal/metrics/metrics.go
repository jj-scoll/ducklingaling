package metrics

import (
	"sync/atomic"
)

// Metrics holds global metrics for the server
type Metrics struct {
	// Connection metrics
	ConnectionsActive int64 // Current number of active connections
	ConnectionsTotal  int64 // Total connections since start

	// Query metrics
	QueriesTotal      int64 // Total queries executed
	QueryLatencySum   int64 // Sum of all query latencies in milliseconds
	QueryLatencyCount int64 // Number of queries measured for latency
}

// GlobalMetrics is the global metrics instance
var GlobalMetrics = &Metrics{}

// IncConnections increments the active and total connection counts
func (m *Metrics) IncConnections() {
	atomic.AddInt64(&m.ConnectionsActive, 1)
	atomic.AddInt64(&m.ConnectionsTotal, 1)
}

// DecConnections decrements the active connection count
func (m *Metrics) DecConnections() {
	atomic.AddInt64(&m.ConnectionsActive, -1)
}

// RecordQuery records a query execution with its latency in milliseconds
func (m *Metrics) RecordQuery(latencyMs int64) {
	atomic.AddInt64(&m.QueriesTotal, 1)
	atomic.AddInt64(&m.QueryLatencySum, latencyMs)
	atomic.AddInt64(&m.QueryLatencyCount, 1)
}

// GetStats returns a snapshot of all metrics as a map
func (m *Metrics) GetStats() map[string]int64 {
	stats := make(map[string]int64)

	stats["connections_active"] = atomic.LoadInt64(&m.ConnectionsActive)
	stats["connections_total"] = atomic.LoadInt64(&m.ConnectionsTotal)
	stats["queries_total"] = atomic.LoadInt64(&m.QueriesTotal)
	stats["query_latency_sum_ms"] = atomic.LoadInt64(&m.QueryLatencySum)
	stats["query_latency_count"] = atomic.LoadInt64(&m.QueryLatencyCount)

	// Calculate average latency if we have data
	count := stats["query_latency_count"]
	if count > 0 {
		stats["query_latency_avg_ms"] = stats["query_latency_sum_ms"] / count
	} else {
		stats["query_latency_avg_ms"] = 0
	}

	return stats
}

// Reset resets all metrics to zero
// This is primarily useful for testing
func (m *Metrics) Reset() {
	atomic.StoreInt64(&m.ConnectionsActive, 0)
	atomic.StoreInt64(&m.ConnectionsTotal, 0)
	atomic.StoreInt64(&m.QueriesTotal, 0)
	atomic.StoreInt64(&m.QueryLatencySum, 0)
	atomic.StoreInt64(&m.QueryLatencyCount, 0)
}
