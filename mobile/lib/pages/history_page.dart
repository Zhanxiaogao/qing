import 'dart:convert';
import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'flow_detail_page.dart';

/// 历史批次与 HAR / `.flow` 归档管理页：
/// - 将当前会话一键归档为历史批次，支持搜索、星标置顶、重命名与多选批量删除
/// - 导出当前抓包列表或指定历史批次为标准 HAR 1.2 或桌面端兼容 `.flow` 归档
/// - 通过 Android SAF 导入 `.har` 或 `.flow` 文件并按条件筛选预览
class HistoryPage extends StatefulWidget {
  final CaptureController ctrl;

  const HistoryPage({super.key, required this.ctrl});

  @override
  State<HistoryPage> createState() => _HistoryPageState();
}

class _HistoryPageState extends State<HistoryPage> {
  final TextEditingController _searchCtrl = TextEditingController();
  String _searchQuery = '';
  bool _onlyStarred = false;

  List<HistoryBatchItem> _batches = const [];
  int _totalBytes = 0;
  int _retentionDays = 3;
  List<FlowItem> _importedFlows = const [];
  String _importedFileName = '';
  bool _loading = true;
  bool _busy = false;

  bool _selectMode = false;
  final Set<String> _selectedIds = {};

  @override
  void initState() {
    super.initState();
    _loadBatches();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadBatches() async {
    setState(() => _loading = true);
    try {
      final ov = await widget.ctrl.api.fetchHistoryOverview();
      if (!mounted) return;
      setState(() {
        _batches = ov.batches;
        _totalBytes = ov.totalBytes;
        _retentionDays = ov.retentionDays;
        _selectedIds.removeWhere((id) => !ov.batches.any((b) => b.id == id));
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _loading = false);
    }
  }

  Future<void> _openPolicySheet() async {
    var days = _retentionDays;
    await showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          final accent = Theme.of(ctx).colorScheme.primary;
          return SafeArea(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 18),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  QingSheetHeader(
                    title: '历史保留策略与清理',
                    subtitle: '当前共 ${_batches.length} 个批次 · 占用 ${formatBytesCompact(_totalBytes)}',
                  ),
                  const SizedBox(height: 12),
                  const Text('自动保留天数', style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: const [
                      (1, '1 天'),
                      (3, '3 天'),
                      (7, '7 天'),
                      (30, '30 天'),
                      (0, '永久保留'),
                    ].map((opt) {
                      final sel = days == opt.$1;
                      return ChoiceChip(
                        label: Text(
                          opt.$2,
                          style: TextStyle(
                            fontSize: 12,
                            color: sel ? inkOnAccent(accent) : null,
                            fontWeight: sel ? FontWeight.w700 : FontWeight.w500,
                          ),
                        ),
                        selected: sel,
                        selectedColor: accent,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) async {
                          final ok = await widget.ctrl.api.saveHistoryRetentionDays(opt.$1);
                          if (!mounted) return;
                          if (ok) {
                            if (ctx.mounted) setSheet(() => days = opt.$1);
                            setState(() => _retentionDays = opt.$1);
                          } else {
                            _toast('保存保留天数失败');
                          }
                        },
                      );
                    }).toList(),
                  ),
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      Expanded(
                        child: OutlinedButton.icon(
                          onPressed: () async {
                            Navigator.pop(ctx);
                            final n = await widget.ctrl.api.purgeExpiredHistory();
                            if (!mounted) return;
                            _toast(n != null ? '已清理 $n 个过期批次' : '清理失败');
                            await _loadBatches();
                          },
                          icon: const Icon(Icons.auto_delete_outlined, size: 17),
                          label: const Text('清理过期'),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: const Color(0xFFDC2626),
                            foregroundColor: Colors.white,
                          ),
                          onPressed: () async {
                            Navigator.pop(ctx);
                            final ok = await showDangerConfirmDialog(
                              context,
                              title: '清空全部历史记录',
                              message: '确定永久清空所有历史批次吗？此操作无法撤销。',
                              confirmLabel: '全部清空',
                            );
                            if (!ok || !mounted) return;
                            final cleared = await widget.ctrl.api.clearAllHistory();
                            if (!mounted) return;
                            _toast(cleared ? '已清空全部历史记录' : '清空失败');
                            await _loadBatches();
                          },
                          icon: const Icon(Icons.delete_forever_outlined, size: 17),
                          label: const Text('全部清空'),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  List<HistoryBatchItem> get _filteredBatches {
    final q = _searchQuery.trim().toLowerCase();
    final list = _batches.where((b) {
      if (_onlyStarred && !b.star) return false;
      if (q.isEmpty) return true;
      return b.name.toLowerCase().contains(q) ||
          b.id.toLowerCase().contains(q) ||
          b.reason.toLowerCase().contains(q);
    }).toList();
    list.sort((a, b) {
      if (a.star != b.star) return a.star ? -1 : 1;
      final ta = a.startedAt > 0 ? a.startedAt : a.endedAt;
      final tb = b.startedAt > 0 ? b.startedAt : b.endedAt;
      return tb.compareTo(ta);
    });
    return list;
  }

  String _formatBatchTitle(HistoryBatchItem b) {
    if (b.name.trim().isNotEmpty) return b.name.trim();
    final ts = b.startedAt > 0 ? b.startedAt : b.endedAt;
    if (ts <= 0) return '批次 ${b.id}';
    final dt = DateTime.fromMillisecondsSinceEpoch(ts);
    return '${dt.month.toString().padLeft(2, "0")}-${dt.day.toString().padLeft(2, "0")} '
        '${dt.hour.toString().padLeft(2, "0")}:${dt.minute.toString().padLeft(2, "0")}:${dt.second.toString().padLeft(2, "0")}';
  }

  Future<void> _saveCurrentToHistory() async {
    final ids = widget.ctrl.allFlows
        .where((f) => !f.pending && f.id.isNotEmpty)
        .map((f) => f.id)
        .toList();
    if (ids.isEmpty) {
      _toast('当前抓包列表没有已完成的会话可保存');
      return;
    }
    setState(() => _busy = true);
    final res = await widget.ctrl.api.saveHistorySnapshot(ids);
    if (!mounted) return;
    setState(() => _busy = false);
    if (res['ok'] == true) {
      _toast('已保存 ${res['added'] ?? ids.length} 条会话到历史记录');
      await _loadBatches();
    } else {
      _toast('保存失败：${res['error'] ?? "未知错误"}');
    }
  }

  Future<void> _exportHar({
    List<String> ids = const [],
    String batchId = '',
    required String filePrefix,
    bool share = true,
  }) async {
    setState(() => _busy = true);
    final har = await widget.ctrl.api.exportHarJson(ids: ids, batchId: batchId);
    if (!mounted) return;
    if (har == null || har.isEmpty) {
      setState(() => _busy = false);
      _toast('导出 HAR 失败（列表为空或内核暂不可用）');
      return;
    }
    final ts = DateTime.now().millisecondsSinceEpoch;
    final res = await NativeBridge.exportAndShareFile(
      fileName: '${filePrefix}_$ts.har',
      content: har,
      share: share,
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (res['ok'] == true) {
      final savedPath = (res['path'] as String?) ?? '';
      _toast(share
          ? 'HAR 已保存并拉起系统分享'
          : 'HAR 已保存至 ${savedPath.isEmpty ? "Download/Qing" : savedPath}');
    } else {
      _toast('保存/分享失败：${res['error'] ?? "未知错误"}');
    }
  }

  Future<void> _exportFlowArchive({
    List<String> ids = const [],
    String batchId = '',
    required String filePrefix,
    bool share = true,
  }) async {
    setState(() => _busy = true);
    final data =
        await widget.ctrl.api.exportFlowArchive(ids: ids, batchId: batchId);
    if (!mounted) return;
    if (data == null || data.isEmpty) {
      setState(() => _busy = false);
      _toast('导出 .flow 归档失败（列表为空或内核暂不可用）');
      return;
    }
    final ts = DateTime.now().millisecondsSinceEpoch;
    final res = await NativeBridge.exportAndShareFile(
      fileName: '${filePrefix}_$ts.flow',
      content: data,
      share: share,
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (res['ok'] == true) {
      final savedPath = (res['path'] as String?) ?? '';
      _toast(share
          ? '.flow 归档已保存并拉起系统分享'
          : '.flow 已保存至 ${savedPath.isEmpty ? "Download/Qing" : savedPath}');
    } else {
      _toast('保存/分享失败：${res['error'] ?? "未知错误"}');
    }
  }

  Future<void> _showExportSheet({
    String batchId = '',
    required String filePrefix,
    required String title,
  }) async {
    await showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) {
        return Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 18),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: title,
                subtitle: '支持标准 HAR 1.2 与桌面端 Qing 完整 .flow 归档',
              ),
              const SizedBox(height: 10),
              ListTile(
                leading: const Icon(Icons.share_rounded),
                title: const Text('导出并分享 HAR 1.2'),
                subtitle: const Text('通用标准格式，兼容 Chrome DevTools / Charles'),
                onTap: () {
                  Navigator.pop(ctx);
                  _exportHar(
                    batchId: batchId,
                    filePrefix: filePrefix,
                    share: true,
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.download_rounded),
                title: const Text('保存 HAR 到 Download/Qing'),
                subtitle: const Text('直接落盘到本地下载目录'),
                onTap: () {
                  Navigator.pop(ctx);
                  _exportHar(
                    batchId: batchId,
                    filePrefix: filePrefix,
                    share: false,
                  );
                },
              ),
              const Divider(height: 1),
              ListTile(
                leading: const Icon(Icons.inventory_2_outlined),
                title: const Text('导出并分享 .flow 归档'),
                subtitle: const Text('保留高亮、备注、WS/SSE 等 Qing 完整元数据'),
                onTap: () {
                  Navigator.pop(ctx);
                  _exportFlowArchive(
                    batchId: batchId,
                    filePrefix: filePrefix,
                    share: true,
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.save_alt_rounded),
                title: const Text('保存 .flow 到 Download/Qing'),
                subtitle: const Text('与桌面端 Qing 无损互导'),
                onTap: () {
                  Navigator.pop(ctx);
                  _exportFlowArchive(
                    batchId: batchId,
                    filePrefix: filePrefix,
                    share: false,
                  );
                },
              ),
            ],
          ),
        );
      },
    );
  }

