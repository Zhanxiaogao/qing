#!/usr/bin/env python3
"""隔离式真实 qing 界面与 100% 真实鼠标交互片段采集脚本。

安全承诺：
- 仅编译/启动独立的无壳内核 `dist/showcase/_tmp/qingcore.exe`，绝不触碰 `本体/qing.exe`。
- 使用独立临时沙箱目录 (`dist/showcase/_tmp/sandbox`)，绝不修改 `%APPDATA%/qing/config.json`。
- 流量全部来自本地 `mock_upstream.py`，零外网依赖、零隐私数据。

交互真实性设计：
- 光标坐标**不使用** CSS transition，每一帧都先调用真实 `page.mouse.move(x, y)`，再同步定位视觉光标并截图，
  保证视觉光标与真实鼠标事件坐标 0px 误差、0 延迟，完整呈现真实 `:hover`、tooltip、按下涟漪与界面切换动画。
"""

from __future__ import annotations

import json
import os
import shutil
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

from playwright.sync_api import Locator, Page, sync_playwright

sys.path.insert(0, str(Path(__file__).resolve().parent))
from mock_upstream import MockUpstreamServer

ROOT = Path(__file__).resolve().parents[2]
CORE_DIR = ROOT / "src" / "core"
WORK_DIR = ROOT / "dist" / "showcase"
TMP_DIR = WORK_DIR / "_tmp"
RAW_DIR = WORK_DIR / "_raw"
CLIPS_DIR = WORK_DIR / "_clips"
CORE_BIN = TMP_DIR / "qingcore.exe"
SANDBOX_DIR = TMP_DIR / "sandbox"

DOMAINS = [
    "api.aurora-cloud.dev",
    "stream.aurora-ai.dev",
    "mobile.flutter-shop.dev",
    "cdn.aurora-static.dev",
]


def resolve_go() -> str:
    env_go = os.environ.get("QING_GO", "").strip()
    if env_go and Path(env_go).is_file():
        return env_go
    for cand in (
        Path(r"D:\AndroidDev\go\bin\go.exe"),
        Path(r"C:\Program Files\Go\bin\go.exe"),
    ):
        if cand.is_file():
            return str(cand)
    return shutil.which("go") or "go"


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


def api_json(
    api_base: str,
    method: str,
    path: str,
    payload: Any | None = None,
    timeout: float = 10.0,
) -> Any:
    data = None
    headers = {}
    if payload is not None:
        data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(f"{api_base}{path}", data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode("utf-8", errors="replace")
        return json.loads(raw) if raw.strip() else None


def wait_health(api_base: str, timeout: float = 20.0) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(f"{api_base}/api/health", timeout=1.5) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.2)
    raise RuntimeError(f"等待 {api_base}/api/health 超时")


def build_core() -> None:
    TMP_DIR.mkdir(parents=True, exist_ok=True)
    go_bin = resolve_go()
    env = os.environ.copy()
    env["CGO_ENABLED"] = "0"
    env.setdefault("GOTOOLCHAIN", "local")
    if Path(r"D:\cmfa\toolchain\gopath").is_dir():
        env.setdefault("GOPATH", r"D:\cmfa\toolchain\gopath")
    if Path(r"D:\cmfa\toolchain\gocache").is_dir():
        env.setdefault("GOCACHE", r"D:\cmfa\toolchain\gocache")
    print("[capture] 编译隔离内核 qingcore.exe (-tags http2legacy)...", flush=True)
    res = subprocess.run(
        [go_bin, "build", "-tags", "http2legacy", "-o", str(CORE_BIN), "./cmd/core"],
        cwd=str(CORE_DIR),
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if res.returncode != 0:
        raise RuntimeError(f"go build 失败:\n{res.stderr}\n{res.stdout}")
    print(f"[capture] 内核就绪: {CORE_BIN}", flush=True)


def send_via_proxy(
    proxy_port: int,
    method: str,
    url: str,
    headers: dict[str, str] | None = None,
    body: bytes | None = None,
) -> int:
    proxy_url = f"http://127.0.0.1:{proxy_port}"
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({"http": proxy_url, "https": proxy_url}))
    req_headers = {"Connection": "close"}
    if headers:
        req_headers.update(headers)
    req = urllib.request.Request(url, data=body, headers=req_headers, method=method)
    try:
        with opener.open(req, timeout=8) as resp:
            _ = resp.read()
            return resp.status
    except urllib.error.HTTPError as e:
        _ = e.read()
        return e.code


