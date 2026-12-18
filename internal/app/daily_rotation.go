package app

import (
	crand "crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

// 日赛轮换：模仿 WRC9 服务端的「按天自动换图」机制。
//
// 设计要点：
//  1. 每个本地自然日（0 点切换）为一个周期，周期键为 YYYYMMDD；
//  2. 每个日赛槽位（lb_01、lb_02 ...）在周期内随机一张地图 + 一个赛段 + 天气 + 时段；
//  3. 换图会清空该槽位这一期的成绩、尝试次数、待提交分数与幽灵回放，
//     避免上一张地图的成绩挂在新地图上；
//  4. 已生成的周期记录落库（daily_rotation_periods），进程重启不会抖动换图；
//  5. 参数（候选拉力 / 天气 / 时段 / 开关）存在 daily_rotation_settings，面板可改；
//  6. 支持「立即换一张」手动换图，同样清空该槽位进度。

const (
	dailyRotationSettingsID = 1
	// 周期历史保留天数，超过就清掉，避免表无限增长。
	dailyRotationKeepDays = 90
	// 轮换检查间隔：即使没有请求，也会在 0 点后自动换图。
	dailyRotationCheckInterval = 30 * time.Second
)

type dailyRotationSettings struct {
	Enabled    bool
	RallyIDs   []int
	Weathers   []int
	TimeOfDays []int
	UpdatedAt  int64
}

type dailyRotationPeriod struct {
	PeriodKey    string
	ChallengeUID string
	RallyID      int
	SS           int
	Weather      int
	TimeOfDay    int
	Source       string
	CreatedAt    int64
}

func defaultDailyRotationSettings() dailyRotationSettings {
	rallies := make([]int, 0, len(dailyChallengeRallies))
	for _, item := range dailyChallengeRallies {
		rallies = append(rallies, item.ID)
	}
	return dailyRotationSettings{
		Enabled:    true,
		RallyIDs:   rallies,
		Weathers:   []int{0},
		TimeOfDays: []int{0, 1, 2, 3},
	}
}

func normalizeDailyRotationSettings(cfg dailyRotationSettings) dailyRotationSettings {
	validRallies := make(map[int]struct{}, len(dailyChallengeRallies))
	for _, item := range dailyChallengeRallies {
		validRallies[item.ID] = struct{}{}
	}
	seen := make(map[int]struct{}, len(cfg.RallyIDs))
	rallies := make([]int, 0, len(cfg.RallyIDs))
	for _, id := range cfg.RallyIDs {
		if _, ok := validRallies[id]; !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		rallies = append(rallies, id)
	}
	if len(rallies) == 0 {
		rallies = defaultDailyRotationSettings().RallyIDs
	}
	cfg.RallyIDs = rallies

	seenWeather := make(map[int]struct{}, len(cfg.Weathers))
	weathers := make([]int, 0, len(cfg.Weathers))
	for _, v := range cfg.Weathers {
		if v < 0 || v > 8 {
			continue
		}
		if _, dup := seenWeather[v]; dup {
			continue
		}
		seenWeather[v] = struct{}{}
		weathers = append(weathers, v)
	}
	if len(weathers) == 0 {
		weathers = []int{0}
	}
	cfg.Weathers = weathers

	seenTOD := make(map[int]struct{}, len(cfg.TimeOfDays))
	tods := make([]int, 0, len(cfg.TimeOfDays))
	for _, v := range cfg.TimeOfDays {
		// 时段只有 0..3，非法值会让客户端整包解析失败。
		if v < 0 || v > 3 {
			continue
		}
		if _, dup := seenTOD[v]; dup {
			continue
		}
		seenTOD[v] = struct{}{}
		tods = append(tods, v)
	}
	if len(tods) == 0 {
		tods = []int{0, 1, 2, 3}
	}
	cfg.TimeOfDays = tods

	return cfg
}

func parseIntList(raw string) []int {
	parts := strings.Split(raw, ",")
	values := make([]int, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		value, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		values = append(values, value)
	}
	return values
}

func joinIntList(values []int) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.Itoa(value))
	}
	return strings.Join(parts, ",")
}

