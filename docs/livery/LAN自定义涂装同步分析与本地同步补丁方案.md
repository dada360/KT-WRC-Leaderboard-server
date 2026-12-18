# LAN 自定义涂装同步分析与本地同步补丁方案

> 适用客户端：WRC Generations Windows x64（版本标记 `63b69967`，镜像基址 `0x140000000`，以下地址均为 RVA/VA 直接地址）。
> 服务端：`D:/gohttp/wrcscore`（本地 `https://127.0.0.1:443`，`ktos.kylotnn.com` 由 `wrcgroute` 劫持）。
> 结论先行：**LAN（RakNet 后端）只有"发送端"涂装同步，没有在线大厅服务器的 `LobbyLiveryEveryoneSend` 回发，所以自定义涂装在 LAN 大厅展车上保持不住，需要客户端侧本地同步补丁。**

---

## 1. 现象与实测证据

### 1.1 现象

LAN 大厅选车界面选中自己上传的自定义涂装（如 livery 7「碳纤」）后：

1. 车先变成 `NEUTRE`（空白车壳，即"白膜"）；
2. 随后 `Material to Custom CARBON` 自定义材质能正确套上（说明 texture/data 下载解析正常）；
3. 0.02–1.6 秒后车被再次 `Unload/Load`，材质被换回原厂 `OGIER`（或 `EVANS`），自定义涂装丢失；
4. 该循环反复出现。

单机模式选同一涂装正常（单机发车走 `WrcCarSelectionScreen::SetupAndLaunchRace`，直接把 slot0 的 MaterialsInfos 拷进车对象）。

### 1.2 关键日志（2026-12-18 多次实测，owner=100 / is_own=true 时同样复现）

游戏日志 `WRCG.log`（UTC，本地时间 = UTC+8）：

```
12:16:12.134  Unloading livery OGIER → Loading car
12:16:12.467  Replaced OGIER/BODY.PMA with NEUTRE/BODY.PMA        ← 白膜
12:16:14.133  Unloading livery NEUTRE → Loading car
12:16:14.134  Replaced NEUTRE/BODY.PMA with OGIER/BODY.PMA        ← 回原厂
12:16:14.697  Replaced ... Material to Custom CARBON (×12 部件)   ← 自定义材质生效
12:16:14.716  Unloading livery OGIER → Loading car                ← 又重载
12:16:14.771  Replaced OGIER/BODY.PMA with NEUTRE/BODY.PMA        ← 又白
12:16:15.588  Unloading livery NEUTRE → Loading car
12:16:15.855  Replaced PMA/BODY.PMA with OGIER/BODY.PMA           ← 又回原厂
```

服务端日志 `data/logs/server.log`（已开 `WRC_LOG_ALL=1` 全请求日志）：

```
12:16:11.458 [liveries] getLiveries user=100 tab=1 shape=5 filter=5 limit=-1 offset=0 -> 1 [7(owner=100,obt=1)]
12:16:12.117 GET /LiveryEditor/liveries/7/thumbnail.png 200
12:16:12.120 GET /LiveryEditor/liveries/7/texture 200
```

重载发生时刻**没有任何服务器请求**，整个过程客户端本地完成；`owner_user_id=100`、`is_own=true`、`is_obtained=true` 时仍然复现（此前怀疑的 `is_own=false` 不是本轮根因）。

### 1.3 根因

- LAN 大厅展车每次玩家槽位数据刷新都会按"大厅玩家槽位 car setup（车型 + 原厂涂装）"重建车辆；
- 自定义涂装**只存在于 `WrcOnlineCustomLiveriesManager` 的 slot0**，选涂装时只是本地写 slot0 + 预览套材质（`sub_1407070B0`）；
- 大厅玩家槽位里的自定义涂装信息，按协议要由在线大厅服务器收到客户端 `LobbyLiveryInfo` 后广播 `LobbyLiveryEveryoneSend` 写回；LAN 走 `RaknetNetworkManager`，没有这个服务器回发，槽位里始终是原厂涂装；
- 因此每次重建都会回到原厂涂装（重建过程中先套 NEUTRE 基础壳，即白膜，再被下一次重建覆盖）。

