import 'dart:async';
import 'dart:io';
import 'dart:ui';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../data/engine_client/engine_client.dart';
import '../../data/engine_client/pipe_engine_client.dart';
import '../../data/reasons/reasons_repository.dart';
import '../../domain/reason_entry.dart';
import '../../l10n/app_localizations.dart';
import '../../state/providers.dart';
import '../../ui/screens/home/home_status_matrix.dart';
import 'app_lifecycle_bridge.dart';
import 'autostart_registry.dart';
import 'global_hotkey.dart';
import 'system_proxy_lifecycle.dart';
import 'toast_notifier.dart';
import 'tray_controller.dart';
import 'window_bounds_store.dart';

/// Coordinates all Windows desktop shell integrations (`window_manager`,
/// `tray_manager`, global hotkey, HKCU autostart, and rate-limited toasts)
/// against the Riverpod [ProviderContainer].
class DesktopShellCoordinator {
  DesktopShellCoordinator({
    required this.container,
    this.proxy,
    AppLocalizations? l10n,
    WindowPlatformAdapter? windowAdapter,
    WindowBoundsStore? boundsStore,
    TrayPlatformAdapter? trayAdapter,
    HotkeyBackend? hotkeyBackend,
    AutostartRegistryBackend? autostartBackend,
    ToastPlatformAdapter? toastAdapter,
    AppLifecycleAdapter? lifecycleAdapter,
    DateTime Function()? clock,
    String? executablePath,
    Future<void> Function()? onExitUi,
  }) : _l10n = l10n ?? lookupAppLocalizations(const Locale('ru')),
       _executablePath = executablePath {
    _autostart = AutostartHelper(backend: autostartBackend);
    _toasts = DesktopToastNotifier(
      adapter: toastAdapter,
      l10n: _l10n,
      clock: clock,
    );
    _window = WindowShellController(
      adapter: windowAdapter,
      boundsStore: boundsStore,
      shouldMinimizeToTray: () => _disposed
          ? true
          : container.read(settingsProvider).settings.minimizeToTray,
      onExitUi: () {
        proxy?.close();
        return (onExitUi ?? _defaultExitUi)();
      },
      onModeChanged: (WindowMode mode) {
        if (!_disposed) {
          container.read(windowModeProvider.notifier).setMode(mode);
        }
      },
      clock: clock,
    );
    _tray = TrayController(
      adapter: trayAdapter,
      l10n: _l10n,
      onToggleWindow: _window.toggleFlyout,
      onShowWindow: _window.showMainWindow,
      onConnect: _connectFromTrayOrHotkey,
      onAutoConnect: _autoConnectFromTray,
      onDisconnect: _disconnectFromTrayOrHotkey,
      onSelectServer: _selectServerFromTray,
      onSelectMode: _selectModeFromTray,
      onRestartService: _restartServiceFromTray,
      onExitUi: _window.exitUiOnly,
      clock: clock,
    );
    _hotkey = GlobalHotkeyController(
      backend: hotkeyBackend,
      onTriggered: () => unawaited(toggleConnectionFromHotkey()),
    );
    _lifecycle = AppLifecycleBridge(
      adapter: lifecycleAdapter,
      onActivateMainWindow: _window.showMainWindow,
      onTaskbarCreated: _tray.restoreAfterExplorerRestart,
      onRequestShutdown: _window.exitUiOnly,
    );
  }

  final ProviderContainer container;
  final AppLocalizations _l10n;
  final String? _executablePath;

  late final WindowShellController _window;
  late final TrayController _tray;
  late final GlobalHotkeyController _hotkey;
  late final AutostartHelper _autostart;
  late final DesktopToastNotifier _toasts;
  late final AppLifecycleBridge _lifecycle;

  static const Duration defaultUpdateCheckInterval = Duration(hours: 6);

  final List<ProviderSubscription<dynamic>> _subs =
      <ProviderSubscription<dynamic>>[];

