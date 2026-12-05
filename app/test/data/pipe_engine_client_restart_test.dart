import 'dart:async';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/ipc_framing.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/win32_overlapped_pipe.dart';
import 'package:gungnir_vpn/data/engine_client/windows_service_restarter.dart';

class _InMemoryPipeTransport implements IpcPipeTransport {
  _InMemoryPipeTransport({this.onRequest});

  final StreamController<Uint8List> _incoming =
      StreamController<Uint8List>.broadcast();
  final FutureOr<void> Function(
    pb.EngineEnvelope envelope,
    _InMemoryPipeTransport transport,
  )? onRequest;

  bool _closed = false;

  @override
  Stream<Uint8List> get incomingFrames => _incoming.stream;

  @override
  bool get isClosed => _closed;

  void pushIncomingEnvelope(pb.EngineEnvelope envelope) {
    if (!_closed) {
      _incoming.add(Uint8List.fromList(envelope.writeToBuffer()));
    }
  }

  @override
  Future<void> sendFrame(Uint8List payload) async {
    if (_closed) {
      throw StateError('closed');
    }
    encodeIpcFrame(payload);
    final pb.EngineEnvelope env = pb.EngineEnvelope.fromBuffer(payload);
    if (onRequest != null) {
      await onRequest!(env, this);
    }
  }

  @override
  Future<void> close() async {
    _closed = true;
    if (!_incoming.isClosed) {
      await _incoming.close();
    }
  }
}

void _replyBasicHandshake(
  pb.EngineEnvelope env,
  _InMemoryPipeTransport t, {
  required int currentSeq,
  required pb.ConnectionState snapshotState,
}) {
  switch (env.request.whichMethod()) {
    case pb.EngineRequest_Method.hello:
      t.pushIncomingEnvelope(
        pb.EngineEnvelope(
          requestId: env.requestId,
          response: pb.EngineResponse(
            hello: pb.HelloResponse(protocolVersion: 1, compatible: true),
          ),
        ),
      );
      break;
    case pb.EngineRequest_Method.subscribeEvents:
      t.pushIncomingEnvelope(
        pb.EngineEnvelope(
          requestId: env.requestId,
          response: pb.EngineResponse(
            subscribeEvents: pb.SubscribeEventsResponse(
              currentSeq: Int64(currentSeq),
              snapshotRequired: false,
            ),
          ),
        ),
      );
      break;
    case pb.EngineRequest_Method.getSnapshot:
      t.pushIncomingEnvelope(
        pb.EngineEnvelope(
          requestId: env.requestId,
          response: pb.EngineResponse(
            getSnapshot: pb.GetSnapshotResponse(
              currentSeq: Int64(currentSeq),
              status: pb.EngineStatus(state: snapshotState),
            ),
          ),
        ),
      );
      break;
    default:
      break;
  }
}

