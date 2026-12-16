import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import 'flow_detail_page.dart';

class _HeaderEntry {
  final TextEditingController keyCtrl;
  final TextEditingController valCtrl;
  bool enabled;

  _HeaderEntry(String k, String v)
      : enabled = true,
        keyCtrl = TextEditingController(text: k),
        valCtrl = TextEditingController(text: v);

  void dispose() {
    keyCtrl.dispose();
    valCtrl.dispose();
  }
}

/// REST Composer / 编辑并重发页面：
/// - 支持从任意抓包详情预填（initialFlow），也可空白构造请求
/// - 经由嵌入式 Go 内核 `POST /api/replay` 发送，结果自动记入抓包列表并在页内即时渲染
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

  String _method = 'GET';
  String _protocol = ''; // ''(自动) | HTTP/1.1 | HTTP/2.0
  late final TextEditingController _urlCtrl;
  late final TextEditingController _bodyCtrl;
  final List<_HeaderEntry> _headers = [];

  bool _sending = false;
  ReplayOutcome? _outcome;
  String _rawBodyBase64 = '';
  bool _bodyEdited = false;
  bool _initialReqTruncated = false;

  bool get _usingRawBody => _rawBodyBase64.isNotEmpty && !_bodyEdited;

  @override
  void initState() {
    super.initState();
    final f = widget.initialFlow;
    if (f != null) {
      // 保留非预置 HTTP 方法（如 PROPFIND/TRACE 等），避免编辑重发时被静默改写成 GET。
      final m = f.method.trim().toUpperCase();
      _method = m.isNotEmpty ? m : 'GET';
      _urlCtrl = TextEditingController(text: f.url);
      _bodyCtrl = TextEditingController(text: f.reqBody);
      _rawBodyBase64 = f.effectiveReqBodyBase64;
      _initialReqTruncated = f.reqTruncated;
      for (final h in f.reqHeaders) {
        final k = h[0];
        final kl = k.toLowerCase();
        if (kl == 'host' || kl == 'content-length') continue;
        _headers.add(_HeaderEntry(k, h[1]));
      }
    } else {
      _urlCtrl = TextEditingController(text: 'https://httpbin.org/get');
      _bodyCtrl = TextEditingController();
      _headers.add(_HeaderEntry('User-Agent', 'Qing-Mobile/1.0'));
      _headers.add(_HeaderEntry('Accept', '*/*'));
    }
    _bodyCtrl.addListener(_onBodyChanged);
  }

  void _onBodyChanged() {
    if (_rawBodyBase64.isNotEmpty && !_bodyEdited) {
      setState(() => _bodyEdited = true);
    }
  }

  @override
  void dispose() {
    _bodyCtrl.removeListener(_onBodyChanged);
    _urlCtrl.dispose();
    _bodyCtrl.dispose();
    for (final h in _headers) {
      h.dispose();
    }
    super.dispose();
  }

  Future<void> _send() async {
    final url = _urlCtrl.text.trim();
    if (url.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('请先输入请求 URL')),
      );
      return;
    }
    setState(() {
      _sending = true;
      _outcome = null;
    });
    final hdrs = <List<String>>[];
    final useRaw = _usingRawBody;
    for (final h in _headers) {
      if (!h.enabled) continue;
      final k = h.keyCtrl.text.trim();
      if (k.isEmpty) continue;
      // 转为明文文本发送时，自动剥离冲突的 Content-Encoding，避免服务端按旧压缩格式解码明文
      if (!useRaw && _rawBodyBase64.isNotEmpty && k.toLowerCase() == 'content-encoding') {
        continue;
      }
      hdrs.add([k, h.valCtrl.text]);
    }
    ReplayOutcome? res;
    try {
      res = await widget.ctrl.api.sendRequestSpec(
        method: _method,
        url: url,
        headers: hdrs,
        body: useRaw ? '' : _bodyCtrl.text,
        bodyBase64: useRaw ? _rawBodyBase64 : '',
        protocol: _protocol,
      );
    } catch (e) {
      res = ReplayOutcome(ok: false, error: '$e');
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
          _outcome = res;
        });
      }
    }
    if (!mounted) return;
    widget.ctrl.refreshFlows();
  }

  void _formatBodyJson() {
    final raw = _bodyCtrl.text.trim();
    if (raw.isEmpty) return;
    try {
      final obj = jsonDecode(raw);
      _bodyCtrl.text = const JsonEncoder.withIndent('  ').convert(obj);
      setState(() {});
    } catch (_) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('当前请求体不是合法 JSON')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final isEdit = widget.initialFlow != null;

    return Scaffold(
      appBar: AppBar(
        title: Text(isEdit ? '编辑并重发' : 'REST 请求构造器'),
        actions: [
          FilledButton.icon(
            style: FilledButton.styleFrom(
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              visualDensity: VisualDensity.compact,
            ),
            onPressed: _sending ? null : _send,
            icon: _sending
                ? SizedBox(
                    width: 14,
                    height: 14,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: inkOnAccent(accent),
                    ),
                  )
                : const Icon(Icons.send_rounded, size: 17),
            label: Text(
              _sending ? '发送中' : '发送',
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
          ),
          const SizedBox(width: 12),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.all(14),
        children: [
          // 1. 方法 + URL + 协议
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                children: [
                  Row(
                    children: [
                      DropdownButton<String>(
                        value: _method,
                        underline: const SizedBox.shrink(),
                        items: (_methods.contains(_method)
                                ? _methods
                                : [..._methods, _method])
                            .map((m) => DropdownMenuItem(
                                  value: m,
                                  child: Text(
                                    m,
                                    style: TextStyle(
                                      fontWeight: FontWeight.w700,
                                      color: methodColor(m),
                                    ),
                                  ),
                                ))
                            .toList(),
                        onChanged: (v) {
                          if (v != null) setState(() => _method = v);
                        },
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: TextField(
                          controller: _urlCtrl,
                          keyboardType: TextInputType.url,
                          style: const TextStyle(
                            fontSize: 13.5,
                            fontFamily: 'monospace',
                          ),
                          decoration: const InputDecoration(
                            hintText: 'https://api.example.com/v1/test',
                            isDense: true,
                            border: OutlineInputBorder(),
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Text(
                        '协议偏好',
                        style: TextStyle(
                          fontSize: 12.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(width: 10),
                      ChoiceChip(
                        label: const Text('自动', style: TextStyle(fontSize: 12)),
                        selected: _protocol.isEmpty,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _protocol = ''),
                      ),
                      const SizedBox(width: 6),
                      ChoiceChip(
                        label: const Text('HTTP/1.1',
                            style: TextStyle(fontSize: 12)),
                        selected: _protocol == 'HTTP/1.1',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) =>
                            setState(() => _protocol = 'HTTP/1.1'),
                      ),
                      const SizedBox(width: 6),
                      ChoiceChip(
                        label:
                            const Text('HTTP/2', style: TextStyle(fontSize: 12)),
                        selected: _protocol == 'HTTP/2.0',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) =>
                            setState(() => _protocol = 'HTTP/2.0'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),

          // 2. 请求头编辑
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Text(
                        '请求头 (${_headers.length})',
                        style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w700,
                          color: accent,
                        ),
                      ),
                      const Spacer(),
                      TextButton.icon(
                        onPressed: () {
                          setState(() => _headers.add(_HeaderEntry('', '')));
                        },
                        icon: const Icon(Icons.add_rounded, size: 17),
                        label: const Text('添加头'),
                      ),
                    ],
                  ),
                  if (_headers.isEmpty)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 8),
                      child: Text(
                        '暂无自定义请求头',
                        style: TextStyle(
                          fontSize: 12.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  for (var i = 0; i < _headers.length; i++)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Row(
                        children: [
                          Checkbox(
                            value: _headers[i].enabled,
                            visualDensity: VisualDensity.compact,
                            onChanged: (v) => setState(
                                () => _headers[i].enabled = v ?? true),
                          ),
                          Expanded(
                            flex: 2,
                            child: TextField(
                              controller: _headers[i].keyCtrl,
                              style: const TextStyle(
                                fontSize: 12.5,
                                fontFamily: 'monospace',
                              ),
                              decoration: const InputDecoration(
                                hintText: 'Header',
                                isDense: true,
                                border: OutlineInputBorder(),
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Expanded(
                            flex: 3,
                            child: TextField(
                              controller: _headers[i].valCtrl,
                              style: const TextStyle(
                                fontSize: 12.5,
                                fontFamily: 'monospace',
                              ),
                              decoration: const InputDecoration(
                                hintText: 'Value',
                                isDense: true,
                                border: OutlineInputBorder(),
                              ),
                            ),
                          ),
                          IconButton(
                            icon: const Icon(Icons.close_rounded, size: 18),
                            visualDensity: VisualDensity.compact,
                            onPressed: () {
                              setState(() {
                                _headers[i].dispose();
                                _headers.removeAt(i);
                              });
                            },
                          ),
                        ],
                      ),
                    ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),

          // 3. 请求体
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Text(
                        '请求体',
                        style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w700,
                          color: accent,
                        ),
                      ),
                      const Spacer(),
                      TextButton(
                        onPressed: _formatBodyJson,
                        child: const Text('JSON 格式化'),
                      ),
                      TextButton(
                        onPressed: () => setState(() => _bodyCtrl.clear()),
                        child: const Text('清空'),
                      ),
                    ],
                  ),
                  if (_usingRawBody)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text(
                        '原始字节保真模式：未修改正文时将逐字节原样重发；编辑正文后将转为明文发送并自动移除冲突的 Content-Encoding。',
                        style: TextStyle(
                          fontSize: 12,
                          color: theme.colorScheme.primary,
                        ),
                      ),
                    )
                  else if (_rawBodyBase64.isNotEmpty && _bodyEdited)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text(
                        '已编辑正文：发送时将按当前明文文本提交，并自动剥离原 Content-Encoding 头。',
                        style: TextStyle(
                          fontSize: 12,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    )
                  else if (_initialReqTruncated)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text(
                        '提示：原请求体超出内存预览上限已被截断，当前文本框仅含预览片段，发送前请确认或补全正文。',
                        style: TextStyle(
                          fontSize: 12,
                          color: theme.colorScheme.error,
                        ),
                      ),
                    ),
                  TextField(
                    controller: _bodyCtrl,
                    minLines: 4,
                    maxLines: 10,
                    style: const TextStyle(
                      fontSize: 12.5,
                      fontFamily: 'monospace',
                      height: 1.4,
                    ),
                    decoration: const InputDecoration(
                      hintText: '可选：JSON / 表单 / 纯文本请求体',
                      border: OutlineInputBorder(),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),

          // 4. 实时响应结果预览
          if (_outcome != null) _buildOutcomeCard(context, _outcome!),
        ],
      ),
    );
  }

  Widget _buildOutcomeCard(BuildContext context, ReplayOutcome out) {
    final theme = Theme.of(context);
    final f = out.flow;
    final statusCol = statusColor(
      f?.statusCode ?? 0,
      hasError: !out.ok || (f?.error.isNotEmpty ?? false),
    );
    final prettyBody = _tryPrettyJson(f?.respBody ?? '');

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  out.ok ? Icons.check_circle_rounded : Icons.error_outline_rounded,
                  color: statusCol,
                  size: 20,
                ),
                const SizedBox(width: 8),
                Text(
                  f != null && f.statusCode > 0
                      ? '响应 ${f.statusCode} ${f.statusText} · ${f.durationMs}ms'
                      : (out.ok ? '发送完成' : '请求失败'),
                  style: TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w700,
                    color: statusCol,
                  ),
                ),
                const Spacer(),
                if (f != null && f.id.isNotEmpty)
                  TextButton(
                    onPressed: () {
                      Navigator.of(context).push(
                        MaterialPageRoute(
                          builder: (_) => FlowDetailPage(
                            flowSummary: f,
                            ctrl: widget.ctrl,
                          ),
                        ),
                      );
                    },
                    child: const Text('完整详情'),
                  ),
              ],
            ),
            if (out.error.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(
                out.error,
                style: TextStyle(
                  fontSize: 12.5,
                  color: theme.colorScheme.error,
                  fontFamily: 'monospace',
                ),
              ),
            ],
            if (f != null && f.respHeaders.isNotEmpty) ...[
              const SizedBox(height: 10),
              Text(
                '响应头 (${f.respHeaders.length})',
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 4),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest
                      .withValues(alpha: 0.55),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: SelectableText(
                  f.respHeaders.take(12).map((h) => '${h[0]}: ${h[1]}').join('\n'),
                  style: const TextStyle(fontSize: 11.5, fontFamily: 'monospace'),
                ),
              ),
            ],
            if (prettyBody.isNotEmpty) ...[
              const SizedBox(height: 10),
              Row(
                children: [
                  Text(
                    '响应体 (${f?.respSize ?? prettyBody.length} B)',
                    style: TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const Spacer(),
                  IconButton(
                    tooltip: '复制响应体',
                    icon: const Icon(Icons.copy_rounded, size: 16),
                    visualDensity: VisualDensity.compact,
                    onPressed: () {
                      Clipboard.setData(ClipboardData(text: prettyBody));
                      ScaffoldMessenger.of(context).showSnackBar(
                        const SnackBar(content: Text('已复制响应体')),
                      );
                    },
                  ),
                ],
              ),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest
                      .withValues(alpha: 0.55),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: SelectableText(
                  prettyBody.length > 20000
                      ? '${prettyBody.substring(0, 20000)}\n…（仅预览前 20KB）'
                      : prettyBody,
                  style: const TextStyle(
                    fontSize: 12,
                    height: 1.4,
                    fontFamily: 'monospace',
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  String _tryPrettyJson(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return raw;
    if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return raw;
    try {
      return const JsonEncoder.withIndent('  ').convert(jsonDecode(trimmed));
    } catch (_) {
      return raw;
    }
  }
}
