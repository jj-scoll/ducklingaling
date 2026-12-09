package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jj-scoll/ducklingaling/internal/config"
	"github.com/jj-scoll/ducklingaling/internal/metrics"
)

// AlertRule defines a monitoring rule that triggers when a condition is met
type AlertRule struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Condition string    `json:"condition"` // e.g., "connections_active > 50"
	Action    string    `json:"action"`    // webhook URL or "log"
	Enabled   bool      `json:"enabled"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// AlertFiring represents an instance of an alert being triggered
type AlertFiring struct {
	ID           string                 `json:"id"`
	RuleID       string                 `json:"rule_id"`
	RuleName     string                 `json:"rule_name"`
	Message      string                 `json:"message"`
	CurrentValue float64                `json:"current_value"`
	Threshold    float64                `json:"threshold"`
	FiredAt      time.Time              `json:"fired_at"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// AlertManager manages alert rules and checks them periodically
type AlertManager struct {
	rules         map[string]*AlertRule
	recentFirings []AlertFiring
	mu            sync.RWMutex
	configStore   *config.ConfigStore
	stopChan      chan struct{}
	maxFirings    int
}

// NewAlertManager creates a new alert manager
func NewAlertManager(configStore *config.ConfigStore) *AlertManager {
	return &AlertManager{
		rules:         make(map[string]*AlertRule),
		recentFirings: make([]AlertFiring, 0),
		configStore:   configStore,
		stopChan:      make(chan struct{}),
		maxFirings:    100, // Keep last 100 alert firings
	}
}

// Start begins the periodic alert checking
func (am *AlertManager) Start(interval time.Duration) {
	// Load rules from database or start with empty set
	if am.configStore != nil {
		if err := am.loadRulesFromDB(); err != nil {
			slog.Error("Failed to load alert rules from database", "error", err)
		}
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				am.checkAllRules()
			case <-am.stopChan:
				return
			}
		}
	}()

	slog.Info("Alert manager started", "check_interval", interval)
}

// Stop stops the alert checking goroutine
func (am *AlertManager) Stop() {
	close(am.stopChan)
}

// AddRule adds a new alert rule
func (am *AlertManager) AddRule(rule *AlertRule) error {
	am.mu.Lock()
	defer am.mu.Unlock()

	if rule.ID == "" {
		rule.ID = generateID()
	}
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = time.Now()
	}

	// Validate condition
	if err := am.validateCondition(rule.Condition); err != nil {
		return fmt.Errorf("invalid condition: %w", err)
	}

	am.rules[rule.ID] = rule

	// Persist to database if available
	if am.configStore != nil {
		if err := am.saveRuleToDB(rule); err != nil {
			slog.Error("Failed to save alert rule to database", "error", err, "rule_id", rule.ID)
			// Continue even if DB save fails - rule is still in memory
		}
	}

	slog.Info("Alert rule added", "id", rule.ID, "name", rule.Name, "condition", rule.Condition)
	return nil
}

// UpdateRule updates an existing alert rule
func (am *AlertManager) UpdateRule(rule *AlertRule) error {
	am.mu.Lock()
	defer am.mu.Unlock()

	if _, exists := am.rules[rule.ID]; !exists {
		return fmt.Errorf("rule not found: %s", rule.ID)
	}

	// Validate condition
	if err := am.validateCondition(rule.Condition); err != nil {
		return fmt.Errorf("invalid condition: %w", err)
	}

	am.rules[rule.ID] = rule

	// Persist to database if available
	if am.configStore != nil {
		if err := am.saveRuleToDB(rule); err != nil {
			slog.Error("Failed to update alert rule in database", "error", err, "rule_id", rule.ID)
		}
	}

	slog.Info("Alert rule updated", "id", rule.ID, "name", rule.Name)
	return nil
}

// DeleteRule removes an alert rule
func (am *AlertManager) DeleteRule(id string) error {
	am.mu.Lock()
	defer am.mu.Unlock()

	if _, exists := am.rules[id]; !exists {
		return fmt.Errorf("rule not found: %s", id)
	}

	delete(am.rules, id)

	// Remove from database if available
	if am.configStore != nil {
		if err := am.deleteRuleFromDB(id); err != nil {
			slog.Error("Failed to delete alert rule from database", "error", err, "rule_id", id)
		}
	}

	slog.Info("Alert rule deleted", "id", id)
	return nil
}

