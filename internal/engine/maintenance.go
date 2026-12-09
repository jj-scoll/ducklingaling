package engine

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/config"
)

// MaintenanceScheduler handles automatic DuckLake maintenance operations.
// It runs background goroutines that periodically execute cleanup tasks:
// - CHECKPOINT: All-in-one maintenance (preferred)
// - Expire snapshots: Remove old snapshots to enable physical data deletion
// - Cleanup files: Delete files scheduled for deletion from expired snapshots
// - Delete orphans: Remove untracked data files
// - Merge files: Consolidate small Parquet files for better performance
type MaintenanceScheduler struct {
	db         *sql.DB
	attachName string
	config     *config.MaintenanceConfig
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	running    bool
	mutex      sync.Mutex
}

// NewMaintenanceScheduler creates a new maintenance scheduler.
// The scheduler won't start until Start() is called.
func NewMaintenanceScheduler(db *sql.DB, attachName string, cfg *config.MaintenanceConfig) *MaintenanceScheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &MaintenanceScheduler{
		db:         db,
		attachName: attachName,
		config:     cfg,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Start begins the maintenance scheduler background goroutines.
// If the scheduler is already running, this is a no-op.
func (m *MaintenanceScheduler) Start() {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if m.running {
		return
	}

	if !m.config.Enabled {
		fmt.Println("[MAINTENANCE] Automatic maintenance is disabled")
		return
	}

	m.running = true

	// Decide whether to use CHECKPOINT (all-in-one) or individual operations
	if m.config.CheckpointInterval > 0 {
		// CHECKPOINT mode - single goroutine handles all maintenance
		m.wg.Add(1)
		go m.runCheckpointLoop()
		fmt.Printf("[MAINTENANCE] Started CHECKPOINT scheduler (interval: %v)\n", m.config.CheckpointInterval)
	} else {
		// Individual operations mode - separate goroutines for each operation
		if m.config.ExpireSnapshotsInterval > 0 {
			m.wg.Add(1)
			go m.runExpireSnapshotsLoop()
			fmt.Printf("[MAINTENANCE] Started snapshot expiration scheduler (interval: %v)\n", m.config.ExpireSnapshotsInterval)
		}

		if m.config.CleanupFilesInterval > 0 {
			m.wg.Add(1)
			go m.runCleanupFilesLoop()
			fmt.Printf("[MAINTENANCE] Started file cleanup scheduler (interval: %v)\n", m.config.CleanupFilesInterval)
		}

		if m.config.OrphanCleanupInterval > 0 {
			m.wg.Add(1)
			go m.runOrphanCleanupLoop()
			fmt.Printf("[MAINTENANCE] Started orphan cleanup scheduler (interval: %v)\n", m.config.OrphanCleanupInterval)
		}

		if m.config.MergeFilesInterval > 0 {
			m.wg.Add(1)
			go m.runMergeFilesLoop()
			fmt.Printf("[MAINTENANCE] Started file merge scheduler (interval: %v)\n", m.config.MergeFilesInterval)
		}

		if m.config.RewriteFilesInterval > 0 {
			m.wg.Add(1)
			go m.runRewriteFilesLoop()
			fmt.Printf("[MAINTENANCE] Started file rewrite scheduler (interval: %v, threshold: %.2f)\n",
				m.config.RewriteFilesInterval, m.config.RewriteDeleteThreshold)
		}
	}
}

// Stop gracefully stops all maintenance goroutines.
// Blocks until all goroutines have finished.
func (m *MaintenanceScheduler) Stop() {
	m.mutex.Lock()
	if !m.running {
		m.mutex.Unlock()
		return
	}
	m.running = false
	m.mutex.Unlock()

	fmt.Println("[MAINTENANCE] Stopping maintenance scheduler...")
	m.cancel()
	m.wg.Wait()
	fmt.Println("[MAINTENANCE] Maintenance scheduler stopped")
}

// runCheckpointLoop runs CHECKPOINT at the configured interval.
// CHECKPOINT is DuckLake's all-in-one maintenance command that:
// - Flushes inlined data to Parquet files
// - Expires old snapshots based on catalog settings
// - Compacts small files
// - Rewrites heavily-deleted files
// - Cleans up old and orphaned files
func (m *MaintenanceScheduler) runCheckpointLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.CheckpointInterval)
	defer ticker.Stop()

	// Run initial checkpoint after a short delay (don't block startup)
	select {
	case <-time.After(30 * time.Second):
		m.executeCheckpoint()
	case <-m.ctx.Done():
		return
	}

	for {
		select {
		case <-ticker.C:
			m.executeCheckpoint()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeCheckpoint runs the CHECKPOINT command.
func (m *MaintenanceScheduler) executeCheckpoint() {
	start := time.Now()

	if m.config.DryRun {
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would execute CHECKPOINT\n")
		return
	}

	// First, configure catalog-wide maintenance options
	if err := m.configureCatalogOptions(); err != nil {
		fmt.Printf("[MAINTENANCE] Warning: failed to configure catalog options: %v\n", err)
	}

	// Execute CHECKPOINT
	_, err := m.db.ExecContext(m.ctx, "CHECKPOINT")
	if err != nil {
		fmt.Printf("[MAINTENANCE] CHECKPOINT failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] CHECKPOINT completed in %v\n", elapsed)
}

// configureCatalogOptions sets DuckLake catalog options that control maintenance behavior.
// Options are set on the attached catalog using catalog_name.set_option().
func (m *MaintenanceScheduler) configureCatalogOptions() error {
	// Set snapshot expiration policy
	if m.config.ExpireSnapshotsOlderThan > 0 {
		interval := formatDuckLakeInterval(m.config.ExpireSnapshotsOlderThan)
		query := fmt.Sprintf("CALL %s.set_option('expire_older_than', '%s')", m.attachName, interval)
		if _, err := m.db.ExecContext(m.ctx, query); err != nil {
			return fmt.Errorf("failed to set expire_older_than: %w", err)
		}
	}

	// Set file deletion policy
	if m.config.CleanupFilesOlderThan > 0 {
		interval := formatDuckLakeInterval(m.config.CleanupFilesOlderThan)
		query := fmt.Sprintf("CALL %s.set_option('delete_older_than', '%s')", m.attachName, interval)
		if _, err := m.db.ExecContext(m.ctx, query); err != nil {
			return fmt.Errorf("failed to set delete_older_than: %w", err)
		}
	}

	// Set rewrite delete threshold (0-1, fraction of deleted rows that triggers rewrite)
	if m.config.RewriteDeleteThreshold > 0 {
		query := fmt.Sprintf("CALL %s.set_option('rewrite_delete_threshold', '%.2f')", m.attachName, m.config.RewriteDeleteThreshold)
		if _, err := m.db.ExecContext(m.ctx, query); err != nil {
			return fmt.Errorf("failed to set rewrite_delete_threshold: %w", err)
		}
	}

	return nil
}

// runExpireSnapshotsLoop runs snapshot expiration at the configured interval.
func (m *MaintenanceScheduler) runExpireSnapshotsLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.ExpireSnapshotsInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.executeExpireSnapshots()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeExpireSnapshots expires snapshots older than the configured threshold.
func (m *MaintenanceScheduler) executeExpireSnapshots() {
	start := time.Now()
	interval := formatDuckLakeInterval(m.config.ExpireSnapshotsOlderThan)

	if m.config.DryRun {
		// Execute dry run to see what would be expired
		query := fmt.Sprintf(
			"CALL ducklake_expire_snapshots('%s', dry_run => true, older_than => now() - INTERVAL '%s')",
			m.attachName, interval,
		)
		rows, err := m.db.QueryContext(m.ctx, query)
		if err != nil {
			fmt.Printf("[MAINTENANCE] [DRY-RUN] Expire snapshots query failed: %v\n", err)
			return
		}
		defer rows.Close()

		count := 0
		for rows.Next() {
			count++
		}
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would expire %d snapshots older than %s\n", count, interval)
		return
	}

	// Execute actual expiration
	query := fmt.Sprintf(
		"CALL ducklake_expire_snapshots('%s', older_than => now() - INTERVAL '%s')",
		m.attachName, interval,
	)
	_, err := m.db.ExecContext(m.ctx, query)
	if err != nil {
		fmt.Printf("[MAINTENANCE] Expire snapshots failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Expired snapshots older than %s in %v\n", interval, elapsed)
}

// runCleanupFilesLoop runs file cleanup at the configured interval.
func (m *MaintenanceScheduler) runCleanupFilesLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.CleanupFilesInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.executeCleanupFiles()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeCleanupFiles deletes files that were scheduled for deletion.
func (m *MaintenanceScheduler) executeCleanupFiles() {
	start := time.Now()
	interval := formatDuckLakeInterval(m.config.CleanupFilesOlderThan)

	if m.config.DryRun {
		query := fmt.Sprintf(
			"CALL ducklake_cleanup_old_files('%s', dry_run => true, older_than => now() - INTERVAL '%s')",
			m.attachName, interval,
		)
		rows, err := m.db.QueryContext(m.ctx, query)
		if err != nil {
			fmt.Printf("[MAINTENANCE] [DRY-RUN] Cleanup files query failed: %v\n", err)
			return
		}
		defer rows.Close()

		count := 0
		for rows.Next() {
			count++
		}
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would cleanup %d files scheduled for deletion older than %s\n", count, interval)
		return
	}

	query := fmt.Sprintf(
		"CALL ducklake_cleanup_old_files('%s', older_than => now() - INTERVAL '%s')",
		m.attachName, interval,
	)
	_, err := m.db.ExecContext(m.ctx, query)
	if err != nil {
		fmt.Printf("[MAINTENANCE] Cleanup files failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Cleaned up files scheduled >%s ago in %v\n", interval, elapsed)
}

// runOrphanCleanupLoop runs orphan file cleanup at the configured interval.
func (m *MaintenanceScheduler) runOrphanCleanupLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.OrphanCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.executeOrphanCleanup()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeOrphanCleanup deletes orphaned (untracked) files from the data directory.
func (m *MaintenanceScheduler) executeOrphanCleanup() {
	start := time.Now()

	if m.config.DryRun {
		// For orphan cleanup, we always check files older than 1 week to be safe
		query := fmt.Sprintf(
			"CALL ducklake_delete_orphaned_files('%s', dry_run => true, older_than => now() - INTERVAL '1 week')",
			m.attachName,
		)
		rows, err := m.db.QueryContext(m.ctx, query)
		if err != nil {
			fmt.Printf("[MAINTENANCE] [DRY-RUN] Orphan cleanup query failed: %v\n", err)
			return
		}
		defer rows.Close()

		count := 0
		for rows.Next() {
			count++
		}
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would delete %d orphaned files\n", count)
		return
	}

	// Delete orphaned files older than 1 week (safe default)
	query := fmt.Sprintf(
		"CALL ducklake_delete_orphaned_files('%s', older_than => now() - INTERVAL '1 week')",
		m.attachName,
	)
	_, err := m.db.ExecContext(m.ctx, query)
	if err != nil {
		fmt.Printf("[MAINTENANCE] Orphan cleanup failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Deleted orphaned files in %v\n", elapsed)
}

// runMergeFilesLoop runs file merge at the configured interval.
func (m *MaintenanceScheduler) runMergeFilesLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.MergeFilesInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.executeMergeFiles()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeMergeFiles merges small adjacent Parquet files for better performance.
func (m *MaintenanceScheduler) executeMergeFiles() {
	start := time.Now()

	if m.config.DryRun {
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would merge adjacent files in '%s'\n", m.attachName)
		return
	}

	query := fmt.Sprintf("CALL ducklake_merge_adjacent_files('%s')", m.attachName)
	_, err := m.db.ExecContext(m.ctx, query)
	if err != nil {
		fmt.Printf("[MAINTENANCE] Merge files failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Merged adjacent files in %v\n", elapsed)
}

// runRewriteFilesLoop runs file rewrite at the configured interval.
// Rewrites Parquet files that have many deleted rows to improve read performance.
func (m *MaintenanceScheduler) runRewriteFilesLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.RewriteFilesInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.executeRewriteFiles()
		case <-m.ctx.Done():
			return
		}
	}
}

// executeRewriteFiles rewrites heavily-deleted data files.
// DuckLake uses delete files to track deletions efficiently, but heavily-deleted
// tables benefit from rewriting to consolidate data and improve read performance.
func (m *MaintenanceScheduler) executeRewriteFiles() {
	start := time.Now()

	if m.config.DryRun {
		fmt.Printf("[MAINTENANCE] [DRY-RUN] Would rewrite heavily-deleted files in '%s' (threshold: %.2f)\n",
			m.attachName, m.config.RewriteDeleteThreshold)
		return
	}

	// Set the rewrite threshold before executing
	if m.config.RewriteDeleteThreshold > 0 {
		thresholdQuery := fmt.Sprintf("CALL %s.set_option('rewrite_delete_threshold', '%.2f')",
			m.attachName, m.config.RewriteDeleteThreshold)
		if _, err := m.db.ExecContext(m.ctx, thresholdQuery); err != nil {
			fmt.Printf("[MAINTENANCE] Warning: failed to set rewrite threshold: %v\n", err)
		}
	}

	query := fmt.Sprintf("CALL ducklake_rewrite_data_files('%s')", m.attachName)
	_, err := m.db.ExecContext(m.ctx, query)
	if err != nil {
		fmt.Printf("[MAINTENANCE] Rewrite files failed: %v\n", err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Rewrote heavily-deleted files in %v\n", elapsed)
}

// formatDuckLakeInterval converts a Go duration to a DuckLake interval string.
// DuckLake expects intervals like "1 week", "30 days", "24 hours".
func formatDuckLakeInterval(d time.Duration) string {
	hours := int(d.Hours())

	// Convert to most appropriate unit
	if hours >= 24*7 && hours%(24*7) == 0 {
		weeks := hours / (24 * 7)
		if weeks == 1 {
			return "1 week"
		}
		return fmt.Sprintf("%d weeks", weeks)
	}

	if hours >= 24 && hours%24 == 0 {
		days := hours / 24
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}

	if hours == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", hours)
}

// RunManualMaintenance executes all maintenance operations immediately.
// This can be called via an admin endpoint for on-demand cleanup.
func (m *MaintenanceScheduler) RunManualMaintenance(ctx context.Context) error {
	fmt.Println("[MAINTENANCE] Running manual maintenance...")
	start := time.Now()

	// Always use CHECKPOINT for manual maintenance as it's the most comprehensive
	if err := m.configureCatalogOptions(); err != nil {
		return fmt.Errorf("failed to configure catalog options: %w", err)
	}

	_, err := m.db.ExecContext(ctx, "CHECKPOINT")
	if err != nil {
		return fmt.Errorf("CHECKPOINT failed: %w", err)
	}

	elapsed := time.Since(start)
	fmt.Printf("[MAINTENANCE] Manual maintenance completed in %v\n", elapsed)
	return nil
}

// GetStatus returns the current maintenance scheduler status.
func (m *MaintenanceScheduler) GetStatus() MaintenanceStatus {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return MaintenanceStatus{
		Enabled:            m.config.Enabled,
		Running:            m.running,
		CheckpointInterval: m.config.CheckpointInterval,
		DryRun:             m.config.DryRun,
	}
}

// MaintenanceStatus represents the current state of the maintenance scheduler.
type MaintenanceStatus struct {
	Enabled            bool
	Running            bool
	CheckpointInterval time.Duration
	DryRun             bool
}
