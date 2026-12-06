import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'format_utils.dart';

/// Minimalist 60-second throughput sparkline rendered with [CustomPaint] inside
/// a [RepaintBoundary].
///
/// Draws a calm flat baseline when fewer than 2 samples exist or throughput is
/// zero, and applies a minimum Y-axis floor ([defaultMinScaleBytesPerSec]) so
/// tiny background noise does not produce full-height spikes.
class SpeedSparkline extends StatefulWidget {
  const SpeedSparkline({
    super.key,
    required this.samples,
    required this.color,
    this.height = AppTokens.space24,
    this.minScaleBytesPerSec = defaultMinScaleBytesPerSec,
  });

  /// Stroke width of the sparkline curve and idle baseline.
  static const double strokeWidth = 1.5;

  /// Minimum Y-axis scale floor (64 KiB/s) to suppress low-byte noise spikes.
  static const int defaultMinScaleBytesPerSec = 64 * 1024;

  final List<int> samples;
  final Color color;
  final double height;
  final int minScaleBytesPerSec;

  @override
  State<SpeedSparkline> createState() => _SpeedSparklineState();
}

class _SpeedSparklineState extends State<SpeedSparkline>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final CurvedAnimation _curvedAnimation;
  late List<int> _previousSamples;
  bool _reduceMotion = false;

  @override
  void initState() {
    super.initState();
    _previousSamples = widget.samples;
    _controller = AnimationController(
      vsync: this,
      duration: AppTokens.durationMedium,
      value: 1.0,
    );
    _curvedAnimation = CurvedAnimation(
      parent: _controller,
      curve: AppTokens.curveDefault,
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final bool disableAnimations =
        MediaQuery.maybeDisableAnimationsOf(context) ?? false;
    if (_reduceMotion != disableAnimations) {
      _reduceMotion = disableAnimations;
      if (_reduceMotion && _controller.isAnimating) {
        _controller.value = 1.0;
        _previousSamples = widget.samples;
      }
    }
  }

  @override
  void didUpdateWidget(covariant SpeedSparkline oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!listEquals(oldWidget.samples, widget.samples)) {
      final bool reduceMotion =
          MediaQuery.maybeDisableAnimationsOf(context) ?? _reduceMotion;
      if (reduceMotion) {
        _previousSamples = widget.samples;
        _controller.value = 1.0;
      } else {
        _previousSamples = oldWidget.samples;
        _controller
          ..duration = AppTokens.durationMedium
          ..forward(from: 0.0);
      }
    }
  }

  @override
  void dispose() {
    _curvedAnimation.dispose();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ExcludeSemantics(
      child: SizedBox(
        width: double.infinity,
        height: widget.height,
        child: RepaintBoundary(
          child: CustomPaint(
            painter: _SpeedSparklinePainter(
              samples: widget.samples,
              previousSamples: _previousSamples,
              animation: _curvedAnimation,
              color: widget.color,
              minScaleBytesPerSec: widget.minScaleBytesPerSec,
            ),
          ),
        ),
      ),
    );
  }
}

class _SpeedSparklinePainter extends CustomPainter {
  _SpeedSparklinePainter({
    required this.samples,
    required this.previousSamples,
    required this.animation,
    required this.color,
    required this.minScaleBytesPerSec,
  }) : super(repaint: animation);

  final List<int> samples;
  final List<int> previousSamples;
  final Animation<double> animation;
  final Color color;
  final int minScaleBytesPerSec;

  static int _maxPositive(List<int> values) {
    int peak = 0;
    for (final int value in values) {
      if (value > peak) {
        peak = value;
      }
    }
    return peak;
  }

  static double _sampleAtNormalized(List<int> values, double u) {
    if (values.isEmpty) {
      return 0.0;
    }
    if (values.length == 1) {
      return math.max(0, values.first).toDouble();
    }
    final double pos = u.clamp(0.0, 1.0) * (values.length - 1);
    final int lo = pos.floor();
    final int hi = pos.ceil();
    final double frac = pos - lo;
    final double v0 = math.max(0, values[lo]).toDouble();
    final double v1 = math.max(0, values[hi]).toDouble();
    return v0 + (v1 - v0) * frac;
  }

