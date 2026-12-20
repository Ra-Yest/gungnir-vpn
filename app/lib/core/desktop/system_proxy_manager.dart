import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:win32/win32.dart';

const _server = 'ProxyServer';
const _override = 'ProxyOverride';
const _enable = 'ProxyEnable';
const _keys = [_server, _override, _enable];
const _local = 'localhost;127.*;<local>';
final _lan = [
  _local, '10.*', '192.168.*',
  for (var i = 16; i <= 31; i++) '172.$i.*',
].join(';');

typedef ProxyValues = Map<String, Object?>;

abstract interface class ProxyRegistry {
  ProxyValues read();
  void write(String key, Object? value);
  void notify();
}

void _validate(String address) {
  final match = RegExp(r'^127\.0\.0\.1:([1-9][0-9]{0,4})$').firstMatch(address);
  if (match == null || int.parse(match[1]!) > 65535) {
    throw ArgumentError('Expected IPv4 loopback and port 1..65535');
  }
}

/// One instance per UI session. Call recover before processing engine events.
class SystemProxyManager {
  SystemProxyManager(this._registry, this._file);

  factory SystemProxyManager.windows() {
    final root = Platform.environment['LOCALAPPDATA'];
    if (!Platform.isWindows || root == null || root.isEmpty) {
      throw UnsupportedError('Windows LOCALAPPDATA required');
    }
    return SystemProxyManager(_WindowsRegistry(), File('$root/GungnirVPN/system-proxy.json'));
  }

  final ProxyRegistry _registry;
  final File _file;
  bool _blocked = false;
  bool _revoked = false;
  File get _marker => File('${_file.path}.revoked');

  // Never replay previous after a takeover, even if Windows denies deletion.
  void _discard() {
    _blocked = _revoked = true;
    if (!_marker.existsSync()) _marker.writeAsStringSync('1', flush: true);
    if (_file.existsSync()) _file.deleteSync();
    _marker.deleteSync();
    _revoked = false;
  }

  ({ProxyValues original, ProxyValues previous, ProxyValues target})? _load() {
    if (_revoked || _marker.existsSync()) {
      _discard();
      return null;
    }
    if (!_file.existsSync()) return null;
    final data = jsonDecode(_file.readAsStringSync()) as Map<String, dynamic>;
    ProxyValues values(String name) {
      final v = data[name] as Map<String, dynamic>;
      if (!_keys.every(v.containsKey) ||
          (v[_server] != null && v[_server] is! String) ||
          (v[_override] != null && v[_override] is! String) ||
          (v[_enable] != null && v[_enable] is! int)) {
        throw const FormatException('Invalid proxy backup');
      }
      return v;
    }
    final target = values('target');
    _validate(target[_server] as String);
    final previous = values('previous');
    _validate(previous[_server] as String);
    return (original: values('original'), previous: previous, target: target);
  }

  // A mismatch against the last successful write is a takeover, even
  // when the new address happens to equal the previous managed port.
  bool _writeChecked(ProxyValues current, ProxyValues changes) {
    final expected = {...current};
    bool matches() {
      final live = _registry.read();
      if (live[_server] != expected[_server]) {
        _discard();
        return false;
      }
      return _keys.every((k) => live[k] == expected[k]);
    }

    for (final k in changes.keys) {
      if (expected[k] == changes[k]) continue;
      if (!matches()) return false;
      _registry.write(k, changes[k]);
      expected[k] = changes[k];
    }
    return matches();
  }

  /// Empty address releases ownership. Manual changes suspend repeated events
  /// until the next disconnect. Registry and persistence errors propagate.
  /// Returns true only for a confirmed, active target.
  bool apply(String address, {bool allowLanAccess = false}) {
    if (address.isEmpty) {
      restore();
      return false;
    }
    _validate(address);
    if (_blocked) return false;
    final saved = _load();
    if (_blocked) return false;
    final current = _registry.read();
    if (saved != null && !_keys.every((k) => current[k] == saved.target[k]) &&
        !_keys.every((k) => current[k] == saved.previous[k])) {
      _blocked = true;
      recover();
      return false;
    }
    final target = <String, Object?>{
      _server: address, _override: allowLanAccess ? _lan : _local, _enable: 1,
    };
    if (saved != null && _keys.every((k) => current[k] == target[k])) return true;
    final temp = File('${_file.path}.tmp');
    _file.parent.createSync(recursive: true);
    void persist(ProxyValues previous) {
      temp.writeAsStringSync(jsonEncode({
        'original': saved?.original ?? current,
        'previous': previous,
        'target': target,
      }), flush: true);
      temp.renameSync(_file.path);
    }
    persist(saved == null ? target : current);
    try {
      // Establish ownership first, enable last. Restore in reverse order.
      if (!_writeChecked(current, target)) {
        _blocked = true;
        recover();
        return false;
      }
      _registry.notify();
      if (saved != null) persist(target);
      return true;
    } catch (_) {
      if (!_revoked) recover();
      rethrow;
    }
  }

