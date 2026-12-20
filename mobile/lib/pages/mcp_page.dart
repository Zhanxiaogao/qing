import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 移动端 MCP（Model Context Protocol）服务器管理页：
/// - 单体模式：管理本机回环 + 独立局域网 MCP 端点、令牌、AI 独立功能、AI 调试端口、设备与调试会话；
/// - 协同模式：提示抓包与规则由桌面端托管，并展示通过 /qing/collab/mcp-info 获取的桌面端 MCP 配置引导。
class McpPage extends StatefulWidget {
  final CaptureController ctrl;

  const McpPage({super.key, required this.ctrl});

  @override
  State<McpPage> createState() => _McpPageState();
}

class _McpPageState extends State<McpPage> {
  final KernelApi _localApi = KernelApi();

  McpStatusData? _status;
  DesktopMcpInfo? _desktopInfo;
  bool _tokenEnabled = false;
  List<McpTokenItem> _tokens = const [];
  bool _aiProxyEnabled = false;
  int _aiProxyPort = 9002;
  String _aiProxyAddr = '';

  bool _loading = true;
  bool _busyLan = false;
  bool _toolsExpanded = false;
  String _loadError = '';
  String _selectedEndpointMode = 'local'; // local | lan | adb

  @override
  void initState() {
    super.initState();
    _syncLocalApiAddr();
    _refresh();
  }

