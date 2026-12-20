import 'dart:async';
import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../core/code_generator.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

class _KvRow {
  final TextEditingController keyCtrl;
  final TextEditingController valCtrl;
  bool enabled;

  _KvRow(String k, String v, {this.enabled = true})
      : keyCtrl = TextEditingController(text: k),
        valCtrl = TextEditingController(text: v);

  void dispose() {
    keyCtrl.dispose();
    valCtrl.dispose();
  }
}

class _MultipartRow {
  final TextEditingController nameCtrl;
  final TextEditingController valCtrl;
  bool isFile;
  String fileName;
  String contentBase64;
  bool enabled;

  _MultipartRow({
    String name = '',
    String value = '',
    this.isFile = false,
    this.fileName = '',
    this.contentBase64 = '',
    this.enabled = true,
  })  : nameCtrl = TextEditingController(text: name),
        valCtrl = TextEditingController(text: value);

  void dispose() {
    nameCtrl.dispose();
    valCtrl.dispose();
  }
}

class _RestResult {
  final bool ok;
  final bool cancelled;
  final int statusCode;
  final String statusText;
  final String protocol;
  final List<List<String>> headers;
  final String body;
  final String bodyBase64;
  final String mime;
  final int size;
  final int durationMs;
  final String error;

  const _RestResult({
    required this.ok,
    this.cancelled = false,
    this.statusCode = 0,
    this.statusText = '',
    this.protocol = '',
    this.headers = const [],
    this.body = '',
    this.bodyBase64 = '',
    this.mime = '',
    this.size = 0,
    this.durationMs = 0,
    this.error = '',
  });

  factory _RestResult.fromResponse(Map<String, dynamic> resp) {
    final ok = resp['ok'] == true;
    final res = resp['result'] is Map ? Map<String, dynamic>.from(resp['result'] as Map) : null;
    if (res == null) {
      return _RestResult(
        ok: false,
        error: (resp['error'] ?? LocaleController.currentL10n.composerReqFailed).toString(),
      );
    }
    final rawHeaders = (res['headers'] as List?) ?? const [];
    final hdrs = <List<String>>[];
    for (final h in rawHeaders) {
      if (h is List && h.length >= 2) {
        hdrs.add([h[0].toString(), h[1].toString()]);
      }
    }
    final metrics = (res['metrics'] as Map?) ?? const {};
    final totalMs = (metrics['totalMs'] as num?)?.round() ??
        (metrics['durationMs'] as num?)?.round() ??
        0;
    return _RestResult(
      ok: ok && (res['error'] ?? '').toString().isEmpty,
      cancelled: res['cancelled'] == true,
      statusCode: (res['statusCode'] as num?)?.toInt() ?? 0,
      statusText: (res['statusText'] ?? '').toString(),
      protocol: (res['protocol'] ?? '').toString(),
      headers: hdrs,
      body: (res['body'] ?? '').toString(),
      bodyBase64: (res['bodyBase64'] ?? '').toString(),
      mime: (res['mime'] ?? '').toString(),
      size: (res['size'] as num?)?.toInt() ?? 0,
      durationMs: totalMs,
      error: (res['error'] ?? resp['error'] ?? '').toString(),
    );
  }
}

/// REST 请求构造器（全面接入嵌入式内核 `/api/rest/*` 引擎）：
/// - 集合/文件夹管理、Postman/OpenAPI 导入导出、发送历史、环境变量 `{{var}}` 与 Cookie Jar
/// - Params / Headers / Auth (Bearer/Basic/API Key) / Body (JSON/Form/Multipart/Binary/Raw)
/// - 支持发送中实时取消、批量发送 N 次、cURL 导入、21 语言代码生成与旧版收藏自动迁移
class ComposerPage extends StatefulWidget {
  final CaptureController ctrl;
  final FlowItem? initialFlow;

  const ComposerPage({
    super.key,
    required this.ctrl,
    this.initialFlow,
  });

  @override
  State<ComposerPage> createState() => _ComposerPageState();
}

class _ComposerPageState extends State<ComposerPage> {
  static const _methods = [
    'GET',
    'POST',
    'PUT',
    'PATCH',
    'DELETE',
    'HEAD',
    'OPTIONS',
  ];
  static const _kLegacyFavorites = 'qing_composer_favorites_v1';
  static const _kMigratedFlag = 'qing_composer_migrated_v2';

  String _method = 'GET';
  String _protocol = 'auto'; // auto | http1 | http2
  String _reqTab = 'params'; // params | headers | auth | body
  String _bodyMode = 'none'; // none | json | urlencode | multipart | binary | text
  String _authMode = 'none'; // none | bearer | basic | apikey
  int _apiKeyTarget = 0; // 0=Header, 1=Query
  String _respTab = 'body'; // body | headers | cookies
  String _respBodyView = 'pretty'; // pretty | tree | hex | image

  late final TextEditingController _urlCtrl;
  late final TextEditingController _bodyCtrl;
  late final TextEditingController _bearerCtrl;
  late final TextEditingController _basicUserCtrl;
  late final TextEditingController _basicPassCtrl;
  late final TextEditingController _apiKeyNameCtrl;
  late final TextEditingController _apiKeyValCtrl;

  final List<_KvRow> _params = [];
  final List<_KvRow> _headers = [];
  final List<_KvRow> _formRows = [];
  final List<_MultipartRow> _mpRows = [];
  String _binaryFileName = '';
  String _binaryBase64 = '';

  bool _syncingUrl = false;
  bool _sending = false;
  String _activeReqId = '';
  _RestResult? _result;
  String _activeEnvName = '';

  @override
  void initState() {
    super.initState();
    _bearerCtrl = TextEditingController();
    _basicUserCtrl = TextEditingController();
    _basicPassCtrl = TextEditingController();
    _apiKeyNameCtrl = TextEditingController();
    _apiKeyValCtrl = TextEditingController();

    final f = widget.initialFlow;
    if (f != null) {
      final m = f.method.trim().toUpperCase();
      _method = m.isNotEmpty ? m : 'GET';
      _urlCtrl = TextEditingController(text: f.url);
      _bodyCtrl = TextEditingController(text: f.reqBody);
      for (final h in f.reqHeaders) {
        if (h.length < 2) continue;
        final kl = h[0].trim().toLowerCase();
        if (kl == 'host' || kl == 'content-length') continue;
        _headers.add(_KvRow(h[0], h[1]));
      }
      _bodyMode = _detectBodyMode(f.reqBody, f.reqContentType);
      if (_bodyMode == 'urlencode') _populateForm(f.reqBody);
      if (f.reqBody.isNotEmpty) _reqTab = 'body';
    } else {
      _urlCtrl = TextEditingController(text: 'https://httpbin.org/get');
      _bodyCtrl = TextEditingController();
      _headers.add(_KvRow('User-Agent', 'Qing-Mobile/1.0'));
      _headers.add(_KvRow('Accept', '*/*'));
    }
    _syncParamsFromUrl(_urlCtrl.text);
    _urlCtrl.addListener(_onUrlChanged);
    _initEngineData();
  }

