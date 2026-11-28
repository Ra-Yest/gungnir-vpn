import 'dart:io';

import 'package:fixnum/fixnum.dart';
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

/// Client that transitions to real `CONNECTION_STATE_ATTENTION` on 404 HWID_LIMIT,
/// requires `resetError()` (or explicit recovery) to leave Attention, and refuses
/// `connect()` while still in Attention.
class _AttentionTransitioningSimClient extends SimEngineClient {
  int addCalls = 0;
  int resetErrorCalls = 0;
  pb.ConnectionState currentState = pb.ConnectionState.CONNECTION_STATE_IDLE;
  pb.ReasonCode currentReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  pb.SubscriptionInfo currentSub = pb.SubscriptionInfo();
  List<pb.ServerSummary> currentServers = <pb.ServerSummary>[];

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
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
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) async {
    if (currentState == pb.ConnectionState.CONNECTION_STATE_ATTENTION) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'must call ResetError before Connect from Attention',
      );
    }
    return super.connect(request);
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    addCalls++;
    if (request.url.contains('hwid') ||
        (addCalls == 1 && !request.url.contains('/good'))) {
      currentState = pb.ConnectionState.CONNECTION_STATE_ATTENTION;
      currentReason = pb.ReasonCode.REASON_CODE_HWID_LIMIT;
      currentSub = pb.SubscriptionInfo(
        id: 'sub-hwid',
        title: 'Blocked Sub',
        profileWebPageUrl: 'https://panel.example.invalid/cabinet',
        supportUrl: 'https://t.me/support_example',
        hwid: pb.HwidInfo(
          maskedHwid: 'WIN-9a8b****EF90',
          deviceModel: 'Desktop',
          deviceOs: 'Windows 11',
          hwidActive: true,
          hwidLimit: 3,
          hwidMaxDevicesReached: true,
          lastHttpStatus: 404,
        ),
      );
      currentServers = const <pb.ServerSummary>[];
      return pb.AddSubscriptionResponse(
        subscription: currentSub.deepCopy(),
        servers: const <pb.ServerSummary>[],
        reasonCode: pb.ReasonCode.REASON_CODE_HWID_LIMIT,
      );
    }

    final pb.AddSubscriptionResponse ok = await super.addSubscription(request);
    currentSub = ok.subscription.deepCopy()
      ..hwid = (ok.subscription.hwid.deepCopy()
        ..hwidMaxDevicesReached = false
        ..hwidNotSupported = false
        ..lastHttpStatus = 200);
    currentServers = ok.servers;
    return pb.AddSubscriptionResponse(
      subscription: currentSub.deepCopy(),
      servers: ok.servers,
      reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    );
  }
}

class _QuotaExceededSimClient extends SimEngineClient {
  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    final pb.SubscriptionInfo quotaSub = pb.SubscriptionInfo(
      id: 'sub-quota-exhausted',
      title: 'Exhausted Sub',
      uploadBytes: Int64(5368709120),
      downloadBytes: Int64(5368709120),
      totalBytes: Int64(10737418240),
      isQuotaExceeded: true,
      usagePercent: 100,
      profileWebPageUrl: 'https://panel.example.invalid/cabinet',
    );
    setSubscriptionForTest(quotaSub);
    return pb.AddSubscriptionResponse(
      subscription: quotaSub.deepCopy(),
      servers: const <pb.ServerSummary>[],
      reasonCode: pb.ReasonCode.REASON_CODE_SUB_QUOTA,
    );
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

  group('OnboardingScreen T-16 fixes', () {
    testWidgets(
      'Attention{HWID_LIMIT} clears ReasonCard via resetError() on Retry and allows step 4 Connect',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _AttentionTransitioningSimClient client =
            _AttentionTransitioningSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        // First import -> 404 HWID_LIMIT -> Attention + ReasonCard.
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/sub',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(client.currentState, pb.ConnectionState.CONNECTION_STATE_ATTENTION);
        expect(find.byType(ReasonCard), findsOneWidget);
        expect(find.text('Достигнут лимит устройств'), findsOneWidget);

        // Retry same URL -> now succeeds (200) -> resetError() clears Attention -> profile ready.
        await tester.tap(find.text('Повторить'));
        await tester.pumpAndSettle();

        expect(client.resetErrorCalls, 1);
        expect(client.currentState, pb.ConnectionState.CONNECTION_STATE_IDLE);
        expect(find.byType(ReasonCard), findsNothing);
        expect(find.text('Профиль загружен'), findsOneWidget);
        expect(find.byKey(OnboardingScreen.profileContinueKey), findsOneWidget);

        // Proceed through Trust Card to First Connect and verify Connect succeeds.
        await tester.tap(find.byKey(OnboardingScreen.profileContinueKey));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(OnboardingScreen.trustContinueKey));
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(OnboardingScreen.connectButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(LeakCard), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'Attention{HWID_LIMIT} recovers when user goes Back and imports another valid URL',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _AttentionTransitioningSimClient client =
            _AttentionTransitioningSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/hwid',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(ReasonCard), findsOneWidget);

        await tester.tap(find.text('Назад'));
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/good',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(client.resetErrorCalls, 1);
        expect(find.byType(ReasonCard), findsNothing);
        expect(find.text('Профиль загружен'), findsOneWidget);
      },
    );

    testWidgets(
      'REASON_CODE_SUB_QUOTA shows ReasonCard in onboarding even when connection state is Idle',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _QuotaExceededSimClient client = _QuotaExceededSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/quota',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(ReasonCard), findsOneWidget);
        expect(find.text('Трафик исчерпан'), findsOneWidget);
        expect(find.text('Профиль загружен'), findsNothing);
      },
    );
  });
}
