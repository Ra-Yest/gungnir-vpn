import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/servers/servers.dart';

import '../../components/test_harness.dart';

class _TestServersSimClient extends SimEngineClient {
  _TestServersSimClient({
    List<pb.ServerSummary>? customServers,
    this.failList = false,
    this.failToggleFavorite = false,
  }) : _customServers = customServers;

  final List<pb.ServerSummary>? _customServers;
  final bool failList;
  final bool failToggleFavorite;

  @override
  Future<pb.ListServersResponse> listServers(pb.ListServersRequest request) async {
    if (failList) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated list failure',
      );
    }
    if (_customServers != null) {
      return pb.ListServersResponse(
        servers: _customServers.map((pb.ServerSummary s) => s.deepCopy()).toList(),
        activeEntryId: _customServers.first.entryId,
        lastGoodEntryId: _customServers.first.entryId,
      );
    }
    return super.listServers(request);
  }

  @override
  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  ) async {
    if (failToggleFavorite) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated favorite failure',
      );
    }
    return super.toggleFavorite(request);
  }
}

List<pb.ServerSummary> _buildTenServers() {
  return <pb.ServerSummary>[
    pb.ServerSummary(
      entryId: 'pool-auto',
      subscriptionId: 'sub-1',
      remarks: 'Best Auto',
      description: 'Automatic failover pool',
      countryCode: 'DE',
      serverClass: pb.ServerClass.SERVER_CLASS_POOL,
      networkTags: const <String>['wifi'],
      isFavorite: true,
      isLastUsed: true,
      latencyMs: 35,
      exitIp: '198.51.100.1',
      geoCountryCode: 'DE',
      nodeCount: 4,
    ),
    pb.ServerSummary(
      entryId: 'srv-de-1',
      subscriptionId: 'sub-1',
      remarks: 'Germany #1',
      description: 'Frankfurt Direct',
      countryCode: 'DE',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      networkTags: const <String>['wifi', 'lte'],
      isFavorite: true,
      latencyMs: 42,
      exitIp: '198.51.100.11',
      geoCountryCode: 'DE',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-de-2',
      subscriptionId: 'sub-1',
      remarks: 'Germany #2',
      countryCode: 'DE',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 48,
      exitIp: '198.51.100.12',
      geoCountryCode: 'DE',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-fi-1',
      subscriptionId: 'sub-1',
      remarks: 'Finland #1',
      countryCode: 'FI',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 55,
      exitIp: '198.51.100.21',
      geoCountryCode: 'FI',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-fi-2',
      subscriptionId: 'sub-1',
      remarks: 'Finland #2',
      countryCode: 'FI',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 61,
      exitIp: '198.51.100.22',
      geoCountryCode: 'FI',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-nl-1',
      subscriptionId: 'sub-1',
      remarks: 'Netherlands #1',
      countryCode: 'NL',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 70,
      exitIp: '198.51.100.31',
      geoCountryCode: 'NL',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-nl-2',
      subscriptionId: 'sub-1',
      remarks: 'Netherlands #2',
      countryCode: 'NL',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 72,
      exitIp: '198.51.100.32',
      geoCountryCode: 'NL',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-us-1',
      subscriptionId: 'sub-1',
      remarks: 'USA #1',
      countryCode: 'US',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 145,
      exitIp: '198.51.100.41',
      geoCountryCode: 'US',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-se-1',
      subscriptionId: 'sub-1',
      remarks: 'Sweden #1',
      countryCode: 'SE',
      serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
      latencyMs: 59,
      exitIp: '198.51.100.51',
      geoCountryCode: 'SE',
      nodeCount: 1,
    ),
    pb.ServerSummary(
      entryId: 'srv-stub-1',
      subscriptionId: 'sub-1',
      remarks: 'Приложение не поддерживается',
      description: 'Stub entry',
      serverClass: pb.ServerClass.SERVER_CLASS_STUB,
      nodeCount: 1,
    ),
  ];
}

Widget _buildServersHarness({
  required SimEngineClient sim,
  bool autoLoadOnInit = true,
}) {
  return ProviderScope(
    key: UniqueKey(),
    overrides: <Override>[
      engineClientProvider.overrideWithValue(sim),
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
        home: Scaffold(
          backgroundColor: AppTokens.bg,
          body: ServersScreen(autoLoadOnInit: autoLoadOnInit),
        ),
      ),
    ),
  );
}

