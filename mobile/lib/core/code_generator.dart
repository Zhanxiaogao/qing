import 'dart:convert';
import 'dart:typed_data';
import 'kernel_api.dart';
import '../state/locale_controller.dart';

/// 解析 Cookie 请求头（`a=1; b=2`）为键值列表。
List<(String name, String value)> parseRequestCookies(
  List<List<String>> headers,
) {
  final out = <(String, String)>[];
  for (final h in headers) {
    if (h.length < 2) continue;
    if (h[0].trim().toLowerCase() != 'cookie') continue;
    for (final seg in h[1].split(';')) {
      final s = seg.trim();
      if (s.isEmpty) continue;
      final eq = s.indexOf('=');
      if (eq < 0) {
        out.add((s, ''));
      } else {
        out.add((s.substring(0, eq).trim(), s.substring(eq + 1).trim()));
      }
    }
  }
  return out;
}

class ParsedSetCookie {
  final String name;
  final String value;
  final String domain;
  final String path;
  final String expires;
  final String maxAge;
  final String sameSite;
  final bool httpOnly;
  final bool secure;

  const ParsedSetCookie({
    required this.name,
    required this.value,
    this.domain = '',
    this.path = '',
    this.expires = '',
    this.maxAge = '',
    this.sameSite = '',
    this.httpOnly = false,
    this.secure = false,
  });

  String get attrsSummary {
    final parts = <String>[
      if (domain.isNotEmpty) 'Domain=$domain',
      if (path.isNotEmpty) 'Path=$path',
      if (maxAge.isNotEmpty) 'Max-Age=$maxAge',
      if (expires.isNotEmpty) 'Expires=$expires',
      if (sameSite.isNotEmpty) 'SameSite=$sameSite',
      if (secure) 'Secure',
      if (httpOnly) 'HttpOnly',
    ];
    return parts.join(' · ');
  }
}

/// 解析响应 Set-Cookie 头为结构化属性列表。
List<ParsedSetCookie> parseResponseSetCookies(List<List<String>> headers) {
  final out = <ParsedSetCookie>[];
  for (final h in headers) {
    if (h.length < 2) continue;
    if (h[0].trim().toLowerCase() != 'set-cookie') continue;
    final parts = h[1].split(';');
    if (parts.isEmpty) continue;
    final first = parts.first.trim();
    if (first.isEmpty) continue;
    final eq = first.indexOf('=');
    final name = eq >= 0 ? first.substring(0, eq).trim() : first;
    final value = eq >= 0 ? first.substring(eq + 1).trim() : '';
    var domain = '';
    var path = '';
    var expires = '';
    var maxAge = '';
    var sameSite = '';
    var httpOnly = false;
    var secure = false;
    for (var i = 1; i < parts.length; i++) {
      final p = parts[i].trim();
      if (p.isEmpty) continue;
      final peq = p.indexOf('=');
      final k = (peq >= 0 ? p.substring(0, peq) : p).trim().toLowerCase();
      final v = peq >= 0 ? p.substring(peq + 1).trim() : '';
      switch (k) {
        case 'domain':
          domain = v;
        case 'path':
          path = v;
        case 'expires':
          expires = v;
        case 'max-age':
          maxAge = v;
        case 'samesite':
          sameSite = v;
        case 'httponly':
          httpOnly = true;
        case 'secure':
          secure = true;
      }
    }
    out.add(ParsedSetCookie(
      name: name,
      value: value,
      domain: domain,
      path: path,
      expires: expires,
      maxAge: maxAge,
      sameSite: sameSite,
      httpOnly: httpOnly,
      secure: secure,
    ));
  }
  return out;
}

class ParsedFormEntry {
  final String key;
  final String value;
  final bool isJson;

  const ParsedFormEntry({
    required this.key,
    required this.value,
    this.isJson = false,
  });
}

bool looksLikeJsonText(String raw) {
  final t = raw.trim();
  if (t.length < 2) return false;
  if (!((t.startsWith('{') && t.endsWith('}')) ||
      (t.startsWith('[') && t.endsWith(']')))) {
    return false;
  }
  try {
    jsonDecode(t);
    return true;
  } catch (_) {
    return false;
  }
}

/// 宽松解码 `application/x-www-form-urlencoded` 文本，保留无法解码片段不抛异常。
String decodeFormComponentLoose(String s) {
  if (s.isEmpty) return '';
  try {
    return Uri.decodeQueryComponent(s);
  } catch (_) {
    try {
      return Uri.decodeComponent(s.replaceAll('+', '%20'));
    } catch (_) {
      return s;
    }
  }
}

bool isUrlEncodedFormContentType(String contentType) =>
    contentType.toLowerCase().contains('application/x-www-form-urlencoded');

bool isMultipartContentType(String contentType) =>
    contentType.toLowerCase().contains('multipart/');

/// 解析 `application/x-www-form-urlencoded` 请求体为结构化表单项。
List<ParsedFormEntry> parseUrlEncodedForm(String body) {
  final trimmed = body.trim();
  if (trimmed.isEmpty) return const [];
  final out = <ParsedFormEntry>[];
  for (final seg in trimmed.split('&')) {
    if (seg.isEmpty) continue;
    final eq = seg.indexOf('=');
    final k = decodeFormComponentLoose(eq >= 0 ? seg.substring(0, eq) : seg);
    final v = eq >= 0 ? decodeFormComponentLoose(seg.substring(eq + 1)) : '';
    out.add(ParsedFormEntry(
      key: k,
      value: v,
      isJson: looksLikeJsonText(v),
    ));
  }
  return out;
}

/// 序列化结构化表单项回 `application/x-www-form-urlencoded` 字符串。
String encodeUrlEncodedForm(
  List<(String key, String value, bool enabled)> rows,
) {
  final parts = <String>[];
  for (final r in rows) {
    if (!r.$3) continue;
    final k = r.$1.trim();
    if (k.isEmpty) continue;
    parts.add('${Uri.encodeQueryComponent(k)}=${Uri.encodeQueryComponent(r.$2)}');
  }
  return parts.join('&');
}

/// 将 URL 拆为不含查询串的基础部分与 Query 键值列表。
(String baseUrl, List<(String key, String value)> params) splitUrlQuery(
  String rawUrl,
) {
  final hashIdx = rawUrl.indexOf('#');
  final withoutHash = hashIdx >= 0 ? rawUrl.substring(0, hashIdx) : rawUrl;
  final qIdx = withoutHash.indexOf('?');
  if (qIdx < 0) return (withoutHash, const []);
  final base = withoutHash.substring(0, qIdx);
  final query = withoutHash.substring(qIdx + 1);
  if (query.isEmpty) return (base, const []);
  final params = <(String, String)>[];
  for (final seg in query.split('&')) {
    if (seg.isEmpty) continue;
    final eq = seg.indexOf('=');
    final k = decodeFormComponentLoose(eq >= 0 ? seg.substring(0, eq) : seg);
    final v = eq >= 0 ? decodeFormComponentLoose(seg.substring(eq + 1)) : '';
    params.add((k, v));
  }
  return (base, params);
}

