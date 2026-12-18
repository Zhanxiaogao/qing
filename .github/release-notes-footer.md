## 下载与安装说明

- **Windows (`*-windows-amd64.zip`)**：解压后运行 `qing.exe`（需要 WebView2 运行时，Windows 10/11 通常已预装）。
- **macOS (`*-mac-arm64.zip` / `*-mac-amd64.zip`)**：解压后将 `qing.app` 拖入 `/Applications`。当前为未公证的开源 CI 构建，首次打开若 Gatekeeper 提示「已损坏」或「无法验证开发者」，请先在终端执行：
  ```bash
  xattr -cr /Applications/qing.app
  ```
  然后再打开应用。
- **Android (`*-android-arm64-v8a.apk` / `*-android-x86_64.apk`)**：正式签名发布包（真机通常选择 `arm64-v8a`，模拟器选择 `x86_64`）。
  - 签名证书 `SHA-256` 指纹：`64:16:72:44:A9:84:13:E7:9E:DD:3F:B1:AA:C4:17:4C:5B:5B:FE:1F:9B:54:01:C3:8C:10:D4:60:FF:3E:19:BD`
- **完整性校验**：可下载 `SHA256SUMS.txt` 校验压缩包与安装包哈希。

## 证书管理与 Flutter 抓包适用范围

- **自带证书管理**：首次启动自动生成本机专属根 CA（不预置共享私钥），支持 Windows 系统证书 / macOS 钥匙串一键安装，以及 Android 导出用户证书或通过内置 Root 模块 `qing-cert-magisk`（支持热更新、零后台常驻）写入系统信任区。
- **支持抓包 Flutter 页面**：Android 端内置 `qing-cert-magisk` 采用槽位错位双路径设计，可同时兼顾 **WebView/Chrome** 与 **新老版 Flutter（`libflutter.so`）** HTTPS 抓包。
- **适用范围与前置要求**：
  - **桌面端**：Windows / macOS 一键装证后覆盖常规浏览器与桌面应用（Windows 另支持 TUN 透明代理）。
  - **Android Flutter 抓包**：支持 **Android 8.0–17（API 26–37）**，兼容 **Magisk / KernelSU / SukiSU / APatch**；因 Dart 默认不走系统代理，需配合 `qing` 内置 VPNService 或 Clash/Mihomo/CMFA 的 TUN（`fake-ip`）模式接管流量，并关闭系统「私人 DNS」。未 Root 设备上强制证书固定（Pinning）的应用无法解密。

> 目前功能仍在持续完善中，如遇问题或有建议欢迎提交 Issue。
