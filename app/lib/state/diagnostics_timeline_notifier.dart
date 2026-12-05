import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import '../data/engine_client/windows_service_restarter.dart';
import 'providers.dart';

/// Immutable 6-step Diagnostics, Network Reset, and Export state.
@immutable
class DiagnosticsState {
  const DiagnosticsState({
    this.steps = const <pb.StepProgressEvent>[],
    this.activeOperationId,
    this.isRunning = false,
    this.totalSteps = 6,
    this.lastNetworkReset,
    this.lastExport,
    this.isRestartingService = false,
    this.lastServiceRestartSucceeded,
    this.lastServiceRestartFailureKind,
    this.lastServiceRestartError,
    this.errorMessage,
  });

  final List<pb.StepProgressEvent> steps;
  final String? activeOperationId;
  final bool isRunning;
  final int totalSteps;
  final pb.ResetNetworkResponse? lastNetworkReset;
  final pb.ExportDiagnosticsResponse? lastExport;
  final bool isRestartingService;
  final bool? lastServiceRestartSucceeded;
  final ServiceRestartFailureKind? lastServiceRestartFailureKind;
  final String? lastServiceRestartError;
  final String? errorMessage;

  DiagnosticsState copyWith({
    List<pb.StepProgressEvent>? steps,
    String? activeOperationId,
    bool clearActiveOperationId = false,
    bool? isRunning,
    int? totalSteps,
    pb.ResetNetworkResponse? lastNetworkReset,
    pb.ExportDiagnosticsResponse? lastExport,
    bool? isRestartingService,
    bool? lastServiceRestartSucceeded,
    ServiceRestartFailureKind? lastServiceRestartFailureKind,
    String? lastServiceRestartError,
    bool clearServiceRestartStatus = false,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return DiagnosticsState(
      steps: steps ?? this.steps,
      activeOperationId: clearActiveOperationId
          ? null
          : (activeOperationId ?? this.activeOperationId),
      isRunning: isRunning ?? this.isRunning,
      totalSteps: totalSteps ?? this.totalSteps,
      lastNetworkReset: lastNetworkReset ?? this.lastNetworkReset,
      lastExport: lastExport ?? this.lastExport,
      isRestartingService: isRestartingService ?? this.isRestartingService,
      lastServiceRestartSucceeded: clearServiceRestartStatus
          ? null
          : (lastServiceRestartSucceeded ?? this.lastServiceRestartSucceeded),
      lastServiceRestartFailureKind: clearServiceRestartStatus
          ? null
          : (lastServiceRestartFailureKind ??
              this.lastServiceRestartFailureKind),
      lastServiceRestartError: clearServiceRestartStatus
          ? null
          : (lastServiceRestartError ?? this.lastServiceRestartError),
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is DiagnosticsState &&
            listEquals(other.steps, steps) &&
            other.activeOperationId == activeOperationId &&
            other.isRunning == isRunning &&
            other.totalSteps == totalSteps &&
            other.lastNetworkReset == lastNetworkReset &&
            other.lastExport == lastExport &&
            other.isRestartingService == isRestartingService &&
            other.lastServiceRestartSucceeded == lastServiceRestartSucceeded &&
            other.lastServiceRestartFailureKind ==
                lastServiceRestartFailureKind &&
            other.lastServiceRestartError == lastServiceRestartError &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode => Object.hash(
        Object.hashAll(steps),
        activeOperationId,
        isRunning,
        totalSteps,
        lastNetworkReset,
        lastExport,
        isRestartingService,
        lastServiceRestartSucceeded,
        lastServiceRestartFailureKind,
        lastServiceRestartError,
        errorMessage,
      );
}

/// Manages 6-step Diagnostics, `ResetNetwork`, and masked `ExportDiagnostics`.
class DiagnosticsNotifier extends Notifier<DiagnosticsState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  final Set<String> _ignoredOpIds = <String>{};
  final Set<String> _completedOpIds = <String>{};
  int _diagEpoch = 0;
  bool _startingDiagnostics = false;

  @override
  DiagnosticsState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _ignoredOpIds.clear();
    _completedOpIds.clear();
    _diagEpoch = 0;
    _startingDiagnostics = false;
    _eventsSub = client.events.listen(_handleEvent);

    ref.onDispose(() {
      _eventsSub?.cancel();
    });

    return const DiagnosticsState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() != pb.EngineEvent_Payload.stepProgress) {
      return;
    }
    final pb.StepProgressEvent step = event.stepProgress;
    if (step.taskKind != pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS) {
      return;
    }
    if (step.operationId.isNotEmpty &&
        _ignoredOpIds.contains(step.operationId)) {
      return;
    }
    final String? activeOpId = state.activeOperationId;
    if (activeOpId != null &&
        activeOpId.isNotEmpty &&
        step.operationId != activeOpId) {
      return;
    }

    final pb.ReasonCode stepReason = safeReasonCode(step.reasonCode);
    final pb.StepProgressEvent copiedStep = step.deepCopy()
      ..reasonCode = stepReason;

    final List<pb.StepProgressEvent> nextSteps =
        List<pb.StepProgressEvent>.from(state.steps);
    final int idx = nextSteps.indexWhere(
      (pb.StepProgressEvent e) => e.stepId == copiedStep.stepId,
    );
    if (idx >= 0) {
      if (copiedStep.reasonCode == pb.ReasonCode.REASON_CODE_UNSPECIFIED &&
          nextSteps[idx].reasonCode !=
              pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        copiedStep.reasonCode = nextSteps[idx].reasonCode;
      }
      nextSteps[idx] = copiedStep;
    } else {
      nextSteps.add(copiedStep);
    }

    final bool isTerminal = copiedStep.finished || copiedStep.cancelled;
    if (isTerminal && copiedStep.operationId.isNotEmpty) {
      _completedOpIds.add(copiedStep.operationId);
    }

    final bool nextIsRunning =
        _startingDiagnostics ? state.isRunning : !isTerminal;
    final String? nextOpId;
    final bool clearOpId;
    if (_startingDiagnostics) {
      nextOpId = activeOpId;
      clearOpId = activeOpId == null;
    } else if (isTerminal) {
      nextOpId = null;
      clearOpId = true;
    } else {
      nextOpId = copiedStep.operationId.isNotEmpty
          ? copiedStep.operationId
          : activeOpId;
      clearOpId = nextOpId == null;
    }

    state = state.copyWith(
      steps: nextSteps,
      isRunning: nextIsRunning,
      activeOperationId: nextOpId,
      clearActiveOperationId: clearOpId,
      totalSteps:
          copiedStep.totalSteps > 0 ? copiedStep.totalSteps : state.totalSteps,
    );
  }

  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_diagEpoch;
    final String? prevOpId = state.activeOperationId;
    final List<String> prevStepOpIds = state.steps
        .map((pb.StepProgressEvent s) => s.operationId)
        .where((String id) => id.isNotEmpty)
        .toList(growable: false);
    _completedOpIds.clear();
    _startingDiagnostics = true;
    state = state.copyWith(
      steps: const <pb.StepProgressEvent>[],
      isRunning: true,
      clearActiveOperationId: true,
      clearErrorMessage: true,
    );

