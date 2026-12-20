import 'package:flutter/material.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import 'auto_highlight_page.dart';
import 'breakpoint_page.dart';
import 'composer_page.dart';
import 'gateway_page.dart';
import 'history_page.dart';
import 'mcp_page.dart';
import 'rewrite_page.dart';
import 'ssl_proxying_page.dart';
import 'throttle_page.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 调试与拦截工作台总入口：
/// - 单体模式：直接管理手机本地嵌入式内核规则；
/// - 协同模式：拦截与网络控制（重写/断点/网关/网速限制）整体置灰禁用，只走桌面端设置；
///   顶部保留「手动同步桌面端规则到本机」入口，供按需将桌面规则备份到本地单体使用。
class ToolsPage extends StatefulWidget {
  final CaptureController ctrl;

  const ToolsPage({super.key, required this.ctrl});

  @override
  State<ToolsPage> createState() => _ToolsPageState();
}

class _ToolsPageState extends State<ToolsPage> {
  bool _rwEnabled = false;
  int _rwCount = 0;
  bool _bpEnabled = false;
  int _bpCount = 0;
  bool _gwEnabled = false;
  int _gwCount = 0;
  bool _thEnabled = false;
  int _thCount = 0;
  bool _syncing = false;
  bool _lastCollabMode = false;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _lastCollabMode = widget.ctrl.prefs.mode == 'collaborative';
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _refreshSummary();
    }
  }

  @override
  void dispose() {
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    super.dispose();
  }

  void _onStatusChanged() {
    final nowCollab = widget.ctrl.prefs.mode == 'collaborative';
    final nowCore = widget.ctrl.status.coreRunning;
    final modeChanged = nowCollab != _lastCollabMode;
    final coreBecameReady = nowCore && !_lastCoreRunning;
    _lastCollabMode = nowCollab;
    _lastCoreRunning = nowCore;
    if ((modeChanged || coreBecameReady) && !nowCollab && nowCore) {
      _refreshSummary();
    }
  }

  Future<void> _refreshSummary() async {
    // 协同模式下拦截与网络控制只走桌面端设置，不再后台拉取桌面端规则
    if (widget.ctrl.prefs.mode == 'collaborative') {
      return;
    }
    try {
      final api = widget.ctrl.api;
      final results = await Future.wait<dynamic>([
        api.fetchRewriteEnabled(),
        api.fetchRewriteRules(),
        api.fetchBreakpoints(),
        api.fetchGateway(),
        api.fetchThrottle(),
      ]);
      if (!mounted) return;
      final bp = results[2];
      final gw = results[3];
      final th = results[4];
      setState(() {
        _rwEnabled = results[0] as bool;
        _rwCount = (results[1] as List).length;
        _bpEnabled = bp.enabled;
        _bpCount = bp.items.length;
        _gwEnabled = gw.enabled;
        _gwCount = gw.gateways.length;
        _thEnabled = th.enabled;
        _thCount = th.profiles.length;
      });
    } catch (_) {}
  }

  Future<void> _openAndRefresh(Widget page) async {
    await Navigator.of(context).push(qingPageRoute(page));
    await _refreshSummary();
  }

  Future<void> _toggleOverlay(bool target) async {
    final res = await widget.ctrl.setOverlayEnabled(target);
    if (!mounted) return;
    if (res['ok'] != true) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text((res['error'] as String?) ?? LocaleController.currentL10n.captureListOverlayPermFirst),
        ),
      );
    }
  }

  Future<void> _showSyncToLocalSheet() async {
    if (!widget.ctrl.isCollabRulesActive) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.toolsNeedPairSync)),
      );
      return;
    }
    setState(() => _syncing = true);
    final bundle = await widget.ctrl.desktopApi.fetchCollabRulesBundle();
    if (!mounted) return;
    setState(() => _syncing = false);
    if (bundle == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(LocaleController.currentL10n.toolsFetchRulesFail)),
      );
      return;
    }

    final deskRwCount = bundle.rewriteRules.length;
    final deskBpCount = bundle.breakpoints.items.length;
    final deskGwCount = bundle.gateway.gateways.length;
    final deskThCount = bundle.throttle.profiles.length;

    var syncRw = true;
    var syncBp = true;
    var syncGw = true;
    var syncTh = true;
    var syncAutoHl = bundle.autoHighlightJson != null;
    var syncSsl = bundle.sslProxyingJson != null;
    var overwrite = false;

    final confirmed = await showModalBottomSheet<bool>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) {
        return StatefulBuilder(
          builder: (ctx, setModalState) {
            final accent = Theme.of(ctx).colorScheme.primary;
            return SafeArea(
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(18, 4, 18, 18),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      AppLocalizations.of(ctx)!.toolsSyncDialogTitle,
                      style:
                          TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      AppLocalizations.of(ctx)!.toolsSyncDialogSub,
                      style: TextStyle(
                        fontSize: 12.5,
                        color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 10),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text(AppLocalizations.of(ctx)!.toolsSyncRwCount(deskRwCount)),
                      value: syncRw,
                      onChanged: (v) => setModalState(() => syncRw = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text(AppLocalizations.of(ctx)!.toolsSyncBpCount(deskBpCount)),
                      value: syncBp,
                      onChanged: (v) => setModalState(() => syncBp = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text(AppLocalizations.of(ctx)!.toolsSyncGwCount(deskGwCount)),
                      value: syncGw,
                      onChanged: (v) => setModalState(() => syncGw = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text(AppLocalizations.of(ctx)!.toolsSyncThCount(deskThCount)),
                      value: syncTh,
                      onChanged: (v) => setModalState(() => syncTh = v ?? false),
                    ),
                    if (bundle.autoHighlightJson != null)
                      CheckboxListTile(
                        dense: true,
                        contentPadding: EdgeInsets.zero,
                        title: Text(AppLocalizations.of(ctx)!.highlightTitle),
                        value: syncAutoHl,
                        onChanged: (v) =>
                            setModalState(() => syncAutoHl = v ?? false),
                      ),
                    if (bundle.sslProxyingJson != null)
                      CheckboxListTile(
                        dense: true,
                        contentPadding: EdgeInsets.zero,
                        title: Text(AppLocalizations.of(ctx)!.controllerSyncSslDone),
                        value: syncSsl,
                        onChanged: (v) =>
                            setModalState(() => syncSsl = v ?? false),
                      ),
                    const SizedBox(height: 8),
                    QingSegmentedTabs<bool>(
                      items: [
                        (false, AppLocalizations.of(ctx)!.toolsSyncModeMerge),
                        (true, AppLocalizations.of(ctx)!.toolsSyncModeReplace),
                      ],
                      selected: overwrite,
                      onChanged: (v) => setModalState(() => overwrite = v),
                    ),
                    const SizedBox(height: 16),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton.icon(
                        style: FilledButton.styleFrom(
                          backgroundColor: accent,
                          foregroundColor: inkOnAccent(accent),
                          padding: const EdgeInsets.symmetric(vertical: 12),
                        ),
                        onPressed: (!syncRw && !syncBp && !syncGw && !syncTh && !syncAutoHl && !syncSsl)
                            ? null
                            : () => Navigator.pop(ctx, true),
                        icon: const Icon(Icons.download_done_rounded),
                        label: Text(
                          AppLocalizations.of(ctx)!.toolsSyncNowBtn,
                          style: TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );

    if (confirmed != true || !mounted) return;
    setState(() => _syncing = true);
    try {
      final res = await widget.ctrl.syncDesktopRulesToLocal(
        syncRewrite: syncRw,
        syncBreakpoint: syncBp,
        syncGateway: syncGw,
        syncThrottle: syncTh,
        syncAutoHighlight: syncAutoHl,
        syncSslProxying: syncSsl,
        overwrite: overwrite,
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            res['ok'] == true
                ? ((res['message'] as String?) ?? LocaleController.currentL10n.toolsSyncOk)
                : ((res['error'] as String?) ?? LocaleController.currentL10n.toolsSyncFail),
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _syncing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([
        widget.ctrl.statusVersion,
        widget.ctrl.pendingBpNotifier,
      ]),
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final pendingBp = widget.ctrl.pendingBreakpointCount;
        final isCollab = widget.ctrl.prefs.mode == 'collaborative';
        final canSyncFromDesktop = widget.ctrl.isCollabRulesActive;
        final activeApi = widget.ctrl.api;
        final desktopLabel = widget.ctrl.prefs.activeDesktopDisplayName.isNotEmpty
            ? widget.ctrl.prefs.activeDesktopDisplayName
            : widget.ctrl.prefs.collabAddr;

        return Scaffold(
          appBar: AppBar(
            title: Text(AppLocalizations.of(context)!.toolsTitle),
            actions: [
              if (!isCollab)
                IconButton(
                  tooltip: AppLocalizations.of(context)!.toolsRefreshTip,
                  icon: const Icon(Icons.refresh_rounded),
                  onPressed: _refreshSummary,
                ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 108),
            children: [
              if (isCollab) ...[
                Card(
                  color: const Color(0xFF0284C7).withValues(alpha: 0.11),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(14),
                    side: BorderSide(
                      color: const Color(0xFF0284C7).withValues(alpha: 0.35),
                    ),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            const Icon(
                              Icons.desktop_windows_rounded,
                              size: 20,
                              color: Color(0xFF0284C7),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(
                                desktopLabel.isNotEmpty
                                    ? AppLocalizations.of(context)!.toolsCollabBannerNamed(desktopLabel)
                                    : AppLocalizations.of(context)!.toolsCollabBannerAnon,
                                style: const TextStyle(
                                  fontSize: 13.5,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          AppLocalizations.of(context)!.toolsCollabBannerDesc,
                          style: TextStyle(
                            fontSize: 12,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        if (canSyncFromDesktop) ...[
                          const SizedBox(height: 10),
                          SizedBox(
                            width: double.infinity,
                            child: FilledButton.tonalIcon(
                              onPressed:
                                  _syncing ? null : _showSyncToLocalSheet,
                              icon: _syncing
                                  ? const SizedBox(
                                      width: 16,
                                      height: 16,
                                      child: CircularProgressIndicator(
                                          strokeWidth: 2),
                                    )
                                  : const Icon(Icons.save_alt_rounded,
                                      size: 18),
                              label: Text(AppLocalizations.of(context)!.toolsManualSyncBtn),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 12),
              ],
              if (!isCollab && pendingBp > 0) ...[
                Card(
                  color: const Color(0xFFEF4444).withValues(alpha: 0.14),
                  child: ListTile(
                    leading: const Icon(
                      Icons.warning_amber_rounded,
                      color: Color(0xFFEF4444),
                    ),
                    title: Text(
                      AppLocalizations.of(context)!.toolsBpPendingBanner(pendingBp),
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        color: Color(0xFFEF4444),
                      ),
                    ),
                    subtitle: Text(AppLocalizations.of(context)!.toolsBpPendingBannerSub),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () => _openAndRefresh(
                      BreakpointPage(ctrl: widget.ctrl, initialTab: 0),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
              ],
              _sectionLabel(context, AppLocalizations.of(context)!.toolsSecDebug),
              const SizedBox(height: 8),
              Card(
                child: Column(
                  children: [
                    ListTile(
                      leading: _iconBox(accent, Icons.send_rounded),
                      title: Text(AppLocalizations.of(context)!.captureListMenuComposer,
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: Text(AppLocalizations.of(context)!.toolsComposerSub),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => _openAndRefresh(
                        ComposerPage(ctrl: widget.ctrl),
                      ),
                    ),
                    const Divider(),
                    ListTile(
                      leading: _iconBox(
                          const Color(0xFF3B82F6), Icons.history_rounded),
                      title: Text(AppLocalizations.of(context)!.toolsHistoryTitle,
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: Text(AppLocalizations.of(context)!.toolsHistorySub),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => _openAndRefresh(
                        HistoryPage(ctrl: widget.ctrl),
                      ),
                    ),
                    const Divider(),
                    SwitchListTile(
                      secondary: _iconBox(const Color(0xFF10B981),
                          Icons.picture_in_picture_alt_rounded),
                      title: Text(AppLocalizations.of(context)!.toolsOverlayTitle,
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: Text(widget.ctrl.overlayRunning
                          ? AppLocalizations.of(context)!.toolsOverlaySubOn
                          : AppLocalizations.of(context)!.toolsOverlaySubOff),
                      value: widget.ctrl.overlayRunning,
                      onChanged: _toggleOverlay,
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 18),
              _sectionLabel(
                context,
                isCollab
                    ? AppLocalizations.of(context)!.toolsSecInterceptCollab
                    : AppLocalizations.of(context)!.toolsSecInterceptLocal,
              ),
              const SizedBox(height: 8),
              Opacity(
                opacity: isCollab ? 0.50 : 1.0,
                child: Card(
                  child: Column(
                    children: [
                      _ruleTile(
                        context: context,
                        color: const Color(0xFFF59E0B),
                        icon: Icons.auto_fix_high_rounded,
                        title: AppLocalizations.of(context)!.rewriteTitle,
                        subtitle: isCollab
                            ? AppLocalizations.of(context)!.toolsDesktopControlled
                            : AppLocalizations.of(context)!.toolsRwSub(_rwCount),
                        enabled: _rwEnabled,
                        disabled: isCollab,
                        onToggle: (v) async {
                          final messenger = ScaffoldMessenger.of(context);
                          final prev = _rwEnabled;
                          setState(() => _rwEnabled = v);
                          final ok = await activeApi.setRewriteEnabled(v);
                          if (!ok && mounted) {
                            setState(() => _rwEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(
                                content: Text(LocaleController.currentL10n.toolsRwToggleFail),
                              ),
                            );
                          }
                        },
                        onTap: () => _openAndRefresh(
                          RewritePage(ctrl: widget.ctrl),
                        ),
                      ),
                      const Divider(),
                      _ruleTile(
                        context: context,
                        color: const Color(0xFFEF4444),
                        icon: Icons.pause_circle_filled_rounded,
                        title: AppLocalizations.of(context)!.breakpointTitle,
                        subtitle: isCollab
                            ? AppLocalizations.of(context)!.toolsDesktopControlled
                            : (pendingBp > 0
                                ? AppLocalizations.of(context)!.toolsBpSubPending(pendingBp, _bpCount)
                                : AppLocalizations.of(context)!.toolsBpSubIdle(_bpCount)),
                        enabled: _bpEnabled,
                        disabled: isCollab,
                        badgeCount: isCollab ? 0 : pendingBp,
                        onToggle: (v) async {
                          final messenger = ScaffoldMessenger.of(context);
                          final prev = _bpEnabled;
                          setState(() => _bpEnabled = v);
                          final st = await activeApi.fetchBreakpointsOrNull();
                          if (st == null) {
                            if (!mounted) return;
                            setState(() => _bpEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(
                                  content: Text(
                                      LocaleController.currentL10n.toolsBpReadFail)),
                            );
                            return;
                          }
                          st.enabled = v;
                          final err = await activeApi.saveBreakpoints(st);
                          if (err != null && mounted) {
                            setState(() => _bpEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text(LocaleController.currentL10n.toolsBpSaveToggleFail(err))),
                            );
                          }
                        },
                        onTap: () => _openAndRefresh(
                          BreakpointPage(
                            ctrl: widget.ctrl,
                            initialTab: pendingBp > 0 ? 0 : 1,
                          ),
                        ),
                      ),
                      const Divider(),
                      _ruleTile(
                        context: context,
                        color: const Color(0xFF8B5CF6),
                        icon: Icons.security_rounded,
                        title: AppLocalizations.of(context)!.gatewayTitle,
                        subtitle: isCollab
                            ? AppLocalizations.of(context)!.toolsDesktopControlled
                            : AppLocalizations.of(context)!.toolsGwSub(_gwCount),
                        enabled: _gwEnabled,
                        disabled: isCollab,
                        onToggle: (v) async {
                          final messenger = ScaffoldMessenger.of(context);
                          final prev = _gwEnabled;
                          setState(() => _gwEnabled = v);
                          final gw = await activeApi.fetchGatewayOrNull();
                          if (gw == null) {
                            if (!mounted) return;
                            setState(() => _gwEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(
                                  content: Text(
                                      LocaleController.currentL10n.toolsGwReadFail)),
                            );
                            return;
                          }
                          gw.enabled = v;
                          final err = await activeApi.saveGateway(gw);
                          if (err != null && mounted) {
                            setState(() => _gwEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text(LocaleController.currentL10n.toolsGwSaveToggleFail(err))),
                            );
                          }
                        },
                        onTap: () => _openAndRefresh(
                          GatewayPage(ctrl: widget.ctrl),
                        ),
                      ),
                      const Divider(),
                      _ruleTile(
                        context: context,
                        color: const Color(0xFF06B6D4),
                        icon: Icons.speed_rounded,
                        title: AppLocalizations.of(context)!.throttleTitle,
                        subtitle: isCollab
                            ? AppLocalizations.of(context)!.toolsDesktopControlled
                            : AppLocalizations.of(context)!.toolsThSub(_thCount),
                        enabled: _thEnabled,
                        disabled: isCollab,
                        onToggle: (v) async {
                          final messenger = ScaffoldMessenger.of(context);
                          final prev = _thEnabled;
                          setState(() => _thEnabled = v);
                          final th = await activeApi.fetchThrottleOrNull();
                          if (th == null) {
                            if (!mounted) return;
                            setState(() => _thEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(
                                  content: Text(
                                      LocaleController.currentL10n.toolsThReadFail)),
                            );
                            return;
                          }
                          th.enabled = v;
                          final err = await activeApi.saveThrottle(th);
                          if (err != null && mounted) {
                            setState(() => _thEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text(LocaleController.currentL10n.toolsThSaveToggleFail(err))),
                            );
                          }
                        },
                        onTap: () => _openAndRefresh(
                          ThrottlePage(ctrl: widget.ctrl),
                        ),
                      ),
                      const Divider(),
                      ListTile(
                        enabled: !isCollab,
                        leading: _iconBox(
                          isCollab
                              ? Theme.of(context).colorScheme.outline
                              : const Color(0xFFEC4899),
                          Icons.auto_awesome_rounded,
                        ),
                        title: Text(
                          AppLocalizations.of(context)!.highlightTitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w600),
                        ),
                        subtitle: Text(
                          isCollab
                              ? AppLocalizations.of(context)!.toolsDesktopControlled
                              : AppLocalizations.of(context)!.toolsHlSub,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 12),
                        ),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: isCollab
                            ? null
                            : () => _openAndRefresh(
                                  AutoHighlightPage(ctrl: widget.ctrl),
                                ),
                      ),
                      const Divider(),
                      ListTile(
                        enabled: !isCollab,
                        leading: _iconBox(
                          isCollab
                              ? Theme.of(context).colorScheme.outline
                              : const Color(0xFF14B8A6),
                          Icons.lock_person_outlined,
                        ),
                        title: Text(
                          AppLocalizations.of(context)!.sslProxyingTitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w600),
                        ),
                        subtitle: Text(
                          isCollab
                              ? AppLocalizations.of(context)!.toolsDesktopControlled
                              : AppLocalizations.of(context)!.toolsSslSub,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 12),
                        ),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: isCollab
                            ? null
                            : () => _openAndRefresh(
                                  SslProxyingPage(ctrl: widget.ctrl),
                                ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),
              _sectionLabel(context, AppLocalizations.of(context)!.toolsSecAi),
              const SizedBox(height: 8),
              Card(
                child: ListTile(
                  leading: _iconBox(
                    widget.ctrl.status.mcpLanEnabled
                        ? const Color(0xFF10B981)
                        : const Color(0xFF6366F1),
                    Icons.hub_outlined,
                  ),
                  title: Row(
                    children: [
                      Expanded(
                        child: Text(
                          AppLocalizations.of(context)!.toolsMcpTitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w600),
                        ),
                      ),
                      if (widget.ctrl.status.mcpLanEnabled)
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 6,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: const Color(0xFF10B981).withValues(alpha: 0.16),
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text(
                            AppLocalizations.of(context)!.toolsMcpLanOn,
                            style: TextStyle(
                              fontSize: 10,
                              fontWeight: FontWeight.w600,
                              color: Color(0xFF10B981),
                            ),
                          ),
                        ),
                    ],
                  ),
                  subtitle: Text(
                    isCollab
                        ? AppLocalizations.of(context)!.toolsMcpSubCollab
                        : AppLocalizations.of(context)!.toolsMcpSubLocal,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(fontSize: 12),
                  ),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => _openAndRefresh(McpPage(ctrl: widget.ctrl)),
                ),
              ),
            ],
          ),
        );
      },
    );
  }

  Widget _sectionLabel(BuildContext context, String text) {
    return QingSectionHeader(title: text);
  }

  Widget _iconBox(Color color, IconData icon) {
    return Container(
      width: 38,
      height: 38,
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.16),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Icon(icon, color: color, size: 20),
    );
  }

  Widget _ruleTile({
    required BuildContext context,
    required Color color,
    required IconData icon,
    required String title,
    required String subtitle,
    required bool enabled,
    bool disabled = false,
    int badgeCount = 0,
    required ValueChanged<bool> onToggle,
    required VoidCallback onTap,
  }) {
    final effectiveColor =
        disabled ? Theme.of(context).colorScheme.outline : color;
    return ListTile(
      enabled: !disabled,
      leading: Badge(
        isLabelVisible: !disabled && badgeCount > 0,
        label: Text('$badgeCount'),
        child: _iconBox(effectiveColor, icon),
      ),
      title: Row(
        children: [
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontWeight: FontWeight.w600),
            ),
          ),
          if (!disabled && enabled) ...[
            const SizedBox(width: 6),
            Container(
              width: 7,
              height: 7,
              decoration: BoxDecoration(
                color: effectiveColor,
                shape: BoxShape.circle,
              ),
            ),
          ],
        ],
      ),
      subtitle: Text(
        subtitle,
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(fontSize: 12),
      ),
      trailing: Switch(
        value: disabled ? false : enabled,
        activeTrackColor: effectiveColor.withValues(alpha: 0.45),
        activeThumbColor: effectiveColor,
        onChanged: disabled ? null : onToggle,
      ),
      onTap: disabled ? null : onTap,
    );
  }
}
