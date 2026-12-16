import 'dart:async';
import 'dart:convert';
import 'dart:io';

class FlowItem {
  final String id;
  final String method;
  final String scheme;
  final String host;
  final String path;
  final String url;
  final int statusCode;
  final String statusText;
  final int reqSize;
  final int respSize;
  final int durationMs;
  final DateTime? time;
  final String protocol;
  final String respContentType;
  final String reqContentType;
  final String appPackage;
  final String appName;
  final String error;
  final bool tunnel;
  final bool pending;
  final bool replayed;
  final bool rewritten;

  // 详情字段（仅 /api/flow/{id} 或导入/历史详情填充）
  final List<List<String>> reqHeaders;
  final List<List<String>> respHeaders;
  final String reqBody;
  final String respBody;
  final String reqBodyBase64;
  final String reqBodyRaw;
  final bool reqTruncated;
  final String respBodyBase64;
  final String serverIP;
  final int serverPort;
  final String clientIP;

  const FlowItem({
    required this.id,
    required this.method,
    required this.scheme,
    required this.host,
    required this.path,
    required this.url,
    required this.statusCode,
    this.statusText = '',
    this.reqSize = 0,
    this.respSize = 0,
    this.durationMs = 0,
    this.time,
    this.protocol = '',
    this.respContentType = '',
    this.reqContentType = '',
    this.appPackage = '',
    this.appName = '',
    this.error = '',
    this.tunnel = false,
    this.pending = false,
    this.replayed = false,
    this.rewritten = false,
    this.reqHeaders = const [],
    this.respHeaders = const [],
    this.reqBody = '',
    this.respBody = '',
    this.reqBodyBase64 = '',
    this.reqBodyRaw = '',
    this.reqTruncated = false,
    this.respBodyBase64 = '',
    this.serverIP = '',
    this.serverPort = 0,
    this.clientIP = '',
  });

  bool get isHttps =>
      scheme.toLowerCase() == 'https' || scheme.toLowerCase() == 'wss';

  /// 优先返回原始二进制/编码请求体（multipart 为 reqBodyBase64，其余非 UTF-8/压缩体为 reqBodyRaw）。
  String get effectiveReqBodyBase64 =>
      reqBodyBase64.isNotEmpty ? reqBodyBase64 : reqBodyRaw;

  factory FlowItem.fromJson(Map<String, dynamic> j) {
    List<List<String>> parseHeaders(dynamic raw) {
      if (raw is! List) return const [];
      return raw.whereType<List>().map((pair) {
        final k = pair.isNotEmpty ? pair[0].toString() : '';
        final v = pair.length > 1 ? pair[1].toString() : '';
        return [k, v];
      }).toList();
    }

    DateTime? parsedTime;
    final tRaw = j['time'];
    if (tRaw is String && tRaw.isNotEmpty) {
      parsedTime = DateTime.tryParse(tRaw)?.toLocal();
    }

    return FlowItem(
      id: (j['id'] ?? '').toString(),
      method: (j['method'] ?? '').toString(),
      scheme: (j['scheme'] ?? '').toString(),
      host: (j['host'] ?? '').toString(),
      path: (j['path'] ?? '').toString(),
      url: (j['url'] ?? '').toString(),
      statusCode: (j['statusCode'] as num?)?.toInt() ?? 0,
      statusText: (j['statusText'] ?? '').toString(),
      reqSize: (j['reqSize'] as num?)?.toInt() ?? 0,
      respSize: (j['respSize'] as num?)?.toInt() ?? 0,
      durationMs: (j['durationMs'] as num?)?.toInt() ?? 0,
      time: parsedTime,
      protocol: (j['protocol'] ?? '').toString(),
      respContentType: (j['respContentType'] ?? '').toString(),
      reqContentType: (j['reqContentType'] ?? '').toString(),
      appPackage: (j['appPackage'] ?? '').toString(),
      appName: (j['appName'] ?? '').toString(),
      error: (j['error'] ?? '').toString(),
      tunnel: j['tunnel'] == true,
      pending: j['pending'] == true ||
          ((j['statusCode'] as num?)?.toInt() ?? 0) == 0 &&
              ((j['error'] ?? '').toString().isEmpty),
      replayed: j['replayed'] == true,
      rewritten: j['rewritten'] == true || j['modified'] == true,
      reqHeaders: parseHeaders(j['reqHeaders']),
      respHeaders: parseHeaders(j['respHeaders']),
      reqBody: (j['reqBody'] ?? '').toString(),
      respBody: (j['respBody'] ?? '').toString(),
      reqBodyBase64: (j['reqBodyBase64'] ?? '').toString(),
      reqBodyRaw: (j['reqBodyRaw'] ?? '').toString(),
      reqTruncated: j['reqTruncated'] == true,
      respBodyBase64: (j['respBodyBase64'] ?? '').toString(),
      serverIP: (j['serverIP'] ?? '').toString(),
      serverPort: (j['serverPort'] as num?)?.toInt() ?? 0,
      clientIP: (j['clientIP'] ?? '').toString(),
    );
  }
}

class ReplayOutcome {
  final bool ok;
  final FlowItem? flow;
  final String error;

  const ReplayOutcome({
    required this.ok,
    this.flow,
    this.error = '',
  });
}

class HistoryBatchItem {
  final String id;
  final String name;
  final int startedAt;
  final int endedAt;
  final int count;
  final String reason;
  final bool star;
  final List<FlowItem> flows;

  const HistoryBatchItem({
    required this.id,
    this.name = '',
    this.startedAt = 0,
    this.endedAt = 0,
    this.count = 0,
    this.reason = '',
    this.star = false,
    this.flows = const [],
  });

  factory HistoryBatchItem.fromJson(Map<String, dynamic> j) {
    final rawFlows = (j['flows'] as List?) ?? const [];
    return HistoryBatchItem(
      id: (j['id'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      startedAt: (j['startedAt'] as num?)?.toInt() ?? 0,
      endedAt: (j['endedAt'] as num?)?.toInt() ?? 0,
      count: (j['count'] as num?)?.toInt() ?? rawFlows.length,
      reason: (j['reason'] ?? '').toString(),
      star: j['star'] == true,
      flows: rawFlows
          .whereType<Map<String, dynamic>>()
          .map(FlowItem.fromJson)
          .toList(),
    );
  }
}

class HarImportOutcome {
  final bool ok;
  final List<FlowItem> flows;
  final List<String> warnings;
  final String error;

  const HarImportOutcome({
    required this.ok,
    this.flows = const [],
    this.warnings = const [],
    this.error = '',
  });
}

// ---- M3：重写规则模型（全量对齐桌面端 5 大重写类型 + 过滤表达式 + 文件夹） ----

class RewriteModifyOp {
  String kind; // addQuery | modifyQuery | removeQuery | addHeader | modifyHeader | removeHeader | modifyBody
  String pattern;
  String replace;
  bool regex;
  bool caseSensitive;
  bool enabled;

  RewriteModifyOp({
    this.kind = 'modifyBody',
    this.pattern = '',
    this.replace = '',
    this.regex = false,
    this.caseSensitive = false,
    this.enabled = true,
  });

  factory RewriteModifyOp.fromJson(Map<String, dynamic> j) => RewriteModifyOp(
        kind: (j['kind'] ?? 'modifyBody').toString(),
        pattern: (j['pattern'] ?? '').toString(),
        replace: (j['replace'] ?? '').toString(),
        regex: j['regex'] == true,
        caseSensitive: j['caseSensitive'] == true,
        enabled: j['enabled'] != false,
      );

  Map<String, dynamic> toJson() => {
        'kind': kind,
        if (pattern.isNotEmpty) 'pattern': pattern,
        if (replace.isNotEmpty) 'replace': replace,
        if (regex) 'regex': true,
        if (caseSensitive) 'caseSensitive': true,
        'enabled': enabled,
      };
}

class RewriteConfigData {
  bool enabled;
  List<String> folders;

  RewriteConfigData({
    this.enabled = true,
    this.folders = const [],
  });

  factory RewriteConfigData.fromJson(Map<String, dynamic> j) =>
      RewriteConfigData(
        enabled: j['enabled'] != false,
        folders: ((j['folders'] as List?) ?? const [])
            .map((e) => e.toString())
            .toList(),
      );

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'folders': folders,
      };
}

class RewriteRule {
  String id;
  String name;
  bool enabled;
  String kind; // request | response
  String method; // 空 = 任意
  String urlPattern;
  String matchType; // any | host | url | regex
  bool? wildcardEnabled;
  String filter; // 高级过滤表达式（非空时优先于 Method/URLPattern/MatchType）
  String target; // header | body | url | status（旧单目标规则）
  String headerName;
  String value;
  String op; // set | remove | replace
  String bodyMatch;
  String bodyReplace;
  String bodyType; // text | empty | file | dynamic | json | xml | html
  String type; // 空(旧单目标) | redirect | replaceRequest | replaceResponse | modifyRequest | modifyResponse
  String redirectTo;
  String redirectExclude;
  bool preserveHost;
  String reqMethod;
  String reqPath;
  String statusValue;
  String headersValue;
  String bodyValue;
  bool? statusOn;
  bool? headersOn;
  bool? bodyOn;
  List<RewriteModifyOp> mods;
  String folder;
  Map<String, dynamic> extra;

