import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';

/// 网关访问控制管理页（支持范围与桌面端完全一致）：
/// - L4 网络层：仅允许 / 绕行 / 屏蔽；支持域名、IP/CIDR
/// - L7 应用层：仅允许 / 绕行 / 屏蔽(出) / 屏蔽(入) / 挂起(出) / 挂起(入)；支持域名、IP/CIDR、HTTP、WebSocket
/// - 单条匹配规则独立支持 Method、URL/目标、通配符开关、启停开关
/// - 文件夹分组管理与全局挂起超时秒数设置
class GatewayPage extends StatefulWidget {
  final CaptureController ctrl;

  const GatewayPage({super.key, required this.ctrl});

  @override
  State<GatewayPage> createState() => _GatewayPageState();
}

class _GatewayPageState extends State<GatewayPage> {
  GatewayConfigData _cfg = GatewayConfigData();
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;
  String _selectedFolder = '__ALL__';

  static const _actionLabels = {
    'allow': '仅允许',
    'bypass': '绕行(不抓包)',
    'block': '屏蔽(出)',
    'blockIn': '屏蔽(入)',
    'suspend': '挂起(出)',
    'suspendIn': '挂起(入)',
  };

  static const _ruleTypeLabels = {
    'domain': '域名',
    'ip': 'IP/CIDR',
    'http': 'HTTP',
    'ws': 'WebSocket',
  };

