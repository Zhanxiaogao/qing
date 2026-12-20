import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:qing_mobile/core/app_info.dart';
import 'package:qing_mobile/core/native_bridge.dart';
import 'package:qing_mobile/pages/about_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/state/update_controller.dart';
import 'package:qing_mobile/theme/qing_theme.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:qing_mobile/l10n/generated/app_localizations.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Semver 语义化版本比对', () {
    test('常规版本与 v 前缀、build 元数据', () {
      expect(Semver.compare('v1.0.1', '1.0.2'), -1);
      expect(Semver.compare('1.0.1+2', 'v1.0.1'), 0);
      expect(Semver.compare('v2.0.0', 'v1.9.9'), 1);
      expect(Semver.compare('v1.2', 'v1.2.0'), 0);
    });

    test('预发布版与正式版优先级', () {
      expect(Semver.compare('1.2.0-rc.1', '1.2.0'), -1);
      expect(Semver.compare('1.2.0-rc.1', '1.2.0-rc.2'), -1);
      expect(Semver.compare('1.2.0-alpha.1', '1.2.0-beta.1'), -1);
    });

    test('dev 构建识别', () {
      final devRes = Semver.checkNewer('dev', 'v1.0.2');
      expect(devRes.currentIsDev, true);
      expect(devRes.hasUpdate, false);

      final normal = Semver.checkNewer('1.0.1', 'v1.0.2');
      expect(normal.currentIsDev, false);
      expect(normal.hasUpdate, true);
    });
  });

  group('Release 产物分类与 ABI 推荐', () {
    final sampleAssets = <Map<String, dynamic>>[
      {
        'name': 'qing-v1.0.2-android-arm64-v8a.apk',
        'size': 28 * 1024 * 1024,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/qing-v1.0.2-android-arm64-v8a.apk',
      },
      {
        'name': 'qing-v1.0.2-android-x86_64-unsigned.apk',
        'size': 29 * 1024 * 1024,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/qing-v1.0.2-android-x86_64-unsigned.apk',
      },
      {
        'name': 'qing-v1.0.2-windows-amd64.zip',
        'size': 20 * 1024 * 1024,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/qing-v1.0.2-windows-amd64.zip',
      },
      {
        'name': 'SHA256SUMS.txt',
        'size': 1024,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/SHA256SUMS.txt',
      },
      {
        'name': 'LICENSE',
        'size': 1100,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/LICENSE',
      },
      {
        'name': 'THIRD_PARTY_NOTICES.md',
        'size': 12000,
        'browser_download_url':
            'https://github.com/qover12/qing/releases/download/v1.0.2/THIRD_PARTY_NOTICES.md',
      },
    ];

    test('arm64-v8a 设备仅推荐 arm64-v8a APK', () {
      final list = buildReleaseAssets(sampleAssets, const ['arm64-v8a']);
      final rec = list.where((a) => a.recommended).toList();
      expect(rec.length, 1);
      expect(rec.first.name, 'qing-v1.0.2-android-arm64-v8a.apk');
      expect(rec.first.unsigned, false);

      final checksums = list.where((a) => a.kind == 'checksum').toList();
      expect(checksums.map((e) => e.name), ['SHA256SUMS.txt']);

      final metas = list.where((a) => a.kind == 'meta').toList();
      expect(
        metas.map((e) => e.name),
        containsAll(['LICENSE', 'THIRD_PARTY_NOTICES.md']),
      );
    });

    test('x86_64 设备推荐 x86_64 且识别 unsigned', () {
      final list = buildReleaseAssets(sampleAssets, const ['x86_64']);
      final rec = list.where((a) => a.recommended).toList();
      expect(rec.length, 1);
      expect(rec.first.name, 'qing-v1.0.2-android-x86_64-unsigned.apk');
      expect(rec.first.unsigned, true);
    });
  });

  group('UpdateCheckResult 与 UpdateController', () {
    test('解析限流与草稿/预发布响应', () {
      final rate = UpdateCheckResult.fromNativeResponse(
        const {
          'ok': false,
          'statusCode': 429,
          'error': 'rate limited',
        },
        currentVersion: '1.0.1',
        supportedAbis: const ['arm64-v8a'],
      );
      expect(rate.ok, false);
      expect(rate.rateLimited, true);

      final pre = UpdateCheckResult.fromNativeResponse(
        const {
          'ok': true,
          'payload': {
            'tag_name': 'v1.1.0-beta.1',
            'prerelease': true,
          },
        },
        currentVersion: '1.0.1',
        supportedAbis: const ['arm64-v8a'],
      );
      expect(pre.ok, false);
    });

    test('24 小时节流、忽略版本与恢复提醒', () async {
      SharedPreferences.setMockInitialValues({});
      var checkCalls = 0;
      const ch = MethodChannel('com.qing.proxy/native');
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(ch, (call) async {
        if (call.method == 'getAppInfo') {
          return {
            'versionName': '1.0.1',
            'versionCode': 2,
            'packageName': 'com.qing.proxy',
            'supportedAbis': ['arm64-v8a'],
            'primaryAbi': 'arm64-v8a',
            'androidRelease': '15',
            'sdkInt': 35,
            'manufacturer': 'Google',
            'model': 'Pixel',
            'signingKind': 'release',
            'appIconPng': '',
          };
        }
        if (call.method == 'checkLatestRelease') {
          checkCalls++;
          return {
            'ok': true,
            'payload': {
              'tag_name': 'v1.0.2',
              'name': 'qing v1.0.2',
              'body': '### 新增\n- 支持 **检查更新**',
              'html_url': 'https://github.com/qover12/qing/releases/tag/v1.0.2',
              'published_at': '2026-12-19T00:00:00Z',
              'draft': false,
              'prerelease': false,
              'assets': [
                {
                  'name': 'qing-v1.0.2-android-arm64-v8a-unsigned.apk',
                  'size': 25 * 1024 * 1024,
                  'browser_download_url':
                      'https://github.com/qover12/qing/releases/download/v1.0.2/qing-v1.0.2-android-arm64-v8a-unsigned.apk',
                },
              ],
            },
          };
        }
        return null;
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(ch, null);
      });

      final ctrl = UpdateController();
      await ctrl.init(allowAutoCheck: true);
      expect(checkCalls, 1);
      expect(ctrl.pendingUpdateVersion, 'v1.0.2');
      expect(ctrl.hasVisibleUpdateBadge, true);

      // 24h 内再次调用 maybeAutoCheck 不应重复请求
      await ctrl.maybeAutoCheck();
      expect(checkCalls, 1);

      // 忽略该版本后徽章消失，恢复后重新出现
      await ctrl.ignoreVersion('v1.0.2');
      expect(ctrl.hasVisibleUpdateBadge, false);
      await ctrl.clearIgnoredVersion();
      expect(ctrl.pendingUpdateVersion, 'v1.0.2');
      ctrl.dispose();
    });
  });

  group('AboutPage 窄屏渲染与更新弹层', () {
    testWidgets('360dp 宽屏渲染零溢出并展示新版本弹层', (tester) async {
      SharedPreferences.setMockInitialValues({});
      tester.view.physicalSize = const Size(360, 800);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() {
        tester.view.resetPhysicalSize();
        tester.view.resetDevicePixelRatio();
      });

      final captureCtrl = CaptureController();
      final updateCtrl = UpdateController()
        ..appInfo = const AppMetadata(
          versionName: '1.0.1',
          versionCode: 2,
          packageName: 'com.qing.proxy',
          supportedAbis: ['arm64-v8a'],
          primaryAbi: 'arm64-v8a',
          androidRelease: '15',
          sdkInt: 35,
          manufacturer: 'Google',
          model: 'Pixel 9',
          signingKind: 'release',
        )
        ..infoLoaded = true
        ..lastResult = UpdateCheckResult(
          ok: true,
          currentVersion: '1.0.1',
          latestVersion: 'v1.0.2',
          hasUpdate: true,
          releaseName: 'qing v1.0.2',
          publishedAt: '2026-12-19T00:00:00Z',
          notes: '### 更新内容\n- **检查更新** 已上线\n- 修复若干问题',
          htmlUrl: 'https://github.com/qover12/qing/releases/tag/v1.0.2',
          assets: const [
            ReleaseAsset(
              name: 'qing-v1.0.2-android-arm64-v8a-unsigned.apk',
              size: 26 * 1024 * 1024,
              downloadUrl:
                  'https://github.com/qover12/qing/releases/download/v1.0.2/qing-v1.0.2-android-arm64-v8a-unsigned.apk',
              kind: 'package',
              platform: 'android',
              recommended: true,
              unsigned: true,
            ),
          ],
          checkedAt: DateTime(2026, 12, 19, 12, 0),
        );

      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('zh'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
          home: AboutPage(
            ctrl: captureCtrl,
            updateCtrl: updateCtrl,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Qing'), findsOneWidget);
      expect(find.text('v1.0.1 (2)'), findsAtLeastNWidgets(1));
      expect(find.text('查看新版本 v1.0.2'), findsOneWidget);
      expect(tester.takeException(), isNull);

      await tester.tap(find.text('查看新版本 v1.0.2'));
      await tester.pumpAndSettle();

      expect(find.text('发现新版本 v1.0.2'), findsOneWidget);
      expect(find.text('未签名'), findsOneWidget);
      expect(find.text('推荐'), findsOneWidget);
      expect(tester.takeException(), isNull);

      updateCtrl.dispose();
      captureCtrl.dispose();
    });
  });
}
