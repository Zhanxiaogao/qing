import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';

/// 重写规则管理页（与桌面端支持范围完全一致）：
/// - 5 大重写类型：替换请求 / 替换响应 / 重定向 / 修改请求 / 修改响应（并兼容历史单目标规则）
/// - 完整 HTTP 方法、匹配类型（any/url/host/regex）、通配符开关、高级过滤表达式（Filter）
/// - 替换响应/请求三部分独立开关、本地文件上传（单体与协同通用）、动态响应模板（dynamic）
/// - 修改类多条 ModifyOp（增删改 Query/Header、修改 Body、正则 .*、大小写 Aa、$1 分组）
/// - 文件夹分组管理（新建 / 重命名 / 删除 / 筛选 / 归属）
class RewritePage extends StatefulWidget {
  final CaptureController ctrl;

  const RewritePage({super.key, required this.ctrl});

  @override
  State<RewritePage> createState() => _RewritePageState();
}

class _RewritePageState extends State<RewritePage> {
  RewriteConfigData _cfg = RewriteConfigData();
  List<RewriteRule> _rules = [];
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;
  String _selectedFolder = '__ALL__'; // __ALL__ | ''(根目录) | 文件夹名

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
      final cfg = await widget.ctrl.rulesApi.fetchRewriteConfigOrNull();
      final list = await widget.ctrl.rulesApi.fetchRewriteRulesOrNull();
      if (!mounted) return;
      if (cfg == null || list == null) {
        setState(() {
          _loading = false;
          _loaded = false;
          _loadError = '无法从本地内核读取重写规则，已锁定写入以防覆盖已有规则。';
        });
        return;
      }
      setState(() {
        _cfg = cfg;
        _rules = list;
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
        _loadError = '读取重写规则异常：$e';
      });
    }
  }

  Future<void> _toggleGlobal(bool v) async {
    if (!_loaded) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('重写配置尚未成功载入，请先刷新后重试')),
      );
      return;
    }
    final prev = _cfg.enabled;
    setState(() => _cfg.enabled = v);
    final ok = await widget.ctrl.rulesApi.saveRewriteConfig(enabled: v);
    if (!ok && mounted) {
      setState(() => _cfg.enabled = prev);
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('保存重写总开关失败')),
      );
    }
  }

  Future<void> _persistConfig() async {
    if (!_loaded) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('重写配置尚未成功载入，已取消写回')),
        );
      }
      return;
    }
    final ok = await widget.ctrl.rulesApi.saveRewriteConfig(
      enabled: _cfg.enabled,
      folders: _cfg.folders,
    );
    if (!ok && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('保存重写配置失败')),
      );
    }
  }

  Future<bool> _persistRules() async {
    if (!_loaded) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('重写规则尚未成功载入，已取消保存以防覆盖原有规则')),
        );
      }
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveRewriteRules(_rules);
    if (!mounted) return err == null;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('保存重写规则失败：$err')),
      );
      return false;
    }
    return true;
  }

  List<RewriteRule> get _visibleRules {
    if (_selectedFolder == '__ALL__') return _rules;
    if (_selectedFolder.isEmpty) {
      return _rules
          .where((r) => r.folder.isEmpty || !_cfg.folders.contains(r.folder))
          .toList();
    }
    return _rules.where((r) => r.folder == _selectedFolder).toList();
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
                      '重写规则文件夹',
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
                            setState(() => _cfg.folders = [..._cfg.folders, n]);
                            setSheetState(() {});
                            nameCtrl.clear();
                            await _persistConfig();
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
                          '暂无文件夹，可在上方新建用于分组管理重写规则。',
                          style: TextStyle(
                            fontSize: 12.5,
                            color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      ..._cfg.folders.map((f) {
                        final cnt = _rules.where((r) => r.folder == f).length;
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
                                    for (final r in _rules) {
                                      if (r.folder == f) r.folder = nn;
                                    }
                                    if (_selectedFolder == f) {
                                      _selectedFolder = nn;
                                    }
                                  });
                                  setSheetState(() {});
                                  await _persistConfig();
                                  await _persistRules();
                                },
                              ),
                              IconButton(
                                tooltip: '删除文件夹（规则移回根目录）',
                                icon: const Icon(Icons.delete_outline_rounded,
                                    size: 18),
                                onPressed: () async {
                                  setState(() {
                                    _cfg.folders = _cfg.folders
                                        .where((x) => x != f)
                                        .toList();
                                    for (final r in _rules) {
                                      if (r.folder == f) r.folder = '';
                                    }
                                    if (_selectedFolder == f) {
                                      _selectedFolder = '__ALL__';
                                    }
                                  });
                                  setSheetState(() {});
                                  await _persistConfig();
                                  await _persistRules();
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

  Future<void> _openEditor({RewriteRule? existing}) async {
    final saved = await showModalBottomSheet<RewriteRule>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _RewriteEditorSheet(
        existing: existing,
        api: widget.ctrl.rulesApi,
        folders: _cfg.folders,
        defaultFolder:
            _selectedFolder == '__ALL__' ? '' : _selectedFolder,
      ),
    );
    if (saved == null) return;
    setState(() {
      if (existing != null) {
        final idx = _rules.indexWhere((e) => e.id == existing.id);
        if (idx >= 0) {
          _rules[idx] = saved;
        } else {
          _rules.insert(0, saved);
        }
      } else {
        _rules.insert(0, saved);
      }
    });
    await _persistRules();
  }

  Color _badgeColor(String type, Color accent) {
    return switch (type) {
      'replaceRequest' => const Color(0xFF0284C7),
      'replaceResponse' => const Color(0xFF16A34A),
      'redirect' => const Color(0xFF8B5CF6),
      'modifyRequest' => const Color(0xFFF59E0B),
      'modifyResponse' => const Color(0xFFEC4899),
      _ => accent,
    };
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _visibleRules;

    return Scaffold(
      appBar: AppBar(
        title: const Text('重写规则'),
        actions: [
          IconButton(
            tooltip: '管理文件夹',
            icon: const Icon(Icons.create_new_folder_outlined),
            onPressed: _loaded ? _openFolderManager : null,
          ),
          Switch(
            value: _cfg.enabled,
            onChanged: _loaded ? _toggleGlobal : null,
          ),
          const SizedBox(width: 8),
        ],
      ),
      floatingActionButton: _loaded
          ? FloatingActionButton.extended(
              heroTag: 'qing_rewrite_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () => _openEditor(),
              icon: const Icon(Icons.add_rounded),
              label: const Text('新建规则',
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: '加载重写规则失败',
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
                        _folderChip('__ALL__', '全部 (${_rules.length})'),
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
                              '暂无重写规则。\n支持「替换请求 / 替换响应 / 重定向 / 修改请求 / 修改响应」全部 5 种桌面端重写类型与动态模板。',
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
                            final bc = _badgeColor(r.type, accent);
                            return Card(
                              margin: const EdgeInsets.only(bottom: 10),
                              child: ListTile(
                                title: Row(
                                  children: [
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                          horizontal: 6, vertical: 2),
                                      decoration: BoxDecoration(
                                        color: bc.withValues(alpha: 0.16),
                                        borderRadius: BorderRadius.circular(6),
                                      ),
                                      child: Text(
                                        r.typeBadgeLabel,
                                        style: TextStyle(
                                          fontSize: 10.5,
                                          fontWeight: FontWeight.w700,
                                          color: bc,
                                        ),
                                      ),
                                    ),
                                    const SizedBox(width: 7),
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
                                            fontWeight: FontWeight.w700),
                                      ),
                                    ),
                                  ],
                                ),
                                subtitle: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    const SizedBox(height: 3),
                                    Text(
                                      r.matchSummary,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: const TextStyle(
                                          fontSize: 11.5,
                                          fontFamily: 'monospace'),
                                    ),
                                    Text(
                                      '${r.folder.isNotEmpty ? "[${r.folder}] " : ""}${r.summaryText}',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 12,
                                        color:
                                            theme.colorScheme.onSurfaceVariant,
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
                                        final ok = await _persistRules();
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
                                            : r.summaryText;
                                        final confirmed =
                                            await showDangerConfirmDialog(
                                          context,
                                          title: '删除重写规则',
                                          message:
                                              '确定删除重写规则「$title」吗？此操作无法撤销。',
                                        );
                                        if (!confirmed || !mounted) return;
                                        final idx = _rules.indexOf(r);
                                        if (idx < 0) return;
                                        setState(() => _rules.removeAt(idx));
                                        final ok = await _persistRules();
                                        if (!ok && mounted) {
                                          setState(() => _rules.insert(idx, r));
                                        }
                                      },
                                    ),
                                  ],
                                ),
                                onTap: () => _openEditor(existing: r),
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
    final selected = _selectedFolder == key;
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ChoiceChip(
        label: Text(label, style: const TextStyle(fontSize: 12)),
        selected: selected,
        onSelected: (_) => setState(() => _selectedFolder = key),
      ),
    );
  }
}

