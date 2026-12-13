import 'dart:async';
import 'dart:convert';
import 'dart:ffi' hide Size;
import 'dart:io';
import 'dart:math' as math;

import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';
import 'package:win32/win32.dart';
import 'package:window_manager/window_manager.dart';

import '../theme/tokens.dart';
import 'app_lifecycle_bridge.dart';

/// Single-window display mode for the Windows desktop shell.
enum WindowMode {
  main,
  flyout,
}

/// Queries the primary monitor's work area (excluding the Windows taskbar)
/// via Win32 `SystemParametersInfo(SPI_GETWORKAREA)` and converts physical
/// pixels into logical DIP coordinates using [devicePixelRatio].
Rect? queryPrimaryWorkArea({double devicePixelRatio = 1.0}) {
  if (!Platform.isWindows) {
    return null;
  }
  final double dpr = devicePixelRatio.isFinite && devicePixelRatio > 0
      ? devicePixelRatio
      : 1.0;
  final Pointer<RECT> rectPtr = calloc<RECT>();
  try {
    final int ok = SystemParametersInfo(SPI_GETWORKAREA, 0, rectPtr, 0);
    if (ok == 0) {
      return null;
    }
    final RECT rect = rectPtr.ref;
    return Rect.fromLTRB(
      rect.left / dpr,
      rect.top / dpr,
      rect.right / dpr,
      rect.bottom / dpr,
    );
  } finally {
    calloc.free(rectPtr);
  }
}

/// Computes flyout bounds anchored near the bottom-right corner of [workArea]
/// with [margin] logical pixels, guaranteed not to overlap the taskbar or
/// clip outside [workArea].
Rect computeFlyoutBounds(
  Rect? workArea, {
  Size flyoutSize = AppTokens.flyoutWindowSize,
  double margin = AppTokens.flyoutScreenMargin,
}) {
  final Rect area = (workArea != null &&
          workArea.width.isFinite &&
          workArea.height.isFinite &&
          workArea.width > 0 &&
          workArea.height > 0)
      ? workArea
      : const Rect.fromLTWH(0, 0, 1280, 720);
  final double maxLeft = math.max(area.left, area.right - flyoutSize.width);
  final double maxTop = math.max(area.top, area.bottom - flyoutSize.height);
  final double left =
      (area.right - flyoutSize.width - margin).clamp(area.left, maxLeft);
  final double top =
      (area.bottom - flyoutSize.height - margin).clamp(area.top, maxTop);
  return Rect.fromLTWH(left, top, flyoutSize.width, flyoutSize.height);
}

/// Persisted desktop window position and dimensions.
@immutable
class DesktopWindowBounds {
  const DesktopWindowBounds({
    this.x,
    this.y,
    required this.width,
    required this.height,
  });

  factory DesktopWindowBounds.defaults() => DesktopWindowBounds(
        width: AppTokens.defaultWindowSize.width,
        height: AppTokens.defaultWindowSize.height,
      );

  final double? x;
  final double? y;
  final double width;
  final double height;

  bool get hasPosition => x != null && y != null;

  Size get size => Size(width, height);

  Offset? get position => hasPosition ? Offset(x!, y!) : null;

  /// Normalizes raw bounds against [AppTokens.minWindowSize] and filters out
  /// Win32 minimized sentinel coordinates (`-32000`).
  DesktopWindowBounds normalized() {
    final double safeW = width.isFinite && width > 0
        ? width.clamp(AppTokens.minWindowSize.width, 8192.0)
        : AppTokens.defaultWindowSize.width;
    final double safeH = height.isFinite && height > 0
        ? height.clamp(AppTokens.minWindowSize.height, 8192.0)
        : AppTokens.defaultWindowSize.height;
    final bool validPos = x != null &&
        y != null &&
        x!.isFinite &&
        y!.isFinite &&
        x! > -10000 &&
        y! > -10000 &&
        x! < 16384 &&
        y! < 16384;
    return DesktopWindowBounds(
      x: validPos ? x : null,
      y: validPos ? y : null,
      width: safeW,
      height: safeH,
    );
  }

