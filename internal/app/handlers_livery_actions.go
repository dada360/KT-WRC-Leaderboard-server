package app

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// liveryActionRecord 保存涂装操作需要的数据库字段。
type liveryActionRecord struct {
	id            int64
	uid           string
	ownerUserID   int64
	shape         int
	stickerDLC    int
	name          string
	index         int
	partsCount    int
	dataPath      string
	thumbnailPath string
	texturePath   string
	downloadToken string
	isShared      int
	likeCount     int
	obtainCount   int
	createdAt     int64
	updatedAt     int64
	sharingAt     int64
}

const liveryActionSelectColumns = `
id, uid, owner_user_id, shape, sticker_dlc, name, livery_index, parts_count,
data_path, thumbnail_path, texture_path, download_token, is_shared, like_count, obtain_count,
created_at, updated_at, sharing_at
`

func scanLiveryActionRecord(scanner interface{ Scan(...any) error }) (liveryActionRecord, error) {
	var rec liveryActionRecord
	err := scanner.Scan(
		&rec.id, &rec.uid, &rec.ownerUserID, &rec.shape, &rec.stickerDLC, &rec.name,
		&rec.index, &rec.partsCount, &rec.dataPath, &rec.thumbnailPath, &rec.texturePath,
		&rec.downloadToken, &rec.isShared, &rec.likeCount, &rec.obtainCount,
		&rec.createdAt, &rec.updatedAt, &rec.sharingAt,
	)
	return rec, err
}

func (s *server) loadLiveryActionByID(id int64) (liveryActionRecord, error) {
	return scanLiveryActionRecord(s.db.QueryRow(`SELECT `+liveryActionSelectColumns+` FROM liveries WHERE id = ?`, id))
}

func (s *server) loadLiveryActionByUID(uid string) (liveryActionRecord, error) {
	return scanLiveryActionRecord(s.db.QueryRow(`SELECT `+liveryActionSelectColumns+` FROM liveries WHERE uid = ?`, uid))
}

func (s *server) loadOwnedLiveryBySlot(userID int64, shape, index int) (liveryActionRecord, error) {
	return scanLiveryActionRecord(s.db.QueryRow(`
SELECT `+liveryActionSelectColumns+`
FROM liveries
WHERE owner_user_id = ? AND shape = ? AND livery_index = ?
LIMIT 1
`, userID, shape, index))
}

func (s *server) userCanAccessLivery(rec liveryActionRecord, userID int64) bool {
	if rec.ownerUserID == userID || rec.isShared == 1 {
		return true
	}
	var obtained int
	err := s.db.QueryRow(`SELECT obtained FROM livery_obtains WHERE livery_uid = ? AND user_id = ?`, rec.uid, userID).Scan(&obtained)
	return err == nil && obtained != 0
}

// handleGetMyLiveries 返回当前用户自己的涂装列表。
// IDA 已确认：客户端解析器 sub_14059A030 读取 data 数组，每项复用 sub_14059A690。
func (s *server) handleGetMyLiveries(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input getMyLiveriesRequest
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

	baseURL := liveryRequestBaseURL(c)
	rows, err := s.db.Query(`
SELECT l.id, l.uid, l.owner_user_id, l.shape, l.sticker_dlc, l.name, l.livery_index, l.parts_count,
       l.download_token, l.is_shared, l.like_count, l.obtain_count, l.created_at, l.updated_at, l.sharing_at,
       COALESCE(o.obtained, 0) AS obtained,
       COALESCE(k.liked, 0) AS liked
FROM liveries l
LEFT JOIN livery_obtains o ON o.livery_uid = l.uid AND o.user_id = ?
LEFT JOIN livery_likes k ON k.livery_uid = l.uid AND k.user_id = ?
WHERE l.owner_user_id = ?
ORDER BY l.shape ASC, l.livery_index ASC, l.id ASC
`, current.UserID, current.UserID, current.UserID)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	items := make([]liveryItem, 0)
	for rows.Next() {
		var item liveryItem
		var uid string
		var ownerUserID int64
		var stickerDLC, isShared, obtained, liked int
		var createdAt, updatedAt, sharingAt int64
		if err := rows.Scan(
			&item.ID, &uid, &ownerUserID, &item.Shape, &stickerDLC, &item.Name,
			&item.Index, &item.PartsCount, &item.DownloadInfos.DownloadToken,
			&isShared, &item.LikeCount, &item.ObtainCount, &createdAt, &updatedAt, &sharingAt,
			&obtained, &liked,
		); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		items = append(items, buildLiveryItem(item, current.UserID, uid, ownerUserID, stickerDLC, isShared, obtained, liked, createdAt, updatedAt, sharingAt, baseURL))
	}
	if err := rows.Err(); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data:       items,
	})
}

