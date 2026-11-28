import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Compact yellow warning strip for non-critical events (e.g. `SUB_FETCH_FAIL`,
/// `ROLLBACK_APPLIED`).
///
/// Accepts pre-resolved [title], [hint], and [actionLabel] presentation props
/// without loading `reasons.ru.json` directly.
class InlineNotice extends StatelessWidget {
  const InlineNotice({
    super.key,
    required this.title,
    this.hint,
    this.actionLabel,
    this.onAction,
    this.onDismiss,
  });

  final String title;
  final String? hint;
  final String? actionLabel;
  final VoidCallback? onAction;
  final VoidCallback? onDismiss;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: palette.surfaceHi,
          borderRadius: BorderRadius.circular(AppTokens.radiusCard),
          border: Border.all(
            color: palette.warn,
            width: AppTokens.outlineWidth,
          ),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppTokens.space12,
            vertical: AppTokens.space8,
          ),
          child: Row(
            children: <Widget>[
              Icon(
                Icons.warning_amber_rounded,
                size: 20,
                color: palette.warn,
              ),
              const SizedBox(width: AppTokens.space12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Text(
                      title,
                      style: textTheme.labelLarge?.copyWith(
                        color: palette.warnText,
                      ),
                    ),
                    if (hint != null && hint!.isNotEmpty) ...<Widget>[
                      const SizedBox(height: AppTokens.space4),
                      Text(
                        hint!,
                        style: textTheme.bodySmall?.copyWith(
                          color: palette.text,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              if (actionLabel != null &&
                  actionLabel!.isNotEmpty &&
                  onAction != null) ...<Widget>[
                const SizedBox(width: AppTokens.space8),
                TextButton(
                  onPressed: onAction,
                  style: TextButton.styleFrom(
                    foregroundColor: palette.warnText,
                  ),
                  child: Text(actionLabel!),
                ),
              ],
              if (onDismiss != null)
                IconButton(
                  onPressed: onDismiss,
                  tooltip: l10n.noticeDismissTooltip,
                  constraints: const BoxConstraints(
                    minWidth: AppTokens.minTouchTarget,
                    minHeight: AppTokens.minTouchTarget,
                  ),
                  icon: Icon(
                    Icons.close,
                    size: 18,
                    color: palette.textDim,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
