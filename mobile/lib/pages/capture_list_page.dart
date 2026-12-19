import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'app_filter_page.dart';
import 'auto_highlight_page.dart';
import 'breakpoint_page.dart';
import 'composer_page.dart';
import 'flow_detail_page.dart';
import 'flow_diff_page.dart';
import 'gateway_page.dart';
import 'history_page.dart';
import 'rewrite_page.dart';
import 'throttle_page.dart';

class CaptureListPage extends StatefulWidget {
  final CaptureController ctrl;
  final VoidCallback onOpenCollabTab;
  final VoidCallback onOpenCertTab;

  const CaptureListPage({
    super.key,
    required this.ctrl,
    required this.onOpenCollabTab,
    required this.onOpenCertTab,
  });

  @override
  State<CaptureListPage> createState() => _CaptureListPageState();
}

class _CaptureListPageState extends State<CaptureListPage> {
  final TextEditingController _searchCtrl = TextEditingController();
  final FocusNode _searchFocus = FocusNode();

  bool _selectMode = false;
  final Set<String> _selectedIds = <String>{};

  static const _searchFields = <(String, String)>[
    ('all', '全部字段'),
    ('url', 'URL / 路径'),
    ('reqHeader', '请求头'),
    ('reqBody', '请求体'),
    ('respHeader', '响应头'),
    ('respBody', '响应体'),
    ('remark', '备注'),
  ];

  static const _searchOps = <(String, String)>[
    ('contains', '包含'),
    ('regex', '正则 .*'),
    ('wildcard', '通配 * ?'),
  ];

  static const _httpMethods = [
    '',
    'GET',
    'POST',
    'PUT',
    'DELETE',
    'PATCH',
    'OPTIONS',
    'HEAD',
  ];

  CaptureController get ctrl => widget.ctrl;

