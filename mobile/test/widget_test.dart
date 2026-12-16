import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:qing_mobile/core/kernel_api.dart';
import 'package:qing_mobile/theme/qing_theme.dart';

void main() {
  test('默认主题强调色与桌面端一致为琥珀黄 #fcb334，且包含 16 色板', () {
    expect(kQingAccents.length, 16);
    expect(kQingAccents.first.hex, '#fcb334');
    expect(kDefaultAccentColor, const Color(0xFFFCB334));
    expect(inkOnAccent(kDefaultAccentColor), const Color(0xFF1A1610));
    expect(inkOnAccent(const Color(0xFF057AFF)), Colors.white);
  });

  test('FlowItem JSON 解析与 cURL 导出正确', () {
    final f = FlowItem.fromJson({
      'id': 'f-1',
      'method': 'POST',
      'scheme': 'https',
      'host': 'api.example.com',
      'path': '/v1/login',
      'url': 'https://api.example.com/v1/login',
      'statusCode': 200,
      'replayed': true,
      'rewritten': true,
      'appPackage': 'com.demo.app',
      'reqHeaders': [
        ['Content-Type', 'application/json'],
        ['Authorization', 'Bearer token123'],
      ],
      'reqBody': '{"user":"qing"}',
    });

    expect(f.isHttps, true);
    expect(f.replayed, true);
    expect(f.rewritten, true);
    expect(f.appPackage, 'com.demo.app');
    final curl = KernelApi.buildCurl(f);
    expect(curl, contains("-X POST"));
    expect(curl, contains("https://api.example.com/v1/login"));
    expect(curl, contains("Authorization: Bearer token123"));
    expect(curl, contains('--data-raw \'{"user":"qing"}\''));
  });

  test('M3 重写/断点/网关/限速模型 JSON 往返正确', () {
    final rw = RewriteRule(
      id: 'rw-1',
      name: '改写测试',
      kind: 'response',
      urlPattern: '*example.com*',
      target: 'body',
      bodyMatch: 'Example Domain',
      bodyReplace: 'Qing Domain',
    );
    final rw2 = RewriteRule.fromJson(rw.toJson());
    expect(rw2.bodyMatch, 'Example Domain');
    expect(rw2.bodyReplace, 'Qing Domain');
    expect(rw2.summaryText, contains('Qing Domain'));

    final bpStore = BreakpointStoreData(
      enabled: true,
      items: [
        BreakpointRule(
          id: 'bp-1',
          name: '拦截首页',
          urlPattern: '*example.com*',
          onRequest: true,
          onResponse: true,
        ),
      ],
    );
    final bp2 = BreakpointStoreData.fromJson(bpStore.toJson());
    expect(bp2.enabled, true);
    expect(bp2.items.length, 1);
    expect(bp2.items.first.onResponse, true);

    final gw = GatewayConfigData(
      enabled: true,
      gateways: [
        GatewayEntryItem(
          id: 'gw-1',
          name: '屏蔽广告',
          layer: 'l7',
          action: 'block',
          ruleType: 'domain',
          rules: [GatewayMatchRule(url: 'ads.example.com')],
        ),
      ],
    );
    final gw2 = GatewayConfigData.fromJson(gw.toJson());
    expect(gw2.enabled, true);
    expect(gw2.gateways.first.rules.first.url, 'ads.example.com');

    final th = ThrottleConfigData(
      enabled: true,
      index: 0,
      profiles: [
        ThrottleProfileItem(
          id: 'th-1',
          name: '延时 800ms',
          host: 'example.com',
          mode: 'delay',
          reqDelayMinMs: 800,
          reqDelayMaxMs: 800,
        ),
      ],
    );
    final th2 = ThrottleConfigData.fromJson(th.toJson());
    expect(th2.enabled, true);
    expect(th2.profiles.first.reqDelayMinMs, 800);
  });

  test('协同规则聚合包 CollabRulesBundle 解析正确', () {
    final bundle = CollabRulesBundle.fromJson({
      'ok': true,
      'rewrite': {
        'enabled': true,
        'rules': [
          {'id': 'r1', 'name': '测试重写', 'urlPattern': '*api*'}
        ],
      },
      'breakpoints': {'enabled': true, 'folders': [], 'items': []},
      'pendingBreakpoints': 2,
      'gateway': {'enabled': false, 'folders': [], 'gateways': []},
      'throttle': {'enabled': true, 'profiles': [], 'index': -1},
    });
    expect(bundle.rewriteEnabled, true);
    expect(bundle.rewriteRules.length, 1);
    expect(bundle.pendingBreakpoints, 2);
    expect(bundle.throttle.enabled, true);
  });
}
