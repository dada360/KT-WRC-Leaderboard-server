package app

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func hostGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		host := normalizeHost(c.Request.Host)
		// CDN 回源请求的 Host 是 CloudFront 分配的域名，不在 supportedHosts 里；
		// 带有效回源密钥的请求放行（密钥本身已经在 HTTP 监听外层校验过一次）。
		if !isAllowedHost(host) && !cdnOriginRequest(c) {
			c.AbortWithStatusJSON(404, gin.H{
				"status":      404,
				"status_text": "NOT_FOUND",
				"msg":         "unsupported host",
				"date":        time.Now().Unix(),
				"data":        gin.H{},
			})
			return
		}
		c.Next()
	}
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.Contains(host, "]") {
		end := strings.Index(host, "]")
		return host[1:end]
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		return parsedHost
	}
	return host
}

func isAllowedHost(host string) bool {
	if _, ok := supportedHosts[host]; ok {
		return true
	}
	return net.ParseIP(host) != nil
}

func ipWhitelistGuard(srv *server, legacyPath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !enableIPWhitelistCheck {
			c.Next()
			return
		}
		clientIP, err := extractClientIP(c.Request.RemoteAddr)
		if err != nil {
			if !wantsJSON(c) && !isAPIPath(c.FullPath(), c.Request.URL.Path) {
				renderHTMLTemplate(c, whitelistBlockedPage, whitelistBlockedPageData{
					Title:    "访问受限",
					ClientIP: strings.TrimSpace(c.Request.RemoteAddr),
					Message:  "无法识别当前访问地址",
				})
				c.Abort()
				return
			}
			c.AbortWithStatusJSON(403, gin.H{
				"status":      403,
				"status_text": "FORBIDDEN",
				"msg":         "unable to resolve client ip",
				"date":        time.Now().Unix(),
				"data":        gin.H{},
			})
			return
		}

		allowed, err := checkIPAllowed(srv, legacyPath, clientIP)
		if err != nil {
			c.AbortWithStatusJSON(500, gin.H{
				"status":      500,
				"status_text": "WHITELIST_ERROR",
				"msg":         err.Error(),
				"date":        time.Now().Unix(),
				"data":        gin.H{},
			})
			return
		}

		if !allowed {
			c.Set(skipRequestLogContextKey, true)
			if blocked, remaining := ipAccessBlockStatus(srv, clientIP.String()); blocked {
				writeTemporarilyBlockedResponse(c, clientIP.String(), remaining)
				c.Abort()
				return
			}

			blocked, remaining, count, triggered := recordDeniedIPAccess(srv, clientIP.String())
			if triggered {
				log.Printf("temporarily blocked non-whitelist ip=%s count=%d window=%s duration=%s", clientIP.String(), count, nonWhitelistObserveWindow, nonWhitelistBlockDuration)
			}
			if blocked {
				writeTemporarilyBlockedResponse(c, clientIP.String(), remaining)
				c.Abort()
				return
			}

			if !wantsJSON(c) && !isAPIPath(c.FullPath(), c.Request.URL.Path) {
				renderHTMLTemplate(c, whitelistBlockedPage, whitelistBlockedPageData{
					Title:    "访问受限",
					ClientIP: clientIP.String(),
					Message:  fmt.Sprintf("IP %s 不在白名单中", clientIP.String()),
				})
				c.Abort()
				return
			}
			c.AbortWithStatusJSON(403, gin.H{
				"status":      403,
				"status_text": "FORBIDDEN",
				"msg":         fmt.Sprintf("ip %s 不在白名单中", clientIP.String()),
				"date":        time.Now().Unix(),
				"data":        gin.H{},
			})
			return
		}

		c.Next()
	}
}

func userAgentGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isAPIPath(c.FullPath(), c.Request.URL.Path) {
			c.Next()
			return
		}
		// CloudFront 回源的 UA 不是游戏客户端，带回源密钥的请求豁免。
		if cdnOriginRequest(c) {
			c.Next()
			return
		}
		if strings.TrimSpace(c.GetHeader("User-Agent")) != requiredUserAgent {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		c.Next()
	}
}

func apiMethodGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isAPIPath(c.FullPath(), c.Request.URL.Path) {
			c.Next()
			return
		}
		path := strings.TrimSpace(c.Request.URL.Path)
		if strings.HasPrefix(path, "/wrc11/prod/attachments/") || strings.HasPrefix(path, "/download/car-state/") {
			c.Next()
			return
		}
		if c.Request.Method != http.MethodPost {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		c.Next()
	}
}

func ipAccessBlockStatus(srv *server, ip string) (bool, time.Duration) {
	if srv == nil || srv.ipAccessGuard == nil {
		return false, 0
	}
	return srv.ipAccessGuard.status(strings.TrimSpace(ip))
}

func recordDeniedIPAccess(srv *server, ip string) (bool, time.Duration, int, bool) {
	if srv == nil || srv.ipAccessGuard == nil {
		return false, 0, 0, false
	}
	return srv.ipAccessGuard.recordDenied(strings.TrimSpace(ip))
}

func writeTemporarilyBlockedResponse(c *gin.Context, ip string, remaining time.Duration) {
	message := temporaryIPBlockMessage(ip, remaining)
	if !wantsJSON(c) && !isAPIPath(c.FullPath(), c.Request.URL.Path) {
		c.Data(403, "text/plain; charset=utf-8", []byte(message))
		return
	}

	c.AbortWithStatusJSON(403, gin.H{
		"status":      403,
		"status_text": "TEMP_IP_BLOCKED",
		"msg":         message,
		"date":        time.Now().Unix(),
		"data":        gin.H{},
	})
}

func temporaryIPBlockMessage(ip string, remaining time.Duration) string {
	if remaining <= 0 {
		return fmt.Sprintf("ip %s 访问过于频繁，已被临时封禁", ip)
	}

	minutes := int((remaining + time.Minute - 1) / time.Minute)
	return fmt.Sprintf("ip %s 访问过于频繁，已被临时封禁，请在 %d 分钟后重试", ip, minutes)
}

func checkIPAllowed(srv *server, legacyPath string, clientIP net.IP) (bool, error) {
	if srv != nil && srv.whitelist != nil {
		allowed, err := srv.whitelist.Allowed(clientIP)
		if err == nil {
			return allowed, nil
		}
	}
	return isIPAllowed(legacyPath, clientIP)
}

func extractClientIP(remoteAddr string) (net.IP, error) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return nil, fmt.Errorf("invalid remote address: %s", remoteAddr)
	}
	return ip, nil
}

func isIPAllowed(path string, clientIP net.IP) (bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read whitelist file %s: %w", path, err)
	}

	lines := strings.Split(string(content), "\n")
	validRules := 0
	for index, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		if strings.Contains(line, "/") {
			_, network, parseErr := net.ParseCIDR(line)
			if parseErr != nil {
				return false, fmt.Errorf("invalid whitelist rule on line %d: %s", index+1, line)
			}
			validRules++
			if network.Contains(clientIP) {
				return true, nil
			}
			continue
		}

		allowedIP := net.ParseIP(line)
		if allowedIP == nil {
			return false, fmt.Errorf("invalid whitelist rule on line %d: %s", index+1, line)
		}
		validRules++
		if allowedIP.Equal(clientIP) {
			return true, nil
		}
	}

	if validRules == 0 {
		return false, fmt.Errorf("whitelist file %s has no valid entries", path)
	}
	return false, nil
}
