import 'dart:convert';
import 'package:flutter/services.dart';
import '../state/locale_controller.dart';

class CaptureStatus {
  final bool capturing;
  final bool coreRunning;
  final bool tunRunning;
  final String mode; // standalone | collaborative
  final String collabAddr;
  final String collabApiAddr;
  final String collabName;
  final String apiAddr;
  final String proxyAddr;
  final bool mcpLanEnabled;
  final int mcpLanPort;
  final String caPath;
  final String caHash;
  final String caSource; // standalone | collab
  final String caDesktopName;
  final String caSha256;
  final String caNotAfter;
  final bool caExpired;
  final int activeConns;
  final int totalConns;
  final int collabFailures;
  final int collabConsecFailures;
  final String collabLastError;
  final String collabState; // '' | connected | reconnecting | desktop_stopped | unreachable | token_invalid
  final String collabMessage;
  final bool collabNeedsRePair;
  final String underlyingNetwork;
  final String lastError;
  final bool overlayRunning;
  final int pendingBreakpoints;
  final bool batteryOptIgnored;
  final bool batteryBackgroundRestricted;
  final bool batteryOptDismissed;
  final bool notificationGranted;
  final String openRoute;

  const CaptureStatus({
    this.capturing = false,
    this.coreRunning = false,
    this.tunRunning = false,
    this.mode = 'standalone',
    this.collabAddr = '',
    this.collabApiAddr = '',
    this.collabName = '',
    this.apiAddr = '127.0.0.1:19001',
    this.proxyAddr = '127.0.0.1:19000',
    this.mcpLanEnabled = false,
    this.mcpLanPort = 19002,
    this.caPath = '',
    this.caHash = '',
    this.caSource = 'standalone',
    this.caDesktopName = '',
    this.caSha256 = '',
    this.caNotAfter = '',
    this.caExpired = false,
    this.activeConns = 0,
    this.totalConns = 0,
    this.collabFailures = 0,
    this.collabConsecFailures = 0,
    this.collabLastError = '',
    this.collabState = '',
    this.collabMessage = '',
    this.collabNeedsRePair = false,
    this.underlyingNetwork = '',
    this.lastError = '',
    this.overlayRunning = false,
    this.pendingBreakpoints = 0,
    this.batteryOptIgnored = true,
    this.batteryBackgroundRestricted = false,
    this.batteryOptDismissed = false,
    this.notificationGranted = true,
    this.openRoute = '',
  });

  bool get isCollaborative => mode == 'collaborative';

  CaptureStatus copyWith({
    bool? capturing,
    bool? overlayRunning,
    int? pendingBreakpoints,
    bool? batteryOptIgnored,
    bool? batteryBackgroundRestricted,
    bool? batteryOptDismissed,
    bool? notificationGranted,
  }) {
    return CaptureStatus(
      capturing: capturing ?? this.capturing,
      coreRunning: coreRunning,
      tunRunning: tunRunning,
      mode: mode,
      collabAddr: collabAddr,
      collabApiAddr: collabApiAddr,
      collabName: collabName,
      apiAddr: apiAddr,
      proxyAddr: proxyAddr,
      mcpLanEnabled: mcpLanEnabled,
      mcpLanPort: mcpLanPort,
      caPath: caPath,
      caHash: caHash,
      caSource: caSource,
      caDesktopName: caDesktopName,
      caSha256: caSha256,
      caNotAfter: caNotAfter,
      caExpired: caExpired,
      activeConns: activeConns,
      totalConns: totalConns,
      collabFailures: collabFailures,
      collabConsecFailures: collabConsecFailures,
      collabLastError: collabLastError,
      collabState: collabState,
      collabMessage: collabMessage,
      collabNeedsRePair: collabNeedsRePair,
      underlyingNetwork: underlyingNetwork,
      lastError: lastError,
      overlayRunning: overlayRunning ?? this.overlayRunning,
      pendingBreakpoints: pendingBreakpoints ?? this.pendingBreakpoints,
      batteryOptIgnored: batteryOptIgnored ?? this.batteryOptIgnored,
      batteryBackgroundRestricted:
          batteryBackgroundRestricted ?? this.batteryBackgroundRestricted,
      batteryOptDismissed: batteryOptDismissed ?? this.batteryOptDismissed,
      notificationGranted: notificationGranted ?? this.notificationGranted,
      openRoute: openRoute,
    );
  }

