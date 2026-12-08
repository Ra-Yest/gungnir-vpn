import 'dart:async';
import 'dart:convert';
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
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:window_manager/window_manager.dart';

class _TestEventEngineClient implements EngineClient {
  _TestEventEngineClient(this._inner) {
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

  void emitEvent(pb.EngineEvent event) => _eventsController.add(event);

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
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) =>
      _inner.connect(request);

  @override
  Future<pb.DisconnectResponse> disconnect() => _inner.disconnect();

  @override
  Future<pb.ResetErrorResponse> resetError() => _inner.resetError();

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
          pb.SelectServerRequest request) =>
      _inner.selectServer(request);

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

class _SentToast {
  const _SentToast({required this.title, required this.body});
  final String title;
  final String body;
}

class _FakeToastAdapter implements ToastPlatformAdapter {
  bool setupCalled = false;
  final List<_SentToast> sent = <_SentToast>[];

  @override
  Future<void> setup({required String appName}) async {
    setupCalled = true;
  }

  @override
  Future<void> show({
    required String title,
    required String body,
    String? identifier,
  }) async {
    sent.add(_SentToast(title: title, body: body));
  }
}

class _StubWindowAdapter implements WindowPlatformAdapter {
  bool visible = true;
  int hideCalls = 0;
  final List<WindowListener> listeners = <WindowListener>[];

  @override
  void addListener(WindowListener listener) => listeners.add(listener);

  @override
  void removeListener(WindowListener listener) => listeners.remove(listener);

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
  Future<bool> isVisible() async => visible;

  @override
  Future<bool> isMinimized() async => false;

  @override
  Future<bool> isMaximized() async => false;

  @override
  Future<void> show() async {
    visible = true;
  }

  @override
  Future<void> focus() async {}

