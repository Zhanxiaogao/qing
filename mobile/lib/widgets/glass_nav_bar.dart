import 'dart:async';
import 'dart:math' as math;
import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter/physics.dart';
import 'package:flutter/services.dart';
import '../theme/qing_theme.dart';

class GlassNavItem {
  final IconData icon;
  final IconData selectedIcon;
  final String label;
  final int badgeCount;
  final bool showDot;

  const GlassNavItem({
    required this.icon,
    required this.selectedIcon,
    required this.label,
    this.badgeCount = 0,
    this.showDot = false,
  });
}

/// 悬浮胶囊式 iOS 26 液态玻璃底部导航栏：
/// - 外层中性通透磨砂胶囊 + 方向性镜面高光描边 + 底部柔和环境渐变衬托；
/// - 选中项采用纯中性液态玻璃透镜胶囊，仅图标与文字着高对比强调色（适配 16 色与亮暗模式）；
/// - 支持点击直达与任意 Tab 按住浮起液态透镜后左右拖拽实时切换，附果冻形变、首尾橡皮筋阻尼与跨格微震动。
class GlassFloatingNavBar extends StatefulWidget {
  final int selectedIndex;
  final List<GlassNavItem> items;
  final ValueChanged<int> onSelected;
  final ValueChanged<bool>? onDragStateChanged;

  const GlassFloatingNavBar({
    super.key,
    required this.selectedIndex,
    required this.items,
    required this.onSelected,
    this.onDragStateChanged,
  });

  @override
  State<GlassFloatingNavBar> createState() => _GlassFloatingNavBarState();
}

