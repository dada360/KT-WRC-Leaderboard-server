package app

import (
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func liveryRequestBaseURL(c *gin.Context) string {
	return strings.TrimSuffix(assetBaseURL(c), ":443")
}

// liveryAssetURL 生成带下载 token 的涂装资源地址。
// 客户端直接按 download_path_* 发起 GET 请求，因此把 token 放进 query 参数，
// 服务端在文件下载接口统一校验，避免资源地址裸奔。
// 路径里必须保留 LiveryEditor/ 段：客户端 WrcNetworkManager::SendLiveryInfo
// 在多人大厅（含 LAN）同步涂装信息时会 strstr(download_path_texture, "LiveryEditor/")，
// 找不到会直接解引用空指针导致崩溃（且 single-player 不触发）。
// version 是 updated_at 时间戳：重传涂装后 URL 变化，CDN 缓存自然失效，无需手动 purge。
func liveryAssetURL(baseURL, uid, asset, downloadToken string, version int64) string {
	return baseURL + "/LiveryEditor/liveries/" + uid + "/" + asset + "?download_token=" + url.QueryEscape(downloadToken) + "&v=" + strconv.FormatInt(version, 10)
}

func (s *server) handleGetNextAvailableStorageIndex(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getNextAvailableStorageIndexRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, _, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, current.Nickname)

	index, err := s.nextAvailableLiveryIndex(current.UserID, input.LiveryShape)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data: gin.H{
			"livery_index": index,
		},
	})
}

func (s *server) handleGetLiveries(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getLiveriesRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)

	now := nowUnix()
	baseURL := liveryRequestBaseURL(c)

	// 客户端在"选择车辆→选择涂装"等场景会按 shape 拉取对应车型的涂装
	// （shape=-1 表示不限）；tab=0 为共享目录、tab=1 为我的涂装（含已获取）。
	// 之前忽略这些筛选字段导致任意车型都会返回所有涂装，客户端可能选中不匹配车型的涂装，
	// 进而无法应用而回退到默认/空白涂装（白膜）。
	cond := "(l.is_shared = 1 OR l.owner_user_id = ?)"
	whereArgs := []interface{}{current.UserID}
	if input.Tab != nil {
		switch *input.Tab {
		case 0:
			cond = "l.is_shared = 1"
			whereArgs = nil
		case 1:
			cond = "(l.owner_user_id = ? OR COALESCE(o.obtained, 0) = 1)"
			whereArgs = []interface{}{current.UserID}
		}
	}
	if input.Shape != nil && *input.Shape >= 0 {
		cond += " AND l.shape = ?"
		whereArgs = append(whereArgs, *input.Shape)
	}

	query := `
SELECT l.id, l.uid, l.owner_user_id, l.shape, l.sticker_dlc, l.name, l.livery_index, l.parts_count,
       l.download_token, l.is_shared, l.like_count, l.obtain_count, l.created_at, l.updated_at, l.sharing_at,
       COALESCE(o.obtained, 0) AS obtained,
       COALESCE(k.liked, 0) AS liked
FROM liveries l
LEFT JOIN livery_obtains o ON o.livery_uid = l.uid AND o.user_id = ?
LEFT JOIN livery_likes k ON k.livery_uid = l.uid AND k.user_id = ?
WHERE ` + cond + `
ORDER BY l.updated_at DESC, l.id DESC`
	queryArgs := []interface{}{current.UserID, current.UserID}
	queryArgs = append(queryArgs, whereArgs...)
	if input.Limit > 0 {
		offset := input.Offset
		if offset < 0 {
			offset = 0
		}
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, input.Limit, offset)
	}
	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	liveries := make([]liveryItem, 0)
	debugIDs := make([]string, 0, 8)
	for rows.Next() {
		var item liveryItem
		var uid string
		var ownerUserID int64
		var stickerDLC, isShared, obtained, liked int
		var createdAt, updatedAt, sharingAt int64
		if err := rows.Scan(
			&item.ID,
			&uid,
			&ownerUserID,
			&item.Shape,
			&stickerDLC,
			&item.Name,
			&item.Index,
			&item.PartsCount,
			&item.DownloadInfos.DownloadToken,
			&isShared,
			&item.LikeCount,
			&item.ObtainCount,
			&createdAt,
			&updatedAt,
			&sharingAt,
			&obtained,
			&liked,
		); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		liveries = append(liveries, buildLiveryItem(item, current.UserID, uid, ownerUserID, stickerDLC, isShared, obtained, liked, createdAt, updatedAt, sharingAt, baseURL))
		debugIDs = append(debugIDs, fmt.Sprintf("%s(owner=%d,obt=%d)", uid, ownerUserID, obtained))
	}
	if err := rows.Err(); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	tabText, shapeText, filterText := "nil", "nil", "nil"
	if input.Tab != nil {
		tabText = strconv.Itoa(*input.Tab)
	}
	if input.Shape != nil {
		shapeText = strconv.Itoa(*input.Shape)
	}
	if input.SearchFilter != nil {
		filterText = strconv.Itoa(*input.SearchFilter)
	}
	log.Printf("[liveries] getLiveries user=%d tab=%s shape=%s filter=%s limit=%d offset=%d -> %d %v",
		current.UserID, tabText, shapeText, filterText, input.Limit, input.Offset, len(liveries), debugIDs)

	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       now,
		Data: gin.H{
			"liveries": liveries,
			"stickers": []liveryItem{},
			"total":    len(liveries),
		},
	})
}

