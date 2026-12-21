#!/usr/bin/env python3
"""qing WebView2 前端唯一真源（SSOT）棘轮式静态检查门禁。

用法：
  python tools/ui_ssot_check.py                 # 对比 tools/ui_ssot_baseline.json，任何指标超基线返回非零码
  python tools/ui_ssot_check.py --detail <key>  # 打印指定指标的精确 file:line 命中明细
  python tools/ui_ssot_check.py --ratchet       # 仅向下刷新基线（只降不升，锁定重构成果）
  python tools/ui_ssot_check.py --reset-baseline # 重建当前基线文件（初始化用）
  python tools/ui_ssot_check.py --json          # 输出 JSON 结果

豁免约定：
  行内包含 `ssot-allow:` 注释（如 `/* ssot-allow: 原因 */` 或 `// ssot-allow: 原因`）的行自动跳过。
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from collections import defaultdict
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

REPO_ROOT = Path(__file__).resolve().parent.parent
UISRV_DIR = REPO_ROOT / "src" / "core" / "internal" / "uisrv"
BASELINE_PATH = Path(__file__).resolve().parent / "ui_ssot_baseline.json"

CSS_COLOR_SKIP = {
    "web/css/tokens.css",
    "web/css/codethemes.css",
}

CSS_BTN_SSOT_SKIP = {
    "web/css/qbtn.css",
    "web/css/tokens.css",
}

ALLOW_MARKER = "ssot-allow:"


def norm_rel(p: Path) -> str:
    return p.relative_to(UISRV_DIR).as_posix()


def list_css_files() -> list[Path]:
    files = []
    for name in ("style.css", "detail.css", "rest.css"):
        p = UISRV_DIR / name
        if p.exists():
            files.append(p)
    web_css = UISRV_DIR / "web" / "css"
    if web_css.is_dir():
        files.extend(sorted(web_css.glob("*.css")))
    return files


def list_js_files() -> list[Path]:
    files = []
    for name in ("detail.js", "rest.js"):
        p = UISRV_DIR / name
        if p.exists():
            files.append(p)
    web_js = UISRV_DIR / "web" / "js"
    if web_js.is_dir():
        files.extend(sorted(web_js.glob("*.js")))
    return files


def read_lines(p: Path) -> list[str]:
    return p.read_text(encoding="utf-8", errors="replace").splitlines()


def strip_css_comments(lines: list[str]) -> list[str]:
    """逐行剥离 /* ... */ 块注释，保留原行号一一对应。"""
    out: list[str] = []
    in_comment = False
    for line in lines:
        parts: list[str] = []
        idx = 0
        n = len(line)
        while idx < n:
            if in_comment:
                end = line.find("*/", idx)
                if end == -1:
                    idx = n
                else:
                    in_comment = False
                    idx = end + 2
            else:
                start = line.find("/*", idx)
                if start == -1:
                    parts.append(line[idx:])
                    idx = n
                else:
                    parts.append(line[idx:start])
                    in_comment = True
                    idx = start + 2
        out.append("".join(parts))
    return out


def split_top_level_selectors(sel: str) -> list[str]:
    """按顶层逗号拆分选择器，忽略 :is(...) / :not(...) / :has(...) 括号内的逗号。"""
    parts: list[str] = []
    buf: list[str] = []
    depth = 0
    for ch in sel:
        if ch == "(":
            depth += 1
            buf.append(ch)
        elif ch == ")":
            depth = max(0, depth - 1)
            buf.append(ch)
        elif ch == "," and depth == 0:
            parts.append("".join(buf))
            buf = []
        else:
            buf.append(ch)
    if buf:
        parts.append("".join(buf))
    return parts


def scan_all() -> tuple[dict[str, int], dict[str, list[str]]]:
    details: dict[str, list[str]] = defaultdict(list)

    css_files = list_css_files()
    js_files = list_js_files()

    # 预收集全站已定义 CSS 自定义属性（CSS 声明 + JS setProperty 动态写入）
    re_var_def = re.compile(r"(--[a-zA-Z0-9_-]+)\s*:")
    re_var_use = re.compile(r"var\(\s*(--[a-zA-Z0-9_-]+)")
    re_btn_bg_use = re.compile(r"var\(\s*--btn-(?:bg|pri-bg|glass-bg)(?:-[a-z-]+)?\b")
    re_js_setprop = re.compile(r"""setProperty\(\s*['"](--[a-zA-Z0-9_-]+)['"]""")
    defined_vars: set[str] = set()
    css_cache: list[tuple[str, list[str], list[str]]] = []
    for p in css_files:
        rel = norm_rel(p)
        raw_lines = read_lines(p)
        code_lines = strip_css_comments(raw_lines)
        css_cache.append((rel, raw_lines, code_lines))
        for code in code_lines:
            defined_vars.update(re_var_def.findall(code))
    for p in js_files:
        defined_vars.update(re_js_setprop.findall(p.read_text(encoding="utf-8", errors="replace")))

    # 1. CSS checks
    sel_locs: dict[str, list[tuple[str, int]]] = defaultdict(list)
    for rel, raw_lines, code_lines in css_cache:
        for i, (line, code) in enumerate(zip(raw_lines, code_lines), 1):
            if ALLOW_MARKER in line:
                continue
            s = code.strip()
            if not s:
                continue

            # !important count
            imp_n = code.count("!important")
            if imp_n:
                for _ in range(imp_n):
                    details["css_important"].append(f"{rel}:L{i} | {s[:90]}")

            # bare hex / rgba outside token & syntax registries
            if rel not in CSS_COLOR_SKIP:
                if re.search(r"#[0-9a-fA-F]{3,8}\b|rgba?\([^)]+\)", s):
                    details["css_bare_color_lines"].append(f"{rel}:L{i} | {s[:90]}")

            # undefined CSS custom property references
            for var_name in re_var_use.findall(s):
                if var_name not in defined_vars:
                    details["css_undef_vars"].append(f"{rel}:L{i} ({var_name}) | {s[:80]}")

            # button background/glass tokens outside qbtn.css / tokens.css
            if rel not in CSS_BTN_SSOT_SKIP and re_btn_bg_use.search(s):
                details["css_btn_outside_ssot"].append(f"{rel}:L{i} | {s[:90]}")

            # cross-file duplicate selectors (ignore multi-line :is(...) closing tails)
            if "{" in s and not s.startswith("@"):
                sel = s.split("{", 1)[0].strip()
                if (
                    sel
                    and len(sel) < 100
                    and not sel.startswith(("from", "to", ")"))
                    and sel.count("(") == sel.count(")")
                    and not re.match(r"^\d+%", sel)
                ):
                    for part in split_top_level_selectors(sel):
                        part = re.sub(r"\s+", " ", part.strip())
                        if part and part not in (":root", "body", "html", "*"):
                            sel_locs[part].append((rel, i))

    for sel, locs in sorted(sel_locs.items()):
        if len({f for f, _ in locs}) >= 2:
            loc_str = ", ".join(f"{f}:L{l}" for f, l in locs[:5])
            details["css_dup_selectors"].append(f"{sel} -> {loc_str}")

    # 2. JS checks
    re_style_tag = re.compile(r"createElement\(['\"]style['\"]\)")
    re_clip = re.compile(r"navigator\.clipboard\.writeText|document\.execCommand\(['\"]copy")
    re_esc = re.compile(r"\.replace\(/&/g,\s*['\"]&amp;['\"]\)")
    re_escape_key = re.compile(r"e\.key\s*===?\s*['\"]Escape['\"]")
    re_inline_style = re.compile(r'style\s*=\s*["\'`]')

    for p in js_files:
        rel = norm_rel(p)
        for i, line in enumerate(read_lines(p), 1):
            if ALLOW_MARKER in line:
                continue
            s = line.strip()
            if s.startswith("//") or s.startswith("*"):
                continue
            if re_style_tag.search(line):
                details["js_style_tag_inject"].append(f"{rel}:L{i} | {s[:90]}")
            if re_clip.search(line):
                details["js_raw_clipboard"].append(f"{rel}:L{i} | {s[:90]}")
            if re_esc.search(line):
                details["js_manual_html_escape"].append(f"{rel}:L{i} | {s[:90]}")
            if re_escape_key.search(line):
                details["js_manual_escape_key"].append(f"{rel}:L{i} | {s[:90]}")
            for _ in re_inline_style.finditer(line):
                details["js_inline_style"].append(f"{rel}:L{i} | {s[:90]}")

    # 3. index.html checks
    idx_path = UISRV_DIR / "index.html"
    if idx_path.exists():
        re_html_style = re.compile(r'style="[^"]+"')
        for i, line in enumerate(read_lines(idx_path), 1):
            if ALLOW_MARKER in line:
                continue
            for m in re_html_style.finditer(line):
                details["html_inline_style"].append(f"index.html:L{i} | {m.group(0)[:90]}")

    metric_order = [
        "css_dup_selectors",
        "css_important",
        "css_bare_color_lines",
        "css_undef_vars",
        "css_btn_outside_ssot",
        "js_style_tag_inject",
        "js_raw_clipboard",
        "js_manual_html_escape",
        "js_manual_escape_key",
        "js_inline_style",
        "html_inline_style",
    ]
    counts = {k: len(details.get(k, [])) for k in metric_order}
    return counts, details


LABELS = {
    "css_dup_selectors": "跨文件重复 CSS 选择器",
    "css_important": "全站 CSS !important",
    "css_bare_color_lines": "非令牌/非语法 CSS 裸色行",
    "css_undef_vars": "CSS 未定义 var(--*) 悬空引用",
    "css_btn_outside_ssot": "非 qbtn.css 另造按钮（直引 --btn-bg/pri-bg/glass-bg）",
    "js_style_tag_inject": "JS 动态注入 <style>",
    "js_raw_clipboard": "业务直调剪贴板",
    "js_manual_html_escape": "业务手写 HTML 转义",
    "js_manual_escape_key": "业务手写 Escape 监听",
    "js_inline_style": "JS 模板内联 style=",
    "html_inline_style": "index.html 内联 style=",
}


def main() -> int:
    ap = argparse.ArgumentParser(description="qing WebView2 前端 SSOT 棘轮静态门禁")
    ap.add_argument("--ratchet", action="store_true", help="仅向下收紧基线（锁定改善成果）")
    ap.add_argument("--reset-baseline", action="store_true", help="重建基线文件")
    ap.add_argument("--detail", default="", help="输出指定指标的精确 file:line 命中明细")
    ap.add_argument("--json", action="store_true", help="JSON 格式输出")
    args = ap.parse_args()

    counts, details = scan_all()

    if args.detail:
        key = args.detail.strip()
        if key not in counts:
            print(f"[ERR] 未知指标: {key}；可选: {', '.join(counts.keys())}", file=sys.stderr)
            return 2
        hits = details.get(key, [])
        print(f"=== {key} ({LABELS.get(key, key)}): {len(hits)} hits ===")
        for h in hits:
            print(f"  {h}")
        return 0

    if args.reset_baseline:
        BASELINE_PATH.write_text(json.dumps(counts, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        print(f"[OK] 已重建基线: {BASELINE_PATH}")
        for k, v in counts.items():
            print(f"  {k:<24} = {v}")
        return 0

    if not BASELINE_PATH.exists():
        print(f"[ERR] 缺少基线文件 {BASELINE_PATH}，请先运行 --reset-baseline", file=sys.stderr)
        return 2

    baseline = json.loads(BASELINE_PATH.read_text(encoding="utf-8"))

    if args.ratchet:
        changed = {}
        for k, cur in counts.items():
            if k not in baseline:
                baseline[k] = cur
                changed[k] = ("NEW", cur)
            else:
                old = baseline[k]
                if cur < old:
                    baseline[k] = cur
                    changed[k] = (old, cur)
        if changed:
            ordered = {k: baseline[k] for k in counts if k in baseline}
            BASELINE_PATH.write_text(json.dumps(ordered, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            print(f"[OK] 棘轮已收紧 {len(changed)} 项基线:")
            for k, (old, cur) in changed.items():
                print(f"  {k:<24} {old} -> {cur}")
        else:
            print("[OK] 无可收紧项（当前计数未低于基线）。")
        return 0

    regressions = []
    improvements = []
    for k, cur in counts.items():
        base = baseline.get(k, 0)
        if cur > base:
            regressions.append((k, base, cur))
        elif cur < base:
            improvements.append((k, base, cur))

    if args.json:
        print(json.dumps({
            "ok": len(regressions) == 0,
            "counts": counts,
            "baseline": baseline,
            "regressions": [{"metric": k, "baseline": b, "current": c} for k, b, c in regressions],
            "improvements": [{"metric": k, "baseline": b, "current": c} for k, b, c in improvements],
        }, indent=2, ensure_ascii=False))
        return 1 if regressions else 0

    print("== qing UI SSOT 棘轮门禁报告 ==")
    print(f"{'指标':<24} {'基线':>6} {'当前':>6} {'差值':>6}  说明")
    print("-" * 72)
    for k, cur in counts.items():
        base = baseline.get(k, 0)
        diff = cur - base
        tag = "FAIL" if diff > 0 else ("DOWN" if diff < 0 else " OK ")
        print(f"{k:<24} {base:>6} {cur:>6} {diff:>+6}  [{tag}] {LABELS.get(k, k)}")

    if improvements:
        print("\n[提示] 以下指标已低于基线，可运行 `python tools/ui_ssot_check.py --ratchet` 锁定成果：")
        for k, b, c in improvements:
            print(f"  - {k}: {b} -> {c} (↓{b - c})")

    if regressions:
        print("\n[FAIL] 检测到 SSOT 退化（超过棘轮基线）：")
        for k, b, c in regressions:
            print(f"  - {k}: 基线 {b} -> 当前 {c} (+{c - b})；查看明细: python tools/ui_ssot_check.py --detail {k}")
        return 1

    print(f"\n[PASS] 全部 {len(counts)} 项 SSOT 指标均未突破基线。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
