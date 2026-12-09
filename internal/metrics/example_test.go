package metrics_test

import (
	"fmt"

	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// ExampleMetrics demonstrates how to use the metrics package
func ExampleMetrics() {
	// Get the global metrics instance
	m := metrics.GlobalMetrics

	// Reset metrics for clean example
	m.Reset()

	// Simulate connection activity
	m.IncConnections() // Client 1 connects
	m.IncConnections() // Client 2 connects
	m.IncConnections() // Client 3 connects
	m.DecConnections() // Client 1 disconnects

	// Simulate query activity
	m.RecordQuery(50)  // Fast query: 50ms
	m.RecordQuery(100) // Medium query: 100ms
	m.RecordQuery(150) // Slower query: 150ms

	// Get statistics
	stats := m.GetStats()

	fmt.Printf("Active Connections: %d\n", stats["connections_active"])
	fmt.Printf("Total Connections: %d\n", stats["connections_total"])
	fmt.Printf("Total Queries: %d\n", stats["queries_total"])
	fmt.Printf("Average Query Latency: %dms\n", stats["query_latency_avg_ms"])

	// Output:
	// Active Connections: 2
	// Total Connections: 3
	// Total Queries: 3
	// Average Query Latency: 100ms
}

// ExampleMetrics_GetStats demonstrates retrieving all metrics at once
func ExampleMetrics_GetStats() {
	m := metrics.GlobalMetrics
	m.Reset()

	// Simulate some activity
	m.IncConnections()
	m.RecordQuery(75)

	// Get all stats
	stats := m.GetStats()

	// Available metrics:
	fmt.Printf("connections_active: %d\n", stats["connections_active"])
	fmt.Printf("connections_total: %d\n", stats["connections_total"])
	fmt.Printf("queries_total: %d\n", stats["queries_total"])
	fmt.Printf("query_latency_sum_ms: %d\n", stats["query_latency_sum_ms"])
	fmt.Printf("query_latency_count: %d\n", stats["query_latency_count"])
	fmt.Printf("query_latency_avg_ms: %d\n", stats["query_latency_avg_ms"])

	// Output:
	// connections_active: 1
	// connections_total: 1
	// queries_total: 1
	// query_latency_sum_ms: 75
	// query_latency_count: 1
	// query_latency_avg_ms: 75
}