func buildLiveryItem(item liveryItem, currentUserID int64, uid string, ownerUserID int64, stickerDLC int, isShared int, obtained int, liked int, createdAt int64, updatedAt int64, sharingAt int64, baseURL string) liveryItem {
	item.StickerDLC = stickerDLC != 0
	item.CreationDate = formatUTC(time.Unix(createdAt, 0))
	item.EditionDate = formatUTC(time.Unix(updatedAt, 0))
	item.Obtained = obtained != 0 || ownerUserID == currentUserID
	item.DownloadInfos.DownloadPathData = liveryAssetURL(baseURL, uid, "data", item.DownloadInfos.DownloadToken, updatedAt)
	item.DownloadInfos.DownloadPathThumb = liveryAssetURL(baseURL, uid, "thumbnail.png", item.DownloadInfos.DownloadToken, updatedAt)
	item.DownloadInfos.DownloadPathTexture = liveryAssetURL(baseURL, uid, "texture", item.DownloadInfos.DownloadToken, updatedAt)
	if sharingAt > 0 {
		item.SharingDate = formatUTC(time.Unix(sharingAt, 0))
	} else {
		item.SharingDate = item.CreationDate
	}
	item.IsLiked = liked != 0
	item.IsObtained = item.Obtained
	item.IsOwn = ownerUserID == currentUserID
	item.IsShared = isShared != 0
	item.PlayerIDs = []int64{ownerUserID}
	return item
}

func (s *server) getLiveryItemByID(id int64, currentUserID int64, baseURL string) (liveryItem, error) {
	var item liveryItem
	var uid string
	var ownerUserID int64
	var stickerDLC, isShared, obtained, liked int
	var createdAt, updatedAt, sharingAt int64
	err := s.db.QueryRow(`
SELECT l.id, l.uid, l.owner_user_id, l.shape, l.sticker_dlc, l.name, l.livery_index, l.parts_count,
       l.download_token, l.is_shared, l.like_count, l.obtain_count, l.created_at, l.updated_at, l.sharing_at,
       COALESCE(o.obtained, 0) AS obtained,
       COALESCE(k.liked, 0) AS liked
FROM liveries l
LEFT JOIN livery_obtains o ON o.livery_uid = l.uid AND o.user_id = ?
LEFT JOIN livery_likes k ON k.livery_uid = l.uid AND k.user_id = ?
WHERE l.id = ? AND (l.is_shared = 1 OR l.owner_user_id = ?)
`, currentUserID, currentUserID, id, currentUserID).Scan(
		&item.ID,
		&uid,
		&ownerUserID,
		&item.Shape,
		&stickerDLC,
		&item.Name,
		&item.Index,
		&item.PartsCount,
		&item.DownloadInfos.DownloadToken,
		&isShared,
		&item.LikeCount,
		&item.ObtainCount,
		&createdAt,
		&updatedAt,
		&sharingAt,
		&obtained,
		&liked,
	)
	if err != nil {
		return liveryItem{}, err
	}
	return buildLiveryItem(item, currentUserID, uid, ownerUserID, stickerDLC, isShared, obtained, liked, createdAt, updatedAt, sharingAt, baseURL), nil
}

