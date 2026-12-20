import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// CA 证书管理页（本机独立根 CA 与多桌面端根 CA 解耦共存）：
/// - 区块 1：手机本机独立根 CA（专用于独立模式抓包，严格按 SHA-256 指纹校验是否安装生效）
/// - 区块 2：已配对桌面端根 CA 列表（每台电脑独立展示状态，支持热追加至模块/系统/用户共存）
/// - 区块 3：真正过期或无主孤立的失效 qing 证书清理（绝不误伤在用的本机/桌面端证书）
/// - 区块 4：高级折叠详情与模块内所有共存证书列表
class CertPage extends StatefulWidget {
  final CaptureController ctrl;

  const CertPage({super.key, required this.ctrl});

  @override
  State<CertPage> createState() => _CertPageState();
}

class _CertPageState extends State<CertPage> with WidgetsBindingObserver {
  CertStatus _cert = const CertStatus();
  bool _loading = true;
  bool _busy = false;
  bool _needsRebootBanner = false;
  bool _refreshInFlight = false;
  bool _pendingSilentRefresh = false;
  String _lastStatusKey = '';

  String _computeStatusKey() {
    final p = widget.ctrl.prefs;
    final st = widget.ctrl.status;
    final deskSig = p.desktops.map((d) => '${d.id}:${d.caSha256}').join(',');
    return '${p.mode}|${p.activeDesktopId}|${st.coreRunning}|${st.caHash}|$deskSig';
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _lastStatusKey = _computeStatusKey();
    widget.ctrl.statusVersion.addListener(_onStatusChanged);
    _refresh();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      // 从系统 KeyChain 安装用户证书或 Root 管理器返回时立即刷新真实信任库状态。
      _refresh(silent: true);
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    widget.ctrl.statusVersion.removeListener(_onStatusChanged);
    super.dispose();
  }

  void _onStatusChanged() {
    if (!mounted) return;
    final nextKey = _computeStatusKey();
    if (nextKey == _lastStatusKey) return;
    _lastStatusKey = nextKey;
    _refresh(silent: true);
  }

  Future<void> _refresh({bool silent = false}) async {
    if (_refreshInFlight) {
      if (silent) _pendingSilentRefresh = true;
      return;
    }
    _refreshInFlight = true;
    if (mounted && !silent) setState(() => _loading = true);
    try {
      final st = await NativeBridge.getCertStatus();
      if (mounted) setState(() => _cert = st);
    } finally {
      _refreshInFlight = false;
      if (mounted) setState(() => _loading = false);
      if (_pendingSilentRefresh && mounted) {
        _pendingSilentRefresh = false;
        _refresh(silent: true);
      }
    }
  }

