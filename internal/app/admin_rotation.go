package app

import (
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type rotationOption struct {
	Value int
	Label string
}

type rotationSlotView struct {
	UID          string
	RallyID      int
	RallyName    string
	SS           int
	SSLabel      string
	Weather      int
	WeatherLabel string
	TimeOfDay    int
	TimeLabel    string
	ScoreCount   int
	Source       string
	SourceLabel  string
	UpdatedAt    string
}

type rotationPeriodView struct {
	PeriodKey    string
	PeriodLabel  string
	ChallengeUID string
	RallyName    string
	SSLabel      string
	WeatherLabel string
	TimeLabel    string
	Source       string
	SourceLabel  string
	CreatedAt    string
}

type adminRotationPageData struct {
	Settings       dailyRotationSettings
	Rallies        []dailyChallengeRallyOption
	WeatherOptions []rotationOption
	TimeOptions    []rotationOption
	Slots          []rotationSlotView
	Periods        []rotationPeriodView
	PeriodKey      string
	NextSwitchUnix int64
	NextSwitchText string
	Message        string
}

var rotationWeatherOptions = []rotationOption{
	{Value: 0, Label: "晴天"},
	{Value: 1, Label: "多云"},
	{Value: 2, Label: "阴沉"},
	{Value: 3, Label: "下雨"},
	{Value: 4, Label: "暴雨"},
	{Value: 8, Label: "雾天"},
}

var rotationTimeOptions = []rotationOption{
	{Value: 0, Label: "早晨"},
	{Value: 1, Label: "中午"},
	{Value: 2, Label: "傍晚"},
	{Value: 3, Label: "夜晚"},
}

func rotationWeatherLabel(value int) string {
	for _, item := range rotationWeatherOptions {
		if item.Value == value {
			return item.Label
		}
	}
	return fmt.Sprintf("自定义(%d)", value)
}

func rotationTimeLabel(value int) string {
	for _, item := range rotationTimeOptions {
		if item.Value == value {
			return item.Label
		}
	}
	switch value {
	case 0:
		return "早晨"
	case 1:
		return "中午"
	case 2:
		return "傍晚"
	case 3:
		return "夜晚"
	}
	return fmt.Sprintf("%d", value)
}

func rotationStageLabel(rallyID, ss int) string {
	info, ok := rotationRallyByID(rallyID)
	if !ok {
		return fmt.Sprintf("ss %d", ss)
	}
	labels := strings.Split(info.StageLabels, "|")
	if ss >= 0 && ss < len(labels) && strings.TrimSpace(labels[ss]) != "" {
		return labels[ss]
	}
	return fmt.Sprintf("ss %d", ss)
}

func rotationSourceLabel(source string) string {
	switch strings.TrimSpace(source) {
	case "manual":
		return "手动"
	case "auto":
		return "自动"
	case "":
		return "—"
	}
	return source
}

func hasIntValue(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func parseFormInts(values []string) []int {
	out := make([]int, 0, len(values))
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			continue
		}
		out = append(out, value)
	}
	return out
}

