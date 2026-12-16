import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

import '../../components/test_harness.dart';
import '../../helpers/watchdog_test_fixtures.dart';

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

Widget _buildGoldenApp({
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
  Size viewportSize = const Size(420, 760),
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(sim),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: MediaQuery(
      data: MediaQueryData(
        size: viewportSize,
        disableAnimations: true,
      ),
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        theme: AppTheme.dark(),
        locale: const Locale('ru'),
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        home: const Scaffold(
          backgroundColor: AppTokens.bg,
          body: HomeScreen(),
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

  group('HomeScreen Goldens over LegacyDaemonSimClient (no watchdog field)', () {
    testWidgets('Idle golden', (WidgetTester tester) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_idle.png'),
      );
    });

    testWidgets('Starting golden', (WidgetTester tester) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.coreCrash,
        stepDelay: const Duration(milliseconds: 80),
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      await tester.pump();

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_STARTING,
      );

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_starting.png'),
      );

      // Drain remaining delayed simulation step before teardown.
      await tester.pump(const Duration(milliseconds: 100));
    });

    testWidgets('ConnectedVerified golden', (WidgetTester tester) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      );

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_connected_verified.png'),
      );
    });

    testWidgets('Degraded and Switching goldens', (WidgetTester tester) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.stall16kb,
        stepDelay: const Duration(milliseconds: 50),
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      // Probing -> Starting -> ConnectedUnverified -> ConnectedVerified -> Degraded
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump();

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_DEGRADED,
      );
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_degraded.png'),
      );

      // Degraded -> Switching
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump();
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_SWITCHING,
      );
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_switching.png'),
      );

      // Drain remaining simulation steps
      await tester.pump(const Duration(milliseconds: 120));
    });

    testWidgets('Attention golden (HWID_LIMIT)', (WidgetTester tester) async {
      const Size size = Size(420, 860);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.hwidLimit,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
      );

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_attention.png'),
      );
    });

    testWidgets('Fault golden (CORE_CRASH)', (WidgetTester tester) async {
      const Size size = Size(420, 820);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.coreCrash,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(sim: sim, reasonsRepo: reasonsRepo, viewportSize: size),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_FAULT,
      );

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_fault.png'),
      );
    });

    testWidgets('Wide >=900px two-column ConnectedVerified golden', (
      WidgetTester tester,
    ) async {
      const Size wideSize = Size(1024, 760);
      tester.view.physicalSize = wideSize;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = LegacyDaemonSimClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildGoldenApp(
          sim: sim,
          reasonsRepo: reasonsRepo,
          viewportSize: wideSize,
        ),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/home_wide_connected.png'),
      );
    });
  });
}
