/// 应用信息常量、语义化版本比对与 GitHub Release 产物分类/ABI 推荐逻辑。
///
/// 保持与桌面端 `src/core/internal/appver/appver.go` 及
/// `src/core/internal/uisrv/update_check.go` 一致的仓库真源和判定规则。
library;

import '../state/locale_controller.dart';

class QingAppConstants {
  QingAppConstants._();

  static const String appName = 'Qing';
  static String get appTagline => LocaleController.currentL10n.appTagline;
  static const String repoOwner = 'qover12';
  static const String repoName = 'qing';
  static const String licenseName = 'MIT License';

  static const String repoUrl = 'https://github.com/$repoOwner/$repoName';
  static const String releasesUrl = '$repoUrl/releases';
  static const String issuesNewUrl = '$repoUrl/issues/new/choose';
  static const String latestReleaseApiUrl =
      'https://api.github.com/repos/$repoOwner/$repoName/releases/latest';
}

/// 语义化版本号（major.minor.patch[-prerelease]）。
class Semver {
  final int major;
  final int minor;
  final int patch;
  final String prerelease;

  const Semver({
    required this.major,
    required this.minor,
    required this.patch,
    this.prerelease = '',
  });

  static Semver? parse(String raw) {
    var s = raw.trim();
    if (s.isEmpty) return null;
    if (s.startsWith('v') || s.startsWith('V')) {
      s = s.substring(1);
    }
    // 按 SemVer 2.0.0 忽略 +build 元数据，不参与优先级比较。
    final plusIdx = s.indexOf('+');
    if (plusIdx >= 0) {
      s = s.substring(0, plusIdx);
    }
    var pre = '';
    final dashIdx = s.indexOf('-');
    if (dashIdx >= 0) {
      pre = s.substring(dashIdx + 1);
      s = s.substring(0, dashIdx);
      if (pre.isEmpty) return null;
    }
    final parts = s.split('.');
    if (parts.length < 2 || parts.length > 3) return null;
    final nums = <int>[0, 0, 0];
    for (var i = 0; i < parts.length; i++) {
      final p = parts[i];
      if (p.isEmpty || !RegExp(r'^[0-9]+$').hasMatch(p)) return null;
      final n = int.tryParse(p);
      if (n == null || n < 0) return null;
      nums[i] = n;
    }
    return Semver(
      major: nums[0],
      minor: nums[1],
      patch: nums[2],
      prerelease: pre,
    );
  }

  /// 比较两个语义化版本：a < b 返回 -1，a == b 返回 0，a > b 返回 1。
  /// 任意一方不是合法语义化版本（例如 "dev"）时返回 null。
  static int? compare(String a, String b) {
    final va = parse(a);
    final vb = parse(b);
    if (va == null || vb == null) return null;
    if (va.major != vb.major) return va.major.compareTo(vb.major);
    if (va.minor != vb.minor) return va.minor.compareTo(vb.minor);
    if (va.patch != vb.patch) return va.patch.compareTo(vb.patch);
    if (va.prerelease == vb.prerelease) return 0;
    if (va.prerelease.isEmpty) return 1;
    if (vb.prerelease.isEmpty) return -1;
    return _comparePrerelease(va.prerelease, vb.prerelease);
  }

  static int _comparePrerelease(String a, String b) {
    final pa = a.split('.');
    final pb = b.split('.');
    final n = pa.length < pb.length ? pa.length : pb.length;
    for (var i = 0; i < n; i++) {
      if (pa[i] == pb[i]) continue;
      final na = int.tryParse(pa[i]);
      final nb = int.tryParse(pb[i]);
      if (na != null && nb != null) return na.compareTo(nb);
      if (na != null) return -1;
      if (nb != null) return 1;
      return pa[i].compareTo(pb[i]);
    }
    return pa.length.compareTo(pb.length);
  }

  /// 判断 latest 是否严格高于 current，并标记 current 是否为开发构建。
  static ({bool hasUpdate, bool currentIsDev}) checkNewer(
    String current,
    String latest,
  ) {
    if (parse(current) == null) {
      return (hasUpdate: false, currentIsDev: true);
    }
    final cmp = compare(current, latest);
    if (cmp == null) {
      return (hasUpdate: false, currentIsDev: false);
    }
    return (hasUpdate: cmp < 0, currentIsDev: false);
  }
}