def seed_traffic_and_rules(api_base: str, proxy_port: int, mock_port: int) -> None:
    rules_lines = "\n".join(f"127.0.0.1:{mock_port} {d}" for d in DOMAINS)
    api_json(
        api_base,
        "PUT",
        "/api/hosts",
        {
            "enabled": True,
            "deviceScope": "all",
            "profiles": [
                {
                    "id": "showcase-mock",
                    "name": "Showcase Demo Hosts",
                    "enabled": True,
                    "deviceScope": "inherit",
                    "rules": rules_lines,
                }
            ],
        },
    )
    api_json(api_base, "POST", "/api/capturing", {"enable": True})
    time.sleep(0.3)

    ua_web = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0"
    ua_flutter = "Dart/3.7 (dart:io) FlutterShop/2.4.1 Android/15"
    base_json_hdr = {"Content-Type": "application/json", "Accept": "application/json", "User-Agent": ua_web}

    plan = [
        ("GET", "http://cdn.aurora-static.dev/assets/theme.css", {"User-Agent": ua_web, "Accept": "text/css"}, None),
        ("GET", "http://cdn.aurora-static.dev/assets/app.bundle.js", {"User-Agent": ua_web, "Accept": "*/*"}, None),
        ("GET", "http://cdn.aurora-static.dev/assets/hero-banner.svg", {"User-Agent": ua_web, "Accept": "image/svg+xml"}, None),
        ("GET", "http://api.aurora-cloud.dev/v2/auth/session", {**base_json_hdr, "Authorization": "Bearer eyJhbGciOiJIUzI1NiJ9.aurora_demo_token"}, None),
        ("GET", "http://api.aurora-cloud.dev/v2/users/profile", base_json_hdr, None),
        ("GET", "http://api.aurora-cloud.dev/v2/catalog/products?category=devtools&page=1", {**base_json_hdr, "Accept-Encoding": "gzip"}, None),
        ("PUT", "http://api.aurora-cloud.dev/v2/feature-flags/canary", base_json_hdr, json.dumps({"flag": "http2-extended-connect", "enabled": True}).encode("utf-8")),
        ("POST", "http://mobile.flutter-shop.dev/api/v3/cart/sync", {"Content-Type": "application/json", "User-Agent": ua_flutter}, json.dumps({"items": 3, "coupon": "DEV2026"}).encode("utf-8")),
        ("GET", "http://mobile.flutter-shop.dev/api/v3/feed/discover?tab=featured", {"Accept": "application/json", "User-Agent": ua_flutter}, None),
        ("GET", "http://api.aurora-cloud.dev/v2/billing/quota", base_json_hdr, None),
        ("POST", "http://api.aurora-cloud.dev/v2/webhooks/dispatch", base_json_hdr, json.dumps({"event": "order.paid", "target": "partner_demo"}).encode("utf-8")),
        ("POST", "http://stream.aurora-ai.dev/v1/chat/completions", {"Content-Type": "application/json", "Accept": "text/event-stream", "User-Agent": ua_web}, json.dumps({"model": "aurora-fast-3", "stream": True, "messages": [{"role": "user", "content": "诊断 429 限流原因"}]}).encode("utf-8")),
        ("POST", "http://api.aurora-cloud.dev/v2/orders/checkout", base_json_hdr, json.dumps({"sku": "qing-desktop-pro", "qty": 1, "currency": "CNY"}).encode("utf-8")),
        ("GET", "http://api.aurora-cloud.dev/v2/workspace/overview", {**base_json_hdr, "X-Client-Version": "v1.1.0"}, None),
    ]

    print(f"[capture] 发送 {len(plan)} 条模拟业务请求...", flush=True)
    for m, u, h, b in plan:
        try:
            code = send_via_proxy(proxy_port, m, u, h, b)
            print(f"  {m:4s} {code} {u}", flush=True)
        except Exception as e:
            print(f"  {m:4s} ERR {u}: {e}", flush=True)

    time.sleep(0.5)

    try:
        flows_resp = api_json(api_base, "GET", "/api/flows")
        flows = flows_resp if isinstance(flows_resp, list) else (flows_resp or {}).get("flows", [])
        for f in flows:
            fid = str(f.get("id", ""))
            url = str(f.get("url", ""))
            status = int(f.get("status", 0) or 0)
            if status == 429:
                api_json(api_base, "POST", "/api/flows/highlight", {"ids": [fid], "value": "yellow"})
                api_json(api_base, "POST", "/api/flows/remark", {"ids": [fid], "value": "触发突发限流"})
            elif status == 502:
                api_json(api_base, "POST", "/api/flows/highlight", {"ids": [fid], "value": "red"})
                api_json(api_base, "POST", "/api/flows/remark", {"ids": [fid], "value": "上游连接重置"})
            elif "flutter-shop" in url and "feed" in url:
                api_json(api_base, "POST", "/api/flows/highlight", {"ids": [fid], "value": "teal"})
                api_json(api_base, "POST", "/api/flows/remark", {"ids": [fid], "value": "Android Flutter"})
            elif "workspace/overview" in url:
                api_json(api_base, "POST", "/api/flows/highlight", {"ids": [fid], "value": "green"})
    except Exception as e:
        print(f"[capture] 高亮/备注设置跳过: {e}", flush=True)


