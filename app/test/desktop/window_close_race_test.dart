import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/desktop/window_bounds_store.dart';
import 'package:window_manager/window_manager.dart';

class _SlowSaveBoundsStore extends WindowBoundsStore {
  _SlowSaveBoundsStore({
    required this.saveStarted,
    required this.allowSaveFinish,
    this.throwOnSave = false,
  });

  final Completer<void> saveStarted;
  final Completer<void> allowSaveFinish;
  final bool throwOnSave;
  DesktopWindowBounds? savedBounds;

  @override
  Future<void> save(DesktopWindowBounds bounds) async {
    if (!saveStarted.isCompleted) {
      saveStarted.complete();
    }
    await allowSaveFinish.future;
    if (throwOnSave) {
      throw const FileSystemException('simulated disk failure');
    }
    savedBounds = bounds.normalized();
  }
}

class _TestWindowAdapter implements WindowPlatformAdapter {
  bool visible = true;
  int hideCalls = 0;
  Rect bounds = const Rect.fromLTWH(50, 60, 420, 760);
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
  Future<Rect> getBounds() async => bounds;

  @override
  Future<void> setBounds(Rect? nextBounds, {Offset? position, Size? size}) async {}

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

void main() {
  group('WindowShellController close-to-tray race & lifecycle safety', () {
    test('hides window before slow bounds save and evaluates minimizeToTray synchronously',
        () async {
      final Completer<void> saveStarted = Completer<void>();
      final Completer<void> allowSaveFinish = Completer<void>();
      final _SlowSaveBoundsStore store = _SlowSaveBoundsStore(
        saveStarted: saveStarted,
        allowSaveFinish: allowSaveFinish,
      );
      final _TestWindowAdapter adapter = _TestWindowAdapter();

      bool providerDisposed = false;
      int callbackReads = 0;

      final WindowShellController controller = WindowShellController(
        adapter: adapter,
        boundsStore: store,
        shouldMinimizeToTray: () {
          callbackReads++;
          if (providerDisposed) {
            throw StateError('ProviderContainer already disposed');
          }
          return true;
        },
      );

      await controller.initialize(title: 'Gungnir VPN');
      controller.onWindowClose();
      // Immediately dispose backing state right after synchronous onWindowClose().
      providerDisposed = true;

      // Wait only for microtasks: hideWindow must have completed even while save is blocked.
      await saveStarted.future;
      expect(callbackReads, 1);
      expect(adapter.hideCalls, 1);
      expect(adapter.visible, isFalse);

      allowSaveFinish.complete();
      await Future<void>.delayed(Duration.zero);
      expect(
        store.savedBounds,
        const DesktopWindowBounds(x: 50, y: 60, width: 420, height: 760),
      );

      controller.dispose();
      // Repeated dispose and post-dispose events are no-ops.
      controller.dispose();
      controller.onWindowClose();
      controller.onWindowMoved();
      await Future<void>.delayed(Duration.zero);
      expect(adapter.hideCalls, 1);
      expect(callbackReads, 1);
    });

    test('hides cleanly even when bounds persistence fails', () async {
      final Completer<void> saveStarted = Completer<void>();
      final Completer<void> allowSaveFinish = Completer<void>()..complete();
      final _SlowSaveBoundsStore store = _SlowSaveBoundsStore(
        saveStarted: saveStarted,
        allowSaveFinish: allowSaveFinish,
        throwOnSave: true,
      );
      final _TestWindowAdapter adapter = _TestWindowAdapter();

      final WindowShellController controller = WindowShellController(
        adapter: adapter,
        boundsStore: store,
        shouldMinimizeToTray: () => true,
      );

      await controller.initialize(title: 'Gungnir VPN');
      controller.onWindowClose();
      await saveStarted.future;
      await Future<void>.delayed(Duration.zero);

      expect(adapter.hideCalls, 1);
      expect(adapter.visible, isFalse);
      controller.dispose();
    });
  });
}
