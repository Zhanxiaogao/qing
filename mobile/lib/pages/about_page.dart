import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/app_info.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../state/update_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 独立二级「关于」页面：
/// - 展示品牌图标、版本、运行平台、设备型号、Go 内核信息与签名状态；
/// - 支持手动检查更新（Markdown 更新说明 + 按 ABI 推荐 APK + 校验文件 + 忽略版本）；
/// - 提供自动检查更新开关、GitHub 资源跳转、问题反馈、开源许可与隐私合规说明。
class AboutPage extends StatefulWidget {
  final CaptureController ctrl;
  final UpdateController updateCtrl;

  const AboutPage({
    super.key,
    required this.ctrl,
    required this.updateCtrl,
  });

  @override
  State<AboutPage> createState() => _AboutPageState();
}

class _AboutPageState extends State<AboutPage> {
  KernelHealthMeta? _healthMeta;
  bool _openingSheet = false;

  @override
  void initState() {
    super.initState();
    if (!widget.updateCtrl.infoLoaded) {
      widget.updateCtrl.loadAppInfo();
    }
    _loadKernelMeta();
  }

  Future<void> _loadKernelMeta() async {
    if (!widget.ctrl.status.coreRunning) return;
    final meta = await widget.ctrl.api.fetchHealthMeta();
    if (!mounted || meta == null) return;
    setState(() => _healthMeta = meta);
  }

  String _buildEnvSummary() {
    final info = widget.updateCtrl.appInfo;
    final status = widget.ctrl.status;
    final prefs = widget.ctrl.prefs;
    final goVer = _healthMeta?.goVersion.trim() ?? '';
    final lines = <String>[
      '${QingAppConstants.appName}: ${info.versionLabel}',
      'Package: ${info.packageName.isNotEmpty ? info.packageName : "com.qing.proxy"}',
      'Platform: ${info.platformLabel}',
      'Device: ${info.deviceDisplayName}',
      'Signing: ${info.signingLabel}',
      'Mode: ${prefs.mode == "collaborative" ? LocaleController.currentL10n.diagnosticsValCollabAddr(prefs.collabAddr) : LocaleController.currentL10n.diagnosticsValLocal}',
      'Core: ${status.coreRunning ? LocaleController.currentL10n.commonReady : LocaleController.currentL10n.commonNotStarted}${goVer.isNotEmpty ? " ($goVer)" : ""}',
      'TUN: ${status.tunRunning ? LocaleController.currentL10n.commonRunning : LocaleController.currentL10n.commonStopped} (${LocaleController.currentL10n.diagnosticsValConns(status.activeConns, status.totalConns)})',
      'API: ${status.apiAddr} · Proxy: ${status.proxyAddr}',
      'Network: ${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : LocaleController.currentL10n.diagnosticsValDetecting}',
      'License: ${QingAppConstants.licenseName}',
      'Repo: ${QingAppConstants.repoUrl}',
    ];
    return lines.join('\n');
  }

