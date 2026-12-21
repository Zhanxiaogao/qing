import 'package:flutter/material.dart';
import 'package:qing_mobile/l10n/generated/app_localizations.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:qing_mobile/pages/settings/appearance_settings_page.dart';
import 'package:qing_mobile/pages/settings/capture_settings_page.dart';
import 'package:qing_mobile/pages/settings/engine_diagnostics_page.dart';
import 'package:qing_mobile/pages/settings/network_settings_page.dart';
import 'package:qing_mobile/pages/settings/system_permissions_settings_page.dart';
import 'package:qing_mobile/pages/settings_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/state/update_controller.dart';
import 'package:qing_mobile/theme/qing_theme.dart';
import 'package:qing_mobile/widgets/glass_nav_bar.dart';

const _nativeChannel = MethodChannel('com.qing.proxy/native');

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late Map<String, dynamic>? lastSavedPrefs;
  late bool mockBatteryIgnored;
  late bool mockNotifGranted;

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    lastSavedPrefs = null;
    mockBatteryIgnored = false;
    mockNotifGranted = false;

    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, (call) async {
      switch (call.method) {
        case 'getStatus':
          return <String, dynamic>{
            'coreRunning': false,
            'capturing': false,
            'tunRunning': false,
            'apiAddr': '127.0.0.1:9001',
            'proxyAddr': '127.0.0.1:8888',
            'batteryOptIgnored': mockBatteryIgnored,
            'notificationGranted': mockNotifGranted,
          };
        case 'getPrefs':
          return <String, dynamic>{
            'mode': 'standalone',
            'blockQuic': true,
            'dnsServer': '',
            'upstreamProxy': '',
            'filterMode': 'all',
            'filterPackages': <String>[],
          };
        case 'savePrefs':
          lastSavedPrefs = Map<String, dynamic>.from(call.arguments as Map);
          return <String, dynamic>{
            'mode': 'standalone',
            'blockQuic': lastSavedPrefs?['blockQuic'] ?? true,
            'dnsServer': lastSavedPrefs?['dnsServer'] ?? '',
            'upstreamProxy': lastSavedPrefs?['upstreamProxy'] ?? '',
            'filterMode': 'all',
            'filterPackages': <String>[],
          };
        case 'updateOverlayAccent':
          return <String, dynamic>{'ok': true};
        default:
          return <String, dynamic>{'ok': true};
      }
    });
  });

  tearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(_nativeChannel, null);
  });

  Future<void> pumpAndAssertNoOverflow(
    WidgetTester tester,
    Widget page, {
    required Brightness brightness,
  }) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final errors = <FlutterErrorDetails>[];
    final prevHandler = FlutterError.onError;
    FlutterError.onError = (details) {
      errors.add(details);
    };
    try {
      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          debugShowCheckedModeBanner: false,
          theme: buildQingTheme(kDefaultAccentColor, brightness),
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

  group('一级 SettingsPage 导航目录行为', () {
    testWidgets('权限缺失时显示置顶提醒条，且不包含重复上游代理输入框', (tester) async {
      final ctrl = CaptureController()
        ..batteryOptIgnored = false
        ..batteryOptDismissed = false
        ..notificationGranted = false;
      final themeCtrl = ThemeController();
      addTearDown(ctrl.dispose);
      addTearDown(themeCtrl.dispose);

      await pumpAndAssertNoOverflow(
        tester,
        SettingsPage(ctrl: ctrl, themeCtrl: themeCtrl),
        brightness: Brightness.light,
      );

      expect(find.text('后台防断连与通知权限待配置'), findsOneWidget);
      expect(find.text('去配置'), findsOneWidget);
      expect(find.text('抓包与协议'), findsOneWidget);
      expect(find.text('网络与 DNS'), findsOneWidget);
      expect(find.text('分应用抓包过滤'), findsOneWidget);
      expect(find.text('上游代理与预设'), findsOneWidget);
      expect(find.text('外观与主题'), findsOneWidget);
      expect(find.text('快捷方式与系统权限'), findsOneWidget);
      expect(find.text('内核状态与诊断'), findsOneWidget);
      expect(find.text('关于 Qing 抓包工具'), findsOneWidget);
      // 移除重复的「单体模式上游代理」输入框
      expect(find.textContaining('单体模式上游代理'), findsNothing);
      expect(find.byType(TextField), findsNothing);
    });

    testWidgets('权限全部就绪时隐藏顶部提醒条并显示「已就绪」', (tester) async {
      final ctrl = CaptureController()
        ..batteryOptIgnored = true
        ..notificationGranted = true;
      final themeCtrl = ThemeController();
      addTearDown(ctrl.dispose);
      addTearDown(themeCtrl.dispose);

      await pumpAndAssertNoOverflow(
        tester,
        SettingsPage(ctrl: ctrl, themeCtrl: themeCtrl),
        brightness: Brightness.dark,
      );

      expect(find.text('去配置'), findsNothing);
      expect(find.text('已就绪'), findsOneWidget);
    });

    testWidgets('点击一级页入口可正常跳转至对应二级页面', (tester) async {
      final ctrl = CaptureController()
        ..batteryOptIgnored = true
        ..notificationGranted = true;
      final themeCtrl = ThemeController();
      addTearDown(ctrl.dispose);
      addTearDown(themeCtrl.dispose);

      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
          home: SettingsPage(ctrl: ctrl, themeCtrl: themeCtrl),
        ),
      );
      await tester.pump(const Duration(milliseconds: 200));

      await tester.tap(find.text('抓包与协议'));
      await tester.pumpAndSettle();
      expect(find.byType(CaptureSettingsPage), findsOneWidget);
      expect(find.text('基础抓包与阅读'), findsOneWidget);

      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      expect(find.byType(SettingsPage), findsOneWidget);

      await tester.tap(find.text('网络与 DNS'));
      await tester.pumpAndSettle();
      expect(find.byType(NetworkSettingsPage), findsOneWidget);
      expect(find.text('上游 DNS 服务器'), findsOneWidget);
    });
  });

  group('5 个新建二级设置页 360dp 亮暗双主题零溢出', () {
    testWidgets('CaptureSettingsPage / NetworkSettingsPage / AppearanceSettingsPage / SystemPermissionsSettingsPage / EngineDiagnosticsPage',
        (tester) async {
      final ctrl = CaptureController()
        ..batteryOptIgnored = false
        ..notificationGranted = false;
      final themeCtrl = ThemeController();
      final updateCtrl = UpdateController();
      addTearDown(ctrl.dispose);
      addTearDown(themeCtrl.dispose);
      addTearDown(updateCtrl.dispose);

      final pages = <Widget>[
        CaptureSettingsPage(ctrl: ctrl),
        NetworkSettingsPage(ctrl: ctrl),
        AppearanceSettingsPage(themeCtrl: themeCtrl),
        SystemPermissionsSettingsPage(ctrl: ctrl),
        EngineDiagnosticsPage(ctrl: ctrl, updateCtrl: updateCtrl),
      ];

      for (final page in pages) {
        await pumpAndAssertNoOverflow(
          tester,
          page,
          brightness: Brightness.light,
        );
        await pumpAndAssertNoOverflow(
          tester,
          page,
          brightness: Brightness.dark,
        );
      }
    });
  });

  group('二级页交互功能', () {
    testWidgets('AppearanceSettingsPage 切换深色模式与强调色即时生效', (tester) async {
      final themeCtrl = ThemeController();
      addTearDown(themeCtrl.dispose);

      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
          home: AppearanceSettingsPage(themeCtrl: themeCtrl),
        ),
      );
      await tester.pump(const Duration(milliseconds: 200));

      await tester.tap(find.text('深色'));
      await tester.pump(const Duration(milliseconds: 100));
      expect(themeCtrl.themeMode, ThemeMode.dark);

      final blueTooltip = find.byTooltip('蓝色');
      await tester.ensureVisible(blueTooltip);
      await tester.tap(blueTooltip);
      await tester.pump(const Duration(milliseconds: 100));
      expect(themeCtrl.accentHex, '#057aff');
    });

    testWidgets('NetworkSettingsPage 点击 DNS 预设芯片保存 dnsServer', (tester) async {
      final ctrl = CaptureController();
      addTearDown(ctrl.dispose);

      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
          home: NetworkSettingsPage(ctrl: ctrl),
        ),
      );
      await tester.pump(const Duration(milliseconds: 200));

      await tester.tap(find.text('阿里 223.5.5.5'));
      await tester.pump(const Duration(milliseconds: 200));
      expect(lastSavedPrefs?['dnsServer'], '223.5.5.5');
    });

    testWidgets('主题全局关闭 Chip 勾选动画，QingSegmentedTabs 与 GlassFloatingNavBar 动画行为稳健', (tester) async {
      final lightTheme = buildQingTheme(kDefaultAccentColor, Brightness.light);
      final darkTheme = buildQingTheme(kDefaultAccentColor, Brightness.dark);
      expect(lightTheme.chipTheme.showCheckmark, isFalse);
      expect(darkTheme.chipTheme.showCheckmark, isFalse);

      String currentMode = 'local';
      int currentNav = 0;

      await tester.pumpWidget(
        MaterialApp(
          theme: lightTheme,
          home: StatefulBuilder(
            builder: (context, setState) => Scaffold(
              body: Column(
                children: [
                  QingSegmentedTabs<String>(
                    items: const [
                      ('local', 'Local'),
                      ('lan', 'LAN'),
                      ('adb', 'ADB'),
                    ],
                    selected: currentMode,
                    disabledValues: const {'lan'},
                    onChanged: (v) => setState(() => currentMode = v),
                  ),
                ],
              ),
              bottomNavigationBar: GlassFloatingNavBar(
                selectedIndex: currentNav,
                onSelected: (idx) => setState(() => currentNav = idx),
                items: const [
                  GlassNavItem(
                    icon: Icons.radar_outlined,
                    selectedIcon: Icons.radar_rounded,
                    label: 'Capture',
                  ),
                  GlassNavItem(
                    icon: Icons.settings_outlined,
                    selectedIcon: Icons.settings_rounded,
                    label: 'Settings',
                  ),
                ],
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 禁用的 LAN 项不可触发切换
      await tester.tap(find.text('LAN'));
      await tester.pump();
      expect(currentMode, 'local');

      // 可用的 ADB 项正常切换
      await tester.tap(find.text('ADB'));
      await tester.pump();
      expect(currentMode, 'adb');

      // 验证点击切换与弹簧收敛稳健无越界裁剪异常
      await tester.tap(find.text('Settings'));
      await tester.pumpAndSettle();
      expect(currentNav, 1);

      await tester.tap(find.text('Capture'));
      await tester.pumpAndSettle();
      expect(currentNav, 0);
    });

    testWidgets(
      'GlassFloatingNavBar 支持长按浮起拖拽实时切换、边缘阻尼回弹、角标与长语种标签',
      (tester) async {
        final dragStates = <bool>[];
        final switchedHistory = <int>[];
        int currentNav = 0;

        await tester.pumpWidget(
          MaterialApp(
            theme: buildQingTheme(kDefaultAccentColor, Brightness.dark),
            home: StatefulBuilder(
              builder: (context, setState) => Scaffold(
                extendBody: true,
                body: const SizedBox.expand(),
                bottomNavigationBar: GlassFloatingNavBar(
                  selectedIndex: currentNav,
                  onDragStateChanged: dragStates.add,
                  onSelected: (idx) {
                    switchedHistory.add(idx);
                    setState(() => currentNav = idx);
                  },
                  items: const [
                    GlassNavItem(
                      icon: Icons.radar_outlined,
                      selectedIcon: Icons.radar_rounded,
                      label: 'キャプチャ',
                    ),
                    GlassNavItem(
                      icon: Icons.construction_outlined,
                      selectedIcon: Icons.construction_rounded,
                      label: 'ツール',
                      badgeCount: 12,
                    ),
                    GlassNavItem(
                      icon: Icons.desktop_windows_outlined,
                      selectedIcon: Icons.desktop_windows_rounded,
                      label: '連携',
                    ),
                    GlassNavItem(
                      icon: Icons.verified_user_outlined,
                      selectedIcon: Icons.verified_user_rounded,
                      label: '証明書',
                    ),
                    GlassNavItem(
                      icon: Icons.settings_outlined,
                      selectedIcon: Icons.settings_rounded,
                      label: '設定',
                      showDot: true,
                    ),
                  ],
                ),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('12'), findsOneWidget);

        // 1. 长按非当前选中 Tab（第 4 个：証明書），触发浮起并直接切至该页
        final certCenter = tester.getCenter(find.text('証明書'));
        final holdGesture = await tester.startGesture(certCenter);
        await tester.pump(const Duration(milliseconds: 170));
        expect(dragStates, contains(true));
        expect(currentNav, 3);

        // 2. 按住状态下先向右下轻微纵向偏离并拖至最末项并越过右边缘，验证实时跟手与边缘橡皮筋回弹
        final settingsCenter = tester.getCenter(find.text('設定'));
        await holdGesture.moveTo(Offset(settingsCenter.dx + 40, settingsCenter.dy - 14));
        await tester.pump(const Duration(milliseconds: 32));
        expect(currentNav, 4);

        // 3. 持续向左滑回第 2 项（ツール），验证跨格实时切换
        final toolsCenter = tester.getCenter(find.text('ツール'));
        await holdGesture.moveTo(Offset(toolsCenter.dx, toolsCenter.dy + 12));
        await tester.pump(const Duration(milliseconds: 32));
        expect(currentNav, 1);

        // 4. 松手后弹簧收敛并通知结束拖拽
        await holdGesture.up();
        await tester.pumpAndSettle();
        expect(dragStates.last, isFalse);
        expect(currentNav, 1);
        expect(switchedHistory, containsAllInOrder([3, 4, 1]));

        // 5. 快速点击切回首项
        await tester.tap(find.text('キャプチャ'));
        await tester.pumpAndSettle();
        expect(currentNav, 0);
      },
    );
  });
}