    try {
      final pb.StartDiagnosticsResponse resp = await client.startDiagnostics();
      if (_diagEpoch != epoch) {
        return resp;
      }
      _startingDiagnostics = false;
      if (prevOpId != null &&
          prevOpId.isNotEmpty &&
          prevOpId != resp.operationId) {
        _ignoredOpIds.add(prevOpId);
      }
      for (final String oldId in prevStepOpIds) {
        if (oldId != resp.operationId) {
          _ignoredOpIds.add(oldId);
        }
      }
      if (resp.operationId.isNotEmpty) {
        _ignoredOpIds.remove(resp.operationId);
      }
      final List<pb.StepProgressEvent> filteredSteps = state.steps
          .where(
            (pb.StepProgressEvent s) =>
                resp.operationId.isEmpty || s.operationId == resp.operationId,
          )
          .toList(growable: false);
      final bool alreadyCompleted =
          (resp.operationId.isNotEmpty &&
                  _completedOpIds.contains(resp.operationId)) ||
              filteredSteps.any(
                (pb.StepProgressEvent s) => s.finished || s.cancelled,
              );
      final int? eventTotalSteps =
          filteredSteps.isNotEmpty && filteredSteps.last.totalSteps > 0
              ? filteredSteps.last.totalSteps
              : null;
      state = state.copyWith(
        steps: filteredSteps,
        isRunning: !alreadyCompleted,
        activeOperationId: alreadyCompleted ? null : resp.operationId,
        clearActiveOperationId: alreadyCompleted,
        totalSteps: resp.totalSteps > 0
            ? resp.totalSteps
            : (eventTotalSteps ?? 6),
        clearErrorMessage: true,
      );
      return resp;
    } catch (_) {
      if (_diagEpoch == epoch) {
        _startingDiagnostics = false;
        state = state.copyWith(
          steps: const <pb.StepProgressEvent>[],
          isRunning: false,
          clearActiveOperationId: true,
        );
      }
      rethrow;
    }
  }

  Future<bool> cancelDiagnostics() async {
    final String? opId = state.activeOperationId;
    if (opId == null || opId.isEmpty) {
      if (state.isRunning) {
        state = state.copyWith(
          isRunning: false,
          clearActiveOperationId: true,
        );
      }
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CancelStepOperationResponse resp =
        await client.cancelStepOperation(opId);
    _ignoredOpIds.add(opId);
    state = state.copyWith(
      isRunning: false,
      clearActiveOperationId: true,
    );
    return resp.cancelled;
  }

  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true}) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.ResetNetworkResponse resp =
        await client.resetNetwork(confirmed: confirmed);
    state = state.copyWith(lastNetworkReset: resp);
    return resp;
  }

  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.ExportDiagnosticsResponse resp =
        await client.exportDiagnostics(includeLogs: includeLogs);
    state = state.copyWith(lastExport: resp);
    return resp;
  }

  Future<bool> restartService() async {
    if (state.isRestartingService) {
      return false;
    }
    state = state.copyWith(
      isRestartingService: true,
      clearServiceRestartStatus: true,
    );
    final EngineClient client = ref.read(engineClientProvider);
    try {
      await client.restartDaemon();
      state = state.copyWith(
        isRestartingService: false,
        lastServiceRestartSucceeded: true,
      );
      return true;
    } on ServiceRestartException catch (err) {
      state = state.copyWith(
        isRestartingService: false,
        lastServiceRestartSucceeded: false,
        lastServiceRestartFailureKind: err.kind,
        lastServiceRestartError: err.message,
      );
      return false;
    } on EngineRpcException catch (err) {
      state = state.copyWith(
        isRestartingService: false,
        lastServiceRestartSucceeded: false,
        lastServiceRestartError: err.message,
      );
      return false;
    } catch (err) {
      state = state.copyWith(
        isRestartingService: false,
        lastServiceRestartSucceeded: false,
        lastServiceRestartError: err.toString(),
      );
      return false;
    }
  }

  void clearServiceRestartStatus() {
    state = state.copyWith(clearServiceRestartStatus: true);
  }
}

