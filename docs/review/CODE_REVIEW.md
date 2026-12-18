# wrcscore 代码审查与轮换改造说明（2026-11-11）

> 范围：`D:/gohttp/wrcscore` 全部业务代码（`internal/app` 21 个文件、`internal/infra` 3 个文件、`cmd/wrclushu`），
> 不含 `main_test.go` 正文（仅用于确认测试覆盖）。
> 审查方式：逐文件通读 + 关键路径交叉验证 + 干净副本跑基线测试。
> 本文档**只记录问题**，除第 1 节日赛轮换功能外，未修改任何业务代码。

---

## 一、本次已完成的改动（日赛自动轮换）

| 项 | 内容 |
|---|---|
| 新增表 | `daily_rotation_settings`（候选地图/天气/时段/开关）、`daily_rotation_periods`（周期记录，主键 `period_key + challenge_uid`） |
| 新增文件 | `internal/app/daily_rotation.go`（轮换核心）、`internal/app/admin_rotation.go`（管理页 + 路由处理）、`internal/app/daily_rotation_test.go`（4 个用例） |
| 修改 | `db.go` 建表；`types.go` 加 `rotationMu`；`main.go` 启动补齐 + 后台 30s 检查；`router.go` 加 3 条路由；`handlers_challenges.go` 日赛窗口；`daily_challenges.go` 手动改图同步周期；`web.go` 两页加导航 |
| 管理页 | `GET /admin/rotation`（状态/倒计时/参数/槽位/历史）、`POST /admin/rotation/settings`、`POST /admin/rotation/reroll` |
| 机制 | 本地自然日 0 点换期；每槽位随机地图 → 该地图随机赛段 → 候选天气/时段；同期多槽位尽量错开地图；换图清空该槽位成绩、次数、待提交分数、幽灵回放；周期记录落库，重启不抖动；历史保留 90 天 |
| 行为变化 | `getAllChallenges` 日赛时间窗由 `now±48h` 改为「本地当天 0 点 → 次日 0 点」（与 WRC9 日赛一致，符合 `docs/protocol/getAllChallenges接口详细说明.md` 里「日赛通常覆盖 1 天」） |

轮换本身的已知限制（有意为之，非缺陷）：

1. 只轮换日赛；周赛仍是 `weeklyChallengeDefs` 静态配置且未接入返回列表（见问题 22）。
2. 保存参数只影响之后的新周期，想本期生效需点「换一张」。
3. 依赖服务器本地时区；部署时需设 `Asia/Shanghai`。
4. 多个实例共用一个 DB 时没有分布式锁，极端情况下会各自尝试换图（主键冲突会挡住重复写入，但可能重复清成绩）。
5. 「换一张」会清空本期成绩，属于不可逆操作，页面有二次确认。

---

## 二、问题清单

### 严重

**1. 涂装/贴纸下载完全不鉴权，且 ID 可枚举**  
`internal/app/handlers_liveries.go:500`（`serveAssetFile`）、`handlers_liveries.go:480-498`、`router.go:61-68`

只按 `uid` 查 DB 路径就 `c.File`，不校验 `is_shared`、不校验 `download_token`、不校验请求者。
`uid` 是自增主键（`handlers_liveries.go:277` `uid = strconv.FormatInt(liveryID,10)`）或 `sticker_<id>`，可顺序枚举。
→ 他人未共享的涂装/贴纸可被匿名批量下载；返回给客户端的 `download_token` 形同虚设。  
建议：非 owner 且 `is_shared=0` 返回 404；校验 token 或会话；`uid` 改随机值。

**2. 请求体无上限 + `http.Server` 无任何超时**  
`internal/app/helpers.go:27-37`（`c.GetRawData()` 全量读）、`internal/app/main.go:87-95`

