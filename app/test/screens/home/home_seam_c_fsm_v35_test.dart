import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

import '../../components/test_harness.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

ReasonsRepository _loadSyncReasonsRepo() {
  final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
  return ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
}

/// Simulates real Go orchestrator behavior where:
/// 1. `RefreshSubscription` / `AddSubscription` return `REASON_CODE_SUB_FETCH_FAIL`
///    with `err == nil` and NO `StateChangedEvent`.
/// 2. `SetSettings` returns `hotApplied: true` with the requested new settings
///    immediately, and later emits async TR-14/TR-15 `Rollback` events restoring
///    the previous working settings returned by `getSettings()`.
class _RealEngineSeamClient extends SimEngineClient {
  _RealEngineSeamClient() : super(scenario: SimScenario.happyPath);

  final StreamController<pb.EngineEvent> _customEvents =
      StreamController<pb.EngineEvent>.broadcast();

  bool failSubFetch = false;
  bool asyncRollbackOnSetSettings = false;
  pb.Settings _authoritativeSettings = pb.Settings(
    defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
    minimizeToTray: true,
    globalHotkey: 'Ctrl+Alt+V',
    watchdogProfile: pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_AUTO,
    ipv6Policy: pb.Ipv6Policy.IPV6_POLICY_BLOCK,
    autoUpdateIntervalHours: 12,
    mtu: 1420,
    rules: pb.RulesConfig(
      mode: pb.RulesMode.RULES_MODE_USE_PROVIDER,
      appPolicy: pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
      directRuPresetEnabled: true,
    ),
  );
  pb.Settings? _prevWorkingSettings;
  pb.ConnectionMode _prevWorkingMode = pb.ConnectionMode.CONNECTION_MODE_VPN;
  final List<pb.ConnectRequest> recordedConnectRequests = <pb.ConnectRequest>[];
  int _seqCounter = 500;

  @override
  Stream<pb.EngineEvent> get events async* {
    yield* Stream<pb.EngineEvent>.multi((StreamController<pb.EngineEvent> out) {
      final StreamSubscription<pb.EngineEvent> subA = super.events.listen(
            out.add,
            onError: out.addError,
          );
      final StreamSubscription<pb.EngineEvent> subB = _customEvents.stream.listen(
            out.add,
            onError: out.addError,
          );
      out.onCancel = () async {
        await subA.cancel();
        await subB.cancel();
      };
    });
  }

  void emitCustomStateChanged({
    required pb.ConnectionState previousState,
    required pb.ConnectionState currentState,
    required pb.ConnectionMode mode,
    pb.ReasonCode reasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    String transitionId = '',
  }) {
    _seqCounter++;
    _customEvents.add(
      pb.EngineEvent(
        seq: Int64(_seqCounter),
        stateChanged: pb.StateChangedEvent(
          previousState: previousState,
          currentState: currentState,
          reasonCode: reasonCode,
          transitionId: transitionId,
          status: pb.EngineStatus(
            state: currentState,
            mode: mode,
            reasonCode: reasonCode,
            activeEntryId: 'entry-de-01',
            activeOutboundTag: 'proxy-de-1',
            exitIp: '198.51.100.10',
            exitCountryCode: 'DE',
            activeLatencyMs: 42,
          ),
        ),
      ),
    );
  }

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    if (failSubFetch) {
      return pb.RefreshSubscriptionResponse(
        reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );
    }
    return super.refreshSubscription(request);
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    if (failSubFetch) {
      return pb.AddSubscriptionResponse(
        reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );
    }
    return super.addSubscription(request);
  }

  @override
  Future<pb.GetSettingsResponse> getSettings() async {
    if (asyncRollbackOnSetSettings) {
      return pb.GetSettingsResponse(
        settings: _authoritativeSettings.deepCopy(),
      );
    }
    return super.getSettings();
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    if (!asyncRollbackOnSetSettings) {
      return super.setSettings(settings);
    }
    _prevWorkingSettings = _authoritativeSettings.deepCopy();
    _prevWorkingMode = _authoritativeSettings.defaultMode;
    _authoritativeSettings = settings.deepCopy();

    emitCustomStateChanged(
      previousState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      currentState: pb.ConnectionState.CONNECTION_STATE_APPLYING,
      mode: settings.defaultMode,
      transitionId: 'TR-12',
    );
    return pb.SetSettingsResponse(
      settings: _authoritativeSettings.deepCopy(),
      hotApplied: true,
    );
  }

  void triggerAsyncRollback() {
    final pb.Settings restored =
        _prevWorkingSettings?.deepCopy() ?? pb.Settings(defaultMode: _prevWorkingMode);
    _authoritativeSettings = restored;
    final pb.ConnectionMode restoredMode = restored.defaultMode;

    emitCustomStateChanged(
      previousState: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
      currentState: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
      mode: restoredMode,
      reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
      transitionId: 'TR-14',
    );
    emitCustomStateChanged(
      previousState: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
      currentState: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
      mode: restoredMode,
      reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
      transitionId: 'TR-15',
    );
    emitCustomStateChanged(
      previousState: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
      currentState: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      mode: restoredMode,
      reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
      transitionId: 'TR-05',
    );
  }

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) async {
    recordedConnectRequests.add(request.deepCopy());
    return super.connect(request);
  }

  @override
  Future<void> dispose() async {
    await _customEvents.close();
    await super.dispose();
  }
}

