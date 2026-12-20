import 'dart:async';
import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../core/kernel_api.dart';
import '../core/kernel_api_ext.dart';
import '../theme/qing_theme.dart';
import 'glass_nav_bar.dart';
import 'qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';

/// WebSocket 实时消息页签（对齐桌面端最新「对话气泡 / 列表」双视图、隐藏心跳、6 行折叠与二进制/Close 帧解析）。
class WsMessagesTabView extends StatefulWidget {
  final KernelApi api;
  final String flowId;
  final String historyBatchId;

  const WsMessagesTabView({
    super.key,
    required this.api,
    required this.flowId,
    this.historyBatchId = '',
  });

  @override
  State<WsMessagesTabView> createState() => _WsMessagesTabViewState();
}

class _WsMessagesTabViewState extends State<WsMessagesTabView> {
  static const _prefKeyViewMode = 'qing.ws_view_mode';

  final List<WsMessageItem> _messages = [];
  List<WsHoldItem> _holds = const [];
  final Set<int> _expandedSeqs = <int>{};
  final TextEditingController _searchCtrl = TextEditingController();
  final TextEditingController _sendCtrl = TextEditingController();
  final TextEditingController _holdPatCtrl = TextEditingController();

  bool _loading = true;
  bool _open = false;
  int _total = 0;
  int _dropped = 0;
  String _viewMode = 'chat'; // chat | list
  String _dirFilter = 'all'; // all | up | down
  bool _hideHeartbeat = false;
  String _query = '';
  bool _controlExpanded = false;
  String _sendDir = 'up'; // up | down
  String _sendKind = 'text'; // text | binary
  bool _sending = false;
  bool _holdOn = false;
  bool _holdUp = true;
  bool _holdDown = true;
  bool _fetching = false;
  Timer? _pollTimer;

  @override
  void initState() {
    super.initState();
    _loadPrefs();
    _fetchIncremental(initial: true);
    if (widget.historyBatchId.isEmpty) {
      _restoreHoldConfig();
      _pollTimer = Timer.periodic(
        const Duration(seconds: 1),
        (_) {
          if (_open || _holds.isNotEmpty) {
            _fetchIncremental();
          } else {
            _pollTimer?.cancel();
          }
        },
      );
    }
  }

