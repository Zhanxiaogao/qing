#!/usr/bin/env python3
"""本地脱敏模拟上游服务（供 showcase 截图与演示视频自动采集使用）。

特性：
- 仅监听 127.0.0.1 随机空闲端口，零外网依赖、零隐私数据。
- 按 Host 头与请求路径返回美观、真实的 REST / JSON / SSE / Flutter / 静态资源响应。
- 带轻微真实感延迟，使 qing 流量列表的耗时、大小、状态码、统计报表饱满自然。
"""

from __future__ import annotations

import gzip
import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import urlparse


HERO_SVG = """<svg xmlns="http://www.w3.org/2000/svg" width="800" height="420" viewBox="0 0 800 420">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#1c1d22"/>
      <stop offset="100%" stop-color="#2b261d"/>
    </linearGradient>
    <radialGradient id="glow" cx="72%" cy="28%" r="48%">
      <stop offset="0%" stop-color="#fcb334" stop-opacity="0.32"/>
      <stop offset="100%" stop-color="#fcb334" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <rect width="800" height="420" rx="24" fill="url(#bg)"/>
  <rect width="800" height="420" rx="24" fill="url(#glow)"/>
  <text x="56" y="196" fill="#f3f4f6" font-family="Segoe UI, sans-serif" font-size="44" font-weight="700">Aurora Cloud Console</text>
  <text x="56" y="246" fill="#fcb334" font-family="Consolas, monospace" font-size="20">HTTP/2 · TLS 1.3 · Global Edge Ready</text>
</svg>
"""

BUNDLE_JS = (
    "/* Aurora Cloud Web Console Runtime (Demo Asset) */\n"
    "export const bootstrap = (config) => ({\n"
    "  region: config.region || 'ap-east-1',\n"
    "  telemetry: true,\n"
    "  version: '2.8.4',\n"
    "});\n"
    + ("// module chunk verified\n" * 60)
)

THEME_CSS = (
    ":root { --aurora-accent: #fcb334; --aurora-bg: #1c1c1c; --aurora-fg: #eceef2; }\n"
    ".aurora-card { border-radius: 12px; background: rgba(255,255,255,.04); padding: 16px; }\n"
    + (".aurora-grid { display: grid; gap: 12px; }\n" * 24)
)


def _json_bytes(payload: Any) -> bytes:
    return json.dumps(payload, ensure_ascii=False, indent=2).encode("utf-8")


class MockUpstreamHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
        return

    def _read_body(self) -> bytes:
        length = int(self.headers.get("Content-Length") or "0")
        if length <= 0:
            return b""
        return self.rfile.read(length)

    def _send(
        self,
        status: int,
        body: bytes,
        content_type: str,
        extra_headers: dict[str, str] | None = None,
        delay_ms: int = 24,
        gzip_encode: bool = False,
    ) -> None:
        if delay_ms > 0:
            time.sleep(delay_ms / 1000.0)
        payload = body
        headers: dict[str, str] = {
            "Content-Type": content_type,
            "X-Request-Id": f"req_{int(time.time() * 1000) % 1000000:06d}",
            "X-Aurora-Edge": "ap-east-03",
            "Cache-Control": "no-store" if "json" in content_type else "public, max-age=3600",
        }
        if gzip_encode:
            payload = gzip.compress(body)
            headers["Content-Encoding"] = "gzip"
            headers["Vary"] = "Accept-Encoding"
        if extra_headers:
            headers.update(extra_headers)
        headers["Content-Length"] = str(len(payload))
        self.send_response(status)
        for k, v in headers.items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(payload)

    def _handle(self) -> None:
        host = (self.headers.get("Host") or "").split(":")[0].lower()
        parsed = urlparse(self.path)
        path = parsed.path
        _ = self._read_body()

        # ── stream.aurora-ai.dev ──
        if "aurora-ai" in host or path.startswith("/v1/chat/"):
            time.sleep(0.06)
            chunks = [
                'data: {"id":"chatcmpl_9f2a","model":"aurora-fast-3","delta":{"role":"assistant","content":"已检测到 "}}\n\n',
                'data: {"id":"chatcmpl_9f2a","model":"aurora-fast-3","delta":{"content":"GET /v2/billing/quota 返回 429，"}}\n\n',
                'data: {"id":"chatcmpl_9f2a","model":"aurora-fast-3","delta":{"content":"建议开启指数退避并检查令牌配额。"}}\n\n',
                "data: [DONE]\n\n",
            ]
            raw = "".join(chunks).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("X-Accel-Buffering", "no")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            for c in chunks:
                self.wfile.write(c.encode("utf-8"))
                self.wfile.flush()
                time.sleep(0.02)
            return

        # ── mobile.flutter-shop.dev ──
        if "flutter-shop" in host or path.startswith("/api/v3/"):
            if path == "/api/v3/feed/discover":
                self._send(
                    200,
                    _json_bytes(
                        {
                            "ok": True,
                            "client": {
                                "runtime": "Flutter 3.29 / Dart 3.7",
                                "platform": "android-15",
                                "tls": "BoringSSL (libflutter.so)",
                                "proxyMode": "TUN + System CA",
                            },
                            "feed": [
                                {"id": "sku_2041", "title": "桌面机械键盘 · 琥珀轴", "price": 599, "stock": 42},
                                {"id": "sku_2088", "title": "USB4 扩展坞 10-in-1", "price": 329, "stock": 18},
                                {"id": "sku_2104", "title": "4K 便携显示器 15.6\"", "price": 1299, "stock": 9},
                            ],
                            "cursor": "eyJwYWdlIjoyLCJ0cyI6MTc2NjE0MzIwMH0=",
                        }
                    ),
                    "application/json; charset=utf-8",
                    {"X-Flutter-Trace": "fl_88421c"},
                    delay_ms=42,
                )
                return
            if path == "/api/v3/cart/sync":
                self._send(
                    200,
                    _json_bytes(
                        {
                            "ok": True,
                            "cartId": "cart_demo_0921",
                            "itemsCount": 3,
                            "subtotal": 2227,
                            "currency": "CNY",
                            "syncedAt": "2026-12-19T11:18:22Z",
                        }
                    ),
                    "application/json; charset=utf-8",
                    delay_ms=34,
                )
                return

        # ── cdn.aurora-static.dev ──
        if "aurora-static" in host or path.startswith("/assets/"):
            if path.endswith(".svg"):
                self._send(200, HERO_SVG.encode("utf-8"), "image/svg+xml; charset=utf-8", delay_ms=16)
                return
            if path.endswith(".js"):
                self._send(200, BUNDLE_JS.encode("utf-8"), "application/javascript; charset=utf-8", delay_ms=28, gzip_encode=True)
                return
            if path.endswith(".css"):
                self._send(200, THEME_CSS.encode("utf-8"), "text/css; charset=utf-8", delay_ms=18, gzip_encode=True)
                return

        # ── api.aurora-cloud.dev ──
        if path == "/v2/workspace/overview":
            self._send(
                200,
                _json_bytes(
                    {
                        "ok": True,
                        "workspace": {
                            "id": "ws_aurora_prod",
                            "name": "Aurora Core Production",
                            "region": "ap-east-1",
                            "plan": "enterprise-demo",
                        },
                        "metrics": {
                            "requestsPerMin": 14820,
                            "p95LatencyMs": 38.4,
                            "errorRate": 0.0042,
                            "tlsHandshakeMs": 14.2,
                            "activeNodes": 12,
                        },
                        "services": [
                            {"name": "gateway-edge", "status": "healthy", "version": "v2.8.4", "cpu": 0.27},
                            {"name": "checkout-api", "status": "healthy", "version": "v3.1.0", "cpu": 0.41},
                            {"name": "webhook-worker", "status": "degraded", "version": "v1.9.7", "cpu": 0.68},
                        ],
                        "traceId": "tr_6f8c2a19d440b712",
                    }
                ),
                "application/json; charset=utf-8",
                {"X-Trace-Id": "tr_6f8c2a19d440b712"},
                delay_ms=36,
            )
            return

        if path == "/v2/orders/checkout":
            self._send(
                201,
                _json_bytes(
                    {
                        "ok": True,
                        "order": {
                            "id": "ord_20261219_8841",
                            "status": "paid",
                            "currency": "CNY",
                            "amount": 1299.00,
                            "discount": 100.00,
                            "payable": 1199.00,
                            "paymentMethod": "card_demo_4242",
                        },
                        "customer": {
                            "id": "usr_demo_1024",
                            "tier": "pro",
                            "region": "CN-SH",
                        },
                        "items": [
                            {"sku": "qing-desktop-pro", "name": "DevTools Annual Bundle", "qty": 1, "unitPrice": 1299.00}
                        ],
                        "createdAt": "2026-12-19T11:18:10Z",
                    }
                ),
                "application/json; charset=utf-8",
                {"X-Idempotency-Key": "idem_991a7c"},
                delay_ms=64,
            )
            return

        if path == "/v2/catalog/products":
            self._send(
                200,
                _json_bytes(
                    {
                        "ok": True,
                        "category": "devtools",
                        "page": 1,
                        "total": 3,
                        "items": [
                            {"id": "p_101", "name": "MITM Core Engine", "protocol": "HTTP/2 + RFC 8441", "compressed": "gzip"},
                            {"id": "p_102", "name": "Cross-Platform Desktop", "platforms": ["Windows", "macOS"]},
                            {"id": "p_103", "name": "Android VPN & Magisk CA", "androidRange": "API 26–37"},
                        ],
                    }
                ),
                "application/json; charset=utf-8",
                delay_ms=30,
                gzip_encode=True,
            )
            return

        if path == "/v2/auth/session":
            self._send(
                200,
                _json_bytes(
                    {
                        "ok": True,
                        "authenticated": True,
                        "user": {
                            "id": "usr_demo_1024",
                            "handle": "dev_demo",
                            "role": "maintainer",
                        },
                        "scopes": ["flows:read", "rules:write", "collab:pair"],
                        "expiresIn": 7200,
                    }
                ),
                "application/json; charset=utf-8",
                {"Set-Cookie": "aurora_sid=demo_sid_9f8a21; Path=/; HttpOnly; SameSite=Lax"},
                delay_ms=22,
            )
            return

        if path == "/v2/feature-flags/canary":
            self._send(
                200,
                _json_bytes(
                    {
                        "ok": True,
                        "flag": "http2-extended-connect",
                        "enabled": True,
                        "rolloutPercent": 100,
                        "updatedBy": "release-bot",
                    }
                ),
                "application/json; charset=utf-8",
                delay_ms=26,
            )
            return

        if path == "/v2/billing/quota":
            self._send(
                429,
                _json_bytes(
                    {
                        "ok": False,
                        "error": {
                            "code": "RATE_LIMIT_EXCEEDED",
                            "message": "Burst quota exhausted for demo workspace",
                            "limitPerMin": 1200,
                            "retryAfterSec": 18,
                        },
                        "traceId": "tr_quota_429_a1b",
                    }
                ),
                "application/json; charset=utf-8",
                {"Retry-After": "18"},
                delay_ms=19,
            )
            return

        if path == "/v2/webhooks/dispatch":
            self._send(
                502,
                _json_bytes(
                    {
                        "ok": False,
                        "error": {
                            "code": "UPSTREAM_BAD_GATEWAY",
                            "message": "Target webhook endpoint reset connection",
                            "endpoint": "https://hooks.partner-demo.invalid/events",
                            "attempt": 3,
                        },
                        "traceId": "tr_hook_502_c9e",
                    }
                ),
                "application/json; charset=utf-8",
                delay_ms=112,
            )
            return

        if path == "/v2/users/profile":
            self._send(
                200,
                _json_bytes(
                    {
                        "ok": True,
                        "profile": {
                            "name": "Lin Demo",
                            "team": "Platform Diagnostics",
                            "timezone": "Asia/Shanghai",
                            "preferredTheme": "dark",
                        },
                    }
                ),
                "application/json; charset=utf-8",
                delay_ms=20,
            )
            return

        self._send(
            200,
            _json_bytes({"ok": True, "host": host, "path": path, "method": self.command}),
            "application/json; charset=utf-8",
            delay_ms=15,
        )

    do_GET = _handle
    do_POST = _handle
    do_PUT = _handle
    do_DELETE = _handle


class MockUpstreamServer:
    def __init__(self) -> None:
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), MockUpstreamHandler)
        self.port = self.httpd.server_address[1]
        self._thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)

    def start(self) -> int:
        self._thread.start()
        return self.port

    def stop(self) -> None:
        self.httpd.shutdown()
        self.httpd.server_close()


if __name__ == "__main__":
    srv = MockUpstreamServer()
    port = srv.start()
    print(f"mock_upstream listening on http://127.0.0.1:{port}", flush=True)
    try:
        while True:
            time.sleep(1)
    except KeyboardInterrupt:
        srv.stop()
