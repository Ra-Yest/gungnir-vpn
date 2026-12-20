import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/system_proxy_lifecycle.dart';
import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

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

Widget _buildHomeHarness({
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
  Size viewportSize = const Size(420, 760),
  VoidCallback? onOpenServers,
  VoidCallback? onOpenRules,
  VoidCallback? onOpenDiagnostics,
  VoidCallback? onOpenSettings,
  ValueChanged<String>? onOpenUrl,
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
        home: Scaffold(
          backgroundColor: AppTokens.bg,
          body: HomeScreen(
            onOpenServers: onOpenServers,
            onOpenRules: onOpenRules,
            onOpenDiagnostics: onOpenDiagnostics,
            onOpenSettings: onOpenSettings,
            onOpenUrl: onOpenUrl,
          ),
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

  group('HomeScreen layout, interactions & reasons matrix', () {
    testWidgets('renders 5 above-fold elements, clamps profile <=25 chars, toggles Streamer Mode & Windows mode switcher', (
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

      sim.setSubscriptionForTest(
        pb.SubscriptionInfo(
          id: 'sub-long',
          title: 'Очень длинное имя подписки для проверки 25 символов',
          uploadBytes: Int64(536870912),
          downloadBytes: Int64(2147483648),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1798200000),
          serverNowUnix: Int64(1795608000),
          usagePercent: 25,
          announceText: 'Технические работы завершены',
          announceSha256: 'hash-announce-01',
        ),
      );

      int rulesTaps = 0;
      int checkTaps = 0;
      int serversTaps = 0;
      int settingsTaps = 0;

      await tester.pumpWidget(
        _buildHomeHarness(
          sim: sim,
          reasonsRepo: reasonsRepo,
          viewportSize: size,
          onOpenRules: () => rulesTaps++,
          onOpenDiagnostics: () => checkTaps++,
          onOpenServers: () => serversTaps++,
          onOpenSettings: () => settingsTaps++,
        ),
      );
      await tester.pumpAndSettle();

      // 5 core elements above fold + Windows mode switcher
      final Finder profileChip = find.byKey(HomeScreen.profileChipKey);
      expect(profileChip, findsOneWidget);
      final Text profileText = tester.widget<Text>(
        find.descendant(of: profileChip, matching: find.byType(Text)),
      );
      expect(profileText.data!.characters.length, lessThanOrEqualTo(25));

      expect(find.byType(ConnectOrb), findsOneWidget);
      expect(find.byType(StatusHeader), findsOneWidget);
      expect(find.byType(NodeChip), findsOneWidget);
      expect(find.byKey(HomeScreen.compactSpeedKey), findsOneWidget);
      expect(find.byKey(HomeScreen.modeSwitcherKey), findsOneWidget);
      expect(find.byKey(HomeScreen.serversPanelKey), findsNothing);

      // Connect via primary action button -> ConnectedVerified
      await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
      await tester.pumpAndSettle();

      expect(find.text('VPN включён'), findsOneWidget);
      expect(find.textContaining('198.51.100.10'), findsOneWidget);

      final scope = ProviderScope.containerOf(tester.element(find.byType(HomeScreen)));
      const endpoint = '127.0.0.1:18080';
      for (final (address, outcome, label) in [
        (endpoint, ProxyOutcome.failed, 'Не удалось настроить системный прокси'),
        (endpoint, ProxyOutcome.applied, 'Системный прокси'),
        (endpoint, ProxyOutcome.inactive, null),
        ('', ProxyOutcome.inactive, 'TUN'),
      ]) {
        scope.read(proxyOutcomeProvider.notifier).state = outcome;
        final status = scope.read(connectionProvider).status.deepCopy()
          ..systemProxyAddress = address;
        scope.read(connectionProvider.notifier).applySnapshot(
          pb.GetSnapshotResponse(status: status),
        );
        await tester.pumpAndSettle();
        if (label != null) expect(find.text(label), findsOneWidget);
        if (outcome != ProxyOutcome.applied) {
          expect(find.text('Системный прокси'), findsNothing);
        }
      }

      // Click exit IP line -> Streamer Mode hides IP
      await tester.tap(find.textContaining('198.51.100.10'));
      await tester.pumpAndSettle();
      expect(find.textContaining('198.•••.•••.•••'), findsOneWidget);
      expect(find.textContaining('198.51.100.10'), findsNothing);

      // Windows mode switcher (VPN | Zapret | Гибрид)
      await tester.tap(find.text('Zapret'));
      await tester.pumpAndSettle();
      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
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

      // Dismiss AnnounceBanner by hash (below fold -> scroll into view)
      expect(find.byType(AnnounceBanner), findsOneWidget);
      await tester.ensureVisible(find.byTooltip('Скрыть объявление'));
      await tester.tap(find.byTooltip('Скрыть объявление'));
      await tester.pumpAndSettle();
      expect(find.byType(AnnounceBanner), findsNothing);

      // Shortcuts, NodeChip, Settings
      await tester.ensureVisible(find.byType(NodeChip));
      await tester.tap(find.byType(NodeChip));
      await tester.pumpAndSettle();
      expect(serversTaps, 1);

      await tester.ensureVisible(find.byKey(HomeScreen.settingsButtonKey));
      await tester.tap(find.byKey(HomeScreen.settingsButtonKey));
      await tester.pumpAndSettle();
      expect(settingsTaps, 1);

      await tester.ensureVisible(find.byKey(HomeScreen.rulesShortcutKey));
      await tester.tap(find.byKey(HomeScreen.rulesShortcutKey));
      await tester.pumpAndSettle();
      expect(rulesTaps, 1);

      await tester.ensureVisible(find.byKey(HomeScreen.checkShortcutKey));
      await tester.tap(find.byKey(HomeScreen.checkShortcutKey));
      await tester.pumpAndSettle();
      expect(checkTaps, 1);
    });

    testWidgets('shows two-column Servers pane at >= 900px and never duplicates inside AppShell', (
      WidgetTester tester,
    ) async {
      const Size wideSize = Size(1024, 760);
      tester.view.physicalSize = wideSize;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);

      // Standalone HomeScreen at >= 900px renders built-in HomeServersPanel
      await tester.pumpWidget(
        _buildHomeHarness(
          sim: sim,
          reasonsRepo: reasonsRepo,
          viewportSize: wideSize,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(HomeScreen.serversPanelKey), findsOneWidget);
      expect(find.text('FI Helsinki #2'), findsOneWidget);

      // Selecting a server in side panel updates activeEntryId
      await tester.tap(find.text('FI Helsinki #2'));
      await tester.pumpAndSettle();
      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      expect(container.read(serversProvider).activeEntryId, 'entry-fi-02');

      // Inside AppShell with splitHomeWithServers=true -> single side panel
      final GoRouter router = createAppRouter(
        builders: AppScreenBuilders(
          home: (_) => const HomeScreen(),
          servers: (_) => const HomeServersPanel(),
          splitHomeWithServers: true,
        ),
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        ProviderScope(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(sim),
            reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
            reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
          ],
          child: MediaQuery(
            data: const MediaQueryData(
              size: Size(1400, 760),
              disableAnimations: true,
            ),
            child: MaterialApp.router(
              theme: AppTheme.dark(),
              locale: const Locale('ru'),
              supportedLocales: AppLocalizations.supportedLocales,
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              routerConfig: router,
            ),
          ),
        ),
      );
      tester.view.physicalSize = const Size(1400, 760);
      await tester.pumpAndSettle();

      expect(find.byType(HomeServersPanel), findsOneWidget);
    });

    testWidgets('renders InlineNotice for ROLLBACK_APPLIED & SUB_FETCH_FAIL, ReasonCard for Attention/Fault', (
      WidgetTester tester,
    ) async {
      const Size size = Size(420, 760);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      // 1. ROLLBACK_APPLIED -> InlineNotice (no ReasonCard)
      final SimEngineClient rollbackSim = SimEngineClient(
        scenario: SimScenario.rollbackApplying,
      );
      addTearDown(rollbackSim.dispose);

      await tester.pumpWidget(
        _buildHomeHarness(
          sim: rollbackSim,
          reasonsRepo: reasonsRepo,
          viewportSize: size,
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
      await tester.pumpAndSettle();
      expect(find.text('VPN включён'), findsOneWidget);

      // Changing mode triggers SetSettings -> Applying -> Rollback -> Verifying -> ConnectedVerified with ROLLBACK_APPLIED
      await tester.tap(find.text('Zapret'));
      await tester.pumpAndSettle();

      expect(find.byType(InlineNotice), findsOneWidget);
      expect(find.byType(ReasonCard), findsNothing);
      expect(find.text('Вернул прошлую настройку'), findsOneWidget);

      // Dismiss InlineNotice
      await tester.tap(find.byTooltip('Скрыть уведомление'));
      await tester.pumpAndSettle();
      expect(find.byType(InlineNotice), findsNothing);

      // 2. SUB_FETCH_FAIL -> InlineNotice (no ReasonCard)
      final ProviderContainer c = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );
      c.read(connectionProvider.notifier).applySnapshot(
            pb.GetSnapshotResponse(
              currentSeq: Int64(99),
              status: pb.EngineStatus(
                state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
                reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
              ),
            ),
          );
      await tester.pumpAndSettle();
      expect(find.byType(InlineNotice), findsOneWidget);
      expect(find.byType(ReasonCard), findsNothing);
      expect(find.text('Не удалось обновить подписку'), findsOneWidget);

      // 3. HWID_LIMIT Attention -> ReasonCard with device details
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pump();

      final SimEngineClient hwidSim = SimEngineClient(
        scenario: SimScenario.hwidLimit,
      );
      addTearDown(hwidSim.dispose);

      String? openedUrl;
      await tester.pumpWidget(
        _buildHomeHarness(
          sim: hwidSim,
          reasonsRepo: reasonsRepo,
          viewportSize: size,
          onOpenUrl: (String u) => openedUrl = u,
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
      await tester.pumpAndSettle();

      expect(find.byType(ReasonCard), findsOneWidget);
      expect(find.text('Достигнут лимит устройств'), findsNWidgets(2));
      expect(find.text('WIN-9a8b****EF90'), findsOneWidget);
      await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
      await tester.pumpAndSettle();
      expect(openedUrl, 'https://panel.example.invalid/devices');
    });

    testWidgets('supports keyboard traversal, Escape disconnect, and idempotent refresh', (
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
        _buildHomeHarness(
          sim: sim,
          reasonsRepo: reasonsRepo,
          viewportSize: size,
        ),
      );
      await tester.pumpAndSettle();

      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(HomeScreen)),
      );

      // Idempotent repeat refreshSnapshot preserves servers and subscription
      await container.read(connectionProvider.notifier).refreshSnapshot();
      await container.read(connectionProvider.notifier).refreshSnapshot();
      expect(container.read(serversProvider).servers.length, 3);

      // Tab through focusable elements & connect
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();
      expect(FocusManager.instance.primaryFocus, isNotNull);

      await container.read(connectionProvider.notifier).connect();
      await tester.pumpAndSettle();
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      );

      // Escape triggers disconnect when active
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_IDLE,
      );
    });
  });
}
