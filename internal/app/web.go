package app

import (
	"bytes"
	"compress/gzip"
	"html/template"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

var adminWhitelistPage = template.Must(template.New("admin-whitelist").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>IP 白名单管理</title>
  <style>
    body { font-family: Arial, "Microsoft YaHei", sans-serif; margin: 24px; background: #0f1720; color: #e5edf5; }
    h1 { margin-bottom: 16px; }
    .panel { background: #162231; border: 1px solid #2d4057; padding: 16px; margin-bottom: 16px; }
    table { width: 100%; border-collapse: collapse; }
    th, td { border-bottom: 1px solid #2d4057; padding: 10px; text-align: left; }
    input, button, select { padding: 8px 10px; }
    a { color: #7dc3ff; }
    .msg { margin-bottom: 12px; color: #9cc7eb; }
  </style>
</head>
<body>
  <h1>IP 白名单管理</h1>
  <div style="margin-bottom:14px; font-size:13px;">
    <a href="/admin/rotation" style="color:#7dc3ff; text-decoration:none;">日赛轮换</a>
    <span style="margin:0 10px; color:#8fa8bf;">|</span>
    <a href="/admin/daily-challenges" style="color:#7dc3ff; text-decoration:none;">日赛手动配置</a>
    <span style="margin:0 10px; color:#8fa8bf;">|</span>
    <a href="/admin/liveries" style="color:#7dc3ff; text-decoration:none;">涂装编辑器</a>
    <form method="post" action="/admin/logout" style="display:inline; margin-left:14px;"><button type="submit" style="padding:2px 8px; font-size:12px;">退出登录</button></form>
  </div>
  {{if .Message}}<div class="msg">{{.Message}}</div>{{end}}
  <div class="panel">
    <form method="post" action="/admin/ip-whitelist">
      <div style="display:flex; gap:10px; flex-wrap:wrap; align-items:center;">
        <input type="text" name="rule_text" placeholder="输入 IP 或 CIDR" style="min-width:280px;">
        <input type="text" name="note" placeholder="备注" style="min-width:260px;">
        <button type="submit">新增规则</button>
      </div>
    </form>
  </div>
  <div class="panel">
    <table>
      <thead>
        <tr>
          <th>ID</th>
          <th>规则</th>
          <th>类型</th>
          <th>状态</th>
          <th>备注</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        {{range .Rules}}
        <tr>
          <td>{{.ID}}</td>
          <td>{{.RuleText}}</td>
          <td>{{.RuleType}}</td>
          <td>{{.Status}}</td>
          <td>{{.Note}}</td>
          <td>
            <form method="post" action="/admin/ip-whitelist/{{.ID}}/status">
              <input type="hidden" name="status" value="{{if eq .Status "active"}}disabled{{else}}active{{end}}">
              <button type="submit">{{if eq .Status "active"}}禁用{{else}}启用{{end}}</button>
            </form>
          </td>
        </tr>
        {{else}}
        <tr><td colspan="6">暂无白名单规则</td></tr>
        {{end}}
      </tbody>
    </table>
  </div>
</body>
</html>`))

type adminWhitelistPageData struct {
	Rules   []whitelistRule
	Message string
}

type adminDailyChallengesPageData struct {
	Challenges []dailyChallenge
	Message    string
	Rallies    []dailyChallengeRallyOption
}

type dailyChallengeRallyOption struct {
	ID          int
	Name        string
	StageCount  int
	StageLabels string
}

type whitelistBlockedPageData struct {
	Title    string
	ClientIP string
	Message  string
}

var whitelistBlockedPage = template.Must(template.New("whitelist-blocked").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title></head>
<body style="font-family:Arial,'Microsoft YaHei',sans-serif;margin:40px;">
<h1>{{.Title}}</h1><p>{{.Message}}</p><p>客户端 IP：{{.ClientIP}}</p>
</body></html>`))

type adminLoginPageData struct {
	Error      string
	Next       string
	Configured bool
}

var adminLoginPage = template.Must(template.New("admin-login").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>管理后台登录</title>
  <style>
    * { box-sizing: border-box; }
    body { font-family: Arial, "Microsoft YaHei", sans-serif; margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; background: #0f1720; color: #e5edf5; }
    .card { width: 100%; max-width: 380px; margin: 24px; background: #162231; border: 1px solid #2d4057; border-radius: 8px; padding: 26px 24px; box-shadow: 0 12px 32px rgba(0,0,0,.35); }
    h1 { margin: 0 0 8px; font-size: 21px; }
    .sub { color: #8fa8bf; font-size: 12px; line-height: 1.7; margin-bottom: 18px; }
    label { display: block; font-size: 13px; color: #9cc7eb; margin-bottom: 6px; }
    input[type="password"] { width: 100%; padding: 10px 12px; border-radius: 5px; border: 1px solid #3b5a7a; background: #0f1b27; color: #e5edf5; font-size: 14px; outline: none; }
    input[type="password"]:focus { border-color: #7dc3ff; }
    button { width: 100%; margin-top: 16px; padding: 10px 14px; border-radius: 5px; border: 1px solid #3f8a63; background: #2f6f4f; color: #fff; font-size: 14px; cursor: pointer; }
    button:hover { background: #36805b; }
    button:disabled { opacity: .5; cursor: not-allowed; }
    .error { margin-bottom: 14px; padding: 9px 11px; border-radius: 5px; background: #4a2222; border: 1px solid #8b3a3a; color: #ffb3b3; font-size: 13px; line-height: 1.5; }
    .warn { margin-bottom: 14px; padding: 9px 11px; border-radius: 5px; background: #4a3a22; border: 1px solid #8a6a34; color: #f0d19a; font-size: 13px; line-height: 1.5; }
  </style>
</head>
<body>
  <div class="card">
    <h1>管理后台登录</h1>
    <div class="sub">输入管理密码后进入后台。登录凭证有效期为 3 天；服务重启后需要重新登录。</div>
    {{if .Error}}<div class="error">{{.Error}}</div>{{end}}
    {{if not .Configured}}<div class="warn">后台尚未配置管理员密码（ADMIN_PASSWORD_HASH），暂时无法登录。</div>{{end}}
    <form method="post" action="/admin/login">
      <input type="hidden" name="next" value="{{.Next}}">
      <label for="admin-password">管理密码</label>
      <input id="admin-password" type="password" name="password" autocomplete="current-password" autofocus {{if not .Configured}}disabled{{end}}>
      <button type="submit" {{if not .Configured}}disabled{{end}}>登录</button>
    </form>
  </div>
</body>
</html>`))

var adminDailyChallengesPage = template.Must(template.New("admin-daily-challenges").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>日赛配置</title>
  <style>
    body { font-family: Arial, "Microsoft YaHei", sans-serif; margin: 24px; background: #0f1720; color: #e5edf5; }
      .delete-daily-challenge { background:#8b3a3a; color:#ffcccc; border:1px solid #a05050; margin-left:6px; cursor:pointer; }
    h1 { margin-bottom: 16px; }
    .panel { background: #162231; border: 1px solid #2d4057; padding: 16px; margin-bottom: 16px; }
    table { width: 100%; border-collapse: collapse; }
    th, td { border-bottom: 1px solid #2d4057; padding: 10px; text-align: left; vertical-align: top; }
    input, button, select { padding: 8px 10px; }
    .msg { margin-bottom: 12px; color: #9cc7eb; }
    .help { color: #9cc7eb; margin-bottom: 12px; }
    .status { min-width: 120px; color: #9cc7eb; }
  </style>
</head>
<body>
  <h1>日赛配置</h1>
  <div style="margin-bottom:14px; font-size:13px; color:#8fa8bf;">
    <a href="/admin/rotation" style="color:#7dc3ff; text-decoration:none;">日赛轮换</a>
    <span style="margin:0 10px;">|</span>
    <a href="/admin/ip-whitelist" style="color:#7dc3ff; text-decoration:none;">IP 白名单</a>
    <span style="margin:0 10px;">|</span>
    <a href="/admin/liveries" style="color:#7dc3ff; text-decoration:none;">涂装编辑器</a>
    <form method="post" action="/admin/logout" style="display:inline; margin-left:14px;"><button type="submit" style="padding:2px 8px; font-size:12px;">退出登录</button></form>
    <span style="margin-left:14px;">手动保存地图会同步当天的轮换记录；下次 0 点自动换图仍会生效。</span>
  </div>
  
  <div id="page-message" class="msg">{{.Message}}</div>
  <div class="panel">
    <table>
      <thead>
        <tr>
          <th>UID</th>
          <th>地图</th>
          <th>ss</th>
          <th>time_of_day</th>
          <th>weather</th>
          <th>team</th>
          <th>操作</th>
          <th>状态</th>
        </tr>
      </thead>
      <tbody>
        {{range .Challenges}}
        {{$challenge := .}}
        <tr class="daily-challenge-row" data-action="/admin/daily-challenges/{{.UID}}" data-uid="{{.UID}}">
            <td>
              {{.UID}}
              <input type="hidden" name="uid" value="{{.UID}}">
            </td>
            <td>
              <select name="rally_id">
                {{range $.Rallies}}
                <option value="{{.ID}}" data-stage-count="{{.StageCount}}" data-stage-labels="{{.StageLabels}}" {{if eq .ID $challenge.RallyID}}selected{{end}}>{{printf "%02d" .ID}} - {{.Name}}</option>
                {{end}}
              </select>
            </td>
            <td>
              <select name="ss" class="ss-select" data-current-ss="{{.SS}}"></select>
            </td>
            <td>
              <select name="time_of_day">
                <option value="0" {{if eq .TimeOfDay 0}}selected{{end}}>早晨</option>
                <option value="1" {{if eq .TimeOfDay 1}}selected{{end}}>中午</option>
                <option value="2" {{if eq .TimeOfDay 2}}selected{{end}}>傍晚</option>
                <option value="3" {{if eq .TimeOfDay 3}}selected{{end}}>夜晚</option>
              </select>
            </td>
            <td>
              <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
                <select name="weather_preset" class="weather-preset">
                  <option value="0" {{if eq .Weather 0}}selected{{end}}>晴天</option>
                  <option value="1" {{if eq .Weather 1}}selected{{end}}>多云</option>
                  <option value="2" {{if eq .Weather 2}}selected{{end}}>阴沉</option>
                  <option value="3" {{if eq .Weather 3}}selected{{end}}>下雨</option>
                  <option value="4" {{if eq .Weather 4}}selected{{end}}>暴雨</option>
                  <option value="8" {{if eq .Weather 8}}selected{{end}}>雾天</option>
                  <option value="custom" {{if or (lt .Weather 0) (and (gt .Weather 4) (ne .Weather 8))}}selected{{end}}>自定义</option>
                </select>
                <input type="number" name="weather" value="{{.Weather}}" class="weather-input" style="width:100px;" {{if or (and (ge .Weather 0) (le .Weather 4)) (eq .Weather 8)}}disabled{{end}}>
              </div>
            </td>
            <td><input type="number" name="team" value="{{.Team}}" style="width:90px;"></td>
            <td><button type="button" class="save-daily-challenge">保存</button> <button type="button" class="delete-daily-challenge">删除</button></td>
            <td class="status" data-role="status"></td>
        </tr>
        {{else}}
        <tr><td colspan="9">暂无日赛配置</td></tr>
        {{end}}
      </tbody>
    </table>
      <div style="margin-top:12px;"><button type="button" id="add-daily-challenge">新增日赛</button></div>
  </div>
  <script>
    (function () {
      const pageMessage = document.getElementById('page-message')
      const rows = document.querySelectorAll('.daily-challenge-row')

      function setPageMessage(text, isError) {
        if (!pageMessage) return
        pageMessage.textContent = text || ''
        pageMessage.style.color = isError ? '#ff9b9b' : '#9cc7eb'
      }

      rows.forEach(function (row) {
        const preset = row.querySelector('.weather-preset')
        const weatherInput = row.querySelector('.weather-input')
        const status = row.querySelector('[data-role="status"]')
        const rallySelect = row.querySelector('select[name="rally_id"]')
        const ssSelect = row.querySelector('.ss-select')
        const saveButton = row.querySelector('.save-daily-challenge')

        function stageCountForRally() {
          const option = rallySelect && rallySelect.options[rallySelect.selectedIndex]
          if (!option) return 1
          const count = Number(option.getAttribute('data-stage-count'))
          return Number.isFinite(count) && count > 0 ? count : 1
        }

        function stageLabelsForRally() {
          const option = rallySelect && rallySelect.options[rallySelect.selectedIndex]
          if (!option) return []
          const labels = option.getAttribute('data-stage-labels') || ''
          return labels ? labels.split('|') : []
        }

        function syncSSOptions() {
          if (!ssSelect) return
          const previous = Number(ssSelect.value || ssSelect.getAttribute('data-current-ss') || '0')
          const stageCount = stageCountForRally()
          const stageLabels = stageLabelsForRally()
          ssSelect.innerHTML = ''
          for (let idx = 0; idx < stageCount; idx += 1) {
            const option = document.createElement('option')
            option.value = String(idx)
            option.textContent = stageLabels[idx] || String(idx)
            if (idx === previous || (!Number.isFinite(previous) && idx === 0)) {
              option.selected = true
            }
            ssSelect.appendChild(option)
          }
          if (previous >= stageCount) {
            ssSelect.value = '0'
          }
          ssSelect.setAttribute('data-current-ss', ssSelect.value || '0')
        }

        function syncWeatherInput() {
          const useCustom = preset.value === 'custom'
          weatherInput.disabled = !useCustom
          if (!useCustom) {
            weatherInput.value = preset.value
          }
        }

        preset.addEventListener('change', syncWeatherInput)
        if (rallySelect) {
          rallySelect.addEventListener('change', syncSSOptions)
        }
        syncWeatherInput()
        syncSSOptions()

        if (!saveButton) {
          return
        }

        saveButton.addEventListener('click', async function () {
          syncWeatherInput()
          if (ssSelect) {
            ssSelect.setAttribute('data-current-ss', ssSelect.value || '0')
          }
          const body = new URLSearchParams()
          row.querySelectorAll('input[name], select[name]').forEach(function (field) {
            if (field.name === 'weather_preset') {
              return
            }
            if (field.disabled) {
              return
            }
            body.set(field.name, field.value)
          })
          body.set('weather', weatherInput.value)
          if (status) {
            status.textContent = '保存中...'
            status.style.color = '#9cc7eb'
          }
          try {
            const response = await fetch(row.getAttribute('data-action'), {
              method: 'POST',
              headers: {
                'Accept': 'application/json',
                'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8'
              },
              body: body.toString(),
              credentials: 'same-origin'
            })
            if (response.status === 401) {
              location.href = '/admin/login'
              return
            }
            const payload = await response.json()
            if (!response.ok || payload.status !== 0) {
              throw new Error(payload.msg || payload.status_text || '保存失败')
            }
            if (status) {
              status.textContent = '已保存'
              status.style.color = '#8be28b'
            }
            setPageMessage('日赛配置已更新', false)
          } catch (error) {
            if (status) {
              status.textContent = '保存失败'
              status.style.color = '#ff9b9b'
            }
            setPageMessage(error && error.message ? error.message : '保存失败', true)
          }
        })

        const deleteButton = row.querySelector('.delete-daily-challenge')
        if (deleteButton) {
          deleteButton.addEventListener('click', async function () {
            if (!confirm('确认删除 ' + row.getAttribute('data-uid') + '？相关成绩也会清除。')) return
            if (status) {
              status.textContent = '删除中...'
              status.style.color = '#9cc7eb'
            }
            try {
              const response = await fetch(row.getAttribute('data-action') + '/delete', {
                method: 'POST',
                headers: { 'Accept': 'application/json' },
                credentials: 'same-origin'
              })
              if (response.status === 401) {
                location.href = '/admin/login'
                return
              }
              const payload = await response.json()
              if (!response.ok || payload.status !== 0) {
                throw new Error(payload.msg || payload.status_text || '删除失败')
              }
              row.remove()
              setPageMessage('日赛已删除', false)
            } catch (error) {
              if (status) {
                status.textContent = '删除失败'
                status.style.color = '#ff9b9b'
              }
              setPageMessage(error && error.message ? error.message : '删除失败', true)
            }
          })
        }
      })

      const addButton = document.getElementById('add-daily-challenge')
      if (addButton) {
        addButton.addEventListener('click', async function () {
          try {
            const response = await fetch('/admin/daily-challenges', {
              method: 'POST',
              headers: { 'Accept': 'application/json' },
              credentials: 'same-origin'
            })
            if (response.status === 401) {
              location.href = '/admin/login'
              return
            }
            const payload = await response.json()
            if (!response.ok || payload.status !== 0) {
              throw new Error(payload.msg || payload.status_text || '新增失败')
            }
            location.reload()
          } catch (error) {
            setPageMessage(error && error.message ? error.message : '新增失败', true)
          }
        })
      }
    })()
  </script>
</body>
</html>`))

func renderHTMLTemplate(c *gin.Context, tmpl *template.Template, data interface{}) {
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		c.String(http.StatusInternalServerError, "template error: %v", err)
		return
	}
	body := out.Bytes()
	// 管理页 HTML 动辄上百 KB（每条涂装一整张表单），远端访问时纯文本传输是主要耗时，
	// 这里按客户端支持直接 gzip（实测 141KB → 10.6KB）。
	if acceptsGzip(c.Request) {
		var gz bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
		_, _ = zw.Write(body)
		_ = zw.Close()
		if gz.Len() < len(body) {
			c.Header("Content-Encoding", "gzip")
			c.Header("Vary", "Accept-Encoding")
			c.Data(http.StatusOK, "text/html; charset=utf-8", gz.Bytes())
			return
		}
	}
	c.Header("Vary", "Accept-Encoding")
	c.Data(http.StatusOK, "text/html; charset=utf-8", body)
}

// acceptsGzip 粗略判断客户端是否接受 gzip（浏览器都带 Accept-Encoding: gzip）。
func acceptsGzip(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		token := strings.TrimSpace(part)
		if i := strings.Index(token, ";"); i >= 0 {
			token = strings.TrimSpace(token[:i])
		}
		if strings.EqualFold(token, "gzip") {
			return true
		}
	}
	return false
}

func wantsJSON(c *gin.Context) bool {
	accept := strings.ToLower(strings.TrimSpace(c.GetHeader("Accept")))
	contentType := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
	return strings.Contains(accept, "application/json") || strings.Contains(contentType, "application/json")
}

func isAPIPath(fullPath, requestPath string) bool {
	path := strings.ToLower(strings.TrimSpace(requestPath))
	if path == "" {
		path = strings.ToLower(strings.TrimSpace(fullPath))
	}
	return strings.HasPrefix(path, "/wrc11/") || strings.HasPrefix(path, "/v1/") || strings.HasPrefix(path, "/api/")
}

func handleNoRoute(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusNotFound, apiResponse{
		Status:     http.StatusNotFound,
		StatusText: "NOT_FOUND",
		Msg:        "route not found",
		Date:       nowUnix(),
		Data:       nil, //gin.H{}
	})
}
