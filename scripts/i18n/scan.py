"""Hardcoded CJK literal scanner with ratchet baseline."""

from __future__ import annotations

import json
from pathlib import Path
import re
import subprocess

from .model import I18N_DIR, ROOT, format_json

BASELINE_JSON = I18N_DIR / "hardcoded-baseline.json"
ALLOW_JSON = I18N_DIR / "hardcoded-allow.json"

CJK_RE = re.compile(r"[\u3400-\u9fff\uf900-\ufaff]")
IGNORE_MARK = "i18n-ignore"


def _load_allow() -> tuple[set[str], list[re.Pattern[str]]]:
    if not ALLOW_JSON.is_file():
        return set(), []
    data = json.loads(ALLOW_JSON.read_text(encoding="utf-8"))
    files = {p.replace("\\", "/") for p in data.get("files", [])}
    pats = [re.compile(p) for p in data.get("patterns", [])]
    return files, pats


def load_baseline() -> dict[str, int]:
    if not BASELINE_JSON.is_file():
        return {}
    raw = json.loads(BASELINE_JSON.read_text(encoding="utf-8"))
    return {k.replace("\\", "/"): int(v) for k, v in raw.items()} if isinstance(raw, dict) else {}


def save_baseline(data: dict[str, int]) -> None:
    cleaned = {k: v for k, v in sorted(data.items()) if v > 0}
    BASELINE_JSON.parent.mkdir(parents=True, exist_ok=True)
    BASELINE_JSON.write_text(format_json(cleaned, sort_keys=True), encoding="utf-8", newline="\n")


