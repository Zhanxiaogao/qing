import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../core/kernel_api_ext.dart';
import '../core/native_bridge.dart';
import '../state/capture_controller.dart';
import '../theme/qing_theme.dart';
import 'qing_ui_kit.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

String formatHistoryRetentionLabel(int days) {
  if (days <= 0) return LocaleController.currentL10n.historyStorageKeepForever;
  return LocaleController.currentL10n.historyStorageKeepDays(days);
}

String friendlyStorageLocationLabel(
  String effectiveRoot, {
  String internalDir = '',
  String externalDir = '',
}) {
  final root = effectiveRoot.trim();
  if (root.isEmpty) return LocaleController.currentL10n.historyStorageDirInternalDefault;
  String norm(String p) => p.trim().replaceAll('\\', '/').replaceAll(RegExp(r'/+$'), '');
  final nr = norm(root);
  final ni = norm(internalDir);
  final ne = norm(externalDir);
  if (ni.isNotEmpty && nr == ni) return LocaleController.currentL10n.historyStorageDirInternalDefault;
  if (ne.isNotEmpty && nr == ne) return LocaleController.currentL10n.historyStorageDirExternalApp;
  if (nr.endsWith('/files/qing_core')) return LocaleController.currentL10n.historyStorageDirInternalDefault;
  if (nr.contains('/Android/data/') && nr.contains('/files')) {
    return LocaleController.currentL10n.historyStorageDirExternalApp;
  }
  return LocaleController.currentL10n.historyStorageDirCustom;
}

/// 判断给定路径是否位于应用自有目录（无需「所有文件访问权限」即可直接读写）。
bool isAppOwnedStoragePath(
  String path, {
  String internalDir = '',
  String externalDir = '',
}) {
  final raw = path.trim();
  if (raw.isEmpty) return true;
  String norm(String p) => p.trim().replaceAll('\\', '/').replaceAll(RegExp(r'/+$'), '');
  final np = norm(raw);
  final ni = norm(internalDir);
  final ne = norm(externalDir);
  if (ni.isNotEmpty && (np == ni || np.startsWith('$ni/'))) return true;
  if (ne.isNotEmpty && (np == ne || np.startsWith('$ne/'))) return true;
  if (np.endsWith('/files/qing_core') || np.contains('/files/qing_core/')) {
    return true;
  }
  if (np.contains('/Android/data/com.qing.proxy/files')) return true;
  return false;
}

/// 在跳转到系统「所有文件访问权限」设置前展示简洁说明。
Future<bool> showAllFilesAccessExplainDialog(BuildContext context) async {
  final ok = await showDialog<bool>(
    context: context,
    builder: (ctx) {
      final theme = Theme.of(ctx);
      return AlertDialog(
        title: Text(
          AppLocalizations.of(ctx)!.historyStoragePermAllFilesTitle,
          style: TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
        ),
        content: Text(
          AppLocalizations.of(ctx)!.historyStoragePermAllFilesBody,
          style: TextStyle(
            fontSize: 13.2,
            height: 1.45,
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(AppLocalizations.of(ctx)!.historyStoragePermNotNow),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(
              AppLocalizations.of(ctx)!.historyStoragePermGoGrant,
              style: TextStyle(fontWeight: FontWeight.w700),
            ),
          ),
        ],
      );
    },
  );
  return ok == true;
}

