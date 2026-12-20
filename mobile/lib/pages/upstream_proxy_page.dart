import 'package:flutter/material.dart';
import '../core/kernel_api_ext.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';

/// 上游代理预设与分流管理页（对齐桌面端 `/api/upstream/*` & `/api/proxy/config`）。
class UpstreamProxyPage extends StatefulWidget {
  final CaptureController ctrl;

  const UpstreamProxyPage({super.key, required this.ctrl});

  @override
  State<UpstreamProxyPage> createState() => _UpstreamProxyPageState();
}

class _UpstreamProxyPageState extends State<UpstreamProxyPage> {
  UpstreamStatusData _status = const UpstreamStatusData();
  bool _loading = true;
  bool _testing = false;
  String? _testResult;
  bool _testOk = false;

  late final TextEditingController _urlCtrl;
  late final TextEditingController _rulesCtrl;
  bool _enabled = false;
  bool _fallbackDirect = false;
  bool _bypassLocal = true;
  String _mode = 'allow'; // allow | bypass
  String _activeId = '';
  List<UpstreamProxyPreset> _presets = [];

  @override
  void initState() {
    super.initState();
    _urlCtrl = TextEditingController();
    _rulesCtrl = TextEditingController();
    _load();
  }

  @override
  void dispose() {
    _urlCtrl.dispose();
    _rulesCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    final st = await widget.ctrl.api.fetchUpstreamStatus();
    if (!mounted) return;
    setState(() {
      if (st != null) {
        _status = st;
        _enabled = st.enabled;
        _urlCtrl.text = st.url;
        _mode = UpstreamProxyPreset.normalizeMode(st.mode);
        _rulesCtrl.text = st.rules;
        _fallbackDirect = st.fallbackDirect;
        _bypassLocal = st.bypassLocal;
        _activeId = st.activeId;
        _presets = List<UpstreamProxyPreset>.from(st.presets);
      }
      _loading = false;
    });
  }

  Future<void> _save() async {
    final url = _urlCtrl.text.trim();
    final ok = await widget.ctrl.api.saveProxyConfig({
      'upstreamProxy': url,
      'upstreamProxyEnabled': _enabled,
      'upstreamProxyMode': _mode,
      'upstreamProxyRules': _rulesCtrl.text.trim(),
      'upstreamFallbackDirect': _fallbackDirect,
      'upstreamBypassLocal': _bypassLocal,
      'upstreamProxyActiveId': _activeId,
      'upstreamProxyPresets': _presets.map((e) => e.toJson()).toList(),
    });
    await widget.ctrl.updatePrefs({'upstreamProxy': _enabled ? url : ''});
    if (!mounted) return;
    _snack(ok ? AppLocalizations.of(context)!.upstreamSaved : AppLocalizations.of(context)!.historyStorageSaveNeedCore);
    if (ok) await _load();
  }

  Future<void> _testNow() async {
    final u = _urlCtrl.text.trim();
    if (u.isEmpty) {
      _snack(AppLocalizations.of(context)!.upstreamNeedAddr);
      return;
    }
    setState(() {
      _testing = true;
      _testResult = null;
    });
    final res = await widget.ctrl.api.testUpstreamProxy(u);
    if (!mounted) return;
    final ok = res['ok'] == true;
    final latency = res['latencyMs'];
    setState(() {
      _testing = false;
      _testOk = ok;
      _testResult = ok
          ? AppLocalizations.of(context)!.upstreamTestOk(latency != null ? AppLocalizations.of(context)!.upstreamLatencySuffix(latency) : '')
          : AppLocalizations.of(context)!.upstreamTestFail('${res['error'] ?? AppLocalizations.of(context)!.upstreamUnreachable}');
    });
  }