/// 标准化带 `v` 前缀的版本展示字符串（空或 dev 保持原样）。
String formatVersionTag(String raw) {
  final s = raw.trim();
  if (s.isEmpty) return 'dev';
  if (s.startsWith('v') || s.startsWith('V')) return 'v${s.substring(1)}';
  if (Semver.parse(s) != null) return 'v$s';
  return s;
}

/// 格式化文件字节数为易读字符串。
String formatAssetSize(int bytes) {
  if (bytes <= 0) return '';
  if (bytes >= 1024 * 1024) {
    return '${(bytes / (1024 * 1024)).toStringAsFixed(1)} MB';
  }
  if (bytes >= 1024) {
    return '${(bytes / 1024).toStringAsFixed(1)} KB';
  }
  return '$bytes B';
}

/// 格式化下载速率（字节/秒）。
String formatDownloadSpeed(int bps) {
  if (bps <= 0) return '0 B/s';
  if (bps >= 1024 * 1024) {
    return '${(bps / (1024 * 1024)).toStringAsFixed(1)} MB/s';
  }
  if (bps >= 1024) {
    return '${(bps / 1024).toStringAsFixed(1)} KB/s';
  }
  return '$bps B/s';
}

/// Release 产物摘要。
class ReleaseAsset {
  final String name;
  final int size;
  final String downloadUrl;
  final String githubUrl;
  final List<String> cnUrls;
  final String sha256;
  final String kind; // package | checksum | meta
  final String platform; // android | windows | macos | linux | ''
  final bool recommended;
  final bool unsigned;

  const ReleaseAsset({
    required this.name,
    this.size = 0,
    required this.downloadUrl,
    this.githubUrl = '',
    this.cnUrls = const [],
    this.sha256 = '',
    this.kind = 'meta',
    this.platform = '',
    this.recommended = false,
    this.unsigned = false,
  });

  String get effectiveGithubUrl =>
      githubUrl.isNotEmpty ? githubUrl : downloadUrl;

  /// 根据当前更新源与代理状态挑选适合浏览器打开的下载直链。
  String preferredBrowserUrl({
    required String sourceMode,
    String customMirror = '',
    List<String> mirrors = const [],
    String proxyMode = 'direct',
  }) {
    final gh = effectiveGithubUrl;
    switch (sourceMode) {
      case 'github':
        return gh;
      case 'custom':
        if (customMirror.isNotEmpty && gh.isNotEmpty) {
          final prefix =
              customMirror.endsWith('/') ? customMirror : '$customMirror/';
          return '$prefix$gh';
        }
        return gh;
      case 'cn':
        if (cnUrls.isNotEmpty) return cnUrls.first;
        if (mirrors.isNotEmpty && gh.isNotEmpty) return '${mirrors.first}$gh';
        return gh;
      default:
        if (proxyMode == 'upstream' || proxyMode == 'system') {
          return gh;
        }
        if (cnUrls.isNotEmpty) return cnUrls.first;
        if (mirrors.isNotEmpty && gh.isNotEmpty) return '${mirrors.first}$gh';
        return gh;
    }
  }

  ReleaseAsset copyWith({bool? recommended}) => ReleaseAsset(
        name: name,
        size: size,
        downloadUrl: downloadUrl,
        githubUrl: githubUrl,
        cnUrls: cnUrls,
        sha256: sha256,
        kind: kind,
        platform: platform,
        recommended: recommended ?? this.recommended,
        unsigned: unsigned,
      );
}

/// 分类单个 GitHub Release 附件。
({String kind, String platform, bool unsigned}) classifyReleaseAsset(
  String rawName,
) {
  final low = rawName.trim().toLowerCase();
  if (low.isEmpty) return (kind: 'meta', platform: '', unsigned: false);

  final unsigned = low.contains('unsigned');
  if (_isChecksumAsset(low)) {
    return (kind: 'checksum', platform: '', unsigned: false);
  }
  if (_isMetaAsset(low) || !_hasPackageExtension(low)) {
    return (kind: 'meta', platform: '', unsigned: false);
  }
  return (
    kind: 'package',
    platform: _detectAssetPlatform(low),
    unsigned: unsigned,
  );
}