/// 将基础 URL 与 Query 键值列表重新拼接为完整 URL（保留 `#fragment`）。
String composeUrlWithQuery(
  String baseUrl,
  List<(String key, String value, bool enabled)> params,
) {
  final hIdx = baseUrl.indexOf('#');
  final withoutHash = hIdx >= 0 ? baseUrl.substring(0, hIdx) : baseUrl;
  final fragment = hIdx >= 0 ? baseUrl.substring(hIdx) : '';
  final qIdx = withoutHash.indexOf('?');
  final cleanBase = qIdx >= 0 ? withoutHash.substring(0, qIdx) : withoutHash;
  final encoded = <String>[];
  for (final p in params) {
    if (!p.$3) continue;
    final k = p.$1.trim();
    if (k.isEmpty) continue;
    encoded.add(
      '${Uri.encodeQueryComponent(k)}=${Uri.encodeQueryComponent(p.$2)}',
    );
  }
  if (encoded.isEmpty) return '$cleanBase$fragment';
  return '$cleanBase?${encoded.join('&')}$fragment';
}

// ===========================================================================
// Multipart / JWT / GraphQL / MessagePack / Diff 纯函数解析器
// ===========================================================================

class ParsedMultipartPart {
  final String name;
  final String fileName;
  final String contentType;
  final List<(String key, String value)> headers;
  final String textValue;
  final int byteLength;

  const ParsedMultipartPart({
    this.name = '',
    this.fileName = '',
    this.contentType = '',
    this.headers = const [],
    this.textValue = '',
    this.byteLength = 0,
  });

  bool get isFile => fileName.isNotEmpty;
}

String _extractBoundary(String contentType) {
  final m = RegExp(
    r'boundary\s*=\s*(?:"([^"]+)"|([^;\s]+))',
    caseSensitive: false,
  ).firstMatch(contentType);
  if (m == null) return '';
  return (m.group(1) ?? m.group(2) ?? '').trim();
}

/// 解析 `multipart/form-data` 或其他 multipart 请求体。
List<ParsedMultipartPart> parseMultipartBody({
  required String contentType,
  String bodyText = '',
  String bodyBase64 = '',
}) {
  var boundary = _extractBoundary(contentType);
  String raw = bodyText;
  if (raw.isEmpty && bodyBase64.isNotEmpty) {
    try {
      raw = latin1.decode(base64Decode(bodyBase64.replaceAll(RegExp(r'\s+'), '')));
    } catch (_) {
      return const [];
    }
  }
  if (raw.isEmpty) return const [];
  if (boundary.isEmpty) {
    final firstLine = raw.split(RegExp(r'\r?\n')).first.trim();
    if (firstLine.startsWith('--') && firstLine.length > 4) {
      boundary = firstLine.substring(2).trim();
    }
  }
  if (boundary.isEmpty) return const [];
  final marker = '--$boundary';
  final segments = raw.split(marker);
  final parts = <ParsedMultipartPart>[];
  for (final seg in segments) {
    final trimmed = seg.trimLeft();
    if (trimmed.isEmpty || trimmed == '--' || trimmed.startsWith('--\r') || trimmed.startsWith('--\n')) {
      continue;
    }
    var splitIdx = seg.indexOf('\r\n\r\n');
    var sepLen = 4;
    if (splitIdx < 0) {
      splitIdx = seg.indexOf('\n\n');
      sepLen = 2;
    }
    if (splitIdx < 0) continue;
    final headerBlock = seg.substring(0, splitIdx).trim();
    var bodyBlock = seg.substring(splitIdx + sepLen);
    if (bodyBlock.endsWith('\r\n')) {
      bodyBlock = bodyBlock.substring(0, bodyBlock.length - 2);
    } else if (bodyBlock.endsWith('\n')) {
      bodyBlock = bodyBlock.substring(0, bodyBlock.length - 1);
    }
    final headers = <(String, String)>[];
    var name = '';
    var fileName = '';
    var partCt = '';
    for (final line in headerBlock.split(RegExp(r'\r?\n'))) {
      final colon = line.indexOf(':');
      if (colon <= 0) continue;
      final k = line.substring(0, colon).trim();
      final v = line.substring(colon + 1).trim();
      headers.add((k, v));
      final kl = k.toLowerCase();
      if (kl == 'content-disposition') {
        final nm = RegExp(r'\bname="([^"]*)"', caseSensitive: false).firstMatch(v);
        if (nm != null) name = nm.group(1) ?? '';
        final fn = RegExp(r'\bfilename="([^"]*)"', caseSensitive: false).firstMatch(v);
        if (fn != null) fileName = fn.group(1) ?? '';
      } else if (kl == 'content-type') {
        partCt = v;
      }
    }
    final byteLen = bodyBlock.length;
    parts.add(ParsedMultipartPart(
      name: name,
      fileName: fileName,
      contentType: partCt,
      headers: headers,
      textValue: bodyBlock,
      byteLength: byteLen,
    ));
  }
  return parts;
}

class ParsedJwt {
  final String raw;
  final Map<String, dynamic> header;
  final Map<String, dynamic> payload;
  final String signature;
  final DateTime? issuedAt;
  final DateTime? expiresAt;

  const ParsedJwt({
    required this.raw,
    required this.header,
    required this.payload,
    required this.signature,
    this.issuedAt,
    this.expiresAt,
  });

  bool get isExpired =>
      expiresAt != null && expiresAt!.isBefore(DateTime.now());

  String get prettyHeader => const JsonEncoder.withIndent('  ').convert(header);
  String get prettyPayload =>
      const JsonEncoder.withIndent('  ').convert(payload);
}

Uint8List? _decodeBase64UrlLoose(String seg) {
  final clean = seg.trim();
  if (clean.isEmpty) return null;
  final padLen = (4 - (clean.length % 4)) % 4;
  try {
    return base64Url.decode(clean + ('=' * padLen));
  } catch (_) {
    return null;
  }
}

