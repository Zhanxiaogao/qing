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
          content: Text((res['error'] as String?) ?? '请先授予悬浮窗权限'),
        ),
      );
    }
  }

  Future<void> _showSyncToLocalSheet() async {
    if (!widget.ctrl.isCollabRulesActive) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('请先在「协同」页配对桌面端后再同步规则')),
      );
      return;
    }
    setState(() => _syncing = true);
    final bundle = await widget.ctrl.desktopApi.fetchCollabRulesBundle();
    if (!mounted) return;
    setState(() => _syncing = false);
    if (bundle == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('无法连接桌面端拉取规则，请确认电脑端 qing 已启动')),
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
                    const Text(
                      '同步桌面端规则到本机',
                      style:
                          TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      '勾选要保存到手机本地的规则模块，切回单体抓包模式后即可使用。',
                      style: TextStyle(
                        fontSize: 12.5,
                        color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 10),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text('重写规则 ($deskRwCount 条)'),
                      value: syncRw,
                      onChanged: (v) => setModalState(() => syncRw = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text('断点拦截 ($deskBpCount 条)'),
                      value: syncBp,
                      onChanged: (v) => setModalState(() => syncBp = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text('网关控制 ($deskGwCount 条)'),
                      value: syncGw,
                      onChanged: (v) => setModalState(() => syncGw = v ?? false),
                    ),
                    CheckboxListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text('网速限制 ($deskThCount 条)'),
                      value: syncTh,
                      onChanged: (v) => setModalState(() => syncTh = v ?? false),
                    ),
                    if (bundle.autoHighlightJson != null)
                      CheckboxListTile(
                        dense: true,
                        contentPadding: EdgeInsets.zero,
                        title: const Text('自动高亮规则'),
                        value: syncAutoHl,
                        onChanged: (v) =>
                            setModalState(() => syncAutoHl = v ?? false),
                      ),
                    if (bundle.sslProxyingJson != null)
                      CheckboxListTile(
                        dense: true,
                        contentPadding: EdgeInsets.zero,
                        title: const Text('SSL 代理策略'),
                        value: syncSsl,
                        onChanged: (v) =>
                            setModalState(() => syncSsl = v ?? false),
                      ),
                    const SizedBox(height: 8),
                    QingSegmentedTabs<bool>(
                      items: const [
                        (false, '合并追加'),
                        (true, '覆盖本机'),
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
                        label: const Text(
                          '立即同步到本机',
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
                ? ((res['message'] as String?) ?? '同步成功')
                : ((res['error'] as String?) ?? '同步失败'),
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
            title: const Text('调试与拦截工具'),
            actions: [
              if (!isCollab)
                IconButton(
                  tooltip: '刷新规则状态',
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
                                    ? '协同模式 · 由桌面端「$desktopLabel」控制'
                                    : '协同模式 · 由桌面端统一控制',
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
                          '协同模式下，重写、断点、网关、网速限制全部走桌面端设置，手机端对应项已置灰禁用。',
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
                              label: const Text('手动同步桌面端规则到本机'),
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
                      '有 $pendingBp 条断点正在挂起等待处理',
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        color: Color(0xFFEF4444),
                      ),
                    ),
                    subtitle: const Text('点击立即进入断点执行器编辑、放行或中止'),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () => _openAndRefresh(
                      BreakpointPage(ctrl: widget.ctrl, initialTab: 0),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
              ],
              _sectionLabel(context, '调试工具'),
              const SizedBox(height: 8),
              Card(
                child: Column(
                  children: [
                    ListTile(
                      leading: _iconBox(accent, Icons.send_rounded),
                      title: const Text('REST 请求构造器',
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: const Text('手动构造或编辑请求，经内嵌代理发送并即时查看响应'),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => _openAndRefresh(
                        ComposerPage(ctrl: widget.ctrl),
                      ),
                    ),
                    const Divider(),
                    ListTile(
                      leading: _iconBox(
                          const Color(0xFF3B82F6), Icons.history_rounded),
                      title: const Text('历史记录与归档互通',
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: const Text('归档快照、星标管理、导出 HAR / .flow 或导入浏览'),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => _openAndRefresh(
                        HistoryPage(ctrl: widget.ctrl),
                      ),
                    ),
                    const Divider(),
                    SwitchListTile(
                      secondary: _iconBox(const Color(0xFF10B981),
                          Icons.picture_in_picture_alt_rounded),
                      title: const Text('系统悬浮窗',
                          style: TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: Text(widget.ctrl.overlayRunning
                          ? '已开启 · 支持拖拽、展开最近请求及断点红点闪烁提醒'
                          : '按需开启，不启动时零占用'),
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
                    ? '拦截与网络控制（协同模式下已置灰，只走桌面端设置）'
                    : '拦截与网络控制（本机嵌入式内核生效）',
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
                        title: '重写规则',
                        subtitle: isCollab
                            ? '协同模式下由桌面端统一控制'
                            : '已配置 $_rwCount 条 · 实时改写请求/响应头、正文或重定向',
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
                              const SnackBar(
                                content: Text('保存重写总开关失败，请确认本地内核已就绪'),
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
                        title: '断点拦截',
                        subtitle: isCollab
                            ? '协同模式下由桌面端统一控制'
                            : (pendingBp > 0
                                ? '挂起中 $pendingBp 条 · 共 $_bpCount 条规则'
                                : '已配置 $_bpCount 条 · 支持实时挂起编辑与放行/中止'),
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
                              const SnackBar(
                                  content: Text(
                                      '读取断点配置失败，已取消开关修改（防止覆盖既有规则）')),
                            );
                            return;
                          }
                          st.enabled = v;
                          final err = await activeApi.saveBreakpoints(st);
                          if (err != null && mounted) {
                            setState(() => _bpEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text('保存断点开关失败：$err')),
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
                        title: '网关控制',
                        subtitle: isCollab
                            ? '协同模式下由桌面端统一控制'
                            : '已配置 $_gwCount 条 · 域名/IP/HTTP 绕行、屏蔽或挂起超时',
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
                              const SnackBar(
                                  content: Text(
                                      '读取网关配置失败，已取消开关修改（防止覆盖既有规则）')),
                            );
                            return;
                          }
                          gw.enabled = v;
                          final err = await activeApi.saveGateway(gw);
                          if (err != null && mounted) {
                            setState(() => _gwEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text('保存网关开关失败：$err')),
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
                        title: '网速限制 / 弱网模拟',
                        subtitle: isCollab
                            ? '协同模式下由桌面端统一控制'
                            : '已配置 $_thCount 条 · 2G/3G/弱网/离线预设与接口延迟放行',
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
                              const SnackBar(
                                  content: Text(
                                      '读取网速限制配置失败，已取消开关修改（防止覆盖既有规则）')),
                            );
                            return;
                          }
                          th.enabled = v;
                          final err = await activeApi.saveThrottle(th);
                          if (err != null && mounted) {
                            setState(() => _thEnabled = prev);
                            messenger.showSnackBar(
                              SnackBar(content: Text('保存网速限制开关失败：$err')),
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
                        title: const Text(
                          '自动高亮规则',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w600),
                        ),
                        subtitle: Text(
                          isCollab
                              ? '协同模式下由桌面端统一控制'
                              : '按方法 / 状态码 / 类型 / 拦截器自动为会话上色或划线',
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
                        title: const Text(
                          'SSL 代理与自动绕过',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w600),
                        ),
                        subtitle: Text(
                          isCollab
                              ? '协同模式下由桌面端统一控制'
                              : '域名包含/排除解密策略与 Pinning 拒认自动绕过表',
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
              _sectionLabel(context, 'AI 与自动化'),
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
                      const Expanded(
                        child: Text(
                          'MCP 服务器',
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
                          child: const Text(
                            '局域网已开',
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
                        ? '协同模式：查看桌面端 MCP 配置与本机端点状态'
                        : '暴露 18 个抓包/规则 MCP 工具，支持局域网、令牌与 AI 独立配置',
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
