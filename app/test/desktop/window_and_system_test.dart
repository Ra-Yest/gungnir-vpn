import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/desktop/autostart_registry.dart';
import 'package:gungnir_vpn/core/desktop/global_hotkey.dart';
import 'package:gungnir_vpn/core/desktop/window_bounds_store.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:window_manager/window_manager.dart';

class _FakeWindowAdapter implements WindowPlatformAdapter {
  bool initialized = false;
  bool preventClose = false;
  bool visible = true;
  bool minimized = false;
  bool maximized = false;
  bool resizable = true;
  bool alwaysOnTop = false;
  bool skipTaskbar = false;
  bool frameless = false;
  TitleBarStyle titleBarStyle = TitleBarStyle.normal;
  Rect bounds = const Rect.fromLTWH(100, 120, 420, 760);
  Rect? workArea = const Rect.fromLTRB(0, 0, 1920, 1040);
  Size? minimumSize;
  Size? maximumSize;
  int showCalls = 0;
  int focusCalls = 0;
  int hideCalls = 0;
  int unmaximizeCalls = 0;
  int restoreCalls = 0;
  int centerCalls = 0;
  int destroyCalls = 0;
  int inFlightCalls = 0;
  int maxConcurrentCalls = 0;
  Duration? simulatedDelay;
  final List<String> callLog = <String>[];
  final List<WindowListener> listeners = <WindowListener>[];

  Future<void> _step(String label) async {
    callLog.add(label);
    inFlightCalls++;
    if (inFlightCalls > maxConcurrentCalls) {
      maxConcurrentCalls = inFlightCalls;
    }
    try {
      if (simulatedDelay != null) {
        await Future<void>.delayed(simulatedDelay!);
      }
    } finally {
      inFlightCalls--;
    }
  }

  @override
  void addListener(WindowListener listener) => listeners.add(listener);

  @override
  void removeListener(WindowListener listener) => listeners.remove(listener);

  @override
  Future<void> ensureInitialized() async {
    initialized = true;
  }

  @override
  Future<void> waitUntilReadyToShow(
    WindowOptions options,
    FutureOr<void> Function() callback,
  ) async {
    if (options.size != null) {
      bounds = Rect.fromLTWH(
        bounds.left,
        bounds.top,
        options.size!.width,
        options.size!.height,
      );
    }
    minimumSize = options.minimumSize;
    await callback();
  }

  @override
  Future<void> setPreventClose(bool prevent) async {
    preventClose = prevent;
  }

  @override
  Future<Rect> getBounds() async => bounds;

  @override
  Future<void> setBounds(Rect? nextBounds, {Offset? position, Size? size}) async {
    await _step('setBounds');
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
    await _step('show');
    visible = true;
    minimized = false;
    showCalls++;
  }

  @override
  Future<void> focus() async {
    await _step('focus');
    focusCalls++;
  }

  @override
  Future<void> hide() async {
    await _step('hide');
    visible = false;
    hideCalls++;
  }

  @override
  Future<void> setMinimumSize(Size size) async {
    await _step('setMinimumSize');
    minimumSize = size;
  }

  @override
  Future<void> setMaximumSize(Size size) async {
    await _step('setMaximumSize');
    maximumSize = size;
  }

  @override
  Future<void> setResizable(bool nextResizable) async {
    await _step('setResizable');
    resizable = nextResizable;
  }

  @override
  Future<void> setAlwaysOnTop(bool nextAlwaysOnTop) async {
    await _step('setAlwaysOnTop');
    alwaysOnTop = nextAlwaysOnTop;
  }

  @override
  Future<void> setSkipTaskbar(bool nextSkipTaskbar) async {
    await _step('setSkipTaskbar');
    skipTaskbar = nextSkipTaskbar;
  }

  @override
  Future<void> setAsFrameless() async {
    await _step('setAsFrameless');
    frameless = true;
  }

  @override
  Future<void> setTitleBarStyle(TitleBarStyle style) async {
    await _step('setTitleBarStyle');
    titleBarStyle = style;
    frameless = false;
  }

