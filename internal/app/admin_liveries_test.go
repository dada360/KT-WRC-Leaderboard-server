package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type adminMultipartFile struct {
	field    string
	filename string
	content  []byte
}

func performAdminMultipartRequest(t *testing.T, router http.Handler, method, path string, fields map[string]string, files []adminMultipartFile) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write form field %s failed: %v", key, err)
		}
	}
	for _, file := range files {
		part, err := writer.CreateFormFile(file.field, file.filename)
		if err != nil {
			t.Fatalf("create form file %s failed: %v", file.field, err)
		}
		if _, err := part.Write(file.content); err != nil {
			t.Fatalf("write form file %s failed: %v", file.field, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer failed: %v", err)
	}
	req := httptest.NewRequest(method, path, &body)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Host = "127.0.0.1"
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	attachTestAdminCookie(req)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestAdminLiveryEditorCreateUpdateDelete(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	_, userIDText := loginTestUser(t, router, "tester_admin_livery", "76561198000000901", "player-key-admin-livery")
	userID, err := strconv.ParseInt(userIDText, 10, 64)
	if err != nil {
		t.Fatalf("parse user id failed: %v", err)
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/admin/liveries", nil)
	pageReq.RemoteAddr = "127.0.0.1:12345"
	pageReq.Host = "127.0.0.1"
	pageReq.Header.Set("Accept", "text/html")
	attachTestAdminCookie(pageReq)
	page := httptest.NewRecorder()
	router.ServeHTTP(page, pageReq)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "涂装编辑器") {
		t.Fatalf("admin liveries page status=%d body=%s", page.Code, page.Body.String())
	}

	createFields := map[string]string{
		"owner_user_id": strconv.FormatInt(userID, 10),
		"livery_name":   "管理员新增涂装",
		"shape":         "21",
		"livery_index":  "0",
		"parts_count":   "4",
		"sticker_dlc":   "1",
		"is_shared":     "1",
	}
	createFiles := []adminMultipartFile{
		{field: "data_file", filename: "data.bin", content: []byte("admin-data-v1")},
		{field: "texture_file", filename: "texture.bin", content: []byte("admin-texture-v1")},
		{field: "thumbnail_file", filename: "thumbnail.png", content: []byte("admin-thumb-v1")},
	}
	created := performAdminMultipartRequest(t, router, http.MethodPost, "/admin/liveries", createFields, createFiles)
	if created.Code != http.StatusOK {
		t.Fatalf("create livery status=%d body=%s", created.Code, created.Body.String())
	}
	var createResp struct {
		Status int `json:"status"`
		Data   struct {
			ID  int64  `json:"id"`
			UID string `json:"uid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("parse create response failed: %v body=%s", err, created.Body.String())
	}
	if createResp.Status != 0 || createResp.Data.ID <= 0 || createResp.Data.UID == "" {
		t.Fatalf("unexpected create response: %+v body=%s", createResp, created.Body.String())
	}

	var name, dataPath string
	var shape, index, parts, stickerDLC, isShared int
	err = srv.db.QueryRow(`
SELECT name, shape, livery_index, parts_count, sticker_dlc, is_shared, data_path
FROM liveries WHERE id = ?
`, createResp.Data.ID).Scan(&name, &shape, &index, &parts, &stickerDLC, &isShared, &dataPath)
	if err != nil {
		t.Fatalf("query created livery failed: %v", err)
	}
	if name != "管理员新增涂装" || shape != 21 || index != 0 || parts != 4 || stickerDLC != 1 || isShared != 1 {
		t.Fatalf("unexpected created row name=%q shape=%d index=%d parts=%d sticker_dlc=%d is_shared=%d", name, shape, index, parts, stickerDLC, isShared)
	}
	if got, err := os.ReadFile(filepath.FromSlash(dataPath)); err != nil || string(got) != "admin-data-v1" {
		t.Fatalf("read created data file failed: %q err=%v", string(got), err)
	}

	updateFields := map[string]string{
		"livery_name":         "管理员修改涂装",
		"owner_user_id":       strconv.FormatInt(userID, 10),
		"shape":               "22",
		"livery_index":        "1",
		"parts_count":         "6",
		"like_count":          "7",
		"obtain_count":        "2",
		"sticker_dlc_present": "1",
		"is_shared_present":   "1",
	}
	updateFiles := []adminMultipartFile{
		{field: "data_file", filename: "data.bin", content: []byte("admin-data-v2")},
	}
	updated := performAdminMultipartRequest(t, router, http.MethodPost, "/admin/liveries/"+strconv.FormatInt(createResp.Data.ID, 10), updateFields, updateFiles)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"status":0`) {
		t.Fatalf("update livery status=%d body=%s", updated.Code, updated.Body.String())
	}
	var newName, newDataPath string
	var newShape, newIndex, newParts, newLike, newObtain, newShared int
	err = srv.db.QueryRow(`
SELECT name, shape, livery_index, parts_count, like_count, obtain_count, is_shared, data_path
FROM liveries WHERE id = ?
`, createResp.Data.ID).Scan(&newName, &newShape, &newIndex, &newParts, &newLike, &newObtain, &newShared, &newDataPath)
	if err != nil {
		t.Fatalf("query updated livery failed: %v", err)
	}
	if newName != "管理员修改涂装" || newShape != 22 || newIndex != 1 || newParts != 6 || newLike != 7 || newObtain != 2 || newShared != 0 {
		t.Fatalf("unexpected updated row name=%q shape=%d index=%d parts=%d like=%d obtain=%d shared=%d", newName, newShape, newIndex, newParts, newLike, newObtain, newShared)
	}
	if got, err := os.ReadFile(filepath.FromSlash(newDataPath)); err != nil || string(got) != "admin-data-v2" {
		t.Fatalf("read updated data file failed: %q err=%v", string(got), err)
	}
	if _, err := os.Stat(srv.liveryDir(21, createResp.Data.UID)); !os.IsNotExist(err) {
		t.Fatalf("old shape directory should be removed, err=%v", err)
	}

	deleted := performAdminMultipartRequest(t, router, http.MethodPost, "/admin/liveries/"+strconv.FormatInt(createResp.Data.ID, 10)+"/delete", map[string]string{}, nil)
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"status":0`) {
		t.Fatalf("delete livery status=%d body=%s", deleted.Code, deleted.Body.String())
	}
	var count int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM liveries WHERE id = ?`, createResp.Data.ID).Scan(&count); err != nil {
		t.Fatalf("count liveries failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("livery row should be deleted, count=%d", count)
	}
	if _, err := os.Stat(srv.liveryDir(22, createResp.Data.UID)); !os.IsNotExist(err) {
		t.Fatalf("livery directory should be removed, err=%v", err)
	}
}

// TestAdminLiveryOwnerTransferKeepsOldOwnerObtained 验证后台把涂装所有者改成其他玩家后，
// 原所有者仍保有 livery_obtains(obtained=1) 记录，且 LAN 选车界面使用的
// catalog/getLiveries(tab=1) 仍会给原所有者返回该涂装（is_obtained=true, is_own=false）。
func TestAdminLiveryOwnerTransferKeepsOldOwnerObtained(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_8"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_8"))
	})
	oldToken, oldUserText := loginTestUser(t, router, "transfer_old_owner", "76561198000000921", "player-key-transfer-old")
	newToken, newUserText := loginTestUser(t, router, "transfer_new_owner", "76561198000000922", "player-key-transfer-new")
	oldUserID, _ := strconv.ParseInt(oldUserText, 10, 64)
	newUserID, _ := strconv.ParseInt(newUserText, 10, 64)
	_ = newToken

	uploadBody := encodeJWT(t, map[string]interface{}{
		"version": "v1", "flags": 0, "livery_index": 0, "livery_shape": 8,
		"livery_name": "TransferLivery", "sticker_dlc": false,
		"encoded_data":           base64.StdEncoding.EncodeToString([]byte("transfer-data")),
		"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("transfer-thumb")),
		"parts_count":            0,
		"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("transfer-texture")),
		"token":                  oldToken,
	})
	rec := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", uploadBody, "text/plain", "127.0.0.1:12345")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
		t.Fatalf("upload status=%d body=%s", rec.Code, rec.Body.String())
	}

	var liveryID int64
	var uid string
	if err := srv.db.QueryRow(`SELECT id, uid FROM liveries WHERE name = 'TransferLivery'`).Scan(&liveryID, &uid); err != nil {
		t.Fatalf("query uploaded livery failed: %v", err)
	}

	fields := map[string]string{
		"livery_name":   "TransferLivery",
		"owner_user_id": strconv.FormatInt(newUserID, 10),
		"shape":         "8",
		"livery_index":  "0",
		"parts_count":   "0",
	}
	updated := performAdminMultipartRequest(t, router, http.MethodPost, "/admin/liveries/"+strconv.FormatInt(liveryID, 10), fields, nil)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"status":0`) {
		t.Fatalf("admin update status=%d body=%s", updated.Code, updated.Body.String())
	}

	var owner int64
	if err := srv.db.QueryRow(`SELECT owner_user_id FROM liveries WHERE id = ?`, liveryID).Scan(&owner); err != nil || owner != newUserID {
		t.Fatalf("owner should be new user=%d got=%d err=%v", newUserID, owner, err)
	}
	for _, pair := range []struct{ user, want int64 }{{oldUserID, 1}, {newUserID, 1}} {
		var obtained int64
		if err := srv.db.QueryRow(`SELECT obtained FROM livery_obtains WHERE livery_uid = ? AND user_id = ?`, uid, pair.user).Scan(&obtained); err != nil || obtained != pair.want {
			t.Fatalf("livery_obtains user=%d obtained=%d err=%v", pair.user, obtained, err)
		}
	}

	queryBody := encodeJWT(t, map[string]interface{}{
		"version": "v1", "flags": 0, "token": oldToken,
		"shape": 8, "offset": 0, "limit": -1, "tab": 1, "search_filter": 5,
	})
	resp := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/catalog/getLiveries", queryBody, "text/plain", "127.0.0.1:12345")
	if resp.Code != http.StatusOK {
		t.Fatalf("getLiveries status=%d body=%s", resp.Code, resp.Body.String())
	}
	var parsed struct {
		Data struct {
			Liveries []liveryItem `json:"liveries"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parse getLiveries failed: %v body=%s", err, resp.Body.String())
	}
	if len(parsed.Data.Liveries) != 1 {
		t.Fatalf("old owner should still see transferred livery in LAN list, got %d: %s", len(parsed.Data.Liveries), resp.Body.String())
	}
	item := parsed.Data.Liveries[0]
	if !item.Obtained || !item.IsObtained || item.IsOwn {
		t.Fatalf("unexpected flags after transfer: obtained=%v is_obtained=%v is_own=%v", item.Obtained, item.IsObtained, item.IsOwn)
	}
	if len(item.PlayerIDs) != 1 || item.PlayerIDs[0] != newUserID {
		t.Fatalf("player_ids should point to new owner=%d got=%v", newUserID, item.PlayerIDs)
	}
}