  factory CaptureStatus.fromMap(Map<dynamic, dynamic> m) {
    return CaptureStatus(
      capturing: m['capturing'] == true,
      coreRunning: m['coreRunning'] == true,
      tunRunning: m['tunRunning'] == true,
      mode: (m['mode'] as String?) ?? 'standalone',
      collabAddr: (m['collabAddr'] as String?) ?? '',
      collabApiAddr: (m['collabApiAddr'] as String?) ?? '',
      collabName: (m['collabName'] as String?) ?? '',
      apiAddr: (m['apiAddr'] as String?) ?? '127.0.0.1:19001',
      proxyAddr: (m['proxyAddr'] as String?) ?? '127.0.0.1:19000',
      mcpLanEnabled: m['mcpLanEnabled'] == true,
      mcpLanPort: (m['mcpLanPort'] as num?)?.toInt() ?? 19002,
      caPath: (m['caPath'] as String?) ?? '',
      caHash: (m['caHash'] as String?) ?? '',
      caSource: (m['caSource'] as String?) ?? 'standalone',
      caDesktopName: (m['caDesktopName'] as String?) ?? '',
      caSha256: (m['caSha256'] as String?) ?? '',
      caNotAfter: (m['caNotAfter'] as String?) ?? '',
      caExpired: m['caExpired'] == true,
      activeConns: (m['activeConns'] as num?)?.toInt() ?? 0,
      totalConns: (m['totalConns'] as num?)?.toInt() ?? 0,
      collabFailures: (m['collabFailures'] as num?)?.toInt() ?? 0,
      collabConsecFailures: (m['collabConsecFailures'] as num?)?.toInt() ?? 0,
      collabLastError: (m['collabLastError'] as String?) ?? '',
      collabState: (m['collabState'] as String?) ?? '',
      collabMessage: (m['collabMessage'] as String?) ?? '',
      collabNeedsRePair: m['collabNeedsRePair'] == true,
      underlyingNetwork: (m['underlyingNetwork'] as String?) ?? '',
      lastError: (m['lastError'] as String?) ?? '',
      overlayRunning: m['overlayRunning'] == true,
      pendingBreakpoints: (m['pendingBreakpoints'] as num?)?.toInt() ?? 0,
      batteryOptIgnored: m['batteryOptIgnored'] != false,
      batteryBackgroundRestricted: m['batteryBackgroundRestricted'] == true,
      batteryOptDismissed: m['batteryOptDismissed'] == true,
      notificationGranted: m['notificationGranted'] != false,
      openRoute: (m['openRoute'] as String?) ?? '',
    );
  }
}

/// 将地址字符串（支持 IPv4、域名、`[ipv6]:port`、裸 IPv6 或带 scheme URL）的端口替换为指定端口。
String replaceAddressPort(String rawAddr, int port) {
  var s = rawAddr.trim();
  if (s.isEmpty) return '';
  final schemeIdx = s.indexOf('://');
  if (schemeIdx >= 0) {
    s = s.substring(schemeIdx + 3);
  }
  final slashIdx = s.indexOf('/');
  if (slashIdx >= 0) {
    s = s.substring(0, slashIdx);
  }
  if (s.isEmpty) return '';

  String host;
  if (s.startsWith('[')) {
    final closeIdx = s.indexOf(']');
    host = closeIdx > 1 ? s.substring(1, closeIdx) : s.substring(1);
  } else {
    final firstColon = s.indexOf(':');
    final lastColon = s.lastIndexOf(':');
    if (firstColon != -1 && firstColon != lastColon) {
      // 多个冒号且无方括号：视为裸 IPv6 地址（不可按冒号截断）
      host = s;
    } else if (lastColon > 0) {
      host = s.substring(0, lastColon);
    } else {
      host = s;
    }
  }
  host = host.trim();
  if (host.isEmpty) return '';
  return host.contains(':') ? '[$host]:$port' : '$host:$port';
}

class DesktopProfile {
  final String id;
  final String proxyAddr;
  final String controlAddr;
  final String token;
  final String defaultName;
  final String customName;
  final String caSha256;
  final String caHashFile;
  final int lastUsedAt;
  final String kind; // qing | generic

  const DesktopProfile({
    required this.id,
    this.proxyAddr = '',
    this.controlAddr = '',
    this.token = '',
    this.defaultName = '',
    this.customName = '',
    this.caSha256 = '',
    this.caHashFile = '',
    this.lastUsedAt = 0,
    this.kind = 'qing',
  });

  bool get isQingDesktop => kind != 'generic';

  String get displayName {
    if (customName.trim().isNotEmpty) return customName.trim();
    if (defaultName.trim().isNotEmpty) return defaultName.trim();
    return proxyAddr.trim();
  }

  String get effectiveControlAddr {
    if (!isQingDesktop) return '';
    if (controlAddr.trim().isNotEmpty) return controlAddr.trim();
    if (proxyAddr.trim().isEmpty) return '';
    return replaceAddressPort(proxyAddr, 9001);
  }

  factory DesktopProfile.fromMap(Map<dynamic, dynamic> m) {
    final ctrl = (m['controlAddr'] as String?) ?? '';
    final sha = (m['caSha256'] as String?) ?? '';
    final rawKind = ((m['kind'] as String?) ?? '').trim();
    final kind = rawKind == 'generic' || rawKind == 'qing'
        ? rawKind
        : (ctrl.trim().isNotEmpty || sha.trim().isNotEmpty ? 'qing' : 'generic');
    return DesktopProfile(
      id: (m['id'] as String?) ?? '',
      proxyAddr: (m['proxyAddr'] as String?) ?? '',
      controlAddr: kind == 'generic' ? '' : ctrl,
      token: (m['token'] as String?) ?? '',
      defaultName: (m['defaultName'] as String?) ?? '',
      customName: (m['customName'] as String?) ?? '',
      caSha256: sha,
      caHashFile: (m['caHashFile'] as String?) ?? '',
      lastUsedAt: (m['lastUsedAt'] as num?)?.toInt() ?? 0,
      kind: kind,
    );
  }
}

