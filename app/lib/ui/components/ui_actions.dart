import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../l10n/app_localizations.dart';
import 'confirm_sheet.dart';

/// Opens [url] via [onOpenUrl] when provided, or copies it to the clipboard and
/// shows a localized confirmation snackbar.
Future<void> openUrlOrCopy(
  BuildContext context,
  String url, {
  ValueChanged<String>? onOpenUrl,
}) async {
  final String clean = url.trim();
  if (clean.isEmpty) {
    return;
  }
  if (onOpenUrl != null) {
    onOpenUrl(clean);
    return;
  }
  await Clipboard.setData(ClipboardData(text: clean));
  if (!context.mounted) {
    return;
  }
  final AppLocalizations l10n = AppLocalizations.of(context);
  ScaffoldMessenger.maybeOf(context)?.showSnackBar(
    SnackBar(content: Text(l10n.homeUrlCopiedNotice(clean))),
  );
}

/// Copies a masked HWID string to the clipboard and displays a confirmation
/// snackbar.
Future<void> copyMaskedHwidToClipboard(
  BuildContext context,
  String maskedHwid,
) async {
  final String clean = maskedHwid.trim();
  if (clean.isEmpty) {
    return;
  }
  await Clipboard.setData(ClipboardData(text: clean));
  if (!context.mounted) {
    return;
  }
  final AppLocalizations l10n = AppLocalizations.of(context);
  ScaffoldMessenger.maybeOf(context)?.showSnackBar(
    SnackBar(content: Text(l10n.hwidCopiedNotice)),
  );
}

/// Prompts the user to confirm a destructive HWID reset via [ConfirmSheet].
Future<bool> showResetHwidConfirmSheet(BuildContext context) async {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final bool? confirmed = await ConfirmSheet.show(
    context,
    title: l10n.subscriptionResetHwidTitle,
    message: l10n.subscriptionResetHwidMessage,
    warningText: l10n.subscriptionResetHwidWarning,
    confirmLabel: l10n.subscriptionResetHwidButton,
    cancelLabel: l10n.actionCancel,
    isDestructive: true,
  );
  return confirmed == true;
}
