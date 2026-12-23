# WRC 本地接口服务
本项目仅供个人学习交流使用，严禁用于任何商业用途；因违规使用本项目产生的一切法律责任与经济纠纷，均由使用者自行承担，项目作者不承担任何相关责任。

这是一个基于 `Go + Gin + SQLite` 的本地 HTTPS 服务，用于承接 WRC 相关的游戏登录、排行榜成绩提交、排行榜查询，以及本地 IP 白名单管理(当前项目已经关闭)。

当前项目已经收缩为极简架构：

- 删除站点账号、注册、登录、绑定、改密、角色和后台用户管理
- 删除比赛系统
- 删除旧网页排行榜体系
- 删除 `/v1/analytics` 链路
- 只保留游戏接口和本地白名单管理页

 #  碎碎念
- 你需要把游戏请求转发到服务端之上，可以通过修改Host文件，但是需要使用443端口来启动项目。
- 还可以修改游戏的DUMMYS.DAT文件来指向你的服务端，但是这里不会提供修改工具。
- 日赛修改需要访问/admin/daily-challenges,至多可以添加10个地图,但是地图的id存在某些问题，例如意大利。
- 如果你自己打算部署服务端，我希望可以无偿分享出来，算是为这个游戏做贡献了。
- 最后有一些已知的问题需要说明，你也可以自己动手修复:
- 第一是不要点击任何玩家头像或排行榜成绩，因为没有做返回信息的接口，游戏会立马崩溃,其实之前写了，但是我觉得调用频繁就删除了。
- 第二是排行榜没有做幽灵车支持，因为这需要庞大的服务器带宽，你可以自己增加，框架已经写好了。
- 第三是很多接口都没有做，精力有限，而且当时趁官方恢复服务器时抓包的信息不多，只做了最基础的部分，不过我认为已经够用了。
- 关于涂装方面，当时没有抓包的信息，全部是通过ida逆向反推的json结构体，所以贴纸没有做，只做了车辆涂装，不过我认为也够用了。

## 文档与编码约定

- 项目文档统一使用中文。
- 项目界面文案统一使用中文。
- 所有文档文件统一使用 `UTF-8` 编码。
- 新增代码文件时，功能注释统一使用中文。
- 修改已有代码文件时，新增或补充的注释统一使用中文。

## 技术栈

- Go `1.26.0`
- Gin
- SQLite（`modernc.org/sqlite`）
- Redis（可选，仅保留白名单缓存）

## 项目结构

```text
.
├─cmd
│  ├─loadtest              # 内置压测工具
│  └─wrclushu              # 服务启动入口
├─internal
│  ├─app                   # 核心业务、路由、白名单、排行榜
│  └─infra                 # 配置、日志、证书等基础设施
├─docs                       # 分类文档（索引见 docs/README.md）
│  ├─protocol/               # 接口说明与抓包分析
│  ├─livery/                 # 涂装/贴纸逆向与设计
│  ├─review/                 # 代码审查记录
│  └─deploy/                 # 部署说明
├─deploy/linux/            # Linux 启动脚本、systemd 单元、白名单
├─scripts
│  └─loadtest.ps1          # 压测包装脚本
├─tools/livery/             # 涂装/贴纸 Python 工具与样本
├─data/                     # 运行时数据（忽略提交）
├─build-wrclushu.bat        # Windows 编译脚本
├─ip_whitelist.txt          # 首次启动时可导入的白名单文件
└─README.md
```

## 当前核心功能

- 游戏登录：`POST /wrc11/prod/users/login`
- 玩家信息查询占位：`POST /wrc11/prod/social/getPlayer`
- 其他玩家驾驶卡查询：`POST /wrc11/prod/social/getAnotherPlayerDriverCard`，按 `player_uid` 返回 `player`、`other_player_dc` 和 `social_error_code`
- 挑战查询占位：`POST /wrc11/prod/challenges/getAllChallenges`
- 队伍名称查询占位：`POST /wrc11/prod/teams/getPlayersTeamName`
- 成绩提交：`POST /wrc11/prod/ranking/scoreIsBetter`
- 成绩上传占位：`POST /wrc11/prod/ranking/scorePost`
- 排行榜查询：`POST /wrc11/prod/ranking/scoreGet`
- 涂装目录查询：`POST /wrc11/prod/liveries/catalog/getLiveries`，从 SQLite 返回已上传/公开涂装
- 涂装展示详情：`POST /wrc11/prod/liveries/catalog/getVitrine`，按 ID 从 SQLite 返回涂装对象
- 涂装获得/取消获得：`POST /wrc11/prod/liveries/catalog/obtain`，更新 SQLite 获得关系
- 涂装上传数据模型：SQLite 保存元数据，文件保存到 `data/liveries/shape_<shape>/<uid>/`
- 本地白名单管理：
  - `GET /admin/ip-whitelist`
  - `POST /admin/ip-whitelist`
  - `POST /admin/ip-whitelist/:id/status`

