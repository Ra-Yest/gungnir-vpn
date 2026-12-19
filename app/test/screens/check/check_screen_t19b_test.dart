import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/check/check.dart';

import '../../components/test_harness.dart';

class _CheckT19bSimClient extends SimEngineClient {
  _CheckT19bSimClient({
    List<pb.TimelineEntry>? initialTimeline,
  }) : _customTimeline = initialTimeline ?? const <pb.TimelineEntry>[];

  final List<pb.TimelineEntry> _customTimeline;
  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();

  Object? nextStartDiagnosticsError;
  bool nextCancelReturns = true;

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  void emitEvent(pb.EngineEvent event) {
    if (!_eventsController.isClosed) {
      _eventsController.add(event);
    }
  }

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    final Object? err = nextStartDiagnosticsError;
    if (err != null) {
      nextStartDiagnosticsError = null;
      throw err;
    }
    return pb.StartDiagnosticsResponse(
      operationId: 'diag-t19b-1',
      totalSteps: 6,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    return pb.CancelStepOperationResponse(cancelled: nextCancelReturns);
  }

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) async {
    if (_customTimeline.isNotEmpty) {
      return pb.GetTimelineResponse(
        entries: _customTimeline.take(limit).map((pb.TimelineEntry e) => e.deepCopy()),
      );
    }
    return super.getTimeline(limit: limit, beforeId: beforeId);
  }

  @override
  Future<void> dispose() async {
    await _eventsController.close();
    await super.dispose();
  }
}

Future<ProviderContainer> _pumpCheckScreen(
  WidgetTester tester, {
  required _CheckT19bSimClient client,
  bool streamerMode = false,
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
  if (streamerMode) {
    await tester.runAsync(
      () => container.read(streamerModeProvider.notifier).setEnabled(true),
    );
  }

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: buildComponentTestApp(
        viewportSize: const Size(960, 1100),
        child: const Scaffold(
          body: CheckScreen(autoLoadOnInit: true),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return container;
}

void main() {
  group('CheckScreen WIRE-4 & C-REASONS-ART', () {
    testWidgets(
      'Streamer Mode masks IPv4 and IPv6 addresses in diagnostic step.detail and masked log viewer',
      (WidgetTester tester) async {
        final _CheckT19bSimClient client = _CheckT19bSimClient();
        final ProviderContainer container = await _pumpCheckScreen(
          tester,
          client: client,
          streamerMode: true,
        );

        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(1),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-t19b-1',
              stepId: 'leaks',
              title: 'Утечки',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              detail:
                  'exit geolocation=95.161.42.10 (FI), v6=2a01:4f8:c17:b8f::2, ver=1.10.4, at=12:34:56',
              stepIndex: 6,
              totalSteps: 6,
              finished: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.textContaining('95.161.42.10'), findsNothing);
        expect(find.textContaining('2a01:4f8:c17:b8f::2'), findsNothing);
        expect(find.textContaining('95.•••.•••.•••'), findsAtLeastNWidgets(2));
        expect(find.textContaining('2a01:••••:••••'), findsAtLeastNWidgets(2));
        expect(find.textContaining('ver=1.10.4'), findsAtLeastNWidgets(2));
        expect(find.textContaining('at=12:34:56'), findsAtLeastNWidgets(2));

        // Turning Streamer Mode off reveals the real step.detail IPs.
        await tester.runAsync(
          () => container.read(streamerModeProvider.notifier).setEnabled(false),
        );
        await tester.pumpAndSettle();

        expect(find.textContaining('95.161.42.10'), findsAtLeastNWidgets(2));
        expect(
          find.textContaining('2a01:4f8:c17:b8f::2'),
          findsAtLeastNWidgets(2),
        );
      },
    );

    testWidgets(
      '_buildMaskedLogText maps StepStatus via explicit switch without relying on enum.name',
      (WidgetTester tester) async {
        final _CheckT19bSimClient client = _CheckT19bSimClient();
        await _pumpCheckScreen(tester, client: client);

        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(1),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-t19b-1',
              stepId: 'network',
              title: 'Сеть',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              finished: false,
            ),
          ),
        );
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(2),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-t19b-1',
              stepId: 'dns',
              title: 'DNS',
              status: pb.StepStatus.STEP_STATUS_WARNING,
              finished: false,
            ),
          ),
        );
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(3),
            stepProgress: pb.StepProgressEvent(
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
              operationId: 'diag-t19b-1',
              stepId: 'leaks',
              title: 'Утечки',
              status: pb.StepStatus.STEP_STATUS_CANCELLED,
              finished: true,
              cancelled: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        final viewer = find.byKey(CheckScreen.maskedLogViewerKey);
        await tester.scrollUntilVisible(
          viewer,
          200,
          scrollable: find.descendant(
            of: find.byType(ListView),
            matching: find.byType(Scrollable),
          ).first,
        );
        final SelectableText logViewer = tester.widget<SelectableText>(viewer);
        final String logText = logViewer.data ?? '';
        expect(logText, contains('[step:network] Сеть -> STEP_STATUS_PASSED'));
        expect(logText, contains('[step:dns] DNS -> STEP_STATUS_WARNING'));
        expect(
          logText,
          contains('[step:leaks] Утечки -> STEP_STATUS_CANCELLED'),
        );
      },
    );

    testWidgets(
      'C-REASONS-ART: empty EngineRpcException with REASON_CODE_UNSPECIFIED falls back to reasonEntryProvider',
      (WidgetTester tester) async {
        final _CheckT19bSimClient client = _CheckT19bSimClient()
          ..nextStartDiagnosticsError = const EngineRpcException(
            code: pb.ErrorCode.ERROR_CODE_INTERNAL,
            message: '',
            reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
            requestId: 'req-empty-1',
          );
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.startDiagnosticsButtonKey));
        await tester.pumpAndSettle();

        expect(find.byKey(CheckScreen.errorNoticeKey), findsOneWidget);
        expect(find.text('Неизвестное состояние'), findsOneWidget);
        expect(find.textContaining('EngineRpcException'), findsNothing);
      },
    );

    testWidgets(
      'C-IPC-WIRE: cancelDiagnostics(cancelled: false) re-enables start button on CheckScreen',
      (WidgetTester tester) async {
        final _CheckT19bSimClient client = _CheckT19bSimClient()
          ..nextCancelReturns = false;
        await _pumpCheckScreen(tester, client: client);

        await tester.tap(find.byKey(CheckScreen.startDiagnosticsButtonKey));
        await tester.pumpAndSettle();

        final Finder cancelBtn = find.descendant(
          of: find.byKey(CheckScreen.diagnosticsStepListKey),
          matching: find.text('Отмена'),
        );
        expect(cancelBtn, findsOneWidget);

        await tester.tap(cancelBtn);
        await tester.pumpAndSettle();

        expect(find.text('Запустить проверку'), findsOneWidget);
        final FilledButton startBtn = tester.widget<FilledButton>(
          find.byKey(CheckScreen.startDiagnosticsButtonKey),
        );
        expect(startBtn.onPressed, isNotNull);
      },
    );
  });
}
