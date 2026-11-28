import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';

/// Flat loading placeholder block that respects `reduceMotion` /
/// `MediaQuery.disableAnimations`.
class Skeleton extends StatefulWidget {
  const Skeleton({
    super.key,
    this.width,
    this.height = AppTokens.space16,
    this.borderRadius,
  });

  final double? width;
  final double height;
  final BorderRadius? borderRadius;

  @override
  State<Skeleton> createState() => _SkeletonState();
}

class _SkeletonState extends State<Skeleton>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1200),
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final bool reduceMotion =
        MediaQuery.maybeDisableAnimationsOf(context) ?? false;
    if (reduceMotion) {
      _controller.stop();
      _controller.value = 0.0;
    } else if (!_controller.isAnimating) {
      _controller.repeat(reverse: true);
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final BorderRadius resolvedRadius =
        widget.borderRadius ?? BorderRadius.circular(AppTokens.space8);

    return AnimatedBuilder(
      animation: _controller,
      builder: (BuildContext context, Widget? child) {
        final Color fill = Color.lerp(
              palette.surfaceHi,
              palette.outline,
              _controller.value * 0.6,
            ) ??
            palette.surfaceHi;
        return Container(
          width: widget.width,
          height: widget.height,
          decoration: BoxDecoration(
            color: fill,
            borderRadius: resolvedRadius,
          ),
        );
      },
    );
  }
}

/// Composite card skeleton for loading subscription profiles or server lists.
class SkeletonCard extends StatelessWidget {
  const SkeletonCard({
    super.key,
    this.lines = 3,
  });

  final int lines;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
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
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: List<Widget>.generate(lines, (int index) {
            final bool isLast = index == lines - 1;
            return Padding(
              padding: EdgeInsets.only(
                bottom: isLast ? 0.0 : AppTokens.space8,
              ),
              child: Skeleton(
                width: isLast ? 140.0 : double.infinity,
                height: index == 0 ? AppTokens.space16 : AppTokens.space12,
              ),
            );
          }),
        ),
      ),
    );
  }
}