void main() {
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('ServersScreen', () {
    testWidgets(
      'groups by country when >8 servers, pins Auto pool, shows Recent, collapses stubs, and respects Streamer Mode',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _TestServersSimClient sim = _TestServersSimClient(
          customServers: _buildTenServers(),
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(_buildServersHarness(sim: sim));
        await tester.pumpAndSettle();

        // Pinned Auto pool section & Recent section visible
        expect(find.text('Автовыбор'), findsOneWidget);
        expect(find.text('Недавние'), findsOneWidget);
        expect(find.text('Авто · Best Auto'), findsWidgets);

        // Country grouping headers visible (>8 non-stub servers)
        expect(find.textContaining('DE'), findsWidgets);
        await tester.scrollUntilVisible(
          find.text('🇫🇮 FI'),
          200,
          scrollable: find.byType(Scrollable).first,
        );
        expect(find.text('🇫🇮 FI'), findsOneWidget);
        await tester.scrollUntilVisible(
          find.text('🇳🇱 NL'),
          200,
          scrollable: find.byType(Scrollable).first,
        );
        expect(find.text('🇳🇱 NL'), findsOneWidget);

        // Stub section is collapsed by default
        expect(find.byKey(ServersScreen.stubExpansionKey), findsOneWidget);
        expect(find.text('Приложение не поддерживается'), findsNothing);

        // Expand stub section
        await tester.ensureVisible(find.byKey(ServersScreen.stubExpansionKey));
        await tester.tap(find.byKey(ServersScreen.stubExpansionKey));
        await tester.pumpAndSettle();
        expect(find.text('Приложение не поддерживается'), findsOneWidget);

        // Streamer Mode masks geo exit IP
        expect(find.textContaining('198.51.100.1'), findsWidgets);
        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(ServersScreen)),
        );
        await container.read(streamerModeProvider.notifier).setEnabled(true);
        await tester.pumpAndSettle();

        expect(find.textContaining('198.•••.•••.•••'), findsWidgets);
        expect(find.textContaining('198.51.100.11'), findsNothing);
      },
    );

    testWidgets(
      'supports search, All/Favorites filter, and favorites persistence across refresh',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(_buildServersHarness(sim: sim));
        await tester.pumpAndSettle();

        // Search filters down to Finland
        await tester.enterText(
          find.byKey(ServersScreen.searchFieldKey),
          'Helsinki',
        );
        await tester.pumpAndSettle();

        expect(find.text('FI Helsinki #2'), findsOneWidget);
        expect(find.textContaining('NL Amsterdam #3'), findsNothing);

        // Toggle favorite on FI Helsinki #2 while filtered
        await tester.tap(find.byTooltip('Добавить в избранное').first);
        await tester.pumpAndSettle();

        // Clear search and switch to Favorites filter
        await tester.enterText(find.byKey(ServersScreen.searchFieldKey), '');
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(ServersScreen.filterFavoritesKey));
        await tester.pumpAndSettle();

        expect(find.text('FI Helsinki #2'), findsOneWidget);
        expect(find.textContaining('NL Amsterdam #3'), findsNothing);

        // Repeat refresh preserves favorite state (idempotency)
        await tester.tap(find.byKey(ServersScreen.refreshButtonKey));
        await tester.pumpAndSettle();
        expect(find.text('FI Helsinki #2'), findsOneWidget);
        expect(find.textContaining('NL Amsterdam #3'), findsNothing);

        // Switch back to All
        await tester.tap(find.byKey(ServersScreen.filterAllKey));
        await tester.pumpAndSettle();
        expect(find.textContaining('NL Amsterdam #3'), findsOneWidget);
      },
    );

    testWidgets(
      'triggers and cancels batch ping and handles RPC error cleanly',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 200),
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(_buildServersHarness(sim: sim));
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(ServersScreen.pingButtonKey));
        await tester.pump();

        expect(find.byKey(ServersScreen.cancelPingButtonKey), findsOneWidget);
        expect(find.textContaining('Проверка пинга:'), findsOneWidget);

        await tester.tap(find.byKey(ServersScreen.cancelPingButtonKey));
        await tester.pumpAndSettle();

        expect(find.byKey(ServersScreen.pingButtonKey), findsOneWidget);

        // Negative test 1: toggleFavorite error keeps UI stable without crash
        final _TestServersSimClient favFailSim = _TestServersSimClient(
          failToggleFavorite: true,
        );
        addTearDown(favFailSim.dispose);

        await tester.pumpWidget(_buildServersHarness(sim: favFailSim));
        await tester.pumpAndSettle();

        await tester.tap(find.byTooltip('Добавить в избранное').first);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);

        // Negative test 2: listServers error surfaces InlineNotice without crash
        final _TestServersSimClient failingSim = _TestServersSimClient(
          failList: true,
        );
        addTearDown(failingSim.dispose);

        await tester.pumpWidget(_buildServersHarness(sim: failingSim));
        await tester.pumpAndSettle();

        expect(find.textContaining('Ошибка:'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
