import 'dart:convert';
import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:qing_mobile/core/native_bridge.dart';
import 'package:qing_mobile/pages/capture_list_page.dart';
import 'package:qing_mobile/pages/history_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/theme/qing_theme.dart';
import 'package:qing_mobile/widgets/history_storage_sheets.dart';
import 'package:qing_mobile/l10n/generated/app_localizations.dart';

const _nativeChannel = MethodChannel('com.qing.proxy/native');

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late HttpServer mockServer;
  late String mockAddr;
  late List<String> receivedRequests;
  late String mockMode;
  late bool mockAllFilesGranted;
  late String mockStoragePath;
  late String mockEffectiveStoragePath;
  late Map<String, dynamic> mockPickFolderResult;
  HttpOverrides? prevHttpOverrides;

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    receivedRequests = [];
    mockMode = 'standalone';
    mockAllFilesGranted = true;
    mockStoragePath = '';
    mockEffectiveStoragePath = '/data/user/0/com.qing.proxy/files/qing_core';
    mockPickFolderResult = <String, dynamic>{
      'ok': true,
      'pickedPath': '/storage/emulated/0/Documents/MyLogs',
      'resolvedPath': '/storage/emulated/0/Documents/MyLogs/Qing',
      'appendedQing': true,
    };
    prevHttpOverrides = HttpOverrides.current;
    HttpOverrides.global = null;

    mockServer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    mockAddr = '127.0.0.1:${mockServer.port}';
    mockServer.listen((req) async {
      final body = await utf8.decoder.bind(req).join();
      receivedRequests.add('${req.method} ${req.uri} $body');
      req.response.persistentConnection = false;
      req.response.headers.contentType = ContentType.json;
      if (req.uri.path == '/api/history/batches') {
        final now = DateTime.now().millisecondsSinceEpoch;
        req.response.write(jsonEncode({
          'batches': [
            {
              'id': 'cap-1',
              'name': '登录联调',
              'startedAt': now - 95000,
              'endedAt': now - 10000,
              'count': 12,
              'reason': '停止抓包',
              'star': true,
            },
            {
              'id': 'cap-2',
              'name': '',
              'startedAt': now - 5000,
              'endedAt': now - 1000,
              'count': 4,
              'reason': '自动保存',
              'star': false,
            },
          ],
          'stats': {
            'dir': '/data/user/0/com.qing.proxy/files/qing_core/history',
            'batches': 2,
            'flows': 16,
            'bytes': 20480,
            'retentionDays': 7,
          },
          'config': {
            'dir': '/data/user/0/com.qing.proxy/files/qing_core/history',
            'retentionDays': 7,
          },
        }));
      } else if (req.uri.path == '/api/proxy/config') {
        if (req.method == 'POST' && body.isNotEmpty) {
          final parsed = jsonDecode(body) as Map<String, dynamic>;
          mockStoragePath = (parsed['storagePath'] ?? '').toString();
          mockEffectiveStoragePath = mockStoragePath.isEmpty
              ? '/data/user/0/com.qing.proxy/files/qing_core'
              : mockStoragePath;
        }
        req.response.write(jsonEncode({
          'storagePath': mockStoragePath,
          'effectiveStoragePath': mockEffectiveStoragePath,
          'autoDecrypt': true,
          'maxFlows': 50000,
          'h2Enabled': true,
        }));
      } else if (req.uri.path == '/api/storage/stats') {
        req.response.write(jsonEncode({
          'ok': true,
          'root': '/data/user/0/com.qing.proxy/files/qing_core',
          'totalBytes': 40960,
          'bodies': {'bytes': 20480, 'files': 3},
          'history': {'bytes': 20480, 'files': 5},
        }));
      } else if (req.uri.path == '/api/history/config' && req.method == 'POST') {
        req.response.write(jsonEncode({
          'dir': '/data/user/0/com.qing.proxy/files/qing_core/history',
          'retentionDays': 14,
          'removed': 1,
        }));
      } else if (req.uri.path == '/api/history/clear') {
        req.response.write(jsonEncode({'removed': 1}));
      } else {
        req.response.write(jsonEncode({'ok': true}));
      }
      await req.response.close();
    });

    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, (call) async {
      switch (call.method) {
        case 'getStatus':
          return <String, dynamic>{
            'coreRunning': true,
            'capturing': false,
            'tunRunning': false,
            'mode': mockMode,
            'apiAddr': mockAddr,
            'proxyAddr': '127.0.0.1:19000',
            'batteryOptIgnored': true,
            'notificationGranted': true,
          };
        case 'getPrefs':
          return <String, dynamic>{
            'mode': mockMode,
            'blockQuic': true,
            'dnsServer': '',
            'upstreamProxy': '',
            'filterMode': 'all',
            'filterPackages': <String>[],
          };
        case 'getStoragePaths':
          return <String, String>{
            'internalDir': '/data/user/0/com.qing.proxy/files/qing_core',
            'externalDir':
                '/storage/emulated/0/Android/data/com.qing.proxy/files/qing_storage',
          };
        case 'hasAllFilesAccess':
          return <String, dynamic>{'granted': mockAllFilesGranted};
        case 'requestAllFilesAccess':
          mockAllFilesGranted = true;
          return <String, dynamic>{'granted': true, 'requested': true};
        case 'pickStorageFolder':
          return mockPickFolderResult;
        default:
          return <String, dynamic>{'ok': true};
      }
    });
  });

  tearDown(() async {
    HttpOverrides.global = prevHttpOverrides;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, null);
    await mockServer.close(force: true);
  });

  Future<CaptureController> buildCtrl() async {
    final ctrl = CaptureController();
    ctrl.status = await NativeBridge.getStatus();
    ctrl.prefs = CapturePrefs(mode: mockMode);
    ctrl.api.updateAddr(mockAddr);
    return ctrl;
  }

  Future<void> pumpUntilReady(WidgetTester tester, {int maxTicks = 20}) async {
    for (var i = 0; i < maxTicks; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 50)),
      );
      await tester.pump(const Duration(milliseconds: 80));
      if (find.byType(CircularProgressIndicator).evaluate().isEmpty) {
        await tester.pump(const Duration(milliseconds: 120));
        return;
      }
    }
  }

  Future<void> assertNoOverflow(
    WidgetTester tester,
    Widget child,
    Brightness brightness,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final errors = <FlutterErrorDetails>[];
    final prev = FlutterError.onError;
    FlutterError.onError = errors.add;
    try {
      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: buildQingTheme(kDefaultAccentColor, brightness),
          home: child,
        ),
      );
      await pumpUntilReady(tester);
    } finally {
      FlutterError.onError = prev;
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
      reason: layoutErrors.map((e) => e.exceptionAsString()).join('\n'),
    );
  }

  testWidgets('HistoryPage 360dp 双主题零溢出并展示概览、快捷操作与批次卡片', (tester) async {
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);

    for (final b in Brightness.values) {
      await assertNoOverflow(tester, HistoryPage(ctrl: ctrl), b);
      expect(find.text('历史记录'), findsOneWidget);
      expect(find.text('保留时间'), findsOneWidget);
      expect(find.text('自动保存历史'), findsOneWidget);
      expect(find.text('保存快照'), findsOneWidget);
      expect(find.text('登录联调'), findsOneWidget);
      expect(find.text('抓包'), findsOneWidget);
      expect(find.text('自动'), findsOneWidget);
    }
  });

  testWidgets('CaptureListPage 单体模式顶栏暴露直达历史按钮', (tester) async {
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);

    await assertNoOverflow(
      tester,
      CaptureListPage(
        ctrl: ctrl,
        onOpenCollabTab: () {},
        onOpenCertTab: () {},
      ),
      Brightness.dark,
    );
    expect(find.byTooltip('历史记录'), findsOneWidget);
  });

  testWidgets('HistoryPage 与 CaptureListPage 协同模式下均保留入口并标识本机来源',
      (tester) async {
    mockMode = 'collaborative';
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);

    await assertNoOverflow(
      tester,
      CaptureListPage(
        ctrl: ctrl,
        onOpenCollabTab: () {},
        onOpenCertTab: () {},
      ),
      Brightness.light,
    );
    expect(find.byTooltip('历史记录'), findsOneWidget);

    await assertNoOverflow(tester, HistoryPage(ctrl: ctrl), Brightness.light);
    expect(find.text('当前为协同模式 · 仅显示手机本机历史记录。'), findsOneWidget);
  });

  testWidgets('清空历史弹窗默认保留星标并可切换全清', (tester) async {
    bool? result;
    await tester.pumpWidget(
      MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
        theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
        home: Builder(
          builder: (ctx) => Scaffold(
            body: Center(
              child: ElevatedButton(
                onPressed: () async {
                  result = await showClearHistoryConfirmDialog(
                    ctx,
                    totalCount: 5,
                    starredCount: 2,
                  );
                },
                child: const Text('open'),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    expect(find.text('清理非星标'), findsOneWidget);
    await tester.tap(find.text('保留星标批次（推荐）'));
    await tester.pumpAndSettle();
    expect(find.text('全部清空'), findsOneWidget);
    await tester.tap(find.text('全部清空'));
    await tester.pumpAndSettle();
    expect(result, isFalse);
  });

  testWidgets('保留时间弹窗与存储目录弹窗窄屏零溢出', (tester) async {
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);

    await tester.pumpWidget(
      MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
        theme: buildQingTheme(kDefaultAccentColor, Brightness.dark),
        home: Builder(
          builder: (ctx) => Scaffold(
            body: Column(
              children: [
                ElevatedButton(
                  onPressed: () => showHistoryRetentionSheet(
                    ctx,
                    ctrl: ctrl,
                    currentDays: 7,
                  ),
                  child: const Text('ret'),
                ),
                ElevatedButton(
                  onPressed: () => showStorageDirectorySheet(
                    ctx,
                    ctrl: ctrl,
                    currentStoragePath: '',
                    effectiveStoragePath:
                        '/data/user/0/com.qing.proxy/files/qing_core',
                  ),
                  child: const Text('dir'),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('ret'));
    await tester.pumpAndSettle();
    expect(find.text('历史记录保留时间'), findsOneWidget);
    expect(find.text('自定义天数'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '14');
    await tester.tap(find.text('应用'));
    await pumpUntilReady(tester);
    expect(
      receivedRequests.any((r) => r.contains('POST /api/history/config')),
      isTrue,
      reason: 'received=$receivedRequests',
    );

    await tester.tap(find.text('dir'));
    for (var i = 0; i < 20; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 50)),
      );
      await tester.pump(const Duration(milliseconds: 80));
      if (find.text('数据存储目录').evaluate().isNotEmpty) break;
    }
    await tester.pumpAndSettle();
    expect(find.text('数据存储目录'), findsOneWidget);
    expect(find.text('内部私有目录（默认）'), findsOneWidget);
    expect(find.text('外部应用专属目录'), findsOneWidget);
    expect(find.text('自定义文件夹'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('自定义文件夹按需申请权限并自动衔接选择器与 Qing 子目录提示', (tester) async {
    mockAllFilesGranted = false;
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);
    await tester.binding.setSurfaceSize(const Size(360, 760));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
        theme: buildQingTheme(kDefaultAccentColor, Brightness.dark),
        home: Builder(
          builder: (ctx) => Scaffold(
            body: ElevatedButton(
              onPressed: () => showStorageDirectorySheet(
                ctx,
                ctrl: ctrl,
                currentStoragePath: '',
                effectiveStoragePath:
                    '/data/user/0/com.qing.proxy/files/qing_core',
              ),
              child: const Text('dir'),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('dir'));
    for (var i = 0; i < 20; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 50)),
      );
      await tester.pump(const Duration(milliseconds: 80));
      if (find.text('自定义文件夹').evaluate().isNotEmpty) break;
    }
    await tester.pumpAndSettle();
    await tester.tap(find.text('自定义文件夹'));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsNothing);

    await tester.tap(find.widgetWithText(FilledButton, '选择文件夹'));
    await tester.pumpAndSettle();
    expect(find.text('需要「所有文件访问权限」'), findsOneWidget);

    await tester.tap(find.text('前往授权'));
    await tester.pumpAndSettle();
    expect(
      find.text('/storage/emulated/0/Documents/MyLogs/Qing'),
      findsOneWidget,
    );
    expect(
      find.textContaining('已自动附加 Qing 子目录'),
      findsOneWidget,
    );
    expect(find.widgetWithText(FilledButton, '迁移并应用'), findsOneWidget);
  });

  testWidgets('权限失效时显示横幅并支持无迁移切回默认目录', (tester) async {
    mockAllFilesGranted = false;
    mockStoragePath = '/storage/emulated/0/Documents/Qing';
    mockEffectiveStoragePath = '/storage/emulated/0/Documents/Qing';
    final ctrl = await buildCtrl();
    addTearDown(ctrl.dispose);
    await tester.binding.setSurfaceSize(const Size(360, 760));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
        theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
        home: HistoryPage(ctrl: ctrl),
      ),
    );
    await pumpUntilReady(tester);

    expect(find.text('存储目录访问权限已失效'), findsOneWidget);
    expect(find.text('前往重新授权'), findsOneWidget);
    expect(find.text('切回默认目录'), findsOneWidget);

    await tester.tap(find.text('切回默认目录'));
    await tester.pumpAndSettle();
    expect(find.text('切回默认目录？'), findsOneWidget);
    await tester.tap(find.text('确认切回'));
    for (var i = 0; i < 20; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 50)),
      );
      await tester.pump(const Duration(milliseconds: 80));
      if (receivedRequests.any((r) => r.contains('POST /api/proxy/config'))) {
        break;
      }
    }
    await pumpUntilReady(tester);

    expect(
      receivedRequests.any(
        (r) =>
            r.contains('POST /api/proxy/config') &&
            r.contains('"skipMigration":true') &&
            r.contains('"storagePath":""'),
      ),
      isTrue,
      reason: 'received=$receivedRequests',
    );
    expect(find.text('存储目录访问权限已失效'), findsNothing);
  });
}
