package app

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const skipRequestLogContextKey = "skip_request_log"
const ctxNickname = "ctx_nickname"
const ctxLogExtra = "ctx_log_extra"

var printPaths = map[string]bool{
	"/wrc11/prod/users/login":                    true,
	"/wrc11/prod/challenges/getallchallenges":    true,
	"/wrc11/prod/challenges/startplayertry":      true,
	"/wrc11/prod/challenges/endplayertry":        true,
	"/wrc11/prod/challenges/finishspecialnotice": true,
	"/wrc11/prod/ranking/scoreisbetter":          true,
	"/wrc11/prod/ranking/scorepost":              true,
	"/wrc11/prod/ranking/scoreget":               true,
}

var logAllRequests = os.Getenv("WRC_LOG_ALL") != ""

func requestLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		raw := c.Request.URL.Path
		path := strings.ToLower(strings.TrimSpace(raw))
		status := c.Writer.Status()
		isLivery := strings.HasPrefix(path, "/wrc11/prod/liveries") ||
			strings.HasPrefix(path, "/liveryeditor/") ||
			strings.HasPrefix(path, "/liveries/") ||
			strings.HasPrefix(path, "/wrc11/prod/stickers")
		if logAllRequests && path != "/v1/analytics" && path != "/favicon.ico" {
			isLivery = true
		}
		if !printPaths[path] && !isLivery && status < 400 {
			return
		}

		nickname := "?"
		if v, ok := c.Get(ctxNickname); ok {
			if s, ok := v.(string); ok && s != "" {
				nickname = s
			}
		}
		extra := ""
		if v, ok := c.Get(ctxLogExtra); ok {
			if s, ok := v.(string); ok {
				extra = " " + s
			}
		}
		line := fmt.Sprintf(
			"%s %s %s %s %s%s status=%d",
			c.ClientIP(),
			nickname,
			time.Since(start).Round(time.Millisecond),
			c.Request.Method,
			raw,
			extra,
			status,
		)
		_, _ = fmt.Fprintln(os.Stdout, line)
		if isLivery || status >= 400 {
			log.Println(line)
		}
	}
}

func shouldPrintRequestToConsole(path string) bool {
	path = strings.ToLower(strings.TrimSpace(path))
	if path == "" || path == "/v1/analytics" {
		return false
	}
	if strings.HasPrefix(path, "/wrc11/") || strings.HasPrefix(path, "/admin/") {
		return true
	}
	return false
}