class CapturePrefs {
  final String mode;
  final String collabAddr;
  final String collabApiAddr;
  final String collabToken;
  final String collabName;
  final String activeDesktopId;
  final List<DesktopProfile> desktops;
  final String deviceId;
  final String filterMode; // all | whitelist | blacklist
  final List<String> filterPackages;
  final bool blockQuic;
  final String dnsServer;
  final String upstreamProxy;
  final bool mcpLanEnabled;
  final int mcpLanPort;

  const CapturePrefs({
    this.mode = 'standalone',
    this.collabAddr = '',
    this.collabApiAddr = '',
    this.collabToken = '',
    this.collabName = '',
    this.activeDesktopId = '',
    this.desktops = const [],
    this.deviceId = '',
    this.filterMode = 'all',
    this.filterPackages = const [],
    this.blockQuic = true,
    this.dnsServer = '223.5.5.5',
    this.upstreamProxy = '',
    this.mcpLanEnabled = false,
    this.mcpLanPort = 19002,
  });

  DesktopProfile? get activeDesktop {
    if (desktops.isEmpty) return null;
    for (final d in desktops) {
      if (d.id == activeDesktopId) return d;
    }
    return desktops.first;
  }

  String get activeDesktopDisplayName {
    final active = activeDesktop;
    if (active != null) return active.displayName;
    if (collabName.trim().isNotEmpty) return collabName.trim();
    return collabAddr.trim();
  }

  String get effectiveCollabControlAddr {
    final active = activeDesktop;
    if (active != null && !active.isQingDesktop) return '';
    if (collabApiAddr.trim().isNotEmpty) return collabApiAddr.trim();
    if (collabAddr.trim().isEmpty) return '';
    return replaceAddressPort(collabAddr, 9001);
  }

  factory CapturePrefs.fromMap(Map<dynamic, dynamic> m) {
    final pkgs = (m['filterPackages'] as List?)
            ?.map((e) => e.toString())
            .toList() ??
        const <String>[];
    final desks = (m['desktops'] as List?)
            ?.whereType<Map>()
            .map(DesktopProfile.fromMap)
            .toList() ??
        const <DesktopProfile>[];
    return CapturePrefs(
      mode: (m['mode'] as String?) ?? 'standalone',
      collabAddr: (m['collabAddr'] as String?) ?? '',
      collabApiAddr: (m['collabApiAddr'] as String?) ?? '',
      collabToken: (m['collabToken'] as String?) ?? '',
      collabName: (m['collabName'] as String?) ?? '',
      activeDesktopId: (m['activeDesktopId'] as String?) ?? '',
      desktops: desks,
      deviceId: (m['deviceId'] as String?) ?? '',
      filterMode: (m['filterMode'] as String?) ?? 'all',
      filterPackages: pkgs,
      blockQuic: m['blockQuic'] != false,
      dnsServer: (m['dnsServer'] as String?) ?? '223.5.5.5',
      upstreamProxy: (m['upstreamProxy'] as String?) ?? '',
      mcpLanEnabled: m['mcpLanEnabled'] == true,
      mcpLanPort: (m['mcpLanPort'] as num?)?.toInt() ?? 19002,
    );
  }
}

class InstalledApp {
  final String pkg;
  final String label;
  final bool isSystem;
  final int uid;

  const InstalledApp({
    required this.pkg,
    required this.label,
    required this.isSystem,
    required this.uid,
  });

  factory InstalledApp.fromMap(Map<dynamic, dynamic> m) {
    return InstalledApp(
      pkg: (m['pkg'] as String?) ?? '',
      label: (m['label'] as String?) ?? '',
      isSystem: m['isSystem'] == true,
      uid: (m['uid'] as num?)?.toInt() ?? 0,
    );
  }
}

class DiscoveredDesktop {
  final String name;
  final String host;
  final int proxyPort;
  final int uiPort;
  final bool capturing;
  final String proxyType;
  final String caSha256;
  final String caHashFile;

  const DiscoveredDesktop({
    required this.name,
    required this.host,
    required this.proxyPort,
    this.uiPort = 9001,
    this.capturing = false,
    this.proxyType = 'http',
    this.caSha256 = '',
    this.caHashFile = '',
  });

  String get address => '$host:$proxyPort';
  String get controlAddr => '$host:${uiPort > 0 ? uiPort : 9001}';

  factory DiscoveredDesktop.fromJson(Map<String, dynamic> m) {
    return DiscoveredDesktop(
      name: (m['name'] as String?) ?? '',
      host: (m['host'] as String?) ?? '',
      proxyPort: (m['proxyPort'] as num?)?.toInt() ?? 9000,
      uiPort: (m['uiPort'] as num?)?.toInt() ?? 9001,
      capturing: m['capturing'] == true,
      proxyType: (m['proxyType'] as String?) ?? 'http',
      caSha256: (m['caSha256'] as String?) ?? '',
      caHashFile: (m['caHashFile'] as String?) ?? '',
    );
  }
}