/// 尝试将 JWT 字符串解码为 Header/Payload/Signature。
ParsedJwt? tryDecodeJwt(String raw) {
  var token = raw.trim();
  if (token.toLowerCase().startsWith('bearer ')) {
    token = token.substring(7).trim();
  }
  final parts = token.split('.');
  if (parts.length != 3) return null;
  final hBytes = _decodeBase64UrlLoose(parts[0]);
  final pBytes = _decodeBase64UrlLoose(parts[1]);
  if (hBytes == null || pBytes == null) return null;
  try {
    final hObj = jsonDecode(utf8.decode(hBytes));
    final pObj = jsonDecode(utf8.decode(pBytes));
    if (hObj is! Map || pObj is! Map) return null;
    final header = Map<String, dynamic>.from(hObj);
    final payload = Map<String, dynamic>.from(pObj);
    DateTime? parseEpoch(dynamic v) {
      if (v is num && v > 0) {
        return DateTime.fromMillisecondsSinceEpoch((v * 1000).round());
      }
      return null;
    }

    return ParsedJwt(
      raw: token,
      header: header,
      payload: payload,
      signature: parts[2],
      issuedAt: parseEpoch(payload['iat']),
      expiresAt: parseEpoch(payload['exp']),
    );
  } catch (_) {
    return null;
  }
}

/// 从请求/响应头或正文中自动查找第一个合法 JWT。
ParsedJwt? extractJwtFromHeadersOrBody(
  List<List<String>> headers,
  String body,
) {
  for (final h in headers) {
    if (h.length < 2) continue;
    final v = h[1].trim();
    if (v.split('.').length == 3) {
      final j = tryDecodeJwt(v);
      if (j != null) return j;
    }
  }
  final t = body.trim();
  if (t.isNotEmpty && t.length < 8192) {
    final match = RegExp(
      r'eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*',
    ).firstMatch(t);
    if (match != null) {
      return tryDecodeJwt(match.group(0)!);
    }
  }
  return null;
}

class ParsedGraphQL {
  final String operationName;
  final String query;
  final dynamic variables;

  const ParsedGraphQL({
    this.operationName = '',
    required this.query,
    this.variables,
  });

  String get prettyVariables {
    if (variables == null) return '';
    try {
      return const JsonEncoder.withIndent('  ').convert(variables);
    } catch (_) {
      return variables.toString();
    }
  }
}

/// 识别并解析 GraphQL 请求正文。
ParsedGraphQL? tryParseGraphQL(String contentType, String body) {
  final t = body.trim();
  if (t.isEmpty) return null;
  if (contentType.toLowerCase().contains('application/graphql')) {
    return ParsedGraphQL(query: t);
  }
  if (!t.startsWith('{')) return null;
  try {
    final obj = jsonDecode(t);
    if (obj is! Map) return null;
    final q = obj['query'];
    if (q is! String || q.trim().isEmpty) return null;
    final ql = q.trimLeft().toLowerCase();
    final looksGql = ql.startsWith('query') ||
        ql.startsWith('mutation') ||
        ql.startsWith('subscription') ||
        ql.startsWith('{');
    if (!looksGql) return null;
    return ParsedGraphQL(
      operationName: (obj['operationName'] ?? '').toString(),
      query: q,
      variables: obj['variables'],
    );
  } catch (_) {
    return null;
  }
}

/// 轻量纯 Dart MessagePack 解码器，失败安全返回 null。
dynamic tryDecodeMessagePack(Uint8List bytes) {
  if (bytes.isEmpty) return null;
  var off = 0;
  final bd = ByteData.sublistView(bytes);

  bool need(int n) => off + n <= bytes.length;

  String rdStr(int n) {
    if (!need(n)) throw const FormatException('eof');
    final s = utf8.decode(bytes.sublist(off, off + n), allowMalformed: true);
    off += n;
    return s;
  }

  dynamic rd() {
    if (!need(1)) throw const FormatException('eof');
    final b = bytes[off++];
    if (b <= 0x7f) return b;
    if (b >= 0xe0) return b - 0x100;
    if ((b & 0xf0) == 0x80) {
      final n = b & 0x0f;
      final m = <String, dynamic>{};
      for (var i = 0; i < n; i++) {
        m[rd().toString()] = rd();
      }
      return m;
    }
    if ((b & 0xf0) == 0x90) {
      final n = b & 0x0f;
      return List<dynamic>.generate(n, (_) => rd());
    }
    if ((b & 0xe0) == 0xa0) {
      return rdStr(b & 0x1f);
    }
    switch (b) {
      case 0xc0:
        return null;
      case 0xc2:
        return false;
      case 0xc3:
        return true;
      case 0xc4:
        if (!need(1)) throw const FormatException('eof');
        final n = bytes[off++];
        if (!need(n)) throw const FormatException('eof');
        final bin = base64Encode(bytes.sublist(off, off + n));
        off += n;
        return '<bin:$n B> $bin';
      case 0xc5:
        if (!need(2)) throw const FormatException('eof');
        final n = bd.getUint16(off);
        off += 2;
        if (!need(n)) throw const FormatException('eof');
        final bin = base64Encode(bytes.sublist(off, off + n));
        off += n;
        return '<bin:$n B> $bin';
      case 0xca:
        if (!need(4)) throw const FormatException('eof');
        final v = bd.getFloat32(off);
        off += 4;
        return v;
      case 0xcb:
        if (!need(8)) throw const FormatException('eof');
        final v = bd.getFloat64(off);
        off += 8;
        return v;
      case 0xcc:
        if (!need(1)) throw const FormatException('eof');
        return bytes[off++];
      case 0xcd:
        if (!need(2)) throw const FormatException('eof');
        final v = bd.getUint16(off);
        off += 2;
        return v;
      case 0xce:
        if (!need(4)) throw const FormatException('eof');
        final v = bd.getUint32(off);
        off += 4;
        return v;
      case 0xcf:
        if (!need(8)) throw const FormatException('eof');
        final v = bd.getUint64(off);
        off += 8;
        return v;
      case 0xd0:
        if (!need(1)) throw const FormatException('eof');
        final v = bd.getInt8(off);
        off += 1;
        return v;
      case 0xd1:
        if (!need(2)) throw const FormatException('eof');
        final v = bd.getInt16(off);
        off += 2;
        return v;
      case 0xd2:
        if (!need(4)) throw const FormatException('eof');
        final v = bd.getInt32(off);
        off += 4;
        return v;
      case 0xd3:
        if (!need(8)) throw const FormatException('eof');
        final v = bd.getInt64(off);
        off += 8;
        return v;
      case 0xd9:
        if (!need(1)) throw const FormatException('eof');
        return rdStr(bytes[off++]);
      case 0xda:
        if (!need(2)) throw const FormatException('eof');
        final n = bd.getUint16(off);
        off += 2;
        return rdStr(n);
      case 0xdb:
        if (!need(4)) throw const FormatException('eof');
        final n = bd.getUint32(off);
        off += 4;
        return rdStr(n);
      case 0xc6:
        if (!need(4)) throw const FormatException('eof');
        final n = bd.getUint32(off);
        off += 4;
        if (!need(n)) throw const FormatException('eof');
        final out = bytes.sublist(off, off + n);
        off += n;
        return '<bin ${out.length}B>';
      case 0xdc:
        if (!need(2)) throw const FormatException('eof');
        final n = bd.getUint16(off);
        off += 2;
        if (!need(n)) throw const FormatException('eof');
        return List<dynamic>.generate(n, (_) => rd());
      case 0xdd:
        if (!need(4)) throw const FormatException('eof');
        final n = bd.getUint32(off);
        off += 4;
        if (!need(n)) throw const FormatException('eof');
        return List<dynamic>.generate(n, (_) => rd());
      case 0xde:
        if (!need(2)) throw const FormatException('eof');
        final n = bd.getUint16(off);
        off += 2;
        if (!need(n * 2)) throw const FormatException('eof');
        final m = <String, dynamic>{};
        for (var i = 0; i < n; i++) {
          m[rd().toString()] = rd();
        }
        return m;
      case 0xdf:
        if (!need(4)) throw const FormatException('eof');
        final n = bd.getUint32(off);
        off += 4;
        if (n > (bytes.length - off) ~/ 2) throw const FormatException('eof');
        final m = <String, dynamic>{};
        for (var i = 0; i < n; i++) {
          m[rd().toString()] = rd();
        }
        return m;
      default:
        throw const FormatException('unsupported');
    }
  }

  try {
    final val = rd();
    if (off != bytes.length) return null;
    return val;
  } catch (_) {
    return null;
  }
}

