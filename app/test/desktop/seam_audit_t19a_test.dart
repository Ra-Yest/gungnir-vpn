import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/autostart_registry.dart';
import 'package:gungnir_vpn/core/desktop/desktop_shell_coordinator.dart';
import 'package:gungnir_vpn/core/desktop/global_hotkey.dart';
import 'package:gungnir_vpn/core/desktop/toast_notifier.dart';
import 'package:gungnir_vpn/core/desktop/tray_controller.dart';
import 'package:gungnir_vpn/core/desktop/window_bounds_store.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:window_manager/window_manager.dart';

class _RecordingEngineClient implements EngineClient {
  _RecordingEngineClient(this._inner) {
    _sub = _inner.events.listen(_eventsController.add);
  }

  final SimEngineClient _inner;

  @override
  Future<pb.SetActiveSubscriptionResponse> setActiveSubscription(String id) =>
      _inner.setActiveSubscription(id);
  @override
  Future<pb.AddManualServerResponse> addManualServer(String uri,
          {String name = ''}) =>
      _inner.addManualServer(uri, name: name);
  @override
  Future<pb.DeleteManualServerResponse> deleteManualServer(String id) =>
      _inner.deleteManualServer(id);
  @override
  Future<pb.ExportSettingsBackupResponse> exportSettingsBackup(
          {bool includeSecrets = false}) =>
      _inner.exportSettingsBackup(includeSecrets: includeSecrets);
  @override
  Future<pb.ImportSettingsBackupResponse> importSettingsBackup(
          List<int> payload) =>
      _inner.importSettingsBackup(payload);
  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();
  late final StreamSubscription<pb.EngineEvent> _sub;

  final List<pb.ConnectRequest> connectRequests = <pb.ConnectRequest>[];
  final List<pb.SelectServerRequest> selectServerRequests =
      <pb.SelectServerRequest>[];
  int disconnectCalls = 0;
  int resetErrorCalls = 0;

  void emitState(
    pb.ConnectionState state, {
    String entryId = '',
    String outboundTag = '',
    pb.ReasonCode reason = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    pb.ConnectionMode mode = pb.ConnectionMode.CONNECTION_MODE_VPN,
    int seq = 1,
  }) {
    _eventsController.add(
      pb.EngineEvent(
        seq: Int64(seq),
        stateChanged: pb.StateChangedEvent(
          currentState: state,
          reasonCode: reason,
          status: pb.EngineStatus(
            state: state,
            mode: mode,
            activeEntryId: entryId,
            activeOutboundTag: outboundTag,
            reasonCode: reason,
          ),
        ),
      ),
    );
  }

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  @override
  Stream<pb.GetSnapshotResponse> get resyncSnapshots => _inner.resyncSnapshots;

