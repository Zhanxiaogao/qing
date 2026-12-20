#!/usr/bin/env python3
"""qing 56 秒 1080p 30fps 纯视觉精华演示视频渲染脚本 + 音频生成扩展包。

产出目录（dist/showcase/，默认 gitignore）：
- qing-showcase-1080p.mp4     主成片（1920x1080, 30fps, H.264 yuv420p, +faststart）
- qing-showcase-web.mp4       轻量网页版（1280x720, H.264, 快速加载）
- subtitles-bilingual.srt     双语精准时间轴字幕
- storyboard-audio-pack.json  分镜时间戳元数据（供外部音频/视频模型调用）
- audio-generation-prompts.md 面向外部配乐/音效/视频模型的完整提示词包
"""

from __future__ import annotations

import base64
import json
import shutil
import subprocess
from pathlib import Path

import imageio_ffmpeg
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]
SHOWCASE_DIR = ROOT / "assets" / "showcase"
RAW_DIR = ROOT / "dist" / "showcase" / "_raw"
OUT_DIR = ROOT / "dist" / "showcase"
FRAMES_DIR = OUT_DIR / "_vid_slides"
ICON_PATH = ROOT / "src" / "assets" / "icon_master_1024.png"

SCENES = [
    {
        "id": "01_intro",
        "duration": 4.5,
        "start": 0.0,
        "end": 4.5,
        "zh": "qing — 开源跨平台 HTTP(S) 抓包调试工具",
        "en": "qing — Open-source cross-platform HTTP(S) traffic inspector",
        "sound_cue": "Warm modern synth swell + subtle glass chime on logo reveal",
    },
    {
        "id": "02_capture_overview",
        "duration": 7.5,
        "start": 4.5,
        "end": 12.0,
        "zh": "实时 HTTPS MITM 解密，JSON / Hex / Protobuf 清晰高亮",
        "en": "Real-time HTTPS MITM decryption with JSON, Hex & Protobuf highlighting",
        "sound_cue": "Clean steady electronic beat enters, soft keyboard ticks",
    },
    {
        "id": "03_capture_inspect",
        "duration": 8.0,
        "start": 12.0,
        "end": 20.0,
        "zh": "多条件组合筛选，429 / 502 异常与自定义备注一眼定位",
        "en": "Instant multi-criteria filtering with 429 / 502 anomaly highlights",
        "sound_cue": "Crisp soft UI click at 13.5s, 15.8s, subtle focus whoosh",
    },
    {
        "id": "04_mobile_collab",
        "duration": 7.5,
        "start": 20.0,
        "end": 27.5,
        "zh": "局域网扫码一键安装 CA，支持 Android 8–17 Flutter 抓包",
        "en": "Scan QR to install Root CA — built for Android 8–17 & Flutter capture",
        "sound_cue": "Gentle rising arpeggio + clean pairing confirmation chime",
    },
    {
        "id": "05_mobile_detail",
        "duration": 6.5,
        "start": 27.5,
        "end": 34.0,
        "zh": "qing-cert-magisk 槽位错位双路径，兼容 Magisk / KSU / APatch",
        "en": "Mountless qing-cert-magisk dual-path module for Magisk, KSU & APatch",
        "sound_cue": "Warm tech pulse continues, smooth slide transition whoosh",
    },
    {
        "id": "06_themes_stats",
        "duration": 8.0,
        "start": 34.0,
        "end": 42.0,
        "zh": "深浅双主题、16 色强调色与实时流量统计报表",
        "en": "Dual themes, 16 live accent colors & aggregated traffic statistics",
        "sound_cue": "Bright harmonic lift during dark-to-light split reveal",
    },
    {
        "id": "07_accents_grid",
        "duration": 4.5,
        "start": 42.0,
        "end": 46.5,
        "zh": "实时跨窗口强调色 · 15 套代码配色 · 澎湃流体动效",
        "en": "Live multi-window accents · 15 syntax themes · fluid spring motion",
        "sound_cue": "Three soft tonal pops synced with accent color transitions",
    },
    {
        "id": "08_more_caps",
        "duration": 5.0,
        "start": 46.5,
        "end": 51.5,
        "zh": "内置流量干预引擎、REST API 测试台与 AI / MCP 服务",
        "en": "Built-in traffic interception, REST client & AI / MCP server",
        "sound_cue": "Crisp rhythmic triple accent leading into outro",
    },
    {
        "id": "09_outro",
        "duration": 4.5,
        "start": 51.5,
        "end": 56.0,
        "zh": "Windows · macOS · Android · github.com/qover12/qing",
        "en": "Windows · macOS · Android · MIT Open Source",
        "sound_cue": "Warm resolving chord with gentle fade-out tail",
    },
]