  @override
  void dispose() {
    _urlCtrl.removeListener(_onUrlChanged);
    _urlCtrl.dispose();
    _bodyCtrl.dispose();
    _bearerCtrl.dispose();
    _basicUserCtrl.dispose();
    _basicPassCtrl.dispose();
    _apiKeyNameCtrl.dispose();
    _apiKeyValCtrl.dispose();
    for (final r in _params) {
      r.dispose();
    }
    for (final r in _headers) {
      r.dispose();
    }
    for (final r in _formRows) {
      r.dispose();
    }
    for (final r in _mpRows) {
      r.dispose();
    }
    super.dispose();
  }

  Future<void> _initEngineData() async {
    await _migrateLegacyFavoritesOnce();
    await _refreshActiveEnvName();
  }

  Future<void> _migrateLegacyFavoritesOnce() async {
    try {
      final sp = await SharedPreferences.getInstance();
      if (sp.getBool(_kMigratedFlag) == true) return;
      final favRaw = sp.getString(_kLegacyFavorites);
      if (favRaw != null && favRaw.isNotEmpty) {
        final favs = (jsonDecode(favRaw) as List).whereType<Map>().toList();
        if (favs.isNotEmpty) {
          final existing = await widget.ctrl.api.fetchRestCollections();
          final apiNodes = favs.map((m) {
            final now = DateTime.now().millisecondsSinceEpoch;
            final rawHeaders = ((m['headers'] as List?) ?? const [])
                .whereType<List>()
                .where((e) => e.length >= 2)
                .map((e) => {'key': '${e[0]}', 'value': '${e[1]}'})
                .toList();
            return {
              'id': 'api_${m['id'] ?? now}',
              'name': (m['name'] ?? m['url'] ?? LocaleController.currentL10n.composerFavoriteFallback).toString(),
              'type': 'api',
              'api': {
                'id': 'api_${m['id'] ?? now}',
                'type': 'api',
                'name': (m['name'] ?? m['url'] ?? LocaleController.currentL10n.composerFavoriteFallback).toString(),
                'method': (m['method'] ?? 'GET').toString(),
                'url': {'base': (m['url'] ?? '').toString()},
                'headers': rawHeaders,
                'body': {
                  'mode': _mapLegacyBodyMode((m['bodyMode'] ?? 'none').toString()),
                  'text': (m['body'] ?? '').toString(),
                },
                'auth': {'mode': 'none'},
              },
            };
          }).toList();
          final migrated = {
            'id': 'col_legacy_migrated',
            'name': LocaleController.currentL10n.composerLegacyMigrated,
            'type': 'collection',
            'items': apiNodes,
          };
          final next = [
            ...existing.where((c) => c['id'] != 'col_legacy_migrated'),
            migrated,
          ];
          final saved = await widget.ctrl.api.saveRestCollections(next);
          if (!saved) return;
        }
      }
      await sp.setBool(_kMigratedFlag, true);
    } catch (_) {}
  }

  String _mapLegacyBodyMode(String m) => switch (m) {
        'form' => 'urlencode',
        'raw' => 'text',
        'json' => 'json',
        _ => 'none',
      };

  Future<void> _refreshActiveEnvName() async {
    final envData = await widget.ctrl.api.fetchRestEnvironments();
    if (!mounted || envData == null) return;
    final activeId = (envData['activatedId'] ?? '').toString();
    final envs = ((envData['environments'] as List?) ?? const []).whereType<Map>();
    var name = '';
    for (final e in envs) {
      if (e['id']?.toString() == activeId && activeId != 'environment-global') {
        name = (e['name'] ?? '').toString();
        break;
      }
    }
    setState(() => _activeEnvName = name);
  }

  String _detectBodyMode(String body, String ct) {
    final c = ct.toLowerCase();
    if (c.contains('application/x-www-form-urlencoded')) return 'urlencode';
    if (c.contains('multipart/')) return 'multipart';
    if (c.contains('json') || looksLikeJsonText(body)) return 'json';
    if (body.trim().isEmpty) return 'none';
    return 'text';
  }

  void _syncParamsFromUrl(String rawUrl) {
    final (_, parsed) = splitUrlQuery(rawUrl);
    for (final r in _params) {
      r.dispose();
    }
    _params.clear();
    for (final (k, v) in parsed) {
      _params.add(_KvRow(k, v));
    }
  }

  void _syncUrlFromParams() {
    _syncingUrl = true;
    final next = composeUrlWithQuery(
      _urlCtrl.text.trim(),
      _params.map((r) => (r.keyCtrl.text, r.valCtrl.text, r.enabled)).toList(),
    );
    _urlCtrl.value = TextEditingValue(
      text: next,
      selection: TextSelection.collapsed(offset: next.length),
    );
    _syncingUrl = false;
  }

  void _populateForm(String body) {
    for (final r in _formRows) {
      r.dispose();
    }
    _formRows.clear();
    for (final e in parseUrlEncodedForm(body)) {
      _formRows.add(_KvRow(e.key, e.value));
    }
    if (_formRows.isEmpty) _formRows.add(_KvRow('', ''));
  }