  @override
  Future<pb.HelloResponse> hello(pb.HelloRequest request) =>
      _inner.hello(request);

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) =>
      _inner.getSnapshot(
        includeServers: includeServers,
        includeTimeline: includeTimeline,
      );

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) {
    connectRequests.add(request.deepCopy());
    return _inner.connect(request);
  }

  @override
  Future<pb.DisconnectResponse> disconnect() {
    disconnectCalls++;
    return _inner.disconnect();
  }

  @override
  Future<pb.ResetErrorResponse> resetError() {
    resetErrorCalls++;
    return _inner.resetError();
  }

  @override
  Future<pb.SubscribeEventsResponse> subscribeEvents({Int64? lastSeenSeq}) =>
      _inner.subscribeEvents(lastSeenSeq: lastSeenSeq);

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) =>
      _inner.addSubscription(request);

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) =>
      _inner.refreshSubscription(request);

  @override
  Future<pb.DeleteSubscriptionResponse> deleteSubscription(
    String subscriptionId,
  ) =>
      _inner.deleteSubscription(subscriptionId);

  @override
  Future<pb.ListServersResponse> listServers(pb.ListServersRequest request) =>
      _inner.listServers(request);

  @override
  Future<pb.SelectServerResponse> selectServer(
    pb.SelectServerRequest request,
  ) {
    selectServerRequests.add(request.deepCopy());
    return _inner.selectServer(request);
  }

  @override
  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  ) =>
      _inner.toggleFavorite(request);

  @override
  Future<pb.PingServersResponse> pingServers(pb.PingServersRequest request) =>
      _inner.pingServers(request);

  @override
  Future<pb.CancelPingResponse> cancelPing(String operationId) =>
      _inner.cancelPing(operationId);

  @override
  Future<pb.GetSettingsResponse> getSettings() => _inner.getSettings();

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) =>
      _inner.setSettings(settings);

  @override
  Future<pb.ResetHwidResponse> resetHwid(pb.ResetHwidRequest request) =>
      _inner.resetHwid(request);

  @override
  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request) =>
      _inner.testRoute(request);

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() =>
      _inner.getZapretStatus();

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) =>
      _inner.setZapretConfig(request);

  @override
  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  }) =>
      _inner.installOrUpdateZapret(force: force);

  @override
  Future<pb.RollbackZapretResponse> rollbackZapret() => _inner.rollbackZapret();

  @override
  Future<pb.ReadZapretUserListResponse> readZapretUserList() =>
      _inner.readZapretUserList();

  @override
  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  ) =>
      _inner.writeZapretUserList(lines);

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() =>
      _inner.startZapretAutoProbe();

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) =>
      _inner.cancelStepOperation(operationId);

  @override
  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() =>
      _inner.clearDiscordCache();

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() =>
      _inner.startDiagnostics();

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) =>
      _inner.getTimeline(limit: limit, beforeId: beforeId);

  @override
  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true}) =>
      _inner.resetNetwork(confirmed: confirmed);

  @override
  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  }) =>
      _inner.exportDiagnostics(includeLogs: includeLogs);

  @override
  Future<pb.CheckUpdateResponse> checkUpdate(
          {bool includePrerelease = false}) =>
      _inner.checkUpdate(includePrerelease: includePrerelease);

  @override
  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  }) =>
      _inner.downloadUpdate(includePrerelease: includePrerelease);

  @override
  Future<void> restartDaemon() => _inner.restartDaemon();

  @override
  Future<void> dispose() async {
    await _sub.cancel();
    await _eventsController.close();
    await _inner.dispose();
  }
}

class _RecordedToast {
  const _RecordedToast({required this.title, required this.body});
  final String title;
  final String body;
}

class _FakeToastAdapter implements ToastPlatformAdapter {
  final List<_RecordedToast> sent = <_RecordedToast>[];

  @override
  Future<void> setup({required String appName}) async {}

  @override
  Future<void> show({
    required String title,
    required String body,
    String? identifier,
  }) async {
    sent.add(_RecordedToast(title: title, body: body));
  }
}

class _StubWindowAdapter implements WindowPlatformAdapter {
  @override
  void addListener(WindowListener listener) {}
  @override
  void removeListener(WindowListener listener) {}
  @override
  Future<void> ensureInitialized() async {}
  @override
  Future<void> waitUntilReadyToShow(
    WindowOptions options,
    FutureOr<void> Function() callback,
  ) async {
    await callback();
  }

  @override
  Future<void> setPreventClose(bool preventClose) async {}
  @override
  Future<Rect> getBounds() async => const Rect.fromLTWH(0, 0, 420, 760);
  @override
  Future<void> setBounds(Rect? bounds, {Offset? position, Size? size}) async {}
  @override
  Future<bool> isVisible() async => true;
  @override
  Future<bool> isMinimized() async => false;
  @override
  Future<bool> isMaximized() async => false;
  @override
  Future<void> show() async {}
  @override
  Future<void> focus() async {}
  @override
  Future<void> hide() async {}
  @override
  Future<void> setMinimumSize(Size size) async {}
  @override
  Future<void> setMaximumSize(Size size) async {}
  @override
  Future<void> setResizable(bool resizable) async {}
  @override
  Future<void> setAlwaysOnTop(bool alwaysOnTop) async {}
  @override
  Future<void> setSkipTaskbar(bool skipTaskbar) async {}
  @override
  Future<void> setAsFrameless() async {}
  @override
  Future<void> setTitleBarStyle(TitleBarStyle style) async {}
  @override
  Future<void> unmaximize() async {}
  @override
  Future<void> restore() async {}
  @override
  Future<void> center() async {}
  @override
  double getDevicePixelRatio() => 1.0;
  @override
  Rect? getPrimaryWorkArea() => const Rect.fromLTWH(0, 0, 1920, 1040);
  @override
  Future<void> destroy() async {}
}

