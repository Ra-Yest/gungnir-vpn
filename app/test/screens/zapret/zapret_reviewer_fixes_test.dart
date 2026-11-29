import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/zapret/zapret.dart';

import '../../components/test_harness.dart';

class _AutoProbeCompletionSimClient extends SimEngineClient {
  _AutoProbeCompletionSimClient({
    this.installed = true,
    this.emptyManifest = false,
    this.gameFilterUnspecified = false,
    this.probeWinningStrategyId = 'general_alt',
    this.emitEventsBeforeStartReturns = false,
    this.completeBeforeStartReturns = false,
  }) {
    _customStatus = pb.ZapretStatus(
      installed: installed,
      version: installed ? 'v1.10.4' : '',
      running: installed,
      activeStrategyId:
          installed && !emptyManifest ? 'general' : '',
      strategies: emptyManifest
          ? const <pb.ZapretStrategy>[]
          : <pb.ZapretStrategy>[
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
      gameFilterMode: gameFilterUnspecified
          ? pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_UNSPECIFIED
          : pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
      ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
    );
  }

  final bool installed;
  final bool emptyManifest;
  final bool gameFilterUnspecified;
  final String probeWinningStrategyId;
  final bool emitEventsBeforeStartReturns;
  final bool completeBeforeStartReturns;

  late pb.ZapretStatus _customStatus;
  final StreamController<pb.EngineEvent> _customEvents =
      StreamController<pb.EngineEvent>.broadcast();

  int getStatusCalls = 0;
  int autoProbeCalls = 0;
  final List<pb.SetZapretConfigRequest> configRequests =
      <pb.SetZapretConfigRequest>[];
  int _opSeq = 0;

  @override
  Stream<pb.EngineEvent> get events => _customEvents.stream;

  void emitEvent(pb.EngineEvent event) {
    if (!_customEvents.isClosed) {
      _customEvents.add(event);
    }
  }

  void setCustomLastError(String error) {
    _customStatus.lastError = error;
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    getStatusCalls++;
    return pb.GetZapretStatusResponse(status: _customStatus.deepCopy());
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) async {
    configRequests.add(request.deepCopy());
    _customStatus.activeStrategyId = request.strategyId;
    _customStatus.gameFilterMode = request.gameFilterMode;
    _customStatus.ipsetMode = request.ipsetMode;
    return pb.SetZapretConfigResponse(status: _customStatus.deepCopy());
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() async {
    autoProbeCalls++;
    final String opId = 'probe-op-${++_opSeq}';
    if (emitEventsBeforeStartReturns) {
      emitEvent(
        pb.EngineEvent(
          stepProgress: pb.StepProgressEvent(
            operationId: opId,
            taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
            stepId: 'general_alt',
            title: 'General ALT',
            status: pb.StepStatus.STEP_STATUS_RUNNING,
          ),
        ),
      );
      if (completeBeforeStartReturns) {
        _customStatus.activeStrategyId = probeWinningStrategyId;
        emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: opId,
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'general_alt',
              title: 'General ALT',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: true,
            ),
          ),
        );
      }
    }
    return pb.StartZapretAutoProbeResponse(
      operationId: opId,
      totalSteps: 1,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    return pb.CancelStepOperationResponse(cancelled: true);
  }

  @override
  Future<void> dispose() async {
    await _customEvents.close();
    await super.dispose();
  }
}

Widget _buildApp(EngineClient client) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
    child: buildComponentTestApp(
      viewportSize: const Size(960, 1200),
      child: const ZapretScreen(),
    ),
  );
}

