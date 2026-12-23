package app

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const (
	adminPasswordHashEnv = "ADMIN_PASSWORD_HASH"
	adminPasswordEnv     = "ADMIN_PASSWORD"

	adminSessionTTL    = 72 * time.Hour
	adminCookieName    = "wrcg_admin"
	adminCookiePath    = "/admin"
	adminLoginPath     = "/admin/login"
	adminDefaultTarget = "/admin/rotation"

	adminLoginMaxFailures   = 5
	adminLoginFailureWindow = 15 * time.Minute
	adminLoginLockDuration  = 15 * time.Minute
)

// adminAuth 管理后台登录鉴权。密码只保存 bcrypt 哈希；token 只存在内存中，
// 进程重启即全部失效（不落库、不写文件）。
type adminAuth struct {
	mu           sync.Mutex
	passwordHash []byte
	ttl          time.Duration
	now          func() time.Time
	tokens       map[string]time.Time // SHA-256(token) -> 过期时间
	attempts     map[string]*adminLoginAttempt
}

type adminLoginAttempt struct {
	failures     int
	firstFailure time.Time
	lockedUntil  time.Time
}

func newAdminAuth(passwordHash string) *adminAuth {
	return &adminAuth{
		passwordHash: []byte(strings.TrimSpace(passwordHash)),
		ttl:          adminSessionTTL,
		now:          time.Now,
		tokens:       make(map[string]time.Time),
		attempts:     make(map[string]*adminLoginAttempt),
	}
}

// newAdminAuthFromEnv 读取管理员密码哈希（优先 ADMIN_PASSWORD_HASH，bcrypt），
// 兼容直接设置明文 ADMIN_PASSWORD（仅作兜底，启动时转成 bcrypt 哈希）。
func newAdminAuthFromEnv() (*adminAuth, error) {
	hash := strings.TrimSpace(os.Getenv(adminPasswordHashEnv))
	plain := os.Getenv(adminPasswordEnv)
	if hash == "" && plain != "" {
		generated, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("生成 ADMIN_PASSWORD bcrypt 哈希失败: %w", err)
		}
		hash = string(generated)
		log.Printf("管理后台使用 ADMIN_PASSWORD 环境变量（建议改用 ADMIN_PASSWORD_HASH 凭据文件）")
	}
	if hash != "" {
		if _, err := bcrypt.Cost([]byte(hash)); err != nil {
			return nil, fmt.Errorf("ADMIN_PASSWORD_HASH 不是有效的 bcrypt 哈希: %w", err)
		}
	}
	return newAdminAuth(hash), nil
}

func (a *adminAuth) configured() bool {
	return a != nil && len(a.passwordHash) > 0
}

func (a *adminAuth) verifyPassword(password string) bool {
	if !a.configured() || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword(a.passwordHash, []byte(password)) == nil
}

func adminTokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *adminAuth) createToken() (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := a.now()
	expiresAt := now.Add(a.ttl)

	a.mu.Lock()
	defer a.mu.Unlock()
	for key, expires := range a.tokens {
		if !expires.After(now) {
			delete(a.tokens, key)
		}
	}
	a.tokens[adminTokenDigest(token)] = expiresAt
	return token, expiresAt, nil
}

func (a *adminAuth) validateToken(token string) bool {
	if a == nil || token == "" {
		return false
	}
	key := adminTokenDigest(token)
	a.mu.Lock()
	defer a.mu.Unlock()
	expiresAt, ok := a.tokens[key]
	if !ok {
		return false
	}
	if !a.now().Before(expiresAt) {
		delete(a.tokens, key)
		return false
	}
	return true
}

func (a *adminAuth) revokeToken(token string) {
	if a == nil || token == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tokens, adminTokenDigest(token))
}

func (a *adminAuth) lockRemaining(ip string) time.Duration {
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.attempts[ip]
	if rec == nil {
		return 0
	}
	now := a.now()
	if rec.lockedUntil.After(now) {
		return rec.lockedUntil.Sub(now)
	}
	if !rec.lockedUntil.IsZero() || now.Sub(rec.firstFailure) > adminLoginFailureWindow {
		delete(a.attempts, ip)
	}
	return 0
}