上传接口还会把 base64 再解码 2-3 次（约 4/3 放大）。没有 `ReadTimeout/ReadHeaderTimeout/WriteTimeout/IdleTimeout/MaxHeaderBytes`。
→ 单个超大 body 或慢连接即可打满内存/占满连接（远程 DoS）。  
建议：中间件加 `http.MaxBytesReader`（普通接口 64KB、上传按需 32MB）；服务端补四类超时与 `MaxHeaderBytes`。

**3. 日赛删除接口的 uid 可造成目录穿越删除（Windows 部署）**  
`internal/app/admin_daily_challenges.go:64-100` → `internal/app/daily_scores.go:50-61`

`uid` 只校验 `HasPrefix("lb_") && len>=5`，随后 `table := uid[3:]`、`filepath.Join(ghostDir, table)`、`os.RemoveAll`。
Windows 下 `lb_..\..\data` 这类值不含 `/`，能匹配路由（反斜杠在路径段里合法），`RemoveAll` 会删到 ghost 目录之外。
→ 可递归删除 `data` 甚至更上层目录。Linux 下反斜杠只是文件名，不受影响。  
建议：uid 白名单 `^lb_[0-9]{2}$`；`filepath.Base` + `filepath.Rel` 校验最终路径在 ghost 根目录内。

**4. 日赛成绩可绕过 `scoreIsBetter` 直接伪造**  
`internal/app/handlers_challenges.go:296-303`

`finishSpecialNotice` 取不到 30 秒 TTL 的 pending 分数时，直接使用客户端提交的 `input.Score`，且不校验范围（0/负数/极大值均可）。
→ 跳过 `scoreIsBetter` 或等 TTL 过期即可写任意成绩；负分在「越小越好」的榜上直接登顶。  
建议：无 pending 时返回 400；校验 `score > 0 && score < 上限`；用服务端生成的一次性 run_id 绑定提交。

### 中等

**5. `scorePost` 不落库、`scoreIsBetter` 反而写库，语义颠倒**  
`internal/app/handlers_ranking.go:64`（普通榜在查询接口里 `submitRankingScore`）、`handlers_ranking.go:93-114`（提交接口只存幽灵车）

普通赛道榜若客户端按常规协议只调 `scorePost`，成绩永远不会入库；而一次 `scoreIsBetter` 就能直接上榜。
→ 与真实协议语义相反，也削弱了「先查是否更好、再提交」的流程。  
建议：落库收敛到 `scorePost`，`scoreIsBetter` 改纯查询。

**6. 登录不验签，`platform_user_id` 允许为空**  
`internal/app/handlers.go:44-63`、`internal/app/ranking.go:172-212`、`internal/app/types.go:jwtPayload`

只解 JWT 中段、不验签；只校验 `nickname`/`key` 非空，不校验 `platform_user_id`。
→ 构造任意 JWT 冒充他人平台 ID；平台 ID 为空时所有此类登录落到同一行 `users`，会话串号。  
建议：校验签名或来源凭证；`platform_user_id` 必填且格式校验。

**7. 新用户 ID 生成存在并发竞态**  
`internal/app/ranking.go:200-218`

`SELECT COALESCE(MAX(id),99)+1` 后再 `INSERT`，无事务无重试，`users.id` 非 AUTOINCREMENT。
→ 两名新玩家同时首登，后者 `UNIQUE` 冲突返回 500，登录失败。  
建议：`AUTOINCREMENT` 或 `BEGIN IMMEDIATE` + 冲突重试。

**8. 尝试次数是 read-modify-write，可超发**  
`internal/app/daily_challenge_states.go:62-120`

`get → 判断 → INSERT ON CONFLICT` 不在一个临界区；`endPlayerTry` 的 `ON CONFLICT` 分支还会把读到的旧 `nb_tries` 写回。
→ 并发 `startPlayerTry` 可突破 3 次上限；`start`/`end` 交错可能把次数回退。  
建议：`UPDATE ... SET nb_tries = nb_tries + 1 WHERE nb_tries < 3` 后看 `RowsAffected`；`finished` 只做 `+1`。

