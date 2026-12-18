package app

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetNextAvailableStorageIndexUsesMaxPlusOne(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("data", "liveries", "shape_13"))
		_ = os.RemoveAll(filepath.Join("..", "..", "data", "liveries", "shape_13"))
	})
	token, _ := loginTestUser(t, router, "tester_livery_index", "76561198000000703", "player-key-livery-index")

	upload := func(index int, name string) {
		t.Helper()
		body := encodeJWT(t, map[string]interface{}{
			"version":                "v1",
			"flags":                  0,
			"livery_index":           index,
			"livery_shape":           13,
			"livery_name":            name,
			"encoded_data":           base64.StdEncoding.EncodeToString([]byte("data-" + name)),
			"encoded_data_thumbnail": base64.StdEncoding.EncodeToString([]byte("thumb-" + name)),
			"parts_count":            1,
			"encoded_data_livery":    base64.StdEncoding.EncodeToString([]byte("texture-" + name)),
			"token":                  token,
		})
		recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/uploadLivery", body, "text/plain", "127.0.0.1:12345")
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"success":true`) {
			t.Fatalf("upload index=%d status=%d body=%s", index, recorder.Code, recorder.Body.String())
		}
	}
	upload(0, "slot-zero")
	upload(2, "slot-two")

	deleteBody := encodeJWT(t, map[string]interface{}{
		"version":      "v1",
		"flags":        0,
		"livery_shape": 13,
		"livery_index": 0,
		"token":        token,
	})
	deleted := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/deleteLivery", deleteBody, "text/plain", "127.0.0.1:12345")
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"success":true`) {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}

	nextBody := encodeJWT(t, map[string]interface{}{
		"version":      "v1",
		"flags":        0,
		"livery_shape": 13,
		"token":        token,
	})
	next := performBodyRequest(router, http.MethodPost, "/wrc11/prod/liveries/getNextAvailableStorageIndex", nextBody, "text/plain", "127.0.0.1:12345")
	if next.Code != http.StatusOK || !strings.Contains(next.Body.String(), `"livery_index":3`) {
		t.Fatalf("expected max+1 slot 3 after deleting slot 0, status=%d body=%s", next.Code, next.Body.String())
	}
}
