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
)

type rankingScoreGetTestResponse struct {
	Status int `json:"status"`
	Data   struct {
		DownloadPrefix string `json:"download_prefix"`
		DownloadToken  string `json:"download_token"`
		Rows           []struct {
			UserID     string `json:"user_id"`
			Score      string `json:"score"`
			Attachment bool   `json:"attachment"`
			Rank       int    `json:"rank"`
		} `json:"rows"`
	} `json:"data"`
}

func postRankingIsBetter(t *testing.T, router http.Handler, token, board, score string) *httptest.ResponseRecorder {
	t.Helper()
	return performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreIsBetter", encodeJWT(t, map[string]interface{}{
		"version":       "v1",
		"flags":         0,
		"board_name":    board,
		"board_owner":   "00000000-0000-0000-0000-000000000000",
		"score":         score,
		"token":         token,
		"filter_data_0": 0,
	}), "text/plain", "127.0.0.1:12345")
}

func postRankingGhost(t *testing.T, router http.Handler, token, board, score string, attachment []byte) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]interface{}{
		"version":       "v1",
		"flags":         0,
		"board_name":    board,
		"board_owner":   "00000000-0000-0000-0000-000000000000",
		"score":         score,
		"token":         token,
		"filter_data_0": 0,
	}
	if attachment != nil {
		payload["attachment"] = base64.StdEncoding.EncodeToString(attachment)
	}
	return performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scorePost", encodeJWT(t, payload), "text/plain", "127.0.0.1:12345")
}

func getRankingScores(t *testing.T, router http.Handler, token, board string) rankingScoreGetTestResponse {
	t.Helper()
	recorder := performBodyRequest(router, http.MethodPost, "/wrc11/prod/ranking/scoreGet", encodeJWT(t, map[string]interface{}{
		"version":                 "v1",
		"flags":                   0,
		"board_name":              board,
		"board_owner":             "00000000-0000-0000-0000-000000000000",
		"offset":                  0,
		"limit":                   20,
		"token":                   token,
		"mode":                    0,
		"only_in_platform_family": false,
	}), "text/plain", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoreGet status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var resp rankingScoreGetTestResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse scoreGet body failed: %v body=%s", err, recorder.Body.String())
	}
	return resp
}

func TestRankingLeaderboardGhostUploadAndDownload(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	const board = "rallymxshk_wrc"

	tokenA, userA := loginTestUser(t, router, "ranking_ghost_a", "76561198000000701", "key-ranking-ghost-a")
	tokenB, userB := loginTestUser(t, router, "ranking_ghost_b", "76561198000000702", "key-ranking-ghost-b")

	// A 跑出更好成绩并上传回放
	if r := postRankingIsBetter(t, router, tokenA, board, "131673"); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"is_better":true`) {
		t.Fatalf("scoreIsBetter A body=%s", r.Body.String())
	}
	ghostA := []byte("ranking-best-ghost-a")
	if r := postRankingGhost(t, router, tokenA, board, "131673", ghostA); r.Code != http.StatusOK {
		t.Fatalf("scorePost A status=%d body=%s", r.Code, r.Body.String())
	}
	ghostPathA := filepath.Join(srv.ghostDir, board, userA+".attach")
	if got, err := os.ReadFile(ghostPathA); err != nil || string(got) != string(ghostA) {
		t.Fatalf("saved ranking ghost mismatch got=%q err=%v", string(got), err)
	}

	// B 只有成绩没有回放
	if r := postRankingIsBetter(t, router, tokenB, board, "131674"); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"is_better":true`) {
		t.Fatalf("scoreIsBetter B body=%s", r.Body.String())
	}

	resp := getRankingScores(t, router, tokenA, board)
	expectedPrefix := "https://127.0.0.1/wrc11/prod/attachments/" + board + "/"
	if resp.Data.DownloadPrefix != expectedPrefix {
		t.Fatalf("download_prefix=%q want %q", resp.Data.DownloadPrefix, expectedPrefix)
	}
	if len(resp.Data.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %+v", resp.Data.Rows)
	}
	if resp.Data.Rows[0].UserID != userA || resp.Data.Rows[0].Score != "131673" || !resp.Data.Rows[0].Attachment {
		t.Fatalf("row A expected ghost attachment, got %+v", resp.Data.Rows[0])
	}
	if resp.Data.Rows[1].UserID != userB || resp.Data.Rows[1].Score != "131674" || resp.Data.Rows[1].Attachment {
		t.Fatalf("row B should not have attachment, got %+v", resp.Data.Rows[1])
	}

	download := performBodyRequest(router, http.MethodGet, "/wrc11/prod/attachments/"+board+"/"+userA+".attach", "", "", "127.0.0.1:12345")
	if download.Code != http.StatusOK {
		t.Fatalf("ranking ghost download status=%d body=%s", download.Code, download.Body.String())
	}
	if got := download.Header().Get("Content-Disposition"); got != "attachment; filename="+userA+".attach" {
		t.Fatalf("unexpected Content-Disposition: %q", got)
	}
	if string(download.Body.Bytes()) != string(ghostA) {
		t.Fatalf("downloaded ranking ghost mismatch got=%q", download.Body.String())
	}
}

