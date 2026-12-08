import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../domain/reason_entry.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import '../home/home_mode_switcher.dart';
import '../home/home_status_matrix.dart';

/// Section kind displayed in the tray flyout server selector.
enum FlyoutServerSectionKind {
  favorites,
  quickFallback,
}

/// Selected servers and section kind for the compact `320x420` tray flyout.
@immutable
class FlyoutServerSelection {
  const FlyoutServerSelection({
    required this.kind,
    required this.servers,
  });

  final FlyoutServerSectionKind kind;
  final List<pb.ServerSummary> servers;
}

/// Selects favorite servers (excluding `STUB`) for the tray flyout, or falls
/// back to the `Auto` pool (if present) plus up to [fallbackLimit] recent or
/// first available servers when the user has no favorites.
FlyoutServerSelection selectFlyoutServers(
  List<pb.ServerSummary> servers, {
  String activeEntryId = '',
  String lastGoodEntryId = '',
  int fallbackLimit = 3,
}) {
  final List<pb.ServerSummary> nonStub = servers
      .where(
        (pb.ServerSummary srv) =>
            srv.serverClass != pb.ServerClass.SERVER_CLASS_STUB &&
            srv.entryId.trim().isNotEmpty,
      )
      .toList(growable: false);

  final List<pb.ServerSummary> favorites = nonStub
      .where((pb.ServerSummary srv) => srv.isFavorite)
      .toList(growable: false);
  if (favorites.isNotEmpty) {
    return FlyoutServerSelection(
      kind: FlyoutServerSectionKind.favorites,
      servers: favorites,
    );
  }

  pb.ServerSummary? pool;
  for (final pb.ServerSummary srv in nonStub) {
    if (srv.serverClass == pb.ServerClass.SERVER_CLASS_POOL) {
      pool = srv;
      break;
    }
  }

  final List<pb.ServerSummary> fallbackOthers = <pb.ServerSummary>[];
  final Set<String> seenIds = <String>{
    if (pool != null) pool.entryId,
  };
  final Map<String, pb.ServerSummary> byId = <String, pb.ServerSummary>{
    for (final pb.ServerSummary srv in nonStub) srv.entryId: srv,
  };

  void addFallbackById(String entryId) {
    if (fallbackOthers.length >= fallbackLimit ||
        entryId.isEmpty ||
        seenIds.contains(entryId)) {
      return;
    }
    final pb.ServerSummary? match = byId[entryId];
    if (match != null) {
      seenIds.add(entryId);
      fallbackOthers.add(match);
    }
  }

  addFallbackById(activeEntryId);
  addFallbackById(lastGoodEntryId);
  for (final pb.ServerSummary srv in nonStub) {
    if (srv.isLastUsed) {
      addFallbackById(srv.entryId);
    }
  }
  for (final pb.ServerSummary srv in nonStub) {
    addFallbackById(srv.entryId);
  }

  return FlyoutServerSelection(
    kind: FlyoutServerSectionKind.quickFallback,
    servers: <pb.ServerSummary>[
      if (pool != null) pool,
      ...fallbackOthers,
    ],
  );
}

/// Compact `320x420` Windows system tray flyout rendered in single-window
/// `WindowMode.flyout` without scrolling the primary layout or overflowing.
class TrayFlyoutView extends ConsumerWidget {
  const TrayFlyoutView({
    super.key,
    this.onOpenMainWindow,
  });

  static const Key rootKey = ValueKey<String>('tray-flyout-root');
  static const Key expandButtonKey = ValueKey<String>('flyout-expand-btn');
  static const Key orbKey = ValueKey<String>('flyout-connect-orb');
  static const Key statusBadgeKey = ValueKey<String>('flyout-status-badge');
  static const Key speedRowKey = ValueKey<String>('flyout-speed-row');
  static const Key modeSwitcherKey = ValueKey<String>('flyout-mode-switcher');
  static const Key serverCardKey = ValueKey<String>('flyout-server-card');
  static const Key serverSectionTitleKey =
      ValueKey<String>('flyout-server-section-title');
  static const Key serverListKey = ValueKey<String>('flyout-server-list');
  static const Key alertBoxKey = ValueKey<String>('flyout-alert-box');
  static const Key alertOpenWindowKey =
      ValueKey<String>('flyout-alert-open-window-btn');
  static const Key streamerToggleKey =
      ValueKey<String>('flyout-streamer-toggle');

