import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import '../theme/tokens.dart';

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
  Future<void> destroy() => _windowManager.destroy();

  @override
  void addListener(WindowListener listener) =>
      _windowManager.addListener(listener);

  @override
  void removeListener(WindowListener listener) =>
      _windowManager.removeListener(listener);
}

/// Manages Windows desktop window lifecycle, minimum/default size (`420x760`,
/// min `380x640`), bounds persistence, and close-to-tray behavior.
class WindowShellController with WindowListener {
  WindowShellController({
    WindowPlatformAdapter? adapter,
    WindowBoundsStore? boundsStore,
    bool Function()? shouldMinimizeToTray,
    Future<void> Function()? onExitUi,
    Duration saveDebounce = const Duration(milliseconds: 250),
  })  : _adapter = adapter ?? WindowManagerPlatformAdapter(),
        _boundsStore = boundsStore ?? WindowBoundsStore(),
        _shouldMinimizeToTray = shouldMinimizeToTray ?? (() => true),
        _onExitUi = onExitUi,
        _saveDebounce = saveDebounce;

  final WindowPlatformAdapter _adapter;
  final WindowBoundsStore _boundsStore;
  final bool Function() _shouldMinimizeToTray;
  final Future<void> Function()? _onExitUi;
  final Duration _saveDebounce;

  Timer? _saveTimer;
  bool _initialized = false;
  bool _isExiting = false;
  bool _disposed = false;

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

  Future<void> showWindow() async {
    await _adapter.show();
    await _adapter.focus();
  }

  Future<void> hideWindow() => _adapter.hide();

  Future<void> toggleVisibility() async {
    final bool visible = await _adapter.isVisible();
    final bool minimized = await _adapter.isMinimized();
    if (visible && !minimized) {
      await hideWindow();
    } else {
      await showWindow();
    }
  }

  Future<DesktopWindowBounds?> _captureCurrentBounds() async {
    if (_disposed) {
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
    final DesktopWindowBounds? bounds = await _captureCurrentBounds();
    if (bounds == null || _disposed) {
      return;
    }
    try {
      await _boundsStore.save(bounds);
    } catch (_) {
      // Non-fatal: failing to persist bounds must never disrupt UI operation.
    }
  }

  void _scheduleSaveBounds() {
    if (_disposed || _isExiting) {
      return;
    }
    _saveTimer?.cancel();
    _saveTimer = Timer(_saveDebounce, () {
      if (!_disposed && !_isExiting) {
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
  void onWindowClose() {
    if (_disposed || _isExiting) {
      return;
    }
    unawaited(_handleWindowClose());
  }

  Future<void> _handleWindowClose() async {
    if (_disposed || _isExiting) {
      return;
    }
    // Evaluate minimize-to-tray synchronously before any await so callers backed
    // by a ProviderContainer cannot observe post-dispose reads.
    final bool minimizeToTray = _shouldMinimizeToTray();
    if (minimizeToTray) {
      final DesktopWindowBounds? bounds = await _captureCurrentBounds();
      if (_disposed || _isExiting) {
        return;
      }
      await hideWindow();
      if (bounds != null && !_disposed) {
        try {
          await _boundsStore.save(bounds);
        } catch (_) {
          // Non-fatal: failing to persist bounds must never disrupt UI operation.
        }
      }
      return;
    }
    await persistBoundsNow();
    if (_disposed || _isExiting) {
      return;
    }
    await exitUiOnly();
  }

  /// Exits the UI cleanly without stopping the privileged background service.
  Future<void> exitUiOnly() async {
    if (_disposed || _isExiting) {
      return;
    }
    _isExiting = true;
    _saveTimer?.cancel();
    _saveTimer = null;
    await persistBoundsNow();
    await _adapter.setPreventClose(false);
    final Future<void> Function()? exitCallback = _onExitUi;
    if (exitCallback != null) {
      await exitCallback();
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
}
