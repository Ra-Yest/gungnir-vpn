import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/window_bounds_store.dart';
import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/main.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/flyout/flyout.dart';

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

Future<ProviderContainer> _pumpFlyoutHarness(
  WidgetTester tester, {
  required EngineClient client,
  required ReasonsRepository reasonsRepo,
  double textScale = 1.0,
  VoidCallback? onOpenMainWindow,
}) async {
  tester.view.physicalSize = AppTokens.flyoutWindowSize;
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
  );
  addTearDown(container.dispose);

  await container.read(connectionProvider.notifier).refreshSnapshot();

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MediaQuery(
        data: MediaQueryData(
          size: AppTokens.flyoutWindowSize,
          textScaler: TextScaler.linear(textScale),
          disableAnimations: true,
        ),
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: AppTheme.dark(),
          locale: const Locale('ru'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          home: SizedBox(
            width: AppTokens.flyoutWindowSize.width,
            height: AppTokens.flyoutWindowSize.height,
            child: TrayFlyoutView(
              onOpenMainWindow: onOpenMainWindow,
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return container;
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('TrayFlyoutView 320x420 layout & interactions', () {
    for (final double scale in <double>[1.0, 1.3]) {
      testWidgets(
          'renders Idle, ConnectedVerified, Attention, and Fault at 320x420 scale=$scale without overflow',
          (WidgetTester tester) async {
        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 5),
        );
        addTearDown(sim.dispose);

        final ProviderContainer container = await _pumpFlyoutHarness(
          tester,
          client: sim,
          reasonsRepo: reasonsRepo,
          textScale: scale,
        );

        expect(find.byKey(TrayFlyoutView.rootKey), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.expandButtonKey), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.orbKey), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.modeSwitcherKey), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.serverListKey), findsOneWidget);
        expect(tester.takeException(), isNull);

        // Connect via ConnectOrb -> ConnectedVerified with exit IP, CountryFlag, and speed ↓ / ↑
        await tester.tap(find.byKey(TrayFlyoutView.orbKey));
        await tester.pumpAndSettle();

        expect(find.text('VPN включён'), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.speedRowKey), findsOneWidget);
        expect(find.byType(CountryFlag), findsWidgets);
        expect(find.byType(LatencyChip), findsWidgets);
        expect(find.textContaining('198.51.100.10'), findsOneWidget);
        expect(tester.takeException(), isNull);

        // Streamer Mode toggle masks IP
        await tester.tap(find.byKey(TrayFlyoutView.streamerToggleKey));
        await tester.pumpAndSettle();
        expect(find.textContaining('198.•••.•••.•••'), findsOneWidget);
        expect(tester.takeException(), isNull);

        final pb.GetSnapshotResponse snap = await sim.getSnapshot();

        // Attention state renders compact reason alert & "Открыть окно"
        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: snap.currentSeq + 2,
                servers: snap.servers,
                subscription: snap.subscription,
                settings: snap.settings,
                status: pb.EngineStatus(
                  state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
                  reasonCode: pb.ReasonCode.REASON_CODE_SUB_EXPIRED,
                ),
              ),
            );
        await tester.pumpAndSettle();
        expect(find.byKey(TrayFlyoutView.alertBoxKey), findsOneWidget);
        expect(find.byKey(TrayFlyoutView.alertOpenWindowKey), findsOneWidget);
        expect(tester.takeException(), isNull);

        // Fault state renders retry + "Открыть окно" without overflow
        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: snap.currentSeq + 3,
                servers: snap.servers,
                subscription: snap.subscription,
                settings: snap.settings,
                status: pb.EngineStatus(
                  state: pb.ConnectionState.CONNECTION_STATE_FAULT,
                  reasonCode: pb.ReasonCode.REASON_CODE_CORE_CRASH,
                ),
              ),
            );
        await tester.pumpAndSettle();
        expect(find.byKey(TrayFlyoutView.alertBoxKey), findsOneWidget);
        expect(find.text('Не удалось запустить'), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets(
        'switches mode (VPN | Zapret | Гибрид), selects servers without opening main window, and expand triggers onOpenMainWindow',
        (WidgetTester tester) async {
      final SimEngineClient sim = SimEngineClient(
        scenario: SimScenario.happyPath,
        stepDelay: const Duration(milliseconds: 5),
      );
      addTearDown(sim.dispose);

      int openMainCalls = 0;
      final ProviderContainer container = await _pumpFlyoutHarness(
        tester,
        client: sim,
        reasonsRepo: reasonsRepo,
        onOpenMainWindow: () => openMainCalls++,
      );

      // Switch mode to Zapret and Hybrid
      await tester.tap(find.text('Zapret'));
      await tester.pumpAndSettle();
      expect(
        container.read(settingsProvider).settings.defaultMode,
        pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
      );

      await tester.tap(find.text('Гибрид'));
      await tester.pumpAndSettle();
      expect(
        container.read(settingsProvider).settings.defaultMode,
        pb.ConnectionMode.CONNECTION_MODE_HYBRID,
      );
      expect(openMainCalls, 0);

      // Select a server from quick list without opening main window
      final Finder secondServer =
          find.byKey(const ValueKey<String>('flyout-server-entry-fi-02'));
      expect(secondServer, findsOneWidget);
      await tester.tap(secondServer);
      await tester.pumpAndSettle();
      expect(container.read(serversProvider).activeEntryId, 'entry-fi-02');
      expect(openMainCalls, 0);

      // Clicking expand button calls onOpenMainWindow
      await tester.tap(find.byKey(TrayFlyoutView.expandButtonKey));
      await tester.pumpAndSettle();
      expect(openMainCalls, 1);

      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'GungnirApp switches single window between main and flyout via windowModeProvider',
        (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1024, 768);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = SimEngineClient(
        scenario: SimScenario.happyPath,
        stepDelay: const Duration(milliseconds: 5),
      );
      addTearDown(sim.dispose);

      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
          reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
          reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
        ],
      );
      addTearDown(container.dispose);

      await container.read(connectionProvider.notifier).refreshSnapshot();

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: GungnirApp(
            builders: AppScreenBuilders(
              home: (_) => const Center(child: Text('MAIN_HOME_MARKER')),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('MAIN_HOME_MARKER'), findsOneWidget);
      expect(find.byType(TrayFlyoutView), findsNothing);

      // Switch to flyout mode
      tester.view.physicalSize = AppTokens.flyoutWindowSize;
      container.read(windowModeProvider.notifier).setMode(WindowMode.flyout);
      await tester.pumpAndSettle();

      expect(find.byType(TrayFlyoutView), findsOneWidget);
      expect(find.text('MAIN_HOME_MARKER'), findsNothing);
      expect(tester.takeException(), isNull);

      // Click expand inside flyout -> restores main window mode
      tester.view.physicalSize = const Size(1024, 768);
      await tester.tap(find.byKey(TrayFlyoutView.expandButtonKey));
      await tester.pumpAndSettle();

      expect(container.read(windowModeProvider), WindowMode.main);
      expect(find.text('MAIN_HOME_MARKER'), findsOneWidget);
      expect(find.byType(TrayFlyoutView), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
