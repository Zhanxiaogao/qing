import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import '../state/locale_controller.dart';

class FlowEarlyHint {
  final int code;
  final String status;
  final List<List<String>> headers;

  const FlowEarlyHint({
    required this.code,
    this.status = '',
    this.headers = const [],
  });

  factory FlowEarlyHint.fromJson(Map<String, dynamic> j) {
    final raw = (j['headers'] as List?) ?? const [];
    return FlowEarlyHint(
      code: (j['code'] as num?)?.toInt() ?? 103,
      status: (j['status'] ?? '').toString(),
      headers: raw
          .whereType<List>()
          .map((p) => [
                p.isNotEmpty ? p[0].toString() : '',
                p.length > 1 ? p[1].toString() : '',
              ])
          .toList(),
    );
  }
}

class FlowInterceptorHit {
  final String kind;
  final String id;
  final String name;
  final int count;
  final int reqCount;
  final int respCount;

  const FlowInterceptorHit({
    required this.kind,
    this.id = '',
    this.name = '',
    this.count = 0,
    this.reqCount = 0,
    this.respCount = 0,
  });

  factory FlowInterceptorHit.fromJson(Map<String, dynamic> j) =>
      FlowInterceptorHit(
        kind: (j['kind'] ?? '').toString(),
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        count: (j['count'] as num?)?.toInt() ?? 0,
        reqCount: (j['reqCount'] as num?)?.toInt() ?? 0,
        respCount: (j['respCount'] as num?)?.toInt() ?? 0,
      );
}

class FlowCertInfo {
  final String subject;
  final String issuer;
  final String commonName;
  final String organization;
  final String issuerCommonName;
  final String serialNumber;
  final String notBefore;
  final String notAfter;
  final String fingerprintSha256;
  final List<String> dnsNames;

  const FlowCertInfo({
    this.subject = '',
    this.issuer = '',
    this.commonName = '',
    this.organization = '',
    this.issuerCommonName = '',
    this.serialNumber = '',
    this.notBefore = '',
    this.notAfter = '',
    this.fingerprintSha256 = '',
    this.dnsNames = const [],
  });

  factory FlowCertInfo.fromJson(Map<String, dynamic> j) => FlowCertInfo(
        subject: (j['subject'] ?? '').toString(),
        issuer: (j['issuer'] ?? '').toString(),
        commonName: (j['commonName'] ?? '').toString(),
        organization: (j['organization'] ?? '').toString(),
        issuerCommonName: (j['issuerCommonName'] ?? '').toString(),
        serialNumber: (j['serialNumber'] ?? '').toString(),
        notBefore: (j['notBefore'] ?? '').toString(),
        notAfter: (j['notAfter'] ?? '').toString(),
        fingerprintSha256: (j['fingerprintSha256'] ?? '').toString(),
        dnsNames: ((j['dnsNames'] as List?) ?? const [])
            .map((e) => e.toString())
            .where((e) => e.isNotEmpty)
            .toList(),
      );
}

class FlowTlsInfo {
  final String version;
  final String cipherSuite;
  final String serverName;
  final String alpn;
  final int chainLen;
  final String handshakeError;
  final String certWarning;
  final FlowCertInfo? serverCert;
  final FlowCertInfo? clientCert;

  const FlowTlsInfo({
    this.version = '',
    this.cipherSuite = '',
    this.serverName = '',
    this.alpn = '',
    this.chainLen = 0,
    this.handshakeError = '',
    this.certWarning = '',
    this.serverCert,
    this.clientCert,
  });

