package app

import (
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"io"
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

// adminLiveryOwnerOption 是新增/编辑表单里可供选择（或提示）的用户。
type adminLiveryOwnerOption struct {
	ID       int64
	Nickname string
}

// adminLiveryView 是后台涂装编辑器展示与编辑所需的完整行数据。
type adminLiveryView struct {
	ID            int64
	UID           string
	OwnerUserID   int64
	OwnerNickname string
	Shape         int
	StickerDLC    bool
	Name          string
	Index         int
	PartsCount    int
	IsShared      bool
	LikeCount     int
	ObtainCount   int
	DownloadToken string
	DataPath      string
	ThumbnailPath string
	TexturePath   string
	DataSize      int64
	ThumbnailSize int64
	TextureSize   int64
	DataExists    bool
	ThumbExists   bool
	TextureExists bool
	CreatedAtText string
	UpdatedAtText string
	SharingAtText string
	CreatedAtUnix int64 `json:"-"`
	UpdatedAtUnix int64 `json:"-"`
	SharingAtUnix int64 `json:"-"`
	ThumbnailURL  string
}

type adminLiveriesPageData struct {
	Liveries           []adminLiveryView
	Users              []adminLiveryOwnerOption
	DefaultOwnerUserID int64
	Message            string
}

var adminLiveriesPage = template.Must(template.New("admin-liveries").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>涂装编辑器</title>
  <style>
    body { font-family: Arial, "Microsoft YaHei", sans-serif; margin: 24px; background: #0f1720; color: #e5edf5; }
    h1 { margin-bottom: 16px; }
    h2 { font-size: 18px; margin: 0 0 12px; }
    .panel { background: #162231; border: 1px solid #2d4057; padding: 16px; margin-bottom: 16px; }
    .topnav { margin-bottom: 14px; font-size: 13px; color: #8fa8bf; }
    .topnav a { color: #7dc3ff; text-decoration: none; }
    .topnav span.sep { margin: 0 10px; }
    .msg { margin-bottom: 12px; color: #9cc7eb; white-space: pre-wrap; }
    .msg.error { color: #ff9b9b; }
    .muted { color: #8fa8bf; font-size: 12px; }
    .form-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 10px 14px; align-items: end; }
    .field { display: flex; flex-direction: column; gap: 4px; }
    .field label { font-size: 12px; color: #9cc7eb; }
    input, button, select { padding: 8px 10px; box-sizing: border-box; }
    input[type="number"] { width: 100%; }
    input[type="text"] { width: 100%; }
    .check-row { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; padding-bottom: 8px; }
    .check-row label { color: #e5edf5; font-size: 13px; }
    .actions { display: flex; gap: 10px; align-items: center; margin-top: 12px; flex-wrap: wrap; }
    button { cursor: pointer; background: #24415f; color: #e5edf5; border: 1px solid #3b5b7a; }
    button:hover { background: #2d4f73; }
    button.danger { background: #5a2a2a; border-color: #8b3a3a; color: #ffd6d6; }
    .livery-list { display: grid; grid-template-columns: 1fr; gap: 14px; }
    .livery-card { background: #162231; border: 1px solid #2d4057; padding: 14px; display: grid; grid-template-columns: 220px 1fr; gap: 16px; }
    .thumb-box { background: #0b1218; border: 1px solid #2d4057; width: 100%; min-height: 140px; display: flex; align-items: center; justify-content: center; overflow: hidden; }
    .thumb-box img { max-width: 100%; max-height: 200px; display: block; }
    .thumb-missing { color: #8fa8bf; font-size: 12px; }
    .meta { font-size: 12px; color: #b9cde0; line-height: 1.7; word-break: break-all; }
    .meta b { color: #e5edf5; }
    .card-title { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; margin-bottom: 10px; }
    .card-title .id { font-size: 16px; font-weight: bold; }
    .badge { font-size: 11px; padding: 2px 7px; border: 1px solid #3b5b7a; color: #9cc7eb; border-radius: 10px; }
    .file-row { margin-top: 10px; display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 10px; }
    @media (max-width: 760px) { .livery-card { grid-template-columns: 1fr; } }
  </style>
</head>
<body>
  <h1>涂装编辑器</h1>
  <div class="topnav">
    <a href="/admin/rotation">日赛轮换</a><span class="sep">|</span>
    <a href="/admin/daily-challenges">日赛手动配置</a><span class="sep">|</span>
    <a href="/admin/ip-whitelist">IP 白名单</a>
    <form method="post" action="/admin/logout" style="display:inline; margin-left:14px;"><button type="submit" style="padding:2px 8px; font-size:12px;">退出登录</button></form>
  </div>
  <div id="page-message" class="msg{{if .Message}} {{end}}">{{.Message}}</div>

  <div class="panel">
    <h2>新增涂装</h2>
    <form id="create-livery-form" enctype="multipart/form-data" method="post" action="/admin/liveries">
      <div class="form-grid">
        <div class="field">
          <label>所有者用户 ID</label>
          <input type="number" name="owner_user_id" min="1" value="{{.DefaultOwnerUserID}}" list="owner-user-list" required>
        </div>
        <div class="field">
          <label>涂装名称</label>
          <input type="text" name="livery_name" placeholder="输入涂装名称" required>
        </div>
        <div class="field">
          <label>车辆模板 shape</label>
          <input type="number" name="shape" min="0" placeholder="例如 0" required>
        </div>
        <div class="field">
          <label>存储槽位 index（留空自动递增）</label>
          <input type="number" name="livery_index" min="0" placeholder="留空自动分配（0 - 99）">
        </div>
        <div class="field">
          <label>零件数量 parts_count</label>
          <input type="number" name="parts_count" min="0" value="0">
        </div>
      </div>
      <div class="check-row" style="margin-top:10px;">
        <label><input type="checkbox" name="sticker_dlc" value="1"> 需要贴纸 DLC（sticker_dlc）</label>
        <label><input type="checkbox" name="is_shared" value="1" checked> 公开到目录（is_shared）</label>
        <span class="muted">当前用户列表：{{range $i, $u := .Users}}{{if $i}}，{{end}}{{$u.ID}}（{{$u.Nickname}}）{{else}}无{{end}}</span>
      </div>
      <div class="file-row">
        <div class="field">
          <label>data.bin（涂装参数，必填）</label>
          <input type="file" name="data_file" required>
        </div>
        <div class="field">
          <label>texture.bin（贴图/烘焙数据，必填）</label>
          <input type="file" name="texture_file" required>
        </div>
        <div class="field">
          <label>thumbnail.png（缩略图，必填）</label>
          <input type="file" name="thumbnail_file" accept="image/*" required>
        </div>
      </div>
      <div class="actions">
        <button type="submit">新增涂装</button>
        <span class="muted">同一用户、同一车辆模板下槽位 index 不能重复；留空时按当前最大槽位 + 1 自动分配；新增后会写入 data/liveries/shape_&lt;shape&gt;/&lt;uid&gt;/。</span>
      </div>
    </form>
    <datalist id="owner-user-list">
      {{range .Users}}<option value="{{.ID}}">{{.Nickname}}</option>{{end}}
    </datalist>
  </div>

  <div class="panel">
    <h2>已有涂装（{{len .Liveries}}）</h2>
    {{if .Liveries}}
    <div class="livery-list">
      {{range .Liveries}}
      <div class="livery-card" data-livery-id="{{.ID}}">
        <div>
          <div class="thumb-box">
            {{if .ThumbExists}}<img src="{{.ThumbnailURL}}" alt="涂装缩略图" loading="lazy" decoding="async">{{else}}<span class="thumb-missing">缺少缩略图</span>{{end}}
          </div>
          <div class="meta" style="margin-top:8px;">
            <b>ID：</b>{{.ID}}<br>
            <b>UID：</b>{{.UID}}<br>
            <b>所有者：</b>{{.OwnerUserID}}{{if .OwnerNickname}}（{{.OwnerNickname}}）{{end}}<br>
            <b>创建：</b>{{.CreatedAtText}}<br>
            <b>更新：</b>{{.UpdatedAtText}}<br>
            <b>分享时间：</b>{{.SharingAtText}}<br>
            <b>下载令牌：</b>{{.DownloadToken}}
          </div>
        </div>
        <div>
          <div class="card-title">
            <span class="id">{{.Name}}</span>
            <span class="badge">shape {{.Shape}}</span>
            <span class="badge">index {{.Index}}</span>
            {{if .IsShared}}<span class="badge">已分享</span>{{else}}<span class="badge">私有</span>{{end}}
            {{if .StickerDLC}}<span class="badge">sticker_dlc</span>{{end}}
            <span class="badge">赞 {{.LikeCount}}</span>
            <span class="badge">获取 {{.ObtainCount}}</span>
            <span class="badge">parts {{.PartsCount}}</span>
          </div>
          <form class="update-livery-form" enctype="multipart/form-data" method="post" action="/admin/liveries/{{.ID}}">
            <input type="hidden" name="sticker_dlc_present" value="1">
            <input type="hidden" name="is_shared_present" value="1">
            <div class="form-grid">
              <div class="field">
                <label>涂装名称</label>
                <input type="text" name="livery_name" value="{{.Name}}" required>
              </div>
              <div class="field">
                <label>所有者用户 ID</label>
                <input type="number" name="owner_user_id" min="1" value="{{.OwnerUserID}}" required>
              </div>
              <div class="field">
                <label>shape</label>
                <input type="number" name="shape" min="0" value="{{.Shape}}" required>
              </div>
              <div class="field">
                <label>index</label>
                <input type="number" name="livery_index" min="0" value="{{.Index}}" required>
              </div>
              <div class="field">
                <label>parts_count</label>
                <input type="number" name="parts_count" min="0" value="{{.PartsCount}}">
              </div>
              <div class="field">
                <label>like_count</label>
                <input type="number" name="like_count" min="0" value="{{.LikeCount}}">
              </div>
              <div class="field">
                <label>obtain_count</label>
                <input type="number" name="obtain_count" min="0" value="{{.ObtainCount}}">
              </div>
            </div>
            <div class="check-row" style="margin-top:10px;">
              <label><input type="checkbox" name="sticker_dlc" value="1"{{if .StickerDLC}} checked{{end}}> sticker_dlc</label>
              <label><input type="checkbox" name="is_shared" value="1"{{if .IsShared}} checked{{end}}> 公开到目录</label>
            </div>
            <div class="file-row">
              <div class="field">
                <label>替换 data.bin（可选，当前 {{if .DataExists}}{{.DataSize}} 字节{{else}}缺失{{end}}）</label>
                <input type="file" name="data_file">
              </div>
              <div class="field">
                <label>替换 texture.bin（可选，当前 {{if .TextureExists}}{{.TextureSize}} 字节{{else}}缺失{{end}}）</label>
                <input type="file" name="texture_file">
              </div>
              <div class="field">
                <label>替换 thumbnail.png（可选，当前 {{if .ThumbExists}}{{.ThumbnailSize}} 字节{{else}}缺失{{end}}）</label>
                <input type="file" name="thumbnail_file" accept="image/*">
              </div>
            </div>
            <div class="meta" style="margin-top:10px;">
              <b>data：</b>{{.DataPath}}<br>
              <b>thumbnail：</b>{{.ThumbnailPath}}<br>
              <b>texture：</b>{{.TexturePath}}
            </div>
            <div class="actions">
              <button type="submit">保存修改</button>
              <button type="button" class="danger delete-livery-button" data-id="{{.ID}}" data-name="{{.Name}}">删除涂装</button>
            </div>
          </form>
        </div>
      </div>
      {{end}}
    </div>
    {{else}}
    <div class="muted">当前没有任何涂装记录。</div>
    {{end}}
  </div>

  <script>
    (function () {
      const messageBox = document.getElementById('page-message')
      function setMessage(text, isError) {
        if (!messageBox) return
        messageBox.textContent = text || ''
        messageBox.className = 'msg' + (isError ? ' error' : '')
      }
      async function submitMultipart(form) {
        const response = await fetch(form.action, {
          method: 'POST',
          headers: { 'Accept': 'application/json' },
          credentials: 'same-origin',
          body: new FormData(form)
        })
        if (response.status === 401) {
          location.href = '/admin/login'
          return
        }
        let payload = null
        try { payload = await response.json() } catch (e) { payload = null }
        if (!response.ok || !payload || payload.status !== 0) {
          throw new Error((payload && (payload.msg || payload.status_text)) || ('请求失败（HTTP ' + response.status + '）'))
        }
        return payload
      }
      const createForm = document.getElementById('create-livery-form')
      if (createForm) {
        createForm.addEventListener('submit', async function (event) {
          event.preventDefault()
          setMessage('正在提交新增请求...', false)
          try {
            await submitMultipart(createForm)
            location.reload()
          } catch (error) {
            setMessage(error && error.message ? error.message : '新增失败', true)
          }
        })
      }
      document.querySelectorAll('.update-livery-form').forEach(function (form) {
        form.addEventListener('submit', async function (event) {
          event.preventDefault()
          setMessage('正在保存修改...', false)
          try {
            await submitMultipart(form)
            location.reload()
          } catch (error) {
            setMessage(error && error.message ? error.message : '保存失败', true)
          }
        })
      })
      document.querySelectorAll('.delete-livery-button').forEach(function (button) {
        button.addEventListener('click', async function () {
          const id = button.getAttribute('data-id')
          const name = button.getAttribute('data-name') || id
          if (!window.confirm('确定删除涂装 #' + id + '（' + name + '）吗？记录和文件都会删除，无法恢复。')) {
            return
          }
          setMessage('正在删除...', false)
          try {
            const response = await fetch('/admin/liveries/' + encodeURIComponent(id) + '/delete', {
              method: 'POST',
              headers: { 'Accept': 'application/json' },
              credentials: 'same-origin'
            })
            if (response.status === 401) {
              location.href = '/admin/login'
              return
            }
            let payload = null
            try { payload = await response.json() } catch (e) { payload = null }
            if (!response.ok || !payload || payload.status !== 0) {
              throw new Error((payload && (payload.msg || payload.status_text)) || '删除失败')
            }
            location.reload()
          } catch (error) {
            setMessage(error && error.message ? error.message : '删除失败', true)
          }
        })
      })
    })()
  </script>
</body>
</html>`))

func (s *server) adminFileSize(path string) (int64, bool) {
	resolved := s.resolveStoredAssetPath(path)
	if strings.TrimSpace(resolved) == "" {
		return 0, false
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return 0, false
	}
	return info.Size(), true
}

func (s *server) defaultLiveryOwnerID() int64 {
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&id); err == nil && id > 0 {
		return id
	}
	return 1
}

func (s *server) adminLiveryUsers() []adminLiveryOwnerOption {
	rows, err := s.db.Query(`SELECT id, nickname FROM users ORDER BY id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	users := make([]adminLiveryOwnerOption, 0)
	for rows.Next() {
		var item adminLiveryOwnerOption
		if err := rows.Scan(&item.ID, &item.Nickname); err != nil {
			return users
		}
		users = append(users, item)
	}
	return users
}

func (s *server) loadAdminLiveries() ([]adminLiveryView, error) {
	rows, err := s.db.Query(`
SELECT l.id, l.uid, l.owner_user_id, COALESCE(u.nickname, ''), l.shape, l.sticker_dlc, l.name,
       l.livery_index, l.parts_count, l.data_path, l.thumbnail_path, l.texture_path, l.download_token,
       l.is_shared, l.like_count, l.obtain_count, l.created_at, l.updated_at, l.sharing_at
FROM liveries l
LEFT JOIN users u ON u.id = l.owner_user_id
ORDER BY l.id DESC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]adminLiveryView, 0)
	for rows.Next() {
		var item adminLiveryView
		var stickerDLC, isShared int
		var createdAt, updatedAt, sharingAt int64
		if err := rows.Scan(
			&item.ID,
			&item.UID,
			&item.OwnerUserID,
			&item.OwnerNickname,
			&item.Shape,
			&stickerDLC,
			&item.Name,
			&item.Index,
			&item.PartsCount,
			&item.DataPath,
			&item.ThumbnailPath,
			&item.TexturePath,
			&item.DownloadToken,
			&isShared,
			&item.LikeCount,
			&item.ObtainCount,
			&createdAt,
			&updatedAt,
			&sharingAt,
		); err != nil {
			return nil, err
		}
		item.StickerDLC = stickerDLC != 0
		item.IsShared = isShared != 0
		item.CreatedAtText = formatUTC(time.Unix(createdAt, 0))
		item.UpdatedAtText = formatUTC(time.Unix(updatedAt, 0))
		if sharingAt > 0 {
			item.SharingAtText = formatUTC(time.Unix(sharingAt, 0))
		} else {
			item.SharingAtText = "—"
		}
		item.UpdatedAtUnix = updatedAt
		item.CreatedAtUnix = createdAt
		item.SharingAtUnix = sharingAt
		item.DataSize, item.DataExists = s.adminFileSize(item.DataPath)
		item.ThumbnailSize, item.ThumbExists = s.adminFileSize(item.ThumbnailPath)
		item.TextureSize, item.TextureExists = s.adminFileSize(item.TexturePath)
		item.ThumbnailURL = "/admin/liveries/" + strconv.FormatInt(item.ID, 10) + "/thumb?v=" + strconv.FormatInt(updatedAt, 10)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *server) handleAdminLiveriesPage(c *gin.Context) {
	items, err := s.loadAdminLiveries()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"liveries": items}})
		return
	}
	renderHTMLTemplate(c, adminLiveriesPage, adminLiveriesPageData{
		Liveries:           items,
		Users:              s.adminLiveryUsers(),
		DefaultOwnerUserID: s.defaultLiveryOwnerID(),
		Message:            strings.TrimSpace(c.Query("message")),
	})
}

func parseAdminFormInt64(c *gin.Context, key string, fallback int64) (int64, error) {
	raw := strings.TrimSpace(c.PostForm(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s 必须是整数", key)
	}
	return value, nil
}

func parseAdminFormInt(c *gin.Context, key string, fallback int) (int, error) {
	raw := strings.TrimSpace(c.PostForm(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s 必须是整数", key)
	}
	return value, nil
}

func parseAdminFormCheckbox(c *gin.Context, key string) bool {
	switch strings.ToLower(strings.TrimSpace(c.PostForm(key))) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

func adminPostFormHas(c *gin.Context, key string) bool {
	if c.Request == nil || c.Request.PostForm == nil {
		return false
	}
	_, ok := c.Request.PostForm[key]
	return ok
}

func readAdminUploadedFile(c *gin.Context, field string) ([]byte, bool, error) {
	header, err := c.FormFile(field)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if header == nil || strings.TrimSpace(header.Filename) == "" {
		return nil, false, nil
	}
	file, err := header.Open()
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (s *server) writeAdminLiveryResponse(c *gin.Context, data interface{}, message string) {
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: data})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/liveries?message="+url.QueryEscape(message))
}

func (s *server) adminLiverySlotTaken(ownerID int64, shape, index int, excludeID int64) (bool, error) {
	var existingID int64
	err := s.db.QueryRow(`
SELECT id FROM liveries
WHERE owner_user_id = ? AND shape = ? AND livery_index = ? AND id <> ?
LIMIT 1
`, ownerID, shape, index, excludeID).Scan(&existingID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *server) handleAdminLiveryCreate(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(64 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		s.writeError(c, http.StatusBadRequest, "INVALID_FORM", err.Error())
		return
	}
	name := strings.TrimSpace(c.PostForm("livery_name"))
	if name == "" {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "涂装名称不能为空")
		return
	}
	ownerID, err := parseAdminFormInt64(c, "owner_user_id", 0)
	if err != nil || ownerID <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "所有者用户 ID 必须大于 0")
		return
	}
	shape, err := parseAdminFormInt(c, "shape", -1)
	if err != nil || shape < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "shape 不能小于 0")
		return
	}
	indexRaw := strings.TrimSpace(c.PostForm("livery_index"))
	var index int
	if indexRaw == "" {
		autoIndex, autoErr := s.nextAvailableLiveryIndex(ownerID, shape)
		if autoErr != nil {
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", autoErr.Error())
			return
		}
		if autoIndex < 0 {
			s.writeError(c, http.StatusConflict, "SLOT_FULL", "该用户在该 shape 下已无可用槽位")
			return
		}
		index = autoIndex
	} else {
		index, err = parseAdminFormInt(c, "livery_index", 0)
		if err != nil || index < 0 {
			s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "livery_index 不能小于 0")
			return
		}
	}
	partsCount, err := parseAdminFormInt(c, "parts_count", 0)
	if err != nil || partsCount < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "parts_count 不能小于 0")
		return
	}
	stickerDLC := parseAdminFormCheckbox(c, "sticker_dlc")
	isShared := parseAdminFormCheckbox(c, "is_shared")

	taken, err := s.adminLiverySlotTaken(ownerID, shape, index, 0)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if taken {
		s.writeError(c, http.StatusConflict, "SLOT_TAKEN", "该用户在该 shape 下已经占用了这个 livery_index")
		return
	}

	dataBytes, ok, err := readAdminUploadedFile(c, "data_file")
	if err != nil || !ok || len(dataBytes) == 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "请选择非空的 data.bin")
		return
	}
	textureBytes, ok, err := readAdminUploadedFile(c, "texture_file")
	if err != nil || !ok || len(textureBytes) == 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "请选择非空的 texture.bin")
		return
	}
	thumbnailBytes, ok, err := readAdminUploadedFile(c, "thumbnail_file")
	if err != nil || !ok || len(thumbnailBytes) == 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "请选择非空的 thumbnail.png")
		return
	}

	now := nowUnix()
	sharingAt := int64(0)
	if isShared {
		sharingAt = now
	}
	tx, err := s.db.Begin()
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	pendingUID := "pending_" + randomHex(8)
	result, err := tx.Exec(`
INSERT INTO liveries (uid, owner_user_id, shape, sticker_dlc, name, livery_index, parts_count, data_path, thumbnail_path, texture_path, download_token, is_shared, created_at, updated_at, sharing_at)
VALUES (?, ?, ?, ?, ?, ?, ?, '', '', '', '', ?, ?, ?, ?)
`, pendingUID, ownerID, shape, boolToInt(stickerDLC), name, index, partsCount, boolToInt(isShared), now, now, sharingAt)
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
	absDir := s.liveryDir(shape, uid)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	dataPath := filepath.ToSlash(filepath.Join(absDir, "data.bin"))
	thumbnailPath := filepath.ToSlash(filepath.Join(absDir, "thumbnail.png"))
	texturePath := filepath.ToSlash(filepath.Join(absDir, "texture.bin"))
	if err := writeFileAtomic(dataPath, dataBytes); err != nil {
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(texturePath, textureBytes); err != nil {
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	if err := writeFileAtomic(thumbnailPath, thumbnailBytes); err != nil {
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
		return
	}
	downloadToken := "token_livery_" + uid
	if _, err := tx.Exec(`
UPDATE liveries
SET uid = ?, data_path = ?, thumbnail_path = ?, texture_path = ?, download_token = ?
WHERE id = ? AND uid = ?
`, uid, dataPath, thumbnailPath, texturePath, downloadToken, liveryID, pendingUID); err != nil {
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if _, err := tx.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = 1, updated_at = excluded.updated_at
`, uid, ownerID, now, now); err != nil {
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		tx = nil
		_ = os.RemoveAll(absDir)
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	tx = nil
	s.writeAdminLiveryResponse(c, gin.H{"id": liveryID, "uid": uid}, "涂装已新增")
}

// adminLiveryFileNames 依次返回 data/thumbnail/texture 三个固定文件名。
func adminLiveryFileNames() []string {
	return []string{"data.bin", "thumbnail.png", "texture.bin"}
}

func (s *server) handleAdminLiveryUpdate(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "涂装 ID 无效")
		return
	}
	if err := c.Request.ParseMultipartForm(64 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		s.writeError(c, http.StatusBadRequest, "INVALID_FORM", err.Error())
		return
	}

	var old adminLiveryView
	var oldStickerDLC, oldIsShared int
	err = s.db.QueryRow(`
SELECT id, uid, owner_user_id, shape, sticker_dlc, name, livery_index, parts_count,
       data_path, thumbnail_path, texture_path, download_token, is_shared, like_count, obtain_count, created_at, updated_at, sharing_at
FROM liveries WHERE id = ?
`, id).Scan(
		&old.ID, &old.UID, &old.OwnerUserID, &old.Shape, &oldStickerDLC, &old.Name, &old.Index, &old.PartsCount,
		&old.DataPath, &old.ThumbnailPath, &old.TexturePath, &old.DownloadToken, &oldIsShared,
		&old.LikeCount, &old.ObtainCount, &old.CreatedAtUnix, &old.UpdatedAtUnix, &old.SharingAtUnix,
	)
	if err == sql.ErrNoRows {
		s.writeError(c, http.StatusNotFound, "NOT_FOUND", "涂装不存在")
		return
	}
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	old.StickerDLC = oldStickerDLC != 0
	old.IsShared = oldIsShared != 0

	name := old.Name
	if adminPostFormHas(c, "livery_name") {
		name = strings.TrimSpace(c.PostForm("livery_name"))
	}
	if name == "" {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "涂装名称不能为空")
		return
	}
	ownerID, err := parseAdminFormInt64(c, "owner_user_id", old.OwnerUserID)
	if err != nil || ownerID <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "所有者用户 ID 必须大于 0")
		return
	}
	shape, err := parseAdminFormInt(c, "shape", -1)
	if err != nil || shape < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "shape 不能小于 0")
		return
	}
	index, err := parseAdminFormInt(c, "livery_index", old.Index)
	if err != nil || index < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "livery_index 不能小于 0")
		return
	}
	partsCount, err := parseAdminFormInt(c, "parts_count", old.PartsCount)
	if err != nil || partsCount < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "parts_count 不能小于 0")
		return
	}
	likeCount, err := parseAdminFormInt(c, "like_count", old.LikeCount)
	if err != nil || likeCount < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "like_count 不能小于 0")
		return
	}
	obtainCount, err := parseAdminFormInt(c, "obtain_count", old.ObtainCount)
	if err != nil || obtainCount < 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "obtain_count 不能小于 0")
		return
	}
	stickerDLC := old.StickerDLC
	if adminPostFormHas(c, "sticker_dlc_present") {
		stickerDLC = parseAdminFormCheckbox(c, "sticker_dlc")
	} else if adminPostFormHas(c, "sticker_dlc") {
		stickerDLC = parseAdminFormCheckbox(c, "sticker_dlc")
	}
	isShared := old.IsShared
	if adminPostFormHas(c, "is_shared_present") {
		isShared = parseAdminFormCheckbox(c, "is_shared")
	} else if adminPostFormHas(c, "is_shared") {
		isShared = parseAdminFormCheckbox(c, "is_shared")
	}

	taken, err := s.adminLiverySlotTaken(ownerID, shape, index, id)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if taken {
		s.writeError(c, http.StatusConflict, "SLOT_TAKEN", "该用户在该 shape 下已经占用了这个 livery_index")
		return
	}

	newDir := s.liveryDir(shape, old.UID)
	oldDir := ""
	if resolved := s.resolveStoredAssetPath(old.DataPath); resolved != "" {
		oldDir = filepath.Dir(resolved)
	}
	if oldDir == "" {
		oldDir = s.liveryDir(old.Shape, old.UID)
	}
	dirChanged := false
	if filepath.Clean(oldDir) != filepath.Clean(newDir) {
		dirChanged = true
		if err := os.MkdirAll(newDir, 0755); err != nil {
			s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", err.Error())
			return
		}
		oldPaths := []string{old.DataPath, old.ThumbnailPath, old.TexturePath}
		for i, fileName := range adminLiveryFileNames() {
			src := s.resolveStoredAssetPath(oldPaths[i])
			dst := filepath.Join(newDir, fileName)
			if src != "" {
				if content, readErr := os.ReadFile(src); readErr == nil {
					if writeErr := writeFileAtomic(dst, content); writeErr != nil {
						_ = os.RemoveAll(newDir)
						s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", writeErr.Error())
						return
					}
				} else if !errors.Is(readErr, os.ErrNotExist) {
					_ = os.RemoveAll(newDir)
					s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", readErr.Error())
					return
				}
			}
		}
	}

	replacements := []struct {
		field string
		file  string
	}{
		{"data_file", "data.bin"},
		{"texture_file", "texture.bin"},
		{"thumbnail_file", "thumbnail.png"},
	}
	for _, item := range replacements {
		content, ok, readErr := readAdminUploadedFile(c, item.field)
		if readErr != nil {
			if dirChanged {
				_ = os.RemoveAll(newDir)
			}
			s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", readErr.Error())
			return
		}
		if !ok || len(content) == 0 {
			continue
		}
		if writeErr := writeFileAtomic(filepath.Join(newDir, item.file), content); writeErr != nil {
			if dirChanged {
				_ = os.RemoveAll(newDir)
			}
			s.writeError(c, http.StatusInternalServerError, "FILE_ERROR", writeErr.Error())
			return
		}
	}

	now := nowUnix()
	sharingAt := old.SharingAtUnix
	if isShared && sharingAt == 0 {
		sharingAt = now
	}
	newPaths := []string{
		filepath.ToSlash(filepath.Join(newDir, "data.bin")),
		filepath.ToSlash(filepath.Join(newDir, "thumbnail.png")),
		filepath.ToSlash(filepath.Join(newDir, "texture.bin")),
	}
	if dirChanged {
		for _, p := range newPaths {
			if _, ok := s.adminFileSize(p); !ok {
				_ = os.RemoveAll(newDir)
				s.writeError(c, http.StatusBadRequest, "FILE_MISSING", "修改 shape 时旧文件缺失，请同时上传替换文件")
				return
			}
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		if dirChanged {
			_ = os.RemoveAll(newDir)
		}
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err := tx.Exec(`
UPDATE liveries
SET owner_user_id = ?, shape = ?, sticker_dlc = ?, name = ?, livery_index = ?, parts_count = ?,
    data_path = ?, thumbnail_path = ?, texture_path = ?, is_shared = ?, like_count = ?, obtain_count = ?,
    updated_at = ?, sharing_at = ?
WHERE id = ?
`, ownerID, shape, boolToInt(stickerDLC), name, index, partsCount,
		newPaths[0], newPaths[1], newPaths[2], boolToInt(isShared), likeCount, obtainCount,
		now, sharingAt, id); err != nil {
		if dirChanged {
			_ = os.RemoveAll(newDir)
		}
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if ownerID != old.OwnerUserID {
		log.Printf("[admin] livery owner change id=%d uid=%s old=%d new=%d", id, old.UID, old.OwnerUserID, ownerID)
		// 转移涂装所有者时保留原所有者的"已获取"记录：原所有者仍应能在
		// "我的涂装/已下载"列表（LAN 选车时的涂装列表，tab=1）里看到并使用这件涂装；
		// 之前这里直接 DELETE 会导致改 owner 后原账号在 LAN 里看不到该涂装。
		if _, err := tx.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = 1, updated_at = excluded.updated_at
`, old.UID, old.OwnerUserID, now, now); err != nil {
			if dirChanged {
				_ = os.RemoveAll(newDir)
			}
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		if _, err := tx.Exec(`
INSERT INTO livery_obtains (livery_uid, user_id, obtained, created_at, updated_at)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(livery_uid, user_id) DO UPDATE SET obtained = 1, updated_at = excluded.updated_at
`, old.UID, ownerID, now, now); err != nil {
			if dirChanged {
				_ = os.RemoveAll(newDir)
			}
			s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		tx = nil
		if dirChanged {
			_ = os.RemoveAll(newDir)
		}
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	tx = nil
	if dirChanged && pathWithinDir(oldDir, s.liveryRootDir()) {
		_ = os.RemoveAll(oldDir)
	}
	s.writeAdminLiveryResponse(c, gin.H{"id": id, "uid": old.UID}, "涂装已更新")
}

func (s *server) handleAdminLiveryDelete(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "涂装 ID 无效")
		return
	}
	var uid, dataPath, thumbnailPath, texturePath string
	var shape int
	err = s.db.QueryRow(`
SELECT uid, shape, data_path, thumbnail_path, texture_path FROM liveries WHERE id = ?
`, id).Scan(&uid, &shape, &dataPath, &thumbnailPath, &texturePath)
	if err == sql.ErrNoRows {
		s.writeError(c, http.StatusNotFound, "NOT_FOUND", "涂装不存在")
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
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err := tx.Exec(`DELETE FROM livery_obtains WHERE livery_uid = ?`, uid); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if _, err := tx.Exec(`DELETE FROM livery_likes WHERE livery_uid = ?`, uid); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if _, err := tx.Exec(`DELETE FROM liveries WHERE id = ?`, id); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		tx = nil
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	tx = nil

	dirs := map[string]bool{s.liveryDir(shape, uid): true}
	for _, p := range []string{dataPath, thumbnailPath, texturePath} {
		if resolved := s.resolveStoredAssetPath(p); resolved != "" {
			dirs[filepath.Dir(resolved)] = true
		}
	}
	for dir := range dirs {
		if pathWithinDir(dir, s.liveryRootDir()) {
			_ = os.RemoveAll(dir)
		}
	}
	s.writeAdminLiveryResponse(c, gin.H{"id": id, "uid": uid}, "涂装已删除")
}