  @override
  Future<void> unmaximize() async {
    await _step('unmaximize');
    maximized = false;
    unmaximizeCalls++;
  }

  @override
  Future<void> restore() async {
    await _step('restore');
    minimized = false;
    restoreCalls++;
  }

  @override
  Future<void> center() async {
    await _step('center');
    centerCalls++;
  }

  @override
  double getDevicePixelRatio() => 1.0;

  @override
  Rect? getPrimaryWorkArea() => workArea;

  @override
  Future<void> destroy() async {
    destroyCalls++;
  }
}

class _FakeHotkeyBackend implements HotkeyBackend {
  final List<ParsedHotkey> registeredHistory = <ParsedHotkey>[];
  int unregisterCalls = 0;
  int disposeCalls = 0;
  VoidCallback? activeCallback;

  @override
  Future<bool> register(ParsedHotkey hotkey, VoidCallback onPressed) async {
    registeredHistory.add(hotkey);
    activeCallback = onPressed;
    return true;
  }

  @override
  Future<void> unregister() async {
    unregisterCalls++;
    activeCallback = null;
  }

  @override
  Future<void> dispose() async {
    disposeCalls++;
    activeCallback = null;
  }
}

class _InMemoryAutostartBackend implements AutostartRegistryBackend {
  String? stored;
  int writeCalls = 0;
  int deleteCalls = 0;

  @override
  Future<String?> readValue() async => stored;

  @override
  Future<void> writeValue(String command) async {
    writeCalls++;
    stored = command;
  }

  @override
  Future<void> deleteValue() async {
    deleteCalls++;
    stored = null;
  }
}