/// 当共享目录权限失效时，确认仅切回默认目录配置而不搬迁或删除原目录数据。
Future<bool> showResetDefaultWithoutMigrationDialog(
  BuildContext context, {
  String? targetLabel,
}) async {
  final ok = await showDialog<bool>(
    context: context,
    builder: (ctx) {
      final theme = Theme.of(ctx);
      return AlertDialog(
        title: Text(
          AppLocalizations.of(ctx)!.historyStorageSwitchDefaultTitle,
          style: TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
        ),
        content: Text(
          AppLocalizations.of(ctx)!.historyStorageSwitchDefaultBody(targetLabel ?? AppLocalizations.of(ctx)!.historyStorageDirInternalDefault),
          style: TextStyle(
            fontSize: 13.2,
            height: 1.45,
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(AppLocalizations.of(ctx)!.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(
              AppLocalizations.of(ctx)!.historyStorageConfirmSwitchBack,
              style: TextStyle(fontWeight: FontWeight.w700),
            ),
          ),
        ],
      );
    },
  );
  return ok == true;
}

/// 弹出历史记录自动保留时间设置面板（支持预设与自定义天数）。
/// 保存成功返回新天数，取消或失败返回 null。
Future<int?> showHistoryRetentionSheet(
  BuildContext context, {
  required CaptureController ctrl,
  required int currentDays,
}) async {
  final presets = [
    (1, AppLocalizations.of(context)!.historyStorageKeepDays(1)),
    (3, AppLocalizations.of(context)!.historyStorageKeepDays(3)),
    (7, AppLocalizations.of(context)!.historyStorageKeepDays(7)),
    (30, AppLocalizations.of(context)!.historyStorageKeepDays(30)),
    (0, AppLocalizations.of(context)!.historyStorageKeepForever),
  ];
  final isPreset = presets.any((p) => p.$1 == currentDays);
  final customCtrl = TextEditingController(
    text: isPreset ? '' : '$currentDays',
  );
  var saving = false;
  String? errorText;

  Future<void> applyDays(
    BuildContext sheetCtx,
    StateSetter setSheet,
    int days,
  ) async {
    if (saving) return;
    setSheet(() {
      saving = true;
      errorText = null;
    });
    final res = await ctrl.api.updateHistoryRetentionDays(days);
    if (!sheetCtx.mounted) return;
    if (res.ok) {
      Navigator.pop(sheetCtx, days);
      if (context.mounted) {
        final msg = res.removed > 0
            ? AppLocalizations.of(context)!.historyStorageRetentionSetRemoved(formatHistoryRetentionLabel(days), res.removed)
            : AppLocalizations.of(context)!.historyStorageRetentionSet(formatHistoryRetentionLabel(days));
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(msg), duration: const Duration(seconds: 2)),
        );
      }
    } else {
      setSheet(() {
        saving = false;
        errorText = res.error.isEmpty ? AppLocalizations.of(context)!.historyStorageSaveNeedCore : res.error;
      });
    }
  }

  final picked = await showModalBottomSheet<int>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, setSheet) {
        final theme = Theme.of(ctx);
        final accent = theme.colorScheme.primary;
        return Padding(
          padding: EdgeInsets.fromLTRB(
            18,
            0,
            18,
            MediaQuery.of(ctx).viewInsets.bottom + 20,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                QingSheetHeader(
                  title: AppLocalizations.of(context)!.historyStorageRetentionSheetTitle,
                  subtitle:
                      AppLocalizations.of(context)!.historyStorageRetentionSheetSub(formatHistoryRetentionLabel(currentDays)),
                ),
                const SizedBox(height: 14),
                Text(
                  AppLocalizations.of(context)!.historyStorageQuickPresets,
                  style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    for (final opt in presets)
                      ChoiceChip(
                        labelPadding: const EdgeInsets.symmetric(horizontal: 6),
                        materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
                        label: Text(
                          opt.$1 == 0 ? AppLocalizations.of(context)!.historyStorageKeepForeverShort : opt.$2,
                          style: TextStyle(
                            fontSize: 12.2,
                            fontWeight: FontWeight.w600,
                            color: currentDays == opt.$1
                                ? inkOnAccent(accent)
                                : null,
                          ),
                        ),
                        selected: currentDays == opt.$1,
                        selectedColor: accent,
                        showCheckmark: false,
                        chipAnimationStyle: kQingChipNoJumpAnimation,
                        visualDensity: VisualDensity.compact,
                        onSelected: saving
                            ? null
                            : (_) => applyDays(ctx, setSheet, opt.$1),
                      ),
                  ],
                ),
                const SizedBox(height: 16),
                Text(
                  AppLocalizations.of(context)!.historyStorageCustomDays,
                  style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: customCtrl,
                        enabled: !saving,
                        keyboardType: TextInputType.number,
                        inputFormatters: [
                          FilteringTextInputFormatter.digitsOnly,
                          LengthLimitingTextInputFormatter(4),
                        ],
                        decoration: InputDecoration(
                          hintText: AppLocalizations.of(context)!.historyStorageCustomDaysHint,
                          isDense: true,
                          suffixText: AppLocalizations.of(context)!.historyStorageUnitDay,
                          border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(width: 10),
                    FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: accent,
                        foregroundColor: inkOnAccent(accent),
                        padding: const EdgeInsets.symmetric(
                          horizontal: 18,
                          vertical: 13,
                        ),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                      onPressed: saving
                          ? null
                          : () {
                              final raw = customCtrl.text.trim();
                              if (raw.isEmpty) {
                                setSheet(() => errorText = AppLocalizations.of(context)!.historyStorageErrInvalidDays);
                                return;
                              }
                              final parsed = int.tryParse(raw);
                              if (parsed == null || parsed < 0 || parsed > 3650) {
                                setSheet(() => errorText = AppLocalizations.of(context)!.historyStorageErrDaysRange);
                                return;
                              }
                              applyDays(ctx, setSheet, parsed);
                            },
                      child: saving
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text(
                              AppLocalizations.of(context)!.commonApply,
                              style: TextStyle(fontWeight: FontWeight.w700),
                            ),
                    ),
                  ],
                ),
                if (errorText != null) ...[
                  const SizedBox(height: 10),
                  Text(
                    errorText!,
                    style: const TextStyle(
                      fontSize: 12,
                      color: Color(0xFFDC2626),
                    ),
                  ),
                ],
                const SizedBox(height: 12),
                Text(
                  AppLocalizations.of(context)!.historyStorageRetentionNote,
                  style: TextStyle(
                    fontSize: 12,
                    height: 1.4,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        );
      },
    ),
  );

  customCtrl.dispose();
  return picked;
}

