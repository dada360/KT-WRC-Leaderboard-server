package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func assertResponseDateNearNow(t *testing.T, body string) {
	t.Helper()
	var resp struct {
		Date int64 `json:"date"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("parse response date failed: %v body=%s", err, body)
	}
	now := time.Now().Unix()
	if resp.Date < now-5 || resp.Date > now+5 {
		t.Fatalf("expected response date near now, got %d now=%d body=%s", resp.Date, now, body)
	}
}

func TestLoginAndRankingFlow(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	token, _ := loginTestUser(t, router, "tester_one", "76561198000000001", "player-key-1")

	body := encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "131673", "token": token, "filter_data_0": 0})
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", body, "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreIsBetter status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"is_better":true`) {
		t.Fatalf("scoreIsBetter body=%s", recorder.Body.String())
	}

	body = encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "token": token, "mode": 0, "only_in_platform_family": false})
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", body, "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreGet status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"score_count":1`) || !strings.Contains(recorder.Body.String(), `"top_score":"131673"`) {
		t.Fatalf("scoreGet body=%s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"nickname":"tester_one"`) {
		t.Fatalf("scoreGet should contain inserted ranking row, body=%s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"download_prefix":"https://127.0.0.1/wrc11/prod/attachments/rallymxshk_wrc/"`) ||
		!strings.Contains(recorder.Body.String(), `"download_token":"1145141919810"`) ||
		!strings.Contains(recorder.Body.String(), `"attachment":false`) {
		t.Fatalf("scoreGet should contain attachment download fields and attachment=false, body=%s", recorder.Body.String())
	}
}

func TestScoreIsBetterRejectsWorseScore(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_two", "76561198000000002", "player-key-2")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "131673", "token": token, "filter_data_0": 0}), "text/plain", "127.0.0.1:12345")
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "231673", "token": token, "filter_data_0": 0}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreIsBetter status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"is_better":false`) {
		t.Fatalf("scoreIsBetter worse score body=%s", recorder.Body.String())
	}
}

func TestScoreGetModeOne(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token1, _ := loginTestUser(t, router, "tester_three", "76561198000000003", "player-key-3")
	token2, userID2 := loginTestUser(t, router, "tester_four", "76561198000000004", "player-key-4")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "131673", "token": token1, "filter_data_0": 0}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "131674", "token": token2, "filter_data_0": 0}), "text/plain", "127.0.0.1:12345")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": -1, "limit": 10, "token": token2, "mode": 1, "only_in_platform_family": false}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreGet mode1 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), fmt.Sprintf(`"user_id":"%s"`, userID2)) ||
		!strings.Contains(recorder.Body.String(), `"nickname":"tester_four"`) ||
		!strings.Contains(recorder.Body.String(), `"score":"131674"`) {
		t.Fatalf("scoreGet mode1 body=%s", recorder.Body.String())
	}
}

func TestScoreGetModeTwoReturnsEmptyRows(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_five", "76561198000000005", "player-key-5")
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "token": token, "mode": 2, "only_in_platform_family": false}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreGet mode2 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"rows":[]`) {
		t.Fatalf("scoreGet mode2 body=%s", recorder.Body.String())
	}
}

