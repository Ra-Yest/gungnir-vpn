import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';

/// Windows connection mode segmented switcher (`VPN | Zapret | Гибрид`) placed
/// directly under `NodeChip` per TDD v3.5 §6.5.1.
class HomeModeSwitcher extends StatelessWidget {
  const HomeModeSwitcher({
    super.key,
    required this.mode,
    required this.onChanged,
    this.enabled = true,
    this.compact = false,
  });

  final pb.ConnectionMode mode;
  final ValueChanged<pb.ConnectionMode> onChanged;
  final bool enabled;
  final bool compact;

  pb.ConnectionMode get _normalizedMode {
    switch (mode) {
      case pb.ConnectionMode.CONNECTION_MODE_ZAPRET:
        return pb.ConnectionMode.CONNECTION_MODE_ZAPRET;
      case pb.ConnectionMode.CONNECTION_MODE_HYBRID:
        return pb.ConnectionMode.CONNECTION_MODE_HYBRID;
      case pb.ConnectionMode.CONNECTION_MODE_VPN:
      case pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED:
      default:
        return pb.ConnectionMode.CONNECTION_MODE_VPN;
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final pb.ConnectionMode current = _normalizedMode;

    return Semantics(
      label: l10n.modeSwitcherLabel,
      child: SegmentedButton<pb.ConnectionMode>(
        showSelectedIcon: false,
        style: ButtonStyle(
          minimumSize: WidgetStatePropertyAll<Size>(
            compact
                ? const Size(40, 34)
                : const Size(AppTokens.minTouchTarget, AppTokens.minTouchTarget),
          ),
          tapTargetSize: compact
              ? MaterialTapTargetSize.shrinkWrap
              : MaterialTapTargetSize.padded,
          visualDensity: compact
              ? VisualDensity.compact
              : VisualDensity.standard,
          padding: WidgetStatePropertyAll<EdgeInsetsGeometry>(
            compact
                ? const EdgeInsets.symmetric(
                    horizontal: AppTokens.space8,
                    vertical: AppTokens.space4,
                  )
                : const EdgeInsets.symmetric(
                    horizontal: AppTokens.space12,
                    vertical: AppTokens.space8,
                  ),
          ),
          backgroundColor: WidgetStateProperty.resolveWith<Color>(
            (Set<WidgetState> states) {
              if (states.contains(WidgetState.selected)) {
                return palette.surfaceHi;
              }
              return palette.surface;
            },
          ),
          foregroundColor: WidgetStateProperty.resolveWith<Color>(
            (Set<WidgetState> states) {
              if (states.contains(WidgetState.disabled)) {
                return palette.textDim;
              }
              if (states.contains(WidgetState.selected)) {
                return palette.accentText;
              }
              return palette.textDim;
            },
          ),
          side: WidgetStatePropertyAll<BorderSide>(
            BorderSide(
              color: palette.outline,
              width: AppTokens.outlineWidth,
            ),
          ),
          shape: WidgetStatePropertyAll<OutlinedBorder>(
            RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(AppTokens.radiusFull),
            ),
          ),
          textStyle: WidgetStatePropertyAll<TextStyle>(
            (compact ? textTheme.labelMedium : textTheme.labelLarge) ??
                const TextStyle(),
          ),
        ),
        segments: <ButtonSegment<pb.ConnectionMode>>[
          ButtonSegment<pb.ConnectionMode>(
            value: pb.ConnectionMode.CONNECTION_MODE_VPN,
            label: Text(
              l10n.modeVpn,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          ButtonSegment<pb.ConnectionMode>(
            value: pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
            label: Text(
              l10n.modeZapret,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          ButtonSegment<pb.ConnectionMode>(
            value: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
            label: Text(
              l10n.modeHybrid,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
        selected: <pb.ConnectionMode>{current},
        onSelectionChanged: enabled
            ? (Set<pb.ConnectionMode> next) {
                if (next.isNotEmpty) {
                  onChanged(next.first);
                }
              }
            : null,
      ),
    );
  }
}
