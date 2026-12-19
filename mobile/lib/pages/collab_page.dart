import 'package:flutter/material.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/glass_nav_bar.dart';
import 'qr_scan_page.dart';

class CollabPage extends StatefulWidget {
  final CaptureController ctrl;

  const CollabPage({super.key, required this.ctrl});

  @override
  State<CollabPage> createState() => _CollabPageState();
}

class _CollabPageState extends State<CollabPage> {
  late final TextEditingController _addrCtrl;
  late final TextEditingController _nameCtrl;
  final FocusNode _addrFocus = FocusNode();
  bool _discovering = false;
  bool _testing = false;
  bool _syncing = false;
  String? _testMessage;
  bool _testOk = false;
  List<DiscoveredDesktop> _discovered = const [];

  @override
  void initState() {
    super.initState();
    _addrCtrl = TextEditingController(text: widget.ctrl.prefs.collabAddr);
    _nameCtrl = TextEditingController();
    _discover();
  }

  @override
  void dispose() {
    _addrFocus.dispose();
    _addrCtrl.dispose();
    _nameCtrl.dispose();
    super.dispose();
  }

  Future<void> _discover() async {
    setState(() => _discovering = true);
    try {
      final list = await NativeBridge.discoverDesktops(timeoutMs: 1400);
      if (mounted) setState(() => _discovered = list);
    } catch (_) {
      // 局域网广播异常时保持当前列表，不抛出未捕获异步错误
    } finally {
      if (mounted) setState(() => _discovering = false);
    }
  }

  bool _hasExplicitPort(String addr) {
    final s = _normalizeAddr(addr);
    if (s.isEmpty) return false;
    if (s.startsWith('[')) {
      final closeIdx = s.indexOf(']');
      if (closeIdx < 0 || closeIdx + 1 >= s.length || s[closeIdx + 1] != ':') {
        return false;
      }
      final p = int.tryParse(s.substring(closeIdx + 2)) ?? 0;
      return p > 0 && p <= 65535;
    }
    final colon = s.lastIndexOf(':');
    if (colon <= 0) return false;
    final p = int.tryParse(s.substring(colon + 1)) ?? 0;
    return p > 0 && p <= 65535;
  }

