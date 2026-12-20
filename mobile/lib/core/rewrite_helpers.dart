import 'dart:convert';
import 'kernel_api.dart';
import '../state/locale_controller.dart';

/// 与桌面端 RE_STATUS_TEXT 对齐的常用 HTTP 状态码表。
const Map<int, String> kRewriteStatusTexts = {
  100: 'Continue',
  101: 'Switching Protocols',
  102: 'Processing',
  103: 'Early Hints',
  200: 'OK',
  201: 'Created',
  202: 'Accepted',
  204: 'No Content',
  206: 'Partial Content',
  301: 'Moved Permanently',
  302: 'Found',
  303: 'See Other',
  304: 'Not Modified',
  307: 'Temporary Redirect',
  308: 'Permanent Redirect',
  400: 'Bad Request',
  401: 'Unauthorized',
  402: 'Payment Required',
  403: 'Forbidden',
  404: 'Not Found',
  405: 'Method Not Allowed',
  406: 'Not Acceptable',
  408: 'Request Timeout',
  409: 'Conflict',
  410: 'Gone',
  412: 'Precondition Failed',
  415: 'Unsupported Media Type',
  418: "I'm a teapot",
  422: 'Unprocessable Entity',
  429: 'Too Many Requests',
  500: 'Internal Server Error',
  501: 'Not Implemented',
  502: 'Bad Gateway',
  503: 'Service Unavailable',
  504: 'Gateway Timeout',
  505: 'HTTP Version Not Supported',
  508: 'Loop Detected',
  510: 'Not Extended',
};

/// 归一化替换正文类型，完整保留桌面端支持的全部类型。
String normRewriteBodyType(String raw) {
  final t = raw.trim().toLowerCase();
  if (t == 'none' || t == 'empty') return 'empty';
  if (t == 'file') return 'file';
  if (t == 'dynamic') return 'dynamic';
  if (t == 'json' || t == 'xml' || t == 'html') return t;
  return 'text';
}

class RewriteHeaderRow {
  String name;
  String value;

  RewriteHeaderRow({this.name = '', this.value = ''});
}

List<RewriteHeaderRow> parseHeadersToRows(String raw) {
  final out = <RewriteHeaderRow>[];
  for (final line in raw.split(RegExp(r'\r?\n'))) {
    final trimmed = line.trim();
    if (trimmed.isEmpty) continue;
    final idx = line.indexOf(':');
    if (idx > 0) {
      out.add(RewriteHeaderRow(
        name: line.substring(0, idx).trim(),
        value: line.substring(idx + 1).trim(),
      ));
    } else {
      out.add(RewriteHeaderRow(name: trimmed, value: ''));
    }
  }
  return out;
}

String serializeHeaderRows(List<RewriteHeaderRow> rows) {
  return rows
      .where((r) => r.name.trim().isNotEmpty)
      .map((r) => '${r.name.trim()}: ${r.value.trim()}')
      .join('\n');
}

final _httpReqLineRe = RegExp(
  r'^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|CONNECT|TRACE)\s+\S+\s+HTTP/\d',
  caseSensitive: false,
);
final _httpRespLineRe = RegExp(
  r'^HTTP/\d(?:\.\d)?\s+\d{3}',
  caseSensitive: false,
);

/// 解析剪贴板中的头部内容：支持 `Name: Value` 多行文本（自动跳过 HTTP 首行）和 JSON 对象。
List<RewriteHeaderRow> parseClipboardHeaders(String text) {
  final raw = text.trim();
  if (raw.isEmpty) return const [];
  if (raw.startsWith('{')) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        final out = <RewriteHeaderRow>[];
        decoded.forEach((k, v) {
          final name = k.toString().trim();
          if (name.isEmpty) return;
          if (v is List) {
            for (final item in v) {
              out.add(RewriteHeaderRow(
                name: name,
                value: item == null ? '' : item.toString(),
              ));
            }
          } else {
            out.add(RewriteHeaderRow(
              name: name,
              value: v == null ? '' : v.toString(),
            ));
          }
        });
        if (out.isNotEmpty) return out;
      }
    } catch (_) {}
  }
  final out = <RewriteHeaderRow>[];
  for (final line in raw.split(RegExp(r'\r?\n'))) {
    final t = line.trim();
    if (t.isEmpty) continue;
    if (_httpReqLineRe.hasMatch(t) || _httpRespLineRe.hasMatch(t)) continue;
    final idx = line.indexOf(':');
    if (idx > 0) {
      final name = line.substring(0, idx).trim();
      if (name.isNotEmpty) {
        out.add(RewriteHeaderRow(
          name: name,
          value: line.substring(idx + 1).trim(),
        ));
      }
    }
  }
  return out;
}

