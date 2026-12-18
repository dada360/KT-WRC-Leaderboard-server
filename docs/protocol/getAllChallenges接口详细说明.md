# getAllChallenges 接口详细说明

本文档专门汇总 `POST /wrc11/prod/challenges/getAllChallenges` 的已知信息，目标是给后续分析、实现模拟服务、数据提取和联动接口研究提供统一参考。

本文档基于以下材料整理：

- `模拟服务器接口规范.md`
- `客户端字段规范说明.md`
- `按挑战UID汇总Specials.md`
- `getAllChallenges分类说明.md`
- `2026-03-23与2026-04-05赛季对比.md`
- `2026-03-23-200851.analysis.json`
- `2026-04-05-150016.analysis.json`
- `2026-04-07-101625.analysis.json`
- `2026-04-07-104405.analysis.json`

---

## 1. 接口定位

接口路径：

```text
POST /wrc11/prod/challenges/getAllChallenges
```

当前理解：

- 该接口返回赛季页面可见的挑战列表
- 返回结果不是单一玩法对象，而是当前赛季阶段下多个挑战槽位的集合
- 返回里可能同时混有单人和车队两部分的数据
- 挑战既可能是单赛段对象，也可能是完整多赛段对象

这个接口是挑战系统的主入口之一，后续的赛段进度、排行榜和挑战流程基本都依赖这里返回的 `uid`、`specials`、`leaderboard_table_id` 等关键字段。

---

## 2. 请求结构

### 2.1 请求方法与头

已观测请求：

- 方法：`POST`
- `User-Agent`: `PlayAll-WIN32`
- `Host`: `ktos.kylotonn.com`
- `Connection`: `Keep-Alive`

### 2.2 请求体

请求体为 JWT 字符串。观测到的外层 JWT 业务字段有两种常见形式。

基础形式：

```json
{
  "version": "v1",
  "flags": 0,
  "token": "<inner_jwt>",
  "localisation": "CH_S"
}
```

扩展形式：

```json
{
  "version": "v1",
  "flags": 0,
  "token": "<inner_jwt>",
  "localisation": "CH_S",
  "has_league_patch": true
}
```

内层 JWT 已观测稳定字段：

```json
{
  "user_id": "<uuid>",
  "platform": "Steam",
  "date": "<utc_iso8601>"
}
```

---

## 3. 响应结构总览

标准响应结构：

```json
{
  "status": 0,
  "status_text": "Ok",
  "date": 1775528124,
  "data": [
    {
      "uid": "lq38325",
      "id": 38325,
      "title": "zrzerzeezz",
      "description": "zrezrezzr",
      "OptionalName": "",
      "title_id": 1,
      "description_id": 2,
      "date_start": "2026-03-30T05:59:00.572051Z",
      "date_end": "2026-04-06T04:59:00.572051Z",
      "date_show_start": "2026-03-30T05:59:00.572051Z",
      "date_show_end": "2026-04-06T04:59:00.572051Z",
      "specials": [],
      "can_change_team": false,
      "team": 5,
      "team_category": 0,
      "event_type": 7,
      "is_challenge_active": true,
      "platform_filter": 2147483647,
      "leaderboard_table_id": "lq38325_global_table",
      "top_score": -1,
      "platformTopScores": null,
      "download_images": [],
      "download_token": "<token>",
      "damage_settings": {},
      "uses_settings": false,
      "PlatformsAvailable": null,
      "TeamsMaxCountedPlayers": {
        "Int32": 0,
        "Valid": false
      },
      "TeamsSeasonId": {
        "Int32": 0,
        "Valid": false
      },
      "TeamsEventId": {
        "Int32": 0,
        "Valid": false
      },
      "nb_tries": 2,
      "nb_tries_finished": 1,
      "current_special_idx": 0,
      "specials_seed": 0
    }
  ]
}
```

注意：

- 正常情况下 `data` 是数组
- 但也观测到过 `data: null` 的情况
- 因此实现时不应强假设 `data` 永远是非空数组

---

## 4. 挑战对象字段说明

### 4.1 基础标识字段

- `uid`: 挑战唯一标识，接口联动时最重要的主键
- `id`: 数值型挑战 ID
- `title`: 标题文本
- `description`: 描述文本
- `OptionalName`: 可选名称字段，当前样本多为空
- `title_id`: 标题资源 ID
- `description_id`: 描述资源 ID

### 4.2 时间字段

- `date_start`: 挑战开始时间
- `date_end`: 挑战结束时间
- `date_show_start`: UI 显示开始时间
- `date_show_end`: UI 显示结束时间

已知规律：

- 周赛对象通常覆盖完整 7 天窗口
- 日赛对象通常只覆盖 1 天窗口

### 4.3 分类与归属字段

- `team`
- `team_category`
- `event_type`
- `can_change_team`
- `is_challenge_active`
- `platform_filter`

其中：

- `event_type` 明显与挑战类型相关
- 但现阶段还不能仅凭 `event_type` 直接断定单人/车队
- `team`、`team_category` 也还不足以单独作为可靠分类依据

