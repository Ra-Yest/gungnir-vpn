import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Item model for [StepList].
@immutable
class StepListItem {
  const StepListItem({
    required this.id,
    required this.title,
    required this.status,
    this.detail,
    this.elapsed,
  });

  final String id;
  final String title;
  final pb.StepStatus status;
  final String? detail;
  final Duration? elapsed;
}

/// Step-by-step progress list for 6-step Diagnostics and Zapret auto-probe
/// with per-step timing and a Cancel button.
class StepList extends StatelessWidget {
  const StepList({
    super.key,
    required this.items,
    this.totalElapsed,
    this.isRunning = false,
    this.onCancel,
  });

  final List<StepListItem> items;
  final Duration? totalElapsed;
  final bool isRunning;
  final VoidCallback? onCancel;

  static String _formatDuration(Duration duration, AppLocalizations l10n) {
    final int ms = duration.inMilliseconds;
    if (ms < 1000) {
      return l10n.stepDurationMs(ms);
    }
    return l10n.stepDurationSec((ms / 1000).toStringAsFixed(1));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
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
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            ...List<Widget>.generate(items.length, (int index) {
              final StepListItem step = items[index];
              final bool isLast = index == items.length - 1;
              return Padding(
                padding: EdgeInsets.only(
                  bottom: isLast ? 0.0 : AppTokens.space12,
                ),
                child: _StepRow(step: step),
              );
            }),
            if (totalElapsed != null ||
                (isRunning && onCancel != null)) ...<Widget>[
              const SizedBox(height: AppTokens.space16),
              Divider(
                height: AppTokens.outlineWidth,
                thickness: AppTokens.outlineWidth,
                color: palette.outline,
              ),
              const SizedBox(height: AppTokens.space12),
              Row(
                children: <Widget>[
                  if (totalElapsed != null)
                    Expanded(
                      child: Text(
                        l10n.stepElapsedTotal(
                          _formatDuration(totalElapsed!, l10n),
                        ),
                        style: AppTokens.tabularFigures(
                          (textTheme.bodySmall ?? const TextStyle())
                              .copyWith(color: palette.textDim),
                        ),
                      ),
                    )
                  else
                    const Spacer(),
                  if (isRunning && onCancel != null)
                    OutlinedButton(
                      onPressed: onCancel,
                      child: Text(l10n.actionCancel),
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

class _StepRow extends StatelessWidget {
  const _StepRow({required this.step});

  final StepListItem step;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final (IconData icon, Color color, String statusText) = switch (step.status) {
      pb.StepStatus.STEP_STATUS_RUNNING => (
          Icons.sync,
          palette.info,
          l10n.stepStatusRunning,
        ),
      pb.StepStatus.STEP_STATUS_PASSED => (
          Icons.check_circle_outline,
          palette.accent,
          l10n.stepStatusPassed,
        ),
      pb.StepStatus.STEP_STATUS_WARNING => (
          Icons.warning_amber_rounded,
          palette.warn,
          l10n.stepStatusWarning,
        ),
      pb.StepStatus.STEP_STATUS_FAILED => (
          Icons.error_outline,
          palette.danger,
          l10n.stepStatusFailed,
        ),
      pb.StepStatus.STEP_STATUS_CANCELLED => (
          Icons.cancel_outlined,
          palette.textDim,
          l10n.stepStatusCancelled,
        ),
      _ => (
          Icons.radio_button_unchecked,
          palette.textDim,
          l10n.stepStatusPending,
        ),
    };

    return Semantics(
      label: '${step.title}: $statusText',
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(icon, size: 20, color: color),
          const SizedBox(width: AppTokens.space12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                Text(
                  step.title,
                  style: textTheme.bodyMedium?.copyWith(
                    color: step.status == pb.StepStatus.STEP_STATUS_CANCELLED
                        ? palette.textDim
                        : palette.text,
                    fontWeight:
                        step.status == pb.StepStatus.STEP_STATUS_RUNNING
                            ? FontWeight.w600
                            : FontWeight.w400,
                  ),
                ),
                if (step.detail != null && step.detail!.isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space4),
                  Text(
                    step.detail!,
                    style: textTheme.bodySmall?.copyWith(color: palette.textDim),
                  ),
                ],
              ],
            ),
          ),
          if (step.elapsed != null) ...<Widget>[
            const SizedBox(width: AppTokens.space8),
            Text(
              StepList._formatDuration(step.elapsed!, l10n),
              style: AppTokens.tabularFigures(
                (textTheme.bodySmall ?? const TextStyle())
                    .copyWith(color: palette.textDim),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
