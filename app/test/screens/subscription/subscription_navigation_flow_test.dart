import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/main.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';
import 'package:gungnir_vpn/ui/screens/onboarding/onboarding.dart';
import 'package:gungnir_vpn/ui/screens/servers/servers.dart';
import 'package:gungnir_vpn/ui/screens/settings/settings.dart';
import 'package:gungnir_vpn/ui/screens/subscription/subscription.dart';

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

/// Simulates a fresh Windows daemon with no subscription until
/// `addSubscription` is invoked by the user.
class _EmptyDaemonSimClient extends SimEngineClient {
  _EmptyDaemonSimClient() : super(scenario: SimScenario.happyPath);

  bool _hasSub = false;
  final List<String> addedUrls = <String>[];

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    final pb.GetSnapshotResponse snap = await super.getSnapshot(
      includeServers: includeServers,
      includeTimeline: includeTimeline,
    );
    if (_hasSub) {
      return snap;
    }
    return pb.GetSnapshotResponse(
      currentSeq: snap.currentSeq,
      status: snap.status.deepCopy()
        ..activeEntryId = ''
        ..activeOutboundTag = '',
      settings: snap.settings.deepCopy(),
      zapret: snap.zapret.deepCopy(),
      recentTimeline: snap.recentTimeline,
    );
  }

  @override
  Future<pb.ListServersResponse> listServers(
    pb.ListServersRequest request,
  ) async {
    if (!_hasSub) {
      return pb.ListServersResponse();
    }
    return super.listServers(request);
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    addedUrls.add(request.url);
    _hasSub = true;
    setSubscriptionForTest(
      pb.SubscriptionInfo(
        id: 'sub-imported',
        title: 'Imported Profile',
        uploadBytes: Int64(1048576),
        downloadBytes: Int64(2097152),
        totalBytes: Int64(10737418240),
        expireUnix: Int64(1798200000),
        serverNowUnix: Int64(1795608000),
      ),
    );
    return super.addSubscription(request);
  }
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('Subscription onboarding & management navigation flows', () {
    testWidgets(
      'empty daemon auto-opens Onboarding, Skip stays on Home without redirect loop, and Home CTAs open Onboarding for URL import',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _EmptyDaemonSimClient sim = _EmptyDaemonSimClient();
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
              reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
              reasonsCatalogProvider.overrideWith(
                (Ref ref) async => reasonsRepo,
              ),
            ],
            child: const GungnirApp(),
          ),
        );
        await tester.pumpAndSettle();

        // 1. First launch on empty daemon auto-redirects to OnboardingScreen.
        expect(find.byType(OnboardingScreen), findsOneWidget);
        expect(find.byType(HomeScreen), findsNothing);

        // 2. Skip returns to HomeScreen and does NOT auto-redirect back.
        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(HomeScreen), findsOneWidget);
        expect(find.byType(OnboardingScreen), findsNothing);
        expect(find.byKey(HomeScreen.addSubscriptionBannerKey), findsOneWidget);
        expect(find.byKey(HomeScreen.addSubscriptionButtonKey), findsOneWidget);

        // 3. Profile chip on empty HomeScreen opens OnboardingScreen.
        await tester.tap(find.byKey(HomeScreen.profileChipKey));
        await tester.pumpAndSettle();
        expect(find.byType(OnboardingScreen), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(HomeScreen), findsOneWidget);

        // 4. Primary CTA on empty HomeScreen opens OnboardingScreen.
        await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(OnboardingScreen), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(HomeScreen), findsOneWidget);

        // 5. Banner CTA on empty HomeScreen opens OnboardingScreen and imports URL.
        await tester.ensureVisible(
          find.byKey(HomeScreen.addSubscriptionButtonKey),
        );
        await tester.tap(find.byKey(HomeScreen.addSubscriptionButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(OnboardingScreen), findsOneWidget);

        await tester.enterText(
          find.byKey(OnboardingScreen.urlInputKey),
          'https://panel.example.invalid/sub/user1',
        );
        await tester.tap(find.byKey(OnboardingScreen.submitButtonKey));
        await tester.pumpAndSettle();

        expect(sim.addedUrls, <String>[
          'https://panel.example.invalid/sub/user1',
        ]);
        expect(find.text('Профиль загружен'), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.profileContinueKey));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(OnboardingScreen.trustContinueKey));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(OnboardingScreen.connectButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(LeakCard), findsOneWidget);

        await tester.tap(find.byKey(OnboardingScreen.finishButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(HomeScreen), findsOneWidget);
        expect(find.byKey(HomeScreen.addSubscriptionBannerKey), findsNothing);
        expect(find.text('Imported Profile'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'active subscription on Home opens SubscriptionSheet and navigates from SubscriptionSheet, ServersScreen, and SettingsScreen to Onboarding',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
              reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
              reasonsCatalogProvider.overrideWith(
                (Ref ref) async => reasonsRepo,
              ),
            ],
            child: const GungnirApp(),
          ),
        );
        await tester.pumpAndSettle();

        // Active subscription stays on HomeScreen.
        expect(find.byType(HomeScreen), findsOneWidget);
        expect(find.byType(OnboardingScreen), findsNothing);

        // Tap profile chip -> opens full SubscriptionSheet.
        await tester.tap(find.byKey(HomeScreen.profileChipKey));
        await tester.pumpAndSettle();
        expect(find.byType(SubscriptionSheet), findsOneWidget);
        expect(find.byKey(SubscriptionSheet.circularUsageKey), findsOneWidget);

        // Tap "Добавить / сменить подписку" -> closes sheet & opens Onboarding.
        await tester.ensureVisible(
          find.byKey(SubscriptionSheet.addOrChangeButtonKey),
        );
        await tester.tap(find.byKey(SubscriptionSheet.addOrChangeButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(SubscriptionSheet), findsNothing);
        expect(find.byType(OnboardingScreen), findsOneWidget);

        // Skip back to Home.
        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(HomeScreen), findsOneWidget);

        // Open Servers tab -> open SubscriptionSheet -> navigate to Onboarding.
        final Finder navRail = find.byKey(AppShell.wideRailKey);
        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Серверы')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(ServersScreen), findsOneWidget);

        await tester.tap(find.byKey(ServersScreen.subscriptionButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(SubscriptionSheet), findsOneWidget);

        await tester.ensureVisible(
          find.byKey(SubscriptionSheet.addOrChangeButtonKey),
        );
        await tester.tap(find.byKey(SubscriptionSheet.addOrChangeButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(SubscriptionSheet), findsNothing);
        expect(find.byType(OnboardingScreen), findsOneWidget);

        // Skip back -> open Settings tab -> tap "Добавить подписку / Мастер настройки".
        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Настройки')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(SettingsScreen), findsOneWidget);

        final Finder wizardBtn = find.byKey(
          SettingsScreen.addSubscriptionWizardButtonKey,
        );
        await tester.scrollUntilVisible(
          wizardBtn,
          200,
          scrollable: find.byType(Scrollable).first,
        );
        await tester.ensureVisible(wizardBtn);
        await tester.pumpAndSettle();
        await tester.tap(wizardBtn);
        await tester.pumpAndSettle();
        expect(find.byType(OnboardingScreen), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'ServersScreen empty state opens OnboardingScreen when subscription and servers are empty',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _EmptyDaemonSimClient sim = _EmptyDaemonSimClient();
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
              reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
              reasonsCatalogProvider.overrideWith(
                (Ref ref) async => reasonsRepo,
              ),
            ],
            child: const GungnirApp(),
          ),
        );
        await tester.pumpAndSettle();

        // Skip first-run onboarding to inspect ServersScreen empty state.
        await tester.tap(find.byKey(OnboardingScreen.skipButtonKey));
        await tester.pumpAndSettle();

        final Finder navRail = find.byKey(AppShell.wideRailKey);
        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Серверы')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(ServersScreen), findsOneWidget);

        final Finder emptyAddBtn = find.descendant(
          of: find.byType(EmptyState),
          matching: find.text('Добавить подписку'),
        );
        expect(emptyAddBtn, findsOneWidget);
        await tester.tap(emptyAddBtn);
        await tester.pumpAndSettle();

        expect(find.byType(OnboardingScreen), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
