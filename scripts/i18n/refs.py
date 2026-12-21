"""Cross-platform i18n key reference validator & dead-key detector."""

from __future__ import annotations

from pathlib import Path
import re

from .model import (
    ROOT,
    I18nProject,
    key_to_android_name,
    key_to_dart_getter,
    key_to_go_const,
    key_to_web,
)

DART_REF_RE = re.compile(
    r"(?:AppLocalizations\.of\([^)]*\)\s*!|LocaleController\.currentL10n|currentL10n|\bl10n)\.([a-z][A-Za-z0-9]*)\b"
)
KT_REF_RE = re.compile(r"\bR\.string\.([a-zA-Z0-9_]+)\b")
WEB_T_RE = re.compile(r"""(?:window\.)?(?:QI18N\.)?\bt\(\s*['"]([a-z][a-z0-9_.]*)['"]""")
WEB_SETTIP_RE = re.compile(r"""\bQI18N\.setTip\(\s*[^,]+,\s*['"]([a-z][a-z0-9_.]*)['"]""")
WEB_T_START_RE = re.compile(r"""(?<![\w.])(?:window\.)?(?:QI18N\.)?\bt\(\s*""")


def _extract_first_arg(text: str, start: int) -> str:
    """Extract the first JS argument starting right after `t(` with balanced parens/quotes."""
    n = len(text)
    i = start
    depth = 0
    in_quote: str | None = None
    while i < n:
        ch = text[i]
        if in_quote:
            if ch == "\\":
                i += 2
                continue
            if ch == in_quote:
                in_quote = None
            i += 1
            continue
        if ch in ("'", '"', "`"):
            in_quote = ch
        elif ch in "([{":
            depth += 1
        elif ch in ")]}":
            if depth == 0:
                return text[start:i]
            depth -= 1
        elif ch == "," and depth == 0:
            return text[start:i]
        elif ch == ";" and depth == 0:
            return text[start:i]
        i += 1
    return text[start:min(n, start + 260)]
QUOTED_WEB_KEY_RE = re.compile(r"""['"]([a-z][a-z0-9_.]*)['"]""")
WEB_DATA_ATTR_RE = re.compile(
    r"""data-i18n(?:-(?:placeholder|tip|aria-label|html|title|setpane-title|setgroup|np-title))?\s*=\s*['"]([a-z][a-z0-9_.]*)['"]"""
)
GO_KEY_RE = re.compile(r"\bi18n\.(Key[A-Z][A-Za-z0-9]*)\b|\b(Key[A-Z][A-Za-z0-9]*)\b")
GO_LITERAL_KEY_RE = re.compile(r"""\bi18n\.(?:T|ErrorPayload)\(\s*[^,]+,\s*(?:[^,]+,\s*)?["']([a-z][a-z0-9_.]*)["']""")
GO_T_LIT_RE = re.compile(r"""\bi18n\.(?:T\(\s*[^,]+,\s*|TActive\(\s*)["']([^"']+)["']""")
GO_ERR_LIT_RE = re.compile(r"""\bi18n\.ErrorPayload\(\s*[^,]+,\s*[^,]+,\s*["']([^"']+)["']""")