bool _isChecksumAsset(String low) {
  return low.contains('sha256') ||
      low.contains('sha512') ||
      low.contains('checksum') ||
      low.endsWith('.sha256') ||
      low.endsWith('.sha512') ||
      low.endsWith('.md5');
}

bool _isMetaAsset(String low) {
  if (low.endsWith('.txt') ||
      low.endsWith('.md') ||
      low.endsWith('.asc') ||
      low.endsWith('.sig') ||
      low.endsWith('.json')) {
    return true;
  }
  final idx = low.lastIndexOf(RegExp(r'[/\\]'));
  final base = idx >= 0 ? low.substring(idx + 1) : low;
  if (base == 'license' ||
      base == 'copying' ||
      base == 'notice' ||
      base == 'readme' ||
      base == 'third_party_notices') {
    return true;
  }
  return base.startsWith('license.') || base.startsWith('third_party_notices');
}

bool _hasPackageExtension(String low) {
  const exts = [
    '.apk',
    '.aab',
    '.zip',
    '.exe',
    '.msi',
    '.dmg',
    '.pkg',
    '.tar.gz',
    '.tgz',
    '.tar.xz',
    '.deb',
    '.rpm',
    '.appimage',
  ];
  return exts.any(low.endsWith);
}

Set<String> _splitAssetTokens(String low) {
  final tokens = <String>{};
  final buf = StringBuffer();
  void flush() {
    if (buf.isNotEmpty) {
      tokens.add(buf.toString());
      buf.clear();
    }
  }

  for (var i = 0; i < low.length; i++) {
    final code = low.codeUnitAt(i);
    final isAlnum = (code >= 97 && code <= 122) || (code >= 48 && code <= 57);
    if (isAlnum || code == 95) {
      buf.writeCharCode(code);
    } else {
      flush();
    }
  }
  flush();

  // 保留 arm64_v8a / x86_64 等下划线复合词，避免 x86_64 误命中 x86。
  final snapshot = tokens.toList();
  for (final tok in snapshot) {
    if (!tok.contains('_') ||
        tok == 'x86_64' ||
        tok == 'arm64_v8a' ||
        tok == 'armeabi_v7a') {
      continue;
    }
    for (final sub in tok.split('_')) {
      if (sub.isNotEmpty) tokens.add(sub);
    }
  }
  return tokens;
}

String _detectAssetPlatform(String low) {
  final toks = _splitAssetTokens(low);
  if (toks.contains('android') || low.endsWith('.apk') || low.endsWith('.aab')) {
    return 'android';
  }
  if (toks.contains('windows') ||
      toks.contains('win') ||
      toks.contains('win64') ||
      toks.contains('win32') ||
      low.endsWith('.exe') ||
      low.endsWith('.msi')) {
    return 'windows';
  }
  if (toks.contains('mac') ||
      toks.contains('macos') ||
      toks.contains('darwin') ||
      toks.contains('osx') ||
      low.endsWith('.dmg') ||
      low.endsWith('.pkg')) {
    return 'macos';
  }
  if (toks.contains('linux') ||
      low.endsWith('.deb') ||
      low.endsWith('.rpm') ||
      low.endsWith('.appimage')) {
    return 'linux';
  }
  return '';
}

/// 判断单个 Release 产物是否匹配当前 Android 设备 ABI。
bool isRecommendedAndroidAsset(String rawName, String abi) {
  final info = classifyReleaseAsset(rawName);
  if (info.kind != 'package' || info.platform != 'android') return false;
  final low = rawName.trim().toLowerCase();
  if (!low.endsWith('.apk')) return false;

  final toks = _splitAssetTokens(low);
  final normAbi = abi.trim().toLowerCase().replaceAll('_', '-');

  if (normAbi == 'arm64-v8a' || normAbi == 'arm64' || normAbi == 'aarch64') {
    if (toks.contains('arm64') ||
        toks.contains('aarch64') ||
        toks.contains('arm64_v8a') ||
        toks.contains('v8a')) {
      return true;
    }
    if (toks.contains('universal')) return true;
    return false;
  }
  if (normAbi == 'x86-64' || normAbi == 'x86_64' || normAbi == 'amd64' || normAbi == 'x64') {
    if (toks.contains('x86_64') ||
        toks.contains('x64') ||
        toks.contains('amd64')) {
      return true;
    }
    if (toks.contains('universal')) return true;
    return false;
  }
  if (normAbi == 'armeabi-v7a' || normAbi == 'arm') {
    return toks.contains('armeabi_v7a') ||
        toks.contains('v7a') ||
        toks.contains('universal');
  }
  return toks.contains('universal');
}

