import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';
import '../core/rewrite_helpers.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import '../widgets/confirm_dialog.dart';
import '../widgets/rewrite_dynamic_assist_sheet.dart';
import '../widgets/rewrite_modify_assist_sheet.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

/// 重写规则管理页（与桌面端全量对齐）：
/// - 实时搜索（名称 / URL / Filter / 重定向目标 / 文件夹）
/// - 文件夹分组管理（新建 / 重命名 / 排序 / 整组启停 / 含组内规则删除确认 / 筛选）
/// - 规则列表管理（重命名 / 复制副本 / 移动文件夹 / 同夹优先级上下移 / 多选批量启停·移动·删除）
/// - `.config` 导入导出（与桌面端 qing-rewrite v2 格式 100% 互通）
/// - 5 大重写类型完整编辑器 + 内核标准 ModifyOp（JSON 字段增删改 / 参数·头设置替换删除 / 部位开关）
/// - 内置同源「变量助手」（动态请求/动态响应）与「修改助手」（修改请求/修改响应 + Diff 试算）
class RewritePage extends StatefulWidget {
  final CaptureController ctrl;
  final FlowItem? prefillFlow;

  const RewritePage({super.key, required this.ctrl, this.prefillFlow});

  @override
  State<RewritePage> createState() => _RewritePageState();
}

class _RewritePageState extends State<RewritePage> {
  RewriteConfigData _cfg = RewriteConfigData();
  List<RewriteRule> _rules = [];
  bool _loading = true;
  bool _loaded = false;
  String? _loadError;

  String _selectedFolder = '__ALL__'; // __ALL__ | ''(根目录) | 文件夹名
  final TextEditingController _searchCtrl = TextEditingController();
  String _searchQuery = '';

