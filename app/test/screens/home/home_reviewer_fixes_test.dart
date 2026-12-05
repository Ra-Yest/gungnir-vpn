import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/l10n/app_localizations_ru.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';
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

class _FailingEngineClient extends SimEngineClient {
  _FailingEngineClient({super.scenario});

  bool failDisconnect = false;
  bool failSetSettings = false;
  bool failResetError = false;
  bool failConnect = false;
  bool failSelectServer = false;
  bool failToggleFavorite = false;
  bool failRefreshSubscription = false;

  int disconnectCalls = 0;
  int setSettingsCalls = 0;
  int resetErrorCalls = 0;
  int selectServerCalls = 0;
  int toggleFavoriteCalls = 0;
  int refreshSubscriptionCalls = 0;

  @override
  Future<pb.DisconnectResponse> disconnect() {
    disconnectCalls++;
    if (failDisconnect) {
      return Future<pb.DisconnectResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'disconnect pipe closed',
          requestId: 'req-disc-fail',
        ),
      );
    }
    return super.disconnect();
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) {
    setSettingsCalls++;
    if (failSetSettings) {
      return Future<pb.SetSettingsResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'setSettings pipe closed',
          requestId: 'req-settings-fail',
        ),
      );
    }
    return super.setSettings(settings);
  }

  @override
  Future<pb.ResetErrorResponse> resetError() {
    resetErrorCalls++;
    if (failResetError) {
      return Future<pb.ResetErrorResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'resetError pipe closed',
          requestId: 'req-reset-fail',
        ),
      );
    }
    return super.resetError();
  }

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) {
    if (failConnect) {
      return Future<pb.ConnectResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'connect pipe closed',
          requestId: 'req-conn-fail',
        ),
      );
    }
    return super.connect(request);
  }

  @override
  Future<pb.SelectServerResponse> selectServer(pb.SelectServerRequest request) {
    selectServerCalls++;
    if (failSelectServer) {
      return Future<pb.SelectServerResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'selectServer pipe closed',
          requestId: 'req-select-fail',
        ),
      );
    }
    return super.selectServer(request);
  }

  @override
  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  ) {
    toggleFavoriteCalls++;
    if (failToggleFavorite) {
      return Future<pb.ToggleFavoriteResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'toggleFavorite pipe closed',
          requestId: 'req-fav-fail',
        ),
      );
    }
    return super.toggleFavorite(request);
  }

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) {
    refreshSubscriptionCalls++;
    if (failRefreshSubscription) {
      return Future<pb.RefreshSubscriptionResponse>.error(
        const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'refreshSubscription pipe closed',
          requestId: 'req-refresh-fail',
        ),
      );
    }
    return super.refreshSubscription(request);
  }
}

