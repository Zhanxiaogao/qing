#!/usr/bin/env python3
"""将 AI 原声视频模型生成的多段片段无缝拼接，保留原声音轨并做交叉淡化。

用法：
  1. 将片段放入 dist/showcase/ai-video-kit/generated/（如 clip_01.mp4 ~ clip_06.mp4）
  2. 运行：python scripts/showcase/stitch_ai_clips.py
  3. 输出：dist/showcase/qing-showcase-ai-final.mp4
"""

from __future__ import annotations

import argparse
import re
import subprocess
from pathlib import Path

import imageio_ffmpeg

ROOT = Path(__file__).resolve().parents[2]
DEFAULT_IN = ROOT / "dist" / "showcase" / "ai-video-kit" / "generated"
DEFAULT_OUT = ROOT / "dist" / "showcase" / "qing-showcase-ai-final.mp4"


def probe_clip(ffmpeg: str, path: Path) -> tuple[float, bool]:
    res = subprocess.run([ffmpeg, "-i", str(path)], capture_output=True, text=True, encoding="utf-8", errors="replace")
    txt = res.stderr
    m = re.search(r"Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)", txt)
    dur = int(m.group(1)) * 3600 + int(m.group(2)) * 60 + float(m.group(3)) if m else 5.0
    has_audio = "Audio:" in txt
    return dur, has_audio


def main() -> None:
    parser = argparse.ArgumentParser(description="拼接 AI 原声视频片段并保留原声")
    parser.add_argument("--input-dir", default=str(DEFAULT_IN), help="AI 生成 clip_*.mp4 所在目录")
    parser.add_argument("--output", default=str(DEFAULT_OUT), help="最终输出 MP4 路径")
    parser.add_argument("--fade", type=float, default=0.45, help="交叉淡化秒数（默认 0.45）")
    args = parser.parse_args()

    in_dir = Path(args.input_dir)
    out = Path(args.output)
    clips = sorted(in_dir.glob("*.mp4"))
    if not clips:
        raise SystemExit(f"未在 {in_dir} 找到任何 .mp4 片段。请先放入 clip_01.mp4 等文件。")

    ffmpeg = imageio_ffmpeg.get_ffmpeg_exe()
    meta = [probe_clip(ffmpeg, c) for c in clips]
    print(f"[stitch] 发现 {len(clips)} 段片段：", flush=True)
    for c, (d, ha) in zip(clips, meta):
        print(f"  - {c.name} ({d:.2f}s, audio={'yes' if ha else 'no'})", flush=True)

    cmd = [ffmpeg, "-y"]
    for c in clips:
        cmd += ["-i", str(c)]

    if len(clips) == 1:
        dur, has_audio = meta[0]
        cmd += [
            "-vf", "scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2,fps=30,format=yuv420p",
            "-c:v", "libx264", "-crf", "19", "-preset", "medium",
            "-movflags", "+faststart",
        ]
        if has_audio:
            cmd += ["-c:a", "aac", "-b:a", "192k"]
        cmd.append(str(out))
        subprocess.run(cmd, check=True)
        print(f"[stitch] 完成: {out} ({out.stat().st_size / (1024 * 1024):.2f} MB)")
        return

    fade = max(0.1, min(args.fade, 1.0))
    filters: list[str] = []
    for i, (dur, has_audio) in enumerate(meta):
        filters.append(
            f"[{i}:v]scale=1920:1080:force_original_aspect_ratio=decrease,"
            f"pad=1920:1080:(ow-iw)/2:(oh-ih)/2,fps=30,setsar=1,format=yuv420p[v{i}]"
        )
        if has_audio:
            filters.append(f"[{i}:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo[a{i}]")
        else:
            filters.append(f"anullsrc=channel_layout=stereo:sample_rate=48000:duration={dur:.2f}[a{i}]")

    prev_v, prev_a = "v0", "a0"
    offset = meta[0][0] - fade
    for i in range(1, len(clips)):
        ov = f"vx{i}" if i < len(clips) - 1 else "vout"
        oa = f"ax{i}" if i < len(clips) - 1 else "aout"
        filters.append(f"[{prev_v}][v{i}]xfade=transition=fade:duration={fade:.2f}:offset={max(0.1, offset):.2f}[{ov}]")
        filters.append(f"[{prev_a}][a{i}]acrossfade=d={fade:.2f}:c1=tri:c2=tri[{oa}]")
        prev_v, prev_a = ov, oa
        offset += meta[i][0] - fade

    filters.append("[aout]loudnorm=I=-16:TP=-1.5:LRA=11[anorm]")
    cmd += [
        "-filter_complex", ";".join(filters),
        "-map", "[vout]", "-map", "[anorm]",
        "-c:v", "libx264", "-preset", "medium", "-crf", "19",
        "-pix_fmt", "yuv420p",
        "-c:a", "aac", "-b:a", "192k",
        "-movflags", "+faststart",
        str(out),
    ]
    subprocess.run(cmd, check=True)
    print(f"[stitch] 完成: {out} ({out.stat().st_size / (1024 * 1024):.2f} MB)")


if __name__ == "__main__":
    main()