## 运行要求
- 项目必须以HTTPS启动，否则游戏无法连接，所以你需要准备证书文件
- 建议在 Windows PowerShell 下运行。
- 首次启动会自动创建数据目录、SQLite 数据库、自签名证书和日志文件。
- Redis 不是必需项；如果 `REDIS_ADDR` 未配置或连接失败，服务会自动退回仅使用 SQLite + 内存白名单缓存。

## 快速启动

```powershell
$env:GOPROXY='https://goproxy.cn,direct'
$env:ADDR=':28067'
go run ./cmd/wrclushu
```

代码默认监听 `:443`（需要管理员/root 权限）；常规本地运行和部署请显式设置 `ADDR=:28067`（`deploy/linux/wrclushu.service` 已内置）。

启动后会自动输出实际监听地址、数据库路径、日志路径和证书路径。



## 常用环境变量

```powershell
$env:ADDR=':8443'
$env:DATA_DIR='data'
$env:LOG_DIR='data\logs'
$env:REDIS_ADDR='127.0.0.1:6379'
$env:REDIS_PASSWORD=''
$env:REDIS_DB='0'
$env:REDIS_TIMEOUT='2s'
$env:DB_MAX_OPEN_CONNS='10'
$env:DB_MAX_IDLE_CONNS='5'
$env:DB_CONN_MAX_LIFETIME='5m'
$env:IP_WHITELIST_FILE='ip_whitelist.txt'
go run ./cmd/wrclushu
```

## 启动后生成的数据

默认 `DATA_DIR=data` 时，会生成或使用以下文件：

- `data/wrc.db`：SQLite 主数据库
- `data/local.crt` / `data/local.key`：自签名 TLS 证书
- `data/logs/server.log`：服务日志
- `data/liveries/shape_<shape>/<uid>/`：涂装上传文件目录，后续保存 `data.bin`、`thumbnail.png`、`texture.bin`

## Host 与访问限制

- 这里我暂时解除了ip白名单，所有人知道ip的情况下都可以连接到服务端。
- 
- 服务默认接受 `ktos.kylotonn.com`、`nacon-os.com`、`127.0.0.1`、`localhost`，以及直接使用 IP 的访问。
- 白名单优先从 SQLite 读取；如果数据库白名单表为空，会自动导入 `ip_whitelist.txt`。
- `ip_whitelist.txt` 当前默认包含本地地址，并保留一个额外示例 IP。
- 非白名单 IP 在 5 分钟内达到阈值后，会被临时封禁 1 小时。
- 本地白名单管理页只允许 `127.0.0.1` 访问。

## 管理面板访问

后台改为**管理密码登录 + token 鉴权**，不再限制来源 IP（`ADMIN_ALLOW` 已废弃）：

- 登录页：`https://<服务器IP>:28067/admin/login`
- 密码以 bcrypt 哈希配置：优先读 `ADMIN_PASSWORD_HASH`，也可暂用明文 `ADMIN_PASSWORD`（启动时转哈希）
- systemd 部署推荐用 `LoadCredential=admin-password-hash.txt:/opt/wrclushu/admin-password-hash.txt`
  （`start.sh` 会把凭据注入为 `ADMIN_PASSWORD_HASH`）
- 登录成功后发 3 天有效的随机 token：浏览器走 `HttpOnly; Secure; SameSite=Strict` Cookie，脚本可用
  `Authorization: Bearer <token>`；token **只存在进程内存**，服务重启即全部失效
- 退出登录会立即撤销当前 token；同一 IP 连续输错 5 次密码锁定 15 分钟；Cookie 方式下的写请求校验同源 Origin
- 未配置密码时后台登录关闭（不会退回到无密码/IP 白名单模式）

## 数据库

当前核心表包括：

1. `users`
2. `ip_whitelist_rules`
3. `ranking_scores`
4. `daily_challenges`
5. `daily_challenge_scores`
6. `daily_challenge_score_submissions`
7. `daily_challenge_player_states`
8. `liveries`
9. `livery_obtains`
10. `livery_likes`

其中 `ranking_scores` 的字段为：

- `id`
- `board_name`
- `user_id`
- `platform_user_id`
- `nickname`
- `score`
- `created_at`
- `updated_at`

涂装数据表说明：

- `liveries`：涂装元数据表，`uid` 为涂装唯一业务 ID，`shape` 为车辆/模板 ID，文件路径字段指向 `data/liveries/shape_<shape>/<uid>/` 下的真实文件。
- `livery_obtains`：用户获得涂装关系表，按 `livery_uid + user_id` 唯一。
- `livery_likes`：用户点赞涂装关系表，当前为后续 `/liveries/catalog/like` 预留。

涂装二进制文件不直接写入 SQLite，默认文件结构为：

