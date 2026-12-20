import 'package:flutter/material.dart';
import '../../core/native_bridge.dart';
import '../../state/capture_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';
import '../../l10n/generated/app_localizations.dart';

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
        ? AppLocalizations.of(context)!.permissionsTileReqSent
        : (res['message'] as String?) ?? AppLocalizations.of(context)!.permissionsTileManualFallback;
    messenger.showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _toggleOverlay(bool target) async {
    final messenger = ScaffoldMessenger.of(context);
    final res = await widget.ctrl.setOverlayEnabled(target);
    if (!mounted) return;
    if (res['ok'] != true) {
      messenger.showSnackBar(
        SnackBar(
          content: Text((res['error'] as String?) ?? AppLocalizations.of(context)!.permissionsOverlayNeedGrant),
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
          appBar: AppBar(title: Text(AppLocalizations.of(context)!.permissionsTitle)),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              // 1. 快捷控制入口
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.permissionsSecShortcuts,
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
                            Expanded(
                              child: Text(
                                AppLocalizations.of(context)!.permissionsTileTitle,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          AppLocalizations.of(context)!.permissionsTileDesc,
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
                            label: Text(
                              AppLocalizations.of(context)!.permissionsTileAddBtn,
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
                    title: Text(
                      AppLocalizations.of(context)!.permissionsOverlayTitle,
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    subtitle: Text(
                      ctrl.overlayGranted
                          ? (ctrl.overlayRunning
                              ? AppLocalizations.of(context)!.permissionsOverlaySubRunning
                              : AppLocalizations.of(context)!.permissionsOverlaySubGranted)
                          : AppLocalizations.of(context)!.permissionsOverlaySubNeed,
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
                title: AppLocalizations.of(context)!.permissionsSecBg,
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
                    title: AppLocalizations.of(context)!.permissionsBatteryTitle,
                    statusBadge: ctrl.batteryOptIgnored
                        ? QingBadgeTag(
                            text: AppLocalizations.of(context)!.commonEnabled,
                            color: const Color(0xFF16A34A),
                          )
                        : (ctrl.batteryOptDismissed &&
                                !ctrl.batteryBackgroundRestricted
                            ? QingBadgeTag(
                                text: AppLocalizations.of(context)!.permissionsConfirmed,
                                color: const Color(0xFF16A34A),
                              )
                            : QingBadgeTag(
                                text: AppLocalizations.of(context)!.settingsPendingConfig,
                                color: const Color(0xFFD97706),
                              )),
                    subtitle: ctrl.batteryOptIgnored
                        ? AppLocalizations.of(context)!.permissionsBatterySubWhitelist
                        : (ctrl.batteryBackgroundRestricted
                            ? AppLocalizations.of(context)!.permissionsBatterySubRestricted
                            : (ctrl.batteryOptDismissed
                                ? AppLocalizations.of(context)!.permissionsBatterySubManual
                                : AppLocalizations.of(context)!.permissionsBatterySubMissing)),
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
                                  child: Text(AppLocalizations.of(context)!.permissionsRestoreReminder),
                                ),
                              ]
                            : [
                                FilledButton.tonal(
                                  style: FilledButton.styleFrom(
                                    visualDensity: VisualDensity.compact,
                                  ),
                                  onPressed: () =>
                                      ctrl.requestIgnoreBatteryOptimizations(),
                                  child: Text(AppLocalizations.of(context)!.permissionsGoSettings),
                                ),
                                if (!ctrl.batteryBackgroundRestricted)
                                  OutlinedButton(
                                    style: OutlinedButton.styleFrom(
                                      visualDensity: VisualDensity.compact,
                                    ),
                                    onPressed: () =>
                                        ctrl.setBatteryOptDismissed(true),
                                    child: Text(AppLocalizations.of(context)!.commonEnabled),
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
                    title: AppLocalizations.of(context)!.permissionsNotifTitle,
                    statusBadge: QingBadgeTag(
                      text: ctrl.notificationGranted ? AppLocalizations.of(context)!.commonEnabled : AppLocalizations.of(context)!.commonDisabled,
                      color: ctrl.notificationGranted
                          ? const Color(0xFF16A34A)
                          : const Color(0xFFD97706),
                    ),
                    subtitle: ctrl.notificationGranted
                        ? AppLocalizations.of(context)!.permissionsNotifSubOn
                        : AppLocalizations.of(context)!.permissionsNotifSubOff,
                    actions: ctrl.notificationGranted
                        ? const []
                        : [
                            FilledButton.tonal(
                              style: FilledButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                              ),
                              onPressed: () => ctrl.openNotificationSettings(),
                              child: Text(AppLocalizations.of(context)!.permissionsNotifEnableBtn),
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