class _RecordingTrayAdapter implements TrayPlatformAdapter {
  final List<String> iconHistory = <String>[];
  final List<String> tooltipHistory = <String>[];
  final List<Menu> menuHistory = <Menu>[];

  @override
  void addListener(TrayListener listener) {}
  @override
  void removeListener(TrayListener listener) {}
  @override
  Future<void> setIcon(String iconPath) async => iconHistory.add(iconPath);
  @override
  Future<void> setToolTip(String toolTip) async => tooltipHistory.add(toolTip);
  @override
  Future<void> setContextMenu(Menu menu) async => menuHistory.add(menu);
  @override
  Future<void> popUpContextMenu() async {}
  @override
  Future<void> destroy() async {}
}

class _StubHotkeyBackend implements HotkeyBackend {
  VoidCallback? callback;

  @override
  Future<bool> register(ParsedHotkey hotkey, VoidCallback onPressed) async {
    callback = onPressed;
    return true;
  }

  @override
  Future<void> unregister() async {}

  @override
  Future<void> dispose() async {}
}

class _StubAutostartBackend implements AutostartRegistryBackend {
  @override
  Future<String?> readValue() async => null;
  @override
  Future<void> writeValue(String command) async {}
  @override
  Future<void> deleteValue() async {}
}

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

ReasonsRepository _loadSyncReasonsRepo() {
  final File file = _resolveRepoFile('api/gen/l10n/reasons.ru.json');
  return ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
}

Future<
    ({
      DesktopShellCoordinator coordinator,
      ProviderContainer container,
      _RecordingEngineClient engine,
      _RecordingTrayAdapter trayAdapter,
      _FakeToastAdapter toastAdapter,
      _StubHotkeyBackend hotkeyBackend,
    })> _createHarness({
  DateTime Function()? clock,
  SimScenario scenario = SimScenario.happyPath,
}) async {
  final Directory tmpDir =
      await Directory.systemTemp.createTemp('gungnir_t19a_');
  addTearDown(() => tmpDir.delete(recursive: true));
  final File boundsFile =
      File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

  final ReasonsRepository reasonsRepo = _loadSyncReasonsRepo();
  final SimEngineClient innerSim = SimEngineClient(scenario: scenario);
  final _RecordingEngineClient engine = _RecordingEngineClient(innerSim);
  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(engine),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
  );
  addTearDown(container.dispose);

  final _StubWindowAdapter windowAdapter = _StubWindowAdapter();
  final _RecordingTrayAdapter trayAdapter = _RecordingTrayAdapter();
  final _StubHotkeyBackend hotkeyBackend = _StubHotkeyBackend();
  final _StubAutostartBackend autostartBackend = _StubAutostartBackend();
  final _FakeToastAdapter toastAdapter = _FakeToastAdapter();

  final DesktopShellCoordinator coordinator = DesktopShellCoordinator(
    container: container,
    l10n: lookupAppLocalizations(const Locale('ru')),
    windowAdapter: windowAdapter,
    boundsStore: WindowBoundsStore(file: boundsFile),
    trayAdapter: trayAdapter,
    hotkeyBackend: hotkeyBackend,
    autostartBackend: autostartBackend,
    toastAdapter: toastAdapter,
    clock: clock,
    executablePath: r'C:\Program Files\Gungnir\gungnir_vpn.exe',
  );
  addTearDown(coordinator.dispose);

  await coordinator.initialize();
  await coordinator.onEngineConnected();
  await Future<void>.delayed(Duration.zero);

  return (
    coordinator: coordinator,
    container: container,
    engine: engine,
    trayAdapter: trayAdapter,
    toastAdapter: toastAdapter,
    hotkeyBackend: hotkeyBackend,
  );
}

