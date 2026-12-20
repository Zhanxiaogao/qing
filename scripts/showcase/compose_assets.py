#!/usr/bin/env python3
"""产品级精装示例图片与轻量化循环动图合成脚本。

产出目录：
- assets/showcase/hero-dark.png (1920x1200)
- assets/showcase/hero-light.png (1920x1200)
- assets/showcase/capture-inspect.png (1920x1200)
- assets/showcase/mobile-collab-flutter.png (1920x1200)
- assets/showcase/themes-appearance.png (1920x1200)
- assets/showcase/video-poster.png (1920x1080)
- assets/showcase/demo-capture-inspect.gif (960x600, palettegen/paletteuse)
- assets/showcase/demo-mobile-cert.gif (960x600, palettegen/paletteuse)
- assets/showcase/demo-theme-stats.gif (960x600, palettegen/paletteuse)
"""

from __future__ import annotations

import base64
import shutil
import subprocess
import sys
from pathlib import Path

import imageio_ffmpeg
from PIL import Image
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]
RAW_DIR = ROOT / "dist" / "showcase" / "_raw"
CLIPS_DIR = ROOT / "dist" / "showcase" / "_clips"
OUT_DIR = ROOT / "assets" / "showcase"
TMP_DIR = ROOT / "dist" / "showcase" / "_tmp"
ICON_PATH = ROOT / "src" / "assets" / "icon_master_1024.png"


def img_data_uri(path: Path) -> str:
    if not path.is_file():
        raise FileNotFoundError(f"缺少原始素材: {path}")
    b64 = base64.b64encode(path.read_bytes()).decode("ascii")
    return f"data:image/png;base64,{b64}"


def optimize_png(path: Path, max_colors: int = 256) -> None:
    """无损/近无损 PNG 体积优化，保持界面文字锐利。"""
    img = Image.open(path)
    orig_size = path.stat().st_size
    if orig_size > 1_100_000:
        q = img.convert("RGB").quantize(colors=max_colors, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE)
        q.save(path, format="PNG", optimize=True)
    else:
        img.save(path, format="PNG", optimize=True)


def render_html_to_png(page, html: str, out_path: Path, width: int, height: int) -> None:
    page.set_viewport_size({"width": width, "height": height})
    page.set_content(html, wait_until="load")
    page.wait_for_timeout(180)
    page.screenshot(path=str(out_path))
    optimize_png(out_path)
    kb = out_path.stat().st_size / 1024
    print(f"[compose] {out_path.name} ({width}x{height}, {kb:.0f} KB)", flush=True)


BASE_CSS = """
* { box-sizing: border-box; margin: 0; padding: 0; }
body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif;
  overflow: hidden;
  -webkit-font-smoothing: antialiased;
}
.canvas {
  position: relative;
  width: 100vw;
  height: 100vh;
  overflow: hidden;
  background: radial-gradient(circle at 22% 16%, rgba(252,179,52,0.18), transparent 44%),
              radial-gradient(circle at 82% 84%, rgba(56,130,246,0.14), transparent 46%),
              linear-gradient(155deg, #0d0f13 0%, #15171d 52%, #111216 100%);
  color: #f3f4f6;
}
.canvas.light {
  background: radial-gradient(circle at 20% 14%, rgba(252,179,52,0.24), transparent 46%),
              radial-gradient(circle at 84% 86%, rgba(59,130,246,0.14), transparent 48%),
              linear-gradient(155deg, #f8f9fb 0%, #edf0f5 55%, #f3f5f8 100%);
  color: #151821;
}
.grid {
  position: absolute;
  inset: 0;
  background-image: radial-gradient(rgba(255,255,255,0.06) 1px, transparent 1px);
  background-size: 32px 32px;
  mask-image: linear-gradient(180deg, rgba(0,0,0,0.65) 0%, rgba(0,0,0,0.12) 100%);
}
.canvas.light .grid {
  background-image: radial-gradient(rgba(15,23,42,0.06) 1px, transparent 1px);
}
.win {
  border-radius: 16px;
  overflow: hidden;
  border: 1px solid rgba(255,255,255,0.14);
  box-shadow: 0 36px 96px rgba(0,0,0,0.64), 0 8px 24px rgba(0,0,0,0.42), inset 0 1px 0 rgba(255,255,255,0.12);
  background: #1c1c1c;
}
.canvas.light .win {
  border: 1px solid rgba(15,23,42,0.12);
  box-shadow: 0 30px 80px rgba(15,23,42,0.16), 0 8px 20px rgba(15,23,42,0.08);
  background: #ffffff;
}
.win img { display: block; width: 100%; height: auto; }
.pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 14px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.02em;
  background: rgba(252,179,52,0.14);
  color: #fcb334;
  border: 1px solid rgba(252,179,52,0.34);
}
.canvas.light .pill {
  background: rgba(252,179,52,0.18);
  color: #b87404;
  border-color: rgba(224,150,18,0.35);
}
.glass-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 9px 16px;
  border-radius: 12px;
  background: rgba(28,30,36,0.78);
  border: 1px solid rgba(255,255,255,0.14);
  backdrop-filter: blur(18px);
  color: #e5e7eb;
  font-size: 14px;
  font-weight: 600;
  box-shadow: 0 14px 34px rgba(0,0,0,0.44);
}
.dot { width: 8px; height: 8px; border-radius: 999px; background: #fcb334; box-shadow: 0 0 10px #fcb334; }
.dot.green { background: #4ade80; box-shadow: 0 0 10px #4ade80; }
.dot.teal { background: #2dd4bf; box-shadow: 0 0 10px #2dd4bf; }
"""


