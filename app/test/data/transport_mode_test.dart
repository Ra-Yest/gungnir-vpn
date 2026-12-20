import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';

void main() {
  const pb.TransportMode tun = pb.TransportMode.TRANSPORT_MODE_TUN;
  const pb.TransportMode proxy = pb.TransportMode.TRANSPORT_MODE_SYSTEM_PROXY;
  for (final pb.TransportMode mode in pb.TransportMode.values) {
    test('backup and connection: $mode', () async {
      final SimEngineClient client = SimEngineClient();
      addTearDown(client.dispose);
      final pb.Settings settings = (await client.getSettings()).settings;
      expect(settings.transportMode, tun);
      await client.setSettings(settings..transportMode = mode);
      final pb.ExportSettingsBackupResponse backup =
          await client.exportSettingsBackup();
      await client.setSettings(settings..transportMode = mode == proxy ? tun : proxy);
      await client.importSettingsBackup(backup.payload);
      expect((await client.getSettings()).settings.transportMode,
          mode == proxy ? proxy : tun);
      Future<String> address() async =>
          (await client.getSnapshot()).status.systemProxyAddress;
      expect(await address(), isEmpty);
      for (final (connection, expected) in [
        (pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED,
            mode == proxy ? '127.0.0.1:18080' : ''),
        (pb.ConnectionMode.CONNECTION_MODE_ZAPRET, ''),
      ]) {
        await client.connect(pb.ConnectRequest(mode: connection));
        await pumpEventQueue();
        final status = (await client.getSnapshot()).status;
        expect(status.state, pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED);
        expect(status.systemProxyAddress, expected, reason: '$connection');
        await client.disconnect();
        expect(await address(), isEmpty);
      }
    });
  }
}
