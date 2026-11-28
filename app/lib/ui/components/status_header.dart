import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'format_utils.dart';

/// Displays the primary FSM status title and geo/latency/exit-IP subtitle.
///
/// Clicking the IP / status line toggles **Streamer Mode**, masking any IP as
/// `95.•••.•••.•••`.
class StatusHeader extends StatelessWidget {
  const StatusHeader({
    super.key,
    required this.title,
    this.subtitleOverride,
    this.countryFlag,
    this.locationName,
    this.latencyMs,
    this.exitIp,
    this.streamerMode = false,
    this.onToggleStreamerMode,
    this.showGeoAttribution = false,
    this.titleColor,
  });

  final String title;
  final String? subtitleOverride;
  final String? countryFlag;
  final String? locationName;
  final int? latencyMs;
  final String? exitIp;
  final bool streamerMode;
  final VoidCallback? onToggleStreamerMode;
  final bool showGeoAttribution;
  final Color? titleColor;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final String subtitle = _buildSubtitle(l10n);
    final bool hasIpToggle =
        onToggleStreamerMode != null && exitIp != null && exitIp!.isNotEmpty;

    final Widget subtitleText = Text(
      subtitle,
      style: AppTokens.tabularFigures(
        (textTheme.bodyMedium ?? const TextStyle()).copyWith(
          color: palette.textDim,
        ),
      ),
      textAlign: TextAlign.center,
    );

    return Semantics(
      liveRegion: true,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.center,
        children: <Widget>[
          Text(
            title,
            style: textTheme.headlineSmall?.copyWith(
              color: titleColor ?? palette.text,
            ),
            textAlign: TextAlign.center,
          ),
          if (subtitle.isNotEmpty) ...<Widget>[
            const SizedBox(height: AppTokens.space4),
            if (hasIpToggle)
              Semantics(
                button: true,
                label: streamerMode
                    ? l10n.streamerModeOnLabel
                    : l10n.streamerModeOffLabel,
                child: InkWell(
                  onTap: onToggleStreamerMode,
                  borderRadius: BorderRadius.circular(AppTokens.radiusFull),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(
                      minWidth: AppTokens.minTouchTarget,
                      minHeight: AppTokens.minTouchTarget,
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppTokens.space12,
                        vertical: AppTokens.space8,
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          Flexible(child: subtitleText),
                          const SizedBox(width: AppTokens.space8),
                          Icon(
                            streamerMode
                                ? Icons.visibility_off_outlined
                                : Icons.visibility_outlined,
                            size: 16,
                            color: palette.textDim,
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              )
            else
              subtitleText,
          ],
          if (showGeoAttribution &&
              (exitIp != null && exitIp!.isNotEmpty ||
                  locationName != null && locationName!.isNotEmpty)) ...<Widget>[
            const SizedBox(height: AppTokens.space4),
            Text(
              l10n.geoAttributionNote,
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              textAlign: TextAlign.center,
            ),
          ],
        ],
      ),
    );
  }

  String _buildSubtitle(AppLocalizations l10n) {
    if (subtitleOverride != null && subtitleOverride!.isNotEmpty) {
      return subtitleOverride!;
    }
    final List<String> parts = <String>[];
    final String loc = <String>[
      if (countryFlag != null && countryFlag!.isNotEmpty) countryFlag!,
      if (locationName != null && locationName!.isNotEmpty) locationName!,
    ].join(' ');
    if (loc.isNotEmpty) {
      parts.add(loc);
    }
    if (latencyMs != null && latencyMs! > 0) {
      parts.add(l10n.latencyMs(latencyMs!));
    }
    if (exitIp != null && exitIp!.isNotEmpty) {
      parts.add(streamerMode ? maskIpAddress(exitIp!) : exitIp!);
    }
    return parts.join(' · ');
  }
}