def build_hero_html(shot_uri: str, icon_uri: str, light: bool) -> str:
    cls = "canvas light" if light else "canvas"
    sub_color = "#4b5563" if light else "#9ca3af"
    title_color = "#14171f" if light else "#f9fafb"
    accent_color = "#c9830a" if light else "#fcb334"
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
    {BASE_CSS}
    .header {{
      position: relative; z-index: 2;
      padding: 58px 80px 0;
      display: flex; align-items: flex-end; justify-content: space-between;
    }}
    .brand-row {{ display: flex; align-items: center; gap: 18px; margin-bottom: 14px; }}
    .brand-row img {{ width: 52px; height: 52px; border-radius: 13px; box-shadow: 0 10px 26px rgba(0,0,0,0.28); }}
    .brand-name {{ font-size: 46px; font-weight: 800; letter-spacing: -0.03em; color: {title_color}; line-height: 1; }}
    .headline {{ font-size: 26px; font-weight: 700; color: {title_color}; letter-spacing: -0.015em; }}
    .headline span {{ color: {accent_color}; }}
    .sub {{ font-size: 16px; color: {sub_color}; margin-top: 6px; }}
    .badges {{ display: flex; flex-direction: column; align-items: flex-end; gap: 10px; }}
    .meta-row {{ display: flex; gap: 10px; font-size: 13px; color: {sub_color}; font-weight: 600; }}
    .meta-tag {{
      padding: 5px 12px; border-radius: 999px;
      background: {'rgba(15,23,42,0.06)' if light else 'rgba(255,255,255,0.06)'};
      border: 1px solid {'rgba(15,23,42,0.1)' if light else 'rgba(255,255,255,0.1)'};
    }}
    .win-wrap {{
      position: relative; z-index: 2;
      margin: 40px 80px 0;
    }}
    </style></head><body>
    <div class="{cls}">
      <div class="grid"></div>
      <div class="header">
        <div>
          <div class="brand-row">
            <img src="{icon_uri}" alt="qing">
            <div class="brand-name">qing</div>
          </div>
          <div class="headline">开源跨平台 <span>HTTP(S) 抓包调试工具</span></div>
          <div class="sub">Cross-Platform MITM Traffic Inspector · Go Core · HTTP/2 · WebSocket · SSE · Flutter</div>
        </div>
        <div class="badges">
          <div class="pill"><span class="dot"></span>v1.1.0 · MIT Open Source</div>
          <div class="meta-row">
            <span class="meta-tag">Windows</span>
            <span class="meta-tag">macOS</span>
            <span class="meta-tag">Android</span>
          </div>
        </div>
      </div>
      <div class="win-wrap">
        <div class="win"><img src="{shot_uri}" alt="qing main"></div>
      </div>
    </div>
    </body></html>"""


def build_capture_inspect_html(main_uri: str, flutter_uri: str) -> str:
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
    {BASE_CSS}
    .top {{ position: relative; z-index: 2; padding: 54px 76px 0; display: flex; justify-content: space-between; align-items: flex-end; }}
    .title {{ font-size: 40px; font-weight: 800; letter-spacing: -0.025em; margin-top: 12px; }}
    .sub {{ font-size: 16px; color: #9ca3af; margin-top: 6px; }}
    .tags {{ display: flex; gap: 10px; }}
    .main-win {{ position: absolute; left: 76px; top: 214px; width: 1460px; z-index: 2; }}
    .sub-win {{
      position: absolute; right: 64px; bottom: 54px; width: 650px; z-index: 4;
      border-radius: 16px; overflow: hidden;
      border: 1.5px solid rgba(252,179,52,0.52);
      box-shadow: 0 32px 84px rgba(0,0,0,0.72), 0 0 0 1px rgba(0,0,0,0.5);
    }}
    .sub-label {{
      position: absolute; right: 86px; bottom: 454px; z-index: 5;
      background: #fcb334; color: #191814; font-size: 12.5px; font-weight: 700;
      padding: 5px 12px; border-radius: 999px; box-shadow: 0 8px 20px rgba(0,0,0,0.4);
    }}
    .crop-box {{ width: 100%; height: 390px; overflow: hidden; background: #1c1c1c; }}
    .crop-box img {{ width: 1440px; transform: translate(-876px, -472px); display: block; }}
    .chip-1 {{ position: absolute; left: 76px; bottom: 56px; z-index: 5; }}
    .chip-2 {{ position: absolute; left: 378px; bottom: 56px; z-index: 5; }}
    </style></head><body>
    <div class="canvas">
      <div class="grid"></div>
      <div class="top">
        <div>
          <div class="pill"><span class="dot"></span>01 · REAL-TIME CAPTURE &amp; INSPECTION</div>
          <div class="title">实时 HTTPS 解密与结构化检视</div>
          <div class="sub">JSON / Hex / Protobuf 高亮 · gzip / brotli 自动解压 · 状态码高亮与备注归档</div>
        </div>
        <div class="tags">
          <div class="glass-chip"><span class="dot green"></span>HTTP/2 · RFC 8441</div>
          <div class="glass-chip"><span class="dot teal"></span>SSE &amp; WebSocket</div>
        </div>
      </div>
      <div class="main-win win"><img src="{main_uri}" alt="capture"></div>
      <div class="sub-label">Flutter 响应详情 · 自动解析与高亮</div>
      <div class="sub-win"><div class="crop-box"><img src="{flutter_uri}" alt="detail crop"></div></div>
      <div class="glass-chip chip-1"><span class="dot"></span>Pinning 站点自动降级直连</div>
      <div class="glass-chip chip-2"><span class="dot green"></span>429 / 502 异常一键定位</div>
    </div>
    </body></html>"""


