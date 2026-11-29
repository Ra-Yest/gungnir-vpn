import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';

class _DiagRaceSimClient extends SimEngineClient {
  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();

  Completer<pb.StartDiagnosticsResponse>? pendingStartCompleter;
  Object? nextStartError;
  bool nextCancelReturns = true;
  final List<String> cancelledOpIds = <String>[];

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  void emitEvent(pb.EngineEvent event) {
    if (!_eventsController.isClosed) {
      _eventsController.add(event);
    }
  }

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    final Object? err = nextStartError;
    if (err != null) {
      nextStartError = null;
      throw err;
    }
    final Completer<pb.StartDiagnosticsResponse>? completer =
        pendingStartCompleter;
    if (completer != null) {
      pendingStartCompleter = null;
      return completer.future;
    }
    return pb.StartDiagnosticsResponse(
      operationId: 'diag-default',
      totalSteps: 6,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    cancelledOpIds.add(operationId);
    return pb.CancelStepOperationResponse(cancelled: nextCancelReturns);
  }

  @override
  Future<void> dispose() async {
    await _eventsController.close();
    await super.dispose();
  }
}

void main() {
  group('DiagnosticsNotifier C-IPC-WIRE (WIRE-3)', () {
    test(
      'preserves early StepProgressEvent arriving before startDiagnostics() resolves and respects finished=true',
      () async {
        final _DiagRaceSimClient client = _DiagRaceSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final DiagnosticsNotifier notifier =
            container.read(diagnosticsProvider.notifier);

        // Case A: Non-terminal early event arrives while startDiagnostics() is awaiting.
        final Completer<pb.StartDiagnosticsResponse> startCompleterA =
            Completer<pb.StartDiagnosticsResponse>();
        client.pendingStartCompleter = startCompleterA;

        final Future<pb.StartDiagnosticsResponse> startFutureA =
            notifier.startDiagnostics();

        expect(container.read(diagnosticsProvider).isRunning, isTrue);
        expect(container.read(diagnosticsProvider).steps, isEmpty);

        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(1),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-early-a',
              stepIndex: 1,
              totalSteps: 6,
              stepId: 'network',
              title: 'Сеть',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: false,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        startCompleterA.complete(
          pb.StartDiagnosticsResponse(
            operationId: 'diag-early-a',
            totalSteps: 6,
          ),
        );
        await startFutureA;

        final DiagnosticsState stateA = container.read(diagnosticsProvider);
        expect(stateA.steps, hasLength(1));
        expect(stateA.steps.first.stepId, 'network');
        expect(stateA.isRunning, isTrue);
        expect(stateA.activeOperationId, 'diag-early-a');

        // Case B: Terminal early event (finished=true) arrives before startDiagnostics() resolves.
        final Completer<pb.StartDiagnosticsResponse> startCompleterB =
            Completer<pb.StartDiagnosticsResponse>();
        client.pendingStartCompleter = startCompleterB;

        final Future<pb.StartDiagnosticsResponse> startFutureB =
            notifier.startDiagnostics();

        expect(container.read(diagnosticsProvider).isRunning, isTrue);
        expect(container.read(diagnosticsProvider).steps, isEmpty);

        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(2),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-early-b',
              stepIndex: 1,
              totalSteps: 6,
              stepId: 'network',
              title: 'Сеть',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: false,
            ),
          ),
        );
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(3),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-early-b',
              stepIndex: 6,
              totalSteps: 6,
              stepId: 'leaks',
              title: 'Утечки',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: true,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        startCompleterB.complete(
          pb.StartDiagnosticsResponse(
            operationId: 'diag-early-b',
            totalSteps: 6,
          ),
        );
        await startFutureB;

        final DiagnosticsState stateB = container.read(diagnosticsProvider);
        expect(stateB.steps, hasLength(2));
        expect(
          stateB.steps.map((pb.StepProgressEvent s) => s.stepId).toList(),
          <String>['network', 'leaks'],
        );
        expect(stateB.isRunning, isFalse);
        expect(stateB.activeOperationId, isNull);
      },
    );

    test(
      'ignores foreign operationId and non-diagnostics StepProgressEvent',
      () async {
        final _DiagRaceSimClient client = _DiagRaceSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final DiagnosticsNotifier notifier =
            container.read(diagnosticsProvider.notifier);

        final Completer<pb.StartDiagnosticsResponse> startCompleter =
            Completer<pb.StartDiagnosticsResponse>();
        client.pendingStartCompleter = startCompleter;

        final Future<pb.StartDiagnosticsResponse> startFuture =
            notifier.startDiagnostics();

        // Stray foreign diagnostics event while RPC is in-flight.
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(10),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-stale-old',
              stepIndex: 1,
              totalSteps: 6,
              stepId: 'stale',
              title: 'Stale Step',
              status: pb.StepStatus.STEP_STATUS_FAILED,
              finished: true,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        startCompleter.complete(
          pb.StartDiagnosticsResponse(
            operationId: 'diag-active-1',
            totalSteps: 6,
          ),
        );
        await startFuture;

        expect(container.read(diagnosticsProvider).steps, isEmpty);
        expect(container.read(diagnosticsProvider).isRunning, isTrue);
        expect(
          container.read(diagnosticsProvider).activeOperationId,
          'diag-active-1',
        );

        // Foreign diagnostics operationId while activeOperationId is set.
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(11),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-foreign-2',
              stepIndex: 2,
              totalSteps: 6,
              stepId: 'foreign',
              title: 'Foreign',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: true,
            ),
          ),
        );
        // Zapret auto-probe event must also be ignored.
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(12),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              operationId: 'diag-active-1',
              stepIndex: 1,
              totalSteps: 3,
              stepId: 'general',
              title: 'General',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: true,
            ),
          ),
        );
        // Matching diagnostics event succeeds.
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(13),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-active-1',
              stepIndex: 1,
              totalSteps: 6,
              stepId: 'network',
              title: 'Сеть',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: false,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        final DiagnosticsState state = container.read(diagnosticsProvider);
        expect(state.steps, hasLength(1));
        expect(state.steps.single.stepId, 'network');
        expect(state.isRunning, isTrue);
        expect(state.activeOperationId, 'diag-active-1');
      },
    );

    test(
      'cancelDiagnostics resets isRunning=false and activeOperationId=null even when cancelled=false after EventGap',
      () async {
        final _DiagRaceSimClient client = _DiagRaceSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final DiagnosticsNotifier notifier =
            container.read(diagnosticsProvider.notifier);

        await notifier.startDiagnostics();
        expect(container.read(diagnosticsProvider).isRunning, isTrue);
        expect(
          container.read(diagnosticsProvider).activeOperationId,
          'diag-default',
        );

        // Simulate EventGap dropping the terminal StepProgressEvent: daemon already finished.
        client.nextCancelReturns = false;
        final bool cancelled = await notifier.cancelDiagnostics();

        expect(cancelled, isFalse);
        expect(client.cancelledOpIds, <String>['diag-default']);
        final DiagnosticsState state = container.read(diagnosticsProvider);
        expect(state.isRunning, isFalse);
        expect(state.activeOperationId, isNull);
      },
    );

    test(
      'startDiagnostics resets isRunning=false when RPC throws',
      () async {
        final _DiagRaceSimClient client = _DiagRaceSimClient()
          ..nextStartError = const EngineRpcException(
            code: pb.ErrorCode.ERROR_CODE_INTERNAL,
            message: 'daemon busy',
            reasonCode: pb.ReasonCode.REASON_CODE_CORE_CRASH,
          );
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final DiagnosticsNotifier notifier =
            container.read(diagnosticsProvider.notifier);

        await expectLater(
          notifier.startDiagnostics(),
          throwsA(isA<EngineRpcException>()),
        );

        final DiagnosticsState state = container.read(diagnosticsProvider);
        expect(state.isRunning, isFalse);
        expect(state.activeOperationId, isNull);
      },
    );
  });
}