// handleRenameLivery 处理 renameLivery。
// IDA 已确认：请求使用 livery_shape + livery_index 定位当前用户自己的槽位，
// 响应必须包含 data.livery_shape、data.livery_index、data.livery_new_name、data.success。
func (s *server) handleRenameLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input renameLiveryRequest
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

	newName := cleanLiveryName(input.LiveryNewName)
	if input.LiveryShape < 0 || input.LiveryIndex < 0 || newName == "" {
		s.writeRenameLiveryResult(c, input.LiveryShape, input.LiveryIndex, newName, false)
		return
	}
	rec, err := s.loadOwnedLiveryBySlot(current.UserID, input.LiveryShape, input.LiveryIndex)
	if err == sql.ErrNoRows {
		s.writeRenameLiveryResult(c, input.LiveryShape, input.LiveryIndex, newName, false)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if _, err := s.db.Exec(`UPDATE liveries SET name = ?, updated_at = ? WHERE id = ?`, newName, nowUnix(), rec.id); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	s.writeRenameLiveryResult(c, rec.shape, rec.index, newName, true)
}

func (s *server) writeRenameLiveryResult(c *gin.Context, shape, index int, newName string, success bool) {
	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data: gin.H{
			"livery_shape":    shape,
			"livery_index":    index,
			"livery_new_name": newName,
			"success":         success,
		},
	})
}

// handleDeleteLivery 处理 deleteLivery。
// IDA 已确认：请求使用 livery_shape + livery_index 定位，响应只需 data.success。
func (s *server) handleDeleteLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input deleteLiveryRequest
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

	if input.LiveryShape < 0 || input.LiveryIndex < 0 {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	rec, err := s.loadOwnedLiveryBySlot(current.UserID, input.LiveryShape, input.LiveryIndex)
	if err == sql.ErrNoRows {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if err := s.deleteLiveryRecordAndFiles(rec); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	s.writeSimpleLiverySuccess(c, true)
}

func (s *server) writeSimpleLiverySuccess(c *gin.Context, success bool) {
	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data: gin.H{
			"success": success,
		},
	})
}