def _ease_in_out_cubic(t: float) -> float:
    return 4 * t * t * t if t < 0.5 else 1 - pow(-2 * t + 2, 3) / 2


class SmoothCursorRecorder:
    """零延迟、像素级同步的真实鼠标交互逐帧录制器。"""

    def __init__(self, page: Page, clip_dir: Path) -> None:
        self.page = page
        self.clip_dir = clip_dir
        self.clip_dir.mkdir(parents=True, exist_ok=True)
        self.idx = 0
        self.x = 720.0
        self.y = 450.0
        self._install_overlay()
        self._sync_cursor(self.x, self.y, pressed=False, visible=True)

    def _install_overlay(self) -> None:
        self.page.evaluate(
            """() => {
                document.getElementById('__scCursor')?.remove();
                document.getElementById('__scRipple')?.remove();

                const c = document.createElement('div');
                c.id = '__scCursor';
                c.innerHTML = `<svg width="26" height="26" viewBox="0 0 24 24" fill="none" style="filter:drop-shadow(0 2px 5px rgba(0,0,0,0.55))">
                  <path d="M5.2 2.8L19.0 11.2L12.6 12.8L10.1 19.4L5.2 2.8Z" fill="#FFFFFF" stroke="#141518" stroke-width="1.65" stroke-linejoin="round"/>
                </svg>`;
                Object.assign(c.style, {
                    position: 'fixed', left: '-80px', top: '-80px',
                    zIndex: '2147483647', pointerEvents: 'none',
                    transformOrigin: '5px 3px',
                    transform: 'translate(-5px, -3px) scale(1)',
                });
                document.body.appendChild(c);

                const r = document.createElement('div');
                r.id = '__scRipple';
                Object.assign(r.style, {
                    position: 'fixed', left: '-80px', top: '-80px',
                    width: '32px', height: '32px', borderRadius: '999px',
                    border: '2.5px solid #fcb334',
                    background: 'rgba(252,179,52,0.18)',
                    opacity: '0', pointerEvents: 'none',
                    zIndex: '2147483646',
                    transform: 'translate(-50%, -50%) scale(0.35)',
                });
                document.body.appendChild(r);

                window.__scSyncCursor = (x, y, pressed, visible) => {
                    c.style.left = x + 'px';
                    c.style.top = y + 'px';
                    c.style.opacity = visible ? '1' : '0';
                    c.style.transform = pressed
                        ? 'translate(-5px, -3px) scale(0.84)'
                        : 'translate(-5px, -3px) scale(1)';
                };
                window.__scSetRipple = (x, y, progress) => {
                    if (progress < 0 || progress >= 1) {
                        r.style.opacity = '0';
                        return;
                    }
                    const sc = 0.35 + progress * 1.45;
                    const op = (1 - progress) * 0.92;
                    r.style.left = x + 'px';
                    r.style.top = y + 'px';
                    r.style.transform = `translate(-50%, -50%) scale(${sc.toFixed(3)})`;
                    r.style.opacity = op.toFixed(3);
                };
            }"""
        )

    def _sync_cursor(self, x: float, y: float, pressed: bool = False, visible: bool = True) -> None:
        self.page.evaluate(
            f"window.__scSyncCursor && window.__scSyncCursor({x:.1f}, {y:.1f}, {'true' if pressed else 'false'}, {'true' if visible else 'false'})"
        )

    def _set_ripple(self, x: float, y: float, progress: float) -> None:
        self.page.evaluate(f"window.__scSetRipple && window.__scSetRipple({x:.1f}, {y:.1f}, {progress:.3f})")

    def snap(self, wait_ms: int = 16) -> None:
        if wait_ms > 0:
            self.page.wait_for_timeout(wait_ms)
        self.page.screenshot(path=str(self.clip_dir / f"f_{self.idx:04d}.png"), animations="allow")
        self.idx += 1

    def hold(self, frames: int, step_ms: int = 42) -> None:
        for _ in range(frames):
            self.snap(step_ms)

    def glide_to(self, tx: float, ty: float, frames: int = 10, step_ms: int = 20) -> None:
        sx, sy = self.x, self.y
        for i in range(1, frames + 1):
            t = _ease_in_out_cubic(i / frames)
            nx = sx + (tx - sx) * t
            ny = sy + (ty - sy) * t
            self.page.mouse.move(nx, ny)
            self._sync_cursor(nx, ny, pressed=False, visible=True)
            self.snap(step_ms)
        self.x, self.y = tx, ty

    def click_at(self, tx: float, ty: float, hold_before: int = 3, hold_after: int = 12, glide_frames: int = 10) -> None:
        self.glide_to(tx, ty, frames=glide_frames)
        # 悬停停顿，让真实 :hover 与 tooltip 清晰呈现
        self.hold(hold_before, step_ms=45)

        # 按下瞬间：真实 mousedown + 光标微缩 + 涟漪起波
        self.page.mouse.down()
        self._sync_cursor(tx, ty, pressed=True, visible=True)
        self._set_ripple(tx, ty, 0.08)
        self.snap(28)
        self._set_ripple(tx, ty, 0.24)
        self.snap(28)

        # 抬起触发真实点击回调，同时逐帧扩散涟漪并完整捕获界面响应动画
        self.page.mouse.up()
        self._sync_cursor(tx, ty, pressed=False, visible=True)
        for i in range(hold_after):
            prog = 0.36 + (i + 1) * 0.14
            self._set_ripple(tx, ty, prog if prog < 1.0 else -1.0)
            self.snap(45)
        self._set_ripple(tx, ty, -1.0)

    def click_locator(
        self,
        loc: Locator,
        x_ratio: float = 0.5,
        y_ratio: float = 0.5,
        max_x_offset: float | None = None,
        hold_before: int = 3,
        hold_after: int = 12,
        glide_frames: int = 10,
    ) -> bool:
        if loc.count() == 0 or not loc.is_visible():
            return False
        box = loc.bounding_box()
        if not box or box["width"] < 2 or box["height"] < 2:
            return False
        ox = box["width"] * x_ratio
        if max_x_offset is not None:
            ox = min(ox, max_x_offset)
        tx = box["x"] + ox
        ty = box["y"] + box["height"] * y_ratio
        self.click_at(tx, ty, hold_before=hold_before, hold_after=hold_after, glide_frames=glide_frames)
        return True