  void _syncLocalApiAddr() {
    final addr = widget.ctrl.status.apiAddr.trim();
    _localApi.updateAddr(addr.isNotEmpty ? addr : '127.0.0.1:19001');
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _copy(String text, String tip) async {
    await Clipboard.setData(ClipboardData(text: text));
    _toast(tip);
  }

  Future<void> _refresh() async {
    _syncLocalApiAddr();
    setState(() {
      _loading = _status == null;
      _loadError = '';
    });
    try {
      final isCollab = widget.ctrl.prefs.mode == 'collaborative';
      final results = await Future.wait<dynamic>([
        _localApi.fetchMcpStatus(),
        _localApi.fetchMcpTokens(),
        _localApi.fetchMcpAiProxy(),
        if (isCollab && widget.ctrl.isCollabRulesActive)
          widget.ctrl.desktopApi.fetchDesktopMcpInfo()
        else
          Future<DesktopMcpInfo?>.value(null),
      ]);
      if (!mounted) return;
      final st = results[0] as McpStatusData?;
      final tokPair = results[1] as (bool, List<McpTokenItem>);
      final proxyTuple = results[2] as (bool, int, String);
      final desk = results[3] as DesktopMcpInfo?;
      setState(() {
        _status = st;
        _tokenEnabled = st?.tokenEnabled ?? tokPair.$1;
        _tokens = tokPair.$2;
        _aiProxyEnabled = proxyTuple.$1;
        _aiProxyPort = proxyTuple.$2 > 0 ? proxyTuple.$2 : 9002;
        _aiProxyAddr = proxyTuple.$3;
        _desktopInfo = desk;
        _loading = false;
        if (st != null && st.lan.enabled && st.lan.endpoints.isNotEmpty) {
          if (_selectedEndpointMode == 'local') {
            _selectedEndpointMode = 'lan';
          }
        }
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loadError = '$e';
      });
    }
  }

  String _activeEndpoint(McpStatusData st) {
    if (_selectedEndpointMode == 'lan' && st.lan.endpoints.isNotEmpty) {
      return st.lan.endpoints.first;
    }
    if (_selectedEndpointMode == 'adb') {
      final port = _portOf(st.endpoint, 19001);
      return 'http://127.0.0.1:$port/mcp';
    }
    return st.endpoint.isNotEmpty ? st.endpoint : 'http://127.0.0.1:19001/mcp';
  }

  int _portOf(String url, int fallback) {
    final uri = Uri.tryParse(url);
    if (uri != null && uri.hasPort && uri.port > 0) return uri.port;
    return fallback;
  }

  String _buildClientJson(String endpoint, bool tokenEnabled) {
    final server = <String, dynamic>{
      'url': endpoint,
      'type': 'http',
    };
    if (tokenEnabled) {
      server['headers'] = {'Authorization': LocaleController.currentL10n.mcpBearerPlaceholder};
    }
    return const JsonEncoder.withIndent('  ').convert({
      'mcpServers': {'qing': server},
    });
  }

  Future<void> _toggleLan(bool enabled) async {
    if (_busyLan) return;
    final currentPort = _status?.lan.port ?? widget.ctrl.prefs.mcpLanPort;
    setState(() => _busyLan = true);
    try {
      // 走原生通道同时完成 Go 热启停与 QingPrefs 持久化，确保重启 App 后自动恢复。
      final res = await NativeBridge.setMcpLan(
        enabled: enabled,
        port: currentPort,
        autoEnableToken: true,
      );
      final raw = (res['raw'] as String?) ?? '{}';
      final decoded = jsonDecode(raw);
      if (decoded is Map && decoded['ok'] == false) {
        _toast((decoded['error'] ?? LocaleController.currentL10n.mcpToggleLanFail).toString());
        return;
      }
      if (enabled) {
        final (_, toks) = await _localApi.fetchMcpTokens();
        if (toks.isEmpty && mounted) {
          _toast(LocaleController.currentL10n.mcpLanOnNeedToken);
        } else {
          _toast(LocaleController.currentL10n.mcpLanOnPort(currentPort));
        }
        _selectedEndpointMode = 'lan';
      } else {
        _toast(LocaleController.currentL10n.mcpLanOff);
        if (_selectedEndpointMode == 'lan') _selectedEndpointMode = 'local';
      }
      await _refresh();
    } catch (e) {
      _toast('${LocaleController.currentL10n.mcpToggleLanFail}: $e');
    } finally {
      if (mounted) setState(() => _busyLan = false);
    }
  }

  Future<void> _editLanPortDialog() async {
    final curPort = _status?.lan.port ?? widget.ctrl.prefs.mcpLanPort;
    final ctrl = TextEditingController(text: '$curPort');
    final port = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.mcpSetPortTitle),
        content: TextField(
          controller: ctrl,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(
            labelText: AppLocalizations.of(ctx)!.mcpPortLabel,
            hintText: AppLocalizations.of(ctx)!.mcpPortHintDefault,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(AppLocalizations.of(ctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () {
              final p = int.tryParse(ctrl.text.trim()) ?? 0;
              if (p < 1 || p > 65535) return;
              Navigator.pop(ctx, p);
            },
            child: Text(AppLocalizations.of(ctx)!.commonSave),
          ),
        ],
      ),
    );
    if (port == null) return;
    final enabled = _status?.lan.enabled ?? false;
    await widget.ctrl.updatePrefs({'mcpLanPort': port});
    if (enabled) {
      setState(() => _busyLan = true);
      try {
        await NativeBridge.setMcpLan(
          enabled: true,
          port: port,
          autoEnableToken: false,
        );
        _toast(LocaleController.currentL10n.mcpPortSwitched(port));
      } finally {
        if (mounted) setState(() => _busyLan = false);
      }
    } else {
      _toast(LocaleController.currentL10n.mcpPortSavedLater(port));
    }
    await _refresh();
  }

