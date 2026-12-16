import 'package:flutter/material.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/glass_nav_bar.dart';

class AppFilterPage extends StatefulWidget {
  final CaptureController ctrl;

  const AppFilterPage({super.key, required this.ctrl});

  @override
  State<AppFilterPage> createState() => _AppFilterPageState();
}

class _AppFilterPageState extends State<AppFilterPage> {
  late String _mode;
  late Set<String> _selected;
  bool _includeSystem = false;
  bool _loading = true;
  String _query = '';
  List<InstalledApp> _apps = const [];

  @override
  void initState() {
    super.initState();
    _mode = widget.ctrl.prefs.filterMode;
    _selected = widget.ctrl.prefs.filterPackages.toSet();
    _loadApps();
  }

  Future<void> _loadApps() async {
    setState(() => _loading = true);
    try {
      final list = await NativeBridge.listInstalledApps(
        includeSystem: _includeSystem,
      );
      if (mounted) setState(() => _apps = list);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _save() async {
    if (_mode == 'whitelist' && _selected.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('「仅抓选中」模式下请至少选择 1 个应用，或切换为「全部应用」'),
        ),
      );
      return;
    }
    final wasRunning = widget.ctrl.status.capturing;
    try {
      await widget.ctrl.updatePrefs({
        'filterMode': _mode,
        'filterPackages': _selected.toList()..sort(),
      });
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('保存分应用策略失败：$e')),
      );
      return;
    }
    var reapplyOk = true;
    String? reapplyErr;
    if (wasRunning) {
      try {
        final res = await NativeBridge.startCapture();
        reapplyOk = res['ok'] == true && res['started'] == true;
        if (!reapplyOk) {
          reapplyErr = (res['error'] as String?) ?? '未完成 VPN 授权或重启未生效';
        }
      } catch (e) {
        reapplyOk = false;
        reapplyErr = '$e';
      }
    }
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          !wasRunning
              ? '已保存分应用过滤策略'
              : (reapplyOk
                  ? '已保存分应用策略并重新应用到 VPN'
                  : '分应用策略已保存，但重启 VPN 失败：$reapplyErr'),
        ),
      ),
    );
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    final q = _query.trim().toLowerCase();
    final visible = _apps.where((a) {
      if (q.isEmpty) return true;
      return a.label.toLowerCase().contains(q) ||
          a.pkg.toLowerCase().contains(q);
    }).toList(growable: false);

    return Scaffold(
      appBar: AppBar(
        title: const Text('分应用抓包过滤'),
        actions: [
          TextButton(
            onPressed: _save,
            child: Text(
              '保存',
              style: TextStyle(fontWeight: FontWeight.w700, color: accent),
            ),
          ),
        ],
      ),
      body: Column(
        children: [
          // 纯文字等宽滑动 Tab：无勾选图标、切换零跳动
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 8),
            child: QingSegmentedTabs<String>(
              items: const [
                ('all', '全部应用'),
                ('whitelist', '仅抓选中'),
                ('blacklist', '跳过选中'),
              ],
              selected: _mode,
              onChanged: (next) => setState(() => _mode = next),
            ),
          ),
          if (_mode != 'all') ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 2, 14, 6),
              child: Row(
                children: [
                  Expanded(
                    child: TextField(
                      onChanged: (v) => setState(() => _query = v),
                      decoration: const InputDecoration(
                        hintText: '搜索应用名称或包名…',
                        prefixIcon: Icon(Icons.search_rounded, size: 19),
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  FilterChip(
                    label: const Text('系统应用', style: TextStyle(fontSize: 12)),
                    selected: _includeSystem,
                    showCheckmark: false,
                    selectedColor: accent,
                    labelStyle: TextStyle(
                      color: _includeSystem ? inkOnAccent(accent) : null,
                    ),
                    onSelected: (v) {
                      setState(() => _includeSystem = v);
                      _loadApps();
                    },
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 2),
              child: Row(
                children: [
                  Text(
                    '已选 ${_selected.length} 个应用',
                    style: TextStyle(
                      fontSize: 12,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const Spacer(),
                  if (_selected.isNotEmpty)
                    TextButton(
                      onPressed: () => setState(() => _selected.clear()),
                      child: const Text('清空选择'),
                    ),
                ],
              ),
            ),
            const Divider(),
            Expanded(
              child: _loading
                  ? const Center(child: CircularProgressIndicator())
                  : ListenableBuilder(
                      listenable: widget.ctrl.iconsVersion,
                      builder: (context, _) {
                        return ListView.builder(
                          itemCount: visible.length,
                          itemBuilder: (context, i) {
                            final app = visible[i];
                            final checked = _selected.contains(app.pkg);
                            final icon = widget.ctrl.iconForPackage(app.pkg);
                            return RepaintBoundary(
                              child: CheckboxListTile(
                                value: checked,
                                secondary: Container(
                                  width: 34,
                                  height: 34,
                                  decoration: BoxDecoration(
                                    borderRadius: BorderRadius.circular(8),
                                    color: Theme.of(context)
                                        .colorScheme
                                        .surfaceContainerHighest,
                                  ),
                                  clipBehavior: Clip.antiAlias,
                                  child: icon != null
                                      ? Image.memory(
                                          icon,
                                          fit: BoxFit.cover,
                                          gaplessPlayback: true,
                                          cacheWidth: 96,
                                          cacheHeight: 96,
                                        )
                                      : const Icon(Icons.android_rounded,
                                          size: 20),
                                ),
                                title: Text(
                                  app.label,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(fontSize: 14),
                                ),
                                subtitle: Text(
                                  app.pkg,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(fontSize: 11.5),
                                ),
                                onChanged: (v) {
                                  setState(() {
                                    if (v == true) {
                                      _selected.add(app.pkg);
                                    } else {
                                      _selected.remove(app.pkg);
                                    }
                                  });
                                },
                              ),
                            );
                          },
                        );
                      },
                    ),
            ),
          ] else
            Expanded(
              child: Center(
                child: Padding(
                  padding: const EdgeInsets.all(28),
                  child: Text(
                    '当前策略为「全部应用」（自动排除 Qing 自身，避免回环）。\n如需只抓单个测试 App 或排除聊天/系统应用，请切换为「仅抓选中」或「跳过选中」。',
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      fontSize: 13,
                      height: 1.55,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
