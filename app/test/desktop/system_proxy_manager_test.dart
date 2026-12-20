import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/desktop/system_proxy_manager.dart';

const address = '127.0.0.1:10809';
const next = '127.0.0.1:65535';
const server = 'ProxyServer';
const bypass = 'ProxyOverride';
const enabled = 'ProxyEnable';
const original = {server: 'office:80', bypass: null, enabled: 0};

class DeleteLockedFile implements File {
  DeleteLockedFile(this.file);
  final File file;

  @override
  String get path => file.path;
  @override
  Directory get parent => file.parent;
  @override
  bool existsSync() => file.existsSync();
  @override
  String readAsStringSync({Object? encoding}) => file.readAsStringSync();
  @override
  void deleteSync({bool recursive = false}) => throw const FileSystemException('locked');
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class FakeRegistry implements ProxyRegistry {
  final ProxyValues values = {...original};
  final failures = <String>[];
  void Function()? afterRead;
  void Function()? afterWrite;
  int notifications = 0;

  @override
  ProxyValues read() {
    final snapshot = {...values};
    afterRead?.call();
    return snapshot;
  }

  @override
  void write(String key, Object? value) {
    if (failures.isNotEmpty && failures.first == key) {
      failures.removeAt(0);
      throw StateError('write');
    }
    values[key] = value;
    afterWrite?.call();
  }

  @override
  void notify() => notifications++;
}

void main() {
  late FakeRegistry registry;
  late File journal;
  late SystemProxyManager manager;
  SystemProxyManager restart() => SystemProxyManager(registry, journal);

  setUp(() {
    final dir = Directory.systemTemp.createTempSync('proxy-test');
    addTearDown(() => dir.deleteSync(recursive: true));
    journal = File('${dir.path}/backup.json');
    registry = FakeRegistry();
    manager = restart();
  });

  for (final crash in [true, false]) {
    test('port change preserves initial snapshot, crash=$crash', () {
      manager.apply(address);
      expect(registry.values, {server: address, bypass: 'localhost;127.*;<local>', enabled: 1});
      manager.apply(address);
      expect(registry.notifications, 1);
      manager.apply(next, allowLanAccess: true);
      expect(registry.values[server], next);
      expect((registry.values[bypass] as String).split(';'), containsAll(['10.*', '172.16.*', '172.31.*', '192.168.*']));
      if (crash) {
        restart().recover();
      } else {
        manager.apply('');
      }
      expect(registry.values, original);
      expect(journal.existsSync(), isFalse);
    });
  }

  for (final key in original.keys) {
    test('rollback failed write: $key', () {
      registry.failures.add(key);
      expect(() => manager.apply(address), throwsStateError);
      expect(registry.values, original);
      expect(journal.existsSync(), isFalse);
    });
  }

  for (final operation in ['switch', 'apply', 'restore', 'recover']) {
    test('stop on concurrent proxy change: $operation', () {
      if (operation != 'apply') manager.apply(address);
      ProxyValues? external;
      void takeover() {
        registry.afterRead = registry.afterWrite = null;
        registry.values[server] = 'external:81';
        external = registry.read();
      }

      if (operation == 'switch') {
        registry.afterRead = takeover;
        manager.apply(next);
      } else {
        registry.afterWrite = takeover;
        switch (operation) {
          case 'apply': manager.apply(address);
          case 'restore': manager.restore();
          case 'recover': restart().recover();
        }
      }
      expect(registry.values, external);
      expect(journal.existsSync(), isFalse);
    });
  }

  for (final crash in [true, false]) {
    test('release pending port after failed rollback, crash=$crash', () {
      manager.apply(address);
      registry.failures.addAll([server, enabled]);
      expect(() => manager.apply(next), throwsStateError);
      expect(registry.failures, isEmpty);
      expect(registry.values[server], address);
      expect(journal.existsSync(), isTrue);
      manager.apply(next);
      expect(registry.values[server], next);
      if (crash) {
        restart().recover();
      } else {
        manager.apply('');
      }
      expect(registry.values, original);
      expect(journal.existsSync(), isFalse);
    });
  }

  for (final mode in ['restore', 'restart', 'locked restore', 'locked restart']) {
    test('manual return to previous port survives $mode', () {
      manager.apply(address);
      final locked = mode.startsWith('locked');
      if (locked) manager = SystemProxyManager(registry, DeleteLockedFile(journal));
      registry.afterWrite = () {
        registry.afterWrite = null;
        expect(registry.values[server], next);
        registry.values[server] = address;
      };
      final manual = registry.read();
      if (locked) {
        expect(() => manager.apply(next), throwsA(isA<FileSystemException>()));
        manager.apply(next);
        expect(journal.existsSync(), isTrue);
      } else {
        manager.apply(next);
      }
      expect(registry.values, manual);
      if (mode.endsWith('restore')) {
        if (locked) {
          expect(manager.restore, throwsA(isA<FileSystemException>()));
        } else {
          manager.restore();
        }
      }
      restart().recover();
      expect(registry.values, manual);
      expect(journal.existsSync(), isFalse);
    });
  }

  for (final operation in ['switch', 'restore', 'recover']) {
    test('concurrent bypass edit releases active port: $operation', () {
      registry.values[enabled] = 1;
      manager.apply(address);
      registry.afterWrite = () {
        registry.afterWrite = null;
        registry.values[bypass] = 'manual';
      };
      switch (operation) {
        case 'switch': manager.apply(next);
        case 'restore': manager.restore();
        case 'recover': restart().recover();
      }
      expect(registry.values, {...original, enabled: 1, bypass: 'manual'});
      expect(journal.existsSync(), isFalse);
      if (operation == 'restore') {
        manager.apply(next);
        expect(registry.values[server], next);
      }
    });
  }

  test('interrupted restore is retryable', () {
    manager.apply(address);
    registry.failures.add(bypass);
    expect(manager.restore, throwsStateError);
    expect(journal.existsSync(), isTrue);
    restart().recover();
    expect(registry.values, original);
  });

  for (final crash in [true, false]) {
    test('manual address survives repeated events, crash=$crash', () {
      manager.apply(address);
      manager.apply(next);
      registry.values[server] = address;
      final manual = registry.read();
      if (crash) manager = restart()..recover();
      manager.apply(next);
      manager.apply(next);
      manager.restore();
      expect(registry.values, manual);
    });
  }

  test('manual bypass survives release', () {
    manager.apply(address);
    registry.values[bypass] = 'manual';
    manager.apply(next);
    manager.restore();
    expect(registry.values, {...original, bypass: 'manual'});
  });

  test('reject invalid endpoints before writing', () {
    for (final input in ['localhost:1', '127.0.0.1:0', '127.0.0.1:65536', '$address;x']) {
      expect(() => manager.apply(input), throwsArgumentError);
    }
    expect(journal.existsSync(), isFalse);
    expect(registry.values, original);
  });
}