func (a *adminAuth) recordLoginFailure(ip string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	rec := a.attempts[ip]
	if rec == nil || now.Sub(rec.firstFailure) > adminLoginFailureWindow || (!rec.lockedUntil.IsZero() && !rec.lockedUntil.After(now)) {
		rec = &adminLoginAttempt{firstFailure: now}
		a.attempts[ip] = rec
	}
	rec.failures++
	if rec.failures >= adminLoginMaxFailures {
		rec.failures = 0
		rec.firstFailure = now
		rec.lockedUntil = now.Add(adminLoginLockDuration)
	}
	if len(a.attempts) > 2048 {
		for key, item := range a.attempts {
			if !item.lockedUntil.After(now) && now.Sub(item.firstFailure) > adminLoginFailureWindow {
				delete(a.attempts, key)
			}
		}
	}
}

func (a *adminAuth) clearLoginFailures(ip string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.attempts, ip)
}

// adminTokenFromRequest 优先取 Authorization: Bearer，其次取后台 Cookie。
// 第二个返回值表示凭证是否来自 Cookie（只有 Cookie 鉴权才需要 CSRF 同源校验）。
func adminTokenFromRequest(c *gin.Context) (string, bool) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(header) > len("Bearer ") && strings.EqualFold(header[:len("Bearer ")], "Bearer ") {
		if token := strings.TrimSpace(header[len("Bearer "):]); token != "" {
			return token, false
		}
	}
	if cookie, err := c.Request.Cookie(adminCookieName); err == nil {
		if token := strings.TrimSpace(cookie.Value); token != "" {
			return token, true
		}
	}
	return "", false
}

func isUnsafeHTTPMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

// adminSameOrigin 校验浏览器的 Origin（没有则看 Referer）与当前 Host 一致，
// 防止后台 Cookie 鉴权下的跨站请求伪造。非浏览器请求（两者都没有）放行。
func adminSameOrigin(c *gin.Context) bool {
	raw := strings.TrimSpace(c.GetHeader("Origin"))
	if raw == "" {
		raw = strings.TrimSpace(c.GetHeader("Referer"))
	}
	if raw == "" {
		return true
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, c.Request.Host)
}

func setAdminCookie(c *gin.Context, token string, expiresAt time.Time, maxAgeSeconds int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    token,
		Path:     adminCookiePath,
		Expires:  expiresAt,
		MaxAge:   maxAgeSeconds,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

func clearAdminCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     adminCookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

func requireAdminAuth(auth *adminAuth) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		token, fromCookie := adminTokenFromRequest(c)
		if !auth.validateToken(token) {
			if wantsJSON(c) || isUnsafeHTTPMethod(c.Request.Method) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, apiResponse{
					Status:     http.StatusUnauthorized,
					StatusText: "UNAUTHORIZED",
					Msg:        "管理后台登录已失效，请重新登录",
					Date:       nowUnix(),
					Data:       gin.H{},
				})
			} else {
				c.Redirect(http.StatusSeeOther, adminLoginPath)
				c.Abort()
			}
			return
		}
		if fromCookie && isUnsafeHTTPMethod(c.Request.Method) && !adminSameOrigin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, apiResponse{
				Status:     http.StatusForbidden,
				StatusText: "FORBIDDEN",
				Msg:        "跨站请求被拒绝",
				Date:       nowUnix(),
				Data:       gin.H{},
			})
			return
		}
		c.Next()
	}
}

func safeAdminNext(next string) string {
	next = strings.TrimSpace(next)
	if !strings.HasPrefix(next, "/admin/") || strings.HasPrefix(next, "//") ||
		strings.ContainsAny(next, "\r\n") ||
		strings.HasPrefix(next, "/admin/login") || strings.HasPrefix(next, "/admin/logout") {
		return adminDefaultTarget
	}
	return next
}

func adminClientIP(remoteAddr string) string {
	ip, err := extractClientIP(remoteAddr)
	if err != nil {
		return "unknown"
	}
	return ip.String()
}

