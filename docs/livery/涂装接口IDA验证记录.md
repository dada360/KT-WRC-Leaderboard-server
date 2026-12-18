# 涂装与贴纸接口 IDA 验证记录

本文件记录对 `WRCG.exe` 涂装/贴纸在线接口相关函数反编译后的确认结果，用于纠正早期文档中的误判，并作为服务端协议实现的依据。

## 1. 响应解析器与接口对应关系

| 接口索引 | 接口 | 响应解析函数 | 关键字段 |
|---:|---|---|---|
| 0 | `getMyLiveries` | `sub_14059A030` | 遍历顶层 `data` 数组，每项用 `sub_14059A690` 解析，结果存入响应对象 `+132` 数量、`+136` 指针 |
| 1 / 2 | `downloadLiveryEditionData` / `downloadLivery` | `sub_140599EF0` | `data.success`、`data.download_path_texture`、`data.download_token`、`data.parts_count` |
| 3 | `uploadLivery` | `sub_14059B2A0` | `sub_14059AD10` + `id`、`uid`、`content_type`、`cancelled`，可选 `data.livery` 对象（存于响应 `+216`） |
| 4 | `uploadLiveryPart` | `sub_14059ABC0` | `data.upload_ok`、`data.part_id`、`data.is_last` |
| 5 | `renameLivery` | `sub_14059A520` | `data.livery_shape`、`data.livery_index`、`data.livery_new_name`、`data.success` |
| 6 | `deleteLivery` | `sub_14059AAF0` | `data.success` |
| 7 | `duplicateLivery` | `sub_14059AAF0` | `data.success` |
| 8 | `/content/report` | 专用 report 解析 | 与涂装目录操作无关 |
| 9 | `getNextAvailableStorageIndex` | `sub_14059A450` | `data.livery_index` |
| 10 | `catalog/getLiveries` | `sub_14059AE80` | `liveries`（`sub_140599B20`）、`stickers`（`sub_140599DC0`）、`total` |
| 11 | `catalog/share` | `sub_14059ADE0` | `success`、`error_code`、`id`、`uid`、`content_type`、`cancelled` |
| 12 | `catalog/obtain` | `sub_14059ADE0` | 同上 |
| 13 | `catalog/like` | `sub_14059ADE0` | 同上 |
| 14 | `catalog/steal` | `sub_14059AAF0` | `data.success` |
| 15 | `catalog/getVitrine` | `sub_14059B1E0` | `sub_14059B3C0`（user_infos）+ 可选 `data.livery`（存于响应 `+496`） |
| 17 | stickers/rename | 与涂装 rename 对应 | `id`、`uid`、`new_name` |
| 18 | stickers/delete | 与涂装 delete 对应 | `id`、`uid` |
| 19 | stickers/duplicate | 与涂装 duplicate 对应 | `id`、`uid` |
| 21 | stickers/catalog/share | 与涂装 share 对应 | `id`、`uid`、`name`、`share` |
| 22 | stickers/catalog/obtain | 与涂装 obtain 对应 | `id`、`obtain` |
| 23 | stickers/catalog/like | 与涂装 like 对应 | `id`、`like` |

`sub_14059A690` 解析单条涂装基础字段，强制读取：

- `id`、`shape`、`sticker_dlc`、`name`、`creation_date`、`edition_date`、`index`
- `download_infos.download_token`
- `download_infos.download_path_data`
- `download_infos.download_path_thumbnail`
- `download_infos.download_path_texture`
- 可选 `obtained`、`parts_count`

`sub_140599B20` 在基础字段上追加：

- `sharing_date`、`like_count`、`obtain_count`、`is_liked`、`is_obtained`、`is_own`、`is_shared`
- 可选 `player_ids`

`sub_14059B3C0` 解析通用 `user_infos`：若存在 `user_infos`，要求其包含 `user_livery_like_count`、`user_livery_obtain_count`、`user_sticker_like_count`、`user_sticker_obtain_count`；可选 `player_ids`、`player_customization`（若存在则要求 `avatar_id`、`background_id`、`title_id`）。

