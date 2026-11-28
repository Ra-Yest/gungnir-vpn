import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'format_utils.dart';

/// Displays subscription traffic usage, expiry countdown, and optional Renew CTA.
///
/// Honors `C-SUB-EXPIRY-VAL`:
/// - `totalBytes <= 0` (or `isUnlimited == true`) renders `'∞'`.
/// - When `hasExpiry == false`, hides the expiry countdown and suppresses
///   expiry-based Renew CTA fallback.
/// - When `hasExpiry == true`, `isExpired == false`, and `daysRemaining == 0`,
///   renders non-expired `< 1 дн.` (with remaining hours if > 0) and never
///   treats it as expired.
class UsageBar extends StatelessWidget {
  const UsageBar({
    super.key,
    required this.uploadBytes,
    required this.downloadBytes,
    required this.totalBytes,
    required this.isExpired,
    required this.daysRemaining,
    this.hoursRemaining = 0,
    this.hasExpiry = true,
    this.isUnlimited,
    this.isQuotaExceeded,
    this.usagePercent,
    this.showRenewButton,
    this.onRenew,
  });

  final int uploadBytes;
  final int downloadBytes;
  final int totalBytes;
  final bool isExpired;
  final int daysRemaining;
  final int hoursRemaining;
  final bool hasExpiry;
  final bool? isUnlimited;
  final bool? isQuotaExceeded;
  final int? usagePercent;
  final bool? showRenewButton;
  final VoidCallback? onRenew;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final int usedBytes =
        (uploadBytes < 0 ? 0 : uploadBytes) + (downloadBytes < 0 ? 0 : downloadBytes);
    final bool effectiveUnlimited = (isUnlimited ?? false) || totalBytes <= 0;
    final int effectivePercent = effectiveUnlimited
        ? 0
        : (usagePercent ??
                ((totalBytes > 0) ? ((usedBytes * 100) ~/ totalBytes) : 0))
            .clamp(0, 100);
    final bool quotaExceeded =
        !effectiveUnlimited && (isQuotaExceeded ?? (effectivePercent >= 100));

    final Color barColor;
    if (effectiveUnlimited) {
      barColor = palette.accent;
    } else if (effectivePercent > 95 || quotaExceeded) {
      barColor = palette.danger;
    } else if (effectivePercent >= 80) {
      barColor = palette.warn;
    } else {
      barColor = palette.accent;
    }

    final String quotaSummary = effectiveUnlimited
        ? '${formatBytes(usedBytes, l10n)} / ${l10n.subscriptionUnlimitedSymbol}'
        : '${formatBytes(usedBytes, l10n)} / ${formatBytes(totalBytes, l10n)} · $effectivePercent%';

    // CRITICAL: Check hasExpiry before expiry/daysRemaining, and isExpired strictly before daysRemaining == 0.
    final String? expiryText;
    final Color? expiryColor;
    if (!hasExpiry) {
      expiryText = null;
      expiryColor = null;
    } else if (isExpired) {
      expiryText = l10n.subscriptionExpired;
      expiryColor = palette.danger;
    } else if (daysRemaining <= 0) {
      expiryText = hoursRemaining > 0
          ? l10n.subscriptionLessThanDayWithHours(hoursRemaining)
          : l10n.subscriptionLessThanDay;
      expiryColor = palette.warnText;
    } else {
      expiryText = l10n.daysRemaining(daysRemaining);
      expiryColor = daysRemaining <= 3 ? palette.warnText : palette.textDim;
    }

    final bool shouldShowRenew = showRenewButton ??
        ((hasExpiry && (isExpired || daysRemaining <= 3)) || quotaExceeded);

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
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: AppTokens.space8,
              runSpacing: AppTokens.space4,
              children: <Widget>[
                Text(
                  l10n.subscriptionLabel,
                  style: textTheme.titleMedium?.copyWith(color: palette.text),
                ),
                Semantics(
                  label: effectiveUnlimited
                      ? l10n.subscriptionUnlimitedLabel
                      : quotaSummary,
                  child: Text(
                    quotaSummary,
                    style: AppTokens.tabularFigures(
                      (textTheme.bodyMedium ?? const TextStyle()).copyWith(
                        color: palette.text,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space12),
            ClipRRect(
              borderRadius: BorderRadius.circular(AppTokens.radiusFull),
              child: SizedBox(
                height: AppTokens.space8,
                child: ColoredBox(
                  color: palette.surfaceHi,
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: FractionallySizedBox(
                      widthFactor:
                          effectiveUnlimited ? 0.0 : (effectivePercent / 100.0),
                      heightFactor: 1.0,
                      child: ColoredBox(color: barColor),
                    ),
                  ),
                ),
              ),
            ),
            if (expiryText != null || shouldShowRenew) ...<Widget>[
              const SizedBox(height: AppTokens.space12),
              Row(
                children: <Widget>[
                  if (expiryText != null)
                    Expanded(
                      child: Text(
                        expiryText,
                        style: AppTokens.tabularFigures(
                          (textTheme.bodySmall ?? const TextStyle()).copyWith(
                            color: expiryColor,
                            fontWeight: isExpired || daysRemaining <= 3
                                ? FontWeight.w600
                                : FontWeight.w400,
                          ),
                        ),
                      ),
                    )
                  else
                    const Spacer(),
                  if (shouldShowRenew) ...<Widget>[
                    if (expiryText != null)
                      const SizedBox(width: AppTokens.space12),
                    FilledButton(
                      onPressed: onRenew,
                      child: Text(l10n.actionRenew),
                    ),
                  ],
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}