  void recover() => _release(recovery: true);
  void restore() => _release(recovery: false);

  void _release({required bool recovery}) {
    final saved = _load();
    if (saved != null) {
      for (var attempt = 0; ; attempt++) {
        final current = _registry.read();
        bool owned(String k) => current[k] == saved.target[k] ||
            current[k] == saved.previous[k];
        if (!owned(_server)) {
          if (current[_server] == saved.original[_server]) {
            _registry.notify();
          } else {
            _discard();
            _blocked = recovery;
            return;
          }
          break;
        }
        final changes = {
          for (final k in _keys.reversed) if (owned(k)) k: saved.original[k],
        };
        if (_writeChecked(current, changes)) {
          _registry.notify();
          break;
        }
        if (!_file.existsSync()) {
          _blocked = recovery;
          return;
        }
        // Recompute ownership after a concurrent bypass/enable edit.
        if (attempt >= 2) {
          _blocked = true;
          throw StateError('Concurrent proxy edits prevented restoration');
        }
      }
      _file.deleteSync();
    }
    if (!recovery) _blocked = false;
  }
}

class _WindowsRegistry implements ProxyRegistry {
  static const _path = r'Software\Microsoft\Windows\CurrentVersion\Internet Settings';

  void _check(int status) {
    if (status != ERROR_SUCCESS) throw OSError('Internet Settings', status);
  }

  T _open<T>(int access, T Function(int, Arena) action) => using((arena) {
    final handle = arena<HKEY>();
    _check(RegOpenKeyEx(HKEY_CURRENT_USER, _path.toNativeUtf16(allocator: arena),
        0, access, handle));
    try {
      return action(handle.value, arena);
    } finally {
      RegCloseKey(handle.value);
    }
  });

  @override
  ProxyValues read() => _open(KEY_QUERY_VALUE, (handle, arena) {
    Object? readValue(String key) {
      final name = key.toNativeUtf16(allocator: arena);
      final type = arena<DWORD>();
      final size = arena<DWORD>();
      final status = RegQueryValueEx(handle, name, nullptr, type, nullptr, size);
      if (status == ERROR_FILE_NOT_FOUND) return null;
      _check(status);
      final bytes = arena<Uint8>(size.value + 2);
      _check(RegQueryValueEx(handle, name, nullptr, type, bytes, size));
      if (key == _enable) {
        if (type.value == REG_DWORD && size.value == 4) return bytes.cast<DWORD>().value;
      } else if (type.value == REG_SZ && size.value.isEven) {
        return bytes.cast<Utf16>().toDartString();
      }
      throw const FormatException('Unsupported proxy registry value');
    }
    return {for (final key in _keys) key: readValue(key)};
  });

  @override
  void write(String key, Object? value) => _open(KEY_SET_VALUE, (handle, arena) {
    final name = key.toNativeUtf16(allocator: arena);
    if (value == null) {
      final status = RegDeleteValue(handle, name);
      if (status != ERROR_FILE_NOT_FOUND) _check(status);
    } else if (value is int) {
      final data = arena<DWORD>()..value = value;
      _check(RegSetValueEx(handle, name, 0, REG_DWORD, data.cast(), 4));
    } else {
      final data = (value as String).toNativeUtf16(allocator: arena);
      _check(RegSetValueEx(handle, name, 0, REG_SZ, data.cast(), (value.length + 1) * 2));
    }
  });

  static final _setOption = DynamicLibrary.open('wininet.dll').lookupFunction<
      Int32 Function(IntPtr, Uint32, Pointer<Void>, Uint32),
      int Function(int, int, Pointer<Void>, int)>('InternetSetOptionW');

  @override
  void notify() {
    const settingsChanged = 39;
    const refresh = 37;
    for (final option in [settingsChanged, refresh]) {
      if (_setOption(0, option, nullptr, 0) == 0) {
        throw OSError('InternetSetOptionW', GetLastError());
      }
    }
  }
}
