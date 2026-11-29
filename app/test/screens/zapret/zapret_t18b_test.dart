import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/domain/reason_entry.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/zapret/zapret.dart';

import '../../components/test_harness.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _ZapretReasonsSimClient extends SimEngineClient {
  _ZapretReasonsSimClient() {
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

  EngineRpcException? nextConfigError;
  EngineRpcException? nextUserListError;

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  void emitEvent(pb.EngineEvent event) {
    if (!_eventsController.isClosed) {
      _eventsController.add(event);
    }
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    return pb.GetZapretStatusResponse(status: _status.deepCopy());
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) async {
    final EngineRpcException? err = nextConfigError;
    if (err != null) {
      nextConfigError = null;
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
    final EngineRpcException? err = nextUserListError;
    if (err != null) {
      nextUserListError = null;
      throw err;
    }
    return super.writeZapretUserList(lines);
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() async {
    return pb.StartZapretAutoProbeResponse(
      operationId: 'probe-reason-op-1',
      totalSteps: 1,
    );
  }

  @override
  Future<void> dispose() async {
    await _eventsController.close();
    await super.dispose();
  }
}

Widget _buildZapretApp({
  required EngineClient client,
  required ReasonsRepository reasonsRepo,
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: buildComponentTestApp(
      viewportSize: const Size(960, 1200),
      child: const ZapretScreen(),
    ),
  );
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
    reasonsRepo = ReasonsRepository()
      ..loadFromJsonString(file.readAsStringSync());
  });

  group('ZapretScreen T-18b C-REASONS-ART', () {
    testWidgets(
      'renders localized title, hint, and action from reasons.ru.json for EngineRpcException(REASON_CODE_CONFIG_INVALID) without EngineRpcException leak',
      (WidgetTester tester) async {
        final _ZapretReasonsSimClient client = _ZapretReasonsSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildZapretApp(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        client.nextConfigError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'raw config failure detail',
          reasonCode: pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
          requestId: 'req-config-invalid',
        );

        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();

        final ReasonEntry entry = reasonsRepo.resolve(
          pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );
        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);
        expect(find.text(entry.title), findsOneWidget);
        expect(find.text(entry.hint), findsOneWidget);
        expect(find.text(entry.action), findsOneWidget);
        expect(find.textContaining('EngineRpcException'), findsNothing);

        // Dismiss clears the notice and resets lastReasonCode.
        await tester.ensureVisible(find.byKey(ZapretScreen.errorNoticeKey));
        await tester.tap(
          find.descendant(
            of: find.byKey(ZapretScreen.errorNoticeKey),
            matching: find.byIcon(Icons.close),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.byKey(ZapretScreen.errorNoticeKey), findsNothing);
      },
    );

    testWidgets(
      'omits action button when reasonEntry.action is empty and uses clean message when reasonCode is UNSPECIFIED',
      (WidgetTester tester) async {
        final _ZapretReasonsSimClient client = _ZapretReasonsSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildZapretApp(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        // REASON_CODE_NET_DOWN has empty action in reasons.ru.json.
        client.nextConfigError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'network unreachable',
          reasonCode: pb.ReasonCode.REASON_CODE_NET_DOWN,
        );
        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();

        final ReasonEntry netDown = reasonsRepo.resolve(
          pb.ReasonCode.REASON_CODE_NET_DOWN,
        );
        expect(netDown.action, isEmpty);
        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);
        expect(find.text(netDown.title), findsOneWidget);
        expect(find.text(netDown.hint), findsOneWidget);
        expect(
          find.descendant(
            of: find.byKey(ZapretScreen.errorNoticeKey),
            matching: find.byType(TextButton),
          ),
          findsNothing,
        );

        // REASON_CODE_UNSPECIFIED uses zapretErrorTitle and clean err.message.
        client.nextUserListError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'invalid user list line: --bad-flag',
          reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );
        await tester.ensureVisible(
          find.byKey(ZapretScreen.userListSaveButtonKey),
        );
        await tester.tap(find.byKey(ZapretScreen.userListSaveButtonKey));
        await tester.pumpAndSettle();

        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);
        expect(find.text('Ошибка Zapret'), findsOneWidget);
        expect(find.text('invalid user list line: --bad-flag'), findsOneWidget);
        expect(find.textContaining('EngineRpcException'), findsNothing);
      },
    );

    testWidgets(
      'renders localized title and hint from reasonEntryProvider for StepProgressEvent with reasonCode',
      (WidgetTester tester) async {
        final _ZapretReasonsSimClient client = _ZapretReasonsSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildZapretApp(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.ensureVisible(find.byKey(ZapretScreen.autoProbeButtonKey));
        await tester.tap(find.byKey(ZapretScreen.autoProbeButtonKey));
        await tester.pumpAndSettle();

        client.emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: 'probe-reason-op-1',
              taskKind: pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
              stepId: 'general_alt',
              title: 'General ALT',
              status: pb.StepStatus.STEP_STATUS_FAILED,
              reasonCode: pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
              finished: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        final ReasonEntry entry = reasonsRepo.resolve(
          pb.ReasonCode.REASON_CODE_CONFIG_INVALID,
        );
        final Finder stepList = find.byKey(ZapretScreen.autoProbeStepListKey);
        expect(stepList, findsOneWidget);
        expect(
          find.descendant(of: stepList, matching: find.text(entry.title)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: stepList, matching: find.text(entry.hint)),
          findsOneWidget,
        );
      },
    );
  });
}
