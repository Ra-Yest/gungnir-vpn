import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

import '../../components/test_harness.dart';
import '../../helpers/watchdog_test_fixtures.dart';

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = loadWatchdogTestReasonsRepo();
  });

  group('HomeScreen Watchdog hot standby strip', () {
    final DateTime fixedNow = DateTime.utc(2026, 12, 16, 12, 0, 0);

    final List<({
      String name,
      pb.EngineStatus Function(DateTime now) buildStatus,
      String expectedText,
      List<String> forbiddenTexts,
    })> matrixCases = <({
      String name,
      pb.EngineStatus Function(DateTime now) buildStatus,
      String expectedText,
      List<String> forbiddenTexts,
    })>[
      (
        name: 'ready standby shows node tag',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: makeReadyWatchdog(standbyNode: 'proxy-de-2', now: now),
        ),
        expectedText: 'proxy-de-2',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'opaque hidden node tag stays masked and is never resolved to remarks',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: makeReadyWatchdog(
            currentNode: 'node:111111111111',
            standbyNode: 'node:a1b2c3d4e5f6',
            now: now,
          ),
        ),
        expectedText: 'Скрытый узел (node:a1b2c3d4e5f6)',
        forbiddenTexts: const <String>['FI Helsinki #2', 'NL Amsterdam #3'],
      ),
      (
        name: 'defensive redaction hides raw sensitive standby tag if unredacted',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: makeReadyWatchdog(
            standbyNode: 'vless://00000000-0000-4000-8000-000000000002@198.51.100.9:443',
            now: now,
          ),
        ),
        expectedText: 'Скрытый узел',
        forbiddenTexts: const <String>['vless://', '198.51.100.9'],
      ),
      (
        name: 'zapret mode shows zapret reason even if stale standby tag present',
        buildStatus: (DateTime now) => makeEngineStatus(
          mode: pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
          watchdog: makeReadyWatchdog(standbyNode: 'proxy-de-2', now: now),
        ),
        expectedText: 'Не используется в режиме Zapret',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'idle state prevents false readiness even with stale standby tag',
        buildStatus: (DateTime now) => makeEngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
          watchdog: makeReadyWatchdog(standbyNode: 'proxy-de-2', now: now),
        ),
        expectedText: 'Watchdog неактивен',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'active=false prevents false readiness even with standby tag',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: makeReadyWatchdog(standbyNode: 'proxy-de-2', now: now)
            ..active = false,
        ),
        expectedText: 'Watchdog неактивен',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'missing TTL prevents false readiness',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            currentNodeTag: 'proxy-de-1',
            standbyNodeTag: 'proxy-de-2',
          ),
        ),
        expectedText: 'Подготавливается',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'standby equal to current node prevents false readiness',
        buildStatus: (DateTime now) => makeEngineStatus(
          watchdog: makeReadyWatchdog(
            currentNode: 'proxy-de-2',
            standbyNode: 'proxy-de-2',
            now: now,
          ),
        ),
        expectedText: 'Подготавливается',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'reason NO_POOL',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL,
          ),
        ),
        expectedText: 'Нет пула серверов',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'reason UNSUPPORTED_STRATEGY',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY,
          ),
        ),
        expectedText: 'Стратегия не поддерживается',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'reason ROUTING_UNAVAILABLE',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE,
          ),
        ),
        expectedText: 'Маршрутизация недоступна',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'reason OVERRIDE_CLEARING',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING,
          ),
        ),
        expectedText: 'Сброс ручного выбора',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'reason QUARANTINED',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            quarantinedNodesCount: 2,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED,
          ),
        ),
        expectedText: 'Кандидаты в карантине',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'reason NO_ELIGIBLE_TARGET',
        buildStatus: (DateTime _) => makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET,
          ),
        ),
        expectedText: 'Нет подходящего узла',
        forbiddenTexts: const <String>[],
      ),
      (
        name: 'starting state keeps strip visible with inactive status',
        buildStatus: (DateTime _) => makeEngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_STARTING,
          watchdog: pb.WatchdogStatus(
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
          ),
        ),
        expectedText: 'Watchdog неактивен',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
      (
        name: 'fault state keeps strip visible with inactive status',
        buildStatus: (DateTime _) => makeEngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_FAULT,
          watchdog: pb.WatchdogStatus(
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
          ),
        ),
        expectedText: 'Watchdog неактивен',
        forbiddenTexts: const <String>['proxy-de-2'],
      ),
    ];

    for (final item in matrixCases) {
      testWidgets('matrix: ${item.name}', (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final pb.GetSnapshotResponse baseSnap = await client.getSnapshot();
        baseSnap.status = item.buildStatus(fixedNow);
        client.overrideSnapshot = baseSnap;

        await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fixedNow,
          child: const HomeScreen(),
        );

        final Finder strip = find.byKey(HomeScreen.watchdogStandbyKey);
        expect(strip, findsOneWidget);
        expect(
          find.descendant(of: strip, matching: find.text('Горячий резерв')),
          findsOneWidget,
        );
        expect(
          find.descendant(
            of: strip,
            matching: find.textContaining(item.expectedText),
          ),
          findsOneWidget,
        );
        for (final String forbidden in item.forbiddenTexts) {
          expect(
            find.descendant(
              of: strip,
              matching: find.textContaining(forbidden),
            ),
            findsNothing,
          );
        }
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets(
      'updates standby without FSM state change and expires by TTL without events',
      (WidgetTester tester) async {
        DateTime fakeNow = fixedNow;
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final pb.GetSnapshotResponse snap = await client.getSnapshot();
        snap.status = makeEngineStatus(
          watchdog: pb.WatchdogStatus(
            active: true,
            currentNodeTag: 'proxy-de-1',
            effectiveProfile:
                pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_NORMAL,
            thresholdsSource:
                pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
            standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY,
          ),
        );
        client.overrideSnapshot = snap;

        int diagnosticsOpens = 0;
        await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fakeNow,
          child: HomeScreen(onOpenDiagnostics: () => diagnosticsOpens++),
        );

        final Finder strip = find.byKey(HomeScreen.watchdogStandbyKey);
        expect(
          find.descendant(of: strip, matching: find.text('Подготавливается')),
          findsOneWidget,
        );

        // Non-FSM update: ConnectedVerified -> ConnectedVerified brings standby.
        client.emitStatusWithoutFsmChange(
          makeEngineStatus(
            watchdog: makeReadyWatchdog(
              standbyNode: 'proxy-de-3',
              now: fakeNow,
              ttlMs: 20000,
            ),
          ),
          seq: 11,
        );
        await tester.pumpAndSettle();
        expect(
          find.descendant(of: strip, matching: find.text('proxy-de-3')),
          findsOneWidget,
        );

        // Advance time beyond TTL with ZERO events -> expires automatically.
        fakeNow = fakeNow.add(const Duration(seconds: 21));
        await tester.pump(const Duration(seconds: 21));
        expect(
          find.descendant(of: strip, matching: find.text('Резерв устарел')),
          findsOneWidget,
        );
        expect(
          find.descendant(of: strip, matching: find.text('proxy-de-3')),
          findsNothing,
        );

        // Tapping the strip opens diagnostics.
        await tester.tap(strip);
        await tester.pumpAndSettle();
        expect(diagnosticsOpens, 1);
      },
    );

    testWidgets(
      'clears standby readiness on disconnect and on IPC pipe loss',
      (WidgetTester tester) async {
        DateTime fakeNow = fixedNow;
        final pb.GetSnapshotResponse initialSnap = pb.GetSnapshotResponse(
          currentSeq: Int64(1),
          subscription: pb.SubscriptionInfo(
            id: 'sub-1',
            title: 'Gungnir Primary',
          ),
          servers: <pb.ServerSummary>[
            pb.ServerSummary(
              entryId: 'entry-de-01',
              remarks: 'DE Frankfurt #1',
              countryCode: 'DE',
              serverClass: pb.ServerClass.SERVER_CLASS_POOL,
              nodeCount: 3,
            ),
          ],
          status: makeEngineStatus(
            watchdog: makeReadyWatchdog(standbyNode: 'proxy-de-2', now: fakeNow),
          ),
        );
        final FakeWatchdogPipeTransport transport =
            FakeWatchdogPipeTransport(initialSnap);
        final PipeEngineClient pipeClient = PipeEngineClient(
          transportFactory: (String _) async => transport,
        );
        await tester.runAsync(() => pipeClient.connectPipe());

        await pumpWatchdogTestHarness(
          tester,
          pipeClient: pipeClient,
          reasonsRepo: reasonsRepo,
          clock: () => fakeNow,
          child: const HomeScreen(),
        );

        final Finder strip = find.byKey(HomeScreen.watchdogStandbyKey);
        expect(
          find.descendant(of: strip, matching: find.text('proxy-de-2')),
          findsOneWidget,
        );

        // Drop pipe transport -> no false readiness.
        await tester.runAsync(transport.simulateDrop);
        await tester.pumpAndSettle();
        expect(
          find.descendant(
            of: strip,
            matching: find.text('Нет связи со службой'),
          ),
          findsOneWidget,
        );
        expect(
          find.descendant(of: strip, matching: find.text('proxy-de-2')),
          findsNothing,
        );

        // Also test normal disconnect on SimEngineClient.
        final WatchdogTestSimClient sim = WatchdogTestSimClient();
        await pumpWatchdogTestHarness(
          tester,
          simClient: sim,
          reasonsRepo: reasonsRepo,
          child: const HomeScreen(),
        );
        final ProviderContainer simContainer = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );
        await simContainer.read(connectionProvider.notifier).connect();
        await tester.pumpAndSettle();
        expect(find.text('proxy-de-2'), findsOneWidget);

        await simContainer.read(connectionProvider.notifier).disconnect();
        await tester.pumpAndSettle();
        expect(find.text('Watchdog неактивен'), findsOneWidget);
        expect(find.text('proxy-de-2'), findsNothing);
      },
    );

    final List<({
      String name,
      Size viewportSize,
      double textScale,
      bool expectServersPanel,
      bool requireAboveFold,
      String standbyNode,
    })> layoutCases = <({
      String name,
      Size viewportSize,
      double textScale,
      bool expectServersPanel,
      bool requireAboveFold,
      String standbyNode,
    })>[
      (
        name: 'narrow 420x760 window shows clickable strip below compact speed',
        viewportSize: const Size(420, 760),
        textScale: 1.0,
        expectServersPanel: false,
        requireAboveFold: true,
        standbyNode: 'proxy-de-2',
      ),
      (
        name: 'narrow 380x640 window with 1.3x text scale and very long node name has zero overflow',
        viewportSize: const Size(380, 640),
        textScale: 1.3,
        expectServersPanel: false,
        requireAboveFold: false,
        standbyNode: 'eu-central-frankfurt-super-long-standby-node-name-' * 3,
      ),
      (
        name: 'wide 1024x760 two-column window shows clickable strip without overlapping servers panel',
        viewportSize: const Size(1024, 760),
        textScale: 1.0,
        expectServersPanel: true,
        requireAboveFold: true,
        standbyNode: 'proxy-de-2',
      ),
      (
        name: 'wide 1280x800 two-column window with 1.3x text scale and long node name has zero overflow',
        viewportSize: const Size(1280, 800),
        textScale: 1.3,
        expectServersPanel: true,
        requireAboveFold: true,
        standbyNode: 'eu-central-frankfurt-super-long-standby-node-name-' * 3,
      ),
    ];

    for (final item in layoutCases) {
      testWidgets('layout: ${item.name}', (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final pb.GetSnapshotResponse snap = await client.getSnapshot();
        snap.status = makeEngineStatus(
          watchdog: makeReadyWatchdog(
            standbyNode: item.standbyNode,
            now: fixedNow,
          ),
        );
        client.overrideSnapshot = snap;

        int diagnosticsOpens = 0;
        await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fixedNow,
          viewportSize: item.viewportSize,
          textScale: item.textScale,
          child: HomeScreen(onOpenDiagnostics: () => diagnosticsOpens++),
        );

        final Finder strip = find.byKey(HomeScreen.watchdogStandbyKey);
        final Finder speed = find.byKey(HomeScreen.compactSpeedKey);
        expect(strip, findsOneWidget);
        expect(speed, findsOneWidget);
        expect(
          find.descendant(of: strip, matching: find.text('Горячий резерв')),
          findsOneWidget,
        );

        final Rect speedRect = tester.getRect(speed);
        final Rect stripRect = tester.getRect(strip);
        expect(stripRect.top, greaterThanOrEqualTo(speedRect.bottom));
        expect(
          stripRect.height,
          greaterThanOrEqualTo(AppTokens.minTouchTarget),
        );
        expect(stripRect.left, greaterThanOrEqualTo(0));
        expect(stripRect.right, lessThanOrEqualTo(item.viewportSize.width));
        if (item.requireAboveFold) {
          expect(stripRect.top, greaterThanOrEqualTo(0));
          expect(
            stripRect.bottom,
            lessThanOrEqualTo(item.viewportSize.height),
          );
        }

        if (item.expectServersPanel) {
          final Finder serversPanel = find.byKey(HomeScreen.serversPanelKey);
          expect(serversPanel, findsOneWidget);
          final Rect panelRect = tester.getRect(serversPanel);
          expect(stripRect.right, lessThanOrEqualTo(panelRect.left));
        } else {
          expect(find.byKey(HomeScreen.serversPanelKey), findsNothing);
        }

        await tester.ensureVisible(strip);
        await tester.pumpAndSettle();
        await tester.tap(strip);
        await tester.pumpAndSettle();
        expect(diagnosticsOpens, 1);
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets(
      'disconnect RPC ERROR_CODE_UNAVAILABLE flips Watchdog strip to IPC lost',
      (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          child: const HomeScreen(),
        );
        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );
        await container.read(connectionProvider.notifier).connect();
        await tester.pumpAndSettle();
        expect(find.text('proxy-de-2'), findsOneWidget);

        client.nextDisconnectError = const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'pipe disconnected',
          requestId: 'req-wd-disc',
        );
        await expectLater(
          container.read(connectionProvider.notifier).disconnect(),
          throwsA(isA<EngineRpcException>()),
        );
        await tester.pumpAndSettle();

        expect(find.text('Нет связи со службой'), findsOneWidget);
        expect(find.text('proxy-de-2'), findsNothing);
      },
    );
  });

  group('HomeScreen old daemon compatibility (no EngineStatus.watchdog)', () {
    final List<({
      String name,
      SimScenario scenario,
      bool connectFirst,
      bool switchToZapret,
      bool dropPipe,
      bool wideWindow,
      bool expectsReasonCard,
    })> oldDaemonCases = <({
      String name,
      SimScenario scenario,
      bool connectFirst,
      bool switchToZapret,
      bool dropPipe,
      bool wideWindow,
      bool expectsReasonCard,
    })>[
      (
        name: 'idle hides Watchdog strip and spacer',
        scenario: SimScenario.happyPath,
        connectFirst: false,
        switchToZapret: false,
        dropPipe: false,
        wideWindow: false,
        expectsReasonCard: false,
      ),
      (
        name: 'connected verified hides Watchdog strip and spacer',
        scenario: SimScenario.happyPath,
        connectFirst: true,
        switchToZapret: false,
        dropPipe: false,
        wideWindow: false,
        expectsReasonCard: false,
      ),
      (
        name: 'wide connected verified hides Watchdog strip and spacer',
        scenario: SimScenario.happyPath,
        connectFirst: true,
        switchToZapret: false,
        dropPipe: false,
        wideWindow: true,
        expectsReasonCard: false,
      ),
      (
        name: 'zapret mode hides Watchdog strip and spacer',
        scenario: SimScenario.happyPath,
        connectFirst: false,
        switchToZapret: true,
        dropPipe: false,
        wideWindow: false,
        expectsReasonCard: false,
      ),
      (
        name: 'fault state hides Watchdog strip and spacer',
        scenario: SimScenario.coreCrash,
        connectFirst: true,
        switchToZapret: false,
        dropPipe: false,
        wideWindow: false,
        expectsReasonCard: true,
      ),
      (
        name: 'IPC pipe loss after old daemon snapshot keeps Home strip hidden',
        scenario: SimScenario.happyPath,
        connectFirst: false,
        switchToZapret: false,
        dropPipe: true,
        wideWindow: false,
        expectsReasonCard: false,
      ),
    ];

    for (final item in oldDaemonCases) {
      testWidgets('old daemon: ${item.name}', (WidgetTester tester) async {
        final Size viewportSize =
            item.wideWindow ? const Size(1024, 760) : const Size(420, 760);

        if (item.dropPipe) {
          final pb.GetSnapshotResponse snap = pb.GetSnapshotResponse(
            currentSeq: Int64(1),
            subscription: pb.SubscriptionInfo(
              id: 'sub-1',
              title: 'Gungnir Primary',
            ),
            servers: <pb.ServerSummary>[
              pb.ServerSummary(
                entryId: 'entry-de-01',
                remarks: 'DE Frankfurt #1',
                countryCode: 'DE',
                serverClass: pb.ServerClass.SERVER_CLASS_POOL,
                nodeCount: 3,
              ),
            ],
            status: makeEngineStatus(),
          );
          final FakeWatchdogPipeTransport transport =
              FakeWatchdogPipeTransport(snap);
          final PipeEngineClient pipeClient = PipeEngineClient(
            transportFactory: (String _) async => transport,
          );
          await tester.runAsync(() => pipeClient.connectPipe());
          await pumpWatchdogTestHarness(
            tester,
            pipeClient: pipeClient,
            reasonsRepo: reasonsRepo,
            viewportSize: viewportSize,
            child: const HomeScreen(),
          );
          await tester.runAsync(transport.simulateDrop);
          await tester.pumpAndSettle();
        } else {
          final LegacyDaemonSimClient client = LegacyDaemonSimClient(
            scenario: item.scenario,
          );
          final ProviderContainer container = await pumpWatchdogTestHarness(
            tester,
            simClient: client,
            reasonsRepo: reasonsRepo,
            viewportSize: viewportSize,
            child: const HomeScreen(),
          );
          if (item.connectFirst) {
            await container.read(connectionProvider.notifier).connect();
            await tester.pumpAndSettle();
          }
          if (item.switchToZapret) {
            await container
                .read(connectionProvider.notifier)
                .setMode(pb.ConnectionMode.CONNECTION_MODE_ZAPRET);
            await tester.pumpAndSettle();
          }
        }

        expect(find.byKey(HomeScreen.watchdogStandbyKey), findsNothing);
        expect(find.text('Горячий резерв'), findsNothing);
        expect(find.text('Нет данных от службы'), findsNothing);
        expect(find.text('proxy-de-2'), findsNothing);

        final Finder speedFinder = find.byKey(HomeScreen.compactSpeedKey);
        expect(speedFinder, findsOneWidget);
        final double speedBottom = tester.getBottomLeft(speedFinder).dy;
        if (item.expectsReasonCard) {
          final Finder reasonFinder = find.byType(ReasonCard);
          expect(reasonFinder, findsOneWidget);
          expect(
            tester.getTopLeft(reasonFinder).dy - speedBottom,
            AppTokens.space16,
          );
        } else {
          final Finder tilesFinder = find.byType(SpeedTilePair);
          expect(tilesFinder, findsOneWidget);
          expect(
            tester.getTopLeft(tilesFinder).dy - speedBottom,
            AppTokens.space24,
          );
        }
        expect(tester.takeException(), isNull);
      });
    }
  });
}
