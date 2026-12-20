import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:qing_mobile/core/kernel_api.dart';
import 'package:qing_mobile/state/locale_controller.dart';
import 'package:qing_mobile/core/native_bridge.dart';
import 'package:qing_mobile/pages/app_filter_page.dart';
import 'package:qing_mobile/pages/breakpoint_page.dart';
import 'package:qing_mobile/pages/capture_list_page.dart';
import 'package:qing_mobile/pages/cert_page.dart';
import 'package:qing_mobile/pages/collab_page.dart';
import 'package:qing_mobile/pages/composer_page.dart';
import 'package:qing_mobile/pages/flow_detail_page.dart';
import 'package:qing_mobile/pages/gateway_page.dart';
import 'package:qing_mobile/pages/history_page.dart';
import 'package:qing_mobile/pages/rewrite_page.dart';
import 'package:qing_mobile/pages/throttle_page.dart';
import 'package:qing_mobile/pages/tools_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/widgets/confirm_dialog.dart';

FlowItem _makeFlow(String id, {int statusCode = 0, bool pending = true}) {
  return FlowItem(
    id: id,
    method: 'GET',
    scheme: 'https',
    host: 'example.test',
    path: '/$id',
    url: 'https://example.test/$id',
    statusCode: statusCode,
    pending: pending,
  );
}