func (s *server) handleUploadLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input uploadLiveryRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)

	if input.LiveryShape < 0 {
		s.writeLiveryUploadFailure(c, input, "invalid livery_shape")
		return
	}
	if strings.TrimSpace(input.LiveryName) == "" {
		s.writeLiveryUploadFailure(c, input, "missing livery_name")
		return
	}
	if input.LiveryIndex < 0 {
		s.writeLiveryUploadFailure(c, input, "invalid livery_index")
		return
	}
	var existingUID string
	if err := s.db.QueryRow(`
SELECT uid FROM liveries
WHERE owner_user_id = ? AND shape = ? AND livery_index = ?
LIMIT 1
`, current.UserID, input.LiveryShape, input.LiveryIndex).Scan(&existingUID); err == nil {
		s.writeLiveryUploadFailure(c, input, "livery slot already used")
		return
	} else if err != sql.ErrNoRows {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	dataBytes, err := decodeLiveryBase64(input.EncodedData)
	if err != nil {
		s.writeLiveryUploadFailure(c, input, "invalid encoded_data")
		return
	}
	thumbnailBytes, err := decodeLiveryBase64(input.EncodedDataThumbnail)
	if err != nil {
		s.writeLiveryUploadFailure(c, input, "invalid encoded_data_thumbnail")
		return
	}
	textureBytes, err := decodeLiveryBase64(input.EncodedDataLivery)
	if err != nil {
		s.writeLiveryUploadFailure(c, input, "invalid encoded_data_livery")
		return
	}

	now := nowUnix()
	creationTime := formatUTC(time.Unix(now, 0))
	pendingUID := "pending_" + randomHex(8)
	result, err := s.db.Exec(`
INSERT INTO liveries (uid, owner_user_id, shape, sticker_dlc, name, livery_index, parts_count, data_path, thumbnail_path, texture_path, download_token, is_shared, created_at, updated_at, sharing_at)
VALUES (?, ?, ?, ?, ?, ?, ?, '', '', '', '', 1, ?, ?, ?)
`, pendingUID, current.UserID, input.LiveryShape, boolToInt(input.StickerDLC), strings.TrimSpace(input.LiveryName), input.LiveryIndex, input.PartsCount, now, now, now)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	liveryID, err := result.LastInsertId()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	uid := strconv.FormatInt(liveryID, 10)
	absDir := s.liveryDir(input.LiveryShape, uid)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		s.deleteLiveryRecord(uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}

	dataPath := filepath.ToSlash(filepath.Join(absDir, "data.bin"))
	thumbnailPath := filepath.ToSlash(filepath.Join(absDir, "thumbnail.png"))
	texturePath := filepath.ToSlash(filepath.Join(absDir, "texture.bin"))
	if err := writeFileAtomic(dataPath, dataBytes); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(thumbnailPath, thumbnailBytes); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(texturePath, textureBytes); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}

	downloadToken := "token_livery_" + uid
	if _, err := s.db.Exec(`
UPDATE liveries
SET uid = ?, data_path = ?, thumbnail_path = ?, texture_path = ?, download_token = ?, updated_at = ?
WHERE id = ? AND uid = ?
`, uid, dataPath, thumbnailPath, texturePath, downloadToken, now, liveryID, pendingUID); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	_, _ = s.db.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = 1, updated_at = excluded.updated_at
`, uid, current.UserID, now, now)

	baseURL := liveryRequestBaseURL(c)
	livery := liveryItem{
		ID:           liveryID,
		Shape:        input.LiveryShape,
		StickerDLC:   input.StickerDLC,
		Name:         strings.TrimSpace(input.LiveryName),
		CreationDate: creationTime,
		EditionDate:  creationTime,
		Index:        input.LiveryIndex,
		Obtained:     true,
		PartsCount:   input.PartsCount,
		DownloadInfos: liveryDownloadInfos{
			DownloadToken:       downloadToken,
			DownloadPathData:    liveryAssetURL(baseURL, uid, "data", downloadToken, now),
			DownloadPathThumb:   liveryAssetURL(baseURL, uid, "thumbnail.png", downloadToken, now),
			DownloadPathTexture: liveryAssetURL(baseURL, uid, "texture", downloadToken, now),
		},
		SharingDate: creationTime,
		LikeCount:   0,
		ObtainCount: 0,
		IsLiked:     false,
		IsObtained:  true,
		IsOwn:       true,
		IsShared:    true,
		PlayerIDs:   []int64{current.UserID},
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      0,
		"status_text": "Success",
		"msg":         "",
		"date":        now,
		"data": gin.H{
			"success":      true,
			"error_code":   0,
			"id":           liveryID,
			"uid":          uid,
			"content_type": 0,
			"cancelled":    false,
			"livery":       livery,
		},
	})
}

func (s *server) nextAvailableLiveryIndex(userID int64, shape int) (int, error) {
	// 存储槽位改为按当前最大槽位 + 1 递增分配，不复用已删除槽位。
	// 客户端每次上传前会先调用 getNextAvailableStorageIndex 获取槽位，
	// 再在 uploadLivery 中回传 livery_index。
	var maxIndex int
	if err := s.db.QueryRow(`
