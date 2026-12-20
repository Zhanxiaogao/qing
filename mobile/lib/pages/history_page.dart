import 'dart:convert';
import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/history_storage_sheets.dart';
import '../widgets/qing_ui_kit.dart';
import 'flow_detail_page.dart';
import '../l10n/generated/app_localizations.dart';

/// 历史批次与 HAR / `.flow` 归档管理页：
/// - 统一展示批次数、总会话数、磁盘占用、自动保存状态、保留策略与存储目录
/// - 支持快照归档、搜索、星标置顶、重命名、左滑删除、多选批量删除与保留星标清空
/// - 导出/导入标准 HAR 1.2 或桌面端兼容 `.flow` 归档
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
  int _totalFlows = 0;
  int _retentionDays = 3;
  String _storagePath = '';
  String _effectiveStoragePath = '';
  String _internalDir = '';
  String _externalDir = '';
  bool _allFilesGranted = true;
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
      final results = await Future.wait<dynamic>([
        widget.ctrl.api.fetchHistoryOverview(),
        widget.ctrl.api.fetchProxyConfig(),
        NativeBridge.getStoragePaths(),
        widget.ctrl.api.fetchStorageStats(),
        NativeBridge.hasAllFilesAccess(),
      ]);
      if (!mounted) return;
      final ov = results[0] as HistoryOverviewData;
      final cfg = results[1] as ProxyEngineConfig?;
      final paths = results[2] as Map<String, String>;
      final st = results[3] as StorageStatsData?;
      final allFilesGranted = results[4] as bool;
      final effectiveBytes = (ov.totalBytes > 0 || ov.batches.isEmpty)
          ? ov.totalBytes
          : (st?.historyBytes ?? 0);
      setState(() {
        _batches = ov.batches;
        _totalBytes = effectiveBytes;
        _totalFlows = ov.totalFlows;
        _retentionDays = ov.retentionDays;
        _internalDir = paths['internalDir'] ?? '';
        _externalDir = paths['externalDir'] ?? '';
        _allFilesGranted = allFilesGranted;
        if (cfg != null) {
          _storagePath = cfg.storagePath;
          _effectiveStoragePath = cfg.effectiveStoragePath.isNotEmpty
              ? cfg.effectiveStoragePath
              : _parentOfHistoryDir(ov.dir);
        } else if (ov.dir.isNotEmpty) {
          _effectiveStoragePath = _parentOfHistoryDir(ov.dir);
        }
        _selectedIds.removeWhere((id) => !ov.batches.any((b) => b.id == id));
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _loading = false);
    }
  }

  String _parentOfHistoryDir(String histDir) {
    final norm =
        histDir.trim().replaceAll('\\', '/').replaceAll(RegExp(r'/+$'), '');
    if (norm.endsWith('/history')) {
      return norm.substring(0, norm.length - '/history'.length);
    }
    return histDir.trim();
  }

  int get _starredCount => _batches.where((b) => b.star).length;

  Future<void> _openRetentionPicker() async {
    final next = await showHistoryRetentionSheet(
      context,
      ctrl: widget.ctrl,
      currentDays: _retentionDays,
    );
    if (next == null || !mounted) return;
    setState(() => _retentionDays = next);
    await _loadBatches();
  }

  Future<void> _openDirectoryPicker() async {
    final res = await showStorageDirectorySheet(
      context,
      ctrl: widget.ctrl,
      currentStoragePath: _storagePath,
      effectiveStoragePath: _effectiveStoragePath,
    );
    if (res == null || !mounted) return;
    setState(() {
      _storagePath = res.storagePath;
      _effectiveStoragePath = res.effectiveStoragePath;
    });
    await _loadBatches();
  }

  Future<void> _reauthorizeStorage() async {
    final res = await NativeBridge.requestAllFilesAccess();
    if (!mounted) return;
    if (res.granted) {
      setState(() => _allFilesGranted = true);
      _toast(AppLocalizations.of(context)!.historyRegranted);
      await _loadBatches();
    } else {
      _toast(
        res.error.isNotEmpty ? res.error : AppLocalizations.of(context)!.historyRegrantStillNo,
      );
    }
  }

  Future<void> _resetStorageToDefault() async {
    final confirmed = await showResetDefaultWithoutMigrationDialog(context);
    if (!confirmed || !mounted) return;
    setState(() => _busy = true);
    final res = await widget.ctrl.api.saveStoragePath('', skipMigration: true);
    if (!mounted) return;
    setState(() => _busy = false);
    if (res.ok) {
      widget.ctrl.resetHistoryAutoSaveCache();
      setState(() {
        _storagePath = '';
        _effectiveStoragePath = res.effectiveStoragePath.isNotEmpty
            ? res.effectiveStoragePath
            : _internalDir;
      });
      _toast(AppLocalizations.of(context)!.historyStorageSwitchedBackMsg(AppLocalizations.of(context)!.historyStorageDirDefaultShort));
      await _loadBatches();
    } else {
      _toast(res.error.isNotEmpty ? res.error : AppLocalizations.of(context)!.historySwitchDefaultFail);
    }
  }

  Future<void> _openCleanupSheet() async {
    await showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) {
        final starred = _starredCount;
        return Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 18),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: AppLocalizations.of(ctx)!.historyCleanupTitle,
                subtitle:
                    AppLocalizations.of(ctx)!.historyCleanupSub(_batches.length, starred, formatBytesCompact(_totalBytes)),
              ),
              const SizedBox(height: 8),
              ListTile(
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                leading: const Icon(Icons.auto_delete_outlined),
                title: Text(AppLocalizations.of(ctx)!.historyCleanExpiredTitle),
                subtitle: Text(
                  _retentionDays <= 0
                      ? AppLocalizations.of(ctx)!.historyCleanExpiredForever
                      : AppLocalizations.of(ctx)!.historyCleanExpiredSub(formatHistoryRetentionLabel(_retentionDays)),
                ),
                onTap: () async {
                  Navigator.pop(ctx);
                  final n = await widget.ctrl.api.purgeExpiredHistory();
                  if (!mounted) return;
                  if (n != null && n > 0) {
                    widget.ctrl.resetHistoryAutoSaveCache();
                  }
                  _toast(n != null ? AppLocalizations.of(context)!.historyCleanedCount(n) : AppLocalizations.of(context)!.historyCleanFail);
                  await _loadBatches();
                },
              ),
              const SizedBox(height: 4),
              ListTile(
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                leading: const Icon(
                  Icons.delete_forever_outlined,
                  color: Color(0xFFDC2626),
                ),
                title: Text(
                  AppLocalizations.of(ctx)!.historyStorageClearTitle,
                  style: TextStyle(color: Color(0xFFDC2626)),
                ),
                subtitle: Text(AppLocalizations.of(ctx)!.historyClearSub),
                enabled: _batches.isNotEmpty,
                onTap: () async {
                  Navigator.pop(ctx);
                  final keepStar = await showClearHistoryConfirmDialog(
                    context,
                    totalCount: _batches.length,
                    starredCount: starred,
                  );
                  if (keepStar == null || !mounted) return;
                  final res = await widget.ctrl.api
                      .clearAllHistoryDetailed(keepStar: keepStar);
                  if (!mounted) return;
                  if (res.ok) {
                    widget.ctrl.resetHistoryAutoSaveCache();
                    _toast(
                      keepStar && starred > 0
                          ? AppLocalizations.of(context)!.historyClearedKeepStar(res.removed, starred)
                          : AppLocalizations.of(context)!.historyClearedAll(res.removed),
                    );
                    await _loadBatches();
                  } else {
                    _toast(AppLocalizations.of(context)!.historyClearFail(res.error.isEmpty ? AppLocalizations.of(context)!.historyUnknownError : res.error));
                  }
                },
              ),
            ],
          ),
        );
      },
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
    if (ts <= 0) return AppLocalizations.of(context)!.historyBatchFallback(b.id);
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
      _toast(AppLocalizations.of(context)!.historyNoFinishedFlows);
      return;
    }
    setState(() => _busy = true);
    final res = await widget.ctrl.api.saveHistorySnapshot(ids);
    if (!mounted) return;
    setState(() => _busy = false);
    if (res['ok'] == true) {
      _toast(AppLocalizations.of(context)!.historySavedSnapshot('${res['added'] ?? ids.length}'));
      await _loadBatches();
    } else {
      _toast(AppLocalizations.of(context)!.historySaveSnapshotFail('${res['error'] ?? AppLocalizations.of(context)!.historyUnknownError}'));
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
      _toast(AppLocalizations.of(context)!.historyExportHarEmpty);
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
          ? AppLocalizations.of(context)!.historyHarShared
          : AppLocalizations.of(context)!.historyHarSavedTo(savedPath.isEmpty ? 'Download/Qing' : savedPath));
    } else {
      _toast(AppLocalizations.of(context)!.historySaveShareFail('${res['error'] ?? AppLocalizations.of(context)!.historyUnknownError}'));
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
      _toast(AppLocalizations.of(context)!.historyExportFlowEmpty);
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
          ? AppLocalizations.of(context)!.historyFlowShared
          : AppLocalizations.of(context)!.historyFlowSavedTo(savedPath.isEmpty ? 'Download/Qing' : savedPath));
    } else {
      _toast(AppLocalizations.of(context)!.historySaveShareFail('${res['error'] ?? AppLocalizations.of(context)!.historyUnknownError}'));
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
                subtitle: AppLocalizations.of(ctx)!.historyExportSheetSub,
              ),
              const SizedBox(height: 10),
              ListTile(
                leading: const Icon(Icons.share_rounded),
                title: Text(AppLocalizations.of(ctx)!.historyExportShareHar),
                subtitle: Text(AppLocalizations.of(ctx)!.historyExportShareHarSub),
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
                title: Text(AppLocalizations.of(ctx)!.historySaveHarLocal),
                subtitle: Text(AppLocalizations.of(ctx)!.historySaveHarLocalSub),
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
                title: Text(AppLocalizations.of(ctx)!.historyExportShareFlow),
                subtitle: Text(AppLocalizations.of(ctx)!.historyExportShareFlowSub),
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
                title: Text(AppLocalizations.of(ctx)!.historySaveFlowLocal),
                subtitle: Text(AppLocalizations.of(ctx)!.historySaveFlowLocalSub),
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
        _toast(AppLocalizations.of(context)!.historyReadFileFail('${picked['error'] ?? AppLocalizations.of(context)!.historyNoFileSelected}'));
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
      _toast(AppLocalizations.of(context)!.historyParsedFile(name, out.flows.length));
    } else {
      _toast(AppLocalizations.of(context)!.commonImportFailedErr(out.error));
    }
  }

  Future<void> _toggleStar(HistoryBatchItem b) async {
    final ok = await widget.ctrl.api.starHistoryBatch(b.id, !b.star);
    if (!mounted) return;
    if (ok) {
      await _loadBatches();
    } else {
      _toast(AppLocalizations.of(context)!.historyStarUpdateFail);
    }
  }

  Future<void> _renameBatch(HistoryBatchItem b) async {
    final ctrl = TextEditingController(text: _formatBatchTitle(b));
    final next = await showDialog<String>(
      context: context,
      builder: (ctx) {
        final accent = Theme.of(ctx).colorScheme.primary;
        return AlertDialog(
          title: Text(
            AppLocalizations.of(ctx)!.historyRenameTitle,
            style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
          ),
          content: TextField(
            controller: ctrl,
            autofocus: true,
            decoration: InputDecoration(
              labelText: AppLocalizations.of(ctx)!.historyBatchNameLabel,
              border: OutlineInputBorder(),
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: Text(AppLocalizations.of(ctx)!.commonCancel),
            ),
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: accent,
                foregroundColor: inkOnAccent(accent),
              ),
              onPressed: () => Navigator.pop(ctx, ctrl.text.trim()),
              child: Text(AppLocalizations.of(ctx)!.commonSave),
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
      _toast(AppLocalizations.of(context)!.historyRenamedTo(next));
      await _loadBatches();
    } else {
      _toast(AppLocalizations.of(context)!.historyRenameFail);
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
      _toast(AppLocalizations.of(context)!.historyReadBatchFail);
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
            title: AppLocalizations.of(context)!.historyExportBatchTitle,
          ),
        ),
      ),
    );
  }

  String _formatBatchTime(HistoryBatchItem b) {
    final ts = b.startedAt > 0 ? b.startedAt : b.endedAt;
    if (ts <= 0) return '';
    final dt = DateTime.fromMillisecondsSinceEpoch(ts);
    return '${dt.month.toString().padLeft(2, "0")}-${dt.day.toString().padLeft(2, "0")} '
        '${dt.hour.toString().padLeft(2, "0")}:${dt.minute.toString().padLeft(2, "0")}:${dt.second.toString().padLeft(2, "0")}';
  }

  String _formatDurationCompact(HistoryBatchItem b) {
    if (b.startedAt <= 0 || b.endedAt <= b.startedAt) return '';
    final sec = ((b.endedAt - b.startedAt) / 1000).round();
    if (sec <= 0) return '';
    if (sec >= 3600) {
      final h = sec ~/ 3600;
      final m = (sec % 3600) ~/ 60;
      return m > 0 ? '${h}h${m}m' : '${h}h';
    }
    if (sec >= 60) {
      final m = sec ~/ 60;
      final s = sec % 60;
      return s > 0 ? '${m}m${s}s' : '${m}m';
    }
    return '${sec}s';
  }

  (String label, Color color)? _batchReasonBadge(String reason) {
    final r = reason.trim();
    if (r.isEmpty) return null;
    if (r == '自动保存' || r == 'auto') { // i18n-ignore: legacy reason key
      return (AppLocalizations.of(context)!.historyTagAuto, const Color(0xFF0EA5E9));
    }
    if (r == '停止抓包') { // i18n-ignore: legacy reason key
      return (AppLocalizations.of(context)!.historyTagCapture, const Color(0xFF10B981));
    }
    if (r == 'manual' || r == '手动快照' || r == '手动收藏') { // i18n-ignore: legacy reason key
      return (AppLocalizations.of(context)!.historyTagSnapshot, const Color(0xFF8B5CF6));
    }
    if (r.length <= 4) {
      return (r, const Color(0xFF64748B));
    }
    return null;
  }

  Future<void> _deleteBatch(HistoryBatchItem batch) async {
    final ok = await _confirmAndDeleteBatch(batch);
    if (ok) await _loadBatches();
  }

  Future<bool> _confirmAndDeleteBatch(HistoryBatchItem batch) async {
    final title = _formatBatchTitle(batch);
    final confirmed = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.historyDeleteBatchTitle,
      message: AppLocalizations.of(context)!.historyDeleteBatchMsg(title, batch.count),
    );
    if (!confirmed || !mounted) return false;
    final ok = await widget.ctrl.api.deleteHistoryBatch(batch.id);
    if (!mounted) return false;
    if (ok) {
      widget.ctrl.resetHistoryAutoSaveCache();
      _toast(AppLocalizations.of(context)!.historyDeletedBatch);
      return true;
    }
    _toast(AppLocalizations.of(context)!.historyDeleteFail);
    return false;
  }

  Future<void> _deleteSelectedBatches() async {
    if (_selectedIds.isEmpty) return;
    final ids = _selectedIds.toList();
    final confirmed = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.historyBatchDeleteTitle,
      message: AppLocalizations.of(context)!.historyBatchDeleteMsg(ids.length),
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
    if (deleted > 0) {
      widget.ctrl.resetHistoryAutoSaveCache();
    }
    setState(() {
      _busy = false;
      _selectMode = false;
      _selectedIds.clear();
    });
    _toast(AppLocalizations.of(context)!.historyDeletedCount(deleted));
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
    final isCollab = widget.ctrl.prefs.mode == 'collaborative';
    final coreReady = widget.ctrl.status.coreRunning;
    final locationLabel = friendlyStorageLocationLabel(
      _effectiveStoragePath,
      internalDir: _internalDir,
      externalDir: _externalDir,
    );
    final permissionRevoked = coreReady &&
        _effectiveStoragePath.isNotEmpty &&
        !isAppOwnedStoragePath(
          _effectiveStoragePath,
          internalDir: _internalDir,
          externalDir: _externalDir,
        ) &&
        !_allFilesGranted;
    final displayFlows = _totalFlows > 0
        ? _totalFlows
        : _batches.fold<int>(0, (sum, b) => sum + b.count);

    return Scaffold(
      appBar: AppBar(
        title: Text(_selectMode ? AppLocalizations.of(context)!.commonSelectedCount(_selectedIds.length) : AppLocalizations.of(context)!.historyTitle),
        actions: [
          if (_batches.isNotEmpty)
            IconButton(
              tooltip: _selectMode ? AppLocalizations.of(context)!.historyExitSelectTip : AppLocalizations.of(context)!.historyBatchManageTip,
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
            tooltip: AppLocalizations.of(context)!.historyRefreshBatchesTip,
            icon: const Icon(Icons.refresh_rounded),
            onPressed: coreReady ? _loadBatches : null,
          ),
        ],
      ),
      body: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(14, 10, 14, 24),
              children: [
                // 协同 / 内核状态提示条
                if (!coreReady) ...[
                  _HistoryNoticeBanner(
                    icon: Icons.info_outline_rounded,
                    color: const Color(0xFFD97706),
                    text: AppLocalizations.of(context)!.historyCoreStoppedNotice,
                  ),
                  const SizedBox(height: 10),
                ] else if (isCollab) ...[
                  _HistoryNoticeBanner(
                    icon: Icons.phone_android_rounded,
                    color: const Color(0xFF0284C7),
                    text: AppLocalizations.of(context)!.historyCollabNotice,
                  ),
                  const SizedBox(height: 10),
                ],
                if (permissionRevoked) ...[
                  Container(
                    width: double.infinity,
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: const Color(0xFFD97706).withValues(alpha: 0.11),
                      borderRadius: BorderRadius.circular(14),
                      border: Border.all(
                        color: const Color(0xFFD97706).withValues(alpha: 0.35),
                      ),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(
                              Icons.warning_amber_rounded,
                              size: 17,
                              color: Color(0xFFD97706),
                            ),
                            SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                AppLocalizations.of(context)!.historyStorageLostTitle,
                                style: TextStyle(
                                  fontSize: 13.2,
                                  fontWeight: FontWeight.w700,
                                  color: Color(0xFFB45309),
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 4),
                        Text(
                          AppLocalizations.of(context)!.historyStorageLostSub,
                          style: TextStyle(
                            fontSize: 12,
                            height: 1.38,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 9),
                        Wrap(
                          spacing: 8,
                          runSpacing: 6,
                          children: [
                            FilledButton.tonal(
                              style: FilledButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 12),
                              ),
                              onPressed: _busy ? null : _reauthorizeStorage,
                              child: Text(
                                AppLocalizations.of(context)!.historyStorageRegrantBtn,
                                style: TextStyle(fontSize: 12.2),
                              ),
                            ),
                            OutlinedButton(
                              style: OutlinedButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 12),
                              ),
                              onPressed: _busy ? null : _resetStorageToDefault,
                              child: Text(
                                AppLocalizations.of(context)!.historyStorageSwitchDefaultBtn,
                                style: TextStyle(fontSize: 12.2),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 10),
                ],

                // 1. 统计与策略概览卡
                Card(
                  margin: EdgeInsets.zero,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(16),
                    side: BorderSide(
                      color: theme.colorScheme.outlineVariant
                          .withValues(alpha: 0.55),
                    ),
                  ),
                  child: Column(
                    children: [
                      Padding(
                        padding: const EdgeInsets.fromLTRB(12, 14, 12, 12),
                        child: Row(
                          children: [
                            Expanded(
                              child: _OverviewStatCell(
                                label: AppLocalizations.of(context)!.historyMetricBatches,
                                value: '${_batches.length}',
                                accent: accent,
                              ),
                            ),
                            Container(
                              width: 1,
                              height: 30,
                              color: theme.colorScheme.outlineVariant
                                  .withValues(alpha: 0.55),
                            ),
                            Expanded(
                              child: _OverviewStatCell(
                                label: AppLocalizations.of(context)!.historyMetricFlows,
                                value: '$displayFlows',
                                accent: accent,
                              ),
                            ),
                            Container(
                              width: 1,
                              height: 30,
                              color: theme.colorScheme.outlineVariant
                                  .withValues(alpha: 0.55),
                            ),
                            Expanded(
                              child: _OverviewStatCell(
                                label: AppLocalizations.of(context)!.historyMetricDisk,
                                value: formatBytesCompact(_totalBytes),
                                accent: accent,
                              ),
                            ),
                          ],
                        ),
                      ),
                      const Divider(height: 1),
                      _OverviewSettingRow(
                        icon: Icons.schedule_rounded,
                        title: AppLocalizations.of(context)!.historyRetentionTitle,
                        value: formatHistoryRetentionLabel(_retentionDays),
                        enabled: coreReady && !_busy,
                        onTap: _openRetentionPicker,
                      ),
                      const Divider(height: 1, indent: 46),
                      ListenableBuilder(
                        listenable: widget.ctrl.statusVersion,
                        builder: (context, _) {
                          return Padding(
                            padding: const EdgeInsets.fromLTRB(14, 4, 8, 4),
                            child: Row(
                              children: [
                                Icon(
                                  Icons.auto_mode_rounded,
                                  size: 19,
                                  color: theme.colorScheme.onSurfaceVariant,
                                ),
                                const SizedBox(width: 12),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        AppLocalizations.of(context)!.historyAutoSaveTitle,
                                        style: TextStyle(
                                          fontSize: 13.5,
                                          fontWeight: FontWeight.w600,
                                        ),
                                      ),
                                      Text(
                                        AppLocalizations.of(context)!.historyAutoSaveSub,
                                        style: TextStyle(
                                          fontSize: 11.2,
                                          color: theme
                                              .colorScheme.onSurfaceVariant,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                                Switch(
                                  value: widget.ctrl.autoSaveHistory,
                                  onChanged: (v) =>
                                      widget.ctrl.setAutoSaveHistory(v),
                                ),
                              ],
                            ),
                          );
                        },
                      ),
                      const Divider(height: 1, indent: 46),
                      _OverviewSettingRow(
                        icon: Icons.folder_outlined,
                        title: AppLocalizations.of(context)!.historyStorageDirTitle(locationLabel),
                        subtitle: _effectiveStoragePath.isNotEmpty
                            ? _effectiveStoragePath
                            : AppLocalizations.of(context)!.historyStorageDirTap,
                        enabled: coreReady && !_busy,
                        onTap: _openDirectoryPicker,
                      ),
                    ],
                  ),
                ),

                const SizedBox(height: 12),

                // 2. 整齐等宽快捷操作栏
                Row(
                  children: [
                    Expanded(
                      child: _QuickActionTile(
                        icon: Icons.save_outlined,
                        label: AppLocalizations.of(context)!.historyActionSnapshot,
                        primary: true,
                        accent: accent,
                        enabled: coreReady && !_busy,
                        onTap: _saveCurrentToHistory,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _QuickActionTile(
                        icon: Icons.ios_share_rounded,
                        label: AppLocalizations.of(context)!.historyActionExport,
                        accent: accent,
                        enabled: coreReady &&
                            !_busy &&
                            widget.ctrl.allFlows.isNotEmpty,
                        onTap: () => _showExportSheet(
                          filePrefix: 'qing_capture',
                          title: AppLocalizations.of(context)!.historyExportCurrentTip,
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _QuickActionTile(
                        icon: Icons.file_open_outlined,
                        label: AppLocalizations.of(context)!.historyActionImport,
                        accent: accent,
                        enabled: coreReady && !_busy,
                        onTap: _importArchiveFile,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _QuickActionTile(
                        icon: Icons.cleaning_services_outlined,
                        label: AppLocalizations.of(context)!.historyActionCleanup,
                        accent: accent,
                        enabled: coreReady && !_busy,
                        onTap: _openCleanupSheet,
                      ),
                    ),
                  ],
                ),

                // 3. 已导入归档预览入口
                if (_importedFlows.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  Card(
                    margin: EdgeInsets.zero,
                    child: ListTile(
                      leading: CircleAvatar(
                        backgroundColor: accent.withValues(alpha: 0.16),
                        child: Icon(
                          Icons.folder_open_rounded,
                          color: readableAccentText(accent, theme.brightness),
                        ),
                      ),
                      title: Text(
                        AppLocalizations.of(context)!.historyImportedTitle(_importedFileName),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      subtitle: Text(
                        AppLocalizations.of(context)!.historyImportedSub(_importedFlows.length),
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

                const SizedBox(height: 16),
                QingSectionHeader(
                  title: AppLocalizations.of(context)!.historySecLocalBatches,
                  trailing: Text(
                    '${visible.length} / ${_batches.length}',
                    style: TextStyle(
                      fontSize: 12,
                      fontFamily: 'monospace',
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
                const SizedBox(height: 8),

                // 搜索与星标过滤栏
                QingSearchField(
                  controller: _searchCtrl,
                  hintText: AppLocalizations.of(context)!.historySearchBatchHint,
                  onChanged: (v) => setState(() => _searchQuery = v),
                  trailing: FilterChip(
                    label: Text(AppLocalizations.of(context)!.historyStarChip, style: const TextStyle(fontSize: 12)),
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
                      fontWeight: FontWeight.w600,
                    ),
                    showCheckmark: false,
                    chipAnimationStyle: kQingChipNoJumpAnimation,
                    visualDensity: VisualDensity.compact,
                    onSelected: (v) => setState(() => _onlyStarred = v),
                  ),
                ),
                const SizedBox(height: 10),

                if (_loading)
                  const Center(
                    child: Padding(
                      padding: EdgeInsets.all(28),
                      child: CircularProgressIndicator(),
                    ),
                  )
                else if (visible.isEmpty)
                  QingEmptyState(
                    icon: Icons.history_rounded,
                    title: _batches.isEmpty ? AppLocalizations.of(context)!.historyEmptyBatchesTitle : AppLocalizations.of(context)!.historyNoMatchBatchesTitle,
                    subtitle: _batches.isEmpty
                        ? AppLocalizations.of(context)!.historyEmptyBatchesSub
                        : AppLocalizations.of(context)!.historyNoMatchBatchesSub,
                    padding: const EdgeInsets.symmetric(
                      vertical: 30,
                      horizontal: 20,
                    ),
                  )
                else
                  ...visible.map((b) {
                    final label = _formatBatchTitle(b);
                    final timeText = _formatBatchTime(b);
                    final durText = _formatDurationCompact(b);
                    final badge = _batchReasonBadge(b.reason);
                    final checked = _selectedIds.contains(b.id);
                    final metaParts = <String>[
                      AppLocalizations.of(context)!.historyCountItems(b.count),
                      if (durText.isNotEmpty) durText,
                      if (timeText.isNotEmpty && timeText != label) timeText,
                    ];

                    final card = Card(
                      margin: EdgeInsets.zero,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(14),
                        side: BorderSide(
                          color: checked
                              ? accent.withValues(alpha: 0.72)
                              : theme.colorScheme.outlineVariant
                                  .withValues(alpha: 0.45),
                        ),
                      ),
                      child: InkWell(
                        borderRadius: BorderRadius.circular(14),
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
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(4, 6, 2, 6),
                          child: Row(
                            children: [
                              if (_selectMode)
                                Checkbox(
                                  value: checked,
                                  onChanged: (v) => setState(() {
                                    if (v == true) {
                                      _selectedIds.add(b.id);
                                    } else {
                                      _selectedIds.remove(b.id);
                                    }
                                  }),
                                )
                              else
                                IconButton(
                                  tooltip: b.star ? AppLocalizations.of(context)!.historyUnstarTip : AppLocalizations.of(context)!.historyStarTip,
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
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        Flexible(
                                          child: Text(
                                            label,
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: const TextStyle(
                                              fontSize: 13.8,
                                              fontWeight: FontWeight.w600,
                                            ),
                                          ),
                                        ),
                                        if (badge != null) ...[
                                          const SizedBox(width: 6),
                                          QingBadgeTag(
                                            text: badge.$1,
                                            color: badge.$2,
                                          ),
                                        ],
                                      ],
                                    ),
                                    const SizedBox(height: 3),
                                    Text(
                                      metaParts.join(' · '),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 11.5,
                                        color:
                                            theme.colorScheme.onSurfaceVariant,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              if (!_selectMode)
                                PopupMenuButton<String>(
                                  onSelected: (act) {
                                    if (act == 'rename') {
                                      _renameBatch(b);
                                    } else if (act == 'star') {
                                      _toggleStar(b);
                                    } else if (act == 'export') {
                                      _showExportSheet(
                                        batchId: b.id,
                                        filePrefix: 'qing_history',
                                        title: AppLocalizations.of(context)!.historyExportBatchNamed(label),
                                      );
                                    } else if (act == 'delete') {
                                      _deleteBatch(b);
                                    }
                                  },
                                  itemBuilder: (_) => [
                                    PopupMenuItem(
                                      value: 'rename',
                                      child: Text(AppLocalizations.of(context)!.historyMenuRename),
                                    ),
                                    PopupMenuItem(
                                      value: 'star',
                                      child: Text(b.star ? AppLocalizations.of(context)!.historyUnstarTip : AppLocalizations.of(context)!.historyStarTip),
                                    ),
                                    PopupMenuItem(
                                      value: 'export',
                                      child: Text(AppLocalizations.of(context)!.historyMenuExportBoth),
                                    ),
                                    const PopupMenuDivider(),
                                    PopupMenuItem(
                                      value: 'delete',
                                      child: Text(
                                        AppLocalizations.of(context)!.historyMenuDeleteBatch,
                                        style:
                                            TextStyle(color: Color(0xFFDC2626)),
                                      ),
                                    ),
                                  ],
                                ),
                            ],
                          ),
                        ),
                      ),
                    );

                    return Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Dismissible(
                        key: ValueKey('hist_batch_${b.id}'),
                        direction: _selectMode
                            ? DismissDirection.none
                            : DismissDirection.endToStart,
                        background: Container(
                          alignment: Alignment.centerRight,
                          padding: const EdgeInsets.only(right: 18),
                          decoration: BoxDecoration(
                            color: const Color(0xFFDC2626),
                            borderRadius: BorderRadius.circular(14),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                Icons.delete_outline_rounded,
                                color: Colors.white,
                                size: 20,
                              ),
                              SizedBox(width: 4),
                              Text(
                                AppLocalizations.of(context)!.commonDelete,
                                style: TextStyle(
                                  color: Colors.white,
                                  fontSize: 13,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ],
                          ),
                        ),
                        confirmDismiss: (_) => _confirmAndDeleteBatch(b),
                        onDismissed: (_) {
                          setState(() {
                            _batches = _batches
                                .where((item) => item.id != b.id)
                                .toList();
                            _selectedIds.remove(b.id);
                          });
                          _loadBatches();
                        },
                        child: card,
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
                  label: AppLocalizations.of(context)!.historyBatchDeleteBtn,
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

class _HistoryNoticeBanner extends StatelessWidget {
  final IconData icon;
  final Color color;
  final String text;

  const _HistoryNoticeBanner({
    required this.icon,
    required this.color,
    required this.text,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.11),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.30)),
      ),
      child: Row(
        children: [
          Icon(icon, size: 17, color: color),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: color,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _OverviewStatCell extends StatelessWidget {
  final String label;
  final String value;
  final Color accent;

  const _OverviewStatCell({
    required this.label,
    required this.value,
    required this.accent,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          value,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            fontSize: 17,
            fontWeight: FontWeight.w800,
            color: readableAccentText(accent, theme.brightness),
          ),
        ),
        const SizedBox(height: 2),
        Text(
          label,
          style: TextStyle(
            fontSize: 11.5,
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _OverviewSettingRow extends StatelessWidget {
  final IconData icon;
  final String title;
  final String? value;
  final String? subtitle;
  final bool enabled;
  final VoidCallback onTap;

  const _OverviewSettingRow({
    required this.icon,
    required this.title,
    this.value,
    this.subtitle,
    required this.enabled,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return InkWell(
      onTap: enabled ? onTap : null,
      child: Opacity(
        opacity: enabled ? 1.0 : 0.5,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
          child: Row(
            children: [
              Icon(icon, size: 19, color: theme.colorScheme.onSurfaceVariant),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 13.5,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    if (subtitle != null) ...[
                      const SizedBox(height: 2),
                      Text(
                        subtitle!,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 11.2,
                          fontFamily: 'monospace',
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              if (value != null) ...[
                const SizedBox(width: 8),
                Text(
                  value!,
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
              const SizedBox(width: 2),
              Icon(
                Icons.chevron_right_rounded,
                size: 19,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _QuickActionTile extends StatelessWidget {
  final IconData icon;
  final String label;
  final bool primary;
  final Color accent;
  final bool enabled;
  final VoidCallback onTap;

  const _QuickActionTile({
    required this.icon,
    required this.label,
    this.primary = false,
    required this.accent,
    required this.enabled,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final bg = primary
        ? accent
        : theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.58);
    final fg = primary ? inkOnAccent(accent) : theme.colorScheme.onSurface;
    return Opacity(
      opacity: enabled ? 1.0 : 0.45,
      child: Material(
        color: bg,
        borderRadius: BorderRadius.circular(13),
        child: InkWell(
          borderRadius: BorderRadius.circular(13),
          onTap: enabled ? onTap : null,
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 11, horizontal: 4),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon, size: 19, color: fg),
                const SizedBox(height: 4),
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 11.8,
                    fontWeight: FontWeight.w700,
                    color: fg,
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
        SnackBar(content: Text(AppLocalizations.of(context)!.historySearchEmptyWarn)),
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
          SnackBar(content: Text(AppLocalizations.of(context)!.historySearchFail(res.error))),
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
                title: Text(AppLocalizations.of(context)!.historyEditRemarkTitle),
                onTap: () async {
                  Navigator.pop(ctx);
                  final rc = TextEditingController(text: f.remark);
                  final next = await showDialog<String>(
                    context: context,
                    builder: (dctx) => AlertDialog(
                      title: Text(AppLocalizations.of(dctx)!.historyFlowRemarkLabel),
                      content: TextField(controller: rc, autofocus: true, minLines: 2, maxLines: 4),
                      actions: [
                        TextButton(onPressed: () => Navigator.pop(dctx), child: Text(AppLocalizations.of(dctx)!.commonCancel)),
                        FilledButton(onPressed: () => Navigator.pop(dctx, rc.text.trim()), child: Text(AppLocalizations.of(dctx)!.commonSave)),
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
                title: Text(AppLocalizations.of(context)!.historyDeleteFromBatch, style: const TextStyle(color: Color(0xFFDC2626))),
                onTap: () async {
                  Navigator.pop(ctx);
                  final ok = await showDangerConfirmDialog(
                    context,
                    title: AppLocalizations.of(context)!.historyDeleteFlowTitle,
                    message: AppLocalizations.of(context)!.historyDeleteFlowMsg,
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
              fontWeight: FontWeight.w600,
              color: sel ? inkOnAccent(accent) : null,
            ),
          ),
          selected: sel,
          selectedColor: accent,
          showCheckmark: false,
          chipAnimationStyle: kQingChipNoJumpAnimation,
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
              tooltip: AppLocalizations.of(context)!.historyExportArchiveTip,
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
                    hintText: AppLocalizations.of(context)!.historyFilterFlowsHint,
                    onChanged: (v) => setState(() {
                      _query = v;
                      if (v.isEmpty) _serverHitIds = null;
                    }),
                  ),
                ),
                if (widget.batchId.isNotEmpty) ...[
                  const SizedBox(width: 6),
                  IconButton.filledTonal(
                    tooltip: AppLocalizations.of(context)!.historyDeepSearchTip,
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
                chip('all', AppLocalizations.of(context)!.commonAllCount(_items.length)),
                chip('https', 'HTTPS'),
                chip('ws', 'WS/SSE'),
                chip('json', 'JSON'),
                chip('2xx', '2xx'),
                chip('err', AppLocalizations.of(context)!.historyChipErr),
                chip('hl', AppLocalizations.of(context)!.historyChipHl),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: list.isEmpty
                ? QingEmptyState(
                    icon: Icons.filter_list_off_rounded,
                    title: AppLocalizations.of(context)!.historyNoFlowMatchTitle,
                    subtitle: AppLocalizations.of(context)!.historyNoFlowMatchSub,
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
                                  ? AppLocalizations.of(context)!.historyLoading
                                  : AppLocalizations.of(context)!.historyLoadMore(_items.length, _total)),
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
                                  AppLocalizations.of(context)!.historyRemarkPrefix(f.remark),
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