/// Immutable Timeline journal state.
@immutable
class TimelineState {
  const TimelineState({
    this.entries = const <pb.TimelineEntry>[],
    this.isLoading = false,
    this.hasMore = false,
    this.errorMessage,
  });

  final List<pb.TimelineEntry> entries;
  final bool isLoading;
  final bool hasMore;
  final String? errorMessage;

  TimelineState copyWith({
    List<pb.TimelineEntry>? entries,
    bool? isLoading,
    bool? hasMore,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return TimelineState(
      entries: entries ?? this.entries,
      isLoading: isLoading ?? this.isLoading,
      hasMore: hasMore ?? this.hasMore,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is TimelineState &&
            listEquals(other.entries, entries) &&
            other.isLoading == isLoading &&
            other.hasMore == hasMore &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode =>
      Object.hash(Object.hashAll(entries), isLoading, hasMore, errorMessage);
}

/// Manages FSM transition and Watchdog timeline feed.
class TimelineNotifier extends Notifier<TimelineState> {
  static const int _maxEntries = 256;

  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;

  @override
  TimelineState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return const TimelineState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() != pb.EngineEvent_Payload.timelineEvent) {
      return;
    }
    final pb.TimelineEntry incoming = event.timelineEvent.entry.deepCopy();
    final List<pb.TimelineEntry> next = List<pb.TimelineEntry>.from(
      state.entries.where((pb.TimelineEntry e) => e.id != incoming.id),
    )..insert(0, incoming);
    if (next.length > _maxEntries) {
      next.removeRange(_maxEntries, next.length);
    }
    state = state.copyWith(entries: next);
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    final List<pb.TimelineEntry> next = snap.recentTimeline
        .map((pb.TimelineEntry e) => e.deepCopy())
        .toList(growable: false);
    state = state.copyWith(
      entries: next,
      isLoading: false,
      clearErrorMessage: true,
    );
  }

  Future<List<pb.TimelineEntry>> load({
    int limit = 50,
    Int64? beforeId,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.GetTimelineResponse resp = await client.getTimeline(
        limit: limit,
        beforeId: beforeId,
      );
      final List<pb.TimelineEntry> next = resp.entries
          .map((pb.TimelineEntry e) => e.deepCopy())
          .toList(growable: false);
      state = state.copyWith(
        entries: beforeId != null && beforeId > Int64.ZERO
            ? <pb.TimelineEntry>[...state.entries, ...next]
            : next,
        isLoading: false,
        hasMore: next.length >= limit,
      );
      return next;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }
}
