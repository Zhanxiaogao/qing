#!/usr/bin/env python3
"""一键重生成 qing 全套示例图片、轻量化动图、1080p 演示视频与音频提示词包。"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def run_step(script: str) -> None:
    print(f"\n=== 运行 {script} ===", flush=True)
    subprocess.run([sys.executable, str(HERE / script)], check=True)


def main() -> None:
    for s in ("capture_engine.py", "compose_assets.py", "render_video.py"):
        run_step(s)
    print("\n全部 showcase 素材生成完毕！", flush=True)


if __name__ == "__main__":
    main()
