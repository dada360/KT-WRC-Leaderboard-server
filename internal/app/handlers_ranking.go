package app

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *server) handleScoreIsBetter(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input scoreIsBetterRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}

	sessionUser, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)
	if dailyParts, dailyErr := parseDailyBoardName(input.BoardName); dailyErr == nil {
		c.Set(ctxLogExtra, dailyParts.ChallengeUID)
		scoreValue, err := strconv.ParseInt(strings.TrimSpace(input.Score), 10, 64)
		if err != nil || scoreValue <= 0 {
			s.writeError(c, http.StatusBadRequest, "INVALID_SCORE", "score must be positive integer")
			return
		}
		isBetter, err := s.isDailyChallengeScoreBetter(dailyParts, sessionUser, scoreValue)
		if err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		s.sessions.setPendingDailyScore(input.Token, input.BoardName, scoreValue, input.FilterData0, 30*time.Second)
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{"is_better": isBetter}})
		return
	}
	parts, err := parseBoardName(input.BoardName)
	if err != nil {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
			"score_count":     0,
			"download_prefix": "",
			"download_token":  "",
			"rows":            []scoreGetRow{},
			"top_score":       "",
		}})
		return
	}
	scoreValue, err := strconv.ParseInt(strings.TrimSpace(input.Score), 10, 64)
	if err != nil || scoreValue <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_SCORE", "score must be positive integer")
		return
	}

	isBetter, err := s.submitRankingScore(parts.BoardName, sessionUser, dbUser, scoreValue, input.FilterData0)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	// 成绩变化可能把原第 10 名挤出前 N，随手清理掉它的回放文件。
	if isBetter {
		s.pruneRankingGhostsTopN(parts.BoardName)
	}

	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{"is_better": isBetter}})
}

func (s *server) handleScorePost(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input scorePostRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)
	if dailyParts, dailyErr := parseDailyBoardName(input.BoardName); dailyErr == nil {
		scoreValue, err := strconv.ParseInt(strings.TrimSpace(input.Score), 10, 64)
		if err == nil && scoreValue > 0 {
			isBetter, err := s.isDailyChallengeScoreBetter(dailyParts, current, scoreValue)
			if err != nil {
				s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
				return
			}
			if isBetter {
				if err := s.saveDailyChallengeGhostAttachment(dailyParts, strconv.FormatInt(current.UserID, 10), input.Attachment); err != nil {
					log.Printf("scorePost save daily ghost failed user_id=%d board_name=%q err=%v", current.UserID, strings.TrimSpace(input.BoardName), err)
				}
			}
		}
	} else if parts, boardErr := parseBoardName(input.BoardName); boardErr == nil {
		s.saveRankingGhostFromScorePost(parts, current, dbUser, input)
	}
	data := gin.H{"old_rank": 1145, "new_rank": 810}
	if pending, ok := s.sessions.getPendingDailyScore(input.Token); ok {
		data["score"] = strconv.FormatInt(pending.Score, 10)
		data["filter_data_0"] = pending.FilterData0
		data["board_name"] = pending.BoardName
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: data})
}

func (s *server) handleScoreGet(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input scoreGetRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)
	if dailyParts, dailyErr := parseDailyBoardName(input.BoardName); dailyErr == nil {
		c.Set(ctxLogExtra, dailyParts.ChallengeUID)
		attachmentTable, err := dailyAttachmentTable(dailyParts)
		if err != nil {
			s.writeError(c, http.StatusBadRequest, "INVALID_BOARD", err.Error())
			return
		}
		limit := input.Limit
		if limit <= 0 {
			limit = defaultScoreGetLimit
		}
		if limit > maxScoreGetLimit {
			limit = maxScoreGetLimit
		}
		offset := input.Offset
		if offset < 0 && input.Mode != 1 {
			offset = 0
		}
		scoreCount, err := s.countDailyChallengeScores(dailyParts)
		if err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		topScore, err := s.getTopDailyChallengeScore(dailyParts)
		if err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		rows := make([]scoreGetRow, 0)
		switch input.Mode {
		case 1:
			rows, err = s.getMyDailyChallengeRows(dailyParts, current)
			if err != nil {
				s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
				return
			}
		case 2:
			rows = []scoreGetRow{}
		default:
			rows, err = s.listDailyChallengeRows(dailyParts, limit, offset)
			if err != nil {
				s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
				return
			}
		}
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
			"score_count":     scoreCount,
			"download_prefix": requestBaseURL(c) + attachmentDownloadBaseURL + attachmentTable + "/",
			"download_token":  attachmentDownloadToken,
			"rows":            rows,
			"top_score":       topScore,
		}})
		return
	}

	parts, err := parseBoardName(input.BoardName)
	if err != nil {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
			"score_count":     0,
			"download_prefix": "",
			"download_token":  "",
			"rows":            []scoreGetRow{},
			"top_score":       "",
		}})
		return
	}

	limit := input.Limit
	if limit <= 0 {
		limit = defaultScoreGetLimit
	}
	if limit > maxScoreGetLimit {
		limit = maxScoreGetLimit
	}
	offset := input.Offset
	if offset < 0 && input.Mode != 1 {
		offset = 0
	}

	scoreCount, err := s.countRankingScoresByBoard(parts.BoardName)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	topScore, err := s.getTopScoreByBoard(parts.BoardName)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	rows := make([]scoreGetRow, 0)
	switch input.Mode {
	case 1:
		rows, err = s.getMyRankingRows(parts.BoardName, current, scoreCount)
	case 2:
		rows = []scoreGetRow{}
	default:
		rows, err = s.listRankingRows(parts.BoardName, limit, offset)
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	// 逐行按实际回放文件标记 attachment：没有回放的行不标，客户端才不会去请求不存在的 .attach。
	for i := range rows {
		rows[i].Attachment = ghostAttachmentExists(s.ghostDir, parts.BoardName, rows[i].UserID)
	}

	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"score_count":     scoreCount,
		"download_prefix": requestBaseURL(c) + attachmentDownloadBaseURL + parts.BoardName + "/",
		"download_token":  attachmentDownloadToken,
		"rows":            rows,
		"top_score":       topScore,
	}})
}

