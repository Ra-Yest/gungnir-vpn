import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/check/check.dart';

import '../../components/test_harness.dart';

class _CheckTestSimClient extends SimEngineClient {
  _CheckTestSimClient({
    super.stepDelay = const Duration(milliseconds: 5),
    List<pb.TimelineEntry>? initialTimeline,
  }) : _customTimeline = initialTimeline ?? const <pb.TimelineEntry>[];

  final List<pb.TimelineEntry> _customTimeline;

  int startDiagnosticsCalls = 0;
  int resetNetworkCalls = 0;
  int exportDiagnosticsCalls = 0;
  bool? lastExportIncludeLogs;
  final List<String> cancelledOperations = <String>[];
  Object? nextStartDiagnosticsError;
  Object? nextGetTimelineError;

  final StreamController<pb.EngineEvent> _mergedEvents =
      StreamController<pb.EngineEvent>.broadcast();
  StreamSubscription<pb.EngineEvent>? _superSub;

  @override
  Stream<pb.EngineEvent> get events {
    _superSub ??= super.events.listen(_mergedEvents.add);
    return _mergedEvents.stream;
  }

  void emitEvent(pb.EngineEvent event) {
    _mergedEvents.add(event);
  }

  @override
  Future<void> dispose() async {
    await _superSub?.cancel();
    await _mergedEvents.close();
    await super.dispose();
  }

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    startDiagnosticsCalls++;
    if (nextStartDiagnosticsError != null) {
      final Object err = nextStartDiagnosticsError!;
      nextStartDiagnosticsError = null;
      throw err;
    }
    return super.startDiagnostics();
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    cancelledOperations.add(operationId);
    return super.cancelStepOperation(operationId);
  }

  @override
  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true}) async {
    resetNetworkCalls++;
    return super.resetNetwork(confirmed: confirmed);
  }

  @override
  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  }) async {
    exportDiagnosticsCalls++;
    lastExportIncludeLogs = includeLogs;
    return super.exportDiagnostics(includeLogs: includeLogs);
  }

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) async {
    if (nextGetTimelineError != null) {
      final Object err = nextGetTimelineError!;
      nextGetTimelineError = null;
      throw err;
    }
    if (_customTimeline.isNotEmpty) {
      final Int64 before = beforeId ?? Int64.ZERO;
      final List<pb.TimelineEntry> filtered = _customTimeline
          .where((pb.TimelineEntry e) => before == Int64.ZERO || e.id < before)
          .take(limit)
          .map((pb.TimelineEntry e) => e.deepCopy())
          .toList(growable: false);
      return pb.GetTimelineResponse(entries: filtered);
    }
    return super.getTimeline(limit: limit, beforeId: beforeId);
  }
}

