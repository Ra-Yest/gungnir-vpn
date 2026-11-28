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

class _FetchFailOnceSimClient extends SimEngineClient {
  _FetchFailOnceSimClient({required this.failCount});

  int failCount;
  int addSubscriptionCalls = 0;
  bool failSetSettings = false;

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    addSubscriptionCalls++;
    if (addSubscriptionCalls <= failCount) {
      return pb.AddSubscriptionResponse(
        reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );
    }
    return super.addSubscription(request);
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    if (failSetSettings) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'daemon pipe unavailable',
        reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        requestId: 'req-settings-fail',
      );
    }
    return super.setSettings(settings);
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

  group('OnboardingScreen reviewer fixes', () {
    testWidgets(
      'shows InlineNotice with Retry/Back on non-throwing SUB_FETCH_FAIL response and recovers on retry',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _FetchFailOnceSimClient client = _FetchFailOnceSimClient(
          failCount: 1,
        );
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/not-found',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(client.addSubscriptionCalls, 1);
        expect(find.text('Профиль загружен'), findsNothing);
        expect(find.byKey(OnboardingScreen.profileContinueKey), findsNothing);
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.text('Используется сохранённая копия'), findsOneWidget);
        expect(find.text('Назад'), findsOneWidget);

        // Retry recovers when subsequent response succeeds.
        await tester.tap(find.text('Повторить'));
        await tester.pumpAndSettle();

        expect(client.addSubscriptionCalls, 2);
        expect(find.byType(InlineNotice), findsNothing);
        expect(find.text('Профиль загружен'), findsOneWidget);
        expect(find.byKey(OnboardingScreen.profileContinueKey), findsOneWidget);
      },
    );

    testWidgets(
      'back button on SUB_FETCH_FAIL InlineNotice returns to import step',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _FetchFailOnceSimClient client = _FetchFailOnceSimClient(
          failCount: 5,
        );
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/404',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsOneWidget);
        await tester.tap(find.text('Назад'));
        await tester.pumpAndSettle();

        expect(find.byKey(OnboardingScreen.urlInputKey), findsOneWidget);
      },
    );

    testWidgets(
      'toggling Streamer Mode on LeakCard catches SetSettings RPC failure without unhandled exception',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _FetchFailOnceSimClient client = _FetchFailOnceSimClient(
          failCount: 0,
        )..failSetSettings = true;
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/sub',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(OnboardingScreen.profileContinueKey));
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(OnboardingScreen.trustContinueKey));
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(OnboardingScreen.connectButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(LeakCard), findsOneWidget);

        await tester.tap(find.byIcon(Icons.visibility_outlined));
        await tester.pumpAndSettle();

        expect(tester.takeException(), isNull);
      },
    );
  });
}
