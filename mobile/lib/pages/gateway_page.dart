import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 网关访问控制管理页（与桌面端全量对齐）：
/// - 实时搜索、文件夹分组与整组启停/排序、多选批量管理、单条重命名/复制/移动/优先级上下移
/// - 原生配置导入导出（与桌面端 100% 互通）
/// - L4 / L7 动作策略与多目标规则编辑器
class GatewayPage extends StatefulWidget {
  final CaptureController ctrl;
  final FlowItem? prefillFlow;

  const GatewayPage({super.key, required this.ctrl, this.prefillFlow});

  @override
  State<GatewayPage> createState() => _GatewayPageState();
}

class _GatewayPageState extends State<GatewayPage> {
  final TextEditingController _searchCtrl = TextEditingController();

  GatewayConfigData _cfg = GatewayConfigData();
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;

  String _selectedFolder = '__ALL__';
  String _searchQuery = '';
  bool _selectMode = false;
  final Set<String> _selectedIds = <String>{};
  bool _prefillHandled = false;

  static Map<String, String> get _actionLabels => {
    'allow': LocaleController.currentL10n.gatewayActAllow,
    'bypass': LocaleController.currentL10n.gatewayActBypass,
    'block': LocaleController.currentL10n.gatewayActBlockOut,
    'blockIn': LocaleController.currentL10n.gatewayActBlockIn,
    'suspend': LocaleController.currentL10n.gatewayActSuspendOut,
    'suspendIn': LocaleController.currentL10n.gatewayActSuspendIn,
  };

