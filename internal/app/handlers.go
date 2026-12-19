package app

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *server) requireToken(input tokenOnlyRequest, c *gin.Context) bool {
	_, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return false
	}
	c.Set(ctxNickname, dbUser.Nickname)
	return true
}

func requestBaseURL(c *gin.Context) string {
	scheme := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if scheme == "" {
		scheme = "https"
		if c.Request.TLS == nil {
			forwardedPort := strings.TrimSpace(c.GetHeader("X-Forwarded-Port"))
			if forwardedPort != "" && forwardedPort != "443" {
				scheme = "http"
			}
		}
	}
	host := strings.TrimSpace(c.Request.Host)
	if host == "" {
		host = strings.TrimSpace(c.GetHeader("Host"))
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

func (s *server) handleLogin(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	var payload jwtPayload
	if err := decodeJWTPayload(rawJWT, &payload); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if strings.TrimSpace(payload.Nickname) == "" || strings.TrimSpace(payload.Key) == "" {
		s.writeError(c, http.StatusBadRequest, "INVALID_PAYLOAD", "nickname or key missing")
		return
	}

	userRecord, err := s.upsertUser(payload)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	token := s.sessions.create(userRecord)
	c.Set(ctxNickname, userRecord.Nickname)
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{
		"user_id":             fmt.Sprintf("%d", userRecord.ID),
		"token":               token,
		"req_genkey":          payload.Key,
		"new_user":            false,
		"token_validity_time": defaultTokenMaxAge,
	}})
}

func (s *server) handleGetPlayer(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getPlayerRequest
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
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"player": gin.H{
			"player_dc": gin.H{
				"player_ids": gin.H{
					"user_id":          fmt.Sprintf("%d", current.UserID),
					"nickname":         dbUser.Nickname,
					"platform":         dbUser.Platform,
					"platform_user_id": dbUser.PlatformUserID,
					"generic_id":       current.UserID,
				},
				"player_team_dc": gin.H{
					"team_small_dc": gin.H{
						"uid":                          "",
						"team_name":                    "",
						"owner_platform":               "",
						"owner_platform_user_id":       "",
						"current_league_team_group":    -1,
						"current_league_team_league":   -1,
						"current_league_team_division": -1,
						"private":                      false,
						"avatar_id":                    -1,
						"background_id":                0,
						"title1_id":                    0,
						"title2_id":                    1,
					},
					"player_status": 2,
				},
				"avatar_id":                    -1,
				"background_id":                0,
				"title_id":                     56,
				"xp_value":                     94410,
				"current_league_solo_group":    1,
				"current_league_solo_league":   6,
				"current_league_solo_division": 1,
			},
			"status_code":                        0,
			"last_period_league_solo_group_rank": 810,
			"last_period_league_solo_group_size": 114514,
			"last_period_league_team_group_rank": -1,
			"last_period_league_team_group_size": 0,
		},
		"social_relations": gin.H{
			"friends":                           nil,
			"friends_requests_sent_players":     nil,
			"friends_requests_received_players": nil,
			"blocked_players":                   nil,
			"blocked_by_players":                nil,
		},
		"teams_relations": gin.H{
			"requested_teams":      nil,
			"team_invitations":     nil,
			"player_request_limit": 3,
		},
		"my_team": gin.H{
			"team_dc": gin.H{
				"team_small_dc": gin.H{
					"uid":                          "",
					"team_name":                    "",
					"owner_platform":               "",
					"owner_platform_user_id":       "",
					"current_league_team_group":    0,
					"current_league_team_league":   0,
					"current_league_team_division": 0,
					"private":                      false,
					"avatar_id":                    0,
					"background_id":                0,
					"title1_id":                    0,
					"title2_id":                    0,
				},
				"members": nil,
			},
			"creation_date":             "0001-01-01T00:00:00Z",
			"description":               "",
			"best_league_team_league":   0,
			"best_league_team_division": 0,
			"league_group_id":           0,
			"invited_players":           nil,
			"player_requests":           nil,
			"logs":                      nil,
			"league_seasons_history":    nil,
			"team_members_limit":        8,
			"invitations_limit":         -1,
		},
	}})
}

func (s *server) handleGetUsersNickname(c *gin.Context) {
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
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{"nicknames": []string{}}})
}

func (s *server) handleRetrieveUserData(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input retrieveUserDataRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	pathUserID := url.PathEscape(strings.TrimSpace(input.RetrievedUserID))
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"download_path":  assetBaseURL(c) + "/download/car-state/" + pathUserID,
		"download_token": "",
	}})
}

