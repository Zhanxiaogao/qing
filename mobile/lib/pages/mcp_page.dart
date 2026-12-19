import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../widgets/confirm_dialog.dart';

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
      server['headers'] = {'Authorization': 'Bearer 您的令牌'};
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
        _toast((decoded['error'] ?? '切换局域网 MCP 失败').toString());
        return;
      }
      if (enabled) {
        final (_, toks) = await _localApi.fetchMcpTokens();
        if (toks.isEmpty && mounted) {
          _toast('已开启局域网 MCP 并启用访问令牌校验，请先创建一条令牌');
        } else {
          _toast('已开启局域网 MCP（端口 $currentPort）');
        }
        _selectedEndpointMode = 'lan';
      } else {
        _toast('已关闭局域网 MCP');
        if (_selectedEndpointMode == 'lan') _selectedEndpointMode = 'local';
      }
      await _refresh();
    } catch (e) {
      _toast('切换局域网 MCP 失败：$e');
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
        title: const Text('设置局域网 MCP 端口'),
        content: TextField(
          controller: ctrl,
          keyboardType: TextInputType.number,
          decoration: const InputDecoration(
            labelText: '监听端口 (1–65535)',
            hintText: '默认 19002（与本地管理端口隔离）',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              final p = int.tryParse(ctrl.text.trim()) ?? 0;
              if (p < 1 || p > 65535) return;
              Navigator.pop(ctx, p);
            },
            child: const Text('保存'),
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
        _toast('已切换局域网 MCP 端口为 $port');
      } finally {
        if (mounted) setState(() => _busyLan = false);
      }
    } else {
      _toast('端口已保存为 $port，开启局域网 MCP 后生效');
    }
    await _refresh();
  }

  Future<void> _createTokenDialog() async {
    final ctrl = TextEditingController();
    final name = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('新建 MCP 访问令牌'),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: const InputDecoration(
            labelText: '令牌名称',
            hintText: '例如：Cursor / Claude Code / 办公室电脑',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              final v = ctrl.text.trim();
              if (v.isEmpty) return;
              Navigator.pop(ctx, v);
            },
            child: const Text('创建'),
          ),
        ],
      ),
    );
    if (name == null || name.isEmpty) return;
    final (ok, plain, err) = await _localApi.createMcpToken(name);
    if (!mounted) return;
    if (!ok) {
      _toast('创建失败：$err');
      return;
    }
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('令牌已创建'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text(
              '请立即复制保存（已使用 Android Keystore 加密存储）：',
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
            child: const Text('关闭'),
          ),
          FilledButton.icon(
            onPressed: () {
              Clipboard.setData(ClipboardData(text: plain));
              _toast('已复制令牌明文');
              Navigator.pop(ctx);
            },
            icon: const Icon(Icons.copy_rounded, size: 16),
            label: const Text('复制令牌'),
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
          title: const Text('AI 调试端口'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('启用独立调试端口'),
                subtitle: const Text('经过该端口的请求会自动标记为 AI 来源'),
                value: enabled,
                onChanged: (v) => setS(() => enabled = v),
              ),
              TextField(
                controller: ctrl,
                enabled: enabled,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(
                  labelText: '监听端口 (1–65535)',
                  hintText: '默认 9002',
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
              onPressed: () {
                final p = int.tryParse(ctrl.text.trim()) ?? _aiProxyPort;
                if (enabled && (p < 1 || p > 65535)) return;
                Navigator.pop(ctx, (enabled, p));
              },
              child: const Text('保存'),
            ),
          ],
        ),
      ),
    );
    if (res == null) return;
    final (ok, addr, err) =
        await _localApi.setMcpAiProxy(enabled: res.$1, port: res.$2);
    if (!ok) {
      _toast('设置 AI 调试端口失败：$err');
      return;
    }
    _toast(res.$1 ? 'AI 调试端口已开启：$addr' : 'AI 调试端口已关闭');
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
                    const Expanded(
                      child: Text(
                        '设备管理',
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
                      label: const Text('刷新'),
                    ),
                  ],
                ),
              ),
              const Divider(height: 1),
              Expanded(
                child: devices.isEmpty
                    ? const Center(child: Text('暂未识别到设备'))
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
                              '${d.ip.isNotEmpty ? d.ip : d.id} · ${d.rules} 条规则',
                              style: const TextStyle(fontSize: 12),
                            ),
                            trailing: IconButton(
                              icon: const Icon(Icons.edit_outlined, size: 18),
                              onPressed: () async {
                                final c = TextEditingController(text: d.name);
                                final name = await showDialog<String>(
                                  context: ctx,
                                  builder: (dCtx) => AlertDialog(
                                    title: const Text('修改设备别名'),
                                    content: TextField(
                                      controller: c,
                                      autofocus: true,
                                      decoration: const InputDecoration(
                                        labelText: '别名',
                                      ),
                                    ),
                                    actions: [
                                      TextButton(
                                        onPressed: () => Navigator.pop(dCtx),
                                        child: const Text('取消'),
                                      ),
                                      FilledButton(
                                        onPressed: () => Navigator.pop(
                                          dCtx,
                                          c.text.trim(),
                                        ),
                                        child: const Text('保存'),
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
                  const Expanded(
                    child: Text(
                      'AI 独立规则与改动台账',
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
                              title: '清空 AI 独立配置',
                              message: '将清空所有 AI 独立规则及还原记录，不可撤销。',
                              confirmLabel: '清空',
                            );
                            if (!ok) return;
                            await _localApi.clearMcpAiRules();
                            setS(() {
                              rules = const [];
                              changes = const [];
                            });
                          },
                    child: const Text('全部清空'),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                '独立规则（${rules.length}）',
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 6),
              if (rules.isEmpty)
                const Padding(
                  padding: EdgeInsets.symmetric(vertical: 12),
                  child: Text('暂无 AI 独立规则', style: TextStyle(fontSize: 12.5)),
                )
              else
                ...rules.map(
                  (r) => ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    title: Text(r.name.isNotEmpty ? r.name : r.id),
                    subtitle: Text(
                      '${r.feature} · ${r.ip.isNotEmpty ? r.ip : (r.deviceId.isNotEmpty ? r.deviceId : '全设备')}',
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
                      child: const Text('删除'),
                    ),
                  ),
                ),
              const Divider(height: 24),
              Text(
                'AI 改过你的规则（${changes.length}）',
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 6),
              if (changes.isEmpty)
                const Padding(
                  padding: EdgeInsets.symmetric(vertical: 12),
                  child: Text('暂无改动记录', style: TextStyle(fontSize: 12.5)),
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
                          _toast('还原失败：$err');
                          return;
                        }
                        final next = await _localApi.fetchMcpAiChanges();
                        setS(() => changes = next);
                      },
                      child: const Text('还原'),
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
        title: const Text('MCP 服务器'),
        actions: [
          IconButton(
            tooltip: '刷新状态',
            onPressed: _refresh,
            icon: const Icon(Icons.refresh_rounded),
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _loadError.isNotEmpty && st == null
              ? RulesLoadErrorView(
                  title: '加载 MCP 状态失败',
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
                  const Expanded(
                    child: Text(
                      '当前为协同模式（数据由桌面端托管）',
                      style: TextStyle(fontWeight: FontWeight.w700),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              if (d != null) ...[
                Text(
                  '桌面端：${d.desktopName.isNotEmpty ? d.desktopName : "qing Desktop"} · ${d.available ? "MCP 就绪" : "MCP 不可用"} · ${d.toolCount} 个工具 · ${d.tokenEnabled ? "已开启令牌" : "未开启令牌"}',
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
                          _copy(d.endpoint, '已复制桌面端 MCP 端点 URL'),
                      icon: const Icon(Icons.copy_rounded, size: 16),
                      label: const Text('复制地址'),
                    ),
                    OutlinedButton.icon(
                      onPressed: () => _copy(
                        _buildClientJson(d.endpoint, d.tokenEnabled),
                        '已复制桌面端 MCP JSON 配置',
                      ),
                      icon: const Icon(Icons.code_rounded, size: 16),
                      label: const Text('复制 JSON'),
                    ),
                  ],
                ),
              ] else
                const Text(
                  '未获取到桌面端 MCP 元数据，请确认电脑端 Qing 已启动并处于同一局域网。下方仍可查看手机本地嵌入式 MCP 状态。',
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
                            ? '${st.clients} 个 MCP 实例正在运行'
                            : 'MCP 服务就绪（暂无活跃实例）')
                        : 'MCP 不可用：${st.error}',
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
              ],
            ),
            const Divider(height: 20),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('局域网 MCP 监听'),
              subtitle: Text(
                st.lan.enabled
                    ? '独立端口 ${st.lan.port} 已开启（仅放行私有网段 /mcp）'
                    : '关闭时仅允许本机回环 / adb forward 访问',
                style: const TextStyle(fontSize: 12),
              ),
              value: st.lan.enabled,
              onChanged: _busyLan ? null : _toggleLan,
            ),
            Row(
              children: [
                Text(
                  '局域网端口：${st.lan.port}',
                  style: const TextStyle(fontSize: 12.5),
                ),
                const SizedBox(width: 8),
                TextButton(
                  onPressed: _busyLan ? null : _editLanPortDialog,
                  child: const Text('修改端口'),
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
                    const Expanded(
                      child: Text(
                        '建议开启「忽略电池优化」，避免切后台后局域网 MCP 断连',
                        style: TextStyle(fontSize: 12),
                      ),
                    ),
                    TextButton(
                      onPressed: () async {
                        await NativeBridge.requestIgnoreBatteryOptimizations();
                      },
                      child: const Text('去设置'),
                    ),
                  ],
                ),
              ),
            const SizedBox(height: 6),
            SegmentedButton<String>(
              segments: [
                const ButtonSegment(value: 'local', label: Text('本机')),
                ButtonSegment(
                  value: 'lan',
                  label: const Text('局域网'),
                  enabled: st.lan.enabled && st.lan.endpoints.isNotEmpty,
                ),
                const ButtonSegment(value: 'adb', label: Text('ADB')),
              ],
              selected: {_selectedEndpointMode},
              onSelectionChanged: (s) {
                setState(() => _selectedEndpointMode = s.first);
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
                    onPressed: () => _copy(adbCmd, '已复制 adb forward 命令'),
                    child: const Text('复制'),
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
                  onPressed: () => _copy(cfgJson, '已复制客户端 JSON 配置'),
                  icon: const Icon(Icons.copy_rounded, size: 16),
                  label: const Text('复制 JSON 配置'),
                ),
                OutlinedButton.icon(
                  onPressed: () => _copy(activeEp, '已复制端点 URL'),
                  icon: const Icon(Icons.link_rounded, size: 16),
                  label: const Text('复制 URL'),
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
                const Expanded(
                  child: Text(
                    '访问令牌（Keystore 加密存储）',
                    style: TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                FilledButton.tonalIcon(
                  onPressed: _createTokenDialog,
                  icon: const Icon(Icons.add_rounded, size: 16),
                  label: const Text('新建'),
                ),
              ],
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('启用 Bearer 令牌校验'),
              subtitle: Text(
                _tokenEnabled
                    ? '请求须携带 Bearer 令牌鉴权'
                    : '关闭后局域网/本机任何可访问端点的客户端均可直接调用',
                style: const TextStyle(fontSize: 12),
              ),
              value: _tokenEnabled,
              onChanged: (v) async {
                final ok = await _localApi.setMcpTokenEnabled(v);
                if (!ok) {
                  _toast('更新令牌开关失败');
                  return;
                }
                setState(() => _tokenEnabled = v);
                await _refresh();
              },
            ),
            if (_tokens.isEmpty)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 8),
                child: Text(
                  '暂无访问令牌。开启局域网 MCP 时建议至少创建一条。',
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
                    '${t.masked} · 调用 ${t.useCount} 次${t.lastUsedAt.isEmpty ? " · 无访问记录" : ""}',
                    style: const TextStyle(fontSize: 11.5),
                  ),
                  trailing: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      IconButton(
                        tooltip: '复制明文',
                        icon: const Icon(Icons.copy_rounded, size: 18),
                        onPressed: () async {
                          final plain = await _localApi.revealMcpToken(t.id);
                          if (plain == null || plain.isEmpty) {
                            _toast('读取令牌失败');
                            return;
                          }
                          await _copy(plain, '已复制令牌 ${t.name}');
                        },
                      ),
                      IconButton(
                        tooltip: '删除',
                        icon: const Icon(Icons.delete_outline_rounded, size: 18),
                        onPressed: () async {
                          final ok = await showDangerConfirmDialog(
                            context,
                            title: '删除令牌',
                            message: '确定删除令牌「${t.name}」吗？使用该令牌的客户端将无法继续连接。',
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
            const Text(
              'AI 独立功能',
              style: TextStyle(fontWeight: FontWeight.w700),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('启用 AI 独立规则隔离'),
              subtitle: const Text(
                '勾选的功能由 AI 独立配置，仅对 AI 来源请求生效',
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
                      label: Text(
                        f.count > 0 ? '${f.nameCn} (${f.count})' : f.nameCn,
                      ),
                      selected: f.checked,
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
              title: const Text('AI 调试端口'),
              subtitle: Text(
                _aiProxyAddr.isNotEmpty
                    ? '监听中：$_aiProxyAddr'
                    : '未开启（配置端口 $_aiProxyPort）',
                style: const TextStyle(fontSize: 12),
              ),
              trailing: TextButton(
                onPressed: _editAiProxyDialog,
                child: const Text('配置'),
              ),
            ),
            if (ai.sessions.isNotEmpty) ...[
              const SizedBox(height: 6),
              ...ai.sessions.map(
                (s) => ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.bug_report_outlined, size: 20),
                  title: Text('调试会话 ${s.id}'),
                  subtitle: Text(s.note.isNotEmpty ? s.note : s.deviceId),
                  trailing: TextButton(
                    onPressed: () async {
                      await _localApi.endMcpAiSession(s.id);
                      await _refresh();
                    },
                    child: const Text('结束'),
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
                  label: Text('管理设备 (${ai.devices.length})'),
                ),
                OutlinedButton.icon(
                  onPressed: _openAiRulesAndChangesSheet,
                  icon: const Icon(Icons.rule_rounded, size: 16),
                  label: Text(
                    ai.changes > 0
                        ? '独立规则 / 还原 (${ai.changes})'
                        : '独立规则 / 还原',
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
                    '可用工具（${st.tools.length}）',
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                if (st.tools.length > 8)
                  TextButton(
                    onPressed: () =>
                        setState(() => _toolsExpanded = !_toolsExpanded),
                    child: Text(_toolsExpanded ? '收起' : '展开全部'),
                  ),
              ],
            ),
            const SizedBox(height: 6),
            if (st.tools.isEmpty)
              const Text('（没有可用工具）', style: TextStyle(fontSize: 12.5))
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
                    '调用台账（${st.audit.length}）',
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
                  child: const Text('清空'),
                ),
              ],
            ),
            if (st.audit.isEmpty)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 8),
                child: Text('暂无调用记录', style: TextStyle(fontSize: 12.5)),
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
