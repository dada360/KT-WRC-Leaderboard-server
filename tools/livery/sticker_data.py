#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
WRC Generations 贴纸 data blob 解析 / 生成工具
格式来源：WRCG.exe 反编译（sub_1411452E0 / sub_141145960 / sub_141145F60），
         并用 sticker_1 / sticker_2 实测样本校验。

结构（ver=3）：
    struct Blob {
        string name;            // 贴纸名
        string uid;             // "0x..........." 16 位十六进制
        u32    count;           // 条目数（>=1，实测可为 2）
        Item   items[count];
        string creation_date;   // "YYYY-MM-DDTHH:MM:SSZ"
        string edition_date;
        u8     reserved[];      // 预留区，客户端不读；见 RESERVED_PER_ITEM
    };
    struct Item {
        string shape;   // 形状名，如 "WRC11_SMILEY_026"
        string color;   // 色板名，如 "Framboise_1" / "Blanc"
        f32    rgba[4]; // 染色，乘到形状的白色蒙版上
        f32    pos[2];  // 位置（x 右为正，y 下为正，单位≈贴纸画布半宽）
        f32    scale[2];// 缩放
        f32    uv[2];   // UV 偏移
        u32    flags;
        u8     flag2;   // 翻转等
    };

关键常量：
    ITEM_FIXED = 53            # 一条目除两个字符串外的固定字节数
    RESERVED_PER_ITEM = 109    # 客户端算长度时每个条目固定按 109 字节预留
    dates = 24 * 2 = 48
    total = 12 + len(name) + len(uid) + 109*count + 48
"""
import struct
import sys

ITEM_FIXED = 53
RESERVED_PER_ITEM = 109
DATES_BYTES = 48


def read_str(b, o):
    n = struct.unpack_from("<I", b, o)[0]
    o += 4
    return b[o:o + n].decode("utf-8", "replace"), o + n


def write_str(s):
    raw = s.encode("utf-8")
    return struct.pack("<I", len(raw)) + raw


def parse(b):
    o = 0
    name, o = read_str(b, o)
    uid, o = read_str(b, o)
    count = struct.unpack_from("<I", b, o)[0]
    o += 4
    items = []
    for _ in range(count):
        shape, o = read_str(b, o)
        color, o = read_str(b, o)
        rgba = struct.unpack_from("<4f", b, o); o += 16
        pos = struct.unpack_from("<2f", b, o); o += 8
        scale = struct.unpack_from("<2f", b, o); o += 8
        uv = struct.unpack_from("<2f", b, o); o += 8
        flags = struct.unpack_from("<I", b, o)[0]; o += 4
        flag2 = b[o]; o += 1
        items.append(dict(shape=shape, color=color, rgba=rgba, pos=pos,
                          scale=scale, uv=uv, flags=flags, flag2=flag2))
    cdate, o = read_str(b, o)
    edate, o = read_str(b, o)
    body_end = o
    reserved = b[o:]
    return dict(name=name, uid=uid, count=count, items=items,
                creation_date=cdate, edition_date=edate,
                body_end=body_end, reserved=reserved)


def expect_size(d):
    return (12 + len(d["name"].encode()) + len(d["uid"].encode())
            + RESERVED_PER_ITEM * d["count"] + DATES_BYTES)


def build(d):
    out = bytearray()
    out += write_str(d["name"])
    out += write_str(d["uid"])
    out += struct.pack("<I", len(d["items"]))
    for it in d["items"]:
        out += write_str(it["shape"])
        out += write_str(it["color"])
        out += struct.pack("<4f", *it["rgba"])
        out += struct.pack("<2f", *it["pos"])
        out += struct.pack("<2f", *it["scale"])
        out += struct.pack("<2f", *it["uv"])
        out += struct.pack("<I", it["flags"])
        out += bytes([it["flag2"]])
    out += write_str(d["creation_date"])
    out += write_str(d["edition_date"])
    # 补齐到客户端期望的长度（预留区内容客户端不读，填 0）
    total = expect_size(d)
    if len(out) > total:
        raise ValueError("body %d > expected %d（形状/色板名太长？）" % (len(out), total))
    out += b"\x00" * (total - len(out))
    return bytes(out)


def dump(path):
    b = open(path, "rb").read()
    d = parse(b)
    print("文件: %s  (%d 字节, 结构体有效长度 %d, 预留 %d)" %
          (path, len(b), d["body_end"], len(d["reserved"])))
    print("  期望长度 %d / 实际 %d  %s" %
          (expect_size(d), len(b), "OK" if expect_size(d) == len(b) else "不一致"))
    print("  name = %r" % d["name"])
    print("  uid  = %r" % d["uid"])
    print("  itemCount = %d" % d["count"])
    for i, it in enumerate(d["items"]):
        print("  --- item[%d]" % i)
        print("      shape = %-20r color = %r" % (it["shape"], it["color"]))
        print("      rgba  = (%.4f, %.4f, %.4f, %.4f)" % it["rgba"])
        print("      pos   = (%.4f, %.4f)   scale = (%.4f, %.4f)   uv = (%.4f, %.4f)"
              % (it["pos"] + it["scale"] + it["uv"]))
        print("      flags = %d  flag2 = %d" % (it["flags"], it["flag2"]))
    print("  creation = %s" % d["creation_date"])
    print("  edition  = %s" % d["edition_date"])
    print("  reserved head = %s" % d["reserved"][:24].hex(" "))
    return d


def roundtrip(path):
    b = open(path, "rb").read()
    d = parse(b)
    out = build(d)
    same_body = out[:d["body_end"]] == b[:d["body_end"]]
    print("%s: 重新生成 %d 字节, 结构体部分%s一致, 预留区%s" %
          (path, len(out),
           "完全" if same_body else "不",
           "已清零" if out[d["body_end"]:] != b[d["body_end"]:] else "原样保留"))
    return same_body


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "parse"
    for p in sys.argv[2:]:
        if cmd == "parse":
            dump(p)
        elif cmd == "roundtrip":
            roundtrip(p)
        print()