SELECT COALESCE(MAX(livery_index), -1) FROM liveries
WHERE owner_user_id = ? AND shape = ?
`, userID, shape).Scan(&maxIndex); err != nil {
		return -1, err
	}
	next := maxIndex + 1
	if next >= 100 {
		return -1, nil
	}
	return next, nil
}

func decodeLiveryBase64(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if comma := strings.Index(value, ","); comma >= 0 {
		value = value[comma+1:]
	}
	if value == "" {
		return []byte{}, nil
	}
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	return base64.RawStdEncoding.DecodeString(value)
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (s *server) deleteLiveryRecord(uidOrPending ...string) {
	for _, uid := range uidOrPending {
		uid = strings.TrimSpace(uid)
		if uid == "" {
			continue
		}
		_, _ = s.db.Exec(`DELETE FROM liveries WHERE uid = ?`, uid)
	}
}

func (s *server) cleanupLiveryUpload(absDir string, uidOrPending ...string) {
	s.deleteLiveryRecord(uidOrPending...)
	if strings.TrimSpace(absDir) != "" {
		_ = os.RemoveAll(absDir)
	}
}

func (s *server) writeLiveryUploadFailure(c *gin.Context, input uploadLiveryRequest, reason string) {
	now := nowUnix()
	dateText := formatUTC(time.Unix(now, 0))
	c.JSON(http.StatusOK, gin.H{
		"status":      0,
		"status_text": "Success",
		"msg":         "",
		"date":        now,
		"data": gin.H{
			"success":      false,
			"error_code":   1,
			"id":           -1,
			"uid":          "",
			"content_type": 0,
			"cancelled":    true,
			"error_reason": reason,
			"livery": gin.H{
				"id":            -1,
				"shape":         input.LiveryShape,
				"sticker_dlc":   input.StickerDLC,
				"name":          strings.TrimSpace(input.LiveryName),
				"creation_date": dateText,
				"edition_date":  dateText,
				"index":         input.LiveryIndex,
				"obtained":      false,
				"parts_count":   input.PartsCount,
				"download_infos": gin.H{
					"download_token":          "",
					"download_path_data":      "",
					"download_path_thumbnail": "",
					"download_path_texture":   "",
				},
				"sharing_date": dateText,
				"like_count":   0,
				"obtain_count": 0,
				"is_liked":     false,
				"is_obtained":  false,
				"is_own":       false,
				"is_shared":    false,
			},
		},
	})
}

func (s *server) handleDownloadLiveryData(c *gin.Context) {
	s.serveLiveryFile(c, "data_path", "application/octet-stream")
}

func (s *server) handleDownloadLiveryThumbnail(c *gin.Context) {
	s.serveLiveryFile(c, "thumbnail_path", "image/png")
}

func (s *server) handleDownloadLiveryTexture(c *gin.Context) {
	s.serveLiveryFile(c, "texture_path", "application/octet-stream")
}

func (s *server) serveLiveryFile(c *gin.Context, column string, contentType string) {
	s.serveAssetFile(c, "liveries", column, contentType)
}

func (s *server) serveStickerFile(c *gin.Context, column string, contentType string) {
	s.serveAssetFile(c, "stickers", column, contentType)
}

func (s *server) serveAssetFile(c *gin.Context, table string, column string, contentType string) {
	uid := strings.TrimSpace(c.Param("uid"))
	if uid == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	// 涂装/贴纸素材是只读大对象，CDN 与浏览器都可以缓存一天；
	// URL 里的 v=<updated_at> 负责重传后的缓存失效。
	c.Header("Cache-Control", "public, max-age=86400")
	query := `SELECT ` + column + ` FROM ` + table + ` WHERE uid = ?`
	if table == "liveries" {
		query = `SELECT ` + column + `, download_token FROM liveries WHERE uid = ?`
	}
	var path string
	var downloadToken string
	var err error
	if table == "liveries" {
		err = s.db.QueryRow(query, uid).Scan(&path, &downloadToken)
	} else {
		err = s.db.QueryRow(query, uid).Scan(&path)
	}
	if err == sql.ErrNoRows {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, apiResponse{Status: 500, StatusText: "DB_ERROR", Msg: err.Error(), Date: nowUnix(), Data: gin.H{}})
		return
	}
	// 涂装资源按 download_token 校验，兼容 query 参数（download_token/token）、
	// 请求头（X-Download-Token）与 Bearer Authorization。
	if table == "liveries" && !validLiveryDownloadToken(c, downloadToken) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if contentType != "" {
		c.Header("Content-Type", contentType)
	}
	// 资源内容不常变：给浏览器明确缓存策略，回访时直接命中本地缓存，不再为每张图重新发请求。
	if c.Request != nil && strings.Contains(c.Request.URL.Path, "/thumbnail.png") {
		c.Header("Cache-Control", "public, max-age=86400")
	} else {
		c.Header("Cache-Control", "public, max-age=300")
	}
	c.File(s.resolveStoredAssetPath(path))
}

func validLiveryDownloadToken(c *gin.Context, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return false
	}
	candidates := []string{
		c.Query("download_token"),
		c.Query("token"),
		c.Query("downloadToken"),
		c.GetHeader("X-Download-Token"),
		c.GetHeader("X-Livery-Token"),
	}
	if auth := strings.TrimSpace(c.GetHeader("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		candidates = append(candidates, strings.TrimSpace(auth[len("bearer "):]))
	}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if len(candidate) == len(expected) && subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

func (s *server) handleGetLiveryVitrine(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getLiveryVitrineRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)

	livery, err := s.getLiveryItemByID(input.ID, current.UserID, liveryRequestBaseURL(c))
	if err == sql.ErrNoRows {
		c.JSON(http.StatusOK, gin.H{
			"status":      0,
			"status_text": "Success",
			"msg":         "",
			"date":        nowUnix(),
			"data": gin.H{
				"success":    false,
				"error_code": 1,
				"livery":     gin.H{},
			},
		})
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      0,
		"status_text": "Success",
		"msg":         "",
		"date":        nowUnix(),
		"data": gin.H{
			"success":    true,
			"error_code": 0,
			"livery":     livery,
		},
	})
}

func (s *server) writeObtainLiveryResult(c *gin.Context, id int64, uid string, success bool, cancelled bool) {
	if uid == "" && id > 0 {
		uid = strconv.FormatInt(id, 10)
	}
	c.JSON(http.StatusOK, gin.H{
		"status":      0,
		"status_text": "Success",
		"msg":         "",
		"date":        nowUnix(),
		"data": gin.H{
			"success":      success,
			"error_code":   boolToInt(!success),
			"id":           id,
			"uid":          uid,
			"content_type": 0,
			"cancelled":    cancelled,
		},
	})
}

type stickerRow struct {
	id            int64
	uid           string
	ownerUserID   int64
	stickerDLC    int
	name          string
	downloadToken string
	isShared      int
	likeCount     int
	obtainCount   int
	createdAt     int64
	updatedAt     int64
	sharingAt     int64
}

func buildStickerItem(row stickerRow, currentUserID int64, baseURL string) stickerItem {
	item := stickerItem{
		ID:           row.id,
		UID:          row.uid,
		StickerDLC:   row.stickerDLC != 0,
		Name:         row.name,
		CreationDate: formatUTC(time.Unix(row.createdAt, 0)),
		EditionDate:  formatUTC(time.Unix(row.updatedAt, 0)),
		DownloadInfos: liveryDownloadInfos{
			DownloadToken:       row.downloadToken,
			DownloadPathData:    baseURL + "/stickers/" + row.uid + "/data?v=" + strconv.FormatInt(row.updatedAt, 10),
			DownloadPathThumb:   baseURL + "/stickers/" + row.uid + "/thumbnail.png?v=" + strconv.FormatInt(row.updatedAt, 10),
			DownloadPathTexture: baseURL + "/stickers/" + row.uid + "/texture?v=" + strconv.FormatInt(row.updatedAt, 10),
		},
		LikeCount:   row.likeCount,
		ObtainCount: row.obtainCount,
		IsLiked:     false,
		IsObtained:  row.ownerUserID == currentUserID,
		IsOwn:       row.ownerUserID == currentUserID,
		IsShared:    row.isShared != 0,
		PlayerIDs:   []int64{row.ownerUserID},
	}
	if row.sharingAt > 0 {
		item.SharingDate = formatUTC(time.Unix(row.sharingAt, 0))
	} else {
		item.SharingDate = item.CreationDate
	}
	return item
}

// writeStickerFiles 落盘贴纸二进制；请求里没有独立的贴图字段，texture 复用 data 内容，
// 保证响应里的 download_path_texture 也可下载。
func writeStickerFiles(absDir string, dataBytes []byte, thumbnailBytes []byte) error {
	if err := os.MkdirAll(absDir, 0755); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(absDir, "data.bin"), dataBytes); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(absDir, "thumbnail.png"), thumbnailBytes); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(absDir, "texture.bin"), dataBytes)
}

func (s *server) handleUploadSticker(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input uploadStickerRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	current, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)

	if strings.TrimSpace(input.Name) == "" {
		s.writeStickerUploadFailure(c, input, "missing sticker name")
		return
	}
	dataBytes, err := decodeLiveryBase64(input.Data)
	if err != nil || len(dataBytes) == 0 {
		s.writeStickerUploadFailure(c, input, "missing sticker data")
		return
	}
	thumbnailBytes, err := decodeLiveryBase64(input.Thumbnail)
	if err != nil {
		s.writeStickerUploadFailure(c, input, "invalid sticker thumbnail")
		return
	}

	now := nowUnix()
	name := strings.TrimSpace(input.Name)
	stringID := strings.TrimSpace(input.StringID)

	// id > 0 表示对已有贴纸的重新上传（edition），只允许本人操作；查不到时按新建处理
	if input.ID > 0 {
		var row stickerRow
		err := s.db.QueryRow(`