func parseFormCheckbox(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

func (s *server) dailyChallengeScoreCounts() map[string]int {
	counts := make(map[string]int)
	rows, err := s.db.Query(`SELECT challenge_uid, COUNT(1) FROM daily_challenge_scores GROUP BY challenge_uid`)
	if err != nil {
		return counts
	}
	defer rows.Close()
	for rows.Next() {
		var uid string
		var count int
		if err := rows.Scan(&uid, &count); err != nil {
			return counts
		}
		counts[uid] = count
	}
	return counts
}

func (s *server) buildRotationPageData(message string) (adminRotationPageData, error) {
	cfg, err := loadDailyRotationSettings(s.db)
	if err != nil {
		return adminRotationPageData{}, err
	}
	items, err := loadDailyChallenges(s.db)
	if err != nil {
		return adminRotationPageData{}, err
	}
	now := time.Now()
	periodKey := dailyRotationPeriodKey(now)
	currentPeriods, err := s.loadDailyRotationPeriods(periodKey)
	if err != nil {
		return adminRotationPageData{}, err
	}
	counts := s.dailyChallengeScoreCounts()

	slots := make([]rotationSlotView, 0, len(items))
	for _, item := range items {
		rallyName := item.UID
		if info, ok := rotationRallyByID(item.RallyID); ok {
			rallyName = info.Name
		}
		source := ""
		if period, ok := currentPeriods[item.UID]; ok {
			source = period.Source
		}
		slots = append(slots, rotationSlotView{
			UID:          item.UID,
			RallyID:      item.RallyID,
			RallyName:    rallyName,
			SS:           item.SS,
			SSLabel:      rotationStageLabel(item.RallyID, item.SS),
			Weather:      item.Weather,
			WeatherLabel: rotationWeatherLabel(item.Weather),
			TimeOfDay:    item.TimeOfDay,
			TimeLabel:    rotationTimeLabel(item.TimeOfDay),
			ScoreCount:   counts[item.UID],
			Source:       source,
			SourceLabel:  rotationSourceLabel(source),
			UpdatedAt:    time.Unix(item.UpdatedAt, 0).Format("2006-01-02 15:04:05"),
		})
	}

	history, err := s.listDailyRotationHistory(60)
	if err != nil {
		return adminRotationPageData{}, err
	}
	periods := make([]rotationPeriodView, 0, len(history))
	for _, item := range history {
		rallyName := fmt.Sprintf("Rally_%02d", item.RallyID)
		if info, ok := rotationRallyByID(item.RallyID); ok {
			rallyName = info.Name
		}
		periods = append(periods, rotationPeriodView{
			PeriodKey:    item.PeriodKey,
			PeriodLabel:  formatRotationPeriodKey(item.PeriodKey),
			ChallengeUID: item.ChallengeUID,
			RallyName:    rallyName,
			SSLabel:      rotationStageLabel(item.RallyID, item.SS),
			WeatherLabel: rotationWeatherLabel(item.Weather),
			TimeLabel:    rotationTimeLabel(item.TimeOfDay),
			Source:       item.Source,
			SourceLabel:  rotationSourceLabel(item.Source),
			CreatedAt:    time.Unix(item.CreatedAt, 0).Format("2006-01-02 15:04:05"),
		})
	}
	sort.SliceStable(periods, func(i, j int) bool {
		if periods[i].PeriodKey != periods[j].PeriodKey {
			return periods[i].PeriodKey > periods[j].PeriodKey
		}
		return periods[i].ChallengeUID < periods[j].ChallengeUID
	})

	next := nextDailyRotationTime(now)
	return adminRotationPageData{
		Settings:       cfg,
		Rallies:        dailyChallengeRallies,
		WeatherOptions: rotationWeatherOptions,
		TimeOptions:    rotationTimeOptions,
		Slots:          slots,
		Periods:        periods,
		PeriodKey:      periodKey,
		NextSwitchUnix: next.Unix(),
		NextSwitchText: next.Format("2006-01-02 15:04:05"),
		Message:        message,
	}, nil
}

func formatRotationPeriodKey(key string) string {
	key = strings.TrimSpace(key)
	if len(key) != 8 {
		return key
	}
	if parsed, err := time.ParseInLocation("20060102", key, time.Local); err == nil {
		return parsed.Format("2006-01-02")
	}
	return key
}

func (s *server) handleAdminRotationPage(c *gin.Context) {
	data, err := s.buildRotationPageData(strings.TrimSpace(c.Query("message")))
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{
			"settings": data.Settings,
			"slots":    data.Slots,
			"periods":  data.Periods,
		}})
		return
	}
	renderHTMLTemplate(c, adminRotationPage, data)
}

