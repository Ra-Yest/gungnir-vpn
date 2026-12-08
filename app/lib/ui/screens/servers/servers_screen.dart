import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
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
  static const Key addManualButtonKey = ValueKey<String>('servers-add-manual');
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

  Future<void> _addManualServer(BuildContext context) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextEditingController uri = TextEditingController();
    final TextEditingController name = TextEditingController();
    String? error;
    await showDialog<void>(
        context: context,
        builder: (BuildContext dialogContext) => StatefulBuilder(
            builder: (BuildContext context, StateSetter setDialogState) =>
                AlertDialog(
                  title: Text(l10n.manualServerAdd),
                  content:
                      Column(mainAxisSize: MainAxisSize.min, children: <Widget>[
                    TextField(
                        key: const ValueKey<String>('manual-uri-input'),
                        controller: uri,
                        decoration: InputDecoration(
                            labelText: l10n.manualServerUrlHint)),
                    TextButton.icon(
                        onPressed: () async {
                          final ClipboardData? data =
                              await Clipboard.getData(Clipboard.kTextPlain);
                          uri.text = data?.text ?? '';
                        },
                        icon: const Icon(Icons.content_paste),
                        label: Text(l10n.subscriptionsPaste)),
                    TextField(
                        key: const ValueKey<String>('manual-name-input'),
                        controller: name,
                        decoration: InputDecoration(
                            labelText: l10n.manualServerNameHint)),
                    if (error != null)
                      Text(error!,
                          style:
                              TextStyle(color: AppPalette.of(context).danger)),
                  ]),
                  actions: <Widget>[
                    TextButton(
                        onPressed: () => Navigator.pop(dialogContext),
                        child: Text(l10n.actionCancel)),
                    FilledButton(
                        key: const ValueKey<String>('manual-uri-submit'),
                        onPressed: () async {
                          try {
                            await ref
                                .read(serversProvider.notifier)
                                .addManualServer(uri.text.trim(),
                                    name: name.text.trim());
                            if (dialogContext.mounted) {
                              Navigator.pop(dialogContext);
                            }
                          } catch (e) {
                            setDialogState(() => error = e.toString());
                          }
                        },
                        child: Text(l10n.manualServerAdd)),
                  ],
                )));
    WidgetsBinding.instance.addPostFrameCallback((_) { uri.dispose(); name.dispose(); });
  }

  Future<void> _deleteManualServer(
      BuildContext context, pb.ServerSummary server) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await ConfirmSheet.show(context,
        title: l10n.manualServerDelete,
        message: l10n.manualServerDeleteMessage,
        confirmLabel: l10n.manualServerDelete,
        cancelLabel: l10n.actionCancel,
        isDestructive: true);
    if (confirmed == true) {
      try {
        await ref
            .read(serversProvider.notifier)
            .deleteManualServer(server.entryId);
      } catch (_) {}
    }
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

    final bool isTunnelActive =
        status.state != pb.ConnectionState.CONNECTION_STATE_IDLE &&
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
              AppTokens.space12,
              AppTokens.space8,
              AppTokens.space12,
              AppTokens.space8,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Row(
                  children: <Widget>[
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          Row(
                            crossAxisAlignment: CrossAxisAlignment.baseline,
                            textBaseline: TextBaseline.alphabetic,
                            children: <Widget>[
                              Flexible(
                                child: Text(
                                  l10n.navServers,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: textTheme.titleLarge
                                      ?.copyWith(color: palette.text),
                                ),
                              ),
                              const SizedBox(width: AppTokens.space8),
                              Text(
                                l10n.serversCount(nonStubTotal),
                                style: textTheme.bodySmall
                                    ?.copyWith(color: palette.textDim),
                              ),
                            ],
                          ),
                          if (isTunnelActive && serversState.isPinging)
                            Text(
                              l10n.serversPingActiveTunnelHint,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: textTheme.bodySmall
                                  ?.copyWith(color: palette.accentText),
                            ),
                        ],
                      ),
                    ),
                    if (hasActiveSubscription)
                      IconButton(
                        key: ServersScreen.subscriptionButtonKey,
                        onPressed: () => SubscriptionSheet.show(context),
                        tooltip: l10n.homeSubscriptionSheetTitle,
                        constraints: const BoxConstraints(
                          minWidth: 40,
                          minHeight: 40,
                        ),
                        padding: EdgeInsets.zero,
                        icon: Icon(
                          Icons.credit_card_outlined,
                          size: 20,
                          color: palette.textDim,
                        ),
                      )
                    else
                      IconButton(
                        key: ServersScreen.addSubscriptionHeaderButtonKey,
                        onPressed: () => _openOnboarding(context),
                        tooltip: l10n.actionAddSubscription,
                        constraints: const BoxConstraints(
                          minWidth: 40,
                          minHeight: 40,
                        ),
                        padding: EdgeInsets.zero,
                        icon: Icon(
                          Icons.add_link,
                          size: 20,
                          color: palette.accent,
                        ),
                      ),
                    IconButton(
                      key: ServersScreen.addManualButtonKey,
                      onPressed: () => _addManualServer(context),
                      tooltip: l10n.manualServerAdd,
                      icon:
                          Icon(Icons.add_circle_outline, color: palette.accent),
                    ),
                    IconButton(
                      key: ServersScreen.refreshButtonKey,
                      onPressed: serversState.isLoading ? null : _refreshAll,
                      tooltip: l10n.actionRefresh,
                      constraints: const BoxConstraints(
                        minWidth: 40,
                        minHeight: 40,
                      ),
                      padding: EdgeInsets.zero,
                      icon: Icon(
                        Icons.refresh,
                        size: 20,
                        color: palette.textDim,
                      ),
                    ),
                    if (serversState.isPinging)
                      IconButton(
                        key: ServersScreen.cancelPingButtonKey,
                        onPressed: _cancelPing,
                        tooltip: l10n.actionCancel,
                        constraints: const BoxConstraints(
                          minWidth: 40,
                          minHeight: 40,
                        ),
                        padding: EdgeInsets.zero,
                        icon: Icon(
                          Icons.close,
                          size: 20,
                          color: palette.danger,
                        ),
                      )
                    else
                      IconButton(
                        key: ServersScreen.pingButtonKey,
                        onPressed:
                            serversState.servers.isEmpty ? null : _triggerPing,
                        tooltip: netSummary.isNotEmpty
                            ? '${l10n.serversPingAll} (${l10n.serversPingCachedHint(netSummary)})'
                            : l10n.serversPingAll,
                        constraints: const BoxConstraints(
                          minWidth: 40,
                          minHeight: 40,
                        ),
                        padding: EdgeInsets.zero,
                        icon: Icon(
                          Icons.network_check,
                          size: 20,
                          color: palette.textDim,
                        ),
                      ),
                  ],
                ),
                if (serversState.isPinging) ...<Widget>[
                  const SizedBox(height: AppTokens.space4),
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
                const SizedBox(height: AppTokens.space8),
                SizedBox(
                  height: 38,
                  child: Row(
                    children: <Widget>[
                      Expanded(
                        child: TextField(
                          key: ServersScreen.searchFieldKey,
                          controller: _searchController,
                          onChanged: (String value) {
                            ref
                                .read(serversProvider.notifier)
                                .setSearchQuery(value);
                          },
                          style: textTheme.bodyMedium
                              ?.copyWith(color: palette.text),
                          decoration: InputDecoration(
                            isDense: true,
                            hintText: l10n.serversSearchHint,
                            hintStyle: textTheme.bodySmall
                                ?.copyWith(color: palette.textDim),
                            prefixIcon: Icon(
                              Icons.search,
                              size: 18,
                              color: palette.textDim,
                            ),
                            prefixIconConstraints: const BoxConstraints(
                              minWidth: 34,
                              minHeight: 34,
                            ),
                            suffixIcon: _searchController.text.isNotEmpty
                                ? IconButton(
                                    onPressed: () {
                                      _searchController.clear();
                                      ref
                                          .read(serversProvider.notifier)
                                          .setSearchQuery('');
                                    },
                                    tooltip: l10n.actionClose,
                                    padding: EdgeInsets.zero,
                                    constraints: const BoxConstraints(
                                      minWidth: 32,
                                      minHeight: 32,
                                    ),
                                    icon: Icon(
                                      Icons.clear,
                                      size: 16,
                                      color: palette.textDim,
                                    ),
                                  )
                                : null,
                            filled: true,
                            fillColor: palette.surface,
                            contentPadding: const EdgeInsets.symmetric(
                              horizontal: AppTokens.space8,
                              vertical: AppTokens.space8,
                            ),
                            border: OutlineInputBorder(
                              borderRadius:
                                  BorderRadius.circular(AppTokens.space12),
                              borderSide: BorderSide(
                                color: palette.outline,
                                width: AppTokens.outlineWidth,
                              ),
                            ),
                            enabledBorder: OutlineInputBorder(
                              borderRadius:
                                  BorderRadius.circular(AppTokens.space12),
                              borderSide: BorderSide(
                                color: palette.outline,
                                width: AppTokens.outlineWidth,
                              ),
                            ),
                            focusedBorder: OutlineInputBorder(
                              borderRadius:
                                  BorderRadius.circular(AppTokens.space12),
                              borderSide: BorderSide(
                                color: palette.accent,
                                width: AppTokens.outlineWidth,
                              ),
                            ),
                          ),
                        ),
                      ),
                      const SizedBox(width: AppTokens.space8),
                      _CompactFilterToggle(
                        favoritesOnly: serversState.favoritesOnly,
                        allLabel: l10n.serversFilterAll,
                        favoritesLabel: l10n.serversFilterFavorites,
                        onSelectAll: () => ref
                            .read(serversProvider.notifier)
                            .setFavoritesOnly(false),
                        onSelectFavorites: () => ref
                            .read(serversProvider.notifier)
                            .setFavoritesOnly(true),
                      ),
                    ],
                  ),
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
                  ref.read(subscriptionProvider.notifier).dismissInlineNotice();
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
      onDeleteManual:
          server.isManual ? () => _deleteManualServer(context, server) : null,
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
        AppTokens.space12,
        AppTokens.space4,
        AppTokens.space12,
        AppTokens.space16,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (sections.pinnedPools.isNotEmpty) ...<Widget>[
            _SectionHeader(title: l10n.serversPinnedAutoSection),
            const SizedBox(height: AppTokens.space4),
            for (final pb.ServerSummary pool
                in sections.pinnedPools) ...<Widget>[
              _buildServerCard(
                keyPrefix: 'server-pool',
                server: pool,
                activeId: activeId,
                streamerMode: streamerMode,
                isTunnelActive: isTunnelActive,
                isPinnedPool: true,
              ),
              const SizedBox(height: 6),
            ],
            const SizedBox(height: AppTokens.space4),
          ],
          if (sections.recentServers.isNotEmpty) ...<Widget>[
            _SectionHeader(title: l10n.serversRecentSection),
            const SizedBox(height: AppTokens.space4),
            for (final pb.ServerSummary srv
                in sections.recentServers) ...<Widget>[
              _buildServerCard(
                keyPrefix: 'server-recent',
                server: srv,
                activeId: activeId,
                streamerMode: streamerMode,
                isTunnelActive: isTunnelActive,
              ),
              const SizedBox(height: 6),
            ],
            const SizedBox(height: AppTokens.space4),
          ],
          if (sections.useCountryGrouping) ...<Widget>[
            for (final CountryServerGroup group
                in sections.countryGroups) ...<Widget>[
              _CountryGroupHeader(
                countryCode: group.countryCode.isNotEmpty
                    ? group.countryCode
                    : l10n.serversCountryOther,
                hasCountryCode: group.countryCode.isNotEmpty,
                count: group.servers.length,
              ),
              const SizedBox(height: AppTokens.space4),
              for (final pb.ServerSummary srv in group.servers) ...<Widget>[
                _buildServerCard(
                  keyPrefix: 'server-item',
                  server: srv,
                  activeId: activeId,
                  streamerMode: streamerMode,
                  isTunnelActive: isTunnelActive,
                ),
                const SizedBox(height: 6),
              ],
              const SizedBox(height: AppTokens.space4),
            ],
          ] else if (sections.regularServers.isNotEmpty) ...<Widget>[
            _SectionHeader(title: l10n.serversAllSection),
            const SizedBox(height: AppTokens.space4),
            for (final pb.ServerSummary srv
                in sections.regularServers) ...<Widget>[
              _buildServerCard(
                keyPrefix: 'server-item',
                server: srv,
                activeId: activeId,
                streamerMode: streamerMode,
                isTunnelActive: isTunnelActive,
              ),
              const SizedBox(height: 6),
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
                    style:
                        textTheme.labelLarge?.copyWith(color: palette.textDim),
                  ),
                  childrenPadding: const EdgeInsets.fromLTRB(
                    AppTokens.space12,
                    0,
                    AppTokens.space12,
                    AppTokens.space12,
                  ),
                  children: <Widget>[
                    for (final pb.ServerSummary stub
                        in sections.stubServers) ...<Widget>[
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
    required this.countryCode,
    required this.hasCountryCode,
    required this.count,
  });

  final String countryCode;
  final bool hasCountryCode;
  final int count;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    return Row(
      children: <Widget>[
        if (hasCountryCode) ...<Widget>[
          CountryFlag(
            countryCode: countryCode,
            size: 18,
            showFallbackIcon: false,
          ),
          const SizedBox(width: AppTokens.space8),
        ],
        Text(
          countryCode,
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

class _CompactFilterToggle extends StatelessWidget {
  const _CompactFilterToggle({
    required this.favoritesOnly,
    required this.allLabel,
    required this.favoritesLabel,
    required this.onSelectAll,
    required this.onSelectFavorites,
  });

  final bool favoritesOnly;
  final String allLabel;
  final String favoritesLabel;
  final VoidCallback onSelectAll;
  final VoidCallback onSelectFavorites;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.space12),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Semantics(
            button: true,
            selected: !favoritesOnly,
            label: allLabel,
            child: InkWell(
              key: ServersScreen.filterAllKey,
              onTap: onSelectAll,
              borderRadius: const BorderRadius.horizontal(
                left: Radius.circular(AppTokens.space12),
              ),
              child: Container(
                height: 36,
                padding:
                    const EdgeInsets.symmetric(horizontal: AppTokens.space12),
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color:
                      !favoritesOnly ? palette.surfaceHi : Colors.transparent,
                  borderRadius: const BorderRadius.horizontal(
                    left: Radius.circular(AppTokens.space12),
                  ),
                ),
                child: Text(
                  allLabel,
                  style: textTheme.labelMedium?.copyWith(
                    color:
                        !favoritesOnly ? palette.accentText : palette.textDim,
                  ),
                ),
              ),
            ),
          ),
          Container(
            width: AppTokens.outlineWidth,
            height: 22,
            color: palette.outline,
          ),
          Tooltip(
            message: favoritesLabel,
            child: Semantics(
              button: true,
              selected: favoritesOnly,
              label: favoritesLabel,
              child: InkWell(
                key: ServersScreen.filterFavoritesKey,
                onTap: onSelectFavorites,
                borderRadius: const BorderRadius.horizontal(
                  right: Radius.circular(AppTokens.space12),
                ),
                child: Container(
                  height: 36,
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppTokens.space12,
                  ),
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color:
                        favoritesOnly ? palette.surfaceHi : Colors.transparent,
                    borderRadius: const BorderRadius.horizontal(
                      right: Radius.circular(AppTokens.space12),
                    ),
                  ),
                  child: Icon(
                    favoritesOnly ? Icons.star : Icons.star_border,
                    size: 18,
                    color: favoritesOnly ? palette.warn : palette.textDim,
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
