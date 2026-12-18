package app

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *server) handleGetAllChallenges(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input tokenOnlyRequest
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
	// 日赛按本地自然日 0 点切换，窗口与轮换周期保持一致。
	startAt, endAt := dailyRotationWindow(time.Now())
	startAtText := formatUTC(startAt)
	endAtText := formatUTC(endAt)
	items, err := loadDailyChallengesWithCache(s.db, s.redis)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	stateByChallenge, err := s.listDailyChallengePlayerStates(current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	challenges := make([]gin.H, 0, len(items))
	for _, item := range items {
		payload := buildDailyChallengePayload(item, startAtText, endAtText)
		if state, ok := stateByChallenge[item.UID]; ok {
			payload["nb_tries"] = state.NbTries
			payload["nb_tries_finished"] = state.NbTriesFinished
			payload["try_in_progress"] = state.TryInProgress
		} else {
			payload["nb_tries"] = 0
			payload["nb_tries_finished"] = 0
			payload["try_in_progress"] = false
		}
		challenges = append(challenges, payload)
	}

	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: challenges})
}

func (s *server) handleStartPlayerTry(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input startPlayerTryRequest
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
	c.Set(ctxLogExtra, input.ChallengeUID)
	if err := s.ensureDailyChallengeExists(input.ChallengeUID); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", err.Error())
		return
	}
	oldState, _ := s.getDailyChallengePlayerState(input.ChallengeUID, current.UserID)
	state, err := s.incrementDailyChallengeNbTries(input.ChallengeUID, current.UserID)
	if err != nil {
		if err == errDailyChallengeTriesExhausted {
			s.writeError(c, http.StatusBadRequest, "NO_REMAINING_TRIES", err.Error())
			return
		}
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	_ = state
	remainingTries := maxDailyChallengeTries - oldState.NbTries
	if remainingTries < 0 {
		remainingTries = 0
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"challenge_uid":   input.ChallengeUID,
		"remaining_tries": remainingTries,
		"is_warmup":       input.IsWarmup,
	}})
}

func (s *server) handleCanPlayerTry(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input startPlayerTryRequest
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
	c.Set(ctxLogExtra, input.ChallengeUID)
	if err := s.ensureDailyChallengeExists(input.ChallengeUID); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", err.Error())
		return
	}
	state, err := s.getDailyChallengePlayerState(input.ChallengeUID, current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	remainingTries := maxDailyChallengeTries - state.NbTries
	if remainingTries < 0 {
		remainingTries = 0
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"challenge_uid":   input.ChallengeUID,
		"remaining_tries": remainingTries,
		"is_warmup":       input.IsWarmup,
	}})
}

func (s *server) handleStartSpecial(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input startSpecialRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	if err := s.ensureDailyChallengeExists(input.ChallengeUID); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", err.Error())
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: nil})
}

func (s *server) handleEndPlayerTry(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input endPlayerTryRequest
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
	c.Set(ctxLogExtra, input.ChallengeUID)
	if err := s.ensureDailyChallengeExists(input.ChallengeUID); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", err.Error())
		return
	}
	state, err := s.incrementDailyChallengeNbTriesFinished(input.ChallengeUID, current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	remainingTries := maxDailyChallengeTries - state.NbTries
	if remainingTries < 0 {
		remainingTries = 0
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"challenge_uid":   input.ChallengeUID,
		"remaining_tries": remainingTries,
		"is_warmup":       false,
	}})
}

func (s *server) handleGetTriesSpecialsScores(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getTriesSpecialsScoresRequest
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
	if err := s.ensureDailyChallengeExists(input.EventUID); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", err.Error())
		return
	}
	tryScores, err := s.listDailyChallengeTryScoresByEventUID(input.EventUID, current)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	tries := make([]gin.H, 0, len(tryScores))
	for _, score := range tryScores {
		tries = append(tries, gin.H{
			"specials": []gin.H{{"score": score}},
		})
	}
	if len(tries) == 0 {
		tries = []gin.H{{"specials": []gin.H{}}}
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"tries": tries,
	}})
}

func (s *server) handleFinishSpecialNotice(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input finishSpecialNoticeRequest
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
	c.Set(ctxLogExtra, strings.TrimSpace(input.ChallengeUID))
	challengeUID := strings.TrimSpace(input.ChallengeUID)
	dailyParts, err := parseDailyBoardName(strings.TrimSpace(input.LeaderboardTableID) + "_1")
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BOARD", err.Error())
		return
	}
	if dailyParts.ChallengeUID != challengeUID {
		s.writeError(c, http.StatusBadRequest, "INVALID_CHALLENGE", "challenge_uid does not match leaderboard_table_id")
		return
	}
	state, err := s.getDailyChallengePlayerState(dailyParts.ChallengeUID, current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if state.NbTries <= 0 || state.NbTriesFinished > state.NbTries {
		s.writeError(c, http.StatusBadRequest, "TRY_NOT_STARTED", errDailyChallengeTryNotStarted.Error())
		return
	}
	isDNF := input.IsDNF || (!input.IsDNF && input.Score == 1800000 && state.TryInProgress)
	if isDNF {
		if !state.TryInProgress {
			s.writeError(c, http.StatusBadRequest, "TRY_NOT_STARTED", errDailyChallengeTryNotStarted.Error())
			return
		}
		if _, err := s.incrementDailyChallengeNbTriesFinished(dailyParts.ChallengeUID, current.UserID); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: nil})
		return
	}
	if state.TryInProgress || state.NbTriesFinished < state.NbTries {
		s.writeError(c, http.StatusBadRequest, "TRY_NOT_FINISHED", "challenge try not finished")
		return
	}
	scoreValue := input.Score
	filterData0 := 0
	if pending, ok := s.sessions.getPendingDailyScore(input.Token); ok {
		scoreValue = pending.Score
		filterData0 = pending.FilterData0
		s.sessions.deletePendingDailyScore(input.Token)
	}
	_, err = s.submitDailyChallengeScore(dailyParts, current, dbUser, scoreValue, filterData0)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: nil})
}
