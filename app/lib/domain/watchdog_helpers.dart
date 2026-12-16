import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import '../data/reasons/reasons_repository.dart';
import '../l10n/app_localizations.dart';
import '../ui/components/country_flag.dart';
import '../ui/components/format_utils.dart';

/// Availability status of Watchdog telemetry on the UI.
enum WatchdogAvailability {
  ready,
  unavailable,
  inactive,
  zapretMode,
  ipcLost,
  unsupportedByDaemon,
}

/// Visual tone for compact Watchdog status indicators.
enum WatchdogTone {
  ready,
  warn,
  neutral,
}

/// Resolved presentation model shared by HomeScreen and CheckScreen.
@immutable
class WatchdogDisplayInfo {
  const WatchdogDisplayInfo({
    required this.availability,
    required this.tone,
    required this.isActive,
    required this.isStandbyReady,
    required this.activityLabel,
    required this.profileLabel,
    required this.thresholdsSourceLabel,
    required this.thresholdsError,
    required this.hasThresholdsError,
    required this.currentNodeLabel,
    required this.standbyLabel,
    required this.stalenessLabel,
    required this.isStandbyExpired,
    required this.quarantineLabel,
    required this.lastAutoSwitchLabel,
    required this.standbyExpiresAtMs,
    required this.standbyUpdatedAtMs,
    required this.showOldDaemonHint,
  });

  final WatchdogAvailability availability;
  final WatchdogTone tone;
  final bool? isActive;
  final bool isStandbyReady;
  final String activityLabel;
  final String profileLabel;
  final String thresholdsSourceLabel;
  final String? thresholdsError;
  final bool hasThresholdsError;
  final String currentNodeLabel;
  final String standbyLabel;
  final String stalenessLabel;
  final bool isStandbyExpired;
  final String quarantineLabel;
  final String lastAutoSwitchLabel;
  final int standbyExpiresAtMs;
  final int standbyUpdatedAtMs;
  final bool showOldDaemonHint;
}

/// Localized timeline entry fields for Watchdog diagnostic events.
@immutable
class WatchdogTimelinePresentation {
  const WatchdogTimelinePresentation({
    required this.title,
    required this.summary,
    required this.reasonLabel,
    required this.isWatchdogEvent,
  });

  final String title;
  final String? summary;
  final String? reasonLabel;
  final bool isWatchdogEvent;
}

final RegExp _opaqueNodeTagRegex = RegExp(r'^node:[0-9a-f]{12}$');
final RegExp _schemeNoSlashesRegex = RegExp(
  r'(?:^|[^a-z0-9])(vless|vmess|trojan|ss|ssr|tuic|hysteria2?|hy2|wireguard|socks5?|https?):',
  caseSensitive: false,
);
final RegExp _uuidRegex = RegExp(
  r'[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}',
  caseSensitive: false,
);
final RegExp _domainRegex = RegExp(
  r'(?:^|[^a-zA-Z0-9-])(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}(?:$|[^a-zA-Z0-9-])',
);
final RegExp _localhostRegex = RegExp(
  r'(?:^|[^a-z0-9-])localhost(?:$|[^a-z0-9-])',
  caseSensitive: false,
);
final RegExp _ipv4CandidateRegex = RegExp(
  r'(?:^|[^0-9.])(\d{1,3}(?:\.\d{1,3}){3})(?:$|[^0-9.])',
);
final RegExp _ipv6FullRegex = RegExp(
  r'(?:^|[^0-9a-f:])([0-9a-f]{1,4}(?::[0-9a-f]{1,4}){7})(?:$|[^0-9a-f:])',
  caseSensitive: false,
);
final RegExp _hostPortRegex = RegExp(
  r'(?:^|[^a-zA-Z0-9:-])[a-zA-Z0-9.\[\]-]+:([0-9]{1,5})(?:$|[/\?#\s\r\n\]])',
);
final RegExp _ipv4TextRegex = RegExp(
  r'(?<![\d.])(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?![\d.])',
);
final RegExp _ipv6TextRegex = RegExp(
  r'(?<![0-9a-fA-F:])(?:'
  r'(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}|'
  r'(?:[0-9a-fA-F]{1,4}:){1,7}:|'
  r'::(?:[0-9a-fA-F]{1,4}:){0,6}[0-9a-fA-F]{1,4}'
  r')(?![0-9a-fA-F:])',
);
final RegExp _reasonCodeSuffixRegex = RegExp(r'\((REASON_CODE_[A-Z0-9_]+)\)$');
final RegExp _parensSuffixRegex = RegExp(r'\(([^()]+)\)$');

