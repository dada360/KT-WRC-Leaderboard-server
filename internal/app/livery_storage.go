package app

import (
	"path/filepath"
	"strconv"
	"strings"
)

// dataDirPath 返回服务实际使用的数据目录，未配置时与启动默认值保持一致。
func (s *server) dataDirPath() string {
	if s != nil && strings.TrimSpace(s.dataDir) != "" {
		return s.dataDir
	}
	return "data"
}

// liveryRootDir 返回涂装文件根目录（位于 DATA_DIR 下）。
func (s *server) liveryRootDir() string {
	return filepath.Join(s.dataDirPath(), "liveries")
}

// liveryDir 返回单个涂装的落盘目录：liveries/shape_<shape>/<uid>/。
func (s *server) liveryDir(shape int, uid string) string {
	return filepath.Join(s.liveryRootDir(), "shape_"+strconv.Itoa(shape), uid)
}

// stickerRootDir 返回贴纸文件根目录（位于 DATA_DIR 下）。
func (s *server) stickerRootDir() string {
	return filepath.Join(s.dataDirPath(), "stickers")
}

// resolveStoredAssetPath 解析数据库里保存的资源路径。
// 兼容历史数据中写死的 "data/..." 前缀：当 DATA_DIR 被改到其他目录时映射到新目录。
func (s *server) resolveStoredAssetPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.FromSlash(path)
	}
	cleaned := filepath.ToSlash(filepath.Clean(path))
	dataDir := filepath.ToSlash(filepath.Clean(s.dataDirPath()))
	if dataDir != "data" && strings.HasPrefix(cleaned, "data/") {
		return filepath.Join(filepath.FromSlash(dataDir), filepath.FromSlash(strings.TrimPrefix(cleaned, "data/")))
	}
	// 新写入的路径本身就是相对/绝对 DATA_DIR 的路径。
	if strings.HasPrefix(cleaned, "data/") || dataDir == "data" {
		return filepath.FromSlash(cleaned)
	}
	return filepath.Join(filepath.FromSlash(dataDir), filepath.FromSlash(cleaned))
}

// pathWithinDir 判断 child 是否位于 root 目录内部，用于限制删除操作的范围。
func pathWithinDir(child, root string) bool {
	childAbs, err := filepath.Abs(filepath.FromSlash(strings.TrimSpace(child)))
	if err != nil {
		return false
	}
	rootAbs, err := filepath.Abs(filepath.FromSlash(strings.TrimSpace(root)))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, childAbs)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
