#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
WRC Generations 涂装自定义贴图容器（"pnf5ee7"）解析 / 生成工具

格式来源：WRCG.exe 反编译
    sub_1406B3540  ← 写入（UploadLivery / UploadAllLiveryData 调用）
    sub_1406ADAE0  ← 解析（下载后加载为 MeshPainterTextureCustom 资源）
    sub_140F56950  ← 两张 JPEG 合成为 RGBA 纹理（第 2 张灰度图写进 alpha）
并用 shape/texture.bin 真实样本逐字节校验（见 verify 命令）。

容器结构（version = 4）：

    struct Container {
        char   magic[8];        // "pnf5ee7\0"
        u32    version;         // 4
        u8     md5_image[16];   // MD5(payload1)
        u8     md5_mask[16];    // MD5(payload2)
        u32    count;           // 描述符数量，实测 2
        struct Desc {           // 每条 24 字节的内存结构，序列化为变长
            u32    id;          // 实测 4
            string name_a;      // u32 len + bytes（无 NUL），实测 "Magenta_3"
            string name_b;      // 同上
        } descs[count];
        u32    size1;           // payload1 字节数
        u8     payload1[size1]; // JPEG 4096x4096 RGB(A) —— 涂装贴花层（底色为黑）
        u32    size2;           // payload2 字节数
        u8     payload2[size2]; // JPEG 4096x4096 单通道 —— 同尺寸遮罩，写进 alpha
        char   magic_tail[8];   // 再次写入 "pnf5ee7\0"
    };

要点：
  * 两个 MD5 都是对 **原始 JPEG 字节** 求的，改动 JPEG 必须重算，否则
    sub_1406ADAE0 返回 1（加载失败）。
  * payload1 必须是 JPEG（sub_140F60BC0 解码），不是 PNG/DDS。
  * payload1 会被逐行上下翻转（dword_141D42478 控制），所以是"纹理空间"数据，
    与车身 UV 一一对应：想在车上画出正确形状，必须按车身 UV 排版。
  * payload2 的灰度值直接写进 payload1 的 alpha 通道（每 4 字节取 1 个）。

用法：
    python livery_tex.py info    shape/texture.bin
    python livery_tex.py extract shape/texture.bin out_dir
    python livery_tex.py verify  shape/texture.bin
    python livery_tex.py pack    color.jpg mask.jpg out.bin [--template shape/texture.bin]