// saveRankingGhostFromScorePost 处理普通排行榜 scorePost 提交的回放附件。
// 客户端流程：scoreIsBetter 标为更优 → scorePost 携带 JWT（含 attachment）。
// 这里同时兜底写入成绩（避免调用方跳过 scoreIsBetter 时只有幽灵没有成绩），
// 并且只接受与当前最好成绩一致的回放，防止并发/重传时旧回放覆盖新纪录。
func (s *server) saveRankingGhostFromScorePost(parts boardNameParts, current session, dbUser user, input scorePostRequest) {
	boardName := parts.BoardName
	userID := strconv.FormatInt(current.UserID, 10)
	scoreValue, scoreErr := strconv.ParseInt(strings.TrimSpace(input.Score), 10, 64)
	attachment := strings.TrimSpace(input.Attachment)

	var best int64
	hasRow := s.db.QueryRow(`SELECT score FROM ranking_scores WHERE board_name = ? AND user_id = ?`, boardName, userID).Scan(&best) == nil
	// 客户端正常会先调 scoreIsBetter 落库；这里只在缺行或确实更快时兜底补写，
	// 避免重复提交覆盖 nickname/filter_data_0 等字段。
	scoreImproved := false
	if scoreErr == nil && scoreValue > 0 && (!hasRow || scoreValue < best) {
		if _, err := s.submitRankingScore(boardName, current, dbUser, scoreValue, input.FilterData0); err != nil {
			log.Printf("scorePost submit ranking score failed user_id=%s board=%q score=%d err=%v", userID, boardName, scoreValue, err)
		} else {
			scoreImproved = true
		}
		if err := s.db.QueryRow(`SELECT score FROM ranking_scores WHERE board_name = ? AND user_id = ?`, boardName, userID).Scan(&best); err == nil {
			hasRow = true
		}
	}
	if scoreImproved {
		s.pruneRankingGhostsTopN(boardName)
	}
	if attachment == "" {
		return
	}
	if scoreErr != nil || scoreValue <= 0 {
		log.Printf("scorePost skip ranking ghost: invalid score user_id=%s board=%q score=%q", userID, boardName, strings.TrimSpace(input.Score))
		return
	}
	if !hasRow {
		log.Printf("scorePost skip ranking ghost: no score row user_id=%s board=%q", userID, boardName)
		return
	}
	if scoreValue > best {
		log.Printf("scorePost skip stale ranking ghost user_id=%s board=%q score=%d best=%d", userID, boardName, scoreValue, best)
		return
	}
	// 只保存前 N 名玩家的回放；被挤到 N 名之后的成绩即使上传了附件也丢弃。
	keep, err := s.rankingGhostTopUsers(boardName, rankingGhostTopN)
	if err != nil {
		log.Printf("scorePost read ranking top users failed user_id=%s board=%q err=%v", userID, boardName, err)
		return
	}
	if !keep[userID] {
		log.Printf("scorePost skip ranking ghost: outside top %d user_id=%s board=%q score=%d", rankingGhostTopN, userID, boardName, scoreValue)
		return
	}
	decoded, err := decodeGhostAttachment(attachment)
	if err != nil {
		log.Printf("scorePost decode ranking ghost failed user_id=%s board=%q err=%v", userID, boardName, err)
		return
	}
	if err := saveGhostAttachment(s.ghostDir, boardName, userID, decoded); err != nil {
		log.Printf("scorePost save ranking ghost failed user_id=%s board=%q err=%v", userID, boardName, err)
		return
	}
	// 保存后再复核一次前 N 名，覆盖「校验后被别人刷新成绩挤出前 10」的并发窗口。
	s.pruneRankingGhostsTopN(boardName)
	log.Printf("[ghost] saved ranking attachment board=%s user_id=%s bytes=%d score=%d", boardName, userID, len(decoded), scoreValue)
}
