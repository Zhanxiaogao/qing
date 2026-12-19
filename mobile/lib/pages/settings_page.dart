import 'package:flutter/material.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../state/capture_controller.dart';
import '../state/update_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'about_page.dart';
import 'app_filter_page.dart';
import 'settings/appearance_settings_page.dart';
import 'settings/capture_settings_page.dart';
import 'settings/engine_diagnostics_page.dart';
import 'settings/network_settings_page.dart';
import 'settings/settings_widgets.dart';
import 'settings/system_permissions_settings_page.dart';
import 'upstream_proxy_page.dart';

/// 一级「设置」导航目录页：
/// 仅在后台保活/通知权限缺失时置顶提醒条，其余配置按功能域直达二级页面。
class SettingsPage extends StatefulWidget {
  final CaptureController ctrl;
  final ThemeController themeCtrl;
  final UpdateController? updateCtrl;

  const SettingsPage({
    super.key,
    required this.ctrl,
    required this.themeCtrl,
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
      ]);
      if (!mounted) return;
      final cfg = results[0] as ProxyEngineConfig?;
      final ad = results[1] as bool?;
      final storage = results[2] as StorageStatsData?;
      setState(() {
        _storageStats = storage;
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
        ThemeMode.light => '浅色',
        ThemeMode.dark => '深色',
        ThemeMode.system => '跟随系统',
      };

  String _accentName(String hex) {
    final norm = hex.toLowerCase();
    for (final sw in kQingAccents) {
      if (sw.hex == norm) return sw.name;
    }
    return '自定义';
  }

  String _captureSummary() {
    if (!widget.ctrl.status.coreRunning) {
      return '内核未启动 · 仅本地偏好可调';
    }
    if (!_engineReady) {
      return '内核已就绪 · 点击配置 HTTPS 与协议选项';
    }
    final parts = <String>[
      _autoDecrypt ? 'HTTPS 解密已开' : 'HTTPS 解密已关',
      if (_h2Enabled) 'HTTP/2',
      if (_incognito) '无痕',
    ];
    return parts.join(' · ');
  }

  String _networkSummary() {
    final prefs = widget.ctrl.prefs;
    final quicPart = prefs.blockQuic ? '屏蔽 QUIC 已开' : 'QUIC 放行';
    final dnsPart =
        prefs.dnsServer.trim().isEmpty ? 'DNS 跟随系统' : 'DNS ${prefs.dnsServer.trim()}';
    return '$quicPart · $dnsPart';
  }

  String _appFilterSummary() {
    final prefs = widget.ctrl.prefs;
    if (prefs.filterMode == 'all') return '当前：全部应用';
    final modeLabel = prefs.filterMode == 'whitelist' ? '白名单' : '黑名单';
    return '$modeLabel（${prefs.filterPackages.length} 个应用）';
  }

  String _upstreamSummary() {
    final u = widget.ctrl.prefs.upstreamProxy.trim();
    return u.isEmpty ? '当前直连 · 点击配置预设与分流' : u;
  }

  String _permissionsSummary() {
    final overlayText = widget.ctrl.overlayRunning
        ? '悬浮窗运行中'
        : (widget.ctrl.overlayGranted ? '悬浮窗已授权' : '悬浮窗未开启');
    return '快捷磁贴 · $overlayText';
  }

  String _permissionAlertTitle() {
    final needBattery = !widget.ctrl.batteryOptEffectivelyOk;
    final needNotif = !widget.ctrl.notificationGranted;
    if (needBattery && needNotif) return '后台防断连与通知权限待配置';
    if (needBattery) return '后台防断连权限待配置';
    return '前台状态与断点通知未开启';
  }

  String _engineSummary() {
    final status = widget.ctrl.status;
    if (!status.coreRunning) {
      return '未启动 · 查看运行状态与诊断信息';
    }
    if (_storageStats != null) {
      return '已就绪 · 磁盘占用 ${formatBytesCompact(_storageStats!.totalBytes)}';
    }
    return status.tunRunning
        ? '已就绪 · TUN 运行中（${status.activeConns} 活跃）'
        : '已就绪 · 点击查看指标与复制诊断';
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
          appBar: AppBar(title: const Text('设置')),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 108),
            children: [
              // 顶部权限异常提醒条（全部就绪时自动隐藏）
              if (!permsOk) ...[
                SettingsNoticeBanner(
                  color: const Color(0xFFD97706),
                  icon: Icons.warning_amber_rounded,
                  title: _permissionAlertTitle(),
                  subtitle: '建议开启以防息屏断连或漏收后台断点通知，点击立即前往配置',
                  actionLabel: '去配置',
                  onTap: () => _pushAndRefresh(
                    SystemPermissionsSettingsPage(ctrl: ctrl),
                  ),
                ),
                const SizedBox(height: 16),
              ],

              // 1. 抓包与网络
              SettingsSectionCard(
                title: '抓包与网络',
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFFF59E0B),
                    icon: Icons.tune_rounded,
                    title: '抓包与协议',
                    subtitle: _captureSummary(),
                    onTap: () => _pushAndRefresh(
                      CaptureSettingsPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF0EA5E9),
                    icon: Icons.dns_rounded,
                    title: '网络与 DNS',
                    subtitle: _networkSummary(),
                    onTap: () => _pushAndRefresh(
                      NetworkSettingsPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF8B5CF6),
                    icon: Icons.apps_rounded,
                    title: '分应用抓包过滤',
                    subtitle: _appFilterSummary(),
                    onTap: () => _pushAndRefresh(
                      AppFilterPage(ctrl: ctrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF14B8A6),
                    icon: Icons.route_rounded,
                    title: '上游代理与预设',
                    subtitle: _upstreamSummary(),
                    onTap: () => _pushAndRefresh(
                      UpstreamProxyPage(ctrl: ctrl),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 体验与系统
              SettingsSectionCard(
                title: '体验与系统',
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFFEC4899),
                    icon: Icons.palette_outlined,
                    title: '外观与主题',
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
                      AppearanceSettingsPage(themeCtrl: widget.themeCtrl),
                    ),
                  ),
                  SettingsNavTile(
                    iconColor: const Color(0xFF10B981),
                    icon: Icons.dashboard_customize_rounded,
                    title: '快捷方式与系统权限',
                    subtitle: _permissionsSummary(),
                    trailingExtra: QingBadgeTag(
                      text: permsOk ? '已就绪' : '待配置',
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
                title: '状态与关于',
                dividerIndent: 64,
                children: [
                  SettingsNavTile(
                    iconColor: const Color(0xFF3B82F6),
                    icon: Icons.monitor_heart_outlined,
                    title: '内核状态与诊断',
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
                        title: '关于 Qing 抓包工具',
                        titleBadge: hasUpdate
                            ? QingBadgeTag(
                                text: '新版本 $pendingVer',
                                color: const Color(0xFFDC2626),
                              )
                            : null,
                        subtitle: hasUpdate
                            ? '当前 $verLabel · 可升级至 $pendingVer'
                            : '版本 $verLabel',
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