  bool _selectMode = false;
  final Set<String> _selectedIds = <String>{};
  bool _prefillHandled = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final cfg = await widget.ctrl.rulesApi.fetchRewriteConfigOrNull();
      final list = await widget.ctrl.rulesApi.fetchRewriteRulesOrNull();
      if (!mounted) return;
      if (cfg == null || list == null) {
        setState(() {
          _loading = false;
          _loaded = false;
          _loadError = LocaleController.currentL10n.rewriteLoadErrLock;
        });
        return;
      }
      setState(() {
        _cfg = cfg;
        _rules = list;
        _loaded = true;
        _loadError = null;
        if (_selectedFolder != '__ALL__' &&
            _selectedFolder.isNotEmpty &&
            !_cfg.folders.contains(_selectedFolder)) {
          _selectedFolder = '__ALL__';
        }
        _selectedIds.removeWhere((id) => !_rules.any((r) => r.id == id));
        _loading = false;
      });
      if (!_prefillHandled && widget.prefillFlow != null && mounted) {
        _prefillHandled = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _openEditor(prefill: widget.prefillFlow);
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _loaded = false;
        _loadError = LocaleController.currentL10n.rewriteLoadErrEx('$e');
      });
    }
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _toggleGlobal(bool v) async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.rewriteNotLoadedRefresh);
      return;
    }
    final prev = _cfg.enabled;
    setState(() => _cfg.enabled = v);
    final ok = await widget.ctrl.rulesApi.saveRewriteConfig(enabled: v);
    if (!ok && mounted) {
      setState(() => _cfg.enabled = prev);
      _snack(LocaleController.currentL10n.rewriteSaveMasterFail);
    } else if (mounted) {
      _snack(v ? LocaleController.currentL10n.rewriteMasterOn : LocaleController.currentL10n.rewriteMasterOff);
    }
  }

  Future<bool> _persistConfig() async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.rewriteNotLoadedCancelled);
      return false;
    }
    final ok = await widget.ctrl.rulesApi.saveRewriteConfig(
      enabled: _cfg.enabled,
      folders: _cfg.folders,
    );
    if (!ok && mounted) {
      _snack(LocaleController.currentL10n.rewriteSaveCfgFail);
    }
    return ok;
  }

  Future<bool> _persistRules() async {
    if (!_loaded) {
      _snack(LocaleController.currentL10n.rewriteNotLoadedCancelled);
      return false;
    }
    final err = await widget.ctrl.rulesApi.saveRewriteRules(_rules);
    if (!mounted) return err == null;
    if (err != null) {
      _snack(LocaleController.currentL10n.rewriteSaveRuleErr(err));
      return false;
    }
    return true;
  }

  List<RewriteRule> get _visibleRules => filterRewriteRules(
        rules: _rules,
        folders: _cfg.folders,
        selectedFolder: _selectedFolder,
        query: _searchQuery,
      );

  // ---- 导入 / 导出 (.config) ----

  Future<void> _exportRules({Set<String>? onlyIds, String? fileName}) async {
    if (!_loaded) return;
    final jsonStr = exportRewriteConfigJson(
      enabled: _cfg.enabled,
      folders: _cfg.folders,
      rules: _rules,
      selectedRuleIds: onlyIds,
    );
    final count = onlyIds != null && onlyIds.isNotEmpty
        ? _rules.where((r) => onlyIds.contains(r.id)).length
        : _rules.length;
    final outName = fileName ?? 'qing-rewrite.config';
    final res = await NativeBridge.exportAndShareFile(
      fileName: outName,
      content: jsonStr,
      share: true,
    );
    if (!mounted) return;
    if (res['ok'] == true) {
      _snack(LocaleController.currentL10n.rewriteExportedCountName(count, outName));
    } else {
      _snack(LocaleController.currentL10n.captureListExportFailErr('${res['error'] ?? LocaleController.currentL10n.historyUnknownError}'));
    }
  }

  Future<void> _importRules() async {
    if (!_loaded) return;
    final picked = await NativeBridge.pickTextFile();
    if (!mounted) return;
    if (picked['ok'] != true) {
      if (picked['cancelled'] != true) {
        _snack(LocaleController.currentL10n.historyReadFileFail('${picked['error'] ?? LocaleController.currentL10n.historyNoFileSelected}'));
      }
      return;
    }
    final content = (picked['content'] as String?) ?? '';
    final outcome = importRewriteConfigJson(
      rawText: content,
      existingFolders: _cfg.folders,
      existingRules: _rules,
    );
    if (!outcome.ok) {
      _snack(LocaleController.currentL10n.commonImportFailedErr(outcome.error ?? LocaleController.currentL10n.breakpointFileFmtUnsupported));
      return;
    }
    final prevFolders = List<String>.from(_cfg.folders);
    final prevRules = _rules.map((e) => e.deepCopy()).toList();
    setState(() {
      _cfg.folders = outcome.folders;
      _rules = outcome.rules;
    });
    final okCfg = await _persistConfig();
    final okRules = await _persistRules();
    if (!okCfg || !okRules) {
      if (mounted) {
        setState(() {
          _cfg.folders = prevFolders;
          _rules = prevRules;
        });
      }
      return;
    }
    _snack(LocaleController.currentL10n.rewriteImportedCount(outcome.importedCount));
  }

  // ---- 单条与批量操作 ----

  Future<void> _renameRule(RewriteRule r) async {
    final ctrl = TextEditingController(text: r.name);
    final next = await showDialog<String>(
      context: context,
      builder: (dctx) => AlertDialog(
        title: Text(AppLocalizations.of(dctx)!.rewriteRenameTitle),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: InputDecoration(
            labelText: AppLocalizations.of(dctx)!.gatewayRuleNameLabel,
            isDense: true,
            border: OutlineInputBorder(),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dctx),
            child: Text(AppLocalizations.of(dctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dctx, ctrl.text.trim()),
            child: Text(AppLocalizations.of(dctx)!.commonSave),
          ),
        ],
      ),
    );
    ctrl.dispose();
    if (next == null || next.isEmpty || next == r.name) return;
    final prev = r.name;
    setState(() => r.name = next);
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() => r.name = prev);
    } else {
      _snack(LocaleController.currentL10n.historyRenamedTo(next));
    }
  }

  Future<void> _duplicateRule(RewriteRule r) async {
    final baseName = '${r.name.isNotEmpty ? r.name : LocaleController.currentL10n.rewriteFallbackRuleName}${LocaleController.currentL10n.throttleCopySuffix}';
    final uniq = uniqRewriteName(
      baseName,
      (x) => _rules.any((e) => e.name == x),
    );
    final cp = r.deepCopy(
      newId: 'r-${DateTime.now().millisecondsSinceEpoch}',
      newName: uniq,
    );
    final idx = _rules.indexOf(r);
    setState(() {
      if (idx >= 0) {
        _rules.insert(idx + 1, cp);
      } else {
        _rules.add(cp);
      }
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() => _rules.remove(cp));
    } else {
      _snack(LocaleController.currentL10n.throttleCopiedNamed(uniq));
    }
  }

  Future<void> _moveRulesToFolder(List<RewriteRule> targets) async {
    if (targets.isEmpty) return;
    final dest = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
              child: Text(
                AppLocalizations.of(ctx)!.breakpointMoveToFolderTitle(targets.length),
                style:
                    const TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.home_outlined),
              title: Text(AppLocalizations.of(ctx)!.gatewayRootShort),
              onTap: () => Navigator.pop(ctx, ''),
            ),
            ..._cfg.folders.map((f) => ListTile(
                  leading: const Icon(Icons.folder_outlined),
                  title: Text(f),
                  onTap: () => Navigator.pop(ctx, f),
                )),
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
    if (dest == null) return;
    final prev = {for (final r in targets) r.id: r.folder};
    setState(() {
      for (final r in targets) {
        r.folder = dest;
      }
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() {
        for (final r in targets) {
          r.folder = prev[r.id] ?? '';
        }
      });
    } else {
      _snack(dest.isEmpty ? LocaleController.currentL10n.rewriteMovedBackRoot : LocaleController.currentL10n.gatewayMovedTo(dest));
    }
  }

  Future<void> _movePriority(RewriteRule r, int dir) async {
    final prev = List<RewriteRule>.from(_rules);
    final moved = moveRewriteRuleInFolder(
      rules: _rules,
      folders: _cfg.folders,
      ruleId: r.id,
      dir: dir,
    );
    if (!moved) {
      _snack(dir < 0 ? LocaleController.currentL10n.rewriteAlreadyTop : LocaleController.currentL10n.rewriteAlreadyBottom);
      return;
    }
    setState(() {});
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() => _rules = prev);
    }
  }

  Future<void> _deleteRules(List<RewriteRule> targets) async {
    if (targets.isEmpty) return;
    final msg = targets.length == 1
        ? LocaleController.currentL10n.rewriteDeleteOneMsg(targets.first.name.isNotEmpty ? targets.first.name : targets.first.summaryText)
        : LocaleController.currentL10n.rewriteDeleteManyMsg(targets.length);
    final confirmed = await showDangerConfirmDialog(
      context,
      title: LocaleController.currentL10n.rewriteDeleteTitle,
      message: msg,
    );
    if (!confirmed || !mounted) return;
    final idSet = targets.map((e) => e.id).toSet();
    final prev = List<RewriteRule>.from(_rules);
    setState(() {
      _rules.removeWhere((r) => idSet.contains(r.id));
      _selectedIds.removeAll(idSet);
      if (_selectedIds.isEmpty) _selectMode = false;
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() => _rules = prev);
    } else {
      _snack(LocaleController.currentL10n.rewriteDeletedCount(targets.length));
    }
  }

  Future<void> _batchSetEnabled(bool on) async {
    final targets = _rules.where((r) => _selectedIds.contains(r.id)).toList();
    if (targets.isEmpty) return;
    final prev = {for (final r in targets) r.id: r.enabled};
    setState(() {
      for (final r in targets) {
        r.enabled = on;
      }
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() {
        for (final r in targets) {
          r.enabled = prev[r.id] ?? true;
        }
      });
    } else {
      _snack(LocaleController.currentL10n.rewriteToggledCount(on ? LocaleController.currentL10n.gatewayStateEnable : LocaleController.currentL10n.gatewayStateDisable, targets.length));
    }
  }

  // ---- 文件夹管理（新建 / 重命名 / 排序 / 整组启停 / 含组内规则删除） ----

  Future<void> _setFolderEnabled(String folder, bool on) async {
    final targets = _rules
        .where((r) => effectiveRewriteFolder(r, _cfg.folders) == folder)
        .toList();
    if (targets.isEmpty) {
      _snack(LocaleController.currentL10n.rewriteFolderEmpty);
      return;
    }
    final prev = {for (final r in targets) r.id: r.enabled};
    setState(() {
      for (final r in targets) {
        r.enabled = on;
      }
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() {
        for (final r in targets) {
          r.enabled = prev[r.id] ?? true;
        }
      });
    } else {
      _snack(LocaleController.currentL10n.rewriteFolderToggled(on ? LocaleController.currentL10n.gatewayStateEnable : LocaleController.currentL10n.gatewayStateDisable, folder, targets.length));
    }
  }

  Future<void> _openFolderManager() async {
    final nameCtrl = TextEditingController();
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) {
        return StatefulBuilder(
          builder: (ctx, setSheetState) {
            return SafeArea(
              child: Padding(
                padding: EdgeInsets.fromLTRB(
                  16,
                  4,
                  16,
                  MediaQuery.of(ctx).viewInsets.bottom + 18,
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      AppLocalizations.of(ctx)!.rewriteFoldersTitle,
                      style:
                          TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: nameCtrl,
                            decoration: InputDecoration(
                              labelText: AppLocalizations.of(ctx)!.gatewayNewFolderLabel,
                              isDense: true,
                              border: OutlineInputBorder(),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        FilledButton.tonal(
                          onPressed: () async {
                            final n = nameCtrl.text.trim();
                            if (n.isEmpty) return;
                            if (_cfg.folders.contains(n)) {
                              _snack(LocaleController.currentL10n.rewriteFolderExists);
                              return;
                            }
                            setState(() => _cfg.folders = [..._cfg.folders, n]);
                            setSheetState(() {});
                            nameCtrl.clear();
                            await _persistConfig();
                          },
                          child: Text(AppLocalizations.of(ctx)!.commonAdd),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    if (_cfg.folders.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(
                          AppLocalizations.of(ctx)!.rewriteNoFoldersHint,
                          style: TextStyle(
                            fontSize: 12.5,
                            color: Theme.of(ctx).colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    else
                      ConstrainedBox(
                        constraints: const BoxConstraints(maxHeight: 340),
                        child: ListView.builder(
                          shrinkWrap: true,
                          itemCount: _cfg.folders.length,
                          itemBuilder: (_, idx) {
                            final f = _cfg.folders[idx];
                            final inFolder = _rules
                                .where((r) =>
                                    effectiveRewriteFolder(r, _cfg.folders) ==
                                    f)
                                .toList();
                            final enabledCnt =
                                inFolder.where((r) => r.enabled).length;
                            final allOn = inFolder.isNotEmpty &&
                                enabledCnt == inFolder.length;
                            final partial =
                                enabledCnt > 0 && enabledCnt < inFolder.length;
                            return ListTile(
                              dense: true,
                              contentPadding: EdgeInsets.zero,
                              leading: Checkbox(
                                tristate: true,
                                value: partial ? null : allOn,
                                onChanged: inFolder.isEmpty
                                    ? null
                                    : (_) async {
                                        await _setFolderEnabled(f, !allOn);
                                        setSheetState(() {});
                                      },
                              ),
                              title: Text('$f ($enabledCnt/${inFolder.length})',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis),
                              trailing: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.gatewayMoveUpTip,
                                    icon: const Icon(
                                        Icons.arrow_upward_rounded,
                                        size: 17),
                                    onPressed: idx == 0
                                        ? null
                                        : () async {
                                            setState(() {
                                              final t = _cfg.folders[idx];
                                              _cfg.folders[idx] =
                                                  _cfg.folders[idx - 1];
                                              _cfg.folders[idx - 1] = t;
                                            });
                                            setSheetState(() {});
                                            await _persistConfig();
                                          },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.rewriteMoveDownTip,
                                    icon: const Icon(
                                        Icons.arrow_downward_rounded,
                                        size: 17),
                                    onPressed: idx == _cfg.folders.length - 1
                                        ? null
                                        : () async {
                                            setState(() {
                                              final t = _cfg.folders[idx];
                                              _cfg.folders[idx] =
                                                  _cfg.folders[idx + 1];
                                              _cfg.folders[idx + 1] = t;
                                            });
                                            setSheetState(() {});
                                            await _persistConfig();
                                          },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.historyMenuRename,
                                    icon: const Icon(Icons.edit_outlined,
                                        size: 17),
                                    onPressed: () async {
                                      final rc =
                                          TextEditingController(text: f);
                                      final nn = await showDialog<String>(
                                        context: ctx,
                                        builder: (dctx) => AlertDialog(
                                          title: Text(AppLocalizations.of(dctx)!.gatewayRenameFolderTitle),
                                          content: TextField(
                                            controller: rc,
                                            autofocus: true,
                                            decoration: const InputDecoration(
                                              isDense: true,
                                              border: OutlineInputBorder(),
                                            ),
                                          ),
                                          actions: [
                                            TextButton(
                                              onPressed: () =>
                                                  Navigator.pop(dctx),
                                              child: Text(AppLocalizations.of(dctx)!.commonCancel),
                                            ),
                                            FilledButton(
                                              onPressed: () => Navigator.pop(
                                                  dctx, rc.text.trim()),
                                              child: Text(AppLocalizations.of(dctx)!.commonSave),
                                            ),
                                          ],
                                        ),
                                      );
                                      rc.dispose();
                                      if (nn == null ||
                                          nn.isEmpty ||
                                          nn == f ||
                                          _cfg.folders.contains(nn)) {
                                        return;
                                      }
                                      setState(() {
                                        _cfg.folders = _cfg.folders
                                            .map((x) => x == f ? nn : x)
                                            .toList();
                                        for (final r in _rules) {
                                          if (r.folder == f) r.folder = nn;
                                        }
                                        if (_selectedFolder == f) {
                                          _selectedFolder = nn;
                                        }
                                      });
                                      setSheetState(() {});
                                      await _persistConfig();
                                      await _persistRules();
                                    },
                                  ),
                                  IconButton(
                                    tooltip: AppLocalizations.of(ctx)!.gatewayDeleteFolderTip,
                                    icon: const Icon(
                                        Icons.delete_outline_rounded,
                                        size: 17,
                                        color: Color(0xFFDC2626)),
                                    onPressed: () async {
                                      final deleteMsg = inFolder.isNotEmpty
                                          ? LocaleController.currentL10n.rewriteDeleteFolderNonEmpty(f, inFolder.length)
                                          : LocaleController.currentL10n.rewriteDeleteFolderEmpty(f);
                                      final okDel =
                                          await showDangerConfirmDialog(
                                        ctx,
                                        title: LocaleController.currentL10n.rewriteDeleteFolderTitle,
                                        message: deleteMsg,
                                      );
                                      if (!okDel) return;
                                      setState(() {
                                        _rules.removeWhere((r) =>
                                            effectiveRewriteFolder(
                                                r, _cfg.folders) ==
                                            f);
                                        _cfg.folders = _cfg.folders
                                            .where((x) => x != f)
                                            .toList();
                                        if (_selectedFolder == f) {
                                          _selectedFolder = '__ALL__';
                                        }
                                      });
                                      setSheetState(() {});
                                      await _persistConfig();
                                      await _persistRules();
                                    },
                                  ),
                                ],
                              ),
                            );
                          },
                        ),
                      ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
    nameCtrl.dispose();
  }

  Future<void> _openEditor({RewriteRule? existing, FlowItem? prefill}) async {
    final saved = await showModalBottomSheet<RewriteRule>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _RewriteEditorSheet(
        existing: existing,
        prefillFlow: prefill,
        api: widget.ctrl.rulesApi,
        folders: _cfg.folders,
        defaultFolder: _selectedFolder == '__ALL__' ? '' : _selectedFolder,
      ),
    );
    if (saved == null) return;
    final prev = _rules.map((e) => e.deepCopy()).toList();
    setState(() {
      if (existing != null) {
        final idx = _rules.indexWhere((e) => e.id == existing.id);
        if (idx >= 0) {
          _rules[idx] = saved;
        } else {
          _rules.insert(0, saved);
        }
      } else {
        _rules.insert(0, saved);
      }
    });
    final ok = await _persistRules();
    if (!ok && mounted) {
      setState(() => _rules = prev);
    } else if (mounted) {
      _snack(existing == null ? LocaleController.currentL10n.rewriteRuleAdded : LocaleController.currentL10n.rewriteRuleSaved);
    }
  }

  Color _badgeColor(String type, Color accent) {
    return switch (type) {
      'replaceRequest' => const Color(0xFF0284C7),
      'replaceResponse' => const Color(0xFF16A34A),
      'redirect' => const Color(0xFF8B5CF6),
      'modifyRequest' => const Color(0xFFF59E0B),
      'modifyResponse' => const Color(0xFFEC4899),
      _ => accent,
    };
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;
    final list = _visibleRules;

    return Scaffold(
      appBar: AppBar(
        title: _selectMode
            ? Text(AppLocalizations.of(context)!.commonSelectedCount(_selectedIds.length))
            : Text(AppLocalizations.of(context)!.rewriteTitle),
        leading: _selectMode
            ? IconButton(
                tooltip: AppLocalizations.of(context)!.historyExitSelectTip,
                icon: const Icon(Icons.close_rounded),
                onPressed: () => setState(() {
                  _selectMode = false;
                  _selectedIds.clear();
                }),
              )
            : null,
        actions: _selectMode
            ? [
                IconButton(
                  tooltip: AppLocalizations.of(context)!.rewriteSelectAllCurrent,
                  icon: const Icon(Icons.select_all_rounded),
                  onPressed: () => setState(() {
                    if (_selectedIds.length == list.length && list.isNotEmpty) {
                      _selectedIds.clear();
                    } else {
                      _selectedIds
                        ..clear()
                        ..addAll(list.map((e) => e.id));
                    }
                  }),
                ),
                PopupMenuButton<String>(
                  onSelected: (act) async {
                    final selectedRules = _rules
                        .where((r) => _selectedIds.contains(r.id))
                        .toList();
                    if (act == 'enable') await _batchSetEnabled(true);
                    if (act == 'disable') await _batchSetEnabled(false);
                    if (act == 'move') await _moveRulesToFolder(selectedRules);
                    if (act == 'export') {
                      await _exportRules(onlyIds: Set<String>.from(_selectedIds));
                    }
                    if (act == 'delete') await _deleteRules(selectedRules);
                  },
                  itemBuilder: (_) => [
                    PopupMenuItem(value: 'enable', child: Text(AppLocalizations.of(context)!.rewriteBatchEnable)),
                    PopupMenuItem(value: 'disable', child: Text(AppLocalizations.of(context)!.rewriteBatchDisable)),
                    PopupMenuItem(value: 'move', child: Text(AppLocalizations.of(context)!.rewriteBatchMoveMenu)),
                    PopupMenuItem(value: 'export', child: Text(AppLocalizations.of(context)!.rewriteBatchExportMenu)),
                    PopupMenuDivider(),
                    PopupMenuItem(
                      value: 'delete',
                      child: Text(AppLocalizations.of(context)!.rewriteBatchDeleteMenu,
                          style: TextStyle(color: Color(0xFFDC2626))),
                    ),
                  ],
                ),
              ]
            : [
                IconButton(
                  tooltip: AppLocalizations.of(context)!.gatewayMenuFolders,
                  icon: const Icon(Icons.create_new_folder_outlined),
                  onPressed: _loaded ? _openFolderManager : null,
                ),
                Switch(
                  value: _cfg.enabled,
                  onChanged: _loaded ? _toggleGlobal : null,
                ),
                PopupMenuButton<String>(
                  enabled: _loaded,
                  onSelected: (act) async {
                    if (act == 'import') await _importRules();
                    if (act == 'export') await _exportRules();
                    if (act == 'select') {
                      setState(() {
                        _selectMode = true;
                        _selectedIds.clear();
                      });
                    }
                    if (act == 'refresh') await _load();
                  },
                  itemBuilder: (_) => [
                    PopupMenuItem(value: 'import', child: Text(AppLocalizations.of(context)!.rewriteMenuImport)),
                    PopupMenuItem(value: 'export', child: Text(AppLocalizations.of(context)!.rewriteMenuExportAll)),
                    PopupMenuItem(value: 'select', child: Text(AppLocalizations.of(context)!.rewriteMenuBatchSelect)),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'refresh', child: Text(AppLocalizations.of(context)!.rewriteMenuReload)),
                  ],
                ),
              ],
      ),
      floatingActionButton: (_loaded && !_selectMode)
          ? FloatingActionButton.extended(
              heroTag: 'qing_rewrite_fab',
              backgroundColor: accent,
              foregroundColor: inkOnAccent(accent),
              onPressed: () => _openEditor(),
              icon: const Icon(Icons.add_rounded),
              label: Text(AppLocalizations.of(context)!.rewriteNewRuleBtn,
                  style: TextStyle(fontWeight: FontWeight.w700)),
            )
          : null,
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : !_loaded
              ? RulesLoadErrorView(
                  title: AppLocalizations.of(context)!.rewriteLoadFailTitle,
                  message: _loadError ?? AppLocalizations.of(context)!.throttleLoadFailSub,
                  onRetry: _load,
                )
              : Column(
                  children: [
                    // 顶部搜索栏
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 6),
                      child: TextField(
                        controller: _searchCtrl,
                        decoration: InputDecoration(
                          hintText: AppLocalizations.of(context)!.rewriteSearchHint,
                          prefixIcon:
                              const Icon(Icons.search_rounded, size: 19),
                          suffixIcon: _searchQuery.isNotEmpty
                              ? IconButton(
                                  tooltip: AppLocalizations.of(context)!.commonClearSearch,
                                  icon: const Icon(Icons.clear_rounded,
                                      size: 18),
                                  onPressed: () {
                                    _searchCtrl.clear();
                                    setState(() => _searchQuery = '');
                                  },
                                )
                              : null,
                          isDense: true,
                          contentPadding: const EdgeInsets.symmetric(
                              horizontal: 12, vertical: 10),
                          border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                        onChanged: (v) => setState(() => _searchQuery = v),
                      ),
                    ),

                    if (!_cfg.enabled)
                      Container(
                        width: double.infinity,
                        margin: const EdgeInsets.fromLTRB(14, 2, 14, 6),
                        padding: const EdgeInsets.symmetric(
                            horizontal: 12, vertical: 8),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainerHighest
                              .withValues(alpha: 0.65),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Row(
                          children: [
                            Icon(Icons.pause_circle_outline_rounded,
                                size: 17,
                                color: theme.colorScheme.onSurfaceVariant),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(
                                AppLocalizations.of(context)!.rewriteMasterOffBanner,
                                style: TextStyle(
                                  fontSize: 12,
                                  color: theme.colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),

                    if (_cfg.folders.isNotEmpty)
                      SizedBox(
                        height: 44,
                        child: ListView(
                          scrollDirection: Axis.horizontal,
                          padding: const EdgeInsets.symmetric(
                              horizontal: 14, vertical: 4),
                          children: [
                            _folderChip('__ALL__', AppLocalizations.of(context)!.commonAllCount(_rules.length)),
                            _folderChip(
                              '',
                              AppLocalizations.of(context)!.commonRootCount(_rules.where((r) => effectiveRewriteFolder(r, _cfg.folders).isEmpty).length),
                            ),
                            ..._cfg.folders.map((f) {
                              final inF = _rules
                                  .where((r) =>
                                      effectiveRewriteFolder(r, _cfg.folders) ==
                                      f)
                                  .toList();
                              final onCnt = inF.where((r) => r.enabled).length;
                              return _folderChip(f, '$f ($onCnt/${inF.length})',
                                  hasEnabled: onCnt > 0);
                            }),
                          ],
                        ),
                      ),

                    Expanded(
                      child: list.isEmpty
                          ? Center(
                              child: Padding(
                                padding: const EdgeInsets.all(28),
                                child: Text(
                                  _searchQuery.trim().isNotEmpty
                                      ? AppLocalizations.of(context)!.rewriteNoMatchQuery(_searchQuery.trim())
                                      : AppLocalizations.of(context)!.rewriteEmptySub,
                                  textAlign: TextAlign.center,
                                  style: TextStyle(
                                    fontSize: 13.5,
                                    color: theme.colorScheme.onSurfaceVariant,
                                    height: 1.5,
                                  ),
                                ),
                              ),
                            )
                          : Opacity(
                              opacity: _cfg.enabled ? 1.0 : 0.62,
                              child: ListView.builder(
                                padding:
                                    const EdgeInsets.fromLTRB(14, 8, 14, 96),
                                itemCount: list.length,
                                itemBuilder: (context, i) =>
                                    _buildRuleCard(list[i], accent, theme),
                              ),
                            ),
                    ),
                  ],
                ),
    );
  }

  Widget _buildRuleCard(RewriteRule r, Color accent, ThemeData theme) {
    final bc = _badgeColor(r.type, accent);
    final selected = _selectedIds.contains(r.id);
    final effFolder = effectiveRewriteFolder(r, _cfg.folders);

    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      color: selected ? accent.withValues(alpha: 0.12) : null,
      child: ListTile(
        leading: _selectMode
            ? Checkbox(
                value: selected,
                onChanged: (_) => setState(() {
                  if (selected) {
                    _selectedIds.remove(r.id);
                  } else {
                    _selectedIds.add(r.id);
                  }
                }),
              )
            : null,
        title: Row(
          children: [
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
              decoration: BoxDecoration(
                color: bc.withValues(alpha: 0.16),
                borderRadius: BorderRadius.circular(6),
              ),
              child: Text(
                r.typeBadgeLabel,
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w700,
                  color: bc,
                ),
              ),
            ),
            const SizedBox(width: 7),
            Expanded(
              child: Text(
                r.name.isNotEmpty
                    ? r.name
                    : (r.filter.isNotEmpty ? r.filter : r.urlPattern),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontWeight: FontWeight.w700,
                  color: r.enabled
                      ? null
                      : theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ],
        ),
        subtitle: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const SizedBox(height: 3),
            Text(
              r.matchSummary,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 11.5, fontFamily: 'monospace'),
            ),
            Text(
              '${effFolder.isNotEmpty ? '[$effFolder] ' : ''}${r.summaryText}',
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 12,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
        trailing: _selectMode
            ? null
            : Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Switch(
                    value: r.enabled,
                    onChanged: (v) async {
                      final prev = r.enabled;
                      setState(() => r.enabled = v);
                      final ok = await _persistRules();
                      if (!ok && mounted) {
                        setState(() => r.enabled = prev);
                      }
                    },
                  ),
                  PopupMenuButton<String>(
                    padding: EdgeInsets.zero,
                    icon: const Icon(Icons.more_vert_rounded, size: 20),
                    onSelected: (act) async {
                      switch (act) {
                        case 'edit':
                          await _openEditor(existing: r);
                        case 'rename':
                          await _renameRule(r);
                        case 'dup':
                          await _duplicateRule(r);
                        case 'move':
                          await _moveRulesToFolder([r]);
                        case 'up':
                          await _movePriority(r, -1);
                        case 'down':
                          await _movePriority(r, 1);
                        case 'export':
                          final safeName = (r.name.isNotEmpty ? r.name : r.id)
                              .replaceAll(RegExp(r'[\\/:*?"<>|]'), '_');
                          await _exportRules(
                            onlyIds: {r.id},
                            fileName: '$safeName.config',
                          );
                        case 'del':
                          await _deleteRules([r]);
                      }
                    },
                    itemBuilder: (_) => [
                      PopupMenuItem(value: 'edit', child: Text(AppLocalizations.of(context)!.commonEdit)),
                      PopupMenuItem(value: 'rename', child: Text(AppLocalizations.of(context)!.historyMenuRename)),
                      PopupMenuItem(value: 'dup', child: Text(AppLocalizations.of(context)!.throttleMenuDuplicate)),
                      PopupMenuItem(value: 'move', child: Text(AppLocalizations.of(context)!.rewriteBatchMoveMenu)),
                      PopupMenuDivider(),
                      PopupMenuItem(value: 'up', child: Text(AppLocalizations.of(context)!.gatewayMenuMoveUp)),
                      PopupMenuItem(value: 'down', child: Text(AppLocalizations.of(context)!.gatewayMenuMoveDown)),
                      PopupMenuItem(value: 'export', child: Text(AppLocalizations.of(context)!.rewriteMenuExportOne)),
                      PopupMenuDivider(),
                      PopupMenuItem(
                        value: 'del',
                        child: Text(AppLocalizations.of(context)!.commonDelete,
                            style: TextStyle(color: Color(0xFFDC2626))),
                      ),
                    ],
                  ),
                ],
              ),
        onTap: () {
          if (_selectMode) {
            setState(() {
              if (selected) {
                _selectedIds.remove(r.id);
              } else {
                _selectedIds.add(r.id);
              }
            });
          } else {
            _openEditor(existing: r);
          }
        },
        onLongPress: () {
          if (!_selectMode) {
            setState(() {
              _selectMode = true;
              _selectedIds.add(r.id);
            });
          }
        },
      ),
    );
  }

  Widget _folderChip(String key, String label, {bool hasEnabled = false}) {
    final selected = _selectedFolder == key;
    final accent = Theme.of(context).colorScheme.primary;
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ChoiceChip(
        avatar: hasEnabled
            ? Icon(
                Icons.circle,
                size: 8,
                color: selected ? inkOnAccent(accent) : const Color(0xFF16A34A),
              )
            : null,
        label: Text(
          label,
          style: TextStyle(
            fontSize: 12,
            fontWeight: FontWeight.w600,
            color: selected ? inkOnAccent(accent) : null,
          ),
        ),
        selected: selected,
        selectedColor: accent,
        showCheckmark: false,
        chipAnimationStyle: kQingChipNoJumpAnimation,
        visualDensity: VisualDensity.compact,
        onSelected: (_) => setState(() => _selectedFolder = key),
      ),
    );
  }
}

class _RewriteEditorSheet extends StatefulWidget {
  final RewriteRule? existing;
  final FlowItem? prefillFlow;
  final KernelApi api;
  final List<String> folders;
  final String defaultFolder;

  const _RewriteEditorSheet({
    this.existing,
    this.prefillFlow,
    required this.api,
    required this.folders,
    this.defaultFolder = '',
  });

  @override
  State<_RewriteEditorSheet> createState() => _RewriteEditorSheetState();
}

class _RewriteEditorSheetState extends State<_RewriteEditorSheet> {
  static const _methods = [
    '',
    'GET',
    'POST',
    'PUT',
    'DELETE',
    'PATCH',
    'HEAD',
    'OPTIONS',
  ];

  static List<(String, String)> get _typeDefs => [
    ('replaceResponse', LocaleController.currentL10n.rewriteTypeReplaceResp),
    ('replaceRequest', LocaleController.currentL10n.rewriteTypeReplaceReq),
    ('redirect', LocaleController.currentL10n.rewriteTypeRedirect),
    ('modifyResponse', LocaleController.currentL10n.rewriteTypeModifyResp),
    ('modifyRequest', LocaleController.currentL10n.rewriteTypeModifyReq),
  ];

  static List<(String, String)> get _bodyTypeOpts => [
    ('text', LocaleController.currentL10n.rewriteBodyModeText),
    ('json', 'JSON'),
    ('xml', 'XML'),
    ('html', 'HTML'),
    ('empty', LocaleController.currentL10n.rewriteBodyModeEmpty),
    ('file', LocaleController.currentL10n.rewriteBodyModeFile),
    ('dynamic', LocaleController.currentL10n.rewriteBodyModeDyn),
  ];

  late String _type;
  late String _folder;
  late bool _useFilter;
  late String _method;
  late String _matchType;
  late bool _wildcard;
  late final TextEditingController _nameCtrl;
  late final TextEditingController _urlCtrl;
  late final TextEditingController _filterCtrl;

  // 重定向字段
  late final TextEditingController _redirectToCtrl;
  late final TextEditingController _redirectExcludeCtrl;
  late bool _preserveHost;

  // 替换请求/响应字段 & 当前子页签
  String _replaceTab = 'body'; // line | header | body
  late bool _lineOn;
  late bool _headersOn;
  late bool _bodyOn;
  late String _reqMethod;
  late final TextEditingController _reqPathCtrl;
  late final TextEditingController _statusCtrl;
  late List<RewriteHeaderRow> _headerRows;
  late String _bodyType; // text | json | xml | html | empty | file | dynamic
  late final TextEditingController _bodyCtrl;

  // 修改请求/响应字段 & 当前子页签
  String _modTab = 'body'; // query | header | body
  late bool _modQueryOn;
  late bool _modHeadersOn;
  late bool _modBodyOn;
  late List<RewriteModifyOp> _mods;

  // 兼容旧单目标规则
  late String _legacyKind;
  late String _legacyTarget;
  late String _legacyOp;
  late final TextEditingController _legacyHeaderCtrl;
  late final TextEditingController _legacyValCtrl;
  late final TextEditingController _legacyBodyMatchCtrl;
  late final TextEditingController _legacyBodyReplaceCtrl;

  bool _uploading = false;
  bool _validating = false;
  String? _filterCheckMsg;
  bool _filterCheckOk = true;

  bool get _isReplaceType =>
      _type == 'replaceRequest' || _type == 'replaceResponse';
  bool get _isModifyType =>
      _type == 'modifyRequest' || _type == 'modifyResponse';

  @override
  void initState() {
    super.initState();
    final e = widget.existing;
    final pf = e == null ? widget.prefillFlow : null;
    _type = e != null
        ? (e.type.isNotEmpty ? e.type : '')
        : (pf != null ? 'modifyResponse' : 'replaceResponse');
    _folder = e?.folder ?? widget.defaultFolder;
    if (_folder.isNotEmpty && !widget.folders.contains(_folder)) {
      _folder = '';
    }
    _useFilter = (e?.filter.trim().isNotEmpty ?? false);
    _method = e?.method ?? (pf?.method.toUpperCase() ?? '');
    if (!_methods.contains(_method)) _method = '';
    _matchType = (e?.matchType.isNotEmpty == true) ? e!.matchType : 'any';
    _wildcard = e?.wildcardEnabled ?? true;

    final prefillUrl = pf == null
        ? '*'
        : (pf.url.contains('?') ? '${pf.url.split('?').first}*' : pf.url);
    _nameCtrl = TextEditingController(
      text: e?.name ?? (pf != null ? LocaleController.currentL10n.rewriteDefaultNamePrefix('${pf.host}${pf.path}') : ''),
    );
    _urlCtrl = TextEditingController(text: e?.urlPattern ?? prefillUrl);
    _filterCtrl = TextEditingController(text: e?.filter ?? '');

    _redirectToCtrl = TextEditingController(text: e?.redirectTo ?? '');
    _redirectExcludeCtrl =
        TextEditingController(text: e?.redirectExclude ?? '');
    _preserveHost = e?.preserveHost ?? false;

    final isMod = e != null &&
        (e.type == 'modifyRequest' || e.type == 'modifyResponse');

    _lineOn = e?.statusOn ??
        ((e?.statusValue.isNotEmpty ?? false) ||
            (e?.reqMethod.isNotEmpty ?? false) ||
            (e?.reqPath.isNotEmpty ?? false));
    _headersOn = isMod
        ? false
        : (e?.headersOn ?? (e?.headersValue.isNotEmpty ?? false));
    _bodyOn = isMod
        ? false
        : (e?.bodyOn ??
            ((e?.bodyValue.isNotEmpty ?? false) || e?.bodyType == 'empty'));
    if (e == null) {
      _bodyOn = true;
    }

    _reqMethod = e?.reqMethod ?? '';
    _reqPathCtrl = TextEditingController(text: e?.reqPath ?? '');
    _statusCtrl = TextEditingController(text: e?.statusValue ?? '200');
    _headerRows = parseHeadersToRows(e?.headersValue ?? '');
    if (_headersOn && _headerRows.isEmpty) {
      _headerRows.add(RewriteHeaderRow());
    }
    _bodyType = normRewriteBodyType(e?.bodyType ?? 'text');
    _bodyCtrl = TextEditingController(text: e?.bodyValue ?? '');

    if (_bodyOn) {
      _replaceTab = 'body';
    } else if (_headersOn) {
      _replaceTab = 'header';
    } else {
      _replaceTab = 'line';
    }

    _mods = e != null && e.mods.isNotEmpty
        ? e.mods.map((m) => m.copy()).toList()
        : [RewriteModifyOp.blankForScope('body', action: 'jsonSet')];

    bool initModScope(bool? flag, String sc) {
      if (flag != null) return flag;
      return _mods.any((m) => m.scope == sc && !m.isBlank);
    }

    if (isMod) {
      _modQueryOn = _type == 'modifyRequest'
          ? initModScope(e.queryOn, 'query')
          : false;
      _modHeadersOn = initModScope(e.headersOn, 'header');
      _modBodyOn = initModScope(e.bodyOn, 'body');
    } else {
      _modQueryOn = false;
      _modHeadersOn = false;
      _modBodyOn = true;
    }
    if (_type == 'modifyRequest' && _modQueryOn) {
      _modTab = 'query';
    } else if (_modHeadersOn) {
      _modTab = 'header';
    } else {
      _modTab = 'body';
    }

    _legacyKind = e?.kind ?? 'response';
    _legacyTarget = e?.target.isNotEmpty == true ? e!.target : 'body';
    _legacyOp = e?.op.isNotEmpty == true ? e!.op : 'set';
    _legacyHeaderCtrl = TextEditingController(text: e?.headerName ?? '');
    _legacyValCtrl = TextEditingController(text: e?.value ?? '');
    _legacyBodyMatchCtrl = TextEditingController(text: e?.bodyMatch ?? '');
    _legacyBodyReplaceCtrl = TextEditingController(text: e?.bodyReplace ?? '');
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    _urlCtrl.dispose();
    _filterCtrl.dispose();
    _redirectToCtrl.dispose();
    _redirectExcludeCtrl.dispose();
    _reqPathCtrl.dispose();
    _statusCtrl.dispose();
    _bodyCtrl.dispose();
    _legacyHeaderCtrl.dispose();
    _legacyValCtrl.dispose();
    _legacyBodyMatchCtrl.dispose();
    _legacyBodyReplaceCtrl.dispose();
    super.dispose();
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _validateFilterExpr() async {
    final expr = _filterCtrl.text.trim();
    if (expr.isEmpty) {
      setState(() {
        _filterCheckOk = false;
        _filterCheckMsg = LocaleController.currentL10n.breakpointFilterEnterExpr;
      });
      return;
    }
    setState(() => _validating = true);
    try {
      final err = await widget.api.validateFilter(expr);
      if (!mounted) return;
      setState(() {
        _filterCheckOk = err == null;
        _filterCheckMsg = err ?? LocaleController.currentL10n.breakpointFilterValidOk;
      });
    } finally {
      if (mounted) setState(() => _validating = false);
    }
  }

  Future<void> _pickAndUploadBodyFile() async {
    setState(() => _uploading = true);
    try {
      final picked = await NativeBridge.pickBinaryFile();
      if (!mounted) return;
      if (picked['ok'] != true) {
        if (picked['cancelled'] != true) {
          _snack((picked['error'] as String?) ?? LocaleController.currentL10n.historyReadFileFail(''));
        }
        return;
      }
      final up = await widget.api.uploadRewriteFile(
        filename: (picked['name'] as String?) ?? 'body.bin',
        base64Data: (picked['base64'] as String?) ?? '',
      );
      if (!mounted) return;
      if (up['ok'] == true) {
        setState(() {
          _bodyCtrl.text = (up['path'] as String?) ?? '';
          _bodyOn = true;
          _bodyType = 'file';
        });
        _snack(LocaleController.currentL10n.rewriteFileUploaded('${up['name']}', '${up['size']}'));
      } else {
        _snack((up['error'] as String?) ?? LocaleController.currentL10n.rewriteFileUploadFail);
      }
    } finally {
      if (mounted) setState(() => _uploading = false);
    }
  }

  Future<void> _pasteHeadersFromClipboard() async {
    final data = await Clipboard.getData(Clipboard.kTextPlain);
    if (!mounted) return;
    final parsed = parseClipboardHeaders(data?.text ?? '');
    if (parsed.isEmpty) {
      _snack(LocaleController.currentL10n.rewriteClipNoHeaders);
      return;
    }
    setState(() {
      if (_headerRows.length == 1 &&
          _headerRows.first.name.trim().isEmpty &&
          _headerRows.first.value.trim().isEmpty) {
        _headerRows.clear();
      }
      _headerRows.addAll(parsed);
    });
    _snack(LocaleController.currentL10n.rewritePastedHeaders(parsed.length));
  }

  Future<void> _copyHeadersToClipboard() async {
    final nonEmpty =
        _headerRows.where((r) => r.name.trim().isNotEmpty).toList();
    if (nonEmpty.isEmpty) {
      _snack(LocaleController.currentL10n.rewriteNoHeadersToCopy);
      return;
    }
    await Clipboard.setData(ClipboardData(text: serializeHeaderRows(nonEmpty)));
    if (mounted) _snack(LocaleController.currentL10n.rewriteCopiedHeaders(nonEmpty.length));
  }

  Future<void> _openDynamicAssist() async {
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => RewriteDynamicAssistSheet(
        api: widget.api,
        isRequest: _type == 'replaceRequest',
        ruleUrl: _urlCtrl.text.trim(),
        ruleMethod: _method,
        wildcard: _wildcard,
        getBodyText: () => _bodyCtrl.text,
        onApplyBody: (next, msg) {
          if (!mounted) return;
          setState(() => _bodyCtrl.text = next);
          _snack(msg);
        },
      ),
    );
  }

  Future<void> _openModifyAssist() async {
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => RewriteModifyAssistSheet(
        api: widget.api,
        isRequest: _type == 'modifyRequest',
        ruleUrl: _urlCtrl.text.trim(),
        ruleMethod: _method,
        wildcard: _wildcard,
        getCurrentMods: () => _mods
            .where((m) =>
                !m.isBlank &&
                ((m.scope == 'query' && _modQueryOn) ||
                    (m.scope == 'header' && _modHeadersOn) ||
                    (m.scope == 'body' && _modBodyOn)))
            .toList(),
        onAddOp: (op) {
          if (!mounted) return;
          setState(() {
            if (op.scope == 'query') _modQueryOn = true;
            if (op.scope == 'header') _modHeadersOn = true;
            if (op.scope == 'body') _modBodyOn = true;
            // 移除该部位的空占位项
            _mods.removeWhere((m) => m.scope == op.scope && m.isBlank);
            _mods.add(op);
            _modTab = op.scope;
          });
        },
      ),
    );
  }

  Future<void> _openStatusPicker() async {
    final codes = kRewriteStatusTexts.keys.toList()..sort();
    final picked = await showModalBottomSheet<int>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) => SafeArea(
        child: SizedBox(
          height: 420,
          child: Column(
            children: [
              Padding(
                padding: EdgeInsets.fromLTRB(16, 4, 16, 8),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(AppLocalizations.of(ctx)!.rewritePickHttpStatus,
                      style: TextStyle(
                          fontSize: 15.5, fontWeight: FontWeight.w700)),
                ),
              ),
              const Divider(height: 1),
              Expanded(
                child: ListView.builder(
                  itemCount: codes.length,
                  itemBuilder: (_, i) {
                    final c = codes[i];
                    final sel = _statusCtrl.text.trim() == '$c';
                    return ListTile(
                      dense: true,
                      selected: sel,
                      title: Text('$c  ${kRewriteStatusTexts[c]}',
                          style: const TextStyle(fontFamily: 'monospace')),
                      trailing: sel ? const Icon(Icons.check_rounded) : null,
                      onTap: () => Navigator.pop(ctx, c),
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (picked != null && mounted) {
      setState(() => _statusCtrl.text = '$picked');
    }
  }

  Future<void> _save() async {
    final filterExpr = _useFilter ? _filterCtrl.text.trim() : '';
    final pat = _urlCtrl.text.trim();
    if (_useFilter) {
      if (filterExpr.isEmpty) {
        _snack(LocaleController.currentL10n.rewriteErrNeedFilterOrStd);
        return;
      }
      final err = await widget.api.validateFilter(filterExpr);
      if (!mounted) return;
      if (err != null) {
        setState(() {
          _filterCheckOk = false;
          _filterCheckMsg = err;
        });
        _snack(LocaleController.currentL10n.breakpointErrFilterSyntax(err));
        return;
      }
    } else if (pat.isEmpty) {
      _snack(LocaleController.currentL10n.rewriteErrNeedUrlRule);
      return;
    }

    if (_type == 'redirect' && _redirectToCtrl.text.trim().isEmpty) {
      _snack(LocaleController.currentL10n.rewriteErrNeedRedirectTo);
      return;
    }

    if (_isReplaceType) {
      final side = _type == 'replaceRequest' ? LocaleController.currentL10n.rewriteSideReq : LocaleController.currentL10n.rewriteSideResp;
      if (!_lineOn && !_headersOn && !_bodyOn) {
        _snack(LocaleController.currentL10n.rewriteErrEnableOnePart(side));
        return;
      }
      if (_type == 'replaceResponse' && _lineOn) {
        final code = int.tryParse(_statusCtrl.text.trim());
        if (code == null || code < 100 || code > 599) {
          setState(() => _replaceTab = 'line');
          _snack(LocaleController.currentL10n.rewriteErrStatusRange);
          return;
        }
      }
      if (_bodyOn && _bodyType == 'file' && _bodyCtrl.text.trim().isEmpty) {
        setState(() => _replaceTab = 'body');
        _snack(LocaleController.currentL10n.rewriteErrNeedFilePath);
        return;
      }
      if (_bodyOn && _bodyType == 'dynamic') {
        final err = validateDynamicTemplateJson(
          _bodyCtrl.text,
          isRequest: _type == 'replaceRequest',
        );
        if (err != null) {
          setState(() => _replaceTab = 'body');
          _snack(err);
          return;
        }
      }
    }

    var finalMods = const <RewriteModifyOp>[];
    if (_isModifyType) {
      final vr = validateAndCleanModifyOps(
        allMods: _mods,
        ruleType: _type,
        queryOn: _modQueryOn,
        headersOn: _modHeadersOn,
        bodyOn: _modBodyOn,
      );
      if (!vr.ok) {
        if (vr.errorScope != null) {
          setState(() => _modTab = vr.errorScope!);
        }
        _snack(vr.error ?? LocaleController.currentL10n.rewriteErrCheckMods);
        return;
      }
      finalMods = vr.mods;
    }

    final id = widget.existing?.id ??
        'rw-${DateTime.now().millisecondsSinceEpoch}';
    final defaultTitle = _nameCtrl.text.trim().isNotEmpty
        ? _nameCtrl.text.trim()
        : (filterExpr.isNotEmpty ? filterExpr : pat);

    final kind = (_type == 'redirect' ||
            _type == 'replaceRequest' ||
            _type == 'modifyRequest')
        ? 'request'
        : (_type.isEmpty ? _legacyKind : 'response');

    final serializedHeaders = serializeHeaderRows(_headerRows);

    final rule = RewriteRule(
      id: id,
      name: defaultTitle,
      enabled: widget.existing?.enabled ?? true,
      kind: kind,
      method: _useFilter ? '' : _method,
      urlPattern: _useFilter ? '' : pat,
      matchType: _useFilter ? '' : (_matchType == 'any' ? '' : _matchType),
      wildcardEnabled: _useFilter ? null : _wildcard,
      filter: filterExpr,
      folder: _folder,
      type: _type,
      target: _type.isEmpty ? _legacyTarget : 'body',
      headerName: _type.isEmpty ? _legacyHeaderCtrl.text.trim() : '',
      value: _type.isEmpty ? _legacyValCtrl.text : '',
      op: _type.isEmpty ? _legacyOp : 'set',
      bodyMatch: _type.isEmpty ? _legacyBodyMatchCtrl.text : '',
      bodyReplace: _type.isEmpty ? _legacyBodyReplaceCtrl.text : '',
      redirectTo: _type == 'redirect' ? _redirectToCtrl.text.trim() : '',
      redirectExclude:
          _type == 'redirect' ? _redirectExcludeCtrl.text.trim() : '',
      preserveHost: _type == 'redirect' ? _preserveHost : false,
      reqMethod: _type == 'replaceRequest' ? _reqMethod : '',
      reqPath: _type == 'replaceRequest' ? _reqPathCtrl.text.trim() : '',
      statusValue: _type == 'replaceResponse' ? _statusCtrl.text.trim() : '',
      headersValue: _isReplaceType ? serializedHeaders : '',
      bodyType: _isReplaceType ? _bodyType : '',
      bodyValue:
          _isReplaceType ? (_bodyType == 'empty' ? '' : _bodyCtrl.text) : '',
      statusOn: _isReplaceType ? _lineOn : null,
      queryOn: _type == 'modifyRequest' ? _modQueryOn : null,
      headersOn: _isReplaceType
          ? _headersOn
          : (_isModifyType ? _modHeadersOn : null),
      bodyOn: _isReplaceType
          ? _bodyOn
          : (_isModifyType ? _modBodyOn : null),
      mods: _isModifyType ? finalMods : const [],
      extra: widget.existing?.extra ?? const {},
    );
    Navigator.pop(context, rule);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final accent = theme.colorScheme.primary;

    return Padding(
      padding: EdgeInsets.fromLTRB(
        16,
        0,
        16,
        MediaQuery.of(context).viewInsets.bottom + 20,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              widget.existing == null ? AppLocalizations.of(context)!.rewriteEditorNewTitle : AppLocalizations.of(context)!.rewriteEditorEditTitle,
              style:
                  const TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),

            // 规则名 + 文件夹
            Row(
              children: [
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: _nameCtrl,
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.gatewayRuleNameLabel,
                      hintText: AppLocalizations.of(context)!.rewriteEditorNameHint,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                ),
                if (widget.folders.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _folder,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.gatewayFolderLabel,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: [
                        DropdownMenuItem(value: '', child: Text(AppLocalizations.of(context)!.gatewayRootShort)),
                        ...widget.folders.map((f) => DropdownMenuItem(
                            value: f,
                            child: Text(f, overflow: TextOverflow.ellipsis))),
                      ],
                      onChanged: (v) => setState(() => _folder = v ?? ''),
                    ),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 12),

            // 5 大重写类型选择器
            Text(AppLocalizations.of(context)!.rewriteEditorTypeLabel,
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                ..._typeDefs.map((t) => ChoiceChip(
                      label: Text(t.$2, style: const TextStyle(fontSize: 12)),
                      selected: _type == t.$1,
                      showCheckmark: false,
                      chipAnimationStyle: kQingChipNoJumpAnimation,
                      onSelected: (_) => setState(() {
                        _type = t.$1;
                        if (_type == 'modifyResponse' && _modTab == 'query') {
                          _modTab = 'body';
                        }
                      }),
                    )),
                if (widget.existing != null && widget.existing!.type.isEmpty)
                  ChoiceChip(
                    label: Text(AppLocalizations.of(context)!.rewriteLegacySingleTarget, style: const TextStyle(fontSize: 12)),
                    selected: _type.isEmpty,
                    showCheckmark: false,
                    chipAnimationStyle: kQingChipNoJumpAnimation,
                    onSelected: (_) => setState(() => _type = ''),
                  ),
              ],
            ),
            const SizedBox(height: 12),

            // 匹配条件
            Row(
              children: [
                Text(AppLocalizations.of(context)!.rewriteMatchCondLabel,
                    style:
                        TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700)),
                const Spacer(),
                ChoiceChip(
                  label: Text(AppLocalizations.of(context)!.rewriteMatchStdBtn, style: const TextStyle(fontSize: 11.5)),
                  selected: !_useFilter,
                  showCheckmark: false,
                  chipAnimationStyle: kQingChipNoJumpAnimation,
                  visualDensity: VisualDensity.compact,
                  onSelected: (_) => setState(() => _useFilter = false),
                ),
                const SizedBox(width: 6),
                ChoiceChip(
                  label: Text(AppLocalizations.of(context)!.rewriteMatchAdvBtn, style: const TextStyle(fontSize: 11.5)),
                  selected: _useFilter,
                  showCheckmark: false,
                  chipAnimationStyle: kQingChipNoJumpAnimation,
                  visualDensity: VisualDensity.compact,
                  onSelected: (_) => setState(() => _useFilter = true),
                ),
              ],
            ),
            const SizedBox(height: 8),
            if (!_useFilter) ...[
              Row(
                children: [
                  SizedBox(
                    width: 96,
                    child: DropdownButtonFormField<String>(
                      initialValue: _method,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.captureListMethodLabel,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: _methods
                          .map((m) => DropdownMenuItem(
                              value: m, child: Text(m.isEmpty ? 'ANY' : m)))
                          .toList(),
                      onChanged: (v) => setState(() => _method = v ?? ''),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _matchType,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.breakpointMatchDimLabel,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: [
                        DropdownMenuItem(value: 'any', child: Text(AppLocalizations.of(context)!.breakpointDimAny)),
                        DropdownMenuItem(value: 'url', child: Text(AppLocalizations.of(context)!.breakpointDimUrl)),
                        DropdownMenuItem(value: 'host', child: Text(AppLocalizations.of(context)!.breakpointDimHost)),
                        DropdownMenuItem(value: 'regex', child: Text(AppLocalizations.of(context)!.breakpointDimRegex)),
                      ],
                      onChanged: (v) =>
                          setState(() => _matchType = v ?? 'any'),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _urlCtrl,
                style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.rewriteUrlMatchExpr,
                  hintText: '*api.example.com/v1/*',
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
              ),
              if (_matchType != 'regex')
                SwitchListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Text(AppLocalizations.of(context)!.rewriteWildcardHelp,
                      style: TextStyle(fontSize: 12.5)),
                  value: _wildcard,
                  onChanged: (v) => setState(() => _wildcard = v),
                ),
            ] else ...[
              TextField(
                controller: _filterCtrl,
                minLines: 2,
                maxLines: 4,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: AppLocalizations.of(context)!.breakpointFilterExprLabel,
                  hintText: AppLocalizations.of(context)!.rewriteFilterHint,
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 6),
              Row(
                children: [
                  OutlinedButton.icon(
                    onPressed: _validating ? null : _validateFilterExpr,
                    icon: const Icon(Icons.check_circle_outline, size: 16),
                    label: Text(_validating ? AppLocalizations.of(context)!.breakpointValidating : AppLocalizations.of(context)!.breakpointValidateExpr),
                  ),
                  const SizedBox(width: 8),
                  if (_filterCheckMsg != null)
                    Expanded(
                      child: Text(
                        _filterCheckMsg!,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: _filterCheckOk
                              ? const Color(0xFF16A34A)
                              : const Color(0xFFDC2626),
                        ),
                      ),
                    ),
                ],
              ),
            ],

            const Divider(height: 22),

            // 动态内容表单
            if (_type == 'redirect')
              _buildRedirectSection()
            else if (_type == 'replaceRequest')
              _buildReplaceSection(isRequest: true, accent: accent)
            else if (_type == 'replaceResponse')
              _buildReplaceSection(isRequest: false, accent: accent)
            else if (_isModifyType)
              _buildModifySection(
                  isRequest: _type == 'modifyRequest', accent: accent)
            else
              _buildLegacySection(),

            const SizedBox(height: 18),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: inkOnAccent(accent),
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onPressed: _save,
                child: Text(widget.existing == null ? AppLocalizations.of(context)!.rewriteAddRuleBtn : AppLocalizations.of(context)!.rewriteSaveRuleBtn,
                    style: const TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildRedirectSection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        TextField(
          controller: _redirectToCtrl,
          style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
          decoration: InputDecoration(
            labelText: AppLocalizations.of(context)!.rewriteRedirectToLabel,
            hintText: 'https://staging.example.com/*',
            isDense: true,
            border: OutlineInputBorder(),
          ),
        ),
        const SizedBox(height: 10),
        TextField(
          controller: _redirectExcludeCtrl,
          style: const TextStyle(fontSize: 12.5, fontFamily: 'monospace'),
          decoration: InputDecoration(
            labelText: AppLocalizations.of(context)!.rewriteRedirectExLabel,
            hintText: '*health*',
            isDense: true,
            border: OutlineInputBorder(),
          ),
        ),
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: Text(AppLocalizations.of(context)!.rewritePreserveHost,
              style: TextStyle(fontSize: 12.5)),
          value: _preserveHost,
          onChanged: (v) => setState(() => _preserveHost = v),
        ),
      ],
    );
  }

  Widget _partTabChip({
    required String label,
    required bool selected,
    required bool activeDot,
    int? badgeCount,
    required VoidCallback onTap,
  }) {
    return ChoiceChip(
      avatar: activeDot
          ? const Icon(Icons.circle, size: 8, color: Color(0xFF16A34A))
          : null,
      label: Text(
        badgeCount != null && badgeCount > 0 ? '$label ($badgeCount)' : label,
        style: const TextStyle(fontSize: 12),
      ),
      selected: selected,
      showCheckmark: false,
      chipAnimationStyle: kQingChipNoJumpAnimation,
      visualDensity: VisualDensity.compact,
      onSelected: (_) => onTap(),
    );
  }

  Widget _buildReplaceSection(
      {required bool isRequest, required Color accent}) {
    final side = isRequest ? AppLocalizations.of(context)!.rewriteSideReq : AppLocalizations.of(context)!.rewriteSideResp;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 6,
          children: [
            _partTabChip(
              label: AppLocalizations.of(context)!.rewritePartLine(side),
              selected: _replaceTab == 'line',
              activeDot: _lineOn,
              onTap: () => setState(() => _replaceTab = 'line'),
            ),
            _partTabChip(
              label: AppLocalizations.of(context)!.rewritePartHeaders(side),
              selected: _replaceTab == 'header',
              activeDot: _headersOn,
              onTap: () => setState(() => _replaceTab = 'header'),
            ),
            _partTabChip(
              label: AppLocalizations.of(context)!.rewritePartBody(side),
              selected: _replaceTab == 'body',
              activeDot: _bodyOn,
              onTap: () => setState(() => _replaceTab = 'body'),
            ),
          ],
        ),
        const SizedBox(height: 8),

        if (_replaceTab == 'line') ...[
          SwitchListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            title: Text(AppLocalizations.of(context)!.rewriteEnableReplaceLine(side),
                style: const TextStyle(
                    fontSize: 13.5, fontWeight: FontWeight.w700)),
            value: _lineOn,
            onChanged: (v) => setState(() => _lineOn = v),
          ),
          if (_lineOn) ...[
            if (isRequest)
              Row(
                children: [
                  SizedBox(
                    width: 96,
                    child: DropdownButtonFormField<String>(
                      initialValue:
                          _methods.contains(_reqMethod) ? _reqMethod : '',
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteNewMethod,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      items: _methods
                          .map((m) => DropdownMenuItem(
                              value: m, child: Text(m.isEmpty ? AppLocalizations.of(context)!.rewriteKeep : m)))
                          .toList(),
                      onChanged: (v) => setState(() => _reqMethod = v ?? ''),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _reqPathCtrl,
                      style: const TextStyle(
                          fontSize: 12.5, fontFamily: 'monospace'),
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteNewPath,
                        hintText: '/api/v2/test?debug=1',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                ],
              )
            else ...[
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _statusCtrl,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteRespStatusRange,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  OutlinedButton(
                    onPressed: _openStatusPicker,
                    child: Text(AppLocalizations.of(context)!.rewriteAllStatusCodes),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              Wrap(
                spacing: 6,
                runSpacing: 4,
                children: [
                  '200',
                  '204',
                  '302',
                  '400',
                  '401',
                  '403',
                  '404',
                  '500',
                  '502'
                ]
                    .map((c) => ActionChip(
                          label:
                              Text(c, style: const TextStyle(fontSize: 11.5)),
                          visualDensity: VisualDensity.compact,
                          onPressed: () =>
                              setState(() => _statusCtrl.text = c),
                        ))
                    .toList(),
              ),
            ],
          ],
        ] else if (_replaceTab == 'header') ...[
          SwitchListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            title: Text(AppLocalizations.of(context)!.rewriteEnableReplaceHeaders(side),
                style: const TextStyle(
                    fontSize: 13.5, fontWeight: FontWeight.w700)),
            value: _headersOn,
            onChanged: (v) => setState(() {
              _headersOn = v;
              if (_headersOn && _headerRows.isEmpty) {
                _headerRows.add(RewriteHeaderRow());
              }
            }),
          ),
          if (_headersOn) ...[
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                FilledButton.tonalIcon(
                  style: FilledButton.styleFrom(
                      visualDensity: VisualDensity.compact),
                  onPressed: () =>
                      setState(() => _headerRows.add(RewriteHeaderRow())),
                  icon: const Icon(Icons.add_rounded, size: 16),
                  label: Text(AppLocalizations.of(context)!.rewriteAddSideHeader(side), style: const TextStyle(fontSize: 12)),
                ),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                      visualDensity: VisualDensity.compact),
                  onPressed: _pasteHeadersFromClipboard,
                  icon: const Icon(Icons.content_paste_rounded, size: 15),
                  label: Text(AppLocalizations.of(context)!.rewritePaste, style: const TextStyle(fontSize: 12)),
                ),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                      visualDensity: VisualDensity.compact),
                  onPressed: _copyHeadersToClipboard,
                  icon: const Icon(Icons.copy_rounded, size: 15),
                  label: Text(AppLocalizations.of(context)!.commonCopy, style: const TextStyle(fontSize: 12)),
                ),
              ],
            ),
            const SizedBox(height: 8),
            if (_headerRows.isEmpty)
              Text(
                AppLocalizations.of(context)!.rewriteEmptyHeadersWarn(side),
                style: TextStyle(
                  fontSize: 12,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              )
            else
              ...List.generate(_headerRows.length, (i) {
                final row = _headerRows[i];
                return Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Row(
                    children: [
                      Expanded(
                        flex: 2,
                        child: TextFormField(
                          key: ValueKey('hdr_k_${i}_${row.hashCode}'),
                          initialValue: row.name,
                          onChanged: (v) => row.name = v,
                          style: const TextStyle(
                              fontSize: 12, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            labelText: AppLocalizations.of(context)!.rewriteHeaderName,
                            isDense: true,
                            border: OutlineInputBorder(),
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        flex: 3,
                        child: TextFormField(
                          key: ValueKey('hdr_v_${i}_${row.hashCode}'),
                          initialValue: row.value,
                          onChanged: (v) => row.value = v,
                          style: const TextStyle(
                              fontSize: 12, fontFamily: 'monospace'),
                          decoration: InputDecoration(
                            labelText: AppLocalizations.of(context)!.rewriteHeaderValue,
                            isDense: true,
                            border: OutlineInputBorder(),
                          ),
                        ),
                      ),
                      IconButton(
                        tooltip: AppLocalizations.of(context)!.breakpointDeleteRowTip,
                        icon: const Icon(Icons.close_rounded, size: 18),
                        onPressed: () =>
                            setState(() => _headerRows.removeAt(i)),
                      ),
                    ],
                  ),
                );
              }),
          ],
        ] else ...[
          SwitchListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            title: Text(AppLocalizations.of(context)!.rewriteEnableReplaceBody(side),
                style: const TextStyle(
                    fontSize: 13.5, fontWeight: FontWeight.w700)),
            value: _bodyOn,
            onChanged: (v) => setState(() => _bodyOn = v),
          ),
          if (_bodyOn) ...[
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: _bodyTypeOpts.map((opt) {
                final label = opt.$1 == 'dynamic'
                    ? (isRequest ? AppLocalizations.of(context)!.rewriteDynSideReq : AppLocalizations.of(context)!.rewriteDynSideResp)
                    : opt.$2;
                return ChoiceChip(
                  label: Text(label, style: const TextStyle(fontSize: 12)),
                  visualDensity: VisualDensity.compact,
                  selected: _bodyType == opt.$1,
                  showCheckmark: false,
                  chipAnimationStyle: kQingChipNoJumpAnimation,
                  onSelected: (_) => setState(() => _bodyType = opt.$1),
                );
              }).toList(),
            ),
            const SizedBox(height: 8),
            if (_bodyType == 'empty')
              Text(
                AppLocalizations.of(context)!.rewriteEmptyBodyWarn(side),
                style: TextStyle(
                  fontSize: 12,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              )
            else if (_bodyType == 'file') ...[
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _bodyCtrl,
                      style: const TextStyle(
                          fontSize: 12, fontFamily: 'monospace'),
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteLocalFileLabel,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.tonalIcon(
                    onPressed: _uploading ? null : _pickAndUploadBodyFile,
                    icon: _uploading
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.upload_file_rounded, size: 17),
                    label: Text(AppLocalizations.of(context)!.rewritePickFileBtn),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Text(
                AppLocalizations.of(context)!.rewriteCollabUploadTip,
                style: TextStyle(
                  fontSize: 11.5,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ] else ...[
              if (_bodyType == 'dynamic') ...[
                Row(
                  children: [
                    FilledButton.tonalIcon(
                      style: FilledButton.styleFrom(
                          visualDensity: VisualDensity.compact),
                      onPressed: _openDynamicAssist,
                      icon: const Icon(Icons.auto_fix_high_rounded, size: 16),
                      label:
                          Text(AppLocalizations.of(context)!.rewriteVarHelperBtn, style: const TextStyle(fontSize: 12)),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        AppLocalizations.of(context)!.rewriteDynTplHint,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Text(
                  AppLocalizations.of(context)!.rewriteDynVarsSupported,
                  style: TextStyle(
                    fontSize: 11,
                    color: accent,
                    height: 1.35,
                  ),
                ),
                const SizedBox(height: 6),
              ],
              TextField(
                controller: _bodyCtrl,
                minLines: 4,
                maxLines: 10,
                style: const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                decoration: InputDecoration(
                  labelText: _bodyType == 'dynamic'
                      ? (isRequest ? AppLocalizations.of(context)!.rewriteDynReqTplLabel : AppLocalizations.of(context)!.rewriteDynRespTplLabel)
                      : AppLocalizations.of(context)!.rewriteSideBodyContentLabel(side),
                  hintText: _bodyType == 'dynamic'
                      ? '{"code":0,"success":{{req.data.waybill_no | list}}}'
                      : '{"code":0,"msg":"mock ok"}',
                  border: const OutlineInputBorder(),
                ),
              ),
            ],
          ],
        ],
      ],
    );
  }

  bool _modScopeOn(String scope) => switch (scope) {
        'query' => _modQueryOn,
        'header' => _modHeadersOn,
        'body' => _modBodyOn,
        _ => false,
      };

  void _setModScopeOn(String scope, bool on) {
    setState(() {
      if (scope == 'query') _modQueryOn = on;
      if (scope == 'header') _modHeadersOn = on;
      if (scope == 'body') _modBodyOn = on;
      if (on && !_mods.any((m) => m.scope == scope)) {
        _mods.add(RewriteModifyOp.blankForScope(scope));
      }
    });
  }

  int _modActiveCount(String scope) => _mods
      .where((m) => m.scope == scope && m.enabled && !m.isBlank)
      .length;

  Widget _buildModifySection(
      {required bool isRequest, required Color accent}) {
    final side = isRequest ? AppLocalizations.of(context)!.rewriteSideReq : AppLocalizations.of(context)!.rewriteSideResp;
    final tabs = isRequest
        ? [('query', AppLocalizations.of(context)!.rewriteModifyAssistScopeParam), ('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeReqBody)]
        : [('header', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespHeader), ('body', AppLocalizations.of(context)!.rewriteModifyAssistScopeRespBody)];
    if (!tabs.any((t) => t.$1 == _modTab)) {
      _modTab = tabs.first.$1;
    }

    final scopeOn = _modScopeOn(_modTab);
    final scopedEntries = <(int, RewriteModifyOp)>[];
    for (var i = 0; i < _mods.length; i++) {
      if (_mods[i].scope == _modTab) {
        scopedEntries.add((i, _mods[i]));
      }
    }

    void swapInScope(int posA, int posB) {
      if (posA < 0 ||
          posB < 0 ||
          posA >= scopedEntries.length ||
          posB >= scopedEntries.length) {
        return;
      }
      final giA = scopedEntries[posA].$1;
      final giB = scopedEntries[posB].$1;
      setState(() {
        final tmp = _mods[giA];
        _mods[giA] = _mods[giB];
        _mods[giB] = tmp;
      });
    }

    final scopeTitle = switch (_modTab) {
      'query' => AppLocalizations.of(context)!.rewriteUrlQueryParams,
      'header' => AppLocalizations.of(context)!.rewritePartHeaders(side),
      _ => AppLocalizations.of(context)!.rewritePartBody(side),
    };

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: Wrap(
                spacing: 6,
                children: tabs
                    .map((t) => _partTabChip(
                          label: t.$2,
                          selected: _modTab == t.$1,
                          activeDot: _modScopeOn(t.$1),
                          badgeCount:
                              _modScopeOn(t.$1) ? _modActiveCount(t.$1) : 0,
                          onTap: () => setState(() => _modTab = t.$1),
                        ))
                    .toList(),
              ),
            ),
            FilledButton.tonalIcon(
              style: FilledButton.styleFrom(
                visualDensity: VisualDensity.compact,
              ),
              onPressed: _openModifyAssist,
              icon: const Icon(Icons.tune_rounded, size: 16),
              label: Text(AppLocalizations.of(context)!.rewriteModHelperBtn, style: const TextStyle(fontSize: 12)),
            ),
          ],
        ),
        const SizedBox(height: 6),
        SwitchListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          title: Text(AppLocalizations.of(context)!.rewriteEnableModScope(scopeTitle),
              style:
                  const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700)),
          value: scopeOn,
          onChanged: (v) => _setModScopeOn(_modTab, v),
        ),

        if (!scopeOn)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Text(
              AppLocalizations.of(context)!.rewriteModScopeDisabledHint,
              style: TextStyle(
                fontSize: 12,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          )
        else ...[
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: _modTab == 'body'
                ? [
                    FilledButton.tonalIcon(
                      style: FilledButton.styleFrom(
                          visualDensity: VisualDensity.compact),
                      onPressed: () => setState(() => _mods.add(
                          RewriteModifyOp.blankForScope('body',
                              action: 'jsonSet'))),
                      icon: const Icon(Icons.data_object_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.rewriteAddJsonField,
                          style: TextStyle(fontSize: 12)),
                    ),
                    if (_type == 'modifyRequest') ...[
                      FilledButton.tonalIcon(
                        style: FilledButton.styleFrom(
                            visualDensity: VisualDensity.compact),
                        onPressed: () => setState(() => _mods.add(
                            RewriteModifyOp.blankForScope('body',
                                action: 'formSet'))),
                        icon: const Icon(Icons.view_list_rounded, size: 16),
                        label: Text(AppLocalizations.of(context)!.rewriteAddFormField,
                            style: TextStyle(fontSize: 12)),
                      ),
                      FilledButton.tonalIcon(
                        style: FilledButton.styleFrom(
                            visualDensity: VisualDensity.compact),
                        onPressed: () => setState(() => _mods.add(
                            RewriteModifyOp.blankForScope('body',
                                action: 'formJsonSet'))),
                        icon: const Icon(Icons.schema_outlined, size: 16),
                        label: Text(AppLocalizations.of(context)!.flowDetailEmbeddedJson,
                            style: TextStyle(fontSize: 12)),
                      ),
                    ],
                    FilledButton.tonalIcon(
                      style: FilledButton.styleFrom(
                          visualDensity: VisualDensity.compact),
                      onPressed: () => setState(() => _mods.add(
                          RewriteModifyOp.blankForScope('body',
                              action: 'textReplace'))),
                      icon: const Icon(Icons.find_replace_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.rewriteAddTextReplace,
                          style: TextStyle(fontSize: 12)),
                    ),
                  ]
                : [
                    FilledButton.tonalIcon(
                      style: FilledButton.styleFrom(
                          visualDensity: VisualDensity.compact),
                      onPressed: () => setState(() => _mods.add(
                          RewriteModifyOp.blankForScope(_modTab,
                              action: 'set'))),
                      icon: const Icon(Icons.add_rounded, size: 16),
                      label: Text(AppLocalizations.of(context)!.rewriteAddScopeItem(scopeTitle),
                          style: const TextStyle(fontSize: 12)),
                    ),
                  ],
          ),
          const SizedBox(height: 8),
          if (scopedEntries.isEmpty)
            Text(
              AppLocalizations.of(context)!.rewriteNoModItemsHint(scopeTitle),
              style: TextStyle(
                fontSize: 12,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            )
          else
            ...List.generate(scopedEntries.length, (pos) {
              final gi = scopedEntries[pos].$1;
              final op = scopedEntries[pos].$2;
              return _buildModifyOpCard(
                op: op,
                globalIndex: gi,
                posInScope: pos,
                scopeLen: scopedEntries.length,
                onMoveUp: pos > 0 ? () => swapInScope(pos, pos - 1) : null,
                onMoveDown: pos < scopedEntries.length - 1
                    ? () => swapInScope(pos, pos + 1)
                    : null,
                onDup: () => setState(() => _mods.insert(gi + 1, op.copy())),
                onDel: () => setState(() => _mods.removeAt(gi)),
              );
            }),
        ],
      ],
    );
  }

  Widget _buildModifyOpCard({
    required RewriteModifyOp op,
    required int globalIndex,
    required int posInScope,
    required int scopeLen,
    VoidCallback? onMoveUp,
    VoidCallback? onMoveDown,
    required VoidCallback onDup,
    required VoidCallback onDel,
  }) {
    final isBody = op.scope == 'body';
    final isReqRule = _type == 'modifyRequest';
    final actionOpts = isBody
        ? (isReqRule
            ? [
                ('jsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActJsonSet),
                ('jsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActJsonRemove),
                ('formSet', AppLocalizations.of(context)!.rewriteModifyAssistActFormSet),
                ('formReplace', AppLocalizations.of(context)!.rewriteModifyAssistActFormReplace),
                ('formRemove', AppLocalizations.of(context)!.rewriteModifyAssistActFormRemove),
                ('formJsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActFormJsonSet),
                ('formJsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActFormJsonRemove),
                ('textReplace', AppLocalizations.of(context)!.rewriteModifyAssistActTextReplace),
              ]
            : [
                ('jsonSet', AppLocalizations.of(context)!.rewriteModifyAssistActJsonSet),
                ('jsonRemove', AppLocalizations.of(context)!.rewriteModifyAssistActJsonRemove),
                ('textReplace', AppLocalizations.of(context)!.rewriteModifyAssistActTextReplace),
              ])
        : [
            ('set', AppLocalizations.of(context)!.rewriteActSetOverwrite),
            ('replace', AppLocalizations.of(context)!.rewriteModifyAssistActReplace),
            ('remove', AppLocalizations.of(context)!.rewriteModifyAssistActRemove),
          ];
    final validAct = actionOpts.any((a) => a.$1 == op.action)
        ? op.action
        : actionOpts.first.$1;

    return Card(
      key: ObjectKey(op),
      margin: const EdgeInsets.only(bottom: 10),
      child: Opacity(
        opacity: op.enabled ? 1.0 : 0.55,
        child: Padding(
          padding: const EdgeInsets.all(10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Checkbox(
                    visualDensity: VisualDensity.compact,
                    value: op.enabled,
                    onChanged: (v) => setState(() => op.enabled = v ?? true),
                  ),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: validAct,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        isDense: true,
                        border: OutlineInputBorder(),
                        contentPadding:
                            EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                      ),
                      items: actionOpts
                          .map((k) =>
                              DropdownMenuItem(value: k.$1, child: Text(k.$2)))
                          .toList(),
                      onChanged: (v) {
                        if (v == null) return;
                        setState(() {
                          op.action = v;
                          if ((v == 'jsonSet' || v == 'formJsonSet') &&
                              op.valueType.isEmpty) {
                            op.valueType = 'string';
                          }
                        });
                      },
                    ),
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.gatewayMoveUpTip,
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(Icons.arrow_upward_rounded, size: 17),
                    onPressed: onMoveUp,
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.rewriteMoveDownTip,
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(Icons.arrow_downward_rounded, size: 17),
                    onPressed: onMoveDown,
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.rewriteDupRowTip,
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(Icons.copy_rounded, size: 16),
                    onPressed: onDup,
                  ),
                  IconButton(
                    tooltip: AppLocalizations.of(context)!.rewriteDeleteOpTip,
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(Icons.delete_outline_rounded, size: 18),
                    onPressed: onDel,
                  ),
                ],
              ),
              const SizedBox(height: 8),

              if (isBody) ...[
                if (op.action == 'jsonSet' || op.action == 'formJsonSet') ...[
                  if (op.action == 'formJsonSet') ...[
                    TextFormField(
                      key: ValueKey('m_fld_${globalIndex}_${op.hashCode}'),
                      initialValue: op.field,
                      onChanged: (v) => op.field = v,
                      style: const TextStyle(
                        fontSize: 12,
                        fontFamily: 'monospace',
                      ),
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteOuterFormHintFull,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 8),
                  ],
                  TextFormField(
                    key: ValueKey('m_k_${globalIndex}_${op.action}_${op.hashCode}'),
                    initialValue: op.key,
                    onChanged: (v) => op.key = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: op.action == 'formJsonSet'
                          ? AppLocalizations.of(context)!.rewriteModifyAssistLblFormJsonPath
                          : AppLocalizations.of(context)!.rewriteJsonPathHintFull,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      SizedBox(
                        width: 104,
                        child: DropdownButtonFormField<String>(
                          initialValue: const [
                            'string',
                            'number',
                            'boolean',
                            'null',
                            'json'
                          ].contains(op.valueType)
                              ? op.valueType
                              : 'string',
                          isExpanded: true,
                          decoration: InputDecoration(
                            labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblValueType,
                            isDense: true,
                            border: OutlineInputBorder(),
                          ),
                          items: [
                            DropdownMenuItem(value: 'string', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeString)),
                            DropdownMenuItem(value: 'number', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeNumber)),
                            DropdownMenuItem(value: 'boolean', child: Text(AppLocalizations.of(context)!.rewriteModifyAssistTypeBool)),
                            DropdownMenuItem(value: 'null', child: Text('null')),
                            DropdownMenuItem(value: 'json', child: Text('JSON')),
                          ],
                          onChanged: (v) {
                            if (v == null) return;
                            setState(() {
                              op.valueType = v;
                              if (v == 'boolean' &&
                                  op.value != 'true' &&
                                  op.value != 'false') {
                                op.value = 'true';
                              }
                            });
                          },
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: op.valueType == 'boolean'
                            ? DropdownButtonFormField<String>(
                                initialValue:
                                    op.value.toLowerCase() == 'false'
                                        ? 'false'
                                        : 'true',
                                decoration: InputDecoration(
                                  labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblTargetVal,
                                  isDense: true,
                                  border: OutlineInputBorder(),
                                ),
                                items: const [
                                  DropdownMenuItem(
                                      value: 'true', child: Text('true')),
                                  DropdownMenuItem(
                                      value: 'false', child: Text('false')),
                                ],
                                onChanged: (v) =>
                                    setState(() => op.value = v ?? 'true'),
                              )
                            : TextFormField(
                                key: ValueKey(
                                    'm_v_${globalIndex}_${op.valueType}_${op.hashCode}'),
                                initialValue:
                                    op.valueType == 'null' ? 'null' : op.value,
                                enabled: op.valueType != 'null',
                                minLines: 1,
                                maxLines: op.valueType == 'json' ? 4 : 2,
                                onChanged: (v) => op.value = v,
                                style: const TextStyle(
                                    fontSize: 12, fontFamily: 'monospace'),
                                decoration: InputDecoration(
                                  labelText: switch (op.valueType) {
                                    'null' => AppLocalizations.of(context)!.rewriteModifyAssistLblNullFixed,
                                    'number' => AppLocalizations.of(context)!.rewriteNumHint,
                                    'json' => AppLocalizations.of(context)!.rewriteValidJsonHint,
                                    _ => AppLocalizations.of(context)!.rewriteTargetStrHint,
                                  },
                                  isDense: true,
                                  border: const OutlineInputBorder(),
                                ),
                              ),
                      ),
                    ],
                  ),
                  CheckboxListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    value: op.createMissing,
                    title: Text(AppLocalizations.of(context)!.rewriteCreateMissingShort,
                        style: TextStyle(fontSize: 12)),
                    onChanged: (v) =>
                        setState(() => op.createMissing = v ?? true),
                  ),
                ] else if (op.action == 'jsonRemove' ||
                    op.action == 'formJsonRemove') ...[
                  if (op.action == 'formJsonRemove') ...[
                    TextFormField(
                      key: ValueKey('m_fldr_${globalIndex}_${op.hashCode}'),
                      initialValue: op.field,
                      onChanged: (v) => op.field = v,
                      style: const TextStyle(
                        fontSize: 12,
                        fontFamily: 'monospace',
                      ),
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblOuterForm,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 8),
                  ],
                  TextFormField(
                    key: ValueKey('m_kr_${globalIndex}_${op.hashCode}'),
                    initialValue: op.key,
                    onChanged: (v) => op.key = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteJsonPathDelHint,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                ] else if (op.action == 'formSet' ||
                    op.action == 'formRemove') ...[
                  TextFormField(
                    key: ValueKey('m_fk_${globalIndex}_${op.action}_${op.hashCode}'),
                    initialValue: op.key,
                    onChanged: (v) => op.key = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteFormFieldUrlEnc,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('m_fv_${globalIndex}_${op.action}_${op.hashCode}'),
                    initialValue: op.value,
                    minLines: 1,
                    maxLines: 3,
                    onChanged: (v) => op.value = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: op.action == 'formRemove'
                          ? AppLocalizations.of(context)!.rewriteFormDelCond
                          : AppLocalizations.of(context)!.rewriteFormSetHint,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                ] else ...[
                  if (op.action == 'formReplace') ...[
                    TextFormField(
                      key: ValueKey('m_frk_${globalIndex}_${op.hashCode}'),
                      initialValue: op.key,
                      onChanged: (v) => op.key = v,
                      style: const TextStyle(
                        fontSize: 12,
                        fontFamily: 'monospace',
                      ),
                      decoration: InputDecoration(
                        labelText: AppLocalizations.of(context)!.rewriteTargetFormReq,
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 8),
                  ],
                  TextFormField(
                    key: ValueKey('m_pat_${globalIndex}_${op.hashCode}'),
                    initialValue: op.pattern,
                    minLines: 1,
                    maxLines: 4,
                    onChanged: (v) => op.pattern = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteFindRegexMultiline,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('m_rep_${globalIndex}_${op.hashCode}'),
                    initialValue: op.replace,
                    minLines: 1,
                    maxLines: 4,
                    onChanged: (v) => op.replace = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteReplaceEmptyDel,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 8,
                    children: [
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.captureListMatchRegex,
                            style: TextStyle(fontSize: 11.5)),
                        visualDensity: VisualDensity.compact,
                        selected: op.regex,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        onSelected: (v) => setState(() => op.regex = v),
                      ),
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.captureListCaseSensitive,
                            style: TextStyle(fontSize: 11.5)),
                        visualDensity: VisualDensity.compact,
                        selected: op.caseSensitive,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        onSelected: (v) => setState(() => op.caseSensitive = v),
                      ),
                    ],
                  ),
                ],
              ] else ...[
                // Query / Header 修改项
                if (op.action == 'set' || op.action == 'remove') ...[
                  TextFormField(
                    key: ValueKey('m_kvk_${globalIndex}_${op.action}_${op.hashCode}'),
                    initialValue: op.key,
                    onChanged: (v) => op.key = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: op.scope == 'query'
                          ? AppLocalizations.of(context)!.rewriteParamEx
                          : AppLocalizations.of(context)!.rewriteHeaderEx,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('m_kvv_${globalIndex}_${op.action}_${op.hashCode}'),
                    initialValue: op.value,
                    onChanged: (v) => op.value = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: op.action == 'remove'
                          ? AppLocalizations.of(context)!.rewriteModifyAssistLblRemoveCond
                          : AppLocalizations.of(context)!.rewriteModifyAssistLblSetValHint,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                ] else ...[
                  TextFormField(
                    key: ValueKey('m_kvrk_${globalIndex}_${op.hashCode}'),
                    initialValue: op.key,
                    onChanged: (v) => op.key = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: op.scope == 'query'
                          ? AppLocalizations.of(context)!.rewriteParamAllOpt
                          : AppLocalizations.of(context)!.rewriteModifyAssistLblHeaderReq,
                      isDense: true,
                      border: const OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('m_kvrp_${globalIndex}_${op.hashCode}'),
                    initialValue: op.pattern,
                    onChanged: (v) => op.pattern = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteMatchTextRegex,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    key: ValueKey('m_kvrr_${globalIndex}_${op.hashCode}'),
                    initialValue: op.replace,
                    onChanged: (v) => op.replace = v,
                    style:
                        const TextStyle(fontSize: 12, fontFamily: 'monospace'),
                    decoration: InputDecoration(
                      labelText: AppLocalizations.of(context)!.rewriteModifyAssistLblReplaceWith,
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 8,
                    children: [
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.captureListMatchRegex,
                            style: TextStyle(fontSize: 11.5)),
                        visualDensity: VisualDensity.compact,
                        selected: op.regex,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        onSelected: (v) => setState(() => op.regex = v),
                      ),
                      FilterChip(
                        label: Text(AppLocalizations.of(context)!.captureListCaseSensitive,
                            style: TextStyle(fontSize: 11.5)),
                        visualDensity: VisualDensity.compact,
                        selected: op.caseSensitive,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        onSelected: (v) => setState(() => op.caseSensitive = v),
                      ),
                    ],
                  ),
                ],
              ],
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildLegacySection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          children: [
            ChoiceChip(
              label: Text(AppLocalizations.of(context)!.rewriteTypeModifyResp),
              selected: _legacyKind == 'response',
              showCheckmark: false,
              chipAnimationStyle: kQingChipNoJumpAnimation,
              onSelected: (_) => setState(() => _legacyKind = 'response'),
            ),
            ChoiceChip(
              label: Text(AppLocalizations.of(context)!.rewriteTypeModifyReq),
              selected: _legacyKind == 'request',
              showCheckmark: false,
              chipAnimationStyle: kQingChipNoJumpAnimation,
              onSelected: (_) => setState(() => _legacyKind = 'request'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          children: [
            ChoiceChip(
              label: Text(AppLocalizations.of(context)!.rewriteLegacyBody),
              selected: _legacyTarget == 'body',
              showCheckmark: false,
              chipAnimationStyle: kQingChipNoJumpAnimation,
              onSelected: (_) => setState(() => _legacyTarget = 'body'),
            ),
            ChoiceChip(
              label: Text(AppLocalizations.of(context)!.rewriteLegacyHeader),
              selected: _legacyTarget == 'header',
              showCheckmark: false,
              chipAnimationStyle: kQingChipNoJumpAnimation,
              onSelected: (_) => setState(() => _legacyTarget = 'header'),
            ),
            if (_legacyKind == 'response')
              ChoiceChip(
                label: Text(AppLocalizations.of(context)!.rewriteLegacyStatus),
                selected: _legacyTarget == 'status',
                showCheckmark: false,
                chipAnimationStyle: kQingChipNoJumpAnimation,
                onSelected: (_) => setState(() => _legacyTarget = 'status'),
              ),
            if (_legacyKind == 'request')
              ChoiceChip(
                label: Text(AppLocalizations.of(context)!.rewriteLegacyRedirect),
                selected: _legacyTarget == 'url',
                showCheckmark: false,
                chipAnimationStyle: kQingChipNoJumpAnimation,
                onSelected: (_) => setState(() => _legacyTarget = 'url'),
              ),
          ],
        ),
        const SizedBox(height: 10),
        if (_legacyTarget == 'header') ...[
          Row(
            children: [
              DropdownButton<String>(
                value: _legacyOp == 'remove' ? 'remove' : 'set',
                items: [
                  DropdownMenuItem(value: 'set', child: Text(AppLocalizations.of(context)!.rewriteLegacySetOverwrite)),
                  DropdownMenuItem(value: 'remove', child: Text(AppLocalizations.of(context)!.rewriteLegacyRemoveHeader)),
                ],
                onChanged: (v) => setState(() => _legacyOp = v ?? 'set'),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TextField(
                  controller: _legacyHeaderCtrl,
                  decoration: InputDecoration(
                    labelText: AppLocalizations.of(context)!.rewriteHeaderName,
                    isDense: true,
                    border: OutlineInputBorder(),
                  ),
                ),
              ),
            ],
          ),
          if (_legacyOp != 'remove') ...[
            const SizedBox(height: 8),
            TextField(
              controller: _legacyValCtrl,
              decoration: InputDecoration(
                labelText: AppLocalizations.of(context)!.rewriteHeaderValue,
                isDense: true,
                border: OutlineInputBorder(),
              ),
            ),
          ],
        ] else if (_legacyTarget == 'body') ...[
          TextField(
            controller: _legacyBodyMatchCtrl,
            decoration: InputDecoration(
              labelText: AppLocalizations.of(context)!.rewriteLegacyFindOverwrite,
              isDense: true,
              border: OutlineInputBorder(),
            ),
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _legacyBodyReplaceCtrl,
            minLines: 2,
            maxLines: 5,
            decoration: InputDecoration(
              labelText: AppLocalizations.of(context)!.rewriteLegacyReplaceWith,
              border: OutlineInputBorder(),
            ),
          ),
        ] else
          TextField(
            controller: _legacyValCtrl,
            decoration: InputDecoration(
              labelText: _legacyTarget == 'status' ? AppLocalizations.of(context)!.rewriteLegacyTargetStatus : AppLocalizations.of(context)!.rewriteLegacyTargetUrl,
              isDense: true,
              border: const OutlineInputBorder(),
            ),
          ),
      ],
    );
  }
}
