import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Displays server latency with threshold colors (`<80`, `<200`, `>=200 ms`).
class LatencyChip extends StatelessWidget {
  const LatencyChip({
    super.key,
    required this.latencyMs,
    this.compact = false,
  });

  static const int fastThresholdMs = 80;
  static const int warnThresholdMs = 200;

  final int? latencyMs;
  final bool compact;

  /// Resolves the WCAG-verified text color for [latencyMs].
  static Color colorForLatency(AppPalette palette, int? latencyMs) {
    if (latencyMs == null || latencyMs <= 0) {
      return palette.textDim;
    }
    if (latencyMs < fastThresholdMs) {
      return palette.accentText;
    }
    if (latencyMs < warnThresholdMs) {
      return palette.warnText;
    }
    return palette.danger;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final int? value = latencyMs;
    final bool hasValue = value != null && value > 0;
    final String label =
        hasValue ? l10n.latencyMs(value) : l10n.latencyUnavailable;
    final Color fg = colorForLatency(palette, value);

    final Text textWidget = Text(
      label,
      style: AppTokens.tabularFigures(
        (textTheme.labelMedium ?? const TextStyle()).copyWith(
          color: fg,
          fontWeight: FontWeight.w600,
        ),
      ),
    );

    if (compact) {
      return textWidget;
    }

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surfaceHi,
        borderRadius: BorderRadius.circular(AppTokens.radiusFull),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppTokens.space12,
          vertical: AppTokens.space4,
        ),
        child: textWidget,
      ),
    );
  }
}
