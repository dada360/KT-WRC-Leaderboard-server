package infra

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// SetupLogging 初始化服务日志输出。
// 标准日志写入控制台和日志文件；Gin 默认请求/错误输出默认只写日志文件。
func SetupLogging(logDir, fileName string) (*os.File, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, err
	}

	logPath := filepath.Join(logDir, fileName)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}

	multiWriter := io.MultiWriter(os.Stdout, logFile)
	log.SetOutput(multiWriter)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	gin.DefaultWriter = logFile
	gin.DefaultErrorWriter = logFile
	return logFile, nil
}
