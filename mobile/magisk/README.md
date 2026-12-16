# Qing Cert Installer (v1.0.0)

把抓包 CA 装进 Android 系统信任区，在 `post-fs-data` 阶段一次性无痕挂载，**零后台常驻、零额外耗电**，同时兼顾 **WebView/Edge/Chrome** 与 **新老版 Flutter（`libflutter.so`）** 抓包。

适配目标：**Android 8.0 至 17（API 26–37）**，支持 **Magisk、KernelSU、SukiSU、APatch**。

---

## v1.0.0 核心机制（槽位错位双路径）

1. **Android 14–17 槽位错位设计**：
   - `/system/etc/security/cacerts/<hash>.0`：放真实抓包 CA，供老版 Flutter（`libflutter.so` BoringSSL `by_dir`）直接加载。
   - `/apex/com.android.conscrypt/cacerts/<hash>.0`：放静态过期非 CA 占位 PEM（`slot-placeholder.pem`）；`<hash>.1`：放真实抓包 CA。
   - **效果**：Conscrypt 与新版 Flutter 顺序扫描 `.0` → `.1` 正常信任 `.1`；Chromium/WebView 的 `X509Util.isKnownRoot()` 检查 `/system` 里 `.0` 时，在 `/apex` 读到 `.0` 占位证书（Subject/公钥不匹配），继续查 `.1` 时因 `/system` 无 `.1` 而中止，从而判定为**本地私有根证书**（跳过 CT 与 200 天有效期强制校验），彻底消除 `net::ERR_CERT_AUTHORITY_INVALID`。
2. **Android 8–13 自动回退**：无 APEX 路径时仅挂载 `/system/etc/security/cacerts`（无占位符）。
3. **`service.sh` 纯只读核验**：开机完成后只读检查全局与关键命名空间是否已就绪；已就绪则不触碰任何证书文件与挂载表，仅在缺失时补挂。
4. **最小变更热更新**：手动执行 `ctl.sh put/rm/apply` 时自动保持槽位错位。
5. **抓 Flutter 注意事项**：Dart 不走系统代理，需自行用 Clash TUN（开 `fake-ip`）等工具接管流量，并关闭系统「私人 DNS」。

---

## 常用命令（`bin/ctl.sh`）

```bash
# 查看状态与证书列表
su -c '/data/adb/modules/qing-cert-magisk/bin/ctl.sh status'
su -c '/data/adb/modules/qing-cert-magisk/bin/ctl.sh list'

# 跨命名空间核验（检查 zygote / webview_zygote / usap / App 是否均生效）
su -c '/data/adb/modules/qing-cert-magisk/bin/ctl.sh verify'

# 从安卓「用户证书区」导入 PEM 到系统信任库并热生效
su -c '/data/adb/modules/qing-cert-magisk/bin/ctl.sh import-user'
```

---

## 源码、许可与重新打包

- 本模块全部脚本均为 `qing` 项目原创实现，采用 MIT License 发布（见同目录 [`LICENSE`](LICENSE)）。
- 仓库内修改本目录后，在仓库根目录执行：

```bash
python3 scripts/build-magisk-zip.py
python3 scripts/build-magisk-zip.py --check
```
