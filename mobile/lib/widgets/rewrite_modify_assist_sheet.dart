import 'dart:async';
import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../theme/qing_theme.dart';
import '../l10n/generated/app_localizations.dart';

/// 局部修改「修改助手」底部抽屉（与桌面端同源后端 API：/api/rewrite/modify/inspect、/preview、/recent）。
/// 支持「修改请求」与「修改响应」，单体与协同模式通用。
class RewriteModifyAssistSheet extends StatefulWidget {
  final KernelApi api;
  final bool isRequest;
  final String ruleUrl;
  final String ruleMethod;
  final bool wildcard;
  final List<RewriteModifyOp> Function() getCurrentMods;
  final void Function(RewriteModifyOp op) onAddOp;

  const RewriteModifyAssistSheet({
    super.key,
    required this.api,
    required this.isRequest,
    required this.ruleUrl,
    required this.ruleMethod,
    required this.wildcard,
    required this.getCurrentMods,
    required this.onAddOp,
  });

  @override
  State<RewriteModifyAssistSheet> createState() =>
      _RewriteModifyAssistSheetState();
}

class _RewriteModifyAssistSheetState extends State<RewriteModifyAssistSheet> {
  bool _useRawSample = false;
  String _selectedFlowId = '';
  String _activeScope = 'body'; // query | header | body
  final TextEditingController _recentSearchCtrl = TextEditingController();
  final TextEditingController _rawSampleCtrl = TextEditingController();
  final TextEditingController _filterFieldCtrl = TextEditingController();

  List<RewriteRecentFlowItem> _recentFlows = const [];
  bool _loadingRecent = false;
  bool _loadingInspect = false;
  bool _loadingPreview = false;

  ModifyInspectResult? _inspect;
  ModifyPreviewResult? _preview;

  // 快速构建操作草稿
  String _draftScope = 'body';
  String _draftAction = 'jsonSet';
  String _draftKey = '';
  String _draftWildPath = '';
  bool _useWildPath = false;
  String _draftValueType = 'string';
  bool _draftCreateMissing = true;
  final TextEditingController _draftFieldCtrl = TextEditingController();
  final TextEditingController _draftKeyCtrl = TextEditingController();
  final TextEditingController _draftValCtrl = TextEditingController();
  final TextEditingController _draftPatCtrl = TextEditingController();
  final TextEditingController _draftRepCtrl = TextEditingController();
  bool _draftRegex = false;
  bool _draftCaseSensitive = false;

  Timer? _debounce;

  String get _side => widget.isRequest ? 'request' : 'response';

