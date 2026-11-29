import 'dart:ffi';
import 'dart:isolate';

import 'package:ffi/ffi.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/desktop/autostart_registry.dart';
import 'package:gungnir_vpn/core/desktop/global_hotkey.dart';
import 'package:win32/win32.dart';

const int _wmUpdateHotkey = WM_APP + 1;

void _silentWorkerMain(SendPort sendPort) {
  sendPort.send(<String, Object>{'type': 'ready', 'threadId': 4242});
  // Keep isolate alive until killed on dispose when fake PostThreadMessage
  // returns 0 for WM_QUIT.
  ReceivePort();
}

void _slowReplyWorkerMain(SendPort sendPort) {
  final Pointer<MSG> msg = calloc<MSG>();
  try {
    PeekMessage(msg, 0, 0, 0, PM_NOREMOVE);
    final int tid = GetCurrentThreadId();
    sendPort.send(<String, Object>{'type': 'ready', 'threadId': tid});

    while (true) {
      final int ret = GetMessage(msg, 0, 0, 0);
      if (ret <= 0) {
        break;
      }
      if (msg.ref.message == _wmUpdateHotkey) {
        // Delay first response to force timeout, then reply normally on later ones.
        Sleep(120);
        sendPort.send(<String, Object>{
          'type': 'registered',
          'ok': msg.ref.lParam != 0,
        });
      }
    }
  } finally {
    sendPort.send(<String, Object>{'type': 'exited'});
    calloc.free(msg);
  }
}

void _serializedOrderWorkerMain(SendPort sendPort) {
  final Pointer<MSG> msg = calloc<MSG>();
  try {
    PeekMessage(msg, 0, 0, 0, PM_NOREMOVE);
    final int tid = GetCurrentThreadId();
    sendPort.send(<String, Object>{'type': 'ready', 'threadId': tid});

    while (true) {
      final int ret = GetMessage(msg, 0, 0, 0);
      if (ret <= 0) {
        break;
      }
      if (msg.ref.message == _wmUpdateHotkey) {
        Sleep(25);
        sendPort.send(<String, Object>{
          'type': 'registered',
          'ok': msg.ref.lParam != 0,
        });
      }
    }
  } finally {
    sendPort.send(<String, Object>{'type': 'exited'});
    calloc.free(msg);
  }
}