  Future<void> _openPresetEditor([UpstreamProxyPreset? existing]) async {
    final nameCtrl = TextEditingController(text: existing?.name ?? '');
    final uCtrl = TextEditingController(text: existing?.url ?? _urlCtrl.text.trim());
    var mode = UpstreamProxyPreset.normalizeMode(existing?.mode ?? 'allow');
    final rCtrl = TextEditingController(text: existing?.rules ?? '');

    final saved = await showDialog<UpstreamProxyPreset>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: Text(existing == null ? AppLocalizations.of(ctx)!.upstreamNewPreset : AppLocalizations.of(ctx)!.upstreamEditPreset),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextField(
                  controller: nameCtrl,
                  decoration: InputDecoration(labelText: AppLocalizations.of(ctx)!.upstreamPresetName, isDense: true),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: uCtrl,
                  style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                  decoration: InputDecoration(
                    labelText: AppLocalizations.of(ctx)!.upstreamProxyAddr,
                    hintText: 'http://192.168.1.5:7890',
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 10),
                QingSegmentedTabs<String>(
                  items: [('allow', AppLocalizations.of(ctx)!.upstreamModeAllow), ('bypass', AppLocalizations.of(ctx)!.upstreamModeBypass)],
                  selected: mode,
                  onChanged: (v) => setDlgState(() => mode = v),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: rCtrl,
                  minLines: 2,
                  maxLines: 5,
                  style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                  decoration: InputDecoration(
                    labelText: AppLocalizations.of(ctx)!.upstreamRulesHintEmptyAll,
                    hintText: '*.google.com\n*.github.com',
                  ),
                ),
              ],
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text(AppLocalizations.of(ctx)!.commonCancel)),
            FilledButton(
              onPressed: () {
                if (nameCtrl.text.trim().isEmpty || uCtrl.text.trim().isEmpty) return;
                Navigator.pop(
                  ctx,
                  UpstreamProxyPreset(
                    id: existing?.id ?? 'up-${DateTime.now().millisecondsSinceEpoch}',
                    name: nameCtrl.text.trim(),
                    url: uCtrl.text.trim(),
                    mode: mode,
                    rules: rCtrl.text.trim(),
                  ),
                );
              },
              child: Text(AppLocalizations.of(ctx)!.commonSave),
            ),
          ],
        ),
      ),
    );
    nameCtrl.dispose();
    uCtrl.dispose();
    rCtrl.dispose();
    if (saved == null || !mounted) return;
    setState(() {
      if (existing != null) {
        final idx = _presets.indexOf(existing);
        if (idx >= 0) _presets[idx] = saved;
      } else {
        _presets.add(saved);
      }
      _activeId = saved.id;
      _urlCtrl.text = saved.url;
      _mode = saved.mode;
      _rulesCtrl.text = saved.rules;
      _enabled = true;
    });
    await _save();
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context)!.upstreamTitle),
        actions: [
          Switch(
            value: _enabled,
            onChanged: (v) async {
              setState(() => _enabled = v);
              await _save();
            },
          ),
          IconButton(
            tooltip: AppLocalizations.of(context)!.upstreamSaveConfigTip,
            icon: const Icon(Icons.check_rounded),
            onPressed: _save,
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 28),
              children: [
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Expanded(
                              child: Text(
                                switch (_status.state) {
                                  'ok' => AppLocalizations.of(context)!.upstreamStateOk,
                                  'degraded' => AppLocalizations.of(context)!.upstreamStateDegraded,
                                  'failed' => AppLocalizations.of(context)!.upstreamStateFailed,
                                  _ => AppLocalizations.of(context)!.upstreamStateDirect,
                                },
                                style: TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w700,
                                  color: switch (_status.state) {
                                    'degraded' => const Color(0xFFD97706),
                                    'failed' => const Color(0xFFDC2626),
                                    _ => null,
                                  },
                                ),
                              ),
                            ),
                            if (_status.state == 'degraded' ||
                                _status.state == 'failed')
                              TextButton(
                                onPressed: () async {
                                  await widget.ctrl.api.retryUpstreamProxy();
                                  if (mounted) await _load();
                                },
                                child: Text(AppLocalizations.of(context)!.upstreamRetryConnect),
                              ),
                          ],
                        ),
                        const SizedBox(height: 10),
                        TextField(
                          controller: _urlCtrl,
                          style: const TextStyle(fontSize: 13, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            labelText: AppLocalizations.of(context)!.upstreamProxyAddrProto,
                            hintText: 'http://192.168.1.5:7890',
                            isDense: true,
                          ),
                        ),
                        const SizedBox(height: 10),
                        QingSegmentedTabs<String>(
                          items: [
                            ('allow', AppLocalizations.of(context)!.upstreamModeAllow),
                            ('bypass', AppLocalizations.of(context)!.upstreamModeBypass),
                          ],
                          selected: _mode,
                          onChanged: (v) => setState(() => _mode = v),
                        ),
                        const SizedBox(height: 10),
                        TextField(
                          controller: _rulesCtrl,
                          minLines: 2,
                          maxLines: 6,
                          style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            labelText: _mode == 'allow'
                                ? AppLocalizations.of(context)!.upstreamRulesAllowLabel
                                : AppLocalizations.of(context)!.upstreamRulesBypassLabel,
                            hintText: '*.google.com\n*.github.com',
                          ),
                        ),
                        const SizedBox(height: 6),
                        SwitchListTile(
                          contentPadding: EdgeInsets.zero,
                          dense: true,
                          title: Text(AppLocalizations.of(context)!.upstreamBypassLan),
                          value: _bypassLocal,
                          onChanged: (v) => setState(() => _bypassLocal = v),
                        ),
                        SwitchListTile(
                          contentPadding: EdgeInsets.zero,
                          dense: true,
                          title: Text(AppLocalizations.of(context)!.upstreamFallbackDirect),
                          value: _fallbackDirect,
                          onChanged: (v) => setState(() => _fallbackDirect = v),
                        ),
                        if (_testResult != null) ...[
                          const SizedBox(height: 6),
                          Container(
                            width: double.infinity,
                            padding: const EdgeInsets.all(9),
                            decoration: BoxDecoration(
                              color: (_testOk
                                      ? const Color(0xFF16A34A)
                                      : const Color(0xFFDC2626))
                                  .withValues(alpha: 0.12),
                              borderRadius: BorderRadius.circular(8),
                            ),
                            child: Text(
                              _testResult!,
                              style: TextStyle(
                                fontSize: 12,
                                color: _testOk
                                    ? const Color(0xFF16A34A)
                                    : const Color(0xFFDC2626),
                              ),
                            ),
                          ),
                        ],
                        const SizedBox(height: 10),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            OutlinedButton.icon(
                              onPressed: _testing ? null : _testNow,
                              icon: _testing
                                  ? const SizedBox(
                                      width: 14,
                                      height: 14,
                                      child: CircularProgressIndicator(strokeWidth: 2),
                                    )
                                  : const Icon(Icons.network_check_rounded, size: 17),
                              label: Text(AppLocalizations.of(context)!.upstreamTestBtn),
                            ),
                            FilledButton.icon(
                              style: FilledButton.styleFrom(
                                backgroundColor: accent,
                                foregroundColor: inkOnAccent(accent),
                              ),
                              onPressed: _save,
                              icon: const Icon(Icons.save_rounded, size: 17),
                              label: Text(AppLocalizations.of(context)!.highlightSaveApplyBtn),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 14),
                QingSectionHeader(
                  title: AppLocalizations.of(context)!.upstreamPresetsSec(_presets.length),
                  trailing: TextButton.icon(
                    onPressed: () => _openPresetEditor(),
                    icon: const Icon(Icons.add_rounded, size: 17),
                    label: Text(AppLocalizations.of(context)!.upstreamAddPreset),
                  ),
                ),
                const SizedBox(height: 6),
                if (_presets.isEmpty)
                  QingEmptyState(
                    icon: Icons.bookmarks_outlined,
                    title: AppLocalizations.of(context)!.upstreamEmptyTitle,
                    subtitle: AppLocalizations.of(context)!.upstreamEmptySub,
                    padding: EdgeInsets.symmetric(vertical: 24, horizontal: 16),
                  )
                else
                  for (final p in _presets)
                    Card(
                      margin: const EdgeInsets.only(bottom: 8),
                      child: ListTile(
                        leading: Icon(
                          p.id == _activeId
                              ? Icons.radio_button_checked_rounded
                              : Icons.radio_button_off_rounded,
                          color: p.id == _activeId ? accent : null,
                        ),
                        title: Text(
                          p.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontWeight: FontWeight.w600),
                        ),
                        subtitle: Text(
                          '${p.url} · ${p.mode == "rules" ? AppLocalizations.of(context)!.upstreamTagRules : AppLocalizations.of(context)!.upstreamTagGlobal}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 11.8, fontFamily: 'monospace'),
                        ),
                        onTap: () async {
                          setState(() {
                            _activeId = p.id;
                            _urlCtrl.text = p.url;
                            _mode = p.mode;
                            _rulesCtrl.text = p.rules;
                            _enabled = true;
                          });
                          await _save();
                        },
                        trailing: PopupMenuButton<String>(
                          onSelected: (act) async {
                            if (act == 'edit') {
                              await _openPresetEditor(p);
                            } else if (act == 'del') {
                              final ok = await showDangerConfirmDialog(
                                context,
                                title: AppLocalizations.of(context)!.upstreamDeleteTitle,
                                message: AppLocalizations.of(context)!.upstreamDeleteMsg(p.name),
                              );
                              if (ok && mounted) {
                                setState(() {
                                  _presets.remove(p);
                                  if (_activeId == p.id) _activeId = '';
                                });
                                await _save();
                              }
                            }
                          },
                          itemBuilder: (_) => [
                            PopupMenuItem(value: 'edit', child: Text(AppLocalizations.of(context)!.commonEdit)),
                            PopupMenuItem(
                              value: 'del',
                              child: Text(AppLocalizations.of(context)!.commonDelete, style: const TextStyle(color: Color(0xFFDC2626))),
                            ),
                          ],
                        ),
                      ),
                    ),
              ],
            ),
    );
  }
}