  RewriteRule({
    required this.id,
    this.name = '',
    this.enabled = true,
    this.kind = 'response',
    this.method = '',
    this.urlPattern = '',
    this.matchType = '',
    this.wildcardEnabled,
    this.filter = '',
    this.target = 'body',
    this.headerName = '',
    this.value = '',
    this.op = 'set',
    this.bodyMatch = '',
    this.bodyReplace = '',
    this.bodyType = '',
    this.type = '',
    this.redirectTo = '',
    this.redirectExclude = '',
    this.preserveHost = false,
    this.reqMethod = '',
    this.reqPath = '',
    this.statusValue = '',
    this.headersValue = '',
    this.bodyValue = '',
    this.statusOn,
    this.headersOn,
    this.bodyOn,
    this.mods = const [],
    this.folder = '',
    this.extra = const {},
  });

  String get effectiveType {
    if (type.isNotEmpty) return type;
    if (target == 'url' && kind == 'request') return 'redirect';
    return '';
  }

  String get typeBadgeLabel => switch (type) {
        'replaceRequest' => '替换请求',
        'replaceResponse' => '替换响应',
        'redirect' => '重定向',
        'modifyRequest' => '修改请求',
        'modifyResponse' => '修改响应',
        _ => kind == 'request' ? '请求(旧)' : '响应(旧)',
      };