Future<ProviderContainer> _pumpCheckScreen(
  WidgetTester tester, {
  required _CheckTestSimClient client,
  pb.EngineStatus? initialStatus,
  bool autoLoadOnInit = true,
}) async {
  tester.view.physicalSize = const Size(960, 1100);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
  );
  addTearDown(client.dispose);
  addTearDown(container.dispose);

  await tester.runAsync(() => container.read(reasonsCatalogProvider.future));
  if (initialStatus != null) {
    container.read(connectionProvider.notifier).applySnapshot(
          pb.GetSnapshotResponse(
            status: initialStatus,
            recentTimeline: const <pb.TimelineEntry>[],
          ),
        );
  }

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: buildComponentTestApp(
        viewportSize: const Size(960, 1100),
        child: Scaffold(
          body: CheckScreen(autoLoadOnInit: autoLoadOnInit),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return container;
}

void main() {
  group('CheckScreen', () {
    testWidgets(
      'LeakCard respects Streamer Mode IP masking and toggles cleanly',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient();
        await _pumpCheckScreen(
          tester,
          client: client,
          initialStatus: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
            exitIp: '95.161.42.10',
            previousExitIp: '185.10.20.30',
            exitCountryCode: 'FI',
          ),
        );

        expect(find.byKey(CheckScreen.leakCardKey), findsOneWidget);
        expect(find.textContaining('95.161.42.10'), findsAtLeastNWidgets(1));
        expect(find.textContaining('185.10.20.30'), findsOneWidget);

        final Finder toggleBtn = find.descendant(
          of: find.byKey(CheckScreen.leakCardKey),
          matching: find.byType(IconButton),
        );
        await tester.tap(toggleBtn);
        await tester.pumpAndSettle();

        expect(find.textContaining('95.161.42.10'), findsNothing);
        expect(find.textContaining('185.10.20.30'), findsNothing);
        expect(find.textContaining('95.•••.•••.•••'), findsAtLeastNWidgets(1));
        expect(find.textContaining('185.•••.•••.•••'), findsOneWidget);
      },
    );

    testWidgets(
      'Diagnostics StepList supports starting and cancelling mid-run',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient(
          stepDelay: const Duration(milliseconds: 80),
        );
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.startDiagnosticsButtonKey));
        await tester.pump(const Duration(milliseconds: 95));

        expect(client.startDiagnosticsCalls, 1);
        expect(find.byKey(CheckScreen.diagnosticsStepListKey), findsOneWidget);

        final Finder cancelBtn = find.descendant(
          of: find.byKey(CheckScreen.diagnosticsStepListKey),
          matching: find.text('Отмена'),
        );
        expect(cancelBtn, findsOneWidget);
        await tester.tap(cancelBtn);
        await tester.pumpAndSettle(const Duration(milliseconds: 120));

        expect(client.cancelledOperations, isNotEmpty);
        expect(find.text('Запустить проверку'), findsOneWidget);
      },
    );

    testWidgets(
      'ResetNetwork opens ConfirmSheet and executes only on confirmation',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient();
        await _pumpCheckScreen(tester, client: client);

        final Finder resetBtn = find.byKey(CheckScreen.resetNetworkButtonKey);
        await tester.ensureVisible(resetBtn);
        await tester.tap(resetBtn);
        await tester.pumpAndSettle();

        expect(find.byType(ConfirmSheet), findsOneWidget);
        await tester.tap(find.text('Отмена').last);
        await tester.pumpAndSettle();
        expect(client.resetNetworkCalls, 0);

        await tester.tap(resetBtn);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Сбросить сеть').last);
        await tester.pumpAndSettle();

        expect(client.resetNetworkCalls, 1);
        expect(find.byKey(CheckScreen.resetNetworkResultKey), findsOneWidget);
        expect(
          find.textContaining('Simulated network stack reset complete'),
          findsOneWidget,
        );
      },
    );

    testWidgets(
      'ExportDiagnostics triggers daemon export and updates masked log viewer',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient();
        await _pumpCheckScreen(tester, client: client);

        final Finder switchFinder =
            find.byKey(CheckScreen.exportIncludeLogsSwitchKey);
        await tester.ensureVisible(switchFinder);
        await tester.tap(switchFinder);
        await tester.pumpAndSettle();

        final Finder exportBtn =
            find.byKey(CheckScreen.exportDiagnosticsButtonKey);
        await tester.ensureVisible(exportBtn);
        await tester.tap(exportBtn);
        await tester.pumpAndSettle();

        expect(client.exportDiagnosticsCalls, 1);
        expect(client.lastExportIncludeLogs, isFalse);
        expect(find.byKey(CheckScreen.exportResultKey), findsOneWidget);
        expect(
          find.textContaining('gungnir-sim-diag.zip'),
          findsAtLeastNWidgets(1),
        );
        expect(find.text('Секреты замаскированы'), findsOneWidget);
        expect(find.byKey(CheckScreen.maskedLogViewerKey), findsOneWidget);
      },
    );

    testWidgets(
      'Timeline tab renders entries with localized reason labels from reasons.ru.json',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient(
          initialTimeline: <pb.TimelineEntry>[
            pb.TimelineEntry(
              id: Int64(10),
              timestampUnixMs: Int64(1795608000000),
              fromState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              toState: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
              reasonCode: pb.ReasonCode.REASON_CODE_NODE_STALL_16KB,
              transitionId: 'TR-06',
              summary: 'Обрыв на 16 КБ, переключение узла',
            ),
            pb.TimelineEntry(
              id: Int64(9),
              timestampUnixMs: Int64(1795607940000),
              fromState: pb.ConnectionState.CONNECTION_STATE_STARTING,
              toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
              transitionId: 'TR-05',
              summary: 'Фаза 2 пройдена',
            ),
          ],
        );
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.timelineTabKey));
        await tester.pumpAndSettle();

        expect(find.byKey(CheckScreen.timelineListKey), findsOneWidget);
        expect(find.text('TR-06: Связь нестабильна'), findsOneWidget);
        expect(find.text('Провайдер обрывает соединение'), findsOneWidget);
        expect(
          find.text('Обрыв на 16 КБ, переключение узла'),
          findsOneWidget,
        );
        expect(find.text('TR-05: VPN включён'), findsOneWidget);
      },
    );

    testWidgets(
      'Diagnostics RPC error surfaces localized InlineNotice from reasons.ru.json',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient()
          ..nextStartDiagnosticsError = const EngineRpcException(
            code: pb.ErrorCode.ERROR_CODE_INTERNAL,
            message: 'raw internal error',
            reasonCode: pb.ReasonCode.REASON_CODE_DNS_FAIL,
            requestId: 'req-check-1',
          );
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.startDiagnosticsButtonKey));
        await tester.pumpAndSettle();

        expect(find.byKey(CheckScreen.errorNoticeKey), findsOneWidget);
        expect(find.text('Не находит адрес сервера'), findsOneWidget);
        expect(find.textContaining('EngineRpcException'), findsNothing);

        // Tapping DNS reason action should not unexpectedly re-trigger diagnostics.
        await tester.tap(find.text('Открыть настройки DNS'));
        await tester.pumpAndSettle();
        expect(client.startDiagnosticsCalls, 1);
        expect(find.byType(AlertDialog), findsOneWidget);
        await tester.tap(find.text('Закрыть'));
        await tester.pumpAndSettle();
      },
    );

    testWidgets(
      'Diagnostics StepList shows Cancel before first StepProgressEvent arrives',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient(
          stepDelay: const Duration(milliseconds: 400),
        );
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.startDiagnosticsButtonKey));
        await tester.pump();

        expect(client.startDiagnosticsCalls, 1);
        expect(find.byKey(CheckScreen.diagnosticsStepListKey), findsOneWidget);
        final Finder cancelBtn = find.descendant(
          of: find.byKey(CheckScreen.diagnosticsStepListKey),
          matching: find.text('Отмена'),
        );
        expect(cancelBtn, findsOneWidget);

        await tester.tap(cancelBtn);
        await tester.pumpAndSettle(const Duration(milliseconds: 50));

        expect(client.cancelledOperations, isNotEmpty);
        expect(find.text('Запустить проверку'), findsOneWidget);
      },
    );

    testWidgets(
      'StepList renders localized reasons.ru.json title and hint for step reasonCode',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient();
        await _pumpCheckScreen(tester, client: client);

        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(101),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-reason-1',
              stepId: 'dns',
              title: 'Raw DNS Step',
              status: pb.StepStatus.STEP_STATUS_FAILED,
              detail: 'raw detail',
              reasonCode: pb.ReasonCode.REASON_CODE_DNS_FAIL,
              stepIndex: 2,
              totalSteps: 6,
              finished: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.byKey(CheckScreen.diagnosticsStepListKey), findsOneWidget);
        expect(find.text('Не находит адрес сервера'), findsOneWidget);
        expect(
          find.text('Возможно, DNS провайдера подменён'),
          findsOneWidget,
        );
      },
    );

    testWidgets(
      'Single-dismiss on failed getTimeline does not leak raw EngineRpcException',
      (WidgetTester tester) async {
        final _CheckTestSimClient client = _CheckTestSimClient()
          ..nextGetTimelineError = const EngineRpcException(
            code: pb.ErrorCode.ERROR_CODE_INTERNAL,
            message: 'timeline unavailable',
            reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
            requestId: 'req-tl-1',
          );
        await _pumpCheckScreen(tester, client: client);

        expect(find.byKey(CheckScreen.errorNoticeKey), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.textContaining('EngineRpcException'), findsNothing);

        final Finder dismissBtn = find.descendant(
          of: find.byKey(CheckScreen.errorNoticeKey),
          matching: find.byType(IconButton),
        );
        await tester.tap(dismissBtn);
        await tester.pumpAndSettle();

        expect(find.byKey(CheckScreen.errorNoticeKey), findsNothing);
        expect(find.textContaining('EngineRpcException'), findsNothing);
      },
    );
  });
}