## 2. 请求构造函数的验证结果

| 接口 | 构造函数 | 客户端实际提交字段 |
|---|---|---|
| 5 `renameLivery` | `sub_1406AFA10` / `sub_1406B0060` | `livery_shape`、`livery_index`、`livery_new_name` |
| 6 `deleteLivery` | `sub_1406AF6F0` / `sub_1406B0B00` | `livery_shape`、`livery_index` |
| 7 `duplicateLivery` | `sub_1406ADFA0` + `sub_1406B0DB0` / `sub_1406B0EE0` | `livery_index`（目标槽位）、`livery_shape`、`livery_name`、`livery_ref_index`（源槽位） |
| 10 `catalog/getLiveries` | `sub_1406E4BB0` / `sub_1406E5B20` / `sub_1406D3F60` | 通用请求包，服务端按 Token 识别用户 |
| 11 `catalog/share` | `sub_1405A0F10` | `id`、`uid`、`name`、`share` |
| 12 `catalog/obtain` | `sub_1406E5FE0` | `id`、`obtain` |
| 13 `catalog/like` | `sub_1406E5350` | `id`、`like` |
| 14 `catalog/steal` | `sub_1406E7850` | `livery_id` |
| 15 `catalog/getVitrine` | `sub_1406DEA90` | `id` |
| 17 stickers/rename | `sub_14059D480` | `id`、`uid`、`new_name` |
| 18 stickers/delete | `sub_14059DF40` | `id`、`uid` |
| 19 stickers/duplicate | `sub_14059E840` | `id`、`uid` |
| 21 stickers/catalog/share | `sub_1405A1510` | `id`、`uid`、`name`、`share` |
| 22 stickers/catalog/obtain | `sub_1406E5FE0`（a4=1 分支） | `id`、`obtain` |
| 23 stickers/catalog/like | `sub_1406E5350`（a4=1 分支） | `id`、`like` |
| 16 stickers/upload | `sub_1405A44F0` | `thumbnail`、`data`、`id`、`string_id`、`name`、`sticker_dlc` |

尚未找到直接组包函数的接口：

- `getMyLiveries`（index 0）：推断只携带登录 Token 和通用本地化字段，服务端不依赖额外业务字段。
- `downloadLivery` / `downloadLiveryEditionData`（index 1/2）：服务端当前兼容 `id`、`livery_id`、`uid`、`livery_shape + livery_index` 四种定位方式。
- `uploadLiveryPart`（index 4）：请求字段未在客户端找到直接构造点，服务端按常见字段兼容解析，并将 `part_id`、`is_last` 原样确认。

## 3. 下载与取消语义

`sub_1405A31B0(a1, content_type, id, flag)` 由分享/获得回调触发：

- `content_type > 1` 直接返回。
- `content_type == 0`（涂装）使用资源 `65/66` 与 `13/14`。
- `content_type == 1`（贴纸）使用资源 `54/55` 与 `15/16`。
- 它通过资源管理器拉取资源，不直接构造 HTTP 请求。

关键回调行为：

- `catalog/share` 回调 `sub_14059DD60`：仅当 `error_code == 0` 且 `cancelled == 0` 时调用 `sub_1405A31B0(..., 1)`；`cancelled != 0` 时只走成功回调，不下载。
- `catalog/obtain` 回调 `sub_14059DBD0`：仅当 `error_code == 0` 且 `cancelled == 0` 时调用 `sub_1405A31B0(..., 0)`；`cancelled != 0` 不下载。
- `like` / `steal` 只判断 `error_code == 0` 或 `success`。
- `uploadLivery` 回调 `sub_14059FC80`：读取 `+128` success 与 `+216` livery 指针，成功时加入本地列表。
- `uploadLiveryPart` 回调 `sub_14059FFB0`：读取 `+128` upload_ok、`+132` part_id、`+136` is_last；`is_last && upload_ok` 触发 `OnSaveLiveryDataSuccess`。
- `downloadLivery` 回调 `sub_14059F6F0`：仅当 `+1249` success 为真且 `+1248` 标志为 0 时，拷贝 `+1080` 纹理路径、`+1112` download_token、`+1184` parts_count。
- `renameLivery` 回调 `sub_14059F940`：用响应 `+132` 的 `livery_index` 和 `+136` 的新名称更新本地管理器槽位名称。
- `deleteLivery` 回调 `sub_14059F630`、`duplicateLivery` 回调 `sub_14059F880`、`steal` 回调 `sub_14059FB30`：只判断成功标志。

