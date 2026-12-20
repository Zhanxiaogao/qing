import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../theme/qing_theme.dart';

class GlassNavItem {
  final IconData icon;
  final IconData selectedIcon;
  final String label;
  final int badgeCount;
  final bool showDot;

  const GlassNavItem({
    required this.icon,
    required this.selectedIcon,
    required this.label,
    this.badgeCount = 0,
    this.showDot = false,
  });
}

/// 悬浮胶囊式毛玻璃动态底部导航栏：
/// - 圆角悬浮 + BackdropFilter 实时磨砂模糊 + 玻璃内高光描边；
/// - 选中项采用液态滑动玻璃胶囊指示器 + 轻触弹性缩放与微触觉反馈。
class GlassFloatingNavBar extends StatelessWidget {
  final int selectedIndex;
  final List<GlassNavItem> items;
  final ValueChanged<int> onSelected;

  const GlassFloatingNavBar({
    super.key,
    required this.selectedIndex,
    required this.items,
    required this.onSelected,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final accent = theme.colorScheme.primary;
    final bottomInset = MediaQuery.viewPaddingOf(context).bottom;

    final glassBg = isDark
        ? const Color(0xFF1A1E28).withValues(alpha: 0.72)
        : Colors.white.withValues(alpha: 0.76);
    final borderColor = isDark
        ? Colors.white.withValues(alpha: 0.14)
        : Colors.white.withValues(alpha: 0.85);
    final outerHairline = isDark
        ? Colors.black.withValues(alpha: 0.35)
        : Colors.black.withValues(alpha: 0.06);

    final pillColor = isDark
        ? accent.withValues(alpha: 0.24)
        : accent.withValues(alpha: 0.20);
    final pillBorder = accent.withValues(alpha: isDark ? 0.42 : 0.36);

    final activeFg = isDark
        ? readableAccentText(accent, Brightness.dark)
        : const Color(0xFF151820);
    final inactiveFg =
        isDark ? const Color(0xFF98A1B3) : const Color(0xFF667082);

    return Padding(
      padding: EdgeInsets.fromLTRB(14, 0, 14, bottomInset > 0 ? bottomInset + 6 : 12),
      child: RepaintBoundary(
        child: Container(
          height: 64,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(32),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: isDark ? 0.42 : 0.12),
                blurRadius: 24,
                spreadRadius: -4,
                offset: const Offset(0, 10),
              ),
              BoxShadow(
                color: outerHairline,
                blurRadius: 1,
                spreadRadius: 0.5,
              ),
            ],
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(32),
            child: BackdropFilter(
              filter: ImageFilter.blur(sigmaX: 22, sigmaY: 22),
              child: Container(
                padding: const EdgeInsets.all(5),
                decoration: BoxDecoration(
                  color: glassBg,
                  borderRadius: BorderRadius.circular(32),
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: isDark
                        ? [
                            Colors.white.withValues(alpha: 0.10),
                            Colors.white.withValues(alpha: 0.02),
                          ]
                        : [
                            Colors.white.withValues(alpha: 0.90),
                            Colors.white.withValues(alpha: 0.62),
                          ],
                  ),
                  border: Border.all(color: borderColor, width: 1.0),
                ),
                child: LayoutBuilder(
                  builder: (context, constraints) {
                    final count = items.length;
                    if (count == 0) return const SizedBox.shrink();
                    final safeIdx = selectedIndex.clamp(0, count - 1);
                    final slotWidth = constraints.maxWidth / count;
                    final alignX = count <= 1
                        ? 0.0
                        : -1.0 + (2.0 * safeIdx / (count - 1));

                    return Stack(
                      children: [
                        // 液态滑动毛玻璃高亮胶囊（使用 easeOutCubic 避免首尾 Tab 边缘过冲裁剪）
                        AnimatedAlign(
                          duration: const Duration(milliseconds: 260),
                          curve: Curves.easeOutCubic,
                          alignment: AlignmentDirectional(alignX, 0),
                          child: Container(
                            width: slotWidth,
                            height: double.infinity,
                            decoration: BoxDecoration(
                              borderRadius: BorderRadius.circular(27),
                              color: pillColor,
                              gradient: LinearGradient(
                                begin: Alignment.topLeft,
                                end: Alignment.bottomRight,
                                colors: [
                                  accent.withValues(alpha: isDark ? 0.32 : 0.28),
                                  accent.withValues(alpha: isDark ? 0.14 : 0.12),
                                ],
                              ),
                              border: Border.all(color: pillBorder, width: 0.9),
                              boxShadow: [
                                BoxShadow(
                                  color: accent.withValues(alpha: 0.18),
                                  blurRadius: 12,
                                  spreadRadius: -2,
                                ),
                              ],
                            ),
                          ),
                        ),
                        Row(
                          children: List.generate(count, (idx) {
                            final item = items[idx];
                            final selected = idx == safeIdx;
                            return Expanded(
                              child: GestureDetector(
                                behavior: HitTestBehavior.opaque,
                                onTap: () {
                                  if (idx != safeIdx) {
                                    HapticFeedback.selectionClick();
                                    onSelected(idx);
                                  }
                                },
                                child: AnimatedScale(
                                  scale: selected ? 1.04 : 0.96,
                                  duration: const Duration(milliseconds: 220),
                                  curve: Curves.easeOutCubic,
                                  child: Column(
                                    mainAxisAlignment: MainAxisAlignment.center,
                                    children: [
                                      Badge(
                                        isLabelVisible:
                                            item.badgeCount > 0 || item.showDot,
                                        label: item.badgeCount > 0
                                            ? Text(
                                                '${item.badgeCount}',
                                                style: const TextStyle(
                                                  fontSize: 10,
                                                ),
                                              )
                                            : null,
                                        backgroundColor: item.badgeCount > 0
                                            ? null
                                            : const Color(0xFFDC2626),
                                        child: AnimatedSwitcher(
                                          duration:
                                              const Duration(milliseconds: 180),
                                          transitionBuilder: (child, anim) =>
                                              ScaleTransition(
                                            scale: Tween(begin: 0.86, end: 1.0)
                                                .animate(anim),
                                            child: FadeTransition(
                                              opacity: anim,
                                              child: child,
                                            ),
                                          ),
                                          child: Icon(
                                            selected
                                                ? item.selectedIcon
                                                : item.icon,
                                            key: ValueKey(selected),
                                            size: 22,
                                            color: selected
                                                ? activeFg
                                                : inactiveFg,
                                          ),
                                        ),
                                      ),
                                      const SizedBox(height: 2),
                                      AnimatedDefaultTextStyle(
                                        duration:
                                            const Duration(milliseconds: 180),
                                        style: TextStyle(
                                          fontSize: 11,
                                          fontWeight: selected
                                              ? FontWeight.w700
                                              : FontWeight.w500,
                                          color: selected
                                              ? activeFg
                                              : inactiveFg,
                                        ),
                                        child: Text(
                                          item.label,
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ),
                            );
                          }),
                        ),
                      ],
                    );
                  },
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// 等宽、无勾选图标、切换零跳动的滑动胶囊分段 Tab（用于分应用抓包过滤等页面）。
class QingSegmentedTabs<T> extends StatelessWidget {
  final List<(T value, String label)> items;
  final T selected;
  final ValueChanged<T> onChanged;
  final Set<T> disabledValues;

  const QingSegmentedTabs({
    super.key,
    required this.items,
    required this.selected,
    required this.onChanged,
    this.disabledValues = const {},
  });

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final accent = theme.colorScheme.primary;
    final rawIdx = items.indexWhere((e) => e.$1 == selected);
    final selectedIdx = (rawIdx < 0 ? 0 : rawIdx).clamp(0, items.length - 1);
    final alignX = items.length <= 1
        ? 0.0
        : -1.0 + (2.0 * selectedIdx / (items.length - 1));

    return Container(
      height: 40,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest
            .withValues(alpha: isDark ? 0.72 : 0.85),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: isDark
              ? Colors.white.withValues(alpha: 0.08)
              : Colors.black.withValues(alpha: 0.06),
        ),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final slotWidth = constraints.maxWidth / items.length;
          return Stack(
            children: [
              AnimatedAlign(
                duration: const Duration(milliseconds: 240),
                curve: Curves.easeOutCubic,
                alignment: AlignmentDirectional(alignX, 0),
                child: Container(
                  width: slotWidth,
                  height: double.infinity,
                  decoration: BoxDecoration(
                    color: accent,
                    borderRadius: BorderRadius.circular(9.5),
                    boxShadow: [
                      BoxShadow(
                        color: accent.withValues(alpha: 0.28),
                        blurRadius: 8,
                        offset: const Offset(0, 2),
                      ),
                    ],
                  ),
                ),
              ),
              Row(
                children: items.map((entry) {
                  final isSel = entry.$1 == selected;
                  final isDisabled = disabledValues.contains(entry.$1);
                  final fg = isSel
                      ? (accent.computeLuminance() > 0.42
                          ? const Color(0xFF1A1610)
                          : Colors.white)
                      : isDisabled
                          ? theme.colorScheme.onSurfaceVariant
                              .withValues(alpha: 0.38)
                          : theme.colorScheme.onSurfaceVariant;
                  return Expanded(
                    child: GestureDetector(
                      behavior: HitTestBehavior.opaque,
                      onTap: isDisabled
                          ? null
                          : () {
                              if (!isSel) {
                                HapticFeedback.selectionClick();
                                onChanged(entry.$1);
                              }
                            },
                      child: Center(
                        child: AnimatedDefaultTextStyle(
                          duration: const Duration(milliseconds: 180),
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight:
                                isSel ? FontWeight.w700 : FontWeight.w500,
                            color: fg,
                          ),
                          child: Text(
                            entry.$2,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ),
                    ),
                  );
                }).toList(),
              ),
            ],
          );
        },
      ),
    );
  }
}

/// 统一平滑过渡的二级页面路由（右滑淡入 + 丝滑缓动曲线）。
PageRoute<T> qingPageRoute<T>(Widget page) {
  return PageRouteBuilder<T>(
    transitionDuration: const Duration(milliseconds: 260),
    reverseTransitionDuration: const Duration(milliseconds: 220),
    pageBuilder: (context, animation, secondaryAnimation) => page,
    transitionsBuilder: (context, animation, secondaryAnimation, child) {
      final curved = CurvedAnimation(
        parent: animation,
        curve: Curves.easeOutCubic,
        reverseCurve: Curves.easeInCubic,
      );
      return FadeTransition(
        opacity: Tween<double>(begin: 0.82, end: 1.0).animate(curved),
        child: SlideTransition(
          position: Tween<Offset>(
            begin: const Offset(0.06, 0),
            end: Offset.zero,
          ).animate(curved),
          child: child,
        ),
      );
    },
  );
}