### 4.4 排行榜相关字段

- `leaderboard_table_id`: 顶层总榜 ID
- `top_score`: 顶部分数，样本中常见 `-1`
- `platformTopScores`: 当前样本常见 `null`

### 4.5 图片和下载相关字段

- `download_images`
- `download_token`

当前样本中：

- `download_images` 通常存在 10 个槽位
- 各槽位常为空字符串
- `download_token` 通常存在且非空

### 4.6 伤害与设置字段

- `damage_settings`
- `uses_settings`

`damage_settings` 已观测字段包括：

- `bodywork`
- `brakes_FL`
- `brakes_FR`
- `brakes_RL`
- `brakes_RR`
- `engine`
- `gearbox`
- `steering_FL`
- `steering_FR`
- `suspension_FL`
- `suspension_FR`
- `suspension_RL`
- `suspension_RR`
- `turbo`
- `tyres_FL`
- `tyres_FR`
- `tyres_RL`
- `tyres_RR`

当前样本里这些值大多为 `100`。

### 4.7 队伍扩展字段

- `PlatformsAvailable`
- `TeamsMaxCountedPlayers`
- `TeamsSeasonId`
- `TeamsEventId`

当前样本里这些字段多数为空或 `Valid: false`，但它们表明挑战对象结构中已经预留了队伍/赛季联动能力。

### 4.8 进度与状态字段

- `nb_tries`
- `nb_tries_finished`
- `current_special_idx`
- `specials_seed`

已知规律：

- 这些字段不是静态赛程定义，而是运行时状态或进度字段
- `specials_seed` 当前样本中均为 `0`
- `current_special_idx` 对多赛段对象尤为重要

---

## 5. `specials` 结构与含义

`specials` 是挑战对象里最关键的赛段定义数组。

单个元素结构：

```json
{
  "rally": "Rally_21",
  "ss": 8,
  "day": 0,
  "index_in_day": 1,
  "time_of_day": 0,
  "weather": 0,
  "leaderboard_table_id": "lq38325_d0_s1"
}
```

字段含义：

- `rally`: 地图或赛事区域
- `ss`: 赛段编号
- `day`: 所属比赛日
- `index_in_day`: 该日内赛段顺序
- `time_of_day`: 时间段
- `weather`: 天气参数
- `leaderboard_table_id`: 当前赛段对应的排行榜 ID

### 5.1 已知规律

1. `specials` 是静态赛程定义
2. 同一 `uid` 在不同快照里，`specials` 内容保持不变
3. 多赛段对象中，顶层总榜与各赛段榜分离
4. 单赛段对象中，赛段榜通常直接复用总榜 ID
5. `index_in_day` 不一定从 `0` 开始，不能简单按它判断数组首项

---

## 6. 单赛段与多赛段对象

### 6.1 单赛段对象

特点：

- `specials.length == 1`
- 持续时间常为 1 天
- 唯一赛段的 `leaderboard_table_id` 常等于顶层总榜 ID

样本中的单赛段对象：

- `ltd38139`
- `ltd38140`
- `ld38125`
- `ld38126`
- `ltd38548`
- `ltd38549`
- `ld38534`
- `ld38535`

### 6.2 多赛段对象

特点：

- `specials.length > 1`
- 持续时间常为 1 周
- 顶层有独立总榜 ID
- 各赛段有独立分榜 ID
- 赛程推进依赖 `current_special_idx`

样本中的多赛段对象：

- `lw38123`
- `ltw38124`
- `lq38325`
- `ltq38326`
- `lw38532`
- `ltw38533`

---

## 7. 从界面视角理解返回数据

结合现有信息，`getAllChallenges.data` 不适合简单理解成“平铺挑战列表”，而更像是赛季页面下多个槽位的统一返回。

当前最贴近界面的解释模型是：

```text
赛季
|- 单人
|  |- 日赛 A -> 单赛段 challenge
|  |- 日赛 B -> 单赛段 challenge
|  `- 周赛   -> 多赛段 challenge
`- 车队
   |- 日赛 A -> 单赛段 challenge
   |- 日赛 B -> 单赛段 challenge
   `- 周赛   -> 多赛段 challenge
