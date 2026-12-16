#!/usr/bin/env python3
"""从 Go / npm / Flutter 依赖树生成完整第三方依赖清单并写入 THIRD_PARTY_NOTICES.md。

用法：
    python3 scripts/gen-third-party-notices.py
"""

from __future__ import annotations

import json
import os
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
NOTICES_PATH = ROOT / "THIRD_PARTY_NOTICES.md"
BEGIN_MARKER = "<!-- BEGIN GENERATED DEPENDENCIES -->"
END_MARKER = "<!-- END GENERATED DEPENDENCIES -->"


def detect_license(text: str) -> str:
    low = text.lower()
    if "apache license" in low and "version 2.0" in low:
        return "Apache-2.0"
    if "permission is hereby granted, free of charge" in low and "the software is provided \"as is\"" in low:
        return "MIT"
    if "permission to use, copy, modify, and/or distribute this software for any purpose with or without fee" in low:
        return "ISC"
    if "redistribution and use in source and binary forms" in low:
        if "neither the name of" in low:
            return "BSD-3-Clause"
        return "BSD-2-Clause"
    if "mozilla public license" in low and "2.0" in low:
        return "MPL-2.0"
    if "creative commons" in low and "zero" in low:
        return "CC0-1.0"
    return "See upstream license file"


def find_go_module_license(mod_dir: Path | None, mod_path: str) -> str:
    candidates: list[Path] = []
    if mod_dir and mod_dir.is_dir():
        candidates.append(mod_dir)
    if mod_path.startswith("github.com/webview/webview_go"):
        candidates.append(ROOT / "src" / "third_party" / "webview_go")
    for base in candidates:
        for name in ("LICENSE", "LICENSE.txt", "LICENSE.md", "COPYING", "COPYING.txt"):
            p = base / name
            if p.is_file():
                try:
                    return detect_license(p.read_text("utf-8", errors="replace"))
                except OSError:
                    pass
    if mod_path.startswith("golang.org/x/") or mod_path.startswith("google.golang.org/"):
        return "BSD-3-Clause"
    return "See upstream repository"


