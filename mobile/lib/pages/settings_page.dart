import 'dart:io';
import 'package:flutter/material.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import 'app_filter_page.dart';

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
  late final TextEditingController _dnsCtrl;
  late final TextEditingController _upstreamCtrl;

  @override
  void initState() {
    super.initState();
    _dnsCtrl = TextEditingController(text: widget.ctrl.prefs.dnsServer);
    _upstreamCtrl = TextEditingController(text: widget.ctrl.prefs.upstreamProxy);
  }

  @override
  void dispose() {
    _dnsCtrl.dispose();
    _upstreamCtrl.dispose();
    super.dispose();
  }

  Future<void> _addQuickTile() async {
    final res = await NativeBridge.requestAddTile();
    if (!mounted) return;
    final msg = res['supported'] == true
        ? '已弹出系统添加确认（若未弹出可下拉状态栏手动编辑添加「Qing 抓包」）'
        : (res['message'] as String?) ?? '请下拉状态栏编辑并拖入「Qing 抓包」磁贴';
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _toggleOverlay(bool target) async {
    final res = await widget.ctrl.setOverlayEnabled(target);
    if (!mounted) return;
    if (res['ok'] != true) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text((res['error'] as String?) ?? '请先在系统设置开启悬浮窗权限'),
        ),
      );
    }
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
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 108),
            children: [
              // 1. 状态栏快捷磁贴 & 系统悬浮窗
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.dashboard_customize_rounded,
                              color: accent, size: 22),
                          const SizedBox(width: 8),
                          const Text(
                            '状态栏下拉快捷磁贴',
                            style: TextStyle(
                                fontSize: 15, fontWeight: FontWeight.w700),
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(
                        '下拉手机通知栏即可一键开关抓包，副标题实时显示「单体抓包中」或「协同: 桌面端名称」，长按磁贴可快速进入 App 切换模式。',
                        style: TextStyle(
                          fontSize: 12.5,
                          height: 1.45,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 12),
                      SizedBox(
                        width: double.infinity,
                        child: FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: accent,
                            foregroundColor: inkOnAccent(accent),
                          ),
                          onPressed: _addQuickTile,
                          icon: const Icon(Icons.add_to_home_screen_rounded),
                          label: const Text(
                            '一键添加「Qing 抓包」磁贴到状态栏',
                            style: TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
                      const SizedBox(height: 12),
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
                        ),
                        value: widget.ctrl.overlayRunning,
                        onChanged: _toggleOverlay,
                      ),
                      const Divider(),
                      ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: Icon(
                          widget.ctrl.batteryOptEffectivelyOk
                              ? Icons.verified_rounded
                              : Icons.battery_saver_rounded,
                          color: widget.ctrl.batteryOptEffectivelyOk
                              ? const Color(0xFF16A34A)
                              : (widget.ctrl.batteryBackgroundRestricted
                                  ? const Color(0xFFDC2626)
                                  : const Color(0xFFD97706)),
                        ),
                        title: const Text('后台防断连（忽略电池优化）'),
                        subtitle: Text(
                          widget.ctrl.batteryOptIgnored
                              ? '已加入系统免优化白名单 · 息屏与切应用不易断连'
                              : (widget.ctrl.batteryBackgroundRestricted
                                  ? '系统已限制后台运行，请解除后台限制并加入免优化白名单'
                                  : (widget.ctrl.batteryOptDismissed
                                      ? '已手动确认系统省电放行（部分定制 ROM 不回写标准白名单）'
                                      : '当前未在系统 Doze 白名单中，点击去设置；若已在手机耗电管理设为无限制可点「已开启」')),
                        ),
                        trailing: widget.ctrl.batteryOptIgnored
                            ? const Text(
                                '已开启',
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w600,
                                  color: Color(0xFF16A34A),
                                ),
                              )
                            : (widget.ctrl.batteryOptDismissed &&
                                    !widget.ctrl.batteryBackgroundRestricted
                                ? TextButton(
                                    onPressed: () => widget.ctrl
                                        .setBatteryOptDismissed(false),
                                    child: const Text('恢复提醒'),
                                  )
                                : Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      if (!widget
                                          .ctrl.batteryBackgroundRestricted)
                                        TextButton(
                                          onPressed: () => widget.ctrl
                                              .setBatteryOptDismissed(true),
                                          child: const Text('已开启'),
                                        ),
                                      FilledButton.tonal(
                                        onPressed: () => widget.ctrl
                                            .requestIgnoreBatteryOptimizations(),
                                        child: const Text('去设置'),
                                      ),
                                    ],
                                  )),
                      ),
                      const Divider(),
                      ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: Icon(
                          widget.ctrl.notificationGranted
                              ? Icons.notifications_active_rounded
                              : Icons.notifications_off_rounded,
                          color: widget.ctrl.notificationGranted
                              ? const Color(0xFF16A34A)
                              : const Color(0xFFD97706),
                        ),
                        title: const Text('前台状态与断点通知权限'),
                        subtitle: Text(
                          widget.ctrl.notificationGranted
                              ? '已开启 · 抓包常驻提醒、断点快捷放行与断流告警正常'
                              : '未授权通知，后台断点放行与协同断流提醒将被系统静默拦截',
                        ),
                        trailing: widget.ctrl.notificationGranted
                            ? const Text(
                                '已开启',
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w600,
                                  color: Color(0xFF16A34A),
                                ),
                              )
                            : FilledButton.tonal(
                                onPressed: () =>
                                    widget.ctrl.openNotificationSettings(),
                                child: const Text('去开启'),
                              ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 14),

              // 2. 主题外观 & 16 色强调色板（默认 #FCB334 琥珀黄）
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        '主题与强调色',
                        style: TextStyle(
                            fontSize: 15, fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 10),
                      SegmentedButton<ThemeMode>(
                        segments: const [
                          ButtonSegment(
                            value: ThemeMode.system,
                            label: Text('跟随系统'),
                          ),
                          ButtonSegment(
                            value: ThemeMode.light,
                            label: Text('浅色'),
                          ),
                          ButtonSegment(
                            value: ThemeMode.dark,
                            label: Text('深色'),
                          ),
                        ],
                        selected: {widget.themeCtrl.themeMode},
                        onSelectionChanged: (s) =>
                            widget.themeCtrl.setThemeMode(s.first),
                      ),
                      const SizedBox(height: 14),
                      Text(
                        '强调色（默认与桌面端一致为琥珀黄 #FCB334）',
                        style: TextStyle(
                          fontSize: 12.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 10),
                      Wrap(
                        spacing: 10,
                        runSpacing: 10,
                        children: kQingAccents.map((sw) {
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
                                            color:
                                                sw.color.withValues(alpha: 0.45),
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
                        }).toList(),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 14),

              // 3. 抓包与网络引擎配置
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
                      padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
                      child: Column(
                        children: [
                          Row(
                            children: [
                              Expanded(
                                child: TextField(
                                  controller: _dnsCtrl,
                                  decoration: const InputDecoration(
                                    labelText: '上游 DNS 服务器',
                                    hintText: '223.5.5.5',
                                    isDense: true,
                                    border: OutlineInputBorder(),
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                              FilledButton.tonal(
                                onPressed: () async {
                                  final messenger =
                                      ScaffoldMessenger.of(context);
                                  final dns = _dnsCtrl.text.trim();
                                  if (dns.isNotEmpty &&
                                      InternetAddress.tryParse(dns) == null) {
                                    messenger.showSnackBar(
                                      const SnackBar(
                                        content: Text('DNS 地址格式无效，请输入合法的 IPv4/IPv6 地址'),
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
                          Row(
                            children: [
                              Expanded(
                                child: TextField(
                                  controller: _upstreamCtrl,
                                  decoration: const InputDecoration(
                                    labelText: '单体模式上游代理（可选，HTTP/SOCKS5）',
                                    hintText: '留空直连，例 http://192.168.1.5:7890',
                                    isDense: true,
                                    border: OutlineInputBorder(),
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                              FilledButton.tonal(
                                onPressed: () async {
                                  final messenger =
                                      ScaffoldMessenger.of(context);
                                  await widget.ctrl.updatePrefs({
                                    'upstreamProxy': _upstreamCtrl.text.trim(),
                                  });
                                  if (!mounted) return;
                                  messenger.showSnackBar(
                                    const SnackBar(
                                        content: Text('已保存上游代理设置')),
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
              const SizedBox(height: 14),

              // 4. 嵌入式 Go 内核状态诊断
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'Qing 内核引擎状态',
                        style: TextStyle(
                            fontSize: 13.5, fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        '内核运行：${status.coreRunning ? "已就绪" : "未启动"}\n'
                        '本地 API：${status.apiAddr}\n'
                        '本地代理：${status.proxyAddr}\n'
                        'TUN 状态：${status.tunRunning ? "运行中" : "已停止"}（活跃 ${status.activeConns} / 累计 ${status.totalConns}）\n'
                        '底层网络：${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : "检测中"}\n'
                        '悬浮窗：${widget.ctrl.overlayRunning ? "显示中" : "已关闭"} · 挂起断点：${widget.ctrl.pendingBreakpointCount}',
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
            ],
          ),
        );
      },
    );
  }
}