  static Map<String, String> get _ruleTypeLabels => {
    'domain': LocaleController.currentL10n.gatewayTypeDomain,
    'ip': 'IP/CIDR',
    'http': 'HTTP',
    'ws': 'WebSocket',
  };

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final data = await widget.ctrl.rulesApi.fetchGatewayOrNull();
      if (!mounted) return;
      if (data == null) {
        setState(() {
          _loading = false;
          _loaded = false;
          _loadError = LocaleController.currentL10n.gatewayLoadErrLock;
        });
        return;
      }
      setState(() {
        _cfg = data;
        _loaded = true;
        _loadError = null;
        if (_selectedFolder != '__ALL__' &&
            _selectedFolder.isNotEmpty &&
            !_cfg.folders.contains(_selectedFolder)) {
          _selectedFolder = '__ALL__';
        }
        _selectedIds
            .removeWhere((id) => !_cfg.gateways.any((g) => g.id == id));
        _loading = false;
      });
      if (!_prefillHandled && widget.prefillFlow != null && mounted) {
        _prefillHandled = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _openEditor(prefill: widget.prefillFlow);
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = LocaleController.currentL10n.gatewayLoadErrEx('$e');
      });
    }
  }

  Future<bool> _save() async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.gatewaySaveBlocked);
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveGateway(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      _snack(LocaleController.currentL10n.gatewaySaveErr(err));
      return false;
    }
    return true;
  }

  Future<void> _exportGateway() async {
    final raw = await widget.ctrl.rulesApi.exportGatewayConfig(native: true);
    if (!mounted) return;
    if (raw == null || raw.isEmpty) {
      _snack(LocaleController.currentL10n.gatewayExportFail);
      return;
    }
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing-gateway.json',
      content: raw,
      share: true,
    );
    if (!mounted) return;
    _snack(res['ok'] == true ? LocaleController.currentL10n.gatewayExportedShare : LocaleController.currentL10n.captureListExportFailErr('${res['error']}'));
  }

  Future<void> _importGateway() async {
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      if (picked['cancelled'] != true) {
        _snack(LocaleController.currentL10n.historyReadFileFail('${picked['error'] ?? LocaleController.currentL10n.historyNoFileSelected}'));
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final res = await widget.ctrl.rulesApi.importGatewayConfig(content);
    if (!mounted) return;
    if (res['ok'] == true) {
      _snack(LocaleController.currentL10n.gatewayImportedCount('${res['added'] ?? 0}'));
      await _load();
    } else {
      _snack(LocaleController.currentL10n.commonImportFailedErr('${res['error'] ?? LocaleController.currentL10n.throttleUnsupportedFmt}'));
    }
  }

  Future<void> _renameEntry(GatewayEntryItem g) async {
    final ctrl = TextEditingController(text: g.name);
    final next = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: Text(AppLocalizations.of(dctx)!.gatewayRenameTitle),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.gatewayRuleNameLabel, isDense: true),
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
    if (next == null || next.isEmpty || next == g.name) return;
    final prev = g.name;
    setState(() => g.name = next);
    if (!await _save() && mounted) {
      setState(() => g.name = prev);
    }
  }

  Future<void> _duplicateEntry(GatewayEntryItem g) async {
    final base = '${g.name.isNotEmpty ? g.name : LocaleController.currentL10n.gatewayFallbackName}${LocaleController.currentL10n.throttleCopySuffix}';
    var name = base;
    var n = 1;
    while (_cfg.gateways.any((e) => e.name == name)) {
      name = '$base（$n）';
      n++;
    }
    final cp = GatewayEntryItem(
      id: 'gw-${DateTime.now().millisecondsSinceEpoch}',
      name: name,
      layer: g.layer,
      action: g.action,
      ruleType: g.ruleType,
      showInList: g.showInList,
      enabled: g.enabled,
      folder: g.folder,
      rules: g.rules
          .map((r) => GatewayMatchRule(
                method: r.method,
                url: r.url,
                wildcard: r.wildcard,
                enabled: r.enabled,
              ))
          .toList(),
    );
    final idx = _cfg.gateways.indexOf(g);
    setState(() {
      if (idx >= 0) {
        _cfg.gateways.insert(idx + 1, cp);
      } else {
        _cfg.gateways.add(cp);
      }
    });
    if (!await _save() && mounted) {
      setState(() => _cfg.gateways.remove(cp));
    } else {
      _snack(LocaleController.currentL10n.throttleCopiedNamed(name));
    }
  }

  Future<void> _moveEntriesToFolder(List<GatewayEntryItem> targets) async {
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
                AppLocalizations.of(ctx)!.gatewayMoveToFolderTitle(targets.length),
                style:
                    const TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.folder_open_rounded),
              title: Text(AppLocalizations.of(ctx)!.gatewayRootUngrouped),
              onTap: () => Navigator.pop(ctx, ''),
            ),
            ..._cfg.folders.map(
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
    final prev = {for (final g in targets) g.id: g.folder};
    setState(() {
      for (final g in targets) {
        g.folder = dest;
      }
    });
    if (!await _save() && mounted) {
      setState(() {
        for (final g in targets) {
          g.folder = prev[g.id] ?? '';
        }
      });
    } else {
      _snack(LocaleController.currentL10n.gatewayMovedTo(dest.isEmpty ? LocaleController.currentL10n.gatewayRootShort : dest));
    }
  }

  Future<void> _moveOrder(GatewayEntryItem g, int delta) async {
    final idx = _cfg.gateways.indexOf(g);
    if (idx < 0) return;
    final nextIdx = idx + delta;
    if (nextIdx < 0 || nextIdx >= _cfg.gateways.length) return;
    setState(() {
      final item = _cfg.gateways.removeAt(idx);
      _cfg.gateways.insert(nextIdx, item);
    });
    if (!await _save() && mounted) {
      setState(() {
        final item = _cfg.gateways.removeAt(nextIdx);
        _cfg.gateways.insert(idx, item);
      });
    }
  }

  Future<void> _batchSetEnabled(bool enabled) async {
    final targets =
        _cfg.gateways.where((g) => _selectedIds.contains(g.id)).toList();
    if (targets.isEmpty) return;
    final prev = {for (final g in targets) g.id: g.enabled};
    setState(() {
      for (final g in targets) {
        g.enabled = enabled;
      }
    });
    if (!await _save() && mounted) {
      setState(() {
        for (final g in targets) {
          g.enabled = prev[g.id] ?? true;
        }
      });
    } else {
      _snack(LocaleController.currentL10n.gatewayToggledCount(enabled ? LocaleController.currentL10n.gatewayStateEnable : LocaleController.currentL10n.gatewayStateDisable, targets.length));
    }
  }

  Future<void> _batchDelete() async {
    final targets =
        _cfg.gateways.where((g) => _selectedIds.contains(g.id)).toList();
    if (targets.isEmpty) return;
    final ok = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.gatewayBatchDeleteTitle,
      message: AppLocalizations.of(context)!.gatewayBatchDeleteMsg(targets.length),
    );
    if (!ok || !mounted) return;
    final prev = List<GatewayEntryItem>.from(_cfg.gateways);
    setState(() {
      _cfg.gateways.removeWhere((g) => _selectedIds.contains(g.id));
      _selectedIds.clear();
      _selectMode = false;
    });
    if (!await _save() && mounted) {
      setState(() => _cfg.gateways = prev);
    } else {
      _snack(LocaleController.currentL10n.gatewayDeletedCount(targets.length));
    }
  }

  Future<void> _openSuspendSecDialog() async {
    final ctrl = TextEditingController(
      text: (_cfg.suspendSec > 0 ? _cfg.suspendSec : 60).toString(),
    );
    final res = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.gatewaySuspendTitle),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(ctx)!.gatewaySuspendDesc,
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
                labelText: AppLocalizations.of(ctx)!.gatewaySuspendSecLabel,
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
          FilledButton(
            onPressed: () {
              final v = int.tryParse(ctrl.text.trim()) ?? 60;
              Navigator.pop(ctx, v.clamp(1, 600));
            },
            child: Text(AppLocalizations.of(ctx)!.commonSave),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (res == null || !mounted) return;
    final prevSec = _cfg.suspendSec;
    setState(() => _cfg.suspendSec = res);
    final ok = await _save();
    if (!mounted) return;
    if (ok) {
      _snack(LocaleController.currentL10n.gatewaySuspendSaved(res));
    } else {
      setState(() => _cfg.suspendSec = prevSec);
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
                      title: AppLocalizations.of(ctx)!.gatewayFoldersTitle,
                      subtitle: AppLocalizations.of(ctx)!.gatewayFoldersSub,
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
                            if (n.isEmpty || _cfg.folders.contains(n)) return;
                            setState(
                                () => _cfg.folders = [..._cfg.folders, n]);
                            setSheetState(() {});
                            nameCtrl.clear();
                            await _save();
                          },
                          child: Text(AppLocalizations.of(ctx)!.commonAdd),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    if (_cfg.folders.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(
                          AppLocalizations.of(ctx)!.gatewayNoFolders,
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
                          itemCount: _cfg.folders.length,
                          itemBuilder: (_, idx) {
                            final f = _cfg.folders[idx];
                            final members = _cfg.gateways
                                .where((g) => g.folder == f)
                                .toList();
                            final enabledCnt =
                                members.where((g) => g.enabled).length;
                            return ListTile(
                              dense: true,
                              contentPadding: EdgeInsets.zero,
                              leading: Switch(
                                value: enabledCnt > 0,
                                onChanged: members.isEmpty
                                    ? null
                                    : (v) async {
                                        setState(() {
                                          for (final m in members) {
                                            m.enabled = v;
                                          }
                                        });
                                        setSheetState(() {});
                                        await _save();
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
                                                      _cfg.folders);
                                              final item = list.removeAt(idx);
                                              list.insert(idx - 1, item);
                                              _cfg.folders = list;
                                            });
                                            setSheetState(() {});
                                            await _save();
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
                                              child: Text(AppLocalizations.of(ctx)!.commonCancel),
                                            ),
                                            FilledButton(
                                              onPressed: () => Navigator.pop(
                                                  dctx, rc.text.trim()),
                                              child: Text(AppLocalizations.of(ctx)!.commonSave),
                                            ),
                                          ],
                                        ),
                                      );
                                      rc.dispose();
                                      if (nn == null ||
                                          nn.isEmpty ||
                                          nn == f ||
                                          _cfg.folders.contains(nn)) {
                                        return;
                                      }
                                      setState(() {
                                        _cfg.folders = _cfg.folders
                                            .map((x) => x == f ? nn : x)
                                            .toList();
                                        for (final g in _cfg.gateways) {
                                          if (g.folder == f) g.folder = nn;
                                        }
                                        if (_selectedFolder == f) {
                                          _selectedFolder = nn;
                                        }
                                      });
                                      setSheetState(() {});
                                      await _save();
                                    },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.gatewayDeleteFolderTip,
                                    visualDensity: VisualDensity.compact,
                                    icon: const Icon(
                                      Icons.delete_outline_rounded,
                                      size: 17,
                                      color: Color(0xFFDC2626),
                                    ),
                                    onPressed: () async {
                                      setState(() {
                                        _cfg.folders = _cfg.folders
                                            .where((x) => x != f)
                                            .toList();
                                        for (final g in _cfg.gateways) {
                                          if (g.folder == f) g.folder = '';
                                        }
                                        if (_selectedFolder == f) {
                                          _selectedFolder = '__ALL__';
                                        }
                                      });
                                      setSheetState(() {});
                                      await _save();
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

  Future<void> _openEditor({
    GatewayEntryItem? existing,
    FlowItem? prefill,
  }) async {
    final saved = await showModalBottomSheet<GatewayEntryItem>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _GatewayEditorSheet(
        existing: existing,
        prefillFlow: prefill,
        folders: _cfg.folders,
        defaultFolder: _selectedFolder == '__ALL__' ? '' : _selectedFolder,
      ),
    );
    if (saved == null) return;
    setState(() {
      if (existing != null) {
        final idx = _cfg.gateways.indexWhere((e) => e.id == existing.id);
        if (idx >= 0) {
          _cfg.gateways[idx] = saved;
        } else {
          _cfg.gateways.insert(0, saved);
        }
      } else {
        _cfg.gateways.insert(0, saved);
        _cfg.enabled = true;
      }
    });
    await _save();
  }

  List<GatewayEntryItem> get _visibleEntries {
    Iterable<GatewayEntryItem> cur = _cfg.gateways;
    if (_selectedFolder != '__ALL__') {
      if (_selectedFolder.isEmpty) {
        cur = cur.where(
          (g) => g.folder.isEmpty || !_cfg.folders.contains(g.folder),
        );
      } else {
        cur = cur.where((g) => g.folder == _selectedFolder);
      }
    }
    final q = _searchQuery.trim().toLowerCase();
    if (q.isNotEmpty) {
      cur = cur.where((g) {
        final act = (_actionLabels[g.action] ?? g.action).toLowerCase();
        final urls = g.rules.map((r) => r.url.toLowerCase()).join(' ');
        return g.name.toLowerCase().contains(q) ||
            g.folder.toLowerCase().contains(q) ||
            g.layer.toLowerCase().contains(q) ||
            act.contains(q) ||
            urls.contains(q);
      });
    }
    return cur.toList(growable: false);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _visibleEntries;
    final rootCount = _cfg.gateways
        .where((g) => g.folder.isEmpty || !_cfg.folders.contains(g.folder))
        .length;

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
              title: Text(AppLocalizations.of(context)!.gatewaySelectedCount(_selectedIds.length)),
            )
          : AppBar(
              title: Text(AppLocalizations.of(context)!.gatewayTitle),
              actions: [
                Switch(
                  value: _cfg.enabled,
                  onChanged: _loaded
                      ? (v) async {
                          final prev = _cfg.enabled;
                          setState(() => _cfg.enabled = v);
                          if (!await _save() && mounted) {
                            setState(() => _cfg.enabled = prev);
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
                      case 'suspend':
                        _openSuspendSecDialog();
                      case 'select':
                        setState(() {
                          _selectMode = true;
                          _selectedIds.clear();
                        });
                      case 'import':
                        _importGateway();
                      case 'export':
                        _exportGateway();
                    }
                  },
                  itemBuilder: (_) => [
                    PopupMenuItem(value: 'folders', child: Text(AppLocalizations.of(context)!.gatewayMenuFolders)),
                    PopupMenuItem(
                      value: 'suspend',
                      child: Text(
                        AppLocalizations.of(context)!.gatewayMenuSuspendSec(_cfg.suspendSec > 0 ? _cfg.suspendSec : 60),
                      ),
                    ),
                    PopupMenuItem(value: 'select', child: Text(AppLocalizations.of(context)!.gatewayMenuBatchManage)),
                    const PopupMenuDivider(),
                    PopupMenuItem(value: 'import', child: Text(AppLocalizations.of(context)!.gatewayMenuImport)),
                    PopupMenuItem(value: 'export', child: Text(AppLocalizations.of(context)!.gatewayMenuExport)),
                  ],
                ),
              ],
            ),
      floatingActionButton: (_loaded && !_selectMode)
          ? FloatingActionButton.extended(
              heroTag: 'qing_gw_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () => _openEditor(),
              icon: const Icon(Icons.add_rounded),
              label: Text(AppLocalizations.of(context)!.captureListNewGateway,
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: AppLocalizations.of(context)!.gatewayLoadFailTitle,
                  message: _loadError ?? AppLocalizations.of(context)!.throttleLoadFailSub,
                  onRetry: _load,
                )
              : Column(
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 4),
                      child: QingSearchField(
                        controller: _searchCtrl,
                        hintText: AppLocalizations.of(context)!.gatewaySearchHint,
                        onChanged: (v) => setState(() => _searchQuery = v),
                      ),
                    ),
                    if (_cfg.folders.isNotEmpty)
                      QingFolderBar(
                        selectedFolder: _selectedFolder,
                        folders: _cfg.folders,
                        totalCount: _cfg.gateways.length,
                        rootCount: rootCount,
                        countOf: (f) =>
                            _cfg.gateways.where((g) => g.folder == f).length,
                        onSelected: (f) => setState(() => _selectedFolder = f),
                        onManageFolders: _openFolderManager,
                      ),
                    Expanded(
                      child: list.isEmpty
                          ? QingEmptyState(
                              icon: Icons.security_rounded,
                              title: _cfg.gateways.isEmpty
                                  ? AppLocalizations.of(context)!.gatewayEmptyTitle
                                  : AppLocalizations.of(context)!.gatewayNoMatchTitle,
                              subtitle: _cfg.gateways.isEmpty
                                  ? AppLocalizations.of(context)!.gatewayEmptySub
                                  : AppLocalizations.of(context)!.gatewayNoMatchSub,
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
                                final g = list[i];
                                final checked = _selectedIds.contains(g.id);
                                final urls = g.rules
                                    .where((r) => r.enabled)
                                    .map((e) =>
                                        '${e.method.isNotEmpty ? "${e.method} " : ""}${e.url}')
                                    .join(', ');
                                final actLabel =
                                    _actionLabels[g.action] ?? g.action;
                                final typeLabel =
                                    _ruleTypeLabels[g.ruleType] ?? g.ruleType;
                                final isBlock = g.action.startsWith('block');
                                final isSuspend =
                                    g.action.startsWith('suspend');
                                final tagColor = isBlock
                                    ? const Color(0xFFEF4444)
                                    : (isSuspend
                                        ? const Color(0xFFF59E0B)
                                        : readableAccentText(
                                            accent, theme.brightness));

                                return Card(
                                  margin: const EdgeInsets.only(bottom: 9),
                                  child: InkWell(
                                    borderRadius: BorderRadius.circular(14),
                                    onTap: () {
                                      if (_selectMode) {
                                        setState(() {
                                          if (checked) {
                                            _selectedIds.remove(g.id);
                                          } else {
                                            _selectedIds.add(g.id);
                                          }
                                        });
                                      } else {
                                        _openEditor(existing: g);
                                      }
                                    },
                                    onLongPress: () {
                                      if (!_selectMode) {
                                        setState(() {
                                          _selectMode = true;
                                          _selectedIds.add(g.id);
                                        });
                                      }
                                    },
                                    child: Padding(
                                      padding: const EdgeInsets.fromLTRB(
                                          12, 10, 6, 10),
                                      child: Row(
                                        children: [
                                          if (_selectMode)
                                            Padding(
                                              padding: const EdgeInsets.only(
                                                  right: 8),
                                              child: Icon(
                                                checked
                                                    ? Icons.check_circle_rounded
                                                    : Icons
                                                        .radio_button_unchecked_rounded,
                                                color: checked
                                                    ? accent
                                                    : theme.colorScheme.outline,
                                              ),
                                            ),
                                          Expanded(
                                            child: Opacity(
                                              opacity: g.enabled ? 1.0 : 0.56,
                                              child: Column(
                                                crossAxisAlignment:
                                                    CrossAxisAlignment.start,
                                                children: [
                                                  Row(
                                                    children: [
                                                      QingBadgeTag(
                                                        text:
                                                            '${g.layer.toUpperCase()} · $actLabel',
                                                        color: tagColor,
                                                      ),
                                                      const SizedBox(width: 7),
                                                      Expanded(
                                                        child: Text(
                                                          g.name.isNotEmpty
                                                              ? g.name
                                                              : urls,
                                                          maxLines: 1,
                                                          overflow: TextOverflow
                                                              .ellipsis,
                                                          style:
                                                              const TextStyle(
                                                            fontSize: 13.8,
                                                            fontWeight:
                                                                FontWeight.w700,
                                                          ),
                                                        ),
                                                      ),
                                                    ],
                                                  ),
                                                  const SizedBox(height: 4),
                                                  Text(
                                                    '$typeLabel (${g.rules.length}) · $urls',
                                                    maxLines: 1,
                                                    overflow:
                                                        TextOverflow.ellipsis,
                                                    style: TextStyle(
                                                      fontSize: 11.8,
                                                      fontFamily: 'monospace',
                                                      color: theme.colorScheme
                                                          .onSurfaceVariant,
                                                    ),
                                                  ),
                                                  if (g.folder.isNotEmpty) ...[
                                                    const SizedBox(height: 4),
                                                    QingBadgeTag(
                                                      text: g.folder,
                                                      color: theme.colorScheme
                                                          .onSurfaceVariant,
                                                    ),
                                                  ],
                                                ],
                                              ),
                                            ),
                                          ),
                                          if (!_selectMode) ...[
                                            Switch(
                                              value: g.enabled,
                                              onChanged: (v) async {
                                                final prev = g.enabled;
                                                setState(() => g.enabled = v);
                                                if (!await _save() && mounted) {
                                                  setState(
                                                      () => g.enabled = prev);
                                                }
                                              },
                                            ),
                                            PopupMenuButton<String>(
                                              padding: EdgeInsets.zero,
                                              onSelected: (act) async {
                                                switch (act) {
                                                  case 'edit':
                                                    await _openEditor(
                                                        existing: g);
                                                  case 'rename':
                                                    await _renameEntry(g);
                                                  case 'dup':
                                                    await _duplicateEntry(g);
                                                  case 'move':
                                                    await _moveEntriesToFolder(
                                                        [g]);
                                                  case 'up':
                                                    await _moveOrder(g, -1);
                                                  case 'down':
                                                    await _moveOrder(g, 1);
                                                  case 'del':
                                                    final title =
                                                        g.name.isNotEmpty
                                                            ? g.name
                                                            : urls;
                                                    final confirmed =
                                                        await showDangerConfirmDialog(
                                                      context,
                                                      title: AppLocalizations.of(context)!.gatewayDeleteTitle,
                                                      message:
                                                          AppLocalizations.of(context)!.gatewayDeleteMsg(title),
                                                    );
                                                    if (!confirmed ||
                                                        !mounted) {
                                                      return;
                                                    }
                                                    final idx =
                                                        _cfg.gateways.indexOf(g);
                                                    if (idx < 0) return;
                                                    setState(() => _cfg.gateways
                                                        .removeAt(idx));
                                                    if (!await _save() &&
                                                        mounted) {
                                                      setState(() => _cfg
                                                          .gateways
                                                          .insert(idx, g));
                                                    }
                                                }
                                              },
                                              itemBuilder: (_) => [
                                                PopupMenuItem(
                                                    value: 'edit',
                                                    child: Text(AppLocalizations.of(context)!.gatewayMenuEdit)),
                                                PopupMenuItem(
                                                    value: 'rename',
                                                    child: Text(AppLocalizations.of(context)!.historyMenuRename)),
                                                PopupMenuItem(
                                                    value: 'dup',
                                                    child: Text(AppLocalizations.of(context)!.throttleMenuDuplicate)),
                                                PopupMenuItem(
                                                    value: 'move',
                                                    child: Text(AppLocalizations.of(context)!.gatewayMenuMoveFolder)),
                                                PopupMenuItem(
                                                    value: 'up',
                                                    child: Text(AppLocalizations.of(context)!.gatewayMenuMoveUp)),
                                                PopupMenuItem(
                                                    value: 'down',
                                                    child: Text(AppLocalizations.of(context)!.gatewayMenuMoveDown)),
                                                PopupMenuDivider(),
                                                PopupMenuItem(
                                                  value: 'del',
                                                  child: Text(
                                                    AppLocalizations.of(context)!.gatewayMenuDelete,
                                                    style: TextStyle(
                                                        color:
                                                            Color(0xFFDC2626)),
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
                            onTap: () => _moveEntriesToFolder(
                              _cfg.gateways
                                  .where((g) => _selectedIds.contains(g.id))
                                  .toList(),
                            ),
                          ),
                          QingSelectionAction(
                            icon: Icons.delete_outline_rounded,
                            label: AppLocalizations.of(context)!.commonDelete,
                            color: const Color(0xFFDC2626),
                            onTap: _batchDelete,
                          ),
                        ],
                      ),
                  ],
                ),
    );
  }
}

class _GatewayEditorSheet extends StatefulWidget {
  final GatewayEntryItem? existing;
  final FlowItem? prefillFlow;
  final List<String> folders;
  final String defaultFolder;

  const _GatewayEditorSheet({
    this.existing,
    this.prefillFlow,
    required this.folders,
    this.defaultFolder = '',
  });

  @override
  State<_GatewayEditorSheet> createState() => _GatewayEditorSheetState();
}

class _GatewayEditorSheetState extends State<_GatewayEditorSheet> {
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

  late String _layer;
  late String _action;
  late String _ruleType;
  late String _folder;
  late bool _showInList;
  late final TextEditingController _nameCtrl;
  late List<GatewayMatchRule> _rules;

  @override
  void initState() {
    super.initState();
    final e = widget.existing;
    final pf = e == null ? widget.prefillFlow : null;
    _layer = e?.layer ?? 'l7';
    _action = e?.action ?? 'block';
    _ruleType = e?.ruleType ?? (pf != null ? 'http' : 'domain');
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _showInList = e?.showInList ?? false;
    _nameCtrl = TextEditingController(
      text: e?.name ?? (pf != null ? LocaleController.currentL10n.gatewayDefaultNamePrefix(pf.host) : ''),
    );
    if (e != null && e.rules.isNotEmpty) {
      _rules = e.rules
          .map((r) => GatewayMatchRule(
                method: r.method,
                url: r.url,
                wildcard: r.wildcard,
                enabled: r.enabled,
              ))
          .toList();
    } else if (pf != null) {
      final cleanUrl =
          pf.url.contains('?') ? '${pf.url.split('?').first}*' : pf.url;
      _rules = [
        GatewayMatchRule(
          method: pf.method.toUpperCase(),
          url: cleanUrl,
          wildcard: true,
          enabled: true,
        ),
      ];
    } else {
      _rules = [
        GatewayMatchRule(url: 'example.com', wildcard: true, enabled: true),
      ];
    }
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    super.dispose();
  }

  void _save() {
    final cleaned = _rules
        .where((r) => r.url.trim().isNotEmpty)
        .map((r) => GatewayMatchRule(
              method: (_layer == 'l7' && _ruleType == 'http') ? r.method : '',
              url: r.url.trim(),
              wildcard: r.wildcard,
              enabled: r.enabled,
            ))
        .toList();
    if (cleaned.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.gatewayErrNeedRule)),
      );
      return;
    }
    Navigator.pop(
      context,
      GatewayEntryItem(
        id: widget.existing?.id ??
            'gw-${DateTime.now().millisecondsSinceEpoch}',
        name: _nameCtrl.text.trim().isEmpty
            ? cleaned.first.url
            : _nameCtrl.text.trim(),
        layer: _layer,
        action: _action,
        ruleType: _ruleType,
        showInList: _action.startsWith('block') ? _showInList : false,
        enabled: widget.existing?.enabled ?? true,
        rules: cleaned,
        folder: _folder,
      ),
    );
  }

  Widget _chip(String label, bool sel, VoidCallback onTap, Color accent) {
    return ChoiceChip(
      label: Text(
        label,
        style: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: sel ? inkOnAccent(accent) : null,
        ),
      ),
      selected: sel,
      selectedColor: accent,
      showCheckmark: false,
      chipAnimationStyle: kQingChipNoJumpAnimation,
      visualDensity: VisualDensity.compact,
      onSelected: (_) => onTap(),
    );
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    final showMethod = _layer == 'l7' && _ruleType == 'http';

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
              title: widget.existing == null ? AppLocalizations.of(context)!.gatewayEditorNewTitle : AppLocalizations.of(context)!.gatewayEditorEditTitle,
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
            const SizedBox(height: 10),
            Text(AppLocalizations.of(context)!.gatewayLayerLabel,
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 8,
              children: [
                _chip(AppLocalizations.of(context)!.gatewayLayerL7, _layer == 'l7',
                    () => setState(() => _layer = 'l7'), accent),
                _chip(AppLocalizations.of(context)!.gatewayLayerL4, _layer == 'l4', () {
                  setState(() {
                    _layer = 'l4';
                    if (_ruleType == 'http' || _ruleType == 'ws') {
                      _ruleType = 'domain';
                    }
                    if (_action == 'blockIn' || _action.startsWith('suspend')) {
                      _action = 'block';
                    }
                  });
                }, accent),
              ],
            ),
            const SizedBox(height: 8),
            Text(AppLocalizations.of(context)!.gatewayActionPolicyLabel,
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                _chip(AppLocalizations.of(context)!.gatewayActAllow, _action == 'allow',
                    () => setState(() => _action = 'allow'), accent),
                _chip(AppLocalizations.of(context)!.gatewayActBypass, _action == 'bypass',
                    () => setState(() => _action = 'bypass'), accent),
                _chip(_layer == 'l7' ? AppLocalizations.of(context)!.gatewayActBlockOut : AppLocalizations.of(context)!.gatewayActBlockShort, _action == 'block',
                    () => setState(() => _action = 'block'), accent),
                if (_layer == 'l7') ...[
                  _chip(AppLocalizations.of(context)!.gatewayActBlockIn, _action == 'blockIn',
                      () => setState(() => _action = 'blockIn'), accent),
                  _chip(AppLocalizations.of(context)!.gatewayActSuspendOut, _action == 'suspend',
                      () => setState(() => _action = 'suspend'), accent),
                  _chip(AppLocalizations.of(context)!.gatewayActSuspendIn, _action == 'suspendIn',
                      () => setState(() => _action = 'suspendIn'), accent),
                ],
              ],
            ),
            const SizedBox(height: 8),
            Text(AppLocalizations.of(context)!.gatewayMatchTypeLabel,
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                _chip(AppLocalizations.of(context)!.gatewayTypeDomain, _ruleType == 'domain',
                    () => setState(() => _ruleType = 'domain'), accent),
                _chip('IP / CIDR', _ruleType == 'ip',
                    () => setState(() => _ruleType = 'ip'), accent),
                if (_layer == 'l7') ...[
                  _chip('HTTP URL', _ruleType == 'http',
                      () => setState(() => _ruleType = 'http'), accent),
                  _chip('WebSocket', _ruleType == 'ws',
                      () => setState(() => _ruleType = 'ws'), accent),
                ],
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Text(
                  AppLocalizations.of(context)!.gatewayTargetsSec(_rules.length),
                  style: const TextStyle(
                      fontSize: 12.5, fontWeight: FontWeight.w700),
                ),
                const Spacer(),
                TextButton.icon(
                  onPressed: () => setState(() {
                    _rules.add(GatewayMatchRule(wildcard: true, enabled: true));
                  }),
                  icon: const Icon(Icons.add_rounded, size: 17),
                  label: Text(AppLocalizations.of(context)!.gatewayAddTarget),
                ),
              ],
            ),
            ...List.generate(_rules.length, (idx) {
              final r = _rules[idx];
              return Card(
                key: ObjectKey(r),
                margin: const EdgeInsets.only(bottom: 8),
                child: Padding(
                  padding: const EdgeInsets.all(10),
                  child: Column(
                    children: [
                      Row(
                        children: [
                          Checkbox(
                            visualDensity: VisualDensity.compact,
                            value: r.enabled,
                            onChanged: (v) =>
                                setState(() => r.enabled = v ?? true),
                          ),
                          if (showMethod) ...[
                            SizedBox(
                              width: 84,
                              child: DropdownButtonFormField<String>(
                                initialValue: _methods.contains(r.method)
                                    ? r.method
                                    : '',
                                isExpanded: true,
                                decoration: const InputDecoration(
                                  isDense: true,
                                  contentPadding: EdgeInsets.symmetric(
                                      horizontal: 8, vertical: 8),
                                ),
                                items: _methods
                                    .map((m) => DropdownMenuItem(
                                        value: m,
                                        child: Text(m.isEmpty ? 'ANY' : m,
                                            style:
                                                const TextStyle(fontSize: 12))))
                                    .toList(),
                                onChanged: (v) =>
                                    setState(() => r.method = v ?? ''),
                              ),
                            ),
                            const SizedBox(width: 6),
                          ],
                          Expanded(
                            child: TextFormField(
                              key: ValueKey('gw_url_${idx}_${r.hashCode}'),
                              initialValue: r.url,
                              onChanged: (v) => r.url = v,
                              style: const TextStyle(
                                  fontSize: 12.5, fontFamily: 'monospace'),
                              decoration: InputDecoration(
                                hintText: switch (_ruleType) {
                                  'ip' => '192.168.1.0/24',
                                  'http' => 'https://api.example.com/*',
                                  'ws' => 'wss://ws.example.com/*',
                                  _ => '*.example.com',
                                },
                                isDense: true,
                              ),
                            ),
                          ),
                          if (_rules.length > 1)
                            IconButton(
                              icon: const Icon(Icons.delete_outline_rounded,
                                  size: 19),
                              onPressed: () =>
                                  setState(() => _rules.removeAt(idx)),
                            ),
                        ],
                      ),
                      Row(
                        children: [
                          const SizedBox(width: 6),
                          FilterChip(
                            label: Text(
                              AppLocalizations.of(context)!.gatewayWildcardHint,
                              style: TextStyle(
                                fontSize: 11.5,
                                color: r.wildcard ? inkOnAccent(accent) : null,
                              ),
                            ),
                            selectedColor: accent,
                            showCheckmark: false,
                            visualDensity: VisualDensity.compact,
                            selected: r.wildcard,
                            onSelected: (v) => setState(() => r.wildcard = v),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              );
            }),
            if (_action.startsWith('block'))
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(AppLocalizations.of(context)!.gatewayShowBlocked),
                value: _showInList,
                onChanged: (v) => setState(() => _showInList = v),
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
                child: Text(AppLocalizations.of(context)!.gatewaySaveRuleBtn,
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
