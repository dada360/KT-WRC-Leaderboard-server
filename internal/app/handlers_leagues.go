package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *server) handleGetSeasonInfos(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	startAt, _ := currentSeasonWindowUTC()
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"season_id":         15,
		"current_period_id": 11,
		"nb_total_periods":  11,
		"season_date_start": formatUTC(startAt),
		"nb_days_in_period": 4,
		"nb_days_in_qualif": 4,
	}})
}

func (s *server) handleGetGlobalInformations(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	startAt, endAt := currentSeasonWindowUTC()
	startAtText := formatUTC(startAt)
	endAtText := formatUTC(endAt)
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"min_daily_points":        10,
		"max_daily_points":        250,
		"min_weekly_points":       100,
		"max_weekly_points":       5000,
		"solo_current_group_size": 999,
		"solo_base_group_size":    999,
		"team_current_group_size": 64,
		"team_base_group_size":    64,
		"nb_players_to_move":      320,
		"nb_teams_to_move":        0,
		"end_solo_daily_date":     endAtText,
		"end_team_daily_date":     endAtText,
		"end_solo_weekly_date":    endAtText,
		"end_team_weekly_date":    endAtText,
		"start_solo_daily_date":   startAtText,
		"start_team_daily_date":   startAtText,
		"start_solo_weekly_date":  startAtText,
		"start_team_weekly_date":  startAtText,
		"hours_between_events":    1,
	}})
}

func (s *server) handleGetGroupsIDsByLevel(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getGroupsIDsByLevelRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	if !s.requireToken(tokenOnlyRequest{Token: input.Token}, c) {
		return
	}
	if input.IsTeamLeagueType {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
			"levels": buildTeamLeagueLevels(),
		}})
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"levels": buildSoloLeagueLevels(),
	}})
}

func (s *server) handleGetHistoricalRewards(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"periods_histories": []gin.H{
			{
				"periods_history": []gin.H{
					{
						"rank_in_group":   -1,
						"season_id":       1,
						"group_id":        -1,
						"level_id":        -1,
						"league_id":       -1,
						"reclassing_date": "2000-01-01T00:00:00Z",
						"score":           -1,
					},
				},
			},
		},
	}})
}

func (s *server) handleGetLastPeriodsPlayerHistory(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"periods_histories": []gin.H{
			{
				"periods_history": []gin.H{
					{
						"rank_in_group":   -1,
						"season_id":       1,
						"group_id":        -1,
						"level_id":        -1,
						"league_id":       -1,
						"reclassing_date": "2000-01-01T00:00:00Z",
						"score":           -1,
					},
				},
			},
		},
	}})
}

func (s *server) handleGetPlayersHallOfFame(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"players": []gin.H{
			{
				"player_ids": gin.H{
					"user_id":          "455339c8-5f26-4fbc-8f49-38a69428a346",
					"nickname":         "DemoPlayer",
					"platform":         "Steam",
					"platform_user_id": "76561190000000000",
					"generic_id":       1,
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
				"title_id":                     0,
				"xp_value":                     0,
				"current_league_solo_group":    -1,
				"current_league_solo_league":   -1,
				"current_league_solo_division": -1,
			},
		},
	}})
}

func (s *server) handleGetPeriodInformations(c *gin.Context) {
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
	if !s.requireToken(input, c) {
		return
	}
	c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "Ok", Date: nowUnix(), Data: gin.H{
		"day_infos": []gin.H{
			{
				"day_id":         0,
				"position":       1,
				"dailies_scores": 100,
				"weekly_scores":  100,
			},
		},
	}})
}
