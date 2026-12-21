#!/usr/bin/env python3
"""生成并校验跨端静态更新清单 latest.json（发布至 release-meta 分支与 GitHub Pages）。

用法：
  python3 scripts/gen-release-meta.py --tag v1.2.0 --assets-dir release-assets --notes-file release-notes.md --out latest.json
  python3 scripts/gen-release-meta.py --check latest.json
"""

from __future__ import annotations

import argparse
import datetime
import hashlib
import ipaddress
import json
import re
import sys
import urllib.parse
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

REPO_OWNER = "qover12"
REPO_NAME = "qing"
GITHUB_BASE = f"https://github.com/{REPO_OWNER}/{REPO_NAME}"

DEFAULT_MIRRORS = [
    "https://ghfast.top/",
    "https://gh-proxy.com/",
    "https://ghproxy.net/",
]

SEMVER_TAG_RE = re.compile(r"^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$")
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
CHECKSUM_LINE_RE = re.compile(r"^\s*([0-9a-fA-F]{64})\s+\*?(.+?)\s*$")
PACKAGE_EXTS = (
    ".zip",
    ".exe",
    ".msi",
    ".dmg",
    ".pkg",
    ".apk",
    ".aab",
    ".tar.gz",
    ".tgz",
    ".tar.xz",
    ".deb",
    ".rpm",
    ".appimage",
)


def is_safe_https_url(raw: str) -> bool:
    u = urllib.parse.urlparse(raw.strip())
    if u.scheme != "https" or not u.hostname:
        return False
    host = u.hostname.lower().strip("[]")
    if host in ("localhost",) or host.endswith(".localhost") or host.endswith(".local"):
        return False
    try:
        ip = ipaddress.ip_address(host)
        if ip.is_loopback or ip.is_private or ip.is_link_local or ip.is_unspecified:
            return False
    except ValueError:
        pass
    return True


def normalize_mirror(raw: str) -> str:
    s = raw.strip()
    if not s:
        return ""
    if not s.endswith("/"):
        s += "/"
    return s


def file_sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        while True:
            chunk = f.read(65536)
            if not chunk:
                break
            h.update(chunk)
    return h.hexdigest().lower()


def parse_checksums_file(path: Path) -> dict[str, str]:
    out: dict[str, str] = {}
    if not path.is_file():
        return out
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        m = CHECKSUM_LINE_RE.match(line)
        if not m:
            continue
        digest = m.group(1).lower()
        name = Path(m.group(2).strip()).name
        if name:
            out[name] = digest
    return out


def is_package_file(name: str) -> bool:
    low = name.lower()
    return any(low.endswith(ext) for ext in PACKAGE_EXTS)


def build_manifest(
    tag: str,
    assets_dir: Path,
    notes: str,
    published_at: str,
    checksums_path: Path | None,
    cn_map_path: Path | None,
    mirrors: list[str],
) -> dict:
    checksums = parse_checksums_file(checksums_path) if checksums_path else {}
    cn_releases_url = ""
    cn_assets: dict[str, list[str]] = {}
    if cn_map_path and cn_map_path.is_file():
        raw_cn = json.loads(cn_map_path.read_text(encoding="utf-8"))
        cn_releases_url = str(raw_cn.get("cnReleasesUrl") or "").strip()
        raw_assets = raw_cn.get("assets")
        if isinstance(raw_assets, dict):
            for k, v in raw_assets.items():
                if isinstance(v, list):
                    urls = [str(u).strip() for u in v if isinstance(u, str) and is_safe_https_url(u)]
                    if urls:
                        cn_assets[str(k)] = urls

    norm_mirrors: list[str] = []
    seen_m: set[str] = set()
    for m in mirrors:
        nm = normalize_mirror(m)
        if nm and nm not in seen_m and is_safe_https_url(nm):
            seen_m.add(nm)
            norm_mirrors.append(nm)

    enc_tag = urllib.parse.quote(tag, safe="")
    assets_list: list[dict] = []
    for fp in sorted(p for p in assets_dir.iterdir() if p.is_file()):
        name = fp.name
        if name == "latest.json":
            continue
        digest = checksums.get(name) or file_sha256(fp)
        enc_name = urllib.parse.quote(name, safe="")
        item: dict = {
            "name": name,
            "size": fp.stat().st_size,
            "sha256": digest,
            "githubUrl": f"{GITHUB_BASE}/releases/download/{enc_tag}/{enc_name}",
        }
        if name in cn_assets:
            item["cnUrls"] = cn_assets[name]
        assets_list.append(item)

    manifest: dict = {
        "schemaVersion": 1,
        "tag": tag,
        "name": f"{REPO_NAME} {tag}",
        "publishedAt": published_at,
        "notes": notes.strip(),
        "htmlUrl": f"{GITHUB_BASE}/releases/tag/{enc_tag}",
        "releasesUrl": f"{GITHUB_BASE}/releases",
        "mirrors": norm_mirrors,
        "assets": assets_list,
    }
    if cn_releases_url and is_safe_https_url(cn_releases_url):
        manifest["cnReleasesUrl"] = cn_releases_url
    return manifest


