import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import 'providers.dart';

/// Immutable Windows Zapret status, user exclusion list, auto-probe progress,
/// and Discord cache cleanup state.
@immutable
class ZapretState {
  ZapretState({
    pb.ZapretStatus? status,
    this.userListLines = const <String>[],
    this.autoProbeSteps = const <pb.StepProgressEvent>[],
    this.activeProbeOperationId,
    this.isProbing = false,
    this.isLoading = false,
    this.lastDiscordClear,
    this.lastReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    this.errorMessage,
  }) : status = status ?? pb.ZapretStatus();

  final pb.ZapretStatus status;
  final List<String> userListLines;
  final List<pb.StepProgressEvent> autoProbeSteps;
  final String? activeProbeOperationId;
  final bool isProbing;
  final bool isLoading;
  final pb.ClearDiscordCacheResponse? lastDiscordClear;
  final pb.ReasonCode lastReasonCode;
  final String? errorMessage;

  ZapretState copyWith({
    pb.ZapretStatus? status,
    List<String>? userListLines,
    List<pb.StepProgressEvent>? autoProbeSteps,
    String? activeProbeOperationId,
    bool clearActiveProbeOperationId = false,
    bool? isProbing,
    bool? isLoading,
    pb.ClearDiscordCacheResponse? lastDiscordClear,
    pb.ReasonCode? lastReasonCode,
    bool clearLastReasonCode = false,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return ZapretState(
      status: status ?? this.status,
      userListLines: userListLines ?? this.userListLines,
      autoProbeSteps: autoProbeSteps ?? this.autoProbeSteps,
      activeProbeOperationId: clearActiveProbeOperationId
          ? null
          : (activeProbeOperationId ?? this.activeProbeOperationId),
      isProbing: isProbing ?? this.isProbing,
      isLoading: isLoading ?? this.isLoading,
      lastDiscordClear: lastDiscordClear ?? this.lastDiscordClear,
      lastReasonCode: clearLastReasonCode
          ? pb.ReasonCode.REASON_CODE_UNSPECIFIED
          : (lastReasonCode ?? this.lastReasonCode),
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is ZapretState &&
            other.status == status &&
            listEquals(other.userListLines, userListLines) &&
            listEquals(other.autoProbeSteps, autoProbeSteps) &&
            other.activeProbeOperationId == activeProbeOperationId &&
            other.isProbing == isProbing &&
            other.isLoading == isLoading &&
            other.lastDiscordClear == lastDiscordClear &&
            other.lastReasonCode == lastReasonCode &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode => Object.hash(
        status,
        Object.hashAll(userListLines),
        Object.hashAll(autoProbeSteps),
        activeProbeOperationId,
        isProbing,
        isLoading,
        lastDiscordClear,
        lastReasonCode,
        errorMessage,
      );
}

/// Manages Zapret strategy selection, GameFilter/ipset, auto-probe, user list,
/// install/rollback, and Discord cache cleanup.
class ZapretNotifier extends Notifier<ZapretState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;
  final Set<String> _ignoredProbeOpIds = <String>{};
  final Set<String> _completedProbeOpIds = <String>{};
  int _probeEpoch = 0;
  int _statusEpoch = 0;
  bool _disposed = false;

  @override
  ZapretState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();
    _ignoredProbeOpIds.clear();
    _completedProbeOpIds.clear();
    _probeEpoch = 0;
    _statusEpoch = 0;
    _disposed = false;

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _disposed = true;
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return ZapretState();
  }

  void _recordError(
    Object err, {
    bool? isLoading,
    bool? isProbing,
    bool clearActiveProbeOperationId = false,
  }) {
    final pb.ReasonCode reason;
    final String? cleanMessage;
    if (err is EngineRpcException) {
      reason = safeReasonCode(err.reasonCode);
      final String msg = err.message.trim();
      final String detail = err.detail.trim();
      if (msg.isNotEmpty) {
        cleanMessage = msg;
      } else if (detail.isNotEmpty) {
        cleanMessage = detail;
      } else if (reason == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        cleanMessage = err.code.name.isNotEmpty
            ? err.code.name
            : 'RPC_${err.code.value}';
      } else {
        cleanMessage = null;
      }
    } else {
      reason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      final String text = err.toString().trim();
      cleanMessage = text.isNotEmpty ? text : null;
    }

    state = state.copyWith(
      isLoading: isLoading,
      isProbing: isProbing,
      clearActiveProbeOperationId: clearActiveProbeOperationId,
      lastReasonCode: reason,
      errorMessage: cleanMessage,
      clearErrorMessage: cleanMessage == null,
    );
  }

  void dismissInlineNotice() {
    if (state.lastReasonCode == pb.ReasonCode.REASON_CODE_UNSPECIFIED &&
        state.errorMessage == null) {
      return;
    }
    state = state.copyWith(
      clearLastReasonCode: true,
      clearErrorMessage: true,
    );
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() == pb.EngineEvent_Payload.stateChanged) {
      final pb.ConnectionState nextState =
          safeConnectionState(event.stateChanged.currentState);
      if (nextState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
          nextState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
          nextState == pb.ConnectionState.CONNECTION_STATE_DEGRADED ||
          nextState == pb.ConnectionState.CONNECTION_STATE_IDLE ||
          nextState == pb.ConnectionState.CONNECTION_STATE_FAULT) {
        unawaited(_refreshStatusSilently());
      }
      return;
    }
    if (event.whichPayload() != pb.EngineEvent_Payload.stepProgress) {
      return;
    }
    final pb.StepProgressEvent step = event.stepProgress;
    if (step.taskKind != pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE) {
      return;
    }
    if (_ignoredProbeOpIds.contains(step.operationId) ||
        _completedProbeOpIds.contains(step.operationId)) {
      return;
    }
    // Watchdog selections have no matching startAutoProbe() call in the UI.
    if (!state.isProbing) {
      if (!step.operationId.startsWith('zapret-watchdog-')) {
        return;
      }
      _completedProbeOpIds.clear();
      state = state.copyWith(
        autoProbeSteps: const <pb.StepProgressEvent>[],
        activeProbeOperationId: step.operationId,
        isProbing: true,
      );
    }
    final String? activeOpId = state.activeProbeOperationId;
    if (activeOpId != null &&
        activeOpId.isNotEmpty &&
        step.operationId != activeOpId) {
      return;
    }

    final pb.ReasonCode stepReason = safeReasonCode(step.reasonCode);
    final pb.StepProgressEvent copiedStep = step.deepCopy()
      ..reasonCode = stepReason;

    final List<pb.StepProgressEvent> nextSteps =
        List<pb.StepProgressEvent>.from(state.autoProbeSteps);
    final int existingIdx = nextSteps.indexWhere(
      (pb.StepProgressEvent e) => e.stepId == copiedStep.stepId,
    );
    if (existingIdx >= 0) {
      if (copiedStep.reasonCode == pb.ReasonCode.REASON_CODE_UNSPECIFIED &&
          nextSteps[existingIdx].reasonCode !=
              pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        copiedStep.reasonCode = nextSteps[existingIdx].reasonCode;
      }
      nextSteps[existingIdx] = copiedStep;
    } else {
      nextSteps.add(copiedStep);
    }

    final bool isTerminal = copiedStep.finished || copiedStep.cancelled;
    if (isTerminal) {
      _completedProbeOpIds.add(copiedStep.operationId);
    }

    state = state.copyWith(
      autoProbeSteps: nextSteps,
      isProbing: !isTerminal,
      activeProbeOperationId: isTerminal ? null : copiedStep.operationId,
      clearActiveProbeOperationId: isTerminal,
    );

    if (copiedStep.finished && !copiedStep.cancelled) {
      unawaited(_refreshStatusAfterAutoProbe());
    }
  }

