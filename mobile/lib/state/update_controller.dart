import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../core/app_info.dart';
import '../core/native_bridge.dart';
import 'locale_controller.dart';

/// 应用元信息与检查更新状态控制器。
///
/// 独立于高频抓包 `CaptureController`，避免更新检查状态变化触发抓包列表重建。
class UpdateController extends ChangeNotifier {
  static const String _keyAutoCheck = 'qing.update.auto_check';
  static const String _keyIgnoredVersion = 'qing.update.ignored_version';
  static const String _keyLastCheckMs = 'qing.update.last_check_ms';
  static const String _keyLastLatestVer = 'qing.update.last_latest_ver';
  static const String _keyLastHasUpdate = 'qing.update.last_has_update';
  static const String _keyLastReleaseUrl = 'qing.update.last_release_url';
  static const Duration autoCheckInterval = Duration(hours: 24);

  AppMetadata appInfo = const AppMetadata();
  Uint8List? appIconBytes;
  bool infoLoaded = false;

  bool autoCheckEnabled = true;
  String ignoredVersion = '';
  DateTime? lastCheckedAt;
  bool checking = false;
  UpdateCheckResult? lastResult;

  // 用于在仅关心「是否有新版本徽章」的导航栏/卡片间细粒度订阅。
  final ValueNotifier<String> badgeVersionNotifier = ValueNotifier<String>('');

  String _cachedLatestVersion = '';
  bool _cachedHasUpdate = false;
  String _cachedReleaseUrl = QingAppConstants.releasesUrl;
  bool _disposed = false;
  bool _prefsLoaded = false;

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
    } catch (_) {
      // 测试环境或受限存储读取失败时保持安全默认值。
    } finally {
      _prefsLoaded = true;
    }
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
      );
      final res = UpdateCheckResult.fromNativeResponse(
        raw,
        currentVersion: curVer,
        supportedAbis: appInfo.supportedAbis,
      );

      if (res.ok) {
        lastResult = res;
        lastCheckedAt = res.checkedAt;
        _cachedLatestVersion = res.latestVersion;
        _cachedHasUpdate = res.hasUpdate;
        _cachedReleaseUrl = res.htmlUrl;
        // 若用户升级到了更高版本或官方发布了不同于已忽略的新版本，则不屏蔽新版本。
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
    badgeVersionNotifier.dispose();
    super.dispose();
  }
}
