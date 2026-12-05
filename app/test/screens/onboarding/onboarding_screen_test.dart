import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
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

Widget _buildOnboardingHarness({
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
  ClipboardTextReader? clipboardReader,
  VoidCallback? onCompleted,
  ValueChanged<String>? onOpenUrl,
}) {
  return ProviderScope(
    key: UniqueKey(),
    overrides: <Override>[
      engineClientProvider.overrideWithValue(sim),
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
          clipboardReader: clipboardReader,
          onCompleted: onCompleted,
          onOpenUrl: onOpenUrl,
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

  group('OnboardingScreen (Windows v1.0)', () {
    test('parses standard URLs and happ:// / v2raytun:// deep links, rejecting invalid input', () {
      final SubscriptionImportInput? httpsRes = parseSubscriptionImportInput(
        'https://panel.example.invalid/sub/abc123',
      );
      expect(httpsRes, isNotNull);
      expect(httpsRes!.isDeepLink, isFalse);
      expect(httpsRes.resolvedUrl, 'https://panel.example.invalid/sub/abc123');

      final SubscriptionImportInput? happRes = parseSubscriptionImportInput(
        'happ://add/https://panel.example.invalid/sub/token',
      );
      expect(happRes, isNotNull);
      expect(happRes!.isDeepLink, isTrue);
      expect(happRes.resolvedUrl, 'https://panel.example.invalid/sub/token');

      final SubscriptionImportInput? v2rayRes = parseSubscriptionImportInput(
        'v2raytun://import?url=https://panel.example.invalid/sub/v2',
      );
      expect(v2rayRes, isNotNull);
      expect(v2rayRes!.isDeepLink, isTrue);
      expect(v2rayRes.resolvedUrl, 'https://panel.example.invalid/sub/v2');

      expect(parseSubscriptionImportInput(''), isNull);
      expect(parseSubscriptionImportInput('ftp://example.com/sub'), isNull);
      expect(parseSubscriptionImportInput('not a valid link'), isNull);
      expect(parseSubscriptionImportInput('happ://open'), isNull);
      expect(parseSubscriptionImportInput('happ://add/not-an-http-url'), isNull);
      expect(
        parseSubscriptionImportInput('v2raytun://import?url=ftp://example.com'),
        isNull,
      );
    });

    testWidgets(
      'completes clipboard auto-detect -> profile -> Windows trust card -> first connect with LeakCard',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
        );
        addTearDown(sim.dispose);

        int completedCount = 0;

        await tester.pumpWidget(
          _buildOnboardingHarness(
            sim: sim,
            reasonsRepo: reasonsRepo,
            clipboardReader: () async => 'happ://add/https://panel.example.invalid/sub',
            onCompleted: () => completedCount++,
          ),
        );
        await tester.pumpAndSettle();

        // Clipboard banner detected
        expect(find.byKey(OnboardingScreen.clipboardBannerKey), findsOneWidget);
        await tester.tap(find.byKey(OnboardingScreen.clipboardUseButtonKey));
        await tester.pumpAndSettle();

        // Submit URL -> Profile ready
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();
        expect(find.text('Профиль загружен'), findsOneWidget);

        // Continue -> Windows Trust Card (no Android permissions)
        await tester.tap(find.byKey(OnboardingScreen.profileContinueKey));
        await tester.pumpAndSettle();
        expect(find.text('Что с вашими данными'), findsOneWidget);
        expect(find.textContaining('DPAPI'), findsOneWidget);

        // Continue -> First Connect
        await tester.tap(find.byKey(OnboardingScreen.trustContinueKey));
        await tester.pumpAndSettle();
        expect(find.text('Первый запуск'), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.connectButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(LeakCard), findsOneWidget);
        expect(find.textContaining('198.51.100.10'), findsOneWidget);
        expect(find.textContaining('системном трее'), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.finishButtonKey));
        await tester.pumpAndSettle();
        expect(completedCount, 1);
      },
    );

    testWidgets(
      'shows ReasonCard for stub-subscription and hwid-limit with masked HWID copy',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        String? copiedClipboard;
        tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          SystemChannels.platform,
          (MethodCall call) async {
            if (call.method == 'Clipboard.setData') {
              copiedClipboard =
                  (call.arguments as Map<dynamic, dynamic>)['text'] as String?;
            }
            return null;
          },
        );
        addTearDown(() {
          tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
            SystemChannels.platform,
            null,
          );
        });

        // 1. Stub subscription scenario
        final SimEngineClient stubSim = SimEngineClient(
          scenario: SimScenario.stubSubscription,
        );
        addTearDown(stubSim.dispose);

        await tester.pumpWidget(
          _buildOnboardingHarness(
            sim: stubSim,
            reasonsRepo: reasonsRepo,
            clipboardReader: () async => null,
          ),
        );
        await tester.pumpAndSettle();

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

        // 2. HWID limit scenario -> ReasonCard with device details & masked HWID copy
        final SimEngineClient hwidSim = SimEngineClient(
          scenario: SimScenario.hwidLimit,
        );
        addTearDown(hwidSim.dispose);

        await tester.pumpWidget(
          _buildOnboardingHarness(
            sim: hwidSim,
            reasonsRepo: reasonsRepo,
            clipboardReader: () async => null,
          ),
        );
        await tester.pumpAndSettle();

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'v2raytun://import/https://panel.example.invalid/hwid',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(ReasonCard), findsOneWidget);
        expect(find.text('Достигнут лимит устройств'), findsOneWidget);
        expect(find.textContaining('WIN-9a8b****EF90'), findsOneWidget);

        await tester.tap(find.text('Копировать HWID'));
        await tester.pumpAndSettle();
        expect(copiedClipboard, 'WIN-9a8b****EF90');
      },
    );

    testWidgets(
      'rejects malformed URLs and renders offline EmptyState when offline (negative tests)',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          _buildOnboardingHarness(
            sim: sim,
            reasonsRepo: reasonsRepo,
            clipboardReader: () async => null,
          ),
        );
        await tester.pumpAndSettle();

        // Invalid URL stays on step 1 with validation error
        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'not-a-valid-url',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();
        expect(
          find.textContaining('Введите корректную ссылку подписки'),
          findsOneWidget,
        );

        // Offline state renders EmptyState
        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(OnboardingScreen)),
        );
        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                status: pb.EngineStatus(
                  state: pb.ConnectionState.CONNECTION_STATE_OFFLINE,
                  reasonCode: pb.ReasonCode.REASON_CODE_NET_DOWN,
                ),
              ),
            );
        await tester.pumpAndSettle();

        expect(find.byKey(OnboardingScreen.offlineEmptyStateKey), findsOneWidget);
        expect(find.text('Нет сети'), findsOneWidget);
      },
    );

    test('onboarding source strictly excludes Android-only plugins', () {
      final File onboardingFile = _resolveRepoFile(
        'app/lib/ui/screens/onboarding/onboarding_screen.dart',
      );
      final String src = onboardingFile.readAsStringSync();
      expect(src.contains('mobile_scanner'), isFalse);
      expect(src.contains('VpnService'), isFalse);
      expect(src.toLowerCase().contains('battery'), isFalse);
    });
  });
}
