# WRC11 车辆涂装接口与存储方案

本文档整理 WRC11 车辆涂装基础流程涉及的接口、请求/响应字段、客户端解析要求，以及本地服务端推荐的 SQLite + 文件系统存储方案。

## 目标流程

上传自己涂装的基础流程：

1. `POST /wrc11/prod/liveries/getNextAvailableStorageIndex`
2. `POST /wrc11/prod/liveries/uploadLivery`
3. 服务端保存 `encoded_data`、`encoded_data_thumbnail`、`encoded_data_livery`
4. 服务端返回完整 `livery` 对象
5. 客户端把返回的 `livery` 加入本地在线涂装管理器列表
6. 客户端按 `download_infos` 下载资源

浏览/获得在线涂装的基础流程：

1. `POST /wrc11/prod/liveries/catalog/getLiveries`
2. `POST /wrc11/prod/liveries/catalog/getVitrine`
3. `POST /wrc11/prod/liveries/catalog/obtain`
4. 客户端按 `download_infos` 下载资源

基础闭环：

```text
getNextAvailableStorageIndex
-> uploadLivery
-> getLiveries
-> getVitrine
-> obtain
-> 下载 data / thumbnail / texture
```

## 通用约定

业务接口使用 POST：

```http
POST /wrc11/prod/...
User-Agent: PlayAll-WIN32
```

当前项目中，请求体是 raw JWT-like 字符串，服务端通过 `readRawBody()`、`decodeJWTPayload()`、`requireToken()` 处理。

