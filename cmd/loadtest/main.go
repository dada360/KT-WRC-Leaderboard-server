package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type config struct {
	BaseURL       string
	Scenario      string
	Workers       int
	Duration      time.Duration
	Timeout       time.Duration
	PlayerRPS     float64
	PauseInterval time.Duration
	StageInterval time.Duration
	StartupEvents int
	SiteUsername  string
	SitePassword  string
	RallyCode     string
	StageCode     string
	Category      string
}

type result struct {
	StatusCode int
	Latency    time.Duration
	ReqBytes   int
	RespBytes  int
	Err        error
}

type summary struct {
	Requests      int64
	Success       int64
	Failures      int64
	ReqBytes      int64
	RespBytes     int64
	Latencies     []time.Duration
	StatusCodes   map[int]int64
	StartTime     time.Time
	FinishTime    time.Time
	ObservedPairs int64
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func parseFlags() config {
	cfg := config{}
	flag.StringVar(&cfg.BaseURL, "base-url", "https://127.0.0.1:8443", "压测目标地址，例如 https://127.0.0.1:8443")
	flag.StringVar(&cfg.Scenario, "scenario", "score", "场景：score、login、analytics-pair")
	flag.IntVar(&cfg.Workers, "workers", 20, "并发 worker 数")
	flag.DurationVar(&cfg.Duration, "duration", 30*time.Second, "压测持续时间")
	flag.DurationVar(&cfg.Timeout, "timeout", 5*time.Second, "单请求超时")
	flag.Float64Var(&cfg.PlayerRPS, "player-rps", 0, "每名活跃玩家平均每秒请求数；大于 0 时输出估算人数")
	flag.DurationVar(&cfg.PauseInterval, "pause-interval", 15*time.Second, "session-mix 场景下，暂停/菜单 analytics 的间隔")
	flag.DurationVar(&cfg.StageInterval, "stage-interval", 2*time.Minute, "session-mix 场景下，有效 Race Start/End 的间隔")
	flag.IntVar(&cfg.StartupEvents, "startup-events", 8, "session-mix 场景下，登录后启动阶段发送的无效 analytics 次数")
	flag.StringVar(&cfg.SiteUsername, "site-username", "xiaowaxx", "需要站点登录场景时使用的站点账号")
	flag.StringVar(&cfg.SitePassword, "site-password", "admin", "需要站点登录场景时使用的站点密码")
	flag.StringVar(&cfg.RallyCode, "rally", "SE", "leaderboard-query 场景使用的分站代码")
	flag.StringVar(&cfg.StageCode, "stage", "NOR", "leaderboard-query 场景使用的赛段代码")
	flag.StringVar(&cfg.Category, "category", "WRC", "leaderboard-query 场景使用的组别代码")
	flag.Parse()
	return cfg
}

func run(cfg config) error {
	if cfg.Workers <= 0 {
		return fmt.Errorf("workers must be greater than 0")
	}
	if cfg.Duration <= 0 {
		return fmt.Errorf("duration must be greater than 0")
	}

	scenarioFactory, err := buildScenario(cfg, strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil {
		return err
	}

	client := &http.Client{
		Timeout: cfg.Timeout,
		Transport: &http.Transport{
			MaxIdleConns:        cfg.Workers * 2,
			MaxIdleConnsPerHost: cfg.Workers * 2,
			MaxConnsPerHost:     cfg.Workers * 2,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Duration)
	defer cancel()

	results := make(chan result, cfg.Workers*4)
	var wg sync.WaitGroup
	for workerID := 0; workerID < cfg.Workers; workerID++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			scenario := scenarioFactory(id)
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				res, stop := scenario.run(ctx, client)
				results <- res
				if stop {
					return
				}
			}
		}(workerID)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	report := summary{
		Latencies:   make([]time.Duration, 0, cfg.Workers*16),
		StatusCodes: make(map[int]int64),
		StartTime:   time.Now(),
	}
	for item := range results {
		report.Requests++
		report.ReqBytes += int64(item.ReqBytes)
		report.RespBytes += int64(item.RespBytes)
		if item.StatusCode != 0 {
			report.StatusCodes[item.StatusCode]++
		}
		if item.Err != nil || item.StatusCode >= 400 {
			report.Failures++
		} else {
			report.Success++
		}
		if item.Latency > 0 {
			report.Latencies = append(report.Latencies, item.Latency)
		}
	}
	report.FinishTime = time.Now()
	printSummary(cfg, report)
	return nil
}

type scenarioRunner interface {
	run(ctx context.Context, client *http.Client) (result, bool)
}

type scenarioFactory func(workerID int) scenarioRunner

func buildScenario(cfg config, baseURL string) (scenarioFactory, error) {
	name := cfg.Scenario
	switch strings.TrimSpace(strings.ToLower(name)) {
	case "score":
		return func(workerID int) scenarioRunner {
			return &requestScenario{
				Method: http.MethodPost,
				URL:    baseURL + "/wrc11/prod/ranking/scoreIsBetter",
				Body:   []byte("{}"),
			}
		}, nil
	case "login":
		return func(workerID int) scenarioRunner {
			return &loginScenario{
				BaseURL:  baseURL,
				WorkerID: workerID,
			}
		}, nil
	case "analytics-pair":
		return func(workerID int) scenarioRunner {
			return &analyticsPairScenario{
				BaseURL:  baseURL,
				WorkerID: workerID,
			}
		}, nil
	case "session-mix":
		return func(workerID int) scenarioRunner {
			return &sessionMixScenario{
				BaseURL:       baseURL,
				WorkerID:      workerID,
				PauseInterval: cfg.PauseInterval,
				StageInterval: cfg.StageInterval,
				StartupEvents: cfg.StartupEvents,
			}
		}, nil
	case "leaderboard-query":
		return func(workerID int) scenarioRunner {
			return &leaderboardQueryScenario{
				BaseURL:      baseURL,
				WorkerID:     workerID,
				SiteUsername: cfg.SiteUsername,
				SitePassword: cfg.SitePassword,
				RallyCode:    cfg.RallyCode,
				StageCode:    cfg.StageCode,
				Category:     cfg.Category,
			}
		}, nil
	case "user-records":
		return func(workerID int) scenarioRunner {
			return &userRecordsScenario{
				BaseURL:      baseURL,
				WorkerID:     workerID,
				SiteUsername: cfg.SiteUsername,
				SitePassword: cfg.SitePassword,
			}
		}, nil
	default:
		return nil, fmt.Errorf("unsupported scenario %q", name)
	}
}

type requestScenario struct {
	Method string
	URL    string
	Body   []byte
}

func (s *requestScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	req, err := http.NewRequestWithContext(ctx, s.Method, s.URL, strings.NewReader(string(s.Body)))
	if err != nil {
		return result{Err: err}, false
	}
	req.Header.Set("Content-Type", "application/json")
	return doRequest(client, req, len(s.Body)), false
}

type loginScenario struct {
	BaseURL  string
	WorkerID int
	counter  uint64
}

func (s *loginScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	index := atomic.AddUint64(&s.counter, 1)
	rawJWT, err := buildJWT(map[string]interface{}{
		"version":                   "1.0",
		"flags":                     0,
		"platform_validation_token": fmt.Sprintf("pv-%d-%d", s.WorkerID, index),
		"platform_user_id":          fmt.Sprintf("load-%d-%d", s.WorkerID, index),
		"platform":                  "Steam",
		"nickname":                  fmt.Sprintf("LoadUser_%d_%d", s.WorkerID, index),
		"key":                       fmt.Sprintf("key-%d-%d", s.WorkerID, index),
		"token":                     fmt.Sprintf("token-%d-%d", s.WorkerID, index),
		"localisation":              "zh-CN",
	})
	if err != nil {
		return result{Err: err}, false
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/wrc11/prod/users/login", strings.NewReader(rawJWT))
	if err != nil {
		return result{Err: err}, false
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	return doRequest(client, req, len(rawJWT)), false
}

type analyticsPairScenario struct {
	BaseURL  string
	WorkerID int
	counter  uint64
	rng      *rand.Rand
}

func (s *analyticsPairScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	if s.rng == nil {
		s.rng = rand.New(rand.NewSource(time.Now().UnixNano() + int64(s.WorkerID)))
	}

	index := atomic.AddUint64(&s.counter, 1)
	now := time.Now().Unix()
	userID := fmt.Sprintf("%d", 500000+s.WorkerID)
	sessionID := fmt.Sprintf("%d%d", now, s.WorkerID)
	runID := fmt.Sprintf("%d", index)
	tryNumber := "1"
	stage := analyticsStageByWorker(s.WorkerID)
	startPayload := analyticsPayload{
		Topic:     "projects/kylotonn-wrc-generations/topics/wrc-generations",
		ProjectID: "kylotonn-wrc-generations",
		MessageData: analyticsMessageData{
			EventType:     "Race Start",
			EventDatetime: now,
			UserID:        userID,
			SessionID:     sessionID,
			Platform:      "PC",
			Build:         "1.5.26.0",
			EventID:       fmt.Sprintf("start-%d-%d", s.WorkerID, index),
			EventProperties: []map[string]interface{}{
				{
					"runId":        runID,
					"tryNumber":    tryNumber,
					"gameMode":     "QuickPlay",
					"weather":      "Clear",
					"timeOfDay":    "Noon",
					"rally":        stage.Rally,
					"specialStage": stage.Stage,
					"category":     "WRC",
					"car":          "Ford_Puma",
					"team":         "Ford_Puma_WRC_Greensmith",
				},
			},
		},
	}
	startBody, err := json.Marshal(startPayload)
	if err != nil {
		return result{Err: err}, false
	}

	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/v1/analytics", strings.NewReader(string(startBody)))
	if err != nil {
		return result{Err: err}, false
	}
	startReq.Header.Set("Content-Type", "application/json")
	startResult := doRequest(client, startReq, len(startBody))
	if startResult.Err != nil || startResult.StatusCode >= 400 {
		return startResult, false
	}

	endPayload := analyticsPayload{
		Topic:     startPayload.Topic,
		ProjectID: startPayload.ProjectID,
		MessageData: analyticsMessageData{
			EventType:     "Race End",
			EventDatetime: now + 1,
			UserID:        userID,
			SessionID:     sessionID,
			Platform:      "PC",
			Build:         "1.5.26.0",
			EventID:       fmt.Sprintf("end-%d-%d", s.WorkerID, index),
			EventProperties: []map[string]interface{}{
				{
					"runId":            runID,
					"tryNumber":        tryNumber,
					"ending":           "Finish",
					"raceTime":         randomRaceTimeText(s.rng),
					"respawnCount":     "0",
					"totalPenaltyTime": "--'--\"---",
				},
			},
		},
	}
	endBody, err := json.Marshal(endPayload)
	if err != nil {
		return result{Err: err}, false
	}
	endReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/v1/analytics", strings.NewReader(string(endBody)))
	if err != nil {
		return result{Err: err}, false
	}
	endReq.Header.Set("Content-Type", "application/json")
	endResult := doRequest(client, endReq, len(endBody))
	endResult.Latency += startResult.Latency
	endResult.ReqBytes += startResult.ReqBytes
	endResult.RespBytes += startResult.RespBytes
	return endResult, false
}

type sessionMixScenario struct {
	BaseURL        string
	WorkerID       int
	PauseInterval  time.Duration
	StageInterval  time.Duration
	StartupEvents  int
	rng            *rand.Rand
	loggedIn       bool
	startupLeft    int
	nextPauseAt    time.Time
	nextStageAt    time.Time
	counter        uint64
	pendingEndBody []byte
}

func (s *sessionMixScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	if s.rng == nil {
		s.rng = rand.New(rand.NewSource(time.Now().UnixNano() + int64(s.WorkerID)))
		s.startupLeft = s.StartupEvents
	}
	if !s.loggedIn {
		res := s.runLogin(ctx, client)
		if res.Err == nil && res.StatusCode < 400 {
			s.loggedIn = true
			now := time.Now()
			s.nextPauseAt = now.Add(s.PauseInterval)
			s.nextStageAt = now.Add(s.StageInterval)
		}
		return res, false
	}
	if s.startupLeft > 0 {
		s.startupLeft--
		return s.runIgnoredAnalytics(ctx, client, "Menu Open", map[string]interface{}{"screen": "garage"}), false
	}
	if len(s.pendingEndBody) > 0 {
		body := s.pendingEndBody
		s.pendingEndBody = nil
		res := s.runAnalyticsBody(ctx, client, body)
		if res.Err == nil && res.StatusCode < 400 {
			s.nextStageAt = time.Now().Add(s.StageInterval)
		}
		return res, false
	}

	if wait := s.nextDueWait(); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return result{}, true
		case <-timer.C:
		}
	}

	now := time.Now()
	if !s.nextStageAt.IsZero() && !now.Before(s.nextStageAt) {
		startBody, endBody, err := s.buildRacePair()
		if err != nil {
			return result{Err: err}, false
		}
		s.pendingEndBody = endBody
		return s.runAnalyticsBody(ctx, client, startBody), false
	}

	res := s.runIgnoredAnalytics(ctx, client, "Pause Open", map[string]interface{}{"screen": "pause"})
	if res.Err == nil && res.StatusCode < 400 {
		s.nextPauseAt = time.Now().Add(s.PauseInterval)
	}
	return res, false
}

func (s *sessionMixScenario) nextDueWait() time.Duration {
	now := time.Now()
	var dueAt time.Time
	switch {
	case s.nextPauseAt.IsZero():
		dueAt = s.nextStageAt
	case s.nextStageAt.IsZero():
		dueAt = s.nextPauseAt
	case s.nextStageAt.Before(s.nextPauseAt):
		dueAt = s.nextStageAt
	default:
		dueAt = s.nextPauseAt
	}
	if dueAt.IsZero() || !now.Before(dueAt) {
		return 0
	}
	return dueAt.Sub(now)
}

func (s *sessionMixScenario) runLogin(ctx context.Context, client *http.Client) result {
	rawJWT, err := buildJWT(map[string]interface{}{
		"version":                   "1.0",
		"flags":                     0,
		"platform_validation_token": fmt.Sprintf("mix-pv-%d", s.WorkerID),
		"platform_user_id":          fmt.Sprintf("mix-user-%d", s.WorkerID),
		"platform":                  "Steam",
		"nickname":                  fmt.Sprintf("MixUser_%d", s.WorkerID),
		"key":                       fmt.Sprintf("mix-key-%d", s.WorkerID),
		"token":                     fmt.Sprintf("mix-token-%d", s.WorkerID),
		"localisation":              "zh-CN",
	})
	if err != nil {
		return result{Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/wrc11/prod/users/login", strings.NewReader(rawJWT))
	if err != nil {
		return result{Err: err}
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	return doRequest(client, req, len(rawJWT))
}

func (s *sessionMixScenario) runIgnoredAnalytics(ctx context.Context, client *http.Client, eventType string, props map[string]interface{}) result {
	body, err := json.Marshal(analyticsPayload{
		Topic:     "projects/kylotonn-wrc-generations/topics/wrc-generations",
		ProjectID: "kylotonn-wrc-generations",
		MessageData: analyticsMessageData{
			EventType:     eventType,
			EventDatetime: time.Now().Unix(),
			UserID:        fmt.Sprintf("%d", 700000+s.WorkerID),
			SessionID:     fmt.Sprintf("mix-session-%d", s.WorkerID),
			Platform:      "PC",
			Build:         "1.5.26.0",
			EventID:       fmt.Sprintf("%s-%d-%d", strings.ToLower(strings.ReplaceAll(eventType, " ", "-")), s.WorkerID, atomic.AddUint64(&s.counter, 1)),
			EventProperties: []map[string]interface{}{
				props,
			},
		},
	})
	if err != nil {
		return result{Err: err}
	}
	return s.runAnalyticsBody(ctx, client, body)
}

func (s *sessionMixScenario) buildRacePair() ([]byte, []byte, error) {
	index := atomic.AddUint64(&s.counter, 1)
	now := time.Now().Unix()
	stage := analyticsStageByWorker(s.WorkerID)
	userID := fmt.Sprintf("%d", 700000+s.WorkerID)
	sessionID := fmt.Sprintf("mix-race-%d", s.WorkerID)
	runID := fmt.Sprintf("mix-run-%d", index)

	startBody, err := json.Marshal(analyticsPayload{
		Topic:     "projects/kylotonn-wrc-generations/topics/wrc-generations",
		ProjectID: "kylotonn-wrc-generations",
		MessageData: analyticsMessageData{
			EventType:     "Race Start",
			EventDatetime: now,
			UserID:        userID,
			SessionID:     sessionID,
			Platform:      "PC",
			Build:         "1.5.26.0",
			EventID:       fmt.Sprintf("mix-start-%d-%d", s.WorkerID, index),
			EventProperties: []map[string]interface{}{
				{
					"runId":        runID,
					"tryNumber":    "1",
					"gameMode":     "QuickPlay",
					"weather":      "Clear",
					"timeOfDay":    "Noon",
					"rally":        stage.Rally,
					"specialStage": stage.Stage,
					"category":     "WRC",
					"car":          "Ford_Puma",
					"team":         "Ford_Puma_WRC_Greensmith",
				},
			},
		},
	})
	if err != nil {
		return nil, nil, err
	}
	endBody, err := json.Marshal(analyticsPayload{
		Topic:     "projects/kylotonn-wrc-generations/topics/wrc-generations",
		ProjectID: "kylotonn-wrc-generations",
		MessageData: analyticsMessageData{
			EventType:     "Race End",
			EventDatetime: now + 1,
			UserID:        userID,
			SessionID:     sessionID,
			Platform:      "PC",
			Build:         "1.5.26.0",
			EventID:       fmt.Sprintf("mix-end-%d-%d", s.WorkerID, index),
			EventProperties: []map[string]interface{}{
				{
					"runId":            runID,
					"tryNumber":        "1",
					"ending":           "Finish",
					"raceTime":         randomRaceTimeText(s.rng),
					"respawnCount":     "0",
					"totalPenaltyTime": "--'--\"---",
				},
			},
		},
	})
	if err != nil {
		return nil, nil, err
	}
	return startBody, endBody, nil
}

func (s *sessionMixScenario) runAnalyticsBody(ctx context.Context, client *http.Client, body []byte) result {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/v1/analytics", strings.NewReader(string(body)))
	if err != nil {
		return result{Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	return doRequest(client, req, len(body))
}

type leaderboardQueryScenario struct {
	BaseURL      string
	WorkerID     int
	SiteUsername string
	SitePassword string
	RallyCode    string
	StageCode    string
	Category     string
	client       *http.Client
	csrfToken    string
}

func (s *leaderboardQueryScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	if err := s.ensureSiteAuth(ctx, client); err != nil {
		return result{Err: err}, false
	}
	body, err := json.Marshal(map[string]interface{}{
		"rally":    s.RallyCode,
		"stage":    s.StageCode,
		"category": s.Category,
		"limit":    50,
	})
	if err != nil {
		return result{Err: err}, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/api/leaderboards/query", strings.NewReader(string(body)))
	if err != nil {
		return result{Err: err}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", s.csrfToken)
	return doRequest(s.client, req, len(body)), false
}

type userRecordsScenario struct {
	BaseURL      string
	WorkerID     int
	SiteUsername string
	SitePassword string
	client       *http.Client
}

func (s *userRecordsScenario) run(ctx context.Context, client *http.Client) (result, bool) {
	if err := s.ensureSiteAuth(ctx, client); err != nil {
		return result{Err: err}, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/user/records", nil)
	if err != nil {
		return result{Err: err}, false
	}
	start := time.Now()
	resp, err := s.client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return result{Err: err, Latency: latency}, false
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return result{Err: readErr, Latency: latency, StatusCode: resp.StatusCode}, false
	}
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.Path != "/user/records" {
		return result{
			StatusCode: http.StatusConflict,
			Latency:    latency,
			RespBytes:  len(body),
			Err:        fmt.Errorf("user records redirected to %s", resp.Request.URL.Path),
		}, false
	}
	return result{
		StatusCode: resp.StatusCode,
		Latency:    latency,
		RespBytes:  len(body),
	}, false
}

func (s *leaderboardQueryScenario) ensureSiteAuth(ctx context.Context, sharedClient *http.Client) error {
	if s.client != nil && s.csrfToken != "" {
		return nil
	}
	client, err := newCookieHTTPClient(sharedClient)
	if err != nil {
		return err
	}
	if err := siteLogin(ctx, client, s.BaseURL, s.SiteUsername, s.SitePassword); err != nil {
		return err
	}
	csrfToken, err := fetchLeaderboardCSRF(ctx, client, s.BaseURL)
	if err != nil {
		return err
	}
	s.client = client
	s.csrfToken = csrfToken
	return nil
}

func (s *userRecordsScenario) ensureSiteAuth(ctx context.Context, sharedClient *http.Client) error {
	if s.client != nil {
		return nil
	}
	client, err := newCookieHTTPClient(sharedClient)
	if err != nil {
		return err
	}
	if err := siteLogin(ctx, client, s.BaseURL, s.SiteUsername, s.SitePassword); err != nil {
		return err
	}
	s.client = client
	return nil
}

func newCookieHTTPClient(sharedClient *http.Client) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	transport, _ := sharedClient.Transport.(*http.Transport)
	clonedTransport := transport.Clone()
	return &http.Client{
		Timeout:   sharedClient.Timeout,
		Transport: clonedTransport,
		Jar:       jar,
	}, nil
}

func siteLogin(ctx context.Context, client *http.Client, baseURL, username, password string) error {
	body := "username=" + username + "&password=" + password
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/auth/login", strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := doRequest(client, req, len(body))
	if res.Err != nil {
		return res.Err
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("site login failed with status %d", res.StatusCode)
	}
	return nil
}

var csrfTokenPattern = regexp.MustCompile(`"csrf_token":"([^"]+)"`)

func fetchLeaderboardCSRF(ctx context.Context, client *http.Client, baseURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/leaderboards", nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode >= 400 {
		return "", fmt.Errorf("leaderboards page failed with status %d", res.StatusCode)
	}
	matches := csrfTokenPattern.FindSubmatch(body)
	if len(matches) != 2 {
		return "", fmt.Errorf("csrf token not found in leaderboard page")
	}
	return string(matches[1]), nil
}

type analyticsPayload struct {
	Topic       string               `json:"topic"`
	ProjectID   string               `json:"projectId"`
	MessageData analyticsMessageData `json:"messageData"`
}

type analyticsMessageData struct {
	EventType       string                   `json:"event_type"`
	EventDatetime   int64                    `json:"event_datetime"`
	UserID          string                   `json:"user_id"`
	SessionID       string                   `json:"session_id"`
	Platform        string                   `json:"platform"`
	Build           string                   `json:"build"`
	EventID         string                   `json:"event_id"`
	EventProperties []map[string]interface{} `json:"event_properties"`
}

type stageMeta struct {
	Rally string
	Stage string
}

func analyticsStageByWorker(workerID int) stageMeta {
	items := []stageMeta{
		{Rally: "SE", Stage: "NOR"},
		{Rally: "FI", Stage: "HARJU"},
		{Rally: "IT", Stage: "SS2"},
		{Rally: "MC", Stage: "SS1"},
	}
	return items[workerID%len(items)]
}

func randomRaceTimeText(rng *rand.Rand) string {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	minutes := 1 + rng.Intn(3)
	seconds := rng.Intn(60)
	millis := rng.Intn(1000)
	return fmt.Sprintf("%02d'%02d\"%03d", minutes, seconds, millis)
}

func buildJWT(payload map[string]interface{}) (string, error) {
	headerBytes, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(headerBytes) + "." +
		base64.RawURLEncoding.EncodeToString(payloadBytes) + "." +
		base64.RawURLEncoding.EncodeToString([]byte("sig")), nil
}

func doRequest(client *http.Client, req *http.Request, reqBytes int) result {
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return result{Err: err, Latency: latency, ReqBytes: reqBytes}
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return result{Err: readErr, Latency: latency, ReqBytes: reqBytes, StatusCode: resp.StatusCode}
	}
	return result{
		StatusCode: resp.StatusCode,
		Latency:    latency,
		ReqBytes:   reqBytes,
		RespBytes:  len(body),
	}
}

func printSummary(cfg config, report summary) {
	duration := report.FinishTime.Sub(report.StartTime)
	if duration <= 0 {
		duration = cfg.Duration
	}
	sort.Slice(report.Latencies, func(i, j int) bool {
		return report.Latencies[i] < report.Latencies[j]
	})

	fmt.Printf("场景: %s\n", cfg.Scenario)
	fmt.Printf("目标: %s\n", cfg.BaseURL)
	fmt.Printf("并发: %d workers\n", cfg.Workers)
	fmt.Printf("持续: %s\n", duration.Round(time.Millisecond))
	fmt.Printf("请求总数: %d\n", report.Requests)
	fmt.Printf("成功: %d 失败: %d\n", report.Success, report.Failures)
	fmt.Printf("成功率: %.2f%%\n", percent(report.Success, report.Requests))
	fmt.Printf("吞吐: %.2f req/s\n", float64(report.Requests)/duration.Seconds())
	fmt.Printf("平均延迟: %s\n", averageLatency(report.Latencies).Round(time.Millisecond))
	fmt.Printf("P50: %s P95: %s P99: %s\n", percentile(report.Latencies, 0.50).Round(time.Millisecond), percentile(report.Latencies, 0.95).Round(time.Millisecond), percentile(report.Latencies, 0.99).Round(time.Millisecond))
	fmt.Printf("请求带宽: %.2f KB/s 响应带宽: %.2f KB/s\n", float64(report.ReqBytes)/duration.Seconds()/1024, float64(report.RespBytes)/duration.Seconds()/1024)
	if len(report.StatusCodes) > 0 {
		statusCodes := make([]int, 0, len(report.StatusCodes))
		for code := range report.StatusCodes {
			statusCodes = append(statusCodes, code)
		}
		sort.Ints(statusCodes)
		fmt.Print("状态码分布:")
		for _, code := range statusCodes {
			fmt.Printf(" %d=%d", code, report.StatusCodes[code])
		}
		fmt.Println()
	}
	if cfg.PlayerRPS > 0 {
		estimatedPlayers := (float64(report.Requests) / duration.Seconds()) / cfg.PlayerRPS
		fmt.Printf("按每名玩家 %.3f req/s 估算，可承载约 %.1f 名同时活跃玩家\n", cfg.PlayerRPS, estimatedPlayers)
	}
}

func averageLatency(items []time.Duration) time.Duration {
	if len(items) == 0 {
		return 0
	}
	var total time.Duration
	for _, item := range items {
		total += item
	}
	return total / time.Duration(len(items))
}

func percentile(items []time.Duration, p float64) time.Duration {
	if len(items) == 0 {
		return 0
	}
	if p <= 0 {
		return items[0]
	}
	if p >= 1 {
		return items[len(items)-1]
	}
	index := int(math.Ceil(float64(len(items))*p)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(items) {
		index = len(items) - 1
	}
	return items[index]
}

func percent(numerator, denominator int64) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator) * 100
}
