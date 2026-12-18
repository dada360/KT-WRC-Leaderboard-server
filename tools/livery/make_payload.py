#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""把 data.bin + 一张 PNG 打包成 /stickers/upload 的完整请求体 JSON。

用法:
    python make_payload.py <data.bin> <thumbnail.png> [name] [out.json]
不传 name 时用 data 里自带的名字。
"""
import sys
import os
import json
import base64

import sticker_data as sd


def build_payload(data_path, png_path, name=None):
    blob = open(data_path, "rb").read()
    d = sd.parse(blob)
    thumb = base64.b64encode(open(png_path, "rb").read()).decode()
    return {
        "version": "v1",
        "flags": 0,
        "thumbnail": thumb,
        "data": base64.b64encode(blob).decode(),
        "id": -1,
        "string_id": "",
        "name": name or d["name"],
        "sticker_dlc": False,
        "catalog_version": 2,
        "game_version": "1.5.26.0",
        "token": "<填你的登录 token>",
        "localisation": "CH_S",
    }


if __name__ == "__main__":
    dp, pp = sys.argv[1], sys.argv[2]
    name = sys.argv[3] if len(sys.argv) > 3 else None
    out = sys.argv[4] if len(sys.argv) > 4 else os.path.splitext(dp)[0] + "_upload.json"
    p = build_payload(dp, pp, name)
    with open(out, "w", encoding="utf-8") as f:
        json.dump(p, f, ensure_ascii=False, indent=2)
    print("写出 %s" % out)
    print("  name      = %r" % p["name"])
    print("  data      = %d 字符（%d 字节原始）" % (len(p["data"]), len(open(dp, "rb").read())))
    print("  thumbnail = %d 字符（%d 字节 png）" % (len(p["thumbnail"]), os.path.getsize(pp)))
    print("  id=-1, string_id=\"\", sticker_dlc=false")
