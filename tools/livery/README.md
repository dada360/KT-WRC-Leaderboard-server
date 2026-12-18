# 涂装 / 贴纸工具链

WRC Generations（WRCG）涂装与贴纸格式的 Python 解析/打包脚本与样本，格式均来自 `WRCG.exe` 逆向与真实样本校验。
详细格式与接口说明见 `docs/livery/`。

## 脚本

| 文件 | 用途 |
|---|---|
| `livery_tex.py` | 涂装贴图容器 `pnf5ee7` 的解析与生成（`verify` 可用 `shape/texture.bin` 逐字节校验） |
| `make_livery_tex.py` | 把任意 JPEG（+ 可选灰度 mask）打成涂装贴图容器，可直接作为 `download_path_texture` / 上传请求的 `encoded_data_livery` |
| `jpeg_gray.py` | 极简单通道灰度 JPEG 编码器（容器 payload2 必须是单通道 JPEG） |
| `sticker_data.py` | 贴纸 `data` blob（ver=3）解析与生成 |
| `pngcodec.py` | 极简 PNG 编解码（仅标准库） |
| `make_payload.py` | 把 `data.bin` + 缩略图 PNG 打包成 `/stickers/upload` 的完整请求体 JSON |
| `patch_wrcg.py` | `WRCG.exe` 本地涂装/离线保存路线补丁集 |

## 样本

- `shape/`：`data.bin`、`texture.bin`、`texture_color.jpg`、`texture_mask.jpg`、`thumbnail.png`
- `ANIMAL_036.png`、`WRC11_SMILEY_026.png`：贴纸示例图

## 用法示例

```bash
cd tools/livery
python livery_tex.py --help
python make_livery_tex.py --color my.jpg --mask white --out my_texture.bin
python make_payload.py shape/data.bin shape/thumbnail.png "贴纸名称" payload.json
```
