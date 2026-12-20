#!/usr/bin/env python3
"""产出面向 AI 原声视频生成模型的完整素材包（dist/showcase/ai-video-kit/）。

包含：
- frames/ ：10 张 1920x1080 (16:9) 干净无字幕遮挡的高清首/尾关键帧 PNG
- PROMPTS.md ：6 镜头完整分镜（中英双语 + 原生音效/配乐设计 + 负面提示词 + 8s 单镜精华版）
- generated/README.txt ：放置 AI 生成 clip_*.mp4 的目录说明
"""

from __future__ import annotations

import base64
from pathlib import Path

from PIL import Image
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]
RAW_DIR = ROOT / "dist" / "showcase" / "_raw"
SHOWCASE_DIR = ROOT / "assets" / "showcase"
KIT_DIR = ROOT / "dist" / "showcase" / "ai-video-kit"
FRAMES_DIR = KIT_DIR / "frames"
GEN_DIR = KIT_DIR / "generated"
ICON_PATH = ROOT / "src" / "assets" / "icon_master_1024.png"


def uri(path: Path) -> str:
    b64 = base64.b64encode(path.read_bytes()).decode("ascii")
    return f"data:image/png;base64,{b64}"


def optimize_png(path: Path) -> None:
    im = Image.open(path)
    im.save(path, format="PNG", optimize=True)


BASE_CSS = """
* { box-sizing: border-box; margin: 0; padding: 0; }
body {
  width: 1920px; height: 1080px; overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif;
  background: radial-gradient(circle at 24% 18%, rgba(252,179,52,0.18), transparent 44%),
              radial-gradient(circle at 78% 82%, rgba(56,130,246,0.14), transparent 46%),
              linear-gradient(155deg, #0c0e12 0%, #15171d 54%, #0f1115 100%);
  color: #f3f4f6;
  position: relative;
}
body.light {
  background: radial-gradient(circle at 24% 18%, rgba(252,179,52,0.24), transparent 46%),
              radial-gradient(circle at 80% 84%, rgba(59,130,246,0.15), transparent 48%),
              linear-gradient(155deg, #f8f9fb 0%, #eceff4 56%, #f4f6f9 100%);
  color: #14171f;
}
.grid {
  position: absolute; inset: 0;
  background-image: radial-gradient(rgba(255,255,255,0.055) 1px, transparent 1px);
  background-size: 36px 36px;
  mask-image: linear-gradient(180deg, rgba(0,0,0,0.58) 0%, rgba(0,0,0,0.08) 100%);
}
body.light .grid {
  background-image: radial-gradient(rgba(15,23,42,0.055) 1px, transparent 1px);
}
.win {
  border-radius: 18px; overflow: hidden;
  border: 1px solid rgba(255,255,255,0.14);
  box-shadow: 0 42px 110px rgba(0,0,0,0.68), 0 10px 28px rgba(0,0,0,0.44);
  background: #1c1c1c;
}
body.light .win {
  border: 1px solid rgba(15,23,42,0.12);
  box-shadow: 0 36px 96px rgba(15,23,42,0.16), 0 10px 26px rgba(15,23,42,0.08);
  background: #ffffff;
}
.win img { display: block; width: 100%; height: auto; }
"""