Widget _buildHomeHarness({
  required EngineClient client,
  required ReasonsRepository reasonsRepo,
  Size viewportSize = const Size(420, 760),
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: MediaQuery(
      data: MediaQueryData(
        size: viewportSize,
        disableAnimations: true,
      ),
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        theme: AppTheme.dark(),
        locale: const Locale('ru'),
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        home: const Scaffold(
          backgroundColor: AppTokens.bg,
          body: HomeScreen(),
        ),
      ),
    ),
  );
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('Seam Audit C-FSM-V35 HomeScreen regressions', () {
    testWidgets(
      'SUB_FETCH_FAIL from refreshSubscription/addSubscription renders InlineNotice without StateChangedEvent and clears on dismiss or retry success',
      (WidgetTester tester) async {
        const Size size = Size(420, 760);
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _RealEngineSeamClient client = _RealEngineSeamClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHomeHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );
        expect(find.byType(InlineNotice), findsNothing);
        expect(container.read(serversProvider).servers.length, 3);

        // 1. refreshSubscription returns REASON_CODE_SUB_FETCH_FAIL without StateChangedEvent.
        client.failSubFetch = true;
        final pb.RefreshSubscriptionResponse failResp =
            await container.read(subscriptionProvider.notifier).refresh();
        expect(failResp.reasonCode, pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL);
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.byType(ReasonCard), findsNothing);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.text('Используется сохранённая копия'), findsOneWidget);
        // Cached servers remain preserved on SUB_FETCH_FAIL.
        expect(container.read(serversProvider).servers.length, 3);

        // 2. Dismissing InlineNotice clears SubscriptionState.lastReasonCode.
        await tester.tap(find.byTooltip('Скрыть уведомление'));
        await tester.pumpAndSettle();
        expect(find.byType(InlineNotice), findsNothing);
        expect(
          container.read(subscriptionProvider).lastReasonCode,
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );

        // 3. Re-trigger SUB_FETCH_FAIL via addSubscription, then recover via retry button.
        await container
            .read(subscriptionProvider.notifier)
            .addSubscription('https://example.invalid/sub');
        await tester.pumpAndSettle();
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);

        client.failSubFetch = false;
        await tester.tap(find.text('Повторить'));
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsNothing);
        expect(
          container.read(subscriptionProvider).lastReasonCode,
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        );
      },
    );

    testWidgets(
      'Async TR-14/TR-15 Rollback syncs settingsProvider, HomeModeSwitcher, and subsequent Connect mode',
      (WidgetTester tester) async {
        const Size size = Size(420, 760);
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _RealEngineSeamClient client = _RealEngineSeamClient()
          ..asyncRollbackOnSetSettings = true;
        addTearDown(client.dispose);

        await tester.pumpWidget(
          _buildHomeHarness(client: client, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );

        // 1. Connect in default VPN mode.
        await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
        await tester.pumpAndSettle();
        expect(find.text('VPN включён'), findsOneWidget);
        expect(
          tester.widget<HomeModeSwitcher>(find.byType(HomeModeSwitcher)).mode,
          pb.ConnectionMode.CONNECTION_MODE_VPN,
        );

        // 2. User switches mode to Zapret -> SetSettings returns hotApplied: true
        // with new mode before async 15s rollback occurs.
        await tester.tap(find.text('Zapret'));
        await tester.pumpAndSettle();
        expect(
          container.read(settingsProvider).settings.defaultMode,
          pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
        );
        expect(
          tester.widget<HomeModeSwitcher>(find.byType(HomeModeSwitcher)).mode,
          pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
        );

        // 3. Async TR-14 -> TR-15 -> TR-05 rollback arrives with old VPN mode.
        client.triggerAsyncRollback();
        await tester.pumpAndSettle();

        expect(
          container.read(settingsProvider).settings.defaultMode,
          pb.ConnectionMode.CONNECTION_MODE_VPN,
        );
        expect(
          tester.widget<HomeModeSwitcher>(find.byType(HomeModeSwitcher)).mode,
          pb.ConnectionMode.CONNECTION_MODE_VPN,
        );
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Вернул прошлую настройку'), findsOneWidget);

        // 4. Disconnect to Idle and reconnect -> Connect must use rolled-back VPN mode.
        await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
        await tester.pumpAndSettle();
        expect(
          container.read(connectionProvider).status.state,
          pb.ConnectionState.CONNECTION_STATE_IDLE,
        );
        expect(
          tester.widget<HomeModeSwitcher>(find.byType(HomeModeSwitcher)).mode,
          pb.ConnectionMode.CONNECTION_MODE_VPN,
        );

        client.recordedConnectRequests.clear();
        await tester.tap(find.byKey(HomeScreen.primaryActionButtonKey));
        await tester.pumpAndSettle();
        expect(client.recordedConnectRequests, hasLength(1));
        expect(
          client.recordedConnectRequests.single.mode,
          pb.ConnectionMode.CONNECTION_MODE_VPN,
        );
      },
    );
  });
}