```

但这个结构并不是永远固定不变。

已确认的例外：

- `2026-04-05-150016` 对应的 period 只有周赛，没有日赛
- 因此该次 `getAllChallenges` 只返回了两个多赛段对象

所以更保守的理解应该是：

- 接口返回的是当前赛季阶段启用的挑战槽位集合
- 某些 period 可能包含日赛 + 周赛
- 某些 period 可能只有周赛

---

## 8. 与赛季的关系

### 8.1 已确认的赛季样本

#### `2026-03-23-200851.analysis.json`

- `season_id = 15`
- `current_period_id = 11`
- `nb_total_periods = 11`

对应：

- 赛季 15 最后一期
- 既有日赛，也有周赛

#### `2026-04-05-150016.analysis.json`

- `season_id = 16`
- `current_period_id = 1`
- `nb_total_periods = 11`

对应：

- 赛季 16 第一期
- 只有周赛，没有日赛

#### `2026-04-07-101625.analysis.json`

该组样本再次出现：

- 4 个单赛段对象
- 2 个多赛段对象

说明不同 period 的赛季配置确实可能不同。

### 8.2 时间窗口规律

- 周赛对象通常覆盖一周时间窗
- 日赛对象通常覆盖一天时间窗
- 相邻赛季样本的周赛时间窗可以首尾衔接

---

## 9. `event_type` 的观察结论

当前只能得出以下保守结论：

- 多赛段对象常见于 `event_type = 7`、`9`、`10`、`12`
- 单赛段对象常见于 `event_type = 8`、`11`

已经能确认：

1. `event_type` 与挑战模式强相关
2. `event_type` 与单赛段 / 多赛段存在明显对应关系

但仍不能确认：

1. 哪个 `event_type` 必然等于单人
2. 哪个 `event_type` 必然等于车队
3. `7/10` 与 `9/12` 是同类模式在不同赛季轮换，还是不同玩法模板

---

## 10. 运行时状态示例

`lw38532` 在两次快照中的变化很有代表性。

较早快照：

- `nb_tries = 0`
- `nb_tries_finished = 0`
- `current_special_idx = 0`

较晚快照：

- `nb_tries = 1`
- `nb_tries_finished = 0`
- `current_special_idx = 1`

说明：

- 玩家已经开始该多赛段挑战
- 当前赛程从第一个 `special` 推进到了下一个 `special`
- 因此 `current_special_idx` 应视为多赛段流程状态字段，而不是静态配置字段

---

## 11. 最小可用模拟返回

一个最小可用的挑战对象返回示例：

```json
{
  "status": 0,
  "status_text": "Ok",
  "date": 1775372347,
  "data": [
    {
      "uid": "demo_challenge_001",
      "id": 1,
      "title": "Demo Challenge",
      "description": "Demo Challenge Description",
      "OptionalName": "",
      "title_id": 1,
      "description_id": 2,
      "date_start": "2026-01-01T00:00:00Z",
      "date_end": "2026-01-08T00:00:00Z",
      "date_show_start": "2026-01-01T00:00:00Z",
      "date_show_end": "2026-01-08T00:00:00Z",
      "specials": [
        {
          "rally": "Rally_01",
          "ss": 1,
          "day": 0,
          "index_in_day": 0,
          "time_of_day": 0,
          "weather": 0,
          "leaderboard_table_id": "demo_challenge_001_stage_1"
        }
      ],
      "can_change_team": false,
      "team": 0,
      "team_category": 0,
      "event_type": 7,
      "is_challenge_active": true,
      "platform_filter": 2147483647,
      "leaderboard_table_id": "demo_challenge_001_global",
      "top_score": -1,
      "platformTopScores": null,
      "download_images": [],
      "download_token": "",
      "damage_settings": {
        "bodywork": 100,
        "brakes_FL": 100,
        "brakes_FR": 100,
        "brakes_RL": 100,
        "brakes_RR": 100,
        "engine": 100,
        "gearbox": 100,
        "steering_FL": 100,
        "steering_FR": 100,
        "suspension_FL": 100,
        "suspension_FR": 100,
        "suspension_RL": 100,
        "suspension_RR": 100,
        "turbo": 100,
        "tyres_FL": 100,
        "tyres_FR": 100,
        "tyres_RL": 100,
        "tyres_RR": 100
      },
      "uses_settings": false,
      "PlatformsAvailable": null,
      "TeamsMaxCountedPlayers": {
        "Int32": 0,
        "Valid": false
      },
      "TeamsSeasonId": {
        "Int32": 0,
        "Valid": false
      },
      "TeamsEventId": {
        "Int32": 0,
        "Valid": false
      },
      "nb_tries": 0,
      "nb_tries_finished": 0,
      "current_special_idx": 0,
      "specials_seed": 0
    }
  ]
}
```

如果想模拟“只有周赛、没有日赛”的 period，可以仅返回两个多赛段 challenge。

如果想模拟“包含日赛和周赛”的 period，则可以返回：

- 4 个单赛段 challenge
- 2 个多赛段 challenge

---

## 12. 实现建议

当前建议的保守解析逻辑：

1. 先判空：兼容 `data = null`
2. 遍历 `data[*]`，用 `uid` 作为主键
3. 用 `specials.length` 区分单赛段和多赛段对象
4. 用顶层 `leaderboard_table_id` 作为挑战总榜 ID
5. 用 `specials[*].leaderboard_table_id` 作为分赛段榜 ID
6. 用 `current_special_idx` 跟踪多赛段挑战进度
7. 不要仅凭 `event_type` 直接判断单人或车队
8. 不要假设每个 period 都一定包含日赛

---

## 13. 当前未解决的问题

1. `event_type` 到具体模式名称的精确映射
2. 单人和车队在其他接口中是否存在额外差异字段
3. `team` / `team_category` 的真实业务含义
4. `TeamsMaxCountedPlayers`、`TeamsSeasonId`、`TeamsEventId` 的启用条件
5. `specials_seed` 在哪些场景下可能不为 `0`