通用响应外层：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": {}
}
```

字段说明：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `status` | int | 通用状态码，成功为 `0` |
| `status_text` | string | 通常为 `Success` |
| `msg` | string | 可为空字符串，部分接口建议显式返回 `""` |
| `date` | int64 | 当前 Unix 时间戳 |
| `data` | object/array | 业务响应体 |

注意：如果需要返回 `"msg": ""`，不要使用带 `omitempty` 的 `apiResponse`，应使用 `gin.H` 或专用 response struct。

## 涂装对象结构

完整目录涂装对象建议统一为：

```json
{
  "id": 12345,
  "shape": 3,
  "sticker_dlc": false,
  "name": "My Livery",
  "creation_date": "2026-05-25T12:00:00Z",
  "edition_date": "2026-05-25T12:00:00Z",
  "index": 1,
  "obtained": true,
  "parts_count": 0,
  "download_infos": {
    "download_token": "token_livery_12345",
    "download_path_data": "https://127.0.0.3/liveries/12345/data",
    "download_path_thumbnail": "https://127.0.0.3/liveries/12345/thumbnail.png",
    "download_path_texture": "https://127.0.0.3/liveries/12345/texture"
  },
  "sharing_date": "2026-05-25T12:00:00Z",
  "like_count": 0,
  "obtain_count": 0,
  "is_liked": false,
  "is_obtained": true,
  "is_own": true,
  "is_shared": false,
  "player_ids": [123456789]
}
```

必需字段：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `id` | int64 | 服务端涂装 ID |
| `shape` | int | 车型/涂装模板 ID |
| `sticker_dlc` | bool | 是否使用 DLC 贴纸 |
| `name` | string | 涂装名称 |
| `creation_date` | string | ISO8601 时间 |
| `edition_date` | string | ISO8601 时间 |
| `index` | int | 本地/服务器存储槽位 |
| `download_infos` | object | 下载信息 |
| `download_infos.download_token` | string | 下载 token |
| `download_infos.download_path_data` | string | 涂装编辑数据下载地址 |
| `download_infos.download_path_thumbnail` | string | 缩略图下载地址 |
| `download_infos.download_path_texture` | string | 纹理文件下载地址 |

目录接口额外建议字段：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `sharing_date` | string | 分享时间 |
| `like_count` | int | 点赞数 |
| `obtain_count` | int | 获取次数 |
| `is_liked` | bool | 当前用户是否点赞 |
| `is_obtained` | bool | 当前用户是否已获得 |
| `is_own` | bool | 是否当前用户自己的涂装 |
| `is_shared` | bool | 是否公开分享 |
| `player_ids` | []int64 | 拥有/相关玩家 ID，可选 |

## 获取可用存储槽位

```http
POST /wrc11/prod/liveries/getNextAvailableStorageIndex
```

用途：客户端上传新涂装前，请求服务端给出一个可用的涂装存储槽位。

请求示例：

```json
{
  "version": "v1",
  "flags": 0,
  "token": "session-token",
  "livery_shape": 3,
  "catalog_version": 2,
  "game_version": "1.5.26.0",
  "localisation": "CH_S"
}
```

请求字段：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `version` | string | 协议版本 |
| `flags` | int | 通用标志 |
| `token` | string | 会话 token |
| `livery_shape` | int | 车型/模板 ID |
| `catalog_version` | int | 目录版本，通常为 `2` |
| `game_version` | string | 游戏版本 |
| `localisation` | string | 语言区域 |

响应示例：

```json
{
  "status": 0,
  "status_text": "Success",
  "date": 1779649823,
  "data": {
    "livery_index": 1
  }
}
```

建议行为：

1. 不要长期返回 `-1`，因为 `livery_index = -1` 可能导致客户端后续保存/展示异常。
2. 服务端应按用户和 `livery_shape` 找一个可用槽位。
3. 如果不做复杂槽位管理，初期可以始终返回 `0` 或当前用户最大 index + 1。

## 上传涂装

```http
POST /wrc11/prod/liveries/uploadLivery
```

用途：客户端上传涂装编辑数据、缩略图和最终纹理。服务端需要保存文件并返回一个完整 `livery` 对象。

请求示例：

```json
{
  "version": "v1",
  "flags": 0,
  "livery_index": 1,
  "livery_shape": 3,
  "livery_name": "12324",
  "sticker_dlc": false,
  "encoded_data": "base64-editor-data",
  "encoded_data_thumbnail": "base64-thumbnail-png",
  "parts_count": 0,
  "encoded_data_livery": "base64-texture-data",
  "catalog_version": 2,
  "game_version": "1.5.26.0",
  "token": "session-token",
  "localisation": "CH_S"
}
```

请求字段：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `version` | string | 协议版本，通常 `v1` |
| `flags` | int | 通用标志，通常 `0` |
| `livery_index` | int | 存储槽位，来自 `getNextAvailableStorageIndex` |
| `livery_shape` | int | 车型/模板 ID |
| `livery_name` | string | 涂装名称 |
| `sticker_dlc` | bool | 是否使用 DLC 贴纸 |
| `encoded_data` | string | 涂装编辑数据 Base64 |
| `encoded_data_thumbnail` | string | 缩略图 PNG Base64 |
| `parts_count` | int | 部件/分片数量 |
| `encoded_data_livery` | string | 最终涂装纹理 Base64 |
| `catalog_version` | int | 目录版本 |
| `game_version` | string | 游戏版本 |
| `token` | string | 会话 token |
| `localisation` | string | 语言区域 |

请求和响应映射：

| 请求字段 | 响应字段 |
|---|---|
| `livery_index` | `data.livery.index` |
| `livery_shape` | `data.livery.shape` |
| `livery_name` | `data.livery.name` |
| `sticker_dlc` | `data.livery.sticker_dlc` |
| `parts_count` | `data.livery.parts_count` |
| `encoded_data` | 保存后对应 `download_path_data` |
| `encoded_data_thumbnail` | 保存后对应 `download_path_thumbnail` |
| `encoded_data_livery` | 保存后对应 `download_path_texture` |

成功响应：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": {
    "success": true,
    "error_code": 0,
    "id": 12345,
    "uid": "12345",
    "content_type": 0,
    "cancelled": false,
    "livery": {
      "id": 12345,
      "shape": 3,
      "sticker_dlc": false,
      "name": "12324",
      "creation_date": "2026-05-25T12:00:00Z",
      "edition_date": "2026-05-25T12:00:00Z",
      "index": 1,
      "obtained": true,
      "parts_count": 0,
      "download_infos": {
        "download_token": "token_livery_12345",
        "download_path_data": "https://127.0.0.3/liveries/12345/data",
        "download_path_thumbnail": "https://127.0.0.3/liveries/12345/thumbnail.png",
        "download_path_texture": "https://127.0.0.3/liveries/12345/texture"
      },
      "sharing_date": "2026-05-25T12:00:00Z",
      "like_count": 0,
      "obtain_count": 0,
      "is_liked": false,
      "is_obtained": true,
      "is_own": true,
      "is_shared": false,
      "player_ids": [123456789]
    }
  }
}
```

