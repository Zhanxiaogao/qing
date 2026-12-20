import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../state/capture_controller.dart';
import '../state/locale_controller.dart';
import '../state/update_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'about_page.dart';
import 'app_filter_page.dart';
import 'history_page.dart';
import '../widgets/history_storage_sheets.dart';
import 'settings/appearance_settings_page.dart';
import 'settings/capture_settings_page.dart';
import 'settings/engine_diagnostics_page.dart';
import 'settings/network_settings_page.dart';
import 'settings/settings_widgets.dart';
import 'settings/system_permissions_settings_page.dart';
import 'upstream_proxy_page.dart';
import '../l10n/generated/app_localizations.dart';

/// 一级「设置」导航目录页：
/// 仅在后台保活/通知权限缺失时置顶提醒条，其余配置按功能域直达二级页面。
class SettingsPage extends StatefulWidget {
  final CaptureController ctrl;
  final ThemeController themeCtrl;
  final LocaleController? localeCtrl;
  final UpdateController? updateCtrl;

  const SettingsPage({
    super.key,
    required this.ctrl,
    required this.themeCtrl,
    this.localeCtrl,
    this.updateCtrl,
  });

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  late final UpdateController _updateCtrl;
  late final bool _ownsUpdateCtrl;

  bool _summaryLoading = false;
  bool _engineReady = false;
  bool _autoDecrypt = true;
  bool _h2Enabled = true;
  bool _incognito = false;
  int _retentionDays = 3;
  StorageStatsData? _storageStats;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _ownsUpdateCtrl = widget.updateCtrl == null;
    _updateCtrl = widget.updateCtrl ?? UpdateController();
    if (_ownsUpdateCtrl) {
      _updateCtrl.init(allowAutoCheck: false);
    }
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _loadEngineSummary();
    }
  }

  @override
  void dispose() {
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    if (_ownsUpdateCtrl) {
      _updateCtrl.dispose();
    }
    super.dispose();
  }

  void _onStatusChanged() {
    final nowCore = widget.ctrl.status.coreRunning;
    if (nowCore && !_lastCoreRunning) {
      _loadEngineSummary();
    }
    _lastCoreRunning = nowCore;
  }

  Future<void> _loadEngineSummary() async {
    if (_summaryLoading || !widget.ctrl.status.coreRunning) return;
    _summaryLoading = true;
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
        _storageStats = storage;
        if (hist != null) {
          _retentionDays = hist.retentionDays;
        }
        if (cfg != null) {
          _engineReady = true;
          _autoDecrypt = ad ?? cfg.autoDecrypt;
          _h2Enabled = cfg.h2Enabled;
          _incognito = cfg.incognito;
        }
      });
    } catch (_) {
      // 摘要拉取失败不影响目录导航
    } finally {
      _summaryLoading = false;
    }
  }

  Future<void> _pushAndRefresh(Widget page) async {
    await Navigator.of(context).push(qingPageRoute(page));
    if (!mounted) return;
    if (widget.ctrl.status.coreRunning) {
      await _loadEngineSummary();
    }
    if (mounted) setState(() {});
  }

  String _themeModeLabel(ThemeMode mode) => switch (mode) {
        ThemeMode.light => AppLocalizations.of(context)!.appearanceThemeLight,
        ThemeMode.dark => AppLocalizations.of(context)!.appearanceThemeDark,
        ThemeMode.system => AppLocalizations.of(context)!.commonFollowSystem,
      };

  String _accentName(String hex) {
    return localizedAccentName(AppLocalizations.of(context)!, hex);
  }

  String _captureSummary() {
    if (!widget.ctrl.status.coreRunning) {
      return AppLocalizations.of(context)!.settingsSubCoreNotStartedLocal;
    }
    if (!_engineReady) {
      return AppLocalizations.of(context)!.settingsSubCoreReadyProto;
    }
    final parts = <String>[
      _autoDecrypt ? AppLocalizations.of(context)!.settingsSubHttpsOn : AppLocalizations.of(context)!.settingsSubHttpsOff,
      if (_h2Enabled) 'HTTP/2',
      if (_incognito) AppLocalizations.of(context)!.settingsSubIncognito,
    ];
    return parts.join(' · ');
  }

  String _networkSummary() {
    final prefs = widget.ctrl.prefs;
    final quicPart = prefs.blockQuic ? AppLocalizations.of(context)!.settingsSubQuicBlockOn : AppLocalizations.of(context)!.settingsSubQuicAllow;
    final dnsPart =
        prefs.dnsServer.trim().isEmpty ? AppLocalizations.of(context)!.settingsSubDnsSystem : 'DNS ${prefs.dnsServer.trim()}';
    return '$quicPart · $dnsPart';
  }

  String _appFilterSummary() {
    final prefs = widget.ctrl.prefs;
    if (prefs.filterMode == 'all') return AppLocalizations.of(context)!.settingsSubFilterAll;
    final modeLabel = prefs.filterMode == 'whitelist' ? AppLocalizations.of(context)!.settingsSubWhitelist : AppLocalizations.of(context)!.settingsSubBlacklist;
    return AppLocalizations.of(context)!.settingsSubFilterCount(modeLabel, prefs.filterPackages.length);
  }

  String _upstreamSummary() {
    final u = widget.ctrl.prefs.upstreamProxy.trim();
    return u.isEmpty ? AppLocalizations.of(context)!.settingsSubUpstreamDirect : u;
  }

  String _historySummary() {
    if (!widget.ctrl.status.coreRunning) {
      return AppLocalizations.of(context)!.settingsSubHistoryDefault;
    }
    final sizePart = _storageStats != null
        ? AppLocalizations.of(context)!.settingsSubHistorySize(formatBytesCompact(_storageStats!.historyBytes))
        : '';
    return AppLocalizations.of(context)!.settingsSubHistoryRetention(formatHistoryRetentionLabel(_retentionDays), sizePart);
  }

  String _permissionsSummary() {
    final overlayText = widget.ctrl.overlayRunning
        ? AppLocalizations.of(context)!.settingsSubOverlayRunning
        : (widget.ctrl.overlayGranted ? AppLocalizations.of(context)!.settingsSubOverlayGranted : AppLocalizations.of(context)!.settingsSubOverlayOff);
    return AppLocalizations.of(context)!.settingsSubShortcutTile(overlayText);
  }

  String _permissionAlertTitle() {
    final needBattery = !widget.ctrl.batteryOptEffectivelyOk;
    final needNotif = !widget.ctrl.notificationGranted;
    if (needBattery && needNotif) return AppLocalizations.of(context)!.settingsSubPermBoth;
    if (needBattery) return AppLocalizations.of(context)!.settingsSubPermBattery;
    return AppLocalizations.of(context)!.settingsSubPermNotif;
  }

  String _engineSummary() {
    final status = widget.ctrl.status;
    if (!status.coreRunning) {
      return AppLocalizations.of(context)!.settingsSubDiagStopped;
    }
    if (_storageStats != null) {
      return AppLocalizations.of(context)!.settingsSubDiagDisk(formatBytesCompact(_storageStats!.totalBytes));
    }
    return status.tunRunning
        ? AppLocalizations.of(context)!.settingsSubDiagTunActive(status.activeConns)
        : AppLocalizations.of(context)!.settingsSubDiagReady;
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable:
          Listenable.merge([widget.ctrl.statusVersion, widget.themeCtrl]),
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = widget.themeCtrl.accent;
        final ctrl = widget.ctrl;
        final permsOk =
            ctrl.batteryOptEffectivelyOk && ctrl.notificationGranted;
        final coreReady = ctrl.status.coreRunning;

        return Scaffold(
          appBar: AppBar(title: Text(AppLocalizations.of(context)!.settingsTitle)),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 108),
            children: [
              // 顶部权限异常提醒条（全部就绪时自动隐藏）
              if (!permsOk) ...[
                SettingsNoticeBanner(
                  color: const Color(0xFFD97706),
                  icon: Icons.warning_amber_rounded,
                  title: _permissionAlertTitle(),
                  subtitle: AppLocalizations.of(context)!.settingsBannerSub,
                  actionLabel: AppLocalizations.of(context)!.settingsBannerAction,
                  onTap: () => _pushAndRefresh(
                    SystemPermissionsSettingsPage(ctrl: ctrl),
                  ),
                ),
                const SizedBox(height: 16),
              ],

              // 1. 抓包与网络
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.settingsSecCaptureNet,
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFFF59E0B),
                    icon: Icons.tune_rounded,
                    title: AppLocalizations.of(context)!.settingsItemCaptureProto,
                    subtitle: _captureSummary(),
                    onTap: () => _pushAndRefresh(
                      CaptureSettingsPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF0EA5E9),
                    icon: Icons.dns_rounded,
                    title: AppLocalizations.of(context)!.settingsItemNetDns,
                    subtitle: _networkSummary(),
                    onTap: () => _pushAndRefresh(
                      NetworkSettingsPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF8B5CF6),
                    icon: Icons.apps_rounded,
                    title: AppLocalizations.of(context)!.settingsItemAppFilter,
                    subtitle: _appFilterSummary(),
                    onTap: () => _pushAndRefresh(
                      AppFilterPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF14B8A6),
                    icon: Icons.route_rounded,
                    title: AppLocalizations.of(context)!.settingsItemUpstream,
                    subtitle: _upstreamSummary(),
                    onTap: () => _pushAndRefresh(
                      UpstreamProxyPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF3B82F6),
                    icon: Icons.history_rounded,
                    title: AppLocalizations.of(context)!.settingsItemHistoryStorage,
                    subtitle: _historySummary(),
                    onTap: () => _pushAndRefresh(
                      HistoryPage(ctrl: ctrl),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 体验与系统
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.settingsSecExpSys,
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFFEC4899),
                    icon: Icons.palette_outlined,
                    title: AppLocalizations.of(context)!.settingsItemAppearance,
                    subtitle:
                        '${_themeModeLabel(widget.themeCtrl.themeMode)} · ${_accentName(widget.themeCtrl.accentHex)}',
                    trailingExtra: Container(
                      width: 14,
                      height: 14,
                      decoration: BoxDecoration(
                        color: accent,
                        shape: BoxShape.circle,
                        border: Border.all(
                          color: theme.colorScheme.outlineVariant,
                          width: 1,
                        ),
                      ),
                    ),
                    onTap: () => _pushAndRefresh(
                      AppearanceSettingsPage(
                        themeCtrl: widget.themeCtrl,
                        localeCtrl: widget.localeCtrl,
                        kernelApiAddr: widget.ctrl.status.coreRunning
                            ? widget.ctrl.status.apiAddr
                            : null,
                      ),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF10B981),
                    icon: Icons.dashboard_customize_rounded,
                    title: AppLocalizations.of(context)!.settingsItemShortcutsPerm,
                    subtitle: _permissionsSummary(),
                    trailingExtra: QingBadgeTag(
                      text: permsOk ? AppLocalizations.of(context)!.commonReady : AppLocalizations.of(context)!.settingsPendingConfig,
                      color: permsOk
                          ? const Color(0xFF16A34A)
                          : const Color(0xFFD97706),
                    ),
                    onTap: () => _pushAndRefresh(
                      SystemPermissionsSettingsPage(ctrl: ctrl),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 状态与关于
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.settingsSecStatusAbout,
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFF3B82F6),
                    icon: Icons.monitor_heart_outlined,
                    title: AppLocalizations.of(context)!.settingsItemDiag,
                    subtitle: _engineSummary(),
                    trailingExtra: Container(
                      width: 9,
                      height: 9,
                      decoration: BoxDecoration(
                        color: coreReady
                            ? const Color(0xFF16A34A)
                            : theme.colorScheme.outline,
                        shape: BoxShape.circle,
                      ),
                    ),
                    onTap: () => _pushAndRefresh(
                      EngineDiagnosticsPage(
                        ctrl: ctrl,
                        updateCtrl: _updateCtrl,
                      ),
                    ),
                  ),
                  ListenableBuilder(
                    listenable: _updateCtrl,
                    builder: (context, _) {
                      final pendingVer = _updateCtrl.pendingUpdateVersion;
                      final hasUpdate = pendingVer.isNotEmpty;
                      final verLabel = _updateCtrl.appInfo.versionLabel;
                      return SettingsNavTile(
                        iconColor: accent,
                        icon: Icons.info_outline_rounded,
                        title: AppLocalizations.of(context)!.settingsItemAbout,
                        titleBadge: hasUpdate
                            ? QingBadgeTag(
                                text: AppLocalizations.of(context)!.settingsNewVersionBadge(pendingVer),
                                color: const Color(0xFFDC2626),
                              )
                            : null,
                        subtitle: hasUpdate
                            ? AppLocalizations.of(context)!.settingsVersionUpgradable(verLabel, pendingVer)
                            : AppLocalizations.of(context)!.settingsVersionLabel(verLabel),
                        onTap: () => _pushAndRefresh(
                          AboutPage(
                            ctrl: ctrl,
                            updateCtrl: _updateCtrl,
                          ),
                        ),
                      );
                    },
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
