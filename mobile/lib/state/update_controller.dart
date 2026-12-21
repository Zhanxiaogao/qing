import 'dart:async';
import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../core/app_info.dart';
import '../core/native_bridge.dart';
import 'locale_controller.dart';

/// 应用元信息与检查更新状态控制器。
///
/// 独立于高频抓包 `CaptureController`，避免更新检查与下载进度变化触发抓包列表重建。
class UpdateController extends ChangeNotifier {
  static const String _keyAutoCheck = 'qing.update.auto_check';
  static const String _keyIgnoredVersion = 'qing.update.ignored_version';
  static const String _keyLastCheckMs = 'qing.update.last_check_ms';
  static const String _keyLastLatestVer = 'qing.update.last_latest_ver';
  static const String _keyLastHasUpdate = 'qing.update.last_has_update';
  static const String _keyLastReleaseUrl = 'qing.update.last_release_url';
  static const String _keySourceMode = 'qing.update.source_mode';
  static const String _keyCustomMirror = 'qing.update.custom_mirror';
  static const Duration autoCheckInterval = Duration(hours: 24);

  AppMetadata appInfo = const AppMetadata();
  Uint8List? appIconBytes;
  bool infoLoaded = false;

  bool autoCheckEnabled = true;
  String ignoredVersion = '';
  DateTime? lastCheckedAt;
  bool checking = false;
  UpdateCheckResult? lastResult;

  String sourceMode = 'auto'; // auto | cn | github | custom
  String customMirror = '';
  UpdateDownloadState downloadState = const UpdateDownloadState();

  // 用于在仅关心「是否有新版本徽章」的导航栏/卡片间细粒度订阅。
  final ValueNotifier<String> badgeVersionNotifier = ValueNotifier<String>('');

  String _cachedLatestVersion = '';
  bool _cachedHasUpdate = false;
  String _cachedReleaseUrl = QingAppConstants.releasesUrl;
  bool _disposed = false;
  bool _prefsLoaded = false;
  Timer? _dlPollTimer;
  String _autoInstalledPath = '';

  /// 当前已发现但尚未被用户忽略的新版本 tag（为空表示无徽章）。
  String get pendingUpdateVersion {
    final latest = lastResult?.ok == true
        ? lastResult!.latestVersion
        : _cachedLatestVersion;
    final hasUpd = lastResult?.ok == true
        ? lastResult!.hasUpdate
        : _cachedHasUpdate;
    if (!hasUpd || latest.isEmpty) return '';
    if (infoLoaded && appInfo.versionName.isNotEmpty) {
      final cmp = Semver.checkNewer(appInfo.versionName, latest);
      if (!cmp.hasUpdate) return '';
    }
    if (ignoredVersion.isNotEmpty &&
        _normalizeTag(ignoredVersion) == _normalizeTag(latest)) {
      return '';
    }
    return formatVersionTag(latest);
  }

  bool get hasVisibleUpdateBadge => pendingUpdateVersion.isNotEmpty;

  String get lastReleaseUrl =>
      (lastResult?.ok == true && lastResult!.htmlUrl.isNotEmpty)
          ? lastResult!.htmlUrl
          : _cachedReleaseUrl;

  Future<void> init({bool allowAutoCheck = true}) async {
    await Future.wait([
      _loadPrefs(),
      loadAppInfo(),
      loadUpdateSourceConfig(),
    ]);
    _syncBadgeNotifier();
    _safeNotify();
    if (allowAutoCheck) {
      await maybeAutoCheck();
    }
  }

  Future<void> _loadPrefs() async {
    try {
      final sp = await SharedPreferences.getInstance();
      autoCheckEnabled = sp.getBool(_keyAutoCheck) ?? true;
      ignoredVersion = sp.getString(_keyIgnoredVersion) ?? '';
      final lastMs = sp.getInt(_keyLastCheckMs) ?? 0;
      if (lastMs > 0) {
        lastCheckedAt = DateTime.fromMillisecondsSinceEpoch(lastMs);
      }
      _cachedLatestVersion = sp.getString(_keyLastLatestVer) ?? '';
      _cachedHasUpdate = sp.getBool(_keyLastHasUpdate) ?? false;
      final savedUrl = sp.getString(_keyLastReleaseUrl) ?? '';
      if (savedUrl.isNotEmpty) {
        _cachedReleaseUrl = savedUrl;
      }
      final savedSource = sp.getString(_keySourceMode) ?? '';
      if (savedSource.isNotEmpty) {
        sourceMode = savedSource;
      }
      customMirror = sp.getString(_keyCustomMirror) ?? '';
    } catch (_) {
      // 测试环境或受限存储读取失败时保持安全默认值。
    } finally {
      _prefsLoaded = true;
    }
  }

  Future<void> loadUpdateSourceConfig() async {
    try {
      final res = await NativeBridge.getUpdateConfig();
      if (res['ok'] == true) {
        final s = (res['source'] ?? '').toString().trim();
        final m = (res['customMirror'] ?? '').toString().trim();
        if (s.isNotEmpty) sourceMode = s;
        customMirror = m;
        _safeNotify();
      }
    } catch (_) {
      // 单测环境未注册原生通道时保持 SharedPreferences 值。
    }
  }