关键要求：

1. `data.success` 必须为 `true`，否则客户端走 `OnSaveLiveryDataFail`。
2. `data.livery` 必须存在，否则客户端不会得到可加入本地列表的涂装对象。
3. `data.id`、`data.uid`、`data.content_type`、`data.cancelled` 必须存在。
4. `content_type` 建议涂装固定为 `0`。
5. `cancelled` 正常上传完成为 `false`。
6. `uid` 用字符串形式 ID，例如 `"12345"`。

失败响应也建议保留完整字段，避免 parser 失败：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": {
    "success": false,
    "error_code": 1,
    "id": -1,
    "uid": "",
    "content_type": 0,
    "cancelled": true,
    "livery": {
      "id": -1,
      "shape": 3,
      "sticker_dlc": false,
      "name": "",
      "creation_date": "2026-05-25T12:00:00Z",
      "edition_date": "2026-05-25T12:00:00Z",
      "index": -1,
      "obtained": false,
      "parts_count": 0,
      "download_infos": {
        "download_token": "",
        "download_path_data": "",
        "download_path_thumbnail": "",
        "download_path_texture": ""
      },
      "sharing_date": "2026-05-25T12:00:00Z",
      "like_count": 0,
      "obtain_count": 0,
      "is_liked": false,
      "is_obtained": false,
      "is_own": false,
      "is_shared": false
    }
  }
}
```

## 获取涂装目录

```http
POST /wrc11/prod/liveries/catalog/getLiveries
```

用途：获取在线目录中的涂装和贴花列表。

请求示例：

```json
{
  "version": "v1",
  "flags": 0,
  "token": "session-token",
  "catalog_version": 2,
  "game_version": "1.5.26.0",
  "localisation": "CH_S"
}
```

响应结构：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": {
    "liveries": [],
    "stickers": [],
    "total": 0
  }
}
```

字段要求：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `data.liveries` | array | 涂装目录数组 |
| `data.stickers` | array | 贴花目录数组 |
| `data.total` | int | 总数，必须存在 |

注意：

1. 不要返回 `items`。
2. 客户端 parser 明确读取 `liveries`、`stickers`、`total`。
3. 如果返回涂装条目，条目必须满足目录涂装对象字段要求。

目录查询建议行为：

1. 默认返回 `is_shared = true` 的公开涂装。
2. 当前用户自己的涂装可以返回 `is_own = true`。
3. 当前用户已获得的涂装返回 `is_obtained = true`。
4. `total` 建议为 `len(liveries) + len(stickers)`，如果 stickers 不参与，可以为 `len(liveries)`。

当前实现：`getLiveries` 已从 SQLite 的 `liveries` 表读取记录，并联查当前用户的 `livery_obtains`、`livery_likes` 状态；上传成功的涂装默认 `is_shared = true`，因此会立即出现在目录结果中。`stickers` 暂时仍返回空数组。

## 获取单个涂装展示详情

```http
POST /wrc11/prod/liveries/catalog/getVitrine
```

用途：获取单个在线涂装的展示详情。语义上是单个 ID，但 MCP 说明显示 parser 将 `data` 当成集合遍历。

请求示例：

```json
{
  "version": "v1",
  "flags": 0,
  "id": 12345,
  "catalog_version": 2,
  "game_version": "1.5.26.0",
  "token": "session-token",
  "localisation": "CH_S"
}
```