---

## 2. 网络后端与在线/LAN 区别

| 项 | 值 |
|---|---|
| 配置键 | `Engine` / `UseKtOSMultiplayer`（默认 1，注册函数 `sub_14033F910`，值存于 `byte_141D671F0` 附近） |
| 后端选择 | `sub_1411B4DF0`（`RakNetNetworkManager.cpp` 初始化） |
| 在线后端 | `UseKtOSMultiplayer!=0` 且 `byte_141C8D3F0!=0` → `sub_1411B0950` 构造（配合 `/wrc11/prod/multiplayer/connect` 返回 `client_id / connection_password / room_id`） |
| LAN/P2P 后端 | 开关关闭 → `sub_1411C0AF0` / `sub_1411C3580`（`RaknetNetworkManager`，UDP 60000–60031） |
| 线上接口 | `/wrc11/prod/multiplayer/connect` 由本地服务端 `handleMultiplayerConnect` 返回 status=7 "No multiplayer sever found"（在线大厅未启用） |

结论：服务端目前没有实现在线大厅（KT 实时服务器 + 房间协议），LAN 是关闭在线后端后的本地 P2P 模式。

---

## 3. 涂装同步协议（WrcNetworkManager）

`WrcNetworkManager` 虚表位于 `0x14172B200`（RTTI 名称指针在 `0x14172B1F8`），相关槽位：

| 槽位偏移 | 函数 | 说明 |
|---|---|---|
| `+0x560`（1376） | `sub_1407E1810` `WrcNetworkManager::SendLiveryInfo` | 构造并发送 `LobbyLiveryInfo` |
| `+0x2D0`（720） | 未展开 | 判断是否处于可发送涂装信息的状态（连接/大厅态） |
| `+0x368`（872） | 未展开 | 取当前玩家槽位号/索引（进入 `LobbyLiveryInfo` field0） |
| `+0x300`（768） | 未展开 | 断开处理里的另一个状态判断 |

### 3.1 `LobbyLiveryInfo`（客户端 → 服务器）

- 消息描述符：`sub_1401F3790`（`"LobbyLiveryInfo"`, 格式 `"vssss"`，格式注册对象 `unk_141C5C2C0`）
- 消息构造：`sub_140D27D70(&msg, &unk_141C5C2C0)` + `sub_140D286E0(&msg, fieldIndex, ...)` 逐字段填充
- 发送：`sub_140BFB5C0(qword_141C98740, 0, 0, ...)`（经当前网络后端发出）
- 字段（`SendLiveryInfo` 内构造）：
  - field0：4 个 float —— `{ 槽位/玩家索引, shape, index, parts_count }`
  - field1 / field2 / field3：3 个字符串（由 `download_path_texture` 经 `"LiveryEditor/"` 切片得到，实现见 3.4 注意）
  - field4：`download_token`（涂装对象 `+984`，经 `sub_14070C8B0` 拷入定长缓冲）
- 数据来源：`sub_14059C660(qword_141C2C310, 0)` 取 slot0 涂装对象。

### 3.2 `LobbyLiveryEveryoneSend`（服务器 → 全员）

- 描述符 `sub_1401F3770`（`"LobbyLiveryEveryoneSend"`）
- 推测：在线大厅服务器收到 `LobbyLiveryInfo` 后，校验并广播给房间内所有客户端（含发送者），客户端收到后把该玩家的自定义涂装信息写回大厅玩家槽位，随后展车重建时才能保持自定义涂装。
- **该回发在 LAN 下不存在**（无服务器）；接收处理函数尚未在 IDA 中定位（见 §6 TODO）。

### 3.3 `LobbyLiveryRemove`

- 描述符 `sub_1401F37B0`（`"LobbyLiveryRemove"`），移除大厅内某玩家的自定义涂装信息。

### 3.4 `SendLiveryInfo` 的 URL 切片（重要注意点）

`sub_1407E1810` 对 `download_path_texture`（obj+952）做：