def data_uri(path: Path) -> str:
    b64 = base64.b64encode(path.read_bytes()).decode("ascii")
    return f"data:image/png;base64,{b64}"


def sub_bar(zh: str, en: str, step: str = "") -> str:
    step_html = f'<span style="color:#fcb334;font-weight:700;margin-right:10px;font-family:Consolas,monospace">{step}</span>' if step else ""
    return f"""
    <div style="position:absolute;left:50%;bottom:34px;transform:translateX(-50%);z-index:20;
      min-width:680px;max-width:1520px;padding:13px 28px;border-radius:16px;
      background:rgba(12,14,18,0.82);border:1px solid rgba(255,255,255,0.14);
      backdrop-filter:blur(16px);text-align:center;box-shadow:0 18px 44px rgba(0,0,0,0.55)">
      <div style="font-size:23px;font-weight:700;color:#f9fafb;letter-spacing:-0.01em">{step_html}{zh}</div>
      <div style="font-size:14.5px;color:#9ca3af;margin-top:3px">{en}</div>
    </div>
    """


SLIDE_CSS = """
* { box-sizing: border-box; margin: 0; padding: 0; }
body {
  width: 1920px; height: 1080px; overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif;
  background: radial-gradient(circle at 22% 16%, rgba(252,179,52,0.19), transparent 44%),
              radial-gradient(circle at 80% 82%, rgba(56,130,246,0.14), transparent 46%),
              linear-gradient(155deg, #0d0f13 0%, #15171d 55%, #101116 100%);
  color: #f3f4f6;
  position: relative;
}
.grid {
  position: absolute; inset: 0;
  background-image: radial-gradient(rgba(255,255,255,0.06) 1px, transparent 1px);
  background-size: 34px 34px;
  mask-image: linear-gradient(180deg, rgba(0,0,0,0.6) 0%, rgba(0,0,0,0.1) 100%);
}
.frame {
  position: absolute; left: 50%; top: 45%;
  transform: translate(-50%, -50%);
  border-radius: 18px; overflow: hidden;
  border: 1px solid rgba(255,255,255,0.14);
  box-shadow: 0 36px 96px rgba(0,0,0,0.68);
}
.frame img { display: block; width: 100%; height: auto; }
"""


