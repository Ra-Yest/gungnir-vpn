part of 'watchdog_widgets.dart';

// Both surfaces use the same snapshot and invalidate it at the next deadline.
mixin _ZapretExpiry<T extends ConsumerStatefulWidget> on ConsumerState<T> {
  Timer? _deadline;

  @override
  void dispose() {
    _deadline?.cancel();
    super.dispose();
  }

  _ZapretView? watchZapret(ConnectionViewState connection,
      pb.ConnectionMode mode, DateTime now, AppLocalizations l) {
    _deadline?.cancel();
    if (connection.isIpcLost ||
        (mode != pb.ConnectionMode.CONNECTION_MODE_HYBRID &&
            mode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET)) {
      return null;
    }
    final status = connection.status;
    final wd = status.watchdog;
    final view = _ZapretView(
        wd.hasZapret() ? wd.zapret : null,
        isWatchdogStandbyEligibleFsmState(status.state),
        now.millisecondsSinceEpoch,
        l);
    final z = view.data;
    if (z != null) {
      final deadlines = [
        z.reserveExpiresAtUnixMs,
        ...z.reserves.map((r) => r.expiresAtUnixMs),
        ...z.quarantined.map((q) => q.untilUnixMs),
        z.nextHealthCheckUnixMs
      ].map((t) => t.toInt() - view.now).where((d) => d > 0).toList()
        ..sort();
      if (deadlines.isNotEmpty) {
        _deadline = Timer(
            Duration(milliseconds: deadlines.first.clamp(1, 86400000)),
            () => setState(() {}));
      }
    }
    return view;
  }
}

class _ZapretView {
  _ZapretView(this.data, this.connected, this.now, this.l);
  final pb.ZapretWatchdogStatus? data;
  final bool connected;
  final int now;
  final AppLocalizations l;
  bool get active => connected && data?.active == true;
  bool get failed =>
      active && data!.lastHealthCheckUnixMs > 0 && !data!.lastHealthCheckPassed;
  late final quarantine =
      data!.quarantined.where((q) => q.untilUnixMs.toInt() > now).toList();
  late final reserves = data!.reserves
      .where((r) =>
          active &&
          !data!.manualMode &&
          data!.reserveUnavailableReason ==
              pb.ZapretReserveUnavailableReason
                  .ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED &&
          r.strategyId.trim().isNotEmpty &&
          r.strategyId != data!.activeStrategyId &&
          !quarantine.any((q) => q.strategyId == r.strategyId) &&
          r.verifiedAtUnixMs > 0 &&
          r.verifiedAtUnixMs.toInt() <= now &&
          (r.expiresAtUnixMs > 0
                      ? r.expiresAtUnixMs
                      : data!.reserveExpiresAtUnixMs)
                  .toInt() >
              now)
      .toList();

  WatchdogTone get tone => !active
      ? WatchdogTone.neutral
      : failed
          ? WatchdogTone.warn
          : reserves.isEmpty
              ? WatchdogTone.neutral
              : WatchdogTone.ready;
  String get summary => failed ? l.wdFail : standby;
  String get standby {
    final z = data;
    if (z == null) {
      return connected ? l.watchdogStatusOldDaemon : l.watchdogStatusInactive;
    }
    if (!active) return l.watchdogStandbyReasonInactive;
    if (z.manualMode) return l.wdManual;
    if (reserves.isNotEmpty) {
      return reserves.map((r) => r.strategyId).join(', ');
    }
    return switch (z.reserveUnavailableReason) {
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE =>
        l.watchdogStandbyReasonInactive,
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING =>
        l.wdProbing,
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE =>
        l.wdManual,
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED =>
        l.watchdogStandbyReasonExpired,
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED =>
        l.watchdogStandbyReasonQuarantined,
      pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY =>
        l.watchdogStandbyReasonNotReady,
      _ => z.reserves.isNotEmpty &&
              z.reserves.every((r) =>
                  r.expiresAtUnixMs > 0 && r.expiresAtUnixMs.toInt() <= now)
          ? l.watchdogStandbyReasonExpired
          : l.wdEmpty,
    };
  }
}

class _WatchdogHeading extends StatelessWidget {
  const _WatchdogHeading(this.title, this.icon);
  final String title;
  final IconData icon;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: AppTokens.space12),
        child: Row(children: [
          Icon(icon,
              size: AppTokens.space16, color: AppPalette.of(context).info),
          const SizedBox(width: AppTokens.space8),
          Expanded(
              child: Semantics(
                  header: true,
                  child: Text(title,
                      style: Theme.of(context).textTheme.titleSmall))),
        ]),
      );
}