Widget _buildHomeHarness({
  required EngineClient client,
  required ReasonsRepository reasonsRepo,
  Size viewportSize = const Size(420, 760),
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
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
  final AppLocalizations l10n = AppLocalizationsRu();
  const AppPalette palette = AppPalette.dark;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('Switching Streamer Mode IP masking', () {
    test('prefers lastServer.remarks and masks previousExitIp when streamerMode is true', () {
      final pb.ServerSummary activeServer = pb.ServerSummary(
        entryId: 'entry-de-01',
        remarks: 'Frankfurt',
      );
      final pb.ServerSummary lastServer = pb.ServerSummary(
        entryId: 'entry-fi-02',
        remarks: 'Helsinki',
      );

      // 1. With lastServer.remarks available, prefers remarks and never exposes IP.
      final HomeStatusPresentation withLastServer =
          resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          previousExitIp: '95.142.33.12',
          activeOutboundTag: 'proxy-de-1',
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
        activeServer: activeServer,
        lastServer: lastServer,
        streamerMode: true,
      );
      expect(withLastServer.subtitle, 'Был Helsinki, будет Frankfurt');
      expect(withLastServer.subtitle, isNot(contains('95.142.33.12')));

      // 2. Without lastServer, masks IPv4 previousExitIp via maskIpAddress.
      final HomeStatusPresentation maskedIpv4 = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          previousExitIp: '95.142.33.12',
          activeOutboundTag: 'proxy-de-1',
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
        activeServer: activeServer,
        streamerMode: true,
      );
      expect(maskedIpv4.subtitle, 'Был 95.•••.•••.•••, будет Frankfurt');
      expect(maskedIpv4.subtitle, isNot(contains('95.142.33.12')));

      // 3. Without lastServer, masks IPv6 previousExitIp via maskIpAddress.
      final HomeStatusPresentation maskedIpv6 = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          previousExitIp: '2001:db8::42',
          activeOutboundTag: 'proxy-de-1',
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
        activeServer: activeServer,
        streamerMode: true,
      );
      expect(maskedIpv6.subtitle, 'Был 2001:••••:••••, будет Frankfurt');
      expect(maskedIpv6.subtitle, isNot(contains('2001:db8::42')));
    });

    testWidgets('HomeScreen hides previousExitIp in Switching state when Streamer Mode is enabled', (
      WidgetTester tester,
    ) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = SimEngineClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        _buildHomeHarness(client: sim, reasonsRepo: reasonsRepo),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );

      // Enable Streamer Mode.
      await container.read(streamerModeProvider.notifier).setEnabled(true);
      await tester.pumpAndSettle();

      // Transition to Switching with an IPv4 previousExitIp and empty remarks on lastServer.
      container.read(serversProvider.notifier).applyServerList(
        <pb.ServerSummary>[
          pb.ServerSummary(
            entryId: 'entry-de-01',
            remarks: 'DE Frankfurt #1',
            countryCode: 'DE',
          ),
        ],
        activeEntryId: 'entry-de-01',
        lastGoodEntryId: '',
      );
      container.read(connectionProvider.notifier).applySnapshot(
            pb.GetSnapshotResponse(
              currentSeq: Int64(42),
              status: pb.EngineStatus(
                state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
                activeEntryId: 'entry-de-01',
                previousExitIp: '198.51.100.10',
                activeOutboundTag: 'proxy-de-2',
              ),
            ),
          );
      await tester.pumpAndSettle();

      expect(find.textContaining('198.51.100.10'), findsNothing);
      expect(find.textContaining('198.•••.•••.•••'), findsOneWidget);
    });
  });

  group('Graceful handling of async RPC errors in Home UI callbacks', () {
    testWidgets('HomeScreen catches RPC failures on Escape, ModeSwitcher, StreamerMode, and ReasonCard.onAction', (
      WidgetTester tester,
    ) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final _FailingEngineClient client = _FailingEngineClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(client.dispose);

      await tester.pumpWidget(
        _buildHomeHarness(client: client, reasonsRepo: reasonsRepo),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );

      // Connect so Escape and StreamerMode toggle are active.
      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();

      client.failDisconnect = true;
      client.failSetSettings = true;
      client.failResetError = true;
      client.failConnect = true;

      // Move keyboard focus into HomeScreen, then trigger Escape shortcut.
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();

      // 1. Escape shortcut disconnect failure is caught gracefully.
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.disconnectCalls, 1);
      expect(container.read(connectionProvider).errorMessage, isNotEmpty);

      // 2. Mode switcher failure is caught gracefully.
      await tester.tap(find.text('Zapret'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.setSettingsCalls, 1);
      expect(container.read(settingsProvider).errorMessage, isNotEmpty);

      // 3. Streamer Mode toggle failure is caught gracefully.
      await tester.tap(find.textContaining('198.51.100.10'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.setSettingsCalls, 2);
      expect(container.read(settingsProvider).errorMessage, isNotEmpty);

      // 4. ReasonCard.onAction failure (CORE_CRASH -> resetError/connect) is caught gracefully.
      container.read(connectionProvider.notifier).applySnapshot(
            pb.GetSnapshotResponse(
              currentSeq: Int64(77),
              status: pb.EngineStatus(
                state: pb.ConnectionState.CONNECTION_STATE_FAULT,
                reasonCode: pb.ReasonCode.REASON_CODE_CORE_CRASH,
                detail: 'core exited',
              ),
            ),
          );
      await tester.pumpAndSettle();

      final Finder reasonActionBtn = find.descendant(
        of: find.byType(ReasonCard),
        matching: find.byType(FilledButton),
      );
      await tester.ensureVisible(reasonActionBtn);
      await tester.tap(reasonActionBtn);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.resetErrorCalls, 1);
      expect(container.read(connectionProvider).errorMessage, isNotEmpty);
    });

    testWidgets('HomeServersPanel catches RPC failures on selectServer and toggleFavorite', (
      WidgetTester tester,
    ) async {
      const Size wideSize = Size(1024, 760);
      tester.view.physicalSize = wideSize;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final _FailingEngineClient client = _FailingEngineClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(client.dispose);

      await tester.pumpWidget(
        _buildHomeHarness(
          client: client,
          reasonsRepo: reasonsRepo,
          viewportSize: wideSize,
        ),
      );
      await tester.pumpAndSettle();

      client.failSelectServer = true;
      client.failToggleFavorite = true;

      // Tap server row -> selectServer fails without unhandled rejection.
      await tester.tap(find.text('FI Helsinki #2'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.selectServerCalls, 1);

      // Tap favorite star icon -> toggleFavorite fails without unhandled rejection.
      final Finder starButtons = find.descendant(
        of: find.byKey(HomeScreen.serversPanelKey),
        matching: find.byType(IconButton),
      );
      await tester.tap(starButtons.first);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.toggleFavoriteCalls, 1);
    });

    testWidgets('SubscriptionSheet catches RPC failure on refresh and surfaces error', (
      WidgetTester tester,
    ) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final _FailingEngineClient client = _FailingEngineClient(
        scenario: SimScenario.happyPath,
      );
      addTearDown(client.dispose);

      await tester.pumpWidget(
        _buildHomeHarness(client: client, reasonsRepo: reasonsRepo),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(HomeScreen.profileChipKey));
      await tester.pumpAndSettle();
      expect(find.byType(SubscriptionSheet), findsOneWidget);

      client.failRefreshSubscription = true;
      await tester.tap(find.text('Обновить'));
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(client.refreshSubscriptionCalls, 1);
      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(SubscriptionSheet)),
      );
      expect(container.read(subscriptionProvider).errorMessage, isNotEmpty);
      expect(find.textContaining('Ошибка:'), findsOneWidget);
    });
  });
}
