import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/rewrite_helpers.dart';
import '../theme/qing_theme.dart';

/// 动态替换「变量助手」底部抽屉（与桌面端同源后端 API：/api/rewrite/dynamic/inspect & /recent）。
/// 支持「替换请求·动态请求」与「替换响应·动态响应」，单体与协同模式通用。
class RewriteDynamicAssistSheet extends StatefulWidget {
  final KernelApi api;
  final bool isRequest;
  final String ruleUrl;
  final String ruleMethod;
  final bool wildcard;
  final String Function() getBodyText;
  final void Function(String nextBody, String toastMsg) onApplyBody;

  const RewriteDynamicAssistSheet({
    super.key,
    required this.api,
    required this.isRequest,
    required this.ruleUrl,
    required this.ruleMethod,
    required this.wildcard,
    required this.getBodyText,
    required this.onApplyBody,
  });

  @override
  State<RewriteDynamicAssistSheet> createState() =>
      _RewriteDynamicAssistSheetState();
}

class _RewriteDynamicAssistSheetState extends State<RewriteDynamicAssistSheet> {
  static const _scopes = [
    ('auto', '自动'),
    ('data', 'req.data'),
    ('json', 'req.json'),
    ('form', 'req.form'),
    ('query', 'req.query'),
    ('headers', 'req.headers'),
  ];

  static const _matchLabels = {
    'exact_value': '值精确命中',
    'list_item': '列表项命中',
    'exact_key': '字段名命中',
    'contains_value': '值包含',
    'contains_key': '字段包含',
  };

  bool _useRawSample = false;
  String _scope = 'auto';
  String _selectedFlowId = '';
  final TextEditingController _recentSearchCtrl = TextEditingController();
  final TextEditingController _rawSampleCtrl = TextEditingController();
  final TextEditingController _targetCtrl = TextEditingController();

  List<RewriteRecentFlowItem> _recentFlows = const [];
  bool _loadingRecent = false;
  bool _inspecting = false;
  DynamicInspectResult? _result;

  // 当前选中的候选变量
  String _selPath = '';
  String _selExpr = '';
  String _selListExpr = '';
  String _selRawValue = '';
  String _selRendered = '';
  String _selRenderedList = '';
  bool _useList = false;

  Timer? _debounce;

