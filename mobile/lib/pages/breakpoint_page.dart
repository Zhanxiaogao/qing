import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'package:flutter/material.dart';
import '../core/code_generator.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 断点拦截与实时执行器页面（与桌面端对齐）：
/// - Tab 1「挂起队列」：结构化 Query / Headers / 表单（含表单内嵌 JSON 格式化弹窗）与原始文本切换、
///   本地文件替换正文、全部放行/中止批量操作、+60s 延长
/// - Tab 2「断点规则」：实时搜索、文件夹分组与整组启停、多选批量管理、重命名/复制/排序/移动、`.config` 导入导出
class BreakpointPage extends StatefulWidget {
  final CaptureController ctrl;
  final int initialTab; // 0 = 挂起队列, 1 = 断点规则
  final FlowItem? prefillFlow;

  const BreakpointPage({
    super.key,
    required this.ctrl,
    this.initialTab = 0,
    this.prefillFlow,
  });

  @override
  State<BreakpointPage> createState() => _BreakpointPageState();
}

class _BreakpointPageState extends State<BreakpointPage>
    with SingleTickerProviderStateMixin {
  late final TabController _tabCtrl;
  final TextEditingController _searchCtrl = TextEditingController();

  BreakpointStoreData _store = BreakpointStoreData();
  List<PendingBreakpointItem> _pending = [];
  List<BreakpointResolutionItem> _resolved = [];
  bool _showResolved = false;
  int _timeoutSec = 0; // 0 = 默认 60s
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;
  Timer? _pollTimer;

  String _selectedFolder = '__ALL__';
  String _searchQuery = '';
  bool _selectMode = false;
  final Set<String> _selectedIds = <String>{};
  bool _prefillHandled = false;

  @override
  void initState() {
    super.initState();
    _tabCtrl = TabController(
      length: 2,
      vsync: this,
      initialIndex: widget.prefillFlow != null ? 1 : widget.initialTab,
    );
    _tabCtrl.addListener(() {
      if (_tabCtrl.index == 0 && _selectMode) {
        _selectMode = false;
        _selectedIds.clear();
      }
      if (mounted) setState(() {});
    });
    _loadAll();
    _pollTimer = Timer.periodic(
      const Duration(milliseconds: 900),
      (_) => _refreshPending(),
    );
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    _searchCtrl.dispose();
    _tabCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _loadAll() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final st = await widget.ctrl.rulesApi.fetchBreakpointsOrNull();
      if (!mounted) return;
      if (st == null) {
        setState(() {
          _loading = false;
          _loaded = false;
          _loadError = LocaleController.currentL10n.breakpointLoadErrLock;
        });
        return;
      }
      List<PendingBreakpointItem> pend = const [];
      int timeoutSec = 0;
      try {
        final (pendList, resList) =
            await widget.ctrl.rulesApi.fetchPendingWithResolved();
        pend = pendList;
        if (mounted) _resolved = resList;
      } catch (_) {}
      try {
        timeoutSec = await widget.ctrl.rulesApi.fetchBreakpointTimeout();
      } catch (_) {}
      if (!mounted) return;
      setState(() {
        _store = st;
        _pending = pend;
        _timeoutSec = timeoutSec;
        _loaded = true;
        _loadError = null;
        if (_selectedFolder != '__ALL__' &&
            _selectedFolder.isNotEmpty &&
            !_store.folders.contains(_selectedFolder)) {
          _selectedFolder = '__ALL__';
        }
        _selectedIds.removeWhere((id) => !_store.items.any((r) => r.id == id));
        _loading = false;
      });
      if (!_prefillHandled && widget.prefillFlow != null && mounted) {
        _prefillHandled = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _openRuleEditor(prefill: widget.prefillFlow);
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = LocaleController.currentL10n.breakpointLoadErrEx('$e');
      });
    }
  }

  Future<void> _refreshPending() async {
    try {
      final (pend, res) = await widget.ctrl.rulesApi.fetchPendingWithResolved();
      if (!mounted) return;
      setState(() {
        _pending = pend;
        _resolved = res;
      });
      widget.ctrl.pendingBreakpointCount = pend.length;
    } catch (_) {}
  }

  Future<bool> _saveStore() async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.breakpointSaveBlocked);
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveBreakpoints(_store);
    if (!mounted) return err == null;
    if (err != null) {
      _snack(LocaleController.currentL10n.breakpointSaveErr(err));
      return false;
    }
    return true;
  }

  // ---- 导入 / 导出 (.config) ----

  Future<void> _exportRules({Set<String>? onlyIds}) async {
    if (!_loaded) return;
    final jsonStr = exportBreakpointsConfigJson(
      folders: _store.folders,
      items: _store.items,
      selectedIds: onlyIds,
    );
    final count = onlyIds != null && onlyIds.isNotEmpty
        ? _store.items.where((r) => onlyIds.contains(r.id)).length
        : _store.items.length;
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing-breakpoints.config',
      content: jsonStr,
      share: true,
    );
    if (!mounted) return;
    _snack(
      res['ok'] == true
          ? LocaleController.currentL10n.breakpointExportedCount(count)
          : LocaleController.currentL10n.captureListExportFailErr('${res['error'] ?? LocaleController.currentL10n.historyUnknownError}'),
    );
  }

  Future<void> _importRules() async {
    if (!_loaded) return;
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      if (picked['cancelled'] != true) {
        _snack(LocaleController.currentL10n.historyReadFileFail('${picked['error'] ?? LocaleController.currentL10n.historyNoFileSelected}'));
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final out = importBreakpointsConfigJson(
      rawText: content,
      existingFolders: _store.folders,
      existingItems: _store.items,
    );
    if (!out.ok) {
      _snack(LocaleController.currentL10n.commonImportFailedErr(out.error ?? LocaleController.currentL10n.breakpointFileFmtUnsupported));
      return;
    }
    final prevFolders = List<String>.from(_store.folders);
    final prevItems = List<BreakpointRule>.from(_store.items);
    setState(() {
      _store.folders = out.folders;
      _store.items = out.items;
    });
    final ok = await _saveStore();
    if (!ok && mounted) {
      setState(() {
        _store.folders = prevFolders;
        _store.items = prevItems;
      });
      return;
    }
    _snack(LocaleController.currentL10n.breakpointImportedCount(out.importedCount));
  }

  // ---- 规则单项 / 批量管理 ----

  Future<void> _renameRule(BreakpointRule r) async {
    final ctrl = TextEditingController(text: r.name);
    final next = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: Text(AppLocalizations.of(dctx)!.breakpointRenameTitle),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: InputDecoration(
            labelText: AppLocalizations.of(dctx)!.gatewayRuleNameLabel,
            isDense: true,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dctx),
            child: Text(AppLocalizations.of(dctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dctx, ctrl.text.trim()),
            child: Text(AppLocalizations.of(dctx)!.commonSave),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (next == null || next.isEmpty || next == r.name) return;
    final prev = r.name;
    setState(() => r.name = next);
    if (!await _saveStore() && mounted) {
      setState(() => r.name = prev);
    }
  }

  Future<void> _duplicateRule(BreakpointRule r) async {
    final base = '${r.name.isNotEmpty ? r.name : LocaleController.currentL10n.breakpointFallbackName}${LocaleController.currentL10n.throttleCopySuffix}';
    var name = base;
    var n = 1;
    while (_store.items.any((e) => e.name == name)) {
      name = '$base（$n）';
      n++;
    }
    final cp = BreakpointRule(
      id: 'bp-${DateTime.now().millisecondsSinceEpoch}',
      name: name,
      enabled: r.enabled,
      method: r.method,
      urlPattern: r.urlPattern,
      matchType: r.matchType,
      wildcardEnabled: r.wildcardEnabled,
      filter: r.filter,
      onRequest: r.onRequest,
      onResponse: r.onResponse,
      folder: r.folder,
      extra: Map<String, dynamic>.from(r.extra),
    );
    final idx = _store.items.indexOf(r);
    setState(() {
      if (idx >= 0) {
        _store.items.insert(idx + 1, cp);
      } else {
        _store.items.add(cp);
      }
    });
    if (!await _saveStore() && mounted) {
      setState(() => _store.items.remove(cp));
    } else {
      _snack(LocaleController.currentL10n.throttleCopiedNamed(name));
    }
  }

  Future<void> _moveRulesToFolder(List<BreakpointRule> targets) async {
    if (targets.isEmpty) return;
    final dest = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
              child: Text(
                AppLocalizations.of(ctx)!.breakpointMoveToFolderTitle(targets.length),
                style:
                    const TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.folder_open_rounded),
              title: Text(AppLocalizations.of(ctx)!.gatewayRootUngrouped),
              onTap: () => Navigator.pop(ctx, ''),
            ),
            ..._store.folders.map(
              (f) => ListTile(
                leading: const Icon(Icons.folder_outlined),
                title: Text(f),
                onTap: () => Navigator.pop(ctx, f),
              ),
            ),
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
    if (dest == null || !mounted) return;
    final prev = {for (final r in targets) r.id: r.folder};
    setState(() {
      for (final r in targets) {
        r.folder = dest;
      }
    });
    if (!await _saveStore() && mounted) {
      setState(() {
        for (final r in targets) {
          r.folder = prev[r.id] ?? '';
        }
      });
    } else {
      _snack(LocaleController.currentL10n.gatewayMovedTo(dest.isEmpty ? LocaleController.currentL10n.gatewayRootShort : dest));
    }
  }

  Future<void> _moveRuleOrder(BreakpointRule r, int delta) async {
    final idx = _store.items.indexOf(r);
    if (idx < 0) return;
    final nextIdx = idx + delta;
    if (nextIdx < 0 || nextIdx >= _store.items.length) return;
    setState(() {
      final item = _store.items.removeAt(idx);
      _store.items.insert(nextIdx, item);
    });
    if (!await _saveStore() && mounted) {
      setState(() {
        final item = _store.items.removeAt(nextIdx);
        _store.items.insert(idx, item);
      });
    }
  }

  Future<void> _batchSetEnabled(bool enabled) async {
    final targets =
        _store.items.where((r) => _selectedIds.contains(r.id)).toList();
    if (targets.isEmpty) return;
    final prev = {for (final r in targets) r.id: r.enabled};
    setState(() {
      for (final r in targets) {
        r.enabled = enabled;
      }
    });
    if (!await _saveStore() && mounted) {
      setState(() {
        for (final r in targets) {
          r.enabled = prev[r.id] ?? true;
        }
      });
    } else {
      _snack(LocaleController.currentL10n.breakpointToggledCount(enabled ? LocaleController.currentL10n.gatewayStateEnable : LocaleController.currentL10n.gatewayStateDisable, targets.length));
    }
  }

  Future<void> _batchDeleteRules() async {
    final targets =
        _store.items.where((r) => _selectedIds.contains(r.id)).toList();
    if (targets.isEmpty) return;
    final ok = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.breakpointBatchDeleteTitle,
      message: AppLocalizations.of(context)!.breakpointBatchDeleteMsg(targets.length),
    );
    if (!ok || !mounted) return;
    final prev = List<BreakpointRule>.from(_store.items);
    setState(() {
      _store.items.removeWhere((r) => _selectedIds.contains(r.id));
      _selectedIds.clear();
      _selectMode = false;
    });
    if (!await _saveStore() && mounted) {
      setState(() => _store.items = prev);
    } else {
      _snack(LocaleController.currentL10n.breakpointDeletedCount(targets.length));
    }
  }

  Future<void> _openTimeoutDialog() async {
    final ctrl = TextEditingController(
      text: (_timeoutSec > 0 ? _timeoutSec : 60).toString(),
    );
    final res = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.breakpointTimeoutTitle),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(ctx)!.breakpointTimeoutDesc,
              style: TextStyle(
                fontSize: 12.5,
                color: Theme.of(ctx).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: ctrl,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(
                labelText: AppLocalizations.of(ctx)!.breakpointTimeoutSecLabel,
                suffixText: AppLocalizations.of(ctx)!.gatewayUnitSec,
                isDense: true,
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(AppLocalizations.of(ctx)!.commonCancel),
          ),
          TextButton(
            onPressed: () => Navigator.pop(ctx, 0),
            child: Text(AppLocalizations.of(ctx)!.breakpointResetDefault60),
          ),
          FilledButton(
            onPressed: () {
              final v = int.tryParse(ctrl.text.trim()) ?? 60;
              Navigator.pop(ctx, v);
            },
            child: Text(AppLocalizations.of(ctx)!.commonSave),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (res == null || !mounted) return;
    final err = await widget.ctrl.rulesApi.saveBreakpointTimeout(res);
    if (!mounted) return;
    if (err != null) {
      _snack(err);
    } else {
      setState(() => _timeoutSec = res);
      _snack(res == 0 ? LocaleController.currentL10n.breakpointTimeoutResetOk : LocaleController.currentL10n.breakpointTimeoutSetOk(res));
    }
  }

  Future<void> _openFolderManager() async {
    final nameCtrl = TextEditingController();
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) {
        return StatefulBuilder(
          builder: (ctx, setSheetState) {
            return SafeArea(
              child: Padding(
                padding: EdgeInsets.fromLTRB(
                  16,
                  4,
                  16,
                  MediaQuery.of(ctx).viewInsets.bottom + 18,
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    QingSheetHeader(
                      title: AppLocalizations.of(ctx)!.breakpointFoldersTitle,
                      subtitle: AppLocalizations.of(ctx)!.breakpointFoldersSub,
                    ),
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: nameCtrl,
                            decoration: InputDecoration(
                              labelText: AppLocalizations.of(ctx)!.gatewayNewFolderLabel,
                              isDense: true,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        FilledButton.tonal(
                          onPressed: () async {
                            final n = nameCtrl.text.trim();
                            if (n.isEmpty || _store.folders.contains(n)) return;
                            setState(
                                () => _store.folders = [..._store.folders, n]);
                            setSheetState(() {});
                            nameCtrl.clear();
                            await _saveStore();
                          },
                          child: Text(AppLocalizations.of(ctx)!.commonAdd),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    if (_store.folders.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(
                          AppLocalizations.of(ctx)!.breakpointNoFolders,
                          style: TextStyle(
                            fontSize: 12.5,
                            color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      ConstrainedBox(
                        constraints: BoxConstraints(
                          maxHeight: MediaQuery.sizeOf(ctx).height * 0.42,
                        ),
                        child: ListView.builder(
                          shrinkWrap: true,
                          itemCount: _store.folders.length,
                          itemBuilder: (_, idx) {
                            final f = _store.folders[idx];
                            final members = _store.items
                                .where((r) => r.folder == f)
                                .toList();
                            final enabledCnt =
                                members.where((r) => r.enabled).length;
                            final anyOn = enabledCnt > 0;
                            return ListTile(
                              dense: true,
                              contentPadding: EdgeInsets.zero,
                              leading: Switch(
                                value: anyOn,
                                onChanged: members.isEmpty
                                    ? null
                                    : (v) async {
                                        setState(() {
                                          for (final m in members) {
                                            m.enabled = v;
                                          }
                                        });
                                        setSheetState(() {});
                                        await _saveStore();
                                      },
                              ),
                              title: Text(
                                f,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                    fontWeight: FontWeight.w600),
                              ),
                              subtitle: Text(
                                AppLocalizations.of(ctx)!.gatewayFolderEnabledRatio(enabledCnt, members.length),
                                style: const TextStyle(fontSize: 11.5),
                              ),
                              trailing: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.gatewayMoveUpTip,
                                    visualDensity: VisualDensity.compact,
                                    icon: const Icon(Icons.arrow_upward_rounded,
                                        size: 17),
                                    onPressed: idx == 0
                                        ? null
                                        : () async {
                                            setState(() {
                                              final list =
                                                  List<String>.from(
                                                      _store.folders);
                                              final item = list.removeAt(idx);
                                              list.insert(idx - 1, item);
                                              _store.folders = list;
                                            });
                                            setSheetState(() {});
                                            await _saveStore();
                                          },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.historyMenuRename,
                                    visualDensity: VisualDensity.compact,
                                    icon: const Icon(Icons.edit_outlined,
                                        size: 17),
                                    onPressed: () async {
                                      final rc = TextEditingController(text: f);
                                      final nn = await showDialog<String>(
                                        context: ctx,
                                        builder: (dctx) => AlertDialog(
                                          title: Text(AppLocalizations.of(dctx)!.gatewayRenameFolderTitle),
                                          content: TextField(
                                            controller: rc,
                                            autofocus: true,
                                            decoration: const InputDecoration(
                                              isDense: true,
                                            ),
                                          ),
                                          actions: [
                                            TextButton(
                                              onPressed: () =>
                                                  Navigator.pop(dctx),
                                              child: Text(AppLocalizations.of(dctx)!.commonCancel),
                                            ),
                                            FilledButton(
                                              onPressed: () => Navigator.pop(
                                                  dctx, rc.text.trim()),
                                              child: Text(AppLocalizations.of(dctx)!.commonSave),
                                            ),
                                          ],
                                        ),
                                      );
                                      rc.dispose();
                                      if (nn == null ||
                                          nn.isEmpty ||
                                          nn == f ||
                                          _store.folders.contains(nn)) {
                                        return;
                                      }
                                      setState(() {
                                        _store.folders = _store.folders
                                            .map((x) => x == f ? nn : x)
                                            .toList();
                                        for (final r in _store.items) {
                                          if (r.folder == f) r.folder = nn;
                                        }
                                        if (_selectedFolder == f) {
                                          _selectedFolder = nn;
                                        }
                                      });
                                      setSheetState(() {});
                                      await _saveStore();
                                    },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.breakpointDeleteFolderTip,
                                    visualDensity: VisualDensity.compact,
                                    icon: const Icon(
                                      Icons.delete_outline_rounded,
                                      size: 17,
                                      color: Color(0xFFDC2626),
                                    ),
                                    onPressed: () async {
                                      setState(() {
                                        _store.folders = _store.folders
                                            .where((x) => x != f)
                                            .toList();
                                        for (final r in _store.items) {
                                          if (r.folder == f) r.folder = '';
                                        }
                                        if (_selectedFolder == f) {
                                          _selectedFolder = '__ALL__';
                                        }
                                      });
                                      setSheetState(() {});
                                      await _saveStore();
                                    },
                                  ),
                                ],
                              ),
                            );
                          },
                        ),
                      ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
    nameCtrl.dispose();
  }

  Future<void> _quickResolve(PendingBreakpointItem p, String action) async {
    final err = await widget.ctrl.rulesApi.resolveBreakpoint(
      p.id,
      action: action,
      noEdits: true,
    );
    if (!mounted) return;
    _snack(err ?? (action == 'abort' ? LocaleController.currentL10n.breakpointAbortedOne : LocaleController.currentL10n.breakpointResumedOne));
    await _refreshPending();
  }

  Future<void> _resolveAllPending(String action) async {
    final snapshot = List<PendingBreakpointItem>.from(_pending);
    if (snapshot.isEmpty) return;
    if (action == 'abort') {
      final ok = await showDangerConfirmDialog(
        context,
        title: AppLocalizations.of(context)!.breakpointAbortAllTitle,
        message: AppLocalizations.of(context)!.breakpointAbortAllMsg(snapshot.length),
        confirmLabel: AppLocalizations.of(context)!.breakpointAbortAllBtn,
      );
      if (!ok || !mounted) return;
    }
    var okCnt = 0;
    for (final p in snapshot) {
      final err = await widget.ctrl.rulesApi.resolveBreakpoint(
        p.id,
        action: action,
        noEdits: true,
      );
      if (err == null) okCnt++;
    }
    if (!mounted) return;
    _snack(action == 'abort' ? LocaleController.currentL10n.breakpointAbortedCount(okCnt) : LocaleController.currentL10n.breakpointResumedCount(okCnt));
    await _refreshPending();
  }

  Future<void> _extend(PendingBreakpointItem p) async {
    final err = await widget.ctrl.rulesApi.extendBreakpoint(p.id);
    if (!mounted) return;
    _snack(err ?? LocaleController.currentL10n.breakpointExtended60s);
    await _refreshPending();
  }

  Future<void> _openPendingEditor(PendingBreakpointItem p) async {
    final done = await showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _PendingBreakpointSheet(
        item: p,
        api: widget.ctrl.rulesApi,
      ),
    );
    if (done == true) {
      await _refreshPending();
    }
  }

  Future<void> _openRuleEditor({
    BreakpointRule? existing,
    FlowItem? prefill,
  }) async {
    final saved = await showModalBottomSheet<BreakpointRule>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _BreakpointRuleSheet(
        existing: existing,
        prefillFlow: prefill,
        api: widget.ctrl.rulesApi,
        folders: _store.folders,
        defaultFolder: _selectedFolder == '__ALL__' ? '' : _selectedFolder,
      ),
    );
    if (saved == null) return;
    setState(() {
      if (existing != null) {
        final idx = _store.items.indexWhere((e) => e.id == existing.id);
        if (idx >= 0) {
          _store.items[idx] = saved;
        } else {
          _store.items.insert(0, saved);
        }
      } else {
        _store.items.insert(0, saved);
        _store.enabled = true;
      }
    });
    await _saveStore();
  }

  List<BreakpointRule> get _visibleRules {
    Iterable<BreakpointRule> cur = _store.items;
    if (_selectedFolder != '__ALL__') {
      if (_selectedFolder.isEmpty) {
        cur = cur.where(
          (r) => r.folder.isEmpty || !_store.folders.contains(r.folder),
        );
      } else {
        cur = cur.where((r) => r.folder == _selectedFolder);
      }
    }
    final q = _searchQuery.trim().toLowerCase();
    if (q.isNotEmpty) {
      cur = cur.where((r) =>
          r.name.toLowerCase().contains(q) ||
          r.urlPattern.toLowerCase().contains(q) ||
          r.filter.toLowerCase().contains(q) ||
          r.folder.toLowerCase().contains(q) ||
          r.method.toLowerCase().contains(q));
    }
    return cur.toList(growable: false);
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return Scaffold(
      appBar: _selectMode
          ? AppBar(
              leading: IconButton(
                icon: const Icon(Icons.close_rounded),
                onPressed: () => setState(() {
                  _selectMode = false;
                  _selectedIds.clear();
                }),
              ),
              title: Text(AppLocalizations.of(context)!.breakpointSelectedCount(_selectedIds.length)),
            )
          : AppBar(
              title: Text(AppLocalizations.of(context)!.breakpointTitle),
              actions: [
                Switch(
                  value: _store.enabled,
                  onChanged: _loaded
                      ? (v) async {
                          final prev = _store.enabled;
                          setState(() => _store.enabled = v);
                          final ok = await _saveStore();
                          if (!ok && mounted) {
                            setState(() => _store.enabled = prev);
                          }
                        }
                      : null,
                ),
                PopupMenuButton<String>(
                  enabled: _loaded,
                  onSelected: (act) {
                    switch (act) {
                      case 'folders':
                        _openFolderManager();
                      case 'timeout':
                        _openTimeoutDialog();
                      case 'select':
                        _tabCtrl.animateTo(1);
                        setState(() {
                          _selectMode = true;
                          _selectedIds.clear();
                        });
                      case 'import':
                        _importRules();
                      case 'export':
                        _exportRules();
                    }
                  },
                  itemBuilder: (_) => [
                    PopupMenuItem(value: 'folders', child: Text(AppLocalizations.of(context)!.gatewayMenuFolders)),
                    PopupMenuItem(
                      value: 'timeout',
                      child:
                          Text(AppLocalizations.of(context)!.breakpointMenuTimeoutSec(_timeoutSec > 0 ? _timeoutSec : 60)),
                    ),
                    PopupMenuItem(value: 'select', child: Text(AppLocalizations.of(context)!.gatewayMenuBatchManage)),
                    const PopupMenuDivider(),
                    PopupMenuItem(
                      value: 'import',
                      child: Text(AppLocalizations.of(context)!.breakpointMenuImport),
                    ),
                    PopupMenuItem(
                      value: 'export',
                      child: Text(AppLocalizations.of(context)!.breakpointMenuExport),
                    ),
                  ],
                ),
              ],
              bottom: TabBar(
                controller: _tabCtrl,
                tabs: [
                  Tab(text: AppLocalizations.of(context)!.breakpointTabPending(_pending.length)),
                  Tab(text: AppLocalizations.of(context)!.breakpointTabRules(_store.items.length)),
                ],
              ),
            ),
      floatingActionButton: (_loaded && !_selectMode && _tabCtrl.index == 1)
          ? FloatingActionButton.extended(
              heroTag: 'qing_bp_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () {
                _tabCtrl.animateTo(1);
                _openRuleEditor();
              },
              icon: const Icon(Icons.add_rounded),
              label: Text(AppLocalizations.of(context)!.captureListNewBreakpoint,
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: AppLocalizations.of(context)!.breakpointLoadFailTitle,
                  message: _loadError ?? AppLocalizations.of(context)!.throttleLoadFailSub,
                  onRetry: _loadAll,
                )
              : TabBarView(
                  controller: _tabCtrl,
                  children: [
                    _buildPendingTab(context),
                    _buildRulesTab(context),
                  ],
                ),
    );
  }

  Widget _buildPendingTab(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;

    if (_pending.isEmpty && _resolved.isEmpty) {
      return QingEmptyState(
        icon: Icons.pause_circle_outline_rounded,
        title: _store.enabled ? AppLocalizations.of(context)!.breakpointEmptyNoPending : AppLocalizations.of(context)!.breakpointEmptyMasterOff,
        subtitle:
            AppLocalizations.of(context)!.breakpointEmptyPendingSub(_timeoutSec > 0 ? _timeoutSec : 60),
      );
    }

    if (_pending.isEmpty) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(14, 16, 14, 96),
        children: [
          QingEmptyState(
            icon: Icons.pause_circle_outline_rounded,
            title: _store.enabled ? AppLocalizations.of(context)!.breakpointEmptyNoPending : AppLocalizations.of(context)!.breakpointEmptyMasterOff,
            subtitle: AppLocalizations.of(context)!.breakpointEmptyResolvedHint,
            padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 12),
          ),
          const SizedBox(height: 10),
          _buildResolvedSection(context),
        ],
      );
    }

    return Column(
      children: [
        if (_pending.length > 1)
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 2),
            child: Row(
              children: [
                Text(
                  AppLocalizations.of(context)!.breakpointWaitingCount(_pending.length),
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const Spacer(),
                FilledButton.tonal(
                  style: FilledButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: () => _resolveAllPending('resume'),
                  child: Text(AppLocalizations.of(context)!.breakpointResumeAllBtn, style: const TextStyle(fontSize: 12)),
                ),
                const SizedBox(width: 6),
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    foregroundColor: const Color(0xFFEF4444),
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: () => _resolveAllPending('abort'),
                  child: Text(AppLocalizations.of(context)!.breakpointAbortAllBtn, style: const TextStyle(fontSize: 12)),
                ),
              ],
            ),
          ),
        Expanded(
          child: ListView.builder(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 96),
            itemCount: _pending.length + (_resolved.isNotEmpty ? 1 : 0),
            itemBuilder: (context, i) {
              if (i >= _pending.length) {
                return Padding(
                  padding: const EdgeInsets.only(top: 10),
                  child: _buildResolvedSection(context),
                );
              }
              final p = _pending[i];
              final isReq = p.phase == 'request';
              final bodySize = isReq ? p.reqBodySize : p.respBodySize;
              final bodyKind = isReq ? p.reqBodyKind : p.respBodyKind;
              final hasRepl =
                  isReq ? p.reqHasReplacement : p.respHasReplacement;
              return Card(
                margin: const EdgeInsets.only(bottom: 10),
                child: Padding(
                  padding: const EdgeInsets.all(13),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          QingBadgeTag(
                            text: isReq ? AppLocalizations.of(context)!.breakpointPhaseReq : AppLocalizations.of(context)!.breakpointPhaseResp(p.statusCode),
                            color: isReq
                                ? const Color(0xFFEF4444)
                                : const Color(0xFF3B82F6),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              p.ruleName.isNotEmpty
                                  ? p.ruleName
                                  : AppLocalizations.of(context)!.breakpointHitSeqFallback(p.seq),
                              overflow: TextOverflow.ellipsis,
                              style:
                                  const TextStyle(fontWeight: FontWeight.w700),
                            ),
                          ),
                          QingBadgeTag(
                            text: '${p.remainSeconds}s',
                            color: p.remainSeconds <= 15
                                ? const Color(0xFFEF4444)
                                : readableAccentText(accent, theme.brightness),
                            mono: true,
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(
                        '${p.method} ${p.url}',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 12.2,
                          fontFamily: 'monospace',
                        ),
                      ),
                      if (bodySize > 0 || hasRepl) ...[
                        const SizedBox(height: 4),
                        Text(
                          AppLocalizations.of(context)!.breakpointBodyMeta(bodyKind, formatBytesCompact(bodySize), hasRepl ? AppLocalizations.of(context)!.breakpointBodyReplacedSuffix : ''),
                          style: TextStyle(
                            fontSize: 11.5,
                            color: hasRepl
                                ? const Color(0xFF16A34A)
                                : theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                      const SizedBox(height: 10),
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
                            onPressed: () => _openPendingEditor(p),
                            icon: const Icon(Icons.edit_rounded, size: 15),
                            label: Text(
                              AppLocalizations.of(context)!.breakpointEditResume,
                              style: TextStyle(
                                fontSize: 12.5,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          FilledButton.tonal(
                            style: FilledButton.styleFrom(
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: () => _quickResolve(p, 'resume'),
                            child: Text(AppLocalizations.of(context)!.breakpointResumeRaw,
                                style: TextStyle(fontSize: 12.5)),
                          ),
                          OutlinedButton(
                            style: OutlinedButton.styleFrom(
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: () => _extend(p),
                            child: const Text('+60s',
                                style: TextStyle(fontSize: 12.5)),
                          ),
                          OutlinedButton(
                            style: OutlinedButton.styleFrom(
                              foregroundColor: const Color(0xFFEF4444),
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: () => _quickResolve(p, 'abort'),
                            child: Text(AppLocalizations.of(context)!.breakpointAbortShort,
                                style: TextStyle(fontSize: 12.5)),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _buildResolvedSection(BuildContext context) {
    final theme = Theme.of(context);
    return Card(
      child: ExpansionTile(
        initiallyExpanded: _showResolved || _pending.isEmpty,
        onExpansionChanged: (v) => _showResolved = v,
        dense: true,
        leading: const Icon(Icons.history_rounded, size: 19),
        title: Text(
          AppLocalizations.of(context)!.breakpointRecentResolvedSec(_resolved.length),
          style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
        ),
        children: [
          for (final r in _resolved.take(20)) ...[
            const Divider(height: 1),
            ListTile(
              dense: true,
              leading: QingBadgeTag(
                text: switch (r.action) {
                  'resume' => AppLocalizations.of(context)!.breakpointStateResumed,
                  'abort' => AppLocalizations.of(context)!.breakpointStateAborted,
                  'timeout' => AppLocalizations.of(context)!.breakpointStateTimeout,
                  _ => r.action,
                },
                color: switch (r.action) {
                  'resume' => const Color(0xFF16A34A),
                  'abort' => const Color(0xFFDC2626),
                  _ => const Color(0xFFD97706),
                },
              ),
              title: Text(
                r.ruleName.isNotEmpty ? r.ruleName : r.id,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600),
              ),
              subtitle: Text(
                '${r.flowId}${r.atMs > 0 ? " · ${formatTimeHms(DateTime.fromMillisecondsSinceEpoch(r.atMs))}" : ""}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 11,
                  fontFamily: 'monospace',
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildRulesTab(BuildContext context) {
    final theme = Theme.of(context);
    final list = _visibleRules;
    final rootCount = _store.items
        .where((r) => r.folder.isEmpty || !_store.folders.contains(r.folder))
        .length;

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 10, 14, 4),
          child: QingSearchField(
            controller: _searchCtrl,
            hintText: AppLocalizations.of(context)!.breakpointSearchHint,
            onChanged: (v) => setState(() => _searchQuery = v),
          ),
        ),
        if (_store.folders.isNotEmpty)
          QingFolderBar(
            selectedFolder: _selectedFolder,
            folders: _store.folders,
            totalCount: _store.items.length,
            rootCount: rootCount,
            countOf: (f) => _store.items.where((r) => r.folder == f).length,
            onSelected: (f) => setState(() => _selectedFolder = f),
            onManageFolders: _openFolderManager,
          ),
        Expanded(
          child: list.isEmpty
              ? QingEmptyState(
                  icon: Icons.pause_circle_outline_rounded,
                  title: _store.items.isEmpty ? AppLocalizations.of(context)!.breakpointEmptyRulesTitle : AppLocalizations.of(context)!.breakpointNoMatchRulesTitle,
                  subtitle: _store.items.isEmpty
                      ? AppLocalizations.of(context)!.breakpointEmptyRulesSub
                      : AppLocalizations.of(context)!.breakpointNoMatchRulesSub,
                )
              : ListView.builder(
                  padding: EdgeInsets.fromLTRB(
                    14,
                    8,
                    14,
                    _selectMode ? 16 : 96,
                  ),
                  itemCount: list.length,
                  itemBuilder: (context, i) {
                    final r = list[i];
                    final checked = _selectedIds.contains(r.id);
                    return Card(
                      margin: const EdgeInsets.only(bottom: 9),
                      child: InkWell(
                        borderRadius: BorderRadius.circular(14),
                        onTap: () {
                          if (_selectMode) {
                            setState(() {
                              if (checked) {
                                _selectedIds.remove(r.id);
                              } else {
                                _selectedIds.add(r.id);
                              }
                            });
                          } else {
                            _openRuleEditor(existing: r);
                          }
                        },
                        onLongPress: () {
                          if (!_selectMode) {
                            setState(() {
                              _selectMode = true;
                              _selectedIds.add(r.id);
                            });
                          }
                        },
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(12, 10, 6, 10),
                          child: Row(
                            children: [
                              if (_selectMode)
                                Padding(
                                  padding: const EdgeInsets.only(right: 8),
                                  child: Icon(
                                    checked
                                        ? Icons.check_circle_rounded
                                        : Icons.radio_button_unchecked_rounded,
                                    color: checked
                                        ? theme.colorScheme.primary
                                        : theme.colorScheme.outline,
                                  ),
                                ),
                              Expanded(
                                child: Opacity(
                                  opacity: r.enabled ? 1.0 : 0.56,
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Row(
                                        children: [
                                          if (r.onRequest) ...[
                                            QingBadgeTag(
                                              text: AppLocalizations.of(context)!.flowDetailTabRequest,
                                              color: Color(0xFFEF4444),
                                            ),
                                            const SizedBox(width: 4),
                                          ],
                                          if (r.onResponse) ...[
                                            QingBadgeTag(
                                              text: AppLocalizations.of(context)!.flowDetailTabResponse,
                                              color: Color(0xFF3B82F6),
                                            ),
                                            const SizedBox(width: 6),
                                          ],
                                          Expanded(
                                            child: Text(
                                              r.name.isNotEmpty
                                                  ? r.name
                                                  : (r.filter.isNotEmpty
                                                      ? r.filter
                                                      : r.urlPattern),
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: const TextStyle(
                                                fontSize: 13.8,
                                                fontWeight: FontWeight.w700,
                                              ),
                                            ),
                                          ),
                                        ],
                                      ),
                                      const SizedBox(height: 4),
                                      Text(
                                        r.matchSummary,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: TextStyle(
                                          fontSize: 11.8,
                                          fontFamily: 'monospace',
                                          color: theme
                                              .colorScheme.onSurfaceVariant,
                                        ),
                                      ),
                                      if (r.folder.isNotEmpty) ...[
                                        const SizedBox(height: 4),
                                        QingBadgeTag(
                                          text: r.folder,
                                          color: theme
                                              .colorScheme.onSurfaceVariant,
                                        ),
                                      ],
                                    ],
                                  ),
                                ),
                              ),
                              if (!_selectMode) ...[
                                Switch(
                                  value: r.enabled,
                                  onChanged: (v) async {
                                    final prev = r.enabled;
                                    setState(() => r.enabled = v);
                                    if (!await _saveStore() && mounted) {
                                      setState(() => r.enabled = prev);
                                    }
                                  },
                                ),
                                PopupMenuButton<String>(
                                  padding: EdgeInsets.zero,
                                  onSelected: (act) async {
                                    switch (act) {
                                      case 'edit':
                                        await _openRuleEditor(existing: r);
                                      case 'rename':
                                        await _renameRule(r);
                                      case 'dup':
                                        await _duplicateRule(r);
                                      case 'move':
                                        await _moveRulesToFolder([r]);
                                      case 'up':
                                        await _moveRuleOrder(r, -1);
                                      case 'down':
                                        await _moveRuleOrder(r, 1);
                                      case 'del':
                                        final title = r.name.isNotEmpty
                                            ? r.name
                                            : r.matchSummary;
                                        final confirmed =
                                            await showDangerConfirmDialog(
                                          context,
                                          title: AppLocalizations.of(context)!.breakpointDeleteTitle,
                                          message:
                                              AppLocalizations.of(context)!.breakpointDeleteMsg(title),
                                        );
                                        if (!confirmed || !mounted) return;
                                        final idx = _store.items.indexOf(r);
                                        if (idx < 0) return;
                                        setState(
                                            () => _store.items.removeAt(idx));
                                        if (!await _saveStore() && mounted) {
                                          setState(() =>
                                              _store.items.insert(idx, r));
                                        }
                                    }
                                  },
                                  itemBuilder: (_) => [
                                    PopupMenuItem(
                                        value: 'edit', child: Text(AppLocalizations.of(context)!.gatewayMenuEdit)),
                                    PopupMenuItem(
                                        value: 'rename', child: Text(AppLocalizations.of(context)!.historyMenuRename)),
                                    PopupMenuItem(
                                        value: 'dup', child: Text(AppLocalizations.of(context)!.throttleMenuDuplicate)),
                                    PopupMenuItem(
                                        value: 'move', child: Text(AppLocalizations.of(context)!.gatewayMenuMoveFolder)),
                                    PopupMenuItem(
                                        value: 'up', child: Text(AppLocalizations.of(context)!.gatewayMenuMoveUp)),
                                    PopupMenuItem(
                                        value: 'down', child: Text(AppLocalizations.of(context)!.gatewayMenuMoveDown)),
                                    PopupMenuDivider(),
                                    PopupMenuItem(
                                      value: 'del',
                                      child: Text(
                                        AppLocalizations.of(context)!.gatewayMenuDelete,
                                        style:
                                            TextStyle(color: Color(0xFFDC2626)),
                                      ),
                                    ),
                                  ],
                                ),
                              ],
                            ],
                          ),
                        ),
                      ),
                    );
                  },
                ),
        ),
        if (_selectMode)
          QingSelectionBar(
            selectedCount: _selectedIds.length,
            totalCount: list.length,
            onToggleSelectAll: () {
              setState(() {
                if (_selectedIds.length >= list.length) {
                  _selectedIds.clear();
                } else {
                  _selectedIds
                    ..clear()
                    ..addAll(list.map((e) => e.id));
                }
              });
            },
            onExit: () => setState(() {
              _selectMode = false;
              _selectedIds.clear();
            }),
            actions: [
              QingSelectionAction(
                icon: Icons.check_circle_outline_rounded,
                label: AppLocalizations.of(context)!.gatewayStateEnable,
                onTap: () => _batchSetEnabled(true),
              ),
              QingSelectionAction(
                icon: Icons.pause_circle_outline_rounded,
                label: AppLocalizations.of(context)!.gatewayStateDisable,
                onTap: () => _batchSetEnabled(false),
              ),
              QingSelectionAction(
                icon: Icons.drive_file_move_outlined,
                label: AppLocalizations.of(context)!.gatewayBarMove,
                onTap: () => _moveRulesToFolder(
                  _store.items
                      .where((r) => _selectedIds.contains(r.id))
                      .toList(),
                ),
              ),
              QingSelectionAction(
                icon: Icons.share_rounded,
                label: AppLocalizations.of(context)!.historyActionExport,
                onTap: () => _exportRules(onlyIds: _selectedIds),
              ),
              QingSelectionAction(
                icon: Icons.delete_outline_rounded,
                label: AppLocalizations.of(context)!.commonDelete,
                color: const Color(0xFFDC2626),
                onTap: _batchDeleteRules,
              ),
            ],
          ),
      ],
    );
  }
}

class _EditableKVRow {
  final TextEditingController keyCtrl;
  final TextEditingController valCtrl;
  bool enabled;

  _EditableKVRow(String k, String v)
      : enabled = true,
        keyCtrl = TextEditingController(text: k),
        valCtrl = TextEditingController(text: v);

  void dispose() {
    keyCtrl.dispose();
    valCtrl.dispose();
  }
}

/// 挂起断点结构化执行器（对齐桌面最新表单 JSON 格式化弹窗、Query 同步、Header 表格/原始双模式）。
class _PendingBreakpointSheet extends StatefulWidget {
  final PendingBreakpointItem item;
  final KernelApi api;

  const _PendingBreakpointSheet({required this.item, required this.api});

  @override
  State<_PendingBreakpointSheet> createState() =>
      _PendingBreakpointSheetState();
}

class _PendingBreakpointSheetState extends State<_PendingBreakpointSheet> {
  static const _methods = [
    'GET',
    'POST',
    'PUT',
    'DELETE',
    'PATCH',
    'HEAD',
    'OPTIONS',
  ];

  late final bool _isReq;
  String _tab = 'basic'; // basic | headers | body
  late String _method;
  late final TextEditingController _firstCtrl; // URL 或 状态码
  late final TextEditingController _statusTextCtrl;
  late final TextEditingController _headersRawCtrl;
  late final TextEditingController _bodyCtrl;

  final List<_EditableKVRow> _queryRows = [];
  final List<_EditableKVRow> _headerRows = [];
  final List<_EditableKVRow> _formRows = [];

  bool _headersRawMode = false;
  bool _bodyFormMode = false;
  bool _syncingUrl = false;
  bool _submitting = false;
  bool _uploadingFile = false;
  bool _loadingPreview = false;
  bool _hasFileReplacement = false;
  String _replacedFileName = '';
  bool _bodyInline = true;

  // Multipart 分段编辑 & 字节缓存
  late List<BpPartItem> _parts;
  final Map<int, Uint8List> _partBytesCache = <int, Uint8List>{};
  final Set<int> _partBusy = <int>{};

  // 整包非内联（图片/二进制）字节预览、只读文本预览与 Hex
  Uint8List? _wholeBodyBytes;
  String? _previewText;
  bool _loadingBytes = false;
  bool _showHex = false;

  // 400ms 防抖草稿同步
  Timer? _draftTimer;
  String _draftState = ''; // '' | syncing | synced | gone

  String get _side => _isReq ? 'req' : 'resp';

  bool get _isImageBody {
    final p = widget.item;
    final kind = (_isReq ? p.reqBodyKind : p.respBodyKind).toLowerCase();
    final ct = (_isReq ? p.reqContentType : p.respContentType).toLowerCase();
    return kind == 'image' || ct.startsWith('image/');
  }

  @override
  void initState() {
    super.initState();
    final p = widget.item;
    _isReq = p.phase == 'request';
    final m = p.method.toUpperCase();
    _method = _methods.contains(m) ? m : 'GET';
    _firstCtrl = TextEditingController(
      text: _isReq ? p.url : p.statusCode.toString(),
    );
    _statusTextCtrl = TextEditingController(text: p.statusText);
    final hdrs = _isReq ? p.reqHeaders : p.respHeaders;
    for (final h in hdrs) {
      _headerRows.add(_EditableKVRow(h[0], h[1]));
    }
    _headersRawCtrl = TextEditingController(
      text: hdrs.map((h) => '${h[0]}: ${h[1]}').join('\n'),
    );
    final bodyStr = _isReq ? p.reqBody : p.respBody;
    _bodyCtrl = TextEditingController(text: bodyStr);
    _bodyInline = _isReq ? p.reqBodyInline : p.respBodyInline;
    _hasFileReplacement = _isReq ? p.reqHasReplacement : p.respHasReplacement;
    _parts = List<BpPartItem>.from(_isReq ? p.reqParts : p.respParts);

    if (_isReq) {
      _rebuildQueryFromUrl(p.url);
      if (_parts.isEmpty &&
          _bodyInline &&
          isUrlEncodedFormContentType(p.reqContentType) &&
          bodyStr.trim().isNotEmpty) {
        _loadFormRowsFromBody(bodyStr);
        _bodyFormMode = _formRows.isNotEmpty;
      }
    }

    if (_parts.isEmpty && !_bodyInline && _isImageBody) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _loadWholeBodyBytes();
      });
    }
  }

  @override
  void dispose() {
    _draftTimer?.cancel();
    _firstCtrl.dispose();
    _statusTextCtrl.dispose();
    _headersRawCtrl.dispose();
    _bodyCtrl.dispose();
    for (final r in _queryRows) {
      r.dispose();
    }
    for (final r in _headerRows) {
      r.dispose();
    }
    for (final r in _formRows) {
      r.dispose();
    }
    super.dispose();
  }

  void _scheduleDraftSync() {
    if (_draftState == 'gone' || _submitting) return;
    _draftTimer?.cancel();
    if (_draftState != 'syncing' && mounted) {
      setState(() => _draftState = 'syncing');
    }
    _draftTimer = Timer(const Duration(milliseconds: 400), _runDraftSync);
  }

  Future<void> _runDraftSync() async {
    if (!mounted || _draftState == 'gone' || _submitting) return;
    final canSyncTextBody =
        _parts.isEmpty && !_hasFileReplacement && _bodyInline;
    final finalBody = _bodyFormMode ? _serializeFormRows() : _bodyCtrl.text;
    final payload = <String, dynamic>{
      'action': 'resume',
      if (_isReq) ...{
        'method': _method,
        'url': _firstCtrl.text.trim(),
        'reqHeaders': _collectHeaders(),
        if (canSyncTextBody) 'reqBody': finalBody,
      } else ...{
        'statusCode':
            int.tryParse(_firstCtrl.text.trim()) ?? widget.item.statusCode,
        'statusText': _statusTextCtrl.text.trim(),
        'respHeaders': _collectHeaders(),
        if (canSyncTextBody) 'respBody': finalBody,
      },
    };
    final res = await widget.api.syncBreakpointDraft(widget.item.id, payload);
    if (!mounted) return;
    if (res == 'gone') {
      setState(() => _draftState = 'gone');
    } else if (res == 'ok') {
      setState(() => _draftState = 'synced');
    } else if (_draftState == 'syncing') {
      setState(() => _draftState = '');
    }
  }

  void _rebuildQueryFromUrl(String url) {
    for (final r in _queryRows) {
      r.dispose();
    }
    _queryRows.clear();
    final (_, params) = splitUrlQuery(url);
    for (final p in params) {
      _queryRows.add(_EditableKVRow(p.$1, p.$2));
    }
  }

  void _syncUrlFromQuery() {
    if (_syncingUrl) return;
    _syncingUrl = true;
    final next = composeUrlWithQuery(
      _firstCtrl.text,
      _queryRows
          .map((r) => (r.keyCtrl.text, r.valCtrl.text, r.enabled))
          .toList(),
    );
    _firstCtrl.text = next;
    _syncingUrl = false;
    _scheduleDraftSync();
  }

  void _loadFormRowsFromBody(String raw) {
    for (final r in _formRows) {
      r.dispose();
    }
    _formRows.clear();
    for (final e in parseUrlEncodedForm(raw)) {
      _formRows.add(_EditableKVRow(e.key, e.value));
    }
  }

  String _serializeFormRows() {
    return encodeUrlEncodedForm(
      _formRows
          .map((r) => (r.keyCtrl.text, r.valCtrl.text, r.enabled))
          .toList(),
    );
  }

  List<List<String>> _collectHeaders() {
    if (_headersRawMode) {
      final out = <List<String>>[];
      for (final line in _headersRawCtrl.text.split('\n')) {
        final idx = line.indexOf(':');
        if (idx <= 0) continue;
        out.add([line.substring(0, idx).trim(), line.substring(idx + 1).trim()]);
      }
      return out;
    }
    final out = <List<String>>[];
    for (final r in _headerRows) {
      if (!r.enabled) continue;
      final k = r.keyCtrl.text.trim();
      if (k.isEmpty) continue;
      out.add([k, r.valCtrl.text]);
    }
    return out;
  }

  void _toggleHeadersMode() {
    setState(() {
      if (!_headersRawMode) {
        _headersRawCtrl.text = _headerRows
            .where((r) => r.enabled && r.keyCtrl.text.trim().isNotEmpty)
            .map((r) => '${r.keyCtrl.text.trim()}: ${r.valCtrl.text}')
            .join('\n');
        _headersRawMode = true;
      } else {
        for (final r in _headerRows) {
          r.dispose();
        }
        _headerRows.clear();
        for (final line in _headersRawCtrl.text.split('\n')) {
          final idx = line.indexOf(':');
          if (idx <= 0) continue;
          _headerRows.add(_EditableKVRow(
            line.substring(0, idx).trim(),
            line.substring(idx + 1).trim(),
          ));
        }
        _headersRawMode = false;
      }
    });
  }

  void _formatBodyJson() {
    final raw = _bodyCtrl.text.trim();
    if (raw.isEmpty) return;
    try {
      final obj = jsonDecode(raw);
      _bodyCtrl.text = const JsonEncoder.withIndent('  ').convert(obj);
      setState(() {});
      _scheduleDraftSync();
    } catch (_) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrInvalidJson)),
      );
    }
  }

  Future<void> _loadBodyPreviewText() async {
    setState(() => _loadingPreview = true);
    try {
      final txt = await widget.api.fetchPendingBreakpointBodyText(
        id: widget.item.id,
        side: _isReq ? 'req' : 'resp',
      );
      if (!mounted) return;
      if (txt != null) {
        // 只读预览：绝不置 _bodyInline = true，防止改 Header 放行时用 64KB 截断文本覆盖真实报文
        setState(() => _previewText = txt);
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrPreviewFail)),
        );
      }
    } finally {
      if (mounted) setState(() => _loadingPreview = false);
    }
  }

  Future<void> _loadWholeBodyBytes({bool force = false}) async {
    if (_loadingBytes) return;
    if (!force && _wholeBodyBytes != null) return;
    setState(() => _loadingBytes = true);
    try {
      final bytes = await widget.api.fetchPendingBreakpointBodyBytes(
        id: widget.item.id,
        side: _side,
      );
      if (!mounted) return;
      if (bytes != null) {
        setState(() => _wholeBodyBytes = bytes);
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrBytesFail)),
        );
      }
    } finally {
      if (mounted) setState(() => _loadingBytes = false);
    }
  }

  String _formatHexDump(Uint8List bytes, {int maxBytes = 4096}) {
    final len = bytes.length > maxBytes ? maxBytes : bytes.length;
    final sb = StringBuffer();
    for (var i = 0; i < len; i += 16) {
      sb.write(i.toRadixString(16).padLeft(6, '0'));
      sb.write('  ');
      final ascii = StringBuffer();
      for (var j = 0; j < 16; j++) {
        if (i + j < len) {
          final b = bytes[i + j];
          sb.write(b.toRadixString(16).padLeft(2, '0'));
          sb.write(' ');
          ascii.write(b >= 32 && b < 127 ? String.fromCharCode(b) : '.');
        } else {
          sb.write('   ');
          ascii.write(' ');
        }
        if (j == 7) sb.write(' ');
      }
      sb.write(' ');
      sb.writeln(ascii.toString());
    }
    if (bytes.length > maxBytes) {
      sb.writeln(LocaleController.currentL10n.breakpointHexTrunc(formatBytesCompact(maxBytes), formatBytesCompact(bytes.length)));
    }
    return sb.toString();
  }

  Future<void> _exportBytes(Uint8List bytes, String fileName, String ct) async {
    final res = await NativeBridge.exportAndShareBinaryFile(
      fileName: fileName,
      base64Content: base64Encode(bytes),
      mimeType: ct.isNotEmpty ? ct : 'application/octet-stream',
      share: true,
    );
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          res['ok'] == true
              ? LocaleController.currentL10n.breakpointExportedFile(fileName)
              : LocaleController.currentL10n.captureListExportFailErr('${res['error'] ?? LocaleController.currentL10n.historyUnknownError}'),
        ),
      ),
    );
  }

  void _showImageZoomDialog(Uint8List bytes, String title) {
    showDialog<void>(
      context: context,
      builder: (dctx) => Dialog.fullscreen(
        backgroundColor: Colors.black,
        child: Stack(
          children: [
            Center(
              child: InteractiveViewer(
                minScale: 0.5,
                maxScale: 5.0,
                child: Image.memory(
                  bytes,
                  fit: BoxFit.contain,
                  errorBuilder: (_, _, _) => Text(
                    AppLocalizations.of(context)!.flowDetailImageDecodeFail,
                    style: TextStyle(color: Colors.white70),
                  ),
                ),
              ),
            ),
            SafeArea(
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                child: Row(
                  children: [
                    IconButton(
                      onPressed: () => Navigator.pop(dctx),
                      icon: const Icon(Icons.close_rounded, color: Colors.white),
                    ),
                    Expanded(
                      child: Text(
                        title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: Colors.white,
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _loadPartBytes(BpPartItem part, {bool force = false}) async {
    if (_partBusy.contains(part.index)) return;
    if (!force && _partBytesCache.containsKey(part.index)) return;
    setState(() => _partBusy.add(part.index));
    try {
      final bytes = await widget.api.fetchPendingBreakpointBodyBytes(
        id: widget.item.id,
        side: _side,
        part: part.index,
      );
      if (!mounted) return;
      if (bytes != null) {
        setState(() => _partBytesCache[part.index] = bytes);
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrPartBytes)),
        );
      }
    } finally {
      if (mounted) setState(() => _partBusy.remove(part.index));
    }
  }

  Future<void> _editTextPart(int listIndex, BpPartItem part) async {
    if (_partBusy.contains(part.index)) return;
    setState(() => _partBusy.add(part.index));
    String? text;
    try {
      text = await widget.api.fetchPendingBreakpointBodyText(
        id: widget.item.id,
        side: _side,
        part: part.index,
      );
    } finally {
      if (mounted) setState(() => _partBusy.remove(part.index));
    }
    if (!mounted) return;
    if (text == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrPartText)),
      );
      return;
    }
    final ctrl = TextEditingController(text: text);
    final saved = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: Text(
          AppLocalizations.of(dctx)!.breakpointEditPartTitle(part.index, part.name.isNotEmpty ? ' (${part.name})' : ''),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        content: SizedBox(
          width: double.maxFinite,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              OutlinedButton(
                style: OutlinedButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                ),
                onPressed: () {
                  try {
                    final obj = jsonDecode(ctrl.text.trim());
                    ctrl.text = const JsonEncoder.withIndent('  ').convert(obj);
                  } catch (_) {
                    ScaffoldMessenger.of(dctx).showSnackBar(
                      SnackBar(content: Text(AppLocalizations.of(dctx)!.breakpointErrTextNotJson)),
                    );
                  }
                },
                child: Text(AppLocalizations.of(dctx)!.breakpointJsonFormat, style: const TextStyle(fontSize: 11.5)),
              ),
              const SizedBox(height: 6),
              Flexible(
                child: TextField(
                  controller: ctrl,
                  minLines: 5,
                  maxLines: 12,
                  style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dctx),
            child: Text(AppLocalizations.of(dctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dctx, ctrl.text),
            child: Text(AppLocalizations.of(dctx)!.breakpointApplyReplace),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (saved == null || !mounted) return;
    final rawBytes = Uint8List.fromList(utf8.encode(saved));
    setState(() => _partBusy.add(part.index));
    try {
      final err = await widget.api.uploadPendingBreakpointBody(
        id: widget.item.id,
        side: _side,
        part: part.index,
        base64Data: base64Encode(rawBytes),
        filename: part.filename,
        contentType: part.contentType,
      );
      if (!mounted) return;
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      } else {
        setState(() {
          _partBytesCache[part.index] = rawBytes;
          _parts[listIndex] = part.copyWith(
            replaced: true,
            size: rawBytes.length,
            replacedSize: rawBytes.length,
            replacedName: part.filename.isNotEmpty ? part.filename : part.name,
          );
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(LocaleController.currentL10n.breakpointPartUpdated)),
        );
      }
    } finally {
      if (mounted) setState(() => _partBusy.remove(part.index));
    }
  }

  Future<void> _replacePartWithFile(int listIndex, BpPartItem part) async {
    if (_partBusy.contains(part.index)) return;
    setState(() => _partBusy.add(part.index));
    try {
      final picked = await NativeBridge.pickBinaryFile();
      if (!mounted) return;
      if (picked['ok'] != true) {
        if (picked['cancelled'] != true) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(content: Text((picked['error'] as String?) ?? LocaleController.currentL10n.historyReadFileFail(''))),
          );
        }
        return;
      }
      final fname = (picked['name'] as String?) ?? 'part.bin';
      final b64 = (picked['base64'] as String?) ?? '';
      final mime = (picked['mimeType'] as String?) ?? part.contentType;
      final err = await widget.api.uploadPendingBreakpointBody(
        id: widget.item.id,
        side: _side,
        part: part.index,
        base64Data: b64,
        filename: fname,
        contentType: mime,
      );
      if (!mounted) return;
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      } else {
        Uint8List decoded = Uint8List(0);
        try {
          decoded = base64Decode(b64.replaceAll(RegExp(r'\s+'), ''));
        } catch (_) {}
        setState(() {
          if (decoded.isNotEmpty) _partBytesCache[part.index] = decoded;
          _parts[listIndex] = part.copyWith(
            replaced: true,
            size: decoded.isNotEmpty ? decoded.length : part.size,
            replacedSize: decoded.isNotEmpty ? decoded.length : part.size,
            replacedName: fname,
          );
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(LocaleController.currentL10n.breakpointPartFileReplaced(part.index, fname))),
        );
      }
    } finally {
      if (mounted) setState(() => _partBusy.remove(part.index));
    }
  }

  Future<void> _clearPartReplacement(int listIndex, BpPartItem part) async {
    if (_partBusy.contains(part.index)) return;
    setState(() => _partBusy.add(part.index));
    try {
      final err = await widget.api.clearPendingBreakpointBody(
        id: widget.item.id,
        side: _side,
        part: part.index,
      );
      if (!mounted) return;
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      } else {
        setState(() {
          _partBytesCache.remove(part.index);
          _parts[listIndex] = part.copyWith(
            replaced: false,
            size: part.origSize,
            replacedSize: 0,
            replacedName: '',
          );
        });
      }
    } finally {
      if (mounted) setState(() => _partBusy.remove(part.index));
    }
  }

  Future<void> _replaceBodyWithFile() async {
    setState(() => _uploadingFile = true);
    try {
      final picked = await NativeBridge.pickBinaryFile();
      if (!mounted) return;
      if (picked['ok'] != true) {
        if (picked['cancelled'] != true) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(content: Text((picked['error'] as String?) ?? LocaleController.currentL10n.historyReadFileFail(''))),
          );
        }
        return;
      }
      final fname = (picked['name'] as String?) ?? 'body.bin';
      final b64 = (picked['base64'] as String?) ?? '';
      final err = await widget.api.uploadPendingBreakpointBody(
        id: widget.item.id,
        side: _side,
        base64Data: b64,
        filename: fname,
        contentType: (picked['mimeType'] as String?) ?? '',
      );
      if (!mounted) return;
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      } else {
        Uint8List? nextBytes;
        try {
          nextBytes = base64Decode(b64);
        } catch (_) {}
        setState(() {
          _hasFileReplacement = true;
          _replacedFileName = fname;
          if (nextBytes != null) _wholeBodyBytes = nextBytes;
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(LocaleController.currentL10n.breakpointBodyFileReplaced(fname))),
        );
      }
    } finally {
      if (mounted) setState(() => _uploadingFile = false);
    }
  }

  Future<void> _clearFileReplacement() async {
    final err = await widget.api.clearPendingBreakpointBody(
      id: widget.item.id,
      side: _side,
    );
    if (!mounted) return;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      setState(() {
        _hasFileReplacement = false;
        _replacedFileName = '';
        _wholeBodyBytes = null;
      });
      if (_parts.isEmpty && !_bodyInline && _isImageBody) {
        await _loadWholeBodyBytes(force: true);
      }
    }
  }

  Future<void> _submit(String action) async {
    _draftTimer?.cancel();
    setState(() => _submitting = true);
    final finalBody = _bodyFormMode ? _serializeFormRows() : _bodyCtrl.text;
    final omitBody = _parts.isNotEmpty || _hasFileReplacement || !_bodyInline;
    String? err;
    if (action == 'abort') {
      err = await widget.api.resolveBreakpoint(
        widget.item.id,
        action: 'abort',
        noEdits: true,
      );
    } else if (_isReq) {
      err = await widget.api.resolveBreakpoint(
        widget.item.id,
        action: 'resume',
        method: _method,
        url: _firstCtrl.text.trim(),
        reqHeaders: _collectHeaders(),
        reqBody: omitBody ? null : finalBody,
      );
    } else {
      err = await widget.api.resolveBreakpoint(
        widget.item.id,
        action: 'resume',
        statusCode:
            int.tryParse(_firstCtrl.text.trim()) ?? widget.item.statusCode,
        statusText: _statusTextCtrl.text.trim(),
        respHeaders: _collectHeaders(),
        respBody: omitBody ? null : finalBody,
      );
    }
    if (!mounted) return;
    setState(() => _submitting = false);
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      Navigator.pop(context, true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final p = widget.item;
    final bodyKind = _isReq ? p.reqBodyKind : p.respBodyKind;
    final bodySize = _isReq ? p.reqBodySize : p.respBodySize;
    final bodyCt = _isReq ? p.reqContentType : p.respContentType;

    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: 0.88,
      minChildSize: 0.52,
      maxChildSize: 0.96,
      builder: (ctx, scrollCtrl) {
        return Padding(
          padding: EdgeInsets.fromLTRB(
            16,
            0,
            16,
            MediaQuery.of(ctx).viewInsets.bottom + 16,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: _isReq ? AppLocalizations.of(context)!.breakpointExecTitleReq : AppLocalizations.of(context)!.breakpointExecTitleResp,
                subtitle: p.ruleName.isNotEmpty ? p.ruleName : p.url,
                trailing: _buildDraftPill(),
              ),
              const SizedBox(height: 10),
              QingSegmentedTabs<String>(
                items: [
                  ('basic', _isReq ? AppLocalizations.of(context)!.breakpointTabUrlParams : AppLocalizations.of(context)!.breakpointTabStatus),
                  ('headers', _isReq ? AppLocalizations.of(context)!.captureListFieldReqHeader : AppLocalizations.of(context)!.captureListFieldRespHeader),
                  ('body', _isReq ? AppLocalizations.of(context)!.captureListFieldReqBody : AppLocalizations.of(context)!.captureListFieldRespBody),
                ],
                selected: _tab,
                onChanged: (v) => setState(() => _tab = v),
              ),
              const SizedBox(height: 12),
              Expanded(
                child: ListView(
                  controller: scrollCtrl,
                  children: [
                    if (_tab == 'basic') ...[
                      if (_isReq) ...[
                        Row(
                          children: [
                            SizedBox(
                              width: 104,
                              child: DropdownButtonFormField<String>(
                                initialValue: _method,
                                isExpanded: true,
                                decoration: InputDecoration(
                                  labelText: AppLocalizations.of(context)!.captureListMethodLabel,
                                  isDense: true,
                                ),
                                items: _methods
                                    .map((m) => DropdownMenuItem(
                                        value: m, child: Text(m)))
                                    .toList(),
                                onChanged: (v) {
                                  if (v != null) {
                                    setState(() => _method = v);
                                    _scheduleDraftSync();
                                  }
                                },
                              ),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: TextField(
                                controller: _firstCtrl,
                                onChanged: (v) {
                                  if (!_syncingUrl) {
                                    setState(() => _rebuildQueryFromUrl(v));
                                  }
                                  _scheduleDraftSync();
                                },
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  fontFamily: 'monospace',
                                ),
                                decoration: InputDecoration(
                                  labelText: AppLocalizations.of(context)!.breakpointLblReqUrl,
                                  isDense: true,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 12),
                        QingSectionHeader(
                          title: AppLocalizations.of(context)!.flowDetailSecQuery(_queryRows.length),
                          trailing: TextButton.icon(
                            onPressed: () => setState(() {
                              _queryRows.add(_EditableKVRow('', ''));
                            }),
                            icon: const Icon(Icons.add_rounded, size: 16),
                            label: Text(AppLocalizations.of(context)!.breakpointAddParam),
                          ),
                        ),
                        if (_queryRows.isEmpty)
                          Padding(
                            padding: const EdgeInsets.symmetric(vertical: 8),
                            child: Text(
                              AppLocalizations.of(context)!.breakpointNoQueryParams,
                              style: TextStyle(
                                fontSize: 12,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          )
                        else
                          for (var i = 0; i < _queryRows.length; i++)
                            _buildKVInputRow(
                              row: _queryRows[i],
                              keyHint: 'Key',
                              valHint: 'Value',
                              onChanged: _syncUrlFromQuery,
                              onDelete: () {
                                setState(() {
                                  _queryRows[i].dispose();
                                  _queryRows.removeAt(i);
                                  _syncUrlFromQuery();
                                });
                              },
                            ),
                      ] else ...[
                        Row(
                          children: [
                            SizedBox(
                              width: 112,
                              child: TextField(
                                controller: _firstCtrl,
                                keyboardType: TextInputType.number,
                                onChanged: (_) => _scheduleDraftSync(),
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  fontFamily: 'monospace',
                                ),
                                decoration: InputDecoration(
                                  labelText: AppLocalizations.of(context)!.breakpointLblStatusCode,
                                  isDense: true,
                                ),
                              ),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: TextField(
                                controller: _statusTextCtrl,
                                onChanged: (_) => _scheduleDraftSync(),
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  fontFamily: 'monospace',
                                ),
                                decoration: InputDecoration(
                                  labelText: AppLocalizations.of(context)!.breakpointLblStatusPhrase,
                                  isDense: true,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ] else if (_tab == 'headers') ...[
                      Row(
                        children: [
                          Text(
                            AppLocalizations.of(context)!.breakpointHeadersCountMode(_isReq ? AppLocalizations.of(context)!.captureListFieldReqHeader : AppLocalizations.of(context)!.captureListFieldRespHeader, _headersRawMode ? AppLocalizations.of(context)!.breakpointModeText : '${_headerRows.length}'),
                            style: const TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          const Spacer(),
                          TextButton(
                            onPressed: _toggleHeadersMode,
                            child: Text(_headersRawMode ? AppLocalizations.of(context)!.breakpointSwitchKvTable : AppLocalizations.of(context)!.breakpointSwitchRawText),
                          ),
                          if (!_headersRawMode)
                            TextButton.icon(
                              onPressed: () => setState(
                                () => _headerRows.add(_EditableKVRow('', '')),
                              ),
                              icon: const Icon(Icons.add_rounded, size: 16),
                              label: Text(AppLocalizations.of(context)!.breakpointAddShort),
                            ),
                        ],
                      ),
                      if (_headersRawMode)
                        TextField(
                          controller: _headersRawCtrl,
                          onChanged: (_) => _scheduleDraftSync(),
                          minLines: 6,
                          maxLines: 14,
                          style: const TextStyle(
                            fontSize: 12,
                            fontFamily: 'monospace',
                          ),
                          decoration: InputDecoration(
                            hintText: AppLocalizations.of(context)!.breakpointRawHeadersHint,
                          ),
                        )
                      else ...[
                        for (var i = 0; i < _headerRows.length; i++)
                          _buildKVInputRow(
                            row: _headerRows[i],
                            keyHint: 'Header',
                            valHint: 'Value',
                            onChanged: _scheduleDraftSync,
                            onDelete: () {
                              setState(() {
                                _headerRows[i].dispose();
                                _headerRows.removeAt(i);
                              });
                              _scheduleDraftSync();
                            },
                          ),
                      ],
                    ] else ...[
                      if (_hasFileReplacement)
                        Container(
                          width: double.infinity,
                          margin: const EdgeInsets.only(bottom: 8),
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 8,
                          ),
                          decoration: BoxDecoration(
                            color: const Color(0xFF16A34A)
                                .withValues(alpha: 0.14),
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                children: [
                                  const Icon(Icons.check_circle_rounded,
                                      color: Color(0xFF16A34A), size: 18),
                                  const SizedBox(width: 8),
                                  Expanded(
                                    child: Text(
                                      AppLocalizations.of(context)!.breakpointReplacedWithLocalFile(_replacedFileName.isNotEmpty ? '：$_replacedFileName' : ''),
                                      style: const TextStyle(
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                        color: Color(0xFF16A34A),
                                      ),
                                    ),
                                  ),
                                  TextButton(
                                    onPressed: _clearFileReplacement,
                                    child: Text(AppLocalizations.of(context)!.breakpointUndo),
                                  ),
                                ],
                              ),
                              if (_isImageBody && _wholeBodyBytes != null)
                                Padding(
                                  padding: const EdgeInsets.only(top: 6),
                                  child: GestureDetector(
                                    onTap: () => _showImageZoomDialog(
                                      _wholeBodyBytes!,
                                      _replacedFileName.isNotEmpty
                                          ? _replacedFileName
                                          : AppLocalizations.of(context)!.breakpointReplaceImagePreview,
                                    ),
                                    child: ConstrainedBox(
                                      constraints:
                                          const BoxConstraints(maxHeight: 160),
                                      child: Image.memory(
                                        _wholeBodyBytes!,
                                        fit: BoxFit.contain,
                                        errorBuilder: (_, _, _) =>
                                            const SizedBox.shrink(),
                                      ),
                                    ),
                                  ),
                                ),
                            ],
                          ),
                        ),
                      if (_parts.isNotEmpty) ...[
                        Row(
                          children: [
                            Expanded(
                              child: Text(
                                AppLocalizations.of(context)!.breakpointMultipartMeta(_parts.length, formatBytesCompact(bodySize)),
                                style: const TextStyle(
                                  fontSize: 13,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                            TextButton.icon(
                              style: TextButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed:
                                  _uploadingFile ? null : _replaceBodyWithFile,
                              icon: const Icon(Icons.upload_file_rounded,
                                  size: 16),
                              label: Text(AppLocalizations.of(context)!.breakpointReplaceWhole,
                                  style: TextStyle(fontSize: 12)),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        for (var i = 0; i < _parts.length; i++)
                          _buildPartCard(i, _parts[i], theme, accent),
                      ] else ...[
                        Wrap(
                          spacing: 6,
                          runSpacing: 6,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Text(
                              '${_isReq ? AppLocalizations.of(context)!.captureListFieldReqBody : AppLocalizations.of(context)!.captureListFieldRespBody} (${formatBytesCompact(bodySize)})',
                              style: const TextStyle(
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            if (_isReq && _bodyInline && !_hasFileReplacement)
                              FilterChip(
                                label: Text(
                                  _bodyFormMode ? AppLocalizations.of(context)!.breakpointFormKvMode : AppLocalizations.of(context)!.breakpointSwitchFormKv,
                                  style: TextStyle(
                                    fontSize: 11.5,
                                    color: _bodyFormMode
                                        ? inkOnAccent(accent)
                                        : null,
                                  ),
                                ),
                                selected: _bodyFormMode,
                                selectedColor: accent,
                                showCheckmark: false,
                                visualDensity: VisualDensity.compact,
                                onSelected: (v) {
                                  setState(() {
                                    if (v) {
                                      _loadFormRowsFromBody(_bodyCtrl.text);
                                      if (_formRows.isEmpty) {
                                        _formRows.add(_EditableKVRow('', ''));
                                      }
                                      _bodyFormMode = true;
                                    } else {
                                      _bodyCtrl.text = _serializeFormRows();
                                      _bodyFormMode = false;
                                    }
                                  });
                                },
                              ),
                            if (_bodyInline &&
                                !_hasFileReplacement &&
                                !_bodyFormMode)
                              OutlinedButton(
                                style: OutlinedButton.styleFrom(
                                  visualDensity: VisualDensity.compact,
                                ),
                                onPressed: _formatBodyJson,
                                child: Text(AppLocalizations.of(context)!.breakpointJsonFormat,
                                    style: TextStyle(fontSize: 11.5)),
                              ),
                            TextButton.icon(
                              style: TextButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed:
                                  _uploadingFile ? null : _replaceBodyWithFile,
                              icon: _uploadingFile
                                  ? const SizedBox(
                                      width: 14,
                                      height: 14,
                                      child: CircularProgressIndicator(
                                        strokeWidth: 2,
                                      ),
                                    )
                                  : const Icon(Icons.upload_file_rounded,
                                      size: 16),
                              label: Text(AppLocalizations.of(context)!.breakpointPickFileReplace,
                                  style: TextStyle(fontSize: 12)),
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        if (_hasFileReplacement)
                          const SizedBox.shrink()
                        else if (!_bodyInline)
                          Container(
                            width: double.infinity,
                            padding: const EdgeInsets.all(12),
                            decoration: BoxDecoration(
                              color: theme.colorScheme.surfaceContainerHighest
                                  .withValues(alpha: 0.55),
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  AppLocalizations.of(context)!.breakpointNonInlineBody(bodyKind.isEmpty ? 'binary' : bodyKind, bodyCt.isNotEmpty ? ' · $bodyCt' : '', formatBytesCompact(bodySize)),
                                  style: const TextStyle(fontSize: 12.5),
                                ),
                                if (_isImageBody &&
                                    _wholeBodyBytes != null) ...[
                                  const SizedBox(height: 8),
                                  GestureDetector(
                                    onTap: () => _showImageZoomDialog(
                                      _wholeBodyBytes!,
                                      AppLocalizations.of(context)!.breakpointImagePreviewSize(formatBytesCompact(_wholeBodyBytes!.length)),
                                    ),
                                    child: ClipRRect(
                                      borderRadius: BorderRadius.circular(8),
                                      child: Container(
                                        width: double.infinity,
                                        color: theme.colorScheme.surface,
                                        padding: const EdgeInsets.all(6),
                                        child: ConstrainedBox(
                                          constraints: const BoxConstraints(
                                              maxHeight: 180),
                                          child: Image.memory(
                                            _wholeBodyBytes!,
                                            fit: BoxFit.contain,
                                            errorBuilder: (_, _, _) =>
                                                Padding(
                                              padding: EdgeInsets.all(12),
                                              child: Text(
                                                AppLocalizations.of(context)!.breakpointImageDecodeHint,
                                                style: TextStyle(fontSize: 12),
                                              ),
                                            ),
                                          ),
                                        ),
                                      ),
                                    ),
                                  ),
                                  const SizedBox(height: 4),
                                  Text(
                                    AppLocalizations.of(context)!.breakpointTapZoomImage,
                                    style: TextStyle(
                                      fontSize: 11,
                                      color: theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                ],
                                const SizedBox(height: 8),
                                Wrap(
                                  spacing: 8,
                                  runSpacing: 6,
                                  children: [
                                    OutlinedButton.icon(
                                      onPressed: _loadingPreview
                                          ? null
                                          : _loadBodyPreviewText,
                                      icon: const Icon(
                                          Icons.visibility_outlined,
                                          size: 16),
                                      label: Text(_loadingPreview
                                          ? AppLocalizations.of(context)!.historyLoading
                                          : AppLocalizations.of(context)!.breakpointFirst64kText),
                                    ),
                                    OutlinedButton.icon(
                                      onPressed: _loadingBytes
                                          ? null
                                          : () async {
                                              await _loadWholeBodyBytes();
                                              if (mounted &&
                                                  _wholeBodyBytes != null) {
                                                setState(
                                                    () => _showHex = !_showHex);
                                              }
                                            },
                                      icon: const Icon(Icons.data_object_rounded,
                                          size: 16),
                                      label: Text(_showHex ? AppLocalizations.of(context)!.breakpointHideHex : AppLocalizations.of(context)!.breakpointShowHex),
                                    ),
                                    OutlinedButton.icon(
                                      onPressed: _loadingBytes
                                          ? null
                                          : () async {
                                              await _loadWholeBodyBytes();
                                              final b = _wholeBodyBytes;
                                              if (mounted && b != null) {
                                                await _exportBytes(
                                                  b,
                                                  'bp_${p.id}_$_side.bin',
                                                  bodyCt,
                                                );
                                              }
                                            },
                                      icon: const Icon(Icons.download_rounded,
                                          size: 16),
                                      label: Text(AppLocalizations.of(context)!.breakpointExportBinary),
                                    ),
                                    FilledButton.tonalIcon(
                                      onPressed: _uploadingFile
                                          ? null
                                          : _replaceBodyWithFile,
                                      icon: const Icon(
                                          Icons.upload_file_rounded,
                                          size: 16),
                                      label: Text(AppLocalizations.of(context)!.breakpointReplaceWithLocal),
                                    ),
                                  ],
                                ),
                                if (_previewText != null) ...[
                                  const SizedBox(height: 8),
                                  Text(
                                    AppLocalizations.of(context)!.breakpointReadonly64kHint,
                                    style: TextStyle(
                                      fontSize: 11,
                                      fontWeight: FontWeight.w600,
                                      color: theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                  const SizedBox(height: 4),
                                  Container(
                                    width: double.infinity,
                                    constraints:
                                        const BoxConstraints(maxHeight: 220),
                                    padding: const EdgeInsets.all(8),
                                    decoration: BoxDecoration(
                                      color: theme.colorScheme.surface,
                                      borderRadius: BorderRadius.circular(8),
                                    ),
                                    child: SingleChildScrollView(
                                      child: SelectableText(
                                        _previewText!,
                                        style: const TextStyle(
                                          fontSize: 11.5,
                                          fontFamily: 'monospace',
                                          height: 1.38,
                                        ),
                                      ),
                                    ),
                                  ),
                                ],
                                if (_showHex && _wholeBodyBytes != null) ...[
                                  const SizedBox(height: 8),
                                  Container(
                                    width: double.infinity,
                                    padding: const EdgeInsets.all(8),
                                    decoration: BoxDecoration(
                                      color: theme.colorScheme.surface,
                                      borderRadius: BorderRadius.circular(8),
                                    ),
                                    child: SingleChildScrollView(
                                      scrollDirection: Axis.horizontal,
                                      child: SelectableText(
                                        _formatHexDump(_wholeBodyBytes!),
                                        style: const TextStyle(
                                          fontSize: 10.5,
                                          fontFamily: 'monospace',
                                          height: 1.35,
                                        ),
                                      ),
                                    ),
                                  ),
                                ],
                              ],
                            ),
                          )
                        else if (_bodyFormMode) ...[
                          Row(
                            children: [
                              Expanded(
                                child: Text(
                                  AppLocalizations.of(context)!.breakpointFormFieldsSec(_formRows.length),
                                  style: TextStyle(
                                    fontSize: 11.5,
                                    color: theme.colorScheme.onSurfaceVariant,
                                  ),
                                ),
                              ),
                              TextButton.icon(
                                onPressed: () => setState(
                                  () => _formRows.add(_EditableKVRow('', '')),
                                ),
                                icon: const Icon(Icons.add_rounded, size: 16),
                                label: Text(AppLocalizations.of(context)!.breakpointAddField),
                              ),
                            ],
                          ),
                          for (var i = 0; i < _formRows.length; i++)
                            _buildKVInputRow(
                              row: _formRows[i],
                              keyHint: AppLocalizations.of(context)!.breakpointKeyHint,
                              valHint: AppLocalizations.of(context)!.breakpointValHint,
                              showJsonDialogBtn: true,
                              onChanged: () {
                                setState(() {});
                                _scheduleDraftSync();
                              },
                              onDelete: () {
                                setState(() {
                                  _formRows[i].dispose();
                                  _formRows.removeAt(i);
                                });
                                _scheduleDraftSync();
                              },
                            ),
                        ] else
                          TextField(
                            controller: _bodyCtrl,
                            onChanged: (_) => _scheduleDraftSync(),
                            minLines: 8,
                            maxLines: 16,
                            style: const TextStyle(
                              fontSize: 12,
                              fontFamily: 'monospace',
                              height: 1.4,
                            ),
                          ),
                      ],
                    ],
                  ],
                ),
              ),
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: const Color(0xFFEF4444),
                      ),
                      onPressed: _submitting ? null : () => _submit('abort'),
                      child: Text(AppLocalizations.of(context)!.breakpointAbortReq),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 2,
                    child: FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: accent,
                        foregroundColor: inkOnAccent(accent),
                      ),
                      onPressed: _submitting ? null : () => _submit('resume'),
                      child: Text(
                        AppLocalizations.of(context)!.breakpointApplyResume,
                        style: TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
        );
      },
    );
  }

  Widget? _buildDraftPill() {
    if (_draftState.isEmpty) return null;
    final (label, color) = switch (_draftState) {
      'syncing' => (AppLocalizations.of(context)!.breakpointSyncing, const Color(0xFF64748B)),
      'synced' => (AppLocalizations.of(context)!.breakpointSynced, const Color(0xFF16A34A)),
      'gone' => (AppLocalizations.of(context)!.breakpointGone, const Color(0xFFD97706)),
      _ => ('', Colors.transparent),
    };
    if (label.isEmpty) return null;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: TextStyle(
          fontSize: 10.5,
          fontWeight: FontWeight.w600,
          color: color,
        ),
      ),
    );
  }

  Widget _buildPartCard(
    int listIndex,
    BpPartItem part,
    ThemeData theme,
    Color accent,
  ) {
    final busy = _partBusy.contains(part.index);
    final cachedBytes = _partBytesCache[part.index];
    final title = part.filename.isNotEmpty
        ? '#${part.index} ${part.name} (${part.filename})'
        : '#${part.index} ${part.name.isNotEmpty ? part.name : "part"}';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.45),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: part.replaced
              ? const Color(0xFF16A34A).withValues(alpha: 0.45)
              : theme.dividerColor.withValues(alpha: 0.25),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              if (part.replaced) ...[
                const SizedBox(width: 6),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                  decoration: BoxDecoration(
                    color: const Color(0xFF16A34A).withValues(alpha: 0.14),
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(
                    AppLocalizations.of(context)!.breakpointReplacedTag,
                    style: TextStyle(
                      fontSize: 10,
                      fontWeight: FontWeight.w700,
                      color: Color(0xFF16A34A),
                    ),
                  ),
                ),
              ],
            ],
          ),
          const SizedBox(height: 2),
          Text(
            '${part.contentType.isNotEmpty ? part.contentType : "application/octet-stream"} · ${formatBytesCompact(part.size)}',
            style: TextStyle(
              fontSize: 11,
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          if (part.isImage && cachedBytes != null) ...[
            const SizedBox(height: 6),
            GestureDetector(
              onTap: () => _showImageZoomDialog(cachedBytes, title),
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxHeight: 140),
                child: Image.memory(
                  cachedBytes,
                  fit: BoxFit.contain,
                  errorBuilder: (_, _, _) => const SizedBox.shrink(),
                ),
              ),
            ),
          ],
          const SizedBox(height: 6),
          Wrap(
            spacing: 6,
            runSpacing: 4,
            children: [
              if (part.isImage)
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: busy ? null : () => _loadPartBytes(part),
                  child: Text(AppLocalizations.of(context)!.breakpointPreviewImg, style: const TextStyle(fontSize: 11.5)),
                ),
              if (part.isText)
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: busy ? null : () => _editTextPart(listIndex, part),
                  child: Text(AppLocalizations.of(context)!.breakpointEditText, style: const TextStyle(fontSize: 11.5)),
                ),
              OutlinedButton(
                style: OutlinedButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                ),
                onPressed:
                    busy ? null : () => _replacePartWithFile(listIndex, part),
                child: Text(AppLocalizations.of(context)!.breakpointReplaceFile, style: const TextStyle(fontSize: 11.5)),
              ),
              OutlinedButton(
                style: OutlinedButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                ),
                onPressed: busy
                    ? null
                    : () async {
                        await _loadPartBytes(part);
                        final b = _partBytesCache[part.index];
                        if (mounted && b != null) {
                          final fname = part.filename.isNotEmpty
                              ? part.filename
                              : 'part_${part.index}.bin';
                          await _exportBytes(b, fname, part.contentType);
                        }
                      },
                child: Text(AppLocalizations.of(context)!.historyActionExport, style: const TextStyle(fontSize: 11.5)),
              ),
              if (part.replaced)
                TextButton(
                  style: TextButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    foregroundColor: accent,
                  ),
                  onPressed: busy
                      ? null
                      : () => _clearPartReplacement(listIndex, part),
                  child: Text(AppLocalizations.of(context)!.breakpointUndo, style: const TextStyle(fontSize: 11.5)),
                ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildKVInputRow({
    required _EditableKVRow row,
    required String keyHint,
    required String valHint,
    required VoidCallback onChanged,
    required VoidCallback onDelete,
    bool showJsonDialogBtn = false,
  }) {
    final isJson = showJsonDialogBtn && looksLikeJsonText(row.valCtrl.text);
    return Padding(
      padding: const EdgeInsets.only(bottom: 7),
      child: Row(
        children: [
          SizedBox(
            width: 30,
            child: Checkbox(
              value: row.enabled,
              visualDensity: VisualDensity.compact,
              onChanged: (v) {
                setState(() => row.enabled = v ?? true);
                onChanged();
              },
            ),
          ),
          Expanded(
            flex: 2,
            child: TextField(
              controller: row.keyCtrl,
              onChanged: (_) => onChanged(),
              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
              decoration: InputDecoration(
                hintText: keyHint,
                isDense: true,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
              ),
            ),
          ),
          const SizedBox(width: 5),
          Expanded(
            flex: 3,
            child: TextField(
              controller: row.valCtrl,
              onChanged: (_) => onChanged(),
              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
              decoration: InputDecoration(
                hintText: valHint,
                isDense: true,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
              ),
            ),
          ),
          if (showJsonDialogBtn)
            IconButton(
              tooltip: isJson ? AppLocalizations.of(context)!.breakpointFmtEditJsonTip : AppLocalizations.of(context)!.breakpointEditJsonTip,
              visualDensity: VisualDensity.compact,
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints(minWidth: 32, minHeight: 32),
              icon: Icon(
                Icons.data_object_rounded,
                size: 17,
                color: isJson ? const Color(0xFF0EA5E9) : null,
              ),
              onPressed: () async {
                final edited = await showJsonFormatterDialog(
                  context,
                  title:
                      AppLocalizations.of(context)!.breakpointEditFormJsonTitle(row.keyCtrl.text.trim().isEmpty ? AppLocalizations.of(context)!.flowDetailFieldDefault : row.keyCtrl.text.trim()),
                  initialText: row.valCtrl.text,
                );
                if (edited != null && mounted) {
                  setState(() => row.valCtrl.text = edited);
                  onChanged();
                }
              },
            ),
          IconButton(
            tooltip: AppLocalizations.of(context)!.breakpointDeleteRowTip,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(minWidth: 30, minHeight: 32),
            icon: const Icon(Icons.close_rounded, size: 17),
            onPressed: onDelete,
          ),
        ],
      ),
    );
  }
}

class _BreakpointRuleSheet extends StatefulWidget {
  final BreakpointRule? existing;
  final FlowItem? prefillFlow;
  final KernelApi api;
  final List<String> folders;
  final String defaultFolder;

  const _BreakpointRuleSheet({
    this.existing,
    this.prefillFlow,
    required this.api,
    required this.folders,
    this.defaultFolder = '',
  });

  @override
  State<_BreakpointRuleSheet> createState() => _BreakpointRuleSheetState();
}

class _BreakpointRuleSheetState extends State<_BreakpointRuleSheet> {
  static const _methods = [
    '',
    'GET',
    'POST',
    'PUT',
    'DELETE',
    'PATCH',
    'HEAD',
    'OPTIONS',
  ];

  late String _folder;
  late bool _useFilter;
  late String _method;
  late String _matchType;
  late bool _wildcard;
  late bool _onReq;
  late bool _onResp;
  late final TextEditingController _nameCtrl;
  late final TextEditingController _urlCtrl;
  late final TextEditingController _filterCtrl;

  bool _validating = false;
  String? _filterCheckMsg;
  bool _filterCheckOk = true;

  @override
  void initState() {
    super.initState();
    final e = widget.existing;
    final pf = e == null ? widget.prefillFlow : null;
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _useFilter = (e?.filter.trim().isNotEmpty ?? false);
    _method = e?.method ?? (pf?.method.toUpperCase() ?? '');
    if (!_methods.contains(_method)) _method = '';
    _matchType = (e?.matchType.isNotEmpty == true) ? e!.matchType : 'any';
    _wildcard = e?.wildcardEnabled ?? true;
    _onReq = e?.onRequest ?? true;
    _onResp = e?.onResponse ?? (pf != null);

    final prefillUrl = pf == null
        ? '*example.com*'
        : (pf.url.contains('?') ? '${pf.url.split('?').first}*' : pf.url);
    _nameCtrl = TextEditingController(
      text: e?.name ?? (pf != null ? LocaleController.currentL10n.breakpointDefaultNamePrefix('${pf.host}${pf.path}') : ''),
    );
    _urlCtrl = TextEditingController(text: e?.urlPattern ?? prefillUrl);
    _filterCtrl = TextEditingController(text: e?.filter ?? '');
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    _urlCtrl.dispose();
    _filterCtrl.dispose();
    super.dispose();
  }

  Future<void> _validateFilterExpr() async {
    final expr = _filterCtrl.text.trim();
    if (expr.isEmpty) {
      setState(() {
        _filterCheckOk = false;
        _filterCheckMsg = LocaleController.currentL10n.breakpointFilterEnterExpr;
      });
      return;
    }
    setState(() => _validating = true);
    try {
      final err = await widget.api.validateFilter(expr);
      if (!mounted) return;
      setState(() {
        _filterCheckOk = err == null;
        _filterCheckMsg = err ?? LocaleController.currentL10n.breakpointFilterValidOk;
      });
    } finally {
      if (mounted) setState(() => _validating = false);
    }
  }

  Future<void> _save() async {
    final filterExpr = _useFilter ? _filterCtrl.text.trim() : '';
    final pat = _urlCtrl.text.trim();
    if (_useFilter) {
      if (filterExpr.isEmpty) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrNeedFilter)),
        );
        return;
      }
      final err = await widget.api.validateFilter(filterExpr);
      if (!mounted) return;
      if (err != null) {
        setState(() {
          _filterCheckOk = false;
          _filterCheckMsg = err;
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrFilterSyntax(err))),
        );
        return;
      }
    } else if (pat.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrNeedUrlMatch)),
      );
      return;
    }
    if (!_onReq && !_onResp) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.breakpointErrNeedPhase)),
      );
      return;
    }
    Navigator.pop(
      context,
      BreakpointRule(
        id: widget.existing?.id ??
            'bp-${DateTime.now().millisecondsSinceEpoch}',
        name: _nameCtrl.text.trim().isNotEmpty
            ? _nameCtrl.text.trim()
            : (filterExpr.isNotEmpty ? filterExpr : pat),
        enabled: widget.existing?.enabled ?? true,
        method: _useFilter ? '' : _method,
        urlPattern: _useFilter ? '' : pat,
        matchType: _useFilter ? '' : (_matchType == 'any' ? '' : _matchType),
        wildcardEnabled: _useFilter ? null : _wildcard,
        filter: filterExpr,
        onRequest: _onReq,
        onResponse: _onResp,
        folder: _folder,
        extra: widget.existing?.extra ?? const {},
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return Padding(
      padding: EdgeInsets.fromLTRB(
        16,
        0,
        16,
        MediaQuery.of(context).viewInsets.bottom + 20,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            QingSheetHeader(
              title: widget.existing == null ? AppLocalizations.of(context)!.breakpointEditorNewTitle : AppLocalizations.of(context)!.breakpointEditorEditTitle,
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: _nameCtrl,
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.gatewayRuleNameLabel,
                      isDense: true,
                    ),
                  ),
                ),
                if (widget.folders.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _folder,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.gatewayFolderLabel,
                        isDense: true,
                      ),
                      items: [
                        DropdownMenuItem(value: '', child: Text(AppLocalizations.of(context)!.gatewayRootShort)),
                        ...widget.folders.map((f) => DropdownMenuItem(
                            value: f,
                            child: Text(f, overflow: TextOverflow.ellipsis))),
                      ],
                      onChanged: (v) => setState(() => _folder = v ?? ''),
                    ),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 12),
            QingSegmentedTabs<bool>(
              items: [
                (false, AppLocalizations.of(context)!.breakpointModeStdUrl),
                (true, AppLocalizations.of(context)!.breakpointModeAdvFilter),
              ],
              selected: _useFilter,
              onChanged: (v) => setState(() => _useFilter = v),
            ),
            const SizedBox(height: 10),
            if (!_useFilter) ...[
              Row(
                children: [
                  SizedBox(
                    width: 96,
                    child: DropdownButtonFormField<String>(
                      initialValue: _method,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.captureListMethodLabel,
                        isDense: true,
                      ),
                      items: _methods
                          .map((m) => DropdownMenuItem(
                              value: m, child: Text(m.isEmpty ? 'ANY' : m)))
                          .toList(),
                      onChanged: (v) => setState(() => _method = v ?? ''),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _matchType,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.breakpointMatchDimLabel,
                        isDense: true,
                      ),
                      items: [
                        DropdownMenuItem(value: 'any', child: Text(AppLocalizations.of(context)!.breakpointDimAny)),
                        DropdownMenuItem(value: 'url', child: Text(AppLocalizations.of(context)!.breakpointDimUrl)),
                        DropdownMenuItem(value: 'host', child: Text(AppLocalizations.of(context)!.breakpointDimHost)),
                        DropdownMenuItem(value: 'regex', child: Text(AppLocalizations.of(context)!.breakpointDimRegex)),
                      ],
                      onChanged: (v) =>
                          setState(() => _matchType = v ?? 'any'),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _urlCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.breakpointUrlHostMatch,
                  isDense: true,
                ),
              ),
              if (_matchType != 'regex')
                SwitchListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Text(AppLocalizations.of(context)!.breakpointEnableWildcard,
                      style: TextStyle(fontSize: 12.5)),
                  value: _wildcard,
                  onChanged: (v) => setState(() => _wildcard = v),
                ),
            ] else ...[
              TextField(
                controller: _filterCtrl,
                minLines: 2,
                maxLines: 4,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.breakpointFilterExprLabel,
                  hintText: AppLocalizations.of(context)!.breakpointFilterExprHint,
                ),
              ),
              const SizedBox(height: 6),
              Row(
                children: [
                  OutlinedButton.icon(
                    onPressed: _validating ? null : _validateFilterExpr,
                    icon: const Icon(Icons.check_circle_outline, size: 16),
                    label: Text(_validating ? AppLocalizations.of(context)!.breakpointValidating : AppLocalizations.of(context)!.breakpointValidateExpr),
                  ),
                  const SizedBox(width: 8),
                  if (_filterCheckMsg != null)
                    Expanded(
                      child: Text(
                        _filterCheckMsg!,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: _filterCheckOk
                              ? const Color(0xFF16A34A)
                              : const Color(0xFFDC2626),
                        ),
                      ),
                    ),
                ],
              ),
            ],
            const SizedBox(height: 8),
            SwitchListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              title: Text(AppLocalizations.of(context)!.breakpointInterceptReq),
              value: _onReq,
              onChanged: (v) => setState(() => _onReq = v),
            ),
            SwitchListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              title: Text(AppLocalizations.of(context)!.breakpointInterceptResp),
              value: _onResp,
              onChanged: (v) => setState(() => _onResp = v),
            ),
            const SizedBox(height: 12),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onPressed: _save,
                child: Text(AppLocalizations.of(context)!.breakpointSaveRuleBtn,
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
