import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/check/check.dart';
import 'package:gungnir_vpn/ui/components/watchdog_widgets.dart';

import '../../components/test_harness.dart';
import '../../helpers/watchdog_test_fixtures.dart';

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = loadWatchdogTestReasonsRepo();
  });

  group('CheckScreen Watchdog telemetry card', () {
    final DateTime fixedNow = DateTime.utc(2026, 12, 16, 12, 0, 0);

    for (final mode in [
      pb.ConnectionMode.CONNECTION_MODE_VPN,
      pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
      pb.ConnectionMode.CONNECTION_MODE_HYBRID
    ]) {
      testWidgets('live watchdog surfaces: $mode', (tester) async {
        final vpn = mode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET;
        final zap = mode != pb.ConnectionMode.CONNECTION_MODE_VPN;
        var now = fixedNow;
        final container = await pumpWatchdogTestHarness(tester,
            simClient: WatchdogTestSimClient(),
            reasonsRepo: reasonsRepo,
            clock: () => now,
            viewportSize: const Size(380, 640),
            child: Scaffold(
                body: Builder(
                    builder: (context) => HomeWatchdogStrip(
                        onTap: () => showWatchdogDialog(context)))));
        await tester.tap(find.byType(HomeWatchdogStrip));
        await tester.pumpAndSettle();
        expect(find.byType(Dialog), findsOneWidget);
        final stamp = Int64(fixedNow.millisecondsSinceEpoch);
        Future<void> update(int seq) async {
          final wd = makeReadyWatchdog(now: fixedNow, standbyNode: 'vpn-$seq');
          wd.lastAutoSwitch = pb.WatchdogAutoSwitch(
            kind: pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
            fromEntryId: 'entry-de-frankfurt-01',
            toEntryId: 'entry-fi-helsinki-02',
            reasonCode: pb.ReasonCode.REASON_CODE_DEAD_PIPE,
          );
          if (seq > 20) {
            wd.zapret = pb.ZapretWatchdogStatus(
                active: true,
                activeStrategyId: 'active-$seq',
                lastHealthCheckUnixMs: seq == 22 ? stamp : null,
                reserves: [
                  pb.ZapretReserveStrategy(
                      strategyId: 'reserve-$seq',
                      verifiedAtUnixMs: stamp,
                      expiresAtUnixMs: stamp + 1000)
                ],
                quarantined: [
                  pb.ZapretQuarantinedStrategy(
                      strategyId: 'blocked',
                      untilUnixMs: stamp + 3000,
                      reason: 'timeout')
                ],
                history: [
                  pb.ZapretSwitchRecord(
                      timestampUnixMs: stamp, reason: 'reason' * 50)
                ]);
          }
          container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                  currentSeq: Int64(seq),
                  status: makeEngineStatus(mode: mode, watchdog: wd)));
          await tester.pump();
        }

        await update(20);
        expect(find.textContaining('Служба не передаёт'),
            zap ? findsOneWidget : findsNothing);
        await update(21);
        expect(find.textContaining('vpn-21'),
            vpn ? findsNWidgets(2) : findsNothing);
        expect(find.textContaining('reserve-21'),
            zap ? findsNWidgets(2) : findsNothing);
        expect(find.textContaining('Сбой проверки'), findsNothing);
        await update(22);
        expect(find.textContaining('reserve-21'), findsNothing);
        expect(find.text('active-22'), zap ? findsOneWidget : findsNothing);
        expect(find.textContaining('Сбой проверки'),
            zap ? findsWidgets : findsNothing);
        expect(find.textContaining('timeout'),
            zap ? findsOneWidget : findsNothing);
        expect(
            find.textContaining('reason'), zap ? findsOneWidget : findsNothing);
        for (final marker in [if (vpn) 'Сервер:', if (zap) 'reason']) {
          final paragraph = tester.renderObject<RenderParagraph>(
            find.descendant(
              of: find.byType(Dialog),
              matching: find.textContaining(marker),
            ),
          );
          final end = paragraph.text.toPlainText().length;
          final last = paragraph.getBoxesForSelection(
            TextSelection(baseOffset: end - 1, extentOffset: end),
          ).single;
          expect(last.top, greaterThan(0), reason: marker);
          expect(paragraph.didExceedMaxLines, isFalse, reason: marker);
        }
        now = now.add(const Duration(seconds: 2));
        await tester.pump(const Duration(seconds: 2));
        expect(find.text('reserve-22'), findsNothing);
        await tester.tap(find.text('Закрыть'));
        await tester.pumpAndSettle();
        expect(find.byType(Dialog), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets(
      'renders all Watchdog card fields including thresholds error, quarantine, staleness, and auto-switch',
      (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final ProviderContainer container = await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fixedNow,
          viewportSize: const Size(960, 1100),
          child: const CheckScreen(autoLoadOnInit: true),
        );

        final DateTime switchedAt =
            fixedNow.subtract(const Duration(seconds: 25));
        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: Int64(20),
                status: makeEngineStatus(
                  watchdog: makeReadyWatchdog(
                    currentNode: 'node:111111111111',
                    standbyNode: 'node:222222222222',
                    now: fixedNow,
                    ttlMs: 45000,
                    ageMs: 5000,
                    profile: pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO,
                    source: pb.WatchdogThresholdsSource
                        .WATCHDOG_THRESHOLDS_SOURCE_ERROR,
                    thresholdsError: 'invalid thresholds.json: bad stall_ms',
                    quarantinedCount: 2,
                    lastAutoSwitch: pb.WatchdogAutoSwitch(
                      switchedAtUnixMs:
                          Int64(switchedAt.millisecondsSinceEpoch),
                      kind: pb.WatchdogAutoSwitchKind
                          .WATCHDOG_AUTO_SWITCH_KIND_NODE,
                      fromNodeTag: 'node:333333333333',
                      toNodeTag: 'node:111111111111',
                      reasonCode: pb.ReasonCode.REASON_CODE_NODE_STALL_16KB,
                    ),
                  ),
                ),
              ),
            );
        await tester.pump();

        final Finder card = find.byKey(CheckScreen.watchdogCardKey);
        expect(card, findsOneWidget);

        for (final String expected in <String>[
          'Watchdog и горячий резерв',
          'Активность',
          'Активен',
          'Профиль',
          'Экономный',
          'Источник настроек',
          'Ошибка файла порогов',
          'Ошибка настроек',
          'invalid thresholds.json: bad stall_ms',
          'Текущий узел',
          'Скрытый узел (node:111111111111)',
          'Резерв',
          'Скрытый узел (node:222222222222)',
          'Давность',
          '5 с назад (TTL 45 с)',
          'Карантин',
          '2 узла',
          'Последнее автопереключение',
          'Узел: Скрытый узел (node:333333333333) → Скрытый узел (node:111111111111) (Провайдер обрывает соединение)',
        ]) {
          expect(
            find.descendant(
              of: card,
              matching: find.textContaining(expected),
            ),
            findsAtLeastNWidgets(1),
            reason: 'Expected "$expected" inside WatchdogStatusCard',
          );
        }

        // Hidden node tags must never be unmasked to server remarks.
        expect(
          find.descendant(
            of: card,
            matching: find.textContaining('DE Frankfurt #1'),
          ),
          findsNothing,
        );
      },
    );

    testWidgets(
      'staleness ticks and TTL expires automatically without incoming IPC events',
      (WidgetTester tester) async {
        DateTime fakeNow = fixedNow;
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final ProviderContainer container = await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fakeNow,
          viewportSize: const Size(960, 1100),
          child: const CheckScreen(autoLoadOnInit: true),
        );

        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: Int64(21),
                status: makeEngineStatus(
                  watchdog: makeReadyWatchdog(
                    currentNode: 'proxy-de-1',
                    standbyNode: 'proxy-de-2',
                    now: fakeNow,
                    ttlMs: 15000,
                    ageMs: 2000,
                  ),
                ),
              ),
            );
        await tester.pump();

        final Finder card = find.byKey(CheckScreen.watchdogCardKey);
        expect(
          find.descendant(
            of: card,
            matching: find.textContaining('2 с назад (TTL 15 с)'),
          ),
          findsOneWidget,
        );

        // Advance 5s without events -> staleness updates to 7s.
        fakeNow = fakeNow.add(const Duration(seconds: 5));
        await tester.pump(const Duration(seconds: 5));
        expect(
          find.descendant(
            of: card,
            matching: find.textContaining('7 с назад (TTL 15 с)'),
          ),
          findsOneWidget,
        );

        // Advance another 10s past TTL -> expires without events.
        fakeNow = fakeNow.add(const Duration(seconds: 10));
        await tester.pump(const Duration(seconds: 10));
        expect(
          find.descendant(of: card, matching: find.text('Резерв устарел')),
          findsOneWidget,
        );
        expect(
          find.descendant(
            of: card,
            matching: find.textContaining('17 с назад (истёк TTL)'),
          ),
          findsOneWidget,
        );
      },
    );

    final List<
        ({
          String name,
          bool dropPipe,
          bool useLegacySim,
          bool connectFirst,
          pb.GetSnapshotResponse Function(DateTime now) buildSnap,
          List<String> expectedTexts,
          List<String> forbiddenTexts,
        })> stateCases = <({
      String name,
      bool dropPipe,
      bool useLegacySim,
      bool connectFirst,
      pb.GetSnapshotResponse Function(DateTime now) buildSnap,
      List<String> expectedTexts,
      List<String> forbiddenTexts,
    })>[
      (
        name: 'ENTRY auto-switch resolves server remarks',
        dropPipe: false,
        useLegacySim: false,
        connectFirst: false,
        buildSnap: (DateTime now) => pb.GetSnapshotResponse(
              currentSeq: Int64(30),
              servers: <pb.ServerSummary>[
                pb.ServerSummary(
                    entryId: 'entry-de-01', remarks: 'DE Frankfurt #1'),
                pb.ServerSummary(
                    entryId: 'entry-fi-02', remarks: 'FI Helsinki #2'),
              ],
              status: makeEngineStatus(
                watchdog: makeReadyWatchdog(
                  now: now,
                  source: pb.WatchdogThresholdsSource
                      .WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE,
                  lastAutoSwitch: pb.WatchdogAutoSwitch(
                    kind: pb
                        .WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
                    fromEntryId: 'entry-de-01',
                    toEntryId: 'entry-fi-02',
                    reasonCode: pb.ReasonCode.REASON_CODE_DEAD_PIPE,
                  ),
                ),
              ),
            ),
        expectedTexts: <String>[
          'Файл thresholds.json',
          'Сервер: DE Frankfurt #1 → FI Helsinki #2 (Данные не идут)',
        ],
        forbiddenTexts: <String>['REASON_CODE_DEAD_PIPE'],
      ),
      (
        name: 'ENTRY auto-switch redacts UUID in server remarks',
        dropPipe: false,
        useLegacySim: false,
        connectFirst: false,
        buildSnap: (DateTime now) => pb.GetSnapshotResponse(
              currentSeq: Int64(34),
              servers: <pb.ServerSummary>[
                pb.ServerSummary(
                  entryId: 'entry-de-01',
                  remarks: '🇩🇪 11111111-2222-4333-8444-555555555555',
                ),
                pb.ServerSummary(
                  entryId: 'entry-fi-02',
                  remarks: 'FI Helsinki #2',
                ),
              ],
              status: makeEngineStatus(
                watchdog: makeReadyWatchdog(
                  now: now,
                  lastAutoSwitch: pb.WatchdogAutoSwitch(
                    kind: pb
                        .WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
                    fromEntryId: 'entry-de-01',
                    toEntryId: 'entry-fi-02',
                    reasonCode: pb.ReasonCode.REASON_CODE_DEAD_PIPE,
                  ),
                ),
              ),
            ),
        expectedTexts: <String>[
          'Сервер: entry-de-01 → FI Helsinki #2 (Данные не идут)',
        ],
        forbiddenTexts: <String>['11111111-2222-4333-8444-555555555555'],
      ),
      (
        name:
            'old daemon without EngineStatus.watchdog shows hint without false activity',
        dropPipe: false,
        useLegacySim: false,
        connectFirst: false,
        buildSnap: (DateTime _) => pb.GetSnapshotResponse(
              currentSeq: Int64(31),
              status: makeEngineStatus(),
            ),
        expectedTexts: <String>[
          'Нет данных от службы',
          'Служба не передаёт телеметрию Watchdog',
        ],
        forbiddenTexts: <String>['Активен'],
      ),
      (
        name:
            'old daemon via LegacyDaemonSimClient in idle explains missing Watchdog telemetry',
        dropPipe: false,
        useLegacySim: true,
        connectFirst: false,
        buildSnap: (DateTime _) => pb.GetSnapshotResponse(),
        expectedTexts: <String>[
          'Нет данных от службы',
          'Служба не передаёт телеметрию Watchdog',
        ],
        forbiddenTexts: <String>['Активен'],
      ),
      (
        name:
            'old daemon via LegacyDaemonSimClient when connected explains missing Watchdog telemetry',
        dropPipe: false,
        useLegacySim: true,
        connectFirst: true,
        buildSnap: (DateTime _) => pb.GetSnapshotResponse(),
        expectedTexts: <String>[
          'Нет данных от службы',
          'Служба не передаёт телеметрию Watchdog',
        ],
        forbiddenTexts: <String>['Активен'],
      ),
      (
        name: 'disconnected IDLE state shows inactive and no auto-switch',
        dropPipe: false,
        useLegacySim: false,
        connectFirst: false,
        buildSnap: (DateTime _) => pb.GetSnapshotResponse(
              currentSeq: Int64(32),
              status: makeEngineStatus(
                state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                watchdog: pb.WatchdogStatus(
                  standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
                      .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
                ),
              ),
            ),
        expectedTexts: <String>[
          'Неактивен',
          'Watchdog неактивен',
          'Не было',
        ],
        forbiddenTexts: <String>['Активен'],
      ),
      (
        name: 'IPC pipe loss clears Watchdog readiness and activity',
        dropPipe: true,
        useLegacySim: false,
        connectFirst: false,
        buildSnap: (DateTime now) => pb.GetSnapshotResponse(
              currentSeq: Int64(33),
              status: makeEngineStatus(
                watchdog: makeReadyWatchdog(
                  standbyNode: 'proxy-de-2',
                  now: now,
                ),
              ),
            ),
        expectedTexts: <String>['Нет связи со службой'],
        forbiddenTexts: <String>['Активен', 'proxy-de-2'],
      ),
    ];

    for (final item in stateCases) {
      testWidgets('card state: ${item.name}', (WidgetTester tester) async {
        final pb.GetSnapshotResponse snap = item.buildSnap(fixedNow);
        if (item.dropPipe) {
          final FakeWatchdogPipeTransport transport =
              FakeWatchdogPipeTransport(snap);
          final PipeEngineClient pipeClient = PipeEngineClient(
            transportFactory: (String _) async => transport,
          );
          await tester.runAsync(() => pipeClient.connectPipe());
          final ProviderContainer container = await pumpWatchdogTestHarness(
            tester,
            pipeClient: pipeClient,
            reasonsRepo: reasonsRepo,
            clock: () => fixedNow,
            viewportSize: const Size(960, 1100),
            child: const CheckScreen(autoLoadOnInit: true),
          );
          await tester.runAsync(
            () => container.read(connectionProvider.notifier).refreshSnapshot(),
          );
          await tester.pump();
          expect(find.text('proxy-de-2'), findsOneWidget);

          await tester.runAsync(transport.simulateDrop);
          await tester.pumpAndSettle();
        } else if (item.useLegacySim) {
          final LegacyDaemonSimClient client = LegacyDaemonSimClient();
          final ProviderContainer container = await pumpWatchdogTestHarness(
            tester,
            simClient: client,
            reasonsRepo: reasonsRepo,
            clock: () => fixedNow,
            viewportSize: const Size(960, 1100),
            child: const CheckScreen(autoLoadOnInit: true),
          );
          await tester.runAsync(
            () => container.read(connectionProvider.notifier).refreshSnapshot(),
          );
          if (item.connectFirst) {
            await tester.runAsync(
              () => container.read(connectionProvider.notifier).connect(),
            );
          }
          await tester.pumpAndSettle();
        } else {
          final WatchdogTestSimClient client = WatchdogTestSimClient();
          final ProviderContainer container = await pumpWatchdogTestHarness(
            tester,
            simClient: client,
            reasonsRepo: reasonsRepo,
            clock: () => fixedNow,
            viewportSize: const Size(960, 1100),
            child: const CheckScreen(autoLoadOnInit: true),
          );
          container.read(serversProvider.notifier).applySnapshot(snap);
          container.read(connectionProvider.notifier).applySnapshot(snap);
          await tester.pump();
        }

        final Finder card = find.byKey(CheckScreen.watchdogCardKey);
        expect(card, findsOneWidget);
        for (final String expected in item.expectedTexts) {
          expect(
            find.descendant(of: card, matching: find.textContaining(expected)),
            findsAtLeastNWidgets(1),
          );
        }
        for (final String forbidden in item.forbiddenTexts) {
          expect(
            find.descendant(of: card, matching: find.textContaining(forbidden)),
            findsNothing,
          );
        }
      });
    }

    testWidgets(
      'narrow 380x640 window with 1.3x text scale and long tags/errors has zero overflow',
      (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient();
        final ProviderContainer container = await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          clock: () => fixedNow,
          viewportSize: const Size(380, 640),
          textScale: 1.3,
          child: const CheckScreen(autoLoadOnInit: true),
        );

        final String longNode = 'extremely-long-node-tag-without-spaces-' * 3;
        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: Int64(40),
                status: makeEngineStatus(
                  watchdog: makeReadyWatchdog(
                    currentNode: longNode,
                    standbyNode: 'standby-$longNode',
                    now: fixedNow,
                    source: pb.WatchdogThresholdsSource
                        .WATCHDOG_THRESHOLDS_SOURCE_ERROR,
                    thresholdsError:
                        'thresholds.json parse failure: ${'long_field_name_' * 6}',
                  ),
                ),
              ),
            );
        await tester.pump();

        expect(find.byKey(CheckScreen.watchdogCardKey), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('CheckScreen Watchdog timeline localization', () {
    final List<
        ({
          String name,
          pb.TimelineEntry entry,
          List<pb.ServerSummary>? servers,
          String expectedTitle,
          String expectedSummary,
          String? expectedReasonLabel,
          List<String> forbiddenTexts,
        })> timelineCases = <({
      String name,
      pb.TimelineEntry entry,
      List<pb.ServerSummary>? servers,
      String expectedTitle,
      String expectedSummary,
      String? expectedReasonLabel,
      List<String> forbiddenTexts,
    })>[
      (
        name: 'standby ready with hidden node tag',
        entry: pb.TimelineEntry(
          id: Int64(101),
          timestampUnixMs: Int64(1795608000000),
          fromState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          summary: 'watchdog standby ready: node:a1b2c3d4e5f6',
        ),
        servers: null,
        expectedTitle: 'Watchdog: резерв готов',
        expectedSummary:
            'Подготовлен резервный узел: Скрытый узел (node:a1b2c3d4e5f6)',
        expectedReasonLabel: null,
        forbiddenTexts: const <String>[
          'watchdog standby ready',
          'DE Frankfurt #1'
        ],
      ),
      (
        name: 'standby changed with hidden node tags',
        entry: pb.TimelineEntry(
          id: Int64(102),
          timestampUnixMs: Int64(1795608001000),
          fromState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          summary:
              'watchdog standby changed: node:111111111111 -> node:222222222222',
        ),
        servers: null,
        expectedTitle: 'Watchdog: резерв обновлён',
        expectedSummary:
            'Резервный узел изменён: Скрытый узел (node:111111111111) → Скрытый узел (node:222222222222)',
        expectedReasonLabel: null,
        forbiddenTexts: const <String>['watchdog standby changed'],
      ),
      (
        name: 'standby lost with expired reason',
        entry: pb.TimelineEntry(
          id: Int64(103),
          timestampUnixMs: Int64(1795608002000),
          fromState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          summary: 'watchdog standby lost: node:111111111111 (expired)',
        ),
        servers: null,
        expectedTitle: 'Watchdog: резерв недоступен',
        expectedSummary:
            'Резервный узел снят: Скрытый узел (node:111111111111) (Резерв устарел)',
        expectedReasonLabel: null,
        forbiddenTexts: const <String>['(expired)', 'watchdog standby lost'],
      ),
      (
        name: 'auto-switched node with ReasonCode suffix',
        entry: pb.TimelineEntry(
          id: Int64(104),
          timestampUnixMs: Int64(1795608003000),
          fromState: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-08',
          summary:
              'watchdog auto-switched node: node:111111111111 -> node:222222222222 (REASON_CODE_NODE_STALL_16KB)',
        ),
        servers: null,
        expectedTitle: 'TR-08: VPN включён',
        expectedSummary:
            'Автопереключение узла: Скрытый узел (node:111111111111) → Скрытый узел (node:222222222222)',
        expectedReasonLabel: 'Провайдер обрывает соединение',
        forbiddenTexts: const <String>[
          'watchdog auto-switched node',
          'REASON_CODE_NODE_STALL_16KB',
        ],
      ),
      (
        name: 'auto-switched server resolves server remarks and reason',
        entry: pb.TimelineEntry(
          id: Int64(105),
          timestampUnixMs: Int64(1795608004000),
          fromState: pb.ConnectionState.CONNECTION_STATE_FAILOVER,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-10',
          summary:
              'watchdog auto-switched server: entry-de-01 -> entry-fi-02 (REASON_CODE_DEAD_PIPE)',
        ),
        servers: null,
        expectedTitle: 'TR-10: VPN включён',
        expectedSummary:
            'Автопереключение сервера: DE Frankfurt #1 → FI Helsinki #2',
        expectedReasonLabel: 'Данные не идут',
        forbiddenTexts: const <String>[
          'watchdog auto-switched server',
          'REASON_CODE_DEAD_PIPE',
        ],
      ),
      (
        name: 'auto-switched server redacts UUID in server remarks',
        entry: pb.TimelineEntry(
          id: Int64(107),
          timestampUnixMs: Int64(1795608004500),
          fromState: pb.ConnectionState.CONNECTION_STATE_FAILOVER,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-10',
          summary:
              'watchdog auto-switched server: entry-de-01 -> entry-fi-02 (REASON_CODE_DEAD_PIPE)',
        ),
        servers: <pb.ServerSummary>[
          pb.ServerSummary(
            entryId: 'entry-de-01',
            remarks: '🇩🇪 11111111-2222-4333-8444-555555555555',
          ),
          pb.ServerSummary(
            entryId: 'entry-fi-02',
            remarks: 'FI Helsinki #2',
          ),
        ],
        expectedTitle: 'TR-10: VPN включён',
        expectedSummary:
            'Автопереключение сервера: entry-de-01 → FI Helsinki #2',
        expectedReasonLabel: 'Данные не идут',
        forbiddenTexts: const <String>[
          '11111111-2222-4333-8444-555555555555',
          'REASON_CODE_DEAD_PIPE',
        ],
      ),
      (
        name: 'watchdog confirmed network down',
        entry: pb.TimelineEntry(
          id: Int64(106),
          timestampUnixMs: Int64(1795608005000),
          fromState: pb.ConnectionState.CONNECTION_STATE_OFFLINE,
          toState: pb.ConnectionState.CONNECTION_STATE_OFFLINE,
          summary: 'watchdog confirmed network down',
        ),
        servers: null,
        expectedTitle: 'Watchdog: потеря сети',
        expectedSummary: 'Watchdog подтвердил потерю сетевого подключения',
        expectedReasonLabel: null,
        forbiddenTexts: const <String>['watchdog confirmed network down'],
      ),
    ];

    for (final item in timelineCases) {
      testWidgets('timeline: ${item.name}', (WidgetTester tester) async {
        final WatchdogTestSimClient client = WatchdogTestSimClient(
          customTimeline: <pb.TimelineEntry>[item.entry],
        );
        final ProviderContainer container = await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          viewportSize: const Size(960, 1100),
          child: const CheckScreen(autoLoadOnInit: true),
        );
        final pb.GetSnapshotResponse snap = await client.getSnapshot();
        if (item.servers != null) {
          snap.servers
            ..clear()
            ..addAll(item.servers!);
        }
        container.read(serversProvider.notifier).applySnapshot(snap);

        await tester.tap(find.byKey(CheckScreen.timelineTabKey));
        await tester.pumpAndSettle();

        final Finder list = find.byKey(CheckScreen.timelineListKey);
        expect(list, findsOneWidget);
        expect(
          find.descendant(of: list, matching: find.text(item.expectedTitle)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: list, matching: find.text(item.expectedSummary)),
          findsOneWidget,
        );
        if (item.expectedReasonLabel != null) {
          expect(
            find.descendant(
              of: list,
              matching: find.text(item.expectedReasonLabel!),
            ),
            findsOneWidget,
          );
        }
        for (final String forbidden in item.forbiddenTexts) {
          expect(
            find.descendant(
              of: list,
              matching: find.textContaining(forbidden),
            ),
            findsNothing,
          );
        }
        expect(tester.takeException(), isNull);
      });
    }
  });

  group('CheckScreen masked log & copied summary redaction', () {
    const String uuidFrom = '11111111-2222-4333-8444-555555555555';
    const String uuidTo = '66666666-7777-4888-8999-000000000000';
    final List<
        ({
          String name,
          bool streamerMode,
          List<String> expectedContains,
          List<String> forbiddenContains,
        })> summaryCases = <({
      String name,
      bool streamerMode,
      List<String> expectedContains,
      List<String> forbiddenContains,
    })>[
      (
        name:
            'default mode omits raw remarks and UUID from log and copied summary',
        streamerMode: false,
        expectedContains: const <String>[
          'exit_ip=198.51.100.10',
          '[timeline#205] TR-10: Автопереключение сервера: entry-de-01 → entry-fi-02',
        ],
        forbiddenContains: const <String>[
          uuidFrom,
          uuidTo,
          'FI Helsinki Secret',
        ],
      ),
      (
        name:
            'streamer mode masks IP and omits raw remarks and UUID from log and copied summary',
        streamerMode: true,
        expectedContains: const <String>[
          'exit_ip=198.•••.•••.•••',
          '[timeline#205] TR-10: Автопереключение сервера: entry-de-01 → entry-fi-02',
        ],
        forbiddenContains: const <String>[
          '198.51.100.10',
          uuidFrom,
          uuidTo,
          'FI Helsinki Secret',
        ],
      ),
    ];

    for (final item in summaryCases) {
      testWidgets(item.name, (WidgetTester tester) async {
        String? copiedSummary;
        tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          SystemChannels.platform,
          (MethodCall call) async {
            if (call.method == 'Clipboard.setData') {
              copiedSummary =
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

        final pb.TimelineEntry autoSwitchEntry = pb.TimelineEntry(
          id: Int64(205),
          timestampUnixMs: Int64(1795608004000),
          fromState: pb.ConnectionState.CONNECTION_STATE_FAILOVER,
          toState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-10',
          summary:
              'watchdog auto-switched server: entry-de-01 -> entry-fi-02 (REASON_CODE_DEAD_PIPE)',
        );
        final WatchdogTestSimClient client = WatchdogTestSimClient(
          customTimeline: <pb.TimelineEntry>[autoSwitchEntry],
        );
        final ProviderContainer container = await pumpWatchdogTestHarness(
          tester,
          simClient: client,
          reasonsRepo: reasonsRepo,
          streamerMode: item.streamerMode,
          viewportSize: const Size(960, 1600),
          child: const CheckScreen(autoLoadOnInit: true),
        );

        final pb.GetSnapshotResponse snap = pb.GetSnapshotResponse(
          currentSeq: Int64(50),
          servers: <pb.ServerSummary>[
            pb.ServerSummary(
              entryId: 'entry-de-01',
              remarks: '🇩🇪 $uuidFrom',
            ),
            pb.ServerSummary(
              entryId: 'entry-fi-02',
              remarks: '🇫🇮 FI Helsinki Secret $uuidTo',
            ),
          ],
          status: makeEngineStatus(exitIp: '198.51.100.10'),
          recentTimeline: <pb.TimelineEntry>[autoSwitchEntry],
        );
        container.read(serversProvider.notifier).applySnapshot(snap);
        container.read(connectionProvider.notifier).applySnapshot(snap);
        container.read(timelineProvider.notifier).applySnapshot(snap);
        await tester.pumpAndSettle();

        final SelectableText logViewer = tester.widget<SelectableText>(
          find.byKey(CheckScreen.maskedLogViewerKey),
        );
        final String logText = logViewer.data ?? '';

        final Finder copyBtn = find.byKey(CheckScreen.copyLogViewerButtonKey);
        await tester.ensureVisible(copyBtn);
        await tester.tap(copyBtn);
        await tester.pumpAndSettle();

        expect(copiedSummary, isNotNull);
        expect(copiedSummary, logText);
        for (final String expected in item.expectedContains) {
          expect(logText, contains(expected));
          expect(copiedSummary, contains(expected));
        }
        for (final String forbidden in item.forbiddenContains) {
          expect(logText, isNot(contains(forbidden)));
          expect(copiedSummary, isNot(contains(forbidden)));
        }
      });
    }
  });
}