  @override
  void initState() {
    super.initState();
    _loadRecent();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _recentSearchCtrl.dispose();
    _rawSampleCtrl.dispose();
    _targetCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadRecent() async {
    setState(() => _loadingRecent = true);
    final items = await widget.api.fetchRewriteRecentFlows(
      url: widget.ruleUrl,
      method: widget.ruleMethod,
      wildcard: widget.wildcard,
      query: _recentSearchCtrl.text,
      limit: 20,
      forModify: false,
    );
    if (!mounted) return;
    setState(() {
      _recentFlows = items;
      _loadingRecent = false;
    });
    if (!_useRawSample && _selectedFlowId.isEmpty && items.isNotEmpty) {
      _selectedFlowId = items.first.id;
      await _runInspect();
    }
  }

  void _scheduleInspect() {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 220), _runInspect);
  }

  Future<void> _runInspect() async {
    if (!_useRawSample && _selectedFlowId.isEmpty) return;
    if (_useRawSample && _rawSampleCtrl.text.trim().isEmpty) {
      setState(() => _result = null);
      return;
    }
    setState(() => _inspecting = true);
    final res = await widget.api.inspectDynamicSample(
      flowId: _useRawSample ? '' : _selectedFlowId,
      raw: _useRawSample ? _rawSampleCtrl.text : '',
      scope: _scope,
      target: _targetCtrl.text.trim(),
      expr: _activeExpr,
      template: widget.getBodyText(),
    );
    if (!mounted) return;
    setState(() {
      _result = res;
      _inspecting = false;
    });
  }

  String get _activeExpr =>
      _useList && _selListExpr.isNotEmpty ? _selListExpr : _selExpr;

  void _selectVar({
    required String path,
    required String expr,
    required String listExpr,
    required String rawValue,
    required String rendered,
    required String renderedList,
  }) {
    setState(() {
      _selPath = path;
      _selExpr = expr;
      _selListExpr = listExpr;
      _selRawValue = rawValue;
      _selRendered = rendered;
      _selRenderedList = renderedList;
    });
    _runInspect();
  }

  void _insertToBody() {
    final expr = _activeExpr;
    if (expr.isEmpty) return;
    final cur = widget.getBodyText();
    final next = cur.isEmpty ? expr : '$cur$expr';
    widget.onApplyBody(next, '已追加变量 $expr 到正文');
    _runInspect();
  }

  void _smartReplaceInBody() {
    final expr = _activeExpr;
    if (expr.isEmpty) return;
    final target = _targetCtrl.text.trim().isNotEmpty
        ? _targetCtrl.text.trim()
        : _selRawValue.trim();
    if (target.isEmpty) {
      _snack('请先在上方填写要替换的目标值，或选择带值的字段');
      return;
    }
    final res = smartReplaceDynamicBody(
      bodyText: widget.getBodyText(),
      targetValue: target,
      expr: expr,
      useList: _useList,
    );
    if (res.count <= 0) {
      _snack('正文中未找到匹配值「$target」，可使用「追加到正文」或复制后手动粘贴');
      return;
    }
    widget.onApplyBody(res.text, '已智能替换正文中的 ${res.count} 处内容');
    _runInspect();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final res = _result;

    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: 0.9,
      minChildSize: 0.5,
      maxChildSize: 0.96,
      builder: (ctx, scrollCtrl) {
        return Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 8, 8),
              child: Row(
                children: [
                  Icon(Icons.auto_fix_high_rounded, size: 20, color: accent),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          widget.isRequest ? '动态请求 · 变量助手' : '动态响应 · 变量助手',
                          style: const TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        Text(
                          '同源解析请求样本、反查变量路径并实时试算模板',
                          style: TextStyle(
                            fontSize: 11.5,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: '关闭',
                    icon: const Icon(Icons.close_rounded),
                    onPressed: () => Navigator.pop(context),
                  ),
                ],
              ),
            ),
            const Divider(height: 1),
            Expanded(
              child: ListView(
                controller: scrollCtrl,
                padding: EdgeInsets.fromLTRB(
                  14,
                  10,
                  14,
                  MediaQuery.of(context).viewInsets.bottom + 24,
                ),
                children: [
                  // 1. 样本来源切换
                  Row(
                    children: [
                      ChoiceChip(
                        label: const Text('最近抓包', style: TextStyle(fontSize: 12)),
                        selected: !_useRawSample,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) {
                          setState(() => _useRawSample = false);
                          if (_selectedFlowId.isNotEmpty) _runInspect();
                        },
                      ),
                      const SizedBox(width: 8),
                      ChoiceChip(
                        label: const Text('粘贴请求样本', style: TextStyle(fontSize: 12)),
                        selected: _useRawSample,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) {
                          setState(() => _useRawSample = true);
                          if (_rawSampleCtrl.text.trim().isNotEmpty) {
                            _runInspect();
                          }
                        },
                      ),
                      const Spacer(),
                      if (_inspecting)
                        const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                    ],
                  ),
                  const SizedBox(height: 8),

                  if (!_useRawSample) ...[
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: _recentSearchCtrl,
                            decoration: const InputDecoration(
                              hintText: '筛选最近抓包 URL / 方法…',
                              prefixIcon: Icon(Icons.search_rounded, size: 18),
                              isDense: true,
                              border: OutlineInputBorder(),
                            ),
                            onChanged: (_) => _loadRecent(),
                          ),
                        ),
                        const SizedBox(width: 6),
                        IconButton(
                          tooltip: '刷新抓包列表',
                          onPressed: _loadingRecent ? null : _loadRecent,
                          icon: const Icon(Icons.refresh_rounded, size: 20),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    if (_loadingRecent)
                      const Padding(
                        padding: EdgeInsets.symmetric(vertical: 14),
                        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
                      )
                    else if (_recentFlows.isEmpty)
                      Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainerHighest
                              .withValues(alpha: 0.4),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Text(
                          '暂无最近抓包记录，可先发起一次请求或切换到「粘贴请求样本」。',
                          style: TextStyle(
                            fontSize: 12,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      SizedBox(
                        height: 112,
                        child: ListView.builder(
                          itemCount: _recentFlows.length,
                          itemBuilder: (_, i) {
                            final f = _recentFlows[i];
                            final sel = f.id == _selectedFlowId;
                            return InkWell(
                              borderRadius: BorderRadius.circular(8),
                              onTap: () {
                                setState(() => _selectedFlowId = f.id);
                                _runInspect();
                              },
                              child: Container(
                                padding: const EdgeInsets.symmetric(
                                    horizontal: 10, vertical: 6),
                                margin: const EdgeInsets.only(bottom: 4),
                                decoration: BoxDecoration(
                                  color: sel
                                      ? accent.withValues(alpha: 0.14)
                                      : theme.colorScheme.surfaceContainerHighest
                                          .withValues(alpha: 0.3),
                                  borderRadius: BorderRadius.circular(8),
                                  border: Border.all(
                                    color: sel
                                        ? accent
                                        : theme.colorScheme.outlineVariant
                                            .withValues(alpha: 0.5),
                                  ),
                                ),
                                child: Row(
                                  children: [
                                    Text(
                                      f.method,
                                      style: TextStyle(
                                        fontSize: 11,
                                        fontWeight: FontWeight.w700,
                                        color: accent,
                                      ),
                                    ),
                                    const SizedBox(width: 6),
                                    if (f.matched)
                                      Container(
                                        padding: const EdgeInsets.symmetric(
                                            horizontal: 5, vertical: 1),
                                        margin: const EdgeInsets.only(right: 6),
                                        decoration: BoxDecoration(
                                          color: const Color(0xFF16A34A)
                                              .withValues(alpha: 0.16),
                                          borderRadius: BorderRadius.circular(4),
                                        ),
                                        child: const Text(
                                          '命中规则',
                                          style: TextStyle(
                                            fontSize: 10,
                                            fontWeight: FontWeight.w700,
                                            color: Color(0xFF16A34A),
                                          ),
                                        ),
                                      ),
                                    Expanded(
                                      child: Text(
                                        f.url.isNotEmpty ? f.url : f.path,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: const TextStyle(
                                          fontSize: 11.5,
                                          fontFamily: 'monospace',
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            );
                          },
                        ),
                      ),
                  ] else ...[
                    TextField(
                      controller: _rawSampleCtrl,
                      minLines: 3,
                      maxLines: 6,
                      style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                      decoration: const InputDecoration(
                        labelText: '粘贴原始请求（HTTP 报文 / JSON / Form / Query / Header）',
                        hintText: '{"brand":"yt","waybill_no":"YT7624776398813"}',
                        border: OutlineInputBorder(),
                      ),
                      onChanged: (_) => _scheduleInspect(),
                    ),
                    const SizedBox(height: 6),
                    SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        children: _scopes.map((sc) {
                          return Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ChoiceChip(
                              label: Text(sc.$2, style: const TextStyle(fontSize: 11.5)),
                              selected: _scope == sc.$1,
                              visualDensity: VisualDensity.compact,
                              onSelected: (_) {
                                setState(() => _scope = sc.$1);
                                _runInspect();
                              },
                            ),
                          );
                        }).toList(),
                      ),
                    ),
                  ],

                  const SizedBox(height: 10),
                  // 2. 目标值反查
                  TextField(
                    controller: _targetCtrl,
                    decoration: InputDecoration(
                      labelText: '按目标值 / 字段名反查变量',
                      hintText: '输入请求中的单号、ID 或字段名…',
                      prefixIcon: const Icon(Icons.manage_search_rounded, size: 19),
                      suffixIcon: _targetCtrl.text.isNotEmpty
                          ? IconButton(
                              icon: const Icon(Icons.clear_rounded, size: 18),
                              onPressed: () {
                                _targetCtrl.clear();
                                _runInspect();
                              },
                            )
                          : null,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                    onChanged: (_) => _scheduleInspect(),
                  ),

                  if (res != null && !res.ok && res.error.isNotEmpty) ...[
                    const SizedBox(height: 8),
                    Text(
                      res.error,
                      style: const TextStyle(fontSize: 12, color: Color(0xFFDC2626)),
                    ),
                  ],

                  // 3. 选中变量操作卡
                  if (_selExpr.isNotEmpty) ...[
                    const SizedBox(height: 10),
                    Card(
                      margin: EdgeInsets.zero,
                      child: Padding(
                        padding: const EdgeInsets.all(12),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Expanded(
                                  child: SelectableText(
                                    _activeExpr,
                                    style: TextStyle(
                                      fontSize: 13,
                                      fontWeight: FontWeight.w700,
                                      fontFamily: 'monospace',
                                      color: accent,
                                    ),
                                  ),
                                ),
                                if (_selListExpr.isNotEmpty)
                                  FilterChip(
                                    label: const Text('输出数组 | list',
                                        style: TextStyle(fontSize: 11)),
                                    visualDensity: VisualDensity.compact,
                                    selected: _useList,
                                    onSelected: (v) {
                                      setState(() => _useList = v);
                                      _runInspect();
                                    },
                                  ),
                              ],
                            ),
                            const SizedBox(height: 4),
                            Text(
                              '实时取值：${_useList ? _selRenderedList : _selRendered}',
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                fontSize: 11.5,
                                fontFamily: 'monospace',
                              ),
                            ),
                            const SizedBox(height: 8),
                            Wrap(
                              spacing: 8,
                              runSpacing: 6,
                              children: [
                                FilledButton.icon(
                                  style: FilledButton.styleFrom(
                                    backgroundColor: accent,
                                    foregroundColor: inkOnAccent(accent),
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: _smartReplaceInBody,
                                  icon: const Icon(Icons.find_replace_rounded, size: 16),
                                  label: const Text('智能替换正文值',
                                      style: TextStyle(fontSize: 12)),
                                ),
                                FilledButton.tonalIcon(
                                  style: FilledButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: _insertToBody,
                                  icon: const Icon(Icons.add_rounded, size: 16),
                                  label: const Text('追加到正文',
                                      style: TextStyle(fontSize: 12)),
                                ),
                                OutlinedButton.icon(
                                  style: OutlinedButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: () {
                                    Clipboard.setData(ClipboardData(text: _activeExpr));
                                    _snack('已复制 $_activeExpr');
                                  },
                                  icon: const Icon(Icons.copy_rounded, size: 15),
                                  label: const Text('复制', style: TextStyle(fontSize: 12)),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ),
                    ),
                  ],

                  // 4. 完整模板实时试算结果
                  if (res != null &&
                      (res.templatePreview.isNotEmpty ||
                          res.templateError.isNotEmpty)) ...[
                    const SizedBox(height: 10),
                    Container(
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: res.templateError.isNotEmpty
                            ? const Color(0xFFDC2626).withValues(alpha: 0.08)
                            : const Color(0xFF16A34A).withValues(alpha: 0.08),
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(
                          color: res.templateError.isNotEmpty
                              ? const Color(0xFFDC2626).withValues(alpha: 0.4)
                              : const Color(0xFF16A34A).withValues(alpha: 0.4),
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Icon(
                                res.templateError.isNotEmpty
                                    ? Icons.error_outline_rounded
                                    : Icons.check_circle_outline_rounded,
                                size: 16,
                                color: res.templateError.isNotEmpty
                                    ? const Color(0xFFDC2626)
                                    : const Color(0xFF16A34A),
                              ),
                              const SizedBox(width: 6),
                              Text(
                                res.templateError.isNotEmpty
                                    ? '模板试算失败'
                                    : '模板试算通过（同源内核渲染）',
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w700,
                                  color: res.templateError.isNotEmpty
                                      ? const Color(0xFFDC2626)
                                      : const Color(0xFF16A34A),
                                ),
                              ),
                              const Spacer(),
                              TextButton(
                                style: TextButton.styleFrom(
                                  visualDensity: VisualDensity.compact,
                                ),
                                onPressed: _runInspect,
                                child: const Text('重新试算',
                                    style: TextStyle(fontSize: 11.5)),
                              ),
                            ],
                          ),
                          const SizedBox(height: 4),
                          SelectableText(
                            res.templateError.isNotEmpty
                                ? res.templateError
                                : res.templatePreview,
                            style: const TextStyle(
                              fontSize: 11.5,
                              fontFamily: 'monospace',
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],

                  // 5. 反查命中列表
                  if (res != null && res.matches.isNotEmpty) ...[
                    const SizedBox(height: 12),
                    Text(
                      '反查命中（${res.matches.length} 项，点击选中）',
                      style: const TextStyle(
                          fontSize: 12.5, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 6),
                    ...res.matches.take(15).map((m) {
                      final active = _selPath == m.path;
                      return Card(
                        margin: const EdgeInsets.only(bottom: 6),
                        color: active ? accent.withValues(alpha: 0.1) : null,
                        child: ListTile(
                          dense: true,
                          title: Text(
                            m.expr,
                            style: const TextStyle(
                              fontSize: 12,
                              fontFamily: 'monospace',
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          subtitle: Text(
                            '${_matchLabels[m.matchKind] ?? m.matchKind} · ${m.preview}',
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(fontSize: 11.5),
                          ),
                          onTap: () => _selectVar(
                            path: m.path,
                            expr: m.expr,
                            listExpr: m.listExpr,
                            rawValue: m.rawValue,
                            rendered: m.rendered,
                            renderedList: m.renderedList,
                          ),
                        ),
                      );
                    }),
                  ],

                  // 6. 解析变量树
                  if (res != null && res.groups.isNotEmpty) ...[
                    const SizedBox(height: 12),
                    Text(
                      '可用变量树（共 ${res.totalVars} 项，点击选用）',
                      style: const TextStyle(
                          fontSize: 12.5, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 6),
                    ...res.groups.map((g) => Card(
                          margin: const EdgeInsets.only(bottom: 8),
                          child: ExpansionTile(
                            initiallyExpanded:
                                g.scope == 'data' || g.scope == 'json' || res.groups.length <= 2,
                            dense: true,
                            title: Text(
                              '${g.label} (${g.nodes.length})',
                              style: const TextStyle(
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            children: g.nodes
                                .map((n) => _buildVarNode(n, 0, accent))
                                .toList(),
                          ),
                        )),
                  ],
                ],
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _buildVarNode(DynamicVarNode node, int depth, Color accent) {
    final indent = 12.0 + depth * 14.0;
    final active = _selPath == node.path;
    if (node.children.isNotEmpty) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: node.selectable
                ? () => _selectVar(
                      path: node.path,
                      expr: node.expr,
                      listExpr: node.listExpr,
                      rawValue: node.rawValue,
                      rendered: node.rendered,
                      renderedList: node.renderedList,
                    )
                : null,
            child: Container(
              width: double.infinity,
              color: active ? accent.withValues(alpha: 0.1) : null,
              padding: EdgeInsets.fromLTRB(indent, 6, 12, 6),
              child: Row(
                children: [
                  Text(
                    node.key,
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      fontFamily: 'monospace',
                    ),
                  ),
                  const SizedBox(width: 6),
                  Text(
                    node.valueType,
                    style: TextStyle(
                      fontSize: 10.5,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ),
          ...node.children.map((c) => _buildVarNode(c, depth + 1, accent)),
        ],
      );
    }

    return InkWell(
      onTap: node.selectable
          ? () => _selectVar(
                path: node.path,
                expr: node.expr,
                listExpr: node.listExpr,
                rawValue: node.rawValue,
                rendered: node.rendered,
                renderedList: node.renderedList,
              )
          : null,
      child: Container(
        width: double.infinity,
        color: active ? accent.withValues(alpha: 0.12) : null,
        padding: EdgeInsets.fromLTRB(indent, 7, 12, 7),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    node.key,
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      fontFamily: 'monospace',
                    ),
                  ),
                  Text(
                    node.preview.isNotEmpty ? node.preview : node.expr,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 11,
                      fontFamily: 'monospace',
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 6),
            Icon(
              active ? Icons.check_circle_rounded : Icons.add_circle_outline_rounded,
              size: 17,
              color: active ? accent : Theme.of(context).colorScheme.outline,
            ),
          ],
        ),
      ),
    );
  }
}
