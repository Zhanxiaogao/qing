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

> 目前功能仍在持续完善中，如遇问题或有建议欢迎提交 Issue。
