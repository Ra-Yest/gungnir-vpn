import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/onboarding/onboarding.dart';

import '../../components/test_harness.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

ReasonsRepository _loadSyncReasonsRepo() {
  final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
  return ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
}

enum _NextImportBehavior {
  stub,
  throwInternal,
  fetchFail,
  succeed,
}

class _StubThenErrorSimClient extends SimEngineClient {
  int resetErrorCalls = 0;
  int getSnapshotCalls = 0;
  pb.ConnectionState currentState = pb.ConnectionState.CONNECTION_STATE_IDLE;
  pb.ReasonCode currentReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  pb.SubscriptionInfo currentSub = pb.SubscriptionInfo();
  List<pb.ServerSummary> currentServers = <pb.ServerSummary>[];
  _NextImportBehavior nextBehavior = _NextImportBehavior.stub;

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    getSnapshotCalls++;
    final pb.GetSnapshotResponse base = await super.getSnapshot(
      includeServers: includeServers,
      includeTimeline: includeTimeline,
    );
    return pb.GetSnapshotResponse(
      currentSeq: base.currentSeq,
      status: base.status.deepCopy()
        ..state = currentState
        ..reasonCode = currentReason,
      subscription: currentSub.deepCopy(),
      servers: includeServers ? currentServers : const <pb.ServerSummary>[],
      settings: base.settings,
      zapret: base.zapret,
    );
  }

  @override
  Future<pb.ResetErrorResponse> resetError() async {
    resetErrorCalls++;
    currentState = pb.ConnectionState.CONNECTION_STATE_IDLE;
    currentReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
    final pb.EngineStatus status = (await getSnapshot()).status;
    return pb.ResetErrorResponse(status: status);
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    switch (nextBehavior) {
      case _NextImportBehavior.stub:
        currentState = pb.ConnectionState.CONNECTION_STATE_ATTENTION;
        currentReason = pb.ReasonCode.REASON_CODE_SUB_STUB;
        currentSub = pb.SubscriptionInfo(
          id: 'sub-stub',
          title: 'Stub Sub',
          isStub: true,
          supportUrl: 'https://panel.example.invalid/support',
          hwid: pb.HwidInfo(
            maskedHwid: 'WIN-9a8b****EF90',
            hwidNotSupported: true,
            lastHttpStatus: 404,
          ),
        );
        currentServers = const <pb.ServerSummary>[];
        return pb.AddSubscriptionResponse(
          subscription: currentSub.deepCopy(),
          servers: const <pb.ServerSummary>[],
          reasonCode: pb.ReasonCode.REASON_CODE_SUB_STUB,
        );

      case _NextImportBehavior.throwInternal:
        throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INTERNAL,
          message: 'subscription: malformed payload',
          reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
          requestId: 'req-sub-err',
        );

      case _NextImportBehavior.fetchFail:
        return pb.AddSubscriptionResponse(
          reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
        );

      case _NextImportBehavior.succeed:
        final pb.AddSubscriptionResponse ok = await super.addSubscription(request);
        currentSub = ok.subscription.deepCopy()
          ..isStub = false
          ..hwid = (ok.subscription.hwid.deepCopy()
            ..hwidNotSupported = false
            ..hwidMaxDevicesReached = false
            ..lastHttpStatus = 200);
        currentServers = ok.servers;
        return pb.AddSubscriptionResponse(
          subscription: currentSub.deepCopy(),
          servers: ok.servers,
          reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );
    }
  }
}

Widget _buildHarness({
  required EngineClient client,
  required ReasonsRepository reasonsRepo,
}) {
  return ProviderScope(
    key: UniqueKey(),
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: MediaQuery(
      data: const MediaQueryData(
        size: Size(600, 900),
        disableAnimations: true,
      ),
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        theme: AppTheme.dark(),
        locale: const Locale('ru'),
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        home: OnboardingScreen(
          autoCheckClipboard: false,
          clipboardReader: () async => null,
        ),
      ),
    ),
  );
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('OnboardingScreen stale SUB_STUB error reset', () {
    testWidgets(
      'resets previous SUB_STUB state at import start and shows InlineNotice on RPC error instead of stale SUB_STUB',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _StubThenErrorSimClient client = _StubThenErrorSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        // 1. First import returns SUB_STUB -> Attention{SUB_STUB} ReasonCard.
        client.nextBehavior = _NextImportBehavior.stub;
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/stub',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(ReasonCard), findsOneWidget);
        expect(
          find.text('Подписка не поддерживает это приложение'),
          findsOneWidget,
        );

        // 2. User goes Back and enters a URL whose import throws EngineRpcException.
        await tester.tap(find.text('Назад'));
        await tester.pumpAndSettle();

        final int snapshotsBefore = client.getSnapshotCalls;
        client.nextBehavior = _NextImportBehavior.throwInternal;
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/broken',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(client.resetErrorCalls, 1);
        expect(client.getSnapshotCalls, greaterThan(snapshotsBefore));
        expect(find.byType(ReasonCard), findsNothing);
        expect(
          find.text('Подписка не поддерживает это приложение'),
          findsNothing,
        );
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.text('subscription: malformed payload'), findsOneWidget);

        // 3. Subsequent valid import succeeds cleanly.
        await tester.tap(find.text('Назад'));
        await tester.pumpAndSettle();

        client.nextBehavior = _NextImportBehavior.succeed;
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/good',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsNothing);
        expect(find.byType(ReasonCard), findsNothing);
        expect(find.text('Профиль загружен'), findsOneWidget);
      },
    );

    testWidgets(
      'non-throwing SUB_FETCH_FAIL after SUB_STUB shows InlineNotice rather than stale SUB_STUB',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _StubThenErrorSimClient client = _StubThenErrorSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        client.nextBehavior = _NextImportBehavior.stub;
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/stub',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(ReasonCard), findsOneWidget);

        await tester.tap(find.text('Назад'));
        await tester.pumpAndSettle();

        client.nextBehavior = _NextImportBehavior.fetchFail;
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/fail',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(client.resetErrorCalls, 1);
        expect(find.byType(ReasonCard), findsNothing);
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
      },
    );
  });
}