  Timer? _updateCheckTimer;
  bool _initialized = false;
  bool _disposed = false;
  bool _autoconnectAttempted = false;
  String _lastVerifiedEntryId = '';
  String _lastVerifiedOutboundTag = '';
  bool _sawAutoSwitchPhase = false;

  @visibleForTesting
  WindowShellController get windowController => _window;

  @visibleForTesting
  TrayController get trayController => _tray;

  @visibleForTesting
  GlobalHotkeyController get hotkeyController => _hotkey;

  @visibleForTesting
  AutostartHelper get autostartHelper => _autostart;

  @visibleForTesting
  DesktopToastNotifier get toastNotifier => _toasts;

  @visibleForTesting
  AppLifecycleBridge get lifecycleBridge => _lifecycle;

  /// Restores and focuses the full `main` application window.
  Future<void> showMainWindow() => _window.showMainWindow();

  /// Opens the compact `320x420` tray `flyout` window.
  Future<void> showFlyout() => _window.showFlyout();

  Future<void> _defaultExitUi() async {
    await _lifecycle.notifyExiting();
    await dispose();
    exit(0);
  }

  Future<void> initialize({bool startMinimized = false}) async {
    if (_initialized || _disposed) {
      return;
    }
    _initialized = true;

    final ConnectionViewState conn = container.read(connectionProvider);
    final ServersState servers = container.read(serversProvider);
    final SettingsState settings = container.read(settingsProvider);
    container.read(reasonsCatalogProvider);

    final pb.ConnectionState initialState = safeConnectionState(conn.status.state);
    if (initialState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED) {
      _lastVerifiedEntryId = conn.status.activeEntryId;
      _lastVerifiedOutboundTag = conn.status.activeOutboundTag;
    } else {
      _lastVerifiedEntryId = '';
      _lastVerifiedOutboundTag = '';
    }
    _sawAutoSwitchPhase = false;

    await _window.initialize(
      title: _l10n.appTitle,
      startMinimized: startMinimized,
    );
    await _tray.initialize(
      status: conn.status,
      speed: conn.speed,
      servers: servers.servers,
      currentMode: _effectiveMode(conn, settings),
      reasonEntry: _resolveAttentionReasonEntry(conn.status),
    );
    await _toasts.initialize();

    final String initialHotkey = settings.settings.globalHotkey.isNotEmpty
        ? settings.settings.globalHotkey
        : GlobalHotkeyController.defaultHotkey;
    await _hotkey.updateHotkey(initialHotkey);

    _attachListeners();
    await _lifecycle.initialize();
  }

  final SystemProxyLifecycle? proxy;
  StreamSubscription<bool>? _pipeSub;
  StreamSubscription<void>? _proxySub;

  void _syncProxy() {
    if (_disposed) return;
    final client = container.read(engineClientProvider);
    if (proxy == null || client is! PipeEngineClient) return;
    container.read(proxyOutcomeProvider.notifier).state = proxy!.sync(
      client.isConnected ? client.peerVersion : '',
      client.proxyAddress ?? '',
      container.read(settingsProvider).settings.allowLanAccess,
    );
  }

  @visibleForTesting
  void attachProxy() {
    final client = container.read(engineClientProvider);
    if (proxy != null && client is PipeEngineClient) {
      _proxySub = client.proxyUpdates.listen((_) => _syncProxy());
      _pipeSub = client.connectionStates.listen((connected) async {
        if (_disposed) return;
        _syncProxy();
        if (connected && client.proxyAddress == null) {
          try {
            await container.read(connectionProvider.notifier).refreshSnapshot();
          } catch (_) {
            // Keep the proxy disabled until a full status arrives.
          }
        }
      });
      _syncProxy();
    }
  }

