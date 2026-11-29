import 'dart:async';
import 'dart:ffi';
import 'dart:isolate';

import 'package:ffi/ffi.dart';
import 'package:flutter/foundation.dart';
import 'package:win32/win32.dart';

/// Parsed Win32 global hotkey combination.
@immutable
class ParsedHotkey {
  const ParsedHotkey({
    required this.modifiersMask,
    required this.virtualKey,
    required this.canonicalString,
  });

  final int modifiersMask;
  final int virtualKey;
  final String canonicalString;

  static const int _modAlt = 0x0001;
  static const int _modControl = 0x0002;
  static const int _modShift = 0x0004;
  static const int _modWin = 0x0008;
  static const int _modNoRepeat = 0x4000;

  static const Map<String, int> _specialKeys = <String, int>{
    'SPACE': 0x20,
    'TAB': 0x09,
    'ENTER': 0x0D,
    'RETURN': 0x0D,
    'ESC': 0x1B,
    'ESCAPE': 0x1B,
    'INSERT': 0x2D,
    'DELETE': 0x2E,
    'HOME': 0x24,
    'END': 0x23,
    'PAGEUP': 0x21,
    'PAGEDOWN': 0x22,
    'UP': 0x26,
    'DOWN': 0x28,
    'LEFT': 0x25,
    'RIGHT': 0x27,
  };

  /// Parses strings like `"Ctrl+Alt+V"` into Win32 modifier and virtual-key
  /// codes. Returns `null` for empty, modifier-only, or malformed strings.
  static ParsedHotkey? tryParse(String raw) {
    final String trimmed = raw.trim();
    if (trimmed.isEmpty) {
      return null;
    }

    final List<String> parts = trimmed
        .split('+')
        .map((String s) => s.trim())
        .where((String s) => s.isNotEmpty)
        .toList(growable: false);
    if (parts.isEmpty) {
      return null;
    }

    bool hasCtrl = false;
    bool hasAlt = false;
    bool hasShift = false;
    bool hasWin = false;
    String? keyToken;

    for (final String part in parts) {
      final String upper = part.toUpperCase();
      switch (upper) {
        case 'CTRL':
        case 'CONTROL':
          hasCtrl = true;
          break;
        case 'ALT':
        case 'OPTION':
          hasAlt = true;
          break;
        case 'SHIFT':
          hasShift = true;
          break;
        case 'WIN':
        case 'SUPER':
        case 'META':
          hasWin = true;
          break;
        default:
          if (keyToken != null) {
            return null;
          }
          keyToken = upper;
      }
    }

    if (keyToken == null) {
      return null;
    }

    // Require at least one modifier for a global desktop hotkey so plain
    // letters cannot hijack typing across the OS.
    if (!hasCtrl && !hasAlt && !hasShift && !hasWin) {
      return null;
    }

    final int? vk = _parseVirtualKey(keyToken);
    if (vk == null) {
      return null;
    }

    int mask = _modNoRepeat;
    final List<String> canonicalParts = <String>[];
    if (hasCtrl) {
      mask |= _modControl;
      canonicalParts.add('Ctrl');
    }
    if (hasAlt) {
      mask |= _modAlt;
      canonicalParts.add('Alt');
    }
    if (hasShift) {
      mask |= _modShift;
      canonicalParts.add('Shift');
    }
    if (hasWin) {
      mask |= _modWin;
      canonicalParts.add('Win');
    }
    canonicalParts.add(_canonicalKeyLabel(keyToken));

    return ParsedHotkey(
      modifiersMask: mask,
      virtualKey: vk,
      canonicalString: canonicalParts.join('+'),
    );
  }