  Future<void> _restoreHoldConfig() async {
    final cfg = await widget.api.fetchFlowWSHold(widget.flowId);
    if (!mounted || cfg == null) return;
    setState(() {
      _holdOn = cfg['on'] == true;
      _holdUp = cfg['up'] != false;
      _holdDown = cfg['down'] != false;
      if (cfg['pattern'] is String) {
        _holdPatCtrl.text = cfg['pattern'] as String;
      }
    });
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    _searchCtrl.dispose();
    _sendCtrl.dispose();
    _holdPatCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadPrefs() async {
    try {
      final sp = await SharedPreferences.getInstance();
      final saved = sp.getString(_prefKeyViewMode);
      if (saved == 'list' || saved == 'chat') {
        if (mounted) setState(() => _viewMode = saved!);
      }
    } catch (_) {}
  }

  Future<void> _setViewMode(String mode) async {
    if (_viewMode == mode) return;
    setState(() => _viewMode = mode);
    try {
      final sp = await SharedPreferences.getInstance();
      await sp.setString(_prefKeyViewMode, mode);
    } catch (_) {}
  }

  Future<void> _fetchIncremental({bool initial = false}) async {
    if (_fetching) return;
    _fetching = true;
    try {
      final after = initial ? 0 : _total;
      final snap = await widget.api.fetchFlowWS(
        widget.flowId,
        after: after,
        batchId: widget.historyBatchId,
      );
      if (!mounted) return;
      if (snap == null) {
        if (initial) setState(() => _loading = false);
        return;
      }
      setState(() {
        if (initial) {
          _messages
            ..clear()
            ..addAll(snap.messages);
        } else if (snap.messages.isNotEmpty) {
          final existingSeqs = _messages.map((e) => e.seq).toSet();
          for (final m in snap.messages) {
            if (existingSeqs.add(m.seq)) {
              _messages.add(m);
            }
          }
        }
        _open = snap.open;
        _holds = snap.holds;
        _total = snap.total > _total ? snap.total : _messages.length;
        _dropped = snap.dropped;
        _loading = false;
      });
    } finally {
      _fetching = false;
    }
  }

  Future<void> _sendWsFrame() async {
    final raw = _sendCtrl.text;
    if (raw.isEmpty || _sending) return;
    setState(() => _sending = true);
    final (ok, err, _) = await widget.api.sendFlowWS(
      widget.flowId,
      dir: _sendDir,
      kind: _sendKind,
      text: _sendKind == 'text' ? raw : '',
      b64: _sendKind == 'binary' ? raw.trim() : '',
    );
    if (!mounted) return;
    setState(() => _sending = false);
    if (ok) {
      _sendCtrl.clear();
      _fetchIncremental();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.wsInjected), duration: const Duration(seconds: 1)),
      );
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.wsSendFailed(err))),
      );
    }
  }

  Future<void> _applyHoldConfig() async {
    final (ok, err) = await widget.api.saveFlowWSHold(
      widget.flowId,
      on: _holdOn,
      up: _holdUp,
      down: _holdDown,
      pattern: _holdPatCtrl.text.trim(),
    );
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(ok ? (_holdOn ? AppLocalizations.of(context)!.wsHoldOn : AppLocalizations.of(context)!.wsHoldOff) : AppLocalizations.of(context)!.wsSetFailed(err)),
        duration: const Duration(seconds: 1),
      ),
    );
  }

  Future<void> _resolveHold(WsHoldItem h, String action, {String? modifiedText}) async {
    final (ok, gone, err) = await widget.api.actFlowWSHold(
      widget.flowId,
      holdId: h.id,
      action: action,
      text: modifiedText ?? '',
    );
    if (!mounted) return;
    if (gone) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.wsHoldExpired)),
      );
    } else if (!ok) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context)!.wsOpFailed(err))),
      );
    }
    _fetchIncremental();
  }

  Widget _buildWsControlBar(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    return Container(
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.45),
        border: Border(
          top: BorderSide(
            color: theme.colorScheme.outlineVariant.withValues(alpha: 0.55),
          ),
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          InkWell(
            onTap: () => setState(() => _controlExpanded = !_controlExpanded),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
              child: Row(
                children: [
                  Icon(
                    Icons.bolt_rounded,
                    size: 16,
                    color: _holdOn ? const Color(0xFFEF4444) : accent,
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      _holdOn
                          ? AppLocalizations.of(context)!.wsPanelTitleActive(_holds.isNotEmpty ? AppLocalizations.of(context)!.wsPendingSuffix(_holds.length) : '')
                          : AppLocalizations.of(context)!.wsPanelTitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
                    ),
                  ),
                  Icon(
                    _controlExpanded
                        ? Icons.expand_more_rounded
                        : Icons.expand_less_rounded,
                    size: 18,
                  ),
                ],
              ),
            ),
          ),
          if (_controlExpanded)
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Wrap(
                    spacing: 6,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.wsDirToServer, style: const TextStyle(fontSize: 11)),
                        selected: _sendDir == 'up',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _sendDir = 'up'),
                      ),
                      ChoiceChip(
                        label: Text(AppLocalizations.of(context)!.wsDirToClient, style: const TextStyle(fontSize: 11)),
                        selected: _sendDir == 'down',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _sendDir = 'down'),
                      ),
                      ChoiceChip(
                        label: const Text('Text', style: TextStyle(fontSize: 11)),
                        selected: _sendKind == 'text',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _sendKind = 'text'),
                      ),
                      ChoiceChip(
                        label: const Text('Base64', style: TextStyle(fontSize: 11)),
                        selected: _sendKind == 'binary',
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (_) => setState(() => _sendKind = 'binary'),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Row(
                    children: [
                      Expanded(
                        child: TextField(
                          controller: _sendCtrl,
                          maxLines: 2,
                          minLines: 1,
                          style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            hintText: _sendKind == 'text' ? AppLocalizations.of(context)!.wsHintTextFrame : AppLocalizations.of(context)!.wsHintBase64Frame,
                            isDense: true,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      FilledButton(
                        style: FilledButton.styleFrom(
                          backgroundColor: accent,
                          foregroundColor: inkOnAccent(accent),
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                        ),
                        onPressed: _open && !_sending ? _sendWsFrame : null,
                        child: Text(_sending ? '…' : AppLocalizations.of(context)!.wsSendBtn),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 6,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.wsHoldToggle, style: const TextStyle(fontSize: 11)),
                        selected: _holdOn,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (v) {
                          setState(() => _holdOn = v);
                          _applyHoldConfig();
                        },
                      ),
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.wsDirUp, style: const TextStyle(fontSize: 11)),
                        selected: _holdUp,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (v) {
                          setState(() => _holdUp = v);
                          if (_holdOn) _applyHoldConfig();
                        },
                      ),
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.wsDirDown, style: const TextStyle(fontSize: 11)),
                        selected: _holdDown,
                        showCheckmark: false,
                        visualDensity: VisualDensity.compact,
                        onSelected: (v) {
                          setState(() => _holdDown = v);
                          if (_holdOn) _applyHoldConfig();
                        },
                      ),
                    ],
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }

  List<WsMessageItem> get _filtered {
    final q = _query.trim().toLowerCase();
    return _messages.where((m) {
      if (_hideHeartbeat && m.isHeartbeat) return false;
      if (_dirFilter == 'up' && !m.isOutbound) return false;
      if (_dirFilter == 'down' && m.isOutbound) return false;
      if (q.isNotEmpty) {
        final hit = m.text.toLowerCase().contains(q) ||
            m.kind.toLowerCase().contains(q) ||
            m.closeReason.toLowerCase().contains(q);
        if (!hit) return false;
      }
      return true;
    }).toList(growable: false);
  }

  String _formatCloseText(WsMessageItem m) {
    if (m.closeCode > 0) {
      return m.closeReason.isNotEmpty
          ? 'CLOSE (${m.closeCode}) ${m.closeReason}'
          : 'CLOSE (${m.closeCode})';
    }
    return m.text.isNotEmpty ? 'CLOSE · ${m.text}' : AppLocalizations.of(context)!.wsCloseDefault;
  }

  String _prettyText(String raw) {
    final t = raw.trim();
    if ((t.startsWith('{') && t.endsWith('}')) ||
        (t.startsWith('[') && t.endsWith(']'))) {
      try {
        return const JsonEncoder.withIndent('  ').convert(jsonDecode(t));
      } catch (_) {}
    }
    return raw;
  }

  String _toHexPreview(String b64) {
    try {
      final bytes = base64Decode(b64.trim());
      final limit = bytes.length > 1024 ? 1024 : bytes.length;
      final sb = StringBuffer();
      for (var i = 0; i < limit; i += 16) {
        sb.write('${i.toRadixString(16).padLeft(4, '0')}  ');
        for (var j = 0; j < 16; j++) {
          if (i + j < limit) {
            sb.write('${bytes[i + j].toRadixString(16).padLeft(2, '0')} ');
          } else {
            sb.write('   ');
          }
        }
        sb.write(' ');
        for (var j = 0; j < 16 && i + j < limit; j++) {
          final b = bytes[i + j];
          sb.write(b >= 32 && b < 127 ? String.fromCharCode(b) : '.');
        }
        sb.writeln();
      }
      if (bytes.length > limit) {
        sb.writeln(AppLocalizations.of(context)!.wsHexTruncated(bytes.length));
      }
      return sb.toString();
    } catch (_) {
      return b64;
    }
  }

  void _openMessageDetail(WsMessageItem m) {
    final displayText = m.kind == 'close'
        ? _formatCloseText(m)
        : (m.kind == 'binary' && m.rawB64.isNotEmpty
            ? _toHexPreview(m.rawB64)
            : _prettyText(m.text));
    final isJson = m.kind == 'text' &&
        (m.text.trim().startsWith('{') || m.text.trim().startsWith('['));

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.72,
        minChildSize: 0.42,
        maxChildSize: 0.94,
        builder: (ctx, scrollCtrl) => Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              QingSheetHeader(
                title:
                    '#${m.seq} · ${m.isOutbound ? AppLocalizations.of(context)!.wsDirSentLabel : AppLocalizations.of(context)!.wsDirRecvLabel} · ${m.kind.toUpperCase()}',
                subtitle:
                    '${formatBytesCompact(m.size)}${m.ts > 0 ? " · ${formatTimeHms(DateTime.fromMillisecondsSinceEpoch(m.ts))}" : ""}${m.zipped ? AppLocalizations.of(context)!.wsZippedTag : ''}',
                trailing: TextButton.icon(
                  onPressed: () {
                    Clipboard.setData(ClipboardData(text: displayText));
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text(AppLocalizations.of(context)!.wsCopiedMsg),
                        duration: Duration(seconds: 1),
                      ),
                    );
                  },
                  icon: const Icon(Icons.copy_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.commonCopy),
                ),
              ),
              const SizedBox(height: 10),
              Expanded(
                child: SingleChildScrollView(
                  controller: scrollCtrl,
                  child: QingCodeViewer(
                    text: displayText.isEmpty ? AppLocalizations.of(context)!.wsEmptyPayload : displayText,
                    jsonHighlight: isJson,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final accent = theme.colorScheme.primary;
    final list = _filtered;

    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 10, 12, 6),
          child: Column(
            children: [
              Row(
                children: [
                  Container(
                    width: 8,
                    height: 8,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: _open
                          ? const Color(0xFF16A34A)
                          : theme.colorScheme.outline,
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      AppLocalizations.of(context)!.wsStatusSummary(_open ? AppLocalizations.of(context)!.wsConnOpen : AppLocalizations.of(context)!.wsConnClosed, _total, _dropped > 0 ? AppLocalizations.of(context)!.wsDroppedSuffix(_dropped) : ''),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  SizedBox(
                    width: 144,
                    child: QingSegmentedTabs<String>(
                      items: [
                        ('chat', AppLocalizations.of(context)!.wsViewChat),
                        ('list', AppLocalizations.of(context)!.wsViewList),
                      ],
                      selected: _viewMode,
                      onChanged: _setViewMode,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              QingSearchField(
                controller: _searchCtrl,
                hintText: AppLocalizations.of(context)!.wsSearchHint,
                onChanged: (v) => setState(() => _query = v),
              ),
              const SizedBox(height: 6),
              SizedBox(
                height: 36,
                child: ListView(
                  scrollDirection: Axis.horizontal,
                  children: [
                    for (final e in [
                      ('all', AppLocalizations.of(context)!.commonAll),
                      ('up', AppLocalizations.of(context)!.wsFilterUpOnly),
                      ('down', AppLocalizations.of(context)!.wsFilterDownOnly),
                    ])
                      Padding(
                        padding: const EdgeInsets.only(right: 6),
                        child: ChoiceChip(
                          label: Text(
                            e.$2,
                            style: TextStyle(
                              fontSize: 11.5,
                              fontWeight: FontWeight.w600,
                              color: _dirFilter == e.$1
                                  ? inkOnAccent(accent)
                                  : null,
                            ),
                          ),
                          selected: _dirFilter == e.$1,
                          selectedColor: accent,
                          showCheckmark: false,
                          chipAnimationStyle: kQingChipNoJumpAnimation,
                          visualDensity: VisualDensity.compact,
                          onSelected: (_) => setState(() => _dirFilter = e.$1),
                        ),
                      ),
                    FilterChip(
                      label: Text(
                        AppLocalizations.of(context)!.wsHideHeartbeat,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: _hideHeartbeat ? inkOnAccent(accent) : null,
                        ),
                      ),
                      selected: _hideHeartbeat,
                      selectedColor: accent,
                      showCheckmark: false,
                      visualDensity: VisualDensity.compact,
                      onSelected: (v) => setState(() => _hideHeartbeat = v),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
        const Divider(),
        if (_holds.isNotEmpty)
          Container(
            width: double.infinity,
            color: const Color(0xFFEF4444).withValues(alpha: 0.12),
            padding: const EdgeInsets.fromLTRB(12, 6, 12, 6),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  AppLocalizations.of(context)!.wsHoldBannerTitle(_holds.length),
                  style: const TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w700,
                    color: Color(0xFFDC2626),
                  ),
                ),
                const SizedBox(height: 4),
                for (final h in _holds.take(3))
                  Padding(
                    padding: const EdgeInsets.only(bottom: 4),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            '${h.dir == "up" ? "↑" : "↓"} ${h.text.isNotEmpty ? h.text : "[${h.kind} ${h.size}B]"}',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(fontSize: 11.5, fontFamily: 'monospace'),
                          ),
                        ),
                        TextButton(
                          style: TextButton.styleFrom(visualDensity: VisualDensity.compact),
                          onPressed: () => _resolveHold(h, 'allow'),
                          child: Text(AppLocalizations.of(context)!.wsActionForward, style: const TextStyle(fontSize: 11.5)),
                        ),
                        TextButton(
                          style: TextButton.styleFrom(visualDensity: VisualDensity.compact),
                          onPressed: () => _resolveHold(h, 'drop'),
                          child: Text(AppLocalizations.of(context)!.wsActionDrop, style: const TextStyle(fontSize: 11.5, color: Color(0xFFDC2626))),
                        ),
                      ],
                    ),
                  ),
              ],
            ),
          ),
        Expanded(
          child: list.isEmpty
              ? QingEmptyState(
                  icon: Icons.swap_horiz_rounded,
                  title: _messages.isEmpty ? AppLocalizations.of(context)!.wsEmptyTitle : AppLocalizations.of(context)!.wsNoMatchTitle,
                  subtitle: _messages.isEmpty
                      ? AppLocalizations.of(context)!.wsEmptySub
                      : AppLocalizations.of(context)!.wsNoMatchSub,
                )
              : ListView.builder(
                  padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
                  itemCount: list.length,
                  itemBuilder: (context, i) {
                    final m = list[i];
                    return _viewMode == 'chat'
                        ? _buildChatBubble(context, m, isDark)
                        : _buildListRow(context, m);
                  },
                ),
        ),
        if (widget.historyBatchId.isEmpty) _buildWsControlBar(context),
      ],
    );
  }

  Widget _buildChatBubble(BuildContext context, WsMessageItem m, bool isDark) {
    final theme = Theme.of(context);
    final tsStr = m.ts > 0
        ? formatTimeHms(DateTime.fromMillisecondsSinceEpoch(m.ts))
        : '';

    // 控制帧（PING / PONG / CLOSE）居中柔和胶囊展示（对齐桌面最新样式）
    if (m.isControl) {
      final label = m.kind == 'close'
          ? _formatCloseText(m)
          : '${m.kind.toUpperCase()} ${m.isOutbound ? "↑" : "↓"}${m.size > 0 ? " (${m.size} B)" : ""}';
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 5),
        child: Center(
          child: InkWell(
            borderRadius: BorderRadius.circular(14),
            onTap: () => _openMessageDetail(m),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 4),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest
                    .withValues(alpha: isDark ? 0.6 : 0.8),
                borderRadius: BorderRadius.circular(14),
              ),
              child: Text(
                '$label${tsStr.isNotEmpty ? " · $tsStr" : ""}',
                style: TextStyle(
                  fontSize: 11,
                  fontFamily: 'monospace',
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ),
        ),
      );
    }

    final out = m.isOutbound;
    // 对齐桌面 commit 2042c83：柔和中性底色，区分左右方向但不过度刺眼
    final bubbleBg = out
        ? (isDark ? const Color(0xFF262D3B) : const Color(0xFFEFF4FB))
        : (isDark ? const Color(0xFF1F232C) : const Color(0xFFF6F7F9));
    final borderCol = out
        ? (isDark
            ? const Color(0xFF3A465C)
            : const Color(0xFFD5E2F5))
        : (isDark ? const Color(0xFF2D3340) : const Color(0xFFE3E6ED));

    final rawText = m.kind == 'binary'
        ? (m.rawB64.isNotEmpty
            ? AppLocalizations.of(context)!.wsBinaryFrameTapHex(formatBytesCompact(m.size))
            : AppLocalizations.of(context)!.wsBinaryFrameSize(formatBytesCompact(m.size)))
        : (m.text.isEmpty ? AppLocalizations.of(context)!.wsEmptyMessage : m.text);
    final expanded = _expandedSeqs.contains(m.seq);
    final isLong = rawText.length > 260 || '\n'.allMatches(rawText).length >= 6;

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Align(
        alignment: out ? Alignment.centerRight : Alignment.centerLeft,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: MediaQuery.sizeOf(context).width * 0.86,
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(13),
            onTap: () => _openMessageDetail(m),
            child: Container(
              padding: const EdgeInsets.fromLTRB(11, 8, 11, 8),
              decoration: BoxDecoration(
                color: bubbleBg,
                borderRadius: BorderRadius.only(
                  topLeft: const Radius.circular(13),
                  topRight: const Radius.circular(13),
                  bottomLeft: Radius.circular(out ? 13 : 4),
                  bottomRight: Radius.circular(out ? 4 : 13),
                ),
                border: Border.all(color: borderCol, width: 0.9),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        out
                            ? Icons.arrow_upward_rounded
                            : Icons.arrow_downward_rounded,
                        size: 13,
                        color: out
                            ? const Color(0xFF2563EB)
                            : const Color(0xFF16A34A),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        out ? AppLocalizations.of(context)!.wsDirSentShort : AppLocalizations.of(context)!.wsDirRecvShort,
                        style: TextStyle(
                          fontSize: 11,
                          fontWeight: FontWeight.w700,
                          color: out
                              ? const Color(0xFF2563EB)
                              : const Color(0xFF16A34A),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '#${m.seq} · ${formatBytesCompact(m.size)}',
                        style: TextStyle(
                          fontSize: 10.5,
                          fontFamily: 'monospace',
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      if (tsStr.isNotEmpty) ...[
                        const SizedBox(width: 6),
                        Text(
                          tsStr,
                          style: TextStyle(
                            fontSize: 10.5,
                            fontFamily: 'monospace',
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                  const SizedBox(height: 5),
                  Text(
                    rawText,
                    maxLines: expanded ? null : 6,
                    overflow: expanded ? null : TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 12.2,
                      height: 1.42,
                      fontFamily: 'monospace',
                    ),
                  ),
                  if (isLong)
                    Align(
                      alignment: Alignment.centerRight,
                      child: TextButton(
                        style: TextButton.styleFrom(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 4,
                            vertical: 2,
                          ),
                          minimumSize: Size.zero,
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                        ),
                        onPressed: () {
                          setState(() {
                            if (expanded) {
                              _expandedSeqs.remove(m.seq);
                            } else {
                              _expandedSeqs.add(m.seq);
                            }
                          });
                        },
                        child: Text(
                          expanded ? AppLocalizations.of(context)!.wsCollapse : AppLocalizations.of(context)!.wsExpandFull,
                          style: const TextStyle(fontSize: 11.5),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildListRow(BuildContext context, WsMessageItem m) {
    final theme = Theme.of(context);
    final dirCol = m.isControl
        ? theme.colorScheme.outline
        : (m.isOutbound ? const Color(0xFF2563EB) : const Color(0xFF16A34A));
    final preview = m.kind == 'close'
        ? _formatCloseText(m)
        : (m.kind == 'binary'
            ? AppLocalizations.of(context)!.wsBinaryShort(formatBytesCompact(m.size))
            : m.text.replaceAll('\n', ' '));

    return Card(
      margin: const EdgeInsets.only(bottom: 7),
      child: ListTile(
        dense: true,
        leading: QingBadgeTag(
          text: m.isControl
              ? m.kind.toUpperCase()
              : (m.isOutbound ? '↑ SEND' : '↓ RECV'),
          color: dirCol,
        ),
        title: Text(
          preview.isEmpty ? AppLocalizations.of(context)!.wsEmptyMessage : preview,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontSize: 12.2, fontFamily: 'monospace'),
        ),
        subtitle: Text(
          '#${m.seq} · ${formatBytesCompact(m.size)}'
          '${m.ts > 0 ? " · ${formatTimeHms(DateTime.fromMillisecondsSinceEpoch(m.ts))}" : ""}',
          style: const TextStyle(fontSize: 11),
        ),
        onTap: () => _openMessageDetail(m),
      ),
    );
  }
}

/// Server-Sent Events (SSE) 流式事件页签。
class SseEventsTabView extends StatefulWidget {
  final KernelApi api;
  final String flowId;
  final String historyBatchId;

  const SseEventsTabView({
    super.key,
    required this.api,
    required this.flowId,
    this.historyBatchId = '',
  });

  @override
  State<SseEventsTabView> createState() => _SseEventsTabViewState();
}

class _SseEventsTabViewState extends State<SseEventsTabView> {
  final List<SseEventItem> _events = [];
  final TextEditingController _searchCtrl = TextEditingController();

  bool _loading = true;
  bool _open = false;
  int _total = 0;
  String _query = '';
  bool _fetching = false;
  Timer? _pollTimer;

  @override
  void initState() {
    super.initState();
    _fetch(initial: true);
    if (widget.historyBatchId.isEmpty) {
      _pollTimer = Timer.periodic(const Duration(seconds: 1), (_) {
        if (_open) {
          _fetch();
        } else {
          _pollTimer?.cancel();
        }
      });
    }
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _fetch({bool initial = false}) async {
    if (_fetching) return;
    _fetching = true;
    try {
      final snap = await widget.api.fetchFlowSSE(
        widget.flowId,
        after: initial ? 0 : _total,
        batchId: widget.historyBatchId,
      );
      if (!mounted) return;
      if (snap == null) {
        if (initial) setState(() => _loading = false);
        return;
      }
      setState(() {
        if (initial) {
          _events
            ..clear()
            ..addAll(snap.events);
        } else if (snap.events.isNotEmpty) {
          final seen = _events.map((e) => e.seq).toSet();
          for (final ev in snap.events) {
            if (seen.add(ev.seq)) _events.add(ev);
          }
        }
        _open = snap.open;
        _total = snap.total > _total ? snap.total : _events.length;
        _loading = false;
      });
    } finally {
      _fetching = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final q = _query.trim().toLowerCase();
    final filtered = q.isEmpty
        ? _events
        : _events
            .where((e) =>
                e.data.toLowerCase().contains(q) ||
                e.event.toLowerCase().contains(q) ||
                e.id.toLowerCase().contains(q))
            .toList(growable: false);

    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 10, 12, 6),
          child: Column(
            children: [
              Row(
                children: [
                  Container(
                    width: 8,
                    height: 8,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: _open
                          ? const Color(0xFF16A34A)
                          : theme.colorScheme.outline,
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      AppLocalizations.of(context)!.sseStatusSummary(_open ? AppLocalizations.of(context)!.sseStateOpen : AppLocalizations.of(context)!.sseStateClosed, _total),
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  if (_events.isNotEmpty)
                    TextButton.icon(
                      style: TextButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                      onPressed: () {
                        final joined = _events.map((e) => e.data).join('\n');
                        Clipboard.setData(ClipboardData(text: joined));
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text(AppLocalizations.of(context)!.sseCopiedAll)),
                        );
                      },
                      icon: const Icon(Icons.copy_all_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.sseCopyAllBtn),
                    ),
                ],
              ),
              const SizedBox(height: 6),
              QingSearchField(
                controller: _searchCtrl,
                hintText: AppLocalizations.of(context)!.sseSearchHint,
                onChanged: (v) => setState(() => _query = v),
              ),
            ],
          ),
        ),
        const Divider(),
        Expanded(
          child: filtered.isEmpty
              ? QingEmptyState(
                  icon: Icons.stream_rounded,
                  title: _events.isEmpty ? AppLocalizations.of(context)!.sseEmptyTitle : AppLocalizations.of(context)!.sseNoMatchTitle,
                  subtitle: AppLocalizations.of(context)!.sseEmptySub,
                )
              : ListView.builder(
                  padding: const EdgeInsets.fromLTRB(12, 8, 12, 24),
                  itemCount: filtered.length,
                  itemBuilder: (context, i) {
                    final ev = filtered[i];
                    final t = ev.data.trim();
                    final isJson = (t.startsWith('{') && t.endsWith('}')) ||
                        (t.startsWith('[') && t.endsWith(']'));
                    String pretty = ev.data;
                    if (isJson) {
                      try {
                        pretty = const JsonEncoder.withIndent('  ')
                            .convert(jsonDecode(t));
                      } catch (_) {}
                    }
                    return Card(
                      margin: const EdgeInsets.only(bottom: 8),
                      child: Padding(
                        padding: const EdgeInsets.all(11),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                QingBadgeTag(
                                  text: '#${ev.seq}',
                                  color: theme.colorScheme.primary,
                                  mono: true,
                                ),
                                const SizedBox(width: 6),
                                Flexible(
                                  child: QingBadgeTag(
                                    text: ev.event.isEmpty
                                        ? 'message'
                                        : ev.event,
                                    color: const Color(0xFF0EA5E9),
                                  ),
                                ),
                                if (ev.id.isNotEmpty) ...[
                                  const SizedBox(width: 6),
                                  Flexible(
                                    child: Text(
                                      'id:${ev.id}',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 11,
                                        fontFamily: 'monospace',
                                        color: theme
                                            .colorScheme.onSurfaceVariant,
                                      ),
                                    ),
                                  ),
                                ],
                                const Spacer(),
                                IconButton(
                                  tooltip: AppLocalizations.of(context)!.sseCopyEventTip,
                                  visualDensity: VisualDensity.compact,
                                  icon: const Icon(Icons.copy_rounded, size: 15),
                                  onPressed: () {
                                    Clipboard.setData(
                                      ClipboardData(text: pretty),
                                    );
                                    ScaffoldMessenger.of(context).showSnackBar(
                                      SnackBar(
                                        content: Text(AppLocalizations.of(context)!.sseCopiedEvent),
                                        duration: Duration(seconds: 1),
                                      ),
                                    );
                                  },
                                ),
                              ],
                            ),
                            const SizedBox(height: 6),
                            QingCodeViewer(
                              text: pretty.isEmpty ? AppLocalizations.of(context)!.wsEmptyData : pretty,
                              jsonHighlight: isJson,
                              showSearchToggle: false,
                            ),
                          ],
                        ),
                      ),
                    );
                  },
                ),
        ),
      ],
    );
  }
}

