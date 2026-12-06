import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../domain/reason_entry.dart';
import '../../../l10n/app_localizations.dart';
import '../../components/components.dart';

/// Primary CTA action semantics mapped from the canonical FSM state matrix.
enum HomePrimaryActionKind {
  connect,
  cancel,
  disconnect,
  resetAndRetry,
  reasonAction,
  none,
}

/// Visual choreography mode rendered by `ConnectOrb` per TDD v3.5 §6.4 & §6.6.
enum HomeOrbVisualKind {
  idle,
  probing,
  starting,
  connectedUnverified,
  connectedVerified,
  applying,
  rollback,
  verifying,
  degraded,
  switching,
  quarantine,
  failover,
  offline,
  suspended,
  attention,
  fault,
  stopping,
}

/// Canonical UI presentation resolved for every [pb.ConnectionState] in
/// `testdata/contracts/fsm_transitions_v3_5.json`.
@immutable
class HomeStatusPresentation {
  const HomeStatusPresentation({
    required this.state,
    required this.title,
    required this.subtitle,
    required this.titleColor,
    required this.orbVisual,
    required this.primaryButtonLabel,
    required this.primaryButtonAction,
    required this.primaryButtonEnabled,
    this.showReasonCard = false,
    this.isFaultCard = false,
    this.hasRedFlash = false,
  });

  final pb.ConnectionState state;
  final String title;
  final String subtitle;
  final Color titleColor;
  final HomeOrbVisualKind orbVisual;
  final String? primaryButtonLabel;
  final HomePrimaryActionKind primaryButtonAction;
  final bool primaryButtonEnabled;
  final bool showReasonCard;
  final bool isFaultCard;
  final bool hasRedFlash;
}

/// Canonical list of all 17 FSM states defined in
/// `testdata/contracts/fsm_transitions_v3_5.json`.
const List<pb.ConnectionState> kCanonicalFsmStates = <pb.ConnectionState>[
  pb.ConnectionState.CONNECTION_STATE_IDLE,
  pb.ConnectionState.CONNECTION_STATE_PROBING,
  pb.ConnectionState.CONNECTION_STATE_STARTING,
  pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
  pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
  pb.ConnectionState.CONNECTION_STATE_APPLYING,
  pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
  pb.ConnectionState.CONNECTION_STATE_VERIFYING,
  pb.ConnectionState.CONNECTION_STATE_DEGRADED,
  pb.ConnectionState.CONNECTION_STATE_SWITCHING,
  pb.ConnectionState.CONNECTION_STATE_QUARANTINE,
  pb.ConnectionState.CONNECTION_STATE_FAILOVER,
  pb.ConnectionState.CONNECTION_STATE_OFFLINE,
  pb.ConnectionState.CONNECTION_STATE_SUSPENDED,
  pb.ConnectionState.CONNECTION_STATE_ATTENTION,
  pb.ConnectionState.CONNECTION_STATE_FAULT,
  pb.ConnectionState.CONNECTION_STATE_STOPPING,
];

/// Converts an ISO 3166-1 alpha-2 country code (e.g. `FI`) into a flag emoji.
String countryCodeToFlag(String? countryCode) {
  if (countryCode == null) {
    return '';
  }
  final String clean = countryCode.trim().toUpperCase();
  if (clean.length != 2) {
    return '';
  }
  final int first = clean.codeUnitAt(0);
  final int second = clean.codeUnitAt(1);
  if (first < 0x41 || first > 0x5A || second < 0x41 || second > 0x5A) {
    return '';
  }
  const int base = 0x1F1E6 - 0x41;
  return String.fromCharCodes(<int>[base + first, base + second]);
}

/// Clamps the provider profile title to `<= maxChars` (25 per TDD v3.5 §6.5.1).
String clampProfileTitle(String? rawTitle, {required String fallback, int maxChars = 25}) {
  final String trimmed = (rawTitle ?? '').trim();
  final String effective = trimmed.isEmpty ? fallback : trimmed;
  final Characters chars = effective.characters;
  if (chars.length <= maxChars) {
    return effective;
  }
  return '${chars.take(maxChars - 1)}…';
}

