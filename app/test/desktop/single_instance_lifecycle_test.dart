import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/desktop/desktop.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:window_manager/window_manager.dart';

class _FakeLifecycleAdapter implements AppLifecycleAdapter {
  _FakeLifecycleAdapter({
    this.startupState = const AppLifecycleStartupState(),
  });

  final AppLifecycleStartupState startupState;
  Future<dynamic> Function(MethodCall call)? handler;
  int markReadyCalls = 0;
  int beginShutdownCalls = 0;

  @override
  void setMethodHandler(Future<dynamic> Function(MethodCall call)? next) {
    handler = next;
  }

  @override
  Future<AppLifecycleStartupState> markReady() async {
    markReadyCalls++;
    return startupState;
  }

  @override
  Future<void> beginShutdown() async {
    beginShutdownCalls++;
  }

  Future<dynamic> invokeFromRunner(String method) {
    final Future<dynamic> Function(MethodCall call)? active = handler;
    if (active == null) {
      throw StateError('Lifecycle handler not registered');
    }
    return active(MethodCall(method));
  }
}

class _StubWindowAdapter implements WindowPlatformAdapter {
  bool preventClose = false;
  bool visible = true;
  bool minimized = false;
  bool maximized = false;
  bool resizable = true;
  bool alwaysOnTop = false;
  bool skipTaskbar = false;
  bool frameless = false;
  TitleBarStyle titleBarStyle = TitleBarStyle.normal;
  Rect bounds = const Rect.fromLTWH(120, 140, 460, 780);
  Size? minimumSize;
  Size? maximumSize;
  int showCalls = 0;
  int focusCalls = 0;
  int hideCalls = 0;
  int restoreCalls = 0;
  int destroyCalls = 0;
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
  Future<void> setPreventClose(bool value) async {
    preventClose = value;
  }

  @override
  Future<Rect> getBounds() async => bounds;

  @override
  Future<void> setBounds(Rect? nextBounds, {Offset? position, Size? size}) async {
    bounds = Rect.fromLTWH(
      nextBounds?.left ?? position?.dx ?? bounds.left,
      nextBounds?.top ?? position?.dy ?? bounds.top,
      nextBounds?.width ?? size?.width ?? bounds.width,
      nextBounds?.height ?? size?.height ?? bounds.height,
    );
  }

  @override
  Future<bool> isVisible() async => visible;

  @override
  Future<bool> isMinimized() async => minimized;

  @override
  Future<bool> isMaximized() async => maximized;

  @override
  Future<void> show() async {
    visible = true;
    minimized = false;
    showCalls++;
  }

  @override
  Future<void> focus() async {
    focusCalls++;
  }

  @override
  Future<void> hide() async {
    visible = false;
    hideCalls++;
  }

  @override
  Future<void> setMinimumSize(Size size) async {
    minimumSize = size;
  }

  @override
  Future<void> setMaximumSize(Size size) async {
    maximumSize = size;
  }

  @override
  Future<void> setResizable(bool value) async {
    resizable = value;
  }

  @override
  Future<void> setAlwaysOnTop(bool value) async {
    alwaysOnTop = value;
  }

  @override
  Future<void> setSkipTaskbar(bool value) async {
    skipTaskbar = value;
  }

  @override
  Future<void> setAsFrameless() async {
    frameless = true;
  }

  @override
  Future<void> setTitleBarStyle(TitleBarStyle style) async {
    titleBarStyle = style;
    frameless = false;
  }

  @override
  Future<void> unmaximize() async {
    maximized = false;
  }

  @override
  Future<void> restore() async {
    minimized = false;
    restoreCalls++;
  }

  @override
  Future<void> center() async {}

  @override
  double getDevicePixelRatio() => 1.0;

  @override
  Rect? getPrimaryWorkArea() => const Rect.fromLTWH(0, 0, 1920, 1040);

  @override
  Future<void> destroy() async {
    destroyCalls++;
  }
}

class _StubTrayAdapter implements TrayPlatformAdapter {
  int destroyCalls = 0;