def build_slides() -> list[tuple[Path, float]]:
    FRAMES_DIR.mkdir(parents=True, exist_ok=True)
    icon_uri = data_uri(ICON_PATH)
    hero_dark = data_uri(SHOWCASE_DIR / "hero-dark.png")
    cap_inspect = data_uri(SHOWCASE_DIR / "capture-inspect.png")
    mobile_collab = data_uri(SHOWCASE_DIR / "mobile-collab-flutter.png")
    themes_img = data_uri(SHOWCASE_DIR / "themes-appearance.png")
    raw_dark = data_uri(RAW_DIR / "raw_main_dark.png")
    raw_stats = data_uri(RAW_DIR / "raw_stats.png")
    raw_light = data_uri(RAW_DIR / "raw_main_light.png")
    raw_flutter = data_uri(RAW_DIR / "raw_flutter_flow.png")
    raw_search = data_uri(RAW_DIR / "raw_search_inspect.png")
    raw_qr = data_uri(RAW_DIR / "raw_cert_qr.png")

    html_map: dict[str, str] = {
        "01_intro": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:22px;text-align:center">
            <img src="{icon_uri}" style="width:128px;height:128px;border-radius:30px;box-shadow:0 24px 64px rgba(252,179,52,0.32)">
            <div style="font-size:86px;font-weight:800;letter-spacing:-0.04em;line-height:1">qing</div>
            <div style="font-size:30px;font-weight:600;color:#fcb334">开源跨平台 HTTP(S) 抓包调试工具</div>
            <div style="font-size:19px;color:#9ca3af">Go MITM Core · HTTP/2 (RFC 8441) · WebSocket · SSE · Android Flutter</div>
            <div style="display:flex;gap:12px;margin-top:8px">
              <span style="padding:7px 18px;border-radius:999px;background:rgba(255,255,255,0.07);border:1px solid rgba(255,255,255,0.14);font-size:15px">Windows</span>
              <span style="padding:7px 18px;border-radius:999px;background:rgba(255,255,255,0.07);border:1px solid rgba(255,255,255,0.14);font-size:15px">macOS</span>
              <span style="padding:7px 18px;border-radius:999px;background:rgba(255,255,255,0.07);border:1px solid rgba(255,255,255,0.14);font-size:15px">Android</span>
            </div>
          </div>
        </body></html>""",
        "02_capture_overview": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div class="frame" style="width:1620px"><img src="{hero_dark}"></div>
          {sub_bar(SCENES[1]['zh'], SCENES[1]['en'], '01')}
        </body></html>""",
        "03_capture_inspect": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div class="frame" style="width:1620px"><img src="{cap_inspect}"></div>
          {sub_bar(SCENES[2]['zh'], SCENES[2]['en'], '01')}
        </body></html>""",
        "04_mobile_collab": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div class="frame" style="width:1620px"><img src="{mobile_collab}"></div>
          {sub_bar(SCENES[3]['zh'], SCENES[3]['en'], '02')}
        </body></html>""",
        "05_mobile_detail": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:grid;grid-template-columns:1fr 1fr;gap:38px;padding:70px 90px 140px;align-items:center">
            <div style="border-radius:16px;overflow:hidden;border:1px solid rgba(255,255,255,0.14);box-shadow:0 28px 72px rgba(0,0,0,0.6)">
              <img src="{raw_qr}" style="width:100%;display:block">
            </div>
            <div style="border-radius:16px;overflow:hidden;border:1.5px solid rgba(252,179,52,0.48);box-shadow:0 28px 72px rgba(0,0,0,0.6)">
              <img src="{raw_flutter}" style="width:100%;display:block">
            </div>
          </div>
          {sub_bar(SCENES[4]['zh'], SCENES[4]['en'], '02')}
        </body></html>""",
        "06_themes_stats": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div class="frame" style="width:1620px"><img src="{themes_img}"></div>
          {sub_bar(SCENES[5]['zh'], SCENES[5]['en'], '03')}
        </body></html>""",
        "07_accents_grid": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:grid;grid-template-columns:1fr 1fr 1fr;gap:26px;padding:120px 64px 160px;align-items:center">
            <div style="border-radius:14px;overflow:hidden;border:1.5px solid rgba(252,179,52,0.5);box-shadow:0 24px 60px rgba(0,0,0,0.58)">
              <div style="padding:10px 14px;background:#202126;font-size:14px;font-weight:700;color:#fcb334">● 深色模式 · Dark Workbench</div>
              <img src="{raw_dark}" style="width:100%;display:block">
            </div>
            <div style="border-radius:14px;overflow:hidden;border:1.5px solid rgba(59,130,246,0.5);box-shadow:0 24px 60px rgba(0,0,0,0.58)">
              <div style="padding:10px 14px;background:#202126;font-size:14px;font-weight:700;color:#60a5fa">☀ 浅色模式 · Crisp Light Mode</div>
              <img src="{raw_light}" style="width:100%;display:block">
            </div>
            <div style="border-radius:14px;overflow:hidden;border:1.5px solid rgba(22,178,160,0.5);box-shadow:0 24px 60px rgba(0,0,0,0.58)">
              <div style="padding:10px 14px;background:#202126;font-size:14px;font-weight:700;color:#2dd4bf">▤ 实时统计 · Traffic Stats</div>
              <img src="{raw_stats}" style="width:100%;display:block">
            </div>
          </div>
          {sub_bar(SCENES[6]['zh'], SCENES[6]['en'], '03')}
        </body></html>""",
        "08_more_caps": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:60px 120px 140px;gap:34px">
            <div style="font-size:44px;font-weight:800;letter-spacing:-0.025em">不止抓包，更是完整调试工作台</div>
            <div style="display:grid;grid-template-columns:repeat(3,1fr);gap:24px;width:100%">
              <div style="padding:32px;border-radius:20px;background:rgba(255,255,255,0.045);border:1px solid rgba(255,255,255,0.12)">
                <div style="color:#fcb334;font-family:Consolas,monospace;font-size:14px;font-weight:700;margin-bottom:12px">INTERCEPT ENGINE</div>
                <div style="font-size:28px;font-weight:700;margin-bottom:10px">流量干预引擎</div>
                <div style="font-size:16px;color:#9ca3af;line-height:1.65">重写 · 断点 · 网关 · 镜像映射<br>Python 脚本 · 弱网限速 · 反向代理</div>
              </div>
              <div style="padding:32px;border-radius:20px;background:rgba(255,255,255,0.045);border:1px solid rgba(255,255,255,0.12)">
                <div style="color:#2dd4bf;font-family:Consolas,monospace;font-size:14px;font-weight:700;margin-bottom:12px">REST CLIENT</div>
                <div style="font-size:28px;font-weight:700;margin-bottom:10px">REST API 测试台</div>
                <div style="font-size:16px;color:#9ca3af;line-height:1.65">环境变量 · Cookie Jar · 集合管理<br>cURL / Postman / OpenAPI / HAR</div>
              </div>
              <div style="padding:32px;border-radius:20px;background:rgba(255,255,255,0.045);border:1px solid rgba(255,255,255,0.12)">
                <div style="color:#60a5fa;font-family:Consolas,monospace;font-size:14px;font-weight:700;margin-bottom:12px">AI &amp; MCP SERVER</div>
                <div style="font-size:28px;font-weight:700;margin-bottom:10px">AI 助手 &amp; MCP</div>
                <div style="font-size:16px;color:#9ca3af;line-height:1.65">独立 AI 调试窗口（自备模型 API）<br>本地 MCP 服务按授权查询与调规则</div>
              </div>
            </div>
            <div style="width:920px;border-radius:14px;overflow:hidden;border:1px solid rgba(255,255,255,0.12);opacity:0.9">
              <img src="{raw_search}" style="width:100%;height:260px;object-fit:cover;object-position:top">
            </div>
          </div>
          {sub_bar(SCENES[7]['zh'], SCENES[7]['en'], 'MORE')}
        </body></html>""",
        "09_outro": f"""<!doctype html><html><head><meta charset="utf-8"><style>{SLIDE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:22px;text-align:center">
            <img src="{icon_uri}" style="width:116px;height:116px;border-radius:28px;box-shadow:0 22px 58px rgba(252,179,52,0.34)">
            <div style="font-size:72px;font-weight:800;letter-spacing:-0.03em">qing</div>
            <div style="font-size:26px;color:#e5e7eb">Windows · macOS · Android</div>
            <div style="margin-top:8px;padding:14px 32px;border-radius:999px;background:#fcb334;color:#171510;font-size:22px;font-weight:700;font-family:Consolas,monospace">github.com/qover12/qing</div>
            <div style="font-size:16px;color:#9ca3af;margin-top:6px">MIT License · Free &amp; Open Source · v1.1.0</div>
          </div>
        </body></html>""",
    }

    result: list[tuple[Path, float]] = []
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="msedge", headless=True, args=["--disable-gpu-sandbox"])
        page = browser.new_page(viewport={"width": 1920, "height": 1080}, device_scale_factor=1)
        for sc in SCENES:
            sid = sc["id"]
            out_png = FRAMES_DIR / f"{sid}.png"
            page.set_content(html_map[sid], wait_until="load")
            page.wait_for_timeout(160)
            page.screenshot(path=str(out_png))
            result.append((out_png, float(sc["duration"])))
            print(f"[video] slide {sid}.png ({sc['duration']}s)", flush=True)
        browser.close()
    return result


