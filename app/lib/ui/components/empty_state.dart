import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';

/// Empty-state placeholder used on first launch, offline onboarding, or
/// empty search results.
class EmptyState extends StatelessWidget {
  const EmptyState({
    super.key,
    required this.icon,
    required this.title,
    this.subtitle,
    this.actionLabel,
    this.onAction,
    this.secondaryActionLabel,
    this.onSecondaryAction,
  });

  final IconData icon;
  final String title;
  final String? subtitle;
  final String? actionLabel;
  final VoidCallback? onAction;
  final String? secondaryActionLabel;
  final VoidCallback? onSecondaryAction;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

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
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.center,
          children: <Widget>[
            Icon(
              icon,
              size: 40,
              color: palette.textDim,
            ),
            const SizedBox(height: AppTokens.space12),
            Text(
              title,
              style: textTheme.titleMedium?.copyWith(color: palette.text),
              textAlign: TextAlign.center,
            ),
            if (subtitle != null && subtitle!.isNotEmpty) ...<Widget>[
              const SizedBox(height: AppTokens.space8),
              Text(
                subtitle!,
                style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
                textAlign: TextAlign.center,
              ),
            ],
            if ((actionLabel != null && onAction != null) ||
                (secondaryActionLabel != null &&
                    onSecondaryAction != null)) ...<Widget>[
              const SizedBox(height: AppTokens.space16),
              Wrap(
                spacing: AppTokens.space8,
                runSpacing: AppTokens.space8,
                alignment: WrapAlignment.center,
                children: <Widget>[
                  if (actionLabel != null && onAction != null)
                    FilledButton(
                      onPressed: onAction,
                      child: Text(actionLabel!),
                    ),
                  if (secondaryActionLabel != null && onSecondaryAction != null)
                    OutlinedButton(
                      onPressed: onSecondaryAction,
                      child: Text(secondaryActionLabel!),
                    ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}