// ===========================================================================
// 行级 Diff（双会话对比）
// ===========================================================================

enum DiffKind { unchanged, added, removed }

class DiffLine {
  final DiffKind kind;
  final int? leftLine;
  final int? rightLine;
  final String text;

  const DiffLine({
    required this.kind,
    this.leftLine,
    this.rightLine,
    required this.text,
  });
}

/// 基于 LCS 的行级 Diff（超大文本自动降级为逐行比对以防 OOM）。
List<DiffLine> computeLineDiff(String leftText, String rightText) {
  final a = leftText.isEmpty ? const <String>[] : leftText.replaceAll('\r\n', '\n').split('\n');
  final b = rightText.isEmpty ? const <String>[] : rightText.replaceAll('\r\n', '\n').split('\n');
  if (a.isEmpty && b.isEmpty) return const [];
  if (a.length * b.length > 250000) {
    final out = <DiffLine>[];
    final maxLen = a.length > b.length ? a.length : b.length;
    for (var i = 0; i < maxLen; i++) {
      final la = i < a.length ? a[i] : null;
      final lb = i < b.length ? b[i] : null;
      if (la == lb) {
        out.add(DiffLine(kind: DiffKind.unchanged, leftLine: i + 1, rightLine: i + 1, text: la!));
      } else {
        if (la != null) {
          out.add(DiffLine(kind: DiffKind.removed, leftLine: i + 1, text: la));
        }
        if (lb != null) {
          out.add(DiffLine(kind: DiffKind.added, rightLine: i + 1, text: lb));
        }
      }
    }
    return out;
  }

  final n = a.length;
  final m = b.length;
  final dp = List.generate(n + 1, (_) => List<int>.filled(m + 1, 0));
  for (var i = n - 1; i >= 0; i--) {
    for (var j = m - 1; j >= 0; j--) {
      if (a[i] == b[j]) {
        dp[i][j] = dp[i + 1][j + 1] + 1;
      } else {
        dp[i][j] = dp[i + 1][j] >= dp[i][j + 1] ? dp[i + 1][j] : dp[i][j + 1];
      }
    }
  }
  final out = <DiffLine>[];
  var i = 0;
  var j = 0;
  while (i < n && j < m) {
    if (a[i] == b[j]) {
      out.add(DiffLine(kind: DiffKind.unchanged, leftLine: i + 1, rightLine: j + 1, text: a[i]));
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.add(DiffLine(kind: DiffKind.removed, leftLine: i + 1, text: a[i]));
      i++;
    } else {
      out.add(DiffLine(kind: DiffKind.added, rightLine: j + 1, text: b[j]));
      j++;
    }
  }
  while (i < n) {
    out.add(DiffLine(kind: DiffKind.removed, leftLine: i + 1, text: a[i]));
    i++;
  }
  while (j < m) {
    out.add(DiffLine(kind: DiffKind.added, rightLine: j + 1, text: b[j]));
    j++;
  }
  return out;
}

// ===========================================================================
// 代码生成（全量对齐桌面端 21 种目标）
// ===========================================================================

enum CodeGenTarget {
  curl('Shell - cURL', 'Shell', 'sh'),
  cCurl('C - cURL', 'C', 'c'),
  goNative('Go - Native', 'Go', 'go'),
  javaAsyncHttp('Java - AsyncHttp', 'Java', 'java'),
  javaHttpClient('Java - HttpClient', 'Java', 'java'),
  javaOkHttp('Java - OkHttp', 'Java', 'java'),
  javaUnirest('Java - Unirest', 'Java', 'java'),
  javascriptAxios('JavaScript - Axios', 'JavaScript', 'js'),
  jsFetch('JavaScript - Fetch', 'JavaScript', 'js'),
  javascriptJquery('JavaScript - jQuery', 'JavaScript', 'js'),
  javascriptXhr('JavaScript - XHR', 'JavaScript', 'js'),
  kotlinOkHttp('Kotlin - OkHttp', 'Kotlin', 'kt'),
  nodeAxios('Node.js - Axios', 'Node.js', 'js'),
  nodeFetch('Node.js - Fetch', 'Node.js', 'js'),
  nodeNative('Node.js - Native', 'Node.js', 'js'),
  nodeRequest('Node.js - Request', 'Node.js', 'js'),
  nodeUnirest('Node.js - Unirest', 'Node.js', 'js'),
  phpCurl('PHP - cURL', 'PHP', 'php'),
  phpGuzzle('PHP - Guzzle', 'PHP', 'php'),
  pythonRequests('Python - Requests', 'Python', 'py'),
  pythonNative('Python - http.client', 'Python', 'py');

  final String label;
  final String group;
  final String ext;
  const CodeGenTarget(this.label, this.group, this.ext);
}

String _escapeSingleQuoteShell(String s) => s.replaceAll("'", "'\\''");

String _escapeDoubleQuoteC(String s) => s
    .replaceAll('\\', '\\\\')
    .replaceAll('"', '\\"')
    .replaceAll('\r', '\\r')
    .replaceAll('\n', '\\n')
    .replaceAll('\t', '\\t');

String _escapeJsSingle(String s) => s
    .replaceAll('\\', '\\\\')
    .replaceAll("'", "\\'")
    .replaceAll('\r', '\\r')
    .replaceAll('\n', '\\n');

