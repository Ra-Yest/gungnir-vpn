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
import '../subscription/subscription.dart';
import 'server_list_card.dart';
import 'servers_grouping.dart';

/// Servers selection screen implementing TDD v3.5 §6.5.2:
/// - Search bar & All/Favorites filter
/// - Pinned Auto pool card (`SERVER_CLASS_POOL`)
/// - Recent section
/// - Country grouping when > 8 servers
/// - Collapsed stub entries section (`SERVER_CLASS_STUB`)
/// - Cached geo exit IP (respecting Streamer Mode) & network-fingerprint pings
/// - Pull-to-refresh & batch ping trigger/cancel (active or idle tunnel)
class ServersScreen extends ConsumerStatefulWidget {
  const ServersScreen({
    super.key,
    this.autoLoadOnInit = true,
  });

  static const Key searchFieldKey = ValueKey<String>('servers-search-field');
  static const Key filterAllKey = ValueKey<String>('servers-filter-all');
  static const Key filterFavoritesKey =
      ValueKey<String>('servers-filter-favorites');
  static const Key pingButtonKey = ValueKey<String>('servers-ping-btn');
  static const Key cancelPingButtonKey =
      ValueKey<String>('servers-cancel-ping-btn');
  static const Key refreshButtonKey = ValueKey<String>('servers-refresh-btn');
  static const Key addSubscriptionHeaderButtonKey =
      ValueKey<String>('servers-add-subscription-header-btn');
  static const Key subscriptionButtonKey =
      ValueKey<String>('servers-subscription-btn');
  static const Key stubExpansionKey = ValueKey<String>('servers-stub-section');

  final bool autoLoadOnInit;

  @override
  ConsumerState<ServersScreen> createState() => _ServersScreenState();
}

class _ServersScreenState extends ConsumerState<ServersScreen> {
  late final TextEditingController _searchController;
  final List<String> _recentEntryIds = <String>[];

