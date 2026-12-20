import 'dart:async';
import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/code_generator.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../widgets/ws_sse_detail_view.dart';
import 'breakpoint_page.dart';
import 'composer_page.dart';
import 'flow_diff_page.dart';
import 'gateway_page.dart';
import 'rewrite_page.dart';
import 'throttle_page.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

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
        : LocaleController.currentL10n.flowDetailUnknownSize;
    return LocaleController.currentL10n.flowDetailBinaryBodyHint(sizeLabel, base64Text.length, tabLabel);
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
          return (hexFormatter(decoded), LocaleController.currentL10n.flowDetailCopiedHex);
        }
        return (bodyBase64, LocaleController.currentL10n.flowDetailCopiedBase64);
      }
      if (bodyText.isNotEmpty) {
        return (hexFormatter(utf8.encode(bodyText)), LocaleController.currentL10n.flowDetailCopiedHex);
      }
      return null;
    }
    if (bodyText.isNotEmpty) {
      return (bodyText, LocaleController.currentL10n.flowDetailCopiedBody);
    }
    if (bodyBase64.isNotEmpty) {
      return (bodyBase64, LocaleController.currentL10n.flowDetailCopiedBase64);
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
  bool _loadingReqFull = false;
  bool _loadingRespFull = false;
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
      if (widget.ctrl.autoMarkReadOnView && !widget.flowSummary.read) {
        widget.ctrl.setFlowsRead([widget.flowSummary.id], true);
      }
    }
  }

  Future<void> _loadDetail() async {
    try {
      final d = await widget.ctrl.api.fetchFlowDetail(widget.flowSummary.id);
      if (!mounted) return;
      setState(() {
        _detail = d ?? widget.flowSummary;
        _loading = false;
      });
      if (d == null) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailSummaryFallback)),
        );
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _detail = widget.flowSummary;
        _loading = false;
      });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailLoadDetailErr('$e'))),
      );
    }
  }

  FlowItem get _flow => _detail ?? widget.flowSummary;

  Future<void> _loadDecodedBody(String side) async {
    if (side == 'req') {
      setState(() => _loadingReqFull = true);
    } else {
      setState(() => _loadingRespFull = true);
    }
    final txt = await widget.ctrl.api.fetchFlowBodyDecoded(
      _flow.id,
      side: side,
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    setState(() {
      if (side == 'req') {
        _loadingReqFull = false;
        if (txt != null) {
          _detail = _flow.copyWith(
            reqBody: txt,
            reqBodyLite: false,
            reqTruncated: false,
          );
        }
      } else {
        _loadingRespFull = false;
        if (txt != null) {
          _detail = _flow.copyWith(
            respBody: txt,
            respBodyLite: false,
            respTruncated: false,
          );
        }
      }
    });
    if (txt == null && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailLoadFullBodyFail)),
      );
    }
  }

  Future<void> _replayOnce() async {
    if (_replaying) return;
    setState(() => _replaying = true);
    final f = _flow;
    ReplayOutcome? out;
    Object? caughtErr;
    try {
      if (widget.historyBatchId.isNotEmpty) {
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
        SnackBar(content: Text(AppLocalizations.of(context)!.captureListReplayFail('${caughtErr ?? AppLocalizations.of(context)!.historyUnknownError}'))),
      );
      return;
    }
    unawaited(widget.ctrl.syncFlowsSnapshot());
    if (out.ok && out.flow != null) {
      final nf = out.flow!;
      final nav = Navigator.of(context);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(AppLocalizations.of(context)!.flowDetailReplayOkDetail(nf.statusCode, nf.durationMs)),
          action: SnackBarAction(
            label: AppLocalizations.of(context)!.flowDetailView,
            onPressed: () {
              if (!nav.mounted) return;
              nav.push(
                qingPageRoute(
                  FlowDetailPage(flowSummary: nf, ctrl: widget.ctrl),
                ),
              );
            },
          ),
        ),
      );
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.captureListReplayFail(out.error))),
      );
    }
  }

  Future<void> _exportSingleHar() async {
    final f = _flow;
    final har = await widget.ctrl.api.exportHarJson(
      ids: [f.id],
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    if (har == null || har.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailExportHarOnlyLive)),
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
          res['ok'] == true ? AppLocalizations.of(context)!.flowDetailExportedHarShare : AppLocalizations.of(context)!.captureListExportFailErr('${res['error']}'),
        ),
      ),
    );
  }

  Future<void> _exportSingleFlowArchive() async {
    final f = _flow;
    final data = await widget.ctrl.api.exportFlowArchive(
      ids: [f.id],
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    if (data == null || data.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailExportFlowOnlyLive)),
      );
      return;
    }
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing_flow_${f.id}.flow',
      content: data,
      share: true,
    );
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          res['ok'] == true ? AppLocalizations.of(context)!.flowDetailExportedFlowShare : AppLocalizations.of(context)!.captureListExportFailErr('${res['error']}'),
        ),
      ),
    );
  }

  void _showJwtDecodeSheet(BuildContext context, FlowItem f) {
    final jwt = extractJwtFromHeadersOrBody(f.reqHeaders, f.reqBody) ??
        extractJwtFromHeadersOrBody(f.respHeaders, f.respBody);
    if (jwt == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.flowDetailNoJwtFound)),
      );
      return;
    }
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.72,
        minChildSize: 0.42,
        maxChildSize: 0.92,
        builder: (ctx, sc) => ListView(
          controller: sc,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
          children: [
            QingSheetHeader(
              title: AppLocalizations.of(ctx)!.flowDetailJwtResultTitle,
              subtitle: jwt.expiresAt != null
                  ? AppLocalizations.of(ctx)!.flowDetailJwtExpSub(jwt.isExpired ? AppLocalizations.of(ctx)!.flowDetailJwtExpired : AppLocalizations.of(ctx)!.flowDetailJwtValid, jwt.expiresAt!.toLocal().toString().split('.').first)
                  : AppLocalizations.of(ctx)!.flowDetailJwtNoExp,
            ),
            const SizedBox(height: 10),
            const QingSectionHeader(title: 'Header'),
            const SizedBox(height: 4),
            QingCodeViewer(text: jwt.prettyHeader, jsonHighlight: true, showSearchToggle: false),
            const SizedBox(height: 12),
            const QingSectionHeader(title: 'Payload'),
            const SizedBox(height: 4),
            QingCodeViewer(text: jwt.prettyPayload, jsonHighlight: true, showSearchToggle: false),
          ],
        ),
      ),
    );
  }

  Future<void> _showRemoteDecodeSheet(
    BuildContext context, {
    required String kind,
    required String side,
    required String contentType,
    required String bodyBase64,
  }) async {
    final f = _flow;
    Map<String, dynamic>? result;
    if (kind == 'proto') {
      result = await widget.ctrl.api.decodeProto(
        flowId: f.id,
        batchId: widget.historyBatchId,
        side: side,
        rawB64: bodyBase64,
        contentType: contentType,
        host: f.host,
        path: f.path,
      );
    } else if (kind == 'cbor') {
      result = await widget.ctrl.api.fetchFlowCBOR(
        f.id,
        side: side,
        batchId: widget.historyBatchId,
      );
    } else if (kind == 'msgpack') {
      final bytes = FlowDetailPage.tryDecodeBase64(bodyBase64);
      if (bytes != null) {
        final dec = tryDecodeMessagePack(bytes);
        if (dec != null) result = {'ok': true, 'value': dec};
      }
      result ??= {'ok': false, 'error': AppLocalizations.of(context)!.flowDetailMsgPackErr};
    }
    if (!context.mounted) return;
    final pretty = result != null
        ? const JsonEncoder.withIndent('  ').convert(result)
        : AppLocalizations.of(context)!.flowDetailDecodeErrEmpty;
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.72,
        minChildSize: 0.42,
        maxChildSize: 0.92,
        builder: (ctx, sc) => ListView(
          controller: sc,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
          children: [
            QingSheetHeader(
              title: AppLocalizations.of(ctx)!.flowDetailDecodeResultTitle(kind.toUpperCase()),
              subtitle: side == 'req' ? AppLocalizations.of(ctx)!.flowDiffTabReqBody : AppLocalizations.of(ctx)!.flowDiffTabRespBody,
              trailing: kind == 'proto'
                  ? TextButton.icon(
                      onPressed: () {
                        Navigator.pop(ctx);
                        _openProtoSchemaDialog(context);
                      },
                      icon: const Icon(Icons.schema_outlined, size: 16),
                      label: const Text('Schema'),
                    )
                  : null,
            ),
            const SizedBox(height: 10),
            if (result != null) QingJsonTreeView(data: result, initialExpandDepth: 3),
            const SizedBox(height: 10),
            QingCodeViewer(text: pretty, jsonHighlight: result != null),
          ],
        ),
      ),
    );
  }

  Future<void> _openProtoSchemaDialog(BuildContext context) async {
    final cfg = await widget.ctrl.api.fetchProtoConfig() ?? {};
    if (!context.mounted) return;
    final ctrl = TextEditingController(
      text: const JsonEncoder.withIndent('  ').convert(cfg),
    );
    final saved = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        scrollable: true,
        title: Text(AppLocalizations.of(dctx)!.flowDetailProtoCfgTitle),
        content: SizedBox(
          width: double.maxFinite,
          child: TextField(
            controller: ctrl,
            minLines: 8,
            maxLines: 16,
            style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
            decoration: InputDecoration(
              hintText: AppLocalizations.of(dctx)!.flowDetailProtoCfgHint,
              border: OutlineInputBorder(),
            ),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(dctx), child: Text(AppLocalizations.of(dctx)!.commonCancel)),
          FilledButton(onPressed: () => Navigator.pop(dctx, ctrl.text.trim()), child: Text(AppLocalizations.of(dctx)!.commonSave)),
        ],
      ),
    );
    ctrl.dispose();
    if (saved == null || saved.isEmpty || !context.mounted) return;
    try {
      final map = Map<String, dynamic>.from(jsonDecode(saved) as Map);
      final (ok, err) = await widget.ctrl.api.saveProtoConfig(map);
      if (!context.mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(ok ? AppLocalizations.of(context)!.flowDetailProtoCfgSaved : AppLocalizations.of(context)!.commonSaveFailedPlain)),
      );
    } catch (e) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.uiKitJsonErr('$e'))),
      );
    }
  }

  Future<void> _editRemark() async {
    final f = _flow;
    final editCtrl = TextEditingController(text: f.remark);
    final result = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.flowDetailNoteTitle),
        content: TextField(
          controller: editCtrl,
          autofocus: true,
          minLines: 2,
          maxLines: 5,
          decoration: InputDecoration(
            hintText: AppLocalizations.of(ctx)!.flowDetailNoteHint,
            border: OutlineInputBorder(),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(AppLocalizations.of(ctx)!.commonCancel),
          ),
          if (f.remark.isNotEmpty)
            TextButton(
              onPressed: () => Navigator.pop(ctx, ''),
              child: Text(AppLocalizations.of(ctx)!.commonClear),
            ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, editCtrl.text.trim()),
            child: Text(AppLocalizations.of(ctx)!.commonSave),
          ),
        ],
      ),
    );
    editCtrl.dispose();
    if (result == null || !mounted) return;
    final err = await widget.ctrl.setFlowsRemark([f.id], result);
    if (!mounted) return;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      setState(() => _detail = f.copyWith(remark: result));
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(result.isEmpty ? AppLocalizations.of(context)!.captureListNoteCleared : AppLocalizations.of(context)!.captureListNoteSaved)),
      );
    }
  }

  Future<void> _pickHighlight() async {
    final f = _flow;
    final picked = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 4, 18, 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: AppLocalizations.of(ctx)!.flowDetailHighlightTitle,
                subtitle: AppLocalizations.of(ctx)!.flowDetailHighlightSub,
              ),
              const SizedBox(height: 14),
              QingHighlightPicker(
                current: f.highlight,
                onPick: (val) => Navigator.pop(ctx, val),
              ),
            ],
          ),
        ),
      ),
    );
    if (picked == null || !mounted) return;
    final ok = await widget.ctrl.setFlowsHighlight([f.id], picked);
    if (!mounted) return;
    if (ok) {
      setState(() => _detail = f.copyWith(highlight: picked));
    }
  }

  void _openImageViewer(Uint8List bytes) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => Scaffold(
          backgroundColor: Colors.black,
          appBar: AppBar(
            backgroundColor: Colors.black,
            foregroundColor: Colors.white,
            title: Text(
              _flow.respContentType.isNotEmpty ? _flow.respContentType : AppLocalizations.of(context)!.flowDetailImagePreview,
            ),
          ),
          body: Center(
            child: InteractiveViewer(
              minScale: 0.5,
              maxScale: 6.0,
              child: Image.memory(bytes, fit: BoxFit.contain),
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final f = _flow;
    final mColor = methodColor(f.method);
    final sColor = statusColor(f.statusCode, hasError: f.error.isNotEmpty);
    final hasWs = f.isWebSocket;
    final hasSse = !hasWs && f.isSSE;
    final hasDns = !hasWs &&
        !hasSse &&
        (f.scheme.toLowerCase() == 'dns' ||
            f.path.toLowerCase().contains('/dns-query') ||
            f.respContentType.toLowerCase().contains('dns-message'));
    final hasTcp = !hasWs && !hasSse && !hasDns && f.scheme.toLowerCase() == 'tcp';

    final tabs = <Tab>[
      Tab(text: AppLocalizations.of(context)!.flowDetailTabOverview),
      if (hasWs) Tab(text: AppLocalizations.of(context)!.flowDetailTabWs),
      if (hasSse) Tab(text: AppLocalizations.of(context)!.flowDetailTabSse),
      if (hasDns) const Tab(text: 'DNS'),
      if (hasTcp) const Tab(text: 'TCP'),
      Tab(text: AppLocalizations.of(context)!.flowDetailTabRequest),
      Tab(text: AppLocalizations.of(context)!.flowDetailTabResponse),
      Tab(text: AppLocalizations.of(context)!.flowDetailTabRaw),
    ];

    final views = <Widget>[
      _buildOverview(context, f),
      if (hasWs)
        WsMessagesTabView(
          api: widget.ctrl.api,
          flowId: f.id,
          historyBatchId: widget.historyBatchId,
        ),
      if (hasSse)
        SseEventsTabView(
          api: widget.ctrl.api,
          flowId: f.id,
          historyBatchId: widget.historyBatchId,
        ),
      if (hasDns)
        DnsDetailTabView(
          api: widget.ctrl.api,
          flowId: f.id,
          historyBatchId: widget.historyBatchId,
        ),
      if (hasTcp)
        TcpMessagesTabView(
          api: widget.ctrl.api,
          flowId: f.id,
          historyBatchId: widget.historyBatchId,
        ),
      _buildRequestTab(context, f),
      _buildResponseTab(context, f),
      _buildRawTab(context, f),
    ];

    return DefaultTabController(
      key: ValueKey('tabs_${tabs.length}_${f.id}'),
      length: tabs.length,
      initialIndex: hasWs || hasSse ? 1 : 0,
      child: Scaffold(
        appBar: AppBar(
          titleSpacing: 0,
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
              tooltip: AppLocalizations.of(context)!.flowDetailReplayTip,
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 38, height: 38),
              icon: _replaying
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.replay_rounded, size: 20),
              onPressed: _replaying ? null : _replayOnce,
            ),
            IconButton(
              tooltip: AppLocalizations.of(context)!.flowDetailEditReplayTip,
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 38, height: 38),
              icon: const Icon(Icons.edit_note_rounded, size: 21),
              onPressed: () {
                Navigator.of(context).push(
                  qingPageRoute(ComposerPage(ctrl: widget.ctrl, initialFlow: f)),
                );
              },
            ),
            PopupMenuButton<String>(
              onSelected: (v) {
                switch (v) {
                  case 'highlight':
                    _pickHighlight();
                  case 'remark':
                    _editRemark();
                  case 'codegen':
                    showCodeGenSheet(
                      context,
                      method: f.method,
                      url: f.url,
                      headers: f.reqHeaders,
                      body: f.reqBody,
                    );
                  case 'curl':
                    _copyText(context, KernelApi.buildCurl(f), AppLocalizations.of(context)!.flowDetailCopiedCurl);
                  case 'url':
                    _copyText(context, f.url, AppLocalizations.of(context)!.captureListCopiedFullUrl);
                  case 'har':
                    _exportSingleHar();
                  case 'flow_export':
                    _exportSingleFlowArchive();
                  case 'diff_anchor':
                    final prevAnchor = widget.ctrl.flowByIdLocal(widget.ctrl.diffAnchorId);
                    if (prevAnchor != null && prevAnchor.id != f.id) {
                      Navigator.of(context).push(
                        qingPageRoute(
                          FlowDiffPage(
                            ctrl: widget.ctrl,
                            leftSummary: prevAnchor,
                            rightSummary: f,
                          ),
                        ),
                      );
                    } else {
                      widget.ctrl.setDiffAnchor(f.id);
                      ScaffoldMessenger.of(context).showSnackBar(
                        SnackBar(
                          content: Text(AppLocalizations.of(context)!.flowDetailDiffBaseSetTip),
                        ),
                      );
                    }
                  case 'jwt':
                    _showJwtDecodeSheet(context, f);
                  case 'new_rw':
                    Navigator.of(context).push(
                      qingPageRoute(
                        RewritePage(ctrl: widget.ctrl, prefillFlow: f),
                      ),
                    );
                  case 'new_bp':
                    Navigator.of(context).push(
                      qingPageRoute(
                        BreakpointPage(
                          ctrl: widget.ctrl,
                          initialTab: 1,
                          prefillFlow: f,
                        ),
                      ),
                    );
                  case 'new_gw':
                    Navigator.of(context).push(
                      qingPageRoute(
                        GatewayPage(ctrl: widget.ctrl, prefillFlow: f),
                      ),
                    );
                  case 'new_th':
                    Navigator.of(context).push(
                      qingPageRoute(
                        ThrottlePage(ctrl: widget.ctrl, prefillFlow: f),
                      ),
                    );
                }
              },
              itemBuilder: (_) => [
                if (!widget.preloadedFull) ...[
                  PopupMenuItem(value: 'highlight', child: Text(AppLocalizations.of(context)!.flowDetailMenuHighlight)),
                  PopupMenuItem(value: 'remark', child: Text(AppLocalizations.of(context)!.historyEditRemarkTitle)),
                  const PopupMenuDivider(),
                ],
                PopupMenuItem(value: 'codegen', child: Text(AppLocalizations.of(context)!.flowDetailMenuCodeGen21)),
                PopupMenuItem(value: 'curl', child: Text(AppLocalizations.of(context)!.flowDetailMenuCopyCurl)),
                PopupMenuItem(value: 'url', child: Text(AppLocalizations.of(context)!.captureListCopyFullUrl)),
                PopupMenuItem(value: 'jwt', child: Text(AppLocalizations.of(context)!.flowDetailMenuJwt)),
                PopupMenuItem(
                  value: 'diff_anchor',
                  child: Text(
                    widget.ctrl.diffAnchorId.isNotEmpty &&
                            widget.ctrl.diffAnchorId != f.id
                        ? AppLocalizations.of(context)!.captureListDiffWithBase
                        : AppLocalizations.of(context)!.captureListSetDiffBase,
                  ),
                ),
                PopupMenuItem(value: 'har', child: Text(AppLocalizations.of(context)!.flowDetailMenuExportHar)),
                PopupMenuItem(value: 'flow_export', child: Text(AppLocalizations.of(context)!.flowDetailMenuExportFlow)),
                const PopupMenuDivider(),
                PopupMenuItem(value: 'new_rw', child: Text(AppLocalizations.of(context)!.flowDetailMenuNewRw)),
                PopupMenuItem(value: 'new_bp', child: Text(AppLocalizations.of(context)!.flowDetailMenuNewBp)),
                PopupMenuItem(value: 'new_gw', child: Text(AppLocalizations.of(context)!.flowDetailMenuNewGw)),
                PopupMenuItem(value: 'new_th', child: Text(AppLocalizations.of(context)!.flowDetailMenuNewTh)),
              ],
            ),
          ],
          bottom: TabBar(
            isScrollable: tabs.length > 4,
            tabAlignment: tabs.length > 4 ? TabAlignment.start : TabAlignment.fill,
            tabs: tabs,
          ),
        ),
        body: _loading
            ? const Center(child: CircularProgressIndicator())
            : TabBarView(children: views),
      ),
    );
  }

  Widget _buildOverview(BuildContext context, FlowItem f) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final mCol = methodColor(f.method);
    final sCol = statusColor(f.statusCode, hasError: f.error.isNotEmpty);
    final hlCol = flowHighlightColor(f.highlight, theme.brightness);
    final activeHits = f.interceptorHits.where((e) => e.count > 0).toList();

    final rows = <(String, String)>[
      ('URL', f.url),
      (AppLocalizations.of(context)!.flowDetailAttrMethod, f.method),
      (
        AppLocalizations.of(context)!.flowDetailAttrStatus,
        f.statusCode > 0
            ? '${f.statusCode} ${f.statusText}'
            : (f.error.isNotEmpty ? AppLocalizations.of(context)!.flowDetailAttrFailed(f.error) : AppLocalizations.of(context)!.flowDetailAttrInProgress)
      ),
      (AppLocalizations.of(context)!.flowDetailAttrProtocol, '${f.scheme.toUpperCase()} / ${f.protocol}'),
      if (f.time != null) (AppLocalizations.of(context)!.flowDetailAttrTime, f.time!.toString().split('.').first),
      (
        AppLocalizations.of(context)!.flowDetailAttrApp,
        f.appPackage.isNotEmpty
            ? '${widget.ctrl.labelForPackage(f.appPackage)} (${f.appPackage})'
            : (f.appName.isNotEmpty ? f.appName : AppLocalizations.of(context)!.controllerUnknownApp)
      ),
      (
        AppLocalizations.of(context)!.flowDetailAttrServerAddr,
        f.serverIP.isNotEmpty
            ? '${f.serverIP}${f.serverPort > 0 ? ":${f.serverPort}" : ""}'
            : f.host
      ),
      if (f.clientIP.isNotEmpty)
        (
          AppLocalizations.of(context)!.flowDetailAttrClientAddr,
          '${f.clientIP}${f.clientPort > 0 ? ":${f.clientPort}" : ""}'
        ),
      if (f.connId > 0 || f.streamId > 0)
        (AppLocalizations.of(context)!.flowDetailAttrConnStream, 'Conn #${f.connId} · Stream #${f.streamId}'),
      (AppLocalizations.of(context)!.flowDetailAttrRespType, f.respContentType.isEmpty ? '-' : f.respContentType),
      if (f.reqContentType.isNotEmpty) (AppLocalizations.of(context)!.flowDetailAttrReqType, f.reqContentType),
      (
        AppLocalizations.of(context)!.flowDetailAttrReqSize,
        f.reqHeadersSize > 0
            ? AppLocalizations.of(context)!.flowDetailAttrSizeBreakdown(formatBytesCompact(f.reqSize), formatBytesCompact(f.reqHeadersSize), formatBytesCompact(f.reqBodySize))
            : formatBytesCompact(f.reqSize)
      ),
      (
        AppLocalizations.of(context)!.flowDetailAttrRespSize,
        f.respHeadersSize > 0
            ? AppLocalizations.of(context)!.flowDetailAttrSizeBreakdown(formatBytesCompact(f.respSize), formatBytesCompact(f.respHeadersSize), formatBytesCompact(f.respBodySize))
            : formatBytesCompact(f.respSize)
      ),
      if (f.totalSize > 0) (AppLocalizations.of(context)!.flowDetailAttrTotalSize, formatBytesCompact(f.totalSize)),
      (AppLocalizations.of(context)!.flowDetailAttrDuration, '${f.durationMs} ms'),
      if (f.replayed) (AppLocalizations.of(context)!.flowDetailAttrSource, AppLocalizations.of(context)!.flowDetailAttrReplayed),
      if (f.gatewayAction.isNotEmpty)
        (
          AppLocalizations.of(context)!.flowDetailAttrGateway,
          '${f.gatewayAction}${f.gatewayRule.isNotEmpty ? " (${f.gatewayRule})" : ""}'
        ),
      if (f.error.isNotEmpty) (AppLocalizations.of(context)!.flowDetailAttrError, f.error),
    ];

    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
      children: [
        // 顶部摘要卡片
        Card(
          child: Padding(
            padding: const EdgeInsets.all(13),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    QingBadgeTag(text: f.method, color: mCol),
                    QingBadgeTag(
                      text: f.statusCode > 0
                          ? '${f.statusCode} ${f.statusText}'.trim()
                          : (f.error.isNotEmpty ? 'ERROR' : 'PENDING'),
                      color: sCol,
                    ),
                    if (f.protocol.isNotEmpty)
                      QingBadgeTag(
                        text: f.protocol,
                        color: theme.colorScheme.onSurfaceVariant,
                        mono: true,
                      ),
                    if (f.isWebSocket)
                      const QingBadgeTag(
                        text: 'WebSocket',
                        color: Color(0xFF0EA5E9),
                      ),
                    if (f.isSSE)
                      const QingBadgeTag(
                        text: 'SSE',
                        color: Color(0xFF0EA5E9),
                      ),
                    if (hlCol != null)
                      QingBadgeTag(
                        text: flowHighlightLabel(f.highlight),
                        color: hlCol,
                      ),
                  ],
                ),
                const SizedBox(height: 8),
                SelectableText(
                  f.url,
                  style: const TextStyle(
                    fontSize: 12.5,
                    fontFamily: 'monospace',
                    height: 1.4,
                  ),
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    _statPill(context, AppLocalizations.of(context)!.flowDetailStatDuration, '${f.durationMs} ms'),
                    const SizedBox(width: 8),
                    _statPill(context, AppLocalizations.of(context)!.flowDetailTabRequest, formatBytesCompact(f.reqSize)),
                    const SizedBox(width: 8),
                    _statPill(context, AppLocalizations.of(context)!.flowDetailTabResponse, formatBytesCompact(f.respSize)),
                  ],
                ),
                if (!widget.preloadedFull) ...[
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 8,
                    runSpacing: 6,
                    children: [
                      OutlinedButton.icon(
                        style: OutlinedButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                        onPressed: _pickHighlight,
                        icon: const Icon(Icons.palette_outlined, size: 15),
                        label: Text(
                          f.highlight.isEmpty
                              ? AppLocalizations.of(context)!.flowDetailMenuHighlight
                              : flowHighlightLabel(f.highlight),
                          style: const TextStyle(fontSize: 12),
                        ),
                      ),
                      OutlinedButton.icon(
                        style: OutlinedButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                        onPressed: _editRemark,
                        icon: const Icon(Icons.sticky_note_2_outlined, size: 15),
                        label: Text(
                          f.remark.isEmpty ? AppLocalizations.of(context)!.captureListAddNote : AppLocalizations.of(context)!.historyEditRemarkTitle,
                          style: const TextStyle(fontSize: 12),
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),

        // 备注卡片
        if (f.remark.isNotEmpty) ...[
          const SizedBox(height: 12),
          Card(
            color: accent.withValues(alpha: 0.09),
            child: ListTile(
              dense: true,
              leading: Icon(
                Icons.sticky_note_2_rounded,
                size: 20,
                color: readableAccentText(accent, theme.brightness),
              ),
              title: Text(
                AppLocalizations.of(context)!.captureListFieldRemark,
                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700),
              ),
              subtitle: SelectableText(
                f.remark,
                style: const TextStyle(fontSize: 13),
              ),
              trailing: widget.preloadedFull
                  ? null
                  : IconButton(
                      icon: const Icon(Icons.edit_outlined, size: 18),
                      onPressed: _editRemark,
                    ),
            ),
          ),
        ],

        // 时间线可视化
        if (f.reqStartMs > 0 && f.respEndMs > f.reqStartMs) ...[
          const SizedBox(height: 14),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecTiming),
          const SizedBox(height: 6),
          _buildTimingCard(context, f),
        ],

        // 拦截器命中明细
        if (activeHits.isNotEmpty) ...[
          const SizedBox(height: 14),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecHits(activeHits.length)),
          const SizedBox(height: 6),
          Card(
            child: Column(
              children: [
                for (var i = 0; i < activeHits.length; i++) ...[
                  if (i > 0) const Divider(),
                  ListTile(
                    dense: true,
                    leading: QingBadgeTag(
                      text: _interceptorKindLabel(activeHits[i].kind),
                      color: const Color(0xFFF59E0B),
                    ),
                    title: Text(
                      activeHits[i].name.isNotEmpty
                          ? activeHits[i].name
                          : _interceptorKindLabel(activeHits[i].kind),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    trailing: Text(
                      AppLocalizations.of(context)!.flowDetailHitCount(activeHits[i].count),
                      style: TextStyle(
                        fontSize: 11.5,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],

        // 控制台提示 (Notes)
        if (f.notes.isNotEmpty) ...[
          const SizedBox(height: 14),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecNotes(f.notes.length)),
          const SizedBox(height: 6),
          Card(
            color: const Color(0xFFD97706).withValues(alpha: 0.08),
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: f.notes
                    .map(
                      (n) => Padding(
                        padding: const EdgeInsets.only(bottom: 4),
                        child: Text(
                          '• $n',
                          style: const TextStyle(fontSize: 12.2, height: 1.45),
                        ),
                      ),
                    )
                    .toList(),
              ),
            ),
          ),
        ],

        // TLS / 证书信息
        if (f.tls != null) ...[
          const SizedBox(height: 14),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecTls),
          const SizedBox(height: 6),
          _buildTlsCard(context, f.tls!),
        ],

        // 基础属性明细
        const SizedBox(height: 14),
        QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecAttrs),
        const SizedBox(height: 6),
        Card(
          child: Column(
            children: [
              for (var i = 0; i < rows.length; i++) ...[
                if (i > 0) const Divider(),
                InkWell(
                  onTap: () =>
                      _copyText(context, rows[i].$2, AppLocalizations.of(context)!.commonCopiedLabel(rows[i].$1)),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 12,
                      vertical: 9,
                    ),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        SizedBox(
                          width: 86,
                          child: Text(
                            rows[i].$1,
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                        Expanded(
                          child: SelectableText(
                            rows[i].$2,
                            style: const TextStyle(
                              fontSize: 12.5,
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
        ),
      ],
    );
  }

  Widget _statPill(BuildContext context, String label, String value) {
    final theme = Theme.of(context);
    return Expanded(
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color:
              theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.6),
          borderRadius: BorderRadius.circular(9),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              label,
              style: TextStyle(
                fontSize: 10.5,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w700,
                fontFamily: 'monospace',
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildTimingCard(BuildContext context, FlowItem f) {
    final total = (f.respEndMs - f.reqStartMs).clamp(1, 1 << 30);
    final sendMs = (f.reqEndMs > f.reqStartMs ? f.reqEndMs - f.reqStartMs : 0)
        .clamp(0, total);
    final waitMs =
        (f.respStartMs > f.reqEndMs ? f.respStartMs - f.reqEndMs : 0)
            .clamp(0, total);
    final recvMs = (total - sendMs - waitMs).clamp(0, total);

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(5),
              child: SizedBox(
                height: 8,
                child: Row(
                  children: [
                    if (sendMs > 0)
                      Expanded(
                        flex: sendMs,
                        child: Container(color: const Color(0xFF3B82F6)),
                      ),
                    if (waitMs > 0)
                      Expanded(
                        flex: waitMs,
                        child: Container(color: const Color(0xFFF59E0B)),
                      ),
                    if (recvMs > 0)
                      Expanded(
                        flex: recvMs,
                        child: Container(color: const Color(0xFF10B981)),
                      ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 14,
              runSpacing: 4,
              children: [
                _legendDot(AppLocalizations.of(context)!.flowDetailTimeSend(sendMs), const Color(0xFF3B82F6)),
                _legendDot(AppLocalizations.of(context)!.flowDetailTimeWait(waitMs), const Color(0xFFF59E0B)),
                _legendDot(AppLocalizations.of(context)!.flowDetailTimeRecv(recvMs), const Color(0xFF10B981)),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _legendDot(String text, Color color) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 8,
          height: 8,
          decoration: BoxDecoration(color: color, shape: BoxShape.circle),
        ),
        const SizedBox(width: 5),
        Text(text, style: const TextStyle(fontSize: 11.5)),
      ],
    );
  }

  Widget _buildTlsCard(BuildContext context, FlowTlsInfo tls) {
    final pairs = <List<String>>[
      if (tls.version.isNotEmpty) [AppLocalizations.of(context)!.flowDetailTlsVersion, tls.version],
      if (tls.cipherSuite.isNotEmpty) [AppLocalizations.of(context)!.flowDetailTlsCipher, tls.cipherSuite],
      if (tls.alpn.isNotEmpty) ['ALPN', tls.alpn],
      if (tls.serverName.isNotEmpty) ['SNI', tls.serverName],
      if (tls.serverCert != null && tls.serverCert!.commonName.isNotEmpty)
        [AppLocalizations.of(context)!.flowDetailTlsCn, tls.serverCert!.commonName],
      if (tls.serverCert != null &&
          tls.serverCert!.issuerCommonName.isNotEmpty)
        [AppLocalizations.of(context)!.flowDetailTlsIssuer, tls.serverCert!.issuerCommonName],
      if (tls.serverCert != null && tls.serverCert!.notAfter.isNotEmpty)
        [AppLocalizations.of(context)!.flowDetailTlsNotAfter, tls.serverCert!.notAfter],
      if (tls.certWarning.isNotEmpty) [AppLocalizations.of(context)!.flowDetailTlsWarning, tls.certWarning],
      if (tls.handshakeError.isNotEmpty) [AppLocalizations.of(context)!.flowDetailTlsHandshakeErr, tls.handshakeError],
    ];
    return _kvTable(context, pairs, copyLabel: AppLocalizations.of(context)!.flowDetailTlsCopyLabel);
  }

  String _interceptorKindLabel(String kind) => switch (kind) {
        'rewrite' => LocaleController.currentL10n.flowDetailHitRewrite,
        'breakpoint' => LocaleController.currentL10n.flowDetailHitBreakpoint,
        'gate' => LocaleController.currentL10n.flowDetailHitGate,
        'mapLocal' => LocaleController.currentL10n.flowDetailHitMapLocal,
        'mirror' => LocaleController.currentL10n.flowDetailHitMirror,
        'script' => LocaleController.currentL10n.flowDetailHitScript,
        _ => kind,
      };

  Widget _buildRequestTab(BuildContext context, FlowItem f) {
    final uri = Uri.tryParse(f.url);
    final queryParams =
        uri?.queryParametersAll ?? const <String, List<String>>{};
    final cookies = parseRequestCookies(f.reqHeaders);
    final isForm = isUrlEncodedFormContentType(f.reqContentType);
    final formEntries = isForm ? parseUrlEncodedForm(f.reqBody) : const <ParsedFormEntry>[];

    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
      children: [
        if (queryParams.isNotEmpty) ...[
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecQuery(queryParams.length)),
          const SizedBox(height: 6),
          _kvTable(
            context,
            [
              for (final e in queryParams.entries)
                for (final v in e.value) [e.key, v],
            ],
            copyLabel: AppLocalizations.of(context)!.flowDetailQueryLabel,
          ),
          const SizedBox(height: 16),
        ],
        if (cookies.isNotEmpty) ...[
          QingSectionHeader(title: 'Cookies (${cookies.length})'),
          const SizedBox(height: 6),
          _kvTable(
            context,
            cookies.map((c) => [c.$1, c.$2]).toList(),
            copyLabel: 'Cookie',
          ),
          const SizedBox(height: 16),
        ],
        QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecReqHeaders(f.reqHeaders.length)),
        const SizedBox(height: 6),
        _kvTable(context, f.reqHeaders, copyLabel: AppLocalizations.of(context)!.captureListFieldReqHeader),
        if (formEntries.isNotEmpty) ...[
          const SizedBox(height: 16),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecForm(formEntries.length)),
          const SizedBox(height: 6),
          _buildFormTable(context, formEntries),
        ],
        if (f.reqTrailers.isNotEmpty) ...[
          const SizedBox(height: 16),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecReqTrailers(f.reqTrailers.length)),
          const SizedBox(height: 6),
          _kvTable(context, f.reqTrailers, copyLabel: 'Trailer'),
        ],
        const SizedBox(height: 16),
        _buildBodySection(
          context,
          title: AppLocalizations.of(context)!.flowDetailSecReqBody(formatBytesCompact(f.reqSize)),
          bodyText: f.reqBody,
          bodyBase64: f.effectiveReqBodyBase64,
          contentType: f.reqContentType,
          viewMode: _reqBodyView,
          canLoadFull: (f.reqBodyLite || f.reqTruncated) && !widget.preloadedFull,
          loadingFull: _loadingReqFull,
          onLoadFull: () => _loadDecodedBody('req'),
          onViewChange: (v) => setState(() => _reqBodyView = v),
        ),
      ],
    );
  }

  Widget _buildResponseTab(BuildContext context, FlowItem f) {
    final setCookies = parseResponseSetCookies(f.respHeaders);

    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
      children: [
        if (f.earlyHints.isNotEmpty) ...[
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecEarlyHints(f.earlyHints.length)),
          const SizedBox(height: 6),
          for (final eh in f.earlyHints) ...[
            Card(
              margin: const EdgeInsets.only(bottom: 8),
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    QingBadgeTag(
                      text: '${eh.code} ${eh.status}'.trim(),
                      color: const Color(0xFF0EA5E9),
                    ),
                    const SizedBox(height: 6),
                    for (final h in eh.headers)
                      Text(
                        '${h[0]}: ${h[1]}',
                        style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ],
          const SizedBox(height: 12),
        ],
        if (setCookies.isNotEmpty) ...[
          QingSectionHeader(title: 'Set-Cookie (${setCookies.length})'),
          const SizedBox(height: 6),
          Card(
            child: Column(
              children: [
                for (var i = 0; i < setCookies.length; i++) ...[
                  if (i > 0) const Divider(),
                  ListTile(
                    dense: true,
                    title: Text(
                      '${setCookies[i].name} = ${setCookies[i].value}',
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        fontFamily: 'monospace',
                      ),
                    ),
                    subtitle: setCookies[i].attrsSummary.isNotEmpty
                        ? Text(
                            setCookies[i].attrsSummary,
                            style: const TextStyle(fontSize: 11),
                          )
                        : null,
                    onTap: () => _copyText(
                      context,
                      '${setCookies[i].name}=${setCookies[i].value}',
                      AppLocalizations.of(context)!.flowDetailCopiedCookie,
                    ),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(height: 16),
        ],
        QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecRespHeaders(f.respHeaders.length)),
        const SizedBox(height: 6),
        _kvTable(context, f.respHeaders, copyLabel: AppLocalizations.of(context)!.captureListFieldRespHeader),
        if (f.respTrailers.isNotEmpty) ...[
          const SizedBox(height: 16),
          QingSectionHeader(title: AppLocalizations.of(context)!.flowDetailSecRespTrailers(f.respTrailers.length)),
          const SizedBox(height: 6),
          _kvTable(context, f.respTrailers, copyLabel: 'Trailer'),
        ],
        const SizedBox(height: 16),
        _buildBodySection(
          context,
          title: AppLocalizations.of(context)!.flowDetailSecRespBody(formatBytesCompact(f.respSize)),
          bodyText: f.respBody,
          bodyBase64: f.respBodyBase64,
          contentType: f.respContentType,
          viewMode: _respBodyView,
          canLoadFull:
              (f.respBodyLite || f.respTruncated) && !widget.preloadedFull,
          loadingFull: _loadingRespFull,
          onLoadFull: () => _loadDecodedBody('resp'),
          onViewChange: (v) => setState(() => _respBodyView = v),
        ),
      ],
    );
  }

  Widget _buildFormTable(
    BuildContext context,
    List<ParsedFormEntry> entries,
  ) {
    final theme = Theme.of(context);
    return Card(
      child: Column(
        children: [
          for (var i = 0; i < entries.length; i++) ...[
            if (i > 0) const Divider(),
            InkWell(
              onTap: () => _copyText(
                context,
                '${entries[i].key}=${entries[i].value}',
                AppLocalizations.of(context)!.flowDetailCopiedFormField,
              ),
              child: Padding(
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      width: 108,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            entries[i].key,
                            style: const TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              fontFamily: 'monospace',
                            ),
                          ),
                          if (entries[i].isJson) ...[
                            const SizedBox(height: 3),
                            QingBadgeTag(
                              text: AppLocalizations.of(context)!.flowDetailEmbeddedJson,
                              color: Color(0xFF0EA5E9),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: SelectableText(
                        entries[i].value,
                        style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ),
                    if (entries[i].isJson)
                      IconButton(
                        tooltip: AppLocalizations.of(context)!.flowDetailFmtJsonTip,
                        visualDensity: VisualDensity.compact,
                        icon: Icon(
                          Icons.data_object_rounded,
                          size: 18,
                          color: readableAccentText(
                            theme.colorScheme.primary,
                            theme.brightness,
                          ),
                        ),
                        onPressed: () {
                          final pretty = _tryPrettyJson(entries[i].value);
                          showModalBottomSheet<void>(
                            context: context,
                            isScrollControlled: true,
                            showDragHandle: true,
                            builder: (ctx) => DraggableScrollableSheet(
                              expand: false,
                              initialChildSize: 0.68,
                              minChildSize: 0.4,
                              maxChildSize: 0.92,
                              builder: (ctx, sc) => Padding(
                                padding:
                                    const EdgeInsets.fromLTRB(16, 0, 16, 16),
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    QingSheetHeader(
                                      title: AppLocalizations.of(ctx)!.flowDetailFormFieldTitle(entries[i].key),
                                      subtitle: AppLocalizations.of(ctx)!.flowDetailEmbeddedJsonSub,
                                      trailing: TextButton.icon(
                                        onPressed: () => _copyText(
                                          context,
                                          pretty,
                                          AppLocalizations.of(ctx)!.flowDetailCopiedJson,
                                        ),
                                        icon: const Icon(Icons.copy_rounded,
                                            size: 16),
                                        label: Text(AppLocalizations.of(context)!.commonCopy),
                                      ),
                                    ),
                                    const SizedBox(height: 8),
                                    Expanded(
                                      child: SingleChildScrollView(
                                        controller: sc,
                                        child: QingCodeViewer(
                                          text: pretty,
                                          jsonHighlight: true,
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          );
                        },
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

  Widget _buildRawTab(BuildContext context, FlowItem f) {
    final hasHostHdr =
        f.reqHeaders.any((h) => h.isNotEmpty && h[0].toLowerCase() == 'host');
    final reqRaw = StringBuffer()
      ..writeln(
          '${f.method} ${f.path.isEmpty ? "/" : f.path} ${f.protocol.isEmpty ? "HTTP/1.1" : f.protocol}');
    if (!hasHostHdr && f.host.isNotEmpty) {
      reqRaw.writeln('Host: ${f.host}');
    }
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
          tabLabel: AppLocalizations.of(context)!.flowDetailTabRequest,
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
          tabLabel: AppLocalizations.of(context)!.flowDetailTabResponse,
        ),
      );
    }

    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
      children: [
        QingSectionHeader(
          title: AppLocalizations.of(context)!.flowDetailRawReqTitle,
          trailing: TextButton.icon(
            onPressed: () =>
                _copyText(context, reqRaw.toString(), AppLocalizations.of(context)!.flowDetailCopiedRawReq),
            icon: const Icon(Icons.copy_rounded, size: 15),
            label: Text(AppLocalizations.of(context)!.commonCopy),
          ),
        ),
        QingCodeViewer(text: reqRaw.toString()),
        const SizedBox(height: 16),
        QingSectionHeader(
          title: AppLocalizations.of(context)!.flowDetailRawRespTitle,
          trailing: TextButton.icon(
            onPressed: () =>
                _copyText(context, respRaw.toString(), AppLocalizations.of(context)!.flowDetailCopiedRawResp),
            icon: const Icon(Icons.copy_rounded, size: 15),
            label: Text(AppLocalizations.of(context)!.commonCopy),
          ),
        ),
        QingCodeViewer(text: respRaw.toString()),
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
    required bool canLoadFull,
    required bool loadingFull,
    required VoidCallback onLoadFull,
    required ValueChanged<String> onViewChange,
  }) {
    final theme = Theme.of(context);
    final isImage =
        contentType.toLowerCase().startsWith('image/') && bodyBase64.isNotEmpty;
    final hasAny = bodyText.isNotEmpty || bodyBase64.isNotEmpty;
    final decodedBytes = bodyBase64.isNotEmpty
        ? FlowDetailPage.tryDecodeBase64(bodyBase64)
        : null;
    final isJsonText = looksLikeJsonText(bodyText);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        QingSectionHeader(
          title: title,
          trailing: hasAny
              ? TextButton.icon(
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
                  label: Text(AppLocalizations.of(context)!.commonCopy),
                )
              : null,
        ),
        if (canLoadFull) ...[
          const SizedBox(height: 6),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            decoration: BoxDecoration(
              color: theme.colorScheme.primary.withValues(alpha: 0.10),
              borderRadius: BorderRadius.circular(10),
            ),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.flowDetailBodyTruncatedHint,
                    style: TextStyle(fontSize: 12),
                  ),
                ),
                FilledButton.tonal(
                  style: FilledButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: loadingFull ? null : onLoadFull,
                  child: Text(loadingFull ? AppLocalizations.of(context)!.historyLoading : AppLocalizations.of(context)!.flowDetailLoadFullBody),
                ),
              ],
            ),
          ),
        ],
        if (!hasAny)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 12),
            child: Text(
              AppLocalizations.of(context)!.flowDetailNoBody,
              style: TextStyle(color: theme.colorScheme.onSurfaceVariant),
            ),
          )
        else ...[
          const SizedBox(height: 4),
          Wrap(
            spacing: 6,
            runSpacing: 4,
            children: [
              _modeChip(context, 'auto', AppLocalizations.of(context)!.flowDetailModeAutoJson, viewMode, onViewChange),
              if (isJsonText)
                _modeChip(context, 'tree', AppLocalizations.of(context)!.flowDetailModeJsonTree, viewMode, onViewChange),
              _modeChip(context, 'text', AppLocalizations.of(context)!.flowDetailModeText, viewMode, onViewChange),
              _modeChip(context, 'hex', 'Hex', viewMode, onViewChange),
              if (isMultipartContentType(contentType))
                _modeChip(context, 'multipart', 'Multipart', viewMode, onViewChange),
              if (tryParseGraphQL(contentType, bodyText) != null)
                _modeChip(context, 'graphql', 'GraphQL', viewMode, onViewChange),
              if (isImage)
                _modeChip(context, 'image', AppLocalizations.of(context)!.captureListTypeImage, viewMode, onViewChange),
              if (bodyBase64.isNotEmpty && !isImage) ...[
                ActionChip(
                  label: const Text('Proto', style: TextStyle(fontSize: 11.5)),
                  visualDensity: VisualDensity.compact,
                  onPressed: () => _showRemoteDecodeSheet(
                    context,
                    kind: 'proto',
                    side: title.startsWith(AppLocalizations.of(context)!.flowDetailSecReqBody('').split('(').first.trim()) ? 'req' : 'resp',
                    contentType: contentType,
                    bodyBase64: bodyBase64,
                  ),
                ),
                ActionChip(
                  label: const Text('CBOR', style: TextStyle(fontSize: 11.5)),
                  visualDensity: VisualDensity.compact,
                  onPressed: () => _showRemoteDecodeSheet(
                    context,
                    kind: 'cbor',
                    side: title.startsWith(AppLocalizations.of(context)!.flowDetailSecReqBody('').split('(').first.trim()) ? 'req' : 'resp',
                    contentType: contentType,
                    bodyBase64: bodyBase64,
                  ),
                ),
                ActionChip(
                  label: const Text('MsgPack', style: TextStyle(fontSize: 11.5)),
                  visualDensity: VisualDensity.compact,
                  onPressed: () => _showRemoteDecodeSheet(
                    context,
                    kind: 'msgpack',
                    side: title.startsWith(AppLocalizations.of(context)!.flowDetailSecReqBody('').split('(').first.trim()) ? 'req' : 'resp',
                    contentType: contentType,
                    bodyBase64: bodyBase64,
                  ),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          if (viewMode == 'tree' && isJsonText)
            Builder(builder: (_) {
              try {
                final decoded = jsonDecode(bodyText.trim());
                return QingJsonTreeView(data: decoded);
              } catch (_) {
                return QingCodeViewer(text: bodyText);
              }
            })
          else if (viewMode == 'multipart')
            Builder(builder: (_) {
              final parts = parseMultipartBody(
                contentType: contentType,
                bodyText: bodyText,
                bodyBase64: bodyBase64,
              );
              if (parts.isEmpty) {
                return QingCodeViewer(
                  text: AppLocalizations.of(context)!.flowDetailMultipartErr,
                  showSearchToggle: false,
                );
              }
              return Column(
                children: [
                  for (final pt in parts)
                    Card(
                      margin: const EdgeInsets.only(bottom: 8),
                      child: Padding(
                        padding: const EdgeInsets.all(10),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Wrap(
                              spacing: 6,
                              runSpacing: 4,
                              children: [
                                QingBadgeTag(
                                  text: pt.name.isEmpty ? '<${AppLocalizations.of(context)!.commonUnnamed}>' : pt.name,
                                  color: theme.colorScheme.primary,
                                  mono: true,
                                ),
                                if (pt.isFile)
                                  QingBadgeTag(
                                    text: AppLocalizations.of(context)!.flowDetailMultipartFile(pt.fileName),
                                    color: const Color(0xFF0EA5E9),
                                  ),
                                QingBadgeTag(
                                  text: formatBytesCompact(pt.byteLength),
                                  color: theme.colorScheme.onSurfaceVariant,
                                  mono: true,
                                ),
                              ],
                            ),
                            if (!pt.isFile && pt.textValue.isNotEmpty) ...[
                              const SizedBox(height: 6),
                              QingCodeViewer(
                                text: pt.textValue,
                                jsonHighlight: looksLikeJsonText(pt.textValue),
                                showSearchToggle: false,
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                ],
              );
            })
          else if (viewMode == 'graphql')
            Builder(builder: (_) {
              final gql = tryParseGraphQL(contentType, bodyText);
              if (gql == null) return QingCodeViewer(text: bodyText);
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (gql.operationName.isNotEmpty) ...[
                    QingBadgeTag(
                      text: 'Operation: ${gql.operationName}',
                      color: const Color(0xFF8B5CF6),
                    ),
                    const SizedBox(height: 6),
                  ],
                  const QingSectionHeader(title: 'Query'),
                  QingCodeViewer(text: gql.query, showSearchToggle: false),
                  if (gql.prettyVariables.isNotEmpty) ...[
                    const SizedBox(height: 10),
                    const QingSectionHeader(title: 'Variables'),
                    QingCodeViewer(
                      text: gql.prettyVariables,
                      jsonHighlight: true,
                      showSearchToggle: false,
                    ),
                  ],
                ],
              );
            })
          else if (viewMode == 'image' || (viewMode == 'auto' && isImage))
            decodedBytes != null
                ? Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        AppLocalizations.of(context)!.flowDetailImageMetaHint(contentType.isNotEmpty ? '$contentType · ' : '', formatBytesCompact(decodedBytes.length)),
                        style: TextStyle(
                          fontSize: 11.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 8),
                      GestureDetector(
                        onTap: () => _openImageViewer(decodedBytes),
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(10),
                          child: Image.memory(
                            decodedBytes,
                            fit: BoxFit.contain,
                            errorBuilder: (_, _, _) => Text(AppLocalizations.of(context)!.flowDetailImageDecodeFail),
                          ),
                        ),
                      ),
                    ],
                  )
                : QingCodeViewer(
                    text: AppLocalizations.of(context)!.flowDetailImageB64Invalid,
                    showSearchToggle: false,
                  )
          else if (viewMode == 'hex')
            bodyBase64.isNotEmpty && decodedBytes == null
                ? QingCodeViewer(
                    text: AppLocalizations.of(context)!.flowDetailBinB64Invalid,
                    showSearchToggle: false,
                  )
                : QingCodeViewer(
                    text: _toHexDump(decodedBytes ?? utf8.encode(bodyText)),
                    initialWrap: false,
                  )
          else if (bodyText.isEmpty && bodyBase64.isNotEmpty)
            QingCodeViewer(
              text: decodedBytes != null
                  ? AppLocalizations.of(context)!.flowDetailBinNoTextHint(decodedBytes.length, isImage ? AppLocalizations.of(context)!.flowDetailOrImageView : '')
                  : AppLocalizations.of(context)!.flowDetailBinInvalidTextHint(bodyBase64.length),
              showSearchToggle: false,
            )
          else
            QingCodeViewer(
              text: viewMode == 'auto' ? _tryPrettyJson(bodyText) : bodyText,
              jsonHighlight: viewMode == 'auto' && isJsonText,
            ),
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
          fontWeight: FontWeight.w600,
          color: selected ? inkOnAccent(accent) : null,
        ),
      ),
      selected: selected,
      selectedColor: accent,
      showCheckmark: false,
      chipAnimationStyle: kQingChipNoJumpAnimation,
      visualDensity: VisualDensity.compact,
      onSelected: (_) => onTap(value),
    );
  }

  Widget _kvTable(
    BuildContext context,
    List<List<String>> pairs, {
    String? copyLabel,
  }) {
    if (pairs.isEmpty) {
      return Text(
        AppLocalizations.of(context)!.flowDetailNone,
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
                context,
                '${pairs[i][0]}: ${pairs[i][1]}',
                AppLocalizations.of(context)!.commonCopiedLabel(copyLabel ?? AppLocalizations.of(context)!.flowDetailFieldDefault),
              ),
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
      sb.writeln(AppLocalizations.of(context)!.flowDetailHexTruncated(bytes.length));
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
