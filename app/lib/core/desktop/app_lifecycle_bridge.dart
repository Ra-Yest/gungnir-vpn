import 'dart:async';

import 'package:flutter/services.dart';

/// Channel name matching `app/windows/runner/flutter_window.cpp`.
const String kAppLifecycleChannelName = 'gungnir/app_lifecycle';

/// Lifecycle startup flags returned by the native Windows runner.
class AppLifecycleStartupState {
  const AppLifecycleStartupState({
    this.pendingActivate = false,
    this.pendingShutdown = false,
  });

  final bool pendingActivate;
  final bool pendingShutdown;
}

/// Abstraction over the native runner lifecycle channel for unit testing.
abstract class AppLifecycleAdapter {
  void setMethodHandler(Future<dynamic> Function(MethodCall call)? handler);

  Future<AppLifecycleStartupState> markReady();

  Future<void> beginShutdown();
}

/// Production [AppLifecycleAdapter] backed by a Flutter [MethodChannel].
class MethodChannelAppLifecycleAdapter implements AppLifecycleAdapter {
  MethodChannelAppLifecycleAdapter([MethodChannel? channel])
      : _channel = channel ?? const MethodChannel(kAppLifecycleChannelName);

  final MethodChannel _channel;

  @override
  void setMethodHandler(Future<dynamic> Function(MethodCall call)? handler) {
    try {
      _channel.setMethodCallHandler(handler);
    } on Object {
      // Pure Dart unit tests without an initialized ServicesBinding.
    }
  }

  @override
  Future<AppLifecycleStartupState> markReady() async {
    try {
      final Object? raw = await _channel.invokeMethod<Object?>('markReady');
      if (raw is Map<Object?, Object?>) {
        return AppLifecycleStartupState(
          pendingActivate: raw['pendingActivate'] == true,
          pendingShutdown: raw['pendingShutdown'] == true,
        );
      }
    } on Object {
      // Non-Windows platforms or tests without the native runner channel.
    }
    return const AppLifecycleStartupState();
  }

  @override
  Future<void> beginShutdown() async {
    try {
      await _channel.invokeMethod<void>('beginShutdown');
    } on Object {
      // Non-Windows platforms or tests without the native runner channel.
    }
  }
}

/// Coordinates single-instance window activation and graceful installer
/// shutdown requests from the native Windows runner.
class AppLifecycleBridge {
  AppLifecycleBridge({
    AppLifecycleAdapter? adapter,
    Future<void> Function()? onTaskbarCreated,
    required Future<void> Function() onActivateMainWindow,
    required Future<void> Function() onRequestShutdown,
  })  : _adapter = adapter ?? MethodChannelAppLifecycleAdapter(),
        _onTaskbarCreated = onTaskbarCreated,
        _onActivateMainWindow = onActivateMainWindow,
        _onRequestShutdown = onRequestShutdown;

  final AppLifecycleAdapter _adapter;
  final Future<void> Function()? _onTaskbarCreated;
  final Future<void> Function() _onActivateMainWindow;
  final Future<void> Function() _onRequestShutdown;

  bool _initialized = false;
  bool _disposed = false;
  bool _shutdownStarted = false;

  Future<void> initialize() async {
    if (_initialized || _disposed) {
      return;
    }
    _initialized = true;
    _adapter.setMethodHandler(_handleMethodCall);

    final AppLifecycleStartupState startup = await _adapter.markReady();
    if (_disposed) {
      return;
    }
    if (startup.pendingShutdown) {
      await _triggerShutdown();
      return;
    }
    if (startup.pendingActivate) {
      await _onActivateMainWindow();
    }
  }

  Future<dynamic> _handleMethodCall(MethodCall call) async {
    if (_disposed) {
      return false;
    }
    switch (call.method) {
      case 'taskbarCreated':
        if (_shutdownStarted) {
          return false;
        }
        await _onTaskbarCreated?.call();
        return true;
      case 'activateMainWindow':
        if (_shutdownStarted) {
          return false;
        }
        await _onActivateMainWindow();
        return true;
      case 'requestShutdown':
        unawaited(_triggerShutdown());
        return true;
      default:
        throw MissingPluginException(
          'Unknown lifecycle method: ${call.method}',
        );
    }
  }

  Future<void> _triggerShutdown() async {
    if (_shutdownStarted || _disposed) {
      return;
    }
    _shutdownStarted = true;
    await _onRequestShutdown();
  }

  Future<void> notifyExiting() async {
    if (_disposed) {
      return;
    }
    _shutdownStarted = true;
    await _adapter.beginShutdown();
  }

  void dispose() {
    if (_disposed) {
      return;
    }
    _disposed = true;
    if (_initialized) {
      _adapter.setMethodHandler(null);
      _initialized = false;
    }
  }
}