  Map<String, dynamic> toJson() => <String, dynamic>{
        if (x != null) 'x': x,
        if (y != null) 'y': y,
        'width': width,
        'height': height,
      };

  static DesktopWindowBounds? tryFromJson(Map<String, dynamic> json) {
    final Object? rawW = json['width'];
    final Object? rawH = json['height'];
    if (rawW is! num || rawH is! num) {
      return null;
    }
    final double w = rawW.toDouble();
    final double h = rawH.toDouble();
    if (!w.isFinite || !h.isFinite || w <= 0 || h <= 0) {
      return null;
    }
    final Object? rawX = json['x'];
    final Object? rawY = json['y'];
    final double? x = rawX is num && rawX.toDouble().isFinite
        ? rawX.toDouble()
        : null;
    final double? y = rawY is num && rawY.toDouble().isFinite
        ? rawY.toDouble()
        : null;
    return DesktopWindowBounds(x: x, y: y, width: w, height: h).normalized();
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is DesktopWindowBounds &&
            other.x == x &&
            other.y == y &&
            other.width == width &&
            other.height == height);
  }

  @override
  int get hashCode => Object.hash(x, y, width, height);
}

/// JSON file store for [DesktopWindowBounds] under `%LOCALAPPDATA%\GungnirVPN`.
class WindowBoundsStore {
  WindowBoundsStore({File? file}) : _fileOverride = file;

  final File? _fileOverride;

  File resolveFile() {
    if (_fileOverride != null) {
      return _fileOverride;
    }
    final String? localAppData = Platform.environment['LOCALAPPDATA'];
    final String? appData = Platform.environment['APPDATA'];
    final String baseDir = (localAppData != null && localAppData.isNotEmpty)
        ? localAppData
        : ((appData != null && appData.isNotEmpty)
            ? appData
            : Directory.systemTemp.path);
    return File('$baseDir${Platform.pathSeparator}GungnirVPN'
        '${Platform.pathSeparator}window_bounds.json');
  }

  Future<DesktopWindowBounds?> load() async {
    try {
      final File file = resolveFile();
      if (!await file.exists()) {
        return null;
      }
      final String raw = await file.readAsString();
      if (raw.trim().isEmpty) {
        return null;
      }
      final Object? decoded = jsonDecode(raw);
      if (decoded is! Map<String, dynamic>) {
        return null;
      }
      return DesktopWindowBounds.tryFromJson(decoded);
    } catch (_) {
      return null;
    }
  }

  Future<void> save(DesktopWindowBounds bounds) async {
    final DesktopWindowBounds normalized = bounds.normalized();
    final File file = resolveFile();
    await file.parent.create(recursive: true);
    await file.writeAsString(jsonEncode(normalized.toJson()));
  }
}

/// Abstraction over `window_manager` for unit testing.
abstract class WindowPlatformAdapter {
  Future<void> ensureInitialized();

  Future<void> waitUntilReadyToShow(
    WindowOptions options,
    FutureOr<void> Function() callback,
  );

  Future<void> setPreventClose(bool preventClose);

  Future<Rect> getBounds();

  Future<void> setBounds(Rect? bounds, {Offset? position, Size? size});

  Future<bool> isVisible();

  Future<bool> isMinimized();

  Future<bool> isMaximized();

  Future<void> show();

  Future<void> focus();

  Future<void> hide();

  Future<void> setMinimumSize(Size size);

  Future<void> setMaximumSize(Size size);

  Future<void> setResizable(bool resizable);

  Future<void> setAlwaysOnTop(bool alwaysOnTop);

  Future<void> setSkipTaskbar(bool skipTaskbar);

  Future<void> setAsFrameless();

  Future<void> setTitleBarStyle(TitleBarStyle style);

  Future<void> unmaximize();

  Future<void> restore();

  Future<void> center();

  double getDevicePixelRatio();

  Rect? getPrimaryWorkArea();

  Future<void> destroy();

  void addListener(WindowListener listener);

  void removeListener(WindowListener listener);
}

