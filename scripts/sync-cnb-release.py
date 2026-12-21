#!/usr/bin/env python3
"""可选将 GitHub Release 产物同步至 CNB.cool，生成国内直链映射文件。

当未配置 CNB_TOKEN 或 CNB_REPO 时静默跳过并写出空映射，避免阻断主发版流程。
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

CNB_API_BASE = "https://api.cnb.cool"
CNB_WEB_BASE = "https://cnb.cool"
DEFAULT_TIMEOUT = 60
MAX_RETRIES = 3


def _cnb_request(
    method: str,
    url: str,
    token: str,
    body: dict | bytes | None = None,
    content_type: str = "application/json",
    timeout: int = DEFAULT_TIMEOUT,
    use_auth: bool = True,
) -> tuple[int, bytes]:
    data: bytes | None = None
    headers = {
        "Accept": "application/vnd.cnb.api+json",
        "User-Agent": "qing-release-sync",
    }
    if use_auth and token:
        headers["Authorization"] = f"Bearer {token}"
    if isinstance(body, dict):
        data = json.dumps(body, ensure_ascii=False).encode("utf-8")
        headers["Content-Type"] = "application/json"
    elif isinstance(body, (bytes, bytearray)):
        data = bytes(body)
        if content_type:
            headers["Content-Type"] = content_type

    last_err: Exception | None = None
    for attempt in range(1, MAX_RETRIES + 1):
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return resp.status, resp.read()
        except urllib.error.HTTPError as e:
            err_body = e.read()
            if e.code < 500 and e.code != 429:
                return e.code, err_body
            last_err = RuntimeError(f"HTTP {e.code}: {err_body.decode('utf-8', 'replace')[:300]}")
        except Exception as e:
            last_err = e
        if attempt < MAX_RETRIES:
            time.sleep(min(2 * attempt, 6))
    raise RuntimeError(f"request failed ({method} {url}): {last_err}")


def ensure_release(repo: str, tag: str, notes: str, token: str) -> str:
    """获取或创建指定 tag 的 CNB Release，返回 release_id。"""
    enc_tag = urllib.parse.quote(tag, safe="")
    get_url = f"{CNB_API_BASE}/{repo}/-/releases/tags/{enc_tag}"
    code, raw = _cnb_request("GET", get_url, token)
    if code == 200:
        data = json.loads(raw.decode("utf-8"))
        rid = str(data.get("id") or "").strip()
        if rid:
            return rid

    create_url = f"{CNB_API_BASE}/{repo}/-/releases"
    payload = {
        "tag_name": tag,
        "name": f"qing {tag}",
        "body": notes,
        "draft": False,
        "prerelease": "-" in tag,
    }
    code, raw = _cnb_request("POST", create_url, token, body=payload)
    if code not in (200, 201):
        raise RuntimeError(
            f"create CNB release failed (HTTP {code}): {raw.decode('utf-8', 'replace')[:400]}"
        )
    data = json.loads(raw.decode("utf-8"))
    rid = str(data.get("id") or "").strip()
    if not rid:
        raise RuntimeError(f"CNB release response missing id: {data}")
    return rid


def upload_asset(repo: str, release_id: str, file_path: Path, token: str) -> None:
    """按 CNB 三步直传接口上传单个 Release 附件。"""
    name = file_path.name
    size = file_path.stat().st_size
    init_url = f"{CNB_API_BASE}/{repo}/-/releases/{release_id}/asset-upload-url"
    code, raw = _cnb_request(
        "POST",
        init_url,
        token,
        body={"asset_name": name, "size": size},
    )
    if code not in (200, 201):
        raise RuntimeError(
            f"get CNB upload url failed for {name} (HTTP {code}): {raw.decode('utf-8', 'replace')[:300]}"
        )
    info = json.loads(raw.decode("utf-8"))
    upload_url = str(info.get("upload_url") or "").strip()
    verify_url = str(info.get("verify_url") or "").strip()
    if not upload_url:
        raise RuntimeError(f"CNB upload_url missing for {name}: {info}")

    # 对象存储预签名直传不附带 CNB Bearer Token，避免被云存储拒绝签名。
    file_bytes = file_path.read_bytes()
    up_code, up_raw = _cnb_request(
        "PUT",
        upload_url,
        token="",
        body=file_bytes,
        content_type="application/octet-stream",
        timeout=180,
        use_auth=False,
    )
    if up_code not in (200, 201, 204):
        raise RuntimeError(
            f"PUT CNB asset failed for {name} (HTTP {up_code}): {up_raw.decode('utf-8', 'replace')[:300]}"
        )

    if verify_url:
        v_code, v_raw = _cnb_request("POST", verify_url, token, body={})
        if v_code not in (200, 201, 204):
            raise RuntimeError(
                f"verify CNB asset failed for {name} (HTTP {v_code}): {v_raw.decode('utf-8', 'replace')[:300]}"
            )


def write_map(out_path: Path, cn_release_url: str, assets: dict[str, list[str]]) -> None:
    out_path.parent.mkdir(parents=True, exist_ok=True)
    payload = {
        "cnReleasesUrl": cn_release_url,
        "assets": assets,
    }
    out_path.write_text(
        json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
        newline="\n",
    )


def main() -> int:
    ap = argparse.ArgumentParser(description="将 Release 产物同步到 CNB.cool 并输出直链映射")
    ap.add_argument("--tag", required=True, help="发布 Tag（例如 v1.2.0）")
    ap.add_argument("--assets-dir", required=True, help="Release 产物目录")
    ap.add_argument("--notes-file", default="", help="Release 说明 Markdown 路径")
    ap.add_argument("--out-map", required=True, help="输出 CNB 直链映射 JSON 路径")
    ap.add_argument("--repo", default="", help="CNB 仓库路径（默认读取 CNB_REPO 环境变量）")
    ap.add_argument("--soft-fail", action="store_true", help="CNB 同步失败时仅告警并输出部分/空映射")
    args = ap.parse_args()

    out_path = Path(args.out_map)
    token = os.environ.get("CNB_TOKEN", "").strip()
    repo = (args.repo or os.environ.get("CNB_REPO", "")).strip().strip("/")

    if not token or not repo:
        print("CNB_TOKEN 或 CNB_REPO 未配置，跳过 CNB 镜像同步（将由客户端自动使用镜像池与 GitHub 源）。")
        write_map(out_path, "", {})
        return 0

    assets_dir = Path(args.assets_dir)
    if not assets_dir.is_dir():
        msg = f"产物目录不存在：{assets_dir}"
        if args.soft_fail:
            print(f"::warning::{msg}", file=sys.stderr)
            write_map(out_path, "", {})
            return 0
        print(msg, file=sys.stderr)
        return 1

    notes = ""
    if args.notes_file and Path(args.notes_file).is_file():
        notes = Path(args.notes_file).read_text(encoding="utf-8", errors="replace").strip()

    tag = args.tag.strip()
    cn_release_url = f"{CNB_WEB_BASE}/{repo}/-/releases/tag/{urllib.parse.quote(tag, safe='')}"
    uploaded: dict[str, list[str]] = {}

    try:
        release_id = ensure_release(repo, tag, notes, token)
        files = sorted(p for p in assets_dir.iterdir() if p.is_file())
        for fp in files:
            try:
                upload_asset(repo, release_id, fp, token)
                enc_name = urllib.parse.quote(fp.name, safe="")
                dl_url = f"{CNB_WEB_BASE}/{repo}/-/releases/download/{urllib.parse.quote(tag, safe='')}/{enc_name}"
                uploaded[fp.name] = [dl_url]
                print(f"CNB 已上传：{fp.name}")
            except Exception as exc:
                if args.soft_fail:
                    print(f"::warning::CNB 上传 {fp.name} 失败，已跳过：{exc}", file=sys.stderr)
                else:
                    raise
    except Exception as exc:
        if args.soft_fail:
            print(f"::warning::CNB Release 同步失败，已降级为空映射：{exc}", file=sys.stderr)
            write_map(out_path, "" if not uploaded else cn_release_url, uploaded)
            return 0
        print(f"CNB Release 同步失败：{exc}", file=sys.stderr)
        return 1

    write_map(out_path, cn_release_url if uploaded else "", uploaded)
    print(f"CNB 同步完成：共 {len(uploaded)} 个产物写入 {out_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