def build_frames() -> None:
    FRAMES_DIR.mkdir(parents=True, exist_ok=True)
    GEN_DIR.mkdir(parents=True, exist_ok=True)

    icon_u = uri(ICON_PATH)
    dark_u = uri(RAW_DIR / "raw_main_dark.png")
    light_u = uri(RAW_DIR / "raw_main_light.png")
    flutter_u = uri(RAW_DIR / "raw_flutter_flow.png")
    qr_u = uri(RAW_DIR / "raw_cert_qr.png")
    stats_u = uri(RAW_DIR / "raw_stats.png")
    settings_path = RAW_DIR / "raw_settings_appearance.png"
    settings_u = uri(settings_path) if settings_path.is_file() else stats_u

    # 干净高保真 Android 手机 HTML 片段
    phone_html = """
    <div style="width:348px;height:720px;border-radius:46px;padding:11px;
      background:linear-gradient(145deg,#3e4047,#1c1d22 50%,#292a30);
      box-shadow:0 42px 104px rgba(0,0,0,0.74),inset 0 1px 1px rgba(255,255,255,0.28)">
      <div style="width:100%;height:100%;border-radius:36px;background:#141518;overflow:hidden;display:flex;flex-direction:column;position:relative">
        <div style="position:absolute;top:10px;left:50%;transform:translateX(-50%);width:88px;height:20px;border-radius:999px;background:#09090b"></div>
        <div style="height:34px;padding:11px 22px 0;display:flex;justify-content:space-between;font-size:11.5px;font-weight:600;color:#e5e7eb"><span>19:26</span><span>5G · 92%</span></div>
        <div style="padding:14px 18px 10px;display:flex;justify-content:space-between;align-items:center">
          <span style="font-size:19px;font-weight:700;color:#f3f4f6">qing Mobile</span>
          <span style="font-size:10.5px;font-weight:600;color:#4ade80;background:rgba(74,222,128,0.12);border:1px solid rgba(74,222,128,0.3);padding:3px 9px;border-radius:999px">● VPN 抓包中</span>
        </div>
        <div style="margin:2px 14px 10px;padding:12px;border-radius:14px;background:linear-gradient(135deg,rgba(252,179,52,0.15),rgba(255,255,255,0.03));border:1px solid rgba(252,179,52,0.34)">
          <div style="display:flex;justify-content:space-between;font-size:12px;margin-bottom:4px"><b style="color:#fcb334">已连接桌面端协同</b><span style="color:#4ade80;font-size:10.5px">规则已同步</span></div>
          <div style="font-size:11px;color:#cbd5e1">192.168.1.24 · 系统 CA 已就绪</div>
        </div>
        <div style="padding:0 13px;display:flex;flex-direction:column;gap:8px;flex:1">
          <div style="padding:10px 11px;border-radius:13px;background:rgba(22,178,160,0.10);border:1px solid rgba(22,178,160,0.45)">
            <div style="display:flex;justify-content:space-between;font-size:10px;font-family:Consolas,monospace;margin-bottom:3px"><b style="color:#fcb334">GET · HTTPS</b><b style="color:#4ade80">200 · 43ms</b></div>
            <div style="font-size:11px;color:#f3f4f6;font-family:Consolas,monospace">mobile.flutter-shop.dev/v3/feed</div>
            <div style="font-size:10px;color:#9ca3af;margin-top:2px;display:flex;justify-content:space-between"><span>Flutter · BoringSSL</span><span>1.0 KB</span></div>
          </div>
          <div style="padding:10px 11px;border-radius:13px;background:rgba(255,255,255,0.04);border:1px solid rgba(255,255,255,0.06)">
            <div style="display:flex;justify-content:space-between;font-size:10px;font-family:Consolas,monospace;margin-bottom:3px"><b style="color:#fcb334">POST · HTTPS</b><b style="color:#4ade80">200 · 36ms</b></div>
            <div style="font-size:11px;color:#f3f4f6;font-family:Consolas,monospace">mobile.flutter-shop.dev/v3/cart</div>
            <div style="font-size:10px;color:#9ca3af;margin-top:2px;display:flex;justify-content:space-between"><span>JSON · gzip</span><span>610 B</span></div>
          </div>
          <div style="padding:10px 11px;border-radius:13px;background:rgba(255,255,255,0.04);border:1px solid rgba(255,255,255,0.06)">
            <div style="display:flex;justify-content:space-between;font-size:10px;font-family:Consolas,monospace;margin-bottom:3px"><b style="color:#fcb334">GET · HTTPS</b><b style="color:#fbbf24">429 · 21ms</b></div>
            <div style="font-size:11px;color:#f3f4f6;font-family:Consolas,monospace">api.aurora-cloud.dev/v2/quota</div>
            <div style="font-size:10px;color:#9ca3af;margin-top:2px;display:flex;justify-content:space-between"><span>突发限流告警</span><span>692 B</span></div>
          </div>
          <div style="padding:10px 11px;border-radius:13px;background:rgba(255,255,255,0.04);border:1px solid rgba(255,255,255,0.06)">
            <div style="display:flex;justify-content:space-between;font-size:10px;font-family:Consolas,monospace;margin-bottom:3px"><b style="color:#fcb334">POST · SSE</b><b style="color:#4ade80">200 · 123ms</b></div>
            <div style="font-size:11px;color:#f3f4f6;font-family:Consolas,monospace">stream.aurora-ai.dev/v1/chat</div>
            <div style="font-size:10px;color:#9ca3af;margin-top:2px;display:flex;justify-content:space-between"><span>text/event-stream</span><span>936 B</span></div>
          </div>
        </div>
        <div style="margin:8px 14px 13px;height:52px;border-radius:26px;background:rgba(34,36,42,0.9);border:1px solid rgba(255,255,255,0.12);display:flex;align-items:center;justify-content:space-around;font-size:10.5px;color:#9ca3af;font-weight:600">
          <span style="color:#1c1c1c;background:#fcb334;padding:6px 14px;border-radius:999px">抓包</span><span>工具</span><span>协同</span><span>设置</span>
        </div>
      </div>
    </div>
    """

    frames: dict[str, str] = {
        "01_intro_start.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);width:560px;height:560px;border-radius:999px;background:radial-gradient(circle,rgba(252,179,52,0.22),transparent 65%);filter:blur(20px)"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:28px">
            <img src="{icon_u}" style="width:176px;height:176px;border-radius:42px;box-shadow:0 30px 90px rgba(252,179,52,0.38),0 0 0 1px rgba(255,255,255,0.16)">
            <div style="font-size:76px;font-weight:800;letter-spacing:-0.04em;color:#f9fafb">qing</div>
          </div>
        </body></html>""",
        "01_intro_end.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center;padding:56px">
            <div class="win" style="width:1540px"><img src="{dark_u}"></div>
          </div>
        </body></html>""",
        "02_capture_focus.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center">
            <div class="win" style="width:1580px;transform:perspective(1900px) rotateY(-6deg) rotateX(2.5deg) translateX(-20px)">
              <img src="{flutter_u}">
            </div>
          </div>
        </body></html>""",
        "03_mobile_qr.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center">
            <div class="win" style="width:1500px;border-color:rgba(252,179,52,0.36)">
              <img src="{qr_u}">
            </div>
          </div>
        </body></html>""",
        "03_mobile_collab.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center;gap:56px;padding:0 72px">
            <div class="win" style="width:1280px;transform:perspective(1800px) rotateY(4deg)">
              <img src="{flutter_u}">
            </div>
            <div style="transform:perspective(1800px) rotateY(-6deg) translateY(8px)">
              {phone_html}
            </div>
          </div>
        </body></html>""",
        "04_theme_dark.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center">
            <div class="win" style="width:1560px"><img src="{dark_u}"></div>
          </div>
        </body></html>""",
        "04_theme_light.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body class="light">
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center">
            <div class="win" style="width:1560px"><img src="{light_u}"></div>
          </div>
        </body></html>""",
        "05_appearance_stats.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center;gap:42px;padding:0 64px">
            <div class="win" style="width:940px;transform:translateY(-22px)"><img src="{settings_u}"></div>
            <div class="win" style="width:760px;transform:translateY(30px);border-color:rgba(252,179,52,0.42)"><img src="{stats_u}"></div>
          </div>
        </body></html>""",
        "06_outro_start.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;align-items:center;justify-content:center;gap:40px;opacity:0.65">
            <div class="win" style="width:1180px;transform:perspective(1800px) rotateX(8deg) scale(0.92)"><img src="{dark_u}"></div>
          </div>
        </body></html>""",
        "06_outro_end.png": f"""<!doctype html><html><head><meta charset="utf-8"><style>{BASE_CSS}</style></head><body>
          <div class="grid"></div>
          <div style="position:absolute;left:50%;top:48%;transform:translate(-50%,-50%);width:640px;height:420px;border-radius:999px;background:radial-gradient(circle,rgba(252,179,52,0.18),transparent 68%);filter:blur(26px)"></div>
          <div style="position:relative;z-index:2;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:22px;text-align:center">
            <img src="{icon_u}" style="width:132px;height:132px;border-radius:32px;box-shadow:0 26px 74px rgba(252,179,52,0.34)">
            <div style="font-size:74px;font-weight:800;letter-spacing:-0.03em">qing</div>
            <div style="font-size:24px;color:#d1d5db;letter-spacing:0.06em">Windows  ·  macOS  ·  Android</div>
            <div style="margin-top:8px;padding:12px 30px;border-radius:999px;background:#fcb334;color:#171510;font-size:20px;font-weight:700;font-family:Consolas,monospace">github.com/qover12/qing</div>
          </div>
        </body></html>""",
    }

    with sync_playwright() as p:
        browser = p.chromium.launch(channel="msedge", headless=True, args=["--disable-gpu-sandbox"])
        page = browser.new_page(viewport={"width": 1920, "height": 1080}, device_scale_factor=1)
        for name, html in frames.items():
            out_p = FRAMES_DIR / name
            page.set_content(html, wait_until="load")
            page.wait_for_timeout(140)
            page.screenshot(path=str(out_p))
            optimize_png(out_p)
            print(f"[ai-kit] saved frames/{name} ({out_p.stat().st_size / 1024:.0f} KB)", flush=True)
        browser.close()


def write_prompts_doc() -> None:
    md = """# qing 原声演示视频 · AI 生成素材包与分镜提示词

> 本素材包专为支持**首尾帧图生视频 + 原生音频（Native Audio）**的 AI 视频模型设计（如 Google Veo 3、可灵 Kling 2.x、即梦 Seedance、Runway Gen-4、Luma Ray 等）。
> 所有关键帧均已导出为 **1920×1080 (16:9) 干净无字幕遮挡 PNG**，位于同目录 `frames/` 下。

## 推荐生成参数

- **画幅**：`16:9`（1920×1080 或 1280×720）
- **单镜时长**：`5s – 6s`（6 镜合成后约 `32s – 36s`，节奏紧凑高级，最适配 GitHub 首页与官网首屏播放）
- **模式**：优先选 **首尾帧模式（Start + End Frame）**；如果模型只支持单图，则上传「首帧」图片即可
- **音频**：开启模型 **Native Audio / 生成原声**（提示词已内置每镜专属音效、环境脉动与转场声设计）
- **合成方式**：将生成的 6 段视频按 `clip_01.mp4` ~ `clip_06.mp4` 放入 `generated/` 目录，然后运行：
  ```bash
  python scripts/showcase/stitch_ai_clips.py
  ```
  脚本会自动保留原声并做音视频交叉淡化（`xfade` + `acrossfade`），输出 `dist/showcase/qing-showcase-ai-final.mp4`。

---

## 通用负面提示词（Negative Prompt，所有镜头通用）

```text
distorted text, garbled UI letters, blurry screen, warped monitor edges, extreme fisheye, shaking handheld camera, rainbow lens flare, neon cyberpunk oversaturation, watermark, extra floating logos, human hands blocking screen, loud dubstep bass drop
```

---

## 6 镜头完整分镜与原声提示词

### 镜头 1：品牌唤醒与工作台登场（建议 5 秒）
- **首帧**：`frames/01_intro_start.png`
- **尾帧**：`frames/01_intro_end.png`
- **英文 Prompt（推荐直投）**：
  ```text
  Smooth cinematic product launch shot. Starting from the glowing amber qing icon floating in a deep charcoal minimalist studio, a subtle wave of warm golden light expands outward as the icon gracefully dissolves and reveals the crisp dark-mode desktop traffic inspector window flat-facing the camera. Gentle dolly-out with micro parallax, soft rim lighting, ultra-clean Apple/Linear keynote aesthetic, razor-sharp UI. Native audio: warm minimal analog synth swell, one delicate glass chime on the amber glow expansion, soft velvet whoosh as the full desktop window settles into focus. Instrumental only, no voiceover.
  ```
- **中文 Prompt**：
  ```text
  高级极简科技产品发布会镜头。从深炭黑背景中微发光的琥珀色 qing 图标起幅，柔和暖金光晕向外扩散，图标轻盈过渡展开为正面居中的深色抓包调试工具桌面主窗口。镜头极缓后拉并带细微视差，边缘柔和轮廓光，画面锐利克制，类似 Apple / Linear 质感。原生声音：温暖的极简模拟合成器渐入，光晕扩散时伴随一声清脆玻璃风铃音，主窗口落稳时带轻微丝滑气声转场。纯器乐无旁白。
  ```

### 镜头 2：实时 HTTPS 抓包与 JSON 聚焦（建议 6 秒）
- **首帧**：`frames/01_intro_end.png`
- **尾帧**：`frames/02_capture_focus.png`
- **英文 Prompt**：
  ```text
  Refined studio UI cinematography. The dark desktop traffic inspector smoothly tilts into a subtle three-dimensional perspective, gently pushing in toward the right-side syntax-highlighted JSON response pane showing Flutter BoringSSL metadata. Subtle luminous sweep moves softly across the glass border while tiny data status dots shimmer naturally. Keep all UI geometry rock-solid and legible. Native audio: crisp minimal 102 BPM electronic pulse softly enters, accompanied by two delicate muted mechanical tick sounds and a subtle airy zoom whoosh. Clean, modern developer-tool vibe.
  ```
- **中文 Prompt**：
  ```text
  精致的桌面软件视觉镜头。深色抓包主界面平滑微倾为克制的立体透视视角，镜头缓缓推近右侧 JSON 语法高亮响应详情面板，微弱高光沿玻璃边框缓缓扫过，左侧状态指示灯自然轻闪，界面保持清晰稳定不变形。原生声音：102 BPM 的清爽极简电子律动轻柔进入，伴随两声细腻柔和的按键滴答与极轻推镜空气声。
  ```

### 镜头 3：扫码安装证书与多端协同（建议 6 秒）
- **首帧**：`frames/03_mobile_qr.png`
- **尾帧**：`frames/03_mobile_collab.png`
- **英文 Prompt**：
  ```text
  Clean cross-device showcase shot. Starting from the desktop window displaying the crisp QR code certificate modal, a delicate warm amber scan beam glints once across the QR code. The camera glides back smoothly as the sleek dark Android smartphone slides gracefully in from the right side, locking into a balanced side-by-side layout with the desktop window while subtle amber light particles pulse softly between both devices to signify wireless sync. Native audio: gentle bright ascending synth arpeggio, one clean digital pairing chime, warm rhythmic pulse continuing smoothly underneath.
  ```
- **中文 Prompt**：
  ```text
  清爽的跨设备协同展示镜头。从桌面端干净的证书二维码弹窗起幅，一道细腻暖金扫描光掠过二维码；随后镜头平滑后拉，深色 Android 手机从右侧优雅滑入，与桌面窗口形成平衡的立体并排构图，双端之间隐约流过极克制的琥珀光点寓意无线协同。原生声音：柔和明亮的上升合成器琶音，伴随一声清脆数字配对提示音，背景延续轻盈节拍。
  ```

### 镜头 4：深浅双主题光影扫过（建议 5 秒）
- **首帧**：`frames/04_theme_dark.png`
- **尾帧**：`frames/04_theme_light.png`
- **英文 Prompt**：
  ```text
  Satisfying seamless theme transition shot with locked camera framing. A crisp diagonal beam of soft warm daylight sweeps smoothly from the top-left to bottom-right across the dark charcoal desktop traffic inspector, instantaneously transforming the entire studio backdrop and application UI into the airy bright light theme. Ultra-smooth easing, crisp edges, zero warping, studio lighting feels fresh and luminous. Native audio: bright crystalline harmonic shimmer sweeping left-to-right synced with the light wave, followed by a soft clean chime as light mode settles.
  ```
- **中文 Prompt**：
  ```text
  固定机位丝滑深浅主题切换镜头。一道柔和温暖的斜向晨光光带从左上向右下平稳扫过深炭黑桌面抓包界面，将整个背景与软件 UI 一气呵成地过渡为清爽通透的浅色模式。缓动极丝滑、边缘锐利不变形、光感明亮高级。原生声音：与光带同步的清澈晶体和声扫过效果，落入浅色模式时伴随一声干净柔和的微光提示音。
  ```

### 镜头 5：外观定制与流量统计聚合（建议 5 秒）
- **首帧**：`frames/05_appearance_stats.png`
- **尾帧**：*(单首帧模式，或直接衔接镜头 6)*
- **英文 Prompt**：
  ```text
  Polished dual-panel UI showcase. The appearance customization window (accent color swatches and glass preview) and the live traffic statistics panel gently float in opposite subtle depth layers. The camera executes a calm horizontal tracking pan from left to right while a soft warm accent reflection glides across the translucent glass card borders. Native audio: three tiny soft tonal pops like switching color swatches, smooth warm synth pad sustaining underneath, crisp studio ambiance.
  ```
- **中文 Prompt**：
  ```text
  精致的双面板错落展示镜头。外观主题设置面板（强调色色板与液态玻璃预览）与流量统计聚合面板一前一后轻盈悬浮，镜头平静地从左向右横移，柔和暖光沿玻璃边框缓缓流淌。原生声音：三声极轻柔愉悦的音调切换轻点声（呼应强调色切换），底层铺陈温暖合成器氛围音。
  ```

### 镜头 6：品牌收尾定格（建议 5 秒）
- **首帧**：`frames/06_outro_start.png`
- **尾帧**：`frames/06_outro_end.png`
- **英文 Prompt**：
  ```text
  Minimalist heroic closing shot. The angled dark desktop workspace softly recedes and dissolves into gentle ambient darkness as a warm golden spotlight centers on the floating qing app icon, revealing clean typography: "Windows · macOS · Android" and the amber pill badge "github.com/qover12/qing". Camera gently slows to a serene still hold. Native audio: warm resolving major-ninth synth chord ringing out clearly, with a delicate glass sparkle fading smoothly into silence over the final two seconds.
  ```
- **中文 Prompt**：
  ```text
  极简大气的品牌收尾定格镜头。微倾的深色桌面工作台缓缓后退融入柔和暗场，暖金聚光灯聚焦于浮现的 qing 应用图标，下方干净显现 "Windows · macOS · Android" 与琥珀金胶囊标签 "github.com/qover12/qing"，镜头缓停定格。原生声音：温暖舒展的收束和弦持续余韵，最后两秒带细微玻璃微光声柔和淡出至静音。
  ```

---

## 快速试片：单镜 8 秒精华版 Prompt

如果你只想先用 1 镜快速测试效果：
- **首帧**：`frames/01_intro_end.png`
- **尾帧**：`frames/04_theme_light.png`
- **英文 Prompt**：
  ```text
  Ultra-clean 8-second developer tool launch film. Starts flat-facing the dark-mode qing desktop traffic inspector in a moody charcoal studio with subtle amber rim light. Gentle smooth dolly-in with slight 3D tilt, then at 4 seconds a luminous diagonal daylight sweep transforms the entire workspace seamlessly into crisp bright light mode and gently pulls back to settle. Native audio: modern minimal electronic beat at 104 BPM, warm analog pad, soft tactile UI tick sounds, bright harmonic chime synced to the dark-to-light sweep, gentle fade-out tail. Instrumental only.
  ```
"""
    (KIT_DIR / "PROMPTS.md").write_text(md, encoding="utf-8")
    (GEN_DIR / "README.txt").write_text(
        "请将 AI 视频模型生成的片段按顺序放入本目录，命名例如：\n"
        "clip_01.mp4\nclip_02.mp4\nclip_03.mp4\nclip_04.mp4\nclip_05.mp4\nclip_06.mp4\n\n"
        "然后运行：\npython scripts/showcase/stitch_ai_clips.py\n"
        "即可自动保留原生音轨并做交叉淡化拼接，输出 dist/showcase/qing-showcase-ai-final.mp4。\n",
        encoding="utf-8",
    )
    print(f"[ai-kit] saved PROMPTS.md & generated/README.txt", flush=True)


def main() -> None:
    build_frames()
    write_prompts_doc()
    print("[ai-kit] AI 原声视频素材包生成完成！", flush=True)


if __name__ == "__main__":
    main()
