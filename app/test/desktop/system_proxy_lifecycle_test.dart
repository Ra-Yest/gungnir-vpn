import 'dart:io';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/desktop_shell_coordinator.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/core/desktop/system_proxy_lifecycle.dart';
import 'package:gungnir_vpn/core/desktop/system_proxy_manager.dart';

import '../helpers/watchdog_test_fixtures.dart';
import 'system_proxy_manager_test.dart' as fixture;

class _Pipe extends FakeWatchdogPipeTransport {
  _Pipe(super.snapshot);

  bool idleBeforeReply = false;

  @override
  Stream<Uint8List> get incomingFrames => super.incomingFrames.expand((frame) {
    if (!idleBeforeReply) return [frame];
    idleBeforeReply = false;
    final idle = pb.StateChangedEvent(
      currentState: pb.ConnectionState.CONNECTION_STATE_IDLE,
    );
    return [pb.EngineEnvelope(event: pb.EngineEvent(seq: Int64(11), stateChanged: idle)).writeToBuffer(), frame];
  });
}

class _Manager implements SystemProxyManager {
  bool deny = false;
  final calls = <String>[];

  @override
  void recover() => calls.add('recover');

  @override
  void restore() => calls.add('restore');

  @override
  bool apply(String address, {bool allowLanAccess = false}) {
    calls.add('$address:$allowLanAccess');
    if (deny || address == 'bad') throw const FormatException();
    return true;
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  for (final reconnect in [false, true]) {
    test('wire status, retry and partial idle (reconnect: $reconnect)', () async {
      const address = '127.0.0.1:18080';
      final snapshot = pb.GetSnapshotResponse(currentSeq: Int64(10), status: pb.EngineStatus(
        state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        systemProxyAddress: address,
      ));
      var pipe = _Pipe(snapshot);
      final client = PipeEngineClient(transportFactory: (_) async => pipe);
      final scope = ProviderContainer(overrides: [
        engineClientProvider.overrideWithValue(client),
      ]);
      final manager = _Manager()..deny = true;
      final shell = DesktopShellCoordinator(
        container: scope,
        proxy: SystemProxyLifecycle(() => manager),
      );
      addTearDown(() async {
        await shell.dispose();
        scope.dispose();
        await client.dispose();
      });
      await client.connectPipe();
      final notifier = scope.read(connectionProvider.notifier);
      shell.attachProxy();
      await notifier.refreshSnapshot();
      expect(scope.read(proxyOutcomeProvider), ProxyOutcome.failed);
      manager.deny = false;
      await notifier.refreshSnapshot();
      await notifier.refreshSnapshot();
      expect(scope.read(proxyOutcomeProvider), ProxyOutcome.applied);
      if (reconnect) {
        await pipe.simulateDrop();
        await pumpEventQueue();
        snapshot.status = pb.EngineStatus(state: pb.ConnectionState.CONNECTION_STATE_IDLE);
        snapshot.currentSeq = Int64(1);
        pipe = _Pipe(snapshot);
        await client.connectPipe();
      } else {
        pipe.idleBeforeReply = true;
        await notifier.refreshSnapshot();
        await notifier.refreshSnapshot();
        expect(scope.read(connectionProvider).status.state,
            pb.ConnectionState.CONNECTION_STATE_IDLE);
      }
      await pumpEventQueue();
      expect(scope.read(proxyOutcomeProvider), ProxyOutcome.inactive);
      expect(manager.calls, ['recover', '$address:false', 'restore', '$address:false', '$address:false', 'restore']);
      if (reconnect) expect(client.proxyAddress, '');
    });
  }

  for (final lan in [false, true]) {
    test('manual disable blocks repeated status until disconnect (LAN: $lan)', () {
      final dir = Directory.systemTemp.createTempSync();
      addTearDown(() => dir.deleteSync(recursive: true));
      final registry = fixture.FakeRegistry();
      final lifecycle = SystemProxyLifecycle(() => SystemProxyManager(
          registry, File('${dir.path}/journal.json')));
      addTearDown(lifecycle.close);
      ProxyOutcome sync(bool value) => lifecycle.sync('1', fixture.address, value);
      expect(sync(false), ProxyOutcome.applied);
      registry.values[fixture.enabled] = 0;
      for (final value in [lan, lan, !lan]) {
        expect(sync(value), ProxyOutcome.failed);
        expect(registry.values[fixture.enabled], 0);
      }
      expect(lifecycle.sync('1', '', false), ProxyOutcome.inactive);
      expect(sync(lan), ProxyOutcome.applied);
      expect(registry.values[fixture.enabled], 1);
    });
  }

  test('failed recovery is visible and retried before applying', () {
    final manager = _Manager();
    var attempts = 0;
    final lifecycle = SystemProxyLifecycle(() {
      if (++attempts == 1) throw StateError('backup unavailable');
      return manager;
    });
    for (final expected in [ProxyOutcome.failed, ProxyOutcome.applied]) {
      expect(lifecycle.sync('1', 'a', false), expected);
    }
    expect(manager.calls, ['recover', 'a:false']);
    lifecycle.close();
  });

  test('proxy follows live daemon only, including reconnect and late events', () {
    final manager = _Manager();
    final lifecycle = SystemProxyLifecycle(() => manager);
    for (final (peer, address, lan) in [
      ('1-sim', 'a', false),
      ('1', 'a', false),
      ('1', 'a', false),
      ('1', 'a', true),
      ('', 'a', true),
      ('1', 'a', true),
      ('1', '', true),
      ('1', 'bad', false),
      ('1', 'b', false),
    ]) {
      lifecycle.sync(peer, address, lan);
    }
    lifecycle.close();
    lifecycle.sync('1', 'b', false);
    expect(manager.calls, [
      'recover', 'a:false', 'a:false', 'a:true', 'restore', 'a:true', 'restore',
      'bad:false', 'restore', 'b:false', 'restore',
    ]);
  });
}
