import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';

class _ZapretStateSyncSimClient extends SimEngineClient {
  _ZapretStateSyncSimClient() {
    _status = pb.ZapretStatus(
      installed: true,
      version: '2.0.0',
      running: false,
      activeStrategyId: 'general-alt',
    );
  }

  late pb.ZapretStatus _status;
  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  pb.ZapretStatus get mutableStatus => _status;

  void emitStateChanged(pb.ConnectionState state) {
    _eventsController.add(
      pb.EngineEvent(
        stateChanged: pb.StateChangedEvent(currentState: state),
      ),
    );
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    return pb.GetZapretStatusResponse(status: _status.deepCopy());
  }

  @override
  Future<void> dispose() async {
    await _eventsController.close();
    await super.dispose();
  }
}

void main() {
  test(
    'ZapretNotifier refreshes status.running when EngineEvent.stateChanged arrives',
    () async {
      final _ZapretStateSyncSimClient client = _ZapretStateSyncSimClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(client),
        ],
      );
      addTearDown(() async {
        container.dispose();
        await client.dispose();
      });

      final ZapretNotifier notifier = container.read(zapretProvider.notifier);
      await notifier.load();
      expect(container.read(zapretProvider).status.running, isFalse);

      client.mutableStatus.running = true;
      client.emitStateChanged(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(container.read(zapretProvider).status.running, isTrue);

      client.mutableStatus.running = false;
      client.emitStateChanged(pb.ConnectionState.CONNECTION_STATE_IDLE);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(container.read(zapretProvider).status.running, isFalse);
    },
  );
}
