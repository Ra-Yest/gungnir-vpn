import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/tray_controller.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/ui/screens/home/home_status_matrix.dart';
import 'package:tray_manager/tray_manager.dart';

class _FakeTrayAdapter implements TrayPlatformAdapter {
  final List<String> setIconCalls = <String>[];
  final List<String> setToolTipCalls = <String>[];
  final List<Menu> setContextMenuCalls = <Menu>[];
  int popUpCount = 0;
  int destroyCount = 0;
  final List<TrayListener> listeners = <TrayListener>[];

  @override
  void addListener(TrayListener listener) => listeners.add(listener);

  @override
  void removeListener(TrayListener listener) => listeners.remove(listener);

  @override
  Future<void> setIcon(String iconPath) async {
    setIconCalls.add(iconPath);
  }

  @override
  Future<void> setToolTip(String toolTip) async {
    setToolTipCalls.add(toolTip);
  }

  @override
  Future<void> setContextMenu(Menu menu) async {
    setContextMenuCalls.add(menu);
  }

  @override
  Future<void> popUpContextMenu() async {
    popUpCount++;
  }

  @override
  Future<void> destroy() async {
    destroyCount++;
  }
}

pb.ServerSummary _server({
  required String id,
  required String remarks,
  String country = 'FI',
  pb.ServerClass serverClass = pb.ServerClass.SERVER_CLASS_SINGLE,
  int latencyMs = 50,
  bool isFavorite = false,
  bool isLastUsed = false,
}) {
  return pb.ServerSummary(
    entryId: id,
    remarks: remarks,
    countryCode: country,
    serverClass: serverClass,
    latencyMs: latencyMs,
    isFavorite: isFavorite,
    isLastUsed: isLastUsed,
  );
}

