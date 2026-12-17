import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:tray_manager/tray_manager.dart';

import '../../data/engine_client/engine_client.dart';
import '../../domain/reason_entry.dart';
import '../../l10n/app_localizations.dart';
import '../../ui/components/components.dart';
import '../../ui/screens/home/home_status_matrix.dart';

/// Four canonical tray icon colors per TDD v3.5 §6.5.9.
enum TrayIconColor {
  grey('assets/tray_grey.ico'),
  green('assets/tray_green.ico'),
  yellow('assets/tray_yellow.ico'),
  red('assets/tray_red.ico');

  const TrayIconColor(this.assetPath);

  final String assetPath;
}

/// Maps all 17 canonical FSM states (plus `UNSPECIFIED`) to one of the 4
/// Windows system tray icon colors.
TrayIconColor trayColorForState(pb.ConnectionState state) {
  switch (safeConnectionState(state)) {
    case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
    case pb.ConnectionState.CONNECTION_STATE_FAULT:
      return TrayIconColor.red;

    case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
    case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
    case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
      return TrayIconColor.yellow;

    case pb.ConnectionState.CONNECTION_STATE_PROBING:
    case pb.ConnectionState.CONNECTION_STATE_STARTING:
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
    case pb.ConnectionState.CONNECTION_STATE_APPLYING:
    case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
    case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
    case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      return TrayIconColor.green;

    case pb.ConnectionState.CONNECTION_STATE_IDLE:
    case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
    case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
    case pb.ConnectionState.CONNECTION_STATE_STOPPING:
    case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
    default:
      return TrayIconColor.grey;
  }
}

/// Whether the VPN connection is currently active/transitional so the primary
/// tray menu action offers Disconnect instead of Connect.
bool isConnectionActiveForTray(pb.ConnectionState state) {
  switch (safeConnectionState(state)) {
    case pb.ConnectionState.CONNECTION_STATE_PROBING:
    case pb.ConnectionState.CONNECTION_STATE_STARTING:
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
    case pb.ConnectionState.CONNECTION_STATE_APPLYING:
    case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
    case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
    case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
    case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
    case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
    case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
    case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
    case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
      return true;
    case pb.ConnectionState.CONNECTION_STATE_STOPPING:
    case pb.ConnectionState.CONNECTION_STATE_IDLE:
    case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
    case pb.ConnectionState.CONNECTION_STATE_FAULT:
    case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
    default:
      return false;
  }
}

/// Selects the Auto pool entry (if present) and up to [limit] top servers
/// (excluding `STUB` entries), prioritizing active, favorite, last-used, and
/// lowest positive latency.
class TrayServerSelection {
  const TrayServerSelection({
    required this.autoPool,
    required this.topServers,
  });

  final pb.ServerSummary? autoPool;
  final List<pb.ServerSummary> topServers;
}

TrayServerSelection selectTopTrayServers(
  List<pb.ServerSummary> servers, {
  String activeEntryId = '',
  int limit = 5,
}) {
  pb.ServerSummary? autoPool;
  final List<pb.ServerSummary> candidates = <pb.ServerSummary>[];

  for (final pb.ServerSummary srv in servers) {
    if (srv.serverClass == pb.ServerClass.SERVER_CLASS_STUB) {
      continue;
    }
    if (srv.serverClass == pb.ServerClass.SERVER_CLASS_POOL) {
      autoPool ??= srv;
      continue;
    }
    candidates.add(srv);
  }

  int score(pb.ServerSummary srv) {
    int rank = 0;
    if (srv.entryId == activeEntryId && activeEntryId.isNotEmpty) {
      rank -= 1000000;
    }
    if (srv.isFavorite) {
      rank -= 100000;
    }
    if (srv.isLastUsed) {
      rank -= 10000;
    }
    if (srv.latencyMs > 0) {
      rank += srv.latencyMs.clamp(1, 9000);
    } else {
      rank += 9500;
    }
    return rank;
  }

  candidates.sort((pb.ServerSummary a, pb.ServerSummary b) {
    final int cmp = score(a).compareTo(score(b));
    if (cmp != 0) {
      return cmp;
    }
    return a.remarks.compareTo(b.remarks);
  });

  return TrayServerSelection(
    autoPool: autoPool,
    topServers: candidates.take(limit).toList(growable: false),
  );
}