// ToggleRule enables or disables an alert rule
func (am *AlertManager) ToggleRule(id string, enabled bool) error {
	am.mu.Lock()
	defer am.mu.Unlock()

	rule, exists := am.rules[id]
	if !exists {
		return fmt.Errorf("rule not found: %s", id)
	}

	rule.Enabled = enabled

	// Persist to database if available
	if am.configStore != nil {
		if err := am.saveRuleToDB(rule); err != nil {
			slog.Error("Failed to update alert rule in database", "error", err, "rule_id", id)
		}
	}

	slog.Info("Alert rule toggled", "id", id, "enabled", enabled)
	return nil
}

// GetRule retrieves a specific alert rule
func (am *AlertManager) GetRule(id string) (*AlertRule, error) {
	am.mu.RLock()
	defer am.mu.RUnlock()

	rule, exists := am.rules[id]
	if !exists {
		return nil, fmt.Errorf("rule not found: %s", id)
	}

	return rule, nil
}

// ListRules returns all alert rules
func (am *AlertManager) ListRules() []*AlertRule {
	am.mu.RLock()
	defer am.mu.RUnlock()

	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		rules = append(rules, rule)
	}
	return rules
}

// GetRecentFirings returns recent alert firings
func (am *AlertManager) GetRecentFirings(limit int) []AlertFiring {
	am.mu.RLock()
	defer am.mu.RUnlock()

	if limit <= 0 || limit > len(am.recentFirings) {
		limit = len(am.recentFirings)
	}

	// Return most recent first
	result := make([]AlertFiring, limit)
	copy(result, am.recentFirings[:limit])
	return result
}

// checkAllRules checks all enabled rules against current metrics
func (am *AlertManager) checkAllRules() {
	am.mu.RLock()
	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		if rule.Enabled {
			rules = append(rules, rule)
		}
	}
	am.mu.RUnlock()

	if len(rules) == 0 {
		return
	}

	// Get current metrics
	stats := metrics.GlobalMetrics.GetStats()

	for _, rule := range rules {
		am.checkRule(rule, stats)
	}
}

// checkRule evaluates a single rule against current metrics
func (am *AlertManager) checkRule(rule *AlertRule, stats map[string]int64) {
	triggered, currentValue, threshold, err := am.evaluateCondition(rule.Condition, stats)
	if err != nil {
		slog.Error("Failed to evaluate alert condition", "error", err, "rule_id", rule.ID, "condition", rule.Condition)
		return
	}

	if triggered {
		firing := AlertFiring{
			ID:           generateID(),
			RuleID:       rule.ID,
			RuleName:     rule.Name,
			Message:      fmt.Sprintf("Alert '%s' triggered: %s (current: %.2f, threshold: %.2f)", rule.Name, rule.Condition, currentValue, threshold),
			CurrentValue: currentValue,
			Threshold:    threshold,
			FiredAt:      time.Now(),
			Metadata: map[string]interface{}{
				"condition": rule.Condition,
			},
		}

		am.recordFiring(firing)
		am.executeAction(rule, firing)
	}
}

// evaluateCondition parses and evaluates an alert condition
// Supported formats:
//   - "connections_active > 50"
//   - "query_latency_avg_ms > 1000"
//   - "error_rate > 5"
func (am *AlertManager) evaluateCondition(condition string, stats map[string]int64) (triggered bool, currentValue float64, threshold float64, err error) {
	parts := strings.Fields(condition)
	if len(parts) != 3 {
		return false, 0, 0, fmt.Errorf("invalid condition format: expected 'metric operator value'")
	}

	metric := parts[0]
	operator := parts[1]
	thresholdStr := parts[2]

	// Get current value from stats
	currentInt, exists := stats[metric]
	if !exists {
		return false, 0, 0, fmt.Errorf("unknown metric: %s", metric)
	}
	currentValue = float64(currentInt)

	// Parse threshold
	threshold, err = strconv.ParseFloat(thresholdStr, 64)
	if err != nil {
		return false, 0, 0, fmt.Errorf("invalid threshold value: %s", thresholdStr)
	}

	// Evaluate operator
	switch operator {
	case ">":
		triggered = currentValue > threshold
	case ">=":
		triggered = currentValue >= threshold
	case "<":
		triggered = currentValue < threshold
	case "<=":
		triggered = currentValue <= threshold
	case "==", "=":
		triggered = currentValue == threshold
	case "!=":
		triggered = currentValue != threshold
	default:
		return false, 0, 0, fmt.Errorf("unsupported operator: %s", operator)
	}

	return triggered, currentValue, threshold, nil
}

