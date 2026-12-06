import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/state/providers.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _SpeedEventEngineClient extends SimEngineClient {
  _SpeedEventEngineClient() : super(scenario: SimScenario.happyPath) {
    _superSub = super.events.listen(_controller.add);
  }

  final StreamController<pb.EngineEvent> _controller =
      StreamController<pb.EngineEvent>.broadcast();
  late final StreamSubscription<pb.EngineEvent> _superSub;

  @override
  Stream<pb.EngineEvent> get events => _controller.stream;

  void emitEvent(pb.EngineEvent event) {
    _controller.add(event);
  }

  @override
  Future<void> dispose() async {
    await _superSub.cancel();
    await _controller.close();
    await super.dispose();
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late ReasonsRepository reasonsRepo;

  setUpAll(() {
    final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
    reasonsRepo = ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
  });

  group('SpeedRingBuffer & SpeedHistory unit tests', () {
    test('retains at most 60 samples and evicts oldest on overflow', () {
      SpeedRingBuffer buffer = SpeedRingBuffer.empty();
      expect(buffer.capacity, 60);
      expect(buffer.isEmpty, isTrue);
      expect(buffer.latest, 0);
      expect(buffer.maxSample, 0);

      for (int i = 1; i <= 75; i++) {
        buffer = buffer.push(i * 1000);
      }

      expect(buffer.length, 60);
      expect(buffer.samples.first, 16000);
      expect(buffer.samples.last, 75000);
      expect(buffer.latest, 75000);
      expect(buffer.maxSample, 75000);
    });

    test('clamps negative values to zero and resets on clear()', () {
      SpeedRingBuffer buffer = SpeedRingBuffer.fromSamples(
        <int>[-500, 1024, 4096],
        capacity: 3,
      );
      expect(buffer.samples, <int>[0, 1024, 4096]);

      buffer = buffer.push(-10);
      expect(buffer.samples, <int>[1024, 4096, 0]);

      final SpeedRingBuffer cleared = buffer.clear();
      expect(cleared.isEmpty, isTrue);
      expect(cleared.capacity, 3);
      expect(cleared.samples, isEmpty);
    });

    test('SpeedHistory records VPN (down + up) and Direct (down) separately', () {
      SpeedHistory history = SpeedHistory.empty;
      history = history.recordEvent(
        pb.SpeedEvent(
          vpnDownBps: Int64(1000),
          vpnUpBps: Int64(250),
          directDownBps: Int64(400),
          directUpBps: Int64(100),
        ),
      );
      history = history.recordEvent(
        pb.SpeedEvent(
          vpnDownBps: Int64(2000),
          vpnUpBps: Int64(500),
          directDownBps: Int64(900),
          directUpBps: Int64(300),
        ),
      );

      expect(history.vpnSamples, <int>[1250, 2500]);
      expect(history.directSamples, <int>[400, 900]);
      expect(history.cleared().isEmpty, isTrue);
    });
  });

  group('ConnectionNotifier speedHistoryProvider lifecycle', () {
    ProviderContainer createContainer(_SpeedEventEngineClient client) {
      return ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(client),
          reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
          reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
        ],
      );
    }

    test('buffers last 60 SpeedEvents and clears on Idle / Stopping / Offline',
        () async {
      final _SpeedEventEngineClient client = _SpeedEventEngineClient();
      final ProviderContainer container = createContainer(client);
      addTearDown(() async {
        container.dispose();
        await client.dispose();
      });

      // Keep provider alive and move into ConnectedVerified.
      final ProviderSubscription<SpeedHistory> sub =
          container.listen(speedHistoryProvider, (_, __) {});
      addTearDown(sub.close);

      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(1),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          ),
        ),
      );

      for (int i = 1; i <= 65; i++) {
        client.emitEvent(
          pb.EngineEvent(
            seq: Int64(i + 1),
            speed: pb.SpeedEvent(
              vpnDownBps: Int64(i * 10000),
              vpnUpBps: Int64(i * 2000),
              directDownBps: Int64(i * 1000),
            ),
          ),
        );
      }
      await Future<void>.delayed(Duration.zero);

      final SpeedHistory history = container.read(speedHistoryProvider);
      expect(history.vpnSamples.length, 60);
      expect(history.directSamples.length, 60);
      // Oldest 5 samples (1..5) were evicted; sample 6 is first.
      expect(history.vpnSamples.first, 6 * 12000);
      expect(history.vpnSamples.last, 65 * 12000);
      expect(history.directSamples.first, 6000);
      expect(history.directSamples.last, 65000);

      // Active state changes (e.g. Degraded) preserve the rolling window.
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(70),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).vpnSamples.length, 60);

      // Transition to Stopping clears the buffer.
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(71),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_STOPPING,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).isEmpty, isTrue);
      expect(container.read(connectionProvider).speed.vpnDownBps, Int64.ZERO);

      // Accumulate again, then clear on Offline.
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(72),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          ),
        ),
      );
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(73),
          speed: pb.SpeedEvent(vpnDownBps: Int64(500000)),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).vpnSamples, <int>[500000]);

      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(74),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_OFFLINE,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).isEmpty, isTrue);

      // Accumulate again, then clear on Idle via StateChanged and applySnapshot.
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(75),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          ),
        ),
      );
      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(76),
          speed: pb.SpeedEvent(vpnDownBps: Int64(800000)),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).vpnSamples, <int>[800000]);

      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(77),
          stateChanged: pb.StateChangedEvent(
            currentState: pb.ConnectionState.CONNECTION_STATE_IDLE,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).isEmpty, isTrue);
    });

    test('applySnapshot preserves history when active and clears when Idle',
        () async {
      final _SpeedEventEngineClient client = _SpeedEventEngineClient();
      final ProviderContainer container = createContainer(client);
      addTearDown(() async {
        container.dispose();
        await client.dispose();
      });

      final ConnectionNotifier notifier =
          container.read(connectionProvider.notifier);

      client.emitEvent(
        pb.EngineEvent(
          seq: Int64(1),
          speed: pb.SpeedEvent(
            vpnDownBps: Int64(120000),
            directDownBps: Int64(30000),
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(speedHistoryProvider).vpnSamples, <int>[120000]);

      notifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(2),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          ),
        ),
      );
      expect(container.read(speedHistoryProvider).vpnSamples, <int>[120000]);

      notifier.applySnapshot(
        pb.GetSnapshotResponse(
          currentSeq: Int64(3),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_IDLE,
          ),
        ),
      );
      expect(container.read(speedHistoryProvider).isEmpty, isTrue);
    });
  });
}
