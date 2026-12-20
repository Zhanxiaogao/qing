import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:qing_mobile/core/code_generator.dart';
import 'package:qing_mobile/core/kernel_api.dart';
import 'package:qing_mobile/core/kernel_api_ext.dart';
import 'package:qing_mobile/core/rewrite_helpers.dart';
import 'package:qing_mobile/pages/auto_highlight_page.dart';
import 'package:qing_mobile/pages/breakpoint_page.dart';
import 'package:qing_mobile/pages/capture_list_page.dart';
import 'package:qing_mobile/pages/cert_page.dart';
import 'package:qing_mobile/pages/collab_page.dart';
import 'package:qing_mobile/pages/composer_page.dart';
import 'package:qing_mobile/pages/flow_detail_page.dart';
import 'package:qing_mobile/pages/flow_diff_page.dart';
import 'package:qing_mobile/pages/gateway_page.dart';
import 'package:qing_mobile/pages/history_page.dart';
import 'package:qing_mobile/pages/rewrite_page.dart';
import 'package:qing_mobile/pages/settings_page.dart';
import 'package:qing_mobile/pages/ssl_proxying_page.dart';
import 'package:qing_mobile/pages/throttle_page.dart';
import 'package:qing_mobile/pages/tools_page.dart';
import 'package:qing_mobile/pages/upstream_proxy_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/widgets/qing_ui_kit.dart';
import 'package:qing_mobile/theme/qing_theme.dart';
import 'package:qing_mobile/l10n/generated/app_localizations.dart';

const _nativeChannel = MethodChannel('com.qing.proxy/native');

