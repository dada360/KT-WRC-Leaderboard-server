package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyRotationAppliesAndStaysStable(t *testing.T) {
	srv := newTestServer(t)

	changed, err := srv.ensureDailyRotation()
	if err != nil {
		t.Fatalf("ensure daily rotation failed: %v", err)
	}
	if changed != 2 {
		t.Fatalf("expected 2 slots rotated, got %d", changed)
	}

	items, err := loadDailyChallenges(srv.db)
	if err != nil {
		t.Fatalf("load daily challenges failed: %v", err)
	}
	seenRally := make(map[int]bool)
	for _, item := range items {
		if item.RallyID < 1 || item.RallyID > 21 {
			t.Fatalf("unexpected rally id %d for %s", item.RallyID, item.UID)
		}
		info, ok := rotationRallyByID(item.RallyID)
		if !ok {
			t.Fatalf("rally %d not found in catalog", item.RallyID)
		}
		if item.SS < 0 || item.SS >= info.StageCount {
			t.Fatalf("ss %d out of range for rally %d (%d stages)", item.SS, item.RallyID, info.StageCount)
		}
		if item.Weather != 0 {
			t.Fatalf("expected default weather 0, got %d", item.Weather)
		}
		if item.TimeOfDay < 0 || item.TimeOfDay > 3 {
			t.Fatalf("unexpected time_of_day %d", item.TimeOfDay)
		}
		seenRally[item.RallyID] = true
	}
	if len(seenRally) != len(items) {
		t.Fatalf("expected distinct rallies per slot, got %+v", seenRally)
	}

	changed, err = srv.ensureDailyRotation()
	if err != nil {
		t.Fatalf("second ensure failed: %v", err)
	}
	if changed != 0 {
		t.Fatalf("second ensure should be a no-op, got %d changes", changed)
	}

	periodKey := dailyRotationPeriodKey(time.Now())
	periods, err := srv.loadDailyRotationPeriods(periodKey)
	if err != nil {
		t.Fatalf("load periods failed: %v", err)
	}
	if len(periods) != 2 {
		t.Fatalf("expected 2 period rows, got %d", len(periods))
	}
	for uid, period := range periods {
		if period.Source != "auto" {
			t.Fatalf("expected auto source for %s, got %s", uid, period.Source)
		}
	}
}