def check_refs(project: I18nProject) -> tuple[list[str], list[str]]:
    """Return (errors, warnings)."""
    errors: list[str] = []
    warnings: list[str] = []

    cfg = project.config
    expected_dart: dict[str, str] = {}
    expected_android: dict[str, str] = {}
    expected_web: dict[str, str] = {}
    expected_go: dict[str, str] = {}

    for key in project.all_source_keys():
        plats = project.platforms_for_key(key)
        if "flutter" in plats:
            expected_dart[key_to_dart_getter(key, cfg)] = key
        if "android" in plats:
            expected_android[key_to_android_name(key, cfg)] = key
        if "web" in plats:
            expected_web[key_to_web(key, cfg)] = key
        if "go" in plats:
            expected_go[key_to_go_const(key)] = key

    used_keys: set[str] = set()

    # 1. Dart references
    mobile_lib = ROOT / "mobile" / "lib"
    if mobile_lib.is_dir():
        for fp in sorted(mobile_lib.rglob("*.dart")):
            if "/generated/" in fp.as_posix() or fp.name.endswith(".g.dart"):
                continue
            rel = fp.relative_to(ROOT).as_posix()
            text = fp.read_text(encoding="utf-8", errors="replace")
            for m in DART_REF_RE.finditer(text):
                getter = m.group(1)
                if getter in ("localeName",):
                    continue
                if getter in expected_dart:
                    used_keys.add(expected_dart[getter])
                else:
                    line = text.count("\n", 0, m.start()) + 1
                    errors.append(f"[refs] {rel}:{line} 引用了未知 Dart 键 '.{getter}'")

    # 2. Kotlin references
    kt_dir = ROOT / "mobile" / "android" / "app" / "src" / "main" / "kotlin"
    if kt_dir.is_dir():
        for fp in sorted(kt_dir.rglob("*.kt")):
            rel = fp.relative_to(ROOT).as_posix()
            text = fp.read_text(encoding="utf-8", errors="replace")
            for m in KT_REF_RE.finditer(text):
                name = m.group(1)
                if name in expected_android:
                    used_keys.add(expected_android[name])
                else:
                    line = text.count("\n", 0, m.start()) + 1
                    errors.append(f"[refs] {rel}:{line} 引用了未知 Android 资源 'R.string.{name}'")

    # 3. Web references (Svelte/TS + legacy JS + index.html)
    web_files: list[Path] = []
    fe_src = ROOT / "frontend" / "src"
    if fe_src.is_dir():
        web_files.extend(sorted(p for p in fe_src.rglob("*") if p.suffix in (".svelte", ".ts") and not p.name.endswith(".gen.ts")))
    legacy_js = ROOT / "src" / "core" / "internal" / "uisrv" / "web" / "js"
    if legacy_js.is_dir():
        web_files.extend(sorted(legacy_js.rglob("*.js")))
    for extra_name in ("index.html", "mobile_cert.html", "rest.js", "detail.js"):
        extra_fp = ROOT / "src" / "core" / "internal" / "uisrv" / extra_name
        if extra_fp.is_file():
            web_files.append(extra_fp)

    for fp in web_files:
        rel = fp.relative_to(ROOT).as_posix()
        text = fp.read_text(encoding="utf-8", errors="replace")
        for m in WEB_T_RE.finditer(text):
            wk = m.group(1)
            if wk in expected_web:
                used_keys.add(expected_web[wk])
            else:
                line = text.count("\n", 0, m.start()) + 1
                errors.append(f"[refs] {rel}:{line} 引用了未知 Web 键 '{wk}'")
        for m in WEB_SETTIP_RE.finditer(text):
            wk = m.group(1)
            if wk in expected_web:
                used_keys.add(expected_web[wk])
            else:
                line = text.count("\n", 0, m.start()) + 1
                errors.append(f"[refs] {rel}:{line} QI18N.setTip 引用了未知 Web 键 '{wk}'")
        for m in WEB_T_START_RE.finditer(text):
            key_expr = _extract_first_arg(text, m.end())
            line = text.count("\n", 0, m.start()) + 1
            for km in QUOTED_WEB_KEY_RE.finditer(key_expr):
                wk = km.group(1)
                if wk in expected_web:
                    used_keys.add(expected_web[wk])
                elif "." in wk and not re.search(
                    r"\.(?:js|css|json|html|png|svg|ico|pem|crt|cer|p12|pfx|har|txt|zip|exe|com|org|net|io)$",
                    wk,
                ):
                    errors.append(
                        f"[refs] {rel}:{line} 复合 t() 引用了未知或未分发到 Web 的键 '{wk}'"
                    )
        for m in WEB_DATA_ATTR_RE.finditer(text):
            wk = m.group(1)
            if wk in expected_web:
                used_keys.add(expected_web[wk])
            else:
                line = text.count("\n", 0, m.start()) + 1
                errors.append(f"[refs] {rel}:{line} data-i18n 引用了未知 Web 键 '{wk}'")

    # 4. Go references + forbid raw string literal keys in i18n.T / ErrorPayload
    src_dir = ROOT / "src"
    if src_dir.is_dir():
        for fp in sorted(src_dir.rglob("*.go")):
            if fp.name.endswith("_gen.go") or fp.name.endswith("_test.go"):
                continue
            rel = fp.relative_to(ROOT).as_posix()
            text = fp.read_text(encoding="utf-8", errors="replace")
            for m in GO_T_LIT_RE.finditer(text):
                line = text.count("\n", 0, m.start()) + 1
                errors.append(f"[refs] {rel}:{line} i18n.T() 禁止使用字符串字面量键 '{m.group(1)}'，请使用 i18n.KeyXxx 常量")
            for m in GO_ERR_LIT_RE.finditer(text):
                line = text.count("\n", 0, m.start()) + 1
                errors.append(f"[refs] {rel}:{line} i18n.ErrorPayload() 禁止使用字符串字面量键 '{m.group(1)}'，请使用 i18n.KeyXxx 常量")
            for m in GO_KEY_RE.finditer(text):
                cname = m.group(1) or m.group(2)
                if cname in expected_go:
                    used_keys.add(expected_go[cname])
                elif m.group(1):  # explicit i18n.KeyXxx
                    line = text.count("\n", 0, m.start()) + 1
                    errors.append(f"[refs] {rel}:{line} 引用了未知 Go 常量 'i18n.{cname}'")

    # 5. Dead-key warnings
    for key in project.all_source_keys():
        if key in used_keys:
            continue
        meta = project.meta.get(key, {})
        if meta.get("dynamic"):
            continue
        warnings.append(f"[dead-key] 键 '{key}' 未检测到任何平台代码引用（如为动态拼接请标记 dynamic: true）")

    return errors, warnings
