import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../../core/kernel_api_ext.dart';
import '../../state/capture_controller.dart';
import '../../state/update_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';
import '../../l10n/generated/app_localizations.dart';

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
        ? AppLocalizations.of(context)!.diagnosticsClipDiskLine(formatBytesCompact(_storageStats!.totalBytes), formatBytesCompact(_storageStats!.bodiesBytes), formatBytesCompact(_storageStats!.historyBytes))
        : '';
    return 'Qing Mobile $ver\n'
        '${AppLocalizations.of(context)!.diagnosticsClipText(prefs.mode == 'collaborative' ? AppLocalizations.of(context)!.diagnosticsValCollabAddr(prefs.collabAddr) : AppLocalizations.of(context)!.diagnosticsValLocal, status.coreRunning ? AppLocalizations.of(context)!.commonReady : AppLocalizations.of(context)!.commonNotStarted, status.apiAddr, status.proxyAddr, status.tunRunning ? AppLocalizations.of(context)!.commonRunning : AppLocalizations.of(context)!.commonStopped, status.activeConns, status.totalConns, status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : AppLocalizations.of(context)!.diagnosticsValDetecting, widget.ctrl.overlayRunning ? AppLocalizations.of(context)!.diagnosticsValOverlayOn : AppLocalizations.of(context)!.diagnosticsValOverlayOff, widget.ctrl.pendingBreakpointCount, storageLine)}';
  }

  void _copyDiagnostics() {
    Clipboard.setData(ClipboardData(text: _diagnosticSummary()));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(AppLocalizations.of(context)!.diagnosticsCopied)),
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
            title: Text(AppLocalizations.of(context)!.diagnosticsTitle),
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
                  tooltip: AppLocalizations.of(context)!.diagnosticsRefreshTip,
                  icon: const Icon(Icons.refresh_rounded),
                  onPressed: coreReady ? _loadStorage : null,
                ),
              IconButton(
                tooltip: AppLocalizations.of(context)!.diagnosticsCopyTip,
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
                                            ? AppLocalizations.of(context)!.diagnosticsHeroReady
                                            : AppLocalizations.of(context)!.diagnosticsHeroStopped,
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
                                      text: isCollab ? AppLocalizations.of(context)!.diagnosticsModeCollabShort : AppLocalizations.of(context)!.diagnosticsModeLocalShort,
                                      color: isCollab
                                          ? const Color(0xFF0284C7)
                                          : accent,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 3),
                                Text(
                                  status.tunRunning
                                      ? AppLocalizations.of(context)!.diagnosticsHeroTunOn(status.activeConns)
                                      : AppLocalizations.of(context)!.diagnosticsHeroTunOff(status.totalConns),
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
                          label: Text(AppLocalizations.of(context)!.diagnosticsCopyFullBtn),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),

              // 2. 运行指标明细
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.diagnosticsSecMetrics,
                children: [
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblMode,
                    value: isCollab
                        ? (prefs.collabAddr.isNotEmpty
                            ? AppLocalizations.of(context)!.diagnosticsValCollabAddr(prefs.collabAddr)
                            : AppLocalizations.of(context)!.diagnosticsValCollab)
                        : AppLocalizations.of(context)!.diagnosticsValLocal,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblCore,
                    value: coreReady ? AppLocalizations.of(context)!.commonReady : AppLocalizations.of(context)!.commonNotStarted,
                    valueColor: coreReady ? okColor : idleColor,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblLocalApi,
                    value: status.apiAddr.isNotEmpty ? status.apiAddr : '-',
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblLocalProxy,
                    value: status.proxyAddr.isNotEmpty ? status.proxyAddr : '-',
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblTun,
                    value: status.tunRunning ? AppLocalizations.of(context)!.commonRunning : AppLocalizations.of(context)!.commonStopped,
                    valueColor: status.tunRunning ? okColor : null,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblConns,
                    value: AppLocalizations.of(context)!.diagnosticsValConns(status.activeConns, status.totalConns),
                    mono: true,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblNet,
                    value: status.underlyingNetwork.isNotEmpty
                        ? status.underlyingNetwork
                        : AppLocalizations.of(context)!.diagnosticsValDetecting,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblOverlay,
                    value: widget.ctrl.overlayRunning ? AppLocalizations.of(context)!.diagnosticsValOverlayOn : AppLocalizations.of(context)!.diagnosticsValOverlayOff,
                  ),
                  SettingsKeyValueRow(
                    label: AppLocalizations.of(context)!.diagnosticsLblPendingBp,
                    value: AppLocalizations.of(context)!.diagnosticsValPendingBp(widget.ctrl.pendingBreakpointCount),
                    valueColor: widget.ctrl.pendingBreakpointCount > 0
                        ? const Color(0xFFDC2626)
                        : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 3. 磁盘与缓存占用
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.diagnosticsSecDisk,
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
            ? AppLocalizations.of(context)!.diagnosticsDiskEmptyCoreOn
            : AppLocalizations.of(context)!.diagnosticsDiskEmptyCoreOff,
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
            Expanded(
              child: Text(
                AppLocalizations.of(context)!.diagnosticsDiskTotal,
                style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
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
            _legendDot(bodyColor, AppLocalizations.of(context)!.diagnosticsDiskBodies, formatBytesCompact(stats.bodiesBytes)),
            const SizedBox(width: 16),
            _legendDot(
              historyColor,
              AppLocalizations.of(context)!.diagnosticsDiskHistory,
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