func TestRankingLeaderboardGhostRejectsStaleOverwriteAndUpdatesOnBetter(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	const board = "rallymxshk_wrc"
	token, userID := loginTestUser(t, router, "ranking_ghost_stale", "76561198000000703", "key-ranking-ghost-stale")
	ghostPath := filepath.Join(srv.ghostDir, board, userID+".attach")

	// 最好成绩 + 回放
	postRankingIsBetter(t, router, token, board, "120000")
	if r := postRankingGhost(t, router, token, board, "120000", []byte("ghost-best")); r.Code != http.StatusOK {
		t.Fatalf("scorePost best status=%d body=%s", r.Code, r.Body.String())
	}

	// 更慢成绩的回放不应该覆盖最好成绩的回放
	if r := postRankingIsBetter(t, router, token, board, "200000"); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"is_better":false`) {
		t.Fatalf("worse scoreIsBetter body=%s", r.Body.String())
	}
	if r := postRankingGhost(t, router, token, board, "200000", []byte("ghost-worse")); r.Code != http.StatusOK {
		t.Fatalf("scorePost worse status=%d body=%s", r.Code, r.Body.String())
	}
	if got, err := os.ReadFile(ghostPath); err != nil || string(got) != "ghost-best" {
		t.Fatalf("worse ghost should not overwrite best, got=%q err=%v", string(got), err)
	}

	// 新纪录覆盖回放，且 scoreGet 的 score/attachment 同步更新
	postRankingIsBetter(t, router, token, board, "100000")
	if r := postRankingGhost(t, router, token, board, "100000", []byte("ghost-new")); r.Code != http.StatusOK {
		t.Fatalf("scorePost new best status=%d body=%s", r.Code, r.Body.String())
	}
	if got, err := os.ReadFile(ghostPath); err != nil || string(got) != "ghost-new" {
		t.Fatalf("new ghost should overwrite best, got=%q err=%v", string(got), err)
	}
	resp := getRankingScores(t, router, token, board)
	if len(resp.Data.Rows) != 1 || resp.Data.Rows[0].Score != "100000" || !resp.Data.Rows[0].Attachment {
		t.Fatalf("unexpected row after new best: %+v", resp.Data.Rows)
	}
}

func TestRankingLeaderboardGhostSkipsInvalidScoreAndRejectsBadPaths(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	const board = "rallymxshk_wrc"
	token, userID := loginTestUser(t, router, "ranking_ghost_invalid", "76561198000000704", "key-ranking-ghost-invalid")

	// 缺少合法 score 时不上传回放
	if r := postRankingGhost(t, router, token, board, "", []byte("ghost-no-score")); r.Code != http.StatusOK {
		t.Fatalf("scorePost without score status=%d body=%s", r.Code, r.Body.String())
	}
	if _, err := os.Stat(filepath.Join(srv.ghostDir, board, userID+".attach")); !os.IsNotExist(err) {
		t.Fatalf("ghost without valid score should not be saved, err=%v", err)
	}

	// 非法 table / 文件名拒绝读取
	for _, path := range []string{
		"/wrc11/prod/attachments/bad-table/" + userID + ".attach",
		"/wrc11/prod/attachments/" + board + "/../secret.attach",
		"/wrc11/prod/attachments/" + board + "/" + userID + ".txt",
	} {
		r := performBodyRequest(router, http.MethodGet, path, "", "", "127.0.0.1:12345")
		if r.Code == http.StatusOK {
			t.Fatalf("path %q should be rejected, status=%d", path, r.Code)
		}
	}

	// 直接调 scorePost（未先调 scoreIsBetter）时也能兜底落库并保存回放
	directToken, directUserID := loginTestUser(t, router, "ranking_ghost_direct", "76561198000000705", "key-ranking-ghost-direct")
	if r := postRankingGhost(t, router, directToken, board, "110000", []byte("ghost-direct")); r.Code != http.StatusOK {
		t.Fatalf("direct scorePost status=%d body=%s", r.Code, r.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(srv.ghostDir, board, directUserID+".attach")); err != nil || string(got) != "ghost-direct" {
		t.Fatalf("direct scorePost ghost mismatch got=%q err=%v", string(got), err)
	}
	var storedScore int64
	if err := srv.db.QueryRow(`SELECT score FROM ranking_scores WHERE board_name = ? AND user_id = ?`, board, directUserID).Scan(&storedScore); err != nil || storedScore != 110000 {
		t.Fatalf("direct scorePost should insert ranking score, got=%d err=%v", storedScore, err)
	}
}

func TestGhostAttachmentPathValidation(t *testing.T) {
	root := t.TempDir()
	good, err := ghostAttachmentPath(root, "rallymxshk_wrc", "123")
	if err != nil || !strings.HasSuffix(good, filepath.Join("rallymxshk_wrc", "123.attach")) {
		t.Fatalf("valid ghost path failed: path=%q err=%v", good, err)
	}
	bad := [][2]string{
		{"..", "123"},
		{"a/b", "123"},
		{"rallymxshk_wrc", "../123"},
		{"rallymxshk_wrc", "123/456"},
		{"rallymxshk_wrc", ""},
		{"", "123"},
	}
	for _, item := range bad {
		if p, err := ghostAttachmentPath(root, item[0], item[1]); err == nil {
			t.Fatalf("expected invalid path for table=%q user=%q, got %q", item[0], item[1], p)
		}
	}
}

func TestRankingLeaderboardGhostKeepsOnlyTop10(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	const board = "rallymxshk_wrc"

	type entry struct {
		name  string
		token string
		uid   string
	}
	top := make([]entry, 0, 10)
	for i := 0; i < 10; i++ {
		token, uid := loginTestUser(t, router, "top10_"+string(rune('a'+i)), fmt.Sprintf("765611980000010%02d", i), "key-top10-"+string(rune('a'+i)))
		top = append(top, entry{name: "top10_" + string(rune('a'+i)), token: token, uid: uid})
	}
	// 前 10 名依次上传回放
	for i, item := range top {
		score := 100000 + i*100
		postRankingIsBetter(t, router, item.token, board, strconv.Itoa(score))
		if r := postRankingGhost(t, router, item.token, board, strconv.Itoa(score), []byte("ghost-"+item.uid)); r.Code != http.StatusOK {
			t.Fatalf("top10 scorePost %d status=%d body=%s", i, r.Code, r.Body.String())
		}
	}

	// 第 11 名上传回放应被拒绝
	outToken, outUID := loginTestUser(t, router, "top10_k", "76561198000001999", "key-top10-k")
	postRankingIsBetter(t, router, outToken, board, "109000")
	if r := postRankingGhost(t, router, outToken, board, "109000", []byte("ghost-outside")); r.Code != http.StatusOK {
		t.Fatalf("rank11 scorePost status=%d body=%s", r.Code, r.Body.String())
	}
	if _, err := os.Stat(filepath.Join(srv.ghostDir, board, outUID+".attach")); !os.IsNotExist(err) {
		t.Fatalf("rank 11 ghost should not be saved, err=%v", err)
	}
	resp := getRankingScores(t, router, outToken, board)
	if len(resp.Data.Rows) != 11 {
		t.Fatalf("expected 11 rows, got %d", len(resp.Data.Rows))
	}
	if resp.Data.Rows[10].Attachment {
		t.Fatalf("rank 11 row should have attachment=false, got %+v", resp.Data.Rows[10])
	}

	// 第 11 名刷新到第 1：scoreIsBetter 就会把原第 10 名（top[9]）踢出前 10 并清理其文件
	postRankingIsBetter(t, router, outToken, board, "90000")
	evictedPath := filepath.Join(srv.ghostDir, board, top[9].uid+".attach")
	if _, err := os.Stat(evictedPath); !os.IsNotExist(err) {
		t.Fatalf("evicted rank10 ghost should be pruned, err=%v", err)
	}
	// 再上传自己的回放后应保存，且目录仍为 10 份
	if r := postRankingGhost(t, router, outToken, board, "90000", []byte("ghost-new-first")); r.Code != http.StatusOK {
		t.Fatalf("new first scorePost status=%d body=%s", r.Code, r.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(srv.ghostDir, board, outUID+".attach")); err != nil || string(got) != "ghost-new-first" {
		t.Fatalf("new first ghost mismatch got=%q err=%v", string(got), err)
	}
	entries, err := os.ReadDir(filepath.Join(srv.ghostDir, board))
	if err != nil {
		t.Fatalf("read ghost dir failed: %v", err)
	}
	attachCount := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".attach") {
			attachCount++
		}
	}
	if attachCount != 10 {
		t.Fatalf("expected 10 attach files after top10 pruning, got %d", attachCount)
	}
	resp = getRankingScores(t, router, outToken, board)
	if !resp.Data.Rows[0].Attachment || resp.Data.Rows[0].UserID != outUID {
		t.Fatalf("new first row should have attachment=true, got %+v", resp.Data.Rows[0])
	}
	if resp.Data.Rows[10].Attachment {
		t.Fatalf("evicted row should be attachment=false, got %+v", resp.Data.Rows[10])
	}
}

func TestPruneAllRankingGhostsOnStartup(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)
	const board = "rallymxshk_wrc"

	// 12 个玩家都有成绩；只给其中若干人手工放回放文件（含第 11、12 名）
	ids := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		token, uid := loginTestUser(t, router, "startup_"+strconv.Itoa(i), fmt.Sprintf("765611980000020%02d", i), "key-startup-"+strconv.Itoa(i))
		ids = append(ids, uid)
		postRankingIsBetter(t, router, token, board, strconv.Itoa(100000+i*100))
	}
	boardDir := filepath.Join(srv.ghostDir, board)
	if err := os.MkdirAll(boardDir, 0o755); err != nil {
		t.Fatalf("mkdir ghost dir failed: %v", err)
	}
	for _, uid := range ids {
		if err := os.WriteFile(filepath.Join(boardDir, uid+".attach"), []byte("ghost"), 0o644); err != nil {
			t.Fatalf("write ghost file failed: %v", err)
		}
	}
	// 日赛目录不应被普通榜清理逻辑波及
	dailyDir := filepath.Join(srv.ghostDir, "01")
	if err := os.MkdirAll(dailyDir, 0o755); err != nil {
		t.Fatalf("mkdir daily ghost dir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dailyDir, "999.attach"), []byte("daily"), 0o644); err != nil {
		t.Fatalf("write daily ghost file failed: %v", err)
	}

	srv.pruneAllRankingGhosts()

	entries, err := os.ReadDir(boardDir)
	if err != nil {
		t.Fatalf("read board dir failed: %v", err)
	}
	if len(entries) != 10 {
		t.Fatalf("expected 10 ghost files after startup prune, got %d", len(entries))
	}
	if _, err := os.Stat(filepath.Join(boardDir, ids[10]+".attach")); !os.IsNotExist(err) {
		t.Fatalf("rank 11 ghost should be pruned on startup, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dailyDir, "999.attach")); err != nil {
		t.Fatalf("daily ghost should not be touched by ranking prune, err=%v", err)
	}
}
