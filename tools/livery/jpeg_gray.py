#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
极简单通道（灰度）JPEG 编码器 —— 只做 DC 系数，每个 8x8 块取平均值。

为什么需要它：涂装容器 pnf5ee7 的 payload2 必须是 **单通道** JPEG（游戏
sub_140F56950 以 comps=1 解码后写进 payload1 的 alpha）。Windows 的
System.Drawing 只能写出 3 通道 JPEG，所以这里补一个真正 1 通道的实现。

量化表全部填 1（与游戏自身烘焙出来的 quality≈100 一致），因此
  AC 全 0、只有 DC = round(8 * (mean - 128))
解码后每个 8x8 块严格等于输入的块均值。

用法：
    python jpeg_gray.py in.raw out.jpg <width> <height>
    in.raw = width*height 字节，逐行排列的灰度值
"""
import struct
import sys

# ---- 标准 Huffman 表（ITU T.81 附录 K，亮度 DC / AC）----
DC_BITS = [0, 1, 5, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0]
DC_VALS = list(range(12))

AC_BITS = [0, 2, 1, 3, 3, 2, 4, 3, 5, 5, 4, 4, 0, 0, 1, 0x7D]
AC_VALS = [
    0x01, 0x02, 0x03, 0x00, 0x04, 0x11, 0x05, 0x12, 0x21, 0x31, 0x41, 0x06,
    0x13, 0x51, 0x61, 0x07, 0x22, 0x71, 0x14, 0x32, 0x81, 0x91, 0xA1, 0x08,
    0x23, 0x42, 0xB1, 0xC1, 0x15, 0x52, 0xD1, 0xF0, 0x24, 0x33, 0x62, 0x72,
    0x82, 0x09, 0x0A, 0x16, 0x17, 0x18, 0x19, 0x1A, 0x25, 0x26, 0x27, 0x28,
    0x29, 0x2A, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3A, 0x43, 0x44, 0x45,
    0x46, 0x47, 0x48, 0x49, 0x4A, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59,
    0x5A, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x69, 0x6A, 0x73, 0x74, 0x75,
    0x76, 0x77, 0x78, 0x79, 0x7A, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89,
    0x8A, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9A, 0xA2, 0xA3,
    0xA4, 0xA5, 0xA6, 0xA7, 0xA8, 0xA9, 0xAA, 0xB2, 0xB3, 0xB4, 0xB5, 0xB6,
    0xB7, 0xB8, 0xB9, 0xBA, 0xC2, 0xC3, 0xC4, 0xC5, 0xC6, 0xC7, 0xC8, 0xC9,
    0xCA, 0xD2, 0xD3, 0xD4, 0xD5, 0xD6, 0xD7, 0xD8, 0xD9, 0xDA, 0xE1, 0xE2,
    0xE3, 0xE4, 0xE5, 0xE6, 0xE7, 0xE8, 0xE9, 0xEA, 0xF1, 0xF2, 0xF3, 0xF4,
    0xF5, 0xF6, 0xF7, 0xF8, 0xF9, 0xFA,
]


def build_table(bits, vals):
    code = 0
    k = 0
    table = {}
    for length in range(1, 17):
        for _ in range(bits[length - 1]):
            table[vals[k]] = (code, length)
            code += 1
            k += 1
        code <<= 1
    return table


DC_TABLE = build_table(DC_BITS, DC_VALS)
AC_TABLE = build_table(AC_BITS, AC_VALS)


class BitWriter:
    def __init__(self):
        self.buf = bytearray()
        self.acc = 0
        self.nbits = 0

    def write(self, code, length):
        for i in range(length - 1, -1, -1):
            self.acc = (self.acc << 1) | ((code >> i) & 1)
            self.nbits += 1
            if self.nbits == 8:
                self.buf.append(self.acc)
                if self.acc == 0xFF:
                    self.buf.append(0x00)   # 字节填充
                self.acc = 0
                self.nbits = 0

    def flush(self):
        while self.nbits:
            self.write(1, 1)


def category(v):
    a = abs(v)
    n = 0
    while a:
        n += 1
        a >>= 1
    return n


def dht_segment(cls, ident, bits, vals):
    payload = bytes([(cls << 4) | ident]) + bytes(bits) + bytes(vals)
    return b"\xff\xc4" + struct.pack(">H", len(payload) + 2) + payload


def encode(raw, w, h):
    """raw: bytes，长度 w*h，灰度 0..255。返回 JPEG 字节流。"""
    if len(raw) != w * h:
        raise ValueError("raw 长度 %d != %d*%d" % (len(raw), w, h))
    out = bytearray()
    out += b"\xff\xd8"
    out += b"\xff\xe0" + struct.pack(">H", 16) + b"JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"
    # 量化表：全 1（等价 quality 100）
    out += b"\xff\xdb" + struct.pack(">H", 67) + b"\x00" + bytes([1] * 64)
    # SOF0：8bit、1 分量、无子采样
    out += b"\xff\xc0" + struct.pack(">HBHHB", 11, 8, h, w, 1) + b"\x01\x11\x00"
    out += dht_segment(0, 0, DC_BITS, DC_VALS)
    out += dht_segment(1, 0, AC_BITS, AC_VALS)
    # SOS
    out += b"\xff\xda" + struct.pack(">HB", 8, 1) + b"\x01\x00\x00\x3f\x00"

    bw = BitWriter()
    prev = 0
    eob = AC_TABLE[0x00]
    bw_ = bw.write
    for by in range(0, h, 8):
        for bx in range(0, w, 8):
            # 块均值（纯 Python，按行切片求和，够快）
            total = 0
            for y in range(by, by + 8):
                base = y * w
                total += sum(raw[base + bx: base + bx + 8])
            mean = total / 64.0
            dc = int(round(8.0 * (mean - 128.0)))
            diff = dc - prev
            prev = dc
            cat = category(diff)
            code, length = DC_TABLE[cat]
            bw_(code, length)
            if cat:
                v = diff if diff >= 0 else diff + (1 << cat) - 1
                bw_(v & ((1 << cat) - 1), cat)
            bw_(eob[0], eob[1])
    bw.flush()
    out += bw.buf
    out += b"\xff\xd9"
    return bytes(out)


def decode_dc_only(jpg):
    """仅解码本模块生成的子集（baseline / 单分量 / 只有 DC + EOB）。
    用于自检：把编码结果解回来，和输入比对，确认码流合法。"""
    if jpg[:2] != b"\xff\xd8":
        raise ValueError("不是 JPEG")
    i = 2
    w = h = None
    dc_tab = ac_tab = None
    while i < len(jpg):
        if jpg[i] != 0xFF:
            raise ValueError("期望标记 @%d" % i)
        m = jpg[i + 1]
        seglen = struct.unpack_from(">H", jpg, i + 2)[0]
        seg = jpg[i + 4:i + 2 + seglen]
        if m == 0xC0:
            h = struct.unpack_from(">H", seg, 1)[0]
            w = struct.unpack_from(">H", seg, 3)[0]
        elif m == 0xC4:
            ident = seg[0] & 0x0F
            bits = list(seg[1:17])
            n = sum(bits)
            vals = list(seg[17:17 + n])
            tab = {}
            code = 0
            k = 0
            for length in range(1, 17):
                for _ in range(bits[length - 1]):
                    tab[(length, code)] = vals[k]
                    code += 1
                    k += 1
                code <<= 1
            if seg[0] >> 4 == 0:
                dc_tab = tab
            else:
                ac_tab = tab
        elif m == 0xDA:
            i = i + 2 + seglen
            break
        i += 2 + seglen
    if not (w and h and dc_tab is not None and ac_tab is not None):
        raise ValueError("头信息不全")
    # 熵编码数据
    ent = bytearray()
    while i < len(jpg) - 1:
        if jpg[i] == 0xFF and jpg[i + 1] == 0xD9:
            break
        if jpg[i] == 0xFF and jpg[i + 1] == 0x00:
            ent.append(0xFF)
            i += 2
            continue
        ent.append(jpg[i])
        i += 1
    # 位读取
    bits = []
    for byte in ent:
        for b in range(7, -1, -1):
            bits.append((byte >> b) & 1)
    pos = [0]

    def get(n):
        v = 0
        for _ in range(n):
            v = (v << 1) | bits[pos[0]]
            pos[0] += 1
        return v

    def huff(tab):
        code = 0
        for length in range(1, 17):
            code = (code << 1) | get(1)
            if (length, code) in tab:
                return tab[(length, code)]
        raise ValueError("Huffman 码非法")

    raw = bytearray(w * h)
    prev = 0
    for by in range(0, h, 8):
        for bx in range(0, w, 8):
            cat = huff(dc_tab)
            diff = 0
            if cat:
                v = get(cat)
                diff = v if v >= (1 << (cat - 1)) else v - (1 << cat) + 1
            dc = prev + diff
            prev = dc
            mean = dc / 8.0 + 128.0
            px = max(0, min(255, int(round(mean))))
            for y in range(by, by + 8):
                base = y * w
                for x in range(bx, bx + 8):
                    raw[base + x] = px
            if huff(ac_tab) != 0x00:
                raise ValueError("期望 EOB，实际不是（本模块只产生 DC 块）")
    return w, h, bytes(raw)


def selftest(w=72, h=48):
    raw = bytearray(w * h)
    for y in range(h):
        for x in range(w):
            raw[y * w + x] = (x * 3 + y * 5) % 256
    jpg = encode(bytes(raw), w, h)
    dw, dh, back = decode_dc_only(jpg)
    if (dw, dh) != (w, h):
        print("尺寸不一致")
        return False
    # 期望值：每个 8x8 块的均值
    bad = 0
    for by in range(0, h, 8):
        for bx in range(0, w, 8):
            tot = 0
            for y in range(by, min(by + 8, h)):
                for x in range(bx, min(bx + 8, w)):
                    tot += raw[y * w + x]
            exp = max(0, min(255, int(round(tot / 64.0))))
            got = back[by * w + bx]
            if abs(exp - got) > 1:
                bad += 1
    print("自检: %dx%d, %d 字节, 块数 %d, 不符 %d 个" % (
        w, h, len(jpg), ((w + 7) // 8) * ((h + 7) // 8), bad))
    return bad == 0


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "selftest":
        ok = selftest()
        print("结果:", "通过" if ok else "失败")
    else:
        src, dst, w, h = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
        data = open(src, "rb").read()
        jpg = encode(data, w, h)
        open(dst, "wb").write(jpg)
        print("写出 %s (%d 字节) %dx%d 单通道" % (dst, len(jpg), w, h))