  static int? _parseVirtualKey(String token) {
    if (token.length == 1) {
      final int unit = token.codeUnitAt(0);
      if ((unit >= 0x41 && unit <= 0x5A) || (unit >= 0x30 && unit <= 0x39)) {
        return unit;
      }
      return null;
    }
    if (token.startsWith('F') && token.length <= 3) {
      final int? fn = int.tryParse(token.substring(1));
      if (fn != null && fn >= 1 && fn <= 24) {
        return 0x70 + (fn - 1);
      }
    }
    return _specialKeys[token];
  }

  static String _canonicalKeyLabel(String token) {
    if (token.length == 1 || (token.startsWith('F') && token.length <= 3)) {
      return token;
    }
    return '${token[0]}${token.substring(1).toLowerCase()}';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is ParsedHotkey &&
            other.modifiersMask == modifiersMask &&
            other.virtualKey == virtualKey &&
            other.canonicalString == canonicalString);
  }

  @override
  int get hashCode => Object.hash(modifiersMask, virtualKey, canonicalString);
}

/// Abstract backend for OS global hotkey registration.
abstract class HotkeyBackend {
  Future<bool> register(ParsedHotkey hotkey, VoidCallback onPressed);

  Future<void> unregister();

  Future<void> dispose();
}

/// Pure-Dart Win32 `RegisterHotKey` backend running a dedicated message-loop
/// isolate so `WM_HOTKEY` events arrive immediately without C++ runner edits.
class Win32HotkeyBackend implements HotkeyBackend {
  Win32HotkeyBackend({
    @visibleForTesting
    int Function(int idThread, int msg, int wParam, int lParam)?
        postThreadMessage,
    @visibleForTesting Duration registerTimeout = const Duration(seconds: 2),
    @visibleForTesting Duration unregisterTimeout = const Duration(seconds: 1),
    @visibleForTesting void Function(SendPort sendPort)? workerEntrypoint,
  })  : _postThreadMessage = postThreadMessage ?? PostThreadMessage,
        _registerTimeout = registerTimeout,
        _unregisterTimeout = unregisterTimeout,
        _workerEntrypoint = workerEntrypoint ?? _hotkeyWorkerMain;

  static const int _hotkeyId = 0x4756; // 'GV'
  static const int _wmUpdateHotkey = WM_APP + 1;
  static const int _wmHotkey = 0x0312;

  final int Function(int idThread, int msg, int wParam, int lParam)
      _postThreadMessage;
  final Duration _registerTimeout;
  final Duration _unregisterTimeout;
  final void Function(SendPort sendPort) _workerEntrypoint;

  Isolate? _isolate;
  ReceivePort? _receivePort;
  StreamSubscription<dynamic>? _sub;
  int? _workerThreadId;
  VoidCallback? _onPressed;
  Completer<bool>? _pendingRegister;
  Completer<int>? _pendingReady;
  int _staleResponsesToIgnore = 0;
  Future<void> _opChain = Future<void>.value();
  bool _disposed = false;

  @visibleForTesting
  bool get hasPendingRegister => _pendingRegister != null;

  Future<T> _runSerialized<T>(Future<T> Function() action) {
    final Completer<T> done = Completer<T>();
    _opChain = _opChain.catchError((Object _) {}).then((_) async {
      try {
        done.complete(await action());
      } catch (e, st) {
        done.completeError(e, st);
      }
    });
    return done.future;
  }

  void _completePendingWithFalse() {
    final Completer<bool>? pending = _pendingRegister;
    _pendingRegister = null;
    if (pending != null && !pending.isCompleted) {
      pending.complete(false);
    }
  }