// validateCondition validates an alert condition syntax
func (am *AlertManager) validateCondition(condition string) error {
	_, _, _, err := am.evaluateCondition(condition, map[string]int64{
		"connections_active":   0,
		"connections_total":    0,
		"queries_total":        0,
		"query_latency_avg_ms": 0,
		"query_latency_sum_ms": 0,
		"query_latency_count":  0,
	})
	if err != nil && !strings.Contains(err.Error(), "unknown metric") {
		return err
	}
	return nil
}

// recordFiring adds a firing to the recent firings list
func (am *AlertManager) recordFiring(firing AlertFiring) {
	am.mu.Lock()
	defer am.mu.Unlock()

	// Add to front of list (most recent first)
	am.recentFirings = append([]AlertFiring{firing}, am.recentFirings...)

	// Trim to max size
	if len(am.recentFirings) > am.maxFirings {
		am.recentFirings = am.recentFirings[:am.maxFirings]
	}

	slog.Info("Alert fired", "rule_id", firing.RuleID, "rule_name", firing.RuleName, "message", firing.Message)
}

// executeAction performs the configured action when an alert fires
func (am *AlertManager) executeAction(rule *AlertRule, firing AlertFiring) {
	if rule.Action == "" || rule.Action == "log" {
		// Already logged in recordFiring
		return
	}

	// If action is a URL, POST the alert data to it
	if strings.HasPrefix(rule.Action, "http://") || strings.HasPrefix(rule.Action, "https://") {
		go am.sendWebhook(rule.Action, firing)
	}
}

// sendWebhook sends an alert firing to a webhook URL
func (am *AlertManager) sendWebhook(webhookURL string, firing AlertFiring) {
	payload, err := json.Marshal(firing)
	if err != nil {
		slog.Error("Failed to marshal alert payload", "error", err, "firing_id", firing.ID)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewReader(payload))
	if err != nil {
		slog.Error("Failed to create webhook request", "error", err, "webhook_url", webhookURL)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "DuckLingALing-AlertManager/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Error("Failed to send webhook", "error", err, "webhook_url", webhookURL)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		slog.Info("Webhook sent successfully", "webhook_url", webhookURL, "status_code", resp.StatusCode, "firing_id", firing.ID)
	} else {
		slog.Warn("Webhook returned non-2xx status", "webhook_url", webhookURL, "status_code", resp.StatusCode, "firing_id", firing.ID)
	}
}

// Database persistence methods

// loadRulesFromDB loads all alert rules from the database
func (am *AlertManager) loadRulesFromDB() error {
	if am.configStore == nil {
		return nil
	}

	dbRules, err := am.configStore.GetAlertRules()
	if err != nil {
		return fmt.Errorf("failed to load alert rules: %w", err)
	}

	am.mu.Lock()
	defer am.mu.Unlock()

	// Convert from config.AlertRule to admin.AlertRule
	for _, dbRule := range dbRules {
		rule := &AlertRule{
			ID:        dbRule.ID,
			Name:      dbRule.Name,
			Condition: dbRule.Condition,
			Action:    dbRule.Action,
			Enabled:   dbRule.Enabled,
			CreatedBy: dbRule.CreatedBy,
			CreatedAt: dbRule.CreatedAt,
		}
		am.rules[rule.ID] = rule
	}

	slog.Info("Loaded alert rules from database", "count", len(dbRules))
	return nil
}

// saveRuleToDB persists an alert rule to the database
func (am *AlertManager) saveRuleToDB(rule *AlertRule) error {
	if am.configStore == nil {
		return nil
	}
	return am.configStore.SaveAlertRule(rule)
}

// deleteRuleFromDB removes an alert rule from the database
func (am *AlertManager) deleteRuleFromDB(id string) error {
	if am.configStore == nil {
		return nil
	}
	return am.configStore.DeleteAlertRule(id)
}

// generateID generates a simple unique ID for alerts
func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