String _statusTitleForTray(
  pb.ConnectionState state,
  AppLocalizations l10n, {
  pb.ReasonCode reasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
  ReasonEntry? reasonEntry,
}) {
  switch (safeConnectionState(state)) {
    case pb.ConnectionState.CONNECTION_STATE_PROBING:
      return l10n.statusProbing;
    case pb.ConnectionState.CONNECTION_STATE_STARTING:
      return l10n.statusConnecting;
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
      return l10n.statusConnectedUnverified;
    case pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
      return l10n.statusVpnOn;
    case pb.ConnectionState.CONNECTION_STATE_APPLYING:
      return l10n.statusApplying;
    case pb.ConnectionState.CONNECTION_STATE_ROLLBACK:
      return l10n.statusRollback;
    case pb.ConnectionState.CONNECTION_STATE_VERIFYING:
      return l10n.statusVerifying;
    case pb.ConnectionState.CONNECTION_STATE_DEGRADED:
      return l10n.statusDegraded;
    case pb.ConnectionState.CONNECTION_STATE_SWITCHING:
      return l10n.statusSwitching;
    case pb.ConnectionState.CONNECTION_STATE_QUARANTINE:
    case pb.ConnectionState.CONNECTION_STATE_FAILOVER:
      return l10n.statusFailoverSearch;
    case pb.ConnectionState.CONNECTION_STATE_OFFLINE:
      return l10n.statusOffline;
    case pb.ConnectionState.CONNECTION_STATE_SUSPENDED:
      return l10n.statusSuspended;
    case pb.ConnectionState.CONNECTION_STATE_ATTENTION:
      if (safeReasonCode(reasonCode) !=
              pb.ReasonCode.REASON_CODE_UNSPECIFIED &&
          reasonEntry != null &&
          !reasonEntry.isFallback &&
          reasonEntry.title.trim().isNotEmpty) {
        return reasonEntry.title.trim();
      }
      return l10n.statusFault;
    case pb.ConnectionState.CONNECTION_STATE_FAULT:
      return l10n.statusFault;
    case pb.ConnectionState.CONNECTION_STATE_STOPPING:
      return l10n.statusStopping;
    case pb.ConnectionState.CONNECTION_STATE_IDLE:
    case pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED:
    default:
      return l10n.statusVpnOff;
  }
}

/// Builds a concise Windows tray tooltip (`<= 120` characters for
/// `NOTIFYICONDATA.szTip` compatibility), e.g. `VPN включён · Helsinki · ↓2.1 МБ/с`.
String buildTrayTooltip({
  required pb.EngineStatus status,
  required pb.SpeedEvent speed,
  required AppLocalizations l10n,
  pb.ServerSummary? activeServer,
  ReasonEntry? reasonEntry,
}) {
  final pb.ConnectionState connState = safeConnectionState(status.state);
  final String title = _statusTitleForTray(
    connState,
    l10n,
    reasonCode: status.reasonCode,
    reasonEntry: reasonEntry,
  );
  final String serverName = activeServer != null && activeServer.remarks.isNotEmpty
      ? stripFlagEmojis(activeServer.remarks)
      : stripFlagEmojis(status.activeOutboundTag);

  String raw;
  if (connState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
      connState == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
      connState == pb.ConnectionState.CONNECTION_STATE_DEGRADED) {
    final String speedText = formatSpeed(speed.vpnDownBps.toInt(), l10n);
    if (serverName.isNotEmpty) {
      raw = l10n.trayTooltipServerSpeed(title, serverName, speedText);
    } else {
      raw = l10n.trayTooltipServer(title, '↓$speedText');
    }
  } else if (serverName.isNotEmpty &&
      connState != pb.ConnectionState.CONNECTION_STATE_IDLE) {
    raw = l10n.trayTooltipServer(title, serverName);
  } else {
    raw = title;
  }

  const int maxTipChars = 120;
  if (raw.length <= maxTipChars) {
    return raw;
  }
  return '${raw.substring(0, maxTipChars - 1)}…';
}

/// Abstraction over `tray_manager` for deterministic unit tests.
abstract class TrayPlatformAdapter {
  Future<void> setIcon(String iconPath);

  Future<void> setToolTip(String toolTip);

  Future<void> setContextMenu(Menu menu);

  Future<void> popUpContextMenu();

  Future<void> destroy();

  void addListener(TrayListener listener);

  void removeListener(TrayListener listener);
}

/// Production [TrayPlatformAdapter] backed by [TrayManager.instance].
class TrayManagerPlatformAdapter implements TrayPlatformAdapter {
  TrayManagerPlatformAdapter([TrayManager? instance])
      : _trayManager = instance ?? TrayManager.instance;