class CertEntryInfo {
  final String fileName;
  final String subjectCN;
  final String ownerLabel;
  final String notAfter;
  final String sha256;
  final bool isCurrentCA;
  final bool isKnownDesktopCA;
  final bool isQingCA;
  final bool expired;
  final bool stale;
  final String location;

  const CertEntryInfo({
    required this.fileName,
    this.subjectCN = '',
    this.ownerLabel = '',
    this.notAfter = '',
    this.sha256 = '',
    this.isCurrentCA = false,
    this.isKnownDesktopCA = false,
    this.isQingCA = false,
    this.expired = false,
    this.stale = false,
    this.location = 'module',
  });

  factory CertEntryInfo.fromMap(Map<dynamic, dynamic> m) {
    return CertEntryInfo(
      fileName: (m['fileName'] as String?) ?? '',
      subjectCN: (m['subjectCN'] as String?) ?? LocaleController.currentL10n.nativeUnknownCert,
      ownerLabel: (m['ownerLabel'] as String?) ?? '',
      notAfter: (m['notAfter'] as String?) ?? '',
      sha256: (m['sha256'] as String?) ?? '',
      isCurrentCA: m['isCurrentCA'] == true,
      isKnownDesktopCA: m['isKnownDesktopCA'] == true,
      isQingCA: m['isQingCA'] == true,
      expired: m['expired'] == true,
      stale: m['stale'] == true,
      location: (m['location'] as String?) ?? 'module',
    );
  }
}

class DesktopCertStatus {
  final String desktopId;
  final String displayName;
  final String defaultName;
  final String proxyAddr;
  final String controlAddr;
  final String caSha256;
  final String caHashFile;
  final bool inModule;
  final bool systemInstalled;
  final bool userInstalled;
  final bool effectiveInstalled;
  final String effectiveVia;

  const DesktopCertStatus({
    required this.desktopId,
    this.displayName = '',
    this.defaultName = '',
    this.proxyAddr = '',
    this.controlAddr = '',
    this.caSha256 = '',
    this.caHashFile = '',
    this.inModule = false,
    this.systemInstalled = false,
    this.userInstalled = false,
    this.effectiveInstalled = false,
    this.effectiveVia = 'none',
  });

  factory DesktopCertStatus.fromMap(Map<dynamic, dynamic> m) {
    return DesktopCertStatus(
      desktopId: (m['desktopId'] as String?) ?? '',
      displayName: (m['displayName'] as String?) ?? '',
      defaultName: (m['defaultName'] as String?) ?? '',
      proxyAddr: (m['proxyAddr'] as String?) ?? '',
      controlAddr: (m['controlAddr'] as String?) ?? '',
      caSha256: (m['caSha256'] as String?) ?? '',
      caHashFile: (m['caHashFile'] as String?) ?? '',
      inModule: m['inModule'] == true,
      systemInstalled: m['systemInstalled'] == true,
      userInstalled: m['userInstalled'] == true,
      effectiveInstalled: m['effectiveInstalled'] == true,
      effectiveVia: (m['effectiveVia'] as String?) ?? 'none',
    );
  }
}

class CertStatus {
  final bool caExists;
  final String caPath;
  final String caHashFile;
  final String sha256;
  final String caSource; // standalone | collab
  final String caDesktopName;
  final String caNotAfter;
  final bool caExpired;
  final bool userInstalled;
  final bool systemInstalled;
  final bool effectiveInstalled;
  final String effectiveVia; // module | system | user | none
  final bool hasRoot;
  final String rootFramework;
  final bool moduleInstalled;
  final String moduleState;
  final String moduleVersion;
  final String moduleTargetVersion;
  final bool moduleNeedsUpgrade;
  final bool currentCAInModule;
  final List<CertEntryInfo> moduleCerts;
  final List<DesktopCertStatus> desktopCerts;
  final List<CertEntryInfo> staleCerts;
  final int sdkInt;
  final String release;

  const CertStatus({
    this.caExists = false,
    this.caPath = '',
    this.caHashFile = '',
    this.sha256 = '',
    this.caSource = 'standalone',
    this.caDesktopName = '',
    this.caNotAfter = '',
    this.caExpired = false,
    this.userInstalled = false,
    this.systemInstalled = false,
    this.effectiveInstalled = false,
    this.effectiveVia = 'none',
    this.hasRoot = false,
    this.rootFramework = '',
    this.moduleInstalled = false,
    this.moduleState = 'not_installed',
    this.moduleVersion = '',
    this.moduleTargetVersion = 'v1.0.0',
    this.moduleNeedsUpgrade = false,
    this.currentCAInModule = false,
    this.moduleCerts = const [],
    this.desktopCerts = const [],
    this.staleCerts = const [],
    this.sdkInt = 0,
    this.release = '',
  });