MCP 推荐响应：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": [
    {
      "id": 12345,
      "shape": 3,
      "sticker_dlc": false,
      "name": "Vitrine Livery",
      "creation_date": "2026-05-25T12:00:00Z",
      "edition_date": "2026-05-25T12:00:00Z",
      "index": 1,
      "obtained": false,
      "parts_count": 0,
      "download_infos": {
        "download_token": "token_livery_12345",
        "download_path_data": "https://127.0.0.3/liveries/12345/data",
        "download_path_thumbnail": "https://127.0.0.3/liveries/12345/thumbnail.png",
        "download_path_texture": "https://127.0.0.3/liveries/12345/texture"
      }
    }
  ]
}
```

注意：

1. 原始说明推荐 `data` 为数组。
2. 当前实现保留对象结构，`data` 内包含 `success`、`error_code`、`livery`，其中 `livery` 按请求 `id` 从 SQLite 查询。
3. 如果目标是严格贴近 MCP 说明，建议回归 `data: []` 或 `data: [livery]`。
4. 该结构与 `getVitrine接口说明.txt` 存在差异，后续如实测客户端要求数组结构再统一调整。

## 获得/取消获得目录涂装

```http
POST /wrc11/prod/liveries/catalog/obtain
```

用途：用户获得或取消获得某个目录涂装。这个接口不需要返回完整 `livery` 对象。

请求示例：

```json
{
  "version": "v1",
  "flags": 0,
  "id": 12345,
  "obtain": true,
  "catalog_version": 2,
  "game_version": "1.5.26.0",
  "token": "session-token",
  "localisation": "CH_S"
}
```

请求字段：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `id` | int64 | 要获得/取消获得的涂装 ID |
| `obtain` | bool | `true` 获得，`false` 取消获得 |
| `catalog_version` | int | 目录版本 |
| `game_version` | string | 游戏版本 |
| `token` | string | 会话 token |
| `localisation` | string | 语言区域 |

成功响应：

```json
{
  "status": 0,
  "status_text": "Success",
  "msg": "",
  "date": 1779649823,
  "data": {
    "success": true,
    "error_code": 0,
    "id": 12345,
    "uid": "12345",
    "content_type": 0,
    "cancelled": false
  }
}
```

字段要求：

| 字段 | 类型 | 说明 |
|---|---:|---|
| `success` | bool | 必须存在 |
| `error_code` | int | `0` 才走成功分支 |
| `id` | int64 | 回传请求 ID |
| `uid` | string | 字符串 ID，必须叫 `uid` |
| `content_type` | int | 涂装建议 `0` |
| `cancelled` | bool | `false` 表示本次操作生效 |

服务端行为建议：

当前实现：`catalog/obtain` 已按 `id` 查找 `liveries.uid`，并对 `livery_obtains` 做 upsert；`obtain=true` 会设置当前用户已获得，`obtain=false` 会取消获得，同时维护 `liveries.obtain_count`，目录接口会随之返回对应的 `is_obtained` / `obtained` 状态。

1. `obtain = true` 时插入或更新用户-涂装关系为 obtained，`obtain_count` 可自增一次，返回 `cancelled = false`。
2. `obtain = false` 时删除或标记用户-涂装关系为 not obtained，是否减少 `obtain_count` 可按产品策略决定，建议初期不减少。
3. 如果涂装 ID 不存在，可以返回 `success = false`、`error_code = 1`、`cancelled = true`。
4. 如果当前目标只是让客户端流程跑通，可以暂时总是成功。

## 下载涂装编辑数据

建议路径：

```http
GET /liveries/:id/data
```

用途：下载上传时保存的 `encoded_data` 解码后的原始字节。

响应：

```http
200 OK
Content-Type: application/octet-stream
```

行为：

1. 根据 `:id` 找到涂装。
2. 返回 `data/liveries/<id>/data.bin`。
3. 如果文件不存在，返回 404。
4. 可以暂时不校验 `download_token`，后续再加。

## 下载涂装缩略图

建议路径：

```http
GET /liveries/:id/thumbnail.png
```

用途：下载上传时保存的 `encoded_data_thumbnail` 解码后的 PNG。

响应：

```http
200 OK
Content-Type: image/png
```

行为：

1. 返回 `data/liveries/<id>/thumbnail.png`。
2. 如果客户端对扩展名敏感，保留 `.png`。
3. 当前测试里 `:443` 需要省略，因此返回 URL 建议形如 `https://127.0.0.3/liveries/12345/thumbnail.png`。

## 下载涂装纹理

建议路径：

