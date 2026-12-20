import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/code_generator.dart';
import '../theme/qing_theme.dart';
import '../l10n/generated/app_localizations.dart';

/// 统一的圆角搜索框（内置前缀搜索图标 + 实时清空按钮 + 可选尾随操作按钮）。
class QingSearchField extends StatelessWidget {
  final TextEditingController controller;
  final FocusNode? focusNode;
  final String hintText;
  final ValueChanged<String> onChanged;
  final ValueChanged<String>? onSubmitted;
  final Widget? trailing;

  const QingSearchField({
    super.key,
    required this.controller,
    required this.hintText,
    required this.onChanged,
    this.focusNode,
    this.onSubmitted,
    this.trailing,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return ValueListenableBuilder<TextEditingValue>(
      valueListenable: controller,
      builder: (context, val, _) {
        return Row(
          children: [
            Expanded(
              child: TextField(
                controller: controller,
                focusNode: focusNode,
                onChanged: onChanged,
                onSubmitted: onSubmitted,
                textInputAction: TextInputAction.search,
                style: const TextStyle(fontSize: 13.5),
                decoration: InputDecoration(
                  hintText: hintText,
                  hintStyle: const TextStyle(fontSize: 13),
                  prefixIcon: const Icon(Icons.search_rounded, size: 19),
                  prefixIconConstraints: const BoxConstraints(
                    minWidth: 38,
                    minHeight: 38,
                  ),
                  suffixIcon: val.text.isNotEmpty
                      ? IconButton(
                          tooltip: AppLocalizations.of(context)!.commonClearSearch,
                          icon: const Icon(Icons.clear_rounded, size: 17),
                          onPressed: () {
                            controller.clear();
                            onChanged('');
                          },
                        )
                      : null,
                  filled: true,
                  fillColor: theme.colorScheme.surfaceContainerHighest
                      .withValues(alpha: 0.62),
                  isDense: true,
                  contentPadding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: BorderSide.none,
                  ),
                  enabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: BorderSide.none,
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: BorderSide(
                      color: theme.colorScheme.primary.withValues(alpha: 0.65),
                      width: 1.2,
                    ),
                  ),
                ),
              ),
            ),
            if (trailing != null) ...[
              const SizedBox(width: 6),
              trailing!,
            ],
          ],
        );
      },
    );
  }
}

/// 统一的水平文件夹筛选条（高对比 `inkOnAccent` 选中态 + 数量提示）。
class QingFolderBar extends StatelessWidget {
  final String selectedFolder; // '__ALL__' | '' | folderName
  final List<String> folders;
  final int totalCount;
  final int rootCount;
  final int Function(String folder) countOf;
  final ValueChanged<String> onSelected;
  final VoidCallback? onManageFolders;

  const QingFolderBar({
    super.key,
    required this.selectedFolder,
    required this.folders,
    required this.totalCount,
    required this.rootCount,
    required this.countOf,
    required this.onSelected,
    this.onManageFolders,
  });

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    Widget chip(String key, String label) {
      final sel = selectedFolder == key;
      return Padding(
        padding: const EdgeInsets.only(right: 6),
        child: ChoiceChip(
          label: Text(
            label,
            style: TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w600,
              color: sel ? inkOnAccent(accent) : null,
            ),
          ),
          selected: sel,
          selectedColor: accent,
          showCheckmark: false,
          chipAnimationStyle: kQingChipNoJumpAnimation,
          visualDensity: VisualDensity.compact,
          onSelected: (_) => onSelected(key),
        ),
      );
    }

    return SizedBox(
      height: 42,
      child: ListView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 3),
        children: [
          chip('__ALL__', AppLocalizations.of(context)!.commonAllCount(totalCount)),
          chip('', AppLocalizations.of(context)!.commonRootCount(rootCount)),
          for (final f in folders) chip(f, '$f (${countOf(f)})'),
          if (onManageFolders != null)
            ActionChip(
              avatar: const Icon(Icons.create_new_folder_outlined, size: 15),
              label: Text(AppLocalizations.of(context)!.commonManage, style: const TextStyle(fontSize: 12)),
              visualDensity: VisualDensity.compact,
              onPressed: onManageFolders,
            ),
        ],
      ),
    );
  }
}

/// 统一的紧凑标签徽章。
class QingBadgeTag extends StatelessWidget {
  final String text;
  final Color color;
  final bool mono;
  final bool filled;

  const QingBadgeTag({
    super.key,
    required this.text,
    required this.color,
    this.mono = false,
    this.filled = false,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 5.5, vertical: 1.5),
      decoration: BoxDecoration(
        color: filled ? color : color.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(5),
      ),
      child: Text(
        text,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          fontSize: 10.5,
          fontWeight: FontWeight.w700,
          fontFamily: mono ? 'monospace' : null,
          color: filled ? inkOnAccent(color) : color,
        ),
      ),
    );
  }
}

