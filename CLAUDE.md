# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

WRC 本地接口服务 — a local HTTPS mock server that emulates the WRC (World Rally Championship) game backend. Built with Go + Gin + SQLite. It provides login, leaderboard submission/query, daily challenges, livery catalog/upload scaffolding, and IP whitelist management. Most endpoints return hardcoded placeholder responses matching the real game API contract.

## Build & Run

```powershell
# Set proxy (Windows PowerShell)
$env:GOPROXY='https://goproxy.cn,direct'

# Run directly
go run ./cmd/wrclushu

# Build for Windows
.\build-wrclushu.bat        # outputs wrclushu.exe

# Run tests (all in internal/app)
go test ./internal/app/ -v
go test ./internal/app/ -run TestLoginAndRankingFlow -v

# Load test tool
go run ./cmd/loadtest -base-url https://127.0.0.1:8443 -scenario login -workers 20 -duration 20s
```

Default listen address: `:28067` (HTTPS with auto-generated self-signed cert). Configuration via environment variables — see README.md for the full list.

## Architecture

### Package Layout

```
internal/app/     # All business logic, routing, handlers, DB, session, middleware
internal/infra/   # Config env vars, logging setup, self-signed cert generation
cmd/wrclushu/     # Server entry point (single main.go calling app.Run())
cmd/loadtest/     # Built-in load test tool
```

There is no layering — `internal/app` is a flat package (~20 files) where everything imports each other directly. The `server` struct holds all dependencies (`*sql.DB`, `*redisClient`, `*sessionStore`, `*ipAccessGuard`, `*whitelistStore`, `ghostDir`).

### Startup Flow (`main.go` → `app.Run()`)

1. Create data directory, set up logging (stdout + file), initialize SQLite with schema + migrations
2. Ensure self-signed TLS cert for `ktos.kylotonn.com` and `nacon-os.com`
3. Optionally connect Redis; graceful fallback if unavailable
4. Create `server` struct, reload whitelist from DB (auto-imports `ip_whitelist.txt` if DB empty)
5. Build Gin router with middleware chain, start HTTPS server

### Middleware Chain (applied globally in order)

1. `requestLogMiddleware` — structured HTTP logging to file + console
2. `gin.Recovery` — panic recovery
3. `hostGuard` — rejects requests to hosts not in `supportedHosts`
4. `userAgentGuard` — non-admin API paths require `User-Agent: PlayAll-WIN32` (returns bare 502 on mismatch)
5. `apiMethodGuard` — non-attachment/download API paths must use POST (returns bare 502)
6. `ipWhitelistGuard` — IP whitelist enforcement with rate-limiting (60 req/5min → 1h block for non-whitelisted IPs). Currently gated by `enableIPWhitelistCheck = false`.

Admin routes (`/admin/*`) are restricted by `requireAdminAccess()`: loopback always allowed, plus any
IP/CIDR listed in `ADMIN_ALLOW` (comma-separated; empty = loopback only). It uses `RemoteAddr` only and
ignores `X-Forwarded-For`. See `admin_access.go`.

### Challenge System (日赛 + 周赛)

`getAllChallenges` 返回混合列表：2 个单人日赛 + 1 个单人周赛。

**日赛（数据库管理）**：存储在 `daily_challenges` 表，UID 格式 `lb_01`/`lb_02`，`event_type=8`，单赛段。
通过 `/admin/rotation` 按天自动换图（本地 0 点，随机地图/赛段/天气/时段，换图清空该槽进度），
`/admin/daily-challenges` 仍可手工改单个槽位。时间窗口为本地当天 0 点 → 次日 0 点。

**周赛（静态硬编码）**：当前仅 `lw_01`（单人周赛），`event_type=9`，多赛段（当前 6 个），全部赛段必须属于同一张地图。时间窗口 7 天（72h 前 → 96h 后）。配置在 `weeklyChallengeDefs` 变量中。

### Board Name System (two tiers)

**Normal leaderboards**: `parseBoardName()` parses names like `rallymxshk_wrc` into `{BoardName, BoardPrefix, ClassCode}`. Valid prefixes are hardcoded in `board_prefixes.go` (~160 entries covering all rally countries/stages). Valid class codes: `wrc`, `wrc2`, `jwrc`, `70s`, `80s`, `90s`, `2000s`.