  Future<void> _copyEnvInfo({String? message}) async {
    await Clipboard.setData(ClipboardData(text: _buildEnvSummary()));
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message ?? LocaleController.currentL10n.aboutCopiedEnv)),
    );
  }

  Future<void> _openUrl(String rawUrl) async {
    final url = rawUrl.trim();
    if (url.isEmpty) return;
    final messenger = ScaffoldMessenger.of(context);
    try {
      final res = await NativeBridge.openExternalUrl(url);
      if (res['ok'] == true) return;
      final err = (res['error'] as String?)?.trim() ?? LocaleController.currentL10n.aboutCannotOpenBrowser;
      await Clipboard.setData(ClipboardData(text: url));
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(content: Text(LocaleController.currentL10n.aboutCopiedLinkSuffix(err))),
      );
    } catch (_) {
      await Clipboard.setData(ClipboardData(text: url));
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(content: Text(LocaleController.currentL10n.aboutNoBrowserCopied)),
      );
    }
  }

  Future<void> _handleCheckUpdateTap() async {
    if (_openingSheet) return;
    // 若已有未忽略新版本且结果有效，直接弹出详情，避免重复请求浪费 GitHub API 配额。
    final cached = widget.updateCtrl.lastResult;
    if (cached != null &&
        cached.ok &&
        widget.updateCtrl.hasVisibleUpdateBadge &&
        !widget.updateCtrl.checking) {
      await _showUpdateSheet(cached);
      return;
    }
    final res = await widget.updateCtrl.checkForUpdates(silent: false);
    if (!mounted) return;
    await _showUpdateSheet(res);
  }

  Future<void> _showUpdateSheet(UpdateCheckResult result) async {
    if (_openingSheet || !mounted) return;
    _openingSheet = true;
    widget.updateCtrl.syncDownloadStatus();
    try {
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        showDragHandle: true,
        builder: (ctx) => _UpdateResultSheet(
          initialResult: result,
          updateCtrl: widget.updateCtrl,
          onOpenUrl: _openUrl,
        ),
      );
    } finally {
      _openingSheet = false;
    }
  }

  Future<void> _showFeedbackMenu() async {
    final action = await showModalBottomSheet<String>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title: AppLocalizations.of(ctx)!.aboutFeedbackTitle,
                subtitle: AppLocalizations.of(ctx)!.aboutFeedbackSub,
              ),
              const SizedBox(height: 6),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.copy_all_rounded),
                title: Text(AppLocalizations.of(ctx)!.aboutCopyEnvOpenIssue),
                subtitle: Text(AppLocalizations.of(ctx)!.aboutCopyEnvOpenIssueSub),
                onTap: () => Navigator.pop(ctx, 'copy_and_open'),
              ),
              const Divider(height: 1),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.open_in_new_rounded),
                title: Text(AppLocalizations.of(ctx)!.aboutOpenIssuesDirect),
                subtitle: Text(AppLocalizations.of(ctx)!.aboutOpenIssuesDirectSub),
                onTap: () => Navigator.pop(ctx, 'open'),
              ),
            ],
          ),
        ),
      ),
    );
    if (!mounted || action == null) return;
    if (action == 'copy_and_open') {
      await _copyEnvInfo(message: LocaleController.currentL10n.aboutCopiedEnvOpening);
    }
    await _openUrl(QingAppConstants.issuesNewUrl);
  }

  void _openLicensesPage() {
    Navigator.of(context).push(
      qingPageRoute(
        _LicensesHubPage(
          appInfo: widget.updateCtrl.appInfo,
          onOpenUrl: _openUrl,
        ),
      ),
    );
  }

  void _openPrivacyPage() {
    Navigator.of(context).push(
      qingPageRoute(
        _PrivacyCompliancePage(onOpenUrl: _openUrl),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([
        widget.updateCtrl,
        widget.ctrl.statusVersion,
      ]),
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final isDark = theme.brightness == Brightness.dark;
        final info = widget.updateCtrl.appInfo;
        final status = widget.ctrl.status;
        final prefs = widget.ctrl.prefs;
        final pendingVer = widget.updateCtrl.pendingUpdateVersion;
        final hasUpdate = pendingVer.isNotEmpty;
        final lastCheck = widget.updateCtrl.lastCheckedAt;
        final lastRes = widget.updateCtrl.lastResult;

        final checkSubtitle = widget.updateCtrl.checking
            ? AppLocalizations.of(context)!.aboutCheckingRelease
            : lastRes == null
                ? AppLocalizations.of(context)!.aboutLastCheck(formatRelativeCheckTime(lastCheck))
                : lastRes.ok
                    ? (lastRes.hasUpdate
                        ? AppLocalizations.of(context)!.aboutNewVerFound(formatVersionTag(lastRes.latestVersion), formatRelativeCheckTime(lastCheck))
                        : lastRes.currentIsDev
                            ? AppLocalizations.of(context)!.aboutDevBuildLatest(formatVersionTag(lastRes.latestVersion))
                            : AppLocalizations.of(context)!.aboutUpToDate(formatRelativeCheckTime(lastCheck)))
                    : AppLocalizations.of(context)!.aboutLastCheckFailed;

        return Scaffold(
          appBar: AppBar(title: Text(AppLocalizations.of(context)!.aboutTitle)),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 32),
            children: [
              // 1. 品牌 Hero 卡片
              Card(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(18, 20, 18, 16),
                  child: Column(
                    children: [
                      _AppBrandIcon(
                        iconBytes: widget.updateCtrl.appIconBytes,
                        accent: accent,
                      ),
                      const SizedBox(height: 12),
                      Wrap(
                        alignment: WrapAlignment.center,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        spacing: 8,
                        runSpacing: 6,
                        children: [
                          const Text(
                            QingAppConstants.appName,
                            style: TextStyle(
                              fontSize: 22,
                              fontWeight: FontWeight.w800,
                              letterSpacing: -0.3,
                            ),
                          ),
                          QingBadgeTag(
                            text: info.versionLabel,
                            color: accent,
                          ),
                          if (hasUpdate)
                            QingBadgeTag(
                              text: AppLocalizations.of(context)!.settingsNewVersionBadge(pendingVer),
                              color: const Color(0xFFDC2626),
                            ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(
                        QingAppConstants.appTagline,
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 13,
                          height: 1.45,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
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
                          onPressed: widget.updateCtrl.checking
                              ? null
                              : _handleCheckUpdateTap,
                          icon: widget.updateCtrl.checking
                              ? SizedBox(
                                  width: 16,
                                  height: 16,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: inkOnAccent(accent),
                                  ),
                                )
                              : Icon(
                                  hasUpdate
                                      ? Icons.system_update_rounded
                                      : Icons.update_rounded,
                                  size: 18,
                                ),
                          label: Text(
                            widget.updateCtrl.checking
                                ? AppLocalizations.of(context)!.aboutCheckingBtn
                                : (hasUpdate
                                    ? AppLocalizations.of(context)!.aboutViewNewVer(pendingVer)
                                    : AppLocalizations.of(context)!.aboutCheckUpdates),
                            style: const TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        checkSubtitle,
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: hasUpdate
                              ? readableAccentText(
                                  const Color(0xFFDC2626),
                                  theme.brightness,
                                )
                              : theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // 2. 版本与环境信息
              Card(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(14, 10, 10, 10),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.devices_rounded, color: accent, size: 19),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              AppLocalizations.of(context)!.aboutEnvCardTitle,
                              style: TextStyle(
                                fontSize: 14.5,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          TextButton.icon(
                            style: TextButton.styleFrom(
                              visualDensity: VisualDensity.compact,
                            ),
                            onPressed: _copyEnvInfo,
                            icon: const Icon(Icons.copy_rounded, size: 15),
                            label: Text(AppLocalizations.of(context)!.aboutCopyEnvShort),
                          ),
                        ],
                      ),
                      const SizedBox(height: 4),
                      _MetaRow(label: AppLocalizations.of(context)!.aboutLblVersion, value: info.versionLabel),
                      _MetaRow(
                        label: AppLocalizations.of(context)!.aboutLblPackage,
                        value: info.packageName.isNotEmpty
                            ? info.packageName
                            : 'com.qing.proxy',
                        mono: true,
                      ),
                      _MetaRow(label: AppLocalizations.of(context)!.aboutLblPlatform, value: info.platformLabel),
                      _MetaRow(label: AppLocalizations.of(context)!.aboutLblDevice, value: info.deviceDisplayName),
                      _MetaRow(
                        label: AppLocalizations.of(context)!.diagnosticsLblMode,
                        value: prefs.mode == 'collaborative'
                            ? AppLocalizations.of(context)!.aboutValDesktopCollab
                            : AppLocalizations.of(context)!.aboutValLocalStandalone,
                      ),
                      _MetaRow(
                        label: AppLocalizations.of(context)!.aboutLblCoreEngine,
                        value: status.coreRunning
                            ? '${AppLocalizations.of(context)!.commonReady}${(_healthMeta?.goVersion.isNotEmpty ?? false) ? ' · ${_healthMeta!.goVersion}' : ''}'
                            : AppLocalizations.of(context)!.commonNotStarted,
                        mono: _healthMeta?.goVersion.isNotEmpty ?? false,
                      ),
                      _MetaRow(
                        label: AppLocalizations.of(context)!.aboutLblSignature,
                        value: info.signingLabel,
                        valueColor: info.signingKind == 'debug'
                            ? (isDark
                                ? const Color(0xFFFBBF24)
                                : const Color(0xFFB45309))
                            : null,
                      ),
                      _MetaRow(
                        label: AppLocalizations.of(context)!.aboutLblLicense,
                        value: QingAppConstants.licenseName,
                        showDivider: false,
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // 3. 更新偏好
              Card(
                child: Column(
                  children: [
                    SwitchListTile(
                      secondary: Icon(
                        Icons.autorenew_rounded,
                        color: accent,
                      ),
                      title: Text(AppLocalizations.of(context)!.aboutAutoCheckTitle),
                      subtitle: Text(
                        AppLocalizations.of(context)!.aboutAutoCheckSub,
                        style: TextStyle(fontSize: 12),
                      ),
                      value: widget.updateCtrl.autoCheckEnabled,
                      onChanged: widget.updateCtrl.setAutoCheckEnabled,
                    ),
                    if (widget.updateCtrl.ignoredVersion.isNotEmpty) ...[
                      const Divider(height: 1),
                      ListTile(
                        dense: true,
                        leading: const Icon(Icons.notifications_paused_outlined),
                        title: Text(
                          AppLocalizations.of(context)!.aboutIgnoredVerTitle(widget.updateCtrl.ignoredVersion),
                        ),
                        subtitle: Text(AppLocalizations.of(context)!.aboutIgnoredVerSub),
                        trailing: TextButton(
                          onPressed: widget.updateCtrl.clearIgnoredVersion,
                          child: Text(AppLocalizations.of(context)!.permissionsRestoreReminder),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              const SizedBox(height: 12),

              // 4. 资源与支持
              Card(
                child: Column(
                  children: [
                    ListTile(
                      leading: const Icon(Icons.code_rounded),
                      title: Text(AppLocalizations.of(context)!.aboutGithubHome),
                      subtitle: const Text('github.com/qover12/qing'),
                      trailing: const Icon(Icons.open_in_new_rounded, size: 18),
                      onTap: () => _openUrl(QingAppConstants.repoUrl),
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.new_releases_outlined),
                      title: Text(AppLocalizations.of(context)!.aboutReleasesPage),
                      subtitle: Text(AppLocalizations.of(context)!.aboutReleasesSub),
                      trailing: const Icon(Icons.open_in_new_rounded, size: 18),
                      onTap: () => _openUrl(QingAppConstants.releasesUrl),
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.bug_report_outlined),
                      title: Text(AppLocalizations.of(context)!.aboutFeedbackTitle),
                      subtitle: Text(AppLocalizations.of(context)!.aboutFeedbackItemSub),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: _showFeedbackMenu,
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.gavel_rounded),
                      title: Text(AppLocalizations.of(context)!.aboutLicensesTitle),
                      subtitle: Text(AppLocalizations.of(context)!.aboutLicensesSub),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: _openLicensesPage,
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.privacy_tip_outlined),
                      title: Text(AppLocalizations.of(context)!.aboutPrivacyTitle),
                      subtitle: Text(AppLocalizations.of(context)!.aboutPrivacySub),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: _openPrivacyPage,
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 20),

              // 5. 简洁页脚
              Center(
                child: Column(
                  children: [
                    Text(
                      '© qing contributors · ${QingAppConstants.licenseName}',
                      style: TextStyle(
                        fontSize: 12,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      AppLocalizations.of(context)!.aboutFooterTagline(info.versionLabel),
                      style: TextStyle(
                        fontSize: 11,
                        color: theme.colorScheme.onSurfaceVariant
                            .withValues(alpha: 0.78),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

class _AppBrandIcon extends StatelessWidget {
  final Uint8List? iconBytes;
  final Color accent;

  const _AppBrandIcon({
    required this.iconBytes,
    required this.accent,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    if (iconBytes != null && iconBytes!.isNotEmpty) {
      return Container(
        width: 68,
        height: 68,
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(18),
          boxShadow: [
            BoxShadow(
              color: Colors.black.withValues(
                alpha: theme.brightness == Brightness.dark ? 0.45 : 0.14,
              ),
              blurRadius: 16,
              offset: const Offset(0, 6),
            ),
          ],
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(18),
          child: Image.memory(
            iconBytes!,
            width: 68,
            height: 68,
            fit: BoxFit.cover,
            gaplessPlayback: true,
            errorBuilder: (_, _, _) => _fallback(),
          ),
        ),
      );
    }
    return _fallback();
  }

  Widget _fallback() => Container(
        width: 68,
        height: 68,
        decoration: BoxDecoration(
          color: accent,
          borderRadius: BorderRadius.circular(18),
        ),
        child: Icon(
          Icons.radar_rounded,
          size: 36,
          color: inkOnAccent(accent),
        ),
      );
}

class _MetaRow extends StatelessWidget {
  final String label;
  final String value;
  final bool mono;
  final Color? valueColor;
  final bool showDivider;

  const _MetaRow({
    required this.label,
    required this.value,
    this.mono = false,
    this.valueColor,
    this.showDivider = true,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      children: [
        InkWell(
          borderRadius: BorderRadius.circular(6),
          onLongPress: () {
            Clipboard.setData(ClipboardData(text: value));
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(content: Text(AppLocalizations.of(context)!.aboutCopiedKv(label, value))),
            );
          },
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 2),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 76,
                  child: Text(
                    label,
                    style: TextStyle(
                      fontSize: 12.5,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
                Expanded(
                  child: Text(
                    value,
                    textAlign: TextAlign.right,
                    style: TextStyle(
                      fontSize: mono ? 12 : 12.5,
                      fontFamily: mono ? 'monospace' : null,
                      fontWeight: FontWeight.w500,
                      color: valueColor ?? theme.colorScheme.onSurface,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
        if (showDivider) const Divider(height: 1),
      ],
    );
  }
}

/// 检查更新结果底栏弹层（支持更新源直切、自定义反代、内置下载与 SHA256 校验安装）。
class _UpdateResultSheet extends StatefulWidget {
  final UpdateCheckResult initialResult;
  final UpdateController updateCtrl;
  final ValueChanged<String> onOpenUrl;

  const _UpdateResultSheet({
    required this.initialResult,
    required this.updateCtrl,
    required this.onOpenUrl,
  });

  @override
  State<_UpdateResultSheet> createState() => _UpdateResultSheetState();
}

class _UpdateResultSheetState extends State<_UpdateResultSheet> {
  late String _editingSource;
  late TextEditingController _mirrorCtrl;
  String _mirrorError = '';

  @override
  void initState() {
    super.initState();
    _editingSource = widget.updateCtrl.sourceMode;
    _mirrorCtrl = TextEditingController(text: widget.updateCtrl.customMirror);
  }

  @override
  void dispose() {
    _mirrorCtrl.dispose();
    super.dispose();
  }

  String _sourceDisplayName(AppLocalizations l10n, String id) {
    return switch (id.toLowerCase()) {
      'jsdelivr_fastly' => l10n.aboutSrcNameJsdelivrFastly,
      'jsdelivr_cdn' => l10n.aboutSrcNameJsdelivrCdn,
      'cnb' => l10n.aboutSrcNameCnb,
      'pages' => l10n.aboutSrcNamePages,
      'github_raw' => l10n.aboutSrcNameGithubRaw,
      'github_api' => l10n.aboutSrcNameGithubApi,
      'custom' => l10n.aboutSrcNameCustom,
      'mirror' => l10n.aboutSrcNameMirror,
      'github' => l10n.aboutSrcNameGithub,
      _ => id,
    };
  }

  String _proxyDisplayLabel(AppLocalizations l10n, String proxyMode) {
    return switch (proxyMode.toLowerCase()) {
      'upstream' => l10n.aboutPillProxyUpstream,
      'system' => l10n.aboutPillProxySystem,
      _ => l10n.aboutPillProxyDirect,
    };
  }

  Future<void> _selectSource(String mode) async {
    setState(() {
      _editingSource = mode;
      _mirrorError = '';
    });
    if (mode == 'custom') {
      return;
    }
    final res = await widget.updateCtrl.saveUpdateSourceConfig(
      source: mode,
      customMirror: _mirrorCtrl.text.trim(),
    );
    if (!mounted) return;
    if (!res.ok) {
      setState(() => _mirrorError = res.error);
      return;
    }
    await widget.updateCtrl.checkForUpdates(silent: false);
  }

  Future<void> _applyCustomMirror() async {
    final res = await widget.updateCtrl.saveUpdateSourceConfig(
      source: 'custom',
      customMirror: _mirrorCtrl.text.trim(),
    );
    if (!mounted) return;
    if (!res.ok) {
      setState(() => _mirrorError = res.error);
      return;
    }
    setState(() {
      _mirrorError = '';
      _mirrorCtrl.text = widget.updateCtrl.customMirror;
    });
    await widget.updateCtrl.checkForUpdates(silent: false);
  }

  void _showNotice(String msg) {
    if (!mounted || msg.trim().isEmpty) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _handleInAppDownload(
    ReleaseAsset asset,
    UpdateCheckResult res,
    List<ReleaseAsset> checksums,
  ) async {
    final checksumUrl = checksums.isNotEmpty
        ? checksums.first.effectiveGithubUrl
        : '';
    await widget.updateCtrl.startInAppDownload(
      asset,
      checksumUrl: checksumUrl,
      mirrors: res.mirrors,
      onInstallNotice: _showNotice,
    );
  }

  Future<void> _handleInstallNow(String filePath) async {
    final inst = await widget.updateCtrl.installDownloadedApk(filePath: filePath);
    if (!mounted) return;
    if (!inst.ok && inst.error.isNotEmpty) {
      _showNotice(inst.error);
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.updateCtrl,
      builder: (context, _) {
        final l10n = AppLocalizations.of(context)!;
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final isDark = theme.brightness == Brightness.dark;
        final result = widget.updateCtrl.lastResult ?? widget.initialResult;
        final dl = widget.updateCtrl.downloadState;
        final curTag = formatVersionTag(result.currentVersion);
        final latestTag = formatVersionTag(result.latestVersion);
        final pubDate = formatPublishedDate(result.publishedAt);
        final primaryAbi = widget.updateCtrl.appInfo.primaryAbi;

        Color bannerColor;
        IconData bannerIcon;
        String bannerTitle;
        if (!result.ok) {
          bannerColor = const Color(0xFFDC2626);
          bannerIcon = Icons.error_outline_rounded;
          bannerTitle = result.rateLimited
              ? l10n.aboutRateLimited
              : l10n.aboutCheckFailedTitle;
        } else if (result.hasUpdate) {
          bannerColor = const Color(0xFF16A34A);
          bannerIcon = Icons.system_update_rounded;
          bannerTitle = l10n.aboutFoundNewVer(latestTag);
        } else if (result.currentIsDev) {
          bannerColor = const Color(0xFFD97706);
          bannerIcon = Icons.science_outlined;
          bannerTitle = l10n.aboutDevBuildBadge(latestTag);
        } else {
          bannerColor = const Color(0xFF16A34A);
          bannerIcon = Icons.verified_rounded;
          bannerTitle = l10n.aboutUpToDateTitle;
        }

        final pkgs = result.assets
            .where((a) => a.kind == 'package')
            .toList(growable: false);
        final recPkgs =
            pkgs.where((a) => a.recommended).toList(growable: false);
        final otherPkgs =
            pkgs.where((a) => !a.recommended).toList(growable: false);
        final checksums = result.assets
            .where((a) => a.kind == 'checksum')
            .toList(growable: false);
        final hasUnsignedRec = recPkgs.any((a) => a.unsigned);
        final isUpToDate =
            result.ok && !result.hasUpdate && !result.currentIsDev;
        final alreadyIgnored = result.ok &&
            result.latestVersion.isNotEmpty &&
            widget.updateCtrl.ignoredVersion.toLowerCase() ==
                formatVersionTag(result.latestVersion).toLowerCase();

        final srcOptions = <(String, String)>[
          ('auto', l10n.aboutSrcAuto),
          ('cn', l10n.aboutSrcCn),
          ('github', l10n.aboutSrcGithub),
          ('custom', l10n.aboutSrcCustom),
        ];

        return DraggableScrollableSheet(
          expand: false,
          initialChildSize: isUpToDate
              ? 0.64
              : (result.ok && result.notes.isNotEmpty ? 0.78 : 0.56),
          minChildSize: 0.40,
          maxChildSize: 0.94,
          builder: (ctx, scrollCtrl) => Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        l10n.aboutCheckUpdates,
                        style: const TextStyle(
                          fontSize: 17,
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                    ),
                    TextButton.icon(
                      style: TextButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                      onPressed: widget.updateCtrl.checking
                          ? null
                          : () => widget.updateCtrl.checkForUpdates(silent: false),
                      icon: widget.updateCtrl.checking
                          ? const SizedBox(
                              width: 14,
                              height: 14,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.refresh_rounded, size: 16),
                      label: Text(l10n.aboutRecheck),
                    ),
                  ],
                ),
              ),
              Expanded(
                child: ListView(
                  controller: scrollCtrl,
                  padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
                  children: [
                    // 更新源切换条（支持自动 / 国内加速 / GitHub 直连 / 自定义反代）
                    Container(
                      padding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
                      decoration: BoxDecoration(
                        color: theme.colorScheme.surfaceContainerHighest
                            .withValues(alpha: isDark ? 0.42 : 0.55),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(
                          color: theme.colorScheme.outlineVariant
                              .withValues(alpha: 0.45),
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            l10n.aboutSourceLabel,
                            style: TextStyle(
                              fontSize: 11.5,
                              fontWeight: FontWeight.w700,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                          const SizedBox(height: 6),
                          Wrap(
                            spacing: 6,
                            runSpacing: 6,
                            children: [
                              for (final (id, label) in srcOptions)
                                ChoiceChip(
                                  showCheckmark: false,
                                  visualDensity: VisualDensity.compact,
                                  materialTapTargetSize:
                                      MaterialTapTargetSize.shrinkWrap,
                                  label: Text(
                                    label,
                                    style: const TextStyle(fontSize: 12),
                                  ),
                                  selected: _editingSource == id,
                                  onSelected: widget.updateCtrl.checking
                                      ? null
                                      : (_) => _selectSource(id),
                                ),
                            ],
                          ),
                          if (_editingSource == 'custom') ...[
                            const SizedBox(height: 8),
                            Row(
                              children: [
                                Expanded(
                                  child: TextField(
                                    controller: _mirrorCtrl,
                                    keyboardType: TextInputType.url,
                                    style: const TextStyle(
                                      fontSize: 12,
                                      fontFamily: 'monospace',
                                    ),
                                    decoration: InputDecoration(
                                      isDense: true,
                                      hintText: l10n.aboutCustomMirrorHint,
                                      contentPadding: const EdgeInsets.symmetric(
                                        horizontal: 10,
                                        vertical: 8,
                                      ),
                                      border: OutlineInputBorder(
                                        borderRadius: BorderRadius.circular(8),
                                      ),
                                    ),
                                  ),
                                ),
                                const SizedBox(width: 8),
                                FilledButton(
                                  style: FilledButton.styleFrom(
                                    backgroundColor: accent,
                                    foregroundColor: inkOnAccent(accent),
                                    visualDensity: VisualDensity.compact,
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 10,
                                      vertical: 8,
                                    ),
                                  ),
                                  onPressed: widget.updateCtrl.checking
                                      ? null
                                      : _applyCustomMirror,
                                  child: Text(
                                    l10n.aboutApplyRecheck,
                                    style: const TextStyle(fontSize: 12),
                                  ),
                                ),
                              ],
                            ),
                          ],
                          if (_mirrorError.isNotEmpty) ...[
                            const SizedBox(height: 6),
                            Text(
                              _mirrorError,
                              style: const TextStyle(
                                fontSize: 11.5,
                                color: Color(0xFFDC2626),
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(height: 10),

                    // 状态提示横幅
                    Container(
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: bannerColor.withValues(alpha: isDark ? 0.18 : 0.10),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(
                          color:
                              bannerColor.withValues(alpha: isDark ? 0.42 : 0.30),
                        ),
                      ),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Icon(bannerIcon, color: bannerColor, size: 20),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  bannerTitle,
                                  style: TextStyle(
                                    fontSize: 14,
                                    fontWeight: FontWeight.w700,
                                    color: readableAccentText(
                                      bannerColor,
                                      theme.brightness,
                                    ),
                                  ),
                                ),
                                if (!result.ok && result.error.isNotEmpty) ...[
                                  const SizedBox(height: 4),
                                  Text(
                                    result.error,
                                    style: TextStyle(
                                      fontSize: 12.5,
                                      height: 1.45,
                                      color: theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                ],
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 10),

                    // 版本与线路胶囊摘要
                    Wrap(
                      spacing: 6,
                      runSpacing: 6,
                      children: [
                        _InfoPill(label: l10n.aboutPillCurrent(curTag)),
                        if (result.ok)
                          _InfoPill(label: l10n.aboutPillLatest(latestTag)),
                        if (pubDate.isNotEmpty)
                          _InfoPill(label: l10n.aboutPillPublished(pubDate)),
                        if (primaryAbi.isNotEmpty)
                          _InfoPill(label: l10n.aboutPillAbi(primaryAbi)),
                        if (result.hitSource.isNotEmpty)
                          _InfoPill(
                            label: l10n.aboutPillSource(
                              _sourceDisplayName(l10n, result.hitSource),
                            ),
                          ),
                        _InfoPill(
                          label: _proxyDisplayLabel(l10n, result.proxyMode),
                        ),
                      ],
                    ),

                    // 应用内 APK 下载进度与校验状态卡片
                    if (dl.state != 'idle' && dl.state.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      _DownloadStatusCard(
                        state: dl,
                        sourceLabelBuilder: (id) => _sourceDisplayName(l10n, id),
                        onCancel: widget.updateCtrl.cancelInAppDownload,
                        onInstall: () => _handleInstallNow(dl.filePath),
                        onOpenOfficial: dl.officialUrl.isNotEmpty
                            ? () => widget.onOpenUrl(dl.officialUrl)
                            : null,
                      ),
                    ],

                    // 已是最新版本：默认将安装包与更新说明收进折叠抽屉，不直接引导更新；有新版本或 dev 构建则完整展开。
                    if (result.ok && isUpToDate) ...[
                      if (result.notes.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Theme(
                          data: theme.copyWith(dividerColor: Colors.transparent),
                          child: ExpansionTile(
                            tilePadding: EdgeInsets.zero,
                            childrenPadding: const EdgeInsets.only(bottom: 4),
                            title: Text(
                              l10n.aboutViewCurNotes,
                              style: TextStyle(
                                fontSize: 12.5,
                                fontWeight: FontWeight.w600,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                            children: [
                              Container(
                                width: double.infinity,
                                padding: const EdgeInsets.all(12),
                                decoration: BoxDecoration(
                                  color: theme
                                      .colorScheme.surfaceContainerHighest
                                      .withValues(alpha: isDark ? 0.45 : 0.55),
                                  borderRadius: BorderRadius.circular(12),
                                  border: Border.all(
                                    color: theme.colorScheme.outlineVariant
                                        .withValues(alpha: 0.5),
                                  ),
                                ),
                                child: _SimpleMarkdownView(
                                  source: result.notes,
                                  onOpenUrl: widget.onOpenUrl,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ],
                      if (pkgs.isNotEmpty || checksums.isNotEmpty) ...[
                        const SizedBox(height: 4),
                        Theme(
                          data: theme.copyWith(dividerColor: Colors.transparent),
                          child: ExpansionTile(
                            tilePadding: EdgeInsets.zero,
                            childrenPadding: const EdgeInsets.only(bottom: 4),
                            title: Text(
                              l10n.aboutViewCurPkgs(pkgs.length),
                              style: TextStyle(
                                fontSize: 12.5,
                                fontWeight: FontWeight.w600,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                            children: [
                              for (final a in [...recPkgs, ...otherPkgs])
                                _AssetDownloadTile(
                                  asset: a,
                                  emphasize: false,
                                  demotePrimary: true,
                                  downloading:
                                      dl.isActive && dl.assetName == a.name,
                                  onInAppDownload: (a.platform == 'android' &&
                                          a.name.toLowerCase().endsWith('.apk'))
                                      ? () => _handleInAppDownload(
                                          a, result, checksums)
                                      : null,
                                  onBrowserDownload: () => widget.onOpenUrl(
                                    a.preferredBrowserUrl(
                                      sourceMode: widget.updateCtrl.sourceMode,
                                      customMirror:
                                          widget.updateCtrl.customMirror,
                                      mirrors: result.mirrors,
                                      proxyMode: result.proxyMode,
                                    ),
                                  ),
                                ),
                              if (checksums.isNotEmpty) ...[
                                const SizedBox(height: 4),
                                Align(
                                  alignment: Alignment.centerLeft,
                                  child: Wrap(
                                    spacing: 8,
                                    runSpacing: 6,
                                    crossAxisAlignment:
                                        WrapCrossAlignment.center,
                                    children: [
                                      Text(
                                        l10n.aboutChecksumTitle,
                                        style: TextStyle(
                                          fontSize: 12,
                                          fontWeight: FontWeight.w600,
                                          color: theme
                                              .colorScheme.onSurfaceVariant,
                                        ),
                                      ),
                                      for (final c in checksums)
                                        ActionChip(
                                          visualDensity: VisualDensity.compact,
                                          avatar: const Icon(
                                            Icons.verified_outlined,
                                            size: 15,
                                          ),
                                          label: Text(
                                            formatAssetSize(c.size).isNotEmpty
                                                ? '${c.name} (${formatAssetSize(c.size)})'
                                                : c.name,
                                            style:
                                                const TextStyle(fontSize: 11.5),
                                          ),
                                          onPressed: () => widget.onOpenUrl(
                                            c.preferredBrowserUrl(
                                              sourceMode:
                                                  widget.updateCtrl.sourceMode,
                                              customMirror: widget
                                                  .updateCtrl.customMirror,
                                              mirrors: result.mirrors,
                                              proxyMode: result.proxyMode,
                                            ),
                                          ),
                                        ),
                                    ],
                                  ),
                                ),
                              ],
                            ],
                          ),
                        ),
                      ],
                    ] else ...[
                      // 推荐安装包（按当前 ABI 匹配）
                      if (result.ok && pkgs.isNotEmpty) ...[
                        const SizedBox(height: 16),
                        Text(
                          recPkgs.isNotEmpty
                              ? l10n.aboutRecDownloads
                              : l10n.aboutAllDownloads,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w700,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 8),
                        for (final a in (recPkgs.isNotEmpty ? recPkgs : pkgs))
                          _AssetDownloadTile(
                            asset: a,
                            emphasize: recPkgs.isNotEmpty,
                            downloading: dl.isActive && dl.assetName == a.name,
                            onInAppDownload: (a.platform == 'android' &&
                                    a.name.toLowerCase().endsWith('.apk'))
                                ? () => _handleInAppDownload(
                                    a, result, checksums)
                                : null,
                            onBrowserDownload: () => widget.onOpenUrl(
                              a.preferredBrowserUrl(
                                sourceMode: widget.updateCtrl.sourceMode,
                                customMirror: widget.updateCtrl.customMirror,
                                mirrors: result.mirrors,
                                proxyMode: result.proxyMode,
                              ),
                            ),
                          ),
                        if (hasUnsignedRec) ...[
                          const SizedBox(height: 4),
                          Text(
                            l10n.aboutUnsignedWarn,
                            style: TextStyle(
                              fontSize: 11.5,
                              height: 1.4,
                              color: isDark
                                  ? const Color(0xFFFBBF24)
                                  : const Color(0xFFB45309),
                            ),
                          ),
                        ],
                        if (recPkgs.isNotEmpty && otherPkgs.isNotEmpty) ...[
                          const SizedBox(height: 6),
                          Theme(
                            data:
                                theme.copyWith(dividerColor: Colors.transparent),
                            child: ExpansionTile(
                              tilePadding: EdgeInsets.zero,
                              childrenPadding: const EdgeInsets.only(bottom: 4),
                              title: Text(
                                l10n.aboutOtherPlatforms(otherPkgs.length),
                                style: TextStyle(
                                  fontSize: 12.5,
                                  fontWeight: FontWeight.w600,
                                  color: theme.colorScheme.onSurfaceVariant,
                                ),
                              ),
                              children: [
                                for (final a in otherPkgs)
                                  _AssetDownloadTile(
                                    asset: a,
                                    emphasize: false,
                                    downloading:
                                        dl.isActive && dl.assetName == a.name,
                                    onInAppDownload: (a.platform == 'android' &&
                                            a.name
                                                .toLowerCase()
                                                .endsWith('.apk'))
                                        ? () => _handleInAppDownload(
                                            a, result, checksums)
                                        : null,
                                    onBrowserDownload: () => widget.onOpenUrl(
                                      a.preferredBrowserUrl(
                                        sourceMode:
                                            widget.updateCtrl.sourceMode,
                                        customMirror:
                                            widget.updateCtrl.customMirror,
                                        mirrors: result.mirrors,
                                        proxyMode: result.proxyMode,
                                      ),
                                    ),
                                  ),
                              ],
                            ),
                          ),
                        ],
                      ],

                      // 完整性校验文件
                      if (result.ok && checksums.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          runSpacing: 6,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Text(
                              l10n.aboutChecksumTitle,
                              style: TextStyle(
                                fontSize: 12,
                                fontWeight: FontWeight.w600,
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                            for (final c in checksums)
                              ActionChip(
                                visualDensity: VisualDensity.compact,
                                avatar: const Icon(
                                  Icons.verified_outlined,
                                  size: 15,
                                ),
                                label: Text(
                                  formatAssetSize(c.size).isNotEmpty
                                      ? '${c.name} (${formatAssetSize(c.size)})'
                                      : c.name,
                                  style: const TextStyle(fontSize: 11.5),
                                ),
                                onPressed: () => widget.onOpenUrl(
                                  c.preferredBrowserUrl(
                                    sourceMode: widget.updateCtrl.sourceMode,
                                    customMirror:
                                        widget.updateCtrl.customMirror,
                                    mirrors: result.mirrors,
                                    proxyMode: result.proxyMode,
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ],

                      // Markdown 更新说明
                      if (result.ok && result.notes.isNotEmpty) ...[
                        const SizedBox(height: 16),
                        Text(
                          l10n.aboutReleaseNotesTitle,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w700,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 8),
                        Container(
                          width: double.infinity,
                          padding: const EdgeInsets.all(12),
                          decoration: BoxDecoration(
                            color: theme.colorScheme.surfaceContainerHighest
                                .withValues(alpha: isDark ? 0.45 : 0.55),
                            borderRadius: BorderRadius.circular(12),
                            border: Border.all(
                              color: theme.colorScheme.outlineVariant
                                  .withValues(alpha: 0.5),
                            ),
                          ),
                          child: _SimpleMarkdownView(
                            source: result.notes,
                            onOpenUrl: widget.onOpenUrl,
                          ),
                        ),
                      ],
                    ],
                  ],
                ),
              ),
              // 底部固定操作栏
              Container(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 14),
                decoration: BoxDecoration(
                  border: Border(
                    top: BorderSide(
                      color: theme.colorScheme.outlineVariant
                          .withValues(alpha: 0.5),
                    ),
                  ),
                ),
                child: Row(
                  children: isUpToDate
                      ? [
                          if (result.cnReleasesUrl.isNotEmpty) ...[
                            Expanded(
                              child: OutlinedButton(
                                onPressed: () =>
                                    widget.onOpenUrl(result.cnReleasesUrl),
                                child: Text(
                                  l10n.aboutOpenCnReleases,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ),
                            const SizedBox(width: 8),
                          ],
                          Expanded(
                            child: OutlinedButton(
                              onPressed: () => widget.onOpenUrl(
                                result.htmlUrl.isNotEmpty
                                    ? result.htmlUrl
                                    : result.releasesUrl,
                              ),
                              child: Text(
                                l10n.aboutOpenReleasesAll,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: FilledButton(
                              style: FilledButton.styleFrom(
                                backgroundColor: accent,
                                foregroundColor: inkOnAccent(accent),
                              ),
                              onPressed: () => Navigator.pop(ctx),
                              child: Text(
                                l10n.commonClose,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          ),
                        ]
                      : [
                          if (result.ok &&
                              result.hasUpdate &&
                              !alreadyIgnored) ...[
                            Expanded(
                              child: OutlinedButton(
                                onPressed: () async {
                                  await widget.updateCtrl
                                      .ignoreVersion(result.latestVersion);
                                  if (!ctx.mounted) return;
                                  Navigator.pop(ctx);
                                  _showNotice(
                                      l10n.aboutIgnoredVerTitle(latestTag));
                                },
                                child: Text(
                                  l10n.aboutIgnoreVerBtn,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ),
                            const SizedBox(width: 8),
                          ],
                          if (result.cnReleasesUrl.isNotEmpty) ...[
                            Expanded(
                              child: OutlinedButton(
                                onPressed: () =>
                                    widget.onOpenUrl(result.cnReleasesUrl),
                                child: Text(
                                  l10n.aboutOpenCnReleases,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ),
                            const SizedBox(width: 8),
                          ],
                          Expanded(
                            flex: 2,
                            child: FilledButton.icon(
                              style: FilledButton.styleFrom(
                                backgroundColor: accent,
                                foregroundColor: inkOnAccent(accent),
                              ),
                              onPressed: () => widget.onOpenUrl(
                                result.htmlUrl.isNotEmpty
                                    ? result.htmlUrl
                                    : result.releasesUrl,
                              ),
                              icon: const Icon(
                                Icons.open_in_new_rounded,
                                size: 17,
                              ),
                              label: Text(
                                result.ok && result.hasUpdate
                                    ? l10n.aboutOpenReleaseOne
                                    : l10n.aboutOpenReleasesAll,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          ),
                        ],
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

class _DownloadStatusCard extends StatelessWidget {
  final UpdateDownloadState state;
  final String Function(String id) sourceLabelBuilder;
  final VoidCallback onCancel;
  final VoidCallback onInstall;
  final VoidCallback? onOpenOfficial;

  const _DownloadStatusCard({
    required this.state,
    required this.sourceLabelBuilder,
    required this.onCancel,
    required this.onInstall,
    this.onOpenOfficial,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final isDark = theme.brightness == Brightness.dark;

    final Color borderColor = state.isDone
        ? const Color(0xFF16A34A)
        : state.isError
            ? const Color(0xFFDC2626)
            : accent.withValues(alpha: 0.55);

    String statusText;
    if (state.state == 'starting') {
      statusText = l10n.aboutDlStarting;
    } else if (state.state == 'downloading') {
      final doneStr = formatAssetSize(state.bytesDone).isNotEmpty
          ? formatAssetSize(state.bytesDone)
          : '0 B';
      final speedStr = formatDownloadSpeed(state.speedBps);
      if (state.bytesTotal > 0) {
        final pct = ((state.bytesDone * 100) ~/ state.bytesTotal).clamp(0, 99);
        statusText = l10n.aboutDlProgress(
          pct,
          doneStr,
          formatAssetSize(state.bytesTotal),
          speedStr,
        );
      } else {
        statusText = l10n.aboutDlProgressNosize(doneStr, speedStr);
      }
    } else if (state.state == 'verifying') {
      statusText = l10n.aboutDlVerifying;
    } else if (state.isDone) {
      statusText =
          state.reused ? l10n.aboutDlReused : l10n.aboutDlDoneVerified;
    } else {
      statusText = state.error;
    }

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest
            .withValues(alpha: isDark ? 0.45 : 0.60),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: borderColor.withValues(alpha: 0.7)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  state.assetName,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: 12,
                    fontFamily: 'monospace',
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              if (state.verified) ...[
                const SizedBox(width: 6),
                QingBadgeTag(
                  text: l10n.aboutShaVerifiedBadge,
                  color: const Color(0xFF16A34A),
                ),
              ] else if (state.isActive &&
                  state.totalAttempts > 0 &&
                  state.currentSource.isNotEmpty) ...[
                const SizedBox(width: 6),
                Text(
                  l10n.aboutDlAttempt(
                    state.attempt,
                    state.totalAttempts,
                    sourceLabelBuilder(state.currentSource),
                  ),
                  style: TextStyle(
                    fontSize: 11,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
          if (state.isActive || state.isDone) ...[
            const SizedBox(height: 8),
            ClipRRect(
              borderRadius: BorderRadius.circular(999),
              child: LinearProgressIndicator(
                value: state.progress,
                minHeight: 6,
                color: state.isDone ? const Color(0xFF16A34A) : accent,
              ),
            ),
          ],
          if (statusText.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              statusText,
              style: TextStyle(
                fontSize: 12,
                height: 1.4,
                color: state.isError
                    ? const Color(0xFFDC2626)
                    : theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.end,
            children: [
              if (state.isActive)
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: onCancel,
                  child: Text(l10n.aboutDlCancelBtn),
                ),
              if (state.isDone && state.verified && state.filePath.isNotEmpty)
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    backgroundColor: const Color(0xFF16A34A),
                    foregroundColor: Colors.white,
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: onInstall,
                  icon: const Icon(Icons.install_mobile_rounded, size: 16),
                  label: Text(l10n.aboutInstallNowBtn),
                ),
              if (state.isError && onOpenOfficial != null)
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    backgroundColor: accent,
                    foregroundColor: inkOnAccent(accent),
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: onOpenOfficial,
                  icon: const Icon(Icons.open_in_new_rounded, size: 15),
                  label: Text(l10n.aboutOpenOfficialBtn),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _InfoPill extends StatelessWidget {
  final String label;

  const _InfoPill({required this.label});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3.5),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.7),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Text(
        label,
        style: TextStyle(
          fontSize: 11.5,
          fontFamily: 'monospace',
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _AssetDownloadTile extends StatelessWidget {
  final ReleaseAsset asset;
  final bool emphasize;
  final bool demotePrimary;
  final bool downloading;
  final VoidCallback? onInAppDownload;
  final VoidCallback onBrowserDownload;

  const _AssetDownloadTile({
    required this.asset,
    required this.emphasize,
    this.demotePrimary = false,
    this.downloading = false,
    this.onInAppDownload,
    required this.onBrowserDownload,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final sz = formatAssetSize(asset.size);
    final isDark = theme.brightness == Brightness.dark;

    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 10, 10, 10),
      decoration: BoxDecoration(
        color: emphasize
            ? accent.withValues(alpha: isDark ? 0.14 : 0.10)
            : theme.colorScheme.surfaceContainerHighest
                .withValues(alpha: isDark ? 0.42 : 0.48),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: emphasize
              ? accent.withValues(alpha: 0.55)
              : theme.colorScheme.outlineVariant.withValues(alpha: 0.4),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            asset.name,
            style: const TextStyle(
              fontSize: 12.5,
              fontFamily: 'monospace',
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              Expanded(
                child: Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    if (emphasize)
                      QingBadgeTag(
                        text: l10n.aboutRecommendedBadge,
                        color: accent,
                      ),
                    if (asset.unsigned)
                      QingBadgeTag(
                        text: l10n.aboutUnsignedBadge,
                        color: const Color(0xFFD97706),
                      ),
                    if (sz.isNotEmpty)
                      Text(
                        sz,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              if (onInAppDownload != null) ...[
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                  ),
                  onPressed: onBrowserDownload,
                  child: Text(
                    l10n.aboutBrowserDlBtn,
                    style: const TextStyle(fontSize: 12),
                  ),
                ),
                const SizedBox(width: 6),
                if (demotePrimary)
                  FilledButton.tonal(
                    style: FilledButton.styleFrom(
                      visualDensity: VisualDensity.compact,
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                    ),
                    onPressed: downloading ? null : onInAppDownload,
                    child: Text(
                      l10n.aboutInappDlBtn,
                      style: const TextStyle(fontSize: 12),
                    ),
                  )
                else
                  FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: accent,
                      foregroundColor: inkOnAccent(accent),
                      visualDensity: VisualDensity.compact,
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                    ),
                    onPressed: downloading ? null : onInAppDownload,
                    child: Text(
                      l10n.aboutInappDlBtn,
                      style: const TextStyle(fontSize: 12),
                    ),
                  ),
              ] else if (emphasize)
                FilledButton(
                  style: FilledButton.styleFrom(
                    backgroundColor: accent,
                    foregroundColor: inkOnAccent(accent),
                    visualDensity: VisualDensity.compact,
                    padding: const EdgeInsets.symmetric(horizontal: 12),
                  ),
                  onPressed: onBrowserDownload,
                  child: Text(l10n.aboutDownloadBtn),
                )
              else
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding: const EdgeInsets.symmetric(horizontal: 12),
                  ),
                  onPressed: onBrowserDownload,
                  child: Text(l10n.aboutDownloadBtn),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// 轻量安全 Markdown 渲染器（零外部依赖，支持 Release Notes 常用语法）。
class _SimpleMarkdownView extends StatelessWidget {
  final String source;
  final ValueChanged<String> onOpenUrl;

  const _SimpleMarkdownView({
    required this.source,
    required this.onOpenUrl,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final lines = source.replaceAll('\r\n', '\n').replaceAll('\r', '\n').split('\n');
    final widgets = <Widget>[];
    var i = 0;

    while (i < lines.length) {
      final ln = lines[i];
      final trimmed = ln.trim();
      if (trimmed.isEmpty) {
        i++;
        continue;
      }

      // 代码块
      if (trimmed.startsWith('```')) {
        final buf = <String>[];
        i++;
        while (i < lines.length && !lines[i].trim().startsWith('```')) {
          buf.add(lines[i]);
          i++;
        }
        if (i < lines.length) i++;
        widgets.add(
          Container(
            width: double.infinity,
            margin: const EdgeInsets.symmetric(vertical: 4),
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: theme.colorScheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(8),
            ),
            child: SelectableText(
              buf.join('\n'),
              style: const TextStyle(
                fontSize: 11.5,
                height: 1.45,
                fontFamily: 'monospace',
              ),
            ),
          ),
        );
        continue;
      }

      // 标题
      final hMatch = RegExp(r'^(#{1,6})\s+(.+?)\s*#*$').firstMatch(trimmed);
      if (hMatch != null) {
        final level = hMatch.group(1)!.length;
        final text = hMatch.group(2)!;
        final size = switch (level) {
          1 => 16.0,
          2 => 14.5,
          3 => 13.5,
          _ => 13.0,
        };
        widgets.add(
          Padding(
            padding: EdgeInsets.only(top: widgets.isEmpty ? 0 : 8, bottom: 4),
            child: _InlineMarkdownText(
              text: text,
              baseStyle: TextStyle(
                fontSize: size,
                fontWeight: FontWeight.w700,
                color: theme.colorScheme.onSurface,
                height: 1.4,
              ),
              onOpenUrl: onOpenUrl,
            ),
          ),
        );
        i++;
        continue;
      }

      // 分割线
      if (RegExp(r'^([-*_])(?:\s*\1){2,}$').hasMatch(trimmed)) {
        widgets.add(const Padding(
          padding: EdgeInsets.symmetric(vertical: 6),
          child: Divider(height: 1),
        ));
        i++;
        continue;
      }

      // 引用
      if (trimmed.startsWith('>')) {
        final qLines = <String>[];
        while (i < lines.length && lines[i].trim().startsWith('>')) {
          qLines.add(lines[i].trim().replaceFirst(RegExp(r'^>\s?'), ''));
          i++;
        }
        widgets.add(
          Container(
            margin: const EdgeInsets.symmetric(vertical: 4),
            padding: const EdgeInsets.fromLTRB(10, 6, 8, 6),
            decoration: BoxDecoration(
              border: Border(
                left: BorderSide(
                  color: theme.colorScheme.primary.withValues(alpha: 0.7),
                  width: 3,
                ),
              ),
            ),
            child: _InlineMarkdownText(
              text: qLines.join('\n'),
              baseStyle: TextStyle(
                fontSize: 12.5,
                height: 1.5,
                color: theme.colorScheme.onSurfaceVariant,
              ),
              onOpenUrl: onOpenUrl,
            ),
          ),
        );
        continue;
      }

      // 无序列表 / 任务列表
      final ulMatch = RegExp(r'^([ \t]*)[-*+]\s+(.*)$').firstMatch(ln);
      if (ulMatch != null) {
        final indent = ulMatch.group(1)!.length >= 2 ? 14.0 : 0.0;
        var body = ulMatch.group(2)!;
        final chk = RegExp(r'^\[( |x|X)\]\s+(.*)$').firstMatch(body);
        final prefix = chk != null
            ? (chk.group(1)!.toLowerCase() == 'x' ? '☑ ' : '☐ ')
            : '• ';
        if (chk != null) body = chk.group(2)!;
        widgets.add(
          Padding(
            padding: EdgeInsets.fromLTRB(indent, 2, 0, 2),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  prefix,
                  style: TextStyle(
                    fontSize: 12.5,
                    height: 1.5,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                Expanded(
                  child: _InlineMarkdownText(
                    text: body,
                    baseStyle: TextStyle(
                      fontSize: 12.5,
                      height: 1.5,
                      color: theme.colorScheme.onSurface,
                    ),
                    onOpenUrl: onOpenUrl,
                  ),
                ),
              ],
            ),
          ),
        );
        i++;
        continue;
      }

      // 有序列表
      final olMatch = RegExp(r'^([ \t]*)(\d+\.)\s+(.*)$').firstMatch(ln);
      if (olMatch != null) {
        final indent = olMatch.group(1)!.length >= 2 ? 14.0 : 0.0;
        widgets.add(
          Padding(
            padding: EdgeInsets.fromLTRB(indent, 2, 0, 2),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${olMatch.group(2)!} ',
                  style: TextStyle(
                    fontSize: 12.5,
                    height: 1.5,
                    fontWeight: FontWeight.w600,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                Expanded(
                  child: _InlineMarkdownText(
                    text: olMatch.group(3)!,
                    baseStyle: TextStyle(
                      fontSize: 12.5,
                      height: 1.5,
                      color: theme.colorScheme.onSurface,
                    ),
                    onOpenUrl: onOpenUrl,
                  ),
                ),
              ],
            ),
          ),
        );
        i++;
        continue;
      }

      // 普通段落
      final pLines = <String>[];
      while (i < lines.length &&
          lines[i].trim().isNotEmpty &&
          !lines[i].trim().startsWith('```') &&
          !lines[i].trim().startsWith('#') &&
          !lines[i].trim().startsWith('>') &&
          !RegExp(r'^([-*_])(?:\s*\1){2,}$').hasMatch(lines[i].trim()) &&
          !RegExp(r'^[-*+]\s+').hasMatch(lines[i].trim()) &&
          !RegExp(r'^\d+\.\s+').hasMatch(lines[i].trim())) {
        pLines.add(lines[i].trim());
        i++;
      }
      widgets.add(
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 2.5),
          child: _InlineMarkdownText(
            text: pLines.join('\n'),
            baseStyle: TextStyle(
              fontSize: 12.5,
              height: 1.5,
              color: theme.colorScheme.onSurface,
            ),
            onOpenUrl: onOpenUrl,
          ),
        ),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: widgets,
    );
  }
}

class _InlineMarkdownText extends StatefulWidget {
  final String text;
  final TextStyle baseStyle;
  final ValueChanged<String> onOpenUrl;

  const _InlineMarkdownText({
    required this.text,
    required this.baseStyle,
    required this.onOpenUrl,
  });

  @override
  State<_InlineMarkdownText> createState() => _InlineMarkdownTextState();
}

class _InlineMarkdownTextState extends State<_InlineMarkdownText> {
  final List<TapGestureRecognizer> _recognizers = [];

  @override
  void dispose() {
    for (final r in _recognizers) {
      r.dispose();
    }
    super.dispose();
  }

  List<InlineSpan> _parseInline(BuildContext context, String input) {
    for (final r in _recognizers) {
      r.dispose();
    }
    _recognizers.clear();

    final theme = Theme.of(context);
    final linkColor = theme.brightness == Brightness.dark
        ? const Color(0xFF60A5FA)
        : const Color(0xFF1D4ED8);
    final codeBg = theme.colorScheme.surfaceContainerHighest;

    final pattern = RegExp(
      r'`([^`\n]+)`'
      r'|\[([^\]]+)\]\((https?://[^)\s]+)\)'
      r'|\*\*([^*]+)\*\*'
      r'|__([^_]+)__'
      r'|~~([^~]+)~~'
      r'|\*([^*\n]+)\*'
      r'|(https?://[^\s<>"）)]+)',
    );

    final spans = <InlineSpan>[];
    var last = 0;
    for (final m in pattern.allMatches(input)) {
      if (m.start > last) {
        spans.add(TextSpan(text: input.substring(last, m.start)));
      }
      if (m.group(1) != null) {
        spans.add(
          TextSpan(
            text: m.group(1),
            style: widget.baseStyle.copyWith(
              fontFamily: 'monospace',
              fontSize: (widget.baseStyle.fontSize ?? 12.5) - 0.8,
              backgroundColor: codeBg,
            ),
          ),
        );
      } else if (m.group(2) != null && m.group(3) != null) {
        final url = m.group(3)!;
        final rec = TapGestureRecognizer()..onTap = () => widget.onOpenUrl(url);
        _recognizers.add(rec);
        spans.add(
          TextSpan(
            text: m.group(2),
            style: widget.baseStyle.copyWith(
              color: linkColor,
              decoration: TextDecoration.underline,
            ),
            recognizer: rec,
          ),
        );
      } else if (m.group(4) != null || m.group(5) != null) {
        spans.add(
          TextSpan(
            text: m.group(4) ?? m.group(5),
            style: widget.baseStyle.copyWith(fontWeight: FontWeight.w700),
          ),
        );
      } else if (m.group(6) != null) {
        spans.add(
          TextSpan(
            text: m.group(6),
            style: widget.baseStyle.copyWith(
              decoration: TextDecoration.lineThrough,
            ),
          ),
        );
      } else if (m.group(7) != null) {
        spans.add(
          TextSpan(
            text: m.group(7),
            style: widget.baseStyle.copyWith(fontStyle: FontStyle.italic),
          ),
        );
      } else if (m.group(8) != null) {
        final url = m.group(8)!;
        final rec = TapGestureRecognizer()..onTap = () => widget.onOpenUrl(url);
        _recognizers.add(rec);
        spans.add(
          TextSpan(
            text: url,
            style: widget.baseStyle.copyWith(
              color: linkColor,
              decoration: TextDecoration.underline,
            ),
            recognizer: rec,
          ),
        );
      }
      last = m.end;
    }
    if (last < input.length) {
      spans.add(TextSpan(text: input.substring(last)));
    }
    return spans;
  }

  @override
  Widget build(BuildContext context) {
    return Text.rich(
      TextSpan(
        style: widget.baseStyle,
        children: _parseInline(context, widget.text),
      ),
    );
  }
}

/// 开源许可中心页面：展示项目 LICENSE、第三方组件声明及 Flutter 依赖许可。
class _LicensesHubPage extends StatelessWidget {
  final AppMetadata appInfo;
  final ValueChanged<String> onOpenUrl;

  const _LicensesHubPage({
    required this.appInfo,
    required this.onOpenUrl,
  });

  void _openNotice(
    BuildContext context,
    String fileName,
    String title, {
    bool renderMarkdown = false,
  }) {
    Navigator.of(context).push(
      qingPageRoute(
        _NoticeAssetViewerPage(
          fileName: fileName,
          title: title,
          renderMarkdown: renderMarkdown,
          onOpenUrl: onOpenUrl,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(AppLocalizations.of(context)!.aboutLicensesTitle)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
        children: [
          Card(
            child: Column(
              children: [
                ListTile(
                  leading: const Icon(Icons.description_outlined),
                  title: Text(AppLocalizations.of(context)!.aboutLicMitTitle),
                  subtitle: Text(AppLocalizations.of(context)!.aboutLicMitSub),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => _openNotice(
                    context,
                    'LICENSE',
                    'MIT License',
                  ),
                ),
                const Divider(height: 1),
                ListTile(
                  leading: const Icon(Icons.layers_outlined),
                  title: Text(AppLocalizations.of(context)!.aboutLicThirdTitle),
                  subtitle: Text(AppLocalizations.of(context)!.aboutLicThirdSub),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => _openNotice(
                    context,
                    'THIRD_PARTY_NOTICES.md',
                    AppLocalizations.of(context)!.aboutLicThirdTitle,
                    renderMarkdown: true,
                  ),
                ),
                const Divider(height: 1),
                ListTile(
                  leading: const Icon(Icons.flutter_dash_rounded),
                  title: Text(AppLocalizations.of(context)!.aboutLicFlutterTitle),
                  subtitle: Text(AppLocalizations.of(context)!.aboutLicFlutterSub),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () {
                    showLicensePage(
                      context: context,
                      applicationName: QingAppConstants.appName,
                      applicationVersion: appInfo.versionLabel,
                      applicationLegalese:
                          '© qing contributors · ${QingAppConstants.licenseName}',
                    );
                  },
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.open_in_new_rounded),
              title: Text(AppLocalizations.of(context)!.aboutLicRepoOnline),
              subtitle: const Text('github.com/qover12/qing'),
              onTap: () => onOpenUrl(QingAppConstants.repoUrl),
            ),
          ),
        ],
      ),
    );
  }
}

class _NoticeAssetViewerPage extends StatefulWidget {
  final String fileName;
  final String title;
  final bool renderMarkdown;
  final ValueChanged<String> onOpenUrl;

  const _NoticeAssetViewerPage({
    required this.fileName,
    required this.title,
    required this.onOpenUrl,
    this.renderMarkdown = false,
  });

  @override
  State<_NoticeAssetViewerPage> createState() => _NoticeAssetViewerPageState();
}

class _NoticeAssetViewerPageState extends State<_NoticeAssetViewerPage> {
  String _content = '';
  String _error = '';
  bool _loading = true;
  late bool _markdownMode;

  @override
  void initState() {
    super.initState();
    _markdownMode = widget.renderMarkdown;
    _load();
  }

  Future<void> _load() async {
    try {
      final res = await NativeBridge.readNoticeAsset(widget.fileName);
      if (!mounted) return;
      if (res['ok'] == true) {
        setState(() {
          _content = (res['content'] as String?) ?? '';
          _loading = false;
        });
      } else {
        setState(() {
          _error = (res['error'] as String?) ?? LocaleController.currentL10n.aboutLicReadFail;
          _loading = false;
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = '${LocaleController.currentL10n.aboutLicReadFail}: $e';
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(widget.title),
        actions: [
          if (!_loading && _content.isNotEmpty && widget.renderMarkdown)
            IconButton(
              tooltip: _markdownMode ? AppLocalizations.of(context)!.aboutLicViewRaw : AppLocalizations.of(context)!.aboutLicViewMd,
              icon: Icon(
                _markdownMode ? Icons.code_rounded : Icons.article_outlined,
              ),
              onPressed: () => setState(() => _markdownMode = !_markdownMode),
            ),
          if (!_loading && _content.isNotEmpty)
            IconButton(
              tooltip: AppLocalizations.of(context)!.aboutLicCopyAll,
              icon: const Icon(Icons.copy_rounded),
              onPressed: () {
                Clipboard.setData(ClipboardData(text: _content));
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(content: Text(AppLocalizations.of(context)!.aboutLicCopiedAll)),
                );
              },
            ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error.isNotEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Text(
                      _error,
                      textAlign: TextAlign.center,
                      style: TextStyle(color: theme.colorScheme.error),
                    ),
                  ),
                )
              : SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
                  child: _markdownMode
                      ? _SimpleMarkdownView(
                          source: _content,
                          onOpenUrl: widget.onOpenUrl,
                        )
                      : SelectableText(
                          _content,
                          style: const TextStyle(
                            fontSize: 12,
                            height: 1.5,
                            fontFamily: 'monospace',
                          ),
                        ),
                ),
    );
  }
}

/// 隐私与合规说明页面。
class _PrivacyCompliancePage extends StatelessWidget {
  final ValueChanged<String> onOpenUrl;

  const _PrivacyCompliancePage({required this.onOpenUrl});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(AppLocalizations.of(context)!.aboutPrivacyTitle)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 28),
        children: [
          _PolicyCard(
            icon: Icons.phonelink_lock_rounded,
            title: AppLocalizations.of(context)!.aboutPrivLocalTitle,
            body: AppLocalizations.of(context)!.aboutPrivLocalBody,
          ),
          const SizedBox(height: 10),
          _PolicyCard(
            icon: Icons.analytics_outlined,
            title: AppLocalizations.of(context)!.aboutPrivNoTelTitle,
            body: AppLocalizations.of(context)!.aboutPrivNoTelBody,
          ),
          const SizedBox(height: 10),
          _PolicyCard(
            icon: Icons.cloud_sync_outlined,
            title: AppLocalizations.of(context)!.aboutPrivUpdTitle,
            body: AppLocalizations.of(context)!.aboutPrivUpdBody,
          ),
          const SizedBox(height: 10),
          _PolicyCard(
            icon: Icons.admin_panel_settings_outlined,
            title: AppLocalizations.of(context)!.aboutPrivPermTitle,
            body: AppLocalizations.of(context)!.aboutPrivPermBody,
          ),
          const SizedBox(height: 10),
          _PolicyCard(
            icon: Icons.balance_rounded,
            title: AppLocalizations.of(context)!.aboutPrivDiscTitle,
            body: AppLocalizations.of(context)!.aboutPrivDiscBody,
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.open_in_new_rounded),
              title: Text(AppLocalizations.of(context)!.aboutPrivSecTitle),
              subtitle: Text(AppLocalizations.of(context)!.aboutPrivSecSub),
              onTap: () => onOpenUrl(
                '${QingAppConstants.repoUrl}/blob/main/SECURITY.md',
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PolicyCard extends StatelessWidget {
  final IconData icon;
  final String title;
  final String body;

  const _PolicyCard({
    required this.icon,
    required this.title,
    required this.body,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(icon, color: accent, size: 19),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    title,
                    style: const TextStyle(
                      fontSize: 14.5,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              body,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.55,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
