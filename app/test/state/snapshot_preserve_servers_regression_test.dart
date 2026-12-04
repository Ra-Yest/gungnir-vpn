import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';

void main() {
  group('ConnectionNotifier.refreshSnapshot partial flags regression', () {
    test(
      'includeServers: false and includeTimeline: false do not wipe loaded servers or timeline',
      () async {
        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        await sim.addSubscription(
          pb.AddSubscriptionRequest(
            url: 'https://panel.example.invalid/sub/valid-token-1234',
          ),
        );

        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(sim),
          ],
        );
        addTearDown(container.dispose);

        await container.read(connectionProvider.notifier).refreshSnapshot();
        await container.read(timelineProvider.notifier).load();

        final int initialServers = container.read(serversProvider).servers.length;
        expect(initialServers, greaterThan(0));
        expect(container.read(subscriptionProvider).hasActiveSubscription, isTrue);

        // Mirrors RulesScreen._initialLoad and SettingsScreen._initialLoad.
        await container.read(connectionProvider.notifier).refreshSnapshot(
              includeServers: false,
              includeTimeline: false,
            );

        expect(
          container.read(serversProvider).servers.length,
          equals(initialServers),
        );
        expect(container.read(subscriptionProvider).hasActiveSubscription, isTrue);
      },
    );
  });
}
