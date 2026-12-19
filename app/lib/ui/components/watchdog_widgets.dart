import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/theme/tokens.dart';
import '../../data/engine_client/engine_client.dart';
import '../../data/reasons/reasons_repository.dart';
import '../../domain/watchdog_helpers.dart';
import '../../l10n/app_localizations.dart';
import '../../state/providers.dart';
import 'section_card.dart';

part 'watchdog_zapret.dart';

pb.ConnectionMode _resolveEffectiveMode(
  pb.EngineStatus status,
  pb.ConnectionMode settingsMode,
) {
  final pb.ConnectionState safeState = safeConnectionState(status.state);
  final bool isActiveOrRollbackSession =
      safeState != pb.ConnectionState.CONNECTION_STATE_IDLE &&
          safeState != pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED &&
          safeState != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
          safeState != pb.ConnectionState.CONNECTION_STATE_FAULT;
  final pb.ConnectionMode statusMode = safeConnectionMode(status.mode);
  if (isActiveOrRollbackSession &&
      statusMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
    return statusMode;
  }
  final pb.ConnectionMode safeSettings = safeConnectionMode(settingsMode);
  if (safeSettings != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
    return safeSettings;
  }
  return statusMode;
}

/// Compact Home strip surfacing Watchdog hot standby node name or reason.
class HomeWatchdogStrip extends ConsumerStatefulWidget {
  const HomeWatchdogStrip({
    super.key,
    this.onTap,
  });

  final VoidCallback? onTap;

  @override
  ConsumerState<HomeWatchdogStrip> createState() => _HomeWatchdogStripState();
}

