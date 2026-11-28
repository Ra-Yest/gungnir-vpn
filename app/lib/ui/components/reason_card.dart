import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Critical explanation card for `Attention` and `Fault` states.
///
/// Accepts resolved [title], [hint], and [actionLabel] presentation props
/// instead of loading `reasons.ru.json`. Supports optional `HWID_LIMIT` device
/// details (`deviceModel`, `deviceOs`, `maskedHwid`) with masked HWID copy.
class ReasonCard extends StatelessWidget {
  const ReasonCard({
    super.key,
    required this.title,
    required this.hint,
    this.actionLabel,
    this.onAction,
    this.onDetails,
    this.isFault = false,
    this.deviceModel,
    this.deviceOs,
    this.maskedHwid,
    this.onCopyHwid,
  });

  final String title;
  final String hint;
  final String? actionLabel;
  final VoidCallback? onAction;
  final VoidCallback? onDetails;
  final bool isFault;
  final String? deviceModel;
  final String? deviceOs;
  final String? maskedHwid;
  final VoidCallback? onCopyHwid;

  bool get _hasDeviceDetails =>
      (deviceModel != null && deviceModel!.isNotEmpty) ||
      (deviceOs != null && deviceOs!.isNotEmpty) ||
      (maskedHwid != null && maskedHwid!.isNotEmpty);

  Future<void> _handleCopyHwid(BuildContext context) async {
    if (maskedHwid != null && maskedHwid!.isNotEmpty) {
      await Clipboard.setData(ClipboardData(text: maskedHwid!));
    }
    onCopyHwid?.call();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final Color accentColor = palette.danger;

    return Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: palette.surface,
          borderRadius: BorderRadius.circular(AppTokens.radiusCard),
          border: Border.all(
            color: accentColor,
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
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Icon(
                    isFault ? Icons.error_outline : Icons.gpp_maybe_outlined,
                    size: 24,
                    color: accentColor,
                  ),
                  const SizedBox(width: AppTokens.space12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: <Widget>[
                        Text(
                          title,
                          style: textTheme.titleMedium?.copyWith(
                            color: accentColor,
                          ),
                        ),
                        const SizedBox(height: AppTokens.space4),
                        Text(
                          hint,
                          style: textTheme.bodyMedium?.copyWith(
                            color: palette.text,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              if (_hasDeviceDetails) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: palette.surfaceHi,
                    borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                    border: Border.all(
                      color: palette.outline,
                      width: AppTokens.outlineWidth,
                    ),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(AppTokens.space12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      mainAxisSize: MainAxisSize.min,
                      children: <Widget>[
                        Text(
                          l10n.deviceDetailsHeading,
                          style: textTheme.labelMedium?.copyWith(
                            color: palette.textDim,
                          ),
                        ),
                        const SizedBox(height: AppTokens.space8),
                        if (deviceModel != null && deviceModel!.isNotEmpty)
                          _DeviceRow(
                            label: l10n.deviceModelLabel,
                            value: deviceModel!,
                          ),
                        if (deviceOs != null && deviceOs!.isNotEmpty)
                          _DeviceRow(
                            label: l10n.deviceOsLabel,
                            value: deviceOs!,
                          ),
                        if (maskedHwid != null &&
                            maskedHwid!.isNotEmpty) ...<Widget>[
                          _DeviceRow(
                            label: l10n.deviceHwidLabel,
                            value: maskedHwid!,
                            tabular: true,
                          ),
                          const SizedBox(height: AppTokens.space8),
                          Align(
                            alignment: Alignment.centerLeft,
                            child: OutlinedButton.icon(
                              onPressed: () => _handleCopyHwid(context),
                              icon: const Icon(Icons.copy_outlined, size: 16),
                              label: Text(l10n.copyHwidLabel),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ],
              if ((actionLabel != null && actionLabel!.isNotEmpty) ||
                  onDetails != null) ...<Widget>[
                const SizedBox(height: AppTokens.space16),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    if (actionLabel != null && actionLabel!.isNotEmpty)
                      FilledButton(
                        onPressed: onAction,
                        style: FilledButton.styleFrom(
                          backgroundColor: accentColor,
                          foregroundColor: palette.bg,
                        ),
                        child: Text(actionLabel!),
                      ),
                    if (onDetails != null)
                      OutlinedButton(
                        onPressed: onDetails,
                        child: Text(l10n.actionDetails),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _DeviceRow extends StatelessWidget {
  const _DeviceRow({
    required this.label,
    required this.value,
    this.tabular = false,
  });

  final String label;
  final String value;
  final bool tabular;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final TextStyle baseStyle =
        (textTheme.bodySmall ?? const TextStyle()).copyWith(color: palette.text);
    return Padding(
      padding: const EdgeInsets.only(bottom: AppTokens.space4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            '$label: ',
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
          Expanded(
            child: Text(
              value,
              style: tabular ? AppTokens.tabularFigures(baseStyle) : baseStyle,
            ),
          ),
        ],
      ),
    );
  }
}
