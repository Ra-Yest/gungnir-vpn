import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';

/// Right-column Servers panel shown alongside Home when viewport width >= 900 px
/// per TDD v3.5 §6.2 & §6.5.1.
class HomeServersPanel extends ConsumerWidget {
  const HomeServersPanel({
    super.key,
    this.onOpenAllServers,
  });

  final VoidCallback? onOpenAllServers;

  void _openServers(BuildContext context) {
    if (onOpenAllServers != null) {
      onOpenAllServers!();
      return;
    }
    GoRouter.maybeOf(context)?.go(AppRoutes.servers);
  }

  Future<void> _selectServerSafely(
    WidgetRef ref,
    String entryId, {
    required bool reconnectIfActive,
  }) async {
    try {
      await ref.read(serversProvider.notifier).selectServer(
            entryId,
            reconnectIfActive: reconnectIfActive,
          );
    } catch (_) {
      // RPC error prevented selection; keep UI stable without unhandled rejection.
    }
  }

  Future<void> _toggleFavoriteSafely(
    WidgetRef ref,
    String entryId,
    bool isFavorite,
  ) async {
    try {
      await ref
          .read(serversProvider.notifier)
          .toggleFavorite(entryId, isFavorite);
    } catch (_) {
      // RPC error prevented favorite toggle; keep UI stable without unhandled rejection.
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final List<pb.ServerSummary> servers = ref.watch(
      serversProvider.select((ServersState s) => s.servers),
    );
    final String activeEntryId = ref.watch(
      serversProvider.select((ServersState s) => s.activeEntryId),
    );
    final pb.ConnectionState connState = ref.watch(
      connectionProvider.select((ConnectionViewState s) => s.status.state),
    );
    final bool hasActiveSubscription = ref.watch(
      subscriptionProvider.select((SubscriptionState s) => s.hasActiveSubscription),
    );

    final bool isActiveConnection =
        connState != pb.ConnectionState.CONNECTION_STATE_IDLE &&
            connState != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
            connState != pb.ConnectionState.CONNECTION_STATE_FAULT;

    return ColoredBox(
      color: palette.bg,
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        l10n.navServers,
                        style:
                            textTheme.titleLarge?.copyWith(color: palette.text),
                      ),
                      const SizedBox(height: AppTokens.space4),
                      Text(
                        l10n.serversCount(servers.length),
                        style: textTheme.bodySmall?.copyWith(
                          color: palette.textDim,
                        ),
                      ),
                    ],
                  ),
                ),
                TextButton(
                  onPressed: () => _openServers(context),
                  child: Text(l10n.homeServersOpenAll),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space12),
            Expanded(
              child: servers.isEmpty
                  ? Center(
                      child: EmptyState(
                        icon: Icons.dns_outlined,
                        title: l10n.serversCount(0),
                        subtitle: l10n.homeServersPanelEmpty,
                        actionLabel: !hasActiveSubscription
                            ? l10n.actionAddSubscription
                            : null,
                        onAction: !hasActiveSubscription
                            ? () => GoRouter.maybeOf(context)
                                ?.go(AppRoutes.onboarding)
                            : null,
                      ),
                    )
                  : ListView.separated(
                      itemCount: servers.length,
                      separatorBuilder: (_, __) =>
                          const SizedBox(height: AppTokens.space8),
                      itemBuilder: (BuildContext context, int index) {
                        final pb.ServerSummary srv = servers[index];
                        final bool isSelected = srv.entryId == activeEntryId;
                        final String? resolvedCode = resolveCountryCode(
                          countryCode: srv.geoCountryCode.isNotEmpty
                              ? srv.geoCountryCode
                              : srv.countryCode,
                          remarks: srv.remarks,
                        );
                        final bool isPool = srv.serverClass ==
                            pb.ServerClass.SERVER_CLASS_POOL;
                        final String cleanRemarks = stripFlagEmojis(srv.remarks);
                        final String title = isPool
                            ? formatPoolTitle(
                                srv.remarks,
                                autoLabel: l10n.nodeAutoLabel,
                              )
                            : (cleanRemarks.isNotEmpty
                                ? cleanRemarks
                                : srv.entryId);

                        return Material(
                          color: isSelected
                              ? palette.surfaceHi
                              : palette.surface,
                          shape: RoundedRectangleBorder(
                            borderRadius:
                                BorderRadius.circular(AppTokens.radiusCard),
                            side: BorderSide(
                              color: isSelected
                                  ? palette.accent
                                  : palette.outline,
                              width: AppTokens.outlineWidth,
                            ),
                          ),
                          clipBehavior: Clip.antiAlias,
                          child: InkWell(
                            onTap: () {
                              _selectServerSafely(
                                ref,
                                srv.entryId,
                                reconnectIfActive: isActiveConnection,
                              );
                            },
                            hoverColor: palette.surfaceHi,
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(
                                minHeight: AppTokens.minTouchTarget,
                              ),
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: AppTokens.space12,
                                  vertical: AppTokens.space8,
                                ),
                                child: Row(
                                  children: <Widget>[
                                    if (isPool && resolvedCode == null)
                                      Icon(
                                        Icons.auto_awesome,
                                        size: 18,
                                        color: palette.accent,
                                      )
                                    else
                                      CountryFlag(
                                        countryCode: resolvedCode,
                                        size: 18,
                                      ),
                                    const SizedBox(width: AppTokens.space8),
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment:
                                            CrossAxisAlignment.start,
                                        mainAxisSize: MainAxisSize.min,
                                        children: <Widget>[
                                          Text(
                                            title,
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style:
                                                textTheme.bodyMedium?.copyWith(
                                              color: palette.text,
                                              fontWeight: isSelected
                                                  ? FontWeight.w600
                                                  : FontWeight.w400,
                                            ),
                                          ),
                                          if (srv
                                              .description.isNotEmpty) ...<Widget>[
                                            const SizedBox(
                                              height: AppTokens.space4,
                                            ),
                                            Text(
                                              srv.description,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style:
                                                  textTheme.bodySmall?.copyWith(
                                                color: palette.textDim,
                                              ),
                                            ),
                                          ],
                                        ],
                                      ),
                                    ),
                                    const SizedBox(width: AppTokens.space8),
                                    LatencyChip(
                                      latencyMs: srv.latencyMs > 0
                                          ? srv.latencyMs
                                          : null,
                                      compact: true,
                                    ),
                                    IconButton(
                                      onPressed: () {
                                        _toggleFavoriteSafely(
                                          ref,
                                          srv.entryId,
                                          !srv.isFavorite,
                                        );
                                      },
                                      constraints: const BoxConstraints(
                                        minWidth: AppTokens.minTouchTarget,
                                        minHeight: AppTokens.minTouchTarget,
                                      ),
                                      icon: Icon(
                                        srv.isFavorite
                                            ? Icons.star
                                            : Icons.star_border,
                                        size: 18,
                                        color: srv.isFavorite
                                            ? palette.warn
                                            : palette.textDim,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          ),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}