  final TrayManager _trayManager;

  @override
  Future<void> setIcon(String iconPath) => _trayManager.setIcon(iconPath);

  @override
  Future<void> setToolTip(String toolTip) => _trayManager.setToolTip(toolTip);

  @override
  Future<void> setContextMenu(Menu menu) => _trayManager.setContextMenu(menu);

  @override
  Future<void> popUpContextMenu() => _trayManager.popUpContextMenu();

  @override
  Future<void> destroy() => _trayManager.destroy();

  @override
  void addListener(TrayListener listener) => _trayManager.addListener(listener);

  @override
  void removeListener(TrayListener listener) =>
      _trayManager.removeListener(listener);
}

/// Manages the 4-color Windows system tray icon, dynamic tooltip, left-click
/// window toggle, and right-click context menu.
class TrayController with TrayListener {
  TrayController({
    TrayPlatformAdapter? adapter,
    required AppLocalizations l10n,
    required Future<void> Function() onToggleWindow,
    required Future<void> Function() onShowWindow,
    required Future<void> Function() onConnect,
    Future<void> Function()? onAutoConnect,
    required Future<void> Function() onDisconnect,
    required Future<void> Function(String entryId) onSelectServer,
    required Future<void> Function(pb.ConnectionMode mode) onSelectMode,
    Future<void> Function()? onRestartService,
    required Future<void> Function() onExitUi,
    DateTime Function()? clock,
    Duration leftClickDebounce = const Duration(milliseconds: 280),
  })  : _adapter = adapter ?? TrayManagerPlatformAdapter(),
        _l10n = l10n,
        _onToggleWindow = onToggleWindow,
        _onShowWindow = onShowWindow,
        _onConnect = onConnect,
        _onAutoConnect = onAutoConnect ?? onConnect,
        _onDisconnect = onDisconnect,
        _onSelectServer = onSelectServer,
        _onSelectMode = onSelectMode,
        _onRestartService = onRestartService,
        _onExitUi = onExitUi,
        _clock = clock ?? DateTime.now,
        _leftClickDebounce = leftClickDebounce;

  static const String keyToggleConnection = 'toggle_connection';
  static const String keyServersSubmenu = 'servers_submenu';
  static const String keyServerAuto = 'server:auto';
  static const String keyServerPrefix = 'server:';
  static const String keyModeSubmenu = 'mode_submenu';
  static const String keyModeVpn = 'mode:vpn';
  static const String keyModeZapret = 'mode:zapret';
  static const String keyModeHybrid = 'mode:hybrid';
  static const String keyOpenWindow = 'open_window';
  static const String keyRestartService = 'restart_service';
  static const String keyExitUi = 'exit_ui';

  final TrayPlatformAdapter _adapter;
  final AppLocalizations _l10n;
  final Future<void> Function() _onToggleWindow;
  final Future<void> Function() _onShowWindow;
  final Future<void> Function() _onConnect;
  final Future<void> Function() _onAutoConnect;
  final Future<void> Function() _onDisconnect;
  final Future<void> Function(String entryId) _onSelectServer;
  final Future<void> Function(pb.ConnectionMode mode) _onSelectMode;
  final Future<void> Function()? _onRestartService;
  final Future<void> Function() _onExitUi;
  final DateTime Function() _clock;
  final Duration _leftClickDebounce;

  bool _initialized = false;
  bool _toggleInFlight = false;
  DateTime? _lastLeftClickAt;
  TrayIconColor? _lastColor;
  String? _lastTooltip;
  String? _lastMenuSignature;

  @visibleForTesting
  Menu? lastBuiltMenu;

  Future<void> initialize({
    required pb.EngineStatus status,
    required pb.SpeedEvent speed,
    required List<pb.ServerSummary> servers,
    required pb.ConnectionMode currentMode,
    ReasonEntry? reasonEntry,
  }) async {
    if (!_initialized) {
      _initialized = true;
      _adapter.addListener(this);
    }
    await sync(
      status: status,
      speed: speed,
      servers: servers,
      currentMode: currentMode,
      reasonEntry: reasonEntry,
    );
  }

