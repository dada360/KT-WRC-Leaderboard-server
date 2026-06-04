package app

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *server) handleAdminDailyChallengesPage(c *gin.Context) {
	items, err := loadDailyChallengesWithCache(s.db, s.redis)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"challenges": items}})
		return
	}
	renderHTMLTemplate(c, adminDailyChallengesPage, adminDailyChallengesPageData{Challenges: items, Message: strings.TrimSpace(c.Query("message")), Rallies: dailyChallengeRallies})
}

func (s *server) handleAdminDailyChallengeCreate(c *gin.Context) {
	var existing []dailyChallenge
	var err error
	if existing, err = loadDailyChallenges(s.db); err != nil {
		s.writeError(c, 500, "DB_ERROR", err.Error())
		return
	}
	if len(existing) >= maxDailyChallengeSlots {
		s.writeError(c, 400, "FULL", "已达到最大日赛数量")
		return
	}
	usedPositions := make(map[int]bool)
	for _, item := range existing {
		usedPositions[item.Position] = true
	}
	nextPos := 1
	for usedPositions[nextPos] {
		nextPos++
	}
	uid := fmt.Sprintf("lb_%02d", nextPos)
	now := nowUnix()
	_, err = s.db.Exec(`
INSERT INTO daily_challenges (uid, rally_id, ss, time_of_day, weather, team, team_category, position, created_at, updated_at)
VALUES (?, ?, 0, 0, 0, 10, 0, ?, ?, ?)
`, uid, nextPos, nextPos, now, now)
	if err != nil {
		s.writeError(c, 500, "DB_ERROR", err.Error())
		return
	}
	if s.redis != nil {
		_, _ = s.redis.Del(dailyChallengesCacheKey)
	}
	if wantsJSON(c) {
		c.JSON(200, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"created": uid}})
		return
	}
	c.Redirect(302, "/admin/daily-challenges?message=日赛已新增")
}

func (s *server) handleAdminDailyChallengeDelete(c *gin.Context) {
	uid := strings.TrimSpace(c.Param("uid"))
	if uid == "" {
		s.writeError(c, 400, "INVALID_INPUT", "uid missing")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		s.writeError(c, 500, "DB_ERROR", err.Error())
		return
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err := tx.Exec("DELETE FROM daily_challenges WHERE uid = ?", uid); err != nil {
		s.writeError(c, 500, "DB_ERROR", err.Error())
		return
	}
	for _, table := range []string{"daily_challenge_scores", "daily_challenge_score_submissions", "daily_challenge_player_states"} {
		if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE challenge_uid = ?", table), uid); err != nil {
			s.writeError(c, 500, "DB_ERROR", err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.writeError(c, 500, "DB_ERROR", err.Error())
		return
	}
	tx = nil
	if s.redis != nil {
		_, _ = s.redis.Del(dailyChallengesCacheKey)
	}
	if err := clearDailyChallengeGhosts(s.ghostDir, uid); err != nil {
		s.writeError(c, 500, "GHOST_ERROR", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(200, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"deleted": uid}})
		return
	}
	c.Redirect(302, "/admin/daily-challenges?message=日赛已删除")
}

func (s *server) handleAdminDailyChallengeUpdate(c *gin.Context) {
	var input dailyChallengeInput
	if err := c.ShouldBind(&input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", err.Error())
		return
	}
	input = parseDailyChallengeInput(input)
	if input.UID == "" {
		input.UID = strings.TrimSpace(c.Param("uid"))
	}
	if err := updateDailyChallenge(s.db, s.redis, s.sessions, s.ghostDir, input); err != nil {
		s.writeError(c, http.StatusBadRequest, "UPDATE_FAILED", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"updated": true}})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/daily-challenges?message=日赛配置已更新")
}
