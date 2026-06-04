# WRC 本地接口服务

这是一个基于 `Go + Gin + SQLite` 的本地 HTTPS 服务，用于承接 WRC 相关的游戏登录、排行榜成绩提交、排行榜查询，以及本地 IP 白名单管理。

当前项目已经收缩为极简架构：

- 删除站点账号、注册、登录、绑定、改密、角色和后台用户管理
- 删除比赛系统
- 删除旧网页排行榜体系
- 删除 `/v1/analytics` 链路
- 只保留游戏接口和本地白名单管理页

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
│  └─wrclushu             # 服务启动入口
├─docs
│  ├─DESIGN.md            # 设计文档
│  └─WORKLOG.md           # 工作记录/演进记录
├─internal
│  ├─app                  # 核心业务、路由、白名单、排行榜
│  └─infra                # 配置、日志、证书等基础设施
├─scripts
│  └─loadtest.ps1         # 压测包装脚本
├─build-wrclushu.bat      # Windows 编译脚本
├─ip_whitelist.txt        # 首次启动时可导入的白名单文件
└─README.md
```

## 当前核心功能

- 游戏登录：`POST /wrc11/prod/users/login`
- 玩家信息查询占位：`POST /wrc11/prod/social/getPlayer`
- 驾驶卡查询占位：`POST /wrc11/prod/social/getAnotherPlayerDriverCard`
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

- 建议在 Windows PowerShell 下运行。
- 首次启动会自动创建数据目录、SQLite 数据库、自签名证书和日志文件。
- Redis 不是必需项；如果 `REDIS_ADDR` 未配置或连接失败，服务会自动退回仅使用 SQLite + 内存白名单缓存。

## 快速启动

```powershell
$env:GOPROXY='https://goproxy.cn,direct'
go run ./cmd/wrclushu
```

默认监听地址：

```text
:25782
```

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

- 服务默认接受 `ktos.kylotonn.com`、`nacon-os.com`、`127.0.0.1`、`localhost`，以及直接使用 IP 的访问。
- 白名单优先从 SQLite 读取；如果数据库白名单表为空，会自动导入 `ip_whitelist.txt`。
- `ip_whitelist.txt` 当前默认包含本地地址，并保留一个额外示例 IP。
- 非白名单 IP 在 5 分钟内达到阈值后，会被临时封禁 1 小时。
- 本地白名单管理页只允许 `127.0.0.1` 访问。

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

完整涂装设计见 `liveries_flow_design.md`。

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
- `scorePost` 不解析大请求体内容，固定返回：
  - `old_rank = 1145`
  - `new_rank = 810`
- `scoreGet` 支持：
  - `mode=0` 普通榜单分页
  - `mode=1` 我的排名
  - `mode=2` 空列表
- `scoreGet` 不校验 token
- `getPlayersTeamName` 不校验 token
- 查询返回中以下字段固定写死，不入库：
  - `platform = "Steam"`
  - `attachment = true`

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

## 压测工具

仓库内置压测工具：

```powershell
go run ./cmd/loadtest -base-url https://127.0.0.1:8443 -scenario login -workers 20 -duration 20s
```

也可以使用包装脚本：

```powershell
.\scripts\loadtest.ps1 -base-url https://127.0.0.1:8443 -scenario score -workers 1 -duration 10s
```

## 相关文档

- `docs/DESIGN.md`：当前极简架构、数据模型、白名单与排行榜接口说明
- `docs/WORKLOG.md`：本轮精简和重构记录
- `liveries_flow_design.md`：WRC11 车辆涂装接口、上传流程、SQLite 表结构和文件存储方案