  /// Builds the Windows tray context menu containing Connect/Disconnect,
  /// Top-5 servers + Auto, Mode submenu, Open window, and Exit UI.
  Menu buildContextMenu({
    required pb.EngineStatus status,
    required List<pb.ServerSummary> servers,
    required pb.ConnectionMode currentMode,
  }) {
    final pb.ConnectionState connState = safeConnectionState(status.state);
    final bool active = isConnectionActiveForTray(connState);
    final bool stopping =
        connState == pb.ConnectionState.CONNECTION_STATE_STOPPING;

    final String activeEntryId = status.activeEntryId;
    final TrayServerSelection selection = selectTopTrayServers(
      servers,
      activeEntryId: activeEntryId,
    );
    final pb.ServerSummary? rawPool = selection.autoPool;
    final pb.ServerSummary? pool =
        rawPool != null && rawPool.entryId.trim().isNotEmpty ? rawPool : null;
    final bool autoSelected = activeEntryId.isEmpty ||
        (pool != null && activeEntryId == pool.entryId);

    final bool isInactiveForAutoConnect =
        connState == pb.ConnectionState.CONNECTION_STATE_IDLE ||
        connState == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        connState == pb.ConnectionState.CONNECTION_STATE_FAULT;
    final bool hasSelectableServers = selection.topServers.isNotEmpty;
    final bool autoDisabled =
        pool == null && (!isInactiveForAutoConnect || !hasSelectableServers);

    final void Function(MenuItem)? autoOnClick;
    if (pool != null) {
      autoOnClick = (_) => unawaited(_onSelectServer(pool.entryId));
    } else if (!autoDisabled) {
      autoOnClick = (_) => unawaited(_onAutoConnect());
    } else {
      autoOnClick = null;
    }

    final List<MenuItem> serverItems = <MenuItem>[
      MenuItem.checkbox(
        key: pool != null ? '$keyServerPrefix${pool.entryId}' : keyServerAuto,
        label: pool != null
            ? formatPoolTitle(pool.remarks, autoLabel: _l10n.nodeAutoLabel)
            : _l10n.nodeAutoLabel,
        checked: autoSelected,
        disabled: autoDisabled,
        onClick: autoOnClick,
      ),
    ];

    if (selection.topServers.isNotEmpty) {
      serverItems.add(MenuItem.separator());
      for (final pb.ServerSummary srv in selection.topServers) {
        final String display = formatServerDisplayLabel(srv, asciiCode: true);
        final String label = srv.latencyMs > 0
            ? '$display · ${_l10n.latencyMs(srv.latencyMs)}'
            : display;
        serverItems.add(
          MenuItem.checkbox(
            key: '$keyServerPrefix${srv.entryId}',
            label: label,
            checked: srv.entryId == activeEntryId,
            onClick: (_) => unawaited(_onSelectServer(srv.entryId)),
          ),
        );
      }
    }

    final pb.ConnectionMode effectiveMode =
        safeConnectionMode(currentMode) ==
                pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
            ? pb.ConnectionMode.CONNECTION_MODE_VPN
            : safeConnectionMode(currentMode);

    final List<MenuItem> modeItems = <MenuItem>[
      MenuItem.checkbox(
        key: keyModeVpn,
        label: _l10n.modeVpn,
        checked: effectiveMode == pb.ConnectionMode.CONNECTION_MODE_VPN,
        onClick: (_) =>
            unawaited(_onSelectMode(pb.ConnectionMode.CONNECTION_MODE_VPN)),
      ),
      MenuItem.checkbox(
        key: keyModeZapret,
        label: _l10n.modeZapret,
        checked: effectiveMode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
        onClick: (_) =>
            unawaited(_onSelectMode(pb.ConnectionMode.CONNECTION_MODE_ZAPRET)),
      ),
      MenuItem.checkbox(
        key: keyModeHybrid,
        label: _l10n.modeHybrid,
        checked: effectiveMode == pb.ConnectionMode.CONNECTION_MODE_HYBRID,
        onClick: (_) =>
            unawaited(_onSelectMode(pb.ConnectionMode.CONNECTION_MODE_HYBRID)),
      ),
    ];

    return Menu(
      items: <MenuItem>[
        MenuItem(
          key: keyToggleConnection,
          label: active ? _l10n.actionDisconnect : _l10n.actionConnect,
          disabled: stopping,
          onClick: stopping
              ? null
              : (_) => unawaited(active ? _onDisconnect() : _onConnect()),
        ),
        MenuItem.separator(),
        MenuItem.submenu(
          key: keyServersSubmenu,
          label: _l10n.trayServersSubmenu,
          submenu: Menu(items: serverItems),
        ),
        MenuItem.submenu(
          key: keyModeSubmenu,
          label: _l10n.trayModeSubmenu,
          submenu: Menu(items: modeItems),
        ),
        MenuItem.separator(),
        MenuItem(
          key: keyOpenWindow,
          label: _l10n.trayShowWindow,
          onClick: (_) => unawaited(_onShowWindow()),
        ),
        if (_onRestartService != null)
          MenuItem(
            key: keyRestartService,
            label: _l10n.trayRestartService,
            onClick: (_) => unawaited(_onRestartService()),
          ),
        MenuItem(
          key: keyExitUi,
          label: _l10n.trayExitUiKeepService,
          onClick: (_) => unawaited(_onExitUi()),
        ),
      ],
    );
  }