def validate_manifest(data: dict) -> list[str]:
    errors: list[str] = []
    if not isinstance(data, dict):
        return ["latest.json 根节点必须为对象"]
    if data.get("schemaVersion") != 1:
        errors.append(f"schemaVersion 必须为 1，实际为 {data.get('schemaVersion')!r}")
    tag = str(data.get("tag") or "").strip()
    if not SEMVER_TAG_RE.match(tag):
        errors.append(f"tag 格式非法：{tag!r}")
    for key in ("htmlUrl", "releasesUrl"):
        val = str(data.get(key) or "").strip()
        if not is_safe_https_url(val):
            errors.append(f"{key} 必须为安全 HTTPS 地址：{val!r}")
    cn_rel = str(data.get("cnReleasesUrl") or "").strip()
    if cn_rel and not is_safe_https_url(cn_rel):
        errors.append(f"cnReleasesUrl 必须为安全 HTTPS 地址：{cn_rel!r}")

    mirrors = data.get("mirrors")
    if not isinstance(mirrors, list):
        errors.append("mirrors 必须为数组")
    else:
        for m in mirrors:
            if not isinstance(m, str) or not is_safe_https_url(m) or not m.endswith("/"):
                errors.append(f"mirror 前缀非法（须为以 / 结尾的安全 HTTPS 地址）：{m!r}")

    assets = data.get("assets")
    if not isinstance(assets, list) or not assets:
        errors.append("assets 必须为非空数组")
    else:
        seen_names: set[str] = set()
        for idx, item in enumerate(assets):
            if not isinstance(item, dict):
                errors.append(f"assets[{idx}] 必须为对象")
                continue
            name = str(item.get("name") or "").strip()
            if not name:
                errors.append(f"assets[{idx}] 缺少 name")
                continue
            if name in seen_names:
                errors.append(f"assets 存在重复文件名：{name}")
            seen_names.add(name)

            gh_url = str(item.get("githubUrl") or "").strip()
            if not is_safe_https_url(gh_url):
                errors.append(f"assets[{name}].githubUrl 非法：{gh_url!r}")

            sha = str(item.get("sha256") or "").strip().lower()
            if is_package_file(name) and not SHA256_RE.match(sha):
                errors.append(f"安装包 {name} 缺少合法 64 位小写 SHA256：{sha!r}")
            elif sha and not SHA256_RE.match(sha):
                errors.append(f"assets[{name}].sha256 格式非法：{sha!r}")

            cn_urls = item.get("cnUrls")
            if cn_urls is not None:
                if not isinstance(cn_urls, list):
                    errors.append(f"assets[{name}].cnUrls 必须为数组")
                else:
                    for u in cn_urls:
                        if not isinstance(u, str) or not is_safe_https_url(u):
                            errors.append(f"assets[{name}].cnUrls 包含非法地址：{u!r}")
    return errors


def main() -> int:
    ap = argparse.ArgumentParser(description="生成与校验 latest.json 静态更新清单")
    ap.add_argument("--check", default="", help="校验已有 latest.json 文件路径")
    ap.add_argument("--tag", default="", help="发布 Tag（例如 v1.2.0）")
    ap.add_argument("--assets-dir", default="", help="Release 产物目录")
    ap.add_argument("--notes-file", default="", help="Release 更新说明 Markdown 路径")
    ap.add_argument("--checksums", default="", help="SHA256SUMS.txt 路径（可选）")
    ap.add_argument("--cn-map", default="", help="sync-cnb-release.py 输出的映射 JSON（可选）")
    ap.add_argument("--published-at", default="", help="ISO8601 发布时间（默认当前 UTC）")
    ap.add_argument("--mirror", action="append", default=[], help="自定义公益反代前缀（可重复传参）")
    ap.add_argument("--out", default="", help="输出 latest.json 路径")
    args = ap.parse_args()

    if args.check:
        p = Path(args.check)
        if not p.is_file():
            print(f"文件不存在：{p}", file=sys.stderr)
            return 1
        try:
            data = json.loads(p.read_text(encoding="utf-8"))
        except Exception as exc:
            print(f"JSON 解析失败：{exc}", file=sys.stderr)
            return 1
        errs = validate_manifest(data)
        if errs:
            print(f"latest.json 校验失败（共 {len(errs)} 项）：", file=sys.stderr)
            for e in errs:
                print(f"  - {e}", file=sys.stderr)
            return 1
        print(f"latest.json 校验通过（tag={data.get('tag')}，assets={len(data.get('assets', []))}）")
        return 0

    tag = args.tag.strip()
    if not SEMVER_TAG_RE.match(tag):
        print(f"--tag 格式非法（期望 vX.Y.Z）：{tag!r}", file=sys.stderr)
        return 2
    assets_dir = Path(args.assets_dir)
    if not args.assets_dir or not assets_dir.is_dir():
        print(f"--assets-dir 不存在：{args.assets_dir!r}", file=sys.stderr)
        return 2
    if not args.out:
        print("必须指定 --out <latest.json 路径>", file=sys.stderr)
        return 2

    notes = ""
    if args.notes_file and Path(args.notes_file).is_file():
        notes = Path(args.notes_file).read_text(encoding="utf-8", errors="replace")

    published_at = args.published_at.strip() or (
        datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    )
    mirrors = args.mirror if args.mirror else list(DEFAULT_MIRRORS)
    manifest = build_manifest(
        tag=tag,
        assets_dir=assets_dir,
        notes=notes,
        published_at=published_at,
        checksums_path=Path(args.checksums) if args.checksums else None,
        cn_map_path=Path(args.cn_map) if args.cn_map else None,
        mirrors=mirrors,
    )
    errs = validate_manifest(manifest)
    if errs:
        print(f"生成的 latest.json 校验失败（共 {len(errs)} 项）：", file=sys.stderr)
        for e in errs:
            print(f"  - {e}", file=sys.stderr)
        return 1

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
        newline="\n",
    )
    print(f"已生成静态更新清单：{out_path}（tag={tag}，assets={len(manifest['assets'])}）")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