/// DNS / DoH 协议解析页签。
class DnsDetailTabView extends StatefulWidget {
  final KernelApi api;
  final String flowId;
  final String historyBatchId;

  const DnsDetailTabView({
    super.key,
    required this.api,
    required this.flowId,
    this.historyBatchId = '',
  });

  @override
  State<DnsDetailTabView> createState() => _DnsDetailTabViewState();
}

class _DnsDetailTabViewState extends State<DnsDetailTabView> {
  Map<String, dynamic>? _data;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final d = await widget.api.fetchFlowDNS(
      widget.flowId,
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    setState(() {
      _data = d;
      _loading = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_data == null) {
      return QingEmptyState(
        icon: Icons.dns_outlined,
        title: AppLocalizations.of(context)!.dnsEmptyTitle,
        subtitle: AppLocalizations.of(context)!.dnsEmptySub,
      );
    }
    final pretty = const JsonEncoder.withIndent('  ').convert(_data);
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
      children: [
        QingSectionHeader(title: AppLocalizations.of(context)!.dnsSecDetail),
        const SizedBox(height: 6),
        QingJsonTreeView(data: _data, initialExpandDepth: 3),
        const SizedBox(height: 12),
        QingSectionHeader(title: AppLocalizations.of(context)!.dnsSecRawJson),
        const SizedBox(height: 6),
        QingCodeViewer(text: pretty, jsonHighlight: true),
      ],
    );
  }
}