class _HomeWatchdogStripState extends ConsumerState<HomeWatchdogStrip>
    with _ZapretExpiry {
  Timer? _expiryTimer;
  String _timerSignature = '';
  bool _expiredByTimer = false;

  @override
  void dispose() {
    _expiryTimer?.cancel();
    super.dispose();
  }

  void _syncExpiryTimer({
    required pb.EngineStatus status,
    required pb.ConnectionMode effectiveMode,
    required bool isIpcLost,
    required DateTime now,
  }) {
    final pb.WatchdogStatus wd = status.watchdog;
    final int expiresAtMs =
        status.hasWatchdog() ? resolveStandbyExpiresAtMs(wd) : 0;
    final String signature = isIpcLost || !status.hasWatchdog()
        ? ''
        : '${status.state.value}:${effectiveMode.value}:${wd.active}:'
            '${wd.standbyNodeTag}:${wd.standbyUpdatedAtUnixMs}:'
            '$expiresAtMs:${wd.standbyUnavailableReason.value}';

    if (signature == _timerSignature) {
      return;
    }
    _timerSignature = signature;
    _expiryTimer?.cancel();
    _expiryTimer = null;
    _expiredByTimer = false;

    if (signature.isEmpty ||
        !wd.active ||
        wd.standbyNodeTag.trim().isEmpty ||
        expiresAtMs <= 0) {
      return;
    }
    final int remainingMs = expiresAtMs - now.millisecondsSinceEpoch;
    if (remainingMs <= 0) {
      _expiredByTimer = true;
      return;
    }
    _expiryTimer = Timer(Duration(milliseconds: remainingMs + 1), () {
      if (mounted) {
        setState(() {
          _expiredByTimer = true;
        });
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final ReasonsRepository reasonsRepo = ref.watch(reasonsRepositoryProvider);
    final ConnectionViewState connState = ref.watch(connectionProvider);
    final pb.ConnectionMode settingsMode = ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.defaultMode),
    );
    final List<pb.ServerSummary> servers = ref.watch(
      serversProvider.select((ServersState s) => s.servers),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);
    final DateTime Function() clock = ref.watch(clockProvider);
    final DateTime now = clock();

    final pb.ConnectionMode effectiveMode = _resolveEffectiveMode(
      connState.status,
      settingsMode,
    );

    _syncExpiryTimer(
      status: connState.status,
      effectiveMode: effectiveMode,
      isIpcLost: connState.isIpcLost,
      now: now,
    );

    final WatchdogDisplayInfo info = resolveWatchdogDisplay(
      status: connState.status,
      effectiveMode: effectiveMode,
      isIpcLost: connState.isIpcLost,
      hasStatusSnapshot: connState.hasStatusSnapshot,
      now: now,
      l10n: l10n,
      reasonsRepo: reasonsRepo,
      servers: servers,
      streamerMode: streamerMode,
      expiredByTimer: _expiredByTimer,
    );

    final zap = watchZapret(connState, effectiveMode, now, l10n);
    final hybrid = effectiveMode == pb.ConnectionMode.CONNECTION_MODE_HYBRID;
    final summary = zap == null ? info.standbyLabel : zap.summary;
    final tone = zap == null
        ? info.tone
        : hybrid && info.tone != zap.tone
            ? WatchdogTone.warn
            : zap.tone;
    final Color borderColor;
    final Color iconColor;
    final Color valueColor;
    final IconData icon;
    switch (tone) {
      case WatchdogTone.ready:
        borderColor = palette.accent;
        iconColor = palette.accent;
        valueColor = palette.accentText;
        icon = Icons.bolt_rounded;
        break;
      case WatchdogTone.warn:
        borderColor = palette.warn;
        iconColor = palette.warn;
        valueColor = palette.warnText;
        icon = info.availability == WatchdogAvailability.ipcLost
            ? Icons.link_off_rounded
            : Icons.warning_amber_rounded;
        break;
      case WatchdogTone.neutral:
        borderColor = palette.outline;
        iconColor = palette.textDim;
        valueColor = palette.textDim;
        icon = Icons.shield_outlined;
        break;
    }

    final lines = hybrid && zap != null
        ? [
            '${l10n.modeVpn}: ${info.standbyLabel}',
            '${l10n.modeZapret}: $summary'
          ]
        : [summary];
    final String semanticText =
        '${l10n.watchdogStandbyLabel}: ${lines.join(', ')}';

    return Semantics(
      button: widget.onTap != null,
      label: semanticText,
      child: Tooltip(
        message: semanticText,
        child: Material(
          color: palette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(AppTokens.radiusCard),
            side: BorderSide(
              color: borderColor,
              width: AppTokens.outlineWidth,
            ),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: widget.onTap,
            borderRadius: BorderRadius.circular(AppTokens.radiusCard),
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
                child: LayoutBuilder(
                  builder: (BuildContext context, BoxConstraints constraints) {
                    final bool ultraNarrow = constraints.maxWidth < 260;
                    final Widget labelWidget = Text(
                      l10n.watchdogStandbyLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: textTheme.labelMedium?.copyWith(
                        color: palette.textDim,
                      ),
                    );
                    final Widget valueWidget = Column(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        for (final line in lines)
                          Text(
                            line,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            textAlign: TextAlign.end,
                            style: AppTokens.tabularFigures(
                              (textTheme.labelLarge ?? const TextStyle())
                                  .copyWith(
                                color: valueColor,
                              ),
                            ),
                          )
                      ],
                    );
                    return Row(
                      children: <Widget>[
                        Icon(icon, size: 16, color: iconColor),
                        const SizedBox(width: AppTokens.space8),
                        if (ultraNarrow)
                          Flexible(fit: FlexFit.loose, child: labelWidget)
                        else
                          labelWidget,
                        const SizedBox(width: AppTokens.space8),
                        Expanded(child: valueWidget),
                        if (widget.onTap != null) ...<Widget>[
                          const SizedBox(width: AppTokens.space4),
                          Icon(
                            Icons.chevron_right,
                            size: 18,
                            color: palette.textDim,
                          ),
                        ],
                      ],
                    );
                  },
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

Future<void> showWatchdogDialog(BuildContext context) => showDialog<void>(
      context: context,
      builder: (context) => Dialog(
        insetPadding: const EdgeInsets.all(AppTokens.space16),
        constraints:
            const BoxConstraints(maxWidth: AppTokens.wideSplitPanelWidth * 1.5),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Flexible(
              child: SingleChildScrollView(child: WatchdogStatusCard())),
          TextButton(
              onPressed: () => Navigator.pop(context),
              child: Text(AppLocalizations.of(context).actionClose)),
        ]),
      ),
    );

/// Detailed Watchdog telemetry card displayed in the Diagnostics tab.
class WatchdogStatusCard extends ConsumerStatefulWidget {
  const WatchdogStatusCard({super.key});

  @override
  ConsumerState<WatchdogStatusCard> createState() => _WatchdogStatusCardState();
}

class _WatchdogStatusCardState extends ConsumerState<WatchdogStatusCard>
    with _ZapretExpiry {
  Timer? _tickerTimer;
  Timer? _expiryTimer;
  String _expirySignature = '';
  bool _expiredByTimer = false;
  bool _tickerActive = false;

  @override
  void dispose() {
    _tickerTimer?.cancel();
    _expiryTimer?.cancel();
    super.dispose();
  }

  void _syncTimers({
    required pb.EngineStatus status,
    required pb.ConnectionMode effectiveMode,
    required bool isIpcLost,
    required DateTime now,
  }) {
    final pb.WatchdogStatus wd = status.watchdog;
    final bool needsTicker = !isIpcLost &&
        status.hasWatchdog() &&
        wd.active &&
        isWatchdogStandbyEligibleFsmState(safeConnectionState(status.state)) &&
        wd.standbyUpdatedAtUnixMs > 0;

    if (needsTicker && !_tickerActive) {
      _tickerActive = true;
      _tickerTimer = Timer.periodic(const Duration(seconds: 1), (_) {
        if (mounted) {
          setState(() {});
        }
      });
    } else if (!needsTicker && _tickerActive) {
      _tickerActive = false;
      _tickerTimer?.cancel();
      _tickerTimer = null;
    }

    final int expiresAtMs =
        status.hasWatchdog() ? resolveStandbyExpiresAtMs(wd) : 0;
    final String signature = isIpcLost || !status.hasWatchdog()
        ? ''
        : '${status.state.value}:${effectiveMode.value}:${wd.active}:'
            '${wd.standbyNodeTag}:${wd.standbyUpdatedAtUnixMs}:'
            '$expiresAtMs:${wd.standbyUnavailableReason.value}';
    if (signature == _expirySignature) {
      return;
    }
    _expirySignature = signature;
    _expiryTimer?.cancel();
    _expiryTimer = null;
    _expiredByTimer = false;

    if (signature.isEmpty ||
        !wd.active ||
        wd.standbyNodeTag.trim().isEmpty ||
        expiresAtMs <= 0) {
      return;
    }
    final int remainingMs = expiresAtMs - now.millisecondsSinceEpoch;
    if (remainingMs <= 0) {
      _expiredByTimer = true;
      return;
    }
    _expiryTimer = Timer(Duration(milliseconds: remainingMs + 1), () {
      if (mounted) {
        setState(() {
          _expiredByTimer = true;
        });
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final ReasonsRepository reasonsRepo = ref.watch(reasonsRepositoryProvider);
    final ConnectionViewState connState = ref.watch(connectionProvider);
    final pb.ConnectionMode settingsMode = ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.defaultMode),
    );
    final List<pb.ServerSummary> servers = ref.watch(
      serversProvider.select((ServersState s) => s.servers),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);
    final DateTime Function() clock = ref.watch(clockProvider);
    final DateTime now = clock();

    final pb.ConnectionMode effectiveMode = _resolveEffectiveMode(
      connState.status,
      settingsMode,
    );

    _syncTimers(
      status: connState.status,
      effectiveMode: effectiveMode,
      isIpcLost: connState.isIpcLost,
      now: now,
    );

    final WatchdogDisplayInfo info = resolveWatchdogDisplay(
      status: connState.status,
      effectiveMode: effectiveMode,
      isIpcLost: connState.isIpcLost,
      hasStatusSnapshot: connState.hasStatusSnapshot,
      now: now,
      l10n: l10n,
      reasonsRepo: reasonsRepo,
      servers: servers,
      streamerMode: streamerMode,
      expiredByTimer: _expiredByTimer,
    );

    final Color activityColor;
    if (info.availability == WatchdogAvailability.ipcLost ||
        info.availability == WatchdogAvailability.unsupportedByDaemon) {
      activityColor = palette.warnText;
    } else if (info.isActive == true) {
      activityColor = palette.accentText;
    } else {
      activityColor = palette.textDim;
    }

    final Color standbyColor = switch (info.tone) {
      WatchdogTone.ready => palette.accentText,
      WatchdogTone.warn => palette.warnText,
      WatchdogTone.neutral => palette.textDim,
    };

    final int quarantinedCount = connState.status.hasWatchdog()
        ? connState.status.watchdog.quarantinedNodesCount
        : 0;

    final zap = watchZapret(connState, effectiveMode, now, l10n);
    return SectionCard(
      title: l10n.watchdogCardTitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (effectiveMode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET &&
              connState.isIpcLost)
            Text(l10n.watchdogStatusIpcLost,
                style: textTheme.bodyMedium?.copyWith(color: palette.warnText)),
          if (effectiveMode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET) ...[
            _WatchdogHeading(l10n.modeVpn, Icons.vpn_lock_outlined),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldActivity,
              value: info.activityLabel,
              valueColor: activityColor,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldProfile,
              value: info.profileLabel,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldThresholdsSource,
              value: info.thresholdsSourceLabel,
              valueColor: info.hasThresholdsError ? palette.warnText : null,
            ),
            if (info.thresholdsError != null)
              _WatchdogMetricRow(
                label: l10n.watchdogFieldThresholdsError,
                value: info.thresholdsError!,
                valueColor: palette.danger,
                maxLines: 3,
              ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldCurrentNode,
              value: info.currentNodeLabel,
              valueColor:
                  info.isActive == true ? palette.text : palette.textDim,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldStandby,
              value: info.standbyLabel,
              valueColor: standbyColor,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldStaleness,
              value: info.stalenessLabel,
              valueColor:
                  info.isStandbyExpired ? palette.warnText : palette.textDim,
              tabular: true,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldQuarantine,
              value: info.quarantineLabel,
              valueColor: !connState.isIpcLost &&
                      info.isActive == true &&
                      quarantinedCount > 0
                  ? palette.warnText
                  : palette.textDim,
              tabular: true,
            ),
            _WatchdogMetricRow(
              label: l10n.watchdogFieldLastAutoSwitch,
              value: info.lastAutoSwitchLabel,
              tabular: true,
              isLast: !info.showOldDaemonHint,
            ),
          ],
          if (zap != null) ...[
            if (effectiveMode == pb.ConnectionMode.CONNECTION_MODE_HYBRID)
              const Divider(height: AppTokens.space24),
            _WatchdogHeading(l10n.modeZapret, Icons.shield_outlined),
            _ZapretDetails(zap),
          ],
          if (info.showOldDaemonHint && zap == null) ...<Widget>[
            const SizedBox(height: AppTokens.space4),
            Text(
              l10n.watchdogStatusOldDaemonHint,
              style: textTheme.bodySmall?.copyWith(color: palette.warnText),
            ),
          ],
        ],
      ),
    );
  }
}

class _WatchdogMetricRow extends StatelessWidget {
  const _WatchdogMetricRow({
    required this.label,
    required this.value,
    this.valueColor,
    this.maxLines,
    this.tabular = false,
    this.isLast = false,
  });

  final String label;
  final String value;
  final Color? valueColor;
  final int? maxLines;
  final bool tabular;
  final bool isLast;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final TextStyle baseValueStyle = (textTheme.bodyMedium ?? const TextStyle())
        .copyWith(color: valueColor ?? palette.text);
    final TextStyle valueStyle =
        tabular ? AppTokens.tabularFigures(baseValueStyle) : baseValueStyle;
    final TextStyle? labelStyle = textTheme.bodySmall?.copyWith(
      color: palette.textDim,
    );

    final overflow = maxLines == null ? TextOverflow.clip : TextOverflow.ellipsis;
    return Padding(
      padding: EdgeInsets.only(bottom: isLast ? 0.0 : AppTokens.space8),
      child: LayoutBuilder(
        builder: (BuildContext context, BoxConstraints constraints) {
          if (constraints.maxWidth < 280) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(label, style: labelStyle),
                const SizedBox(height: AppTokens.space4),
                Text(
                  value,
                  maxLines: maxLines,
                  overflow: overflow,
                  style: valueStyle,
                ),
              ],
            );
          }
          return Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: constraints.maxWidth * 0.44,
                ),
                child: Text(
                  label,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: labelStyle,
                ),
              ),
              const SizedBox(width: AppTokens.space12),
              Expanded(
                child: Text(
                  value,
                  maxLines: maxLines,
                  overflow: overflow,
                  textAlign: TextAlign.end,
                  style: valueStyle,
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}