  Future<void> _ensureWorker() async {
    if (_disposed || _workerThreadId != null) {
      return;
    }
    await _sub?.cancel();
    _sub = null;
    _receivePort?.close();
    _receivePort = null;
    final ReceivePort rx = ReceivePort();
    _receivePort = rx;
    final Completer<int> readyCompleter = Completer<int>();
    _pendingReady = readyCompleter;

    _sub = rx.listen((dynamic message) {
      if (message is Map<Object?, Object?>) {
        final Object? type = message['type'];
        if (type == 'ready' && !readyCompleter.isCompleted) {
          readyCompleter.complete(message['threadId'] as int);
        } else if (type == 'registered') {
          if (_staleResponsesToIgnore > 0) {
            _staleResponsesToIgnore--;
            return;
          }
          final bool ok = message['ok'] as bool? ?? false;
          final Completer<bool>? pending = _pendingRegister;
          _pendingRegister = null;
          if (pending != null && !pending.isCompleted) {
            pending.complete(ok);
          }
        } else if (type == 'triggered') {
          _onPressed?.call();
        } else if (type == 'exited') {
          _workerThreadId = null;
          _staleResponsesToIgnore = 0;
          _completePendingWithFalse();
        }
      }
    });

    final Isolate spawned =
        await Isolate.spawn(_workerEntrypoint, rx.sendPort);
    if (_disposed) {
      if (identical(_pendingReady, readyCompleter)) {
        _pendingReady = null;
      }
      spawned.kill(priority: Isolate.immediate);
      return;
    }
    _isolate = spawned;
    final int tid = await readyCompleter.future;
    if (identical(_pendingReady, readyCompleter)) {
      _pendingReady = null;
    }
    if (_disposed || tid == 0) {
      return;
    }
    _workerThreadId = tid;
  }

  static void _hotkeyWorkerMain(SendPort sendPort) {
    final Pointer<MSG> msg = calloc<MSG>();
    bool registered = false;
    try {
      // Force creation of the thread message queue before reporting threadId.
      PeekMessage(msg, 0, 0, 0, PM_NOREMOVE);
      final int tid = GetCurrentThreadId();
      sendPort.send(<String, Object>{'type': 'ready', 'threadId': tid});

      while (true) {
        final int ret = GetMessage(msg, 0, 0, 0);
        if (ret <= 0) {
          break;
        }
        final int message = msg.ref.message;
        if (message == _wmUpdateHotkey) {
          if (registered) {
            UnregisterHotKey(0, _hotkeyId);
            registered = false;
          }
          final int modifiers = msg.ref.wParam;
          final int vk = msg.ref.lParam;
          if (vk == 0) {
            sendPort.send(<String, Object>{'type': 'registered', 'ok': true});
          } else {
            final int res = RegisterHotKey(0, _hotkeyId, modifiers, vk);
            registered = res != 0;
            sendPort.send(<String, Object>{
              'type': 'registered',
              'ok': registered,
            });
          }
        } else if (message == _wmHotkey && msg.ref.wParam == _hotkeyId) {
          sendPort.send(<String, Object>{'type': 'triggered'});
        }
      }
    } finally {
      if (registered) {
        UnregisterHotKey(0, _hotkeyId);
      }
      sendPort.send(<String, Object>{'type': 'exited'});
      calloc.free(msg);
    }
  }

  Future<bool> _sendUpdateMessage({
    required int tid,
    required int modifiersMask,
    required int virtualKey,
    required Duration timeout,
  }) async {
    if (_disposed) {
      return false;
    }
    final Completer<bool> completer = Completer<bool>();
    _pendingRegister = completer;
    final int posted = _postThreadMessage(
      tid,
      _wmUpdateHotkey,
      modifiersMask,
      virtualKey,
    );
    if (posted == 0) {
      if (identical(_pendingRegister, completer)) {
        _pendingRegister = null;
      }
      if (!completer.isCompleted) {
        completer.complete(false);
      }
      return false;
    }
    return completer.future.timeout(
      timeout,
      onTimeout: () {
        if (identical(_pendingRegister, completer)) {
          _pendingRegister = null;
          _staleResponsesToIgnore++;
        }
        if (!completer.isCompleted) {
          completer.complete(false);
        }
        return false;
      },
    );
  }

