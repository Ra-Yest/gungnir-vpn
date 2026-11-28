import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';
import '../../l10n/app_localizations.dart';

/// Bottom confirmation sheet for destructive actions (delete subscription,
/// reset HWID with Remnawave slot warning, reset network).
class ConfirmSheet extends StatelessWidget {
  const ConfirmSheet({
    super.key,
    required this.title,
    required this.message,
    this.warningText,
    this.confirmLabel,
    this.cancelLabel,
    this.isDestructive = true,
    this.onConfirm,
    this.onCancel,
  });

  final String title;
  final String message;
  final String? warningText;
  final String? confirmLabel;
  final String? cancelLabel;
  final bool isDestructive;
  final VoidCallback? onConfirm;
  final VoidCallback? onCancel;

  /// Presents [ConfirmSheet] as a modal bottom sheet returning `true` if
  /// confirmed, `false` if cancelled, or `null` if dismissed.
  static Future<bool?> show(
    BuildContext context, {
    required String title,
    required String message,
    String? warningText,
    String? confirmLabel,
    String? cancelLabel,
    bool isDestructive = true,
  }) {
    return showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      builder: (BuildContext sheetContext) {
        return ConfirmSheet(
          title: title,
          message: message,
          warningText: warningText,
          confirmLabel: confirmLabel,
          cancelLabel: cancelLabel,
          isDestructive: isDestructive,
          onConfirm: () => Navigator.of(sheetContext).pop(true),
          onCancel: () => Navigator.of(sheetContext).pop(false),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: const BorderRadius.vertical(
          top: Radius.circular(AppTokens.radiusSheet),
        ),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.all(AppTokens.space24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                title,
                style: textTheme.titleLarge?.copyWith(color: palette.text),
              ),
              const SizedBox(height: AppTokens.space12),
              Text(
                message,
                style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
              ),
              if (warningText != null && warningText!.isNotEmpty) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: palette.surfaceHi,
                    borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                    border: Border.all(
                      color: palette.warn,
                      width: AppTokens.outlineWidth,
                    ),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(AppTokens.space12),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Icon(
                          Icons.warning_amber_rounded,
                          size: 18,
                          color: palette.warn,
                        ),
                        const SizedBox(width: AppTokens.space8),
                        Expanded(
                          child: Text(
                            warningText!,
                            style: textTheme.bodySmall?.copyWith(
                              color: palette.warnText,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
              const SizedBox(height: AppTokens.space24),
              Row(
                children: <Widget>[
                  Expanded(
                    child: OutlinedButton(
                      onPressed: onCancel,
                      child: Text(cancelLabel ?? l10n.actionCancel),
                    ),
                  ),
                  const SizedBox(width: AppTokens.space12),
                  Expanded(
                    child: FilledButton(
                      onPressed: onConfirm,
                      style: FilledButton.styleFrom(
                        backgroundColor:
                            isDestructive ? palette.danger : palette.accentFill,
                        foregroundColor: palette.bg,
                      ),
                      child: Text(confirmLabel ?? l10n.actionConfirm),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
