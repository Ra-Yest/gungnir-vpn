import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../data/engine_client/windows_service_restarter.dart';
import '../../../data/reasons/reasons_repository.dart';
import '../../../domain/reason_entry.dart';
import '../../../domain/watchdog_helpers.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import '../home/home_status_matrix.dart';

/// Check & Diagnostics screen implementing TDD v3.5 section 6.5.6:
/// - **Diagnostics tab:** `LeakCard` respecting Streamer Mode IP masking,
///   cancellable 6-step «Что-то не так?» `StepList`, `ResetNetwork` with
///   `ConfirmSheet`, daemon-side `ExportDiagnostics`, and masked log viewer.
/// - **Timeline tab:** Human-readable FSM & Watchdog transition journal.
class CheckScreen extends ConsumerStatefulWidget {
  const CheckScreen({
    super.key,
    this.autoLoadOnInit = true,
  });

  static const Key tabBarKey = ValueKey<String>('check-tab-bar');
  static const Key diagnosticsTabKey = ValueKey<String>('check-tab-diagnostics');
  static const Key timelineTabKey = ValueKey<String>('check-tab-timeline');
  static const Key errorNoticeKey = ValueKey<String>('check-error-notice');
  static const Key leakCardKey = ValueKey<String>('check-leak-card');
  static const Key watchdogCardKey = ValueKey<String>('check-watchdog-card');
  static const Key startDiagnosticsButtonKey =
      ValueKey<String>('check-start-diagnostics-btn');
  static const Key diagnosticsStepListKey =
      ValueKey<String>('check-diagnostics-steplist');
  static const Key resetNetworkButtonKey =
      ValueKey<String>('check-reset-network-btn');
  static const Key resetNetworkResultKey =
      ValueKey<String>('check-reset-network-result');
  static const Key restartServiceButtonKey =
      ValueKey<String>('check-restart-service-btn');
  static const Key restartServiceResultKey =
      ValueKey<String>('check-restart-service-result');
  static const Key exportIncludeLogsSwitchKey =
      ValueKey<String>('check-export-include-logs-switch');
  static const Key exportDiagnosticsButtonKey =
      ValueKey<String>('check-export-diagnostics-btn');
  static const Key exportPathsInfoKey =
      ValueKey<String>('check-export-paths-info');
  static const Key exportResultKey = ValueKey<String>('check-export-result');
  static const Key maskedLogViewerKey =
      ValueKey<String>('check-masked-log-viewer');
  static const Key copyLogViewerButtonKey =
      ValueKey<String>('check-copy-log-viewer-btn');
  static const Key timelineRefreshButtonKey =
      ValueKey<String>('check-timeline-refresh-btn');
  static const Key timelineListKey = ValueKey<String>('check-timeline-list');
  static const Key timelineLoadMoreButtonKey =
      ValueKey<String>('check-timeline-load-more-btn');

  final bool autoLoadOnInit;

  @override
  ConsumerState<CheckScreen> createState() => _CheckScreenState();
}