/// Production [WindowPlatformAdapter] backed by [WindowManager.instance].
class WindowManagerPlatformAdapter implements WindowPlatformAdapter {
  WindowManagerPlatformAdapter([WindowManager? instance])
      : _windowManager = instance ?? WindowManager.instance;

  final WindowManager _windowManager;

  @override
  Future<void> ensureInitialized() => _windowManager.ensureInitialized();

  @override
  Future<void> waitUntilReadyToShow(
    WindowOptions options,
    FutureOr<void> Function() callback,
  ) {
    return _windowManager.waitUntilReadyToShow(options, callback);
  }

  @override
  Future<void> setPreventClose(bool preventClose) =>
      _windowManager.setPreventClose(preventClose);

  @override
  Future<Rect> getBounds() => _windowManager.getBounds();

  @override
  Future<void> setBounds(Rect? bounds, {Offset? position, Size? size}) =>
      _windowManager.setBounds(bounds, position: position, size: size);

  @override
  Future<bool> isVisible() => _windowManager.isVisible();

  @override
  Future<bool> isMinimized() => _windowManager.isMinimized();

  @override
  Future<bool> isMaximized() => _windowManager.isMaximized();

  @override
  Future<void> show() => _windowManager.show();

  @override
  Future<void> focus() => _windowManager.focus();

  @override
  Future<void> hide() => _windowManager.hide();

  @override
  Future<void> setMinimumSize(Size size) => _windowManager.setMinimumSize(size);

  @override
  Future<void> setMaximumSize(Size size) {
    // window_manager's Windows C++ SetMaximumSize casts width/height directly
    // to LONG without checking isFinite, turning double.infinity into INT_MIN
    // and breaking WM_GETMINMAXINFO. Clamp non-finite bounds to a large safe
    // logical size so unconstrained main resizing works properly.
    final Size safeSize = Size(
      size.width.isFinite ? size.width : 16384.0,
      size.height.isFinite ? size.height : 16384.0,
    );
    return _windowManager.setMaximumSize(safeSize);
  }

  @override
  Future<void> setResizable(bool resizable) =>
      _windowManager.setResizable(resizable);

  @override
  Future<void> setAlwaysOnTop(bool alwaysOnTop) =>
      _windowManager.setAlwaysOnTop(alwaysOnTop);

  @override
  Future<void> setSkipTaskbar(bool skipTaskbar) =>
      _windowManager.setSkipTaskbar(skipTaskbar);

  @override
  Future<void> setAsFrameless() => _windowManager.setAsFrameless();

  @override
  Future<void> setTitleBarStyle(TitleBarStyle style) =>
      _windowManager.setTitleBarStyle(style);

  @override
  Future<void> unmaximize() => _windowManager.unmaximize();

  @override
  Future<void> restore() => _windowManager.restore();

  @override
  Future<void> center() => _windowManager.center();

  @override
  double getDevicePixelRatio() => _windowManager.getDevicePixelRatio();

  @override
  Rect? getPrimaryWorkArea() =>
      queryPrimaryWorkArea(devicePixelRatio: getDevicePixelRatio());

  @override
  Future<void> destroy() => _windowManager.destroy();

  @override
  void addListener(WindowListener listener) =>
      _windowManager.addListener(listener);

  @override
  void removeListener(WindowListener listener) =>
      _windowManager.removeListener(listener);
}