  @override
  void addListener(TrayListener listener) {}

  @override
  void removeListener(TrayListener listener) {}

  @override
  Future<void> setIcon(String iconPath) async => calls.add(iconPath);

  @override
  Future<void> setToolTip(String toolTip) async => calls.add(toolTip);

  @override
  Future<void> setContextMenu(Menu menu) async => calls.add(menu);

  final List<Object> calls = <Object>[];

  @override
  Future<void> popUpContextMenu() async {}

  @override
  Future<void> destroy() async {
    destroyCalls++;
    calls.add('destroy');
  }
}

class _StubHotkeyBackend implements HotkeyBackend {
  @override
  Future<bool> register(ParsedHotkey hotkey, VoidCallback onPressed) async =>
      true;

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

class _DelayedWindowBoundsStore extends WindowBoundsStore {
  _DelayedWindowBoundsStore({
    required this.saveStarted,
    required this.allowSaveFinish,
  });

  final Completer<void> saveStarted;
  final Completer<void> allowSaveFinish;
  DesktopWindowBounds? savedBounds;

  @override
  Future<DesktopWindowBounds?> load() async => null;

  @override
  Future<void> save(DesktopWindowBounds bounds) async {
    if (!saveStarted.isCompleted) {
      saveStarted.complete();
    }
    await allowSaveFinish.future;
    savedBounds = bounds.normalized();
  }
}

class _StubToastAdapter implements ToastPlatformAdapter {
  @override
  Future<void> setup({required String appName}) async {}