func TestFixedCompatEndpoints(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_six", "76561198000000006", "player-key-6")
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/multiplayer/connect", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK ||
		!strings.Contains(recorder.Body.String(), `"status":7`) ||
		!strings.Contains(recorder.Body.String(), `"status_text":"No multiplayer sever found"`) ||
		!strings.Contains(recorder.Body.String(), `"msg":"No multiplayer server available"`) {
		t.Fatalf("multiplayer connect body=%s", recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scorePost", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"old_rank":1145`) || !strings.Contains(recorder.Body.String(), `"new_rank":810`) {
		t.Fatalf("scorePost body=%s", recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/users/getUsersNickname", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"nicknames":[]`) {
		t.Fatalf("getUsersNickname body=%s", recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getAnotherPlayerDriverCard", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "player_uid": "1", "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"player_dc":{`) || !strings.Contains(recorder.Body.String(), `"other_player_dc":{`) || !strings.Contains(recorder.Body.String(), `"social_error_code":0`) {
		t.Fatalf("driver card body=%s", recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/users/updatePlayerCustomization", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("updatePlayerCustomization body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/teams/getPlayersTeamName", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token, "players": []string{"1", "2", "3"}}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("team names status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"teams_names":["","",""]`) {
		t.Fatalf("team names body=%s", recorder.Body.String())
	}

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getHistoricalRewards", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("historical rewards status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"periods_histories"`) ||
		!strings.Contains(recorder.Body.String(), `"rank_in_group":-1`) ||
		!strings.Contains(recorder.Body.String(), `"season_id":1`) ||
		!strings.Contains(recorder.Body.String(), `"group_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"level_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"league_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"reclassing_date":"2000-01-01T00:00:00Z"`) ||
		!strings.Contains(recorder.Body.String(), `"score":-1`) {
		t.Fatalf("historical rewards body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getLastPeriodsPlayerHistory", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("last periods player history status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"periods_histories"`) ||
		!strings.Contains(recorder.Body.String(), `"rank_in_group":-1`) ||
		!strings.Contains(recorder.Body.String(), `"season_id":1`) ||
		!strings.Contains(recorder.Body.String(), `"group_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"level_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"league_id":-1`) ||
		!strings.Contains(recorder.Body.String(), `"reclassing_date":"2000-01-01T00:00:00Z"`) ||
		!strings.Contains(recorder.Body.String(), `"score":-1`) {
		t.Fatalf("last periods player history body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getPlayersHallOfFame", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("players hall of fame status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"players"`) ||
		!strings.Contains(recorder.Body.String(), `"user_id":"455339c8-5f26-4fbc-8f49-38a69428a346"`) ||
		!strings.Contains(recorder.Body.String(), `"nickname":"DemoPlayer"`) ||
		!strings.Contains(recorder.Body.String(), `"platform":"Steam"`) ||
		!strings.Contains(recorder.Body.String(), `"platform_user_id":"76561190000000000"`) ||
		!strings.Contains(recorder.Body.String(), `"generic_id":1`) ||
		!strings.Contains(recorder.Body.String(), `"player_status":2`) ||
		!strings.Contains(recorder.Body.String(), `"current_league_solo_group":-1`) {
		t.Fatalf("players hall of fame body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getPeriodInformations", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("period informations status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"day_infos"`) ||
		!strings.Contains(recorder.Body.String(), `"day_id":0`) ||
		!strings.Contains(recorder.Body.String(), `"position":1`) ||
		!strings.Contains(recorder.Body.String(), `"dailies_scores":100`) ||
		!strings.Contains(recorder.Body.String(), `"weekly_scores":100`) {
		t.Fatalf("period informations body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/GetTriesSpecialsScores", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "event_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("tries specials scores status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"tries"`) ||
		!strings.Contains(recorder.Body.String(), `"tries":[{"specials":[]}]`) {
		t.Fatalf("tries specials scores body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

// expectVersionedAssetURL 校验素材下载 URL：前缀 + ?download_token=...&v=<unix 秒>。
// v 是 updated_at，断言它存在且是数字即可，不钉具体时间戳。
func expectVersionedAssetURL(got, wantPrefix string) bool {
	rest, ok := strings.CutPrefix(got, wantPrefix+"&v=")
	if !ok {
		return false
	}
	_, err := strconv.ParseInt(rest, 10, 64)
	return err == nil
}

// expectPlainAssetURL 校验不带 token 的素材 URL（贴纸），同样只认 ?v= 数字后缀。
func expectPlainAssetURL(got, wantPrefix string) bool {
	rest, ok := strings.CutPrefix(got, wantPrefix+"?v=")
	if !ok {
		return false
	}
	_, err := strconv.ParseInt(rest, 10, 64)
	return err == nil
}

func TestUploadLiveryStoresMetadataFilesAndDownloadEndpoints(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_7"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_7"))
	})
	token, userID := loginTestUser(t, router, "tester_livery_upload", "76561198000000210", "player-key-livery-upload")

	dataBytes := []byte("livery-data")
	thumbnailBytes := []byte("png-data")
	textureBytes := []byte("texture-data")
	body := encodeJWT(t, map[string]interface{}{
		"version":                "v1",
		"flags":                  0,
		"livery_index":           0,
		"livery_shape":           7,
		"livery_name":            "Test Upload Livery",
		"sticker_dlc":            false,
		"encoded_data":           base64.StdEncoding.EncodeToString(dataBytes),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString(thumbnailBytes),
		"parts_count":            3,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString(textureBytes),
		"catalog_version":        1,
		"game_version":           "test",
		"token":                  token,
		"localisation":           "CH_S",
	})

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", body, "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("uploadLivery status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var resp struct {
		Msg  string `json:"msg"`
		Data struct {
			Success     bool   `json:"success"`
			ErrorCode   int    `json:"error_code"`
			ID          int64  `json:"id"`
			UID         string `json:"uid"`
			ContentType int    `json:"content_type"`
			Cancelled   bool   `json:"cancelled"`
			Livery      struct {
				ID            int64  `json:"id"`
				Shape         int    `json:"shape"`
				Name          string `json:"name"`
				Index         int    `json:"index"`
				Obtained      bool   `json:"obtained"`
				PartsCount    int    `json:"parts_count"`
				DownloadInfos struct {
					DownloadToken       string `json:"download_token"`
					DownloadPathData    string `json:"download_path_data"`
					DownloadPathThumb   string `json:"download_path_thumbnail"`
					DownloadPathTexture string `json:"download_path_texture"`
				} `json:"download_infos"`
				IsObtained bool    `json:"is_obtained"`
				IsOwn      bool    `json:"is_own"`
				IsShared   bool    `json:"is_shared"`
				PlayerIDs  []int64 `json:"player_ids"`
			} `json:"livery"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse uploadLivery response failed: %v body=%s", err, recorder.Body.String())
	}
	if resp.Msg != "" || !resp.Data.Success || resp.Data.ErrorCode != 0 || resp.Data.ContentType != 0 || resp.Data.Cancelled || resp.Data.ID <= 0 || resp.Data.UID == "" {
		t.Fatalf("unexpected uploadLivery data: %+v body=%s", resp.Data, recorder.Body.String())
	}
	if resp.Data.Livery.ID != resp.Data.ID || resp.Data.Livery.Shape != 7 || resp.Data.Livery.Name != "Test Upload Livery" || resp.Data.Livery.Index != 0 || !resp.Data.Livery.Obtained || resp.Data.Livery.PartsCount != 3 || !resp.Data.Livery.IsObtained || !resp.Data.Livery.IsOwn || !resp.Data.Livery.IsShared {
		t.Fatalf("unexpected livery payload: %+v body=%s", resp.Data.Livery, recorder.Body.String())
	}
	parsedUserID, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}
	if len(resp.Data.Livery.PlayerIDs) != 1 || resp.Data.Livery.PlayerIDs[0] != parsedUserID {
		t.Fatalf("unexpected player ids: %+v", resp.Data.Livery.PlayerIDs)
	}
	expectedBase := "https://127.0.0.1/LiveryEditor/liveries/" + resp.Data.UID
	expectedToken := resp.Data.Livery.DownloadInfos.DownloadToken
	expectedQuery := "?download_token=" + expectedToken
	if expectedToken != "token_livery_"+resp.Data.UID ||
		!expectVersionedAssetURL(resp.Data.Livery.DownloadInfos.DownloadPathData, expectedBase+"/data"+expectedQuery) ||
		!expectVersionedAssetURL(resp.Data.Livery.DownloadInfos.DownloadPathThumb, expectedBase+"/thumbnail.png"+expectedQuery) ||
		!expectVersionedAssetURL(resp.Data.Livery.DownloadInfos.DownloadPathTexture, expectedBase+"/texture"+expectedQuery) {
		t.Fatalf("unexpected download infos: %+v", resp.Data.Livery.DownloadInfos)
	}

	var dbOwnerID int64
	var dbShape, dbIndex, dbParts int
	var dbName, dataPath, thumbnailPath, texturePath string
	err = srv.db.QueryRow(`
SELECT owner_user_id, shape, name, livery_index, parts_count, data_path, thumbnail_path, texture_path
FROM liveries WHERE uid = ?
`, resp.Data.UID).Scan(&dbOwnerID, &dbShape, &dbName, &dbIndex, &dbParts, &dataPath, &thumbnailPath, &texturePath)
	if err != nil {
		t.Fatalf("query uploaded livery failed: %v", err)
	}
	if dbOwnerID != parsedUserID || dbShape != 7 || dbName != "Test Upload Livery" || dbIndex != 0 || dbParts != 3 {
		t.Fatalf("unexpected db livery row owner=%d shape=%d name=%q index=%d parts=%d", dbOwnerID, dbShape, dbName, dbIndex, dbParts)
	}

	for _, tc := range []struct {
		path string
		want []byte
	}{
		{path: dataPath, want: dataBytes},
		{path: thumbnailPath, want: thumbnailBytes},
		{path: texturePath, want: textureBytes},
	} {
		content, err := os.ReadFile(filepath.FromSlash(tc.path))
		if err != nil {
			t.Fatalf("read uploaded file %s failed: %v", tc.path, err)
		}
		if string(content) != string(tc.want) {
			t.Fatalf("unexpected uploaded file %s content: %q", tc.path, string(content))
		}
	}

	for _, tc := range []struct {
		path        string
		want        []byte
		contentType string
	}{
		{path: "/liveries/" + resp.Data.UID + "/data", want: dataBytes, contentType: "application/octet-stream"},
		{path: "/liveries/" + resp.Data.UID + "/thumbnail.png", want: thumbnailBytes, contentType: "image/png"},
		{path: "/liveries/" + resp.Data.UID + "/texture", want: textureBytes, contentType: "application/octet-stream"},
	} {
		unauthorized := performBodyRequest(router, http.MethodGet, tc.path, "", "", "127.0.0.1:12345")
		if unauthorized.Code != http.StatusForbidden {
			t.Fatalf("download %s without token status=%d body=%s", tc.path, unauthorized.Code, unauthorized.Body.String())
		}
		wrongToken := performBodyRequest(router, http.MethodGet, tc.path+"?download_token=wrong", "", "", "127.0.0.1:12345")
		if wrongToken.Code != http.StatusForbidden {
			t.Fatalf("download %s with wrong token status=%d body=%s", tc.path, wrongToken.Code, wrongToken.Body.String())
		}
		download := performBodyRequest(router, http.MethodGet, tc.path+expectedQuery, "", "", "127.0.0.1:12345")
		if download.Code != http.StatusOK {
			t.Fatalf("download %s status=%d body=%s", tc.path, download.Code, download.Body.String())
		}
		if got := download.Header().Get("Content-Type"); !strings.HasPrefix(got, tc.contentType) {
			t.Fatalf("download %s content type=%q", tc.path, got)
		}
		if string(download.Body.Bytes()) != string(tc.want) {
			t.Fatalf("download %s body=%q", tc.path, download.Body.String())
		}
	}
	aliasQuery := performBodyRequest(router, http.MethodGet, "/liveries/"+resp.Data.UID+"/data?token="+expectedToken, "", "", "127.0.0.1:12345")
	if aliasQuery.Code != http.StatusOK {
		t.Fatalf("download with token alias status=%d body=%s", aliasQuery.Code, aliasQuery.Body.String())
	}
	// 返回给客户端的 download_path_* 带 LiveryEditor/ 前缀（客户端 LAN 同步依赖该子串），
	// 对应路径必须能直接下载。
	for _, tc := range []struct {
		path string
		want []byte
	}{
		{path: "/LiveryEditor/liveries/" + resp.Data.UID + "/data", want: dataBytes},
		{path: "/LiveryEditor/liveries/" + resp.Data.UID + "/thumbnail.png", want: thumbnailBytes},
		{path: "/LiveryEditor/liveries/" + resp.Data.UID + "/texture", want: textureBytes},
	} {
		noToken := performBodyRequest(router, http.MethodGet, tc.path, "", "", "127.0.0.1:12345")
		if noToken.Code != http.StatusForbidden {
			t.Fatalf("download %s without token status=%d body=%s", tc.path, noToken.Code, noToken.Body.String())
		}
		download := performBodyRequest(router, http.MethodGet, tc.path+expectedQuery, "", "", "127.0.0.1:12345")
		if download.Code != http.StatusOK || string(download.Body.Bytes()) != string(tc.want) {
			t.Fatalf("download %s status=%d body=%q", tc.path, download.Code, download.Body.String())
		}
	}

	duplicate := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", body, "text/plain", "127.0.0.1:12345")
	if duplicate.Code != http.StatusOK {
		t.Fatalf("duplicate uploadLivery status=%d body=%s", duplicate.Code, duplicate.Body.String())
	}
	if !strings.Contains(duplicate.Body.String(), `"success":false`) || !strings.Contains(duplicate.Body.String(), `"cancelled":true`) || !strings.Contains(duplicate.Body.String(), `"error_reason":"livery slot already used"`) {
		t.Fatalf("expected duplicate upload to return compat failure, body=%s", duplicate.Body.String())
	}
}

func TestGetLiveriesReturnsUploadedRecords(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_8"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_8"))
	})
	token, userID := loginTestUser(t, router, "tester_livery_catalog", "76561198000000211", "player-key-livery-catalog")

	uploadBody := encodeJWT(t, map[string]interface{}{
		"version":                "v1",
		"flags":                  0,
		"livery_index":           2,
		"livery_shape":           8,
		"livery_name":            "Catalog Livery",
		"sticker_dlc":            true,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("catalog-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("catalog-thumb")),
		"parts_count":            4,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("catalog-texture")),
		"catalog_version":        1,
		"game_version":           "test",
		"token":                  token,
		"localisation":           "CH_S",
	})
	upload := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", uploadBody, "text/plain", "127.0.0.1:12345")
	if upload.Code != http.StatusOK {
		t.Fatalf("uploadLivery status=%d body=%s", upload.Code, upload.Body.String())
	}
	var uploadResp struct {
		Data struct {
			ID  int64  `json:"id"`
			UID string `json:"uid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("parse upload response failed: %v body=%s", err, upload.Body.String())
	}

	catalog := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/getLiveries", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token, "catalog_version": 1, "game_version": "test", "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if catalog.Code != http.StatusOK {
		t.Fatalf("getLiveries status=%d body=%s", catalog.Code, catalog.Body.String())
	}
	var catalogResp struct {
		Data struct {
			Liveries []liveryItem `json:"liveries"`
			Stickers []liveryItem `json:"stickers"`
			Total    int          `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(catalog.Body.Bytes(), &catalogResp); err != nil {
		t.Fatalf("parse getLiveries response failed: %v body=%s", err, catalog.Body.String())
	}
	if catalogResp.Data.Total != 1 || len(catalogResp.Data.Liveries) != 1 || len(catalogResp.Data.Stickers) != 0 {
		t.Fatalf("unexpected catalog counts: %+v body=%s", catalogResp.Data, catalog.Body.String())
	}
	item := catalogResp.Data.Liveries[0]
	if item.ID != uploadResp.Data.ID || item.Shape != 8 || !item.StickerDLC || item.Name != "Catalog Livery" || item.Index != 2 || item.PartsCount != 4 || !item.Obtained || !item.IsObtained || !item.IsOwn || !item.IsShared {
		t.Fatalf("unexpected catalog livery: %+v", item)
	}
	parsedUserID, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}
	if len(item.PlayerIDs) != 1 || item.PlayerIDs[0] != parsedUserID {
		t.Fatalf("unexpected catalog player ids: %+v", item.PlayerIDs)
	}
	expectedBase := "https://127.0.0.1/LiveryEditor/liveries/" + uploadResp.Data.UID
	expectedQuery := "?download_token=token_livery_" + uploadResp.Data.UID
	if item.DownloadInfos.DownloadToken != "token_livery_"+uploadResp.Data.UID || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathData, expectedBase+"/data"+expectedQuery) || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathThumb, expectedBase+"/thumbnail.png"+expectedQuery) || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathTexture, expectedBase+"/texture"+expectedQuery) {
		t.Fatalf("unexpected catalog download infos: %+v", item.DownloadInfos)
	}
}

func TestObtainLiveryUpdatesCatalogState(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_9"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_9"))
	})
	ownerToken, _ := loginTestUser(t, router, "tester_livery_owner", "76561198000000212", "player-key-livery-owner")
	viewerToken, _ := loginTestUser(t, router, "tester_livery_viewer", "76561198000000213", "player-key-livery-viewer")

	uploadBody := encodeJWT(t, map[string]interface{}{
		"version":                "v1",
		"flags":                  0,
		"livery_index":           3,
		"livery_shape":           9,
		"livery_name":            "Obtain Livery",
		"sticker_dlc":            false,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("obtain-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("obtain-thumb")),
		"parts_count":            5,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("obtain-texture")),
		"catalog_version":        1,
		"game_version":           "test",
		"token":                  ownerToken,
		"localisation":           "CH_S",
	})
	upload := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", uploadBody, "text/plain", "127.0.0.1:12345")
	if upload.Code != http.StatusOK {
		t.Fatalf("uploadLivery status=%d body=%s", upload.Code, upload.Body.String())
	}
	var uploadResp struct {
		Data struct {
			ID  int64  `json:"id"`
			UID string `json:"uid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("parse upload response failed: %v body=%s", err, upload.Body.String())
	}

	viewerCatalog := func() liveryItem {
		recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/getLiveries", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": viewerToken, "catalog_version": 1, "game_version": "test", "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
		if recorder.Code != http.StatusOK {
			t.Fatalf("getLiveries status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var resp struct {
			Data struct {
				Liveries []liveryItem `json:"liveries"`
			} `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
			t.Fatalf("parse getLiveries response failed: %v body=%s", err, recorder.Body.String())
		}
		if len(resp.Data.Liveries) != 1 {
			t.Fatalf("expected one livery, got %d body=%s", len(resp.Data.Liveries), recorder.Body.String())
		}
		return resp.Data.Liveries[0]
	}

	item := viewerCatalog()
	if item.ID != uploadResp.Data.ID || item.IsOwn || item.IsObtained || item.Obtained || item.ObtainCount != 0 {
		t.Fatalf("unexpected viewer catalog before obtain: %+v", item)
	}

	obtain := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/obtain", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "id": uploadResp.Data.ID, "obtain": true, "catalog_version": 1, "game_version": "test", "token": viewerToken, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if obtain.Code != http.StatusOK || !strings.Contains(obtain.Body.String(), `"success":true`) || !strings.Contains(obtain.Body.String(), `"cancelled":false`) || !strings.Contains(obtain.Body.String(), `"uid":"`+uploadResp.Data.UID+`"`) {
		t.Fatalf("obtain body=%s status=%d", obtain.Body.String(), obtain.Code)
	}
	item = viewerCatalog()
	if !item.IsObtained || !item.Obtained || item.ObtainCount != 1 || item.IsOwn {
		t.Fatalf("unexpected viewer catalog after obtain: %+v", item)
	}

	cancel := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/obtain", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "id": uploadResp.Data.ID, "obtain": false, "catalog_version": 1, "game_version": "test", "token": viewerToken, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if cancel.Code != http.StatusOK || !strings.Contains(cancel.Body.String(), `"success":true`) || !strings.Contains(cancel.Body.String(), `"cancelled":true`) {
		t.Fatalf("cancel obtain body=%s status=%d", cancel.Body.String(), cancel.Code)
	}
	item = viewerCatalog()
	if item.IsObtained || item.Obtained || item.ObtainCount != 0 || item.IsOwn {
		t.Fatalf("unexpected viewer catalog after cancel obtain: %+v", item)
	}
}

func TestGetVitrineReturnsUploadedRecord(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_10"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_10"))
	})
	token, userID := loginTestUser(t, router, "tester_livery_vitrine", "76561198000000214", "player-key-livery-vitrine")

	uploadBody := encodeJWT(t, map[string]interface{}{
		"version":                "v1",
		"flags":                  0,
		"livery_index":           4,
		"livery_shape":           10,
		"livery_name":            "Vitrine Livery",
		"sticker_dlc":            false,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("vitrine-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("vitrine-thumb")),
		"parts_count":            6,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("vitrine-texture")),
		"catalog_version":        1,
		"game_version":           "test",
		"token":                  token,
		"localisation":           "CH_S",
	})
	upload := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", uploadBody, "text/plain", "127.0.0.1:12345")
	if upload.Code != http.StatusOK {
		t.Fatalf("uploadLivery status=%d body=%s", upload.Code, upload.Body.String())
	}
	var uploadResp struct {
		Data struct {
			ID  int64  `json:"id"`
			UID string `json:"uid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("parse upload response failed: %v body=%s", err, upload.Body.String())
	}

	vitrine := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/getVitrine", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "id": uploadResp.Data.ID, "catalog_version": 1, "game_version": "test", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if vitrine.Code != http.StatusOK {
		t.Fatalf("getVitrine status=%d body=%s", vitrine.Code, vitrine.Body.String())
	}
	var resp struct {
		Data struct {
			Success   bool       `json:"success"`
			ErrorCode int        `json:"error_code"`
			Livery    liveryItem `json:"livery"`
		} `json:"data"`
	}
	if err := json.Unmarshal(vitrine.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse getVitrine response failed: %v body=%s", err, vitrine.Body.String())
	}
	item := resp.Data.Livery
	if !resp.Data.Success || resp.Data.ErrorCode != 0 || item.ID != uploadResp.Data.ID || item.Shape != 10 || item.Name != "Vitrine Livery" || item.Index != 4 || item.PartsCount != 6 || !item.IsOwn || !item.IsObtained || !item.Obtained || !item.IsShared {
		t.Fatalf("unexpected getVitrine payload: %+v body=%s", resp.Data, vitrine.Body.String())
	}
	parsedUserID, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}
	if len(item.PlayerIDs) != 1 || item.PlayerIDs[0] != parsedUserID {
		t.Fatalf("unexpected getVitrine player ids: %+v", item.PlayerIDs)
	}
	expectedBase := "https://127.0.0.1/LiveryEditor/liveries/" + uploadResp.Data.UID
	expectedQuery := "?download_token=token_livery_" + uploadResp.Data.UID
	if item.DownloadInfos.DownloadToken != "token_livery_"+uploadResp.Data.UID || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathData, expectedBase+"/data"+expectedQuery) || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathThumb, expectedBase+"/thumbnail.png"+expectedQuery) || !expectVersionedAssetURL(item.DownloadInfos.DownloadPathTexture, expectedBase+"/texture"+expectedQuery) {
		t.Fatalf("unexpected getVitrine download infos: %+v", item.DownloadInfos)
	}
}

func TestLiveryDownloadPathsUseRequestHostWithoutDefaultPort(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_11"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_11"))
	})
	token, _ := loginTestUser(t, router, "tester_livery_host", "76561198000000215", "player-key-livery-host")

	uploadBody := encodeJWT(t, map[string]interface{}{
		"version":                "v1",
		"flags":                  0,
		"livery_index":           5,
		"livery_shape":           11,
		"livery_name":            "Host Livery",
		"sticker_dlc":            false,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("host-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("host-thumb")),
		"parts_count":            7,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("host-texture")),
		"catalog_version":        1,
		"game_version":           "test",
		"token":                  token,
		"localisation":           "CH_S",
	})
	upload := performBodyRequestWithHost(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", uploadBody, "text/plain", "127.0.0.1:12345", "127.0.0.3:443")
	if upload.Code != http.StatusOK {
		t.Fatalf("uploadLivery status=%d body=%s", upload.Code, upload.Body.String())
	}
	var uploadResp struct {
		Data struct {
			UID    string `json:"uid"`
			Livery struct {
				DownloadInfos struct {
					DownloadPathData    string `json:"download_path_data"`
					DownloadPathThumb   string `json:"download_path_thumbnail"`
					DownloadPathTexture string `json:"download_path_texture"`
				} `json:"download_infos"`
			} `json:"livery"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("parse upload response failed: %v body=%s", err, upload.Body.String())
	}
	expectedBase := "https://127.0.0.3/LiveryEditor/liveries/" + uploadResp.Data.UID
	expectedQuery := "?download_token=token_livery_" + uploadResp.Data.UID
	if !expectVersionedAssetURL(uploadResp.Data.Livery.DownloadInfos.DownloadPathData, expectedBase+"/data"+expectedQuery) || !expectVersionedAssetURL(uploadResp.Data.Livery.DownloadInfos.DownloadPathThumb, expectedBase+"/thumbnail.png"+expectedQuery) || !expectVersionedAssetURL(uploadResp.Data.Livery.DownloadInfos.DownloadPathTexture, expectedBase+"/texture"+expectedQuery) {
		t.Fatalf("unexpected download paths for host with default port: %+v", uploadResp.Data.Livery.DownloadInfos)
	}
}

