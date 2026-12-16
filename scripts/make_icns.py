#!/usr/bin/env python3
"""生成 macOS .icns（qing.app 的 Dock / 启动台 / Finder 图标）。

macOS 不会像 iOS 那样给 Dock 图标自动加圆角——圆角与留白必须按 Apple 官方网格
（1024×1024 画布、824×824 内容区居中、圆角半径 185.4px ≈ 22.5%）预先烤进位图，
否则 Dock/启动台里就是一块直角方块。

链路（与 Windows 图标同一来源 src/assets/icon.ico，可重复）：
    src/assets/icon_master_1024.png（1024 原生母版，首选）
      缺失时回退 src/assets/icon.ico 最大帧上采样到 1024（Dock 实际渲染 ≤256px，视觉可用）
    → scripts/round_mac_icon.swift（CoreGraphics 烤 Apple 网格圆角，swift 解释执行）
      swift 不可用时降级为直角输出并告警（保持旧行为，构建不中断）
    → sips 重采样出 iconset 各尺寸 PNG
      （Apple 标准命名：icon_16x16.png … icon_512x512@2x.png）
    → iconutil -c icns → src/assets/icon.icns（入库）

说明：
  - 只依赖 macOS 自带能力（sips / iconutil / swift 解释器），无第三方依赖；
  - icon_256x256@2x（512px）由 1024 母版下采样得到，Dock/启动台实际渲染 ≤256px。
  - iconutil 仅 macOS 提供，要求输入目录以 .iconset 结尾。
  - 产物入库后 scripts/build-macos.sh 只在 icon.icns 缺失时才调用本脚本。

用法：python3 scripts/make_icns.py
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
ASSETS_DIR = os.path.normpath(os.path.join(SCRIPT_DIR, "..", "src", "assets"))
MASTER_PATH = os.path.join(ASSETS_DIR, "icon_master_1024.png")
ICO_PATH = os.path.join(ASSETS_DIR, "icon.ico")
ROUND_TOOL = os.path.join(SCRIPT_DIR, "round_mac_icon.swift")
OUT_PATH = os.path.join(ASSETS_DIR, "icon.icns")

# Apple iconset 标准命名：基准尺寸 + @2x（64 只以 32@2x 的形式出现）。
# 含 512：母版是原生 1024，512/1024 两档给 Finder「显示简介」等大尺寸预览。
BASE_SIZES = [16, 32, 128, 256, 512]


def pick_master(work_dir: str) -> str:
    """返回用于烤圆角的 1024 母版路径（母版缺失时从 icon.ico 最大帧上采样）。"""
    if os.path.isfile(MASTER_PATH):
        return MASTER_PATH
    if not os.path.isfile(ICO_PATH):
        raise RuntimeError(f"找不到源图标 {ICO_PATH} / {MASTER_PATH}")
    print("  警告：缺 icon_master_1024.png，从 icon.ico 最大帧上采样（精度略降）", file=sys.stderr)
    fallback = os.path.join(work_dir, "master1024.png")
    subprocess.run(
        ["sips", "-s", "format", "png", "-Z", "1024",
         ICO_PATH, "--out", fallback],
        check=True, capture_output=True,
    )
    return fallback


def round_mask(master: str, out_png: str) -> bool:
    """烤 Apple 网格圆角；swift 不可用时降级为直角并告警。"""
    if subprocess.run(["swift", "--version"], capture_output=True).returncode != 0:
        print("  警告：未找到 swift，跳过圆角遮罩（Dock 会是直角方块）", file=sys.stderr)
        return False
    subprocess.run(
        ["swift", ROUND_TOOL, master, out_png,
         "1024", "824", "185.4"],
        check=True, capture_output=True,
    )
    return True


def resample(source: str, size: int, out_path: str, work_dir: str) -> None:
    """sips 缩放一档。源图恒为方形，用 -Z（最长边）语义精确；
    --resampleWidth/Height 在个别 sips 版本会输出一半尺寸或直接报错，不用。"""
    subprocess.run(
        ["sips", "-s", "format", "png", "-Z", str(size),
         source, "--out", out_path],
        check=True, capture_output=True,
    )


def build_iconset(out_dir: str, source: str, work_dir: str) -> None:
    for base in BASE_SIZES:
        for suffix, size in (("", base), ("@2x", base * 2)):
            name = f"icon_{base}x{base}{suffix}.png"
            resample(source, size, os.path.join(out_dir, name), work_dir)
            print("  写入", name)


def main() -> int:
    if sys.platform != "darwin":
        print("错误：sips / iconutil / swift 仅 macOS 提供，请在 mac 上运行本脚本", file=sys.stderr)
        return 2

    with tempfile.TemporaryDirectory(prefix="qing-icon-") as tmp:
        master = pick_master(tmp)
        masked = os.path.join(tmp, "masked1024.png")
        print("==> 烤 Apple 网格圆角（round_mac_icon.swift）")
        if round_mask(master, masked):
            source = masked
        else:
            source = master  # 无 swift：退回旧链路（直角）
        # iconutil 要求输入目录以 .iconset 结尾，否则报 Invalid Iconset
        iconset_dir = os.path.join(tmp, "icon.iconset")
        os.makedirs(iconset_dir)
        print("==> 从母版生成 iconset PNG（sips）")
        build_iconset(iconset_dir, source, tmp)
        print("==> iconutil -c icns")
        r = subprocess.run(["iconutil", "-c", "icns", iconset_dir, "-o", OUT_PATH])
        if r.returncode != 0:
            print(f"错误：iconutil 失败（退出码 {r.returncode}）", file=sys.stderr)
            return r.returncode or 1
    print("已生成:", OUT_PATH)
    return 0


if __name__ == "__main__":
    sys.exit(main())