/// 校验动态请求/动态响应 JSON 模板（与桌面端同源口径：占位符替换成 null 后校验 JSON 语法）。
String? validateDynamicTemplateJson(String template, {bool isRequest = false}) {
  final side = isRequest ? LocaleController.currentL10n.rewriteDynSideReq : LocaleController.currentL10n.rewriteDynSideResp;
  final trimmed = template.trim();
  if (trimmed.isEmpty) return LocaleController.currentL10n.rewriteErrDynTplEmpty(side);
  final probe = trimmed.replaceAll(RegExp(r'\{\{[^{}]*\}\}'), 'null');
  try {
    jsonDecode(probe);
    return null;
  } catch (_) {
    return LocaleController.currentL10n.rewriteErrDynTplJson(side);
  }
}

class ModifyOpsValidationResult {
  final bool ok;
  final String? error;
  final String? errorScope;
  final int? errorIndex;
  final List<RewriteModifyOp> mods;

  const ModifyOpsValidationResult({
    required this.ok,
    this.error,
    this.errorScope,
    this.errorIndex,
    this.mods = const [],
  });
}

/// 对齐桌面端 validateAndCleanMods：仅严格校验已启用部位，停用部位的非空草稿原样保留。
ModifyOpsValidationResult validateAndCleanModifyOps({
  required List<RewriteModifyOp> allMods,
  required String ruleType,
  required bool queryOn,
  required bool headersOn,
  required bool bodyOn,
}) {
  final isReq = ruleType == 'modifyRequest';
  final allowedScopes = isReq ? {'query', 'header', 'body'} : {'header', 'body'};
  bool scopeEnabled(String scope) => switch (scope) {
        'query' => isReq && queryOn,
        'header' => headersOn,
        'body' => bodyOn,
        _ => false,
      };

  if (!(isReq ? (queryOn || headersOn || bodyOn) : (headersOn || bodyOn))) {
    return ModifyOpsValidationResult(
      ok: false,
      error: isReq ? LocaleController.currentL10n.rewriteErrEnableOneReq : LocaleController.currentL10n.rewriteErrEnableOneResp,
    );
  }

  final cleanedEnabled = <RewriteModifyOp>[];
  final disabledDrafts = <RewriteModifyOp>[];

  for (var i = 0; i < allMods.length; i++) {
    final m = allMods[i];
    if (!allowedScopes.contains(m.scope)) continue;
    if (m.isBlank) continue;
    if (!scopeEnabled(m.scope)) {
      disabledDrafts.add(m.copy());
      continue;
    }

    final key = m.key.trim();
    final pat = m.pattern;
    final val = m.value;
    final rep = m.replace;

    if (m.scope == 'query' || m.scope == 'header') {
      final sideName = m.scope == 'query' ? LocaleController.currentL10n.rewriteScopeQuery : LocaleController.currentL10n.rewriteScopeHeader;
      if (m.action == 'set' || m.action == 'remove') {
        if (key.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterScopeName(sideName),
            errorScope: m.scope,
            errorIndex: i,
          );
        }
      } else if (m.action == 'replace') {
        if (m.scope == 'header' && key.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterReplaceHeader,
            errorScope: m.scope,
            errorIndex: i,
          );
        }
        if (pat.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterMatch(sideName),
            errorScope: m.scope,
            errorIndex: i,
          );
        }
      }
    } else if (m.scope == 'body') {
      final fieldName = m.field.trim();
      if (m.action == 'jsonSet' || m.action == 'jsonRemove') {
        if (key.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterJsonPath,
            errorScope: 'body',
            errorIndex: i,
          );
        }
        if (m.action == 'jsonSet') {
          final vt = m.valueType.isEmpty ? 'string' : m.valueType;
          if (vt == 'number' &&
              (val.trim().isEmpty || num.tryParse(val.trim()) == null)) {
            return ModifyOpsValidationResult(
              ok: false,
              error: LocaleController.currentL10n.rewriteErrJsonPathNum(key),
              errorScope: 'body',
              errorIndex: i,
            );
          }
          if (vt == 'json') {
            try {
              jsonDecode(val);
            } catch (_) {
              return ModifyOpsValidationResult(
                ok: false,
                error: LocaleController.currentL10n.rewriteErrJsonPathSyntax(key),
                errorScope: 'body',
                errorIndex: i,
              );
            }
          }
        }
      } else if (m.action == 'formSet' ||
          m.action == 'formRemove' ||
          m.action == 'formReplace') {
        if (key.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterFormField,
            errorScope: 'body',
            errorIndex: i,
          );
        }
        if (m.action == 'formReplace' && pat.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterFormMatch(key),
            errorScope: 'body',
            errorIndex: i,
          );
        }
      } else if (m.action == 'formJsonSet' || m.action == 'formJsonRemove') {
        if (fieldName.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterOuterFormField,
            errorScope: 'body',
            errorIndex: i,
          );
        }
        if (key.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterInnerJsonPath(fieldName),
            errorScope: 'body',
            errorIndex: i,
          );
        }
        if (m.action == 'formJsonSet') {
          final vt = m.valueType.isEmpty ? 'string' : m.valueType;
          if (vt == 'number' &&
              (val.trim().isEmpty || num.tryParse(val.trim()) == null)) {
            return ModifyOpsValidationResult(
              ok: false,
              error: LocaleController.currentL10n.rewriteErrFormJsonNum(fieldName, key),
              errorScope: 'body',
              errorIndex: i,
            );
          }
          if (vt == 'json') {
            try {
              jsonDecode(val);
            } catch (_) {
              return ModifyOpsValidationResult(
                ok: false,
                error: LocaleController.currentL10n.rewriteErrFormJsonSyntax(fieldName, key),
                errorScope: 'body',
                errorIndex: i,
              );
            }
          }
        }
      } else if (m.action == 'textReplace') {
        if (pat.isEmpty) {
          return ModifyOpsValidationResult(
            ok: false,
            error: LocaleController.currentL10n.rewriteErrEnterBodyFind,
            errorScope: 'body',
            errorIndex: i,
          );
        }
      }
    }

    final isJsonVal = m.action == 'jsonSet' || m.action == 'formJsonSet';
    final isReplaceAct = m.action == 'replace' ||
        m.action == 'textReplace' ||
        m.action == 'formReplace';
    final vt = isJsonVal ? (m.valueType.isEmpty ? 'string' : m.valueType) : '';
    cleanedEnabled.add(RewriteModifyOp(
      scope: m.scope,
      action: m.action,
      field: (m.action == 'formJsonSet' || m.action == 'formJsonRemove')
          ? m.field.trim()
          : '',
      key: key,
      value: (isJsonVal && vt == 'null') ? '' : val,
      valueType: vt,
      createMissing: isJsonVal ? m.createMissing : true,
      pattern: isReplaceAct ? pat : '',
      replace: isReplaceAct ? rep : '',
      regex: isReplaceAct ? m.regex : false,
      caseSensitive: isReplaceAct ? m.caseSensitive : false,
      enabled: m.enabled,
    ));
  }

  if (cleanedEnabled.isEmpty) {
    return ModifyOpsValidationResult(
      ok: false,
      error: LocaleController.currentL10n.rewriteErrAddOneMod,
    );
  }

  return ModifyOpsValidationResult(
    ok: true,
    mods: [...cleanedEnabled, ...disabledDrafts],
  );
}