class _RewriteEditorSheet extends StatefulWidget {
  final RewriteRule? existing;
  final KernelApi api;
  final List<String> folders;
  final String defaultFolder;

  const _RewriteEditorSheet({
    this.existing,
    required this.api,
    required this.folders,
    this.defaultFolder = '',
  });

  @override
  State<_RewriteEditorSheet> createState() => _RewriteEditorSheetState();
}

class _RewriteEditorSheetState extends State<_RewriteEditorSheet> {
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

  static const _typeDefs = [
    ('replaceResponse', '替换响应'),
    ('replaceRequest', '替换请求'),
    ('redirect', '重定向'),
    ('modifyResponse', '修改响应'),
    ('modifyRequest', '修改请求'),
  ];

  static const _reqModKinds = [
    ('addQuery', '新增 Query'),
    ('modifyQuery', '修改 Query'),
    ('removeQuery', '删除 Query'),
    ('addHeader', '新增请求头'),
    ('modifyHeader', '修改请求头'),
    ('removeHeader', '删除请求头'),
    ('modifyBody', '修改请求体'),
  ];

  static const _respModKinds = [
    ('addHeader', '新增响应头'),
    ('modifyHeader', '修改响应头'),
    ('removeHeader', '删除响应头'),
    ('modifyBody', '修改响应体'),
  ];

