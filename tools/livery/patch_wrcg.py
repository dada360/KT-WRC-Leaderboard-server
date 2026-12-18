#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
WRCG.exe 补丁集（本地涂装 / 离线保存路线）

PATCH 1  让涂装编辑器默认走"本地存档"而不是"上传服务器"
    构造函数 sub_1406AB880:  0x1406AB969  mov byte ptr [rbx+0A18h], 1
    字段 editor+0xA18 决定保存走向（1=UploadLivery 在线，0=本地存档）。
    全程序只有这一处写操作，写死为 1 —— 本地分支因此是死代码。
    → 立即数改 0。

PATCH 2  让"登记到存档槽"在离线态也能跑（避开空指针）
    WrcCustomLiveryEditor::OnSaveLiveryDataSuccess (sub_1406B21C0):
        0x1406B223F  call sub_1406AD840        ; 取当前车型描述，qword_141C65DF0 为空时返回 0
        0x1406B225E  call sub_1407F8510        ; 内部 *(uint*)(a3+8) → a3 = 0+536 → 读 0x220 → AV
    sub_1407F8510 只从车型描述里取一个 dword（写进 profile+0xF508，即"当前涂装的车型 id"）。
    把这条读取改成 xor eax,eax：车型 id 记 0，其余（涂装名 / 涂装 id / 时间戳）照常写入。
        0x1407F860C   mov eax, [r14+8]   41 8B 46 08
             →         31 C0 90 90       xor eax,eax ; nop ; nop
    注意：不要用"整段 call 直接 NOP"的粗暴做法 —— 那会把涂装名/id/时间一起跳过，
    存档里就没有"当前装备的是哪套涂装"这条记录了。

用法：
    python patch_wrcg.py --exe <WRCG.exe> --check              # 只检查
    python patch_wrcg.py --exe <WRCG.exe> --out <out.exe>      # 打全部补丁
    python patch_wrcg.py --exe <WRCG.exe> --out <out.exe> --stage 1   # 只打第 1 个
    python patch_wrcg.py --exe <WRCG.exe> --out <out.exe> --revert    # 全部还原