  @override
  void paint(Canvas canvas, Size size) {
    if (size.width <= 0 || size.height <= 0) {
      return;
    }

    const double topPad = 2.0;
    const double bottomPad = 2.0;
    final double baselineY = math.max(topPad, size.height - bottomPad);
    final double drawableHeight = math.max(1.0, baselineY - topPad);

    final int currPeak = _maxPositive(samples);
    final bool currActive = samples.length >= 2 && currPeak > 0;
    final int prevPeak = _maxPositive(previousSamples);
    final bool prevActive = previousSamples.length >= 2 && prevPeak > 0;
    final double t = animation.value.clamp(0.0, 1.0);

    if (!currActive && (t >= 1.0 || !prevActive)) {
      final Paint baselinePaint = Paint()
        ..color = color.withValues(alpha: 0.32)
        ..strokeWidth = SpeedSparkline.strokeWidth
        ..strokeCap = StrokeCap.round
        ..style = PaintingStyle.stroke;
      canvas.drawLine(
        Offset(0, baselineY),
        Offset(size.width, baselineY),
        baselinePaint,
      );
      return;
    }

    final double floorScale = math.max(1, minScaleBytesPerSec).toDouble();
    final double currScale = math.max(currPeak.toDouble(), floorScale);
    final double prevScale = math.max(prevPeak.toDouble(), floorScale);

    final int count = currActive ? samples.length : previousSamples.length;
    final List<Offset> points = List<Offset>.generate(count, (int i) {
      final double u = count == 1 ? 0.0 : i / (count - 1);
      final double x = u * size.width;
      final double currNorm = currActive
          ? (math.max(0, samples[i]) / currScale).clamp(0.0, 1.0)
          : 0.0;
      final double norm;
      if (t >= 1.0) {
        norm = currNorm;
      } else {
        final double prevNorm = prevActive
            ? (_sampleAtNormalized(previousSamples, u) / prevScale)
                .clamp(0.0, 1.0)
            : 0.0;
        norm = ui.lerpDouble(prevNorm, currNorm, t) ?? currNorm;
      }
      final double y = baselineY - norm * drawableHeight;
      return Offset(x, y);
    });

    final Path linePath = Path()..moveTo(points.first.dx, points.first.dy);
    for (int i = 0; i < points.length - 1; i++) {
      final Offset p0 = points[i];
      final Offset p1 = points[i + 1];
      final double midX = (p0.dx + p1.dx) / 2.0;
      linePath.cubicTo(midX, p0.dy, midX, p1.dy, p1.dx, p1.dy);
    }

    final Path fillPath = Path.from(linePath)
      ..lineTo(points.last.dx, baselineY)
      ..lineTo(points.first.dx, baselineY)
      ..close();

    final Paint fillPaint = Paint()
      ..shader = ui.Gradient.linear(
        const Offset(0, topPad),
        Offset(0, baselineY),
        <Color>[
          color.withValues(alpha: 0.24),
          color.withValues(alpha: 0.0),
        ],
      )
      ..style = PaintingStyle.fill;
    canvas.drawPath(fillPath, fillPaint);

    final Paint linePaint = Paint()
      ..color = color
      ..strokeWidth = SpeedSparkline.strokeWidth
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;
    canvas.drawPath(linePath, linePaint);
  }

  @override
  bool shouldRepaint(covariant _SpeedSparklinePainter oldDelegate) {
    return oldDelegate.color != color ||
        oldDelegate.minScaleBytesPerSec != minScaleBytesPerSec ||
        !listEquals(oldDelegate.samples, samples) ||
        (animation.value < 1.0 &&
            !listEquals(oldDelegate.previousSamples, previousSamples));
  }
}

/// Compact throughput card displaying download (`↓`) and upload (`↑`) speeds
/// using `FontFeature.tabularFigures()`, along with a 60-second sparkline.
class SpeedTile extends StatelessWidget {
  const SpeedTile({
    super.key,
    required this.label,
    required this.downBytesPerSec,
    required this.upBytesPerSec,
    this.isActive = true,
    this.samples = const <int>[],
    this.sparklineColor,
  });

  final String label;
  final int downBytesPerSec;
  final int upBytesPerSec;
  final bool isActive;
  final List<int> samples;
  final Color? sparklineColor;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final TextStyle digitStyle = AppTokens.tabularFigures(
      (textTheme.bodyMedium ?? const TextStyle()).copyWith(
        color: palette.text,
        fontWeight: FontWeight.w600,
      ),
    );
    final Color resolvedSparklineColor =
        sparklineColor ?? (isActive ? palette.accent : palette.info);

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Row(
              children: <Widget>[
                Container(
                  width: AppTokens.space8,
                  height: AppTokens.space8,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: isActive ? palette.accent : palette.textDim,
                  ),
                ),
                const SizedBox(width: AppTokens.space8),
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: textTheme.labelMedium?.copyWith(
                      color: palette.textDim,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space8),
            Semantics(
              label:
                  '${l10n.speedDownloadLabel}: ${formatSpeed(downBytesPerSec, l10n)}',
              child: Text(
                '↓ ${formatSpeed(downBytesPerSec, l10n)}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: digitStyle,
              ),
            ),
            const SizedBox(height: AppTokens.space4),
            Semantics(
              label:
                  '${l10n.speedUploadLabel}: ${formatSpeed(upBytesPerSec, l10n)}',
              child: Text(
                '↑ ${formatSpeed(upBytesPerSec, l10n)}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: digitStyle.copyWith(
                  color: palette.textDim,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ),
            const SizedBox(height: AppTokens.space8),
            SpeedSparkline(
              samples: samples,
              color: resolvedSparklineColor,
            ),
          ],
        ),
      ),
    );
  }
}

/// Side-by-side **VPN** and **Direct** [SpeedTile] pair per TDD v3.5 §6.4.
class SpeedTilePair extends StatelessWidget {
  const SpeedTilePair({
    super.key,
    required this.vpnDownBytesPerSec,
    required this.vpnUpBytesPerSec,
    required this.directDownBytesPerSec,
    required this.directUpBytesPerSec,
    this.vpnActive = true,
    this.vpnSamples = const <int>[],
    this.directSamples = const <int>[],
  });

  final int vpnDownBytesPerSec;
  final int vpnUpBytesPerSec;
  final int directDownBytesPerSec;
  final int directUpBytesPerSec;
  final bool vpnActive;
  final List<int> vpnSamples;
  final List<int> directSamples;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    return Row(
      children: <Widget>[
        Expanded(
          child: SpeedTile(
            label: l10n.speedVpnLabel,
            downBytesPerSec: vpnDownBytesPerSec,
            upBytesPerSec: vpnUpBytesPerSec,
            isActive: vpnActive,
            samples: vpnSamples,
            sparklineColor: vpnActive ? palette.accent : palette.textDim,
          ),
        ),
        const SizedBox(width: AppTokens.space12),
        Expanded(
          child: SpeedTile(
            label: l10n.speedDirectLabel,
            downBytesPerSec: directDownBytesPerSec,
            upBytesPerSec: directUpBytesPerSec,
            isActive: false,
            samples: directSamples,
            sparklineColor: palette.info,
          ),
        ),
      ],
    );
  }
}