  late String _type; // replaceResponse | replaceRequest | redirect | modifyRequest | modifyResponse | ''(旧)
  late String _folder;
  late bool _useFilter;
  late String _method;
  late String _matchType; // any | url | host | regex
  late bool _wildcard;
  late final TextEditingController _nameCtrl;
  late final TextEditingController _urlCtrl;
  late final TextEditingController _filterCtrl;

  // 重定向字段
  late final TextEditingController _redirectToCtrl;
  late final TextEditingController _redirectExcludeCtrl;
  late bool _preserveHost;

  // 替换请求/响应共用字段
  late bool _lineOn;
  late bool _headersOn;
  late bool _bodyOn;
  late String _reqMethod;
  late final TextEditingController _reqPathCtrl;
  late final TextEditingController _statusCtrl;
  late final TextEditingController _headersCtrl;
  late String _bodyType; // text | empty | file | dynamic
  late final TextEditingController _bodyCtrl;

  // 修改类操作列表
  late List<RewriteModifyOp> _mods;

  // 兼容旧单目标规则（当编辑老规则且未切到 5 大类型时保留）
  late String _legacyKind;
  late String _legacyTarget;
  late String _legacyOp;
  late final TextEditingController _legacyHeaderCtrl;
  late final TextEditingController _legacyValCtrl;
  late final TextEditingController _legacyBodyMatchCtrl;
  late final TextEditingController _legacyBodyReplaceCtrl;

  bool _uploading = false;
  bool _validating = false;
  String? _filterCheckMsg;
  bool _filterCheckOk = true;