  final VoidCallback? onOpenMainWindow;

  void _openMain(WidgetRef ref) {
    if (onOpenMainWindow != null) {
      onOpenMainWindow!();
      return;
    }
    unawaited(ref.read(openMainWindowProvider)());
  }

  pb.ServerSummary? _findServerById(
    List<pb.ServerSummary> servers,
    String entryId,
  ) {
    if (entryId.isEmpty) {
      return null;
    }
    for (final pb.ServerSummary srv in servers) {
      if (srv.entryId == entryId) {
        return srv;
      }
    }
    return null;
  }

  pb.ServerSummary? _findLastUsedServer(
    List<pb.ServerSummary> servers,
    String lastGoodEntryId,
  ) {
    final pb.ServerSummary? byId = _findServerById(servers, lastGoodEntryId);
    if (byId != null) {
      return byId;
    }
    for (final pb.ServerSummary srv in servers) {
      if (srv.isLastUsed) {
        return srv;
      }
    }
    return null;
  }

  Future<void> _handlePrimaryAction(
    WidgetRef ref,
    HomeStatusPresentation presentation,
    pb.EngineStatus status,
    pb.ConnectionMode effectiveMode,
    pb.ServerSummary? activeServer,
    bool hasActiveSubscription,
  ) async {
    if (!hasActiveSubscription &&
        presentation.primaryButtonAction == HomePrimaryActionKind.connect) {
      _openMain(ref);
      return;
    }
    final ConnectionNotifier notifier = ref.read(connectionProvider.notifier);
    try {
      switch (presentation.primaryButtonAction) {
        case HomePrimaryActionKind.connect:
          await notifier.connect(
            mode: effectiveMode,
            entryId: activeServer?.entryId ?? status.activeEntryId,
          );
          break;
        case HomePrimaryActionKind.cancel:
        case HomePrimaryActionKind.disconnect:
          await notifier.disconnect();
          break;
        case HomePrimaryActionKind.resetAndRetry:
          await notifier.resetError();
          await notifier.connect(
            mode: effectiveMode,
            entryId: activeServer?.entryId ?? status.activeEntryId,
          );
          break;
        case HomePrimaryActionKind.reasonAction:
          await _handleAttentionReasonAction(
            ref,
            safeReasonCode(status.reasonCode),
            status,
            effectiveMode,
            activeServer,
          );
          break;
        case HomePrimaryActionKind.none:
          break;
      }
    } catch (_) {
      // ConnectionNotifier captures error state for non-blocking display.
    }
  }

  Future<void> _handleAttentionReasonAction(
    WidgetRef ref,
    pb.ReasonCode code,
    pb.EngineStatus status,
    pb.ConnectionMode effectiveMode,
    pb.ServerSummary? activeServer,
  ) async {
    switch (code) {
      case pb.ReasonCode.REASON_CODE_CORE_CRASH:
      case pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED:
      case pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM:
      case pb.ReasonCode.REASON_CODE_KILLSWITCH_ACTIVE:
        final ConnectionNotifier notifier =
            ref.read(connectionProvider.notifier);
        await notifier.resetError();
        if (status.state == pb.ConnectionState.CONNECTION_STATE_FAULT ||
            code == pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM ||
            code == pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED) {
          await notifier.connect(
            mode: effectiveMode,
            entryId: activeServer?.entryId ?? status.activeEntryId,
          );
        }
        break;
      default:
        _openMain(ref);
        break;
    }
  }