```c
v14 = strstr(textureUrl, "LiveryEditor/");
// 若 v14 == NULL 直接解引用崩溃（2026-12-17 LAN 崩溃根因，已通过服务端 URL 加 LiveryEditor/ 前缀规避）
// 随后按 v14 位置做 memcpy/截断/重拼，生成字段字符串
```

反编译显示其切片长度使用的是整条原串长度，对 `https://host/LiveryEditor/liveries/7/texture?download_token=...`
这类"前缀不一定在开头"的 URL 存在**越界读/取到垃圾子串**的嫌疑——也就是说即使 LAN 有对端收到
`LobbyLiveryInfo`，里面的路径字段也可能是坏的。补丁里若要做真同步，需要把这里统一成客户端期望的格式
（动态断点确认字段实际内容后再定：可能是 `https://host/LiveryEditor/...` 或相对路径 `LiveryEditor/...`）。

### 3.5 `SendLiveryInfo` 的 4 个调用点（虚表 `+0x560` 直接调用）

| 调用指令地址 | 所在函数 | 时机/条件 |
|---|---|---|
| `0x1407DEEE1`（`call qword ptr [rax+560h]`） | `sub_1407DE9E0` `WrcNetworkManager::OnConnection` | 连接建立；末尾若 `(vtable+720)(this)!=0` 会发送 |
| `0x1407DEFD0` | `sub_1407DEF70` `WrcNetworkManager::OnDisconnection` | 断开前；若 `(vtable+720)!=0 && (vtable+768)==0` 先 `+1360` 再 `SendLiveryInfo` |
| `0x1407DF930` | `sub_1407DF900` | 当 `(vtable+872)(this)==a2` 且 `this[4]==10`（某状态=10，疑似大厅/准备态） |
| `0x1407E17F8` | `sub_1407E16D0` | 重置状态后 `a2==0` 时调用 |

这也解释了为什么 LAN 下选涂装会走到 `SendLiveryInfo`（之前崩溃即发生在 LAN 选涂装时）。

---

## 4. IDA 函数/数据总表

### 4.1 涂装对象与列表（WrcOnlineCustomLiveriesManager）

| 地址/偏移 | 符号/含义 |
|---|---|
| `qword_141C2C310` | `WrcOnlineCustomLiveriesManager` 全局指针 |
| `manager+1356/1360` | 第三组列表（我的涂装/已获取），count/data |
| `manager+1368` | 第一组列表（`catalog/getLiveries` 结果），count `+1372`、data `+1376` |
| `manager+1384/1392` | LAN 选车界面筛选后的列表，count `+1388` |
| `manager+4616 + 8*slot` | 当前涂装槽 slot0 / slot1（`slot ∈ {0,1}`） |

涂装对象布局（大小 `1120` 字节，`sub_14059AE80` 中按 1120 步进分配）：

| 偏移 | 字段 |
|---|---|
| `+8` | `obtained`（private flag，JSON `obtained`） |
| `+12` | `id` |
| `+48` | `player_ids` 解析结果（`sub_140879B00`） |
| `+344` | `sticker_dlc` |
| `+352` | `name`（std::string） |
| `+400/+436` | creation_date / edition_date |
| `+488` | `download_path_thumbnail` |
| `+744` | `download_path_data` |
| `+848` | `sharing_date` |
| `+884/+888` | like_count / obtain_count |
| `+892/+893/+894/+895` | `is_liked` / `is_obtained` / `is_own` / `is_shared` |
| `+904` | `shape` |
| `+912` | `index`（storage index） |
| `+936` | 资源/下载状态对象（`+++`vtable；`sub_14059A690` 末尾调 `vtable+56` 重置） |
| `+944` | 资源就绪标志（byte，下载完成后置位） |
| `+952` | `download_path_texture` |
| `+984` | `download_token`（SendLiveryInfo 用） |
| `+1056` | `parts_count` |
| `+1080` | `MaterialsInfos`（自定义材质信息，单机发车时被拷贝到车） |

关键函数：

