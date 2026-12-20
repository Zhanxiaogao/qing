import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 网速限制 / 弱网与延迟模拟管理页（与桌面端全量对齐）：
/// - 实时搜索 + 顶部内置预设一键快速应用条
/// - 支持按域名 (host) / 按路径 (path) / 域名+路径组合 (url) 三种匹配维度
/// - 单条重命名 / 复制副本 / 多选批量删除 / 配置文件导入导出
class ThrottlePage extends StatefulWidget {
  final CaptureController ctrl;
  final FlowItem? prefillFlow;

  const ThrottlePage({super.key, required this.ctrl, this.prefillFlow});

  @override
  State<ThrottlePage> createState() => _ThrottlePageState();
}

class _ThrottlePageState extends State<ThrottlePage> {
  final TextEditingController _searchCtrl = TextEditingController();

  ThrottleConfigData _cfg = ThrottleConfigData();
  List<ThrottlePresetItem> _presets = [];
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;

  String _searchQuery = '';
  bool _selectMode = false;
  bool _sortMode = false;
  final Set<String> _selectedIds = <String>{};
  bool _prefillHandled = false;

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
      final cfg = await widget.ctrl.rulesApi.fetchThrottleOrNull();
      if (!mounted) return;
      if (cfg == null) {
        setState(() {
          _loading = false;
          _loaded = false;
          _loadError = LocaleController.currentL10n.throttleLoadErrLock;
        });
        return;
      }
      List<ThrottlePresetItem> presets = const [];
      try {
        presets = await widget.ctrl.rulesApi.fetchThrottlePresets();
      } catch (_) {}
      if (!mounted) return;
      setState(() {
        _presets = presets;
        _cfg = cfg;
        _loaded = true;
        _loadError = null;
        _selectedIds
            .removeWhere((id) => !_cfg.profiles.any((p) => p.id == id));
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
        _loadError = LocaleController.currentL10n.throttleLoadErrEx('$e');
      });
    }
  }

  Future<bool> _save() async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.throttleSaveBlocked);
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveThrottle(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      _snack(LocaleController.currentL10n.throttleSaveErr(err));
      return false;
    }
    return true;
  }

  Future<void> _quickApplyPreset(ThrottlePresetItem pr) async {
    // 若已存在同 mode 且全局 `*` 的预设项则直接激活，否则新增并设为生效方案
    final existIdx = _cfg.profiles.indexWhere(
      (p) => p.mode == pr.mode && p.match == 'host' && p.host == '*',
    );
    final prevIdx = _cfg.index;
    final prevEn = _cfg.enabled;
    final added = existIdx < 0;
    ThrottleProfileItem? newItem;
    setState(() {
      if (existIdx >= 0) {
        _cfg.index = existIdx;
      } else {
        newItem = ThrottleProfileItem(
          id: 'th-${DateTime.now().millisecondsSinceEpoch}',
          name: LocaleController.currentL10n.throttleGlobalPresetName(pr.name),
          host: '*',
          mode: pr.mode,
          match: 'host',
        );
        _cfg.profiles.add(newItem!);
        _cfg.index = _cfg.profiles.length - 1;
      }
      _cfg.enabled = true;
    });
    final ok = await _save();
    if (!ok && mounted) {
      setState(() {
        if (added && newItem != null) _cfg.profiles.remove(newItem);
        _cfg.index = prevIdx;
        _cfg.enabled = prevEn;
      });
    } else if (mounted) {
      _snack(LocaleController.currentL10n.throttlePresetEnabled(pr.name));
    }
  }

  Future<void> _exportThrottle() async {
    final raw = await widget.ctrl.rulesApi.exportThrottleConfig();
    if (!mounted) return;
    if (raw == null || raw.isEmpty) {
      _snack(LocaleController.currentL10n.throttleExportFail);
      return;
    }
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing-throttle.json',
      content: raw,
      share: true,
    );
    if (!mounted) return;
    _snack(res['ok'] == true ? LocaleController.currentL10n.throttleExportedShare : LocaleController.currentL10n.captureListExportFailErr('${res['error']}'));
  }

  Future<void> _importThrottle() async {
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      if (picked['cancelled'] != true) {
        _snack(LocaleController.currentL10n.historyReadFileFail('${picked['error'] ?? LocaleController.currentL10n.historyNoFileSelected}'));
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final res = await widget.ctrl.rulesApi.importThrottleConfig(content);
    if (!mounted) return;
    if (res['ok'] == true) {
      _snack(LocaleController.currentL10n.throttleImportedCount('${res['profiles'] ?? 0}'));
      await _load();
    } else {
      _snack(LocaleController.currentL10n.commonImportFailedErr('${res['error'] ?? LocaleController.currentL10n.throttleUnsupportedFmt}'));
    }
  }

  Future<void> _renameProfile(ThrottleProfileItem p) async {
    final ctrl = TextEditingController(text: p.name);
    final next = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: Text(AppLocalizations.of(dctx)!.throttleRenameTitle),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: InputDecoration(labelText: AppLocalizations.of(dctx)!.throttleProfileNameLabel, isDense: true),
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
    if (next == null || next.isEmpty || next == p.name) return;
    final prev = p.name;
    setState(() => p.name = next);
    if (!await _save() && mounted) {
      setState(() => p.name = prev);
    }
  }

  Future<void> _duplicateProfile(ThrottleProfileItem p) async {
    final base = '${p.name.isNotEmpty ? p.name : p.mode}${LocaleController.currentL10n.throttleCopySuffix}';
    var name = base;
    var n = 1;
    while (_cfg.profiles.any((e) => e.name == name)) {
      name = '$base（$n）';
      n++;
    }
    final cp = ThrottleProfileItem(
      id: 'th-${DateTime.now().millisecondsSinceEpoch}',
      name: name,
      host: p.host,
      mode: p.mode,
      match: p.match,
      path: p.path,
      wildcard: p.wildcard,
      upMinKbps: p.upMinKbps,
      upMaxKbps: p.upMaxKbps,
      upLatencyMs: p.upLatencyMs,
      downMinKbps: p.downMinKbps,
      downMaxKbps: p.downMaxKbps,
      downLatencyMs: p.downLatencyMs,
      loss: p.loss,
      reqDelayMinMs: p.reqDelayMinMs,
      reqDelayMaxMs: p.reqDelayMaxMs,
      respDelayMinMs: p.respDelayMinMs,
      respDelayMaxMs: p.respDelayMaxMs,
      minDurMinMs: p.minDurMinMs,
      minDurMaxMs: p.minDurMaxMs,
      deviceScope: p.deviceScope,
      deviceIds: List<String>.from(p.deviceIds),
    );
    final activeItem = (_cfg.index >= 0 && _cfg.index < _cfg.profiles.length)
        ? _cfg.profiles[_cfg.index]
        : null;
    final prevIdx = _cfg.index;
    final idx = _cfg.profiles.indexOf(p);
    setState(() {
      if (idx >= 0) {
        _cfg.profiles.insert(idx + 1, cp);
      } else {
        _cfg.profiles.add(cp);
      }
      if (activeItem != null) {
        _cfg.index = _cfg.profiles.indexOf(activeItem);
      }
    });
    if (!await _save() && mounted) {
      setState(() {
        _cfg.profiles.remove(cp);
        _cfg.index = prevIdx;
      });
    } else {
      _snack(LocaleController.currentL10n.throttleCopiedNamed(name));
    }
  }

  Future<void> _batchDelete() async {
    final targets =
        _cfg.profiles.where((p) => _selectedIds.contains(p.id)).toList();
    if (targets.isEmpty) return;
    final ok = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.throttleBatchDeleteTitle,
      message: AppLocalizations.of(context)!.throttleBatchDeleteMsg(targets.length),
    );
    if (!ok || !mounted) return;
    final prevProfiles = List<ThrottleProfileItem>.from(_cfg.profiles);
    final prevIdx = _cfg.index;
    final activeItem = (prevIdx >= 0 && prevIdx < _cfg.profiles.length)
        ? _cfg.profiles[prevIdx]
        : null;
    setState(() {
      _cfg.profiles.removeWhere((p) => _selectedIds.contains(p.id));
      _cfg.index = activeItem == null
          ? -1
          : _cfg.profiles.indexOf(activeItem);
      _selectedIds.clear();
      _selectMode = false;
    });
    if (!await _save() && mounted) {
      setState(() {
        _cfg.profiles = prevProfiles;
        _cfg.index = prevIdx;
      });
    } else {
      _snack(LocaleController.currentL10n.throttleDeletedCount(targets.length));
    }
  }

  String _rangeLabel(int minMs, int maxMs) {
    if (maxMs > minMs) return '$minMs~${maxMs}ms';
    return '${minMs}ms';
  }

  String _kbpsRangeLabel(double minK, double maxK) {
    if (minK > 0 && maxK > minK) {
      return '${minK.toInt()}~${maxK.toInt()}kbps';
    }
    return '${maxK.toInt()}kbps';
  }

  String _modeLabel(ThrottleProfileItem p) {
    if (p.mode == 'delay') {
      return LocaleController.currentL10n.throttleSumDelay(_rangeLabel(p.reqDelayMinMs, p.reqDelayMaxMs), _rangeLabel(p.respDelayMinMs, p.respDelayMaxMs));
    }
    if (p.mode == 'mindur') {
      return LocaleController.currentL10n.throttleSumMinDur(_rangeLabel(p.minDurMinMs, p.minDurMaxMs));
    }
    if (p.mode == 'custom') {
      final lossStr = p.loss > 0
          ? LocaleController.currentL10n.throttleLossSuffix((p.loss * 100).toStringAsFixed(1))
          : '';
      return LocaleController.currentL10n.throttleSumCustom(_kbpsRangeLabel(p.upMinKbps, p.upMaxKbps), p.upLatencyMs, _kbpsRangeLabel(p.downMinKbps, p.downMaxKbps), p.downLatencyMs, lossStr);
    }
    for (final pr in _presets) {
      if (pr.mode == p.mode) {
        return LocaleController.currentL10n.throttleSumPreset(pr.name, pr.downMaxKbps.toInt(), pr.latencyMs, pr.loss > 0 ? LocaleController.currentL10n.throttleLossSuffix((pr.loss * 100).toStringAsFixed(1)) : '');
      }
    }
    return p.mode;
  }

  Future<void> _openEditor({
    ThrottleProfileItem? existing,
    int? index,
    FlowItem? prefill,
  }) async {
    final saved = await showModalBottomSheet<ThrottleProfileItem>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _ThrottleEditorSheet(
        existing: existing,
        prefillFlow: prefill,
        presets: _presets,
      ),
    );
    if (saved == null) return;
    setState(() {
      if (index != null) {
        _cfg.profiles[index] = saved;
      } else {
        _cfg.profiles.add(saved);
        _cfg.index = _cfg.profiles.length - 1;
        _cfg.enabled = true;
      }
    });
    await _save();
  }

  List<(int index, ThrottleProfileItem profile)> get _visibleProfiles {
    final q = _searchQuery.trim().toLowerCase();
    final out = <(int, ThrottleProfileItem)>[];
    for (var i = 0; i < _cfg.profiles.length; i++) {
      final p = _cfg.profiles[i];
      if (q.isNotEmpty) {
        final hit = p.name.toLowerCase().contains(q) ||
            p.host.toLowerCase().contains(q) ||
            p.path.toLowerCase().contains(q) ||
            _modeLabel(p).toLowerCase().contains(q);
        if (!hit) continue;
      }
      out.add((i, p));
    }
    return out;
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _visibleProfiles;

    return Scaffold(
      appBar: _sortMode
          ? AppBar(
              leading: IconButton(
                icon: const Icon(Icons.check_rounded),
                onPressed: () => setState(() => _sortMode = false),
              ),
              title: Text(AppLocalizations.of(context)!.throttleSortTitle),
            )
          : (_selectMode
              ? AppBar(
              leading: IconButton(
                icon: const Icon(Icons.close_rounded),
                onPressed: () => setState(() {
                  _selectMode = false;
                  _selectedIds.clear();
                }),
              ),
              title: Text(AppLocalizations.of(context)!.throttleSelectedCount(_selectedIds.length)),
            )
          : AppBar(
              title: Text(AppLocalizations.of(context)!.throttleTitle),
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
                      case 'sort':
                        setState(() {
                          _sortMode = true;
                          _selectMode = false;
                          _selectedIds.clear();
                        });
                      case 'select':
                        setState(() {
                          _selectMode = true;
                          _selectedIds.clear();
                        });
                      case 'offline':
                        _quickApplyPreset(
                          ThrottlePresetItem(
                            mode: 'offline',
                            name: LocaleController.currentL10n.throttleOfflineHangName,
                            loss: 1,
                          ),
                        );
                      case 'offline-drop':
                        _quickApplyPreset(
                          ThrottlePresetItem(
                            mode: 'offline-drop',
                            name: LocaleController.currentL10n.throttleOfflineDropName,
                            loss: 1,
                          ),
                        );
                      case 'import':
                        _importThrottle();
                      case 'export':
                        _exportThrottle();
                    }
                  },
                  itemBuilder: (_) => [
                    PopupMenuItem(value: 'offline', child: Text(AppLocalizations.of(context)!.throttleMenuOfflineHang)),
                    PopupMenuItem(value: 'offline-drop', child: Text(AppLocalizations.of(context)!.throttleMenuOfflineDrop)),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'sort', child: Text(AppLocalizations.of(context)!.throttleMenuSort)),
                    PopupMenuItem(value: 'select', child: Text(AppLocalizations.of(context)!.throttleMenuBatchDelete)),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'import', child: Text(AppLocalizations.of(context)!.throttleMenuImport)),
                    PopupMenuItem(value: 'export', child: Text(AppLocalizations.of(context)!.throttleMenuExport)),
                  ],
                ),
              ],
            )),
      floatingActionButton: (_loaded && !_selectMode)
          ? FloatingActionButton.extended(
              heroTag: 'qing_th_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () => _openEditor(),
              icon: const Icon(Icons.add_rounded),
              label: Text(AppLocalizations.of(context)!.captureListNewThrottle,
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: AppLocalizations.of(context)!.throttleLoadFailTitle,
                  message: _loadError ?? AppLocalizations.of(context)!.throttleLoadFailSub,
                  onRetry: _load,
                )
              : Column(
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 4),
                      child: QingSearchField(
                        controller: _searchCtrl,
                        hintText: AppLocalizations.of(context)!.throttleSearchHint,
                        onChanged: (v) => setState(() => _searchQuery = v),
                      ),
                    ),
                    if (_presets.isNotEmpty) ...[
                      Padding(
                        padding: const EdgeInsets.fromLTRB(14, 4, 14, 2),
                        child: Row(
                          children: [
                            Text(
                              AppLocalizations.of(context)!.throttlePresetsSecTitle,
                              style: TextStyle(
                                fontSize: 11.5,
                                fontWeight: FontWeight.w700,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                      ),
                      SizedBox(
                        height: 40,
                        child: ListView.separated(
                          scrollDirection: Axis.horizontal,
                          padding: const EdgeInsets.symmetric(
                              horizontal: 14, vertical: 3),
                          itemCount: _presets.length,
                          separatorBuilder: (_, _) => const SizedBox(width: 6),
                          itemBuilder: (_, idx) {
                            final pr = _presets[idx];
                            final activePr = _cfg.enabled &&
                                _cfg.index >= 0 &&
                                _cfg.index < _cfg.profiles.length &&
                                _cfg.profiles[_cfg.index].mode == pr.mode &&
                                _cfg.profiles[_cfg.index].host == '*';
                            return ActionChip(
                              label: Text(
                                pr.name,
                                style: TextStyle(
                                  fontSize: 11.8,
                                  fontWeight: activePr
                                      ? FontWeight.w700
                                      : FontWeight.w500,
                                  color: activePr ? inkOnAccent(accent) : null,
                                ),
                              ),
                              backgroundColor: activePr ? accent : null,
                              visualDensity: VisualDensity.compact,
                              onPressed: () => _quickApplyPreset(pr),
                            );
                          },
                        ),
                      ),
                    ],
                    const Divider(),
                    Expanded(
                      child: (_sortMode ? _cfg.profiles.isEmpty : list.isEmpty)
                          ? QingEmptyState(
                              icon: Icons.speed_rounded,
                              title: _cfg.profiles.isEmpty
                                  ? AppLocalizations.of(context)!.throttleEmptyTitle
                                  : AppLocalizations.of(context)!.throttleNoMatchTitle,
                              subtitle: _cfg.profiles.isEmpty
                                  ? AppLocalizations.of(context)!.throttleEmptySub
                                  : AppLocalizations.of(context)!.throttleNoMatchSub,
                            )
                          : _sortMode
                              ? ReorderableListView.builder(
                                  padding: const EdgeInsets.fromLTRB(14, 8, 14, 96),
                                  itemCount: _cfg.profiles.length,
                                  onReorderItem: (oldIndex, newIndex) async {
                                    final prevProfiles = List<ThrottleProfileItem>.from(_cfg.profiles);
                                    final prevIdx = _cfg.index;
                                    final activeItem = (prevIdx >= 0 && prevIdx < _cfg.profiles.length)
                                        ? _cfg.profiles[prevIdx]
                                        : null;
                                    setState(() {
                                      final item = _cfg.profiles.removeAt(oldIndex);
                                      _cfg.profiles.insert(newIndex, item);
                                      _cfg.index = activeItem == null
                                          ? -1
                                          : _cfg.profiles.indexOf(activeItem);
                                    });
                                    if (!await _save() && mounted) {
                                      setState(() {
                                        _cfg.profiles = prevProfiles;
                                        _cfg.index = prevIdx;
                                      });
                                    }
                                  },
                                  itemBuilder: (context, idx) {
                                    final p = _cfg.profiles[idx];
                                    return Card(
                                      key: ValueKey('sort_${p.id}'),
                                      margin: const EdgeInsets.only(bottom: 8),
                                      child: ListTile(
                                        dense: true,
                                        leading: const Icon(Icons.drag_handle_rounded),
                                        title: Text(
                                          p.name.isNotEmpty ? p.name : p.mode,
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: const TextStyle(fontWeight: FontWeight.w600),
                                        ),
                                        subtitle: Text(
                                          _modeLabel(p),
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: const TextStyle(fontSize: 11.5),
                                        ),
                                      ),
                                    );
                                  },
                                )
                              : ListView.builder(
                              padding: EdgeInsets.fromLTRB(
                                14,
                                8,
                                14,
                                _selectMode ? 16 : 96,
                              ),
                              itemCount: list.length,
                              itemBuilder: (context, idx) {
                                final (i, p) = list[idx];
                                final active = _cfg.index == i;
                                final checked = _selectedIds.contains(p.id);
                                return Card(
                                  margin: const EdgeInsets.only(bottom: 9),
                                  shape: RoundedRectangleBorder(
                                    borderRadius: BorderRadius.circular(14),
                                    side: BorderSide(
                                      color: (active && _cfg.enabled)
                                          ? accent
                                          : theme.dividerColor,
                                      width: (active && _cfg.enabled) ? 1.4 : 0.9,
                                    ),
                                  ),
                                  child: InkWell(
                                    borderRadius: BorderRadius.circular(14),
                                    onTap: () async {
                                      if (_selectMode) {
                                        setState(() {
                                          if (checked) {
                                            _selectedIds.remove(p.id);
                                          } else {
                                            _selectedIds.add(p.id);
                                          }
                                        });
                                        return;
                                      }
                                      final prevIndex = _cfg.index;
                                      setState(() => _cfg.index = i);
                                      if (!await _save() && mounted) {
                                        setState(() => _cfg.index = prevIndex);
                                      }
                                    },
                                    onLongPress: () {
                                      if (!_selectMode) {
                                        setState(() {
                                          _selectMode = true;
                                          _selectedIds.add(p.id);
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
                                            )
                                          else
                                            Padding(
                                              padding: const EdgeInsets.only(
                                                  right: 10),
                                              child: Icon(
                                                active
                                                    ? Icons
                                                        .radio_button_checked_rounded
                                                    : Icons
                                                        .radio_button_unchecked_rounded,
                                                color: active
                                                    ? accent
                                                    : theme.colorScheme.outline,
                                              ),
                                            ),
                                          Expanded(
                                            child: Column(
                                              crossAxisAlignment:
                                                  CrossAxisAlignment.start,
                                              children: [
                                                Row(
                                                  children: [
                                                    if (active &&
                                                        _cfg.enabled) ...[
                                                      QingBadgeTag(
                                                        text: AppLocalizations.of(context)!.throttleActiveBadge,
                                                        color:
                                                            Color(0xFF16A34A),
                                                      ),
                                                      const SizedBox(width: 6),
                                                    ],
                                                    Expanded(
                                                      child: Text(
                                                        p.name.isNotEmpty
                                                            ? p.name
                                                            : (p.match == 'path'
                                                                ? p.path
                                                                : p.host),
                                                        maxLines: 1,
                                                        overflow: TextOverflow
                                                            .ellipsis,
                                                        style: const TextStyle(
                                                          fontSize: 13.8,
                                                          fontWeight:
                                                              FontWeight.w700,
                                                        ),
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                                const SizedBox(height: 3),
                                                Text(
                                                  p.match == 'path'
                                                      ? AppLocalizations.of(context)!.throttleScopePath(p.path)
                                                      : (p.match == 'url'
                                                          ? AppLocalizations.of(context)!.throttleScopeHostPath(p.host, p.path)
                                                          : AppLocalizations.of(context)!.throttleScopeHost(p.host)),
                                                  maxLines: 1,
                                                  overflow:
                                                      TextOverflow.ellipsis,
                                                  style: const TextStyle(
                                                    fontSize: 11.8,
                                                    fontFamily: 'monospace',
                                                  ),
                                                ),
                                                const SizedBox(height: 2),
                                                Text(
                                                  _modeLabel(p),
                                                  maxLines: 2,
                                                  overflow:
                                                      TextOverflow.ellipsis,
                                                  style: TextStyle(
                                                    fontSize: 11.5,
                                                    color: theme.colorScheme
                                                        .onSurfaceVariant,
                                                  ),
                                                ),
                                              ],
                                            ),
                                          ),
                                          if (!_selectMode)
                                            PopupMenuButton<String>(
                                              padding: EdgeInsets.zero,
                                              onSelected: (act) async {
                                                switch (act) {
                                                  case 'activate':
                                                    final prevI = _cfg.index;
                                                    final prevE = _cfg.enabled;
                                                    setState(() {
                                                      _cfg.index = i;
                                                      _cfg.enabled = true;
                                                    });
                                                    if (!await _save() &&
                                                        mounted) {
                                                      setState(() {
                                                        _cfg.index = prevI;
                                                        _cfg.enabled = prevE;
                                                      });
                                                    }
                                                  case 'edit':
                                                    await _openEditor(
                                                        existing: p, index: i);
                                                  case 'rename':
                                                    await _renameProfile(p);
                                                  case 'dup':
                                                    await _duplicateProfile(p);
                                                  case 'del':
                                                    final title =
                                                        p.name.isNotEmpty
                                                            ? p.name
                                                            : (p.match == 'path'
                                                                ? p.path
                                                                : p.host);
                                                    final confirmed =
                                                        await showDangerConfirmDialog(
                                                      context,
                                                      title: AppLocalizations.of(context)!.throttleDeleteTitle,
                                                      message:
                                                          AppLocalizations.of(context)!.throttleDeleteMsg(title),
                                                    );
                                                    if (!confirmed ||
                                                        !mounted) {
                                                      return;
                                                    }
                                                    final prevIdx = _cfg.index;
                                                    final activeItem = (prevIdx >= 0 && prevIdx < _cfg.profiles.length)
                                                        ? _cfg.profiles[prevIdx]
                                                        : null;
                                                    setState(() {
                                                      _cfg.profiles.removeAt(i);
                                                      _cfg.index = activeItem == null
                                                          ? -1
                                                          : _cfg.profiles.indexOf(activeItem);
                                                    });
                                                    if (!await _save() &&
                                                        mounted) {
                                                      setState(() {
                                                        _cfg.profiles
                                                            .insert(i, p);
                                                        _cfg.index = prevIdx;
                                                      });
                                                    }
                                                }
                                              },
                                              itemBuilder: (_) => [
                                                PopupMenuItem(
                                                    value: 'activate',
                                                    child: Text(AppLocalizations.of(context)!.throttleMenuSetActive)),
                                                PopupMenuItem(
                                                    value: 'edit',
                                                    child: Text(AppLocalizations.of(context)!.throttleMenuEditProfile)),
                                                PopupMenuItem(
                                                    value: 'rename',
                                                    child: Text(AppLocalizations.of(context)!.historyMenuRename)),
                                                PopupMenuItem(
                                                    value: 'dup',
                                                    child: Text(AppLocalizations.of(context)!.throttleMenuDuplicate)),
                                                PopupMenuDivider(),
                                                PopupMenuItem(
                                                  value: 'del',
                                                  child: Text(
                                                    AppLocalizations.of(context)!.throttleMenuDeleteProfile,
                                                    style: TextStyle(
                                                        color:
                                                            Color(0xFFDC2626)),
                                                  ),
                                                ),
                                              ],
                                            ),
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
                                ..addAll(list.map((e) => e.$2.id));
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
                            label: AppLocalizations.of(context)!.throttleDeleteSelected,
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

class _ThrottleEditorSheet extends StatefulWidget {
  final ThrottleProfileItem? existing;
  final FlowItem? prefillFlow;
  final List<ThrottlePresetItem> presets;

  const _ThrottleEditorSheet({
    this.existing,
    this.prefillFlow,
    required this.presets,
  });

  @override
  State<_ThrottleEditorSheet> createState() => _ThrottleEditorSheetState();
}

class _ThrottleEditorSheetState extends State<_ThrottleEditorSheet> {
  late String _mode;
  late String _match; // host | path | url
  late bool _wildcard;
  late final TextEditingController _nameCtrl;
  late final TextEditingController _hostCtrl;
  late final TextEditingController _pathCtrl;

  late final TextEditingController _reqDelayMinCtrl;
  late final TextEditingController _reqDelayMaxCtrl;
  late final TextEditingController _respDelayMinCtrl;
  late final TextEditingController _respDelayMaxCtrl;

  late final TextEditingController _minDurMinCtrl;
  late final TextEditingController _minDurMaxCtrl;

  late final TextEditingController _upMinKbpsCtrl;
  late final TextEditingController _upMaxKbpsCtrl;
  late final TextEditingController _upLatencyCtrl;
  late final TextEditingController _downMinKbpsCtrl;
  late final TextEditingController _downMaxKbpsCtrl;
  late final TextEditingController _downLatencyCtrl;
  late final TextEditingController _lossPctCtrl;

  bool get _supportsPathMatch => _mode == 'delay' || _mode == 'mindur';

  @override
  void initState() {
    super.initState();
    final e = widget.existing;
    final pf = e == null ? widget.prefillFlow : null;
    _mode = e?.mode ?? 'delay';
    if (e != null) {
      _match = ((e.match == 'path' || e.match == 'url') &&
              (_mode == 'delay' || _mode == 'mindur'))
          ? e.match
          : 'host';
    } else if (pf != null && pf.path.isNotEmpty) {
      _match = 'url';
    } else {
      _match = 'host';
    }
    _wildcard = e?.wildcard ?? true;
    final cleanPath =
        pf != null ? pf.path.split('?').first : '/api/*';
    _nameCtrl = TextEditingController(
      text: e?.name ?? (pf != null ? LocaleController.currentL10n.throttleDefaultNamePrefix(pf.host) : ''),
    );
    _hostCtrl = TextEditingController(text: e?.host ?? (pf?.host ?? '*'));
    _pathCtrl = TextEditingController(text: e?.path ?? cleanPath);

    _reqDelayMinCtrl =
        TextEditingController(text: (e?.reqDelayMinMs ?? 500).toString());
    _reqDelayMaxCtrl =
        TextEditingController(text: (e?.reqDelayMaxMs ?? 500).toString());
    _respDelayMinCtrl =
        TextEditingController(text: (e?.respDelayMinMs ?? 0).toString());
    _respDelayMaxCtrl =
        TextEditingController(text: (e?.respDelayMaxMs ?? 0).toString());

    _minDurMinCtrl =
        TextEditingController(text: (e?.minDurMinMs ?? 1000).toString());
    _minDurMaxCtrl =
        TextEditingController(text: (e?.minDurMaxMs ?? 1000).toString());

    _upMinKbpsCtrl =
        TextEditingController(text: (e?.upMinKbps ?? 0).toInt().toString());
    _upMaxKbpsCtrl =
        TextEditingController(text: (e?.upMaxKbps ?? 500).toInt().toString());
    _upLatencyCtrl =
        TextEditingController(text: (e?.upLatencyMs ?? 200).toString());
    _downMinKbpsCtrl =
        TextEditingController(text: (e?.downMinKbps ?? 0).toInt().toString());
    _downMaxKbpsCtrl =
        TextEditingController(text: (e?.downMaxKbps ?? 500).toInt().toString());
    _downLatencyCtrl =
        TextEditingController(text: (e?.downLatencyMs ?? 200).toString());
    _lossPctCtrl = TextEditingController(
      text: ((e?.loss ?? 0) * 100).toStringAsFixed(
        ((e?.loss ?? 0) * 100) % 1 == 0 ? 0 : 1,
      ),
    );
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    _hostCtrl.dispose();
    _pathCtrl.dispose();
    _reqDelayMinCtrl.dispose();
    _reqDelayMaxCtrl.dispose();
    _respDelayMinCtrl.dispose();
    _respDelayMaxCtrl.dispose();
    _minDurMinCtrl.dispose();
    _minDurMaxCtrl.dispose();
    _upMinKbpsCtrl.dispose();
    _upMaxKbpsCtrl.dispose();
    _upLatencyCtrl.dispose();
    _downMinKbpsCtrl.dispose();
    _downMaxKbpsCtrl.dispose();
    _downLatencyCtrl.dispose();
    _lossPctCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  void _save() {
    final effectiveMatch = _supportsPathMatch ? _match : 'host';
    final host = _hostCtrl.text.trim();
    final path = _pathCtrl.text.trim();
    if (effectiveMatch == 'path') {
      if (path.isEmpty) {
        _snack(LocaleController.currentL10n.throttleErrNeedPath);
        return;
      }
    } else if (effectiveMatch == 'url') {
      if (host.isEmpty || path.isEmpty) {
        _snack(LocaleController.currentL10n.throttleErrNeedBothHostPath);
        return;
      }
    } else if (host.isEmpty) {
      _snack(LocaleController.currentL10n.throttleErrNeedHost);
      return;
    }

    final reqMin =
        (int.tryParse(_reqDelayMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final reqMax =
        (int.tryParse(_reqDelayMaxCtrl.text.trim()) ?? reqMin)
            .clamp(reqMin, 300000);
    final respMin =
        (int.tryParse(_respDelayMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final respMax =
        (int.tryParse(_respDelayMaxCtrl.text.trim()) ?? respMin)
            .clamp(respMin, 300000);
    final minDurLo =
        (int.tryParse(_minDurMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final minDurHi =
        (int.tryParse(_minDurMaxCtrl.text.trim()) ?? minDurLo)
            .clamp(minDurLo, 300000);

    if (_mode == 'delay' && reqMax <= 0 && respMax <= 0) {
      _snack(LocaleController.currentL10n.throttleErrNeedDelay);
      return;
    }
    if (_mode == 'mindur' && minDurHi <= 0) {
      _snack(LocaleController.currentL10n.throttleErrNeedMinDur);
      return;
    }

    final upMin = (double.tryParse(_upMinKbpsCtrl.text.trim()) ?? 0)
        .clamp(0.0, 10000000.0);
    final upMax = (double.tryParse(_upMaxKbpsCtrl.text.trim()) ?? 500)
        .clamp(upMin, 10000000.0);
    final upLat =
        (int.tryParse(_upLatencyCtrl.text.trim()) ?? 0).clamp(0, 60000);
    final downMin = (double.tryParse(_downMinKbpsCtrl.text.trim()) ?? 0)
        .clamp(0.0, 10000000.0);
    final downMax = (double.tryParse(_downMaxKbpsCtrl.text.trim()) ?? 500)
        .clamp(downMin, 10000000.0);
    final downLat =
        (int.tryParse(_downLatencyCtrl.text.trim()) ?? 0).clamp(0, 60000);
    final lossPct = (double.tryParse(_lossPctCtrl.text.trim()) ?? 0)
        .clamp(0.0, 100.0);

    final targetLabel = effectiveMatch == 'path'
        ? path
        : (effectiveMatch == 'url' ? '$host$path' : host);
    Navigator.pop(
      context,
      ThrottleProfileItem(
        id: widget.existing?.id ??
            'th-${DateTime.now().millisecondsSinceEpoch}',
        name: _nameCtrl.text.trim().isEmpty
            ? '$_mode ($targetLabel)'
            : _nameCtrl.text.trim(),
        host: effectiveMatch == 'path' ? '*' : host,
        mode: _mode,
        match: effectiveMatch,
        path: (effectiveMatch == 'path' || effectiveMatch == 'url') ? path : '',
        wildcard: (effectiveMatch == 'path' || effectiveMatch == 'url')
            ? _wildcard
            : null,
        upMinKbps: upMin,
        upMaxKbps: upMax,
        upLatencyMs: upLat,
        downMinKbps: downMin,
        downMaxKbps: downMax,
        downLatencyMs: downLat,
        loss: lossPct / 100.0,
        reqDelayMinMs: reqMin,
        reqDelayMaxMs: reqMax,
        respDelayMinMs: respMin,
        respDelayMaxMs: respMax,
        minDurMinMs: minDurLo,
        minDurMaxMs: minDurHi,
        deviceScope: widget.existing?.deviceScope ?? '',
        deviceIds: List<String>.from(widget.existing?.deviceIds ?? const []),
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
    final modeItems = <DropdownMenuItem<String>>[
      DropdownMenuItem(value: 'delay', child: Text(AppLocalizations.of(context)!.throttleModeDelayDesc)),
      DropdownMenuItem(value: 'mindur', child: Text(AppLocalizations.of(context)!.throttleModeMinDurDesc)),
      DropdownMenuItem(value: 'custom', child: Text(AppLocalizations.of(context)!.throttleModeCustomDesc)),
      ...widget.presets.map(
        (p) => DropdownMenuItem(
          value: p.mode,
          child: Text(
              '${p.name} (${p.downMaxKbps.toInt()}kbps / ${p.latencyMs}ms${p.loss > 0 ? AppLocalizations.of(context)!.throttleLossSuffix((p.loss * 100).toStringAsFixed(0)) : ''})'),
        ),
      ),
    ];
    final validMode = modeItems.any((e) => e.value == _mode) ? _mode : 'delay';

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
              title: widget.existing == null ? AppLocalizations.of(context)!.throttleEditorNewTitle : AppLocalizations.of(context)!.throttleEditorEditTitle,
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _nameCtrl,
              decoration: InputDecoration(
                labelText: AppLocalizations.of(context)!.throttleProfileNameLabel,
                hintText: AppLocalizations.of(context)!.throttleEditorNameHint,
                isDense: true,
              ),
            ),
            const SizedBox(height: 10),
            DropdownButtonFormField<String>(
              initialValue: validMode,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: AppLocalizations.of(context)!.throttleEditorModeLabel,
                isDense: true,
              ),
              items: modeItems,
              onChanged: (v) {
                if (v != null) {
                  setState(() {
                    _mode = v;
                    if (!_supportsPathMatch) _match = 'host';
                  });
                }
              },
            ),
            const SizedBox(height: 10),
            if (_supportsPathMatch) ...[
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  _chip(AppLocalizations.of(context)!.throttleMatchByHost, _match == 'host',
                      () => setState(() => _match = 'host'), accent),
                  _chip(AppLocalizations.of(context)!.throttleMatchByPath, _match == 'path',
                      () => setState(() => _match = 'path'), accent),
                  _chip(AppLocalizations.of(context)!.throttleMatchHostPath, _match == 'url',
                      () => setState(() => _match = 'url'), accent),
                ],
              ),
              const SizedBox(height: 8),
            ],
            if (!_supportsPathMatch || _match == 'host' || _match == 'url') ...[
              TextField(
                controller: _hostCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.throttleHostMatchLabel,
                  isDense: true,
                ),
              ),
              if (_supportsPathMatch && _match == 'url')
                const SizedBox(height: 8),
            ],
            if (_supportsPathMatch && (_match == 'path' || _match == 'url')) ...[
              TextField(
                controller: _pathCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.throttlePathMatchLabel,
                  isDense: true,
                ),
              ),
              SwitchListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: Text(AppLocalizations.of(context)!.throttlePathWildcard,
                    style: TextStyle(fontSize: 12.5)),
                value: _wildcard,
                onChanged: (v) => setState(() => _wildcard = v),
              ),
            ],
            const SizedBox(height: 10),
            if (_mode == 'delay') ...[
              Text(AppLocalizations.of(context)!.throttleReqDelayRange,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _reqDelayMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMinMs,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _reqDelayMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMaxMs,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(AppLocalizations.of(context)!.throttleRespDelayRange,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _respDelayMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMinMs,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _respDelayMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMaxMs,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
            ] else if (_mode == 'mindur') ...[
              Text(AppLocalizations.of(context)!.throttleMinDurRange,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _minDurMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMinFloorMs,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _minDurMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMaxFloorMs,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
            ] else if (_mode == 'custom') ...[
              Text(AppLocalizations.of(context)!.throttleUpBandLat,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _upMinKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMinKbps,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _upMaxKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMaxKbps,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _upLatencyCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblLatMs,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(AppLocalizations.of(context)!.throttleDownBandLat,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _downMinKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMinKbps,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _downMaxKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblMaxKbps,
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _downLatencyCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.throttleLblLatMs,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              TextField(
                controller: _lossPctCtrl,
                keyboardType:
                    const TextInputType.numberWithOptions(decimal: true),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.throttleLblLossPct,
                  suffixText: '%',
                  isDense: true,
                ),
              ),
            ],
            const SizedBox(height: 16),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onPressed: _save,
                child: Text(AppLocalizations.of(context)!.throttleSaveProfileBtn,
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
