#!/usr/bin/env python3
"""桌面壳跨平台构建约束与桩函数对称性静态门禁。

检查范围：src/core/cmd/desktop/*.go
目的：
  Windows 本地编译/测试只编译 `*_windows.go`，忽略 `*_other.go`（`//go:build !windows`）。
  若共享入口（如 `main.go`）直接调用了仅在 `*_windows.go` 中定义的函数/变量/常量/类型，
  Windows 本地会正常编译通过，但 Linux/macOS 交叉编译或 CI `vet-linux-shell` 会立即报错。

  本脚本在 <0.05s 内静态核对：
  1. 共享文件（无 `_windows.go` / `_other.go` 后缀且无 `//go:build` 平台约束）引用的所有
     包内符号，若存在于 `windows` 集合中，则必须同时存在于 `other`（非 Windows）集合中；
  2. 反之亦然（若存在于 `other` 集合中，也必须存在于 `windows` 集合中）。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DESKTOP_DIR = ROOT / "src" / "core" / "cmd" / "desktop"


def strip_comments_and_strings(src: str) -> str:
    """将 Go 注释与字符串/字符字面量替换为空白（保留换行以维持行号）。"""
    out: list[str] = []
    i = 0
    n = len(src)
    while i < n:
        ch = src[i]
        # 行注释 //
        if ch == "/" and i + 1 < n and src[i + 1] == "/":
            while i < n and src[i] != "\n":
                i += 1
            continue
        # 块注释 /* ... */
        if ch == "/" and i + 1 < n and src[i + 1] == "*":
            i += 2
            while i < n:
                if src[i] == "*" and i + 1 < n and src[i + 1] == "/":
                    i += 2
                    break
                if src[i] == "\n":
                    out.append("\n")
                i += 1
            continue
        # 原始字符串 `...`
        if ch == "`":
            i += 1
            while i < n and src[i] != "`":
                if src[i] == "\n":
                    out.append("\n")
                i += 1
            i += 1
            out.append(" ")
            continue
        # 双引号字符串 "..." 或字符 '...'
        if ch in ('"', "'"):
            quote = ch
            i += 1
            while i < n:
                if src[i] == "\\" and i + 1 < n:
                    i += 2
                    continue
                if src[i] == quote:
                    i += 1
                    break
                if src[i] == "\n":
                    out.append("\n")
                i += 1
            out.append(" ")
            continue
        out.append(ch)
        i += 1
    return "".join(out)


def classify_file(path: Path, raw_text: str) -> str:
    """返回 'windows' | 'other' | 'shared'。"""
    name = path.name
    head_lines = []
    for line in raw_text.splitlines()[:15]:
        s = line.strip()
        if s.startswith("package "):
            break
        if s.startswith("//go:build"):
            head_lines.append(s)
    build_expr = " ".join(head_lines)

    if "!windows" in build_expr or name.endswith("_other.go"):
        return "other"
    if "windows" in build_expr or name.endswith("_windows.go"):
        return "windows"
    return "shared"


def extract_top_level_decls(clean_src: str) -> set[str]:
    """提取 Go 文件顶层（大括号深度 0）声明的 func/var/const/type 名称。"""
    decls: set[str] = set()
    depth = 0
    in_block_kind = ""  # 'var' | 'const' | 'type' | ''
    block_depth = 0

    for line in clean_src.splitlines():
        s = line.strip()
        if not s:
            continue

        if depth == 0:
            # 顶层函数（排除带 receiver 的方法 `func (r *T) Name(`）
            m_func = re.match(r"^func\s+([A-Za-z_][A-Za-z0-9_]*)\s*[\[(]", s)
            if m_func and m_func.group(1) != "_":
                decls.add(m_func.group(1))
            # 顶层单行 var / const / type
            m_single = re.match(r"^(?:var|const|type)\s+([A-Za-z_][A-Za-z0-9_]*)\b", s)
            if m_single and not re.match(r"^(?:var|const|type)\s*\(", s) and m_single.group(1) != "_":
                decls.add(m_single.group(1))
            # 顶层分组 var ( / const ( / type (
            m_grp = re.match(r"^(var|const|type)\s*\(", s)
            if m_grp:
                in_block_kind = m_grp.group(1)
                block_depth = 0
        elif in_block_kind and depth == block_depth + 1:
            # 分组块首层声明
            if not s.startswith(")"):
                head = s.split("=", 1)[0].strip()
                # 去掉类型标注，拆分多变量名 `a, b int`
                m_names = re.match(r"^([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)", head)
                if m_names:
                    for part in m_names.group(1).split(","):
                        nm = part.strip()
                        if nm and nm != "_":
                            decls.add(nm)

        for ch in line:
            if ch == "{":
                depth += 1
            elif ch == "}":
                depth = max(0, depth - 1)
            elif ch == "(" and in_block_kind:
                block_depth += 1
            elif ch == ")" and in_block_kind:
                block_depth -= 1
                if block_depth <= 0:
                    in_block_kind = ""
                    block_depth = 0

    return decls


def main() -> int:
    if not DESKTOP_DIR.is_dir():
        print(f"ERROR: 未找到目录 {DESKTOP_DIR}", file=sys.stderr)
        return 2

    buckets: dict[str, list[tuple[Path, str]]] = {
        "windows": [],
        "other": [],
        "shared": [],
    }
    for p in sorted(DESKTOP_DIR.glob("*.go")):
        if p.name.endswith("_test.go"):
            continue
        raw = p.read_text(encoding="utf-8", errors="replace")
        kind = classify_file(p, raw)
        buckets[kind].append((p, strip_comments_and_strings(raw)))

    win_syms: set[str] = set()
    other_syms: set[str] = set()
    shared_syms: set[str] = set()

    for _, clean in buckets["windows"]:
        win_syms.update(extract_top_level_decls(clean))
    for _, clean in buckets["other"]:
        other_syms.update(extract_top_level_decls(clean))
    for _, clean in buckets["shared"]:
        shared_syms.update(extract_top_level_decls(clean))

    errors: list[str] = []
    for p, clean in buckets["shared"]:
        rel = p.relative_to(ROOT).as_posix()
        for lineno, line in enumerate(clean.splitlines(), start=1):
            for m in re.finditer(r"(?<!\.)\b([A-Za-z_][A-Za-z0-9_]*)\b", line):
                sym = m.group(1)
                if sym == "_" or sym in shared_syms:
                    continue
                if sym in win_syms and sym not in other_syms:
                    errors.append(
                        f"{rel}:{lineno}: 引用了仅在 *_windows.go 定义的符号 `{sym}`，但 *_other.go 缺少非 Windows 桩实现"
                    )
                elif sym in other_syms and sym not in win_syms:
                    errors.append(
                        f"{rel}:{lineno}: 引用了仅在 *_other.go 定义的符号 `{sym}`，但 *_windows.go 缺少对应实现"
                    )

    # 去重保持顺序
    seen: set[str] = set()
    unique_errors = []
    for e in errors:
        if e not in seen:
            seen.add(e)
            unique_errors.append(e)

    if unique_errors:
        print(f"FAIL check-desktop-crossplatform — 发现 {len(unique_errors)} 处跨平台桌面壳符号不对称：\n", file=sys.stderr)
        for e in unique_errors:
            print(f"  - {e}", file=sys.stderr)
        print(
            "\n请将平台专有调用收敛进 *_windows.go 并在 *_other.go 补齐空桩（避免破坏 Linux/macOS 交叉检查）。",
            file=sys.stderr,
        )
        return 1

    print(
        f"OK check-desktop-crossplatform — shared={len(buckets['shared'])} 文件，"
        f"windows 符号={len(win_syms)}，other 桩符号={len(other_syms)}，无缺失桩"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