  factory FlowTlsInfo.fromJson(Map<String, dynamic> j) => FlowTlsInfo(
        version: (j['version'] ?? '').toString(),
        cipherSuite: (j['cipherSuite'] ?? '').toString(),
        serverName: (j['serverName'] ?? '').toString(),
        alpn: (j['alpn'] ?? '').toString(),
        chainLen: (j['chainLen'] as num?)?.toInt() ?? 0,
        handshakeError: (j['handshakeError'] ?? '').toString(),
        certWarning: (j['certWarning'] ?? '').toString(),
        serverCert: j['serverCert'] is Map<String, dynamic>
            ? FlowCertInfo.fromJson(j['serverCert'] as Map<String, dynamic>)
            : null,
        clientCert: j['clientCert'] is Map<String, dynamic>
            ? FlowCertInfo.fromJson(j['clientCert'] as Map<String, dynamic>)
            : null,
      );
}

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

  // 元数据与流类型（对齐桌面端列表与详情）
  final String highlight; // '' | red | yellow | green | blue | teal | strike
  final bool read;
  final String remark;
  final bool isWebSocket;
  final bool wsClosed;
  final bool isSSE;
  final int sseCount;
  final String gatewayAction;
  final String gatewayRule;
  final List<String> interceptors;
  final List<FlowInterceptorHit> interceptorHits;
  final List<String> notes;

  // 详情字段（仅 /api/flow/{id} 或导入/历史详情填充）
  final List<List<String>> reqHeaders;
  final List<List<String>> respHeaders;
  final List<List<String>> reqTrailers;
  final List<List<String>> respTrailers;
  final List<FlowEarlyHint> earlyHints;
  final String reqBody;
  final String respBody;
  final String reqBodyBase64;
  final String reqBodyRaw;
  final bool reqTruncated;
  final bool respTruncated;
  final bool bodyLite;
  final bool reqBodyLite;
  final bool respBodyLite;
  final String respBodyBase64;
  final String serverIP;
  final int serverPort;
  final String clientIP;
  final int clientPort;
  final int streamId;
  final int connId;
  final int reqStartMs;
  final int reqEndMs;
  final int respStartMs;
  final int respEndMs;
  final int reqBodySize;
  final int respBodySize;
  final int reqHeadersSize;
  final int respHeadersSize;
  final int totalSize;
  final FlowTlsInfo? tls;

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
    this.highlight = '',
    this.read = false,
    this.remark = '',
    this.isWebSocket = false,
    this.wsClosed = false,
    this.isSSE = false,
    this.sseCount = 0,
    this.gatewayAction = '',
    this.gatewayRule = '',
    this.interceptors = const [],
    this.interceptorHits = const [],
    this.notes = const [],
    this.reqHeaders = const [],
    this.respHeaders = const [],
    this.reqTrailers = const [],
    this.respTrailers = const [],
    this.earlyHints = const [],
    this.reqBody = '',
    this.respBody = '',
    this.reqBodyBase64 = '',
    this.reqBodyRaw = '',
    this.reqTruncated = false,
    this.respTruncated = false,
    this.bodyLite = false,
    this.reqBodyLite = false,
    this.respBodyLite = false,
    this.respBodyBase64 = '',
    this.serverIP = '',
    this.serverPort = 0,
    this.clientIP = '',
    this.clientPort = 0,
    this.streamId = 0,
    this.connId = 0,
    this.reqStartMs = 0,
    this.reqEndMs = 0,
    this.respStartMs = 0,
    this.respEndMs = 0,
    this.reqBodySize = 0,
    this.respBodySize = 0,
    this.reqHeadersSize = 0,
    this.respHeadersSize = 0,
    this.totalSize = 0,
    this.tls,
  });

  bool get isHttps =>
      scheme.toLowerCase() == 'https' || scheme.toLowerCase() == 'wss';

  bool get hasInterceptors =>
      rewritten ||
      gatewayAction.isNotEmpty ||
      interceptors.isNotEmpty ||
      interceptorHits.any((e) => e.count > 0);

  /// 优先返回原始二进制/编码请求体（multipart 为 reqBodyBase64，其余非 UTF-8/压缩体为 reqBodyRaw）。
  String get effectiveReqBodyBase64 =>
      reqBodyBase64.isNotEmpty ? reqBodyBase64 : reqBodyRaw;

  FlowItem copyWith({
    String? highlight,
    bool? read,
    String? remark,
    String? reqBody,
    String? respBody,
    bool? reqBodyLite,
    bool? respBodyLite,
    bool? reqTruncated,
    bool? respTruncated,
    bool? wsClosed,
    int? sseCount,
  }) {
    return FlowItem(
      id: id,
      method: method,
      scheme: scheme,
      host: host,
      path: path,
      url: url,
      statusCode: statusCode,
      statusText: statusText,
      reqSize: reqSize,
      respSize: respSize,
      durationMs: durationMs,
      time: time,
      protocol: protocol,
      respContentType: respContentType,
      reqContentType: reqContentType,
      appPackage: appPackage,
      appName: appName,
      error: error,
      tunnel: tunnel,
      pending: pending,
      replayed: replayed,
      rewritten: rewritten,
      highlight: highlight ?? this.highlight,
      read: read ?? this.read,
      remark: remark ?? this.remark,
      isWebSocket: isWebSocket,
      wsClosed: wsClosed ?? this.wsClosed,
      isSSE: isSSE,
      sseCount: sseCount ?? this.sseCount,
      gatewayAction: gatewayAction,
      gatewayRule: gatewayRule,
      interceptors: interceptors,
      interceptorHits: interceptorHits,
      notes: notes,
      reqHeaders: reqHeaders,
      respHeaders: respHeaders,
      reqTrailers: reqTrailers,
      respTrailers: respTrailers,
      earlyHints: earlyHints,
      reqBody: reqBody ?? this.reqBody,
      respBody: respBody ?? this.respBody,
      reqBodyBase64: reqBodyBase64,
      reqBodyRaw: reqBodyRaw,
      reqTruncated: reqTruncated ?? this.reqTruncated,
      respTruncated: respTruncated ?? this.respTruncated,
      bodyLite: (reqBodyLite ?? this.reqBodyLite) ||
          (respBodyLite ?? this.respBodyLite),
      reqBodyLite: reqBodyLite ?? this.reqBodyLite,
      respBodyLite: respBodyLite ?? this.respBodyLite,
      respBodyBase64: respBodyBase64,
      serverIP: serverIP,
      serverPort: serverPort,
      clientIP: clientIP,
      clientPort: clientPort,
      streamId: streamId,
      connId: connId,
      reqStartMs: reqStartMs,
      reqEndMs: reqEndMs,
      respStartMs: respStartMs,
      respEndMs: respEndMs,
      reqBodySize: reqBodySize,
      respBodySize: respBodySize,
      reqHeadersSize: reqHeadersSize,
      respHeadersSize: respHeadersSize,
      totalSize: totalSize,
      tls: tls,
    );
  }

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

    final itcs = ((j['interceptors'] as List?) ?? const [])
        .map((e) => e.toString())
        .where((e) => e.isNotEmpty)
        .toList();
    final hits = ((j['interceptorHits'] as List?) ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(FlowInterceptorHit.fromJson)
        .toList();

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
      replayed: j['replayed'] == true || j['replay'] == true,
      rewritten: j['rewritten'] == true ||
          j['modified'] == true ||
          itcs.contains('rewrite'),
      highlight: (j['highlight'] ?? '').toString(),
      read: j['read'] == true,
      remark: (j['remark'] ?? '').toString(),
      isWebSocket: j['isWebSocket'] == true ||
          (j['scheme'] ?? '').toString().toLowerCase() == 'ws' ||
          (j['scheme'] ?? '').toString().toLowerCase() == 'wss',
      wsClosed: j['wsClosed'] == true,
      isSSE: j['isSSE'] == true ||
          (j['respContentType'] ?? '')
              .toString()
              .toLowerCase()
              .contains('text/event-stream'),
      sseCount: (j['sseCount'] as num?)?.toInt() ?? 0,
      gatewayAction: (j['gatewayAction'] ?? '').toString(),
      gatewayRule: (j['gatewayRule'] ?? '').toString(),
      interceptors: itcs,
      interceptorHits: hits,
      notes: ((j['notes'] as List?) ?? const [])
          .map((e) => e.toString())
          .where((e) => e.isNotEmpty)
          .toList(),
      reqHeaders: parseHeaders(j['reqHeaders']),
      respHeaders: parseHeaders(j['respHeaders']),
      reqTrailers: parseHeaders(j['reqTrailers']),
      respTrailers: parseHeaders(j['respTrailers']),
      earlyHints: ((j['earlyHints'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(FlowEarlyHint.fromJson)
          .toList(),
      reqBody: (j['reqBody'] ?? '').toString(),
      respBody: (j['respBody'] ?? '').toString(),
      reqBodyBase64: (j['reqBodyBase64'] ?? '').toString(),
      reqBodyRaw: (j['reqBodyRaw'] ?? '').toString(),
      reqTruncated: j['reqTruncated'] == true,
      respTruncated: j['respTruncated'] == true,
      bodyLite: j['bodyLite'] == true,
      reqBodyLite: j['reqBodyLite'] == true,
      respBodyLite: j['respBodyLite'] == true,
      respBodyBase64: (j['respBodyBase64'] ?? '').toString(),
      serverIP: (j['serverIP'] ?? '').toString(),
      serverPort: (j['serverPort'] as num?)?.toInt() ?? 0,
      clientIP: (j['clientIP'] ?? '').toString(),
      clientPort: (j['clientPort'] as num?)?.toInt() ?? 0,
      streamId: (j['streamId'] as num?)?.toInt() ?? 0,
      connId: (j['connId'] as num?)?.toInt() ?? 0,
      reqStartMs: (j['reqStartMs'] as num?)?.toInt() ?? 0,
      reqEndMs: (j['reqEndMs'] as num?)?.toInt() ?? 0,
      respStartMs: (j['respStartMs'] as num?)?.toInt() ?? 0,
      respEndMs: (j['respEndMs'] as num?)?.toInt() ?? 0,
      reqBodySize: (j['reqBodySize'] as num?)?.toInt() ?? 0,
      respBodySize: (j['respBodySize'] as num?)?.toInt() ?? 0,
      reqHeadersSize: (j['reqHeadersSize'] as num?)?.toInt() ?? 0,
      respHeadersSize: (j['respHeadersSize'] as num?)?.toInt() ?? 0,
      totalSize: (j['totalSize'] as num?)?.toInt() ?? 0,
      tls: j['tls'] is Map<String, dynamic>
          ? FlowTlsInfo.fromJson(j['tls'] as Map<String, dynamic>)
          : null,
    );
  }
}

class FlowSearchResult {
  final List<String> ids;
  final int total;
  final int scanned;
  final bool truncated;
  final String error;

  const FlowSearchResult({
    this.ids = const [],
    this.total = 0,
    this.scanned = 0,
    this.truncated = false,
    this.error = '',
  });
}

class WsMessageItem {
  final int seq;
  final String dir; // up | down
  final String kind; // text | binary | ping | pong | close
  final int opcode;
  final int size;
  final String text;
  final String rawB64;
  final int closeCode;
  final String closeReason;
  final bool trunc;
  final int ts;
  final bool injected;
  final bool dropped;
  final bool zipped;
  final bool opaque;
  final bool held;

  const WsMessageItem({
    required this.seq,
    required this.dir,
    required this.kind,
    this.opcode = 0,
    this.size = 0,
    this.text = '',
    this.rawB64 = '',
    this.closeCode = 0,
    this.closeReason = '',
    this.trunc = false,
    this.ts = 0,
    this.injected = false,
    this.dropped = false,
    this.zipped = false,
    this.opaque = false,
    this.held = false,
  });

  bool get isControl => kind == 'ping' || kind == 'pong' || kind == 'close';
  bool get isHeartbeat => kind == 'ping' || kind == 'pong';
  bool get isOutbound => dir == 'up';

  factory WsMessageItem.fromJson(Map<String, dynamic> j) => WsMessageItem(
        seq: (j['seq'] as num?)?.toInt() ?? 0,
        dir: (j['dir'] ?? 'down').toString(),
        kind: (j['kind'] ?? 'text').toString(),
        opcode: (j['opcode'] as num?)?.toInt() ?? 0,
        size: (j['size'] as num?)?.toInt() ?? 0,
        text: (j['text'] ?? '').toString(),
        rawB64: (j['rawB64'] ?? '').toString(),
        closeCode: (j['closeCode'] as num?)?.toInt() ?? 0,
        closeReason: (j['closeReason'] ?? '').toString(),
        trunc: j['trunc'] == true,
        ts: (j['ts'] as num?)?.toInt() ?? 0,
        injected: j['injected'] == true,
        dropped: j['dropped'] == true,
        zipped: j['zipped'] == true,
        opaque: j['opaque'] == true,
        held: j['held'] == true,
      );
}

class WsHoldItem {
  final int id;
  final int seq;
  final String dir;
  final String kind;
  final int opcode;
  final int size;
  final String text;
  final String rawB64;
  final bool trunc;
  final int deadline;

  const WsHoldItem({
    required this.id,
    this.seq = 0,
    this.dir = 'up',
    this.kind = 'text',
    this.opcode = 1,
    this.size = 0,
    this.text = '',
    this.rawB64 = '',
    this.trunc = false,
    this.deadline = 0,
  });

  factory WsHoldItem.fromJson(Map<String, dynamic> j) => WsHoldItem(
        id: (j['id'] as num?)?.toInt() ?? 0,
        seq: (j['seq'] as num?)?.toInt() ?? 0,
        dir: (j['dir'] ?? 'up').toString(),
        kind: (j['kind'] ?? 'text').toString(),
        opcode: (j['opcode'] as num?)?.toInt() ?? 1,
        size: (j['size'] as num?)?.toInt() ?? 0,
        text: (j['text'] ?? '').toString(),
        rawB64: (j['rawB64'] ?? '').toString(),
        trunc: j['trunc'] == true,
        deadline: (j['deadline'] as num?)?.toInt() ?? 0,
      );
}

class WsSnapshot {
  final List<WsMessageItem> messages;
  final bool open;
  final int total;
  final int dropped;
  final List<WsHoldItem> holds;
  final Map<String, dynamic> state;

  const WsSnapshot({
    this.messages = const [],
    this.open = false,
    this.total = 0,
    this.dropped = 0,
    this.holds = const [],
    this.state = const {},
  });

  factory WsSnapshot.fromJson(Map<String, dynamic> j) => WsSnapshot(
        messages: ((j['messages'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(WsMessageItem.fromJson)
            .toList(),
        open: j['open'] == true,
        total: (j['total'] as num?)?.toInt() ?? 0,
        dropped: (j['dropped'] as num?)?.toInt() ?? 0,
        holds: ((j['holds'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(WsHoldItem.fromJson)
            .toList(),
        state: j['state'] is Map<String, dynamic>
            ? j['state'] as Map<String, dynamic>
            : const {},
      );
}

class SseEventItem {
  final int seq;
  final String id;
  final String event;
  final String data;
  final int retry;
  final String comment;
  final int timeMs;
  final int size;

  const SseEventItem({
    required this.seq,
    this.id = '',
    this.event = '',
    this.data = '',
    this.retry = 0,
    this.comment = '',
    this.timeMs = 0,
    this.size = 0,
  });

  factory SseEventItem.fromJson(Map<String, dynamic> j) => SseEventItem(
        seq: (j['seq'] as num?)?.toInt() ?? 0,
        id: (j['id'] ?? '').toString(),
        event: (j['event'] ?? '').toString(),
        data: (j['data'] ?? '').toString(),
        retry: (j['retry'] as num?)?.toInt() ?? 0,
        comment: (j['comment'] ?? '').toString(),
        timeMs: (j['timeMs'] as num?)?.toInt() ?? 0,
        size: (j['size'] as num?)?.toInt() ?? 0,
      );
}

class SseSnapshot {
  final List<SseEventItem> events;
  final bool open;
  final int total;
  final int dropped;

  const SseSnapshot({
    this.events = const [],
    this.open = false,
    this.total = 0,
    this.dropped = 0,
  });

  factory SseSnapshot.fromJson(Map<String, dynamic> j) => SseSnapshot(
        events: ((j['events'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(SseEventItem.fromJson)
            .toList(),
        open: j['open'] == true,
        total: (j['total'] as num?)?.toInt() ?? 0,
        dropped: (j['dropped'] as num?)?.toInt() ?? 0,
      );
}

class ProxyEngineConfig {
  final bool autoDecrypt;
  final int maxFlows;
  final bool stripAltSvc;
  final bool allowLegacyTls;
  final bool h2Enabled;
  final bool antiCache;
  final bool sslInsecure;
  final bool incognito;
  final String storagePath;
  final String effectiveStoragePath;

  const ProxyEngineConfig({
    this.autoDecrypt = true,
    this.maxFlows = 50000,
    this.stripAltSvc = false,
    this.allowLegacyTls = false,
    this.h2Enabled = true,
    this.antiCache = false,
    this.sslInsecure = true,
    this.incognito = false,
    this.storagePath = '',
    this.effectiveStoragePath = '',
  });

  factory ProxyEngineConfig.fromJson(Map<String, dynamic> j) =>
      ProxyEngineConfig(
        autoDecrypt: j['autoDecrypt'] != false,
        maxFlows: (j['maxFlows'] as num?)?.toInt() ?? 50000,
        stripAltSvc: j['stripAltSvc'] == true,
        allowLegacyTls: j['allowLegacyTls'] == true,
        h2Enabled: j['h2Enabled'] != false,
        antiCache: j['anticache'] == true,
        sslInsecure: j['sslInsecure'] != false,
        incognito: j['incognito'] == true,
        storagePath: (j['storagePath'] ?? '').toString(),
        effectiveStoragePath: (j['effectiveStoragePath'] ?? '').toString(),
      );
}

class RestParsedRequest {
  final bool ok;
  final String error;
  final String method;
  final String url;
  final List<List<String>> headers;
  final String body;
  final String bodyMode; // none | json | form | raw
  final Map<String, dynamic>? rawApi;

  const RestParsedRequest({
    required this.ok,
    this.error = '',
    this.method = 'GET',
    this.url = '',
    this.headers = const [],
    this.body = '',
    this.bodyMode = 'none',
    this.rawApi,
  });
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
  String scope; // query | header | body
  // set | replace | remove | jsonSet | jsonRemove | textReplace | formSet | formReplace | formRemove | formJsonSet | formJsonRemove
  String action;
  String field; // formJsonSet / formJsonRemove 外层表单字段名
  String key; // 参数名 / Header 名 / 表单字段名 / JSON 路径
  String value; // set 目标值 / remove 可选条件值 / jsonSet 值文本
  String valueType; // string | number | boolean | null | json
  bool createMissing; // jsonSet / formJsonSet：父对象存在时缺失字段是否自动新增
  String pattern; // replace / textReplace / formReplace 匹配串
  String replace; // replace / textReplace / formReplace 替换串
  bool regex; // 启用正则 .*
  bool caseSensitive; // 区分大小写 Aa
  bool enabled;

  RewriteModifyOp({
    this.scope = 'body',
    this.action = 'jsonSet',
    this.field = '',
    this.key = '',
    this.value = '',
    this.valueType = 'string',
    this.createMissing = true,
    this.pattern = '',
    this.replace = '',
    this.regex = false,
    this.caseSensitive = false,
    this.enabled = true,
  });

  factory RewriteModifyOp.blankForScope(String scope, {String? action}) {
    if (scope == 'body') {
      final act = action ?? 'jsonSet';
      final isJsonVal = act == 'jsonSet' || act == 'formJsonSet';
      return RewriteModifyOp(
        scope: 'body',
        action: act,
        valueType: isJsonVal ? 'string' : '',
        createMissing: true,
        enabled: true,
      );
    }
    return RewriteModifyOp(
      scope: scope,
      action: action ?? 'set',
      valueType: '',
      createMissing: true,
      enabled: true,
    );
  }

  RewriteModifyOp copy() => RewriteModifyOp(
        scope: scope,
        action: action,
        field: field,
        key: key,
        value: value,
        valueType: valueType,
        createMissing: createMissing,
        pattern: pattern,
        replace: replace,
        regex: regex,
        caseSensitive: caseSensitive,
        enabled: enabled,
      );

  bool get isBlank {
    final f = field.trim();
    final k = key.trim();
    final v = value.trim();
    final p = pattern.trim();
    final r = replace.trim();
    if (scope == 'body' && (action == 'jsonSet' || action == 'formJsonSet')) {
      return f.isEmpty &&
          k.isEmpty &&
          v.isEmpty &&
          (valueType.isEmpty || valueType == 'string');
    }
    return f.isEmpty && k.isEmpty && v.isEmpty && p.isEmpty && r.isEmpty;
  }

  String get summaryText {
    final flags = '${regex ? ' .*' : ''}${caseSensitive ? ' Aa' : ''}';
    if (scope == 'query') {
      if (action == 'set') return LocaleController.currentL10n.rewriteModSetParam(key, value);
      if (action == 'replace') {
        return LocaleController.currentL10n.rewriteModReplaceParam(key.isNotEmpty ? '$key: ' : '', pattern, replace, flags);
      }
      if (action == 'remove') {
        return LocaleController.currentL10n.rewriteModRemoveParam(key, value.isNotEmpty ? '=$value' : '');
      }
    } else if (scope == 'header') {
      if (action == 'set') return LocaleController.currentL10n.rewriteModSetHeader(key, value);
      if (action == 'replace') {
        return LocaleController.currentL10n.rewriteModReplaceHeader(key, pattern, replace, flags);
      }
      if (action == 'remove') {
        return LocaleController.currentL10n.rewriteModRemoveHeader(key, value.isNotEmpty ? ': $value' : '');
      }
    } else if (scope == 'body') {
      if (action == 'jsonSet') {
        return 'JSON $key = ${valueType == 'null' ? 'null' : value}';
      }
      if (action == 'jsonRemove') return LocaleController.currentL10n.rewriteModJsonRemove(key);
      if (action == 'formSet') return LocaleController.currentL10n.rewriteModFormSet(key, value);
      if (action == 'formReplace') {
        return LocaleController.currentL10n.rewriteModFormReplace(key, pattern, replace, flags);
      }
      if (action == 'formRemove') {
        return LocaleController.currentL10n.rewriteModFormRemove(key, value.isNotEmpty ? '=$value' : '');
      }
      if (action == 'formJsonSet') {
        return LocaleController.currentL10n.rewriteModFormJsonSet(field, key, valueType == 'null' ? 'null' : value);
      }
      if (action == 'formJsonRemove') {
        return LocaleController.currentL10n.rewriteModFormJsonRemove(field, key);
      }
      if (action == 'textReplace') {
        return LocaleController.currentL10n.rewriteModBodyReplace(pattern, replace, flags);
      }
    }
    return '$scope/$action';
  }

  factory RewriteModifyOp.fromJson(Map<String, dynamic> j) {
    final rawScope = (j['scope'] ?? '').toString().trim();
    final rawAction = (j['action'] ?? '').toString().trim();
    if (rawScope.isNotEmpty && rawAction.isNotEmpty) {
      final isJsonVal = rawAction == 'jsonSet' || rawAction == 'formJsonSet';
      return RewriteModifyOp(
        scope: rawScope,
        action: rawAction,
        field: (j['field'] ?? '').toString(),
        key: (j['key'] ?? '').toString(),
        value: (j['value'] ?? '').toString(),
        valueType: (j['valueType'] ?? (isJsonVal ? 'string' : '')).toString(),
        createMissing: j['createMissing'] != false,
        pattern: (j['pattern'] ?? '').toString(),
        replace: (j['replace'] ?? '').toString(),
        regex: j['regex'] == true,
        caseSensitive: j['caseSensitive'] == true,
        enabled: j['enabled'] != false,
      );
    }
    // 兼容早期手机端保存的 kind 字段，自动迁移到内核标准 scope/action 协议
    final legacyKind = (j['kind'] ?? 'modifyBody').toString();
    final pat = (j['pattern'] ?? '').toString();
    final rep = (j['replace'] ?? '').toString();
    final rx = j['regex'] == true;
    final cs = j['caseSensitive'] == true;
    final en = j['enabled'] != false;

    String splitLeft(String s, String sep) {
      final idx = s.indexOf(sep);
      return idx >= 0 ? s.substring(0, idx).trim() : s.trim();
    }

    String splitRight(String s, String sep) {
      final idx = s.indexOf(sep);
      return idx >= 0 ? s.substring(idx + sep.length).trim() : '';
    }

    switch (legacyKind) {
      case 'addQuery':
        return RewriteModifyOp(
          scope: 'query',
          action: 'set',
          key: splitLeft(pat, '='),
          value: splitRight(pat, '='),
          enabled: en,
        );
      case 'modifyQuery':
        return RewriteModifyOp(
          scope: 'query',
          action: 'replace',
          pattern: pat,
          replace: rep,
          regex: rx,
          caseSensitive: cs,
          enabled: en,
        );
      case 'removeQuery':
        return RewriteModifyOp(
          scope: 'query',
          action: 'remove',
          key: splitLeft(pat, '='),
          value: splitRight(pat, '='),
          enabled: en,
        );
      case 'addHeader':
        return RewriteModifyOp(
          scope: 'header',
          action: 'set',
          key: pat.trim(),
          value: rep,
          enabled: en,
        );
      case 'modifyHeader':
        final hk = splitLeft(pat, ':');
        final oldVal = splitRight(pat, ':');
        if (oldVal.isEmpty) {
          return RewriteModifyOp(
            scope: 'header',
            action: 'set',
            key: hk,
            value: rep,
            enabled: en,
          );
        }
        return RewriteModifyOp(
          scope: 'header',
          action: 'replace',
          key: hk,
          pattern: oldVal,
          replace: rep,
          regex: rx,
          caseSensitive: cs,
          enabled: en,
        );
      case 'removeHeader':
        return RewriteModifyOp(
          scope: 'header',
          action: 'remove',
          key: splitLeft(pat, ':'),
          value: splitRight(pat, ':'),
          enabled: en,
        );
      default:
        return RewriteModifyOp(
          scope: 'body',
          action: 'textReplace',
          pattern: pat,
          replace: rep,
          regex: rx,
          caseSensitive: cs,
          enabled: en,
        );
    }
  }

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'scope': scope,
      'action': action,
      'enabled': enabled,
    };
    if (field.trim().isNotEmpty &&
        (action == 'formJsonSet' || action == 'formJsonRemove')) {
      out['field'] = field.trim();
    }
    if (key.trim().isNotEmpty) out['key'] = key.trim();
    if (action == 'set' ||
        action == 'remove' ||
        action == 'formSet' ||
        action == 'formRemove') {
      if (value.isNotEmpty) out['value'] = value;
    } else if (action == 'jsonSet' || action == 'formJsonSet') {
      final vt = valueType.isEmpty ? 'string' : valueType;
      out['valueType'] = vt;
      out['createMissing'] = createMissing;
      if (vt != 'null') {
        out['value'] = value;
      }
    } else if (action == 'replace' ||
        action == 'textReplace' ||
        action == 'formReplace') {
      if (pattern.isNotEmpty) out['pattern'] = pattern;
      if (replace.isNotEmpty) out['replace'] = replace;
      if (regex) out['regex'] = true;
      if (caseSensitive) out['caseSensitive'] = true;
    }
    return out;
  }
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
  bool? queryOn;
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
    this.queryOn,
    this.headersOn,
    this.bodyOn,
    this.mods = const [],
    this.folder = '',
    this.extra = const {},
  });

  RewriteRule deepCopy({String? newId, String? newName}) {
    final map = toJson();
    final copied = RewriteRule.fromJson(jsonDecode(jsonEncode(map)) as Map<String, dynamic>);
    if (newId != null) copied.id = newId;
    if (newName != null) copied.name = newName;
    return copied;
  }

  String get effectiveType {
    if (type.isNotEmpty) return type;
    if (target == 'url' && kind == 'request') return 'redirect';
    return '';
  }

  String get typeBadgeLabel => switch (type) {
        'replaceRequest' => LocaleController.currentL10n.rewriteTypeReplaceReq,
        'replaceResponse' => LocaleController.currentL10n.rewriteTypeReplaceResp,
        'redirect' => LocaleController.currentL10n.rewriteTypeRedirect,
        'modifyRequest' => LocaleController.currentL10n.rewriteTypeModifyReq,
        'modifyResponse' => LocaleController.currentL10n.rewriteTypeModifyResp,
        _ => kind == 'request' ? LocaleController.currentL10n.rewriteTypeLegacyReq : LocaleController.currentL10n.rewriteTypeLegacyResp,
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
      queryOn: j['queryOn'] is bool ? j['queryOn'] as bool : null,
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
    if (queryOn != null) {
      out['queryOn'] = queryOn;
    } else {
      out.remove('queryOn');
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
    if (filter.trim().isNotEmpty) return LocaleController.currentL10n.rewriteFilterSummary(filter);
    final m = method.isEmpty ? 'ANY' : method;
    final mt = matchType.isNotEmpty && matchType != 'any' ? '[$matchType] ' : '';
    return '$m $mt$urlPattern';
  }

  static bool _partActive(bool? flag, String value) {
    if (flag != null) return flag;
    return value.trim().isNotEmpty;
  }

  bool isModScopeActive(String scope) {
    final flag = switch (scope) {
      'query' => queryOn,
      'header' => headersOn,
      'body' => bodyOn,
      _ => null,
    };
    if (flag != null) return flag;
    return mods.any((m) => m.enabled && m.scope == scope && !m.isBlank);
  }

  String get summaryText {
    if (type == 'redirect') {
      final ex = redirectExclude.isNotEmpty ? LocaleController.currentL10n.rewriteSumExclude(redirectExclude) : '';
      final ph = preserveHost ? LocaleController.currentL10n.rewriteSumPreserveHost : '';
      return LocaleController.currentL10n.rewriteSumRedirect(redirectTo, ph, ex);
    }
    if (type == 'replaceRequest') {
      final parts = <String>[];
      if (_partActive(statusOn, '$reqMethod$reqPath')) {
        final line = '${reqMethod.isEmpty ? '' : '$reqMethod '}$reqPath'.trim();
        parts.add(LocaleController.currentL10n.rewriteSumReqLine(line.isEmpty ? '—' : line));
      }
      if (_partActive(headersOn, headersValue)) {
        final cnt = headersValue
            .split('\n')
            .where((x) => x.trim().isNotEmpty)
            .length;
        parts.add(cnt > 0 ? LocaleController.currentL10n.rewriteSumReqHeadersCnt(cnt) : LocaleController.currentL10n.rewriteSumReqHeadersClear);
      }
      if (_partActive(bodyOn, bodyValue)) {
        final bt = switch (bodyType) {
          'file' => LocaleController.currentL10n.rewriteSumFileBody,
          'empty' => LocaleController.currentL10n.rewriteSumEmptyBody,
          'dynamic' => LocaleController.currentL10n.rewriteSumDynReqTpl,
          _ => bodyValue.isEmpty ? LocaleController.currentL10n.rewriteSumClearReqBody : LocaleController.currentL10n.rewriteSumReqBodyChars(bodyValue.length),
        };
        parts.add(bt);
      }
      return LocaleController.currentL10n.rewriteSumReplaceReqWrap(parts.isEmpty ? LocaleController.currentL10n.rewriteSumNoEnabledParts : parts.join(' / '));
    }
    if (type == 'replaceResponse') {
      final parts = <String>[];
      if (_partActive(statusOn, statusValue)) {
        parts.add(LocaleController.currentL10n.rewriteSumStatus(statusValue.isEmpty ? '—' : statusValue));
      }
      if (_partActive(headersOn, headersValue)) {
        final cnt = headersValue
            .split('\n')
            .where((x) => x.trim().isNotEmpty)
            .length;
        parts.add(cnt > 0 ? LocaleController.currentL10n.rewriteSumRespHeadersCnt(cnt) : LocaleController.currentL10n.rewriteSumRespHeadersClear);
      }
      if (_partActive(bodyOn, bodyValue)) {
        final bt = switch (bodyType) {
          'file' => LocaleController.currentL10n.rewriteSumLocalFile,
          'empty' => LocaleController.currentL10n.rewriteSumEmptyRespBody,
          'dynamic' => LocaleController.currentL10n.rewriteSumDynRespTpl,
          _ => bodyValue.isEmpty ? LocaleController.currentL10n.rewriteSumClearRespBody : LocaleController.currentL10n.rewriteSumRespBodyChars(bodyValue.length),
        };
        parts.add(bt);
      }
      return LocaleController.currentL10n.rewriteSumReplaceRespWrap(parts.isEmpty ? LocaleController.currentL10n.rewriteSumNoEnabledParts : parts.join(' / '));
    }
    if (type == 'modifyRequest' || type == 'modifyResponse') {
      final activeMods = mods
          .where((m) => m.enabled && !m.isBlank && isModScopeActive(m.scope))
          .toList();
      final label = type == 'modifyRequest' ? LocaleController.currentL10n.rewriteTypeModifyReq : LocaleController.currentL10n.rewriteTypeModifyResp;
      if (activeMods.isEmpty) return LocaleController.currentL10n.rewriteSumModEmpty(label);
      final preview = activeMods.take(2).map((m) => m.summaryText).join(' · ');
      return LocaleController.currentL10n.rewriteSumModCount(label, activeMods.length, preview);
    }
    final side = kind == 'request' ? LocaleController.currentL10n.rewriteSideReq : LocaleController.currentL10n.rewriteSideResp;
    switch (target) {
      case 'header':
        return LocaleController.currentL10n.rewriteSumLegacyHeader(side, op, headerName, op == 'remove' ? '' : ': $value');
      case 'status':
        return LocaleController.currentL10n.rewriteSumLegacyStatus(value);
      case 'url':
        return LocaleController.currentL10n.rewriteSumLegacyUrl(value);
      default:
        return bodyMatch.isEmpty
            ? LocaleController.currentL10n.rewriteSumLegacyOverwriteBody(side)
            : LocaleController.currentL10n.rewriteSumLegacyReplaceBody(side, bodyMatch, bodyReplace);
    }
  }
}

// ---- M3：重写变量助手 & 修改助手模型 ----

class RewriteRecentFlowItem {
  final String id;
  final String method;
  final String url;
  final String path;
  final int statusCode;
  final String contentType;
  final int reqSize;
  final bool matched;

  const RewriteRecentFlowItem({
    required this.id,
    this.method = '',
    this.url = '',
    this.path = '',
    this.statusCode = 0,
    this.contentType = '',
    this.reqSize = 0,
    this.matched = false,
  });

  factory RewriteRecentFlowItem.fromJson(Map<String, dynamic> j) =>
      RewriteRecentFlowItem(
        id: (j['id'] ?? '').toString(),
        method: (j['method'] ?? '').toString(),
        url: (j['url'] ?? '').toString(),
        path: (j['path'] ?? '').toString(),
        statusCode: (j['statusCode'] as num?)?.toInt() ?? 0,
        contentType: (j['contentType'] ?? '').toString(),
        reqSize: (j['reqSize'] as num?)?.toInt() ?? 0,
        matched: j['matched'] == true,
      );
}

class DynamicVarNode {
  final String key;
  final String path;
  final String expr;
  final String listExpr;
  final String scope;
  final String valueType;
  final String preview;
  final String rawValue;
  final String rendered;
  final String renderedList;
  final bool selectable;
  final List<DynamicVarNode> children;

  const DynamicVarNode({
    required this.key,
    required this.path,
    required this.expr,
    this.listExpr = '',
    this.scope = '',
    this.valueType = 'string',
    this.preview = '',
    this.rawValue = '',
    this.rendered = '',
    this.renderedList = '',
    this.selectable = true,
    this.children = const [],
  });

  factory DynamicVarNode.fromJson(Map<String, dynamic> j) => DynamicVarNode(
        key: (j['key'] ?? '').toString(),
        path: (j['path'] ?? '').toString(),
        expr: (j['expr'] ?? '').toString(),
        listExpr: (j['listExpr'] ?? '').toString(),
        scope: (j['scope'] ?? '').toString(),
        valueType: (j['valueType'] ?? 'string').toString(),
        preview: (j['preview'] ?? '').toString(),
        rawValue: (j['rawValue'] ?? '').toString(),
        rendered: (j['rendered'] ?? '').toString(),
        renderedList: (j['renderedList'] ?? '').toString(),
        selectable: j['selectable'] != false,
        children: ((j['children'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(DynamicVarNode.fromJson)
            .toList(),
      );
}

class DynamicVarGroup {
  final String scope;
  final String label;
  final List<DynamicVarNode> nodes;

  const DynamicVarGroup({
    required this.scope,
    required this.label,
    this.nodes = const [],
  });

  factory DynamicVarGroup.fromJson(Map<String, dynamic> j) => DynamicVarGroup(
        scope: (j['scope'] ?? '').toString(),
        label: (j['label'] ?? '').toString(),
        nodes: ((j['nodes'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(DynamicVarNode.fromJson)
            .toList(),
      );
}

class DynamicMatchItem {
  final String key;
  final String path;
  final String expr;
  final String listExpr;
  final String scope;
  final String valueType;
  final String matchKind;
  final String preview;
  final String rawValue;
  final String rendered;
  final String renderedList;
  final int score;

  const DynamicMatchItem({
    required this.key,
    required this.path,
    required this.expr,
    this.listExpr = '',
    this.scope = '',
    this.valueType = 'string',
    this.matchKind = '',
    this.preview = '',
    this.rawValue = '',
    this.rendered = '',
    this.renderedList = '',
    this.score = 0,
  });

  factory DynamicMatchItem.fromJson(Map<String, dynamic> j) => DynamicMatchItem(
        key: (j['key'] ?? '').toString(),
        path: (j['path'] ?? '').toString(),
        expr: (j['expr'] ?? '').toString(),
        listExpr: (j['listExpr'] ?? '').toString(),
        scope: (j['scope'] ?? '').toString(),
        valueType: (j['valueType'] ?? 'string').toString(),
        matchKind: (j['matchKind'] ?? '').toString(),
        preview: (j['preview'] ?? '').toString(),
        rawValue: (j['rawValue'] ?? '').toString(),
        rendered: (j['rendered'] ?? '').toString(),
        renderedList: (j['renderedList'] ?? '').toString(),
        score: (j['score'] as num?)?.toInt() ?? 0,
      );
}

class DynamicInspectResult {
  final bool ok;
  final String error;
  final String detectedFormat;
  final String scopeUsed;
  final String sampleSummary;
  final String sampleRaw;
  final List<DynamicVarGroup> groups;
  final List<DynamicMatchItem> matches;
  final int totalVars;
  final bool truncated;
  final String exprPreview;
  final String exprError;
  final String templatePreview;
  final String templateError;

  const DynamicInspectResult({
    required this.ok,
    this.error = '',
    this.detectedFormat = '',
    this.scopeUsed = 'auto',
    this.sampleSummary = '',
    this.sampleRaw = '',
    this.groups = const [],
    this.matches = const [],
    this.totalVars = 0,
    this.truncated = false,
    this.exprPreview = '',
    this.exprError = '',
    this.templatePreview = '',
    this.templateError = '',
  });

  factory DynamicInspectResult.fromJson(Map<String, dynamic> j) =>
      DynamicInspectResult(
        ok: j['ok'] == true,
        error: (j['error'] ?? '').toString(),
        detectedFormat: (j['detectedFormat'] ?? '').toString(),
        scopeUsed: (j['scopeUsed'] ?? 'auto').toString(),
        sampleSummary: (j['sampleSummary'] ?? '').toString(),
        sampleRaw: (j['sampleRaw'] ?? '').toString(),
        groups: ((j['groups'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(DynamicVarGroup.fromJson)
            .toList(),
        matches: ((j['matches'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(DynamicMatchItem.fromJson)
            .toList(),
        totalVars: (j['totalVars'] as num?)?.toInt() ?? 0,
        truncated: j['truncated'] == true,
        exprPreview: (j['exprPreview'] ?? '').toString(),
        exprError: (j['exprError'] ?? '').toString(),
        templatePreview: (j['templatePreview'] ?? '').toString(),
        templateError: (j['templateError'] ?? '').toString(),
      );
}

class ModifyKVItem {
  final String key;
  final String value;

  const ModifyKVItem({required this.key, required this.value});

  factory ModifyKVItem.fromJson(Map<String, dynamic> j) => ModifyKVItem(
        key: (j['key'] ?? '').toString(),
        value: (j['value'] ?? '').toString(),
      );
}

class ModifyJSONNode {
  final String key;
  final String path;
  final String wildPath;
  final String valueType;
  final String rawValue;
  final String preview;
  final List<ModifyJSONNode> children;

  const ModifyJSONNode({
    required this.key,
    required this.path,
    this.wildPath = '',
    this.valueType = 'string',
    this.rawValue = '',
    this.preview = '',
    this.children = const [],
  });

  factory ModifyJSONNode.fromJson(Map<String, dynamic> j) => ModifyJSONNode(
        key: (j['key'] ?? '').toString(),
        path: (j['path'] ?? '').toString(),
        wildPath: (j['wildPath'] ?? '').toString(),
        valueType: (j['valueType'] ?? 'string').toString(),
        rawValue: (j['rawValue'] ?? '').toString(),
        preview: (j['preview'] ?? '').toString(),
        children: ((j['children'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyJSONNode.fromJson)
            .toList(),
      );
}

class ModifyFormField {
  final int index;
  final String key;
  final String value;
  final String rawValue;
  final bool isJSON;
  final List<ModifyJSONNode> jsonTree;

  const ModifyFormField({
    this.index = 0,
    required this.key,
    required this.value,
    this.rawValue = '',
    this.isJSON = false,
    this.jsonTree = const [],
  });

  factory ModifyFormField.fromJson(Map<String, dynamic> j) => ModifyFormField(
        index: (j['index'] as num?)?.toInt() ?? 0,
        key: (j['key'] ?? '').toString(),
        value: (j['value'] ?? '').toString(),
        rawValue: (j['rawValue'] ?? '').toString(),
        isJSON: j['isJSON'] == true,
        jsonTree: ((j['jsonTree'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyJSONNode.fromJson)
            .toList(),
      );
}

class ModifyInspectResult {
  final bool ok;
  final String error;
  final String side;
  final String detectedFormat;
  final String method;
  final String url;
  final int statusCode;
  final String rawQuery;
  final List<ModifyKVItem> query;
  final List<ModifyKVItem> headers;
  final String body;
  final bool bodyIsJSON;
  final List<ModifyJSONNode> jsonTree;
  final bool bodyIsForm;
  final List<ModifyFormField> formFields;

  const ModifyInspectResult({
    required this.ok,
    this.error = '',
    this.side = 'response',
    this.detectedFormat = '',
    this.method = '',
    this.url = '',
    this.statusCode = 0,
    this.rawQuery = '',
    this.query = const [],
    this.headers = const [],
    this.body = '',
    this.bodyIsJSON = false,
    this.jsonTree = const [],
    this.bodyIsForm = false,
    this.formFields = const [],
  });

  factory ModifyInspectResult.fromJson(Map<String, dynamic> j) =>
      ModifyInspectResult(
        ok: j['ok'] == true,
        error: (j['error'] ?? '').toString(),
        side: (j['side'] ?? 'response').toString(),
        detectedFormat: (j['detectedFormat'] ?? '').toString(),
        method: (j['method'] ?? '').toString(),
        url: (j['url'] ?? '').toString(),
        statusCode: (j['statusCode'] as num?)?.toInt() ?? 0,
        rawQuery: (j['rawQuery'] ?? '').toString(),
        query: ((j['query'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyKVItem.fromJson)
            .toList(),
        headers: ((j['headers'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyKVItem.fromJson)
            .toList(),
        body: (j['body'] ?? '').toString(),
        bodyIsJSON: j['bodyIsJSON'] == true,
        jsonTree: ((j['jsonTree'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyJSONNode.fromJson)
            .toList(),
        bodyIsForm: j['bodyIsForm'] == true,
        formFields: ((j['formFields'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyFormField.fromJson)
            .toList(),
      );
}

class ModifyOpHit {
  final int index;
  final String scope;
  final String action;
  final String summary;
  final bool enabled;
  final bool changed;
  final String error;

  const ModifyOpHit({
    required this.index,
    this.scope = '',
    this.action = '',
    this.summary = '',
    this.enabled = true,
    this.changed = false,
    this.error = '',
  });

  factory ModifyOpHit.fromJson(Map<String, dynamic> j) => ModifyOpHit(
        index: (j['index'] as num?)?.toInt() ?? 0,
        scope: (j['scope'] ?? '').toString(),
        action: (j['action'] ?? '').toString(),
        summary: (j['summary'] ?? '').toString(),
        enabled: j['enabled'] != false,
        changed: j['changed'] == true,
        error: (j['error'] ?? '').toString(),
      );
}

class ModifyPreviewResult {
  final bool ok;
  final String error;
  final String side;
  final String beforeQuery;
  final String afterQuery;
  final List<ModifyKVItem> beforeHeaders;
  final List<ModifyKVItem> afterHeaders;
  final String beforeBody;
  final String afterBody;
  final bool beforeBodyIsForm;
  final bool afterBodyIsForm;
  final List<ModifyFormField> beforeFormFields;
  final List<ModifyFormField> afterFormFields;
  final List<ModifyOpHit> opHits;
  final int changedCount;
  final bool queryChanged;
  final bool headerChanged;
  final bool bodyChanged;

  const ModifyPreviewResult({
    required this.ok,
    this.error = '',
    this.side = 'response',
    this.beforeQuery = '',
    this.afterQuery = '',
    this.beforeHeaders = const [],
    this.afterHeaders = const [],
    this.beforeBody = '',
    this.afterBody = '',
    this.beforeBodyIsForm = false,
    this.afterBodyIsForm = false,
    this.beforeFormFields = const [],
    this.afterFormFields = const [],
    this.opHits = const [],
    this.changedCount = 0,
    this.queryChanged = false,
    this.headerChanged = false,
    this.bodyChanged = false,
  });

  factory ModifyPreviewResult.fromJson(Map<String, dynamic> j) =>
      ModifyPreviewResult(
        ok: j['ok'] == true,
        error: (j['error'] ?? '').toString(),
        side: (j['side'] ?? 'response').toString(),
        beforeQuery: (j['beforeQuery'] ?? '').toString(),
        afterQuery: (j['afterQuery'] ?? '').toString(),
        beforeHeaders: ((j['beforeHeaders'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyKVItem.fromJson)
            .toList(),
        afterHeaders: ((j['afterHeaders'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyKVItem.fromJson)
            .toList(),
        beforeBody: (j['beforeBody'] ?? '').toString(),
        afterBody: (j['afterBody'] ?? '').toString(),
        beforeBodyIsForm: j['beforeBodyIsForm'] == true,
        afterBodyIsForm: j['afterBodyIsForm'] == true,
        beforeFormFields: ((j['beforeFormFields'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyFormField.fromJson)
            .toList(),
        afterFormFields: ((j['afterFormFields'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyFormField.fromJson)
            .toList(),
        opHits: ((j['opHits'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(ModifyOpHit.fromJson)
            .toList(),
        changedCount: (j['changedCount'] as num?)?.toInt() ?? 0,
        queryChanged: j['queryChanged'] == true,
        headerChanged: j['headerChanged'] == true,
        bodyChanged: j['bodyChanged'] == true,
      );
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
    if (filter.trim().isNotEmpty) return LocaleController.currentL10n.rewriteFilterSummary(filter);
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

/// 断点 Multipart 某一段的元数据摘要（对应 Go `proxy.BpPart`）。
class BpPartItem {
  final int index;
  final String name;
  final String filename;
  final String contentType;
  final int size;
  final int origSize;
  final bool isImage;
  final bool isText;
  final bool replaced;
  final int replacedSize;
  final String replacedName;

  const BpPartItem({
    required this.index,
    this.name = '',
    this.filename = '',
    this.contentType = '',
    this.size = 0,
    this.origSize = 0,
    this.isImage = false,
    this.isText = false,
    this.replaced = false,
    this.replacedSize = 0,
    this.replacedName = '',
  });

  factory BpPartItem.fromJson(Map<String, dynamic> j) {
    final sz = (j['size'] as num?)?.toInt() ?? 0;
    return BpPartItem(
      index: (j['index'] as num?)?.toInt() ?? 0,
      name: (j['name'] ?? '').toString(),
      filename: (j['filename'] ?? '').toString(),
      contentType: (j['contentType'] ?? '').toString(),
      size: sz,
      origSize: (j['origSize'] as num?)?.toInt() ?? sz,
      isImage: j['isImage'] == true,
      isText: j['isText'] == true,
      replaced: j['replaced'] == true,
      replacedSize: (j['replacedSize'] as num?)?.toInt() ?? 0,
      replacedName: (j['replacedName'] ?? '').toString(),
    );
  }

  BpPartItem copyWith({
    int? size,
    int? origSize,
    bool? replaced,
    int? replacedSize,
    String? replacedName,
  }) {
    return BpPartItem(
      index: index,
      name: name,
      filename: filename,
      contentType: contentType,
      size: size ?? this.size,
      origSize: origSize ?? this.origSize,
      isImage: isImage,
      isText: isText,
      replaced: replaced ?? this.replaced,
      replacedSize: replacedSize ?? this.replacedSize,
      replacedName: replacedName ?? this.replacedName,
    );
  }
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
  final List<BpPartItem> reqParts;
  final bool reqHasReplacement;
  final int statusCode;
  final String statusText;
  final List<List<String>> respHeaders;
  final String respBody;
  final int respBodySize;
  final String respContentType;
  final String respBodyKind;
  final bool respBodyInline;
  final List<BpPartItem> respParts;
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
    this.reqParts = const [],
    this.reqHasReplacement = false,
    this.statusCode = 0,
    this.statusText = '',
    this.respHeaders = const [],
    this.respBody = '',
    this.respBodySize = 0,
    this.respContentType = '',
    this.respBodyKind = '',
    this.respBodyInline = true,
    this.respParts = const [],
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

    List<BpPartItem> parseParts(dynamic raw) {
      if (raw is! List) return const [];
      return raw
          .whereType<Map>()
          .map((e) => BpPartItem.fromJson(Map<String, dynamic>.from(e)))
          .toList();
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
      reqParts: parseParts(j['reqParts']),
      reqHasReplacement: j['reqHasReplacement'] == true,
      statusCode: (j['statusCode'] as num?)?.toInt() ?? 0,
      statusText: (j['statusText'] ?? '').toString(),
      respHeaders: parseHeaders(j['respHeaders']),
      respBody: (j['respBody'] ?? '').toString(),
      respBodySize: (j['respBodySize'] as num?)?.toInt() ?? 0,
      respContentType: (j['respContentType'] ?? '').toString(),
      respBodyKind: (j['respBodyKind'] ?? '').toString(),
      respBodyInline: j['respBodyInline'] != false,
      respParts: parseParts(j['respParts']),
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
  static const _knownKeys = {
    'id',
    'name',
    'layer',
    'action',
    'ruleType',
    'showInList',
    'enabled',
    'rules',
    'folder',
  };

  String id;
  String name;
  String layer; // l4 | l7
  String action; // allow | bypass | block | blockIn | suspend | suspendIn
  String ruleType; // domain | ip | http | ws
  bool showInList;
  bool enabled;
  List<GatewayMatchRule> rules;
  String folder;
  Map<String, dynamic> extra;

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
    this.extra = const {},
  });

  factory GatewayEntryItem.fromJson(Map<String, dynamic> j) {
    final extra = <String, dynamic>{};
    for (final e in j.entries) {
      if (!_knownKeys.contains(e.key)) {
        extra[e.key] = e.value;
      }
    }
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
      extra: extra,
    );
  }

  Map<String, dynamic> toJson() => {
        ...extra,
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
  static const _knownKeys = {'enabled', 'folders', 'gateways', 'suspendSec'};

  bool enabled;
  List<String> folders;
  List<GatewayEntryItem> gateways;
  int suspendSec;
  Map<String, dynamic> extra;

  GatewayConfigData({
    this.enabled = false,
    this.folders = const [],
    this.gateways = const [],
    this.suspendSec = 60,
    this.extra = const {},
  });

  factory GatewayConfigData.fromJson(Map<String, dynamic> j) {
    final extra = <String, dynamic>{};
    for (final e in j.entries) {
      if (!_knownKeys.contains(e.key)) {
        extra[e.key] = e.value;
      }
    }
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
      extra: extra,
    );
  }

  Map<String, dynamic> toJson() => {
        ...extra,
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
  final Map<String, dynamic>? autoHighlightJson;
  final Map<String, dynamic>? sslProxyingJson;

  const CollabRulesBundle({
    required this.rewriteEnabled,
    this.rewriteFolders = const [],
    required this.rewriteRules,
    required this.breakpoints,
    required this.pendingBreakpoints,
    this.breakpointTimeoutSec = 0,
    required this.gateway,
    required this.throttle,
    this.autoHighlightJson,
    this.sslProxyingJson,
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
      autoHighlightJson: j['autoHighlight'] is Map<String, dynamic>
          ? j['autoHighlight'] as Map<String, dynamic>
          : null,
      sslProxyingJson: j['sslProxying'] is Map<String, dynamic>
          ? j['sslProxying'] as Map<String, dynamic>
          : null,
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
    if (path == '/api/rewrite/dynamic/inspect') {
      return '/qing/collab/rewrite/dynamic/inspect';
    }
    if (path.startsWith('/api/rewrite/dynamic/recent')) {
      return path.replaceFirst(
        '/api/rewrite/dynamic/recent',
        '/qing/collab/rewrite/dynamic/recent',
      );
    }
    if (path == '/api/rewrite/modify/inspect') {
      return '/qing/collab/rewrite/modify/inspect';
    }
    if (path == '/api/rewrite/modify/preview') {
      return '/qing/collab/rewrite/modify/preview';
    }
    if (path.startsWith('/api/rewrite/modify/recent')) {
      return path.replaceFirst(
        '/api/rewrite/modify/recent',
        '/qing/collab/rewrite/modify/recent',
      );
    }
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

  /// 供扩展模块复用的底层请求方法（保留协同路由映射与令牌注入）。
  Future<(int, String)> sendRaw(
    String method,
    String path, {
    Object? jsonBody,
    String? rawJson,
  }) =>
      _request(method, path, jsonBody: jsonBody, rawJson: rawJson);

  Future<(int, String)> _request(
    String method,
    String path, {
    Object? jsonBody,
    String? rawJson,
  }) async {
    final mapped = _mapPath(path);
    final uri = Uri.parse('$baseUrl$mapped');
    final req = await _client.openUrl(method, uri);
    req.headers.set(
      HttpHeaders.acceptLanguageHeader,
      LocaleController.effectiveLocaleCode,
    );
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

  Future<Map<String, dynamic>> saveHistorySnapshot(
    List<String> flowIds, {
    String appRunId = '',
    int startedAt = 0,
    String reason = 'manual',
  }) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final runId = appRunId.isNotEmpty ? appRunId : 'mobile-$now';
    final startTs = startedAt > 0 ? startedAt : now;
    final (code, body) = await _request(
      'POST',
      '/api/history/save',
      jsonBody: {
        'appRunId': runId,
        'startedAt': startTs,
        'reason': reason,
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
          error: (m['error'] ?? LocaleController.currentL10n.commonImportFailed).toString(),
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
      return {'ok': false, 'error': (m['error'] ?? LocaleController.currentL10n.commonUploadFailedHttp(code)).toString()};
    } catch (_) {
      return {'ok': false, 'error': body.trim().isEmpty ? LocaleController.currentL10n.commonUploadFailedHttp(code) : body.trim()};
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
      return (m['error'] ?? LocaleController.currentL10n.kernelApiInvalidExpr).toString();
    } catch (_) {
      return code == 200 ? null : LocaleController.currentL10n.kernelApiValidateFailedHttp(code);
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
      return body.trim().isEmpty ? LocaleController.currentL10n.commonSaveFailedHttp(code) : body.trim();
    } catch (e) {
      return LocaleController.currentL10n.commonNetworkErr('$e');
    }
  }

  Future<List<RewriteRecentFlowItem>> fetchRewriteRecentFlows({
    String url = '',
    String method = '',
    bool wildcard = true,
    String query = '',
    int limit = 20,
    bool forModify = false,
  }) async {
    try {
      final params = <String, String>{
        'limit': '$limit',
        'wildcard': wildcard ? '1' : '0',
        if (url.trim().isNotEmpty) 'url': url.trim(),
        if (method.trim().isNotEmpty) 'method': method.trim(),
        if (query.trim().isNotEmpty) 'q': query.trim(),
      };
      final qs = Uri(queryParameters: params).query;
      final ep = forModify
          ? '/api/rewrite/modify/recent?$qs'
          : '/api/rewrite/dynamic/recent?$qs';
      final (code, body) = await _request('GET', ep);
      if (code != 200) return const [];
      final m = jsonDecode(body) as Map<String, dynamic>;
      final raw = (m['items'] as List?) ?? const [];
      return raw
          .whereType<Map<String, dynamic>>()
          .map(RewriteRecentFlowItem.fromJson)
          .toList();
    } catch (_) {
      return const [];
    }
  }

  Future<DynamicInspectResult> inspectDynamicSample({
    String flowId = '',
    String raw = '',
    String scope = 'auto',
    String method = '',
    String url = '',
    String target = '',
    String expr = '',
    String template = '',
  }) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/rewrite/dynamic/inspect',
        jsonBody: {
          if (flowId.trim().isNotEmpty) 'flowId': flowId.trim(),
          if (raw.isNotEmpty) 'raw': raw,
          'scope': scope,
          if (method.trim().isNotEmpty) 'method': method.trim(),
          if (url.trim().isNotEmpty) 'url': url.trim(),
          if (target.trim().isNotEmpty) 'target': target.trim(),
          if (expr.trim().isNotEmpty) 'expr': expr.trim(),
          if (template.isNotEmpty) 'template': template,
        },
      );
      if (code != 200) {
        return DynamicInspectResult(
          ok: false,
          error: body.trim().isEmpty ? LocaleController.currentL10n.commonParseFailedHttp(code) : body.trim(),
        );
      }
      return DynamicInspectResult.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (e) {
      return DynamicInspectResult(ok: false, error: LocaleController.currentL10n.commonReqFailedErr('$e'));
    }
  }

  Future<ModifyInspectResult> inspectModifySample({
    String flowId = '',
    required String side, // request | response
    String raw = '',
    String rawType = 'auto',
  }) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/rewrite/modify/inspect',
        jsonBody: {
          if (flowId.trim().isNotEmpty) 'flowId': flowId.trim(),
          'side': side,
          if (raw.isNotEmpty) 'raw': raw,
          'rawType': rawType,
        },
      );
      if (code != 200) {
        return ModifyInspectResult(
          ok: false,
          error: body.trim().isEmpty ? LocaleController.currentL10n.commonParseFailedHttp(code) : body.trim(),
        );
      }
      return ModifyInspectResult.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (e) {
      return ModifyInspectResult(ok: false, error: LocaleController.currentL10n.commonReqFailedErr('$e'));
    }
  }

  Future<ModifyPreviewResult> previewModifySample({
    String flowId = '',
    required String side,
    String raw = '',
    String rawType = 'auto',
    required List<RewriteModifyOp> mods,
  }) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/rewrite/modify/preview',
        jsonBody: {
          if (flowId.trim().isNotEmpty) 'flowId': flowId.trim(),
          'side': side,
          if (raw.isNotEmpty) 'raw': raw,
          'rawType': rawType,
          'mods': mods.map((m) => m.toJson()).toList(),
        },
      );
      if (code != 200) {
        return ModifyPreviewResult(
          ok: false,
          error: body.trim().isEmpty ? LocaleController.currentL10n.kernelApiPreviewFailedHttp(code) : body.trim(),
        );
      }
      return ModifyPreviewResult.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (e) {
      return ModifyPreviewResult(ok: false, error: LocaleController.currentL10n.kernelApiPreviewFailedErr('$e'));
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
      return body.trim().isEmpty ? LocaleController.currentL10n.commonSaveFailedHttp(code) : body.trim();
    } catch (e) {
      return LocaleController.currentL10n.commonNetworkErr('$e');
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
      return body.trim().isEmpty ? LocaleController.currentL10n.kernelApiActionFailedHttp(code) : body.trim();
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
      return LocaleController.currentL10n.kernelApiExtendFailedHttp(code);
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
      return body.trim().isEmpty ? LocaleController.currentL10n.kernelApiSaveTimeoutFailedHttp(code) : body.trim();
    }
  }

  Future<String?> uploadPendingBreakpointBody({
    required String id,
    required String side, // req | resp
    int part = -1,
    required String base64Data,
    String filename = '',
    String contentType = '',
  }) async {
    final (code, body) = await _request(
      'POST',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=$part',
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
      return body.trim().isEmpty ? LocaleController.currentL10n.kernelApiReplaceFileFailedHttp(code) : body.trim();
    }
  }

  Future<String?> clearPendingBreakpointBody({
    required String id,
    required String side,
    int part = -1,
  }) async {
    final (code, body) = await _request(
      'DELETE',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=$part',
      jsonBody: const <String, dynamic>{},
    );
    if (code == 200) return null;
    try {
      final m = jsonDecode(body) as Map<String, dynamic>;
      return (m['message'] ?? body).toString();
    } catch (_) {
      return LocaleController.currentL10n.kernelApiUndoReplaceFailedHttp(code);
    }
  }

  Future<String?> fetchPendingBreakpointBodyText({
    required String id,
    required String side,
    int part = -1,
  }) async {
    final (code, body) = await _request(
      'GET',
      '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=$part&as=text',
    );
    if (code == 200) return body;
    return null;
  }

  Future<Uint8List?> fetchPendingBreakpointBodyBytes({
    required String id,
    required String side,
    int part = -1,
  }) async {
    final client = HttpClient()
      ..connectionTimeout = const Duration(seconds: 5)
      ..findProxy = (_) => 'DIRECT';
    try {
      final mapped = _mapPath(
        '/api/breakpoints/body?id=${Uri.encodeQueryComponent(id)}&side=$side&part=$part',
      );
      final uri = Uri.parse('$baseUrl$mapped');
      final req = await client.getUrl(uri);
      req.headers.set(
        HttpHeaders.acceptLanguageHeader,
        LocaleController.effectiveLocaleCode,
      );
      if (collabMode && collabToken.isNotEmpty) {
        req.headers.set('X-Qing-Collab-Token', collabToken);
      }
      final resp = await req.close();
      if (resp.statusCode != 200) return null;
      final bytes = await resp.fold<List<int>>([], (a, b) => a..addAll(b));
      return Uint8List.fromList(bytes);
    } catch (_) {
      return null;
    } finally {
      client.close();
    }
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
      return body.trim().isEmpty ? LocaleController.currentL10n.commonSaveFailedHttp(code) : body.trim();
    } catch (e) {
      return LocaleController.currentL10n.commonNetworkErr('$e');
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
        return body.trim().isEmpty ? LocaleController.currentL10n.commonSaveFailedHttp(code) : body.trim();
      }
    } catch (e) {
      return LocaleController.currentL10n.commonNetworkErr('$e');
    }
  }

  Future<String?> exportGatewayConfig({bool native = true}) async {
    try {
      final (code, body) = await _request(
        'GET',
        native ? '/api/gateway/export?native=1' : '/api/gateway/export',
      );
      if (code != 200) return null;
      return body;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>> importGatewayConfig(String rawText) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/gateway/import',
        rawJson: rawText,
      );
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (code == 200 && m['status'] == 'ok') {
        return {'ok': true, 'added': m['added'] ?? 0};
      }
      return {
        'ok': false,
        'error': (m['message'] ?? m['error'] ?? LocaleController.currentL10n.commonImportFailedHttp(code)).toString(),
      };
    } catch (e) {
      return {'ok': false, 'error': LocaleController.currentL10n.commonImportFailedErr('$e')};
    }
  }

  Future<String?> exportThrottleConfig() async {
    try {
      final (code, body) = await _request('GET', '/api/throttle/export');
      if (code != 200) return null;
      return body;
    } catch (_) {
      return null;
    }
  }

  Future<Map<String, dynamic>> importThrottleConfig(String rawText) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/throttle/import',
        rawJson: rawText,
      );
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (code == 200 && m['status'] == 'ok') {
        return {'ok': true, 'profiles': m['profiles'] ?? 0};
      }
      return {
        'ok': false,
        'error': (m['message'] ?? m['error'] ?? LocaleController.currentL10n.commonImportFailedHttp(code)).toString(),
      };
    } catch (e) {
      return {'ok': false, 'error': LocaleController.currentL10n.commonImportFailedErr('$e')};
    }
  }

  // ---- 流量全文搜索、元数据（高亮/已阅/备注/删除）、WS/SSE 与正文按需解码 ----

  Future<FlowSearchResult> searchFlows({
    required String query,
    List<String> fields = const [],
    String op = 'contains',
    bool caseSensitive = false,
    bool deep = false,
    bool negate = false,
    int limit = 2000,
    int budgetMs = 600,
  }) async {
    try {
      final qs = <String, String>{
        'q': query,
        if (fields.isNotEmpty) 'fields': fields.join(','),
        if (op.isNotEmpty && op != 'contains') 'op': op,
        if (caseSensitive) 'cs': '1',
        if (deep) 'deep': '1',
        if (negate) 'negate': '1',
        'limit': '$limit',
        'budget': '$budgetMs',
      };
      final uri = Uri(path: '/api/flows/search', queryParameters: qs);
      final (code, body) = await _request('GET', uri.toString());
      if (code != 200) {
        return FlowSearchResult(error: LocaleController.currentL10n.kernelApiSearchFailedHttp(code));
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      return FlowSearchResult(
        ids: ((m['ids'] as List?) ?? const []).map((e) => e.toString()).toList(),
        total: (m['total'] as num?)?.toInt() ?? 0,
        scanned: (m['scanned'] as num?)?.toInt() ?? 0,
        truncated: m['truncated'] == true,
      );
    } catch (e) {
      return FlowSearchResult(error: LocaleController.currentL10n.kernelApiSearchErr('$e'));
    }
  }

  Future<bool> setFlowsHighlight(List<String> ids, String value) async {
    if (ids.isEmpty) return true;
    try {
      final (code, _) = await _request(
        'POST',
        '/api/flows/highlight',
        jsonBody: {'ids': ids, 'value': value},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> setFlowsRead(List<String> ids, bool read) async {
    if (ids.isEmpty) return true;
    try {
      final (code, _) = await _request(
        'POST',
        '/api/flows/read',
        jsonBody: {'ids': ids, 'value': read},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<String?> setFlowsRemark(List<String> ids, String remark) async {
    if (ids.isEmpty) return null;
    try {
      final (code, body) = await _request(
        'POST',
        '/api/flows/remark',
        jsonBody: {'ids': ids, 'value': remark},
      );
      if (code == 200) return null;
      try {
        final m = jsonDecode(body) as Map<String, dynamic>;
        return (m['error'] ?? LocaleController.currentL10n.kernelApiSaveNoteFailed).toString();
      } catch (_) {
        return LocaleController.currentL10n.kernelApiSaveNoteFailedHttp(code);
      }
    } catch (e) {
      return LocaleController.currentL10n.commonNetworkErr('$e');
    }
  }

  Future<bool> deleteFlowById(String id) async {
    if (id.isEmpty) return false;
    try {
      final (code, _) = await _request(
        'DELETE',
        '/api/flow/${Uri.encodeComponent(id)}',
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<String?> fetchFlowBodyDecoded(
    String id, {
    String side = 'resp',
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(id)}/body/decoded?side=$side'
          : '/api/flow/${Uri.encodeComponent(id)}/body/decoded?side=$side';
      final (code, body) = await _request('GET', path);
      if (code != 200) return null;
      return body;
    } catch (_) {
      return null;
    }
  }

  Future<WsSnapshot?> fetchFlowWS(
    String id, {
    int after = 0,
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(id)}/ws?after=$after'
          : '/api/flow/${Uri.encodeComponent(id)}/ws?after=$after';
      final (code, body) = await _request('GET', path);
      if (code != 200) return null;
      return WsSnapshot.fromJson(jsonDecode(body) as Map<String, dynamic>);
    } catch (_) {
      return null;
    }
  }

  Future<SseSnapshot?> fetchFlowSSE(
    String id, {
    int after = 0,
    String batchId = '',
  }) async {
    try {
      final path = batchId.isNotEmpty
          ? '/api/history/batch/${Uri.encodeComponent(batchId)}/flow/${Uri.encodeComponent(id)}/sse?after=$after'
          : '/api/flow/${Uri.encodeComponent(id)}/sse?after=$after';
      final (code, body) = await _request('GET', path);
      if (code != 200) return null;
      return SseSnapshot.fromJson(jsonDecode(body) as Map<String, dynamic>);
    } catch (_) {
      return null;
    }
  }

  // ---- 历史批次重命名、星标与 .flow 存档互通 ----

  Future<bool> renameHistoryBatch(String batchId, String name) async {
    try {
      final (code, _) = await _request(
        'POST',
        '/api/history/batch/${Uri.encodeComponent(batchId)}/rename',
        jsonBody: {'name': name},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool> starHistoryBatch(String batchId, bool star) async {
    try {
      final (code, _) = await _request(
        'POST',
        '/api/history/batch/${Uri.encodeComponent(batchId)}/star',
        jsonBody: {'star': star},
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<String?> exportFlowArchive({
    List<String> ids = const [],
    String batchId = '',
  }) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/export/flow',
        jsonBody: {
          if (ids.isNotEmpty) 'ids': ids,
          if (batchId.isNotEmpty) 'batchId': batchId,
        },
      );
      if (code != 200) return null;
      return body;
    } catch (_) {
      return null;
    }
  }

  Future<HarImportOutcome> importFlowArchive(String rawFlowJson) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/import/flow',
        rawJson: rawFlowJson,
      );
      if (code != 200) {
        return HarImportOutcome(ok: false, error: 'HTTP $code');
      }
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (m['ok'] != true) {
        return HarImportOutcome(
          ok: false,
          error: (m['error'] ?? LocaleController.currentL10n.kernelApiParseFlowFailed).toString(),
        );
      }
      final flows = ((m['flows'] as List?) ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(FlowItem.fromJson)
          .toList();
      return HarImportOutcome(ok: true, flows: flows);
    } catch (e) {
      return HarImportOutcome(ok: false, error: '$e');
    }
  }

  // ---- REST cURL 解析与内核代理引擎配置 ----

  Future<RestParsedRequest> parseRestCurl(String curlCmd) async {
    try {
      final (code, body) = await _request(
        'POST',
        '/api/rest/curl/parse',
        jsonBody: {'curl': curlCmd},
      );
      final m = jsonDecode(body) as Map<String, dynamic>;
      if (code != 200 || m['ok'] != true || m['api'] is! Map<String, dynamic>) {
        return RestParsedRequest(
          ok: false,
          error: (m['error'] ?? LocaleController.currentL10n.kernelApiParseCurlFailed).toString(),
        );
      }
      final api = m['api'] as Map<String, dynamic>;
      final method = (api['method'] ?? 'GET').toString().toUpperCase();
      var url = '';
      if (api['url'] is Map<String, dynamic>) {
        final u = api['url'] as Map<String, dynamic>;
        url = (u['raw'] ?? u['base'] ?? '').toString();
        final qList = (u['query'] as List?) ?? const [];
        if (qList.isNotEmpty && !url.contains('?')) {
          final qs = qList
              .whereType<Map>()
              .where((q) => q['disabled'] != true && q['enabled'] != false)
              .map((q) =>
                  '${Uri.encodeQueryComponent((q['key'] ?? '').toString())}=${Uri.encodeQueryComponent((q['value'] ?? '').toString())}')
              .join('&');
          if (qs.isNotEmpty) url = '$url?$qs';
        }
      } else if (api['url'] is String) {
        url = api['url'] as String;
      }
      final hdrs = <List<String>>[];
      for (final h in ((api['headers'] as List?) ?? const [])) {
        if (h is Map<String, dynamic>) {
          if (h['disabled'] == true || h['enabled'] == false) continue;
          final k = (h['key'] ?? '').toString().trim();
          if (k.isNotEmpty) {
            hdrs.add([k, (h['value'] ?? '').toString()]);
          }
        }
      }
      var reqBody = '';
      var bodyMode = 'none';
      if (api['body'] is Map<String, dynamic>) {
        final b = api['body'] as Map<String, dynamic>;
        final t = (b['mode'] ?? b['type'] ?? 'none').toString().toLowerCase();
        if (t == 'raw' || t == 'json' || t == 'text') {
          reqBody = (b['text'] ?? b['raw'] ?? '').toString();
          final rawLang =
              (b['textType'] ?? b['rawLang'] ?? '').toString().toLowerCase();
          bodyMode = (t == 'json' || rawLang == 'json') ? 'json' : 'raw';
        } else if (t == 'urlencode' || t == 'urlencoded') {
          final list = (b['urlencodes'] ?? b['urlencoded']) as List?;
          final items = (list ?? const [])
              .whereType<Map>()
              .where((e) => e['disabled'] != true && e['enabled'] != false)
              .map((e) =>
                  '${Uri.encodeQueryComponent((e['key'] ?? '').toString())}=${Uri.encodeQueryComponent((e['value'] ?? '').toString())}')
              .toList();
          reqBody = items.join('&');
          bodyMode = 'form';
        }
      }
      return RestParsedRequest(
        ok: true,
        method: method,
        url: url,
        headers: hdrs,
        body: reqBody,
        bodyMode: bodyMode,
        rawApi: Map<String, dynamic>.from(api),
      );
    } catch (e) {
      return RestParsedRequest(ok: false, error: LocaleController.currentL10n.kernelApiParseCurlErr('$e'));
    }
  }

  Future<ProxyEngineConfig?> fetchProxyConfig() async {
    try {
      final (code, body) = await _request('GET', '/api/proxy/config');
      if (code != 200) return null;
      return ProxyEngineConfig.fromJson(
        jsonDecode(body) as Map<String, dynamic>,
      );
    } catch (_) {
      return null;
    }
  }

  Future<bool> saveProxyConfig(Map<String, dynamic> patch) async {
    try {
      final (code, _) = await _request(
        'POST',
        '/api/proxy/config',
        jsonBody: patch,
      );
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  Future<bool?> fetchAutoDecrypt() async {
    try {
      final (code, body) = await _request('GET', '/api/autodecrypt');
      if (code != 200) return null;
      final m = jsonDecode(body) as Map<String, dynamic>;
      return m['autoDecrypt'] == true;
    } catch (_) {
      return null;
    }
  }

  Future<bool> setAutoDecrypt(bool enable) async {
    try {
      final (code, _) = await _request(
        'POST',
        '/api/autodecrypt',
        jsonBody: {'enable': enable, 'force': true},
      );
      return code == 200;
    } catch (_) {
      return false;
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
          req.headers.set(
            HttpHeaders.acceptLanguageHeader,
            LocaleController.effectiveLocaleCode,
          );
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
