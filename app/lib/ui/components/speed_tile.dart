import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';
import 'format_utils.dart';

/// Compact throughput card displaying download (`↓`) and upload (`↑`) speeds
/// using `FontFeature.tabularFigures()`.
class SpeedTile extends StatelessWidget {
  const SpeedTile({
    super.key,
    required this.label,
    required this.downBytesPerSec,
    required this.upBytesPerSec,
    this.isActive = true,
  });

  final String label;
  final int downBytesPerSec;
  final int upBytesPerSec;
  final bool isActive;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final TextStyle digitStyle = AppTokens.tabularFigures(
      (textTheme.bodyMedium ?? const TextStyle()).copyWith(
        color: palette.text,
        fontWeight: FontWeight.w600,
      ),
    );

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
        padding: const EdgeInsets.all(AppTokens.space12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Row(
              children: <Widget>[
                Container(
                  width: AppTokens.space8,
                  height: AppTokens.space8,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: isActive ? palette.accent : palette.textDim,
                  ),
                ),
                const SizedBox(width: AppTokens.space8),
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: textTheme.labelMedium?.copyWith(
                      color: palette.textDim,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space8),
            Semantics(
              label:
                  '${l10n.speedDownloadLabel}: ${formatSpeed(downBytesPerSec, l10n)}',
              child: Text(
                '↓ ${formatSpeed(downBytesPerSec, l10n)}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: digitStyle,
              ),
            ),
            const SizedBox(height: AppTokens.space4),
            Semantics(
              label:
                  '${l10n.speedUploadLabel}: ${formatSpeed(upBytesPerSec, l10n)}',
              child: Text(
                '↑ ${formatSpeed(upBytesPerSec, l10n)}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: digitStyle.copyWith(
                  color: palette.textDim,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Side-by-side **VPN** and **Direct** [SpeedTile] pair per TDD v3.5 §6.4.
class SpeedTilePair extends StatelessWidget {
  const SpeedTilePair({
    super.key,
    required this.vpnDownBytesPerSec,
    required this.vpnUpBytesPerSec,
    required this.directDownBytesPerSec,
    required this.directUpBytesPerSec,
    this.vpnActive = true,
  });

  final int vpnDownBytesPerSec;
  final int vpnUpBytesPerSec;
  final int directDownBytesPerSec;
  final int directUpBytesPerSec;
  final bool vpnActive;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Row(
      children: <Widget>[
        Expanded(
          child: SpeedTile(
            label: l10n.speedVpnLabel,
            downBytesPerSec: vpnDownBytesPerSec,
            upBytesPerSec: vpnUpBytesPerSec,
            isActive: vpnActive,
          ),
        ),
        const SizedBox(width: AppTokens.space12),
        Expanded(
          child: SpeedTile(
            label: l10n.speedDirectLabel,
            downBytesPerSec: directDownBytesPerSec,
            upBytesPerSec: directUpBytesPerSec,
            isActive: false,
          ),
        ),
      ],
    );
  }
}