  @override
  void initState() {
    super.initState();
    _load();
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
          _loadError = '无法从本地内核读取网关配置，已锁定写入以防覆盖原有规则。';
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
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = '读取网关配置异常：$e';
      });
    }
  }

  Future<bool> _save() async {
    if (!_loaded) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('网关配置尚未成功载入，已禁止写回以防覆盖旧规则')),
        );
      }
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveGateway(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('保存网关配置失败：$err')),
      );
      return false;
    }
    return true;
  }

  Future<void> _openSuspendSecDialog() async {
    final ctrl = TextEditingController(
      text: (_cfg.suspendSec > 0 ? _cfg.suspendSec : 60).toString(),
    );
    final res = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('网关挂起超时时长'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '命中「挂起(出/入)」规则时，不中断连接并等待指定秒数以模拟网络超时（默认 60 秒）。',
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
                labelText: '挂起秒数',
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
          FilledButton(
            onPressed: () {
              final v = int.tryParse(ctrl.text.trim()) ?? 60;
              Navigator.pop(ctx, v.clamp(1, 600));
            },
            child: const Text('保存'),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (res == null || !mounted) return;
    setState(() => _cfg.suspendSec = res);
    await _save();
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已将网关挂起时长设为 $res 秒')),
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
                      '网关文件夹管理',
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
                            if (n.isEmpty || _cfg.folders.contains(n)) return;
                            setState(
                                () => _cfg.folders = [..._cfg.folders, n]);
                            setSheetState(() {});
                            nameCtrl.clear();
                            await _save();
                          },
                          child: const Text('添加'),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    if (_cfg.folders.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(
                          '暂无网关文件夹。',
                          style: TextStyle(
                            fontSize: 12.5,
                            color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      ..._cfg.folders.map((f) {
                        final cnt = _cfg.gateways
                            .where((g) => g.folder == f)
                            .length;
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
                                tooltip: '删除文件夹',
                                icon: const Icon(Icons.delete_outline_rounded,
                                    size: 18),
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

  Future<void> _openEditor({GatewayEntryItem? existing}) async {
    final saved = await showModalBottomSheet<GatewayEntryItem>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _GatewayEditorSheet(
        existing: existing,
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
    if (_selectedFolder == '__ALL__') return _cfg.gateways;
    if (_selectedFolder.isEmpty) {
      return _cfg.gateways
          .where((g) => g.folder.isEmpty || !_cfg.folders.contains(g.folder))
          .toList();
    }
    return _cfg.gateways.where((g) => g.folder == _selectedFolder).toList();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _visibleEntries;

    return Scaffold(
      appBar: AppBar(
        title: const Text('网关控制'),
        actions: [
          IconButton(
            tooltip: '挂起超时 (${_cfg.suspendSec > 0 ? _cfg.suspendSec : 60}s)',
            icon: const Icon(Icons.timer_outlined),
            onPressed: _loaded ? _openSuspendSecDialog : null,
          ),
          IconButton(
            tooltip: '管理文件夹',
            icon: const Icon(Icons.create_new_folder_outlined),
            onPressed: _loaded ? _openFolderManager : null,
          ),
          Switch(
            value: _cfg.enabled,
            onChanged: _loaded
                ? (v) async {
                    final prev = _cfg.enabled;
                    setState(() => _cfg.enabled = v);
                    final ok = await _save();
                    if (!ok && mounted) {
                      setState(() => _cfg.enabled = prev);
                    }
                  }
                : null,
          ),
          const SizedBox(width: 8),
        ],
      ),
      floatingActionButton: _loaded
          ? FloatingActionButton.extended(
              heroTag: 'qing_gw_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () => _openEditor(),
              icon: const Icon(Icons.add_rounded),
              label: const Text('新建网关',
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: '加载网关配置失败',
                  message: _loadError ?? '请确认本地抓包内核运行正常后重试。',
                  onRetry: _load,
                )
              : Column(
              children: [
                if (_cfg.folders.isNotEmpty)
                  SizedBox(
                    height: 44,
                    child: ListView(
                      scrollDirection: Axis.horizontal,
                      padding: const EdgeInsets.symmetric(
                          horizontal: 14, vertical: 4),
                      children: [
                        _folderChip('__ALL__', '全部 (${_cfg.gateways.length})'),
                        _folderChip('', '根目录'),
                        ..._cfg.folders.map((f) => _folderChip(f, f)),
                      ],
                    ),
                  ),
                Expanded(
                  child: list.isEmpty
                      ? Center(
                          child: Padding(
                            padding: const EdgeInsets.all(28),
                            child: Text(
                              '暂无网关规则。\n支持 L4/L7 的「仅允许」「绕行」「屏蔽(出/入)」「挂起(出/入)」及域名、IP/CIDR、HTTP、WebSocket 匹配。\n优先级：仅允许 > 绕行 > 屏蔽 > 挂起。',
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
                            final g = list[i];
                            final urls = g.rules
                                .where((r) => r.enabled)
                                .map((e) =>
                                    '${e.method.isNotEmpty ? "${e.method} " : ""}${e.url}')
                                .join(', ');
                            final actLabel = _actionLabels[g.action] ?? g.action;
                            final typeLabel =
                                _ruleTypeLabels[g.ruleType] ?? g.ruleType;
                            final isBlock = g.action.startsWith('block');
                            final isSuspend = g.action.startsWith('suspend');
                            final tagColor = isBlock
                                ? const Color(0xFFEF4444)
                                : (isSuspend
                                    ? const Color(0xFFF59E0B)
                                    : accent);
                            return Card(
                              margin: const EdgeInsets.only(bottom: 10),
                              child: ListTile(
                                title: Row(
                                  children: [
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                          horizontal: 6, vertical: 2),
                                      decoration: BoxDecoration(
                                        color:
                                            tagColor.withValues(alpha: 0.16),
                                        borderRadius: BorderRadius.circular(6),
                                      ),
                                      child: Text(
                                        '${g.layer.toUpperCase()} · $actLabel',
                                        style: TextStyle(
                                          fontSize: 10.5,
                                          fontWeight: FontWeight.w700,
                                          color: tagColor,
                                        ),
                                      ),
                                    ),
                                    const SizedBox(width: 7),
                                    Expanded(
                                      child: Text(
                                        g.name.isNotEmpty ? g.name : urls,
                                        overflow: TextOverflow.ellipsis,
                                        style: const TextStyle(
                                            fontWeight: FontWeight.w700),
                                      ),
                                    ),
                                  ],
                                ),
                                subtitle: Text(
                                  '${g.folder.isNotEmpty ? "[${g.folder}] " : ""}$typeLabel (${g.rules.length}) · $urls',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                      fontSize: 12, fontFamily: 'monospace'),
                                ),
                                trailing: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Switch(
                                      value: g.enabled,
                                      onChanged: (v) async {
                                        final prev = g.enabled;
                                        setState(() => g.enabled = v);
                                        final ok = await _save();
                                        if (!ok && mounted) {
                                          setState(() => g.enabled = prev);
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
                                        final title =
                                            g.name.isNotEmpty ? g.name : urls;
                                        final confirmed =
                                            await showDangerConfirmDialog(
                                          context,
                                          title: '删除网关规则',
                                          message:
                                              '确定删除网关规则「$title」吗？此操作无法撤销。',
                                        );
                                        if (!confirmed || !mounted) return;
                                        final idx = _cfg.gateways.indexOf(g);
                                        if (idx < 0) return;
                                        setState(
                                            () => _cfg.gateways.removeAt(idx));
                                        final ok = await _save();
                                        if (!ok && mounted) {
                                          setState(() => _cfg.gateways
                                              .insert(idx, g));
                                        }
                                      },
                                    ),
                                  ],
                                ),
                                onTap: () => _openEditor(existing: g),
                              ),
                            );
                          },
                        ),
                ),
              ],
            ),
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
}

class _GatewayEditorSheet extends StatefulWidget {
  final GatewayEntryItem? existing;
  final List<String> folders;
  final String defaultFolder;

  const _GatewayEditorSheet({
    this.existing,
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
    _layer = e?.layer ?? 'l7';
    _action = e?.action ?? 'block';
    _ruleType = e?.ruleType ?? 'domain';
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _showInList = e?.showInList ?? false;
    _nameCtrl = TextEditingController(text: e?.name ?? '');
    _rules = e != null && e.rules.isNotEmpty
        ? e.rules
            .map((r) => GatewayMatchRule(
                  method: r.method,
                  url: r.url,
                  wildcard: r.wildcard,
                  enabled: r.enabled,
                ))
            .toList()
        : [GatewayMatchRule(url: 'example.com', wildcard: true, enabled: true)];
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
        const SnackBar(content: Text('请至少填写一条域名、IP/CIDR 或 URL 匹配项')),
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
            Text(
              widget.existing == null ? '新建网关规则' : '编辑网关规则',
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
            const SizedBox(height: 10),
            const Text('作用层级',
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 8,
              children: [
                ChoiceChip(
                  label: const Text('应用层 L7'),
                  selected: _layer == 'l7',
                  onSelected: (_) => setState(() => _layer = 'l7'),
                ),
                ChoiceChip(
                  label: const Text('网络层 L4'),
                  selected: _layer == 'l4',
                  onSelected: (_) => setState(() {
                    _layer = 'l4';
                    if (_ruleType == 'http' || _ruleType == 'ws') {
                      _ruleType = 'domain';
                    }
                    if (_action == 'blockIn' || _action.startsWith('suspend')) {
                      _action = 'block';
                    }
                  }),
                ),
              ],
            ),
            const SizedBox(height: 8),
            const Text('动作策略',
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                ChoiceChip(
                  label: const Text('仅允许'),
                  selected: _action == 'allow',
                  onSelected: (_) => setState(() => _action = 'allow'),
                ),
                ChoiceChip(
                  label: const Text('绕行(不抓包)'),
                  selected: _action == 'bypass',
                  onSelected: (_) => setState(() => _action = 'bypass'),
                ),
                ChoiceChip(
                  label: Text(_layer == 'l7' ? '屏蔽(出)' : '屏蔽'),
                  selected: _action == 'block',
                  onSelected: (_) => setState(() => _action = 'block'),
                ),
                if (_layer == 'l7') ...[
                  ChoiceChip(
                    label: const Text('屏蔽(入)'),
                    selected: _action == 'blockIn',
                    onSelected: (_) => setState(() => _action = 'blockIn'),
                  ),
                  ChoiceChip(
                    label: const Text('挂起(出)'),
                    selected: _action == 'suspend',
                    onSelected: (_) => setState(() => _action = 'suspend'),
                  ),
                  ChoiceChip(
                    label: const Text('挂起(入)'),
                    selected: _action == 'suspendIn',
                    onSelected: (_) => setState(() => _action = 'suspendIn'),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 8),
            const Text('匹配类型',
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                ChoiceChip(
                  label: const Text('域名'),
                  selected: _ruleType == 'domain',
                  onSelected: (_) => setState(() => _ruleType = 'domain'),
                ),
                ChoiceChip(
                  label: const Text('IP / CIDR'),
                  selected: _ruleType == 'ip',
                  onSelected: (_) => setState(() => _ruleType = 'ip'),
                ),
                if (_layer == 'l7') ...[
                  ChoiceChip(
                    label: const Text('HTTP URL'),
                    selected: _ruleType == 'http',
                    onSelected: (_) => setState(() => _ruleType = 'http'),
                  ),
                  ChoiceChip(
                    label: const Text('WebSocket'),
                    selected: _ruleType == 'ws',
                    onSelected: (_) => setState(() => _ruleType = 'ws'),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Text(
                  '匹配目标列表（${_rules.length} 项）',
                  style: const TextStyle(
                      fontSize: 12.5, fontWeight: FontWeight.w700),
                ),
                const Spacer(),
                TextButton.icon(
                  onPressed: () => setState(() {
                    _rules.add(GatewayMatchRule(wildcard: true, enabled: true));
                  }),
                  icon: const Icon(Icons.add_rounded, size: 17),
                  label: const Text('添加匹配项'),
                ),
              ],
            ),
            ...List.generate(_rules.length, (idx) {
              final r = _rules[idx];
              return Card(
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
                              width: 88,
                              child: DropdownButtonFormField<String>(
                                initialValue: _methods.contains(r.method)
                                    ? r.method
                                    : '',
                                isExpanded: true,
                                decoration: const InputDecoration(
                                  isDense: true,
                                  border: OutlineInputBorder(),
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
                              key: ValueKey('gw_url_$idx'),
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
                                border: const OutlineInputBorder(),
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
                            label: const Text('通配符 * ?',
                                style: TextStyle(fontSize: 11.5)),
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
                title: const Text('在抓包列表中显示被屏蔽的流量'),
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
                child: const Text('保存网关规则',
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