// handleDuplicateLivery 处理 duplicateLivery。
// IDA 已确认：请求字段为 livery_index（目标槽位）、livery_shape、livery_name、
// livery_ref_index（源槽位），响应只需 data.success。
func (s *server) handleDuplicateLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input duplicateLiveryRequest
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

	if input.LiveryShape < 0 || input.LiveryIndex < 0 || input.LiveryRefIndex < 0 {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	src, err := s.loadOwnedLiveryBySlot(current.UserID, input.LiveryShape, input.LiveryRefIndex)
	if err == sql.ErrNoRows {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	taken, err := s.adminLiverySlotTaken(current.UserID, input.LiveryShape, input.LiveryIndex, 0)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if taken {
		s.writeSimpleLiverySuccess(c, false)
		return
	}

	dataBytes, err := os.ReadFile(s.resolveStoredAssetPath(src.dataPath))
	if err != nil {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	thumbnailBytes, err := os.ReadFile(s.resolveStoredAssetPath(src.thumbnailPath))
	if err != nil {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	textureBytes, err := os.ReadFile(s.resolveStoredAssetPath(src.texturePath))
	if err != nil {
		s.writeSimpleLiverySuccess(c, false)
		return
	}

	name := cleanLiveryName(input.LiveryName)
	if name == "" {
		name = src.name
	}
	now := nowUnix()
	pendingUID := "pending_" + randomHex(8)
	result, err := s.db.Exec(`
INSERT INTO liveries (uid, owner_user_id, shape, sticker_dlc, name, livery_index, parts_count, data_path, thumbnail_path, texture_path, download_token, is_shared, created_at, updated_at, sharing_at)
VALUES (?, ?, ?, ?, ?, ?, ?, '', '', '', '', 0, ?, ?, 0)
`, pendingUID, current.UserID, input.LiveryShape, src.stickerDLC, name, input.LiveryIndex, src.partsCount, now, now)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	newID, err := result.LastInsertId()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	uid := strconv.FormatInt(newID, 10)
	absDir := s.liveryDir(input.LiveryShape, uid)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		s.deleteLiveryRecord(pendingUID)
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
SET uid = ?, data_path = ?, thumbnail_path = ?, texture_path = ?, download_token = ?
WHERE id = ? AND uid = ?
`, uid, dataPath, thumbnailPath, texturePath, downloadToken, newID, pendingUID); err != nil {
		s.cleanupLiveryUpload(absDir, uid, pendingUID)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	_, _ = s.db.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = 1, updated_at = excluded.updated_at
`, uid, current.UserID, now, now)
	s.writeSimpleLiverySuccess(c, true)
}

// handleShareLivery 处理 catalog/share。
// IDA 已确认：请求字段 id/uid/name/share；响应解析器要求
// success、error_code、id、uid、content_type、cancelled。
// cancelled=1 时客户端不会继续拉取资源，因此取消分享返回 cancelled=true。
func (s *server) handleShareLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input shareLiveryRequest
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

	respondFailure := func(id int64, uid string) {
		c.JSON(http.StatusOK, gin.H{
			"status": 0, "status_text": "Success", "msg": "", "date": nowUnix(),
			"data": gin.H{
				"success": false, "error_code": 1, "id": id, "uid": uid,
				"content_type": 0, "cancelled": true,
			},
		})
	}
	if input.ID <= 0 {
		respondFailure(input.ID, input.UID)
		return
	}
	rec, err := s.loadLiveryActionByID(input.ID)
	if err == sql.ErrNoRows || (err == nil && rec.ownerUserID != current.UserID) {
		respondFailure(input.ID, input.UID)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if input.UID != "" && input.UID != rec.uid && input.UID != strconv.FormatInt(rec.id, 10) {
		respondFailure(input.ID, input.UID)
		return
	}
	now := nowUnix()
	shared := boolToInt(input.Share)
	var sharingAt = rec.sharingAt
	if input.Share && sharingAt == 0 {
		sharingAt = now
	}
	if _, err := s.db.Exec(`UPDATE liveries SET is_shared = ?, sharing_at = ?, updated_at = ? WHERE id = ?`, shared, sharingAt, now, rec.id); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status": 0, "status_text": "Success", "msg": "", "date": now,
		"data": gin.H{
			"success": true, "error_code": 0, "id": rec.id, "uid": rec.uid,
			"content_type": 0, "cancelled": !input.Share,
		},
	})
}

