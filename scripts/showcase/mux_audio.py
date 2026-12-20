#!/usr/bin/env python3
"""将外部生成的 BGM / 配音 / 音效一键无损合流至 qing 演示视频 MP4。"""

from __future__ import annotations

import argparse
import subprocess
from pathlib import Path

import imageio_ffmpeg


def main() -> None:
    parser = argparse.ArgumentParser(description="为 qing 演示视频无损混入音轨")
    parser.add_argument("--video", required=True, help="输入 MP4 路径")
    parser.add_argument("--audio", required=True, help="输入音轨路径（mp3/wav/m4a/aac）")
    parser.add_argument("--output", required=True, help="输出 MP4 路径")
    parser.add_argument("--volume", type=float, default=0.6, help="音轨音量系数（默认 0.6）")
    parser.add_argument("--fade-out", type=float, default=2.2, help="结尾淡出秒数（默认 2.2）")
    args = parser.parse_args()

    video = Path(args.video)
    audio = Path(args.audio)
    out = Path(args.output)
    if not video.is_file():
        raise FileNotFoundError(f"视频不存在: {video}")
    if not audio.is_file():
        raise FileNotFoundError(f"音轨不存在: {audio}")

    ffmpeg = imageio_ffmpeg.get_ffmpeg_exe()
    af = f"volume={args.volume:.2f},afade=t=in:st=0:d=0.6,afade=t=out:st=53.5:d={args.fade_out:.2f}"
    cmd = [
        ffmpeg, "-y",
        "-i", str(video),
        "-i", str(audio),
        "-c:v", "copy",
        "-af", af,
        "-c:a", "aac", "-b:a", "192k",
        "-shortest",
        "-movflags", "+faststart",
        str(out),
    ]
    subprocess.run(cmd, check=True)
    print(f"[mux] 完成: {out} ({out.stat().st_size / (1024 * 1024):.2f} MB)")


if __name__ == "__main__":
    main()