```http
GET /liveries/:id/texture
```

用途：下载上传时保存的 `encoded_data_livery` 解码后的最终涂装纹理。

响应：

```http
200 OK
Content-Type: application/octet-stream
```

行为：

1. 返回 `data/liveries/<id>/texture.bin`。
2. 文件名是否需要扩展名取决于客户端。当前纹理下载使用 `/liveries/:id/texture`，保持无扩展 URL。

## 推荐存储方案

当前项目使用 SQLite + 文件系统，推荐方案：

1. SQLite 保存元数据、用户关系、状态。
2. 文件系统保存大体积二进制内容。
3. 不把 Base64 大字段直接长期塞进 SQLite，避免数据库膨胀。

### 文件目录设计

建议新增：

```text
data/
  liveries/
    shape_3/
      12345/
        data.bin
        thumbnail.png
        texture.bin
        meta.json
      12346/
        data.bin
        thumbnail.png
        texture.bin
        meta.json
    shape_7/
      20001/
        data.bin
        thumbnail.png
        texture.bin
        meta.json
```

文件说明：

| 文件 | 来源字段 | 用途 |
|---|---|---|
| `data.bin` | `encoded_data` | 涂装编辑数据 |
| `thumbnail.png` | `encoded_data_thumbnail` | 预览图 |
| `texture.bin` | `encoded_data_livery` | 最终涂装纹理 |
| `meta.json` | 服务端生成 | 调试用，保存请求摘要和路径 |

目录规则：

```text
data/liveries/shape_<shape>/<uid>/
```

`shape` 用于按车辆分组，`uid` 用于唯一标识涂装。即使按 `shape` 分层，`uid` 仍应保持全局唯一。

`meta.json` 可选，建议开发阶段保留：

```json
{
  "id": 12345,
  "owner_user_id": 1,
  "shape": 3,
  "name": "12324",
  "index": 1,
  "sticker_dlc": false,
  "parts_count": 0,
  "created_at": 1779649823,
  "updated_at": 1779649823
}
```

### 数据库表设计

建议新增 `liveries` 表：

```sql
CREATE TABLE IF NOT EXISTS liveries (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uid TEXT NOT NULL UNIQUE,
  owner_user_id INTEGER NOT NULL,
  shape INTEGER NOT NULL,
  sticker_dlc INTEGER NOT NULL DEFAULT 0,
  name TEXT NOT NULL,
  livery_index INTEGER NOT NULL,
  parts_count INTEGER NOT NULL DEFAULT 0,
  data_path TEXT NOT NULL,
  thumbnail_path TEXT NOT NULL,
  texture_path TEXT NOT NULL,
  download_token TEXT NOT NULL,
  is_shared INTEGER NOT NULL DEFAULT 0,
  like_count INTEGER NOT NULL DEFAULT 0,
  obtain_count INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  sharing_at INTEGER NOT NULL DEFAULT 0
);
```

字段说明：

| 字段 | 说明 |
|---|---|
| `id` | 服务端涂装 ID |
| `uid` | 字符串 ID，建议等于 `id` 的字符串 |
| `owner_user_id` | 上传者用户 ID |
| `shape` | 车型/模板 |
| `sticker_dlc` | 是否使用 DLC 贴纸 |
| `name` | 涂装名称 |
| `livery_index` | 存储槽位 |
| `parts_count` | 部件数量 |
| `data_path` | `data.bin` 路径 |
| `thumbnail_path` | `thumbnail.png` 路径 |
| `texture_path` | `texture.bin` 路径 |
| `download_token` | 下载 token |
| `is_shared` | 是否公开进目录 |
| `like_count` | 点赞数 |
| `obtain_count` | 获取次数 |
| `created_at` | 创建时间戳 |
| `updated_at` | 更新时间戳 |
| `sharing_at` | 分享时间戳 |

建议索引：

```sql
CREATE INDEX IF NOT EXISTS idx_liveries_owner ON liveries(owner_user_id);
CREATE INDEX IF NOT EXISTS idx_liveries_shared ON liveries(is_shared, updated_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_liveries_owner_shape_index
ON liveries(owner_user_id, shape, livery_index);
```

