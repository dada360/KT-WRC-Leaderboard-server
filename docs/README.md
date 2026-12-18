# 文档索引

`wrcscore` 的文档按主题放在 `docs/` 下，根目录只保留 `README.md`（项目总览与运行）和 `CLAUDE.md`（开发约定）。

## docs/protocol/ — 接口与抓包分析

| 文件 | 说明 |
|---|---|
| `getAllChallenges接口详细说明.md` | `getAllChallenges` 请求/响应字段与挑战对象结构 |
| `getAllChallenges分类说明.md` | 赛季页挑战槽位（日赛/周赛/单人/车队）的分类结论 |
| `按挑战UID汇总Specials.md` | 官方抓包中各挑战 UID 的赛段配置汇总 |
| `captures/*.analysis.json` | 官方客户端流量分析原始结果（按抓包时间命名） |

## docs/livery/ — 涂装与贴纸

| 文件 | 说明 |
|---|---|
| `liveries_flow_design.md` | 涂装接口、上传/下载流程、SQLite 表与文件存储方案 |
| `涂装接口IDA验证记录.md` | 涂装/贴纸接口解析器与请求构造的 IDA 验证结论 |
| `涂装贴图容器分析.md` | 自定义贴图容器 `pnf5ee7` 的二进制格式与校验规则 |
| `涂装贴纸流程分析.md` | 涂装编辑器中贴纸选择/序列化/上传流程 |
| `贴纸系统实现分析.md` | 贴纸子系统端点、组包、序列化与渲染链分析 |
| `LAN自定义涂装同步分析与本地同步补丁方案.md` | LAN 自定义涂装不同步的原因、IDA 函数总表、本地同步补丁方案与断点清单 |
| `getLiveries接口说明.txt` | 涂装目录接口原始说明（早期笔记） |
| `getVitrine接口说明.txt` | 涂装橱窗接口原始说明（早期笔记，含更正说明） |
| `分析.txt` | 贴纸上传请求原始样例笔记 |

对应可执行脚本与样本已集中到 `tools/livery/`（Python 解析/打包脚本、`shape/` 样本、贴纸示例图，用法见该目录 README）。

## docs/review/ — 审查记录

| 文件 | 说明 |
|---|---|
| `CODE_REVIEW.md` | 代码审查问题清单、日赛轮换改造记录与修复状态 |

## docs/deploy/ — 部署

| 文件 | 说明 |
|---|---|
| `LINUX.md` | Linux 服务器部署、目录说明、管理面板访问与防火墙 |

部署脚本与 systemd 单元在 `deploy/linux/`，编译产物在 `dist/`。