func loadDailyRotationSettings(db *sql.DB) (dailyRotationSettings, error) {
	var (
		enabled    int
		rallyIDs   string
		weathers   string
		timeOfDays string
		updatedAt  int64
	)
	err := db.QueryRow(`
SELECT enabled, rally_ids, weathers, time_of_days, updated_at
FROM daily_rotation_settings
WHERE id = ?
`, dailyRotationSettingsID).Scan(&enabled, &rallyIDs, &weathers, &timeOfDays, &updatedAt)
	if err == sql.ErrNoRows {
		cfg := defaultDailyRotationSettings()
		if saveErr := saveDailyRotationSettings(db, cfg); saveErr != nil {
			return cfg, saveErr
		}
		cfg.UpdatedAt = nowUnix()
		return cfg, nil
	}
	if err != nil {
		return dailyRotationSettings{}, err
	}
	cfg := normalizeDailyRotationSettings(dailyRotationSettings{
		Enabled:    enabled == 1,
		RallyIDs:   parseIntList(rallyIDs),
		Weathers:   parseIntList(weathers),
		TimeOfDays: parseIntList(timeOfDays),
		UpdatedAt:  updatedAt,
	})
	return cfg, nil
}

func saveDailyRotationSettings(db *sql.DB, cfg dailyRotationSettings) error {
	cfg = normalizeDailyRotationSettings(cfg)
	_, err := db.Exec(`
INSERT INTO daily_rotation_settings (id, enabled, rally_ids, weathers, time_of_days, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	enabled = excluded.enabled,
	rally_ids = excluded.rally_ids,
	weathers = excluded.weathers,
	time_of_days = excluded.time_of_days,
	updated_at = excluded.updated_at
`, dailyRotationSettingsID, boolToInt(cfg.Enabled), joinIntList(cfg.RallyIDs), joinIntList(cfg.Weathers), joinIntList(cfg.TimeOfDays), nowUnix())
	return err
}

// dailyRotationPeriodKey 返回本地日期的周期键（服务器需设 Asia/Shanghai）。
func dailyRotationPeriodKey(now time.Time) string {
	return now.Format("20060102")
}

// dailyRotationWindow 返回该周期的起止时间：本地 0 点到次日 0 点。
func dailyRotationWindow(now time.Time) (time.Time, time.Time) {
	y, m, d := now.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 0, 1)
}

func nextDailyRotationTime(now time.Time) time.Time {
	_, end := dailyRotationWindow(now)
	return end
}

func rotationRallyByID(id int) (dailyChallengeRallyOption, bool) {
	for _, item := range dailyChallengeRallies {
		if item.ID == id {
			return item, true
		}
	}
	return dailyChallengeRallyOption{}, false
}

func cryptoRotationSeed() int64 {
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return time.Now().UnixNano()
	}
	return int64(binary.LittleEndian.Uint64(buf[:]) & 0x7fffffffffffffff)
}

// generateDailyRotationValue 按候选参数抽一条：地图、赛段、天气、时段。
// usedRallies 用于让同一期的多个槽位尽量不撞同一张地图（候选只剩一张时允许重复）。
func generateDailyRotationValue(cfg dailyRotationSettings, usedRallies map[int]bool) (rallyID, ss, weather, timeOfDay int) {
	rnd := rand.New(rand.NewSource(cryptoRotationSeed()))
	cfg = normalizeDailyRotationSettings(cfg)

	candidates := make([]int, 0, len(cfg.RallyIDs))
	for _, id := range cfg.RallyIDs {
		if usedRallies != nil && usedRallies[id] && len(cfg.RallyIDs) > 1 {
			continue
		}
		candidates = append(candidates, id)
	}
	if len(candidates) == 0 {
		candidates = cfg.RallyIDs
	}
	rallyID = candidates[rnd.Intn(len(candidates))]

	stageCount := 1
	if info, ok := rotationRallyByID(rallyID); ok && info.StageCount > 0 {
		stageCount = info.StageCount
	}
	ss = rnd.Intn(stageCount)
	weather = cfg.Weathers[rnd.Intn(len(cfg.Weathers))]
	timeOfDay = cfg.TimeOfDays[rnd.Intn(len(cfg.TimeOfDays))]
	return rallyID, ss, weather, timeOfDay
}