  void _attachListeners() {
    attachProxy();
    _subs.add(
      container.listen<ConnectionViewState>(
        connectionProvider,
        (ConnectionViewState? prev, ConnectionViewState next) {
          _onConnectionChanged(prev, next);
        },
      ),
    );
    _subs.add(
      container.listen<ServersState>(
        serversProvider,
        (ServersState? prev, ServersState next) {
          _syncTray();
        },
      ),
    );
    _subs.add(
      container.listen<SettingsState>(
        settingsProvider,
        (SettingsState? prev, SettingsState next) {
          if (prev?.settings.allowLanAccess != next.settings.allowLanAccess) {
            _syncProxy();
          }
          _onSettingsChanged(prev, next);
        },
      ),
    );
    _subs.add(
      container.listen<SubscriptionState>(
        subscriptionProvider,
        (SubscriptionState? prev, SubscriptionState next) {
          unawaited(_toasts.evaluateSubscription(next.subscription));
        },
      ),
    );
    _subs.add(
      container.listen<AsyncValue<ReasonsRepository>>(
        reasonsCatalogProvider,
        (AsyncValue<ReasonsRepository>? prev,
            AsyncValue<ReasonsRepository> next) {
          next.whenData((ReasonsRepository _) => _syncTray());
        },
      ),
    );
  }

  /// Syncs initial engine handshake & snapshot after IPC connection completes.
  Future<void> onEngineConnected() async {
    if (_disposed) {
      return;
    }
    // Bootstrap also calls this when the service is down after a crash.
    final client = container.read(engineClientProvider);
    if (client is PipeEngineClient && !client.isConnected) {
      proxy?.recover();
    }
    try {
      await container.read(connectionProvider.notifier).performHello();
    } catch (_) {
      // Optional handshake metadata; snapshot still populates state.
    }
    try {
      await container.read(connectionProvider.notifier).refreshSnapshot();
      await _maybeAutoconnectOnLaunch();
    } catch (_) {
      // UI screens expose snapshot errors and allow manual retry.
    }
    _startPeriodicUpdateChecks();
    unawaited(_checkUpdatesInBackground());
  }

  void _startPeriodicUpdateChecks() {
    _updateCheckTimer?.cancel();
    _updateCheckTimer = Timer.periodic(
      defaultUpdateCheckInterval,
      (_) => unawaited(_checkUpdatesInBackground()),
    );
  }

  Future<void> _checkUpdatesInBackground() async {
    if (_disposed) {
      return;
    }
    try {
      await container.read(connectionProvider.notifier).checkUpdate();
    } catch (_) {
      // Background update checks stay silent on transient network errors.
    }
  }

  Future<void> _maybeAutoconnectOnLaunch() async {
    if (_autoconnectAttempted || _disposed) {
      return;
    }
    _autoconnectAttempted = true;
    final pb.Settings settings = container.read(settingsProvider).settings;
    final pb.EngineStatus status = container.read(connectionProvider).status;
    final List<pb.ServerSummary> servers =
        container.read(serversProvider).servers;
    if (settings.autoconnectOnAppLaunch &&
        safeConnectionState(status.state) ==
            pb.ConnectionState.CONNECTION_STATE_IDLE &&
        servers.isNotEmpty) {
      try {
        await container.read(connectionProvider.notifier).connect();
      } catch (_) {
        // State notifier captures error message.
      }
    }
  }

  pb.ConnectionMode _effectiveMode(
    ConnectionViewState conn,
    SettingsState settings,
  ) {
    final pb.ConnectionMode statusMode = safeConnectionMode(conn.status.mode);
    if (statusMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
      return statusMode;
    }
    final pb.ConnectionMode settingsMode =
        safeConnectionMode(settings.settings.defaultMode);
    if (settingsMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
      return settingsMode;
    }
    return pb.ConnectionMode.CONNECTION_MODE_VPN;
  }

