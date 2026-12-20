import 'dart:convert';
import 'dart:io';
import 'kernel_api.dart';
import '../state/locale_controller.dart';

// ===========================================================================
// 1. 自动高亮规则模型 (/api/autohighlight)
// ===========================================================================

class AutoHighlightRule {
  List<String> method;
  List<String> status;
  List<String> type;
  List<String> interceptor;

  AutoHighlightRule({
    List<String>? method,
    List<String>? status,
    List<String>? type,
    List<String>? interceptor,
  })  : method = method ?? [],
        status = status ?? [],
        type = type ?? [],
        interceptor = interceptor ?? [];

  bool get isEmpty =>
      method.isEmpty && status.isEmpty && type.isEmpty && interceptor.isEmpty;

  factory AutoHighlightRule.fromJson(Map<String, dynamic> j) =>
      AutoHighlightRule(
        method: ((j['method'] as List?) ?? const []).map((e) => '$e').toList(),
        status: ((j['status'] as List?) ?? const []).map((e) => '$e').toList(),
        type: ((j['type'] as List?) ?? const []).map((e) => '$e').toList(),
        interceptor: ((j['interceptor'] as List?) ?? const [])
            .map((e) => '$e')
            .toList(),
      );

  Map<String, dynamic> toJson() => {
        if (method.isNotEmpty) 'method': method,
        if (status.isNotEmpty) 'status': status,
        if (type.isNotEmpty) 'type': type,
        if (interceptor.isNotEmpty) 'interceptor': interceptor,
      };
}

class AutoHighlightConfigData {
  bool enabled;
  Map<String, AutoHighlightRule> colors;

  AutoHighlightConfigData({
    this.enabled = false,
    Map<String, AutoHighlightRule>? colors,
  }) : colors = colors ?? {};

  static const colorOrder = [
    'red',
    'yellow',
    'green',
    'blue',
    'teal',
    'strike',
  ];

  factory AutoHighlightConfigData.fromJson(Map<String, dynamic> j) {
    final src = j['config'] is Map
        ? Map<String, dynamic>.from(j['config'] as Map)
        : j;
    final map = <String, AutoHighlightRule>{};
    final raw = src['colors'];
    if (raw is Map) {
      for (final e in raw.entries) {
        if (e.value is Map) {
          map[e.key.toString()] = AutoHighlightRule.fromJson(
            Map<String, dynamic>.from(e.value as Map),
          );
        }
      }
    }
    return AutoHighlightConfigData(
      enabled: src['enabled'] == true,
      colors: map,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'colors': {
          for (final e in colors.entries)
            if (!e.value.isEmpty) e.key: e.value.toJson(),
        },
      };
}

// ===========================================================================
// 2. SSL 代理策略与 Pinning 自动绕过 (/api/sslproxying*)
// ===========================================================================

class SSLProxyingProfile {
  String id;
  String name;
  List<String> rules;
  String mode; // include | exclude
  bool silent;
  bool internal;

  SSLProxyingProfile({
    required this.id,
    required this.name,
    List<String>? rules,
    this.mode = 'exclude',
    this.silent = false,
    this.internal = false,
  }) : rules = rules ?? [];

  factory SSLProxyingProfile.fromJson(Map<String, dynamic> j) =>
      SSLProxyingProfile(
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        rules: ((j['rules'] as List?) ?? const []).map((e) => '$e').toList(),
        mode: (j['mode'] ?? 'exclude').toString(),
        silent: j['silent'] == true,
        internal: j['internal'] == true,
      );

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'rules': rules,
        'mode': mode,
        'silent': silent,
        if (internal) 'internal': internal,
      };
}

class SSLProxyingConfigData {
  List<SSLProxyingProfile> profiles;
  int index;
  bool isEnabled;
  bool autoBypassOnFail;
  bool autoBypassSilentPin;
  bool autoBypassPromoteParent;

  SSLProxyingConfigData({
    List<SSLProxyingProfile>? profiles,
    this.index = 0,
    this.isEnabled = true,
    this.autoBypassOnFail = false,
    this.autoBypassSilentPin = false,
    this.autoBypassPromoteParent = false,
  }) : profiles = profiles ?? [];