  factory CertStatus.fromMap(Map<dynamic, dynamic> m) {
    List<CertEntryInfo> parseList(dynamic raw) {
      if (raw is! List) return const [];
      return raw.whereType<Map>().map(CertEntryInfo.fromMap).toList();
    }

    final desks = (m['desktopCerts'] as List?)
            ?.whereType<Map>()
            .map(DesktopCertStatus.fromMap)
            .toList() ??
        const <DesktopCertStatus>[];

    return CertStatus(
      caExists: m['caExists'] == true,
      caPath: (m['caPath'] as String?) ?? '',
      caHashFile: (m['caHashFile'] as String?) ?? '',
      sha256: (m['sha256'] as String?) ?? '',
      caSource: (m['caSource'] as String?) ?? 'standalone',
      caDesktopName: (m['caDesktopName'] as String?) ?? '',
      caNotAfter: (m['caNotAfter'] as String?) ?? '',
      caExpired: m['caExpired'] == true,
      userInstalled: m['userInstalled'] == true,
      systemInstalled: m['systemInstalled'] == true,
      effectiveInstalled: m['effectiveInstalled'] == true,
      effectiveVia: (m['effectiveVia'] as String?) ?? 'none',
      hasRoot: m['hasRoot'] == true,
      rootFramework: (m['rootFramework'] as String?) ?? '',
      moduleInstalled: m['moduleInstalled'] == true,
      moduleState: (m['moduleState'] as String?) ?? 'not_installed',
      moduleVersion: (m['moduleVersion'] as String?) ?? '',
      moduleTargetVersion:
          (m['moduleTargetVersion'] as String?) ?? 'v1.0.0',
      moduleNeedsUpgrade: m['moduleNeedsUpgrade'] == true,
      currentCAInModule: m['currentCAInModule'] == true,
      moduleCerts: parseList(m['moduleCerts']),
      desktopCerts: desks,
      staleCerts: parseList(m['staleCerts']),
      sdkInt: (m['sdkInt'] as num?)?.toInt() ?? 0,
      release: (m['release'] as String?) ?? '',
    );
  }
}

class AppMetadata {
  final String versionName;
  final int versionCode;
  final String packageName;
  final List<String> supportedAbis;
  final String primaryAbi;
  final String androidRelease;
  final int sdkInt;
  final String manufacturer;
  final String brand;
  final String model;
  final bool isDebuggable;
  final String signingKind; // release | debug | unknown
  final String appIconPngBase64;

  const AppMetadata({
    this.versionName = '',
    this.versionCode = 0,
    this.packageName = '',
    this.supportedAbis = const [],
    this.primaryAbi = '',
    this.androidRelease = '',
    this.sdkInt = 0,
    this.manufacturer = '',
    this.brand = '',
    this.model = '',
    this.isDebuggable = false,
    this.signingKind = 'unknown',
    this.appIconPngBase64 = '',
  });

  String get versionLabel {
    final v = versionName.trim().isEmpty ? 'dev' : versionName.trim();
    final withV =
        (v.startsWith('v') || v.startsWith('V') || v == 'dev') ? v : 'v$v';
    return versionCode > 0 ? '$withV ($versionCode)' : withV;
  }

  String get deviceDisplayName {
    final m = model.trim();
    final mfr = manufacturer.trim();
    if (m.isEmpty) return mfr.isEmpty ? LocaleController.currentL10n.nativeAndroidDevice : mfr;
    if (mfr.isEmpty || m.toLowerCase().startsWith(mfr.toLowerCase())) return m;
    return '$mfr $m';
  }

  String get platformLabel {
    final parts = <String>[];
    if (androidRelease.trim().isNotEmpty) {
      parts.add('Android $androidRelease');
    } else {
      parts.add('Android');
    }
    if (sdkInt > 0) parts.add('API $sdkInt');
    if (primaryAbi.trim().isNotEmpty) parts.add(primaryAbi.trim());
    return parts.join(' · ');
  }

  String get signingLabel {
    switch (signingKind) {
      case 'release':
        return LocaleController.currentL10n.nativeSigRelease;
      case 'debug':
        return LocaleController.currentL10n.nativeSigDebug;
      default:
        return isDebuggable ? LocaleController.currentL10n.nativeBuildDebug : LocaleController.currentL10n.commonUnknown;
    }
  }

  factory AppMetadata.fromMap(Map<dynamic, dynamic> m) {
    final abis = (m['supportedAbis'] as List?)
            ?.map((e) => e.toString())
            .where((e) => e.isNotEmpty)
            .toList() ??
        const <String>[];
    return AppMetadata(
      versionName: (m['versionName'] as String?) ?? '',
      versionCode: (m['versionCode'] as num?)?.toInt() ?? 0,
      packageName: (m['packageName'] as String?) ?? '',
      supportedAbis: abis,
      primaryAbi: (m['primaryAbi'] as String?) ??
          (abis.isNotEmpty ? abis.first : ''),
      androidRelease: (m['androidRelease'] as String?) ?? '',
      sdkInt: (m['sdkInt'] as num?)?.toInt() ?? 0,
      manufacturer: (m['manufacturer'] as String?) ?? '',
      brand: (m['brand'] as String?) ?? '',
      model: (m['model'] as String?) ?? '',
      isDebuggable: m['isDebuggable'] == true,
      signingKind: (m['signingKind'] as String?) ?? 'unknown',
      appIconPngBase64: (m['appIconPng'] as String?) ?? '',
    );
  }
}