/// 将 GitHub Release 附件列表分类并按设备支持的 ABI 优先级标记推荐包。
List<ReleaseAsset> buildReleaseAssets(
  List<dynamic> rawAssets,
  List<String> supportedAbis,
) {
  final items = <ReleaseAsset>[];
  for (final raw in rawAssets) {
    if (raw is! Map) continue;
    final name = (raw['name'] ?? '').toString().trim();
    final ghUrl = (raw['githubUrl'] ?? raw['browser_download_url'] ?? '')
        .toString()
        .trim();
    final url = (raw['browser_download_url'] ?? ghUrl).toString().trim();
    if (name.isEmpty || url.isEmpty) continue;
    final size = (raw['size'] as num?)?.toInt() ?? 0;
    final sha256 = (raw['sha256'] ?? '').toString().trim().toLowerCase();
    final rawCn = raw['cnUrls'];
    final cnUrls = rawCn is List
        ? rawCn
            .map((e) => e.toString().trim())
            .where((e) => e.isNotEmpty)
            .toList(growable: false)
        : const <String>[];
    final info = classifyReleaseAsset(name);
    items.add(
      ReleaseAsset(
        name: name,
        size: size,
        downloadUrl: url,
        githubUrl: ghUrl,
        cnUrls: cnUrls,
        sha256: sha256,
        kind: info.kind,
        platform: info.platform,
        unsigned: info.unsigned,
      ),
    );
  }

  // 优先按主 ABI 匹配；未命中时再按支持的次 ABI 尝试回退（例如 64 位设备兼容 32 位包或 universal）。
  var matched = false;
  for (final abi in supportedAbis) {
    if (abi.trim().isEmpty) continue;
    for (var i = 0; i < items.length; i++) {
      if (isRecommendedAndroidAsset(items[i].name, abi)) {
        items[i] = items[i].copyWith(recommended: true);
        matched = true;
      }
    }
    if (matched) break;
  }
  if (!matched) {
    // 若没有任何精确 ABI 命中，则兜底标记无架构限定的通用 APK。
    for (var i = 0; i < items.length; i++) {
      final it = items[i];
      if (it.kind == 'package' &&
          it.platform == 'android' &&
          it.name.toLowerCase().endsWith('.apk') &&
          !it.name.toLowerCase().contains('arm64') &&
          !it.name.toLowerCase().contains('x86') &&
          !it.name.toLowerCase().contains('armeabi')) {
        items[i] = it.copyWith(recommended: true);
      }
    }
  }
  return items;
}

/// 应用内 APK 下载与校验状态快照。
class UpdateDownloadState {
  final String state; // idle | starting | downloading | verifying | done | error | cancelled
  final String assetName;
  final String filePath;
  final int bytesDone;
  final int bytesTotal;
  final int speedBps;
  final int attempt;
  final int totalAttempts;
  final String currentSource;
  final String sha256;
  final bool verified;
  final bool reused;
  final bool missingSha;
  final String officialUrl;
  final String error;

  const UpdateDownloadState({
    this.state = 'idle',
    this.assetName = '',
    this.filePath = '',
    this.bytesDone = 0,
    this.bytesTotal = 0,
    this.speedBps = 0,
    this.attempt = 0,
    this.totalAttempts = 0,
    this.currentSource = '',
    this.sha256 = '',
    this.verified = false,
    this.reused = false,
    this.missingSha = false,
    this.officialUrl = '',
    this.error = '',
  });

  bool get isActive =>
      state == 'starting' || state == 'downloading' || state == 'verifying';

  bool get isDone => state == 'done';

  bool get isError => state == 'error';

  double? get progress {
    if (isDone) return 1.0;
    if (bytesTotal > 0 && bytesDone >= 0) {
      return (bytesDone / bytesTotal).clamp(0.0, 0.99);
    }
    return null;
  }