**9. 日赛成绩写入无事务**  
`internal/app/daily_scores.go:85-124`

`SELECT` → `INSERT/UPDATE` → 写提交日志三步分开，并发靠 UNIQUE 兜底。
→ 重试/双端同时提交会拿到 `UNIQUE constraint failed` 500，或出现「最佳成绩已更新、提交日志缺失」。  
建议：单语句 upsert + 日志同事务。

**10. SQLite 未设 `busy_timeout`，却允许 10 个并发连接**  
`internal/app/db.go:8-15`、`internal/app/main.go:46-48`

只有 WAL，没有 `busy_timeout`，写路径无重试。
→ 并发写（登录 + 提交 + 白名单）易 `database is locked` 500。  
建议：DSN 加 `_pragma=busy_timeout(5000)`，或写路径串行/重试。

**11. `addColumn` 吞掉所有错误**  
`internal/app/db.go:212-218`

`pragma_table_info` 查询失败或 `ALTER TABLE` 失败都静默返回。
→ 老库缺列时启动正常，运行期 `INSERT ... current_special_idx` 直接 500，且无日志可查。  
建议：记录并返回错误，启动失败优于静默降级。

**12. 管理面板无认证，只有来源 IP 限制（已按需求补白名单，仍无 CSRF）**  
`internal/app/router.go:80-95`、`internal/app/admin_access.go`

已按 WRC9 的逻辑增加 `ADMIN_ALLOW`（本机回环 + 逗号分隔 IP/CIDR，裸 IP 按 /32），
且只认 `RemoteAddr`、不信任 `X-Forwarded-For`，非法配置启动即失败；IPv6 回环 `::1` 也已放行。
**仍未解决**：面板没有账号/口令，表单无 CSRF token、无 Origin/Referer 校验。
→ 一旦放行公网 IP，该 IP 上的任何浏览器/脚本都能直接操作面板；同机反代场景 `RemoteAddr` 恒为 127.0.0.1，
等于所有人可进。  
建议：面板加口令/会话或 CSRF token；反代场景显式 `SetTrustedProxies` 并改用可信来源判断。

**13. 涂装/贴纸文件路径硬编码 `data/`，不跟随 `DATA_DIR`**  
`internal/app/handlers_liveries.go:278`、`handlers_liveries.go:818`

DB、日志、幽灵车都跟随 `DATA_DIR`，只有涂装/贴纸固定写进程 CWD 的 `data/`。
→ 自定义 `DATA_DIR` 或以服务方式启动时，文件写到别处，备份/迁移遗漏；测试也污染仓库 `data/`。  
建议：资源根目录收敛到配置项（或 `server.dataDir`）。

**14. 删除日赛不校验存在性、不清 pending 分数**  
`internal/app/admin_daily_challenges.go:64-106`

不存在/非法 uid 也返回成功；删除后未 `deletePendingDailyScoresByChallengeUID`。
→ 30 秒内继续 `finishSpecialNotice` 会命中 `loadDailyChallengeByUID` 的 `ErrNoRows`，返回 500。  
建议：先查存在性并校验格式；删除后清理 pending。

**15. `scoreGet` 日赛分支重复查同一挑战 3 次**  
`internal/app/daily_scores.go:187-236`

`count`、`top`、`list` 各自 `loadDailyChallengeByUID`，每次请求 5 条 SQL（含 2 条聚合）。
→ 高频接口的读放大。  
建议：入口查一次向下传递。

**16. Redis 客户端每命令新建连接，且存在无保护类型断言**  
`internal/app/redis_minimal.go:66、78、86、104、112`

无连接池/重连；`reply.(int64)`、`reply.([]interface{})` 失败会 panic。
→ 高并发多一次 TCP 握手；上游返回非预期类型时 500 + 日志风暴。  
建议：长连接 + `bufio`，断言全部改 `v, ok :=`。

**17. 赛季/周期时间窗每次请求都漂移（联赛接口仍在用）**  
`internal/app/helpers.go:96-99`