  factory SSLProxyingConfigData.fromJson(Map<String, dynamic> j) =>
      SSLProxyingConfigData(
        profiles: ((j['profiles'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => SSLProxyingProfile.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        index: (j['index'] as num?)?.toInt() ?? 0,
        isEnabled: j['isEnabled'] != false,
        autoBypassOnFail: j['autoBypassOnFail'] == true,
        autoBypassSilentPin: j['autoBypassSilentPin'] == true,
        autoBypassPromoteParent: j['autoBypassPromoteParent'] == true,
      );

  Map<String, dynamic> toJson() => {
        'profiles': profiles.map((e) => e.toJson()).toList(),
        'index': index,
        'isEnabled': isEnabled,
        'autoBypassOnFail': autoBypassOnFail,
        'autoBypassSilentPin': autoBypassSilentPin,
        'autoBypassPromoteParent': autoBypassPromoteParent,
      };
}

class SSLAutoBypassEntry {
  final String deviceId;
  final String deviceName;
  final String clientIp;
  final String host;
  final String reason;
  final String triggerKind;
  final int firstAt;
  final int lastAt;
  final int expiresAt;
  final int hitCount;
  final int bypassCount;

  const SSLAutoBypassEntry({
    this.deviceId = '',
    this.deviceName = '',
    this.clientIp = '',
    required this.host,
    this.reason = '',
    this.triggerKind = '',
    this.firstAt = 0,
    this.lastAt = 0,
    this.expiresAt = 0,
    this.hitCount = 0,
    this.bypassCount = 0,
  });

  factory SSLAutoBypassEntry.fromJson(Map<String, dynamic> j) =>
      SSLAutoBypassEntry(
        deviceId: (j['deviceId'] ?? '').toString(),
        deviceName: (j['deviceName'] ?? '').toString(),
        clientIp: (j['clientIp'] ?? '').toString(),
        host: (j['host'] ?? '').toString(),
        reason: (j['reason'] ?? '').toString(),
        triggerKind: (j['triggerKind'] ?? '').toString(),
        firstAt: (j['firstAt'] as num?)?.toInt() ?? 0,
        lastAt: (j['lastAt'] as num?)?.toInt() ?? 0,
        expiresAt: (j['expiresAt'] as num?)?.toInt() ?? 0,
        hitCount: (j['hitCount'] as num?)?.toInt() ?? 0,
        bypassCount: (j['bypassCount'] as num?)?.toInt() ?? 0,
      );
}

// ===========================================================================
// 3. Sticky / 上游代理 / 存储统计 / 保存筛选
// ===========================================================================

class StickyStatusData {
  final bool cookie;
  final bool auth;
  final String hosts;
  final int cookiesCount;
  final int authsCount;

  const StickyStatusData({
    this.cookie = false,
    this.auth = false,
    this.hosts = '',
    this.cookiesCount = 0,
    this.authsCount = 0,
  });

  factory StickyStatusData.fromJson(Map<String, dynamic> j) =>
      StickyStatusData(
        cookie: j['cookie'] == true,
        auth: j['auth'] == true,
        hosts: (j['hosts'] ?? '').toString(),
        cookiesCount: (j['cookies'] as num?)?.toInt() ?? 0,
        authsCount: (j['auths'] as num?)?.toInt() ?? 0,
      );
}

class UpstreamProxyPreset {
  String id;
  String name;
  String url;
  String mode; // allow | bypass
  String rules;

  UpstreamProxyPreset({
    required this.id,
    required this.name,
    required this.url,
    this.mode = 'allow',
    this.rules = '',
  });

  static String normalizeMode(dynamic raw) {
    final m = (raw ?? '').toString().trim().toLowerCase();
    if (m == 'bypass') return 'bypass';
    return 'allow';
  }

  factory UpstreamProxyPreset.fromJson(Map<String, dynamic> j) =>
      UpstreamProxyPreset(
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        url: (j['url'] ?? '').toString(),
        mode: normalizeMode(j['mode']),
        rules: (j['rules'] ?? '').toString(),
      );

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'url': url,
        'mode': normalizeMode(mode),
        if (rules.isNotEmpty) 'rules': rules,
      };
}

class UpstreamStatusData {
  final bool enabled;
  final String url;
  final String mode;
  final String rules;
  final String activeId;
  final bool fallbackDirect;
  final bool bypassLocal;
  final String state; // disabled | ok | degraded | failed
  final String lastError;
  final List<UpstreamProxyPreset> presets;

  bool get healthy => state == 'ok' || state == 'disabled';

  const UpstreamStatusData({
    this.enabled = false,
    this.url = '',
    this.mode = 'allow',
    this.rules = '',
    this.activeId = '',
    this.fallbackDirect = false,
    this.bypassLocal = true,
    this.state = 'disabled',
    this.lastError = '',
    this.presets = const [],
  });

  factory UpstreamStatusData.fromJson(Map<String, dynamic> j) {
    final rawState = (j['state'] ?? '').toString().trim().toLowerCase();
    final state = rawState.isNotEmpty
        ? rawState
        : (j['healthy'] == false ? 'degraded' : (j['enabled'] == true ? 'ok' : 'disabled'));
    return UpstreamStatusData(
      enabled: j['enabled'] == true,
      url: (j['url'] ?? '').toString(),
      mode: UpstreamProxyPreset.normalizeMode(j['mode']),
      rules: (j['rules'] ?? '').toString(),
      activeId: (j['activeId'] ?? '').toString(),
      fallbackDirect: j['fallbackDirect'] == true,
      bypassLocal: j['bypassLocal'] != false,
      state: state,
      lastError: (j['lastError'] ?? '').toString(),
      presets: ((j['presets'] as List?) ?? const [])
          .whereType<Map>()
          .map((e) => UpstreamProxyPreset.fromJson(Map<String, dynamic>.from(e)))
          .toList(),
    );
  }
}

class StorageStatsData {
  final String root;
  final int bodiesFiles;
  final int bodiesBytes;
  final int historyFiles;
  final int historyBytes;
  final int totalBytes;

  const StorageStatsData({
    this.root = '',
    this.bodiesFiles = 0,
    this.bodiesBytes = 0,
    this.historyFiles = 0,
    this.historyBytes = 0,
    this.totalBytes = 0,
  });

  factory StorageStatsData.fromJson(Map<String, dynamic> j) {
    final b = (j['bodies'] as Map?) ?? const {};
    final h = (j['history'] as Map?) ?? const {};
    return StorageStatsData(
      root: (j['root'] ?? '').toString(),
      bodiesFiles: (b['files'] as num?)?.toInt() ?? 0,
      bodiesBytes: (b['bytes'] as num?)?.toInt() ?? 0,
      historyFiles: (h['files'] as num?)?.toInt() ?? 0,
      historyBytes: (h['bytes'] as num?)?.toInt() ?? 0,
      totalBytes: (j['totalBytes'] as num?)?.toInt() ?? 0,
    );
  }
}

class SavedFilterPreset {
  final String name;
  final String expression;
  final Map<String, dynamic> raw;

  const SavedFilterPreset({
    required this.name,
    this.expression = '',
    this.raw = const {},
  });

  factory SavedFilterPreset.fromJson(Map<String, dynamic> j) {
    var expr = '';
    final opts = j['options'];
    if (opts is Map && opts['options'] is List) {
      final list = opts['options'] as List;
      final parts = <String>[];
      for (final item in list) {
        if (item is Map && item['payload'] is Map) {
          final kw = (item['payload']['keyword'] ?? '').toString().trim();
          if (kw.isNotEmpty) parts.add(kw);
        }
      }
      expr = parts.join(' ');
    }
    return SavedFilterPreset(
      name: (j['name'] ?? LocaleController.currentL10n.filterUnnamed).toString(),
      expression: expr,
      raw: j,
    );
  }

  Map<String, dynamic> toJson() {
    if (raw.isNotEmpty) return raw;
    return {
      'name': name,
      'options': {
        'logic': 0,
        'options': [
          {
            'type': 'keyword',
            'isEnabled': true,
            'payload': {
              'keyword': expression,
              'caseSensitive': false,
              'deepSearch': false,
              'matchType': 'contains',
            },
          },
        ],
      },
    };
  }
}

// ===========================================================================
// 4. 断点已处置记录 & 历史统计
// ===========================================================================

class BreakpointResolutionItem {
  final String id;
  final String action; // resume | abort | timeout
  final int atMs;
  final String flowId;
  final String ruleName;

  const BreakpointResolutionItem({
    required this.id,
    required this.action,
    this.atMs = 0,
    this.flowId = '',
    this.ruleName = '',
  });

  factory BreakpointResolutionItem.fromJson(Map<String, dynamic> j) =>
      BreakpointResolutionItem(
        id: (j['id'] ?? '').toString(),
        action: (j['action'] ?? '').toString(),
        atMs: (j['atMs'] as num?)?.toInt() ?? 0,
        flowId: (j['flowId'] ?? '').toString(),
        ruleName: (j['ruleName'] ?? '').toString(),
      );
}

class HistoryOverviewData {
  final List<HistoryBatchItem> batches;
  final int totalBytes;
  final int totalBatches;
  final int totalFlows;
  final int retentionDays;
  final String dir;

  const HistoryOverviewData({
    this.batches = const [],
    this.totalBytes = 0,
    this.totalBatches = 0,
    this.totalFlows = 0,
    this.retentionDays = 3,
    this.dir = '',
  });
}

class HistoryBatchPageData {
  final List<FlowItem> flows;
  final int total;
  final bool hasMore;

  const HistoryBatchPageData({
    this.flows = const [],
    this.total = 0,
    this.hasMore = false,
  });
}

// ===========================================================================
// 5. KernelApi 扩展方法
// ===========================================================================

extension KernelApiDesktopExt on KernelApi {
  // ---- WebSocket 主动控制 ----

  Future<(bool ok, String error, int seq)> sendFlowWS(
    String flowId, {
    required String dir, // up | down
    required String kind, // text | binary
    String text = '',
    String b64 = '',
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/flow/${Uri.encodeComponent(flowId)}/ws/send',
        jsonBody: {
          'dir': dir,
          'kind': kind,
          if (kind == 'text') 'text': text,
          if (kind == 'binary') 'b64': b64,
        },
      );
      if (code != 200) {
        return (false, _errOf(body, code), 0);
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['ok'] == true, '', (m['seq'] as num?)?.toInt() ?? 0);
    } catch (e) {
      return (false, '$e', 0);
    }
  }

  Future<Map<String, dynamic>?> fetchFlowWSHold(String flowId) async {
    try {
      final (code, body) = await sendRaw(
        'GET',
        '/api/flow/${Uri.encodeComponent(flowId)}/ws/hold',
      );
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  Future<(bool ok, String error)> saveFlowWSHold(
    String flowId, {
    required bool on,
    required bool up,
    required bool down,
    String pattern = '',
    int timeoutMs = 30000,
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/flow/${Uri.encodeComponent(flowId)}/ws/hold',
        jsonBody: {
          'on': on,
          'up': up,
          'down': down,
          'pattern': pattern,
          'timeoutMs': timeoutMs,
        },
      );
      if (code != 200) return (false, _errOf(body, code));
      return (true, '');
    } catch (e) {
      return (false, '$e');
    }
  }

  Future<(bool ok, bool gone, String error)> actFlowWSHold(
    String flowId, {
    required int holdId,
    required String action, // allow | drop | modify
    String text = '',
    String b64 = '',
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/flow/${Uri.encodeComponent(flowId)}/ws/act',
        jsonBody: {
          'id': holdId,
          'action': action,
          if (action == 'modify' && text.isNotEmpty) 'text': text,
          if (action == 'modify' && b64.isNotEmpty) 'b64': b64,
        },
      );
      if (code != 200) return (false, false, _errOf(body, code));
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['ok'] == true, m['gone'] == true, '');
    } catch (e) {
      return (false, false, '$e');
    }
  }

