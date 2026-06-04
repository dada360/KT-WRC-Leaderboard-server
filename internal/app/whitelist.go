package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type whitelistStore struct {
	mu      sync.RWMutex
	rules   []compiledWhitelistRule
	version int64
}

type compiledWhitelistRule struct {
	raw     whitelistRule
	ip      net.IP
	network *net.IPNet
}

func newWhitelistStore() *whitelistStore {
	return &whitelistStore{rules: make([]compiledWhitelistRule, 0)}
}

func (w *whitelistStore) Allowed(ip net.IP) (bool, error) {
	if w == nil {
		return false, errors.New("whitelist store not initialized")
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if len(w.rules) == 0 {
		return false, errors.New("whitelist has no active rules")
	}
	for _, rule := range w.rules {
		switch rule.raw.RuleType {
		case "cidr":
			if rule.network != nil && rule.network.Contains(ip) {
				return true, nil
			}
		default:
			if rule.ip != nil && rule.ip.Equal(ip) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (w *whitelistStore) Reload(db *sql.DB, redis *redisClient) error {
	rules, err := loadWhitelistRules(db)
	if err != nil {
		return err
	}

	compiled := make([]compiledWhitelistRule, 0, len(rules))
	for _, rule := range rules {
		item, err := compileWhitelistRule(rule)
		if err != nil {
			return err
		}
		compiled = append(compiled, item)
	}

	w.mu.Lock()
	w.rules = compiled
	w.version = time.Now().Unix()
	w.mu.Unlock()

	if redis != nil {
		_ = redis.Set("whitelist:version", fmt.Sprintf("%d", w.version))
		if payload, err := json.Marshal(rules); err == nil {
			_ = redis.Set("whitelist:rules", string(payload))
		}
	}
	return nil
}

func loadWhitelistRules(db *sql.DB) ([]whitelistRule, error) {
	if db == nil {
		return nil, errors.New("database is nil")
	}

	if err := importLegacyWhitelistIfNeeded(db, defaultWhitelist); err != nil {
		return nil, err
	}

	rows, err := db.Query(`
SELECT id, rule_text, rule_type, status, note, created_at, updated_at
FROM ip_whitelist_rules
WHERE status = ?
ORDER BY id ASC
`, whitelistStatusActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []whitelistRule
	for rows.Next() {
		var item whitelistRule
		if err := rows.Scan(&item.ID, &item.RuleText, &item.RuleType, &item.Status, &item.Note, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, item)
	}
	return rules, rows.Err()
}

func compileWhitelistRule(rule whitelistRule) (compiledWhitelistRule, error) {
	line := strings.TrimSpace(rule.RuleText)
	if line == "" {
		return compiledWhitelistRule{}, fmt.Errorf("empty whitelist rule")
	}

	if rule.RuleType == "cidr" || strings.Contains(line, "/") {
		_, network, err := net.ParseCIDR(line)
		if err != nil {
			return compiledWhitelistRule{}, err
		}
		return compiledWhitelistRule{raw: rule, network: network}, nil
	}

	ip := net.ParseIP(line)
	if ip == nil {
		return compiledWhitelistRule{}, fmt.Errorf("invalid ip rule: %s", line)
	}
	return compiledWhitelistRule{raw: rule, ip: ip}, nil
}

func importLegacyWhitelistIfNeeded(db *sql.DB, path string) error {
	var count int64
	if err := db.QueryRow(`SELECT COUNT(1) FROM ip_whitelist_rules`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}

	lines := strings.Split(string(content), "\n")
	now := time.Now().Unix()
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		ruleType := "ip"
		if strings.Contains(line, "/") {
			if _, _, err := net.ParseCIDR(line); err != nil {
				continue
			}
			ruleType = "cidr"
		} else if net.ParseIP(line) == nil {
			continue
		}
		_, err := db.Exec(`
INSERT INTO ip_whitelist_rules (rule_text, rule_type, status, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
`, line, ruleType, whitelistStatusActive, "imported from legacy file", now, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func addWhitelistRule(db *sql.DB, redis *redisClient, ruleText, note string) (whitelistRule, error) {
	now := time.Now().Unix()
	ruleType := "ip"
	if strings.Contains(ruleText, "/") {
		if _, _, err := net.ParseCIDR(ruleText); err != nil {
			return whitelistRule{}, err
		}
		ruleType = "cidr"
	} else if net.ParseIP(ruleText) == nil {
		return whitelistRule{}, fmt.Errorf("invalid ip rule: %s", ruleText)
	}

	res, err := db.Exec(`
INSERT INTO ip_whitelist_rules (rule_text, rule_type, status, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
`, ruleText, ruleType, whitelistStatusActive, note, now, now)
	if err != nil {
		return whitelistRule{}, err
	}
	id, _ := res.LastInsertId()
	item := whitelistRule{
		ID:        id,
		RuleText:  ruleText,
		RuleType:  ruleType,
		Status:    whitelistStatusActive,
		Note:      note,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if redis != nil {
		_ = redis.Set("whitelist:version", fmt.Sprintf("%d", now))
	}
	return item, nil
}

func listWhitelistRulesForAdmin(db *sql.DB) ([]whitelistRule, error) {
	rows, err := db.Query(`
SELECT id, rule_text, rule_type, status, note, created_at, updated_at
FROM ip_whitelist_rules
ORDER BY status ASC, id DESC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []whitelistRule
	for rows.Next() {
		var item whitelistRule
		if err := rows.Scan(&item.ID, &item.RuleText, &item.RuleType, &item.Status, &item.Note, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, item)
	}
	return rules, rows.Err()
}

func updateWhitelistRuleStatus(db *sql.DB, redis *redisClient, store *whitelistStore, ruleID int64, newStatus string) error {
	switch newStatus {
	case whitelistStatusActive, whitelistStatusDisabled:
	default:
		return errors.New("invalid whitelist status")
	}

	now := time.Now().Unix()
	_, err := db.Exec(`
UPDATE ip_whitelist_rules
SET status = ?, updated_at = ?
WHERE id = ?
`, newStatus, now, ruleID)
	if err != nil {
		return err
	}

	if store != nil {
		return store.Reload(db, redis)
	}
	return nil
}