`currentSeasonWindowUTC()` 返回 `now-48h ~ now+48h`，每次调用都变。
→ `getSeasonInfos`、`getGlobalInformations` 的 `season_date_start` 不稳定，客户端缓存/「已结束」判断失效。  
说明：本次日赛已改为固定自然日窗口，联赛接口**未改**。  
建议：用固定赛季基准时间 + 周期计算。

**18. 涂装 obtain 计数无事务**  
`internal/app/handlers_liveries.go:605-637`

查旧值 → upsert → 改 `obtain_count` 三步分开。
→ 并发 obtain/unobtain 时计数漂移，中间失败出现「已获得但计数没变」。  
建议：`ON CONFLICT` + `RowsAffected` 判断首次，计数单语句增减，整体事务。

**19. 附件下载 token 固定且从不校验；`filepath.Base("..")` 仍可越级**  
`internal/app/handlers.go:227-247`、`internal/app/constants.go:30`

`attachmentDownloadToken = "1145141919810"` 写死；下载不校验。
`table` 只做 `filepath.Base`，`filepath.Base("..") == ".."`，`Join(ghostDir,"..")` 可读上一级 `*.attach`。  
建议：`table` 限 `^\d{2}$`、`name` 限 `^\d+\.attach$`，校验最终路径在 ghost 根内，并校验 token。

**20. 日赛槽位初始数量与上限自相矛盾**  
`internal/app/daily_challenges.go:63-88`（默认只插 2 条）、`daily_challenges.go:419-439`（`maxDailyChallengeSlots = 10`，仅在表为空时插 10 条）

`initDB` 先 `seedDefaultDailyChallenges`（2 条），再 `ensureDailyChallengeSlots` 看到 `count>0` 直接返回。
→ 生产库永远是 2 个槽位，而代码/测试按 10 个设计；管理页「最多 10 个」也无法自然达到。  
建议：明确预期。若产品要 2 个，把常量改 2 并删多余分支；若要 10 个，去掉 2 条种子。

**21. `getAllChallenges` 只返回日赛，周赛未接入**  
`internal/app/handlers_challenges.go:40-55`、`internal/app/daily_challenges.go:246-407`（整套周赛函数无调用方）

`weeklyChallengeDefs`、`buildWeeklyChallengePayload`、`seedWeeklyChallengeSpecials` 等全部无引用；
`seedWeeklyChallengeSpecials` 读写的 `weekly_challenge_specials` 表在 schema 中不存在。
→ 文档（CLAUDE.md）声称「2 日赛 + 1 周赛」，实际只有日赛；一旦启用周赛代码立即 `no such table`。  
建议：要么接入并补表，要么删掉死代码并修正文档。

### 低

**22. 默认端口三处不一致**  
`internal/app/constants.go:6-8`（`:443`）、`README.md:83`（`:25782`）、`CLAUDE.md:29`（`:28067`）  
→ 按文档启动会连错端口；443 还需特权。建议统一，并在 README 标注部署用环境变量覆盖。

**23. 硬编码占位返回值较多**  
`handlers_ranking.go:108`（`old_rank=1145/new_rank=810`）、`handlers_ranking.go:240`（`download_prefix` 固定 `47/`）、`handlers.go:183-198`、`handlers_liveries.go:933-978`（贴纸目录假数据 + 路径与真实路由不符）  
→ 客户端显示假数据；假贴纸下载必然 404。

**24. 未使用代码**  
`ranking.go:11-20`（`requireJWTSession`）、`ranking.go:220-226`（`debugBoardName`）、`helpers.go:80-90`（`parseQueryInt`）、`helpers.go:54-78`（`anyString`）、`infra/config.go`（`GetEnvBool/GetEnvInt64`）  
→ 容易误以为存在 Authorization 鉴权路径。

**25. `nextAvailableLiveryIndex` 满槽返回 -1 却按成功返回**  
`internal/app/handlers_liveries.go:386-391`  
→ 客户端拿到 `livery_index:-1` 后继续上传，最终被唯一键拒绝，错误不明确。

