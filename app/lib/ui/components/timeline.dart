import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Presentation model for a single FSM transition or Watchdog event in [Timeline].
@immutable
class TimelineItem {
  const TimelineItem({
    required this.id,
    required this.timestamp,
    required this.state,
    required this.title,
    this.summary,
    this.reasonLabel,
  });

  final int id;
  final DateTime timestamp;
  final pb.ConnectionState state;
  final String title;
  final String? summary;
  final String? reasonLabel;
}

/// Human-readable event feed of FSM transitions and Watchdog triggers.
class Timeline extends StatelessWidget {
  const Timeline({
    super.key,
    required this.items,
  });

  final List<TimelineItem> items;

  static Color _colorForState(AppPalette palette, pb.ConnectionState state) {
    switch (state) {
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
      case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
      case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
      case pb.ConnectionState.CONNECTION_STATE_STARTING:
      case pb.ConnectionState.CONNECTION_STATE_PROBING:
        return palette.accent;
      case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
      case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
        return palette.warn;
      case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      case pb.ConnectionState.CONNECTION_STATE_FAULT:
        return palette.danger;
      default:
        return palette.textDim;
    }
  }

  static String _formatTime(DateTime dt) {
    final String h = dt.hour.toString().padLeft(2, '0');
    final String m = dt.minute.toString().padLeft(2, '0');
    final String s = dt.second.toString().padLeft(2, '0');
    return '$h:$m:$s';
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    if (items.isEmpty) {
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
          child: Center(
            child: Text(
              l10n.timelineEmpty,
              style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
            ),
          ),
        ),
      );
    }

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
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: List<Widget>.generate(items.length, (int index) {
            final TimelineItem item = items[index];
            final bool isLast = index == items.length - 1;
            final Color dotColor = _colorForState(palette, item.state);

            return IntrinsicHeight(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  SizedBox(
                    width: AppTokens.space16,
                    child: Column(
                      children: <Widget>[
                        const SizedBox(height: AppTokens.space4),
                        Container(
                          width: 10,
                          height: 10,
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            color: dotColor,
                          ),
                        ),
                        if (!isLast)
                          Expanded(
                            child: Container(
                              width: AppTokens.outlineWidth,
                              color: palette.outline,
                            ),
                          ),
                      ],
                    ),
                  ),
                  const SizedBox(width: AppTokens.space12),
                  Expanded(
                    child: Padding(
                      padding: EdgeInsets.only(
                        bottom: isLast ? 0.0 : AppTokens.space12,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          Row(
                            children: <Widget>[
                              Expanded(
                                child: Text(
                                  item.title,
                                  style: textTheme.labelLarge?.copyWith(
                                    color: palette.text,
                                  ),
                                ),
                              ),
                              const SizedBox(width: AppTokens.space8),
                              Text(
                                _formatTime(item.timestamp),
                                style: AppTokens.tabularFigures(
                                  (textTheme.bodySmall ?? const TextStyle())
                                      .copyWith(color: palette.textDim),
                                ),
                              ),
                            ],
                          ),
                          if (item.summary != null &&
                              item.summary!.isNotEmpty) ...<Widget>[
                            const SizedBox(height: AppTokens.space4),
                            Text(
                              item.summary!,
                              style: textTheme.bodySmall?.copyWith(
                                color: palette.textDim,
                              ),
                            ),
                          ],
                          if (item.reasonLabel != null &&
                              item.reasonLabel!.isNotEmpty) ...<Widget>[
                            const SizedBox(height: AppTokens.space4),
                            Text(
                              item.reasonLabel!,
                              style: textTheme.labelMedium?.copyWith(
                                color: dotColor,
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            );
          }),
        ),
      ),
    );
  }
}