  Future<void> _installModule({
    required String action,
    bool forceReinstall = false,
  }) async {
    setState(() => _busy = true);
    try {
      final res = await NativeBridge.certModuleAction(
        action: action,
        forceReinstall: forceReinstall,
      );
      if (!mounted) return;
      final ok = res['ok'] == true;
      if (ok && res['needsReboot'] == true) {
        setState(() => _needsRebootBanner = true);
      }
      _toast(
        ok
            ? ((res['message'] as String?) ?? LocaleController.currentL10n.certModOpOk)
            : ((res['error'] as String?) ?? LocaleController.currentL10n.certModOpFail),
      );
      await _refresh();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _installSystemRoot() async {
    setState(() => _busy = true);
    try {
      final res = await NativeBridge.installSystemCertRoot();
      if (!mounted) return;
      _toast(
        res['ok'] == true
            ? (res['message'] as String?) ?? LocaleController.currentL10n.certSysInstallOk
            : (res['error'] as String?) ?? LocaleController.currentL10n.certRootInstallFail,
      );
      await _refresh();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _installUser() async {
    setState(() => _busy = true);
    try {
      final res = await NativeBridge.installUserCert();
      if (!mounted) return;
      _toast(
        res['ok'] == true
            ? LocaleController.currentL10n.certExportedLocalMsg('${res['savedPath'] ?? 'Download'}')
            : LocaleController.currentL10n.certInstallFailErr('${res['error'] ?? ""}'),
      );
      await _refresh();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _installDesktopCert(
    DesktopCertStatus desk,
    String method,
  ) async {
    setState(() => _busy = true);
    try {
      final res = await NativeBridge.installDesktopCert(
        desktopId: desk.desktopId,
        controlAddr: desk.controlAddr,
        desktopName: desk.displayName,
        method: method,
      );
      if (!mounted) return;
      final ok = res['ok'] == true;
      if (ok && res['needsReboot'] == true) {
        setState(() => _needsRebootBanner = true);
      }
      _toast(
        ok
            ? ((res['message'] as String?) ??
                (method == 'user'
                    ? LocaleController.currentL10n.certExportedDeskMsg(desk.displayName)
                    : LocaleController.currentL10n.certInstalledDeskOk(desk.displayName)))
            : ((res['error'] as String?) ?? LocaleController.currentL10n.certInstallDeskFail),
      );
      await _refresh();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _deleteCerts(
    List<String> fileNames, {
    bool force = false,
  }) async {
    if (fileNames.isEmpty) return;
    setState(() => _busy = true);
    try {
      final res = await NativeBridge.deleteStaleCerts(fileNames, force: force);
      if (!mounted) return;
      _toast(
        res['ok'] == true
            ? ((res['message'] as String?) ?? LocaleController.currentL10n.certDeletedOne)
            : ((res['error'] as String?) ?? LocaleController.currentL10n.historyDeleteFail),
      );
      await _refresh();
    } catch (e) {
      if (mounted) _toast(LocaleController.currentL10n.certDeleteErr('$e'));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _confirmDeleteModuleCert(CertEntryInfo c) async {
    final isProtected = (c.isCurrentCA || c.isKnownDesktopCA) && !c.expired;
    final roleDesc = c.isCurrentCA
        ? LocaleController.currentL10n.certRoleLocal
        : (c.isKnownDesktopCA
            ? LocaleController.currentL10n.certRolePairedDesk(c.ownerLabel.isNotEmpty ? c.ownerLabel : c.subjectCN)
            : (c.expired
                ? LocaleController.currentL10n.certRoleExpired
                : (c.stale ? LocaleController.currentL10n.certRoleStale : LocaleController.currentL10n.certRoleThirdParty)));
    final msg = isProtected
        ? LocaleController.currentL10n.certForceDeleteWarn(c.subjectCN, c.fileName, roleDesc)
        : LocaleController.currentL10n.certNormalDeleteMsg(c.subjectCN, c.fileName, roleDesc);
    final ok = await showDangerConfirmDialog(
      context,
      title: isProtected ? LocaleController.currentL10n.certForceDeleteTitle : LocaleController.currentL10n.certDeleteTitle,
      message: msg,
      confirmLabel: isProtected ? LocaleController.currentL10n.certForceDeleteBtn : LocaleController.currentL10n.commonDelete,
    );
    if (!ok || !mounted) return;
    await _deleteCerts([c.fileName], force: isProtected);
  }

  Future<void> _confirmCleanStaleCerts(List<CertEntryInfo> targets) async {
    if (targets.isEmpty) {
      _toast(LocaleController.currentL10n.certNoStale);
      return;
    }
    final ok = await showDangerConfirmDialog(
      context,
      title: AppLocalizations.of(context)!.certCleanStaleTitle,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            AppLocalizations.of(context)!.certCleanStaleDesc(targets.length),
            style: const TextStyle(fontSize: 13),
          ),
          const SizedBox(height: 8),
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 180),
            child: SingleChildScrollView(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: targets
                    .map(
                      (c) => Padding(
                        padding: const EdgeInsets.only(bottom: 4),
                        child: Text(
                          '• ${c.subjectCN} (${c.fileName}) · ${c.expired ? AppLocalizations.of(context)!.certExpiredShort : AppLocalizations.of(context)!.certRoleStale}',
                          style: const TextStyle(
                            fontSize: 12,
                            fontFamily: 'monospace',
                          ),
                        ),
                      ),
                    )
                    .toList(),
              ),
            ),
          ),
        ],
      ),
      confirmLabel: LocaleController.currentL10n.certConfirmClean,
    );
    if (!ok || !mounted) return;
    await _installModule(action: 'clean_stale');
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  String _frameworkLabel(String fw) {
    return switch (fw) {
      'magisk' => 'Magisk',
      'ksu' => 'KernelSU',
      'apatch' => 'APatch',
      'root' => 'Root',
      _ => AppLocalizations.of(context)!.certNoRootDetected,
    };
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final effectiveOk = _cert.effectiveInstalled;

    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context)!.certTitle),
        actions: [
          IconButton(
            tooltip: AppLocalizations.of(context)!.certRefreshStatusTip,
            onPressed: _loading || _busy ? null : () => _refresh(),
            icon: const Icon(Icons.refresh_rounded),
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.fromLTRB(14, 12, 14, 108),
              children: [
                if (_needsRebootBanner || _cert.moduleState == 'pending_reboot')
                  _buildRebootBanner(theme),
                if (_cert.moduleState == 'inactive_mount')
                  _buildInactiveMountBanner(theme),
                if (_cert.caExpired)
                  _buildExpiredBanner(theme),

                // ① 手机本机独立根 CA 状态（仅用于独立模式抓包，与桌面端证书彻底解耦）
                if (effectiveOk)
                  _buildInstalledHeroCard(theme)
                else
                  _buildNotInstalledStatusCard(theme, accent),

                // ② 仅在本机独立 CA 尚未绝对生效时，展示安装引导（追加模式不破坏已共存的桌面端证书）
                if (!effectiveOk) ...[
                  const SizedBox(height: 12),
                  _buildModuleInstallCard(theme, accent),
                  const SizedBox(height: 10),
                  _buildSystemDirectCard(theme),
                  const SizedBox(height: 10),
                  _buildUserCertCard(theme, accent),
                ],

                // ③ 已配对多桌面端根 CA 管理（每台桌面端独立检测与热追加共存）
                if (_cert.desktopCerts.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  _buildDesktopCertsSection(theme, accent),
                ],

                // ④ 真正过期或无主遗留的孤立 qing 证书
                if (_cert.staleCerts.isNotEmpty) ...[
                  const SizedBox(height: 14),
                  _buildStaleCertsCard(theme),
                ],

                // ⑤ 折叠区：本机指纹与模块内全部共存证书明细
                const SizedBox(height: 14),
                _buildAdvancedExpansion(theme),
              ],
            ),
    );
  }

  Widget _buildRebootBanner(ThemeData theme) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        color: const Color(0xFF0284C7).withValues(alpha: 0.14),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              const Icon(Icons.restart_alt_rounded, color: Color(0xFF0284C7)),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  AppLocalizations.of(context)!.certModuleRebootHint,
                  style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600),
                ),
              ),
              const SizedBox(width: 8),
              FilledButton.tonal(
                onPressed: _busy
                    ? null
                    : () async {
                        final ok = await showDangerConfirmDialog(
                          context,
                          title: AppLocalizations.of(context)!.certRebootTitle,
                          message: AppLocalizations.of(context)!.certRebootMsg,
                          confirmLabel: AppLocalizations.of(context)!.certRebootBtn,
                        );
                        if (!ok || !mounted) return;
                        final res = await NativeBridge.rebootDevice();
                        if (res['ok'] != true && mounted) {
                          _toast(LocaleController.currentL10n.certManualRebootHint);
                        }
                      },
                child: Text(AppLocalizations.of(context)!.certRebootTitle),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildInactiveMountBanner(ThemeData theme) {
    const warn = Color(0xFFD97706);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        color: warn.withValues(alpha: 0.12),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              const Icon(Icons.warning_amber_rounded, color: warn),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  AppLocalizations.of(context)!.certModuleNotMounted,
                  style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildExpiredBanner(ThemeData theme) {
    const err = Color(0xFFDC2626);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        color: err.withValues(alpha: 0.12),
        child: Padding(
          padding: EdgeInsets.all(14),
          child: Row(
            children: [
              Icon(Icons.error_outline_rounded, color: err),
              SizedBox(width: 10),
              Expanded(
                child: Text(
                  AppLocalizations.of(context)!.certLocalExpiredWarn,
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600,
                    color: err,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildInstalledHeroCard(ThemeData theme) {
    const green = Color(0xFF16A34A);
    final isDark = theme.brightness == Brightness.dark;
    final viaText = _cert.effectiveVia == 'module'
        ? AppLocalizations.of(context)!.certModuleActiveVer(_cert.moduleVersion.isEmpty ? _cert.moduleTargetVersion : _cert.moduleVersion)
        : AppLocalizations.of(context)!.certSystemActiveVerified;

    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(18),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: isDark
              ? [
                  green.withValues(alpha: 0.22),
                  const Color(0xFF1A1D24),
                ]
              : [
                  green.withValues(alpha: 0.12),
                  Colors.white,
                ],
        ),
        border: Border.all(color: green.withValues(alpha: 0.45), width: 1.2),
      ),
      child: Row(
        children: [
          Container(
            width: 52,
            height: 52,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: green.withValues(alpha: 0.18),
              border: Border.all(color: green.withValues(alpha: 0.55)),
            ),
            child: const Icon(
              Icons.check_rounded,
              color: green,
              size: 32,
            ),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      AppLocalizations.of(context)!.certLocalReady,
                      style: TextStyle(
                        fontSize: 16.5,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 8, vertical: 2),
                      decoration: BoxDecoration(
                        color: green.withValues(alpha: 0.16),
                        borderRadius: BorderRadius.circular(20),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.verified_rounded, size: 13, color: green),
                          SizedBox(width: 3),
                          Text(
                            AppLocalizations.of(context)!.certLocalAvailableTag,
                            style: TextStyle(
                              fontSize: 11,
                              fontWeight: FontWeight.w700,
                              color: green,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Text(
                  viaText,
                  style: const TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600,
                    color: green,
                  ),
                ),
                const SizedBox(height: 3),
                Text(
                  AppLocalizations.of(context)!.certLocalDecoupledNote,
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
    );
  }

  Widget _buildNotInstalledStatusCard(ThemeData theme, Color accent) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(Icons.verified_user_outlined, color: accent, size: 22),
                const SizedBox(width: 8),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        AppLocalizations.of(context)!.certLocalCardTitle,
                        style: TextStyle(
                          fontSize: 15.5,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        'Android ${_cert.release} · ${_frameworkLabel(_cert.rootFramework)}',
                        style: TextStyle(
                          fontSize: 11.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              decoration: BoxDecoration(
                color: accent.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Text(
                AppLocalizations.of(context)!.certLocalCardDesc,
                style: TextStyle(fontSize: 12, height: 1.45),
              ),
            ),
            const SizedBox(height: 12),
            _statusRow(AppLocalizations.of(context)!.certRowModuleHasLocal, _cert.currentCAInModule),
            const SizedBox(height: 6),
            _statusRow(AppLocalizations.of(context)!.certRowSystemVerified, _cert.systemInstalled),
            const SizedBox(height: 6),
            _statusRow(AppLocalizations.of(context)!.certRowUserCa, _cert.userInstalled),
          ],
        ),
      ),
    );
  }

  Widget _buildDesktopCertsSection(ThemeData theme, Color accent) {
    const green = Color(0xFF16A34A);
    const warn = Color(0xFFF59E0B);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(left: 2, bottom: 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                AppLocalizations.of(context)!.certPairedDeskSec,
                style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 2),
              Text(
                AppLocalizations.of(context)!.certPairedDeskSub,
                style: TextStyle(
                  fontSize: 11.5,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        ..._cert.desktopCerts.map((d) {
          final ok = d.effectiveInstalled;
          final badgeColor = ok ? green : (d.userInstalled ? warn : theme.colorScheme.outline);
          final badgeText = switch (d.effectiveVia) {
            'module' => AppLocalizations.of(context)!.certBadgeModule,
            'system' => AppLocalizations.of(context)!.certBadgeSystem,
            'user' => AppLocalizations.of(context)!.certBadgeUser,
            _ => AppLocalizations.of(context)!.certBadgeNotInstalled,
          };
          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Icon(
                          ok
                              ? Icons.verified_rounded
                              : Icons.desktop_windows_rounded,
                          size: 20,
                          color: ok ? green : accent,
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            d.displayName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              fontSize: 14.5,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 8, vertical: 2),
                          decoration: BoxDecoration(
                            color: badgeColor.withValues(alpha: 0.16),
                            borderRadius: BorderRadius.circular(12),
                          ),
                          child: Text(
                            badgeText,
                            style: TextStyle(
                              fontSize: 11,
                              fontWeight: FontWeight.w700,
                              color: badgeColor,
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 4),
                    Text(
                      '${d.proxyAddr}${d.caHashFile.isNotEmpty ? " · ${d.caHashFile}" : ""}',
                      style: TextStyle(
                        fontSize: 12,
                        fontFamily: 'monospace',
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                    if (!ok) ...[
                      const SizedBox(height: 10),
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: [
                          if (_cert.hasRoot)
                            FilledButton.tonalIcon(
                              onPressed: _busy
                                  ? null
                                  : () => _installDesktopCert(d, 'module'),
                              icon: const Icon(Icons.extension_rounded, size: 16),
                              label: Text(_cert.moduleInstalled
                                  ? AppLocalizations.of(context)!.certHotAppendModule
                                  : AppLocalizations.of(context)!.certFlashModule),
                            ),
                          if (_cert.hasRoot)
                            OutlinedButton(
                              onPressed: _busy
                                  ? null
                                  : () => _installDesktopCert(d, 'system'),
                              child: Text(AppLocalizations.of(context)!.certRootSystemBtn),
                            ),
                          OutlinedButton(
                            onPressed: _busy
                                ? null
                                : () => _installDesktopCert(d, 'user'),
                            child: Text(AppLocalizations.of(context)!.certUserCertBtn),
                          ),
                        ],
                      ),
                    ],
                  ],
                ),
              ),
            ),
          );
        }),
      ],
    );
  }

  Widget _buildStaleCertsCard(ThemeData theme) {
    const warn = Color(0xFFF59E0B);
    final names = _cert.staleCerts.map((e) => e.fileName).toList();
    return Card(
      color: warn.withValues(alpha: 0.10),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: warn.withValues(alpha: 0.45)),
      ),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.warning_amber_rounded, color: warn, size: 20),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.certStaleBanner(_cert.staleCerts.length),
                    style: const TextStyle(
                      fontSize: 13.5,
                      fontWeight: FontWeight.w700,
                      color: warn,
                    ),
                  ),
                ),
                FilledButton.tonal(
                  onPressed: _busy
                      ? null
                      : () async {
                          final ok = await showDangerConfirmDialog(
                            context,
                            title: AppLocalizations.of(context)!.certCleanStaleShortTitle,
                            message:
                                AppLocalizations.of(context)!.certCleanAllStaleMsg(_cert.staleCerts.length),
                            confirmLabel: LocaleController.currentL10n.certConfirmClean,
                          );
                          if (!ok || !mounted) return;
                          await _deleteCerts(names);
                        },
                  style: FilledButton.styleFrom(
                    foregroundColor: const Color(0xFFDC2626),
                    padding: const EdgeInsets.symmetric(horizontal: 12),
                  ),
                  child: Text(AppLocalizations.of(context)!.certOneTapClean),
                ),
              ],
            ),
            const SizedBox(height: 8),
            ..._cert.staleCerts.map(
              (c) => Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        AppLocalizations.of(context)!.certStaleItemMeta(c.subjectCN, c.fileName, c.notAfter, c.expired ? AppLocalizations.of(context)!.certExpiredShort : AppLocalizations.of(context)!.certStaleOrphanTag),
                        style: TextStyle(
                          fontSize: 11.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                    IconButton(
                      visualDensity: VisualDensity.compact,
                      tooltip: AppLocalizations.of(context)!.certDeleteThisCert,
                      icon: const Icon(
                        Icons.delete_outline_rounded,
                        size: 18,
                        color: Color(0xFFDC2626),
                      ),
                      onPressed: _busy
                          ? null
                          : () => _confirmDeleteModuleCert(c),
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

  Widget _buildModuleInstallCard(ThemeData theme, Color accent) {
    final modInstalled = _cert.moduleInstalled;
    final btnLabel = !modInstalled
        ? AppLocalizations.of(context)!.certOpt1FlashBtn(_cert.moduleTargetVersion)
        : (_cert.moduleNeedsUpgrade
            ? AppLocalizations.of(context)!.certOpt1UpgradeBtn
            : AppLocalizations.of(context)!.certOpt1HotAddBtn);

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    AppLocalizations.of(context)!.certOpt1Title,
                    style:
                        TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                  ),
                ),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
                  decoration: BoxDecoration(
                    color: accent.withValues(alpha: 0.16),
                    borderRadius: BorderRadius.circular(6),
                  ),
                  child: Text(
                    AppLocalizations.of(context)!.certPermanentTag,
                    style: TextStyle(
                      fontSize: 10.5,
                      fontWeight: FontWeight.w700,
                      color: readableAccentText(
                        accent,
                        theme.brightness,
                      ),
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              AppLocalizations.of(context)!.certOpt1Desc,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.45,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 12),
            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                ),
                onPressed: _busy
                    ? null
                    : () => _installModule(
                          action: !modInstalled
                              ? 'install'
                              : (_cert.moduleNeedsUpgrade
                                  ? 'overwrite'
                                  : 'add'),
                        ),
                icon: const Icon(Icons.extension_rounded),
                label: Text(
                  btnLabel,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
            ),
            if (!_cert.hasRoot) ...[
              const SizedBox(height: 6),
              Text(
                AppLocalizations.of(context)!.certNoSuHint,
                style: TextStyle(
                  fontSize: 11.5,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildSystemDirectCard(ThemeData theme) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(context)!.certOpt2Title,
              style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              AppLocalizations.of(context)!.certOpt2Desc,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.45,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 10),
            SizedBox(
              width: double.infinity,
              child: OutlinedButton.icon(
                onPressed: _busy ? null : _installSystemRoot,
                icon: const Icon(Icons.admin_panel_settings_outlined),
                label: Text(
                  _cert.hasRoot
                      ? AppLocalizations.of(context)!.certOpt2BtnReady
                      : AppLocalizations.of(context)!.certOpt2BtnNoSu,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildUserCertCard(ThemeData theme, Color accent) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              AppLocalizations.of(context)!.certOpt3Title,
              style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              AppLocalizations.of(context)!.certOpt3Desc,
              style: TextStyle(
                fontSize: 12.5,
                height: 1.45,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 10),
            SizedBox(
              width: double.infinity,
              child: OutlinedButton.icon(
                onPressed: _busy ? null : _installUser,
                icon: const Icon(Icons.download_rounded),
                label: Text(AppLocalizations.of(context)!.certOpt3Btn),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAdvancedExpansion(ThemeData theme) {
    return Card(
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        title: Text(
          AppLocalizations.of(context)!.certDetailsTitle,
          style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
        ),
        subtitle: Text(
          _cert.caHashFile.isNotEmpty
              ? AppLocalizations.of(context)!.certDetailsSubMeta(_cert.caHashFile, _cert.caNotAfter.isEmpty ? '-' : _cert.caNotAfter)
              : AppLocalizations.of(context)!.certDetailsSubHint,
          style: TextStyle(
            fontSize: 11.5,
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: _busy
                    ? null
                    : () async {
                        setState(() => _busy = true);
                        try {
                          final b64 =
                              await widget.ctrl.api.downloadCertP12Base64();
                          if (!mounted) return;
                          if (b64 == null || b64.isEmpty) {
                            _toast(LocaleController.currentL10n.certExportP12Fail);
                            return;
                          }
                          final res =
                              await NativeBridge.exportAndShareBinaryFile(
                            fileName: 'qing-ca.p12',
                            base64Content: b64,
                            mimeType: 'application/x-pkcs12',
                            share: true,
                          );
                          if (!mounted) return;
                          _toast(res['ok'] == true
                              ? LocaleController.currentL10n.certExportedP12
                              : LocaleController.currentL10n.captureListExportFailErr('${res['error'] ?? LocaleController.currentL10n.historyUnknownError}'));
                        } catch (e) {
                          if (mounted) _toast(LocaleController.currentL10n.certExportP12Ex('$e'));
                        } finally {
                          if (mounted) setState(() => _busy = false);
                        }
                      },
                icon: const Icon(Icons.key_rounded, size: 17),
                label: Text(AppLocalizations.of(context)!.certExportP12Btn),
              ),
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  foregroundColor: const Color(0xFFDC2626),
                ),
                onPressed: _busy
                    ? null
                    : () async {
                        final ok = await showDangerConfirmDialog(
                          context,
                          title: AppLocalizations.of(context)!.certRegenTitle,
                          message:
                              AppLocalizations.of(context)!.certRegenMsg,
                          confirmLabel: AppLocalizations.of(context)!.certRegenBtn,
                        );
                        if (!ok || !mounted) return;
                        setState(() => _busy = true);
                        final (genOk, err) =
                            await widget.ctrl.api.regenerateRootCA();
                        if (!mounted) return;
                        setState(() => _busy = false);
                        _toast(genOk
                            ? LocaleController.currentL10n.certRegenOk
                            : LocaleController.currentL10n.certRegenFail(err));
                        if (genOk) await _refresh();
                      },
                icon: const Icon(Icons.autorenew_rounded, size: 17),
                label: Text(AppLocalizations.of(context)!.certRegenFullBtn),
              ),
            ],
          ),
          const SizedBox(height: 10),
          if (_cert.sha256.isNotEmpty)
            InkWell(
              onTap: () {
                Clipboard.setData(ClipboardData(text: _cert.sha256));
                _toast(LocaleController.currentL10n.certCopiedSha256);
              },
              child: Container(
                width: double.infinity,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest
                      .withValues(alpha: 0.5),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      AppLocalizations.of(context)!.certSysFileLabel(_cert.caHashFile),
                      style: const TextStyle(
                          fontSize: 12, fontFamily: 'monospace'),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      AppLocalizations.of(context)!.certSha256TapCopy(_cert.sha256),
                      style: TextStyle(
                        fontSize: 11,
                        fontFamily: 'monospace',
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          if (_cert.moduleInstalled) ...[
            const SizedBox(height: 12),
            Row(
              children: [
                Text(
                  AppLocalizations.of(context)!.certModuleCertsSec(_cert.moduleCerts.length),
                  style: const TextStyle(
                      fontSize: 12.5, fontWeight: FontWeight.w700),
                ),
                const Spacer(),
                TextButton(
                  style: TextButton.styleFrom(
                    foregroundColor: const Color(0xFFDC2626),
                  ),
                  onPressed: _busy
                      ? null
                      : () {
                          final staleTargets = _cert.moduleCerts
                              .where((c) =>
                                  (c.stale || c.expired) &&
                                  !c.isCurrentCA &&
                                  !c.isKnownDesktopCA)
                              .toList();
                          _confirmCleanStaleCerts(staleTargets);
                        },
                  child: Text(AppLocalizations.of(context)!.certCleanOrphanBtn),
                ),
              ],
            ),
            ..._cert.moduleCerts.map(
              (c) {
                final tag = c.isCurrentCA
                    ? AppLocalizations.of(context)!.certLocalCaShort
                    : (c.isKnownDesktopCA
                        ? c.ownerLabel
                        : (c.expired
                            ? AppLocalizations.of(context)!.certExpiredShort
                            : (c.stale ? LocaleController.currentL10n.certRoleStale : LocaleController.currentL10n.certRoleThirdParty)));
                final tagColor = c.isCurrentCA
                    ? const Color(0xFF16A34A)
                    : (c.isKnownDesktopCA
                        ? const Color(0xFF0284C7)
                        : (c.stale
                            ? const Color(0xFFF59E0B)
                            : theme.colorScheme.onSurfaceVariant));
                return ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Text(
                    '${c.subjectCN} (${c.fileName})',
                    style: const TextStyle(fontSize: 12.5),
                  ),
                  subtitle: Text(
                    AppLocalizations.of(context)!.certExpiresTag(c.notAfter, tag),
                    style: TextStyle(fontSize: 11, color: tagColor),
                  ),
                  trailing: IconButton(
                    tooltip: (c.isCurrentCA || c.isKnownDesktopCA) && !c.expired
                        ? AppLocalizations.of(context)!.certForceDeleteShort
                        : AppLocalizations.of(context)!.certDeleteThisCert,
                    icon: const Icon(
                      Icons.delete_outline_rounded,
                      size: 18,
                      color: Color(0xFFDC2626),
                    ),
                    onPressed: _busy ? null : () => _confirmDeleteModuleCert(c),
                  ),
                );
              },
            ),
          ],
        ],
      ),
    );
  }

  Widget _statusRow(String label, bool ok) {
    final color = ok ? const Color(0xFF16A34A) : const Color(0xFF9CA3AF);
    return Row(
      children: [
        Icon(
          ok
              ? Icons.check_circle_rounded
              : Icons.radio_button_unchecked_rounded,
          size: 18,
          color: color,
        ),
        const SizedBox(width: 8),
        Expanded(child: Text(label, style: const TextStyle(fontSize: 13))),
        Text(
          ok ? AppLocalizations.of(context)!.commonReady : AppLocalizations.of(context)!.commonDisabled,
          style: TextStyle(
            fontSize: 12,
            fontWeight: FontWeight.w600,
            color: color,
          ),
        ),
      ],
    );
  }
}
