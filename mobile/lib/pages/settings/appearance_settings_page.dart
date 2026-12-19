import 'package:flutter/material.dart';
import '../../core/native_bridge.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/glass_nav_bar.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';

/// 二级设置页：外观模式与强调色配置。
class AppearanceSettingsPage extends StatefulWidget {
  final ThemeController themeCtrl;

  const AppearanceSettingsPage({
    super.key,
    required this.themeCtrl,
  });

  @override
  State<AppearanceSettingsPage> createState() => _AppearanceSettingsPageState();
}

class _AppearanceSettingsPageState extends State<AppearanceSettingsPage> {
  String _accentName(String hex) {
    final norm = hex.toLowerCase();
    for (final sw in kQingAccents) {
      if (sw.hex == norm) return sw.name;
    }
    return '自定义';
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
            content: Row(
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

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.themeCtrl,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = widget.themeCtrl.accent;
        final accentHex = widget.themeCtrl.accentHex;
        final accentLabel = _accentName(accentHex);

        return Scaffold(
          appBar: AppBar(title: const Text('外观与主题')),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              // 1. 界面实时预览
              SettingsSectionCard(
                title: '实时预览',
                children: [
                  Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            const QingBadgeTag(
                              text: 'GET',
                              color: Color(0xFF10B981),
                              mono: true,
                            ),
                            const SizedBox(width: 6),
                            const QingBadgeTag(
                              text: '200',
                              color: Color(0xFF16A34A),
                              mono: true,
                            ),
                            const SizedBox(width: 6),
                            Flexible(
                              child: QingBadgeTag(
                                text: 'HTTPS',
                                color: accent,
                                filled: true,
                              ),
                            ),
                            const Spacer(),
                            Text(
                              '42 ms',
                              style: TextStyle(
                                fontSize: 11.5,
                                fontFamily: 'monospace',
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        Text(
                          'api.example.com/v2/profile',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                            fontFamily: 'monospace',
                            color: theme.colorScheme.onSurface,
                          ),
                        ),
                        const SizedBox(height: 12),
                        Row(
                          children: [
                            Expanded(
                              child: FilledButton.icon(
                                style: FilledButton.styleFrom(
                                  backgroundColor: accent,
                                  foregroundColor: inkOnAccent(accent),
                                  visualDensity: VisualDensity.compact,
                                ),
                                onPressed: () {},
                                icon: const Icon(Icons.play_arrow_rounded, size: 17),
                                label: const Text(
                                  '强调色按钮效果',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 外观模式
              SettingsSectionCard(
                title: '外观模式',
                children: [
                  Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        QingSegmentedTabs<ThemeMode>(
                          items: const [
                            (ThemeMode.system, '跟随系统'),
                            (ThemeMode.light, '浅色'),
                            (ThemeMode.dark, '深色'),
                          ],
                          selected: widget.themeCtrl.themeMode,
                          onChanged: widget.themeCtrl.setThemeMode,
                        ),
                        const SizedBox(height: 8),
                        Text(
                          '选择「跟随系统」时将自动同步 Android 深浅色模式。',
                          style: TextStyle(
                            fontSize: 12,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 主题强调色
              SettingsSectionCard(
                title: '主题强调色',
                headerTrailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 10,
                      height: 10,
                      decoration: BoxDecoration(
                        color: accent,
                        shape: BoxShape.circle,
                        border: Border.all(
                          color: theme.colorScheme.outlineVariant,
                          width: 0.8,
                        ),
                      ),
                    ),
                    const SizedBox(width: 6),
                    Text(
                      '$accentLabel ${accentHex.toUpperCase()}',
                      style: TextStyle(
                        fontSize: 11.5,
                        fontFamily: 'monospace',
                        fontWeight: FontWeight.w600,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
                children: [
                  Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '默认与桌面端一致为琥珀黄 #FCB334，切换后同步更新悬浮窗配色。',
                          style: TextStyle(
                            fontSize: 12,
                            height: 1.4,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 12),
                        Wrap(
                          spacing: 10,
                          runSpacing: 10,
                          children: [
                            ...kQingAccents.map((sw) {
                              final selected = accentHex == sw.hex;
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
                                    width: 36,
                                    height: 36,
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
                                  width: 36,
                                  height: 36,
                                  decoration: BoxDecoration(
                                    shape: BoxShape.circle,
                                    border: Border.all(
                                      color: theme.colorScheme.outlineVariant,
                                      width: 1.5,
                                    ),
                                  ),
                                  child: const Icon(Icons.colorize_rounded,
                                      size: 18),
                                ),
                              ),
                            ),
                          ],
                        ),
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