func (s *server) handleDownloadCarState(c *gin.Context) {
	userID := strings.TrimSpace(c.Param("userID"))
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=car-state-%s.bin", userID))
	c.Data(http.StatusOK, "application/octet-stream", []byte{})
}

func (s *server) handleAttachmentDownload(c *gin.Context) {
	table := strings.TrimSpace(c.Param("table"))
	name := strings.TrimSpace(c.Param("name"))
	// 幽灵车回放会被同榜玩家反复拉取，给 CDN 一个小时的有效期；
	// 破纪录覆盖文件后旧缓存最迟一小时过期（文件名不变，靠 TTL 换新）。
	c.Header("Cache-Control", "public, max-age=3600")
	// table/name 只允许白名单字符，且最终路径必须落在 ghostDir 内（防止目录穿越）。
	if strings.TrimSpace(s.ghostDir) != "" && validGhostTableName(table) && validGhostFileName(name) {
		if path, err := ghostAttachmentPath(s.ghostDir, table, strings.TrimSuffix(name, ".attach")); err == nil {
			if file, err := os.Open(path); err == nil {
				defer file.Close()
				if info, err := file.Stat(); err == nil && !info.IsDir() {
					c.Header("Content-Type", "application/octet-stream")
					c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", name))
					http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
					return
				}
			}
		}
	}
	c.JSON(http.StatusNotFound, gin.H{
		"code":    "not_found",
		"message": "File with such name does not exist.",
		"status":  404,
	})
}

func (s *server) handleGetPlayerCustomization(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getPlayerCustomizationRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	data := gin.H{"avatar_id": -1, "background_id": 0, "title_id": 0}
	switch input.RequestedPlayer {
	case "7a4722a6-f09a-49bc-abef-4225664f73ce":
		data = gin.H{"avatar_id": 151, "background_id": 5, "title_id": 31}
	case "7c73ef46-d9c8-4729-9a3c-6caace6ea372":
		data = gin.H{"avatar_id": -1, "background_id": 79, "title_id": 74}
	case "b2311f28-dea1-40be-a454-77896a7db23c":
		data = gin.H{"avatar_id": -1, "background_id": 68, "title_id": 82}
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: data})
}

func (s *server) handleUpdatePlayerCustomization(c *gin.Context) {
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
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: nil})
}

func (s *server) handleGetActiveNews(c *gin.Context) {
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
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"uid":                "",
		"title":              "",
		"desc":               "",
		"url":                "",
		"date_start":         "0001-01-01T00:00:00Z",
		"date_end":           "0001-01-01T00:00:00Z",
		"has_branding":       false,
		"title_id":           0,
		"description_id":     0,
		"url_id":             0,
		"platform_filter":    0,
		"download_link":      "",
		"download_token":     "",
		"PlatformsAvailable": nil,
		"IsNewsActive":       false,
	}})
}

// normalizePlayerTeamState 保证 player_status 与 team_small_dc.uid 的组合有效。
// 游戏端 sub_14087BF50 判定：status=2 时必须无队伍（uid 为空），status=0/1 时必须有队伍；
// 否则会被视为缓存数据无效，点击排行榜时回退读取已失效的栈上 player_dc 并崩溃。
func normalizePlayerTeamState(teamUID string, playerStatus int) (string, int) {
	teamUID = strings.TrimSpace(teamUID)
	if teamUID == "" {
		return "", 2
	}
	if playerStatus != 0 && playerStatus != 1 {
		return teamUID, 0
	}
	return teamUID, playerStatus
}

// buildPlayerCardDC 构造 player_dc / other_player_dc 共用的玩家数据块。
func buildPlayerCardDC(identity playerCardIdentity, avatarID, backgroundID, titleID, xpValue, playerStatus int, teamUID string) gin.H {
	teamUID, playerStatus = normalizePlayerTeamState(teamUID, playerStatus)
	return gin.H{
		"player_ids": gin.H{
			"user_id":          identity.UserID,
			"nickname":         identity.Nickname,
			"platform":         identity.Platform,
			"platform_user_id": identity.PlatformUserID,
			"generic_id":       identity.GenericID,
		},
		"player_team_dc": gin.H{
			"team_small_dc": gin.H{
				"uid":                          teamUID,
				"team_name":                    "",
				"owner_platform":               "",
				"owner_platform_user_id":       "",
				"current_league_team_group":    -1,
				"current_league_team_league":   -1,
				"current_league_team_division": -1,
				"private":                      false,
				"avatar_id":                    -1,
				"background_id":                0,
				"title1_id":                    0,
				"title2_id":                    1,
			},
			"player_status": playerStatus,
		},
		"avatar_id":                    avatarID,
		"background_id":                backgroundID,
		"title_id":                     titleID,
		"xp_value":                     xpValue,
		"current_league_solo_group":    1,
		"current_league_solo_league":   6,
		"current_league_solo_division": 1,
	}
}

