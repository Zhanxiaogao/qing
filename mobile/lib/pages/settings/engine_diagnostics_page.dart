import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../../core/kernel_api_ext.dart';
import '../../state/capture_controller.dart';
import '../../state/update_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';

/// 二级设置页：Qing 内核状态、运行指标明细与磁盘缓存诊断。
class EngineDiagnosticsPage extends StatefulWidget {
  final CaptureController ctrl;
  final UpdateController updateCtrl;

  const EngineDiagnosticsPage({
    super.key,
    required this.ctrl,
    required this.updateCtrl,
  });

  @override
  State<EngineDiagnosticsPage> createState() => _EngineDiagnosticsPageState();
}

class _EngineDiagnosticsPageState extends State<EngineDiagnosticsPage> {
  StorageStatsData? _storageStats;
  bool _loading = false;
  bool _lastCoreRunning = false;

  @override
  void initState() {
    super.initState();
    _lastCoreRunning = widget.ctrl.status.coreRunning;
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    if (_lastCoreRunning) {
      _loadStorage();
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
      _loadStorage();
    }
    _lastCoreRunning = nowCore;
  }

  Future<void> _loadStorage() async {
    if (_loading) return;
    setState(() => _loading = true);
    try {
      final stats = await widget.ctrl.api.fetchStorageStats();
      if (!mounted) return;
      setState(() {
        _storageStats = stats;
        _loading = false;
      });
    } catch (_) {
      if (mounted) setState(() => _loading = false);
    }
  }

  String _diagnosticSummary() {
    final status = widget.ctrl.status;
    final prefs = widget.ctrl.prefs;
    final ver = widget.updateCtrl.appInfo.versionLabel;
    final storageLine = _storageStats != null
        ? '\n磁盘占用：${formatBytesCompact(_storageStats!.totalBytes)}'
            '（正文 ${formatBytesCompact(_storageStats!.bodiesBytes)} · 历史 ${formatBytesCompact(_storageStats!.historyBytes)}）'
        : '';
    return 'Qing Mobile $ver\n'
        '运行模式：${prefs.mode == "collaborative" ? "协同模式 (${prefs.collabAddr})" : "本机单体模式"}\n'
        '内核运行：${status.coreRunning ? "已就绪" : "未启动"}\n'
        '本地 API：${status.apiAddr}\n'
        '本地代理：${status.proxyAddr}\n'
        'TUN 状态：${status.tunRunning ? "运行中" : "已停止"}（活跃 ${status.activeConns} / 累计 ${status.totalConns}）\n'
        '底层网络：${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : "检测中"}\n'
        '悬浮窗：${widget.ctrl.overlayRunning ? "显示中" : "已关闭"} · 挂起断点：${widget.ctrl.pendingBreakpointCount}'
        '$storageLine';
  }

  void _copyDiagnostics() {
    Clipboard.setData(ClipboardData(text: _diagnosticSummary()));
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('已复制内核诊断信息')),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final status = widget.ctrl.status;
        final prefs = widget.ctrl.prefs;
        final isCollab = prefs.mode == 'collaborative';
        final coreReady = status.coreRunning;
        final okColor = const Color(0xFF16A34A);
        final idleColor = theme.colorScheme.outline;