SELECT id, uid, owner_user_id, sticker_dlc, name, download_token, is_shared, like_count, obtain_count, created_at, updated_at, sharing_at
FROM stickers
WHERE id = ? AND owner_user_id = ?
`, input.ID, current.UserID).Scan(
			&row.id,
			&row.uid,
			&row.ownerUserID,
			&row.stickerDLC,
			&row.name,
			&row.downloadToken,
			&row.isShared,
			&row.likeCount,
			&row.obtainCount,
			&row.createdAt,
			&row.updatedAt,
			&row.sharingAt,
		)
		if err == nil {
			absDir := filepath.Join(s.stickerRootDir(), row.uid)
			if err := writeStickerFiles(absDir, dataBytes, thumbnailBytes); err != nil {
				s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
				return
			}
			if _, err := s.db.Exec(`
UPDATE stickers
SET string_id = ?, sticker_dlc = ?, name = ?, updated_at = ?
WHERE id = ? AND owner_user_id = ?
`, stringID, boolToInt(input.StickerDLC), name, now, input.ID, current.UserID); err != nil {
				s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
				return
			}
			row.stickerDLC = boolToInt(input.StickerDLC)
			row.name = name
			row.updatedAt = now
			s.writeStickerUploadSuccess(c, row)
			return
		} else if err != sql.ErrNoRows {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	pendingUID := "pending_" + randomHex(8)
	result, err := s.db.Exec(`