/// 规则归属文件夹判定：文件夹被删时落回根目录。
String effectiveRewriteFolder(RewriteRule r, List<String> folders) {
  if (r.folder.isNotEmpty && folders.contains(r.folder)) return r.folder;
  return '';
}

/// 按文件夹与搜索关键字过滤重写规则（对齐桌面端 rwFiltered，并额外支持按文件夹名与重定向目标匹配）。
List<RewriteRule> filterRewriteRules({
  required List<RewriteRule> rules,
  required List<String> folders,
  required String selectedFolder,
  required String query,
}) {
  Iterable<RewriteRule> cur = rules;
  if (selectedFolder != '__ALL__') {
    if (selectedFolder.isEmpty) {
      cur = cur.where((r) => effectiveRewriteFolder(r, folders).isEmpty);
    } else {
      cur = cur.where((r) => effectiveRewriteFolder(r, folders) == selectedFolder);
    }
  }
  final q = query.trim().toLowerCase();
  if (q.isNotEmpty) {
    cur = cur.where((r) =>
        r.name.toLowerCase().contains(q) ||
        r.urlPattern.toLowerCase().contains(q) ||
        r.filter.toLowerCase().contains(q) ||
        r.redirectTo.toLowerCase().contains(q) ||
        r.folder.toLowerCase().contains(q));
  }
  return cur.toList();
}