func TestDailyRotationRerollClearsProgress(t *testing.T) {
	srv := newTestServer(t)
	if _, err := srv.ensureDailyRotation(); err != nil {
		t.Fatalf("ensure daily rotation failed: %v", err)
	}

	now := nowUnix()
	if _, err := srv.db.Exec(`
INSERT INTO daily_challenge_scores (challenge_uid, group_id, rally_id, ss, user_id, platform_user_id, nickname, filter_data_0, score, created_at, updated_at)
VALUES ('lb_01', 1, 1, 0, '100', '', 'tester', 0, 12345, ?, ?)
`, now, now); err != nil {
		t.Fatalf("insert score failed: %v", err)
	}
	if _, err := srv.db.Exec(`
INSERT INTO daily_challenge_player_states (challenge_uid, user_id, nb_tries, nb_tries_finished, try_in_progress, created_at, updated_at)
VALUES ('lb_01', '100', 2, 1, 0, ?, ?)
`, now, now); err != nil {
		t.Fatalf("insert state failed: %v", err)
	}
	ghostPath := filepath.Join(srv.ghostDir, "01")
	if err := os.MkdirAll(ghostPath, 0o755); err != nil {
		t.Fatalf("mkdir ghost dir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ghostPath, "100.attach"), []byte("REPB"), 0o644); err != nil {
		t.Fatalf("write ghost failed: %v", err)
	}

	count, err := srv.rerollDailyRotation("lb_01")
	if err != nil {
		t.Fatalf("reroll failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 slot rerolled, got %d", count)
	}

	var scores, states int
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_scores WHERE challenge_uid = 'lb_01'`).Scan(&scores); err != nil {
		t.Fatalf("count scores failed: %v", err)
	}
	if err := srv.db.QueryRow(`SELECT COUNT(1) FROM daily_challenge_player_states WHERE challenge_uid = 'lb_01'`).Scan(&states); err != nil {
		t.Fatalf("count states failed: %v", err)
	}
	if scores != 0 || states != 0 {
		t.Fatalf("expected progress cleared, scores=%d states=%d", scores, states)
	}
	if _, err := os.Stat(ghostPath); !os.IsNotExist(err) {
		t.Fatalf("expected ghost dir removed, err=%v", err)
	}

	periods, err := srv.loadDailyRotationPeriods(dailyRotationPeriodKey(time.Now()))
	if err != nil {
		t.Fatalf("load periods failed: %v", err)
	}
	if periods["lb_01"].Source != "manual" {
		t.Fatalf("expected manual source after reroll, got %s", periods["lb_01"].Source)
	}
}

func TestDailyRotationDisabledKeepsMaps(t *testing.T) {
	srv := newTestServer(t)
	before, err := loadDailyChallenges(srv.db)
	if err != nil {
		t.Fatalf("load daily challenges failed: %v", err)
	}
	cfg := defaultDailyRotationSettings()
	cfg.Enabled = false
	if err := saveDailyRotationSettings(srv.db, cfg); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}
	changed, err := srv.ensureDailyRotation()
	if err != nil {
		t.Fatalf("ensure daily rotation failed: %v", err)
	}
	if changed != 0 {
		t.Fatalf("disabled rotation should not change slots, got %d", changed)
	}
	after, err := loadDailyChallenges(srv.db)
	if err != nil {
		t.Fatalf("load daily challenges failed: %v", err)
	}
	for i := range before {
		if before[i].RallyID != after[i].RallyID || before[i].SS != after[i].SS {
			t.Fatalf("disabled rotation modified %s", before[i].UID)
		}
	}
}

func TestAdminRotationSettingsAndReroll(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	pageReq := httptest.NewRequest(http.MethodGet, "/admin/rotation", nil)
	pageReq.RemoteAddr = "127.0.0.1:12345"
	pageReq.Host = "127.0.0.1"
	pageReq.Header.Set("Accept", "text/html")
	attachTestAdminCookie(pageReq)
	pageRec := httptest.NewRecorder()
	router.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("rotation page status=%d body=%s", pageRec.Code, pageRec.Body.String())
	}
	if !strings.Contains(pageRec.Body.String(), "日赛轮换") || !strings.Contains(pageRec.Body.String(), "候选地图") {
		t.Fatalf("rotation page missing expected content")
	}

	form := "enabled=1&rally_id=3&rally_id=5&weather=1&weather=3&time_of_day=2"
	recorder := performFormRequest(router, http.MethodPost, "/admin/rotation/settings", form, "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("save settings status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	cfg, err := loadDailyRotationSettings(srv.db)
	if err != nil {
		t.Fatalf("load settings failed: %v", err)
	}
	if !cfg.Enabled || len(cfg.RallyIDs) != 2 || cfg.RallyIDs[0] != 3 || cfg.RallyIDs[1] != 5 {
		t.Fatalf("unexpected rally settings: %+v", cfg)
	}
	if len(cfg.Weathers) != 2 || len(cfg.TimeOfDays) != 1 || cfg.TimeOfDays[0] != 2 {
		t.Fatalf("unexpected weather/tod settings: %+v", cfg)
	}

	items, err := loadDailyChallenges(srv.db)
	if err != nil {
		t.Fatalf("load daily challenges failed: %v", err)
	}
	for _, item := range items {
		if item.RallyID != 3 && item.RallyID != 5 {
			t.Fatalf("slot %s uses rally %d outside candidates", item.UID, item.RallyID)
		}
		if item.Weather != 1 && item.Weather != 3 {
			t.Fatalf("slot %s uses weather %d outside candidates", item.UID, item.Weather)
		}
		if item.TimeOfDay != 2 {
			t.Fatalf("slot %s uses time_of_day %d outside candidates", item.UID, item.TimeOfDay)
		}
	}

	body := "uid=" + items[0].UID
	recorder = performFormRequest(router, http.MethodPost, "/admin/rotation/reroll", body, "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("reroll status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"rerolled":1`) {
		t.Fatalf("unexpected reroll response: %s", recorder.Body.String())
	}
}