void main() {
  group('AutostartRegistry security & UTF-16 boundary fixes', () {
    test('buildAutostartCommand rejects embedded quotes and empty unquoted paths',
        () {
      expect(
        () => buildAutostartCommand(r'C:\Program Files\Gungnir" --evil'),
        throwsArgumentError,
      );
      expect(
        () => buildAutostartCommand(r'"C:\Program Files\Gungnir" --evil"'),
        throwsArgumentError,
      );
      expect(
        () => buildAutostartCommand('""'),
        throwsArgumentError,
      );
      expect(
        () => buildAutostartCommand('"   "'),
        throwsArgumentError,
      );
      expect(
        () => buildAutostartCommand('"'),
        throwsArgumentError,
      );

      expect(
        buildAutostartCommand(r'"C:\Program Files\Gungnir\gungnir_vpn.exe"'),
        r'"C:\Program Files\Gungnir\gungnir_vpn.exe" --minimized',
      );
    });

    test(
        'decodeUtf16RegistryBuffer safely bounds unterminated, odd-length, and NUL-terminated buffers',
        () {
      // Unterminated 4-byte UTF-16 buffer ("AB") followed by non-zero guard bytes
      // outside byteLength to prove we never read past byteLength.
      final Pointer<Uint8> unterminated = calloc<Uint8>(8);
      try {
        unterminated[0] = 0x41; // 'A'
        unterminated[1] = 0x00;
        unterminated[2] = 0x42; // 'B'
        unterminated[3] = 0x00;
        unterminated[4] = 0x58; // 'X' (outside byteLength=4)
        unterminated[5] = 0x00;
        unterminated[6] = 0x00;
        unterminated[7] = 0x00;
        expect(decodeUtf16RegistryBuffer(unterminated, 4), 'AB');
      } finally {
        calloc.free(unterminated);
      }

      // Odd-length buffer (5 bytes: "AB" + stray trailing byte)
      final Pointer<Uint8> oddLength = calloc<Uint8>(7);
      try {
        oddLength[0] = 0x41;
        oddLength[1] = 0x00;
        oddLength[2] = 0x42;
        oddLength[3] = 0x00;
        oddLength[4] = 0x43; // incomplete trailing byte
        expect(decodeUtf16RegistryBuffer(oddLength, 5), 'AB');
      } finally {
        calloc.free(oddLength);
      }

      // NUL-terminated buffer with extra trailing garbage inside byteLength
      final Pointer<Uint8> nulTerminated = calloc<Uint8>(10);
      try {
        nulTerminated[0] = 0x47; // 'G'
        nulTerminated[1] = 0x00;
        nulTerminated[2] = 0x00; // NUL
        nulTerminated[3] = 0x00;
        nulTerminated[4] = 0x5A; // 'Z' after NUL
        nulTerminated[5] = 0x00;
        expect(decodeUtf16RegistryBuffer(nulTerminated, 8), 'G');
      } finally {
        calloc.free(nulTerminated);
      }

      final Pointer<Uint8> oneByte = calloc<Uint8>(2);
      try {
        oneByte[0] = 0x41;
        expect(decodeUtf16RegistryBuffer(oneByte, 1), '');
        expect(decodeUtf16RegistryBuffer(oneByte, 0), '');
      } finally {
        calloc.free(oneByte);
      }
    });
  });

  group('Win32HotkeyBackend concurrency, PostThreadMessage, timeout, and dispose fixes',
      () {
    test('PostThreadMessage == 0 fails immediately without waiting for timeout',
        () async {
      final Win32HotkeyBackend backend = Win32HotkeyBackend(
        postThreadMessage: (int tid, int msg, int wParam, int lParam) => 0,
        registerTimeout: const Duration(seconds: 5),
        unregisterTimeout: const Duration(seconds: 5),
        workerEntrypoint: _silentWorkerMain,
      );
      addTearDown(backend.dispose);

      final ParsedHotkey hotkey = ParsedHotkey.tryParse('Ctrl+Alt+V')!;
      final Stopwatch sw = Stopwatch()..start();
      final bool ok = await backend.register(hotkey, () {});
      await backend.unregister();
      sw.stop();

      expect(ok, isFalse);
      expect(backend.hasPendingRegister, isFalse);
      expect(sw.elapsedMilliseconds, lessThan(1000));
    });

    test('timeout clears _pendingRegister and ignores stale late reply',
        () async {
      final Win32HotkeyBackend backend = Win32HotkeyBackend(
        registerTimeout: const Duration(milliseconds: 30),
        unregisterTimeout: const Duration(milliseconds: 30),
        workerEntrypoint: _slowReplyWorkerMain,
      );
      addTearDown(backend.dispose);

      final ParsedHotkey hotkey = ParsedHotkey.tryParse('Ctrl+Alt+V')!;
      final bool firstOk = await backend.register(hotkey, () {});
      expect(firstOk, isFalse);
      expect(backend.hasPendingRegister, isFalse);

      // Wait long enough for the slow worker's stale reply to arrive and be
      // discarded without throwing or corrupting subsequent operations.
      await Future<void>.delayed(const Duration(milliseconds: 200));
      expect(backend.hasPendingRegister, isFalse);

      // Now register with sufficient timeout via a fresh backend or verify
      // unregister still completes cleanly without crashing.
      await backend.unregister();
      expect(backend.hasPendingRegister, isFalse);
    });

    test('dispose completes pending register completer immediately with false',
        () async {
      final Win32HotkeyBackend backend = Win32HotkeyBackend(
        registerTimeout: const Duration(seconds: 5),
        workerEntrypoint: _slowReplyWorkerMain,
      );

      final ParsedHotkey hotkey = ParsedHotkey.tryParse('Ctrl+Alt+V')!;
      final Stopwatch sw = Stopwatch()..start();
      final Future<bool> pending = backend.register(hotkey, () {});

      // Allow worker startup and message posting before disposing.
      await Future<void>.delayed(const Duration(milliseconds: 30));
      await backend.dispose();

      final bool result = await pending;
      sw.stop();

      expect(result, isFalse);
      expect(backend.hasPendingRegister, isFalse);
      expect(sw.elapsedMilliseconds, lessThan(1000));
    });

    test('concurrent register and unregister calls serialize cleanly',
        () async {
      final Win32HotkeyBackend backend = Win32HotkeyBackend(
        registerTimeout: const Duration(seconds: 2),
        unregisterTimeout: const Duration(seconds: 2),
        workerEntrypoint: _serializedOrderWorkerMain,
      );
      addTearDown(backend.dispose);

      final ParsedHotkey k1 = ParsedHotkey.tryParse('Ctrl+Alt+V')!;
      final ParsedHotkey k2 = ParsedHotkey.tryParse('Ctrl+Alt+B')!;

      final Future<bool> f1 = backend.register(k1, () {});
      final Future<void> f2 = backend.unregister();
      final Future<bool> f3 = backend.register(k2, () {});

      final bool r1 = await f1;
      await f2;
      final bool r3 = await f3;

      expect(r1, isTrue);
      expect(r3, isTrue);
      expect(backend.hasPendingRegister, isFalse);
    });

    test('GlobalHotkeyController serializes concurrent updateHotkey calls',
        () async {
      final Win32HotkeyBackend backend = Win32HotkeyBackend(
        registerTimeout: const Duration(seconds: 2),
        unregisterTimeout: const Duration(seconds: 2),
        workerEntrypoint: _serializedOrderWorkerMain,
      );
      final GlobalHotkeyController controller = GlobalHotkeyController(
        backend: backend,
        onTriggered: () {},
      );
      addTearDown(controller.dispose);

      final Future<bool> first = controller.updateHotkey('Ctrl+Alt+V');
      final Future<bool> second = controller.updateHotkey('Ctrl+Alt+X');
      final List<bool> results = await Future.wait<bool>(<Future<bool>>[
        first,
        second,
      ]);

      expect(results, <bool>[true, true]);
      expect(controller.activeHotkey?.canonicalString, 'Ctrl+Alt+X');
    });
  });
}