/// 同文件夹内移动规则优先级（dir: -1 上移 / +1 下移），返回是否发生交换。
bool moveRewriteRuleInFolder({
  required List<RewriteRule> rules,
  required List<String> folders,
  required String ruleId,
  required int dir,
}) {
  final i = rules.indexWhere((r) => r.id == ruleId);
  if (i < 0) return false;
  final f = effectiveRewriteFolder(rules[i], folders);
  var j = i + dir;
  while (j >= 0 &&
      j < rules.length &&
      effectiveRewriteFolder(rules[j], folders) != f) {
    j += dir;
  }
  if (j < 0 || j >= rules.length) return false;
  final tmp = rules[i];
  rules[i] = rules[j];
  rules[j] = tmp;
  return true;
}

/// 全角括号重名去重（与桌面端 qingUniqName 一致）。
String uniqRewriteName(String base, bool Function(String) exists) {
  if (!exists(base)) return base;
  for (var i = 1; i < 10000; i++) {
    final cand = '$base（$i）';
    if (!exists(cand)) return cand;
  }
  return '$base（${DateTime.now().millisecondsSinceEpoch}）';
}

/// 导出与桌面端 100% 互通的 `.config` JSON（qing-rewrite v2）。
String exportRewriteConfigJson({
  required bool enabled,
  required List<String> folders,
  required List<RewriteRule> rules,
  Set<String>? selectedRuleIds,
  Set<String>? selectedFolders,
}) {
  final hasScope = (selectedRuleIds != null && selectedRuleIds.isNotEmpty) ||
      (selectedFolders != null && selectedFolders.isNotEmpty);
  final fset = selectedFolders ?? const <String>{};
  final idSet = selectedRuleIds ?? const <String>{};

  final outRules = hasScope
      ? rules
          .where((r) =>
              idSet.contains(r.id) ||
              fset.contains(effectiveRewriteFolder(r, folders)))
          .toList()
      : rules;
  final usedFolders = <String>{
    ...fset.where(folders.contains),
    ...outRules
        .map((r) => effectiveRewriteFolder(r, folders))
        .where((f) => f.isNotEmpty),
  };
  final outFolders = hasScope
      ? folders.where(usedFolders.contains).toList()
      : List<String>.from(folders);

  final payload = <String, dynamic>{
    '_type': 'qing-rewrite',
    '_version': 2,
    'enabled': enabled,
    'folders': outFolders,
    'items': outRules.map((r) => r.toJson()).toList(),
  };
  return const JsonEncoder.withIndent('  ').convert(payload);
}

class RewriteImportOutcome {
  final bool ok;
  final String? error;
  final List<String> folders;
  final List<RewriteRule> rules;
  final int importedCount;

  const RewriteImportOutcome({
    required this.ok,
    this.error,
    this.folders = const [],
    this.rules = const [],
    this.importedCount = 0,
  });
}