def _list_tracked_files() -> list[str]:
    proc = subprocess.run(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard"],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    if proc.returncode != 0:
        return []
    seen: set[str] = set()
    out: list[str] = []
    for line in proc.stdout.splitlines():
        p = line.strip().replace("\\", "/")
        if p and p not in seen:
            seen.add(p)
            out.append(p)
    return out


def _in_scope(rel: str) -> bool:
    if rel.startswith("mobile/lib/") and rel.endswith(".dart"):
        if "/generated/" in rel or rel.endswith(".g.dart"):
            return False
        return True
    if rel.startswith("mobile/android/app/src/main/kotlin/") and rel.endswith(".kt"):
        return not rel.endswith("QingLocaleRegistry.kt")
    if rel.startswith("frontend/src/") and (rel.endswith(".svelte") or rel.endswith(".ts") or rel.endswith(".html")):
        if rel.endswith(".gen.ts") or rel.endswith(".d.ts"):
            return False
        return True
    if rel.startswith("src/core/internal/uisrv/web/js/") and rel.endswith(".js"):
        return True
    if rel in (
        "src/core/internal/uisrv/index.html",
        "src/core/internal/uisrv/mobile_cert.html",
        "src/core/internal/uisrv/rest.js",
        "src/core/internal/uisrv/detail.js",
    ):
        return True
    if rel.startswith("src/") and rel.endswith(".go"):
        if rel.endswith("_test.go") or rel.endswith("_gen.go"):
            return False
        return True
    return False


def _strip_code_comments(text: str, ext: str) -> list[str]:
    """Strip comments while preserving line count and checking inline i18n-ignore."""
    orig_lines = text.splitlines()
    ignored = [IGNORE_MARK in line for line in orig_lines]

    out = list(text)
    n = len(text)
    i = 0
    is_html = ext in (".html", ".svelte")

    def blank(start: int, end: int):
        for idx in range(start, min(end, n)):
            if out[idx] != "\n":
                out[idx] = " "

    while i < n:
        ch = text[i]
        # HTML comment
        if is_html and text.startswith("<!--", i):
            end = text.find("-->", i + 4)
            if end == -1:
                blank(i, n)
                break
            blank(i, end + 3)
            i = end + 3
            continue
        # Block comment
        if ch == "/" and i + 1 < n and text[i + 1] == "*":
            end = text.find("*/", i + 2)
            if end == -1:
                blank(i, n)
                break
            blank(i, end + 2)
            i = end + 2
            continue
        # Line comment (avoid URLs like http:// or https://)
        if ch == "/" and i + 1 < n and text[i + 1] == "/":
            prev = text[i - 1] if i > 0 else ""
            if prev == ":":
                i += 2
                continue
            end = text.find("\n", i)
            if end == -1:
                blank(i, n)
                break
            blank(i, end)
            i = end
            continue
        # String literal skip so '//' or '/*' inside strings isn't treated as comment
        if ch in ('"', "'", "`"):
            quote = ch
            # Go/JS/Dart triple quotes
            if text.startswith(quote * 3, i) and ext == ".dart":
                end = text.find(quote * 3, i + 3)
                i = n if end == -1 else end + 3
                continue
            # HTML/Svelte plain text can contain apostrophes; skip only in non-html or tag
            if not is_html or ext == ".ts":
                is_raw = ext == ".dart" and i > 0 and text[i - 1] == "r" and (i < 2 or not text[i - 2].isalnum())
                j = i + 1
                while j < n:
                    if not is_raw and text[j] == "\\" and quote != "`":
                        j += 2
                        continue
                    if text[j] == quote:
                        j += 1
                        break
                    if text[j] == "\n" and quote != "`" and ext not in (".dart", ".kt"):
                        break
                    j += 1
                i = j
                continue
        i += 1

    stripped_lines = "".join(out).splitlines()
    result: list[str] = []
    for idx, line in enumerate(stripped_lines):
        if idx < len(ignored) and ignored[idx]:
            result.append("")
        elif ext in (".dart", ".kt", ".go", ".js", ".ts") and line.lstrip().startswith("//"):
            result.append("")
        else:
            result.append(line)
    return result


def scan_all(detail: bool = False) -> tuple[dict[str, int], list[str]]:
    allow_files, allow_pats = _load_allow()
    counts: dict[str, int] = {}
    details: list[str] = []
    for rel in _list_tracked_files():
        if not _in_scope(rel) or rel in allow_files:
            continue
        fp = ROOT / rel
        if not fp.is_file():
            continue
        try:
            text = fp.read_text(encoding="utf-8", errors="replace")
        except Exception:
            continue
        ext = fp.suffix.lower()
        lines = _strip_code_comments(text, ext)
        file_hits = 0
        for lineno, line in enumerate(lines, 1):
            if not line or not CJK_RE.search(line):
                continue
            if any(p.search(line) for p in allow_pats):
                continue
            file_hits += 1
            if detail:
                details.append(f"  {rel}:{lineno}: {line.strip()[:120]}")
        if file_hits > 0:
            counts[rel] = file_hits
    return counts, details


def check_ratchet(ratchet: bool = False) -> tuple[list[str], list[str]]:
    """Return (errors, notices)."""
    current, _ = scan_all(detail=False)
    baseline = load_baseline()
    errors: list[str] = []
    notices: list[str] = []

    if ratchet:
        new_base: dict[str, int] = {}
        for rel, old_cnt in baseline.items():
            cur_cnt = current.get(rel, 0)
            if cur_cnt < old_cnt:
                notices.append(f"[ratchet] 收紧 {rel}: {old_cnt} -> {cur_cnt}")
            if cur_cnt > 0:
                new_base[rel] = min(old_cnt, cur_cnt)
        # Do not auto-add new regressions to baseline!
        save_baseline(new_base)
        baseline = new_base

    for rel, cur_cnt in sorted(current.items()):
        base_cnt = baseline.get(rel, 0)
        if cur_cnt > base_cnt:
            if base_cnt == 0:
                errors.append(f"[hardcoded] 新增硬编码中文文件 {rel}: {cur_cnt} 行（基线 0）")
            else:
                errors.append(f"[hardcoded] 硬编码中文回升 {rel}: {cur_cnt} 行 > 基线 {base_cnt} 行")
    for rel, base_cnt in sorted(baseline.items()):
        cur_cnt = current.get(rel, 0)
        if cur_cnt < base_cnt:
            notices.append(f"[hardcoded] 可收紧基线 {rel}: {cur_cnt} < {base_cnt}")
    return errors, notices


def summary_by_platform(counts: dict[str, int]) -> dict[str, tuple[int, int]]:
    buckets: dict[str, list[int]] = {
        "dart": [0, 0],
        "kotlin": [0, 0],
        "svelte/ts": [0, 0],
        "legacy-web": [0, 0],
        "go": [0, 0],
    }
    for rel, cnt in counts.items():
        if rel.startswith("mobile/lib/"):
            b = "dart"
        elif rel.startswith("mobile/android/"):
            b = "kotlin"
        elif rel.startswith("frontend/"):
            b = "svelte/ts"
        elif rel.startswith("src/core/internal/uisrv/web/") or rel in (
            "src/core/internal/uisrv/index.html",
            "src/core/internal/uisrv/mobile_cert.html",
            "src/core/internal/uisrv/rest.js",
            "src/core/internal/uisrv/detail.js",
        ):
            b = "legacy-web"
        else:
            b = "go"
        buckets[b][0] += 1
        buckets[b][1] += cnt
    return {k: (v[0], v[1]) for k, v in buckets.items()}
