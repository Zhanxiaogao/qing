import 'dart:convert';
import 'package:flutter/material.dart';
import '../core/code_generator.dart';
import '../core/kernel_api.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';

/// 双会话对比（Diff）页面：总览 / 请求头 / 请求体 / 响应头 / 响应体。
class FlowDiffPage extends StatefulWidget {
  final CaptureController ctrl;
  final FlowItem leftSummary;
  final FlowItem rightSummary;

  const FlowDiffPage({
    super.key,
    required this.ctrl,
    required this.leftSummary,
    required this.rightSummary,
  });

  @override
  State<FlowDiffPage> createState() => _FlowDiffPageState();
}

class _FlowDiffPageState extends State<FlowDiffPage> {
  FlowItem? _left;
  FlowItem? _right;
  bool _swapped = false;
  bool _loading = true;
  bool _onlyChanges = true;
  bool _formatJson = true;
  String? _loadError;
  bool _leftMissing = false;
  bool _rightMissing = false;

  // 缓存每个 Tab 的 LCS Diff 结果，避免切换「仅差异」时反复重算
  final Map<String, List<DiffLine>> _diffCache = <String, List<DiffLine>>{};

  @override
  void initState() {
    super.initState();
    _loadBoth();
  }

  Future<void> _loadBoth() async {
    setState(() {
      _loading = true;
      _loadError = null;
      _leftMissing = false;
      _rightMissing = false;
      _diffCache.clear();
    });
    try {
      final res = await Future.wait<FlowItem?>([
        widget.ctrl.api.fetchFlowDetail(widget.leftSummary.id),
        widget.ctrl.api.fetchFlowDetail(widget.rightSummary.id),
      ]);
      if (!mounted) return;
      setState(() {
        _left = res[0] ?? widget.leftSummary;
        _right = res[1] ?? widget.rightSummary;
        _leftMissing = res[0] == null;
        _rightMissing = res[1] == null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _left = widget.leftSummary;
        _right = widget.rightSummary;
        _loadError = AppLocalizations.of(context)!.flowDiffLoadErr('$e');
        _loading = false;
      });
    }
  }

  String _headersText(List<List<String>> hs) {
    final sorted = hs.map((e) => '${e[0]}: ${e.length > 1 ? e[1] : ""}').toList()
      ..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
    return sorted.join('\n');
  }

  String _bodyText(FlowItem f, {required bool isReq}) {
    final raw = isReq ? f.reqBody : f.respBody;
    final b64 = isReq ? f.effectiveReqBodyBase64 : f.respBodyBase64;
    final lite = isReq ? f.reqBodyLite : f.respBodyLite;
    final sz = isReq ? f.reqBodySize : f.respBodySize;
    if (raw.isEmpty) {
      if (b64.isNotEmpty) {
        return AppLocalizations.of(context)!.flowDiffBinaryPlaceholder(formatBytesCompact(sz > 0 ? sz : (b64.length * 3) ~/ 4));
      }
      if (lite) {
        return AppLocalizations.of(context)!.flowDiffSummaryOnlyPlaceholder;
      }
      return '';
    }
    if (!_formatJson) return raw;
    final t = raw.trim();
    if ((t.startsWith('{') && t.endsWith('}')) ||
        (t.startsWith('[') && t.endsWith(']'))) {
      try {
        return const JsonEncoder.withIndent('  ').convert(jsonDecode(t));
      } catch (_) {}
    }
    return raw;
  }

  List<DiffLine> _getDiff(String key, String left, String right) {
    final cacheKey = '$key|$_formatJson|${left.hashCode}|${left.length}|${right.hashCode}|${right.length}';
    return _diffCache.putIfAbsent(cacheKey, () => computeLineDiff(left, right));
  }