func (s *server) handleAdminRotationSettingsUpdate(c *gin.Context) {
	cfg := dailyRotationSettings{
		Enabled:    parseFormCheckbox(c.PostForm("enabled")),
		RallyIDs:   parseFormInts(c.PostFormArray("rally_id")),
		Weathers:   parseFormInts(c.PostFormArray("weather")),
		TimeOfDays: parseFormInts(c.PostFormArray("time_of_day")),
	}
	if len(cfg.RallyIDs) == 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "至少选择一条候选拉力")
		return
	}
	if len(cfg.Weathers) == 0 || len(cfg.TimeOfDays) == 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "天气与时段至少各选一项")
		return
	}
	if err := saveDailyRotationSettings(s.db, cfg); err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	// 开启后立即补齐今天还没生成的槽位，避免等到下一个检查周期。
	changed := 0
	if cfgEnabled, err := loadDailyRotationSettings(s.db); err == nil && cfgEnabled.Enabled {
		if n, err := s.ensureDailyRotation(); err != nil {
			s.writeError(c, http.StatusInternalServerError, "ROTATION_ERROR", err.Error())
			return
		} else {
			changed = n
		}
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"updated": true, "rotated": changed}})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/rotation?message=轮换参数已保存")
}

func (s *server) handleAdminRotationReroll(c *gin.Context) {
	uid := strings.TrimSpace(c.PostForm("uid"))
	if uid == "" {
		uid = strings.TrimSpace(c.Query("uid"))
	}
	count, err := s.rerollDailyRotation(uid)
	if err != nil {
		s.writeError(c, http.StatusBadRequest, "REROLL_FAILED", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"rerolled": count}})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/rotation?message=已换图，本期成绩与幽灵记录已清空")
}

