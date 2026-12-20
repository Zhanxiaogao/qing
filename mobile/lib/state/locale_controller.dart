import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../core/native_bridge.dart';
import '../l10n/generated/app_localizations.dart';
import '../l10n/locale_registry.g.dart';

class LocaleOption {
  final String mode;
  final String nativeName;

  const LocaleOption(this.mode, this.nativeName);
}

/// 由 i18n/locales.json 自动生成的语种选项列表（beta 语种带后缀，debug 才展示隐藏项）。
final List<LocaleOption> kSupportedLocaleOptions = [
  for (final meta in kLocaleRegistry)
    if (!meta.hidden || kDebugMode)
      LocaleOption(
        meta.code,
        meta.beta ? '${meta.nativeName} (Beta)' : meta.nativeName,
      ),
];

bool _matchPattern(String s, String pat) {
  if (pat.endsWith('*')) {
    return s.startsWith(pat.substring(0, pat.length - 1));
  }
  return s == pat;
}

class LocaleController extends ChangeNotifier {
  static const _keyLocaleMode = 'qing.locale_mode';

  static Locale _effectiveLocale = kSystemFallbackFlutterLocale;
  static String _effectiveLocaleCode = kSystemFallbackLocaleCode;
  static String _activeMode = 'system';
  static AppLocalizations _currentL10n =
      lookupAppLocalizations(kSystemFallbackFlutterLocale);

  /// 无 BuildContext 的控制器/工具层读取当前同步本地化实例。
  static AppLocalizations get currentL10n => _currentL10n;
  static Locale get effectiveLocale => _effectiveLocale;
  static String get effectiveLocaleCode => _effectiveLocaleCode;
  static String get activeMode => _activeMode;

  static String _formatLocaleTag(Locale locale) {
    return [
      locale.languageCode,
      if ((locale.scriptCode ?? '').isNotEmpty) locale.scriptCode!,
      if ((locale.countryCode ?? '').isNotEmpty) locale.countryCode!,
    ].join('-');
  }

  static String localeCodeFor(Locale? locale) {
    if (locale == null) return kSystemFallbackLocaleCode;
    final norm = normalizeLocaleTag(_formatLocaleTag(locale));
    return norm.isNotEmpty ? norm : kSystemFallbackLocaleCode;
  }

  static void updateEffectiveLocale(Locale locale) {
    final resolved = resolveSupportedLocale(locale);
    _effectiveLocale = resolved;
    _effectiveLocaleCode = localeCodeFor(resolved);
    _currentL10n = lookupAppLocalizations(resolved);
  }

  String _mode = 'system';
  String get mode => _mode;

  static String normalizeMode(String? raw) {
    final s = (raw ?? '').trim();
    if (s.isEmpty || s.toLowerCase() == 'system') return 'system';
    final norm = normalizeLocaleTag(s);
    return norm.isEmpty ? 'system' : norm;
  }

  static String normalizeLocaleTag(String? tag) {
    var s = (tag ?? '').trim();
    if (s.isEmpty) return '';
    s = s.split('.').first.split('@').first.toLowerCase().replaceAll('_', '-');
    for (final meta in kMatchOrderedLocales) {
      for (final pat in meta.matchPatterns) {
        if (_matchPattern(s, pat)) return meta.code;
      }
    }
    return '';
  }

  /// 将设备 Locale 严格映射至受支持的 Flutter Locale，未匹配回退 kSystemFallbackFlutterLocale（英文）。
  static Locale resolveSupportedLocale(Locale? deviceLocale) {
    if (deviceLocale == null) return kSystemFallbackFlutterLocale;
    final norm = normalizeLocaleTag(_formatLocaleTag(deviceLocale));
    if (norm.isNotEmpty) {
      for (final meta in kLocaleRegistry) {
        if (meta.code == norm) return meta.flutterLocale;
      }
    }
    return kSystemFallbackFlutterLocale;
  }

