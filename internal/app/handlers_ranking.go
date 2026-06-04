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

	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"score_count":     scoreCount,
		"download_prefix": requestBaseURL(c) + attachmentDownloadBaseURL + "47/",
		"download_token":  attachmentDownloadToken,
		"rows":            rows,
		"top_score":       topScore,
	}})
}
