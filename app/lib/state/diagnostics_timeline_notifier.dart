import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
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
    this.errorMessage,
  });

  final List<pb.StepProgressEvent> steps;
  final String? activeOperationId;
  final bool isRunning;
  final int totalSteps;
  final pb.ResetNetworkResponse? lastNetworkReset;
  final pb.ExportDiagnosticsResponse? lastExport;
  final String? errorMessage;

  DiagnosticsState copyWith({
    List<pb.StepProgressEvent>? steps,
    String? activeOperationId,
    bool clearActiveOperationId = false,
    bool? isRunning,
    int? totalSteps,
    pb.ResetNetworkResponse? lastNetworkReset,
    pb.ExportDiagnosticsResponse? lastExport,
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
        errorMessage,
      );
}

/// Manages 6-step Diagnostics, `ResetNetwork`, and masked `ExportDiagnostics`.
class DiagnosticsNotifier extends Notifier<DiagnosticsState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;

  @override
  DiagnosticsState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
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
    final List<pb.StepProgressEvent> nextSteps =
        List<pb.StepProgressEvent>.from(state.steps);
    final int idx = nextSteps.indexWhere(
      (pb.StepProgressEvent e) => e.stepId == step.stepId,
    );
    if (idx >= 0) {
      nextSteps[idx] = step.deepCopy();
    } else {
      nextSteps.add(step.deepCopy());
    }
    state = state.copyWith(
      steps: nextSteps,
      isRunning: !step.finished && !step.cancelled,
      activeOperationId:
          step.finished || step.cancelled ? null : step.operationId,
      clearActiveOperationId: step.finished || step.cancelled,
      totalSteps: step.totalSteps > 0 ? step.totalSteps : state.totalSteps,
    );
  }

  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.StartDiagnosticsResponse resp = await client.startDiagnostics();
    state = state.copyWith(
      steps: const <pb.StepProgressEvent>[],
      isRunning: true,
      activeOperationId: resp.operationId,
      totalSteps: resp.totalSteps > 0 ? resp.totalSteps : 6,
      clearErrorMessage: true,
    );
    return resp;
  }

  Future<bool> cancelDiagnostics() async {
    final String? opId = state.activeOperationId;
    if (opId == null || opId.isEmpty) {
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CancelStepOperationResponse resp =
        await client.cancelStepOperation(opId);
    if (resp.cancelled) {
      state = state.copyWith(
        isRunning: false,
        clearActiveOperationId: true,
      );
    }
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
