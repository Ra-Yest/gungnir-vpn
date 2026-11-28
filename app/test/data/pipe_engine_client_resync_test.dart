import 'dart:async';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/ipc_framing.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/win32_overlapped_pipe.dart';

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

void main() {
  group('C-IPC-WIRE PipeEngineClient resync & seq reset', () {
    test(
      'sets _hasSeenSeq when subscribeEvents returns currentSeq == 0 and resets _lastSeq on daemon restart',
      () async {
        int currentTransportIndex = 0;
        final List<Int64> observedLastSeenSeqs = <Int64>[];
        late _InMemoryPipeTransport t1;
        late _InMemoryPipeTransport t2;
        late _InMemoryPipeTransport t3;

        t1 = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
            switch (env.request.whichMethod()) {
              case pb.EngineRequest_Method.hello:
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      hello:
                          pb.HelloResponse(protocolVersion: 1, compatible: true),
                    ),
                  ),
                );
                break;
              case pb.EngineRequest_Method.subscribeEvents:
                observedLastSeenSeqs.add(env.request.subscribeEvents.lastSeenSeq);
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      subscribeEvents: pb.SubscribeEventsResponse(
                        currentSeq: Int64.ZERO,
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
                        currentSeq: Int64(2),
                        status: pb.EngineStatus(
                          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                        ),
                      ),
                    ),
                  ),
                );
                break;
              default:
                break;
            }
          },
        );

        t2 = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
            switch (env.request.whichMethod()) {
              case pb.EngineRequest_Method.hello:
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      hello:
                          pb.HelloResponse(protocolVersion: 1, compatible: true),
                    ),
                  ),
                );
                break;
              case pb.EngineRequest_Method.subscribeEvents:
                observedLastSeenSeqs.add(env.request.subscribeEvents.lastSeenSeq);
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      subscribeEvents: pb.SubscribeEventsResponse(
                        currentSeq: Int64.ZERO,
                        snapshotRequired: true,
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
                        currentSeq: Int64.ZERO,
                        status: pb.EngineStatus(
                          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                        ),
                      ),
                    ),
                  ),
                );
                break;
              default:
                break;
            }
          },
        );

        t3 = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
            switch (env.request.whichMethod()) {
              case pb.EngineRequest_Method.hello:
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      hello:
                          pb.HelloResponse(protocolVersion: 1, compatible: true),
                    ),
                  ),
                );
                break;
              case pb.EngineRequest_Method.subscribeEvents:
                observedLastSeenSeqs.add(env.request.subscribeEvents.lastSeenSeq);
                // Restarted daemon with lower curSeq (3 < 20) even if snapshotRequired=false
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      subscribeEvents: pb.SubscribeEventsResponse(
                        currentSeq: Int64(3),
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
                        currentSeq: Int64(6),
                        status: pb.EngineStatus(
                          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                        ),
                      ),
                    ),
                  ),
                );
                break;
              default:
                break;
            }
          },
        );

        final List<_InMemoryPipeTransport> transports =
            <_InMemoryPipeTransport>[t1, t2, t3];
        final PipeEngineClient client = PipeEngineClient(
          transportFactory: (_) async => transports[currentTransportIndex++],
        );
        addTearDown(client.dispose);

        // 1. Fresh daemon starting at currentSeq == 0.
        await client.connectPipe();
        expect(client.lastSeq, 0);
        expect(observedLastSeenSeqs, <Int64>[Int64.ZERO]);

        // Dropping seq=1 and delivering seq=2 must trigger seq-jump resync
        // because _hasSeenSeq was marked true even though currentSeq == 0.
        t1.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(2),
              speed: pb.SpeedEvent(vpnDownBps: Int64(100)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.gapResyncCount, 1);
        expect(client.lastSeq, 2);

        // Advance lastSeq to 25 before simulated daemon restart.
        t1.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(25),
              speed: pb.SpeedEvent(vpnDownBps: Int64(200)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.lastSeq, 25);
        expect(client.gapResyncCount, 2);

        // 2. Daemon restarts from seq=0 with snapshotRequired=true.
        await t1.close();
        await client.connectPipe();
        expect(observedLastSeenSeqs.last.toInt(), 25);
        expect(client.lastSeq, 0);
        expect(client.gapResyncCount, 3);

        // Subsequent seq jump 0 -> 2 on restarted daemon must trigger resync.
        t2.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(2),
              speed: pb.SpeedEvent(vpnDownBps: Int64(300)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.gapResyncCount, 4);

        // Advance to seq=20 on t2 (continuous seq 1..20 would stay at 20).
        t2.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(20),
              speed: pb.SpeedEvent(vpnDownBps: Int64(400)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.lastSeq, 20);
        final int resyncsBeforeT3 = client.gapResyncCount;

        // 3. Reconnect to restarted daemon with curSeq=3 < old _lastSeq=20.
        await t2.close();
        await client.connectPipe();
        expect(client.lastSeq, 3);

        // Contiguous seq=4 must NOT trigger a resync.
        t3.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(4),
              speed: pb.SpeedEvent(vpnDownBps: Int64(500)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.gapResyncCount, resyncsBeforeT3);
        expect(client.lastSeq, 4);

        // Seq jump 4 -> 6 MUST trigger resync (proving _lastSeq was reset to 3..4, not stuck at 20).
        t3.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(6),
              speed: pb.SpeedEvent(vpnDownBps: Int64(600)),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));
        expect(client.gapResyncCount, resyncsBeforeT3 + 1);
      },
    );

    test(
      'triggers follow-up GetSnapshot when a second EventGap or seq jump arrives while resync is in flight',
      () async {
        final List<Completer<pb.GetSnapshotResponse>> snapshotCompleters =
            <Completer<pb.GetSnapshotResponse>>[];
        final List<String> snapshotRequestIds = <String>[];

        late _InMemoryPipeTransport transport;
        transport = _InMemoryPipeTransport(
          onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
            switch (env.request.whichMethod()) {
              case pb.EngineRequest_Method.hello:
                t.pushIncomingEnvelope(
                  pb.EngineEnvelope(
                    requestId: env.requestId,
                    response: pb.EngineResponse(
                      hello:
                          pb.HelloResponse(protocolVersion: 1, compatible: true),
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
                        currentSeq: Int64(4),
                        snapshotRequired: false,
                      ),
                    ),
                  ),
                );
                break;
              case pb.EngineRequest_Method.getSnapshot:
                snapshotRequestIds.add(env.requestId);
                final Completer<pb.GetSnapshotResponse> c =
                    Completer<pb.GetSnapshotResponse>();
                snapshotCompleters.add(c);
                unawaited(
                  c.future.then((pb.GetSnapshotResponse snap) {
                    t.pushIncomingEnvelope(
                      pb.EngineEnvelope(
                        requestId: env.requestId,
                        response: pb.EngineResponse(getSnapshot: snap),
                      ),
                    );
                  }),
                );
                break;
              default:
                break;
            }
          },
        );

        final PipeEngineClient client = PipeEngineClient(
          transportFactory: (_) async => transport,
        );
        addTearDown(client.dispose);

        await client.connectPipe();
        expect(client.lastSeq, 4);

        final List<pb.GetSnapshotResponse> resyncs = <pb.GetSnapshotResponse>[];
        final StreamSubscription<pb.GetSnapshotResponse> sub =
            client.resyncSnapshots.listen(resyncs.add);
        addTearDown(sub.cancel);

        // First EventGap starts GetSnapshot #1 (in flight).
        transport.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(10),
              gap: pb.EventGap(
                expectedSeq: Int64(5),
                actualSeq: Int64(11),
                droppedCount: Int64(6),
              ),
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);
        expect(snapshotCompleters.length, 1);
        expect(client.gapResyncCount, 1);
        expect(resyncs, isEmpty);

        // Second EventGap arrives while GetSnapshot #1 is still in flight.
        transport.pushIncomingEnvelope(
          pb.EngineEnvelope(
            event: pb.EngineEvent(
              seq: Int64(18),
              gap: pb.EventGap(
                expectedSeq: Int64(12),
                actualSeq: Int64(19),
                droppedCount: Int64(7),
              ),
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);
        // Still only 1 in-flight RPC until #1 completes.
        expect(snapshotCompleters.length, 1);

        // Complete GetSnapshot #1 -> must immediately enqueue GetSnapshot #2.
        snapshotCompleters[0].complete(
          pb.GetSnapshotResponse(
            currentSeq: Int64(11),
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));

        expect(snapshotCompleters.length, 2);
        expect(client.gapResyncCount, 2);
        expect(resyncs.length, 1);
        expect(resyncs[0].currentSeq.toInt(), 11);

        // Complete GetSnapshot #2 -> loop terminates cleanly with no extra calls.
        snapshotCompleters[1].complete(
          pb.GetSnapshotResponse(
            currentSeq: Int64(19),
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 20));

        expect(snapshotCompleters.length, 2);
        expect(client.gapResyncCount, 2);
        expect(resyncs.length, 2);
        expect(resyncs[1].currentSeq.toInt(), 19);
        expect(client.lastSeq, 19);
      },
    );
  });
}
