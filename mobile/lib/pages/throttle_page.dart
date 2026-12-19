import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/qing_ui_kit.dart';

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
          _loadError = '无法从本地内核读取限速配置，已锁定写入以防覆盖原有规则。';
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
        _loadError = '读取限速配置异常：$e';
      });
    }
  }

  Future<bool> _save() async {
    if (!_loaded) {
      _snack('限速配置尚未成功载入，已禁止写回以防覆盖旧规则');
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveThrottle(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      _snack('保存限速配置失败：$err');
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
          name: '全局 · ${pr.name}',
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
      _snack('已立即切换并启用「${pr.name}」弱网预设');
    }
  }

  Future<void> _exportThrottle() async {
    final raw = await widget.ctrl.rulesApi.exportThrottleConfig();
    if (!mounted) return;
    if (raw == null || raw.isEmpty) {
      _snack('导出限速规则失败');
      return;
    }
    final res = await NativeBridge.exportAndShareFile(
      fileName: 'qing-throttle.json',
      content: raw,
      share: true,
    );
    if (!mounted) return;
    _snack(res['ok'] == true ? '已导出限速配置并调用系统分享' : '导出失败：${res['error']}');
  }

  Future<void> _importThrottle() async {
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      if (picked['cancelled'] != true) {
        _snack('读取文件失败：${picked['error'] ?? '未选择文件'}');
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final res = await widget.ctrl.rulesApi.importThrottleConfig(content);
    if (!mounted) return;
    if (res['ok'] == true) {
      _snack('已导入 ${res['profiles'] ?? 0} 条限速方案');
      await _load();
    } else {
      _snack('导入失败：${res['error'] ?? '格式不支持'}');
    }
  }

  Future<void> _renameProfile(ThrottleProfileItem p) async {
    final ctrl = TextEditingController(text: p.name);
    final next = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: const Text('重命名限速方案'),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: const InputDecoration(labelText: '方案名称', isDense: true),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dctx),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dctx, ctrl.text.trim()),
            child: const Text('保存'),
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
    final base = '${p.name.isNotEmpty ? p.name : p.mode} 副本';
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
      _snack('已复制副本「$name」');
    }
  }

  Future<void> _batchDelete() async {
    final targets =
        _cfg.profiles.where((p) => _selectedIds.contains(p.id)).toList();
    if (targets.isEmpty) return;
    final ok = await showDangerConfirmDialog(
      context,
      title: '批量删除限速方案',
      message: '确定删除已选中的 ${targets.length} 条限速方案吗？此操作无法撤销。',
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
      _snack('已删除 ${targets.length} 条限速方案');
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
      return '延迟放行 · 请求 ${_rangeLabel(p.reqDelayMinMs, p.reqDelayMaxMs)} / 响应 ${_rangeLabel(p.respDelayMinMs, p.respDelayMaxMs)}';
    }
    if (p.mode == 'mindur') {
      return '最小耗时 · ≥ ${_rangeLabel(p.minDurMinMs, p.minDurMaxMs)}';
    }
    if (p.mode == 'custom') {
      final lossStr = p.loss > 0
          ? ' · 丢包 ${(p.loss * 100).toStringAsFixed(1)}%'
          : '';
      return '自定义 · 上 ${_kbpsRangeLabel(p.upMinKbps, p.upMaxKbps)}(${p.upLatencyMs}ms) / 下 ${_kbpsRangeLabel(p.downMinKbps, p.downMaxKbps)}(${p.downLatencyMs}ms)$lossStr';
    }
    for (final pr in _presets) {
      if (pr.mode == p.mode) {
        return '${pr.name} · 下行 ${pr.downMaxKbps.toInt()}kbps · 延迟 ${pr.latencyMs}ms${pr.loss > 0 ? " · 丢包 ${(pr.loss * 100).toStringAsFixed(1)}%" : ""}';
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
              title: const Text('拖拽调整限速方案顺序'),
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
              title: Text('已选 ${_selectedIds.length} 条方案'),
            )
          : AppBar(
              title: const Text('网速限制 / 弱网模拟'),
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
                            name: '离线（无响应）',
                            loss: 1,
                          ),
                        );
                      case 'offline-drop':
                        _quickApplyPreset(
                          ThrottlePresetItem(
                            mode: 'offline-drop',
                            name: '离线（断开）',
                            loss: 1,
                          ),
                        );
                      case 'import':
                        _importThrottle();
                      case 'export':
                        _exportThrottle();
                    }
                  },
                  itemBuilder: (_) => const [
                    PopupMenuItem(value: 'offline', child: Text('一键离线（挂起无响应）')),
                    PopupMenuItem(value: 'offline-drop', child: Text('一键离线（立即断开）')),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'sort', child: Text('拖拽排序')),
                    PopupMenuItem(value: 'select', child: Text('多选批量删除')),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'import', child: Text('导入限速配置')),
                    PopupMenuItem(value: 'export', child: Text('导出限速配置')),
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
              label: const Text('新建限速',
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: '加载限速配置失败',
                  message: _loadError ?? '请确认本地抓包内核运行正常后重试。',
                  onRetry: _load,
                )
              : Column(
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 4),
                      child: QingSearchField(
                        controller: _searchCtrl,
                        hintText: '搜索限速方案名称、域名、路径或模式…',
                        onChanged: (v) => setState(() => _searchQuery = v),
                      ),
                    ),
                    if (_presets.isNotEmpty) ...[
                      Padding(
                        padding: const EdgeInsets.fromLTRB(14, 4, 14, 2),
                        child: Row(
                          children: [
                            Text(
                              '内置弱网预设（点选立即全局生效）',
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
                                  ? '暂无限速方案'
                                  : '没有匹配的限速方案',
                              subtitle: _cfg.profiles.isEmpty
                                  ? '可点上方内置弱网预设一键启用，或点右下角「新建限速」自定义带宽/丢包/延迟放行与最小耗时。'
                                  : '可尝试清空搜索词查看全部方案。',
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
                                                      const QingBadgeTag(
                                                        text: '生效中',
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
                                                      ? '路径：${p.path}'
                                                      : (p.match == 'url'
                                                          ? '域名：${p.host} · 路径：${p.path}'
                                                          : '域名：${p.host}'),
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
                                                      title: '删除限速方案',
                                                      message:
                                                          '确定删除限速方案「$title」吗？此操作无法撤销。',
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
                                              itemBuilder: (_) => const [
                                                PopupMenuItem(
                                                    value: 'activate',
                                                    child: Text('设为生效并开启')),
                                                PopupMenuItem(
                                                    value: 'edit',
                                                    child: Text('编辑方案')),
                                                PopupMenuItem(
                                                    value: 'rename',
                                                    child: Text('重命名')),
                                                PopupMenuItem(
                                                    value: 'dup',
                                                    child: Text('复制副本')),
                                                PopupMenuDivider(),
                                                PopupMenuItem(
                                                  value: 'del',
                                                  child: Text(
                                                    '删除方案',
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
                            label: '删除所选',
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
      text: e?.name ?? (pf != null ? '限速 ${pf.host}' : ''),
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
        _snack('请填写路径匹配表达式（例：/api/*）');
        return;
      }
    } else if (effectiveMatch == 'url') {
      if (host.isEmpty || path.isEmpty) {
        _snack('域名+路径组合模式请同时填写域名与路径');
        return;
      }
    } else if (host.isEmpty) {
      _snack('请填写域名匹配（支持 * 通配符，* 表示全部）');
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
      _snack('延迟放行模式请至少填写一个大于 0 的毫秒数');
      return;
    }
    if (_mode == 'mindur' && minDurHi <= 0) {
      _snack('最小耗时模式请填写大于 0 的毫秒数');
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
          fontWeight: sel ? FontWeight.w700 : FontWeight.w500,
          color: sel ? inkOnAccent(accent) : null,
        ),
      ),
      selected: sel,
      selectedColor: accent,
      showCheckmark: false,
      visualDensity: VisualDensity.compact,
      onSelected: (_) => onTap(),
    );
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    final modeItems = <DropdownMenuItem<String>>[
      const DropdownMenuItem(value: 'delay', child: Text('延迟放行（请求前/响应前额外等待）')),
      const DropdownMenuItem(value: 'mindur', child: Text('最小耗时（不足下限时补齐等待）')),
      const DropdownMenuItem(value: 'custom', child: Text('自定义带宽 / 延迟 / 丢包')),
      ...widget.presets.map(
        (p) => DropdownMenuItem(
          value: p.mode,
          child: Text(
              '${p.name} (${p.downMaxKbps.toInt()}kbps / ${p.latencyMs}ms${p.loss > 0 ? " / 丢包${(p.loss * 100).toStringAsFixed(0)}%" : ""})'),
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
              title: widget.existing == null ? '新建网速限制方案' : '编辑网速限制方案',
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _nameCtrl,
              decoration: const InputDecoration(
                labelText: '方案名称',
                hintText: '例：弱网测试 / 支付接口最小耗时 2 秒',
                isDense: true,
              ),
            ),
            const SizedBox(height: 10),
            DropdownButtonFormField<String>(
              initialValue: validMode,
              isExpanded: true,
              decoration: const InputDecoration(
                labelText: '限速模式',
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
                  _chip('按域名', _match == 'host',
                      () => setState(() => _match = 'host'), accent),
                  _chip('按路径', _match == 'path',
                      () => setState(() => _match = 'path'), accent),
                  _chip('域名 + 路径', _match == 'url',
                      () => setState(() => _match = 'url'), accent),
                ],
              ),
              const SizedBox(height: 8),
            ],
            if (!_supportsPathMatch || _match == 'host' || _match == 'url') ...[
              TextField(
                controller: _hostCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  labelText: '域名匹配（支持 * ? 通配符，* 表示全部）',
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
                decoration: const InputDecoration(
                  labelText: '路径匹配（不含查询串，例 /api/v1/*）',
                  isDense: true,
                ),
              ),
              SwitchListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: const Text('路径启用通配符（* / ?）',
                    style: TextStyle(fontSize: 12.5)),
                value: _wildcard,
                onChanged: (v) => setState(() => _wildcard = v),
              ),
            ],
            const SizedBox(height: 10),
            if (_mode == 'delay') ...[
              const Text('请求前延迟区间 (ms)',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _reqDelayMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最小 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _reqDelayMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最大 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              const Text('响应前延迟区间 (ms)',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _respDelayMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最小 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _respDelayMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最大 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
            ] else if (_mode == 'mindur') ...[
              const Text('请求最小总耗时区间 (ms)',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _minDurMinCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最小下限 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _minDurMaxCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最大下限 (ms)',
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
            ] else if (_mode == 'custom') ...[
              const Text('上行带宽与延迟',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _upMinKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最小 kbps',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _upMaxKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最大 kbps',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _upLatencyCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '延迟 ms',
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              const Text('下行带宽与延迟',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _downMinKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最小 kbps',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _downMaxKbpsCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '最大 kbps',
                        isDense: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: TextField(
                      controller: _downLatencyCtrl,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(
                        labelText: '延迟 ms',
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
                decoration: const InputDecoration(
                  labelText: '请求丢包率 (0~100%)',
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
                child: const Text('保存限速方案',
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
