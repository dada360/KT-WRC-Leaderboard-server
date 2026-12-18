#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""极简 PNG 编解码（仅支持 8bit、非隔行；读支持灰度/RGB/RGBA，写 RGBA）。
仅依赖标准库，供贴纸工具链使用。"""
import zlib
import struct


def read_png(path):
    d = open(path, "rb").read()
    assert d[:8] == b"\x89PNG\r\n\x1a\n", "not png"
    o = 8
    idat = bytearray()
    w = h = bd = ct = None
    while o < len(d):
        ln, typ = struct.unpack(">I4s", d[o:o + 8])
        body = d[o + 8:o + 8 + ln]
        o += 12 + ln
        if typ == b"IHDR":
            w, h, bd, ct, comp, filt, inter = struct.unpack(">IIBBBBB", body)
            assert bd == 8 and inter == 0, "only 8bit non-interlaced"
        elif typ == b"IDAT":
            idat += body
        elif typ == b"IEND":
            break
    ch = {0: 1, 2: 3, 4: 2, 6: 4}[ct]
    raw = zlib.decompress(bytes(idat))
    stride = w * ch
    out = bytearray(h * stride)
    pos = 0
    prev = bytearray(stride)
    for y in range(h):
        f = raw[pos]; pos += 1
        line = bytearray(raw[pos:pos + stride]); pos += stride
        if f == 1:
            for i in range(ch, stride):
                line[i] = (line[i] + line[i - ch]) & 0xFF
        elif f == 2:
            for i in range(stride):
                line[i] = (line[i] + prev[i]) & 0xFF
        elif f == 3:
            for i in range(stride):
                a = line[i - ch] if i >= ch else 0
                line[i] = (line[i] + ((a + prev[i]) >> 1)) & 0xFF
        elif f == 4:
            for i in range(stride):
                a = line[i - ch] if i >= ch else 0
                b = prev[i]
                c = prev[i - ch] if i >= ch else 0
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                line[i] = (line[i] + pr) & 0xFF
        out[y * stride:(y + 1) * stride] = line
        prev = line
    # 统一成 RGBA
    if ch == 4:
        rgba = out
    else:
        rgba = bytearray(w * h * 4)
        for i in range(w * h):
            if ch == 1:
                v = out[i]; rgba[i * 4:i * 4 + 4] = bytes((v, v, v, 255))
            elif ch == 2:
                v = out[i * 2]; a = out[i * 2 + 1]
                rgba[i * 4:i * 4 + 4] = bytes((v, v, v, a))
            else:
                rgba[i * 4:i * 4 + 3] = out[i * 3:i * 3 + 3]
                rgba[i * 4 + 3] = 255
    return w, h, rgba


def write_png(path, w, h, rgba):
    stride = w * 4
    raw = bytearray()
    for y in range(h):
        raw.append(0)
        raw += rgba[y * stride:(y + 1) * stride]

    def chunk(typ, body):
        return (struct.pack(">I", len(body)) + typ + body
                + struct.pack(">I", zlib.crc32(typ + body) & 0xFFFFFFFF))

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)
    data = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
            + chunk(b"IDAT", zlib.compress(bytes(raw), 9)) + chunk(b"IEND", b""))
    open(path, "wb").write(data)


def resize_rgba(w, h, px, nw, nh):
    """最近邻缩放（够用）。"""
    out = bytearray(nw * nh * 4)
    for y in range(nh):
        sy = min(h - 1, y * h // nh)
        for x in range(nw):
            sx = min(w - 1, x * w // nw)
            si = (sy * w + sx) * 4
            di = (y * nw + x) * 4
            out[di:di + 4] = px[si:si + 4]
    return out