  Future<void> _setModeSafely(WidgetRef ref, pb.ConnectionMode next) async {
    try {
      await ref.read(connectionProvider.notifier).setMode(next);
    } catch (_) {
      // ConnectionNotifier / SettingsNotifier captures errors.
    }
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
      // ServersNotifier captures errors without leaving flyout stuck.
    }
  }

  Future<void> _toggleStreamerSafely(WidgetRef ref) async {
    try {
      await ref.read(streamerModeProvider.notifier).toggle();
    } catch (_) {
      // SettingsNotifier captures errors.
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final ConnectionViewState connState = ref.watch(connectionProvider);
    final ServersState serversState = ref.watch(serversProvider);
    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final pb.ConnectionMode settingsMode = ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.defaultMode),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);

    final pb.EngineStatus status = connState.status;
    final pb.ConnectionState fsmState = safeConnectionState(status.state);
    final bool isActiveOrRollback =
        fsmState != pb.ConnectionState.CONNECTION_STATE_IDLE &&
            fsmState != pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED &&
            fsmState != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
            fsmState != pb.ConnectionState.CONNECTION_STATE_FAULT;
    final pb.ConnectionMode effectiveMode = isActiveOrRollback &&
            safeConnectionMode(status.mode) !=
                pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
        ? safeConnectionMode(status.mode)
        : (safeConnectionMode(settingsMode) !=
                pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
            ? safeConnectionMode(settingsMode)
            : pb.ConnectionMode.CONNECTION_MODE_VPN);

    final bool hasActiveSubscription = subState.hasActiveSubscription;
    final bool hasManualServers =
        serversState.servers.any((pb.ServerSummary srv) => srv.isManual);
    final pb.SubscriptionInfo? sub = subState.subscription;
    final String activeId = serversState.activeEntryId.isNotEmpty
        ? serversState.activeEntryId
        : status.activeEntryId;
    final pb.ServerSummary? activeServer = _findServerById(
            serversState.servers, activeId) ??
        (serversState.servers.isNotEmpty ? serversState.servers.first : null);
    final pb.ServerSummary? lastServer = _findLastUsedServer(
      serversState.servers,
      serversState.lastGoodEntryId,
    );
    final pb.ReasonCode statusReason = safeReasonCode(status.reasonCode);
    final ReasonEntry reasonEntry =
        ref.watch(reasonEntryProvider(statusReason));

    final HomeStatusPresentation presentation = resolveHomeStatusPresentation(
      status: status,
      l10n: l10n,
      palette: palette,
      reasonEntry: reasonEntry,
      activeServer: activeServer,
      lastServer: lastServer,
      hasSubscription: hasActiveSubscription,
      streamerMode: streamerMode,
    );

    final String headerTitle = hasActiveSubscription
        ? clampProfileTitle(
            sub?.title,
            fallback: l10n.appTitle,
            maxChars: 18,
          )
        : l10n.appTitle;

    final _FlyoutBadgeVisual badge = _resolveBadgeVisual(
      fsmState,
      l10n: l10n,
      palette: palette,
    );

    final bool isAlert =
        fsmState == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
            fsmState == pb.ConnectionState.CONNECTION_STATE_FAULT;
    final bool isVerified =
        fsmState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;
    final bool isTunnelActive = isVerified ||
        fsmState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
        fsmState == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
        fsmState == pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
        fsmState == pb.ConnectionState.CONNECTION_STATE_SWITCHING ||
        fsmState == pb.ConnectionState.CONNECTION_STATE_ROLLBACK;

    final FlyoutServerSelection selection = selectFlyoutServers(
      serversState.servers
          .where((pb.ServerSummary srv) =>
              srv.isManual ||
              srv.subscriptionId ==
                  (subState.activeSubscriptionId.isNotEmpty
                      ? subState.activeSubscriptionId
                      : subState.subscription?.id))
          .toList(growable: false),
      activeEntryId: activeId,
      lastGoodEntryId: serversState.lastGoodEntryId,
    );
    final String serverSectionTitle =
        selection.kind == FlyoutServerSectionKind.favorites
            ? l10n.flyoutFavoritesTitle
            : l10n.flyoutQuickServersTitle;

    final String? activeCountryCode = resolveCountryCode(
      countryCode: status.exitCountryCode.isNotEmpty
          ? status.exitCountryCode
          : (activeServer?.geoCountryCode.isNotEmpty == true
              ? activeServer!.geoCountryCode
              : activeServer?.countryCode),
      remarks: activeServer?.remarks,
    );
    final String activeServerName =
        activeServer != null && activeServer.remarks.isNotEmpty
            ? stripFlagEmojis(activeServer.remarks)
            : (activeCountryCode ?? l10n.homeNoServerSelected);
    final int? activeLatency = status.activeLatencyMs > 0
        ? status.activeLatencyMs
        : (activeServer != null && activeServer.latencyMs > 0
            ? activeServer.latencyMs
            : null);

    return SizedBox.expand(
      child: Material(
        key: rootKey,
        color: palette.bg,
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: palette.bg,
            border: Border.all(
              color: palette.outline,
              width: AppTokens.outlineWidth,
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space12,
              vertical: AppTokens.space8,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                _FlyoutTopBar(
                  title: headerTitle,
                  badge: badge,
                  expandTooltip: l10n.flyoutExpandTooltip,
                  onExpand: () => _openMain(ref),
                ),
                const SizedBox(height: AppTokens.space4),
                _FlyoutHeroCard(
                  fsmState: fsmState,
                  status: status,
                  speed: connState.speed,
                  presentation: presentation,
                  reasonEntry: reasonEntry,
                  isAlert: isAlert,
                  isVerified: isVerified,
                  isTunnelActive: isTunnelActive,
                  activeCountryCode: activeCountryCode,
                  activeServerName: activeServerName,
                  activeLatency: activeLatency,
                  streamerMode: streamerMode,
                  onOrbTap: presentation.primaryButtonEnabled
                      ? () => unawaited(
                            _handlePrimaryAction(
                              ref,
                              presentation,
                              status,
                              effectiveMode,
                              activeServer,
                              hasActiveSubscription,
                            ),
                          )
                      : null,
                  onToggleStreamerMode: status.exitIp.isNotEmpty
                      ? () => unawaited(_toggleStreamerSafely(ref))
                      : null,
                  onOpenMainWindow: () => _openMain(ref),
                ),
                const SizedBox(height: AppTokens.space8),
                HomeModeSwitcher(
                  key: modeSwitcherKey,
                  mode: effectiveMode,
                  compact: true,
                  enabled:
                      fsmState != pb.ConnectionState.CONNECTION_STATE_STOPPING,
                  onChanged: (pb.ConnectionMode next) =>
                      unawaited(_setModeSafely(ref, next)),
                ),
                if (hasActiveSubscription || hasManualServers) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  Expanded(
                    key: serverCardKey,
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: palette.surface,
                        borderRadius:
                            BorderRadius.circular(AppTokens.radiusCard),
                        border: Border.all(
                          color: palette.outline,
                          width: AppTokens.outlineWidth,
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: <Widget>[
                          Padding(
                            padding: const EdgeInsets.fromLTRB(
                              AppTokens.space12,
                              AppTokens.space4,
                              AppTokens.space12,
                              AppTokens.space4,
                            ),
                            child: Row(
                              children: <Widget>[
                                Expanded(
                                  child: Text(
                                    serverSectionTitle,
                                    key: serverSectionTitleKey,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: textTheme.labelSmall?.copyWith(
                                      color: palette.textDim,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                                Text(
                                  l10n.serversCount(selection.servers.length),
                                  maxLines: 1,
                                  style: AppTokens.tabularFigures(
                                    (textTheme.labelSmall ?? const TextStyle())
                                        .copyWith(color: palette.textDim),
                                  ),
                                ),
                              ],
                            ),
                          ),
                          Divider(
                            height: AppTokens.outlineWidth,
                            thickness: AppTokens.outlineWidth,
                            color: palette.outline,
                          ),
                          Expanded(
                            child: _FlyoutServerList(
                              listKey: serverListKey,
                              servers: selection.servers,
                              activeEntryId: activeId,
                              onSelectServer: (String entryId) => unawaited(
                                _selectServerSafely(
                                  ref,
                                  entryId,
                                  reconnectIfActive: isActiveOrRollback,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _FlyoutBadgeVisual {
  const _FlyoutBadgeVisual({
    required this.label,
    required this.dotColor,
    required this.textColor,
  });

  final String label;
  final Color dotColor;
  final Color textColor;
}

_FlyoutBadgeVisual _resolveBadgeVisual(
  pb.ConnectionState state, {
  required AppLocalizations l10n,
  required AppPalette palette,
}) {
  switch (state) {
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeOnline,
        dotColor: palette.accent,
        textColor: palette.accentText,
      );
    case pb.ConnectionState.CONNECTION_STATE_PROBING:
    case pb.ConnectionState.CONNECTION_STATE_STARTING:
    case pb.ConnectionState.CONNECTION_STATE_APPLYING:
    case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
    case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
    case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
    case pb.ConnectionState.CONNECTION_STATE_STOPPING:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeConnecting,
        dotColor: palette.accent,
        textColor: palette.text,
      );
    case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
    case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
    case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeDegraded,
        dotColor: palette.warn,
        textColor: palette.warnText,
      );
    case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeAttention,
        dotColor: palette.danger,
        textColor: palette.danger,
      );
    case pb.ConnectionState.CONNECTION_STATE_FAULT:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeFault,
        dotColor: palette.danger,
        textColor: palette.danger,
      );
    case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
    case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeOffline,
        dotColor: palette.textDim,
        textColor: palette.textDim,
      );
    case pb.ConnectionState.CONNECTION_STATE_IDLE:
    case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
    default:
      return _FlyoutBadgeVisual(
        label: l10n.flyoutBadgeOff,
        dotColor: palette.textDim,
        textColor: palette.textDim,
      );
  }
}

class _FlyoutTopBar extends StatelessWidget {
  const _FlyoutTopBar({
    required this.title,
    required this.badge,
    required this.expandTooltip,
    required this.onExpand,
  });

  final String title;
  final _FlyoutBadgeVisual badge;
  final String expandTooltip;
  final VoidCallback onExpand;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Row(
      children: <Widget>[
        Expanded(
          child: Text(
            title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: textTheme.titleSmall?.copyWith(
              color: palette.text,
              fontWeight: FontWeight.w700,
            ),
          ),
        ),
        const SizedBox(width: AppTokens.space8),
        DecoratedBox(
          key: TrayFlyoutView.statusBadgeKey,
          decoration: BoxDecoration(
            color: palette.surface,
            borderRadius: BorderRadius.circular(AppTokens.radiusFull),
            border: Border.all(
              color: palette.outline,
              width: AppTokens.outlineWidth,
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space8,
              vertical: 3,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                Container(
                  width: 6,
                  height: 6,
                  decoration: BoxDecoration(
                    color: badge.dotColor,
                    shape: BoxShape.circle,
                  ),
                ),
                const SizedBox(width: AppTokens.space4),
                Text(
                  badge.label,
                  maxLines: 1,
                  softWrap: false,
                  style: textTheme.labelSmall?.copyWith(
                    color: badge.textColor,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(width: AppTokens.space4),
        Tooltip(
          message: expandTooltip,
          child: Material(
            color: palette.surface,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(AppTokens.space8),
              side: BorderSide(
                color: palette.outline,
                width: AppTokens.outlineWidth,
              ),
            ),
            clipBehavior: Clip.antiAlias,
            child: InkWell(
              key: TrayFlyoutView.expandButtonKey,
              onTap: onExpand,
              hoverColor: palette.surfaceHi,
              child: SizedBox(
                width: 30,
                height: 30,
                child: Icon(
                  Icons.open_in_full_rounded,
                  size: 16,
                  color: palette.text,
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _FlyoutHeroCard extends StatelessWidget {
  const _FlyoutHeroCard({
    required this.fsmState,
    required this.status,
    required this.speed,
    required this.presentation,
    required this.reasonEntry,
    required this.isAlert,
    required this.isVerified,
    required this.isTunnelActive,
    required this.activeCountryCode,
    required this.activeServerName,
    required this.activeLatency,
    required this.streamerMode,
    required this.onOrbTap,
    required this.onToggleStreamerMode,
    required this.onOpenMainWindow,
  });

  final pb.ConnectionState fsmState;
  final pb.EngineStatus status;
  final pb.SpeedEvent speed;
  final HomeStatusPresentation presentation;
  final ReasonEntry reasonEntry;
  final bool isAlert;
  final bool isVerified;
  final bool isTunnelActive;
  final String? activeCountryCode;
  final String activeServerName;
  final int? activeLatency;
  final bool streamerMode;
  final VoidCallback? onOrbTap;
  final VoidCallback? onToggleStreamerMode;
  final VoidCallback onOpenMainWindow;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final String downText = formatSpeed(speed.vpnDownBps.toInt(), l10n);
    final String upText = formatSpeed(speed.vpnUpBps.toInt(), l10n);
    final String? displayIp = status.exitIp.isNotEmpty
        ? (streamerMode ? maskIpAddress(status.exitIp) : status.exitIp)
        : null;

    final List<String> metaParts = <String>[activeServerName];
    if (activeLatency != null && activeLatency! > 0) {
      metaParts.add(l10n.latencyMs(activeLatency!));
    }
    if (isVerified && displayIp != null) {
      metaParts.add(displayIp);
    }
    final String serverMetaLine = metaParts.join(' · ');

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: isAlert ? palette.danger : palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppTokens.space12,
          vertical: AppTokens.space8,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.center,
          children: <Widget>[
            ConnectOrb(
              key: TrayFlyoutView.orbKey,
              state: fsmState,
              size: isAlert ? 52.0 : 58.0,
              probeCompleted: status.probeCompleted,
              probeTotal: status.probeTotal,
              semanticStateLabel: presentation.title,
              onTap: onOrbTap,
            ),
            const SizedBox(height: AppTokens.space4),
            Text(
              presentation.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.center,
              style: textTheme.titleMedium?.copyWith(
                color: presentation.titleColor,
                fontWeight: FontWeight.w700,
              ),
            ),
            if (isAlert) ...<Widget>[
              const SizedBox(height: 2),
              _FlyoutAlertStrip(
                key: TrayFlyoutView.alertBoxKey,
                subtitle: reasonEntry.hint.isNotEmpty
                    ? reasonEntry.hint
                    : presentation.subtitle,
                actionLabel: presentation.primaryButtonLabel,
                onAction: presentation.primaryButtonEnabled ? onOrbTap : null,
                onOpenMainWindow: onOpenMainWindow,
              ),
            ] else ...<Widget>[
              const SizedBox(height: 2),
              _FlyoutServerInfoLine(
                countryCode: activeCountryCode,
                text: (!isVerified && presentation.subtitle.isNotEmpty)
                    ? presentation.subtitle
                    : serverMetaLine,
                showFlag: isVerified || presentation.subtitle.isEmpty,
                showStreamerToggle: isVerified && onToggleStreamerMode != null,
                streamerMode: streamerMode,
                onToggleStreamerMode: onToggleStreamerMode,
              ),
              const SizedBox(height: AppTokens.space4),
              Row(
                key: TrayFlyoutView.speedRowKey,
                mainAxisAlignment: MainAxisAlignment.center,
                children: <Widget>[
                  Flexible(
                    child: _SpeedMetric(
                      icon: Icons.arrow_downward_rounded,
                      iconColor:
                          isTunnelActive ? palette.accentText : palette.textDim,
                      value: downText,
                      semanticLabel: l10n.speedDownloadLabel,
                    ),
                  ),
                  const SizedBox(width: AppTokens.space12),
                  Flexible(
                    child: _SpeedMetric(
                      icon: Icons.arrow_upward_rounded,
                      iconColor:
                          isTunnelActive ? palette.info : palette.textDim,
                      value: upText,
                      semanticLabel: l10n.speedUploadLabel,
                    ),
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

class _FlyoutServerInfoLine extends StatelessWidget {
  const _FlyoutServerInfoLine({
    required this.countryCode,
    required this.text,
    required this.showFlag,
    required this.showStreamerToggle,
    required this.streamerMode,
    required this.onToggleStreamerMode,
  });

  final String? countryCode;
  final String text;
  final bool showFlag;
  final bool showStreamerToggle;
  final bool streamerMode;
  final VoidCallback? onToggleStreamerMode;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final Widget line = Row(
      mainAxisSize: MainAxisSize.min,
      mainAxisAlignment: MainAxisAlignment.center,
      children: <Widget>[
        if (showFlag && countryCode != null) ...<Widget>[
          CountryFlag(
            countryCode: countryCode,
            size: 14,
            showFallbackIcon: false,
          ),
          const SizedBox(width: AppTokens.space4),
        ],
        Flexible(
          child: Text(
            text,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: AppTokens.tabularFigures(
              (textTheme.bodySmall ?? const TextStyle()).copyWith(
                color: palette.textDim,
              ),
            ),
          ),
        ),
        if (showStreamerToggle) ...<Widget>[
          const SizedBox(width: AppTokens.space4),
          Icon(
            streamerMode
                ? Icons.visibility_off_outlined
                : Icons.visibility_outlined,
            size: 14,
            color: palette.textDim,
          ),
        ],
      ],
    );

    if (!showStreamerToggle || onToggleStreamerMode == null) {
      return line;
    }

    return Semantics(
      button: true,
      label:
          streamerMode ? l10n.streamerModeOnLabel : l10n.streamerModeOffLabel,
      child: InkWell(
        key: TrayFlyoutView.streamerToggleKey,
        onTap: onToggleStreamerMode,
        borderRadius: BorderRadius.circular(AppTokens.radiusFull),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppTokens.space8,
            vertical: 2,
          ),
          child: line,
        ),
      ),
    );
  }
}

class _SpeedMetric extends StatelessWidget {
  const _SpeedMetric({
    required this.icon,
    required this.iconColor,
    required this.value,
    required this.semanticLabel,
  });

  final IconData icon;
  final Color iconColor;
  final String value;
  final String semanticLabel;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Semantics(
      label: '$semanticLabel: $value',
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(icon, size: 13, color: iconColor),
          const SizedBox(width: 2),
          Flexible(
            child: FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text(
                value,
                maxLines: 1,
                softWrap: false,
                style: AppTokens.tabularFigures(
                  (textTheme.labelMedium ?? const TextStyle()).copyWith(
                    color: palette.text,
                    fontWeight: FontWeight.w600,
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

class _FlyoutAlertStrip extends StatelessWidget {
  const _FlyoutAlertStrip({
    super.key,
    required this.subtitle,
    required this.actionLabel,
    required this.onAction,
    required this.onOpenMainWindow,
  });

  final String subtitle;
  final String? actionLabel;
  final VoidCallback? onAction;
  final VoidCallback onOpenMainWindow;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        if (subtitle.isNotEmpty)
          Text(
            subtitle,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
        const SizedBox(height: AppTokens.space4),
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: <Widget>[
            if (actionLabel != null && onAction != null) ...<Widget>[
              Flexible(
                child: FilledButton(
                  onPressed: onAction,
                  style: FilledButton.styleFrom(
                    backgroundColor: palette.accentFill,
                    foregroundColor: palette.bg,
                    minimumSize: const Size(0, 30),
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppTokens.space12,
                      vertical: 4,
                    ),
                  ),
                  child: Text(
                    actionLabel!,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: textTheme.labelMedium?.copyWith(
                      color: palette.bg,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
              ),
              const SizedBox(width: AppTokens.space8),
            ],
            Flexible(
              child: OutlinedButton(
                key: TrayFlyoutView.alertOpenWindowKey,
                onPressed: onOpenMainWindow,
                style: OutlinedButton.styleFrom(
                  foregroundColor: palette.text,
                  side: BorderSide(
                    color: palette.outline,
                    width: AppTokens.outlineWidth,
                  ),
                  minimumSize: const Size(0, 30),
                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppTokens.space12,
                    vertical: 4,
                  ),
                ),
                child: Text(
                  l10n.trayShowWindow,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: textTheme.labelMedium?.copyWith(
                    color: palette.text,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ),
          ],
        ),
      ],
    );
  }
}

class _FlyoutServerList extends StatelessWidget {
  const _FlyoutServerList({
    required this.listKey,
    required this.servers,
    required this.activeEntryId,
    required this.onSelectServer,
  });

  final Key listKey;
  final List<pb.ServerSummary> servers;
  final String activeEntryId;
  final ValueChanged<String> onSelectServer;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    if (servers.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppTokens.space12),
          child: Text(
            l10n.serversEmptyTitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
        ),
      );
    }

    return ListView.separated(
      key: listKey,
      padding: const EdgeInsets.all(AppTokens.space4),
      itemCount: servers.length,
      separatorBuilder: (_, __) => const SizedBox(height: 2),
      itemBuilder: (BuildContext context, int index) {
        final pb.ServerSummary srv = servers[index];
        final bool isPool = srv.serverClass == pb.ServerClass.SERVER_CLASS_POOL;
        final String cleanName = stripFlagEmojis(srv.remarks);
        final String title = isPool
            ? formatPoolTitle(srv.remarks, autoLabel: l10n.nodeAutoLabel)
            : (cleanName.isNotEmpty ? cleanName : srv.entryId);
        final String? code = resolveCountryCode(
          countryCode: srv.geoCountryCode.isNotEmpty
              ? srv.geoCountryCode
              : srv.countryCode,
          remarks: srv.remarks,
        );
        return _FlyoutServerRow(
          key: ValueKey<String>('flyout-server-${srv.entryId}'),
          title: title,
          countryCode: code,
          isAuto: isPool,
          isSelected: srv.entryId == activeEntryId,
          latencyMs: srv.latencyMs > 0 ? srv.latencyMs : null,
          onTap: () => onSelectServer(srv.entryId),
        );
      },
    );
  }
}

class _FlyoutServerRow extends StatelessWidget {
  const _FlyoutServerRow({
    super.key,
    required this.title,
    required this.countryCode,
    required this.isAuto,
    required this.isSelected,
    required this.latencyMs,
    required this.onTap,
  });

  final String title;
  final String? countryCode;
  final bool isAuto;
  final bool isSelected;
  final int? latencyMs;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Material(
      color: isSelected ? palette.surfaceHi : Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.space8),
        side: isSelected
            ? BorderSide(
                color: palette.accent,
                width: AppTokens.outlineWidth,
              )
            : BorderSide.none,
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        hoverColor: palette.surfaceHi,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 34),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space8,
              vertical: AppTokens.space4,
            ),
            child: Row(
              children: <Widget>[
                if (isAuto && countryCode == null)
                  Icon(
                    Icons.auto_awesome,
                    size: 16,
                    color: isSelected ? palette.accentText : palette.textDim,
                  )
                else
                  CountryFlag(
                    countryCode: countryCode,
                    size: 16,
                  ),
                const SizedBox(width: AppTokens.space8),
                Expanded(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: textTheme.bodySmall?.copyWith(
                      color: palette.text,
                      fontWeight:
                          isSelected ? FontWeight.w600 : FontWeight.w400,
                    ),
                  ),
                ),
                const SizedBox(width: AppTokens.space8),
                LatencyChip(latencyMs: latencyMs, compact: true),
                if (isSelected) ...<Widget>[
                  const SizedBox(width: AppTokens.space4),
                  Icon(
                    Icons.check_rounded,
                    size: 14,
                    color: palette.accentText,
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}
