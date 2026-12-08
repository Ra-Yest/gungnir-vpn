import 'dart:async';
import 'dart:math' as math;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../domain/reason_entry.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import 'subscription_manager.dart';

/// Modal bottom sheet presenting full subscription details (`TDD §6.5.3`):
/// - Profile title, circular traffic usage indicator (`∞` for `total=0`)
/// - `UsageBar` with server-`Date` expiry (`<24h` never mislabeled expired)
///   and Renew CTA (`sub-expire-button-link`)
/// - Full provider announcement
/// - HWID device status, masked HWID copy, and Remnawave-aware HWID reset
/// - Refresh, Cabinet, Support, and `ConfirmSheet`-guarded deletion
class SubscriptionSheet extends ConsumerStatefulWidget {
  const SubscriptionSheet({
    super.key,
    this.onOpenUrl,
    this.onAddSubscription,
  });

  static const Key circularUsageKey =
      ValueKey<String>('subscription-circular-usage');
  static const Key refreshButtonKey = ValueKey<String>('subscription-refresh');
  static const Key cabinetButtonKey = ValueKey<String>('subscription-cabinet');
  static const Key supportButtonKey = ValueKey<String>('subscription-support');
  static const Key deleteButtonKey = ValueKey<String>('subscription-delete');
  static const Key addOrChangeButtonKey =
      ValueKey<String>('subscription-add-or-change');
  static const Key resetHwidButtonKey =
      ValueKey<String>('subscription-reset-hwid');
  static const Key copyHwidButtonKey =
      ValueKey<String>('subscription-copy-hwid');

  final ValueChanged<String>? onOpenUrl;
  final VoidCallback? onAddSubscription;

  /// Shows [SubscriptionSheet] as a modal bottom sheet.
  static Future<void> show(
    BuildContext context, {
    ValueChanged<String>? onOpenUrl,
    VoidCallback? onAddSubscription,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (BuildContext _) {
        return SubscriptionSheet(
          onOpenUrl: onOpenUrl,
          onAddSubscription: onAddSubscription,
        );
      },
    );
  }

  @override
  ConsumerState<SubscriptionSheet> createState() => _SubscriptionSheetState();
}

class _SubscriptionSheetState extends ConsumerState<SubscriptionSheet> {
  Future<void> _openUrl(BuildContext context, String url) {
    return openUrlOrCopy(context, url, onOpenUrl: widget.onOpenUrl);
  }

  void _openOnboarding(BuildContext context) {
    final GoRouter? router = GoRouter.maybeOf(context);
    Navigator.of(context).pop();
    if (widget.onAddSubscription != null) {
      widget.onAddSubscription!();
      return;
    }
    router?.go(AppRoutes.onboarding);
  }

  Future<void> _refresh() async {
    try {
      await ref.read(subscriptionProvider.notifier).refresh(force: true);
    } catch (_) {
      // SubscriptionState captures errorMessage for inline rendering.
    }
  }

