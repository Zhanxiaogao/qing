import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import 'composer_page.dart';

class FlowDetailPage extends StatefulWidget {
  final FlowItem flowSummary;
  final CaptureController ctrl;
  final bool preloadedFull;
  final String historyBatchId;

  const FlowDetailPage({
    super.key,
    required this.flowSummary,
    required this.ctrl,
    this.preloadedFull = false,
    this.historyBatchId = '',
  });

  /// 安全解码 Base64（非法或截断数据返回 null，避免构建页面时崩溃）。
  static Uint8List? tryDecodeBase64(String raw) {
    final cleaned = raw.trim().replaceAll(RegExp(r'\s+'), '');
    if (cleaned.isEmpty) return null;
    try {
      return base64Decode(cleaned);
    } catch (_) {
      return null;
    }
  }

  /// 生成原始报文页中的二进制正文占位说明。
  static String formatBinaryRawPlaceholder({
    required String base64Text,
    required int declaredSize,
    required String tabLabel,
  }) {
    final decoded = tryDecodeBase64(base64Text);
    final byteLen = decoded?.length ?? declaredSize;
    final sizeLabel = byteLen > 0
        ? (byteLen >= 1024
            ? '${(byteLen / 1024).toStringAsFixed(1)} KB ($byteLen B)'
            : '$byteLen B')
        : '未知大小';
    return '<二进制正文 · $sizeLabel · Base64 长度 ${base64Text.length}，请切换至「$tabLabel」页签以 Hex 或图片方式查看>';
  }

  /// 解析当前正文视图下点击「复制」应写入剪贴板的内容与提示文案。
  static (String text, String tip)? resolveCopyPayload({
    required String bodyText,
    required String bodyBase64,
    required String viewMode,
    required String Function(List<int>) hexFormatter,
  }) {
    if (viewMode == 'hex') {
      if (bodyBase64.isNotEmpty) {
        final decoded = tryDecodeBase64(bodyBase64);
        if (decoded != null) {
          return (hexFormatter(decoded), '已复制 Hex 正文');
        }
        return (bodyBase64, '已复制 Base64 正文');
      }
      if (bodyText.isNotEmpty) {
        return (hexFormatter(utf8.encode(bodyText)), '已复制 Hex 正文');
      }
      return null;
    }
    if (bodyText.isNotEmpty) {
      return (bodyText, '已复制正文');
    }
    if (bodyBase64.isNotEmpty) {
      return (bodyBase64, '已复制 Base64 正文');
    }
    return null;
  }

  @override
  State<FlowDetailPage> createState() => _FlowDetailPageState();
}

class _FlowDetailPageState extends State<FlowDetailPage> {
  FlowItem? _detail;
  bool _loading = true;
  bool _replaying = false;
  String _reqBodyView = 'auto'; // auto | text | hex
  String _respBodyView = 'auto'; // auto | text | hex | image

  @override
  void initState() {
    super.initState();
    if (widget.preloadedFull) {
      _detail = widget.flowSummary;
      _loading = false;
    } else {
      _loadDetail();
    }
  }

  Future<void> _loadDetail() async {
    final d = await widget.ctrl.api.fetchFlowDetail(widget.flowSummary.id);
    if (!mounted) return;
    setState(() {
      _detail = d ?? widget.flowSummary;
      _loading = false;
    });
  }

  FlowItem get _flow => _detail ?? widget.flowSummary;