  factory UpdateDownloadState.fromMap(Map<String, dynamic> map) {
    return UpdateDownloadState(
      state: (map['state'] ?? 'idle').toString().trim(),
      assetName: (map['assetName'] ?? '').toString().trim(),
      filePath: (map['filePath'] ?? '').toString().trim(),
      bytesDone: (map['bytesDone'] as num?)?.toInt() ?? 0,
      bytesTotal: (map['bytesTotal'] as num?)?.toInt() ?? 0,
      speedBps: (map['speedBps'] as num?)?.toInt() ?? 0,
      attempt: (map['attempt'] as num?)?.toInt() ?? 0,
      totalAttempts: (map['totalAttempts'] as num?)?.toInt() ?? 0,
      currentSource: (map['currentSource'] ?? '').toString().trim(),
      sha256: (map['sha256'] ?? '').toString().trim(),
      verified: map['verified'] == true,
      reused: map['reused'] == true,
      missingSha: map['missingSha'] == true,
      officialUrl: (map['officialUrl'] ?? '').toString().trim(),
      error: (map['error'] ?? '').toString().trim(),
    );
  }
}

/// 单次检查更新结果。
class UpdateCheckResult {
  final bool ok;
  final String error;
  final bool rateLimited;
  final String currentVersion;
  final bool currentIsDev;
  final String latestVersion;
  final bool hasUpdate;
  final String releaseName;
  final String publishedAt;
  final String notes;
  final String htmlUrl;
  final String releasesUrl;
  final String cnReleasesUrl;
  final String proxyMode; // upstream | system | direct
  final String sourceMode; // auto | cn | github | custom
  final String customMirror;
  final String hitSource;
  final List<String> mirrors;
  final List<ReleaseAsset> assets;
  final DateTime checkedAt;

  const UpdateCheckResult({
    required this.ok,
    this.error = '',
    this.rateLimited = false,
    required this.currentVersion,
    this.currentIsDev = false,
    this.latestVersion = '',
    this.hasUpdate = false,
    this.releaseName = '',
    this.publishedAt = '',
    this.notes = '',
    this.htmlUrl = '',
    this.releasesUrl = QingAppConstants.releasesUrl,
    this.cnReleasesUrl = '',
    this.proxyMode = 'direct',
    this.sourceMode = 'auto',
    this.customMirror = '',
    this.hitSource = '',
    this.mirrors = const [],
    this.assets = const [],
    required this.checkedAt,
  });