  @override
  void initState() {
    super.initState();
    _activeScope = widget.isRequest ? 'body' : 'body';
    _draftScope = 'body';
    _loadRecent();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _recentSearchCtrl.dispose();
    _rawSampleCtrl.dispose();
    _filterFieldCtrl.dispose();
    _draftFieldCtrl.dispose();
    _draftKeyCtrl.dispose();
    _draftValCtrl.dispose();
    _draftPatCtrl.dispose();
    _draftRepCtrl.dispose();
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
      forModify: true,
    );
    if (!mounted) return;
    setState(() {
      _recentFlows = items;
      _loadingRecent = false;
    });
    if (!_useRawSample && _selectedFlowId.isEmpty && items.isNotEmpty) {
      _selectedFlowId = items.first.id;
      await _runInspectAndPreview();
    }
  }

  void _scheduleInspect() {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 240), _runInspectAndPreview);
  }

  Future<void> _runInspectAndPreview() async {
    if (!_useRawSample && _selectedFlowId.isEmpty) return;
    if (_useRawSample && _rawSampleCtrl.text.trim().isEmpty) {
      setState(() {
        _inspect = null;
        _preview = null;
      });
      return;
    }
    setState(() => _loadingInspect = true);
    final ins = await widget.api.inspectModifySample(
      flowId: _useRawSample ? '' : _selectedFlowId,
      side: _side,
      raw: _useRawSample ? _rawSampleCtrl.text : '',
    );
    if (!mounted) return;
    setState(() {
      _inspect = ins;
      _loadingInspect = false;
    });
    await _runPreview();
  }

  Future<void> _runPreview() async {
    if (!_useRawSample && _selectedFlowId.isEmpty) return;
    if (_useRawSample && _rawSampleCtrl.text.trim().isEmpty) return;
    setState(() => _loadingPreview = true);
    final prev = await widget.api.previewModifySample(
      flowId: _useRawSample ? '' : _selectedFlowId,
      side: _side,
      raw: _useRawSample ? _rawSampleCtrl.text : '',
      mods: widget.getCurrentMods(),
    );
    if (!mounted) return;
    setState(() {
      _preview = prev;
      _loadingPreview = false;
    });
  }

  void _selectKV(String scope, ModifyKVItem kv) {
    setState(() {
      _draftScope = scope;
      _draftAction = 'set';
      _draftKey = kv.key;
      _draftWildPath = '';
      _useWildPath = false;
      _draftKeyCtrl.text = kv.key;
      _draftValCtrl.text = kv.value;
      _draftPatCtrl.text = kv.value;
      _draftRepCtrl.text = kv.value;
    });
  }

  void _selectJsonNode(ModifyJSONNode node) {
    final vt = switch (node.valueType) {
      'number' => 'number',
      'boolean' => 'boolean',
      'null' => 'null',
      'object' || 'array' => 'json',
      _ => 'string',
    };
    setState(() {
      _draftScope = 'body';
      _draftAction = 'jsonSet';
      _draftFieldCtrl.clear();
      _draftKey = node.path;
      _draftWildPath = node.wildPath;
      _useWildPath = false;
      _draftValueType = vt;
      _draftCreateMissing = true;
      _draftKeyCtrl.text = node.path;
      _draftValCtrl.text = vt == 'null' ? '' : node.rawValue;
      _draftPatCtrl.text = node.rawValue;
      _draftRepCtrl.text = node.rawValue;
    });
  }

  void _selectFormField(ModifyFormField ff) {
    setState(() {
      _draftScope = 'body';
      _draftAction = 'formSet';
      _draftFieldCtrl.clear();
      _draftKey = ff.key;
      _draftWildPath = '';
      _useWildPath = false;
      _draftKeyCtrl.text = ff.key;
      _draftValCtrl.text = ff.value;
      _draftPatCtrl.text = ff.value;
      _draftRepCtrl.text = ff.value;
    });
  }

  void _selectFormJsonNode(String formFieldName, ModifyJSONNode node) {
    final vt = switch (node.valueType) {
      'number' => 'number',
      'boolean' => 'boolean',
      'null' => 'null',
      'object' || 'array' => 'json',
      _ => 'string',
    };
    setState(() {
      _draftScope = 'body';
      _draftAction = 'formJsonSet';
      _draftFieldCtrl.text = formFieldName;
      _draftKey = node.path;
      _draftWildPath = node.wildPath;
      _useWildPath = false;
      _draftValueType = vt;
      _draftCreateMissing = true;
      _draftKeyCtrl.text = node.path;
      _draftValCtrl.text = vt == 'null' ? '' : node.rawValue;
      _draftPatCtrl.text = node.rawValue;
      _draftRepCtrl.text = node.rawValue;
    });
  }

  void _applyDraftOp() {
    final fld = _draftFieldCtrl.text.trim();
    final key = _draftKeyCtrl.text.trim();
    final val = _draftValCtrl.text;
    final pat = _draftPatCtrl.text;
    final rep = _draftRepCtrl.text;

    if ((_draftAction == 'formJsonSet' || _draftAction == 'formJsonRemove') &&
        fld.isEmpty) {
      _snack(AppLocalizations.of(context)!.rewriteModifyAssistNeedOuterForm);
      return;
    }
    if ((_draftAction == 'set' ||
            _draftAction == 'remove' ||
            _draftAction == 'jsonSet' ||
            _draftAction == 'jsonRemove' ||
            _draftAction == 'formSet' ||
            _draftAction == 'formRemove' ||
            _draftAction == 'formReplace' ||
            _draftAction == 'formJsonSet' ||
            _draftAction == 'formJsonRemove') &&
        key.isEmpty) {
      _snack(AppLocalizations.of(context)!.rewriteModifyAssistNeedFieldOrPath);
      return;
    }
    if ((_draftAction == 'replace' ||
            _draftAction == 'textReplace' ||
            _draftAction == 'formReplace') &&
        pat.isEmpty) {
      _snack(AppLocalizations.of(context)!.rewriteModifyAssistNeedSearchText);
      return;
    }

    final isJsonVal = _draftAction == 'jsonSet' || _draftAction == 'formJsonSet';
    final op = RewriteModifyOp(
      scope: _draftScope,
      action: _draftAction,
      field: (_draftAction == 'formJsonSet' || _draftAction == 'formJsonRemove')
          ? fld
          : '',
      key: key,
      value: (isJsonVal && _draftValueType == 'null') ? '' : val,
      valueType: isJsonVal ? _draftValueType : '',
      createMissing: _draftCreateMissing,
      pattern: pat,
      replace: rep,
      regex: _draftRegex,
      caseSensitive: _draftCaseSensitive,
      enabled: true,
    );
    widget.onAddOp(op);
    _snack(AppLocalizations.of(context)!.rewriteModifyAssistAddedToRule(op.summaryText));
    _runPreview();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final ins = _inspect;
    final prev = _preview;
    final kw = _filterFieldCtrl.text.trim().toLowerCase();

    final scopeTabs = widget.isRequest
        ? [('query', AppLocalizations.of(context)!.rewriteModifyAssistScopeParam), ('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqBody)]
        : [('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespBody)];

    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: 0.92,
      minChildSize: 0.55,
      maxChildSize: 0.97,
      builder: (ctx, scrollCtrl) {
        return Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 8, 8),
              child: Row(
                children: [
                  Icon(Icons.tune_rounded, size: 20, color: accent),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          widget.isRequest ? AppLocalizations.of(context)!.rewriteModifyAssistTitleReq : AppLocalizations.of(context)!.rewriteModifyAssistTitleResp,
                          style: const TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        Text(
                          AppLocalizations.of(context)!.rewriteModifyAssistSub,
                          style: TextStyle(
                            fontSize: 11.5,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.commonClose,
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
                  // 1. 样本来源
                  Row(
                    children: [
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.rewriteDynamicAssistRecentCaptures, style: const TextStyle(fontSize: 12)),
                        selected: !_useRawSample,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) {
                          setState(() => _useRawSample = false);
                          if (_selectedFlowId.isNotEmpty) {
                            _runInspectAndPreview();
                          }
                        },
                      ),
                      const SizedBox(width: 8),
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.rewriteDynamicAssistPasteSample, style: const TextStyle(fontSize: 12)),
                        selected: _useRawSample,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) {
                          setState(() => _useRawSample = true);
                          if (_rawSampleCtrl.text.trim().isNotEmpty) {
                            _runInspectAndPreview();
                          }
                        },
                      ),
                      const Spacer(),
                      if (_loadingInspect || _loadingPreview)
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
                            decoration: InputDecoration(
                              hintText: AppLocalizations.of(context)!.rewriteDynamicAssistFilterRecentHint,
                              prefixIcon: Icon(Icons.search_rounded, size: 18),
                              isDense: true,
                              border: OutlineInputBorder(),
                            ),
                            onChanged: (_) => _loadRecent(),
                          ),
                        ),
                        const SizedBox(width: 6),
                        IconButton(
                          tooltip: AppLocalizations.of(context)!.rewriteDynamicAssistRefreshFlowsTip,
                          onPressed: _loadingRecent ? null : _loadRecent,
                          icon: const Icon(Icons.refresh_rounded, size: 20),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    if (_loadingRecent)
                      const Padding(
                        padding: EdgeInsets.symmetric(vertical: 12),
                        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
                      )
                    else if (_recentFlows.isEmpty)
                      Text(
                        AppLocalizations.of(context)!.rewriteModifyAssistNoRecentFlows,
                        style: TextStyle(
                          fontSize: 12,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      )
                    else
                      SizedBox(
                        height: 108,
                        child: ListView.builder(
                          itemCount: _recentFlows.length,
                          itemBuilder: (_, i) {
                            final f = _recentFlows[i];
                            final sel = f.id == _selectedFlowId;
                            return InkWell(
                              borderRadius: BorderRadius.circular(8),
                              onTap: () {
                                setState(() => _selectedFlowId = f.id);
                                _runInspectAndPreview();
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
                                        child: Text(
                                          AppLocalizations.of(context)!.rewriteDynamicAssistMatchRule,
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
                                    if (f.statusCode > 0) ...[
                                      const SizedBox(width: 6),
                                      Text(
                                        '${f.statusCode}',
                                        style: TextStyle(
                                          fontSize: 11,
                                          color: theme
                                              .colorScheme.onSurfaceVariant,
                                        ),
                                      ),
                                    ],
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
                      decoration: InputDecoration(
                        labelText: widget.isRequest
                            ? AppLocalizations.of(context)!.rewriteModifyAssistPasteReqLabel
                            : AppLocalizations.of(context)!.rewriteModifyAssistPasteRespLabel,
                        hintText: '{"code":0,"data":{"isVip":false}}',
                        border: const OutlineInputBorder(),
                      ),
                      onChanged: (_) => _scheduleInspect(),
                    ),
                  ],

                  const SizedBox(height: 12),

                  // 2. 快速构建操作卡
                  _buildDraftCard(theme, accent),

                  // 3. 实时试算与 Diff 预览
                  if (prev != null) ...[
                    const SizedBox(height: 12),
                    _buildPreviewCard(theme, accent, prev),
                  ],

                  // 4. 分部位点选字段
                  if (ins != null && ins.ok) ...[
                    const SizedBox(height: 14),
                    Row(
                      children: [
                        ...scopeTabs.map((t) => Padding(
                              padding: const EdgeInsets.only(right: 6),
                              child: ChoiceChip(
                                label: Text(t.$2,
                                    style: const TextStyle(fontSize: 11.5)),
                                selected: _activeScope == t.$1,
                                showCheckmark: false,
                                chipAnimationStyle: kQingChipNoJumpAnimation,
                                visualDensity: VisualDensity.compact,
                                onSelected: (_) =>
                                    setState(() => _activeScope = t.$1),
                              ),
                            )),
                        const Spacer(),
                        Text(
                          AppLocalizations.of(context)!.rewriteModifyAssistTapToFill,
                          style: TextStyle(
                            fontSize: 11,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    TextField(
                      controller: _filterFieldCtrl,
                      decoration: InputDecoration(
                        hintText: AppLocalizations.of(context)!.rewriteModifyAssistFilterFieldHint,
                        prefixIcon: Icon(Icons.filter_alt_outlined, size: 18),
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      onChanged: (_) => setState(() {}),
                    ),
                    const SizedBox(height: 8),
                    if (_activeScope == 'query')
                      _buildKVList('query', ins.query, kw, accent)
                    else if (_activeScope == 'header')
                      _buildKVList('header', ins.headers, kw, accent)
                    else if (ins.bodyIsForm && ins.formFields.isNotEmpty)
                      _buildFormFieldsList(ins.formFields, kw, accent)
                    else if (ins.bodyIsJSON && ins.jsonTree.isNotEmpty)
                      Card(
                        margin: EdgeInsets.zero,
                        child: Column(
                          children: ins.jsonTree
                              .map((n) => _buildJsonNode(n, 0, kw, accent))
                              .toList(),
                        ),
                      )
                    else
                      Container(
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainerHighest
                              .withValues(alpha: 0.35),
                          borderRadius: BorderRadius.circular(8),
                        ),
                        child: SelectableText(
                          ins.body.isEmpty ? AppLocalizations.of(context)!.rewriteModifyAssistEmptyBody : ins.body,
                          style: const TextStyle(
                              fontSize: 11.5, fontFamily: 'monospace'),
                        ),
                      ),
                  ],
                ],
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _buildDraftCard(ThemeData theme, Color accent) {
    final scopeOpts = widget.isRequest
        ? [('query', AppLocalizations.of(context)!.rewriteModifyAssistScopeParam), ('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqBody)]
        : [('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespBody)];
    final actionOpts = _draftScope == 'body'
        ? (widget.isRequest
            ? [
                ('jsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActJsonSet),
                ('jsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActJsonRemove),
                ('formSet', AppLocalizations.of(context)!.rewriteModifyAssistActFormSet),
                ('formReplace', AppLocalizations.of(context)!.rewriteModifyAssistActFormReplace),
                ('formRemove', AppLocalizations.of(context)!.rewriteModifyAssistActFormRemove),
                ('formJsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActFormJsonSet),
                ('formJsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActFormJsonRemove),
                ('textReplace', AppLocalizations.of(context)!.rewriteModifyAssistActTextReplace),
              ]
            : [
                ('jsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActJsonSet),
                ('jsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActJsonRemove),
                ('textReplace', AppLocalizations.of(context)!.rewriteModifyAssistActTextReplace),
              ])
        : [
            ('set', AppLocalizations.of(context)!.rewriteModifyAssistActSet),
            ('replace', AppLocalizations.of(context)!.rewriteModifyAssistActReplace),
            ('remove', AppLocalizations.of(context)!.rewriteModifyAssistActRemove),
          ];
    final validAction = actionOpts.any((a) => a.$1 == _draftAction)
        ? _draftAction
        : actionOpts.first.$1;

    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(AppLocalizations.of(context)!.rewriteModifyAssistQuickGenHeader,
                    style:
                        TextStyle(fontSize: 13, fontWeight: FontWeight.w700)),
                const Spacer(),
                Text(
                  AppLocalizations.of(context)!.rewriteModifyAssistExistingCount(widget.getCurrentMods().length),
                  style: TextStyle(
                    fontSize: 11.5,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Row(
              children: [
                Expanded(
                  child: DropdownButtonFormField<String>(
                    initialValue: scopeOpts.any((s) => s.$1 == _draftScope)
                        ? _draftScope
                        : scopeOpts.first.$1,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblScope,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                    items: scopeOpts
                        .map((s) =>
                            DropdownMenuItem(value: s.$1, child: Text(s.$2)))
                        .toList(),
                    onChanged: (v) {
                      if (v == null) return;
                      setState(() {
                        _draftScope = v;
                        _draftAction = v == 'body' ? 'jsonSet' : 'set';
                      });
                    },
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  flex: 2,
                  child: DropdownButtonFormField<String>(
                    initialValue: validAction,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblAction,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                    items: actionOpts
                        .map((a) =>
                            DropdownMenuItem(value: a.$1, child: Text(a.$2)))
                        .toList(),
                    onChanged: (v) {
                      if (v != null) setState(() => _draftAction = v);
                    },
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),

            if (validAction == 'jsonSet' ||
                validAction == 'jsonRemove' ||
                validAction == 'formJsonSet' ||
                validAction == 'formJsonRemove') ...[
              if (validAction == 'formJsonSet' ||
                  validAction == 'formJsonRemove') ...[
                TextField(
                  controller: _draftFieldCtrl,
                  style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                  decoration: InputDecoration(
                    labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblOuterForm,
                    isDense: true,
                    border: OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 8),
              ],
              TextField(
                controller: _draftKeyCtrl,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: (validAction == 'formJsonSet' ||
                          validAction == 'formJsonRemove')
                      ? AppLocalizations.of(context)!.rewriteModifyAssistLblFormJsonPath
                      : AppLocalizations.of(context)!.rewriteModifyAssistLblJsonPath,
                  isDense: true,
                  border: const OutlineInputBorder(),
                ),
              ),
              if (_draftWildPath.isNotEmpty && _draftWildPath != _draftKey)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: FilterChip(
                    label: Text(AppLocalizations.of(context)!.rewriteModifyAssistApplyAllArray(_draftWildPath),
                        style: const TextStyle(fontSize: 11)),
                    visualDensity: VisualDensity.compact,
                    selected: _useWildPath,
                    showCheckmark: false,
                    chipAnimationStyle: kQingChipNoJumpAnimation,
                    onSelected: (v) {
                      setState(() {
                        _useWildPath = v;
                        _draftKeyCtrl.text = v ? _draftWildPath : _draftKey;
                      });
                    },
                  ),
                ),
              if (validAction == 'jsonSet' || validAction == 'formJsonSet') ...[
                const SizedBox(height: 8),
                Row(
                  children: [
                    SizedBox(
                      width: 104,
                      child: DropdownButtonFormField<String>(
                        initialValue: _draftValueType,
                        isExpanded: true,
                        decoration: InputDecoration(
                          labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblValueType,
                          isDense: true,
                          border: OutlineInputBorder(),
                        ),
                        items: [
                          DropdownMenuItem(value: 'string', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeString)),
                          DropdownMenuItem(value: 'number', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeNumber)),
                          DropdownMenuItem(value: 'boolean', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeBool)),
                          DropdownMenuItem(value: 'null', child: Text('null')),
                          DropdownMenuItem(value: 'json', child: Text('JSON')),
                        ],
                        onChanged: (v) {
                          if (v == null) return;
                          setState(() {
                            _draftValueType = v;
                            if (v == 'boolean' &&
                                _draftValCtrl.text != 'true' &&
                                _draftValCtrl.text != 'false') {
                              _draftValCtrl.text = 'true';
                            }
                          });
                        },
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _draftValueType == 'boolean'
                          ? DropdownButtonFormField<String>(
                              initialValue:
                                  _draftValCtrl.text.toLowerCase() == 'false'
                                      ? 'false'
                                      : 'true',
                              decoration: InputDecoration(
                                labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblTargetVal,
                                isDense: true,
                                border: OutlineInputBorder(),
                              ),
                              items: const [
                                DropdownMenuItem(
                                    value: 'true', child: Text('true')),
                                DropdownMenuItem(
                                    value: 'false', child: Text('false')),
                              ],
                              onChanged: (v) =>
                                  _draftValCtrl.text = v ?? 'true',
                            )
                          : TextField(
                              controller: _draftValCtrl,
                              enabled: _draftValueType != 'null',
                              style: const TextStyle(
                                  fontSize: 12, fontFamily: 'monospace'),
                              decoration: InputDecoration(
                                labelText: _draftValueType == 'null'
                                    ? AppLocalizations.of(context)!.rewriteModifyAssistLblNullFixed
                                    : AppLocalizations.of(context)!.rewriteModifyAssistLblTargetVal,
                                isDense: true,
                                border: const OutlineInputBorder(),
                              ),
                            ),
                    ),
                  ],
                ),
                CheckboxListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  value: _draftCreateMissing,
                  title: Text(AppLocalizations.of(context)!.rewriteModifyAssistCreateMissing,
                      style: TextStyle(fontSize: 12)),
                  onChanged: (v) =>
                      setState(() => _draftCreateMissing = v ?? true),
                ),
              ],
            ] else if (validAction == 'textReplace' ||
                validAction == 'replace' ||
                validAction == 'formReplace') ...[
              if (_draftScope != 'body' || validAction == 'formReplace') ...[
                TextField(
                  controller: _draftKeyCtrl,
                  style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                  decoration: InputDecoration(
                    labelText: validAction == 'formReplace'
                        ? AppLocalizations.of(context)!.rewriteModifyAssistLblFormFieldReq
                        : (_draftScope == 'query'
                            ? AppLocalizations.of(context)!.rewriteModifyAssistLblParamOpt
                            : AppLocalizations.of(context)!.rewriteModifyAssistLblHeaderReq),
                    isDense: true,
                    border: const OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 8),
              ],
              TextField(
                controller: _draftPatCtrl,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblFindRegex,
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _draftRepCtrl,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblReplaceWith,
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 4),
              Wrap(
                spacing: 8,
                children: [
                  FilterChip(
                    label: Text(AppLocalizations.of(context)!.captureListMatchRegex, style: const TextStyle(fontSize: 11.5)),
                    visualDensity: VisualDensity.compact,
                    selected: _draftRegex,
                    showCheckmark: false,
                    chipAnimationStyle: kQingChipNoJumpAnimation,
                    onSelected: (v) => setState(() => _draftRegex = v),
                  ),
                  FilterChip(
                    label:
                        Text(AppLocalizations.of(context)!.captureListCaseSensitive, style: const TextStyle(fontSize: 11.5)),
                    visualDensity: VisualDensity.compact,
                    selected: _draftCaseSensitive,
                    showCheckmark: false,
                    chipAnimationStyle: kQingChipNoJumpAnimation,
                    onSelected: (v) => setState(() => _draftCaseSensitive = v),
                  ),
                ],
              ),
            ] else ...[
              TextField(
                controller: _draftKeyCtrl,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: (validAction == 'formSet' ||
                          validAction == 'formRemove')
                      ? AppLocalizations.of(context)!.rewriteModifyAssistLblFormField
                      : (_draftScope == 'query' ? AppLocalizations.of(context)!.rewriteModifyAssistLblParamName : AppLocalizations.of(context)!.rewriteModifyAssistLblHeaderName),
                  isDense: true,
                  border: const OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _draftValCtrl,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: (validAction == 'remove' ||
                          validAction == 'formRemove')
                      ? AppLocalizations.of(context)!.rewriteModifyAssistLblRemoveCond
                      : AppLocalizations.of(context)!.rewriteModifyAssistLblSetValHint,
                  isDense: true,
                  border: const OutlineInputBorder(),
                ),
              ),
            ],

            const SizedBox(height: 8),
            Row(
              children: [
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    backgroundColor: accent,
                    foregroundColor: inkOnAccent(accent),
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: _applyDraftOp,
                  icon: const Icon(Icons.add_rounded, size: 17),
                  label: Text(AppLocalizations.of(context)!.rewriteModifyAssistAddAndPreview, style: const TextStyle(fontSize: 12)),
                ),
                const SizedBox(width: 8),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: _runPreview,
                  icon: const Icon(Icons.play_arrow_rounded, size: 17),
                  label: Text(AppLocalizations.of(context)!.rewriteModifyAssistRefreshPreview, style: const TextStyle(fontSize: 12)),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildPreviewCard(
      ThemeData theme, Color accent, ModifyPreviewResult prev) {
    final hasAnyChange =
        prev.queryChanged || prev.headerChanged || prev.bodyChanged;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  hasAnyChange
                      ? Icons.check_circle_outline_rounded
                      : Icons.info_outline_rounded,
                  size: 17,
                  color: hasAnyChange
                      ? const Color(0xFF16A34A)
                      : theme.colorScheme.onSurfaceVariant,
                ),
                const SizedBox(width: 6),
                Text(
                  hasAnyChange
                      ? AppLocalizations.of(context)!.rewriteModifyAssistPreviewHit(prev.changedCount)
                      : AppLocalizations.of(context)!.rewriteModifyAssistPreviewNoChange,
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                    color: hasAnyChange
                        ? const Color(0xFF16A34A)
                        : theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            if (prev.opHits.isNotEmpty) ...[
              const SizedBox(height: 6),
              ...prev.opHits.map((h) => Padding(
                    padding: const EdgeInsets.only(bottom: 3),
                    child: Row(
                      children: [
                        Icon(
                          h.error.isNotEmpty
                              ? Icons.error_outline_rounded
                              : (h.changed
                                  ? Icons.check_rounded
                                  : Icons.remove_rounded),
                          size: 14,
                          color: h.error.isNotEmpty
                              ? const Color(0xFFDC2626)
                              : (h.changed
                                  ? const Color(0xFF16A34A)
                                  : theme.colorScheme.outline),
                        ),
                        const SizedBox(width: 5),
                        Expanded(
                          child: Text(
                            h.error.isNotEmpty
                                ? AppLocalizations.of(context)!.rewriteModifyAssistPreviewErrItem(h.summary, h.error)
                                : h.summary,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 11.5,
                              color: h.error.isNotEmpty
                                  ? const Color(0xFFDC2626)
                                  : null,
                            ),
                          ),
                        ),
                      ],
                    ),
                  )),
            ],
            if (prev.queryChanged) ...[
              const Divider(height: 14),
              Text(AppLocalizations.of(context)!.rewriteModifyAssistQueryChanges,
                  style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700)),
              SelectableText('- ${prev.beforeQuery}',
                  style: const TextStyle(
                      fontSize: 11,
                      fontFamily: 'monospace',
                      color: Color(0xFFDC2626))),
              SelectableText('+ ${prev.afterQuery}',
                  style: const TextStyle(
                      fontSize: 11,
                      fontFamily: 'monospace',
                      color: Color(0xFF16A34A))),
            ],
            if (prev.headerChanged) ...[
              const Divider(height: 14),
              Text(AppLocalizations.of(context)!.rewriteModifyAssistAfterHeaders,
                  style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700)),
              SelectableText(
                prev.afterHeaders.map((e) => '${e.key}: ${e.value}').join('\n'),
                style: const TextStyle(fontSize: 11, fontFamily: 'monospace'),
              ),
            ],
            if (prev.bodyChanged) ...[
              const Divider(height: 14),
              Text(
                prev.afterBodyIsForm && prev.afterFormFields.isNotEmpty
                    ? AppLocalizations.of(context)!.rewriteModifyAssistAfterFormFields(prev.afterFormFields.length)
                    : AppLocalizations.of(context)!.rewriteModifyAssistAfterBody,
                style: const TextStyle(
                  fontSize: 11.5,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const SizedBox(height: 4),
              if (prev.afterBodyIsForm && prev.afterFormFields.isNotEmpty)
                Container(
                  width: double.infinity,
                  constraints: const BoxConstraints(maxHeight: 180),
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: const Color(0xFF16A34A).withValues(alpha: 0.08),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: SingleChildScrollView(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: prev.afterFormFields.map((af) {
                        final before = prev.beforeFormFields
                            .where((bf) => bf.key == af.key)
                            .firstOrNull;
                        final changed = before == null || before.value != af.value;
                        return Padding(
                          padding: const EdgeInsets.only(bottom: 4),
                          child: Text(
                            '${changed ? "* " : "  "}${af.key} = ${af.value}',
                            style: TextStyle(
                              fontSize: 11.5,
                              fontFamily: 'monospace',
                              fontWeight:
                                  changed ? FontWeight.w700 : FontWeight.w400,
                              color: changed ? const Color(0xFF16A34A) : null,
                            ),
                          ),
                        );
                      }).toList(),
                    ),
                  ),
                )
              else
                Container(
                  width: double.infinity,
                  constraints: const BoxConstraints(maxHeight: 160),
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: const Color(0xFF16A34A).withValues(alpha: 0.08),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: SingleChildScrollView(
                    child: SelectableText(
                      prev.afterBody,
                      style: const TextStyle(
                          fontSize: 11.5, fontFamily: 'monospace'),
                    ),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildKVList(
      String scope, List<ModifyKVItem> items, String kw, Color accent) {
    final filtered = kw.isEmpty
        ? items
        : items
            .where((e) =>
                e.key.toLowerCase().contains(kw) ||
                e.value.toLowerCase().contains(kw))
            .toList();
    if (filtered.isEmpty) {
      return Text(
        AppLocalizations.of(context)!.rewriteModifyAssistEmptyScopeItems(scope == 'query' ? AppLocalizations.of(context)!.rewriteScopeQuery : AppLocalizations.of(context)!.rewriteScopeHeader),
        style: TextStyle(
          fontSize: 12,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        ),
      );
    }
    return Card(
      margin: EdgeInsets.zero,
      child: Column(
        children: filtered
            .map((kv) => ListTile(
                  dense: true,
                  title: Text(kv.key,
                      style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                          fontWeight: FontWeight.w700)),
                  subtitle: Text(kv.value,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style:
                          const TextStyle(fontSize: 11.5, fontFamily: 'monospace')),
                  trailing: Icon(Icons.add_circle_outline_rounded,
                      size: 18, color: accent),
                  onTap: () => _selectKV(scope, kv),
                ))
            .toList(),
      ),
    );
  }

  bool _nodeMatchesKw(ModifyJSONNode n, String kw) {
    if (kw.isEmpty) return true;
    if (n.key.toLowerCase().contains(kw) ||
        n.path.toLowerCase().contains(kw) ||
        n.rawValue.toLowerCase().contains(kw)) {
      return true;
    }
    return n.children.any((c) => _nodeMatchesKw(c, kw));
  }

  Widget _buildFormFieldsList(
      List<ModifyFormField> fields, String kw, Color accent) {
    final filtered = kw.isEmpty
        ? fields
        : fields
            .where((f) =>
                f.key.toLowerCase().contains(kw) ||
                f.value.toLowerCase().contains(kw) ||
                f.jsonTree.any((n) => _nodeMatchesKw(n, kw)))
            .toList();
    if (filtered.isEmpty) {
      return Text(
        AppLocalizations.of(context)!.rewriteModifyAssistEmptyFormFields,
        style: TextStyle(
          fontSize: 12,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        ),
      );
    }
    return Card(
      margin: EdgeInsets.zero,
      child: Column(
        children: filtered.map((ff) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              ListTile(
                dense: true,
                title: Row(
                  children: [
                    Flexible(
                      child: Text(
                        ff.key,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    if (ff.isJSON) ...[
                      const SizedBox(width: 6),
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 5, vertical: 1),
                        decoration: BoxDecoration(
                          color: const Color(0xFF0EA5E9).withValues(alpha: 0.14),
                          borderRadius: BorderRadius.circular(4),
                        ),
                        child: Text(
                          AppLocalizations.of(context)!.flowDetailEmbeddedJson,
                          style: TextStyle(
                            fontSize: 10,
                            fontWeight: FontWeight.w700,
                            color: Color(0xFF0EA5E9),
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
                subtitle: Text(
                  ff.value,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style:
                      const TextStyle(fontSize: 11.5, fontFamily: 'monospace'),
                ),
                trailing: Icon(Icons.add_circle_outline_rounded,
                    size: 18, color: accent),
                onTap: () => _selectFormField(ff),
              ),
              if (ff.isJSON && ff.jsonTree.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(left: 10, bottom: 6),
                  child: Column(
                    children: ff.jsonTree
                        .map((n) => _buildJsonNode(
                              n,
                              0,
                              kw,
                              accent,
                              formFieldName: ff.key,
                            ))
                        .toList(),
                  ),
                ),
              const Divider(height: 1),
            ],
          );
        }).toList(),
      ),
    );
  }

  Widget _buildJsonNode(
    ModifyJSONNode node,
    int depth,
    String kw,
    Color accent, {
    String? formFieldName,
  }) {
    if (!_nodeMatchesKw(node, kw)) return const SizedBox.shrink();
    final indent = 12.0 + depth * 14.0;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        InkWell(
          onTap: () {
            if (formFieldName != null && formFieldName.isNotEmpty) {
              _selectFormJsonNode(formFieldName, node);
            } else {
              _selectJsonNode(node);
            }
          },
          child: Padding(
            padding: EdgeInsets.fromLTRB(indent, 7, 12, 7),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${node.key}  (${node.valueType})',
                        style: const TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      Text(
                        node.preview.isNotEmpty ? node.preview : node.path,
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
                Icon(Icons.touch_app_outlined, size: 17, color: accent),
              ],
            ),
          ),
        ),
        ...node.children.map((c) => _buildJsonNode(
              c,
              depth + 1,
              kw,
              accent,
              formFieldName: formFieldName,
            )),
      ],
    );
  }
}
