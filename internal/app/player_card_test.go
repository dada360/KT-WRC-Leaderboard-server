package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGetAnotherPlayerDriverCardReturnsTargetPlayer(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	viewerToken, _ := loginTestUser(t, router, "tester_card_viewer", "76561198000000701", "player-key-card-viewer")
	targetToken, targetID := loginTestUser(t, router, "tester_card_target", "76561198000000702", "player-key-card-target")
	_ = targetToken

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getAnotherPlayerDriverCard", encodeJWT(t, map[string]interface{}{
		"version":               "v1",
		"flags":                 0,
		"avatar_id":             -1,
		"background_id":         125,
		"title_id":              48,
		"xp_value":              121620,
		"current_player_status": 2,
		"current_team_uid":      "",
		"player_uid":            targetID,
		"token":                 viewerToken,
		"localisation":          "CH_S",
	}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getAnotherPlayerDriverCard status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var resp struct {
		Data struct {
			Player struct {
				PlayerDC struct {
					PlayerIDs struct {
						UserID   string `json:"user_id"`
						Nickname string `json:"nickname"`
					} `json:"player_ids"`
					PlayerTeamDC struct {
						TeamSmallDC struct {
							UID string `json:"uid"`
						} `json:"team_small_dc"`
						PlayerStatus int `json:"player_status"`
					} `json:"player_team_dc"`
					BackgroundID int `json:"background_id"`
					XPValue      int `json:"xp_value"`
				} `json:"player_dc"`
				StatusCode int `json:"status_code"`
			} `json:"player"`
			OtherPlayerDC struct {
				PlayerIDs struct {
					UserID         string      `json:"user_id"`
					Nickname       string      `json:"nickname"`
					Platform       string      `json:"platform"`
					PlatformUserID string      `json:"platform_user_id"`
					GenericID      interface{} `json:"generic_id"`
				} `json:"player_ids"`
				PlayerTeamDC struct {
					TeamSmallDC struct {
						UID string `json:"uid"`
					} `json:"team_small_dc"`
					PlayerStatus int `json:"player_status"`
				} `json:"player_team_dc"`
			} `json:"other_player_dc"`
			SocialErrorCode int `json:"social_error_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse driver card response failed: %v body=%s", err, recorder.Body.String())
	}
	if resp.Data.Player.PlayerDC.PlayerIDs.Nickname != "tester_card_viewer" ||
		resp.Data.Player.PlayerDC.BackgroundID != 125 ||
		resp.Data.Player.PlayerDC.XPValue != 121620 {
		t.Fatalf("unexpected current player card: %+v", resp.Data.Player)
	}
	if resp.Data.OtherPlayerDC.PlayerIDs.UserID != targetID ||
		resp.Data.OtherPlayerDC.PlayerIDs.Nickname != "tester_card_target" ||
		resp.Data.OtherPlayerDC.PlayerIDs.Platform != "Steam" ||
		resp.Data.OtherPlayerDC.PlayerIDs.PlatformUserID != "76561198000000702" {
		t.Fatalf("unexpected other player card: %+v", resp.Data.OtherPlayerDC)
	}
	if resp.Data.SocialErrorCode != 0 {
		t.Fatalf("social_error_code=%d want 0", resp.Data.SocialErrorCode)
	}
	if resp.Data.Player.PlayerDC.PlayerTeamDC.PlayerStatus != 2 ||
		resp.Data.Player.PlayerDC.PlayerTeamDC.TeamSmallDC.UID != "" {
		t.Fatalf("current player team state invalid: %+v", resp.Data.Player.PlayerDC.PlayerTeamDC)
	}
	if resp.Data.OtherPlayerDC.PlayerTeamDC.PlayerStatus != 2 ||
		resp.Data.OtherPlayerDC.PlayerTeamDC.TeamSmallDC.UID != "" {
		t.Fatalf("other player team state invalid: %+v", resp.Data.OtherPlayerDC.PlayerTeamDC)
	}

	unknown := performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getAnotherPlayerDriverCard", encodeJWT(t, map[string]interface{}{
		"version":    "v1",
		"flags":      0,
		"player_uid": "unknown-player",
		"token":      viewerToken,
	}), "text/plain", "127.0.0.1:12345")
	if unknown.Code != http.StatusOK {
		t.Fatalf("unknown player status=%d body=%s", unknown.Code, unknown.Body.String())
	}
	var unknownResp struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(unknown.Body.Bytes(), &unknownResp); err != nil {
		t.Fatalf("parse unknown response failed: %v", err)
	}
	if _, ok := unknownResp.Data["player"].(map[string]interface{}); !ok {
		t.Fatalf("unknown response missing player: %s", unknown.Body.String())
	}
	if _, ok := unknownResp.Data["other_player_dc"].(map[string]interface{}); !ok {
		t.Fatalf("unknown response missing other_player_dc: %s", unknown.Body.String())
	}
	if code, ok := unknownResp.Data["social_error_code"].(float64); !ok || code != 0 {
		t.Fatalf("unknown response social_error_code invalid: %s", unknown.Body.String())
	}
}
