import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';

class _ZapretT18bSimClient extends SimEngineClient {
  _ZapretT18bSimClient() {
    _status = pb.ZapretStatus(
      installed: true,
      version: 'v1.10.4',
      running: true,
      activeStrategyId: 'general',
      strategies: <pb.ZapretStrategy>[
        pb.ZapretStrategy(
          id: 'general',
          displayName: 'General',
          recommended: true,
        ),
        pb.ZapretStrategy(
          id: 'general_alt',
          displayName: 'General ALT',
        ),
      ],
      gameFilterMode: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
      ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
    );
  }

  late pb.ZapretStatus _status;
  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();
  final StreamController<pb.GetSnapshotResponse> _resyncController =
      StreamController<pb.GetSnapshotResponse>.broadcast();

  int getZapretStatusCalls = 0;
  bool nextCancelReturns = true;
  Completer<pb.GetZapretStatusResponse>? pendingLoadCompleter;
  EngineRpcException? nextSetConfigError;
  EngineRpcException? nextWriteUserListError;

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  @override
  Stream<pb.GetSnapshotResponse> get resyncSnapshots =>
      _resyncController.stream;

  pb.ZapretStatus get mutableStatus => _status;

  void emitEvent(pb.EngineEvent event) {
    if (!_eventsController.isClosed) {
      _eventsController.add(event);
    }
  }

  void emitResyncSnapshot(pb.ZapretStatus snapshotStatus) {
    if (!_resyncController.isClosed) {
      _resyncController.add(
        pb.GetSnapshotResponse(zapret: snapshotStatus.deepCopy()),
      );
    }
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    getZapretStatusCalls++;
    final Completer<pb.GetZapretStatusResponse>? completer =
        pendingLoadCompleter;
    if (completer != null) {
      pendingLoadCompleter = null;
      return completer.future;
    }
    return pb.GetZapretStatusResponse(status: _status.deepCopy());
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) async {
    final EngineRpcException? err = nextSetConfigError;
    if (err != null) {
      nextSetConfigError = null;
      throw err;
    }
    _status.activeStrategyId = request.strategyId;
    _status.gameFilterMode = request.gameFilterMode;
    _status.ipsetMode = request.ipsetMode;
    return pb.SetZapretConfigResponse(status: _status.deepCopy());
  }