  ReasonEntry? _resolveAttentionReasonEntry(pb.EngineStatus status) {
    final pb.ConnectionState connState = safeConnectionState(status.state);
    final pb.ReasonCode reasonCode = safeReasonCode(status.reasonCode);
    if (connState != pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        reasonCode == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
      return null;
    }
    ReasonEntry? resolved;
    container.read(reasonsCatalogProvider).whenData((ReasonsRepository repo) {
      if (repo.isLoaded) {
        resolved = repo.resolve(reasonCode);
      }
    });
    return resolved ?? container.read(reasonEntryProvider(reasonCode));
  }

  void _syncTray() {
    if (_disposed) {
      return;
    }
    final ConnectionViewState conn = container.read(connectionProvider);
    final ServersState servers = container.read(serversProvider);
    final SettingsState settings = container.read(settingsProvider);
    unawaited(
      _tray.sync(
        status: conn.status,
        speed: conn.speed,
        servers: servers.servers,
        currentMode: _effectiveMode(conn, settings),
        reasonEntry: _resolveAttentionReasonEntry(conn.status),
      ),
    );
  }

  void _onConnectionChanged(
    ConnectionViewState? prev,
    ConnectionViewState next,
  ) {
    _syncTray();

    final pb.ConnectionState nextState = safeConnectionState(next.status.state);
    if (nextState == pb.ConnectionState.CONNECTION_STATE_DEGRADED ||
        nextState == pb.ConnectionState.CONNECTION_STATE_SWITCHING ||
        nextState == pb.ConnectionState.CONNECTION_STATE_FAILOVER ||
        nextState == pb.ConnectionState.CONNECTION_STATE_QUARANTINE) {
      _sawAutoSwitchPhase = true;
    } else if (nextState == pb.ConnectionState.CONNECTION_STATE_IDLE ||
        nextState == pb.ConnectionState.CONNECTION_STATE_STOPPING ||
        nextState == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        nextState == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      _sawAutoSwitchPhase = false;
      _lastVerifiedEntryId = '';
      _lastVerifiedOutboundTag = '';
    } else if (nextState ==
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED) {
      final String entryId = next.status.activeEntryId;
      final String outboundTag = next.status.activeOutboundTag;
      final bool hadVerifiedNode = _lastVerifiedEntryId.isNotEmpty;
      final bool nodeChanged = entryId != _lastVerifiedEntryId ||
          outboundTag != _lastVerifiedOutboundTag;

      if (_sawAutoSwitchPhase && hadVerifiedNode && nodeChanged) {
        final String label = _resolveServerLabel(next.status);
        if (label.isNotEmpty) {
          unawaited(_toasts.notifyAutoSwitch(label));
        }
      }

      _sawAutoSwitchPhase = false;
      _lastVerifiedEntryId = entryId;
      _lastVerifiedOutboundTag = outboundTag;
    }

    if (prev?.updateInfo != next.updateInfo) {
      unawaited(_toasts.notifyUpdateAvailable(next.updateInfo));
    }
  }

  String _resolveServerLabel(pb.EngineStatus status) {
    final List<pb.ServerSummary> servers =
        container.read(serversProvider).servers;
    for (final pb.ServerSummary srv in servers) {
      if (srv.entryId == status.activeEntryId &&
          status.activeEntryId.isNotEmpty) {
        final String label = formatServerDisplayLabel(srv);
        if (label.isNotEmpty) {
          return label;
        }
      }
    }
    return status.activeOutboundTag.trim();
  }

  void _onSettingsChanged(SettingsState? prev, SettingsState next) {
    _syncTray();
    if (prev?.settings.globalHotkey != next.settings.globalHotkey) {
      final String spec = next.settings.globalHotkey.isNotEmpty
          ? next.settings.globalHotkey
          : GlobalHotkeyController.defaultHotkey;
      unawaited(_hotkey.updateHotkey(spec));
    }
    if (prev?.settings.autoconnectOnOsBoot !=
        next.settings.autoconnectOnOsBoot) {
      unawaited(
        _syncAutostart(next.settings.autoconnectOnOsBoot),
      );
    }
  }

