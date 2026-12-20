import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/desktop/system_proxy_lifecycle.dart';
import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../data/reasons/reasons_repository.dart';
import '../../../domain/reason_entry.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import '../subscription/subscription.dart';
import 'home_mode_switcher.dart';
import 'home_servers_panel.dart';
import 'home_status_matrix.dart';

/// Home screen implementing TDD v3.5 sections 6.5.1 and 6.6:
/// - 5 core elements above the fold (profile chip <=25 chars, ConnectOrb,
///   StatusHeader with Streamer Mode IP toggle, NodeChip, single-line VPN speed)
/// - Windows mode switcher (`VPN | Zapret | Гибрид`) directly under NodeChip
/// - Below-fold `SpeedTilePair`, `UsageBar`, `AnnounceBanner`, and
///   Rules/Check shortcuts
/// - Responsive `>= 900 px` two-column layout showing Servers side-by-side
/// - Complete 17-state FSM + `reasons.ru.json` rendering matrix
class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({
    super.key,
    this.autoLoadOnInit = true,
    this.onOpenServers,
    this.onOpenRules,
    this.onOpenDiagnostics,
    this.onOpenSettings,
    this.onOpenOnboarding,
    this.onOpenUrl,
  });

  static const Key profileChipKey = ValueKey<String>('home-profile-chip');
  static const Key settingsButtonKey = ValueKey<String>('home-settings-btn');
  static const Key primaryActionButtonKey =
      ValueKey<String>('home-primary-action-btn');
  static const Key addSubscriptionBannerKey =
      ValueKey<String>('home-add-subscription-banner');
  static const Key addSubscriptionButtonKey =
      ValueKey<String>('home-add-subscription-btn');
  static const Key compactSpeedKey = ValueKey<String>('home-compact-speed');
  static const Key watchdogStandbyKey =
      ValueKey<String>('home-watchdog-standby');
  static const Key modeSwitcherKey = ValueKey<String>('home-mode-switcher');
  static const Key rulesShortcutKey = ValueKey<String>('home-shortcut-rules');
  static const Key checkShortcutKey = ValueKey<String>('home-shortcut-check');
  static const Key serversPanelKey = ValueKey<String>('home-servers-panel');

  final bool autoLoadOnInit;
  final VoidCallback? onOpenServers;
  final VoidCallback? onOpenRules;
  final VoidCallback? onOpenDiagnostics;
  final VoidCallback? onOpenSettings;
  final VoidCallback? onOpenOnboarding;
  final ValueChanged<String>? onOpenUrl;

  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  @override
  void initState() {
    super.initState();
    if (widget.autoLoadOnInit) {
      Future<void>.microtask(_initialLoad);
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _maybeAutoRedirectToOnboarding();
      });
    }
  }

  Future<void> _initialLoad() async {
    if (!mounted) {
      return;
    }
    ref.read(reasonsCatalogProvider);
    try {
      await ref.read(connectionProvider.notifier).refreshSnapshot();
    } catch (_) {
      // ConnectionViewState captures errors for non-blocking UI surfacing.
    }
    if (mounted) {
      _maybeAutoRedirectToOnboarding();
    }
  }

  void _maybeAutoRedirectToOnboarding() {
    if (!mounted) {
      return;
    }
    final GoRouter? router = GoRouter.maybeOf(context);
    if (router == null) {
      return;
    }
    final SubscriptionState subState = ref.read(subscriptionProvider);
    if (!subState.hasLoadedSnapshot || subState.hasActiveSubscription) {
      return;
    }
    if (ref.read(onboardingDismissedProvider)) {
      return;
    }
    ref.read(onboardingDismissedProvider.notifier).markDismissed();
    router.go(AppRoutes.onboarding);
  }

  void _openOnboarding(BuildContext context) {
    _navigateTo(context, AppRoutes.onboarding, widget.onOpenOnboarding);
  }

  void _navigateTo(
    BuildContext context,
    String route,
    VoidCallback? overrideCallback,
  ) {
    if (overrideCallback != null) {
      overrideCallback();
      return;
    }
    GoRouter.maybeOf(context)?.go(route);
  }

  Future<void> _openUrl(BuildContext context, String url) {
    return openUrlOrCopy(context, url, onOpenUrl: widget.onOpenUrl);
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

  Future<void> _handleOrbTap(
    BuildContext context,
    HomeStatusPresentation presentation,
    pb.EngineStatus status,
    pb.ConnectionMode effectiveMode,
    pb.ServerSummary? activeServer,
    pb.SubscriptionInfo? sub,
  ) async {
    await _runPrimaryAction(
      context,
      presentation.primaryButtonAction,
      status,
      effectiveMode,
      activeServer,
      sub,
    );
  }

  Future<void> _runPrimaryAction(
    BuildContext context,
    HomePrimaryActionKind action,
    pb.EngineStatus status,
    pb.ConnectionMode effectiveMode,
    pb.ServerSummary? activeServer,
    pb.SubscriptionInfo? sub,
  ) async {
    final ConnectionNotifier notifier = ref.read(connectionProvider.notifier);
    try {
      switch (action) {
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
          await _handleReasonAction(
            context,
            safeReasonCode(status.reasonCode),
            status,
            effectiveMode,
            activeServer,
            sub,
          );
          break;
        case HomePrimaryActionKind.none:
          break;
      }
    } catch (_) {
      // Error surfaced via ConnectionViewState.errorMessage.
    }
  }

  Future<void> _handleReasonAction(
    BuildContext context,
    pb.ReasonCode code,
    pb.EngineStatus status,
    pb.ConnectionMode effectiveMode,
    pb.ServerSummary? activeServer,
    pb.SubscriptionInfo? sub,
  ) async {
    switch (code) {
      case pb.ReasonCode.REASON_CODE_SUB_EXPIRED:
        final String url = sub?.expireButtonLink.isNotEmpty == true
            ? sub!.expireButtonLink
            : (sub?.profileWebPageUrl ?? '');
        if (url.isNotEmpty) {
          await _openUrl(context, url);
        } else if (context.mounted) {
          await SubscriptionSheet.show(
            context,
            onOpenUrl: (String u) => _openUrl(context, u),
          );
        }
        break;

      case pb.ReasonCode.REASON_CODE_SUB_QUOTA:
      case pb.ReasonCode.REASON_CODE_HWID_LIMIT:
        final String url = sub?.profileWebPageUrl ?? '';
        if (url.isNotEmpty) {
          await _openUrl(context, url);
        } else if (context.mounted) {
          await SubscriptionSheet.show(
            context,
            onOpenUrl: (String u) => _openUrl(context, u),
          );
        }
        break;

      case pb.ReasonCode.REASON_CODE_SUB_STUB:
        final String url = sub?.supportUrl ?? '';
        if (url.isNotEmpty) {
          await _openUrl(context, url);
        } else if (context.mounted) {
          await SubscriptionSheet.show(
            context,
            onOpenUrl: (String u) => _openUrl(context, u),
          );
        }
        break;

      case pb.ReasonCode.REASON_CODE_DNS_FAIL:
        _navigateTo(context, AppRoutes.rules, widget.onOpenRules);
        break;

      case pb.ReasonCode.REASON_CODE_NODE_STALL_16KB:
      case pb.ReasonCode.REASON_CODE_DEAD_PIPE:
        _navigateTo(context, AppRoutes.servers, widget.onOpenServers);
        break;

      case pb.ReasonCode.REASON_CODE_CONFIG_INVALID:
        _navigateTo(context, AppRoutes.diagnostics, widget.onOpenDiagnostics);
        break;

      case pb.ReasonCode.REASON_CODE_TUN_FAIL:
      case pb.ReasonCode.REASON_CODE_WINTUN_MISSING:
        if (context.mounted) {
          final ReasonEntry entry = ref.read(reasonEntryProvider(code));
          await _showDetailsDialog(context, entry, status.detail);
        }
        break;

      case pb.ReasonCode.REASON_CODE_CORE_CRASH:
      case pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED:
      case pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM:
      case pb.ReasonCode.REASON_CODE_KILLSWITCH_ACTIVE:
      default:
        try {
          await ref.read(connectionProvider.notifier).resetError();
          if (status.state == pb.ConnectionState.CONNECTION_STATE_FAULT ||
              code == pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM ||
              code == pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED) {
            await ref.read(connectionProvider.notifier).connect(
                  mode: effectiveMode,
                  entryId: activeServer?.entryId ?? status.activeEntryId,
                );
          }
        } catch (_) {
          // Error surfaced via ConnectionViewState.errorMessage.
        }
        break;
    }
  }

  Future<void> _disconnectSafely() async {
    try {
      await ref.read(connectionProvider.notifier).disconnect();
    } catch (_) {
      // Error surfaced via ConnectionViewState.errorMessage.
    }
  }

  Future<void> _setModeSafely(pb.ConnectionMode nextMode) async {
    try {
      await ref.read(connectionProvider.notifier).setMode(nextMode);
    } catch (_) {
      // Error surfaced via SettingsState.errorMessage.
    }
  }

  Future<void> _toggleStreamerModeSafely() async {
    try {
      await ref.read(streamerModeProvider.notifier).toggle();
    } catch (_) {
      // Error surfaced via SettingsState.errorMessage.
    }
  }

  Future<void> _handleInlineNoticeAction(
    BuildContext context,
    pb.ReasonCode code,
    String detail,
  ) async {
    switch (code) {
      case pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL:
        try {
          final pb.RefreshSubscriptionResponse resp = await ref
              .read(subscriptionProvider.notifier)
              .refresh(force: true);
          if (safeReasonCode(resp.reasonCode) ==
                  pb.ReasonCode.REASON_CODE_UNSPECIFIED &&
              ref.read(connectionProvider).inlineNoticeReason ==
                  pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL) {
            ref.read(connectionProvider.notifier).dismissInlineNotice();
          }
        } catch (_) {
          // SubscriptionState captures error.
        }
        break;
      case pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED:
      default:
        if (widget.onOpenDiagnostics != null ||
            GoRouter.maybeOf(context) != null) {
          _navigateTo(context, AppRoutes.diagnostics, widget.onOpenDiagnostics);
        } else {
          final ReasonEntry entry = ref.read(reasonEntryProvider(code));
          await _showDetailsDialog(context, entry, detail);
        }
        break;
    }
  }

  Future<void> _showDetailsDialog(
    BuildContext context,
    ReasonEntry entry,
    String detail,
  ) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return showDialog<void>(
      context: context,
      builder: (BuildContext dialogContext) {
        return AlertDialog(
          backgroundColor: palette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(AppTokens.radiusCard),
            side: BorderSide(
              color: palette.outline,
              width: AppTokens.outlineWidth,
            ),
          ),
          title: Text(
            entry.title.isNotEmpty ? entry.title : l10n.homeDetailsDialogTitle,
            style: textTheme.titleLarge?.copyWith(color: palette.text),
          ),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (entry.hint.isNotEmpty)
                Text(
                  entry.hint,
                  style: textTheme.bodyMedium?.copyWith(color: palette.text),
                ),
              if (detail.isNotEmpty) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                Text(
                  detail,
                  style: textTheme.bodySmall?.copyWith(color: palette.textDim),
                ),
              ],
            ],
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(),
              child: Text(l10n.actionClose),
            ),
          ],
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);

    ref.listen<SubscriptionState>(subscriptionProvider, (
      SubscriptionState? prev,
      SubscriptionState next,
    ) {
      if (next.hasLoadedSnapshot && !next.hasActiveSubscription) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          _maybeAutoRedirectToOnboarding();
        });
      }
    });

    // Watch catalog so ReasonEntry values refresh once reasons.ru.json loads.
    ref.watch(reasonsCatalogProvider);
    final ReasonsRepository reasonsRepo = ref.watch(reasonsRepositoryProvider);

    final ConnectionViewState connState = ref.watch(connectionProvider);
    final ServersState serversState = ref.watch(serversProvider);
    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final pb.ConnectionMode settingsMode = ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.defaultMode),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);

    final pb.EngineStatus status = connState.status;
    final bool isActiveOrRollbackSession =
        status.state != pb.ConnectionState.CONNECTION_STATE_IDLE &&
            status.state != pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED &&
            status.state != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
            status.state != pb.ConnectionState.CONNECTION_STATE_FAULT;
    final pb.ConnectionMode effectiveMode = isActiveOrRollbackSession &&
            status.mode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
        ? status.mode
        : (settingsMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
            ? settingsMode
            : status.mode);
    final pb.SubscriptionInfo? sub = subState.subscription;
    final bool hasActiveSubscription = subState.hasActiveSubscription;

    final pb.ServerSummary? activeServer = _findServerById(
          serversState.servers,
          status.activeEntryId.isNotEmpty
              ? status.activeEntryId
              : serversState.activeEntryId,
        ) ??
        (serversState.servers.isNotEmpty ? serversState.servers.first : null);

    final pb.ServerSummary? lastServer = _findLastUsedServer(
      serversState.servers,
      serversState.lastGoodEntryId,
    );

    final pb.ReasonCode statusReason = safeReasonCode(status.reasonCode);
    final ReasonEntry reasonEntry = ref.watch(
      reasonEntryProvider(statusReason),
    );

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

    final HomeStatusPresentation effectivePresentation =
        !hasActiveSubscription &&
                presentation.primaryButtonAction ==
                    HomePrimaryActionKind.connect
            ? HomeStatusPresentation(
                state: presentation.state,
                title: presentation.title,
                subtitle: presentation.subtitle,
                titleColor: presentation.titleColor,
                orbVisual: presentation.orbVisual,
                primaryButtonLabel: l10n.actionAddSubscription,
                primaryButtonAction: presentation.primaryButtonAction,
                primaryButtonEnabled: presentation.primaryButtonEnabled,
                showReasonCard: presentation.showReasonCard,
                isFaultCard: presentation.isFaultCard,
                hasRedFlash: presentation.hasRedFlash,
              )
            : presentation;

    final pb.ReasonCode? connInlineCode = connState.inlineNoticeReason;
    final pb.ReasonCode subReason = safeReasonCode(subState.lastReasonCode);
    final pb.ReasonCode? subInlineCode =
        reasonsRepo.isInlineNoticeReason(subReason) ? subReason : null;
    final pb.ReasonCode? inlineCode = connInlineCode ?? subInlineCode;
    final ReasonEntry? inlineEntry = inlineCode != null
        ? ref.watch(reasonEntryProvider(inlineCode))
        : null;

    final String profileLabel = hasActiveSubscription
        ? clampProfileTitle(
            sub?.title,
            fallback: l10n.homeDefaultProfile,
          )
        : clampProfileTitle(
            l10n.actionAddSubscription,
            fallback: l10n.homeDefaultProfile,
          );

    final bool isTunnelActive = status.state ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
        status.state ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
        status.state == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
        status.state == pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
        status.state == pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
        status.state == pb.ConnectionState.CONNECTION_STATE_SWITCHING;

    final bool canEscapeCancel = presentation.primaryButtonAction ==
            HomePrimaryActionKind.cancel ||
        presentation.primaryButtonAction == HomePrimaryActionKind.disconnect;

    return CallbackShortcuts(
      bindings: <ShortcutActivator, VoidCallback>{
        if (canEscapeCancel)
          const SingleActivator(LogicalKeyboardKey.escape): () {
            unawaited(_disconnectSafely());
          },
      },
      child: FocusTraversalGroup(
        policy: OrderedTraversalPolicy(),
        child: LayoutBuilder(
          builder: (BuildContext context, BoxConstraints constraints) {
            final bool showLocalSplitServers =
                !AppShellScope.hasSplitServersOf(context) &&
                    constraints.maxWidth >= AppTokens.wideBreakpoint;
            final double orbSize = constraints.maxHeight < 680
                ? 184.0
                : ConnectOrb.defaultWindowsSize;

            final Widget mainColumn = _buildMainColumn(
              context: context,
              l10n: l10n,
              palette: palette,
              orbSize: orbSize,
              profileLabel: profileLabel,
              connState: connState,
              status: status,
              effectiveMode: effectiveMode,
              statusReason: statusReason,
              presentation: effectivePresentation,
              reasonEntry: reasonEntry,
              inlineCode: inlineCode,
              inlineEntry: inlineEntry,
              connInlineCode: connInlineCode,
              subInlineCode: subInlineCode,
              activeServer: activeServer,
              subState: subState,
              sub: sub,
              hasActiveSubscription: hasActiveSubscription,
              streamerMode: streamerMode,
              isTunnelActive: isTunnelActive,
            );

            if (!showLocalSplitServers) {
              return mainColumn;
            }

            return Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Expanded(child: mainColumn),
                VerticalDivider(
                  width: AppTokens.outlineWidth,
                  thickness: AppTokens.outlineWidth,
                  color: palette.outline,
                ),
                SizedBox(
                  width: AppTokens.wideSplitPanelWidth,
                  child: HomeServersPanel(
                    key: HomeScreen.serversPanelKey,
                    onOpenAllServers: widget.onOpenServers,
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }

  Widget _buildMainColumn({
    required BuildContext context,
    required AppLocalizations l10n,
    required AppPalette palette,
    required double orbSize,
    required String profileLabel,
    required ConnectionViewState connState,
    required pb.EngineStatus status,
    required pb.ConnectionMode effectiveMode,
    required pb.ReasonCode statusReason,
    required HomeStatusPresentation presentation,
    required ReasonEntry reasonEntry,
    required pb.ReasonCode? inlineCode,
    required ReasonEntry? inlineEntry,
    required pb.ReasonCode? connInlineCode,
    required pb.ReasonCode? subInlineCode,
    required pb.ServerSummary? activeServer,
    required SubscriptionState subState,
    required pb.SubscriptionInfo? sub,
    required bool hasActiveSubscription,
    required bool streamerMode,
    required bool isTunnelActive,
  }) {
    final TextTheme textTheme = Theme.of(context).textTheme;
    final bool isAddSubscriptionPrimaryAction = !hasActiveSubscription &&
        presentation.primaryButtonAction == HomePrimaryActionKind.connect;

    final String? activeCountryCode = resolveCountryCode(
      countryCode: status.exitCountryCode.isNotEmpty
          ? status.exitCountryCode
          : (activeServer?.geoCountryCode.isNotEmpty == true
              ? activeServer!.geoCountryCode
              : activeServer?.countryCode),
      remarks: activeServer?.remarks,
    );
    final String activeLocation = activeServer?.remarks.isNotEmpty == true
        ? stripFlagEmojis(activeServer!.remarks)
        : (activeCountryCode ?? '');
    final int? activeLatency = status.activeLatencyMs > 0
        ? status.activeLatencyMs
        : (activeServer != null && activeServer.latencyMs > 0
            ? activeServer.latencyMs
            : null);

    final proxyOutcome = ref.watch(proxyOutcomeProvider);
    final proxyFailed = proxyOutcome == ProxyOutcome.failed;
    final bool isVerified =
        status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;
    final connected = isVerified ||
        status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED;
    String? transportLabel;
    if (proxyFailed) {
      transportLabel = l10n.transportProxyFailed;
    } else if (!connState.isIpcLost &&
        status.mode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET) {
      if (proxyOutcome == ProxyOutcome.applied &&
          status.systemProxyAddress.isNotEmpty &&
          status.state != pb.ConnectionState.CONNECTION_STATE_IDLE) {
        transportLabel = l10n.transportProxy;
      } else if (connected && status.systemProxyAddress.isEmpty) {
        transportLabel = l10n.transportTun;
      }
    }

    return ColoredBox(
      color: palette.bg,
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(
          horizontal: AppTokens.space16,
          vertical: AppTokens.space12,
        ),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 460),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                // 1. Core above-fold element #1: Profile chip (<=25 chars) + Settings
                _TopProfileRow(
                  profileLabel: profileLabel,
                  onTapProfile: hasActiveSubscription
                      ? () => SubscriptionSheet.show(
                            context,
                            onOpenUrl: (String u) => _openUrl(context, u),
                          )
                      : () => _openOnboarding(context),
                  onTapSettings: () => _navigateTo(
                    context,
                    AppRoutes.settings,
                    widget.onOpenSettings,
                  ),
                ),
                const SizedBox(height: AppTokens.space12),

                // 2. Core above-fold element #2: ConnectOrb
                Center(
                  child: ConnectOrb(
                    state: status.state,
                    size: orbSize,
                    probeCompleted: status.probeCompleted,
                    probeTotal: status.probeTotal,
                    semanticStateLabel: presentation.title,
                    onTap: presentation.primaryButtonEnabled
                        ? (isAddSubscriptionPrimaryAction
                            ? () => _openOnboarding(context)
                            : () => _handleOrbTap(
                                  context,
                                  presentation,
                                  status,
                                  effectiveMode,
                                  activeServer,
                                  sub,
                                ))
                        : null,
                    onLongPress: () => _navigateTo(
                      context,
                      AppRoutes.servers,
                      widget.onOpenServers,
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space12),

                // 3. Core above-fold element #3: StatusHeader (click IP toggles Streamer Mode)
                StatusHeader(
                  title: presentation.title,
                  titleColor: presentation.titleColor,
                  subtitleOverride:
                      isVerified ? null : presentation.subtitle,
                  countryCode: isVerified ? activeCountryCode : null,
                  locationName: isVerified ? activeLocation : null,
                  latencyMs: isVerified ? activeLatency : null,
                  exitIp: isVerified ? status.exitIp : null,
                  streamerMode: streamerMode,
                  onToggleStreamerMode: isVerified
                      ? () => unawaited(_toggleStreamerModeSafely())
                      : null,
                  showGeoAttribution: isVerified,
                ),
                if (transportLabel != null)
                  Text(
                    transportLabel,
                    textAlign: TextAlign.center,
                    style: textTheme.labelLarge?.copyWith(
                      color: proxyFailed ? palette.warnText : palette.text,
                    ),
                  ),
                const SizedBox(height: AppTokens.space12),

                // Primary action button matching the canonical FSM matrix
                Center(
                  child: _PrimaryActionButton(
                    key: HomeScreen.primaryActionButtonKey,
                    presentation: presentation,
                    fallbackDisabledLabel: l10n.latencyUnavailable,
                    onPressed: presentation.primaryButtonEnabled
                        ? (isAddSubscriptionPrimaryAction
                            ? () => _openOnboarding(context)
                            : () => _runPrimaryAction(
                                  context,
                                  presentation.primaryButtonAction,
                                  status,
                                  effectiveMode,
                                  activeServer,
                                  sub,
                                ))
                        : null,
                  ),
                ),
                const SizedBox(height: AppTokens.space12),

                // 4. Core above-fold element #4: NodeChip
                Center(
                  child: NodeChip(
                    name: activeServer != null && activeServer.remarks.isNotEmpty
                        ? activeServer.remarks
                        : l10n.homeNoServerSelected,
                    countryCode: activeServer != null
                        ? resolveCountryCode(
                            countryCode: activeServer.geoCountryCode.isNotEmpty
                                ? activeServer.geoCountryCode
                                : activeServer.countryCode,
                            remarks: activeServer.remarks,
                          )
                        : null,
                    latencyMs: activeServer != null && activeServer.latencyMs > 0
                        ? activeServer.latencyMs
                        : activeLatency,
                    isAuto: activeServer?.serverClass ==
                        pb.ServerClass.SERVER_CLASS_POOL,
                    onTap: () => _navigateTo(
                      context,
                      AppRoutes.servers,
                      widget.onOpenServers,
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),

                // Windows mode switcher (VPN | Zapret | Гибрид) under NodeChip
                Center(
                  child: HomeModeSwitcher(
                    key: HomeScreen.modeSwitcherKey,
                    mode: effectiveMode,
                    enabled: status.state !=
                        pb.ConnectionState.CONNECTION_STATE_STOPPING,
                    onChanged: (pb.ConnectionMode nextMode) {
                      unawaited(_setModeSafely(nextMode));
                    },
                  ),
                ),
                const SizedBox(height: AppTokens.space8),

                // 5. Core above-fold element #5: Compact single-line VPN speed
                _CompactVpnSpeedLine(
                  key: HomeScreen.compactSpeedKey,
                  downBytesPerSec: connState.speed.vpnDownBps.toInt(),
                  upBytesPerSec: connState.speed.vpnUpBps.toInt(),
                  isActive: isTunnelActive,
                ),
                if (connState.status.hasWatchdog()) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),

                  // Compact Watchdog hot standby strip (node name or reason)
                  HomeWatchdogStrip(
                    key: HomeScreen.watchdogStandbyKey,
                    onTap: widget.onOpenDiagnostics ??
                        () => showWatchdogDialog(context),
                  ),
                ],

                if (!hasActiveSubscription) ...<Widget>[
                  const SizedBox(height: AppTokens.space16),
                  _AddSubscriptionBanner(
                    key: HomeScreen.addSubscriptionBannerKey,
                    title: l10n.homeNoSubscription,
                    subtitle: l10n.homeAddSubscriptionBannerSubtitle,
                    actionLabel: l10n.actionAddSubscription,
                    onAdd: () => _openOnboarding(context),
                  ),
                ],

                // Critical ReasonCard (Attention / Fault)
                if (presentation.showReasonCard) ...<Widget>[
                  const SizedBox(height: AppTokens.space16),
                  ReasonCard(
                    title: reasonEntry.title,
                    hint: reasonEntry.hint,
                    actionLabel: reasonEntry.action.isNotEmpty
                        ? reasonEntry.action
                        : null,
                    isFault: presentation.isFaultCard,
                    deviceModel:
                        statusReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT
                            ? sub?.hwid.deviceModel
                            : null,
                    deviceOs:
                        statusReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT
                            ? sub?.hwid.deviceOs
                            : null,
                    maskedHwid:
                        statusReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT
                            ? sub?.hwid.maskedHwid
                            : null,
                    onCopyHwid: () {
                      ScaffoldMessenger.of(context).showSnackBar(
                        SnackBar(content: Text(l10n.hwidCopiedNotice)),
                      );
                    },
                    onAction: reasonEntry.action.isNotEmpty
                        ? () => _handleReasonAction(
                              context,
                              statusReason,
                              status,
                              effectiveMode,
                              activeServer,
                              sub,
                            )
                        : null,
                    onDetails: () => _showDetailsDialog(
                      context,
                      reasonEntry,
                      status.detail,
                    ),
                  ),
                ],

                // Non-critical InlineNotice (SUB_FETCH_FAIL, ROLLBACK_APPLIED)
                if (!presentation.showReasonCard &&
                    inlineCode != null &&
                    inlineEntry != null) ...<Widget>[
                  const SizedBox(height: AppTokens.space16),
                  InlineNotice(
                    title: inlineEntry.title,
                    hint: inlineEntry.hint,
                    actionLabel: inlineEntry.action.isNotEmpty
                        ? inlineEntry.action
                        : null,
                    onAction: inlineEntry.action.isNotEmpty
                        ? () => _handleInlineNoticeAction(
                              context,
                              inlineCode,
                              status.detail,
                            )
                        : null,
                    onDismiss: () {
                      if (connInlineCode != null &&
                          inlineCode == connInlineCode) {
                        ref
                            .read(connectionProvider.notifier)
                            .dismissInlineNotice();
                      }
                      if (subInlineCode != null &&
                          inlineCode == subInlineCode) {
                        ref
                            .read(subscriptionProvider.notifier)
                            .dismissInlineNotice();
                      }
                    },
                  ),
                ],

                if (connState.errorMessage != null &&
                    connState.errorMessage!.isNotEmpty &&
                    !presentation.showReasonCard) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  Text(
                    l10n.homeErrorPrefix(connState.errorMessage!),
                    style: textTheme.bodySmall?.copyWith(color: palette.warnText),
                    textAlign: TextAlign.center,
                  ),
                ],

                // --- Below the fold ---
                const SizedBox(height: AppTokens.space24),
                SpeedTilePair(
                  vpnDownBytesPerSec: connState.speed.vpnDownBps.toInt(),
                  vpnUpBytesPerSec: connState.speed.vpnUpBps.toInt(),
                  directDownBytesPerSec: connState.speed.directDownBps.toInt(),
                  directUpBytesPerSec: connState.speed.directUpBps.toInt(),
                  vpnActive: isTunnelActive,
                  vpnSamples: connState.speedHistory.vpnSamples,
                  directSamples: connState.speedHistory.directSamples,
                ),

                if (hasActiveSubscription && sub != null) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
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
                    onRenew: sub.expireButtonLink.isNotEmpty
                        ? () => _openUrl(context, sub.expireButtonLink)
                        : () => SubscriptionSheet.show(
                              context,
                              onOpenUrl: (String u) => _openUrl(context, u),
                            ),
                  ),
                ],

                if (connState.visibleAnnounce != null) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  AnnounceBanner(
                    text: connState.visibleAnnounce!.text,
                    sha256Hash: connState.visibleAnnounce!.sha256Hash,
                    onTap: connState.visibleAnnounce!.url.isNotEmpty
                        ? () =>
                            _openUrl(context, connState.visibleAnnounce!.url)
                        : null,
                    onDismiss: (String hash) {
                      ref
                          .read(connectionProvider.notifier)
                          .dismissAnnounce(hash);
                    },
                  ),
                ],

                const SizedBox(height: AppTokens.space12),
                Row(
                  children: <Widget>[
                    Expanded(
                      child: OutlinedButton.icon(
                        key: HomeScreen.rulesShortcutKey,
                        onPressed: () => _navigateTo(
                          context,
                          AppRoutes.rules,
                          widget.onOpenRules,
                        ),
                        icon: const Icon(Icons.rule_outlined, size: 18),
                        label: Text(l10n.homeShortcutRules),
                      ),
                    ),
                    const SizedBox(width: AppTokens.space12),
                    Expanded(
                      child: OutlinedButton.icon(
                        key: HomeScreen.checkShortcutKey,
                        onPressed: () => _navigateTo(
                          context,
                          AppRoutes.diagnostics,
                          widget.onOpenDiagnostics,
                        ),
                        icon: const Icon(
                          Icons.monitor_heart_outlined,
                          size: 18,
                        ),
                        label: Text(l10n.homeShortcutCheck),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: AppTokens.space16),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _TopProfileRow extends StatelessWidget {
  const _TopProfileRow({
    required this.profileLabel,
    required this.onTapProfile,
    required this.onTapSettings,
  });

  final String profileLabel;
  final VoidCallback onTapProfile;
  final VoidCallback onTapSettings;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Row(
      children: <Widget>[
        Flexible(
          child: Semantics(
            button: true,
            label: profileLabel,
            child: Tooltip(
              message: l10n.homeProfileChipTooltip,
              child: Material(
                key: HomeScreen.profileChipKey,
                color: palette.surface,
                shape: StadiumBorder(
                  side: BorderSide(
                    color: palette.outline,
                    width: AppTokens.outlineWidth,
                  ),
                ),
                child: InkWell(
                  onTap: onTapProfile,
                  customBorder: const StadiumBorder(),
                  hoverColor: palette.surfaceHi,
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
                          Flexible(
                            child: Text(
                              profileLabel,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: textTheme.labelLarge?.copyWith(
                                color: palette.text,
                              ),
                            ),
                          ),
                          const SizedBox(width: AppTokens.space4),
                          Icon(
                            Icons.arrow_drop_down,
                            size: 20,
                            color: palette.textDim,
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
        const Spacer(),
        IconButton(
          key: HomeScreen.settingsButtonKey,
          onPressed: onTapSettings,
          tooltip: l10n.homeSettingsTooltip,
          constraints: const BoxConstraints(
            minWidth: AppTokens.minTouchTarget,
            minHeight: AppTokens.minTouchTarget,
          ),
          icon: Icon(
            Icons.settings_outlined,
            color: palette.textDim,
          ),
        ),
      ],
    );
  }
}

class _PrimaryActionButton extends StatelessWidget {
  const _PrimaryActionButton({
    super.key,
    required this.presentation,
    required this.fallbackDisabledLabel,
    required this.onPressed,
  });

  final HomeStatusPresentation presentation;
  final String fallbackDisabledLabel;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final String label =
        presentation.primaryButtonLabel ?? fallbackDisabledLabel;

    if (!presentation.primaryButtonEnabled) {
      return OutlinedButton(
        onPressed: null,
        child: Text(label),
      );
    }

    switch (presentation.primaryButtonAction) {
      case HomePrimaryActionKind.connect:
        return FilledButton(
          onPressed: onPressed,
          child: Text(label),
        );
      case HomePrimaryActionKind.reasonAction:
      case HomePrimaryActionKind.resetAndRetry:
        return FilledButton(
          onPressed: onPressed,
          style: FilledButton.styleFrom(
            backgroundColor: palette.danger,
            foregroundColor: palette.bg,
          ),
          child: Text(label),
        );
      case HomePrimaryActionKind.cancel:
      case HomePrimaryActionKind.disconnect:
      case HomePrimaryActionKind.none:
        return OutlinedButton(
          onPressed: onPressed,
          child: Text(label),
        );
    }
  }
}

class _CompactVpnSpeedLine extends StatelessWidget {
  const _CompactVpnSpeedLine({
    super.key,
    required this.downBytesPerSec,
    required this.upBytesPerSec,
    required this.isActive,
  });

  final int downBytesPerSec;
  final int upBytesPerSec;
  final bool isActive;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final TextStyle style = AppTokens.tabularFigures(
      (textTheme.bodyMedium ?? const TextStyle()).copyWith(
        color: isActive ? palette.text : palette.textDim,
      ),
    );

    final String downText = formatSpeed(downBytesPerSec, l10n);
    final String upText = formatSpeed(upBytesPerSec, l10n);

    return Semantics(
      label:
          '${l10n.homeVpnSpeedLabel}: ${l10n.speedDownloadLabel} $downText, ${l10n.speedUploadLabel} $upText',
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: <Widget>[
          Flexible(
            child: Text(
              '↓ $downText   ↑ $upText',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.center,
              style: style,
            ),
          ),
        ],
      ),
    );
  }
}

class _AddSubscriptionBanner extends StatelessWidget {
  const _AddSubscriptionBanner({
    super.key,
    required this.title,
    required this.subtitle,
    required this.actionLabel,
    required this.onAdd,
  });

  final String title;
  final String subtitle;
  final String actionLabel;
  final VoidCallback onAdd;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.accent,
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
              children: <Widget>[
                Icon(Icons.add_link, size: 20, color: palette.accent),
                const SizedBox(width: AppTokens.space8),
                Expanded(
                  child: Text(
                    title,
                    style: textTheme.titleMedium?.copyWith(color: palette.text),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space8),
            Text(
              subtitle,
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
            ),
            const SizedBox(height: AppTokens.space12),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                key: HomeScreen.addSubscriptionButtonKey,
                onPressed: onAdd,
                icon: const Icon(Icons.add, size: 18),
                label: Text(actionLabel),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