def close_all_modals(page: Page) -> None:
    page.evaluate(
        """() => {
            const qrClose = document.getElementById('btnQrClose');
            if (qrClose && qrClose.offsetParent !== null) qrClose.click();
            document.querySelectorAll('.overlay.show, .overlay.open, .rpd.show, .rpd.open, .modal.show, .modal.open, .drawer.show, .drawer.open, .qr-mask.show, .qr-mask.open').forEach(el => {
                el.classList.remove('show', 'open');
            });
            ['androidCertOverlay','androidCertDlg','certOverlay','certDlg','qrOverlay','qrDlg','setDrawer','setOverlay'].forEach(id => {
                const el = document.getElementById(id);
                if (el) el.classList.remove('show', 'open');
            });
            const s = document.getElementById('toolStats');
            if (s && s.classList.contains('on')) s.click();
        }"""
    )
    page.wait_for_timeout(240)


def capture_raw_and_clips(api_base: str) -> None:
    RAW_DIR.mkdir(parents=True, exist_ok=True)
    if CLIPS_DIR.exists():
        shutil.rmtree(CLIPS_DIR)
    CLIPS_DIR.mkdir(parents=True, exist_ok=True)

    with sync_playwright() as p:
        browser = p.chromium.launch(channel="msedge", headless=True, args=["--disable-gpu-sandbox"])
        ctx = browser.new_context(viewport={"width": 1440, "height": 900}, device_scale_factor=1)
        page = ctx.new_page()

        api_json(api_base, "POST", "/api/theme", {"theme": "dark", "mode": "dark"})
        page.goto(f"{api_base}/", wait_until="networkidle", timeout=30000)
        page.wait_for_timeout(1100)

        def click_flow_and_wait_detail(kw: str) -> None:
            row = page.locator("tr[data-id]", has_text=kw).first
            if row.count() > 0:
                row.click(timeout=5000)
                page.evaluate("() => { if (typeof openDetail === 'function') openDetail(); }")
                page.wait_for_timeout(550)

        def ensure_resp_body_tab() -> None:
            for label in ("响应体", "Body", "JSON"):
                btn = page.locator("#resSubTabs button, .qd-subtabs button", has_text=label).first
                if btn.count() > 0 and btn.is_visible():
                    btn.click(timeout=2500)
                    page.wait_for_timeout(250)
                    return

        # ── 1) 高清原始静图 ──
        click_flow_and_wait_detail("workspace/overview")
        ensure_resp_body_tab()
        page.wait_for_timeout(500)
        page.screenshot(path=str(RAW_DIR / "raw_main_dark.png"))
        print("[capture] saved raw_main_dark.png", flush=True)

        click_flow_and_wait_detail("flutter-shop")
        ensure_resp_body_tab()
        page.wait_for_timeout(350)
        page.screenshot(path=str(RAW_DIR / "raw_flutter_flow.png"))
        print("[capture] saved raw_flutter_flow.png", flush=True)

        click_flow_and_wait_detail("workspace/overview")
        ensure_resp_body_tab()
        api_json(api_base, "POST", "/api/theme", {"theme": "light", "mode": "light"})
        page.evaluate("() => { if (typeof applyTheme === 'function') applyTheme('light'); document.documentElement.setAttribute('data-theme', 'light'); }")
        page.wait_for_timeout(600)
        page.screenshot(path=str(RAW_DIR / "raw_main_light.png"))
        print("[capture] saved raw_main_light.png", flush=True)

        api_json(api_base, "POST", "/api/theme", {"theme": "dark", "mode": "dark"})
        page.evaluate("() => { if (typeof applyTheme === 'function') applyTheme('dark'); document.documentElement.setAttribute('data-theme', 'dark'); }")
        page.wait_for_timeout(450)

        # 干净的证书二维码弹窗（因监听 0.0.0.0，无 127.0.0.1 警告条）
        page.locator("#tbQr").click(timeout=5000)
        page.wait_for_timeout(650)
        page.screenshot(path=str(RAW_DIR / "raw_cert_qr.png"))
        print("[capture] saved raw_cert_qr.png", flush=True)
        close_all_modals(page)

        # 证书管理与 Android 模块弹窗
        page.evaluate("() => { if (typeof openCertModal === 'function') openCertModal(); }")
        page.wait_for_timeout(600)
        page.evaluate("() => { const b = document.getElementById('btnCertOpenAndroid'); if (b) b.click(); }")
        page.wait_for_timeout(500)
        page.evaluate("() => { ['certOverlay','certDlg'].forEach(id => document.getElementById(id)?.classList.remove('show','open')); }")
        page.wait_for_timeout(150)
        page.screenshot(path=str(RAW_DIR / "raw_cert_android.png"))
        print("[capture] saved raw_cert_android.png", flush=True)
        close_all_modals(page)

        # 统计面板静图
        page.locator("#toolStats").click(timeout=5000)
        page.wait_for_timeout(600)
        page.screenshot(path=str(RAW_DIR / "raw_stats.png"))
        print("[capture] saved raw_stats.png", flush=True)
        page.locator("#toolStats").click(timeout=5000)
        page.wait_for_timeout(250)

        # 外观设置页面静图（真实点击 #toolSettings）
        page.locator("#toolSettings").click(timeout=5000)
        page.wait_for_timeout(650)
        page.screenshot(path=str(RAW_DIR / "raw_settings_appearance.png"))
        print("[capture] saved raw_settings_appearance.png", flush=True)
        page.keyboard.press("Escape")
        page.wait_for_timeout(300)

        # ── 2) 重录 3 段 100% 真实鼠标交互帧序列 ──
        # 重新加载干净主页避免状态残留
        page.goto(f"{api_base}/", wait_until="networkidle", timeout=20000)
        page.wait_for_timeout(900)
        click_flow_and_wait_detail("workspace/overview")
        ensure_resp_body_tab()
        page.wait_for_timeout(400)

        # Clip 1: 实时抓包切换行 + 切换响应头/响应体标签 + 点选 429 异常
        rec1 = SmoothCursorRecorder(page, CLIPS_DIR / "clip_capture_inspect")
        rec1.hold(8)
        rec1.click_locator(page.locator("tr[data-id]", has_text="orders/checkout").first, max_x_offset=260, hold_before=4, hold_after=14, glide_frames=10)
        rec1.click_locator(page.locator("tr[data-id]", has_text="flutter-shop").first, max_x_offset=260, hold_before=4, hold_after=14, glide_frames=10)
        hdr_tab = page.locator("#resSubTabs button, .qd-subtabs button", has_text="响应头").first
        if hdr_tab.count() > 0 and hdr_tab.is_visible():
            rec1.click_locator(hdr_tab, hold_before=3, hold_after=11, glide_frames=9)
        body_tab = page.locator("#resSubTabs button, .qd-subtabs button", has_text="响应体").first
        if body_tab.count() > 0 and body_tab.is_visible():
            rec1.click_locator(body_tab, hold_before=3, hold_after=10, glide_frames=8)
        rec1.click_locator(page.locator("tr[data-id]", has_text="billing/quota").first, max_x_offset=260, hold_before=4, hold_after=14, glide_frames=10)
        print(f"[capture] clip_capture_inspect: {rec1.idx} frames", flush=True)

        # Clip 2: 顶部真实点击 #tbQr 弹出干净二维码 -> 点击 #btnQrClose 关闭 -> 打开证书管理与 Android 证书弹窗
        close_all_modals(page)
        rec2 = SmoothCursorRecorder(page, CLIPS_DIR / "clip_mobile_cert")
        rec2.hold(7)
        rec2.click_locator(page.locator("#tbQr"), hold_before=5, hold_after=18, glide_frames=12)
        rec2.click_locator(page.locator("#btnQrClose"), hold_before=4, hold_after=9, glide_frames=10)
        # 真实点击顶部菜单「证书」查看证书管理
        cert_menu = page.locator(".menuitem", has_text="证书").first
        if cert_menu.count() > 0 and cert_menu.is_visible():
            rec2.click_locator(cert_menu, hold_before=4, hold_after=8, glide_frames=10)
            cert_item = page.locator(".menu-item, .dd-item, [role='menuitem']", has_text="证书管理").first
            if cert_item.count() > 0 and cert_item.is_visible():
                rec2.click_locator(cert_item, hold_before=3, hold_after=14, glide_frames=8)
            else:
                page.keyboard.press("Escape")
                page.evaluate("() => { if (typeof openCertModal === 'function') openCertModal(); }")
                rec2.hold(14)
        else:
            page.evaluate("() => { if (typeof openCertModal === 'function') openCertModal(); }")
            rec2.hold(14)
        # 若移动端 Tab 或 USB 安装按钮可见则真实点击
        and_btn = page.locator("#btnCertOpenAndroid")
        if and_btn.count() > 0 and and_btn.is_visible():
            rec2.click_locator(and_btn, hold_before=4, hold_after=16, glide_frames=10)
        else:
            rec2.hold(10)
        print(f"[capture] clip_mobile_cert: {rec2.idx} frames", flush=True)

        # Clip 3: 真实点击 #toolSettings -> 点浅色 -> 点深色 -> 点蓝/青/琥珀强调色 -> 关闭 -> 点 #toolStats
        close_all_modals(page)
        click_flow_and_wait_detail("workspace/overview")
        ensure_resp_body_tab()
        rec3 = SmoothCursorRecorder(page, CLIPS_DIR / "clip_theme_stats")
        rec3.hold(7)
        rec3.click_locator(page.locator("#toolSettings"), hold_before=4, hold_after=12, glide_frames=11)
        light_btn = page.locator('#themeRow .theme-btn[data-theme="light"]')
        if light_btn.count() > 0 and light_btn.is_visible():
            rec3.click_locator(light_btn, hold_before=4, hold_after=14, glide_frames=10)
        dark_btn = page.locator('#themeRow .theme-btn[data-theme="dark"]')
        if dark_btn.count() > 0 and dark_btn.is_visible():
            rec3.click_locator(dark_btn, hold_before=4, hold_after=11, glide_frames=8)
        for acc in ("#057aff", "#16b2a0", "#fcb334"):
            sw = page.locator(f'#accRow .acc-sw[data-acc="{acc}"]')
            if sw.count() > 0 and sw.is_visible():
                rec3.click_locator(sw, hold_before=2, hold_after=9, glide_frames=8)
        page.keyboard.press("Escape")
        rec3.hold(6)
        rec3.click_locator(page.locator("#toolStats"), hold_before=4, hold_after=18, glide_frames=11)
        print(f"[capture] clip_theme_stats: {rec3.idx} frames", flush=True)

        browser.close()


