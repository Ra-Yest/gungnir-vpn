import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';

class _ConfigurableSubscriptionClient extends SimEngineClient {
  pb.ReasonCode nextRefreshReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  List<pb.ServerSummary>? nextRefreshServers;
  pb.ReasonCode nextAddReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  List<pb.ServerSummary>? nextAddServers;

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    if (nextRefreshServers != null) {
      return pb.RefreshSubscriptionResponse(
        subscription: (await getSnapshot()).subscription,
        servers: nextRefreshServers!,
        reasonCode: nextRefreshReason,
      );
    }
    return super.refreshSubscription(request);
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    if (nextAddServers != null) {
      return pb.AddSubscriptionResponse(
        subscription: (await getSnapshot()).subscription,
        servers: nextAddServers!,
        reasonCode: nextAddReason,
      );
    }
    return super.addSubscription(request);
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('SubscriptionNotifier T-16 server preservation', () {
    test(
      'refresh preserves existing serversProvider list when resp.servers is empty and reason != UNSPECIFIED',
      () async {
        final _ConfigurableSubscriptionClient client =
            _ConfigurableSubscriptionClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(container.dispose);
        addTearDown(client.dispose);

        await container.read(connectionProvider.notifier).refreshSnapshot();
        final int initialCount = container.read(serversProvider).servers.length;
        expect(initialCount, greaterThan(0));

        for (final pb.ReasonCode reason in <pb.ReasonCode>[
          pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
          pb.ReasonCode.REASON_CODE_HWID_LIMIT,
          pb.ReasonCode.REASON_CODE_SUB_STUB,
        ]) {
          client
            ..nextRefreshReason = reason
            ..nextRefreshServers = const <pb.ServerSummary>[];

          await container.read(subscriptionProvider.notifier).refresh(force: true);
          expect(
            container.read(serversProvider).servers.length,
            initialCount,
            reason: 'Expected servers preserved on refresh with $reason',
          );
          expect(
            container.read(subscriptionProvider).lastReasonCode,
            reason,
          );
        }

        // Updating the same existing subscription via addSubscription with empty servers and HWID_LIMIT also preserves servers.
        client
          ..nextAddReason = pb.ReasonCode.REASON_CODE_HWID_LIMIT
          ..nextAddServers = const <pb.ServerSummary>[];
        await container
            .read(subscriptionProvider.notifier)
            .addSubscription('https://panel.example.invalid/sub');
        expect(container.read(serversProvider).servers.length, initialCount);

        // When a subsequent refresh succeeds with UNSPECIFIED and non-empty servers, serversProvider updates.
        final pb.ServerSummary updatedServer = pb.ServerSummary(
          entryId: 'entry-new-01',
          subscriptionId: 'sub-primary',
          remarks: 'Updated Node',
          countryCode: 'CH',
          serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
          nodeCount: 1,
        );
        client
          ..nextRefreshReason = pb.ReasonCode.REASON_CODE_UNSPECIFIED
          ..nextRefreshServers = <pb.ServerSummary>[updatedServer];
        await container.read(subscriptionProvider.notifier).refresh(force: true);

        expect(container.read(serversProvider).servers.length, 1);
        expect(
          container.read(serversProvider).servers.first.entryId,
          'entry-new-01',
        );
      },
    );
  });
}