/// Manages Windows desktop window lifecycle, single-window `main` ↔ `flyout`
/// (`320x420`) mode switching, minimum/default size (`420x760`, min `380x640`),
/// bounds persistence, blur-to-hide debounce, and close-to-tray behavior.
class WindowShellController with WindowListener {
  WindowShellController({
    WindowPlatformAdapter? adapter,
    WindowBoundsStore? boundsStore,
    bool Function()? shouldMinimizeToTray,
    Future<void> Function()? onBeginExit,
    Future<void> Function()? onExitUi,
    ValueChanged<WindowMode>? onModeChanged,
    DateTime Function()? clock,
    Future<void> Function()? waitForFrame,
    Duration saveDebounce = const Duration(milliseconds: 250),
    Duration flyoutBlurHideDebounce = const Duration(milliseconds: 250),
  })  : _adapter = adapter ?? WindowManagerPlatformAdapter(),
        _boundsStore = boundsStore ?? WindowBoundsStore(),
        _shouldMinimizeToTray = shouldMinimizeToTray ?? (() => true),
        _onBeginExit = onBeginExit,
        _onExitUi = onExitUi,
        _onModeChanged = onModeChanged,
        _clock = clock ?? DateTime.now,
        _waitForFrameOverride = waitForFrame,
        _saveDebounce = saveDebounce,
        _flyoutBlurHideDebounce = flyoutBlurHideDebounce;

  final WindowPlatformAdapter _adapter;
  final WindowBoundsStore _boundsStore;
  final bool Function() _shouldMinimizeToTray;
  final Future<void> Function()? _onBeginExit;
  final Future<void> Function()? _onExitUi;
  final ValueChanged<WindowMode>? _onModeChanged;
  final DateTime Function() _clock;
  final Future<void> Function()? _waitForFrameOverride;
  final Duration _saveDebounce;
  final Duration _flyoutBlurHideDebounce;

  Timer? _saveTimer;
  Future<void> _transitionChain = Future<void>.value();
  Future<void> _saveChain = Future<void>.value();
  WindowMode _mode = WindowMode.main;
  DesktopWindowBounds? _mainBounds;
  DateTime? _lastFlyoutBlurHideAt;
  int _pendingTransitions = 0;
  bool _isTransitioning = false;
  bool _initialized = false;
  bool _isExiting = false;
  bool _exitCompleted = false;
  bool _inExitCallback = false;
  bool _disposed = false;
  Future<void>? _exitFuture;

  WindowMode get mode => _mode;

  DesktopWindowBounds? get mainBounds => _mainBounds;

  @visibleForTesting
  bool get isTransitioning => _isTransitioning || _pendingTransitions > 0;

  @visibleForTesting
  Future<void> waitForIdle() async {
    while (true) {
      final Future<void>? transition =
          _inExitCallback ? null : _transitionChain;
      final Future<void> save = _saveChain;
      await Future.wait<void>(<Future<void>>[
        if (transition != null) transition.catchError((Object _) {}),
        save.catchError((Object _) {}),
      ]);
      if ((transition == null || identical(transition, _transitionChain)) &&
          identical(save, _saveChain)) {
        break;
      }
    }
  }

  Future<void> _saveBoundsSerialized(DesktopWindowBounds bounds) {
    final Completer<void> done = Completer<void>();
    _saveChain = _saveChain.catchError((Object _) {}).then((_) async {
      try {
        await _boundsStore.save(bounds);
      } catch (_) {
        // Non-fatal: failing to persist bounds must never disrupt UI operation.
      } finally {
        if (!done.isCompleted) {
          done.complete();
        }
      }
    });
    return done.future;
  }

  Future<T> _runTransition<T>(Future<T> Function() action) {
    final Completer<T> done = Completer<T>();
    _pendingTransitions++;
    _transitionChain =
        _transitionChain.catchError((Object _) {}).then((_) async {
      _isTransitioning = true;
      try {
        done.complete(await action());
      } catch (e, st) {
        done.completeError(e, st);
      } finally {
        _pendingTransitions--;
        if (_pendingTransitions == 0) {
          _isTransitioning = false;
        }
      }
    });
    return done.future;
  }

  Future<void> _waitForFrame() async {
    final Future<void> Function()? override = _waitForFrameOverride;
    if (override != null) {
      await override();
      return;
    }
    try {
      final SchedulerBinding binding = SchedulerBinding.instance;
      if (binding is! WidgetsFlutterBinding) {
        return;
      }
      if (!binding.framesEnabled) {
        binding.scheduleForcedFrame();
      }
      await binding.endOfFrame.timeout(
        const Duration(milliseconds: 64),
        onTimeout: () {},
      );
    } catch (_) {
      // Pure Dart unit tests without an initialized binding.
    }
  }