  @override
  Future<void> hide() async {
    visible = false;
    hideCalls++;
  }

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

class _StubTrayAdapter implements TrayPlatformAdapter {
  final List<String> iconHistory = <String>[];
  @override
  void addListener(TrayListener listener) {}
  @override
  void removeListener(TrayListener listener) {}
  @override
  Future<void> setIcon(String iconPath) async => iconHistory.add(iconPath);
  @override
  Future<void> setToolTip(String toolTip) async {}
  @override
  Future<void> setContextMenu(Menu menu) async {}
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
  String? value;
  @override
  Future<String?> readValue() async => value;
  @override
  Future<void> writeValue(String command) async => value = command;
  @override
  Future<void> deleteValue() async => value = null;
}

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

void main() {
  final AppLocalizations l10n = lookupAppLocalizations(const Locale('ru'));

  group('DesktopToastNotifier throttling & C-SUB-EXPIRY-VAL', () {
    test('throttles auto-switch toast to <= 1 per 5 minutes', () async {
      DateTime fakeNow = DateTime.utc(2026, 11, 29, 12, 0, 0);
      final _FakeToastAdapter adapter = _FakeToastAdapter();
      final DesktopToastNotifier notifier = DesktopToastNotifier(
        adapter: adapter,
        l10n: l10n,
        clock: () => fakeNow,
      );
      await notifier.initialize();
      expect(adapter.setupCalled, isTrue);

      // Empty label ignored
      expect(await notifier.notifyAutoSwitch('   '), isFalse);

      // t = 0:00 -> fires
      expect(await notifier.notifyAutoSwitch('🇩🇪 Germany #1'), isTrue);
      expect(adapter.sent.length, 1);
      expect(adapter.sent.single.title, l10n.toastNodeSwitchedTitle);
      expect(adapter.sent.single.body, contains('Germany #1'));

      // t = 4:59 -> throttled
      fakeNow = fakeNow.add(const Duration(minutes: 4, seconds: 59));
      expect(await notifier.notifyAutoSwitch('🇫🇮 Finland #2'), isFalse);
      expect(adapter.sent.length, 1);

      // t = 5:00 -> fires
      fakeNow = fakeNow.add(const Duration(seconds: 1));
      expect(await notifier.notifyAutoSwitch('🇫🇮 Finland #2'), isTrue);
      expect(adapter.sent.length, 2);
      expect(adapter.sent.last.body, contains('Finland #2'));
    });

    test(
        'honors C-SUB-EXPIRY-VAL for <24h, boundary expiry, 3d, and total=0 unlimited',
        () async {
      final File fixtureFile = _resolveRepoFile(
        'testdata/contracts/sub_expiry_and_persistence.json',
      );
      final Map<String, dynamic> fixture =
          jsonDecode(fixtureFile.readAsStringSync()) as Map<String, dynamic>;
      final List<dynamic> cases = (fixture['expiry_value_contract']
          as Map<String, dynamic>)['cases'] as List<dynamic>;

      final _FakeToastAdapter adapter = _FakeToastAdapter();
      final DesktopToastNotifier notifier = DesktopToastNotifier(
        adapter: adapter,
        l10n: l10n,
      );
      await notifier.initialize();

      // Case 1: <24h remaining (11h) — MUST NOT fire an "expired" toast,
      // fires the <1d expiring warning toast instead.
      final Map<String, dynamic> sub24h = cases[0] as Map<String, dynamic>;
      await notifier.evaluateSubscription(
        pb.SubscriptionInfo(
          id: 'sub-24h',
          uploadBytes: Int64(1073741824),
          downloadBytes: Int64(4294967296),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1795647600),
          serverNowUnix: Int64(sub24h['server_now_unix'] as int),
          isExpired:
              true, // Wrong upstream flag overridden by server timestamps
        ),
      );
      expect(adapter.sent.length, 1);
      expect(adapter.sent.single.title, l10n.toastSubExpiringTitle);
      expect(adapter.sent.single.body, l10n.toastSubExpiringLessThanDayBody);
      expect(adapter.sent.single.body, isNot(contains('закончилась')));

      // Repeat call deduplicated
      await notifier.evaluateSubscription(
        pb.SubscriptionInfo(
          id: 'sub-24h',
          uploadBytes: Int64(1073741824),
          downloadBytes: Int64(4294967296),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1795647600),
          serverNowUnix: Int64(sub24h['server_now_unix'] as int),
        ),
      );
      expect(adapter.sent.length, 1);

      // Case 2: exactly at expiry boundary -> no expiring-soon warning toast
      final Map<String, dynamic> atBoundary = cases[1] as Map<String, dynamic>;
      await notifier.evaluateSubscription(
        pb.SubscriptionInfo(
          id: 'sub-boundary',
          uploadBytes: Int64.ZERO,
          downloadBytes: Int64(1048576),
          totalBytes: Int64(10737418240),
          expireUnix: Int64(1795608000),
          serverNowUnix: Int64(atBoundary['server_now_unix'] as int),
        ),
      );
      expect(adapter.sent.length, 1);

      // Case 3: unlimited traffic (total == 0) -> NEVER fires 90% quota toast
      final Map<String, dynamic> unlim = cases[2] as Map<String, dynamic>;
      await notifier.evaluateSubscription(
        pb.SubscriptionInfo(
          id: 'sub-unlim',
          uploadBytes: Int64(5368709120),
          downloadBytes: Int64(21474836480),
          totalBytes: Int64.ZERO,
          expireUnix: Int64(1798200000),
          serverNowUnix: Int64(unlim['server_now_unix'] as int),
          isQuotaExceeded: true,
        ),
      );
      expect(adapter.sent.length, 1);

      // 3 days left + 92% quota -> fires 3d expiry toast + 90% quota toast
      const int serverNow = 1795608000;
      await notifier.evaluateSubscription(
        pb.SubscriptionInfo(
          id: 'sub-3d-92pct',
          uploadBytes: Int64(920),
          downloadBytes: Int64(0),
          totalBytes: Int64(1000),
          expireUnix: Int64(serverNow + 3 * 86400),
          serverNowUnix: Int64(serverNow),
        ),
      );
      expect(adapter.sent.length, 3);
      expect(adapter.sent[1].title, l10n.toastSubExpiringTitle);
      expect(adapter.sent[1].body, l10n.toastSubExpiringDaysBody(3));
      expect(adapter.sent[2].title, l10n.toastQuota90Title(92));
    });

    test('emits update ready toast once per version', () async {
      final _FakeToastAdapter adapter = _FakeToastAdapter();
      final DesktopToastNotifier notifier = DesktopToastNotifier(
        adapter: adapter,
        l10n: l10n,
      );
      await notifier.initialize();

      expect(
        await notifier.notifyUpdateAvailable(
          pb.CheckUpdateResponse(
              updateAvailable: false, latestVersion: '1.1.0'),
        ),
        isFalse,
      );
      expect(
        await notifier.notifyUpdateAvailable(
          pb.CheckUpdateResponse(updateAvailable: true, latestVersion: '1.1.0'),
        ),
        isTrue,
      );
      expect(
        await notifier.notifyUpdateAvailable(
          pb.CheckUpdateResponse(updateAvailable: true, latestVersion: '1.1.0'),
        ),
        isFalse,
      );
      expect(adapter.sent.length, 1);
      expect(adapter.sent.single.title, l10n.toastUpdateReadyTitle);
      expect(adapter.sent.single.body, contains('1.1.0'));
    });
  });

  group('DesktopShellCoordinator end-to-end with SimEngineClient', () {
    test(
        'wires tray, window close-to-tray keeping VPN alive, hotkey toggle, and auto-switch toast',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_dc_');
      addTearDown(() async {
        if (tmpDir.existsSync()) {
          await tmpDir.delete(recursive: true);
        }
      });
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final SimEngineClient innerSim = SimEngineClient();
      final _TestEventEngineClient sim = _TestEventEngineClient(innerSim);
      addTearDown(sim.dispose);
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      final _StubWindowAdapter windowAdapter = _StubWindowAdapter();
      final _StubTrayAdapter trayAdapter = _StubTrayAdapter();
      final _StubHotkeyBackend hotkeyBackend = _StubHotkeyBackend();
      final _StubAutostartBackend autostartBackend = _StubAutostartBackend();
      final _FakeToastAdapter toastAdapter = _FakeToastAdapter();

      final DesktopShellCoordinator coordinator = DesktopShellCoordinator(
        container: container,
        l10n: l10n,
        windowAdapter: windowAdapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        trayAdapter: trayAdapter,
        hotkeyBackend: hotkeyBackend,
        autostartBackend: autostartBackend,
        toastAdapter: toastAdapter,
        executablePath: r'C:\Program Files\Gungnir\gungnir_vpn.exe',
      );
      addTearDown(coordinator.dispose);

      await coordinator.initialize();
      await coordinator.onEngineConnected();

      // Hotkey Ctrl+Alt+V triggers Connect when Idle
      hotkeyBackend.callback?.call();
      await pumpEventQueue();
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      );
      expect(trayAdapter.iconHistory.last, TrayIconColor.green.assetPath);
      // Manual connect from Idle must NOT emit an auto-switch toast
      expect(toastAdapter.sent, isEmpty);

      // Closing the window hides UI to tray while VPN stays ConnectedVerified
      coordinator.windowController.onWindowClose();
      await coordinator.windowController.waitForIdle();
      await pumpEventQueue();
      expect(windowAdapter.hideCalls, 1);
      expect(windowAdapter.visible, isFalse);
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      );

      // Simulated Watchdog auto-switch emits yellow -> green and auto-switch toast
      sim.emitEvent(
        pb.EngineEvent(
          seq: Int64(100),
          stateChanged: pb.StateChangedEvent(
            previousState:
                pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            currentState: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
              activeEntryId: 'entry-de-01',
            ),
          ),
        ),
      );
      await pumpEventQueue();
      expect(trayAdapter.iconHistory.last, TrayIconColor.yellow.assetPath);

      sim.emitEvent(
        pb.EngineEvent(
          seq: Int64(101),
          stateChanged: pb.StateChangedEvent(
            previousState: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
            currentState:
                pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            status: pb.EngineStatus(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              activeEntryId: 'entry-fi-02',
              activeOutboundTag: 'proxy-fi-1',
            ),
          ),
        ),
      );
      await pumpEventQueue();
      expect(trayAdapter.iconHistory.last, TrayIconColor.green.assetPath);
      expect(toastAdapter.sent.length, 1);
      expect(toastAdapter.sent.single.title, l10n.toastNodeSwitchedTitle);

      // Hotkey Ctrl+Alt+V triggers Disconnect when active
      hotkeyBackend.callback?.call();
      await pumpEventQueue();
      expect(
        container.read(connectionProvider).status.state,
        pb.ConnectionState.CONNECTION_STATE_IDLE,
      );
      expect(trayAdapter.iconHistory.last, TrayIconColor.grey.assetPath);
    });
  });
}
