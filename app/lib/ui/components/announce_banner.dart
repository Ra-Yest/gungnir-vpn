import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Displays a provider announcement banner (<= 200 chars) dismissible by its
/// SHA-256 hash.
class AnnounceBanner extends StatelessWidget {
  const AnnounceBanner({
    super.key,
    required this.text,
    required this.sha256Hash,
    this.onDismiss,
    this.onTap,
  });

  static const int maxDisplayLength = 200;

  final String text;
  final String sha256Hash;
  final ValueChanged<String>? onDismiss;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final Characters chars = text.characters;
    final String clamped = chars.length > maxDisplayLength
        ? '${chars.take(maxDisplayLength - 1)}…'
        : text;

    final RoundedRectangleBorder shape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(AppTokens.radiusCard),
      side: BorderSide(
        color: palette.info,
        width: AppTokens.outlineWidth,
      ),
    );

    return Material(
      color: palette.surface,
      shape: shape,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        customBorder: shape,
        hoverColor: palette.surfaceHi,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            AppTokens.space16,
            AppTokens.space12,
            AppTokens.space8,
            AppTokens.space12,
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.only(top: AppTokens.space4),
                child: Icon(
                  Icons.campaign_outlined,
                  size: 20,
                  color: palette.info,
                ),
              ),
              const SizedBox(width: AppTokens.space12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Text(
                      l10n.announceTitle,
                      style: textTheme.labelMedium?.copyWith(
                        color: palette.info,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: AppTokens.space4),
                    Text(
                      clamped,
                      style: textTheme.bodyMedium?.copyWith(color: palette.text),
                    ),
                  ],
                ),
              ),
              if (onDismiss != null)
                IconButton(
                  onPressed: () => onDismiss!(sha256Hash),
                  tooltip: l10n.announceDismissTooltip,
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