// handleLikeLivery 处理 catalog/like。
// IDA 已确认：请求字段 id/like；响应使用通用 content 解析器，需要 id/uid/content_type/cancelled。
func (s *server) handleLikeLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input likeLiveryRequest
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

	respond := func(success bool, id int64, uid string, cancelled bool) {
		c.JSON(http.StatusOK, gin.H{
			"status": 0, "status_text": "Success", "msg": "", "date": nowUnix(),
			"data": gin.H{
				"success": success, "error_code": boolToInt(!success), "id": id, "uid": uid,
				"content_type": 0, "cancelled": cancelled,
			},
		})
	}
	if input.ID <= 0 {
		respond(false, input.ID, "", true)
		return
	}
	rec, err := s.loadLiveryActionByID(input.ID)
	if err == sql.ErrNoRows || (err == nil && !(rec.isShared == 1 || rec.ownerUserID == current.UserID)) {
		respond(false, input.ID, "", true)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer tx.Rollback()
	now := nowUnix()
	var previousLiked int
	err = tx.QueryRow(`SELECT liked FROM livery_likes WHERE livery_uid = ? AND user_id = ?`, rec.uid, current.UserID).Scan(&previousLiked)
	if err != nil && err != sql.ErrNoRows {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	newLiked := boolToInt(input.Like)
	if _, err := tx.Exec(`
INSERT INTO livery_likes (livery_uid, user_id, liked, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET liked = excluded.liked, updated_at = excluded.updated_at
`, rec.uid, current.UserID, newLiked, now, now); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if previousLiked == 0 && input.Like {
		if _, err := tx.Exec(`UPDATE liveries SET like_count = like_count + 1, updated_at = ? WHERE uid = ?`, now, rec.uid); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	} else if previousLiked != 0 && !input.Like {
		if _, err := tx.Exec(`UPDATE liveries SET like_count = CASE WHEN like_count > 0 THEN like_count - 1 ELSE 0 END, updated_at = ? WHERE uid = ?`, now, rec.uid); err != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	respond(true, rec.id, rec.uid, false)
}

// handleStealLivery 处理 catalog/steal。
// IDA 已确认：请求字段 livery_id；响应只需 data.success。
// 语义按“偷取/加入已获得状态”实现：目标必须公开或属于本人，事务内更新获得状态和计数。
func (s *server) handleStealLivery(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input stealLiveryRequest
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

	if input.LiveryID <= 0 {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	rec, err := s.loadLiveryActionByID(input.LiveryID)
	if err == sql.ErrNoRows || (err == nil && !(rec.isShared == 1 || rec.ownerUserID == current.UserID)) {
		s.writeSimpleLiverySuccess(c, false)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	success, err := s.markLiveryObtained(rec, current.UserID, true)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	s.writeSimpleLiverySuccess(c, success)
}

// handleDownloadLivery / handleDownloadLiveryEditionData 处理客户端的下载信息查询。
// IDA 已确认：响应 data 必须包含 success、download_path_texture、download_token、parts_count。
func (s *server) handleDownloadLivery(c *gin.Context) {
	s.handleDownloadLiveryInfo(c)
}

func (s *server) handleDownloadLiveryEditionData(c *gin.Context) {
	s.handleDownloadLiveryInfo(c)
}

func (s *server) handleDownloadLiveryInfo(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input downloadLiveryRequest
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

	respondFailure := func() {
		c.JSON(http.StatusOK, gin.H{
			"status": 0, "status_text": "Success", "msg": "", "date": nowUnix(),
			"data": gin.H{
				"success": false, "download_path_texture": "", "download_token": "",
				"parts_count": 0, "download_path_data": "", "download_path_thumbnail": "",
			},
		})
	}
	rec, ok := s.resolveDownloadLiveryRecord(input, current.UserID)
	if !ok {
		respondFailure()
		return
	}
	if !s.userCanAccessLivery(rec, current.UserID) {
		respondFailure()
		return
	}
	baseURL := liveryRequestBaseURL(c)
	c.JSON(http.StatusOK, gin.H{
		"status": 0, "status_text": "Success", "msg": "", "date": nowUnix(),
		"data": gin.H{
			"success":                 true,
			"download_path_texture":   liveryAssetURL(baseURL, rec.uid, "texture", rec.downloadToken, rec.updatedAt),
			"download_token":          rec.downloadToken,
			"parts_count":             rec.partsCount,
			"download_path_data":      liveryAssetURL(baseURL, rec.uid, "data", rec.downloadToken, rec.updatedAt),
			"download_path_thumbnail": liveryAssetURL(baseURL, rec.uid, "thumbnail.png", rec.downloadToken, rec.updatedAt),
			"id":                      rec.id,
			"uid":                     rec.uid,
			"shape":                   rec.shape,
			"index":                   rec.index,
			"name":                    rec.name,
		},
	})
}

func (s *server) resolveDownloadLiveryRecord(input downloadLiveryRequest, userID int64) (liveryActionRecord, bool) {
	id := input.ID
	if input.LiveryID > 0 {
		id = input.LiveryID
	}
	if id > 0 {
		rec, err := s.loadLiveryActionByID(id)
		return rec, err == nil
	}
	if strings.TrimSpace(input.UID) != "" {
		rec, err := s.loadLiveryActionByUID(strings.TrimSpace(input.UID))
		return rec, err == nil
	}
	if input.LiveryShape >= 0 && input.LiveryIndex >= 0 {
		if rec, err := s.loadOwnedLiveryBySlot(userID, input.LiveryShape, input.LiveryIndex); err == nil {
			return rec, true
		}
		var rec liveryActionRecord
		rec, err := scanLiveryActionRecord(s.db.QueryRow(`
SELECT `+liveryActionSelectColumns+`
FROM liveries
WHERE shape = ? AND livery_index = ? AND is_shared = 1
ORDER BY updated_at DESC, id DESC
LIMIT 1
`, input.LiveryShape, input.LiveryIndex))
		return rec, err == nil
	}
	return liveryActionRecord{}, false
}

// handleUploadLiveryPart 处理 uploadLiveryPart。
// IDA 已确认：响应 data 必须包含 upload_ok、part_id、is_last。
// 请求结构尚未在客户端找到直接组包函数，因此对 id/part 字段做兼容处理；
// 若携带现有涂装 id 会刷新其 updated_at，其余情况原样确认分片。
func (s *server) handleUploadLiveryPart(c *gin.Context) {
	rawJWT, err := readRawBody(c)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	var input uploadLiveryPartRequest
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

	partID := input.PartID
	if partID == 0 && input.PartIndex != 0 {
		partID = input.PartIndex
	}
	uploadOK := true
	id := input.ID
	if input.LiveryID > 0 {
		id = input.LiveryID
	}
	if id > 0 {
		rec, err := s.loadLiveryActionByID(id)
		if err == sql.ErrNoRows || (err == nil && rec.ownerUserID != current.UserID) {
			uploadOK = false
		} else if err == nil {
			_, _ = s.db.Exec(`UPDATE liveries SET updated_at = ? WHERE id = ?`, nowUnix(), rec.id)
		} else {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}
	c.JSON(http.StatusOK, apiResponse{
		Status:     0,
		StatusText: "Success",
		Date:       nowUnix(),
		Data: gin.H{
			"upload_ok": uploadOK,
			"part_id":   partID,
			"is_last":   input.IsLast,
		},
	})
}

func cleanLiveryName(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\x00", ""))
	if len(value) > 256 {
		value = value[:256]
	}
	return value
}

// deleteLiveryRecordAndFiles 事务删除涂装及其用户关系，并删除受限范围内的文件目录。
func (s *server) deleteLiveryRecordAndFiles(rec liveryActionRecord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM livery_obtains WHERE livery_uid = ?`, rec.uid); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM livery_likes WHERE livery_uid = ?`, rec.uid); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM liveries WHERE id = ?`, rec.id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	root := s.liveryRootDir()
	candidates := []string{s.liveryDir(rec.shape, rec.uid)}
	for _, stored := range []string{rec.dataPath, rec.thumbnailPath, rec.texturePath} {
		if strings.TrimSpace(stored) != "" {
			candidates = append(candidates, filepath.Dir(s.resolveStoredAssetPath(stored)))
		}
	}
	seen := map[string]bool{}
	for _, dir := range candidates {
		if strings.TrimSpace(dir) == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		if pathWithinDir(dir, root) {
			_ = os.RemoveAll(dir)
		}
	}
	return nil
}

// markLiveryObtained 事务更新用户对某涂装的获得状态及计数；本人涂装不重复计数。
func (s *server) markLiveryObtained(rec liveryActionRecord, userID int64, obtain bool) (bool, error) {
	if rec.ownerUserID == userID {
		return true, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var previousObtained int
	err = tx.QueryRow(`SELECT obtained FROM livery_obtains WHERE livery_uid = ? AND user_id = ?`, rec.uid, userID).Scan(&previousObtained)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	now := nowUnix()
	newObtained := boolToInt(obtain)
	if _, err := tx.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = excluded.obtained, updated_at = excluded.updated_at
`, rec.uid, userID, newObtained, now, now); err != nil {
		return false, err
	}
	if previousObtained == 0 && obtain {
		if _, err := tx.Exec(`UPDATE liveries SET obtain_count = obtain_count + 1, updated_at = ? WHERE uid = ?`, now, rec.uid); err != nil {
			return false, err
		}
	} else if previousObtained != 0 && !obtain {
		if _, err := tx.Exec(`UPDATE liveries SET obtain_count = CASE WHEN obtain_count > 0 THEN obtain_count - 1 ELSE 0 END, updated_at = ? WHERE uid = ?`, now, rec.uid); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// handleObtainLivery 按 IDA 验证实现：obtain=true 返回 cancelled=false，
// obtain=false 返回 cancelled=true，避免客户端在取消获得后继续走资源下载。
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

	if input.ID <= 0 {
		s.writeObtainLiveryResult(c, input.ID, "", false, true)
		return
	}
	rec, err := s.loadLiveryActionByID(input.ID)
	if err == sql.ErrNoRows || (err == nil && !(rec.isShared == 1 || rec.ownerUserID == current.UserID || s.userCanAccessLivery(rec, current.UserID))) {
		s.writeObtainLiveryResult(c, input.ID, "", false, true)
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	success, err := s.markLiveryObtained(rec, current.UserID, input.Obtain)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	log.Printf("[liveries] obtain user=%d id=%d uid=%s owner=%d obtain=%v success=%v", current.UserID, rec.id, rec.uid, rec.ownerUserID, input.Obtain, success)
	s.writeObtainLiveryResult(c, rec.id, rec.uid, success, !input.Obtain)
}
