package app

import (
	"crypto/tls"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"wrclushu/internal/infra"
)

// Run 启动 HTTP 服务，是命令行入口调用的唯一业务启动点。
func Run() {
	addr := infra.GetEnv("ADDR", defaultAddr)
	dataDir := infra.GetEnv("DATA_DIR", "data")
	loadCDNConfig()
	if cdnOriginAddr != "" && cdnOriginSecret == "" {
		log.Fatalf("CDN_ORIGIN_ADDR 已配置但缺少 CDN_ORIGIN_SECRET：明文回源端口必须配共享密钥")
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	logDir := infra.GetEnv("LOG_DIR", filepath.Join(dataDir, defaultLogDirName))
	ghostDir := filepath.Join(dataDir, defaultGhostDirName)
	logFile, err := infra.SetupLogging(logDir, defaultLogFileName)
	if err != nil {
		log.Fatalf("setup logging: %v", err)
	}
	defer logFile.Close()
	if err := os.MkdirAll(ghostDir, 0o755); err != nil {
		log.Fatalf("create ghost dir: %v", err)
	}

	dbPath := filepath.Join(dataDir, "wrc.db")
	db, err := initDB(dbPath)
	if err != nil {
		log.Fatalf("init db: %v", err)
	}
	defer db.Close()

	certPath := filepath.Join(dataDir, "local.crt")
	keyPath := filepath.Join(dataDir, "local.key")
	if err := infra.EnsureSelfSignedCert(certPath, keyPath, []string{"ktos.kylotonn.com", "nacon-os.com"}); err != nil {
		log.Fatalf("ensure tls cert: %v", err)
	}

	db.SetMaxOpenConns(infra.GetEnvInt("DB_MAX_OPEN_CONNS", defaultDBMaxOpenConns))
	db.SetMaxIdleConns(infra.GetEnvInt("DB_MAX_IDLE_CONNS", defaultDBMaxIdleConns))
	db.SetConnMaxLifetime(infra.GetEnvDuration("DB_CONN_MAX_LIFETIME", defaultDBConnMaxLifetime))

	redisAddr := infra.GetEnv("REDIS_ADDR", defaultRedisAddr)
	redisPassword := infra.GetEnv("REDIS_PASSWORD", "")
	redisDB := infra.GetEnvInt("REDIS_DB", defaultRedisDB)
	redisTimeout := infra.GetEnvDuration("REDIS_TIMEOUT", defaultRedisTimeout)
	redisClient := newRedisClient(redisAddr, redisPassword, redisDB, redisTimeout)
	if redisClient != nil {
		if err := redisClient.Ping(); err != nil {
			log.Printf("redis disabled: %v", err)
			redisClient = nil
		} else {
			log.Printf("redis connected: %s", redisAddr)
		}
	}

	whitelistStore := newWhitelistStore()
	adminAuth, err := newAdminAuthFromEnv()
	if err != nil {
		log.Fatalf("管理后台鉴权配置有误: %v", err)
	}
	srv := &server{
		db:            db,
		redis:         redisClient,
		sessions:      newSessionStore(),
		ipAccessGuard: newIPAccessGuard(),
		whitelist:     whitelistStore,
		ghostDir:      ghostDir,
		dataDir:       dataDir,
		adminAuth:     adminAuth,
	}
	if adminAuth.configured() {
		log.Printf("管理后台: 密码登录已启用，token 有效期 %s（仅内存存储，重启失效）", adminAuth.ttl)
	} else {
		log.Printf("管理后台: 未配置 ADMIN_PASSWORD_HASH/ADMIN_PASSWORD，后台登录已锁定")
	}

	if err := whitelistStore.Reload(db, redisClient); err != nil {
		log.Printf("load whitelist failed: %v", err)
	}
	// 普通排行榜回放只保留前 N 名：启动时清理历史遗留的超额文件。
	srv.pruneAllRankingGhosts()

	// 启动时补齐当天日赛轮换，并开启后台按天换图。
	if changed, err := srv.ensureDailyRotation(); err != nil {
		log.Printf("daily rotation init failed: %v", err)
	} else if changed > 0 {
		log.Printf("daily rotation initialized: %d slot(s) rotated", changed)
	}
	go srv.startDailyRotationLoop()

	router := newRouter(srv)
	httpServer := &http.Server{
		Addr:    addr,
		Handler: router,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	log.Printf("listening on https://%s", infra.NormalizeAddr(addr))
	log.Printf("db: %s", dbPath)
	log.Printf("log file: %s", filepath.Join(logDir, defaultLogFileName))
	log.Printf("tls cert: %s", certPath)
	if cdnBaseURL != "" {
		log.Printf("cdn asset url: %s", cdnBaseURL)
	}

	// CloudFront 回源监听：HTTP 明文 + X-CDN-Secret 共享密钥，
	// 只服务素材 GET；没带密钥的请求在外层闸门就被 403。
	if cdnOriginAddr != "" {
		originServer := &http.Server{
			Addr:              cdnOriginAddr,
			Handler:           cdnOriginGate(router),
			ReadHeaderTimeout: 10 * time.Second,
		}
		log.Printf("listening on http://%s (CDN origin)", infra.NormalizeAddr(cdnOriginAddr))
		go func() {
			if err := originServer.ListenAndServe(); err != nil {
				log.Fatalf("cdn origin server stopped: %v", err)
			}
		}()
	}

	if err := httpServer.ListenAndServeTLS(certPath, keyPath); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