  @override
  Future<void> show({
    required String title,
    required String body,
    String? identifier,
  }) async {}
}

void main() {
  group('AppLifecycleBridge & DesktopShellCoordinator single-instance', () {
    test('processes pendingActivate and pendingShutdown startup flags',
        () async {
      int activateCalls = 0;
      int shutdownCalls = 0;
      final _FakeLifecycleAdapter activateAdapter = _FakeLifecycleAdapter(
        startupState: const AppLifecycleStartupState(pendingActivate: true),
      );
      final AppLifecycleBridge activateBridge = AppLifecycleBridge(
        adapter: activateAdapter,
        onActivateMainWindow: () async => activateCalls++,
        onRequestShutdown: () async => shutdownCalls++,
      );
      await activateBridge.initialize();
      expect(activateAdapter.markReadyCalls, 1);
      expect(activateCalls, 1);
      expect(shutdownCalls, 0);
      activateBridge.dispose();

      int pendingShutdownActivates = 0;
      int pendingShutdownCalls = 0;
      final _FakeLifecycleAdapter shutdownAdapter = _FakeLifecycleAdapter(
        startupState: const AppLifecycleStartupState(
          pendingActivate: true,
          pendingShutdown: true,
        ),
      );
      final AppLifecycleBridge shutdownBridge = AppLifecycleBridge(
        adapter: shutdownAdapter,
        onActivateMainWindow: () async => pendingShutdownActivates++,
        onRequestShutdown: () async => pendingShutdownCalls++,
      );
      await shutdownBridge.initialize();
      expect(pendingShutdownCalls, 1);
      expect(pendingShutdownActivates, 0);
      // Subsequent activation during shutdown is rejected cleanly.
      expect(
        await shutdownAdapter.invokeFromRunner('activateMainWindow'),
        isFalse,
      );
      expect(pendingShutdownActivates, 0);
      shutdownBridge.dispose();
    });

    test(
        'restores main window from tray, minimized, and flyout on relaunch and exits cleanly on installer shutdown',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_single_inst_');
      addTearDown(() async {
        if (tmpDir.existsSync()) {
          await tmpDir.delete(recursive: true);
        }
      });
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      final _StubWindowAdapter windowAdapter = _StubWindowAdapter();
      final _StubTrayAdapter trayAdapter = _StubTrayAdapter();
      final _FakeLifecycleAdapter lifecycleAdapter = _FakeLifecycleAdapter();
      int exitUiCalls = 0;
      late final DesktopShellCoordinator coordinator;
      coordinator = DesktopShellCoordinator(
        container: container,
        l10n: lookupAppLocalizations(const Locale('ru')),
        windowAdapter: windowAdapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        trayAdapter: trayAdapter,
        hotkeyBackend: _StubHotkeyBackend(),
        autostartBackend: _StubAutostartBackend(),
        toastAdapter: _StubToastAdapter(),
        lifecycleAdapter: lifecycleAdapter,
        onExitUi: () async {
          exitUiCalls++;
          await coordinator.lifecycleBridge.notifyExiting();
          await coordinator.dispose();
        },
      );

      await coordinator.initialize(startMinimized: true);
      expect(lifecycleAdapter.markReadyCalls, 1);
      expect(windowAdapter.visible, isFalse);
      expect(windowAdapter.preventClose, isTrue);

      final List<Object> originalTray = trayAdapter.calls.toList();
      expect(originalTray, hasLength(3));
      trayAdapter.calls.clear();
      await lifecycleAdapter.invokeFromRunner('taskbarCreated');
      expect(trayAdapter.calls, <Object>['destroy', ...originalTray]);
      expect(windowAdapter.visible, isFalse);

      // 1. Relaunch while hidden in tray (started minimized) restores & focuses.
      expect(
        await lifecycleAdapter.invokeFromRunner('activateMainWindow'),
        isTrue,
      );
      expect(windowAdapter.visible, isTrue);
      expect(windowAdapter.focusCalls, greaterThanOrEqualTo(1));

      // 2. Close to tray hides window; relaunch brings it back.
      coordinator.windowController.onWindowClose();
      await coordinator.windowController.waitForIdle();
      expect(windowAdapter.visible, isFalse);

      expect(
        await lifecycleAdapter.invokeFromRunner('activateMainWindow'),
        isTrue,
      );
      expect(windowAdapter.visible, isTrue);

      // 3. Minimized window restores on relaunch.
      windowAdapter.minimized = true;
      final int restoresBefore = windowAdapter.restoreCalls;
      await lifecycleAdapter.invokeFromRunner('activateMainWindow');
      expect(windowAdapter.minimized, isFalse);
      expect(windowAdapter.restoreCalls, restoresBefore + 1);

      // 4. Hidden flyout switches back to full main window on relaunch.
      await coordinator.showFlyout();
      expect(coordinator.windowController.mode, WindowMode.flyout);
      expect(windowAdapter.frameless, isTrue);
      expect(windowAdapter.skipTaskbar, isTrue);
      await coordinator.windowController.hideWindow();
      expect(windowAdapter.visible, isFalse);

      await lifecycleAdapter.invokeFromRunner('activateMainWindow');
      expect(coordinator.windowController.mode, WindowMode.main);
      expect(windowAdapter.visible, isTrue);
      expect(windowAdapter.frameless, isFalse);
      expect(windowAdapter.skipTaskbar, isFalse);
      expect(windowAdapter.alwaysOnTop, isFalse);

      // 5. Hide to tray again, then simulate installer requestShutdown.
      coordinator.windowController.onWindowClose();
      await coordinator.windowController.waitForIdle();
      expect(windowAdapter.visible, isFalse);

      expect(
        await lifecycleAdapter.invokeFromRunner('requestShutdown'),
        isTrue,
      );
      await coordinator.windowController.waitForIdle();
      await pumpEventQueue();
      expect(windowAdapter.preventClose, isFalse);
      expect(exitUiCalls, 1);
      expect(lifecycleAdapter.beginShutdownCalls, 1);
      expect(trayAdapter.destroyCalls, 2);
    });

    test(
        'notifies native beginShutdown before awaiting delayed bounds save on exit and suppresses activation',
        () async {
      TestWidgetsFlutterBinding.ensureInitialized();

      final List<String> nativeCalls = <String>[];
      const MethodChannel lifecycleChannel =
          MethodChannel(kAppLifecycleChannelName);
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(lifecycleChannel, (MethodCall call) async {
        nativeCalls.add(call.method);
        return true;
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(lifecycleChannel, null);
      });

      final Completer<void> saveStarted = Completer<void>();
      final Completer<void> allowSaveFinish = Completer<void>();
      final _DelayedWindowBoundsStore delayedStore = _DelayedWindowBoundsStore(
        saveStarted: saveStarted,
        allowSaveFinish: allowSaveFinish,
      );

      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(sim),
        ],
      );
      addTearDown(container.dispose);

      final _StubWindowAdapter windowAdapter = _StubWindowAdapter();
      final _StubTrayAdapter trayAdapter = _StubTrayAdapter();
      final _FakeLifecycleAdapter lifecycleAdapter = _FakeLifecycleAdapter();
      int exitUiCalls = 0;
      late final DesktopShellCoordinator coordinator;
      coordinator = DesktopShellCoordinator(
        container: container,
        l10n: lookupAppLocalizations(const Locale('ru')),
        windowAdapter: windowAdapter,
        boundsStore: delayedStore,
        trayAdapter: trayAdapter,
        hotkeyBackend: _StubHotkeyBackend(),
        autostartBackend: _StubAutostartBackend(),
        toastAdapter: _StubToastAdapter(),
        lifecycleAdapter: lifecycleAdapter,
        onExitUi: () async {
          exitUiCalls++;
          await coordinator.lifecycleBridge.notifyExiting();
          await coordinator.dispose();
        },
      );

      await coordinator.initialize(startMinimized: true);
      expect(nativeCalls, isEmpty);
      expect(windowAdapter.visible, isFalse);

      final int showCallsBeforeExit = windowAdapter.showCalls;
      final Future<void> exitFuture =
          coordinator.windowController.exitUiOnly();

      // Wait until boundsStore.save is actively blocked on allowSaveFinish.
      await saveStarted.future;

      // Native runner must already be notified before bounds save completes.
      expect(nativeCalls, <String>['beginShutdown']);
      expect(exitUiCalls, 0);

      // Any activation attempt while bounds save is still blocked must not
      // restore or show the exiting window.
      await lifecycleAdapter.invokeFromRunner('activateMainWindow');
      await coordinator.showMainWindow();
      expect(windowAdapter.visible, isFalse);
      expect(windowAdapter.showCalls, showCallsBeforeExit);

      allowSaveFinish.complete();
      await exitFuture;
      await coordinator.windowController.waitForIdle();
      await pumpEventQueue();

      expect(delayedStore.savedBounds, isNotNull);
      expect(exitUiCalls, 1);
      expect(lifecycleAdapter.beginShutdownCalls, 1);
      expect(trayAdapter.destroyCalls, 1);

      // Also verify window close when minimizeToTray is false notifies native
      // before awaiting delayed bounds persistence.
      nativeCalls.clear();
      final Completer<void> closeSaveStarted = Completer<void>();
      final Completer<void> allowCloseSaveFinish = Completer<void>();
      final _DelayedWindowBoundsStore closeStore = _DelayedWindowBoundsStore(
        saveStarted: closeSaveStarted,
        allowSaveFinish: allowCloseSaveFinish,
      );
      final _StubWindowAdapter closeWindowAdapter = _StubWindowAdapter();
      int closeExitCalls = 0;
      final WindowShellController closeShell = WindowShellController(
        adapter: closeWindowAdapter,
        boundsStore: closeStore,
        shouldMinimizeToTray: () => false,
        onExitUi: () async {
          closeExitCalls++;
        },
      );
      await closeShell.initialize(title: 'Gungnir VPN');
      final int closeShowCallsBefore = closeWindowAdapter.showCalls;

      closeShell.onWindowClose();
      await closeSaveStarted.future;

      expect(nativeCalls, <String>['beginShutdown']);
      expect(closeExitCalls, 0);
      await closeShell.showMainWindow();
      expect(closeWindowAdapter.showCalls, closeShowCallsBefore);

      allowCloseSaveFinish.complete();
      await closeShell.waitForIdle();
      expect(closeExitCalls, 1);
      expect(closeWindowAdapter.preventClose, isFalse);
      closeShell.dispose();
    });
  });
}
