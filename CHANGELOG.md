# Changelog

All notable changes to **qing** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.0.0] - 2026-12-15

Initial public open-source release.

### Highlights

- **Go MITM Proxy Core (`src/core/`)**
  - Full HTTP/1.1, HTTP/2 (including RFC 8441 Extended CONNECT), WebSocket, SSE, SOCKS4/5, and QUIC-to-TCP fallback capture.
  - Automatic gzip / deflate / brotli decompression, HAR 1.2 import/export, and per-host dynamic leaf certificate issuance with automatic blind-tunnel fallback for pinned hosts.
  - Traffic intervention engine: Rewrite, Breakpoint, Gateway, Mirror (domain mapping), Python Scripting, Network Throttling (10 built-in presets + custom), and Reverse Proxy.
  - Built-in REST API client (collections, environments, dynamic variables, Cookie Jar, cURL / Postman / OpenAPI / HAR import).
  - Batch-based session history persistence, multi-criteria filtering across headers and bodies, local MCP server, and optional AI debugging assistant.
  - Coexistence detection and LAN app-metadata sync with Clash / Mihomo / CMFA.

- **Desktop Shells (Windows & macOS)**
  - `[win]` Single-executable WebView2 desktop shell (`cmd/desktop`) with multi-window orchestration, single-instance guard, native file/folder dialogs, system proxy toggle, Windows TUN capture support, and persistent app-icon caching.
  - `[mac]` Zero-CGO `purego` Wails v3 + WKWebView shell (`cmd/desktop-mac`) packaged as a standalone `.app` bundle with Login Keychain certificate integration.
  - Unified SVG icon sprite powered by **Google Material Symbols Outlined (Apache-2.0)** and system-native UI font stack.
  - Dark / light / follow-system themes, live cross-window accent colors, and 15 syntax highlighting themes.

- **Android Companion & Standalone App (`mobile/`)**
  - Flutter + Kotlin `VpnService` client powered by the shared Go core (`libqingcore.so`).
  - Supports standalone on-device capture, Quick Settings tile toggle, LAN QR pairing with desktop, and root certificate management via the `qing-cert-magisk` module (Magisk / KernelSU / APatch, Android 8–17).

- **Progressive Frontend & Quality Gates (`frontend/`, `tests/`)**
  - Vite + Svelte 5 (Runes) + TypeScript strict MPA foundation (starting with `/qr`) with custom ESLint governance rules and dual-engine Playwright E2E regression tests.
  - Cross-platform GitHub Actions CI (`crosscheck`, `macos-build`, and tag-driven `release` workflows).