/// 统一分区标题（自动适配亮暗模式高对比强调色）。
class QingSectionHeader extends StatelessWidget {
  final String title;
  final Widget? trailing;

  const QingSectionHeader({
    super.key,
    required this.title,
    this.trailing,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final textCol = readableAccentText(
      theme.colorScheme.primary,
      theme.brightness,
    );
    return Row(
      children: [
        Expanded(
          child: Text(
            title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              fontSize: 13,
              fontWeight: FontWeight.w700,
              color: textCol,
            ),
          ),
        ),
        ?trailing,
      ],
    );
  }
}

/// 统一的居中空态引导组件。
class QingEmptyState extends StatelessWidget {
  final IconData icon;
  final String title;
  final String subtitle;
  final List<Widget> actions;
  final EdgeInsetsGeometry padding;

  const QingEmptyState({
    super.key,
    required this.icon,
    required this.title,
    required this.subtitle,
    this.actions = const [],
    this.padding = const EdgeInsets.fromLTRB(28, 24, 28, 96),
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Center(
      child: SingleChildScrollView(
        padding: padding,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              width: 60,
              height: 60,
              decoration: BoxDecoration(
                color: theme.colorScheme.primary.withValues(alpha: 0.12),
                shape: BoxShape.circle,
              ),
              child: Icon(
                icon,
                size: 30,
                color: readableAccentText(
                  theme.colorScheme.primary,
                  theme.brightness,
                ),
              ),
            ),
            const SizedBox(height: 14),
            Text(
              title,
              textAlign: TextAlign.center,
              style:
                  const TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              subtitle,
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.5,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            if (actions.isNotEmpty) ...[
              const SizedBox(height: 16),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                alignment: WrapAlignment.center,
                children: actions,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// 统一底部抽屉头部栏（防窄屏溢出）。
class QingSheetHeader extends StatelessWidget {
  final String title;
  final String? subtitle;
  final Widget? trailing;

  const QingSheetHeader({
    super.key,
    required this.title,
    this.subtitle,
    this.trailing,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (subtitle != null && subtitle!.isNotEmpty) ...[
                const SizedBox(height: 2),
                Text(
                  subtitle!,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 12,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
        ),
        if (trailing != null) ...[
          const SizedBox(width: 8),
          trailing!,
        ],
      ],
    );
  }
}

/// 统一多选底部批量操作栏。
class QingSelectionAction {
  final IconData icon;
  final String label;
  final VoidCallback? onTap;
  final Color? color;

  const QingSelectionAction({
    required this.icon,
    required this.label,
    required this.onTap,
    this.color,
  });
}

class QingSelectionBar extends StatelessWidget {
  final int selectedCount;
  final int totalCount;
  final VoidCallback onToggleSelectAll;
  final VoidCallback onExit;
  final List<QingSelectionAction> actions;

  const QingSelectionBar({
    super.key,
    required this.selectedCount,
    required this.totalCount,
    required this.onToggleSelectAll,
    required this.onExit,
    required this.actions,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final allSel = totalCount > 0 && selectedCount >= totalCount;
    return Material(
      elevation: 6,
      color: theme.colorScheme.surface,
      child: SafeArea(
        top: false,
        child: Container(
          decoration: BoxDecoration(
            border: Border(
              top: BorderSide(color: theme.dividerColor),
            ),
          ),
          padding: const EdgeInsets.fromLTRB(10, 6, 10, 6),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                children: [
                  TextButton.icon(
                    style: TextButton.styleFrom(
                      visualDensity: VisualDensity.compact,
                      padding: const EdgeInsets.symmetric(horizontal: 8),
                    ),
                    onPressed: totalCount > 0 ? onToggleSelectAll : null,
                    icon: Icon(
                      allSel
                          ? Icons.deselect_rounded
                          : Icons.select_all_rounded,
                      size: 18,
                    ),
                    label: Text(allSel ? AppLocalizations.of(context)!.commonDeselectAll : AppLocalizations.of(context)!.commonSelectAll),
                  ),
                  Text(
                    AppLocalizations.of(context)!.commonSelectedCount(selectedCount),
                    style: TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w600,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const Spacer(),
                  TextButton(
                    style: TextButton.styleFrom(
                      visualDensity: VisualDensity.compact,
                    ),
                    onPressed: onExit,
                    child: Text(AppLocalizations.of(context)!.commonDone),
                  ),
                ],
              ),
              SizedBox(
                height: 44,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  itemCount: actions.length,
                  separatorBuilder: (_, _) => const SizedBox(width: 6),
                  itemBuilder: (context, i) {
                    final a = actions[i];
                    final enabled = selectedCount > 0 && a.onTap != null;
                    final fg = a.color ?? theme.colorScheme.onSurface;
                    return OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: fg,
                        side: BorderSide(
                          color: (a.color ?? theme.colorScheme.outline)
                              .withValues(alpha: enabled ? 0.45 : 0.18),
                        ),
                        visualDensity: VisualDensity.compact,
                        padding: const EdgeInsets.symmetric(horizontal: 10),
                      ),
                      onPressed: enabled ? a.onTap : null,
                      icon: Icon(a.icon, size: 16),
                      label: Text(
                        a.label,
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 一行式会话高亮色选择器（6 色 + 划线 + 清除）。
class QingHighlightPicker extends StatelessWidget {
  final String current;
  final ValueChanged<String> onPick;

  const QingHighlightPicker({
    super.key,
    required this.current,
    required this.onPick,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final norm = current.trim().toLowerCase();
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        for (final opt in kFlowHighlightOptions)
          Tooltip(
            message: flowHighlightLabel(opt.value, AppLocalizations.of(context)),
            child: InkWell(
              borderRadius: BorderRadius.circular(18),
              onTap: () => onPick(norm == opt.value ? '' : opt.value),
              child: Container(
                width: 32,
                height: 32,
                decoration: BoxDecoration(
                  color: opt.isStrike
                      ? theme.colorScheme.surfaceContainerHighest
                      : opt.colorFor(theme.brightness),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: norm == opt.value
                        ? theme.colorScheme.onSurface
                        : Colors.transparent,
                    width: 2.2,
                  ),
                ),
                child: opt.isStrike
                    ? Icon(
                        Icons.strikethrough_s_rounded,
                        size: 16,
                        color: opt.colorFor(theme.brightness),
                      )
                    : (norm == opt.value
                        ? Icon(
                            Icons.check_rounded,
                            size: 16,
                            color: inkOnAccent(opt.colorFor(theme.brightness)),
                          )
                        : null),
              ),
            ),
          ),
        if (norm.isNotEmpty)
          ActionChip(
            label: Text(AppLocalizations.of(context)!.commonClear, style: const TextStyle(fontSize: 11.5)),
            visualDensity: VisualDensity.compact,
            onPressed: () => onPick(''),
          ),
      ],
    );
  }
}

/// 多语言代码生成底部弹窗（全量对齐桌面端 21 种语言目标，支持按语言分组与搜索）。
Future<void> showCodeGenSheet(
  BuildContext context, {
  required String method,
  required String url,
  required List<List<String>> headers,
  String body = '',
}) async {
  var selected = CodeGenTarget.curl;
  var groupFilter = '__ALL__';
  var copied = false;
  final groups = <String>[
    '__ALL__',
    ...{for (final t in CodeGenTarget.values) t.group},
  ];
  await showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (ctx) {
      return StatefulBuilder(
        builder: (ctx, setSheetState) {
          final theme = Theme.of(ctx);
          final accent = theme.colorScheme.primary;
          final filteredTargets = groupFilter == '__ALL__'
              ? CodeGenTarget.values
              : CodeGenTarget.values
                  .where((t) => t.group == groupFilter)
                  .toList();
          if (!filteredTargets.contains(selected) &&
              filteredTargets.isNotEmpty) {
            selected = filteredTargets.first;
          }
          final code = generateRequestCode(
            target: selected,
            method: method,
            url: url,
            headers: headers,
            body: body,
          );
          return DraggableScrollableSheet(
            expand: false,
            initialChildSize: 0.82,
            minChildSize: 0.48,
            maxChildSize: 0.94,
            builder: (ctx, scrollCtrl) {
              return Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    QingSheetHeader(
                      title: AppLocalizations.of(ctx)!.uiKitCodeGenTitle(CodeGenTarget.values.length),
                      subtitle: '$method $url',
                      trailing: FilledButton.icon(
                        style: FilledButton.styleFrom(
                          backgroundColor: accent,
                          foregroundColor: inkOnAccent(accent),
                          visualDensity: VisualDensity.compact,
                        ),
                        onPressed: () {
                          Clipboard.setData(ClipboardData(text: code));
                          setSheetState(() => copied = true);
                          Future<void>.delayed(
                            const Duration(milliseconds: 1200),
                            () {
                              if (ctx.mounted) {
                                setSheetState(() => copied = false);
                              }
                            },
                          );
                        },
                        icon: Icon(
                          copied ? Icons.check_rounded : Icons.copy_rounded,
                          size: 16,
                        ),
                        label: Text(copied ? AppLocalizations.of(ctx)!.commonCopied : AppLocalizations.of(ctx)!.commonCopy),
                      ),
                    ),
                    const SizedBox(height: 8),
                    SizedBox(
                      height: 40,
                      child: ListView.separated(
                        scrollDirection: Axis.horizontal,
                        itemCount: groups.length,
                        separatorBuilder: (_, _) => const SizedBox(width: 6),
                        itemBuilder: (_, i) {
                          final g = groups[i];
                          final isSel = g == groupFilter;
                          return ChoiceChip(
                            label: Text(
                              g == '__ALL__' ? AppLocalizations.of(ctx)!.commonAll : g,
                              style: TextStyle(
                                fontSize: 11.5,
                                fontWeight: FontWeight.w600,
                                color: isSel ? inkOnAccent(accent) : null,
                              ),
                            ),
                            selected: isSel,
                            selectedColor: accent,
                            showCheckmark: false,
                            chipAnimationStyle: kQingChipNoJumpAnimation,
                            visualDensity: VisualDensity.compact,
                            onSelected: (_) =>
                                setSheetState(() => groupFilter = g),
                          );
                        },
                      ),
                    ),
                    const SizedBox(height: 6),
                    SizedBox(
                      height: 40,
                      child: ListView.separated(
                        scrollDirection: Axis.horizontal,
                        itemCount: filteredTargets.length,
                        separatorBuilder: (_, _) => const SizedBox(width: 6),
                        itemBuilder: (_, i) {
                          final t = filteredTargets[i];
                          final isSel = t == selected;
                          return FilterChip(
                            label: Text(
                              t.label,
                              style: TextStyle(
                                fontSize: 11.5,
                                fontWeight: FontWeight.w600,
                                color: isSel
                                    ? readableAccentText(
                                        accent,
                                        theme.brightness,
                                      )
                                    : null,
                              ),
                            ),
                            selected: isSel,
                            selectedColor: accent.withValues(alpha: 0.16),
                            showCheckmark: false,
                            chipAnimationStyle: kQingChipNoJumpAnimation,
                            visualDensity: VisualDensity.compact,
                            onSelected: (_) =>
                                setSheetState(() => selected = t),
                          );
                        },
                      ),
                    ),
                    const SizedBox(height: 8),
                    Expanded(
                      child: Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainerHighest
                              .withValues(alpha: 0.65),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: SingleChildScrollView(
                          controller: scrollCtrl,
                          child: SelectableText(
                            code,
                            style: const TextStyle(
                              fontSize: 12,
                              height: 1.48,
                              fontFamily: 'monospace',
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              );
            },
          );
        },
      );
    },
  );
}

/// JSON 语法着色 + 页内查找高亮的只读代码查看器。
class QingCodeViewer extends StatefulWidget {
  final String text;
  final bool jsonHighlight;
  final bool showSearchToggle;
  final bool initialWrap;
  final int maxChars;

  const QingCodeViewer({
    super.key,
    required this.text,
    this.jsonHighlight = false,
    this.showSearchToggle = true,
    this.initialWrap = true,
    this.maxChars = 120000,
  });

  @override
  State<QingCodeViewer> createState() => _QingCodeViewerState();
}

class _QingCodeViewerState extends State<QingCodeViewer> {
  bool _searchOpen = false;
  bool _wrap = true;
  final TextEditingController _findCtrl = TextEditingController();
  String _query = '';
  int _activeHit = 0;

  @override
  void initState() {
    super.initState();
    _wrap = widget.initialWrap;
  }

  @override
  void dispose() {
    _findCtrl.dispose();
    super.dispose();
  }

  List<(int start, int end)> _findHits(String source, String query) {
    final q = query.trim().toLowerCase();
    if (q.isEmpty) return const [];
    final lower = source.toLowerCase();
    final hits = <(int, int)>[];
    var pos = 0;
    while (pos < lower.length && hits.length < 500) {
      final idx = lower.indexOf(q, pos);
      if (idx < 0) break;
      hits.add((idx, idx + q.length));
      pos = idx + q.length;
    }
    return hits;
  }

  TextSpan _buildSpan(
    String content,
    ThemeData theme,
    List<(int, int)> hits,
    int activeIdx,
  ) {
    final isDark = theme.brightness == Brightness.dark;
    final baseStyle = TextStyle(
      fontSize: 12,
      height: 1.48,
      fontFamily: 'monospace',
      color: theme.colorScheme.onSurface,
    );

    if (hits.isNotEmpty) {
      final children = <TextSpan>[];
      var cursor = 0;
      for (var i = 0; i < hits.length; i++) {
        final (s, e) = hits[i];
        if (s > cursor) {
          children.add(TextSpan(text: content.substring(cursor, s)));
        }
        final isCur = i == activeIdx;
        children.add(TextSpan(
          text: content.substring(s, e),
          style: TextStyle(
            backgroundColor: isCur
                ? const Color(0xFFFCB334)
                : const Color(0xFFFCB334).withValues(alpha: 0.32),
            color: isCur ? const Color(0xFF1A1610) : null,
            fontWeight: isCur ? FontWeight.w700 : null,
          ),
        ));
        cursor = e;
      }
      if (cursor < content.length) {
        children.add(TextSpan(text: content.substring(cursor)));
      }
      return TextSpan(style: baseStyle, children: children);
    }

    if (!widget.jsonHighlight || content.length > 40000) {
      return TextSpan(text: content, style: baseStyle);
    }

    final keyColor = isDark ? const Color(0xFF79B8FF) : const Color(0xFF1D4ED8);
    final strColor = isDark ? const Color(0xFF85E89D) : const Color(0xFF15803D);
    final numColor = isDark ? const Color(0xFFFFAB70) : const Color(0xFFB45309);
    final kwColor = isDark ? const Color(0xFFD2A8FF) : const Color(0xFF7C3AED);

    final tokenRe = RegExp(
      r'("(?:\\.|[^"\\])*"\s*:)|("(?:\\.|[^"\\])*")|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)',
    );
    final children = <TextSpan>[];
    var cursor = 0;
    for (final m in tokenRe.allMatches(content)) {
      if (m.start > cursor) {
        children.add(TextSpan(text: content.substring(cursor, m.start)));
      }
      if (m.group(1) != null) {
        final raw = m.group(1)!;
        final colonIdx = raw.lastIndexOf(':');
        children.add(TextSpan(
          text: raw.substring(0, colonIdx),
          style: TextStyle(color: keyColor, fontWeight: FontWeight.w600),
        ));
        children.add(TextSpan(text: raw.substring(colonIdx)));
      } else if (m.group(2) != null) {
        children.add(TextSpan(
          text: m.group(2),
          style: TextStyle(color: strColor),
        ));
      } else if (m.group(3) != null) {
        children.add(TextSpan(
          text: m.group(3),
          style: TextStyle(color: kwColor, fontWeight: FontWeight.w600),
        ));
      } else if (m.group(4) != null) {
        children.add(TextSpan(
          text: m.group(4),
          style: TextStyle(color: numColor),
        ));
      }
      cursor = m.end;
    }
    if (cursor < content.length) {
      children.add(TextSpan(text: content.substring(cursor)));
    }
    return TextSpan(style: baseStyle, children: children);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final clipped = widget.text.length > widget.maxChars
        ? '${widget.text.substring(0, widget.maxChars)}\n\n${AppLocalizations.of(context)!.uiKitTextTruncated((widget.maxChars / 1024).round().toString())}'
        : widget.text;
    final hits = _searchOpen ? _findHits(clipped, _query) : const <(int, int)>[];
    final safeHit = hits.isEmpty ? 0 : _activeHit.clamp(0, hits.length - 1);
    final span = _buildSpan(clipped, theme, hits, safeHit);

    Widget textWidget = SelectableText.rich(span);
    if (!_wrap) {
      textWidget = SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: textWidget,
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.showSearchToggle)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Row(
              children: [
                if (_searchOpen)
                  Expanded(
                    child: TextField(
                      controller: _findCtrl,
                      onChanged: (v) => setState(() {
                        _query = v;
                        _activeHit = 0;
                      }),
                      style: const TextStyle(fontSize: 12.5),
                      decoration: InputDecoration(
                        hintText: AppLocalizations.of(context)!.uiKitFindInContentHint,
                        isDense: true,
                        contentPadding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 7,
                        ),
                        suffixText: _query.trim().isEmpty
                            ? null
                            : (hits.isEmpty
                                ? AppLocalizations.of(context)!.uiKitFindZero
                                : '${safeHit + 1}/${hits.length}'),
                        suffixStyle: const TextStyle(fontSize: 11),
                      ),
                    ),
                  )
                else
                  const Spacer(),
                if (_searchOpen && hits.isNotEmpty) ...[
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.uiKitFindPrev,
                    constraints: const BoxConstraints.tightFor(width: 32, height: 32),
                    padding: EdgeInsets.zero,
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(Icons.keyboard_arrow_up_rounded, size: 19),
                    onPressed: () => setState(() {
                      _activeHit = (safeHit - 1 + hits.length) % hits.length;
                    }),
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.uiKitFindNext,
                    constraints: const BoxConstraints.tightFor(width: 32, height: 32),
                    padding: EdgeInsets.zero,
                    visualDensity: VisualDensity.compact,
                    icon:
                        const Icon(Icons.keyboard_arrow_down_rounded, size: 19),
                    onPressed: () => setState(() {
                      _activeHit = (safeHit + 1) % hits.length;
                    }),
                  ),
                ],
                IconButton(
                  tooltip: _searchOpen ? AppLocalizations.of(context)!.uiKitFindClose : AppLocalizations.of(context)!.uiKitFindOpen,
                  constraints: const BoxConstraints.tightFor(width: 32, height: 32),
                  padding: EdgeInsets.zero,
                  visualDensity: VisualDensity.compact,
                  icon: Icon(
                    _searchOpen ? Icons.search_off_rounded : Icons.search_rounded,
                    size: 18,
                    color: _searchOpen ? theme.colorScheme.primary : null,
                  ),
                  onPressed: () => setState(() {
                    _searchOpen = !_searchOpen;
                    if (!_searchOpen) {
                      _query = '';
                      _findCtrl.clear();
                    }
                  }),
                ),
                IconButton(
                  tooltip: _wrap ? AppLocalizations.of(context)!.uiKitWrapDisable : AppLocalizations.of(context)!.uiKitWrapEnable,
                  constraints: const BoxConstraints.tightFor(width: 32, height: 32),
                  padding: EdgeInsets.zero,
                  visualDensity: VisualDensity.compact,
                  icon: Icon(
                    Icons.wrap_text_rounded,
                    size: 18,
                    color: _wrap ? theme.colorScheme.primary : null,
                  ),
                  onPressed: () => setState(() => _wrap = !_wrap),
                ),
              ],
            ),
          ),
        Container(
          width: double.infinity,
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: theme.colorScheme.surfaceContainerHighest
                .withValues(alpha: 0.62),
            borderRadius: BorderRadius.circular(10),
          ),
          child: textWidget,
        ),
      ],
    );
  }
}

/// 表单字段或任意文本的 JSON 格式化独立弹窗编辑器（对齐桌面端断点表单 JSON 编辑弹窗）。
Future<String?> showJsonFormatterDialog(
  BuildContext context, {
  required String title,
  required String initialText,
}) async {
  String formatted = initialText;
  try {
    final obj = jsonDecode(initialText.trim());
    formatted = const JsonEncoder.withIndent('  ').convert(obj);
  } catch (_) {}

  final ctrl = TextEditingController(text: formatted);
  String? errMsg;
  final result = await showDialog<String>(
    context: context,
    builder: (ctx) {
      return StatefulBuilder(
        builder: (ctx, setDlgState) {
          final accent = Theme.of(ctx).colorScheme.primary;
          return AlertDialog(
            title: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700),
            ),
            content: SizedBox(
              width: double.maxFinite,
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                  Row(
                    children: [
                      OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                        onPressed: () {
                          try {
                            final obj = jsonDecode(ctrl.text.trim());
                            ctrl.text =
                                const JsonEncoder.withIndent('  ').convert(obj);
                            setDlgState(() => errMsg = null);
                          } catch (e) {
                            setDlgState(() => errMsg = AppLocalizations.of(ctx)!.uiKitJsonErr('$e'));
                          }
                        },
                        child: Text(AppLocalizations.of(ctx)!.uiKitFormat),
                      ),
                      const SizedBox(width: 8),
                      OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                        onPressed: () {
                          try {
                            final obj = jsonDecode(ctrl.text.trim());
                            ctrl.text = jsonEncode(obj);
                            setDlgState(() => errMsg = null);
                          } catch (e) {
                            setDlgState(() => errMsg = AppLocalizations.of(ctx)!.uiKitJsonErr('$e'));
                          }
                        },
                        child: Text(AppLocalizations.of(ctx)!.uiKitMinify),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    controller: ctrl,
                    minLines: 7,
                    maxLines: 14,
                    style: const TextStyle(
                      fontSize: 12,
                      fontFamily: 'monospace',
                      height: 1.4,
                    ),
                    decoration: const InputDecoration(
                      border: OutlineInputBorder(),
                    ),
                  ),
                  if (errMsg != null) ...[
                    const SizedBox(height: 6),
                    Text(
                      errMsg!,
                      style: TextStyle(
                        fontSize: 11.5,
                        color: Theme.of(ctx).colorScheme.error,
                      ),
                    ),
                  ],
                ],
                ),
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(ctx),
                child: Text(AppLocalizations.of(ctx)!.commonCancel),
              ),
              FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                ),
                onPressed: () {
                  final raw = ctrl.text.trim();
                  if (raw.isEmpty) {
                    Navigator.pop(ctx, '');
                    return;
                  }
                  try {
                    // 表单字段内嵌 JSON 默认写回紧凑单行 JSON，避免多余换行污染 URL 编码。
                    final compact = jsonEncode(jsonDecode(raw));
                    Navigator.pop(ctx, compact);
                  } catch (e) {
                    setDlgState(() => errMsg = AppLocalizations.of(ctx)!.uiKitJsonFixBeforeSave('$e'));
                  }
                },
                child: Text(AppLocalizations.of(ctx)!.commonApply),
              ),
            ],
          );
        },
      );
    },
  );
  ctrl.dispose();
  return result;
}

/// 可折叠 JSON 树视图（对齐桌面端 Tree 子视图，支持一键展开/折叠与点击复制）。
class QingJsonTreeView extends StatefulWidget {
  final dynamic data;
  final int initialExpandDepth;

