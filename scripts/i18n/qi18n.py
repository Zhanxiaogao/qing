#!/usr/bin/env python3
"""qing unified i18n v2 CLI (stdlib only).

Subcommands:
  gen              Generate all platform catalogs/registries and tighten ratchet baseline.
  check [--strict] Validate source, ICU, drift, hardcoded ratchet, refs, and warnings.
  add              Add a key across all stable locales + meta + state, then run gen.
  set              Update a single message (changing source marks translations stale).
  rm               Remove a key from all locales, meta, and state, then run gen.
  stale            List translations whose source hash changed since last review.
  review           Mark stale translations as reviewed at current source hash.
  scan [--ratchet] Scan hardcoded CJK literals across all platforms.
  stats            Print coverage statistics per locale and platform.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

from i18n.emit import check_collisions, generate_all
from i18n.glossary import check_glossary
from i18n.icu import extract_params, validate_icu
from i18n.model import (
    I18N_DIR,
    META_DIR,
    ROOT,
    STATE_DIR,
    domain_relpath_for_key,
    format_json,
    load_project,
    sha12,
    validate_key_name,
    write_json,
)
from i18n.refs import check_refs
from i18n.scan import check_ratchet, scan_all, summary_by_platform


def _save_domain_map(path: Path, data: dict) -> None:
    if not data:
        if path.is_file():
            path.unlink()
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(format_json(data, sort_keys=True), encoding="utf-8", newline="\n")


def _load_json_dict(path: Path) -> dict:
    if not path.is_file():
        return {}
    return json.loads(path.read_text(encoding="utf-8"))


def _cmd_gen(_args: argparse.Namespace) -> int:
    proj = load_project()
    if proj.load_errors:
        print("\n".join(proj.load_errors), file=sys.stderr)
        return 1
    col_errs = check_collisions(proj)
    if col_errs:
        print("\n".join(col_errs), file=sys.stderr)
        return 1
    outputs = generate_all(proj)
    changed = 0
    for path, content in sorted(outputs.items()):
        old = path.read_text(encoding="utf-8") if path.is_file() else None
        if old != content:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8", newline="\n")
            changed += 1
    _errs, notices = check_ratchet(ratchet=True)
    for n in notices:
        print(n)
    print(f"OK qi18n gen — 写入 {changed}/{len(outputs)} 个生成产物")
    return 0


def _collect_stale(proj, locale_filter: str = "") -> list[tuple[str, str]]:
    stale: list[tuple[str, str]] = []
    src_msgs = proj.messages.get(proj.source, {})
    for entry in proj.locales:
        if entry.pseudo or entry.code == proj.source:
            continue
        if locale_filter and entry.code != locale_filter:
            continue
        st = proj.state.get(entry.code, {})
        cur = proj.messages.get(entry.code, {})
        for k in sorted(src_msgs.keys()):
            if k not in cur:
                continue
            cur_hash = sha12(src_msgs[k])
            if st.get(k) != cur_hash:
                stale.append((entry.code, k))
    return stale


def _cmd_check(args: argparse.Namespace) -> int:
    proj = load_project()
    errors: list[str] = list(proj.load_errors)
    warnings: list[str] = []

    src = proj.source
    src_msgs = proj.messages.get(src, {})
    src_keys = set(src_msgs.keys())

    # 1. Key naming & file placement & desc
    for k in sorted(src_keys):
        errors.extend(validate_key_name(k))
        ns = k.split(".", 1)[0]
        if ns not in proj.config.get("namespaces", {}):
            errors.append(f"[namespace] 未知命名空间 '{ns}'（键 '{k}'）")
        else:
            expected_rel = domain_relpath_for_key(k, proj.config)
            actual_rel = proj.key_files[src].get(k, "")
            if actual_rel != expected_rel:
                errors.append(f"[layout] 键 '{k}' 应位于 {expected_rel}，实际在 {actual_rel}")
        meta = proj.meta.get(k, {})
        if not meta.get("legacy") and not str(meta.get("desc", "")).strip():
            errors.append(f"[meta] 新增键 '{k}' 缺少必填 desc 说明")

    # 2. Coverage & ICU validation
    src_params: dict[str, set[str]] = {}
    for k, v in sorted(src_msgs.items()):
        if not v.strip():
            errors.append(f"[source] {src} 键 '{k}' 值为空")
        icu_errs = validate_icu(v)
        for ie in icu_errs:
            errors.append(f"[icu] {src} {k}: {ie}")
        if not icu_errs:
            src_params[k] = set(extract_params(v).keys())

    for entry in proj.locales:
        if entry.pseudo or entry.code == src:
            continue
        cur = proj.messages.get(entry.code, {})
        cur_keys = set(cur.keys())
        missing = sorted(src_keys - cur_keys)
        extra = sorted(cur_keys - src_keys)
        if missing:
            if entry.status == "stable":
                errors.append(f"[coverage] stable 语种 {entry.code} 缺少 {len(missing)} 个键: {', '.join(missing[:10])}")
            else:
                warnings.append(f"[coverage] beta 语种 {entry.code} 缺少 {len(missing)} 个键（按回退链兜底）")
        if extra:
            errors.append(f"[coverage] {entry.code} 多出未知键: {', '.join(extra[:10])}")
        for k in sorted(src_keys & cur_keys):
            v = cur[k]
            if not v.strip():
                errors.append(f"[source] {entry.code} 键 '{k}' 值为空")
            icu_errs = validate_icu(v)
            for ie in icu_errs:
                errors.append(f"[icu] {entry.code} {k}: {ie}")
            if not icu_errs and k in src_params:
                cp = set(extract_params(v).keys())
                if cp != src_params[k]:
                    errors.append(f"[icu] {entry.code} {k} 参数不一致: {sorted(cp)} != {sorted(src_params[k])}")

    # 3. Collisions & drift
    errors.extend(check_collisions(proj))
    outputs = generate_all(proj)
    for path, expected in sorted(outputs.items()):
        rel = path.relative_to(ROOT).as_posix()
        if not path.is_file():
            errors.append(f"[drift] 缺少生成产物 {rel}，请运行: python scripts/i18n/qi18n.py gen")
            continue
        actual = path.read_text(encoding="utf-8")
        if actual != expected:
            errors.append(f"[drift] 生成产物已过期 {rel}，请运行: python scripts/i18n/qi18n.py gen")

    # 4. Hardcoded ratchet
    h_errs, h_notices = check_ratchet(ratchet=False)
    errors.extend(h_errs)

    # 5. References & dead keys
    r_errs, r_warns = check_refs(proj)
    errors.extend(r_errs)
    warnings.extend(r_warns)

    # 6. Stale translations
    stale = _collect_stale(proj)
    for loc, k in stale[:50]:
        warnings.append(f"[stale] {loc} 键 '{k}' 的源文已变更，待复核")
    if len(stale) > 50:
        warnings.append(f"[stale] 另有 {len(stale) - 50} 条待复核译文（运行 qi18n stale 查看全部）")

    # 7. Glossary
    warnings.extend(check_glossary(proj))

    if args.strict:
        errors.extend(warnings)
        warnings = []

    if warnings:
        print(f"WARN qi18n check — {len(warnings)} 条告警（使用 --strict 升级为错误）：", file=sys.stderr)
        for w in warnings[:40]:
            print("  " + w, file=sys.stderr)
        if len(warnings) > 40:
            print(f"  ... 共 {len(warnings)} 条告警", file=sys.stderr)

    for n in h_notices[:10]:
        print(n)

    if errors:
        print("\n".join(errors), file=sys.stderr)
        print(f"\n[FAIL] qi18n check 失败（共 {len(errors)} 处错误）", file=sys.stderr)
        return 1

    print(
        f"OK check-i18n — 真源 {len(src_keys)} 键 × {len(proj.visible_locales())} 语种；"
        f"无漂移、无回流、引用合法（告警 {len(warnings)} 条）"
    )
    return 0


def _write_single_entry(proj, item: dict) -> list[str]:
    key = item["key"].strip()
    errs = validate_key_name(key)
    if errs:
        return errs
    desc = str(item.get("desc", "")).strip()
    if not desc:
        return [f"键 '{key}' 必须填写 desc"]
    rel = domain_relpath_for_key(key, proj.config)
    zh_val = str(item.get("zh-CN", "")).strip()
    if not zh_val:
        return [f"键 '{key}' 缺少 zh-CN 文案"]
    src_hash = sha12(zh_val)

    for entry in proj.locales:
        if entry.pseudo:
            continue
        val = str(item.get(entry.code, "")).strip()
        if not val:
            if entry.status == "stable":
                return [f"键 '{key}' 缺少 stable 语种 {entry.code} 文案"]
            continue
        fp = I18N_DIR / entry.code / rel
        d = _load_json_dict(fp)
        d[key] = val
        _save_domain_map(fp, d)
        if entry.code != proj.source:
            sp = STATE_DIR / f"{entry.code}.json"
            sd = _load_json_dict(sp)
            sd[key] = src_hash
            write_json(sp, sd)

    mp = META_DIR / rel
    md = _load_json_dict(mp)
    meta_entry: dict = {"desc": desc}
    if item.get("platforms"):
        meta_entry["platforms"] = list(item["platforms"])
    if item.get("types"):
        meta_entry["types"] = dict(item["types"])
    if item.get("args"):
        meta_entry["args"] = list(item["args"])
    if item.get("androidFormat"):
        meta_entry["androidFormat"] = dict(item["androidFormat"])
    if item.get("dynamic"):
        meta_entry["dynamic"] = True
    md[key] = meta_entry
    _save_domain_map(mp, md)
    return []


def _cmd_add(args: argparse.Namespace) -> int:
    proj = load_project()
    if args.batch:
        items = json.loads(Path(args.batch).read_text(encoding="utf-8"))
        for it in items:
            errs = _write_single_entry(proj, it)
            if errs:
                print("\n".join(errs), file=sys.stderr)
                return 1
        print(f"OK qi18n add --batch 写入 {len(items)} 键")
    else:
        item = {
            "key": args.key,
            "desc": args.desc,
            "zh-CN": args.zh,
            "zh-TW": args.zh_TW,
            "en": args.en,
            "ja": args.ja,
            "ko": args.ko,
        }
        if args.platforms:
            item["platforms"] = [p.strip() for p in args.platforms.split(",") if p.strip()]
        errs = _write_single_entry(proj, item)
        if errs:
            print("\n".join(errs), file=sys.stderr)
            return 1
        print(f"OK qi18n add {args.key}")
    return _cmd_gen(args)


def _cmd_set(args: argparse.Namespace) -> int:
    proj = load_project()
    loc = args.locale
    key = args.key
    val = args.text
    if loc not in proj.locale_map():
        print(f"未知语种: {loc}", file=sys.stderr)
        return 1
    rel = domain_relpath_for_key(key, proj.config)
    fp = I18N_DIR / loc / rel
    if not fp.is_file():
        print(f"未找到文件 {fp}", file=sys.stderr)
        return 1
    d = _load_json_dict(fp)
    if key not in d:
        print(f"键 '{key}' 不存在于 {loc}/{rel}", file=sys.stderr)
        return 1
    d[key] = val
    _save_domain_map(fp, d)
    if loc != proj.source:
        zh_val = proj.messages.get(proj.source, {}).get(key, "")
        if zh_val:
            sp = STATE_DIR / f"{loc}.json"
            sd = _load_json_dict(sp)
            sd[key] = sha12(zh_val)
            write_json(sp, sd)
    print(f"OK qi18n set {loc} {key}")
    return _cmd_gen(args)


def _cmd_rm(args: argparse.Namespace) -> int:
    proj = load_project()
    key = args.key
    rel = domain_relpath_for_key(key, proj.config)
    for entry in proj.locales:
        if entry.pseudo:
            continue
        fp = I18N_DIR / entry.code / rel
        if fp.is_file():
            d = _load_json_dict(fp)
            if d.pop(key, None) is not None:
                _save_domain_map(fp, d)
        sp = STATE_DIR / f"{entry.code}.json"
        if sp.is_file():
            sd = _load_json_dict(sp)
            if sd.pop(key, None) is not None:
                write_json(sp, sd)
    mp = META_DIR / rel
    if mp.is_file():
        md = _load_json_dict(mp)
        if md.pop(key, None) is not None:
            _save_domain_map(mp, md)
    print(f"OK qi18n rm {key}")
    return _cmd_gen(args)


def _cmd_stale(args: argparse.Namespace) -> int:
    proj = load_project()
    stale = _collect_stale(proj, args.locale or "")
    for loc, k in stale:
        print(f"{loc}\t{k}")
    print(f"共 {len(stale)} 条待复核译文")
    return 0


def _cmd_review(args: argparse.Namespace) -> int:
    proj = load_project()
    loc = args.locale
    if loc == proj.source or loc not in proj.locale_map():
        print(f"无效的目标语种: {loc}", file=sys.stderr)
        return 1
    src_msgs = proj.messages.get(proj.source, {})
    cur_msgs = proj.messages.get(loc, {})
    sp = STATE_DIR / f"{loc}.json"
    sd = _load_json_dict(sp)
    keys = sorted(cur_msgs.keys()) if args.all else list(args.keys)
    cnt = 0
    for k in keys:
        if k in src_msgs and k in cur_msgs:
            sd[k] = sha12(src_msgs[k])
            cnt += 1
    write_json(sp, sd)
    print(f"OK qi18n review {loc} — 已复核 {cnt} 条")
    return 0


def _cmd_scan(args: argparse.Namespace) -> int:
    counts, details = scan_all(detail=args.detail)
    by_plat = summary_by_platform(counts)
    print("平台汇总（含硬编码 CJK 的文件数 / 行数）：")
    for p, (fc, lc) in by_plat.items():
        print(f"  {p:<12} {fc:4d} 文件 / {lc:5d} 行")
    if args.detail:
        for d in details[:120]:
            print(d)
    errs, notices = check_ratchet(ratchet=args.ratchet)
    for n in notices:
        print(n)
    if errs:
        print("\n".join(errs), file=sys.stderr)
        return 1
    return 0


def _cmd_stats(_args: argparse.Namespace) -> int:
    proj = load_project()
    src_keys = proj.all_source_keys()
    total = len(src_keys)
    print(f"真源总键数（{proj.source}）: {total}")
    plat_counts = {"web": 0, "go": 0, "flutter": 0, "android": 0}
    ns_counts: dict[str, int] = {}
    for k in src_keys:
        ns = k.split(".", 1)[0]
        ns_counts[ns] = ns_counts.get(ns, 0) + 1
        for p in proj.platforms_for_key(k):
            plat_counts[p] += 1
    print("按平台分发键数:", plat_counts)
    print("按命名空间键数:", dict(sorted(ns_counts.items())))
    print("\n各语种覆盖率：")
    for code in proj.visible_locales():
        cur = len(proj.messages.get(code, {}))
        pct = (cur * 100.0 / total) if total else 100.0
        st = proj.effective_status(code)
        print(f"  {code:<6} {cur:4d}/{total} ({pct:5.1f}%)  status={st}")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(prog="qi18n", description="qing unified i18n v2 CLI")
    sub = parser.add_subparsers(dest="cmd", required=True)

    sub.add_parser("gen").set_defaults(fn=_cmd_gen)

    p_chk = sub.add_parser("check")
    p_chk.add_argument("--strict", action="store_true")
    p_chk.set_defaults(fn=_cmd_check)

    p_add = sub.add_parser("add")
    p_add.add_argument("key", nargs="?")
    p_add.add_argument("--zh", default="")
    p_add.add_argument("--zh-TW", dest="zh_TW", default="")
    p_add.add_argument("--en", default="")
    p_add.add_argument("--ja", default="")
    p_add.add_argument("--ko", default="")
    p_add.add_argument("--desc", default="")
    p_add.add_argument("--platforms", default="")
    p_add.add_argument("--batch", default="")
    p_add.set_defaults(fn=_cmd_add)

    p_set = sub.add_parser("set")
    p_set.add_argument("locale")
    p_set.add_argument("key")
    p_set.add_argument("text")
    p_set.set_defaults(fn=_cmd_set)

    p_rm = sub.add_parser("rm")
    p_rm.add_argument("key")
    p_rm.set_defaults(fn=_cmd_rm)

    p_st = sub.add_parser("stale")
    p_st.add_argument("--locale", default="")
    p_st.set_defaults(fn=_cmd_stale)

    p_rv = sub.add_parser("review")
    p_rv.add_argument("locale")
    p_rv.add_argument("--all", action="store_true")
    p_rv.add_argument("keys", nargs="*")
    p_rv.set_defaults(fn=_cmd_review)

    p_sc = sub.add_parser("scan")
    p_sc.add_argument("--ratchet", action="store_true")
    p_sc.add_argument("--detail", action="store_true")
    p_sc.set_defaults(fn=_cmd_scan)

    sub.add_parser("stats").set_defaults(fn=_cmd_stats)

    args = parser.parse_args()
    return args.fn(args)


if __name__ == "__main__":
    raise SystemExit(main())