  Future<void> _confirmAndDelete(
    BuildContext context,
    pb.SubscriptionInfo sub,
  ) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await ConfirmSheet.show(
      context,
      title: l10n.subscriptionDeleteConfirmTitle,
      message: l10n.subscriptionDeleteConfirmMessage,
      warningText: l10n.subscriptionDeleteConfirmWarning,
      confirmLabel: l10n.subscriptionDeleteButton,
      cancelLabel: l10n.actionCancel,
      isDestructive: true,
    );
    if (confirmed != true || !context.mounted) {
      return;
    }
    try {
      final bool deleted = await ref
          .read(subscriptionProvider.notifier)
          .deleteSubscription(subscriptionId: sub.id);
      if (deleted && context.mounted) {
        Navigator.of(context).pop();
      }
    } catch (_) {
      // SubscriptionState captures errorMessage.
    }
  }

  Future<void> _confirmAndResetHwid(
    BuildContext context,
    pb.SubscriptionInfo sub,
  ) async {
    final bool confirmed = await showResetHwidConfirmSheet(context);
    if (!confirmed || !context.mounted) {
      return;
    }
    try {
      await ref
          .read(subscriptionProvider.notifier)
          .resetHwid(subscriptionId: sub.id, confirmed: true);
    } catch (_) {
      // Keep UI stable if RPC fails.
    }
  }

  Future<void> _copyMaskedHwid(BuildContext context, String maskedHwid) {
    return copyMaskedHwidToClipboard(context, maskedHwid);
  }

  String _formatUpdatedTimestamp(int unixSeconds) {
    if (unixSeconds <= 0) {
      return '';
    }
    final DateTime dt = DateTime.fromMillisecondsSinceEpoch(
      unixSeconds * 1000,
    ).toLocal();
    final String day = dt.day.toString().padLeft(2, '0');
    final String month = dt.month.toString().padLeft(2, '0');
    final String hour = dt.hour.toString().padLeft(2, '0');
    final String minute = dt.minute.toString().padLeft(2, '0');
    return '$day.$month.${dt.year} $hour:$minute';
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final pb.SubscriptionInfo? sub = subState.subscription;
    final pb.ReasonCode subReason = safeReasonCode(subState.lastReasonCode);
    final ReasonEntry? subNoticeEntry =
        subReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
            ? ref.watch(reasonEntryProvider(subReason))
            : null;

    final String renewUrl = sub == null
        ? ''
        : (sub.expireButtonLink.trim().isNotEmpty
            ? sub.expireButtonLink.trim()
            : sub.profileWebPageUrl.trim());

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
        child: SingleChildScrollView(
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
              if (subNoticeEntry != null &&
                  subNoticeEntry.isInlineNotice) ...<Widget>[
                InlineNotice(
                  title: subNoticeEntry.title,
                  hint: subNoticeEntry.hint,
                  actionLabel: subNoticeEntry.action.isNotEmpty
                      ? subNoticeEntry.action
                      : null,
                  onAction: subNoticeEntry.action.isNotEmpty
                      ? () => unawaited(_refresh())
                      : null,
                  onDismiss: () {
                    ref
                        .read(subscriptionProvider.notifier)
                        .dismissInlineNotice();
                  },
                ),
                const SizedBox(height: AppTokens.space12),
              ],
              const SubscriptionManager(),
              const SizedBox(height: AppTokens.space12),
              if (!subState.hasActiveSubscription || sub == null) ...<Widget>[
                EmptyState(
                  icon: Icons.credit_card_off_outlined,
                  title: l10n.homeNoSubscription,
                ),
                const SizedBox(height: AppTokens.space16),
                Center(
                  child: FilledButton.icon(
                    key: SubscriptionSheet.addOrChangeButtonKey,
                    onPressed: () => _openOnboarding(context),
                    icon: const Icon(Icons.add_link, size: 18),
                    label: Text(l10n.actionAddSubscription),
                  ),
                ),
              ] else ...<Widget>[
                _CircularSubscriptionSummary(
                  sub: sub,
                  subState: subState,
                  updatedText: _formatUpdatedTimestamp(
                    sub.lastUpdatedUnix.toInt(),
                  ),
                ),
                const SizedBox(height: AppTokens.space12),
                UsageBar(
                  uploadBytes: sub.uploadBytes.toInt(),
                  downloadBytes: sub.downloadBytes.toInt(),
                  totalBytes: sub.totalBytes.toInt(),
                  isExpired: subState.isExpired,
                  daysRemaining: sub.daysRemaining,
                  hoursRemaining: sub.hoursRemaining,
                  hasExpiry: sub.isExpired ||
                      (sub.expireUnix > Int64.ZERO &&
                          sub.serverNowUnix > Int64.ZERO),
                  isUnlimited: subState.isUnlimited,
                  isQuotaExceeded: sub.isQuotaExceeded,
                  usagePercent: subState.usagePercent,
                  showRenewButton: subState.showRenewButton,
                  onRenew: renewUrl.isNotEmpty
                      ? () => unawaited(_openUrl(context, renewUrl))
                      : null,
                ),
                if (sub.announceText.trim().isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  _FullAnnouncementCard(
                    text: sub.announceText.trim(),
                    onTap: sub.announceUrl.trim().isNotEmpty
                        ? () => unawaited(_openUrl(context, sub.announceUrl))
                        : null,
                  ),
                ],
                if (sub.hasHwid()) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  _HwidStatusCard(
                    sub: sub,
                    onCopyHwid: () => unawaited(
                        _copyMaskedHwid(context, sub.hwid.maskedHwid)),
                    onResetHwid: sub.alwaysHwidEnabled
                        ? null
                        : () => unawaited(_confirmAndResetHwid(context, sub)),
                  ),
                ],
                const SizedBox(height: AppTokens.space16),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    FilledButton.icon(
                      key: SubscriptionSheet.refreshButtonKey,
                      onPressed: subState.isLoading ? null : _refresh,
                      icon: const Icon(Icons.refresh, size: 18),
                      label: Text(l10n.actionRefresh),
                    ),
                    OutlinedButton.icon(
                      key: SubscriptionSheet.addOrChangeButtonKey,
                      onPressed: () => _openOnboarding(context),
                      icon: const Icon(Icons.swap_horiz, size: 18),
                      label: Text(l10n.subscriptionChangeButton),
                    ),
                    if (sub.profileWebPageUrl.trim().isNotEmpty)
                      OutlinedButton.icon(
                        key: SubscriptionSheet.cabinetButtonKey,
                        onPressed: () =>
                            unawaited(_openUrl(context, sub.profileWebPageUrl)),
                        icon: const Icon(Icons.open_in_new, size: 18),
                        label: Text(l10n.homeOpenCabinet),
                      ),
                    if (sub.supportUrl.trim().isNotEmpty)
                      OutlinedButton.icon(
                        key: SubscriptionSheet.supportButtonKey,
                        onPressed: () =>
                            unawaited(_openUrl(context, sub.supportUrl)),
                        icon: const Icon(Icons.support_agent, size: 18),
                        label: Text(l10n.homeOpenSupport),
                      ),
                    OutlinedButton.icon(
                      key: SubscriptionSheet.deleteButtonKey,
                      onPressed: subState.isLoading
                          ? null
                          : () => unawaited(_confirmAndDelete(context, sub)),
                      style: OutlinedButton.styleFrom(
                        foregroundColor: palette.danger,
                        side: BorderSide(
                          color: palette.danger,
                          width: AppTokens.outlineWidth,
                        ),
                      ),
                      icon: const Icon(Icons.delete_outline, size: 18),
                      label: Text(l10n.subscriptionDeleteButton),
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

class _CircularSubscriptionSummary extends StatelessWidget {
  const _CircularSubscriptionSummary({
    required this.sub,
    required this.subState,
    required this.updatedText,
  });

  final pb.SubscriptionInfo sub;
  final SubscriptionState subState;
  final String updatedText;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final int usedBytes = sub.uploadBytes.toInt() + sub.downloadBytes.toInt();
    final bool unlimited = subState.isUnlimited;
    final int percent = subState.usagePercent;
    final bool quotaExceeded = !unlimited && sub.isQuotaExceeded;

    final Color ringColor;
    if (unlimited) {
      ringColor = palette.accent;
    } else if (percent > 95 || quotaExceeded) {
      ringColor = palette.danger;
    } else if (percent >= 80) {
      ringColor = palette.warn;
    } else {
      ringColor = palette.accent;
    }

    final bool hasExpiry = sub.isExpired ||
        (sub.expireUnix > Int64.ZERO && sub.serverNowUnix > Int64.ZERO);
    final String expiryStatusText;
    final Color expiryColor;
    if (!hasExpiry) {
      expiryStatusText = l10n.subscriptionValidUntil;
      expiryColor = palette.textDim;
    } else if (subState.isExpired) {
      expiryStatusText = l10n.subscriptionExpired;
      expiryColor = palette.danger;
    } else if (sub.daysRemaining <= 0) {
      expiryStatusText = sub.hoursRemaining > 0
          ? l10n.subscriptionLessThanDayWithHours(sub.hoursRemaining)
          : l10n.subscriptionLessThanDay;
      expiryColor = palette.warnText;
    } else {
      expiryStatusText = l10n.daysRemaining(sub.daysRemaining);
      expiryColor = sub.daysRemaining <= 3 ? palette.warnText : palette.textDim;
    }

    final String trafficSummary = unlimited
        ? '${formatBytes(usedBytes, l10n)} / ${l10n.subscriptionUnlimitedSymbol}'
        : '${formatBytes(usedBytes, l10n)} / ${formatBytes(sub.totalBytes.toInt(), l10n)}';

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surfaceHi,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Row(
          children: <Widget>[
            SizedBox(
              key: SubscriptionSheet.circularUsageKey,
              width: 72,
              height: 72,
              child: CustomPaint(
                painter: _CircularUsagePainter(
                  progress: unlimited ? 1.0 : (percent / 100.0).clamp(0.0, 1.0),
                  trackColor: palette.outline,
                  fillColor: ringColor,
                ),
                child: Center(
                  child: Text(
                    unlimited ? l10n.subscriptionUnlimitedSymbol : '$percent%',
                    style: AppTokens.tabularFigures(
                      (textTheme.titleMedium ?? const TextStyle()).copyWith(
                        color: palette.text,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ),
              ),
            ),
            const SizedBox(width: AppTokens.space16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  Text(
                    l10n.subscriptionTrafficLabel,
                    style: textTheme.labelMedium?.copyWith(
                      color: palette.textDim,
                    ),
                  ),
                  const SizedBox(height: AppTokens.space4),
                  Text(
                    trafficSummary,
                    style: AppTokens.tabularFigures(
                      (textTheme.titleMedium ?? const TextStyle()).copyWith(
                        color: palette.text,
                      ),
                    ),
                  ),
                  const SizedBox(height: AppTokens.space4),
                  Text(
                    expiryStatusText,
                    style: textTheme.bodySmall?.copyWith(color: expiryColor),
                  ),
                  if (updatedText.isNotEmpty) ...<Widget>[
                    const SizedBox(height: AppTokens.space4),
                    Text(
                      l10n.homeLastUpdatedLabel(updatedText),
                      style: AppTokens.tabularFigures(
                        (textTheme.bodySmall ?? const TextStyle()).copyWith(
                          color: palette.textDim,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _CircularUsagePainter extends CustomPainter {
  const _CircularUsagePainter({
    required this.progress,
    required this.trackColor,
    required this.fillColor,
  });

  final double progress;
  final Color trackColor;
  final Color fillColor;

  @override
  void paint(Canvas canvas, Size size) {
    const double strokeWidth = 6.0;
    final Offset center = Offset(size.width / 2, size.height / 2);
    final double radius = (math.min(size.width, size.height) - strokeWidth) / 2;

    final Paint trackPaint = Paint()
      ..color = trackColor
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth;
    canvas.drawCircle(center, radius, trackPaint);

    if (progress > 0) {
      final Paint arcPaint = Paint()
        ..color = fillColor
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = strokeWidth;
      canvas.drawArc(
        Rect.fromCircle(center: center, radius: radius),
        -math.pi / 2,
        2 * math.pi * progress.clamp(0.0, 1.0),
        false,
        arcPaint,
      );
    }
  }

  @override
  bool shouldRepaint(covariant _CircularUsagePainter oldDelegate) {
    return oldDelegate.progress != progress ||
        oldDelegate.trackColor != trackColor ||
        oldDelegate.fillColor != fillColor;
  }
}

class _FullAnnouncementCard extends StatelessWidget {
  const _FullAnnouncementCard({
    required this.text,
    this.onTap,
  });

  final String text;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Material(
      color: palette.surfaceHi,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(AppTokens.space12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                l10n.announceTitle,
                style: textTheme.labelMedium?.copyWith(color: palette.info),
              ),
              const SizedBox(height: AppTokens.space4),
              Text(
                text,
                style: textTheme.bodyMedium?.copyWith(color: palette.text),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _HwidStatusCard extends StatelessWidget {
  const _HwidStatusCard({
    required this.sub,
    required this.onCopyHwid,
    this.onResetHwid,
  });

  final pb.SubscriptionInfo sub;
  final VoidCallback onCopyHwid;
  final VoidCallback? onResetHwid;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final pb.HwidInfo hwid = sub.hwid;

    final String statusText;
    final Color statusColor;
    if (hwid.hwidMaxDevicesReached) {
      statusText = l10n.subscriptionHwidStatusLimitReached;
      statusColor = palette.danger;
    } else if (hwid.hwidNotSupported) {
      statusText = l10n.subscriptionHwidStatusNotSupported;
      statusColor = palette.warnText;
    } else if (hwid.hwidActive) {
      statusText = l10n.subscriptionHwidStatusActive;
      statusColor = palette.accentText;
    } else {
      statusText = l10n.subscriptionHwidStatusInactive;
      statusColor = palette.textDim;
    }

    return DecoratedBox(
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
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.subscriptionDeviceSectionTitle,
                    style: textTheme.titleMedium?.copyWith(color: palette.text),
                  ),
                ),
                Text(
                  statusText,
                  style: textTheme.labelMedium?.copyWith(color: statusColor),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space8),
            if (hwid.deviceModel.isNotEmpty)
              _HwidDetailRow(
                label: l10n.deviceModelLabel,
                value: hwid.deviceModel,
              ),
            if (hwid.deviceOs.isNotEmpty)
              _HwidDetailRow(
                label: l10n.deviceOsLabel,
                value: hwid.deviceOs,
              ),
            if (hwid.maskedHwid.isNotEmpty)
              _HwidDetailRow(
                label: l10n.deviceHwidLabel,
                value: hwid.maskedHwid,
                tabular: true,
              ),
            if (hwid.hwidLimit > 0) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.subscriptionHwidLimitValue(hwid.hwidLimit),
                style: AppTokens.tabularFigures(
                  (textTheme.bodySmall ?? const TextStyle())
                      .copyWith(color: palette.textDim),
                ),
              ),
            ],
            if (sub.alwaysHwidEnabled) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.subscriptionHwidAlwaysEnabledNote,
                style: textTheme.bodySmall?.copyWith(color: palette.warnText),
              ),
            ],
            const SizedBox(height: AppTokens.space8),
            Wrap(
              spacing: AppTokens.space8,
              runSpacing: AppTokens.space8,
              children: <Widget>[
                if (hwid.maskedHwid.isNotEmpty)
                  OutlinedButton.icon(
                    key: SubscriptionSheet.copyHwidButtonKey,
                    onPressed: onCopyHwid,
                    icon: const Icon(Icons.copy_outlined, size: 16),
                    label: Text(l10n.copyHwidLabel),
                  ),
                OutlinedButton(
                  key: SubscriptionSheet.resetHwidButtonKey,
                  onPressed: onResetHwid,
                  child: Text(l10n.subscriptionResetHwidButton),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _HwidDetailRow extends StatelessWidget {
  const _HwidDetailRow({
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
    final TextStyle valueStyle = (textTheme.bodySmall ?? const TextStyle())
        .copyWith(color: palette.text);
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
              style:
                  tabular ? AppTokens.tabularFigures(valueStyle) : valueStyle,
            ),
          ),
        ],
      ),
    );
  }
}
