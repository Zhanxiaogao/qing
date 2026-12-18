import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import 'app_filter_page.dart';
import 'breakpoint_page.dart';
import 'composer_page.dart';
import 'flow_detail_page.dart';
import 'history_page.dart';

class CaptureListPage extends StatefulWidget {
  final CaptureController ctrl;
  final VoidCallback onOpenCollabTab;
  final VoidCallback onOpenCertTab;

  const CaptureListPage({
    super.key,
    required this.ctrl,
    required this.onOpenCollabTab,
    required this.onOpenCertTab,
  });

  @override
  State<CaptureListPage> createState() => _CaptureListPageState();
}

class _CaptureListPageState extends State<CaptureListPage> {
  final TextEditingController _searchCtrl = TextEditingController();
  final FocusNode _searchFocus = FocusNode();

  CaptureController get ctrl => widget.ctrl;

  @override
  void dispose() {
    _searchFocus.dispose();
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _pushSecondary(Widget page) async {
    // 跳转二级页前立即清除搜索框焦点，返回一级页时绝不自动重聚焦弹起输入法
    _searchFocus.unfocus();
    FocusManager.instance.primaryFocus?.unfocus();
    await Navigator.of(context).push(qingPageRoute(page));
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final isCollab = ctrl.prefs.mode == 'collaborative';
        final capturing = ctrl.status.capturing;
        final busy = ctrl.captureBusy;

        return Scaffold(
          appBar: AppBar(
            titleSpacing: 12,
            title: InkWell(
              borderRadius: BorderRadius.circular(20),
              onTap: () => _showModeSheet(context),
              child: Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                decoration: BoxDecoration(
                  color: accent.withValues(alpha: 0.16),
                  borderRadius: BorderRadius.circular(20),
                  border: Border.all(color: accent.withValues(alpha: 0.45)),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    AnimatedContainer(
                      duration: const Duration(milliseconds: 220),
                      width: 8,
                      height: 8,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        color: capturing
                            ? const Color(0xFF16A34A)
                            : theme.colorScheme.outline,
                      ),
                    ),
                    const SizedBox(width: 7),
                    Flexible(
                      child: Text(
                        isCollab
                            ? '协同 · ${ctrl.prefs.activeDesktopDisplayName.isEmpty ? "未配对" : ctrl.prefs.activeDesktopDisplayName}'
                            : '单体抓包',
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w600,
                          color: theme.colorScheme.onSurface,
                        ),
                      ),
                    ),
                    const SizedBox(width: 2),
                    const Icon(Icons.keyboard_arrow_down_rounded, size: 18),
                  ],
                ),
              ),
            ),
            actions: [
              IconButton(
                tooltip: ctrl.overlayRunning ? '关闭悬浮窗' : '打开悬浮窗',
                onPressed: () async {
                  final res =
                      await ctrl.setOverlayEnabled(!ctrl.overlayRunning);
                  if (!context.mounted) return;
                  if (res['ok'] != true) {
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content:
                            Text((res['error'] as String?) ?? '请先授予悬浮窗权限'),
                      ),
                    );
                  }
                },
                icon: Icon(
                  Icons.picture_in_picture_alt_rounded,
                  size: 21,
                  color: ctrl.overlayRunning ? accent : null,
                ),
              ),
              IconButton(
                tooltip: '分应用抓包过滤',
                onPressed: () => _pushSecondary(AppFilterPage(ctrl: ctrl)),
                icon: Badge(
                  isLabelVisible: ctrl.prefs.filterMode != 'all' &&
                      ctrl.prefs.filterPackages.isNotEmpty,
                  label: Text('${ctrl.prefs.filterPackages.length}'),
                  child: const Icon(Icons.apps_rounded, size: 21),
                ),
              ),
              if (!isCollab)
                PopupMenuButton<String>(
                  onSelected: (act) async {
                    switch (act) {
                      case 'history':
                        await _pushSecondary(HistoryPage(ctrl: ctrl));
                      case 'composer':
                        await _pushSecondary(ComposerPage(ctrl: ctrl));
                      case 'pause':
                        ctrl.togglePauseUi();
                      case 'clear':
                        final ok = await showDangerConfirmDialog(
                          context,
                          title: '清空当前流量列表',
                          message:
                              '确定清空当前全部已捕获流量（共 ${ctrl.allFlows.length} 条）吗？此操作无法撤销。',
                          confirmLabel: '清空',
                        );
                        if (!ok || !context.mounted) return;
                        final cleared = await ctrl.clearFlows();
                        if (!cleared && context.mounted) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(content: Text('清空列表失败，请确认本地内核已就绪')),
                          );
                        }
                    }
                  },
                  itemBuilder: (_) => [
                    const PopupMenuItem(
                      value: 'composer',
                      child: Text('REST 请求构造器'),
                    ),
                    const PopupMenuItem(
                      value: 'history',
                      child: Text('历史记录与 HAR 导入导出'),
                    ),
                    PopupMenuItem(
                      value: 'pause',
                      child: Text(ctrl.pausedUi ? '恢复列表刷新' : '暂停列表刷新'),
                    ),
                    const PopupMenuItem(
                      value: 'clear',
                      child: Text(
                        '清空当前列表',
                        style: TextStyle(color: Color(0xFFDC2626)),
                      ),
                    ),
                  ],
                ),
            ],
          ),
          body: isCollab
              ? _buildCollabBody(context)
              : _buildStandaloneBody(context),
          // 留出底部悬浮胶囊毛玻璃底栏的高度，避免 FAB 与毛玻璃底栏重叠
          floatingActionButton: Padding(
            padding: const EdgeInsets.only(bottom: 74),
            child: _CaptureToggleFab(
              capturing: capturing,
              busy: busy,
              accent: accent,
              onPressed: () async {
                HapticFeedback.mediumImpact();
                final err = await ctrl.toggleCapture();
                if (err != null && context.mounted) {
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(content: Text(err)),
                  );
                  if (err.contains('协同')) {
                    widget.onOpenCollabTab();
                  }
                }
              },
            ),
          ),
        );
      },
    );
  }

  Widget _buildStandaloneBody(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      children: [
        ValueListenableBuilder<int>(
          valueListenable: ctrl.pendingBpNotifier,
          builder: (context, pendingBp, _) {
            if (pendingBp <= 0) return const SizedBox.shrink();
            return Material(
              color: const Color(0xFFEF4444),
              child: InkWell(
                onTap: () => _pushSecondary(
                  BreakpointPage(ctrl: ctrl, initialTab: 0),
                ),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                  child: Row(
                    children: [
                      const Icon(Icons.pause_circle_filled_rounded,
                          color: Colors.white, size: 18),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          '断点挂起中（$pendingBp 条），点击立即处理',
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 12.5,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const Icon(Icons.chevron_right_rounded,
                          color: Colors.white, size: 18),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
          child: ValueListenableBuilder<TextEditingValue>(
            valueListenable: _searchCtrl,
            builder: (context, val, _) {
              return TextField(
                controller: _searchCtrl,
                focusNode: _searchFocus,
                onChanged: ctrl.setSearchQuery,
                decoration: InputDecoration(
                  hintText: '搜索 URL、域名、方法、状态码或应用名…',
                  hintStyle: const TextStyle(fontSize: 13.5),
                  prefixIcon: const Icon(Icons.search_rounded, size: 20),
                  suffixIcon: val.text.isNotEmpty
                      ? IconButton(
                          icon: const Icon(Icons.clear_rounded, size: 18),
                          onPressed: () {
                            _searchCtrl.clear();
                            ctrl.setSearchQuery('');
                          },
                        )
                      : null,
                  filled: true,
                  fillColor: theme.colorScheme.surfaceContainerHighest
                      .withValues(alpha: 0.65),
                  isDense: true,
                  contentPadding: const EdgeInsets.symmetric(vertical: 10),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: BorderSide.none,
                  ),
                ),
              );
            },
          ),
        ),
        // 仅流量列表与筛选项订阅 flowsVersion，高频抓包流绝不波及 AppBar 或其他 Tab
        Expanded(
          child: ListenableBuilder(
            listenable: ctrl.flowsVersion,
            builder: (context, _) {
              final flows = ctrl.filteredFlows;
              final pkgs = ctrl.capturedPackages;
              return Column(
                children: [
                  SizedBox(
                    height: 40,
                    child: ListView(
                      scrollDirection: Axis.horizontal,
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                      children: [
                        _filterChip(
                            context, 'all', '全部 (${ctrl.allFlows.length})'),
                        _filterChip(context, 'https', 'HTTPS'),
                        _filterChip(context, 'http', 'HTTP'),
                        _filterChip(context, 'json', 'JSON'),
                        _filterChip(context, '2xx', '2xx'),
                        _filterChip(context, 'err', '错误/4xx+'),
                        if (pkgs.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text(
                                ctrl.appFilterPkg.isEmpty
                                    ? '按应用'
                                    : ctrl.labelForPackage(ctrl.appFilterPkg),
                                style: const TextStyle(fontSize: 12),
                              ),
                              avatar: const Icon(Icons.filter_alt_outlined,
                                  size: 16),
                              onPressed: () => _pickCapturedApp(context),
                            ),
                          ),
                      ],
                    ),
                  ),
                  const Divider(),
                  Expanded(
                    child: flows.isEmpty
                        ? _buildEmptyState(context)
                        : ListenableBuilder(
                            listenable: ctrl.iconsVersion,
                            builder: (context, _) {
                              return ListView.separated(
                                padding: const EdgeInsets.only(bottom: 160),
                                itemCount: flows.length,
                                separatorBuilder: (context, index) =>
                                    const Divider(indent: 14, endIndent: 14),
                                itemBuilder: (context, idx) {
                                  final f = flows[idx];
                                  return RepaintBoundary(
                                    child: _FlowRowTile(
                                      flow: f,
                                      ctrl: ctrl,
                                      onTap: () => _pushSecondary(
                                        FlowDetailPage(
                                          flowSummary: f,
                                          ctrl: ctrl,
                                        ),
                                      ),
                                      onLongPress: () =>
                                          _showFlowQuickActions(context, f),
                                    ),
                                  );
                                },
                              );
                            },
                          ),
                  ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }

  void _showFlowQuickActions(BuildContext context, FlowItem f) {
    _searchFocus.unfocus();
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.replay_rounded),
              title: const Text('一键重发此请求'),
              onTap: () async {
                Navigator.pop(ctx);
                final res = await ctrl.api.replayById(f.id);
                ctrl.refreshFlows();
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(res.ok
                        ? '重发成功 (${res.flow?.statusCode ?? 200})'
                        : '重发失败：${res.error}'),
                  ),
                );
              },
            ),
            ListTile(
              leading: const Icon(Icons.edit_note_rounded),
              title: const Text('编辑并重发 (Composer)'),
              onTap: () async {
                Navigator.pop(ctx);
                final full = await ctrl.api.fetchFlowDetail(f.id);
                if (!context.mounted) return;
                await _pushSecondary(
                  ComposerPage(
                    ctrl: ctrl,
                    initialFlow: full ?? f,
                  ),
                );
              },
            ),
            ListTile(
              leading: const Icon(Icons.terminal_rounded),
              title: const Text('复制 cURL 命令'),
              onTap: () async {
                Navigator.pop(ctx);
                final full = await ctrl.api.fetchFlowDetail(f.id);
                Clipboard.setData(
                    ClipboardData(text: KernelApi.buildCurl(full ?? f)));
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  const SnackBar(content: Text('已复制 cURL 命令')),
                );
              },
            ),
          ],
        ),
      ),
    );
  }

  Widget _filterChip(BuildContext context, String value, String label) {
    final selected = ctrl.quickFilter == value;
    final accent = Theme.of(context).colorScheme.primary;
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ChoiceChip(
        label: Text(
          label,
          style: TextStyle(
            fontSize: 12,
            fontWeight: selected ? FontWeight.w600 : FontWeight.w400,
            color: selected ? inkOnAccent(accent) : null,
          ),
        ),
        selected: selected,
        selectedColor: accent,
        showCheckmark: false,
        visualDensity: VisualDensity.compact,
        onSelected: (_) => ctrl.setQuickFilter(value),
      ),
    );
  }

  Widget _buildEmptyState(BuildContext context) {
    final theme = Theme.of(context);
    final capturing = ctrl.status.capturing;
    final errMsg = ctrl.initError ?? ctrl.flowsError;
    if (errMsg != null && errMsg.isNotEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(28, 0, 28, 96),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.error_outline_rounded,
                size: 52,
                color: theme.colorScheme.error,
              ),
              const SizedBox(height: 14),
              Text(
                ctrl.initError != null ? '本地内核启动异常' : '流量列表刷新失败',
                textAlign: TextAlign.center,
                style:
                    const TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 8),
              Text(
                errMsg,
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 12.5,
                  color: theme.colorScheme.onSurfaceVariant,
                  height: 1.5,
                ),
              ),
              const SizedBox(height: 18),
              FilledButton.tonalIcon(
                onPressed: () {
                  if (ctrl.initError != null) {
                    ctrl.retryInit();
                  } else {
                    ctrl.refreshFlows();
                  }
                },
                icon: const Icon(Icons.refresh_rounded, size: 18),
                label: Text(ctrl.initError != null ? '重新启动内核' : '重新刷新'),
              ),
            ],
          ),
        ),
      );
    }
    return Center(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(28, 0, 28, 96),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              capturing ? Icons.radar_rounded : Icons.shield_outlined,
              size: 56,
              color: theme.colorScheme.primary.withValues(alpha: 0.75),
            ),
            const SizedBox(height: 14),
            Text(
              capturing ? '正在监听流量，等待请求进入…' : '点击右下角「开始抓包」或下拉状态栏磁贴',
              textAlign: TextAlign.center,
              style:
                  const TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
            ),
            const SizedBox(height: 8),
            Text(
              capturing
                  ? '打开任意浏览器或目标 App 发起请求即可实时显示。\n若 HTTPS 无法解密，请先在「证书」页安装根 CA。'
                  : '支持免 Root 单体抓包、桌面端 qing 协同转发，以及状态栏快捷磁贴一键启停。',
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: 12.5,
                color: theme.colorScheme.onSurfaceVariant,
                height: 1.5,
              ),
            ),
            const SizedBox(height: 18),
            Wrap(
              spacing: 10,
              children: [
                OutlinedButton.icon(
                  onPressed: widget.onOpenCertTab,
                  icon: const Icon(Icons.verified_user_outlined, size: 17),
                  label: const Text('证书管理'),
                ),
                OutlinedButton.icon(
                  onPressed: widget.onOpenCollabTab,
                  icon: const Icon(Icons.desktop_windows_outlined, size: 17),
                  label: const Text('协同桌面端'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildCollabBody(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final paired = ctrl.prefs.collabAddr.isNotEmpty;
    final isQingTarget = ctrl.prefs.activeDesktop?.isQingDesktop ?? true;
    final running = ctrl.status.capturing;
    final hasAlert = ctrl.hasCollabAlert;
    final needsRePair = ctrl.collabAlertNeedsRePair;
    final alertColor = switch (ctrl.collabAlertKind) {
      'reconnecting' => const Color(0xFF2563EB),
      'desktop_stopped' => const Color(0xFFD97706),
      _ => const Color(0xFFDC2626),
    };
    final alertTitle = switch (ctrl.collabAlertKind) {
      'reconnecting' => '正在自动重连桌面端…',
      'desktop_stopped' => '桌面端抓包已关闭',
      'token_invalid' => '协同连接需要更新',
      _ => isQingTarget ? '协同连接已断开' : '外部代理转发异常',
    };
    final alertIcon = switch (ctrl.collabAlertKind) {
      'reconnecting' => Icons.sync_rounded,
      'desktop_stopped' => Icons.pause_circle_outline_rounded,
      'token_invalid' => Icons.key_off_rounded,
      _ => Icons.wifi_off_rounded,
    };

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 160),
      children: [
        if (hasAlert) ...[
          Card(
            color: alertColor.withValues(alpha: 0.10),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(14),
              side: BorderSide(
                color: alertColor.withValues(alpha: 0.55),
                width: 1.2,
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(alertIcon, color: alertColor, size: 22),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          alertTitle,
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            color: alertColor,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Text(
                    ctrl.collabAlertMessage,
                    style: TextStyle(
                      fontSize: 12.8,
                      height: 1.48,
                      color: theme.colorScheme.onSurface,
                    ),
                  ),
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      if (needsRePair)
                        FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: alertColor,
                            foregroundColor: Colors.white,
                          ),
                          onPressed: widget.onOpenCollabTab,
                          icon: const Icon(Icons.qr_code_scanner_rounded,
                              size: 18),
                          label: const Text('前往重新扫码配对'),
                        )
                      else
                        FilledButton.icon(
                          style: FilledButton.styleFrom(
                            backgroundColor: alertColor,
                            foregroundColor: Colors.white,
                          ),
                          onPressed: ctrl.collabReconnecting
                              ? null
                              : () async {
                                  final err =
                                      await ctrl.reconnectCollabDesktop();
                                  if (!context.mounted) return;
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(
                                      content: Text(
                                        err ?? '已恢复与桌面端协同抓包',
                                      ),
                                    ),
                                  );
                                },
                          icon: ctrl.collabReconnecting
                              ? const SizedBox(
                                  width: 16,
                                  height: 16,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: Colors.white,
                                  ),
                                )
                              : const Icon(Icons.refresh_rounded, size: 18),
                          label: Text(
                            ctrl.collabReconnecting
                                ? '正在重连…'
                                : '一键重连 / 唤起桌面',
                          ),
                        ),
                      OutlinedButton.icon(
                        onPressed: widget.onOpenCollabTab,
                        icon: const Icon(Icons.desktop_windows_outlined,
                            size: 17),
                        label: const Text('管理桌面端'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
        ],
        Card(
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: (hasAlert ? alertColor : accent)
                            .withValues(alpha: 0.16),
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Icon(
                        Icons.hub_rounded,
                        color: hasAlert ? alertColor : accent,
                        size: 26,
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            running
                                ? (hasAlert
                                    ? '协同转发异常（待恢复）'
                                    : (isQingTarget
                                        ? '正在协同转发至桌面端'
                                        : '正在转发至外部代理'))
                                : (isQingTarget ? '协同模式就绪' : '外部代理就绪'),
                            style: const TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            paired
                                ? (ctrl.prefs.activeDesktopDisplayName.isNotEmpty &&
                                        ctrl.prefs.activeDesktopDisplayName !=
                                            ctrl.prefs.collabAddr
                                    ? '${ctrl.prefs.activeDesktopDisplayName} · ${ctrl.prefs.collabAddr}'
                                    : ctrl.prefs.collabAddr)
                                : '尚未配置协同 / 外部代理地址',
                            style: TextStyle(
                              fontSize: 13,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                if (running && paired && !hasAlert) ...[
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Icon(
                        ctrl.isCollabConnecting
                            ? Icons.sync_rounded
                            : (isQingTarget
                                ? Icons.check_circle_rounded
                                : Icons.hub_outlined),
                        size: 15,
                        color: ctrl.isCollabConnecting
                            ? const Color(0xFF2563EB)
                            : const Color(0xFF16A34A),
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          '${ctrl.status.underlyingNetwork.isNotEmpty ? "${ctrl.status.underlyingNetwork} · " : ""}${ctrl.isCollabConnecting ? "正在校验桌面端连接状态…" : (isQingTarget ? "桌面端连接正常 · 后台自动守护中" : "外部代理转发运行中（不探测目标在线状态）")}',
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w600,
                            color: ctrl.isCollabConnecting
                                ? const Color(0xFF2563EB)
                                : const Color(0xFF16A34A),
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
                if (ctrl.status.lastError.isNotEmpty && !running) ...[
                  const SizedBox(height: 10),
                  Text(
                    '上次启动异常：${ctrl.status.lastError}',
                    style: TextStyle(
                      fontSize: 12,
                      color: theme.colorScheme.error,
                    ),
                  ),
                ],
                if (!ctrl.batteryOptEffectivelyOk) ...[
                  const SizedBox(height: 10),
                  Container(
                    padding: const EdgeInsets.symmetric(
                        horizontal: 10, vertical: 8),
                    decoration: BoxDecoration(
                      color: const Color(0xFFD97706).withValues(alpha: 0.10),
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Row(
                      children: [
                        const Icon(
                          Icons.battery_alert_rounded,
                          size: 17,
                          color: Color(0xFFD97706),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            ctrl.batteryBackgroundRestricted
                                ? '系统已限制后台运行，请解除后台限制并开启「忽略电池优化」'
                                : '建议开启「忽略电池优化」，防止切后台或息屏时 VPN 被系统省电断开',
                            style: const TextStyle(fontSize: 11.8, height: 1.35),
                          ),
                        ),
                        if (!ctrl.batteryBackgroundRestricted)
                          TextButton(
                            style: TextButton.styleFrom(
                              padding: const EdgeInsets.symmetric(horizontal: 6),
                              minimumSize: Size.zero,
                              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                            ),
                            onPressed: () =>
                                ctrl.setBatteryOptDismissed(true),
                            child: const Text('已开启'),
                          ),
                        TextButton(
                          style: TextButton.styleFrom(
                            padding: const EdgeInsets.symmetric(horizontal: 8),
                            minimumSize: Size.zero,
                            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          ),
                          onPressed: () =>
                              ctrl.requestIgnoreBatteryOptimizations(),
                          child: const Text('去设置'),
                        ),
                      ],
                    ),
                  ),
                ],
                const SizedBox(height: 14),
                Text(
                  '协同模式下，手机流量经本地 TUN 携带真实应用包名直达桌面端 qing；即使电脑端当前未开抓包，点击「开始抓包」也会自动通知桌面端开启。',
                  style: TextStyle(
                    fontSize: 12.5,
                    height: 1.5,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 14),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    FilledButton.tonalIcon(
                      onPressed: widget.onOpenCollabTab,
                      icon: const Icon(Icons.qr_code_scanner_rounded, size: 18),
                      label: Text(paired ? '切换 / 管理桌面端' : '前往配对桌面端'),
                    ),
                    OutlinedButton.icon(
                      onPressed: widget.onOpenCertTab,
                      icon: const Icon(Icons.verified_user_outlined, size: 18),
                      label: const Text('CA 证书管理'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }

  void _showModeSheet(BuildContext context) {
    _searchFocus.unfocus();
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) {
        final mode = ctrl.prefs.mode;
        final desktops = ctrl.prefs.desktops;
        final activeId = ctrl.prefs.activeDesktopId;
        final primary = Theme.of(ctx).colorScheme.primary;
        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 18),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  '选择运行模式与协同桌面端',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 10),
                ListTile(
                  leading: const Icon(Icons.smartphone_rounded),
                  title: const Text('单体抓包模式'),
                  subtitle: const Text('手机本机独立根 CA 解密，列表实时展示与分析'),
                  trailing: mode == 'standalone'
                      ? Icon(Icons.check_circle_rounded, color: primary)
                      : null,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                  onTap: () async {
                    Navigator.pop(ctx);
                    await ctrl.updatePrefs({'mode': 'standalone'});
                  },
                ),
                if (desktops.isEmpty)
                  ListTile(
                    leading: const Icon(Icons.desktop_windows_rounded),
                    title: const Text('协同桌面端模式'),
                    subtitle: const Text('连接电脑端 qing 抓包工具（需先配对）'),
                    trailing: mode == 'collaborative'
                        ? Icon(Icons.check_circle_rounded, color: primary)
                        : null,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    onTap: () async {
                      Navigator.pop(ctx);
                      await ctrl.updatePrefs({'mode': 'collaborative'});
                      widget.onOpenCollabTab();
                    },
                  )
                else ...[
                  const Divider(height: 14),
                  Padding(
                    padding: const EdgeInsets.only(left: 12, bottom: 4),
                    child: Text(
                      '已配对桌面端（${desktops.length}）',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  ConstrainedBox(
                    constraints: BoxConstraints(
                      maxHeight: MediaQuery.of(ctx).size.height * 0.42,
                    ),
                    child: ListView.builder(
                      shrinkWrap: true,
                      itemCount: desktops.length,
                      itemBuilder: (_, idx) {
                        final d = desktops[idx];
                        final selected =
                            mode == 'collaborative' && d.id == activeId;
                        return ListTile(
                          leading: const Icon(Icons.desktop_windows_rounded),
                          title: Text(
                            d.displayName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          subtitle: Text(
                            d.proxyAddr,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          trailing: selected
                              ? Icon(Icons.check_circle_rounded, color: primary)
                              : null,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                          onTap: () async {
                            Navigator.pop(ctx);
                            await ctrl.selectDesktop(d.id, switchMode: true);
                          },
                        );
                      },
                    ),
                  ),
                  Align(
                    alignment: Alignment.centerRight,
                    child: TextButton.icon(
                      onPressed: () {
                        Navigator.pop(ctx);
                        widget.onOpenCollabTab();
                      },
                      icon: const Icon(Icons.add_rounded, size: 18),
                      label: const Text('添加或管理桌面端'),
                    ),
                  ),
                ],
              ],
            ),
          ),
        );
      },
    );
  }

  void _pickCapturedApp(BuildContext context) {
    final pkgs = ctrl.capturedPackages;
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) {
        return SafeArea(
          child: ListView(
            shrinkWrap: true,
            children: [
              ListTile(
                title: const Text('全部应用'),
                trailing: ctrl.appFilterPkg.isEmpty
                    ? const Icon(Icons.check_rounded)
                    : null,
                onTap: () {
                  ctrl.setAppFilterPkg('');
                  Navigator.pop(ctx);
                },
              ),
              ...pkgs.map((pkg) {
                return ListTile(
                  title: Text(ctrl.labelForPackage(pkg)),
                  subtitle: Text(pkg, style: const TextStyle(fontSize: 11.5)),
                  trailing: ctrl.appFilterPkg == pkg
                      ? const Icon(Icons.check_rounded)
                      : null,
                  onTap: () {
                    ctrl.setAppFilterPkg(pkg);
                    Navigator.pop(ctx);
                  },
                );
              }),
            ],
          ),
        );
      },
    );
  }
}

class _CaptureToggleFab extends StatelessWidget {
  final bool capturing;
  final bool busy;
  final Color accent;
  final VoidCallback onPressed;

  const _CaptureToggleFab({
    required this.capturing,
    required this.busy,
    required this.accent,
    required this.onPressed,
  });

  @override
  Widget build(BuildContext context) {
    final bg = capturing ? const Color(0xFFE0383E) : accent;
    final fg = capturing ? Colors.white : inkOnAccent(accent);

    return AnimatedContainer(
      duration: const Duration(milliseconds: 240),
      curve: Curves.easeOutCubic,
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(18),
        boxShadow: [
          BoxShadow(
            color: bg.withValues(alpha: 0.36),
            blurRadius: 16,
            offset: const Offset(0, 6),
          ),
        ],
      ),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: busy ? null : onPressed,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 13),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                AnimatedSwitcher(
                  duration: const Duration(milliseconds: 180),
                  child: busy
                      ? SizedBox(
                          key: const ValueKey('busy'),
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(
                            strokeWidth: 2.2,
                            color: fg,
                          ),
                        )
                      : Icon(
                          capturing
                              ? Icons.stop_rounded
                              : Icons.play_arrow_rounded,
                          key: ValueKey(capturing),
                          color: fg,
                          size: 22,
                        ),
                ),
                const SizedBox(width: 8),
                AnimatedSwitcher(
                  duration: const Duration(milliseconds: 180),
                  child: Text(
                    capturing ? '停止抓包' : '开始抓包',
                    key: ValueKey(capturing),
                    style: TextStyle(
                      color: fg,
                      fontWeight: FontWeight.w700,
                      fontSize: 14.5,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _FlowRowTile extends StatelessWidget {
  final FlowItem flow;
  final CaptureController ctrl;
  final VoidCallback onTap;
  final VoidCallback onLongPress;

  const _FlowRowTile({
    required this.flow,
    required this.ctrl,
    required this.onTap,
    required this.onLongPress,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final mColor = methodColor(flow.method);
    final sColor =
        statusColor(flow.statusCode, hasError: flow.error.isNotEmpty);
    final iconBytes = ctrl.iconForPackage(flow.appPackage);
    final appDisplay = flow.appPackage.isNotEmpty
        ? ctrl.labelForPackage(flow.appPackage)
        : (flow.appName.isNotEmpty ? flow.appName : '');

    final statusLabel = flow.error.isNotEmpty
        ? 'ERR'
        : (flow.statusCode > 0 ? '${flow.statusCode}' : '…');

    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(9),
              ),
              clipBehavior: Clip.antiAlias,
              child: iconBytes != null
                  ? Image.memory(
                      iconBytes,
                      fit: BoxFit.cover,
                      gaplessPlayback: true,
                      cacheWidth: 96,
                      cacheHeight: 96,
                    )
                  : Icon(
                      flow.isHttps
                          ? Icons.lock_outline_rounded
                          : Icons.public_rounded,
                      size: 18,
                      color: flow.isHttps
                          ? const Color(0xFF16A34A)
                          : theme.colorScheme.onSurfaceVariant,
                    ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 5, vertical: 1.5),
                        decoration: BoxDecoration(
                          color: mColor.withValues(alpha: 0.14),
                          borderRadius: BorderRadius.circular(5),
                        ),
                        child: Text(
                          flow.method.isEmpty ? 'TCP' : flow.method,
                          style: TextStyle(
                            fontSize: 10.5,
                            fontWeight: FontWeight.w700,
                            color: mColor,
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 5, vertical: 1.5),
                        decoration: BoxDecoration(
                          color: sColor.withValues(alpha: 0.14),
                          borderRadius: BorderRadius.circular(5),
                        ),
                        child: Text(
                          statusLabel,
                          style: TextStyle(
                            fontSize: 10.5,
                            fontWeight: FontWeight.w700,
                            color: sColor,
                          ),
                        ),
                      ),
                      if (flow.replayed) ...[
                        const SizedBox(width: 4),
                        Icon(Icons.replay_rounded,
                            size: 13, color: theme.colorScheme.primary),
                      ],
                      if (flow.rewritten) ...[
                        const SizedBox(width: 4),
                        const Icon(Icons.auto_fix_high_rounded,
                            size: 13, color: Color(0xFFF59E0B)),
                      ],
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          flow.host,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        _formatMeta(flow),
                        style: TextStyle(
                          fontSize: 11,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 3),
                  Text(
                    flow.path.isNotEmpty ? flow.path : flow.url,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 12,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  if (appDisplay.isNotEmpty || flow.error.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Row(
                      children: [
                        if (appDisplay.isNotEmpty)
                          Flexible(
                            child: Text(
                              appDisplay,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 11,
                                color: theme.colorScheme.primary,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                          ),
                        if (flow.error.isNotEmpty) ...[
                          if (appDisplay.isNotEmpty) const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              flow.error,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                fontSize: 11,
                                color: Color(0xFFEF4444),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  static String _formatMeta(FlowItem f) {
    final parts = <String>[];
    if (f.durationMs > 0) {
      parts.add('${f.durationMs}ms');
    }
    if (f.respSize > 0) {
      parts.add(_formatBytes(f.respSize));
    }
    return parts.join(' · ');
  }

  static String _formatBytes(int b) {
    if (b < 1024) return '${b}B';
    if (b < 1024 * 1024) return '${(b / 1024).toStringAsFixed(1)}KB';
    return '${(b / (1024 * 1024)).toStringAsFixed(1)}MB';
  }
}
