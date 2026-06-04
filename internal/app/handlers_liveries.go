package app

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"wrclushu/internal/infra"
)

func liveryRequestBaseURL(c *gin.Context) string {
	return strings.TrimSuffix(requestBaseURL(c), ":443")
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
	var input tokenOnlyRequest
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
	rows, err := s.db.Query(`
SELECT l.id, l.uid, l.owner_user_id, l.shape, l.sticker_dlc, l.name, l.livery_index, l.parts_count,
       l.download_token, l.is_shared, l.like_count, l.obtain_count, l.created_at, l.updated_at, l.sharing_at,
       COALESCE(o.obtained, 0) AS obtained,
       COALESCE(k.liked, 0) AS liked
FROM liveries l
LEFT JOIN livery_obtains o ON o.livery_uid = l.uid AND o.user_id = ?
LEFT JOIN livery_likes k ON k.livery_uid = l.uid AND k.user_id = ?
WHERE l.is_shared = 1 OR l.owner_user_id = ?
ORDER BY l.updated_at DESC, l.id DESC
`, current.UserID, current.UserID, current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	liveries := make([]liveryItem, 0)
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
	}
	if err := rows.Err(); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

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
	item.DownloadInfos.DownloadPathData = baseURL + "/liveries/" + uid + "/data"
	item.DownloadInfos.DownloadPathThumb = baseURL + "/liveries/" + uid + "/thumbnail.png"
	item.DownloadInfos.DownloadPathTexture = baseURL + "/liveries/" + uid + "/texture"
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

	if input.LiveryShape <= 0 {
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
	relDir := filepath.ToSlash(filepath.Join("data", "liveries", fmt.Sprintf("shape_%d", input.LiveryShape), uid))
	absDir := infra.ResolveProjectPath(relDir)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		s.deleteLiveryRecord(uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}

	dataPath := filepath.ToSlash(filepath.Join(relDir, "data.bin"))
	thumbnailPath := filepath.ToSlash(filepath.Join(relDir, "thumbnail.png"))
	texturePath := filepath.ToSlash(filepath.Join(relDir, "texture.bin"))
	if err := writeFileAtomic(infra.ResolveProjectPath(dataPath), dataBytes); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(infra.ResolveProjectPath(thumbnailPath), thumbnailBytes); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(infra.ResolveProjectPath(texturePath), textureBytes); err != nil {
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
			DownloadPathData:    baseURL + "/liveries/" + uid + "/data",
			DownloadPathThumb:   baseURL + "/liveries/" + uid + "/thumbnail.png",
			DownloadPathTexture: baseURL + "/liveries/" + uid + "/texture",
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
	rows, err := s.db.Query(`
SELECT livery_index FROM liveries
WHERE owner_user_id = ? AND shape = ?
`, userID, shape)
	if err != nil {
		return -1, err
	}
	defer rows.Close()

	used := make(map[int]bool)
	for rows.Next() {
		var index int
		if err := rows.Scan(&index); err != nil {
			return -1, err
		}
		used[index] = true
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	for index := 0; index < 100; index++ {
		if !used[index] {
			return index, nil
		}
	}
	return -1, nil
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
	uid := strings.TrimSpace(c.Param("uid"))
	if uid == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	var path string
	err := s.db.QueryRow(`SELECT `+column+` FROM liveries WHERE uid = ?`, uid).Scan(&path)
	if err == sql.ErrNoRows {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, apiResponse{Status: 500, StatusText: "DB_ERROR", Msg: err.Error(), Date: nowUnix(), Data: gin.H{}})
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
	c.File(infra.ResolveProjectPath(path))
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

func (s *server) handleObtainLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input obtainLiveryRequest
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

	var uid string
	if err := s.db.QueryRow(`SELECT uid FROM liveries WHERE id = ?`, input.ID).Scan(&uid); err == sql.ErrNoRows {
		s.writeObtainLiveryResult(c, input.ID, "", false, true)
		return
	} else if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	now := nowUnix()
	var previousObtained int
	if err := s.db.QueryRow(`
SELECT obtained FROM livery_obtains
WHERE livery_uid = ? AND user_id = ?
`, uid, current.UserID).Scan(&previousObtained); err != nil && err != sql.ErrNoRows {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	newObtained := boolToInt(input.Obtain)
	if _, err := s.db.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = excluded.obtained, updated_at = excluded.updated_at
`, uid, current.UserID, newObtained, now, now); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	if previousObtained == 0 && input.Obtain {
		if _, err := s.db.Exec(`UPDATE liveries SET obtain_count = obtain_count + 1, updated_at = ? WHERE uid = ?`, now, uid); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	} else if previousObtained != 0 && !input.Obtain {
		if _, err := s.db.Exec(`UPDATE liveries SET obtain_count = CASE WHEN obtain_count > 0 THEN obtain_count - 1 ELSE 0 END, updated_at = ? WHERE uid = ?`, now, uid); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	s.writeObtainLiveryResult(c, input.ID, uid, true, false)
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
	if !s.requireToken(input, c) {
		return
	}

	now := nowUnix()
	stickers := []stickerItem{
		{
			ID:           20001,
			UID:          "sticker_20001",
			StickerDLC:   false,
			Name:         "贴图没有做完，有时间再搞吧",
			CreationDate: "2024-01-01T00:00:00Z",
			EditionDate:  "2024-01-01T00:00:00Z",
			DownloadInfos: liveryDownloadInfos{
				DownloadToken:       "token_sticker_20001",
				DownloadPathData:    "/wrc11/stickers/20001/data",
				DownloadPathThumb:   "/wrc11/stickers/20001/thumbnail",
				DownloadPathTexture: "/wrc11/stickers/20001/texture",
			},
			SharingDate: "2024-01-01T00:00:00Z",
			LikeCount:   100,
			ObtainCount: 50,
			IsLiked:     false,
			IsObtained:  false,
			IsOwn:       false,
			IsShared:    true,
			PlayerIDs:   []int64{123456789, 987654321},
		},
		{
			ID:           20002,
			UID:          "sticker_20002",
			StickerDLC:   false,
			Name:         "喵喵喵？（不要点我！！）",
			CreationDate: "2024-01-02T00:00:00Z",
			EditionDate:  "2024-01-02T00:00:00Z",
			DownloadInfos: liveryDownloadInfos{
				DownloadToken:       "12345",
				DownloadPathData:    "/wrc11/stickers/20002/data",
				DownloadPathThumb:   "/wrc11/stickers/20002/thumbnail",
				DownloadPathTexture: "/wrc11/stickers/20002/texture",
			},
			SharingDate: "2024-01-02T00:00:00Z",
			LikeCount:   25,
			ObtainCount: 11,
			IsLiked:     false,
			IsObtained:  false,
			IsOwn:       false,
			IsShared:    true,
			PlayerIDs:   []int64{111111111, 222222222},
		},
	}

	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       now,
		Data: gin.H{
			"stickers": stickers,
			"total":    len(stickers),
		},
	})
}
