import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'country_flag.dart';
import 'latency_chip.dart';

/// Compact selector chip showing the active server flag, name, and latency.
class NodeChip extends StatelessWidget {
  const NodeChip({
    super.key,
    required this.name,
    this.countryCode,
    this.countryFlag,
    this.latencyMs,
    this.isAuto = false,
    this.onTap,
  });

  final String name;
  final String? countryCode;
  final String? countryFlag;
  final int? latencyMs;
  final bool isAuto;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final String? resolvedCode = resolveCountryCode(
      countryCode: countryCode,
      countryFlag: countryFlag,
      remarks: name,
    );
    final String cleanName = stripFlagEmojis(name);
    final String displayLabel = isAuto
        ? formatPoolTitle(cleanName, autoLabel: l10n.nodeAutoLabel)
        : (cleanName.isNotEmpty ? cleanName : name);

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
                  CountryFlag(
                    countryCode: resolvedCode,
                    countryFlag: countryFlag,
                    size: 18,
                    fallbackIcon: isAuto ? Icons.auto_awesome : Icons.public,
                  ),
                  const SizedBox(width: AppTokens.space8),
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
