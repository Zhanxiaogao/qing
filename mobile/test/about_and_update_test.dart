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
      expect(find.text('下载安装'), findsOneWidget);
      expect(find.text('浏览器'), findsOneWidget);
      expect(find.text('更新源'), findsOneWidget);
      expect(tester.takeException(), isNull);

      updateCtrl.dispose();
      captureCtrl.dispose();
    });

    testWidgets('已是最新版本时默认折叠更新说明与安装包，关闭为主按钮且可展开下载', (tester) async {
      SharedPreferences.setMockInitialValues({});
      tester.view.physicalSize = const Size(360, 800);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() {
        tester.view.resetPhysicalSize();
        tester.view.resetDevicePixelRatio();
      });

      const ch = MethodChannel('com.qing.proxy/native');
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(ch, (call) async {
        if (call.method == 'checkLatestRelease') {
          return {
            'ok': true,
            'proxyMode': 'direct',
            'sourceMode': 'auto',
            'hitSource': 'github_api',
            'payload': {
              'tag_name': 'v1.2.0',
              'name': 'qing v1.2.0',
              'body': '### 当前版本说明\n- 已包含全部优化',
              'html_url': 'https://github.com/qover12/qing/releases/tag/v1.2.0',
              'published_at': '2026-12-20T00:00:00Z',
              'draft': false,
              'prerelease': false,
              'assets': [
                {
                  'name': 'qing-v1.2.0-android-arm64-v8a.apk',
                  'size': 24 * 1024 * 1024,
                  'browser_download_url':
                      'https://github.com/qover12/qing/releases/download/v1.2.0/qing-v1.2.0-android-arm64-v8a.apk',
                },
              ],
            },
          };
        }
        if (call.method == 'getUpdateDownloadStatus') {
          return {'ok': true, 'state': 'idle'};
        }
        return null;
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(ch, null);
      });

      final captureCtrl = CaptureController();
      final updateCtrl = UpdateController()
        ..appInfo = const AppMetadata(
          versionName: '1.2.0',
          versionCode: 5,
          packageName: 'com.qing.proxy',
          supportedAbis: ['arm64-v8a'],
          primaryAbi: 'arm64-v8a',
          androidRelease: '16',
          sdkInt: 36,
          manufacturer: 'OnePlus',
          model: 'PLU110',
          signingKind: 'release',
        )
        ..infoLoaded = true;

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

      await tester.tap(find.text('检查更新'));
      await tester.pumpAndSettle();

      expect(find.text('当前已是最新版本'), findsOneWidget);
      expect(find.text('关闭'), findsOneWidget);
      expect(find.text('查看当前版本更新说明'), findsOneWidget);
      expect(find.text('重新下载 / 查看安装包（1 项）'), findsOneWidget);
      // 默认折叠，不直接露出「下载安装」按钮与推荐下载引导
      expect(find.text('下载安装'), findsNothing);

      // 展开安装包抽屉后仍可点击下载（360×800 窄屏先上滑避开底部固定操作栏）
      await tester.drag(find.byType(ListView).last, const Offset(0, -180));
      await tester.pumpAndSettle();
      await tester.tap(find.text('重新下载 / 查看安装包（1 项）'));
      await tester.pumpAndSettle();
      await tester.drag(find.byType(ListView).last, const Offset(0, -160));
      await tester.pumpAndSettle();
      expect(find.text('下载安装'), findsOneWidget);
      expect(find.text('浏览器'), findsOneWidget);
      expect(tester.takeException(), isNull);

      updateCtrl.dispose();
      captureCtrl.dispose();
    });
  });

  group('国内多源清单与线路选择逻辑', () {
    test('静态清单解析 cnUrls、sha256、mirrors 与线路优先 URL', () {
      final res = UpdateCheckResult.fromNativeResponse(
        const {
          'ok': true,
          'proxyMode': 'direct',
          'sourceMode': 'auto',
          'hitSource': 'jsdelivr_fastly',
          'payload': {
            'schemaVersion': 1,
            'tag_name': 'v1.3.0',
            'name': 'qing v1.3.0',
            'body': '### 国内加速\n- 支持多源更新',
            'html_url': 'https://github.com/qover12/qing/releases/tag/v1.3.0',
            'cnReleasesUrl': 'https://example.com/cn/releases/tag/v1.3.0',
            'mirrors': ['https://mirror.example.com/'],
            'assets': [
              {
                'name': 'qing-v1.3.0-android-arm64-v8a.apk',
                'size': 28000000,
                'sha256':
                    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
                'githubUrl':
                    'https://github.com/qover12/qing/releases/download/v1.3.0/qing-v1.3.0-android-arm64-v8a.apk',
                'cnUrls': [
                  'https://example.com/cn/qing-v1.3.0-android-arm64-v8a.apk',
                ],
              },
            ],
          },
        },
        currentVersion: '1.2.0',
        supportedAbis: const ['arm64-v8a'],
      );

      expect(res.ok, true);
      expect(res.hasUpdate, true);
      expect(res.hitSource, 'jsdelivr_fastly');
      expect(res.cnReleasesUrl, 'https://example.com/cn/releases/tag/v1.3.0');
      expect(res.assets.length, 1);

      final apk = res.assets.first;
      expect(apk.sha256.length, 64);
      expect(
        apk.preferredBrowserUrl(
          sourceMode: 'auto',
          mirrors: res.mirrors,
          proxyMode: 'direct',
        ),
        'https://example.com/cn/qing-v1.3.0-android-arm64-v8a.apk',
      );
      expect(
        apk.preferredBrowserUrl(
          sourceMode: 'auto',
          mirrors: res.mirrors,
          proxyMode: 'system',
        ),
        apk.githubUrl,
      );
      expect(
        apk.preferredBrowserUrl(
          sourceMode: 'custom',
          customMirror: 'https://my-proxy.example.com',
          mirrors: res.mirrors,
          proxyMode: 'direct',
        ),
        'https://my-proxy.example.com/${apk.githubUrl}',
      );
    });

    test('UpdateController 更新源持久化与内置下载校验后拉起安装', () async {
      SharedPreferences.setMockInitialValues({});
      String savedSource = 'auto';
      String savedMirror = '';
      var pollCount = 0;
      String? installedPath;

      const ch = MethodChannel('com.qing.proxy/native');
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(ch, (call) async {
        switch (call.method) {
          case 'getUpdateConfig':
            return {
              'ok': true,
              'source': savedSource,
              'customMirror': savedMirror,
            };
          case 'setUpdateConfig':
            final args = Map<String, dynamic>.from(call.arguments as Map);
            savedSource = args['source'] as String;
            savedMirror = args['customMirror'] as String;
            return {
              'ok': true,
              'source': savedSource,
              'customMirror': savedMirror,
            };
          case 'startUpdateDownload':
            return {
              'ok': true,
              'state': 'starting',
              'assetName': 'qing-v1.3.0-android-arm64-v8a.apk',
              'bytesTotal': 1024,
            };
          case 'getUpdateDownloadStatus':
            pollCount++;
            if (pollCount == 1) {
              return {
                'ok': true,
                'state': 'downloading',
                'assetName': 'qing-v1.3.0-android-arm64-v8a.apk',
                'bytesDone': 512,
                'bytesTotal': 1024,
                'speedBps': 2048,
                'attempt': 1,
                'totalAttempts': 3,
                'currentSource': 'cnb',
              };
            }
            return {
              'ok': true,
              'state': 'done',
              'assetName': 'qing-v1.3.0-android-arm64-v8a.apk',
              'filePath': '/cache/updates/qing-v1.3.0-android-arm64-v8a.apk',
              'bytesDone': 1024,
              'bytesTotal': 1024,
              'verified': true,
              'reused': false,
            };
          case 'installUpdateApk':
            final args = Map<String, dynamic>.from(call.arguments as Map);
            installedPath = args['filePath'] as String?;
            return {'ok': true};
          default:
            return null;
        }
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(ch, null);
      });

      final ctrl = UpdateController();
      final saveRes = await ctrl.saveUpdateSourceConfig(
        source: 'cn',
        customMirror: '',
      );
      expect(saveRes.ok, true);
      expect(ctrl.sourceMode, 'cn');

      await ctrl.startInAppDownload(
        const ReleaseAsset(
          name: 'qing-v1.3.0-android-arm64-v8a.apk',
          size: 1024,
          downloadUrl: 'https://github.com/qover12/qing/releases/download/v1.3.0/qing-v1.3.0-android-arm64-v8a.apk',
          githubUrl: 'https://github.com/qover12/qing/releases/download/v1.3.0/qing-v1.3.0-android-arm64-v8a.apk',
          sha256:
              'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          kind: 'package',
          platform: 'android',
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 700));
      expect(ctrl.downloadState.isDone, true);
      expect(ctrl.downloadState.verified, true);
      expect(installedPath, '/cache/updates/qing-v1.3.0-android-arm64-v8a.apk');
      ctrl.dispose();
    });
  });
}