  void _onUrlChanged() {
    if (_syncingUrl) return;
    setState(() => _syncParamsFromUrl(_urlCtrl.text));
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg), duration: const Duration(seconds: 2)),
    );
  }

  Map<String, dynamic> _buildApiItem({String? customName}) {
    final (baseUrl, _) = splitUrlQuery(_urlCtrl.text.trim());
    final queryItems = _params
        .where((r) => r.keyCtrl.text.trim().isNotEmpty)
        .map((r) => {
              'key': r.keyCtrl.text.trim(),
              'value': r.valCtrl.text,
              'disabled': !r.enabled,
            })
        .toList();
    final headerItems = _headers
        .where((r) => r.keyCtrl.text.trim().isNotEmpty)
        .map((r) => {
              'key': r.keyCtrl.text.trim(),
              'value': r.valCtrl.text,
              'disabled': !r.enabled,
            })
        .toList();

    final bodyMap = <String, dynamic>{'mode': _bodyMode};
    if (_bodyMode == 'json' || _bodyMode == 'text') {
      bodyMap['text'] = _bodyCtrl.text;
    } else if (_bodyMode == 'urlencode') {
      bodyMap['urlencodes'] = _formRows
          .where((r) => r.keyCtrl.text.trim().isNotEmpty)
          .map((r) => {
                'key': r.keyCtrl.text.trim(),
                'value': r.valCtrl.text,
                'disabled': !r.enabled,
              })
          .toList();
    } else if (_bodyMode == 'multipart') {
      bodyMap['multiparts'] = _mpRows
          .where((r) => r.nameCtrl.text.trim().isNotEmpty)
          .map((r) => {
                'type': r.isFile ? 2 : 0,
                'name': r.nameCtrl.text.trim(),
                if (!r.isFile) 'payload': r.valCtrl.text,
                if (r.isFile) 'fileName': r.fileName,
                if (r.isFile) 'contentBase64': r.contentBase64,
                'disabled': !r.enabled,
              })
          .toList();
    } else if (_bodyMode == 'binary' && _binaryBase64.isNotEmpty) {
      bodyMap['fileName'] = _binaryFileName;
      bodyMap['contentBase64'] = _binaryBase64;
    }

    final authMap = <String, dynamic>{'mode': _authMode};
    if (_authMode == 'bearer') {
      authMap['bearer'] = {'token': _bearerCtrl.text.trim()};
    } else if (_authMode == 'basic') {
      authMap['basic'] = {
        'key': _basicUserCtrl.text,
        'value': _basicPassCtrl.text,
      };
    } else if (_authMode == 'apikey') {
      authMap['apikey'] = {
        'key': _apiKeyNameCtrl.text.trim(),
        'value': _apiKeyValCtrl.text,
        'type': _apiKeyTarget,
      };
    }

    final now = DateTime.now().millisecondsSinceEpoch;
    return {
      'id': 'req_$now',
      'type': 'api',
      'name': customName ?? '$_method $baseUrl',
      'method': _method,
      'url': {
        'base': baseUrl,
        if (queryItems.isNotEmpty) 'query': queryItems,
      },
      'headers': headerItems,
      'body': bodyMap,
      'auth': authMap,
      'settings': {
        'protocol': _protocol,
        'proxy': {'type': 'debug'},
        'maxRedirect': 10,
        'autoSave': true,
        'autoCookie': true,
        'sslVerify': false,
        'timeoutMs': 30000,
      },
    };
  }

  Future<void> _sendOrCancel() async {
    if (_sending) {
      if (_activeReqId.isNotEmpty) {
        await widget.ctrl.api.restCancelRequest(_activeReqId);
      }
      return;
    }
    final url = _urlCtrl.text.trim();
    if (url.isEmpty) {
      _toast(LocaleController.currentL10n.composerNeedUrl);
      return;
    }
    final reqId = 'mob_${DateTime.now().microsecondsSinceEpoch}';
    setState(() {
      _sending = true;
      _activeReqId = reqId;
      _result = null;
    });
    final resp = await widget.ctrl.api.restSendSpec(
      reqId: reqId,
      apiItem: _buildApiItem(),
    );
    if (!mounted) return;
    final parsed = _RestResult.fromResponse(resp);
    setState(() {
      _sending = false;
      _activeReqId = '';
      _result = parsed;
      _respTab = 'body';
      _respBodyView = parsed.mime.toLowerCase().startsWith('image/') &&
              parsed.bodyBase64.isNotEmpty
          ? 'image'
          : (looksLikeJsonText(parsed.body) ? 'pretty' : 'pretty');
    });
    widget.ctrl.refreshFlows();
  }

  Future<void> _batchSendDialog() async {
    if (_sending) return;
    if (_urlCtrl.text.trim().isEmpty) {
      _toast(LocaleController.currentL10n.composerNeedUrl);
      return;
    }
    var count = 5;
    final confirmed = await showDialog<int>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) => AlertDialog(
          title: Text(AppLocalizations.of(ctx)!.composerBatchTitle),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(AppLocalizations.of(ctx)!.composerBatchDesc(count)),
              Slider(
                min: 2,
                max: 20,
                divisions: 18,
                value: count.toDouble(),
                label: AppLocalizations.of(ctx)!.composerBatchTimes(count),
                onChanged: (v) => setDlg(() => count = v.round()),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text(AppLocalizations.of(ctx)!.commonCancel)),
            FilledButton(onPressed: () => Navigator.pop(ctx, count), child: Text(AppLocalizations.of(ctx)!.composerStartSend)),
          ],
        ),
      ),
    );
    if (confirmed == null || !mounted) return;
    setState(() => _sending = true);
    var okCount = 0;
    var doneCount = 0;
    var totalMs = 0;
    _RestResult? last;
    for (var i = 0; i < confirmed; i++) {
      if (!_sending) break;
      final reqId = 'mob_b_${DateTime.now().microsecondsSinceEpoch}_$i';
      _activeReqId = reqId;
      final resp = await widget.ctrl.api.restSendSpec(
        reqId: reqId,
        apiItem: _buildApiItem(),
      );
      doneCount++;
      last = _RestResult.fromResponse(resp);
      if (last.ok) okCount++;
      totalMs += last.durationMs;
      if (!mounted) return;
      if (!_sending) break;
    }
    _activeReqId = '';
    setState(() {
      _sending = false;
      if (last != null) _result = last;
    });
    final avg = doneCount > 0 ? (totalMs / doneCount).round() : 0;
    _toast(LocaleController.currentL10n.composerBatchDone(okCount, doneCount, avg));
    unawaited(widget.ctrl.syncFlowsSnapshot());
  }

  void _applyApiItem(Map<String, dynamic> api) {
    final urlObj = api['url'];
    final base = urlObj is Map ? (urlObj['base'] ?? '').toString() : (urlObj ?? '').toString();
    final qList = urlObj is Map && urlObj['query'] is List ? (urlObj['query'] as List) : const [];
    final fullUrl = qList.isEmpty
        ? base
        : composeUrlWithQuery(
            base,
            qList
                .whereType<Map>()
                .map((q) => ('${q['key'] ?? ''}', '${q['value'] ?? ''}', q['disabled'] != true))
                .toList(),
          );
    setState(() {
      _method = (api['method'] ?? 'GET').toString().toUpperCase();
      _syncingUrl = true;
      _urlCtrl.text = fullUrl;
      if (qList.isNotEmpty) {
        for (final r in _params) {
          r.dispose();
        }
        _params.clear();
        for (final q in qList.whereType<Map>()) {
          _params.add(_KvRow(
            '${q['key'] ?? ''}',
            '${q['value'] ?? ''}',
            enabled: q['disabled'] != true,
          ));
        }
      } else {
        _syncParamsFromUrl(fullUrl);
      }
      _syncingUrl = false;

      for (final r in _headers) {
        r.dispose();
      }
      _headers.clear();
      for (final h in ((api['headers'] as List?) ?? const []).whereType<Map>()) {
        final k = '${h['key'] ?? ''}';
        if (k.trim().isEmpty) continue;
        _headers.add(_KvRow(k, '${h['value'] ?? ''}', enabled: h['disabled'] != true));
      }

      // 先彻底重置上一个请求的 Body 与 Auth 状态，防止串数据
      for (final r in _formRows) {
        r.dispose();
      }
      _formRows.clear();
      for (final r in _mpRows) {
        r.dispose();
      }
      _mpRows.clear();
      _binaryBase64 = '';
      _binaryFileName = '';
      _bearerCtrl.clear();
      _basicUserCtrl.clear();
      _basicPassCtrl.clear();
      _apiKeyNameCtrl.clear();
      _apiKeyValCtrl.clear();
      _apiKeyTarget = 0;

      final bodyObj = (api['body'] as Map?) ?? const {};
      _bodyMode = (bodyObj['mode'] ?? 'none').toString();
      if (_bodyMode == 'raw') _bodyMode = 'text';
      _bodyCtrl.text = (bodyObj['text'] ?? '').toString();
      if (_bodyMode == 'urlencode') {
        for (final f in ((bodyObj['urlencodes'] as List?) ?? const []).whereType<Map>()) {
          _formRows.add(_KvRow('${f['key'] ?? ''}', '${f['value'] ?? ''}', enabled: f['disabled'] != true));
        }
      } else if (_bodyMode == 'multipart') {
        for (final f in ((bodyObj['multiparts'] as List?) ?? const []).whereType<Map>()) {
          _mpRows.add(
            _MultipartRow(
              name: '${f['key'] ?? ''}',
              value: '${f['value'] ?? ''}',
              enabled: f['disabled'] != true,
              isFile: f['type'] == 'file' || '${f['fileName'] ?? ''}'.isNotEmpty,
              fileName: '${f['fileName'] ?? ''}',
              contentBase64: '${f['contentBase64'] ?? ''}',
            ),
          );
        }
      } else if (_bodyMode == 'binary') {
        _binaryFileName = (bodyObj['fileName'] ?? '').toString();
        _binaryBase64 = (bodyObj['contentBase64'] ?? '').toString();
      }

      final settingsObj = (api['settings'] as Map?) ?? const {};
      final proto = (settingsObj['protocol'] ?? '').toString().toLowerCase();
      if (proto == 'http1' || proto == 'http2' || proto == 'auto') {
        _protocol = proto;
      }

      final authObj = (api['auth'] as Map?) ?? const {};
      _authMode = (authObj['mode'] ?? 'none').toString();
      if (_authMode == 'inherit') _authMode = 'none';
      if (authObj['bearer'] is Map) {
        _bearerCtrl.text = (authObj['bearer']['token'] ?? '').toString();
      }
      if (authObj['basic'] is Map) {
        _basicUserCtrl.text = (authObj['basic']['key'] ?? '').toString();
        _basicPassCtrl.text = (authObj['basic']['value'] ?? '').toString();
      }
      if (authObj['apikey'] is Map) {
        _apiKeyNameCtrl.text = (authObj['apikey']['key'] ?? '').toString();
        _apiKeyValCtrl.text = (authObj['apikey']['value'] ?? '').toString();
        _apiKeyTarget = (authObj['apikey']['type'] as num?)?.toInt() ?? 0;
      }
    });
  }

  Future<void> _showImportCurlDialog() async {
    final ctrl = TextEditingController();
    final cmd = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.composerImportCurlTitle),
        content: TextField(
          controller: ctrl,
          minLines: 4,
          maxLines: 8,
          style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
          decoration: const InputDecoration(
            hintText: "curl -X POST 'https://api.example.com' -d '{\"a\":1}'",
            border: OutlineInputBorder(),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(AppLocalizations.of(ctx)!.commonCancel)),
          FilledButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: Text(AppLocalizations.of(ctx)!.composerParseFill)),
        ],
      ),
    );
    ctrl.dispose();
    if (cmd == null || cmd.isEmpty || !mounted) return;
    final p = await widget.ctrl.api.parseRestCurl(cmd);
    if (!mounted) return;
    if (!p.ok) {
      _toast(p.error.isNotEmpty ? p.error : LocaleController.currentL10n.kernelApiParseCurlFailed);
      return;
    }
    if (p.rawApi != null) {
      _applyApiItem(p.rawApi!);
    } else {
      _applyApiItem({
        'method': p.method,
        'url': {'base': p.url},
        'headers': p.headers.map((h) => {'key': h[0], 'value': h[1]}).toList(),
        'body': {
          'mode': p.bodyMode == 'form'
              ? 'urlencode'
              : (p.bodyMode == 'raw' ? 'text' : p.bodyMode),
          'text': p.body,
        },
      });
    }
    _toast(LocaleController.currentL10n.composerImportedCurl);
  }

  Future<void> _showCollectionsAndHistorySheet() async {
    var tab = 'collections';
    var cols = await widget.ctrl.api.fetchRestCollections();
    var hist = await widget.ctrl.api.fetchRestHistory();
    if (!mounted) return;

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          final accent = Theme.of(ctx).colorScheme.primary;
          Future<void> reload() async {
            cols = await widget.ctrl.api.fetchRestCollections();
            hist = await widget.ctrl.api.fetchRestHistory();
            setSheet(() {});
          }

          Future<void> saveCurrentToCol() async {
            final nameCtrl = TextEditingController(
              text: '$_method ${Uri.tryParse(_urlCtrl.text.trim())?.path ?? ""}',
            );
            final name = await showDialog<String>(
              context: ctx,
              builder: (dctx) => AlertDialog(
                title: Text(AppLocalizations.of(dctx)!.composerSaveToColTitle),
                content: TextField(
                  controller: nameCtrl,
                  autofocus: true,
                  decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.composerReqNameLabel, isDense: true),
                ),
                actions: [
                  TextButton(onPressed: () => Navigator.pop(dctx), child: Text(AppLocalizations.of(dctx)!.commonCancel)),
                  FilledButton(onPressed: () => Navigator.pop(dctx, nameCtrl.text.trim()), child: Text(AppLocalizations.of(dctx)!.commonSave)),
                ],
              ),
            );
            nameCtrl.dispose();
            if (name == null || name.isEmpty) return;
            final apiItem = _buildApiItem(customName: name);
            final node = {
              'id': apiItem['id'],
              'name': name,
              'type': 'api',
              'api': apiItem,
            };
            if (cols.isEmpty) {
              cols = [
                {
                  'id': 'col_default',
                  'name': LocaleController.currentL10n.composerDefaultColName,
                  'type': 'collection',
                  'items': [node],
                },
              ];
            } else {
              final first = Map<String, dynamic>.from(cols.first);
              final items = List<dynamic>.from((first['items'] as List?) ?? const []);
              items.insert(0, node);
              first['items'] = items;
              cols = [first, ...cols.skip(1)];
            }
            await widget.ctrl.api.saveRestCollections(cols);
            await reload();
            _toast(LocaleController.currentL10n.composerSavedToCol(name));
          }

          Future<void> importCollectionFile() async {
            final picked = await NativeBridge.pickTextFile();
            if (picked['ok'] != true) return;
            final content = (picked['content'] as String?) ?? '';
            final fileName = (picked['name'] as String?) ?? 'imported';
            final res = await widget.ctrl.api.importRestCollection(content, name: fileName);
            if (res['ok'] == true) {
              _toast(LocaleController.currentL10n.composerImportColOk);
              await reload();
            } else {
              _toast(LocaleController.currentL10n.commonImportFailedErr('${res['error'] ?? LocaleController.currentL10n.throttleUnsupportedFmt}'));
            }
          }

          return DraggableScrollableSheet(
            expand: false,
            initialChildSize: 0.78,
            minChildSize: 0.45,
            maxChildSize: 0.94,
            builder: (ctx, sc) => Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
              child: Column(
                children: [
                  QingSheetHeader(
                    title: AppLocalizations.of(ctx)!.composerColHistoryTitle,
                    subtitle: AppLocalizations.of(ctx)!.composerColHistorySub,
                    trailing: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        IconButton(
                          tooltip: AppLocalizations.of(ctx)!.composerImportColTip,
                          icon: const Icon(Icons.file_open_outlined, size: 19),
                          onPressed: importCollectionFile,
                        ),
                        IconButton(
                          tooltip: AppLocalizations.of(ctx)!.composerSaveCurrentTip,
                          icon: Icon(Icons.bookmark_add_outlined, size: 20, color: accent),
                          onPressed: saveCurrentToCol,
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 8),
                  QingSegmentedTabs<String>(
                    items: [
                      ('collections', AppLocalizations.of(ctx)!.composerTabCols(cols.length)),
                      ('history', AppLocalizations.of(ctx)!.composerTabHist(hist.length)),
                    ],
                    selected: tab,
                    onChanged: (v) => setSheet(() => tab = v),
                  ),
                  const SizedBox(height: 8),
                  Expanded(
                    child: tab == 'collections'
                        ? (cols.isEmpty
                            ? QingEmptyState(
                                icon: Icons.folder_open_rounded,
                                title: AppLocalizations.of(ctx)!.composerNoColsTitle,
                                subtitle: AppLocalizations.of(ctx)!.composerNoColsSub,
                              )
                            : ListView(
                                controller: sc,
                                children: cols.map((col) {
                                  final items = ((col['items'] as List?) ?? const []).whereType<Map>().toList();
                                  return Card(
                                    margin: const EdgeInsets.only(bottom: 8),
                                    child: ExpansionTile(
                                      initiallyExpanded: true,
                                      title: Text(
                                        '${col['name'] ?? AppLocalizations.of(ctx)!.composerColFallback} (${items.length})',
                                        style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700),
                                      ),
                                      children: items.map((it) {
                                        final api = it['api'] is Map
                                            ? Map<String, dynamic>.from(it['api'] as Map)
                                            : null;
                                        if (api == null) return const SizedBox.shrink();
                                        final m = (api['method'] ?? 'GET').toString();
                                        return ListTile(
                                          dense: true,
                                          leading: QingBadgeTag(text: m, color: methodColor(m), mono: true),
                                          title: Text(
                                            (it['name'] ?? api['name'] ?? '').toString(),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: const TextStyle(fontSize: 12.8),
                                          ),
                                          onTap: () {
                                            _applyApiItem(api);
                                            Navigator.pop(ctx);
                                          },
                                        );
                                      }).toList(),
                                    ),
                                  );
                                }).toList(),
                              ))
                        : (hist.isEmpty
                            ? QingEmptyState(
                                icon: Icons.history_rounded,
                                title: AppLocalizations.of(ctx)!.composerNoHistTitle,
                                subtitle: AppLocalizations.of(ctx)!.composerNoHistSub,
                              )
                            : Column(
                                children: [
                                  Align(
                                    alignment: Alignment.centerRight,
                                    child: TextButton(
                                      onPressed: () async {
                                        await widget.ctrl.api.clearRestHistory();
                                        await reload();
                                      },
                                      child: Text(AppLocalizations.of(ctx)!.composerClearHistory),
                                    ),
                                  ),
                                  Expanded(
                                    child: ListView.separated(
                                      controller: sc,
                                      itemCount: hist.length,
                                      separatorBuilder: (_, _) => const Divider(height: 1),
                                      itemBuilder: (_, i) {
                                        final h = hist[i];
                                        final m = (h['method'] ?? 'GET').toString();
                                        return ListTile(
                                          dense: true,
                                          leading: QingBadgeTag(text: m, color: methodColor(m), mono: true),
                                          title: Text(
                                            (h['url'] ?? h['name'] ?? '').toString(),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                                          ),
                                          subtitle: Text(
                                            '${h['statusCode'] ?? 0} · ${(h['durationMs'] as num?)?.round() ?? 0}ms',
                                            style: const TextStyle(fontSize: 11),
                                          ),
                                          onTap: () {
                                            final rawReq = h['request'] ?? h['api'];
                                            if (rawReq is Map) {
                                              _applyApiItem(Map<String, dynamic>.from(rawReq));
                                            } else {
                                              _applyApiItem({'method': m, 'url': {'base': h['url'] ?? ''}});
                                            }
                                            Navigator.pop(ctx);
                                          },
                                        );
                                      },
                                    ),
                                  ),
                                ],
                              )),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Future<void> _showEnvironmentsSheet() async {
    var envData = await widget.ctrl.api.fetchRestEnvironments() ??
        {'environments': [], 'activatedId': ''};
    final builtins = await widget.ctrl.api.fetchRestBuiltins();
    if (!mounted) return;

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          final envs = ((envData['environments'] as List?) ?? const [])
              .whereType<Map>()
              .map((e) => Map<String, dynamic>.from(e))
              .toList();
          final activeId = (envData['activatedId'] ?? '').toString();

          Future<void> addEnv() async {
            final nameCtrl = TextEditingController();
            final kCtrl = TextEditingController(text: 'baseUrl');
            final vCtrl = TextEditingController(text: 'https://api.example.com');
            final ok = await showDialog<bool>(
              context: ctx,
              builder: (dctx) => AlertDialog(
                title: Text(AppLocalizations.of(dctx)!.composerNewEnvTitle),
                content: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    TextField(controller: nameCtrl, decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.composerEnvNameLabel, isDense: true)),
                    const SizedBox(height: 8),
                    TextField(controller: kCtrl, decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.composerInitVarKey, isDense: true)),
                    const SizedBox(height: 8),
                    TextField(controller: vCtrl, decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.composerInitVarVal, isDense: true)),
                  ],
                ),
                actions: [
                  TextButton(onPressed: () => Navigator.pop(dctx, false), child: Text(AppLocalizations.of(dctx)!.commonCancel)),
                  FilledButton(onPressed: () => Navigator.pop(dctx, true), child: Text(AppLocalizations.of(dctx)!.composerCreateBtn)),
                ],
              ),
            );
            final name = nameCtrl.text.trim();
            final k = kCtrl.text.trim();
            final v = vCtrl.text;
            nameCtrl.dispose();
            kCtrl.dispose();
            vCtrl.dispose();
            if (ok != true || name.isEmpty) return;
            final id = 'env_${DateTime.now().millisecondsSinceEpoch}';
            envs.add({
              'id': id,
              'name': name,
              'variables': [
                if (k.isNotEmpty) {'name': k, 'value': v, 'enabled': true},
              ],
            });
            envData = {'environments': envs, 'activatedId': id};
            await widget.ctrl.api.saveRestEnvironments(envData);
            await widget.ctrl.api.activateRestEnvironment(id);
            await _refreshActiveEnvName();
            setSheet(() {});
          }

          return DraggableScrollableSheet(
            expand: false,
            initialChildSize: 0.72,
            minChildSize: 0.42,
            maxChildSize: 0.92,
            builder: (ctx, sc) => ListView(
              controller: sc,
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
              children: [
                QingSheetHeader(
                  title: AppLocalizations.of(ctx)!.composerEnvTitle,
                  subtitle: AppLocalizations.of(ctx)!.composerEnvSub,
                  trailing: TextButton.icon(
                    onPressed: addEnv,
                    icon: const Icon(Icons.add_rounded, size: 17),
                    label: Text(AppLocalizations.of(ctx)!.composerNewEnvBtn),
                  ),
                ),
                const SizedBox(height: 8),
                for (final env in envs)
                  Card(
                    margin: const EdgeInsets.only(bottom: 8),
                    child: ListTile(
                      leading: Icon(
                        env['id'] == activeId
                            ? Icons.radio_button_checked_rounded
                            : Icons.radio_button_off_rounded,
                        color: env['id'] == activeId ? Theme.of(ctx).colorScheme.primary : null,
                      ),
                      title: Text('${env['name'] ?? env['id']}'),
                      subtitle: Text(
                        AppLocalizations.of(ctx)!.composerVarCount(((env['variables'] as List?) ?? const []).length),
                        style: const TextStyle(fontSize: 11.5),
                      ),
                      onTap: () async {
                        final id = '${env['id']}';
                        await widget.ctrl.api.activateRestEnvironment(id);
                        envData = {'environments': envs, 'activatedId': id};
                        await _refreshActiveEnvName();
                        setSheet(() {});
                      },
                    ),
                  ),
                if (builtins.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  QingSectionHeader(title: AppLocalizations.of(ctx)!.composerBuiltinDynVars),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: builtins.map((b) {
                      final name = (b['name'] ?? b['key'] ?? '').toString();
                      return ActionChip(
                        visualDensity: VisualDensity.compact,
                        label: Text('{{$name}}', style: const TextStyle(fontSize: 11.5, fontFamily: 'monospace')),
                        onPressed: () {
                          Clipboard.setData(ClipboardData(text: '{{$name}}'));
                          _toast(LocaleController.currentL10n.commonCopiedLabel('{{$name}}'));
                        },
                      );
                    }).toList(),
                  ),
                ],
              ],
            ),
          );
        },
      ),
    );
  }

  Future<void> _showCookiesSheet() async {
    var cookies = await widget.ctrl.api.fetchRestCookies();
    if (!mounted) return;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => DraggableScrollableSheet(
          expand: false,
          initialChildSize: 0.65,
          minChildSize: 0.4,
          maxChildSize: 0.9,
          builder: (ctx, sc) => Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(
              children: [
                QingSheetHeader(
                  title: 'Cookie Jar (${cookies.length})',
                  subtitle: AppLocalizations.of(ctx)!.composerCookieJarSub,
                  trailing: cookies.isEmpty
                      ? null
                      : TextButton(
                          onPressed: () async {
                            final ok = await showDangerConfirmDialog(
                              ctx,
                              title: AppLocalizations.of(ctx)!.composerClearCookiesTitle,
                              message: AppLocalizations.of(ctx)!.composerClearCookiesMsg,
                            );
                            if (ok) {
                              await widget.ctrl.api.saveRestCookies([]);
                              cookies = [];
                              setSheet(() {});
                            }
                          },
                          child: Text(AppLocalizations.of(ctx)!.commonClear),
                        ),
                ),
                const SizedBox(height: 8),
                Expanded(
                  child: cookies.isEmpty
                      ? QingEmptyState(
                          icon: Icons.cookie_outlined,
                          title: AppLocalizations.of(ctx)!.composerNoCookiesTitle,
                          subtitle: AppLocalizations.of(ctx)!.composerNoCookiesSub,
                        )
                      : ListView.separated(
                          controller: sc,
                          itemCount: cookies.length,
                          separatorBuilder: (_, _) => const Divider(height: 1),
                          itemBuilder: (_, i) {
                            final c = cookies[i];
                            return ListTile(
                              dense: true,
                              title: Text(
                                '${c['name'] ?? ''} = ${c['value'] ?? ''}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(fontSize: 12.2, fontFamily: 'monospace'),
                              ),
                              subtitle: Text(
                                '${c['domain'] ?? ''}${c['path'] ?? ''}',
                                style: const TextStyle(fontSize: 11),
                              ),
                              trailing: IconButton(
                                icon: const Icon(Icons.delete_outline_rounded, size: 18),
                                onPressed: () async {
                                  cookies = List.from(cookies)..removeAt(i);
                                  await widget.ctrl.api.saveRestCookies(cookies);
                                  setSheet(() {});
                                },
                              ),
                            );
                          },
                        ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final res = _result;

    return Scaffold(
      appBar: AppBar(
        titleSpacing: 0,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(AppLocalizations.of(context)!.composerTitle),
            if (_activeEnvName.isNotEmpty)
              Text(
                AppLocalizations.of(context)!.composerCurrentEnv(_activeEnvName),
                style: TextStyle(
                  fontSize: 11,
                  color: readableAccentText(accent, theme.brightness),
                ),
              ),
          ],
        ),
        actions: [
          IconButton(
            tooltip: AppLocalizations.of(context)!.composerColHistoryTitle,
            icon: const Icon(Icons.folder_copy_outlined, size: 20),
            onPressed: _showCollectionsAndHistorySheet,
          ),
          IconButton(
            tooltip: AppLocalizations.of(context)!.composerEnvTip,
            icon: const Icon(Icons.layers_outlined, size: 20),
            onPressed: _showEnvironmentsSheet,
          ),
          PopupMenuButton<String>(
            onSelected: (act) {
              switch (act) {
                case 'cookies':
                  _showCookiesSheet();
                case 'curl':
                  _showImportCurlDialog();
                case 'batch':
                  _batchSendDialog();
                case 'codegen':
                  showCodeGenSheet(
                    context,
                    method: _method,
                    url: _urlCtrl.text.trim(),
                    headers: _headers.where((h) => h.enabled).map((h) => [h.keyCtrl.text, h.valCtrl.text]).toList(),
                    body: _bodyCtrl.text,
                  );
              }
            },
            itemBuilder: (_) => [
              PopupMenuItem(value: 'cookies', child: Text('Cookie Jar')),
              PopupMenuItem(value: 'curl', child: Text(AppLocalizations.of(context)!.composerImportCurlTitle)),
              PopupMenuItem(value: 'batch', child: Text(AppLocalizations.of(context)!.composerMenuBatchN)),
              PopupMenuItem(value: 'codegen', child: Text(AppLocalizations.of(context)!.flowDetailMenuCodeGen21)),
            ],
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 30),
        children: [
          // 顶部方法 + URL + 发送/取消
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                children: [
                  Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 8),
                        decoration: BoxDecoration(
                          border: Border.all(color: theme.colorScheme.outlineVariant),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: DropdownButtonHideUnderline(
                          child: DropdownButton<String>(
                            value: _methods.contains(_method) ? _method : _methods.first,
                            isDense: true,
                            items: _methods
                                .map((m) => DropdownMenuItem(
                                      value: m,
                                      child: Text(
                                        m,
                                        style: TextStyle(
                                          fontWeight: FontWeight.w700,
                                          fontSize: 12.5,
                                          color: methodColor(m),
                                        ),
                                      ),
                                    ))
                                .toList(),
                            onChanged: (v) {
                              if (v != null) setState(() => _method = v);
                            },
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: TextField(
                          controller: _urlCtrl,
                          style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            hintText: AppLocalizations.of(context)!.composerUrlHint,
                            isDense: true,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: QingSegmentedTabs<String>(
                          items: [
                            ('auto', AppLocalizations.of(context)!.rewriteDynamicAssistAuto),
                            ('http1', 'H1'),
                            ('http2', 'H2'),
                          ],
                          selected: _protocol,
                          onChanged: (v) => setState(() => _protocol = v),
                        ),
                      ),
                      const SizedBox(width: 8),
                      FilledButton.icon(
                        style: FilledButton.styleFrom(
                          backgroundColor: _sending ? const Color(0xFFDC2626) : accent,
                          foregroundColor: _sending ? Colors.white : inkOnAccent(accent),
                          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                        ),
                        onPressed: _sendOrCancel,
                        icon: Icon(
                          _sending ? Icons.stop_rounded : Icons.send_rounded,
                          size: 17,
                        ),
                        label: Text(
                          _sending ? AppLocalizations.of(context)!.commonCancel : AppLocalizations.of(context)!.wsSendBtn,
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 10),

          // 请求编辑区 4 分段
          QingSegmentedTabs<String>(
            items: [
              ('params', AppLocalizations.of(context)!.composerParamsTab(_params.length)),
              ('headers', AppLocalizations.of(context)!.composerHeadersTab(_headers.length)),
              ('auth', AppLocalizations.of(context)!.composerAuthTab),
              ('body', AppLocalizations.of(context)!.composerBodyTab),
            ],
            selected: _reqTab,
            onChanged: (v) => setState(() => _reqTab = v),
          ),
          const SizedBox(height: 8),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: switch (_reqTab) {
                'params' => _buildKvEditor(_params, onChange: _syncUrlFromParams, addLabel: AppLocalizations.of(context)!.breakpointAddParam),
                'headers' => _buildKvEditor(_headers, addLabel: AppLocalizations.of(context)!.composerAddHeaders),
                'auth' => _buildAuthEditor(),
                _ => _buildBodyEditor(accent),
              },
            ),
          ),

          // 响应预览区
          if (_sending) ...[
            const SizedBox(height: 16),
            const Center(
              child: Padding(
                padding: EdgeInsets.all(18),
                child: CircularProgressIndicator(),
              ),
            ),
          ] else if (res != null) ...[
            const SizedBox(height: 14),
            _buildResponseCard(res, accent),
          ],
        ],
      ),
    );
  }

  Widget _buildKvEditor(
    List<_KvRow> rows, {
    VoidCallback? onChange,
    required String addLabel,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var i = 0; i < rows.length; i++)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Row(
              children: [
                Checkbox(
                  visualDensity: VisualDensity.compact,
                  value: rows[i].enabled,
                  onChanged: (v) {
                    setState(() => rows[i].enabled = v ?? true);
                    onChange?.call();
                  },
                ),
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: rows[i].keyCtrl,
                    onChanged: (_) => onChange?.call(),
                    style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: const InputDecoration(hintText: 'Key', isDense: true),
                  ),
                ),
                const SizedBox(width: 6),
                Expanded(
                  flex: 3,
                  child: TextField(
                    controller: rows[i].valCtrl,
                    onChanged: (_) => onChange?.call(),
                    style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: const InputDecoration(hintText: 'Value', isDense: true),
                  ),
                ),
                IconButton(
                  visualDensity: VisualDensity.compact,
                  icon: const Icon(Icons.close_rounded, size: 17),
                  onPressed: () {
                    setState(() {
                      rows[i].dispose();
                      rows.removeAt(i);
                    });
                    onChange?.call();
                  },
                ),
              ],
            ),
          ),
        TextButton.icon(
          onPressed: () => setState(() => rows.add(_KvRow('', ''))),
          icon: const Icon(Icons.add_rounded, size: 17),
          label: Text(addLabel),
        ),
      ],
    );
  }

  Widget _buildAuthEditor() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 6,
          runSpacing: 6,
          children: [
            ('none', AppLocalizations.of(context)!.composerAuthNone),
            ('bearer', 'Bearer Token'),
            ('basic', 'Basic Auth'),
            ('apikey', 'API Key'),
          ].map((e) {
            return ChoiceChip(
              label: Text(e.$2, style: const TextStyle(fontSize: 11.8)),
              selected: _authMode == e.$1,
              showCheckmark: false,
              visualDensity: VisualDensity.compact,
              onSelected: (_) => setState(() => _authMode = e.$1),
            );
          }).toList(),
        ),
        const SizedBox(height: 10),
        if (_authMode == 'bearer')
          TextField(
            controller: _bearerCtrl,
            style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
            decoration: InputDecoration(
              labelText: AppLocalizations.of(context)!.composerBearerHint,
              isDense: true,
            ),
          )
        else if (_authMode == 'basic') ...[
          TextField(
            controller: _basicUserCtrl,
            decoration: InputDecoration(labelText: AppLocalizations.of(context)!.composerUsername, isDense: true),
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _basicPassCtrl,
            obscureText: true,
            decoration: InputDecoration(labelText: AppLocalizations.of(context)!.composerPassword, isDense: true),
          ),
        ] else if (_authMode == 'apikey') ...[
          QingSegmentedTabs<int>(
            items: [(0, AppLocalizations.of(context)!.composerApiKeyInHeader), (1, AppLocalizations.of(context)!.composerApiKeyInQuery)],
            selected: _apiKeyTarget,
            onChanged: (v) => setState(() => _apiKeyTarget = v),
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _apiKeyNameCtrl,
            decoration: InputDecoration(labelText: AppLocalizations.of(context)!.composerApiKeyName, isDense: true),
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _apiKeyValCtrl,
            decoration: InputDecoration(labelText: AppLocalizations.of(context)!.composerApiKeyVal, isDense: true),
          ),
        ] else
          Text(
            AppLocalizations.of(context)!.composerNoExtraAuth,
            style: TextStyle(fontSize: 12, color: Theme.of(context).colorScheme.onSurfaceVariant),
          ),
      ],
    );
  }

  Widget _buildBodyEditor(Color accent) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 6,
          runSpacing: 6,
          children: [
            ('none', AppLocalizations.of(context)!.composerNone),
            ('json', 'JSON'),
            ('urlencode', 'Form'),
            ('multipart', 'Multipart'),
            ('binary', 'Binary'),
            ('text', 'Raw'),
          ].map((e) {
            final sel = _bodyMode == e.$1;
            return ChoiceChip(
              label: Text(
                e.$2,
                style: TextStyle(
                  fontSize: 11.5,
                  color: sel ? inkOnAccent(accent) : null,
                  fontWeight: FontWeight.w600,
                ),
              ),
              selected: sel,
              selectedColor: accent,
              showCheckmark: false,
              chipAnimationStyle: kQingChipNoJumpAnimation,
              visualDensity: VisualDensity.compact,
              onSelected: (_) => setState(() => _bodyMode = e.$1),
            );
          }).toList(),
        ),
        const SizedBox(height: 10),
        if (_bodyMode == 'none')
          Text(AppLocalizations.of(context)!.composerNoBodySent, style: const TextStyle(fontSize: 12))
        else if (_bodyMode == 'urlencode')
          _buildKvEditor(_formRows, addLabel: AppLocalizations.of(context)!.rewriteAddFormField)
        else if (_bodyMode == 'multipart')
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              for (var i = 0; i < _mpRows.length; i++)
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Column(
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: TextField(
                              controller: _mpRows[i].nameCtrl,
                              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                              decoration: InputDecoration(hintText: AppLocalizations.of(context)!.breakpointKeyHint, isDense: true),
                            ),
                          ),
                          const SizedBox(width: 6),
                          ChoiceChip(
                            label: Text(_mpRows[i].isFile ? AppLocalizations.of(context)!.composerFileTag : AppLocalizations.of(context)!.rewriteBodyModeText, style: const TextStyle(fontSize: 11)),
                            selected: _mpRows[i].isFile,
                            showCheckmark: false,
                            visualDensity: VisualDensity.compact,
                            onSelected: (v) => setState(() => _mpRows[i].isFile = v),
                          ),
                          IconButton(
                            visualDensity: VisualDensity.compact,
                            icon: const Icon(Icons.close_rounded, size: 17),
                            onPressed: () {
                              setState(() {
                                _mpRows[i].dispose();
                                _mpRows.removeAt(i);
                              });
                            },
                          ),
                        ],
                      ),
                      const SizedBox(height: 4),
                      if (_mpRows[i].isFile)
                        Row(
                          children: [
                            Expanded(
                              child: Text(
                                _mpRows[i].fileName.isEmpty ? AppLocalizations.of(context)!.composerNoFilePicked : _mpRows[i].fileName,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(fontSize: 11.8),
                              ),
                            ),
                            TextButton(
                              onPressed: () async {
                                final p = await NativeBridge.pickBinaryFile();
                                if (p['ok'] == true && mounted) {
                                  setState(() {
                                    _mpRows[i].fileName = (p['name'] ?? 'file.bin').toString();
                                    _mpRows[i].contentBase64 = (p['base64'] ?? '').toString();
                                  });
                                }
                              },
                              child: Text(AppLocalizations.of(context)!.rewritePickFileBtn),
                            ),
                          ],
                        )
                      else
                        TextField(
                          controller: _mpRows[i].valCtrl,
                          style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                          decoration: InputDecoration(hintText: AppLocalizations.of(context)!.breakpointValHint, isDense: true),
                        ),
                    ],
                  ),
                ),
              TextButton.icon(
                onPressed: () => setState(() => _mpRows.add(_MultipartRow())),
                icon: const Icon(Icons.add_rounded, size: 17),
                label: Text(AppLocalizations.of(context)!.composerAddMultipart),
              ),
            ],
          )
        else if (_bodyMode == 'binary')
          Row(
            children: [
              Expanded(
                child: Text(
                  _binaryFileName.isEmpty ? AppLocalizations.of(context)!.composerNoBinPicked : _binaryFileName,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              FilledButton.tonalIcon(
                onPressed: () async {
                  final p = await NativeBridge.pickBinaryFile();
                  if (p['ok'] == true && mounted) {
                    setState(() {
                      _binaryFileName = (p['name'] ?? 'upload.bin').toString();
                      _binaryBase64 = (p['base64'] ?? '').toString();
                    });
                  }
                },
                icon: const Icon(Icons.attach_file_rounded, size: 17),
                label: Text(AppLocalizations.of(context)!.rewritePickFileBtn),
              ),
            ],
          )
        else ...[
          if (_bodyMode == 'json')
            Align(
              alignment: Alignment.centerRight,
              child: TextButton(
                onPressed: () {
                  try {
                    _bodyCtrl.text = const JsonEncoder.withIndent('  ')
                        .convert(jsonDecode(_bodyCtrl.text.trim()));
                  } catch (_) {
                    _toast(LocaleController.currentL10n.composerJsonSyntaxErr);
                  }
                },
                child: Text(AppLocalizations.of(context)!.breakpointJsonFormat),
              ),
            ),
          TextField(
            controller: _bodyCtrl,
            minLines: 4,
            maxLines: 12,
            style: const TextStyle(fontSize: 12.2, fontFamily: 'monospace'),
            decoration: InputDecoration(
              hintText: AppLocalizations.of(context)!.composerBodyInputHint,
              alignLabelWithHint: true,
            ),
          ),
        ],
      ],
    );
  }

  Widget _buildResponseCard(_RestResult res, Color accent) {
    final sCol = statusColor(res.statusCode, hasError: res.error.isNotEmpty);
    final isJson = looksLikeJsonText(res.body);
    final isImg = res.mime.toLowerCase().startsWith('image/') && res.bodyBase64.isNotEmpty;
    Uint8List? imgBytes;
    if (isImg) {
      try {
        imgBytes = base64Decode(res.bodyBase64.replaceAll(RegExp(r'\s+'), ''));
      } catch (_) {}
    }
    final setCookies = parseResponseSetCookies(res.headers);

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(
              spacing: 6,
              runSpacing: 6,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                QingBadgeTag(
                  text: res.cancelled
                      ? AppLocalizations.of(context)!.composerCancelled
                      : (res.statusCode > 0 ? '${res.statusCode} ${res.statusText}'.trim() : 'ERROR'),
                  color: sCol,
                ),
                if (res.protocol.isNotEmpty)
                  QingBadgeTag(text: res.protocol, color: Theme.of(context).colorScheme.onSurfaceVariant, mono: true),
                QingBadgeTag(text: '${res.durationMs}ms', color: accent, mono: true),
                QingBadgeTag(text: formatBytesCompact(res.size), color: Theme.of(context).colorScheme.onSurfaceVariant, mono: true),
              ],
            ),
            if (res.error.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(res.error, style: const TextStyle(color: Color(0xFFDC2626), fontSize: 12.5)),
            ] else ...[
              const SizedBox(height: 8),
              QingSegmentedTabs<String>(
                items: [
                  ('body', AppLocalizations.of(context)!.composerRespBodyTab),
                  ('headers', AppLocalizations.of(context)!.composerRespHeadersTab(res.headers.length)),
                  ('cookies', 'Cookies(${setCookies.length})'),
                ],
                selected: _respTab,
                onChanged: (v) => setState(() => _respTab = v),
              ),
              const SizedBox(height: 8),
              if (_respTab == 'headers')
                for (final h in res.headers)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 4),
                    child: SelectableText(
                      '${h[0]}: ${h[1]}',
                      style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    ),
                  )
              else if (_respTab == 'cookies')
                setCookies.isEmpty
                    ? Text(AppLocalizations.of(context)!.composerNoSetCookie, style: const TextStyle(fontSize: 12))
                    : Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: setCookies
                            .map((c) => Padding(
                                  padding: const EdgeInsets.only(bottom: 4),
                                  child: SelectableText(
                                    '${c.name}=${c.value} (${c.attrsSummary})',
                                    style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                                  ),
                                ))
                            .toList(),
                      )
              else ...[
                Wrap(
                  spacing: 6,
                  children: [
                    ChoiceChip(
                      label: Text(AppLocalizations.of(context)!.uiKitFormat, style: const TextStyle(fontSize: 11)),
                      selected: _respBodyView == 'pretty',
                      showCheckmark: false,
                      visualDensity: VisualDensity.compact,
                      onSelected: (_) => setState(() => _respBodyView = 'pretty'),
                    ),
                    if (isJson)
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.flowDetailModeJsonTree, style: const TextStyle(fontSize: 11)),
                        selected: _respBodyView == 'tree',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _respBodyView = 'tree'),
                      ),
                    if (isImg)
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.captureListTypeImage, style: const TextStyle(fontSize: 11)),
                        selected: _respBodyView == 'image',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _respBodyView = 'image'),
                      ),
                  ],
                ),
                const SizedBox(height: 6),
                if (_respBodyView == 'image' && imgBytes != null)
                  ClipRRect(
                    borderRadius: BorderRadius.circular(10),
                    child: Image.memory(imgBytes, fit: BoxFit.contain),
                  )
                else if (_respBodyView == 'tree' && isJson)
                  QingJsonTreeView(data: jsonDecode(res.body.trim()))
                else
                  QingCodeViewer(
                    text: isJson
                        ? const JsonEncoder.withIndent('  ').convert(jsonDecode(res.body.trim()))
                        : (res.body.isEmpty ? AppLocalizations.of(context)!.composerEmptyRespBody : res.body),
                    jsonHighlight: isJson,
                  ),
              ],
            ],
          ],
        ),
      ),
    );
  }
}
