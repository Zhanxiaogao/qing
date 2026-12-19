import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'app_filter_page.dart';
import 'upstream_proxy_page.dart';

class SettingsPage extends StatefulWidget {
  final CaptureController ctrl;
  final ThemeController themeCtrl;

  const SettingsPage({
    super.key,
    required this.ctrl,
    required this.themeCtrl,
  });

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  static const _appVersion = '1.0.1';

  late final TextEditingController _dnsCtrl;
  late final TextEditingController _upstreamCtrl;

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
  StorageStatsData? _storageStats;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _dnsCtrl = TextEditingController(text: widget.ctrl.prefs.dnsServer);
    _upstreamCtrl = TextEditingController(text: widget.ctrl.prefs.upstreamProxy);
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _loadEngineConfig();
    }
  }

  @override
  void dispose() {
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    _dnsCtrl.dispose();
    _upstreamCtrl.dispose();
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
      ]);
      if (!mounted) return;
      final cfg = results[0] as ProxyEngineConfig?;
      final ad = results[1] as bool?;
      final storage = results[2] as StorageStatsData?;
      setState(() {
        _engineLoading = false;
        _storageStats = storage;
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
        const SnackBar(content: Text('保存 HTTPS 自动解密开关失败，请确认内核已就绪')),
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
        const SnackBar(content: Text('保存内核配置失败，请确认本地内核已就绪')),
      );
    }
  }

  Future<void> _addQuickTile() async {
    final messenger = ScaffoldMessenger.of(context);
    final res = await NativeBridge.requestAddTile();
    if (!mounted) return;
    final msg = res['supported'] == true
        ? '已弹出系统添加确认（若未弹出可下拉状态栏手动编辑添加「Qing 抓包」）'
        : (res['message'] as String?) ?? '请下拉状态栏编辑并拖入「Qing 抓包」磁贴';
    messenger.showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _toggleOverlay(bool target) async {
    final messenger = ScaffoldMessenger.of(context);
    final res = await widget.ctrl.setOverlayEnabled(target);
    if (!mounted) return;
    if (res['ok'] != true) {
      messenger.showSnackBar(
        SnackBar(
          content: Text((res['error'] as String?) ?? '请先在系统设置开启悬浮窗权限'),
        ),
      );
    }
  }

  String _diagnosticSummary() {
    final status = widget.ctrl.status;
    final prefs = widget.ctrl.prefs;
    return 'Qing Mobile v$_appVersion\n'
        '运行模式：${prefs.mode == "collaborative" ? "协同模式 (${prefs.collabAddr})" : "本机单体模式"}\n'
        '内核运行：${status.coreRunning ? "已就绪" : "未启动"}\n'
        '本地 API：${status.apiAddr}\n'
        '本地代理：${status.proxyAddr}\n'
        'TUN 状态：${status.tunRunning ? "运行中" : "已停止"}（活跃 ${status.activeConns} / 累计 ${status.totalConns}）\n'
        '底层网络：${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : "检测中"}\n'
        '悬浮窗：${widget.ctrl.overlayRunning ? "显示中" : "已关闭"} · 挂起断点：${widget.ctrl.pendingBreakpointCount}';
  }

  Future<void> _showCustomAccentDialog() async {
    final ctrl = TextEditingController(text: widget.themeCtrl.accentHex);
    String? errMsg;
    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) {
          final preview = parseHexColor(ctrl.text);
          return AlertDialog(
            title: const Text('自定义强调色 (HEX)'),
            content: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      width: 36,
                      height: 36,
                      decoration: BoxDecoration(
                        color: preview ?? Colors.transparent,
                        shape: BoxShape.circle,
                        border: Border.all(
                          color: Theme.of(ctx).colorScheme.outlineVariant,
                        ),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: TextField(
                        controller: ctrl,
                        autofocus: true,
                        style: const TextStyle(fontFamily: 'monospace'),
                        decoration: InputDecoration(
                          labelText: '十六进制颜色',
                          hintText: '#fcb334',
                          errorText: errMsg,
                          isDense: true,
                        ),
                        onChanged: (_) => setDlg(() => errMsg = null),
                      ),
                    ),
                  ],
                ),
              ],
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(ctx),
                child: const Text('取消'),
              ),
              FilledButton(
                onPressed: () async {
                  final ok = await widget.themeCtrl.setCustomAccentHex(ctrl.text);
                  if (!ok) {
                    if (ctx.mounted) {
                      setDlg(() => errMsg = '请输入合法 HEX（如 #1e88e5）');
                    }
                    return;
                  }
                  NativeBridge.updateOverlayAccent(
                    widget.themeCtrl.accent.toARGB32(),
                  );
                  if (ctx.mounted) Navigator.pop(ctx);
                },
                child: const Text('应用'),
              ),
            ],
          );
        },
      ),
    );
    ctrl.dispose();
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
                subtitle: '当前内存记忆：${st.cookiesCount} 条 Cookie · ${st.authsCount} 个授权域名',
              ),
              const SizedBox(height: 8),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: const Text('记住并自动携带 Cookie'),
                value: stickyCookie,
                onChanged: (v) => setSheet(() => stickyCookie = v),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: const Text('记住并自动携带 Authorization'),
                value: stickyAuth,
                onChanged: (v) => setSheet(() => stickyAuth = v),
              ),
              const SizedBox(height: 6),
              TextField(
                controller: hostsCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  labelText: '生效域名（逗号分隔，留空不限制）',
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
                          SnackBar(content: Text(ok ? '已清空 Sticky 记忆体' : '清空失败')),
                        );
                      },
                      child: const Text('清空记忆'),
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
                          SnackBar(content: Text(ok ? '已保存会话粘性设置' : '保存失败')),
                        );
                      },
                      child: const Text('保存'),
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

  void _showAboutDialog(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Row(
          children: [
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: accent,
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(
                Icons.radar_rounded,
                size: 20,
                color: inkOnAccent(accent),
              ),
            ),
            const SizedBox(width: 10),
            const Expanded(
              child: Text(
                'Qing 抓包调试工具',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
              ),
            ),
          ],
        ),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '版本：v$_appVersion · 内置 Go MITM 抓包引擎（支持 HTTP/1.1、HTTP/2、WebSocket、SSE 与桌面端协同）。',
              style: TextStyle(
                fontSize: 13,
                height: 1.5,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest
                    .withValues(alpha: 0.55),
                borderRadius: BorderRadius.circular(8),
              ),
              child: SelectableText(
                _diagnosticSummary(),
                style: const TextStyle(
                  fontSize: 11.5,
                  height: 1.45,
                  fontFamily: 'monospace',
                ),
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () {
              Clipboard.setData(ClipboardData(text: _diagnosticSummary()));
              Navigator.pop(ctx);
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('已复制诊断信息')),
              );
            },
            child: const Text('复制诊断'),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
            ),
            onPressed: () => Navigator.pop(ctx),
            child: const Text('关闭'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable:
          Listenable.merge([widget.ctrl.statusVersion, widget.themeCtrl]),
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = widget.themeCtrl.accent;
        final prefs = widget.ctrl.prefs;
        final status = widget.ctrl.status;

        return Scaffold(
          appBar: AppBar(title: const Text('设置')),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 108),
            children: [
              // 1. 状态栏快捷磁贴、悬浮窗与系统保活权限
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.dashboard_customize_rounded,
                              color: accent, size: 21),
                          const SizedBox(width: 8),
                          const Expanded(
                            child: Text(
                              '快捷磁贴与系统保活权限',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 15,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(
                        '下拉手机通知栏即可一键开关抓包，副标题实时显示单体或协同状态，长按磁贴可快速进入 App。',
                        style: TextStyle(
                          fontSize: 12.5,
                          height: 1.45,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 10),
                      SizedBox(
                        width: double.infinity,
                        child: FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: accent,
                            foregroundColor: inkOnAccent(accent),
                          ),
                          onPressed: _addQuickTile,
                          icon: const Icon(Icons.add_to_home_screen_rounded,
                              size: 18),
                          label: const Text(
                            '添加「Qing 抓包」到状态栏磁贴',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
                      const SizedBox(height: 10),
                      const Divider(),
                      SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        secondary: Icon(Icons.picture_in_picture_alt_rounded,
                            color: accent),
                        title: const Text('可拖拽抓包悬浮窗'),
                        subtitle: Text(
                          widget.ctrl.overlayGranted
                              ? (widget.ctrl.overlayRunning
                                  ? '运行中 · 支持实时计数、展开预览与断点红点闪烁'
                                  : '已授权 · 按需开启')
                              : '按需申请「显示在其他应用上层」权限',
                          style: const TextStyle(fontSize: 12),
                        ),
                        value: widget.ctrl.overlayRunning,
                        onChanged: _toggleOverlay,
                      ),
                      const Divider(),
                      // 后台防断连：使用垂直布局 + Wrap 按钮，避免 360dp 窄屏下 trailing 双按钮挤压标题
                      _buildPermissionRow(
                        context: context,
                        icon: widget.ctrl.batteryOptEffectivelyOk
                            ? Icons.verified_rounded
                            : Icons.battery_saver_rounded,
                        iconColor: widget.ctrl.batteryOptEffectivelyOk
                            ? const Color(0xFF16A34A)
                            : (widget.ctrl.batteryBackgroundRestricted
                                ? const Color(0xFFDC2626)
                                : const Color(0xFFD97706)),
                        title: '后台防断连（忽略电池优化）',
                        statusBadge: widget.ctrl.batteryOptIgnored
                            ? const QingBadgeTag(
                                text: '已开启',
                                color: Color(0xFF16A34A),
                              )
                            : (widget.ctrl.batteryOptDismissed &&
                                    !widget.ctrl.batteryBackgroundRestricted
                                ? const QingBadgeTag(
                                    text: '已确认',
                                    color: Color(0xFF16A34A),
                                  )
                                : const QingBadgeTag(
                                    text: '待配置',
                                    color: Color(0xFFD97706),
                                  )),
                        subtitle: widget.ctrl.batteryOptIgnored
                            ? '已加入系统免优化白名单 · 息屏与切应用不易断连'
                            : (widget.ctrl.batteryBackgroundRestricted
                                ? '系统已限制后台运行，请解除后台限制并加入免优化白名单'
                                : (widget.ctrl.batteryOptDismissed
                                    ? '已手动确认系统省电放行（部分定制 ROM 不回写标准白名单）'
                                    : '未在系统 Doze 白名单中；若已在系统耗电管理设为无限制可点「已开启」')),
                        actions: widget.ctrl.batteryOptIgnored
                            ? const []
                            : (widget.ctrl.batteryOptDismissed &&
                                    !widget.ctrl.batteryBackgroundRestricted
                                ? [
                                    TextButton(
                                      style: TextButton.styleFrom(
                                        visualDensity: VisualDensity.compact,
                                      ),
                                      onPressed: () => widget.ctrl
                                          .setBatteryOptDismissed(false),
                                      child: const Text('恢复提醒'),
                                    ),
                                  ]
                                : [
                                    FilledButton.tonal(
                                      style: FilledButton.styleFrom(
                                        visualDensity: VisualDensity.compact,
                                      ),
                                      onPressed: () => widget.ctrl
                                          .requestIgnoreBatteryOptimizations(),
                                      child: const Text('去设置'),
                                    ),
                                    if (!widget
                                        .ctrl.batteryBackgroundRestricted)
                                      OutlinedButton(
                                        style: OutlinedButton.styleFrom(
                                          visualDensity: VisualDensity.compact,
                                        ),
                                        onPressed: () => widget.ctrl
                                            .setBatteryOptDismissed(true),
                                        child: const Text('已开启'),
                                      ),
                                  ]),
                      ),
                      const Divider(),
                      _buildPermissionRow(
                        context: context,
                        icon: widget.ctrl.notificationGranted
                            ? Icons.notifications_active_rounded
                            : Icons.notifications_off_rounded,
                        iconColor: widget.ctrl.notificationGranted
                            ? const Color(0xFF16A34A)
                            : const Color(0xFFD97706),
                        title: '前台状态与断点通知权限',
                        statusBadge: QingBadgeTag(
                          text: widget.ctrl.notificationGranted ? '已开启' : '未开启',
                          color: widget.ctrl.notificationGranted
                              ? const Color(0xFF16A34A)
                              : const Color(0xFFD97706),
                        ),
                        subtitle: widget.ctrl.notificationGranted
                            ? '抓包常驻提醒、断点快捷放行与断流告警正常'
                            : '未授权通知，后台断点放行与协同断流提醒将被系统静默拦截',
                        actions: widget.ctrl.notificationGranted
                            ? const []
                            : [
                                FilledButton.tonal(
                                  style: FilledButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: () =>
                                      widget.ctrl.openNotificationSettings(),
                                  child: const Text('去开启通知'),
                                ),
                              ],
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // 2. 主题外观 & 16 色强调色板（默认 #FCB334 琥珀黄）
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        '主题与强调色',
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 10),
                      QingSegmentedTabs<ThemeMode>(
                        items: const [
                          (ThemeMode.system, '跟随系统'),
                          (ThemeMode.light, '浅色'),
                          (ThemeMode.dark, '深色'),
                        ],
                        selected: widget.themeCtrl.themeMode,
                        onChanged: widget.themeCtrl.setThemeMode,
                      ),
                      const SizedBox(height: 14),
                      Text(
                        '强调色（默认与桌面端一致为琥珀黄 #FCB334）',
                        style: TextStyle(
                          fontSize: 12,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 10),
                      Wrap(
                        spacing: 10,
                        runSpacing: 10,
                        children: [
                          ...kQingAccents.map((sw) {
                            final selected =
                                widget.themeCtrl.accentHex == sw.hex;
                            return Tooltip(
                              message: sw.name,
                              child: InkWell(
                                borderRadius: BorderRadius.circular(20),
                                onTap: () {
                                  widget.themeCtrl.setAccent(sw);
                                  NativeBridge.updateOverlayAccent(
                                    sw.color.toARGB32(),
                                  );
                                },
                                child: AnimatedContainer(
                                  duration: const Duration(milliseconds: 160),
                                  width: 34,
                                  height: 34,
                                  decoration: BoxDecoration(
                                    color: sw.color,
                                    shape: BoxShape.circle,
                                    border: Border.all(
                                      color: selected
                                          ? theme.colorScheme.onSurface
                                          : Colors.transparent,
                                      width: 2.4,
                                    ),
                                    boxShadow: selected
                                        ? [
                                            BoxShadow(
                                              color: sw.color
                                                  .withValues(alpha: 0.45),
                                              blurRadius: 8,
                                            ),
                                          ]
                                        : null,
                                  ),
                                  child: selected
                                      ? Icon(
                                          Icons.check_rounded,
                                          size: 18,
                                          color: inkOnAccent(sw.color),
                                        )
                                      : null,
                                ),
                              ),
                            );
                          }),
                          Tooltip(
                            message: '自定义强调色 (HEX)',
                            child: InkWell(
                              borderRadius: BorderRadius.circular(20),
                              onTap: _showCustomAccentDialog,
                              child: Container(
                                width: 34,
                                height: 34,
                                decoration: BoxDecoration(
                                  shape: BoxShape.circle,
                                  border: Border.all(
                                    color: theme.colorScheme.outlineVariant,
                                    width: 1.5,
                                  ),
                                ),
                                child: const Icon(Icons.colorize_rounded, size: 17),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // 3. 内核抓包与解析偏好（对齐桌面端设置）
              Card(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 14, 10, 4),
                      child: Row(
                        children: [
                          Icon(Icons.tune_rounded, color: accent, size: 20),
                          const SizedBox(width: 8),
                          const Expanded(
                            child: Text(
                              '抓包与协议解析偏好',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 15,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          if (_engineLoading)
                            const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          else
                            IconButton(
                              tooltip: '刷新内核配置',
                              visualDensity: VisualDensity.compact,
                              icon: const Icon(Icons.refresh_rounded, size: 19),
                              onPressed: _loadEngineConfig,
                            ),
                        ],
                      ),
                    ),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.visibility_outlined),
                      title: const Text('查看详情后自动标已阅'),
                      subtitle: const Text('打开任意流量详情页时自动将该会话标记为已阅'),
                      value: widget.ctrl.autoMarkReadOnView,
                      onChanged: (v) => widget.ctrl.setAutoMarkReadOnView(v),
                    ),
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.lock_open_rounded),
                      title: const Text('自动解密 HTTPS (MITM)'),
                      subtitle: Text(
                        _engineReady
                            ? '开启后按已安装根证书实时解密 HTTPS 请求与响应'
                            : '需本地嵌入式内核就绪后生效',
                      ),
                      value: _autoDecrypt,
                      onChanged: status.coreRunning ? _setAutoDecrypt : null,
                    ),
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.http_rounded),
                      title: const Text('启用 HTTP/2 协议支持'),
                      subtitle: const Text('支持 H2 多路复用与 WebSocket over H2'),
                      value: _h2Enabled,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.block_rounded),
                      title: const Text('剥离 Alt-Svc 抑制 HTTP/3 升级'),
                      subtitle: const Text('清除响应 Alt-Svc 头，避免客户端升级 QUIC 逃逸抓包'),
                      value: _stripAltSvc,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.security_update_good_rounded),
                      title: const Text('兼容旧版 TLS 1.0 / 1.1'),
                      subtitle: const Text('仅在调试老旧服务端握手失败时开启'),
                      value: _allowLegacyTls,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.cached_rounded),
                      title: const Text('反缓存 (Anti-Cache)'),
                      subtitle: const Text('自动移除请求缓存头，确保每次获取最新响应'),
                      value: _antiCache,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.gpp_maybe_outlined),
                      title: const Text('忽略上游证书校验'),
                      subtitle: const Text('放行上游自签/测试证书并在详情告警'),
                      value: _sslInsecure,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    SwitchListTile(
                      dense: true,
                      secondary: const Icon(Icons.visibility_off_outlined),
                      title: const Text('无痕隐私模式'),
                      subtitle: const Text('不落盘敏感历史与正文缓存'),
                      value: _incognito,
                      onChanged: status.coreRunning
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
                    const Divider(),
                    ListTile(
                      dense: true,
                      leading: const Icon(Icons.cookie_outlined),
                      title: const Text('Sticky Cookie / Auth（会话粘性）'),
                      subtitle: const Text('查看记忆状态、配置生效域名或一键清空'),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: status.coreRunning ? _openStickySheet : null,
                    ),
                    const Divider(),
                    ListTile(
                      dense: true,
                      leading: const Icon(Icons.route_rounded),
                      title: const Text('上游代理预设与分流测试'),
                      subtitle: Text(
                        prefs.upstreamProxy.isEmpty
                            ? '当前直连 · 点击配置预设、分流规则与测速'
                            : prefs.upstreamProxy,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () async {
                        await Navigator.of(context).push(
                          qingPageRoute(UpstreamProxyPage(ctrl: widget.ctrl)),
                        );
                        if (!mounted) return;
                        _upstreamCtrl.text = widget.ctrl.prefs.upstreamProxy;
                        setState(() {});
                      },
                    ),
                    const Divider(),
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 14),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '内存最大保留会话条数',
                            style: TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: theme.colorScheme.onSurface,
                            ),
                          ),
                          const SizedBox(height: 6),
                          Wrap(
                            spacing: 6,
                            runSpacing: 6,
                            children: [
                              for (final opt in const [
                                (5000, '5 千条'),
                                (10000, '1 万条'),
                                (50000, '5 万条'),
                                (0, '不限制'),
                              ])
                                ChoiceChip(
                                  label: Text(
                                    opt.$2,
                                    style: TextStyle(
                                      fontSize: 12,
                                      fontWeight: _maxFlows == opt.$1
                                          ? FontWeight.w700
                                          : FontWeight.w500,
                                      color: _maxFlows == opt.$1
                                          ? inkOnAccent(accent)
                                          : null,
                                    ),
                                  ),
                                  selected: _maxFlows == opt.$1,
                                  selectedColor: accent,
                                  showCheckmark: false,
                                  visualDensity: VisualDensity.compact,
                                  onSelected: status.coreRunning
                                      ? (_) {
                                          final prev = _maxFlows;
                                          _patchProxyConfig(
                                            {'maxFlows': opt.$1},
                                            applyLocal: () =>
                                                _maxFlows = opt.$1,
                                            revertLocal: () =>
                                                _maxFlows = prev,
                                          );
                                        }
                                      : null,
                                ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 12),

              // 4. 分应用过滤与 VPN 网络配置
              Card(
                child: Column(
                  children: [
                    ListTile(
                      leading: const Icon(Icons.apps_rounded),
                      title: const Text('分应用抓包过滤'),
                      subtitle: Text(
                        prefs.filterMode == 'all'
                            ? '当前：全部应用'
                            : '${prefs.filterMode == "whitelist" ? "白名单" : "黑名单"}（${prefs.filterPackages.length} 个）',
                      ),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () {
                        Navigator.of(context).push(
                          qingPageRoute(AppFilterPage(ctrl: widget.ctrl)),
                        );
                      },
                    ),
                    const Divider(),
                    SwitchListTile(
                      secondary: const Icon(Icons.bolt_rounded),
                      title: const Text('屏蔽 QUIC (UDP 443)'),
                      subtitle:
                          const Text('促使 App 回落至 TCP HTTPS/H2，大幅提升抓包完整率'),
                      value: prefs.blockQuic,
                      onChanged: (v) =>
                          widget.ctrl.updatePrefs({'blockQuic': v}),
                    ),
                    const Divider(),
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 14),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '上游 DNS 服务器',
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                          const SizedBox(height: 6),
                          Row(
                            children: [
                              Expanded(
                                child: TextField(
                                  controller: _dnsCtrl,
                                  style: const TextStyle(
                                    fontSize: 13,
                                    fontFamily: 'monospace',
                                  ),
                                  decoration: const InputDecoration(
                                    hintText: '例如 223.5.5.5（留空跟随系统）',
                                    isDense: true,
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                              FilledButton.tonal(
                                style: FilledButton.styleFrom(
                                  visualDensity: VisualDensity.compact,
                                ),
                                onPressed: () async {
                                  final messenger =
                                      ScaffoldMessenger.of(context);
                                  final dns = _dnsCtrl.text.trim();
                                  if (dns.isNotEmpty &&
                                      InternetAddress.tryParse(dns) == null) {
                                    messenger.showSnackBar(
                                      const SnackBar(
                                        content: Text(
                                            'DNS 地址格式无效，请输入合法的 IPv4/IPv6 地址'),
                                      ),
                                    );
                                    return;
                                  }
                                  await widget.ctrl.updatePrefs({
                                    'dnsServer': dns,
                                  });
                                  if (!mounted) return;
                                  messenger.showSnackBar(
                                    const SnackBar(content: Text('已保存 DNS 配置')),
                                  );
                                },
                                child: const Text('应用'),
                              ),
                            ],
                          ),
                          const SizedBox(height: 12),
                          Text(
                            '单体模式上游代理（可选 HTTP / SOCKS5）',
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                          const SizedBox(height: 6),
                          Row(
                            children: [
                              Expanded(
                                child: TextField(
                                  controller: _upstreamCtrl,
                                  style: const TextStyle(
                                    fontSize: 13,
                                    fontFamily: 'monospace',
                                  ),
                                  decoration: const InputDecoration(
                                    hintText: '留空直连，例 http://192.168.1.5:7890',
                                    isDense: true,
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                              FilledButton.tonal(
                                style: FilledButton.styleFrom(
                                  visualDensity: VisualDensity.compact,
                                ),
                                onPressed: () async {
                                  final messenger =
                                      ScaffoldMessenger.of(context);
                                  await widget.ctrl.updatePrefs({
                                    'upstreamProxy': _upstreamCtrl.text.trim(),
                                  });
                                  if (!mounted) return;
                                  messenger.showSnackBar(
                                    const SnackBar(content: Text('已保存上游代理设置')),
                                  );
                                },
                                child: const Text('应用'),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 12),

              // 5. 嵌入式 Go 内核状态诊断 & 关于
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          const Expanded(
                            child: Text(
                              'Qing 内核引擎状态',
                              style: TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          TextButton.icon(
                            style: TextButton.styleFrom(
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: () {
                              Clipboard.setData(
                                ClipboardData(text: _diagnosticSummary()),
                              );
                              ScaffoldMessenger.of(context).showSnackBar(
                                const SnackBar(content: Text('已复制内核诊断信息')),
                              );
                            },
                            icon: const Icon(Icons.copy_rounded, size: 15),
                            label: const Text('复制'),
                          ),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Text(
                        '内核运行：${status.coreRunning ? "已就绪" : "未启动"}\n'
                        '本地 API：${status.apiAddr}\n'
                        '本地代理：${status.proxyAddr}\n'
                        'TUN 状态：${status.tunRunning ? "运行中" : "已停止"}（活跃 ${status.activeConns} / 累计 ${status.totalConns}）\n'
                        '底层网络：${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : "检测中"}\n'
                        '悬浮窗：${widget.ctrl.overlayRunning ? "显示中" : "已关闭"} · 挂起断点：${widget.ctrl.pendingBreakpointCount}'
                        '${_storageStats != null ? "\n磁盘占用：${formatBytesCompact(_storageStats!.totalBytes)}（正文 ${formatBytesCompact(_storageStats!.bodiesBytes)} · 历史 ${formatBytesCompact(_storageStats!.historyBytes)}）" : ""}',
                        style: TextStyle(
                          fontSize: 12,
                          height: 1.55,
                          fontFamily: 'monospace',
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),
              Card(
                child: ListTile(
                  leading: Icon(Icons.info_outline_rounded, color: accent),
                  title: const Text('关于 Qing 抓包工具'),
                  subtitle: const Text('版本 v$_appVersion · 内置 Go MITM 引擎'),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => _showAboutDialog(context),
                ),
              ),
            ],
          ),
        );
      },
    );
  }

  Widget _buildPermissionRow({
    required BuildContext context,
    required IconData icon,
    required Color iconColor,
    required String title,
    required Widget statusBadge,
    required String subtitle,
    required List<Widget> actions,
  }) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(icon, color: iconColor, size: 22),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              statusBadge,
            ],
          ),
          const SizedBox(height: 4),
          Padding(
            padding: const EdgeInsets.only(left: 32),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  subtitle,
                  style: TextStyle(
                    fontSize: 12,
                    height: 1.4,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                if (actions.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 8,
                    runSpacing: 6,
                    children: actions,
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}