String _escapePhpDouble(String s) => _escapeDoubleQuoteC(s).replaceAll('\$', '\\\$');

String _escapePhpSingle(String s) =>
    s.replaceAll('\\', '\\\\').replaceAll("'", "\\'");

String _escapeKotlin(String s) => _escapeDoubleQuoteC(s).replaceAll('\$', '\\\$');

List<List<String>> _cleanHeadersForCode(
  List<List<String>> headers, {
  bool keepHost = false,
}) {
  final out = <List<String>>[];
  for (final h in headers) {
    if (h.length < 2) continue;
    final k = h[0].trim();
    final kl = k.toLowerCase();
    if (k.isEmpty ||
        kl == 'content-length' ||
        (!keepHost && kl == 'host') ||
        kl.startsWith(':')) {
      continue;
    }
    out.add([k, h[1]]);
  }
  return out;
}

({String scheme, String hostname, String port, String host, String path})
    _parseUrlParts(String rawUrl) {
  final u = Uri.tryParse(rawUrl);
  if (u == null || u.host.isEmpty) {
    return (scheme: 'https', hostname: '', port: '443', host: '', path: '/');
  }
  final scheme = u.scheme.isEmpty ? 'https' : u.scheme;
  final port = u.hasPort ? '${u.port}' : (scheme == 'https' ? '443' : '80');
  final path = '${u.path.isEmpty ? "/" : u.path}${u.hasQuery ? "?${u.query}" : ""}';
  final hostHeader = u.hasPort ? '${u.host}:${u.port}' : u.host;
  return (
    scheme: scheme,
    hostname: u.host,
    port: port,
    host: hostHeader,
    path: path,
  );
}

String _findCt(List<List<String>> hdrs) {
  for (final h in hdrs) {
    if (h[0].toLowerCase() == 'content-type') return h[1];
  }
  return 'text/plain';
}

