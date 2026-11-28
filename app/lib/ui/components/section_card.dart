import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';

/// Standard bordered surface card used to group sections across screens.
class SectionCard extends StatelessWidget {
  const SectionCard({
    super.key,
    this.title,
    this.subtitle,
    required this.child,
  });

  final String? title;
  final String? subtitle;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Material(
      color: palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            if (title != null) ...<Widget>[
              Text(
                title!,
                style: textTheme.titleMedium?.copyWith(color: palette.text),
              ),
              if (subtitle != null) ...<Widget>[
                const SizedBox(height: AppTokens.space4),
                Text(
                  subtitle!,
                  style: textTheme.bodySmall?.copyWith(color: palette.textDim),
                ),
              ],
              const SizedBox(height: AppTokens.space12),
            ],
            child,
          ],
        ),
      ),
    );
  }
}
