import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../l10n/generated/app_localizations.dart';
import '../state/locale_controller.dart';

class AccentSwatch {
  final String name;
  final Color color;
  final String hex;

  const AccentSwatch(this.name, this.hex, this.color);
}

/// 与桌面端 qing（src/core/internal/uisrv/index.html）100% 同步的 16 色强调色表，默认琥珀黄 #FCB334。
const List<AccentSwatch> kQingAccents = [
  AccentSwatch('默认黄', '#fcb334', Color(0xFFFCB334)), // i18n-ignore: swatch id
  AccentSwatch('黄色', '#ffc726', Color(0xFFFFC726)), // i18n-ignore: swatch id
  AccentSwatch('橙色', '#f7811c', Color(0xFFF7811C)), // i18n-ignore: swatch id
  AccentSwatch('珊瑚色', '#ff7f50', Color(0xFFFF7F50)), // i18n-ignore: swatch id
  AccentSwatch('绿色', '#63ba46', Color(0xFF63BA46)), // i18n-ignore: swatch id
  AccentSwatch('森绿色', '#228b22', Color(0xFF228B22)), // i18n-ignore: swatch id
  AccentSwatch('橄榄色', '#808000', Color(0xFF808000)), // i18n-ignore: swatch id
  AccentSwatch('青色', '#16b2a0', Color(0xFF16B2A0)), // i18n-ignore: swatch id
  AccentSwatch('蓝色', '#057aff', Color(0xFF057AFF)), // i18n-ignore: swatch id
  AccentSwatch('靛青色', '#6064eb', Color(0xFF6064EB)), // i18n-ignore: swatch id
  AccentSwatch('巧克力', '#d2691e', Color(0xFFD2691E)), // i18n-ignore: swatch id
  AccentSwatch('棕色', '#a52a2a', Color(0xFFA52A2A)), // i18n-ignore: swatch id
  AccentSwatch('红色', '#e0383e', Color(0xFFE0383E)), // i18n-ignore: swatch id
  AccentSwatch('紫色', '#963d96', Color(0xFF963D96)), // i18n-ignore: swatch id
  AccentSwatch('粉色', '#f7509e', Color(0xFFF7509E)), // i18n-ignore: swatch id
  AccentSwatch('石墨灰', '#989898', Color(0xFF989898)), // i18n-ignore: swatch id
];

const Color kDefaultAccentColor = Color(0xFFFCB334);

/// 禁用 RawChip 选中底色 195ms 淡出残影与勾选抽屉 150ms 宽度缩放，防止 Wrap 换行重排时选中态错位闪烁。
final ChipAnimationStyle kQingChipNoJumpAnimation = ChipAnimationStyle(
  selectAnimation: AnimationStyle.noAnimation,
  avatarDrawerAnimation: AnimationStyle.noAnimation,
);

/// 会话高亮选项（与桌面端及 Go 内核 flowmeta.go 保持完全一致的取值枚举）。
class FlowHighlightOption {
  final String value; // '' | red | yellow | green | blue | teal | strike
  final String label;
  final Color lightColor;
  final Color darkColor;
  final bool isStrike;

  const FlowHighlightOption({
    required this.value,
    required this.label,
    required this.lightColor,
    required this.darkColor,
    this.isStrike = false,
  });

  Color colorFor(Brightness brightness) =>
      brightness == Brightness.dark ? darkColor : lightColor;
}

