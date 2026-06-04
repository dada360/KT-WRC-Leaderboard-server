package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const skipRequestLogContextKey = "skip_request_log"
const ctxNickname = "ctx_nickname"
const ctxLogExtra = "ctx_log_extra"

var printPaths = map[string]bool{
	"/wrc11/prod/users/login":                true,
	"/wrc11/prod/challenges/getallchallenges":   true,
	"/wrc11/prod/challenges/startplayertry":     true,
	"/wrc11/prod/challenges/endplayertry":       true,
	"/wrc11/prod/challenges/finishspecialnotice": true,
	"/wrc11/prod/ranking/scoreisbetter":   true,
	"/wrc11/prod/ranking/scorepost":       true,
	"/wrc11/prod/ranking/scoreget":        true,
}

func requestLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		raw := c.Request.URL.Path
		path := strings.ToLower(strings.TrimSpace(raw))
		if !printPaths[path] {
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
		_, _ = fmt.Fprintf(
			os.Stdout,
			"%s %s %s %s %s%s\n",
			c.ClientIP(),
			nickname,
			time.Since(start).Round(time.Millisecond),
			c.Request.Method,
			raw,
			extra,
		)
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