INSERT INTO stickers (uid, owner_user_id, string_id, sticker_dlc, name, data_path, thumbnail_path, texture_path, download_token, is_shared, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, '', '', '', '', 0, ?, ?)
`, pendingUID, current.UserID, stringID, boolToInt(input.StickerDLC), name, now, now)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	stickerID, err := result.LastInsertId()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	uid := "sticker_" + strconv.FormatInt(stickerID, 10)
	absDir := filepath.Join(s.stickerRootDir(), uid)
	if err := writeStickerFiles(absDir, dataBytes, thumbnailBytes); err != nil {
		s.cleanupStickerUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}

	dataPath := filepath.ToSlash(filepath.Join(absDir, "data.bin"))
	thumbnailPath := filepath.ToSlash(filepath.Join(absDir, "thumbnail.png"))
	texturePath := filepath.ToSlash(filepath.Join(absDir, "texture.bin"))
	downloadToken := "token_sticker_" + uid
	if _, err := s.db.Exec(`
UPDATE stickers
SET uid = ?, data_path = ?, thumbnail_path = ?, texture_path = ?, download_token = ?
WHERE id = ? AND uid = ?
`, uid, dataPath, thumbnailPath, texturePath, downloadToken, stickerID, pendingUID); err != nil {
		s.cleanupStickerUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	s.writeStickerUploadSuccess(c, stickerRow{
		id:            stickerID,
		uid:           uid,
		ownerUserID:   current.UserID,
		stickerDLC:    boolToInt(input.StickerDLC),
		name:          name,
		downloadToken: downloadToken,
		createdAt:     now,
		updatedAt:     now,
	})
}

func (s *server) writeStickerUploadSuccess(c *gin.Context, row stickerRow) {
	currentUserID := row.ownerUserID
	item := buildStickerItem(row, currentUserID, liveryRequestBaseURL(c))
	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Msg:        "",
		Date:       nowUnix(),
		Data:       item,
	})
}

// writeStickerUploadFailure 校验失败时返回信封错误（status != 0）：
// 客户端解析层会把 status_text/msg 记入错误日志并视为上传失败。
func (s *server) writeStickerUploadFailure(c *gin.Context, input uploadStickerRequest, reason string) {
	c.JSON(http.StatusOK, apiResponse{
		Status:     1,
		StatusText: "UPLOAD_FAILED",
		Msg:        reason,
		Date:       nowUnix(),
		Data:       gin.H{},
	})
}

func (s *server) cleanupStickerUpload(absDir string, uidOrPending ...string) {
	for _, uid := range uidOrPending {
		uid = strings.TrimSpace(uid)
		if uid == "" {
			continue
		}
		_, _ = s.db.Exec(`DELETE FROM stickers WHERE uid = ?`, uid)
	}
	if strings.TrimSpace(absDir) != "" {
		_ = os.RemoveAll(absDir)
	}
}

func (s *server) handleDownloadStickerData(c *gin.Context) {
	s.serveStickerFile(c, "data_path", "application/octet-stream")
}

func (s *server) handleDownloadStickerThumbnail(c *gin.Context) {
	s.serveStickerFile(c, "thumbnail_path", "image/png")
}

func (s *server) handleDownloadStickerTexture(c *gin.Context) {
	s.serveStickerFile(c, "texture_path", "application/octet-stream")
}

// handleGetStickersCatalog 目前按需求作为空接口返回，贴纸系统后续再实现。
func (s *server) handleGetStickersCatalog(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input tokenOnlyRequest
	if err := decodeJWTPayload(rawJWT, &input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_JWT", err.Error())
		return
	}
	_, dbUser, err := s.requireSessionUser(input.Token)
	if err != nil {
		s.writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
		return
	}
	c.Set(ctxNickname, dbUser.Nickname)

	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data: gin.H{
			"stickers": []stickerItem{},
			"total":    0,
		},
	})
}