| 地址 | 作用 |
|---|---|
| `sub_14059C660(manager, slot)` | 读当前槽位涂装对象指针（`slot<=1`） |
| `sub_1405A37D0(manager, obj, slot)` | 写槽位（会释放旧对象，若旧对象不在列表里）；LAN 选涂装 `sub_140706C00` 调用它 |
| `sub_1405A30E0(manager, slot)` | 释放槽位对象（不在列表则销毁）并清空槽位 |
| `sub_140599B20(a1, json)` | 解析 `getLiveries` 单条：调 `sub_14059A690` + `sharing_date/like_count/obtain_count/is_liked/is_obtained/is_own/is_shared/player_ids` |
| `sub_14059A690(a1, json, a3)` | 解析通用字段（id/shape/sticker_dlc/name/dates/index/obtained/parts_count/download_infos） |
| `sub_14059AE80(a1, json)` | 解析 `liveries` 数组写入 `manager+1368` 列表（同时解析 `stickers`、`total`） |
| `sub_14059C910(manager)` | 第一组列表中存在 `is_obtained==0` 则返回 1 |
| `sub_14059C8D0(manager)` | 第一组列表中存在 `is_obtained!=0` 则返回 1 |
| `sub_14059C760(obj, flag)` | 按 `obj.shape(+904)` 在本地车辆列表找可用车（LAN 界面过滤要求非 0） |
| `sub_1405A3E30(obj)` | 初始化涂装资源/下载状态对象（`obj+560` 等） |
| `sub_140598530(manager, obj)` | 通知列表内其他涂装对象刷新（非当前项调 `vtable+8`） |
| `sub_1405A3C30(obj, cb)` | 注册资源就绪回调 |
| `sub_1405DA490` | 资源就绪回调 wrapper（调 `vtable+16` 与 `sub_140C8B910(...,1)`） |

### 4.2 LAN 选车界面（WrcDriversSelectionScreen）

| 地址 | 作用 |
|---|---|
| `sub_140705A40` | 屏幕构造：`+1464=0`（默认原厂涂装列表）、`+1424=41`（shape 默认，请求时映射为 -1）、`+1440=5`、`+1408=139` 等 |
| `sub_1407064A0` | 屏幕初始化 + 发起 `getLiveries` 请求：`sub_140604D20` 填结构，`v25[0]=1`(tab=1)、`v25[1]=5`(search_filter)、`v25[6]=*(screen+1424)`(shape)，`sub_1406EF210` 组请求，`sub_140409850` 发送；同时清空 `screen+1384` 模型 |
| `sub_1406EF210` | 构造 `catalog/getLiveries` 请求（`shape=41` 映射为 `-1`；tab>=2 走另一套 search 字段） |
| `sub_1407061E0` | 响应回调：复制 `manager+1368` 列表，存在未获取项则 `sub_1408D9B90(screen+1152,1)`，存在已获取项则 `(...,2)` |
| `sub_1407068C0(screen, n)` | 切换子列表：`n=1` 需 `sub_14059C910`；`n=2` 需 `sub_14059C8D0`；置 `+1464=n` 后 `sub_1405DA930` 重建界面列表 |
| `sub_140705D00` | 构建 `screen+1384/1392` 列表：`+1464==0` 原厂；`==1` 仅 `is_obtained==0`；`==2` 仅 `is_obtained!=0`；并要求 `sticker_dlc`/`sub_14059C760`/`sub_14083A590` 通过 |
| `sub_140706070` | 生成列表项：`+1464!=0` 且 `obj+916==0` 时 `sub_1405A3E30(obj)` 并注册 `sub_1405DA490` 回调；`sub_1405D7200` 挂模型 |
| `sub_140706F30` | 选中/悬停项：`sub_1405A3C30` 注册就绪回调，调 `sub_1407070B0` 预览套材质 |
| `sub_140706E80` | 周期更新：`v2=sub_1405D7650(screen, *(screen+856))` 若 `obj+916==1` 且 `+1488==0` → `sub_1407070B0`；若 `+1492>=0` 且 `obj+944!=0` → `sub_1407070B0` + `(vtable+840)(screen,idx)`（= `sub_140706C00`）+ `+1492=-1` |
| `sub_140706C00` | **选中确认**：`sub_14059B980(obj,0)` 找车；若资源就绪 → `sub_1405A37D0(manager,obj, *(BYTE*)(screen+40))` 写 slot0 + 通知 `screen+1448` 回调（传车型 id）+ `screen+1480=obj`；否则走 `sub_140598530` 下载流程 |
| `sub_1407070B0` | 预览套材质：`sub_140958950(qword_141C7A7F0, car)` 取材质管理对象 → `sub_140955380(matMgr, matMgr2, obj+1080, 0)`；成功后 `screen+1488=1` |
| `sub_140706DB0` | 设置 `screen+1448` 通知处理器（默认对象 vtable `off_1416D4178`，槽 +32 → `sub_1404167E0` → 调 `sub_1406F5830` 或父级处理器） |
| `sub_14059B980(obj, a2)` | 按 `shape(+904)`/`+536` 找本地游戏车辆对象 |

