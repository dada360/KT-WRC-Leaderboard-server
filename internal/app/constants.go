package app

import "time"

const (
	//defaultAddr         = ":28067"
	defaultAddr         = ":28067"
	defaultTokenTTL     = 24 * time.Hour
	defaultTokenMaxAge  = 86400
	defaultWhitelist    = "ip_whitelist.txt"
	defaultLogDirName   = "logs"
	defaultLogFileName  = "server.log"
	defaultGhostDirName = "ghosts"
	defaultRedisAddr    = ""
	defaultRedisDB      = 0
	defaultRedisTimeout = 2 * time.Second

	defaultDBMaxOpenConns    = 10
	defaultDBMaxIdleConns    = 5
	defaultDBConnMaxLifetime = 5 * time.Minute
	enableIPWhitelistCheck   = false
	requiredUserAgent        = "PlayAll-WIN32"

	nonWhitelistObserveWindow = 5 * time.Minute
	nonWhitelistBlockDuration = 1 * time.Hour
	nonWhitelistRequestLimit  = 60
	defaultScoreGetLimit      = 10
	maxScoreGetLimit          = 100
	attachmentDownloadBaseURL = "/wrc11/prod/attachments/"
	attachmentDownloadToken   = "1145141919810"
)

const (
	whitelistStatusActive   = "active"
	whitelistStatusDisabled = "disabled"
)

var supportedHosts = map[string]struct{}{
	"ktos.kylotonn.com":    {},
	"nacon-os.com":         {},
	"f002.backblazeb2.com": {},
	"127.0.0.1":            {},
	"localhost":            {},
}

var allowedClassCodes = map[string]struct{}{
	"wrc":   {},
	"wrc2":  {},
	"jwrc":  {},
	"70s":   {},
	"80s":   {},
	"90s":   {},
	"2000s": {},
}
