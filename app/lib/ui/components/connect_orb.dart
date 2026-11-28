import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Primary interactive VPN state indicator and toggle button (`220 px` Windows).
///
/// Wrapped in [RepaintBoundary] and rendered by a single [CustomPainter].
/// Connected breathing runs for at most 10 seconds and automatically pauses when
/// the app lifecycle is not resumed, unfocused, hidden, or when reduce-motion is
/// enabled.
class ConnectOrb extends StatefulWidget {
  const ConnectOrb({
    super.key,
    required this.state,
    this.onTap,
    this.onLongPress,
    this.size = defaultWindowsSize,
    this.isFocused = true,
    this.isHidden = false,
    this.probeCompleted,
    this.probeTotal,
    this.semanticStateLabel,
  });

  static const double defaultWindowsSize = 220.0;
  static const Duration breathingDuration = Duration(seconds: 4);
  static const Duration breathingMaxRunTime = Duration(seconds: 10);

  final pb.ConnectionState state;
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;
  final double size;
  final bool isFocused;
  final bool isHidden;
  final int? probeCompleted;
  final int? probeTotal;
  final String? semanticStateLabel;

  @override
  State<ConnectOrb> createState() => ConnectOrbState();
}

@visibleForTesting
class ConnectOrbState extends State<ConnectOrb>
    with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  late final AnimationController _controller;
  Timer? _breathingStopTimer;
  bool _breathingExpired = false;
  bool _lifecycleResumed = true;
  bool _hasKeyboardFocus = false;

  @visibleForTesting
  bool get isAnimatingForTest => _controller.isAnimating;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _controller = AnimationController(
      vsync: this,
      duration: ConnectOrb.breathingDuration,
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _syncAnimation(resetBreathingWindow: false);
  }

  @override
  void didUpdateWidget(covariant ConnectOrb oldWidget) {
    super.didUpdateWidget(oldWidget);
    final bool stateChanged = oldWidget.state != widget.state;
    final bool visibilityChanged = oldWidget.isFocused != widget.isFocused ||
        oldWidget.isHidden != widget.isHidden;
    if (stateChanged || visibilityChanged) {
      _syncAnimation(resetBreathingWindow: stateChanged);
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final bool resumed = state == AppLifecycleState.resumed;
    if (_lifecycleResumed != resumed) {
      _lifecycleResumed = resumed;
      _syncAnimation(resetBreathingWindow: false);
    }
  }

  bool get _isBreathingState =>
      widget.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;

  Duration? _animationPeriodForState(pb.ConnectionState state) {
    switch (state) {
      case pb.ConnectionState.CONNECTION_STATE_STARTING:
      case pb.ConnectionState.CONNECTION_STATE_PROBING:
      case pb.ConnectionState.CONNECTION_STATE_STOPPING:
        return const Duration(milliseconds: 1400);
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
        return const Duration(milliseconds: 1800);
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
        return ConnectOrb.breathingDuration;
      case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
        return const Duration(milliseconds: 1600);
      case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
      case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
        return const Duration(milliseconds: 1800);
      case pb.ConnectionState.CONNECTION_STATE_IDLE:
      case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
      case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
      case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      case pb.ConnectionState.CONNECTION_STATE_FAULT:
      case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
      default:
        return null;
    }
  }

  void _syncAnimation({required bool resetBreathingWindow}) {
    if (resetBreathingWindow) {
      _breathingStopTimer?.cancel();
      _breathingStopTimer = null;
      _breathingExpired = false;
    }

    final Duration? period = _animationPeriodForState(widget.state);
    final bool reduceMotion = MediaQuery.maybeDisableAnimationsOf(context) ?? false;
    final bool canRun = period != null &&
        !reduceMotion &&
        _lifecycleResumed &&
        widget.isFocused &&
        !widget.isHidden &&
        !(_isBreathingState && _breathingExpired);

    if (!canRun) {
      if (_controller.isAnimating) {
        _controller.stop();
      }
      if (!_isBreathingState) {
        _controller.value = 0.0;
      } else if (_breathingExpired) {
        _controller.value = 0.0;
      }
      return;
    }

    if (_isBreathingState && _breathingStopTimer == null) {
      _breathingStopTimer = Timer(ConnectOrb.breathingMaxRunTime, () {
        if (!mounted) {
          return;
        }
        _breathingExpired = true;
        _controller.stop();
        _controller.value = 0.0;
      });
    }

    if (_controller.duration != period) {
      _controller.duration = period;
    }
    if (!_controller.isAnimating) {
      _controller.repeat();
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _breathingStopTimer?.cancel();
    _controller.dispose();
    super.dispose();
  }

  String _resolveSemanticState(AppLocalizations l10n) {
    if (widget.semanticStateLabel != null &&
        widget.semanticStateLabel!.isNotEmpty) {
      return widget.semanticStateLabel!;
    }
    switch (widget.state) {
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
        return l10n.statusVpnOn;
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
        return l10n.statusConnectedUnverified;
      case pb.ConnectionState.CONNECTION_STATE_STARTING:
      case pb.ConnectionState.CONNECTION_STATE_PROBING:
        return l10n.statusConnecting;
      case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
        return l10n.statusApplying;
      case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
        return l10n.statusSwitching;
      case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
      case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
        return l10n.statusDegraded;
      case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
        return l10n.statusOffline;
      case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
        return l10n.statusSuspended;
      case pb.ConnectionState.CONNECTION_STATE_STOPPING:
        return l10n.statusStopping;
      case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      case pb.ConnectionState.CONNECTION_STATE_FAULT:
        return l10n.statusFault;
      case pb.ConnectionState.CONNECTION_STATE_IDLE:
      case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
      default:
        return l10n.statusVpnOff;
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final double effectiveSize = math.max(widget.size, AppTokens.minTouchTarget);

    final Map<CustomSemanticsAction, VoidCallback> customActions =
        <CustomSemanticsAction, VoidCallback>{};
    if (widget.onTap != null) {
      customActions[CustomSemanticsAction(label: l10n.orbActionToggle)] =
          widget.onTap!;
    }
    if (widget.onLongPress != null) {
      customActions[CustomSemanticsAction(label: l10n.orbActionSelectServer)] =
          widget.onLongPress!;
    }

    return Semantics(
      button: true,
      liveRegion: true,
      enabled: widget.onTap != null || widget.onLongPress != null,
      label: l10n.orbStateLabel(_resolveSemanticState(l10n)),
      onTap: widget.onTap,
      onLongPress: widget.onLongPress,
      customSemanticsActions: customActions.isEmpty ? null : customActions,
      child: FocusableActionDetector(
        enabled: widget.onTap != null,
        actions: <Type, Action<Intent>>{
          ActivateIntent: CallbackAction<ActivateIntent>(
            onInvoke: (ActivateIntent intent) {
              widget.onTap?.call();
              return null;
            },
          ),
          ButtonActivateIntent: CallbackAction<ButtonActivateIntent>(
            onInvoke: (ButtonActivateIntent intent) {
              widget.onTap?.call();
              return null;
            },
          ),
        },
        onShowFocusHighlight: (bool focused) {
          if (_hasKeyboardFocus != focused) {
            setState(() {
              _hasKeyboardFocus = focused;
            });
          }
        },
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: widget.onTap,
          onLongPress: widget.onLongPress,
          child: SizedBox(
            width: effectiveSize,
            height: effectiveSize,
            child: RepaintBoundary(
              child: AnimatedBuilder(
                animation: _controller,
                builder: (BuildContext context, Widget? child) {
                  return CustomPaint(
                    size: Size.square(effectiveSize),
                    painter: _ConnectOrbPainter(
                      state: widget.state,
                      palette: palette,
                      progress: _controller.value,
                      isKeyboardFocused: _hasKeyboardFocus,
                      probeCompleted: widget.probeCompleted,
                      probeTotal: widget.probeTotal,
                    ),
                  );
                },
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ConnectOrbPainter extends CustomPainter {
  const _ConnectOrbPainter({
    required this.state,
    required this.palette,
    required this.progress,
    required this.isKeyboardFocused,
    this.probeCompleted,
    this.probeTotal,
  });

  final pb.ConnectionState state;
  final AppPalette palette;
  final double progress;
  final bool isKeyboardFocused;
  final int? probeCompleted;
  final int? probeTotal;

  @override
  void paint(Canvas canvas, Size size) {
    final Offset center = Offset(size.width / 2, size.height / 2);
    final double radius = math.min(size.width, size.height) / 2 - 8.0;
    final Rect ringRect = Rect.fromCircle(center: center, radius: radius);

    final double breathWave = 0.5 - 0.5 * math.cos(progress * 2 * math.pi);

    // Optional soft radial glow for connected / transitioning accent states.
    if (state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
        state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
        state == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
        state == pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
        state == pb.ConnectionState.CONNECTION_STATE_SWITCHING ||
        state == pb.ConnectionState.CONNECTION_STATE_ROLLBACK) {
      final double glowAlpha =
          state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED
              ? 0.14 + 0.10 * breathWave
              : 0.10 + 0.08 * breathWave;
      final Paint glowPaint = Paint()
        ..shader = RadialGradient(
          colors: <Color>[
            palette.accent.withValues(alpha: glowAlpha),
            palette.accent.withValues(alpha: 0.0),
          ],
        ).createShader(Rect.fromCircle(center: center, radius: radius + 8.0));
      canvas.drawCircle(center, radius + 8.0, glowPaint);
    }

    // Base fill circle.
    final Paint fillPaint = Paint()
      ..color = palette.surface
      ..style = PaintingStyle.fill;
    canvas.drawCircle(center, radius, fillPaint);

    // Keyboard focus halo.
    if (isKeyboardFocused) {
      final Paint focusPaint = Paint()
        ..color = palette.info
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2.0;
      canvas.drawCircle(center, radius + 5.0, focusPaint);
    }

    // Ring & arc choreography per FSM state.
    Color glyphColor = palette.textDim;

    switch (state) {
      case pb.ConnectionState.CONNECTION_STATE_STARTING:
      case pb.ConnectionState.CONNECTION_STATE_PROBING:
      case pb.ConnectionState.CONNECTION_STATE_STOPPING:
        final bool isStopping =
            state == pb.ConnectionState.CONNECTION_STATE_STOPPING;
        final Color arcColor = isStopping ? palette.textDim : palette.accent;
        _drawRing(canvas, center, radius, palette.outline, 1.0);
        final double startAngle = progress * 2 * math.pi - math.pi / 2;
        const double sweepAngle = (240.0 * math.pi) / 180.0;
        final Paint arcPaint = Paint()
          ..color = arcColor
          ..style = PaintingStyle.stroke
          ..strokeWidth = 3.0
          ..strokeCap = StrokeCap.round;
        canvas.drawArc(ringRect, startAngle, sweepAngle, false, arcPaint);
        glyphColor = arcColor;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
        _drawRing(canvas, center, radius, palette.accent, 3.0);
        final Rect innerRect =
            Rect.fromCircle(center: center, radius: radius - 10.0);
        final double startAngle = progress * 2 * math.pi - math.pi / 2;
        final Paint innerArc = Paint()
          ..color = palette.accent.withValues(alpha: 0.85)
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1.5
          ..strokeCap = StrokeCap.round;
        canvas.drawArc(innerRect, startAngle, math.pi * 0.9, false, innerArc);
        glyphColor = palette.accent;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
        _drawRing(
          canvas,
          center,
          radius,
          palette.accent,
          3.0 + 0.75 * breathWave,
        );
        glyphColor = palette.accent;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
        final Color pulseColor =
            palette.accent.withValues(alpha: 0.65 + 0.35 * breathWave);
        _drawRing(canvas, center, radius, pulseColor, 3.0);
        glyphColor = palette.accent;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
      case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
        final Color warnRing =
            palette.warn.withValues(alpha: 0.72 + 0.28 * breathWave);
        _drawRing(canvas, center, radius, warnRing, 3.0);
        if ((state == pb.ConnectionState.CONNECTION_STATE_FAILOVER ||
                state == pb.ConnectionState.CONNECTION_STATE_QUARANTINE) &&
            probeTotal != null &&
            probeTotal! > 0) {
          final double ratio =
              ((probeCompleted ?? 0) / probeTotal!).clamp(0.0, 1.0);
          final Rect innerRect =
              Rect.fromCircle(center: center, radius: radius - 10.0);
          final Paint progressArc = Paint()
            ..color = palette.warn
            ..style = PaintingStyle.stroke
            ..strokeWidth = 2.0
            ..strokeCap = StrokeCap.round;
          canvas.drawArc(
            innerRect,
            -math.pi / 2,
            2 * math.pi * ratio,
            false,
            progressArc,
          );
        }
        glyphColor = palette.warn;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      case pb.ConnectionState.CONNECTION_STATE_FAULT:
        _drawRing(canvas, center, radius, palette.danger, 3.0);
        glyphColor = palette.danger;
        _drawPowerGlyph(canvas, center, radius * 0.30, glyphColor);
        break;

      case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
        _drawRing(canvas, center, radius, palette.outline, 2.0);
        _drawPowerGlyph(canvas, center, radius * 0.30, palette.textDim);
        _drawSlash(canvas, center, radius * 0.34, palette.textDim);
        break;

      case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
        _drawRing(canvas, center, radius, palette.outline, 2.0);
        _drawPauseGlyph(canvas, center, radius * 0.28, palette.textDim);
        break;

      case pb.ConnectionState.CONNECTION_STATE_IDLE:
      case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
      default:
        _drawRing(canvas, center, radius, palette.outline, 2.0);
        _drawPowerGlyph(canvas, center, radius * 0.30, palette.textDim);
        break;
    }
  }

  void _drawRing(
    Canvas canvas,
    Offset center,
    double radius,
    Color color,
    double strokeWidth,
  ) {
    final Paint ringPaint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth;
    canvas.drawCircle(center, radius, ringPaint);
  }

  void _drawPowerGlyph(
    Canvas canvas,
    Offset center,
    double glyphRadius,
    Color color,
  ) {
    final Paint glyphPaint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3.0
      ..strokeCap = StrokeCap.round;
    final Rect arcRect = Rect.fromCircle(center: center, radius: glyphRadius);
    // Open top gap from -125 deg to -55 deg -> sweep 290 deg starting at -55 deg.
    const double start = (-55.0 * math.pi) / 180.0;
    const double sweep = (290.0 * math.pi) / 180.0;
    canvas.drawArc(arcRect, start, sweep, false, glyphPaint);
    canvas.drawLine(
      Offset(center.dx, center.dy - glyphRadius * 1.08),
      Offset(center.dx, center.dy - glyphRadius * 0.12),
      glyphPaint,
    );
  }

  void _drawPauseGlyph(
    Canvas canvas,
    Offset center,
    double halfSpan,
    Color color,
  ) {
    final Paint barPaint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 4.0
      ..strokeCap = StrokeCap.round;
    final double offsetX = halfSpan * 0.45;
    canvas.drawLine(
      Offset(center.dx - offsetX, center.dy - halfSpan),
      Offset(center.dx - offsetX, center.dy + halfSpan),
      barPaint,
    );
    canvas.drawLine(
      Offset(center.dx + offsetX, center.dy - halfSpan),
      Offset(center.dx + offsetX, center.dy + halfSpan),
      barPaint,
    );
  }

  void _drawSlash(
    Canvas canvas,
    Offset center,
    double halfSpan,
    Color color,
  ) {
    final Paint slashPaint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3.0
      ..strokeCap = StrokeCap.round;
    canvas.drawLine(
      Offset(center.dx - halfSpan, center.dy + halfSpan),
      Offset(center.dx + halfSpan, center.dy - halfSpan),
      slashPaint,
    );
  }

  @override
  bool shouldRepaint(covariant _ConnectOrbPainter oldDelegate) {
    return oldDelegate.state != state ||
        oldDelegate.progress != progress ||
        oldDelegate.palette != palette ||
        oldDelegate.isKeyboardFocused != isKeyboardFocused ||
        oldDelegate.probeCompleted != probeCompleted ||
        oldDelegate.probeTotal != probeTotal;
  }
}