  Future<void> _resetMinimizedOrMaximizedWhileHidden() async {
    final bool wasMaximized = await _adapter.isMaximized();
    if (wasMaximized) {
      await _adapter.unmaximize();
    }
    final bool wasMinimized = await _adapter.isMinimized();
    if (wasMinimized) {
      await _adapter.restore();
    }
    if (wasMaximized || wasMinimized) {
      // SC_RESTORE uses PostMessage on Windows and can re-show the window;
      // ensure it stays hidden before resizing/restyling.
      await _adapter.hide();
    }
  }

  void _setMode(WindowMode next) {
    if (_mode == next) {
      return;
    }
    _mode = next;
    _onModeChanged?.call(next);
  }

  Future<void> initialize({
    required String title,
    bool startMinimized = false,
  }) async {
    if (_initialized) {
      return;
    }
    _initialized = true;
    await _adapter.ensureInitialized();
    _adapter.addListener(this);

    final DesktopWindowBounds? saved = await _boundsStore.load();
    final DesktopWindowBounds initial = saved ?? DesktopWindowBounds.defaults();
    _mainBounds = initial;
    _setMode(WindowMode.main);

    final WindowOptions options = WindowOptions(
      size: initial.size,
      minimumSize: AppTokens.minWindowSize,
      center: !initial.hasPosition,
      title: title,
    );

    await _adapter.waitUntilReadyToShow(options, () async {
      await _adapter.setPreventClose(true);
      if (initial.hasPosition) {
        await _adapter.setBounds(
          null,
          position: initial.position,
          size: initial.size,
        );
      }
      if (startMinimized) {
        await _adapter.hide();
      } else {
        await _adapter.show();
        await _adapter.focus();
      }
    });
  }

  /// Restores standard `main` window chrome, size constraints, and saved bounds.
  Future<void> showMainWindow() {
    if (_disposed || _isExiting) {
      return Future<void>.value();
    }
    return _runTransition<void>(_showMainWindowInternal);
  }

  Future<void> _showMainWindowInternal() async {
    if (_disposed || _isExiting) {
      return;
    }
    _lastFlyoutBlurHideAt = null;
    if (_mode != WindowMode.main) {
      await _adapter.hide();
      await _resetMinimizedOrMaximizedWhileHidden();
      await _adapter.setMaximumSize(Size.infinite);
      await _adapter.setResizable(true);
      await _adapter.setMinimumSize(AppTokens.minWindowSize);
      await _adapter.setTitleBarStyle(TitleBarStyle.normal);
      await _adapter.setSkipTaskbar(false);
      await _adapter.setAlwaysOnTop(false);

      final DesktopWindowBounds target =
          (_mainBounds ?? DesktopWindowBounds.defaults()).normalized();
      if (target.hasPosition) {
        await _adapter.setBounds(
          null,
          position: target.position,
          size: target.size,
        );
      } else {
        await _adapter.setBounds(null, size: target.size);
        await _adapter.center();
      }
      _setMode(WindowMode.main);
      await _waitForFrame();
    } else if (await _adapter.isMinimized()) {
      await _adapter.restore();
    }
    await _adapter.show();
    await _adapter.focus();
    await _adapter.setAlwaysOnTop(false);
  }

  /// Backward-compatible alias that opens and focuses the `main` window.
  Future<void> showWindow() => showMainWindow();