**Daily challenge leaderboards**: `parseDailyBoardName()` parses names like `lb_01_global_table_1` into `{ChallengeUID: "lb_01", GroupID: 1, BaseBoard: ...}`.

Handlers that deal with scores (scoreIsBetter, scorePost, scoreGet) try daily parsing first, then fall back to normal parsing.

### Session & Token Management

In-memory `sessionStore` with `sync.RWMutex`:
- On login, creates a 32-byte hex token, stores `{token → session{UserID, Nickname, PlayerKey, ExpiresAt}}` and `{userID → token}`
- Prior token for the same user is invalidated (single-session-per-user)
- 24-hour TTL
- Also stores **pending daily scores** (30s TTL) — used as a bridge between scoreIsBetter and finishSpecialNotice in the daily challenge flow

### Daily Challenge Flow

1. `startPlayerTry` — increments `nb_tries` (max 3), sets `try_in_progress = true`
2. `endPlayerTry` — increments `nb_tries_finished`, sets `try_in_progress = false`
3. `scoreIsBetter` — stores pending score for 30s, returns `is_better` without persisting
4. `finishSpecialNotice` — reads pending score, persists to `daily_challenge_scores` and `daily_challenge_score_submissions`

DNF logic: `is_dnf=true` OR `score == 1800000` with `try_in_progress=true` auto-closes the try without persisting a score. `finishSpecialNotice` with `is_dnf=true` only works while `try_in_progress=true` (before `endPlayerTry`).

Admin updates to a daily challenge (changing rally_id or ss) reset all associated player states, scores, submissions, pending scores, and ghost files.

### Database

SQLite via `modernc.org/sqlite` (pure Go, no CGO). Tables:
- `users` — auto-increment ID seeded from MAX+1
- `ip_whitelist_rules` — IP/CIDR rules with status (active/disabled)
- `ranking_scores` — one row per (board_name, user_id), lower score is better
- `daily_challenges` — configured challenges (seeded with 2 defaults)
- `daily_challenge_scores` — persisted best scores per challenge
- `daily_challenge_score_submissions` — append-only log of all submissions
- `daily_challenge_player_states` — per-player try counters per challenge
- `liveries` — livery metadata; binary assets are stored under `data/liveries/shape_<shape>/<uid>/`
- `livery_obtains` — per-user obtained state keyed by `livery_uid`
- `livery_likes` — reserved per-user liked state keyed by `livery_uid`

### Livery Storage

车辆涂装元数据保存到 SQLite，上传的二进制内容保存到项目 `data/` 目录：

```text
data/liveries/shape_<shape>/<uid>/data.bin
data/liveries/shape_<shape>/<uid>/thumbnail.png
data/liveries/shape_<shape>/<uid>/texture.bin
```

`uid` 是涂装唯一业务 ID，`shape` 是车辆/模板 ID。下载 URL 可以只暴露 `uid`，服务端通过 DB 中的路径字段定位真实文件。完整方案见 `docs/livery/liveries_flow_design.md`。

### Redis (optional)

Custom minimal Redis client in `redis_minimal.go` using raw TCP with short-lived connections (no connection pool). Used only for caching daily challenges list and whitelist version. Gracefully degrades if Redis is unavailable or unconfigured.

### Key Conventions

- 对话必须使用中文
- 文档与代码注释统一使用中文（UTF-8）
- API responses use the `apiResponse{Status, StatusText, Msg, Date, Data}` envelope
- Request bodies are raw JWT strings (base64-encoded JSON payload between dots) — decoded via `decodeJWTPayload()`
- The server is a **mock/stub** — many fields are hardcoded (e.g., `platform = "Steam"`, `attachment = true`, `old_rank = 1145`, `new_rank = 810`)
- `enableIPWhitelistCheck` is currently `false`, making IP whitelist checks a no-op
- Admin daily-challenges page renders HTML with embedded JS for AJAX saves; supports JSON response when `Accept: application/json`
- Ghost files (daily challenge best-run replays) stored in `data/ghosts/<table>/<userID>.attach`