  Future<void> _replayOnce() async {
    if (_replaying) return;
    setState(() => _replaying = true);
    final f = _flow;
    ReplayOutcome? out;
    Object? caughtErr;
    try {
      if (widget.historyBatchId.isNotEmpty) {
        // 历史批次优先走后端按 batchId + flowId 读取 req.bin，逐字节还原二进制/压缩/大请求体
        out =
            await widget.ctrl.api.replayHistoryFlow(widget.historyBatchId, f.id);
      } else if (widget.preloadedFull) {
        out = await widget.ctrl.api.sendRequestSpec(
          method: f.method,
          url: f.url,
          headers: f.reqHeaders,
          body: f.reqBody,
          bodyBase64: f.effectiveReqBodyBase64,
        );
      } else {
        out = await widget.ctrl.api.replayById(f.id);
      }
    } catch (e) {
      caughtErr = e;
    } finally {
      if (mounted) {
        setState(() => _replaying = false);
      }
    }
    if (!mounted) return;
    if (caughtErr != null || out == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('重发失败：${caughtErr ?? "未知错误"}')),
      );
      return;
    }
    widget.ctrl.refreshFlows();
    if (out.ok && out.flow != null) {
      final nf = out.flow!;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('重发成功：${nf.statusCode} · ${nf.durationMs}ms'),
          action: SnackBarAction(
            label: '查看',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => FlowDetailPage(
                    flowSummary: nf,
                    ctrl: widget.ctrl,
                  ),
                ),
              );
            },
          ),
        ),
      );
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('重发失败：${out.error}')),
      );
    }
  }

  Future<void> _exportSingleHar() async {
    final f = _flow;
    // 历史批次详情必须透传 batchId，避免与实时库或其他批次的同 ID 会话撞号误导。
    final har = await widget.ctrl.api.exportHarJson(
      ids: [f.id],
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    if (har == null || har.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('导出 HAR 失败（仅支持导出实时库或历史批次中的会话）')),
      );
      return;
    }
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing_flow_${f.id}.har',
      content: har,
      share: true,
    );
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          res['ok'] == true ? '已导出 HAR 并调用系统分享' : '导出失败：${res['error']}',
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final f = _flow;
    final mColor = methodColor(f.method);
    final sColor = statusColor(f.statusCode, hasError: f.error.isNotEmpty);

    return DefaultTabController(
      length: 4,
      child: Scaffold(
        appBar: AppBar(
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Text(
                    f.method,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w700,
                      color: mColor,
                    ),
                  ),
                  const SizedBox(width: 6),
                  Text(
                    f.statusCode > 0
                        ? '${f.statusCode}'
                        : (f.error.isNotEmpty ? 'ERR' : '…'),
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w700,
                      color: sColor,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      f.host,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 14.5),
                    ),
                  ),
                ],
              ),
              Text(
                f.path.isEmpty ? '/' : f.path,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 11.5,
                  fontWeight: FontWeight.w400,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
          actions: [
            IconButton(
              tooltip: '一键重发',
              icon: _replaying
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.replay_rounded, size: 21),
              onPressed: _replaying ? null : _replayOnce,
            ),
            IconButton(
              tooltip: '编辑并重发',
              icon: const Icon(Icons.edit_note_rounded, size: 22),
              onPressed: () {
                Navigator.of(context).push(
                  MaterialPageRoute(
                    builder: (_) => ComposerPage(
                      ctrl: widget.ctrl,
                      initialFlow: f,
                    ),
                  ),
                );
              },
            ),
            PopupMenuButton<String>(
              onSelected: (v) {
                switch (v) {
                  case 'curl':
                    _copyText(context, KernelApi.buildCurl(f), '已复制 cURL 命令');
                  case 'url':
                    _copyText(context, f.url, '已复制完整 URL');
                  case 'har':
                    _exportSingleHar();
                }
              },
              itemBuilder: (_) => const [
                PopupMenuItem(value: 'curl', child: Text('复制 cURL 命令')),
                PopupMenuItem(value: 'url', child: Text('复制完整 URL')),
                PopupMenuItem(value: 'har', child: Text('导出单条 HAR 分享')),
              ],
            ),
          ],
          bottom: const TabBar(
            tabs: [
              Tab(text: '概览'),
              Tab(text: '请求'),
              Tab(text: '响应'),
              Tab(text: '原始'),
            ],
          ),
        ),
        body: _loading
            ? const Center(child: CircularProgressIndicator())
            : TabBarView(
                children: [
                  _buildOverview(context, f),
                  _buildRequestTab(context, f),
                  _buildResponseTab(context, f),
                  _buildRawTab(context, f),
                ],
              ),
      ),
    );
  }

  Widget _buildOverview(BuildContext context, FlowItem f) {
    final rows = <(String, String)>[
      ('URL', f.url),
      ('请求方法', f.method),
      (
        '状态码',
        f.statusCode > 0
            ? '${f.statusCode} ${f.statusText}'
            : (f.error.isNotEmpty ? '失败: ${f.error}' : '进行中')
      ),
      ('协议', '${f.scheme.toUpperCase()} / ${f.protocol}'),
      (
        '应用',
        f.appPackage.isNotEmpty
            ? '${widget.ctrl.labelForPackage(f.appPackage)} (${f.appPackage})'
            : (f.appName.isNotEmpty ? f.appName : '未知应用')
      ),
      ('服务器地址', f.serverIP.isNotEmpty ? '${f.serverIP}:${f.serverPort}' : f.host),
      ('响应类型', f.respContentType.isEmpty ? '-' : f.respContentType),
      ('请求大小', '${f.reqSize} B'),
      ('响应大小', '${f.respSize} B'),
      ('耗时', '${f.durationMs} ms'),
      if (f.replayed) ('来源标记', '重发请求'),
      if (f.rewritten) ('规则命中', '已触发重写规则'),
      if (f.error.isNotEmpty) ('错误信息', f.error),
    ];

    return ListView.separated(
      padding: const EdgeInsets.all(14),
      itemCount: rows.length,
      separatorBuilder: (context, index) => const Divider(),
      itemBuilder: (context, i) {
        final (k, v) = rows[i];
        return InkWell(
          onTap: () => _copyText(context, v, '已复制 $k'),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 9),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 86,
                  child: Text(
                    k,
                    style: TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w600,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
                Expanded(
                  child: SelectableText(
                    v,
                    style:
                        const TextStyle(fontSize: 13, fontFamily: 'monospace'),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _buildRequestTab(BuildContext context, FlowItem f) {
    final uri = Uri.tryParse(f.url);
    final queryParams =
        uri?.queryParametersAll ?? const <String, List<String>>{};

    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        if (queryParams.isNotEmpty) ...[
          _sectionTitle(context, 'Query 参数 (${queryParams.length})'),
          _kvTable(
            context,
            [
              for (final e in queryParams.entries)
                for (final v in e.value) [e.key, v],
            ],
          ),
          const SizedBox(height: 16),
        ],
        _sectionTitle(context, '请求头 (${f.reqHeaders.length})'),
        _kvTable(context, f.reqHeaders),
        const SizedBox(height: 16),
        _buildBodySection(
          context,
          title: '请求体 (${f.reqSize} B)',
          bodyText: f.reqBody,
          bodyBase64: f.effectiveReqBodyBase64,
          contentType: f.reqContentType,
          viewMode: _reqBodyView,
          onViewChange: (v) => setState(() => _reqBodyView = v),
        ),
      ],
    );
  }

  Widget _buildResponseTab(BuildContext context, FlowItem f) {
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        _sectionTitle(context, '响应头 (${f.respHeaders.length})'),
        _kvTable(context, f.respHeaders),
        const SizedBox(height: 16),
        _buildBodySection(
          context,
          title: '响应体 (${f.respSize} B)',
          bodyText: f.respBody,
          bodyBase64: f.respBodyBase64,
          contentType: f.respContentType,
          viewMode: _respBodyView,
          onViewChange: (v) => setState(() => _respBodyView = v),
        ),
      ],
    );
  }

  Widget _buildRawTab(BuildContext context, FlowItem f) {
    final reqRaw = StringBuffer()
      ..writeln(
          '${f.method} ${f.path.isEmpty ? "/" : f.path} ${f.protocol.isEmpty ? "HTTP/1.1" : f.protocol}')
      ..writeln('Host: ${f.host}');
    for (final h in f.reqHeaders) {
      reqRaw.writeln('${h[0]}: ${h[1]}');
    }
    if (f.reqBody.isNotEmpty) {
      reqRaw.writeln();
      reqRaw.writeln(f.reqBody);
    } else if (f.effectiveReqBodyBase64.isNotEmpty) {
      reqRaw.writeln();
      reqRaw.writeln(
        FlowDetailPage.formatBinaryRawPlaceholder(
          base64Text: f.effectiveReqBodyBase64,
          declaredSize: f.reqSize,
          tabLabel: '请求',
        ),
      );
    }

    final respRaw = StringBuffer()
      ..writeln(
          '${f.protocol.isEmpty ? "HTTP/1.1" : f.protocol} ${f.statusCode} ${f.statusText}');
    for (final h in f.respHeaders) {
      respRaw.writeln('${h[0]}: ${h[1]}');
    }
    if (f.respBody.isNotEmpty) {
      respRaw.writeln();
      respRaw.writeln(f.respBody);
    } else if (f.respBodyBase64.isNotEmpty) {
      respRaw.writeln();
      respRaw.writeln(
        FlowDetailPage.formatBinaryRawPlaceholder(
          base64Text: f.respBodyBase64,
          declaredSize: f.respSize,
          tabLabel: '响应',
        ),
      );
    }

    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        Row(
          children: [
            Expanded(child: _sectionTitle(context, '原始请求报文')),
            TextButton(
              onPressed: () =>
                  _copyText(context, reqRaw.toString(), '已复制原始请求'),
              child: const Text('复制'),
            ),
          ],
        ),
        _codeBox(context, reqRaw.toString()),
        const SizedBox(height: 16),
        Row(
          children: [
            Expanded(child: _sectionTitle(context, '原始响应报文')),
            TextButton(
              onPressed: () =>
                  _copyText(context, respRaw.toString(), '已复制原始响应'),
              child: const Text('复制'),
            ),
          ],
        ),
        _codeBox(context, respRaw.toString()),
      ],
    );
  }

  Widget _buildBodySection(
    BuildContext context, {
    required String title,
    required String bodyText,
    required String bodyBase64,
    required String contentType,
    required String viewMode,
    required ValueChanged<String> onViewChange,
  }) {
    final isImage =
        contentType.toLowerCase().startsWith('image/') && bodyBase64.isNotEmpty;
    final hasAny = bodyText.isNotEmpty || bodyBase64.isNotEmpty;
    final decodedBytes = bodyBase64.isNotEmpty
        ? FlowDetailPage.tryDecodeBase64(bodyBase64)
        : null;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(child: _sectionTitle(context, title)),
            if (hasAny)
              TextButton.icon(
                onPressed: () {
                  final payload = FlowDetailPage.resolveCopyPayload(
                    bodyText: bodyText,
                    bodyBase64: bodyBase64,
                    viewMode: viewMode,
                    hexFormatter: _toHexDump,
                  );
                  if (payload != null) {
                    _copyText(context, payload.$1, payload.$2);
                  }
                },
                icon: const Icon(Icons.copy_rounded, size: 15),
                label: const Text('复制'),
              ),
          ],
        ),
        if (!hasAny)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 12),
            child: Text(
              '无正文内容',
              style: TextStyle(
                  color: Theme.of(context).colorScheme.onSurfaceVariant),
            ),
          )
        else ...[
          Wrap(
            spacing: 6,
            children: [
              _modeChip(context, 'auto', '自动/JSON', viewMode, onViewChange),
              _modeChip(context, 'text', '纯文本', viewMode, onViewChange),
              _modeChip(context, 'hex', 'Hex', viewMode, onViewChange),
              if (isImage)
                _modeChip(context, 'image', '图片', viewMode, onViewChange),
            ],
          ),
          const SizedBox(height: 8),
          if (viewMode == 'image' || (viewMode == 'auto' && isImage))
            decodedBytes != null
                ? ClipRRect(
                    borderRadius: BorderRadius.circular(10),
                    child: Image.memory(
                      decodedBytes,
                      fit: BoxFit.contain,
                      errorBuilder: (context, error, stack) =>
                          const Text('图片解码失败'),
                    ),
                  )
                : _codeBox(context, '图片 Base64 数据无效或已截断，无法解码展示')
          else if (viewMode == 'hex')
            bodyBase64.isNotEmpty && decodedBytes == null
                ? _codeBox(context, '二进制 Base64 数据无效或已截断，无法生成 Hex 视图')
                : _codeBox(
                    context,
                    _toHexDump(decodedBytes ?? utf8.encode(bodyText)),
                  )
          else if (bodyText.isEmpty && bodyBase64.isNotEmpty)
            _codeBox(
              context,
              decodedBytes != null
                  ? '二进制正文（共 ${decodedBytes.length} B），无纯文本表示。\n请切换至「Hex」${isImage ? "或「图片」" : ""}视图查看，或点击右上角「复制」获取 Base64 原文。'
                  : '二进制正文（Base64 数据无效或已截断，长度 ${bodyBase64.length}），无法按文本解码。',
            )
          else
            _codeBox(context,
                viewMode == 'auto' ? _tryPrettyJson(bodyText) : bodyText),
        ],
      ],
    );
  }

  Widget _modeChip(
    BuildContext context,
    String value,
    String label,
    String current,
    ValueChanged<String> onTap,
  ) {
    final selected = current == value;
    final accent = Theme.of(context).colorScheme.primary;
    return ChoiceChip(
      label: Text(
        label,
        style: TextStyle(
          fontSize: 11.5,
          color: selected ? inkOnAccent(accent) : null,
        ),
      ),
      selected: selected,
      selectedColor: accent,
      showCheckmark: false,
      visualDensity: VisualDensity.compact,
      onSelected: (_) => onTap(value),
    );
  }

  Widget _sectionTitle(BuildContext context, String text) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 13,
          fontWeight: FontWeight.w700,
          color: Theme.of(context).colorScheme.primary,
        ),
      ),
    );
  }

  Widget _kvTable(BuildContext context, List<List<String>> pairs) {
    if (pairs.isEmpty) {
      return Text(
        '无',
        style:
            TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant),
      );
    }
    return Card(
      child: Column(
        children: [
          for (var i = 0; i < pairs.length; i++) ...[
            if (i > 0) const Divider(),
            InkWell(
              onTap: () => _copyText(
                  context, '${pairs[i][0]}: ${pairs[i][1]}', '已复制请求头'),
              child: Padding(
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      width: 118,
                      child: Text(
                        pairs[i][0],
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: SelectableText(
                        pairs[i][1],
                        style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _codeBox(BuildContext context, String text) {
    final theme = Theme.of(context);
    final clipped = text.length > 100000
        ? '${text.substring(0, 100000)}\n\n…（内容过长，仅展示前 100KB）'
        : text;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color:
            theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.65),
        borderRadius: BorderRadius.circular(10),
      ),
      child: SelectableText(
        clipped,
        style: const TextStyle(
          fontSize: 12,
          height: 1.45,
          fontFamily: 'monospace',
        ),
      ),
    );
  }

  String _tryPrettyJson(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return raw;
    if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return raw;
    try {
      final obj = jsonDecode(trimmed);
      return const JsonEncoder.withIndent('  ').convert(obj);
    } catch (_) {
      return raw;
    }
  }

  String _toHexDump(List<int> bytes) {
    final limit = bytes.length > 4096 ? 4096 : bytes.length;
    final sb = StringBuffer();
    for (var i = 0; i < limit; i += 16) {
      sb.write('${i.toRadixString(16).padLeft(6, '0')}  ');
      for (var j = 0; j < 16; j++) {
        if (i + j < limit) {
          sb.write('${bytes[i + j].toRadixString(16).padLeft(2, '0')} ');
        } else {
          sb.write('   ');
        }
      }
      sb.write(' ');
      for (var j = 0; j < 16 && i + j < limit; j++) {
        final b = bytes[i + j];
        sb.write(b >= 32 && b < 127 ? String.fromCharCode(b) : '.');
      }
      sb.writeln();
    }
    if (bytes.length > limit) {
      sb.writeln('…（共 ${bytes.length} 字节，仅展示前 4KB）');
    }
    return sb.toString();
  }

  void _copyText(BuildContext context, String text, String tip) {
    Clipboard.setData(ClipboardData(text: text));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(tip), duration: const Duration(seconds: 1)),
    );
  }
}
