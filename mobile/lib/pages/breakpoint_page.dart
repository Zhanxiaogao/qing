import 'dart:async';
import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';

/// 断点拦截与实时执行器页面（支持范围与桌面端一致）：
/// - Tab 1「挂起队列」：支持修改请求 Method/URL/头/体 与响应 StatusCode/StatusText/头/体、
///   大正文/图片/二进制识别与 64KB 文本预览、本地文件替换正文（单体与协同通用）、原样放行、延长 +60s、中止
/// - Tab 2「断点规则」：完整 HTTP 方法、匹配类型/通配符、高级过滤表达式（Filter）、文件夹分组、全局超时设置
class BreakpointPage extends StatefulWidget {
  final CaptureController ctrl;
  final int initialTab; // 0 = 挂起队列, 1 = 断点规则

  const BreakpointPage({
    super.key,
    required this.ctrl,
    this.initialTab = 0,
  });

  @override
  State<BreakpointPage> createState() => _BreakpointPageState();
}

class _BreakpointPageState extends State<BreakpointPage>
    with SingleTickerProviderStateMixin {
  late final TabController _tabCtrl;
  BreakpointStoreData _store = BreakpointStoreData();
  List<PendingBreakpointItem> _pending = [];
  int _timeoutSec = 0; // 0 = 默认 60s
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;
  Timer? _pollTimer;
  String _selectedFolder = '__ALL__';

  @override
  void initState() {
    super.initState();
    _tabCtrl = TabController(
      length: 2,
      vsync: this,
      initialIndex: widget.initialTab,
    );
    _loadAll();
    _pollTimer = Timer.periodic(
      const Duration(milliseconds: 900),
      (_) => _refreshPending(),
    );
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    _tabCtrl.dispose();
    super.dispose();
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
          _loadError = '无法从本地内核读取断点规则，已锁定写入以防覆盖原有规则。';
        });
        return;
      }
      List<PendingBreakpointItem> pend = const [];
      int timeoutSec = 0;
      try {
        pend = await widget.ctrl.rulesApi.fetchPendingBreakpoints();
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
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = '读取断点配置异常：$e';
      });
    }
  }

  Future<void> _refreshPending() async {
    try {
      final pend = await widget.ctrl.rulesApi.fetchPendingBreakpoints();
      if (!mounted) return;
      setState(() => _pending = pend);
      widget.ctrl.pendingBreakpointCount = pend.length;
    } catch (_) {}
  }

  Future<bool> _saveStore() async {
    if (!_loaded) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('断点配置尚未成功载入，已禁止写回以防覆盖旧规则')),
        );
      }
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveBreakpoints(_store);
    if (!mounted) return err == null;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('保存断点配置失败：$err')),
      );
      return false;
    }
    return true;
  }

  Future<void> _openTimeoutDialog() async {
    final ctrl = TextEditingController(
      text: (_timeoutSec > 0 ? _timeoutSec : 60).toString(),
    );
    final res = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('断点默认挂起超时'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '超过该时间未处置的断点将自动原样放行（范围 5~600 秒，填 0 恢复默认 60 秒）。',
              style: TextStyle(
                fontSize: 12.5,
                color: Theme.of(ctx).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: ctrl,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                labelText: '超时秒数',
                suffixText: '秒',
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          TextButton(
            onPressed: () => Navigator.pop(ctx, 0),
            child: const Text('恢复默认(60s)'),
          ),
          FilledButton(
            onPressed: () {
              final v = int.tryParse(ctrl.text.trim()) ?? 60;
              Navigator.pop(ctx, v);
            },
            child: const Text('保存'),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (res == null || !mounted) return;
    final err = await widget.ctrl.rulesApi.saveBreakpointTimeout(res);
    if (!mounted) return;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      setState(() => _timeoutSec = res);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(res == 0 ? '已恢复默认超时 60 秒' : '已设置断点超时为 $res 秒'),
        ),
      );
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
                    const Text(
                      '断点文件夹管理',
                      style:
                          TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: nameCtrl,
                            decoration: const InputDecoration(
                              labelText: '新建文件夹名称',
                              isDense: true,
                              border: OutlineInputBorder(),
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
                          child: const Text('添加'),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    if (_store.folders.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(
                          '暂无断点文件夹。',
                          style: TextStyle(
                            fontSize: 12.5,
                            color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      ..._store.folders.map((f) {
                        final cnt =
                            _store.items.where((r) => r.folder == f).length;
                        return ListTile(
                          dense: true,
                          contentPadding: EdgeInsets.zero,
                          leading: const Icon(Icons.folder_outlined, size: 20),
                          title: Text('$f ($cnt)'),
                          trailing: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              IconButton(
                                tooltip: '重命名',
                                icon: const Icon(Icons.edit_outlined, size: 18),
                                onPressed: () async {
                                  final rc = TextEditingController(text: f);
                                  final nn = await showDialog<String>(
                                    context: ctx,
                                    builder: (dctx) => AlertDialog(
                                      title: const Text('重命名文件夹'),
                                      content: TextField(
                                        controller: rc,
                                        autofocus: true,
                                        decoration: const InputDecoration(
                                          isDense: true,
                                          border: OutlineInputBorder(),
                                        ),
                                      ),
                                      actions: [
                                        TextButton(
                                          onPressed: () => Navigator.pop(dctx),
                                          child: const Text('取消'),
                                        ),
                                        FilledButton(
                                          onPressed: () => Navigator.pop(
                                              dctx, rc.text.trim()),
                                          child: const Text('保存'),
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
                                tooltip: '删除文件夹（规则移回根目录）',
                                icon: const Icon(Icons.delete_outline_rounded,
                                    size: 18),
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
                      }),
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
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(action == 'abort' ? '已中止该请求' : '已原样放行')),
      );
    }
    await _refreshPending();
  }

  Future<void> _extend(PendingBreakpointItem p) async {
    final err = await widget.ctrl.rulesApi.extendBreakpoint(p.id);
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(err ?? '已延长挂起时间 +60 秒')),
    );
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
        // 修复：使用 rulesApi 以确保协同模式编辑桌面端挂起断点时发往桌面端
        api: widget.ctrl.rulesApi,
      ),
    );
    if (done == true) {
      await _refreshPending();
    }
  }

  Future<void> _openRuleEditor({BreakpointRule? existing}) async {
    final saved = await showModalBottomSheet<BreakpointRule>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _BreakpointRuleSheet(
        existing: existing,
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
    if (_selectedFolder == '__ALL__') return _store.items;
    if (_selectedFolder.isEmpty) {
      return _store.items
          .where((r) => r.folder.isEmpty || !_store.folders.contains(r.folder))
          .toList();
    }
    return _store.items.where((r) => r.folder == _selectedFolder).toList();
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return Scaffold(
      appBar: AppBar(
        title: const Text('断点拦截'),
        actions: [
          IconButton(
            tooltip: '超时设置 (${_timeoutSec > 0 ? _timeoutSec : 60}s)',
            icon: const Icon(Icons.timer_outlined),
            onPressed: _loaded ? _openTimeoutDialog : null,
          ),
          IconButton(
            tooltip: '管理文件夹',
            icon: const Icon(Icons.create_new_folder_outlined),
            onPressed: _loaded ? _openFolderManager : null,
          ),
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
          const SizedBox(width: 8),
        ],
        bottom: TabBar(
          controller: _tabCtrl,
          tabs: [
            Tab(text: '挂起队列 (${_pending.length})'),
            Tab(text: '断点规则 (${_store.items.length})'),
          ],
        ),
      ),
      floatingActionButton: _loaded
          ? FloatingActionButton.extended(
              heroTag: 'qing_bp_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () {
                _tabCtrl.animateTo(1);
                _openRuleEditor();
              },
              icon: const Icon(Icons.add_rounded),
              label: const Text('新建断点',
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: '加载断点配置失败',
                  message: _loadError ?? '请确认本地抓包内核运行正常后重试。',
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

    if (_pending.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(28),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.pause_circle_outline_rounded,
                size: 52,
                color: theme.colorScheme.outline,
              ),
              const SizedBox(height: 12),
              Text(
                _store.enabled ? '当前无挂起断点' : '断点总开关尚未开启',
                style:
                    const TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 6),
              Text(
                '当前默认挂起超时：${_timeoutSec > 0 ? _timeoutSec : 60} 秒（点右上角时钟可调）。\n后台命中断点时自动弹出高优通知并提供放行/中止操作。',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 12.5,
                  height: 1.5,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      );
    }

    return ListView.builder(
      padding: const EdgeInsets.fromLTRB(14, 10, 14, 96),
      itemCount: _pending.length,
      itemBuilder: (context, i) {
        final p = _pending[i];
        final isReq = p.phase == 'request';
        final bodySize = isReq ? p.reqBodySize : p.respBodySize;
        final bodyKind = isReq ? p.reqBodyKind : p.respBodyKind;
        final hasRepl = isReq ? p.reqHasReplacement : p.respHasReplacement;
        return Card(
          margin: const EdgeInsets.only(bottom: 10),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 7, vertical: 2),
                      decoration: BoxDecoration(
                        color: (isReq
                                ? const Color(0xFFEF4444)
                                : const Color(0xFF3B82F6))
                            .withValues(alpha: 0.16),
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Text(
                        isReq ? '请求阶段' : '响应阶段 (${p.statusCode})',
                        style: TextStyle(
                          fontSize: 11.5,
                          fontWeight: FontWeight.w700,
                          color: isReq
                              ? const Color(0xFFEF4444)
                              : const Color(0xFF3B82F6),
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        p.ruleName.isNotEmpty ? p.ruleName : '断点 #${p.seq}',
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ),
                    Text(
                      '剩余 ${p.remainSeconds}s',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: p.remainSeconds <= 15
                            ? const Color(0xFFEF4444)
                            : accent,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Text(
                  '${p.method} ${p.url}',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style:
                      const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                ),
                if (bodySize > 0 || hasRepl) ...[
                  const SizedBox(height: 4),
                  Text(
                    '正文：$bodyKind · ${_formatBytes(bodySize)}${hasRepl ? " · 已替换为本地文件" : ""}',
                    style: TextStyle(
                      fontSize: 11.5,
                      color: hasRepl
                          ? const Color(0xFF16A34A)
                          : theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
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
                      onPressed: () => _openPendingEditor(p),
                      icon: const Icon(Icons.edit_rounded, size: 16),
                      label: const Text('编辑并放行',
                          style: TextStyle(fontWeight: FontWeight.w700)),
                    ),
                    FilledButton.tonal(
                      style: FilledButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                      onPressed: () => _quickResolve(p, 'resume'),
                      child: const Text('原样放行'),
                    ),
                    OutlinedButton(
                      style: OutlinedButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                      onPressed: () => _extend(p),
                      child: const Text('+60s'),
                    ),
                    OutlinedButton(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: const Color(0xFFEF4444),
                        visualDensity: VisualDensity.compact,
                      ),
                      onPressed: () => _quickResolve(p, 'abort'),
                      child: const Text('中止'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _buildRulesTab(BuildContext context) {
    final theme = Theme.of(context);
    final list = _visibleRules;

    return Column(
      children: [
        if (_store.folders.isNotEmpty)
          SizedBox(
            height: 44,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 4),
              children: [
                _folderChip('__ALL__', '全部 (${_store.items.length})'),
                _folderChip('', '根目录'),
                ..._store.folders.map((f) => _folderChip(f, f)),
              ],
            ),
          ),
        Expanded(
          child: list.isEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(28),
                    child: Text(
                      '暂无断点规则。\n点击右下角「新建断点」添加 URL/域名/正则或高级过滤表达式（支持请求、响应或双阶段拦截）。',
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        fontSize: 13.5,
                        color: theme.colorScheme.onSurfaceVariant,
                        height: 1.5,
                      ),
                    ),
                  ),
                )
              : ListView.builder(
                  padding: const EdgeInsets.fromLTRB(14, 10, 14, 96),
                  itemCount: list.length,
                  itemBuilder: (context, i) {
                    final r = list[i];
                    final stages = <String>[
                      if (r.onRequest) '请求',
                      if (r.onResponse) '响应',
                    ].join(' + ');
                    return Card(
                      margin: const EdgeInsets.only(bottom: 10),
                      child: ListTile(
                        title: Text(
                          r.name.isNotEmpty
                              ? r.name
                              : (r.filter.isNotEmpty
                                  ? r.filter
                                  : r.urlPattern),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                        subtitle: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              r.matchSummary,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                  fontSize: 11.5, fontFamily: 'monospace'),
                            ),
                            Text(
                              '${r.folder.isNotEmpty ? "[${r.folder}] " : ""}阶段：$stages',
                              style: TextStyle(
                                fontSize: 11.5,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                        trailing: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Switch(
                              value: r.enabled,
                              onChanged: (v) async {
                                final prev = r.enabled;
                                setState(() => r.enabled = v);
                                final ok = await _saveStore();
                                if (!ok && mounted) {
                                  setState(() => r.enabled = prev);
                                }
                              },
                            ),
                            IconButton(
                              tooltip: '删除规则',
                              icon: const Icon(
                                Icons.delete_outline_rounded,
                                size: 20,
                                color: Color(0xFFDC2626),
                              ),
                              onPressed: () async {
                                final title = r.name.isNotEmpty
                                    ? r.name
                                    : r.matchSummary;
                                final confirmed = await showDangerConfirmDialog(
                                  context,
                                  title: '删除断点规则',
                                  message: '确定删除断点规则「$title」吗？此操作无法撤销。',
                                );
                                if (!confirmed || !mounted) return;
                                final idx = _store.items.indexOf(r);
                                if (idx < 0) return;
                                setState(() => _store.items.removeAt(idx));
                                final ok = await _saveStore();
                                if (!ok && mounted) {
                                  setState(() => _store.items.insert(idx, r));
                                }
                              },
                            ),
                          ],
                        ),
                        onTap: () => _openRuleEditor(existing: r),
                      ),
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _folderChip(String key, String label) {
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ChoiceChip(
        label: Text(label, style: const TextStyle(fontSize: 12)),
        selected: _selectedFolder == key,
        onSelected: (_) => setState(() => _selectedFolder = key),
      ),
    );
  }

  static String _formatBytes(int n) {
    if (n < 1024) return '$n B';
    if (n < 1024 * 1024) return '${(n / 1024).toStringAsFixed(1)} KB';
    return '${(n / (1024 * 1024)).toStringAsFixed(2)} MB';
  }
}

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
  late String _method;
  late final TextEditingController _firstCtrl; // URL 或 状态码
  late final TextEditingController _statusTextCtrl; // 响应状态短语
  late final TextEditingController _headersCtrl;
  late final TextEditingController _bodyCtrl;
  bool _submitting = false;
  bool _uploadingFile = false;
  bool _loadingPreview = false;
  bool _hasFileReplacement = false;
  String _replacedFileName = '';
  bool _bodyInline = true;

  @override
  void initState() {
    super.initState();
    final p = widget.item;
    _isReq = p.phase == 'request';
    _method = _methods.contains(p.method.toUpperCase())
        ? p.method.toUpperCase()
        : 'GET';
    _firstCtrl = TextEditingController(
      text: _isReq ? p.url : p.statusCode.toString(),
    );
    _statusTextCtrl = TextEditingController(text: p.statusText);
    final hdrs = _isReq ? p.reqHeaders : p.respHeaders;
    _headersCtrl = TextEditingController(
      text: hdrs.map((h) => '${h[0]}: ${h[1]}').join('\n'),
    );
    _bodyCtrl = TextEditingController(text: _isReq ? p.reqBody : p.respBody);
    _bodyInline = _isReq ? p.reqBodyInline : p.respBodyInline;
    _hasFileReplacement = _isReq ? p.reqHasReplacement : p.respHasReplacement;
  }

  @override
  void dispose() {
    _firstCtrl.dispose();
    _statusTextCtrl.dispose();
    _headersCtrl.dispose();
    _bodyCtrl.dispose();
    super.dispose();
  }

  List<List<String>> _parseHeaders(String text) {
    final out = <List<String>>[];
    for (final line in text.split('\n')) {
      final idx = line.indexOf(':');
      if (idx <= 0) continue;
      out.add([line.substring(0, idx).trim(), line.substring(idx + 1).trim()]);
    }
    return out;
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
        setState(() {
          _bodyCtrl.text = txt;
          _bodyInline = true;
        });
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('拉取正文预览失败（断点可能已超时）')),
        );
      }
    } finally {
      if (mounted) setState(() => _loadingPreview = false);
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
            SnackBar(content: Text((picked['error'] as String?) ?? '读取文件失败')),
          );
        }
        return;
      }
      final fname = (picked['name'] as String?) ?? 'body.bin';
      final err = await widget.api.uploadPendingBreakpointBody(
        id: widget.item.id,
        side: _isReq ? 'req' : 'resp',
        base64Data: (picked['base64'] as String?) ?? '',
        filename: fname,
        contentType: (picked['mimeType'] as String?) ?? '',
      );
      if (!mounted) return;
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      } else {
        setState(() {
          _hasFileReplacement = true;
          _replacedFileName = fname;
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('已将正文替换为文件「$fname」，点击放行后生效')),
        );
      }
    } finally {
      if (mounted) setState(() => _uploadingFile = false);
    }
  }

  Future<void> _clearFileReplacement() async {
    final err = await widget.api.clearPendingBreakpointBody(
      id: widget.item.id,
      side: _isReq ? 'req' : 'resp',
    );
    if (!mounted) return;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
    } else {
      setState(() {
        _hasFileReplacement = false;
        _replacedFileName = '';
      });
    }
  }

  Future<void> _submit(String action) async {
    setState(() => _submitting = true);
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
        reqHeaders: _parseHeaders(_headersCtrl.text),
        // 若已通过 /breakpoints/body 替换了文件，不再发送 reqBody 字符串以免覆盖二进制文件字节
        reqBody: (_hasFileReplacement || !_bodyInline) ? null : _bodyCtrl.text,
      );
    } else {
      err = await widget.api.resolveBreakpoint(
        widget.item.id,
        action: 'resume',
        statusCode:
            int.tryParse(_firstCtrl.text.trim()) ?? widget.item.statusCode,
        statusText: _statusTextCtrl.text.trim(),
        respHeaders: _parseHeaders(_headersCtrl.text),
        respBody:
            (_hasFileReplacement || !_bodyInline) ? null : _bodyCtrl.text,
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
            Text(
              _isReq ? '编辑请求断点' : '编辑响应断点',
              style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 10),
            if (_isReq)
              Row(
                children: [
                  SizedBox(
                    width: 104,
                    child: DropdownButtonFormField<String>(
                      initialValue: _method,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: '方法',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: _methods
                          .map(
                              (m) => DropdownMenuItem(value: m, child: Text(m)))
                          .toList(),
                      onChanged: (v) {
                        if (v != null) setState(() => _method = v);
                      },
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _firstCtrl,
                      style: const TextStyle(
                          fontSize: 12.5, fontFamily: 'monospace'),
                      decoration: const InputDecoration(
                        labelText: '请求 URL',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                ],
              )
            else
              Row(
                children: [
                  SizedBox(
                    width: 112,
                    child: TextField(
                      controller: _firstCtrl,
                      keyboardType: TextInputType.number,
                      style: const TextStyle(
                          fontSize: 12.5, fontFamily: 'monospace'),
                      decoration: const InputDecoration(
                        labelText: '状态码',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _statusTextCtrl,
                      style: const TextStyle(
                          fontSize: 12.5, fontFamily: 'monospace'),
                      decoration: const InputDecoration(
                        labelText: '状态短语 (如 OK / Forbidden)',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                ],
              ),
            const SizedBox(height: 10),
            TextField(
              controller: _headersCtrl,
              minLines: 3,
              maxLines: 6,
              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
              decoration: InputDecoration(
                labelText:
                    _isReq ? '请求头 (每行 Key: Value)' : '响应头 (每行 Key: Value)',
                border: const OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 10),

            // 大正文/图片/二进制提示 + 本地文件替换正文
            Row(
              children: [
                Text(
                  _isReq ? '请求体' : '响应体',
                  style: const TextStyle(
                      fontSize: 13, fontWeight: FontWeight.w700),
                ),
                if (bodySize > 0) ...[
                  const SizedBox(width: 6),
                  Text(
                    '($bodyKind · ${_BreakpointPageState._formatBytes(bodySize)})',
                    style: TextStyle(
                      fontSize: 11.5,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
                const Spacer(),
                TextButton.icon(
                  onPressed: _uploadingFile ? null : _replaceBodyWithFile,
                  icon: _uploadingFile
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.upload_file_rounded, size: 17),
                  label: const Text('选文件替换正文'),
                ),
              ],
            ),
            if (_hasFileReplacement)
              Container(
                width: double.infinity,
                margin: const EdgeInsets.only(bottom: 8),
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                decoration: BoxDecoration(
                  color: const Color(0xFF16A34A).withValues(alpha: 0.14),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Row(
                  children: [
                    const Icon(Icons.check_circle_rounded,
                        color: Color(0xFF16A34A), size: 18),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        '已用本地文件替换正文${_replacedFileName.isNotEmpty ? "：$_replacedFileName" : ""}（放行后生效）',
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: Color(0xFF16A34A),
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: _clearFileReplacement,
                      child: const Text('撤销'),
                    ),
                  ],
                ),
              ),
            if (!_bodyInline && !_hasFileReplacement)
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
                      '当前正文为非内联内容（类型：${bodyKind.isEmpty ? "binary" : bodyKind}${bodyCt.isNotEmpty ? " · $bodyCt" : ""}，共 ${_BreakpointPageState._formatBytes(bodySize)}）。',
                      style: const TextStyle(fontSize: 12.5),
                    ),
                    const SizedBox(height: 8),
                    Wrap(
                      spacing: 8,
                      children: [
                        OutlinedButton.icon(
                          onPressed:
                              _loadingPreview ? null : _loadBodyPreviewText,
                          icon: const Icon(Icons.visibility_outlined, size: 16),
                          label: Text(
                              _loadingPreview ? '加载中…' : '加载前 64KB 文本预览'),
                        ),
                        FilledButton.tonalIcon(
                          onPressed:
                              _uploadingFile ? null : _replaceBodyWithFile,
                          icon: const Icon(Icons.upload_file_rounded, size: 16),
                          label: const Text('用本地文件替换'),
                        ),
                      ],
                    ),
                  ],
                ),
              )
            else if (!_hasFileReplacement)
              TextField(
                controller: _bodyCtrl,
                minLines: 4,
                maxLines: 8,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  border: OutlineInputBorder(),
                ),
              ),
            const SizedBox(height: 14),
            Row(
              children: [
                Expanded(
                  child: OutlinedButton(
                    style: OutlinedButton.styleFrom(
                      foregroundColor: const Color(0xFFEF4444),
                    ),
                    onPressed: _submitting ? null : () => _submit('abort'),
                    child: const Text('中止请求'),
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
                    child: const Text('应用修改并放行',
                        style: TextStyle(fontWeight: FontWeight.w700)),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _BreakpointRuleSheet extends StatefulWidget {
  final BreakpointRule? existing;
  final KernelApi api;
  final List<String> folders;
  final String defaultFolder;

  const _BreakpointRuleSheet({
    this.existing,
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
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _useFilter = (e?.filter.trim().isNotEmpty ?? false);
    _method = e?.method ?? '';
    if (!_methods.contains(_method)) _method = '';
    _matchType = (e?.matchType.isNotEmpty == true) ? e!.matchType : 'any';
    _wildcard = e?.wildcardEnabled ?? true;
    _onReq = e?.onRequest ?? true;
    _onResp = e?.onResponse ?? false;
    _nameCtrl = TextEditingController(text: e?.name ?? '');
    _urlCtrl = TextEditingController(text: e?.urlPattern ?? '*example.com*');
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
        _filterCheckMsg = '请输入过滤表达式';
      });
      return;
    }
    setState(() => _validating = true);
    try {
      final err = await widget.api.validateFilter(expr);
      if (!mounted) return;
      setState(() {
        _filterCheckOk = err == null;
        _filterCheckMsg = err ?? '表达式语法校验通过';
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
          const SnackBar(content: Text('请填写高级过滤表达式')),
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
          SnackBar(content: Text('过滤表达式有误：$err')),
        );
        return;
      }
    } else if (pat.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('请填写 URL 匹配表达式')),
      );
      return;
    }
    if (!_onReq && !_onResp) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('请至少勾选「请求」或「响应」其中一个阶段')),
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
            Text(
              widget.existing == null ? '新建断点规则' : '编辑断点规则',
              style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: _nameCtrl,
                    decoration: const InputDecoration(
                      labelText: '规则名称',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                ),
                if (widget.folders.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _folder,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: '文件夹',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('根目录')),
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
            Row(
              children: [
                const Text('匹配条件',
                    style:
                        TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
                const Spacer(),
                ChoiceChip(
                  label: const Text('标准匹配', style: TextStyle(fontSize: 11.5)),
                  selected: !_useFilter,
                  visualDensity: VisualDensity.compact,
                  onSelected: (_) => setState(() => _useFilter = false),
                ),
                const SizedBox(width: 6),
                ChoiceChip(
                  label: const Text('高级表达式', style: TextStyle(fontSize: 11.5)),
                  selected: _useFilter,
                  visualDensity: VisualDensity.compact,
                  onSelected: (_) => setState(() => _useFilter = true),
                ),
              ],
            ),
            const SizedBox(height: 8),
            if (!_useFilter) ...[
              Row(
                children: [
                  SizedBox(
                    width: 96,
                    child: DropdownButtonFormField<String>(
                      initialValue: _method,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: '方法',
                        isDense: true,
                        border: OutlineInputBorder(),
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
                      decoration: const InputDecoration(
                        labelText: '匹配维度',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: const [
                        DropdownMenuItem(value: 'any', child: Text('默认(URL)')),
                        DropdownMenuItem(value: 'url', child: Text('完整 URL')),
                        DropdownMenuItem(value: 'host', child: Text('仅域名')),
                        DropdownMenuItem(value: 'regex', child: Text('正则表达式')),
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
                decoration: const InputDecoration(
                  labelText: 'URL / 域名匹配',
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
              if (_matchType != 'regex')
                SwitchListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: const Text('启用通配符（* / ?）',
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
                decoration: const InputDecoration(
                  labelText: '过滤表达式 (Filter)',
                  hintText: '例：host == "api.example.com" && path contains "/pay"',
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 6),
              Row(
                children: [
                  OutlinedButton.icon(
                    onPressed: _validating ? null : _validateFilterExpr,
                    icon: const Icon(Icons.check_circle_outline, size: 16),
                    label: Text(_validating ? '校验中…' : '校验表达式'),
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
            const SizedBox(height: 10),
            Row(
              children: [
                FilterChip(
                  label: const Text('拦截请求'),
                  selected: _onReq,
                  onSelected: (v) => setState(() => _onReq = v),
                ),
                const SizedBox(width: 10),
                FilterChip(
                  label: const Text('拦截响应'),
                  selected: _onResp,
                  onSelected: (v) => setState(() => _onResp = v),
                ),
              ],
            ),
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
                child: const Text('保存断点规则',
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
