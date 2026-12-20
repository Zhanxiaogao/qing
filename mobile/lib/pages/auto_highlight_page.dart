import 'dart:async';
import 'package:flutter/material.dart';
import '../core/kernel_api_ext.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';

/// 自动高亮规则管理页（对齐桌面端 `/api/autohighlight`）：
/// - 6 色 + 划线按优先级（红 > 黄 > 绿 > 蓝 > 青 > 划线）命中即停
/// - 类间「与」，类内「或」：方法 / 状态码 / 类型 / 拦截器
class AutoHighlightPage extends StatefulWidget {
  final CaptureController ctrl;

  const AutoHighlightPage({super.key, required this.ctrl});

  @override
  State<AutoHighlightPage> createState() => _AutoHighlightPageState();
}

class _AutoHighlightPageState extends State<AutoHighlightPage> {
  static const _methods = [
    'GET',
    'POST',
    'PUT',
    'DELETE',
    'PATCH',
    'OPTIONS',
    'HEAD',
  ];
  static const _statuses = ['1xx', '2xx', '3xx', '4xx', '5xx', '200', '302', '401', '403', '404', '500'];
  static const _types = [
    'JSON',
    'XML',
    'HTML',
    'CSS',
    'JavaScript',
    '表单', // i18n-ignore: protocol key
    '图片', // i18n-ignore: protocol key
    '视频', // i18n-ignore: protocol key
    '音频', // i18n-ignore: protocol key
    '字体', // i18n-ignore: protocol key
    '纯文本', // i18n-ignore: protocol key
    '二进制', // i18n-ignore: protocol key
    'Protobuf',
  ];
  static const _interceptors = ['镜像', '网关', '重写', '断点', '脚本']; // i18n-ignore: protocol key