  /// 从原生侧 `checkLatestRelease` 返回的结构解析。
  factory UpdateCheckResult.fromNativeResponse(
    Map<String, dynamic> res, {
    required String currentVersion,
    required List<String> supportedAbis,
    DateTime? now,
  }) {
    final checkedAt = now ?? DateTime.now();
    final proxyMode = (res['proxyMode'] ??
            (res['usedUpstreamProxy'] == true ? 'upstream' : 'direct'))
        .toString()
        .trim();
    final sourceMode = (res['sourceMode'] ?? 'auto').toString().trim();
    final customMirror = (res['customMirror'] ?? '').toString().trim();
    final hitSource = (res['hitSource'] ?? '').toString().trim();

    if (res['ok'] != true) {
      final statusCode = (res['statusCode'] as num?)?.toInt() ?? 0;
      final rateLimited =
          res['rateLimited'] == true || statusCode == 403 || statusCode == 429;
      final err = (res['error'] as String?)?.trim() ??
          LocaleController.currentL10n.updateCheckFailed;
      return UpdateCheckResult(
        ok: false,
        error: err,
        rateLimited: rateLimited,
        currentVersion: currentVersion,
        currentIsDev: Semver.parse(currentVersion) == null,
        proxyMode: proxyMode,
        sourceMode: sourceMode,
        customMirror: customMirror,
        hitSource: hitSource,
        checkedAt: checkedAt,
      );
    }

    final payload = res['payload'];
    if (payload is! Map) {
      return UpdateCheckResult(
        ok: false,
        error: LocaleController.currentL10n.updateInvalidResp,
        currentVersion: currentVersion,
        currentIsDev: Semver.parse(currentVersion) == null,
        proxyMode: proxyMode,
        sourceMode: sourceMode,
        customMirror: customMirror,
        hitSource: hitSource,
        checkedAt: checkedAt,
      );
    }

    final draft = payload['draft'] == true;
    final prerelease = payload['prerelease'] == true;
    final tag = (payload['tag_name'] ?? payload['tag'] ?? '').toString().trim();
    if (draft || prerelease || tag.isEmpty) {
      return UpdateCheckResult(
        ok: false,
        error: LocaleController.currentL10n.updateNoRelease,
        currentVersion: currentVersion,
        currentIsDev: Semver.parse(currentVersion) == null,
        proxyMode: proxyMode,
        sourceMode: sourceMode,
        customMirror: customMirror,
        hitSource: hitSource,
        checkedAt: checkedAt,
      );
    }

    final cmp = Semver.checkNewer(currentVersion, tag);
    final rawName = (payload['name'] ?? '').toString().trim();
    final htmlUrl =
        (payload['html_url'] ?? payload['htmlUrl'] ?? '').toString().trim();
    final relUrl = (payload['releasesUrl'] ?? '').toString().trim();
    final cnRelUrl = (payload['cnReleasesUrl'] ?? '').toString().trim();
    final rawMirrors = payload['mirrors'];
    final mirrors = rawMirrors is List
        ? rawMirrors
            .map((e) => e.toString().trim())
            .where((e) => e.isNotEmpty)
            .toList(growable: false)
        : const <String>[];
    final rawAssets = payload['assets'];
    final assets = rawAssets is List
        ? buildReleaseAssets(rawAssets, supportedAbis)
        : const <ReleaseAsset>[];

    return UpdateCheckResult(
      ok: true,
      currentVersion: currentVersion,
      currentIsDev: cmp.currentIsDev,
      latestVersion: tag,
      hasUpdate: cmp.hasUpdate,
      releaseName: rawName.isEmpty ? '${QingAppConstants.appName} $tag' : rawName,
      publishedAt:
          (payload['published_at'] ?? payload['publishedAt'] ?? '').toString().trim(),
      notes: (payload['body'] ?? payload['notes'] ?? '').toString().trim(),
      htmlUrl: htmlUrl.isEmpty ? QingAppConstants.releasesUrl : htmlUrl,
      releasesUrl: relUrl.isEmpty ? QingAppConstants.releasesUrl : relUrl,
      cnReleasesUrl: cnRelUrl,
      proxyMode: proxyMode,
      sourceMode: sourceMode,
      customMirror: customMirror,
      hitSource: hitSource,
      mirrors: mirrors,
      assets: assets,
      checkedAt: checkedAt,
    );
  }
}

/// 格式化 ISO 发布时间（如 `2026-12-18T10:30:00Z`）为本地 `YYYY-MM-DD`。
String formatPublishedDate(String iso) {
  final s = iso.trim();
  if (s.isEmpty) return '';
  final dt = DateTime.tryParse(s);
  if (dt == null) return s.length >= 10 ? s.substring(0, 10) : s;
  final local = dt.toLocal();
  final y = local.year.toString().padLeft(4, '0');
  final m = local.month.toString().padLeft(2, '0');
  final d = local.day.toString().padLeft(2, '0');
  return '$y-$m-$d';
}

/// 格式化最近检查时间为简洁中文相对文案。
String formatRelativeCheckTime(DateTime? dt, {DateTime? now}) {
  if (dt == null) return LocaleController.currentL10n.timeNeverChecked;
  final ref = now ?? DateTime.now();
  final diff = ref.difference(dt);
  if (diff.isNegative || diff.inMinutes < 1) return LocaleController.currentL10n.timeJustNow;
  if (diff.inMinutes < 60) return LocaleController.currentL10n.timeMinutesAgo(diff.inMinutes);
  if (diff.inHours < 24) return LocaleController.currentL10n.timeHoursAgo(diff.inHours);
  if (diff.inDays < 30) return LocaleController.currentL10n.timeDaysAgo(diff.inDays);
  final y = dt.year.toString().padLeft(4, '0');
  final m = dt.month.toString().padLeft(2, '0');
  final d = dt.day.toString().padLeft(2, '0');
  return '$y-$m-$d';
}
