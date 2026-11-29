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
    this.errorMessage,
  }) : status = status ?? pb.ZapretStatus();

  final pb.ZapretStatus status;
  final List<String> userListLines;
  final List<pb.StepProgressEvent> autoProbeSteps;
  final String? activeProbeOperationId;
  final bool isProbing;
  final bool isLoading;
  final pb.ClearDiscordCacheResponse? lastDiscordClear;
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

  @override
  ZapretState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();
    _ignoredProbeOpIds.clear();
    _completedProbeOpIds.clear();
    _probeEpoch = 0;

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return ZapretState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() != pb.EngineEvent_Payload.stepProgress) {
      return;
    }
    final pb.StepProgressEvent step = event.stepProgress;
    if (step.taskKind != pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE) {
      return;
    }
    if (!state.isProbing) {
      return;
    }
    if (_ignoredProbeOpIds.contains(step.operationId)) {
      return;
    }
    final String? activeOpId = state.activeProbeOperationId;
    if (activeOpId != null &&
        activeOpId.isNotEmpty &&
        step.operationId != activeOpId) {
      return;
    }

    final List<pb.StepProgressEvent> nextSteps =
        List<pb.StepProgressEvent>.from(state.autoProbeSteps);
    final int existingIdx = nextSteps.indexWhere(
      (pb.StepProgressEvent e) => e.stepId == step.stepId,
    );
    if (existingIdx >= 0) {
      nextSteps[existingIdx] = step.deepCopy();
    } else {
      nextSteps.add(step.deepCopy());
    }

    final bool isTerminal = step.finished || step.cancelled;
    if (isTerminal) {
      _completedProbeOpIds.add(step.operationId);
    }

    state = state.copyWith(
      autoProbeSteps: nextSteps,
      isProbing: !isTerminal,
      activeProbeOperationId: isTerminal ? null : step.operationId,
      clearActiveProbeOperationId: isTerminal,
    );

    if (step.finished && !step.cancelled) {
      unawaited(_refreshStatusAfterAutoProbe());
    }
  }

  Future<void> _refreshStatusAfterAutoProbe() async {
    try {
      await load();
    } catch (_) {
      // load() already records state.errorMessage.
    }
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    if (!snap.hasZapret()) {
      return;
    }
    state = state.copyWith(
      status: snap.zapret.deepCopy(),
      isLoading: false,
      clearErrorMessage: true,
    );
  }

  Future<pb.ZapretStatus> load() async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.GetZapretStatusResponse resp = await client.getZapretStatus();
      state = state.copyWith(status: resp.status.deepCopy(), isLoading: false);
      return state.status;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.ZapretStatus> setConfig({
    required String strategyId,
    required pb.ZapretGameFilterMode gameFilterMode,
    required pb.ZapretIpsetMode ipsetMode,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.SetZapretConfigResponse resp = await client.setZapretConfig(
      pb.SetZapretConfigRequest(
        strategyId: strategyId,
        gameFilterMode: gameFilterMode,
        ipsetMode: ipsetMode,
      ),
    );
    state = state.copyWith(status: resp.status.deepCopy());
    return state.status;
  }

  Future<pb.InstallOrUpdateZapretResponse> installOrUpdate({
    bool force = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.InstallOrUpdateZapretResponse resp =
          await client.installOrUpdateZapret(force: force);
      state = state.copyWith(status: resp.status.deepCopy(), isLoading: false);
      return resp;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.ZapretStatus> rollback() async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.RollbackZapretResponse resp = await client.rollbackZapret();
    state = state.copyWith(status: resp.status.deepCopy());
    return state.status;
  }

  Future<List<String>> readUserList() async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.ReadZapretUserListResponse resp =
        await client.readZapretUserList();
    final List<String> lines = List<String>.from(resp.lines);
    state = state.copyWith(userListLines: lines);
    return lines;
  }

  Future<int> writeUserList(List<String> lines) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.WriteZapretUserListResponse resp =
        await client.writeZapretUserList(lines);
    state = state.copyWith(userListLines: List<String>.from(lines));
    return resp.lineCount;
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
    } catch (_) {
      if (_probeEpoch == epoch) {
        state = state.copyWith(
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
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CancelStepOperationResponse resp =
        await client.cancelStepOperation(opId);
    if (resp.cancelled) {
      _ignoredProbeOpIds.add(opId);
      state = state.copyWith(
        isProbing: false,
        clearActiveProbeOperationId: true,
      );
    }
    return resp.cancelled;
  }

  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.ClearDiscordCacheResponse resp = await client.clearDiscordCache();
    state = state.copyWith(lastDiscordClear: resp);
    return resp;
  }
}