  AutoHighlightConfigData _cfg = AutoHighlightConfigData();
  bool _loading = true;
  bool _loaded = false;
  bool _saving = false;
  String? _loadError;
  String _activeColor = 'red';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    final data = await widget.ctrl.api.fetchAutoHighlightOrNull();
    if (!mounted) return;
    if (data == null) {
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = AppLocalizations.of(context)!.highlightLoadErrLock;
      });
      return;
    }
    setState(() {
      _cfg = data;
      _loaded = true;
      _loading = false;
    });
  }

  Future<bool> _save() async {
    if (!_loaded || _saving) return false;
    setState(() => _saving = true);
    final err = await widget.ctrl.api.saveAutoHighlight(_cfg);
    if (!mounted) return err == null;
    setState(() => _saving = false);
    if (err != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('${AppLocalizations.of(context)!.commonSaveFailedPlain}: $err')),
      );
      return false;
    }
    unawaited(widget.ctrl.syncFlowsSnapshot());
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(AppLocalizations.of(context)!.highlightSavedApplied),
        duration: Duration(seconds: 1),
      ),
    );
    return true;
  }

  AutoHighlightRule _ruleOfReadOnly(String color) =>
      _cfg.colors[color] ?? AutoHighlightRule();

  void _toggleVal(String color, List<String> Function(AutoHighlightRule) pick, String val) {
    setState(() {
      final rule = _cfg.colors.putIfAbsent(color, () => AutoHighlightRule());
      final target = pick(rule);
      if (target.contains(val)) {
        target.remove(val);
      } else {
        target.add(val);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final activeRule = _ruleOfReadOnly(_activeColor);

    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context)!.highlightTitle),
        actions: [
          if (_loaded)
            Switch(
              value: _cfg.enabled,
              onChanged: _saving
                  ? null
                  : (v) async {
                      final prev = _cfg.enabled;
                      setState(() => _cfg.enabled = v);
                      final ok = await _save();
                      if (!ok && mounted) {
                        setState(() => _cfg.enabled = prev);
                      }
                    },
            ),
          if (_loaded)
            IconButton(
              tooltip: AppLocalizations.of(context)!.highlightSaveApplyTip,
              onPressed: _saving ? null : _save,
              icon: _saving
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.check_rounded),
            ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? QingEmptyState(
                  icon: Icons.error_outline_rounded,
                  title: AppLocalizations.of(context)!.highlightLoadFailTitle,
                  subtitle: _loadError ?? AppLocalizations.of(context)!.highlightLoadFailSub,
                  actions: [
                    FilledButton.tonalIcon(
                      onPressed: _load,
                      icon: const Icon(Icons.refresh_rounded, size: 18),
                      label: Text(AppLocalizations.of(context)!.commonRetry),
                    ),
                  ],
                )
              : ListView(
                  padding: const EdgeInsets.fromLTRB(12, 10, 12, 28),
                  children: [
                    Card(
                      child: Padding(
                        padding: const EdgeInsets.all(12),
                        child: Text(
                          AppLocalizations.of(context)!.highlightDesc,
                          style: TextStyle(
                            fontSize: 12.2,
                            height: 1.45,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 10),
                    SizedBox(
                      height: 42,
                      child: ListView(
                        scrollDirection: Axis.horizontal,
                        children: kFlowHighlightOptions.map((opt) {
                          final sel = _activeColor == opt.value;
                          final r = _cfg.colors[opt.value];
                          final hasRule = r != null && !r.isEmpty;
                          final dotCol = opt.colorFor(theme.brightness);
                          return Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ChoiceChip(
                              avatar: Container(
                                width: 10,
                                height: 10,
                                decoration: BoxDecoration(
                                  color: dotCol,
                                  shape: BoxShape.circle,
                                ),
                              ),
                              label: Text(
                                '${flowHighlightLabel(opt.value, AppLocalizations.of(context))}${hasRule ? " ●" : ""}',
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w600,
                                  color: sel ? inkOnAccent(accent) : null,
                                ),
                              ),
                              selected: sel,
                              selectedColor: accent,
                              showCheckmark: false,
                              chipAnimationStyle: kQingChipNoJumpAnimation,
                              visualDensity: VisualDensity.compact,
                              onSelected: (_) =>
                                  setState(() => _activeColor = opt.value),
                            ),
                          );
                        }).toList(),
                      ),
                    ),
                    const SizedBox(height: 10),
                    _buildCategoryCard(
                      title: AppLocalizations.of(context)!.highlightSecMethod,
                      options: _methods,
                      selected: activeRule.method,
                      pick: (r) => r.method,
                      accent: accent,
                    ),
                    const SizedBox(height: 10),
                    _buildCategoryCard(
                      title: AppLocalizations.of(context)!.highlightSecStatus,
                      options: _statuses,
                      selected: activeRule.status,
                      pick: (r) => r.status,
                      accent: accent,
                    ),
                    const SizedBox(height: 10),
                    _buildCategoryCard(
                      title: AppLocalizations.of(context)!.highlightSecContentType,
                      options: _types,
                      selected: activeRule.type,
                      pick: (r) => r.type,
                      accent: accent,
                      labelOf: (v) => switch (v) {
                        '表单' => AppLocalizations.of(context)!.highlightTypeForm, // i18n-ignore: protocol key
                        '图片' => AppLocalizations.of(context)!.highlightTypeImage, // i18n-ignore: protocol key
                        '视频' => AppLocalizations.of(context)!.highlightTypeVideo, // i18n-ignore: protocol key
                        '音频' => AppLocalizations.of(context)!.highlightTypeAudio, // i18n-ignore: protocol key
                        '字体' => AppLocalizations.of(context)!.highlightTypeFont, // i18n-ignore: protocol key
                        '纯文本' => AppLocalizations.of(context)!.highlightTypeText, // i18n-ignore: protocol key
                        '二进制' => AppLocalizations.of(context)!.highlightTypeBinary, // i18n-ignore: protocol key
                        _ => v,
                      },
                    ),
                    const SizedBox(height: 10),
                    _buildCategoryCard(
                      title: AppLocalizations.of(context)!.highlightSecInterceptor,
                      options: _interceptors,
                      selected: activeRule.interceptor,
                      pick: (r) => r.interceptor,
                      accent: accent,
                      labelOf: (v) => switch (v) {
                        '镜像' => AppLocalizations.of(context)!.flowDetailHitMirror, // i18n-ignore: protocol key
                        '网关' => AppLocalizations.of(context)!.flowDetailHitGate, // i18n-ignore: protocol key
                        '重写' => AppLocalizations.of(context)!.flowDetailHitRewrite, // i18n-ignore: protocol key
                        '断点' => AppLocalizations.of(context)!.flowDetailHitBreakpoint, // i18n-ignore: protocol key
                        '脚本' => AppLocalizations.of(context)!.flowDetailHitScript, // i18n-ignore: protocol key
                        _ => v,
                      },
                    ),
                    const SizedBox(height: 14),
                    Row(
                      children: [
                        Expanded(
                          child: OutlinedButton.icon(
                            style: OutlinedButton.styleFrom(
                              padding: const EdgeInsets.symmetric(horizontal: 10),
                            ),
                            onPressed: activeRule.isEmpty
                                ? null
                                : () {
                                    setState(() {
                                      _cfg.colors.remove(_activeColor);
                                    });
                                  },
                            icon: const Icon(Icons.cleaning_services_outlined, size: 17),
                            label: Text(
                              AppLocalizations.of(context)!.highlightClearColor(flowHighlightLabel(_activeColor)),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: FilledButton.icon(
                            style: FilledButton.styleFrom(
                              padding: const EdgeInsets.symmetric(horizontal: 10),
                              backgroundColor: accent,
                              foregroundColor: inkOnAccent(accent),
                            ),
                            onPressed: _saving ? null : _save,
                            icon: const Icon(Icons.save_rounded, size: 17),
                            label: Text(AppLocalizations.of(context)!.highlightSaveApplyBtn),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
    );
  }

  Widget _buildCategoryCard({
    required String title,
    required List<String> options,
    required List<String> selected,
    required List<String> Function(AutoHighlightRule) pick,
    required Color accent,
    String Function(String)? labelOf,
  }) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            QingSectionHeader(
              title: '$title${selected.isNotEmpty ? " (${selected.length})" : ""}',
            ),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: options.map((opt) {
                final sel = selected.contains(opt);
                return FilterChip(
                  label: Text(
                    labelOf != null ? labelOf(opt) : opt,
                    style: TextStyle(
                      fontSize: 11.8,
                      fontWeight: FontWeight.w600,
                      color: sel ? inkOnAccent(accent) : null,
                    ),
                  ),
                  selected: sel,
                  selectedColor: accent,
                  showCheckmark: false,
                  chipAnimationStyle: kQingChipNoJumpAnimation,
                  visualDensity: VisualDensity.compact,
                  onSelected: (_) => _toggleVal(_activeColor, pick, opt),
                );
              }).toList(),
            ),
          ],
        ),
      ),
    );
  }
}