  @override
  void dispose() {
    _searchFocus.dispose();
    _searchCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _pushSecondary(Widget page) async {
    // 跳转二级页前立即清除搜索框焦点，返回一级页时绝不自动重聚焦弹起输入法
    _searchFocus.unfocus();
    FocusManager.instance.primaryFocus?.unfocus();
    await Navigator.of(context).push(qingPageRoute(page));
  }

  void _enterSelectMode([String? initialId]) {
    _searchFocus.unfocus();
    setState(() {
      _selectMode = true;
      _selectedIds.clear();
      if (initialId != null && initialId.isNotEmpty) {
        _selectedIds.add(initialId);
      }
    });
  }

  void _exitSelectMode() {
    setState(() {
      _selectMode = false;
      _selectedIds.clear();
    });
  }

  Future<void> _editRemarkDialog(List<String> ids, String currentRemark) async {
    final editCtrl = TextEditingController(text: currentRemark);
    final result = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(ids.length > 1 ? '批量编辑备注 (${ids.length} 条)' : '编辑会话备注'),
        content: TextField(
          controller: editCtrl,
          autofocus: true,
          minLines: 2,
          maxLines: 4,
          decoration: const InputDecoration(
            hintText: '输入备注内容，留空可清除备注',
            border: OutlineInputBorder(),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          if (currentRemark.isNotEmpty)
            TextButton(
              onPressed: () => Navigator.pop(ctx, ''),
              child: const Text('清除'),
            ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, editCtrl.text.trim()),
            child: const Text('保存'),
          ),
        ],
      ),
    );
    editCtrl.dispose();
    if (result == null || !mounted) return;
    final err = await ctrl.setFlowsRemark(ids, result);
    if (!mounted) return;
    _snack(err ?? (result.isEmpty ? '已清除备注' : '已保存备注'));
  }

  Future<void> _batchHighlightDialog(List<String> ids) async {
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
                title: '批量设置高亮',
                subtitle: '将应用于已选中的 ${ids.length} 条会话',
              ),
              const SizedBox(height: 14),
              QingHighlightPicker(
                current: '',
                onPick: (val) => Navigator.pop(ctx, val),
              ),
              const SizedBox(height: 12),
              Align(
                alignment: Alignment.centerRight,
                child: TextButton(
                  onPressed: () => Navigator.pop(ctx, ''),
                  child: const Text('清除所选高亮'),
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (picked == null || !mounted) return;
    final ok = await ctrl.setFlowsHighlight(ids, picked);
    if (!mounted) return;
    _snack(ok
        ? (picked.isEmpty ? '已清除高亮' : '已标记为${flowHighlightLabel(picked)}')
        : '设置高亮失败');
  }

  Future<void> _exportFlowsHar(List<String> ids, String filePrefix) async {
    final har = await ctrl.api.exportHarJson(ids: ids);
    if (!mounted) return;
    if (har == null || har.isEmpty) {
      _snack('导出 HAR 失败');
      return;
    }
    final ts = DateTime.now().millisecondsSinceEpoch;
    final res = await NativeBridge.exportAndShareFile(
      fileName: '${filePrefix}_$ts.har',
      content: har,
      share: true,
    );
    if (!mounted) return;
    _snack(
      res['ok'] == true ? '已导出 ${ids.length} 条会话 HAR 并拉起分享' : '导出失败：${res['error']}',
    );
  }

  Future<void> _exportFlowsArchive(List<String> ids, String filePrefix) async {
    final data = await ctrl.api.exportFlowArchive(ids: ids);
    if (!mounted) return;
    if (data == null || data.isEmpty) {
      _snack('导出 .flow 归档失败');
      return;
    }
    final ts = DateTime.now().millisecondsSinceEpoch;
    final res = await NativeBridge.exportAndShareFile(
      fileName: '${filePrefix}_$ts.flow',
      content: data,
      share: true,
    );
    if (!mounted) return;
    _snack(
      res['ok'] == true ? '已导出 ${ids.length} 条 .flow 归档并拉起分享' : '导出失败：${res['error']}',
    );
  }

  Future<void> _showExportFormatPicker(List<String> ids, String prefix) async {
    await showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.share_rounded),
              title: Text('导出 HAR 1.2（${ids.length} 条）'),
              subtitle: const Text('通用标准格式'),
              onTap: () {
                Navigator.pop(ctx);
                _exportFlowsHar(ids, prefix);
              },
            ),
            ListTile(
              leading: const Icon(Icons.inventory_2_outlined),
              title: Text('导出 .flow 归档（${ids.length} 条）'),
              subtitle: const Text('保留高亮、备注、WS/SSE 元数据'),
              onTap: () {
                Navigator.pop(ctx);
                _exportFlowsArchive(ids, prefix);
              },
            ),
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
  }

  Future<void> _openComboFilterSheet() async {
    _searchFocus.unfocus();
    await ctrl.loadSavedFilters();
    if (!mounted) return;
    final protos = Set<String>.from(ctrl.filterProtocols);
    final cts = Set<String>.from(ctrl.filterContentTypes);
    final sts = Set<String>.from(ctrl.filterStatusGroups);
    var sort = ctrl.sortMode;
    final saveNameCtrl = TextEditingController();

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) {
          final accent = Theme.of(ctx).colorScheme.primary;
          Widget chipRow(
            String title,
            List<(String, String)> opts,
            Set<String> bag,
          ) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: opts.map((o) {
                    final sel = bag.contains(o.$1);
                    return FilterChip(
                      label: Text(
                        o.$2,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: sel ? inkOnAccent(accent) : null,
                          fontWeight: sel ? FontWeight.w700 : FontWeight.w500,
                        ),
                      ),
                      selected: sel,
                      selectedColor: accent,
                      showCheckmark: false,
                      visualDensity: VisualDensity.compact,
                      onSelected: (v) => setSheetState(() {
                        if (v) {
                          bag.add(o.$1);
                        } else {
                          bag.remove(o.$1);
                        }
                      }),
                    );
                  }).toList(),
                ),
                const SizedBox(height: 12),
              ],
            );
          }

          return DraggableScrollableSheet(
            expand: false,
            initialChildSize: 0.78,
            minChildSize: 0.45,
            maxChildSize: 0.94,
            builder: (ctx, sc) => Padding(
              padding: EdgeInsets.fromLTRB(
                16,
                0,
                16,
                MediaQuery.of(ctx).viewInsets.bottom + 16,
              ),
              child: ListView(
                controller: sc,
                children: [
                  QingSheetHeader(
                    title: '组合筛选与排序',
                    subtitle: '支持多维组合过滤与同步桌面端保存筛选',
                    trailing: TextButton(
                      onPressed: () {
                        setSheetState(() {
                          protos.clear();
                          cts.clear();
                          sts.clear();
                          sort = 'time_desc';
                        });
                      },
                      child: const Text('重置'),
                    ),
                  ),
                  const SizedBox(height: 10),
                  chipRow('协议（多选）', const [
                    ('https', 'HTTPS'),
                    ('http', 'HTTP'),
                    ('ws', 'WS'),
                    ('sse', 'SSE'),
                    ('dns', 'DNS'),
                    ('tcp', 'TCP'),
                  ], protos),
                  chipRow('内容类型（多选）', const [
                    ('json', 'JSON'),
                    ('html', 'HTML'),
                    ('js', 'JS'),
                    ('css', 'CSS'),
                    ('image', '图片'),
                    ('form', '表单'),
                    ('xml', 'XML'),
                    ('binary', '二进制/Proto'),
                  ], cts),
                  chipRow('状态码段（多选）', const [
                    ('1xx', '1xx'),
                    ('2xx', '2xx'),
                    ('3xx', '3xx'),
                    ('4xx', '4xx'),
                    ('5xx', '5xx'),
                    ('err', '异常/错误'),
                  ], sts),
                  const Text('排序方式', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: const [
                      ('time_desc', '时间倒序'),
                      ('time_asc', '时间正序'),
                      ('duration_desc', '耗时降序'),
                      ('size_desc', '大小降序'),
                      ('status_desc', '状态码降序'),
                    ].map((e) {
                      final sel = sort == e.$1;
                      return ChoiceChip(
                        label: Text(
                          e.$2,
                          style: TextStyle(
                            fontSize: 11.5,
                            color: sel ? inkOnAccent(accent) : null,
                            fontWeight: sel ? FontWeight.w700 : FontWeight.w500,
                          ),
                        ),
                        selected: sel,
                        selectedColor: accent,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setSheetState(() => sort = e.$1),
                      );
                    }).toList(),
                  ),
                  const SizedBox(height: 14),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: accent,
                        foregroundColor: inkOnAccent(accent),
                      ),
                      onPressed: () {
                        ctrl.setComboFilters(
                          protocols: protos,
                          contentTypes: cts,
                          statusGroups: sts,
                          nextSortMode: sort,
                        );
                        Navigator.pop(ctx);
                      },
                      child: const Text('应用筛选与排序', style: TextStyle(fontWeight: FontWeight.w700)),
                    ),
                  ),
                  const Divider(height: 24),
                  const Text('已保存筛选条件（/api/listui）', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      Expanded(
                        child: TextField(
                          controller: saveNameCtrl,
                          style: const TextStyle(fontSize: 12.5),
                          decoration: const InputDecoration(
                            hintText: '输入名称保存当前搜索词/表达式',
                            isDense: true,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      FilledButton.tonal(
                        onPressed: () async {
                          final name = saveNameCtrl.text.trim();
                          final expr = _searchCtrl.text.trim();
                          if (name.isEmpty || expr.isEmpty) {
                            _snack('请先填写名称和顶部搜索关键词');
                            return;
                          }
                          final ok = await ctrl.saveCurrentFilterPreset(name, expr);
                          if (!ctx.mounted) return;
                          if (ok) {
                            saveNameCtrl.clear();
                            setSheetState(() {});
                          }
                        },
                        child: const Text('保存'),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  if (ctrl.savedFilters.isEmpty)
                    Text(
                      '暂无已保存条件',
                      style: TextStyle(
                        fontSize: 12,
                        color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                      ),
                    )
                  else
                    Wrap(
                      spacing: 6,
                      runSpacing: 6,
                      children: ctrl.savedFilters.map((sf) {
                        return InputChip(
                          label: Text(sf.name, style: const TextStyle(fontSize: 11.5)),
                          onPressed: () {
                            _searchCtrl.text = sf.expression;
                            ctrl.setSearchQuery(sf.expression);
                            Navigator.pop(ctx);
                          },
                          onDeleted: () async {
                            await ctrl.removeSavedFilterPreset(sf.name);
                            if (ctx.mounted) setSheetState(() {});
                          },
                        );
                      }).toList(),
                    ),
                ],
              ),
            ),
          );
        },
      ),
    );
    saveNameCtrl.dispose();
  }

  Future<void> _saveSelectedToHistory(List<String> ids) async {
    final res = await ctrl.api.saveHistorySnapshot(ids);
    if (!mounted) return;
    if (res['ok'] == true) {
      _snack('已归档 ${res['added'] ?? ids.length} 条会话到历史记录');
      _exitSelectMode();
    } else {
      _snack('归档失败：${res['error'] ?? '未知错误'}');
    }
  }

  Future<void> _deleteSelectedFlows(List<String> ids) async {
    final confirmed = await showDangerConfirmDialog(
      context,
      title: ids.length > 1 ? '批量删除会话' : '删除此条会话',
      message: ids.length > 1
          ? '确定删除已选中的 ${ids.length} 条抓包会话吗？此操作无法撤销。'
          : '确定删除该条抓包会话吗？此操作无法撤销。',
    );
    if (!confirmed || !mounted) return;
    final n = await ctrl.deleteFlowsByIds(ids);
    if (!mounted) return;
    setState(() {
      _selectedIds.removeAll(ids);
      if (_selectedIds.isEmpty) _selectMode = false;
    });
    _snack(n > 0 ? '已删除 $n 条会话' : '删除失败');
  }

  Future<void> _openAdvancedSearchSheet() async {
    _searchFocus.unfocus();
    var field = ctrl.searchField;
    var op = ctrl.searchOp;
    var cs = ctrl.searchCaseSensitive;
    var negate = ctrl.searchNegate;
    final kwCtrl = TextEditingController(text: _searchCtrl.text);

    final action = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) {
        return StatefulBuilder(
          builder: (ctx, setSheetState) {
            final accent = Theme.of(ctx).colorScheme.primary;
            return SafeArea(
              child: Padding(
                padding: EdgeInsets.fromLTRB(
                  16,
                  0,
                  16,
                  MediaQuery.of(ctx).viewInsets.bottom + 18,
                ),
                child: SingleChildScrollView(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      QingSheetHeader(
                        title: '内核全文搜索',
                        subtitle: '支持深度检索请求/响应头与正文、正则与排除匹配',
                        trailing: TextButton(
                          onPressed: () => Navigator.pop(ctx, 'reset'),
                          child: const Text('重置'),
                        ),
                      ),
                      const SizedBox(height: 12),
                      TextField(
                        controller: kwCtrl,
                        autofocus: kwCtrl.text.isEmpty,
                        style: const TextStyle(fontSize: 13.5),
                        decoration: const InputDecoration(
                          labelText: '搜索关键词 / 正则 / 通配符',
                          hintText: '例如 token、userId、^https://api\\.',
                          isDense: true,
                        ),
                      ),
                      const SizedBox(height: 12),
                      const Text(
                        '搜索范围',
                        style: TextStyle(
                          fontSize: 12.5,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: _searchFields.map((entry) {
                          final sel = field == entry.$1;
                          return ChoiceChip(
                            label: Text(
                              entry.$2,
                              style: TextStyle(
                                fontSize: 12,
                                color: sel ? inkOnAccent(accent) : null,
                                fontWeight:
                                    sel ? FontWeight.w700 : FontWeight.w500,
                              ),
                            ),
                            selected: sel,
                            selectedColor: accent,
                            showCheckmark: false,
                            visualDensity: VisualDensity.compact,
                            onSelected: (_) =>
                                setSheetState(() => field = entry.$1),
                          );
                        }).toList(),
                      ),
                      const SizedBox(height: 12),
                      const Text(
                        '匹配方式',
                        style: TextStyle(
                          fontSize: 12.5,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: [
                          ..._searchOps.map((entry) {
                            final sel = op == entry.$1;
                            return ChoiceChip(
                              label: Text(
                                entry.$2,
                                style: TextStyle(
                                  fontSize: 12,
                                  color: sel ? inkOnAccent(accent) : null,
                                  fontWeight:
                                      sel ? FontWeight.w700 : FontWeight.w500,
                                ),
                              ),
                              selected: sel,
                              selectedColor: accent,
                              showCheckmark: false,
                              visualDensity: VisualDensity.compact,
                              onSelected: (_) =>
                                  setSheetState(() => op = entry.$1),
                            );
                          }),
                          FilterChip(
                            label: Text(
                              '区分大小写 Aa',
                              style: TextStyle(
                                fontSize: 12,
                                color: cs ? inkOnAccent(accent) : null,
                              ),
                            ),
                            selected: cs,
                            selectedColor: accent,
                            showCheckmark: false,
                            visualDensity: VisualDensity.compact,
                            onSelected: (v) => setSheetState(() => cs = v),
                          ),
                          FilterChip(
                            label: Text(
                              '排除匹配 !',
                              style: TextStyle(
                                fontSize: 12,
                                color: negate ? inkOnAccent(accent) : null,
                              ),
                            ),
                            selected: negate,
                            selectedColor: accent,
                            showCheckmark: false,
                            visualDensity: VisualDensity.compact,
                            onSelected: (v) => setSheetState(() => negate = v),
                          ),
                        ],
                      ),
                      const SizedBox(height: 16),
                      SizedBox(
                        width: double.infinity,
                        child: FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: accent,
                            foregroundColor: inkOnAccent(accent),
                            padding: const EdgeInsets.symmetric(vertical: 12),
                          ),
                          onPressed: () => Navigator.pop(ctx, 'apply'),
                          icon: const Icon(Icons.manage_search_rounded, size: 19),
                          label: const Text(
                            '立即全文检索',
                            style: TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            );
          },
        );
      },
    );

    final nextText = kwCtrl.text;
    kwCtrl.dispose();
    if (!mounted || action == null) return;
    if (action == 'reset') {
      _searchCtrl.clear();
      ctrl.searchQuery = '';
      ctrl.clearAdvancedSearch();
      return;
    }
    _searchCtrl.text = nextText;
    ctrl.searchQuery = nextText;
    await ctrl.runServerSearch(
      field: field,
      op: op,
      caseSensitive: cs,
      negate: negate,
    );
  }

  String _searchFieldLabel(String key) {
    for (final e in _searchFields) {
      if (e.$1 == key) return e.$2;
    }
    return key;
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final isCollab = ctrl.prefs.mode == 'collaborative';
        final capturing = ctrl.status.capturing;
        final busy = ctrl.captureBusy;

        return Scaffold(
          appBar: _selectMode && !isCollab
              ? AppBar(
                  leading: IconButton(
                    tooltip: '退出多选',
                    icon: const Icon(Icons.close_rounded),
                    onPressed: _exitSelectMode,
                  ),
                  title: Text('已选 ${_selectedIds.length} 条会话'),
                )
              : AppBar(
                  titleSpacing: 12,
                  title: InkWell(
                    borderRadius: BorderRadius.circular(20),
                    onTap: () => _showModeSheet(context),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 5,
                      ),
                      decoration: BoxDecoration(
                        color: accent.withValues(alpha: 0.16),
                        borderRadius: BorderRadius.circular(20),
                        border:
                            Border.all(color: accent.withValues(alpha: 0.45)),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          AnimatedContainer(
                            duration: const Duration(milliseconds: 220),
                            width: 8,
                            height: 8,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              color: capturing
                                  ? const Color(0xFF16A34A)
                                  : theme.colorScheme.outline,
                            ),
                          ),
                          const SizedBox(width: 7),
                          Flexible(
                            child: Text(
                              isCollab
                                  ? '协同 · ${ctrl.prefs.activeDesktopDisplayName.isEmpty ? "未配对" : ctrl.prefs.activeDesktopDisplayName}'
                                  : '单体抓包',
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 13.5,
                                fontWeight: FontWeight.w600,
                                color: theme.colorScheme.onSurface,
                              ),
                            ),
                          ),
                          const SizedBox(width: 2),
                          const Icon(Icons.keyboard_arrow_down_rounded,
                              size: 18),
                        ],
                      ),
                    ),
                  ),
                  actions: [
                    IconButton(
                      tooltip: ctrl.overlayRunning ? '关闭悬浮窗' : '打开悬浮窗',
                      onPressed: () async {
                        final res =
                            await ctrl.setOverlayEnabled(!ctrl.overlayRunning);
                        if (!context.mounted) return;
                        if (res['ok'] != true) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              content: Text(
                                (res['error'] as String?) ?? '请先授予悬浮窗权限',
                              ),
                            ),
                          );
                        }
                      },
                      icon: Icon(
                        Icons.picture_in_picture_alt_rounded,
                        size: 21,
                        color: ctrl.overlayRunning ? accent : null,
                      ),
                    ),
                    IconButton(
                      tooltip: '分应用抓包过滤',
                      onPressed: () =>
                          _pushSecondary(AppFilterPage(ctrl: ctrl)),
                      icon: Badge(
                        isLabelVisible: ctrl.prefs.filterMode != 'all' &&
                            ctrl.prefs.filterPackages.isNotEmpty,
                        label: Text('${ctrl.prefs.filterPackages.length}'),
                        child: const Icon(Icons.apps_rounded, size: 21),
                      ),
                    ),
                    if (!isCollab)
                      PopupMenuButton<String>(
                        onSelected: (act) async {
                          switch (act) {
                            case 'select':
                              _enterSelectMode();
                            case 'tree':
                              ctrl.toggleGroupByDomain();
                            case 'autohl':
                              await _pushSecondary(AutoHighlightPage(ctrl: ctrl));
                            case 'history':
                              await _pushSecondary(HistoryPage(ctrl: ctrl));
                            case 'composer':
                              await _pushSecondary(ComposerPage(ctrl: ctrl));
                            case 'pause':
                              ctrl.togglePauseUi();
                            case 'read_all':
                              final ids = ctrl.filteredFlows
                                  .where((f) => !f.read)
                                  .map((f) => f.id)
                                  .toList();
                              if (ids.isEmpty) {
                                _snack('当前列表已全部标为已阅');
                              } else {
                                await ctrl.setFlowsRead(ids, true);
                                _snack('已将 ${ids.length} 条会话标为已阅');
                              }
                            case 'clear':
                              final ok = await showDangerConfirmDialog(
                                context,
                                title: '清空当前流量列表',
                                message:
                                    '确定清空当前全部已捕获流量（共 ${ctrl.allFlows.length} 条）吗？此操作无法撤销。',
                                confirmLabel: '清空',
                              );
                              if (!ok || !context.mounted) return;
                              final cleared = await ctrl.clearFlows();
                              if (!cleared && context.mounted) {
                                ScaffoldMessenger.of(context).showSnackBar(
                                  const SnackBar(
                                    content: Text('清空列表失败，请确认本地内核已就绪'),
                                  ),
                                );
                              }
                          }
                        },
                        itemBuilder: (_) => [
                          const PopupMenuItem(
                            value: 'select',
                            child: Text('多选批量操作'),
                          ),
                          PopupMenuItem(
                            value: 'tree',
                            child: Text(ctrl.groupByDomain ? '切换为平铺列表' : '切换为域名树视图'),
                          ),
                          const PopupMenuItem(
                            value: 'autohl',
                            child: Text('自动高亮规则'),
                          ),
                          const PopupMenuItem(
                            value: 'composer',
                            child: Text('REST 请求构造器'),
                          ),
                          const PopupMenuItem(
                            value: 'history',
                            child: Text('历史记录与 HAR'),
                          ),
                          PopupMenuItem(
                            value: 'pause',
                            child: Text(ctrl.pausedUi ? '恢复列表刷新' : '暂停列表刷新'),
                          ),
                          const PopupMenuItem(
                            value: 'read_all',
                            child: Text('当前列表全部标为已阅'),
                          ),
                          const PopupMenuDivider(),
                          const PopupMenuItem(
                            value: 'clear',
                            child: Text(
                              '清空当前列表',
                              style: TextStyle(color: Color(0xFFDC2626)),
                            ),
                          ),
                        ],
                      ),
                  ],
                ),
          body: isCollab
              ? _buildCollabBody(context)
              : _buildStandaloneBody(context),
          floatingActionButton: _selectMode && !isCollab
              ? null
              : Padding(
                  padding: EdgeInsets.only(
                    bottom: MediaQuery.viewPaddingOf(context).bottom + 76,
                  ),
                  child: _CaptureToggleFab(
                    capturing: capturing,
                    busy: busy,
                    accent: accent,
                    onPressed: () async {
                      HapticFeedback.mediumImpact();
                      final err = await ctrl.toggleCapture();
                      if (err != null && context.mounted) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(err)),
                        );
                        if (err.contains('协同')) {
                          widget.onOpenCollabTab();
                        }
                      }
                    },
                  ),
                ),
        );
      },
    );
  }

  Widget _buildStandaloneBody(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    return Column(
      children: [
        ValueListenableBuilder<int>(
          valueListenable: ctrl.pendingBpNotifier,
          builder: (context, pendingBp, _) {
            if (pendingBp <= 0) return const SizedBox.shrink();
            return Material(
              color: const Color(0xFFEF4444),
              child: InkWell(
                onTap: () => _pushSecondary(
                  BreakpointPage(ctrl: ctrl, initialTab: 0),
                ),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                  child: Row(
                    children: [
                      const Icon(Icons.pause_circle_filled_rounded,
                          color: Colors.white, size: 18),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          '断点挂起中（$pendingBp 条），点击立即处理',
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 12.5,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const Icon(Icons.chevron_right_rounded,
                          color: Colors.white, size: 18),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
        if (ctrl.pausedUi)
          Material(
            color: const Color(0xFFD97706).withValues(alpha: 0.14),
            child: InkWell(
              onTap: ctrl.togglePauseUi,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 7),
                child: Row(
                  children: [
                    const Icon(Icons.pause_rounded,
                        size: 16, color: Color(0xFFD97706)),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Text(
                        ctrl.pausedBufferCount > 0
                            ? '已暂停刷新 · 已缓冲 ${ctrl.pausedBufferCount} 条${ctrl.pausedOverflow ? "（已达上限）" : ""}'
                            : '列表实时刷新已暂停（新流量仍在后台记录）',
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: Color(0xFFD97706),
                        ),
                      ),
                    ),
                    const Text(
                      '恢复',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: Color(0xFFD97706),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        // 仅搜索栏与流量列表订阅 flowsVersion，高频抓包流绝不波及 AppBar 或其他 Tab
        Expanded(
          child: ListenableBuilder(
            listenable: ctrl.flowsVersion,
            builder: (context, _) {
              final flows = ctrl.filteredFlows;
              final pkgs = ctrl.capturedPackages;
              return Column(
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
                    child: Row(
                      children: [
                        Expanded(
                          child: QingSearchField(
                            controller: _searchCtrl,
                            focusNode: _searchFocus,
                            hintText: ctrl.filterExprMode
                                ? '表达式：host:api method:POST status:>=400'
                                : '搜索 URL、域名、方法、状态码、备注或应用名…',
                            onChanged: ctrl.setSearchQuery,
                            onSubmitted: (_) {
                              if (!ctrl.filterExprMode) ctrl.runServerSearch();
                            },
                          ),
                        ),
                        const SizedBox(width: 6),
                        IconButton.filledTonal(
                          tooltip: ctrl.filterExprMode
                              ? '切换回普通搜索'
                              : '切换 Filter 表达式',
                          style: IconButton.styleFrom(
                            backgroundColor:
                                ctrl.filterExprMode ? accent : null,
                            foregroundColor: ctrl.filterExprMode
                                ? inkOnAccent(accent)
                                : null,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(11),
                            ),
                          ),
                          icon: const Icon(Icons.filter_alt_outlined, size: 19),
                          onPressed: () {
                            ctrl.setFilterExprMode(!ctrl.filterExprMode);
                            _snack(ctrl.filterExprMode
                                ? '已切至 Filter 表达式模式（支持 host:/method:/status:/path:/type:/app:/-取反）'
                                : '已切回普通关键词搜索');
                          },
                        ),
                        const SizedBox(width: 4),
                        IconButton.filledTonal(
                          tooltip: '内核全文搜索（头/体/正则）',
                          style: IconButton.styleFrom(
                            backgroundColor: (ctrl.serverSearchActive ||
                                    ctrl.hasAdvancedSearchOptions)
                                ? accent
                                : null,
                            foregroundColor: (ctrl.serverSearchActive ||
                                    ctrl.hasAdvancedSearchOptions)
                                ? inkOnAccent(accent)
                                : null,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(11),
                            ),
                          ),
                          icon: const Icon(Icons.tune_rounded, size: 19),
                          onPressed: _openAdvancedSearchSheet,
                        ),
                      ],
                    ),
                  ),
                  if (ctrl.serverSearchActive ||
                      ctrl.serverSearchBusy ||
                      ctrl.serverSearchError != null)
                    Padding(
                      padding: const EdgeInsets.fromLTRB(12, 2, 12, 4),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 5,
                        ),
                        decoration: BoxDecoration(
                          color: accent.withValues(alpha: 0.12),
                          borderRadius: BorderRadius.circular(9),
                        ),
                        child: Row(
                          children: [
                            if (ctrl.serverSearchBusy)
                              const SizedBox(
                                width: 13,
                                height: 13,
                                child: CircularProgressIndicator(
                                  strokeWidth: 1.8,
                                ),
                              )
                            else
                              Icon(
                                Icons.manage_search_rounded,
                                size: 15,
                                color: readableAccentText(
                                  accent,
                                  theme.brightness,
                                ),
                              ),
                            const SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                ctrl.serverSearchBusy
                                    ? '正在内核深度检索…'
                                    : (ctrl.serverSearchError ??
                                        '全文检索：${_searchFieldLabel(ctrl.searchField)}'
                                            '${ctrl.searchOp != "contains" ? " · ${ctrl.searchOp}" : ""}'
                                            '${ctrl.searchCaseSensitive ? " · Aa" : ""}'
                                            '${ctrl.searchNegate ? " · 排除" : ""}'
                                            ' · 命中 ${flows.length} 条'
                                            '${ctrl.serverSearchTruncated ? "（已截断）" : ""}'),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(fontSize: 11.5),
                              ),
                            ),
                            TextButton(
                              style: TextButton.styleFrom(
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 6),
                                minimumSize: Size.zero,
                                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                              ),
                              onPressed: () {
                                _searchCtrl.clear();
                                ctrl.applySearchQueryImmediately('');
                                ctrl.clearAdvancedSearch();
                              },
                              child: const Text('清除',
                                  style: TextStyle(fontSize: 11.5)),
                            ),
                          ],
                        ),
                      ),
                    ),
                  SizedBox(
                    height: 40,
                    child: ListView(
                      scrollDirection: Axis.horizontal,
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                      children: [
                        _filterChip(
                          context,
                          'all',
                          '全部 (${ctrl.allFlows.length})',
                        ),
                        _filterChip(context, 'https', 'HTTPS'),
                        _filterChip(context, 'http', 'HTTP'),
                        _filterChip(context, 'ws', 'WS'),
                        _filterChip(context, 'sse', 'SSE'),
                        _filterChip(context, 'json', 'JSON'),
                        _filterChip(context, '2xx', '2xx'),
                        _filterChip(context, '3xx', '3xx'),
                        _filterChip(context, 'err', '错误/4xx+'),
                        _filterChip(context, 'intercepted', '已拦截'),
                        _filterChip(context, 'highlighted', '高亮/备注'),
                        Padding(
                          padding: const EdgeInsets.only(right: 6),
                          child: ActionChip(
                            label: Text(
                              ctrl.activeComboFilterCount > 0
                                  ? '筛选/排序 (${ctrl.activeComboFilterCount})'
                                  : '筛选/排序',
                              style: TextStyle(
                                fontSize: 12,
                                fontWeight: ctrl.activeComboFilterCount > 0
                                    ? FontWeight.w700
                                    : FontWeight.w400,
                                color: ctrl.activeComboFilterCount > 0
                                    ? inkOnAccent(accent)
                                    : null,
                              ),
                            ),
                            backgroundColor:
                                ctrl.activeComboFilterCount > 0 ? accent : null,
                            avatar: Icon(
                              Icons.filter_list_rounded,
                              size: 16,
                              color: ctrl.activeComboFilterCount > 0
                                  ? inkOnAccent(accent)
                                  : null,
                            ),
                            visualDensity: VisualDensity.compact,
                            onPressed: _openComboFilterSheet,
                          ),
                        ),
                        Padding(
                          padding: const EdgeInsets.only(right: 6),
                          child: ActionChip(
                            label: Text(
                              ctrl.methodFilter.isEmpty
                                  ? '方法'
                                  : ctrl.methodFilter,
                              style: TextStyle(
                                fontSize: 12,
                                fontWeight: ctrl.methodFilter.isNotEmpty
                                    ? FontWeight.w700
                                    : FontWeight.w400,
                                color: ctrl.methodFilter.isNotEmpty
                                    ? inkOnAccent(accent)
                                    : null,
                              ),
                            ),
                            backgroundColor:
                                ctrl.methodFilter.isNotEmpty ? accent : null,
                            avatar: Icon(
                              Icons.http_rounded,
                              size: 16,
                              color: ctrl.methodFilter.isNotEmpty
                                  ? inkOnAccent(accent)
                                  : null,
                            ),
                            visualDensity: VisualDensity.compact,
                            onPressed: () => _pickMethodFilter(context),
                          ),
                        ),
                        if (pkgs.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text(
                                ctrl.appFilterPkg.isEmpty
                                    ? '按应用'
                                    : ctrl.labelForPackage(ctrl.appFilterPkg),
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: ctrl.appFilterPkg.isNotEmpty
                                      ? FontWeight.w700
                                      : FontWeight.w400,
                                  color: ctrl.appFilterPkg.isNotEmpty
                                      ? inkOnAccent(accent)
                                      : null,
                                ),
                              ),
                              backgroundColor:
                                  ctrl.appFilterPkg.isNotEmpty ? accent : null,
                              avatar: Icon(
                                Icons.filter_alt_outlined,
                                size: 15,
                                color: ctrl.appFilterPkg.isNotEmpty
                                    ? inkOnAccent(accent)
                                    : null,
                              ),
                              visualDensity: VisualDensity.compact,
                              onPressed: () => _pickCapturedApp(context),
                            ),
                          ),
                      ],
                    ),
                  ),
                  const Divider(),
                  Expanded(
                    child: flows.isEmpty
                        ? _buildEmptyState(context)
                        : ListenableBuilder(
                            listenable: ctrl.iconsVersion,
                            builder: (context, _) {
                              if (ctrl.groupByDomain) {
                                final grouped = <String, List<FlowItem>>{};
                                for (final f in flows) {
                                  final key = '${f.scheme.isEmpty ? "http" : f.scheme}://${f.host.isEmpty ? "unknown" : f.host}';
                                  grouped.putIfAbsent(key, () => []).add(f);
                                }
                                final keys = grouped.keys.toList();
                                return ListView.builder(
                                  padding: EdgeInsets.only(
                                    left: 10,
                                    right: 10,
                                    top: 6,
                                    bottom: _selectMode ? 20 : 160,
                                  ),
                                  itemCount: keys.length,
                                  itemBuilder: (_, idx) {
                                    final hostKey = keys[idx];
                                    final items = grouped[hostKey]!;
                                    final errCount = items.where((e) => e.error.isNotEmpty || e.statusCode >= 400).length;
                                    return Card(
                                      margin: const EdgeInsets.only(bottom: 8),
                                      clipBehavior: Clip.antiAlias,
                                      child: ExpansionTile(
                                        dense: true,
                                        title: Row(
                                          children: [
                                            Expanded(
                                              child: Text(
                                                hostKey,
                                                maxLines: 1,
                                                overflow: TextOverflow.ellipsis,
                                                style: const TextStyle(
                                                  fontSize: 13,
                                                  fontWeight: FontWeight.w700,
                                                  fontFamily: 'monospace',
                                                ),
                                              ),
                                            ),
                                            const SizedBox(width: 6),
                                            QingBadgeTag(
                                              text: '${items.length}',
                                              color: accent,
                                              mono: true,
                                            ),
                                            if (errCount > 0) ...[
                                              const SizedBox(width: 4),
                                              QingBadgeTag(
                                                text: '$errCount 错',
                                                color: const Color(0xFFDC2626),
                                                mono: true,
                                              ),
                                            ],
                                          ],
                                        ),
                                        children: items.map((f) {
                                          final checked = _selectedIds.contains(f.id);
                                          return _FlowRowTile(
                                            flow: f,
                                            ctrl: ctrl,
                                            selectMode: _selectMode,
                                            selected: checked,
                                            onTap: () {
                                              if (_selectMode) {
                                                setState(() {
                                                  if (checked) {
                                                    _selectedIds.remove(f.id);
                                                  } else {
                                                    _selectedIds.add(f.id);
                                                  }
                                                });
                                              } else {
                                                _pushSecondary(
                                                  FlowDetailPage(
                                                    flowSummary: f,
                                                    ctrl: ctrl,
                                                  ),
                                                );
                                              }
                                            },
                                            onLongPress: () {
                                              if (_selectMode) {
                                                setState(() {
                                                  if (checked) {
                                                    _selectedIds.remove(f.id);
                                                  } else {
                                                    _selectedIds.add(f.id);
                                                  }
                                                });
                                              } else {
                                                _showFlowQuickActions(
                                                    context, f);
                                              }
                                            },
                                          );
                                        }).toList(),
                                      ),
                                    );
                                  },
                                );
                              }
                              return ListView.separated(
                                padding: EdgeInsets.only(
                                  bottom: _selectMode ? 20 : 160,
                                ),
                                itemCount: flows.length,
                                separatorBuilder: (_, _) =>
                                    const Divider(indent: 14, endIndent: 14),
                                itemBuilder: (context, idx) {
                                  final f = flows[idx];
                                  final checked = _selectedIds.contains(f.id);
                                  return RepaintBoundary(
                                    child: _FlowRowTile(
                                      flow: f,
                                      ctrl: ctrl,
                                      selectMode: _selectMode,
                                      selected: checked,
                                      onTap: () {
                                        if (_selectMode) {
                                          setState(() {
                                            if (checked) {
                                              _selectedIds.remove(f.id);
                                            } else {
                                              _selectedIds.add(f.id);
                                            }
                                          });
                                        } else {
                                          _pushSecondary(
                                            FlowDetailPage(
                                              flowSummary: f,
                                              ctrl: ctrl,
                                            ),
                                          );
                                        }
                                      },
                                      onLongPress: () {
                                        if (_selectMode) {
                                          setState(() {
                                            if (checked) {
                                              _selectedIds.remove(f.id);
                                            } else {
                                              _selectedIds.add(f.id);
                                            }
                                          });
                                        } else {
                                          _showFlowQuickActions(context, f);
                                        }
                                      },
                                    ),
                                  );
                                },
                              );
                            },
                          ),
                  ),
                  if (_selectMode)
                    Padding(
                      padding: EdgeInsets.only(
                        bottom: MediaQuery.viewPaddingOf(context).bottom + 76,
                      ),
                      child: QingSelectionBar(
                        selectedCount: _selectedIds.length,
                        totalCount: flows.length,
                        onToggleSelectAll: () {
                          final allSelected = flows.isNotEmpty &&
                              flows.every((e) => _selectedIds.contains(e.id));
                          setState(() {
                            if (allSelected) {
                              _selectedIds.clear();
                            } else {
                              _selectedIds
                                ..clear()
                                ..addAll(flows.map((e) => e.id));
                            }
                          });
                        },
                        onExit: _exitSelectMode,
                        actions: [
                          if (_selectedIds.length == 2)
                            QingSelectionAction(
                              icon: Icons.difference_rounded,
                              label: '对比',
                              onTap: () {
                                final pair = _selectedIds
                                    .map((id) => ctrl.flowByIdLocal(id))
                                    .whereType<FlowItem>()
                                    .toList();
                                if (pair.length == 2) {
                                  _pushSecondary(
                                    FlowDiffPage(
                                      ctrl: ctrl,
                                      leftSummary: pair[0],
                                      rightSummary: pair[1],
                                    ),
                                  );
                                } else {
                                  _snack('所选会话已不存在，无法对比');
                                }
                              },
                            ),
                          QingSelectionAction(
                            icon: Icons.palette_outlined,
                            label: '高亮',
                            onTap: () => _batchHighlightDialog(
                              _selectedIds.toList(),
                            ),
                          ),
                          QingSelectionAction(
                            icon: Icons.mark_email_read_outlined,
                            label: '标已阅',
                            onTap: () async {
                              final ids = _selectedIds.toList();
                              await ctrl.setFlowsRead(ids, true);
                              _snack('已标记 ${ids.length} 条为已阅');
                            },
                          ),
                          QingSelectionAction(
                            icon: Icons.save_outlined,
                            label: '存历史',
                            onTap: () =>
                                _saveSelectedToHistory(_selectedIds.toList()),
                          ),
                          QingSelectionAction(
                            icon: Icons.ios_share_rounded,
                            label: '导出',
                            onTap: () => _showExportFormatPicker(
                              _selectedIds.toList(),
                              'qing_selected',
                            ),
                          ),
                          QingSelectionAction(
                            icon: Icons.delete_outline_rounded,
                            label: '删除',
                            color: const Color(0xFFDC2626),
                            onTap: () =>
                                _deleteSelectedFlows(_selectedIds.toList()),
                          ),
                        ],
                      ),
                    ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }

  void _showFlowQuickActions(BuildContext context, FlowItem f) {
    _searchFocus.unfocus();
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) {
        final theme = Theme.of(ctx);
        return SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                QingSheetHeader(
                  title: '${f.method} ${f.host}',
                  subtitle: f.path.isNotEmpty ? f.path : f.url,
                ),
                const SizedBox(height: 12),
                Text(
                  '高亮标记',
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 8),
                QingHighlightPicker(
                  current: f.highlight,
                  onPick: (val) async {
                    Navigator.pop(ctx);
                    await ctrl.setFlowsHighlight([f.id], val);
                    _snack(val.isEmpty
                        ? '已清除高亮'
                        : '已标记为${flowHighlightLabel(val)}');
                  },
                ),
                const SizedBox(height: 12),
                Text(
                  '快捷创建规则（自动预填 URL / 域名）',
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    ActionChip(
                      avatar: const Icon(
                        Icons.auto_fix_high_rounded,
                        size: 16,
                        color: Color(0xFFF59E0B),
                      ),
                      label: const Text('新建重写', style: TextStyle(fontSize: 12)),
                      visualDensity: VisualDensity.compact,
                      onPressed: () {
                        Navigator.pop(ctx);
                        _pushSecondary(RewritePage(ctrl: ctrl, prefillFlow: f));
                      },
                    ),
                    ActionChip(
                      avatar: const Icon(
                        Icons.pause_circle_filled_rounded,
                        size: 16,
                        color: Color(0xFFEF4444),
                      ),
                      label: const Text('新建断点', style: TextStyle(fontSize: 12)),
                      visualDensity: VisualDensity.compact,
                      onPressed: () {
                        Navigator.pop(ctx);
                        _pushSecondary(
                          BreakpointPage(
                            ctrl: ctrl,
                            initialTab: 1,
                            prefillFlow: f,
                          ),
                        );
                      },
                    ),
                    ActionChip(
                      avatar: const Icon(
                        Icons.security_rounded,
                        size: 16,
                        color: Color(0xFF8B5CF6),
                      ),
                      label: const Text('新建网关', style: TextStyle(fontSize: 12)),
                      visualDensity: VisualDensity.compact,
                      onPressed: () {
                        Navigator.pop(ctx);
                        _pushSecondary(GatewayPage(ctrl: ctrl, prefillFlow: f));
                      },
                    ),
                    ActionChip(
                      avatar: const Icon(
                        Icons.speed_rounded,
                        size: 16,
                        color: Color(0xFF06B6D4),
                      ),
                      label: const Text('新建限速', style: TextStyle(fontSize: 12)),
                      visualDensity: VisualDensity.compact,
                      onPressed: () {
                        Navigator.pop(ctx);
                        _pushSecondary(
                          ThrottlePage(ctrl: ctrl, prefillFlow: f),
                        );
                      },
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                const Divider(),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.replay_rounded, size: 20),
                  title: const Text('一键重发此请求'),
                  onTap: () async {
                    Navigator.pop(ctx);
                    final res = await ctrl.api.replayById(f.id);
                    unawaited(ctrl.syncFlowsSnapshot());
                    if (!context.mounted) return;
                    _snack(res.ok
                        ? '重发成功 (${res.flow?.statusCode ?? 200})'
                        : '重发失败：${res.error}');
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.edit_note_rounded, size: 20),
                  title: const Text('编辑并重发 (Composer)'),
                  onTap: () async {
                    Navigator.pop(ctx);
                    final full = await ctrl.api.fetchFlowDetail(f.id);
                    if (!context.mounted) return;
                    await _pushSecondary(
                      ComposerPage(ctrl: ctrl, initialFlow: full ?? f),
                    );
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.sticky_note_2_outlined, size: 20),
                  title: Text(f.remark.isEmpty ? '添加备注' : '编辑备注'),
                  subtitle: f.remark.isNotEmpty
                      ? Text(
                          f.remark,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        )
                      : null,
                  onTap: () {
                    Navigator.pop(ctx);
                    _editRemarkDialog([f.id], f.remark);
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: Icon(
                    f.read
                        ? Icons.mark_email_unread_outlined
                        : Icons.mark_email_read_outlined,
                    size: 20,
                  ),
                  title: Text(f.read ? '取消已阅标记' : '标记为已阅'),
                  onTap: () async {
                    Navigator.pop(ctx);
                    await ctrl.setFlowsRead([f.id], !f.read);
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.code_rounded, size: 20),
                  title: const Text('生成多语言代码 (cURL / Python / Go / JS)'),
                  onTap: () async {
                    Navigator.pop(ctx);
                    final full = await ctrl.api.fetchFlowDetail(f.id) ?? f;
                    if (!context.mounted) return;
                    await showCodeGenSheet(
                      context,
                      method: full.method,
                      url: full.url,
                      headers: full.reqHeaders,
                      body: full.reqBody,
                    );
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.copy_rounded, size: 20),
                  title: const Text('复制完整 URL'),
                  onTap: () {
                    Navigator.pop(ctx);
                    Clipboard.setData(ClipboardData(text: f.url));
                    _snack('已复制完整 URL');
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.difference_rounded, size: 20),
                  title: Text(
                    ctrl.diffAnchorId.isNotEmpty && ctrl.diffAnchorId != f.id
                        ? '与对比基准 Diff'
                        : '设为对比基准',
                  ),
                  onTap: () {
                    Navigator.pop(ctx);
                    final anchor = ctrl.flowByIdLocal(ctrl.diffAnchorId);
                    if (anchor != null && anchor.id != f.id) {
                      _pushSecondary(
                        FlowDiffPage(
                          ctrl: ctrl,
                          leftSummary: anchor,
                          rightSummary: f,
                        ),
                      );
                    } else {
                      ctrl.setDiffAnchor(f.id);
                      _snack('已设为对比基准，长按另一条会话选择「与对比基准 Diff」');
                    }
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.ios_share_rounded, size: 20),
                  title: const Text('导出单条 HAR / .flow'),
                  onTap: () {
                    Navigator.pop(ctx);
                    _showExportFormatPicker([f.id], 'qing_flow_${f.id}');
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.checklist_rounded, size: 20),
                  title: const Text('进入多选批量操作'),
                  onTap: () {
                    Navigator.pop(ctx);
                    _enterSelectMode(f.id);
                  },
                ),
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.delete_outline_rounded,
                    size: 20,
                    color: Color(0xFFDC2626),
                  ),
                  title: const Text(
                    '删除此条会话',
                    style: TextStyle(color: Color(0xFFDC2626)),
                  ),
                  onTap: () {
                    Navigator.pop(ctx);
                    _deleteSelectedFlows([f.id]);
                  },
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  void _pickMethodFilter(BuildContext context) {
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: _httpMethods.map((m) {
            return ListTile(
              title: Text(
                m.isEmpty ? '全部方法' : m,
                style: TextStyle(
                  fontWeight: FontWeight.w700,
                  color: m.isEmpty ? null : methodColor(m),
                ),
              ),
              trailing: ctrl.methodFilter == m
                  ? const Icon(Icons.check_rounded)
                  : null,
              onTap: () {
                ctrl.setMethodFilter(m);
                Navigator.pop(ctx);
              },
            );
          }).toList(),
        ),
      ),
    );
  }

  Widget _filterChip(BuildContext context, String value, String label) {
    final selected = ctrl.quickFilter == value;
    final accent = Theme.of(context).colorScheme.primary;
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ChoiceChip(
        label: Text(
          label,
          style: TextStyle(
            fontSize: 12,
            fontWeight: selected ? FontWeight.w700 : FontWeight.w400,
            color: selected ? inkOnAccent(accent) : null,
          ),
        ),
        selected: selected,
        selectedColor: accent,
        showCheckmark: false,
        visualDensity: VisualDensity.compact,
        onSelected: (_) => ctrl.setQuickFilter(value),
      ),
    );
  }

  Widget _buildEmptyState(BuildContext context) {
    final capturing = ctrl.status.capturing;
    final errMsg = ctrl.initError ?? ctrl.flowsError;
    if (errMsg != null && errMsg.isNotEmpty) {
      return QingEmptyState(
        icon: Icons.error_outline_rounded,
        title: ctrl.initError != null ? '本地内核启动异常' : '流量列表刷新失败',
        subtitle: errMsg,
        actions: [
          FilledButton.tonalIcon(
            onPressed: () {
              if (ctrl.initError != null) {
                ctrl.retryInit();
              } else {
                ctrl.refreshFlows();
              }
            },
            icon: const Icon(Icons.refresh_rounded, size: 18),
            label: Text(ctrl.initError != null ? '重新启动内核' : '重新刷新'),
          ),
        ],
      );
    }
    if (ctrl.allFlows.isNotEmpty) {
      return QingEmptyState(
        icon: Icons.filter_list_off_rounded,
        title: '没有匹配当前筛选条件的会话',
        subtitle: '当前共捕获 ${ctrl.allFlows.length} 条会话，可尝试清空搜索词或重置筛选条件。',
        actions: [
          OutlinedButton.icon(
            onPressed: () {
              _searchCtrl.clear();
              ctrl.clearAllFilters();
              ctrl.applySearchQueryImmediately('');
            },
            icon: const Icon(Icons.restart_alt_rounded, size: 18),
            label: const Text('重置全部筛选'),
          ),
        ],
      );
    }
    return QingEmptyState(
      icon: capturing ? Icons.radar_rounded : Icons.shield_outlined,
      title: capturing ? '正在监听流量，等待请求进入…' : '点击右下角「开始抓包」或下拉状态栏磁贴',
      subtitle: capturing
          ? '打开任意浏览器或目标 App 发起请求即可实时显示。\n若 HTTPS 无法解密，请先在「证书」页安装根 CA。'
          : '支持免 Root 单体抓包、桌面端 qing 协同转发，以及状态栏快捷磁贴一键启停。',
      actions: [
        OutlinedButton.icon(
          onPressed: widget.onOpenCertTab,
          icon: const Icon(Icons.verified_user_outlined, size: 17),
          label: const Text('证书管理'),
        ),
        OutlinedButton.icon(
          onPressed: widget.onOpenCollabTab,
          icon: const Icon(Icons.desktop_windows_outlined, size: 17),
          label: const Text('协同桌面端'),
        ),
      ],
    );
  }

  Widget _buildCollabBody(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final paired = ctrl.prefs.collabAddr.isNotEmpty;
    final isQingTarget = ctrl.prefs.activeDesktop?.isQingDesktop ?? true;
    final running = ctrl.status.capturing;
    final hasAlert = ctrl.hasCollabAlert;
    final needsRePair = ctrl.collabAlertNeedsRePair;
    final alertColor = switch (ctrl.collabAlertKind) {
      'reconnecting' => const Color(0xFF2563EB),
      'desktop_stopped' => const Color(0xFFD97706),
      _ => const Color(0xFFDC2626),
    };
    final alertTitle = switch (ctrl.collabAlertKind) {
      'reconnecting' => '正在自动重连桌面端…',
      'desktop_stopped' => '桌面端抓包已关闭',
      'token_invalid' => '协同连接需要更新',
      _ => isQingTarget ? '协同连接已断开' : '外部代理转发异常',
    };
    final alertIcon = switch (ctrl.collabAlertKind) {
      'reconnecting' => Icons.sync_rounded,
      'desktop_stopped' => Icons.pause_circle_outline_rounded,
      'token_invalid' => Icons.key_off_rounded,
      _ => Icons.wifi_off_rounded,
    };

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 160),
      children: [
        if (hasAlert) ...[
          Card(
            color: alertColor.withValues(alpha: 0.10),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(14),
              side: BorderSide(
                color: alertColor.withValues(alpha: 0.55),
                width: 1.2,
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(alertIcon, color: alertColor, size: 22),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          alertTitle,
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            color: alertColor,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Text(
                    ctrl.collabAlertMessage,
                    style: TextStyle(
                      fontSize: 12.8,
                      height: 1.48,
                      color: theme.colorScheme.onSurface,
                    ),
                  ),
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      if (needsRePair)
                        FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: alertColor,
                            foregroundColor: Colors.white,
                          ),
                          onPressed: widget.onOpenCollabTab,
                          icon: const Icon(Icons.qr_code_scanner_rounded,
                              size: 18),
                          label: const Text('前往重新扫码配对'),
                        )
                      else
                        FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: alertColor,
                            foregroundColor: Colors.white,
                          ),
                          onPressed: ctrl.collabReconnecting
                              ? null
                              : () async {
                                  final err =
                                      await ctrl.reconnectCollabDesktop();
                                  if (!context.mounted) return;
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(
                                      content: Text(
                                        err ?? '已恢复与桌面端协同抓包',
                                      ),
                                    ),
                                  );
                                },
                          icon: ctrl.collabReconnecting
                              ? const SizedBox(
                                  width: 16,
                                  height: 16,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: Colors.white,
                                  ),
                                )
                              : const Icon(Icons.refresh_rounded, size: 18),
                          label: Text(
                            ctrl.collabReconnecting
                                ? '正在重连…'
                                : '一键重连 / 唤起桌面',
                          ),
                        ),
                      OutlinedButton.icon(
                        onPressed: widget.onOpenCollabTab,
                        icon: const Icon(Icons.desktop_windows_outlined,
                            size: 17),
                        label: const Text('管理桌面端'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
        ],
        Card(
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: (hasAlert ? alertColor : accent)
                            .withValues(alpha: 0.16),
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Icon(
                        Icons.hub_rounded,
                        color: hasAlert ? alertColor : accent,
                        size: 26,
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            running
                                ? (hasAlert
                                    ? '协同转发异常（待恢复）'
                                    : (isQingTarget
                                        ? '正在协同转发至桌面端'
                                        : '正在转发至外部代理'))
                                : (isQingTarget ? '协同模式就绪' : '外部代理就绪'),
                            style: const TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            paired
                                ? (ctrl.prefs.activeDesktopDisplayName.isNotEmpty &&
                                        ctrl.prefs.activeDesktopDisplayName !=
                                            ctrl.prefs.collabAddr
                                    ? '${ctrl.prefs.activeDesktopDisplayName} · ${ctrl.prefs.collabAddr}'
                                    : ctrl.prefs.collabAddr)
                                : '尚未配置协同 / 外部代理地址',
                            style: TextStyle(
                              fontSize: 13,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                if (running && paired && !hasAlert) ...[
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Icon(
                        ctrl.isCollabConnecting
                            ? Icons.sync_rounded
                            : (isQingTarget
                                ? Icons.check_circle_rounded
                                : Icons.hub_outlined),
                        size: 15,
                        color: ctrl.isCollabConnecting
                            ? const Color(0xFF2563EB)
                            : const Color(0xFF16A34A),
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          '${ctrl.status.underlyingNetwork.isNotEmpty ? "${ctrl.status.underlyingNetwork} · " : ""}${ctrl.isCollabConnecting ? "正在校验桌面端连接状态…" : (isQingTarget ? "桌面端连接正常 · 后台自动守护中" : "外部代理转发运行中（不探测目标在线状态）")}',
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w600,
                            color: ctrl.isCollabConnecting
                                ? const Color(0xFF2563EB)
                                : const Color(0xFF16A34A),
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
                if (ctrl.status.lastError.isNotEmpty && !running) ...[
                  const SizedBox(height: 10),
                  Text(
                    '上次启动异常：${ctrl.status.lastError}',
                    style: TextStyle(
                      fontSize: 12,
                      color: theme.colorScheme.error,
                    ),
                  ),
                ],
                if (!ctrl.batteryOptEffectivelyOk) ...[
                  const SizedBox(height: 10),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: const Color(0xFFD97706).withValues(alpha: 0.10),
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const Padding(
                              padding: EdgeInsets.only(top: 1),
                              child: Icon(
                                Icons.battery_alert_rounded,
                                size: 17,
                                color: Color(0xFFD97706),
                              ),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(
                                ctrl.batteryBackgroundRestricted
                                    ? '系统已限制后台运行，请解除后台限制并开启「忽略电池优化」'
                                    : '建议开启「忽略电池优化」，防止切后台或息屏时 VPN 被系统省电断开',
                                style: const TextStyle(
                                  fontSize: 11.8,
                                  height: 1.38,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            if (!ctrl.batteryBackgroundRestricted)
                              TextButton(
                                style: TextButton.styleFrom(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 8,
                                    vertical: 4,
                                  ),
                                  minimumSize: Size.zero,
                                  tapTargetSize:
                                      MaterialTapTargetSize.shrinkWrap,
                                ),
                                onPressed: () =>
                                    ctrl.setBatteryOptDismissed(true),
                                child: const Text('已开启'),
                              ),
                            const SizedBox(width: 4),
                            FilledButton.tonal(
                              style: FilledButton.styleFrom(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 10,
                                  vertical: 4,
                                ),
                                minimumSize: Size.zero,
                                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                              ),
                              onPressed: () =>
                                  ctrl.requestIgnoreBatteryOptimizations(),
                              child: const Text('去设置',
                                  style: TextStyle(fontSize: 12)),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
                const SizedBox(height: 14),
                Text(
                  '协同模式下，手机流量经本地 TUN 携带真实应用包名直达桌面端 qing；即使电脑端当前未开抓包，点击「开始抓包」也会自动通知桌面端开启。',
                  style: TextStyle(
                    fontSize: 12.5,
                    height: 1.5,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 14),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    FilledButton.tonalIcon(
                      onPressed: widget.onOpenCollabTab,
                      icon: const Icon(Icons.qr_code_scanner_rounded, size: 18),
                      label: Text(paired ? '切换 / 管理桌面端' : '前往配对桌面端'),
                    ),
                    OutlinedButton.icon(
                      onPressed: widget.onOpenCertTab,
                      icon: const Icon(Icons.verified_user_outlined, size: 18),
                      label: const Text('CA 证书管理'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }

  void _showModeSheet(BuildContext context) {
    _searchFocus.unfocus();
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) {
        final mode = ctrl.prefs.mode;
        final desktops = ctrl.prefs.desktops;
        final activeId = ctrl.prefs.activeDesktopId;
        final primary = Theme.of(ctx).colorScheme.primary;
        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 18),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  '选择运行模式与协同桌面端',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 10),
                ListTile(
                  leading: const Icon(Icons.smartphone_rounded),
                  title: const Text('单体抓包模式'),
                  subtitle: const Text('手机本机独立根 CA 解密，列表实时展示与分析'),
                  trailing: mode == 'standalone'
                      ? Icon(Icons.check_circle_rounded, color: primary)
                      : null,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                  onTap: () async {
                    Navigator.pop(ctx);
                    await ctrl.updatePrefs({'mode': 'standalone'});
                  },
                ),
                if (desktops.isEmpty)
                  ListTile(
                    leading: const Icon(Icons.desktop_windows_rounded),
                    title: const Text('协同桌面端模式'),
                    subtitle: const Text('连接电脑端 qing 抓包工具（需先配对）'),
                    trailing: mode == 'collaborative'
                        ? Icon(Icons.check_circle_rounded, color: primary)
                        : null,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    onTap: () async {
                      Navigator.pop(ctx);
                      await ctrl.updatePrefs({'mode': 'collaborative'});
                      widget.onOpenCollabTab();
                    },
                  )
                else ...[
                  const Divider(height: 14),
                  Padding(
                    padding: const EdgeInsets.only(left: 12, bottom: 4),
                    child: Text(
                      '已配对桌面端（${desktops.length}）',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  ConstrainedBox(
                    constraints: BoxConstraints(
                      maxHeight: MediaQuery.of(ctx).size.height * 0.42,
                    ),
                    child: ListView.builder(
                      shrinkWrap: true,
                      itemCount: desktops.length,
                      itemBuilder: (_, idx) {
                        final d = desktops[idx];
                        final selected =
                            mode == 'collaborative' && d.id == activeId;
                        return ListTile(
                          leading: const Icon(Icons.desktop_windows_rounded),
                          title: Text(
                            d.displayName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          subtitle: Text(
                            d.proxyAddr,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          trailing: selected
                              ? Icon(Icons.check_circle_rounded, color: primary)
                              : null,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                          onTap: () async {
                            Navigator.pop(ctx);
                            await ctrl.selectDesktop(d.id, switchMode: true);
                          },
                        );
                      },
                    ),
                  ),
                  Align(
                    alignment: Alignment.centerRight,
                    child: TextButton.icon(
                      onPressed: () {
                        Navigator.pop(ctx);
                        widget.onOpenCollabTab();
                      },
                      icon: const Icon(Icons.add_rounded, size: 18),
                      label: const Text('添加或管理桌面端'),
                    ),
                  ),
                ],
              ],
            ),
          ),
        );
      },
    );
  }

  void _pickCapturedApp(BuildContext context) {
    final pkgs = ctrl.capturedPackages;
    final counts = <String, int>{};
    for (final f in ctrl.allFlows) {
      if (f.appPackage.isNotEmpty) {
        counts[f.appPackage] = (counts[f.appPackage] ?? 0) + 1;
      }
    }
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) {
        return SafeArea(
          child: ConstrainedBox(
            constraints: BoxConstraints(
              maxHeight: MediaQuery.sizeOf(ctx).height * 0.72,
            ),
            child: ListView(
              shrinkWrap: true,
              children: [
                ListTile(
                  title: const Text('全部应用'),
                  trailing: ctrl.appFilterPkg.isEmpty
                      ? const Icon(Icons.check_rounded)
                      : null,
                  onTap: () {
                    ctrl.setAppFilterPkg('');
                    Navigator.pop(ctx);
                  },
                ),
                ...pkgs.map((pkg) {
                  final icon = ctrl.iconForPackage(pkg);
                  final cnt = counts[pkg] ?? 0;
                  return ListTile(
                    leading: Container(
                      width: 32,
                      height: 32,
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(8),
                        color:
                            Theme.of(ctx).colorScheme.surfaceContainerHighest,
                      ),
                      clipBehavior: Clip.antiAlias,
                      child: icon != null
                          ? Image.memory(icon, fit: BoxFit.cover)
                          : const Icon(Icons.android_rounded, size: 18),
                    ),
                    title: Text(
                      '${ctrl.labelForPackage(pkg)} ($cnt)',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    subtitle: Text(
                      pkg,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 11.5),
                    ),
                    trailing: ctrl.appFilterPkg == pkg
                        ? const Icon(Icons.check_rounded)
                        : null,
                    onTap: () {
                      ctrl.setAppFilterPkg(pkg);
                      Navigator.pop(ctx);
                    },
                  );
                }),
              ],
            ),
          ),
        );
      },
    );
  }
}

class _CaptureToggleFab extends StatelessWidget {
  final bool capturing;
  final bool busy;
  final Color accent;
  final VoidCallback onPressed;

  const _CaptureToggleFab({
    required this.capturing,
    required this.busy,
    required this.accent,
    required this.onPressed,
  });

  @override
  Widget build(BuildContext context) {
    final bg = capturing ? const Color(0xFFE0383E) : accent;
    final fg = capturing ? Colors.white : inkOnAccent(accent);

    return AnimatedContainer(
      duration: const Duration(milliseconds: 240),
      curve: Curves.easeOutCubic,
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(18),
        boxShadow: [
          BoxShadow(
            color: bg.withValues(alpha: 0.36),
            blurRadius: 16,
            offset: const Offset(0, 6),
          ),
        ],
      ),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: busy ? null : onPressed,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 13),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                AnimatedSwitcher(
                  duration: const Duration(milliseconds: 180),
                  child: busy
                      ? SizedBox(
                          key: const ValueKey('busy'),
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(
                            strokeWidth: 2.2,
                            color: fg,
                          ),
                        )
                      : Icon(
                          capturing
                              ? Icons.stop_rounded
                              : Icons.play_arrow_rounded,
                          key: ValueKey(capturing),
                          color: fg,
                          size: 22,
                        ),
                ),
                const SizedBox(width: 8),
                AnimatedSwitcher(
                  duration: const Duration(milliseconds: 180),
                  child: Text(
                    capturing ? '停止抓包' : '开始抓包',
                    key: ValueKey(capturing),
                    style: TextStyle(
                      color: fg,
                      fontWeight: FontWeight.w700,
                      fontSize: 14.5,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _FlowRowTile extends StatelessWidget {
  final FlowItem flow;
  final CaptureController ctrl;
  final bool selectMode;
  final bool selected;
  final VoidCallback onTap;
  final VoidCallback onLongPress;

  const _FlowRowTile({
    required this.flow,
    required this.ctrl,
    this.selectMode = false,
    this.selected = false,
    required this.onTap,
    required this.onLongPress,
  });

  String _shortProto(FlowItem f) {
    if (f.isWebSocket) return 'WS';
    if (f.isSSE) return 'SSE';
    final p = f.protocol.toUpperCase();
    if (p.contains('HTTP/2') || p == 'H2') return 'H2';
    if (p.contains('HTTP/3') || p == 'H3') return 'H3';
    return '';
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final mColor = methodColor(flow.method);
    final sColor =
        statusColor(flow.statusCode, hasError: flow.error.isNotEmpty);
    final hlColor = flowHighlightColor(flow.highlight, theme.brightness);
    final isStrike = isFlowHighlightStrike(flow.highlight);
    final iconBytes = ctrl.iconForPackage(flow.appPackage);
    final appDisplay = flow.appPackage.isNotEmpty
        ? ctrl.labelForPackage(flow.appPackage)
        : (flow.appName.isNotEmpty ? flow.appName : '');

    final statusLabel = flow.error.isNotEmpty
        ? 'ERR'
        : (flow.statusCode > 0 ? '${flow.statusCode}' : '…');
    final protoBadge = _shortProto(flow);
    final timeStr = formatTimeHms(flow.time);

    final rowContent = Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9.5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (selectMode)
            Padding(
              padding: const EdgeInsets.only(right: 6, top: 2),
              child: Icon(
                selected
                    ? Icons.check_circle_rounded
                    : Icons.radio_button_unchecked_rounded,
                size: 22,
                color: selected
                    ? theme.colorScheme.primary
                    : theme.colorScheme.outline,
              ),
            )
          else
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(9),
              ),
              clipBehavior: Clip.antiAlias,
              child: iconBytes != null
                  ? Image.memory(
                      iconBytes,
                      fit: BoxFit.cover,
                      gaplessPlayback: true,
                      cacheWidth: 96,
                      cacheHeight: 96,
                    )
                  : Icon(
                      flow.isWebSocket
                          ? Icons.swap_horiz_rounded
                          : (flow.isHttps
                              ? Icons.lock_outline_rounded
                              : Icons.public_rounded),
                      size: 18,
                      color: flow.isWebSocket
                          ? const Color(0xFF0EA5E9)
                          : (flow.isHttps
                              ? const Color(0xFF16A34A)
                              : theme.colorScheme.onSurfaceVariant),
                    ),
            ),
          const SizedBox(width: 10),
          Expanded(
            child: Opacity(
              opacity: flow.read ? 0.62 : 1.0,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      QingBadgeTag(
                        text: flow.method.isEmpty ? 'TCP' : flow.method,
                        color: mColor,
                      ),
                      const SizedBox(width: 5),
                      QingBadgeTag(text: statusLabel, color: sColor),
                      if (protoBadge.isNotEmpty) ...[
                        const SizedBox(width: 4),
                        QingBadgeTag(
                          text: protoBadge,
                          color: flow.isWebSocket || flow.isSSE
                              ? const Color(0xFF0EA5E9)
                              : theme.colorScheme.onSurfaceVariant,
                        ),
                      ],
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          flow.host,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                            color: hlColor,
                            decoration:
                                isStrike ? TextDecoration.lineThrough : null,
                          ),
                        ),
                      ),
                      if (flow.durationMs > 0) ...[
                        const SizedBox(width: 6),
                        Text(
                          '${flow.durationMs}ms',
                          style: TextStyle(
                            fontSize: 11,
                            fontFamily: 'monospace',
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                  const SizedBox(height: 3),
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          flow.path.isNotEmpty ? flow.path : flow.url,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 12,
                            color: hlColor ??
                                theme.colorScheme.onSurfaceVariant,
                            decoration:
                                isStrike ? TextDecoration.lineThrough : null,
                          ),
                        ),
                      ),
                      if (flow.replayed) ...[
                        const SizedBox(width: 4),
                        Icon(
                          Icons.replay_rounded,
                          size: 12.5,
                          color: readableAccentText(
                            theme.colorScheme.primary,
                            theme.brightness,
                          ),
                        ),
                      ],
                      if (flow.rewritten) ...[
                        const SizedBox(width: 4),
                        const Icon(
                          Icons.auto_fix_high_rounded,
                          size: 12.5,
                          color: Color(0xFFF59E0B),
                        ),
                      ],
                      if (flow.gatewayAction.isNotEmpty) ...[
                        const SizedBox(width: 4),
                        const Icon(
                          Icons.security_rounded,
                          size: 12.5,
                          color: Color(0xFF8B5CF6),
                        ),
                      ],
                      if (flow.respSize > 0) ...[
                        const SizedBox(width: 6),
                        Text(
                          formatBytesCompact(flow.respSize),
                          style: TextStyle(
                            fontSize: 10.8,
                            fontFamily: 'monospace',
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                  if (appDisplay.isNotEmpty ||
                      flow.remark.isNotEmpty ||
                      flow.error.isNotEmpty ||
                      timeStr.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Row(
                      children: [
                        Expanded(
                          child: Row(
                            children: [
                              if (appDisplay.isNotEmpty)
                                Flexible(
                                  child: Text(
                                    appDisplay,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(
                                      fontSize: 11,
                                      color: readableAccentText(
                                        theme.colorScheme.primary,
                                        theme.brightness,
                                      ),
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                                ),
                              if (flow.remark.isNotEmpty) ...[
                                if (appDisplay.isNotEmpty)
                                  const SizedBox(width: 6),
                                Flexible(
                                  child: Container(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 5,
                                      vertical: 1,
                                    ),
                                    decoration: BoxDecoration(
                                      color: theme.colorScheme.primary
                                          .withValues(alpha: 0.12),
                                      borderRadius: BorderRadius.circular(4),
                                    ),
                                    child: Text(
                                      flow.remark,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: const TextStyle(fontSize: 10.5),
                                    ),
                                  ),
                                ),
                              ],
                              if (flow.error.isNotEmpty) ...[
                                if (appDisplay.isNotEmpty ||
                                    flow.remark.isNotEmpty)
                                  const SizedBox(width: 6),
                                Flexible(
                                  child: Text(
                                    flow.error,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(
                                      fontSize: 11,
                                      color: Color(0xFFEF4444),
                                    ),
                                  ),
                                ),
                              ],
                            ],
                          ),
                        ),
                        if (timeStr.isNotEmpty) ...[
                          const SizedBox(width: 6),
                          Text(
                            timeStr,
                            style: TextStyle(
                              fontSize: 10.5,
                              fontFamily: 'monospace',
                              color: theme.colorScheme.onSurfaceVariant
                                  .withValues(alpha: 0.8),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ),
        ],
      ),
    );

    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      child: Container(
        color: selected
            ? theme.colorScheme.primary.withValues(alpha: 0.10)
            : null,
        child: rowContent,
      ),
    );
  }
}
