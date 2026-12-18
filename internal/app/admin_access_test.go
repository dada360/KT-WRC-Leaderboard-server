package app

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseAdminAccess(t *testing.T) {
	list, err := parseAdminAccess("")
	if err != nil || !list.empty() {
		t.Fatalf("empty spec should be empty list, err=%v", err)
	}

	list, err = parseAdminAccess("203.0.113.9, 10.1.0.0/16 ,2001:db8::1")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(list.nets) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(list.nets))
	}
	if !list.allowed(net.ParseIP("203.0.113.9")) {
		t.Fatalf("bare IP should be allowed")
	}
	if !list.allowed(net.ParseIP("10.1.2.3")) {
		t.Fatalf("CIDR should be allowed")
	}
	if !list.allowed(net.ParseIP("2001:db8::1")) {
		t.Fatalf("IPv6 should be allowed")
	}
	if list.allowed(net.ParseIP("8.8.8.8")) {
		t.Fatalf("unlisted IP should be denied")
	}

	if _, err := parseAdminAccess("not-an-ip"); err == nil {
		t.Fatalf("invalid spec should return error")
	}
	if _, err := parseAdminAccess("10.0.0.0/33"); err == nil {
		t.Fatalf("invalid CIDR should return error")
	}
}

func TestAdminAccessAlwaysAllowsLoopback(t *testing.T) {
	list, err := parseAdminAccess("203.0.113.9")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !list.allowed(net.ParseIP("127.0.0.1")) || !list.allowed(net.ParseIP("::1")) {
		t.Fatalf("loopback should always be allowed")
	}
}

func TestAdminRequiresAllowlistedIP(t *testing.T) {
	srv := newTestServer(t)
	router := newRouter(srv)

	// 默认只允许本机。
	recorder := performBodyRequest(router, http.MethodGet, "/admin/rotation", "", "", "127.0.0.1:12345")
	if recorder.Code != http.StatusOK {
		t.Fatalf("loopback should be allowed, got %d", recorder.Code)
	}
	recorder = performBodyRequest(router, http.MethodGet, "/admin/rotation", "", "", "203.0.113.9:54321")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("remote IP should be forbidden by default, got %d", recorder.Code)
	}

	// 伪造 X-Forwarded-For 不能绕过（只看 RemoteAddr）。
	spoofReq := httptest.NewRequest(http.MethodGet, "/admin/rotation", nil)
	spoofReq.RemoteAddr = "8.8.8.8:54321"
	spoofReq.Host = "127.0.0.1"
	spoofReq.Header.Set("Accept", "application/json")
	spoofReq.Header.Set("X-Forwarded-For", "127.0.0.1")
	spoofRec := httptest.NewRecorder()
	router.ServeHTTP(spoofRec, spoofReq)
	if spoofRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed XFF should not bypass, got %d", spoofRec.Code)
	}

	// 配置白名单后放行。
	list, err := parseAdminAccess("203.0.113.9")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	srv.adminAllow = list
	router = newRouter(srv)
	recorder = performBodyRequest(router, http.MethodGet, "/admin/rotation", "", "", "203.0.113.9:54321")
	if recorder.Code != http.StatusOK {
		t.Fatalf("allowlisted IP should be allowed, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = performBodyRequest(router, http.MethodGet, "/admin/rotation", "", "", "198.51.100.7:54321")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("other IP should still be forbidden, got %d", recorder.Code)
	}
}
