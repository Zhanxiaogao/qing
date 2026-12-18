import 'dart:convert';
import 'package:flutter_test/flutter_test.dart';
import 'package:qing_mobile/core/kernel_api.dart';
import 'package:qing_mobile/core/rewrite_helpers.dart';
import 'package:qing_mobile/widgets/rewrite_dynamic_assist_sheet.dart';
import 'package:qing_mobile/widgets/rewrite_modify_assist_sheet.dart';

void main() {
  test('RewriteModifyOp 严格输出 Go 内核 scope/action 协议并兼容旧 kind 迁移', () {
    final op = RewriteModifyOp(
      scope: 'body',
      action: 'jsonSet',
      key: 'data.user.isVip',
      value: 'true',
      valueType: 'boolean',
      createMissing: false,
      enabled: true,
    );
    final json = op.toJson();
    expect(json['scope'], 'body');
    expect(json['action'], 'jsonSet');
    expect(json['key'], 'data.user.isVip');
    expect(json['value'], 'true');
    expect(json['valueType'], 'boolean');
    expect(json['createMissing'], false);
    expect(json.containsKey('kind'), false);

    final rt = RewriteModifyOp.fromJson(json);
    expect(rt.scope, 'body');
    expect(rt.action, 'jsonSet');
    expect(rt.createMissing, false);

    // 兼容旧版手机端保存的 modifyBody / modifyHeader / addQuery
    final legacyBody = RewriteModifyOp.fromJson({
      'kind': 'modifyBody',
      'pattern': '"vip":false',
      'replace': '"vip":true',
      'regex': false,
      'caseSensitive': true,
      'enabled': true,
    });
    expect(legacyBody.scope, 'body');
    expect(legacyBody.action, 'textReplace');
    expect(legacyBody.pattern, '"vip":false');
    expect(legacyBody.replace, '"vip":true');
    expect(legacyBody.caseSensitive, true);

    final legacyQuery = RewriteModifyOp.fromJson({
      'kind': 'addQuery',
      'pattern': 'env=staging',
    });
    expect(legacyQuery.scope, 'query');
    expect(legacyQuery.action, 'set');
    expect(legacyQuery.key, 'env');
    expect(legacyQuery.value, 'staging');

    final legacyHdr = RewriteModifyOp.fromJson({
      'kind': 'modifyHeader',
      'pattern': 'X-Env: prod',
      'replace': 'test',
    });
    expect(legacyHdr.scope, 'header');
    expect(legacyHdr.action, 'replace');
    expect(legacyHdr.key, 'X-Env');
    expect(legacyHdr.pattern, 'prod');
    expect(legacyHdr.replace, 'test');
  });

  test('RewriteRule 修改响应/请求部位开关 queryOn/headersOn/bodyOn 往返与校验', () {
    final rule = RewriteRule(
      id: 'r-mod-1',
      name: '开启 VIP',
      kind: 'response',
      type: 'modifyResponse',
      urlPattern: '*api.demo.com/user*',
      headersOn: false,
      bodyOn: true,
      mods: [
        RewriteModifyOp(
          scope: 'body',
          action: 'jsonSet',
          key: 'data.vip',
          value: 'true',
          valueType: 'boolean',
        ),
      ],
    );
    final j = rule.toJson();
    expect(j['type'], 'modifyResponse');
    expect(j['kind'], 'response');
    expect(j['bodyOn'], true);
    expect(j['headersOn'], false);
    final mods = j['mods'] as List;
    expect(mods.length, 1);
    expect((mods.first as Map)['scope'], 'body');
    expect((mods.first as Map)['action'], 'jsonSet');

    final parsed = RewriteRule.fromJson(j);
    expect(parsed.bodyOn, true);
    expect(parsed.summaryText, contains('JSON data.vip = true'));

    // 校验：停用部位的草稿保留且不拦截，启用部位非法数字值报错
    final badRes = validateAndCleanModifyOps(
      allMods: [
        RewriteModifyOp(
          scope: 'body',
          action: 'jsonSet',
          key: 'data.price',
          value: 'abc',
          valueType: 'number',
        ),
      ],
      ruleType: 'modifyResponse',
      queryOn: false,
      headersOn: false,
      bodyOn: true,
    );
    expect(badRes.ok, false);
    expect(badRes.errorScope, 'body');

    final okRes = validateAndCleanModifyOps(
      allMods: [
        RewriteModifyOp(
          scope: 'body',
          action: 'jsonSet',
          key: 'data.price',
          value: '9.9',
          valueType: 'number',
        ),
        RewriteModifyOp(
          scope: 'header',
          action: 'set',
          key: '', // 头部未启用，草稿应忽略不报错
          value: 'draft',
        ),
      ],
      ruleType: 'modifyResponse',
      queryOn: false,
      headersOn: false,
      bodyOn: true,
    );
    expect(okRes.ok, true);
    expect(okRes.mods.length, 2);
  });

  test('规则搜索、同夹优先级移动与 .config 导入导出互通', () {
    final folders = ['联调', '回归'];
    final rules = [
      RewriteRule(
        id: 'r1',
        name: '登录 Mock',
        type: 'replaceResponse',
        urlPattern: '*api.test/login*',
        folder: '联调',
      ),
      RewriteRule(
        id: 'r2',
        name: '用户信息改写',
        type: 'modifyResponse',
        urlPattern: '*api.test/user*',
        folder: '联调',
      ),
      RewriteRule(
        id: 'r3',
        name: '重定向到测试服',
        type: 'redirect',
        urlPattern: '*prod.test/*',
        redirectTo: 'https://stg.test/*',
        folder: '',
      ),
    ];

    // 搜索匹配名称 / URL / 重定向目标 / 文件夹
    expect(
      filterRewriteRules(
        rules: rules,
        folders: folders,
        selectedFolder: '__ALL__',
        query: 'stg.test',
      ).map((e) => e.id),
      ['r3'],
    );
    expect(
      filterRewriteRules(
        rules: rules,
        folders: folders,
        selectedFolder: '联调',
        query: 'user',
      ).map((e) => e.id),
      ['r2'],
    );

    // 同文件夹内上移优先级
    final moved = moveRewriteRuleInFolder(
      rules: rules,
      folders: folders,
      ruleId: 'r2',
      dir: -1,
    );
    expect(moved, true);
    expect(rules.map((e) => e.id).toList(), ['r2', 'r1', 'r3']);

    // 导出 .config v2 格式并重新导入（重名自动加全角序号）
    final exported = exportRewriteConfigJson(
      enabled: true,
      folders: folders,
      rules: rules,
    );
    final decoded = jsonDecode(exported) as Map<String, dynamic>;
    expect(decoded['_type'], 'qing-rewrite');
    expect(decoded['_version'], 2);
    expect((decoded['items'] as List).length, 3);

    final imported = importRewriteConfigJson(
      rawText: exported,
      existingFolders: folders,
      existingRules: rules,
    );
    expect(imported.ok, true);
    expect(imported.importedCount, 3);
    expect(imported.folders, contains('联调（1）'));
    expect(imported.rules.length, 6);
    expect(imported.rules.any((r) => r.name == '登录 Mock（1）'), true);
  });

  test('动态模板校验、智能替换、正文类型保留与剪贴板 Header 解析', () {
    expect(normRewriteBodyType('json'), 'json');
    expect(normRewriteBodyType('xml'), 'xml');
    expect(normRewriteBodyType('html'), 'html');
    expect(normRewriteBodyType('dynamic'), 'dynamic');
    expect(normRewriteBodyType('none'), 'empty');

    expect(
      validateDynamicTemplateJson(
        '{"code":0,"success":{{req.data.waybill_no | list}}}',
      ),
      isNull,
    );
    expect(
      validateDynamicTemplateJson('{invalid json', isRequest: true),
      isNotNull,
    );

    final rep = smartReplaceDynamicBody(
      bodyText: '{"code":0,"data":{"success":["YT12345"]}}',
      targetValue: 'YT12345',
      expr: '{{req.data.waybill_no | list}}',
      useList: true,
    );
    expect(rep.count, 1);
    expect(
      rep.text,
      '{"code":0,"data":{"success":{{req.data.waybill_no | list}}}}',
    );

    final hdrs = parseClipboardHeaders(
      'HTTP/1.1 200 OK\nContent-Type: application/json\nX-Trace: abc',
    );
    expect(hdrs.length, 2);
    expect(hdrs.first.name, 'Content-Type');
    expect(hdrs.last.value, 'abc');

    final jsonHdrs = parseClipboardHeaders('{"Authorization":"Bearer 1"}');
    expect(jsonHdrs.length, 1);
    expect(jsonHdrs.first.name, 'Authorization');

    // 静态类型引用确保双助手组件参与编译检查
    expect(RewriteDynamicAssistSheet, isNotNull);
    expect(RewriteModifyAssistSheet, isNotNull);
  });
}
