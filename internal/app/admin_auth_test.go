package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	testAdminPassword = "test-admin-password"
	testAdminToken    = "test-admin-token"
)

var testAdminPasswordHash = func() string {
	hash, err := bcrypt.GenerateFromPassword([]byte(testAdminPassword), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}()

func newTestAdminAuth(t *testing.T) *adminAuth {
	t.Helper()
	auth := newAdminAuth(testAdminPasswordHash)
	auth.tokens[adminTokenDigest(testAdminToken)] = time.Now().Add(auth.ttl)
	return auth
}

func serveAdminRequest(router http.Handler, method, path, body, contentType, accept, remoteAddr string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.Host = "127.0.0.1"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func findResponseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func loginAdminJSON(t *testing.T, router http.Handler, remoteAddr string) (string, *httptest.ResponseRecorder) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"password": testAdminPassword})
	rec := serveAdminRequest(router, http.MethodPost, "/admin/login", string(body), "application/json", "application/json", remoteAddr, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Token     string `json:"token"`
			ExpiresIn int    `json:"expires_in"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse admin login response: %v body=%s", err, rec.Body.String())
	}
	if resp.Data.Token == "" {
		t.Fatalf("empty admin token")
	}
	if resp.Data.ExpiresIn != int(adminSessionTTL.Seconds()) {
		t.Fatalf("unexpected expires_in=%d", resp.Data.ExpiresIn)
	}
	return resp.Data.Token, rec
}

func TestAdminAuthRequiresLoginFromAnyIP(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	// 未登录，任意来源 IP 都进不了后台：页面跳登录页，接口返回 401。
	page := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "text/html", "203.0.113.9:54321", nil)
	if page.Code != http.StatusSeeOther || page.Header().Get("Location") != adminLoginPath {
		t.Fatalf("unauthenticated page should redirect to login, got %d location=%q", page.Code, page.Header().Get("Location"))
	}
	api := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "application/json", "203.0.113.9:54321", nil)
	if api.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated api should be 401, got %d", api.Code)
	}
	post := serveAdminRequest(router, http.MethodPost, "/admin/rotation/settings", "enabled=1", "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", nil)
	if post.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST should be 401, got %d", post.Code)
	}

	// 登录后 token 可跨 IP 使用（不再受来源 IP 限制）。
	token, _ := loginAdminJSON(t, router, "203.0.113.9:54321")
	authReq := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "application/json", "198.51.100.77:1111", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
	})
	if authReq.Code != http.StatusOK {
		t.Fatalf("valid bearer token from another IP should be allowed, got %d body=%s", authReq.Code, authReq.Body.String())
	}
}

func TestAdminLoginFormSetsCookieAndLogoutRevokes(t *testing.T) {
	srv := newTestServer(t)
	srv.adminAuth = newAdminAuth(testAdminPasswordHash)
	router := newRouter(srv)

	// 错误密码不发放凭证。
	wrong := serveAdminRequest(router, http.MethodPost, "/admin/login", "password=wrong", "application/x-www-form-urlencoded", "text/html", "203.0.113.9:54321", nil)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status=%d", wrong.Code)
	}
	if cookie := findResponseCookie(wrong, adminCookieName); cookie != nil {
		t.Fatalf("wrong password should not set cookie")
	}

	// 正确密码：表单登录 303 跳转并种 HttpOnly/Secure/SameSite=Strict Cookie。
	login := serveAdminRequest(router, http.MethodPost, "/admin/login", "password="+testAdminPassword, "application/x-www-form-urlencoded", "text/html", "203.0.113.9:54321", nil)
	if login.Code != http.StatusSeeOther || login.Header().Get("Location") != adminDefaultTarget {
		t.Fatalf("form login status=%d location=%q body=%s", login.Code, login.Header().Get("Location"), login.Body.String())
	}
	cookie := findResponseCookie(login, adminCookieName)
	if cookie == nil || cookie.Value == "" {
		t.Fatalf("form login should set admin cookie")
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != int(adminSessionTTL.Seconds()) {
		t.Fatalf("unexpected cookie flags: %+v", cookie)
	}

	// Cookie 可从任意来源 IP 访问后台。
	page := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "text/html", "203.0.113.10:2222", func(req *http.Request) {
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: cookie.Value})
	})
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "退出登录") {
		t.Fatalf("cookie auth page status=%d body=%s", page.Code, page.Body.String())
	}

	// 退出登录后旧 token 立即失效。
	logout := serveAdminRequest(router, http.MethodPost, "/admin/logout", "", "", "application/json", "203.0.113.10:2222", func(req *http.Request) {
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: cookie.Value})
	})
	if logout.Code != http.StatusOK {
		t.Fatalf("logout status=%d", logout.Code)
	}
	after := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "application/json", "203.0.113.10:2222", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+cookie.Value)
	})
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("logged out token should be revoked, got %d", after.Code)
	}
}

func TestAdminTokenExpiresAfterThreeDays(t *testing.T) {
	srv := newTestServer(t)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	auth := newAdminAuth(testAdminPasswordHash)
	auth.now = func() time.Time { return now }
	srv.adminAuth = auth
	router := newRouter(srv)

	token, _ := loginAdminJSON(t, router, "203.0.113.9:54321")
	// 3 天内仍有效。
	now = now.Add(adminSessionTTL - time.Second)
	ok := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "application/json", "203.0.113.9:54321", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
	})
	if ok.Code != http.StatusOK {
		t.Fatalf("token before expiry should be valid, got %d", ok.Code)
	}
	// 满 3 天即过期。
	now = now.Add(2 * time.Second)
	expired := serveAdminRequest(router, http.MethodGet, "/admin/rotation", "", "", "application/json", "203.0.113.9:54321", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
	})
	if expired.Code != http.StatusUnauthorized {
		t.Fatalf("expired token should be 401, got %d", expired.Code)
	}
}

func TestAdminTokenIsMemoryOnlyAndLostOnRestart(t *testing.T) {
	auth1 := newAdminAuth(testAdminPasswordHash)
	token, _, err := auth1.createToken()
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	if !auth1.validateToken(token) {
		t.Fatalf("token should be valid in same instance")
	}
	// 模拟进程重启：新的 adminAuth 实例没有任何历史 token。
	auth2 := newAdminAuth(testAdminPasswordHash)
	if auth2.validateToken(token) {
		t.Fatalf("token must not survive process restart")
	}
}

func TestAdminLoginRateLimit(t *testing.T) {
	srv := newTestServer(t)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	auth := newAdminAuth(testAdminPasswordHash)
	auth.now = func() time.Time { return now }
	srv.adminAuth = auth
	router := newRouter(srv)

	for i := 0; i < adminLoginMaxFailures; i++ {
		rec := serveAdminRequest(router, http.MethodPost, "/admin/login", "password=bad", "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d", i+1, rec.Code)
		}
	}
	locked := serveAdminRequest(router, http.MethodPost, "/admin/login", "password="+testAdminPassword, "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", nil)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("locked IP should be 429 even with correct password, got %d", locked.Code)
	}
	// 其他 IP 不受影响。
	other := serveAdminRequest(router, http.MethodPost, "/admin/login", "password="+testAdminPassword, "application/x-www-form-urlencoded", "application/json", "198.51.100.8:1234", nil)
	if other.Code != http.StatusOK {
		t.Fatalf("other IP should still login, got %d", other.Code)
	}
	// 锁定到期后恢复。
	now = now.Add(adminLoginLockDuration + time.Second)
	recovered := serveAdminRequest(router, http.MethodPost, "/admin/login", "password="+testAdminPassword, "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", nil)
	if recovered.Code != http.StatusOK {
		t.Fatalf("lock should expire, got %d body=%s", recovered.Code, recovered.Body.String())
	}
}

func TestAdminCookieAuthRejectsCrossSitePost(t *testing.T) {
	srv := newTestServer(t)
	srv.adminAuth = newAdminAuth(testAdminPasswordHash)
	router := newRouter(srv)
	token, _ := loginAdminJSON(t, router, "203.0.113.9:54321")

	form := "enabled=1&rally_id=3&weather=1&time_of_day=2"
	cross := serveAdminRequest(router, http.MethodPost, "/admin/rotation/settings", form, "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", func(req *http.Request) {
		req.Header.Set("Cookie", adminCookieName+"="+token)
		req.Header.Set("Origin", "https://evil.example")
	})
	if cross.Code != http.StatusForbidden {
		t.Fatalf("cross-site cookie POST should be forbidden, got %d body=%s", cross.Code, cross.Body.String())
	}

	same := serveAdminRequest(router, http.MethodPost, "/admin/rotation/settings", form, "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", func(req *http.Request) {
		req.Header.Set("Cookie", adminCookieName+"="+token)
		req.Header.Set("Origin", "http://127.0.0.1")
	})
	if same.Code != http.StatusOK {
		t.Fatalf("same-origin cookie POST should pass, got %d body=%s", same.Code, same.Body.String())
	}

	// Bearer token 不受浏览器 CSRF 影响，跨站 Origin 也不拦。
	bearer := serveAdminRequest(router, http.MethodPost, "/admin/rotation/settings", form, "application/x-www-form-urlencoded", "application/json", "203.0.113.9:54321", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Origin", "https://evil.example")
	})
	if bearer.Code != http.StatusOK {
		t.Fatalf("bearer POST should not be blocked by origin check, got %d", bearer.Code)
	}
}

func TestAdminLoginDisabledWhenNoPasswordConfigured(t *testing.T) {
	srv := newTestServer(t)
	srv.adminAuth = newAdminAuth("")
	router := newRouter(srv)

	page := serveAdminRequest(router, http.MethodGet, "/admin/login", "", "", "text/html", "127.0.0.1:1234", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "尚未配置管理员密码") {
		t.Fatalf("unconfigured login page status=%d body=%s", page.Code, page.Body.String())
	}
	attempt := serveAdminRequest(router, http.MethodPost, "/admin/login", "password=anything", "application/x-www-form-urlencoded", "application/json", "127.0.0.1:1234", nil)
	if attempt.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured login should be 503, got %d", attempt.Code)
	}
}