"""
import hashlib
import os
import struct
import sys

MAGIC = b"pnf5ee7\x00"
VERSION = 4


def read_str(b, o):
    n = struct.unpack_from("<I", b, o)[0]
    o += 4
    return b[o:o + n].decode("utf-8", "replace"), o + n


def write_str(s):
    raw = s.encode("utf-8")
    return struct.pack("<I", len(raw)) + raw


def parse(b):
    if b[:8] != MAGIC:
        raise ValueError("magic 不匹配: %r" % b[:8])
    ver = struct.unpack_from("<I", b, 8)[0]
    if ver != VERSION:
        raise ValueError("版本 %d 不是 4" % ver)
    md5_image = b[12:28]
    md5_mask = b[28:44]
    count = struct.unpack_from("<I", b, 44)[0]
    o = 48
    descs = []
    for _ in range(count):
        did = struct.unpack_from("<I", b, o)[0]
        o += 4
        a, o = read_str(b, o)
        c, o = read_str(b, o)
        descs.append(dict(id=did, a=a, b=c))
    size1 = struct.unpack_from("<I", b, o)[0]
    o += 4
    payload1 = b[o:o + size1]
    o += size1
    size2 = struct.unpack_from("<I", b, o)[0]
    o += 4
    payload2 = b[o:o + size2]
    o += size2
    tail = b[o:]
    return dict(version=ver, md5_image=md5_image, md5_mask=md5_mask,
                descs=descs, payload1=payload1, payload2=payload2,
                tail=tail, header_size=48 + sum(
                    8 + len(d["a"].encode()) + len(d["b"].encode()) for d in descs))


def build(d, recompute_md5=True):
    """按容器规范重新拼装；默认重算两个 MD5。"""
    p1, p2 = d["payload1"], d["payload2"]
    md5_image = hashlib.md5(p1).digest() if recompute_md5 else d["md5_image"]
    md5_mask = hashlib.md5(p2).digest() if recompute_md5 else d["md5_mask"]
    descs = d["descs"]
    out = bytearray()
    out += MAGIC
    out += struct.pack("<I", VERSION)
    out += md5_image
    out += md5_mask
    out += struct.pack("<I", len(descs))
    for dsc in descs:
        out += struct.pack("<I", dsc["id"])
        out += write_str(dsc["a"])
        out += write_str(dsc["b"])
    out += struct.pack("<I", len(p1))
    out += p1
    out += struct.pack("<I", len(p2))
    out += p2
    out += MAGIC
    return bytes(out)


def jpeg_info(b):
    """只读头：尺寸 + 分量数 + 采样 + 量化表首值（判断 quality/子采样）。"""
    if b[:2] != b"\xff\xd8":
        return None
    i = 2
    info = dict(size=len(b))
    while i < len(b) - 4:
        if b[i] != 0xFF:
            i += 1
            continue
        m = b[i + 1]
        if m in (0xC0, 0xC1, 0xC2):
            h = (b[i + 5] << 8) | b[i + 6]
            w = (b[i + 7] << 8) | b[i + 8]
            nc = b[i + 9]
            samp = [b[i + 11 + c * 3] for c in range(nc)]
            info.update(w=w, h=h, comps=nc, sampling=samp,
                        progressive=(m == 0xC2))
            return info
        if m == 0xDA:
            break
        i += 2 + ((b[i + 2] << 8) | b[i + 3])
    return info


def cmd_info(path):
    b = open(path, "rb").read()
    d = parse(b)
    print("文件: %s  (%d 字节)" % (path, len(b)))
    print("  版本 %d  描述符 %d 条" % (d["version"], len(d["descs"])))
    for i, dsc in enumerate(d["descs"]):
        print("    [%d] id=%d  a=%r  b=%r" % (i, dsc["id"], dsc["a"], dsc["b"]))
    for tag, p, md5 in (("payload1(色)", d["payload1"], d["md5_image"]),
                        ("payload2(罩)", d["payload2"], d["md5_mask"])):
        info = jpeg_info(p)
        ok = hashlib.md5(p).digest() == md5
        print("  %s %d 字节  md5=%s  %s" % (tag, len(p), "OK" if ok else "MISMATCH",
                                            "JPEG" if info else "非JPEG"))
        if info:
            print("      %dx%d  comps=%d  sampling=%s  progressive=%s" % (
                info["w"], info["h"], info["comps"],
                [hex(s) for s in info["sampling"]], info["progressive"]))
    print("  尾部 %d 字节: %s" % (len(d["tail"]), d["tail"][:8]))


def cmd_extract(path, out_dir):
    b = open(path, "rb").read()
    d = parse(b)
    os.makedirs(out_dir, exist_ok=True)
    p1 = os.path.join(out_dir, "payload1_color.jpg")
    p2 = os.path.join(out_dir, "payload2_mask.jpg")
    open(p1, "wb").write(d["payload1"])
    open(p2, "wb").write(d["payload2"])
    print("已导出:\n  %s\n  %s" % (p1, p2))


def cmd_verify(path):
    b = open(path, "rb").read()
    d = parse(b)
    out = build(d)
    same = out == b
    print("%s: 重新生成 %d 字节, 与原始%s一致" % (path, len(out), "完全" if same else "不"))
    if not same:
        for i in range(min(len(out), len(b))):
            if out[i] != b[i]:
                print("  首个差异 @0x%x: 原 %02x / 新 %02x" % (i, b[i], out[i]))
                break
    print("  校验1 %s / 校验2 %s" % (
        hashlib.md5(d["payload1"]).digest() == d["md5_image"],
        hashlib.md5(d["payload2"]).digest() == d["md5_mask"]))
    return same


def cmd_pack(color, mask, out, template=None):
    p1 = open(color, "rb").read()
    p2 = open(mask, "rb").read()
    i1, i2 = jpeg_info(p1), jpeg_info(p2)
    if not i1 or not i2:
        raise SystemExit("payload 必须是 JPEG（游戏用 sub_140F60BC0 解码）")
    if (i1["w"], i1["h"]) != (i2["w"], i2["h"]):
        raise SystemExit("两张图尺寸必须一致：%dx%d vs %dx%d" % (
            i1["w"], i1["h"], i2["w"], i2["h"]))
    if i2["comps"] != 1:
        print("警告: 遮罩不是单通道（comps=%d），游戏按 1 通道解码，可能错位" % i2["comps"])
    descs = [dict(id=4, a="Magenta_3", b="Magenta_3"),
             dict(id=4, a="Magenta_3", b="Magenta_3")]
    if template:
        td = parse(open(template, "rb").read())
        descs = td["descs"]
    out_bytes = build(dict(payload1=p1, payload2=p2, descs=descs))
    open(out, "wb").write(out_bytes)
    print("已写出 %s  (%d 字节)  色 %dx%d / 罩 %dx%d" % (
        out, len(out_bytes), i1["w"], i1["h"], i2["w"], i2["h"]))
    print("  md5_1=%s  md5_2=%s" % (
        hashlib.md5(p1).hexdigest(), hashlib.md5(p2).hexdigest()))


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "info"
    args = sys.argv[2:]
    if cmd == "info":
        cmd_info(args[0])
    elif cmd == "extract":
        cmd_extract(args[0], args[1])
    elif cmd == "verify":
        for p in args:
            cmd_verify(p)
    elif cmd == "pack":
        tpl = None
        if "--template" in args:
            tpl = args[args.index("--template") + 1]
            args = args[:args.index("--template")]
        cmd_pack(args[0], args[1], args[2], tpl)
    else:
        print(__doc__)
