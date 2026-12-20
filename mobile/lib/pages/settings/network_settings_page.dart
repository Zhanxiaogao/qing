import 'dart:io';
import 'package:flutter/material.dart';
import '../../state/capture_controller.dart';
import '../../theme/qing_theme.dart';
import '../../widgets/qing_ui_kit.dart';
import 'settings_widgets.dart';
import '../../l10n/generated/app_localizations.dart';

/// 二级设置页：网络与 DNS 配置。
/// 注：上游代理已统一收口至「上游代理与预设」页面，此处不再保留重复输入框。
class NetworkSettingsPage extends StatefulWidget {
  final CaptureController ctrl;

  const NetworkSettingsPage({
    super.key,
    required this.ctrl,
  });

  @override
  State<NetworkSettingsPage> createState() => _NetworkSettingsPageState();
}

class _NetworkSettingsPageState extends State<NetworkSettingsPage> {
  static const List<(String, String)> _dnsPresets = [
    ('', 'system'),
    ('223.5.5.5', 'ali'),
    ('119.29.29.29', 'tencent'),
    ('8.8.8.8', 'Google 8.8.8.8'),
    ('1.1.1.1', 'Cloudflare 1.1.1.1'),
  ];

  late final TextEditingController _dnsCtrl;
  String? _dnsError;

  @override
  void initState() {
    super.initState();
    _dnsCtrl = TextEditingController(text: widget.ctrl.prefs.dnsServer);
  }

  @override
  void dispose() {
    _dnsCtrl.dispose();
    super.dispose();
  }

  Future<void> _applyDns(String rawDns, {String? customMessage}) async {
    FocusManager.instance.primaryFocus?.unfocus();
    final messenger = ScaffoldMessenger.of(context);
    final dns = rawDns.trim();
    if (dns.isNotEmpty && InternetAddress.tryParse(dns) == null) {
      setState(() => _dnsError = AppLocalizations.of(context)!.networkSettingsErrInvalidDns);
      messenger.showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.networkSettingsErrInvalidDnsSnack)),
      );
      return;
    }
    setState(() {
      _dnsError = null;
      if (_dnsCtrl.text != dns) {
        _dnsCtrl.text = dns;
      }
    });
    await widget.ctrl.updatePrefs({'dnsServer': dns});
    if (!mounted) return;
    messenger.showSnackBar(
      SnackBar(
        content: Text(
          customMessage ??
              (dns.isEmpty ? AppLocalizations.of(context)!.networkSettingsSavedSystemDns : AppLocalizations.of(context)!.networkSettingsSavedCustomDns(dns)),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.ctrl.statusVersion,
      builder: (context, _) {
        final theme = Theme.of(context);
        final accent = theme.colorScheme.primary;
        final prefs = widget.ctrl.prefs;
        final currentDns = prefs.dnsServer.trim();

        return Scaffold(
          appBar: AppBar(title: Text(AppLocalizations.of(context)!.networkSettingsTitle)),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 32),
            children: [
              // 1. QUIC 与传输控制
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.networkSettingsSecQuic,
                children: [
                  SwitchListTile(
                    secondary: const SettingsIconBox(
                      color: Color(0xFF0EA5E9),
                      icon: Icons.bolt_rounded,
                    ),
                    title: Text(
                      AppLocalizations.of(context)!.networkSettingsBlockQuic,
                      style: TextStyle(fontWeight: FontWeight.w600),
                    ),
                    subtitle: Text(
                      AppLocalizations.of(context)!.networkSettingsBlockQuicSub,
                      style: TextStyle(fontSize: 12),
                    ),
                    value: prefs.blockQuic,
                    onChanged: (v) =>
                        widget.ctrl.updatePrefs({'blockQuic': v}),
                  ),
                ],
              ),
              const SizedBox(height: 16),

              // 2. 上游 DNS 服务器
              SettingsSectionCard(
                title: AppLocalizations.of(context)!.networkSettingsSecUpstreamDns,
                headerTrailing: QingBadgeTag(
                  text: currentDns.isEmpty ? AppLocalizations.of(context)!.commonFollowSystem : currentDns,
                  color: currentDns.isEmpty
                      ? const Color(0xFF64748B)
                      : const Color(0xFF16A34A),
                  mono: currentDns.isNotEmpty,
                ),
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          AppLocalizations.of(context)!.networkSettingsQuickSelectDns,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            for (final preset in _dnsPresets)
                              ChoiceChip(
                                label: Text(
                                  switch (preset.$2) { 'system' => AppLocalizations.of(context)!.commonFollowSystem, 'ali' => AppLocalizations.of(context)!.networkSettingsDnsAli, 'tencent' => AppLocalizations.of(context)!.networkSettingsDnsTencent, _ => preset.$2 },
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                    color: currentDns == preset.$1
                                        ? inkOnAccent(accent)
                                        : null,
                                  ),
                                ),
                                selected: currentDns == preset.$1,
                                selectedColor: accent,
                                showCheckmark: false,
                                chipAnimationStyle: kQingChipNoJumpAnimation,
                                visualDensity: VisualDensity.compact,
                                onSelected: (_) => _applyDns(preset.$1),
                              ),
                          ],
                        ),
                        const SizedBox(height: 14),
                        const Divider(height: 1),
                        const SizedBox(height: 14),
                        Text(
                          AppLocalizations.of(context)!.networkSettingsCustomDnsLabel,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 8),
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Expanded(
                              child: TextField(
                                controller: _dnsCtrl,
                                keyboardType: TextInputType.url,
                                style: const TextStyle(
                                  fontSize: 13,
                                  fontFamily: 'monospace',
                                ),
                                decoration: InputDecoration(
                                  hintText: AppLocalizations.of(context)!.networkSettingsCustomDnsHint,
                                  errorText: _dnsError,
                                  isDense: true,
                                ),
                                onChanged: (_) {
                                  if (_dnsError != null) {
                                    setState(() => _dnsError = null);
                                  }
                                },
                                onSubmitted: _applyDns,
                              ),
                            ),
                            const SizedBox(width: 8),
                            Padding(
                              padding: const EdgeInsets.only(top: 1),
                              child: FilledButton.tonal(
                                style: FilledButton.styleFrom(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 14,
                                    vertical: 11,
                                  ),
                                ),
                                onPressed: () => _applyDns(_dnsCtrl.text),
                                child: Text(AppLocalizations.of(context)!.commonApply),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        Text(
                          AppLocalizations.of(context)!.networkSettingsHintFooter,
                          style: TextStyle(
                            fontSize: 11.5,
                            height: 1.4,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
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