  const QingJsonTreeView({
    super.key,
    required this.data,
    this.initialExpandDepth = 2,
  });

  @override
  State<QingJsonTreeView> createState() => _QingJsonTreeViewState();
}

enum _TreeExpandMode { initial, expandAll, collapseAll }

class _QingJsonTreeViewState extends State<QingJsonTreeView> {
  final Set<String> _expanded = <String>{};
  final Set<String> _collapsed = <String>{};
  _TreeExpandMode _mode = _TreeExpandMode.initial;

  bool _isExpanded(String path, int depth) {
    if (_collapsed.contains(path)) return false;
    if (_expanded.contains(path)) return true;
    return switch (_mode) {
      _TreeExpandMode.expandAll => true,
      _TreeExpandMode.collapseAll => false,
      _TreeExpandMode.initial => depth < widget.initialExpandDepth,
    };
  }

  void _toggle(String path, int depth) {
    setState(() {
      if (_isExpanded(path, depth)) {
        _expanded.remove(path);
        _collapsed.add(path);
      } else {
        _collapsed.remove(path);
        _expanded.add(path);
      }
    });
  }

  void _copyNode(String label, dynamic val) {
    String text;
    if (val is String) {
      text = val;
    } else {
      try {
        text = jsonEncode(val);
      } catch (_) {
        text = val.toString();
      }
    }
    Clipboard.setData(ClipboardData(text: text));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(AppLocalizations.of(context)!.commonCopiedLabel(label)),
        duration: const Duration(seconds: 1),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 6,
          children: [
            ActionChip(
              visualDensity: VisualDensity.compact,
              avatar: const Icon(Icons.unfold_more_rounded, size: 15),
              label: Text(AppLocalizations.of(context)!.uiKitExpandAll, style: const TextStyle(fontSize: 11.5)),
              onPressed: () => setState(() {
                _mode = _TreeExpandMode.expandAll;
                _expanded.clear();
                _collapsed.clear();
              }),
            ),
            ActionChip(
              visualDensity: VisualDensity.compact,
              avatar: const Icon(Icons.unfold_less_rounded, size: 15),
              label: Text(AppLocalizations.of(context)!.uiKitCollapseAll, style: const TextStyle(fontSize: 11.5)),
              onPressed: () => setState(() {
                _mode = _TreeExpandMode.collapseAll;
                _expanded.clear();
                _collapsed.clear();
              }),
            ),
          ],
        ),
        const SizedBox(height: 6),
        Container(
          width: double.infinity,
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            color: theme.colorScheme.surfaceContainerHighest
                .withValues(alpha: isDark ? 0.35 : 0.45),
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color: theme.colorScheme.outlineVariant.withValues(alpha: 0.45),
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: _buildNodes(widget.data, r'$', null, 0, isDark),
          ),
        ),
      ],
    );
  }

  List<Widget> _buildNodes(
    dynamic val,
    String path,
    String? keyLabel,
    int depth,
    bool isDark,
  ) {
    final indent = (depth * 12.0).clamp(0.0, 96.0);
    final keyColor = isDark ? const Color(0xFF93C5FD) : const Color(0xFF1D4ED8);
    final strColor = isDark ? const Color(0xFF86EFAC) : const Color(0xFF15803D);
    final numColor = isDark ? const Color(0xFFFCD34D) : const Color(0xFFB45309);
    final boolColor = isDark ? const Color(0xFFD8B4FE) : const Color(0xFF7E22CE);
    final nullColor = isDark ? const Color(0xFF9CA3AF) : const Color(0xFF6B7280);

    if (val is Map) {
      final exp = _isExpanded(path, depth);
      final header = InkWell(
        onTap: () => _toggle(path, depth),
        onLongPress: () => _copyNode(keyLabel ?? path, val),
        child: Padding(
          padding: EdgeInsets.fromLTRB(indent, 2.5, 4, 2.5),
          child: Row(
            children: [
              Icon(
                exp ? Icons.expand_more_rounded : Icons.chevron_right_rounded,
                size: 16,
                color: nullColor,
              ),
              Expanded(
                child: Text.rich(
                  TextSpan(
                    children: [
                      if (keyLabel != null)
                        TextSpan(
                          text: '$keyLabel: ',
                          style: TextStyle(
                            fontSize: 12,
                            fontFamily: 'monospace',
                            fontWeight: FontWeight.w600,
                            color: keyColor,
                          ),
                        ),
                      TextSpan(
                        text: exp ? '{' : '{${AppLocalizations.of(context)!.uiKitCountItems(val.length)}}',
                        style: TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                          color: nullColor,
                        ),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          ),
        ),
      );
      if (!exp) return [header];
      final out = <Widget>[header];
      for (final e in val.entries) {
        out.addAll(
          _buildNodes(e.value, '$path.${e.key}', '${e.key}', depth + 1, isDark),
        );
      }
      out.add(
        Padding(
          padding: EdgeInsets.fromLTRB(indent + 16, 1, 4, 2),
          child: Text(
            '}',
            style: TextStyle(
              fontSize: 12,
              fontFamily: 'monospace',
              color: nullColor,
            ),
          ),
        ),
      );
      return out;
    }

    if (val is List) {
      final exp = _isExpanded(path, depth);
      final header = InkWell(
        onTap: () => _toggle(path, depth),
        onLongPress: () => _copyNode(keyLabel ?? path, val),
        child: Padding(
          padding: EdgeInsets.fromLTRB(indent, 2.5, 4, 2.5),
          child: Row(
            children: [
              Icon(
                exp ? Icons.expand_more_rounded : Icons.chevron_right_rounded,
                size: 16,
                color: nullColor,
              ),
              Expanded(
                child: Text.rich(
                  TextSpan(
                    children: [
                      if (keyLabel != null)
                        TextSpan(
                          text: '$keyLabel: ',
                          style: TextStyle(
                            fontSize: 12,
                            fontFamily: 'monospace',
                            fontWeight: FontWeight.w600,
                            color: keyColor,
                          ),
                        ),
                      TextSpan(
                        text: exp ? '[' : '[${AppLocalizations.of(context)!.uiKitCountItems(val.length)}]',
                        style: TextStyle(
                          fontSize: 12,
                          fontFamily: 'monospace',
                          color: nullColor,
                        ),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          ),
        ),
      );
      if (!exp) return [header];
      final out = <Widget>[header];
      for (var i = 0; i < val.length; i++) {
        out.addAll(_buildNodes(val[i], '$path[$i]', '[$i]', depth + 1, isDark));
      }
      out.add(
        Padding(
          padding: EdgeInsets.fromLTRB(indent + 16, 1, 4, 2),
          child: Text(
            ']',
            style: TextStyle(
              fontSize: 12,
              fontFamily: 'monospace',
              color: nullColor,
            ),
          ),
        ),
      );
      return out;
    }

    final (valText, valColor) = val == null
        ? ('null', nullColor)
        : (val is bool
            ? ('$val', boolColor)
            : (val is num
                ? ('$val', numColor)
                : ('"$val"', strColor)));

    return [
      InkWell(
        onTap: () => _copyNode(keyLabel ?? path, val),
        child: Padding(
          padding: EdgeInsets.fromLTRB(indent + 16, 2.5, 4, 2.5),
          child: RichText(
            text: TextSpan(
              style: const TextStyle(
                fontSize: 12,
                fontFamily: 'monospace',
                height: 1.38,
              ),
              children: [
                if (keyLabel != null)
                  TextSpan(
                    text: '$keyLabel: ',
                    style: TextStyle(
                      fontWeight: FontWeight.w600,
                      color: keyColor,
                    ),
                  ),
                TextSpan(text: valText, style: TextStyle(color: valColor)),
              ],
            ),
          ),
        ),
      ),
    ];
  }
}

/// 统一行级 Diff 视图（适配 360dp 窄屏，浅绿新增 / 浅红删除）。
class QingDiffViewer extends StatelessWidget {
  final List<DiffLine> lines;
  final bool onlyChanges;

  const QingDiffViewer({
    super.key,
    required this.lines,
    this.onlyChanges = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final visible = onlyChanges
        ? lines.where((l) => l.kind != DiffKind.unchanged).toList()
        : lines;
    if (visible.isEmpty) {
      return Padding(
        padding: const EdgeInsets.all(16),
        child: Center(
          child: Text(
            onlyChanges ? AppLocalizations.of(context)!.uiKitDiffNoChanges : AppLocalizations.of(context)!.commonNoContent,
            style: TextStyle(
              fontSize: 12.5,
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      );
    }

    final addBg = isDark
        ? const Color(0xFF16A34A).withValues(alpha: 0.18)
        : const Color(0xFFDCFCE7);
    final delBg = isDark
        ? const Color(0xFFDC2626).withValues(alpha: 0.18)
        : const Color(0xFFFEE2E2);
    final addFg = isDark ? const Color(0xFF86EFAC) : const Color(0xFF166534);
    final delFg = isDark ? const Color(0xFFFCA5A5) : const Color(0xFF991B1B);

    return Container(
      width: double.infinity,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.35),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: theme.colorScheme.outlineVariant.withValues(alpha: 0.45),
        ),
      ),
      child: ListView.builder(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        itemCount: visible.length,
        itemBuilder: (_, i) {
          final l = visible[i];
          final bg = switch (l.kind) {
            DiffKind.added => addBg,
            DiffKind.removed => delBg,
            DiffKind.unchanged => Colors.transparent,
          };
          final fg = switch (l.kind) {
            DiffKind.added => addFg,
            DiffKind.removed => delFg,
            DiffKind.unchanged => theme.colorScheme.onSurface,
          };
          final mark = switch (l.kind) {
            DiffKind.added => '+',
            DiffKind.removed => '-',
            DiffKind.unchanged => ' ',
          };
          final ln = l.leftLine ?? l.rightLine;
          return Container(
            color: bg,
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ConstrainedBox(
                  constraints: const BoxConstraints(minWidth: 34),
                  child: Text(
                    ln != null ? '$ln' : '',
                    softWrap: false,
                    textAlign: TextAlign.right,
                    style: TextStyle(
                      fontSize: 10.5,
                      fontFamily: 'monospace',
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                Text(
                  mark,
                  style: TextStyle(
                    fontSize: 11.5,
                    fontFamily: 'monospace',
                    fontWeight: FontWeight.w700,
                    color: fg,
                  ),
                ),
                const SizedBox(width: 4),
                Expanded(
                  child: SelectableText(
                    l.text,
                    style: TextStyle(
                      fontSize: 11.5,
                      height: 1.38,
                      fontFamily: 'monospace',
                      color: fg,
                    ),
                  ),
                ),
              ],
            ),
          );
        },
      ),
    );
  }
}