### 4.3 发车/展车重载/材质应用

| 地址 | 作用 |
|---|---|
| `sub_1406F5830` | `WrcCarSelectionScreen::SetupAndLaunchRace`：单机发车。`sub_14059C660(manager, *(BYTE*)(a1+40))` 取 slot0 → `sub_140414230(carObj+496, obj+1080)` 拷 MaterialsInfos，并写 `carObj+520` |
| `sub_1408F0470` | `WrcCarLoader::LoadCar`（日志 `Loading car %s`） |
| `sub_1405BE7D0` | 按给定 car/livery 描述重建一辆车：`Unload` 旧车 → `sub_1408F0470` 重新加载（日志 `Unloading car/livery`、`Replaced ...`） |
| `sub_1405BE8C0` | 批量重建多辆车（每个槽调用 `sub_1405BE7D0` / `sub_1408F0470`） |
| `sub_14070F2D0` | 大厅按玩家槽位数组重建展车：`a2` 为槽位数组，`a1+240` 起 9 个槽位依次 `sub_1405BE7D0`（条件满足时）；**这是选涂装后反复重载的触发源之一** |
| `sub_14070CD60` | 取玩家槽位 car setup |
| `sub_14086FEF0` | `WrcShowroom::PushLiveryEditorScreen`：进涂装编辑展车；检查 `slot0==0 \|\| slot0->is_own(+894)!=0` 否则 `sub_1405A30E0` 释放 slot0 并重载原厂车 |
| `sub_140870AC0` | `WrcShowroom` 帧更新同类检查：`car可用 && (slot0==0 \|\| is_own!=0)` 否则释放 slot0 重载 |
| `sub_140870370` | `WrcShowroom::GoToShowroom` |
| `sub_140870C00` | `WrcShowroom` 重载当前展车（`sub_1405BE7D0`） |
| `sub_14086F4E0` | `WrcShowroom` 初始化/加载展车 |
| `sub_140955380` | 将 livery 的 MaterialsInfos 套到材质管理器（`-- Livery : Replaced %s's Material to Custom %s` 日志来自 `sub_140959680`） |
| `sub_140959680` / `sub_140959C10` | 材质替换日志：`Replaced %s's Material to Custom %s` / `Replaced %s with %s` |
| `sub_14094F1A0` | `WrcVehiclesMaterialManager` 初始化：车辆 livery 记录 `+400 != 0` 时从 `sub_14059C660(manager,0)` 取 slot0 套用（车加载时自动套自定义材质） |

### 4.4 涂装编辑器/调试窗口（`sub_1406F1550`）

- ImGui 调试窗口（`Sticker Editor ImGui`）逐项打印涂装字段：`Own = %s(+894)`、`Shared = %s(+895)`、`Obtained = %s(+893)`、`Liked = %s(+892)`、`Private = %s(+8)`、`UserName = sub_140452630(obj+48)` 等；可作为字段偏移的交叉验证。

### 4.5 网络消息/接收辅助

