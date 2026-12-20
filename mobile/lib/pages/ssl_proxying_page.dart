import 'package:flutter/material.dart';
import '../core/kernel_api_ext.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// SSL 代理策略与 Pinning 自动绕过管理页（`/api/sslproxying` & `/api/sslproxying/autobypass`）。
class SslProxyingPage extends StatefulWidget {
  final CaptureController ctrl;

  const SslProxyingPage({super.key, required this.ctrl});

  @override
  State<SslProxyingPage> createState() => _SslProxyingPageState();
}

class _SslProxyingPageState extends State<SslProxyingPage> {
  SSLProxyingConfigData _cfg = SSLProxyingConfigData();
  List<SSLAutoBypassEntry> _bypasses = const [];
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;

  @override
  void initState() {
    super.initState();
    _load();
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
    final cfg = await widget.ctrl.api.fetchSSLProxyingOrNull();
    final bypasses = await widget.ctrl.api.fetchSSLAutoBypass();
    if (!mounted) return;
    if (cfg == null) {
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = AppLocalizations.of(context)!.sslProxyingLoadErrLock;
      });
      return;
    }
    setState(() {
      _cfg = cfg;
      _bypasses = bypasses;
      _loaded = true;
      _loading = false;
    });
  }

  Future<bool> _saveCfg() async {
    if (!_loaded) return false;
    final err = await widget.ctrl.api.saveSSLProxying(_cfg);
    if (!mounted) return err == null;
    if (err != null) {
      _snack(AppLocalizations.of(context)!.sslProxyingSaveErr(err));
      return false;
    }
    return true;
  }

  Future<void> _openProfileEditor([SSLProxyingProfile? existing]) async {
    final nameCtrl = TextEditingController(text: existing?.name ?? '');
    final rulesCtrl = TextEditingController(
      text: (existing?.rules ?? const []).join('\n'),
    );
    var mode = existing?.mode ?? 'exclude';
    var silent = existing?.silent ?? false;

    final saved = await showModalBottomSheet<SSLProxyingProfile>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) {
          final accent = Theme.of(ctx).colorScheme.primary;
          return Padding(
            padding: EdgeInsets.fromLTRB(
              16,
              0,
              16,
              MediaQuery.of(ctx).viewInsets.bottom + 18,
            ),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  QingSheetHeader(
                    title: existing == null ? AppLocalizations.of(ctx)!.sslProxyingNewPolicy : AppLocalizations.of(ctx)!.sslProxyingEditPolicy,
                    subtitle: AppLocalizations.of(ctx)!.sslProxyingPolicySub,
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: nameCtrl,
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(ctx)!.sslProxyingPolicyName,
                      isDense: true,
                    ),
                  ),
                  const SizedBox(height: 10),
                  QingSegmentedTabs<String>(
                    items: [
                      ('exclude', AppLocalizations.of(ctx)!.sslProxyingModeExclude),
                      ('include', AppLocalizations.of(ctx)!.sslProxyingModeInclude),
                    ],
                    selected: mode,
                    onChanged: (v) => setSheetState(() => mode = v),
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: rulesCtrl,
                    minLines: 4,
                    maxLines: 10,
                    style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(ctx)!.sslProxyingDomainRules,
                      hintText: '*.apple.com\n*.bank.example.com',
                      alignLabelWithHint: true,
                    ),
                  ),
                  const SizedBox(height: 6),
                  SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    title: Text(AppLocalizations.of(ctx)!.sslProxyingSilentBypass),
                    value: silent,
                    onChanged: (v) => setSheetState(() => silent = v),
                  ),
                  const SizedBox(height: 12),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: accent,
                        foregroundColor: inkOnAccent(accent),
                      ),
                      onPressed: () {
                        final name = nameCtrl.text.trim();
                        final rules = rulesCtrl.text
                            .split(RegExp(r'[\r\n,]+'))
                            .map((e) => e.trim())
                            .where((e) => e.isNotEmpty)
                            .toList();
                        if (name.isEmpty) {
                          ScaffoldMessenger.of(ctx).showSnackBar(
                            SnackBar(content: Text(AppLocalizations.of(ctx)!.sslProxyingErrNeedName)),
                          );
                          return;
                        }
                        if (rules.isEmpty) {
                          ScaffoldMessenger.of(ctx).showSnackBar(
                            SnackBar(content: Text(AppLocalizations.of(ctx)!.sslProxyingErrNeedRule)),
                          );
                          return;
                        }
                        Navigator.pop(
                          ctx,
                          SSLProxyingProfile(
                            id: existing?.id ??
                                'ssl-${DateTime.now().millisecondsSinceEpoch}',
                            name: name,
                            rules: rules,
                            mode: mode,
                            silent: silent,
                          ),
                        );
                      },
                      child: Text(AppLocalizations.of(ctx)!.sslProxyingSavePolicyBtn),
                    ),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
    nameCtrl.dispose();
    rulesCtrl.dispose();
    if (saved == null || !mounted) return;
    setState(() {
      if (existing != null) {
        final idx = _cfg.profiles.indexOf(existing);
        if (idx >= 0) _cfg.profiles[idx] = saved;
      } else {
        _cfg.profiles.add(saved);
        _cfg.index = _cfg.profiles.length - 1;
      }
    });
    if (await _saveCfg()) _snack(LocaleController.currentL10n.sslProxyingSavedPolicyNamed(saved.name));
  }

  Future<void> _deleteProfile(SSLProxyingProfile p) async {
    final ok = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.sslProxyingDeleteTitle,
      message: AppLocalizations.of(context)!.sslProxyingDeleteMsg(p.name),
    );
    if (!ok || !mounted) return;
    final idx = _cfg.profiles.indexOf(p);
    if (idx < 0) return;
    final prevIdx = _cfg.index;
    final removed = _cfg.profiles[idx];
    setState(() {
      _cfg.profiles.removeAt(idx);
      if (_cfg.profiles.isEmpty) {
        _cfg.index = 0;
      } else if (idx < prevIdx) {
        _cfg.index = prevIdx - 1;
      } else if (idx == prevIdx) {
        _cfg.index = 0;
      }
    });
    if (!await _saveCfg() && mounted) {
      setState(() {
        _cfg.profiles.insert(idx, removed);
        _cfg.index = prevIdx;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(AppLocalizations.of(context)!.sslProxyingTitle),
          actions: [
            if (_loaded)
              Switch(
                value: _cfg.isEnabled,
                onChanged: (v) async {
                  final prev = _cfg.isEnabled;
                  setState(() => _cfg.isEnabled = v);
                  if (!await _saveCfg() && mounted) {
                    setState(() => _cfg.isEnabled = prev);
                  }
                },
              ),
            IconButton(
              tooltip: AppLocalizations.of(context)!.commonRefresh,
              icon: const Icon(Icons.refresh_rounded),
              onPressed: _load,
            ),
          ],
          bottom: TabBar(
            tabs: [
              Tab(text: AppLocalizations.of(context)!.sslProxyingTabPolicy),
              Tab(text: AppLocalizations.of(context)!.sslProxyingTabBypassCount(_bypasses.length)),
            ],
          ),
        ),
        floatingActionButton: _loaded
            ? FloatingActionButton.extended(
                heroTag: 'qing_ssl_fab',
                backgroundColor: accent,
                foregroundColor: inkOnAccent(accent),
                onPressed: () => _openProfileEditor(),
                icon: const Icon(Icons.add_rounded),
                label: Text(AppLocalizations.of(context)!.sslProxyingNewPolicyBtn, style: const TextStyle(fontWeight: FontWeight.w700)),
              )
            : null,
        body: _loading
            ? const Center(child: CircularProgressIndicator())
            : !_loaded
                ? QingEmptyState(
                    icon: Icons.error_outline_rounded,
                    title: AppLocalizations.of(context)!.sslProxyingLoadFail,
                    subtitle: _loadError ?? '',
                    actions: [
                      FilledButton.tonalIcon(
                        onPressed: _load,
                        icon: const Icon(Icons.refresh_rounded, size: 18),
                        label: Text(AppLocalizations.of(context)!.commonRetry),
                      ),
                    ],
                  )
                : TabBarView(
                    children: [
                      _buildProfilesTab(context),
                      _buildAutoBypassTab(context),
                    ],
                  ),
      ),
    );
  }

  Widget _buildProfilesTab(BuildContext context) {
    final theme = Theme.of(context);
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 92),
      children: [
        Card(
          child: Column(
            children: [
              SwitchListTile(
                dense: true,
                title: Text(AppLocalizations.of(context)!.sslProxyingAutoReject),
                subtitle: Text(AppLocalizations.of(context)!.sslProxyingAutoRejectSub),
                value: _cfg.autoBypassOnFail,
                onChanged: (v) async {
                  setState(() => _cfg.autoBypassOnFail = v);
                  await _saveCfg();
                },
              ),
              const Divider(height: 1),
              SwitchListTile(
                dense: true,
                title: Text(AppLocalizations.of(context)!.sslProxyingSilentDrop),
                subtitle: Text(AppLocalizations.of(context)!.sslProxyingSilentDropSub),
                value: _cfg.autoBypassSilentPin,
                onChanged: _cfg.autoBypassOnFail
                    ? (v) async {
                        setState(() => _cfg.autoBypassSilentPin = v);
                        await _saveCfg();
                      }
                    : null,
              ),
              const Divider(height: 1),
              SwitchListTile(
                dense: true,
                title: Text(AppLocalizations.of(context)!.sslProxyingPromoteWild),
                subtitle: Text(AppLocalizations.of(context)!.sslProxyingPromoteWildSub),
                value: _cfg.autoBypassPromoteParent,
                onChanged: _cfg.autoBypassOnFail
                    ? (v) async {
                        setState(() => _cfg.autoBypassPromoteParent = v);
                        await _saveCfg();
                      }
                    : null,
              ),
            ],
          ),
        ),
        const SizedBox(height: 12),
        QingSectionHeader(title: AppLocalizations.of(context)!.sslProxyingSecProfiles(_cfg.profiles.length)),
        const SizedBox(height: 6),
        for (var i = 0; i < _cfg.profiles.length; i++) ...[
          Builder(builder: (_) {
            final p = _cfg.profiles[i];
            final active = i == _cfg.index;
            return Card(
              margin: const EdgeInsets.only(bottom: 8),
              child: ListTile(
                leading: Icon(
                  active
                      ? Icons.radio_button_checked_rounded
                      : Icons.radio_button_off_rounded,
                  color: active
                      ? theme.colorScheme.primary
                      : theme.colorScheme.outline,
                ),
                title: Row(
                  children: [
                    Expanded(
                      child: Text(
                        p.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontWeight: FontWeight.w600),
                      ),
                    ),
                    const SizedBox(width: 6),
                    QingBadgeTag(
                      text: p.mode == 'include' ? AppLocalizations.of(context)!.sslProxyingBadgeInclude : AppLocalizations.of(context)!.sslProxyingBadgeExclude,
                      color: p.mode == 'include'
                          ? const Color(0xFF16A34A)
                          : const Color(0xFFD97706),
                    ),
                  ],
                ),
                subtitle: Text(
                  p.internal ? AppLocalizations.of(context)!.sslProxyingInternalReadonly : AppLocalizations.of(context)!.sslProxyingRulesPreview(p.rules.length, p.rules.take(3).join(', ')),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontSize: 11.8),
                ),
                onTap: () async {
                  setState(() => _cfg.index = i);
                  await _saveCfg();
                },
                trailing: p.internal
                    ? null
                    : PopupMenuButton<String>(
                        onSelected: (act) {
                          if (act == 'edit') _openProfileEditor(p);
                          if (act == 'del') _deleteProfile(p);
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
            );
          }),
        ],
      ],
    );
  }

  Widget _buildAutoBypassTab(BuildContext context) {
    if (_bypasses.isEmpty) {
      return QingEmptyState(
        icon: Icons.verified_user_outlined,
        title: AppLocalizations.of(context)!.sslProxyingBypassEmptyTitle,
        subtitle: AppLocalizations.of(context)!.sslProxyingBypassEmptySub,
      );
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 92),
      children: [
        Align(
          alignment: Alignment.centerRight,
          child: TextButton.icon(
            onPressed: () async {
              final ok = await showDangerConfirmDialog(
                context,
                title: AppLocalizations.of(context)!.sslProxyingClearBypassTitle,
                message: AppLocalizations.of(context)!.sslProxyingClearBypassMsg(_bypasses.length),
                confirmLabel: AppLocalizations.of(context)!.historyStorageClearAllBtn,
              );
              if (!ok || !mounted) return;
              final cleared = await widget.ctrl.api.clearSSLAutoBypass();
              if (!mounted) return;
              if (cleared) {
                _snack(LocaleController.currentL10n.sslProxyingBypassCleared);
                await _load();
              } else {
                _snack(LocaleController.currentL10n.sslProxyingBypassClearFail);
              }
            },
            icon: const Icon(Icons.delete_sweep_outlined, size: 17),
            label: Text(AppLocalizations.of(context)!.sslProxyingClearAllBypassBtn),
          ),
        ),
        for (final e in _bypasses)
          Card(
            margin: const EdgeInsets.only(bottom: 8),
            child: ListTile(
              title: Text(
                e.host,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 13.5,
                  fontWeight: FontWeight.w600,
                  fontFamily: 'monospace',
                ),
              ),
              subtitle: Text(
                AppLocalizations.of(context)!.sslProxyingBypassMeta(e.reason.isNotEmpty ? e.reason : e.triggerKind, e.hitCount, e.bypassCount),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 11.5),
              ),
              trailing: PopupMenuButton<String>(
                onSelected: (act) async {
                  if (act == 'promote') {
                    final err = await widget.ctrl.api.promoteSSLAutoBypass(
                      e.host,
                      deviceId: e.deviceId,
                    );
                    if (mounted) {
                      _snack(err ?? LocaleController.currentL10n.sslProxyingPromotedOk);
                      await _load();
                    }
                  } else if (act == 'remove') {
                    await widget.ctrl.api.removeSSLAutoBypass(
                      e.host,
                      deviceId: e.deviceId,
                    );
                    if (mounted) await _load();
                  }
                },
                itemBuilder: (_) => [
                  PopupMenuItem(value: 'promote', child: Text(AppLocalizations.of(context)!.sslProxyingMenuPromote)),
                  PopupMenuItem(value: 'remove', child: Text(AppLocalizations.of(context)!.sslProxyingMenuRemoveBypass)),
                ],
              ),
            ),
          ),
      ],
    );
  }
}
