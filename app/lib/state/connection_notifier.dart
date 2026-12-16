import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../core/app_version.dart';
import '../data/engine_client/engine_client.dart';
import '../data/engine_client/pipe_engine_client.dart';
import '../data/reasons/reasons_repository.dart';
import 'providers.dart';

/// Immutable connection, speed telemetry, and announcement view state.
@immutable
class ConnectionViewState {
  ConnectionViewState({
    pb.EngineStatus? status,
    pb.SpeedEvent? speed,
    this.speedHistory = SpeedHistory.empty,
    this.announce,
    this.dismissedAnnounceHashes = const <String>{},
    this.inlineNoticeReason,
    this.isLoading = false,
    this.errorMessage,
    this.helloInfo,
    this.updateInfo,
    this.hasStatusSnapshot = false,
    this.isIpcLost = false,
    Int64? currentSeq,
  })  : status = status ??
            pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_IDLE,
              mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
            ),
        speed = speed ?? pb.SpeedEvent(),
        currentSeq = currentSeq ?? Int64.ZERO;

  final pb.EngineStatus status;
  final pb.SpeedEvent speed;
  final SpeedHistory speedHistory;
  final pb.AnnounceEvent? announce;
  final Set<String> dismissedAnnounceHashes;
  final pb.ReasonCode? inlineNoticeReason;
  final bool isLoading;
  final String? errorMessage;
  final pb.HelloResponse? helloInfo;
  final pb.CheckUpdateResponse? updateInfo;
  final bool hasStatusSnapshot;
  final bool isIpcLost;
  final Int64 currentSeq;

  /// Active provider announcement if not yet dismissed by its SHA-256 hash.
  pb.AnnounceEvent? get visibleAnnounce {
    final pb.AnnounceEvent? current = announce;
    if (current == null || current.text.isEmpty) {
      return null;
    }
    if (current.sha256Hash.isNotEmpty &&
        dismissedAnnounceHashes.contains(current.sha256Hash)) {
      return null;
    }
    return current;
  }

  ConnectionViewState copyWith({
    pb.EngineStatus? status,
    pb.SpeedEvent? speed,
    SpeedHistory? speedHistory,
    pb.AnnounceEvent? announce,
    bool clearAnnounce = false,
    Set<String>? dismissedAnnounceHashes,
    pb.ReasonCode? inlineNoticeReason,
    bool clearInlineNoticeReason = false,
    bool? isLoading,
    String? errorMessage,
    bool clearErrorMessage = false,
    pb.HelloResponse? helloInfo,
    pb.CheckUpdateResponse? updateInfo,
    bool? hasStatusSnapshot,
    bool? isIpcLost,
    Int64? currentSeq,
  }) {
    return ConnectionViewState(
      status: status ?? this.status,
      speed: speed ?? this.speed,
      speedHistory: speedHistory ?? this.speedHistory,
      announce: clearAnnounce ? null : (announce ?? this.announce),
      dismissedAnnounceHashes:
          dismissedAnnounceHashes ?? this.dismissedAnnounceHashes,
      inlineNoticeReason: clearInlineNoticeReason
          ? null
          : (inlineNoticeReason ?? this.inlineNoticeReason),
      isLoading: isLoading ?? this.isLoading,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
      helloInfo: helloInfo ?? this.helloInfo,
      updateInfo: updateInfo ?? this.updateInfo,
      hasStatusSnapshot: hasStatusSnapshot ?? this.hasStatusSnapshot,
      isIpcLost: isIpcLost ?? this.isIpcLost,
      currentSeq: currentSeq ?? this.currentSeq,
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is ConnectionViewState &&
            other.status == status &&
            other.speed == speed &&
            other.speedHistory == speedHistory &&
            other.announce == announce &&
            setEquals(other.dismissedAnnounceHashes, dismissedAnnounceHashes) &&
            other.inlineNoticeReason == inlineNoticeReason &&
            other.isLoading == isLoading &&
            other.errorMessage == errorMessage &&
            other.helloInfo == helloInfo &&
            other.updateInfo == updateInfo &&
            other.hasStatusSnapshot == hasStatusSnapshot &&
            other.isIpcLost == isIpcLost &&
            other.currentSeq == currentSeq);
  }

  @override
  int get hashCode => Object.hash(
        status,
        speed,
        speedHistory,
        announce,
        Object.hashAllUnordered(dismissedAnnounceHashes),
        inlineNoticeReason,
        isLoading,
        errorMessage,
        helloInfo,
        updateInfo,
        hasStatusSnapshot,
        isIpcLost,
        currentSeq,
      );
}

