package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postLiveryJSON(t *testing.T, router http.Handler, path string, payload map[string]interface{}) *httptestRecorder {
	t.Helper()
	body := encodeJWT(t, payload)
	rec := performBodyRequest(router, http.MethodPost, path, body, "text/plain", "127.0.0.1:12345")
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
	}
	return &httptestRecorder{rec.Body.Bytes(), rec.Body.String()}
}

type httptestRecorder struct {
	body []byte
	text string
}

func decodeLiveryEnvelope(t *testing.T, text string) map[string]interface{} {
	t.Helper()
	var envelope map[string]interface{}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("parse envelope failed: %v body=%s", err, text)
	}
	data, _ := envelope["data"].(map[string]interface{})
	if data == nil {
		t.Fatalf("missing data object body=%s", text)
	}
	return data
}

func TestLiveryActionEndpointsLifecycle(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	ownerToken, _ := loginTestUser(t, router, "tester_action_owner", "76561198000000301", "player-key-action-owner")
	viewerToken, _ := loginTestUser(t, router, "tester_action_viewer", "76561198000000302", "player-key-action-viewer")

	upload := postLiveryJSON(t, router, "/wrc11/prod/liveries/uploadLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_index": 3, "livery_shape": 12,
		"livery_name": "Action Livery", "sticker_dlc": false,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("action-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("action-thumb")),
		"parts_count":            5,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("action-texture")),
		"catalog_version":        1, "game_version": "test", "token": ownerToken, "localisation": "CH_S",
	})
	uploadData := decodeLiveryEnvelope(t, upload.text)
	liveryID := int64(uploadData["id"].(float64))
	uid := uploadData["uid"].(string)

	// getMyLiveries 返回 data 数组
	my := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/getMyLiveries",
		encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": ownerToken, "catalog_version": 1, "game_version": "test", "localisation": "CH_S"}),
		"text/plain", "127.0.0.1:12345")
	var myEnv struct {
		Data []liveryItem `json:"data"`
	}
	if err := json.Unmarshal(my.Body.Bytes(), &myEnv); err != nil || len(myEnv.Data) != 1 {
		t.Fatalf("getMyLiveries err=%v body=%s", err, my.Body.String())
	}
	if myEnv.Data[0].ID != liveryID || myEnv.Data[0].Shape != 12 || myEnv.Data[0].Index != 3 || myEnv.Data[0].DownloadInfos.DownloadPathTexture == "" {
		t.Fatalf("unexpected my livery item: %+v", myEnv.Data[0])
	}
	viewerMy := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/getMyLiveries",
		encodeJWT(t, map[string]interface{}{"version": "v1", "flags": 0, "token": viewerToken}),
		"text/plain", "127.0.0.1:12345")
	if err := json.Unmarshal(viewerMy.Body.Bytes(), &myEnv); err != nil || len(myEnv.Data) != 0 {
		t.Fatalf("viewer getMyLiveries should be empty, body=%s", viewerMy.Body.String())
	}

	// rename：非本人失败，本人成功
	renameViewer := postLiveryJSON(t, router, "/wrc11/prod/liveries/renameLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 3, "livery_new_name": "Hacked", "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, renameViewer.text)["success"] != false {
		t.Fatalf("viewer rename should fail: %s", renameViewer.text)
	}
	renameOwner := postLiveryJSON(t, router, "/wrc11/prod/liveries/renameLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 3, "livery_new_name": "Renamed Livery", "token": ownerToken,
	})
	if decodeLiveryEnvelope(t, renameOwner.text)["success"] != true {
		t.Fatalf("owner rename should succeed: %s", renameOwner.text)
	}
	var storedName string
	if err := srv.db.QueryRow(`SELECT name FROM liveries WHERE id = ?`, liveryID).Scan(&storedName); err != nil || storedName != "Renamed Livery" {
		t.Fatalf("unexpected stored name=%q err=%v", storedName, err)
	}

	// duplicate：复制源槽位到目标槽位
	dup := postLiveryJSON(t, router, "/wrc11/prod/liveries/duplicateLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 4,
		"livery_name": "Duplicate Livery", "livery_ref_index": 3, "token": ownerToken,
	})
	if decodeLiveryEnvelope(t, dup.text)["success"] != true {
		t.Fatalf("duplicate should succeed: %s", dup.text)
	}
	var dupUID string
	var dupIndex, dupShared int
	if err := srv.db.QueryRow(`SELECT uid, livery_index, is_shared FROM liveries WHERE name = 'Duplicate Livery'`).Scan(&dupUID, &dupIndex, &dupShared); err != nil {
		t.Fatalf("duplicate row missing: %v", err)
	}
	if dupIndex != 4 || dupShared != 0 || dupUID == uid {
		t.Fatalf("unexpected duplicate row uid=%s index=%d shared=%d", dupUID, dupIndex, dupShared)
	}
	if _, err := os.Stat(filepath.Join(srv.liveryDir(12, dupUID), "texture.bin")); err != nil {
		t.Fatalf("duplicate files missing: %v", err)
	}
	dupAgain := postLiveryJSON(t, router, "/wrc11/prod/liveries/duplicateLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 4,
		"livery_name": "Duplicate Livery", "livery_ref_index": 3, "token": ownerToken,
	})
	if decodeLiveryEnvelope(t, dupAgain.text)["success"] != false {
		t.Fatalf("duplicate into occupied slot should fail: %s", dupAgain.text)
	}

	// 下载信息
	dl := postLiveryJSON(t, router, "/wrc11/prod/liveries/downloadLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "token": ownerToken,
	})
	dlData := decodeLiveryEnvelope(t, dl.text)
	if dlData["success"] != true || dlData["parts_count"].(float64) != 5 || !strings.Contains(dlData["download_path_texture"].(string), "/LiveryEditor/liveries/"+uid+"/texture") || dlData["download_token"].(string) == "" {
		t.Fatalf("unexpected download info: %s", dl.text)
	}

	// 取消分享后查看者不能下载/点赞/偷取
	unshare := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/share", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "uid": uid, "name": "Renamed Livery", "share": false, "token": ownerToken,
	})
	unshareData := decodeLiveryEnvelope(t, unshare.text)
	if unshareData["success"] != true || unshareData["cancelled"] != true {
		t.Fatalf("unshare response unexpected: %s", unshare.text)
	}
	dlViewer := postLiveryJSON(t, router, "/wrc11/prod/liveries/downloadLiveryEditionData", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, dlViewer.text)["success"] != false {
		t.Fatalf("private livery should not be downloadable by viewer: %s", dlViewer.text)
	}
	likePrivate := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/like", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "like": true, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, likePrivate.text)["success"] != false {
		t.Fatalf("like private livery should fail: %s", likePrivate.text)
	}
	stealPrivate := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/steal", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_id": liveryID, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, stealPrivate.text)["success"] != false {
		t.Fatalf("steal private livery should fail: %s", stealPrivate.text)
	}

	// 重新分享后查看者可以点赞、获得、偷取
	share := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/share", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "uid": uid, "name": "Renamed Livery", "share": true, "token": ownerToken,
	})
	if decodeLiveryEnvelope(t, share.text)["cancelled"] != false {
		t.Fatalf("share should not be cancelled: %s", share.text)
	}
	for i := 0; i < 2; i++ {
		like := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/like", map[string]interface{}{
			"version": "v1", "flags": 0, "id": liveryID, "like": true, "token": viewerToken,
		})
		if decodeLiveryEnvelope(t, like.text)["success"] != true {
			t.Fatalf("like should succeed: %s", like.text)
		}
	}
	var likeCount int
	if err := srv.db.QueryRow(`SELECT like_count FROM liveries WHERE id = ?`, liveryID).Scan(&likeCount); err != nil || likeCount != 1 {
		t.Fatalf("like_count should be 1 after repeated like, got %d err=%v", likeCount, err)
	}
	unlike := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/like", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "like": false, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, unlike.text)["success"] != true {
		t.Fatalf("unlike should succeed: %s", unlike.text)
	}
	if err := srv.db.QueryRow(`SELECT like_count FROM liveries WHERE id = ?`, liveryID).Scan(&likeCount); err != nil || likeCount != 0 {
		t.Fatalf("like_count should be 0 after unlike, got %d err=%v", likeCount, err)
	}

	obtain := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/obtain", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "obtain": true, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, obtain.text)["cancelled"] != false {
		t.Fatalf("obtain=true should not be cancelled: %s", obtain.text)
	}
	obtainCount := 0
	if err := srv.db.QueryRow(`SELECT obtain_count FROM liveries WHERE id = ?`, liveryID).Scan(&obtainCount); err != nil || obtainCount != 1 {
		t.Fatalf("obtain_count should be 1, got %d err=%v", obtainCount, err)
	}
	cancelObtain := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/obtain", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "obtain": false, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, cancelObtain.text)["cancelled"] != true {
		t.Fatalf("obtain=false should be cancelled: %s", cancelObtain.text)
	}
	if err := srv.db.QueryRow(`SELECT obtain_count FROM liveries WHERE id = ?`, liveryID).Scan(&obtainCount); err != nil || obtainCount != 0 {
		t.Fatalf("obtain_count should be 0 after cancel, got %d err=%v", obtainCount, err)
	}
	steal := postLiveryJSON(t, router, "/wrc11/prod/liveries/catalog/steal", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_id": liveryID, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, steal.text)["success"] != true {
		t.Fatalf("steal should succeed: %s", steal.text)
	}
	var obtained int
	if err := srv.db.QueryRow(`SELECT obtained FROM livery_obtains WHERE livery_uid = ? AND user_id = (SELECT id FROM users WHERE nickname = ?)`, uid, "tester_action_viewer").Scan(&obtained); err != nil || obtained != 1 {
		t.Fatalf("steal should mark obtained, got %d err=%v", obtained, err)
	}

	// uploadLiveryPart 响应字段
	part := postLiveryJSON(t, router, "/wrc11/prod/liveries/uploadLiveryPart", map[string]interface{}{
		"version": "v1", "flags": 0, "id": liveryID, "part_id": 7, "is_last": true, "token": ownerToken,
	})
	partData := decodeLiveryEnvelope(t, part.text)
	if partData["upload_ok"] != true || partData["part_id"].(float64) != 7 || partData["is_last"] != true {
		t.Fatalf("unexpected uploadLiveryPart response: %s", part.text)
	}

	// 删除：非本人失败，本人成功并清理数据库与目录
	delViewer := postLiveryJSON(t, router, "/wrc11/prod/liveries/deleteLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 3, "token": viewerToken,
	})
	if decodeLiveryEnvelope(t, delViewer.text)["success"] != false {
		t.Fatalf("viewer delete should fail: %s", delViewer.text)
	}
	delOwner := postLiveryJSON(t, router, "/wrc11/prod/liveries/deleteLivery", map[string]interface{}{
		"version": "v1", "flags": 0, "livery_shape": 12, "livery_index": 3, "token": ownerToken,
	})
	if decodeLiveryEnvelope(t, delOwner.text)["success"] != true {
		t.Fatalf("owner delete should succeed: %s", delOwner.text)
	}
	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM liveries WHERE id = ?`, liveryID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted livery still in db, count=%d err=%v", count, err)
	}
	if _, err := os.Stat(srv.liveryDir(12, uid)); !os.IsNotExist(err) {
		t.Fatalf("deleted livery dir should be removed, err=%v", err)
	}
}