void main() {
  setUp(() {
    LocaleController.updateEffectiveLocale(const Locale('zh'));
  });

  test('C07: 同批包含 start(A)+finish(A) 与 start(B)+finish(A) 不产生重复行', () {
    final ctrl = CaptureController();
    addTearDown(ctrl.dispose);

    // 场景1：空列表同批收到 start(A) 与 finish(A)
    ctrl.applyIncomingBatch([
      _makeFlow('f-1', statusCode: 0, pending: true),
      _makeFlow('f-1', statusCode: 200, pending: false),
    ]);
    expect(ctrl.allFlows.length, 1);
    expect(ctrl.allFlows.first.id, 'f-1');
    expect(ctrl.allFlows.first.statusCode, 200);
    expect(ctrl.allFlows.first.pending, false);

    // 场景2：已有 f-1(pending)，同批收到 start(f-3) 与 finish(f-2)
    ctrl.applyIncomingBatch([
      _makeFlow('f-2', statusCode: 0, pending: true),
    ]);
    ctrl.applyIncomingBatch([
      _makeFlow('f-3', statusCode: 0, pending: true),
      _makeFlow('f-2', statusCode: 201, pending: false),
    ]);
    final ids = ctrl.allFlows.map((e) => e.id).toList();
    expect(ids.toSet().length, ids.length);
    expect(ids, ['f-3', 'f-2', 'f-1']);
    final f2 = ctrl.allFlows.firstWhere((e) => e.id == 'f-2');
    expect(f2.statusCode, 201);
    expect(f2.pending, false);
  });

  test('C08: parseFlowSeq 正确解析 f-N 序号用于清空水位隔离', () {
    expect(CaptureController.parseFlowSeq('f-42'), 42);
    expect(CaptureController.parseFlowSeq('f-0'), 0);
    expect(CaptureController.parseFlowSeq('custom-1'), 0);
  });

  test('C18: FlowItem 解析 reqBodyRaw 与 reqTruncated 并正确回落 effectiveReqBodyBase64', () {
    final item = FlowItem.fromJson({
      'id': 'f-10',
      'method': 'POST',
      'scheme': 'https',
      'host': 'api.test',
      'path': '/bin',
      'url': 'https://api.test/bin',
      'statusCode': 200,
      'reqBodyRaw': 'AAECAw==',
      'reqTruncated': true,
    });
    expect(item.reqBodyRaw, 'AAECAw==');
    expect(item.effectiveReqBodyBase64, 'AAECAw==');
    expect(item.reqTruncated, true);
    // 静态编译类型覆盖全部修改页面
    expect(AppFilterPage, isNotNull);
    expect(BreakpointPage, isNotNull);
    expect(CaptureListPage, isNotNull);
    expect(CertPage, isNotNull);
    expect(CollabPage, isNotNull);
    expect(ComposerPage, isNotNull);
    expect(FlowDetailPage, isNotNull);
    expect(GatewayPage, isNotNull);
    expect(HistoryPage, isNotNull);
    expect(RewritePage, isNotNull);
    expect(ThrottlePage, isNotNull);
    expect(ToolsPage, isNotNull);
    expect(RulesLoadErrorView, isNotNull);
  });

  test('IPv6 与多种地址格式的端口推导保持主机完整', () {
    expect(replaceAddressPort('192.168.1.10:9000', 9001), '192.168.1.10:9001');
    expect(replaceAddressPort('[fe80::1]:9000', 9001), '[fe80::1]:9001');
    expect(replaceAddressPort('2001:db8::1', 9001), '[2001:db8::1]:9001');
    expect(replaceAddressPort('http://[::1]:9000/api', 9001), '[::1]:9001');
    expect(replaceAddressPort('myhost.local:8888', 9001), 'myhost.local:9001');
    expect(replaceAddressPort('', 9001), '');

    const desk = DesktopProfile(id: 'd1', proxyAddr: '[fd00::2]:9000');
    expect(desk.effectiveControlAddr, '[fd00::2]:9001');

    const prefs = CapturePrefs(collabAddr: '[fe80::a]:9000');
    expect(prefs.effectiveCollabControlAddr, '[fe80::a]:9001');
  });

  test('FlowDetailPage 安全 Base64 解码、复制回落与原始报文占位', () {
    expect(FlowDetailPage.tryDecodeBase64('AAECAw=='), [0, 1, 2, 3]);
    expect(FlowDetailPage.tryDecodeBase64('AAEC\nAw=='), [0, 1, 2, 3]);
    // 非法或截断 Base64 不抛异常
    expect(FlowDetailPage.tryDecodeBase64('***not-base64***'), isNull);
    expect(FlowDetailPage.tryDecodeBase64('ABC'), isNull);

    // 纯二进制正文复制在 auto 模式下回落为 Base64
    final copyAuto = FlowDetailPage.resolveCopyPayload(
      bodyText: '',
      bodyBase64: 'AAECAw==',
      viewMode: 'auto',
      hexFormatter: (b) => 'HEX:${b.length}',
    );
    expect(copyAuto, ('AAECAw==', '已复制 Base64 正文'));

    // Hex 视图下复制 Hex Dump
    final copyHex = FlowDetailPage.resolveCopyPayload(
      bodyText: '',
      bodyBase64: 'AAECAw==',
      viewMode: 'hex',
      hexFormatter: (b) => 'HEX:${b.length}',
    );
    expect(copyHex, ('HEX:4', '已复制 Hex 正文'));

    // 原始报文占位包含字节数和页签提示
    final placeholder = FlowDetailPage.formatBinaryRawPlaceholder(
      base64Text: 'AAECAw==',
      declaredSize: 4,
      tabLabel: '响应',
    );
    expect(placeholder, contains('4 B'));
    expect(placeholder, contains('响应'));
  });

  test('CaptureController 刷新流量连接失败时写入 flowsError', () async {
    final ctrl = CaptureController();
    addTearDown(ctrl.dispose);
    // 指向确定不可达端口，验证 refreshFlows 不再静默吞错
    ctrl.api.updateAddr('127.0.0.1:1');
    await ctrl.refreshFlows();
    expect(ctrl.flowsError, isNotNull);
    expect(ctrl.flowsError, contains('刷新流量列表失败'));
  });

  test('CaptureStatus 与电池/通知/协同连接状态解析与有效判定正确', () {
    final st = CaptureStatus.fromMap({
      'capturing': true,
      'coreRunning': true,
      'tunRunning': true,
      'mode': 'collaborative',
      'collabState': 'connecting',
      'batteryOptIgnored': false,
      'batteryBackgroundRestricted': false,
      'batteryOptDismissed': true,
      'notificationGranted': false,
    });
    expect(st.batteryOptIgnored, false);
    expect(st.batteryBackgroundRestricted, false);
    expect(st.batteryOptDismissed, true);
    expect(st.notificationGranted, false);
    expect(st.collabState, 'connecting');

    final ctrl = CaptureController();
    addTearDown(ctrl.dispose);
    // 默认未受限时，用户手动确认已开启即可视为就绪
    ctrl.batteryOptIgnored = false;
    ctrl.batteryBackgroundRestricted = false;
    ctrl.batteryOptDismissed = false;
    expect(ctrl.batteryOptEffectivelyOk, false);

    ctrl.batteryOptDismissed = true;
    expect(ctrl.batteryOptEffectivelyOk, true);

    // 若系统已强制后台受限，即使曾手动关闭提醒也必须重新提示
    ctrl.batteryBackgroundRestricted = true;
    expect(ctrl.batteryOptEffectivelyOk, false);

    // 系统标准白名单开启时恒为就绪
    ctrl.batteryOptIgnored = true;
    expect(ctrl.batteryOptEffectivelyOk, true);

    // 协同 connecting 阶段不算告警但应标记 isCollabConnecting
    ctrl.prefs = const CapturePrefs(mode: 'collaborative');
    ctrl.status = st;
    expect(ctrl.isCollabConnecting, true);
    expect(ctrl.hasCollabAlert, false);
  });
}