  @override
  Future<bool> register(ParsedHotkey hotkey, VoidCallback onPressed) {
    return _runSerialized<bool>(() async {
      if (_disposed) {
        return false;
      }
      _onPressed = onPressed;
      await _ensureWorker();
      final int? tid = _workerThreadId;
      if (_disposed || tid == null) {
        return false;
      }
      return _sendUpdateMessage(
        tid: tid,
        modifiersMask: hotkey.modifiersMask,
        virtualKey: hotkey.virtualKey,
        timeout: _registerTimeout,
      );
    });
  }

  @override
  Future<void> unregister() {
    return _runSerialized<void>(() async {
      if (_disposed) {
        return;
      }
      final int? tid = _workerThreadId;
      if (tid == null) {
        return;
      }
      await _sendUpdateMessage(
        tid: tid,
        modifiersMask: 0,
        virtualKey: 0,
        timeout: _unregisterTimeout,
      );
    });
  }

  @override
  Future<void> dispose() async {
    if (_disposed) {
      return;
    }
    _disposed = true;
    _completePendingWithFalse();
    final Completer<int>? pendingReady = _pendingReady;
    _pendingReady = null;
    if (pendingReady != null && !pendingReady.isCompleted) {
      pendingReady.complete(0);
    }

    final int? tid = _workerThreadId;
    _workerThreadId = null;
    if (tid != null) {
      final int posted = _postThreadMessage(tid, WM_QUIT, 0, 0);
      if (posted == 0) {
        _isolate?.kill(priority: Isolate.immediate);
      }
    } else {
      _isolate?.kill(priority: Isolate.immediate);
    }
    await _sub?.cancel();
    _sub = null;
    _receivePort?.close();
    _receivePort = null;
    _isolate = null;
    await _opChain.catchError((Object _) {});
  }
}

/// Idempotent global hotkey coordinator (default `Ctrl+Alt+V`).
class GlobalHotkeyController {
  GlobalHotkeyController({
    HotkeyBackend? backend,
    required VoidCallback onTriggered,
  })  : _backend = backend ?? Win32HotkeyBackend(),
        _onTriggered = onTriggered;

  static const String defaultHotkey = 'Ctrl+Alt+V';

  final HotkeyBackend _backend;
  final VoidCallback _onTriggered;

  ParsedHotkey? _activeHotkey;
  Future<void> _opChain = Future<void>.value();
  bool _disposed = false;

  ParsedHotkey? get activeHotkey => _activeHotkey;

  Future<T> _runSerialized<T>(Future<T> Function() action) {
    final Completer<T> done = Completer<T>();
    _opChain = _opChain.catchError((Object _) {}).then((_) async {
      try {
        done.complete(await action());
      } catch (e, st) {
        done.completeError(e, st);
      }
    });
    return done.future;
  }

  /// Registers [spec] (or unregisters when empty/invalid). Idempotent when
  /// [spec] resolves to the already-registered [ParsedHotkey].
  Future<bool> updateHotkey(String spec) {
    return _runSerialized<bool>(() async {
      if (_disposed) {
        return false;
      }
      final ParsedHotkey? parsed = ParsedHotkey.tryParse(spec);
      if (parsed == null) {
        if (_activeHotkey != null) {
          await _backend.unregister();
          _activeHotkey = null;
        }
        return false;
      }
      if (_activeHotkey == parsed) {
        return true;
      }
      final bool ok = await _backend.register(parsed, _onTriggered);
      _activeHotkey = (!_disposed && ok) ? parsed : null;
      return !_disposed && ok;
    });
  }

  Future<void> unregister() {
    return _runSerialized<void>(() async {
      if (_disposed) {
        return;
      }
      if (_activeHotkey != null) {
        await _backend.unregister();
        _activeHotkey = null;
      }
    });
  }

  Future<void> dispose() async {
    _disposed = true;
    _activeHotkey = null;
    await _backend.dispose();
    await _opChain.catchError((Object _) {});
  }
}