/// Manages FSM connection lifecycle, speed events, announcements, and snapshot
/// reconciliation.
class ConnectionNotifier extends Notifier<ConnectionViewState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;
  StreamSubscription<bool>? _pipeConnSub;
  StreamSubscription<EngineRpcException>? _pipeErrSub;

  @override
  ConnectionViewState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();
    _pipeConnSub?.cancel();
    _pipeErrSub?.cancel();

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);
    if (client is PipeEngineClient) {
      _pipeConnSub = client.connectionStates.listen((bool connected) {
        if (!connected && !state.isIpcLost) {
          state = state.copyWith(isIpcLost: true);
        }
      });
      _pipeErrSub = client.protocolErrors.listen((EngineRpcException err) {
        if (err.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE &&
            !state.isIpcLost) {
          state = state.copyWith(isIpcLost: true);
        }
      });
    }

    ref.listen<AsyncValue<ReasonsRepository>>(
      reasonsCatalogProvider,
      (AsyncValue<ReasonsRepository>? prev,
          AsyncValue<ReasonsRepository> next) {
        next.whenData(_syncInlineNoticeFromRepo);
      },
    );

    ref.onDispose(() {
      _eventsSub?.cancel();
      _resyncSub?.cancel();
      _pipeConnSub?.cancel();
      _pipeErrSub?.cancel();
    });

    return ConnectionViewState();
  }

  void _syncInlineNoticeFromRepo(ReasonsRepository repo) {
    final pb.ReasonCode currentReason = safeReasonCode(state.status.reasonCode);
    if (repo.isInlineNoticeReason(currentReason)) {
      if (state.inlineNoticeReason != currentReason) {
        state = state.copyWith(inlineNoticeReason: currentReason);
      }
    } else if (state.inlineNoticeReason != null) {
      state = state.copyWith(clearInlineNoticeReason: true);
    }
  }

  void _handleEvent(pb.EngineEvent event) {
    switch (event.whichPayload()) {
      case pb.EngineEvent_Payload.stateChanged:
        final pb.StateChangedEvent sc = event.stateChanged;
        final pb.EngineStatus nextStatus = sc.hasStatus()
            ? _sanitizeStatus(sc.status)
            : _buildFallbackStatusFromStateEvent(sc);
        final pb.ReasonCode safeReason =
            nextStatus.reasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED
                ? nextStatus.reasonCode
                : safeReasonCode(sc.reasonCode);
        final bool isInlineNotice =
            ref.read(reasonsRepositoryProvider).isInlineNoticeReason(safeReason);
        state = _withStatusTransition(
          state,
          nextStatus: nextStatus,
          inlineNoticeReason: isInlineNotice ? safeReason : null,
          clearInlineNoticeReason: !isInlineNotice,
          currentSeq: event.seq > Int64.ZERO ? event.seq : state.currentSeq,
          clearErrorMessage: true,
          hasStatusSnapshot: true,
          isIpcLost: false,
        );
        break;

      case pb.EngineEvent_Payload.speed:
        final pb.SpeedEvent nextSpeed = event.speed.deepCopy();
        state = state.copyWith(
          speed: nextSpeed,
          speedHistory: state.speedHistory.recordEvent(nextSpeed),
          currentSeq: event.seq > Int64.ZERO ? event.seq : state.currentSeq,
        );
        break;

      case pb.EngineEvent_Payload.announce:
        state = state.copyWith(
          announce: event.announce.deepCopy(),
          currentSeq: event.seq > Int64.ZERO ? event.seq : state.currentSeq,
        );
        break;

      case pb.EngineEvent_Payload.netChanged:
        final pb.EngineStatus updated = state.status.deepCopy()
          ..network = event.netChanged.network.deepCopy();
        state = state.copyWith(
          status: updated,
          currentSeq: event.seq > Int64.ZERO ? event.seq : state.currentSeq,
        );
        break;

      case pb.EngineEvent_Payload.pingProgress:
        final pb.PingProgressEvent ping = event.pingProgress;
        final Int64 nextSeq =
            event.seq > Int64.ZERO ? event.seq : state.currentSeq;
        if (state.status.state == pb.ConnectionState.CONNECTION_STATE_PROBING) {
          final pb.EngineStatus updated = state.status.deepCopy()
            ..probeCompleted = ping.completed;
          if (ping.total > 0) {
            updated.probeTotal = ping.total;
          }
          state = state.copyWith(
            status: updated,
            currentSeq: nextSeq,
          );
        } else if (event.seq > Int64.ZERO) {
          state = state.copyWith(currentSeq: nextSeq);
        }
        break;

      case pb.EngineEvent_Payload.gap:
      case pb.EngineEvent_Payload.userInfo:
      case pb.EngineEvent_Payload.timelineEvent:
      case pb.EngineEvent_Payload.stepProgress:
      case pb.EngineEvent_Payload.notSet:
        break;
    }
  }

  static bool _isInactiveSpeedState(pb.ConnectionState connectionState) {
    return connectionState == pb.ConnectionState.CONNECTION_STATE_IDLE ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_STOPPING ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_OFFLINE;
  }

  static bool _isWatchdogTelemetryFsmState(pb.ConnectionState connectionState) {
    return connectionState ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
        connectionState ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_DEGRADED ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
        connectionState == pb.ConnectionState.CONNECTION_STATE_SWITCHING;
  }

  pb.EngineStatus _buildFallbackStatusFromStateEvent(
    pb.StateChangedEvent sc,
  ) {
    final pb.EngineStatus copy = state.status.deepCopy()
      ..state = safeConnectionState(sc.currentState)
      ..reasonCode = safeReasonCode(sc.reasonCode);
    if (copy.hasWatchdog() && !_isWatchdogTelemetryFsmState(copy.state)) {
      copy.watchdog = pb.WatchdogStatus(
        standbyUnavailableReason:
            copy.mode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET
                ? pb.WatchdogStandbyUnavailableReason
                    .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE
                : pb.WatchdogStandbyUnavailableReason
                    .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
      );
    }
    return copy;
  }

  ConnectionViewState _withStatusTransition(
    ConnectionViewState current, {
    required pb.EngineStatus nextStatus,
    bool resetSpeedOnInactive = true,
    pb.AnnounceEvent? announce,
    pb.ReasonCode? inlineNoticeReason,
    bool clearInlineNoticeReason = false,
    bool? isLoading,
    bool clearErrorMessage = false,
    bool? hasStatusSnapshot,
    bool? isIpcLost,
    Int64? currentSeq,
  }) {
    final bool resetSpeed =
        resetSpeedOnInactive && _isInactiveSpeedState(nextStatus.state);
    return current.copyWith(
      status: nextStatus,
      speed: resetSpeed ? pb.SpeedEvent() : null,
      speedHistory: resetSpeed ? current.speedHistory.cleared() : null,
      announce: announce,
      inlineNoticeReason: inlineNoticeReason,
      clearInlineNoticeReason: clearInlineNoticeReason,
      isLoading: isLoading,
      clearErrorMessage: clearErrorMessage,
      hasStatusSnapshot: hasStatusSnapshot,
      isIpcLost: isIpcLost,
      currentSeq: currentSeq,
    );
  }

  pb.EngineStatus _sanitizeStatus(pb.EngineStatus raw) {
    final pb.EngineStatus copy = raw.deepCopy();
    copy.state = safeConnectionState(copy.state);
    copy.mode = safeConnectionMode(copy.mode);
    copy.reasonCode = safeReasonCode(copy.reasonCode);
    if (copy.hasWatchdog()) {
      final pb.WatchdogStatus wd = copy.watchdog;
      wd.effectiveProfile =
          pb.WatchdogPowerProfile.valueOf(wd.effectiveProfile.value) ??
              pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_UNSPECIFIED;
      wd.thresholdsSource =
          pb.WatchdogThresholdsSource.valueOf(wd.thresholdsSource.value) ??
              pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED;
      wd.standbyUnavailableReason = pb.WatchdogStandbyUnavailableReason.valueOf(
            wd.standbyUnavailableReason.value,
          ) ??
          pb.WatchdogStandbyUnavailableReason
              .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED;
      if (wd.hasLastAutoSwitch()) {
        final pb.WatchdogAutoSwitch sw = wd.lastAutoSwitch;
        sw.kind = pb.WatchdogAutoSwitchKind.valueOf(sw.kind.value) ??
            pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED;
        sw.reasonCode = safeReasonCode(sw.reasonCode);
      }
    }
    return copy;
  }

  /// Applies a full [pb.GetSnapshotResponse] to connection state.
  void applySnapshot(pb.GetSnapshotResponse snap) {
    final pb.EngineStatus nextStatus =
        snap.hasStatus() ? _sanitizeStatus(snap.status) : state.status;
    pb.AnnounceEvent? nextAnnounce = state.announce;
    if (snap.hasSubscription() && snap.subscription.announceText.isNotEmpty) {
      nextAnnounce = pb.AnnounceEvent(
        text: snap.subscription.announceText,
        sha256Hash: snap.subscription.announceSha256,
        url: snap.subscription.announceUrl,
      );
    }
    final pb.ReasonCode statusReason = safeReasonCode(nextStatus.reasonCode);
    final bool isInlineNotice =
        ref.read(reasonsRepositoryProvider).isInlineNoticeReason(statusReason);
    state = _withStatusTransition(
      state,
      nextStatus: nextStatus,
      resetSpeedOnInactive: snap.hasStatus(),
      announce: nextAnnounce,
      inlineNoticeReason:
          snap.hasStatus() && isInlineNotice ? statusReason : null,
      clearInlineNoticeReason: snap.hasStatus() && !isInlineNotice,
      currentSeq: snap.currentSeq,
      isLoading: false,
      clearErrorMessage: true,
      hasStatusSnapshot: snap.hasStatus() ? true : state.hasStatusSnapshot,
      isIpcLost: snap.hasStatus() ? false : state.isIpcLost,
    );
  }

  /// Fetches a full snapshot and reconciles sibling Riverpod providers.
  Future<pb.GetSnapshotResponse> refreshSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.GetSnapshotResponse snap = await client.getSnapshot(
        includeServers: includeServers,
        includeTimeline: includeTimeline,
      );
      applySnapshot(snap);
      if (includeServers) {
        ref.read(serversProvider.notifier).applySnapshot(snap);
      }
      ref.read(subscriptionProvider.notifier).applySnapshot(snap);
      ref.read(settingsProvider.notifier).applySnapshot(snap);
      ref.read(zapretProvider.notifier).applySnapshot(snap);
      if (includeTimeline) {
        ref.read(timelineProvider.notifier).applySnapshot(snap);
      }
      return snap;
    } catch (err) {
      state = state.copyWith(
        isLoading: false,
        isIpcLost: true,
        errorMessage: err.toString(),
      );
      rethrow;
    }
  }

  Future<void> performHello({
    String clientName = 'gungnir-flutter',
    String clientVersion = kAppVersion,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.HelloResponse helloResp = await client.hello(
      pb.HelloRequest(
        protocolVersion: 1,
        clientName: clientName,
        clientVersion: clientVersion,
      ),
    );
    state = state.copyWith(helloInfo: helloResp);
  }

  Future<void> connect({
    pb.ConnectionMode? mode,
    String? entryId,
    String? targetTag,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.ConnectResponse resp = await client.connect(
        pb.ConnectRequest(
          mode: mode ?? state.status.mode,
          entryId: entryId ?? state.status.activeEntryId,
          targetTag: targetTag ?? '',
        ),
      );
      if (resp.hasStatus()) {
        state = _withStatusTransition(
          state,
          nextStatus: _sanitizeStatus(resp.status),
          isLoading: false,
          hasStatusSnapshot: true,
          isIpcLost: false,
        );
      } else {
        state = state.copyWith(isLoading: false);
      }
    } catch (err) {
      final bool ipcUnavailable = err is EngineRpcException &&
          err.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE;
      state = state.copyWith(
        isLoading: false,
        isIpcLost: ipcUnavailable ? true : state.isIpcLost,
        errorMessage: err.toString(),
      );
      rethrow;
    }
  }

  Future<void> disconnect() async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.DisconnectResponse resp = await client.disconnect();
      if (resp.hasStatus()) {
        state = _withStatusTransition(
          state,
          nextStatus: _sanitizeStatus(resp.status),
          isLoading: false,
          hasStatusSnapshot: true,
          isIpcLost: false,
        );
      } else {
        state = state.copyWith(isLoading: false);
      }
    } catch (err) {
      final bool ipcUnavailable = err is EngineRpcException &&
          err.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE;
      state = state.copyWith(
        isLoading: false,
        isIpcLost: ipcUnavailable ? true : state.isIpcLost,
        errorMessage: err.toString(),
      );
      rethrow;
    }
  }

  Future<void> resetError() async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.ResetErrorResponse resp = await client.resetError();
      if (resp.hasStatus()) {
        state = _withStatusTransition(
          state,
          nextStatus: _sanitizeStatus(resp.status),
          isLoading: false,
          clearInlineNoticeReason: true,
          hasStatusSnapshot: true,
          isIpcLost: false,
        );
      } else {
        state = state.copyWith(isLoading: false);
      }
    } catch (err) {
      final bool ipcUnavailable = err is EngineRpcException &&
          err.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE;
      state = state.copyWith(
        isLoading: false,
        isIpcLost: ipcUnavailable ? true : state.isIpcLost,
        errorMessage: err.toString(),
      );
      rethrow;
    }
  }

  Future<void> setMode(pb.ConnectionMode mode) async {
    final pb.EngineStatus updated = state.status.deepCopy()..mode = mode;
    if (updated.hasWatchdog()) {
      if (mode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET) {
        updated.watchdog = pb.WatchdogStatus(
          standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
              .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
        );
      } else if (!_isWatchdogTelemetryFsmState(updated.state)) {
        updated.watchdog = pb.WatchdogStatus(
          standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
              .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
        );
      }
    }
    state = state.copyWith(status: updated);
    await ref.read(settingsProvider.notifier).updateMode(mode);
  }

  void dismissAnnounce(String sha256Hash) {
    if (sha256Hash.isEmpty) {
      state = state.copyWith(clearAnnounce: true);
      return;
    }
    final Set<String> nextDismissed = Set<String>.from(
      state.dismissedAnnounceHashes,
    )..add(sha256Hash);
    state = state.copyWith(dismissedAnnounceHashes: nextDismissed);
  }

  void dismissInlineNotice() {
    state = state.copyWith(clearInlineNoticeReason: true);
  }

  Future<pb.CheckUpdateResponse> checkUpdate({
    bool includePrerelease = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CheckUpdateResponse resp = await client.checkUpdate(
      includePrerelease: includePrerelease,
    );
    state = state.copyWith(updateInfo: resp);
    return resp;
  }

  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    return client.downloadUpdate(includePrerelease: includePrerelease);
  }
}