void main() {
  group('PipeEngineClient.restartDaemon', () {
    test(
      'stops/starts service via restarter, retries pipe connect, and emits Hello + GetSnapshot',
      () async {
        int transportCalls = 0;
        int restarterCalls = 0;
        final List<pb.EngineRequest_Method> postRestartMethods =
            <pb.EngineRequest_Method>[];

        late _InMemoryPipeTransport t1;
        late _InMemoryPipeTransport t2;

        t1 = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) =>
              _replyBasicHandshake(
            env,
            t,
            currentSeq: 5,
            snapshotState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          ),
        );
        t2 = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
            postRestartMethods.add(env.request.whichMethod());
            _replyBasicHandshake(
              env,
              t,
              currentSeq: 1,
              snapshotState: pb.ConnectionState.CONNECTION_STATE_IDLE,
            );
          },
        );

        final PipeEngineClient client = PipeEngineClient(
          reconnectRetryDelay: const Duration(milliseconds: 5),
          reconnectMaxAttempts: 5,
          transportFactory: (String _) async {
            transportCalls++;
            if (transportCalls == 1) {
              return t1;
            }
            if (transportCalls == 2) {
              // Simulate pipe not yet bound right after SERVICE_RUNNING.
              throw StateError('pipe temporarily unavailable');
            }
            return t2;
          },
          serviceRestarter: () async {
            restarterCalls++;
          },
        );
        addTearDown(client.dispose);

        await client.connectPipe();
        expect(client.isConnected, isTrue);

        final List<pb.GetSnapshotResponse> resyncs =
            <pb.GetSnapshotResponse>[];
        final StreamSubscription<pb.GetSnapshotResponse> sub =
            client.resyncSnapshots.listen(resyncs.add);
        addTearDown(sub.cancel);

        // Concurrent calls should deduplicate into a single restart.
        await Future.wait(<Future<void>>[
          client.restartDaemon(),
          client.restartDaemon(),
        ]);
        await Future<void>.delayed(Duration.zero);

        expect(t1.isClosed, isTrue);
        expect(t2.isClosed, isFalse);
        expect(client.isConnected, isTrue);
        expect(restarterCalls, 1);
        expect(transportCalls, 3);
        expect(
          postRestartMethods,
          containsAllInOrder(<pb.EngineRequest_Method>[
            pb.EngineRequest_Method.hello,
            pb.EngineRequest_Method.subscribeEvents,
            pb.EngineRequest_Method.getSnapshot,
          ]),
        );
        expect(resyncs, hasLength(1));
        expect(
          resyncs.single.status.state,
          pb.ConnectionState.CONNECTION_STATE_IDLE,
        );
      },
    );

    test('propagates ServiceRestartException when service is not installed',
        () async {
      int transportCalls = 0;
      final PipeEngineClient client = PipeEngineClient(
        transportFactory: (String _) async {
          transportCalls++;
          return _InMemoryPipeTransport(
            onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) =>
                _replyBasicHandshake(
              env,
              t,
              currentSeq: 1,
              snapshotState: pb.ConnectionState.CONNECTION_STATE_IDLE,
            ),
          );
        },
        serviceRestarter: () async {
          throw const ServiceRestartException(
            kind: ServiceRestartFailureKind.notInstalled,
            message: 'Service not installed',
            win32ErrorCode: 1060,
          );
        },
      );
      addTearDown(client.dispose);

      await client.connectPipe();
      expect(transportCalls, 1);

      await expectLater(
        client.restartDaemon(),
        throwsA(
          isA<ServiceRestartException>().having(
            (ServiceRestartException e) => e.kind,
            'kind',
            ServiceRestartFailureKind.notInstalled,
          ),
        ),
      );
      expect(transportCalls, 1);
    });
  });

  group('SimEngineClient.restartDaemon', () {
    test('resets active connection to IDLE and emits resync snapshot',
        () async {
      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);

      await sim.connect(pb.ConnectRequest(entryId: 'srv-1'));
      final List<pb.GetSnapshotResponse> resyncs = <pb.GetSnapshotResponse>[];
      final StreamSubscription<pb.GetSnapshotResponse> sub =
          sim.resyncSnapshots.listen(resyncs.add);
      addTearDown(sub.cancel);

      await sim.restartDaemon();

      expect(sim.restartCount, 1);
      final pb.GetSnapshotResponse snap = await sim.getSnapshot();
      expect(
        snap.status.state,
        pb.ConnectionState.CONNECTION_STATE_IDLE,
      );
      expect(resyncs, hasLength(1));
      expect(
        resyncs.single.status.state,
        pb.ConnectionState.CONNECTION_STATE_IDLE,
      );
    });

    test('throws configured restartError', () async {
      final SimEngineClient sim = SimEngineClient()
        ..restartError = const ServiceRestartException(
          kind: ServiceRestartFailureKind.notInstalled,
          message: 'not installed',
        );
      addTearDown(sim.dispose);

      await expectLater(
        sim.restartDaemon(),
        throwsA(isA<ServiceRestartException>()),
      );
      expect(sim.restartCount, 1);
    });
  });
}