/// 为指定请求生成多语言可运行代码片段（21 种目标）。
String generateRequestCode({
  required CodeGenTarget target,
  required String method,
  required String url,
  required List<List<String>> headers,
  String body = '',
}) {
  final m = method.trim().isEmpty ? 'GET' : method.trim().toUpperCase();
  final hdrs = _cleanHeadersForCode(headers);
  final hdrsHost = _cleanHeadersForCode(headers, keepHost: true);

  String jsHeadersBlock(int indent) {
    final pad = ' ' * indent;
    final sb = StringBuffer('${pad}headers: {\n');
    for (var i = 0; i < hdrsHost.length; i++) {
      final comma = i < hdrsHost.length - 1 ? ',' : '';
      sb.writeln(
        "$pad  '${_escapeJsSingle(hdrsHost[i][0])}': '${_escapeJsSingle(hdrsHost[i][1])}'$comma",
      );
    }
    sb.write('$pad},');
    return sb.toString();
  }

  switch (target) {
    case CodeGenTarget.curl:
      final sb = StringBuffer("curl '${_escapeSingleQuoteShell(url)}'");
      if (m != 'GET') sb.write(' -X $m');
      for (final h in hdrs) {
        sb.write(" \\\n  -H '${_escapeSingleQuoteShell('${h[0]}: ${h[1]}')}'");
      }
      if (body.isNotEmpty) {
        sb.write(" \\\n  --data-raw '${_escapeSingleQuoteShell(body)}'");
      }
      return sb.toString();

    case CodeGenTarget.cCurl:
      final sb = StringBuffer()
        ..writeln('#include <curl/curl.h>')
        ..writeln()
        ..writeln('int main(void) {')
        ..writeln('    CURL *curl = curl_easy_init();')
        ..writeln('    if (curl) {')
        ..writeln('        curl_easy_setopt(curl, CURLOPT_CUSTOMREQUEST, "$m");')
        ..writeln('        curl_easy_setopt(curl, CURLOPT_URL, "${_escapeDoubleQuoteC(url)}");');
      if (hdrs.isNotEmpty) {
        sb.writeln('        struct curl_slist *headers = NULL;');
        for (final h in hdrs) {
          sb.writeln(
            '        headers = curl_slist_append(headers, "${_escapeDoubleQuoteC('${h[0]}: ${h[1]}')}");',
          );
        }
        sb.writeln('        curl_easy_setopt(curl, CURLOPT_HTTPHEADER, headers);');
      }
      if (body.isNotEmpty) {
        sb.writeln('        curl_easy_setopt(curl, CURLOPT_POSTFIELDS, "${_escapeDoubleQuoteC(body)}");');
      }
      sb
        ..writeln('        CURLcode res = curl_easy_perform(curl);')
        ..writeln('        (void)res;');
      if (hdrs.isNotEmpty) sb.writeln('        curl_slist_free_all(headers);');
      sb
        ..writeln('        curl_easy_cleanup(curl);')
        ..writeln('    }')
        ..writeln('    return 0;')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.goNative:
      final sb = StringBuffer()
        ..writeln('package main')
        ..writeln()
        ..writeln('import (')
        ..writeln('\t"fmt"')
        ..writeln('\t"io"')
        ..writeln('\t"net/http"');
      if (body.isNotEmpty) sb.writeln('\t"strings"');
      sb
        ..writeln(')')
        ..writeln()
        ..writeln('func main() {');
      if (body.isNotEmpty) {
        sb.writeln('\tbody := strings.NewReader("${_escapeDoubleQuoteC(body)}")');
        sb.writeln('\treq, err := http.NewRequest("$m", "${_escapeDoubleQuoteC(url)}", body)');
      } else {
        sb.writeln('\treq, err := http.NewRequest("$m", "${_escapeDoubleQuoteC(url)}", nil)');
      }
      sb.writeln('\tif err != nil { panic(err) }');
      for (final h in hdrsHost) {
        if (h[0].toLowerCase() == 'host') {
          sb.writeln('\treq.Host = "${_escapeDoubleQuoteC(h[1])}"');
        } else {
          sb.writeln('\treq.Header.Add("${_escapeDoubleQuoteC(h[0])}", "${_escapeDoubleQuoteC(h[1])}")');
        }
      }
      sb
        ..writeln('\tresp, err := http.DefaultClient.Do(req)')
        ..writeln('\tif err != nil { panic(err) }')
        ..writeln('\tdefer resp.Body.Close()')
        ..writeln('\traw, _ := io.ReadAll(resp.Body)')
        ..writeln('\tfmt.Println(resp.Status, string(raw))')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.javaAsyncHttp:
      final sb = StringBuffer()
        ..writeln('import org.asynchttpclient.*;')
        ..writeln()
        ..writeln('public class Main {')
        ..writeln('    public static void main(String[] args) throws Exception {')
        ..writeln('        AsyncHttpClient client = new DefaultAsyncHttpClient();')
        ..writeln('        client.prepare("$m", "${_escapeDoubleQuoteC(url)}")');
      for (final h in hdrsHost) {
        sb.writeln('            .setHeader("${_escapeDoubleQuoteC(h[0])}", "${_escapeDoubleQuoteC(h[1])}")');
      }
      if (body.isNotEmpty) {
        sb.writeln('            .setBody("${_escapeDoubleQuoteC(body)}")');
      }
      sb
        ..writeln('            .execute().toCompletableFuture()')
        ..writeln('            .thenAccept(System.out::println).join();')
        ..writeln('        client.close();')
        ..writeln('    }')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.javaHttpClient:
      final sb = StringBuffer()
        ..writeln('import java.net.URI;')
        ..writeln('import java.net.http.HttpClient;')
        ..writeln('import java.net.http.HttpRequest;')
        ..writeln('import java.net.http.HttpResponse;')
        ..writeln()
        ..writeln('public class Main {')
        ..writeln('    public static void main(String[] args) throws Exception {')
        ..writeln('        HttpClient client = HttpClient.newHttpClient();')
        ..writeln('        HttpRequest request = HttpRequest.newBuilder()')
        ..writeln('            .uri(URI.create("${_escapeDoubleQuoteC(url)}"))')
        ..writeln(
          body.isNotEmpty
              ? '            .method("$m", HttpRequest.BodyPublishers.ofString("${_escapeDoubleQuoteC(body)}"))'
              : '            .method("$m", HttpRequest.BodyPublishers.noBody())',
        );
      for (final h in hdrs) {
        sb.writeln('            .header("${_escapeDoubleQuoteC(h[0])}", "${_escapeDoubleQuoteC(h[1])}")');
      }
      sb
        ..writeln('            .build();')
        ..writeln('        HttpResponse<String> response = client.send(request, HttpResponse.BodyHandlers.ofString());')
        ..writeln('        System.out.println(response.body());')
        ..writeln('    }')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.javaOkHttp:
      final sb = StringBuffer()
        ..writeln('import okhttp3.*;')
        ..writeln()
        ..writeln('public class Main {')
        ..writeln('    public static void main(String[] args) throws Exception {')
        ..writeln('        OkHttpClient client = new OkHttpClient();');
      final requiresBody = m == 'POST' || m == 'PUT' || m == 'PATCH';
      if (body.isNotEmpty) {
        sb.writeln('        MediaType mediaType = MediaType.parse("${_escapeDoubleQuoteC(_findCt(hdrsHost))}");');
        sb.writeln('        RequestBody body = RequestBody.create(mediaType, "${_escapeDoubleQuoteC(body)}");');
      } else if (requiresBody) {
        sb.writeln('        RequestBody body = RequestBody.create("", null);');
      }
      sb
        ..writeln('        Request request = new Request.Builder()')
        ..writeln('            .url("${_escapeDoubleQuoteC(url)}")')
        ..writeln('            .method("$m", ${(body.isNotEmpty || requiresBody) ? "body" : "null"})');
      for (final h in hdrsHost) {
        sb.writeln('            .addHeader("${_escapeDoubleQuoteC(h[0])}", "${_escapeDoubleQuoteC(h[1])}")');
      }
      sb
        ..writeln('            .build();')
        ..writeln('        Response response = client.newCall(request).execute();')
        ..writeln('        System.out.println(response.body().string());')
        ..writeln('    }')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.javaUnirest:
      final fn = switch (m) {
        'GET' => 'get',
        'POST' => 'post',
        'PUT' => 'put',
        'DELETE' => 'delete',
        'PATCH' => 'patch',
        'HEAD' => 'head',
        'OPTIONS' => 'options',
        _ => '',
      };
      final call = fn.isNotEmpty
          ? 'Unirest.$fn("${_escapeDoubleQuoteC(url)}")'
          : 'Unirest.request("$m", "${_escapeDoubleQuoteC(url)}")';
      final sb = StringBuffer()
        ..writeln('import kong.unirest.HttpResponse;')
        ..writeln('import kong.unirest.Unirest;')
        ..writeln()
        ..writeln('public class Main {')
        ..writeln('    public static void main(String[] args) {')
        ..writeln('        HttpResponse<String> response = $call');
      for (final h in hdrsHost) {
        sb.writeln('            .header("${_escapeDoubleQuoteC(h[0])}", "${_escapeDoubleQuoteC(h[1])}")');
      }
      if (body.isNotEmpty) {
        sb.writeln('            .body("${_escapeDoubleQuoteC(body)}")');
      }
      sb
        ..writeln('            .asString();')
        ..writeln('        System.out.println(response.getBody());')
        ..writeln('    }')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.javascriptAxios:
      final sb = StringBuffer()
        ..writeln("const axios = require('axios');")
        ..writeln()
        ..writeln('const config = {')
        ..writeln("  method: '${m.toLowerCase()}',")
        ..writeln("  url: '${_escapeJsSingle(url)}',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty) sb.writeln("  data: '${_escapeJsSingle(body)}'");
      sb
        ..writeln('};')
        ..writeln('axios(config).then(r => console.log(r.data)).catch(console.error);');
      return sb.toString();

    case CodeGenTarget.jsFetch:
      final sb = StringBuffer()
        ..writeln("const response = await fetch('${_escapeJsSingle(url)}', {")
        ..writeln("  method: '$m',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty && m != 'GET' && m != 'HEAD') {
        sb.writeln("  body: '${_escapeJsSingle(body)}'");
      }
      sb
        ..writeln('});')
        ..writeln('console.log(response.status, await response.text());');
      return sb.toString();

    case CodeGenTarget.javascriptJquery:
      final sb = StringBuffer()
        ..writeln(r'$.ajax({')
        ..writeln("  url: '${_escapeJsSingle(url)}',")
        ..writeln("  method: '$m',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty) sb.writeln("  data: '${_escapeJsSingle(body)}',");
      sb
        ..writeln('  success: function (result) { console.log(result); }')
        ..writeln('});');
      return sb.toString();

    case CodeGenTarget.javascriptXhr:
      final sb = StringBuffer()
        ..writeln('var xhr = new XMLHttpRequest();')
        ..writeln("xhr.open('$m', '${_escapeJsSingle(url)}');");
      for (final h in hdrs) {
        sb.writeln("xhr.setRequestHeader('${_escapeJsSingle(h[0])}', '${_escapeJsSingle(h[1])}');");
      }
      sb
        ..writeln('xhr.onload = function () { console.log(xhr.responseText); };')
        ..writeln(body.isNotEmpty ? "xhr.send('${_escapeJsSingle(body)}');" : 'xhr.send();');
      return sb.toString();

    case CodeGenTarget.kotlinOkHttp:
      final sb = StringBuffer()
        ..writeln('import okhttp3.*')
        ..writeln('import okhttp3.MediaType.Companion.toMediaType')
        ..writeln('import okhttp3.RequestBody.Companion.toRequestBody')
        ..writeln()
        ..writeln('fun main() {')
        ..writeln('    val client = OkHttpClient()');
      final requiresBody = m == 'POST' || m == 'PUT' || m == 'PATCH';
      if (body.isNotEmpty) {
        sb.writeln('    val mediaType = "${_escapeKotlin(_findCt(hdrsHost))}".toMediaType()');
        sb.writeln('    val body = "${_escapeKotlin(body)}".toRequestBody(mediaType)');
      } else if (requiresBody) {
        sb.writeln('    val body = "".toRequestBody(null)');
      }
      sb
        ..writeln('    val request = Request.Builder()')
        ..writeln('        .url("${_escapeKotlin(url)}")')
        ..writeln('        .method("$m", ${(body.isNotEmpty || requiresBody) ? "body" : "null"})');
      for (final h in hdrsHost) {
        sb.writeln('        .addHeader("${_escapeKotlin(h[0])}", "${_escapeKotlin(h[1])}")');
      }
      sb
        ..writeln('        .build()')
        ..writeln('    val response = client.newCall(request).execute()')
        ..writeln('    println(response.body?.string())')
        ..writeln('}');
      return sb.toString();

    case CodeGenTarget.nodeAxios:
      final sb = StringBuffer()
        ..writeln("const axios = require('axios');")
        ..writeln()
        ..writeln('const options = {')
        ..writeln("  method: '$m',")
        ..writeln("  url: '${_escapeJsSingle(url)}',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty) sb.writeln("  data: '${_escapeJsSingle(body)}'");
      sb
        ..writeln('};')
        ..writeln('axios.request(options).then(r => console.log(r.data)).catch(console.error);');
      return sb.toString();

    case CodeGenTarget.nodeFetch:
      final sb = StringBuffer()
        ..writeln("const fetch = require('node-fetch');")
        ..writeln()
        ..writeln("fetch('${_escapeJsSingle(url)}', {")
        ..writeln("  method: '$m',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty && m != 'GET' && m != 'HEAD') {
        sb.writeln("  body: '${_escapeJsSingle(body)}'");
      }
      sb.writeln('}).then(r => r.text()).then(console.log);');
      return sb.toString();

    case CodeGenTarget.nodeNative:
      final p = _parseUrlParts(url);
      final mod = p.scheme == 'http' ? 'http' : 'https';
      final sb = StringBuffer()
        ..writeln("const $mod = require('$mod');")
        ..writeln()
        ..writeln('const options = {')
        ..writeln("  hostname: '${_escapeJsSingle(p.hostname)}',")
        ..writeln('  port: ${p.port},')
        ..writeln("  path: '${_escapeJsSingle(p.path)}',")
        ..writeln("  method: '$m',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      sb
        ..writeln('};')
        ..writeln('const req = $mod.request(options, res => {')
        ..writeln("  const chunks = []; res.on('data', c => chunks.push(c));")
        ..writeln("  res.on('end', () => console.log(Buffer.concat(chunks).toString()));")
        ..writeln('});');
      if (body.isNotEmpty) sb.writeln("req.write('${_escapeJsSingle(body)}');");
      sb.writeln('req.end();');
      return sb.toString();

    case CodeGenTarget.nodeRequest:
      final sb = StringBuffer()
        ..writeln("const request = require('request');")
        ..writeln()
        ..writeln('const options = {')
        ..writeln("  method: '$m',")
        ..writeln("  url: '${_escapeJsSingle(url)}',");
      if (hdrsHost.isNotEmpty) sb.writeln(jsHeadersBlock(2));
      if (body.isNotEmpty) sb.writeln("  body: '${_escapeJsSingle(body)}'");
      sb
        ..writeln('};')
        ..writeln('request(options, (err, res) => {')
        ..writeln('  if (err) throw err;')
        ..writeln('  console.log(res.body);')
        ..writeln('});');
      return sb.toString();

    case CodeGenTarget.nodeUnirest:
      final sb = StringBuffer()
        ..writeln("const unirest = require('unirest');")
        ..writeln()
        ..writeln("const req = unirest('$m', '${_escapeJsSingle(url)}')");
      if (hdrsHost.isNotEmpty) {
        sb.writeln('  .headers({');
        for (final h in hdrsHost) {
          sb.writeln("    '${_escapeJsSingle(h[0])}': '${_escapeJsSingle(h[1])}',");
        }
        sb.writeln('  })');
      }
      if (body.isNotEmpty) sb.writeln("  .send('${_escapeJsSingle(body)}')");
      sb.writeln('  .end(res => { if (res.error) throw res.error; console.log(res.raw_body); });');
      return sb.toString();

    case CodeGenTarget.phpCurl:
      final sb = StringBuffer()
        ..writeln('<?php')
        ..writeln('\$ch = curl_init();')
        ..writeln("curl_setopt(\$ch, CURLOPT_URL, '${_escapePhpSingle(url)}');")
        ..writeln('curl_setopt(\$ch, CURLOPT_RETURNTRANSFER, true);')
        ..writeln("curl_setopt(\$ch, CURLOPT_CUSTOMREQUEST, '$m');");
      if (hdrs.isNotEmpty) {
        sb.writeln('curl_setopt(\$ch, CURLOPT_HTTPHEADER, [');
        for (final h in hdrs) {
          sb.writeln("    '${_escapePhpSingle('${h[0]}: ${h[1]}')}',");
        }
        sb.writeln(']);');
      }
      if (body.isNotEmpty) {
        sb.writeln("curl_setopt(\$ch, CURLOPT_POSTFIELDS, '${_escapePhpSingle(body)}');");
      }
      sb
        ..writeln('\$resp = curl_exec(\$ch);')
        ..writeln('curl_close(\$ch);')
        ..writeln('echo \$resp;');
      return sb.toString();

    case CodeGenTarget.phpGuzzle:
      final sb = StringBuffer()
        ..writeln('<?php')
        ..writeln('\$client = new \\GuzzleHttp\\Client();')
        ..writeln("\$headers = [");
      for (final h in hdrsHost) {
        sb.writeln("    '${_escapePhpSingle(h[0])}' => '${_escapePhpSingle(h[1])}',");
      }
      sb
        ..writeln('];')
        ..writeln(
          "\$request = new \\GuzzleHttp\\Psr7\\Request('$m', \"${_escapePhpDouble(url)}\", \$headers${body.isNotEmpty ? ", \"${_escapePhpDouble(body)}\"" : ""});",
        )
        ..writeln('\$res = \$client->sendAsync(\$request)->wait();')
        ..writeln('echo \$res->getBody();');
      return sb.toString();

    case CodeGenTarget.pythonRequests:
      final sb = StringBuffer()
        ..writeln('import requests')
        ..writeln()
        ..writeln('url = "${_escapeDoubleQuoteC(url)}"');
      if (hdrs.isNotEmpty) {
        sb.writeln('headers = {');
        for (final h in hdrs) {
          sb.writeln('    "${_escapeDoubleQuoteC(h[0])}": "${_escapeDoubleQuoteC(h[1])}",');
        }
        sb.writeln('}');
      }
      if (body.isNotEmpty) {
        sb.writeln('data = "${_escapeDoubleQuoteC(body)}"');
      }
      sb.write('response = requests.request("$m", url');
      if (hdrs.isNotEmpty) sb.write(', headers=headers');
      if (body.isNotEmpty) sb.write(', data=data.encode("utf-8")');
      sb
        ..writeln(')')
        ..writeln('print(response.status_code)')
        ..writeln('print(response.text)');
      return sb.toString();

    case CodeGenTarget.pythonNative:
      final p = _parseUrlParts(url);
      final cls = p.scheme == 'http' ? 'HTTPConnection' : 'HTTPSConnection';
      final sb = StringBuffer()
        ..writeln('import http.client')
        ..writeln()
        ..writeln('conn = http.client.$cls("${_escapeDoubleQuoteC(p.host)}")')
        ..writeln('headers = {');
      for (final h in hdrsHost) {
        sb.writeln('    "${_escapeDoubleQuoteC(h[0])}": "${_escapeDoubleQuoteC(h[1])}",');
      }
      sb
        ..writeln('}')
        ..writeln(
          'conn.request("$m", "${_escapeDoubleQuoteC(p.path)}", ${body.isNotEmpty ? "\"${_escapeDoubleQuoteC(body)}\".encode(\"utf-8\")" : "None"}, headers)',
        )
        ..writeln('res = conn.getresponse()')
        ..writeln('print(res.status, res.read().decode("utf-8", errors="replace"))');
      return sb.toString();
  }
}

/// 断点规则 `.config` 导出（与桌面端 `qing-breakpoints` v2 格式 100% 互通）。
String exportBreakpointsConfigJson({
  required List<String> folders,
  required List<BreakpointRule> items,
  Set<String>? selectedIds,
}) {
  final scoped = selectedIds != null && selectedIds.isNotEmpty;
  final outItems = scoped
      ? items.where((b) => selectedIds.contains(b.id)).toList()
      : items;
  final usedFolders = <String>{};
  for (final it in outItems) {
    if (it.folder.isNotEmpty) usedFolders.add(it.folder);
  }
  final outFolders = scoped
      ? folders.where((f) => usedFolders.contains(f)).toList()
      : folders;
  return const JsonEncoder.withIndent('  ').convert({
    '_type': 'qing-breakpoints',
    '_version': 2,
    'folders': outFolders,
    'items': outItems.map((e) => e.toJson()).toList(),
  });
}

class BreakpointImportOutcome {
  final bool ok;
  final String? error;
  final int importedCount;
  final List<String> folders;
  final List<BreakpointRule> items;

  const BreakpointImportOutcome({
    required this.ok,
    this.error,
    this.importedCount = 0,
    this.folders = const [],
    this.items = const [],
  });
}

String _uniqFullWidthName(String base, bool Function(String) exists) {
  final clean = base.trim().isEmpty ? LocaleController.currentL10n.commonUnnamed : base.trim();
  if (!exists(clean)) return clean;
  var n = 1;
  while (exists('$clean（$n）')) {
    n++;
  }
  return '$clean（$n）';
}

/// 导入桌面端或手机端导出的断点 `.config` / JSON 文件（按全角序号去重命名，不覆盖旧数据）。
BreakpointImportOutcome importBreakpointsConfigJson({
  required String rawText,
  required List<String> existingFolders,
  required List<BreakpointRule> existingItems,
}) {
  dynamic decoded;
  try {
    decoded = jsonDecode(rawText);
  } catch (e) {
    return BreakpointImportOutcome(ok: false, error: LocaleController.currentL10n.breakpointImportInvalidJson('$e'));
  }
  List<dynamic>? rawItems;
  List<dynamic> rawFolders = const [];
  if (decoded is List) {
    rawItems = decoded;
  } else if (decoded is Map<String, dynamic>) {
    if (decoded['items'] is List) {
      rawItems = decoded['items'] as List;
    }
    if (decoded['folders'] is List) {
      rawFolders = decoded['folders'] as List;
    }
  }
  if (rawItems == null) {
    return BreakpointImportOutcome(ok: false, error: LocaleController.currentL10n.breakpointImportNoList);
  }

  final nextFolders = List<String>.from(existingFolders);
  final nextItems = List<BreakpointRule>.from(existingItems);
  final folderMap = <String, String>{};

  for (final rf in rawFolders) {
    final name = rf.toString().trim();
    if (name.isEmpty) continue;
    final mapped = _uniqFullWidthName(name, nextFolders.contains);
    folderMap[name] = mapped;
    nextFolders.add(mapped);
  }

  var imported = 0;
  final now = DateTime.now().millisecondsSinceEpoch;
  for (final raw in rawItems) {
    if (raw is! Map<String, dynamic>) continue;
    final parsed = BreakpointRule.fromJson(raw);
    final srcFolder = parsed.folder.trim();
    final dstFolder = srcFolder.isEmpty
        ? ''
        : (folderMap[srcFolder] ?? srcFolder);
    if (dstFolder.isNotEmpty && !nextFolders.contains(dstFolder)) {
      nextFolders.add(dstFolder);
    }
    final uniqName = _uniqFullWidthName(
      parsed.name.isNotEmpty ? parsed.name : parsed.matchSummary,
      (cand) => nextItems.any((e) => e.name == cand),
    );
    nextItems.add(BreakpointRule(
      id: 'bp-${now + imported}',
      name: uniqName,
      enabled: parsed.enabled,
      method: parsed.method,
      urlPattern: parsed.urlPattern,
      matchType: parsed.matchType,
      wildcardEnabled: parsed.wildcardEnabled,
      filter: parsed.filter,
      onRequest: parsed.onRequest || !parsed.onResponse,
      onResponse: parsed.onResponse,
      folder: dstFolder,
      extra: Map<String, dynamic>.from(parsed.extra),
    ));
    imported++;
  }

  if (imported == 0) {
    return BreakpointImportOutcome(ok: false, error: LocaleController.currentL10n.breakpointImportEmpty);
  }
  return BreakpointImportOutcome(
    ok: true,
    importedCount: imported,
    folders: nextFolders,
    items: nextItems,
  );
}
