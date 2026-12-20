import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:qing_mobile/l10n/generated/app_localizations.dart';
import 'package:qing_mobile/pages/about_page.dart';
import 'package:qing_mobile/pages/settings/appearance_settings_page.dart';
import 'package:qing_mobile/pages/settings_page.dart';
import 'package:qing_mobile/state/capture_controller.dart';
import 'package:qing_mobile/state/locale_controller.dart';
import 'package:qing_mobile/state/update_controller.dart';
import 'package:qing_mobile/theme/qing_theme.dart';
import 'package:qing_mobile/widgets/qing_ui_kit.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    LocaleController.updateEffectiveLocale(const Locale('zh'));
  });

  group('LocaleController normalization & sync l10n', () {
    test('normalizeMode & normalizeLocaleTag map regional variants properly', () {
      expect(LocaleController.normalizeMode(null), 'system');
      expect(LocaleController.normalizeMode(''), 'system');
      expect(LocaleController.normalizeMode('SYSTEM'), 'system');
      expect(LocaleController.normalizeMode('zh-TW'), 'zh-TW');
      expect(LocaleController.normalizeMode('zh_HK'), 'zh-TW');
      expect(LocaleController.normalizeMode('zh-Hant-MO'), 'zh-TW');
      expect(LocaleController.normalizeMode('zh-CN'), 'zh-CN');
      expect(LocaleController.normalizeMode('zh-SG'), 'zh-CN');
      expect(LocaleController.normalizeMode('zh-Hans'), 'zh-CN');
      expect(LocaleController.normalizeMode('en-US'), 'en');
      expect(LocaleController.normalizeMode('ja_JP'), 'ja');
      expect(LocaleController.normalizeMode('ko-KR'), 'ko');
      expect(LocaleController.normalizeMode('fr-FR'), 'system');
    });

    test('resolveSupportedLocale falls back to en for unsupported locales', () {
      expect(
        LocaleController.resolveSupportedLocale(const Locale('zh', 'TW')),
        const Locale('zh', 'TW'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('zh', 'HK')),
        const Locale('zh', 'TW'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('zh', 'CN')),
        const Locale('zh'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('en', 'GB')),
        const Locale('en'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('ja', 'JP')),
        const Locale('ja'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('ko', 'KR')),
        const Locale('ko'),
      );
      expect(
        LocaleController.resolveSupportedLocale(const Locale('de', 'DE')),
        const Locale('en'),
      );
      expect(
        LocaleController.resolveSupportedLocale(null),
        const Locale('en'),
      );
    });

    test('updateEffectiveLocale updates currentL10n and highlight labels', () {
      final titles = <String>{};
      final reds = <String>{};
      for (final loc in const [
        Locale('zh'),
        Locale('zh', 'TW'),
        Locale('en'),
        Locale('ja'),
        Locale('ko'),
      ]) {
        LocaleController.updateEffectiveLocale(loc);
        final l10n = LocaleController.currentL10n;
        expect(l10n.navCapture.trim(), isNotEmpty);
        expect(l10n.settingsTitle.trim(), isNotEmpty);
        expect(l10n.certTitle.trim(), isNotEmpty);
        expect(l10n.rewriteTitle.trim(), isNotEmpty);
        expect(l10n.breakpointTitle.trim(), isNotEmpty);
        expect(l10n.gatewayTitle.trim(), isNotEmpty);
        expect(l10n.throttleTitle.trim(), isNotEmpty);
        titles.add(l10n.rewriteTitle);
        reds.add(flowHighlightLabel('red'));
      }
      expect(titles.length, 5);
      expect(reds.length, greaterThanOrEqualTo(4));
    });

    test('resolveSupportedLocales follows preferred locale order and updates effectiveLocaleCode', () {
      expect(
        LocaleController.resolveSupportedLocales(const [
          Locale('fr', 'FR'),
          Locale('zh', 'HK'),
          Locale('ja', 'JP'),
        ]),
        const Locale('zh', 'TW'),
      );
      expect(
        LocaleController.resolveSupportedLocales(const [
          Locale('de', 'DE'),
          Locale('ja', 'JP'),
        ]),
        const Locale('ja'),
      );
      expect(
        LocaleController.resolveSupportedLocales(const [
          Locale('fr', 'FR'),
          Locale('es', 'ES'),
        ]),
        const Locale('en'),
      );
      expect(LocaleController.resolveSupportedLocales(null), const Locale('en'));

      LocaleController.updateEffectiveLocale(const Locale('zh', 'CN'));
      expect(LocaleController.effectiveLocaleCode, 'zh-CN');
      LocaleController.updateEffectiveLocale(const Locale('zh', 'TW'));
      expect(LocaleController.effectiveLocaleCode, 'zh-TW');
      LocaleController.updateEffectiveLocale(const Locale('en', 'US'));
      expect(LocaleController.effectiveLocaleCode, 'en');
      LocaleController.updateEffectiveLocale(const Locale('ja', 'JP'));
      expect(LocaleController.effectiveLocaleCode, 'ja');
      LocaleController.updateEffectiveLocale(const Locale('ko', 'KR'));
      expect(LocaleController.effectiveLocaleCode, 'ko');
    });

    test('isLocalLoopbackAddr only allows local embedded kernel loopback endpoints', () {
      expect(LocaleController.isLocalLoopbackAddr('127.0.0.1:19001'), isTrue);
      expect(LocaleController.isLocalLoopbackAddr('http://127.0.0.1:19001'), isTrue);
      expect(LocaleController.isLocalLoopbackAddr('localhost:19001'), isTrue);
      expect(LocaleController.isLocalLoopbackAddr('[::1]:19001'), isTrue);
      expect(LocaleController.isLocalLoopbackAddr('192.168.1.25:9001'), isFalse);
      expect(LocaleController.isLocalLoopbackAddr('http://10.0.0.2:9001'), isFalse);
      expect(LocaleController.isLocalLoopbackAddr('desktop.local:9001'), isFalse);
      expect(LocaleController.isLocalLoopbackAddr(''), isFalse);
      expect(LocaleController.isLocalLoopbackAddr(null), isFalse);
    });

    test('resolveKernelSyncMode expands system mode to effectiveLocaleCode', () {
      LocaleController.updateEffectiveLocale(const Locale('zh', 'CN'));
      expect(LocaleController.resolveKernelSyncMode(mode: 'system'), 'zh-CN');
      expect(LocaleController.resolveKernelSyncMode(mode: 'en'), 'en');
      expect(LocaleController.resolveKernelSyncMode(mode: 'ja'), 'ja');

      LocaleController.updateEffectiveLocale(const Locale('zh', 'TW'));
      expect(LocaleController.resolveKernelSyncMode(mode: 'system'), 'zh-TW');

      LocaleController.updateEffectiveLocale(const Locale('ko', 'KR'));
      expect(LocaleController.resolveKernelSyncMode(mode: 'system'), 'ko');

      LocaleController.updateEffectiveLocale(const Locale('fr', 'FR'));
      expect(LocaleController.resolveKernelSyncMode(mode: 'system'), 'en');
    });
  });

  group('Multi-locale widget smoke tests', () {
    Widget wrap(Locale locale, Widget child) {
      return MaterialApp(
        locale: locale,
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
        home: child,
      );
    }

    for (final entry in <String, Map<String, String>>{
      'en': {
        'settings': 'Settings',
        'appearance': 'Appearance & Theme',
        'about': 'About',
        'accent': 'Amber',
        'red': 'Red',
        'strike': 'Strikethrough',
      },
      'ja': {
        'settings': '設定',
        'appearance': '外観とテーマ',
        'about': 'このアプリについて',
        'accent': 'アンバー',
        'red': '赤',
        'strike': '取消線',
      },
      'ko': {
        'settings': '설정',
        'appearance': '모양 및 테마',
        'about': '정보',
        'accent': '앰버',
        'red': '빨강',
        'strike': '취소선',
      },
      'zh_TW': {
        'settings': '設定',
        'appearance': '外觀與主題',
        'about': '關於',
        'accent': '預設黃',
        'red': '紅色',
        'strike': '劃線',
      },
    }.entries) {
      final code = entry.key;
      final expected = entry.value;
      final locale = code == 'zh_TW' ? const Locale('zh', 'TW') : Locale(code);

      testWidgets('SettingsPage & AppearanceSettingsPage & AboutPage render in $code', (tester) async {
        LocaleController.updateEffectiveLocale(locale);
        final ctrl = CaptureController();
        final themeCtrl = ThemeController();
        final localeCtrl = LocaleController();
        final updateCtrl = UpdateController();

        await tester.pumpWidget(wrap(
          locale,
          SettingsPage(
            ctrl: ctrl,
            themeCtrl: themeCtrl,
            localeCtrl: localeCtrl,
            updateCtrl: updateCtrl,
          ),
        ));
        await tester.pump();
        expect(find.text(expected['settings']!), findsWidgets);
        expect(find.textContaining(expected['accent']!), findsOneWidget);
        expect(find.textContaining('默认黄'), findsNothing);
        expect(tester.takeException(), isNull);

        await tester.pumpWidget(wrap(
          locale,
          AppearanceSettingsPage(
            themeCtrl: themeCtrl,
            localeCtrl: localeCtrl,
          ),
        ));
        await tester.pump();
        expect(find.text(expected['appearance']!), findsOneWidget);
        expect(find.text('简体中文'), findsOneWidget);
        expect(find.text('English'), findsOneWidget);
        expect(find.text('日本語'), findsOneWidget);
        expect(find.text('한국어'), findsOneWidget);
        expect(tester.takeException(), isNull);

        await tester.pumpWidget(wrap(
          locale,
          Scaffold(
            body: QingHighlightPicker(
              current: 'red',
              onPick: (_) {},
            ),
          ),
        ));
        await tester.pump();
        expect(find.byTooltip(expected['red']!), findsOneWidget);
        expect(find.byTooltip(expected['strike']!), findsOneWidget);
        expect(find.byTooltip('红色'), findsNothing);
        expect(find.byTooltip('划线'), findsNothing);
        expect(tester.takeException(), isNull);

        await tester.pumpWidget(wrap(
          locale,
          AboutPage(ctrl: ctrl, updateCtrl: updateCtrl),
        ));
        await tester.pump();
        expect(find.text(expected['about']!), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }
    testWidgets('Language switching ChoiceChips have no checkmark drawer animation or width jump', (tester) async {
      final themeCtrl = ThemeController();
      final localeCtrl = LocaleController();
      addTearDown(themeCtrl.dispose);
      addTearDown(localeCtrl.dispose);

      await tester.pumpWidget(
        ListenableBuilder(
          listenable: localeCtrl,
          builder: (context, _) {
            return MaterialApp(
              locale: localeCtrl.toFlutterLocale() ?? const Locale('zh'),
              supportedLocales: AppLocalizations.supportedLocales,
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              theme: buildQingTheme(kDefaultAccentColor, Brightness.light),
              home: AppearanceSettingsPage(
                themeCtrl: themeCtrl,
                localeCtrl: localeCtrl,
              ),
            );
          },
        ),
      );
      await tester.pumpAndSettle();

      void assertChipInvariants(String expectedMode) {
        final chips = tester.widgetList<ChoiceChip>(find.byType(ChoiceChip)).toList();
        expect(chips.length, 6);
        final selectedKeys = <Key?>[];
        for (final chip in chips) {
          expect(chip.showCheckmark, isFalse);
          expect(
            chip.chipAnimationStyle?.selectAnimation,
            AnimationStyle.noAnimation,
          );
          expect(
            chip.chipAnimationStyle?.avatarDrawerAnimation,
            AnimationStyle.noAnimation,
          );
          expect(chip.labelStyle?.fontWeight, FontWeight.w600);
          if (chip.selected) {
            selectedKeys.add(chip.key);
          }
        }
        expect(selectedKeys, [ValueKey('locale_$expectedMode')]);
      }

      assertChipInvariants('system');
      final enWidthBefore = tester.getSize(find.byKey(const ValueKey('locale_en'))).width;
      final jaWidthBefore = tester.getSize(find.byKey(const ValueKey('locale_ja'))).width;

      await tester.tap(find.byKey(const ValueKey('locale_en')));
      await tester.pump();
      assertChipInvariants('en');
      expect(tester.getSize(find.byKey(const ValueKey('locale_en'))).width, closeTo(enWidthBefore, 0.5));
      expect(tester.getSize(find.byKey(const ValueKey('locale_ja'))).width, closeTo(jaWidthBefore, 0.5));

      await tester.pump(const Duration(milliseconds: 80));
      expect(tester.getSize(find.byKey(const ValueKey('locale_en'))).width, closeTo(enWidthBefore, 0.5));

      await tester.tap(find.byKey(const ValueKey('locale_ja')));
      await tester.pump();
      assertChipInvariants('ja');
      expect(tester.getSize(find.byKey(const ValueKey('locale_en'))).width, closeTo(enWidthBefore, 0.5));
      expect(tester.getSize(find.byKey(const ValueKey('locale_ja'))).width, closeTo(jaWidthBefore, 0.5));
      expect(tester.takeException(), isNull);
    });
  });
}