  @override
  void initState() {
    super.initState();
    _searchController = TextEditingController(
      text: ref.read(serversProvider).searchQuery,
    );
    if (widget.autoLoadOnInit) {
      Future<void>.microtask(_initialLoad);
    }
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _initialLoad() async {
    if (!mounted) {
      return;
    }
    final ServersState current = ref.read(serversProvider);
    if (current.servers.isNotEmpty) {
      return;
    }
    try {
      await ref
          .read(serversProvider.notifier)
          .load(preserveClientFilters: true);
    } catch (_) {
      // ServersState captures errorMessage for non-blocking display.
    }
  }

  Future<void> _refreshAll() async {
    bool refreshedServers = false;
    try {
      final pb.RefreshSubscriptionResponse resp =
          await ref.read(subscriptionProvider.notifier).refresh(force: true);
      refreshedServers = resp.servers.isNotEmpty;
    } catch (_) {
      // SubscriptionState captures errors; fall back to listServers below.
    }
    if (!refreshedServers) {
      try {
        await ref
            .read(serversProvider.notifier)
            .load(preserveClientFilters: true);
      } catch (_) {
        // ServersState captures errorMessage.
      }
    }
  }

  Future<void> _selectServer(
    String entryId, {
    required bool reconnectIfActive,
  }) async {
    _recordRecent(entryId);
    try {
      await ref.read(serversProvider.notifier).selectServer(
            entryId,
            reconnectIfActive: reconnectIfActive,
          );
    } catch (_) {
      // ServersState or RPC surfaces failure without crashing UI.
    }
  }

  void _recordRecent(String entryId) {
    if (entryId.isEmpty) {
      return;
    }
    setState(() {
      _recentEntryIds.remove(entryId);
      _recentEntryIds.insert(0, entryId);
      if (_recentEntryIds.length > kMaxRecentServers) {
        _recentEntryIds.removeRange(kMaxRecentServers, _recentEntryIds.length);
      }
    });
  }

  Future<void> _toggleFavorite(String entryId, bool isFavorite) async {
    try {
      await ref
          .read(serversProvider.notifier)
          .toggleFavorite(entryId, isFavorite);
    } catch (_) {
      // Keep UI stable if RPC fails.
    }
  }

  Future<void> _triggerPing() async {
    try {
      await ref.read(serversProvider.notifier).pingServers(allServers: true);
    } catch (_) {
      // Keep UI stable if RPC fails.
    }
  }

  Future<void> _cancelPing() async {
    try {
      await ref.read(serversProvider.notifier).cancelPing();
    } catch (_) {
      // Keep UI stable if RPC fails.
    }
  }

  void _resetFilters() {
    _searchController.clear();
    final ServersNotifier notifier = ref.read(serversProvider.notifier);
    notifier.setSearchQuery('');
    notifier.setFavoritesOnly(false);
  }

  void _openOnboarding(BuildContext context) {
    GoRouter.maybeOf(context)?.go(AppRoutes.onboarding);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final ServersState serversState = ref.watch(serversProvider);
    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final bool hasActiveSubscription = subState.hasActiveSubscription;
    final pb.ReasonCode subReason = safeReasonCode(subState.lastReasonCode);
    final ReasonEntry? subNoticeEntry =
        subReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
            ? ref.watch(reasonEntryProvider(subReason))
            : null;
    final pb.EngineStatus status = ref.watch(
      connectionProvider.select((ConnectionViewState s) => s.status),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);

    final bool isTunnelActive = status.state !=
            pb.ConnectionState.CONNECTION_STATE_IDLE &&
        status.state != pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED &&
        status.state != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
        status.state != pb.ConnectionState.CONNECTION_STATE_FAULT;

    final String activeId = serversState.activeEntryId.isNotEmpty
        ? serversState.activeEntryId
        : status.activeEntryId;

    final List<pb.ServerSummary> filtered = serversState.filteredServers;
    final ServersViewSections sections = buildServersViewSections(
      filteredServers: filtered,
      activeEntryId: activeId,
      lastGoodEntryId: serversState.lastGoodEntryId,
      recentEntryIds: _recentEntryIds,
    );

    final String netSummary = formatNetworkFingerprintSummary(status.network);
    final int nonStubTotal = serversState.servers
        .where((pb.ServerSummary s) =>
            s.serverClass != pb.ServerClass.SERVER_CLASS_STUB)
        .length;

    return Material(
      color: palette.bg,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppTokens.space16,
              AppTokens.space16,
              AppTokens.space16,
              AppTokens.space8,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                SizedBox(
                  width: double.infinity,
                  child: Wrap(
                    alignment: WrapAlignment.spaceBetween,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: AppTokens.space8,
                    runSpacing: AppTokens.space8,
                    children: <Widget>[
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Text(
                            l10n.navServers,
                            style: textTheme.headlineSmall
                                ?.copyWith(color: palette.text),
                          ),
                          const SizedBox(height: AppTokens.space4),
                          Wrap(
                            spacing: AppTokens.space8,
                            runSpacing: AppTokens.space4,
                            crossAxisAlignment: WrapCrossAlignment.center,
                            children: <Widget>[
                              Text(
                                l10n.serversCount(nonStubTotal),
                                style: textTheme.bodySmall
                                    ?.copyWith(color: palette.textDim),
                              ),
                              if (netSummary.isNotEmpty)
                                Text(
                                  l10n.serversPingCachedHint(netSummary),
                                  style: textTheme.bodySmall
                                      ?.copyWith(color: palette.info),
                                ),
                              if (isTunnelActive && serversState.isPinging)
                                Text(
                                  l10n.serversPingActiveTunnelHint,
                                  style: textTheme.bodySmall
                                      ?.copyWith(color: palette.accentText),
                                ),
                            ],
                          ),
                        ],
                      ),
                      Wrap(
                        spacing: AppTokens.space4,
                        runSpacing: AppTokens.space4,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: <Widget>[
                          if (hasActiveSubscription)
                            OutlinedButton.icon(
                              key: ServersScreen.subscriptionButtonKey,
                              onPressed: () => SubscriptionSheet.show(context),
                              icon: const Icon(
                                Icons.credit_card_outlined,
                                size: 18,
                              ),
                              label: Text(l10n.homeSubscriptionSheetTitle),
                            )
                          else
                            FilledButton.icon(
                              key: ServersScreen.addSubscriptionHeaderButtonKey,
                              onPressed: () => _openOnboarding(context),
                              icon: const Icon(Icons.add_link, size: 18),
                              label: Text(l10n.actionAddSubscription),
                            ),
                          IconButton(
                            key: ServersScreen.refreshButtonKey,
                            onPressed:
                                serversState.isLoading ? null : _refreshAll,
                            tooltip: l10n.actionRefresh,
                            constraints: const BoxConstraints(
                              minWidth: AppTokens.minTouchTarget,
                              minHeight: AppTokens.minTouchTarget,
                            ),
                            icon: Icon(Icons.refresh, color: palette.textDim),
                          ),
                          if (serversState.isPinging)
                            OutlinedButton.icon(
                              key: ServersScreen.cancelPingButtonKey,
                              onPressed: _cancelPing,
                              icon: const Icon(Icons.close, size: 18),
                              label: Text(l10n.actionCancel),
                            )
                          else
                            OutlinedButton.icon(
                              key: ServersScreen.pingButtonKey,
                              onPressed: serversState.servers.isEmpty
                                  ? null
                                  : _triggerPing,
                              icon: const Icon(Icons.network_check, size: 18),
                              label: Text(l10n.serversPingAll),
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
                if (serversState.isPinging) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  Row(
                    children: <Widget>[
                      Expanded(
                        child: ClipRRect(
                          borderRadius:
                              BorderRadius.circular(AppTokens.radiusFull),
                          child: LinearProgressIndicator(
                            value: serversState.pingTotal > 0
                                ? (serversState.pingCompleted /
                                        serversState.pingTotal)
                                    .clamp(0.0, 1.0)
                                : null,
                            minHeight: AppTokens.space4,
                            backgroundColor: palette.surfaceHi,
                            color: palette.accent,
                          ),
                        ),
                      ),
                      const SizedBox(width: AppTokens.space12),
                      Text(
                        l10n.serversPingProgress(
                          serversState.pingCompleted,
                          serversState.pingTotal,
                        ),
                        style: AppTokens.tabularFigures(
                          (textTheme.bodySmall ?? const TextStyle())
                              .copyWith(color: palette.textDim),
                        ),
                      ),
                    ],
                  ),
                ],
                const SizedBox(height: AppTokens.space12),
                TextField(
                  key: ServersScreen.searchFieldKey,
                  controller: _searchController,
                  onChanged: (String value) {
                    ref.read(serversProvider.notifier).setSearchQuery(value);
                  },
                  style: textTheme.bodyMedium?.copyWith(color: palette.text),
                  decoration: InputDecoration(
                    hintText: l10n.serversSearchHint,
                    hintStyle:
                        textTheme.bodyMedium?.copyWith(color: palette.textDim),
                    prefixIcon: Icon(Icons.search, color: palette.textDim),
                    suffixIcon: _searchController.text.isNotEmpty
                        ? IconButton(
                            onPressed: () {
                              _searchController.clear();
                              ref
                                  .read(serversProvider.notifier)
                                  .setSearchQuery('');
                            },
                            tooltip: l10n.actionClose,
                            icon: Icon(Icons.clear, color: palette.textDim),
                          )
                        : null,
                    filled: true,
                    fillColor: palette.surface,
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: AppTokens.space12,
                      vertical: AppTokens.space12,
                    ),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                      borderSide: BorderSide(
                        color: palette.outline,
                        width: AppTokens.outlineWidth,
                      ),
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                      borderSide: BorderSide(
                        color: palette.outline,
                        width: AppTokens.outlineWidth,
                      ),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                      borderSide: BorderSide(
                        color: palette.accent,
                        width: AppTokens.outlineWidth,
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    _FilterToggleChip(
                      key: ServersScreen.filterAllKey,
                      label: l10n.serversFilterAll,
                      selected: !serversState.favoritesOnly,
                      onTap: () => ref
                          .read(serversProvider.notifier)
                          .setFavoritesOnly(false),
                    ),
                    _FilterToggleChip(
                      key: ServersScreen.filterFavoritesKey,
                      label: l10n.serversFilterFavorites,
                      selected: serversState.favoritesOnly,
                      icon: Icons.star_outline,
                      onTap: () => ref
                          .read(serversProvider.notifier)
                          .setFavoritesOnly(true),
                    ),
                  ],
                ),
              ],
            ),
          ),
          if (subNoticeEntry != null && subNoticeEntry.isInlineNotice)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: AppTokens.space16,
                vertical: AppTokens.space4,
              ),
              child: InlineNotice(
                title: subNoticeEntry.title,
                hint: subNoticeEntry.hint,
                actionLabel: subNoticeEntry.action.isNotEmpty
                    ? subNoticeEntry.action
                    : null,
                onAction: subNoticeEntry.action.isNotEmpty ? _refreshAll : null,
                onDismiss: () {
                  ref
                      .read(subscriptionProvider.notifier)
                      .dismissInlineNotice();
                },
              ),
            ),
          if (serversState.errorMessage != null &&
              serversState.errorMessage!.isNotEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: AppTokens.space16,
                vertical: AppTokens.space4,
              ),
              child: InlineNotice(
                title: l10n.homeErrorPrefix(serversState.errorMessage!),
                hint: l10n.serversEmptySubtitle,
                actionLabel: l10n.actionRetry,
                onAction: _refreshAll,
              ),
            ),
          Expanded(
            child: RefreshIndicator(
              onRefresh: _refreshAll,
              color: palette.accent,
              backgroundColor: palette.surface,
              child: _buildListBody(
                context: context,
                l10n: l10n,
                palette: palette,
                textTheme: textTheme,
                serversState: serversState,
                sections: sections,
                activeId: activeId,
                hasActiveSubscription: hasActiveSubscription,
                streamerMode: streamerMode,
                isTunnelActive: isTunnelActive,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildServerCard({
    required String keyPrefix,
    required pb.ServerSummary server,
    required String activeId,
    required bool streamerMode,
    required bool isTunnelActive,
    bool isPinnedPool = false,
  }) {
    return ServerListCard(
      key: ValueKey<String>('$keyPrefix-${server.entryId}'),
      server: server,
      isSelected: server.entryId == activeId,
      isPinnedPool: isPinnedPool,
      streamerMode: streamerMode,
      onTap: () => _selectServer(
        server.entryId,
        reconnectIfActive: isTunnelActive,
      ),
      onToggleFavorite: () => _toggleFavorite(
        server.entryId,
        !server.isFavorite,
      ),
    );
  }

  Widget _buildListBody({
    required BuildContext context,
    required AppLocalizations l10n,
    required AppPalette palette,
    required TextTheme textTheme,
    required ServersState serversState,
    required ServersViewSections sections,
    required String activeId,
    required bool hasActiveSubscription,
    required bool streamerMode,
    required bool isTunnelActive,
  }) {
    if (serversState.isLoading && serversState.servers.isEmpty) {
      return ListView.separated(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.all(AppTokens.space16),
        itemCount: 4,
        separatorBuilder: (_, __) => const SizedBox(height: AppTokens.space8),
        itemBuilder: (_, __) => const SkeletonCard(lines: 2),
      );
    }

    if (serversState.servers.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.all(AppTokens.space16),
        children: <Widget>[
          EmptyState(
            icon: Icons.dns_outlined,
            title: l10n.serversEmptyTitle,
            subtitle: l10n.serversEmptySubtitle,
            actionLabel: !hasActiveSubscription
                ? l10n.actionAddSubscription
                : l10n.actionRefresh,
            onAction: !hasActiveSubscription
                ? () => _openOnboarding(context)
                : _refreshAll,
            secondaryActionLabel: !hasActiveSubscription
                ? l10n.actionRefresh
                : l10n.actionAddSubscription,
            onSecondaryAction: !hasActiveSubscription
                ? _refreshAll
                : () => _openOnboarding(context),
          ),
        ],
      );
    }

    if (!sections.hasAnyVisible) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.all(AppTokens.space16),
        children: <Widget>[
          EmptyState(
            icon: Icons.search_off_outlined,
            title: l10n.serversSearchEmptyTitle,
            subtitle: l10n.serversSearchEmptySubtitle,
            actionLabel: l10n.serversResetFilters,
            onAction: _resetFilters,
          ),
        ],
      );
    }

    return SingleChildScrollView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(
        AppTokens.space16,
        AppTokens.space8,
        AppTokens.space16,
        AppTokens.space24,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
        if (sections.pinnedPools.isNotEmpty) ...<Widget>[
          _SectionHeader(title: l10n.serversPinnedAutoSection),
          const SizedBox(height: AppTokens.space8),
          for (final pb.ServerSummary pool in sections.pinnedPools) ...<Widget>[
            _buildServerCard(
              keyPrefix: 'server-pool',
              server: pool,
              activeId: activeId,
              streamerMode: streamerMode,
              isTunnelActive: isTunnelActive,
              isPinnedPool: true,
            ),
            const SizedBox(height: AppTokens.space8),
          ],
          const SizedBox(height: AppTokens.space8),
        ],
        if (sections.recentServers.isNotEmpty) ...<Widget>[
          _SectionHeader(title: l10n.serversRecentSection),
          const SizedBox(height: AppTokens.space8),
          for (final pb.ServerSummary srv in sections.recentServers) ...<Widget>[
            _buildServerCard(
              keyPrefix: 'server-recent',
              server: srv,
              activeId: activeId,
              streamerMode: streamerMode,
              isTunnelActive: isTunnelActive,
            ),
            const SizedBox(height: AppTokens.space8),
          ],
          const SizedBox(height: AppTokens.space8),
        ],
        if (sections.useCountryGrouping) ...<Widget>[
          for (final CountryServerGroup group in sections.countryGroups) ...<Widget>[
            _CountryGroupHeader(
              flag: group.flag,
              countryCode: group.countryCode.isNotEmpty
                  ? group.countryCode
                  : l10n.serversCountryOther,
              count: group.servers.length,
            ),
            const SizedBox(height: AppTokens.space8),
            for (final pb.ServerSummary srv in group.servers) ...<Widget>[
              _buildServerCard(
                keyPrefix: 'server-item',
                server: srv,
                activeId: activeId,
                streamerMode: streamerMode,
                isTunnelActive: isTunnelActive,
              ),
              const SizedBox(height: AppTokens.space8),
            ],
            const SizedBox(height: AppTokens.space8),
          ],
        ] else if (sections.regularServers.isNotEmpty) ...<Widget>[
          _SectionHeader(title: l10n.serversAllSection),
          const SizedBox(height: AppTokens.space8),
          for (final pb.ServerSummary srv in sections.regularServers) ...<Widget>[
            _buildServerCard(
              keyPrefix: 'server-item',
              server: srv,
              activeId: activeId,
              streamerMode: streamerMode,
              isTunnelActive: isTunnelActive,
            ),
            const SizedBox(height: AppTokens.space8),
          ],
        ],
        if (sections.stubServers.isNotEmpty) ...<Widget>[
          const SizedBox(height: AppTokens.space8),
          Material(
            color: palette.surface,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(AppTokens.radiusCard),
              side: BorderSide(
                color: palette.outline,
                width: AppTokens.outlineWidth,
              ),
            ),
            clipBehavior: Clip.antiAlias,
            child: Theme(
              data: Theme.of(context).copyWith(
                dividerColor: Colors.transparent,
              ),
              child: ExpansionTile(
                key: ServersScreen.stubExpansionKey,
                initiallyExpanded: false,
                iconColor: palette.textDim,
                collapsedIconColor: palette.textDim,
                title: Text(
                  l10n.serversStubSection(sections.stubServers.length),
                  style: textTheme.labelLarge?.copyWith(color: palette.textDim),
                ),
                childrenPadding: const EdgeInsets.fromLTRB(
                  AppTokens.space12,
                  0,
                  AppTokens.space12,
                  AppTokens.space12,
                ),
                children: <Widget>[
                  for (final pb.ServerSummary stub in sections.stubServers) ...<Widget>[
                    ServerListCard(
                      key: ValueKey<String>('server-stub-${stub.entryId}'),
                      server: stub,
                      isSelected: false,
                      streamerMode: streamerMode,
                    ),
                    const SizedBox(height: AppTokens.space8),
                  ],
                ],
              ),
            ),
          ),
        ],
        ],
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.title});

  final String title;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    return Text(
      title,
      style: textTheme.labelLarge?.copyWith(color: palette.textDim),
    );
  }
}