  bool _looksLikeFlowArchive(String fileName, String content) {
    if (fileName.toLowerCase().endsWith('.flow')) return true;
    try {
      final obj = jsonDecode(content);
      if (obj is Map<String, dynamic>) {
        if (obj['log'] is Map) return false;
        if (obj['flows'] is List) return true;
      }
    } catch (_) {}
    return false;
  }

  Future<void> _importArchiveFile() async {
    setState(() => _busy = true);
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      setState(() => _busy = false);
      if (picked['cancelled'] != true) {
        _toast('读取文件失败：${picked['error'] ?? "未选择文件"}');
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final name = (picked['name'] as String?) ?? 'imported.har';
    final isFlow = _looksLikeFlowArchive(name, content);

    HarImportOutcome out = isFlow
        ? await widget.ctrl.api.importFlowArchive(content)
        : await widget.ctrl.api.importHarJson(content);
    if (!out.ok && !isFlow) {
      final fallback = await widget.ctrl.api.importFlowArchive(content);
      if (fallback.ok) out = fallback;
    }
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (out.ok) {
        _importedFlows = out.flows;
        _importedFileName = name;
      }
    });
    if (out.ok) {
      _toast('已解析 $name（共 ${out.flows.length} 条会话）');
    } else {
      _toast('导入失败：${out.error}');
    }
  }

  Future<void> _toggleStar(HistoryBatchItem b) async {
    final ok = await widget.ctrl.api.starHistoryBatch(b.id, !b.star);
    if (!mounted) return;
    if (ok) {
      await _loadBatches();
    } else {
      _toast('更新星标失败');
    }
  }

  Future<void> _renameBatch(HistoryBatchItem b) async {
    final ctrl = TextEditingController(text: _formatBatchTitle(b));
    final next = await showDialog<String>(
      context: context,
      builder: (ctx) {
        final accent = Theme.of(ctx).colorScheme.primary;
        return AlertDialog(
          title: const Text(
            '重命名历史批次',
            style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
          ),
          content: TextField(
            controller: ctrl,
            autofocus: true,
            decoration: const InputDecoration(
              labelText: '批次名称',
              border: OutlineInputBorder(),
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('取消'),
            ),
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: accent,
                foregroundColor: inkOnAccent(accent),
              ),
              onPressed: () => Navigator.pop(ctx, ctrl.text.trim()),
              child: const Text('保存'),
            ),
          ],
        );
      },
    );
    ctrl.dispose();
    if (next == null || next.isEmpty || !mounted) return;
    final ok = await widget.ctrl.api.renameHistoryBatch(b.id, next);
    if (!mounted) return;
    if (ok) {
      _toast('已重命名为「$next」');
      await _loadBatches();
    } else {
      _toast('重命名失败');
    }
  }

  Future<void> _openBatch(HistoryBatchItem batch) async {
    final page = await widget.ctrl.api.fetchHistoryBatchPage(
      batch.id,
      offset: 0,
      limit: 250,
    );
    if (!mounted) return;
    if (page == null) {
      _toast('读取批次失败');
      return;
    }
    Navigator.of(context).push(
      qingPageRoute(
        _FlowCollectionPage(
          title: _formatBatchTitle(batch),
          flows: page.flows,
          ctrl: widget.ctrl,
          batchId: batch.id,
          initialTotal: page.total,
          initialHasMore: page.hasMore,
          onExport: () => _showExportSheet(
            batchId: batch.id,
            filePrefix: 'qing_history',
            title: '导出历史批次',
          ),
        ),
      ),
    );
  }

  Future<void> _deleteBatch(HistoryBatchItem batch) async {
    final title = _formatBatchTitle(batch);
    final confirmed = await showDangerConfirmDialog(
      context,
      title: '删除历史批次',
      message: '确定删除历史批次「$title」（共 ${batch.count} 条会话）吗？此操作无法撤销。',
    );
    if (!confirmed || !mounted) return;
    final ok = await widget.ctrl.api.deleteHistoryBatch(batch.id);
    if (!mounted) return;
    if (ok) {
      _toast('已删除历史批次');
      await _loadBatches();
    } else {
      _toast('删除失败');
    }
  }

  Future<void> _deleteSelectedBatches() async {
    if (_selectedIds.isEmpty) return;
    final ids = _selectedIds.toList();
    final confirmed = await showDangerConfirmDialog(
      context,
      title: '批量删除历史批次',
      message: '确定永久删除选中的 ${ids.length} 个历史批次吗？此操作无法撤销。',
    );
    if (!confirmed || !mounted) return;
    setState(() => _busy = true);
    var deleted = 0;
    for (final id in ids) {
      if (await widget.ctrl.api.deleteHistoryBatch(id)) {
        deleted++;
      }
    }
    if (!mounted) return;
    setState(() {
      _busy = false;
      _selectMode = false;
      _selectedIds.clear();
    });
    _toast('已删除 $deleted 个历史批次');
    await _loadBatches();
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg), duration: const Duration(seconds: 2)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final visible = _filteredBatches;

    return Scaffold(
      appBar: AppBar(
        title: Text(_selectMode ? '已选 ${_selectedIds.length} 项' : '历史记录与归档'),
        actions: [
          if (_batches.isNotEmpty)
            IconButton(
              tooltip: _selectMode ? '退出多选' : '批量管理',
              icon: Icon(
                _selectMode
                    ? Icons.close_rounded
                    : Icons.checklist_rtl_rounded,
              ),
              onPressed: () => setState(() {
                _selectMode = !_selectMode;
                if (!_selectMode) _selectedIds.clear();
              }),
            ),
          IconButton(
            tooltip: '刷新批次',
            icon: const Icon(Icons.refresh_rounded),
            onPressed: _loadBatches,
          ),
        ],
      ),
      body: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 20),
              children: [
                // 1. 快捷操作卡片：快照归档 & HAR/.flow 导入导出
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(Icons.import_export_rounded,
                                color: accent, size: 21),
                            const SizedBox(width: 8),
                            const Expanded(
                              child: Text(
                                '快照归档与 HAR / .flow 互通',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  fontSize: 15,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          '当前抓包列表共 ${widget.ctrl.allFlows.length} 条会话，已归档 ${_batches.length} 批（${formatBytesCompact(_totalBytes)} · 保留${_retentionDays == 0 ? "永久" : "$_retentionDays天"}）。',
                          style: TextStyle(
                            fontSize: 12.5,
                            height: 1.45,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 12),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            FilledButton.icon(
                              style: FilledButton.styleFrom(
                                backgroundColor: accent,
                                foregroundColor: inkOnAccent(accent),
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: _busy ? null : _saveCurrentToHistory,
                              icon: const Icon(Icons.save_outlined, size: 17),
                              label: const Text(
                                '保存快照',
                                style: TextStyle(fontWeight: FontWeight.w700),
                              ),
                            ),
                            FilledButton.tonalIcon(
                              style: FilledButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: _busy || widget.ctrl.allFlows.isEmpty
                                  ? null
                                  : () => _showExportSheet(
                                        filePrefix: 'qing_capture',
                                        title: '导出当前抓包列表',
                                      ),
                              icon: const Icon(Icons.ios_share_rounded,
                                  size: 17),
                              label: const Text('导出 HAR / .flow'),
                            ),
                            OutlinedButton.icon(
                              style: OutlinedButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: _busy ? null : _importArchiveFile,
                              icon: const Icon(Icons.file_open_outlined,
                                  size: 17),
                              label: const Text('导入文件'),
                            ),
                            OutlinedButton.icon(
                              style: OutlinedButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: _busy ? null : _openPolicySheet,
                              icon: const Icon(Icons.cleaning_services_outlined,
                                  size: 16),
                              label: const Text('策略与清理'),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),

                // 2. 已导入归档预览入口
                if (_importedFlows.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  Card(
                    child: ListTile(
                      leading: CircleAvatar(
                        backgroundColor: accent.withValues(alpha: 0.16),
                        child: Icon(Icons.folder_open_rounded,
                            color: readableAccentText(
                                accent, theme.brightness)),
                      ),
                      title: Text(
                        '已导入：$_importedFileName',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      subtitle: Text(
                        '共 ${_importedFlows.length} 条会话 · 点击筛选浏览',
                        style: const TextStyle(fontSize: 12),
                      ),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () {
                        Navigator.of(context).push(
                          qingPageRoute(
                            _FlowCollectionPage(
                              title: _importedFileName,
                              flows: _importedFlows,
                              ctrl: widget.ctrl,
                            ),
                          ),
                        );
                      },
                    ),
                  ),
                ],

                const SizedBox(height: 14),
                QingSectionHeader(
                  title: '本地历史批次 (${visible.length}/${_batches.length})',
                ),
                const SizedBox(height: 8),

                // 搜索与星标过滤栏
                QingSearchField(
                  controller: _searchCtrl,
                  hintText: '搜索批次名称或 ID…',
                  onChanged: (v) => setState(() => _searchQuery = v),
                  trailing: FilterChip(
                    label: const Text('星标', style: TextStyle(fontSize: 12)),
                    avatar: Icon(
                      _onlyStarred
                          ? Icons.star_rounded
                          : Icons.star_border_rounded,
                      size: 16,
                      color: _onlyStarred
                          ? inkOnAccent(accent)
                          : const Color(0xFFD97706),
                    ),
                    selected: _onlyStarred,
                    selectedColor: accent,
                    labelStyle: TextStyle(
                      color: _onlyStarred ? inkOnAccent(accent) : null,
                      fontWeight:
                          _onlyStarred ? FontWeight.w700 : FontWeight.w500,
                    ),
                    showCheckmark: false,
                    visualDensity: VisualDensity.compact,
                    onSelected: (v) => setState(() => _onlyStarred = v),
                  ),
                ),
                const SizedBox(height: 10),

                if (_loading)
                  const Center(
                    child: Padding(
                      padding: EdgeInsets.all(24),
                      child: CircularProgressIndicator(),
                    ),
                  )
                else if (visible.isEmpty)
                  QingEmptyState(
                    icon: Icons.history_rounded,
                    title: _batches.isEmpty ? '暂无历史批次' : '没有匹配的批次',
                    subtitle: _batches.isEmpty
                        ? '抓包后点击上方「保存快照」即可永久留档，支持重命名与星标置顶。'
                        : '请尝试清空搜索关键词或取消「星标」筛选。',
                    padding: const EdgeInsets.symmetric(
                      vertical: 28,
                      horizontal: 20,
                    ),
                  )
                else
                  ...visible.map((b) {
                    final label = _formatBatchTitle(b);
                    final ts = b.startedAt > 0 ? b.startedAt : b.endedAt;
                    final checked = _selectedIds.contains(b.id);
                    return Card(
                      margin: const EdgeInsets.only(bottom: 8),
                      child: ListTile(
                        dense: true,
                        contentPadding: const EdgeInsets.fromLTRB(8, 2, 4, 2),
                        leading: _selectMode
                            ? Checkbox(
                                value: checked,
                                onChanged: (v) => setState(() {
                                  if (v == true) {
                                    _selectedIds.add(b.id);
                                  } else {
                                    _selectedIds.remove(b.id);
                                  }
                                }),
                              )
                            : IconButton(
                                tooltip: b.star ? '取消星标' : '标星置顶',
                                icon: Icon(
                                  b.star
                                      ? Icons.star_rounded
                                      : Icons.star_border_rounded,
                                  color: b.star
                                      ? const Color(0xFFD97706)
                                      : theme.colorScheme.onSurfaceVariant,
                                ),
                                onPressed: () => _toggleStar(b),
                              ),
                        title: Text(
                          label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        subtitle: Text(
                          '${b.count} 条会话${ts > 0 ? ' · ${formatTimeHms(DateTime.fromMillisecondsSinceEpoch(ts))}' : ''} · ${b.id}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 11.5,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        onTap: () {
                          if (_selectMode) {
                            setState(() {
                              if (checked) {
                                _selectedIds.remove(b.id);
                              } else {
                                _selectedIds.add(b.id);
                              }
                            });
                          } else {
                            _openBatch(b);
                          }
                        },
                        onLongPress: () {
                          if (!_selectMode) {
                            setState(() {
                              _selectMode = true;
                              _selectedIds.add(b.id);
                            });
                          }
                        },
                        trailing: _selectMode
                            ? null
                            : PopupMenuButton<String>(
                                onSelected: (act) {
                                  if (act == 'rename') {
                                    _renameBatch(b);
                                  } else if (act == 'star') {
                                    _toggleStar(b);
                                  } else if (act == 'export') {
                                    _showExportSheet(
                                      batchId: b.id,
                                      filePrefix: 'qing_history',
                                      title: '导出批次「$label」',
                                    );
                                  } else if (act == 'delete') {
                                    _deleteBatch(b);
                                  }
                                },
                                itemBuilder: (_) => [
                                  const PopupMenuItem(
                                    value: 'rename',
                                    child: Text('重命名'),
                                  ),
                                  PopupMenuItem(
                                    value: 'star',
                                    child: Text(b.star ? '取消星标' : '标星置顶'),
                                  ),
                                  const PopupMenuItem(
                                    value: 'export',
                                    child: Text('导出 HAR / .flow'),
                                  ),
                                  const PopupMenuDivider(),
                                  const PopupMenuItem(
                                    value: 'delete',
                                    child: Text(
                                      '删除此批次',
                                      style:
                                          TextStyle(color: Color(0xFFDC2626)),
                                    ),
                                  ),
                                ],
                              ),
                      ),
                    );
                  }),
              ],
            ),
          ),
          if (_selectMode)
            QingSelectionBar(
              selectedCount: _selectedIds.length,
              totalCount: visible.length,
              onToggleSelectAll: () {
                setState(() {
                  if (_selectedIds.length >= visible.length) {
                    _selectedIds.clear();
                  } else {
                    _selectedIds
                      ..clear()
                      ..addAll(visible.map((e) => e.id));
                  }
                });
              },
              onExit: () => setState(() {
                _selectMode = false;
                _selectedIds.clear();
              }),
              actions: [
                QingSelectionAction(
                  icon: Icons.delete_outline_rounded,
                  label: '批量删除',
                  color: const Color(0xFFDC2626),
                  onTap: _deleteSelectedBatches,
                ),
              ],
            ),
        ],
      ),
    );
  }
}