func TestGetAllChallengesReturnsTwoDailyChallenges(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_seven", "76561198000000007", "player-key-7")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/getAllChallenges", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getAllChallenges status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var resp struct {
		Data []struct {
			UID           string `json:"uid"`
			EventType     int    `json:"event_type"`
			DateStart     string `json:"date_start"`
			DateEnd       string `json:"date_end"`
			LeaderboardID string `json:"leaderboard_table_id"`
			Specials      []struct {
				Rally         string `json:"rally"`
				SS            int    `json:"ss"`
				LeaderboardID string `json:"leaderboard_table_id"`
			} `json:"specials"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse getAllChallenges response failed: %v body=%s", err, recorder.Body.String())
	}
	if len(resp.Data) != maxDailyChallengeSlots {
		t.Fatalf("expected %d daily challenges, got %d body=%s", maxDailyChallengeSlots, len(resp.Data), recorder.Body.String())
	}
	for _, challenge := range resp.Data {
		if len(challenge.Specials) != 1 {
			t.Fatalf("expected single-special daily challenge, got %d for %s", len(challenge.Specials), challenge.UID)
		}
		if challenge.EventType != 8 {
			t.Fatalf("expected daily challenge event_type 8, got %d for %s", challenge.EventType, challenge.UID)
		}
		startAt, err := time.Parse(time.RFC3339, challenge.DateStart)
		if err != nil {
			t.Fatalf("parse challenge start failed for %s: %v", challenge.UID, err)
		}
		endAt, err := time.Parse(time.RFC3339, challenge.DateEnd)
		if err != nil {
			t.Fatalf("parse challenge end failed for %s: %v", challenge.UID, err)
		}
		now := time.Now().UTC()
		if !startAt.Before(now) || !endAt.After(now) {
			t.Fatalf("expected challenge window to surround now for %s, got %s -> %s", challenge.UID, challenge.DateStart, challenge.DateEnd)
		}
		if endAt.Sub(startAt) < 95*time.Hour || endAt.Sub(startAt) > 97*time.Hour {
			t.Fatalf("expected challenge window close to 4 days for %s, got %s", challenge.UID, endAt.Sub(startAt))
		}
		if challenge.Specials[0].LeaderboardID != challenge.LeaderboardID {
			t.Fatalf("expected single-special leaderboard to match top leaderboard for %s", challenge.UID)
		}
	}
	for i := 0; i < maxDailyChallengeSlots; i++ {
		expectedUID := fmt.Sprintf("lb_%02d", i+1)
		expectedRally := fmt.Sprintf("Rally_%02d", i+1)
		if resp.Data[i].UID != expectedUID || resp.Data[i].Specials[0].Rally != expectedRally || resp.Data[i].Specials[0].SS != 0 {
			t.Fatalf("unexpected daily challenge at index %d: %+v", i, resp.Data[i])
		}
	}
}

func TestAdminDailyChallengesUpdateAffectsGetAllChallenges(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	recorder := performFormRequest(router, http.MethodPost, "/admin/daily-challenges/lb_01", "uid=lb_01&rally_id=21&ss=5&time_of_day=3&weather=1081&team=10&team_category=2", "127.0.0.1:12345")
	if recorder.Code != http.StatusSeeOther && recorder.Code != http.StatusOK {
		t.Fatalf("admin daily challenge update status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	token, _ := loginTestUser(t, router, "tester_twelve", "76561198000000012", "player-key-12")
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/getAllChallenges", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getAllChallenges after admin update status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"rally":"Rally_21"`) ||
		!strings.Contains(recorder.Body.String(), `"ss":5`) ||
		!strings.Contains(recorder.Body.String(), `"time_of_day":3`) ||
		!strings.Contains(recorder.Body.String(), `"weather":1081`) ||
		!strings.Contains(recorder.Body.String(), `"team":10`) ||
		!strings.Contains(recorder.Body.String(), `"team_category":2`) {
		t.Fatalf("getAllChallenges after admin update body=%s", recorder.Body.String())
	}
}

func TestAdminDailyChallengesUpdateResetsProgressWhenRallyOrSSChanges(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, userID := loginTestUser(t, router, "tester_daily_reset", "76561198000000170", "player-key-daily-reset")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 165942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")

	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count player states before reset failed: %v", err)
	}
	if count == 0 {
		t.Fatalf("expected player state before reset")
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count challenge scores before reset failed: %v", err)
	}
	if count == 0 {
		t.Fatalf("expected challenge scores before reset")
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_score_submissions WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count challenge submissions before reset failed: %v", err)
	}
	if count == 0 {
		t.Fatalf("expected challenge submissions before reset")
	}
	if err := os.MkdirAll(filepath.Join(srv.ghostDir, "01"), 0o755); err != nil {
		t.Fatalf("create ghost table 01 dir failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(srv.ghostDir, "02"), 0o755); err != nil {
		t.Fatalf("create ghost table 02 dir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(srv.ghostDir, "01", userID+".attach"), []byte("ghost-01"), 0o644); err != nil {
		t.Fatalf("write ghost table 01 file failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(srv.ghostDir, "02", "200.attach"), []byte("ghost-02"), 0o644); err != nil {
		t.Fatalf("write ghost table 02 file failed: %v", err)
	}

	recorder := performFormRequest(router, http.MethodPost, "/admin/daily-challenges/lb_01", "uid=lb_01&rally_id=21&ss=5&time_of_day=3&weather=1081&team=10&team_category=2", "127.0.0.1:12345")
	if recorder.Code != http.StatusSeeOther && recorder.Code != http.StatusOK {
		t.Fatalf("admin daily challenge reset update status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count player states after reset failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected player states to be reset, got %d", count)
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count challenge scores after reset failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected challenge scores to be reset, got %d", count)
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_score_submissions WHERE challenge_uid = 'lb_01'`).Scan(&count); err != nil {
		t.Fatalf("count challenge submissions after reset failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected challenge submissions to be reset, got %d", count)
	}
	if pending, ok := srv.sessions.getPendingDailyScore(token); ok {
		t.Fatalf("expected pending daily score to be cleared after reset, got %+v", pending)
	}
	if _, err := os.Stat(filepath.Join(srv.ghostDir, "01", userID+".attach")); !os.IsNotExist(err) {
		t.Fatalf("expected ghost table 01 files to be cleared, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(srv.ghostDir, "02", "200.attach")); os.IsNotExist(err) {
		t.Fatalf("expected ghost table 02 files to remain, but they were cleared, err=%v", err)
	}

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/getAllChallenges", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getAllChallenges after reset status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"nb_tries":0`) ||
		!strings.Contains(recorder.Body.String(), `"nb_tries_finished":0`) ||
		!strings.Contains(recorder.Body.String(), `"try_in_progress":false`) {
		t.Fatalf("expected reset try counters in getAllChallenges, body=%s", recorder.Body.String())
	}

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "token": token, "mode": 0, "only_in_platform_family": false}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreGet after reset status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"score_count":0`) || strings.Contains(recorder.Body.String(), fmt.Sprintf(`"user_id":"%s"`, userID)) {
		t.Fatalf("expected empty daily leaderboard after reset, body=%s", recorder.Body.String())
	}
}

func TestAdminDailyChallengesUpdateStoresFogWeatherPreset(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	recorder := performFormRequest(router, http.MethodPost, "/admin/daily-challenges/lb_01", "uid=lb_01&rally_id=4&ss=0&time_of_day=0&weather=8&team=10&team_category=2", "127.0.0.1:12345")
	if recorder.Code != http.StatusSeeOther && recorder.Code != http.StatusOK {
		t.Fatalf("admin daily challenge fog update status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = performJSONRequest(router, http.MethodGet, "/admin/daily-challenges", "", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("admin daily challenge list after fog update status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"UID":"lb_01"`) || !strings.Contains(recorder.Body.String(), `"Weather":8`) {
		t.Fatalf("expected fog weather to persist in admin list, body=%s", recorder.Body.String())
	}
}

func TestStartPlayerTryEchoesChallengeUIDAndWarmup(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_nine", "76561198000000009", "player-key-9")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"challenge_uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"remaining_tries":3`) ||
		!strings.Contains(recorder.Body.String(), `"is_warmup":false`) {
		t.Fatalf("startPlayerTry body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

func TestCanPlayerTryReturnsRemainingTries(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_can_try", "76561198000000130", "player-key-can-try")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/canPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("canPlayerTry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"challenge_uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"remaining_tries":3`) ||
		!strings.Contains(recorder.Body.String(), `"is_warmup":false`) {
		t.Fatalf("canPlayerTry body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

func TestStartPlayerTryRejectsUnknownChallenge(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_unknown_challenge", "76561198000000180", "player-key-unknown-challenge")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "missing_uid", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"status_text":"INVALID_CHALLENGE"`) {
		t.Fatalf("expected invalid challenge rejection, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestStartPlayerTryIsIdempotentWhileInProgress(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_start_repeat", "76561198000000131", "player-key-start-repeat")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"remaining_tries":3`) {
		t.Fatalf("first startPlayerTry body=%s", recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"remaining_tries":2`) {
		t.Fatalf("second startPlayerTry body=%s", recorder.Body.String())
	}

	var nbTries, nbTriesFinished, tryInProgress int
	if err := srv.db.QueryRow(`SELECT nb_tries, nb_tries_finished, try_in_progress FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01' AND user_id = '100'`).Scan(&nbTries, &nbTriesFinished, &tryInProgress); err != nil {
		t.Fatalf("query challenge player state failed: %v", err)
	}
	if nbTries != 1 || nbTriesFinished != 0 || tryInProgress != 1 {
		t.Fatalf("unexpected challenge player state: nb_tries=%d nb_tries_finished=%d try_in_progress=%d", nbTries, nbTriesFinished, tryInProgress)
	}
}

func TestStartPlayerTryRejectsWhenNoRemainingTries(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_no_remaining", "76561198000000181", "player-key-no-remaining")

	for i := 0; i < 3; i++ {
		recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
		if recorder.Code != http.StatusOK {
			t.Fatalf("startPlayerTry iteration %d status=%d body=%s", i, recorder.Code, recorder.Body.String())
		}
		endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
		if endRecorder.Code != http.StatusOK {
			t.Fatalf("endPlayerTry iteration %d status=%d body=%s", i, endRecorder.Code, endRecorder.Body.String())
		}
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"status_text":"NO_REMAINING_TRIES"`) {
		t.Fatalf("expected no remaining tries rejection, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestStartSpecialReturnsNullData(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_ten", "76561198000000010", "player-key-10")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startSpecial", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "special_idx": 0, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("startSpecial status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("startSpecial body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

func TestDailyChallengeScoreFlowUsesFinishSpecialNoticePersistence(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_daily_score", "76561198000000110", "player-key-daily-score")
	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before finishSpecialNotice status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if endRecorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry before finishSpecialNotice status=%d body=%s", endRecorder.Code, endRecorder.Body.String())
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"is_better":true`) {
		t.Fatalf("daily scoreIsBetter before submit body=%s", recorder.Body.String())
	}

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 165942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("finishSpecialNotice body=%s", recorder.Body.String())
	}

	recorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165943", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"is_better":false`) {
		t.Fatalf("daily scoreIsBetter after submit body=%s", recorder.Body.String())
	}

	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_01' AND group_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count daily_challenge_scores failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 persisted daily challenge score, got %d", count)
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_score_submissions WHERE challenge_uid = 'lb_01' AND group_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count daily_challenge_score_submissions failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 daily challenge submission log, got %d", count)
	}
	var nbTries, nbTriesFinished, tryInProgress int
	if err := srv.db.QueryRow(`SELECT nb_tries, nb_tries_finished, try_in_progress FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01' AND user_id = '100'`).Scan(&nbTries, &nbTriesFinished, &tryInProgress); err != nil {
		t.Fatalf("query challenge player state after finish failed: %v", err)
	}
	if nbTries != 1 || nbTriesFinished != 1 || tryInProgress != 0 {
		t.Fatalf("expected finishSpecialNotice after endPlayerTry to preserve finished state, got nb_tries=%d nb_tries_finished=%d try_in_progress=%d", nbTries, nbTriesFinished, tryInProgress)
	}
}

