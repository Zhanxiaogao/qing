import 'dart:async';
import 'package:flutter/material.dart';
import '../../core/kernel_api.dart';
import '../../core/kernel_api_ext.dart';
import '../../state/capture_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/glass_nav_bar.dart';
import '../../widgets/history_storage_sheets.dart';
import '../../widgets/qing_ui_kit.dart';
import '../history_page.dart';
import 'settings_widgets.dart';
import '../../l10n/generated/app_localizations.dart';

/// 二级设置页：抓包与协议解析偏好。
/// 按语义拆分为：基础抓包与阅读 / 协议与 TLS 传输 / 缓存与会话粘性 / 内存与会话保留。
class CaptureSettingsPage extends StatefulWidget {
  final CaptureController ctrl;

  const CaptureSettingsPage({
    super.key,
    required this.ctrl,
  });

  @override
  State<CaptureSettingsPage> createState() => _CaptureSettingsPageState();
}

class _CaptureSettingsPageState extends State<CaptureSettingsPage> {
  bool _engineLoading = false;
  bool _engineReady = false;
  bool _autoDecrypt = true;
  int _maxFlows = 50000;
  bool _stripAltSvc = false;
  bool _allowLegacyTls = false;
  bool _h2Enabled = true;
  bool _antiCache = false;
  bool _sslInsecure = true;
  bool _incognito = false;
  int _retentionDays = 3;
  String _storagePath = '';
  String _effectiveStoragePath = '';
  StorageStatsData? _storageStats;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _loadEngineConfig();
    }
  }

  @override
  void dispose() {
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    super.dispose();
  }

  void _onStatusChanged() {
    final nowCore = widget.ctrl.status.coreRunning;
    if (nowCore && !_lastCoreRunning) {
      _loadEngineConfig();
    }
    _lastCoreRunning = nowCore;
  }

  Future<void> _loadEngineConfig() async {
    if (_engineLoading) return;
    setState(() => _engineLoading = true);
    try {
      final results = await Future.wait<dynamic>([
        widget.ctrl.api.fetchProxyConfig(),
        widget.ctrl.api.fetchAutoDecrypt(),
        widget.ctrl.api.fetchStorageStats(),
        widget.ctrl.api.fetchHistoryOverview(),
      ]);
      if (!mounted) return;
      final cfg = results[0] as ProxyEngineConfig?;
      final ad = results[1] as bool?;
      final storage = results[2] as StorageStatsData?;
      final hist = results[3] as HistoryOverviewData?;
      setState(() {
        _engineLoading = false;
        _storageStats = storage;
        if (hist != null) {
          _retentionDays = hist.retentionDays;
        }
        if (cfg != null) {
          _engineReady = true;
          _autoDecrypt = ad ?? cfg.autoDecrypt;
          _maxFlows = cfg.maxFlows;
          _stripAltSvc = cfg.stripAltSvc;
          _allowLegacyTls = cfg.allowLegacyTls;
          _h2Enabled = cfg.h2Enabled;
          _antiCache = cfg.antiCache;
          _sslInsecure = cfg.sslInsecure;
          _incognito = cfg.incognito;
          _storagePath = cfg.storagePath;
          _effectiveStoragePath = cfg.effectiveStoragePath;
        }
      });
    } catch (_) {
      if (mounted) setState(() => _engineLoading = false);
    }
  }

  Future<void> _setAutoDecrypt(bool v) async {
    final messenger = ScaffoldMessenger.of(context);
    final prev = _autoDecrypt;
    setState(() => _autoDecrypt = v);
    final ok = await widget.ctrl.api.setAutoDecrypt(v);
    if (!ok && mounted) {
      setState(() => _autoDecrypt = prev);
      messenger.showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.captureSettingsSaveHttpsFail)),
      );
    }
  }

  Future<void> _patchProxyConfig(
    Map<String, dynamic> patch, {
    required VoidCallback applyLocal,
    required VoidCallback revertLocal,
  }) async {
    final messenger = ScaffoldMessenger.of(context);
    setState(applyLocal);
    final ok = await widget.ctrl.api.saveProxyConfig(patch);
    if (!ok && mounted) {
      setState(revertLocal);
      messenger.showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.captureSettingsSaveCfgFail)),
      );
    }
  }

  Future<void> _openStickySheet() async {
    final st = await widget.ctrl.api.fetchStickyStatus() ??
        const StickyStatusData();
    if (!mounted) return;
    var stickyCookie = st.cookie;
    var stickyAuth = st.auth;
    final hostsCtrl = TextEditingController(text: st.hosts);

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => Padding(
          padding: EdgeInsets.fromLTRB(
            16,
            0,
            16,
            MediaQuery.of(ctx).viewInsets.bottom + 18,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: 'Sticky Cookie / Auth',
                subtitle: AppLocalizations.of(ctx)!.captureSettingsStickySub(st.cookiesCount, st.authsCount),
              ),
              const SizedBox(height: 8),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: Text(AppLocalizations.of(ctx)!.captureSettingsStickyCookie),
                value: stickyCookie,
                onChanged: (v) => setSheet(() => stickyCookie = v),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: Text(AppLocalizations.of(ctx)!.captureSettingsStickyAuth),
                value: stickyAuth,
                onChanged: (v) => setSheet(() => stickyAuth = v),
              ),
              const SizedBox(height: 6),
              TextField(
                controller: hostsCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(ctx)!.captureSettingsStickyHosts,
                  isDense: true,
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        final ok = await widget.ctrl.api.clearStickyMemory();
                        if (!mounted || !ctx.mounted) return;
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(ok ? AppLocalizations.of(context)!.captureSettingsStickyCleared : AppLocalizations.of(context)!.captureSettingsStickyClearFail)),
                        );
                      },
                      child: Text(AppLocalizations.of(ctx)!.captureSettingsStickyClearBtn),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: FilledButton(
                      onPressed: () async {
                        final ok = await widget.ctrl.api.saveProxyConfig({
                          'stickyCookie': stickyCookie,
                          'stickyAuth': stickyAuth,
                          'stickyHosts': hostsCtrl.text.trim(),
                        });
                        if (!mounted || !ctx.mounted) return;
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(ok ? AppLocalizations.of(context)!.captureSettingsStickySaved : AppLocalizations.of(context)!.commonSaveFailedPlain)),
                        );
                      },
                      child: Text(AppLocalizations.of(ctx)!.commonSave),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
    hostsCtrl.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final status = widget.ctrl.status;
        final isCollab = widget.ctrl.prefs.mode == 'collaborative';
        final coreReady = status.coreRunning;

        return Scaffold(
          appBar: AppBar(
            title: Text(AppLocalizations.of(context)!.captureSettingsTitle),
            actions: [
              if (_engineLoading)
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 16),
                  child: Center(
                    child: SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                )
              else
                IconButton(
                  tooltip: AppLocalizations.of(context)!.captureSettingsRefreshTip,
                  icon: const Icon(Icons.refresh_rounded),
                  onPressed: coreReady ? _loadEngineConfig : null,
                ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              if (!coreReady) ...[
                SettingsNoticeBanner(
                  color: const Color(0xFFD97706),
                  icon: Icons.info_outline_rounded,
                  title: AppLocalizations.of(context)!.captureSettingsCoreNotReadyTitle,
                  subtitle: isCollab
                      ? AppLocalizations.of(context)!.captureSettingsCoreNotReadyCollab
                      : AppLocalizations.of(context)!.captureSettingsCoreNotReadyLocal,
                ),
                const SizedBox(height: 14),
              ],

              // 1. 基础抓包与阅读
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.captureSettingsSecBasic,
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.visibility_outlined),
                    title: Text(AppLocalizations.of(context)!.captureSettingsAutoRead),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsAutoReadSub),
                    value: widget.ctrl.autoMarkReadOnView,
                    onChanged: (v) => widget.ctrl.setAutoMarkReadOnView(v),
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.lock_open_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsAutoDecrypt),
                    subtitle: Text(
                      _engineReady
                          ? AppLocalizations.of(context)!.captureSettingsAutoDecryptOnSub
                          : AppLocalizations.of(context)!.captureSettingsNeedCoreSub,
                    ),
                    value: _autoDecrypt,
                    onChanged: coreReady ? _setAutoDecrypt : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.visibility_off_outlined),
                    title: Text(AppLocalizations.of(context)!.captureSettingsIncognito),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsIncognitoSub),
                    value: _incognito,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _incognito;
                            _patchProxyConfig(
                              {'incognito': v},
                              applyLocal: () => _incognito = v,
                              revertLocal: () => _incognito = prev,
                            );
                          }
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 协议与 TLS 传输
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.captureSettingsSecProto,
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.http_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsH2),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsH2Sub),
                    value: _h2Enabled,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _h2Enabled;
                            _patchProxyConfig(
                              {'h2Enabled': v},
                              applyLocal: () => _h2Enabled = v,
                              revertLocal: () => _h2Enabled = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.block_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsStripAltSvc),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsStripAltSvcSub),
                    value: _stripAltSvc,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _stripAltSvc;
                            _patchProxyConfig(
                              {'stripAltSvc': v},
                              applyLocal: () => _stripAltSvc = v,
                              revertLocal: () => _stripAltSvc = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.security_update_good_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsTlsLegacy),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsTlsLegacySub),
                    value: _allowLegacyTls,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _allowLegacyTls;
                            _patchProxyConfig(
                              {'allowLegacyTls': v},
                              applyLocal: () => _allowLegacyTls = v,
                              revertLocal: () => _allowLegacyTls = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.gpp_maybe_outlined),
                    title: Text(AppLocalizations.of(context)!.captureSettingsSkipVerify),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsSkipVerifySub),
                    value: _sslInsecure,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _sslInsecure;
                            _patchProxyConfig(
                              {'sslInsecure': v},
                              applyLocal: () => _sslInsecure = v,
                              revertLocal: () => _sslInsecure = prev,
                            );
                          }
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 缓存与会话粘性
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.captureSettingsSecCacheSticky,
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.cached_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsAntiCache),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsAntiCacheSub),
                    value: _antiCache,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _antiCache;
                            _patchProxyConfig(
                              {'anticache': v},
                              applyLocal: () => _antiCache = v,
                              revertLocal: () => _antiCache = prev,
                            );
                          }
                        : null,
                  ),
                  ListTile(
                    enabled: coreReady,
                    leading: const Icon(Icons.cookie_outlined),
                    title: Text(AppLocalizations.of(context)!.captureSettingsStickyTitle),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsStickyEntrySub),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: coreReady ? _openStickySheet : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 4. 历史记录与存储
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.captureSettingsSecHistory,
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.auto_mode_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsAutoSaveHistory),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsAutoSaveHistorySub),
                    value: widget.ctrl.autoSaveHistory,
                    onChanged: (v) async {
                      await widget.ctrl.setAutoSaveHistory(v);
                      if (mounted) setState(() {});
                    },
                  ),
                  ListTile(
                    enabled: coreReady,
                    leading: const Icon(Icons.schedule_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsRetentionTitle),
                    subtitle: Text(
                      coreReady
                          ? AppLocalizations.of(context)!.captureSettingsRetentionSub(formatHistoryRetentionLabel(_retentionDays))
                          : AppLocalizations.of(context)!.captureSettingsNeedCoreAdjust,
                    ),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: coreReady
                        ? () async {
                            final next = await showHistoryRetentionSheet(
                              context,
                              ctrl: widget.ctrl,
                              currentDays: _retentionDays,
                            );
                            if (next != null && mounted) {
                              setState(() => _retentionDays = next);
                              unawaited(_loadEngineConfig());
                            }
                          }
                        : null,
                  ),
                  ListTile(
                    enabled: coreReady,
                    leading: const Icon(Icons.folder_outlined),
                    title: Text(AppLocalizations.of(context)!.captureSettingsDataDirTitle),
                    subtitle: Text(
                      coreReady
                          ? '${friendlyStorageLocationLabel(_effectiveStoragePath)}'
                              '${_effectiveStoragePath.isNotEmpty ? "\n$_effectiveStoragePath" : ""}'
                          : AppLocalizations.of(context)!.captureSettingsNeedCoreAdjust,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 12),
                    ),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: coreReady
                        ? () async {
                            final res = await showStorageDirectorySheet(
                              context,
                              ctrl: widget.ctrl,
                              currentStoragePath: _storagePath,
                              effectiveStoragePath: _effectiveStoragePath,
                            );
                            if (res != null && mounted) {
                              setState(() {
                                _storagePath = res.storagePath;
                                _effectiveStoragePath =
                                    res.effectiveStoragePath;
                              });
                              unawaited(_loadEngineConfig());
                            }
                          }
                        : null,
                  ),
                  ListTile(
                    leading: const Icon(Icons.history_rounded),
                    title: Text(AppLocalizations.of(context)!.captureSettingsOpenHistory),
                    subtitle: Text(AppLocalizations.of(context)!.captureSettingsOpenHistorySub),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () async {
                      await Navigator.of(context).push(
                        qingPageRoute(HistoryPage(ctrl: widget.ctrl)),
                      );
                      if (mounted && coreReady) {
                        unawaited(_loadEngineConfig());
                      }
                    },
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 5. 内存与会话保留
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.captureSettingsSecMemory,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          AppLocalizations.of(context)!.captureSettingsMaxFlows,
                          style: TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                            color: theme.colorScheme.onSurface,
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          AppLocalizations.of(context)!.captureSettingsMaxFlowsSub,
                          style: TextStyle(
                            fontSize: 12,
                            height: 1.4,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 10),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            for (final opt in [
                              (5000, AppLocalizations.of(context)!.captureSettingsLimit5k),
                              (10000, AppLocalizations.of(context)!.captureSettingsLimit10k),
                              (50000, AppLocalizations.of(context)!.captureSettingsLimit50k),
                              (0, AppLocalizations.of(context)!.captureSettingsLimitUnlimited),
                            ])
                              ChoiceChip(
                                label: Text(
                                  opt.$2,
                                  style: TextStyle(
                                    fontSize: 12.5,
                                    fontWeight: FontWeight.w600,
                                    color: _maxFlows == opt.$1
                                        ? inkOnAccent(accent)
                                        : null,
                                  ),
                                ),
                                selected: _maxFlows == opt.$1,
                                selectedColor: accent,
                                showCheckmark: false,
                                chipAnimationStyle: kQingChipNoJumpAnimation,
                                visualDensity: VisualDensity.compact,
                                onSelected: coreReady
                                    ? (_) {
                                        final prev = _maxFlows;
                                        _patchProxyConfig(
                                          {'maxFlows': opt.$1},
                                          applyLocal: () => _maxFlows = opt.$1,
                                          revertLocal: () => _maxFlows = prev,
                                        );
                                      }
                                    : null,
                              ),
                          ],
                        ),
                        if (_storageStats != null) ...[
                          const SizedBox(height: 12),
                          Text(
                            AppLocalizations.of(context)!.captureSettingsDiskSummary(formatBytesCompact(_storageStats!.totalBytes), formatBytesCompact(_storageStats!.bodiesBytes), formatBytesCompact(_storageStats!.historyBytes)),
                            style: TextStyle(
                              fontSize: 11.5,
                              fontFamily: 'monospace',
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ],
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
}