class _FlowCollectionPage extends StatefulWidget {
  final String title;
  final List<FlowItem> flows;
  final CaptureController ctrl;
  final String batchId;
  final int? initialTotal;
  final bool? initialHasMore;
  final VoidCallback? onExport;

  const _FlowCollectionPage({
    required this.title,
    required this.flows,
    required this.ctrl,
    this.batchId = '',
    this.initialTotal,
    this.initialHasMore,
    this.onExport,
  });

  @override
  State<_FlowCollectionPage> createState() => _FlowCollectionPageState();
}

class _FlowCollectionPageState extends State<_FlowCollectionPage> {
  final TextEditingController _searchCtrl = TextEditingController();
  late List<FlowItem> _items;
  int _total = 0;
  bool _hasMore = false;
  bool _loadingMore = false;
  bool _serverSearching = false;
  Set<String>? _serverHitIds;
  String _query = '';
  String _filter = 'all'; // all | https | ws | json | 2xx | err | hl

  @override
  void initState() {
    super.initState();
    _items = List<FlowItem>.from(widget.flows);
    _total = widget.initialTotal ?? _items.length;
    _hasMore = widget.initialHasMore ??
        (widget.batchId.isNotEmpty && _items.length >= 250);
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadMore() async {
    if (widget.batchId.isEmpty || _loadingMore || !_hasMore) return;
    setState(() => _loadingMore = true);
    final page = await widget.ctrl.api.fetchHistoryBatchPage(
      widget.batchId,
      offset: _items.length,
      limit: 250,
    );
    if (!mounted) return;
    setState(() {
      _loadingMore = false;
      if (page != null) {
        final seen = _items.map((e) => e.id).toSet();
        for (final f in page.flows) {
          if (seen.add(f.id)) _items.add(f);
        }
        _total = page.total;
        _hasMore = page.hasMore;
      } else {
        _hasMore = false;
      }
    });
  }

  Future<void> _runDeepSearch() async {
    final q = _searchCtrl.text.trim();
    if (q.isEmpty) {
      setState(() => _serverHitIds = null);
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('请先输入搜索关键词')),
      );
      return;
    }
    if (widget.batchId.isEmpty) {
      setState(() => _serverHitIds = null);
      return;
    }
    setState(() => _serverSearching = true);
    final res = await widget.ctrl.api.searchHistoryBatch(
      widget.batchId,
      q: q,
      deep: true,
    );
    if (!mounted) return;
    setState(() {
      _serverSearching = false;
      if (res.error.isEmpty) {
        _serverHitIds = res.ids.toSet();
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('搜索失败：${res.error}')),
        );
      }
    });
  }

  Future<void> _showItemActions(FlowItem f) async {
    if (widget.batchId.isEmpty) return;
    await showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(title: '${f.method} ${f.host}', subtitle: f.path),
              const SizedBox(height: 10),
              QingHighlightPicker(
                current: f.highlight,
                onPick: (val) async {
                  Navigator.pop(ctx);
                  final ok = await widget.ctrl.api.updateHistoryFlowMeta(
                    widget.batchId,
                    f.id,
                    highlight: val,
                  );
                  if (ok && mounted) {
                    setState(() {
                      final idx = _items.indexWhere((e) => e.id == f.id);
                      if (idx >= 0) _items[idx] = _items[idx].copyWith(highlight: val);
                    });
                  }
                },
              ),
              const SizedBox(height: 8),
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.sticky_note_2_outlined, size: 20),
                title: const Text('编辑备注'),
                onTap: () async {
                  Navigator.pop(ctx);
                  final rc = TextEditingController(text: f.remark);
                  final next = await showDialog<String>(
                    context: context,
                    builder: (dctx) => AlertDialog(
                      title: const Text('历史会话备注'),
                      content: TextField(controller: rc, autofocus: true, minLines: 2, maxLines: 4),
                      actions: [
                        TextButton(onPressed: () => Navigator.pop(dctx), child: const Text('取消')),
                        FilledButton(onPressed: () => Navigator.pop(dctx, rc.text.trim()), child: const Text('保存')),
                      ],
                    ),
                  );
                  rc.dispose();
                  if (next == null || !mounted) return;
                  final ok = await widget.ctrl.api.updateHistoryFlowMeta(
                    widget.batchId,
                    f.id,
                    remark: next,
                  );
                  if (ok && mounted) {
                    setState(() {
                      final idx = _items.indexWhere((e) => e.id == f.id);
                      if (idx >= 0) _items[idx] = _items[idx].copyWith(remark: next);
                    });
                  }
                },
              ),
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.delete_outline_rounded, size: 20, color: Color(0xFFDC2626)),
                title: const Text('从批次删除', style: TextStyle(color: Color(0xFFDC2626))),
                onTap: () async {
                  Navigator.pop(ctx);
                  final ok = await showDangerConfirmDialog(
                    context,
                    title: '删除历史会话',
                    message: '确定从当前历史批次中删除此条会话吗？',
                  );
                  if (!ok || !mounted) return;
                  final deleted = await widget.ctrl.api.deleteHistoryFlow(widget.batchId, f.id);
                  if (deleted && mounted) {
                    setState(() => _items.removeWhere((e) => e.id == f.id));
                  }
                },
              ),
            ],
          ),
        ),
      ),
    );
  }

  List<FlowItem> get _filtered {
    final q = _query.trim().toLowerCase();
    return _items.where((f) {
      final okFilter = switch (_filter) {
        'https' => f.isHttps,
        'ws' => f.isWebSocket || f.isSSE,
        'json' => f.respContentType.toLowerCase().contains('json'),
        '2xx' => f.statusCode >= 200 && f.statusCode < 300,
        'err' => f.statusCode >= 400 || f.error.isNotEmpty,
        'hl' => f.highlight.trim().isNotEmpty,
        _ => true,
      };
      if (!okFilter) return false;
      if (_serverHitIds != null) return _serverHitIds!.contains(f.id);
      if (q.isEmpty) return true;
      return f.url.toLowerCase().contains(q) ||
          f.host.toLowerCase().contains(q) ||
          f.method.toLowerCase().contains(q) ||
          f.remark.toLowerCase().contains(q) ||
          '${f.statusCode}'.contains(q);
    }).toList();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _filtered;

    Widget chip(String key, String label) {
      final sel = _filter == key;
      return Padding(
        padding: const EdgeInsets.only(right: 6),
        child: ChoiceChip(
          label: Text(
            label,
            style: TextStyle(
              fontSize: 11.5,
              fontWeight: sel ? FontWeight.w700 : FontWeight.w500,
              color: sel ? inkOnAccent(accent) : null,
            ),
          ),
          selected: sel,
          selectedColor: accent,
          showCheckmark: false,
          visualDensity: VisualDensity.compact,
          onSelected: (_) => setState(() => _filter = key),
        ),
      );
    }

    return Scaffold(
      appBar: AppBar(
        title: Text(
          '${widget.title} (${list.length})',
          overflow: TextOverflow.ellipsis,
        ),
        actions: [
          if (widget.onExport != null)
            IconButton(
              tooltip: '导出归档',
              icon: const Icon(Icons.ios_share_rounded),
              onPressed: widget.onExport,
            ),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
            child: Row(
              children: [
                Expanded(
                  child: QingSearchField(
                    controller: _searchCtrl,
                    hintText: '筛选 URL、域名、状态码或备注…',
                    onChanged: (v) => setState(() {
                      _query = v;
                      if (v.isEmpty) _serverHitIds = null;
                    }),
                  ),
                ),
                if (widget.batchId.isNotEmpty) ...[
                  const SizedBox(width: 6),
                  IconButton.filledTonal(
                    tooltip: '内核深度全文搜索（含头/体）',
                    onPressed: _serverSearching ? null : _runDeepSearch,
                    icon: _serverSearching
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.manage_search_rounded, size: 19),
                  ),
                ],
              ],
            ),
          ),
          SizedBox(
            height: 40,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 3),
              children: [
                chip('all', '全部 (${_items.length})'),
                chip('https', 'HTTPS'),
                chip('ws', 'WS/SSE'),
                chip('json', 'JSON'),
                chip('2xx', '2xx'),
                chip('err', '4xx/错'),
                chip('hl', '高亮'),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: list.isEmpty
                ? const QingEmptyState(
                    icon: Icons.filter_list_off_rounded,
                    title: '没有符合条件的会话',
                    subtitle: '请调整关键词或切换上方筛选标签。',
                    padding: EdgeInsets.all(24),
                  )
                : ListView.separated(
                    itemCount: list.length + (_hasMore ? 1 : 0),
                    separatorBuilder: (_, _) => const Divider(height: 1),
                    itemBuilder: (context, i) {
                      if (i >= list.length) {
                        return Padding(
                          padding: const EdgeInsets.all(14),
                          child: Center(
                            child: FilledButton.tonal(
                              onPressed: _loadingMore ? null : _loadMore,
                              child: Text(_loadingMore
                                  ? '加载中…'
                                  : '加载更多（已载 ${_items.length}/$_total）'),
                            ),
                          ),
                        );
                      }
                      final f = list[i];
                      final mCol = methodColor(f.method);
                      final sCol = statusColor(
                        f.statusCode,
                        hasError: f.error.isNotEmpty,
                      );
                      final hlCol = flowHighlightColor(
                        f.highlight,
                        theme.brightness,
                      );
                      final strike = isFlowHighlightStrike(f.highlight);
                      final textDecor = strike
                          ? TextDecoration.lineThrough
                          : TextDecoration.none;

                      return InkWell(
                        onLongPress: () => _showItemActions(f),
                        onTap: () async {
                          FlowItem target = f;
                          if (widget.batchId.isNotEmpty) {
                            final detail = await widget.ctrl.api
                                .fetchHistoryFlowDetail(widget.batchId, f.id);
                            if (detail != null) target = detail;
                          }
                          if (!context.mounted) return;
                          Navigator.of(context).push(
                            qingPageRoute(
                              FlowDetailPage(
                                flowSummary: target,
                                ctrl: widget.ctrl,
                                preloadedFull: true,
                                historyBatchId: widget.batchId,
                              ),
                            ),
                          );
                        },
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 12,
                            vertical: 9,
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                children: [
                                  QingBadgeTag(
                                    text: f.method,
                                    color: mCol,
                                    mono: true,
                                  ),
                                  const SizedBox(width: 5),
                                  QingBadgeTag(
                                    text: f.statusCode > 0
                                        ? '${f.statusCode}'
                                        : 'ERR',
                                    color: sCol,
                                    mono: true,
                                  ),
                                  if (f.isWebSocket) ...[
                                    const SizedBox(width: 4),
                                    const QingBadgeTag(
                                      text: 'WS',
                                      color: Color(0xFF7C3AED),
                                    ),
                                  ] else if (f.isSSE) ...[
                                    const SizedBox(width: 4),
                                    const QingBadgeTag(
                                      text: 'SSE',
                                      color: Color(0xFF0D9488),
                                    ),
                                  ],
                                  const SizedBox(width: 6),
                                  Expanded(
                                    child: Text(
                                      f.host.isEmpty ? f.url : f.host,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 13,
                                        fontWeight: FontWeight.w600,
                                        color: hlCol,
                                        decoration: textDecor,
                                      ),
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                  Text(
                                    '${f.durationMs}ms',
                                    style: TextStyle(
                                      fontSize: 11,
                                      fontFamily: 'monospace',
                                      color:
                                          theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                ],
                              ),
                              const SizedBox(height: 4),
                              Row(
                                children: [
                                  Expanded(
                                    child: Text(
                                      f.path.isEmpty ? f.url : f.path,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 11.8,
                                        fontFamily: 'monospace',
                                        color: hlCol ??
                                            theme.colorScheme.onSurfaceVariant,
                                        decoration: textDecor,
                                      ),
                                    ),
                                  ),
                                  if (f.respSize > 0) ...[
                                    const SizedBox(width: 8),
                                    Text(
                                      formatBytesCompact(f.respSize),
                                      style: TextStyle(
                                        fontSize: 11,
                                        color:
                                            theme.colorScheme.onSurfaceVariant,
                                      ),
                                    ),
                                  ],
                                ],
                              ),
                              if (f.remark.isNotEmpty) ...[
                                const SizedBox(height: 4),
                                Text(
                                  '备注：${f.remark}',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 11,
                                    color: readableAccentText(
                                      accent,
                                      theme.brightness,
                                    ),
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
        ],
      ),
    );
  }
}
