@Timeout(Duration(seconds: 60))
library;

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';

int _pipeSeq = 0;

Directory _resolveRepoRoot() {
  final Directory current = Directory.current;
  if (Directory('${current.path}${Platform.pathSeparator}engine-sim').existsSync()) {
    return current;
  }
  return current.parent;
}

void main() {
  group(
    'Windows Named Pipe integration (Dart PipeEngineClient <-> Go engine-sim)',
    () {
      late Directory engineSimDir;
      late Directory tempDir;
      late String simExePath;

      setUpAll(() async {
        if (!Platform.isWindows) {
          return;
        }
        final Directory repoRoot = _resolveRepoRoot();
        engineSimDir = Directory(
          '${repoRoot.path}${Platform.pathSeparator}engine-sim',
        );
        tempDir = await Directory.systemTemp.createTemp('gungnir_pipe_int_');
        simExePath = '${tempDir.path}${Platform.pathSeparator}engine-sim.exe';

        final ProcessResult buildRes = await Process.run(
          'go',
          <String>['build', '-o', simExePath, './cmd/engine-sim'],
          workingDirectory: engineSimDir.path,
        );
        expect(
          buildRes.exitCode,
          0,
          reason: 'go build failed: ${buildRes.stderr}',
        );
      });

      tearDownAll(() async {
        if (!Platform.isWindows) {
          return;
        }
        if (tempDir.existsSync()) {
          await tempDir.delete(recursive: true);
        }
      });

      test(
        'connects via FILE_FLAG_OVERLAPPED and runs Hello, GetSnapshot, Connect, Events, Disconnect',
        () async {
          _pipeSeq++;
          final String pipeName =
              r'\\.\pipe\gungnir-dart-int-'
              '$pid-${DateTime.now().microsecondsSinceEpoch}-$_pipeSeq';

          final Process proc = await Process.start(
            simExePath,
            <String>[
              '--pipe',
              pipeName,
              '--scenario',
              'happy-path',
              '--step-scale',
              '0.1',
            ],
            workingDirectory: engineSimDir.path,
          );

          final Completer<String> readyCompleter = Completer<String>();
          final StringBuffer stderrBuf = StringBuffer();

          final StreamSubscription<String> stdoutSub = proc.stdout
              .transform(utf8.decoder)
              .transform(const LineSplitter())
              .listen((String line) {
            if (line.startsWith('READY ') && !readyCompleter.isCompleted) {
              readyCompleter.complete(line.substring('READY '.length).trim());
            }
          });

          final StreamSubscription<String> stderrSub = proc.stderr
              .transform(utf8.decoder)
              .listen(stderrBuf.write);

          unawaited(
            proc.exitCode.then((int code) {
              if (!readyCompleter.isCompleted) {
                readyCompleter.completeError(
                  StateError(
                    'engine-sim exited prematurely with code $code; stderr=${stderrBuf.toString()}',
                  ),
                );
              }
            }),
          );

          addTearDown(() async {
            proc.kill();
            await proc.exitCode.timeout(
              const Duration(seconds: 3),
              onTimeout: () => -1,
            );
            await stdoutSub.cancel();
            await stderrSub.cancel();
          });

          final String readyPipe = await readyCompleter.future.timeout(
            const Duration(seconds: 10),
            onTimeout: () => throw TimeoutException(
              'engine-sim did not emit READY; stderr=${stderrBuf.toString()}',
            ),
          );
          expect(readyPipe, pipeName);

          final PipeEngineClient client = PipeEngineClient(pipeName: readyPipe);
          addTearDown(client.dispose);

          final pb.HelloResponse hello = await client.connectPipe();
          expect(hello.compatible, isTrue);
          expect(hello.protocolVersion, 1);
          expect(hello.engineVersion, '1.2.0-sim');
          expect(hello.libxrayVersion, 'v26.11.9');

          final pb.GetSnapshotResponse snap = await client.getSnapshot();
          expect(snap.status.state, pb.ConnectionState.CONNECTION_STATE_IDLE);
          expect(snap.servers.length, 3);
          expect(snap.subscription.id, 'sub-primary');

          final List<pb.EngineEvent> receivedEvents = <pb.EngineEvent>[];
          final Completer<pb.EngineStatus> verifiedCompleter =
              Completer<pb.EngineStatus>();
          final Completer<pb.EngineStatus> idleCompleter =
              Completer<pb.EngineStatus>();

          final StreamSubscription<pb.EngineEvent> evSub =
              client.events.listen((pb.EngineEvent ev) {
            receivedEvents.add(ev);
            if (ev.whichPayload() == pb.EngineEvent_Payload.stateChanged) {
              final pb.StateChangedEvent sc = ev.stateChanged;
              if (sc.currentState ==
                      pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED &&
                  !verifiedCompleter.isCompleted) {
                verifiedCompleter.complete(sc.status);
              }
              if (sc.previousState ==
                      pb.ConnectionState.CONNECTION_STATE_STOPPING &&
                  sc.currentState == pb.ConnectionState.CONNECTION_STATE_IDLE &&
                  !idleCompleter.isCompleted) {
                idleCompleter.complete(sc.status);
              }
            }
          });
          addTearDown(evSub.cancel);

          final pb.ConnectResponse connectResp = await client.connect(
            pb.ConnectRequest(mode: pb.ConnectionMode.CONNECTION_MODE_VPN),
          );
          expect(
            connectResp.status.state,
            pb.ConnectionState.CONNECTION_STATE_PROBING,
          );

          final pb.EngineStatus verifiedStatus = await verifiedCompleter.future
              .timeout(const Duration(seconds: 5));
          expect(
            verifiedStatus.state,
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          );
          expect(verifiedStatus.exitIp, '198.51.100.10');

          // Verify monotonic sequence numbers on received events.
          int prevSeq = 0;
          for (final pb.EngineEvent ev in receivedEvents) {
            expect(ev.seq.toInt(), greaterThan(prevSeq));
            prevSeq = ev.seq.toInt();
          }

          // Verify zero-trust error preservation over real Named Pipe.
          await expectLater(
            client.setZapretConfig(
              pb.SetZapretConfigRequest(
                strategyId: '--dpi-desync=fake',
                gameFilterMode:
                    pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
                ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
              ),
            ),
            throwsA(
              isA<EngineRpcException>()
                  .having(
                    (EngineRpcException e) => e.code,
                    'code',
                    pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                  )
                  .having(
                    (EngineRpcException e) => e.requestId,
                    'requestId',
                    isNotEmpty,
                  ),
            ),
          );

          await client.disconnect();
          final pb.EngineStatus idleStatus =
              await idleCompleter.future.timeout(const Duration(seconds: 5));
          expect(idleStatus.state, pb.ConnectionState.CONNECTION_STATE_IDLE);
        },
        skip: !Platform.isWindows
            ? 'Windows Named Pipe integration requires Windows'
            : false,
      );
    },
  );
}