| 地址 | 作用 |
|---|---|
| `sub_1407E1810` | `SendLiveryInfo`（详见 §3） |
| `sub_14070C8B0(dst, std::string*)` | 把 std::string 拷贝到 256 字节定长缓冲（SendLiveryInfo field4 token 用） |
| `sub_140D27D70(buf, descriptor)` | 初始化消息对象（消息描述符对象，如 `unk_141C5C2C0`） |
| `sub_140D286E0(msg, fieldIndex, &value)` | 设置消息字段 |
| `sub_140BFB5C0(netObj, 0, 0, &meta, &msg, 0)` | 发送消息（SendLiveryInfo 使用） |
| `sub_140BFDD80(netObj)` | 取连接/通道信息（`OnConnection` 里用） |
| `sub_140355920` / `sub_140354150` | std::string 拷贝/赋值辅助（SSO 处理） |
| `sub_1403C8F00(qword_141BED7A0)` | 取玩家/Profile 对象（SendLiveryInfo 里取 `vtable+176` 字符串、`vtable+392` 状态） |

---

## 5. 本地同步补丁方案（待实现）

目标：LAN 房间内，本地玩家选中自定义涂装后，**自己大厅展车与房间内其他玩家都能看到该涂装**。

### 5.1 关键点

1. **本地展车保持涂装**：LAN 下大厅重建车走 `sub_14070F2D0` / `sub_1405BE7D0` / `WrcShowroom` 路径，重载后不会自动套 slot0 的自定义材质。
   - 方案 A：hook `sub_1405BE7D0` 返回后（或车重载完成事件）给本地玩家的车重新套 `slot0+1080` MaterialsInfos（等价 `sub_1406F5830` 的 `sub_140414230(car+496, obj+1080)`）；
   - 方案 B：hook `sub_14070F2D0` / `sub_140870C00` 重载前，临时把槽位 car setup 的 livery 改为自定义涂装对应的值；
   - 方案 C（最小侵入）：在 `sub_1407070B0` 预览套用成功后，阻止随后的原厂重载（需要精确定位触发重载的入口并跳过本次）。
2. **发给房间其他人**：`SendLiveryInfo` 已经在 LAN 下被调用（选涂装时），但：
   - 需要确认 LAN/RakNet 后端到底把 `LobbyLiveryInfo` 发给了谁（host 广播给所有 peer，还是发给"服务器"地址导致丢弃）——动态断点 + 抓包确认（`sub_140BFB5C0` / `sub_14070C8B0` 入参）；
   - 在线场景由服务器回发 `LobbyLiveryEveryoneSend`，LAN 没有；若 RakNet 后端只是把 `LobbyLiveryInfo` 广播给其他 peer，则需要对端补丁在收到 `LobbyLiveryInfo` 后直接按涂装信息下载并套用；
   - 或者补丁自行在本地 hook：选中涂装时，除原 `SendLiveryInfo` 外，再用相同消息（`LobbyLiveryInfo` 或对齐 `LobbyLiveryEveryoneSend` 的接收处理）广播给 LAN 对端，对端收到后走"下载 texture/data + 生成临时 livery 对象"的流程。
3. **消息格式**：`LobbyLiveryInfo` = `vssss`，field0 为 4 个 float，field4 为 `download_token`，field1-3 为路径字符串（`SendLiveryInfo` 切片有越界嫌疑，需统一格式并验证对端能按路径下载 `thumbnail.png / texture / data`）。
4. **`LobbyLiveryEveryoneSend` 接收端**尚未在 IDA 定位到：它是"把收到的玩家涂装信息写回大厅玩家槽位"的关键。定位思路：
   - 在 x64dbg 里对 `LobbyLiveryInfo` 发送断点 `0x1407E1810`，观察调用栈与 `sub_140BFB5C0` 实际下发；
   - 在 `LobbyLiveryEveryoneSend` 描述符函数 `0x1401F3770` 下断，看运行到大厅时是否有触发；若无，说明 LAN 真没有这条消息；
   - 用消息格式 `"vssss"` 对应字段读取函数反查接收 handler（搜索调用 `sub_140D27D70` + 5 次字段读取的函数，位于 `WrcNetworkManager.cpp` 区域 `0x1407Dxxxx–0x1407Fxxxx`）。

### 5.2 建议实现顺序

