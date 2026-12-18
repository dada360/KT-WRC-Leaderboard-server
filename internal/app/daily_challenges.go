package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const dailyChallengesCacheKey = "daily_challenges:v1"

var dailyChallengeRallies = []dailyChallengeRallyOption{
	{ID: 1, Name: "蒙特卡洛", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 2, Name: "瑞典", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 3, Name: "克罗地亚", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 4, Name: "葡萄牙", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 5, Name: "意大利-圣雷莫", StageCount: 3, StageLabels: "SHK|SS1|SS1R"},
	{ID: 6, Name: "肯尼亚", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 7, Name: "爱沙尼亚", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 8, Name: "芬兰", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 9, Name: "比利时", StageCount: 7, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R"},
	{ID: 10, Name: "希腊", StageCount: 7, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R"},
	{ID: 11, Name: "新西兰", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 12, Name: "西班牙", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 13, Name: "日本", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 14, Name: "阿根廷", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 15, Name: "智利", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
	{ID: 16, Name: "德国", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 17, Name: "墨西哥", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 18, Name: "意大利-撒丁岛", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 19, Name: "法国", StageCount: 3, StageLabels: "SHK|SS1|SS1R"},
	{ID: 20, Name: "土耳其", StageCount: 8, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|ES1|ES1R|SSS"},
	{ID: 21, Name: "威尔士", StageCount: 9, StageLabels: "SHK|SS1|SS1R|SS2|SS2R|SS3|SS3R|ES1|ES1R"},
}

type dailyChallenge struct {
	UID          string
	RallyID      int
	SS           int
	TimeOfDay    int
	Weather      int
	Team         int
	TeamCategory int
	Position     int
	CreatedAt    int64
	UpdatedAt    int64
}

type dailyChallengeInput struct {
	UID          string `form:"uid" json:"uid"`
	RallyID      int    `form:"rally_id" json:"rally_id"`
	SS           int    `form:"ss" json:"ss"`
	TimeOfDay    int    `form:"time_of_day" json:"time_of_day"`
	Weather      int    `form:"weather" json:"weather"`
	Team         int    `form:"team" json:"team"`
	TeamCategory int    `form:"team_category" json:"team_category"`
}

func seedDefaultDailyChallenges(db *sql.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM daily_challenges`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now().Unix()
	defaults := []dailyChallenge{
		{UID: "lb_01", RallyID: 1, SS: 0, TimeOfDay: 0, Weather: 0, Team: 10, TeamCategory: 0, Position: 1, CreatedAt: now, UpdatedAt: now},
		{UID: "lb_02", RallyID: 2, SS: 0, TimeOfDay: 0, Weather: 0, Team: 10, TeamCategory: 0, Position: 2, CreatedAt: now, UpdatedAt: now},
	}
	for _, item := range defaults {
		if _, err := db.Exec(`
INSERT INTO daily_challenges (uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, item.UID, item.RallyID, item.SS, item.TimeOfDay, item.Weather, item.Team, item.TeamCategory, item.Position, item.CreatedAt, item.UpdatedAt); err != nil {
			return err
		}
	}
	return nil
}

func loadDailyChallenges(db *sql.DB) ([]dailyChallenge, error) {
	rows, err := db.Query(`
SELECT uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at
FROM daily_challenges
ORDER BY uid ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]dailyChallenge, 0, 2)
	for rows.Next() {
		var item dailyChallenge
		if err := rows.Scan(&item.UID, &item.RallyID, &item.SS, &item.TimeOfDay, &item.Weather, &item.Team, &item.TeamCategory, &item.Position, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadDailyChallengesWithCache(db *sql.DB, redis *redisClient) ([]dailyChallenge, error) {
	if redis != nil {
		cached, err := redis.Get(dailyChallengesCacheKey)
		if err == nil && strings.TrimSpace(cached) != "" {
			var items []dailyChallenge
			if unmarshalErr := json.Unmarshal([]byte(cached), &items); unmarshalErr == nil && len(items) > 0 {
				return items, nil
			}
		}
	}
	items, err := loadDailyChallenges(db)
	if err != nil {
		return nil, err
	}
	if redis != nil {
		if payload, err := json.Marshal(items); err == nil {
			_ = redis.Set(dailyChallengesCacheKey, string(payload))
		}
	}
	return items, nil
}

func updateDailyChallenge(db *sql.DB, redis *redisClient, sessions *sessionStore, ghostDir string, input dailyChallengeInput) error {
	input.UID = strings.TrimSpace(input.UID)
	if input.UID == "" {
		return errors.New("uid missing")
	}
	if input.RallyID < 1 || input.RallyID > 21 {
		return errors.New("rally_id must be between 1 and 21")
	}
	if input.SS < 0 {
		return errors.New("ss must be non-negative")
	}
	if input.TimeOfDay < 0 || input.TimeOfDay > 3 {
		return errors.New("time_of_day must be between 0 and 3")
	}
	var existing dailyChallenge
	if err := db.QueryRow(`
SELECT uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at
FROM daily_challenges
WHERE uid = ?
`, input.UID).Scan(&existing.UID, &existing.RallyID, &existing.SS, &existing.TimeOfDay, &existing.Weather, &existing.Team, &existing.TeamCategory, &existing.Position, &existing.CreatedAt, &existing.UpdatedAt); err != nil {
		return err
	}
	resetChallengeProgress := existing.RallyID != input.RallyID || existing.SS != input.SS
	now := time.Now().Unix()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	_, err = tx.Exec(`
UPDATE daily_challenges
SET rally_id = ?, ss = ?, time_of_day = ?, weather = ?, team = ?, team_category = ?, updated_at = ?
WHERE uid = ?
`, input.RallyID, input.SS, input.TimeOfDay, input.Weather, input.Team, input.TeamCategory, now, input.UID)
	if err != nil {
		return err
	}
	if resetChallengeProgress {
		if _, err := tx.Exec(`DELETE FROM daily_challenge_player_states WHERE challenge_uid = ?`, input.UID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM daily_challenge_scores WHERE challenge_uid = ?`, input.UID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM daily_challenge_score_submissions WHERE challenge_uid = ?`, input.UID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	tx = nil
	if redis != nil {
		_, _ = redis.Del(dailyChallengesCacheKey)
	}
	if resetChallengeProgress && sessions != nil {
		sessions.deletePendingDailyScoresByChallengeUID(input.UID)
	}
	if resetChallengeProgress {
		if err := clearDailyChallengeGhosts(ghostDir, input.UID); err != nil {
			return err
		}
	}
	// 手动改图后同步当天的轮换记录，面板历史与实际生效配置保持一致。
	syncDailyRotationPeriod(db, input.UID, input.RallyID, input.SS, input.Weather, input.TimeOfDay)
	return nil
}

func dailyChallengeRallyName(rallyID int) string {
	return fmt.Sprintf("Rally_%02d", rallyID)
}

func buildDailyChallengePayload(item dailyChallenge, startAtText, endAtText string) gin.H {
	leaderboardID := item.UID + "_global_table"
	return gin.H{
		"uid":                    item.UID,
		"id":                     38000 + item.Position,
		"title":                  "zrzerzeezz",
		"description":            "zrezrezzr",
		"OptionalName":           "",
		"title_id":               1,
		"description_id":         2,
		"date_start":             startAtText,
		"date_end":               endAtText,
		"date_show_start":        startAtText,
		"date_show_end":          endAtText,
		"specials":               []gin.H{{"rally": dailyChallengeRallyName(item.RallyID), "ss": item.SS, "day": 0, "index_in_day": 0, "time_of_day": item.TimeOfDay, "weather": item.Weather, "leaderboard_table_id": leaderboardID}},
		"can_change_team":        false,
		"team":                   item.Team,
		"team_category":          item.TeamCategory,
		"event_type":             8,
		"is_challenge_active":    true,
		"platform_filter":        2147483647,
		"leaderboard_table_id":   leaderboardID,
		"top_score":              -1,
		"platformTopScores":      nil,
		"download_images":        emptyChallengeImages(),
		"download_token":         "",
		"damage_settings":        defaultChallengeDamageSettings(),
		"uses_settings":          false,
		"PlatformsAvailable":     nil,
		"TeamsMaxCountedPlayers": gin.H{"Int32": 0, "Valid": false},
		"TeamsSeasonId":          gin.H{"Int32": 0, "Valid": false},
		"TeamsEventId":           gin.H{"Int32": 0, "Valid": false},
		"nb_tries":               0,
		"nb_tries_finished":      0,
		"current_special_idx":    0,
		"specials_seed":          0,
	}
}

// —————— 周赛（静态数据）——————

type weeklySpecial struct {
	RallyID    int
	SS         int
	Day        int
	IndexInDay int
	TimeOfDay  int
	Weather    int
}

type weeklyChallengeDef struct {
	UID       string
	EventType int
	Team      int
	Specials  []weeklySpecial
}

// 当前固定周赛配置（只保留单人周赛）
var weeklyChallengeDefs = []weeklyChallengeDef{
	{
		UID:       "lw_01",
		EventType: 9,
		Team:      3,
		Specials: []weeklySpecial{
			{RallyID: 1, SS: 3, Day: 0, IndexInDay: 1, TimeOfDay: 1, Weather: 0},
			{RallyID: 1, SS: 2, Day: 0, IndexInDay: 2, TimeOfDay: 2, Weather: 1},
			{RallyID: 1, SS: 1, Day: 1, IndexInDay: 0, TimeOfDay: 0, Weather: 0},
			{RallyID: 1, SS: 4, Day: 1, IndexInDay: 1, TimeOfDay: 2, Weather: 1},
			{RallyID: 1, SS: 5, Day: 2, IndexInDay: 0, TimeOfDay: 0, Weather: 0},
			{RallyID: 1, SS: 6, Day: 2, IndexInDay: 1, TimeOfDay: 0, Weather: 0},
		},
	},
}

func currentWeeklyWindowUTC() (time.Time, time.Time) {
	now := time.Now().UTC()
	return now.Add(-72 * time.Hour), now.Add(96 * time.Hour)
}

func buildWeeklyChallengePayload(def weeklyChallengeDef, startAtText, endAtText string) gin.H {
	specials := make([]gin.H, 0, len(def.Specials))
	for _, sp := range def.Specials {
		specials = append(specials, gin.H{
			"rally":                dailyChallengeRallyName(sp.RallyID),
			"ss":                   sp.SS,
			"day":                  sp.Day,
			"index_in_day":         sp.IndexInDay,
			"time_of_day":          sp.TimeOfDay,
			"weather":              sp.Weather,
			"leaderboard_table_id": fmt.Sprintf("%s_d%d_s%d", def.UID, sp.Day, sp.IndexInDay),
		})
	}
	return gin.H{
		"uid":                    def.UID,
		"id":                     39000 + len(weeklyChallengeDefs),
		"title":                  "zrzerzeezz",
		"description":            "zrezrezzr",
		"OptionalName":           "",
		"title_id":               1,
		"description_id":         2,
		"date_start":             startAtText,
		"date_end":               endAtText,
		"date_show_start":        startAtText,
		"date_show_end":          endAtText,
		"specials":               specials,
		"can_change_team":        false,
		"team":                   def.Team,
		"team_category":          0,
		"event_type":             def.EventType,
		"is_challenge_active":    true,
		"platform_filter":        2147483647,
		"leaderboard_table_id":   def.UID + "_global_table",
		"top_score":              -1,
		"platformTopScores":      nil,
		"download_images":        emptyChallengeImages(),
		"download_token":         "",
		"damage_settings":        defaultChallengeDamageSettings(),
		"uses_settings":          false,
		"PlatformsAvailable":     nil,
		"TeamsMaxCountedPlayers": gin.H{"Int32": 0, "Valid": false},
		"TeamsSeasonId":          gin.H{"Int32": 0, "Valid": false},
		"TeamsEventId":           gin.H{"Int32": 0, "Valid": false},
		"nb_tries":               0,
		"nb_tries_finished":      0,
		"current_special_idx":    0,
		"specials_seed":          0,
	}
}

func parseDailyChallengeInput(input dailyChallengeInput) dailyChallengeInput {
	input.UID = strings.TrimSpace(input.UID)
	return input
}

func isWeeklyChallengeUID(uid string) bool {
	uid = strings.TrimSpace(uid)
	for _, def := range weeklyChallengeDefs {
		if def.UID == uid {
			return true
		}
	}
	return false
}

func seedWeeklyChallengeSpecials(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM weekly_challenge_specials`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now().Unix()
	for _, def := range weeklyChallengeDefs {
		for i, sp := range def.Specials {
			if _, err := db.Exec(`
INSERT INTO weekly_challenge_specials (challenge_uid, rally_id, ss, day, index_in_day, time_of_day, weather, sort_order, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, def.UID, sp.RallyID, sp.SS, sp.Day, sp.IndexInDay, sp.TimeOfDay, sp.Weather, i, now, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadWeeklyChallengeSpecials(db *sql.DB, uid string) ([]weeklySpecial, error) {
	rows, err := db.Query(`
SELECT rally_id, ss, day, index_in_day, time_of_day, weather
FROM weekly_challenge_specials
WHERE challenge_uid = ?
ORDER BY sort_order ASC
`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var specials []weeklySpecial
	for rows.Next() {
		var sp weeklySpecial
		if err := rows.Scan(&sp.RallyID, &sp.SS, &sp.Day, &sp.IndexInDay, &sp.TimeOfDay, &sp.Weather); err != nil {
			return nil, err
		}
		specials = append(specials, sp)
	}
	return specials, rows.Err()
}

func loadWeeklyChallengeRallyIDAndSS(db *sql.DB, uid string, specialIdx int) (rallyID int, ss int, day int, err error) {
	err = db.QueryRow(`
SELECT rally_id, ss, day FROM weekly_challenge_specials
WHERE challenge_uid = ? AND sort_order = ?
`, uid, specialIdx).Scan(&rallyID, &ss, &day)
	return
}

func getWeeklyChallengeSpecialCount(db *sql.DB, uid string) (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(1) FROM weekly_challenge_specials WHERE challenge_uid = ?`, uid).Scan(&count)
	return count, err
}

func ensureChallengeExists(db *sql.DB, uid string) error {
	var dummy int
	if err := db.QueryRow(`SELECT 1 FROM daily_challenges WHERE uid = ?`, uid).Scan(&dummy); err == nil {
		return nil
	}
	return fmt.Errorf("unknown challenge: %s", uid)
}

const maxDailyChallengeSlots = 10

func ensureDailyChallengeSlots(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM daily_challenges`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now().Unix()
	for i := 1; i <= maxDailyChallengeSlots; i++ {
		uid := fmt.Sprintf("lb_%02d", i)
		_, err := db.Exec(`
INSERT OR IGNORE INTO daily_challenges (uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at)
VALUES (?, ?, 0, 0, 0, 10, 0, ?, ?, ?)
`, uid, i, i, now, now)
		if err != nil {
			return err
		}
	}
	return nil
}