// applyDailyRotationSlot 把一条轮换结果写进日赛槽位，并清空该槽位的进度。
// 先落库（事务），再清幽灵文件与内存里的待提交分数。
func (s *server) applyDailyRotationSlot(periodKey, uid string, rallyID, ss, weather, timeOfDay int, source string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return errors.New("uid missing")
	}
	now := nowUnix()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	result, err := tx.Exec(`
UPDATE daily_challenges
SET rally_id = ?, ss = ?, weather = ?, time_of_day = ?, updated_at = ?
WHERE uid = ?
`, rallyID, ss, weather, timeOfDay, now, uid)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return fmt.Errorf("unknown challenge: %s", uid)
	}
	for _, table := range []string{"daily_challenge_player_states", "daily_challenge_scores", "daily_challenge_score_submissions"} {
		if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE challenge_uid = ?", table), uid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
INSERT INTO daily_rotation_periods (period_key, challenge_uid, rally_id, ss, weather, time_of_day, source, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(period_key, challenge_uid) DO UPDATE SET
	rally_id = excluded.rally_id,
	ss = excluded.ss,
	weather = excluded.weather,
	time_of_day = excluded.time_of_day,
	source = excluded.source,
	created_at = excluded.created_at
`, periodKey, uid, rallyID, ss, weather, timeOfDay, source, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	tx = nil

	if s.sessions != nil {
		s.sessions.deletePendingDailyScoresByChallengeUID(uid)
	}
	if err := clearDailyChallengeGhosts(s.ghostDir, uid); err != nil {
		return err
	}
	if s.redis != nil {
		_, _ = s.redis.Del(dailyChallengesCacheKey)
	}
	return nil
}

func (s *server) loadDailyRotationPeriods(periodKey string) (map[string]dailyRotationPeriod, error) {
	rows, err := s.db.Query(`
SELECT period_key, challenge_uid, rally_id, ss, weather, time_of_day, source, created_at
FROM daily_rotation_periods
WHERE period_key = ?
`, periodKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make(map[string]dailyRotationPeriod)
	for rows.Next() {
		var item dailyRotationPeriod
		if err := rows.Scan(&item.PeriodKey, &item.ChallengeUID, &item.RallyID, &item.SS, &item.Weather, &item.TimeOfDay, &item.Source, &item.CreatedAt); err != nil {
			return nil, err
		}
		items[item.ChallengeUID] = item
	}
	return items, rows.Err()
}

// listDailyRotationHistory 返回最近的周期记录（按时间倒序），供面板展示。
func (s *server) listDailyRotationHistory(limit int) ([]dailyRotationPeriod, error) {
	if limit <= 0 || limit > 500 {
		limit = 60
	}
	rows, err := s.db.Query(`
SELECT period_key, challenge_uid, rally_id, ss, weather, time_of_day, source, created_at
FROM daily_rotation_periods
ORDER BY created_at DESC, challenge_uid ASC
LIMIT ?
`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]dailyRotationPeriod, 0, limit)
	for rows.Next() {
		var item dailyRotationPeriod
		if err := rows.Scan(&item.PeriodKey, &item.ChallengeUID, &item.RallyID, &item.SS, &item.Weather, &item.TimeOfDay, &item.Source, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *server) pruneDailyRotationHistory() {
	cutoff := time.Now().AddDate(0, 0, -dailyRotationKeepDays).Unix()
	if _, err := s.db.Exec(`DELETE FROM daily_rotation_periods WHERE created_at < ?`, cutoff); err != nil {
		log.Printf("prune daily rotation history failed: %v", err)
	}
}

// ensureDailyRotation 检查当前周期的每个日赛槽位是否已生成。
// 已存在的不动（重启不抖动），缺失的按参数随机生成并落库。
// 返回本次新换图的数量。
func (s *server) ensureDailyRotation() (int, error) {
	s.rotationMu.Lock()
	defer s.rotationMu.Unlock()

	cfg, err := loadDailyRotationSettings(s.db)
	if err != nil {
		return 0, err
	}
	if !cfg.Enabled {
		return 0, nil
	}
	items, err := loadDailyChallenges(s.db)
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	periodKey := dailyRotationPeriodKey(time.Now())
	existing, err := s.loadDailyRotationPeriods(periodKey)
	if err != nil {
		return 0, err
	}
	usedRallies := make(map[int]bool, len(items))
	for _, item := range items {
		if period, ok := existing[item.UID]; ok {
			usedRallies[period.RallyID] = true
		}
	}

	changed := 0
	for _, item := range items {
		if _, ok := existing[item.UID]; ok {
			continue
		}
		rallyID, ss, weather, timeOfDay := generateDailyRotationValue(cfg, usedRallies)
		if err := s.applyDailyRotationSlot(periodKey, item.UID, rallyID, ss, weather, timeOfDay, "auto"); err != nil {
			return changed, err
		}
		usedRallies[rallyID] = true
		changed++
		log.Printf("[rotation] %s 自动换图: %s 地图=Rally_%02d ss=%d 天气=%d 时段=%d", periodKey, item.UID, rallyID, ss, weather, timeOfDay)
	}
	if changed > 0 {
		s.pruneDailyRotationHistory()
	}
	return changed, nil
}

// startDailyRotationLoop 启动后台轮换检查：每 30 秒看一次日期是否翻篇。
func (s *server) startDailyRotationLoop() {
	ticker := time.NewTicker(dailyRotationCheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		if _, err := s.ensureDailyRotation(); err != nil {
			log.Printf("daily rotation check failed: %v", err)
		}
	}
}

// rerollDailyRotation 立即换图：uid 为空时换全部槽位。
func (s *server) rerollDailyRotation(uid string) (int, error) {
	s.rotationMu.Lock()
	defer s.rotationMu.Unlock()

	cfg, err := loadDailyRotationSettings(s.db)
	if err != nil {
		return 0, err
	}
	// 手动换图不受「自动轮换开关」限制，但参数仍需有候选值。
	if len(cfg.RallyIDs) == 0 {
		return 0, errors.New("没有可用的候选拉力")
	}
	items, err := loadDailyChallenges(s.db)
	if err != nil {
		return 0, err
	}
	uid = strings.TrimSpace(uid)
	targets := make([]dailyChallenge, 0, len(items))
	if uid == "" {
		targets = items
	} else {
		for _, item := range items {
			if item.UID == uid {
				targets = append(targets, item)
				break
			}
		}
		if len(targets) == 0 {
			return 0, fmt.Errorf("unknown challenge: %s", uid)
		}
	}
	periodKey := dailyRotationPeriodKey(time.Now())
	existing, err := s.loadDailyRotationPeriods(periodKey)
	if err != nil {
		return 0, err
	}
	usedRallies := make(map[int]bool, len(items))
	for _, item := range items {
		if period, ok := existing[item.UID]; ok {
			if uid == "" || item.UID != uid {
				usedRallies[period.RallyID] = true
			}
		}
	}

	for _, item := range targets {
		rallyID, ss, weather, timeOfDay := generateDailyRotationValue(cfg, usedRallies)
		if err := s.applyDailyRotationSlot(periodKey, item.UID, rallyID, ss, weather, timeOfDay, "manual"); err != nil {
			return 0, err
		}
		usedRallies[rallyID] = true
		log.Printf("[rotation] %s 手动换图: %s 地图=Rally_%02d ss=%d 天气=%d 时段=%d", periodKey, item.UID, rallyID, ss, weather, timeOfDay)
	}
	return len(targets), nil
}

// syncDailyRotationPeriod 在管理页手动改地图后，同步当天的周期记录，
// 保证历史页与槽位表显示的是实际生效配置。
func syncDailyRotationPeriod(db *sql.DB, uid string, rallyID, ss, weather, timeOfDay int) {
	if db == nil {
		return
	}
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return
	}
	periodKey := dailyRotationPeriodKey(time.Now())
	_, err := db.Exec(`
UPDATE daily_rotation_periods
SET rally_id = ?, ss = ?, weather = ?, time_of_day = ?, source = 'manual', created_at = ?
WHERE period_key = ? AND challenge_uid = ?
`, rallyID, ss, weather, timeOfDay, nowUnix(), periodKey, uid)
	if err != nil {
		log.Printf("sync daily rotation period failed: %v", err)
	}
}