/// 原始 TCP 会话消息流页签。
class TcpMessagesTabView extends StatefulWidget {
  final KernelApi api;
  final String flowId;
  final String historyBatchId;

  const TcpMessagesTabView({
    super.key,
    required this.api,
    required this.flowId,
    this.historyBatchId = '',
  });

  @override
  State<TcpMessagesTabView> createState() => _TcpMessagesTabViewState();
}

class _TcpMessagesTabViewState extends State<TcpMessagesTabView> {
  Map<String, dynamic>? _data;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final d = await widget.api.fetchFlowTCP(
      widget.flowId,
      batchId: widget.historyBatchId,
    );
    if (!mounted) return;
    setState(() {
      _data = d;
      _loading = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_data == null) {
      return QingEmptyState(
        icon: Icons.cable_rounded,
        title: AppLocalizations.of(context)!.tcpEmptyTitle,
        subtitle: AppLocalizations.of(context)!.tcpEmptySub,
      );
    }
    final proto =
        (_data?['appProto'] ?? _data?['protocol'] ?? '').toString();
    final summary = (_data?['appSummary'] ?? '').toString();
    final msgs = ((_data?['chunks'] ?? _data?['messages']) as List?) ?? const [];
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
      children: [
        if (proto.isNotEmpty || summary.isNotEmpty) ...[
          Wrap(
            spacing: 6,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (proto.isNotEmpty)
                QingBadgeTag(
                    text: AppLocalizations.of(context)!.tcpSniffedProto(proto), color: const Color(0xFF0EA5E9)),
              if (summary.isNotEmpty)
                Text(
                  summary,
                  style: TextStyle(
                    fontSize: 11.5,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
            ],
          ),
          const SizedBox(height: 8),
        ],
        if (msgs.isEmpty)
          QingEmptyState(
            icon: Icons.cable_rounded,
            title: AppLocalizations.of(context)!.tcpNoSegTitle,
            subtitle: AppLocalizations.of(context)!.tcpNoSegSub,
          )
        else
          for (final raw in msgs)
            if (raw is Map)
              Card(
                margin: const EdgeInsets.only(bottom: 7),
                child: Padding(
                  padding: const EdgeInsets.all(10),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      QingBadgeTag(
                        text:
                            '${(raw['dir'] == "up" || raw['dir'] == "c2s") ? "↑ SEND" : "↓ RECV"} · ${raw['size'] ?? 0} B',
                        color: (raw['dir'] == 'up' || raw['dir'] == 'c2s')
                            ? const Color(0xFF2563EB)
                            : const Color(0xFF16A34A),
                      ),
                      const SizedBox(height: 6),
                      QingCodeViewer(
                        text: (raw['text'] ??
                                raw['hex'] ??
                                raw['b64'] ??
                                raw['rawB64'] ??
                                '')
                            .toString(),
                        showSearchToggle: false,
                      ),
                    ],
                  ),
                ),
              ),
      ],
    );
  }
}