  Future<void> _createTokenDialog() async {
    final ctrl = TextEditingController();
    final name = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.mcpNewTokenTitle),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: InputDecoration(
            labelText: AppLocalizations.of(ctx)!.mcpTokenNameLabel,
            hintText: AppLocalizations.of(ctx)!.mcpTokenNameHint,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(AppLocalizations.of(ctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () {
              final v = ctrl.text.trim();
              if (v.isEmpty) return;
              Navigator.pop(ctx, v);
            },
            child: Text(AppLocalizations.of(ctx)!.composerCreateBtn),
          ),
        ],
      ),
    );
    if (name == null || name.isEmpty) return;
    final (ok, plain, err) = await _localApi.createMcpToken(name);
    if (!mounted) return;
    if (!ok) {
      _toast('${LocaleController.currentL10n.composerCreateBtn}: $err');
      return;
    }
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(AppLocalizations.of(ctx)!.mcpTokenCreatedTitle),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(ctx)!.mcpTokenCopyNowHint,
              style: TextStyle(fontSize: 12.5),
            ),
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: Theme.of(ctx).colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(8),
              ),
              child: SelectableText(
                plain,
                style: const TextStyle(fontFamily: 'monospace', fontSize: 12),
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(AppLocalizations.of(ctx)!.commonClose),
          ),
          FilledButton.icon(
            onPressed: () {
              Clipboard.setData(ClipboardData(text: plain));
              _toast(LocaleController.currentL10n.mcpCopiedPlainToken);
              Navigator.pop(ctx);
            },
            icon: const Icon(Icons.copy_rounded, size: 16),
            label: Text(AppLocalizations.of(ctx)!.mcpCopyTokenBtn),
          ),
        ],
      ),
    );
    await _refresh();
  }

  Future<void> _editAiProxyDialog() async {
    var enabled = _aiProxyEnabled;
    final ctrl = TextEditingController(text: '$_aiProxyPort');
    final res = await showDialog<(bool, int)>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => AlertDialog(
          title: Text(AppLocalizations.of(ctx)!.mcpAiPortTitle),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(AppLocalizations.of(ctx)!.mcpAiPortEnable),
                subtitle: Text(AppLocalizations.of(ctx)!.mcpAiPortEnableSub),
                value: enabled,
                onChanged: (v) => setS(() => enabled = v),
              ),
              TextField(
                controller: ctrl,
                enabled: enabled,
                keyboardType: TextInputType.number,
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(ctx)!.mcpPortLabel,
                  hintText: AppLocalizations.of(ctx)!.mcpDefaultPort9002,
                ),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: Text(AppLocalizations.of(ctx)!.commonCancel),
            ),
            FilledButton(
              onPressed: () {
                final p = int.tryParse(ctrl.text.trim()) ?? _aiProxyPort;
                if (enabled && (p < 1 || p > 65535)) return;
                Navigator.pop(ctx, (enabled, p));
              },
              child: Text(AppLocalizations.of(ctx)!.commonSave),
            ),
          ],
        ),
      ),
    );
    if (res == null) return;
    final (ok, addr, err) =
        await _localApi.setMcpAiProxy(enabled: res.$1, port: res.$2);
    if (!ok) {
      _toast(LocaleController.currentL10n.mcpAiPortFail(err));
      return;
    }
    _toast(res.$1 ? LocaleController.currentL10n.mcpAiPortOn(addr) : LocaleController.currentL10n.mcpAiPortOff);
    await _refresh();
  }

  Future<void> _openDevicesSheet() async {
    var devices = await _localApi.fetchMcpDevices();
    if (!mounted) return;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => DraggableScrollableSheet(
          expand: false,
          initialChildSize: 0.65,
          maxChildSize: 0.9,
          builder: (ctx, scrollCtrl) => Column(
            children: [
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        AppLocalizations.of(ctx)!.mcpDevicesTitle,
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    TextButton.icon(
                      onPressed: () async {
                        final list = await _localApi.syncMcpDevices();
                        setS(() => devices = list);
                      },
                      icon: const Icon(Icons.refresh_rounded, size: 18),
                      label: Text(AppLocalizations.of(ctx)!.commonRefresh),
                    ),
                  ],
                ),
              ),
              const Divider(height: 1),
              Expanded(
                child: devices.isEmpty
                    ? Center(child: Text(AppLocalizations.of(ctx)!.mcpNoDevices))
                    : ListView.separated(
                        controller: scrollCtrl,
                        itemCount: devices.length,
                        separatorBuilder: (_, _) => const Divider(height: 1),
                        itemBuilder: (ctx, i) {
                          final d = devices[i];
                          return ListTile(
                            leading: IconButton(
                              icon: Icon(
                                d.pinned
                                    ? Icons.star_rounded
                                    : Icons.star_border_rounded,
                                color: d.pinned ? Colors.amber : null,
                              ),
                              onPressed: () async {
                                final ok = await _localApi.updateMcpDevice(
                                  d.id,
                                  pinned: !d.pinned,
                                );
                                if (!ok) return;
                                final list = await _localApi.fetchMcpDevices();
                                setS(() => devices = list);
                              },
                            ),
                            title: Text(d.displayName),
                            subtitle: Text(
                              AppLocalizations.of(ctx)!.mcpDeviceMeta(d.ip.isNotEmpty ? d.ip : d.id, d.rules),
                              style: const TextStyle(fontSize: 12),
                            ),
                            trailing: IconButton(
                              icon: const Icon(Icons.edit_outlined, size: 18),
                              onPressed: () async {
                                final c = TextEditingController(text: d.name);
                                final name = await showDialog<String>(
                                  context: ctx,
                                  builder: (dCtx) => AlertDialog(
                                    title: Text(AppLocalizations.of(ctx)!.mcpEditAliasTitle),
                                    content: TextField(
                                      controller: c,
                                      autofocus: true,
                                      decoration: InputDecoration(
                                        labelText: AppLocalizations.of(ctx)!.mcpAliasLabel,
                                      ),
                                    ),
                                    actions: [
                                      TextButton(
                                        onPressed: () => Navigator.pop(dCtx),
                                        child: Text(AppLocalizations.of(ctx)!.commonCancel),
                                      ),
                                      FilledButton(
                                        onPressed: () => Navigator.pop(
                                          dCtx,
                                          c.text.trim(),
                                        ),
                                        child: Text(AppLocalizations.of(ctx)!.commonSave),
                                      ),
                                    ],
                                  ),
                                );
                                if (name == null) return;
                                final ok = await _localApi.updateMcpDevice(
                                  d.id,
                                  name: name,
                                );
                                if (!ok) return;
                                final list = await _localApi.fetchMcpDevices();
                                setS(() => devices = list);
                              },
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
    await _refresh();
  }

  Future<void> _openAiRulesAndChangesSheet() async {
    var rules = await _localApi.fetchMcpAiRules();
    var changes = await _localApi.fetchMcpAiChanges();
    if (!mounted) return;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => DraggableScrollableSheet(
          expand: false,
          initialChildSize: 0.7,
          maxChildSize: 0.92,
          builder: (ctx, scrollCtrl) => ListView(
            controller: scrollCtrl,
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 24),
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      AppLocalizations.of(ctx)!.mcpAiIndepSheetTitle,
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: rules.isEmpty && changes.isEmpty
                        ? null
                        : () async {
                            final ok = await showDangerConfirmDialog(
                              ctx,
                              title: AppLocalizations.of(ctx)!.mcpClearAiTitle,
                              message: AppLocalizations.of(ctx)!.mcpClearAiMsg,
                              confirmLabel: LocaleController.currentL10n.commonClear,
                            );
                            if (!ok) return;
                            await _localApi.clearMcpAiRules();
                            setS(() {
                              rules = const [];
                              changes = const [];
                            });
                          },
                    child: Text(AppLocalizations.of(ctx)!.historyStorageClearAllBtn),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                AppLocalizations.of(ctx)!.mcpIndepRulesSec(rules.length),
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 6),
              if (rules.isEmpty)
                Padding(
                  padding: EdgeInsets.symmetric(vertical: 12),
                  child: Text(AppLocalizations.of(ctx)!.mcpNoIndepRules, style: const TextStyle(fontSize: 12.5)),
                )
              else
                ...rules.map(
                  (r) => ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    title: Text(r.name.isNotEmpty ? r.name : r.id),
                    subtitle: Text(
                      '${r.feature} · ${r.ip.isNotEmpty ? r.ip : (r.deviceId.isNotEmpty ? r.deviceId : AppLocalizations.of(ctx)!.mcpAllDevices)}',
                    ),
                    trailing: TextButton(
                      onPressed: () async {
                        await _localApi.clearMcpAiRules(
                          feature: r.feature,
                          id: r.id,
                        );
                        final next = await _localApi.fetchMcpAiRules();
                        setS(() => rules = next);
                      },
                      child: Text(AppLocalizations.of(ctx)!.commonDelete),
                    ),
                  ),
                ),
              const Divider(height: 24),
              Text(
                AppLocalizations.of(ctx)!.mcpAiChangesSec(changes.length),
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 6),
              if (changes.isEmpty)
                Padding(
                  padding: EdgeInsets.symmetric(vertical: 12),
                  child: Text(AppLocalizations.of(ctx)!.mcpNoChanges, style: const TextStyle(fontSize: 12.5)),
                )
              else
                ...changes.map(
                  (c) => ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    title: Text(c.summary.isNotEmpty ? c.summary : c.id),
                    subtitle: Text('${c.feature} ${c.at}'.trim()),
                    trailing: FilledButton.tonal(
                      onPressed: () async {
                        final (ok, err) = await _localApi.revertMcpAiChange(c.id);
                        if (!ok) {
                          _toast(LocaleController.currentL10n.mcpRestoreFail(err));
                          return;
                        }
                        final next = await _localApi.fetchMcpAiChanges();
                        setS(() => changes = next);
                      },
                      child: Text(AppLocalizations.of(ctx)!.mcpRestoreBtn),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
    await _refresh();
  }

  @override
  Widget build(BuildContext context) {
    final isCollab = widget.ctrl.prefs.mode == 'collaborative';
    final st = _status;
    final theme = Theme.of(context);
    final batteryOk = widget.ctrl.status.batteryOptIgnored;

    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context)!.mcpTitle),
        actions: [
          IconButton(
            tooltip: AppLocalizations.of(context)!.diagnosticsRefreshTip,
            onPressed: _refresh,
            icon: const Icon(Icons.refresh_rounded),
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _loadError.isNotEmpty && st == null
              ? RulesLoadErrorView(
                  title: AppLocalizations.of(context)!.mcpLoadFailTitle,
                  message: _loadError,
                  onRetry: _refresh,
                )
              : RefreshIndicator(
                  onRefresh: _refresh,
                  child: ListView(
                    padding: const EdgeInsets.fromLTRB(12, 8, 12, 28),
                    children: [
                      if (isCollab) _buildCollabCard(theme),
                      if (st != null) ...[
                        _buildEndpointCard(theme, st, batteryOk),
                        const SizedBox(height: 12),
                        _buildTokenCard(theme),
                        const SizedBox(height: 12),
                        if (st.aiIndependent != null) ...[
                          _buildAiIndependentCard(theme, st.aiIndependent!),
                          const SizedBox(height: 12),
                        ],
                        _buildToolsCard(theme, st),
                        const SizedBox(height: 12),
                        _buildAuditCard(theme, st),
                      ],
                    ],
                  ),
                ),
    );
  }

  Widget _buildCollabCard(ThemeData theme) {
    final d = _desktopInfo;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        color: theme.colorScheme.primaryContainer.withValues(alpha: 0.45),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(Icons.laptop_windows_rounded,
                      size: 18, color: theme.colorScheme.primary),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      AppLocalizations.of(context)!.mcpCollabHosted,
                      style: TextStyle(fontWeight: FontWeight.w700),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              if (d != null) ...[
                Text(
                  AppLocalizations.of(context)!.mcpDeskSummary(d.desktopName.isNotEmpty ? d.desktopName : 'qing Desktop', d.available ? AppLocalizations.of(context)!.mcpReady : AppLocalizations.of(context)!.mcpUnavailable, d.toolCount, d.tokenEnabled ? AppLocalizations.of(context)!.mcpTokenOn : AppLocalizations.of(context)!.mcpTokenOff),
                  style: const TextStyle(fontSize: 12.5),
                ),
                const SizedBox(height: 8),
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: theme.colorScheme.surface.withValues(alpha: 0.8),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: SelectableText(
                    d.endpoint,
                    style:
                        const TextStyle(fontFamily: 'monospace', fontSize: 12),
                  ),
                ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  children: [
                    FilledButton.tonalIcon(
                      onPressed: () =>
                          _copy(d.endpoint, AppLocalizations.of(context)!.mcpCopiedDeskEp),
                      icon: const Icon(Icons.copy_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.mcpCopyAddrBtn),
                    ),
                    OutlinedButton.icon(
                      onPressed: () => _copy(
                        _buildClientJson(d.endpoint, d.tokenEnabled),
                        AppLocalizations.of(context)!.mcpCopiedDeskJson,
                      ),
                      icon: const Icon(Icons.code_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.mcpCopyJsonBtn),
                    ),
                  ],
                ),
              ] else
                Text(
                  AppLocalizations.of(context)!.mcpDeskMetaMissing,
                  style: TextStyle(fontSize: 12.5),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildEndpointCard(ThemeData theme, McpStatusData st, bool batteryOk) {
    final activeEp = _activeEndpoint(st);
    final cfgJson = _buildClientJson(activeEp, _tokenEnabled);
    final adbCmd =
        'adb forward tcp:${_portOf(st.endpoint, 19001)} tcp:${_portOf(st.endpoint, 19001)}';

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  st.available ? Icons.check_circle_rounded : Icons.error_outline,
                  color: st.available
                      ? const Color(0xFF10B981)
                      : theme.colorScheme.error,
                  size: 18,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    st.available
                        ? (st.clients > 0
                            ? AppLocalizations.of(context)!.mcpClientsRunning(st.clients)
                            : AppLocalizations.of(context)!.mcpServiceReadyIdle)
                        : '${AppLocalizations.of(context)!.mcpUnavailable}: ${st.error}',
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
              ],
            ),
            const Divider(height: 20),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(AppLocalizations.of(context)!.mcpLanListenTitle),
              subtitle: Text(
                st.lan.enabled
                    ? AppLocalizations.of(context)!.mcpLanListenOnSub(st.lan.port)
                    : AppLocalizations.of(context)!.mcpLanListenOffSub,
                style: const TextStyle(fontSize: 12),
              ),
              value: st.lan.enabled,
              onChanged: _busyLan ? null : _toggleLan,
            ),
            Row(
              children: [
                Text(
                  AppLocalizations.of(context)!.mcpLanPortDisplay(st.lan.port),
                  style: const TextStyle(fontSize: 12.5),
                ),
                const SizedBox(width: 8),
                TextButton(
                  onPressed: _busyLan ? null : _editLanPortDialog,
                  child: Text(AppLocalizations.of(context)!.mcpChangePortBtn),
                ),
              ],
            ),
            if (st.lan.enabled && !batteryOk)
              Container(
                margin: const EdgeInsets.only(bottom: 10),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: Colors.amber.withValues(alpha: 0.14),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Row(
                  children: [
                    const Icon(Icons.battery_alert_rounded,
                        size: 18, color: Colors.amber),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        AppLocalizations.of(context)!.mcpBatteryTip,
                        style: TextStyle(fontSize: 12),
                      ),
                    ),
                    TextButton(
                      onPressed: () async {
                        await NativeBridge.requestIgnoreBatteryOptimizations();
                      },
                      child: Text(AppLocalizations.of(context)!.permissionsGoSettings),
                    ),
                  ],
                ),
              ),
            const SizedBox(height: 6),
            QingSegmentedTabs<String>(
              items: [
                ('local', AppLocalizations.of(context)!.mcpSegLocal),
                ('lan', AppLocalizations.of(context)!.mcpSegLan),
                ('adb', 'ADB'),
              ],
              selected: _selectedEndpointMode,
              disabledValues: (st.lan.enabled && st.lan.endpoints.isNotEmpty)
                  ? const {}
                  : const {'lan'},
              onChanged: (mode) {
                setState(() => _selectedEndpointMode = mode);
              },
            ),
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(8),
              ),
              child: SelectableText(
                activeEp,
                style: const TextStyle(fontFamily: 'monospace', fontSize: 12),
              ),
            ),
            if (_selectedEndpointMode == 'adb') ...[
              const SizedBox(height: 6),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      adbCmd,
                      style: const TextStyle(
                        fontFamily: 'monospace',
                        fontSize: 11.5,
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: () => _copy(adbCmd, AppLocalizations.of(context)!.mcpCopiedAdb),
                    child: Text(AppLocalizations.of(context)!.commonCopy),
                  ),
                ],
              ),
            ],
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(8),
              ),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: SelectableText(
                  cfgJson,
                  style: const TextStyle(fontFamily: 'monospace', fontSize: 11.5),
                ),
              ),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                FilledButton.icon(
                  onPressed: () => _copy(cfgJson, AppLocalizations.of(context)!.mcpCopiedJsonCfg),
                  icon: const Icon(Icons.copy_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.mcpCopyJsonCfgBtn),
                ),
                OutlinedButton.icon(
                  onPressed: () => _copy(activeEp, AppLocalizations.of(context)!.mcpCopiedEp),
                  icon: const Icon(Icons.link_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.mcpCopyUrlBtn),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildTokenCard(ThemeData theme) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.mcpTokensSecTitle,
                    style: TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                FilledButton.tonalIcon(
                  onPressed: _createTokenDialog,
                  icon: const Icon(Icons.add_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.mcpNewBtn),
                ),
              ],
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(AppLocalizations.of(context)!.mcpBearerToggleTitle),
              subtitle: Text(
                _tokenEnabled
                    ? AppLocalizations.of(context)!.mcpBearerOnSub
                    : AppLocalizations.of(context)!.mcpBearerOffSub,
                style: const TextStyle(fontSize: 12),
              ),
              value: _tokenEnabled,
              onChanged: (v) async {
                final ok = await _localApi.setMcpTokenEnabled(v);
                if (!ok) {
                  _toast(LocaleController.currentL10n.mcpBearerToggleFail);
                  return;
                }
                setState(() => _tokenEnabled = v);
                await _refresh();
              },
            ),
            if (_tokens.isEmpty)
              Padding(
                padding: EdgeInsets.symmetric(vertical: 8),
                child: Text(
                  AppLocalizations.of(context)!.mcpNoTokensHint,
                  style: TextStyle(fontSize: 12.5),
                ),
              )
            else
              ..._tokens.map(
                (t) => ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Text(t.name, style: const TextStyle(fontWeight: FontWeight.w600)),
                  subtitle: Text(
                    AppLocalizations.of(context)!.mcpTokenMeta(t.masked, t.useCount, t.lastUsedAt.isEmpty ? AppLocalizations.of(context)!.mcpTokenNoUse : ''),
                    style: const TextStyle(fontSize: 11.5),
                  ),
                  trailing: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      IconButton(
                        tooltip: AppLocalizations.of(context)!.mcpCopyPlainTip,
                        icon: const Icon(Icons.copy_rounded, size: 18),
                        onPressed: () async {
                          final plain = await _localApi.revealMcpToken(t.id);
                          if (plain == null || plain.isEmpty) {
                            _toast(LocaleController.currentL10n.mcpReadTokenFail);
                            return;
                          }
                          await _copy(plain, LocaleController.currentL10n.mcpCopiedTokenNamed(t.name));
                        },
                      ),
                      IconButton(
                        tooltip: AppLocalizations.of(context)!.commonDelete,
                        icon: const Icon(Icons.delete_outline_rounded, size: 18),
                        onPressed: () async {
                          final ok = await showDangerConfirmDialog(
                            context,
                            title: AppLocalizations.of(context)!.mcpDeleteTokenTitle,
                            message: AppLocalizations.of(context)!.mcpDeleteTokenMsg(t.name),
                          );
                          if (!ok) return;
                          await _localApi.deleteMcpToken(t.id);
                          await _refresh();
                        },
                      ),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _buildAiIndependentCard(ThemeData theme, McpAiIndependent ai) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(context)!.mcpAiIndepSec,
              style: TextStyle(fontWeight: FontWeight.w700),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(AppLocalizations.of(context)!.mcpAiIsolationTitle),
              subtitle: Text(
                AppLocalizations.of(context)!.mcpAiIsolationSub,
                style: TextStyle(fontSize: 12),
              ),
              value: ai.enabled,
              onChanged: (v) async {
                await _localApi.updateMcpAiIndependent(enabled: v);
                await _refresh();
              },
            ),
            Wrap(
              spacing: 8,
              runSpacing: 6,
              children: ai.features
                  .map(
                    (f) => FilterChip(
                      key: ValueKey(f.key),
                      label: Text(
                        f.count > 0 ? '${f.nameCn} (${f.count})' : f.nameCn,
                        style: TextStyle(
                          fontWeight: FontWeight.w600,
                          color: f.checked
                              ? inkOnAccent(theme.colorScheme.primary)
                              : null,
                        ),
                      ),
                      selected: f.checked,
                      showCheckmark: false,
                      chipAnimationStyle: kQingChipNoJumpAnimation,
                      onSelected: (sel) async {
                        await _localApi.updateMcpAiIndependent(
                          feature: f.key,
                          checked: sel,
                        );
                        await _refresh();
                      },
                    ),
                  )
                  .toList(),
            ),
            const Divider(height: 20),
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.alt_route_rounded, size: 20),
              title: Text(AppLocalizations.of(context)!.mcpAiPortTitle),
              subtitle: Text(
                _aiProxyAddr.isNotEmpty
                    ? AppLocalizations.of(context)!.mcpAiPortListening(_aiProxyAddr)
                    : AppLocalizations.of(context)!.mcpAiPortClosed(_aiProxyPort),
                style: const TextStyle(fontSize: 12),
              ),
              trailing: TextButton(
                onPressed: _editAiProxyDialog,
                child: Text(AppLocalizations.of(context)!.mcpConfigBtn),
              ),
            ),
            if (ai.sessions.isNotEmpty) ...[
              const SizedBox(height: 6),
              ...ai.sessions.map(
                (s) => ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.bug_report_outlined, size: 20),
                  title: Text(AppLocalizations.of(context)!.mcpDebugSession(s.id)),
                  subtitle: Text(s.note.isNotEmpty ? s.note : s.deviceId),
                  trailing: TextButton(
                    onPressed: () async {
                      await _localApi.endMcpAiSession(s.id);
                      await _refresh();
                    },
                    child: Text(AppLocalizations.of(context)!.mcpEndBtn),
                  ),
                ),
              ),
            ],
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                OutlinedButton.icon(
                  onPressed: _openDevicesSheet,
                  icon: const Icon(Icons.devices_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.mcpManageDevicesCount(ai.devices.length)),
                ),
                OutlinedButton.icon(
                  onPressed: _openAiRulesAndChangesSheet,
                  icon: const Icon(Icons.rule_rounded, size: 16),
                  label: Text(
                    ai.changes > 0
                        ? AppLocalizations.of(context)!.mcpIndepRulesChanges(ai.changes)
                        : AppLocalizations.of(context)!.mcpIndepRulesShort,
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildToolsCard(ThemeData theme, McpStatusData st) {
    final visibleTools =
        _toolsExpanded ? st.tools : st.tools.take(8).toList(growable: false);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.mcpToolsSec(st.tools.length),
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                if (st.tools.length > 8)
                  TextButton(
                    onPressed: () =>
                        setState(() => _toolsExpanded = !_toolsExpanded),
                    child: Text(_toolsExpanded ? AppLocalizations.of(context)!.wsCollapse : AppLocalizations.of(context)!.uiKitExpandAll),
                  ),
              ],
            ),
            const SizedBox(height: 6),
            if (st.tools.isEmpty)
              Text(AppLocalizations.of(context)!.mcpNoTools, style: const TextStyle(fontSize: 12.5))
            else
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: visibleTools.map((t) {
                  final shortName = t.startsWith('qing_') ? t.substring(5) : t;
                  final cn = st.toolLabels[t] ?? st.toolLabels[shortName] ?? '';
                  return Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 5,
                    ),
                    decoration: BoxDecoration(
                      color: theme.colorScheme.surfaceContainerHighest,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      cn.isNotEmpty ? '$cn $t' : t,
                      style: const TextStyle(fontSize: 11.5),
                    ),
                  );
                }).toList(),
              ),
          ],
        ),
      ),
    );
  }

  Widget _buildAuditCard(ThemeData theme, McpStatusData st) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.mcpAuditSec(st.audit.length),
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                TextButton(
                  onPressed: st.audit.isEmpty
                      ? null
                      : () async {
                          await _localApi.clearMcpAudit();
                          await _refresh();
                        },
                  child: Text(AppLocalizations.of(context)!.commonClear),
                ),
              ],
            ),
            if (st.audit.isEmpty)
              Padding(
                padding: EdgeInsets.symmetric(vertical: 8),
                child: Text(AppLocalizations.of(context)!.mcpNoAudit, style: const TextStyle(fontSize: 12.5)),
              )
            else
              ...st.audit.reversed.take(50).map((a) {
                final color = a.result == 'ok'
                    ? const Color(0xFF10B981)
                    : (a.result == 'denied' ? Colors.amber : theme.colorScheme.error);
                return Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Row(
                    children: [
                      Text(
                        a.at,
                        style: const TextStyle(
                          fontFamily: 'monospace',
                          fontSize: 11,
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          a.args.isNotEmpty
                              ? '${a.tool} (${a.args.join(",")})'
                              : a.tool,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 12),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        a.result,
                        style: TextStyle(
                          fontSize: 11,
                          fontWeight: FontWeight.w600,
                          color: color,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '${a.durationMs}ms',
                        style: const TextStyle(fontSize: 11),
                      ),
                    ],
                  ),
                );
              }),
          ],
        ),
      ),
    );
  }
}