void main() {
  final AppLocalizations l10n = lookupAppLocalizations(const Locale('ru'));

  group('T-19a Seam 1: canonical auto-switch toast detection', () {
    test(
        'canonical entry failover fires toast strictly on CONNECTED_VERIFIED with node B',
        () async {
      final harness = await _createHarness();
      int seq = 10;

      // Initial verified connection on node A
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);

      // Canonical failover: DEGRADED -> QUARANTINE -> FAILOVER -> STARTING(B) -> CONNECTED_UNVERIFIED(B)
      for (final (pb.ConnectionState st, String entry, String tag)
          in <(pb.ConnectionState, String, String)>[
        (
          pb.ConnectionState.CONNECTION_STATE_DEGRADED,
          'entry-de-01',
          'proxy-de-1',
        ),
        (
          pb.ConnectionState.CONNECTION_STATE_QUARANTINE,
          'entry-de-01',
          'proxy-de-1',
        ),
        (
          pb.ConnectionState.CONNECTION_STATE_FAILOVER,
          'entry-de-01',
          'proxy-de-1',
        ),
        (
          pb.ConnectionState.CONNECTION_STATE_STARTING,
          'entry-fi-02',
          'proxy-fi-1',
        ),
        (
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
          'entry-fi-02',
          'proxy-fi-1',
        ),
      ]) {
        harness.engine.emitState(
          st,
          entryId: entry,
          outboundTag: tag,
          seq: ++seq,
        );
        await Future<void>.delayed(Duration.zero);
        expect(
          harness.toastAdapter.sent,
          isEmpty,
          reason: 'Must not fire toast on intermediate state ${st.name}',
        );
      }

      // CONNECTED_VERIFIED (B) fires the toast once
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(harness.toastAdapter.sent.length, 1);
      expect(
          harness.toastAdapter.sent.single.title, l10n.toastNodeSwitchedTitle);
      expect(harness.toastAdapter.sent.single.body, contains('FI Helsinki #2'));
    });

    test(
        'failNodeSwitch does not fire toast or start 5-minute cooldown; subsequent real failover fires toast',
        () async {
      DateTime fakeNow = DateTime.utc(2026, 11, 29, 12, 0, 0);
      final harness = await _createHarness(clock: () => fakeNow);
      int seq = 10;

      // Connected verified on A
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);

      // failNodeSwitch: SWITCHING -> CONNECTED_UNVERIFIED (A) -> DEGRADED
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_SWITCHING,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);

      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);

      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_DEGRADED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);

      // Advance only 10 seconds (inside 5-minute cooldown if it had started)
      fakeNow = fakeNow.add(const Duration(seconds: 10));

      // Real failover to B succeeds and MUST show toast
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_QUARANTINE,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_FAILOVER,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_STARTING,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);

      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(harness.toastAdapter.sent.length, 1);
      expect(harness.toastAdapter.sent.single.body, contains('FI Helsinki #2'));
    });

    test(
        'NetChanged on same node does not fire toast and resets _sawAutoSwitchPhase',
        () async {
      final harness = await _createHarness();
      int seq = 10;

      // Connected verified on A
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);

      // NetChanged without node change: SWITCHING -> VERIFYING -> CONNECTED_VERIFIED (A)
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_SWITCHING,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_VERIFYING,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);

      // Verify _sawAutoSwitchPhase was cleared: a subsequent non-switch
      // APPLYING -> VERIFYING -> CONNECTED_VERIFIED must NOT emit a stale toast.
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_APPLYING,
        entryId: 'entry-de-01',
        outboundTag: 'proxy-de-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_VERIFYING,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'entry-fi-02',
        outboundTag: 'proxy-fi-1',
        seq: ++seq,
      );
      await Future<void>.delayed(Duration.zero);
      expect(harness.toastAdapter.sent, isEmpty);
    });

    test(
        'resets _sawAutoSwitchPhase and _lastVerifiedNode on IDLE, STOPPING, ATTENTION, and FAULT',
        () async {
      final harness = await _createHarness();
      int seq = 10;

      for (final pb.ConnectionState resetState in <pb.ConnectionState>[
        pb.ConnectionState.CONNECTION_STATE_IDLE,
        pb.ConnectionState.CONNECTION_STATE_STOPPING,
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        pb.ConnectionState.CONNECTION_STATE_FAULT,
      ]) {
        // Verified on A -> enter DEGRADED/SWITCHING -> hit resetState
        harness.engine.emitState(
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          entryId: 'entry-de-01',
          outboundTag: 'proxy-de-1',
          seq: ++seq,
        );
        await Future<void>.delayed(Duration.zero);
        harness.engine.emitState(
          pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          entryId: 'entry-de-01',
          outboundTag: 'proxy-de-1',
          seq: ++seq,
        );
        await Future<void>.delayed(Duration.zero);
        harness.engine.emitState(
          resetState,
          entryId: 'entry-de-01',
          outboundTag: 'proxy-de-1',
          reason: resetState == pb.ConnectionState.CONNECTION_STATE_ATTENTION
              ? pb.ReasonCode.REASON_CODE_SUB_EXPIRED
              : pb.ReasonCode.REASON_CODE_UNSPECIFIED,
          seq: ++seq,
        );
        await Future<void>.delayed(Duration.zero);

        // Next fresh connection on B must NOT fire an auto-switch toast
        harness.engine.emitState(
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          entryId: 'entry-fi-02',
          outboundTag: 'proxy-fi-1',
          seq: ++seq,
        );
        await Future<void>.delayed(Duration.zero);
        expect(
          harness.toastAdapter.sent,
          isEmpty,
          reason: 'Reset on ${resetState.name} must clear auto-switch state',
        );
      }
    });
  });

  group('T-19a Seam 2: tray Auto item without SERVER_CLASS_POOL', () {
    test(
        'clicking Auto when pool == null and IDLE triggers TR-02 connect without empty SelectServerRequest',
        () async {
      final harness = await _createHarness();

      final List<pb.ServerSummary> singleServers = <pb.ServerSummary>[
        pb.ServerSummary(
          entryId: 'single-1',
          remarks: 'FI Helsinki #1',
          countryCode: 'FI',
          serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
          latencyMs: 45,
        ),
        pb.ServerSummary(
          entryId: 'single-2',
          remarks: 'DE Frankfurt #2',
          countryCode: 'DE',
          serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
          latencyMs: 55,
        ),
      ];

      harness.container
          .read(serversProvider.notifier)
          .applyServerList(singleServers, activeEntryId: 'single-1');
      await Future<void>.delayed(Duration.zero);

      final Menu idleMenu = harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem autoItem = idleMenu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem(TrayController.keyServerAuto)!;
      expect(autoItem.disabled, isFalse);
      expect(autoItem.onClick, isNotNull);

      autoItem.onClick!(autoItem);
      await Future<void>.delayed(const Duration(milliseconds: 20));

      expect(harness.engine.selectServerRequests, isEmpty);
      expect(harness.engine.connectRequests.length, 1);
      expect(harness.engine.connectRequests.single.entryId, '');
    });

    test(
        'clicking Auto when pool == null and ATTENTION resets error and connects without empty SelectServerRequest',
        () async {
      final harness = await _createHarness(scenario: SimScenario.hwidLimit);

      final List<pb.ServerSummary> singleServers = <pb.ServerSummary>[
        pb.ServerSummary(
          entryId: 'single-1',
          remarks: 'FI Helsinki #1',
          countryCode: 'FI',
          serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
        ),
      ];
      harness.container
          .read(serversProvider.notifier)
          .applyServerList(singleServers);
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        reason: pb.ReasonCode.REASON_CODE_HWID_LIMIT,
        seq: 20,
      );
      await Future<void>.delayed(Duration.zero);

      final Menu attentionMenu =
          harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem autoItem = attentionMenu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem(TrayController.keyServerAuto)!;
      expect(autoItem.disabled, isFalse);

      autoItem.onClick!(autoItem);
      await Future<void>.delayed(const Duration(milliseconds: 20));

      expect(harness.engine.selectServerRequests, isEmpty);
      expect(harness.engine.resetErrorCalls, 1);
      expect(harness.engine.connectRequests.length, 1);
      expect(harness.engine.connectRequests.single.entryId, '');
    });

    test(
        'Auto item is disabled when pool == null and already active or no servers exist',
        () async {
      final harness = await _createHarness();

      final List<pb.ServerSummary> singleServers = <pb.ServerSummary>[
        pb.ServerSummary(
          entryId: 'single-1',
          remarks: 'FI Helsinki #1',
          countryCode: 'FI',
          serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
        ),
      ];
      harness.container
          .read(serversProvider.notifier)
          .applyServerList(singleServers, activeEntryId: 'single-1');
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        entryId: 'single-1',
        outboundTag: 'proxy-fi-1',
        seq: 30,
      );
      await Future<void>.delayed(Duration.zero);

      final Menu activeMenu = harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem activeAuto = activeMenu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem(TrayController.keyServerAuto)!;
      expect(activeAuto.disabled, isTrue);
      expect(activeAuto.onClick, isNull);

      // No servers in IDLE
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_IDLE,
        seq: 31,
      );
      harness.container
          .read(serversProvider.notifier)
          .applyServerList(const <pb.ServerSummary>[]);
      await Future<void>.delayed(Duration.zero);

      final Menu emptyMenu = harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem emptyAuto = emptyMenu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem(TrayController.keyServerAuto)!;
      expect(emptyAuto.disabled, isTrue);
      expect(emptyAuto.onClick, isNull);
      expect(harness.engine.selectServerRequests, isEmpty);
    });

    test(
        'clicking Auto when pool != null sends SelectServerRequest with pool.entryId',
        () async {
      final harness = await _createHarness();

      final Menu menu = harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem poolAuto = menu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem('server:entry-de-01')!;
      expect(poolAuto.disabled, isFalse);

      poolAuto.onClick!(poolAuto);
      await Future<void>.delayed(const Duration(milliseconds: 20));

      expect(harness.engine.selectServerRequests.length, 1);
      expect(harness.engine.selectServerRequests.single.entryId, 'entry-de-01');
    });

    test(
        'TrayController calls onConnect instead of onSelectServer("") when pool == null and IDLE',
        () async {
      final List<String> selectedIds = <String>[];
      int connectCalls = 0;
      final TrayController controller = TrayController(
        adapter: _RecordingTrayAdapter(),
        l10n: l10n,
        onToggleWindow: () async {},
        onShowWindow: () async {},
        onConnect: () async => connectCalls++,
        onDisconnect: () async {},
        onSelectServer: (String id) async => selectedIds.add(id),
        onSelectMode: (pb.ConnectionMode _) async {},
        onExitUi: () async {},
      );
      addTearDown(controller.dispose);

      await controller.initialize(
        status:
            pb.EngineStatus(state: pb.ConnectionState.CONNECTION_STATE_IDLE),
        speed: pb.SpeedEvent(),
        servers: <pb.ServerSummary>[
          pb.ServerSummary(
            entryId: 'single-1',
            remarks: 'Single Node',
            serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
          ),
        ],
        currentMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
      );

      final MenuItem autoItem = controller.lastBuiltMenu!
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .getMenuItem(TrayController.keyServerAuto)!;
      expect(autoItem.disabled, isFalse);
      autoItem.onClick!(autoItem);
      await Future<void>.delayed(Duration.zero);

      expect(selectedIds, isEmpty);
      expect(connectCalls, 1);
    });
  });

  group('T-19a Seam 3: tray tooltip for CONNECTION_STATE_ATTENTION', () {
    test(
        'uses localized title from reasons.ru.json instead of statusFault for SUB_EXPIRED and HWID_LIMIT',
        () async {
      final harness = await _createHarness();
      final ReasonsRepository repo = _loadSyncReasonsRepo();

      // SUB_EXPIRED
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        reason: pb.ReasonCode.REASON_CODE_SUB_EXPIRED,
        seq: 40,
      );
      await Future<void>.delayed(Duration.zero);

      final String subExpiredTitle =
          repo.resolve(pb.ReasonCode.REASON_CODE_SUB_EXPIRED).title;
      expect(
          harness.trayAdapter.tooltipHistory.last, contains(subExpiredTitle));
      expect(
        harness.trayAdapter.tooltipHistory.last,
        isNot(contains(l10n.statusFault)),
      );

      // HWID_LIMIT
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        reason: pb.ReasonCode.REASON_CODE_HWID_LIMIT,
        seq: 41,
      );
      await Future<void>.delayed(Duration.zero);

      final String hwidLimitTitle =
          repo.resolve(pb.ReasonCode.REASON_CODE_HWID_LIMIT).title;
      expect(harness.trayAdapter.tooltipHistory.last, contains(hwidLimitTitle));
      expect(
        harness.trayAdapter.tooltipHistory.last,
        isNot(contains(l10n.statusFault)),
      );

      // FAULT still renders l10n.statusFault
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_FAULT,
        reason: pb.ReasonCode.REASON_CODE_CORE_CRASH,
        seq: 42,
      );
      await Future<void>.delayed(Duration.zero);
      expect(
          harness.trayAdapter.tooltipHistory.last, contains(l10n.statusFault));
    });

    test('updates tray tooltip once reasonsCatalogProvider finishes async load',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_t19a_async_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final ReasonsRepository repo = ReasonsRepository();
      final Completer<ReasonsRepository> catalogCompleter =
          Completer<ReasonsRepository>();
      final _RecordingEngineClient engine =
          _RecordingEngineClient(SimEngineClient());
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(engine),
          reasonsRepositoryProvider.overrideWithValue(repo),
          reasonsCatalogProvider
              .overrideWith((Ref ref) => catalogCompleter.future),
        ],
      );
      addTearDown(container.dispose);

      final _RecordingTrayAdapter trayAdapter = _RecordingTrayAdapter();
      final DesktopShellCoordinator coordinator = DesktopShellCoordinator(
        container: container,
        l10n: l10n,
        windowAdapter: _StubWindowAdapter(),
        boundsStore: WindowBoundsStore(file: boundsFile),
        trayAdapter: trayAdapter,
        hotkeyBackend: _StubHotkeyBackend(),
        autostartBackend: _StubAutostartBackend(),
        toastAdapter: _FakeToastAdapter(),
      );
      addTearDown(coordinator.dispose);

      await coordinator.initialize();
      engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_ATTENTION,
        reason: pb.ReasonCode.REASON_CODE_SUB_EXPIRED,
        seq: 1,
      );
      await Future<void>.delayed(Duration.zero);

      // Before async catalog completes, falls back safely to statusFault
      expect(trayAdapter.tooltipHistory.last, contains(l10n.statusFault));

      // Complete async catalog load -> tray tooltip refreshes to reasons.ru.json title
      final File reasonsFile = _resolveRepoFile('api/gen/l10n/reasons.ru.json');
      repo.loadFromJsonString(reasonsFile.readAsStringSync());
      catalogCompleter.complete(repo);
      await Future<void>.delayed(const Duration(milliseconds: 20));

      final String expectedTitle =
          repo.resolve(pb.ReasonCode.REASON_CODE_SUB_EXPIRED).title;
      expect(trayAdapter.tooltipHistory.last, contains(expectedTitle));
    });
  });

  group('T-19a Seam 4: CONNECTION_STATE_STOPPING in tray and hotkey', () {
    test(
        'isConnectionActiveForTray returns false, tray button is disabled, and hotkey is a no-op during STOPPING',
        () async {
      expect(
        isConnectionActiveForTray(pb.ConnectionState.CONNECTION_STATE_STOPPING),
        isFalse,
      );

      final harness = await _createHarness();
      harness.engine.emitState(
        pb.ConnectionState.CONNECTION_STATE_STOPPING,
        entryId: 'entry-de-01',
        seq: 50,
      );
      await Future<void>.delayed(Duration.zero);

      final Menu stoppingMenu =
          harness.coordinator.trayController.lastBuiltMenu!;
      final MenuItem toggleItem =
          stoppingMenu.getMenuItem(TrayController.keyToggleConnection)!;
      expect(toggleItem.disabled, isTrue);
      expect(toggleItem.onClick, isNull);

      // Global hotkey in STOPPING must not call connect() or disconnect()
      harness.hotkeyBackend.callback?.call();
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(harness.engine.connectRequests, isEmpty);
      expect(harness.engine.disconnectCalls, 0);
    });
  });
}