void main() {
  group('WindowBoundsStore & WindowShellController', () {
    test('persists, restores, clamps min size 380x640, and handles corrupt JSON',
        () async {
      final Directory tmpDir = await Directory.systemTemp.createTemp('gungnir_wb_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File file = File('${tmpDir.path}${Platform.pathSeparator}bounds.json');
      final WindowBoundsStore store = WindowBoundsStore(file: file);

      expect(await store.load(), isNull);

      await file.writeAsString('{broken json');
      expect(await store.load(), isNull);

      await file.writeAsString('{"width": -5, "height": 700}');
      expect(await store.load(), isNull);

      await store.save(
        const DesktopWindowBounds(
          x: -32000,
          y: -32000,
          width: 200,
          height: 300,
        ),
      );
      final DesktopWindowBounds? restored = await store.load();
      expect(restored, isNotNull);
      expect(restored!.x, isNull);
      expect(restored.y, isNull);
      expect(restored.width, AppTokens.minWindowSize.width);
      expect(restored.height, AppTokens.minWindowSize.height);

      await store.save(
        const DesktopWindowBounds(x: 150, y: 80, width: 960, height: 780),
      );
      final DesktopWindowBounds? validRestored = await store.load();
      expect(validRestored, const DesktopWindowBounds(x: 150, y: 80, width: 960, height: 780));
    });

    test('close hides to tray without calling exitUi when minimizeToTray is true',
        () async {
      final Directory tmpDir = await Directory.systemTemp.createTemp('gungnir_wc_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final _FakeWindowAdapter adapter = _FakeWindowAdapter();
      int exitUiCalls = 0;
      bool minimizeToTray = true;

      final WindowShellController shell = WindowShellController(
        adapter: adapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        shouldMinimizeToTray: () => minimizeToTray,
        onExitUi: () async => exitUiCalls++,
        saveDebounce: const Duration(milliseconds: 10),
      );

      await shell.initialize(title: 'Gungnir VPN');
      expect(adapter.initialized, isTrue);
      expect(adapter.preventClose, isTrue);
      expect(adapter.minimumSize, AppTokens.minWindowSize);
      expect(adapter.bounds.size, AppTokens.defaultWindowSize);
      expect(adapter.showCalls, 1);

      adapter.bounds = const Rect.fromLTWH(210, 140, 1000, 800);
      shell.onWindowClose();
      await Future<void>.delayed(const Duration(milliseconds: 30));

      expect(adapter.hideCalls, 1);
      expect(adapter.visible, isFalse);
      expect(exitUiCalls, 0);

      // Saved bounds on close
      final DesktopWindowBounds? saved =
          await WindowBoundsStore(file: boundsFile).load();
      expect(saved, const DesktopWindowBounds(x: 210, y: 140, width: 1000, height: 800));

      // Toggle visibility brings window back
      await shell.toggleVisibility();
      expect(adapter.visible, isTrue);
      expect(adapter.showCalls, 2);

      // Explicit exit UI releases preventClose and calls exit callback
      await shell.exitUiOnly();
      expect(adapter.preventClose, isFalse);
      expect(exitUiCalls, 1);

      shell.dispose();
    });

    test(
        'WindowMode main <-> flyout switches single window, preserves main bounds, positions inside workArea, and restores main chrome',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_flyout_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final _FakeWindowAdapter adapter = _FakeWindowAdapter();
      adapter.workArea = const Rect.fromLTRB(0, 0, 1920, 1032);
      final List<WindowMode> modeHistory = <WindowMode>[];

      final WindowShellController shell = WindowShellController(
        adapter: adapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        onModeChanged: modeHistory.add,
        saveDebounce: const Duration(milliseconds: 10),
      );

      await shell.initialize(title: 'Gungnir VPN');
      adapter.bounds = const Rect.fromLTWH(240, 160, 540, 780);

      // Left-click / showFlyout while main is open switches to 320x420 flyout
      // and saves main bounds first.
      await shell.toggleFlyout();

      expect(shell.mode, WindowMode.flyout);
      expect(modeHistory, <WindowMode>[WindowMode.flyout]);
      expect(adapter.visible, isTrue);
      expect(adapter.frameless, isTrue);
      expect(adapter.resizable, isFalse);
      expect(adapter.alwaysOnTop, isTrue);
      expect(adapter.skipTaskbar, isTrue);
      expect(adapter.minimumSize, AppTokens.flyoutWindowSize);
      expect(adapter.maximumSize, AppTokens.flyoutWindowSize);
      expect(adapter.bounds.size, AppTokens.flyoutWindowSize);
      expect(
        adapter.bounds.left,
        1920 - AppTokens.flyoutWindowSize.width - AppTokens.flyoutScreenMargin,
      );
      expect(
        adapter.bounds.top,
        1032 - AppTokens.flyoutWindowSize.height - AppTokens.flyoutScreenMargin,
      );
      expect(
        await WindowBoundsStore(file: boundsFile).load(),
        const DesktopWindowBounds(x: 240, y: 160, width: 540, height: 780),
      );

      // Moving/closing while in flyout must never overwrite main bounds with 320x420.
      shell.onWindowMoved();
      shell.onWindowResized();
      await shell.persistBoundsNow();
      expect(
        await WindowBoundsStore(file: boundsFile).load(),
        const DesktopWindowBounds(x: 240, y: 160, width: 540, height: 780),
      );

      // Second tray left-click while flyout is visible hides it.
      await shell.toggleFlyout();
      expect(adapter.visible, isFalse);
      expect(shell.mode, WindowMode.flyout);

      // Show main window restores standard chrome, flags, min size, and saved bounds.
      await shell.showMainWindow();
      expect(shell.mode, WindowMode.main);
      expect(modeHistory, <WindowMode>[WindowMode.flyout, WindowMode.main]);
      expect(adapter.visible, isTrue);
      expect(adapter.frameless, isFalse);
      expect(adapter.titleBarStyle, TitleBarStyle.normal);
      expect(adapter.resizable, isTrue);
      expect(adapter.alwaysOnTop, isFalse);
      expect(adapter.skipTaskbar, isFalse);
      expect(adapter.minimumSize, AppTokens.minWindowSize);
      expect(adapter.maximumSize, Size.infinite);
      expect(adapter.bounds, const Rect.fromLTWH(240, 160, 540, 780));

      shell.dispose();
    });

    test(
        'fast double toggleFlyout without awaiting first Future does not run parallel transitions or corrupt mode/bounds',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_dblclick_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final _FakeWindowAdapter adapter = _FakeWindowAdapter();
      adapter.workArea = const Rect.fromLTRB(0, 0, 1920, 1040);
      final List<WindowMode> modeHistory = <WindowMode>[];

      final WindowShellController shell = WindowShellController(
        adapter: adapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        onModeChanged: modeHistory.add,
        waitForFrame: () async {
          await Future<void>.delayed(const Duration(milliseconds: 5));
        },
      );

      await shell.initialize(title: 'Gungnir VPN');
      adapter.bounds = const Rect.fromLTWH(220, 140, 520, 760);
      adapter.simulatedDelay = const Duration(milliseconds: 2);
      adapter.callLog.clear();
      adapter.maxConcurrentCalls = 0;

      // Fire two toggleFlyout calls back-to-back without awaiting the first.
      final Future<void> first = shell.toggleFlyout();
      expect(shell.isTransitioning, isTrue);
      final Future<void> second = shell.toggleFlyout();
      await Future.wait<void>(<Future<void>>[first, second]);

      expect(shell.isTransitioning, isFalse);
      expect(adapter.maxConcurrentCalls, 1);
      expect(shell.mode, WindowMode.flyout);
      expect(modeHistory, <WindowMode>[WindowMode.flyout]);
      expect(adapter.visible, isTrue);
      expect(adapter.bounds.size, AppTokens.flyoutWindowSize);
      expect(
        shell.mainBounds,
        const DesktopWindowBounds(x: 220, y: 140, width: 520, height: 760),
      );
      // Second call must have been ignored while in-flight, so show() ran once.
      expect(
        adapter.callLog.where((String e) => e == 'show').length,
        1,
      );

      shell.dispose();
    });

    test(
        'enforces strict hide -> setMinimumSize -> setBounds -> frame -> show order for main <-> flyout (including minimized main)',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_order_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      final _FakeWindowAdapter adapter = _FakeWindowAdapter();
      adapter.workArea = const Rect.fromLTRB(0, 0, 1920, 1040);
      final List<String> timeline = <String>[];

      final WindowShellController shell = WindowShellController(
        adapter: adapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        onModeChanged: (WindowMode m) => timeline.add('mode:${m.name}'),
        waitForFrame: () async {
          timeline.add('waitForFrame');
        },
      );

      await shell.initialize(title: 'Gungnir VPN');
      adapter.bounds = const Rect.fromLTWH(180, 120, 480, 740);
      // Persist normal bounds, then simulate minimized main window.
      await shell.persistBoundsNow();
      adapter.minimized = true;
      adapter.callLog.clear();
      timeline.clear();

      await shell.showFlyout();

      final List<String> flyoutCalls = adapter.callLog;
      final int hideIdx = flyoutCalls.indexOf('hide');
      final int restoreIdx = flyoutCalls.indexOf('restore');
      final int minSizeIdx = flyoutCalls.indexOf('setMinimumSize');
      final int maxSizeIdx = flyoutCalls.indexOf('setMaximumSize');
      final int framelessIdx = flyoutCalls.indexOf('setAsFrameless');
      final int boundsIdx = flyoutCalls.indexOf('setBounds');
      final int showIdx = flyoutCalls.indexOf('show');
      final int focusIdx = flyoutCalls.indexOf('focus');

      expect(hideIdx, 0);
      expect(restoreIdx, greaterThan(hideIdx));
      expect(minSizeIdx, greaterThan(restoreIdx));
      expect(maxSizeIdx, greaterThan(minSizeIdx));
      expect(framelessIdx, greaterThan(maxSizeIdx));
      expect(boundsIdx, greaterThan(framelessIdx));
      expect(showIdx, greaterThan(boundsIdx));
      expect(focusIdx, greaterThan(showIdx));
      expect(timeline, <String>['mode:flyout', 'waitForFrame']);
      expect(adapter.bounds.size, AppTokens.flyoutWindowSize);

      // Now verify flyout -> main strict order.
      adapter.callLog.clear();
      timeline.clear();
      await shell.showMainWindow();

      final List<String> mainCalls = adapter.callLog;
      final int mHideIdx = mainCalls.indexOf('hide');
      final int mMaxSizeIdx = mainCalls.indexOf('setMaximumSize');
      final int mResizableIdx = mainCalls.indexOf('setResizable');
      final int mMinSizeIdx = mainCalls.indexOf('setMinimumSize');
      final int mTitleBarIdx = mainCalls.indexOf('setTitleBarStyle');
      final int mBoundsIdx = mainCalls.indexOf('setBounds');
      final int mShowIdx = mainCalls.indexOf('show');
      final int mFocusIdx = mainCalls.indexOf('focus');

      expect(mHideIdx, 0);
      expect(mMaxSizeIdx, greaterThan(mHideIdx));
      expect(mResizableIdx, greaterThan(mMaxSizeIdx));
      expect(mMinSizeIdx, greaterThan(mResizableIdx));
      expect(mTitleBarIdx, greaterThan(mMinSizeIdx));
      expect(mBoundsIdx, greaterThan(mTitleBarIdx));
      expect(mShowIdx, greaterThan(mBoundsIdx));
      expect(mFocusIdx, greaterThan(mShowIdx));
      expect(timeline, <String>['mode:main', 'waitForFrame']);
      expect(adapter.maximumSize, Size.infinite);
      expect(adapter.minimumSize, AppTokens.minWindowSize);
      expect(adapter.bounds, const Rect.fromLTWH(180, 120, 480, 740));

      shell.dispose();
    });

    test(
        'onWindowBlur hides flyout and enforces 250ms tray-click debounce without hiding main window',
        () async {
      final Directory tmpDir =
          await Directory.systemTemp.createTemp('gungnir_blur_');
      addTearDown(() => tmpDir.delete(recursive: true));
      final File boundsFile =
          File('${tmpDir.path}${Platform.pathSeparator}bounds.json');

      DateTime now = DateTime.utc(2026, 12, 6, 12, 0, 0);
      final _FakeWindowAdapter adapter = _FakeWindowAdapter();

      final WindowShellController shell = WindowShellController(
        adapter: adapter,
        boundsStore: WindowBoundsStore(file: boundsFile),
        clock: () => now,
        flyoutBlurHideDebounce: const Duration(milliseconds: 250),
      );

      await shell.initialize(title: 'Gungnir VPN');
      // Blur in main mode does NOT hide main window.
      shell.onWindowBlur();
      await Future<void>.delayed(Duration.zero);
      expect(adapter.visible, isTrue);
      expect(adapter.hideCalls, 0);

      // Switch to flyout mode.
      await shell.showFlyout();
      expect(adapter.visible, isTrue);
      expect(shell.mode, WindowMode.flyout);

      // Losing focus hides flyout automatically.
      final int hideCallsBeforeBlur = adapter.hideCalls;
      shell.onWindowBlur();
      await Future<void>.delayed(Duration.zero);
      expect(adapter.visible, isFalse);
      expect(adapter.hideCalls, hideCallsBeforeBlur + 1);

      // Tray left-click within 100 ms (< 250 ms debounce) must NOT reopen flyout.
      now = now.add(const Duration(milliseconds: 100));
      await shell.toggleFlyout();
      expect(adapter.visible, isFalse);

      // Explicit showMainWindow is NOT blocked by blur debounce.
      await shell.showMainWindow();
      expect(adapter.visible, isTrue);
      expect(shell.mode, WindowMode.main);

      // Enter flyout again, blur-hide, then click after >= 250 ms reopens flyout.
      await shell.showFlyout();
      expect(adapter.visible, isTrue);
      shell.onWindowBlur();
      await Future<void>.delayed(Duration.zero);
      expect(adapter.visible, isFalse);

      now = now.add(const Duration(milliseconds: 260));
      await shell.toggleFlyout();
      expect(adapter.visible, isTrue);
      expect(shell.mode, WindowMode.flyout);

      shell.dispose();
    });

    test('computeFlyoutBounds respects custom workArea and margin bounds', () {
      // Bottom taskbar work area
      final Rect r1 = computeFlyoutBounds(
        const Rect.fromLTRB(0, 0, 1920, 1040),
      );
      expect(r1, const Rect.fromLTWH(1590, 610, 320, 420));

      // Top/left taskbar offset work area
      final Rect r2 = computeFlyoutBounds(
        const Rect.fromLTRB(64, 48, 1280, 720),
        margin: 12,
      );
      expect(r2, const Rect.fromLTWH(948, 288, 320, 420));

      // Null fallback
      final Rect r3 = computeFlyoutBounds(null);
      expect(r3.size, AppTokens.flyoutWindowSize);
    });
  });

  group('ParsedHotkey & GlobalHotkeyController', () {
    test('parses Ctrl+Alt+V and enforces idempotency and negative validation',
        () async {
      final ParsedHotkey? defaultKey = ParsedHotkey.tryParse('Ctrl+Alt+V');
      expect(defaultKey, isNotNull);
      expect(defaultKey!.canonicalString, 'Ctrl+Alt+V');
      expect(defaultKey.virtualKey, 0x56);
      expect(defaultKey.modifiersMask & 0x0002, isNonZero); // MOD_CONTROL
      expect(defaultKey.modifiersMask & 0x0001, isNonZero); // MOD_ALT

      // Case-insensitive alias normalization
      expect(
        ParsedHotkey.tryParse('control + ALT + v'),
        defaultKey,
      );
      expect(
        ParsedHotkey.tryParse('Shift+Ctrl+F12')?.canonicalString,
        'Ctrl+Shift+F12',
      );

      // Negative cases
      expect(ParsedHotkey.tryParse(''), isNull);
      expect(ParsedHotkey.tryParse('   '), isNull);
      expect(ParsedHotkey.tryParse('Ctrl+Alt'), isNull);
      expect(ParsedHotkey.tryParse('V'), isNull);
      expect(ParsedHotkey.tryParse('Ctrl+A+B'), isNull);
      expect(ParsedHotkey.tryParse('Ctrl+UnknownKey'), isNull);

      final _FakeHotkeyBackend backend = _FakeHotkeyBackend();
      int triggerCount = 0;
      final GlobalHotkeyController controller = GlobalHotkeyController(
        backend: backend,
        onTriggered: () => triggerCount++,
      );

      expect(await controller.updateHotkey('Ctrl+Alt+V'), isTrue);
      // Idempotent repeat
      expect(await controller.updateHotkey('control+alt+v'), isTrue);
      expect(backend.registeredHistory.length, 1);

      backend.activeCallback?.call();
      expect(triggerCount, 1);

      // Invalid spec unregisters active hotkey
      expect(await controller.updateHotkey('invalid'), isFalse);
      expect(controller.activeHotkey, isNull);
      expect(backend.unregisterCalls, 1);

      await controller.dispose();
      expect(backend.disposeCalls, 1);
    });
  });

  group('AutostartHelper (HKCU Run)', () {
    test('quotes path, preserves idempotency, and rejects invalid paths',
        () async {
      expect(
        buildAutostartCommand(r'C:\Program Files\Gungnir\gungnir_vpn.exe'),
        '"C:\\Program Files\\Gungnir\\gungnir_vpn.exe" --minimized',
      );
      expect(() => buildAutostartCommand('   '), throwsArgumentError);
      expect(() => buildAutostartCommand('bad\npath.exe'), throwsArgumentError);

      final _InMemoryAutostartBackend backend = _InMemoryAutostartBackend();
      final AutostartHelper helper = AutostartHelper(backend: backend);

      expect(await helper.isEnabled(), isFalse);
      await helper.setEnabled(
        true,
        executablePath: r'C:\Program Files\Gungnir\gungnir_vpn.exe',
      );
      await helper.setEnabled(
        true,
        executablePath: r'C:\Program Files\Gungnir\gungnir_vpn.exe',
      );
      expect(backend.writeCalls, 1);
      expect(await helper.isEnabled(), isTrue);

      await helper.setEnabled(false);
      await helper.setEnabled(false);
      expect(backend.deleteCalls, 1);
      expect(await helper.isEnabled(), isFalse);
    });
  });
}
