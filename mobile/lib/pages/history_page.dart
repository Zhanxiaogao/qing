import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import 'flow_detail_page.dart';

/// 历史批次与 HAR 导入导出管理页（M2）：
/// - 将当前会话一键归档为历史批次
/// - 浏览/删除历史批次，查看历史会话完整详情
/// - 导出当前抓包列表或指定历史批次为 HAR 1.2 并通过系统分享 / 保存到本地
/// - 通过 Android SAF 选择 `.har` 文件导入并直接预览
class HistoryPage extends StatefulWidget {
  final CaptureController ctrl;

  const HistoryPage({super.key, required this.ctrl});

  @override
  State<HistoryPage> createState() => _HistoryPageState();
}

class _HistoryPageState extends State<HistoryPage> {
  List<HistoryBatchItem> _batches = const [];
  List<FlowItem> _importedFlows = const [];
  String _importedFileName = '';
  bool _loading = true;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _loadBatches();
  }

  Future<void> _loadBatches() async {
    setState(() => _loading = true);
    try {
      final list = await widget.ctrl.api.fetchHistoryBatches();
      if (!mounted) return;
      setState(() {
        _batches = list;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _loading = false);
    }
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

  Future<void> _importHar() async {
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
    final out = await widget.ctrl.api.importHarJson(content);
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
      _toast('导入 HAR 失败：${out.error}');
    }
  }

  Future<void> _openBatch(HistoryBatchItem batch) async {
    final full = await widget.ctrl.api.fetchHistoryBatchDetail(batch.id);
    if (!mounted) return;
    if (full == null) {
      _toast('读取批次失败');
      return;
    }
    Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => _FlowCollectionPage(
          title: full.name.isNotEmpty ? full.name : '历史批次 (${full.flows.length})',
          flows: full.flows,
          ctrl: widget.ctrl,
          batchId: full.id,
          onExportHar: () => _exportHar(
            batchId: full.id,
            filePrefix: 'qing_history',
            share: true,
          ),
        ),
      ),
    );
  }

  Future<void> _deleteBatch(HistoryBatchItem batch) async {
    final title = batch.name.isNotEmpty ? batch.name : batch.id;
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

  void _toast(String msg) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;

    return Scaffold(
      appBar: AppBar(
        title: const Text('历史记录与 HAR'),
        actions: [
          IconButton(
            tooltip: '刷新批次',
            icon: const Icon(Icons.refresh_rounded),
            onPressed: _loadBatches,
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.all(14),
        children: [
          // 1. 快捷操作卡片：归档 & HAR 导入导出
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(Icons.import_export_rounded, color: accent, size: 22),
                      const SizedBox(width: 8),
                      const Text(
                        'HAR 1.2 导入导出与快照归档',
                        style: TextStyle(
                            fontSize: 15, fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    '当前抓包列表共 ${widget.ctrl.allFlows.length} 条会话，可一键归档至本机历史库，或导出标准 HAR 1.2 分享给桌面端 qing / Chrome DevTools。',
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
                        ),
                        onPressed: _busy ? null : _saveCurrentToHistory,
                        icon: const Icon(Icons.save_outlined, size: 18),
                        label: const Text('保存当前快照',
                            style: TextStyle(fontWeight: FontWeight.w700)),
                      ),
                      FilledButton.tonalIcon(
                        onPressed: _busy || widget.ctrl.allFlows.isEmpty
                            ? null
                            : () => _exportHar(
                                  filePrefix: 'qing_capture',
                                  share: true,
                                ),
                        icon: const Icon(Icons.share_rounded, size: 18),
                        label: const Text('导出并分享 HAR'),
                      ),
                      OutlinedButton.icon(
                        onPressed: _busy || widget.ctrl.allFlows.isEmpty
                            ? null
                            : () => _exportHar(
                                  filePrefix: 'qing_capture',
                                  share: false,
                                ),
                        icon: const Icon(Icons.download_rounded, size: 18),
                        label: const Text('保存到下载目录'),
                      ),
                      OutlinedButton.icon(
                        onPressed: _busy ? null : _importHar,
                        icon: const Icon(Icons.file_open_outlined, size: 18),
                        label: const Text('导入 HAR 文件'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),

          // 2. 已导入的 HAR 预览入口
          if (_importedFlows.isNotEmpty) ...[
            const SizedBox(height: 12),
            Card(
              child: ListTile(
                leading: CircleAvatar(
                  backgroundColor: accent.withValues(alpha: 0.18),
                  child: Icon(Icons.folder_open_rounded, color: accent),
                ),
                title: Text('已导入：$_importedFileName'),
                subtitle: Text('共 ${_importedFlows.length} 条会话 · 点击查看详情'),
                trailing: const Icon(Icons.chevron_right_rounded),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute(
                      builder: (_) => _FlowCollectionPage(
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

          const SizedBox(height: 16),
          Text(
            '本地历史批次 (${_batches.length})',
            style: TextStyle(
              fontSize: 13.5,
              fontWeight: FontWeight.w700,
              color: accent,
            ),
          ),
          const SizedBox(height: 8),

          if (_loading)
            const Center(
              child: Padding(
                padding: EdgeInsets.all(24),
                child: CircularProgressIndicator(),
              ),
            )
          else if (_batches.isEmpty)
            Card(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Center(
                  child: Text(
                    '暂无已保存的历史批次。\n抓包后可点上方「保存当前快照」永久留档。',
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      fontSize: 13,
                      color: theme.colorScheme.onSurfaceVariant,
                      height: 1.5,
                    ),
                  ),
                ),
              ),
            )
          else
            ..._batches.map((b) {
              final dt = DateTime.fromMillisecondsSinceEpoch(
                b.startedAt > 0 ? b.startedAt : b.endedAt,
              );
              final label = b.name.isNotEmpty
                  ? b.name
                  : '${dt.month.toString().padLeft(2, "0")}-${dt.day.toString().padLeft(2, "0")} '
                      '${dt.hour.toString().padLeft(2, "0")}:${dt.minute.toString().padLeft(2, "0")}:${dt.second.toString().padLeft(2, "0")}';
              return Card(
                margin: const EdgeInsets.only(bottom: 8),
                child: ListTile(
                  leading: Icon(Icons.history_rounded, color: accent),
                  title: Text(label,
                      style: const TextStyle(fontWeight: FontWeight.w600)),
                  subtitle: Text('共 ${b.count} 条会话 · ID ${b.id}'),
                  onTap: () => _openBatch(b),
                  trailing: PopupMenuButton<String>(
                    onSelected: (act) {
                      if (act == 'export') {
                        _exportHar(
                          batchId: b.id,
                          filePrefix: 'qing_history',
                          share: true,
                        );
                      } else if (act == 'delete') {
                        _deleteBatch(b);
                      }
                    },
                    itemBuilder: (_) => const [
                      PopupMenuItem(value: 'export', child: Text('导出并分享 HAR')),
                      PopupMenuItem(
                        value: 'delete',
                        child: Text(
                          '删除此批次',
                          style: TextStyle(color: Color(0xFFDC2626)),
                        ),
                      ),
                    ],
                  ),
                ),
              );
            }),
        ],
      ),
    );
  }
}

class _FlowCollectionPage extends StatelessWidget {
  final String title;
  final List<FlowItem> flows;
  final CaptureController ctrl;
  final String batchId;
  final VoidCallback? onExportHar;

  const _FlowCollectionPage({
    required this.title,
    required this.flows,
    required this.ctrl,
    this.batchId = '',
    this.onExportHar,
  });

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: Text(title),
        actions: [
          if (onExportHar != null)
            IconButton(
              tooltip: '导出 HAR',
              icon: const Icon(Icons.share_rounded),
              onPressed: onExportHar,
            ),
        ],
      ),
      body: flows.isEmpty
          ? const Center(child: Text('此集合中没有会话记录'))
          : ListView.separated(
              itemCount: flows.length,
              separatorBuilder: (context, index) => const Divider(),
              itemBuilder: (context, i) {
                final f = flows[i];
                final mCol = methodColor(f.method);
                final sCol = statusColor(f.statusCode,
                    hasError: f.error.isNotEmpty);
                return ListTile(
                  dense: true,
                  title: Row(
                    children: [
                      Text(
                        f.method,
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w700,
                          color: mCol,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        f.statusCode > 0 ? '${f.statusCode}' : 'ERR',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w700,
                          color: sCol,
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          f.host,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontWeight: FontWeight.w600),
                        ),
                      ),
                    ],
                  ),
                  subtitle: Text(
                    f.path.isEmpty ? f.url : f.path,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  trailing: Text(
                    '${f.durationMs}ms',
                    style: const TextStyle(fontSize: 11.5),
                  ),
                  onTap: () async {
                    FlowItem target = f;
                    if (batchId.isNotEmpty) {
                      final detail =
                          await ctrl.api.fetchHistoryFlowDetail(batchId, f.id);
                      if (detail != null) target = detail;
                    }
                    if (!context.mounted) return;
                    Navigator.of(context).push(
                      MaterialPageRoute(
                        builder: (_) => FlowDetailPage(
                          flowSummary: target,
                          ctrl: ctrl,
                          preloadedFull: true,
                          historyBatchId: batchId,
                        ),
                      ),
                    );
                  },
                );
              },
            ),
    );
  }
}