class _ZapretDetails extends StatelessWidget {
  const _ZapretDetails(this.view);
  final _ZapretView view;

  String time(int ms) => ms <= 0 || ms > 8640000000000000
      ? '—'
      : DateTime.fromMillisecondsSinceEpoch(ms).toString().substring(0, 19);

  @override
  Widget build(BuildContext context) {
    final z = view.data;
    final l = view.l;
    final p = AppPalette.of(context);
    if (z == null) {
      return Text(
          view.connected
              ? l.watchdogStatusOldDaemonHint
              : l.watchdogStatusInactive,
          style: Theme.of(context)
              .textTheme
              .bodySmall
              ?.copyWith(color: view.connected ? p.warnText : p.textDim));
    }
    Widget row(String label, String value, [Color? color]) =>
        _WatchdogMetricRow(
            label: label, value: value, valueColor: color, tabular: true);
    final history = [
      ...z.history,
      if (z.hasLastSwitch() && !z.history.contains(z.lastSwitch)) z.lastSwitch
    ]..sort((a, b) => b.timestampUnixMs.compareTo(a.timestampUnixMs));
    final events = [
      l.watchdogUnknownTarget,
      l.wdSelected,
      l.wdFail,
      l.wdActivated,
      l.wdRejected,
      l.wdFallback,
      l.wdIsolated,
      l.wdManual,
      l.wdReset,
      l.wdCancelled
    ];
    final checked = z.lastHealthCheckUnixMs > 0;
    final count = z.quarantinedCount > z.quarantined.length
        ? z.quarantinedCount
        : view.quarantine.length;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      row(
          l.watchdogFieldActivity,
          view.active ? l.watchdogStatusActive : l.watchdogStatusInactive,
          view.active ? p.accentText : p.textDim),
      row(
          l.wdStrategy,
          view.active && z.activeStrategyId.trim().isNotEmpty
              ? z.activeStrategyId
              : '—'),
      row(
          l.wdCheck,
          checked
              ? '${z.lastHealthCheckPassed ? l.wdPass : l.wdFail}\n${time(z.lastHealthCheckUnixMs.toInt())}'
              : '—',
          view.failed ? p.warnText : null),
      if (view.active && z.nextHealthCheckUnixMs.toInt() > view.now)
        row(l.wdNext, time(z.nextHealthCheckUnixMs.toInt())),
      if (z.lastAutoProbeAtUnixMs > 0)
        row(l.wdAuto, time(z.lastAutoProbeAtUnixMs.toInt())),
      if (z.lastReason.isNotEmpty) row(l.wdReason, z.lastReason),
      const Divider(height: AppTokens.space24),
      _WatchdogHeading(l.watchdogStandbyLabel, Icons.bolt_rounded),
      if (view.reserves.isEmpty)
        row(l.watchdogFieldStandby, view.standby, p.textDim),
      for (final r in view.reserves)
        row(
            r.strategyId,
            [
              if (r.latencyMs > 0) '${r.latencyMs} ${l.wdMs}',
              '${l.wdVerified}: ${time(r.verifiedAtUnixMs.toInt())}',
              '${l.wdUntil}: ${time((r.expiresAtUnixMs > 0 ? r.expiresAtUnixMs : z.reserveExpiresAtUnixMs).toInt())}'
            ].join('\n')),
      row(l.watchdogFieldQuarantine, '$count',
          count > 0 ? p.warnText : p.textDim),
      for (final q in view.quarantine)
        row(
            q.strategyId,
            [
              '${l.wdUntil}: ${time(q.untilUnixMs.toInt())}',
              '${l.wdStrikes}: ${q.strikes}',
              if (q.reason.isNotEmpty) q.reason
            ].join('\n')),
      const Divider(height: AppTokens.space24),
      _WatchdogHeading(l.wdHistory, Icons.history),
      if (history.isEmpty) Text(l.watchdogAutoSwitchNone),
      for (final h in history)
        row(
            time(h.timestampUnixMs.toInt()),
            [
              events.elementAtOrNull(h.kind.value) ?? l.watchdogUnknownTarget,
              [h.fromStrategyId, h.toStrategyId]
                  .where((s) => s.isNotEmpty)
                  .join(' → '),
              h.reason,
              if (h.latencyMs > 0) '${h.latencyMs} ${l.wdMs}'
            ].where((s) => s.isNotEmpty).join('\n')),
    ]);
  }
}
