import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';

/// Modal bottom sheet opened from the Home profile chip (`<= 25 chars`)
/// summarizing subscription quota, expiry, and provider links per TDD §6.5.3.
class HomeSubscriptionSheet extends ConsumerWidget {
  const HomeSubscriptionSheet({
    super.key,
    this.onOpenUrl,
  });

  final ValueChanged<String>? onOpenUrl;

  static Future<void> show(
    BuildContext context, {
    ValueChanged<String>? onOpenUrl,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (BuildContext _) {
        return HomeSubscriptionSheet(onOpenUrl: onOpenUrl);
      },
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final pb.SubscriptionInfo? sub = subState.subscription;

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
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      sub != null && sub.title.isNotEmpty
                          ? sub.title
                          : l10n.homeSubscriptionSheetTitle,
                      style:
                          textTheme.titleLarge?.copyWith(color: palette.text),
                    ),
                  ),
                  IconButton(
                    onPressed: () => Navigator.of(context).pop(),
                    tooltip: l10n.actionClose,
                    constraints: const BoxConstraints(
                      minWidth: AppTokens.minTouchTarget,
                      minHeight: AppTokens.minTouchTarget,
                    ),
                    icon: Icon(Icons.close, color: palette.textDim),
                  ),
                ],
              ),
              const SizedBox(height: AppTokens.space12),
              if (sub == null)
                EmptyState(
                  icon: Icons.credit_card_off_outlined,
                  title: l10n.homeNoSubscription,
                )
              else ...<Widget>[
                UsageBar(
                  uploadBytes: sub.uploadBytes.toInt(),
                  downloadBytes: sub.downloadBytes.toInt(),
                  totalBytes: sub.totalBytes.toInt(),
                  isExpired: subState.isExpired,
                  daysRemaining: sub.daysRemaining,
                  hoursRemaining: sub.hoursRemaining,
                  hasExpiry: sub.expireUnix > Int64.ZERO || sub.isExpired,
                  isUnlimited: subState.isUnlimited,
                  isQuotaExceeded: sub.isQuotaExceeded,
                  usagePercent: subState.usagePercent,
                  showRenewButton: subState.showRenewButton,
                  onRenew: sub.expireButtonLink.isNotEmpty && onOpenUrl != null
                      ? () => onOpenUrl!(sub.expireButtonLink)
                      : null,
                ),
                if (sub.announceText.isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  Text(
                    sub.announceText,
                    style: textTheme.bodyMedium?.copyWith(
                      color: palette.textDim,
                    ),
                  ),
                ],
                const SizedBox(height: AppTokens.space16),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    FilledButton.icon(
                      onPressed: subState.isLoading
                          ? null
                          : () async {
                              try {
                                await ref
                                    .read(subscriptionProvider.notifier)
                                    .refresh(force: true);
                              } catch (_) {
                                // SubscriptionState captures errorMessage.
                              }
                            },
                      icon: const Icon(Icons.refresh, size: 18),
                      label: Text(l10n.actionRefresh),
                    ),
                    if (sub.profileWebPageUrl.isNotEmpty && onOpenUrl != null)
                      OutlinedButton(
                        onPressed: () => onOpenUrl!(sub.profileWebPageUrl),
                        child: Text(l10n.homeOpenCabinet),
                      ),
                    if (sub.supportUrl.isNotEmpty && onOpenUrl != null)
                      OutlinedButton(
                        onPressed: () => onOpenUrl!(sub.supportUrl),
                        child: Text(l10n.homeOpenSupport),
                      ),
                  ],
                ),
                if (subState.errorMessage != null &&
                    subState.errorMessage!.isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  Text(
                    l10n.homeErrorPrefix(subState.errorMessage!),
                    style: textTheme.bodySmall?.copyWith(
                      color: palette.warnText,
                    ),
                  ),
                ],
              ],
            ],
          ),
        ),
      ),
    );
  }
}
