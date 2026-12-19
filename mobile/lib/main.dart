import 'package:flutter/material.dart';
import 'core/native_bridge.dart';
import 'pages/breakpoint_page.dart';
import 'pages/capture_list_page.dart';
import 'pages/cert_page.dart';
import 'pages/collab_page.dart';
import 'pages/settings_page.dart';
import 'pages/tools_page.dart';
import 'state/capture_controller.dart';
import 'state/update_controller.dart';
import 'theme/qing_theme.dart';
import 'widgets/glass_nav_bar.dart';

void main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final themeCtrl = ThemeController();
  await themeCtrl.load();
  runApp(QingMobileApp(themeCtrl: themeCtrl));
}

/// 全局路由焦点守卫：
/// 在一级/二级页面（PageRoute）之间切换时清除残余焦点，
/// 防止返回页面后输入框自动重新获得焦点并弹出输入法；
/// 不拦截 DialogRoute / ModalBottomSheetRoute，保留弹窗内 autofocus: true。
class _UnfocusOnRouteChangeObserver extends NavigatorObserver {
  void _clearFocus({bool postFrame = false}) {
    FocusManager.instance.primaryFocus?.unfocus();
    if (postFrame) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        FocusManager.instance.primaryFocus?.unfocus();
      });
    }
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    if (previousRoute != null && route is PageRoute) {
      _clearFocus();
    }
    super.didPush(route, previousRoute);
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) {
    if (route is PageRoute) {
      _clearFocus(postFrame: true);
    }
    super.didPop(route, previousRoute);
  }

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) {
    if (newRoute is PageRoute) {
      _clearFocus();
    }
    super.didReplace(newRoute: newRoute, oldRoute: oldRoute);
  }
}

class QingMobileApp extends StatefulWidget {
  final ThemeController themeCtrl;

  const QingMobileApp({super.key, required this.themeCtrl});

  @override
  State<QingMobileApp> createState() => _QingMobileAppState();
}

class _QingMobileAppState extends State<QingMobileApp>
    with WidgetsBindingObserver {
  final GlobalKey<NavigatorState> _navKey = GlobalKey<NavigatorState>();
  final _routeObserver = _UnfocusOnRouteChangeObserver();
  final CaptureController _captureCtrl = CaptureController();
  final UpdateController _updateCtrl = UpdateController();

  // 缓存 ThemeData，避免任何普通状态变化重算主题
  Color? _cachedAccent;
  ThemeData? _lightTheme;
  ThemeData? _darkTheme;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _captureCtrl.onExternalRoute = _handleExternalRoute;
    _captureCtrl.init();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _updateCtrl.init(allowAutoCheck: true);
    });
    NativeBridge.updateOverlayAccent(widget.themeCtrl.accent.toARGB32());
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      _captureCtrl.syncOnResume();
    }
  }

  void _handleExternalRoute(String route) {
    if (route == 'breakpoint') {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _navKey.currentState?.push(
          qingPageRoute(
            BreakpointPage(ctrl: _captureCtrl, initialTab: 0),
          ),
        );
      });
    }
  }

  void _ensureThemes(Color accent) {
    if (_cachedAccent == accent && _lightTheme != null && _darkTheme != null) {
      return;
    }
    _cachedAccent = accent;
    _lightTheme = buildQingTheme(accent, Brightness.light);
    _darkTheme = buildQingTheme(accent, Brightness.dark);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _updateCtrl.dispose();
    _captureCtrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // 顶层 MaterialApp 仅订阅主题变更，彻底与高频抓包流解耦
    return ListenableBuilder(
      listenable: widget.themeCtrl,
      builder: (context, _) {
        final accent = widget.themeCtrl.accent;
        _ensureThemes(accent);

        return MaterialApp(
          navigatorKey: _navKey,
          navigatorObservers: [_routeObserver],
          title: 'Qing',
          debugShowCheckedModeBanner: false,
          themeMode: widget.themeCtrl.themeMode,
          theme: _lightTheme,
          darkTheme: _darkTheme,
          home: _MainShell(
            captureCtrl: _captureCtrl,
            themeCtrl: widget.themeCtrl,
            updateCtrl: _updateCtrl,
          ),
        );
      },
    );
  }
}