因此服务端返回：

- `obtain=true` 时 `cancelled=false`；`obtain=false` 时 `cancelled=true`。
- `share=true` 时 `cancelled=false`；`share=false` 时 `cancelled=true`。
- `like` 始终 `cancelled=false`（客户端不据此触发下载）。

## 4. 旧文档中的已确认错误

1. `getVitrine接口说明.txt` 把响应解析器写成 `sub_14059A030`，并建议 `data` 返回数组。  
   实际：`sub_14059A030` 是 `getMyLiveries` 解析器；`getVitrine` 解析器是 `sub_14059B1E0`，读取 `user_infos` 与 `data.livery`，`data` 应为对象，不是数组。

2. 旧分析把 `sub_140599EF0` 当作 `uploadLiveryPart` 解析器。  
   实际：`sub_140599EF0` 解析 `downloadLivery` / `downloadLiveryEditionData`；`uploadLiveryPart` 解析器是 `sub_14059ABC0`。

3. 旧文档若将 `sub_14059ADE0` 用于 `uploadLivery` 响应。  
   实际：`uploadLivery` 使用 `sub_14059B2A0`，其结构为 `sub_14059AD10` + `id/uid/content_type/cancelled` + 可选 `data.livery`。

## 5. 服务端当前实现状态

已完成：

- `getMyLiveries`：返回当前用户涂装数组。
- `downloadLivery` / `downloadLiveryEditionData`：返回 `success`、纹理地址、下载 token、`parts_count`。
- `uploadLiveryPart`：返回 `upload_ok`、`part_id`、`is_last`，并校验目标涂装归属。
- `renameLivery` / `deleteLivery` / `duplicateLivery`：按当前用户 `(shape, livery_index)` 定位，校验归属。
- `catalog/share` / `catalog/obtain` / `catalog/like` / `catalog/steal`：校验公开状态或归属，事务维护计数与获得/点赞关系。
- 下载信息与直接文件下载接口继续兼容既有路径；所有涂装下载地址自动附带 `?download_token=<download_token>`，文件接口按 `download_token` 校验，并兼容 `token`/`downloadToken` query 参数、`X-Download-Token`/`X-Livery-Token` 请求头和 `Authorization: Bearer`。
- 存储槽位 `getNextAvailableStorageIndex` 按同一用户、同一 `shape` 下当前最大 `livery_index + 1` 递增分配，不复用已删除槽位；`uploadLivery` 仍按客户端回传的 `livery_index` 写入并校验槽位占用。
- 后台涂装编辑器新增涂装时 `livery_index` 可留空，留空后按上述递增规则自动分配。
- 贴纸目录 `stickers/catalog/get` 当前按需求返回空列表 `{"stickers":[],"total":0}`，贴纸系统后续再实现。

权限规则：

- 重命名、删除、分享、复制：仅涂装拥有者。
- 获得、点赞、偷取：仅公开涂装（`is_shared = 1`）或本人涂装；本人涂装不重复计入获得/偷取计数。
- 取消获得/取消分享：返回 `cancelled=true`，阻止客户端继续拉取下载资源。
- 私有涂装不会出现在其他用户的目录/展示接口中。

尚未确定、需要后续验证：

- `uploadLiveryPart`：按用户最新说明，每次上传都是完整涂装数据，该接口不应存在；当前先保留兼容实现，暂不继续处理。
- `catalog/steal` 是否应复制涂装到当前用户车库，而非仅更新获得状态；当前实现为更新获得状态并维护计数。