class _GlassFloatingNavBarState extends State<GlassFloatingNavBar>
    with TickerProviderStateMixin {
  static const double _barHeight = 60.0;
  static const double _barRadius = 30.0;
  static const double _trackPadding = 4.0;
  static const double _lensHeight = _barHeight - _trackPadding * 2;
  static const Duration _holdDelay = Duration(milliseconds: 145);
  static const double _dragStartSlop = 6.0;
  static const SpringDescription _lensSpring = SpringDescription(
    mass: 1.0,
    stiffness: 420.0,
    damping: 33.0,
  );

  late final AnimationController _posCtrl;
  late final AnimationController _liftCtrl;

  Timer? _holdTimer;
  int? _activePointer;
  Offset? _downLocalPos;
  double _lastPointerX = 0.0;
  Duration? _lastMoveTime;
  double _trackWidth = 0.0;
  TextDirection _textDirection = TextDirection.ltr;

  bool _isScrubbing = false;
  bool _followFingerDirectly = false;
  double _pointerVelocity = 0.0;
  int _lastReportedIndex = 0;

  int get _safeSelectedIndex => widget.items.isEmpty
      ? 0
      : widget.selectedIndex.clamp(0, widget.items.length - 1);

  @override
  void initState() {
    super.initState();
    _lastReportedIndex = _safeSelectedIndex;
    _posCtrl = AnimationController.unbounded(
      vsync: this,
      value: _safeSelectedIndex.toDouble(),
    );
    _liftCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 190),
      reverseDuration: const Duration(milliseconds: 220),
      value: 0.0,
    );
  }

  @override
  void didUpdateWidget(covariant GlassFloatingNavBar oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.items.isEmpty) return;
    final safeIdx = _safeSelectedIndex;
    final maxIdx = (widget.items.length - 1).toDouble();
    if (_posCtrl.value > maxIdx) {
      _posCtrl.value = maxIdx;
    }
    if (oldWidget.selectedIndex != widget.selectedIndex) {
      _lastReportedIndex = safeIdx;
      if (!_isScrubbing) {
        _springTo(safeIdx.toDouble());
      }
    }
  }

  @override
  void dispose() {
    _holdTimer?.cancel();
    _posCtrl.dispose();
    _liftCtrl.dispose();
    super.dispose();
  }

  void _springTo(double target, {double velocity = 0.0}) {
    final sim = SpringSimulation(
      _lensSpring,
      _posCtrl.value,
      target,
      velocity.clamp(-9.0, 9.0),
    );
    _posCtrl.animateWith(sim);
  }

  double _rawPosFromLocalX(double localX) {
    final count = widget.items.length;
    if (count <= 1 || _trackWidth <= _trackPadding * 2) return 0.0;
    final innerWidth = _trackWidth - _trackPadding * 2;
    final slotWidth = innerWidth / count;
    final raw = ((localX - _trackPadding) / slotWidth) - 0.5;
    return _textDirection == TextDirection.rtl ? (count - 1) - raw : raw;
  }

  int _slotIndexFromLocalX(double localX) {
    final count = widget.items.length;
    if (count <= 1) return 0;
    return _rawPosFromLocalX(localX).round().clamp(0, count - 1);
  }

  double _applyRubberBand(double raw) {
    final maxIdx = math.max(0, widget.items.length - 1).toDouble();
    if (raw < 0.0) {
      final over = -raw;
      return -(0.22 * (1.0 - math.exp(-over * 2.2)));
    }
    if (raw > maxIdx) {
      final over = raw - maxIdx;
      return maxIdx + (0.22 * (1.0 - math.exp(-over * 2.2)));
    }
    return raw;
  }

  void _handlePointerDown(PointerDownEvent event) {
    if (_activePointer != null || widget.items.isEmpty) return;
    _activePointer = event.pointer;
    _downLocalPos = event.localPosition;
    _lastPointerX = event.localPosition.dx;
    _lastMoveTime = event.timeStamp;
    _pointerVelocity = 0.0;
    _followFingerDirectly = false;
    _lastReportedIndex = _safeSelectedIndex;

    _holdTimer?.cancel();
    _holdTimer = Timer(_holdDelay, () {
      if (!mounted || _activePointer != event.pointer || _isScrubbing) return;
      _beginScrubbing(localX: _lastPointerX, fromHold: true);
    });
  }

  void _beginScrubbing({required double localX, required bool fromHold}) {
    if (_isScrubbing || widget.items.isEmpty) return;
    _holdTimer?.cancel();
    _isScrubbing = true;
    widget.onDragStateChanged?.call(true);
    _liftCtrl.animateTo(1.0, curve: Curves.easeOutCubic);

    final targetIdx = _slotIndexFromLocalX(localX);
    final damped = _applyRubberBand(_rawPosFromLocalX(localX));
    if (fromHold) {
      HapticFeedback.lightImpact();
      // 长按非当前选中 Tab 时让透镜弹性滑至手指下方，避免单帧瞬移
      if ((_posCtrl.value - damped).abs() > 0.15) {
        _followFingerDirectly = false;
        _springTo(damped);
      } else {
        _followFingerDirectly = true;
        _posCtrl.stop();
        _posCtrl.value = damped;
      }
    } else {
      _followFingerDirectly = true;
      _posCtrl.stop();
      _posCtrl.value = damped;
    }

    if (targetIdx != _lastReportedIndex) {
      _lastReportedIndex = targetIdx;
      if (!fromHold) {
        HapticFeedback.selectionClick();
      }
      widget.onSelected(targetIdx);
    }
  }

  void _handlePointerMove(PointerMoveEvent event) {
    if (event.pointer != _activePointer || _downLocalPos == null) return;
    final dxFromDown = event.localPosition.dx - _downLocalPos!.dx;
    final dyFromDown = event.localPosition.dy - _downLocalPos!.dy;

    if (!_isScrubbing) {
      if (dxFromDown.abs() >= _dragStartSlop) {
        _beginScrubbing(localX: event.localPosition.dx, fromHold: false);
      } else if (dyFromDown.abs() > 28.0) {
        _holdTimer?.cancel();
      }
    }

    if (_isScrubbing) {
      final rawPos = _rawPosFromLocalX(event.localPosition.dx);
      final dampedPos = _applyRubberBand(rawPos);
      final prevPos = _posCtrl.value;

      final dtUs = _lastMoveTime == null
          ? 16000
          : (event.timeStamp - _lastMoveTime!).inMicroseconds;
      final dtSec = (dtUs / 1e6).clamp(0.004, 0.08);
      final instVel = (dampedPos - prevPos) / dtSec;
      _pointerVelocity = _pointerVelocity * 0.55 + instVel * 0.45;

      // 一旦发生横向拖动或透镜追上手指，立即切换为 1:1 零延迟跟手
      if (_followFingerDirectly ||
          (event.localPosition.dx - _lastPointerX).abs() > 1.2 ||
          (dampedPos - prevPos).abs() < 0.08) {
        _followFingerDirectly = true;
        _posCtrl.stop();
        _posCtrl.value = dampedPos;
      } else {
        _springTo(dampedPos);
      }

      final nearestIdx = rawPos.round().clamp(0, widget.items.length - 1);
      if (nearestIdx != _lastReportedIndex) {
        _lastReportedIndex = nearestIdx;
        HapticFeedback.selectionClick();
        widget.onSelected(nearestIdx);
      }
    }

    _lastPointerX = event.localPosition.dx;
    _lastMoveTime = event.timeStamp;
  }

  void _handlePointerUp(PointerUpEvent event) {
    if (event.pointer != _activePointer) return;
    _holdTimer?.cancel();
    _activePointer = null;

    if (!_isScrubbing) {
      final tapIdx = _slotIndexFromLocalX(event.localPosition.dx);
      if (tapIdx != _safeSelectedIndex) {
        _lastReportedIndex = tapIdx;
        HapticFeedback.selectionClick();
        widget.onSelected(tapIdx);
        _springTo(tapIdx.toDouble());
      } else {
        _springTo(_safeSelectedIndex.toDouble());
      }
      _downLocalPos = null;
      _lastMoveTime = null;
      return;
    }

    final finalIdx = _slotIndexFromLocalX(event.localPosition.dx);
    _finishScrubbing(finalIdx);
  }

  void _handlePointerCancel(PointerCancelEvent event) {
    if (event.pointer != _activePointer) return;
    _holdTimer?.cancel();
    _activePointer = null;
    if (_isScrubbing) {
      final fallbackIdx =
          _lastReportedIndex.clamp(0, math.max(0, widget.items.length - 1)).toInt();
      _finishScrubbing(fallbackIdx);
    } else {
      _downLocalPos = null;
      _lastMoveTime = null;
    }
  }

  void _finishScrubbing(int targetIdx) {
    final releaseVel = _pointerVelocity;
    _isScrubbing = false;
    _followFingerDirectly = false;
    _pointerVelocity = 0.0;
    _downLocalPos = null;
    _lastMoveTime = null;

    widget.onDragStateChanged?.call(false);
    if (targetIdx != _lastReportedIndex) {
      _lastReportedIndex = targetIdx;
      HapticFeedback.selectionClick();
      widget.onSelected(targetIdx);
    }

    _liftCtrl.animateTo(0.0, curve: Curves.easeOutCubic);
    _springTo(targetIdx.toDouble(), velocity: releaseVel);
  }

  Color _resolveActiveFg(Color accent, Brightness brightness) {
    final hsl = HSLColor.fromColor(accent);
    if (brightness == Brightness.dark) {
      if (hsl.saturation < 0.12) {
        return const Color(0xFFF3F5FA);
      }
      if (accent.computeLuminance() < 0.18) {
        return hsl
            .withLightness(hsl.lightness.clamp(0.58, 0.72))
            .withSaturation((hsl.saturation * 1.05).clamp(0.0, 1.0))
            .toColor();
      }
      return accent;
    }
    if (hsl.saturation < 0.12) {
      return const Color(0xFF1F2430);
    }
    return readableAccentText(accent, Brightness.light);
  }

  @override
  Widget build(BuildContext context) {
    final count = widget.items.length;
    if (count == 0) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final accent = theme.colorScheme.primary;
    final scaffoldBg = theme.scaffoldBackgroundColor;
    final bottomInset = MediaQuery.viewPaddingOf(context).bottom;
    _textDirection = Directionality.of(context);

    final activeFg = _resolveActiveFg(accent, theme.brightness);
    final inactiveFg =
        isDark ? const Color(0xFFA0A8B8) : const Color(0xFF5A6270);
    final safeIdx = _safeSelectedIndex;

    return Stack(
      clipBehavior: Clip.none,
      children: [
        // 底部柔和环境渐变，让列表滚至导航栏下方时自然过渡、不与毛玻璃硬切
        Positioned.fill(
          child: IgnorePointer(
            child: DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  stops: const [0.0, 0.48, 1.0],
                  colors: [
                    scaffoldBg.withValues(alpha: 0.0),
                    scaffoldBg.withValues(alpha: isDark ? 0.42 : 0.48),
                    scaffoldBg.withValues(alpha: isDark ? 0.80 : 0.84),
                  ],
                ),
              ),
            ),
          ),
        ),
        Padding(
          // 顶部预留 6px 空间，确保液态透镜按住浮起上下溢出 3~4px 时不被裁剪
          padding: EdgeInsets.fromLTRB(
            14,
            6,
            14,
            bottomInset > 0 ? bottomInset + 6 : 12,
          ),
          child: RepaintBoundary(
            child: SizedBox(
              height: _barHeight,
              child: LayoutBuilder(
                builder: (context, constraints) {
                  _trackWidth = constraints.maxWidth;
                  final innerWidth =
                      math.max(0.0, constraints.maxWidth - _trackPadding * 2);
                  final slotWidth = innerWidth / count;

                  return Listener(
                    behavior: HitTestBehavior.opaque,
                    onPointerDown: _handlePointerDown,
                    onPointerMove: _handlePointerMove,
                    onPointerUp: _handlePointerUp,
                    onPointerCancel: _handlePointerCancel,
                    child: AnimatedBuilder(
                      animation: Listenable.merge([_posCtrl, _liftCtrl]),
                      builder: (context, _) {
                        final lensPos = _posCtrl.value;
                        final lift = _liftCtrl.value;
                        final maxIdx = (count - 1).toDouble();
                        final edgeOvershoot = lensPos < 0.0
                            ? -lensPos
                            : (lensPos > maxIdx ? lensPos - maxIdx : 0.0);

                        final rawVelocity =
                            _isScrubbing ? _pointerVelocity : _posCtrl.velocity;
                        final speedNorm =
                            (rawVelocity.abs() / 11.0).clamp(0.0, 1.0);
                        final tiltX = (rawVelocity / 8.0).clamp(-1.0, 1.0);

                        final jellyStretch = speedNorm * 0.14;
                        final jellySquash = speedNorm * 0.065;
                        final scaleX = 1.0 +
                            (0.07 * lift) +
                            jellyStretch +
                            (edgeOvershoot * 0.24);
                        final scaleY = (1.0 +
                                (0.27 * lift) -
                                jellySquash -
                                (edgeOvershoot * 0.08))
                            .clamp(0.88, 1.32);

                        final visualPos = _textDirection == TextDirection.rtl
                            ? maxIdx - lensPos
                            : lensPos;
                        final lensLeft = _trackPadding + visualPos * slotWidth;

                        return Stack(
                          clipBehavior: Clip.none,
                          children: [
                            // 底层：外层悬浮毛玻璃胶囊（修正此前 color 被 gradient 静默覆盖的问题）
                            Positioned.fill(
                              child: DecoratedBox(
                                decoration: BoxDecoration(
                                  borderRadius:
                                      BorderRadius.circular(_barRadius),
                                  boxShadow: [
                                    BoxShadow(
                                      color: Colors.black.withValues(
                                        alpha: isDark ? 0.46 : 0.09,
                                      ),
                                      blurRadius: isDark ? 28 : 24,
                                      spreadRadius: -4,
                                      offset: Offset(0, isDark ? 12 : 10),
                                    ),
                                    BoxShadow(
                                      color: Colors.black.withValues(
                                        alpha: isDark ? 0.22 : 0.04,
                                      ),
                                      blurRadius: 6,
                                      offset: const Offset(0, 2),
                                    ),
                                  ],
                                ),
                                child: ClipRRect(
                                  borderRadius:
                                      BorderRadius.circular(_barRadius),
                                  child: BackdropFilter(
                                    filter: ImageFilter.blur(
                                      sigmaX: 24,
                                      sigmaY: 24,
                                    ),
                                    child: CustomPaint(
                                      painter: _LiquidTrackPainter(
                                        isDark: isDark,
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ),

                            // 中层：液态玻璃透镜（置于外框裁剪之外，按住浮起时自然溢出上下 3~4px）
                            Positioned(
                              left: lensLeft,
                              top: _trackPadding,
                              width: slotWidth,
                              height: _lensHeight,
                              child: IgnorePointer(
                                child: Transform(
                                  alignment: Alignment.center,
                                  transform: Matrix4.diagonal3Values(
                                    scaleX,
                                    scaleY,
                                    1.0,
                                  ),
                                  child: CustomPaint(
                                    painter: _LiquidLensPainter(
                                      isDark: isDark,
                                      liftProgress: lift,
                                      tiltX: tiltX,
                                    ),
                                  ),
                                ),
                              ),
                            ),

                            // 顶层：5 语种自适应图标、标签与角标
                            Positioned.fill(
                              child: Padding(
                                padding: const EdgeInsets.all(_trackPadding),
                                child: Row(
                                  children: List.generate(count, (idx) {
                                    final item = widget.items[idx];
                                    final proximity = (1.0 -
                                            (lensPos - idx).abs())
                                        .clamp(0.0, 1.0);
                                    final isHighlighted = proximity > 0.5;
                                    final fg = Color.lerp(
                                      inactiveFg,
                                      activeFg,
                                      proximity,
                                    )!;
                                    final itemScale =
                                        1.0 + (0.06 * proximity * lift);

                                    return Expanded(
                                      child: Semantics(
                                        button: true,
                                        selected: idx == safeIdx,
                                        label: item.label,
                                        child: Transform.scale(
                                          scale: itemScale,
                                          child: Column(
                                            mainAxisAlignment:
                                                MainAxisAlignment.center,
                                            children: [
                                              _NavIconWithBadge(
                                                icon: isHighlighted
                                                    ? item.selectedIcon
                                                    : item.icon,
                                                color: fg,
                                                badgeCount: item.badgeCount,
                                                showDot: item.showDot,
                                                isDark: isDark,
                                              ),
                                              const SizedBox(height: 2.5),
                                              Padding(
                                                padding:
                                                    const EdgeInsets.symmetric(
                                                  horizontal: 2,
                                                ),
                                                child: SizedBox(
                                                  height: 13,
                                                  child: FittedBox(
                                                    fit: BoxFit.scaleDown,
                                                    child: Text(
                                                      item.label,
                                                      maxLines: 1,
                                                      softWrap: false,
                                                      style: TextStyle(
                                                        fontSize: 10.5,
                                                        height: 1.15,
                                                        letterSpacing: -0.1,
                                                        fontWeight:
                                                            isHighlighted
                                                                ? FontWeight
                                                                    .w600
                                                                : FontWeight
                                                                    .w500,
                                                        color: fg,
                                                      ),
                                                    ),
                                                  ),
                                                ),
                                              ),
                                            ],
                                          ),
                                        ),
                                      ),
                                    );
                                  }),
                                ),
                              ),
                            ),
                          ],
                        );
                      },
                    ),
                  );
                },
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _NavIconWithBadge extends StatelessWidget {
  final IconData icon;
  final Color color;
  final int badgeCount;
  final bool showDot;
  final bool isDark;

  const _NavIconWithBadge({
    required this.icon,
    required this.color,
    required this.badgeCount,
    required this.showDot,
    required this.isDark,
  });

  @override
  Widget build(BuildContext context) {
    final iconWidget = Icon(icon, size: 21, color: color);
    if (badgeCount <= 0 && !showDot) return iconWidget;

    return Stack(
      clipBehavior: Clip.none,
      children: [
        iconWidget,
        if (badgeCount > 0)
          Positioned(
            top: -4,
            right: -9,
            child: Container(
              constraints: const BoxConstraints(minWidth: 15, minHeight: 15),
              padding: const EdgeInsets.symmetric(horizontal: 4),
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: const Color(0xFFEF4444),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: isDark
                      ? const Color(0xFF1C202B)
                      : Colors.white.withValues(alpha: 0.92),
                  width: 1.1,
                ),
              ),
              child: Text(
                badgeCount > 99 ? '99+' : '$badgeCount',
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 9,
                  height: 1.0,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
          )
        else if (showDot)
          Positioned(
            top: -1.5,
            right: -3.5,
            child: Container(
              width: 7.5,
              height: 7.5,
              decoration: BoxDecoration(
                color: const Color(0xFFEF4444),
                shape: BoxShape.circle,
                border: Border.all(
                  color: isDark
                      ? const Color(0xFF1C202B)
                      : Colors.white.withValues(alpha: 0.92),
                  width: 1.1,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

/// 外层悬浮磨砂胶囊绘制器：中性通透玻璃体 + 顶部高光带 + 方向性镜面边缘描边。
class _LiquidTrackPainter extends CustomPainter {
  final bool isDark;

  const _LiquidTrackPainter({required this.isDark});

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final radius = size.height / 2;
    final rrect = RRect.fromRectAndRadius(rect, Radius.circular(radius));

    // 1. 中性半透明玻璃基底（单层渐变避免 color 被覆盖）
    final bodyPaint = Paint()
      ..shader = LinearGradient(
        begin: Alignment.topCenter,
        end: Alignment.bottomCenter,
        stops: const [0.0, 0.52, 1.0],
        colors: isDark
            ? [
                const Color(0xFF2B303E).withValues(alpha: 0.76),
                const Color(0xFF1B1F2A).withValues(alpha: 0.68),
                const Color(0xFF141822).withValues(alpha: 0.76),
              ]
            : [
                const Color(0xFFFFFFFF).withValues(alpha: 0.72),
                const Color(0xFFF3F6FB).withValues(alpha: 0.58),
                const Color(0xFFEAF0F8).withValues(alpha: 0.66),
              ],
      ).createShader(rect);
    canvas.drawRRect(rrect, bodyPaint);

    // 2. 顶部内反射柔光带
    final topSheenRect = Rect.fromLTWH(
      radius * 0.35,
      1.0,
      size.width - radius * 0.7,
      size.height * 0.36,
    );
    final sheenPaint = Paint()
      ..shader = LinearGradient(
        begin: Alignment.topCenter,
        end: Alignment.bottomCenter,
        colors: [
          Colors.white.withValues(alpha: isDark ? 0.10 : 0.42),
          Colors.white.withValues(alpha: 0.0),
        ],
      ).createShader(topSheenRect);
    canvas.save();
    canvas.clipRRect(rrect);
    canvas.drawRect(topSheenRect, sheenPaint);
    canvas.restore();

    // 3. 方向性镜面高光内描边
    final innerStrokeRect = rect.deflate(0.6);
    final innerStrokeRRect = RRect.fromRectAndRadius(
      innerStrokeRect,
      Radius.circular(radius - 0.6),
    );
    final rimPaint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.1
      ..shader = LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        stops: const [0.0, 0.46, 1.0],
        colors: isDark
            ? [
                Colors.white.withValues(alpha: 0.26),
                Colors.white.withValues(alpha: 0.07),
                Colors.white.withValues(alpha: 0.16),
              ]
            : [
                Colors.white.withValues(alpha: 0.94),
                Colors.white.withValues(alpha: 0.42),
                Colors.white.withValues(alpha: 0.78),
              ],
      ).createShader(rect);
    canvas.drawRRect(innerStrokeRRect, rimPaint);

    // 4. 外缘锐利微细轮廓线（替代发虚的 spread BoxShadow）
    final outerStrokeRRect = RRect.fromRectAndRadius(
      rect.deflate(0.3),
      Radius.circular(radius - 0.3),
    );
    final hairlinePaint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.6
      ..color = isDark
          ? Colors.black.withValues(alpha: 0.38)
          : Colors.black.withValues(alpha: 0.075);
    canvas.drawRRect(outerStrokeRRect, hairlinePaint);
  }

  @override
  bool shouldRepaint(covariant _LiquidTrackPainter oldDelegate) =>
      oldDelegate.isDark != isDark;
}

/// 液态玻璃透镜胶囊绘制器：
/// - 静止态呈现精致中性玻璃胶囊；
/// - 按住/拖拽浮起时增强通透折射感、顶部动态随动镜面弧光、底部焦散反光与双层折光边缘。
class _LiquidLensPainter extends CustomPainter {
  final bool isDark;
  final double liftProgress;
  final double tiltX;

  const _LiquidLensPainter({
    required this.isDark,
    required this.liftProgress,
    required this.tiltX,
  });

  @override
  void paint(Canvas canvas, Size size) {
    if (size.width <= 0 || size.height <= 0) return;
    final rect = Offset.zero & size;
    final radius = size.height / 2;
    final rrect = RRect.fromRectAndRadius(rect, Radius.circular(radius));
    final lift = liftProgress.clamp(0.0, 1.0);

    // 1. 胶囊底部柔和浮起阴影
    final shadowAlpha = isDark
        ? lerpDouble(0.24, 0.42, lift)!
        : lerpDouble(0.075, 0.15, lift)!;
    final shadowBlur = lerpDouble(7.0, 15.0, lift)!;
    final shadowOffsetY = lerpDouble(2.0, 5.5, lift)!;
    final shadowPaint = Paint()
      ..color = Colors.black.withValues(alpha: shadowAlpha)
      ..maskFilter = MaskFilter.blur(BlurStyle.normal, shadowBlur);
    canvas.drawRRect(rrect.shift(Offset(0, shadowOffsetY)), shadowPaint);

    // 2. 中性玻璃透镜主体（浮起时中心略微更通透，边缘呈现折射厚重感）
    final bodyColors = isDark
        ? [
            Colors.white.withValues(alpha: lerpDouble(0.19, 0.24, lift)!),
            Colors.white.withValues(alpha: lerpDouble(0.11, 0.08, lift)!),
            Colors.white.withValues(alpha: lerpDouble(0.15, 0.19, lift)!),
          ]
        : [
            Colors.white.withValues(alpha: lerpDouble(0.88, 0.78, lift)!),
            Colors.white.withValues(alpha: lerpDouble(0.72, 0.50, lift)!),
            const Color(0xFFF4F7FC)
                .withValues(alpha: lerpDouble(0.82, 0.72, lift)!),
          ];
    final bodyPaint = Paint()
      ..shader = LinearGradient(
        begin: Alignment.topCenter,
        end: Alignment.bottomCenter,
        stops: const [0.0, 0.52, 1.0],
        colors: bodyColors,
      ).createShader(rect);
    canvas.drawRRect(rrect, bodyPaint);

    // 3. 随动镜面高光（随拖拽速度微移，模拟真实曲面玻璃反光）
    canvas.save();
    canvas.clipRRect(rrect);

    final specCenterX = (0.5 - tiltX * 0.22).clamp(0.18, 0.82);
    final specRect = Rect.fromLTWH(
      0,
      0,
      size.width,
      size.height * 0.56,
    );
    final specPaint = Paint()
      ..shader = RadialGradient(
        center: Alignment(specCenterX * 2 - 1, -1.0),
        radius: 1.15,
        colors: [
          Colors.white.withValues(
            alpha: isDark
                ? lerpDouble(0.20, 0.36, lift)!
                : lerpDouble(0.55, 0.82, lift)!,
          ),
          Colors.white.withValues(alpha: 0.0),
        ],
      ).createShader(specRect);
    canvas.drawRect(specRect, specPaint);

    // 4. 底部焦散反光带（浮起时更明显，强化水滴透镜立体感）
    final causticRect = Rect.fromLTWH(
      0,
      size.height * 0.62,
      size.width,
      size.height * 0.38,
    );
    final causticPaint = Paint()
      ..shader = RadialGradient(
        center: Alignment(tiltX * 0.35, 1.15),
        radius: 1.05,
        colors: [
          Colors.white.withValues(
            alpha: isDark
                ? lerpDouble(0.08, 0.22, lift)!
                : lerpDouble(0.28, 0.56, lift)!,
          ),
          Colors.white.withValues(alpha: 0.0),
        ],
      ).createShader(causticRect);
    canvas.drawRect(causticRect, causticPaint);

    // 5. 浮起时的极淡光学色散折光边缘（冷蓝/暖白微折射，克制不花哨）
    if (lift > 0.02) {
      final dispRRect = RRect.fromRectAndRadius(
        rect.deflate(1.5),
        Radius.circular(math.max(0.0, radius - 1.5)),
      );
      final dispPaint = Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.4
        ..shader = LinearGradient(
          begin: Alignment(-0.9 + tiltX * 0.3, -1.0),
          end: Alignment(0.9 + tiltX * 0.3, 1.0),
          colors: [
            const Color(0xFF93C5FD).withValues(alpha: 0.22 * lift),
            Colors.white.withValues(alpha: 0.04 * lift),
            const Color(0xFFFDE68A).withValues(alpha: 0.16 * lift),
          ],
        ).createShader(rect);
      canvas.drawRRect(dispRRect, dispPaint);
    }

    canvas.restore();

    // 6. 镜面外环高光边
    final rimWidth = lerpDouble(1.0, 1.35, lift)!;
    final rimRRect = RRect.fromRectAndRadius(
      rect.deflate(rimWidth / 2),
      Radius.circular(math.max(0.0, radius - rimWidth / 2)),
    );
    final rimPaint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = rimWidth
      ..shader = LinearGradient(
        begin: Alignment(-0.75 + tiltX * 0.25, -1.0),
        end: Alignment(0.75 + tiltX * 0.25, 1.0),
        stops: const [0.0, 0.45, 1.0],
        colors: isDark
            ? [
                Colors.white.withValues(alpha: lerpDouble(0.34, 0.56, lift)!),
                Colors.white.withValues(alpha: lerpDouble(0.08, 0.16, lift)!),
                Colors.white.withValues(alpha: lerpDouble(0.20, 0.38, lift)!),
              ]
            : [
                Colors.white.withValues(alpha: lerpDouble(0.96, 1.0, lift)!),
                Colors.white.withValues(alpha: lerpDouble(0.45, 0.62, lift)!),
                Colors.white.withValues(alpha: lerpDouble(0.84, 0.96, lift)!),
              ],
      ).createShader(rect);
    canvas.drawRRect(rimRRect, rimPaint);

    // 7. 亮色静止与浮起时的极细外轮廓，避免浅色底上胶囊边界发飘
    final edgePaint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.5
      ..color = isDark
          ? Colors.black.withValues(alpha: 0.24)
          : Colors.black.withValues(alpha: lerpDouble(0.06, 0.09, lift)!);
    canvas.drawRRect(
      RRect.fromRectAndRadius(
        rect.deflate(0.25),
        Radius.circular(math.max(0.0, radius - 0.25)),
      ),
      edgePaint,
    );
  }

  @override
  bool shouldRepaint(covariant _LiquidLensPainter oldDelegate) =>
      oldDelegate.isDark != isDark ||
      (oldDelegate.liftProgress - liftProgress).abs() > 0.002 ||
      (oldDelegate.tiltX - tiltX).abs() > 0.01;
}

/// 等宽、无勾选图标、切换零跳动的滑动胶囊分段 Tab（用于分应用抓包过滤等页面）。
class QingSegmentedTabs<T> extends StatelessWidget {
  final List<(T value, String label)> items;
  final T selected;
  final ValueChanged<T> onChanged;
  final Set<T> disabledValues;

  const QingSegmentedTabs({
    super.key,
    required this.items,
    required this.selected,
    required this.onChanged,
    this.disabledValues = const {},
  });

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final isDark = theme.brightness == Brightness.dark;
    final accent = theme.colorScheme.primary;
    final rawIdx = items.indexWhere((e) => e.$1 == selected);
    final selectedIdx = (rawIdx < 0 ? 0 : rawIdx).clamp(0, items.length - 1);
    final alignX = items.length <= 1
        ? 0.0
        : -1.0 + (2.0 * selectedIdx / (items.length - 1));

    return Container(
      height: 40,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest
            .withValues(alpha: isDark ? 0.72 : 0.85),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: isDark
              ? Colors.white.withValues(alpha: 0.08)
              : Colors.black.withValues(alpha: 0.06),
        ),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final slotWidth = constraints.maxWidth / items.length;
          return Stack(
            children: [
              AnimatedAlign(
                duration: const Duration(milliseconds: 240),
                curve: Curves.easeOutCubic,
                alignment: AlignmentDirectional(alignX, 0),
                child: Container(
                  width: slotWidth,
                  height: double.infinity,
                  decoration: BoxDecoration(
                    color: accent,
                    borderRadius: BorderRadius.circular(9.5),
                    boxShadow: [
                      BoxShadow(
                        color: accent.withValues(alpha: 0.28),
                        blurRadius: 8,
                        offset: const Offset(0, 2),
                      ),
                    ],
                  ),
                ),
              ),
              Row(
                children: items.map((entry) {
                  final isSel = entry.$1 == selected;
                  final isDisabled = disabledValues.contains(entry.$1);
                  final fg = isSel
                      ? (accent.computeLuminance() > 0.42
                          ? const Color(0xFF1A1610)
                          : Colors.white)
                      : isDisabled
                          ? theme.colorScheme.onSurfaceVariant
                              .withValues(alpha: 0.38)
                          : theme.colorScheme.onSurfaceVariant;
                  return Expanded(
                    child: GestureDetector(
                      behavior: HitTestBehavior.opaque,
                      onTap: isDisabled
                          ? null
                          : () {
                              if (!isSel) {
                                HapticFeedback.selectionClick();
                                onChanged(entry.$1);
                              }
                            },
                      child: Center(
                        child: AnimatedDefaultTextStyle(
                          duration: const Duration(milliseconds: 180),
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight:
                                isSel ? FontWeight.w700 : FontWeight.w500,
                            color: fg,
                          ),
                          child: Text(
                            entry.$2,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ),
                    ),
                  );
                }).toList(),
              ),
            ],
          );
        },
      ),
    );
  }
}

/// 统一平滑过渡的二级页面路由（右滑淡入 + 丝滑缓动曲线）。
PageRoute<T> qingPageRoute<T>(Widget page) {
  return PageRouteBuilder<T>(
    transitionDuration: const Duration(milliseconds: 260),
    reverseTransitionDuration: const Duration(milliseconds: 220),
    pageBuilder: (context, animation, secondaryAnimation) => page,
    transitionsBuilder: (context, animation, secondaryAnimation, child) {
      final curved = CurvedAnimation(
        parent: animation,
        curve: Curves.easeOutCubic,
        reverseCurve: Curves.easeInCubic,
      );
      return FadeTransition(
        opacity: Tween<double>(begin: 0.82, end: 1.0).animate(curved),
        child: SlideTransition(
          position: Tween<Offset>(
            begin: const Offset(0.06, 0),
            end: Offset.zero,
          ).animate(curved),
          child: child,
        ),
      );
    },
  );
}
