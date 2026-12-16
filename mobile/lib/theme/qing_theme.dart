import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

class AccentSwatch {
  final String name;
  final Color color;
  final String hex;

  const AccentSwatch(this.name, this.hex, this.color);
}

/// 与桌面端 qing（src/core/internal/uisrv/index.html）100% 同步的 16 色强调色表，默认琥珀黄 #FCB334。
const List<AccentSwatch> kQingAccents = [
  AccentSwatch('默认黄', '#fcb334', Color(0xFFFCB334)),
  AccentSwatch('黄色', '#ffc726', Color(0xFFFFC726)),
  AccentSwatch('橙色', '#f7811c', Color(0xFFF7811C)),
  AccentSwatch('珊瑚色', '#ff7f50', Color(0xFFFF7F50)),
  AccentSwatch('绿色', '#63ba46', Color(0xFF63BA46)),
  AccentSwatch('森绿色', '#228b22', Color(0xFF228B22)),
  AccentSwatch('橄榄色', '#808000', Color(0xFF808000)),
  AccentSwatch('青色', '#16b2a0', Color(0xFF16B2A0)),
  AccentSwatch('蓝色', '#057aff', Color(0xFF057AFF)),
  AccentSwatch('靛青色', '#6064eb', Color(0xFF6064EB)),
  AccentSwatch('巧克力', '#d2691e', Color(0xFFD2691E)),
  AccentSwatch('棕色', '#a52a2a', Color(0xFFA52A2A)),
  AccentSwatch('红色', '#e0383e', Color(0xFFE0383E)),
  AccentSwatch('紫色', '#963d96', Color(0xFF963D96)),
  AccentSwatch('粉色', '#f7509e', Color(0xFFF7509E)),
  AccentSwatch('石墨灰', '#989898', Color(0xFF989898)),
];

const Color kDefaultAccentColor = Color(0xFFFCB334);

class ThemeController extends ChangeNotifier {
  static const _keyThemeMode = 'qing.theme_mode';
  static const _keyAccentHex = 'qing.accent_hex';

  ThemeMode _themeMode = ThemeMode.system;
  Color _accent = kDefaultAccentColor;
  String _accentHex = '#fcb334';

  ThemeMode get themeMode => _themeMode;
  Color get accent => _accent;
  String get accentHex => _accentHex;

  Future<void> load() async {
    final sp = await SharedPreferences.getInstance();
    final modeStr = sp.getString(_keyThemeMode) ?? 'system';
    _themeMode = switch (modeStr) {
      'light' => ThemeMode.light,
      'dark' => ThemeMode.dark,
      _ => ThemeMode.system,
    };
    final savedHex = (sp.getString(_keyAccentHex) ?? '#fcb334').toLowerCase();
    final matched = kQingAccents.where((e) => e.hex == savedHex).firstOrNull;
    if (matched != null) {
      _accent = matched.color;
      _accentHex = matched.hex;
    }
    notifyListeners();
  }

  Future<void> setThemeMode(ThemeMode mode) async {
    _themeMode = mode;
    notifyListeners();
    final sp = await SharedPreferences.getInstance();
    final s = switch (mode) {
      ThemeMode.light => 'light',
      ThemeMode.dark => 'dark',
      ThemeMode.system => 'system',
    };
    await sp.setString(_keyThemeMode, s);
  }

  Future<void> setAccent(AccentSwatch swatch) async {
    _accent = swatch.color;
    _accentHex = swatch.hex;
    notifyListeners();
    final sp = await SharedPreferences.getInstance();
    await sp.setString(_keyAccentHex, swatch.hex);
  }
}

/// 根据强调色亮度自动选择高对比前景文字色（琥珀黄配深墨色，深蓝/红配纯白）。
Color inkOnAccent(Color accent) {
  return accent.computeLuminance() > 0.42
      ? const Color(0xFF1A1610)
      : Colors.white;
}

ThemeData buildQingTheme(Color accent, Brightness brightness) {
  final isDark = brightness == Brightness.dark;
  final onAccent = inkOnAccent(accent);
  final bg = isDark ? const Color(0xFF111317) : const Color(0xFFF4F5F8);
  final surface = isDark ? const Color(0xFF1A1D24) : Colors.white;
  final surfaceAlt = isDark ? const Color(0xFF232732) : const Color(0xFFECEEF3);

  final scheme = ColorScheme.fromSeed(
    seedColor: accent,
    brightness: brightness,
  ).copyWith(
    primary: accent,
    onPrimary: onAccent,
    secondary: accent,
    onSecondary: onAccent,
    surface: surface,
    surfaceContainerHighest: surfaceAlt,
  );

  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: bg,
    appBarTheme: AppBarTheme(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0.5,
      titleTextStyle: TextStyle(
        color: isDark ? const Color(0xFFF2F4F8) : const Color(0xFF181B20),
        fontSize: 17,
        fontWeight: FontWeight.w600,
      ),
    ),
    cardTheme: CardThemeData(
      color: surface,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(
          color: isDark ? const Color(0xFF282D38) : const Color(0xFFE4E7EE),
        ),
      ),
      margin: EdgeInsets.zero,
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: surface,
      indicatorColor: accent.withValues(alpha: isDark ? 0.24 : 0.22),
      labelTextStyle: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return TextStyle(
          fontSize: 11.5,
          fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
          color: selected
              ? (isDark ? accent : const Color(0xFF1A1D24))
              : (isDark ? const Color(0xFF8E96A4) : const Color(0xFF646C7A)),
        );
      }),
    ),
    floatingActionButtonTheme: FloatingActionButtonThemeData(
      backgroundColor: accent,
      foregroundColor: onAccent,
      elevation: 3,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
    ),
    chipTheme: ChipThemeData(
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(9)),
      side: BorderSide(
        color: isDark ? const Color(0xFF2D3340) : const Color(0xFFDDE1EA),
      ),
    ),
    dividerTheme: DividerThemeData(
      color: isDark ? const Color(0xFF252A34) : const Color(0xFFE7EAF0),
      thickness: 0.8,
      space: 1,
    ),
  );
}

Color methodColor(String method) {
  switch (method.toUpperCase()) {
    case 'GET':
      return const Color(0xFF10B981);
    case 'POST':
      return const Color(0xFFF59E0B);
    case 'PUT':
      return const Color(0xFF3B82F6);
    case 'DELETE':
      return const Color(0xFFEF4444);
    case 'PATCH':
      return const Color(0xFF8B5CF6);
    case 'CONNECT':
      return const Color(0xFF06B6D4);
    default:
      return const Color(0xFF6B7280);
  }
}

Color statusColor(int code, {bool hasError = false}) {
  if (hasError) return const Color(0xFFEF4444);
  if (code == 0) return const Color(0xFF9CA3AF);
  if (code >= 200 && code < 300) return const Color(0xFF16A34A);
  if (code >= 300 && code < 400) return const Color(0xFF0284C7);
  if (code >= 400 && code < 500) return const Color(0xFFD97706);
  return const Color(0xFFDC2626);
}