const List<FlowHighlightOption> kFlowHighlightOptions = [
  FlowHighlightOption(
    value: 'red',
    label: '红色', // i18n-ignore: swatch id
    lightColor: Color(0xFFE53935),
    darkColor: Color(0xFFEF5350),
  ),
  FlowHighlightOption(
    value: 'yellow',
    label: '黄色', // i18n-ignore: swatch id
    lightColor: Color(0xFFC98A00),
    darkColor: Color(0xFFFFD54F),
  ),
  FlowHighlightOption(
    value: 'green',
    label: '绿色', // i18n-ignore: swatch id
    lightColor: Color(0xFF2E7D32),
    darkColor: Color(0xFF66BB6A),
  ),
  FlowHighlightOption(
    value: 'blue',
    label: '蓝色', // i18n-ignore: swatch id
    lightColor: Color(0xFF1E88E5),
    darkColor: Color(0xFF42A5F5),
  ),
  FlowHighlightOption(
    value: 'teal',
    label: '青色', // i18n-ignore: swatch id
    lightColor: Color(0xFF00897B),
    darkColor: Color(0xFF26A69A),
  ),
  FlowHighlightOption(
    value: 'strike',
    label: '划线', // i18n-ignore: swatch id
    lightColor: Color(0xFF78777A),
    darkColor: Color(0xFF9E9DA3),
    isStrike: true,
  ),
];

Color? flowHighlightColor(String highlight, Brightness brightness) {
  final h = highlight.trim().toLowerCase();
  if (h.isEmpty) return null;
  for (final opt in kFlowHighlightOptions) {
    if (opt.value == h) return opt.colorFor(brightness);
  }
  return null;
}

bool isFlowHighlightStrike(String highlight) =>
    highlight.trim().toLowerCase() == 'strike';

/// 返回强调色的本地化展示名称（未命中预设色表时返回 fallback 或「自定义」）。
String localizedAccentName(
  AppLocalizations l10n,
  String hex, {
  String? fallback,
}) {
  switch (hex.trim().toLowerCase()) {
    case '#fcb334':
      return l10n.accentDefaultYellow;
    case '#ffc726':
      return l10n.accentYellow;
    case '#f7811c':
      return l10n.accentOrange;
    case '#ff7f50':
      return l10n.accentCoral;
    case '#63ba46':
      return l10n.accentGreen;
    case '#228b22':
      return l10n.accentForestGreen;
    case '#808000':
      return l10n.accentOlive;
    case '#16b2a0':
      return l10n.accentTeal;
    case '#057aff':
      return l10n.accentBlue;
    case '#6064eb':
      return l10n.accentIndigo;
    case '#d2691e':
      return l10n.accentChocolate;
    case '#a52a2a':
      return l10n.accentBrown;
    case '#e0383e':
      return l10n.accentRed;
    case '#963d96':
      return l10n.accentPurple;
    case '#f7509e':
      return l10n.accentPink;
    case '#989898':
      return l10n.accentGraphite;
    default:
      return fallback ?? l10n.appearanceAccentCustom;
  }
}

String flowHighlightLabel(String highlight, [AppLocalizations? localizations]) {
  final h = highlight.trim().toLowerCase();
  final l10n = localizations ?? LocaleController.currentL10n;
  return switch (h) {
    '' => l10n.flowDetailNone,
    'red' => l10n.highlightColorRed,
    'yellow' => l10n.highlightColorYellow,
    'green' => l10n.highlightColorGreen,
    'blue' => l10n.highlightColorBlue,
    'teal' => l10n.highlightColorCyan,
    'strike' => l10n.highlightColorStrike,
    _ => h,
  };
}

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
    } else {
      final parsed = parseHexColor(savedHex);
      if (parsed != null) {
        _accent = parsed;
        _accentHex = savedHex;
      }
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

  Future<bool> setCustomAccentHex(String rawHex) async {
    final norm = normalizeHexString(rawHex);
    final parsed = parseHexColor(norm);
    if (parsed == null) return false;
    _accent = parsed;
    _accentHex = norm;
    notifyListeners();
    final sp = await SharedPreferences.getInstance();
    await sp.setString(_keyAccentHex, norm);
    return true;
  }
}

String normalizeHexString(String raw) {
  var s = raw.trim().toLowerCase();
  if (!s.startsWith('#')) s = '#$s';
  if (s.length == 4) {
    s = '#${s[1]}${s[1]}${s[2]}${s[2]}${s[3]}${s[3]}';
  }
  return s;
}

