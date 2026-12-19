import 'package:flutter/material.dart';
import '../../core/native_bridge.dart';
import '../../state/capture_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';

/// 二级设置页：状态栏快捷磁贴、悬浮窗与系统保活/通知权限。
class SystemPermissionsSettingsPage extends StatefulWidget {
  final CaptureController ctrl;

  const SystemPermissionsSettingsPage({
    super.key,
    required this.ctrl,
  });

  @override
  State<SystemPermissionsSettingsPage> createState() =>
      _SystemPermissionsSettingsPageState();
}

class _SystemPermissionsSettingsPageState
    extends State<SystemPermissionsSettingsPage> {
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

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final ctrl = widget.ctrl;

        return Scaffold(
          appBar: AppBar(title: const Text('快捷方式与系统权限')),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              // 1. 快捷控制入口
              SettingsSectionCard(
                title: '快捷控制入口',
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            SettingsIconBox(
                              color: accent,
                              icon: Icons.dashboard_customize_rounded,
                              size: 34,
                              iconSize: 18,
                            ),
                            const SizedBox(width: 10),
                            const Expanded(
                              child: Text(
                                '状态栏快捷磁贴',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          '下拉手机通知栏即可一键开关抓包，副标题实时显示单体或协同状态，长按磁贴可快速进入 App。',
                          style: TextStyle(
                            fontSize: 12,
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
                            icon: const Icon(
                              Icons.add_to_home_screen_rounded,
                              size: 18,
                            ),
                            label: const Text(
                              '添加「Qing 抓包」到状态栏磁贴',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontWeight: FontWeight.w700),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                  SwitchListTile(
                    contentPadding:
                        const EdgeInsets.symmetric(horizontal: 14, vertical: 2),
                    secondary: SettingsIconBox(
                      color: const Color(0xFF10B981),
                      icon: Icons.picture_in_picture_alt_rounded,
                      size: 34,
                      iconSize: 18,
                    ),
                    title: const Text(
                      '可拖拽抓包悬浮窗',
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    subtitle: Text(
                      ctrl.overlayGranted
                          ? (ctrl.overlayRunning
                              ? '运行中 · 支持实时计数、展开预览与断点红点闪烁'
                              : '已授权 · 按需开启')
                          : '按需申请「显示在其他应用上层」权限',
                      style: const TextStyle(fontSize: 12),
                    ),
                    value: ctrl.overlayRunning,
                    onChanged: _toggleOverlay,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 后台保活与通知权限
              SettingsSectionCard(
                title: '后台保活与通知权限',
                children: [
                  SettingsPermissionRow(
                    icon: ctrl.batteryOptEffectivelyOk
                        ? Icons.verified_rounded
                        : Icons.battery_saver_rounded,
                    iconColor: ctrl.batteryOptEffectivelyOk
                        ? const Color(0xFF16A34A)
                        : (ctrl.batteryBackgroundRestricted
                            ? const Color(0xFFDC2626)
                            : const Color(0xFFD97706)),
                    title: '后台防断连（忽略电池优化）',
                    statusBadge: ctrl.batteryOptIgnored
                        ? const QingBadgeTag(
                            text: '已开启',
                            color: Color(0xFF16A34A),
                          )
                        : (ctrl.batteryOptDismissed &&
                                !ctrl.batteryBackgroundRestricted
                            ? const QingBadgeTag(
                                text: '已确认',
                                color: Color(0xFF16A34A),
                              )
                            : const QingBadgeTag(
                                text: '待配置',
                                color: Color(0xFFD97706),
                              )),
                    subtitle: ctrl.batteryOptIgnored
                        ? '已加入系统免优化白名单 · 息屏与切应用不易断连'
                        : (ctrl.batteryBackgroundRestricted
                            ? '系统已限制后台运行，请解除后台限制并加入免优化白名单'
                            : (ctrl.batteryOptDismissed
                                ? '已手动确认系统省电放行（部分定制 ROM 不回写标准白名单）'
                                : '未在系统 Doze 白名单中；若已在系统耗电管理设为无限制可点「已开启」')),
                    actions: ctrl.batteryOptIgnored
                        ? const []
                        : (ctrl.batteryOptDismissed &&
                                !ctrl.batteryBackgroundRestricted
                            ? [
                                TextButton(
                                  style: TextButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: () =>
                                      ctrl.setBatteryOptDismissed(false),
                                  child: const Text('恢复提醒'),
                                ),
                              ]
                            : [
                                FilledButton.tonal(
                                  style: FilledButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: () =>
                                      ctrl.requestIgnoreBatteryOptimizations(),
                                  child: const Text('去设置'),
                                ),
                                if (!ctrl.batteryBackgroundRestricted)
                                  OutlinedButton(
                                    style: OutlinedButton.styleFrom(
                                      visualDensity: VisualDensity.compact,
                                    ),
                                    onPressed: () =>
                                        ctrl.setBatteryOptDismissed(true),
                                    child: const Text('已开启'),
                                  ),
                              ]),
                  ),
                  SettingsPermissionRow(
                    icon: ctrl.notificationGranted
                        ? Icons.notifications_active_rounded
                        : Icons.notifications_off_rounded,
                    iconColor: ctrl.notificationGranted
                        ? const Color(0xFF16A34A)
                        : const Color(0xFFD97706),
                    title: '前台状态与断点通知权限',
                    statusBadge: QingBadgeTag(
                      text: ctrl.notificationGranted ? '已开启' : '未开启',
                      color: ctrl.notificationGranted
                          ? const Color(0xFF16A34A)
                          : const Color(0xFFD97706),
                    ),
                    subtitle: ctrl.notificationGranted
                        ? '抓包常驻提醒、断点快捷放行与断流告警正常'
                        : '未授权通知，后台断点放行与协同断流提醒将被系统静默拦截',
                    actions: ctrl.notificationGranted
                        ? const []
                        : [
                            FilledButton.tonal(
                              style: FilledButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: () => ctrl.openNotificationSettings(),
                              child: const Text('去开启通知'),
                            ),
                          ],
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