void main() {
  final AppLocalizations l10n = lookupAppLocalizations(const Locale('ru'));

  group('4-color tray icon mapping & assets', () {
    test('maps every canonical FSM state to the expected 4 tray icon colors',
        () {
      final Map<pb.ConnectionState, TrayIconColor> expected =
          <pb.ConnectionState, TrayIconColor>{
        pb.ConnectionState.CONNECTION_STATE_IDLE: TrayIconColor.grey,
        pb.ConnectionState.CONNECTION_STATE_OFFLINE: TrayIconColor.grey,
        pb.ConnectionState.CONNECTION_STATE_SUSPENDED: TrayIconColor.grey,
        pb.ConnectionState.CONNECTION_STATE_STOPPING: TrayIconColor.grey,
        pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED: TrayIconColor.grey,
        pb.ConnectionState.CONNECTION_STATE_PROBING: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_STARTING: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED:
            TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED:
            TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_APPLYING: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_ROLLBACK: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_VERIFYING: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_SWITCHING: TrayIconColor.green,
        pb.ConnectionState.CONNECTION_STATE_DEGRADED: TrayIconColor.yellow,
        pb.ConnectionState.CONNECTION_STATE_QUARANTINE: TrayIconColor.yellow,
        pb.ConnectionState.CONNECTION_STATE_FAILOVER: TrayIconColor.yellow,
        pb.ConnectionState.CONNECTION_STATE_ATTENTION: TrayIconColor.red,
        pb.ConnectionState.CONNECTION_STATE_FAULT: TrayIconColor.red,
      };

      for (final pb.ConnectionState state in kCanonicalFsmStates) {
        expect(trayColorForState(state), expected[state], reason: state.name);
      }
      expect(
        trayColorForState(pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED),
        TrayIconColor.grey,
      );
    });

    test('all 4 tray ICO assets exist, are valid ICO binaries, and are in pubspec.yaml',
        () {
      final File pubspec = File('pubspec.yaml').existsSync()
          ? File('pubspec.yaml')
          : File('app/pubspec.yaml');
      final String pubspecText = pubspec.readAsStringSync();
      final Directory appDir = pubspec.parent;

      for (final TrayIconColor color in TrayIconColor.values) {
        expect(pubspecText, contains(color.assetPath));
        final File iconFile = File('${appDir.path}/${color.assetPath}');
        expect(iconFile.existsSync(), isTrue, reason: color.assetPath);
        final List<int> bytes = iconFile.readAsBytesSync();
        expect(bytes.length, greaterThan(64));
        // Windows ICO header: reserved=0,0; type=1,0
        expect(bytes.sublist(0, 4), <int>[0, 0, 1, 0]);
      }
    });
  });

  group('TrayController menu, tooltip, and click handling', () {
    test('builds menu with Connect/Disconnect, Top-5 servers + Auto, Mode submenu, Open, Exit UI',
        () async {
      final _FakeTrayAdapter adapter = _FakeTrayAdapter();
      int toggleWindowCalls = 0;
      int showWindowCalls = 0;
      int connectCalls = 0;
      int disconnectCalls = 0;
      final List<String> selectedServers = <String>[];
      final List<pb.ConnectionMode> selectedModes = <pb.ConnectionMode>[];
      int exitUiCalls = 0;

      final TrayController controller = TrayController(
        adapter: adapter,
        l10n: l10n,
        onToggleWindow: () async => toggleWindowCalls++,
        onShowWindow: () async => showWindowCalls++,
        onConnect: () async => connectCalls++,
        onDisconnect: () async => disconnectCalls++,
        onSelectServer: (String id) async => selectedServers.add(id),
        onSelectMode: (pb.ConnectionMode mode) async => selectedModes.add(mode),
        onExitUi: () async => exitUiCalls++,
      );

      final List<pb.ServerSummary> servers = <pb.ServerSummary>[
        _server(
          id: 'pool-auto',
          remarks: 'Автовыбор',
          serverClass: pb.ServerClass.SERVER_CLASS_POOL,
        ),
        _server(
          id: 'stub-1',
          remarks: 'Stub Notice',
          serverClass: pb.ServerClass.SERVER_CLASS_STUB,
        ),
        for (int i = 1; i <= 7; i++)
          _server(
            id: 'srv-$i',
            remarks: 'Node $i',
            latencyMs: 20 + i * 10,
            isFavorite: i == 6,
          ),
      ];

      await controller.initialize(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          mode: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
          activeEntryId: 'srv-2',
        ),
        speed: pb.SpeedEvent(vpnDownBps: Int64(2202009)), // ~2.1 MB/s
        servers: servers,
        currentMode: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
      );

      expect(adapter.setIconCalls, <String>[TrayIconColor.green.assetPath]);
      expect(adapter.setToolTipCalls.single, contains('VPN включён'));
      expect(adapter.setToolTipCalls.single, contains('Node 2'));
      expect(adapter.setToolTipCalls.single, contains('↓2.1 МБ/с'));

      final Menu menu = controller.lastBuiltMenu!;
      final MenuItem toggleItem =
          menu.getMenuItem(TrayController.keyToggleConnection)!;
      expect(toggleItem.label, l10n.actionDisconnect);
      expect(toggleItem.disabled, isFalse);

      final MenuItem serversSubmenu =
          menu.getMenuItem(TrayController.keyServersSubmenu)!;
      final List<MenuItem> serverItems = serversSubmenu.submenu!.items!;
      // Auto + separator + 5 top servers = 7 items (stub excluded, 7 -> top 5)
      final List<MenuItem> selectableServers = serverItems
          .where((MenuItem m) => m.type == 'checkbox')
          .toList(growable: false);
      expect(selectableServers.length, 6);
      expect(selectableServers.first.key, 'server:pool-auto');
      expect(
        selectableServers.any((MenuItem m) => m.key == 'server:stub-1'),
        isFalse,
      );
      // Active server srv-2 and favorite srv-6 must be in top 5.
      expect(
        selectableServers.any(
          (MenuItem m) => m.key == 'server:srv-2' && m.checked == true,
        ),
        isTrue,
      );
      expect(
        selectableServers.any((MenuItem m) => m.key == 'server:srv-6'),
        isTrue,
      );

      // Verify raw Regional Indicator flag emojis are stripped and replaced with
      // clean ASCII [CC] tags in native Windows tray menus, and Auto pool
      // does not duplicate "Авто · ".
      final Menu emojiMenu = controller.buildContextMenu(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
        ),
        servers: <pb.ServerSummary>[
          _server(
            id: 'pool-eu',
            remarks: '🇪🇺Авто-выбор',
            serverClass: pb.ServerClass.SERVER_CLASS_POOL,
          ),
          pb.ServerSummary(
            entryId: 'srv-de',
            remarks: '🇩🇪 Germany',
            countryCode: 'DE',
            latencyMs: 35,
          ),
        ],
        currentMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
      );
      final List<MenuItem> emojiItems = emojiMenu
          .getMenuItem(TrayController.keyServersSubmenu)!
          .submenu!
          .items!
          .where((MenuItem m) => m.type == 'checkbox')
          .toList(growable: false);
      expect(emojiItems[0].label, 'Авто-выбор');
      expect(emojiItems[1].label, contains('[DE] Germany'));
      expect(emojiItems[1].label, isNot(contains('🇩🇪')));

      final MenuItem modeSubmenu =
          menu.getMenuItem(TrayController.keyModeSubmenu)!;
      expect(
        modeSubmenu.submenu!.getMenuItem(TrayController.keyModeHybrid)!.checked,
        isTrue,
      );
      expect(
        modeSubmenu.submenu!.getMenuItem(TrayController.keyModeVpn)!.checked,
        isFalse,
      );

      final MenuItem openItem = menu.getMenuItem(TrayController.keyOpenWindow)!;
      final MenuItem exitItem = menu.getMenuItem(TrayController.keyExitUi)!;
      expect(exitItem.label, l10n.trayExitUiKeepService);

      // Simulate clicks
      toggleItem.onClick!(toggleItem);
      selectableServers[1].onClick!(selectableServers[1]);
      modeSubmenu.submenu!
          .getMenuItem(TrayController.keyModeZapret)!
          .onClick!(modeSubmenu);
      openItem.onClick!(openItem);
      exitItem.onClick!(exitItem);
      controller.onTrayIconMouseDown();
      controller.onTrayIconRightMouseDown();
      await Future<void>.delayed(Duration.zero);

      expect(disconnectCalls, 1);
      expect(connectCalls, 0);
      expect(selectedServers.length, 1);
      expect(selectedModes, <pb.ConnectionMode>[
        pb.ConnectionMode.CONNECTION_MODE_ZAPRET,
      ]);
      expect(showWindowCalls, 1);
      expect(exitUiCalls, 1);
      expect(toggleWindowCalls, 1);
      expect(adapter.popUpCount, 1);

      // Idempotency: sync with identical data does not re-emit icon/tooltip/menu
      await controller.sync(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          mode: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
          activeEntryId: 'srv-2',
        ),
        speed: pb.SpeedEvent(vpnDownBps: Int64(2202009)),
        servers: servers,
        currentMode: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
      );
      expect(adapter.setIconCalls.length, 1);
      expect(adapter.setToolTipCalls.length, 1);
      expect(adapter.setContextMenuCalls.length, 1);

      // Transition to Idle updates icon to grey and primary item to Connect
      await controller.sync(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_IDLE,
          mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
        ),
        speed: pb.SpeedEvent(),
        servers: servers,
        currentMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
      );
      expect(adapter.setIconCalls.last, TrayIconColor.grey.assetPath);
      final MenuItem idleToggle =
          controller.lastBuiltMenu!.getMenuItem(TrayController.keyToggleConnection)!;
      expect(idleToggle.label, l10n.actionConnect);
      idleToggle.onClick!(idleToggle);
      await Future<void>.delayed(Duration.zero);
      expect(connectCalls, 1);

      await controller.dispose();
      expect(adapter.destroyCount, 1);
    });

    test('tooltip clamps long server remarks safely below Windows 127-char szTip limit',
        () {
      final String tooltip = buildTrayTooltip(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          activeEntryId: 'srv-long',
        ),
        speed: pb.SpeedEvent(vpnDownBps: Int64(1048576)),
        l10n: l10n,
        activeServer: _server(
          id: 'srv-long',
          remarks: 'A' * 200,
        ),
      );
      expect(tooltip.length, lessThanOrEqualTo(120));
      expect(tooltip.endsWith('…'), isTrue);
    });

    test('debounces rapid double left-click on tray icon and ignores in-flight clicks',
        () async {
      final _FakeTrayAdapter adapter = _FakeTrayAdapter();
      DateTime now = DateTime.utc(2026, 12, 7, 12, 0, 0);
      int toggleCalls = 0;
      Completer<void>? inFlightToggle;

      final TrayController controller = TrayController(
        adapter: adapter,
        l10n: l10n,
        clock: () => now,
        leftClickDebounce: const Duration(milliseconds: 280),
        onToggleWindow: () {
          toggleCalls++;
          inFlightToggle = Completer<void>();
          return inFlightToggle!.future;
        },
        onShowWindow: () async {},
        onConnect: () async {},
        onDisconnect: () async {},
        onSelectServer: (_) async {},
        onSelectMode: (_) async {},
        onExitUi: () async {},
      );

      // First click starts transition.
      controller.onTrayIconMouseDown();
      expect(toggleCalls, 1);

      // Second click while first is still in flight is ignored even if time advances.
      now = now.add(const Duration(milliseconds: 500));
      controller.onTrayIconMouseDown();
      expect(toggleCalls, 1);

      inFlightToggle!.complete();
      await Future<void>.delayed(Duration.zero);

      // Rapid click within 280ms of the first click timestamp is debounced.
      now = DateTime.utc(2026, 12, 7, 12, 0, 0)
          .add(const Duration(milliseconds: 200));
      controller.onTrayIconMouseDown();
      expect(toggleCalls, 1);

      // Click after debounce window passes triggers normally.
      now = DateTime.utc(2026, 12, 7, 12, 0, 0)
          .add(const Duration(milliseconds: 300));
      controller.onTrayIconMouseDown();
      expect(toggleCalls, 2);

      inFlightToggle!.complete();
      await Future<void>.delayed(Duration.zero);
      await controller.dispose();
    });
  });
}