def encode_video(slides: list[tuple[Path, float]]) -> None:
    ffmpeg = imageio_ffmpeg.get_ffmpeg_exe()
    xfade_dur = 0.55

    cmd = [ffmpeg, "-y"]
    for img_path, dur in slides:
        cmd += ["-loop", "1", "-t", f"{dur + xfade_dur:.2f}", "-i", str(img_path)]

    filters = []
    for i, (_, dur) in enumerate(slides):
        total_frames = int(round((dur + xfade_dur) * 30))
        # 轻微 Ken Burns 运镜，让画面呼吸感十足且保持文字锐利
        if i in (0, len(slides) - 1):
            filters.append(f"[{i}:v]scale=1920:1080,fps=30,format=yuv420p[v{i}]")
        else:
            filters.append(
                f"[{i}:v]scale=2048:1152,"
                f"zoompan=z='min(1.045,1+0.00022*on)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d={total_frames}:s=1920x1080:fps=30,"
                f"format=yuv420p[v{i}]"
            )

    prev = "v0"
    offset = slides[0][1]
    for i in range(1, len(slides)):
        nxt = f"v{i}"
        out = f"x{i}" if i < len(slides) - 1 else "vout"
        filters.append(f"[{prev}][{nxt}]xfade=transition=fade:duration={xfade_dur}:offset={offset:.2f}[{out}]")
        prev = out
        offset += slides[i][1]

    master_mp4 = OUT_DIR / "qing-showcase-1080p.mp4"
    cmd += [
        "-filter_complex", ";".join(filters),
        "-map", "[vout]",
        "-c:v", "libx264", "-preset", "medium", "-crf", "20",
        "-pix_fmt", "yuv420p", "-movflags", "+faststart",
        str(master_mp4),
    ]
    print("[video] 编码 1080p 主成片 qing-showcase-1080p.mp4...", flush=True)
    subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    mb_master = master_mp4.stat().st_size / (1024 * 1024)
    print(f"[video] saved {master_mp4.name} ({mb_master:.2f} MB)", flush=True)

    # 网页轻量化 720p 版
    web_mp4 = OUT_DIR / "qing-showcase-web.mp4"
    subprocess.run(
        [
            ffmpeg, "-y", "-i", str(master_mp4),
            "-vf", "scale=1280:720:flags=lanczos",
            "-c:v", "libx264", "-preset", "medium", "-crf", "24",
            "-pix_fmt", "yuv420p", "-movflags", "+faststart",
            str(web_mp4),
        ],
        check=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    mb_web = web_mp4.stat().st_size / (1024 * 1024)
    print(f"[video] saved {web_mp4.name} ({mb_web:.2f} MB)", flush=True)


def _fmt_srt(sec: float) -> str:
    ms = int(round((sec - int(sec)) * 1000))
    s = int(sec) % 60
    m = (int(sec) // 60) % 60
    h = int(sec) // 3600
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"


def write_audio_pack() -> None:
    # 1. 双语 SRT
    lines = []
    for i, sc in enumerate(SCENES, start=1):
        lines.append(f"{i}\n{_fmt_srt(sc['start'])} --> {_fmt_srt(sc['end'])}\n{sc['zh']}\n{sc['en']}\n")
    (OUT_DIR / "subtitles-bilingual.srt").write_text("\n".join(lines), encoding="utf-8")

    # 2. JSON 元数据
    (OUT_DIR / "storyboard-audio-pack.json").write_text(
        json.dumps({"totalDurationSec": 56.0, "fps": 30, "resolution": "1920x1080", "scenes": SCENES}, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )

    # 3. 音频/视频生成模型 Prompt 文档
    cue_rows = "\n".join(
        f"| `{sc['start']:04.1f}s – {sc['end']:04.1f}s` | {sc['id']} | {sc['zh']} | {sc['sound_cue']} |"
        for sc in SCENES
    )
    md = f"""# qing 56 秒精华演示视频 · 配乐与音效生成提示词包

> 当前成片 `dist/showcase/qing-showcase-1080p.mp4` 为 1080p 30fps 纯视觉无声版（最适配 GitHub 与官网静音自动播放）。
> 如需使用支持生成音频的视频/音乐模型（如 Suno、Udio、ElevenLabs SFX、Veo 等）添加声音，可直接使用下列 Prompt 与时间轴，再通过 `python scripts/showcase/mux_audio.py` 一键无损混音。

## 1. 背景音乐（BGM）Prompt（英文直投推荐）

```text
Modern minimal developer-tool product launch soundtrack, 56 seconds, warm analog synth pads, subtle crisp lo-fi electronic pulse at 104 BPM, gentle bright glass chimes at 0:02 and 0:20, subtle uplifting harmonic shift at 0:34, clean resolving outro chord fading out smoothly at 0:54-0:56. Confident, calm, spacious, Apple/Linear keynote vibe, zero harsh bass drops, instrumental only.
```

## 2. 逐幕音效时间轴（SFX Cues）

| 时间段 | 场景 | 字幕摘要 | 建议音效 / 音乐变化 |
|---|---|---|---|
{cue_rows}

## 3. 一键无损混音命令

将外部生成的音轨保存为 `bgm.mp3` 或 `bgm.wav` 后执行：

```bash
python scripts/showcase/mux_audio.py \\
  --video dist/showcase/qing-showcase-1080p.mp4 \\
  --audio path/to/bgm.mp3 \\
  --output dist/showcase/qing-showcase-1080p-sound.mp4 \\
  --volume 0.55
```
"""
    (OUT_DIR / "audio-generation-prompts.md").write_text(md, encoding="utf-8")
    print("[video] saved subtitles-bilingual.srt, storyboard-audio-pack.json & audio-generation-prompts.md", flush=True)


def main() -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    slides = build_slides()
    encode_video(slides)
    write_audio_pack()
    # 清理分镜临时图
    if FRAMES_DIR.exists():
        shutil.rmtree(FRAMES_DIR, ignore_errors=True)
    print("[video] 全部视频与音频扩展包产出完成！", flush=True)


if __name__ == "__main__":
    main()