class NativeBridge {
  static const MethodChannel _ch = MethodChannel('com.qing.proxy/native');
  static const EventChannel _events = EventChannel('com.qing.proxy/events');

  static Stream<CaptureStatus> statusStream() {
    return _events.receiveBroadcastStream().map((ev) {
      if (ev is Map) return CaptureStatus.fromMap(ev);
      return const CaptureStatus();
    });
  }

  static Future<CaptureStatus> ensureCoreStarted() async {
    final res = await _ch.invokeMethod<Map>('ensureCoreStarted');
    return CaptureStatus.fromMap(res ?? const {});
  }

  static Future<CaptureStatus> getStatus() async {
    final res = await _ch.invokeMethod<Map>('getStatus');
    return CaptureStatus.fromMap(res ?? const {});
  }

  static Future<CapturePrefs> getPrefs() async {
    final res = await _ch.invokeMethod<Map>('getPrefs');
    return CapturePrefs.fromMap(res ?? const {});
  }

  static Future<CapturePrefs> savePrefs(Map<String, dynamic> patch) async {
    final res = await _ch.invokeMethod<Map>('savePrefs', patch);
    return CapturePrefs.fromMap(res ?? const {});
  }

  static Future<Map<String, dynamic>> upsertDesktop({
    required String proxyAddr,
    String controlAddr = '',
    String token = '',
    required String defaultName,
    String? customName,
    String caSha256 = '',
    String caHashFile = '',
    String? id,
    bool setActive = true,
    bool switchMode = true,
    String kind = 'qing',
  }) async {
    final res = await _ch.invokeMethod<Map>('upsertDesktop', {
      'proxyAddr': proxyAddr,
      'controlAddr': controlAddr,
      'token': token,
      'defaultName': defaultName,
      'customName': ?customName,
      'caSha256': caSha256,
      'caHashFile': caHashFile,
      'id': ?id,
      'setActive': setActive,
      'switchMode': switchMode,
      'kind': kind,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> selectDesktop(
    String id, {
    bool switchMode = true,
  }) async {
    final res = await _ch.invokeMethod<Map>('selectDesktop', {
      'id': id,
      'switchMode': switchMode,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> renameDesktop(
    String id,
    String customName,
  ) async {
    final res = await _ch.invokeMethod<Map>('renameDesktop', {
      'id': id,
      'customName': customName,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> deleteDesktop(String id) async {
    final res = await _ch.invokeMethod<Map>('deleteDesktop', {'id': id});
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> installDesktopCert({
    String desktopId = '',
    String controlAddr = '',
    String desktopName = '',
    String method = 'auto_module', // auto_module | module | system | user
  }) async {
    final res = await _ch.invokeMethod<Map>('installDesktopCert', {
      'desktopId': desktopId,
      'controlAddr': controlAddr,
      'desktopName': desktopName,
      'method': method,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> startCapture() async {
    final res = await _ch.invokeMethod<Map>('startCapture');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<void> stopCapture() async {
    await _ch.invokeMethod('stopCapture');
  }

  static Future<List<InstalledApp>> listInstalledApps({
    bool includeSystem = false,
  }) async {
    final res = await _ch.invokeMethod<List>(
      'listInstalledApps',
      {'includeSystem': includeSystem},
    );
    if (res == null) return const [];
    return res
        .whereType<Map>()
        .map((e) => InstalledApp.fromMap(e))
        .toList();
  }

  static Future<String> getAppIconBase64(String pkg) async {
    final res = await _ch.invokeMethod<String>('getAppIcon', {'pkg': pkg});
    return res ?? '';
  }

  static Future<List<DiscoveredDesktop>> discoverDesktops({
    int timeoutMs = 1500,
  }) async {
    final raw = await _ch.invokeMethod<String>(
      'discoverDesktops',
      {'timeoutMs': timeoutMs},
    );
    if (raw == null || raw.isEmpty) return const [];
    final m = jsonDecode(raw) as Map<String, dynamic>;
    final list = (m['desktops'] as List?) ?? const [];
    return list
        .whereType<Map<String, dynamic>>()
        .map(DiscoveredDesktop.fromJson)
        .toList();
  }

  static Future<Map<String, dynamic>> pingDesktop(String addr) async {
    final raw = await _ch.invokeMethod<String>('pingDesktop', {'addr': addr});
    if (raw == null || raw.isEmpty) return {'ok': false, 'error': LocaleController.currentL10n.commonNoResponse};
    return jsonDecode(raw) as Map<String, dynamic>;
  }

  static Future<Map<String, dynamic>> syncAppInfo({
    String addr = '',
    bool force = false,
  }) async {
    final raw = await _ch.invokeMethod<String>(
      'syncAppInfo',
      {'addr': addr, 'force': force},
    );
    if (raw == null || raw.isEmpty) return {'ok': false};
    return jsonDecode(raw) as Map<String, dynamic>;
  }

  static Future<Map<String, dynamic>> pairDesktopCert({
    required String controlAddr,
    String token = '',
    String desktopName = '',
  }) async {
    final res = await _ch.invokeMethod<Map>('pairDesktopCert', {
      'controlAddr': controlAddr,
      'token': token,
      'desktopName': desktopName,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> clearCollabCert({
    bool regenerate = true,
  }) async {
    final res = await _ch.invokeMethod<Map>('clearCollabCert', {
      'regenerate': regenerate,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> requestDesktopStartCapture({
    required String controlAddr,
    String token = '',
  }) async {
    final res = await _ch.invokeMethod<Map>('requestDesktopStartCapture', {
      'controlAddr': controlAddr,
      'token': token,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<void> showCollabAlertNotification({
    required String title,
    required String message,
    bool needsRePair = false,
  }) async {
    try {
      await _ch.invokeMethod('showCollabAlertNotification', {
        'title': title,
        'message': message,
        'needsRePair': needsRePair,
      });
    } catch (_) {}
  }

  static Future<void> clearCollabAlertNotification() async {
    try {
      await _ch.invokeMethod('clearCollabAlertNotification');
    } catch (_) {}
  }

  static Future<CertStatus> getCertStatus() async {
    final res = await _ch.invokeMethod<Map>('getCertStatus');
    return CertStatus.fromMap(res ?? const {});
  }

  static Future<Map<String, dynamic>> certModuleAction({
    required String action,
    List<String> deleteNames = const [],
    bool forceReinstall = false,
  }) async {
    final res = await _ch.invokeMethod<Map>('certModuleAction', {
      'action': action,
      'deleteNames': deleteNames,
      'forceReinstall': forceReinstall,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> deleteStaleCerts(
    List<String> fileNames, {
    bool force = false,
  }) async {
    final res = await _ch.invokeMethod<Map>('deleteStaleCerts', {
      'fileNames': fileNames,
      'force': force,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> rebootDevice() async {
    final res = await _ch.invokeMethod<Map>('rebootDevice');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> installUserCert({
    String collabAddr = '',
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'installUserCert',
      {'collabAddr': collabAddr},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> installSystemCertRoot({
    String collabAddr = '',
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'installSystemCertRoot',
      {'collabAddr': collabAddr},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> requestAddTile() async {
    final res = await _ch.invokeMethod<Map>('requestAddTile');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> getOverlayStatus() async {
    final res = await _ch.invokeMethod<Map>('getOverlayStatus');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> setOverlayEnabled(bool enabled) async {
    final res = await _ch.invokeMethod<Map>(
      'setOverlayEnabled',
      {'enabled': enabled},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<void> openOverlayPermissionSettings() async {
    await _ch.invokeMethod('openOverlayPermissionSettings');
  }

  static Future<void> updateOverlayAccent(int argbColor) async {
    try {
      await _ch.invokeMethod('updateOverlayAccent', {'color': argbColor});
    } catch (_) {}
  }

  static Future<void> setAppLocale(String mode) async {
    try {
      await _ch.invokeMethod('setAppLocale', {'mode': mode});
    } catch (_) {}
  }

  static Future<String> getAppLocale() async {
    try {
      final res = await _ch.invokeMethod<String>('getAppLocale');
      return res ?? 'system';
    } catch (_) {
      return 'system';
    }
  }

  static Future<Map<String, dynamic>> exportAndShareFile({
    required String fileName,
    required String content,
    bool share = true,
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'exportAndShareFile',
      {
        'fileName': fileName,
        'content': content,
        'share': share,
      },
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> exportAndShareBinaryFile({
    required String fileName,
    required String base64Content,
    String mimeType = 'application/octet-stream',
    bool share = true,
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'exportAndShareFile',
      {
        'fileName': fileName,
        'base64': base64Content,
        'mimeType': mimeType,
        'share': share,
      },
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> pickTextFile() async {
    final res = await _ch.invokeMethod<Map>('pickTextFile');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> pickBinaryFile() async {
    final res = await _ch.invokeMethod<Map>('pickBinaryFile');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> getBatteryOptimizationStatus() async {
    try {
      final res = await _ch.invokeMethod<Map>('getBatteryOptimizationStatus');
      return Map<String, dynamic>.from(res ?? const {});
    } catch (_) {
      return const {'ignoring': true};
    }
  }

  static Future<Map<String, dynamic>> requestIgnoreBatteryOptimizations() async {
    try {
      final res = await _ch.invokeMethod<Map>('requestIgnoreBatteryOptimizations');
      return Map<String, dynamic>.from(res ?? const {});
    } catch (_) {
      return const {'ok': false};
    }
  }

  static Future<Map<String, dynamic>> setBatteryOptDismissed(
    bool dismissed,
  ) async {
    try {
      final res = await _ch.invokeMethod<Map>(
        'setBatteryOptDismissed',
        {'dismissed': dismissed},
      );
      return Map<String, dynamic>.from(res ?? const {});
    } catch (_) {
      return const {'ok': false};
    }
  }

  static Future<Map<String, dynamic>> getNotificationStatus() async {
    try {
      final res = await _ch.invokeMethod<Map>('getNotificationStatus');
      return Map<String, dynamic>.from(res ?? const {});
    } catch (_) {
      return const {'granted': true};
    }
  }

  static Future<Map<String, dynamic>> openNotificationSettings() async {
    try {
      final res = await _ch.invokeMethod<Map>('openNotificationSettings');
      return Map<String, dynamic>.from(res ?? const {});
    } catch (_) {
      return const {'ok': false};
    }
  }

  static Future<String> consumePendingRoute() async {
    try {
      final res = await _ch.invokeMethod<String>('consumePendingRoute');
      return res ?? '';
    } catch (_) {
      return '';
    }
  }

  static Future<Map<String, dynamic>> setMcpLan({
    required bool enabled,
    int port = 19002,
    bool autoEnableToken = true,
  }) async {
    final res = await _ch.invokeMethod<Map>('setMcpLan', {
      'enabled': enabled,
      'port': port,
      'autoEnableToken': autoEnableToken,
    });
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<AppMetadata> getAppInfo() async {
    final res = await _ch.invokeMethod<Map>('getAppInfo');
    return AppMetadata.fromMap(res ?? const {});
  }

  static Future<Map<String, String>> getStoragePaths() async {
    try {
      final res = await _ch.invokeMethod<Map>('getStoragePaths');
      return {
        'internalDir': (res?['internalDir'] as String?) ?? '',
        'externalDir': (res?['externalDir'] as String?) ?? '',
      };
    } catch (_) {
      return const {'internalDir': '', 'externalDir': ''};
    }
  }

  static Future<bool> hasAllFilesAccess() async {
    try {
      final res = await _ch.invokeMethod<Map>('hasAllFilesAccess');
      return res?['granted'] == true;
    } catch (_) {
      // 非 Android 原生环境（如 Widget 测试）不误报权限失效。
      return true;
    }
  }

  static Future<({bool granted, bool cancelled, String error})>
      requestAllFilesAccess() async {
    try {
      final res = await _ch.invokeMethod<Map>('requestAllFilesAccess');
      return (
        granted: res?['granted'] == true,
        cancelled: res?['cancelled'] == true,
        error: (res?['error'] as String?) ?? '',
      );
    } catch (e) {
      return (granted: false, cancelled: false, error: '$e');
    }
  }

  static Future<
      ({
        bool ok,
        bool cancelled,
        String pickedPath,
        String resolvedPath,
        bool appendedQing,
        String error,
      })> pickStorageFolder() async {
    try {
      final res = await _ch.invokeMethod<Map>('pickStorageFolder');
      return (
        ok: res?['ok'] == true,
        cancelled: res?['cancelled'] == true,
        pickedPath: (res?['pickedPath'] as String?) ?? '',
        resolvedPath: (res?['resolvedPath'] as String?) ?? '',
        appendedQing: res?['appendedQing'] == true,
        error: (res?['error'] as String?) ?? '',
      );
    } catch (e) {
      return (
        ok: false,
        cancelled: false,
        pickedPath: '',
        resolvedPath: '',
        appendedQing: false,
        error: '$e',
      );
    }
  }

  static Future<Map<String, dynamic>> readNoticeAsset(String fileName) async {
    final res = await _ch.invokeMethod<Map>(
      'readNoticeAsset',
      {'fileName': fileName},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> openExternalUrl(String url) async {
    final res = await _ch.invokeMethod<Map>('openExternalUrl', {'url': url});
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> getUpdateConfig() async {
    final res = await _ch.invokeMethod<Map>('getUpdateConfig');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> setUpdateConfig({
    required String source,
    String customMirror = '',
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'setUpdateConfig',
      {'source': source, 'customMirror': customMirror},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> checkLatestRelease({
    String currentVersion = 'dev',
    String? source,
    String? customMirror,
  }) async {
    final args = <String, dynamic>{'currentVersion': currentVersion};
    if (source != null) args['source'] = source;
    if (customMirror != null) args['customMirror'] = customMirror;
    final res = await _ch.invokeMethod<Map>('checkLatestRelease', args);
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> startUpdateDownload({
    required String fileName,
    required String githubUrl,
    List<String> cnUrls = const [],
    List<String> mirrors = const [],
    String sha256 = '',
    String checksumUrl = '',
    int size = 0,
    String source = 'auto',
    String customMirror = '',
  }) async {
    final res = await _ch.invokeMethod<Map>(
      'startUpdateDownload',
      {
        'fileName': fileName,
        'githubUrl': githubUrl,
        'cnUrls': cnUrls,
        'mirrors': mirrors,
        'sha256': sha256,
        'checksumUrl': checksumUrl,
        'size': size,
        'source': source,
        'customMirror': customMirror,
      },
    );
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> getUpdateDownloadStatus() async {
    final res = await _ch.invokeMethod<Map>('getUpdateDownloadStatus');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> cancelUpdateDownload() async {
    final res = await _ch.invokeMethod<Map>('cancelUpdateDownload');
    return Map<String, dynamic>.from(res ?? const {});
  }

  static Future<Map<String, dynamic>> installUpdateApk(String filePath) async {
    final res = await _ch.invokeMethod<Map>(
      'installUpdateApk',
      {'filePath': filePath},
    );
    return Map<String, dynamic>.from(res ?? const {});
  }
}
