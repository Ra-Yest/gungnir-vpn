import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'latency_chip.dart';

/// Compact selector chip showing the active server flag, name, and latency.
class NodeChip extends StatelessWidget {
  const NodeChip({
    super.key,
    required this.name,
    this.countryFlag,
    this.latencyMs,
    this.isAuto = false,
    this.onTap,
  });

  final String name;
  final String? countryFlag;
  final int? latencyMs;
  final bool isAuto;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final String displayLabel =
        isAuto ? '${l10n.nodeAutoLabel} · $name' : name;

    return Semantics(
      button: onTap != null,
      hint: onTap != null ? l10n.nodeChipSelectHint : null,
      child: Material(
        color: palette.surface,
        shape: StadiumBorder(
          side: BorderSide(
            color: palette.outline,
            width: AppTokens.outlineWidth,
          ),
        ),
        child: InkWell(
          onTap: onTap,
          customBorder: const StadiumBorder(),
          hoverColor: palette.surfaceHi,
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              minWidth: AppTokens.minTouchTarget,
              minHeight: AppTokens.minTouchTarget,
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: AppTokens.space16,
                vertical: AppTokens.space8,
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  if (countryFlag != null && countryFlag!.isNotEmpty) ...<Widget>[
                    Text(
                      countryFlag!,
                      style: textTheme.bodyLarge,
                    ),
                    const SizedBox(width: AppTokens.space8),
                  ] else ...<Widget>[
                    Icon(
                      Icons.public,
                      size: 18,
                      color: palette.textDim,
                    ),
                    const SizedBox(width: AppTokens.space8),
                  ],
                  Flexible(
                    child: Text(
                      displayLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: textTheme.bodyLarge?.copyWith(
                        color: palette.text,
                      ),
                    ),
                  ),
                  if (latencyMs != null) ...<Widget>[
                    const SizedBox(width: AppTokens.space8),
                    LatencyChip(latencyMs: latencyMs, compact: true),
                  ],
                  if (onTap != null) ...<Widget>[
                    const SizedBox(width: AppTokens.space4),
                    Icon(
                      Icons.chevron_right,
                      size: 20,
                      color: palette.textDim,
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