  factory RewriteRule.fromJson(Map<String, dynamic> j) {
    final copy = Map<String, dynamic>.from(j);
    final rawMods = (j['mods'] as List?) ?? const [];
    return RewriteRule(
      id: (j['id'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      enabled: j['enabled'] != false,
      kind: (j['kind'] ?? 'response').toString(),
      method: (j['method'] ?? '').toString(),
      urlPattern: (j['urlPattern'] ?? '').toString(),
      matchType: (j['matchType'] ?? '').toString(),
      wildcardEnabled:
          j['wildcardEnabled'] is bool ? j['wildcardEnabled'] as bool : null,
      filter: (j['filter'] ?? '').toString(),
      target: (j['target'] ?? 'body').toString(),
      headerName: (j['headerName'] ?? '').toString(),
      value: (j['value'] ?? '').toString(),
      op: (j['op'] ?? 'set').toString(),
      bodyMatch: (j['bodyMatch'] ?? '').toString(),
      bodyReplace: (j['bodyReplace'] ?? '').toString(),
      bodyType: (j['bodyType'] ?? '').toString(),
      type: (j['type'] ?? '').toString(),
      redirectTo: (j['redirectTo'] ?? '').toString(),
      redirectExclude: (j['redirectExclude'] ?? '').toString(),
      preserveHost: j['preserveHost'] == true,
      reqMethod: (j['reqMethod'] ?? '').toString(),
      reqPath: (j['reqPath'] ?? '').toString(),
      statusValue: (j['statusValue'] ?? '').toString(),
      headersValue: (j['headersValue'] ?? '').toString(),
      bodyValue: (j['bodyValue'] ?? '').toString(),
      statusOn: j['statusOn'] is bool ? j['statusOn'] as bool : null,
      headersOn: j['headersOn'] is bool ? j['headersOn'] as bool : null,
      bodyOn: j['bodyOn'] is bool ? j['bodyOn'] as bool : null,
      mods: rawMods
          .whereType<Map<String, dynamic>>()
          .map(RewriteModifyOp.fromJson)
          .toList(),
      folder: (j['folder'] ?? '').toString(),
      extra: copy,
    );
  }

  Map<String, dynamic> toJson() {
    final out = Map<String, dynamic>.from(extra);
    out['id'] = id;
    out['name'] = name;
    out['enabled'] = enabled;
    out['kind'] = kind;
    out['method'] = method;
    out['urlPattern'] = urlPattern;
    out['target'] = target;
    out['headerName'] = headerName;
    out['value'] = value;
    out['op'] = op;
    void setOrRemoveStr(String k, String v) {
      if (v.isNotEmpty) {
        out[k] = v;
      } else {
        out.remove(k);
      }
    }

    setOrRemoveStr('matchType', matchType);
    if (wildcardEnabled != null) {
      out['wildcardEnabled'] = wildcardEnabled;
    } else {
      out.remove('wildcardEnabled');
    }
    setOrRemoveStr('filter', filter);
    setOrRemoveStr('bodyMatch', bodyMatch);
    setOrRemoveStr('bodyReplace', bodyReplace);
    setOrRemoveStr('bodyType', bodyType);
    setOrRemoveStr('type', type);
    setOrRemoveStr('redirectTo', redirectTo);
    setOrRemoveStr('redirectExclude', redirectExclude);
    if (preserveHost) {
      out['preserveHost'] = true;
    } else {
      out.remove('preserveHost');
    }
    setOrRemoveStr('reqMethod', reqMethod);
    setOrRemoveStr('reqPath', reqPath);
    setOrRemoveStr('statusValue', statusValue);
    setOrRemoveStr('headersValue', headersValue);
    setOrRemoveStr('bodyValue', bodyValue);
    if (statusOn != null) {
      out['statusOn'] = statusOn;
    } else {
      out.remove('statusOn');
    }
    if (headersOn != null) {
      out['headersOn'] = headersOn;
    } else {
      out.remove('headersOn');
    }
    if (bodyOn != null) {
      out['bodyOn'] = bodyOn;
    } else {
      out.remove('bodyOn');
    }
    if (mods.isNotEmpty) {
      out['mods'] = mods.map((m) => m.toJson()).toList();
    } else {
      out.remove('mods');
    }
    setOrRemoveStr('folder', folder);
    return out;
  }

  String get matchSummary {
    if (filter.trim().isNotEmpty) return '过滤: $filter';
    final m = method.isEmpty ? 'ANY' : method;
    final mt = matchType.isNotEmpty && matchType != 'any' ? '[$matchType] ' : '';
    return '$m $mt$urlPattern';
  }

  String get summaryText {
    if (type == 'redirect') {
      final ex = redirectExclude.isNotEmpty ? ' (排除 $redirectExclude)' : '';
      return '重定向 → $redirectTo$ex';
    }
    if (type == 'replaceRequest') {
      final parts = <String>[];
      if (statusOn == true || reqMethod.isNotEmpty || reqPath.isNotEmpty) {
        parts.add('请求行 ${reqMethod.isEmpty ? "" : "$reqMethod "}$reqPath'.trim());
      }
      if (headersOn == true || headersValue.isNotEmpty) parts.add('请求头');
      if (bodyOn == true || bodyValue.isNotEmpty) {
        parts.add(bodyType == 'file'
            ? '文件正文'
            : (bodyType == 'empty' ? '空正文' : '请求体'));
      }
      return '替换请求(${parts.isEmpty ? "未启用项" : parts.join(" / ")})';
    }
    if (type == 'replaceResponse') {
      final parts = <String>[];
      if (statusOn == true || statusValue.isNotEmpty) {
        parts.add('状态 $statusValue');
      }
      if (headersOn == true || headersValue.isNotEmpty) parts.add('响应头');
      if (bodyOn == true || bodyValue.isNotEmpty) {
        final bt = switch (bodyType) {
          'file' => '本地文件',
          'empty' => '空响应体',
          'dynamic' => '动态模板',
          _ => '响应体',
        };
        parts.add(bt);
      }
      return '替换响应(${parts.isEmpty ? "未启用项" : parts.join(" / ")})';
    }
    if (type == 'modifyRequest' || type == 'modifyResponse') {
      final onCount = mods.where((m) => m.enabled).length;
      final label = type == 'modifyRequest' ? '修改请求' : '修改响应';
      return '$label · $onCount/${mods.length} 条操作';
    }
    final side = kind == 'request' ? '请求' : '响应';
    switch (target) {
      case 'header':
        return '$side头 $op $headerName${op == "remove" ? "" : ": $value"}';
      case 'status':
        return '响应状态码 → $value';
      case 'url':
        return '请求 URL → $value';
      default:
        return bodyMatch.isEmpty
            ? '覆盖$side体'
            : '替换$side体 "$bodyMatch" → "$bodyReplace"';
    }
  }
}

// ---- M3：断点模型（对齐桌面端） ----

class BreakpointRule {
  String id;
  String name;
  bool enabled;
  String method;
  String urlPattern;
  String matchType; // any | host | url | regex
  bool? wildcardEnabled;
  String filter;
  bool onRequest;
  bool onResponse;
  String folder;
  Map<String, dynamic> extra;

  BreakpointRule({
    required this.id,
    this.name = '',
    this.enabled = true,
    this.method = '',
    this.urlPattern = '',
    this.matchType = '',
    this.wildcardEnabled,
    this.filter = '',
    this.onRequest = true,
    this.onResponse = false,
    this.folder = '',
    this.extra = const {},
  });

  String get matchSummary {
    if (filter.trim().isNotEmpty) return '过滤: $filter';
    final m = method.isEmpty ? 'ANY' : method;
    final mt = matchType.isNotEmpty && matchType != 'any' ? '[$matchType] ' : '';
    return '$m $mt$urlPattern';
  }

  factory BreakpointRule.fromJson(Map<String, dynamic> j) {
    return BreakpointRule(
      id: (j['id'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      enabled: j['enabled'] != false,
      method: (j['method'] ?? '').toString(),
      urlPattern: (j['urlPattern'] ?? '').toString(),
      matchType: (j['matchType'] ?? '').toString(),
      wildcardEnabled:
          j['wildcardEnabled'] is bool ? j['wildcardEnabled'] as bool : null,
      filter: (j['filter'] ?? '').toString(),
      onRequest: j['onRequest'] == true,
      onResponse: j['onResponse'] == true,
      folder: (j['folder'] ?? '').toString(),
      extra: Map<String, dynamic>.from(j),
    );
  }

  Map<String, dynamic> toJson() {
    final out = Map<String, dynamic>.from(extra);
    out['id'] = id;
    out['name'] = name;
    out['enabled'] = enabled;
    out['method'] = method;
    out['urlPattern'] = urlPattern;
    if (matchType.isNotEmpty) {
      out['matchType'] = matchType;
    } else {
      out.remove('matchType');
    }
    if (wildcardEnabled != null) {
      out['wildcardEnabled'] = wildcardEnabled;
    } else {
      out.remove('wildcardEnabled');
    }
    if (filter.isNotEmpty) {
      out['filter'] = filter;
    } else {
      out.remove('filter');
    }
    out['onRequest'] = onRequest;
    out['onResponse'] = onResponse;
    if (folder.isNotEmpty) {
      out['folder'] = folder;
    } else {
      out.remove('folder');
    }
    return out;
  }
}

class BreakpointStoreData {
  bool enabled;
  List<String> folders;
  List<BreakpointRule> items;

  BreakpointStoreData({
    this.enabled = false,
    this.folders = const [],
    this.items = const [],
  });

  factory BreakpointStoreData.fromJson(Map<String, dynamic> j) {
    return BreakpointStoreData(
      enabled: j['enabled'] == true,
      folders: ((j['folders'] as List?) ?? const [])
          .map((e) => e.toString())
          .toList(),
      items: ((j['items'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(BreakpointRule.fromJson)
          .toList(),
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'folders': folders,
        'items': items.map((e) => e.toJson()).toList(),
      };
}

class PendingBreakpointItem {
  final String id;
  final int seq;
  final String flowId;
  final String phase; // request | response
  final String ruleName;
  final String method;
  final String url;
  final String host;
  final List<List<String>> reqHeaders;
  final String reqBody;
  final int reqBodySize;
  final String reqContentType;
  final String reqBodyKind; // none|text|json|form|multipart|image|binary
  final bool reqBodyInline;
  final bool reqHasReplacement;
  final int statusCode;
  final String statusText;
  final List<List<String>> respHeaders;
  final String respBody;
  final int respBodySize;
  final String respContentType;
  final String respBodyKind;
  final bool respBodyInline;
  final bool respHasReplacement;
  final int createdMs;
  final int deadlineMs;
  final int timeoutSec;

  const PendingBreakpointItem({
    required this.id,
    this.seq = 0,
    this.flowId = '',
    this.phase = 'request',
    this.ruleName = '',
    this.method = '',
    this.url = '',
    this.host = '',
    this.reqHeaders = const [],
    this.reqBody = '',
    this.reqBodySize = 0,
    this.reqContentType = '',
    this.reqBodyKind = '',
    this.reqBodyInline = true,
    this.reqHasReplacement = false,
    this.statusCode = 0,
    this.statusText = '',
    this.respHeaders = const [],
    this.respBody = '',
    this.respBodySize = 0,
    this.respContentType = '',
    this.respBodyKind = '',
    this.respBodyInline = true,
    this.respHasReplacement = false,
    this.createdMs = 0,
    this.deadlineMs = 0,
    this.timeoutSec = 60,
  });

  int get remainSeconds {
    if (deadlineMs <= 0) return 0;
    final diff = ((deadlineMs - DateTime.now().millisecondsSinceEpoch) / 1000)
        .ceil();
    return diff > 0 ? diff : 0;
  }

  factory PendingBreakpointItem.fromJson(Map<String, dynamic> j) {
    List<List<String>> parseHeaders(dynamic raw) {
      if (raw is! List) return const [];
      return raw.whereType<List>().map((pair) {
        final k = pair.isNotEmpty ? pair[0].toString() : '';
        final v = pair.length > 1 ? pair[1].toString() : '';
        return [k, v];
      }).toList();
    }

    return PendingBreakpointItem(
      id: (j['id'] ?? '').toString(),
      seq: (j['seq'] as num?)?.toInt() ?? 0,
      flowId: (j['flowId'] ?? '').toString(),
      phase: (j['phase'] ?? 'request').toString(),
      ruleName: (j['ruleName'] ?? '').toString(),
      method: (j['method'] ?? '').toString(),
      url: (j['url'] ?? '').toString(),
      host: (j['host'] ?? '').toString(),
      reqHeaders: parseHeaders(j['reqHeaders']),
      reqBody: (j['reqBody'] ?? '').toString(),
      reqBodySize: (j['reqBodySize'] as num?)?.toInt() ?? 0,
      reqContentType: (j['reqContentType'] ?? '').toString(),
      reqBodyKind: (j['reqBodyKind'] ?? '').toString(),
      reqBodyInline: j['reqBodyInline'] != false,
      reqHasReplacement: j['reqHasReplacement'] == true,
      statusCode: (j['statusCode'] as num?)?.toInt() ?? 0,
      statusText: (j['statusText'] ?? '').toString(),
      respHeaders: parseHeaders(j['respHeaders']),
      respBody: (j['respBody'] ?? '').toString(),
      respBodySize: (j['respBodySize'] as num?)?.toInt() ?? 0,
      respContentType: (j['respContentType'] ?? '').toString(),
      respBodyKind: (j['respBodyKind'] ?? '').toString(),
      respBodyInline: j['respBodyInline'] != false,
      respHasReplacement: j['respHasReplacement'] == true,
      createdMs: (j['createdMs'] as num?)?.toInt() ?? 0,
      deadlineMs: (j['deadlineMs'] as num?)?.toInt() ?? 0,
      timeoutSec: (j['timeoutSec'] as num?)?.toInt() ?? 60,
    );
  }
}

// ---- M3：网关模型 ----

class GatewayMatchRule {
  String method;
  String url;
  bool wildcard;
  bool enabled;

  GatewayMatchRule({
    this.method = '',
    this.url = '',
    this.wildcard = true,
    this.enabled = true,
  });

  factory GatewayMatchRule.fromJson(Map<String, dynamic> j) => GatewayMatchRule(
        method: (j['method'] ?? '').toString(),
        url: (j['url'] ?? '').toString(),
        wildcard: j['wildcard'] != false,
        enabled: j['enabled'] != false,
      );

  Map<String, dynamic> toJson() => {
        'method': method,
        'url': url,
        'wildcard': wildcard,
        'enabled': enabled,
      };
}

class GatewayEntryItem {
  String id;
  String name;
  String layer; // l4 | l7
  String action; // allow | bypass | block | blockIn | suspend | suspendIn
  String ruleType; // domain | ip | http | ws
  bool showInList;
  bool enabled;
  List<GatewayMatchRule> rules;
  String folder;

  GatewayEntryItem({
    required this.id,
    this.name = '',
    this.layer = 'l7',
    this.action = 'block',
    this.ruleType = 'domain',
    this.showInList = true,
    this.enabled = true,
    this.rules = const [],
    this.folder = '',
  });

  factory GatewayEntryItem.fromJson(Map<String, dynamic> j) {
    return GatewayEntryItem(
      id: (j['id'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      layer: (j['layer'] ?? 'l7').toString(),
      action: (j['action'] ?? 'block').toString(),
      ruleType: (j['ruleType'] ?? 'domain').toString(),
      showInList: j['showInList'] == true,
      enabled: j['enabled'] != false,
      rules: ((j['rules'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(GatewayMatchRule.fromJson)
          .toList(),
      folder: (j['folder'] ?? '').toString(),
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'layer': layer,
        'action': action,
        'ruleType': ruleType,
        'showInList': showInList,
        'enabled': enabled,
        'rules': rules.map((e) => e.toJson()).toList(),
        if (folder.isNotEmpty) 'folder': folder,
      };
}

class GatewayConfigData {
  bool enabled;
  List<String> folders;
  List<GatewayEntryItem> gateways;
  int suspendSec;

  GatewayConfigData({
    this.enabled = false,
    this.folders = const [],
    this.gateways = const [],
    this.suspendSec = 60,
  });

  factory GatewayConfigData.fromJson(Map<String, dynamic> j) {
    return GatewayConfigData(
      enabled: j['enabled'] == true,
      folders: ((j['folders'] as List?) ?? const [])
          .map((e) => e.toString())
          .toList(),
      gateways: ((j['gateways'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(GatewayEntryItem.fromJson)
          .toList(),
      suspendSec: (j['suspendSec'] as num?)?.toInt() ?? 60,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'folders': folders,
        'gateways': gateways.map((e) => e.toJson()).toList(),
        'suspendSec': suspendSec,
      };
}

// ---- M3：网速限制模型 ----

class ThrottlePresetItem {
  final String mode;
  final String name;
  final double upMaxKbps;
  final double downMaxKbps;
  final int latencyMs;
  final double loss;

  const ThrottlePresetItem({
    required this.mode,
    required this.name,
    this.upMaxKbps = 0,
    this.downMaxKbps = 0,
    this.latencyMs = 0,
    this.loss = 0,
  });

  factory ThrottlePresetItem.fromJson(Map<String, dynamic> j) {
    final up = (j['up'] as Map<String, dynamic>?) ?? const {};
    final down = (j['down'] as Map<String, dynamic>?) ?? const {};
    return ThrottlePresetItem(
      mode: (j['mode'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      upMaxKbps: (up['maxKbps'] as num?)?.toDouble() ?? 0,
      downMaxKbps: (down['maxKbps'] as num?)?.toDouble() ?? 0,
      latencyMs: (down['latencyMs'] as num?)?.toInt() ?? 0,
      loss: (down['loss'] as num?)?.toDouble() ?? 0,
    );
  }
}

class ThrottleProfileItem {
  String id;
  String name;
  String host;
  String mode; // preset | custom | delay | mindur
  String match; // host | path
  String path;
  bool? wildcard;
  double upMinKbps;
  double upMaxKbps;
  int upLatencyMs;
  double downMinKbps;
  double downMaxKbps;
  int downLatencyMs;
  double loss;
  int reqDelayMinMs;
  int reqDelayMaxMs;
  int respDelayMinMs;
  int respDelayMaxMs;
  int minDurMinMs;
  int minDurMaxMs;
  String deviceScope;
  List<String> deviceIds;

  ThrottleProfileItem({
    required this.id,
    this.name = '',
    this.host = '*',
    this.mode = '3g',
    this.match = 'host',
    this.path = '',
    this.wildcard,
    this.upMinKbps = 0,
    this.upMaxKbps = 500,
    this.upLatencyMs = 200,
    this.downMinKbps = 0,
    this.downMaxKbps = 500,
    this.downLatencyMs = 200,
    this.loss = 0,
    this.reqDelayMinMs = 0,
    this.reqDelayMaxMs = 0,
    this.respDelayMinMs = 0,
    this.respDelayMaxMs = 0,
    this.minDurMinMs = 0,
    this.minDurMaxMs = 0,
    this.deviceScope = '',
    this.deviceIds = const [],
  });

  factory ThrottleProfileItem.fromJson(Map<String, dynamic> j) {
    final up = (j['up'] as Map<String, dynamic>?) ?? const {};
    final down = (j['down'] as Map<String, dynamic>?) ?? const {};
    final reqD = (j['reqDelay'] as Map<String, dynamic>?) ?? const {};
    final respD = (j['respDelay'] as Map<String, dynamic>?) ?? const {};
    final minD = (j['minDuration'] as Map<String, dynamic>?) ?? const {};
    return ThrottleProfileItem(
      id: (j['id'] ?? '').toString(),
      name: (j['name'] ?? '').toString(),
      host: (j['host'] ?? '*').toString(),
      mode: (j['mode'] ?? '3g').toString(),
      match: (j['match'] ?? 'host').toString(),
      path: (j['path'] ?? '').toString(),
      wildcard: j['wildcard'] is bool ? j['wildcard'] as bool : null,
      upMinKbps: (up['minKbps'] as num?)?.toDouble() ?? 0,
      upMaxKbps: (up['maxKbps'] as num?)?.toDouble() ?? 0,
      upLatencyMs: (up['latencyMs'] as num?)?.toInt() ?? 0,
      downMinKbps: (down['minKbps'] as num?)?.toDouble() ?? 0,
      downMaxKbps: (down['maxKbps'] as num?)?.toDouble() ?? 0,
      downLatencyMs: (down['latencyMs'] as num?)?.toInt() ?? 0,
      loss: (j['loss'] as num?)?.toDouble() ?? 0,
      reqDelayMinMs: (reqD['minMs'] as num?)?.toInt() ?? 0,
      reqDelayMaxMs: (reqD['maxMs'] as num?)?.toInt() ?? 0,
      respDelayMinMs: (respD['minMs'] as num?)?.toInt() ?? 0,
      respDelayMaxMs: (respD['maxMs'] as num?)?.toInt() ?? 0,
      minDurMinMs: (minD['minMs'] as num?)?.toInt() ?? 0,
      minDurMaxMs: (minD['maxMs'] as num?)?.toInt() ?? 0,
      deviceScope: (j['deviceScope'] ?? '').toString(),
      deviceIds: ((j['deviceIds'] as List?) ?? const [])
          .map((e) => e.toString())
          .where((e) => e.isNotEmpty)
          .toList(),
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'host': host,
        'mode': mode,
        'match': match,
        if (path.isNotEmpty) 'path': path,
        if (wildcard != null) 'wildcard': wildcard,
        'up': {
          'minKbps': upMinKbps,
          'maxKbps': upMaxKbps,
          'latencyMs': upLatencyMs,
          'loss': loss,
        },
        'down': {
          'minKbps': downMinKbps,
          'maxKbps': downMaxKbps,
          'latencyMs': downLatencyMs,
          'loss': loss,
        },
        'loss': loss,
        'reqDelay': {'minMs': reqDelayMinMs, 'maxMs': reqDelayMaxMs},
        'respDelay': {'minMs': respDelayMinMs, 'maxMs': respDelayMaxMs},
        'minDuration': {'minMs': minDurMinMs, 'maxMs': minDurMaxMs},
        if (deviceScope.isNotEmpty) 'deviceScope': deviceScope,
        if (deviceIds.isNotEmpty) 'deviceIds': deviceIds,
      };
}

class ThrottleConfigData {
  bool enabled;
  List<ThrottleProfileItem> profiles;
  int index;
  String deviceScope;
  List<String> deviceIds;

  ThrottleConfigData({
    this.enabled = false,
    this.profiles = const [],
    this.index = -1,
    this.deviceScope = '',
    this.deviceIds = const [],
  });

  factory ThrottleConfigData.fromJson(Map<String, dynamic> j) {
    return ThrottleConfigData(
      enabled: j['enabled'] == true,
      profiles: ((j['profiles'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(ThrottleProfileItem.fromJson)
          .toList(),
      index: (j['index'] as num?)?.toInt() ?? -1,
      deviceScope: (j['deviceScope'] ?? '').toString(),
      deviceIds: ((j['deviceIds'] as List?) ?? const [])
          .map((e) => e.toString())
          .where((e) => e.isNotEmpty)
          .toList(),
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'profiles': profiles.map((e) => e.toJson()).toList(),
        'index': index,
        if (deviceScope.isNotEmpty) 'deviceScope': deviceScope,
        if (deviceIds.isNotEmpty) 'deviceIds': deviceIds,
      };
}

class CollabRulesBundle {
  final bool rewriteEnabled;
  final List<String> rewriteFolders;
  final List<RewriteRule> rewriteRules;
  final BreakpointStoreData breakpoints;
  final int pendingBreakpoints;
  final int breakpointTimeoutSec;
  final GatewayConfigData gateway;
  final ThrottleConfigData throttle;

  const CollabRulesBundle({
    required this.rewriteEnabled,
    this.rewriteFolders = const [],
    required this.rewriteRules,
    required this.breakpoints,
    required this.pendingBreakpoints,
    this.breakpointTimeoutSec = 0,
    required this.gateway,
    required this.throttle,
  });

  factory CollabRulesBundle.fromJson(Map<String, dynamic> j) {
    final rw = (j['rewrite'] as Map<String, dynamic>?) ?? const {};
    final rwList = ((rw['rules'] as List?) ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(RewriteRule.fromJson)
        .toList();
    final rwFolders = ((rw['folders'] as List?) ?? const [])
        .map((e) => e.toString())
        .toList();
    return CollabRulesBundle(
      rewriteEnabled: rw['enabled'] != false,
      rewriteFolders: rwFolders,
      rewriteRules: rwList,
      breakpoints: BreakpointStoreData.fromJson(
        (j['breakpoints'] as Map<String, dynamic>?) ?? const {},
      ),
      pendingBreakpoints: (j['pendingBreakpoints'] as num?)?.toInt() ?? 0,
      breakpointTimeoutSec: (j['breakpointTimeoutSec'] as num?)?.toInt() ?? 0,
      gateway: GatewayConfigData.fromJson(
        (j['gateway'] as Map<String, dynamic>?) ?? const {},
      ),
      throttle: ThrottleConfigData.fromJson(
        (j['throttle'] as Map<String, dynamic>?) ?? const {},
      ),
    );
  }
}

/// 本地嵌入式 qing Go 内核 / 协同桌面端规则 API 客户端（纯 dart:io）。
/// 当 collabMode=true 时，重写/断点/网关/限速路径自动映射到桌面端常驻端口的 /qing/collab/*，
/// 并自动附加 X-Qing-Collab-Token 配对令牌。
class KernelApi {
  String baseUrl;
  final bool collabMode;
  String collabToken;
  final HttpClient _client = HttpClient()
    ..connectionTimeout = const Duration(seconds: 5)
    ..findProxy = (_) => 'DIRECT';

  KernelApi({
    this.baseUrl = 'http://127.0.0.1:19001',
    this.collabMode = false,
    this.collabToken = '',
  });

  void updateAddr(String apiAddr, {String? token}) {
    final clean = apiAddr.trim();
    if (clean.isNotEmpty) {
      baseUrl = clean.startsWith('http') ? clean : 'http://$clean';
    }
    if (token != null) {
      collabToken = token.trim();
    }
  }

  String _mapPath(String path) {
    if (!collabMode) return path;
    if (path == '/api/rewrite/config') return '/qing/collab/rewrite/config';
    if (path == '/api/rewrite/upload') return '/qing/collab/rewrite/upload';
    if (path == '/api/filter/validate') return '/qing/collab/filter/validate';
    if (path == '/api/rules') return '/qing/collab/rewrite';
    if (path == '/api/breakpoints') return '/qing/collab/breakpoints';
    if (path == '/api/breakpoints/pending') {
      return '/qing/collab/breakpoints/pending';
    }
    if (path.startsWith('/api/breakpoints/extend')) {
      return path.replaceFirst(
        '/api/breakpoints/extend',
        '/qing/collab/breakpoints/extend',
      );
    }
    if (path.startsWith('/api/breakpoints/resolve')) {
      return path.replaceFirst(
        '/api/breakpoints/resolve',
        '/qing/collab/breakpoints/resolve',
      );
    }
    if (path.startsWith('/api/breakpoints/body')) {
      return path.replaceFirst(
        '/api/breakpoints/body',
        '/qing/collab/breakpoints/body',
      );
    }
    if (path == '/api/breakpoints/timeout') {
      return '/qing/collab/breakpoints/timeout';
    }
    if (path == '/api/gateway') return '/qing/collab/gateway';
    if (path == '/api/throttle') return '/qing/collab/throttle';
    if (path == '/api/throttle/presets') return '/qing/collab/throttle/presets';
    return path;
  }

  Future<(int, String)> _request(
    String method,
    String path, {
    Object? jsonBody,
    String? rawJson,
  }) async {
    final mapped = _mapPath(path);
    final uri = Uri.parse('$baseUrl$mapped');
    final req = await _client.openUrl(method, uri);
    if (collabMode && collabToken.isNotEmpty) {
      req.headers.set('X-Qing-Collab-Token', collabToken);
    }
    // csrfGuard 要求所有非 GET/HEAD/OPTIONS 写请求必须声明 Content-Type: application/json
    if (method != 'GET' && method != 'HEAD') {
      req.headers.contentType = ContentType.json;
    }
    if (rawJson != null) {
      req.add(utf8.encode(rawJson));
    } else if (jsonBody != null) {
      req.add(utf8.encode(jsonEncode(jsonBody)));
    }
    final resp = await req.close();
    final body = await resp.transform(utf8.decoder).join();
    return (resp.statusCode, body);
  }

  /// 协同模式一键拉取桌面端 4 类规则汇总包（单次往返）。
  Future<CollabRulesBundle?> fetchCollabRulesBundle() async {
    final (code, body) = await _request('GET', '/qing/collab/rules-bundle');
    if (code != 200) return null;
    final m = jsonDecode(body) as Map<String, dynamic>;
    if (m['ok'] != true) return null;
    return CollabRulesBundle.fromJson(m);
  }

  Future<List<FlowItem>> fetchFlows({int limit = 500}) async {
    final (code, body) = await _request('GET', '/api/flows?limit=$limit');
    if (code != 200) return const [];
    final decoded = jsonDecode(body);
    List rawList;
    if (decoded is List) {
      rawList = decoded;
    } else if (decoded is Map && decoded['flows'] is List) {
      rawList = decoded['flows'] as List;
    } else {
      return const [];
    }
    return rawList
        .whereType<Map<String, dynamic>>()
        .map(FlowItem.fromJson)
        .toList();
  }

  Future<FlowItem?> fetchFlowDetail(String id) async {
    final (code, body) =
        await _request('GET', '/api/flow/${Uri.encodeComponent(id)}');
    if (code != 200) return null;
    final decoded = jsonDecode(body);
    if (decoded is Map<String, dynamic>) {
      return FlowItem.fromJson(decoded);
    }
    return null;
  }

  /// 清空内核实时流量；成功返回后端 clearedSeq 水位，请求失败返回 null。
  Future<int?> clearFlows() async {
    try {
      final (code, body) = await _request('DELETE', '/api/flows');
      if (code < 200 || code >= 300) return null;
      if (body.trim().isNotEmpty) {
        final decoded = jsonDecode(body);
        if (decoded is Map && decoded['clearedSeq'] is num) {
          return (decoded['clearedSeq'] as num).toInt();
        }
      }
      return 0;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, String>> fetchAppMeta() async {
    final (code, body) = await _request('GET', '/api/appmeta');
    if (code != 200) return const {};
    final decoded = jsonDecode(body);
    if (decoded is Map && decoded['apps'] is Map) {
      return (decoded['apps'] as Map)
          .map((k, v) => MapEntry(k.toString(), v.toString()));
    }
    return const {};
  }

  // ---- M2：重发 / 编辑重发 / REST Composer ----

  Future<ReplayOutcome> replayById(String id) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/replay',
        jsonBody: {
          'ids': [id],
        },
      );
      if (code != 200) {
        return ReplayOutcome(ok: false, error: 'HTTP $code: $body');
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      final flowMap = m['flow'] as Map<String, dynamic>?;
      return ReplayOutcome(
        ok: m['ok'] == true,
        flow: flowMap != null ? FlowItem.fromJson(flowMap) : null,
        error: (m['error'] ?? '').toString(),
      );
    } catch (e) {
      return ReplayOutcome(ok: false, error: e.toString());
    }
  }

  Future<ReplayOutcome> replayHistoryFlow(String batchId, String flowId) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/replay',
        jsonBody: {
          'historyBatchId': batchId,
          'historyFlowId': flowId,
        },
      );
      if (code != 200) {
        return ReplayOutcome(ok: false, error: 'HTTP $code: $body');
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      final flowMap = m['flow'] as Map<String, dynamic>?;
      return ReplayOutcome(
        ok: m['ok'] == true,
        flow: flowMap != null ? FlowItem.fromJson(flowMap) : null,
        error: (m['error'] ?? '').toString(),
      );
    } catch (e) {
      return ReplayOutcome(ok: false, error: e.toString());
    }
  }

  Future<ReplayOutcome> sendRequestSpec({
    required String method,
    required String url,
    List<List<String>> headers = const [],
    String body = '',
    String bodyBase64 = '',
    String protocol = '',
  }) async {
    try {
      final (code, respBody) = await _request(
        'POST',
        '/api/replay',
        jsonBody: {
          'spec': {
            'method': method.toUpperCase(),
            'url': url.trim(),
            'headers': headers,
            if (bodyBase64.isNotEmpty) 'bodyBase64': bodyBase64 else 'body': body,
            if (protocol.isNotEmpty) 'protocol': protocol,
          },
        },
      );
      if (code != 200) {
        return ReplayOutcome(ok: false, error: 'HTTP $code: $respBody');
      }
      final m = jsonDecode(respBody) as Map<String, dynamic>;
      final flowMap = m['flow'] as Map<String, dynamic>?;
      return ReplayOutcome(
        ok: m['ok'] == true,
        flow: flowMap != null ? FlowItem.fromJson(flowMap) : null,
        error: (m['error'] ?? '').toString(),
      );
    } catch (e) {
      return ReplayOutcome(ok: false, error: e.toString());
    }
  }

  // ---- M2：历史批次 & HAR 导入导出 ----

  Future<List<HistoryBatchItem>> fetchHistoryBatches() async {
    final (code, body) = await _request('GET', '/api/history/batches');
    if (code != 200) return const [];
    final m = jsonDecode(body) as Map<String, dynamic>;
    final raw = (m['batches'] as List?) ?? const [];
    return raw
        .whereType<Map<String, dynamic>>()
        .map(HistoryBatchItem.fromJson)
        .toList();
  }

  Future<HistoryBatchItem?> fetchHistoryBatchDetail(String batchId) async {
    final (code, body) = await _request(
      'GET',
      '/api/history/batch/${Uri.encodeComponent(batchId)}',
    );
    if (code != 200) return null;
    final m = jsonDecode(body) as Map<String, dynamic>;
    return HistoryBatchItem.fromJson(m);
  }

  Future<FlowItem?> fetchHistoryFlowDetail(
      String batchId, String flowId) async {
    final (code, body) = await _request(
      'GET',
      '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(flowId)}',
    );
    if (code != 200) return null;
    final m = jsonDecode(body) as Map<String, dynamic>;
    return FlowItem.fromJson(m);
  }

  Future<Map<String, dynamic>> saveHistorySnapshot(List<String> flowIds) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final (code, body) = await _request(
      'POST',
      '/api/history/save',
      jsonBody: {
        'appRunId': 'mobile-$now',
        'startedAt': now,
        'reason': 'manual',
        'ids': flowIds,
      },
    );
    if (code != 200) {
      return {'ok': false, 'error': 'HTTP $code: $body'};
    }
    final m = jsonDecode(body) as Map<String, dynamic>;
    return {'ok': true, ...m};
  }

  Future<bool> deleteHistoryBatch(String batchId) async {
    final (code, _) = await _request(
      'DELETE',
      '/api/history/batch/${Uri.encodeComponent(batchId)}',
    );
    return code >= 200 && code < 300;
  }

  Future<String?> exportHarJson({
    List<String> ids = const [],
    String batchId = '',
  }) async {
    final payload = <String, dynamic>{
      'ids': ids,
      if (batchId.isNotEmpty) 'batchId': batchId,
    };
    final (code, body) =
        await _request('POST', '/api/export/har', jsonBody: payload);
    if (code != 200) return null;
    return body;
  }

  Future<HarImportOutcome> importHarJson(String rawHarJson) async {
    try {
      final (code, body) =
          await _request('POST', '/api/import/har', rawJson: rawHarJson);
      if (code != 200) {
        return HarImportOutcome(ok: false, error: 'HTTP $code: $body');
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (m['ok'] != true) {
        return HarImportOutcome(
          ok: false,
          error: (m['error'] ?? '导入失败').toString(),
        );
      }
      final flows = ((m['flows'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(FlowItem.fromJson)
          .toList();
      final warnings = ((m['warnings'] as List?) ?? const [])
          .map((e) => e.toString())
          .toList();
      return HarImportOutcome(ok: true, flows: flows, warnings: warnings);
    } catch (e) {
      return HarImportOutcome(ok: false, error: e.toString());
    }
  }

  // ---- M3：重写规则 ----

  Future<RewriteConfigData?> fetchRewriteConfigOrNull() async {
    try {
      final (code, body) = await _request('GET', '/api/rewrite/config');
      if (code != 200) return null;
      return RewriteConfigData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<RewriteConfigData> fetchRewriteConfig() async {
    return (await fetchRewriteConfigOrNull()) ?? RewriteConfigData();
  }

  Future<bool> saveRewriteConfig({
    bool? enabled,
    List<String>? folders,
  }) async {
    try {
      final payload = <String, dynamic>{
        'enabled': ?enabled,
        'folders': ?folders,
      };
      final (code, _) = await _request(
        'PUT',
        '/api/rewrite/config',
        jsonBody: payload,
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> fetchRewriteEnabled() async {
    final cfg = await fetchRewriteConfig();
    return cfg.enabled;
  }

  Future<bool> setRewriteEnabled(bool enabled) async {
    return saveRewriteConfig(enabled: enabled);
  }

  Future<Map<String, dynamic>> uploadRewriteFile({
    required String filename,
    required String base64Data,
  }) async {
    final (code, body) = await _request(
      'POST',
      '/api/rewrite/upload',
      jsonBody: {'filename': filename, 'data': base64Data},
    );
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (code == 200 && m['ok'] == true) return m;
      return {'ok': false, 'error': (m['error'] ?? '上传失败 (HTTP $code)').toString()};
    } catch (_) {
      return {'ok': false, 'error': body.trim().isEmpty ? '上传失败 (HTTP $code)' : body.trim()};
    }
  }

  /// 校验高级过滤表达式（Filter）。返回 null 表示合法，非空为错误原因。
  Future<String?> validateFilter(String expr) async {
    final (code, body) = await _request(
      'POST',
      '/api/filter/validate',
      jsonBody: {'expr': expr},
    );
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (code == 200 && m['ok'] == true) return null;
      return (m['error'] ?? '表达式无效').toString();
    } catch (_) {
      return code == 200 ? null : '校验失败 (HTTP $code)';
    }
  }

  Future<List<RewriteRule>?> fetchRewriteRulesOrNull() async {
    try {
      final (code, body) = await _request('GET', '/api/rules');
      if (code != 200) return null;
      final decoded = jsonDecode(body);
      if (decoded is! List) return null;
      return decoded
          .whereType<Map<String, dynamic>>()
          .map(RewriteRule.fromJson)
          .toList();
    } catch (_) {
      return null;
    }
  }

  Future<List<RewriteRule>> fetchRewriteRules() async {
    return (await fetchRewriteRulesOrNull()) ?? const [];
  }

  Future<String?> saveRewriteRules(List<RewriteRule> rules) async {
    try {
      final (code, body) = await _request(
        'PUT',
        '/api/rules',
        jsonBody: rules.map((e) => e.toJson()).toList(),
      );
      if (code == 200) return null;
      return body.trim().isEmpty ? '保存失败 (HTTP $code)' : body.trim();
    } catch (e) {
      return '网络异常：$e';
    }
  }

  // ---- M3：断点拦截 ----

  Future<BreakpointStoreData?> fetchBreakpointsOrNull() async {
    try {
      final (code, body) = await _request('GET', '/api/breakpoints');
      if (code != 200) return null;
      return BreakpointStoreData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<BreakpointStoreData> fetchBreakpoints() async {
    return (await fetchBreakpointsOrNull()) ?? BreakpointStoreData();
  }

  Future<String?> saveBreakpoints(BreakpointStoreData data) async {
    try {
      final (code, body) = await _request(
        'PUT',
        '/api/breakpoints',
        jsonBody: data.toJson(),
      );
      if (code == 200) return null;
      return body.trim().isEmpty ? '保存失败 (HTTP $code)' : body.trim();
    } catch (e) {
      return '网络异常：$e';
    }
  }

  Future<List<PendingBreakpointItem>> fetchPendingBreakpoints() async {
    final (code, body) = await _request('GET', '/api/breakpoints/pending');
    if (code != 200) return const [];
    final m = jsonDecode(body) as Map<String, dynamic>;
    final raw = (m['pending'] as List?) ?? const [];
    return raw
        .whereType<Map<String, dynamic>>()
        .map(PendingBreakpointItem.fromJson)
        .toList();
  }

  Future<String?> resolveBreakpoint(
    String id, {
    required String action, // resume | abort
    bool noEdits = false,
    String? method,
    String? url,
    List<List<String>>? reqHeaders,
    String? reqBody,
    int? statusCode,
    String? statusText,
    List<List<String>>? respHeaders,
    String? respBody,
  }) async {
    final payload = <String, dynamic>{
      'action': action,
      if (noEdits) 'noEdits': true,
      'method': ?method,
      'url': ?url,
      'reqHeaders': ?reqHeaders,
      'reqBody': ?reqBody,
      'statusCode': ?statusCode,
      'statusText': ?statusText,
      'respHeaders': ?respHeaders,
      'respBody': ?respBody,
    };
    final (code, body) = await _request(
      'POST',
      '/api/breakpoints/resolve?id=${Uri.encodeQueryComponent(id)}',
      jsonBody: payload,
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['message'] ?? body).toString();
    } catch (_) {
      return body.trim().isEmpty ? '处理失败 (HTTP $code)' : body.trim();
    }
  }

  Future<String?> extendBreakpoint(String id) async {
    final (code, body) = await _request(
      'POST',
      '/api/breakpoints/extend?id=${Uri.encodeQueryComponent(id)}',
      jsonBody: const <String, dynamic>{},
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['message'] ?? body).toString();
    } catch (_) {
      return '延长失败 (HTTP $code)';
    }
  }

  Future<int> fetchBreakpointTimeout() async {
    final (code, body) = await _request('GET', '/api/breakpoints/timeout');
    if (code != 200) return 0;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['timeoutSec'] as num?)?.toInt() ?? 0;
    } catch (_) {
      return 0;
    }
  }

  Future<String?> saveBreakpointTimeout(int timeoutSec) async {
    final (code, body) = await _request(
      'PUT',
      '/api/breakpoints/timeout',
      jsonBody: {'timeoutSec': timeoutSec},
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['error'] ?? m['message'] ?? body).toString();
    } catch (_) {
      return body.trim().isEmpty ? '保存超时失败 (HTTP $code)' : body.trim();
    }
  }

  Future<String?> uploadPendingBreakpointBody({
    required String id,
    required String side, // req | resp
    required String base64Data,
    String filename = '',
    String contentType = '',
  }) async {
    final (code, body) = await _request(
      'POST',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=-1',
      jsonBody: {
        'data': base64Data,
        'filename': filename,
        'contentType': contentType,
      },
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['message'] ?? m['error'] ?? body).toString();
    } catch (_) {
      return body.trim().isEmpty ? '替换文件失败 (HTTP $code)' : body.trim();
    }
  }

  Future<String?> clearPendingBreakpointBody({
    required String id,
    required String side,
  }) async {
    final (code, body) = await _request(
      'DELETE',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=-1',
      jsonBody: const <String, dynamic>{},
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['message'] ?? body).toString();
    } catch (_) {
      return '撤销替换失败 (HTTP $code)';
    }
  }

  Future<String?> fetchPendingBreakpointBodyText({
    required String id,
    required String side,
  }) async {
    final (code, body) = await _request(
      'GET',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=-1&as=text',
    );
    if (code == 200) return body;
    return null;
  }

  // ---- M3：网关 ----

  Future<GatewayConfigData?> fetchGatewayOrNull() async {
    try {
      final (code, body) = await _request('GET', '/api/gateway');
      if (code != 200) return null;
      return GatewayConfigData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<GatewayConfigData> fetchGateway() async {
    return (await fetchGatewayOrNull()) ?? GatewayConfigData();
  }

  Future<String?> saveGateway(GatewayConfigData cfg) async {
    try {
      final (code, body) = await _request(
        'PUT',
        '/api/gateway',
        jsonBody: cfg.toJson(),
      );
      if (code == 200) return null;
      return body.trim().isEmpty ? '保存失败 (HTTP $code)' : body.trim();
    } catch (e) {
      return '网络异常：$e';
    }
  }

  // ---- M3：网速限制 ----

  Future<ThrottleConfigData?> fetchThrottleOrNull() async {
    try {
      final (code, body) = await _request('GET', '/api/throttle');
      if (code != 200) return null;
      return ThrottleConfigData.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<ThrottleConfigData> fetchThrottle() async {
    return (await fetchThrottleOrNull()) ?? ThrottleConfigData();
  }

  Future<List<ThrottlePresetItem>> fetchThrottlePresets() async {
    final (code, body) = await _request('GET', '/api/throttle/presets');
    if (code != 200) return const [];
    final m = jsonDecode(body) as Map<String, dynamic>;
    final raw = (m['presets'] as List?) ?? const [];
    return raw
        .whereType<Map<String, dynamic>>()
        .map(ThrottlePresetItem.fromJson)
        .toList();
  }

  Future<String?> saveThrottle(ThrottleConfigData cfg) async {
    try {
      final (code, body) = await _request(
        'PUT',
        '/api/throttle',
        jsonBody: cfg.toJson(),
      );
      if (code == 200) return null;
      try {
        final m = jsonDecode(body) as Map<String, dynamic>;
        return (m['message'] ?? body).toString();
      } catch (_) {
        return body.trim().isEmpty ? '保存失败 (HTTP $code)' : body.trim();
      }
    } catch (e) {
      return '网络异常：$e';
    }
  }

  /// 订阅内核 SSE 流（/api/flows/stream），带断线自动退避重连；
  /// 重连成功时通过 onReconnected 通知调用方用快照校准断线期间遗漏的流量。
  Stream<FlowItem> watchFlows({void Function()? onReconnected}) {
    late StreamController<FlowItem> ctrl;
    var cancelled = false;
    var connectedOnce = false;
    HttpClient? sseClient;

    Future<void> runLoop() async {
      while (!cancelled) {
        try {
          sseClient = HttpClient()
            ..connectionTimeout = const Duration(seconds: 5)
            ..findProxy = (_) => 'DIRECT';
          final uri = Uri.parse('$baseUrl/api/flows/stream');
          final req = await sseClient!.getUrl(uri);
          req.headers.set(HttpHeaders.acceptHeader, 'text/event-stream');
          final resp = await req.close();
          if (resp.statusCode == 200) {
            if (connectedOnce) {
              onReconnected?.call();
            } else {
              connectedOnce = true;
            }
            final lines = resp
                .transform(utf8.decoder)
                .transform(const LineSplitter());
            await for (final line in lines) {
              if (cancelled) break;
              if (!line.startsWith('data:')) continue;
              final payload = line.substring(5).trim();
              if (payload.isEmpty || payload == '[DONE]') continue;
              try {
                final decoded = jsonDecode(payload);
                if (decoded is Map<String, dynamic> &&
                    decoded['id'] != null &&
                    decoded['id'].toString().isNotEmpty) {
                  ctrl.add(FlowItem.fromJson(decoded));
                }
              } catch (_) {}
            }
          }
        } catch (_) {
          // 内核尚未就绪或短暂断开，稍后重试
        } finally {
          sseClient?.close(force: true);
          sseClient = null;
        }
        if (!cancelled) {
          await Future<void>.delayed(const Duration(seconds: 2));
        }
      }
    }

    ctrl = StreamController<FlowItem>(
      onListen: () {
        runLoop();
      },
      onCancel: () {
        cancelled = true;
        sseClient?.close(force: true);
      },
    );
    return ctrl.stream;
  }

  static String buildCurl(FlowItem f) {
    final buf = StringBuffer('curl');
    if (f.method.isNotEmpty && f.method.toUpperCase() != 'GET') {
      buf.write(' -X ${f.method.toUpperCase()}');
    }
    buf.write(" '${f.url.replaceAll("'", "'\\''")}'");
    for (final h in f.reqHeaders) {
      final k = h[0];
      final v = h[1];
      final kl = k.toLowerCase();
      if (kl == 'host' || kl == 'content-length') continue;
      final esc = '$k: $v'.replaceAll("'", "'\\''");
      buf.write(" \\\n  -H '$esc'");
    }
    if (f.reqBody.isNotEmpty) {
      final escBody = f.reqBody.replaceAll("'", "'\\''");
      buf.write(" \\\n  --data-raw '$escBody'");
    }
    return buf.toString();
  }
}