  /// Synchronizes tray icon color, tooltip, and context menu when changed.
  Future<void> sync({
    required pb.EngineStatus status,
    required pb.SpeedEvent speed,
    required List<pb.ServerSummary> servers,
    required pb.ConnectionMode currentMode,
    ReasonEntry? reasonEntry,
  }) async {
    final pb.ConnectionState connState = safeConnectionState(status.state);
    final TrayIconColor color = trayColorForState(connState);

    pb.ServerSummary? activeServer;
    for (final pb.ServerSummary srv in servers) {
      if (srv.entryId == status.activeEntryId &&
          status.activeEntryId.isNotEmpty) {
        activeServer = srv;
        break;
      }
    }

    final String tooltip = buildTrayTooltip(
      status: status,
      speed: speed,
      l10n: _l10n,
      activeServer: activeServer,
      reasonEntry: reasonEntry,
    );

    if (_lastColor != color) {
      _lastColor = color;
      await _adapter.setIcon(color.assetPath);
      _lastTooltip = null;
    }

    if (_lastTooltip != tooltip) {
      _lastTooltip = tooltip;
      await _adapter.setToolTip(tooltip);
    }

    final Menu menu = buildContextMenu(
      status: status,
      servers: servers,
      currentMode: currentMode,
    );
    final String sig = _menuSignature(menu);
    if (_lastMenuSignature != sig) {
      _lastMenuSignature = sig;
      lastBuiltMenu = menu;
      await _adapter.setContextMenu(menu);
    }
  }

  String _menuSignature(Menu menu) {
    final StringBuffer buf = StringBuffer();
    for (final MenuItem item in menu.items ?? const <MenuItem>[]) {
      buf
        ..write(item.key ?? '')
        ..write(':')
        ..write(item.type)
        ..write(':')
        ..write(item.label ?? '')
        ..write(':')
        ..write(item.checked)
        ..write(':')
        ..write(item.disabled)
        ..write(';');
      if (item.submenu != null) {
        buf
          ..write('[')
          ..write(_menuSignature(item.submenu!))
          ..write(']');
      }
    }
    return buf.toString();
  }

  Future<void> restoreAfterExplorerRestart() async {
    if (!_initialized) {
      return;
    }
    // Reset tray_manager so setIcon uses NIM_ADD instead of NIM_MODIFY.
    await _adapter.destroy();
    final TrayIconColor? color = _lastColor;
    if (!_initialized || color == null) {
      return;
    }
    await _adapter.setIcon(color.assetPath);
    final String? tooltip = _lastTooltip;
    if (_initialized && tooltip != null) {
      await _adapter.setToolTip(tooltip);
    }
    final Menu? menu = lastBuiltMenu;
    if (_initialized && menu != null) {
      await _adapter.setContextMenu(menu);
    }
  }

  @override
  void onTrayIconMouseDown() {
    if (_toggleInFlight) {
      return;
    }
    final DateTime now = _clock();
    if (_lastLeftClickAt != null) {
      final Duration elapsed = now.difference(_lastLeftClickAt!);
      if (elapsed >= Duration.zero && elapsed < _leftClickDebounce) {
        return;
      }
    }
    _lastLeftClickAt = now;
    _toggleInFlight = true;
    unawaited(
      Future<void>.sync(_onToggleWindow).whenComplete(() {
        _toggleInFlight = false;
      }),
    );
  }

  @override
  void onTrayIconRightMouseDown() {
    unawaited(_adapter.popUpContextMenu());
  }

  Future<void> dispose() async {
    if (_initialized) {
      _adapter.removeListener(this);
      _initialized = false;
      await _adapter.destroy();
    }
  }
}