/// Formats a server label with optional flag emoji (or `[CC]` ASCII prefix
/// for native Windows tray menus) for status subtitles.
String formatServerDisplayLabel(
  pb.ServerSummary server, {
  bool asciiCode = false,
}) {
  final String? code = resolveCountryCode(
    countryCode: server.geoCountryCode.isNotEmpty
        ? server.geoCountryCode
        : server.countryCode,
    remarks: server.remarks,
  );
  final String name = stripFlagEmojis(server.remarks);
  if (asciiCode) {
    if (code != null && name.isNotEmpty) {
      if (name.toUpperCase().startsWith('[$code]') ||
          name.toUpperCase().startsWith('$code ')) {
        return name;
      }
      return '[$code] $name';
    }
    if (name.isNotEmpty) {
      return name;
    }
    return code != null ? '[$code]' : '';
  }
  final String flag = countryCodeToFlag(code);
  if (flag.isNotEmpty && name.isNotEmpty) {
    return '$flag $name';
  }
  return name.isNotEmpty ? name : flag;
}

/// Resolves the canonical TDD v3.5 §6.6 presentation for [status].
///
/// Guarantees:
/// - Every one of the 17 canonical FSM states maps to explicit title, subtitle,
///   `ConnectOrb` choreography, and primary button state.
/// - Transient `Switching`, `Applying`, `Rollback`, and `Verifying` states
///   never produce red/danger styling (`hasRedFlash == false`).
HomeStatusPresentation resolveHomeStatusPresentation({
  required pb.EngineStatus status,
  required AppLocalizations l10n,
  required AppPalette palette,
  required ReasonEntry reasonEntry,
  pb.ServerSummary? activeServer,
  pb.ServerSummary? lastServer,
  bool hasSubscription = true,
  bool streamerMode = false,
}) {
  switch (status.state) {
    case pb.ConnectionState.CONNECTION_STATE_PROBING:
      final String subtitle = status.probeTotal > 0
          ? l10n.failoverProgress(status.probeCompleted, status.probeTotal)
          : l10n.statusProbingSubtitle;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_PROBING,
        title: l10n.statusProbing,
        subtitle: subtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.probing,
        primaryButtonLabel: l10n.actionCancel,
        primaryButtonAction: HomePrimaryActionKind.cancel,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_STARTING:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_STARTING,
        title: l10n.statusConnecting,
        subtitle: l10n.statusStartingSubtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.starting,
        primaryButtonLabel: l10n.actionCancel,
        primaryButtonAction: HomePrimaryActionKind.cancel,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
        title: l10n.statusConnectedUnverified,
        subtitle: l10n.statusCheckingChannel,
        titleColor: palette.accentText,
        orbVisual: HomeOrbVisualKind.connectedUnverified,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        title: l10n.statusVpnOn,
        subtitle: '',
        titleColor: palette.accentText,
        orbVisual: HomeOrbVisualKind.connectedVerified,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_APPLYING,
        title: l10n.statusApplying,
        subtitle: l10n.statusApplyingSubtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.applying,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
        title: l10n.statusRollback,
        subtitle: l10n.statusRollbackSubtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.rollback,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
        title: l10n.statusVerifying,
        subtitle: l10n.statusCheckingChannel,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.verifying,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
        title: l10n.statusDegraded,
        subtitle: l10n.statusDegradedSubtitle,
        titleColor: palette.warnText,
        orbVisual: HomeOrbVisualKind.degraded,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      final String prevLabel;
      if (streamerMode) {
        if (lastServer != null && lastServer.remarks.isNotEmpty) {
          prevLabel = lastServer.remarks;
        } else if (status.previousExitIp.isNotEmpty) {
          prevLabel = maskIpAddress(status.previousExitIp);
        } else {
          prevLabel = '';
        }
      } else {
        prevLabel = status.previousExitIp.isNotEmpty
            ? status.previousExitIp
            : (lastServer != null ? lastServer.remarks : '');
      }
      final String nextLabel = activeServer != null && activeServer.remarks.isNotEmpty
          ? activeServer.remarks
          : status.activeOutboundTag;
      final String subtitle = prevLabel.isNotEmpty &&
              nextLabel.isNotEmpty &&
              prevLabel != nextLabel
          ? l10n.statusSwitchingFromTo(prevLabel, nextLabel)
          : l10n.statusSwitchingSubtitle;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
        title: l10n.statusSwitching,
        subtitle: subtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.switching,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
      final String subtitle = status.probeTotal > 0
          ? l10n.failoverProgress(status.probeCompleted, status.probeTotal)
          : l10n.statusQuarantineSubtitle;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_QUARANTINE,
        title: l10n.statusFailoverSearch,
        subtitle: subtitle,
        titleColor: palette.warnText,
        orbVisual: HomeOrbVisualKind.quarantine,
        primaryButtonLabel: l10n.actionCancel,
        primaryButtonAction: HomePrimaryActionKind.cancel,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
      final String subtitle = status.probeTotal > 0
          ? l10n.failoverProgress(status.probeCompleted, status.probeTotal)
          : l10n.statusQuarantineSubtitle;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_FAILOVER,
        title: l10n.statusFailoverSearch,
        subtitle: subtitle,
        titleColor: palette.warnText,
        orbVisual: HomeOrbVisualKind.failover,
        primaryButtonLabel: l10n.actionCancel,
        primaryButtonAction: HomePrimaryActionKind.cancel,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_OFFLINE,
        title: l10n.statusOffline,
        subtitle: l10n.statusOfflineSubtitle,
        titleColor: palette.textDim,
        orbVisual: HomeOrbVisualKind.offline,
        primaryButtonLabel: l10n.actionDisconnect,
        primaryButtonAction: HomePrimaryActionKind.disconnect,
        primaryButtonEnabled: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_SUSPENDED,
        title: l10n.statusSuspended,
        subtitle: l10n.statusSuspendedSubtitle,
        titleColor: palette.textDim,
        orbVisual: HomeOrbVisualKind.suspended,
        primaryButtonLabel: null,
        primaryButtonAction: HomePrimaryActionKind.none,
        primaryButtonEnabled: false,
      );

    case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      final bool isInlineNotice = reasonEntry.isInlineNotice;
      final String? ctaLabel =
          reasonEntry.action.isNotEmpty ? reasonEntry.action : null;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        title: reasonEntry.title,
        subtitle: reasonEntry.hint,
        titleColor: palette.danger,
        orbVisual: HomeOrbVisualKind.attention,
        primaryButtonLabel: ctaLabel,
        primaryButtonAction: ctaLabel != null
            ? HomePrimaryActionKind.reasonAction
            : HomePrimaryActionKind.none,
        primaryButtonEnabled: ctaLabel != null,
        showReasonCard: !isInlineNotice,
        isFaultCard: false,
        hasRedFlash: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_FAULT:
      final bool isInlineNotice = reasonEntry.isInlineNotice;
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_FAULT,
        title: l10n.statusFault,
        subtitle: l10n.statusFaultSubtitle(reasonEntry.title),
        titleColor: palette.danger,
        orbVisual: HomeOrbVisualKind.fault,
        primaryButtonLabel: l10n.actionRetry,
        primaryButtonAction: HomePrimaryActionKind.resetAndRetry,
        primaryButtonEnabled: true,
        showReasonCard: !isInlineNotice,
        isFaultCard: true,
        hasRedFlash: true,
      );

    case pb.ConnectionState.CONNECTION_STATE_STOPPING:
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_STOPPING,
        title: l10n.statusStopping,
        subtitle: '',
        titleColor: palette.textDim,
        orbVisual: HomeOrbVisualKind.stopping,
        primaryButtonLabel: null,
        primaryButtonAction: HomePrimaryActionKind.none,
        primaryButtonEnabled: false,
      );

    case pb.ConnectionState.CONNECTION_STATE_IDLE:
    case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
    default:
      final pb.ServerSummary? idleServer = lastServer ?? activeServer;
      final String idleSubtitle;
      if (!hasSubscription && idleServer == null) {
        idleSubtitle = l10n.homeNoSubscription;
      } else if (idleServer != null) {
        final String label = formatServerDisplayLabel(idleServer);
        idleSubtitle = label.isNotEmpty ? l10n.homeLastServer(label) : '';
      } else {
        idleSubtitle = '';
      }
      return HomeStatusPresentation(
        state: pb.ConnectionState.CONNECTION_STATE_IDLE,
        title: l10n.statusVpnOff,
        subtitle: idleSubtitle,
        titleColor: palette.text,
        orbVisual: HomeOrbVisualKind.idle,
        primaryButtonLabel: l10n.actionConnect,
        primaryButtonAction: HomePrimaryActionKind.connect,
        primaryButtonEnabled: true,
      );
  }
}