  @override
  void initState() {
    super.initState();
    final e = widget.existing;
    _type = e != null
        ? (e.type.isNotEmpty ? e.type : '')
        : 'replaceResponse';
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _useFilter = (e?.filter.trim().isNotEmpty ?? false);
    _method = e?.method ?? '';
    if (!_methods.contains(_method)) _method = '';
    _matchType = (e?.matchType.isNotEmpty == true) ? e!.matchType : 'any';
    _wildcard = e?.wildcardEnabled ?? true;

    _nameCtrl = TextEditingController(text: e?.name ?? '');
    _urlCtrl = TextEditingController(text: e?.urlPattern ?? '*');
    _filterCtrl = TextEditingController(text: e?.filter ?? '');

    _redirectToCtrl = TextEditingController(text: e?.redirectTo ?? '');
    _redirectExcludeCtrl =
        TextEditingController(text: e?.redirectExclude ?? '');
    _preserveHost = e?.preserveHost ?? false;

    _lineOn = e?.statusOn ??
        ((e?.statusValue.isNotEmpty ?? false) ||
            (e?.reqMethod.isNotEmpty ?? false) ||
            (e?.reqPath.isNotEmpty ?? false));
    _headersOn = e?.headersOn ?? (e?.headersValue.isNotEmpty ?? false);
    _bodyOn = e?.bodyOn ??
        ((e?.bodyValue.isNotEmpty ?? false) || e?.bodyType == 'empty');
    if (e == null) {
      // 新建替换响应时默认开启响应体方便上手
      _bodyOn = true;
    }

    _reqMethod = e?.reqMethod ?? '';
    _reqPathCtrl = TextEditingController(text: e?.reqPath ?? '');
    _statusCtrl = TextEditingController(text: e?.statusValue ?? '200');
    _headersCtrl = TextEditingController(text: e?.headersValue ?? '');
    final bt = e?.bodyType ?? 'text';
    _bodyType = const ['text', 'empty', 'file', 'dynamic'].contains(bt)
        ? bt
        : 'text';
    _bodyCtrl = TextEditingController(text: e?.bodyValue ?? '');

    _mods = e != null && e.mods.isNotEmpty
        ? e.mods
            .map((m) => RewriteModifyOp(
                  kind: m.kind,
                  pattern: m.pattern,
                  replace: m.replace,
                  regex: m.regex,
                  caseSensitive: m.caseSensitive,
                  enabled: m.enabled,
                ))
            .toList()
        : [RewriteModifyOp(kind: 'modifyBody')];

    _legacyKind = e?.kind ?? 'response';
    _legacyTarget = e?.target.isNotEmpty == true ? e!.target : 'body';
    _legacyOp = e?.op.isNotEmpty == true ? e!.op : 'set';
    _legacyHeaderCtrl = TextEditingController(text: e?.headerName ?? '');
    _legacyValCtrl = TextEditingController(text: e?.value ?? '');
    _legacyBodyMatchCtrl = TextEditingController(text: e?.bodyMatch ?? '');
    _legacyBodyReplaceCtrl = TextEditingController(text: e?.bodyReplace ?? '');
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    _urlCtrl.dispose();
    _filterCtrl.dispose();
    _redirectToCtrl.dispose();
    _redirectExcludeCtrl.dispose();
    _reqPathCtrl.dispose();
    _statusCtrl.dispose();
    _headersCtrl.dispose();
    _bodyCtrl.dispose();
    _legacyHeaderCtrl.dispose();
    _legacyValCtrl.dispose();
    _legacyBodyMatchCtrl.dispose();
    _legacyBodyReplaceCtrl.dispose();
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

  Future<void> _pickAndUploadBodyFile() async {
    setState(() => _uploading = true);
    try {
      final picked = await NativeBridge.pickBinaryFile();
      if (!mounted) return;
      if (picked['ok'] != true) {
        if (picked['cancelled'] != true) {
          _snack((picked['error'] as String?) ?? '读取文件失败');
        }
        return;
      }
      final up = await widget.api.uploadRewriteFile(
        filename: (picked['name'] as String?) ?? 'body.bin',
        base64Data: (picked['base64'] as String?) ?? '',
      );
      if (!mounted) return;
      if (up['ok'] == true) {
        setState(() {
          _bodyCtrl.text = (up['path'] as String?) ?? '';
          _bodyOn = true;
          _bodyType = 'file';
        });
        _snack('文件已上传至内核并关联路径（${up['name']} · ${up['size']} B）');
      } else {
        _snack((up['error'] as String?) ?? '上传文件失败');
      }
    } finally {
      if (mounted) setState(() => _uploading = false);
    }
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _save() async {
    final filterExpr = _useFilter ? _filterCtrl.text.trim() : '';
    final pat = _urlCtrl.text.trim();
    if (_useFilter) {
      if (filterExpr.isEmpty) {
        _snack('请填写过滤表达式，或切回标准 URL 匹配');
        return;
      }
      final err = await widget.api.validateFilter(filterExpr);
      if (!mounted) return;
      if (err != null) {
        setState(() {
          _filterCheckOk = false;
          _filterCheckMsg = err;
        });
        _snack('过滤表达式有误：$err');
        return;
      }
    } else if (pat.isEmpty) {
      _snack('请填写 URL 匹配规则');
      return;
    }

    if (_type == 'redirect' && _redirectToCtrl.text.trim().isEmpty) {
      _snack('请填写重定向目标 URL（例如 https://new.example.com/*）');
      return;
    }
    if (_type == 'replaceResponse' && _lineOn) {
      final code = int.tryParse(_statusCtrl.text.trim());
      if (code == null || code < 100 || code > 599) {
        _snack('响应状态码需为 100~599 之间的整数');
        return;
      }
    }
    if (_type == 'replaceResponse' || _type == 'replaceRequest') {
      if (_bodyOn && _bodyType == 'file' && _bodyCtrl.text.trim().isEmpty) {
        _snack('请选择或填写本地响应文件路径');
        return;
      }
    }

    final id = widget.existing?.id ??
        'rw-${DateTime.now().millisecondsSinceEpoch}';
    final defaultTitle = _nameCtrl.text.trim().isNotEmpty
        ? _nameCtrl.text.trim()
        : (filterExpr.isNotEmpty ? filterExpr : pat);

    final kind = (_type == 'redirect' ||
            _type == 'replaceRequest' ||
            _type == 'modifyRequest')
        ? 'request'
        : (_type.isEmpty ? _legacyKind : 'response');

    final rule = RewriteRule(
      id: id,
      name: defaultTitle,
      enabled: widget.existing?.enabled ?? true,
      kind: kind,
      method: _useFilter ? '' : _method,
      urlPattern: _useFilter ? '' : pat,
      matchType: _useFilter ? '' : (_matchType == 'any' ? '' : _matchType),
      wildcardEnabled: _useFilter ? null : _wildcard,
      filter: filterExpr,
      folder: _folder,
      type: _type,
      // 保留旧字段兼容
      target: _type.isEmpty ? _legacyTarget : 'body',
      headerName: _type.isEmpty ? _legacyHeaderCtrl.text.trim() : '',
      value: _type.isEmpty ? _legacyValCtrl.text : '',
      op: _type.isEmpty ? _legacyOp : 'set',
      bodyMatch: _type.isEmpty ? _legacyBodyMatchCtrl.text : '',
      bodyReplace: _type.isEmpty ? _legacyBodyReplaceCtrl.text : '',
      // 新 5 大类型字段
      redirectTo: _type == 'redirect' ? _redirectToCtrl.text.trim() : '',
      redirectExclude:
          _type == 'redirect' ? _redirectExcludeCtrl.text.trim() : '',
      preserveHost: _type == 'redirect' ? _preserveHost : false,
      reqMethod: _type == 'replaceRequest' ? _reqMethod : '',
      reqPath: _type == 'replaceRequest' ? _reqPathCtrl.text.trim() : '',
      statusValue: _type == 'replaceResponse' ? _statusCtrl.text.trim() : '',
      headersValue: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? _headersCtrl.text
          : '',
      bodyType: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? _bodyType
          : '',
      bodyValue: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? (_bodyType == 'empty' ? '' : _bodyCtrl.text)
          : '',
      statusOn: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? _lineOn
          : null,
      headersOn: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? _headersOn
          : null,
      bodyOn: (_type == 'replaceRequest' || _type == 'replaceResponse')
          ? _bodyOn
          : null,
      mods: (_type == 'modifyRequest' || _type == 'modifyResponse')
          ? _mods
          : const [],
      extra: widget.existing?.extra ?? const {},
    );
    Navigator.pop(context, rule);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;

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
              widget.existing == null ? '新建重写规则' : '编辑重写规则',
              style:
                  const TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),

            // 规则名 + 文件夹
            Row(
              children: [
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: _nameCtrl,
                    decoration: const InputDecoration(
                      labelText: '规则名称',
                      hintText: '例：Mock 用户信息接口',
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

            // 5 大重写类型选择器
            const Text('重写类型',
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                ..._typeDefs.map((t) => ChoiceChip(
                      label: Text(t.$2, style: const TextStyle(fontSize: 12)),
                      selected: _type == t.$1,
                      onSelected: (_) => setState(() {
                        _type = t.$1;
                        if (_type == 'replaceRequest' &&
                            _bodyType == 'dynamic') {
                          _bodyType = 'text';
                        }
                        if (_type == 'modifyResponse') {
                          for (final m in _mods) {
                            if (m.kind.endsWith('Query')) {
                              m.kind = 'modifyBody';
                            }
                          }
                        }
                      }),
                    )),
                if (widget.existing != null && widget.existing!.type.isEmpty)
                  ChoiceChip(
                    label: const Text('旧单目标', style: TextStyle(fontSize: 12)),
                    selected: _type.isEmpty,
                    onSelected: (_) => setState(() => _type = ''),
                  ),
              ],
            ),
            const SizedBox(height: 12),

            // 匹配条件（标准匹配 vs 高级过滤表达式 Filter）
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
                  labelText: 'URL / 域名匹配表达式',
                  hintText: '*api.example.com/v1/*',
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
              if (_matchType != 'regex')
                SwitchListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: const Text('启用通配符（* 任意字符，? 单字符）',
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
                  hintText: '例：host == "api.example.com" && method == "POST"',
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

            const Divider(height: 22),

            // 动态内容表单
            if (_type == 'redirect')
              _buildRedirectSection()
            else if (_type == 'replaceRequest')
              _buildReplaceSection(isRequest: true)
            else if (_type == 'replaceResponse')
              _buildReplaceSection(isRequest: false)
            else if (_type == 'modifyRequest' || _type == 'modifyResponse')
              _buildModifySection(isRequest: _type == 'modifyRequest')
            else
              _buildLegacySection(),

            const SizedBox(height: 18),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onPressed: _save,
                child: const Text('保存规则',
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildRedirectSection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        TextField(
          controller: _redirectToCtrl,
          style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
          decoration: const InputDecoration(
            labelText: '重定向目标 URL（以 /* 结尾自动拼接子路径与参数）',
            hintText: 'https://staging.example.com/*',
            isDense: true,
            border: OutlineInputBorder(),
          ),
        ),
        const SizedBox(height: 10),
        TextField(
          controller: _redirectExcludeCtrl,
          style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
          decoration: const InputDecoration(
            labelText: '排除 URL（可选，支持 * 通配）',
            hintText: '*health*',
            isDense: true,
            border: OutlineInputBorder(),
          ),
        ),
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: const Text('保留原始 Host 请求头 (preserveHost)',
              style: TextStyle(fontSize: 12.5)),
          value: _preserveHost,
          onChanged: (v) => setState(() => _preserveHost = v),
        ),
      ],
    );
  }

  Widget _buildReplaceSection({required bool isRequest}) {
    final side = isRequest ? '请求' : '响应';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // 1. 请求行 / 响应状态码
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: Text('启用替换$side行',
              style:
                  const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700)),
          value: _lineOn,
          onChanged: (v) => setState(() => _lineOn = v),
        ),
        if (_lineOn) ...[
          if (isRequest)
            Row(
              children: [
                SizedBox(
                  width: 96,
                  child: DropdownButtonFormField<String>(
                    initialValue: _methods.contains(_reqMethod) ? _reqMethod : '',
                    isExpanded: true,
                    decoration: const InputDecoration(
                      labelText: '新方法',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                    items: _methods
                        .map((m) => DropdownMenuItem(
                            value: m, child: Text(m.isEmpty ? '保持' : m)))
                        .toList(),
                    onChanged: (v) => setState(() => _reqMethod = v ?? ''),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: TextField(
                    controller: _reqPathCtrl,
                    style:
                        const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                    decoration: const InputDecoration(
                      labelText: '新路径（可含查询串，留空保持）',
                      hintText: '/api/v2/test?debug=1',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                ),
              ],
            )
          else ...[
            TextField(
              controller: _statusCtrl,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                labelText: '响应状态码 (100~599)',
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 4,
              children: ['200', '204', '302', '400', '401', '403', '404', '500', '502']
                  .map((c) => ActionChip(
                        label: Text(c, style: const TextStyle(fontSize: 11.5)),
                        visualDensity: VisualDensity.compact,
                        onPressed: () => setState(() => _statusCtrl.text = c),
                      ))
                  .toList(),
            ),
          ],
          const SizedBox(height: 6),
        ],

        // 2. 头部整体替换
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: Text('启用替换$side头（留空即清空全部头）',
              style:
                  const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700)),
          value: _headersOn,
          onChanged: (v) => setState(() => _headersOn = v),
        ),
        if (_headersOn) ...[
          TextField(
            controller: _headersCtrl,
            minLines: 3,
            maxLines: 6,
            style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
            decoration: InputDecoration(
              labelText: '$side头（每行一条 Name: Value）',
              hintText: 'Content-Type: application/json\nX-Mock: 1',
              border: const OutlineInputBorder(),
            ),
          ),
          const SizedBox(height: 6),
        ],

        // 3. 正文整体替换（文本 / 空 / 本地文件 / 动态模板）
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: Text('启用替换$side体',
              style:
                  const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700)),
          value: _bodyOn,
          onChanged: (v) => setState(() => _bodyOn = v),
        ),
        if (_bodyOn) ...[
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              ChoiceChip(
                label: const Text('文本'),
                selected: _bodyType == 'text',
                onSelected: (_) => setState(() => _bodyType = 'text'),
              ),
              ChoiceChip(
                label: const Text('空正文'),
                selected: _bodyType == 'empty',
                onSelected: (_) => setState(() => _bodyType = 'empty'),
              ),
              ChoiceChip(
                label: const Text('本地文件'),
                selected: _bodyType == 'file',
                onSelected: (_) => setState(() => _bodyType = 'file'),
              ),
              if (!isRequest)
                ChoiceChip(
                  label: const Text('动态模板'),
                  selected: _bodyType == 'dynamic',
                  onSelected: (_) => setState(() => _bodyType = 'dynamic'),
                ),
            ],
          ),
          const SizedBox(height: 8),
          if (_bodyType == 'empty')
            Text(
              '命中后将把$side体替换为空内容（0 字节）。',
              style: TextStyle(
                fontSize: 12,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            )
          else if (_bodyType == 'file') ...[
            Row(
              children: [
                Expanded(
                  child: TextField(
                    controller: _bodyCtrl,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: const InputDecoration(
                      labelText: '本地文件路径（上传后自动填入）',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                FilledButton.tonalIcon(
                  onPressed: _uploading ? null : _pickAndUploadBodyFile,
                  icon: _uploading
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.upload_file_rounded, size: 17),
                  label: const Text('选文件'),
                ),
              ],
            ),
            const SizedBox(height: 4),
            Text(
              '协同模式下会自动将手机选中的文件上传至桌面端配置目录并关联绝对路径。',
              style: TextStyle(
                fontSize: 11.5,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ] else ...[
            if (_bodyType == 'dynamic')
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: Text(
                  '支持动态变量：{{req.method}}、{{req.path}}、{{req.query.key}}、{{req.header.Name}}、{{req.json.field}}、{{now}}、{{uuid}}',
                  style: TextStyle(
                    fontSize: 11.5,
                    color: Theme.of(context).colorScheme.primary,
                  ),
                ),
              ),
            TextField(
              controller: _bodyCtrl,
              minLines: 4,
              maxLines: 10,
              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
              decoration: InputDecoration(
                labelText: _bodyType == 'dynamic' ? '动态响应模板正文' : '$side体内容',
                hintText: _bodyType == 'dynamic'
                    ? '{"code":0,"id":"{{req.query.id}}","ts":"{{now}}"}'
                    : '{"code":0,"msg":"mock ok"}',
                border: const OutlineInputBorder(),
              ),
            ),
          ],
        ],
      ],
    );
  }