class _CheckScreenState extends ConsumerState<CheckScreen>
    with SingleTickerProviderStateMixin {
  static final RegExp _ipv6Pattern = RegExp(
    r'(?<![0-9a-fA-F:])(?:'
    r'(?:[0-9a-fA-F]{1,4}:){6}(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)|'
    r'::(?:[0-9a-fA-F]{1,4}:)*(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)|'
    r'(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}|'
    r'(?:[0-9a-fA-F]{1,4}:){1,7}:|'
    r'(?:[0-9a-fA-F]{1,4}:){1,6}:[0-9a-fA-F]{1,4}|'
    r'(?:[0-9a-fA-F]{1,4}:){1,5}(?::[0-9a-fA-F]{1,4}){1,2}|'
    r'(?:[0-9a-fA-F]{1,4}:){1,4}(?::[0-9a-fA-F]{1,4}){1,3}|'
    r'(?:[0-9a-fA-F]{1,4}:){1,3}(?::[0-9a-fA-F]{1,4}){1,4}|'
    r'(?:[0-9a-fA-F]{1,4}:){1,2}(?::[0-9a-fA-F]{1,4}){1,5}|'
    r'[0-9a-fA-F]{1,4}:(?::[0-9a-fA-F]{1,4}){1,6}|'
    r':(?::[0-9a-fA-F]{1,4}){1,7}'
    r')(?![0-9a-fA-F:])',
  );
  static final RegExp _ipv4Pattern = RegExp(
    r'(?<![\d.])(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?![\d.])',
  );

  late final TabController _tabController;
  bool _includeLogs = true;
  bool _isBusyAction = false;
  bool _isCancellingDiagnostics = false;
  bool _hasActionError = false;
  String? _actionError;
  pb.ReasonCode _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  Future<void> Function()? _lastFailedAction;
  String? _dismissedStateError;
  String? _lastObservedStateError;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 2, vsync: this);
    if (widget.autoLoadOnInit) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) {
          return;
        }
        unawaited(_loadInitial());
      });
    }
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  Future<void> _loadInitial() async {
    try {
      await ref.read(timelineProvider.notifier).load();
    } catch (err) {
      _recordCaughtError(err, retryAction: _refreshTimeline);
    }
  }

  String? _nonEmpty(String? value) {
    if (value == null) {
      return null;
    }
    final String trimmed = value.trim();
    return trimmed.isEmpty ? null : trimmed;
  }

  String? _cleanExceptionMessage(Object err) {
    if (err is EngineRpcException) {
      final String msg = err.message.trim();
      if (msg.isNotEmpty) {
        return msg;
      }
      final String detail = err.detail.trim();
      return detail.isEmpty ? null : detail;
    }
    final String raw = err.toString().trim();
    return raw.isEmpty ? null : raw;
  }

  String? _sanitizeStateError(String? raw) {
    final String? trimmed = _nonEmpty(raw);
    if (trimmed == null) {
      return null;
    }
    if (trimmed.startsWith('EngineRpcException(')) {
      final int marker = trimmed.indexOf('): ');
      if (marker >= 0) {
        final String after = trimmed.substring(marker + 3).trim();
        return after.isEmpty ? null : after;
      }
      return null;
    }
    return trimmed;
  }

  void _recordCaughtError(
    Object err, {
    Future<void> Function()? retryAction,
  }) {
    if (!mounted) {
      return;
    }
    final pb.ReasonCode code = err is EngineRpcException
        ? safeReasonCode(err.reasonCode)
        : pb.ReasonCode.REASON_CODE_UNSPECIFIED;
    setState(() {
      _hasActionError = true;
      _actionReasonCode = code;
      _actionError = _cleanExceptionMessage(err);
      _lastFailedAction = retryAction;
    });
  }

  Future<void> _runBusyAction(Future<void> Function() action) async {
    if (_isBusyAction) {
      return;
    }
    setState(() {
      _isBusyAction = true;
      _hasActionError = false;
      _actionError = null;
      _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      _lastFailedAction = null;
    });
    try {
      await action();
    } catch (err) {
      _recordCaughtError(err, retryAction: () => _runBusyAction(action));
    } finally {
      if (mounted) {
        setState(() {
          _isBusyAction = false;
        });
      }
    }
  }

  Future<void> _toggleStreamerMode() async {
    try {
      await ref.read(streamerModeProvider.notifier).toggle();
    } catch (err) {
      _recordCaughtError(err);
    }
  }

  Future<void> _startDiagnostics() async {
    await _runBusyAction(() async {
      await ref.read(diagnosticsProvider.notifier).startDiagnostics();
    });
  }

  Future<void> _cancelDiagnostics() async {
    if (_isCancellingDiagnostics) {
      return;
    }
    setState(() {
      _isCancellingDiagnostics = true;
      _hasActionError = false;
      _actionError = null;
      _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      _lastFailedAction = null;
    });
    try {
      await ref.read(diagnosticsProvider.notifier).cancelDiagnostics();
    } catch (err) {
      _recordCaughtError(err);
    } finally {
      if (mounted) {
        setState(() {
          _isCancellingDiagnostics = false;
        });
      }
    }
  }

  Future<void> _confirmAndResetNetwork(AppLocalizations l10n) async {
    final bool? confirmed = await ConfirmSheet.show(
      context,
      title: l10n.checkResetNetworkConfirmTitle,
      message: l10n.checkResetNetworkConfirmMessage,
      warningText: l10n.checkResetNetworkConfirmWarning,
      confirmLabel: l10n.checkResetNetworkButton,
      cancelLabel: l10n.actionCancel,
      isDestructive: true,
    );
    if (confirmed != true || !mounted) {
      return;
    }
    await _runBusyAction(() async {
      await ref.read(diagnosticsProvider.notifier).resetNetwork(confirmed: true);
    });
  }

  Future<void> _confirmAndRestartService(AppLocalizations l10n) async {
    final bool? confirmed = await ConfirmSheet.show(
      context,
      title: l10n.checkRestartServiceConfirmTitle,
      message: l10n.checkRestartServiceConfirmMessage,
      warningText: l10n.checkRestartServiceConfirmWarning,
      confirmLabel: l10n.checkRestartServiceButton,
      cancelLabel: l10n.actionCancel,
      isDestructive: true,
    );
    if (confirmed != true || !mounted) {
      return;
    }
    await ref.read(diagnosticsProvider.notifier).restartService();
  }

  String _formatServiceRestartError(
    AppLocalizations l10n,
    DiagnosticsState diagState,
  ) {
    switch (diagState.lastServiceRestartFailureKind) {
      case ServiceRestartFailureKind.notInstalled:
        return l10n.checkRestartServiceErrorNotInstalled;
      case ServiceRestartFailureKind.accessDenied:
        return l10n.checkRestartServiceErrorAccessDenied;
      case ServiceRestartFailureKind.stopTimeout:
        return l10n.checkRestartServiceErrorStopTimeout;
      case ServiceRestartFailureKind.startTimeout:
        return l10n.checkRestartServiceErrorStartTimeout;
      case ServiceRestartFailureKind.unsupportedPlatform:
      case ServiceRestartFailureKind.scmError:
      case null:
        final String detail = diagState.lastServiceRestartError ?? '';
        return l10n.checkRestartServiceErrorGeneric(detail);
    }
  }

  Future<void> _exportDiagnostics() async {
    await _runBusyAction(() async {
      await ref
          .read(diagnosticsProvider.notifier)
          .exportDiagnostics(includeLogs: _includeLogs);
    });
  }

  Future<void> _refreshTimeline() async {
    await _runBusyAction(() async {
      await ref.read(timelineProvider.notifier).load();
    });
  }

  Future<void> _loadMoreTimeline(List<pb.TimelineEntry> entries) async {
    if (entries.isEmpty) {
      return;
    }
    await _runBusyAction(() async {
      await ref.read(timelineProvider.notifier).load(
            beforeId: entries.last.id,
          );
    });
  }

  Future<void> _copyMaskedSummary(
    AppLocalizations l10n,
    String summary,
  ) async {
    await Clipboard.setData(ClipboardData(text: summary));
    if (!mounted) {
      return;
    }
    ScaffoldMessenger.maybeOf(context)?.showSnackBar(
      SnackBar(content: Text(l10n.checkLogViewerCopiedNotice)),
    );
  }

  String _formatConnectionState(
    AppLocalizations l10n,
    pb.ConnectionState state,
  ) {
    final pb.ConnectionState safe = safeConnectionState(state);
    return switch (safe) {
      pb.ConnectionState.CONNECTION_STATE_IDLE => l10n.statusVpnOff,
      pb.ConnectionState.CONNECTION_STATE_PROBING => l10n.statusProbing,
      pb.ConnectionState.CONNECTION_STATE_STARTING => l10n.statusConnecting,
      pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED =>
        l10n.statusConnectedUnverified,
      pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED =>
        l10n.statusVpnOn,
      pb.ConnectionState.CONNECTION_STATE_APPLYING => l10n.statusApplying,
      pb.ConnectionState.CONNECTION_STATE_ROLLBACK => l10n.statusRollback,
      pb.ConnectionState.CONNECTION_STATE_VERIFYING => l10n.statusVerifying,
      pb.ConnectionState.CONNECTION_STATE_DEGRADED => l10n.statusDegraded,
      pb.ConnectionState.CONNECTION_STATE_SWITCHING => l10n.statusSwitching,
      pb.ConnectionState.CONNECTION_STATE_QUARANTINE =>
        l10n.checkStateQuarantine,
      pb.ConnectionState.CONNECTION_STATE_FAILOVER => l10n.checkStateFailover,
      pb.ConnectionState.CONNECTION_STATE_OFFLINE => l10n.statusOffline,
      pb.ConnectionState.CONNECTION_STATE_SUSPENDED => l10n.statusSuspended,
      pb.ConnectionState.CONNECTION_STATE_ATTENTION =>
        l10n.checkStateAttention,
      pb.ConnectionState.CONNECTION_STATE_FAULT => l10n.statusFault,
      pb.ConnectionState.CONNECTION_STATE_STOPPING => l10n.statusStopping,
      _ => l10n.settingsVersionUnknown,
    };
  }

  String _formatConnectionMode(AppLocalizations l10n, pb.ConnectionMode mode) {
    final pb.ConnectionMode safe = safeConnectionMode(mode);
    return switch (safe) {
      pb.ConnectionMode.CONNECTION_MODE_VPN => l10n.modeVpn,
      pb.ConnectionMode.CONNECTION_MODE_ZAPRET => l10n.modeZapret,
      pb.ConnectionMode.CONNECTION_MODE_HYBRID => l10n.modeHybrid,
      _ => l10n.settingsVersionUnknown,
    };
  }

  String _formatStepStatus(pb.StepStatus status) {
    final pb.StepStatus safe = pb.StepStatus.valueOf(status.value) ??
        pb.StepStatus.STEP_STATUS_UNSPECIFIED;
    return switch (safe) {
      pb.StepStatus.STEP_STATUS_PENDING => 'STEP_STATUS_PENDING',
      pb.StepStatus.STEP_STATUS_RUNNING => 'STEP_STATUS_RUNNING',
      pb.StepStatus.STEP_STATUS_PASSED => 'STEP_STATUS_PASSED',
      pb.StepStatus.STEP_STATUS_WARNING => 'STEP_STATUS_WARNING',
      pb.StepStatus.STEP_STATUS_FAILED => 'STEP_STATUS_FAILED',
      pb.StepStatus.STEP_STATUS_CANCELLED => 'STEP_STATUS_CANCELLED',
      _ => 'STEP_STATUS_UNSPECIFIED',
    };
  }

  String _maskIpsInText(String text) {
    if (text.isEmpty) {
      return text;
    }
    final String maskedV6 = text.replaceAllMapped(
      _ipv6Pattern,
      (Match m) => maskIpAddress(m.group(0)!),
    );
    return maskedV6.replaceAllMapped(
      _ipv4Pattern,
      (Match m) => maskIpAddress(m.group(0)!),
    );
  }

  String _defaultDaemonDataDir() {
    if (Platform.isWindows) {
      final String pd = (Platform.environment['ProgramData'] ?? '').trim();
      if (pd.isNotEmpty) {
        return '$pd\\Gungnir VPN';
      }
    }
    return r'%ProgramData%\Gungnir VPN';
  }

  String _defaultDaemonLogPath() =>
      '${_defaultDaemonDataDir()}\\logs\\gungnir-daemon.log';

  String _defaultDaemonExportDir() =>
      '${_defaultDaemonDataDir()}\\diagnostics';

  String _buildMaskedLogText({
    required AppLocalizations l10n,
    required pb.EngineStatus status,
    required bool streamerMode,
    required DiagnosticsState diagState,
    required List<pb.TimelineEntry> entries,
  }) {
    final StringBuffer buf = StringBuffer();
    final String exitIpDisplay = status.exitIp.isEmpty
        ? l10n.settingsVersionUnknown
        : (streamerMode ? maskIpAddress(status.exitIp) : status.exitIp);
    buf.writeln(
      'state=${_formatConnectionState(l10n, status.state)} '
      'mode=${_formatConnectionMode(l10n, status.mode)} '
      'exit_ip=$exitIpDisplay',
    );
    buf.writeln('daemon_log=${_defaultDaemonLogPath()}');
    if (diagState.lastExport != null) {
      final pb.ExportDiagnosticsResponse exp = diagState.lastExport!;
      buf.writeln(
        'export=${exp.outputPath} '
        'size=${exp.sizeBytes}B '
        'secrets_masked=${exp.secretsMasked}',
      );
    }
    for (final pb.StepProgressEvent step in diagState.steps) {
      final String detailText = step.detail.isNotEmpty
          ? (streamerMode ? _maskIpsInText(step.detail) : step.detail)
          : '';
      buf.writeln(
        '[step:${step.stepId}] ${step.title} -> ${_formatStepStatus(step.status)}'
        '${detailText.isNotEmpty ? ' ($detailText)' : ''}',
      );
    }
    final ReasonsRepository reasonsRepo = ref.read(reasonsRepositoryProvider);
    for (final pb.TimelineEntry entry in entries.take(5)) {
      final String defaultTransition = entry.transitionId.isNotEmpty
          ? entry.transitionId
          : '${_formatConnectionState(l10n, entry.fromState)}->${_formatConnectionState(l10n, entry.toState)}';
      final WatchdogTimelinePresentation localized =
          localizeWatchdogTimelineEntry(
        entry: entry,
        defaultTitle: defaultTransition,
        l10n: l10n,
        reasonsRepo: reasonsRepo,
        // Keep raw server remarks out of the masked diagnostic log and
        // copied summary; format safe entry identifiers from the event only.
        servers: const <pb.ServerSummary>[],
        streamerMode: streamerMode,
      );
      final String summarySuffix =
          localized.summary != null && localized.summary!.isNotEmpty
              ? ': ${localized.summary}'
              : '';
      buf.writeln('[timeline#${entry.id}] ${localized.title}$summarySuffix');
    }
    return buf.toString().trimRight();
  }

  Future<void> _showErrorDetailsDialog(
    AppLocalizations l10n,
    ReasonEntry reason,
    String? detail,
  ) async {
    await showDialog<void>(
      context: context,
      builder: (BuildContext dialogContext) {
        return AlertDialog(
          title: Text(
            reason.title.isNotEmpty ? reason.title : l10n.homeDetailsDialogTitle,
          ),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (reason.hint.isNotEmpty) Text(reason.hint),
              if (detail != null && detail.isNotEmpty) ...<Widget>[
                const SizedBox(height: AppTokens.space8),
                Text(detail),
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

  VoidCallback? _resolveErrorNoticeAction(
    AppLocalizations l10n,
    pb.ReasonCode code,
    ReasonEntry? reason,
  ) {
    if (reason == null || reason.action.isEmpty) {
      return null;
    }
    return switch (code) {
      pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL => () {
          final Future<void> Function()? retry = _lastFailedAction;
          if (retry != null) {
            unawaited(retry());
          } else {
            unawaited(_startDiagnostics());
          }
        },
      pb.ReasonCode.REASON_CODE_DNS_FAIL => () {
          final GoRouter? router = GoRouter.maybeOf(context);
          if (router != null) {
            router.go(AppRoutes.settings);
          } else {
            unawaited(_showErrorDetailsDialog(l10n, reason, _actionError));
          }
        },
      pb.ReasonCode.REASON_CODE_NODE_STALL_16KB ||
      pb.ReasonCode.REASON_CODE_DEAD_PIPE =>
        () {
          final GoRouter? router = GoRouter.maybeOf(context);
          if (router != null) {
            router.go(AppRoutes.servers);
          } else {
            unawaited(_showErrorDetailsDialog(l10n, reason, _actionError));
          }
        },
      pb.ReasonCode.REASON_CODE_TUN_FAIL ||
      pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED =>
        () => unawaited(_showErrorDetailsDialog(l10n, reason, _actionError)),
      pb.ReasonCode.REASON_CODE_CONFIG_INVALID => () =>
          unawaited(_exportDiagnostics()),
      _ => null,
    };
  }

  Widget? _buildErrorNotice(
    AppLocalizations l10n,
    DiagnosticsState diagState,
    TimelineState timelineState,
  ) {
    final String? stateError =
        _nonEmpty(diagState.errorMessage) ?? _nonEmpty(timelineState.errorMessage);
    if (_lastObservedStateError != stateError) {
      _lastObservedStateError = stateError;
      if (stateError == null) {
        _dismissedStateError = null;
      }
    }

    final bool hasActionError = _hasActionError ||
        _actionReasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED ||
        _actionError != null;
    if (hasActionError) {
      final ReasonEntry reason =
          ref.watch(reasonEntryProvider(_actionReasonCode));
      final bool hasExplicitCode =
          _actionReasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      final String title = hasExplicitCode && reason.title.isNotEmpty
          ? reason.title
          : (_actionError != null
              ? l10n.checkErrorTitle
              : (reason.title.isNotEmpty
                  ? reason.title
                  : l10n.checkErrorTitle));
      final String? subtitle = hasExplicitCode && reason.hint.isNotEmpty
          ? reason.hint
          : (_actionError ?? (reason.hint.isNotEmpty ? reason.hint : null));
      final VoidCallback? onAction = hasExplicitCode
          ? _resolveErrorNoticeAction(l10n, _actionReasonCode, reason)
          : null;
      final String? actionLabel =
          onAction != null && reason.action.isNotEmpty ? reason.action : null;
      return InlineNotice(
        key: CheckScreen.errorNoticeKey,
        title: title,
        hint: subtitle,
        actionLabel: actionLabel,
        onAction: onAction,
        onDismiss: () {
          setState(() {
            _hasActionError = false;
            _actionError = null;
            _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
            _lastFailedAction = null;
            _dismissedStateError = stateError;
          });
        },
      );
    }

    if (stateError != null && stateError != _dismissedStateError) {
      return InlineNotice(
        key: CheckScreen.errorNoticeKey,
        title: l10n.checkErrorTitle,
        hint: _sanitizeStateError(stateError),
        onDismiss: () {
          setState(() {
            _dismissedStateError = stateError;
          });
        },
      );
    }
    return null;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final ConnectionViewState connState = ref.watch(connectionProvider);
    final SettingsState settingsState = ref.watch(settingsProvider);
    final bool streamerMode = ref.watch(streamerModeProvider);
    final DiagnosticsState diagState = ref.watch(diagnosticsProvider);
    final TimelineState timelineState = ref.watch(timelineProvider);

    final Widget? errorNotice =
        _buildErrorNotice(l10n, diagState, timelineState);

    return Column(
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
              Text(
                l10n.checkScreenTitle,
                style: textTheme.headlineSmall?.copyWith(color: palette.text),
              ),
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.checkScreenSubtitle,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
              const SizedBox(height: AppTokens.space12),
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
                child: TabBar(
                  key: CheckScreen.tabBarKey,
                  controller: _tabController,
                  indicatorColor: palette.accent,
                  labelColor: palette.text,
                  unselectedLabelColor: palette.textDim,
                  dividerColor: Colors.transparent,
                  tabs: <Tab>[
                    Tab(
                      key: CheckScreen.diagnosticsTabKey,
                      text: l10n.checkTabDiagnostics,
                    ),
                    Tab(
                      key: CheckScreen.timelineTabKey,
                      text: l10n.checkTabTimeline,
                    ),
                  ],
                ),
              ),
              if (errorNotice != null) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                errorNotice,
              ],
            ],
          ),
        ),
        Expanded(
          child: TabBarView(
            controller: _tabController,
            children: <Widget>[
              _buildDiagnosticsTab(
                context: context,
                l10n: l10n,
                palette: palette,
                textTheme: textTheme,
                connState: connState,
                settingsState: settingsState,
                streamerMode: streamerMode,
                diagState: diagState,
                timelineState: timelineState,
              ),
              _buildTimelineTab(
                context: context,
                l10n: l10n,
                palette: palette,
                timelineState: timelineState,
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildDiagnosticsTab({
    required BuildContext context,
    required AppLocalizations l10n,
    required AppPalette palette,
    required TextTheme textTheme,
    required ConnectionViewState connState,
    required SettingsState settingsState,
    required bool streamerMode,
    required DiagnosticsState diagState,
    required TimelineState timelineState,
  }) {
    final pb.EngineStatus status = connState.status;
    final String countryCode = status.exitCountryCode.trim().toUpperCase();
    final String countryFlag = countryCodeToFlag(countryCode);
    final String? dnsResolver =
        settingsState.settings.bootstrapDns.trim().isNotEmpty
            ? settingsState.settings.bootstrapDns.trim()
            : null;
    final bool isVerified =
        status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;

    final List<StepListItem> stepItems = diagState.steps.map(
      (pb.StepProgressEvent step) {
        final pb.ReasonCode stepReason = safeReasonCode(step.reasonCode);
        final ReasonEntry? stepReasonEntry =
            stepReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
                ? ref.watch(reasonEntryProvider(stepReason))
                : null;
        final String title =
            stepReasonEntry != null && !stepReasonEntry.isFallback
                ? stepReasonEntry.title
                : (step.title.isNotEmpty
                    ? step.title
                    : (stepReasonEntry?.title ?? step.stepId));
        final String? rawDetail = stepReasonEntry != null &&
                !stepReasonEntry.isFallback &&
                stepReasonEntry.hint.isNotEmpty
            ? stepReasonEntry.hint
            : (step.detail.isNotEmpty
                ? step.detail
                : (stepReasonEntry != null && stepReasonEntry.hint.isNotEmpty
                    ? stepReasonEntry.hint
                    : null));
        final String? detail = rawDetail != null && streamerMode
            ? _maskIpsInText(rawDetail)
            : rawDetail;
        return StepListItem(
          id: step.stepId,
          title: title,
          status: step.status,
          detail: detail,
          elapsed: step.elapsedMs > Int64.ZERO
              ? Duration(milliseconds: step.elapsedMs.toInt())
              : null,
        );
      },
    ).toList(growable: false);

    final int totalElapsedMs = diagState.steps.fold<int>(
      0,
      (int acc, pb.StepProgressEvent step) => acc + step.elapsedMs.toInt(),
    );

    final String maskedLogText = _buildMaskedLogText(
      l10n: l10n,
      status: status,
      streamerMode: streamerMode,
      diagState: diagState,
      entries: timelineState.entries,
    );

    return ListView(
      padding: const EdgeInsets.fromLTRB(
        AppTokens.space16,
        AppTokens.space8,
        AppTokens.space16,
        AppTokens.space24,
      ),
      children: <Widget>[
        LeakCard(
          key: CheckScreen.leakCardKey,
          exitIp: status.exitIp.isEmpty ? null : status.exitIp,
          countryCode: countryCode.isEmpty ? null : countryCode,
          countryFlag: countryFlag.isEmpty ? null : countryFlag,
          countryName: countryCode.isEmpty ? null : countryCode,
          previousExitIp:
              status.previousExitIp.isEmpty ? null : status.previousExitIp,
          dnsResolver: dnsResolver,
          streamerMode: streamerMode,
          isVerified: isVerified,
          onToggleStreamerMode: _toggleStreamerMode,
        ),
        const SizedBox(height: AppTokens.space16),
        const WatchdogStatusCard(key: CheckScreen.watchdogCardKey),
        const SizedBox(height: AppTokens.space16),
        SectionCard(
          title: l10n.checkSomethingWrongTitle,
          subtitle: l10n.checkSomethingWrongSubtitle,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              FilledButton.icon(
                key: CheckScreen.startDiagnosticsButtonKey,
                onPressed:
                    diagState.isRunning || _isBusyAction ? null : _startDiagnostics,
                icon: const Icon(Icons.play_arrow_rounded),
                label: Text(
                  diagState.isRunning
                      ? l10n.checkDiagnosticsRunning
                      : l10n.checkStartDiagnosticsButton,
                ),
              ),
              if (stepItems.isNotEmpty || diagState.isRunning) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                StepList(
                  key: CheckScreen.diagnosticsStepListKey,
                  items: stepItems,
                  totalElapsed: totalElapsedMs > 0
                      ? Duration(milliseconds: totalElapsedMs)
                      : null,
                  isRunning: diagState.isRunning,
                  onCancel: diagState.isRunning && !_isCancellingDiagnostics
                      ? _cancelDiagnostics
                      : null,
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: AppTokens.space16),
        SectionCard(
          title: l10n.checkResetNetworkTitle,
          subtitle: l10n.checkResetNetworkSubtitle,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              OutlinedButton.icon(
                key: CheckScreen.resetNetworkButtonKey,
                onPressed: (_isBusyAction || diagState.isRestartingService)
                    ? null
                    : () => _confirmAndResetNetwork(l10n),
                icon: Icon(Icons.restart_alt, color: palette.danger),
                label: Text(
                  l10n.checkResetNetworkButton,
                  style: textTheme.labelLarge?.copyWith(color: palette.danger),
                ),
              ),
              const SizedBox(height: AppTokens.space12),
              OutlinedButton.icon(
                key: CheckScreen.restartServiceButtonKey,
                onPressed: (_isBusyAction || diagState.isRestartingService)
                    ? null
                    : () => _confirmAndRestartService(l10n),
                icon: diagState.isRestartingService
                    ? SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: palette.warnText,
                        ),
                      )
                    : Icon(Icons.refresh_rounded, color: palette.warnText),
                label: Text(
                  diagState.isRestartingService
                      ? l10n.checkRestartServiceRunning
                      : l10n.checkRestartServiceButton,
                  style: textTheme.labelLarge?.copyWith(
                    color: palette.warnText,
                  ),
                ),
              ),
              if (diagState.lastNetworkReset != null) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                Text(
                  key: CheckScreen.resetNetworkResultKey,
                  diagState.lastNetworkReset!.succeeded
                      ? l10n.checkResetNetworkResultSuccess(
                          diagState.lastNetworkReset!.summary,
                        )
                      : l10n.checkResetNetworkResultFailed(
                          diagState.lastNetworkReset!.summary,
                        ),
                  style: textTheme.bodySmall?.copyWith(
                    color: diagState.lastNetworkReset!.succeeded
                        ? palette.accentText
                        : palette.danger,
                  ),
                ),
              ],
              if (diagState.lastServiceRestartSucceeded != null) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                InlineNotice(
                  key: CheckScreen.restartServiceResultKey,
                  title: diagState.lastServiceRestartSucceeded!
                      ? l10n.checkRestartServiceResultSuccessTitle
                      : l10n.checkRestartServiceResultFailedTitle,
                  hint: diagState.lastServiceRestartSucceeded!
                      ? l10n.checkRestartServiceResultSuccessHint
                      : _formatServiceRestartError(l10n, diagState),
                  onDismiss: () => ref
                      .read(diagnosticsProvider.notifier)
                      .clearServiceRestartStatus(),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: AppTokens.space16),
        SectionCard(
          title: l10n.checkExportTitle,
          subtitle: l10n.checkExportSubtitle,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              SwitchListTile.adaptive(
                key: CheckScreen.exportIncludeLogsSwitchKey,
                contentPadding: EdgeInsets.zero,
                title: Text(
                  l10n.checkExportIncludeLogs,
                  style: textTheme.bodyMedium?.copyWith(color: palette.text),
                ),
                value: _includeLogs,
                onChanged: _isBusyAction
                    ? null
                    : (bool value) {
                        setState(() {
                          _includeLogs = value;
                        });
                      },
              ),
              const SizedBox(height: AppTokens.space8),
              _StoragePathsBox(
                key: CheckScreen.exportPathsInfoKey,
                logPath: _defaultDaemonLogPath(),
                exportDir: _defaultDaemonExportDir(),
              ),
              const SizedBox(height: AppTokens.space12),
              FilledButton.icon(
                key: CheckScreen.exportDiagnosticsButtonKey,
                onPressed: _isBusyAction ? null : _exportDiagnostics,
                icon: const Icon(Icons.archive_outlined),
                label: Text(l10n.checkExportButton),
              ),
              if (diagState.lastExport != null) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                _ExportSummaryBox(
                  key: CheckScreen.exportResultKey,
                  exportResponse: diagState.lastExport!,
                ),
              ],
              const SizedBox(height: AppTokens.space16),
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.checkLogViewerTitle,
                      style: textTheme.labelLarge?.copyWith(
                        color: palette.text,
                      ),
                    ),
                  ),
                  TextButton.icon(
                    key: CheckScreen.copyLogViewerButtonKey,
                    onPressed: () => _copyMaskedSummary(l10n, maskedLogText),
                    icon: const Icon(Icons.copy_outlined, size: 16),
                    label: Text(l10n.checkLogViewerCopyButton),
                  ),
                ],
              ),
              const SizedBox(height: AppTokens.space8),
              DecoratedBox(
                decoration: BoxDecoration(
                  color: palette.bg,
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  border: Border.all(
                    color: palette.outline,
                    width: AppTokens.outlineWidth,
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(AppTokens.space12),
                  child: SelectableText(
                    key: CheckScreen.maskedLogViewerKey,
                    maskedLogText,
                    style: AppTokens.tabularFigures(
                      (textTheme.bodySmall ?? const TextStyle()).copyWith(
                        color: palette.textDim,
                        fontFamily: 'Consolas',
                      ),
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildTimelineTab({
    required BuildContext context,
    required AppLocalizations l10n,
    required AppPalette palette,
    required TimelineState timelineState,
  }) {
    ref.watch(reasonsCatalogProvider);
    final ReasonsRepository reasonsRepo = ref.watch(reasonsRepositoryProvider);
    final List<pb.ServerSummary> servers = ref.watch(
      serversProvider.select((ServersState s) => s.servers),
    );
    final bool streamerMode = ref.watch(streamerModeProvider);

    final List<TimelineItem> items = timelineState.entries.map(
      (pb.TimelineEntry entry) {
        final String defaultTitle = entry.transitionId.isNotEmpty
            ? '${entry.transitionId}: ${_formatConnectionState(l10n, entry.toState)}'
            : l10n.checkTimelineTransitionLabel(
                _formatConnectionState(l10n, entry.fromState),
                _formatConnectionState(l10n, entry.toState),
              );
        final WatchdogTimelinePresentation localized =
            localizeWatchdogTimelineEntry(
          entry: entry,
          defaultTitle: defaultTitle,
          l10n: l10n,
          reasonsRepo: reasonsRepo,
          servers: servers,
          streamerMode: streamerMode,
        );
        return TimelineItem(
          id: entry.id.toInt(),
          timestamp: DateTime.fromMillisecondsSinceEpoch(
            entry.timestampUnixMs.toInt(),
          ),
          state: safeConnectionState(entry.toState),
          title: localized.title,
          summary: localized.summary,
          reasonLabel: localized.reasonLabel,
        );
      },
    ).toList(growable: false);

    return ListView(
      padding: const EdgeInsets.fromLTRB(
        AppTokens.space16,
        AppTokens.space8,
        AppTokens.space16,
        AppTokens.space24,
      ),
      children: <Widget>[
        Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: <Widget>[
            OutlinedButton.icon(
              key: CheckScreen.timelineRefreshButtonKey,
              onPressed: timelineState.isLoading || _isBusyAction
                  ? null
                  : _refreshTimeline,
              icon: const Icon(Icons.refresh),
              label: Text(l10n.actionRefresh),
            ),
          ],
        ),
        const SizedBox(height: AppTokens.space12),
        if (timelineState.isLoading && items.isEmpty)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: AppTokens.space24),
            child: Center(child: CircularProgressIndicator()),
          )
        else
          Timeline(
            key: CheckScreen.timelineListKey,
            items: items,
          ),
        if (timelineState.hasMore) ...<Widget>[
          const SizedBox(height: AppTokens.space12),
          OutlinedButton(
            key: CheckScreen.timelineLoadMoreButtonKey,
            onPressed: timelineState.isLoading || _isBusyAction
                ? null
                : () => _loadMoreTimeline(timelineState.entries),
            child: Text(l10n.checkTimelineLoadMore),
          ),
        ],
      ],
    );
  }
}

class _StoragePathsBox extends StatelessWidget {
  const _StoragePathsBox({
    super.key,
    required this.logPath,
    required this.exportDir,
  });

  final String logPath;
  final String exportDir;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    final TextStyle pathStyle = AppTokens.tabularFigures(
      (textTheme.bodySmall ?? const TextStyle()).copyWith(
        color: palette.textDim,
        fontFamily: 'Consolas',
      ),
    );

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.bg,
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
          children: <Widget>[
            SelectableText(
              l10n.checkDaemonLogPathLabel(logPath),
              style: pathStyle,
            ),
            const SizedBox(height: AppTokens.space4),
            SelectableText(
              l10n.checkExportDirLabel(exportDir),
              style: pathStyle,
            ),
          ],
        ),
      ),
    );
  }
}

class _ExportSummaryBox extends StatelessWidget {
  const _ExportSummaryBox({
    super.key,
    required this.exportResponse,
  });

  final pb.ExportDiagnosticsResponse exportResponse;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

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
          children: <Widget>[
            Text(
              l10n.checkExportPathLabel(exportResponse.outputPath),
              style: AppTokens.tabularFigures(
                (textTheme.bodySmall ?? const TextStyle())
                    .copyWith(color: palette.text),
              ),
            ),
            const SizedBox(height: AppTokens.space4),
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.checkExportSizeLabel(
                      formatBytes(exportResponse.sizeBytes.toInt(), l10n),
                    ),
                    style: AppTokens.tabularFigures(
                      (textTheme.bodySmall ?? const TextStyle())
                          .copyWith(color: palette.textDim),
                    ),
                  ),
                ),
                if (exportResponse.secretsMasked)
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      Icon(
                        Icons.verified_user_outlined,
                        size: 16,
                        color: palette.accentText,
                      ),
                      const SizedBox(width: AppTokens.space4),
                      Text(
                        l10n.checkExportSecretsMasked,
                        style: textTheme.labelMedium?.copyWith(
                          color: palette.accentText,
                        ),
                      ),
                    ],
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