/// 导入桌面端或手机端导出的 `.config` 文件（兼容 v2 对象与纯规则数组），自动重名去重并映射文件夹。
RewriteImportOutcome importRewriteConfigJson({
  required String rawText,
  required List<String> existingFolders,
  required List<RewriteRule> existingRules,
}) {
  dynamic decoded;
  try {
    decoded = jsonDecode(rawText);
  } catch (_) {
    return RewriteImportOutcome(ok: false, error: LocaleController.currentL10n.rewriteErrInvalidJsonFile);
  }

  List<dynamic>? rawItems;
  List<String> srcFolders = const [];
  if (decoded is List) {
    rawItems = decoded;
  } else if (decoded is Map && decoded['items'] is List) {
    rawItems = decoded['items'] as List;
    if (decoded['folders'] is List) {
      srcFolders = (decoded['folders'] as List)
          .whereType<String>()
          .where((x) => x.trim().isNotEmpty)
          .toList();
    }
  }
  if (rawItems == null) {
    return RewriteImportOutcome(ok: false, error: LocaleController.currentL10n.rewriteErrNoRulesInFile);
  }

  final nextFolders = List<String>.from(existingFolders);
  final nextRules = existingRules.map((e) => e.deepCopy()).toList();
  final folderMap = <String, String>{};

  for (final f in srcFolders) {
    final nm = uniqRewriteName(f, (x) => nextFolders.contains(x));
    folderMap[f] = nm;
    nextFolders.add(nm);
  }

  var added = 0;
  final baseTs = DateTime.now().millisecondsSinceEpoch;
  for (final it in rawItems) {
    if (it is! Map) continue;
    final cpMap = Map<String, dynamic>.from(it);
    final rule = RewriteRule.fromJson(cpMap);
    if (rule.id.isEmpty || nextRules.any((r) => r.id == rule.id)) {
      rule.id = 'r-$baseTs-$added';
    }
    if (rule.folder.isNotEmpty) {
      rule.folder = folderMap[rule.folder] ?? rule.folder;
      if (!nextFolders.contains(rule.folder)) {
        nextFolders.add(rule.folder);
      }
    }
    final baseName = rule.name.trim();
    if (baseName.isNotEmpty) {
      rule.name = uniqRewriteName(
        baseName,
        (x) => nextRules.any((r) => r.name == x),
      );
    }
    nextRules.add(rule);
    added++;
  }

  return RewriteImportOutcome(
    ok: true,
    folders: nextFolders,
    rules: nextRules,
    importedCount: added,
  );
}

/// 智能在动态模板 JSON 正文中替换指定目标值（跳过键名与已有 {{...}} 占位符）。
({String text, int count}) smartReplaceDynamicBody({
  required String bodyText,
  required String targetValue,
  required String expr,
  required bool useList,
}) {
  final target = targetValue.trim();
  if (target.isEmpty || bodyText.isEmpty) return (text: bodyText, count: 0);

  var count = 0;
  var out = bodyText;

  if (useList) {
    // 优先替换单元素数组 ["target"] -> {{req.xxx | list}}
    final quoted = jsonEncode(target);
    final arrPattern = RegExp(
      r'\[\s*' + RegExp.escape(quoted) + r'\s*\]',
    );
    out = out.replaceAllMapped(arrPattern, (_) {
      count++;
      return expr;
    });
    if (count > 0) return (text: out, count: count);
    // 其次替换作为值的带引号字符串："key": "target" -> "key": {{req.xxx | list}}
    final valPattern = RegExp(
      r'(:\s*)' + RegExp.escape(quoted),
    );
    out = out.replaceAllMapped(valPattern, (m) {
      count++;
      return '${m.group(1)}$expr';
    });
    return (text: out, count: count);
  }

  // 普通标量替换：优先匹配 JSON 值位置（冒号后或数组内），避免误伤 JSON 键名
  final quoted = jsonEncode(target);
  final quotedInner = quoted.substring(1, quoted.length - 1);
  final valQuotedPattern = RegExp(
    r'([:\[,]\s*)"' + RegExp.escape(quotedInner) + r'"',
  );
  out = out.replaceAllMapped(valQuotedPattern, (m) {
    count++;
    return '${m.group(1)}"$expr"';
  });
  if (count > 0) return (text: out, count: count);

  // 若目标本身是数字/布尔字面量（不带引号的值位置）
  final valBarePattern = RegExp(
    r'([:\[,]\s*)' + RegExp.escape(target) + r'(?=\s*[,}\]])',
  );
  out = out.replaceAllMapped(valBarePattern, (m) {
    count++;
    return '${m.group(1)}$expr';
  });
  return (text: out, count: count);
}
