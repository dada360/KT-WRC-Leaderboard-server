package app

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const pendingDailyScoreTTL = 30

var errDailyChallengeTryNotStarted = errors.New("challenge try not started")

func parseDailyBoardName(boardName string) (dailyBoardParts, error) {
	trimmed := strings.TrimSpace(boardName)
	if trimmed == "" {
		return dailyBoardParts{}, errors.New("empty board_name")
	}
	parts := strings.Split(trimmed, "_")
	if len(parts) < 5 {
		return dailyBoardParts{}, errors.New("not a daily challenge board")
	}
	if parts[0] != "lb" || parts[2] != "global" || parts[3] != "table" {
		return dailyBoardParts{}, errors.New("unsupported daily challenge board format")
	}
	groupID, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return dailyBoardParts{}, fmt.Errorf("parse group id: %w", err)
	}
	challengeUID := strings.Join(parts[:2], "_")
	return dailyBoardParts{ChallengeUID: challengeUID, GroupID: groupID, BaseBoard: trimmed}, nil
}

func dailyAttachmentTable(parts dailyBoardParts) (string, error) {
	uid := strings.TrimSpace(parts.ChallengeUID)
	if !strings.HasPrefix(uid, "lb_") || len(uid) < 5 {
		return "", errors.New("unsupported daily challenge uid")
	}
	table := uid[3:]
	if len(table) != 2 {
		return "", errors.New("unsupported daily challenge table")
	}
	return table, nil
}

func clearDailyChallengeGhosts(ghostDir, uid string) error {
	ghostDir = strings.TrimSpace(ghostDir)
	if ghostDir == "" {
		return nil
	}
	uid = strings.TrimSpace(uid)
	if !strings.HasPrefix(uid, "lb_") || len(uid) < 5 {
		return nil
	}
	table := uid[3:]
	path := filepath.Join(ghostDir, table)
	return os.RemoveAll(path)
}

func (s *server) loadDailyChallengeByUID(uid string) (dailyChallenge, error) {
	var item dailyChallenge
	err := s.db.QueryRow(`
SELECT uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at
FROM daily_challenges
WHERE uid = ?
`, uid).Scan(&item.UID, &item.RallyID, &item.SS, &item.TimeOfDay, &item.Weather, &item.Team, &item.TeamCategory, &item.Position, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (s *server) ensureDailyChallengeExists(uid string) error {
	return ensureChallengeExists(s.db, uid)
}

func (s *server) submitDailyChallengeScore(parts dailyBoardParts, current session, dbUser user, score int64, filterData0 int) (bool, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return false, err
	}
	userID := strconv.FormatInt(current.UserID, 10)
	now := nowUnix()
	var existingScore int64
	err = s.db.QueryRow(`
SELECT score FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ? AND user_id = ?
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID).Scan(&existingScore)
	var isBetter bool
	switch {
	case err == sql.ErrNoRows:
		_, err = s.db.Exec(`
INSERT INTO daily_challenge_scores (challenge_uid, group_id, rally_id, ss, user_id, platform_user_id, nickname, filter_data_0, score, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID, dbUser.PlatformUserID, dbUser.Nickname, filterData0, score, now, now)
		isBetter = err == nil
	case err != nil:
		return false, err
	case score < existingScore:
		_, err = s.db.Exec(`
UPDATE daily_challenge_scores
SET platform_user_id = ?, nickname = ?, filter_data_0 = ?, score = ?, updated_at = ?
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ? AND user_id = ?
`, dbUser.PlatformUserID, dbUser.Nickname, filterData0, score, now, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID)
		isBetter = err == nil
	default:
		_, err = s.db.Exec(`
UPDATE daily_challenge_scores
SET platform_user_id = ?, nickname = ?, filter_data_0 = ?, updated_at = ?
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ? AND user_id = ?
`, dbUser.PlatformUserID, dbUser.Nickname, filterData0, now, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID)
		isBetter = false
	}
	if err != nil {
		return false, err
	}
	_, insertErr := s.db.Exec(`
INSERT INTO daily_challenge_score_submissions (challenge_uid, group_id, rally_id, ss, user_id, platform_user_id, nickname, filter_data_0, score, is_better, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID, dbUser.PlatformUserID, dbUser.Nickname, filterData0, score, boolToInt(isBetter), now)
	if insertErr != nil {
		return false, insertErr
	}
	return isBetter, nil
}

func (s *server) isDailyChallengeScoreBetter(parts dailyBoardParts, current session, score int64) (bool, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return false, err
	}
	userID := strconv.FormatInt(current.UserID, 10)
	var existingScore int64
	err = s.db.QueryRow(`
SELECT score FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ? AND user_id = ?
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID).Scan(&existingScore)
	switch {
	case err == sql.ErrNoRows:
		return true, nil
	case err != nil:
		return false, err
	default:
		return score < existingScore, nil
	}
}





func (s *server) listDailyChallengeTryScoresByEventUID(eventUID string, current session) ([]int64, error) {
	challenge, err := s.loadDailyChallengeByUID(strings.TrimSpace(eventUID))
	if err != nil {
		return nil, err
	}
	userID := strconv.FormatInt(current.UserID, 10)
	rows, err := s.db.Query(`
SELECT score
FROM daily_challenge_score_submissions
WHERE challenge_uid = ? AND group_id = 1 AND rally_id = ? AND ss = ? AND user_id = ?
ORDER BY created_at ASC, rowid ASC
`, challenge.UID, challenge.RallyID, challenge.SS, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]int64, 0, maxDailyChallengeTries)
	for rows.Next() {
		var score int64
		if err := rows.Scan(&score); err != nil {
			return nil, err
		}
		items = append(items, score)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}



func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (s *server) countDailyChallengeScores(parts dailyBoardParts) (int64, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return 0, err
	}
	var count int64
	err = s.db.QueryRow(`
SELECT COUNT(1) FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ?
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS).Scan(&count)
	return count, err
}

func (s *server) getTopDailyChallengeScore(parts dailyBoardParts) (string, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return "", err
	}
	var score int64
	err = s.db.QueryRow(`
SELECT score FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ?
ORDER BY score ASC, updated_at ASC, user_id ASC LIMIT 1
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS).Scan(&score)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(score, 10), nil
}