def build_mobile_collab_html(qr_uri: str, android_uri: str) -> str:
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
    {BASE_CSS}
    .top {{ position: relative; z-index: 2; padding: 52px 76px 0; display: flex; justify-content: space-between; align-items: flex-end; }}
    .title {{ font-size: 40px; font-weight: 800; letter-spacing: -0.025em; margin-top: 12px; }}
    .sub {{ font-size: 16px; color: #9ca3af; margin-top: 6px; }}
    .stage {{
      position: relative; z-index: 2;
      margin: 44px 76px 0;
      display: grid;
      grid-template-columns: 1fr 1fr 410px;
      gap: 32px;
      align-items: center;
      height: 820px;
    }}
    .desk-card {{
      position: relative;
      border-radius: 18px; overflow: hidden;
      border: 1px solid rgba(255,255,255,0.14);
      background: #1d1e22;
      box-shadow: 0 32px 84px rgba(0,0,0,0.62);
    }}
    .desk-card .card-head {{
      padding: 14px 18px;
      display: flex; align-items: center; justify-content: space-between;
      border-bottom: 1px solid rgba(255,255,255,0.08);
      font-size: 13.5px; font-weight: 600; color: #e5e7eb;
    }}
    .desk-card .card-head span.tag {{
      font-size: 11px; color: #fcb334; background: rgba(252,179,52,0.14);
      padding: 3px 9px; border-radius: 999px;
    }}
    .qr-crop {{ width: 100%; height: 590px; overflow: hidden; position: relative; background: #1c1c1c; }}
    .qr-crop img {{ position: absolute; width: 1320px; left: 50%; top: 50%; transform: translate(-50%, -50%); }}
    .and-crop {{ width: 100%; height: 420px; overflow: hidden; position: relative; background: #1c1c1c; }}
    .and-crop img {{ position: absolute; width: 1380px; left: 50%; top: 50%; transform: translate(-50%, -50%); }}
    .info-strip {{
      padding: 18px 20px;
      background: rgba(255,255,255,0.03);
      border-top: 1px solid rgba(255,255,255,0.07);
      font-size: 13px; color: #9ca3af; line-height: 1.6;
    }}
    .info-strip b {{ color: #f3f4f6; }}

    /* 高保真 Android 手机模型（遵循 mobile/lib/theme/qing_theme.dart 深色配色） */
    .phone {{
      width: 376px;
      height: 778px;
      border-radius: 48px;
      padding: 12px;
      background: linear-gradient(145deg, #3c3e45 0%, #1c1d22 50%, #2a2b31 100%);
      box-shadow: 0 38px 94px rgba(0,0,0,0.72), inset 0 1px 1px rgba(255,255,255,0.28);
      margin: 0 auto;
    }}
    .phone-screen {{
      width: 100%; height: 100%;
      border-radius: 38px;
      background: #141518;
      overflow: hidden;
      display: flex;
      flex-direction: column;
      position: relative;
    }}
    .p-status {{
      height: 36px; padding: 12px 24px 0;
      display: flex; justify-content: space-between; align-items: center;
      font-size: 12px; font-weight: 600; color: #e5e7eb;
    }}
    .p-notch {{
      position: absolute; top: 10px; left: 50%; transform: translateX(-50%);
      width: 96px; height: 22px; border-radius: 999px; background: #09090b;
    }}
    .p-header {{
      padding: 14px 20px 12px;
      display: flex; justify-content: space-between; align-items: center;
    }}
    .p-title {{ font-size: 20px; font-weight: 700; color: #f3f4f6; }}
    .p-badge {{
      display: inline-flex; align-items: center; gap: 6px;
      font-size: 11px; font-weight: 600; color: #4ade80;
      background: rgba(74,222,128,0.12); border: 1px solid rgba(74,222,128,0.3);
      padding: 4px 10px; border-radius: 999px;
    }}
    .p-collab-card {{
      margin: 4px 16px 12px;
      padding: 13px 14px;
      border-radius: 16px;
      background: linear-gradient(135deg, rgba(252,179,52,0.14), rgba(255,255,255,0.03));
      border: 1px solid rgba(252,179,52,0.34);
    }}
    .p-collab-top {{ display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px; }}
    .p-collab-title {{ font-size: 13px; font-weight: 700; color: #fcb334; }}
    .p-collab-sub {{ font-size: 11.5px; color: #cbd5e1; }}
    .p-list {{ padding: 0 14px; display: flex; flex-direction: column; gap: 8px; flex: 1; }}
    .p-flow {{
      padding: 10px 12px;
      border-radius: 14px;
      background: rgba(255,255,255,0.04);
      border: 1px solid rgba(255,255,255,0.06);
    }}
    .p-flow.hl {{ border-color: rgba(22,178,160,0.45); background: rgba(22,178,160,0.09); }}
    .p-row1 {{ display: flex; justify-content: space-between; align-items: center; margin-bottom: 4px; }}
    .p-method {{ font-size: 10.5px; font-weight: 700; color: #fcb334; font-family: Consolas, monospace; }}
    .p-code {{ font-size: 10.5px; font-weight: 700; color: #4ade80; font-family: Consolas, monospace; }}
    .p-code.warn {{ color: #fbbf24; }}
    .p-url {{ font-size: 11.5px; color: #f3f4f6; font-family: Consolas, monospace; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }}
    .p-meta {{ font-size: 10.5px; color: #9ca3af; margin-top: 3px; display: flex; justify-content: space-between; }}
    .p-nav {{
      margin: 10px 16px 14px;
      height: 56px;
      border-radius: 28px;
      background: rgba(34,36,42,0.88);
      border: 1px solid rgba(255,255,255,0.12);
      display: flex; align-items: center; justify-content: space-around;
      font-size: 11px; color: #9ca3af; font-weight: 600;
    }}
    .p-nav .active {{
      color: #1c1c1c; background: #fcb334; padding: 7px 16px; border-radius: 999px;
    }}
    </style></head><body>
    <div class="canvas">
      <div class="grid"></div>
      <div class="top">
        <div>
          <div class="pill"><span class="dot teal"></span>02 · MULTI-DEVICE COLLAB &amp; ANDROID FLUTTER</div>
          <div class="title">扫码即配对，Android Flutter 无痕解密</div>
          <div class="sub">桌面端真实证书二维码与 qing-cert-magisk 弹窗 + Android 端协同抓包视图（UI 源自 mobile/）</div>
        </div>
        <div class="glass-chip"><span class="dot green"></span>Android 8–17 · Magisk / KSU / APatch</div>
      </div>

      <div class="stage">
        <div class="desk-card">
          <div class="card-head">
            <span>局域网扫码安装证书</span>
            <span class="tag">Desktop Real UI</span>
          </div>
          <div class="qr-crop"><img src="{qr_uri}" alt="QR"></div>
        </div>

        <div class="desk-card">
          <div class="card-head">
            <span>Android 系统证书模块</span>
            <span class="tag">qing-cert-magisk</span>
          </div>
          <div class="and-crop"><img src="{android_uri}" alt="Android cert dialog"></div>
          <div class="info-strip">
            <b>槽位错位双路径设计</b>：Android 14–17 同时覆盖 <b>/system</b> 与 <b>/apex</b> 信任区，兼顾 WebView/Chrome 与新老版 <b>libflutter.so</b> HTTPS 抓包，零后台常驻。
          </div>
        </div>

        <div class="phone">
          <div class="phone-screen">
            <div class="p-notch"></div>
            <div class="p-status"><span>19:26</span><span>5G · 92%</span></div>
            <div class="p-header">
              <div class="p-title">qing Mobile</div>
              <div class="p-badge">● VPN 抓包中</div>
            </div>
            <div class="p-collab-card">
              <div class="p-collab-top">
                <span class="p-collab-title">已连接桌面端协同</span>
                <span style="font-size:10.5px;color:#4ade80">规则已同步</span>
              </div>
              <div class="p-collab-sub">192.168.1.24 · 系统 CA 已就绪 (Flutter 3.29)</div>
            </div>
            <div class="p-list">
              <div class="p-flow hl">
                <div class="p-row1"><span class="p-method">GET · HTTPS</span><span class="p-code">200 · 43ms</span></div>
                <div class="p-url">mobile.flutter-shop.dev/api/v3/feed</div>
                <div class="p-meta"><span>FlutterShop · BoringSSL</span><span>1.0 KB</span></div>
              </div>
              <div class="p-flow">
                <div class="p-row1"><span class="p-method">POST · HTTPS</span><span class="p-code">200 · 36ms</span></div>
                <div class="p-url">mobile.flutter-shop.dev/api/v3/cart</div>
                <div class="p-meta"><span>JSON · gzip</span><span>610 B</span></div>
              </div>
              <div class="p-flow">
                <div class="p-row1"><span class="p-method">GET · HTTPS</span><span class="p-code warn">429 · 21ms</span></div>
                <div class="p-url">api.aurora-cloud.dev/v2/billing/quota</div>
                <div class="p-meta"><span>触发突发限流</span><span>692 B</span></div>
              </div>
              <div class="p-flow">
                <div class="p-row1"><span class="p-method">POST · SSE</span><span class="p-code">200 · 123ms</span></div>
                <div class="p-url">stream.aurora-ai.dev/v1/chat</div>
                <div class="p-meta"><span>text/event-stream</span><span>936 B</span></div>
              </div>
            </div>
            <div class="p-nav">
              <span class="active">抓包</span>
              <span>工具</span>
              <span>协同</span>
              <span>设置</span>
            </div>
          </div>
        </div>
      </div>
    </div>
    </body></html>"""


def build_themes_html(dark_uri: str, light_uri: str, stats_uri: str) -> str:
    swatches = [
        ("#fcb334", "琥珀黄"), ("#057aff", "科技蓝"), ("#16b2a0", "薄荷青"),
        ("#63ba46", "青草绿"), ("#6064eb", "靛青紫"), ("#e0383e", "珊瑚红"),
        ("#f7509e", "樱花粉"), ("#989898", "石墨灰"),
    ]
    sw_html = "".join(
        f'<span style="display:inline-flex;align-items:center;gap:6px;padding:6px 11px;border-radius:999px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.1);font-size:12px;color:#e5e7eb">'
        f'<i style="width:10px;height:10px;border-radius:999px;background:{c};display:inline-block"></i>{n}</span>'
        for c, n in swatches
    )
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
    {BASE_CSS}
    .top {{ position: relative; z-index: 2; padding: 52px 76px 0; display: flex; justify-content: space-between; align-items: flex-end; }}
    .title {{ font-size: 40px; font-weight: 800; letter-spacing: -0.025em; margin-top: 12px; }}
    .sub {{ font-size: 16px; color: #9ca3af; margin-top: 6px; }}
    .compare {{
      position: relative; z-index: 2;
      margin: 38px 76px 0;
      width: 1768px; height: 730px;
      border-radius: 18px;
      overflow: hidden;
      border: 1px solid rgba(255,255,255,0.14);
      box-shadow: 0 36px 94px rgba(0,0,0,0.64);
      background: #1c1c1c;
    }}
    .compare img {{ position: absolute; left: 0; top: 0; width: 100%; height: auto; }}
    .compare .light-layer {{
      position: absolute; inset: 0;
      clip-path: polygon(54% 0, 100% 0, 100% 100%, 42% 100%);
    }}
    .split-line {{
      position: absolute; inset: 0; pointer-events: none;
    }}
    .badge-dark {{ position: absolute; left: 26px; bottom: 22px; z-index: 5; background: rgba(20,22,26,0.88); color: #f3f4f6; padding: 6px 14px; border-radius: 999px; font-size: 13px; font-weight: 600; border: 1px solid rgba(255,255,255,0.18); }}
    .badge-light {{ position: absolute; right: 26px; top: 20px; z-index: 5; background: rgba(255,255,255,0.92); color: #14171f; padding: 6px 14px; border-radius: 999px; font-size: 13px; font-weight: 600; border: 1px solid rgba(15,23,42,0.12); }}
    .stats-float {{
      position: absolute; right: 104px; bottom: 242px; width: 322px; z-index: 6;
      border-radius: 14px; overflow: hidden;
      border: 1.5px solid rgba(252,179,52,0.55);
      box-shadow: 0 28px 72px rgba(0,0,0,0.68);
      background: #1c1c1c;
    }}
    .stats-float-cap {{
      padding: 9px 14px; background: #232428; border-bottom: 1px solid rgba(255,255,255,0.08);
      font-size: 12px; font-weight: 700; color: #fcb334; display: flex; justify-content: space-between;
    }}
    .stats-crop {{ width: 322px; height: 356px; overflow: hidden; }}
    .stats-crop img {{ width: 1440px; transform: translate(-44px, -78px); display: block; }}
    .swatch-bar {{
      position: relative; z-index: 2;
      margin: 26px 76px 0;
      display: flex; align-items: center; justify-content: space-between;
    }}
    .swatches {{ display: flex; gap: 10px; flex-wrap: wrap; }}
    .sw-note {{ font-size: 13.5px; color: #9ca3af; font-weight: 600; }}
    </style></head><body>
    <div class="canvas">
      <div class="grid"></div>
      <div class="top">
        <div>
          <div class="pill"><span class="dot"></span>03 · THEMES, ACCENTS &amp; STATISTICS</div>
          <div class="title">深浅双主题、16 色强调色与流量统计报表</div>
          <div class="sub">深炭黑 × 清爽冷白无缝切换 · 15 套代码配色方案 · 按域名/状态码/类型实时聚合</div>
        </div>
        <div class="glass-chip"><span class="dot teal"></span>澎湃流体动效 · 实时跨窗口同步</div>
      </div>

      <div class="compare">
        <img src="{dark_uri}" alt="dark theme">
        <div class="light-layer"><img src="{light_uri}" alt="light theme"></div>
        <svg class="split-line" viewBox="0 0 1768 730" preserveAspectRatio="none">
          <line x1="955" y1="0" x2="742" y2="730" stroke="#fcb334" stroke-width="3.5" opacity="0.9"/>
        </svg>
        <div class="badge-dark">● 深色模式 · Dark Mode</div>
        <div class="badge-light">☀ 浅色模式 · Light Mode</div>
      </div>

      <div class="stats-float">
        <div class="stats-float-cap"><span>流量统计报表 · Traffic Stats</span><span>实时聚合</span></div>
        <div class="stats-crop"><img src="{stats_uri}" alt="stats"></div>
      </div>

      <div class="swatch-bar">
        <div class="swatches">{sw_html}</div>
        <div class="sw-note">16 套实时强调色 · 15 套代码高亮配色 · 本机字体可选</div>
      </div>
    </div>
    </body></html>"""


def build_video_poster_html(main_uri: str, icon_uri: str) -> str:
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
    {BASE_CSS}
    .bg-shot {{
      position: absolute; left: 50%; top: 54%; width: 1580px;
      transform: translate(-50%, -44%) perspective(1800px) rotateX(6deg);
      opacity: 0.42; filter: blur(1px);
      border-radius: 18px; overflow: hidden;
      border: 1px solid rgba(255,255,255,0.16);
      box-shadow: 0 40px 110px rgba(0,0,0,0.8);
    }}
    .bg-shot img {{ width: 100%; display: block; }}
    .scrim {{
      position: absolute; inset: 0;
      background: radial-gradient(circle at 50% 48%, rgba(13,15,19,0.28) 0%, rgba(13,15,19,0.86) 72%);
    }}
    .center {{
      position: relative; z-index: 4; height: 100vh;
      display: flex; flex-direction: column; align-items: center; justify-content: center;
      text-align: center; gap: 22px;
    }}
    .logo-row {{ display: flex; align-items: center; gap: 16px; }}
    .logo-row img {{ width: 58px; height: 58px; border-radius: 15px; box-shadow: 0 10px 30px rgba(0,0,0,0.5); }}
    .logo-row span {{ font-size: 48px; font-weight: 800; letter-spacing: -0.03em; }}
    .play-btn {{
      width: 112px; height: 112px; border-radius: 999px;
      background: rgba(252,179,52,0.92);
      border: 2px solid rgba(255,255,255,0.4);
      display: flex; align-items: center; justify-content: center;
      box-shadow: 0 0 0 18px rgba(252,179,52,0.18), 0 22px 60px rgba(0,0,0,0.65);
      margin: 6px 0;
    }}
    .h1 {{ font-size: 52px; font-weight: 800; letter-spacing: -0.03em; }}
    .h2 {{ font-size: 20px; color: #cbd5e1; max-width: 820px; }}
    .meta {{ display: flex; gap: 14px; margin-top: 8px; }}
    </style></head><body>
    <div class="canvas">
      <div class="grid"></div>
      <div class="bg-shot"><img src="{main_uri}" alt="bg"></div>
      <div class="scrim"></div>
      <div class="center">
        <div class="logo-row"><img src="{icon_uri}" alt="qing"><span>qing</span></div>
        <div class="play-btn">
          <svg viewBox="0 0 24 24" width="48" height="48" fill="#181611" style="margin-left:6px"><path d="M8 5.14v14l11-7-11-7z"/></svg>
        </div>
        <div class="h1">56 秒全功能精华演示视频</div>
        <div class="h2">Real-Time HTTPS Capture · Android Flutter &amp; QR Collab · Dual Themes &amp; Traffic Stats</div>
        <div class="meta">
          <div class="pill"><span class="dot"></span>1080p · 30fps · H.264 MP4</div>
          <div class="glass-chip">中英双语字幕 · Windows / macOS / Android</div>
        </div>
      </div>
    </div>
    </body></html>"""


def make_gif_from_clip(clip_name: str, out_name: str, fps: int = 12, width: int = 960) -> None:
    clip_dir = CLIPS_DIR / clip_name
    frames = sorted(clip_dir.glob("f_*.png"))
    if not frames:
        print(f"[compose] 跳过 {out_name}：未找到帧序列 {clip_dir}", flush=True)
        return

    ffmpeg = imageio_ffmpeg.get_ffmpeg_exe()
    TMP_DIR.mkdir(parents=True, exist_ok=True)
    # 抽帧生成临时列表以保证顺序可靠
    out_path = OUT_DIR / out_name
    palette = TMP_DIR / f"{clip_name}_pal.png"
    pattern = str(clip_dir / "f_%04d.png")

    cmd_pal = [
        ffmpeg, "-y", "-framerate", str(fps), "-i", pattern,
        "-vf", f"scale={width}:-1:flags=lanczos,palettegen=max_colors=160:stats_mode=diff",
        str(palette),
    ]
    subprocess.run(cmd_pal, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    cmd_gif = [
        ffmpeg, "-y", "-framerate", str(fps), "-i", pattern, "-i", str(palette),
        "-lavfi", f"scale={width}:-1:flags=lanczos [x]; [x][1:v] paletteuse=dither=bayer:bayer_scale=3:diff_mode=rectangle",
        "-loop", "0", str(out_path),
    ]
    subprocess.run(cmd_gif, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    mb = out_path.stat().st_size / (1024 * 1024)
    print(f"[compose] {out_name} ({width}px, {fps}fps, {mb:.2f} MB, {len(frames)} frames)", flush=True)


def main() -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    dark_uri = img_data_uri(RAW_DIR / "raw_main_dark.png")
    light_uri = img_data_uri(RAW_DIR / "raw_main_light.png")
    flutter_uri = img_data_uri(RAW_DIR / "raw_flutter_flow.png")
    stats_uri = img_data_uri(RAW_DIR / "raw_stats.png")
    qr_uri = img_data_uri(RAW_DIR / "raw_cert_qr.png")
    android_uri = img_data_uri(RAW_DIR / "raw_cert_android.png")
    icon_uri = img_data_uri(ICON_PATH)

    with sync_playwright() as p:
        browser = p.chromium.launch(channel="msedge", headless=True, args=["--disable-gpu-sandbox"])
        page = browser.new_page(device_scale_factor=1)

        render_html_to_png(page, build_hero_html(dark_uri, icon_uri, light=False), OUT_DIR / "hero-dark.png", 1920, 1200)
        render_html_to_png(page, build_hero_html(light_uri, icon_uri, light=True), OUT_DIR / "hero-light.png", 1920, 1200)
        render_html_to_png(page, build_capture_inspect_html(dark_uri, flutter_uri), OUT_DIR / "capture-inspect.png", 1920, 1200)
        render_html_to_png(page, build_mobile_collab_html(qr_uri, android_uri), OUT_DIR / "mobile-collab-flutter.png", 1920, 1200)
        render_html_to_png(page, build_themes_html(dark_uri, light_uri, stats_uri), OUT_DIR / "themes-appearance.png", 1920, 1200)
        render_html_to_png(page, build_video_poster_html(dark_uri, icon_uri), OUT_DIR / "video-poster.png", 1920, 1080)

        browser.close()

    make_gif_from_clip("clip_capture_inspect", "demo-capture-inspect.gif", fps=15, width=960)
    make_gif_from_clip("clip_mobile_cert", "demo-mobile-cert.gif", fps=15, width=960)
    make_gif_from_clip("clip_theme_stats", "demo-theme-stats.gif", fps=15, width=960)
    print("[compose] 全部精装图片与轻量化动图合成完成！", flush=True)


if __name__ == "__main__":
    main()
