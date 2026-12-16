# qing · 开源跨平台 HTTP(S) 抓包调试工具

<p align="center">
  <a href="#zh">中文</a> · <a href="#en">English</a> · <a href="https://github.com/qover12/qing/releases">Releases</a> · <a href="LICENSE">MIT License</a>
</p>

---

<a name="zh"></a>
## 中文

**qing** 是一款开源跨平台 HTTP/HTTPS 抓包与网络调试工具，基于 **Go MITM 内核**，覆盖 **Windows、macOS 与 Android** 平台，开箱即用。

> 💡 **温馨提示**：本项目目前仍在持续迭代中，部分功能与细节尚未完全完善。如果你在使用过程中遇到任何 Bug、体验问题或有改进建议，非常欢迎提交 [Issue](https://github.com/qover12/qing/issues) 或 PR 指正！

### 平台与模块成熟度

| 端 / 模块 | 目录 | 技术栈 | 当前状态 |
|---|---|---|---|
| **核心引擎** | `src/core/` | Go 1.26+（CI 1.27.x） · HTTP/1.1 · HTTP/2 (RFC 8441) · WebSocket · SSE · SOCKS5 · MCP | 稳定可用 |
| **Windows 桌面端** | `src/core/cmd/desktop/` | WebView2 (CGO) + 内嵌前端（单文件 `qing.exe`） | 稳定可用 |
| **macOS 桌面端** | `src/core/cmd/desktop-mac/` | Wails v3 + WKWebView（`purego` 无 CGO，`.app` 包） | 可用（未签名/未公证，首次运行需手动放行） |
| **Android 客户端** | `mobile/` | Flutter + Kotlin VPNService + `libqingcore.so`（单体抓包 + 桌面协同） | 可用 / 持续演进 |
| **渐进式新前端** | `frontend/` | Vite + Svelte 5 (Runes) + TypeScript（按页面渐进迁移，当前含 `/qr`） | 渐进迁移中 |

### 核心能力

| 能力 | 说明 |
|---|---|
| **HTTP/HTTPS MITM 抓包** | 动态签发本机根 CA 与站点叶子证书；支持 TLS 证书固定（pinning）站点自动降级直连 |
| **多协议支持** | HTTP/1.1、HTTP/2（含 RFC 8441 Extended CONNECT）、WebSocket、SSE、SOCKS4/5、UDP/QUIC 回落、Windows TUN 透明代理 |
| **响应解码与高亮** | 自动解压 gzip / deflate / **brotli**；JSON 折叠格式化、Hex、Protobuf 解码、15 套代码配色（CodeMirror 6 + highlight.js） |
| **流量干预引擎** | **重写**（请求/响应改写与重定向）、**断点**、**网关**、**镜像**（域名映射）、**Python 脚本**、**弱网限速**、**反向代理**，规则持久化存储 |
| **REST API 测试台** | 内置接口调试、环境变量与动态变量、Cookie Jar、集合与导入导出（cURL / Postman / OpenAPI / HAR / qing） |
| **多条件搜索与历史批次** | 域名 / 方法 / 状态码 / 请求与响应头关键字组合过滤；会话按批次自动归档、重命名、星标、导出 HAR |
| **多端协同与证书管理** | 局域网扫码与桌面端协同；支持 Windows 系统证书 / macOS 钥匙串 / Android Root 证书模块（`qing-cert-magisk`）一键安装与热更新；支持与 Clash / Mihomo / CMFA 共存及应用信息同步 |
| **AI 助手与 MCP Server** | 可选独立 AI 调试窗口（自备模型 API）与本地 MCP 服务，支持按授权查询会话与操作调试规则 |
| **外观与交互** | 深色 / 浅色 / 跟随系统主题、实时跨窗口强调色、系统字体与本机字体选择、自定义列宽/排序与水平/垂直布局 |

### 架构与目录结构

```text
src/
  core/                      # Go 模块（module qing/core）
    cmd/desktop/             #   Windows 桌面壳（WebView2、多窗口、单实例）
    cmd/desktop-mac/         #   macOS 桌面壳（Wails v3 purego 无 CGO）
    cmd/androidlib/          #   Android c-shared 内核库（libqingcore.so）
    cmd/core/                #   无窗口内核（自动化测试 / 无头模式）
    internal/proxy/          #   MITM 抓包内核、重写/断点/网关/镜像/脚本/限速引擎
    internal/uisrv/          #   管理 API、SSE 流式推送与内嵌 UI（index.html + web/{css,js}）
    internal/certmgr/        #   根 CA 与叶子证书动态签发
    internal/rest|history|ai|mcpsrv|socks5|tun|tunbridge|sysops|sysnet|sysproc/
  third_party/webview_go/    # 打过补丁的 WebView2 Go 绑定（由 go.mod replace 指向）
  assets/                    # 应用图标与 Windows 资源定义（app.rc、icon.ico、icon.icns）
assets/icons/                # 全站 SVG 图标源（Google Material Symbols Outlined，Apache-2.0）
frontend/                    # 渐进式 Svelte 5 + Vite 新前端（输出至 src/core/internal/uisrv/dist/app/）
mobile/                      # Flutter + Kotlin Android 客户端
scripts/                     # 跨平台构建、打包与图标生成脚本
tests/                       # Playwright E2E 回归套件与 macOS 打包断言
tools/                       # 前端设计令牌与样式一致性检查工具
```

### 快速下载

预构建包随正式 Release 提供，发布后可前往 [GitHub Releases](https://github.com/qover12/qing/releases) 下载 Windows（`qing.exe`）、macOS（`qing.app`）与 Android（`.apk`）预构建包，并对照 `SHA256SUMS.txt` 校验文件完整性。

> macOS 产物当前未进行 Apple 签名与公证（CI 交叉编译产物），首次打开如遇 Gatekeeper 拦截，可执行：`xattr -cr /Applications/qing.app` 手动放行。

### 从源码构建

> **重要提示**：
> 1. 所有 `go build` / `go test` / `go vet` 命令**必须携带 `-tags http2legacy`**，以保持 `x/net` 原生 HTTP/2 实现并确保 RFC 8441（HTTP/2 上的 WebSocket）正常工作。
> 2. Windows 下的 CGO 与 Flutter Release 构建对非 ASCII 路径不友好，请将仓库置于**纯英文路径**下。

#### 1. 前置环境

- **Go 1.26+**（`src/core/go.mod` 最低要求；CI 与正式发布构建使用 **Go 1.27.x**）
- **Node.js 22+**（构建 `frontend/` 新前端与更新图标 Sprite；不构建前端时已迁移路由会自动回退到内置前端）
- **Windows**：MinGW-w64 (`gcc`) + WebView2 Runtime（Windows 11 默认内置）
- **macOS**：无需 CGO（`purego` 模式支持任意 OS 交叉编译），打包 `.app` 需要 Python 3
- **Android**：Flutter SDK + JDK 17/21 + Android SDK & NDK

#### 2. 单元测试与前端构建

```bash
# 构建新前端（可选，缺省时已迁移路由自动回退内置前端）
cd frontend && npm ci && npm run build && cd ..

# 运行 Go 单元测试
cd src/core
go test -tags http2legacy ./internal/...
```

#### 3. 构建桌面端

**Windows（本机 MinGW 或 Linux 交叉编译）**：

```bash
# 本机 Windows（在 src/core 下）
CGO_ENABLED=0 go build -tags http2legacy -o ../../dist/qingcore.exe ./cmd/core
CGO_ENABLED=1 go build -tags http2legacy -ldflags "-H windowsgui -s -w" -o ../../dist/qing.exe ./cmd/desktop

# Linux 下使用 MinGW 交叉编译并打包 zip
./scripts/build-windows.sh
```

**macOS（支持任意 OS 交叉编译）**：

```bash
cd src/core
CGO_ENABLED=0 go build -tags "http2legacy purego" -o ../../dist/qing ./cmd/desktop-mac
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -tags "http2legacy purego" -o ../../dist/qing-amd64 ./cmd/desktop-mac
python3 ../../scripts/build-macos-app.py --binary ../../dist/qing --arch arm64 --out ../../dist --version 1.0.0

# macOS 本机一键构建与打包
./scripts/build-macos.sh
```

#### 4. 构建 Android 端

配置标准环境变量（`ANDROID_HOME` / `ANDROID_NDK_HOME` / `JAVA_HOME`）并确保已安装 Flutter SDK 后（首次克隆时脚本会自动执行 `flutter pub get` 与 Gradle Wrapper 初始化，亦可先在 `mobile/` 手动执行 `flutter pub get`）：

```powershell
# 编译 Go Android 动态库 + 构建 Release APK（国内网络可附加 -UseAliyunMirror）
pwsh -File scripts/build-android-apk.ps1 -Release
```

### 安全与免责声明

本工具为**中间人（MITM）抓包代理**：解密 HTTPS 需要在受信任设备上安装本机动态生成的根 CA 证书，并按需修改系统代理配置。
**请仅在你本人拥有或已获明确书面授权的设备、应用与网络流量上使用。** 严禁用于未授权流量拦截、窃听或规避安全机制。安全边界与漏洞上报方式见 [SECURITY.md](SECURITY.md)。

> 生态兼容说明：本项目支持与 Clash / Mihomo / CMFA 协同或共存，但与上述项目无任何官方关联或背书。

### 贡献与开源许可

- 欢迎提交 Issue 与 Pull Request，参与方式见 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 本项目基于 [MIT License](LICENSE) 开源；内嵌及引用的第三方组件许可详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

---

<a name="en"></a>
## English

**qing** is an open-source, cross-platform HTTP/HTTPS traffic capture and debugging tool powered by a **Go MITM core**, spanning **Windows, macOS, and Android**.

> 💡 **Note**: This project is still under active development, and some features or details may not be fully polished yet. If you encounter any bugs or have suggestions for improvement, please feel free to open an [Issue](https://github.com/qover12/qing/issues) or submit a PR!

### Platform & Module Matrix

| Target / Module | Path | Stack | Status |
|---|---|---|---|
| **Core Engine** | `src/core/` | Go 1.26+ (CI 1.27.x) · HTTP/1.1 · HTTP/2 (RFC 8441) · WebSocket · SSE · SOCKS5 · MCP | Stable |
| **Windows Desktop** | `src/core/cmd/desktop/` | WebView2 (CGO) + embedded UI (single `qing.exe`) | Stable |
| **macOS Desktop** | `src/core/cmd/desktop-mac/` | Wails v3 + WKWebView (`purego`, no CGO, `.app` bundle) | Usable (unsigned / unnotarized, manual Gatekeeper bypass) |
| **Android App** | `mobile/` | Flutter + Kotlin VPNService + `libqingcore.so` (standalone & LAN collab) | Usable / Active |
| **Progressive Frontend** | `frontend/` | Vite + Svelte 5 (Runes) + TypeScript (migrated incrementally, `/qr` ready) | In Progress |

### Key Features

- **HTTP/HTTPS MITM Capture**: Dynamically generated local Root CA and per-host leaf certs; automatic blind-tunnel fallback for certificate-pinned hosts.
- **Broad Protocol Support**: HTTP/1.1, HTTP/2 (RFC 8441 Extended CONNECT), WebSocket, SSE, SOCKS4/5, QUIC-to-TCP fallback, and Windows TUN transparent capture.
- **Decoding & Inspection**: Automatic gzip / deflate / **brotli** decompression; JSON formatting, Hex viewer, Protobuf decoding, and 15 syntax themes (CodeMirror 6 + highlight.js).
- **Traffic Interception**: Persistent **Rewrite**, **Breakpoint**, **Gateway**, **Mirror** (domain mapping), **Python Scripting**, **Network Throttling**, and **Reverse Proxy** rules.
- **Built-in REST Client**: Collections, environments & dynamic variables, Cookie Jar, and cURL / Postman / OpenAPI / HAR import & export.
- **Multi-Device Collaboration & Cert Tooling**: LAN QR pairing between desktop and Android; one-click root cert helpers for Windows, macOS Keychain, and Android Root (`qing-cert-magisk`); coexistence and app-metadata sync with Clash / Mihomo / CMFA.
- **Optional AI Assistant & MCP Server**: Bring-your-own-API debugging assistant and local MCP server for programmatic inspection.

### Download

Prebuilt binaries for Windows, macOS, and Android (with `SHA256SUMS.txt`) will be published on [GitHub Releases](https://github.com/qover12/qing/releases) alongside official releases.

> Note for macOS: CI cross-compiled builds are currently unsigned and unnotarized. If Gatekeeper blocks the first launch, run `xattr -cr /Applications/qing.app`.

### Build from Source

> **Notes**:
> 1. Always pass **`-tags http2legacy`** to `go build` / `go test` / `go vet` so RFC 8441 (WebSocket over HTTP/2) remains enabled.
> 2. Keep the repository under an **ASCII-only path** on Windows to avoid CGO and Flutter AOT path issues.

```bash
# 1. Build the progressive frontend (optional; unbuilt routes fall back to the embedded UI)
cd frontend && npm ci && npm run build && cd ..

# 2. Run Go unit tests
cd src/core
go test -tags http2legacy ./internal/...

# 3. Build Windows desktop GUI (requires MinGW-w64 gcc + WebView2 Runtime)
CGO_ENABLED=1 go build -tags http2legacy -ldflags "-H windowsgui -s -w" -o ../../dist/qing.exe ./cmd/desktop

# 4. Build macOS .app (purego, no CGO — cross-compiles from any OS)
CGO_ENABLED=0 go build -tags "http2legacy purego" -o ../../dist/qing ./cmd/desktop-mac
python3 ../../scripts/build-macos-app.py --binary ../../dist/qing --arch arm64 --out ../../dist --version 1.0.0
```

For Android builds (`scripts/build-android-apk.ps1`), Linux-to-Windows cross-compilation (`scripts/build-windows.sh`), and contribution guidelines, see [CONTRIBUTING.md](CONTRIBUTING.md).

### Disclaimer

**qing** is a man-in-the-middle proxy that generates a local root CA and may configure system proxy settings. **Use it only on devices and traffic you own or are explicitly authorized to inspect.** See [SECURITY.md](SECURITY.md) for our security model and vulnerability reporting process.

> Ecosystem disclaimer: qing supports coexistence and metadata sync with Clash / Mihomo / CMFA, and is not officially affiliated with or endorsed by those projects.

### License

Licensed under the [MIT License](LICENSE). Third-party attributions and licenses are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