/// 弹出「清空历史记录」确认框，默认勾选保留星标批次（keepStar=1）。
/// 返回 null 表示取消；true 表示保留星标清理；false 表示连星标一起全部清空。
Future<bool?> showClearHistoryConfirmDialog(
  BuildContext context, {
  required int totalCount,
  required int starredCount,
}) async {
  var keepStar = starredCount > 0;
  return showDialog<bool>(
    context: context,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, setDlg) {
        final theme = Theme.of(ctx);
        final delCount = keepStar ? (totalCount - starredCount) : totalCount;
        final nothingToDelete = delCount <= 0;
        return AlertDialog(
          title: Text(
            AppLocalizations.of(ctx)!.historyStorageClearTitle,
            style: TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
          ),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                keepStar && starredCount > 0
                    ? AppLocalizations.of(ctx)!.historyStorageClearKeepStarMsg(delCount, starredCount)
                    : AppLocalizations.of(ctx)!.historyStorageClearAllMsg(totalCount),
                style: TextStyle(
                  fontSize: 13.5,
                  height: 1.45,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              if (starredCount > 0) ...[
                const SizedBox(height: 10),
                InkWell(
                  borderRadius: BorderRadius.circular(10),
                  onTap: () => setDlg(() => keepStar = !keepStar),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 2),
                    child: Row(
                      children: [
                        SizedBox(
                          width: 24,
                          height: 24,
                          child: Checkbox(
                            value: keepStar,
                            onChanged: (v) =>
                                setDlg(() => keepStar = v ?? true),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            AppLocalizations.of(ctx)!.historyStorageKeepStarredOption,
                            style: TextStyle(fontSize: 13),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: Text(AppLocalizations.of(ctx)!.commonCancel),
            ),
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: const Color(0xFFDC2626),
                foregroundColor: Colors.white,
              ),
              onPressed: nothingToDelete
                  ? null
                  : () => Navigator.pop(ctx, keepStar),
              child: Text(
                keepStar && starredCount > 0 ? AppLocalizations.of(ctx)!.historyStorageClearUnstarredBtn : AppLocalizations.of(ctx)!.historyStorageClearAllBtn,
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
            ),
          ],
        );
      },
    ),
  );
}

enum _StorageOptionKind { internal, external, custom }

/// 弹出统一数据存储目录（storagePath：同步存放 bodies 与 history）配置面板。
/// 切换前展示待搬运数据量，默认保留旧目录作备份，并提供可选「迁移后删除旧目录」。
Future<({String storagePath, String effectiveStoragePath})?>
    showStorageDirectorySheet(
  BuildContext context, {
  required CaptureController ctrl,
  required String currentStoragePath,
  required String effectiveStoragePath,
}) async {
  final results = await Future.wait<dynamic>([
    NativeBridge.getStoragePaths(),
    ctrl.api.fetchStorageStats(),
    NativeBridge.hasAllFilesAccess(),
  ]);
  final paths = results[0] as Map<String, String>;
  final stats = results[1] as StorageStatsData?;
  var allFilesGranted = results[2] as bool;
  final internalDir = paths['internalDir'] ?? '';
  final externalDir = paths['externalDir'] ?? '';
  if (!context.mounted) return null;

  String norm(String p) =>
      p.trim().replaceAll('\\', '/').replaceAll(RegExp(r'/+$'), '');
  final curNorm = norm(currentStoragePath);
  final effNorm = norm(effectiveStoragePath);
  final intNorm = norm(internalDir);
  final extNorm = norm(externalDir);

  _StorageOptionKind selected;
  if (curNorm.isEmpty || (intNorm.isNotEmpty && effNorm == intNorm)) {
    selected = _StorageOptionKind.internal;
  } else if (extNorm.isNotEmpty && effNorm == extNorm) {
    selected = _StorageOptionKind.external;
  } else {
    selected = _StorageOptionKind.custom;
  }

  var pickedCustomPath =
      selected == _StorageOptionKind.custom ? currentStoragePath.trim() : '';
  var pickedCustomRawPath = '';
  var pickedAppendedQing = false;
  var pickingFolder = false;
  var migrating = false;
  String? errorText;

  bool isPermissionRevoked() =>
      effNorm.isNotEmpty &&
      !isAppOwnedStoragePath(
        effectiveStoragePath,
        internalDir: internalDir,
        externalDir: externalDir,
      ) &&
      !allFilesGranted;

  String resolveTargetPath() => switch (selected) {
        _StorageOptionKind.internal => '',
        _StorageOptionKind.external => externalDir,
        _StorageOptionKind.custom => pickedCustomPath.trim(),
      };

  String resolveDisplayTarget() => switch (selected) {
        _StorageOptionKind.internal =>
          internalDir.isNotEmpty ? internalDir : AppLocalizations.of(context)!.historyStorageDirAppInternalLabel,
        _StorageOptionKind.external => externalDir,
        _StorageOptionKind.custom => pickedCustomPath.trim(),
      };

  bool isSameAsCurrent() {
    final target = resolveTargetPath();
    if (selected == _StorageOptionKind.custom && target.isEmpty) return false;
    final targetNorm = norm(target.isEmpty ? internalDir : target);
    if (selected == _StorageOptionKind.internal && curNorm.isEmpty) return true;
    return targetNorm.isNotEmpty && effNorm.isNotEmpty && targetNorm == effNorm;
  }

  Future<void> reauthorizeAccess(
    BuildContext sheetCtx,
    StateSetter setSheet,
  ) async {
    setSheet(() {
      pickingFolder = true;
      errorText = null;
    });
    final res = await NativeBridge.requestAllFilesAccess();
    if (!sheetCtx.mounted) return;
    setSheet(() {
      pickingFolder = false;
      allFilesGranted = res.granted;
      if (!res.granted) {
        errorText = res.error.isNotEmpty
            ? res.error
            : AppLocalizations.of(context)!.historyStorageStillNoAllFiles;
      }
    });
  }

  Future<void> resetToDefaultNoMigration(
    BuildContext sheetCtx,
    StateSetter setSheet, {
    String target = '',
    String? targetLabel,
  }) async {
    final confirmed = await showResetDefaultWithoutMigrationDialog(
      sheetCtx,
      targetLabel: targetLabel,
    );
    if (!confirmed || !sheetCtx.mounted) return;
    setSheet(() {
      migrating = true;
      errorText = null;
    });
    final res = await ctrl.api.saveStoragePath(target, skipMigration: true);
    if (!sheetCtx.mounted) return;
    if (res.ok) {
      final eff = res.effectiveStoragePath.isNotEmpty
          ? res.effectiveStoragePath
          : (target.isNotEmpty ? target : internalDir);
      Navigator.pop(sheetCtx, (storagePath: target, effectiveStoragePath: eff));
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context)!.historyStorageSwitchedBackMsg(targetLabel ?? AppLocalizations.of(context)!.historyStorageDirInternalDefault)),
            duration: const Duration(seconds: 3),
          ),
        );
      }
    } else {
      setSheet(() {
        migrating = false;
        errorText = res.error.isEmpty ? AppLocalizations.of(context)!.historyStorageSwitchBackFail : res.error;
      });
    }
  }

  Future<void> pickFolderFlow(
    BuildContext sheetCtx,
    StateSetter setSheet,
  ) async {
    if (migrating || pickingFolder) return;
    setSheet(() => errorText = null);

    var granted = await NativeBridge.hasAllFilesAccess();
    if (!sheetCtx.mounted) return;
    allFilesGranted = granted;

    if (!granted) {
      final goGrant = await showAllFilesAccessExplainDialog(sheetCtx);
      if (!goGrant || !sheetCtx.mounted) return;
      setSheet(() => pickingFolder = true);
      final permRes = await NativeBridge.requestAllFilesAccess();
      if (!sheetCtx.mounted) return;
      granted = permRes.granted;
      allFilesGranted = granted;
      if (!granted) {
        setSheet(() {
          pickingFolder = false;
          errorText = permRes.error.isNotEmpty
              ? permRes.error
              : AppLocalizations.of(context)!.historyStorageNoAllFilesPick;
        });
        return;
      }
    }

    setSheet(() => pickingFolder = true);
    final res = await NativeBridge.pickStorageFolder();
    if (!sheetCtx.mounted) return;
    setSheet(() => pickingFolder = false);

    if (res.cancelled) return;
    if (!res.ok || res.resolvedPath.trim().isEmpty) {
      setSheet(() {
        errorText = res.error.isNotEmpty ? res.error : AppLocalizations.of(context)!.historyStorageDirUnusable;
      });
      return;
    }

    final resolved = res.resolvedPath.trim();
    final resNorm = norm(resolved);
    setSheet(() {
      errorText = null;
      if (intNorm.isNotEmpty && resNorm == intNorm) {
        selected = _StorageOptionKind.internal;
      } else if (extNorm.isNotEmpty && resNorm == extNorm) {
        selected = _StorageOptionKind.external;
      } else {
        selected = _StorageOptionKind.custom;
        pickedCustomPath = resolved;
        pickedCustomRawPath = res.pickedPath.trim();
        pickedAppendedQing = res.appendedQing;
      }
    });
  }

  Future<void> confirmAndMigrate(
    BuildContext sheetCtx,
    StateSetter setSheet,
  ) async {
    final target = resolveTargetPath();
    if (selected == _StorageOptionKind.custom && target.isEmpty) {
      await pickFolderFlow(sheetCtx, setSheet);
      return;
    }
    if (isSameAsCurrent()) {
      Navigator.pop(sheetCtx);
      return;
    }
    if (isPermissionRevoked() && selected != _StorageOptionKind.custom) {
      final label = selected == _StorageOptionKind.external
          ? AppLocalizations.of(context)!.historyStorageDirExternalApp
          : AppLocalizations.of(context)!.historyStorageDirInternalDefault;
      await resetToDefaultNoMigration(
        sheetCtx,
        setSheet,
        target: target,
        targetLabel: label,
      );
      return;
    }

    final fromLabel = effectiveStoragePath.isNotEmpty
        ? effectiveStoragePath
        : (internalDir.isNotEmpty ? internalDir : AppLocalizations.of(context)!.historyStorageDirDefaultShort);
    final toLabel = resolveDisplayTarget();
    var removeOld = false;

    final confirmed = await showDialog<bool>(
      context: sheetCtx,
      builder: (dctx) => StatefulBuilder(
        builder: (dctx, setDlg) {
          final theme = Theme.of(dctx);
          final sizeText = stats == null
              ? AppLocalizations.of(dctx)!.historyStorageSizeUnknownOk
              : '${formatBytesCompact(stats.totalBytes)}${AppLocalizations.of(dctx)!.historyStorageSizeDetail(formatBytesCompact(stats.bodiesBytes), formatBytesCompact(stats.historyBytes))}';
          return AlertDialog(
            title: Text(
              AppLocalizations.of(dctx)!.historyStorageMigrateTitle,
              style: TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700),
            ),
            content: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    AppLocalizations.of(dctx)!.historyStorageMigrateDesc,
                    style: TextStyle(
                      fontSize: 13,
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 10),
                  _PathDiffBox(label: AppLocalizations.of(dctx)!.historyStorageOldDir, path: fromLabel),
                  const SizedBox(height: 6),
                  _PathDiffBox(label: AppLocalizations.of(dctx)!.historyStorageNewDir, path: toLabel),
                  const SizedBox(height: 10),
                  Text(
                    AppLocalizations.of(dctx)!.historyStoragePendingMove(sizeText),
                    style: const TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 10),
                  InkWell(
                    borderRadius: BorderRadius.circular(10),
                    onTap: () => setDlg(() => removeOld = !removeOld),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 2),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SizedBox(
                            width: 24,
                            height: 24,
                            child: Checkbox(
                              value: removeOld,
                              onChanged: (v) =>
                                  setDlg(() => removeOld = v ?? false),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  AppLocalizations.of(dctx)!.historyStorageRemoveOldToggle,
                                  style: TextStyle(
                                    fontSize: 13,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                Text(
                                  AppLocalizations.of(dctx)!.historyStorageRemoveOldSub,
                                  style: TextStyle(
                                    fontSize: 11.5,
                                    height: 1.35,
                                    color: theme.colorScheme.onSurfaceVariant,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dctx, null),
                child: Text(AppLocalizations.of(dctx)!.commonCancel),
              ),
              FilledButton(
                onPressed: () => Navigator.pop(dctx, removeOld),
                child: Text(
                  AppLocalizations.of(dctx)!.historyStorageStartMigrate,
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
            ],
          );
        },
      ),
    );
    if (confirmed == null || !sheetCtx.mounted) return;

    setSheet(() {
      migrating = true;
      errorText = null;
    });
    final res = await ctrl.api.saveStoragePath(
      target,
      removeOldStorage: confirmed,
    );
    if (!sheetCtx.mounted) return;
    if (res.ok) {
      final eff = res.effectiveStoragePath.isNotEmpty
          ? res.effectiveStoragePath
          : toLabel;
      Navigator.pop(sheetCtx, (storagePath: target, effectiveStoragePath: eff));
      if (context.mounted) {
        final msg = res.removedOld
            ? (res.removeOldWarn.isEmpty
                ? AppLocalizations.of(context)!.historyStorageMigratedCleaned
                : AppLocalizations.of(context)!.historyStorageMigratedPartialClean)
            : AppLocalizations.of(context)!.historyStorageMigratedBackupKept;
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(msg), duration: const Duration(seconds: 3)),
        );
      }
    } else {
      setSheet(() {
        migrating = false;
        errorText = res.error.isEmpty ? AppLocalizations.of(context)!.historyStorageMigrateFail : res.error;
      });
    }
  }

  final result = await showModalBottomSheet<
      ({String storagePath, String effectiveStoragePath})>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, setSheet) {
        final theme = Theme.of(ctx);
        final accent = theme.colorScheme.primary;
        final busy = migrating || pickingFolder;
        final revoked = isPermissionRevoked();
        final needPickFirst = selected == _StorageOptionKind.custom &&
            pickedCustomPath.trim().isEmpty;
        final sameAsCur = isSameAsCurrent();
        final canSubmit = !busy &&
            (selected != _StorageOptionKind.external || externalDir.isNotEmpty);
        final primaryLabel = migrating
            ? AppLocalizations.of(context)!.historyStorageBtnMigrating
            : pickingFolder
                ? AppLocalizations.of(context)!.historyStorageBtnOpeningPicker
                : needPickFirst
                    ? AppLocalizations.of(context)!.historyStorageBtnPickFolder
                    : sameAsCur
                        ? AppLocalizations.of(context)!.historyStorageBtnAlreadyCurrent
                        : (revoked && selected != _StorageOptionKind.custom)
                            ? AppLocalizations.of(context)!.historyStorageBtnSwitchNoMigrate
                            : AppLocalizations.of(context)!.historyStorageBtnMigrateApply;
        final primaryIcon = needPickFirst
            ? Icons.folder_open_rounded
            : Icons.drive_file_move_outlined;

        return Padding(
          padding: EdgeInsets.fromLTRB(
            18,
            0,
            18,
            MediaQuery.of(ctx).viewInsets.bottom + 20,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                QingSheetHeader(
                  title: AppLocalizations.of(context)!.historyStorageStorageTitle,
                  subtitle: stats != null
                      ? AppLocalizations.of(context)!.historyStorageStorageSubStats(formatBytesCompact(stats.totalBytes))
                      : AppLocalizations.of(context)!.historyStorageStorageSubDefault,
                ),
                if (revoked) ...[
                  const SizedBox(height: 10),
                  Container(
                    width: double.infinity,
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: const Color(0xFFD97706).withValues(alpha: 0.11),
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(
                        color: const Color(0xFFD97706).withValues(alpha: 0.35),
                      ),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(
                              Icons.warning_amber_rounded,
                              size: 16,
                              color: Color(0xFFD97706),
                            ),
                            SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                AppLocalizations.of(context)!.historyStoragePermLostTitle,
                                style: TextStyle(
                                  fontSize: 12.6,
                                  fontWeight: FontWeight.w700,
                                  color: Color(0xFFB45309),
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 4),
                        Text(
                          AppLocalizations.of(context)!.historyStoragePermLostSub,
                          style: TextStyle(
                            fontSize: 11.6,
                            height: 1.35,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          runSpacing: 6,
                          children: [
                            FilledButton.tonal(
                              style: FilledButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 10),
                              ),
                              onPressed: busy
                                  ? null
                                  : () => reauthorizeAccess(ctx, setSheet),
                              child: Text(
                                AppLocalizations.of(context)!.historyStorageRegrantBtn,
                                style: TextStyle(fontSize: 12),
                              ),
                            ),
                            OutlinedButton(
                              style: OutlinedButton.styleFrom(
                                visualDensity: VisualDensity.compact,
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 10),
                              ),
                              onPressed: busy
                                  ? null
                                  : () =>
                                      resetToDefaultNoMigration(ctx, setSheet),
                              child: Text(
                                AppLocalizations.of(context)!.historyStorageSwitchDefaultBtn,
                                style: TextStyle(fontSize: 12),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
                const SizedBox(height: 10),
                _StorageOptionTile(
                  selected: selected == _StorageOptionKind.internal,
                  enabled: !busy,
                  accent: accent,
                  icon: Icons.phone_android_rounded,
                  title: AppLocalizations.of(context)!.historyStorageDirInternalDefault,
                  badge: (curNorm.isEmpty ||
                          (intNorm.isNotEmpty && effNorm == intNorm))
                      ? AppLocalizations.of(context)!.historyStorageCurrentBadge
                      : null,
                  subtitle: internalDir.isNotEmpty
                      ? internalDir
                      : 'files/qing_core',
                  note: AppLocalizations.of(context)!.historyStorageInternalNote,
                  onTap: () => setSheet(() {
                    selected = _StorageOptionKind.internal;
                    errorText = null;
                  }),
                ),
                if (externalDir.isNotEmpty) ...[
                  const SizedBox(height: 7),
                  _StorageOptionTile(
                    selected: selected == _StorageOptionKind.external,
                    enabled: !busy,
                    accent: accent,
                    icon: Icons.sd_storage_outlined,
                    title: AppLocalizations.of(context)!.historyStorageDirExternalApp,
                    badge: (extNorm.isNotEmpty && effNorm == extNorm)
                        ? AppLocalizations.of(context)!.historyStorageCurrentBadge
                        : null,
                    subtitle: externalDir,
                    note: AppLocalizations.of(context)!.historyStorageExternalNote,
                    onTap: () => setSheet(() {
                      selected = _StorageOptionKind.external;
                      errorText = null;
                    }),
                  ),
                ],
                const SizedBox(height: 7),
                _StorageOptionTile(
                  selected: selected == _StorageOptionKind.custom,
                  enabled: !busy,
                  accent: accent,
                  icon: Icons.folder_open_rounded,
                  title: AppLocalizations.of(context)!.historyStorageCustomTitle,
                  badge: (curNorm.isNotEmpty &&
                          effNorm != intNorm &&
                          effNorm != extNorm)
                      ? AppLocalizations.of(context)!.historyStorageCurrentBadge
                      : null,
                  subtitle: pickedCustomPath.isNotEmpty
                      ? pickedCustomPath
                      : AppLocalizations.of(context)!.historyStorageCustomPickerSub,
                  note: pickedAppendedQing && pickedCustomRawPath.isNotEmpty
                      ? AppLocalizations.of(context)!.historyStorageCustomAppendedSub(pickedCustomRawPath)
                      : AppLocalizations.of(context)!.historyStorageCustomNote,
                  action: (selected == _StorageOptionKind.custom &&
                          pickedCustomPath.isNotEmpty)
                      ? TextButton.icon(
                          style: TextButton.styleFrom(
                            visualDensity: VisualDensity.compact,
                            padding: const EdgeInsets.symmetric(
                              horizontal: 8,
                              vertical: 2,
                            ),
                            minimumSize: Size.zero,
                            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          ),
                          onPressed:
                              busy ? null : () => pickFolderFlow(ctx, setSheet),
                          icon: const Icon(
                            Icons.swap_horiz_rounded,
                            size: 15,
                          ),
                          label: Text(
                            AppLocalizations.of(context)!.historyStorageChangeFolder,
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        )
                      : null,
                  onTap: () => setSheet(() {
                    selected = _StorageOptionKind.custom;
                    errorText = null;
                  }),
                ),
                if (errorText != null) ...[
                  const SizedBox(height: 8),
                  Container(
                    width: double.infinity,
                    padding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: const Color(0xFFDC2626).withValues(alpha: 0.10),
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(
                        color: const Color(0xFFDC2626).withValues(alpha: 0.30),
                      ),
                    ),
                    child: Text(
                      errorText!,
                      style: const TextStyle(
                        fontSize: 11.8,
                        height: 1.35,
                        color: Color(0xFFDC2626),
                      ),
                    ),
                  ),
                ],
                const SizedBox(height: 12),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                      backgroundColor: accent,
                      foregroundColor: inkOnAccent(accent),
                      padding: const EdgeInsets.symmetric(vertical: 12),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                    onPressed: canSubmit
                        ? () => confirmAndMigrate(ctx, setSheet)
                        : null,
                    icon: busy
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : Icon(primaryIcon, size: 19),
                    label: Text(
                      primaryLabel,
                      style: const TextStyle(fontWeight: FontWeight.w700),
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    ),
  );

  return result;
}

class _StorageOptionTile extends StatelessWidget {
  final bool selected;
  final bool enabled;
  final Color accent;
  final IconData icon;
  final String title;
  final String? badge;
  final String subtitle;
  final String note;
  final Widget? action;
  final VoidCallback onTap;

  const _StorageOptionTile({
    required this.selected,
    required this.enabled,
    required this.accent,
    required this.icon,
    required this.title,
    this.badge,
    required this.subtitle,
    required this.note,
    this.action,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Material(
      color: selected
          ? accent.withValues(alpha: 0.10)
          : theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.35),
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: enabled ? onTap : null,
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 10),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(12),
            border: Border.all(
              color: selected
                  ? accent.withValues(alpha: 0.72)
                  : theme.colorScheme.outlineVariant.withValues(alpha: 0.55),
              width: selected ? 1.4 : 1,
            ),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 1),
                child: Icon(
                  selected
                      ? Icons.radio_button_checked_rounded
                      : Icons.radio_button_off_rounded,
                  size: 19,
                  color: selected ? accent : theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Icon(icon, size: 16, color: theme.colorScheme.onSurface),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            title,
                            style: const TextStyle(
                              fontSize: 13.5,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        if (badge != null)
                          QingBadgeTag(text: badge!, color: accent),
                      ],
                    ),
                    const SizedBox(height: 4),
                    Text(
                      subtitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 11.2,
                        fontFamily: 'monospace',
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 3),
                    Text(
                      note,
                      style: TextStyle(
                        fontSize: 11.2,
                        height: 1.35,
                        color: theme.colorScheme.onSurfaceVariant
                            .withValues(alpha: 0.85),
                      ),
                    ),
                    if (action != null) ...[
                      const SizedBox(height: 6),
                      action!,
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _PathDiffBox extends StatelessWidget {
  final String label;
  final String path;

  const _PathDiffBox({required this.label, required this.path});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.5),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: TextStyle(
              fontSize: 10.5,
              fontWeight: FontWeight.w700,
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 2),
          Text(
            path,
            style: const TextStyle(fontSize: 11, fontFamily: 'monospace'),
          ),
        ],
      ),
    );
  }
}