```text
data/
  liveries/
    shape_3/
      12345/
        data.bin
        thumbnail.png
        texture.bin
```

完整涂装设计见 `docs/livery/liveries_flow_design.md`。

## 排行榜说明

- 合法地图前缀已直接内置在 Go 代码中，不再运行时读取 `地图列表.txt`
- 组别当前固定支持：
  - `wrc`
  - `wrc2`
  - `jwrc`
  - `70s`
  - `80s`
  - `90s`
  - `2000s`
- `scoreIsBetter` 只保留每个用户在每个榜单下的最好成绩
- `scoreIsBetter` 需要校验 token
- `scorePost` 解析 JWT 里的 `attachment`（base64 回放）：
  - 普通排行榜写入 `ghosts/<board_name>/<内部 user_id>.attach`
  - **每张普通榜只保留前 10 名玩家的回放**（排序与榜单一致：score ASC, updated_at ASC, user_id ASC）；
    第 11 名及以后的上传被丢弃，有人跑进前 10 时自动删除被挤出去玩家的回放；启动时会扫一遍清理历史超额文件
  - 只有与当前最好成绩一致（或更快）的回放才接受，旧回放不会覆盖新纪录
  - 响应仍固定返回 `old_rank = 1145`、`new_rank = 810`
- `scoreGet` 支持：
  - `mode=0` 普通榜单分页
  - `mode=1` 我的排名
  - `mode=2` 空列表
- `scoreGet` 不校验 token
- `scoreGet` 普通榜返回 `download_prefix = <base>/wrc11/prod/attachments/<board_name>/`，
  每行 `attachment` 按 `ghosts/<board_name>/<user_id>.attach` 是否真实存在决定（前 10 以外的行恒为 `false`）
- 附件下载 `GET /wrc11/prod/attachments/:table/:name` 支持日赛 `01`/`02`… 与普通榜 `rally*` 目录；
  table/文件名做了白名单校验，路径不会逃出 `ghosts/`（日赛回放暂仍全量保存，不受前 10 限制）
- `getPlayersTeamName` 不校验 token
- 查询返回中以下字段固定写死，不入库：
  - `platform = "Steam"`

## 日赛轮换（自动换图）

模仿 WRC9 服务端的轮换机制，日赛可以按天自动换地图，不必每天手工改配置。

- 每个本地自然日（0 点切换，服务器建议设 `Asia/Shanghai`）为一个周期，周期键 `YYYYMMDD`
- 每个日赛槽位（`lb_01`、`lb_02` …）在周期内随机：候选地图 → 该地图随机赛段 → 候选天气 → 候选时段
- 同期的多个槽位会尽量错开地图（候选只剩一张时允许重复）
- 换图会清空该槽位这一期的成绩、尝试次数、待提交分数和幽灵回放，历史周期记录保留 90 天
- 已生成的周期记录落库（`daily_rotation_periods`），进程重启不会抖动换图；后台每 30 秒检查一次日期
- 参数存在 `daily_rotation_settings`：候选地图、候选天气、候选时段、自动轮换开关

管理页面：

| 路径 | 说明 |
|---|---|
| `/admin/rotation` | 轮换状态、倒计时、参数、本期槽位、周期历史、立即换图 |
| `/admin/daily-challenges` | 手工配置单个槽位（保存后同步当天的轮换记录） |

`getAllChallenges` 的日赛时间窗同步改为「本地当天 0 点 → 次日 0 点」（原来固定 now±48h），
与轮换周期一致；周赛仍使用原来的 4 天窗（周赛代码当前未接入返回列表，见 `docs/review/CODE_REVIEW.md`）。

保存参数只影响之后的新周期；想让本期立即生效，在轮换页点「换一张」。

## 编译

根目录内置 Windows `.bat` 编译脚本：

```bat
.\build-wrclushu.bat
```

默认输出：

```text
wrclushu.exe
```

脚本会在仓库根目录执行：

```text
go build -o .\wrclushu.exe .\cmd\wrclushu
```


仓库内置压测工具：

```powershell
go run ./cmd/loadtest -base-url https://127.0.0.1:8443 -scenario login -workers 20 -duration 20s
```

也可以使用包装脚本：

```powershell
.\scripts\loadtest.ps1 -base-url https://127.0.0.1:8443 -scenario score -workers 1 -duration 10s
```

## 相关文档

完整索引见 `docs/README.md`：

- `docs/protocol/getAllChallenges接口详细说明.md`：挑战接口字段说明
- `docs/protocol/captures/`：官方抓包分析结果
- `docs/livery/liveries_flow_design.md`：WRC11 车辆涂装接口、上传流程、SQLite 表结构和文件存储方案
- `docs/livery/`：涂装/贴纸逆向分析记录
- `docs/review/CODE_REVIEW.md`：问题清单与改造记录
- `docs/deploy/LINUX.md`：Linux 部署说明
