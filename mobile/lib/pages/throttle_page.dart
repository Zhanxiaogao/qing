import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';

/// 网速限制 / 弱网与延迟模拟管理页（支持范围与桌面端完全一致）：
/// - 10 种内置预设 + 自定义带宽/延迟/丢包 + 延迟放行 (delay) + 最小耗时 (mindur)
/// - 延迟放行与最小耗时支持「按域名 (host)」或「按路径 (path + 通配符开关)」二选一
/// - 自定义模式支持上下行独立带宽区间 (min~max kbps)、独立延迟 (ms) 与请求丢包率 (0~100%)
/// - 延迟放行与最小耗时均支持随机延迟区间 (min~max ms)
class ThrottlePage extends StatefulWidget {
  final CaptureController ctrl;

  const ThrottlePage({super.key, required this.ctrl});

  @override
  State<ThrottlePage> createState() => _ThrottlePageState();
}

class _ThrottlePageState extends State<ThrottlePage> {
  ThrottleConfigData _cfg = ThrottleConfigData();
  List<ThrottlePresetItem> _presets = [];
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;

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
        _loading = false;
      });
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
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('限速配置尚未成功载入，已禁止写回以防覆盖旧规则')),
        );
      }
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveThrottle(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('保存限速配置失败：$err')),
      );
      return false;
    }
    return true;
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

  Future<void> _openEditor({ThrottleProfileItem? existing, int? index}) async {
    final saved = await showModalBottomSheet<ThrottleProfileItem>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _ThrottleEditorSheet(
        existing: existing,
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

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;

    return Scaffold(
      appBar: AppBar(
        title: const Text('网速限制 / 弱网模拟'),
        actions: [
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
              : _cfg.profiles.isEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(28),
                    child: Text(
                      '暂无限速规则。\n支持 10 种内置网络预设、自定义上下行带宽与丢包，以及按域名或路径的「延迟放行」与「最小耗时」模拟。',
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
                  itemCount: _cfg.profiles.length,
                  itemBuilder: (context, i) {
                    final p = _cfg.profiles[i];
                    final active = _cfg.index == i;
                    return Card(
                      margin: const EdgeInsets.only(bottom: 10),
                      child: ListTile(
                        leading: Icon(
                          active
                              ? Icons.radio_button_checked_rounded
                              : Icons.radio_button_unchecked_rounded,
                          color: active ? accent : theme.colorScheme.outline,
                        ),
                        title: Text(
                          p.name.isNotEmpty
                              ? p.name
                              : (p.match == 'path' ? p.path : p.host),
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                        subtitle: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              p.match == 'path'
                                  ? '路径：${p.path}'
                                  : (p.match == 'url'
                                      ? '域名：${p.host} · 路径：${p.path}'
                                      : '域名：${p.host}'),
                              style: const TextStyle(
                                  fontSize: 12, fontFamily: 'monospace'),
                            ),
                            Text(
                              _modeLabel(p),
                              style: TextStyle(
                                fontSize: 12,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                        trailing: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            IconButton(
                              tooltip: '编辑',
                              icon: const Icon(Icons.edit_outlined, size: 20),
                              onPressed: () =>
                                  _openEditor(existing: p, index: i),
                            ),
                            IconButton(
                              tooltip: '删除',
                              icon: const Icon(
                                Icons.delete_outline_rounded,
                                size: 20,
                                color: Color(0xFFDC2626),
                              ),
                              onPressed: () async {
                                final title = p.name.isNotEmpty
                                    ? p.name
                                    : (p.match == 'path' ? p.path : p.host);
                                final confirmed = await showDangerConfirmDialog(
                                  context,
                                  title: '删除限速规则',
                                  message: '确定删除限速规则「$title」吗？此操作无法撤销。',
                                );
                                if (!confirmed || !mounted) return;
                                final prevIndex = _cfg.index;
                                setState(() {
                                  _cfg.profiles.removeAt(i);
                                  if (_cfg.index >= _cfg.profiles.length) {
                                    _cfg.index = _cfg.profiles.length - 1;
                                  }
                                });
                                final ok = await _save();
                                if (!ok && mounted) {
                                  setState(() {
                                    _cfg.profiles.insert(i, p);
                                    _cfg.index = prevIndex;
                                  });
                                }
                              },
                            ),
                          ],
                        ),
                        onTap: () async {
                          final prevIndex = _cfg.index;
                          setState(() => _cfg.index = i);
                          final ok = await _save();
                          if (!ok && mounted) {
                            setState(() => _cfg.index = prevIndex);
                          }
                        },
                      ),
                    );
                  },
                ),
    );
  }
}

class _ThrottleEditorSheet extends StatefulWidget {
  final ThrottleProfileItem? existing;
  final List<ThrottlePresetItem> presets;

  const _ThrottleEditorSheet({this.existing, required this.presets});

  @override
  State<_ThrottleEditorSheet> createState() => _ThrottleEditorSheetState();
}

class _ThrottleEditorSheetState extends State<_ThrottleEditorSheet> {
  late String _mode;
  late String _match; // host | path
  late bool _wildcard;
  late final TextEditingController _nameCtrl;
  late final TextEditingController _hostCtrl;
  late final TextEditingController _pathCtrl;

  // delay 区间
  late final TextEditingController _reqDelayMinCtrl;
  late final TextEditingController _reqDelayMaxCtrl;
  late final TextEditingController _respDelayMinCtrl;
  late final TextEditingController _respDelayMaxCtrl;

  // mindur 区间
  late final TextEditingController _minDurMinCtrl;
  late final TextEditingController _minDurMaxCtrl;

  // custom 上下行独立参数 + 丢包率(%)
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
    _mode = e?.mode ?? 'delay';
    _match = (e?.match == 'path' && (_mode == 'delay' || _mode == 'mindur'))
        ? 'path'
        : 'host';
    _wildcard = e?.wildcard ?? true;
    _nameCtrl = TextEditingController(text: e?.name ?? '');
    _hostCtrl = TextEditingController(text: e?.host ?? '*');
    _pathCtrl = TextEditingController(text: e?.path ?? '/api/*');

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
    } else if (host.isEmpty) {
      _snack('请填写域名匹配（支持 * 通配符，* 表示全部）');
      return;
    }

    final reqMin = (int.tryParse(_reqDelayMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final reqMax = (int.tryParse(_reqDelayMaxCtrl.text.trim()) ?? reqMin).clamp(reqMin, 300000);
    final respMin = (int.tryParse(_respDelayMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final respMax = (int.tryParse(_respDelayMaxCtrl.text.trim()) ?? respMin).clamp(respMin, 300000);
    final minDurLo = (int.tryParse(_minDurMinCtrl.text.trim()) ?? 0).clamp(0, 300000);
    final minDurHi = (int.tryParse(_minDurMaxCtrl.text.trim()) ?? minDurLo).clamp(minDurLo, 300000);

    if (_mode == 'delay' && reqMax <= 0 && respMax <= 0) {
      _snack('延迟放行模式请至少填写一个大于 0 的毫秒数');
      return;
    }
    if (_mode == 'mindur' && minDurHi <= 0) {
      _snack('最小耗时模式请填写大于 0 的毫秒数');
      return;
    }

    final upMin = (double.tryParse(_upMinKbpsCtrl.text.trim()) ?? 0).clamp(0.0, 10000000.0);
    final upMax = (double.tryParse(_upMaxKbpsCtrl.text.trim()) ?? 500).clamp(upMin, 10000000.0);
    final upLat = (int.tryParse(_upLatencyCtrl.text.trim()) ?? 0).clamp(0, 60000);
    final downMin = (double.tryParse(_downMinKbpsCtrl.text.trim()) ?? 0).clamp(0.0, 10000000.0);
    final downMax = (double.tryParse(_downMaxKbpsCtrl.text.trim()) ?? 500).clamp(downMin, 10000000.0);
    final downLat = (int.tryParse(_downLatencyCtrl.text.trim()) ?? 0).clamp(0, 60000);
    final lossPct = (double.tryParse(_lossPctCtrl.text.trim()) ?? 0).clamp(0.0, 100.0);

    final targetLabel = effectiveMatch == 'path' ? path : host;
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
        path: effectiveMatch == 'path' ? path : '',
        wildcard: effectiveMatch == 'path' ? _wildcard : null,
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
            Text(
              widget.existing == null ? '新建网速限制规则' : '编辑网速限制规则',
              style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _nameCtrl,
              decoration: const InputDecoration(
                labelText: '规则名称',
                hintText: '例：弱网测试 / 支付接口最小耗时 2 秒',
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 10),
            DropdownButtonFormField<String>(
              initialValue: validMode,
              isExpanded: true,
              decoration: const InputDecoration(
                labelText: '限速模式',
                isDense: true,
                border: OutlineInputBorder(),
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
                spacing: 8,
                children: [
                  ChoiceChip(
                    label: const Text('按域名匹配'),
                    selected: _match == 'host',
                    onSelected: (_) => setState(() => _match = 'host'),
                  ),
                  ChoiceChip(
                    label: const Text('按路径匹配（任意主机）'),
                    selected: _match == 'path',
                    onSelected: (_) => setState(() => _match = 'path'),
                  ),
                ],
              ),
              const SizedBox(height: 8),
            ],
            if (_supportsPathMatch && _match == 'path') ...[
              TextField(
                controller: _pathCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  labelText: '路径匹配（不含查询串）',
                  hintText: '/api/v1/*',
                  isDense: true,
                  border: OutlineInputBorder(),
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
            ] else
              TextField(
                controller: _hostCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  labelText: '域名匹配（支持 * ? 通配符，* 表示全部）',
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                        border: OutlineInputBorder(),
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
                  border: OutlineInputBorder(),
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
                child: const Text('保存限速规则',
                    style: TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