  @override
  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  ) async {
    final EngineRpcException? err = nextWriteUserListError;
    if (err != null) {
      nextWriteUserListError = null;
      throw err;
    }
    return super.writeZapretUserList(lines);
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() async {
    return pb.StartZapretAutoProbeResponse(
      operationId: 'probe-op-gap-1',
      totalSteps: 2,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    return pb.CancelStepOperationResponse(cancelled: nextCancelReturns);
  }

  @override
  Future<void> dispose() async {
    await _eventsController.close();
    await _resyncController.close();
    await super.dispose();
  }
}

void main() {
  group('ZapretNotifier T-18b fixes', () {
    test('Watchdog selection shows progress and refreshes the winner', () async {
      final _ZapretT18bSimClient client = _ZapretT18bSimClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[engineClientProvider.overrideWithValue(client)],
      );
      addTearDown(() async {
        container.dispose();
        await client.dispose();
      });
      await container.read(zapretProvider.notifier).load();
      const String id = 'zapret-watchdog-123-1';
      final pb.StepProgressEvent step = pb.StepProgressEvent(
        operationId: id,
        taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
        stepId: 'general_alt',
        status: pb.StepStatus.STEP_STATUS_RUNNING,
      );
      client.emitEvent(pb.EngineEvent(stepProgress: step));
      await Future<void>.delayed(Duration.zero);
      expect(container.read(zapretProvider).activeProbeOperationId, id);
      expect(container.read(zapretProvider).isProbing, isTrue);
      client.mutableStatus.activeStrategyId = 'general_alt';
      client.emitEvent(
        pb.EngineEvent(
          stepProgress: step.deepCopy()
            ..status = pb.StepStatus.STEP_STATUS_PASSED
            ..finished = true,
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(zapretProvider).isProbing, isFalse);
      expect(container.read(zapretProvider).status.activeStrategyId, 'general_alt');
    });

    test(
      'C-IPC-WIRE: EventGap drops terminal StepProgressEvent -> cancelAutoProbe(cancelled: false) exits isProbing and refreshes ZapretStatus',
      () async {
        final _ZapretT18bSimClient client = _ZapretT18bSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final ZapretNotifier notifier =
            container.read(zapretProvider.notifier);
        await notifier.load();
        expect(container.read(zapretProvider).status.activeStrategyId, 'general');

        // 1. Start auto-probe and receive a non-terminal step event.
        await notifier.startAutoProbe();
        expect(container.read(zapretProvider).isProbing, isTrue);
        expect(
          container.read(zapretProvider).activeProbeOperationId,
          'probe-op-gap-1',
        );

        client.emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: 'probe-op-gap-1',
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'general_alt',
              title: 'General ALT',
              status: pb.StepStatus.STEP_STATUS_RUNNING,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);
        expect(container.read(zapretProvider).autoProbeSteps, hasLength(1));

        // 2. Daemon finishes probe with winning strategy, but terminal event is
        // lost during EventGap; resync snapshot delivers updated ZapretStatus.
        client.mutableStatus.activeStrategyId = 'general_alt';
        client.emitResyncSnapshot(client.mutableStatus);
        await Future<void>.delayed(Duration.zero);

        // applySnapshot must preserve the up-to-date ZapretStatus while probing.
        expect(
          container.read(zapretProvider).status.activeStrategyId,
          'general_alt',
        );

        // 3. User clicks Cancel; daemon reports cancelled=false (already done).
        client.nextCancelReturns = false;
        final int statusCallsBeforeCancel = client.getZapretStatusCalls;
        final bool cancelled = await notifier.cancelAutoProbe();

        expect(cancelled, isFalse);
        final ZapretState afterCancel = container.read(zapretProvider);
        expect(afterCancel.isProbing, isFalse);
        expect(afterCancel.activeProbeOperationId, isNull);
        expect(
          client.getZapretStatusCalls,
          greaterThan(statusCallsBeforeCancel),
        );
        expect(afterCancel.status.activeStrategyId, 'general_alt');
      },
    );

    test(
      'C-IPC-WIRE: applySnapshot updates ZapretStatus while isProbing and is not overwritten by stale in-flight load',
      () async {
        final _ZapretT18bSimClient client = _ZapretT18bSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final ZapretNotifier notifier =
            container.read(zapretProvider.notifier);
        await notifier.load();
        await notifier.startAutoProbe();

        final Completer<pb.GetZapretStatusResponse> staleLoadCompleter =
            Completer<pb.GetZapretStatusResponse>();
        client.pendingLoadCompleter = staleLoadCompleter;
        final Future<pb.ZapretStatus> staleLoadFuture = notifier.load();

        // Snapshot arrives with newer activeStrategyId before stale load resolves.
        client.mutableStatus.activeStrategyId = 'general_alt';
        notifier.applySnapshot(
          pb.GetSnapshotResponse(zapret: client.mutableStatus.deepCopy()),
        );
        expect(
          container.read(zapretProvider).status.activeStrategyId,
          'general_alt',
        );

        // Stale load completes with old strategyId; must not clobber snapshot.
        staleLoadCompleter.complete(
          pb.GetZapretStatusResponse(
            status: pb.ZapretStatus(
              installed: true,
              version: 'v1.10.4',
              running: true,
              activeStrategyId: 'general',
            ),
          ),
        );
        await staleLoadFuture;

        expect(
          container.read(zapretProvider).status.activeStrategyId,
          'general_alt',
        );
        expect(container.read(zapretProvider).isLoading, isFalse);
      },
    );

    test(
      'C-REASONS-ART: preserves StepProgressEvent.reasonCode, records EngineRpcException reasonCode & clean message, and clears on dismiss/success',
      () async {
        final _ZapretT18bSimClient client = _ZapretT18bSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        final ZapretNotifier notifier =
            container.read(zapretProvider.notifier);
        await notifier.load();

        // StepProgressEvent reasonCode is preserved in autoProbeSteps.
        await notifier.startAutoProbe();
        client.emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: 'probe-op-gap-1',
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'general_alt',
              title: 'General ALT',
              status: pb.StepStatus.STEP_STATUS_FAILED,
              reasonCode: pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
              finished: true,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        final ZapretState stepState = container.read(zapretProvider);
        expect(stepState.autoProbeSteps, hasLength(1));
        expect(
          stepState.autoProbeSteps.first.reasonCode,
          pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );

        // EngineRpcException stores reasonCode and clean message (no raw toString).
        client.nextSetConfigError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'некорректная конфигурация стратегии',
          reasonCode: pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
          requestId: 'req-42',
        );
        await expectLater(
          () => notifier.setConfig(
            strategyId: 'general',
            gameFilterMode:
                pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
            ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
          ),
          throwsA(isA<EngineRpcException>()),
        );

        final ZapretState errState = container.read(zapretProvider);
        expect(
          errState.lastReasonCode,
          pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );
        expect(errState.errorMessage, 'некорректная конфигурация стратегии');
        expect(errState.errorMessage, isNot(contains('EngineRpcException')));

        // Dismiss clears both lastReasonCode and errorMessage.
        notifier.dismissInlineNotice();
        final ZapretState dismissedState = container.read(zapretProvider);
        expect(
          dismissedState.lastReasonCode,
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );
        expect(dismissedState.errorMessage, isNull);

        // Another EngineRpcException then cleared on successful RPC.
        client.nextWriteUserListError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'invalid domain rule',
          reasonCode: pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );
        await expectLater(
          () => notifier.writeUserList(<String>['--bad']),
          throwsA(isA<EngineRpcException>()),
        );
        expect(
          container.read(zapretProvider).lastReasonCode,
          pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );

        await notifier.setConfig(
          strategyId: 'general',
          gameFilterMode: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
          ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
        );
        final ZapretState recoveredState = container.read(zapretProvider);
        expect(
          recoveredState.lastReasonCode,
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );
        expect(recoveredState.errorMessage, isNull);
      },
    );
  });
}
