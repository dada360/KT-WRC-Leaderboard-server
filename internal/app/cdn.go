package app

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// CDN 接入（CloudFront）配置，全部通过环境变量控制，留空 = 保持旧行为（直连源站）：
//
//	CDN_BASE_URL      素材下载前缀，如 https://dXXXX.cloudfront.net。
//	                  只影响 GET 素材 URL（涂装/贴纸/幽灵车/car-state）的下发，
//	                  API 响应的其余字段仍按请求 Host 生成。留空 = 不走 CDN。
//	CDN_ORIGIN_ADDR   CDN 回源监听地址（HTTP 明文，如 :28068）。留空 = 不开。
//	CDN_ORIGIN_SECRET 回源共享密钥；开启 CDN_ORIGIN_ADDR 后必须配置，
//	                  回源请求须带 X-CDN-Secret 头，否则一律 403。
var (
	cdnBaseURL      string
	cdnOriginAddr   string
	cdnOriginSecret string
)

// cdnSecretHeader 是 CloudFront Origin 设置里配的自定义 header 名，
// 与控制台里填的保持一致。
const cdnSecretHeader = "X-CDN-Secret"

// loadCDNConfig 在 main.Run 里读环境变量，测试不调用则保持零值。
func loadCDNConfig() {
	cdnBaseURL = strings.TrimSpace(os.Getenv("CDN_BASE_URL"))
	cdnOriginAddr = strings.TrimSpace(os.Getenv("CDN_ORIGIN_ADDR"))
	cdnOriginSecret = strings.TrimSpace(os.Getenv("CDN_ORIGIN_SECRET"))
}

// assetBaseURL 返回素材下载 URL 的前缀：配置了 CDN_BASE_URL 就用 CDN，
// 否则维持旧行为按请求 Host 拼。download_prefix / download_path_* 都走这里。
func assetBaseURL(c *gin.Context) string {
	if cdnBaseURL != "" {
		return cdnBaseURL
	}
	return requestBaseURL(c)
}

// cdnOriginRequest 判断请求是否带有效的回源密钥。
// 用 constant-time 比较避免计时侧信道；未配置密钥时永远 false。
func cdnOriginRequest(c *gin.Context) bool {
	if cdnOriginSecret == "" {
		return false
	}
	got := c.GetHeader(cdnSecretHeader)
	return subtle.ConstantTimeCompare([]byte(got), []byte(cdnOriginSecret)) == 1
}

// cdnOriginGate 是 HTTP 回源监听的外层闸门：没带密钥的请求连路由都进不去，
// 防止 28068 明文端口被扫到后当公开代理用。
func cdnOriginGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cdnOriginSecret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(cdnSecretHeader)), []byte(cdnOriginSecret)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