func (s *server) renderAdminLogin(c *gin.Context, status int, message, next string) {
	var buf bytes.Buffer
	data := adminLoginPageData{
		Error:      message,
		Next:       safeAdminNext(next),
		Configured: s.adminAuth != nil && s.adminAuth.configured(),
	}
	if err := adminLoginPage.Execute(&buf, data); err != nil {
		c.String(http.StatusInternalServerError, "template error: %v", err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}

func (s *server) handleAdminIndex(c *gin.Context) {
	c.Redirect(http.StatusSeeOther, adminDefaultTarget)
}

func (s *server) handleAdminLoginPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if token, _ := adminTokenFromRequest(c); s.adminAuth.validateToken(token) {
		c.Redirect(http.StatusSeeOther, adminDefaultTarget)
		return
	}
	s.renderAdminLogin(c, http.StatusOK, "", c.Query("next"))
}

func (s *server) handleAdminLoginSubmit(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ip := adminClientIP(c.Request.RemoteAddr)

	if s.adminAuth == nil || !s.adminAuth.configured() {
		msg := "管理后台尚未配置管理员密码（ADMIN_PASSWORD_HASH）"
		if wantsJSON(c) {
			c.JSON(http.StatusServiceUnavailable, apiResponse{Status: http.StatusServiceUnavailable, StatusText: "ADMIN_AUTH_UNCONFIGURED", Msg: msg, Date: nowUnix(), Data: gin.H{}})
			return
		}
		s.renderAdminLogin(c, http.StatusServiceUnavailable, msg, c.PostForm("next"))
		return
	}

	if remaining := s.adminAuth.lockRemaining(ip); remaining > 0 {
		minutes := int((remaining + time.Minute - 1) / time.Minute)
		msg := fmt.Sprintf("密码尝试次数过多，请在 %d 分钟后重试", minutes)
		if wantsJSON(c) {
			c.JSON(http.StatusTooManyRequests, apiResponse{Status: http.StatusTooManyRequests, StatusText: "TOO_MANY_REQUESTS", Msg: msg, Date: nowUnix(), Data: gin.H{}})
			return
		}
		s.renderAdminLogin(c, http.StatusTooManyRequests, msg, "")
		return
	}

	var password, next string
	if strings.Contains(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
		var payload struct {
			Password string `json:"password"`
			Next     string `json:"next"`
		}
		if err := c.ShouldBindJSON(&payload); err == nil {
			password = payload.Password
			next = payload.Next
		}
	} else {
		password = c.PostForm("password")
		next = c.PostForm("next")
	}
	if next == "" {
		next = c.Query("next")
	}
	next = safeAdminNext(next)

	if password == "" || len(password) > 1024 {
		msg := "请输入管理密码"
		if wantsJSON(c) {
			c.JSON(http.StatusBadRequest, apiResponse{Status: http.StatusBadRequest, StatusText: "BAD_REQUEST", Msg: msg, Date: nowUnix(), Data: gin.H{}})
			return
		}
		s.renderAdminLogin(c, http.StatusBadRequest, msg, next)
		return
	}

	if !s.adminAuth.verifyPassword(password) {
		s.adminAuth.recordLoginFailure(ip)
		log.Printf("admin login failed ip=%s", ip)
		msg := "密码错误"
		if wantsJSON(c) {
			c.JSON(http.StatusUnauthorized, apiResponse{Status: http.StatusUnauthorized, StatusText: "UNAUTHORIZED", Msg: msg, Date: nowUnix(), Data: gin.H{}})
			return
		}
		s.renderAdminLogin(c, http.StatusUnauthorized, msg, next)
		return
	}

	s.adminAuth.clearLoginFailures(ip)
	token, expiresAt, err := s.adminAuth.createToken()
	if err != nil {
		log.Printf("admin login token create failed: %v", err)
		c.JSON(http.StatusInternalServerError, apiResponse{Status: http.StatusInternalServerError, StatusText: "INTERNAL_ERROR", Msg: "生成登录凭证失败", Date: nowUnix(), Data: gin.H{}})
		return
	}
	maxAge := int(s.adminAuth.ttl / time.Second)
	setAdminCookie(c, token, expiresAt, maxAge)
	log.Printf("admin login ok ip=%s expires=%s", ip, expiresAt.Format(time.RFC3339))

	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{
			Status:     0,
			StatusText: "OK",
			Date:       nowUnix(),
			Data: gin.H{
				"token":      token,
				"expires_at": expiresAt.Unix(),
				"expires_in": maxAge,
			},
		})
		return
	}
	c.Redirect(http.StatusSeeOther, next)
}

func (s *server) handleAdminLogout(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	token, fromCookie := adminTokenFromRequest(c)
	if fromCookie && isUnsafeHTTPMethod(c.Request.Method) && !adminSameOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, apiResponse{Status: http.StatusForbidden, StatusText: "FORBIDDEN", Msg: "跨站请求被拒绝", Date: nowUnix(), Data: gin.H{}})
		return
	}
	if token != "" {
		s.adminAuth.revokeToken(token)
	}
	clearAdminCookie(c)
	log.Printf("admin logout ip=%s", adminClientIP(c.Request.RemoteAddr))
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{}})
		return
	}
	c.Redirect(http.StatusSeeOther, adminLoginPath)
}