def collect_go_deps() -> list[tuple[str, str, str, str]]:
    core_dir = ROOT / "src" / "core"
    env = os.environ.copy()
    env["CGO_ENABLED"] = "0"
    raw = subprocess.check_output(
        ["go", "list", "-tags", "http2legacy", "-m", "-json", "all"],
        cwd=core_dir,
        env=env,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    dec = json.JSONDecoder()
    idx = 0
    rows: list[tuple[str, str, str, str]] = []
    while idx < len(raw):
        while idx < len(raw) and raw[idx].isspace():
            idx += 1
        if idx >= len(raw):
            break
        obj, idx = dec.raw_decode(raw, idx)
        if obj.get("Main"):
            continue
        mod_path = obj.get("Path", "")
        version = obj.get("Version", "-")
        if obj.get("Replace"):
            rep = obj["Replace"]
            rep_path = rep.get("Path", "")
            rep_ver = rep.get("Version", "")
            version = f"{version} (replaced by {rep_path}{' ' + rep_ver if rep_ver else ''})"
            mod_dir = Path(rep["Dir"]) if rep.get("Dir") else None
        else:
            mod_dir = Path(obj["Dir"]) if obj.get("Dir") else None
        scope = "transitive" if obj.get("Indirect") else "direct"
        lic = find_go_module_license(mod_dir, mod_path)
        rows.append((mod_path, version, scope, lic))
    rows.sort(key=lambda r: r[0])
    return rows


def collect_npm_deps(lock_path: Path) -> list[tuple[str, str, str]]:
    data = json.loads(lock_path.read_text("utf-8"))
    packages = data.get("packages", {})
    seen: dict[tuple[str, str], str] = {}
    for pkg_key, meta in packages.items():
        if not pkg_key:
            continue
        # 提取 node_modules 后的包名（兼容嵌套 node_modules）
        parts = pkg_key.split("node_modules/")
        name = parts[-1]
        version = str(meta.get("version") or "-")
        lic = meta.get("license")
        if isinstance(lic, dict):
            lic = lic.get("type") or "See package metadata"
        elif isinstance(lic, list):
            lic = " / ".join(str(x) for x in lic)
        elif not lic:
            lic = "See package metadata"
        seen[(name, version)] = str(lic)
    return sorted((name, ver, lic) for (name, ver), lic in seen.items())


def collect_dart_deps(lock_path: Path) -> list[tuple[str, str, str, str]]:
    lines = lock_path.read_text("utf-8", errors="replace").splitlines()
    in_packages = False
    cur_pkg: str | None = None
    cur_meta: dict[str, str] = {}
    rows: list[tuple[str, str, str, str]] = []

    def flush() -> None:
        if cur_pkg:
            rows.append((
                cur_pkg,
                cur_meta.get("version", "-"),
                cur_meta.get("dependency", "-"),
                cur_meta.get("source", "-"),
            ))

    for line in lines:
        if line.strip() == "packages:":
            in_packages = True
            continue
        if not in_packages:
            continue
        if line and not line.startswith(" "):
            break
        m_pkg = re.match(r"^  ([A-Za-z0-9_.-]+):\s*$", line)
        if m_pkg:
            flush()
            cur_pkg = m_pkg.group(1)
            cur_meta = {}
            continue
        m_kv = re.match(r"^    ([A-Za-z0-9_]+):\s*(.+?)\s*$", line)
        if m_kv and cur_pkg:
            k, v = m_kv.group(1), m_kv.group(2).strip().strip('"').strip("'")
            cur_meta[k] = v
    flush()
    rows.sort(key=lambda r: r[0])
    return rows


def render_section() -> str:
    go_rows = collect_go_deps()
    fe_rows = collect_npm_deps(ROOT / "frontend" / "package-lock.json")
    e2e_rows = collect_npm_deps(ROOT / "tests" / "e2e" / "package-lock.json")
    dart_rows = collect_dart_deps(ROOT / "mobile" / "pubspec.lock")

    out: list[str] = [
        BEGIN_MARKER,
        f"Generated from [`src/core/go.mod`](src/core/go.mod), [`frontend/package-lock.json`](frontend/package-lock.json), [`tests/e2e/package-lock.json`](tests/e2e/package-lock.json), and [`mobile/pubspec.lock`](mobile/pubspec.lock) via `python3 scripts/gen-third-party-notices.py`.",
        "",
        f"### 3.1 Go Modules (`src/core/go.mod`, {len(go_rows)} modules)",
        "",
        "| Module | Version | Scope | License |",
        "|---|---|---|---|",
    ]
    for mod, ver, scope, lic in go_rows:
        out.append(f"| `{mod}` | `{ver}` | {scope} | {lic} |")

    out.extend([
        "",
        f"### 3.2 Frontend npm Packages (`frontend/package-lock.json`, {len(fe_rows)} packages)",
        "",
        "| Package | Version | License |",
        "|---|---|---|",
    ])
    for name, ver, lic in fe_rows:
        out.append(f"| `{name}` | `{ver}` | {lic} |")

    out.extend([
        "",
        f"### 3.3 E2E Test npm Packages (`tests/e2e/package-lock.json`, {len(e2e_rows)} packages)",
        "",
        "| Package | Version | License |",
        "|---|---|---|",
    ])
    for name, ver, lic in e2e_rows:
        out.append(f"| `{name}` | `{ver}` | {lic} |")

    out.extend([
        "",
        f"### 3.4 Flutter / Dart Packages (`mobile/pubspec.lock`, {len(dart_rows)} packages)",
        "",
        "| Package | Version | Dependency | Source |",
        "|---|---|---|---|",
    ])
    for name, ver, dep, src in dart_rows:
        out.append(f"| `{name}` | `{ver}` | {dep} | {src} |")

    out.append(END_MARKER)
    return "\n".join(out)


def main() -> int:
    text = NOTICES_PATH.read_text("utf-8")
    start = text.find(BEGIN_MARKER)
    end = text.find(END_MARKER)
    if start == -1 or end == -1 or end < start:
        raise RuntimeError(f"{NOTICES_PATH} 缺少 {BEGIN_MARKER} / {END_MARKER} 标记")
    end_full = end + len(END_MARKER)
    generated = render_section()
    updated = text[:start] + generated + text[end_full:]
    NOTICES_PATH.write_text(updated, "utf-8")
    print(f"Updated {NOTICES_PATH.relative_to(ROOT)} ({len(updated)} chars)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