func TestGetTriesSpecialsScoresReturnsHistoricalTryScoresForToken(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_tries_scores", "76561198000000184", "player-key-tries-scores")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before GetTriesSpecialsScores status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "208721", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	finishRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 208721, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if finishRecorder.Code != http.StatusOK {
		t.Fatalf("finishSpecialNotice before GetTriesSpecialsScores status=%d body=%s", finishRecorder.Code, finishRecorder.Body.String())
	}

	startRecorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("second startPlayerTry before GetTriesSpecialsScores status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "1800000", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	finishRecorder = performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 1800000, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if finishRecorder.Code != http.StatusOK {
		t.Fatalf("second finishSpecialNotice before GetTriesSpecialsScores status=%d body=%s", finishRecorder.Code, finishRecorder.Body.String())
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/GetTriesSpecialsScores", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "event_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GetTriesSpecialsScores status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"tries":[{"specials":[{"score":208721}]},{"specials":[{"score":1800000}]}]`) {
		t.Fatalf("GetTriesSpecialsScores body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

func TestFinishSpecialNoticeRequiresStartedTry(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_finish_requires_try", "76561198000000182", "player-key-finish-requires-try")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 165942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"status_text":"TRY_NOT_STARTED"`) {
		t.Fatalf("expected try-not-started rejection, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestFinishSpecialNoticeAllowsNormalSubmitAfterEndPlayerTry(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_finish_after_end", "76561198000000185", "player-key-finish-after-end")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before end+finish status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if endRecorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry before finish status=%d body=%s", endRecorder.Code, endRecorder.Body.String())
	}
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "208721", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 208721, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("finishSpecialNotice after endPlayerTry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("finishSpecialNotice after endPlayerTry body=%s", recorder.Body.String())
	}
}