  /// 保存更新源与自定义反代配置（由原生侧做公网 HTTPS 校验并持久化）。
  Future<({bool ok, String error})> saveUpdateSourceConfig({
    required String source,
    String customMirror = '',
  }) async {
    try {
      final res = await NativeBridge.setUpdateConfig(
        source: source,
        customMirror: customMirror,
      );
      if (res.isNotEmpty && res['ok'] != true) {
        final err = (res['error'] ?? '').toString().trim();
        return (
          ok: false,
          error: err.isNotEmpty ? err : LocaleController.currentL10n.updateCheckFailed,
        );
      }
      sourceMode = (res['source'] ?? source).toString().trim();
      this.customMirror = (res['customMirror'] ?? customMirror).toString().trim();
    } catch (_) {
      // 无原生通道的单测场景允许回退至本地偏好存储。
      sourceMode = source;
      this.customMirror = customMirror.trim();
    }
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.setString(_keySourceMode, sourceMode);
      await sp.setString(_keyCustomMirror, this.customMirror);
    } catch (_) {}
    _safeNotify();
    return (ok: true, error: '');
  }

  Future<void> loadAppInfo() async {
    try {
      final meta = await NativeBridge.getAppInfo();
      appInfo = meta;
      if (meta.appIconPngBase64.isNotEmpty) {
        try {
          appIconBytes = base64Decode(meta.appIconPngBase64);
        } catch (_) {
          appIconBytes = null;
        }
      }
      infoLoaded = true;
      _syncBadgeNotifier();
      _safeNotify();
    } catch (_) {
      // 原生通道不可用（如 Widget 单测）时保持默认空值。
    }
  }

  Future<void> setAutoCheckEnabled(bool enabled) async {
    autoCheckEnabled = enabled;
    _safeNotify();
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.setBool(_keyAutoCheck, enabled);
    } catch (_) {}
  }

  Future<void> ignoreVersion(String version) async {
    final normalized = formatVersionTag(version);
    ignoredVersion = normalized == 'dev' ? version.trim() : normalized;
    _syncBadgeNotifier();
    _safeNotify();
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.setString(_keyIgnoredVersion, ignoredVersion);
    } catch (_) {}
  }

  Future<void> clearIgnoredVersion() async {
    ignoredVersion = '';
    _syncBadgeNotifier();
    _safeNotify();
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.remove(_keyIgnoredVersion);
    } catch (_) {}
  }

  /// 启动后静默检查更新：仅在开启自动检查且距离上次检查 ≥ 24h 时触发一次。
  Future<void> maybeAutoCheck({DateTime? now}) async {
    if (!_prefsLoaded) await _loadPrefs();
    if (!autoCheckEnabled || checking) return;
    final ref = now ?? DateTime.now();
    if (lastCheckedAt != null &&
        ref.difference(lastCheckedAt!) < autoCheckInterval) {
      return;
    }
    await checkForUpdates(silent: true);
  }

  /// 执行一次正式版更新检查。
  ///
  /// [silent] 为 true 时失败不覆盖先前成功结果，也不主动弹窗。
  Future<UpdateCheckResult> checkForUpdates({bool silent = false}) async {
    if (checking && lastResult != null) return lastResult!;
    checking = true;
    if (!silent) _safeNotify();

    try {
      if (!infoLoaded) {
        await loadAppInfo();
      }
      final curVer =
          appInfo.versionName.isNotEmpty ? appInfo.versionName : 'dev';
      final raw = await NativeBridge.checkLatestRelease(
        currentVersion: curVer,
        source: sourceMode,
        customMirror: customMirror,
      );
      final res = UpdateCheckResult.fromNativeResponse(
        raw,
        currentVersion: curVer,
        supportedAbis: appInfo.supportedAbis,
      );

      if (res.sourceMode.isNotEmpty) {
        sourceMode = res.sourceMode;
      }
      if (res.customMirror.isNotEmpty || sourceMode == 'custom') {
        customMirror = res.customMirror;
      }

      if (res.ok) {
        lastResult = res;
        lastCheckedAt = res.checkedAt;
        _cachedLatestVersion = res.latestVersion;
        _cachedHasUpdate = res.hasUpdate;
        _cachedReleaseUrl = res.htmlUrl;
        await _persistCheckState(res);
      } else if (!silent || lastResult == null) {
        lastResult = res;
      }

      _syncBadgeNotifier();
      return lastResult ?? res;
    } catch (e) {
      final fallback = UpdateCheckResult(
        ok: false,
        error: LocaleController.currentL10n.updateCheckFailedErr('$e'),
        currentVersion:
            appInfo.versionName.isNotEmpty ? appInfo.versionName : 'dev',
        currentIsDev: Semver.parse(appInfo.versionName) == null,
        sourceMode: sourceMode,
        customMirror: customMirror,
        checkedAt: DateTime.now(),
      );
      if (!silent || lastResult == null) {
        lastResult = fallback;
      }
      return lastResult ?? fallback;
    } finally {
      checking = false;
      _safeNotify();
    }
  }

  /// 同步刷新原生侧下载状态（进入更新弹层时调用，便于恢复正在进行的下载进度）。
  Future<void> syncDownloadStatus() async {
    try {
      final raw = await NativeBridge.getUpdateDownloadStatus();
      if (raw.isEmpty) return;
      downloadState = UpdateDownloadState.fromMap(raw);
      if (downloadState.isActive) {
        _startDownloadPoll();
      } else {
        _stopDownloadPoll();
      }
      _safeNotify();
    } catch (_) {}
  }

  /// 启动应用内 APK 下载（原生侧自动切源 + 强制 SHA256 校验，通过后自动尝试拉起安装器）。
  Future<void> startInAppDownload(
    ReleaseAsset asset, {
    String checksumUrl = '',
    List<String> mirrors = const [],
    void Function(String msg)? onInstallNotice,
  }) async {
    _autoInstalledPath = '';
    try {
      final initMap = await NativeBridge.startUpdateDownload(
        fileName: asset.name,
        githubUrl: asset.effectiveGithubUrl,
        cnUrls: asset.cnUrls,
        mirrors: mirrors,
        sha256: asset.sha256,
        checksumUrl: checksumUrl,
        size: asset.size,
        source: sourceMode,
        customMirror: customMirror,
      );
      if (initMap.isNotEmpty) {
        downloadState = UpdateDownloadState.fromMap(initMap);
      } else {
        downloadState = UpdateDownloadState(
          state: 'starting',
          assetName: asset.name,
          bytesTotal: asset.size,
          officialUrl: asset.effectiveGithubUrl,
        );
      }
      _safeNotify();
      _startDownloadPoll(onInstallNotice: onInstallNotice);
    } catch (e) {
      downloadState = UpdateDownloadState(
        state: 'error',
        assetName: asset.name,
        officialUrl: asset.effectiveGithubUrl,
        error: '$e',
      );
      _safeNotify();
    }
  }

  Future<void> cancelInAppDownload() async {
    _stopDownloadPoll();
    try {
      final raw = await NativeBridge.cancelUpdateDownload();
      if (raw.isNotEmpty) {
        downloadState = UpdateDownloadState.fromMap(raw);
      } else {
        downloadState = const UpdateDownloadState(state: 'cancelled');
      }
    } catch (_) {
      downloadState = const UpdateDownloadState(state: 'cancelled');
    }
    _safeNotify();
  }

  Future<({bool ok, bool needsPermission, String error})> installDownloadedApk({
    String? filePath,
  }) async {
    final target = (filePath ?? downloadState.filePath).trim();
    if (target.isEmpty) {
      return (ok: false, needsPermission: false, error: '');
    }
    try {
      final res = await NativeBridge.installUpdateApk(target);
      return (
        ok: res['ok'] == true,
        needsPermission: res['needsPermission'] == true,
        error: (res['error'] ?? '').toString().trim(),
      );
    } catch (e) {
      return (ok: false, needsPermission: false, error: '$e');
    }
  }

  void _startDownloadPoll({void Function(String msg)? onInstallNotice}) {
    _stopDownloadPoll();
    _dlPollTimer = Timer.periodic(const Duration(milliseconds: 250), (_) async {
      if (_disposed) {
        _stopDownloadPoll();
        return;
      }
      try {
        final raw = await NativeBridge.getUpdateDownloadStatus();
        if (_disposed || raw.isEmpty) return;
        final next = UpdateDownloadState.fromMap(raw);
        downloadState = next;
        _safeNotify();
        if (!next.isActive) {
          _stopDownloadPoll();
          if (next.isDone &&
              next.verified &&
              next.filePath.isNotEmpty &&
              _autoInstalledPath != next.filePath) {
            _autoInstalledPath = next.filePath;
            final inst = await installDownloadedApk(filePath: next.filePath);
            if (!inst.ok && inst.error.isNotEmpty && onInstallNotice != null) {
              onInstallNotice(inst.error);
            }
          }
        }
      } catch (_) {
        _stopDownloadPoll();
      }
    });
  }

  void _stopDownloadPoll() {
    _dlPollTimer?.cancel();
    _dlPollTimer = null;
  }

  Future<void> _persistCheckState(UpdateCheckResult res) async {
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.setInt(_keyLastCheckMs, res.checkedAt.millisecondsSinceEpoch);
      await sp.setString(_keyLastLatestVer, res.latestVersion);
      await sp.setBool(_keyLastHasUpdate, res.hasUpdate);
      await sp.setString(_keyLastReleaseUrl, res.htmlUrl);
    } catch (_) {}
  }

  String _normalizeTag(String v) => formatVersionTag(v).toLowerCase();

  void _syncBadgeNotifier() {
    final next = pendingUpdateVersion;
    if (badgeVersionNotifier.value != next) {
      badgeVersionNotifier.value = next;
    }
  }

  void _safeNotify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _stopDownloadPoll();
    badgeVersionNotifier.dispose();
    super.dispose();
  }
}
