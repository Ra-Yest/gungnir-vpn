import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/domain/reason_entry.dart';
import 'package:gungnir_vpn/domain/subscription_helpers.dart';
import 'package:gungnir_vpn/state/providers.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Riverpod state surface & C-SUB-EXPIRY-VAL', () {
    test('subscriptionProvider preserves <24h non-expired and total=0 unlimited per fixture',
        () async {
      final File fixtureFile = _resolveRepoFile(
        '.contracts/fixtures/sub_expiry_and_persistence.json',
      );
      final Map<String, dynamic> fixture =
          jsonDecode(fixtureFile.readAsStringSync()) as Map<String, dynamic>;
      final List<dynamic> cases =
          (fixture['expiry_value_contract'] as Map<String, dynamic>)['cases']
              as List<dynamic>;

      final SimEngineClient sim = SimEngineClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      // Case 1: <24h remaining despite skewed local device clock
      final Map<String, dynamic> sub24h = cases[0] as Map<String, dynamic>;
      final Map<String, dynamic> exp24h =
          sub24h['expected'] as Map<String, dynamic>;
      sim.setSubscriptionForTest(
        pb.SubscriptionInfo(
          id: 'sub-24h',
          title: 'Sub 24h',
          uploadBytes: Int64(1073741824),
          downloadBytes: Int64(4294967296),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1795647600),
          serverNowUnix: Int64(sub24h['server_now_unix'] as int),
          isExpired: true, // Even if upstream gave wrong flag, server timestamps win
          expireButtonLink: sub24h['sub_expire_button_link'] as String,
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState st24h = container.read(subscriptionProvider);
      expect(st24h.isExpired, exp24h['is_expired']);
      expect(
        st24h.subscription!.remainingSeconds.toInt(),
        exp24h['remaining_seconds'],
      );
      expect(st24h.subscription!.daysRemaining, exp24h['days_remaining']);
      expect(st24h.subscription!.hoursRemaining, exp24h['hours_remaining']);
      expect(st24h.isUnlimited, exp24h['is_unlimited']);
      expect(st24h.usagePercent, exp24h['usage_percent']);
      expect(st24h.showRenewButton, exp24h['show_renew_button']);

      // Case 2: exactly at expiry boundary
      final Map<String, dynamic> atBoundary = cases[1] as Map<String, dynamic>;
      final Map<String, dynamic> expBoundary =
          atBoundary['expected'] as Map<String, dynamic>;
      sim.setSubscriptionForTest(
        pb.SubscriptionInfo(
          id: 'sub-boundary',
          title: 'Sub Boundary',
          uploadBytes: Int64.ZERO,
          downloadBytes: Int64(1048576),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1795608000),
          serverNowUnix: Int64(atBoundary['server_now_unix'] as int),
          expireButtonLink: atBoundary['sub_expire_button_link'] as String,
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState stBoundary = container.read(subscriptionProvider);
      expect(stBoundary.isExpired, expBoundary['is_expired']);
      expect(
        stBoundary.subscription!.remainingSeconds.toInt(),
        expBoundary['remaining_seconds'],
      );
      expect(stBoundary.subscription!.daysRemaining, expBoundary['days_remaining']);
      expect(
        stBoundary.subscription!.hoursRemaining,
        expBoundary['hours_remaining'],
      );
      expect(stBoundary.showRenewButton, expBoundary['show_renew_button']);

      // Case 3: unlimited traffic total=0
      final Map<String, dynamic> unlim = cases[2] as Map<String, dynamic>;
      final Map<String, dynamic> expUnlim =
          unlim['expected'] as Map<String, dynamic>;
      sim.setSubscriptionForTest(
        pb.SubscriptionInfo(
          id: 'sub-unlim',
          title: 'Sub Unlimited',
          uploadBytes: Int64(5368709120),
          downloadBytes: Int64(21474836480),
          totalBytes: Int64.ZERO,
          expireUnix: Int64(1798200000),
          serverNowUnix: Int64(unlim['server_now_unix'] as int),
          isQuotaExceeded: true,
          expireButtonLink: unlim['sub_expire_button_link'] as String,
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState stUnlim = container.read(subscriptionProvider);
      expect(stUnlim.isExpired, expUnlim['is_expired']);
      expect(
        stUnlim.subscription!.daysRemaining,
        expUnlim['days_remaining'],
      );
      expect(stUnlim.isUnlimited, expUnlim['is_unlimited']);
      expect(stUnlim.usagePercent, expUnlim['usage_percent']);
      expect(
        isSubscriptionQuotaExceeded(stUnlim.subscription!),
        expUnlim['is_quota_exceeded'],
      );
      expect(stUnlim.showRenewButton, expUnlim['show_renew_button']);

      // Case 4: three days left + quota exceeded shows renew button
      final Map<String, dynamic> threeDays = cases[3] as Map<String, dynamic>;
      final Map<String, dynamic> expThreeDays =
          threeDays['expected'] as Map<String, dynamic>;
      sim.setSubscriptionForTest(
        pb.SubscriptionInfo(
          id: 'sub-three-days',
          title: 'Sub 3 Days',
          uploadBytes: Int64(100),
          downloadBytes: Int64(900),
          totalBytes: Int64(1000),
          expireUnix: Int64(1795867200),
          serverNowUnix: Int64(threeDays['server_now_unix'] as int),
          expireButtonLink: threeDays['sub_expire_button_link'] as String,
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState stThreeDays = container.read(subscriptionProvider);
      expect(stThreeDays.isExpired, expThreeDays['is_expired']);
      expect(
        stThreeDays.subscription!.daysRemaining,
        expThreeDays['days_remaining'],
      );
      expect(stThreeDays.isUnlimited, expThreeDays['is_unlimited']);
      expect(
        isSubscriptionQuotaExceeded(stThreeDays.subscription!),
        expThreeDays['is_quota_exceeded'],
      );
      expect(stThreeDays.usagePercent, expThreeDays['usage_percent']);
      expect(stThreeDays.showRenewButton, expThreeDays['show_renew_button']);
    });

    test('subscription helpers handle >=24h remainder hours, 3d window, serverNowUnix==0, and wire showRenewButton',
        () {
      const int serverNow = 1795608000;

      // 3d 5h remaining: daysRemaining == 3, hoursRemaining == 5, > 3d window so no renew CTA
      final pb.SubscriptionInfo threeDaysFiveHours = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-3d-5h',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          serverNowUnix: Int64(serverNow),
          expireUnix: Int64(serverNow + 3 * 86400 + 5 * 3600),
          expireButtonLink: 'https://panel.example.invalid/renew',
        ),
      );
      expect(threeDaysFiveHours.isExpired, isFalse);
      expect(threeDaysFiveHours.daysRemaining, 3);
      expect(threeDaysFiveHours.hoursRemaining, 5);
      expect(threeDaysFiveHours.showRenewButton, isFalse);
      expect(shouldShowSubscriptionRenew(threeDaysFiveHours), isFalse);

      // 3d 12h remaining: daysRemaining == 3, hoursRemaining == 12, remainingSeconds > 3 * 86400
      final pb.SubscriptionInfo threeDaysTwelveHours = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-3d-12h',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          serverNowUnix: Int64(serverNow),
          expireUnix: Int64(serverNow + 3 * 86400 + 12 * 3600),
          expireButtonLink: 'https://panel.example.invalid/renew',
        ),
      );
      expect(threeDaysTwelveHours.daysRemaining, 3);
      expect(threeDaysTwelveHours.hoursRemaining, 12);
      expect(threeDaysTwelveHours.showRenewButton, isFalse);

      // Exactly 3d 0h remaining with expireButtonLink -> showRenewButton == true
      final pb.SubscriptionInfo exactlyThreeDays = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-3d-0h',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          serverNowUnix: Int64(serverNow),
          expireUnix: Int64(serverNow + 3 * 86400),
          expireButtonLink: 'https://panel.example.invalid/renew',
        ),
      );
      expect(exactlyThreeDays.daysRemaining, 3);
      expect(exactlyThreeDays.hoursRemaining, 0);
      expect(exactlyThreeDays.showRenewButton, isTrue);

      // serverNowUnix == 0: do not invent daysRemaining/hoursRemaining or force showRenewButton
      final pb.SubscriptionInfo noServerClock = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-no-clock',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          expireUnix: Int64(serverNow + 86400),
          serverNowUnix: Int64.ZERO,
          daysRemaining: 9,
          hoursRemaining: 4,
          expireButtonLink: 'https://panel.example.invalid/renew',
        ),
      );
      expect(noServerClock.daysRemaining, 9);
      expect(noServerClock.hoursRemaining, 4);
      expect(noServerClock.showRenewButton, isFalse);

      // No expireButtonLink and no producer showRenewButton -> do not force renew even if expired
      final pb.SubscriptionInfo noRenewLink = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-no-link',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          serverNowUnix: Int64(serverNow),
          expireUnix: Int64(serverNow - 10),
        ),
      );
      expect(noRenewLink.isExpired, isTrue);
      expect(noRenewLink.showRenewButton, isFalse);

      // Producer wire flag showRenewButton == true is respected even without expireButtonLink
      final pb.SubscriptionInfo producerFlag = normalizeSubscriptionInfo(
        pb.SubscriptionInfo(
          id: 'sub-wire-flag',
          uploadBytes: Int64(100),
          downloadBytes: Int64(200),
          totalBytes: Int64(1000),
          serverNowUnix: Int64(serverNow),
          expireUnix: Int64(serverNow + 20 * 86400),
          showRenewButton: true,
        ),
      );
      expect(producerFlag.showRenewButton, isTrue);
      expect(shouldShowSubscriptionRenew(producerFlag), isTrue);
    });

    testWidgets(
      'Riverpod select isolation: SpeedEvent does not rebuild status.state selector',
      (WidgetTester tester) async {
        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
        );

        int statusBuilds = 0;
        int speedBuilds = 0;
        pb.ConnectionState? observedState;
        Int64? observedDownBps;

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
            ],
            child: MaterialApp(
              home: Scaffold(
                body: Column(
                  children: <Widget>[
                    Consumer(
                      builder: (
                        BuildContext context,
                        WidgetRef ref,
                        Widget? child,
                      ) {
                        statusBuilds++;
                        observedState = ref.watch(
                          connectionProvider.select(
                            (ConnectionViewState s) => s.status.state,
                          ),
                        );
                        return Text('state:${observedState!.name}');
                      },
                    ),
                    Consumer(
                      builder: (
                        BuildContext context,
                        WidgetRef ref,
                        Widget? child,
                      ) {
                        speedBuilds++;
                        observedDownBps = ref.watch(
                          connectionProvider.select(
                            (ConnectionViewState s) => s.speed.vpnDownBps,
                          ),
                        );
                        return Text('down:$observedDownBps');
                      },
                    ),
                  ],
                ),
              ),
            ),
          ),
        );

        expect(statusBuilds, 1);
        expect(speedBuilds, 1);

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(Scaffold)),
        );

        await container.read(connectionProvider.notifier).connect();
        await tester.pump(const Duration(milliseconds: 50));

        final int statusBuildsAfterConnect = statusBuilds;
        final int speedBuildsAfterConnect = speedBuilds;
        expect(
          observedState,
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        );
        expect(observedDownBps!.toInt(), 12500000);

        // Emit a speed-only update via SimEngineClient UserInfo/Speed simulation:
        // status.state does NOT change, only speed changes!
        container.read(connectionProvider.notifier).state =
            container.read(connectionProvider).copyWith(
                  speed: pb.SpeedEvent(vpnDownBps: Int64(99000000)),
                );
        await tester.pump();

        expect(statusBuilds, statusBuildsAfterConnect);
        expect(speedBuilds, speedBuildsAfterConnect + 1);
        expect(observedDownBps!.toInt(), 99000000);
      },
    );

    test('exposes full surface for servers, rules, zapret, diagnostics, timeline, streamerMode',
        () async {
      final SimEngineClient sim = SimEngineClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      // Idempotent refreshSnapshot
      await container.read(connectionProvider.notifier).refreshSnapshot();
      await container.read(connectionProvider.notifier).refreshSnapshot();
      expect(container.read(serversProvider).servers.length, 3);

      // Servers filter & favorite
      container.read(serversProvider.notifier).setFavoritesOnly(true);
      expect(container.read(serversProvider).filteredServers.length, 1);
      await container
          .read(serversProvider.notifier)
          .toggleFavorite('entry-fi-02', true);
      expect(container.read(serversProvider).filteredServers.length, 2);

      // Rules & TestRoute
      final pb.TestRouteResponse routeResp = await container
          .read(rulesProvider.notifier)
          .testRoute(pb.TestRouteRequest(domain: 'example.ru'));
      expect(routeResp.viaVpn, isFalse);
      expect(container.read(rulesProvider).lastRouteTest, routeResp);

      // Streamer mode synced with settingsProvider
      expect(container.read(streamerModeProvider), isFalse);
      await container.read(streamerModeProvider.notifier).toggle();
      expect(container.read(streamerModeProvider), isTrue);
      expect(container.read(settingsProvider).settings.streamerMode, isTrue);

      // Zapret full surface
      await container.read(zapretProvider.notifier).setConfig(
            strategyId: 'general_mgts',
            gameFilterMode:
                pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_FULL,
            ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_ALL,
          );
      expect(
        container.read(zapretProvider).status.activeStrategyId,
        'general_mgts',
      );
      await container
          .read(zapretProvider.notifier)
          .writeUserList(<String>['youtube.com']);
      expect(container.read(zapretProvider).userListLines, <String>['youtube.com']);
      final pb.ClearDiscordCacheResponse dc =
          await container.read(zapretProvider.notifier).clearDiscordCache();
      expect(dc.clearedBranches.length, 4);

      // Diagnostics 6 steps + negative resetNetwork
      await expectLater(
        container
            .read(diagnosticsProvider.notifier)
            .resetNetwork(confirmed: false),
        throwsA(isA<EngineRpcException>()),
      );
      await container.read(diagnosticsProvider.notifier).startDiagnostics();
      await Future<void>.delayed(const Duration(milliseconds: 30));
      expect(container.read(diagnosticsProvider).steps.length, 6);
      expect(container.read(diagnosticsProvider).isRunning, isFalse);

      // Timeline & EventGap resync
      await container.read(connectionProvider.notifier).connect();
      await Future<void>.delayed(const Duration(milliseconds: 30));
      expect(container.read(timelineProvider).entries, isNotEmpty);

      await sim.simulateEventGap(droppedCount: 5);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(
        container.read(connectionProvider).currentSeq.toInt(),
        greaterThanOrEqualTo(6),
      );
    });
  });

  group('C-REASONS-ART Riverpod catalog, reasonEntryProvider & ConnectionNotifier InlineNotice', () {
    test('reasonsCatalogProvider and reasonEntryProvider resolve all 18 codes and UNSPECIFIED fallback',
        () async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);

      final ReasonsRepository repo =
          await container.read(reasonsCatalogProvider.future);
      expect(repo.isLoaded, isTrue);
      expect(repo.hasAllCanonicalCodes, isTrue);
      expect(repo.entries.length, 18);

      final ReasonEntry unspecified = container.read(
        reasonEntryProvider(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
      );
      expect(unspecified.isFallback, isTrue);
      expect(unspecified.code, 'UNSPECIFIED');
      expect(unspecified.title, isNotEmpty);

      int canonicalCount = 0;
      for (final pb.ReasonCode code in pb.ReasonCode.values) {
        if (code == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
          continue;
        }
        canonicalCount++;
        final String key = reasonCodeToKey(code);
        expect(key, isNot('UNSPECIFIED'));
        expect(reasonKeyToCode(key), code);
        expect(reasonKeyToCode('REASON_CODE_$key'), code);

        final ReasonEntry entry = container.read(reasonEntryProvider(code));
        expect(entry.isFallback, isFalse);
        expect(entry.code, key);
        expect(entry.title, isNotEmpty);
        if (code == pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL ||
            code == pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED) {
          expect(entry.severity, ReasonSeverity.inlineNotice);
        } else {
          expect(entry.severity, ReasonSeverity.reasonCard);
        }
      }
      expect(canonicalCount, 18);
      expect(
        reasonKeyToCode('UNKNOWN_FUTURE_CODE'),
        pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      );
    });

    test('ConnectionNotifier.applySnapshot populates and clears inlineNoticeReason from ReasonsRepository severity',
        () async {
      final SimEngineClient sim = SimEngineClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      await container.read(reasonsCatalogProvider.future);
      final ConnectionNotifier notifier =
          container.read(connectionProvider.notifier);

      // Snapshot with InlineNotice reason populates inlineNoticeReason.
      notifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(10),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
          ),
        ),
      );
      expect(
        container.read(connectionProvider).inlineNoticeReason,
        pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );

      // Snapshot with cleared reason clears inlineNoticeReason.
      notifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(11),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
          ),
        ),
      );
      expect(container.read(connectionProvider).inlineNoticeReason, isNull);

      // Verify severity comes from ReasonsRepository metadata rather than a hardcoded pair.
      final ReasonsRepository customRepo = ReasonsRepository()
        ..loadFromJsonString(
          jsonEncode(<String, dynamic>{
            'schemaVersion': 1,
            'locale': 'ru',
            'reasons': <String, dynamic>{
              'NODE_TIMEOUT': <String, dynamic>{
                'code': 'NODE_TIMEOUT',
                'title': 'Custom inline timeout',
                'hint': 'Hint',
                'action': '',
                'severity': 'InlineNotice',
              },
              'SUB_FETCH_FAIL': <String, dynamic>{
                'code': 'SUB_FETCH_FAIL',
                'title': 'Custom card failure',
                'hint': 'Hint',
                'action': '',
                'severity': 'ReasonCard',
              },
            },
          }),
        );
      final ProviderContainer customContainer = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(SimEngineClient()),
          reasonsRepositoryProvider.overrideWithValue(customRepo),
        ],
      );
      addTearDown(customContainer.dispose);

      final ConnectionNotifier customNotifier =
          customContainer.read(connectionProvider.notifier);
      customNotifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(1),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
            reasonCode: pb.ReasonCode.REASON_CODE_NODE_TIMEOUT,
          ),
        ),
      );
      expect(
        customContainer.read(connectionProvider).inlineNoticeReason,
        pb.ReasonCode.REASON_CODE_NODE_TIMEOUT,
      );

      customNotifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(2),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
          ),
        ),
      );
      expect(
        customContainer.read(connectionProvider).inlineNoticeReason,
        isNull,
      );
    });
  });
}