func TestFinishSpecialNoticeRejectsNormalSubmitBeforeEndPlayerTry(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_finish_before_end", "76561198000000187", "player-key-finish-before-end")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before finish-without-end status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "208721", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 208721, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"status_text":"TRY_NOT_FINISHED"`) {
		t.Fatalf("expected finishSpecialNotice before endPlayerTry to be rejected, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestFinishSpecialNoticeRejectsDNFAfterEndPlayerTry(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_dnf_after_end", "76561198000000186", "player-key-dnf-after-end")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before DNF-after-end status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if endRecorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry before DNF finish status=%d body=%s", endRecorder.Code, endRecorder.Body.String())
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 0, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": true, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"status_text":"TRY_NOT_STARTED"`) {
		t.Fatalf("expected DNF after endPlayerTry to be rejected, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestFinishSpecialNoticeDNFAutoClosesTry(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_finish_dnf", "76561198000000183", "player-key-finish-dnf")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before DNF finish status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 0, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": true, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("finishSpecialNotice DNF body=%s", recorder.Body.String())
	}

	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_01' AND user_id = '100'`).Scan(&count); err != nil {
		t.Fatalf("count daily_challenge_scores after DNF failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected no persisted daily challenge score for DNF, got %d", count)
	}

	var nbTries, nbTriesFinished, tryInProgress int
	if err := srv.db.QueryRow(`SELECT nb_tries, nb_tries_finished, try_in_progress FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01' AND user_id = '100'`).Scan(&nbTries, &nbTriesFinished, &tryInProgress); err != nil {
		t.Fatalf("query challenge player state after DNF failed: %v", err)
	}
	if nbTries != 1 || nbTriesFinished != 1 || tryInProgress != 0 {
		t.Fatalf("expected DNF finish to auto-close try, got nb_tries=%d nb_tries_finished=%d try_in_progress=%d", nbTries, nbTriesFinished, tryInProgress)
	}
}

func TestFinishSpecialNoticeTreatsScore1800000AsDNF(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_finish_dnf_score", "76561198000000193", "player-key-finish-dnf-score")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_02", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before score-1800000 DNF status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 125870, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 1800000, "challenge_uid": "lb_02", "leaderboard_table_id": "lb_02_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"data":null`) {
		t.Fatalf("finishSpecialNotice score=1800000 should be treated as DNF, status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_02' AND user_id = '100'`).Scan(&count); err != nil {
		t.Fatalf("count daily_challenge_scores after score=1800000 DNF failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected no persisted daily challenge score for score=1800000 DNF, got %d", count)
	}
}

func TestEndPlayerTryReturnsNullData(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_eleven", "76561198000000011", "player-key-11")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"challenge_uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"remaining_tries":3`) ||
		!strings.Contains(recorder.Body.String(), `"is_warmup":false`) {
		t.Fatalf("endPlayerTry body=%s", recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
}

func TestGetAllChallengesIncludesUserTryCounts(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_try_counts", "76561198000000120", "player-key-try-counts")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/getAllChallenges", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getAllChallenges try counts status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"uid":"lb_01"`) ||
		!strings.Contains(recorder.Body.String(), `"nb_tries":1`) ||
		!strings.Contains(recorder.Body.String(), `"nb_tries_finished":1`) ||
		!strings.Contains(recorder.Body.String(), `"try_in_progress":false`) {
		t.Fatalf("getAllChallenges try counts body=%s", recorder.Body.String())
	}
}

func TestSeasonTimesSurroundNow(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_eight", "76561198000000008", "player-key-8")

	seasonResp := performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getSeasonInfos", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if seasonResp.Code != http.StatusOK {
		t.Fatalf("getSeasonInfos status=%d body=%s", seasonResp.Code, seasonResp.Body.String())
	}
	var season struct {
		Data struct {
			SeasonDateStart string `json:"season_date_start"`
			NbDaysInPeriod  int    `json:"nb_days_in_period"`
			NbDaysInQualif  int    `json:"nb_days_in_qualif"`
		} `json:"data"`
	}
	if err := json.Unmarshal(seasonResp.Body.Bytes(), &season); err != nil {
		t.Fatalf("parse getSeasonInfos failed: %v body=%s", err, seasonResp.Body.String())
	}
	seasonStart, err := time.Parse(time.RFC3339, season.Data.SeasonDateStart)
	if err != nil {
		t.Fatalf("parse season_date_start failed: %v", err)
	}
	now := time.Now().UTC()
	if !seasonStart.Before(now) {
		t.Fatalf("expected season_date_start before now, got %s", season.Data.SeasonDateStart)
	}
	if season.Data.NbDaysInPeriod != 4 || season.Data.NbDaysInQualif != 4 {
		t.Fatalf("expected season lengths to match getAllChallenges 4-day window, got period=%d qualif=%d", season.Data.NbDaysInPeriod, season.Data.NbDaysInQualif)
	}

	globalResp := performBodyRequest(router, http.MethodPost, "/wrc11/prod/leagues/getGlobalInformations", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if globalResp.Code != http.StatusOK {
		t.Fatalf("getGlobalInformations status=%d body=%s", globalResp.Code, globalResp.Body.String())
	}
	var global struct {
		Data struct {
			EndSoloDailyDate    string `json:"end_solo_daily_date"`
			EndTeamDailyDate    string `json:"end_team_daily_date"`
			EndSoloWeeklyDate   string `json:"end_solo_weekly_date"`
			EndTeamWeeklyDate   string `json:"end_team_weekly_date"`
			StartSoloDailyDate  string `json:"start_solo_daily_date"`
			StartTeamDailyDate  string `json:"start_team_daily_date"`
			StartSoloWeeklyDate string `json:"start_solo_weekly_date"`
			StartTeamWeeklyDate string `json:"start_team_weekly_date"`
		} `json:"data"`
	}
	if err := json.Unmarshal(globalResp.Body.Bytes(), &global); err != nil {
		t.Fatalf("parse getGlobalInformations failed: %v body=%s", err, globalResp.Body.String())
	}
	for _, raw := range []string{
		global.Data.StartSoloDailyDate,
		global.Data.StartTeamDailyDate,
		global.Data.StartSoloWeeklyDate,
		global.Data.StartTeamWeeklyDate,
	} {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatalf("parse start time failed: %v raw=%s", err, raw)
		}
		if !value.Before(now) {
			t.Fatalf("expected start time before now, got %s", raw)
		}
	}
	for _, raw := range []string{
		global.Data.EndSoloDailyDate,
		global.Data.EndTeamDailyDate,
		global.Data.EndSoloWeeklyDate,
		global.Data.EndTeamWeeklyDate,
	} {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatalf("parse end time failed: %v raw=%s", err, raw)
		}
		if !value.After(now) {
			t.Fatalf("expected end time after now, got %s", raw)
		}
	}
}

