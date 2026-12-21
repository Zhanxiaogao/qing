#!/usr/bin/env python3
"""校验版本一致性与更新说明规范，并组装 GitHub Release 正文。

用法：
  python3 scripts/release-notes.py --check [--tag v1.0.0]
  python3 scripts/release-notes.py --build [--tag v1.0.0] --out release-notes.md
  python3 scripts/release-notes.py --preview [--tag v1.0.0]
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

ROOT = Path(__file__).resolve().parent.parent
VERSION_FILE = ROOT / "VERSION"
CHANGELOG_FILE = ROOT / "CHANGELOG.md"
FOOTER_FILE = ROOT / ".github" / "release-notes-footer.md"
APP_RC_FILE = ROOT / "src" / "assets" / "app.rc"
PUBSPEC_FILE = ROOT / "mobile" / "pubspec.yaml"
ANDROID_LOCAL_PROPS_FILE = ROOT / "mobile" / "android" / "local.properties"
SITE_INDEX_FILE = ROOT / "site" / "index.html"

REPO_URL = "https://github.com/qover12/qing"
MAX_NOTES_CHARS = 16000

SEMVER_TAG_RE = re.compile(r"^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$")
CHANGELOG_HEADING_RE = re.compile(r"^##\s+\[([^\]]+)\](?:\s*-\s*(.+))?\s*$")
FENCE_RE = re.compile(r"^[ \t]*```")
RAW_HTML_RE = re.compile(r"<!--|</?[A-Za-z][A-Za-z0-9-]*(\s[^>]*)?/?>")
MD_IMAGE_RE = re.compile(r"!\[[^\]]*\]\([^)]+\)")
MD_LINK_RE = re.compile(r"\[([^\]]+)\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)")
UNSAFE_SCHEME_RE = re.compile(r"\b(?:javascript|vbscript|data):", re.I)


def read_version_file() -> tuple[str, tuple[int, int, int], list[str]]:
    errors: list[str] = []
    if not VERSION_FILE.is_file():
        return "", (0, 0, 0), [f"缺少版本真相源文件：{VERSION_FILE.relative_to(ROOT)}"]
    raw = ""
    for line in VERSION_FILE.read_text(encoding="utf-8").splitlines():
        s = line.strip()
        if s and not s.startswith("#"):
            raw = s
            break
    m = SEMVER_TAG_RE.match(raw)
    if not m:
        errors.append(f"VERSION 格式不合法（期望 vX.Y.Z）：{raw!r}")
        return raw, (0, 0, 0), errors
    nums = (int(m.group(1)), int(m.group(2)), int(m.group(3)))
    return raw, nums, errors


def check_multi_platform_versions(tag: str, nums: tuple[int, int, int]) -> list[str]:
    errors: list[str] = []
    major, minor, patch = nums
    ver_plain = f"{major}.{minor}.{patch}"
    rc_comma = f"{major},{minor},{patch},0"
    rc_dot = f"{major}.{minor}.{patch}.0"

    if APP_RC_FILE.is_file():
        rc_text = APP_RC_FILE.read_text(encoding="utf-8", errors="replace")
        for key in ("FILEVERSION", "PRODUCTVERSION"):
            m = re.search(rf"^\s*{key}\s+([0-9,\s]+)$", rc_text, re.M)
            got = re.sub(r"\s+", "", m.group(1)) if m else ""
            if got != rc_comma:
                errors.append(
                    f"src/assets/app.rc 的 {key} 为 {got!r}，与 {tag} 期望的 {rc_comma!r} 不一致"
                )
        for key in ("FileVersion", "ProductVersion"):
            m = re.search(rf'VALUE\s+"{key}",\s*L"([^"]+)"', rc_text)
            got = m.group(1) if m else ""
            if got != rc_dot:
                errors.append(
                    f'src/assets/app.rc 的 "{key}" 为 {got!r}，与 {tag} 期望的 {rc_dot!r} 不一致'
                )
    else:
        errors.append("缺少 src/assets/app.rc，无法校验 Windows 版本资源")

    if PUBSPEC_FILE.is_file():
        pub_text = PUBSPEC_FILE.read_text(encoding="utf-8", errors="replace")
        m = re.search(r"^\s*version:\s*([0-9]+\.[0-9]+\.[0-9]+)(?:[-+][^\s#]+)?", pub_text, re.M)
        got = m.group(1) if m else ""
        if got != ver_plain:
            errors.append(
                f"mobile/pubspec.yaml 的 version 为 {got!r}，与 {tag} 期望的 {ver_plain!r} 不一致"
            )
    else:
        errors.append("缺少 mobile/pubspec.yaml，无法校验 Android 版本号")

    # 本地开发环境存在 local.properties 时，拦住过期的 flutter.versionName 缓存，避免本地打错版本号。
    if ANDROID_LOCAL_PROPS_FILE.is_file():
        lp_text = ANDROID_LOCAL_PROPS_FILE.read_text(encoding="utf-8", errors="replace")
        m = re.search(r"^\s*flutter\.versionName\s*=\s*([^\s#]+)", lp_text, re.M)
        if m:
            got = m.group(1).strip().lstrip("vV")
            got_base = got.split("-", 1)[0]
            if got_base != ver_plain:
                errors.append(
                    f"mobile/android/local.properties 的 flutter.versionName 为 {got!r}，"
                    f"与 {tag} 期望的 {ver_plain!r} 不一致（请同步或运行 scripts/build-android-apk.ps1）"
                )

    if SITE_INDEX_FILE.is_file():
        site_text = SITE_INDEX_FILE.read_text(encoding="utf-8", errors="replace")
        m = re.search(r'id="navVersion"[^>]*>\s*(v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)\s*<', site_text)
        if m:
            got_site = m.group(1).strip()
            if got_site != tag:
                errors.append(
                    f"site/index.html 的默认版本号为 {got_site!r}，与 {tag} 不一致"
                )

    return errors


def extract_changelog_section(ver_without_v: str) -> tuple[str, str | None, list[str]]:
    errors: list[str] = []
    if not CHANGELOG_FILE.is_file():
        return "", None, ["缺少 CHANGELOG.md"]

    lines = CHANGELOG_FILE.read_text(encoding="utf-8").replace("\r\n", "\n").split("\n")
    sections: list[tuple[str, int, int]] = []
    for idx, line in enumerate(lines):
        m = CHANGELOG_HEADING_RE.match(line)
        if m:
            if sections:
                prev_ver, prev_start, _ = sections[-1]
                sections[-1] = (prev_ver, prev_start, idx)
            sections.append((m.group(1).strip(), idx, len(lines)))

    target_idx = -1
    for i, (sec_ver, _, _) in enumerate(sections):
        if sec_ver.lstrip("vV") == ver_without_v:
            target_idx = i
            break

    if target_idx < 0:
        errors.append(f"CHANGELOG.md 中未找到 `## [{ver_without_v}]` 版本段落")
        return "", None, errors

    _, start, end = sections[target_idx]
    body_lines = lines[start + 1 : end]
    while body_lines and not body_lines[0].strip():
        body_lines.pop(0)
    while body_lines and not body_lines[-1].strip():
        body_lines.pop()
    body = "\n".join(body_lines)

    has_substance = any(
        re.match(r"^\s*[-*+]\s+\S+", ln) or (ln.strip() and not ln.strip().startswith("#"))
        for ln in body_lines
    )
    if not body.strip() or not has_substance:
        errors.append(f"CHANGELOG.md 的 `## [{ver_without_v}]` 段落缺少实质更新内容")

    prev_ver: str | None = None
    for sec_ver, _, _ in sections[target_idx + 1 :]:
        cand = sec_ver.lstrip("vV")
        if SEMVER_TAG_RE.match("v" + cand):
            prev_ver = "v" + cand
            break

    return body, prev_ver, errors


def strip_inline_code(line: str) -> str:
    return re.sub(r"`[^`]*`", "", line)


def validate_markdown(text: str, label: str) -> list[str]:
    """按应用内安全 Markdown 渲染器能力边界校验正文格式。"""
    errors: list[str] = []
    lines = text.replace("\r\n", "\n").split("\n")
    in_fence = False
    fence_open_line = 0

    for lineno, line in enumerate(lines, start=1):
        if FENCE_RE.match(line):
            if not in_fence:
                in_fence = True
                fence_open_line = lineno
            else:
                in_fence = False
            continue
        if in_fence:
            continue

        if re.match(r"^#\s+", line):
            errors.append(f"{label}:{lineno}: 禁止在更新说明正文使用一级标题 `# `，请改用 `##` 或 `###`")

        plain = strip_inline_code(line)
        if MD_IMAGE_RE.search(plain):
            errors.append(f"{label}:{lineno}: 禁止在更新说明中内联 Markdown 图片（客户端渲染器出于安全与体积限制不展示图片）")

        if RAW_HTML_RE.search(plain):
            errors.append(f"{label}:{lineno}: 禁止使用原始 HTML 标签或注释（请改用纯 Markdown 语法）")

        if UNSAFE_SCHEME_RE.search(plain):
            errors.append(f"{label}:{lineno}: 检测到不允许的 URI 协议（javascript:/data:/vbscript:）")

        for m in MD_LINK_RE.finditer(plain):
            href = m.group(2).strip()
            if not re.match(r"^(?:https?://|mailto:)", href, re.I):
                errors.append(f"{label}:{lineno}: Markdown 链接协议不受支持：{href!r}（仅允许 http/https/mailto）")

    if in_fence:
        errors.append(f"{label}:{fence_open_line}: 围栏代码块（```）未闭合")

    if len(text) > MAX_NOTES_CHARS:
        errors.append(f"{label}: 更新说明总长度为 {len(text)} 字符，超过上限 {MAX_NOTES_CHARS}")

    return errors


def assemble_release_notes(tag: str, changelog_body: str, prev_tag: str | None) -> tuple[str, list[str]]:
    errors: list[str] = []
    if not FOOTER_FILE.is_file():
        return "", [f"缺少更新说明固定附录模板：{FOOTER_FILE.relative_to(ROOT)}"]
    footer = FOOTER_FILE.read_text(encoding="utf-8").replace("\r\n", "\n").strip()
    if not footer:
        errors.append(f"{FOOTER_FILE.relative_to(ROOT)} 内容为空")

    ver_plain = tag.lstrip("vV")
    parts = [f"## 更新内容（{tag}）\n\n{changelog_body.strip()}"]
    if footer:
        parts.append(footer)
    if prev_tag:
        parts.append(f"**Full Changelog**: {REPO_URL}/compare/{prev_tag}...{tag}")
    else:
        parts.append(f"**Full Changelog**: {REPO_URL}/commits/{tag}")

    assembled = "\n\n".join(parts) + "\n"
    errors.extend(validate_markdown(changelog_body, f"CHANGELOG.md[{ver_plain}]"))
    errors.extend(validate_markdown(footer, str(FOOTER_FILE.relative_to(ROOT))))
    errors.extend(validate_markdown(assembled, "assembled-release-notes"))
    return assembled, errors


def main() -> int:
    ap = argparse.ArgumentParser(description="校验版本与更新说明约束，并生成 Release 正文")
    ap.add_argument("--tag", default="", help="待校验/构建的发布 Tag（如 v1.0.0），默认取 VERSION")
    ap.add_argument("--check", action="store_true", help="仅执行门禁校验，不写输出文件")
    ap.add_argument("--build", action="store_true", help="校验通过后输出最终 Release 正文")
    ap.add_argument("--preview", action="store_true", help="校验通过后在标准输出打印最终 Release 正文")
    ap.add_argument("--out", default="", help="--build 输出文件路径")
    args = ap.parse_args()

    if not (args.check or args.build or args.preview):
        args.check = True

    errors: list[str] = []
    file_ver, nums, ver_errs = read_version_file()
    errors.extend(ver_errs)

    tag = args.tag.strip() or file_ver
    if not SEMVER_TAG_RE.match(tag):
        errors.append(f"发布 Tag 格式不合法（期望 vX.Y.Z）：{tag!r}")
    elif file_ver and tag != file_ver:
        errors.append(f"发布 Tag {tag!r} 与 VERSION 文件 {file_ver!r} 不一致")

    if not ver_errs and SEMVER_TAG_RE.match(tag):
        errors.extend(check_multi_platform_versions(tag, nums))

    ver_plain = tag.lstrip("vV")
    changelog_body, prev_tag, cl_errs = extract_changelog_section(ver_plain)
    errors.extend(cl_errs)

    assembled = ""
    if not cl_errs:
        assembled, md_errs = assemble_release_notes(tag, changelog_body, prev_tag)
        errors.extend(md_errs)

    if errors:
        print(f"release-notes 校验失败（共 {len(errors)} 项）：", file=sys.stderr)
        for item in errors:
            print(f"  - {item}", file=sys.stderr)
        return 1

    if args.build:
        if not args.out:
            print("--build 必须指定 --out <文件路径>", file=sys.stderr)
            return 2
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(assembled, encoding="utf-8", newline="\n")
        print(f"已生成 Release 更新说明：{out_path}（{len(assembled)} 字符，tag={tag}）")
    elif args.preview:
        print(assembled, end="")
    else:
        print(f"release-notes 校验通过（tag={tag}，字符数={len(assembled)}，前序版本={prev_tag or '无'}）")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