"""
import argparse
import struct
import sys

IMAGE_BASE = 0x140000000
NOP5 = b"\x90" * 5

# name, rva, 原始字节, 补丁字节
PATCHES = [
    dict(name="P1 保存走本地存档",
         rva=0x6AB969,
         orig=bytes.fromhex("C683180A000001"),
         patch=bytes.fromhex("C683180A000000")),
    dict(name="P2 车型id读取置0(防空指针,保留名字/id/时间)",
         rva=0x7F860C,
         orig=bytes.fromhex("418B4608"),
         patch=bytes.fromhex("31C09090")),
    # P3：排除法用。让 sub_14049DBA0() 恒返回 1 → 直接跳 LABEL_7 → 因 0xA18==0 再跳 LABEL_12，
    #     整段"装备登记"被跳过（含 sub_1407F8510 / sub_140506DE0）。
    # P3（默认不打，排除法备用）：让 sub_14049DBA0() 恒返回 1，跳过整段"装备登记"。
    #     0x6B220B  E8 90 B9 DE FF → B8 01 00 00 00
    # P5：崩溃点确认。OnSaveLiveryDataFail(sub_1406B1FF0) 里
    #     0x1406B204A  mov rax, qword_141C2C310      ; 在线涂装管理器（离线态为 0）
    #     0x1406B205D  mov dword ptr [rax+0C8h], -1  ; ← 写 0xC8 → AV（退出码 0xC0000005）
    #     把这条 10 字节的写操作整体 NOP 掉。
    dict(name="P5 跳过对在线管理器+0xC8的写入",
         rva=0x6B205D,
         orig=bytes.fromhex("C780C8000000FFFFFFFF"),
         patch=bytes.fromhex("90909090909090909090")),
    # P6：OnSaveLiveryDataSuccess(sub_1406B21C0) 的收尾有三条指令：
    #     0x1406B2328  mov rcx, [rdi+918h]     ; *(editor+0x918) 离线态为 0
    #     0x1406B232F  mov rax, [rcx]          ; ← 读 [0] → AV（退出码 0xC0000005）
    #     0x1406B233C  jmp qword ptr [rax+20h]
    #     把 2328 改成跳到撤栈现场(2332)，并把最后那条 jmp 改成 ret。
    dict(name="P6a 跳过 [editor+918h] 解引用",
         rva=0x6B2328,
         orig=bytes.fromhex("488B8F18090000"),
         patch=bytes.fromhex("EB089090909090")),
    dict(name="P6b 末尾尾调用改 ret",
         rva=0x6B233C,
         orig=bytes.fromhex("48FF6020"),
         patch=bytes.fromhex("C3909090")),
    # P4 → 见下
    # P4：关键。OnSaveLiverySuccess(sub_1406B23D0) 的第一分支是
    #     if (mode==3 && qword_141C17590 != 0) → sub_140506850(idx, data, career=1)
    #     它排在 editor[0xA18] 判断之前，所以只要 mode==3 就永远走这条"在线"路，
    #     P1 根本管不到。把比较值 3 改成 0x7F（不可能的值），让分支永不命中，
    #     流程就会落到真正的本地分支（Offline_Livery / LIVERYDATA）。
    dict(name="P4 关掉在线分享分支(mode==3)",
         rva=0x6B2453,
         orig=bytes.fromhex("83780803"),
         patch=bytes.fromhex("8378087F")),
]


def pe_sections(data):
    if data[:2] != b"MZ":
        raise SystemExit("不是 PE 文件")
    e_lfanew = struct.unpack_from("<I", data, 0x3C)[0]
    if data[e_lfanew:e_lfanew + 4] != b"PE\0\0":
        raise SystemExit("PE 头异常")
    coff = e_lfanew + 4
    nsec = struct.unpack_from("<H", data, coff + 2)[0]
    opt_size = struct.unpack_from("<H", data, coff + 16)[0]
    opt = coff + 20
    magic = struct.unpack_from("<H", data, opt)[0]
    image_base = struct.unpack_from("<Q", data, opt + 24)[0] if magic == 0x20B \
        else struct.unpack_from("<I", data, opt + 28)[0]
    sec = opt + opt_size
    out = []
    for i in range(nsec):
        o = sec + i * 40
        name = data[o:o + 8].rstrip(b"\0").decode("latin1")
        vsize, vaddr, rsize, raddr = struct.unpack_from("<IIII", data, o + 8)
        out.append((name, vaddr, vsize, raddr, rsize))
    return image_base, out


def rva_to_off(sections, rva):
    for name, vaddr, vsize, raddr, rsize in sections:
        if vaddr <= rva < vaddr + max(vsize, rsize):
            delta = rva - vaddr
            if delta >= rsize:
                raise SystemExit("RVA 0x%X 在节 %s 的未初始化区" % (rva, name))
            return raddr + delta, name
    raise SystemExit("RVA 0x%X 不在任何节里" % rva)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--exe", required=True)
    ap.add_argument("--out")
    ap.add_argument("--stage", type=int, default=0, help="只处理第 N 个补丁（1 起）")
    ap.add_argument("--revert", action="store_true")
    ap.add_argument("--check", action="store_true")
    a = ap.parse_args()

    data = bytearray(open(a.exe, "rb").read())
    base, sections = pe_sections(data)
    print("文件 %s (%d 字节) ImageBase=0x%X 节数=%d" %
          (a.exe, len(data), base, len(sections)))
    if base != IMAGE_BASE:
        print("注意：ImageBase 与 IDA 分析基准不同（0x%X）" % base)

    changed = 0
    for idx, p in enumerate(PATCHES, 1):
        if a.stage and idx != a.stage:
            continue
        want = p["orig"] if a.revert else p["patch"]
        off, seg = rva_to_off(sections, p["rva"])
        cur = bytes(data[off:off + len(p["orig"])])
        state = "已是目标值" if cur == want else (
            "原始" if cur == p["orig"] else "未知")
        print("\n[%d] %s\n    RVA 0x%X -> 偏移 0x%X (节 %s)\n    当前 %s\n    目标 %s  (%s)"
              % (idx, p["name"], p["rva"], off, seg, cur.hex(" "), want.hex(" "), state))
        if cur == want:
            continue
        if cur != p["orig"] and not a.revert:
            print("    !! 字节既不是原始也不是补丁值，跳过（版本可能不符）")
            continue
        if a.check:
            print("    --check：未写入")
            continue
        data[off:off + len(want)] = want
        changed += 1

    if a.check:
        print("\n检查完毕，改动 %d 处（未写入）" % changed)
        return
    if not changed:
        print("\n无需改动")
        return
    out = a.out or (a.exe[:-4] + "_patched.exe")
    open(out, "wb").write(data)
    orig = open(a.exe, "rb").read()
    diffs = [i for i in range(len(orig)) if orig[i] != data[i]]
    print("\n已写出 %s (%d 字节)  改动 %d 处，差异字节 %d 个: %s"
          % (out, len(data), changed, len(diffs), ["0x%X" % d for d in diffs[:10]]))


if __name__ == "__main__":
    main()