  Future<void> _refreshStatusAfterAutoProbe() async {
    try {
      await load();
    } catch (_) {
      // load() already records state.errorMessage and state.lastReasonCode.
    }
  }

  Future<void> _refreshStatusSilently() async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_statusEpoch;
    try {
      final pb.GetZapretStatusResponse resp = await client.getZapretStatus();
      if (_disposed || epoch != _statusEpoch) {
        return;
      }
      state = state.copyWith(status: resp.status.deepCopy());
    } catch (_) {
      // Silent background sync must not overwrite foreground action errors.
    }
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    if (!snap.hasZapret()) {
      return;
    }
    _statusEpoch++;
    state = state.copyWith(
      status: snap.zapret.deepCopy(),
      isLoading: false,
      clearErrorMessage: true,
      clearLastReasonCode: true,
    );
  }

  Future<pb.ZapretStatus> load() async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_statusEpoch;
    state = state.copyWith(
      isLoading: true,
      clearErrorMessage: true,
      clearLastReasonCode: true,
    );
    try {
      final pb.GetZapretStatusResponse resp = await client.getZapretStatus();
      if (epoch == _statusEpoch) {
        state = state.copyWith(
          status: resp.status.deepCopy(),
          isLoading: false,
          clearErrorMessage: true,
          clearLastReasonCode: true,
        );
      } else {
        state = state.copyWith(isLoading: false);
      }
      return state.status;
    } catch (err) {
      _recordError(err, isLoading: false);
      rethrow;
    }
  }

  Future<pb.ZapretStatus> setConfig({
    required String strategyId,
    required pb.ZapretGameFilterMode gameFilterMode,
    required pb.ZapretIpsetMode ipsetMode,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.SetZapretConfigResponse resp = await client.setZapretConfig(
        pb.SetZapretConfigRequest(
          strategyId: strategyId,
          gameFilterMode: gameFilterMode,
          ipsetMode: ipsetMode,
        ),
      );
      _statusEpoch++;
      state = state.copyWith(
        status: resp.status.deepCopy(),
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      return state.status;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }

  Future<pb.InstallOrUpdateZapretResponse> installOrUpdate({
    bool force = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_statusEpoch;
    state = state.copyWith(
      isLoading: true,
      clearErrorMessage: true,
      clearLastReasonCode: true,
    );
    try {
      final pb.InstallOrUpdateZapretResponse resp =
          await client.installOrUpdateZapret(force: force);
      if (epoch == _statusEpoch) {
        state = state.copyWith(
          status: resp.status.deepCopy(),
          isLoading: false,
          clearErrorMessage: true,
          clearLastReasonCode: true,
        );
      } else {
        state = state.copyWith(isLoading: false);
      }
      return resp;
    } catch (err) {
      _recordError(err, isLoading: false);
      rethrow;
    }
  }

  Future<pb.ZapretStatus> rollback() async {
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.RollbackZapretResponse resp = await client.rollbackZapret();
      _statusEpoch++;
      state = state.copyWith(
        status: resp.status.deepCopy(),
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      return state.status;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }

  Future<List<String>> readUserList() async {
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.ReadZapretUserListResponse resp =
          await client.readZapretUserList();
      final List<String> lines = List<String>.from(resp.lines);
      state = state.copyWith(
        userListLines: lines,
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      return lines;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }

  Future<int> writeUserList(List<String> lines) async {
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.WriteZapretUserListResponse resp =
          await client.writeZapretUserList(lines);
      state = state.copyWith(
        userListLines: List<String>.from(lines),
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      return resp.lineCount;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }

  Future<pb.StartZapretAutoProbeResponse> startAutoProbe() async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_probeEpoch;
    final String? prevOpId = state.activeProbeOperationId;
    if (prevOpId != null && prevOpId.isNotEmpty) {
      _ignoredProbeOpIds.add(prevOpId);
    }
    _completedProbeOpIds.clear();
    state = state.copyWith(
      autoProbeSteps: const <pb.StepProgressEvent>[],
      isProbing: true,
      clearActiveProbeOperationId: true,
      clearErrorMessage: true,
      clearLastReasonCode: true,
    );

    try {
      final pb.StartZapretAutoProbeResponse resp =
          await client.startZapretAutoProbe();
      if (_probeEpoch != epoch) {
        return resp;
      }
      final List<pb.StepProgressEvent> filteredSteps = state.autoProbeSteps
          .where(
            (pb.StepProgressEvent s) => s.operationId == resp.operationId,
          )
          .toList();
      final bool alreadyCompleted =
          _completedProbeOpIds.contains(resp.operationId);
      state = state.copyWith(
        autoProbeSteps: filteredSteps,
        isProbing: !alreadyCompleted,
        activeProbeOperationId: alreadyCompleted ? null : resp.operationId,
        clearActiveProbeOperationId: alreadyCompleted,
      );
      return resp;
    } catch (err) {
      if (_probeEpoch == epoch) {
        _recordError(
          err,
          isProbing: false,
          clearActiveProbeOperationId: true,
        );
      }
      rethrow;
    }
  }

  Future<bool> cancelAutoProbe() async {
    final String? opId = state.activeProbeOperationId;
    if (opId == null || opId.isEmpty) {
      if (state.isProbing) {
        state = state.copyWith(isProbing: false);
        await _refreshStatusAfterAutoProbe();
      }
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.CancelStepOperationResponse resp =
          await client.cancelStepOperation(opId);
      _ignoredProbeOpIds.add(opId);
      state = state.copyWith(
        isProbing: false,
        clearActiveProbeOperationId: true,
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      if (!resp.cancelled) {
        await _refreshStatusAfterAutoProbe();
      }
      return resp.cancelled;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }

  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() async {
    final EngineClient client = ref.read(engineClientProvider);
    try {
      final pb.ClearDiscordCacheResponse resp =
          await client.clearDiscordCache();
      state = state.copyWith(
        lastDiscordClear: resp,
        clearErrorMessage: true,
        clearLastReasonCode: true,
      );
      return resp;
    } catch (err) {
      _recordError(err);
      rethrow;
    }
  }
}