  /// 按系统偏好语言列表顺序匹配首个受支持语种，全部未命中回退 kSystemFallbackFlutterLocale（英文）。
  static Locale resolveSupportedLocales(List<Locale>? preferredLocales) {
    if (preferredLocales != null) {
      for (final loc in preferredLocales) {
        final norm = normalizeLocaleTag(_formatLocaleTag(loc));
        if (norm.isNotEmpty) {
          for (final meta in kLocaleRegistry) {
            if (meta.code == norm) return meta.flutterLocale;
          }
        }
      }
    }
    return kSystemFallbackFlutterLocale;
  }

  /// 仅允许向手机本机回环地址（127.0.0.1 / localhost / ::1）同步 /api/locale，绝不改写协同桌面端配置。
  static bool isLocalLoopbackAddr(String? addr) {
    final raw = (addr ?? '').trim();
    if (raw.isEmpty) return false;
    final uri = Uri.tryParse(raw.contains('://') ? raw : 'http://$raw');
    final host = (uri?.host ?? '').trim().toLowerCase();
    return host == '127.0.0.1' || host == 'localhost' || host == '::1';
  }

  /// 解析需要同步给 Android 嵌入式 Go 内核的语言模式：
  /// Android 进程环境变量不含 POSIX LANG/LC_ALL，Go 侧 mode=system 会回退英文，
  /// 因此在 system 模式下直接展开为当前已解析的 effectiveLocaleCode（系统语言热切时会再次重推）。
  static String resolveKernelSyncMode({String? mode}) {
    final norm = normalizeMode(mode ?? _activeMode);
    if (norm == 'system') return _effectiveLocaleCode;
    return norm;
  }

  /// 同步语言模式给手机本地嵌入式 Go 内核（非回环地址直接忽略，失败静默不阻塞 UI）。
  static void syncLocalKernelLocale(String? apiAddr, {String? mode}) {
    final raw = (apiAddr ?? '').trim();
    if (raw.isEmpty || !isLocalLoopbackAddr(raw)) return;
    final base = raw.startsWith('http://') || raw.startsWith('https://')
        ? raw
        : 'http://$raw';
    final uri = Uri.tryParse('$base/api/locale');
    if (uri == null) return;
    final targetMode = resolveKernelSyncMode(mode: mode);
    final client = HttpClient()
      ..connectionTimeout = const Duration(seconds: 2)
      ..findProxy = (_) => 'DIRECT';
    client.postUrl(uri).then((req) async {
      req.headers.contentType = ContentType.json;
      req.headers.set(HttpHeaders.acceptLanguageHeader, _effectiveLocaleCode);
      req.write(jsonEncode({'mode': targetMode}));
      final resp = await req.close();
      await resp.drain<void>();
    }).catchError((_) {
      // 内核未就绪时忽略
    }).whenComplete(() {
      client.close(force: true);
    });
  }

  Locale? toFlutterLocale() {
    for (final meta in kLocaleRegistry) {
      if (meta.code == _mode) return meta.flutterLocale;
    }
    return null; // 交由 localeListResolutionCallback 按系统语言列表解析
  }

  Future<void> load() async {
    final prefs = await SharedPreferences.getInstance();
    _mode = normalizeMode(prefs.getString(_keyLocaleMode));
    _activeMode = _mode;
    _syncEffectiveLocale();
    notifyListeners();
    await NativeBridge.setAppLocale(_mode);
  }

  Future<void> setMode(String nextMode, {String? kernelApiAddr}) async {
    final norm = normalizeMode(nextMode);
    if (_mode == norm) return;
    _mode = norm;
    _activeMode = norm;
    _syncEffectiveLocale();
    notifyListeners();
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_keyLocaleMode, norm);
    await NativeBridge.setAppLocale(norm);
    syncLocalKernelLocale(kernelApiAddr, mode: norm);
  }

  void _syncEffectiveLocale() {
    final explicit = toFlutterLocale();
    if (explicit != null) {
      updateEffectiveLocale(explicit);
    } else {
      final dispatcher = WidgetsBinding.instance.platformDispatcher;
      final locales = dispatcher.locales.isNotEmpty
          ? dispatcher.locales
          : [dispatcher.locale];
      updateEffectiveLocale(resolveSupportedLocales(locales));
    }
  }
}