func TestAdminWhitelistRequiresLogin(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	// 未登录时任何来源都不能访问后台白名单页。
	unauth := serveAdminRequest(router, http.MethodGet, "/admin/ip-whitelist", "", "", "application/json", "10.0.0.1:12345", nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated admin status=%d body=%s", unauth.Code, unauth.Body.String())
	}

	recorder := performFormRequest(router, http.MethodPost, "/admin/ip-whitelist", "rule_text=192.168.1.10&note=test", "10.0.0.1:12345")
	if recorder.Code != http.StatusSeeOther && recorder.Code != http.StatusOK {
		t.Fatalf("local admin create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	items, err := listWhitelistRulesForAdmin(srv.db)
	if err != nil {
		t.Fatalf("list whitelist rules failed: %v", err)
	}
	if len(items) == 0 {
		t.Fatalf("expected whitelist rule to be inserted")
	}
}

func newTestServer(t *testing.T) *server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dataDir := t.TempDir()
	db, err := initDB(filepath.Join(dataDir, "test.db"))
	if err != nil {
		t.Fatalf("init db failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	legacyWhitelist := filepath.Join(dataDir, defaultWhitelist)
	if err := os.WriteFile(legacyWhitelist, []byte("127.0.0.1\n"), 0o644); err != nil {
		t.Fatalf("write whitelist file failed: %v", err)
	}
	old, had := os.LookupEnv("IP_WHITELIST_FILE")
	if err := os.Setenv("IP_WHITELIST_FILE", legacyWhitelist); err != nil {
		t.Fatalf("set env failed: %v", err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("IP_WHITELIST_FILE", old)
		} else {
			_ = os.Unsetenv("IP_WHITELIST_FILE")
		}
	})

	store := newWhitelistStore()
	if err := store.Reload(db, nil); err != nil {
		t.Fatalf("reload whitelist failed: %v", err)
	}

	return &server{
		db:            db,
		sessions:      newSessionStore(),
		ipAccessGuard: newIPAccessGuard(),
		whitelist:     store,
		ghostDir:      filepath.Join(dataDir, defaultGhostDirName),
		dataDir:       dataDir,
		adminAuth:     newTestAdminAuth(t),
	}
}

func loginTestUser(t *testing.T, router http.Handler, nickname, platformUserID, key string) (string, string) {
	t.Helper()
	payload := map[string]interface{}{
		"version":          "v1",
		"flags":            0,
		"platform_user_id": platformUserID,
		"platform":         "Steam",
		"nickname":         nickname,
		"key":              key,
	}
	raw, _ := json.Marshal(payload)
	jwt := "aaa." + base64.RawURLEncoding.EncodeToString(raw) + ".bbb"
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/users/login", jwt, "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var resp struct {
		Data struct {
			UserID string `json:"user_id"`
			Token  string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse login response failed: %v", err)
	}
	return resp.Data.Token, resp.Data.UserID
}

func performJSONRequest(router http.Handler, method, path, body, remoteAddr string) *httptest.ResponseRecorder {
	return performBodyRequest(router, method, path, body, "application/json", remoteAddr)
}

func performFormRequest(router http.Handler, method, path, body, remoteAddr string) *httptest.ResponseRecorder {
	return performBodyRequest(router, method, path, body, "application/x-www-form-urlencoded", remoteAddr)
}

func attachTestAdminCookie(req *http.Request) {
	if strings.HasPrefix(req.URL.Path, "/admin") {
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: testAdminToken})
	}
}

func performBodyRequest(router http.Handler, method, path, body, contentType, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.Host = "127.0.0.1"
	if isAPIPath("", path) {
		req.Header.Set("User-Agent", requiredUserAgent)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	attachTestAdminCookie(req)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func performBodyRequestWithHost(router http.Handler, method, path, body, contentType, remoteAddr, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.Host = host
	if isAPIPath("", path) {
		req.Header.Set("User-Agent", requiredUserAgent)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	attachTestAdminCookie(req)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func performBodyRequestWithUserAgent(router http.Handler, method, path, body, contentType, remoteAddr, userAgent string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.Host = "127.0.0.1"
	if strings.TrimSpace(userAgent) != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	attachTestAdminCookie(req)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestParseBoardName(t *testing.T) {
	parts, err := parseBoardName("rallymxshk_wrc")
	if err != nil {
		t.Fatalf("parseBoardName failed: %v", err)
	}
	if parts.BoardPrefix != "rallymxshk" || parts.ClassCode != "wrc" {
		t.Fatalf("unexpected parts: %+v", parts)
	}
	if _, err := parseBoardName("rallyunknown_wrc"); err == nil {
		t.Fatalf("expected invalid prefix error")
	}
	if _, err := parseBoardName("rallymxshk_unknown"); err == nil {
		t.Fatalf("expected invalid class error")
	}
}

func TestGetPlayerReturnsCompatPayload(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, userID := loginTestUser(t, router, "tester_get_player", "76561198000000140", "player-key-get-player")
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getPlayer", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("getPlayer status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"player"`) ||
		!strings.Contains(recorder.Body.String(), `"current_league_solo_group":1`) ||
		!strings.Contains(recorder.Body.String(), fmt.Sprintf(`"user_id":"%s"`, userID)) ||
		!strings.Contains(recorder.Body.String(), `"nickname":"tester_get_player"`) ||
		!strings.Contains(recorder.Body.String(), `"platform":"Steam"`) ||
		!strings.Contains(recorder.Body.String(), `"platform_user_id":"76561198000000140"`) {
		t.Fatalf("getPlayer body=%s", recorder.Body.String())
	}
}

func TestRetrieveUserDataReturnsLocalDownloadPath(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_retrieve_user_data", "76561198000000160", "player-key-retrieve-user-data")

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/users/retrieveUserData", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token, "retrieved_user_id": "player-abc"}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("retrieveUserData status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"download_path":"https://127.0.0.1/download/car-state/player-abc"`) {
		t.Fatalf("retrieveUserData body=%s", recorder.Body.String())
	}

	download := performBodyRequest(router, http.MethodGet, "/download/car-state/player-abc", "", "", "127.0.0.1:12345")
	if download.Code != http.StatusOK {
		t.Fatalf("download car state status=%d body=%s", download.Code, download.Body.String())
	}
	if got := download.Header().Get("Content-Disposition"); got != "attachment; filename=car-state-player-abc.bin" {
		t.Fatalf("unexpected content disposition: %q", got)
	}
	if download.Body.Len() != 0 {
		t.Fatalf("expected empty placeholder download body, got %d bytes", download.Body.Len())
	}
}

func TestDailyChallengeScorePostSavesBestGhostAndScoreGetReturnsFileName(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, userID := loginTestUser(t, router, "tester_daily_ghost", "76561198000000190", "player-key-daily-ghost")
	attachmentData := []byte("daily-best-ghost")
	attachment := base64.StdEncoding.EncodeToString(attachmentData)

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before scorePost ghost save status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if endRecorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry before scorePost ghost save status=%d body=%s", endRecorder.Code, endRecorder.Body.String())
	}
	betterRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	if betterRecorder.Code != http.StatusOK || !strings.Contains(betterRecorder.Body.String(), `"is_better":true`) {
		t.Fatalf("daily scoreIsBetter before ghost save body=%s", betterRecorder.Body.String())
	}
	postRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scorePost", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82, "attachment": attachment}), "text/plain", "127.0.0.1:12345")
	if postRecorder.Code != http.StatusOK {
		t.Fatalf("scorePost with daily ghost status=%d body=%s", postRecorder.Code, postRecorder.Body.String())
	}
	finishRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 165942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if finishRecorder.Code != http.StatusOK {
		t.Fatalf("finishSpecialNotice after scorePost ghost save status=%d body=%s", finishRecorder.Code, finishRecorder.Body.String())
	}

	ghostPath := filepath.Join(srv.ghostDir, "01", userID+".attach")
	ghostContent, err := os.ReadFile(ghostPath)
	if err != nil {
		t.Fatalf("read saved ghost failed: %v", err)
	}
	if string(ghostContent) != string(attachmentData) {
		t.Fatalf("unexpected ghost content: %q", string(ghostContent))
	}

	scoreGetRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "token": token, "mode": 0, "only_in_platform_family": false}), "text/plain", "127.0.0.1:12345")
	if scoreGetRecorder.Code != http.StatusOK {
		t.Fatalf("daily scoreGet with ghost status=%d body=%s", scoreGetRecorder.Code, scoreGetRecorder.Body.String())
	}
	if !strings.Contains(scoreGetRecorder.Body.String(), `"download_prefix":"https://127.0.0.1/wrc11/prod/attachments/01/"`) {
		t.Fatalf("daily scoreGet should return attachment directory prefix, body=%s", scoreGetRecorder.Body.String())
	}

	downloadRecorder := performBodyRequest(router, http.MethodGet, "/wrc11/prod/attachments/01/"+userID+".attach", "", "", "127.0.0.1:12345")
	if downloadRecorder.Code != http.StatusOK {
		t.Fatalf("daily ghost attachment download status=%d body=%s", downloadRecorder.Code, downloadRecorder.Body.String())
	}
	if got := downloadRecorder.Header().Get("Content-Disposition"); got != "attachment; filename="+userID+".attach" {
		t.Fatalf("unexpected ghost content disposition: %q", got)
	}
	if string(downloadRecorder.Body.Bytes()) != string(attachmentData) {
		t.Fatalf("unexpected downloaded ghost content: %q", downloadRecorder.Body.String())
	}
}

func TestDailyChallengeScorePostDoesNotOverwriteGhostForWorseScore(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, userID := loginTestUser(t, router, "tester_daily_ghost_worse", "76561198000000191", "player-key-daily-ghost-worse")
	bestAttachmentData := []byte("daily-best-ghost")
	worseAttachmentData := []byte("daily-worse-ghost")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scorePost", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "165942", "token": token, "filter_data_0": 82, "attachment": base64.StdEncoding.EncodeToString(bestAttachmentData)}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 165942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")

	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "265942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	postRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scorePost", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "265942", "token": token, "filter_data_0": 82, "attachment": base64.StdEncoding.EncodeToString(worseAttachmentData)}), "text/plain", "127.0.0.1:12345")
	if postRecorder.Code != http.StatusOK {
		t.Fatalf("scorePost with worse daily ghost status=%d body=%s", postRecorder.Code, postRecorder.Body.String())
	}
	finishRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 265942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if finishRecorder.Code != http.StatusOK {
		t.Fatalf("finishSpecialNotice after worse ghost score status=%d body=%s", finishRecorder.Code, finishRecorder.Body.String())
	}

	ghostPath := filepath.Join(srv.ghostDir, "01", userID+".attach")
	ghostContent, err := os.ReadFile(ghostPath)
	if err != nil {
		t.Fatalf("read ghost after worse score failed: %v", err)
	}
	if string(ghostContent) != string(bestAttachmentData) {
		t.Fatalf("worse score should not overwrite ghost, got %q", string(ghostContent))
	}
}