  Future<void> _enterFlyoutInternal() async {
    if (_disposed || _isExiting) {
      return;
    }
    _lastFlyoutBlurHideAt = null;
    _saveTimer?.cancel();
    _saveTimer = null;

    if (_mode == WindowMode.flyout &&
        await _adapter.isVisible() &&
        !(await _adapter.isMinimized())) {
      await _adapter.focus();
      await _adapter.setAlwaysOnTop(true);
      return;
    }

    if (_mode == WindowMode.main) {
      final DesktopWindowBounds? captured = await _captureCurrentBounds();
      await _adapter.hide();
      await _resetMinimizedOrMaximizedWhileHidden();
      if (captured != null) {
        _mainBounds = captured;
        await _saveBoundsSerialized(captured);
      }
    } else {
      await _adapter.hide();
      await _resetMinimizedOrMaximizedWhileHidden();
    }

    await _adapter.setMinimumSize(AppTokens.flyoutWindowSize);
    await _adapter.setMaximumSize(AppTokens.flyoutWindowSize);
    await _adapter.setResizable(false);
    await _adapter.setAsFrameless();
    await _adapter.setSkipTaskbar(true);
    await _adapter.setAlwaysOnTop(true);

    final Rect flyoutRect = computeFlyoutBounds(_adapter.getPrimaryWorkArea());
    await _adapter.setBounds(flyoutRect);

    _setMode(WindowMode.flyout);
    await _waitForFrame();

    await _adapter.show();
    await _adapter.focus();
    await _adapter.setAlwaysOnTop(true);
  }

  /// Switches the single window into compact `320x420` tray `flyout` mode.
  Future<void> showFlyout() {
    if (_disposed || _isExiting) {
      return Future<void>.value();
    }
    return _runTransition<void>(_enterFlyoutInternal);
  }

  /// Handles tray left-click: toggles `flyout` visibility, suppressing
  /// concurrent clicks during an active transition and immediate reopen within
  /// [flyoutBlurHideDebounce] after a blur-hide.
  Future<void> toggleFlyout() {
    if (_disposed || _isExiting || isTransitioning) {
      return Future<void>.value();
    }
    return _runTransition<void>(() async {
      if (_disposed || _isExiting) {
        return;
      }
      if (_mode == WindowMode.flyout && _lastFlyoutBlurHideAt != null) {
        final Duration elapsed = _clock().difference(_lastFlyoutBlurHideAt!);
        if (elapsed >= Duration.zero && elapsed < _flyoutBlurHideDebounce) {
          _lastFlyoutBlurHideAt = null;
          return;
        }
      }

      final bool visible = await _adapter.isVisible();
      final bool minimized = await _adapter.isMinimized();
      if (_mode == WindowMode.flyout && visible && !minimized) {
        _lastFlyoutBlurHideAt = null;
        await _adapter.hide();
        return;
      }

      await _enterFlyoutInternal();
    });
  }

  Future<void> hideWindow() {
    if (_disposed) {
      return Future<void>.value();
    }
    return _runTransition<void>(() async {
      if (_disposed) {
        return;
      }
      await _adapter.hide();
    });
  }

  Future<void> toggleVisibility() {
    if (_disposed || _isExiting || isTransitioning) {
      return Future<void>.value();
    }
    return _runTransition<void>(() async {
      if (_disposed || _isExiting) {
        return;
      }
      final bool visible = await _adapter.isVisible();
      final bool minimized = await _adapter.isMinimized();
      if (visible && !minimized) {
        await _adapter.hide();
      } else {
        await _showMainWindowInternal();
      }
    });
  }

  Future<DesktopWindowBounds?> _captureCurrentBounds() async {
    if (_disposed || _mode != WindowMode.main) {
      return null;
    }
    try {
      final bool minimized = await _adapter.isMinimized();
      final bool maximized = await _adapter.isMaximized();
      if (minimized || maximized) {
        return null;
      }
      final Rect rect = await _adapter.getBounds();
      return DesktopWindowBounds(
        x: rect.left,
        y: rect.top,
        width: rect.width,
        height: rect.height,
      ).normalized();
    } catch (_) {
      return null;
    }
  }

  Future<void> persistBoundsNow() async {
    if (_disposed || isTransitioning) {
      return;
    }
    await _persistBoundsInternal();
  }

  Future<void> _persistBoundsInternal() async {
    if (_disposed) {
      return;
    }
    final DesktopWindowBounds? bounds = _mode == WindowMode.main
        ? await _captureCurrentBounds()
        : _mainBounds;
    if (bounds == null || _disposed) {
      return;
    }
    if (_mode == WindowMode.main) {
      _mainBounds = bounds;
    }
    await _saveBoundsSerialized(bounds);
  }