Color? parseHexColor(String raw) {
  final norm = normalizeHexString(raw);
  if (!RegExp(r'^#[0-9a-f]{6}$').hasMatch(norm)) return null;
  final val = int.tryParse(norm.substring(1), radix: 16);
  if (val == null) return null;
  return Color(0xFF000000 | val);
}

/// 根据强调色亮度自动选择高对比前景文字色（琥珀黄配深墨色，深蓝/红配纯白）。
Color inkOnAccent(Color accent) {
  return accent.computeLuminance() > 0.42
      ? const Color(0xFF1A1610)
      : Colors.white;
}

/// 在亮色模式下若强调色过亮（如黄色），自动微调用于浅底文字的高对比前景色。
Color readableAccentText(Color accent, Brightness brightness) {
  if (brightness == Brightness.dark) return accent;
  if (accent.computeLuminance() > 0.48) {
    final hsl = HSLColor.fromColor(accent);
    return hsl.withLightness((hsl.lightness * 0.62).clamp(0.24, 0.44)).toColor();
  }
  return accent;
}

ThemeData buildQingTheme(Color accent, Brightness brightness) {
  final isDark = brightness == Brightness.dark;
  final onAccent = inkOnAccent(accent);
  final bg = isDark ? const Color(0xFF111317) : const Color(0xFFF4F5F8);
  final surface = isDark ? const Color(0xFF1A1D24) : Colors.white;
  final surfaceAlt = isDark ? const Color(0xFF232732) : const Color(0xFFECEEF3);
  final borderCol =
      isDark ? const Color(0xFF282D38) : const Color(0xFFE4E7EE);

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
        side: BorderSide(color: borderCol),
      ),
      margin: EdgeInsets.zero,
    ),
    tabBarTheme: TabBarThemeData(
      labelColor: readableAccentText(accent, brightness),
      unselectedLabelColor:
          isDark ? const Color(0xFF8E96A4) : const Color(0xFF646C7A),
      indicatorColor: accent,
      indicatorSize: TabBarIndicatorSize.label,
      labelStyle: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
      unselectedLabelStyle:
          const TextStyle(fontSize: 13, fontWeight: FontWeight.w500),
      dividerColor: borderCol,
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
    ),
    inputDecorationTheme: InputDecorationTheme(
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: BorderSide(color: borderCol),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: BorderSide(color: accent, width: 1.5),
      ),
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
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
      selectedColor: accent,
      checkmarkColor: onAccent,
      showCheckmark: false,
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
    case 'HEAD':
    case 'OPTIONS':
      return const Color(0xFF0EA5E9);
    default:
      return const Color(0xFF6B7280);
  }
}

Color statusColor(int code, {bool hasError = false}) {
  if (hasError) return const Color(0xFFEF4444);
  if (code == 0) return const Color(0xFF9CA3AF);
  if (code == 101) return const Color(0xFF0EA5E9);
  if (code >= 200 && code < 300) return const Color(0xFF16A34A);
  if (code >= 300 && code < 400) return const Color(0xFF0284C7);
  if (code >= 400 && code < 500) return const Color(0xFFD97706);
  return const Color(0xFFDC2626);
}

String formatBytesCompact(int bytes) {
  if (bytes < 0) return '0 B';
  if (bytes < 1024) return '$bytes B';
  if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
  if (bytes < 1024 * 1024 * 1024) {
    return '${(bytes / (1024 * 1024)).toStringAsFixed(2)} MB';
  }
  return '${(bytes / (1024 * 1024 * 1024)).toStringAsFixed(2)} GB';
}

String formatTimeHms(DateTime? dt) {
  if (dt == null) return '';
  final h = dt.hour.toString().padLeft(2, '0');
  final m = dt.minute.toString().padLeft(2, '0');
  final s = dt.second.toString().padLeft(2, '0');
  return '$h:$m:$s';
}
