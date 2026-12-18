# Changelog

All notable changes to **qing** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.0.1] - 2026-12-18

### 新增功能

- **WebSocket 对话气泡模式**：WebSocket 详情页新增「列表 / 对话气泡」双视图切换并记忆偏好；发送与接收消息分列左右气泡，PING / PONG / CLOSE 控制帧居中弱化展示，支持一键隐藏心跳帧及长消息 6 行预览与展开全文。
- **「关于 qing」页内弹窗**：菜单栏「帮助 → 关于 qing」升级为居中品牌信息弹窗，展示当前版本、运行平台、运行时环境与开源协议，支持直达 GitHub 项目主页、问题反馈、一键复制环境信息及联动检查更新。
- **应用内检查更新升级**：检查更新弹窗支持规范 Markdown 更新说明渲染、自动识别当前系统与架构并推荐对应下载包，同时提供校验文件下载入口。
- **Android 端重写规则全面升级**：新增实时搜索、文件夹分组与整组启停、多选批量管理、`.config` 规则文件与桌面端互通，以及内置变量助手与修改助手。

### 体验与性能优化

- **菜单与浮层交互**：优化多级菜单悬停安全三角与滚动保活，原地刷新列表时不再闪烁或回顶；为规则父项新增启用状态点，统一菜单勾选色并提升选中行复选框对比度。
- **桌面端内存与后台开销**：Windows 独立子窗最小化后延迟挂起渲染进程并在还原时即时唤醒，显著降低后台内存与 CPU 占用；会话批量淘汰或删除后自动回收切片冗余容量。
- **日志稳定性**：对同一客户端与域名的连续 TLS 握手失败日志增加短窗节流，避免高频重试导致日志刷屏。

### 问题修复

- **WebSocket 抓包与解析**：修复实时连接列表为空时偶发持续加载、HTTP/1.1 `101` 升级响应头缺失、超过 2000 帧后增量同步异常，以及二进制帧与 Close 控制帧状态码/关闭原因解析问题。
- **浮层防误关闭**：修复程序化滚动与瞬间失焦抖动导致的下拉菜单和浮层意外关闭问题。
- **macOS 外部工具识别**：修复 macOS 从 Finder 启动时环境 `PATH` 不完整导致 `adb` 等外部工具查找失败的问题。
- **设置页版本号同步**：修正「设置 → 关于」版本号硬编码问题，改为动态读取当前运行版本。
- **Android 协同状态**：修复桌面端首次探活完成前连接状态误显示为已连通的问题。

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
