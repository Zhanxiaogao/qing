import 'package:flutter/material.dart';
import '../../widgets/qing_ui_kit.dart';

/// 设置页统一柔和彩色圆角图标框（与工具页视觉语言保持一致）。
class SettingsIconBox extends StatelessWidget {
  final Color color;
  final IconData icon;
  final double size;
  final double iconSize;

  const SettingsIconBox({
    super.key,
    required this.color,
    required this.icon,
    this.size = 38,
    this.iconSize = 20,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Icon(icon, color: color, size: iconSize),
    );
  }
}

/// 设置页分组卡片：自动渲染分区标题、卡片容器与子项间的细腻分割线。
class SettingsSectionCard extends StatelessWidget {
  final String title;
  final Widget? headerTrailing;
  final List<Widget> children;
  final double dividerIndent;
  final double dividerEndIndent;

  const SettingsSectionCard({
    super.key,
    required this.title,
    this.headerTrailing,
    required this.children,
    this.dividerIndent = 0,
    this.dividerEndIndent = 14,
  });

  @override
  Widget build(BuildContext context) {
    final separated = <Widget>[];
    for (var i = 0; i < children.length; i++) {
      if (i > 0) {
        separated.add(
          Divider(
            height: 1,
            indent: dividerIndent,
            endIndent: dividerEndIndent,
          ),
        );
      }
      separated.add(children[i]);
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(left: 2),
          child: QingSectionHeader(
            title: title,
            trailing: headerTrailing,
          ),
        ),
        const SizedBox(height: 8),
        Card(
          clipBehavior: Clip.antiAlias,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: separated,
          ),
        ),
      ],
    );
  }
}

/// 一级设置目录统一导航入口行。
class SettingsNavTile extends StatelessWidget {
  final Color iconColor;
  final IconData icon;
  final String title;
  final Widget? titleBadge;
  final String subtitle;
  final Widget? trailingExtra;
  final VoidCallback? onTap;
  final bool enabled;

  const SettingsNavTile({
    super.key,
    required this.iconColor,
    required this.icon,
    required this.title,
    this.titleBadge,
    required this.subtitle,
    this.trailingExtra,
    this.onTap,
    this.enabled = true,
  });

  @override
  Widget build(BuildContext context) {
    final effectiveColor =
        enabled ? iconColor : Theme.of(context).colorScheme.outline;
    final chevronColor = Theme.of(context).colorScheme.onSurfaceVariant;

    return ListTile(
      enabled: enabled,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 3),
      minLeadingWidth: 38,
      horizontalTitleGap: 12,
      leading: SettingsIconBox(color: effectiveColor, icon: icon),
      title: Row(
        children: [
          Flexible(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 14.5,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
          if (titleBadge != null) ...[
            const SizedBox(width: 8),
            titleBadge!,
          ],
        ],
      ),
      subtitle: Text(
        subtitle,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(fontSize: 12),
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (trailingExtra != null) ...[
            trailingExtra!,
            const SizedBox(width: 4),
          ],
          Icon(
            Icons.chevron_right_rounded,
            size: 20,
            color: chevronColor,
          ),
        ],
      ),
      onTap: enabled ? onTap : null,
    );
  }
}

/// 顶部轻量状态提醒条（用于权限待配置提醒、内核未启动提示等）。
class SettingsNoticeBanner extends StatelessWidget {
  final Color color;
  final IconData icon;
  final String title;
  final String subtitle;
  final String? actionLabel;
  final VoidCallback? onTap;

  const SettingsNoticeBanner({
    super.key,
    required this.color,
    required this.icon,
    required this.title,
    required this.subtitle,
    this.actionLabel,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final bgAlpha = isDark ? 0.14 : 0.10;
    final borderAlpha = isDark ? 0.38 : 0.30;

    final content = Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.16),
              borderRadius: BorderRadius.circular(10),
            ),
            child: Icon(icon, color: color, size: 19),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 13.5,
                    fontWeight: FontWeight.w700,
                    color: theme.colorScheme.onSurface,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  subtitle,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 12,
                    height: 1.35,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          if (onTap != null) ...[
            const SizedBox(width: 8),
            if (actionLabel != null && actionLabel!.isNotEmpty)
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                decoration: BoxDecoration(
                  color: color.withValues(alpha: 0.16),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Text(
                  actionLabel!,
                  maxLines: 1,
                  style: TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w700,
                    color: color,
                  ),
                ),
              )
            else
              Icon(Icons.chevron_right_rounded, size: 20, color: color),
          ],
        ],
      ),
    );

    return Card(
      color: color.withValues(alpha: bgAlpha),
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: color.withValues(alpha: borderAlpha)),
      ),
      child: onTap != null
          ? InkWell(onTap: onTap, child: content)
          : content,
    );
  }
}

/// 诊断信息结构化键值行（窄屏自动换行不溢出）。
class SettingsKeyValueRow extends StatelessWidget {
  final String label;
  final String value;
  final bool mono;
  final Color? valueColor;
  final EdgeInsetsGeometry padding;

  const SettingsKeyValueRow({
    super.key,
    required this.label,
    required this.value,
    this.mono = false,
    this.valueColor,
    this.padding = const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: padding,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ConstrainedBox(
            constraints: const BoxConstraints(minWidth: 76, maxWidth: 110),
            child: Text(
              label,
              style: TextStyle(
                fontSize: 12.5,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              value,
              textAlign: TextAlign.right,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.35,
                fontWeight: FontWeight.w600,
                fontFamily: mono ? 'monospace' : null,
                color: valueColor ?? theme.colorScheme.onSurface,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// 权限配置行（垂直排版 + Wrap 操作按钮，确保 360dp 窄屏零溢出）。
class SettingsPermissionRow extends StatelessWidget {
  final IconData icon;
  final Color iconColor;
  final String title;
  final Widget statusBadge;
  final String subtitle;
  final List<Widget> actions;

  const SettingsPermissionRow({
    super.key,
    required this.icon,
    required this.iconColor,
    required this.title,
    required this.statusBadge,
    required this.subtitle,
    this.actions = const [],
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              SettingsIconBox(
                color: iconColor,
                icon: icon,
                size: 34,
                iconSize: 18,
              ),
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
          const SizedBox(height: 6),
          Padding(
            padding: const EdgeInsets.only(left: 44),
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