  Future<void> _pairAndPing(
    String rawAddr, {
    String fallbackName = '',
    bool fromDiscovery = false,
  }) async {
    _addrFocus.unfocus();
    final trimmed = rawAddr.trim();
    if (trimmed.isEmpty) {
      _toast('请输入有效的 IP:端口 或扫描二维码');
      return;
    }
    final customAlias = _nameCtrl.text.trim();

    setState(() {
      _testing = true;
      _testMessage = null;
    });

    try {
      var targetToPing = trimmed;
      var res = await NativeBridge.pingDesktop(targetToPing);
      if (!mounted) return;
      var ok = res['ok'] == true;

      // 仅当来源是扫码/发现（含 ?ui=）且直连失败时尝试局域网自动寻回；
      // 用户手输自定义 IP:端口 时直接按通用外部代理保存，不强行切到其他电脑。
      if (!ok && (fromDiscovery || trimmed.contains('?ui=') || trimmed.contains('&ui='))) {
        final discovered = await NativeBridge.discoverDesktops(timeoutMs: 1200);
        if (!mounted) return;
        if (discovered.isNotEmpty) {
          setState(() => _discovered = discovered);
          if (discovered.length == 1) {
            final d = discovered.first;
            final altUrl = 'http://${d.address}/?ui=${d.uiPort}';
            final altRes = await NativeBridge.pingDesktop(altUrl);
            if (!mounted) return;
            if (altRes['ok'] == true) {
              targetToPing = altUrl;
              res = altRes;
              ok = true;
            }
          }
        }
      }

      final info = (res['info'] as Map?) ?? const {};

      if (!ok) {
        final normProxy = _normalizeAddr(trimmed);
        if (!_hasExplicitPort(normProxy)) {
          setState(() {
            _testOk = false;
            _testMessage = '请输入完整代理地址（包含端口，例如 192.168.1.100:8888）';
          });
          return;
        }
        final saved = await widget.ctrl.upsertDesktop(
          proxyAddr: normProxy,
          controlAddr: '',
          token: '',
          defaultName: fallbackName.trim().isNotEmpty ? fallbackName.trim() : normProxy,
          customName: customAlias.isNotEmpty ? customAlias : null,
          kind: 'generic',
          setActive: true,
          switchMode: true,
        );
        if (!mounted) return;
        _addrCtrl.text = normProxy;
        final displayName = saved?.displayName ?? normProxy;
        setState(() {
          _testOk = true;
          _testMessage =
              '已保存为通用外部代理：$displayName（$normProxy）· 可配合其他支持 HTTP 代理的桌面抓包工具使用，点击「开始抓包」即可转发流量';
        });
        _toast('已保存并切换至外部代理「$displayName」');
        return;
      }

      final proxyAddr =
          ((info['proxyAddr'] as String?) ?? '').trim().isNotEmpty
              ? (info['proxyAddr'] as String).trim()
              : _normalizeAddr(targetToPing);
      final uiPort = (info['uiPort'] as num?)?.toInt() ?? 9001;
      final controlAddr =
          ((info['controlAddr'] as String?) ?? '').trim().isNotEmpty
              ? (info['controlAddr'] as String).trim()
              : replaceAddressPort(proxyAddr, uiPort);
      final capturing = info['capturing'] == true;
      final defaultName = (info['name'] as String?)?.trim().isNotEmpty == true
          ? (info['name'] as String).trim()
          : (fallbackName.trim().isNotEmpty ? fallbackName.trim() : proxyAddr);
      final caSha256 = (info['caSha256'] as String?) ?? '';
      final caHashFile = (info['caHashFile'] as String?) ?? '';

      _addrCtrl.text = proxyAddr;

      final saved = await widget.ctrl.upsertDesktop(
        proxyAddr: proxyAddr,
        controlAddr: controlAddr,
        token: '',
        defaultName: defaultName,
        customName: customAlias.isNotEmpty ? customAlias : null,
        caSha256: caSha256,
        caHashFile: caHashFile,
        kind: 'qing',
        setActive: true,
        switchMode: true,
      );

      var certNote = '';
      final certRes = await NativeBridge.installDesktopCert(
        desktopId: saved?.id ?? '',
        controlAddr: controlAddr,
        desktopName: saved?.displayName ?? defaultName,
        method: 'auto_module',
      );
      if (certRes['autoInstalled'] == true) {
        certNote = certRes['alreadyInstalled'] == true
            ? ' · 该电脑根 CA 已在模块中生效'
            : ' · 已自动热追加该电脑根 CA 至证书模块（免重启，与本机 CA 共存）';
      } else if (certRes['needsManualInstall'] == true) {
        certNote = ' · 请前往「证书」页安装该桌面端根 CA 以解密 HTTPS';
      }

      await _syncAppsNow(controlAddr, silent: true);
      if (!mounted) return;

      final displayName = saved?.displayName ?? defaultName;
      final capHint = capturing
          ? '桌面端抓包监听运行中'
          : '桌面端当前未开抓包（点击「开始抓包」将自动尝试开启）';
      setState(() {
        _testOk = true;
        _testMessage = '已连接 Qing 桌面端：$displayName · $capHint$certNote';
      });
      _toast('已保存并切换至「$displayName」');
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _testOk = false;
        _testMessage = '保存失败：$e';
      });
    } finally {
      if (mounted) setState(() => _testing = false);
    }
  }

  Future<void> _switchDesktop(DesktopProfile desk) async {
    setState(() => _testing = true);
    try {
      final err = await widget.ctrl.selectDesktop(desk.id, switchMode: true);
      if (!mounted) return;
      if (err != null) {
        _toast(err);
      } else {
        _addrCtrl.text = desk.proxyAddr;
        _toast('已切换协同目标至「${desk.displayName}」');
        await _syncAppsNow(desk.effectiveControlAddr, silent: true);
      }
    } finally {
      if (mounted) setState(() => _testing = false);
    }
  }

  Future<void> _renameDesktopDialog(DesktopProfile desk) async {
    final ctrl = TextEditingController(text: desk.customName);
    final result = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('自定义桌面端名称'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '桌面端默认名称：${desk.defaultName.isNotEmpty ? desk.defaultName : desk.proxyAddr}',
              style: TextStyle(
                fontSize: 12.5,
                color: Theme.of(ctx).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: ctrl,
              autofocus: true,
              decoration: const InputDecoration(
                labelText: '自定义名称（留空则恢复默认名）',
                hintText: '例如：公司台式机 / 家里笔记本',
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          if (desk.customName.isNotEmpty)
            TextButton(
              onPressed: () => Navigator.pop(ctx, ''),
              child: const Text('恢复默认'),
            ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, ctrl.text.trim()),
            child: const Text('保存'),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (result == null || !mounted) return;
    final ok = await widget.ctrl.renameDesktop(desk.id, result);
    if (!mounted) return;
    _toast(ok
        ? (result.isEmpty ? '已恢复默认名称' : '已重命名为「$result」')
        : '修改名称失败');
  }

  Future<void> _deleteDesktopConfirm(DesktopProfile desk) async {
    final ok = await showDangerConfirmDialog(
      context,
      title: '移除已配对桌面端',
      message: '确定移除「${desk.displayName}」(${desk.proxyAddr}) 吗？',
      confirmLabel: '移除',
    );
    if (!ok || !mounted) return;
    try {
      final deleted = await widget.ctrl.deleteDesktop(desk.id);
      if (!mounted) return;
      _addrCtrl.text = widget.ctrl.prefs.collabAddr;
      _toast(
        deleted ? '已移除「${desk.displayName}」' : '移除「${desk.displayName}」失败，请重试',
      );
    } catch (e) {
      if (!mounted) return;
      _toast('移除失败：$e');
    }
  }

  Future<void> _syncAppsNow(
    String addr, {
    bool silent = false,
    bool force = false,
  }) async {
    if (addr.trim().isEmpty) return;
    setState(() => _syncing = true);
    try {
      final res = await NativeBridge.syncAppInfo(addr: addr, force: force);
      if (!mounted) return;
      if (!silent) {
        if (res['ok'] == true) {
          final already = res['alreadySynced'] == true;
          final pushed = res['pushed'] ?? res['count'] ?? 0;
          final icons = res['icons'] ?? 0;
          _toast(
            already
                ? '桌面端应用与图标已是最新（共 ${res['count'] ?? 0} 项）'
                : '已同步应用信息至桌面端（推送 $pushed 应用 / $icons 图标）',
          );
        } else {
          _toast('推送失败：${res['error'] ?? ""}');
        }
      }
    } finally {
      if (mounted) setState(() => _syncing = false);
    }
  }

  Future<void> _scanQr() async {
    _addrFocus.unfocus();
    final scanned = await Navigator.of(context).push<String>(
      qingPageRoute(const QrScanPage()),
    );
    if (scanned == null || scanned.trim().isEmpty) return;
    await _pairAndPing(scanned);
  }

  String _normalizeAddr(String raw) {
    var s = raw.trim();
    s = s.replaceFirst(RegExp(r'^https?://', caseSensitive: false), '');
    final slash = s.indexOf('/');
    if (slash >= 0) s = s.substring(0, slash);
    final q = s.indexOf('?');
    if (q >= 0) s = s.substring(0, q);
    return s.trim();
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final prefs = widget.ctrl.prefs;
        final desktops = prefs.desktops;
        final activeId = prefs.activeDesktopId;
        final paired = prefs.collabAddr.isNotEmpty;

        return Scaffold(
          appBar: AppBar(
            title: const Text('协同桌面端 qing'),
            actions: [
              IconButton(
                tooltip: '刷新局域网发现',
                onPressed: _discovering ? null : _discover,
                icon: _discovering
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.refresh_rounded),
              ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 108),
            children: [
              // 1. 已保存的多桌面端下拉选择器（紧凑单卡片，避免多设备拥挤）
              if (desktops.isNotEmpty) ...[
                _buildPairedDesktopDropdownCard(
                  theme: theme,
                  accent: accent,
                  desktops: desktops,
                  activeId: activeId,
                  isCollabMode: prefs.mode == 'collaborative',
                ),
                const SizedBox(height: 12),
              ],

              // 2. 添加 / 配对新桌面端
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        '添加协同 / 外部代理',
                        style: TextStyle(
                            fontSize: 15.5, fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        '无需配对令牌。直接输入 IP:端口（或扫码/局域网发现），自动识别 Qing 桌面端；若为其他支持 HTTP 代理的桌面抓包工具，将自动保存为通用 HTTP 代理。',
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
                            padding: const EdgeInsets.symmetric(vertical: 12),
                          ),
                          onPressed: _testing ? null : _scanQr,
                          icon: const Icon(Icons.qr_code_scanner_rounded),
                          label: const Text(
                            '扫描桌面端二维码添加/连接',
                            style: TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
                      const SizedBox(height: 14),
                      Row(
                        children: [
                          Expanded(
                            child: TextField(
                              controller: _addrCtrl,
                              focusNode: _addrFocus,
                              decoration: const InputDecoration(
                                labelText: '代理地址 (IP:端口)',
                                hintText:
                                    '例如 192.168.1.100:8888 或 192.168.1.10:9000',
                                isDense: true,
                                border: OutlineInputBorder(),
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          FilledButton.tonal(
                            onPressed: _testing
                                ? null
                                : () => _pairAndPing(_addrCtrl.text),
                            child: _testing
                                ? const SizedBox(
                                    width: 16,
                                    height: 16,
                                    child: CircularProgressIndicator(
                                        strokeWidth: 2),
                                  )
                                : const Text('连接并保存'),
                          ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      TextField(
                        controller: _nameCtrl,
                        decoration: const InputDecoration(
                          labelText: '备注名称 (可选)',
                          hintText: '例如：开发机 / 测试机（留空自动识别或使用 IP:端口）',
                          isDense: true,
                          border: OutlineInputBorder(),
                        ),
                      ),
                      if (_testMessage != null) ...[
                        const SizedBox(height: 10),
                        Container(
                          width: double.infinity,
                          padding: const EdgeInsets.all(10),
                          decoration: BoxDecoration(
                            color: (_testOk
                                    ? const Color(0xFF16A34A)
                                    : const Color(0xFFDC2626))
                                .withValues(alpha: 0.12),
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Text(
                            _testMessage!,
                            style: TextStyle(
                              fontSize: 12.5,
                              height: 1.4,
                              color: _testOk
                                  ? const Color(0xFF16A34A)
                                  : const Color(0xFFDC2626),
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 14),

              // 3. 局域网自动发现
              Row(
                children: [
                  const Text(
                    '局域网 / 宿主机自动发现',
                    style:
                        TextStyle(fontSize: 14, fontWeight: FontWeight.w700),
                  ),
                  const Spacer(),
                  TextButton(
                    onPressed: _discovering ? null : _discover,
                    child: Text(_discovering ? '搜索中…' : '重新扫描'),
                  ),
                ],
              ),
              if (_discovered.isEmpty)
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Text(
                      _discovering
                          ? '正在局域网广播发现桌面端 qing…'
                          : '暂未自动发现桌面端。请确认电脑端 qing 已启动，或直接扫码/手动输入电脑 IP。',
                      style: TextStyle(
                        fontSize: 12.5,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                )
              else
                ..._discovered.map(
                  (d) => Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: Card(
                      child: ListTile(
                        leading: Icon(Icons.computer_rounded, color: accent),
                        title: Text(d.name),
                        subtitle: Text(
                          '${d.address} · ${d.capturing ? "抓包运行中" : "已就绪(停抓中)"}',
                        ),
                        trailing: FilledButton.tonal(
                          onPressed: _testing
                              ? null
                              : () => _pairAndPing(
                                    'http://${d.address}/?ui=${d.uiPort}',
                                    fallbackName: d.name,
                                    fromDiscovery: true,
                                  ),
                          child: const Text('连接'),
                        ),
                      ),
                    ),
                  ),
                ),

              if (paired) ...[
                const SizedBox(height: 14),
                const Text(
                  '当前协同操作',
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 8),
                Card(
                  child: Column(
                    children: [
                      if (prefs.activeDesktop?.isQingDesktop ?? true) ...[
                        ListTile(
                          leading: const Icon(Icons.sync_rounded),
                          title: Text(
                            '重新同步应用与图标至「${prefs.activeDesktopDisplayName}」',
                          ),
                          subtitle: const Text(
                              '已开启自动按需增量同步与本地缓存；点击可强制全量刷新'),
                          trailing: _syncing
                              ? const SizedBox(
                                  width: 18,
                                  height: 18,
                                  child:
                                      CircularProgressIndicator(strokeWidth: 2),
                                )
                              : const Icon(Icons.chevron_right_rounded),
                          onTap: _syncing
                              ? null
                              : () => _syncAppsNow(
                                    prefs.effectiveCollabControlAddr,
                                    force: true,
                                  ),
                        ),
                        const Divider(),
                      ],
                      ListTile(
                        leading: const Icon(Icons.swap_horiz_rounded),
                        title: Text(
                          prefs.mode == 'collaborative'
                              ? '当前已设为「协同模式」（点击切回单体）'
                              : '切换为「协同模式」',
                        ),
                        subtitle: const Text(
                          '协同模式下拦截与网络控制只走桌面端设置，切回单体自动使用手机本机规则',
                        ),
                        onTap: () async {
                          final next = prefs.mode == 'collaborative'
                              ? 'standalone'
                              : 'collaborative';
                          await widget.ctrl.updatePrefs({'mode': next});
                          if (!mounted) return;
                          _toast(next == 'collaborative'
                              ? '已切换至协同模式'
                              : '已切回单体抓包模式');
                        },
                      ),
                    ],
                  ),
                ),
              ],
            ],
          ),
        );
      },
    );
  }

  Widget _buildPairedDesktopDropdownCard({
    required ThemeData theme,
    required Color accent,
    required List<DesktopProfile> desktops,
    required String activeId,
    required bool isCollabMode,
  }) {
    final selected = desktops.firstWhere(
      (d) => d.id == activeId,
      orElse: () => desktops.first,
    );
    final metaParts = <String>[
      if (selected.customName.isNotEmpty &&
          selected.defaultName.isNotEmpty &&
          selected.customName != selected.defaultName)
        '原名: ${selected.defaultName}',
      selected.proxyAddr,
    ];

    return Card(
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: isCollabMode
            ? BorderSide(color: accent.withValues(alpha: 0.7), width: 1.3)
            : BorderSide.none,
      ),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 10, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                Icon(
                  isCollabMode
                      ? Icons.check_circle_rounded
                      : Icons.desktop_windows_rounded,
                  size: 18,
                  color: isCollabMode
                      ? accent
                      : theme.colorScheme.onSurfaceVariant,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(
                        '已保存目标（${desktops.length}）',
                        style: const TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 7, vertical: 2),
                        decoration: BoxDecoration(
                          color: (selected.isQingDesktop
                                  ? accent
                                  : const Color(0xFF0284C7))
                              .withValues(alpha: 0.14),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: Text(
                          selected.isQingDesktop ? 'Qing 桌面端' : '外部代理',
                          style: TextStyle(
                            fontSize: 10.5,
                            fontWeight: FontWeight.w700,
                            color: selected.isQingDesktop
                                ? readableAccentText(accent, theme.brightness)
                                : const Color(0xFF0284C7),
                          ),
                        ),
                      ),
                      if (isCollabMode)
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 2),
                          decoration: BoxDecoration(
                            color: accent.withValues(alpha: 0.16),
                            borderRadius: BorderRadius.circular(12),
                          ),
                          child: Text(
                            '当前启用',
                            style: TextStyle(
                              fontSize: 10.5,
                              fontWeight: FontWeight.w700,
                              color:
                                  readableAccentText(accent, theme.brightness),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '自定义名称',
                  visualDensity: VisualDensity.compact,
                  constraints:
                      const BoxConstraints(minWidth: 34, minHeight: 34),
                  padding: EdgeInsets.zero,
                  icon: const Icon(Icons.edit_outlined, size: 19),
                  onPressed:
                      _testing ? null : () => _renameDesktopDialog(selected),
                ),
                IconButton(
                  tooltip: '移除桌面端',
                  visualDensity: VisualDensity.compact,
                  constraints:
                      const BoxConstraints(minWidth: 34, minHeight: 34),
                  padding: EdgeInsets.zero,
                  icon: const Icon(Icons.delete_outline_rounded, size: 19),
                  onPressed:
                      _testing ? null : () => _deleteDesktopConfirm(selected),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Padding(
              padding: const EdgeInsets.only(right: 4),
              child: DropdownButtonFormField<String>(
                key: ValueKey('desk_${selected.id}_${desktops.length}'),
                initialValue: selected.id,
                isExpanded: true,
                decoration: const InputDecoration(
                  isDense: true,
                  contentPadding:
                      EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                  border: OutlineInputBorder(),
                ),
                items: desktops.map((d) {
                  return DropdownMenuItem<String>(
                    value: d.id,
                    child: Text(
                      '${d.displayName}  (${d.proxyAddr})',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 13.5,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  );
                }).toList(),
                onChanged: _testing
                    ? null
                    : (nextId) {
                        if (nextId == null) return;
                        final target = desktops.firstWhere(
                          (d) => d.id == nextId,
                          orElse: () => selected,
                        );
                        if (target.id == selected.id && isCollabMode) return;
                        _switchDesktop(target);
                      },
              ),
            ),
            const SizedBox(height: 6),
            Text(
              metaParts.join(' · '),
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
    );
  }
}