  // ---- DNS / TCP / CBOR / Protobuf ----

  Future<Map<String, dynamic>?> fetchFlowDNS(
    String flowId, {
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}/dns'
          : '/api/flow/${Uri.encodeComponent(flowId)}/dns';
      final (code, body) = await sendRaw('GET', path);
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>?> fetchFlowTCP(
    String flowId, {
    int after = 0,
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}/tcp?after=$after'
          : '/api/flow/${Uri.encodeComponent(flowId)}/tcp?after=$after';
      final (code, body) = await sendRaw('GET', path);
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>?> fetchFlowCBOR(
    String flowId, {
    String side = 'resp',
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}/cbor?side=$side'
          : '/api/flow/${Uri.encodeComponent(flowId)}/cbor?side=$side';
      final (code, body) = await sendRaw('GET', path);
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>?> fetchProtoConfig() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/proto/config');
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  Future<(bool ok, String error)> saveProtoConfig(
    Map<String, dynamic> cfg,
  ) async {
    try {
      final (code, body) = await sendRaw('POST', '/api/proto/config', jsonBody: cfg);
      if (code != 200) return (false, _errOf(body, code));
      return (true, '');
    } catch (e) {
      return (false, '$e');
    }
  }

  Future<Map<String, dynamic>?> decodeProto({
    required String flowId,
    String batchId = '',
    String side = 'resp',
    String message = '',
    String rawB64 = '',
    String contentType = '',
    String host = '',
    String path = '',
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/proto/decode',
        jsonBody: {
          'flowId': flowId,
          if (batchId.isNotEmpty) 'batchId': batchId,
          'side': side,
          if (message.isNotEmpty) 'message': message,
          if (rawB64.isNotEmpty) 'rawB64': rawB64,
          if (contentType.isNotEmpty) 'contentType': contentType,
          if (host.isNotEmpty) 'host': host,
          if (path.isNotEmpty) 'path': path,
        },
      );
      if (code != 200) return null;
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  // ---- 保存筛选条件 (/api/listui) ----

  Future<List<SavedFilterPreset>> fetchSavedFilters() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/listui');
      if (code != 200) return const [];
      final m = jsonDecode(body) as Map<String, dynamic>;
      return ((m['filters'] as List?) ?? const [])
          .whereType<Map>()
          .map((e) => SavedFilterPreset.fromJson(Map<String, dynamic>.from(e)))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<bool> saveSavedFilters(List<SavedFilterPreset> filters) async {
    try {
      final (code, _) = await sendRaw(
        'PUT',
        '/api/listui',
        jsonBody: {
          'filters': filters.map((e) => e.toJson()).toList(),
        },
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  // ---- 自动高亮 (/api/autohighlight) ----

  Future<AutoHighlightConfigData?> fetchAutoHighlightOrNull() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/autohighlight');
      if (code != 200) return null;
      return AutoHighlightConfigData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<String?> saveAutoHighlight(AutoHighlightConfigData cfg) async {
    try {
      final (code, body) = await sendRaw(
        'PUT',
        '/api/autohighlight',
        jsonBody: {'config': cfg.toJson()},
      );
      if (code != 200) return _errOf(body, code);
      return null;
    } catch (e) {
      return '$e';
    }
  }

  // ---- SSL 代理策略与 Pinning 自动绕过 ----

  Future<SSLProxyingConfigData?> fetchSSLProxyingOrNull() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/sslproxying');
      if (code != 200) return null;
      return SSLProxyingConfigData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<String?> saveSSLProxying(SSLProxyingConfigData cfg) async {
    try {
      final (code, body) = await sendRaw(
        'PUT',
        '/api/sslproxying',
        jsonBody: cfg.toJson(),
      );
      if (code != 200) return _errOf(body, code);
      return null;
    } catch (e) {
      return '$e';
    }
  }

  Future<List<SSLAutoBypassEntry>> fetchSSLAutoBypass() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/sslproxying/autobypass');
      if (code != 200) return const [];
      final m = jsonDecode(body) as Map<String, dynamic>;
      return ((m['items'] as List?) ?? const [])
          .whereType<Map>()
          .map((e) => SSLAutoBypassEntry.fromJson(Map<String, dynamic>.from(e)))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<bool> removeSSLAutoBypass(String host, {String deviceId = ''}) async {
    try {
      final qs = {
        'host': host,
        if (deviceId.isNotEmpty) 'deviceId': deviceId,
      };
      final uri = Uri(path: '/api/sslproxying/autobypass', queryParameters: qs);
      final (code, _) = await sendRaw('DELETE', uri.toString());
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> clearSSLAutoBypass() async {
    try {
      final (code, _) =
          await sendRaw('DELETE', '/api/sslproxying/autobypass?all=1');
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<String?> promoteSSLAutoBypass(String host, {String deviceId = ''}) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/sslproxying/autobypass',
        jsonBody: {
          'action': 'promote',
          'host': host,
          if (deviceId.isNotEmpty) 'deviceId': deviceId,
        },
      );
      if (code != 200) return _errOf(body, code);
      return null;
    } catch (e) {
      return '$e';
    }
  }

  // ---- Sticky / 上游代理 / 存储统计 / 证书 ----

  Future<StickyStatusData?> fetchStickyStatus() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/sticky');
      if (code != 200) return null;
      return StickyStatusData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<bool> clearStickyMemory() async {
    try {
      final (code, _) = await sendRaw('DELETE', '/api/sticky');
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<UpstreamStatusData?> fetchUpstreamStatus() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/upstream/status');
      if (code != 200) return null;
      return UpstreamStatusData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>> testUpstreamProxy(String url) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/upstream/test',
        jsonBody: {'url': url},
      );
      if (code != 200) return {'ok': false, 'error': _errOf(body, code)};
      return jsonDecode(body) as Map<String, dynamic>;
    } catch (e) {
      return {'ok': false, 'error': '$e'};
    }
  }

  Future<bool> retryUpstreamProxy() async {
    try {
      final (code, _) = await sendRaw('POST', '/api/upstream/retry');
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<StorageStatsData?> fetchStorageStats() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/storage/stats');
      if (code != 200) return null;
      return StorageStatsData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  /// 读取本地 Go 内核 `/api/health` 元信息（用于「关于」页展示 Go 运行时版本等）。
  Future<KernelHealthMeta?> fetchHealthMeta() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/health');
      if (code != 200) return null;
      return KernelHealthMeta.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<(bool ok, String error)> regenerateRootCA() async {
    try {
      final (code, body) = await sendRaw('POST', '/api/cert/regenerate');
      if (code != 200) return (false, _errOf(body, code));
      return (true, '');
    } catch (e) {
      return (false, '$e');
    }
  }

  Future<String?> downloadCertP12Base64() async {
    final client = HttpClient()
      ..connectionTimeout = const Duration(seconds: 5)
      ..findProxy = (_) => 'DIRECT';
    try {
      final req = await client.getUrl(Uri.parse('$baseUrl/api/cert/p12'));
      req.headers.set(
        HttpHeaders.acceptLanguageHeader,
        LocaleController.effectiveLocaleCode,
      );
      final resp = await req.close();
      if (resp.statusCode != 200) return null;
      final bytes = await resp.fold<List<int>>([], (a, b) => a..addAll(b));
      return base64Encode(bytes);
    } catch (_) {
      return null;
    } finally {
      client.close();
    }
  }

  // ---- 断点已处置记录 & 草稿同步 ----

  Future<(List<PendingBreakpointItem> pending, List<BreakpointResolutionItem> resolved)>
      fetchPendingWithResolved() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/breakpoints/pending');
      if (code != 200) return (const <PendingBreakpointItem>[], const <BreakpointResolutionItem>[]);
      final m = jsonDecode(body) as Map<String, dynamic>;
      final pend = ((m['pending'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(PendingBreakpointItem.fromJson)
          .toList();
      final res = (((m['resolutions'] ?? m['resolved']) as List?) ?? const [])
          .whereType<Map>()
          .map((e) => BreakpointResolutionItem.fromJson(Map<String, dynamic>.from(e)))
          .toList();
      return (pend, res);
    } catch (_) {
      return (const <PendingBreakpointItem>[], const <BreakpointResolutionItem>[]);
    }
  }

  Future<String> syncBreakpointDraft(
    String id,
    Map<String, dynamic> payload,
  ) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/breakpoints/draft-sync?id=${Uri.encodeComponent(id)}',
        jsonBody: {...payload, 'draftOnly': true},
      );
      if (code != 200) return 'err';
      try {
        final m = jsonDecode(body) as Map<String, dynamic>;
        if (m['status'] == 'gone') return 'gone';
      } catch (_) {}
      return 'ok';
    } catch (_) {
      return 'err';
    }
  }

  // ---- 历史记录深度管理 ----

  Future<HistoryOverviewData> fetchHistoryOverview() async {
    final (code, body) = await sendRaw('GET', '/api/history/batches');
    if (code != 200) return const HistoryOverviewData();
    final m = jsonDecode(body) as Map<String, dynamic>;
    final raw = (m['batches'] as List?) ?? const [];
    final batches = raw
        .whereType<Map<String, dynamic>>()
        .map(HistoryBatchItem.fromJson)
        .toList();
    final stats = (m['stats'] as Map?) ?? const {};
    final cfg = (m['config'] as Map?) ?? const {};
    return HistoryOverviewData(
      batches: batches,
      totalBytes: (stats['bytes'] as num?)?.toInt() ?? 0,
      totalBatches: (stats['batches'] as num?)?.toInt() ?? batches.length,
      totalFlows: (stats['flows'] as num?)?.toInt() ??
          batches.fold<int>(0, (sum, b) => sum + b.count),
      retentionDays: (cfg['retentionDays'] as num?)?.toInt() ?? 3,
      dir: (cfg['dir'] ?? '').toString(),
    );
  }

  Future<HistoryBatchPageData?> fetchHistoryBatchPage(
    String batchId, {
    int offset = 0,
    int limit = 250,
    bool desc = true,
  }) async {
    try {
      final uri = Uri(
        path: '/api/history/batch/${Uri.encodeComponent(batchId)}',
        queryParameters: {
          'lite': '1',
          'offset': '$offset',
          'limit': '$limit',
          'order': desc ? 'desc' : 'asc',
        },
      );
      final (code, body) = await sendRaw('GET', uri.toString());
      if (code != 200) return null;
      final m = jsonDecode(body) as Map<String, dynamic>;
      final rawFlows = (m['flows'] as List?) ?? const [];
      final flows = rawFlows
          .whereType<Map<String, dynamic>>()
          .map(FlowItem.fromJson)
          .toList();
      final total = (m['total'] as num?)?.toInt() ?? flows.length;
      return HistoryBatchPageData(
        flows: flows,
        total: total,
        hasMore: offset + flows.length < total,
      );
    } catch (_) {
      return null;
    }
  }

  Future<FlowSearchResult> searchHistoryBatch(
    String batchId, {
    required String q,
    List<String> fields = const [],
    String op = 'contains',
    bool caseSensitive = false,
    bool deep = true,
    bool negate = false,
    int maxChunks = 20,
  }) async {
    try {
      final allIds = <String>[];
      var totalScanned = 0;
      var cursor = '';
      var truncated = false;
      var total = 0;

      for (var i = 0; i < maxChunks; i++) {
        final uri = Uri(
          path: '/api/history/batch/${Uri.encodeComponent(batchId)}/search',
          queryParameters: {
            'q': q,
            if (fields.isNotEmpty) 'fields': fields.join(','),
            if (op.isNotEmpty && op != 'contains') 'op': op,
            if (caseSensitive) 'cs': '1',
            if (deep) 'deep': '1',
            if (negate) 'negate': '1',
            if (cursor.isNotEmpty) 'cursor': cursor,
            'chunk': '2000',
          },
        );
        final (code, body) = await sendRaw('GET', uri.toString());
        if (code != 200) return FlowSearchResult(error: _errOf(body, code));
        final m = jsonDecode(body) as Map<String, dynamic>;
        final chunkIds =
            ((m['ids'] as List?) ?? const []).map((e) => '$e').toList();
        allIds.addAll(chunkIds);
        totalScanned += (m['scanned'] as num?)?.toInt() ?? 0;
        total = (m['total'] as num?)?.toInt() ?? allIds.length;
        if (m['truncated'] == true) truncated = true;
        final done = m['done'] != false;
        final nextCursor = (m['nextCursor'] ?? '').toString();
        if (done || nextCursor.isEmpty) {
          break;
        }
        cursor = nextCursor;
        if (i == maxChunks - 1) {
          truncated = true;
        }
      }
      return FlowSearchResult(
        ids: allIds,
        total: total,
        scanned: totalScanned,
        truncated: truncated,
      );
    } catch (e) {
      return FlowSearchResult(error: '$e');
    }
  }

  Future<({bool ok, int removed, String error})> updateHistoryRetentionDays(
    int days,
  ) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/history/config',
        jsonBody: {'retentionDays': days < 0 ? 0 : days},
      );
      if (code != 200) {
        return (ok: false, removed: 0, error: _errOf(body, code));
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (
        ok: true,
        removed: (m['removed'] as num?)?.toInt() ?? 0,
        error: '',
      );
    } catch (e) {
      return (ok: false, removed: 0, error: '$e');
    }
  }

  Future<bool> saveHistoryRetentionDays(int days) async =>
      (await updateHistoryRetentionDays(days)).ok;

  Future<
      ({
        bool ok,
        String error,
        String effectiveStoragePath,
        bool removedOld,
        String removeOldWarn,
      })> saveStoragePath(
    String storagePath, {
    bool removeOldStorage = false,
    bool skipMigration = false,
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/proxy/config',
        jsonBody: {
          'storagePath': storagePath.trim(),
          if (removeOldStorage && !skipMigration) 'removeOldStorage': true,
          if (skipMigration) 'skipMigration': true,
        },
      );
      if (code != 200) {
        return (
          ok: false,
          error: _errOf(body, code),
          effectiveStoragePath: '',
          removedOld: false,
          removeOldWarn: '',
        );
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (
        ok: true,
        error: '',
        effectiveStoragePath: (m['effectiveStoragePath'] ?? '').toString(),
        removedOld: m['removedOldStorage'] == true,
        removeOldWarn: (m['removeOldWarn'] ?? '').toString(),
      );
    } catch (e) {
      return (
        ok: false,
        error: '$e',
        effectiveStoragePath: '',
        removedOld: false,
        removeOldWarn: '',
      );
    }
  }

  Future<int?> purgeExpiredHistory() async {
    try {
      final (code, body) = await sendRaw('POST', '/api/history/purge');
      if (code != 200) return null;
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['removed'] as num?)?.toInt() ??
          (m['batches'] as num?)?.toInt() ??
          0;
    } catch (_) {
      return null;
    }
  }

  Future<({bool ok, int removed, String error})> clearAllHistoryDetailed({
    bool keepStar = true,
  }) async {
    try {
      final path =
          keepStar ? '/api/history/clear?keepStar=1' : '/api/history/clear';
      final (code, body) = await sendRaw('DELETE', path);
      if (code != 200) {
        return (ok: false, removed: 0, error: _errOf(body, code));
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (
        ok: true,
        removed: (m['removed'] as num?)?.toInt() ?? 0,
        error: '',
      );
    } catch (e) {
      return (ok: false, removed: 0, error: '$e');
    }
  }

  Future<bool> clearAllHistory({bool keepStar = true}) async =>
      (await clearAllHistoryDetailed(keepStar: keepStar)).ok;

  Future<bool> deleteHistoryFlow(String batchId, String flowId) async {
    try {
      final (code, _) = await sendRaw(
        'DELETE',
        '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}',
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> updateHistoryFlowMeta(
    String batchId,
    String flowId, {
    String? highlight,
    String? remark,
  }) async {
    try {
      final (code, _) = await sendRaw(
        'POST',
        '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}/meta',
        jsonBody: {
          'highlight': ?highlight,
          'remark': ?remark,
        },
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  // ---- REST 请求引擎全套 (/api/rest/*) ----

  Future<Map<String, dynamic>> restSendSpec({
    required String reqId,
    required Map<String, dynamic> apiItem,
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/rest/send',
        jsonBody: {'reqId': reqId, 'api': apiItem},
      );
      final decoded = _tryDecodeMap(body);
      if (code != 200) {
        return {
          'ok': false,
          'error': decoded?['error'] ?? _errOf(body, code),
        };
      }
      return decoded ?? {'ok': false, 'error': LocaleController.currentL10n.commonInvalidRespFormat};
    } catch (e) {
      return {'ok': false, 'error': '$e'};
    }
  }

  Future<bool> restCancelRequest(String reqId) async {
    try {
      final (code, _) = await sendRaw(
        'POST',
        '/api/rest/cancel',
        jsonBody: {'reqId': reqId},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<List<Map<String, dynamic>>> fetchRestCollections() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/rest/collections');
      if (code != 200) return const [];
      final decoded = jsonDecode(body);
      final list = decoded is List
          ? decoded
          : (decoded is Map ? (decoded['collections'] ?? decoded['items']) : null);
      if (list is! List) return const [];
      return list
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<bool> saveRestCollections(List<Map<String, dynamic>> cols) async {
    try {
      final (code, _) = await sendRaw(
        'PUT',
        '/api/rest/collections',
        jsonBody: {'collections': cols},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<Map<String, dynamic>> importRestCollection(
    String rawContent, {
    String format = '',
    String name = '',
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/rest/collections/import',
        jsonBody: {
          if (format.isNotEmpty) 'format': format,
          'content': rawContent,
          if (name.isNotEmpty) 'name': name,
        },
      );
      if (code != 200) return {'ok': false, 'error': _errOf(body, code)};
      return _tryDecodeMap(body) ?? {'ok': true};
    } catch (e) {
      return {'ok': false, 'error': '$e'};
    }
  }

  Future<String?> exportRestCollection(
    String collectionId, {
    String format = 'qing',
  }) async {
    try {
      final (code, body) = await sendRaw(
        'POST',
        '/api/rest/collections/export',
        jsonBody: {'id': collectionId, 'format': format},
      );
      if (code != 200) return null;
      final m = _tryDecodeMap(body);
      if (m != null && m['ok'] == true && m['content'] != null) {
        return m['content'].toString();
      }
      return null;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>?> fetchRestEnvironments() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/rest/environments');
      if (code != 200) return null;
      return _tryDecodeMap(body);
    } catch (_) {
      return null;
    }
  }

  Future<bool> saveRestEnvironments(Map<String, dynamic> data) async {
    try {
      final (code, _) = await sendRaw(
        'PUT',
        '/api/rest/environments',
        jsonBody: data,
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> activateRestEnvironment(String envId) async {
    try {
      final (code, _) = await sendRaw(
        'POST',
        '/api/rest/environments/activate',
        jsonBody: {'id': envId},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<List<Map<String, dynamic>>> fetchRestBuiltins() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/rest/environments/builtins');
      if (code != 200) return const [];
      final dec = jsonDecode(body);
      final list = dec is List
          ? dec
          : (dec is Map ? (dec['builtins'] ?? dec['items']) : null);
      if (list is! List) return const [];
      return list
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<List<Map<String, dynamic>>> fetchRestCookies() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/rest/cookies');
      if (code != 200) return const [];
      final dec = jsonDecode(body);
      final list = dec is List ? dec : (dec is Map ? dec['cookies'] : null);
      if (list is! List) return const [];
      return list
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<bool> saveRestCookies(List<Map<String, dynamic>> cookies) async {
    try {
      final (code, _) = await sendRaw(
        'PUT',
        '/api/rest/cookies',
        jsonBody: {'cookies': cookies},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<List<Map<String, dynamic>>> fetchRestHistory() async {
    try {
      final (code, body) = await sendRaw('GET', '/api/rest/history');
      if (code != 200) return const [];
      final dec = jsonDecode(body);
      final list = dec is List
          ? dec
          : (dec is Map ? (dec['history'] ?? dec['items']) : null);
      if (list is! List) return const [];
      return list
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<bool> clearRestHistory() async {
    try {
      final (code, _) = await sendRaw('DELETE', '/api/rest/history');
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  String _errOf(String body, int code) {
    try {
      final m = jsonDecode(body);
      if (m is Map && m['error'] != null) return m['error'].toString();
    } catch (_) {}
    final s = body.trim();
    return s.isNotEmpty ? s : 'HTTP $code';
  }

  Map<String, dynamic>? _tryDecodeMap(String body) {
    try {
      final d = jsonDecode(body);
      if (d is Map<String, dynamic>) return d;
      if (d is Map) return Map<String, dynamic>.from(d);
    } catch (_) {}
    return null;
  }

  // ===========================================================================
  // 5. MCP 服务器 / 令牌 / AI 独立功能 / 设备 / 调试会话
  // ===========================================================================

  Future<McpStatusData?> fetchMcpStatus() async {
    final (code, body) = await sendRaw('GET', '/api/mcp');
    if (code != 200) return null;
    final m = _tryDecodeMap(body);
    if (m == null) return null;
    return McpStatusData.fromJson(m);
  }

  Future<DesktopMcpInfo?> fetchDesktopMcpInfo() async {
    try {
      final (code, body) = await sendRaw('GET', '/qing/collab/mcp-info');
      if (code != 200) return null;
      final m = _tryDecodeMap(body);
      if (m == null || m['ok'] != true) return null;
      return DesktopMcpInfo.fromJson(m);
    } catch (_) {
      return null;
    }
  }

  Future<(bool, String, Map<String, dynamic>)> setMcpLan({
    required bool enabled,
    int port = 19002,
    bool autoEnableToken = true,
  }) async {
    final (code, body) = await sendRaw(
      'POST',
      '/api/mcp/lan',
      jsonBody: {
        'enabled': enabled,
        'port': port,
        'autoEnableToken': autoEnableToken,
      },
    );
    final m = _tryDecodeMap(body) ?? const <String, dynamic>{};
    if (code != 200 || m['ok'] == false) {
      return (false, _errOf(body, code), m);
    }
    return (true, '', m);
  }

  Future<(bool, List<McpTokenItem>)> fetchMcpTokens() async {
    final (code, body) = await sendRaw('GET', '/api/mcp/tokens');
    if (code != 200) return (false, const <McpTokenItem>[]);
    final m = _tryDecodeMap(body);
    if (m == null) return (false, const <McpTokenItem>[]);
    final list = ((m['tokens'] as List?) ?? const [])
        .whereType<Map>()
        .map((e) => McpTokenItem.fromJson(Map<String, dynamic>.from(e)))
        .toList();
    return (m['enabled'] == true, list);
  }

  Future<(bool, String, String)> createMcpToken(String name) async {
    final (code, body) = await sendRaw(
      'POST',
      '/api/mcp/tokens',
      jsonBody: {'name': name.trim()},
    );
    final m = _tryDecodeMap(body);
    if (code != 200 || m == null || m['token'] == null) {
      return (false, '', _errOf(body, code));
    }
    return (true, m['token'].toString(), '');
  }

  Future<bool> setMcpTokenEnabled(bool enabled) async {
    final (code, _) = await sendRaw(
      'PUT',
      '/api/mcp/tokens',
      jsonBody: {'enabled': enabled},
    );
    return code == 200;
  }

  Future<bool> deleteMcpToken(String id) async {
    final (code, _) = await sendRaw(
      'DELETE',
      '/api/mcp/tokens?id=${Uri.encodeQueryComponent(id)}',
    );
    return code == 200;
  }

  Future<String?> revealMcpToken(String id) async {
    final (code, body) = await sendRaw(
      'GET',
      '/api/mcp/tokens/reveal?id=${Uri.encodeQueryComponent(id)}',
    );
    if (code != 200) return null;
    final m = _tryDecodeMap(body);
    return m?['token']?.toString();
  }

  Future<bool> clearMcpAudit() async {
    final (code, _) = await sendRaw('DELETE', '/api/mcp/audit');
    return code == 200;
  }

  Future<McpAiIndependent?> updateMcpAiIndependent({
    bool? enabled,
    String? feature,
    bool? checked,
  }) async {
    final payload = <String, dynamic>{};
    if (enabled != null) payload['enabled'] = enabled;
    if (feature != null && checked != null) {
      payload['feature'] = feature;
      payload['checked'] = checked;
    }
    final (code, body) = await sendRaw(
      'POST',
      '/api/mcp/ai-independent',
      jsonBody: payload,
    );
    if (code != 200) return null;
    final m = _tryDecodeMap(body);
    if (m == null) return null;
    return McpAiIndependent.fromJson(m);
  }

  Future<List<McpAiRule>> fetchMcpAiRules({String feature = ''}) async {
    final q = feature.isEmpty ? '' : '?feature=${Uri.encodeQueryComponent(feature)}';
    final (code, body) = await sendRaw('GET', '/api/mcp/ai-independent/rules$q');
    if (code != 200) return const [];
    final dec = jsonDecode(body);
    if (dec is! List) return const [];
    return dec
        .whereType<Map>()
        .map((e) => McpAiRule.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<int> clearMcpAiRules({String feature = '', String id = ''}) async {
    final params = <String>[];
    if (feature.isNotEmpty) params.add('feature=${Uri.encodeQueryComponent(feature)}');
    if (id.isNotEmpty) params.add('id=${Uri.encodeQueryComponent(id)}');
    final q = params.isEmpty ? '' : '?${params.join('&')}';
    final (code, body) = await sendRaw('DELETE', '/api/mcp/ai-independent/rules$q');
    if (code != 200) return -1;
    final m = _tryDecodeMap(body);
    return (m?['cleared'] as num?)?.toInt() ?? 0;
  }

  Future<List<McpAiChange>> fetchMcpAiChanges() async {
    final (code, body) = await sendRaw('GET', '/api/mcp/ai-touched');
    if (code != 200) return const [];
    final m = _tryDecodeMap(body);
    if (m == null) return const [];
    return ((m['changes'] as List?) ?? const [])
        .whereType<Map>()
        .map((e) => McpAiChange.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<(bool, String)> revertMcpAiChange(String id) async {
    final (code, body) = await sendRaw(
      'POST',
      '/api/mcp/ai-independent/revert',
      jsonBody: {'id': id},
    );
    if (code != 200) return (false, _errOf(body, code));
    return (true, '');
  }

  Future<(bool, int, String)> fetchMcpAiProxy() async {
    final (code, body) = await sendRaw('GET', '/api/mcp/ai-proxy');
    if (code != 200) return (false, 0, '');
    final m = _tryDecodeMap(body);
    if (m == null) return (false, 0, '');
    return (
      m['enabled'] == true,
      (m['port'] as num?)?.toInt() ?? 0,
      (m['addr'] ?? '').toString(),
    );
  }

  Future<(bool, String, String)> setMcpAiProxy({
    required bool enabled,
    required int port,
  }) async {
    final (code, body) = await sendRaw(
      'POST',
      '/api/mcp/ai-proxy',
      jsonBody: {'enabled': enabled, 'port': port},
    );
    if (code != 200) return (false, '', _errOf(body, code));
    final m = _tryDecodeMap(body);
    return (true, (m?['addr'] ?? '').toString(), '');
  }

  Future<bool> endMcpAiSession(String id) async {
    final (code, _) = await sendRaw(
      'DELETE',
      '/api/mcp/ai-sessions?id=${Uri.encodeQueryComponent(id)}',
    );
    return code == 200;
  }

  Future<List<McpAiDevice>> fetchMcpDevices() async {
    final (code, body) = await sendRaw('GET', '/api/devices');
    if (code != 200) return const [];
    final dec = jsonDecode(body);
    if (dec is! List) return const [];
    return dec
        .whereType<Map>()
        .map((e) => McpAiDevice.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<List<McpAiDevice>> syncMcpDevices() async {
    final (code, body) = await sendRaw('POST', '/api/devices/sync', jsonBody: const {});
    if (code != 200) return const [];
    final m = _tryDecodeMap(body);
    return ((m?['devices'] as List?) ?? const [])
        .whereType<Map>()
        .map((e) => McpAiDevice.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<bool> updateMcpDevice(String id, {String? name, bool? pinned}) async {
    final payload = <String, dynamic>{'id': id};
    if (name != null) payload['name'] = name;
    if (pinned != null) payload['pinned'] = pinned;
    final (code, _) = await sendRaw('PUT', '/api/devices', jsonBody: payload);
    return code == 200;
  }
}

class McpLanStatus {
  final bool enabled;
  final int port;
  final String addr;
  final List<String> lanIps;
  final List<String> endpoints;
  final String error;

  const McpLanStatus({
    this.enabled = false,
    this.port = 19002,
    this.addr = '',
    this.lanIps = const [],
    this.endpoints = const [],
    this.error = '',
  });

  factory McpLanStatus.fromJson(Map<String, dynamic> j) => McpLanStatus(
        enabled: j['enabled'] == true,
        port: (j['port'] as num?)?.toInt() ?? 19002,
        addr: (j['addr'] ?? '').toString(),
        lanIps: ((j['lanIps'] as List?) ?? const []).map((e) => '$e').toList(),
        endpoints:
            ((j['endpoints'] as List?) ?? const []).map((e) => '$e').toList(),
        error: (j['error'] ?? '').toString(),
      );
}

class McpTokenItem {
  final String id;
  final String name;
  final String masked;
  final String createdAt;
  final String lastUsedAt;
  final int useCount;

  const McpTokenItem({
    required this.id,
    required this.name,
    required this.masked,
    this.createdAt = '',
    this.lastUsedAt = '',
    this.useCount = 0,
  });

  factory McpTokenItem.fromJson(Map<String, dynamic> j) => McpTokenItem(
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        masked: (j['masked'] ?? '').toString(),
        createdAt: (j['createdAt'] ?? '').toString(),
        lastUsedAt: (j['lastUsedAt'] ?? '').toString(),
        useCount: (j['useCount'] as num?)?.toInt() ?? 0,
      );
}

class McpCallRecord {
  final String at;
  final String tool;
  final String result;
  final int durationMs;
  final List<String> args;

  const McpCallRecord({
    this.at = '',
    this.tool = '',
    this.result = '',
    this.durationMs = 0,
    this.args = const [],
  });

  factory McpCallRecord.fromJson(Map<String, dynamic> j) => McpCallRecord(
        at: (j['at'] ?? '').toString(),
        tool: (j['tool'] ?? '').toString(),
        result: (j['result'] ?? '').toString(),
        durationMs: (j['durationMs'] as num?)?.toInt() ?? 0,
        args: ((j['args'] as List?) ?? const []).map((e) => '$e').toList(),
      );
}

class McpAiFeature {
  final String key;
  final String nameCn;
  final String tool;
  final bool checked;
  final int count;

  const McpAiFeature({
    required this.key,
    required this.nameCn,
    required this.tool,
    this.checked = false,
    this.count = 0,
  });

  factory McpAiFeature.fromJson(Map<String, dynamic> j) => McpAiFeature(
        key: (j['key'] ?? '').toString(),
        nameCn: (j['nameCn'] ?? '').toString(),
        tool: (j['tool'] ?? '').toString(),
        checked: j['checked'] == true,
        count: (j['count'] as num?)?.toInt() ?? 0,
      );
}

class McpAiDevice {
  final String id;
  final String name;
  final String ip;
  final String mac;
  final String vendor;
  final bool pinned;
  final int rules;

  const McpAiDevice({
    required this.id,
    this.name = '',
    this.ip = '',
    this.mac = '',
    this.vendor = '',
    this.pinned = false,
    this.rules = 0,
  });

  String get displayName =>
      name.trim().isNotEmpty ? name.trim() : (ip.isNotEmpty ? ip : id);

  factory McpAiDevice.fromJson(Map<String, dynamic> j) => McpAiDevice(
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        ip: (j['ip'] ?? '').toString(),
        mac: (j['mac'] ?? '').toString(),
        vendor: (j['vendor'] ?? '').toString(),
        pinned: j['pinned'] == true,
        rules: (j['rules'] as num?)?.toInt() ?? 0,
      );
}

class McpAiSession {
  final String id;
  final String deviceId;
  final String note;

  const McpAiSession({
    required this.id,
    this.deviceId = '',
    this.note = '',
  });

  factory McpAiSession.fromJson(Map<String, dynamic> j) => McpAiSession(
        id: (j['id'] ?? '').toString(),
        deviceId: (j['deviceId'] ?? '').toString(),
        note: (j['note'] ?? '').toString(),
      );
}

class McpAiRule {
  final String id;
  final String feature;
  final String name;
  final String ip;
  final String deviceId;

  const McpAiRule({
    required this.id,
    required this.feature,
    this.name = '',
    this.ip = '',
    this.deviceId = '',
  });

  factory McpAiRule.fromJson(Map<String, dynamic> j) => McpAiRule(
        id: (j['id'] ?? '').toString(),
        feature: (j['feature'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        ip: (j['ip'] ?? '').toString(),
        deviceId: (j['deviceId'] ?? '').toString(),
      );
}

class McpAiChange {
  final String id;
  final String feature;
  final String summary;
  final String at;

  const McpAiChange({
    required this.id,
    this.feature = '',
    this.summary = '',
    this.at = '',
  });

  factory McpAiChange.fromJson(Map<String, dynamic> j) => McpAiChange(
        id: (j['id'] ?? '').toString(),
        feature: (j['feature'] ?? '').toString(),
        summary: (j['summary'] ?? j['name'] ?? j['action'] ?? '').toString(),
        at: (j['at'] ?? '').toString(),
      );
}

class McpAiIndependent {
  final bool enabled;
  final List<McpAiFeature> features;
  final List<McpAiDevice> devices;
  final String aiProxy;
  final List<McpAiSession> sessions;
  final int changes;

  const McpAiIndependent({
    this.enabled = false,
    this.features = const [],
    this.devices = const [],
    this.aiProxy = '',
    this.sessions = const [],
    this.changes = 0,
  });

  factory McpAiIndependent.fromJson(Map<String, dynamic> j) => McpAiIndependent(
        enabled: j['enabled'] == true,
        features: ((j['features'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => McpAiFeature.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        devices: ((j['devices'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => McpAiDevice.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        aiProxy: (j['aiProxy'] ?? '').toString(),
        sessions: ((j['sessions'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => McpAiSession.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        changes: (j['changes'] as num?)?.toInt() ?? 0,
      );
}

class McpStatusData {
  final bool available;
  final String endpoint;
  final int clients;
  final bool tokenEnabled;
  final int tokenCount;
  final List<String> tools;
  final Map<String, String> toolLabels;
  final McpLanStatus lan;
  final McpAiIndependent? aiIndependent;
  final List<McpCallRecord> audit;
  final String error;

  const McpStatusData({
    this.available = false,
    this.endpoint = '',
    this.clients = 0,
    this.tokenEnabled = false,
    this.tokenCount = 0,
    this.tools = const [],
    this.toolLabels = const {},
    this.lan = const McpLanStatus(),
    this.aiIndependent,
    this.audit = const [],
    this.error = '',
  });

  factory McpStatusData.fromJson(Map<String, dynamic> j) => McpStatusData(
        available: j['available'] == true,
        endpoint: (j['endpoint'] ?? '').toString(),
        clients: (j['clients'] as num?)?.toInt() ?? 0,
        tokenEnabled: j['tokenEnabled'] == true,
        tokenCount: (j['tokenCount'] as num?)?.toInt() ?? 0,
        tools: ((j['tools'] as List?) ?? const []).map((e) => '$e').toList(),
        toolLabels: (j['toolLabels'] is Map)
            ? (j['toolLabels'] as Map)
                .map((k, v) => MapEntry(k.toString(), v.toString()))
            : const {},
        lan: j['lan'] is Map
            ? McpLanStatus.fromJson(Map<String, dynamic>.from(j['lan'] as Map))
            : const McpLanStatus(),
        aiIndependent: j['aiIndependent'] is Map
            ? McpAiIndependent.fromJson(
                Map<String, dynamic>.from(j['aiIndependent'] as Map))
            : null,
        audit: ((j['audit'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => McpCallRecord.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        error: (j['error'] ?? '').toString(),
      );
}

class KernelHealthMeta {
  final String version;
  final String goVersion;
  final String os;
  final String deviceLabel;
  final String license;

  const KernelHealthMeta({
    this.version = '',
    this.goVersion = '',
    this.os = '',
    this.deviceLabel = '',
    this.license = '',
  });

  factory KernelHealthMeta.fromJson(Map<String, dynamic> j) => KernelHealthMeta(
        version: (j['version'] ?? '').toString(),
        goVersion: (j['goVersion'] ?? '').toString(),
        os: (j['os'] ?? '').toString(),
        deviceLabel: (j['deviceLabel'] ?? '').toString(),
        license: (j['license'] ?? '').toString(),
      );
}

class DesktopMcpInfo {
  final String desktopName;
  final bool available;
  final String endpoint;
  final int clients;
  final bool tokenEnabled;
  final int toolCount;
  final List<String> tools;
  final Map<String, String> toolLabels;
  final String error;

  const DesktopMcpInfo({
    this.desktopName = '',
    this.available = false,
    this.endpoint = '',
    this.clients = 0,
    this.tokenEnabled = false,
    this.toolCount = 0,
    this.tools = const [],
    this.toolLabels = const {},
    this.error = '',
  });

  factory DesktopMcpInfo.fromJson(Map<String, dynamic> j) => DesktopMcpInfo(
        desktopName: (j['desktopName'] ?? '').toString(),
        available: j['available'] == true,
        endpoint: (j['endpoint'] ?? '').toString(),
        clients: (j['clients'] as num?)?.toInt() ?? 0,
        tokenEnabled: j['tokenEnabled'] == true,
        toolCount: (j['toolCount'] as num?)?.toInt() ?? 0,
        tools: ((j['tools'] as List?) ?? const []).map((e) => '$e').toList(),
        toolLabels: (j['toolLabels'] is Map)
            ? (j['toolLabels'] as Map)
                .map((k, v) => MapEntry(k.toString(), v.toString()))
            : const {},
        error: (j['error'] ?? '').toString(),
      );
}
