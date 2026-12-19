import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';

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
            ? ((res['message'] as String?) ?? '证书模块操作成功')
            : ((res['error'] as String?) ?? '证书模块操作失败'),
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
            ? (res['message'] as String?) ?? '系统级证书安装成功'
            : (res['error'] as String?) ?? 'Root 安装失败',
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
            ? '已导出本机证书至 ${res['savedPath'] ?? "Download"}，请在系统弹窗中完成安装'
            : '安装失败：${res['error'] ?? ""}',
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
                    ? '已导出「${desk.displayName}」证书，请在系统弹窗完成安装'
                    : '「${desk.displayName}」证书安装成功'))
            : ((res['error'] as String?) ?? '安装桌面端证书失败'),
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
            ? ((res['message'] as String?) ?? '已删除证书')
            : ((res['error'] as String?) ?? '删除失败'),
      );
      await _refresh();
    } catch (e) {
      if (mounted) _toast('删除证书失败：$e');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _confirmDeleteModuleCert(CertEntryInfo c) async {
    final isProtected = (c.isCurrentCA || c.isKnownDesktopCA) && !c.expired;
    final roleDesc = c.isCurrentCA
        ? '本机当前独立根证书'
        : (c.isKnownDesktopCA
            ? '已配对桌面端证书（${c.ownerLabel.isNotEmpty ? c.ownerLabel : c.subjectCN}）'
            : (c.expired
                ? '已过期证书'
                : (c.stale ? '无主旧证' : '第三方证书')));
    final msg = isProtected
        ? '警告：「${c.subjectCN}」(${c.fileName}) 是正在使用的$roleDesc。\n\n强制删除后，对应模式的 HTTPS 解密会立即失效，需要重新安装证书。确定强制删除吗？'
        : '确定删除证书「${c.subjectCN}」(${c.fileName} · $roleDesc) 吗？此操作将从模块与系统证书目录永久移除该文件。';
    final ok = await showDangerConfirmDialog(
      context,
      title: isProtected ? '高危操作：强制删除在用根证书' : '删除证书',
      message: msg,
      confirmLabel: isProtected ? '强制删除' : '删除',
    );
    if (!ok || !mounted) return;
    await _deleteCerts([c.fileName], force: isProtected);
  }

  Future<void> _confirmCleanStaleCerts(List<CertEntryInfo> targets) async {
    if (targets.isEmpty) {
      _toast('当前没有可清理的过期或无主旧证');
      return;
    }
    final ok = await showDangerConfirmDialog(
      context,
      title: '清理过期与无主旧证',
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '即将清理以下 ${targets.length} 张过期或无主旧证（本机当前 CA、已配对桌面端 CA 及第三方证书将被保留）：',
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
                          '• ${c.subjectCN} (${c.fileName}) · ${c.expired ? "已过期" : "无主旧证"}',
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
      confirmLabel: '确认清理',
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
      _ => '未检测到 Root',
    };
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final effectiveOk = _cert.effectiveInstalled;

    return Scaffold(
      appBar: AppBar(
        title: const Text('CA 证书管理'),
        actions: [
          IconButton(
            tooltip: '重新检测证书状态',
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
              const Expanded(
                child: Text(
                  '证书模块已刷入，重启设备后即可永久生效。',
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
                          title: '立即重启设备',
                          message: '确定立即重启设备以激活已刷入的系统证书模块吗？',
                          confirmLabel: '重启',
                        );
                        if (!ok || !mounted) return;
                        final res = await NativeBridge.rebootDevice();
                        if (res['ok'] != true && mounted) {
                          _toast('请手动重启设备以激活证书模块');
                        }
                      },
                child: const Text('立即重启'),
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
              const Expanded(
                child: Text(
                  '检测到证书模块目录已存在，但当前系统信任库未挂载生效。请重启设备或点击下方按钮重新热应用。',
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
        child: const Padding(
          padding: EdgeInsets.all(14),
          child: Row(
            children: [
              Icon(Icons.error_outline_rounded, color: err),
              SizedBox(width: 10),
              Expanded(
                child: Text(
                  '本机独立根 CA 已过期，HTTPS 解密不可用，请重新生成并安装证书。',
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
        ? '证书模块生效 (${_cert.moduleVersion.isEmpty ? _cert.moduleTargetVersion : _cert.moduleVersion})'
        : '系统级证书生效（SHA-256 已核验）';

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
                    const Text(
                      '本机独立证书已就绪',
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
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.verified_rounded, size: 13, color: green),
                          SizedBox(width: 3),
                          Text(
                            '独立抓包可用',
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
                  '手机独立模式恒用本机专属根 CA，与下方桌面端协同证书彼此独立共存、互不覆盖。',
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
                      const Text(
                        '手机本机独立根 CA',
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
              child: const Text(
                '本机独立根 CA 专用于手机单体模式解密 HTTPS（已与桌面端证书彻底解耦）。若使用证书模块安装，可与多台桌面端根 CA 无缝共存。',
                style: TextStyle(fontSize: 12, height: 1.45),
              ),
            ),
            const SizedBox(height: 12),
            _statusRow('证书模块（包含本机 CA）', _cert.currentCAInModule),
            const SizedBox(height: 6),
            _statusRow('系统级 CA（SHA-256 核验）', _cert.systemInstalled),
            const SizedBox(height: 6),
            _statusRow('用户级 CA（部分 App 不可信）', _cert.userInstalled),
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
              const Text(
                '已配对桌面端证书（多电脑共存）',
                style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 2),
              Text(
                '协同抓包时需信任对应电脑根 CA',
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
            'module' => '模块生效',
            'system' => '系统生效',
            'user' => '仅用户证',
            _ => '未安装',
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
                                  ? '热追加到模块(共存)'
                                  : '刷入模块'),
                            ),
                          if (_cert.hasRoot)
                            OutlinedButton(
                              onPressed: _busy
                                  ? null
                                  : () => _installDesktopCert(d, 'system'),
                              child: const Text('Root 系统直装'),
                            ),
                          OutlinedButton(
                            onPressed: _busy
                                ? null
                                : () => _installDesktopCert(d, 'user'),
                            child: const Text('用户证书'),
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
                    '发现 ${_cert.staleCerts.length} 张过期或无主失效证书',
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
                            title: '清理失效证书',
                            message:
                                '确定一键删除全部 ${_cert.staleCerts.length} 张过期或无主失效证书吗？',
                            confirmLabel: '确认清理',
                          );
                          if (!ok || !mounted) return;
                          await _deleteCerts(names);
                        },
                  style: FilledButton.styleFrom(
                    foregroundColor: const Color(0xFFDC2626),
                    padding: const EdgeInsets.symmetric(horizontal: 12),
                  ),
                  child: const Text('一键清理'),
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
                        '${c.subjectCN} (${c.fileName}) · 至 ${c.notAfter} · ${c.expired ? "已过期" : "无主/旧版遗留"}',
                        style: TextStyle(
                          fontSize: 11.5,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                    IconButton(
                      visualDensity: VisualDensity.compact,
                      tooltip: '删除此证书',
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
        ? '一键刷入证书模块并内置本机 CA（${_cert.moduleTargetVersion}）'
        : (_cert.moduleNeedsUpgrade
            ? '升级证书模块并追加本机 CA'
            : '免重启热追加本机 CA 到模块（不影响桌面端证书）');

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Expanded(
                  child: Text(
                    '方案一：证书模块（推荐 · 多证书共存）',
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
                    '永久生效',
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
              '基于与桌面端一致的 qing-cert-magisk 证书模块，支持同时共存手机独立 CA 与多台桌面端根 CA；刷入重启一次后，后续增删证书全部免重启热生效。',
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
                '提示：未检测到 su 权限时请先在 Magisk/KernelSU/模拟器中授予 Root。',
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
            const Text(
              '方案二：Root 系统证书直装（免重启临时注入）',
              style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              '直接向系统证书目录注入本机独立 CA（Android 14+ 自动采用 APEX tmpfs 叠加挂载，无需重启即可生效；适合模拟器快速抓包）。',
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
                      ? 'Root 一键注入本机系统证书'
                      : '尝试 Root 注入（当前未检测到 su）',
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
            const Text(
              '方案三：免 Root 用户级证书',
              style: TextStyle(fontSize: 14.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              '适用于浏览器与配置了信任用户 CA 的调试版 App。导出本机独立证书至 Download 并拉起系统证书安装器。',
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
                label: const Text('安装本机用户级证书 (.crt)'),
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
        title: const Text(
          '本机证书详情与模块内共存证书',
          style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
        ),
        subtitle: Text(
          _cert.caHashFile.isNotEmpty
              ? '${_cert.caHashFile} · 有效期至 ${_cert.caNotAfter.isEmpty ? "-" : _cert.caNotAfter}'
              : '查看指纹或管理模块内全部证书',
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
                            _toast('导出 P12 失败，请确认内核已就绪');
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
                              ? '已导出 qing-ca.p12 并拉起分享'
                              : '导出失败：${res['error'] ?? "未知错误"}');
                        } catch (e) {
                          if (mounted) _toast('导出 P12 异常：$e');
                        } finally {
                          if (mounted) setState(() => _busy = false);
                        }
                      },
                icon: const Icon(Icons.key_rounded, size: 17),
                label: const Text('导出 P12 证书'),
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
                          title: '重新生成本机根 CA',
                          message:
                              '重新生成后，旧根 CA 会立即失效，您需要在系统/证书模块中重新安装新证书才能继续解密 HTTPS。确定继续吗？',
                          confirmLabel: '重新生成',
                        );
                        if (!ok || !mounted) return;
                        setState(() => _busy = true);
                        final (genOk, err) =
                            await widget.ctrl.api.regenerateRootCA();
                        if (!mounted) return;
                        setState(() => _busy = false);
                        _toast(genOk
                            ? '已重新生成本机根 CA，请重新安装证书'
                            : '重新生成失败：$err');
                        if (genOk) await _refresh();
                      },
                icon: const Icon(Icons.autorenew_rounded, size: 17),
                label: const Text('重新生成根 CA'),
              ),
            ],
          ),
          const SizedBox(height: 10),
          if (_cert.sha256.isNotEmpty)
            InkWell(
              onTap: () {
                Clipboard.setData(ClipboardData(text: _cert.sha256));
                _toast('已复制本机独立 CA SHA-256 指纹');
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
                      '本机系统证书文件名：${_cert.caHashFile}',
                      style: const TextStyle(
                          fontSize: 12, fontFamily: 'monospace'),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      'SHA-256（点击复制）：${_cert.sha256}',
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
                  '模块内共存证书（${_cert.moduleCerts.length}）',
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
                  child: const Text('清理无主证书'),
                ),
              ],
            ),
            ..._cert.moduleCerts.map(
              (c) {
                final tag = c.isCurrentCA
                    ? '本机独立证书'
                    : (c.isKnownDesktopCA
                        ? c.ownerLabel
                        : (c.expired
                            ? '已过期'
                            : (c.stale ? '无主旧证' : '第三方证书')));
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
                    '有效期至 ${c.notAfter} · $tag',
                    style: TextStyle(fontSize: 11, color: tagColor),
                  ),
                  trailing: IconButton(
                    tooltip: (c.isCurrentCA || c.isKnownDesktopCA) && !c.expired
                        ? '强制删除在用证书'
                        : '删除此证书',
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
          ok ? '已就绪' : '未启用',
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
