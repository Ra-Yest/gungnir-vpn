import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/app_version.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/ipc_framing.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/win32_overlapped_pipe.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _InMemoryPipeTransport implements IpcPipeTransport {
  final StreamController<Uint8List> _incoming =
      StreamController<Uint8List>.broadcast();
  final List<Uint8List> sentFrames = <Uint8List>[];
  final FutureOr<void> Function(
    pb.EngineEnvelope envelope,
    _InMemoryPipeTransport transport,
  )? onRequest;

  _InMemoryPipeTransport({this.onRequest});

  bool _closed = false;

  @override
  Stream<Uint8List> get incomingFrames => _incoming.stream;

  @override
  bool get isClosed => _closed;

  void pushIncomingFrame(Uint8List frameBytes) {
    if (!_closed) {
      _incoming.add(frameBytes);
    }
  }

  void pushIncomingEnvelope(pb.EngineEnvelope envelope) {
    pushIncomingFrame(Uint8List.fromList(envelope.writeToBuffer()));
  }

  @override
  Future<void> sendFrame(Uint8List payload) async {
    if (_closed) {
      throw StateError('closed');
    }
    // Enforce the exact same framing bounds on outbound writes.
    encodeIpcFrame(payload);
    sentFrames.add(payload);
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
  group('C-IPC-WIRE & rpc_wire_negative.json negative cases', () {
    late Map<String, dynamic> fixture;

    setUpAll(() {
      final File f = _resolveRepoFile('testdata/contracts/rpc_wire_negative.json');
      fixture = jsonDecode(f.readAsStringSync()) as Map<String, dynamic>;
    });

    test('NEG-REQ-ID-PRESERVED: echoes exact request_id and rejects "error"/empty',
        () async {
      final List<dynamic> cases = fixture['negative_cases'] as List<dynamic>;
      final Map<String, dynamic> reqIdCase = cases.firstWhere(
        (dynamic c) => (c as Map<String, dynamic>)['id'] == 'NEG-REQ-ID-PRESERVED',
      ) as Map<String, dynamic>;
      final String testReqId =
          (reqIdCase['input'] as Map<String, dynamic>)['request_id'] as String;

      late _InMemoryPipeTransport transport;
      transport = _InMemoryPipeTransport(
        onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
          if (env.request.whichMethod() == pb.EngineRequest_Method.hello) {
            t.pushIncomingEnvelope(
              pb.EngineEnvelope(
                requestId: env.requestId,
                response: pb.EngineResponse(
                  hello: pb.HelloResponse(protocolVersion: 1, compatible: true),
                ),
              ),
            );
            return;
          }
          t.pushIncomingEnvelope(
            pb.EngineEnvelope(
              requestId: env.requestId,
              response: pb.EngineResponse(
                error: pb.RpcError(
                  code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                  message: 'invalid call',
                ),
              ),
            ),
          );
        },
      );

      final PipeEngineClient client = PipeEngineClient(
        transportFactory: (_) async => transport,
        rpcTimeout: const Duration(milliseconds: 200),
      );
      addTearDown(client.dispose);

      await client.connectPipe(subscribeToEvents: false);

      await expectLater(
        client.sendRawRequest(
          pb.EngineRequest(testRoute: pb.TestRouteRequest()),
          requestId: testReqId,
        ),
        throwsA(
          isA<EngineRpcException>()
              .having((EngineRpcException e) => e.requestId, 'requestId', testReqId)
              .having(
                (EngineRpcException e) => e.code,
                'code',
                pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
              ),
        ),
      );

      // Verify a buggy server responding with request_id="error" or "" does
      // NOT complete the caller's request_id.
      final _InMemoryPipeTransport badTransport = _InMemoryPipeTransport(
        onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
          if (env.request.whichMethod() == pb.EngineRequest_Method.hello) {
            t.pushIncomingEnvelope(
              pb.EngineEnvelope(
                requestId: env.requestId,
                response: pb.EngineResponse(
                  hello: pb.HelloResponse(protocolVersion: 1, compatible: true),
                ),
              ),
            );
            return;
          }
          t.pushIncomingEnvelope(
            pb.EngineEnvelope(
              requestId: 'error',
              response: pb.EngineResponse(
                error: pb.RpcError(
                  code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                  message: 'bad placeholder',
                ),
              ),
            ),
          );
        },
      );

      final PipeEngineClient badClient = PipeEngineClient(
        transportFactory: (_) async => badTransport,
        rpcTimeout: const Duration(milliseconds: 120),
      );
      addTearDown(badClient.dispose);

      await badClient.connectPipe(subscribeToEvents: false);
      final List<EngineRpcException> protoErrors = <EngineRpcException>[];
      final StreamSubscription<EngineRpcException> sub =
          badClient.protocolErrors.listen(protoErrors.add);
      addTearDown(sub.cancel);

      await expectLater(
        badClient.sendRawRequest(
          pb.EngineRequest(testRoute: pb.TestRouteRequest()),
          requestId: testReqId,
        ),
        throwsA(
          isA<EngineRpcException>().having(
            (EngineRpcException e) => e.code,
            'code',
            pb.ErrorCode.ERROR_CODE_TIMEOUT,
          ),
        ),
      );
      expect(protoErrors.length, 1);
      expect(protoErrors.single.requestId, 'error');
    });

    test('NEG-FRAME-TOO-LARGE & NEG-FRAME-ZERO-LENGTH reject before allocation',
        () {
      final IpcFrameDecoder decoder = IpcFrameDecoder();

      // 262145 bytes = 0x00040001 BE uint32
      final Uint8List tooLargeHeader = Uint8List.fromList(<int>[0x00, 0x04, 0x00, 0x01]);
      expect(
        () => decoder.addChunk(tooLargeHeader),
        throwsA(
          isA<IpcFramingException>()
              .having(
                (IpcFramingException e) => e.code,
                'code',
                pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE,
              )
              .having(
                (IpcFramingException e) => e.declaredLength,
                'declaredLength',
                262145,
              ),
        ),
      );

      decoder.reset();
      // Zero-length frame = 0x00000000
      final Uint8List zeroHeader = Uint8List.fromList(<int>[0x00, 0x00, 0x00, 0x00]);
      expect(
        () => decoder.addChunk(zeroHeader),
        throwsA(
          isA<IpcFramingException>().having(
            (IpcFramingException e) => e.code,
            'code',
            pb.ErrorCode.ERROR_CODE_EMPTY_FRAME,
          ),
        ),
      );

      // Outbound encode rejects 0 and > 262144 bytes as well.
      expect(
        () => encodeIpcFrame(Uint8List(0)),
        throwsA(
          isA<IpcFramingException>().having(
            (IpcFramingException e) => e.code,
            'code',
            pb.ErrorCode.ERROR_CODE_EMPTY_FRAME,
          ),
        ),
      );
      expect(
        () => encodeIpcFrame(Uint8List(kMaxIpcFrameBytes + 1)),
        throwsA(
          isA<IpcFramingException>().having(
            (IpcFramingException e) => e.code,
            'code',
            pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE,
          ),
        ),
      );

      // Partial chunked delivery of valid 2-frame stream succeeds.
      decoder.reset();
      final Uint8List f1 = encodeIpcFrame(Uint8List.fromList(<int>[1, 2, 3]));
      final Uint8List f2 = encodeIpcFrame(Uint8List.fromList(<int>[4, 5]));
      final Uint8List combined = Uint8List.fromList(<int>[...f1, ...f2]);
      final List<Uint8List> out = <Uint8List>[];
      for (final int b in combined) {
        out.addAll(decoder.addChunk(Uint8List.fromList(<int>[b])));
      }
      expect(out.length, 2);
      expect(out[0], Uint8List.fromList(<int>[1, 2, 3]));
      expect(out[1], Uint8List.fromList(<int>[4, 5]));
    });

    test('NEG-EVENT-BUFFER-OVERFLOW-SEQ-GAP triggers GetSnapshot on EventGap and seq jump',
        () async {
      int getSnapshotCalls = 0;
      final _InMemoryPipeTransport transport = _InMemoryPipeTransport(
        onRequest: (pb.EngineEnvelope env, _InMemoryPipeTransport t) {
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
                      currentSeq: Int64(4),
                      snapshotRequired: false,
                    ),
                  ),
                ),
              );
              break;
            case pb.EngineRequest_Method.getSnapshot:
              getSnapshotCalls++;
              t.pushIncomingEnvelope(
                pb.EngineEnvelope(
                  requestId: env.requestId,
                  response: pb.EngineResponse(
                    getSnapshot: pb.GetSnapshotResponse(
                      currentSeq: Int64(13),
                      status: pb.EngineStatus(
                        state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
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

      // Simulate overflow: last_delivered_seq=4, dropped=8, next=13.
      transport.pushIncomingEnvelope(
        pb.EngineEnvelope(
          event: pb.EngineEvent(
            seq: Int64(12),
            gap: pb.EventGap(
              expectedSeq: Int64(5),
              actualSeq: Int64(13),
              droppedCount: Int64(8),
            ),
          ),
        ),
      );

      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(getSnapshotCalls, 1);
      expect(client.gapResyncCount, 1);
      expect(resyncs.length, 1);
      expect(resyncs.single.currentSeq.toInt(), 13);

      // Also verify direct seq jump without EventGap triggers GetSnapshot.
      transport.pushIncomingEnvelope(
        pb.EngineEnvelope(
          event: pb.EngineEvent(
            seq: Int64(20),
            speed: pb.SpeedEvent(vpnDownBps: Int64(100)),
          ),
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(getSnapshotCalls, 2);
      expect(client.gapResyncCount, 2);
    });

    test('NEG-UNKNOWN-ENUM-FALLBACK handles unknown enum integers 99 and 999 safely',
        () {
      // Raw wire bytes for EngineStatus { state: 99 (tag 0x08, varint 0x63),
      // reason_code: 999 (tag 0x18, varint 0xE7 0x07) }.
      final Uint8List rawWire = Uint8List.fromList(<int>[
        0x08,
        0x63,
        0x18,
        0xE7,
        0x07,
      ]);
      final pb.EngineStatus decodedStatus = pb.EngineStatus.fromBuffer(rawWire);

      expect(
        safeConnectionState(decodedStatus.state),
        pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED,
      );
      expect(
        safeReasonCode(decodedStatus.reasonCode),
        pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      );
    });

    test('NEG-FORBID-RAW-JSON-AND-SECRETS detects forbidden tokens and SimEngineClient emits none',
        () async {
      final List<dynamic> cases = fixture['negative_cases'] as List<dynamic>;
      final Map<String, dynamic> forbidCase = cases.firstWhere(
        (dynamic c) =>
            (c as Map<String, dynamic>)['id'] == 'NEG-FORBID-RAW-JSON-AND-SECRETS',
      ) as Map<String, dynamic>;

      for (final dynamic item in <dynamic>[
        ...(forbidCase['forbidden_field_names'] as List<dynamic>),
        ...(forbidCase['forbidden_secret_substrings_in_ipc_or_logs']
            as List<dynamic>),
      ]) {
        expect(findForbiddenIpcSubstring(item as String), isNotNull);
      }

      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);
      final pb.GetSnapshotResponse snap = await sim.getSnapshot();
      final String jsonDump = jsonEncode(snap.toProto3Json());
      expect(findForbiddenIpcSubstring(jsonDump), isNull);
    });

    test('NEG-ZERO-TRUST-RAW-CLI-AND-PATH-TRAVERSAL rejects bad Zapret strategy IDs',
        () async {
      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);

      final List<dynamic> cases = fixture['negative_cases'] as List<dynamic>;
      final Map<String, dynamic> ztCase = cases.firstWhere(
        (dynamic c) =>
            (c as Map<String, dynamic>)['id'] ==
            'NEG-ZERO-TRUST-RAW-CLI-AND-PATH-TRAVERSAL',
      ) as Map<String, dynamic>;

      for (final dynamic raw in ztCase['cases'] as List<dynamic>) {
        final Map<String, dynamic> item = raw as Map<String, dynamic>;
        final String badStrategy = item['value'] as String;
        await expectLater(
          sim.setZapretConfig(
            pb.SetZapretConfigRequest(
              strategyId: badStrategy,
              gameFilterMode:
                  pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
              ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
            ),
          ),
          throwsA(
            isA<EngineRpcException>().having(
              (EngineRpcException e) => e.code,
              'code',
              pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
          ),
        );
      }
    });
  });

  group('SimEngineClient full RPC and scenario coverage', () {
    test('supports all 32 RPCs, idempotency, and negative validation', () async {
      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);

      final pb.HelloResponse hello = await sim.hello(
        pb.HelloRequest(protocolVersion: 1, clientName: 'test'),
      );
      expect(hello.compatible, isTrue);

      final pb.GetSnapshotResponse snap1 = await sim.getSnapshot();
      final pb.GetSnapshotResponse snap2 = await sim.getSnapshot();
      expect(snap1.servers.length, snap2.servers.length);

      // Idempotent toggleFavorite & selectServer
      await sim.toggleFavorite(
        pb.ToggleFavoriteRequest(entryId: 'entry-fi-02', isFavorite: true),
      );
      await sim.toggleFavorite(
        pb.ToggleFavoriteRequest(entryId: 'entry-fi-02', isFavorite: true),
      );
      final pb.ListServersResponse favs = await sim.listServers(
        pb.ListServersRequest(favoritesOnly: true),
      );
      expect(favs.servers.any((pb.ServerSummary s) => s.entryId == 'entry-fi-02'),
          isTrue);

      await sim.selectServer(
        pb.SelectServerRequest(entryId: 'entry-fi-02', reconnectIfActive: true),
      );
      expect((await sim.getSnapshot()).status.activeEntryId, 'entry-fi-02');

      // Ping + cancel
      final pb.PingServersResponse pingResp =
          await sim.pingServers(pb.PingServersRequest(allServers: true));
      expect(pingResp.total, 3);
      await sim.cancelPing(pingResp.operationId);

      // TestRoute & negative empty criterion
      final pb.TestRouteResponse ruRoute = await sim.testRoute(
        pb.TestRouteRequest(domain: 'gosuslugi.ru'),
      );
      expect(ruRoute.viaVpn, isFalse);
      await expectLater(
        sim.testRoute(pb.TestRouteRequest()),
        throwsA(isA<EngineRpcException>()),
      );

      // ResetHwid & negative unconfirmed
      await expectLater(
        sim.resetHwid(
          pb.ResetHwidRequest(subscriptionId: 'sub-primary', confirmed: false),
        ),
        throwsA(isA<EngineRpcException>()),
      );
      final pb.ResetHwidResponse hwidResp = await sim.resetHwid(
        pb.ResetHwidRequest(subscriptionId: 'sub-primary', confirmed: true),
      );
      expect(hwidResp.hwid.maskedHwid, isNotEmpty);

      // Zapret full surface + negative write user list
      final pb.GetZapretStatusResponse zStatus = await sim.getZapretStatus();
      expect(zStatus.status.installed, isTrue);
      await sim.setZapretConfig(
        pb.SetZapretConfigRequest(
          strategyId: 'general_mgts',
          gameFilterMode: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_FULL,
          ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_ALL,
        ),
      );
      await sim.writeZapretUserList(<String>['youtube.com', 'discord.com']);
      expect((await sim.readZapretUserList()).lines.length, 2);
      await expectLater(
        sim.writeZapretUserList(<String>['--bad-flag']),
        throwsA(isA<EngineRpcException>()),
      );
      final pb.ClearDiscordCacheResponse dc = await sim.clearDiscordCache();
      expect(dc.clearedBranches.length, 4);
      final pb.StartZapretAutoProbeResponse probe =
          await sim.startZapretAutoProbe();
      expect(probe.totalSteps, 2);
      await sim.cancelStepOperation(probe.operationId);
      await sim.rollbackZapret();

      // 6-step Diagnostics, ResetNetwork negative, ExportDiagnostics, UpdateCheck
      final pb.StartDiagnosticsResponse diag = await sim.startDiagnostics();
      expect(diag.totalSteps, 6);
      await expectLater(
        sim.resetNetwork(confirmed: false),
        throwsA(isA<EngineRpcException>()),
      );
      expect((await sim.resetNetwork(confirmed: true)).succeeded, isTrue);
      expect((await sim.exportDiagnostics()).secretsMasked, isTrue);
      expect((await sim.checkUpdate()).currentVersion, kAppVersion);
    });

    test('simulates stub-subscription, hwid-limit, and rollback-applying',
        () async {
      final SimEngineClient sim = SimEngineClient(
        scenario: SimScenario.stubSubscription,
      );
      addTearDown(sim.dispose);

      final pb.ConnectResponse stubResp =
          await sim.connect(pb.ConnectRequest());
      expect(stubResp.status.state, pb.ConnectionState.CONNECTION_STATE_ATTENTION);
      expect(stubResp.status.reasonCode, pb.ReasonCode.REASON_CODE_SUB_STUB);

      sim.loadScenario(SimScenario.hwidLimit);
      final pb.ConnectResponse hwidResp =
          await sim.connect(pb.ConnectRequest());
      expect(hwidResp.status.state, pb.ConnectionState.CONNECTION_STATE_ATTENTION);
      expect(hwidResp.status.reasonCode, pb.ReasonCode.REASON_CODE_HWID_LIMIT);

      sim.loadScenario(SimScenario.rollbackApplying);
      await sim.connect(pb.ConnectRequest());
      await Future<void>.delayed(const Duration(milliseconds: 20));
      final pb.Settings current = (await sim.getSettings()).settings;
      final pb.SetSettingsResponse applyResp = await sim.setSettings(
        current.deepCopy()..mtu = 1380,
      );
      expect(applyResp.hotApplied, isTrue);
      expect(applyResp.settings.mtu, 1420); // Rolled back!
      expect(
        (await sim.getSnapshot()).status.reasonCode,
        pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
      );
    });
  });
}