1. 先做**本地展车保持**（hook 重载后重新套 `sub_140414230(car+496, slot0+1080)` 或等价调用），确认 LAN 大厅自己能看到自定义涂装；
2. 再做**对端同步**：在 x64dbg 确认 `SendLiveryInfo` 在 LAN 的下发对象/报文实际内容；
3. 修复 `SendLiveryInfo` 的 URL 切片（或在校验后直接改写传入的 URL 格式），保证字段里是对端可下载的地址（`LiveryEditor/liveries/<uid>/texture?...` 形式）；
4. 对端收到后按 `getLivery` 下载（`GET thumbnail.png / texture / data`）→ 构造临时 livery 对象（参考 `sub_140599B20`/`sub_14059A690` 字段布局）→ 写 `sub_1405A37D0` 对应玩家的槽位或大厅玩家槽位 → 重载展车；
5. 回归验证：单机选涂装正常、LAN 自己正常、LAN 双端互看正常、不崩溃（注意 `strstr` 空指针历史坑）。

### 5.3 断点清单（x64dbg，基于 `63b69967`）

| 地址 | 用途 |
|---|---|
| `0x1407E1810` | `SendLiveryInfo` 入口：确认 LAN 选涂装时的调用栈与 `slot0` 内容 |
| `0x1407E17F8` / `0x1407DEEE1` / `0x1407DEFD0` / `0x1407DF930` | `SendLiveryInfo` 的 4 个虚表调用点：确认哪个触发 |
| `0x140BFB5C0` | 通用消息发送：看 LAN 后端把 `LobbyLiveryInfo` 发往哪里 |
| `0x14070C8B0` | 观察 field4 token 拷贝 |
| `0x140706C00` | LAN 界面选中确认：看 slot0 写入与 `screen+1448` 通知 |
| `0x1407070B0` | 预览套材质（`sub_140955380` 调用） |
| `0x1405BE7D0` / `0x14070F2D0` / `0x140870C00` | 车重载入口：确认谁在反复重载 |
| `0x14086FEF0` / `0x140870AC0` | `WrcShowroom` 的 `is_own` 检查与 slot0 释放 |
| `0x1406F5830` | 单机发车拷贝 slot0 MaterialsInfos 的参考实现 |
| `0x14172B200`（虚表） | `WrcNetworkManager` 虚表基址，对应槽 `+0x560`=SendLiveryInfo |

---

## 6. TODO（待确认）

- [ ] `LobbyLiveryEveryoneSend` / `LobbyLiveryRemove` 的接收 handler 地址与处理逻辑（可否脱机调用，实现本地回环）
- [ ] LAN/RakNet 下 `sub_140BFB5C0` 的实际发包目标与报文内容（抓包：UDP 60000 端口上的消息类型与负载）
- [ ] `SendLiveryInfo` 生成的 field1–3 字符串在当前 URL 格式下的真实值（内存 dump 对比）
- [ ] 确认 `sub_14070F2D0` 是否就是 LAN 大厅展车重建入口（与反复重载时刻对齐）
- [ ] `sub_1405BE7D0` 重建后车身对象/材质管理器指针位置（用于重载后重新套 `sub_140414230`）
- [ ] 补丁宿主形式：沿用现有 `dinput8.dll`（ModLoader/WRCGMod）加载，避免二次注入

---

## 7. 参考文件

- 服务端实现：`internal/app/handlers_liveries.go`（`getLiveries`/`obtain`/URL 生成）、`internal/app/handlers_livery_actions.go`、`internal/app/admin_liveries.go`
- 服务端文档：`docs/livery/涂装接口IDA验证记录.md`、`docs/livery/liveries_flow_design.md`、`docs/livery/涂装贴图容器分析.md`
- 客户端日志：`<GameDir>/WRCG.log`、`<GameDir>/wrcgroute.log`
- 服务端日志：`D:/gohttp/wrcscore/data/logs/server.log`
- 联机插件说明：`<GameDir>/联机说明.md`（LAN/P2P 加载器说明）
- 本地服务端数据：`D:/gohttp/wrcscore/data/wrc.db`（表 `liveries` / `livery_obtains`）
