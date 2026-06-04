package app

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func (s *server) requireJWTSession(c interface{ GetHeader(string) string }) (session, user, error) {
	token := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		return session{}, user{}, errors.New("token not found or expired")
	}
	return s.requireSessionUser(token)
}

func (s *server) requireSessionUser(token string) (session, user, error) {
	current, ok := s.sessions.get(strings.TrimSpace(token))
	if !ok {
		return session{}, user{}, errors.New("token not found or expired")
	}
	dbUser, err := s.getUserByID(current.UserID)
	if err != nil {
		return session{}, user{}, err
	}
	return current, dbUser, nil
}

func (s *server) getUserByID(userID int64) (user, error) {
	var item user
	err := s.db.QueryRow(`
SELECT id, platform_user_id, nickname, player_key, platform
FROM users
WHERE id = ?
`, userID).Scan(&item.ID, &item.PlatformUserID, &item.Nickname, &item.PlayerKey, &item.Platform)
	return item, err
}

func (s *server) submitRankingScore(boardName string, current session, dbUser user, score int64, filterData0 int) (bool, error) {
	userID := strconv.FormatInt(current.UserID, 10)
	now := nowUnix()
	var existingScore int64
	err := s.db.QueryRow(`
SELECT score FROM ranking_scores WHERE board_name = ? AND user_id = ?
`, boardName, userID).Scan(&existingScore)
	switch {
	case err == sql.ErrNoRows:
		_, insertErr := s.db.Exec(`
INSERT INTO ranking_scores (board_name, user_id, platform_user_id, nickname, filter_data_0, score, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`, boardName, userID, dbUser.PlatformUserID, dbUser.Nickname, filterData0, score, now, now)
		return insertErr == nil, insertErr
	case err != nil:
		return false, err
	case score < existingScore:
		_, updateErr := s.db.Exec(`
UPDATE ranking_scores
SET platform_user_id = ?, nickname = ?, filter_data_0 = ?, score = ?, updated_at = ?
WHERE board_name = ? AND user_id = ?
`, dbUser.PlatformUserID, dbUser.Nickname, filterData0, score, now, boardName, userID)
		return updateErr == nil, updateErr
	default:
		_, updateErr := s.db.Exec(`
UPDATE ranking_scores
SET platform_user_id = ?, nickname = ?, filter_data_0 = ?
WHERE board_name = ? AND user_id = ?
`, dbUser.PlatformUserID, dbUser.Nickname, filterData0, boardName, userID)
		return false, updateErr
	}
}

func (s *server) countRankingScoresByBoard(boardName string) (int64, error) {
	var count int64
	err := s.db.QueryRow(`SELECT COUNT(1) FROM ranking_scores WHERE board_name = ?`, boardName).Scan(&count)
	return count, err
}

func (s *server) getTopScoreByBoard(boardName string) (string, error) {
	var score int64
	err := s.db.QueryRow(`
SELECT score FROM ranking_scores WHERE board_name = ? ORDER BY score ASC, updated_at ASC, user_id ASC LIMIT 1
`, boardName).Scan(&score)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(score, 10), nil
}

func (s *server) listRankingRows(boardName string, limit, offset int) ([]scoreGetRow, error) {
	rows, err := s.db.Query(`
SELECT user_id, platform_user_id, nickname, filter_data_0, score
FROM ranking_scores
WHERE board_name = ?
ORDER BY score ASC, updated_at ASC, user_id ASC
LIMIT ? OFFSET ?
`, boardName, limit, offset)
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

func (s *server) getMyRankingRows(boardName string, current session, totalCount int64) ([]scoreGetRow, error) {
	userID := strconv.FormatInt(current.UserID, 10)
	var record rankingScoreRecord
	err := s.db.QueryRow(`
SELECT id, board_name, user_id, platform_user_id, nickname, filter_data_0, score, created_at, updated_at
FROM ranking_scores
WHERE board_name = ? AND user_id = ?
`, boardName, userID).Scan(&record.ID, &record.BoardName, &record.UserID, &record.PlatformUserID, &record.Nickname, &record.FilterData0, &record.Score, &record.CreatedAt, &record.UpdatedAt)
	if err == sql.ErrNoRows {
		return []scoreGetRow{}, nil
	}
	if err != nil {
		return nil, err
	}

	var rank int
	err = s.db.QueryRow(`
SELECT COUNT(1)
FROM ranking_scores
WHERE board_name = ?
  AND (score < ? OR (score = ? AND (updated_at < ? OR (updated_at = ? AND user_id < ?))))
`, boardName, record.Score, record.Score, record.UpdatedAt, record.UpdatedAt, record.UserID).Scan(&rank)
	if err != nil {
		return nil, err
	}
	_ = totalCount
	return []scoreGetRow{buildScoreGetRow(record.UserID, record.PlatformUserID, record.Nickname, record.FilterData0, record.Score, rank+1)}, nil
}

func buildScoreGetRow(userID, platformUserID, nickname string, filterData0 int, score int64, rank int) scoreGetRow {
	genericID := any(userID)
	if numericID, err := strconv.ParseInt(strings.TrimSpace(userID), 10, 64); err == nil {
		genericID = numericID
	}
	return scoreGetRow{
		UserID:         userID,
		Score:          strconv.FormatInt(score, 10),
		FilterData0:    filterData0,
		PlatformUserID: platformUserID,
		Platform:       "Steam",
		Nickname:       nickname,
		GenericID:      genericID,
		Attachment:     true,
		Rank:           rank,
	}
}

func (s *server) upsertUser(payload jwtPayload) (user, error) {
	now := nowUnix()

	var existing user
	err := s.db.QueryRow(`
SELECT id, platform_user_id, nickname, player_key, platform
FROM users
WHERE platform_user_id = ?
`, payload.PlatformUserID).Scan(&existing.ID, &existing.PlatformUserID, &existing.Nickname, &existing.PlayerKey, &existing.Platform)
	switch {
	case err == nil:
		_, updateErr := s.db.Exec(`
UPDATE users
SET nickname = ?, player_key = ?, platform = ?, updated_at = ?
WHERE id = ?
`, payload.Nickname, payload.Key, payload.Platform, now, existing.ID)
		if updateErr != nil {
			return user{}, updateErr
		}
		existing.Nickname = payload.Nickname
		existing.PlayerKey = payload.Key
		existing.Platform = payload.Platform
		return existing, nil
	case err == sql.ErrNoRows:
	default:
		return user{}, err
	}

	newID, err := s.nextUserID()
	if err != nil {
		return user{}, err
	}
	_, err = s.db.Exec(`
INSERT INTO users (id, platform_user_id, nickname, player_key, platform, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
`, newID, payload.PlatformUserID, payload.Nickname, payload.Key, payload.Platform, now, now)
	if err != nil {
		return user{}, err
	}
	return user{ID: newID, PlatformUserID: payload.PlatformUserID, Nickname: payload.Nickname, PlayerKey: payload.Key, Platform: payload.Platform}, nil
}

func (s *server) nextUserID() (int64, error) {
	var next int64
	err := s.db.QueryRow(`SELECT COALESCE(MAX(id), 99) + 1 FROM users`).Scan(&next)
	return next, err
}

func (s *server) debugBoardName(boardName string) string {
	parts, err := parseBoardName(boardName)
	if err != nil {
		return boardName
	}
	return fmt.Sprintf("%s[%s]", parts.BoardName, parts.ClassCode)
}