FlowItem _makeRichFlow({
  String id = 'f-101',
  bool isWs = false,
  bool isSse = false,
}) {
  return FlowItem.fromJson({
    'id': id,
    'method': isWs ? 'GET' : 'POST',
    'scheme': 'https',
    'host': 'api-very-long-subdomain.example-service.internal',
    'path': '/v2/orders/checkout?channel=app&trace_id=abc1234567890&lang=zh-CN',
    'url':
        'https://api-very-long-subdomain.example-service.internal/v2/orders/checkout?channel=app&trace_id=abc1234567890&lang=zh-CN',
    'statusCode': isWs ? 101 : 200,
    'statusText': isWs ? 'Switching Protocols' : 'OK',
    'protocol': 'HTTP/2.0',
    'reqSize': 512,
    'respSize': 4096,
    'durationMs': 148,
    'time': DateTime.now().toIso8601String(),
    'respContentType': isSse
        ? 'text/event-stream'
        : 'application/json; charset=utf-8',
    'reqContentType': 'application/x-www-form-urlencoded; charset=utf-8',
    'appPackage': 'com.example.shop',
    'appName': '测试商城',
    'rewritten': true,
    'replayed': true,
    'highlight': 'amber',
    'read': false,
    'remark': '核心结算链路验证用例备注文本',
    'isWebSocket': isWs,
    'isSSE': isSse,
    'sseCount': isSse ? 4 : 0,
    'gatewayAction': 'bypass',
    'gatewayRule': '测试网关放行规则',
    'interceptors': ['rewrite', 'throttle'],
    'interceptorHits': [
      {
        'kind': 'rewrite',
        'rule': '修改表单 JSON 价格',
        'phase': 'request',
        'summary': 'formJsonSet data.amount=1',
      },
    ],
    'notes': ['[rewrite] matched rule #1', '[throttle] delay 120ms'],
    'reqHeaders': [
      ['Content-Type', 'application/x-www-form-urlencoded; charset=utf-8'],
      ['Cookie', 'sid=xyz987; theme=dark'],
      ['X-Trace-Id', 'trace-9988776655'],
    ],
    'respHeaders': [
      ['Content-Type', 'application/json; charset=utf-8'],
      ['Set-Cookie', 'token=abc123; Path=/; Domain=.example.com; Secure; HttpOnly; SameSite=Lax'],
      ['X-Upstream-Server', 'edge-sh-01'],
    ],
    'reqTrailers': [
      ['X-Checksum', 'sha256-req'],
    ],
    'respTrailers': [
      ['Grpc-Status', '0'],
    ],
    'earlyHints': [
      {
        'statusCode': 103,
        'headers': [
          ['Link', '</static/app.js>; rel=preload; as=script'],
        ],
      },
    ],
    'reqBody':
        'app_id=20005&data=%7B%22amount%22%3A99%2C%22vip%22%3Atrue%7D&client=android',
    'respBody': '{"code":0,"message":"ok","data":{"orderId":"ORD-20261218","paid":true}}',
    'serverIP': '10.0.0.8',
    'serverPort': 443,
    'clientIP': '127.0.0.1',
    'clientPort': 54321,
    'reqStartMs': 1000,
    'reqEndMs': 1020,
    'respStartMs': 1100,
    'respEndMs': 1148,
    'tls': {
      'version': 'TLS 1.3',
      'cipherSuite': 'TLS_AES_128_GCM_SHA256',
      'alpn': 'h2',
      'serverName': 'api-very-long-subdomain.example-service.internal',
      'serverCert': {
        'subject': 'CN=*.example-service.internal',
        'issuer': 'CN=Qing Root CA',
        'notBefore': '2026-01-01',
        'notAfter': '2036-01-01',
        'dnsNames': ['*.example-service.internal', 'example-service.internal'],
      },
    },
  });
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, (call) async {
      switch (call.method) {
        case 'getStatus':
          return <String, dynamic>{
            'coreRunning': false,
            'capturing': false,
            'tunRunning': false,
            'apiAddr': '127.0.0.1:0',
            'proxyAddr': '127.0.0.1:0',
            'batteryOptIgnored': false,
            'notificationGranted': false,
          };
        case 'getPrefs':
          return <String, dynamic>{
            'mode': 'collaborative',
            'collabAddr': '192.168.1.100:8888',
            'activeDesktopId': 'd1',
            'desktops': [
              {
                'id': 'd1',
                'defaultName': 'WORKSTATION-PRO-DESKTOP-01',
                'customName': '主力开发调试机-超长备注名称测试',
                'proxyAddr': '192.168.1.100:8888',
                'uiPort': 9001,
                'isQingDesktop': true,
              },
            ],
          };
        case 'getCertStatus':
          return <String, dynamic>{
            'release': '15',
            'rootFramework': 'Magisk',
            'hasRoot': true,
            'moduleInstalled': true,
            'currentCAInModule': true,
            'systemInstalled': true,
            'effectiveVia': 'module',
            'moduleVersion': 'v2.1',
            'caHashFile': 'a1b2c3d4.0',
            'caNotAfter': '2036-01-01',
            'sha256': 'AABBCCDDEEFF00112233445566778899',
            'desktopCerts': [
              {
                'id': 'd1',
                'displayName': '主力开发调试机-超长备注名称测试',
                'proxyAddr': '192.168.1.100:8888',
                'caHashFile': '11223344.0',
                'effectiveInstalled': false,
                'effectiveVia': '',
              },
            ],
          };
        case 'discoverDesktops':
          return '{"desktops":[{"name":"DEV-DESKTOP-LONG-NAME","address":"192.168.1.100:8888","uiPort":9001,"capturing":true}]}';
        case 'savePrefs':
          return <String, dynamic>{
            'mode': 'collaborative',
            'collabAddr': '192.168.1.100:8888',
            'activeDesktopId': 'd1',
            'desktops': [
              {
                'id': 'd1',
                'defaultName': 'WORKSTATION-PRO-DESKTOP-01',
                'customName': '主力开发调试机-超长备注名称测试',
                'proxyAddr': '192.168.1.100:8888',
                'uiPort': 9001,
                'isQingDesktop': true,
              },
            ],
          };
        default:
          return <String, dynamic>{'ok': true};
      }
    });
  });

  tearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, null);
  });

  group('桌面端对齐核心模型与工具函数单测', () {
    test('FlowItem 完整解析高亮/已阅/备注/WS/SSE/TLS/拦截命中及 copyWith', () {
      final f = _makeRichFlow();
      expect(f.highlight, 'amber');
      expect(f.read, false);
      expect(f.remark, contains('核心结算'));
      expect(f.gatewayAction, 'bypass');
      expect(f.hasInterceptors, true);
      expect(f.interceptorHits.length, 1);
      expect(f.earlyHints.length, 1);
      expect(f.reqTrailers.first[0], 'X-Checksum');
      expect(f.respTrailers.first[0], 'Grpc-Status');
      expect(f.tls?.version, 'TLS 1.3');
      expect(f.tls?.serverCert?.dnsNames.length, 2);

      final f2 = f.copyWith(highlight: 'green', read: true, remark: '已复核');
      expect(f2.highlight, 'green');
      expect(f2.read, true);
      expect(f2.remark, '已复核');
      expect(f2.host, f.host);
    });

    test('RewriteModifyOp 表单与表单内嵌 JSON 5 项动作协议往返及校验', () {
      final ops = [
        RewriteModifyOp(
          scope: 'body',
          action: 'formSet',
          key: 'app_id',
          value: '20005',
        ),
        RewriteModifyOp(
          scope: 'body',
          action: 'formReplace',
          key: 'client',
          pattern: 'android',
          replace: 'h5',
        ),
        RewriteModifyOp(
          scope: 'body',
          action: 'formRemove',
          key: 'ts',
        ),
        RewriteModifyOp(
          scope: 'body',
          action: 'formJsonSet',
          field: 'data',
          key: 'wayBillDatas[*].resType',
          value: '9',
          valueType: 'number',
          createMissing: false,
        ),
        RewriteModifyOp(
          scope: 'body',
          action: 'formJsonRemove',
          field: 'devDetail',
          key: 'dfp1_token',
        ),
      ];

      for (final op in ops) {
        final rt = RewriteModifyOp.fromJson(op.toJson());
        expect(rt.scope, 'body');
        expect(rt.action, op.action);
        expect(rt.field, op.field);
        expect(rt.key, op.key);
        expect(rt.summaryText, isNotEmpty);
      }

      final okRes = validateAndCleanModifyOps(
        allMods: ops,
        ruleType: 'modifyRequest',
        queryOn: false,
        headersOn: false,
        bodyOn: true,
      );
      expect(okRes.ok, true);
      expect(okRes.mods.length, 5);

      // 缺少外层字段名应报错拦截
      final missingField = validateAndCleanModifyOps(
        allMods: [
          RewriteModifyOp(
            scope: 'body',
            action: 'formJsonSet',
            field: '',
            key: 'a.b',
            value: '1',
            valueType: 'number',
          ),
        ],
        ruleType: 'modifyRequest',
        queryOn: false,
        headersOn: false,
        bodyOn: true,
      );
      expect(missingField.ok, false);
      expect(missingField.errorScope, 'body');
    });

    test('code_generator Cookie/Set-Cookie/Form/Query/5语言代码生成与断点配置往返', () {
      final reqCookies = parseRequestCookies(const [
        ['Cookie', 'a=1; b=hello%20world; flag'],
      ]);
      expect(reqCookies.length, 3);
      expect(reqCookies[0], ('a', '1'));
      expect(reqCookies[2], ('flag', ''));

      final setCookies = parseResponseSetCookies(const [
        [
          'Set-Cookie',
          'sid=xyz; Domain=.qing.dev; Path=/; Max-Age=3600; SameSite=Strict; Secure; HttpOnly',
        ],
      ]);
      expect(setCookies.length, 1);
      expect(setCookies.first.name, 'sid');
      expect(setCookies.first.secure, true);
      expect(setCookies.first.httpOnly, true);
      expect(setCookies.first.attrsSummary, contains('SameSite=Strict'));

      const formRaw =
          'app_id=100&data=%7B%22vip%22%3Atrue%7D&msg=%E4%B8%AD%E6%96%87';
      final parsedForm = parseUrlEncodedForm(formRaw);
      expect(parsedForm.length, 3);
      expect(parsedForm[1].key, 'data');
      expect(parsedForm[1].isJson, true);
      expect(parsedForm[2].value, '中文');

      final encodedForm = encodeUrlEncodedForm([
        ('k1', 'v1', true),
        ('skip', 'v2', false),
        ('data', '{"a":1}', true),
      ]);
      expect(encodedForm, contains('k1=v1'));
      expect(encodedForm, isNot(contains('skip=')));

      final (baseUrl, qParams) =
          splitUrlQuery('https://example.com/api?a=1&b=hello%20qing#frag');
      expect(baseUrl, 'https://example.com/api');
      expect(qParams, [('a', '1'), ('b', 'hello qing')]);

      final composed = composeUrlWithQuery(baseUrl, [
        ('a', '2', true),
        ('off', '9', false),
      ]);
      expect(composed, 'https://example.com/api?a=2');

      for (final target in CodeGenTarget.values) {
        final code = generateRequestCode(
          target: target,
          method: 'POST',
          url: 'https://api.example.com/v1/items',
          headers: const [
            ['Content-Type', 'application/json'],
            ['X-Token', 'abc'],
          ],
          body: '{"id":1}',
        );
        if (target == CodeGenTarget.nodeNative ||
            target == CodeGenTarget.pythonNative) {
          expect(code, contains('api.example.com'));
          expect(code, contains('/v1/items'));
        } else {
          expect(code, contains('https://api.example.com/v1/items'));
        }
        expect(code, contains('X-Token'));
      }

      final bpStore = BreakpointStoreData(
        enabled: true,
        folders: ['支付链路'],
        items: [
          BreakpointRule(
            id: 'bp-1',
            name: '拦截下单',
            urlPattern: '*checkout*',
            method: 'POST',
            onRequest: true,
            onResponse: false,
            folder: '支付链路',
          ),
        ],
      );
      final cfgJson = exportBreakpointsConfigJson(
        folders: bpStore.folders,
        items: bpStore.items,
      );
      final imported = importBreakpointsConfigJson(
        rawText: cfgJson,
        existingFolders: const [],
        existingItems: const [],
      );
      expect(imported.ok, true);
      expect(imported.items.length, 1);
      expect(imported.items.first.folder, '支付链路');
    });

    test('CaptureController 新增 WS/SSE/高亮/拦截/方法筛选正常', () {
      final ctrl = CaptureController();
      ctrl.applyIncomingBatch([
        _makeRichFlow(id: 'f-1', isWs: false),
        _makeRichFlow(id: 'f-2', isWs: true),
        _makeRichFlow(id: 'f-3', isSse: true),
      ]);

      ctrl.setQuickFilter('ws');
      expect(ctrl.filteredFlows.map((e) => e.id).toList(), ['f-2']);

      ctrl.setQuickFilter('sse');
      expect(ctrl.filteredFlows.map((e) => e.id).toList(), ['f-3']);

      ctrl.setQuickFilter('highlighted');
      expect(ctrl.filteredFlows.length, 3);

      ctrl.setQuickFilter('all');
      ctrl.setMethodFilter('GET');
      expect(ctrl.filteredFlows.map((e) => e.id).toList(), ['f-2']);
      ctrl.dispose();
    });

    test('21 语言代码生成含特殊字符转义 + Multipart/JWT/GraphQL/MsgPack/Diff 纯函数校验', () {
      expect(CodeGenTarget.values.length, 21);
      for (final t in CodeGenTarget.values) {
        final code = generateRequestCode(
          target: t,
          method: 'POST',
          url: 'https://api.example.com/v1/pay?a=1',
          headers: const [
            ['Content-Type', 'application/json'],
            ['X-Var', r'$token'],
          ],
          body: '{"msg":"line1\\nline2","price":r"\$10"}',
        );
        expect(code.isNotEmpty, true);
        expect(code, contains('api.example.com'));
        if (t == CodeGenTarget.kotlinOkHttp) {
          expect(code, contains(r'\$token'));
        } else if (t == CodeGenTarget.phpGuzzle) {
          expect(code, contains(r'\$10'));
        }
      }

      const mpRaw =
          '--abc123\r\nContent-Disposition: form-data; name="field1"\r\n\r\nhello\r\n'
          '--abc123\r\nContent-Disposition: form-data; name="file"; filename="a.txt"\r\nContent-Type: text/plain\r\n\r\nFILE\r\n'
          '--abc123--\r\n';
      final mp = parseMultipartBody(
        contentType: 'multipart/form-data; boundary=abc123',
        bodyText: mpRaw,
      );
      expect(mp.length, 2);
      expect(mp[0].name, 'field1');
      expect(mp[0].textValue, 'hello');
      expect(mp[1].isFile, true);
      expect(mp[1].fileName, 'a.txt');

      const fakeJwt =
          'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NSIsImV4cCI6MTk5OTk5OTk5OX0.sig';
      final jwt = tryDecodeJwt('Bearer $fakeJwt');
      expect(jwt, isNotNull);
      expect(jwt!.payload['sub'], '12345');

      final gql = tryParseGraphQL(
        'application/json',
        '{"operationName":"GetUser","query":"query GetUser { user { id } }","variables":{"id":1}}',
      );
      expect(gql, isNotNull);
      expect(gql!.operationName, 'GetUser');

      // MessagePack: fixmap(1) { fixstr("a"): positive fixint(7) }
      final mpDecoded = tryDecodeMessagePack(Uint8List.fromList([0x81, 0xa1, 0x61, 0x07]));
      expect(mpDecoded, {'a': 7});

      final diff = computeLineDiff('a\nb\nc', 'a\nx\nc');
      expect(diff.where((l) => l.kind == DiffKind.removed).length, 1);
      expect(diff.where((l) => l.kind == DiffKind.added).length, 1);

      final autoHl = AutoHighlightConfigData.fromJson({
        'enabled': true,
        'colors': {
          'red': {
            'status': ['5xx'],
          },
        },
      });
      expect(autoHl.enabled, true);
      expect(autoHl.colors['red']?.status, ['5xx']);
    });

    test('BpPartItem 与 PendingBreakpointItem multipart 分段解析校验', () {
      final bp = PendingBreakpointItem.fromJson({
        'id': 'bp-101',
        'phase': 'request',
        'reqBodyKind': 'multipart',
        'reqBodyInline': false,
        'reqParts': [
          {
            'index': 0,
            'name': 'meta',
            'contentType': 'application/json',
            'size': 42,
            'origSize': 42,
            'isText': true,
          },
          {
            'index': 1,
            'name': 'file',
            'filename': 'avatar.png',
            'contentType': 'image/png',
            'size': 2048,
            'origSize': 4096,
            'isImage': true,
            'replaced': true,
            'replacedSize': 2048,
            'replacedName': 'new.png',
          },
        ],
        'respParts': [
          {
            'index': 0,
            'name': 'chunk',
            'contentType': 'application/octet-stream',
            'size': 128,
          },
        ],
      });
      expect(bp.reqParts.length, 2);
      expect(bp.reqParts[0].name, 'meta');
      expect(bp.reqParts[0].isText, true);
      expect(bp.reqParts[1].filename, 'avatar.png');
      expect(bp.reqParts[1].isImage, true);
      expect(bp.reqParts[1].replaced, true);
      expect(bp.reqParts[1].origSize, 4096);
      expect(bp.respParts.length, 1);
      expect(bp.respParts[0].contentType, 'application/octet-stream');
    });

    test('P0 契约回归：AutoHighlight 解包 / Upstream state / Gateway extra / MsgPack 防 OOM / OkHttp 空体', () {
      // 1. Go /api/autohighlight 顶层 colors 是数组，真实规则在 config 中
      final ah = AutoHighlightConfigData.fromJson({
        'config': {
          'enabled': true,
          'colors': {
            'red': {
              'status': ['5xx'],
            },
          },
        },
        'colors': ['red', 'yellow'],
      });
      expect(ah.enabled, true);
      expect(ah.colors['red']?.status, ['5xx']);

      // 2. UpstreamStatusData 依据 state 推导 healthy，且 mode 规范化为 allow / bypass
      final upOk = UpstreamStatusData.fromJson({'enabled': true, 'state': 'ok', 'mode': 'all'});
      expect(upOk.healthy, true);
      expect(upOk.mode, 'allow');
      final upDeg = UpstreamStatusData.fromJson({'enabled': true, 'state': 'degraded', 'mode': 'bypass'});
      expect(upDeg.healthy, false);
      expect(upDeg.mode, 'bypass');
      final upFail = UpstreamStatusData.fromJson({'enabled': true, 'state': 'failed'});
      expect(upFail.healthy, false);

      // 3. GatewayConfigData / GatewayEntryItem 保留未知扩展字段
      final gw = GatewayConfigData.fromJson({
        'enabled': true,
        'migratedLegacy': true,
        'gateways': [
          {
            'id': 'gw-1',
            'name': 'block',
            'layer': 'l7',
            'action': 'block',
            'ruleType': 'domain',
            'collapsed': true,
            'migratedFrom': 'old-1',
          },
        ],
      });
      final gwJson = gw.toJson();
      expect(gwJson['migratedLegacy'], true);
      final firstGw = (gwJson['gateways'] as List).first as Map<String, dynamic>;
      expect(firstGw['collapsed'], true);
      expect(firstGw['migratedFrom'], 'old-1');

      // 4. tryDecodeMessagePack 恶意 0xdd/0xdf 长度前缀防 OOM
      expect(
        tryDecodeMessagePack(Uint8List.fromList([0xdd, 0x7f, 0xff, 0xff, 0xff])),
        isNull,
      );
      expect(
        tryDecodeMessagePack(Uint8List.fromList([0xdf, 0x7f, 0xff, 0xff, 0xff])),
        isNull,
      );

      // 5. OkHttp 空体 POST 生成非 null 空 RequestBody；javaHttpClient 生成 noBody()
      final javaOk = generateRequestCode(
        target: CodeGenTarget.javaOkHttp,
        method: 'POST',
        url: 'https://api.example.com/ping',
        headers: const [],
        body: '',
      );
      expect(javaOk, contains('RequestBody.create("", null)'));
      expect(javaOk, contains('.method("POST", body)'));

      final ktOk = generateRequestCode(
        target: CodeGenTarget.kotlinOkHttp,
        method: 'PUT',
        url: 'https://api.example.com/ping',
        headers: const [],
        body: '',
      );
      expect(ktOk, contains('"".toRequestBody(null)'));
      expect(ktOk, contains('.method("PUT", body)'));

      final javaHttp = generateRequestCode(
        target: CodeGenTarget.javaHttpClient,
        method: 'GET',
        url: 'https://api.example.com/ping',
        headers: const [],
        body: '',
      );
      expect(javaHttp, contains('BodyPublishers.noBody()'));
    });

    testWidgets('QingJsonTreeView 折叠全部真正收起根节点', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          home: Scaffold(
            body: SingleChildScrollView(
              child: QingJsonTreeView(
                data: const {
                  'user': {'name': 'qing', 'role': 'admin'},
                },
              ),
            ),
          ),
        ),
      );
      expect(find.textContaining('admin', findRichText: true), findsOneWidget);
      await tester.tap(find.text('折叠全部'));
      await tester.pump();
      expect(find.textContaining('admin', findRichText: true), findsNothing);
    });
  });

  group('360x800 窄屏双主题零 RenderFlex 溢出布局验证', () {
    Future<void> pumpAndAssertNoOverflow(
      WidgetTester tester,
      Widget page, {
      required Brightness brightness,
      Color accent = kDefaultAccentColor,
    }) async {
      tester.view.physicalSize = const Size(360, 800);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final errors = <FlutterErrorDetails>[];
      final prevHandler = FlutterError.onError;
      FlutterError.onError = (details) {
        errors.add(details);
      };
      try {
        final theme = buildQingTheme(accent, brightness);
        await tester.pumpWidget(
          MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
            debugShowCheckedModeBanner: false,
            theme: theme,
            home: page,
          ),
        );
        await tester.pump(const Duration(milliseconds: 250));
      } finally {
        FlutterError.onError = prevHandler;
      }

      final layoutErrors = errors.where((e) {
        final msg = e.exceptionAsString();
        return msg.contains('overflowed') ||
            msg.contains('RenderFlex') ||
            msg.contains('hasSize');
      }).toList();
      expect(
        layoutErrors,
        isEmpty,
        reason:
            '发现布局溢出 (${brightness.name}): ${layoutErrors.map((e) => e.exceptionAsString()).join('\n')}',
      );
    }

    testWidgets('CaptureListPage 在 360dp 亮暗双主题下零溢出', (tester) async {
      final ctrl = CaptureController();
      ctrl.applyIncomingBatch([
        _makeRichFlow(id: 'f-1'),
        _makeRichFlow(id: 'f-2', isWs: true),
        _makeRichFlow(id: 'f-3', isSse: true),
      ]);
      addTearDown(ctrl.dispose);

      await pumpAndAssertNoOverflow(
        tester,
        CaptureListPage(
          ctrl: ctrl,
          onOpenCollabTab: () {},
          onOpenCertTab: () {},
        ),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        CaptureListPage(
          ctrl: ctrl,
          onOpenCollabTab: () {},
          onOpenCertTab: () {},
        ),
        brightness: Brightness.dark,
        accent: const Color(0xFF057AFF),
      );
    });

    testWidgets('FlowDetailPage (HTTP + WS) 在 360dp 亮暗双主题下零溢出', (tester) async {
      final ctrl = CaptureController();
      addTearDown(ctrl.dispose);
      final httpFlow = _makeRichFlow(id: 'f-10');
      final wsFlow = _makeRichFlow(id: 'f-11', isWs: true);

      await pumpAndAssertNoOverflow(
        tester,
        FlowDetailPage(
          flowSummary: httpFlow,
          ctrl: ctrl,
          preloadedFull: true,
        ),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        FlowDetailPage(
          flowSummary: wsFlow,
          ctrl: ctrl,
          preloadedFull: true,
        ),
        brightness: Brightness.dark,
      );
    });

    testWidgets('ComposerPage / HistoryPage / SettingsPage / ToolsPage 360dp 零溢出',
        (tester) async {
      final ctrl = CaptureController();
      final themeCtrl = ThemeController();
      addTearDown(ctrl.dispose);
      addTearDown(themeCtrl.dispose);
      final flow = _makeRichFlow();

      await pumpAndAssertNoOverflow(
        tester,
        ComposerPage(ctrl: ctrl, initialFlow: flow),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        HistoryPage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
      await pumpAndAssertNoOverflow(
        tester,
        SettingsPage(ctrl: ctrl, themeCtrl: themeCtrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        ToolsPage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
    });

    testWidgets('规则页与协同/证书页在 360dp 窄屏零溢出', (tester) async {
      final ctrl = CaptureController();
      addTearDown(ctrl.dispose);

      await pumpAndAssertNoOverflow(
        tester,
        RewritePage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        BreakpointPage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        BreakpointPage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
      await pumpAndAssertNoOverflow(
        tester,
        GatewayPage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        ThrottlePage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
      // 让 CollabPage 实际渲染多桌面端协同启用卡片，验证 360dp 窄屏无溢出
      await ctrl.updatePrefs({'mode': 'collaborative'});
      await pumpAndAssertNoOverflow(
        tester,
        CollabPage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        CertPage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
      await pumpAndAssertNoOverflow(
        tester,
        AutoHighlightPage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        SslProxyingPage(ctrl: ctrl),
        brightness: Brightness.dark,
      );
      await pumpAndAssertNoOverflow(
        tester,
        UpstreamProxyPage(ctrl: ctrl),
        brightness: Brightness.light,
      );
      await pumpAndAssertNoOverflow(
        tester,
        FlowDiffPage(
          ctrl: ctrl,
          leftSummary: _makeRichFlow(id: 'diff-1'),
          rightSummary: _makeRichFlow(id: 'diff-2'),
        ),
        brightness: Brightness.dark,
      );
    });
  });
}
