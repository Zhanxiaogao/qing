#!/usr/bin/env python3
"""macOS 打包链路的脚本级断言（图标 + 构建脚本）。

不弹对话框、不抢焦点，只做文件与源码级检查：
  1. scripts/make_icns.py 存在（母版/ico → 烤 Apple 网格圆角 → iconset png → iconutil -c icns 链路）
  2. src/assets/icon.icns 已入库且是合法 icns（magic bytes）
  3. scripts/build-macos-app.py 的 Info.plist 带 CFBundleIconFile，
     且打包时把 icns 拷进 Contents/Resources/
  4. scripts/build-macos.sh 存在且 bash -n 语法通过

用法：python3 tests/test_macos_packaging.py   （退出码 0 = 全部通过）
"""

from __future__ import annotations

import importlib.util
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "src" / "assets"
SCRIPTS = ROOT / "scripts"

CHECKS = 0
FAILED: list[str] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    global CHECKS
    CHECKS += 1
    mark = "ok  " if ok else "FAIL"
    print(f"[{mark}] {name}" + (f" — {detail}" if detail and not ok else ""))
    if not ok:
        FAILED.append(name)


def load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    assert spec is not None and spec.loader is not None
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def main() -> int:
    # 1. icns 生成脚本存在
    make_icns = SCRIPTS / "make_icns.py"
    check("scripts/make_icns.py 存在", make_icns.is_file())
    if make_icns.is_file():
        src = make_icns.read_text(encoding="utf-8")
        check("make_icns.py 走 iconutil -c icns", "iconutil" in src and "-c" in src)
        check("make_icns.py 以 src/assets/icon.ico 为源（与 Windows 图标同源）", "icon.ico" in src)

    # 2. icon.icns 已入库且为合法 icns 文件
    icns = ASSETS / "icon.icns"
    check("src/assets/icon.icns 存在（生成产物入库）", icns.is_file())
    if icns.is_file():
        head = icns.read_bytes()[:8]
        check(
            "icon.icns magic 正确（icns + 长度）",
            head[:4] == b"icns" and len(icns.read_bytes()) == int.from_bytes(head[4:8], "big"),
            f"head={head!r} size={icns.stat().st_size}",
        )

    # 3. 打包脚本：Info.plist 带 CFBundleIconFile + Resources 拷贝链路
    packer = SCRIPTS / "build-macos-app.py"
    check("scripts/build-macos-app.py 存在", packer.is_file())
    if packer.is_file():
        mod = load_module(packer, "build_macos_app")
        plist = mod.build_info_plist("9.9.9")
        check(
            "Info.plist 带 CFBundleIconFile（Dock/启动台正式图标）",
            "CFBundleIconFile" in plist,
            f"keys={sorted(plist)}",
        )
        for req_key in ("NSPrincipalClass", "NSSupportsAutomaticGraphicsSwitching", "NSLocalNetworkUsageDescription", "NSAppTransportSecurity"):
            check(f"Info.plist 带 {req_key}", req_key in plist, f"keys={sorted(plist)}")
        src = packer.read_text(encoding="utf-8")
        check("打包时拷贝 icon.icns 进 Contents/Resources", "Resources" in src and "icon.icns" in src)
        check("默认不向 Contents/MacOS/ui 写入非法外置 UI", 'macos_dir / "ui"' not in src)

        import tempfile
        with tempfile.TemporaryDirectory() as td:
            td_p = Path(td)
            fake_bin = td_p / "qing-bin"
            fake_bin.write_bytes(b"\xfe\xed\xfa\xcf")
            rc = subprocess.run(
                [sys.executable, str(packer), "--binary", str(fake_bin), "--arch", "arm64", "--out", str(td_p / "out"), "--version", "1.2.3", "--no-zip"],
                capture_output=True, text=True,
            )
            check("build-macos-app.py 打包假二进制退出码 0", rc.returncode == 0, rc.stderr.strip())
            app_dir = td_p / "out" / "qing.app"
            check("qing.app 存在 Info.plist", (app_dir / "Contents" / "Info.plist").is_file())
            check("qing.app 不含 Contents/MacOS/ui", not (app_dir / "Contents" / "MacOS" / "ui").exists())

    # 4. mac 构建脚本存在 + bash 语法
    build_sh = SCRIPTS / "build-macos.sh"
    check("scripts/build-macos.sh 存在（与 build-windows.sh 对等）", build_sh.is_file())
    if build_sh.is_file():
        bash = None
        if sys.platform == "win32":
            for cand in (r"C:\Program Files\Git\bin\bash.exe", r"C:\Program Files\Git\usr\bin\bash.exe"):
                if Path(cand).is_file():
                    bash = cand
                    break
        if not bash:
            found = shutil.which("bash")
            if found and not (sys.platform == "win32" and found.lower().endswith(r"\system32\bash.exe")):
                bash = found
        if bash:
            r = subprocess.run([bash, "-n", str(build_sh)], capture_output=True, text=True, encoding="utf-8", errors="replace")
            check("build-macos.sh bash -n 语法通过", r.returncode == 0, (r.stderr or "").strip())
        else:
            check("build-macos.sh bash -n 语法检查（未找到 bash，跳过语法解析）", True)
        src = build_sh.read_text(encoding="utf-8")
        check("build-macos.sh 构建 ./cmd/desktop-mac", "cmd/desktop-mac" in src)
        check("build-macos.sh 调用 build-macos-app.py 打包", "build-macos-app.py" in src)
        check("build-macos.sh 传递 --version 参数", "--version" in src)
        check("build-macos.sh 带 -tags http2legacy（仓库强制）", "http2legacy" in src)

    print()
    print(f"{CHECKS - len(FAILED)}/{CHECKS} 通过")
    return 1 if FAILED else 0


if __name__ == "__main__":
    sys.exit(main())