`idx_liveries_owner_shape_index` 用于避免同一个用户、同一个车型、同一个槽位重复。

### 用户获得关系表

建议新增 `livery_obtains`：

```sql
CREATE TABLE IF NOT EXISTS livery_obtains (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  livery_uid TEXT NOT NULL,
  user_id INTEGER NOT NULL,
  obtained INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  UNIQUE(livery_uid, user_id)
);
```

用途：

1. `catalog/obtain` 更新这个表。
2. `getLiveries` 根据当前用户判断 `is_obtained`。
3. 上传者自己的涂装可以视为天然 `obtained = true`，也可以上传成功后插入一条 obtain 记录。

### 点赞关系表

如果后续实现 `/liveries/catalog/like`，建议预留：

```sql
CREATE TABLE IF NOT EXISTS livery_likes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  livery_uid TEXT NOT NULL,
  user_id INTEGER NOT NULL,
  liked INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  UNIQUE(livery_uid, user_id)
);
```

### 分享状态

当前可以直接放在 `liveries` 表：

| 字段 | 说明 |
|---|---|
| `is_shared` | 是否公开出现在 catalog |
| `sharing_at` | 分享时间 |

如果后续有审核、下架、删除，可扩展：

```sql
share_status TEXT NOT NULL DEFAULT 'private'
```

可选值：

| 值 | 说明 |
|---|---|
| `private` | 私有 |
| `shared` | 公开 |
| `hidden` | 隐藏 |
| `deleted` | 删除 |

初期不需要复杂化，`is_shared` 足够。

## 下载 URL 设计

当前实现统一从请求 `Host` 生成 base URL，行为与 `/download/car-state/:userID` 保持一致。这样客户端用 `127.0.0.3` 访问时，返回的涂装下载地址也会使用 `127.0.0.3`，而不是退回到 `ADDR` 或默认监听地址。

建议生成：

```text
https://127.0.0.3
```

不要生成：

```text
https://127.0.0.3:443
```

因为当前实测客户端可能无法处理显式 `:443`。

实现要求：即使请求 Host 是 `127.0.0.3:443`，响应里的下载 URL 也应剥掉默认 HTTPS 端口，返回 `https://127.0.0.3/...`。

推荐 URL：

```text
https://127.0.0.3/liveries/12345/data
https://127.0.0.3/liveries/12345/thumbnail.png
https://127.0.0.3/liveries/12345/texture
```

当前使用语义化路径：

```text
/liveries/:id/data
/liveries/:id/thumbnail.png
/liveries/:id/texture
```

## 上传处理逻辑设计

`uploadLivery` 服务端处理建议：

1. 读取 raw JWT body。
2. 解码到 `uploadLiveryRequest`。
3. 校验 token。
4. 校验基础字段：`livery_name` 非空、`livery_shape > 0`、`livery_index >= 0`。
5. Base64 解码 `encoded_data`、`encoded_data_thumbnail`、`encoded_data_livery`。
6. 插入 `liveries` 元数据，拿到自增 ID。
7. 创建目录 `data/liveries/shape_<shape>/<uid>/`。
8. 写入 `data.bin`、`thumbnail.png`、`texture.bin`。
9. 生成 `download_token`。
10. 更新 DB 文件路径和 token。
11. 插入或更新 `livery_obtains`，让上传者拥有该涂装。
12. 返回完整响应。

## ID 生成策略

建议直接使用 SQLite 自增 `id`。

`uid` 建议：

```text
strconv.FormatInt(id, 10)
```

`download_token` 开发阶段建议：

```text
token_livery_<id>
```

正式一点可以使用随机 32 字节 hex。

## 槽位策略

`getNextAvailableStorageIndex` 建议：

1. 根据当前用户和 `livery_shape` 查询已有 `livery_index`。
2. 从 `0` 开始找第一个未占用 index。
3. 返回该 index。
4. 如果没有限制，最大可以先设为 `99` 或不设限制。
5. 如果达到上限，再返回 `-1`。

伪逻辑：

```text
used = SELECT livery_index FROM liveries
       WHERE owner_user_id = ? AND shape = ?;

for i in 0..99:
  if i not in used:
    return i

return -1
```