func (s *server) listDailyChallengeRows(parts dailyBoardParts, limit, offset int) ([]scoreGetRow, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`
SELECT user_id, platform_user_id, nickname, filter_data_0, score
FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ?
ORDER BY score ASC, updated_at ASC, user_id ASC
LIMIT ? OFFSET ?
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]scoreGetRow, 0, limit)
	rank := offset
	for rows.Next() {
		var userID, platformUserID, nickname string
		var filterData0 int
		var score int64
		if err := rows.Scan(&userID, &platformUserID, &nickname, &filterData0, &score); err != nil {
			return nil, err
		}
		rank++
		items = append(items, buildScoreGetRow(userID, platformUserID, nickname, filterData0, score, rank))
	}
	return items, rows.Err()
}

func (s *server) saveDailyChallengeGhostAttachment(parts dailyBoardParts, userID, attachment string) error {
	if s == nil || strings.TrimSpace(s.ghostDir) == "" {
		return nil
	}
	attachment = strings.TrimSpace(attachment)
	if attachment == "" {
		return nil
	}
	table, err := dailyAttachmentTable(parts)
	if err != nil {
		return err
	}
	targetDir := filepath.Join(s.ghostDir, table)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	decoded, err := base64.StdEncoding.DecodeString(attachment)
	if err != nil {
		return err
	}
	path := filepath.Join(targetDir, strings.TrimSpace(userID)+".attach")
	return os.WriteFile(path, decoded, 0o644)
}

func (s *server) getMyDailyChallengeRows(parts dailyBoardParts, current session) ([]scoreGetRow, error) {
	challenge, err := s.loadDailyChallengeByUID(parts.ChallengeUID)
	if err != nil {
		return nil, err
	}
	userID := strconv.FormatInt(current.UserID, 10)
	var record rankingScoreRecord
	err = s.db.QueryRow(`
SELECT id, user_id, platform_user_id, nickname, filter_data_0, score, created_at, updated_at
FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ? AND user_id = ?
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, userID).Scan(&record.ID, &record.UserID, &record.PlatformUserID, &record.Nickname, &record.FilterData0, &record.Score, &record.CreatedAt, &record.UpdatedAt)
	if err == sql.ErrNoRows {
		return []scoreGetRow{}, nil
	}
	if err != nil {
		return nil, err
	}
	var rank int
	err = s.db.QueryRow(`
SELECT COUNT(1)
FROM daily_challenge_scores
WHERE challenge_uid = ? AND group_id = ? AND rally_id = ? AND ss = ?
  AND (score < ? OR (score = ? AND (updated_at < ? OR (updated_at = ? AND user_id < ?))))
`, challenge.UID, parts.GroupID, challenge.RallyID, challenge.SS, record.Score, record.Score, record.UpdatedAt, record.UpdatedAt, record.UserID).Scan(&rank)
	if err != nil {
		return nil, err
	}
	return []scoreGetRow{buildScoreGetRow(record.UserID, record.PlatformUserID, record.Nickname, record.FilterData0, record.Score, rank+1)}, nil
}