def main() -> None:
    build_core()
    if SANDBOX_DIR.exists():
        shutil.rmtree(SANDBOX_DIR, ignore_errors=True)
    cert_dir = SANDBOX_DIR / "certs"
    cfg_dir = SANDBOX_DIR / "cfg"
    cert_dir.mkdir(parents=True, exist_ok=True)
    cfg_dir.mkdir(parents=True, exist_ok=True)

    mock = MockUpstreamServer()
    mock_port = mock.start()
    proxy_port = free_port()
    api_port = free_port()
    api_base = f"http://127.0.0.1:{api_port}"

    env = os.environ.copy()
    env["QING_CONFIG_DIR"] = str(cfg_dir)
    env["QING_CERT_GATE"] = "0"

    # 使用 :<proxy_port> 监听以便证书二维码弹窗展示真实局域网地址而无 127.0.0.1 警告条
    proc = subprocess.Popen(
        [
            str(CORE_BIN),
            "-addr",
            f":{proxy_port}",
            "-api",
            f"127.0.0.1:{api_port}",
            "-certdir",
            str(cert_dir),
        ],
        env=env,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    try:
        wait_health(api_base)
        print(f"[capture] 隔离内核已就绪 api={api_base} proxy=:{proxy_port} mock=127.0.0.1:{mock_port}", flush=True)
        seed_traffic_and_rules(api_base, proxy_port, mock_port)
        capture_raw_and_clips(api_base)
        print("[capture] 全部真实交互帧与高清原始图采集完成！", flush=True)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
        mock.stop()


if __name__ == "__main__":
    main()