  int _diffCount(List<DiffLine> lines) {
    var c = 0;
    for (final l in lines) {
      if (l.kind != DiffKind.unchanged) c++;
    }
    return c;
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final baseL = _left ?? widget.leftSummary;
    final baseR = _right ?? widget.rightSummary;
    final l = _swapped ? baseR : baseL;
    final r = _swapped ? baseL : baseR;

    final overviewL =
        'Method: ${l.method}\nURL: ${l.url}\nStatus: ${l.statusCode} ${l.statusText}\nProtocol: ${l.protocol}\nDuration: ${l.durationMs}ms\nReqSize: ${l.reqSize}B\nRespSize: ${l.respSize}B';
    final overviewR =
        'Method: ${r.method}\nURL: ${r.url}\nStatus: ${r.statusCode} ${r.statusText}\nProtocol: ${r.protocol}\nDuration: ${r.durationMs}ms\nReqSize: ${r.reqSize}B\nRespSize: ${r.respSize}B';
    final reqHL = _headersText(l.reqHeaders);
    final reqHR = _headersText(r.reqHeaders);
    final reqBL = _bodyText(l, isReq: true);
    final reqBR = _bodyText(r, isReq: true);
    final respHL = _headersText(l.respHeaders);
    final respHR = _headersText(r.respHeaders);
    final respBL = _bodyText(l, isReq: false);
    final respBR = _bodyText(r, isReq: false);

    final dOverview = _getDiff('ov', overviewL, overviewR);
    final dReqH = _getDiff('rh', reqHL, reqHR);
    final dReqB = _getDiff('rb', reqBL, reqBR);
    final dRespH = _getDiff('sh', respHL, respHR);
    final dRespB = _getDiff('sb', respBL, respBR);

    String tabLabel(String name, List<DiffLine> lines) {
      if (_loading) return name;
      final n = _diffCount(lines);
      return n > 0 ? '$name ($n)' : name;
    }

    return DefaultTabController(
      length: 5,
      child: Scaffold(
        appBar: AppBar(
          title: Text(AppLocalizations.of(context)!.flowDiffTitle),
          actions: [
            IconButton(
              tooltip: AppLocalizations.of(context)!.flowDiffSwapTip,
              icon: const Icon(Icons.swap_vert_rounded, size: 21),
              onPressed: () => setState(() => _swapped = !_swapped),
            ),
            IconButton(
              tooltip: _onlyChanges ? AppLocalizations.of(context)!.flowDiffShowAllLines : AppLocalizations.of(context)!.flowDiffOnlyChanges,
              icon: Icon(
                _onlyChanges
                    ? Icons.difference_rounded
                    : Icons.article_outlined,
                color: _onlyChanges ? accent : null,
              ),
              onPressed: () => setState(() => _onlyChanges = !_onlyChanges),
            ),
            IconButton(
              tooltip: _formatJson ? AppLocalizations.of(context)!.flowDiffDisableJsonFmt : AppLocalizations.of(context)!.flowDiffEnableJsonFmt,
              icon: Icon(
                Icons.data_object_rounded,
                color: _formatJson ? accent : null,
              ),
              onPressed: () => setState(() {
                _formatJson = !_formatJson;
                _diffCache.clear();
              }),
            ),
          ],
          bottom: TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            tabs: [
              Tab(text: tabLabel(AppLocalizations.of(context)!.flowDiffTabOverview, dOverview)),
              Tab(text: tabLabel(AppLocalizations.of(context)!.flowDiffTabReqHeaders, dReqH)),
              Tab(text: tabLabel(AppLocalizations.of(context)!.flowDiffTabReqBody, dReqB)),
              Tab(text: tabLabel(AppLocalizations.of(context)!.flowDiffTabRespHeaders, dRespH)),
              Tab(text: tabLabel(AppLocalizations.of(context)!.flowDiffTabRespBody, dRespB)),
            ],
          ),
        ),
        body: _loading
            ? const Center(child: CircularProgressIndicator())
            : Column(
                children: [
                  if (_loadError != null || _leftMissing || _rightMissing)
                    Container(
                      width: double.infinity,
                      margin: const EdgeInsets.fromLTRB(12, 8, 12, 0),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 6,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0xFFD97706).withValues(alpha: 0.14),
                        borderRadius: BorderRadius.circular(8),
                      ),
                      child: Row(
                        children: [
                          const Icon(Icons.warning_amber_rounded,
                              size: 16, color: Color(0xFFD97706)),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              _loadError ??
                                  AppLocalizations.of(context)!.flowDiffMissingFullBanner(_leftMissing && _rightMissing ? AppLocalizations.of(context)!.flowDiffSideBoth : (_leftMissing ? AppLocalizations.of(context)!.flowDiffSideA : AppLocalizations.of(context)!.flowDiffSideB)),
                              style: const TextStyle(
                                fontSize: 11.5,
                                color: Color(0xFFD97706),
                              ),
                            ),
                          ),
                          TextButton(
                            style: TextButton.styleFrom(
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: _loadBoth,
                            child: Text(AppLocalizations.of(context)!.commonRetry,
                                style: TextStyle(fontSize: 11.5)),
                          ),
                        ],
                      ),
                    ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
                    child: Card(
                      margin: EdgeInsets.zero,
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 8,
                        ),
                        child: Column(
                          children: [
                            _pairHeaderRow(
                                context, 'A', l, const Color(0xFFDC2626)),
                            const Divider(height: 10),
                            _pairHeaderRow(
                                context, 'B', r, const Color(0xFF16A34A)),
                          ],
                        ),
                      ),
                    ),
                  ),
                  Expanded(
                    child: TabBarView(
                      children: [
                        _buildDiffTab(AppLocalizations.of(context)!.flowDiffHeadOverview, dOverview),
                        _buildDiffTab(AppLocalizations.of(context)!.flowDiffHeadReqHeaders, dReqH),
                        _buildDiffTab(AppLocalizations.of(context)!.flowDiffHeadReqBody, dReqB),
                        _buildDiffTab(AppLocalizations.of(context)!.flowDiffHeadRespHeaders, dRespH),
                        _buildDiffTab(AppLocalizations.of(context)!.flowDiffHeadRespBody, dRespB),
                      ],
                    ),
                  ),
                ],
              ),
      ),
    );
  }

  Widget _pairHeaderRow(
    BuildContext context,
    String tag,
    FlowItem f,
    Color color,
  ) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        QingBadgeTag(text: tag, color: color),
        const SizedBox(width: 5),
        QingBadgeTag(text: f.method, color: methodColor(f.method), mono: true),
        const SizedBox(width: 4),
        QingBadgeTag(
          text: f.statusCode > 0 ? '${f.statusCode}' : 'ERR',
          color: statusColor(f.statusCode, hasError: f.error.isNotEmpty),
          mono: true,
        ),
        const SizedBox(width: 6),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                f.path.isNotEmpty ? f.path : f.url,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 12,
                  fontFamily: 'monospace',
                  fontWeight: FontWeight.w600,
                ),
              ),
              Text(
                f.host,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 10.5,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildDiffTab(String title, List<DiffLine> lines) {
    final added = lines.where((l) => l.kind == DiffKind.added).length;
    final removed = lines.where((l) => l.kind == DiffKind.removed).length;
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 6, 12, 24),
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 6,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(
              title,
              style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
            ),
            QingBadgeTag(
                text: '+$added', color: const Color(0xFF16A34A), mono: true),
            QingBadgeTag(
                text: '-$removed', color: const Color(0xFFDC2626), mono: true),
          ],
        ),
        const SizedBox(height: 8),
        QingDiffViewer(lines: lines, onlyChanges: _onlyChanges),
      ],
    );
  }
}
