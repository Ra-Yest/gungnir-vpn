import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';

/// Shared subscription actions for Home sheet and Settings.
class SubscriptionManager extends ConsumerWidget {
  const SubscriptionManager({super.key});

  static const Key addKey = ValueKey<String>('subscriptions-add');

  Future<void> _add(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextEditingController input = TextEditingController();
    String? error;
    await showDialog<void>(
        context: context,
        builder: (BuildContext dialogContext) => StatefulBuilder(
              builder: (BuildContext context, StateSetter setDialogState) =>
                  AlertDialog(
                title: Text(l10n.subscriptionsAddUrl),
                content:
                    Column(mainAxisSize: MainAxisSize.min, children: <Widget>[
                  TextField(
                      key: const ValueKey<String>('subscription-url-input'),
                      controller: input,
                      decoration:
                          InputDecoration(labelText: l10n.subscriptionsUrlHint),
                      autofocus: true),
                  TextButton.icon(
                      onPressed: () async {
                        final ClipboardData? data =
                            await Clipboard.getData(Clipboard.kTextPlain);
                        input.text = data?.text ?? '';
                      },
                      icon: const Icon(Icons.content_paste),
                      label: Text(l10n.subscriptionsPaste)),
                  if (error != null)
                    Text(error!,
                        style: TextStyle(color: AppPalette.of(context).danger)),
                ]),
                actions: <Widget>[
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext),
                      child: Text(l10n.actionCancel)),
                  FilledButton(
                      key: const ValueKey<String>('subscription-url-submit'),
                      onPressed: () async {
                        try {
                          await ref
                              .read(subscriptionProvider.notifier)
                              .addSubscription(input.text.trim());
                          if (dialogContext.mounted) {
                            Navigator.pop(dialogContext);
                          }
                        } catch (e) {
                          setDialogState(() => error = e.toString());
                        }
                      },
                      child: Text(l10n.subscriptionsAddUrl)),
                ],
              ),
            ));
    WidgetsBinding.instance.addPostFrameCallback((_) => input.dispose());
  }

  Future<void> _delete(
      BuildContext context, WidgetRef ref, pb.SubscriptionInfo sub) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await ConfirmSheet.show(context,
        title: l10n.subscriptionDeleteConfirmTitle,
        message: l10n.subscriptionDeleteOneMessage,
        confirmLabel: l10n.subscriptionDeleteButton,
        cancelLabel: l10n.actionCancel,
        isDestructive: true);
    if (confirmed == true) {
      try {
        await ref
            .read(subscriptionProvider.notifier)
            .deleteSubscription(subscriptionId: sub.id);
      } catch (_) {}
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final SubscriptionState state = ref.watch(subscriptionProvider);
    return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          for (final pb.SubscriptionInfo sub in state.subscriptions)
            Padding(
              padding: const EdgeInsets.only(bottom: AppTokens.space8),
              child: Material(
                  color: sub.id == state.activeSubscriptionId
                      ? palette.surfaceHi
                      : palette.surface,
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  child: ListTile(
                    key: ValueKey<String>('subscription-row-${sub.id}'),
                    shape: RoundedRectangleBorder(
                        borderRadius:
                            BorderRadius.circular(AppTokens.radiusCard),
                        side: BorderSide(
                            color: sub.id == state.activeSubscriptionId
                                ? palette.accent
                                : palette.outline,
                            width: AppTokens.outlineWidth)),
                    title: Text(sub.title.isEmpty ? sub.id : sub.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: palette.text)),
                    subtitle: sub.id == state.activeSubscriptionId
                        ? Text(l10n.subscriptionsActive,
                            style: TextStyle(color: palette.accentText))
                        : null,
                    onTap: sub.id == state.activeSubscriptionId
                        ? null
                        : () async {
                            try {
                              await ref
                                  .read(subscriptionProvider.notifier)
                                  .setActiveSubscription(sub.id);
                            } catch (_) {}
                          },
                    trailing:
                        Row(mainAxisSize: MainAxisSize.min, children: <Widget>[
                      IconButton(
                          key: ValueKey<String>(
                              'subscription-refresh-${sub.id}'),
                          tooltip: l10n.actionRefresh,
                          onPressed: () async {
                            try {
                              await ref
                                  .read(subscriptionProvider.notifier)
                                  .refresh(subscriptionId: sub.id, force: true);
                            } catch (_) {}
                          },
                          icon: Icon(Icons.refresh, color: palette.textDim)),
                      IconButton(
                          key:
                              ValueKey<String>('subscription-delete-${sub.id}'),
                          tooltip: l10n.subscriptionDeleteButton,
                          onPressed: () => _delete(context, ref, sub),
                          icon: Icon(Icons.delete_outline,
                              color: palette.danger)),
                    ]),
                  )),
            ),
          OutlinedButton.icon(
              key: addKey,
              onPressed: () => _add(context, ref),
              icon: const Icon(Icons.add_link),
              label: Text(l10n.subscriptionsAddUrl)),
          if (state.errorMessage != null)
            Padding(
                padding: const EdgeInsets.only(top: AppTokens.space8),
                child: Text(state.errorMessage!,
                    style: TextStyle(color: palette.danger))),
        ]);
  }
}
