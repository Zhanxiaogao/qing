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
      'Mode: ${prefs.mode == "collaborative" ? "协同模式 (${prefs.collabAddr})" : "本机单体模式"}',
      'Core: ${status.coreRunning ? "已就绪" : "未启动"}${goVer.isNotEmpty ? " ($goVer)" : ""}',
      'TUN: ${status.tunRunning ? "运行中" : "已停止"}（活跃 ${status.activeConns} / 累计 ${status.totalConns}）',
      'API: ${status.apiAddr} · Proxy: ${status.proxyAddr}',
      'Network: ${status.underlyingNetwork.isNotEmpty ? status.underlyingNetwork : "检测中"}',
      'License: ${QingAppConstants.licenseName}',
      'Repo: ${QingAppConstants.repoUrl}',
    ];
    return lines.join('\n');
  }

  Future<void> _copyEnvInfo({String message = '已复制版本与环境信息'}) async {
    await Clipboard.setData(ClipboardData(text: _buildEnvSummary()));
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message)),
    );
  }

  Future<void> _openUrl(String rawUrl) async {
    final url = rawUrl.trim();
    if (url.isEmpty) return;
    final messenger = ScaffoldMessenger.of(context);
    try {
      final res = await NativeBridge.openExternalUrl(url);
      if (res['ok'] == true) return;
      final err = (res['error'] as String?)?.trim() ?? '无法打开浏览器';
      await Clipboard.setData(ClipboardData(text: url));
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(content: Text('$err，已将链接复制到剪贴板')),
      );
    } catch (_) {
      await Clipboard.setData(ClipboardData(text: url));
      if (!mounted) return;
      messenger.showSnackBar(
        const SnackBar(content: Text('无法调用系统浏览器，已将链接复制到剪贴板')),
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

  Future<void> _handleForceRecheck() async {
    final res = await widget.updateCtrl.checkForUpdates(silent: false);
    if (!mounted) return;
    await _showUpdateSheet(res);
  }

  Future<void> _showUpdateSheet(UpdateCheckResult result) async {
    if (_openingSheet || !mounted) return;
    _openingSheet = true;
    try {
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        showDragHandle: true,
        builder: (ctx) => _UpdateResultSheet(
          result: result,
          updateCtrl: widget.updateCtrl,
          onOpenUrl: _openUrl,
          onRecheck: () {
            Navigator.pop(ctx);
            _handleForceRecheck();
          },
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
              const QingSheetHeader(
                title: '问题反馈',
                subtitle: '提 Issue 时附上环境信息可显著加快定位速度',
              ),
              const SizedBox(height: 6),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.copy_all_rounded),
                title: const Text('复制环境信息并前往反馈'),
                subtitle: const Text('自动复制版本、机型、ABI 与内核状态后打开 GitHub Issues'),
                onTap: () => Navigator.pop(ctx, 'copy_and_open'),
              ),
              const Divider(height: 1),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.open_in_new_rounded),
                title: const Text('直接打开 GitHub Issues'),
                subtitle: const Text('前往问题与建议模板选择页'),
                onTap: () => Navigator.pop(ctx, 'open'),
              ),
            ],
          ),
        ),
      ),
    );
    if (!mounted || action == null) return;
    if (action == 'copy_and_open') {
      await _copyEnvInfo(message: '已复制环境信息，正在打开 GitHub Issues');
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
            ? '正在查询 GitHub 最新正式版…'
            : lastRes == null
                ? '上次检查：${formatRelativeCheckTime(lastCheck)}'
                : lastRes.ok
                    ? (lastRes.hasUpdate
                        ? '发现新版本 ${formatVersionTag(lastRes.latestVersion)} · ${formatRelativeCheckTime(lastCheck)}'
                        : lastRes.currentIsDev
                            ? '当前为开发构建，最新正式版 ${formatVersionTag(lastRes.latestVersion)}'
                            : '已是最新版本 · ${formatRelativeCheckTime(lastCheck)}')
                    : '上次检查失败 · 点击重新检查';

        return Scaffold(
          appBar: AppBar(title: const Text('关于')),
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
                              text: '新版本 $pendingVer',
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
                                ? '正在检查更新…'
                                : (hasUpdate
                                    ? '查看新版本 $pendingVer'
                                    : '检查更新'),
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
                          const Expanded(
                            child: Text(
                              '版本与环境信息',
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
                            label: const Text('复制环境'),
                          ),
                        ],
                      ),
                      const SizedBox(height: 4),
                      _MetaRow(label: '当前版本', value: info.versionLabel),
                      _MetaRow(
                        label: '应用包名',
                        value: info.packageName.isNotEmpty
                            ? info.packageName
                            : 'com.qing.proxy',
                        mono: true,
                      ),
                      _MetaRow(label: '运行平台', value: info.platformLabel),
                      _MetaRow(label: '设备型号', value: info.deviceDisplayName),
                      _MetaRow(
                        label: '运行模式',
                        value: prefs.mode == 'collaborative'
                            ? '桌面端协同'
                            : '本机单体',
                      ),
                      _MetaRow(
                        label: '内核引擎',
                        value: status.coreRunning
                            ? '已就绪${(_healthMeta?.goVersion.isNotEmpty ?? false) ? " · ${_healthMeta!.goVersion}" : ""}'
                            : '未启动',
                        mono: _healthMeta?.goVersion.isNotEmpty ?? false,
                      ),
                      _MetaRow(
                        label: '签名状态',
                        value: info.signingLabel,
                        valueColor: info.signingKind == 'debug'
                            ? (isDark
                                ? const Color(0xFFFBBF24)
                                : const Color(0xFFB45309))
                            : null,
                      ),
                      const _MetaRow(
                        label: '开源协议',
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
                      title: const Text('启动时自动检查更新'),
                      subtitle: const Text(
                        '每 24 小时最多静默检查一次正式版，仅显示提示徽章不弹窗打扰',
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
                          '已忽略版本 ${widget.updateCtrl.ignoredVersion}',
                        ),
                        subtitle: const Text('不再在设置卡片与导航栏显示该版本提醒'),
                        trailing: TextButton(
                          onPressed: widget.updateCtrl.clearIgnoredVersion,
                          child: const Text('恢复提醒'),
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
                      title: const Text('GitHub 项目主页'),
                      subtitle: const Text('github.com/qover12/qing'),
                      trailing: const Icon(Icons.open_in_new_rounded, size: 18),
                      onTap: () => _openUrl(QingAppConstants.repoUrl),
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.new_releases_outlined),
                      title: const Text('Releases 发行页'),
                      subtitle: const Text('查看全部历史版本、校验和与多平台安装包'),
                      trailing: const Icon(Icons.open_in_new_rounded, size: 18),
                      onTap: () => _openUrl(QingAppConstants.releasesUrl),
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.bug_report_outlined),
                      title: const Text('问题反馈'),
                      subtitle: const Text('提交 Bug 报告或功能建议（支持附带环境信息）'),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: _showFeedbackMenu,
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.gavel_rounded),
                      title: const Text('开源许可'),
                      subtitle: const Text('MIT 协议、第三方组件声明与 Flutter 依赖许可'),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: _openLicensesPage,
                    ),
                    const Divider(height: 1),
                    ListTile(
                      leading: const Icon(Icons.privacy_tip_outlined),
                      title: const Text('隐私与合规说明'),
                      subtitle: const Text('本地抓包数据说明、无遥测政策与免责声明'),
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
                      '${info.versionLabel} · 仅限合法授权调试使用',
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
              SnackBar(content: Text('已复制$label：$value')),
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

/// 检查更新结果底栏弹层（展示状态、Markdown 说明、按 ABI 推荐 APK 与校验和）。
class _UpdateResultSheet extends StatelessWidget {
  final UpdateCheckResult result;
  final UpdateController updateCtrl;
  final ValueChanged<String> onOpenUrl;
  final VoidCallback onRecheck;

  const _UpdateResultSheet({
    required this.result,
    required this.updateCtrl,
    required this.onOpenUrl,
    required this.onRecheck,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final isDark = theme.brightness == Brightness.dark;
    final curTag = formatVersionTag(result.currentVersion);
    final latestTag = formatVersionTag(result.latestVersion);
    final pubDate = formatPublishedDate(result.publishedAt);
    final primaryAbi = updateCtrl.appInfo.primaryAbi;

    Color bannerColor;
    IconData bannerIcon;
    String bannerTitle;
    if (!result.ok) {
      bannerColor = const Color(0xFFDC2626);
      bannerIcon = Icons.error_outline_rounded;
      bannerTitle = result.rateLimited ? '请求频率受限' : '检查更新失败';
    } else if (result.hasUpdate) {
      bannerColor = const Color(0xFF16A34A);
      bannerIcon = Icons.system_update_rounded;
      bannerTitle = '发现新版本 $latestTag';
    } else if (result.currentIsDev) {
      bannerColor = const Color(0xFFD97706);
      bannerIcon = Icons.science_outlined;
      bannerTitle = '当前为开发构建 · 最新正式版 $latestTag';
    } else {
      bannerColor = const Color(0xFF16A34A);
      bannerIcon = Icons.verified_rounded;
      bannerTitle = '当前已是最新版本';
    }

    final pkgs =
        result.assets.where((a) => a.kind == 'package').toList(growable: false);
    final recPkgs = pkgs.where((a) => a.recommended).toList(growable: false);
    final otherPkgs = pkgs.where((a) => !a.recommended).toList(growable: false);
    final checksums =
        result.assets.where((a) => a.kind == 'checksum').toList(growable: false);
    final hasUnsignedRec = recPkgs.any((a) => a.unsigned);
    final alreadyIgnored = result.ok &&
        result.latestVersion.isNotEmpty &&
        updateCtrl.ignoredVersion.toLowerCase() ==
            formatVersionTag(result.latestVersion).toLowerCase();

    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: result.ok && result.notes.isNotEmpty ? 0.72 : 0.48,
      minChildSize: 0.35,
      maxChildSize: 0.92,
      builder: (ctx, scrollCtrl) => Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
            child: Row(
              children: [
                const Expanded(
                  child: Text(
                    '检查更新',
                    style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800),
                  ),
                ),
                TextButton.icon(
                  style: TextButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                  ),
                  onPressed: onRecheck,
                  icon: const Icon(Icons.refresh_rounded, size: 16),
                  label: const Text('重新检查'),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              controller: scrollCtrl,
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
              children: [
                // 状态提示横幅
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: bannerColor.withValues(alpha: isDark ? 0.18 : 0.10),
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(
                      color: bannerColor.withValues(alpha: isDark ? 0.42 : 0.30),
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

                // 版本胶囊摘要
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _InfoPill(label: '当前 $curTag'),
                    if (result.ok) _InfoPill(label: '最新 $latestTag'),
                    if (pubDate.isNotEmpty) _InfoPill(label: '发布 $pubDate'),
                    if (primaryAbi.isNotEmpty) _InfoPill(label: '架构 $primaryAbi'),
                  ],
                ),

                // 推荐安装包（按当前 ABI 匹配）
                if (result.ok && pkgs.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Text(
                    recPkgs.isNotEmpty
                        ? '推荐下载（已匹配当前设备架构，通过浏览器下载）'
                        : '发行产物（未匹配到当前架构专属包）',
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
                      onDownload: () => onOpenUrl(a.downloadUrl),
                    ),
                  if (hasUnsignedRec) ...[
                    const SizedBox(height: 4),
                    Text(
                      '提示：当前产物标注为未签名（unsigned），无法直接覆盖安装正式签名版；安装前请核对签名来源。',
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
                      data: theme.copyWith(dividerColor: Colors.transparent),
                      child: ExpansionTile(
                        tilePadding: EdgeInsets.zero,
                        childrenPadding: const EdgeInsets.only(bottom: 4),
                        title: Text(
                          '其他平台产物（${otherPkgs.length} 项）',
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
                              onDownload: () => onOpenUrl(a.downloadUrl),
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
                        '完整性校验',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      for (final c in checksums)
                        ActionChip(
                          visualDensity: VisualDensity.compact,
                          avatar: const Icon(Icons.verified_outlined, size: 15),
                          label: Text(
                            formatAssetSize(c.size).isNotEmpty
                                ? '${c.name} (${formatAssetSize(c.size)})'
                                : c.name,
                            style: const TextStyle(fontSize: 11.5),
                          ),
                          onPressed: () => onOpenUrl(c.downloadUrl),
                        ),
                    ],
                  ),
                ],

                // Markdown 更新说明
                if (result.ok && result.notes.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Text(
                    '更新说明',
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
                      onOpenUrl: onOpenUrl,
                    ),
                  ),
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
                  color: theme.colorScheme.outlineVariant.withValues(alpha: 0.5),
                ),
              ),
            ),
            child: Row(
              children: [
                if (result.ok && result.hasUpdate && !alreadyIgnored) ...[
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        await updateCtrl.ignoreVersion(result.latestVersion);
                        if (!ctx.mounted) return;
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text('已忽略版本 $latestTag'),
                          ),
                        );
                      },
                      child: const Text('忽略此版本'),
                    ),
                  ),
                  const SizedBox(width: 10),
                ],
                Expanded(
                  flex: 2,
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                      backgroundColor: accent,
                      foregroundColor: inkOnAccent(accent),
                    ),
                    onPressed: () => onOpenUrl(
                      result.htmlUrl.isNotEmpty
                          ? result.htmlUrl
                          : result.releasesUrl,
                    ),
                    icon: const Icon(Icons.open_in_new_rounded, size: 17),
                    label: Text(
                      result.ok && result.hasUpdate
                          ? '前往 Release 页面'
                          : '前往 Releases 页面',
                    ),
                  ),
                ),
              ],
            ),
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
  final VoidCallback onDownload;

  const _AssetDownloadTile({
    required this.asset,
    required this.emphasize,
    required this.onDownload,
  });

  @override
  Widget build(BuildContext context) {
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
      child: Row(
        children: [
          Expanded(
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
                const SizedBox(height: 4),
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    if (emphasize)
                      QingBadgeTag(text: '推荐', color: accent),
                    if (asset.unsigned)
                      const QingBadgeTag(
                        text: '未签名',
                        color: Color(0xFFD97706),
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
              ],
            ),
          ),
          const SizedBox(width: 8),
          if (emphasize)
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: accent,
                foregroundColor: inkOnAccent(accent),
                visualDensity: VisualDensity.compact,
                padding: const EdgeInsets.symmetric(horizontal: 12),
              ),
              onPressed: onDownload,
              child: const Text('下载'),
            )
          else
            OutlinedButton(
              style: OutlinedButton.styleFrom(
                visualDensity: VisualDensity.compact,
                padding: const EdgeInsets.symmetric(horizontal: 12),
              ),
              onPressed: onDownload,
              child: const Text('下载'),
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
      appBar: AppBar(title: const Text('开源许可')),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
        children: [
          Card(
            child: Column(
              children: [
                ListTile(
                  leading: const Icon(Icons.description_outlined),
                  title: const Text('项目开源协议（MIT License）'),
                  subtitle: const Text('读取 APK 内置的 LICENSE 全文'),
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
                  title: const Text('第三方开源组件声明'),
                  subtitle: const Text('读取 APK 内置的 THIRD_PARTY_NOTICES.md'),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => _openNotice(
                    context,
                    'THIRD_PARTY_NOTICES.md',
                    '第三方开源组件声明',
                    renderMarkdown: true,
                  ),
                ),
                const Divider(height: 1),
                ListTile(
                  leading: const Icon(Icons.flutter_dash_rounded),
                  title: const Text('Flutter 与 Dart 依赖许可'),
                  subtitle: const Text('查看框架与社区依赖库的完整授权文本'),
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
              title: const Text('在线查看源代码仓库'),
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
          _error = (res['error'] as String?) ?? '未能读取许可文件';
          _loading = false;
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = '读取许可文件失败：$e';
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
              tooltip: _markdownMode ? '查看原文' : '排版视图',
              icon: Icon(
                _markdownMode ? Icons.code_rounded : Icons.article_outlined,
              ),
              onPressed: () => setState(() => _markdownMode = !_markdownMode),
            ),
          if (!_loading && _content.isNotEmpty)
            IconButton(
              tooltip: '复制全文',
              icon: const Icon(Icons.copy_rounded),
              onPressed: () {
                Clipboard.setData(ClipboardData(text: _content));
                ScaffoldMessenger.of(context).showSnackBar(
                  const SnackBar(content: Text('已复制许可全文')),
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
      appBar: AppBar(title: const Text('隐私与合规说明')),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 28),
        children: [
          const _PolicyCard(
            icon: Icons.phonelink_lock_rounded,
            title: '本地抓包与零上传',
            body: '本工具的所有流量捕获、HTTPS 解密、规则重写与会话历史默认均在你的设备本地处理与存储，不会向开发者或任何第三方服务器上传抓包内容。在协同模式下，流量仅发送至你主动配对的桌面端地址。',
          ),
          const SizedBox(height: 10),
          const _PolicyCard(
            icon: Icons.analytics_outlined,
            title: '无遥测与广告',
            body: '应用不包含任何广告 SDK、行为埋点、崩溃遥测或设备画像上报逻辑。所有运行偏好（主题、强调色、过滤规则、配对信息等）均仅保存在本机应用私有目录中。',
          ),
          const SizedBox(height: 10),
          const _PolicyCard(
            icon: Icons.cloud_sync_outlined,
            title: '检查更新联网说明',
            body: '仅在启用「启动时自动检查更新」或你手动点击「检查更新」时，应用才会向 GitHub 官方接口（api.github.com）发起一次只读 GET 请求以获取最新正式版信息；不携带任何账号凭据、设备唯一标识或抓包数据。你可随时在「关于」页关闭自动检查。',
          ),
          const SizedBox(height: 10),
          const _PolicyCard(
            icon: Icons.admin_panel_settings_outlined,
            title: '系统权限用途说明',
            body: '• VPN 权限：用于本机流量接管与分析；\n'
                '• 应用列表查询：仅用于「分应用抓包过滤」与展示请求来源应用；\n'
                '• 相机权限：仅在协同扫码配对桌面端时按需申请；\n'
                '• 悬浮窗 / 通知权限：仅用于抓包状态展示与断点快捷操作。',
          ),
          const SizedBox(height: 10),
          const _PolicyCard(
            icon: Icons.balance_rounded,
            title: '开源许可与免责声明',
            body: 'Qing 基于 MIT License 开源提供，不对软件的适用性或无缺陷作任何明示或默示担保。请仅在你拥有或获得明确授权的设备、网络与应用上进行调试测试，严禁用于任何违法违规用途。',
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.open_in_new_rounded),
              title: const Text('查看项目安全策略（SECURITY.md）'),
              subtitle: const Text('了解漏洞报告与安全响应流程'),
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