func TestDailyChallengeScoreGetFallsBackToDefaultGhostWhenMissing(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, _ := loginTestUser(t, router, "tester_daily_ghost_fallback", "76561198000000192", "player-key-daily-ghost-fallback")

	startRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/startPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "is_warmup": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if startRecorder.Code != http.StatusOK {
		t.Fatalf("startPlayerTry before fallback scoreGet status=%d body=%s", startRecorder.Code, startRecorder.Body.String())
	}
	endRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/endPlayerTry", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "challenge_uid": "lb_01", "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if endRecorder.Code != http.StatusOK {
		t.Fatalf("endPlayerTry before fallback scoreGet status=%d body=%s", endRecorder.Code, endRecorder.Body.String())
	}
	betterRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "score": "175942", "token": token, "filter_data_0": 82}), "text/plain", "127.0.0.1:12345")
	if betterRecorder.Code != http.StatusOK {
		t.Fatalf("scoreIsBetter before fallback scoreGet status=%d body=%s", betterRecorder.Code, betterRecorder.Body.String())
	}
	finishRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/challenges/finishSpecialNotice", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "avatar_id": -1, "background_id": 125, "title_id": 48, "xp_value": 116120, "current_player_status": 2, "current_team_uid": "", "special_idx": 0, "score": 175942, "challenge_uid": "lb_01", "leaderboard_table_id": "lb_01_global_table", "is_dnf": false, "token": token, "localisation": "CH_S"}), "text/plain", "127.0.0.1:12345")
	if finishRecorder.Code != http.StatusOK {
		t.Fatalf("finishSpecialNotice before fallback scoreGet status=%d body=%s", finishRecorder.Code, finishRecorder.Body.String())
	}

	scoreGetRecorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "board_name": "lb_01_global_table_1", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "token": token, "mode": 0, "only_in_platform_family": false}), "text/plain", "127.0.0.1:12345")
	if scoreGetRecorder.Code != http.StatusOK {
		t.Fatalf("daily scoreGet fallback status=%d body=%s", scoreGetRecorder.Code, scoreGetRecorder.Body.String())
	}
	if !strings.Contains(scoreGetRecorder.Body.String(), `"download_prefix":"https://127.0.0.1/wrc11/prod/attachments/01/"`) {
		t.Fatalf("daily scoreGet should keep attachment directory prefix, body=%s", scoreGetRecorder.Body.String())
	}
}

func TestAttachmentDownloadRouteReturnsFixedNotFoundPayload(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	recorder := performBodyRequest(router, http.MethodGet, "/wrc11/prod/attachments/01/8e6b0604-c23e-4d8c-a4a8-7e2c536b1504.attach", "", "", "127.0.0.1:12345")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("attachment download status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"code":"not_found"`) ||
		!strings.Contains(recorder.Body.String(), `"message":"File with such name does not exist."`) ||
		!strings.Contains(recorder.Body.String(), `"status":404`) {
		t.Fatalf("attachment download body=%s", recorder.Body.String())
	}
}

func TestAPIRejectsInvalidUserAgentWithBare502(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	recorder := performBodyRequestWithUserAgent(router, http.MethodPost, "/wrc11/prod/users/login", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "platform_user_id": "76561198000000194", "platform": "Steam", "nickname": "tester_bad_ua", "key": "player-key-bad-ua"}), "text/plain", "127.0.0.1:12345", "Mozilla/5.0")
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("expected bare 502 for invalid user agent, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("expected empty body for invalid user agent 502, got %q", recorder.Body.String())
	}
}

func TestAPIRejectsInvalidMethodWithBare502(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	recorder := performBodyRequestWithUserAgent(router, http.MethodGet, "/wrc11/prod/users/login", "", "", "127.0.0.1:12345", requiredUserAgent)
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("expected bare 502 for invalid API method, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("expected empty body for invalid API method 502, got %q", recorder.Body.String())
	}
}

func TestProdEndpointsRequireValidToken(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	for _, tc := range []struct {
		path string
		body map[string]interface{}
	}{
		{path: "/wrc11/prod/social/getPlayer", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/users/retrieveUserData", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "retrieved_user_id": "123"}},
		{path: "/wrc11/prod/users/getPlayerCustomization", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "requested_player": "123"}},
		{path: "/wrc11/prod/users/updatePlayerCustomization", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/news/getActiveNews", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/challenges/getAllChallenges", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/challenges/startSpecial", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "challenge_uid": "lb_01", "special_idx": 0}},
		{path: "/wrc11/prod/leagues/getHistoricalRewards", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getLastPeriodsPlayerHistory", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getPlayersHallOfFame", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getPeriodInformations", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/GetTriesSpecialsScores", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getSeasonInfos", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getGlobalInformations", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/leagues/getGroupsIdsByLevel", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "is_team_league_type": false}},
		{path: "/wrc11/prod/teams/getPlayersTeamName", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "players": []string{"1"}}},
		{path: "/wrc11/prod/ranking/scorePost", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing"}},
		{path: "/wrc11/prod/ranking/scoreGet", body: map[string]interface{}{"version": "v1", "flags": 0, "token": "missing", "board_name": "rallymxshk_wrc", "board_owner": "00000000-0000-0000-0000-000000000000", "offset": 0, "limit": 10, "mode": 0, "only_in_platform_family": false}},
	} {
		recorder := performBodyRequest(router, http.MethodPost, tc.path, encodeJWT(t, tc.body), "text/plain", "127.0.0.1:12345")
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected %s to reject invalid token, status=%d body=%s", tc.path, recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(recorder.Body.String(), `"status_text":"INVALID_TOKEN"`) {
			t.Fatalf("expected invalid token body for %s, got %s", tc.path, recorder.Body.String())
		}
	}
}

func TestLoginInvalidatesPreviousTokenForSameUser(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	firstToken, userID := loginTestUser(t, router, "tester_single_token", "76561198000000150", "player-key-single-token-1")
	secondToken, secondUserID := loginTestUser(t, router, "tester_single_token", "76561198000000150", "player-key-single-token-2")

	if firstToken == secondToken {
		t.Fatalf("expected second login to issue a new token")
	}
	if userID != secondUserID {
		t.Fatalf("expected repeated login to keep same user id, got first=%s second=%s", userID, secondUserID)
	}

	oldTokenResp := performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getPlayer", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": firstToken}), "text/plain", "127.0.0.1:12345")
	if oldTokenResp.Code != http.StatusUnauthorized {
		t.Fatalf("expected old token to be invalidated, status=%d body=%s", oldTokenResp.Code, oldTokenResp.Body.String())
	}
	if !strings.Contains(oldTokenResp.Body.String(), `"status_text":"INVALID_TOKEN"`) {
		t.Fatalf("expected invalid token response for old token, body=%s", oldTokenResp.Body.String())
	}

	newTokenResp := performBodyRequest(router, http.MethodPost, "/wrc11/prod/social/getPlayer", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": secondToken}), "text/plain", "127.0.0.1:12345")
	if newTokenResp.Code != http.StatusOK {
		t.Fatalf("expected new token to remain valid, status=%d body=%s", newTokenResp.Code, newTokenResp.Body.String())
	}
	if !strings.Contains(newTokenResp.Body.String(), `"player"`) {
		t.Fatalf("expected compat payload for new token, body=%s", newTokenResp.Body.String())
	}

	parsedUserID, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}
	if currentToken, ok := srv.sessions.userTokens[parsedUserID]; ok && currentToken == firstToken {
		t.Fatalf("expected userTokens map to stop pointing at old token")
	}
}

func encodeJWT(t *testing.T, payload map[string]interface{}) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload failed: %v", err)
	}
	return fmt.Sprintf("aaa.%s.bbb", base64.RawURLEncoding.EncodeToString(raw))
}

