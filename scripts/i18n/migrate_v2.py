#!/usr/bin/env python3
"""One-time migration from 4 legacy dictionaries to unified i18n/ v2 SSOT.

Reads legacy sources from backup 备份/源码备份/20261219zd/ (reproducible) and writes:
  - i18n/<locale>/**/*.json
  - i18n/meta/**/*.json
  - i18n/.state/<locale>.json
  - i18n/glossary.json
  - i18n/reports/duplicates.md
  - i18n/reports/migration_summary.json
And renames Dart AppLocalizations getters in mobile/lib/ & mobile/test/.

Run with --verify to compare all 4 platform outputs against 20261219zd backup.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import sys
import xml.etree.ElementTree as ET

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

from i18n.model import (
    I18N_DIR,
    META_DIR,
    ROOT,
    STATE_DIR,
    domain_relpath_for_key,
    format_json,
    key_to_android_name,
    key_to_dart_getter,
    key_to_web,
    load_project,
    sha12,
    validate_key_name,
    write_json,
)

BACKUP_DIR = ROOT / "备份" / "源码备份" / "20261219zd"
LOCALES = ["zh-CN", "zh-TW", "en", "ja", "ko"]
FLUTTER_FILES = {
    "zh-CN": "app_zh.arb",
    "zh-TW": "app_zh_TW.arb",
    "en": "app_en.arb",
    "ja": "app_ja.arb",
    "ko": "app_ko.arb",
}
ANDROID_DIRS = {
    "zh-CN": "values",
    "zh-TW": "values-zh-rTW",
    "en": "values-en",
    "ja": "values-ja",
    "ko": "values-ko",
}

# Ordered longest-prefix-first for unambiguous stripping
PREFIX_MAP = [
    ("capSet", "capture_settings"),
    ("rwma", "rewrite_modify_assist"),
    ("rwda", "rewrite_dynamic_assist"),
    ("appearance", "appearance"),
    ("common", "common"),
    ("accent", "accent"),
    ("native", "native"),
    ("update", "update"),
    ("filter", "filter"),
    ("ctrl", "controller"),
    ("diag", "diagnostics"),
    ("hist", "history_storage"),
    ("perm", "permissions"),
    ("diff", "flow_diff"),
    ("cert", "cert"),
    ("time", "time"),
    ("ssl", "ssl_proxying"),
    ("cmp", "composer"),
    ("col", "collab"),
    ("cap", "capture"),
    ("set", "settings"),
    ("api", "kernel_api"),
    ("net", "network_settings"),
    ("mcp", "mcp"),
    ("sse", "sse"),
    ("tcp", "tcp"),
    ("dns", "dns"),
    ("nav", "nav"),
    ("rw", "rewrite"),
    ("cl", "capture_list"),
    ("bp", "breakpoint"),
    ("fd", "flow_detail"),
    ("hp", "history"),
    ("ab", "about"),
    ("th", "throttle"),
    ("gw", "gateway"),
    ("tl", "tools"),
    ("up", "upstream"),
    ("hl", "highlight"),
    ("ui", "ui_kit"),
    ("af", "app_filter"),
    ("ws", "ws"),
    ("qr", "qr"),
    ("app", "app"),
]

ANDROID_PH_RE = re.compile(r"%(\d+)\$([a-zA-Z])")
ANDROID_PCT_ESC_RE = re.compile(r"%%")


def _camel_to_snake(s: str) -> str:
    s1 = re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", s)
    s2 = re.sub(r"([A-Z]+)([A-Z][a-z])", r"\1_\2", s1)
    return s2.lower()


FLUTTER_KEY_OVERRIDES = {
    "commonSaveFailed": "common.save_failed_plain",
}


def _split_flutter_key(old_key: str) -> tuple[str, str]:
    """Return (new_v2_key, is_common_bool_as_str)."""
    if old_key in FLUTTER_KEY_OVERRIDES:
        ov = FLUTTER_KEY_OVERRIDES[old_key]
        return ov, ("1" if ov.startswith("common.") else "0")
    for pref, domain in PREFIX_MAP:
        if old_key.startswith(pref):
            rest = old_key[len(pref) :]
            if not rest:
                return f"mobile.{domain}.label", "0"
            if rest[0].isupper() or rest[0].isdigit():
                snake = _camel_to_snake(rest)
                if not snake or not snake[0].isalpha():
                    snake = "k_" + snake
                if domain == "common":
                    return f"common.{snake}", "1"
                return f"mobile.{domain}.{snake}", "0"
    snake = _camel_to_snake(old_key)
    return f"mobile.misc.{snake}", "0"


def _unescape_android(s: str, had_args: bool) -> str:
    # Reverse emit._xml_escape_text
    if s.startswith("\\@") or s.startswith("\\?"):
        s = s[1:]
    out: list[str] = []
    i = 0
    n = len(s)
    while i < n:
        ch = s[i]
        if ch == "\\" and i + 1 < n:
            nxt = s[i + 1]
            if nxt == "n":
                out.append("\n")
                i += 2
                continue
            if nxt == "'":
                out.append("'")
                i += 2
                continue
            if nxt == '"':
                out.append('"')
                i += 2
                continue
            if nxt == "\\":
                out.append("\\")
                i += 2
                continue
            out.append(nxt)
            i += 2
            continue
        out.append(ch)
        i += 1
    res = "".join(out)
    if had_args:
        res = res.replace("%%", "%")
    return res


def _android_to_icu(raw: str) -> tuple[str, list[str], dict[str, str]]:
    matches = list(ANDROID_PH_RE.finditer(raw))
    has_args = bool(matches)
    text = _unescape_android(raw, has_args)
    args: list[str] = []
    fmt_map: dict[str, str] = {}
    if not matches:
        return text, args, fmt_map

    def repl(m: re.Match[str]) -> str:
        idx = int(m.group(1))
        fmt = m.group(2)
        name = f"p{idx}"
        if name not in args:
            args.append(name)
        fmt_map[name] = fmt
        return "{" + name + "}"

    converted = ANDROID_PH_RE.sub(repl, text)
    args.sort(key=lambda a: int(a[1:]))
    return converted, args, fmt_map


def _parse_glossary_md() -> list[dict[str, str]]:
    gp = BACKUP_DIR / ".scratch" / "i18n" / "GLOSSARY.md"
    if not gp.is_file():
        return []
    entries: list[dict[str, str]] = []
    for line in gp.read_text(encoding="utf-8").splitlines():
        s = line.strip()
        if not s.startswith("|"):
            continue
        if s.startswith("| 中文基线") or s.startswith("|---"):
            continue
        cols = [c.strip() for c in s.strip("|").split("|")]
        if len(cols) >= 5:
            entries.append(
                {
                    "zh-CN": cols[0],
                    "zh-TW": cols[1],
                    "en": cols[2],
                    "ja": cols[3],
                    "ko": cols[4],
                    "note": cols[5] if len(cols) >= 6 else "",
                }
            )
    return entries


def _build_ref_index() -> dict[str, str]:
    refs: dict[str, str] = {}
    mobile_lib = ROOT / "mobile" / "lib"
    if mobile_lib.is_dir():
        pat = re.compile(r"\.([a-z][A-Za-z0-9]*)\b")
        for fp in sorted(mobile_lib.rglob("*.dart")):
            if "/generated/" in fp.as_posix():
                continue
            rel = fp.relative_to(ROOT).as_posix()
            for lineno, line in enumerate(fp.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
                if "AppLocalizations" in line or "currentL10n" in line or "l10n." in line:
                    for m in pat.finditer(line):
                        refs.setdefault("dart:" + m.group(1), f"{rel}:{lineno}")
    return refs


def run_migrate(dry_run: bool = False) -> int:
    if not BACKUP_DIR.is_dir():
        print(f"缺少备份目录 {BACKUP_DIR}", file=sys.stderr)
        return 1

    cfg = json.loads((I18N_DIR / "config.json").read_text(encoding="utf-8"))
    ref_idx = _build_ref_index()

    msgs: dict[str, dict[str, str]] = {loc: {} for loc in LOCALES}
    meta: dict[str, dict] = {}
    conflicts: list[str] = []
    common_merged: list[dict] = []
    dart_rename_map: dict[str, str] = {}

    # 1. Import Desktop Web JSON
    web_src = {
        loc: json.loads((BACKUP_DIR / "src/core/internal/uisrv/web/i18n" / f"{loc}.json").read_text(encoding="utf-8"))
        for loc in LOCALES
    }
    for old_k in sorted(web_src["zh-CN"].keys()):
        if old_k.startswith("common.") or old_k.startswith("locale."):
            new_k = old_k
        else:
            new_k = "desktop." + old_k
        errs = validate_key_name(new_k)
        if errs:
            conflicts.append(f"web key invalid: {old_k} -> {new_k}: {errs}")
            continue
        for loc in LOCALES:
            msgs[loc][new_k] = web_src[loc][old_k]
        meta[new_k] = {"legacy": True}

    # 2. Import Go JSON
    go_src = {
        loc: json.loads((BACKUP_DIR / "src/core/internal/i18n/locales" / f"{loc}.json").read_text(encoding="utf-8"))
        for loc in LOCALES
    }
    for old_k in sorted(go_src["zh-CN"].keys()):
        new_k = old_k
        errs = validate_key_name(new_k)
        if errs:
            conflicts.append(f"go key invalid: {old_k}: {errs}")
            continue
        for loc in LOCALES:
            msgs[loc][new_k] = go_src[loc][old_k]
        meta[new_k] = {"legacy": True}

    # 3. Import Android strings.xml
    and_src: dict[str, dict[str, str]] = {}
    for loc in LOCALES:
        xp = BACKUP_DIR / "mobile/android/app/src/main/res" / ANDROID_DIRS[loc] / "strings.xml"
        tree = ET.parse(xp)
        d: dict[str, str] = {}
        for el in tree.getroot().findall("string"):
            name = el.attrib.get("name", "").strip()
            val = "".join(el.itertext())
            if name:
                d[name] = val
        and_src[loc] = d
    for old_k in sorted(and_src["zh-CN"].keys()):
        new_k = "android." + old_k
        errs = validate_key_name(new_k)
        if errs:
            conflicts.append(f"android key invalid: {old_k} -> {new_k}: {errs}")
            continue
        zh_conv, args, fmt_map = _android_to_icu(and_src["zh-CN"][old_k])
        msgs["zh-CN"][new_k] = zh_conv
        for loc in LOCALES:
            if loc == "zh-CN":
                continue
            conv, _, _ = _android_to_icu(and_src[loc][old_k])
            msgs[loc][new_k] = conv
        m_entry: dict = {"legacy": True}
        if args:
            m_entry["args"] = args
        if fmt_map:
            m_entry["androidFormat"] = fmt_map
        meta[new_k] = m_entry

    # 4. Import Flutter ARB + merge common.*
    fl_raw = {
        loc: json.loads((BACKUP_DIR / "mobile/lib/l10n" / FLUTTER_FILES[loc]).read_text(encoding="utf-8"))
        for loc in LOCALES
    }
    zh_arb = fl_raw["zh-CN"]
    seen_new: dict[str, str] = {}
    for old_k in sorted(zh_arb.keys()):
        if old_k.startswith("@"):
            continue
        new_k, is_common = _split_flutter_key(old_k)
        errs = validate_key_name(new_k)
        if errs:
            conflicts.append(f"flutter key invalid: {old_k} -> {new_k}: {errs}")
            continue
        if new_k in seen_new:
            conflicts.append(f"flutter key collision: {seen_new[new_k]} and {old_k} -> {new_k}")
            continue
        seen_new[new_k] = old_k

        # Check merge with existing desktop common.*
        if new_k in msgs["zh-CN"]:
            web_zh = msgs["zh-CN"][new_k]
            fl_zh = zh_arb[old_k]
            if web_zh != fl_zh:
                conflicts.append(f"COMMON ZH CONFLICT on {new_k}: web={web_zh!r} vs flutter={fl_zh!r}")
                continue
            diffs = {}
            for loc in LOCALES:
                if loc == "zh-CN":
                    continue
                if msgs[loc][new_k] != fl_raw[loc][old_k]:
                    diffs[loc] = {"web": msgs[loc][new_k], "flutter": fl_raw[loc][old_k]}
                    msgs[loc][new_k] = fl_raw[loc][old_k]  # prefer Flutter per plan
            common_merged.append({"key": new_k, "flutterOld": old_k, "diffs": diffs})
        else:
            for loc in LOCALES:
                msgs[loc][new_k] = fl_raw[loc][old_k]
            m_entry = {"legacy": True}
            if is_common == "1":
                m_entry["platforms"] = ["flutter"]  # keep web/go/android clean unless shared
            at_meta = zh_arb.get(f"@{old_k}", {})
            if isinstance(at_meta, dict) and isinstance(at_meta.get("placeholders"), dict):
                types = {}
                for pn, pv in at_meta["placeholders"].items():
                    if isinstance(pv, dict) and pv.get("type"):
                        types[pn] = pv["type"]
                if types:
                    m_entry["types"] = types
            if "dart:" + old_k in ref_idx:
                m_entry["ref"] = ref_idx["dart:" + old_k]
            meta[new_k] = m_entry

        new_getter = key_to_dart_getter(new_k, cfg)
        if new_getter != old_k:
            dart_rename_map[old_k] = new_getter

    if conflicts:
        print("MIGRATION STOPPED — 发现冲突：", file=sys.stderr)
        for c in conflicts:
            print("  " + c, file=sys.stderr)
        return 1

    # Find cross-platform exact 5-locale duplicate candidates (report only)
    by_tuple: dict[tuple[str, ...], list[str]] = {}
    for k in sorted(msgs["zh-CN"].keys()):
        tup = tuple(msgs[loc][k] for loc in LOCALES)
        by_tuple.setdefault(tup, []).append(k)
    dups = [ks for ks in by_tuple.values() if len(ks) > 1]

    if dry_run:
        print(f"[dry-run] keys={len(msgs['zh-CN'])} common_merged={len(common_merged)} dart_renames={len(dart_rename_map)} dup_groups={len(dups)}")
        return 0

    # Write domain JSONs
    for loc in LOCALES:
        grouped: dict[str, dict[str, str]] = {}
        for k in sorted(msgs[loc].keys()):
            rel = domain_relpath_for_key(k, cfg)
            grouped.setdefault(rel, {})[k] = msgs[loc][k]
        for rel, d in grouped.items():
            fp = I18N_DIR / loc / rel
            fp.parent.mkdir(parents=True, exist_ok=True)
            fp.write_text(format_json(d, sort_keys=True), encoding="utf-8", newline="\n")

    # Write meta JSONs
    meta_grouped: dict[str, dict] = {}
    for k in sorted(meta.keys()):
        rel = domain_relpath_for_key(k, cfg)
        meta_grouped.setdefault(rel, {})[k] = meta[k]
    for rel, d in meta_grouped.items():
        fp = META_DIR / rel
        fp.parent.mkdir(parents=True, exist_ok=True)
        fp.write_text(format_json(d, sort_keys=True), encoding="utf-8", newline="\n")

    # Write .state hashes (all imported translations marked reviewed)
    for loc in LOCALES:
        if loc == "zh-CN":
            continue
        st = {k: sha12(msgs["zh-CN"][k]) for k in sorted(msgs["zh-CN"].keys()) if k in msgs[loc]}
        write_json(STATE_DIR / f"{loc}.json", st)

    # Write glossary.json
    gloss = _parse_glossary_md()
    if gloss:
        write_json(I18N_DIR / "glossary.json", gloss)

    # Write reports
    rep_dir = I18N_DIR / "reports"
    rep_dir.mkdir(parents=True, exist_ok=True)
    dlines = [
        "# 跨端同义重复候选报告（仅报告，未自动合并）",
        "",
        f"共发现 **{len(dups)}** 组 5 语种文本完全一致的重复键：",
        "",
    ]
    for grp in dups:
        zh = msgs["zh-CN"][grp[0]].replace("\n", "\\n")
        dlines.append(f"- `{zh}` → " + ", ".join(f"`{k}`" for k in grp))
    dlines.append("")
    (rep_dir / "duplicates.md").write_text("\n".join(dlines), encoding="utf-8", newline="\n")

    # Perform Dart getter renaming
    renamed_hits = 0
    skipped_suspicious: list[str] = []
    if dart_rename_map:
        alt = "|".join(re.escape(k) for k in sorted(dart_rename_map.keys(), key=len, reverse=True))
        pat = re.compile(r"\.(" + alt + r")\b")
        targets: list[Path] = []
        targets.extend(sorted(p for p in (ROOT / "mobile" / "lib").rglob("*.dart") if "/generated/" not in p.as_posix() and not p.name.endswith(".g.dart")))
        targets.extend(sorted((ROOT / "mobile" / "test").glob("*.dart")))

        for fp in targets:
            text = fp.read_text(encoding="utf-8")
            rel = fp.relative_to(ROOT).as_posix()
            file_changed = False

            def repl(m: re.Match[str]) -> str:
                nonlocal renamed_hits, file_changed
                old_g = m.group(1)
                start = max(0, m.start() - 160)
                ctx = text[start : m.start()]
                if ("AppLocalizations.of(" in ctx) or ("currentL10n" in ctx) or ("l10n" in ctx):
                    renamed_hits += 1
                    file_changed = True
                    return "." + dart_rename_map[old_g]
                line = text.count("\n", 0, m.start()) + 1
                skipped_suspicious.append(f"{rel}:{line}: .{old_g} (context: {ctx[-60:].strip()!r})")
                return m.group(0)

            new_text = pat.sub(repl, text)
            if file_changed and new_text != text:
                fp.write_text(new_text, encoding="utf-8", newline="\n")

    write_json(
        rep_dir / "migration_summary.json",
        {
            "totalKeys": len(msgs["zh-CN"]),
            "commonMerged": common_merged,
            "dartRenameMapCount": len(dart_rename_map),
            "dartRenamedHits": renamed_hits,
            "dartSkippedSuspicious": skipped_suspicious,
            "duplicateGroups": len(dups),
        },
    )
    # Save rename map for --verify
    write_json(rep_dir / "dart_rename_map.json", dart_rename_map)

    print(
        f"OK migrate_v2 — total={len(msgs['zh-CN'])} keys, "
        f"common_merged={len(common_merged)}, "
        f"dart_renames={len(dart_rename_map)} ({renamed_hits} hits, {len(skipped_suspicious)} skipped), "
        f"dups={len(dups)}"
    )
    return 0


# Keys intentionally updated after initial migration (e.g. system fallback changed zh-CN -> en).
POST_MIGRATION_UPDATED_KEYS = {
    "mobile.appearance.language_hint",
    "desktop.settings.appearance.language.desc",
}


def run_verify() -> int:
    proj = load_project()
    cfg = proj.config
    rep_dir = I18N_DIR / "reports"
    rename_map = json.loads((rep_dir / "dart_rename_map.json").read_text(encoding="utf-8"))
    errors: list[str] = []

    # 1. Verify Web JSON
    web_keys = [k for k in proj.all_source_keys() if "web" in proj.platforms_for_key(k)]
    web_map = {key_to_web(k, cfg): k for k in web_keys}
    for loc in LOCALES:
        old = json.loads((BACKUP_DIR / "src/core/internal/uisrv/web/i18n" / f"{loc}.json").read_text(encoding="utf-8"))
        for ok, ov in old.items():
            if ok not in web_map:
                errors.append(f"[web] {loc} 缺少旧键 '{ok}'")
                continue
            nk = web_map[ok]
            nv = proj.resolve_message(loc, nk)
            if nv != ov:
                # Allow documented common.x Flutter preference or intentional post-migration updates
                if not ok.startswith("common.") and nk not in POST_MIGRATION_UPDATED_KEYS:
                    errors.append(f"[web] {loc} 键 '{ok}' 值不一致: {nv!r} != {ov!r}")

    # 2. Verify Go JSON
    go_keys = [k for k in proj.all_source_keys() if "go" in proj.platforms_for_key(k)]
    for loc in LOCALES:
        old = json.loads((BACKUP_DIR / "src/core/internal/i18n/locales" / f"{loc}.json").read_text(encoding="utf-8"))
        for ok, ov in old.items():
            if ok not in go_keys:
                errors.append(f"[go] {loc} 缺少旧键 '{ok}'")
                continue
            nv = proj.resolve_message(loc, ok)
            if nv != ov:
                errors.append(f"[go] {loc} 键 '{ok}' 值不一致: {nv!r} != {ov!r}")

    # 3. Verify Flutter ARB
    fl_keys = [k for k in proj.all_source_keys() if "flutter" in proj.platforms_for_key(k)]
    fl_map = {key_to_dart_getter(k, cfg): k for k in fl_keys}
    for loc in LOCALES:
        old = json.loads((BACKUP_DIR / "mobile/lib/l10n" / FLUTTER_FILES[loc]).read_text(encoding="utf-8"))
        for ok, ov in old.items():
            if ok.startswith("@"):
                continue
            target_g = rename_map.get(ok, ok)
            if target_g not in fl_map:
                errors.append(f"[flutter] {loc} 缺少映射后键 '{ok}' -> '{target_g}'")
                continue
            nk = fl_map[target_g]
            nv = proj.resolve_message(loc, nk)
            if nv != ov and nk not in POST_MIGRATION_UPDATED_KEYS:
                errors.append(f"[flutter] {loc} 键 '{ok}' 值不一致: {nv!r} != {ov!r}")

    # 4. Verify Android strings.xml (roundtrip generated strings.xml against backup)
    for loc in LOCALES:
        old_p = BACKUP_DIR / "mobile/android/app/src/main/res" / ANDROID_DIRS[loc] / "strings.xml"
        new_p = ROOT / "mobile/android/app/src/main/res" / ANDROID_DIRS[loc] / "strings.xml"
        old_d = {e.attrib["name"]: "".join(e.itertext()) for e in ET.parse(old_p).getroot().findall("string")}
        new_d = {e.attrib["name"]: "".join(e.itertext()) for e in ET.parse(new_p).getroot().findall("string")}
        for ok, ov in old_d.items():
            if ok not in new_d:
                errors.append(f"[android] {loc} 缺少旧键 '{ok}'")
                continue
            had_args = bool(ANDROID_PH_RE.search(ov))
            o_un = _unescape_android(ov, had_args)
            n_un = _unescape_android(new_d[ok], had_args)
            if o_un != n_un:
                errors.append(f"[android] {loc} 键 '{ok}' 反转义值不一致: {n_un!r} != {o_un!r}")

    if errors:
        print("\n".join(errors[:40]), file=sys.stderr)
        print(f"[FAIL] migrate_v2 --verify 失败（共 {len(errors)} 处）", file=sys.stderr)
        return 1
    print("OK migrate_v2 --verify — 4 端词典与 20261219zd 备份逐项校验一致")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--verify", action="store_true")
    args = ap.parse_args()
    if args.verify:
        return run_verify()
    return run_migrate(dry_run=args.dry_run)


if __name__ == "__main__":
    raise SystemExit(main())
