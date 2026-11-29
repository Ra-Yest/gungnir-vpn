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
  Rect bounds = const Rect.fromLTWH(100, 120, 420, 760);
  Size? minimumSize;
  int showCalls = 0;
  int focusCalls = 0;
  int hideCalls = 0;
  int destroyCalls = 0;
  final List<WindowListener> listeners = <WindowListener>[];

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