class _CountryGroupHeader extends StatelessWidget {
  const _CountryGroupHeader({
    required this.flag,
    required this.countryCode,
    required this.count,
  });

  final String flag;
  final String countryCode;
  final int count;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final String label = flag.isNotEmpty ? '$flag $countryCode' : countryCode;
    return Row(
      children: <Widget>[
        Text(
          label,
          style: textTheme.labelLarge?.copyWith(color: palette.text),
        ),
        const SizedBox(width: AppTokens.space8),
        Text(
          '($count)',
          style: AppTokens.tabularFigures(
            (textTheme.bodySmall ?? const TextStyle())
                .copyWith(color: palette.textDim),
          ),
        ),
      ],
    );
  }
}

class _FilterToggleChip extends StatelessWidget {
  const _FilterToggleChip({
    super.key,
    required this.label,
    required this.selected,
    required this.onTap,
    this.icon,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: Material(
        color: selected ? palette.surfaceHi : palette.surface,
        shape: StadiumBorder(
          side: BorderSide(
            color: selected ? palette.accent : palette.outline,
            width: AppTokens.outlineWidth,
          ),
        ),
        child: InkWell(
          onTap: onTap,
          customBorder: const StadiumBorder(),
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              minWidth: AppTokens.minTouchTarget,
              minHeight: AppTokens.minTouchTarget,
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: AppTokens.space16,
                vertical: AppTokens.space8,
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  if (icon != null) ...<Widget>[
                    Icon(
                      icon,
                      size: 16,
                      color: selected ? palette.accentText : palette.textDim,
                    ),
                    const SizedBox(width: AppTokens.space8),
                  ],
                  Text(
                    label,
                    style: textTheme.labelLarge?.copyWith(
                      color: selected ? palette.accentText : palette.textDim,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
