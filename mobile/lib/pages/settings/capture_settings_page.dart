import 'package:flutter/material.dart';
import '../../core/kernel_api.dart';
import '../../core/kernel_api_ext.dart';
import '../../state/capture_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';

/// 二级设置页：抓包与协议解析偏好。
/// 按语义拆分为：基础抓包与阅读 / 协议与 TLS 传输 / 缓存与会话粘性 / 内存与会话保留。
class CaptureSettingsPage extends StatefulWidget {
  final CaptureController ctrl;

  const CaptureSettingsPage({
    super.key,
    required this.ctrl,
  });

  @override
  State<CaptureSettingsPage> createState() => _CaptureSettingsPageState();
}

class _CaptureSettingsPageState extends State<CaptureSettingsPage> {
  bool _engineLoading = false;
  bool _engineReady = false;
  bool _autoDecrypt = true;
  int _maxFlows = 50000;
  bool _stripAltSvc = false;
  bool _allowLegacyTls = false;
  bool _h2Enabled = true;
  bool _antiCache = false;
  bool _sslInsecure = true;
  bool _incognito = false;
  StorageStatsData? _storageStats;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _loadEngineConfig();
    }
  }

  @override
  void dispose() {
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    super.dispose();
  }

  void _onStatusChanged() {
    final nowCore = widget.ctrl.status.coreRunning;
    if (nowCore && !_lastCoreRunning) {
      _loadEngineConfig();
    }
    _lastCoreRunning = nowCore;
  }

  Future<void> _loadEngineConfig() async {
    if (_engineLoading) return;
    setState(() => _engineLoading = true);
    try {
      final results = await Future.wait<dynamic>([
        widget.ctrl.api.fetchProxyConfig(),
        widget.ctrl.api.fetchAutoDecrypt(),
        widget.ctrl.api.fetchStorageStats(),
      ]);
      if (!mounted) return;
      final cfg = results[0] as ProxyEngineConfig?;
      final ad = results[1] as bool?;
      final storage = results[2] as StorageStatsData?;
      setState(() {
        _engineLoading = false;
        _storageStats = storage;
        if (cfg != null) {
          _engineReady = true;
          _autoDecrypt = ad ?? cfg.autoDecrypt;
          _maxFlows = cfg.maxFlows;
          _stripAltSvc = cfg.stripAltSvc;
          _allowLegacyTls = cfg.allowLegacyTls;
          _h2Enabled = cfg.h2Enabled;
          _antiCache = cfg.antiCache;
          _sslInsecure = cfg.sslInsecure;
          _incognito = cfg.incognito;
        }
      });
    } catch (_) {
      if (mounted) setState(() => _engineLoading = false);
    }
  }

  Future<void> _setAutoDecrypt(bool v) async {
    final messenger = ScaffoldMessenger.of(context);
    final prev = _autoDecrypt;
    setState(() => _autoDecrypt = v);
    final ok = await widget.ctrl.api.setAutoDecrypt(v);
    if (!ok && mounted) {
      setState(() => _autoDecrypt = prev);
      messenger.showSnackBar(
        const SnackBar(content: Text('保存 HTTPS 自动解密开关失败，请确认内核已就绪')),
      );
    }
  }

  Future<void> _patchProxyConfig(
    Map<String, dynamic> patch, {
    required VoidCallback applyLocal,
    required VoidCallback revertLocal,
  }) async {
    final messenger = ScaffoldMessenger.of(context);
    setState(applyLocal);
    final ok = await widget.ctrl.api.saveProxyConfig(patch);
    if (!ok && mounted) {
      setState(revertLocal);
      messenger.showSnackBar(
        const SnackBar(content: Text('保存内核配置失败，请确认本地内核已就绪')),
      );
    }
  }

  Future<void> _openStickySheet() async {
    final st = await widget.ctrl.api.fetchStickyStatus() ??
        const StickyStatusData();
    if (!mounted) return;
    var stickyCookie = st.cookie;
    var stickyAuth = st.auth;
    final hostsCtrl = TextEditingController(text: st.hosts);

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => Padding(
          padding: EdgeInsets.fromLTRB(
            16,
            0,
            16,
            MediaQuery.of(ctx).viewInsets.bottom + 18,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: 'Sticky Cookie / Auth',
                subtitle: '当前内存记忆：${st.cookiesCount} 条 Cookie · ${st.authsCount} 个授权域名',
              ),
              const SizedBox(height: 8),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: const Text('记住并自动携带 Cookie'),
                value: stickyCookie,
                onChanged: (v) => setSheet(() => stickyCookie = v),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: const Text('记住并自动携带 Authorization'),
                value: stickyAuth,
                onChanged: (v) => setSheet(() => stickyAuth = v),
              ),
              const SizedBox(height: 6),
              TextField(
                controller: hostsCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: const InputDecoration(
                  labelText: '生效域名（逗号分隔，留空不限制）',
                  isDense: true,
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        final ok = await widget.ctrl.api.clearStickyMemory();
                        if (!mounted || !ctx.mounted) return;
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(ok ? '已清空 Sticky 记忆体' : '清空失败')),
                        );
                      },
                      child: const Text('清空记忆'),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: FilledButton(
                      onPressed: () async {
                        final ok = await widget.ctrl.api.saveProxyConfig({
                          'stickyCookie': stickyCookie,
                          'stickyAuth': stickyAuth,
                          'stickyHosts': hostsCtrl.text.trim(),
                        });
                        if (!mounted || !ctx.mounted) return;
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(ok ? '已保存会话粘性设置' : '保存失败')),
                        );
                      },
                      child: const Text('保存'),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
    hostsCtrl.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final status = widget.ctrl.status;
        final isCollab = widget.ctrl.prefs.mode == 'collaborative';
        final coreReady = status.coreRunning;

        return Scaffold(
          appBar: AppBar(
            title: const Text('抓包与协议'),
            actions: [
              if (_engineLoading)
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 16),
                  child: Center(
                    child: SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                )
              else
                IconButton(
                  tooltip: '刷新内核配置',
                  icon: const Icon(Icons.refresh_rounded),
                  onPressed: coreReady ? _loadEngineConfig : null,
                ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              if (!coreReady) ...[
                SettingsNoticeBanner(
                  color: const Color(0xFFD97706),
                  icon: Icons.info_outline_rounded,
                  title: '本地内核尚未启动',
                  subtitle: isCollab
                      ? '当前为协同模式，以下内核项仅作用于本机嵌入式内核，启动单体抓包后可实时调整。'
                      : '协议解析与会话项暂为只读，启动单体抓包后可实时生效。',
                ),
                const SizedBox(height: 14),
              ],

              // 1. 基础抓包与阅读
              SettingsSectionCard(
                title: '基础抓包与阅读',
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.visibility_outlined),
                    title: const Text('查看详情后自动标已阅'),
                    subtitle: const Text('打开任意流量详情页时自动将该会话标记为已阅'),
                    value: widget.ctrl.autoMarkReadOnView,
                    onChanged: (v) => widget.ctrl.setAutoMarkReadOnView(v),
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.lock_open_rounded),
                    title: const Text('自动解密 HTTPS (MITM)'),
                    subtitle: Text(
                      _engineReady
                          ? '开启后按已安装根证书实时解密 HTTPS 请求与响应'
                          : '需本地嵌入式内核就绪后生效',
                    ),
                    value: _autoDecrypt,
                    onChanged: coreReady ? _setAutoDecrypt : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.visibility_off_outlined),
                    title: const Text('无痕隐私模式'),
                    subtitle: const Text('不落盘敏感历史与正文缓存'),
                    value: _incognito,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _incognito;
                            _patchProxyConfig(
                              {'incognito': v},
                              applyLocal: () => _incognito = v,
                              revertLocal: () => _incognito = prev,
                            );
                          }
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 协议与 TLS 传输
              SettingsSectionCard(
                title: '协议与 TLS 传输',
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.http_rounded),
                    title: const Text('启用 HTTP/2 协议支持'),
                    subtitle: const Text('支持 H2 多路复用与 WebSocket over H2'),
                    value: _h2Enabled,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _h2Enabled;
                            _patchProxyConfig(
                              {'h2Enabled': v},
                              applyLocal: () => _h2Enabled = v,
                              revertLocal: () => _h2Enabled = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.block_rounded),
                    title: const Text('剥离 Alt-Svc 抑制 HTTP/3 升级'),
                    subtitle: const Text('清除响应 Alt-Svc 头，避免客户端升级 QUIC 逃逸抓包'),
                    value: _stripAltSvc,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _stripAltSvc;
                            _patchProxyConfig(
                              {'stripAltSvc': v},
                              applyLocal: () => _stripAltSvc = v,
                              revertLocal: () => _stripAltSvc = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.security_update_good_rounded),
                    title: const Text('兼容旧版 TLS 1.0 / 1.1'),
                    subtitle: const Text('仅在调试老旧服务端握手失败时开启'),
                    value: _allowLegacyTls,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _allowLegacyTls;
                            _patchProxyConfig(
                              {'allowLegacyTls': v},
                              applyLocal: () => _allowLegacyTls = v,
                              revertLocal: () => _allowLegacyTls = prev,
                            );
                          }
                        : null,
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.gpp_maybe_outlined),
                    title: const Text('忽略上游证书校验'),
                    subtitle: const Text('放行上游自签/测试证书并在详情告警'),
                    value: _sslInsecure,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _sslInsecure;
                            _patchProxyConfig(
                              {'sslInsecure': v},
                              applyLocal: () => _sslInsecure = v,
                              revertLocal: () => _sslInsecure = prev,
                            );
                          }
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 缓存与会话粘性
              SettingsSectionCard(
                title: '缓存与会话粘性',
                dividerIndent: 56,
                children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.cached_rounded),
                    title: const Text('反缓存 (Anti-Cache)'),
                    subtitle: const Text('自动移除请求缓存头，确保每次获取最新响应'),
                    value: _antiCache,
                    onChanged: coreReady
                        ? (v) {
                            final prev = _antiCache;
                            _patchProxyConfig(
                              {'anticache': v},
                              applyLocal: () => _antiCache = v,
                              revertLocal: () => _antiCache = prev,
                            );
                          }
                        : null,
                  ),
                  ListTile(
                    enabled: coreReady,
                    leading: const Icon(Icons.cookie_outlined),
                    title: const Text('Sticky Cookie / Auth（会话粘性）'),
                    subtitle: const Text('查看记忆状态、配置生效域名或一键清空'),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: coreReady ? _openStickySheet : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 4. 内存与会话保留
              SettingsSectionCard(
                title: '内存与会话保留',
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '内存最大保留会话条数',
                          style: TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w600,
                            color: theme.colorScheme.onSurface,
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          '超过上限后自动滚动淘汰最早会话，降低高并发抓包时的内存占用。',
                          style: TextStyle(
                            fontSize: 12,
                            height: 1.4,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 10),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            for (final opt in const [
                              (5000, '5 千条'),
                              (10000, '1 万条'),
                              (50000, '5 万条'),
                              (0, '不限制'),
                            ])
                              ChoiceChip(
                                label: Text(
                                  opt.$2,
                                  style: TextStyle(
                                    fontSize: 12.5,
                                    fontWeight: _maxFlows == opt.$1
                                        ? FontWeight.w700
                                        : FontWeight.w500,
                                    color: _maxFlows == opt.$1
                                        ? inkOnAccent(accent)
                                        : null,
                                  ),
                                ),
                                selected: _maxFlows == opt.$1,
                                selectedColor: accent,
                                showCheckmark: false,
                                visualDensity: VisualDensity.compact,
                                onSelected: coreReady
                                    ? (_) {
                                        final prev = _maxFlows;
                                        _patchProxyConfig(
                                          {'maxFlows': opt.$1},
                                          applyLocal: () => _maxFlows = opt.$1,
                                          revertLocal: () => _maxFlows = prev,
                                        );
                                      }
                                    : null,
                              ),
                          ],
                        ),
                        if (_storageStats != null) ...[
                          const SizedBox(height: 12),
                          Text(
                            '当前磁盘占用：${formatBytesCompact(_storageStats!.totalBytes)}'
                            '（正文 ${formatBytesCompact(_storageStats!.bodiesBytes)} · 历史 ${formatBytesCompact(_storageStats!.historyBytes)}）',
                            style: TextStyle(
                              fontSize: 11.5,
                              fontFamily: 'monospace',
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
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