        return Scaffold(
          appBar: AppBar(
            title: const Text('内核状态与诊断'),
            actions: [
              if (_loading)
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 14),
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
                  tooltip: '刷新状态',
                  icon: const Icon(Icons.refresh_rounded),
                  onPressed: coreReady ? _loadStorage : null,
                ),
              IconButton(
                tooltip: '复制诊断信息',
                icon: const Icon(Icons.copy_rounded),
                onPressed: _copyDiagnostics,
              ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              // 1. 引擎状态总览卡
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          SettingsIconBox(
                            color: coreReady ? okColor : idleColor,
                            icon: coreReady
                                ? Icons.memory_rounded
                                : Icons.power_settings_new_rounded,
                            size: 42,
                            iconSize: 22,
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  children: [
                                    Flexible(
                                      child: Text(
                                        coreReady
                                            ? 'Qing 内核已就绪'
                                            : 'Qing 内核未启动',
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: const TextStyle(
                                          fontSize: 15.5,
                                          fontWeight: FontWeight.w700,
                                        ),
                                      ),
                                    ),
                                    const SizedBox(width: 8),
                                    QingBadgeTag(
                                      text: isCollab ? '协同' : '单体',
                                      color: isCollab
                                          ? const Color(0xFF0284C7)
                                          : accent,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 3),
                                Text(
                                  status.tunRunning
                                      ? 'TUN 转发运行中 · 活跃 ${status.activeConns} 连接'
                                      : 'TUN 当前未开启 · 累计处理 ${status.totalConns} 连接',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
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
                      const SizedBox(height: 12),
                      SizedBox(
                        width: double.infinity,
                        child: FilledButton.tonalIcon(
                          onPressed: _copyDiagnostics,
                          icon: const Icon(Icons.copy_all_rounded, size: 18),
                          label: const Text('复制完整诊断信息'),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),

              // 2. 运行指标明细
              SettingsSectionCard(
                title: '运行指标明细',
                children: [
                  SettingsKeyValueRow(
                    label: '运行模式',
                    value: isCollab
                        ? (prefs.collabAddr.isNotEmpty
                            ? '协同模式 (${prefs.collabAddr})'
                            : '协同模式')
                        : '本机单体模式',
                  ),
                  SettingsKeyValueRow(
                    label: '内核状态',
                    value: coreReady ? '已就绪' : '未启动',
                    valueColor: coreReady ? okColor : idleColor,
                  ),
                  SettingsKeyValueRow(
                    label: '本地 API',
                    value: status.apiAddr.isNotEmpty ? status.apiAddr : '-',
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: '本地代理',
                    value: status.proxyAddr.isNotEmpty ? status.proxyAddr : '-',
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: 'TUN 状态',
                    value: status.tunRunning ? '运行中' : '已停止',
                    valueColor: status.tunRunning ? okColor : null,
                  ),
                  SettingsKeyValueRow(
                    label: '连接统计',
                    value: '活跃 ${status.activeConns} / 累计 ${status.totalConns}',
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: '底层网络',
                    value: status.underlyingNetwork.isNotEmpty
                        ? status.underlyingNetwork
                        : '检测中',
                  ),
                  SettingsKeyValueRow(
                    label: '系统悬浮窗',
                    value: widget.ctrl.overlayRunning ? '显示中' : '已关闭',
                  ),
                  SettingsKeyValueRow(
                    label: '挂起断点',
                    value: '${widget.ctrl.pendingBreakpointCount} 条',
                    valueColor: widget.ctrl.pendingBreakpointCount > 0
                        ? const Color(0xFFDC2626)
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 磁盘与缓存占用
              SettingsSectionCard(
                title: '磁盘与缓存占用',
                children: [
                  Padding(
                    padding: const EdgeInsets.all(14),
                    child: _buildStorageContent(theme, accent),
                  ),
                ],
              ),
            ],
          ),
        );
      },
    );
  }

  Widget _buildStorageContent(ThemeData theme, Color accent) {
    final stats = _storageStats;
    if (stats == null) {
      return Text(
        widget.ctrl.status.coreRunning
            ? '暂未获取到磁盘占用统计，可点击右上角刷新重试。'
            : '本地内核未启动，启动后可查看正文缓存与历史归档占用。',
        style: TextStyle(
          fontSize: 12.5,
          height: 1.45,
          color: theme.colorScheme.onSurfaceVariant,
        ),
      );
    }

    final total = stats.totalBytes > 0 ? stats.totalBytes : 1;
    final bodyRatio = (stats.bodiesBytes / total).clamp(0.0, 1.0);
    final historyRatio = (stats.historyBytes / total).clamp(0.0, 1.0);
    final bodyColor = accent;
    const historyColor = Color(0xFF3B82F6);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Expanded(
              child: Text(
                '总磁盘占用',
                style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
              ),
            ),
            Text(
              formatBytesCompact(stats.totalBytes),
              style: const TextStyle(
                fontSize: 14,
                fontWeight: FontWeight.w700,
                fontFamily: 'monospace',
              ),
            ),
          ],
        ),
        const SizedBox(height: 10),
        ClipRRect(
          borderRadius: BorderRadius.circular(6),
          child: SizedBox(
            height: 8,
            child: Row(
              children: [
                if (bodyRatio > 0)
                  Expanded(
                    flex: (bodyRatio * 1000).round().clamp(1, 1000),
                    child: Container(color: bodyColor),
                  ),
                if (historyRatio > 0)
                  Expanded(
                    flex: (historyRatio * 1000).round().clamp(1, 1000),
                    child: Container(color: historyColor),
                  ),
                if (bodyRatio + historyRatio < 0.999)
                  Expanded(
                    flex: ((1.0 - bodyRatio - historyRatio) * 1000)
                        .round()
                        .clamp(1, 1000),
                    child: Container(
                      color: theme.colorScheme.surfaceContainerHighest,
                    ),
                  ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            _legendDot(bodyColor, '正文缓存', formatBytesCompact(stats.bodiesBytes)),
            const SizedBox(width: 16),
            _legendDot(
              historyColor,
              '历史归档',
              formatBytesCompact(stats.historyBytes),
            ),
          ],
        ),
      ],
    );
  }

  Widget _legendDot(Color color, String label, String value) {
    return Expanded(
      child: Row(
        children: [
          Container(
            width: 9,
            height: 9,
            decoration: BoxDecoration(color: color, shape: BoxShape.circle),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              '$label $value',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
            ),
          ),
        ],
      ),
    );
  }
}
