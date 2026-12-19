#!/usr/bin/env python3
"""把 darwin 二进制打包成可双击的 .app（自用免签形态）。

用法：
    python scripts/build-macos-app.py --binary <qing 可执行文件> --arch arm64 --out dist

产物：
    <out>/qing.app/Contents/MacOS/qing
    <out>/qing.app/Contents/MacOS/ui/{index.html,favicon.ico,qrcode.min.js,mobile_cert.html}
    <out>/qing.app/Contents/Resources/qing.icns
    <out>/qing.app/Contents/Info.plist
    <out>/qing-<ver>-mac-<arch>.zip

为什么 ui/ 放在 Contents/MacOS/ 而不是 Resources/：
    uisrv 的外置 UI 解析规则是「exe 同级 ui/」（QING_UI_DIR 可覆盖），
    .app 里 exe 就在 Contents/MacOS/，放同级才能被自动发现，
    同时保留「改 index.html 刷新即生效」的热重载能力。

签名：
    macOS 本机存在 codesign 时执行 ad-hoc 签名；Linux CI 交叉编译环境无
    codesign 时产出未签名 .app 包（首次打开可配合 xattr -cr 放行）。
    正式分发需要 Apple Developer 证书与 notarytool 公证。
"""

from __future__ import annotations

import argparse
import os
import plistlib
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
UISRV = ROOT / "src" / "core" / "internal" / "uisrv"
# 外置 UI 仅同步顶层 4 项入口文件，web/{css,js,icons} 与其余静态资源由 ui_assets.go 逐文件回落内嵌资源。
UI_FILES = ["index.html", "favicon.ico", "qrcode.min.js", "mobile_cert.html"]

# Dock / 启动台 / Finder 图标：scripts/make_icns.py 由 src/assets/icon.ico 生成，
# 打包时拷进 Contents/Resources/qing.icns 并在 Info.plist 里以 CFBundleIconFile 指向。
ICNS = ROOT / "src" / "assets" / "icon.icns"
BUNDLE_ICON_NAME = "qing"

BUNDLE_ID = "com.qing.desktop"


def build_info_plist(version: str) -> dict:
    return {
        "CFBundleName": "qing",
        "CFBundleDisplayName": "qing",
        "CFBundleIdentifier": BUNDLE_ID,
        "CFBundleExecutable": "qing",
        "CFBundlePackageType": "APPL",
        "CFBundleSignature": "????",
        "CFBundleShortVersionString": version,
        "CFBundleVersion": version,
        "CFBundleInfoDictionaryVersion": "6.0",
        "CFBundleIconFile": BUNDLE_ICON_NAME,
        "CFBundleIconName": BUNDLE_ICON_NAME,
        "LSMinimumSystemVersion": "13.0",
        "LSApplicationCategoryType": "public.app-category.developer-tools",
        "NSHighResolutionCapable": True,
        "NSPrincipalClass": "NSApplication",
        "NSSupportsAutomaticGraphicsSwitching": True,
        "NSRequiresAquaSystemAppearance": False,
        # WKWebView 加载 http://127.0.0.1:9001：localhost 一般已豁免，
        # 这里显式声明本地网络许可与 macOS 15+ 本地网络权限说明。
        "NSAppTransportSecurity": {"NSAllowsLocalNetworking": True},
        "NSLocalNetworkUsageDescription": "qing 需要访问本地网络以支持手机扫码下载证书及局域网协同抓包。",
    }


def adhoc_sign(app_dir: Path) -> str:
    """在 macOS 上执行 ad-hoc 签名；非 macOS 直接跳过（Go 在 darwin/arm64 上
    链接期已写入 ad-hoc 签名，Intel 目标则需要这一步）。"""
    if sys.platform != "darwin":
        return "skipped (not macOS)"
    try:
        subprocess.run(
            ["codesign", "--force", "--deep", "--sign", "-", str(app_dir)],
            check=True,
            capture_output=True,
            text=True,
        )
        return "ok"
    except (subprocess.CalledProcessError, FileNotFoundError) as exc:
        return f"failed: {exc}"


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", required=True, help="darwin 可执行文件")
    ap.add_argument("--arch", required=True, choices=["arm64", "amd64"])
    ap.add_argument("--out", required=True, help="输出目录")
    ap.add_argument("--version", default="1.0.0")
    ap.add_argument("--no-zip", action="store_true")
    ap.add_argument("--external-ui", action="store_true", help="可选：拷贝外置 UI 至 Contents/Resources/ui")
    args = ap.parse_args()

    binary = Path(args.binary)
    if not binary.is_file():
        print(f"找不到二进制：{binary}", file=sys.stderr)
        return 2
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)

    app = out / "qing.app"
    if app.exists():
        shutil.rmtree(app)
    macos_dir = app / "Contents" / "MacOS"
    macos_dir.mkdir(parents=True)

    shutil.copy2(binary, macos_dir / "qing")
    os.chmod(macos_dir / "qing", 0o755)

    resources_dir = app / "Contents" / "Resources"
    resources_dir.mkdir()
    if args.external_ui:
        ui_dir = resources_dir / "ui"
        ui_dir.mkdir()
        for name in UI_FILES:
            src = UISRV / name
            if not src.exists():
                print(f"警告：缺少 UI 资源 {src}", file=sys.stderr)
                continue
            shutil.copy2(src, ui_dir / name)

    with open(app / "Contents" / "Info.plist", "wb") as fh:
        plistlib.dump(build_info_plist(args.version), fh, fmt=plistlib.FMT_XML)
    (app / "Contents" / "PkgInfo").write_text("APPL????", encoding="ascii")

    if ICNS.is_file():
        shutil.copy2(ICNS, resources_dir / f"{BUNDLE_ICON_NAME}.icns")
    else:
        print(f"警告：缺少图标 {ICNS}，.app 将无 Dock 图标（先跑 scripts/make_icns.py）", file=sys.stderr)

    sign = adhoc_sign(app)

    zip_path = None
    if not args.no_zip:
        zip_path = out / f"qing-{args.version}-mac-{args.arch}.zip"
        if zip_path.exists():
            zip_path.unlink()
        with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
            for path in sorted(app.rglob("*")):
                arc = path.relative_to(out)
                if path.is_dir():
                    continue
                info = zipfile.ZipInfo(str(arc))
                info.external_attr = (0o755 if os.access(path, os.X_OK) else 0o644) << 16
                zf.writestr(info, path.read_bytes())
            for doc_name in ("LICENSE", "THIRD_PARTY_NOTICES.md"):
                doc_path = ROOT / doc_name
                if doc_path.is_file():
                    info = zipfile.ZipInfo(doc_name)
                    info.external_attr = 0o644 << 16
                    zf.writestr(info, doc_path.read_bytes())

    print(f"app  : {app}")
    print(f"sign : {sign}")
    if zip_path:
        print(f"zip  : {zip_path} ({zip_path.stat().st_size} B)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
