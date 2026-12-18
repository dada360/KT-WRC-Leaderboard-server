#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
把任意一张 JPEG 打成 WRCG 涂装贴图容器（可直接作为 download_path_texture /
上传请求里的 encoded_data_livery）。

    python make_livery_tex.py --color my.jpg --out my_texture.bin
    python make_livery_tex.py --color my.jpg --mask my_mask.png --out my_texture.bin
    python make_livery_tex.py --color my.jpg --mask white --out my_texture.bin
    python make_livery_tex.py --color my.jpg --template shape/texture.bin --out t.bin

参数说明
    --color     彩色层（payload1）。必须是 baseline JPEG，尺寸建议与模板一致（4096x4096）。
    --mask      遮罩层（payload2），决定 alpha：
                  white      → 整张全白（贴图 100% 可见，做验证最省事）
                  x.png      → 读 PNG 的 alpha/亮度，自动编码成单通道 JPEG
                  x.jpg      → 直接使用（必须是单通道灰度 JPEG）
    --template  沿用模板容器的描述符（id / 两个名字），默认用内置的 2x(id=4,"Magenta_3")
    --out       输出文件
"""
import argparse
import os
import sys

import jpeg_gray
import livery_tex


def solid_mask(w, h, value=255):
    raw = bytes([value]) * (w * h)
    return jpeg_gray.encode(raw, w, h)


def mask_from_png(path, w, h):
    """从 PNG 取亮度/alpha，缩放到目标尺寸后编码成单通道 JPEG。
    PNG 解码走本地 pngcodec（纯 Python，只支持常见 8bit 真彩/带 alpha）。"""
    import pngcodec
    pw, ph, px = pngcodec.read_png(path)
    raw = bytearray(w * h)
    for y in range(h):
        sy = min(ph - 1, y * ph // h)
        row = sy * pw * 4
        for x in range(w):
            sx = min(pw - 1, x * pw // w)
            i = row + sx * 4
            a = px[i + 3]
            lum = (px[i] * 299 + px[i + 1] * 587 + px[i + 2] * 114) // 1000
            # 有 alpha 就用 alpha，全不透明就用亮度
            raw[y * w + x] = a if a < 250 else lum
    return jpeg_gray.encode(bytes(raw), w, h)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--color", required=True)
    ap.add_argument("--mask", default="white")
    ap.add_argument("--template", default="shape/texture.bin")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()

    color = open(a.color, "rb").read()
    info = livery_tex.jpeg_info(color)
    if not info or "w" not in info:
        sys.exit("--color 不是 JPEG（game 用 JPEG 解码器，PNG/DDS 不行）")
    if info.get("progressive"):
        sys.exit("--color 是渐进式 JPEG，请另存为 baseline（标准/优化均可）")
    w, h = info["w"], info["h"]
    print("彩色层: %dx%d comps=%d sampling=%s  %d 字节" %
          (w, h, info["comps"], [hex(s) for s in info["sampling"]], len(color)))

    if a.mask == "white":
        mask = solid_mask(w, h, 255)
        print("遮罩层: 纯白 %dx%d (%d 字节)" % (w, h, len(mask)))
    elif a.mask.lower().endswith(".png"):
        mask = mask_from_png(a.mask, w, h)
        print("遮罩层: 由 %s 生成 %dx%d (%d 字节)" % (a.mask, w, h, len(mask)))
    else:
        mask = open(a.mask, "rb").read()
        mi = livery_tex.jpeg_info(mask)
        if not mi or "w" not in mi:
            sys.exit("--mask 必须是 PNG 或 JPEG")
        if (mi["w"], mi["h"]) != (w, h):
            sys.exit("遮罩尺寸 %dx%d 与彩色层 %dx%d 不一致" % (mi["w"], mi["h"], w, h))
        print("遮罩层: %s %dx%d comps=%d (%d 字节)" %
              (a.mask, mi["w"], mi["h"], mi["comps"], len(mask)))

    descs = [dict(id=4, a="Magenta_3", b="Magenta_3"),
             dict(id=4, a="Magenta_3", b="Magenta_3")]
    if a.template and os.path.exists(a.template):
        descs = livery_tex.parse(open(a.template, "rb").read())["descs"]
        print("描述符: 取自模板 %s（%d 条）" % (a.template, len(descs)))

    out = livery_tex.build(dict(payload1=color, payload2=mask, descs=descs))
    open(a.out, "wb").write(out)
    print("已写出 %s (%d 字节)" % (a.out, len(out)))
    livery_tex.cmd_info(a.out)


if __name__ == "__main__":
    main()