  void _scheduleSaveBounds() {
    if (_disposed || _isExiting || isTransitioning || _mode != WindowMode.main) {
      return;
    }
    _saveTimer?.cancel();
    _saveTimer = Timer(_saveDebounce, () {
      if (!_disposed &&
          !_isExiting &&
          !isTransitioning &&
          _mode == WindowMode.main) {
        unawaited(persistBoundsNow());
      }
    });
  }

  @override
  void onWindowMoved() {
    _scheduleSaveBounds();
  }

  @override
  void onWindowResized() {
    _scheduleSaveBounds();
  }

  @override
  void onWindowBlur() {
    if (_disposed ||
        _isExiting ||
        isTransitioning ||
        _mode != WindowMode.flyout) {
      return;
    }
    _lastFlyoutBlurHideAt = _clock();
    unawaited(_handleFlyoutBlur());
  }

  Future<void> _handleFlyoutBlur() {
    return _runTransition<void>(() async {
      if (_disposed || _isExiting || _mode != WindowMode.flyout) {
        return;
      }
      try {
        if (await _adapter.isVisible()) {
          await _adapter.hide();
        }
      } catch (_) {
        // Non-fatal: ignore transient window handle errors during hide.
      }
    });
  }

  @override
  void onWindowClose() {
    if (_disposed || _isExiting) {
      return;
    }
    unawaited(_handleWindowClose());
  }

  Future<void> _handleWindowClose() {
    if (_disposed || _isExiting) {
      return Future<void>.value();
    }
    // Evaluate minimize-to-tray synchronously before any await so callers backed
    // by a ProviderContainer cannot observe post-dispose reads.
    final bool minimizeToTray = _shouldMinimizeToTray();
    if (!minimizeToTray) {
      return exitUiOnly();
    }
    return _runTransition<void>(() async {
      if (_disposed || _isExiting) {
        return;
      }
      final DesktopWindowBounds? bounds = await _captureCurrentBounds();
      if (_disposed || _isExiting) {
        return;
      }
      await _adapter.hide();
      if (bounds != null && !_disposed) {
        _mainBounds = bounds;
        await _saveBoundsSerialized(bounds);
      }
    });
  }

  Future<void> _notifyBeginExit() async {
    try {
      final Future<void> Function()? callback = _onBeginExit;
      if (callback != null) {
        await callback();
      } else {
        await MethodChannelAppLifecycleAdapter().beginShutdown();
      }
    } on Object {
      // Non-fatal: failing to notify native must never block UI exit.
    }
  }

  /// Exits the UI cleanly without stopping the privileged background service.
  Future<void> exitUiOnly() {
    if (_disposed) {
      return Future<void>.value();
    }
    if (_isExiting) {
      return _exitFuture ?? Future<void>.value();
    }
    _isExiting = true;
    _saveTimer?.cancel();
    _saveTimer = null;
    // Notify the native runner before awaiting bounds persistence so any
    // relaunch during slow disk I/O waits for shutdown rather than activating a
    // terminating UI process.
    final Future<void> notifyFuture = _notifyBeginExit();
    final Future<void> future = _runTransition<void>(() async {
      await notifyFuture;
      await _exitUiOnlyInternal();
    });
    _exitFuture = future;
    return future;
  }

  Future<void> _exitUiOnlyInternal() async {
    if (_disposed || _exitCompleted) {
      return;
    }
    _exitCompleted = true;
    await _persistBoundsInternal();
    await _adapter.setPreventClose(false);
    final Future<void> Function()? exitCallback = _onExitUi;
    if (exitCallback != null) {
      _inExitCallback = true;
      try {
        await exitCallback();
      } finally {
        _inExitCallback = false;
      }
    } else {
      await _adapter.destroy();
    }
  }

  void dispose() {
    _disposed = true;
    _saveTimer?.cancel();
    _saveTimer = null;
    if (_initialized) {
      _adapter.removeListener(this);
      _initialized = false;
    }
  }

  Future<void> disposeAsync() async {
    dispose();
    await waitForIdle();
  }
}