## 目录展示策略

`getLiveries` 查询建议：

```text
SELECT * FROM liveries
WHERE is_shared = 1
ORDER BY updated_at DESC
LIMIT ?
OFFSET ?
```

当前请求说明里没有明确分页字段，初期可返回全部或固定前 N 条。

每条 livery 的状态：

| 响应字段 | 来源 |
|---|---|
| `is_own` | `owner_user_id == current_user_id` |
| `is_obtained` | `livery_obtains` 当前用户 obtained |
| `obtained` | 可与 `is_obtained` 保持一致 |
| `is_liked` | `livery_likes` 当前用户 liked |
| `like_count` | `liveries.like_count` |
| `obtain_count` | `liveries.obtain_count` |
| `is_shared` | `liveries.is_shared` |

## 私有与公开

上传接口本身不一定代表公开分享。

建议初期策略：

1. 上传成功后：`is_shared = true`。
2. 这样 `getLiveries` 能立刻看到上传的涂装，便于测试完整流程。

如果后续实现 `/liveries/catalog/share`：

1. 上传成功后：`is_shared = false`。
2. 调用 share 后：`is_shared = true`。

当前为了补全基础流程，建议先上传即公开。

## 文件安全与健壮性

建议限制：

| 项 | 建议 |
|---|---|
| `encoded_data_thumbnail` | 限制 5 MB |
| `encoded_data_livery` | 限制 50 MB |
| `encoded_data` | 限制 10 MB |
| 文件路径 | 只允许服务端生成，不接受客户端路径 |
| Base64 解码失败 | 返回业务失败响应 |
| 缩略图为空 | 可写入默认 `车1.png` 或空文件，取决于客户端容忍度 |
| 纹理为空 | 建议业务失败，或开发阶段写入当前 `data/data/车1` 占位 |

## 后续实现顺序

建议最小改动顺序：

1. 新增 `uploadLiveryRequest` 类型。
2. 新增 `liveryRecord` 或直接用现有 `liveryItem` 组响应。
3. 新增 SQLite migration：`liveries`、`livery_obtains`。
4. 新增文件保存 helper：`saveBase64File(base64Text, path string) error`。
5. 新增统一 base URL helper，去掉 `:443`。
6. 新增下载路由：`GET /liveries/:id/data`、`GET /liveries/:id/thumbnail.png`、`GET /liveries/:id/texture`。
7. 实现 `POST /wrc11/prod/liveries/uploadLivery`。
8. ~~把 `getLiveries` 从硬编码改成查 DB。~~ 已完成。
9. ~~把 `getVitrine` 从硬编码改成按 ID 查 DB。~~ 已完成，当前保留对象响应结构。
10. ~~把 `catalog/obtain` 从总是成功改成更新 `livery_obtains`。~~ 已完成。

## 最小 MVP

如果只为了最快补全基础流程，可以先实现这个最小版本：

1. 上传时保存到文件系统。
2. DB 只建 `liveries`。
3. `getLiveries` 返回全部 `liveries`。
4. `getVitrine` 按 ID 返回一个。
5. `obtain` 暂时只返回成功，不建关系表。
6. 上传成功默认 `is_shared = true`、`is_obtained = true`、`is_own = true`。
7. 下载 URL 使用 `https://127.0.0.3/liveries/<uid>/data`、`https://127.0.0.3/liveries/<uid>/thumbnail.png`、`https://127.0.0.3/liveries/<uid>/texture`，服务端通过 DB 找到 `data/liveries/shape_<shape>/<uid>/` 下的真实文件。

这套 MVP 足够让客户端完成基本车辆涂装流程。

## 实现原则

1. `uploadLivery` 必须返回完整 `livery`。
2. `obtain` 不返回完整 `livery`。
3. `getLiveries` 必须返回 `data.liveries`、`data.stickers`、`data.total`。
4. 下载 URL 不带 `:443`。
5. 文件保存用服务端生成路径，避免用户输入路径。
6. 大二进制放文件系统，元数据放 SQLite。
7. 初期不要过度设计审核、分页、权限、删除，先保证客户端 parser 和基础流程跑通。
