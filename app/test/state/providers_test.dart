import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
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
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState stBoundary = container.read(subscriptionProvider);
      expect(stBoundary.isExpired, expBoundary['is_expired']);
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
        ),
      );
      await container.read(connectionProvider.notifier).refreshSnapshot();
      final SubscriptionState stUnlim = container.read(subscriptionProvider);
      expect(stUnlim.isExpired, expUnlim['is_expired']);
      expect(stUnlim.isUnlimited, expUnlim['is_unlimited']);
      expect(stUnlim.usagePercent, expUnlim['usage_percent']);
      expect(
        isSubscriptionQuotaExceeded(stUnlim.subscription!),
        expUnlim['is_quota_exceeded'],
      );
      expect(stUnlim.showRenewButton, expUnlim['show_renew_button']);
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
}
