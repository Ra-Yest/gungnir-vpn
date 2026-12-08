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
  ThemeData? theme,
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
          theme: theme ?? AppTheme.dark(),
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

class _SpySelectSimClient extends SimEngineClient {
  _SpySelectSimClient()
      : super(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 5),
        );

  final List<pb.SelectServerRequest> selectRequests =
      <pb.SelectServerRequest>[];

  @override
  Future<pb.SelectServerResponse> selectServer(
    pb.SelectServerRequest request,
  ) {
    selectRequests.add(request.deepCopy());
    return super.selectServer(request);
  }
}

pb.ServerSummary _makeServer({
  required String entryId,
  required String remarks,
  String countryCode = 'DE',
  pb.ServerClass serverClass = pb.ServerClass.SERVER_CLASS_SINGLE,
  bool isFavorite = false,
  bool isLastUsed = false,
  int latencyMs = 45,
}) {
  return pb.ServerSummary(
    entryId: entryId,
    subscriptionId: 'sub-primary',
    remarks: remarks,
    countryCode: countryCode,
    geoCountryCode: countryCode,
    serverClass: serverClass,
    isFavorite: isFavorite,
    isLastUsed: isLastUsed,
    latencyMs: latencyMs,
    nodeCount: serverClass == pb.ServerClass.SERVER_CLASS_POOL ? 3 : 1,
    activeOutboundTag: 'proxy-$entryId',
  );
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

      // Mark entry-fi-02 as favorite so it appears in Favorites and select it
      // without opening the main window.
      await container
          .read(serversProvider.notifier)
          .toggleFavorite('entry-fi-02', true);
      await tester.pumpAndSettle();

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
        'displays Favorites section excluding stub servers, highlights active row, and scrolls >5 favorites without overflow',
        (WidgetTester tester) async {
      final _SpySelectSimClient sim = _SpySelectSimClient();
      addTearDown(sim.dispose);

      final ProviderContainer container = await _pumpFlyoutHarness(
        tester,
        client: sim,
        reasonsRepo: reasonsRepo,
      );

      final List<pb.ServerSummary> customServers = <pb.ServerSummary>[
        _makeServer(
          entryId: 'fav-1',
          remarks: 'Germany #1',
          countryCode: 'DE',
          isFavorite: true,
          latencyMs: 35,
        ),
        _makeServer(
          entryId: 'fav-2',
          remarks: 'Finland #2',
          countryCode: 'FI',
          isFavorite: true,
          latencyMs: 120,
        ),
        _makeServer(
          entryId: 'fav-3',
          remarks: 'Netherlands #3',
          countryCode: 'NL',
          isFavorite: true,
          latencyMs: 0,
        ),
        _makeServer(
          entryId: 'fav-4',
          remarks: 'United States #4',
          countryCode: 'US',
          isFavorite: true,
          latencyMs: 240,
        ),
        _makeServer(
          entryId: 'fav-5',
          remarks: 'Japan #5',
          countryCode: 'JP',
          isFavorite: true,
          latencyMs: 185,
        ),
        _makeServer(
          entryId: 'fav-6',
          remarks: 'Singapore #6',
          countryCode: 'SG',
          isFavorite: true,
          latencyMs: 210,
        ),
        _makeServer(
          entryId: 'fav-stub',
          remarks: 'Stub Notice',
          serverClass: pb.ServerClass.SERVER_CLASS_STUB,
          isFavorite: true,
        ),
        _makeServer(
          entryId: 'nonfav-1',
          remarks: 'France NonFav',
          countryCode: 'FR',
          isFavorite: false,
          latencyMs: 40,
        ),
      ];

      container.read(serversProvider.notifier).applyServerList(
            customServers,
            activeEntryId: 'fav-1',
            lastGoodEntryId: 'fav-1',
          );
      await tester.pumpAndSettle();

      final Text titleWidget = tester.widget<Text>(
        find.byKey(TrayFlyoutView.serverSectionTitleKey),
      );
      expect(titleWidget.data, 'Избранные');
      expect(find.text('6 серверов'), findsOneWidget);

      // Stub and non-favorite servers are excluded.
      expect(
        find.byKey(const ValueKey<String>('flyout-server-fav-stub')),
        findsNothing,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-nonfav-1')),
        findsNothing,
      );

      // Active favorite row has compact ~34-38 px height, accent check, and surfaceHi fill.
      final Finder fav1Row =
          find.byKey(const ValueKey<String>('flyout-server-fav-1'));
      expect(fav1Row, findsOneWidget);
      final double fav1Height = tester.getSize(fav1Row).height;
      expect(fav1Height, greaterThanOrEqualTo(34.0));
      expect(fav1Height, lessThanOrEqualTo(40.0));
      expect(
        find.descendant(
            of: fav1Row, matching: find.byIcon(Icons.check_rounded)),
        findsOneWidget,
      );
      final Material fav1Material = tester.widget<Material>(
        find.descendant(of: fav1Row, matching: find.byType(Material)).first,
      );
      expect(fav1Material.color, AppTokens.surfaceHi);

      // Missing ping renders '—' via LatencyChip.
      final Finder fav3Row =
          find.byKey(const ValueKey<String>('flyout-server-fav-3'));
      expect(
        find.descendant(of: fav3Row, matching: find.text('—')),
        findsOneWidget,
      );

      // Scroll inside compact list to reach fav-6 and tap it.
      await tester.scrollUntilVisible(
        find.byKey(const ValueKey<String>('flyout-server-fav-6')),
        40,
        scrollable: find.descendant(
          of: find.byKey(TrayFlyoutView.serverListKey),
          matching: find.byType(Scrollable),
        ),
      );
      await tester.pumpAndSettle();

      // Use sim-compatible entryId when testing real selectServer RPC.
      final pb.GetSnapshotResponse snap = await sim.getSnapshot();
      final List<pb.ServerSummary> simFavs = <pb.ServerSummary>[
        snap.servers[0].deepCopy()..isFavorite = true,
        snap.servers[1].deepCopy()..isFavorite = true,
        snap.servers[2].deepCopy()..isFavorite = false,
      ];
      container.read(serversProvider.notifier).applyServerList(
            simFavs,
            activeEntryId: 'entry-de-01',
            lastGoodEntryId: 'entry-de-01',
          );
      await tester.pumpAndSettle();

      // Tap while idle -> reconnectIfActive == false.
      await tester.tap(
        find.byKey(const ValueKey<String>('flyout-server-entry-fi-02')),
      );
      await tester.pumpAndSettle();
      expect(sim.selectRequests.last.entryId, 'entry-fi-02');
      expect(sim.selectRequests.last.reconnectIfActive, isFalse);
      expect(container.read(serversProvider).activeEntryId, 'entry-fi-02');

      // Tap while connected -> reconnectIfActive == true.
      container.read(connectionProvider.notifier).applySnapshot(
            pb.GetSnapshotResponse(
              currentSeq: snap.currentSeq + 1,
              servers: simFavs,
              subscription: snap.subscription,
              settings: snap.settings,
              status: pb.EngineStatus(
                state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
                activeEntryId: 'entry-fi-02',
              ),
            ),
          );
      await tester.pumpAndSettle();

      await tester.tap(
        find.byKey(const ValueKey<String>('flyout-server-entry-de-01')),
      );
      await tester.pumpAndSettle();
      expect(sim.selectRequests.last.entryId, 'entry-de-01');
      expect(sim.selectRequests.last.reconnectIfActive, isTrue);
      expect(container.read(serversProvider).activeEntryId, 'entry-de-01');
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'falls back to Auto pool plus up to 3 recent/available servers when no favorites exist',
        (WidgetTester tester) async {
      final _SpySelectSimClient sim = _SpySelectSimClient();
      addTearDown(sim.dispose);

      final ProviderContainer container = await _pumpFlyoutHarness(
        tester,
        client: sim,
        reasonsRepo: reasonsRepo,
      );

      final pb.GetSnapshotResponse snap = await sim.getSnapshot();
      // 1 pool (without countryCode -> Auto icon) + 4 regular servers (srv-4 is lastUsed) + 1 stub.
      final List<pb.ServerSummary> noFavorites = <pb.ServerSummary>[
        _makeServer(
          entryId: 'pool-auto',
          remarks: 'Авто-выбор',
          countryCode: '',
          serverClass: pb.ServerClass.SERVER_CLASS_POOL,
          isFavorite: false,
          latencyMs: 28,
        ),
        _makeServer(
          entryId: 'srv-1',
          remarks: 'Germany #1',
          countryCode: 'DE',
          isFavorite: false,
          latencyMs: 42,
        ),
        _makeServer(
          entryId: 'srv-2',
          remarks: 'Finland #2',
          countryCode: 'FI',
          isFavorite: false,
          latencyMs: 55,
        ),
        _makeServer(
          entryId: 'srv-3',
          remarks: 'Netherlands #3',
          countryCode: 'NL',
          isFavorite: false,
          latencyMs: 63,
        ),
        _makeServer(
          entryId: 'srv-4',
          remarks: 'Poland Recent',
          countryCode: 'PL',
          isFavorite: false,
          isLastUsed: true,
          latencyMs: 70,
        ),
        _makeServer(
          entryId: 'stub-1',
          remarks: 'Stub Notice',
          serverClass: pb.ServerClass.SERVER_CLASS_STUB,
          isFavorite: false,
        ),
      ];

      container.read(serversProvider.notifier).applyServerList(
            noFavorites,
            activeEntryId: 'pool-auto',
            lastGoodEntryId: 'srv-4',
          );
      await tester.pumpAndSettle();

      final Text titleWidget = tester.widget<Text>(
        find.byKey(TrayFlyoutView.serverSectionTitleKey),
      );
      expect(titleWidget.data, 'Быстрый выбор');
      expect(find.text('4 сервера'), findsOneWidget);

      // Auto pool + recent srv-4 + first 2 available (srv-1, srv-2); srv-3 & stub excluded.
      final Finder poolRow =
          find.byKey(const ValueKey<String>('flyout-server-pool-auto'));
      expect(poolRow, findsOneWidget);
      expect(
        find.descendant(of: poolRow, matching: find.byIcon(Icons.auto_awesome)),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-srv-4')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-srv-1')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-srv-2')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-srv-3')),
        findsNothing,
      );
      expect(
        find.byKey(const ValueKey<String>('flyout-server-stub-1')),
        findsNothing,
      );

      // When pool is absent and no favorites exist, up to 3 servers are shown without Auto.
      container.read(serversProvider.notifier).applyServerList(
            noFavorites.sublist(1),
            activeEntryId: 'srv-1',
            lastGoodEntryId: 'srv-4',
          );
      await tester.pumpAndSettle();
      expect(find.text('3 сервера'), findsOneWidget);
      expect(
        find.byKey(const ValueKey<String>('flyout-server-pool-auto')),
        findsNothing,
      );

      // Tapping a fallback server from real sim list triggers selectServer(serverId).
      final List<pb.ServerSummary> simNoFavs = snap.servers
          .map((pb.ServerSummary s) => s.deepCopy()..isFavorite = false)
          .toList(growable: false);
      container.read(serversProvider.notifier).applyServerList(
            simNoFavs,
            activeEntryId: 'entry-de-01',
            lastGoodEntryId: 'entry-de-01',
          );
      await tester.pumpAndSettle();

      await tester.tap(
        find.byKey(const ValueKey<String>('flyout-server-entry-nl-03')),
      );
      await tester.pumpAndSettle();
      expect(sim.selectRequests.last.entryId, 'entry-nl-03');
      expect(container.read(serversProvider).activeEntryId, 'entry-nl-03');
      expect(tester.takeException(), isNull);
    });

    testWidgets('hides server selection block when subscription is missing',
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
      );
      expect(find.byKey(TrayFlyoutView.serverCardKey), findsOneWidget);

      final pb.GetSnapshotResponse snap = await sim.getSnapshot();
      final pb.GetSnapshotResponse noSubSnap = pb.GetSnapshotResponse(
        currentSeq: snap.currentSeq + 1,
        servers: const <pb.ServerSummary>[],
        subscription: pb.SubscriptionInfo(),
        settings: snap.settings,
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
        ),
      );
      container.read(connectionProvider.notifier).applySnapshot(noSubSnap);
      container.read(subscriptionProvider.notifier).applySnapshot(noSubSnap);
      container.read(serversProvider.notifier).applySnapshot(noSubSnap);
      await tester.pumpAndSettle();

      expect(find.byKey(TrayFlyoutView.serverCardKey), findsNothing);
      expect(find.byKey(TrayFlyoutView.serverListKey), findsNothing);
      expect(find.byKey(TrayFlyoutView.orbKey), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    for (final Brightness brightness in <Brightness>[
      Brightness.dark,
      Brightness.light,
    ]) {
      testWidgets(
          'renders favorites and fallback at 320x420 in ${brightness.name} theme without overflow',
          (WidgetTester tester) async {
        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 5),
        );
        addTearDown(sim.dispose);

        final ThemeData theme =
            brightness == Brightness.dark ? AppTheme.dark() : AppTheme.light();

        final ProviderContainer container = await _pumpFlyoutHarness(
          tester,
          client: sim,
          reasonsRepo: reasonsRepo,
          textScale: 1.3,
          theme: theme,
        );

        final BuildContext ctx = tester.element(find.byType(TrayFlyoutView));
        expect(AppPalette.of(ctx).brightness, brightness);
        expect(find.byKey(TrayFlyoutView.serverCardKey), findsOneWidget);
        expect(tester.takeException(), isNull);

        // Switch to fallback (no favorites) and verify zero overflow too.
        await container
            .read(serversProvider.notifier)
            .toggleFavorite('entry-de-01', false);
        await tester.pumpAndSettle();
        final Text titleWidget = tester.widget<Text>(
          find.byKey(TrayFlyoutView.serverSectionTitleKey),
        );
        expect(titleWidget.data, 'Быстрый выбор');
        expect(tester.takeException(), isNull);
      });
    }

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
      expect(
        tester.getSize(find.byKey(TrayFlyoutView.rootKey)),
        AppTokens.flyoutWindowSize,
      );
      expect(tester.takeException(), isNull);

      // Even if viewport briefly differs (e.g. DPI / resize), flyout fills it
      // completely instead of rendering a fixed 320x420 box over a larger frame.
      tester.view.physicalSize = const Size(380, 640);
      await tester.pumpAndSettle();
      expect(
        tester.getSize(find.byKey(TrayFlyoutView.rootKey)),
        const Size(380, 640),
      );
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
    testWidgets(
        'manual favorite remains available at 320x420 without a subscription',
        (WidgetTester tester) async {
      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);
      final String subId = (await sim.getSnapshot()).subscription.id;
      await sim.deleteSubscription(subId);
      final pb.ServerSummary manual = (await sim.addManualServer(
              'vless://11111111-2222-4333-8444-555555555555@example.com:443'))
          .server;
      await sim.toggleFavorite(
          pb.ToggleFavoriteRequest(entryId: manual.entryId, isFavorite: true));
      await _pumpFlyoutHarness(tester,
          client: sim, reasonsRepo: _loadSyncReasonsRepo());
      expect(find.text('Ручной'), findsNothing);
      expect(find.byKey(TrayFlyoutView.serverCardKey), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}