// handleGetAnotherPlayerDriverCard 处理排行榜/社交中点击其他玩家时拉取驾驶卡数据。
// 抓包 2026-04-08-195026 已确认：请求字段 player_uid；响应 data 必须包含 player、
// other_player_dc 与 social_error_code，不能返回空对象，否则客户端解析崩溃。
func (s *server) handleGetAnotherPlayerDriverCard(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getAnotherPlayerDriverCardRequest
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

	other, err := s.findPlayerCardIdentity(input.PlayerUID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	currentPlatform := strings.TrimSpace(dbUser.Platform)
	if currentPlatform == "" {
		currentPlatform = "Steam"
	}
	currentIdentity := playerCardIdentity{
		UserID:         fmt.Sprintf("%d", current.UserID),
		Nickname:       dbUser.Nickname,
		Platform:       currentPlatform,
		PlatformUserID: dbUser.PlatformUserID,
		GenericID:      current.UserID,
	}

	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"player": gin.H{
			"player_dc":                          buildPlayerCardDC(currentIdentity, input.AvatarID, input.BackgroundID, input.TitleID, input.XPValue, input.CurrentPlayerStatus, input.CurrentTeamUID),
			"status_code":                        0,
			"last_period_league_solo_group_rank": 810,
			"last_period_league_solo_group_size": 114514,
			"last_period_league_team_group_rank": -1,
			"last_period_league_team_group_size": 0,
		},
		"other_player_dc":   buildPlayerCardDC(other, -1, 0, 0, 0, 2, ""),
		"social_error_code": 0,
	}})
}

func (s *server) handleMultiplayerConnect(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input map[string]interface{}
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	c.JSON(http.StatusOK, multiplayerConnectResponse{
		Status:     7,
		StatusText: "No multiplayer sever found",
		Msg:        "No multiplayer server available",
		Date:       nowUnix(),
	})
}

func (s *server) handleGetPlayersTeamName(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getPlayersTeamNameRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	teamsNames := make([]string, len(input.Players))
	teamsOwnerPlatforms := make([]string, len(input.Players))
	teamsOwnerPlatformUserIDs := make([]string, len(input.Players))
	for i := range input.Players {
		teamsNames[i] = ""
		teamsOwnerPlatforms[i] = ""
		teamsOwnerPlatformUserIDs[i] = ""
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"teams_names":                   teamsNames,
		"teams_owner_platforms":         teamsOwnerPlatforms,
		"teams_owner_platform_user_ids": teamsOwnerPlatformUserIDs,
	}})
}

func (s *server) handleAnalytics(c *gin.Context) {
	if _, err := readRawBody(c); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (s *server) writeError(c *gin.Context, httpCode int, statusText, msg string) {
	c.JSON(httpCode, apiResponse{Status: httpCode, StatusText: statusText, Msg: msg, Date: nowUnix(), Data: gin.H{}})
}

func emptyChallengeImages() []gin.H {
	return []gin.H{
		{"download_link": "", "data_slot": 0, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 1, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 2, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 3, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 4, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 5, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 6, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 7, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 8, "DownloadedImage": ""},
		{"download_link": "", "data_slot": 9, "DownloadedImage": ""},
	}
}

func defaultChallengeDamageSettings() gin.H {
	return gin.H{
		"bodywork":      100,
		"brakes_FL":     100,
		"brakes_FR":     100,
		"brakes_RL":     100,
		"brakes_RR":     100,
		"engine":        100,
		"gearbox":       100,
		"steering_FL":   100,
		"steering_FR":   100,
		"suspension_FL": 100,
		"suspension_FR": 100,
		"suspension_RL": 100,
		"suspension_RR": 100,
		"turbo":         100,
		"tyres_FL":      100,
		"tyres_FR":      100,
		"tyres_RL":      100,
		"tyres_RR":      100,
	}
}