class _MainShell extends StatefulWidget {
  final CaptureController captureCtrl;
  final ThemeController themeCtrl;
  final UpdateController updateCtrl;

  const _MainShell({
    required this.captureCtrl,
    required this.themeCtrl,
    required this.updateCtrl,
  });

  @override
  State<_MainShell> createState() => _MainShellState();
}

class _MainShellState extends State<_MainShell> {
  int _tabIndex = 0;

  void _switchTab(int idx) {
    if (idx == _tabIndex) return;
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() => _tabIndex = idx);
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.translucent,
      onTap: () => FocusManager.instance.primaryFocus?.unfocus(),
      child: Scaffold(
        extendBody: true,
        body: _SmoothIndexedTabs(
          index: _tabIndex,
          children: [
            CaptureListPage(
              ctrl: widget.captureCtrl,
              onOpenCollabTab: () => _switchTab(2),
              onOpenCertTab: () => _switchTab(3),
            ),
            ToolsPage(ctrl: widget.captureCtrl),
            CollabPage(ctrl: widget.captureCtrl),
            CertPage(ctrl: widget.captureCtrl),
            SettingsPage(
              ctrl: widget.captureCtrl,
              themeCtrl: widget.themeCtrl,
              updateCtrl: widget.updateCtrl,
            ),
          ],
        ),
        bottomNavigationBar: ListenableBuilder(
          listenable: Listenable.merge([
            widget.captureCtrl.pendingBpNotifier,
            widget.updateCtrl.badgeVersionNotifier,
          ]),
          builder: (context, _) {
            final pendingBp = widget.captureCtrl.pendingBpNotifier.value;
            final hasUpdateDot =
                widget.updateCtrl.badgeVersionNotifier.value.isNotEmpty;
            return GlassFloatingNavBar(
              selectedIndex: _tabIndex,
              onSelected: _switchTab,
              items: [
                const GlassNavItem(
                  icon: Icons.radar_outlined,
                  selectedIcon: Icons.radar_rounded,
                  label: '抓包',
                ),
                GlassNavItem(
                  icon: Icons.construction_outlined,
                  selectedIcon: Icons.construction_rounded,
                  label: '工具',
                  badgeCount: pendingBp,
                ),
                const GlassNavItem(
                  icon: Icons.desktop_windows_outlined,
                  selectedIcon: Icons.desktop_windows_rounded,
                  label: '协同',
                ),
                const GlassNavItem(
                  icon: Icons.verified_user_outlined,
                  selectedIcon: Icons.verified_user_rounded,
                  label: '证书',
                ),
                GlassNavItem(
                  icon: Icons.settings_outlined,
                  selectedIcon: Icons.settings_rounded,
                  label: '设置',
                  showDot: hasUpdateDot,
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

/// 保持各 Tab 页面状态存活的同时提供轻盈的切换淡入与微缩放动效。
class _SmoothIndexedTabs extends StatefulWidget {
  final int index;
  final List<Widget> children;

  const _SmoothIndexedTabs({
    required this.index,
    required this.children,
  });

  @override
  State<_SmoothIndexedTabs> createState() => _SmoothIndexedTabsState();
}

class _SmoothIndexedTabsState extends State<_SmoothIndexedTabs>
    with SingleTickerProviderStateMixin {
  late final AnimationController _anim;
  late final Animation<double> _fade;

  @override
  void initState() {
    super.initState();
    _anim = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 190),
      value: 1.0,
    );
    _fade = CurvedAnimation(parent: _anim, curve: Curves.easeOutCubic);
  }

  @override
  void didUpdateWidget(covariant _SmoothIndexedTabs oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.index != widget.index) {
      _anim.forward(from: 0.72);
    }
  }

  @override
  void dispose() {
    _anim.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _fade,
      child: IndexedStack(
        index: widget.index,
        children: widget.children,
      ),
    );
  }
}
