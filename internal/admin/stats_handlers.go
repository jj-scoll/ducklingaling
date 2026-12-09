package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// =============================================================================
// Statistics Handlers
// =============================================================================

// statsHandler displays the database statistics page
func (s *AdminServer) statsHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	// Collect database statistics
	stats := s.collectDatabaseStats()

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":   "stats",
		"PageTitle":    "Statistics",
		"PageSubtitle": "Database performance and usage metrics",
		"Username":     username,
		"Stats":        stats,
	}

	// Render template
	err := s.templates["stats.html"].ExecuteTemplate(w, "stats.html", data)
	if err != nil {
		slog.Error("Failed to render stats page", "error", err)
		http.Error(w, "Failed to render stats page", http.StatusInternalServerError)
	}
}

// statsAPIHandler returns database statistics as JSON for AJAX refresh
func (s *AdminServer) statsAPIHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Collect database statistics
	stats := s.collectDatabaseStats()

	// Return JSON response
	w.Header().Set("Content-Type", "application/json")
	response := map[string]interface{}{
		"memory_usage":         stats.MemoryUsage,
		"memory_limit":         stats.MemoryLimit,
		"memory_usage_bytes":   stats.MemoryUsageBytes,
		"memory_limit_bytes":   stats.MemoryLimitBytes,
		"memory_usage_percent": stats.MemoryUsagePercent,
		"database_size":        stats.DatabaseSize,
		"database_size_bytes":  stats.DatabaseSizeBytes,
		"table_count":          stats.TableCount,
		"total_row_count":      stats.TotalRowCount,
		"active_connections":   stats.ActiveConnections,
		"total_connections":    stats.TotalConnections,
		"query_throughput":     stats.QueryThroughput,
		"avg_latency_ms":       stats.AvgLatencyMs,
		"total_queries":        stats.TotalQueries,
		"cache_enabled":        stats.CacheEnabled,
		"cache_hit_rate":       stats.CacheHitRate,
		"cache_size":           stats.CacheSize,
		"cache_size_bytes":     stats.CacheSizeBytes,
		"collected_at":         stats.CollectedAt,
		"collected_at_str":     stats.CollectedAtStr,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		slog.Error("Failed to encode stats JSON", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// statsCardsFragment returns just the stats cards HTML for HTMX updates
func (s *AdminServer) statsCardsFragment(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Collect database statistics
	stats := s.collectDatabaseStats()

	// Prepare data for fragment
	data := map[string]interface{}{
		"Stats": stats,
	}

	// Render just the fragment template
	err := s.templates["fragments/stats-cards.html"].Execute(w, data)
	if err != nil {
		slog.Error("Failed to render stats cards fragment", "error", err)
		http.Error(w, "Failed to render fragment", http.StatusInternalServerError)
	}
}

// collectDatabaseStats gathers database statistics from various sources
func (s *AdminServer) collectDatabaseStats() DatabaseStats {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stats := DatabaseStats{
		CollectedAt:    time.Now(),
		CollectedAtStr: time.Now().Format("15:04:05"),
	}

	// Collect metrics from GlobalMetrics
	metricsStats := metrics.GlobalMetrics.GetStats()
	stats.ActiveConnections = metricsStats["connections_active"]
	stats.TotalConnections = metricsStats["connections_total"]
	stats.TotalQueries = metricsStats["queries_total"]
	stats.AvgLatencyMs = metricsStats["query_latency_avg_ms"]

	// Calculate query throughput (queries per minute)
	uptime := time.Since(s.startTime)
	if uptime.Minutes() > 0 {
		stats.QueryThroughput = float64(stats.TotalQueries) / uptime.Minutes()
	}

	// Query DuckDB memory usage using duckdb_memory()
	memoryResult, err := s.engine.QueryInformationSchemaTables(ctx, "SELECT * FROM duckdb_memory()")
	if err == nil && len(memoryResult.Rows) > 0 {
		// duckdb_memory() returns columns: tag, memory_usage_bytes, temporary_storage_bytes
		for _, row := range memoryResult.Rows {
			if len(row) >= 2 {
				// Get memory usage in bytes
				if usageBytes, ok := row[1].(int64); ok {
					stats.MemoryUsageBytes = usageBytes
					stats.MemoryUsage = formatBytes(usageBytes)
				}
			}
		}
	}

	// Get memory limit from config
	stats.MemoryLimit = s.config.DuckDB.MemoryLimit
	if stats.MemoryLimit == "" {
		stats.MemoryLimit = "unlimited"
	}

	// Parse memory limit to calculate percentage
	if stats.MemoryLimit != "unlimited" {
		limitBytes := parseMemoryLimit(stats.MemoryLimit)
		if limitBytes > 0 {
			stats.MemoryLimitBytes = limitBytes
			stats.MemoryUsagePercent = (float64(stats.MemoryUsageBytes) / float64(limitBytes)) * 100
		}
	}

	// Query database size (estimate from table sizes)
	sizeResult, err := s.engine.QueryInformationSchemaTables(ctx, `
		SELECT SUM(estimated_size) as total_size
		FROM duckdb_tables()
		WHERE internal = false
	`)
	if err == nil && len(sizeResult.Rows) > 0 && len(sizeResult.Rows[0]) > 0 {
		if sizeBytes, ok := sizeResult.Rows[0][0].(int64); ok {
			stats.DatabaseSizeBytes = sizeBytes
			stats.DatabaseSize = formatBytes(sizeBytes)
		}
	}

	// Query table count
	tableCountResult, err := s.engine.QueryInformationSchemaTables(ctx, `
		SELECT COUNT(*) as table_count
		FROM duckdb_tables()
		WHERE internal = false
		  AND schema_name NOT IN ('information_schema', 'pg_catalog')
	`)
	if err == nil && len(tableCountResult.Rows) > 0 && len(tableCountResult.Rows[0]) > 0 {
		if count, ok := tableCountResult.Rows[0][0].(int64); ok {
			stats.TableCount = count
		}
	}

	// Query total row count across all tables (this can be slow for large databases)
	// We'll do this in a separate goroutine to avoid blocking
	// For now, we'll fetch table list and sum up row counts from cache
	tables, _ := s.getTableCache()
	var totalRows int64
	for _, table := range tables {
		totalRows += table.RowCount
	}
	stats.TotalRowCount = totalRows

	// Cache statistics (if enabled)
	stats.CacheEnabled = s.config.Cache.Enabled
	if stats.CacheEnabled {
		// For now, set placeholder values
		// In a real implementation, you'd query the cache for these stats
		stats.CacheHitRate = 0.0
		stats.CacheSize = "N/A"
		stats.CacheSizeBytes = 0
	}

	return stats
}

// formatBytes formats a byte count as a human-readable string
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// parseMemoryLimit parses a memory limit string (e.g., "4GB", "512MB") to bytes
func parseMemoryLimit(limit string) int64 {
	limit = strings.ToUpper(strings.TrimSpace(limit))

	// Extract number and unit
	var value float64
	var unit string
	fmt.Sscanf(limit, "%f%s", &value, &unit)

	switch unit {
	case "KB", "K":
		return int64(value * 1024)
	case "MB", "M":
		return int64(value * 1024 * 1024)
	case "GB", "G":
		return int64(value * 1024 * 1024 * 1024)
	case "TB", "T":
		return int64(value * 1024 * 1024 * 1024 * 1024)
	default:
		return int64(value)
	}
}
