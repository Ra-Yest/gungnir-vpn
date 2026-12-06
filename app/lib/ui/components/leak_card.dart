import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'country_flag.dart';
import 'format_utils.dart';

/// Displays exit point and DNS leak verification results while respecting
/// **Streamer Mode**.
class LeakCard extends StatelessWidget {
  const LeakCard({
    super.key,
    this.exitIp,
    this.countryCode,
    this.countryFlag,
    this.countryName,
    this.previousExitIp,
    this.dnsResolver,
    this.streamerMode = false,
    this.isVerified = true,
    this.onToggleStreamerMode,
  });

  final String? exitIp;
  final String? countryCode;
  final String? countryFlag;
  final String? countryName;
  final String? previousExitIp;
  final String? dnsResolver;
  final bool streamerMode;
  final bool isVerified;
  final VoidCallback? onToggleStreamerMode;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final String formattedExitIp =
        exitIp != null && exitIp!.isNotEmpty
            ? (streamerMode ? maskIpAddress(exitIp!) : exitIp!)
            : '';

    final String? resolvedCode = resolveCountryCode(
      countryCode: countryCode,
      countryFlag: countryFlag,
      remarks: countryName,
    );
    final String cleanCountryName =
        countryName != null ? stripFlagEmojis(countryName!) : '';

    final String locationPart = <String>[
      if (cleanCountryName.isNotEmpty) cleanCountryName,
      if (formattedExitIp.isNotEmpty) formattedExitIp,
    ].join(' ');

    final String exitLine = locationPart.isNotEmpty
        ? l10n.leakExitPoint(locationPart)
        : l10n.leakUnverified;

    final String? formattedPreviousIp =
        previousExitIp != null && previousExitIp!.isNotEmpty
            ? (streamerMode ? maskIpAddress(previousExitIp!) : previousExitIp!)
            : null;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: isVerified ? palette.outline : palette.accent,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(
                  isVerified
                      ? Icons.verified_user_outlined
                      : Icons.manage_search_outlined,
                  size: 20,
                  color: isVerified ? palette.accent : palette.info,
                ),
                const SizedBox(width: AppTokens.space8),
                Expanded(
                  child: Text(
                    l10n.leakCardTitle,
                    style: textTheme.titleMedium?.copyWith(color: palette.text),
                  ),
                ),
                if (onToggleStreamerMode != null)
                  IconButton(
                    onPressed: onToggleStreamerMode,
                    tooltip: streamerMode
                        ? l10n.streamerModeOnLabel
                        : l10n.streamerModeOffLabel,
                    constraints: const BoxConstraints(
                      minWidth: AppTokens.minTouchTarget,
                      minHeight: AppTokens.minTouchTarget,
                    ),
                    icon: Icon(
                      streamerMode
                          ? Icons.visibility_off_outlined
                          : Icons.visibility_outlined,
                      size: 20,
                      color: palette.textDim,
                    ),
                  ),
              ],
            ),
            const SizedBox(height: AppTokens.space8),
            Builder(
              builder: (BuildContext context) {
                final String fullExitText = formattedPreviousIp != null
                    ? '$exitLine (${l10n.leakPreviousIp(formattedPreviousIp)})'
                    : exitLine;
                final TextStyle exitStyle = AppTokens.tabularFigures(
                  (textTheme.bodyMedium ?? const TextStyle()).copyWith(
                    color: palette.text,
                  ),
                );
                if (resolvedCode != null && locationPart.isNotEmpty) {
                  return Text.rich(
                    TextSpan(
                      children: <InlineSpan>[
                        WidgetSpan(
                          alignment: PlaceholderAlignment.middle,
                          child: Padding(
                            padding: const EdgeInsets.only(
                              right: AppTokens.space4,
                            ),
                            child: CountryFlag(
                              countryCode: resolvedCode,
                              size: 16,
                              showFallbackIcon: false,
                            ),
                          ),
                        ),
                        TextSpan(text: fullExitText),
                      ],
                    ),
                    style: exitStyle,
                  );
                }
                return Text(fullExitText, style: exitStyle);
              },
            ),
            if (dnsResolver != null && dnsResolver!.isNotEmpty) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.leakDnsResolver(dnsResolver!),
                style: AppTokens.tabularFigures(
                  (textTheme.bodySmall ?? const TextStyle()).copyWith(
                    color: palette.textDim,
                  ),
                ),
              ),
            ],
            if (isVerified && locationPart.isNotEmpty) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.geoAttributionNote,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
