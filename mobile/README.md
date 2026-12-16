# qing Android 客户端 (`mobile/`)

基于 **Flutter + Kotlin VPNService + `libqingcore.so`** 的 Android 抓包客户端，支持手机端独立 MITM 抓包、状态栏磁贴一键开关以及与桌面端 `qing` 的局域网协同。

## 目录结构

- `lib/`：Flutter UI 与状态管理（抓包流水、协同配对、证书管理、规则设置）
- `android/app/src/main/kotlin/com/qing/proxy/`：VPNService、Root 证书模块管理（`CertManager.kt`）与原生桥接
- `android/app/src/main/assets/`：内嵌 `qing-cert-magisk-v1.0.0.zip` 证书模块模板

## 从源码构建

前置：已配置 `ANDROID_HOME`、`ANDROID_NDK_HOME`、`JAVA_HOME` 及 Flutter SDK。

```powershell
# 编译 Go Android 动态库（libqingcore.so）并构建 Release APK
pwsh -File scripts/build-android-apk.ps1 -Release
```
