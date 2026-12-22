# Changelog

All notable changes to **qing** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### 问题修复

- **HTTP/1.0 普通响应截断修复**：修复 `dechunkReader` 遇到非 chunked 响应语法回退时误置 `done=true` 导致标准 HTTP/1.0 无 `Content-Length` 响应被静默截断为首行的问题。
- **更新下载响应头超时回退修复**：修复应用内更新下载单源响应头超时误触发 `context.Canceled` 被判定为用户取消、导致中断后续镜像源自动回退的问题。
- **WebSocket 自动重连上限修复**：修复 REST WebSocket 客户端在重连持续失败时漏检 `ReconnectMaxAttempts` 导致无限重连、以及重连成功后未重置重连计数的问题。
- **cURL 长参数导出表单修复**：修复 REST 客户端以长参数导出 `x-www-form-urlencoded` 表单时误用 `--data-urlencode` 导致双重编码与多字段损坏的问题。

## [1.2.0] - 2026-12-20

### 新增功能

- **全端多语言国际化支持**：建立 `i18n/` 单一真源并支持 **简体中文、繁體中文、English、日本語、한국어** 及「跟随系统」自动切换；覆盖 Go 核心接口与错误文案、桌面 Web 界面、渐进式 Svelte 前端、Windows / macOS 原生菜单与子窗标题，以及 Android Flutter 与原生界面，支持运行时无缝切换。
- **网关支持按应用程序（进程名 / 包名）匹配**：代理核心与桌面/移动端网关新增 `app` 规则类型，在 L4（CONNECT / 明文 / SOCKS）与 L7 阶段均支持按本机进程名或手机包名执行绕行、屏蔽、挂起或仅允许，内置大小写忽略、`*` / `?` 通配符及 `.exe` 后缀双向容错。
- **iOS `.mobileconfig` 描述文件与移动端证书引导页升级**：新增按根 CA 指纹确定性生成的 Apple `.mobileconfig` 配置描述文件导出（避免重复下载堆叠）；升级 `/cert` 手机扫码引导页，支持多语言、按 iOS 版本自动适配安装步骤、展示根证书 SHA-256 指纹及常见问题排查说明。
- **桌面端快捷操作栏自定义与统一快捷键体系**：新增主窗口右上角快捷操作栏排序、显隐与实时预览，并将快捷栏与全站快捷键配置统一持久化至后端（支持跨窗口即时同步、冲突检测与动态文案联动）。
- **Android 端历史记录与存储管理升级**：重构历史记录页面，统一展示批次数、总会话数、磁盘占用、自动保留策略与存储位置；新增应用内部/外部/自定义存储目录切换与数据迁移、「所有文件访问权限」引导、左滑删除及保留星标一键清空能力。
- **项目官网与可视化演示**：新增双语静态官网（支持 GitHub Pages 自动部署）与深浅主题界面预览图 / 动态演示素材。

### 体验与性能优化

- **桌面与移动端交互细节**：优化多语言切换下的窗口标题、菜单与子窗联动刷新表现；完善 Android 端历史批次卡片元信息展示与批量操作流畅度。
- **跨平台构建与质量门禁加固**：前置预检脚本新增 5 语种词典一致性校验（`check-i18n.py`）及 Linux 桩单测齐备校验；优化 macOS 远程排障工作流的服务就绪顺序与低延迟渲染配置。

### 问题修复

- **重写规则编辑窗关闭残留**：修复重写规则编辑窗口保存关闭后偶发残留空白窗口的问题。
- **网关与存储迁移稳定性**：修复长连接场景下 L4 应用规则切换后未即时生效的问题，并补充历史存储目录迁移与跨平台多语言接口回归测试。

## [1.1.1] - 2026-12-19

### 问题修复

- **管理端口防双栈分裂与冲突自动顺延**：重构跨平台 TCP 监听封装（强制 IPv4 优先绑定并在 Windows 启用独占保护、IPv6 采用 `IPV6_V6ONLY=1` 补绑），彻底消除 Windows 与 macOS 通配监听引发的 IPv4/IPv6 双栈分裂；管理端口改为同步强绑定与回环归属自检，遇到 `9001` 被占用或回环劫持时自动顺延至空闲端口（`9001` → `9002..9010` → 随机端口）并全链路同步至界面、MCP 端点、局域网发现与 CORS/CSRF 白名单，同时消除启动无响应、黑屏及 Windows 最长 10 分钟的等待假死。
- **全协议代理与辅助端口监听加固**：统一将 MITM 主代理、SOCKS5、反向代理、AI 调试端口及独立局域网 MCP 监听接入防双栈分裂封装，避免与本机占位进程静默共存；同步修复监听启动覆盖 `APIAddr` 及局域网发现重复启停的状态竞态问题。
- **macOS 桌面端稳定性修复**：补齐原生应用图标提取的主线程派发与自动释放池管理、窗口操作按存活句柄实时解析及外部系统命令超时控制，消除跨线程闪退、关窗拖拽异常与首启阻塞风险。

## [1.1.0] - 2026-12-19

### 新增功能

- **macOS 桌面壳原生适配**：新增 Cocoa `purego` 原生菜单与标题栏手势适配，完善原生应用图标、进程解析及 `.app` 打包脚本。
- **全协议捕获与历史回读增强**：补齐 Plain Tunnel 响应体捕获、SSE 实时流解析与 UDP 小包预览，支持历史批次中 SSE / TCP / DNS / CBOR 明细回读。
- **桌面端规则编辑与 AI / 设置体验升级**：新增断点表单 JSON 格式化编辑弹窗；升级重写规则与修改助手（支持原生表单 / 内嵌 JSON、列对齐与路径配色）；重构设置与 AI 设置为双栏及二级菜单布局并整合「关于」页，同步增强 AI 任务与卡片能力。
- **Android 端全面对齐桌面端**：新增自动高亮、SSL 代理、上游代理、流量对比（Diff）、代码生成、WebSocket / SSE 详情视图与统一 UI 组件，全面升级抓包列表、详情、断点、重发器、网关、历史与限速页面。
- **Android 端 MCP 服务、二级设置与检查更新**：新增移动端 MCP 管理页与独立局域网 MCP 监听器（私有网段隔离），支持通过 Android Keystore（AES-256-GCM）硬件级加密存储令牌；将设置页拆分为外观、抓包、网络、系统权限与引擎诊断模块，并新增独立「关于」与应用内检查更新流程（支持 Markdown 更新说明与按 ABI 推荐 APK）。

### 体验与性能优化

- **桌面端渲染与列表交互**：优化子窗缓存池与重绘表现，统一列表筛选态可见选中保护、文件夹分组与右键操作，并优化徽章语义配色与主题变量。
- **WebSocket 对话视图防闪烁**：调整 WebSocket 对话模式柔和中性底色，并将刷新机制改为原地局部更新以消除闪烁。

### 问题修复

- **历史批次与列表滚动**：修复历史批次搜索偶发持续加载、元信息覆盖明细及虚拟列表误回顶问题。
- **非模态浮层防误关闭**：统一非模态浮层手势保护，修复局部重绘与键值对浮窗交互导致的意外关闭问题。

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
