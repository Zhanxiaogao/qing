#!/usr/bin/env python3
"""将 mobile/magisk/ 确定性打包为 mobile/android/app/src/main/assets/qing-cert-magisk-v1.0.0.zip。

用法：
    python3 scripts/build-magisk-zip.py           # 重新生成资产 ZIP
    python3 scripts/build-magisk-zip.py --check   # 校验资产 ZIP 与 mobile/magisk/ 是否完全一致
"""

from __future__ import annotations

import argparse
import io
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC_DIR = ROOT / "mobile" / "magisk"
OUT_ZIP = ROOT / "mobile" / "android" / "app" / "src" / "main" / "assets" / "qing-cert-magisk-v1.0.0.zip"
FIXED_DT = (2026, 1, 1, 0, 0, 0)
EXEC_FILES = {
    "META-INF/com/google/android/update-binary",
}
# Git 不追踪空目录，显式兜底确保干净 clone（含 CI）中也能确定性生成一致条目
REQUIRED_EMPTY_DIRS = ("builtin-certs",)


def is_executable(rel_posix: str) -> bool:
    return rel_posix.endswith(".sh") or rel_posix in EXEC_FILES


def build_zip_bytes() -> bytes:
    if not SRC_DIR.is_dir():
        raise FileNotFoundError(f"缺少源码目录: {SRC_DIR}")

    buf = io.BytesIO()
    entry_map: dict[str, Path | None] = {
        p.relative_to(SRC_DIR).as_posix(): p for p in SRC_DIR.rglob("*")
    }
    for req_dir in REQUIRED_EMPTY_DIRS:
        if req_dir not in entry_map:
            entry_map[req_dir] = None

    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        for rel, path in sorted(entry_map.items(), key=lambda kv: kv[0]):
            if path is None or path.is_dir():
                # 保留空目录（例如 builtin-certs/）
                if path is None or not any(path.iterdir()):
                    info = zipfile.ZipInfo(rel + "/", FIXED_DT)
                    info.external_attr = 0o755 << 16
                    zf.writestr(info, b"")
                continue
            info = zipfile.ZipInfo(rel, FIXED_DT)
            mode = 0o755 if is_executable(rel) else 0o644
            info.external_attr = mode << 16
            # 统一使用 LF 换行写入文本文件（兼容 Windows core.autocrlf=true 检出），仅确保确定性时间戳与权限
            raw_bytes = path.read_bytes()
            if b"\x00" not in raw_bytes:
                raw_bytes = raw_bytes.replace(b"\r\n", b"\n")
            zf.writestr(info, raw_bytes)
    return buf.getvalue()


def check_zip(expected: bytes) -> int:
    if not OUT_ZIP.is_file():
        print(f"ERROR: 缺少目标文件 {OUT_ZIP}", file=sys.stderr)
        return 1
    actual = OUT_ZIP.read_bytes()
    if actual == expected:
        print(f"OK: {OUT_ZIP.relative_to(ROOT)} 与 mobile/magisk/ 完全一致 ({len(actual)} B)")
        return 0

    with zipfile.ZipFile(io.BytesIO(expected)) as zexp, zipfile.ZipFile(io.BytesIO(actual)) as zact:
        exp_map = {i.filename: zexp.read(i.filename) for i in zexp.infolist() if not i.is_dir()}
        act_map = {i.filename: zact.read(i.filename) for i in zact.infolist() if not i.is_dir()}
        if exp_map != act_map:
            missing = sorted(set(exp_map) - set(act_map))
            extra = sorted(set(act_map) - set(exp_map))
            diff = sorted(k for k in set(exp_map) & set(act_map) if exp_map[k] != act_map[k])
            print(f"ERROR: Magisk ZIP 内容不一致: missing={missing} extra={extra} diff={diff}", file=sys.stderr)
            return 1

        exp_dirs = {i.filename for i in zexp.infolist() if i.is_dir()}
        act_dirs = {i.filename for i in zact.infolist() if i.is_dir()}
        if exp_dirs != act_dirs:
            print(f"ERROR: Magisk ZIP 目录不一致: exp={sorted(exp_dirs)} act={sorted(act_dirs)}", file=sys.stderr)
            return 1

        exp_modes = {i.filename: (i.external_attr >> 16) & 0o777 for i in zexp.infolist()}
        act_modes = {i.filename: (i.external_attr >> 16) & 0o777 for i in zact.infolist()}
        if exp_modes != act_modes:
            mode_diff = {k: (exp_modes.get(k), act_modes.get(k)) for k in set(exp_modes) | set(act_modes) if exp_modes.get(k) != act_modes.get(k)}
            print(f"ERROR: Magisk ZIP 权限位不一致: {mode_diff}", file=sys.stderr)
            return 1

    print(f"OK: {OUT_ZIP.relative_to(ROOT)} 与 mobile/magisk/ 内容、目录与权限完全一致 ({len(actual)} B)")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="构建或校验 qing-cert-magisk-v1.0.0.zip")
    parser.add_argument("--check", action="store_true", help="仅校验资产 ZIP 与 mobile/magisk/ 是否同步")
    args = parser.parse_args()

    data = build_zip_bytes()
    if args.check:
        return check_zip(data)

    OUT_ZIP.parent.mkdir(parents=True, exist_ok=True)
    OUT_ZIP.write_bytes(data)
    print(f"BUILT: {OUT_ZIP.relative_to(ROOT)} ({len(data)} B)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