  Widget _buildModifySection({required bool isRequest}) {
    final kindOpts = isRequest ? _reqModKinds : _respModKinds;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Text(
              '修改操作列表（按顺序执行，${_mods.length} 项）',
              style:
                  const TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
            ),
            const Spacer(),
            TextButton.icon(
              onPressed: () => setState(() {
                _mods.add(RewriteModifyOp(kind: 'modifyBody'));
              }),
              icon: const Icon(Icons.add_rounded, size: 18),
              label: const Text('添加操作'),
            ),
          ],
        ),
        const SizedBox(height: 6),
        ...List.generate(_mods.length, (idx) {
          final op = _mods[idx];
          final validKind =
              kindOpts.any((k) => k.$1 == op.kind) ? op.kind : kindOpts.first.$1;
          final isRemove = op.kind == 'removeQuery' || op.kind == 'removeHeader';
          final isAddQuery = op.kind == 'addQuery';
          final showRegexFlags =
              op.kind == 'modifyQuery' || op.kind == 'modifyBody';

          return Card(
            margin: const EdgeInsets.only(bottom: 10),
            child: Padding(
              padding: const EdgeInsets.all(10),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Checkbox(
                        visualDensity: VisualDensity.compact,
                        value: op.enabled,
                        onChanged: (v) =>
                            setState(() => op.enabled = v ?? true),
                      ),
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          initialValue: validKind,
                          isExpanded: true,
                          decoration: const InputDecoration(
                            isDense: true,
                            border: OutlineInputBorder(),
                            contentPadding: EdgeInsets.symmetric(
                                horizontal: 10, vertical: 8),
                          ),
                          items: kindOpts
                              .map((k) => DropdownMenuItem(
                                  value: k.$1, child: Text(k.$2)))
                              .toList(),
                          onChanged: (v) {
                            if (v != null) setState(() => op.kind = v);
                          },
                        ),
                      ),
                      if (_mods.length > 1)
                        IconButton(
                          tooltip: '删除此操作',
                          icon: const Icon(Icons.delete_outline_rounded,
                              size: 19),
                          onPressed: () => setState(() => _mods.removeAt(idx)),
                        ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('mod_pat_${idx}_${op.kind}'),
                    initialValue: op.pattern,
                    onChanged: (v) => op.pattern = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: switch (op.kind) {
                        'addQuery' => '新增参数（key=value）',
                        'removeQuery' => '删除参数（key 或 key=value）',
                        'addHeader' => 'Header 名称',
                        'modifyHeader' => '原 Header（Name: OldValue）',
                        'removeHeader' => 'Header（Name 或 Name: Value）',
                        _ => '匹配内容（正则模式支持分组）',
                      },
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                  if (!isRemove && !isAddQuery) ...[
                    const SizedBox(height: 8),
                    TextFormField(
                      key: ValueKey('mod_rep_${idx}_${op.kind}'),
                      initialValue: op.replace,
                      onChanged: (v) => op.replace = v,
                      style: const TextStyle(
                          fontSize: 12, fontFamily: 'monospace'),
                      decoration: InputDecoration(
                        labelText: op.kind.endsWith('Header')
                            ? 'Header 新值'
                            : '替换为（正则支持 \$1 / \$0）',
                        isDense: true,
                        border: const OutlineInputBorder(),
                      ),
                    ),
                  ],
                  if (showRegexFlags) ...[
                    const SizedBox(height: 6),
                    Wrap(
                      spacing: 8,
                      children: [
                        FilterChip(
                          label: const Text('正则 .*',
                              style: TextStyle(fontSize: 11.5)),
                          visualDensity: VisualDensity.compact,
                          selected: op.regex,
                          onSelected: (v) => setState(() => op.regex = v),
                        ),
                        FilterChip(
                          label: const Text('区分大小写 Aa',
                              style: TextStyle(fontSize: 11.5)),
                          visualDensity: VisualDensity.compact,
                          selected: op.caseSensitive,
                          onSelected: (v) =>
                              setState(() => op.caseSensitive = v),
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          );
        }),
      ],
    );
  }

  Widget _buildLegacySection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          children: [
            ChoiceChip(
              label: const Text('修改响应'),
              selected: _legacyKind == 'response',
              onSelected: (_) => setState(() => _legacyKind = 'response'),
            ),
            ChoiceChip(
              label: const Text('修改请求'),
              selected: _legacyKind == 'request',
              onSelected: (_) => setState(() => _legacyKind = 'request'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          children: [
            ChoiceChip(
              label: const Text('正文 Body'),
              selected: _legacyTarget == 'body',
              onSelected: (_) => setState(() => _legacyTarget = 'body'),
            ),
            ChoiceChip(
              label: const Text('头部 Header'),
              selected: _legacyTarget == 'header',
              onSelected: (_) => setState(() => _legacyTarget = 'header'),
            ),
            if (_legacyKind == 'response')
              ChoiceChip(
                label: const Text('状态码 Status'),
                selected: _legacyTarget == 'status',
                onSelected: (_) => setState(() => _legacyTarget = 'status'),
              ),
            if (_legacyKind == 'request')
              ChoiceChip(
                label: const Text('重定向 URL'),
                selected: _legacyTarget == 'url',
                onSelected: (_) => setState(() => _legacyTarget = 'url'),
              ),
          ],
        ),
        const SizedBox(height: 10),
        if (_legacyTarget == 'header') ...[
          Row(
            children: [
              DropdownButton<String>(
                value: _legacyOp == 'remove' ? 'remove' : 'set',
                items: const [
                  DropdownMenuItem(value: 'set', child: Text('设置/覆盖')),
                  DropdownMenuItem(value: 'remove', child: Text('删除头')),
                ],
                onChanged: (v) => setState(() => _legacyOp = v ?? 'set'),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TextField(
                  controller: _legacyHeaderCtrl,
                  decoration: const InputDecoration(
                    labelText: 'Header 名称',
                    isDense: true,
                    border: OutlineInputBorder(),
                  ),
                ),
              ),
            ],
          ),
          if (_legacyOp != 'remove') ...[
            const SizedBox(height: 8),
            TextField(
              controller: _legacyValCtrl,
              decoration: const InputDecoration(
                labelText: 'Header 值',
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
          ],
        ] else if (_legacyTarget == 'body') ...[
          TextField(
            controller: _legacyBodyMatchCtrl,
            decoration: const InputDecoration(
              labelText: '查找文本（留空则整段覆盖正文）',
              isDense: true,
              border: OutlineInputBorder(),
            ),
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _legacyBodyReplaceCtrl,
            minLines: 2,
            maxLines: 5,
            decoration: const InputDecoration(
              labelText: '替换为',
              border: OutlineInputBorder(),
            ),
          ),
        ] else
          TextField(
            controller: _legacyValCtrl,
            decoration: InputDecoration(
              labelText: _legacyTarget == 'status' ? '目标状态码' : '目标 URL',
              isDense: true,
              border: const OutlineInputBorder(),
            ),
          ),
      ],
    );
  }
}
