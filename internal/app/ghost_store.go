package app

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// maxGhostAttachmentBytes 限制单份回放大小，避免异常/恶意请求把内存和磁盘打满。
// 线上真实回放约 2~3MB，16MB 留足余量。
const maxGhostAttachmentBytes = 16 << 20

// validGhostTableName 校验幽灵目录名：日赛是两位数字（01..），排行榜是榜单名（小写字母/数字/下划线）。
func validGhostTableName(table string) bool {
	table = strings.TrimSpace(table)
	if table == "" || len(table) > 80 {
		return false
	}
	for _, r := range table {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

// validGhostFileName 校验回放文件名（<userID>.attach）。userID 允许数字、字母、下划线和连字符。
func validGhostFileName(name string) bool {
	name = strings.TrimSpace(name)
	if !strings.HasSuffix(name, ".attach") {
		return false
	}
	base := strings.TrimSuffix(name, ".attach")
	if base == "" || len(base) > 80 {
		return false
	}
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// ghostAttachmentPath 返回 ghosts/<table>/<userID>.attach 的绝对/相对路径，并保证最终路径在 ghostDir 内。
func ghostAttachmentPath(ghostDir, table, userID string) (string, error) {
	ghostDir = strings.TrimSpace(ghostDir)
	table = strings.TrimSpace(table)
	userID = strings.TrimSpace(userID)
	if ghostDir == "" {
		return "", errors.New("ghost dir not configured")
	}
	if !validGhostTableName(table) {
		return "", errors.New("invalid ghost table name")
	}
	if !validGhostFileName(userID + ".attach") {
		return "", errors.New("invalid ghost user id")
	}
	root := filepath.Clean(ghostDir)
	target := filepath.Join(root, table, userID+".attach")
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("ghost path escapes root")
	}
	return target, nil
}

// decodeGhostAttachment 解码客户端 scorePost 里的 base64 回放附件。
func decodeGhostAttachment(attachment string) ([]byte, error) {
	attachment = strings.TrimSpace(attachment)
	if attachment == "" {
		return nil, errors.New("empty attachment")
	}
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, enc := range encodings {
		decoded, err := enc.DecodeString(attachment)
		if err == nil {
			return decoded, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// ghostAttachmentExists 判断某个用户在某张榜单上是否已有回放文件。
func ghostAttachmentExists(ghostDir, table, userID string) bool {
	path, err := ghostAttachmentPath(ghostDir, table, userID)
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// saveGhostAttachment 把解码后的回放原子写入 ghosts/<table>/<userID>.attach。
func saveGhostAttachment(ghostDir, table, userID string, raw []byte) error {
	if len(raw) == 0 {
		return errors.New("empty ghost attachment")
	}
	if len(raw) > maxGhostAttachmentBytes {
		return errors.New("ghost attachment too large")
	}
	target, err := ghostAttachmentPath(ghostDir, table, userID)
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ghost-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