/// Returns true if [tag] is an opaque `node:<12hex>` identifier produced by
/// `engine/subscription/ipc_tag.go`.
bool isOpaqueWatchdogNodeTag(String tag) {
  return _opaqueNodeTagRegex.hasMatch(tag.trim());
}

/// Defensive check matching `isSensitiveNodeTag` in Go so raw URIs, IPs,
/// UUIDs, or hostnames are never displayed if unredacted.
bool isSensitiveWatchdogNodeTag(String tag) {
  final String trimmed = tag.trim();
  if (trimmed.isEmpty || isOpaqueWatchdogNodeTag(trimmed)) {
    return false;
  }
  for (final int unit in trimmed.codeUnits) {
    if (unit < 0x20 || unit == 0x7f) {
      return true;
    }
  }
  if (trimmed.contains('://') ||
      trimmed.contains('@') ||
      trimmed.contains('?') ||
      trimmed.contains('&') ||
      trimmed.contains('=') ||
      trimmed.contains(r'\') ||
      trimmed.contains('::')) {
    return true;
  }
  if (_schemeNoSlashesRegex.hasMatch(trimmed) ||
      _uuidRegex.hasMatch(trimmed) ||
      _domainRegex.hasMatch(trimmed) ||
      _localhostRegex.hasMatch(trimmed) ||
      _ipv6FullRegex.hasMatch(trimmed)) {
    return true;
  }
  for (final RegExpMatch match in _ipv4CandidateRegex.allMatches(trimmed)) {
    final String? candidate = match.group(1);
    if (candidate != null && _isValidIpv4(candidate)) {
      return true;
    }
  }
  for (final RegExpMatch match in _hostPortRegex.allMatches(trimmed)) {
    final int? port = int.tryParse(match.group(1) ?? '');
    if (port != null && port >= 1 && port <= 65535) {
      return true;
    }
  }
  return false;
}

bool _isValidIpv4(String value) {
  final List<String> octets = value.split('.');
  if (octets.length != 4) {
    return false;
  }
  for (final String octet in octets) {
    final int? n = int.tryParse(octet);
    if (n == null || n < 0 || n > 255) {
      return false;
    }
  }
  return true;
}

/// Formats a Watchdog node tag without ever unmasking opaque `node:<12hex>` IDs
/// or exposing raw sensitive endpoints.
String formatWatchdogNodeLabel(String rawTag, AppLocalizations l10n) {
  final String trimmed = rawTag.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  if (trimmed == 'unknown') {
    return l10n.watchdogUnknownTarget;
  }
  if (isOpaqueWatchdogNodeTag(trimmed)) {
    return l10n.watchdogHiddenNodeWithId(trimmed);
  }
  if (isSensitiveWatchdogNodeTag(trimmed)) {
    return l10n.watchdogHiddenNode;
  }
  return trimmed;
}

/// Resolves a server entry ID to its display name when available in [servers],
/// preserving redaction if the identifier or remarks contain opaque or
/// sensitive data (such as UUIDs, IPs, domains, or raw URIs).
String resolveWatchdogEntryLabel(
  String entryId,
  List<pb.ServerSummary> servers,
  AppLocalizations l10n,
) {
  final String trimmed = entryId.trim();
  if (trimmed.isEmpty || trimmed == 'unknown') {
    return l10n.watchdogUnknownTarget;
  }
  for (final pb.ServerSummary srv in servers) {
    if (srv.entryId == trimmed && srv.remarks.trim().isNotEmpty) {
      final String cleaned = stripFlagEmojis(srv.remarks).trim();
      final String candidate =
          cleaned.isNotEmpty ? cleaned : srv.remarks.trim();
      if (!isOpaqueWatchdogNodeTag(candidate) &&
          !isSensitiveWatchdogNodeTag(candidate)) {
        return candidate;
      }
      break;
    }
  }
  return formatWatchdogNodeLabel(trimmed, l10n);
}

/// Whether [state] corresponds to Go's `isWatchdogTelemetryState`.
bool isWatchdogTelemetryFsmState(pb.ConnectionState state) {
  return switch (state) {
    pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
    pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
    pb.ConnectionState.CONNECTION_STATE_DEGRADED ||
    pb.ConnectionState.CONNECTION_STATE_APPLYING ||
    pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
    pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
    pb.ConnectionState.CONNECTION_STATE_SWITCHING =>
      true,
    _ => false,
  };
}

/// Whether [state] corresponds to Go's `isStandbyTimelineState`.
bool isWatchdogStandbyEligibleFsmState(pb.ConnectionState state) {
  return switch (state) {
    pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
    pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
    pb.ConnectionState.CONNECTION_STATE_DEGRADED =>
      true,
    _ => false,
  };
}

/// Maps [pb.WatchdogStandbyUnavailableReason] to a localized Russian label.
String formatWatchdogUnavailableReason(
  pb.WatchdogStandbyUnavailableReason reason,
  AppLocalizations l10n,
) {
  return switch (reason) {
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE =>
      l10n.watchdogStandbyReasonInactive,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE =>
      l10n.watchdogStandbyReasonZapretMode,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL =>
      l10n.watchdogStandbyReasonNoPool,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY =>
      l10n.watchdogStandbyReasonUnsupportedStrategy,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE =>
      l10n.watchdogStandbyReasonRoutingUnavailable,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY =>
      l10n.watchdogStandbyReasonNotReady,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED =>
      l10n.watchdogStandbyReasonExpired,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING =>
      l10n.watchdogStandbyReasonOverrideClearing,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED =>
      l10n.watchdogStandbyReasonQuarantined,
    pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET =>
      l10n.watchdogStandbyReasonNoEligibleTarget,
    _ => l10n.watchdogStandbyReasonNotReady,
  };
}

String _formatProfileLabel(
  pb.WatchdogPowerProfile profile,
  AppLocalizations l10n,
) {
  return switch (profile) {
    pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_NORMAL =>
      l10n.settingsWatchdogNormal,
    pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO =>
      l10n.settingsWatchdogEco,
    pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_AUTO =>
      l10n.settingsWatchdogAuto,
    _ => l10n.latencyUnavailable,
  };
}

String _formatThresholdsSourceLabel(
  pb.WatchdogThresholdsSource source,
  AppLocalizations l10n,
) {
  return switch (source) {
    pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_BUILTIN =>
      l10n.watchdogThresholdsBuiltin,
    pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE =>
      l10n.watchdogThresholdsFile,
    pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_ERROR =>
      l10n.watchdogThresholdsError,
    _ => l10n.latencyUnavailable,
  };
}

String _maskIps(String text) {
  if (text.isEmpty) {
    return text;
  }
  final String maskedV6 = text.replaceAllMapped(
    _ipv6TextRegex,
    (Match m) => maskIpAddress(m.group(0)!),
  );
  return maskedV6.replaceAllMapped(
    _ipv4TextRegex,
    (Match m) => maskIpAddress(m.group(0)!),
  );
}

String _formatAge(Duration age, AppLocalizations l10n) {
  final int totalSeconds = age.inSeconds < 0 ? 0 : age.inSeconds;
  if (totalSeconds < 1) {
    return l10n.watchdogStalenessJustNow;
  }
  if (totalSeconds < 60) {
    return l10n.watchdogStalenessSecondsAgo(totalSeconds);
  }
  final int totalMinutes = totalSeconds ~/ 60;
  if (totalMinutes < 60) {
    final int remSeconds = totalSeconds % 60;
    if (remSeconds == 0) {
      return l10n.watchdogStalenessMinutesAgo(totalMinutes);
    }
    return l10n.watchdogStalenessMinutesSecondsAgo(totalMinutes, remSeconds);
  }
  return l10n.watchdogStalenessHoursAgo(totalMinutes ~/ 60);
}

String _formatTimeOfDay(DateTime dt) {
  final String h = dt.hour.toString().padLeft(2, '0');
  final String m = dt.minute.toString().padLeft(2, '0');
  final String s = dt.second.toString().padLeft(2, '0');
  return '$h:$m:$s';
}

/// Computes the effective standby expiry timestamp in Unix ms, or `0` if none.
int resolveStandbyExpiresAtMs(pb.WatchdogStatus wd) {
  final int explicitExpires = wd.standbyExpiresAtUnixMs.toInt();
  if (explicitExpires > 0) {
    return explicitExpires;
  }
  final int updatedAt = wd.standbyUpdatedAtUnixMs.toInt();
  final int ttlMs = wd.standbyTtlMs.toInt();
  if (updatedAt > 0 && ttlMs > 0) {
    return updatedAt + ttlMs;
  }
  return 0;
}

/// Resolves complete Watchdog & hot standby telemetry for UI display.
///
/// Guarantees no false readiness on IPC loss, disconnect, Zapret mode, old
/// daemons without `EngineStatus.watchdog`, or expired standby TTLs.
WatchdogDisplayInfo resolveWatchdogDisplay({
  required pb.EngineStatus status,
  required pb.ConnectionMode effectiveMode,
  required bool isIpcLost,
  required bool hasStatusSnapshot,
  required DateTime now,
  required AppLocalizations l10n,
  required ReasonsRepository reasonsRepo,
  required List<pb.ServerSummary> servers,
  bool streamerMode = false,
  bool expiredByTimer = false,
}) {
  final String unavailable = l10n.latencyUnavailable;
  final pb.ConnectionState connState = safeConnectionState(status.state);
  final pb.ConnectionMode statusMode = safeConnectionMode(status.mode);

  if (isIpcLost) {
    return WatchdogDisplayInfo(
      availability: WatchdogAvailability.ipcLost,
      tone: WatchdogTone.warn,
      isActive: false,
      isStandbyReady: false,
      activityLabel: l10n.watchdogStatusIpcLost,
      profileLabel: unavailable,
      thresholdsSourceLabel: unavailable,
      thresholdsError: null,
      hasThresholdsError: false,
      currentNodeLabel: unavailable,
      standbyLabel: l10n.watchdogStatusIpcLost,
      stalenessLabel: unavailable,
      isStandbyExpired: false,
      quarantineLabel: unavailable,
      lastAutoSwitchLabel: unavailable,
      standbyExpiresAtMs: 0,
      standbyUpdatedAtMs: 0,
      showOldDaemonHint: false,
    );
  }

  if (effectiveMode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET ||
      statusMode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET) {
    return WatchdogDisplayInfo(
      availability: WatchdogAvailability.zapretMode,
      tone: WatchdogTone.neutral,
      isActive: false,
      isStandbyReady: false,
      activityLabel: l10n.watchdogStatusInactive,
      profileLabel: unavailable,
      thresholdsSourceLabel: unavailable,
      thresholdsError: null,
      hasThresholdsError: false,
      currentNodeLabel: unavailable,
      standbyLabel: l10n.watchdogStandbyReasonZapretMode,
      stalenessLabel: unavailable,
      isStandbyExpired: false,
      quarantineLabel: unavailable,
      lastAutoSwitchLabel: unavailable,
      standbyExpiresAtMs: 0,
      standbyUpdatedAtMs: 0,
      showOldDaemonHint: false,
    );
  }

  final bool telemetryFsm = isWatchdogTelemetryFsmState(connState);
  if (!status.hasWatchdog()) {
    final bool isOldDaemon = hasStatusSnapshot || telemetryFsm;
    return WatchdogDisplayInfo(
      availability: isOldDaemon
          ? WatchdogAvailability.unsupportedByDaemon
          : WatchdogAvailability.inactive,
      tone: isOldDaemon ? WatchdogTone.warn : WatchdogTone.neutral,
      isActive: isOldDaemon ? null : false,
      isStandbyReady: false,
      activityLabel: isOldDaemon
          ? l10n.watchdogStatusOldDaemon
          : l10n.watchdogStatusInactive,
      profileLabel: unavailable,
      thresholdsSourceLabel: unavailable,
      thresholdsError: null,
      hasThresholdsError: false,
      currentNodeLabel: unavailable,
      standbyLabel: isOldDaemon
          ? l10n.watchdogStatusOldDaemon
          : l10n.watchdogStandbyReasonInactive,
      stalenessLabel: unavailable,
      isStandbyExpired: false,
      quarantineLabel: unavailable,
      lastAutoSwitchLabel: unavailable,
      standbyExpiresAtMs: 0,
      standbyUpdatedAtMs: 0,
      showOldDaemonHint: isOldDaemon,
    );
  }

  final pb.WatchdogStatus wd = status.watchdog;
  final bool standbyEligibleFsm = isWatchdogStandbyEligibleFsmState(connState);
  final bool effectiveActive = wd.active && telemetryFsm;

  final int nowMs = now.millisecondsSinceEpoch;
  final int updatedAtMs = wd.standbyUpdatedAtUnixMs.toInt();
  final int ttlMs = wd.standbyTtlMs.toInt();
  final int expiresAtMs = resolveStandbyExpiresAtMs(wd);
  final bool isTtlExpired =
      expiresAtMs > 0 && (expiredByTimer || nowMs >= expiresAtMs);

  final String rawCurrentTag = wd.currentNodeTag.trim();
  final String rawStandbyTag = wd.standbyNodeTag.trim();
  final String currentNodeLabel =
      effectiveActive && rawCurrentTag.isNotEmpty
          ? formatWatchdogNodeLabel(rawCurrentTag, l10n)
          : unavailable;

  final bool isStandbyReady = effectiveActive &&
      standbyEligibleFsm &&
      rawStandbyTag.isNotEmpty &&
      wd.standbyUnavailableReason ==
          pb.WatchdogStandbyUnavailableReason
              .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED &&
      rawStandbyTag != rawCurrentTag &&
      expiresAtMs > 0 &&
      !isTtlExpired;

  late final WatchdogAvailability availability;
  late final WatchdogTone tone;
  late final String standbyLabel;

  if (isStandbyReady) {
    availability = WatchdogAvailability.ready;
    tone = WatchdogTone.ready;
    standbyLabel = formatWatchdogNodeLabel(rawStandbyTag, l10n);
  } else {
    final pb.WatchdogStandbyUnavailableReason effectiveReason;
    if (!telemetryFsm) {
      effectiveReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE;
    } else if (!standbyEligibleFsm) {
      effectiveReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY;
    } else if (rawStandbyTag.isNotEmpty && isTtlExpired) {
      effectiveReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED;
    } else if (wd.standbyUnavailableReason !=
        pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED) {
      effectiveReason = wd.standbyUnavailableReason;
    } else if (effectiveActive) {
      effectiveReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY;
    } else {
      effectiveReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE;
    }

    availability = effectiveReason ==
            pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE
        ? WatchdogAvailability.inactive
        : WatchdogAvailability.unavailable;
    tone = switch (effectiveReason) {
      pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED ||
      pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED ||
      pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET ||
      pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE ||
      pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY =>
        WatchdogTone.warn,
      _ => WatchdogTone.neutral,
    };
    standbyLabel = formatWatchdogUnavailableReason(effectiveReason, l10n);
  }

  final String rawThresholdsErr = wd.thresholdsError.trim();
  final String? thresholdsError = rawThresholdsErr.isEmpty
      ? null
      : (streamerMode ? _maskIps(rawThresholdsErr) : rawThresholdsErr);
  final bool hasThresholdsError = thresholdsError != null ||
      wd.thresholdsSource ==
          pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_ERROR;

  final bool showStaleness =
      effectiveActive && standbyEligibleFsm && updatedAtMs > 0;
  final String stalenessLabel;
  if (showStaleness) {
    final Duration age = now.difference(
      DateTime.fromMillisecondsSinceEpoch(updatedAtMs),
    );
    final String ageText = _formatAge(age, l10n);
    if (isTtlExpired ||
        wd.standbyUnavailableReason ==
            pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED) {
      stalenessLabel = l10n.watchdogStalenessExpired(ageText);
    } else if (ttlMs > 0) {
      final int ttlSec = (ttlMs / 1000).round();
      stalenessLabel = l10n.watchdogStalenessWithTtl(
        ageText,
        l10n.watchdogTtlSeconds(ttlSec < 1 ? 1 : ttlSec),
      );
    } else {
      stalenessLabel = ageText;
    }
  } else {
    stalenessLabel = unavailable;
  }

  final String quarantineLabel = telemetryFsm
      ? l10n.watchdogQuarantineCount(wd.quarantinedNodesCount)
      : unavailable;

  final String lastAutoSwitchLabel = _formatLastAutoSwitch(
    wd: wd,
    connState: connState,
    telemetryFsm: telemetryFsm,
    l10n: l10n,
    reasonsRepo: reasonsRepo,
    servers: servers,
  );

  return WatchdogDisplayInfo(
    availability: availability,
    tone: tone,
    isActive: effectiveActive,
    isStandbyReady: isStandbyReady,
    activityLabel: effectiveActive
        ? l10n.watchdogStatusActive
        : l10n.watchdogStatusInactive,
    profileLabel: effectiveActive
        ? _formatProfileLabel(wd.effectiveProfile, l10n)
        : unavailable,
    thresholdsSourceLabel: effectiveActive
        ? _formatThresholdsSourceLabel(wd.thresholdsSource, l10n)
        : unavailable,
    thresholdsError: effectiveActive ? thresholdsError : null,
    hasThresholdsError: effectiveActive && hasThresholdsError,
    currentNodeLabel: currentNodeLabel,
    standbyLabel: standbyLabel,
    stalenessLabel: stalenessLabel,
    isStandbyExpired: showStaleness && isTtlExpired,
    quarantineLabel: quarantineLabel,
    lastAutoSwitchLabel: lastAutoSwitchLabel,
    standbyExpiresAtMs: isStandbyReady ? expiresAtMs : 0,
    standbyUpdatedAtMs: updatedAtMs,
    showOldDaemonHint: false,
  );
}

String _formatLastAutoSwitch({
  required pb.WatchdogStatus wd,
  required pb.ConnectionState connState,
  required bool telemetryFsm,
  required AppLocalizations l10n,
  required ReasonsRepository reasonsRepo,
  required List<pb.ServerSummary> servers,
}) {
  final bool canShowAutoSwitch = telemetryFsm ||
      connState == pb.ConnectionState.CONNECTION_STATE_FAILOVER ||
      connState == pb.ConnectionState.CONNECTION_STATE_QUARANTINE;
  if (!canShowAutoSwitch) {
    return l10n.watchdogAutoSwitchNone;
  }
  if (!wd.hasLastAutoSwitch()) {
    return l10n.watchdogAutoSwitchNone;
  }
  final pb.WatchdogAutoSwitch sw = wd.lastAutoSwitch;
  final bool hasAnyField = sw.switchedAtUnixMs > 0 ||
      sw.kind != pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED ||
      sw.fromNodeTag.isNotEmpty ||
      sw.toNodeTag.isNotEmpty ||
      sw.fromEntryId.isNotEmpty ||
      sw.toEntryId.isNotEmpty;
  if (!hasAnyField) {
    return l10n.watchdogAutoSwitchNone;
  }

  final String switchText;
  if (sw.kind == pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_ENTRY ||
      (sw.kind ==
              pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED &&
          (sw.fromEntryId.isNotEmpty || sw.toEntryId.isNotEmpty) &&
          sw.fromNodeTag.isEmpty &&
          sw.toNodeTag.isEmpty)) {
    final String fromLabel =
        resolveWatchdogEntryLabel(sw.fromEntryId, servers, l10n);
    final String toLabel =
        resolveWatchdogEntryLabel(sw.toEntryId, servers, l10n);
    switchText = l10n.watchdogAutoSwitchEntry(fromLabel, toLabel);
  } else if (sw.kind ==
          pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_NODE ||
      sw.fromNodeTag.isNotEmpty ||
      sw.toNodeTag.isNotEmpty) {
    final String fromLabel = sw.fromNodeTag.trim().isEmpty
        ? l10n.watchdogUnknownTarget
        : formatWatchdogNodeLabel(sw.fromNodeTag, l10n);
    final String toLabel = sw.toNodeTag.trim().isEmpty
        ? l10n.watchdogUnknownTarget
        : formatWatchdogNodeLabel(sw.toNodeTag, l10n);
    switchText = l10n.watchdogAutoSwitchNode(fromLabel, toLabel);
  } else {
    switchText = l10n.watchdogAutoSwitchTarget(
      l10n.watchdogUnknownTarget,
      l10n.watchdogUnknownTarget,
    );
  }

  final pb.ReasonCode reason = safeReasonCode(sw.reasonCode);
  final String withReason = reason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
      ? '$switchText (${reasonsRepo.resolve(reason).title})'
      : switchText;

  final int switchedAtMs = sw.switchedAtUnixMs.toInt();
  if (switchedAtMs > 0) {
    final String timeStr = _formatTimeOfDay(
      DateTime.fromMillisecondsSinceEpoch(switchedAtMs),
    );
    return l10n.watchdogAutoSwitchWithTime(withReason, timeStr);
  }
  return withReason;
}

pb.ReasonCode? _parseReasonCodeByName(String rawName) {
  for (final pb.ReasonCode code in pb.ReasonCode.values) {
    if (code.name == rawName) {
      return code;
    }
  }
  return null;
}

pb.WatchdogStandbyUnavailableReason? _parseStandbyLossReasonLabel(String raw) {
  return switch (raw.trim().toLowerCase()) {
    'inactive' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
    'zapret mode' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
    'no pool' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL,
    'unsupported strategy' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY,
    'routing unavailable' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE,
    'not ready' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY,
    'expired' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED,
    'override clearing' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING,
    'quarantined' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED,
    'no eligible target' => pb.WatchdogStandbyUnavailableReason
        .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET,
    _ => null,
  };
}

(String, String?) _extractReasonSuffix({
  required String text,
  required pb.ReasonCode entryReasonCode,
  required ReasonsRepository reasonsRepo,
}) {
  final RegExpMatch? match = _reasonCodeSuffixRegex.firstMatch(text);
  if (match == null) {
    return (text, null);
  }
  final String body = text.substring(0, match.start).trimRight();
  final pb.ReasonCode? parsed = _parseReasonCodeByName(match.group(1)!);
  if (parsed == null || parsed == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
    return (body, null);
  }
  final String title = reasonsRepo.resolve(parsed).title;
  if (entryReasonCode == parsed) {
    return (body, null);
  }
  return (body, title);
}

(String, String)? _splitArrowTargets(String raw) {
  final int idx = raw.indexOf(' -> ');
  if (idx < 0) {
    return null;
  }
  return (raw.substring(0, idx).trim(), raw.substring(idx + 4).trim());
}

/// Localizes Watchdog diagnostic timeline events emitted by `88d7349` without
/// unmasking hidden `node:<12hex>` tags or leaking raw `REASON_CODE_*` enums.
WatchdogTimelinePresentation localizeWatchdogTimelineEntry({
  required pb.TimelineEntry entry,
  required String defaultTitle,
  required AppLocalizations l10n,
  required ReasonsRepository reasonsRepo,
  required List<pb.ServerSummary> servers,
  bool streamerMode = false,
}) {
  final pb.ReasonCode entryReason = safeReasonCode(entry.reasonCode);
  final String? baseReasonLabel =
      entryReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
          ? reasonsRepo.resolve(entryReason).title
          : null;
  final String summary = entry.summary.trim();
  if (summary.isEmpty) {
    return WatchdogTimelinePresentation(
      title: defaultTitle,
      summary: null,
      reasonLabel: baseReasonLabel,
      isWatchdogEvent: false,
    );
  }

  final bool isSameStateDiagnostic = entry.transitionId.isEmpty &&
      safeConnectionState(entry.fromState) == safeConnectionState(entry.toState);

  const String readyPrefix = 'watchdog standby ready: ';
  if (summary.startsWith(readyPrefix)) {
    final String nodeRaw = summary.substring(readyPrefix.length).trim();
    final String nodeLabel = formatWatchdogNodeLabel(nodeRaw, l10n);
    return WatchdogTimelinePresentation(
      title: isSameStateDiagnostic
          ? l10n.watchdogTimelineStandbyReadyTitle
          : defaultTitle,
      summary: l10n.watchdogTimelineStandbyReadySummary(
        nodeLabel.isEmpty ? l10n.watchdogUnknownTarget : nodeLabel,
      ),
      reasonLabel: baseReasonLabel,
      isWatchdogEvent: true,
    );
  }

  const String changedPrefix = 'watchdog standby changed: ';
  if (summary.startsWith(changedPrefix)) {
    final (String, String)? pair =
        _splitArrowTargets(summary.substring(changedPrefix.length));
    if (pair != null) {
      final String fromLabel = formatWatchdogNodeLabel(pair.$1, l10n);
      final String toLabel = formatWatchdogNodeLabel(pair.$2, l10n);
      return WatchdogTimelinePresentation(
        title: isSameStateDiagnostic
            ? l10n.watchdogTimelineStandbyChangedTitle
            : defaultTitle,
        summary: l10n.watchdogTimelineStandbyChangedSummary(
          fromLabel.isEmpty ? l10n.watchdogUnknownTarget : fromLabel,
          toLabel.isEmpty ? l10n.watchdogUnknownTarget : toLabel,
        ),
        reasonLabel: baseReasonLabel,
        isWatchdogEvent: true,
      );
    }
  }

  const String lostPrefix = 'watchdog standby lost: ';
  if (summary.startsWith(lostPrefix)) {
    String rest = summary.substring(lostPrefix.length).trim();
    String? localizedLossReason;
    final RegExpMatch? reasonMatch = _parensSuffixRegex.firstMatch(rest);
    if (reasonMatch != null) {
      final String rawReason = reasonMatch.group(1)!.trim();
      rest = rest.substring(0, reasonMatch.start).trimRight();
      final pb.WatchdogStandbyUnavailableReason? mapped =
          _parseStandbyLossReasonLabel(rawReason);
      localizedLossReason = mapped != null
          ? formatWatchdogUnavailableReason(mapped, l10n)
          : rawReason;
    }
    final String nodeLabel = formatWatchdogNodeLabel(rest, l10n);
    final String effectiveNode =
        nodeLabel.isEmpty ? l10n.watchdogUnknownTarget : nodeLabel;
    return WatchdogTimelinePresentation(
      title: isSameStateDiagnostic
          ? l10n.watchdogTimelineStandbyLostTitle
          : defaultTitle,
      summary: localizedLossReason != null && localizedLossReason.isNotEmpty
          ? l10n.watchdogTimelineStandbyLostWithReasonSummary(
              effectiveNode,
              localizedLossReason,
            )
          : l10n.watchdogTimelineStandbyLostSummary(effectiveNode),
      reasonLabel: baseReasonLabel,
      isWatchdogEvent: true,
    );
  }

  const String autoNodePrefix = 'watchdog auto-switched node: ';
  if (summary.startsWith(autoNodePrefix)) {
    final (String body, String? parsedReason) = _extractReasonSuffix(
      text: summary.substring(autoNodePrefix.length).trim(),
      entryReasonCode: entryReason,
      reasonsRepo: reasonsRepo,
    );
    final (String, String)? pair = _splitArrowTargets(body);
    if (pair != null) {
      final String fromLabel = formatWatchdogNodeLabel(pair.$1, l10n);
      final String toLabel = formatWatchdogNodeLabel(pair.$2, l10n);
      return WatchdogTimelinePresentation(
        title: isSameStateDiagnostic
            ? l10n.watchdogTimelineAutoSwitchNodeTitle
            : defaultTitle,
        summary: l10n.watchdogTimelineAutoSwitchNodeSummary(
          fromLabel.isEmpty ? l10n.watchdogUnknownTarget : fromLabel,
          toLabel.isEmpty ? l10n.watchdogUnknownTarget : toLabel,
        ),
        reasonLabel: baseReasonLabel ?? parsedReason,
        isWatchdogEvent: true,
      );
    }
  }

  const String autoServerPrefix = 'watchdog auto-switched server: ';
  if (summary.startsWith(autoServerPrefix)) {
    final (String body, String? parsedReason) = _extractReasonSuffix(
      text: summary.substring(autoServerPrefix.length).trim(),
      entryReasonCode: entryReason,
      reasonsRepo: reasonsRepo,
    );
    final (String, String)? pair = _splitArrowTargets(body);
    if (pair != null) {
      final String fromLabel =
          resolveWatchdogEntryLabel(pair.$1, servers, l10n);
      final String toLabel =
          resolveWatchdogEntryLabel(pair.$2, servers, l10n);
      return WatchdogTimelinePresentation(
        title: isSameStateDiagnostic
            ? l10n.watchdogTimelineAutoSwitchServerTitle
            : defaultTitle,
        summary: l10n.watchdogTimelineAutoSwitchServerSummary(
          fromLabel,
          toLabel,
        ),
        reasonLabel: baseReasonLabel ?? parsedReason,
        isWatchdogEvent: true,
      );
    }
  }

  if (summary == 'watchdog confirmed network down') {
    return WatchdogTimelinePresentation(
      title: isSameStateDiagnostic
          ? l10n.watchdogTimelineNetworkDownTitle
          : defaultTitle,
      summary: l10n.watchdogTimelineNetworkDownSummary,
      reasonLabel: baseReasonLabel,
      isWatchdogEvent: true,
    );
  }

  const String startFailedPrefix = 'watchdog start failed: ';
  if (summary.startsWith(startFailedPrefix)) {
    final String rawDetail =
        summary.substring(startFailedPrefix.length).trim();
    final String safeDetail = streamerMode ? _maskIps(rawDetail) : rawDetail;
    return WatchdogTimelinePresentation(
      title: isSameStateDiagnostic
          ? l10n.watchdogTimelineStartFailedTitle
          : defaultTitle,
      summary: l10n.watchdogTimelineStartFailedSummary(
        safeDetail.isEmpty ? l10n.watchdogUnknownTarget : safeDetail,
      ),
      reasonLabel: baseReasonLabel,
      isWatchdogEvent: true,
    );
  }

  return WatchdogTimelinePresentation(
    title: defaultTitle,
    summary: streamerMode ? _maskIps(summary) : summary,
    reasonLabel: baseReasonLabel,
    isWatchdogEvent: false,
  );
}
