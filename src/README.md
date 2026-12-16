# 产品源码区（`src/`）

本目录集中存放参与构建与运行的全部产品源码、受控补丁依赖和应用资源。

## 子目录说明

| 目录 | 职责 |
|---|---|
| `core/` | Go 模块（`module qing/core`）：<br>• `cmd/desktop/`：Windows WebView2 桌面壳<br>• `cmd/desktop-mac/`：macOS Wails v3 桌面壳（`purego` 无 CGO）<br>• `cmd/androidlib/`：Android 动态库入口（`libqingcore.so`）<br>• `cmd/core/`：无窗口内核（无头运行与自动化测试）<br>• `internal/proxy/`：MITM 抓包与流量干预内核<br>• `internal/uisrv/`：管理 API、SSE 推送与内嵌前端（`index.html`、`detail.*`、`rest.*`、`web/{css,js}/`）<br>• `internal/sysproc/`：进程反查与图标抽取<br>• `internal/history/`、`rest/`、`ai/`、`mcpsrv/`、`certmgr/`、`socks5/`、`tun/`、`tunbridge/`、`sysops/` 等子系统 |
| `third_party/webview_go/` | 打过补丁的 WebView2 Go 绑定副本（由 `src/core/go.mod` 通过 `../third_party/webview_go` 引用，请勿当作普通外部依赖升级覆盖） |
| `assets/` | 应用图标与 Windows 资源定义（`app.rc`、`app.manifest`、`icon.ico`、`icon.icns`、`icon_master_1024.png`、`icon_preview.png`） |

更多说明见根目录 [README.md](../README.md) 与 [CHANGELOG.md](../CHANGELOG.md)。