var adminRotationPage = template.Must(template.New("admin-rotation").Funcs(template.FuncMap{
	"hasInt": hasIntValue,
}).Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>日赛轮换</title>
  <style>
    body { font-family: Arial, "Microsoft YaHei", sans-serif; margin: 24px; background: #0f1720; color: #e5edf5; }
    h1 { margin: 0 0 6px; font-size: 22px; }
    h2 { font-size: 16px; margin: 0 0 12px; color: #cfe3f5; }
    a { color: #7dc3ff; text-decoration: none; }
    a:hover { text-decoration: underline; }
    .nav { margin-bottom: 18px; color: #8fa8bf; font-size: 13px; }
    .nav a { margin-right: 14px; }
    .panel { background: #162231; border: 1px solid #2d4057; padding: 16px; margin-bottom: 16px; border-radius: 6px; }
    .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 16px; }
    .stat { display: flex; gap: 28px; flex-wrap: wrap; }
    .stat div span { display: block; color: #8fa8bf; font-size: 12px; margin-bottom: 4px; }
    .stat div strong { font-size: 18px; font-weight: 600; }
    table { width: 100%; border-collapse: collapse; }
    th, td { border-bottom: 1px solid #2d4057; padding: 9px 10px; text-align: left; vertical-align: middle; font-size: 13px; }
    th { color: #9db6cc; font-weight: 600; background: #1a2838; }
    tr:last-child td { border-bottom: none; }
    .checks { display: flex; flex-wrap: wrap; gap: 6px 14px; margin: 6px 0 14px; }
    .checks label { font-size: 13px; color: #cfe3f5; cursor: pointer; }
    .checks input { margin-right: 4px; vertical-align: -2px; }
    .field-title { font-size: 13px; color: #9db6cc; margin-top: 10px; }
    button { padding: 8px 14px; border-radius: 4px; border: 1px solid #3b5a7a; background: #22405c; color: #e5edf5; cursor: pointer; font-size: 13px; }
    button:hover { background: #2b4f70; }
    button.primary { background: #2f6f4f; border-color: #3f8a63; }
    button.danger { background: #7a3434; border-color: #9c4646; }
    button.small { padding: 4px 10px; font-size: 12px; }
    .msg { margin-bottom: 12px; color: #9cc7eb; min-height: 18px; font-size: 13px; }
    .hint { color: #8fa8bf; font-size: 12px; line-height: 1.7; margin-top: 8px; }
    .badge { display: inline-block; padding: 2px 8px; border-radius: 10px; font-size: 12px; background: #23384c; color: #a9c6de; }
    .badge.auto { background: #24402f; color: #9ad6ac; }
    .badge.manual { background: #4a3a22; color: #e0bd85; }
    .muted { color: #8fa8bf; }
    .empty { color: #8fa8bf; padding: 14px 10px; }
    .toolbar { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  </style>
</head>
<body>
  <h1>日赛轮换</h1>
  <div class="nav">
    <a href="/admin/rotation">轮换</a>
    <a href="/admin/daily-challenges">日赛手动配置</a>
    <a href="/admin/ip-whitelist">IP 白名单</a>
    <a href="/admin/liveries">涂装编辑器</a>
    <form method="post" action="/admin/logout" style="display:inline; margin-left:14px;"><button type="submit" style="padding:2px 8px; font-size:12px;">退出登录</button></form>
  </div>
  <div id="page-message" class="msg">{{.Message}}</div>

  <div class="panel">
    <h2>当前状态</h2>
    <div class="stat">
      <div><span>自动轮换</span><strong>{{if .Settings.Enabled}}已开启{{else}}已关闭{{end}}</strong></div>
      <div><span>当前周期</span><strong>{{.PeriodKey}}</strong></div>
      <div><span>下次换图</span><strong>{{.NextSwitchText}}</strong></div>
      <div><span>距下次换图</span><strong id="countdown" data-next="{{.NextSwitchUnix}}">--:--:--</strong></div>
      <div><span>日赛槽位</span><strong>{{len .Slots}}</strong></div>
    </div>
    <div class="hint">
      按服务器本地时间（建议 Asia/Shanghai）每天 0 点自动换图：每个槽位随机一张候选地图、一个赛段、天气与时段。
      换图会清空该槽位本期的成绩、尝试次数、待提交分数和幽灵回放；周期历史保留 90 天。
      保存参数只影响之后的新周期，想让本期立即生效请点「换一张」。
    </div>
  </div>

  <div class="panel">
    <h2>轮换参数</h2>
    <form id="settings-form" method="post" action="/admin/rotation/settings">
      <label class="checks" style="margin-bottom:8px;">
        <input type="checkbox" name="enabled" value="1" {{if .Settings.Enabled}}checked{{end}}> 启用每日自动换图
      </label>

      <div class="field-title">候选地图（可多选，至少一项）</div>
      <div class="checks">
        {{range .Rallies}}
        <label><input type="checkbox" name="rally_id" value="{{.ID}}" {{if hasInt $.Settings.RallyIDs .ID}}checked{{end}}>{{printf "%02d" .ID}} {{.Name}}</label>
        {{end}}
      </div>

      <div class="grid">
        <div>
          <div class="field-title">候选天气</div>
          <div class="checks">
            {{range .WeatherOptions}}
            <label><input type="checkbox" name="weather" value="{{.Value}}" {{if hasInt $.Settings.Weathers .Value}}checked{{end}}>{{.Label}}</label>
            {{end}}
          </div>
        </div>
        <div>
          <div class="field-title">候选时段</div>
          <div class="checks">
            {{range .TimeOptions}}
            <label><input type="checkbox" name="time_of_day" value="{{.Value}}" {{if hasInt $.Settings.TimeOfDays .Value}}checked{{end}}>{{.Label}}</label>
            {{end}}
          </div>
        </div>
      </div>

      <div class="toolbar">
        <button type="submit" class="primary">保存参数</button>
        <button type="button" id="reroll-all" class="danger">立即全部换一张</button>
        <span class="muted" style="font-size:12px;">手动换图不受「自动轮换」开关限制，但会清空本期成绩。</span>
      </div>
    </form>
  </div>

  <div class="panel">
    <h2>本期槽位</h2>
    <table>
      <thead>
        <tr>
          <th>UID</th><th>地图</th><th>赛段</th><th>天气</th><th>时段</th><th>本期成绩</th><th>来源</th><th>最后更新</th><th>操作</th>
        </tr>
      </thead>
      <tbody>
        {{range .Slots}}
        <tr data-uid="{{.UID}}">
          <td>{{.UID}}</td>
          <td>{{printf "%02d" .RallyID}} {{.RallyName}}</td>
          <td>{{.SSLabel}} <span class="muted">(#{{.SS}})</span></td>
          <td>{{.WeatherLabel}}</td>
          <td>{{.TimeLabel}}</td>
          <td>{{.ScoreCount}}</td>
          <td><span class="badge {{.Source}}">{{.SourceLabel}}</span></td>
          <td class="muted">{{.UpdatedAt}}</td>
          <td>
            <button type="button" class="small reroll-slot" data-uid="{{.UID}}">换一张</button>
            <a class="small" style="margin-left:8px;" href="/admin/daily-challenges">手动编辑</a>
          </td>
        </tr>
        {{else}}
        <tr><td colspan="9" class="empty">暂无日赛槽位，请先在「日赛手动配置」里新增。</td></tr>
        {{end}}
      </tbody>
    </table>
  </div>

  <div class="panel">
    <h2>周期历史</h2>
    <table>
      <thead>
        <tr><th>周期</th><th>UID</th><th>地图</th><th>赛段</th><th>天气</th><th>时段</th><th>来源</th><th>生成时间</th></tr>
      </thead>
      <tbody>
        {{range .Periods}}
        <tr>
          <td>{{.PeriodLabel}}</td>
          <td>{{.ChallengeUID}}</td>
          <td>{{.RallyName}}</td>
          <td>{{.SSLabel}}</td>
          <td>{{.WeatherLabel}}</td>
          <td>{{.TimeLabel}}</td>
          <td><span class="badge {{.Source}}">{{.SourceLabel}}</span></td>
          <td class="muted">{{.CreatedAt}}</td>
        </tr>
        {{else}}
        <tr><td colspan="8" class="empty">还没有轮换记录。</td></tr>
        {{end}}
      </tbody>
    </table>
  </div>

  <script>
    (function () {
      const message = document.getElementById('page-message')
      const countdown = document.getElementById('countdown')
      const settingsForm = document.getElementById('settings-form')

      function setMessage(text, isError) {
        if (!message) return
        message.textContent = text || ''
        message.style.color = isError ? '#ff9b9b' : '#9cc7eb'
      }

      function tick() {
        if (!countdown) return
        const next = Number(countdown.getAttribute('data-next')) * 1000
        if (!Number.isFinite(next)) return
        let remain = Math.floor((next - Date.now()) / 1000)
        if (remain < 0) {
          countdown.textContent = '正在切换...'
          return
        }
        const h = Math.floor(remain / 3600)
        const m = Math.floor((remain % 3600) / 60)
        const s = remain % 60
        countdown.textContent = String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0') + ':' + String(s).padStart(2, '0')
      }
      tick()
      setInterval(tick, 1000)

      async function postForm(url, body, successText) {
        const response = await fetch(url, {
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
          throw new Error(payload.msg || payload.status_text || '操作失败')
        }
        setMessage(successText, false)
        return payload
      }

      if (settingsForm) {
        settingsForm.addEventListener('submit', async function (event) {
          event.preventDefault()
          const body = new URLSearchParams()
          settingsForm.querySelectorAll('input[type="checkbox"]').forEach(function (field) {
            if (field.name === 'enabled') {
              if (field.checked) body.set('enabled', '1')
              return
            }
            if (field.checked) body.append(field.name, field.value)
          })
          try {
            await postForm('/admin/rotation/settings', body, '轮换参数已保存')
            setTimeout(function () { location.reload() }, 600)
          } catch (error) {
            setMessage(error && error.message ? error.message : '保存失败', true)
          }
        })
      }

      const rerollAll = document.getElementById('reroll-all')
      if (rerollAll) {
        rerollAll.addEventListener('click', async function () {
          if (!confirm('确认把本期所有日赛槽位都换一张地图？本期成绩会清空。')) return
          try {
            await postForm('/admin/rotation/reroll', new URLSearchParams(), '已全部换图')
            setTimeout(function () { location.reload() }, 600)
          } catch (error) {
            setMessage(error && error.message ? error.message : '换图失败', true)
          }
        })
      }

      document.querySelectorAll('.reroll-slot').forEach(function (button) {
        button.addEventListener('click', async function () {
          const uid = button.getAttribute('data-uid')
          if (!confirm('确认给 ' + uid + ' 换一张地图？本期成绩会清空。')) return
          const body = new URLSearchParams()
          body.set('uid', uid)
          try {
            await postForm('/admin/rotation/reroll', body, uid + ' 已换图')
            setTimeout(function () { location.reload() }, 600)
          } catch (error) {
            setMessage(error && error.message ? error.message : '换图失败', true)
          }
        })
      })
    })()
  </script>
</body>
</html>`))