void main() {
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('Zapret reviewer fixes', () {
    testWidgets(
      'auto-probe completion refreshes status and updates activeStrategyId in UI',
      (WidgetTester tester) async {
        final _AutoProbeCompletionSimClient client =
            _AutoProbeCompletionSimClient(
          probeWinningStrategyId: 'general_alt',
        );
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildApp(client));
        await tester.pumpAndSettle();

        final int initialStatusCalls = client.getStatusCalls;

        await tester.ensureVisible(find.byKey(ZapretScreen.autoProbeButtonKey));
        await tester.tap(find.byKey(ZapretScreen.autoProbeButtonKey));
        await tester.pumpAndSettle();

        // Simulate daemon committing winning strategy and emitting terminal event.
        client._customStatus.activeStrategyId = 'general_alt';
        client.emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: 'probe-op-1',
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'general_alt',
              title: 'General ALT',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(client.getStatusCalls, greaterThan(initialStatusCalls));

        // Subsequent config change must preserve the newly selected strategyId.
        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();

        expect(client.configRequests, isNotEmpty);
        expect(client.configRequests.last.strategyId, 'general_alt');
      },
    );

    test(
      'ZapretNotifier preserves early steps, avoids overwriting completed probe, and ignores stale operationId',
      () async {
        final _AutoProbeCompletionSimClient client =
            _AutoProbeCompletionSimClient(
          emitEventsBeforeStartReturns: true,
          completeBeforeStartReturns: true,
        );
        addTearDown(client.dispose);

        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(container.dispose);

        final ZapretNotifier notifier =
            container.read(zapretProvider.notifier);
        await notifier.load();

        // Start probe where events arrive & finish before startZapretAutoProbe() resolves.
        await notifier.startAutoProbe();
        await Future<void>.delayed(Duration.zero);

        final ZapretState state = container.read(zapretProvider);
        expect(state.isProbing, isFalse);
        expect(state.autoProbeSteps, hasLength(1));
        expect(state.autoProbeSteps.first.stepId, 'general_alt');
        expect(state.status.activeStrategyId, 'general_alt');

        // Stale event from an unrelated/cancelled operationId must be ignored.
        client.emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: 'stale-op-999',
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'stale_step',
              title: 'Stale',
              status: pb.StepStatus.STEP_STATUS_RUNNING,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        expect(
          container
              .read(zapretProvider)
              .autoProbeSteps
              .any((pb.StepProgressEvent e) => e.stepId == 'stale_step'),
          isFalse,
        );
      },
    );

    testWidgets(
      'GameFilter defaults to OFF when UNSPECIFIED',
      (WidgetTester tester) async {
        final _AutoProbeCompletionSimClient client =
            _AutoProbeCompletionSimClient(gameFilterUnspecified: true);
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildApp(client));
        await tester.pumpAndSettle();

        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();

        expect(client.configRequests, hasLength(1));
        expect(
          client.configRequests.last.gameFilterMode,
          pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
        );
      },
    );

    testWidgets(
      'disables strategy-dependent controls when uninstalled or manifest is empty',
      (WidgetTester tester) async {
        final _AutoProbeCompletionSimClient client =
            _AutoProbeCompletionSimClient(
          installed: false,
          emptyManifest: true,
        );
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildApp(client));
        await tester.pumpAndSettle();

        final FilledButton autoProbeBtn = tester.widget<FilledButton>(
          find.byKey(ZapretScreen.autoProbeButtonKey),
        );
        expect(autoProbeBtn.onPressed, isNull);

        final ChoiceChip ipsetAllChip = tester.widget<ChoiceChip>(
          find.byKey(ZapretScreen.ipsetAllKey),
        );
        expect(ipsetAllChip.onSelected, isNull);

        await tester.ensureVisible(find.byKey(ZapretScreen.gameFilterFullKey));
        await tester.tap(find.byKey(ZapretScreen.gameFilterFullKey));
        await tester.pumpAndSettle();

        expect(client.configRequests, isEmpty);
        expect(client.autoProbeCalls, 0);
      },
    );

    testWidgets(
      'dismissed state error reappears when error clears and recurs',
      (WidgetTester tester) async {
        final _AutoProbeCompletionSimClient client =
            _AutoProbeCompletionSimClient();
        client.setCustomLastError('transient zapret error');
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildApp(client));
        await tester.pumpAndSettle();

        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);

        // Dismiss the InlineNotice.
        await tester.tap(
          find.descendant(
            of: find.byKey(ZapretScreen.errorNoticeKey),
            matching: find.byIcon(Icons.close),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.byKey(ZapretScreen.errorNoticeKey), findsNothing);

        // Clear the error via a successful config update, then trigger the same error again.
        client.setCustomLastError('');
        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();

        client.setCustomLastError('transient zapret error');
        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetListKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetListKey));
        await tester.pumpAndSettle();

        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);
      },
    );
  });
}