**26. 请求日志用 `ClientIP()` 且未设可信代理**  
`internal/app/request_logging.go:53`、`router.go:13`  
→ `X-Forwarded-For` 可伪造，日志被投毒（安全判定用的是 `RemoteAddr`，未被绕过）。

**27. IP 防护与 pending 分数只增不减**  
`internal/app/ip_access_guard.go:41-84`、`internal/app/session.go:46-53`  
→ 大量不同源 IP、或只 `scoreIsBetter` 不 `finish` 的请求会让内存单调增长。

**28. `NoMethod` 不生效，退出无优雅停机**  
`internal/app/router.go:70`（`HandleMethodNotAllowed` 默认 false）、`main.go:92-94`（`log.Fatalf` 跳过 `defer db.Close()`）  
→ 方法不匹配统一 404；SIGTERM 时不 checkpoint/不排空日志。

---

## 三、测试现状

- 干净副本（HEAD）跑 `go test ./internal/app/` 有 **2 个基线失败**，与本次改动无关：
  1. `TestLoginAndRankingFlow`：断言固定的 `download_token` 长串，实现返回 `1145141919810`；
  2. `TestGetAllChallengesReturnsTwoDailyChallenges`：断言 10 个槽位、4 天窗口，实现是 2 个槽位；本次日赛窗口改为 1 天后该用例的窗口断言也会不一致（该用例需按产品预期重写）。
- 另有测试隔离问题：涂装/贴纸用例直接读写仓库 `data/`，整套跑时偶发 `TestUploadSticker...` 找不到目录（单独跑通过），对应问题 13。
- 本次新增 4 个用例全部通过：轮换生成与幂等、reroll 清进度/幽灵、关闭开关不换图、管理页保存参数 + reroll。

主要覆盖缺口：下载鉴权、日赛删除/穿越、并发登录、并发扣次数、并发提交、请求体上限、Redis 客户端、`scorePost` 普通榜落库、分页边界、IP 封禁窗口、`DATA_DIR` 生效性、迁移缺列。

---

## 四、建议修复顺序

1. 请求体上限 + 服务器超时（问题 2，远程可用性）
2. 下载鉴权 + 附件路径校验（问题 1、19）
3. 成绩提交链路（问题 4、5、9）
4. 登录身份校验 + 用户 ID 生成（问题 6、7）
5. 管理面板鉴权/CSRF + uid 白名单（问题 3、12、14）
6. 一致性收尾：槽位数量、周赛死代码、端口与文档（问题 20-22）

---

## 五、服务器同机部署评估（54.252.23.75）

| 项 | 现状 | 结论 |
|---|---|---|
| 内存 | 908 MiB，已用 367 MiB，可用 541 MiB（含 cache） | wrcscore 常驻约 30-60 MiB，**可同机运行** |
| 磁盘 | 8.6 G，已用 2.7 G，剩 6.0 G | 二进制约 20 MB；涂装按用户上传增长，需监控 `data/liveries` |
| CPU | 2 vCPU（t3.micro，burstable，基准约 0.2 vCPU） | 两个服务空闲开销可忽略；**同时压测会抢 CPU 积分**，日常低并发没问题 |
| 端口 | 26678（wrc9server）已占；28067/443 空闲 | wrcscore 用 `:28067`，与现有 wrcscore 部署习惯一致，非特权端口无需 root |
| 数据库 | 各自独立 SQLite（wrc9 在 `/opt/wrc9server/data`，wrcscore 计划 `/opt/wrclushu/data`） | 无冲突；两服务不要共用同一 DB 文件 |

结论：**可以同时运行**。风险点是 t3.micro 的 CPU 积分与 908 MiB 内存余量，建议两个服务都开 `Restart=always`，
并把 wrcscore 的 `data/` 纳入磁盘监控（涂装文件是唯一会持续增长的部分）。
