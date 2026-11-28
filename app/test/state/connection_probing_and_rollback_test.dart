import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations_ru.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/home/home_status_matrix.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _EventInjectingEngineClient extends SimEngineClient {
  _EventInjectingEngineClient() : super(scenario: SimScenario.happyPath) {
    _superSub = super.events.listen(_extraEvents.add);
  }

  final StreamController<pb.EngineEvent> _extraEvents =
      StreamController<pb.EngineEvent>.broadcast();
  late final StreamSubscription<pb.EngineEvent> _superSub;

  pb.Settings authoritativeSettings = pb.Settings(
    defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
    mtu: 1420,
    ipv6Policy: pb.Ipv6Policy.IPV6_POLICY_BLOCK,
  );

  @override
  Stream<pb.EngineEvent> get events => _extraEvents.stream;

  void pushEvent(pb.EngineEvent event) {
    _extraEvents.add(event);
  }

  @override
  Future<pb.GetSettingsResponse> getSettings() async {
    return pb.GetSettingsResponse(settings: authoritativeSettings.deepCopy());
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    return pb.SetSettingsResponse(
      settings: settings.deepCopy(),
      hotApplied: true,
    );
  }

  @override
  Future<void> dispose() async {
    await _superSub.cancel();
    await _extraEvents.close();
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

  group('C-FSM-V35 Probing PingProgress & Rollback SettingsNotifier unit tests', () {
    test('ConnectionNotifier updates probeCompleted and probeTotal from PingProgressEvent only while Probing', () async {
      final _EventInjectingEngineClient client = _EventInjectingEngineClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(client),
          reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
          reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
        ],
      );
      addTearDown(() {
        container.dispose();
        client.dispose();
      });

      // Initialize ConnectionNotifier subscription.
      container.read(connectionProvider);

      // Transition into Probing with initial probeTotal=4.
      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(1),
          stateChanged: pb.StateChangedEvent(
            previousState: pb.ConnectionState.CONNECTION_STATE_IDLE,
            currentState: pb.ConnectionState.CONNECTION_STATE_PROBING,
            transitionId: 'TR-02',
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_PROBING,
              mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
              probeCompleted: 0,
              probeTotal: 4,
            ),
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);

      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_PROBING,
      );
      expect(container.read(connectionProvider).status.probeTotal, 4);
      expect(container.read(connectionProvider).status.probeCompleted, 0);

      // PingProgressEvent updates probeCompleted in real time.
      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(2),
          pingProgress: pb.PingProgressEvent(
            operationId: 'connect-probe-1',
            entryId: 'entry-de-01',
            latencyMs: 38,
            success: true,
            completed: 2,
            total: 4,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);

      final pb.EngineStatus probingStatus =
          container.read(connectionProvider).status;
      expect(probingStatus.probeCompleted, 2);
      expect(probingStatus.probeTotal, 4);

      final HomeStatusPresentation presentation = resolveHomeStatusPresentation(
        status: probingStatus,
        l10n: AppLocalizationsRu(),
        palette: AppPalette.dark,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
      );
      expect(presentation.subtitle, 'Проверено 2 из 4');

      // PingProgressEvent with total==0 updates completed without zeroing probeTotal.
      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(3),
          pingProgress: pb.PingProgressEvent(
            operationId: 'connect-probe-1',
            entryId: 'entry-fi-02',
            latencyMs: 55,
            success: true,
            completed: 4,
            total: 0,
            finished: true,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(connectionProvider).status.probeCompleted, 4);
      expect(container.read(connectionProvider).status.probeTotal, 4);

      // Outside Probing (e.g., Idle manual PingServers), PingProgressEvent does not overwrite ConnectionViewState.status.
      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(4),
          stateChanged: pb.StateChangedEvent(
            previousState: pb.ConnectionState.CONNECTION_STATE_PROBING,
            currentState: pb.ConnectionState.CONNECTION_STATE_IDLE,
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_IDLE,
              mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
              probeCompleted: 0,
              probeTotal: 0,
            ),
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);

      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(5),
          pingProgress: pb.PingProgressEvent(
            operationId: 'ping-manual-1',
            entryId: 'entry-de-01',
            completed: 3,
            total: 7,
          ),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(container.read(connectionProvider).status.probeCompleted, 0);
      expect(container.read(connectionProvider).status.probeTotal, 0);
    });

    test('SettingsNotifier syncs defaultMode immediately and reloads prevWorkingSettings via getSettings() on Rollback', () async {
      final _EventInjectingEngineClient client = _EventInjectingEngineClient();
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(client),
        ],
      );
      addTearDown(() {
        container.dispose();
        client.dispose();
      });

      // Save new settings with Zapret mode and MTU 1380 -> hotApplied: true.
      final pb.Settings next = pb.Settings(
        defaultMode: pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
        mtu: 1380,
        ipv6Policy: pb.Ipv6Policy.IPV6_POLICY_BLOCK,
      );
      final bool hotApplied =
          await container.read(settingsProvider.notifier).save(next);
      expect(hotApplied, isTrue);
      expect(
        container.read(settingsProvider).settings.defaultMode,
        pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
      );
      expect(container.read(settingsProvider).settings.mtu, 1380);

      // Authoritative daemon state rolled back to VPN / MTU 1420.
      client.authoritativeSettings = pb.Settings(
        defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
        mtu: 1420,
        ipv6Policy: pb.Ipv6Policy.IPV6_POLICY_BLOCK,
      );

      client.pushEvent(
        pb.EngineEvent(
          seq: Int64(10),
          stateChanged: pb.StateChangedEvent(
            previousState: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
            currentState: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
            reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
            transitionId: 'TR-14',
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
              mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
              reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
            ),
          ),
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 10));

      final SettingsState rolledBack = container.read(settingsProvider);
      expect(
        rolledBack.settings.defaultMode,
        pb.ConnectionMode.CONNECTION_MODE_VPN,
      );
      expect(rolledBack.settings.mtu, 1420);
      expect(rolledBack.lastHotApplied, isFalse);
    });
  });
}