  Future<void> _syncAutostart(bool enabled) async {
    try {
      await _autostart.setEnabled(
        enabled,
        executablePath: _executablePath,
      );
    } catch (_) {
      // Registry write failure must not crash settings sync.
    }
  }

  Future<void> toggleConnectionFromHotkey() async {
    if (_disposed) {
      return;
    }
    final pb.ConnectionState current = safeConnectionState(
      container.read(connectionProvider).status.state,
    );
    if (current == pb.ConnectionState.CONNECTION_STATE_STOPPING) {
      return;
    }
    if (isConnectionActiveForTray(current)) {
      await _disconnectFromTrayOrHotkey();
    } else {
      await _connectFromTrayOrHotkey();
    }
  }

  Future<void> _connectFromTrayOrHotkey({String? entryId}) async {
    if (_disposed) {
      return;
    }
    try {
      final pb.ConnectionState current = safeConnectionState(
        container.read(connectionProvider).status.state,
      );
      if (current == pb.ConnectionState.CONNECTION_STATE_STOPPING) {
        return;
      }
      if (current == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
          current == pb.ConnectionState.CONNECTION_STATE_FAULT) {
        await container.read(connectionProvider.notifier).resetError();
      }
      await container.read(connectionProvider.notifier).connect(entryId: entryId);
    } catch (_) {
      // ConnectionNotifier captures error state.
    }
  }

  Future<void> _autoConnectFromTray() async {
    if (_disposed) {
      return;
    }
    final pb.ConnectionState current = safeConnectionState(
      container.read(connectionProvider).status.state,
    );
    final bool isInactive =
        current == pb.ConnectionState.CONNECTION_STATE_IDLE ||
        current == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        current == pb.ConnectionState.CONNECTION_STATE_FAULT;
    final bool hasServers = container.read(serversProvider).servers.any(
          (pb.ServerSummary srv) =>
              srv.serverClass != pb.ServerClass.SERVER_CLASS_STUB,
        );
    if (!isInactive || !hasServers) {
      return;
    }
    await _connectFromTrayOrHotkey(entryId: '');
  }

  Future<void> _disconnectFromTrayOrHotkey() async {
    if (_disposed) {
      return;
    }
    try {
      await container.read(connectionProvider.notifier).disconnect();
    } catch (_) {
      // ConnectionNotifier captures error state.
    }
  }

  Future<void> _selectServerFromTray(String entryId) async {
    if (_disposed) {
      return;
    }
    final String cleanId = entryId.trim();
    if (cleanId.isEmpty) {
      return;
    }
    try {
      await container.read(serversProvider.notifier).selectServer(
            cleanId,
            reconnectIfActive: true,
          );
    } catch (_) {
      // ServersNotifier captures error state.
    }
  }

  Future<void> _selectModeFromTray(pb.ConnectionMode mode) async {
    if (_disposed) {
      return;
    }
    try {
      await container.read(connectionProvider.notifier).setMode(mode);
    } catch (_) {
      // ConnectionNotifier/SettingsNotifier captures error state.
    }
  }

  Future<void> _restartServiceFromTray() async {
    if (_disposed) {
      return;
    }
    try {
      await container.read(diagnosticsProvider.notifier).restartService();
    } catch (_) {
      // DiagnosticsNotifier captures error state.
    }
  }

  Future<void> dispose() async {
    if (_disposed) {
      return;
    }
    _disposed = true;
    proxy?.close();
    await _proxySub?.cancel();
    await _pipeSub?.cancel();
    _lifecycle.dispose();
    _updateCheckTimer?.cancel();
    _updateCheckTimer = null;
    for (final ProviderSubscription<dynamic> sub in _subs) {
      sub.close();
    }
    _subs.clear();
    await _window.disposeAsync();
    await _hotkey.dispose();
    await _tray.dispose();
  }
}