func TestUploadStickerStoresMetadataFilesAndDownloadEndpoints(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	token, userID := loginTestUser(t, router, "tester_sticker_upload", "76561198000000310", "player-key-sticker-upload")
	uploadedUID := ""
	t.Cleanup(func() {
		if uploadedUID == "" {
			return
		}
		_ = os.RemoveAll(filepath.Join("data", "stickers", uploadedUID))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "stickers", uploadedUID))
	})

	dataBytes := []byte("sticker-data")
	thumbnailBytes := []byte("sticker-png")
	uploadBody := func(stickerID int64, name string) string {
		return encodeJWT(t, map[string]interface{}{
			"version":      "v1",
			"flags":        0,
			"id":           stickerID,
			"string_id":    "my_sticker_string_id",
			"name":         name,
			"sticker_dlc":  false,
			"data":         base64.StdEncoding.EncodeToString(dataBytes),
			"thumbnail":    base64.StdEncoding.EncodeToString(thumbnailBytes),
			"token":        token,
			"game_version": "test",
		})
	}

	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/stickers/upload", uploadBody(-1, "Test Upload Sticker"), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("stickers/upload status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertResponseDateNearNow(t, recorder.Body.String())
	var resp struct {
		Status     int    `json:"status"`
		StatusText string `json:"status_text"`
		Data       struct {
			ID            int64  `json:"id"`
			UID           string `json:"uid"`
			StickerDLC    bool   `json:"sticker_dlc"`
			Name          string `json:"name"`
			CreationDate  string `json:"creation_date"`
			EditionDate   string `json:"edition_date"`
			DownloadInfos struct {
				DownloadToken       string `json:"download_token"`
				DownloadPathData    string `json:"download_path_data"`
				DownloadPathThumb   string `json:"download_path_thumbnail"`
				DownloadPathTexture string `json:"download_path_texture"`
			} `json:"download_infos"`
			SharingDate string  `json:"sharing_date"`
			LikeCount   int     `json:"like_count"`
			IsLiked     bool    `json:"is_liked"`
			IsObtained  bool    `json:"is_obtained"`
			IsOwn       bool    `json:"is_own"`
			IsShared    bool    `json:"is_shared"`
			PlayerIDs   []int64 `json:"player_ids"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse stickers/upload response failed: %v body=%s", err, recorder.Body.String())
	}
	if resp.Status != 0 || resp.StatusText != "Success" {
		t.Fatalf("unexpected envelope: status=%d status_text=%s body=%s", resp.Status, resp.StatusText, recorder.Body.String())
	}
	uid := resp.Data.UID
	uploadedUID = uid
	if resp.Data.ID <= 0 || uid == "" || uid != "sticker_"+strconv.FormatInt(resp.Data.ID, 10) {
		t.Fatalf("unexpected sticker identity: id=%d uid=%q body=%s", resp.Data.ID, uid, recorder.Body.String())
	}
	if resp.Data.Name != "Test Upload Sticker" || resp.Data.StickerDLC || resp.Data.CreationDate == "" || resp.Data.EditionDate == "" || resp.Data.SharingDate == "" {
		t.Fatalf("unexpected sticker payload: %+v", resp.Data)
	}
	parsedUserID, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}
	if !resp.Data.IsOwn || !resp.Data.IsObtained || resp.Data.IsShared || resp.Data.IsLiked || resp.Data.LikeCount != 0 {
		t.Fatalf("unexpected sticker flags: %+v", resp.Data)
	}
	if len(resp.Data.PlayerIDs) != 1 || resp.Data.PlayerIDs[0] != parsedUserID {
		t.Fatalf("unexpected player ids: %+v", resp.Data.PlayerIDs)
	}
	expectedBase := "https://127.0.0.1/stickers/" + uid
	if resp.Data.DownloadInfos.DownloadToken != "token_sticker_"+uid ||
		!expectPlainAssetURL(resp.Data.DownloadInfos.DownloadPathData, expectedBase+"/data") ||
		!expectPlainAssetURL(resp.Data.DownloadInfos.DownloadPathThumb, expectedBase+"/thumbnail.png") ||
		!expectPlainAssetURL(resp.Data.DownloadInfos.DownloadPathTexture, expectedBase+"/texture") {
		t.Fatalf("unexpected download infos: %+v", resp.Data.DownloadInfos)
	}

	var dbOwnerID int64
	var dbStringID, dbName, dataPath, thumbnailPath, texturePath string
	err = srv.db.QueryRow(`
SELECT owner_user_id, string_id, name, data_path, thumbnail_path, texture_path
FROM stickers WHERE uid = ?
`, uid).Scan(&dbOwnerID, &dbStringID, &dbName, &dataPath, &thumbnailPath, &texturePath)
	if err != nil {
		t.Fatalf("query uploaded sticker failed: %v", err)
	}
	if dbOwnerID != parsedUserID || dbStringID != "my_sticker_string_id" || dbName != "Test Upload Sticker" {
		t.Fatalf("unexpected db sticker row owner=%d string_id=%q name=%q", dbOwnerID, dbStringID, dbName)
	}
	for _, tc := range []struct {
		path string
		want []byte
	}{
		{path: dataPath, want: dataBytes},
		{path: thumbnailPath, want: thumbnailBytes},
		{path: texturePath, want: dataBytes},
	} {
		content, err := os.ReadFile(filepath.FromSlash(tc.path))
		if err != nil {
			t.Fatalf("read uploaded file %s failed: %v", tc.path, err)
		}
		if string(content) != string(tc.want) {
			t.Fatalf("unexpected uploaded file %s content: %q", tc.path, string(content))
		}
	}
	for _, tc := range []struct {
		path        string
		want        []byte
		contentType string
	}{
		{path: "/stickers/" + uid + "/data", want: dataBytes, contentType: "application/octet-stream"},
		{path: "/stickers/" + uid + "/thumbnail.png", want: thumbnailBytes, contentType: "image/png"},
		{path: "/stickers/" + uid + "/texture", want: dataBytes, contentType: "application/octet-stream"},
	} {
		download := performBodyRequest(router, http.MethodGet, tc.path, "", "", "127.0.0.1:12345")
		if download.Code != http.StatusOK {
			t.Fatalf("download %s status=%d body=%s", tc.path, download.Code, download.Body.String())
		}
		if got := download.Header().Get("Content-Type"); got != tc.contentType {
			t.Fatalf("download %s content-type=%q want %q", tc.path, got, tc.contentType)
		}
		if download.Body.String() != string(tc.want) {
			t.Fatalf("download %s body=%q want %q", tc.path, download.Body.String(), string(tc.want))
		}
	}

	catalog := performBodyRequest(router, http.MethodPost, "/wrc11/prod/stickers/catalog/get", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": token}), "text/plain", "127.0.0.1:12345")
	if catalog.Code != http.StatusOK {
		t.Fatalf("stickers/catalog/get status=%d body=%s", catalog.Code, catalog.Body.String())
	}
	if !strings.Contains(catalog.Body.String(), `"stickers":[]`) || !strings.Contains(catalog.Body.String(), `"total":0`) {
		t.Fatalf("stickers/catalog/get should return empty catalog, body=%s", catalog.Body.String())
	}

	edition := performBodyRequest(router, http.MethodPost, "/wrc11/prod/stickers/upload", uploadBody(resp.Data.ID, "Test Upload Sticker 2"), "text/plain", "127.0.0.1:12345")
	if edition.Code != http.StatusOK {
		t.Fatalf("stickers/upload edition status=%d body=%s", edition.Code, edition.Body.String())
	}
	var editionResp struct {
		Data struct {
			ID            int64  `json:"id"`
			UID           string `json:"uid"`
			Name          string `json:"name"`
			DownloadInfos struct {
				DownloadToken string `json:"download_token"`
			} `json:"download_infos"`
		} `json:"data"`
	}
	if err := json.Unmarshal(edition.Body.Bytes(), &editionResp); err != nil {
		t.Fatalf("parse edition response failed: %v body=%s", err, edition.Body.String())
	}
	if editionResp.Data.ID != resp.Data.ID || editionResp.Data.UID != uid || editionResp.Data.Name != "Test Upload Sticker 2" {
		t.Fatalf("unexpected edition response: %+v", editionResp.Data)
	}
	if editionResp.Data.DownloadInfos.DownloadToken == "" {
		t.Fatalf("edition response should keep download token, body=%s", edition.Body.String())
	}
	var stickerCount int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM stickers WHERE owner_user_id = ?`, parsedUserID).Scan(&stickerCount); err != nil {
		t.Fatalf("count stickers failed: %v", err)
	}
	if stickerCount != 1 {
		t.Fatalf("expected edition upload to keep single row, got %d", stickerCount)
	}

	missingName := performBodyRequest(router, http.MethodPost, "/wrc11/prod/stickers/upload", encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "id": -1, "name": "", "data": base64.StdEncoding.EncodeToString(dataBytes), "token": token}), "text/plain", "127.0.0.1:12345")
	if missingName.Code != http.StatusOK {
		t.Fatalf("stickers/upload missing name status=%d body=%s", missingName.Code, missingName.Body.String())
	}
	if !strings.Contains(missingName.Body.String(), `"status":1`) {
		t.Fatalf("expected failure envelope for missing name, body=%s", missingName.Body.String())
	}
}

func TestGetLiveriesFiltersByShapeAndTab(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_8"))
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_9"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_8"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_9"))
	})
	token, _ := loginTestUser(t, router, "tester_livery_filter", "76561198000000212", "player-key-livery-filter")

	upload := func(shape int, name string) {
		body := encodeJWT(t, map[string]interface{}{
			"version":                "v1",
			"flags":                  0,
			"livery_index":           0,
			"livery_shape":           shape,
			"livery_name":            name,
			"sticker_dlc":            false,
			"encoded_data":           base64.StdEncoding.EncodeToString([]byte("filter-data-" + name)),
			"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("filter-thumb-" + name)),
			"parts_count":            0,
			"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("filter-texture-" + name)),
			"token":                  token,
		})
		rec := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", body, "text/plain", "127.0.0.1:12345")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
			t.Fatalf("upload shape=%d status=%d body=%s", shape, rec.Code, rec.Body.String())
		}
	}
	upload(8, "ShapeEight")
	upload(9, "ShapeNine")

	query := func(shape int, tab int, extra map[string]interface{}) []liveryItem {
		payload := map[string]interface{}{
			"version": "v1", "flags": 0, "token": token,
			"shape": shape, "offset": 0, "limit": -1, "tab": tab, "search_filter": 5,
		}
		for k, v := range extra {
			payload[k] = v
		}
		rec := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/getLiveries", encodeJWT(t, payload), "text/plain", "127.0.0.1:12345")
		if rec.Code != http.StatusOK {
			t.Fatalf("getLiveries status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data struct {
				Liveries []liveryItem `json:"liveries"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("parse response failed: %v body=%s", err, rec.Body.String())
		}
		return resp.Data.Liveries
	}

	onlyShape9 := query(9, 1, nil)
	if len(onlyShape9) != 1 || onlyShape9[0].Shape != 9 || onlyShape9[0].Name != "ShapeNine" {
		t.Fatalf("shape filter failed: %+v", onlyShape9)
	}
	allMine := query(-1, 1, nil)
	if len(allMine) != 2 {
		t.Fatalf("tab=1 should return both owned liveries, got %d", len(allMine))
	}
	limited := query(-1, 1, map[string]interface{}{"limit": 1, "offset": 0})
	if len(limited) != 1 {
		t.Fatalf("limit should cap result, got %d", len(limited))
	}
}
