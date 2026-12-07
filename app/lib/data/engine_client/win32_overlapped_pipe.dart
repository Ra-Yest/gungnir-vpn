import 'dart:async';
import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:win32/win32.dart';

import 'ipc_framing.dart';

/// Abstraction over a length-prefixed binary Protobuf pipe transport so
/// [PipeEngineClient] can run over real Win32 overlapped pipes in production
/// and deterministic in-memory transports in unit tests.
abstract class IpcPipeTransport {
  Stream<Uint8List> get incomingFrames;

  bool get isClosed;

  Future<void> sendFrame(Uint8List payload);

  Future<void> close();
}

typedef IpcPipeTransportFactory = Future<IpcPipeTransport> Function(
  String pipeName,
);

typedef _WaitForMultipleObjectsNative = Uint32 Function(
  Uint32 nCount,
  Pointer<IntPtr> lpHandles,
  Int32 bWaitAll,
  Uint32 dwMilliseconds,
);
typedef _WaitForMultipleObjectsDart = int Function(
  int nCount,
  Pointer<IntPtr> lpHandles,
  int bWaitAll,
  int dwMilliseconds,
);

typedef _WaitNamedPipeWNative = Int32 Function(
  Pointer<Utf16> lpNamedPipeName,
  Uint32 nTimeOut,
);
typedef _WaitNamedPipeWDart = int Function(
  Pointer<Utf16> lpNamedPipeName,
  int nTimeOut,
);

typedef _CreateFileWNative = IntPtr Function(
  Pointer<Utf16> lpFileName,
  Uint32 dwDesiredAccess,
  Uint32 dwShareMode,
  Pointer<SECURITY_ATTRIBUTES> lpSecurityAttributes,
  Uint32 dwCreationDisposition,
  Uint32 dwFlagsAndAttributes,
  IntPtr hTemplateFile,
);
typedef _CreateFileWDart = int Function(
  Pointer<Utf16> lpFileName,
  int dwDesiredAccess,
  int dwShareMode,
  Pointer<SECURITY_ATTRIBUTES> lpSecurityAttributes,
  int dwCreationDisposition,
  int dwFlagsAndAttributes,
  int hTemplateFile,
);

typedef _ReadFileNative = Int32 Function(
  IntPtr hFile,
  Pointer<Uint8> lpBuffer,
  Uint32 nNumberOfBytesToRead,
  Pointer<Uint32> lpNumberOfBytesRead,
  Pointer<OVERLAPPED> lpOverlapped,
);
typedef _ReadFileDart = int Function(
  int hFile,
  Pointer<Uint8> lpBuffer,
  int nNumberOfBytesToRead,
  Pointer<Uint32> lpNumberOfBytesRead,
  Pointer<OVERLAPPED> lpOverlapped,
);

typedef _WriteFileNative = Int32 Function(
  IntPtr hFile,
  Pointer<Uint8> lpBuffer,
  Uint32 nNumberOfBytesToWrite,
  Pointer<Uint32> lpNumberOfBytesWritten,
  Pointer<OVERLAPPED> lpOverlapped,
);
typedef _WriteFileDart = int Function(
  int hFile,
  Pointer<Uint8> lpBuffer,
  int nNumberOfBytesToWrite,
  Pointer<Uint32> lpNumberOfBytesWritten,
  Pointer<OVERLAPPED> lpOverlapped,
);

typedef _GetOverlappedResultNative = Int32 Function(
  IntPtr hFile,
  Pointer<OVERLAPPED> lpOverlapped,
  Pointer<Uint32> lpNumberOfBytesTransferred,
  Int32 bWait,
);
typedef _GetOverlappedResultDart = int Function(
  int hFile,
  Pointer<OVERLAPPED> lpOverlapped,
  Pointer<Uint32> lpNumberOfBytesTransferred,
  int bWait,
);

typedef _GetLastErrorNative = Uint32 Function();
typedef _GetLastErrorDart = int Function();

final DynamicLibrary _kernel32Lib = DynamicLibrary.open('kernel32.dll');
final _WaitForMultipleObjectsDart _waitForMultipleObjects = _kernel32Lib
    .lookupFunction<_WaitForMultipleObjectsNative, _WaitForMultipleObjectsDart>(
  'WaitForMultipleObjects',
);
final _WaitNamedPipeWDart _waitNamedPipeW =
    _kernel32Lib.lookupFunction<_WaitNamedPipeWNative, _WaitNamedPipeWDart>(
  'WaitNamedPipeW',
);
// Leaf bindings prevent Dart FFI Native->VM safepoint transitions from
// clobbering thread-local LastError before GetLastError() is read.
final _CreateFileWDart _createFileW = _kernel32Lib
    .lookupFunction<_CreateFileWNative, _CreateFileWDart>(
  'CreateFileW',
  isLeaf: true,
);
final _ReadFileDart _readFile = _kernel32Lib
    .lookupFunction<_ReadFileNative, _ReadFileDart>(
  'ReadFile',
  isLeaf: true,
);
final _WriteFileDart _writeFile = _kernel32Lib
    .lookupFunction<_WriteFileNative, _WriteFileDart>(
  'WriteFile',
  isLeaf: true,
);
final _GetOverlappedResultDart _getOverlappedResult = _kernel32Lib
    .lookupFunction<_GetOverlappedResultNative, _GetOverlappedResultDart>(
  'GetOverlappedResult',
  isLeaf: true,
);
final _GetLastErrorDart _getLastError = _kernel32Lib
    .lookupFunction<_GetLastErrorNative, _GetLastErrorDart>(
  'GetLastError',
  isLeaf: true,
);

/// Pure-Dart Windows Named Pipe client using `FILE_FLAG_OVERLAPPED` and
/// dedicated background isolates for non-blocking duplex I/O.
class Win32OverlappedPipeTransport implements IpcPipeTransport {
  Win32OverlappedPipeTransport._({
    required int pipeHandle,
    required int closeEventHandle,
    required SendPort writerPort,
    required ReceivePort readerReceivePort,
    required ReceivePort writerDonePort,
    required Completer<void> readerDone,
    required Completer<void> writerDone,
  })  : _pipeHandle = pipeHandle,
        _closeEventHandle = closeEventHandle,
        _writerPort = writerPort,
        _readerReceivePort = readerReceivePort,
        _writerDonePort = writerDonePort,
        _readerDone = readerDone,
        _writerDone = writerDone {
    _readerReceivePort.listen(
      _handleReaderMessage,
      onDone: () {
        if (!_readerDone.isCompleted) {
          _readerDone.complete();
        }
      },
    );
    _writerDonePort.listen(
      (dynamic msg) {
        if (msg is List && msg.isNotEmpty && msg[0] == 'err') {
          final int errCode = msg[1] as int;
          final String errMsg = msg[2] as String;
          if (!_incomingController.isClosed) {
            _incomingController.addError(
              IpcFramingException(
                pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
                'pipe write failed (win32=$errCode): $errMsg',
              ),
            );
          }
          unawaited(close());
          return;
        }
        if (!_writerDone.isCompleted) {
          _writerDone.complete();
        }
      },
      onDone: () {
        if (!_writerDone.isCompleted) {
          _writerDone.complete();
        }
      },
    );
  }

  final int _pipeHandle;
  final int _closeEventHandle;
  final SendPort _writerPort;
  final ReceivePort _readerReceivePort;
  final ReceivePort _writerDonePort;
  final Completer<void> _readerDone;
  final Completer<void> _writerDone;

  final StreamController<Uint8List> _incomingController =
      StreamController<Uint8List>.broadcast();
  bool _closed = false;
  Future<void>? _closeFuture;

  @override
  Stream<Uint8List> get incomingFrames => _incomingController.stream;

  @override
  bool get isClosed => _closed;

  /// Connects to [pipeName] using `FILE_FLAG_OVERLAPPED` in a background
  /// isolate, retrying `ERROR_PIPE_BUSY` up to [timeout].
  static Future<Win32OverlappedPipeTransport> connect(
    String pipeName, {
    Duration timeout = const Duration(seconds: 5),
  }) async {
    if (!Platform.isWindows) {
      throw UnsupportedError(
        'Win32OverlappedPipeTransport is supported on Windows only',
      );
    }

    final int deadlineMs = DateTime.now().millisecondsSinceEpoch +
        timeout.inMilliseconds.clamp(50, 60000);

    final (int hPipe, int hCloseEvt) = await Isolate.run<(int, int)>(() {
      final Pointer<Utf16> pipePtr = pipeName.toNativeUtf16();
      try {
        while (true) {
          final int handle = _createFileW(
            pipePtr,
            GENERIC_READ | GENERIC_WRITE,
            0,
            nullptr,
            OPEN_EXISTING,
            FILE_FLAG_OVERLAPPED,
            0,
          );
          final int err =
              (handle == INVALID_HANDLE_VALUE || handle == 0) ? _getLastError() : 0;
          if (handle != INVALID_HANDLE_VALUE && handle != 0) {
            final int closeEvt = CreateEvent(nullptr, 1, 0, nullptr);
            if (closeEvt == 0) {
              final int evtErr = _getLastError();
              CloseHandle(handle);
              throw StateError('CreateEvent failed with win32=$evtErr');
            }
            return (handle, closeEvt);
          }

          final int remainingMs =
              deadlineMs - DateTime.now().millisecondsSinceEpoch;
          if (remainingMs <= 0) {
            throw StateError(
              'CreateFile($pipeName) failed with win32=$err (timeout)',
            );
          }
          if (err == ERROR_PIPE_BUSY) {
            _waitNamedPipeW(pipePtr, remainingMs.clamp(10, 200));
            sleep(const Duration(milliseconds: 10));
            continue;
          }
          if (err == ERROR_FILE_NOT_FOUND && remainingMs > 20) {
            sleep(const Duration(milliseconds: 20));
            continue;
          }
          throw StateError('CreateFile($pipeName) failed with win32=$err');
        }
      } finally {
        calloc.free(pipePtr);
      }
    });

    final ReceivePort readerReceivePort = ReceivePort();
    final ReceivePort readerBootPort = ReceivePort();
    final ReceivePort writerBootPort = ReceivePort();
    final ReceivePort writerDonePort = ReceivePort();
    final Completer<void> readerDone = Completer<void>();
    final Completer<void> writerDone = Completer<void>();

    await Isolate.spawn<_WriterInit>(
      _writerIsolateMain,
      _WriterInit(
        pipeHandle: hPipe,
        closeEventHandle: hCloseEvt,
        bootPort: writerBootPort.sendPort,
        donePort: writerDonePort.sendPort,
      ),
      debugName: 'gungnir-pipe-writer',
    );

    final SendPort writerPort = await writerBootPort.first as SendPort;
    writerBootPort.close();

    final Win32OverlappedPipeTransport transport =
        Win32OverlappedPipeTransport._(
      pipeHandle: hPipe,
      closeEventHandle: hCloseEvt,
      writerPort: writerPort,
      readerReceivePort: readerReceivePort,
      writerDonePort: writerDonePort,
      readerDone: readerDone,
      writerDone: writerDone,
    );

    await Isolate.spawn<_ReaderInit>(
      _readerIsolateMain,
      _ReaderInit(
        pipeHandle: hPipe,
        closeEventHandle: hCloseEvt,
        bootPort: readerBootPort.sendPort,
        outPort: readerReceivePort.sendPort,
      ),
      debugName: 'gungnir-pipe-reader',
    );
    await readerBootPort.first;
    readerBootPort.close();

    return transport;
  }

  void _handleReaderMessage(dynamic msg) {
    if (msg == null) {
      if (!_readerDone.isCompleted) {
        _readerDone.complete();
      }
      unawaited(close());
      return;
    }
    if (msg is TransferableTypedData) {
      final Uint8List bytes = msg.materialize().asUint8List();
      if (!_incomingController.isClosed) {
        _incomingController.add(bytes);
      }
      return;
    }
    if (msg is Uint8List) {
      if (!_incomingController.isClosed) {
        _incomingController.add(msg);
      }
      return;
    }
    if (msg is List && msg.isNotEmpty) {
      final String tag = msg[0] as String;
      if (tag == 'frame_err') {
        final int codeInt = msg[1] as int;
        final String errMsg = msg[2] as String;
        final int? declaredLen = msg[3] as int?;
        if (!_incomingController.isClosed) {
          _incomingController.addError(
            IpcFramingException(
              pb.ErrorCode.valueOf(codeInt) ??
                  pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
              errMsg,
              declaredLength: declaredLen,
            ),
          );
        }
        unawaited(close());
      } else if (tag == 'io_err') {
        final int errCode = msg[1] as int;
        if (!_incomingController.isClosed) {
          _incomingController.addError(
            StateError('pipe read failed (win32=$errCode)'),
          );
        }
        unawaited(close());
      }
    }
  }

  @override
  Future<void> sendFrame(Uint8List payload) async {
    if (_closed) {
      throw StateError('pipe transport is closed');
    }
    final Uint8List framed = encodeIpcFrame(payload);
    _writerPort.send(TransferableTypedData.fromList(<Uint8List>[framed]));
  }

  @override
  Future<void> close() {
    if (_closeFuture != null) {
      return _closeFuture!;
    }
    _closed = true;
    _closeFuture = _performClose();
    return _closeFuture!;
  }

  Future<void> _performClose() async {
    SetEvent(_closeEventHandle);
    CancelIoEx(_pipeHandle, nullptr);
    _writerPort.send(null);

    await Future.wait<void>(<Future<void>>[
      _readerDone.future.timeout(
        const Duration(seconds: 2),
        onTimeout: () {},
      ),
      _writerDone.future.timeout(
        const Duration(seconds: 2),
        onTimeout: () {},
      ),
    ]);

    _readerReceivePort.close();
    _writerDonePort.close();
    CloseHandle(_pipeHandle);
    CloseHandle(_closeEventHandle);

    if (!_incomingController.isClosed) {
      await _incomingController.close();
    }
  }
}

final class _ReaderInit {
  const _ReaderInit({
    required this.pipeHandle,
    required this.closeEventHandle,
    required this.bootPort,
    required this.outPort,
  });

  final int pipeHandle;
  final int closeEventHandle;
  final SendPort bootPort;
  final SendPort outPort;
}

final class _WriterInit {
  const _WriterInit({
    required this.pipeHandle,
    required this.closeEventHandle,
    required this.bootPort,
    required this.donePort,
  });

  final int pipeHandle;
  final int closeEventHandle;
  final SendPort bootPort;
  final SendPort donePort;
}

void _readerIsolateMain(_ReaderInit init) {
  init.bootPort.send(true);
  const int chunkSize = 65536;
  final int readEvent = CreateEvent(nullptr, 1, 0, nullptr);
  final Pointer<Uint8> buf = calloc<Uint8>(chunkSize);
  final Pointer<OVERLAPPED> ov = calloc<OVERLAPPED>();
  final Pointer<Uint32> bytesReadPtr = calloc<Uint32>();
  final Pointer<IntPtr> waitHandles = calloc<IntPtr>(2);
  waitHandles[0] = readEvent;
  waitHandles[1] = init.closeEventHandle;

  final IpcFrameDecoder decoder = IpcFrameDecoder();

  try {
    while (true) {
      ResetEvent(readEvent);
      ov.ref.Internal = 0;
      ov.ref.InternalHigh = 0;
      ov.ref.Offset = 0;
      ov.ref.OffsetHigh = 0;
      ov.ref.hEvent = readEvent;
      bytesReadPtr.value = 0;

      final int ok = _readFile(
        init.pipeHandle,
        buf,
        chunkSize,
        bytesReadPtr,
        ov,
      );
      final int err = ok == 0 ? _getLastError() : 0;

      int transferred = 0;
      if (ok != 0) {
        transferred = bytesReadPtr.value;
      } else {
        if (err == ERROR_BROKEN_PIPE ||
            err == ERROR_NO_DATA ||
            err == ERROR_HANDLE_EOF ||
            err == ERROR_OPERATION_ABORTED) {
          break;
        }
        // Windows writes STATUS_PENDING (0x103) to OVERLAPPED.Internal when
        // ReadFile pends asynchronously.
        const int statusPending = 0x103;
        if (err != ERROR_IO_PENDING &&
            !(err == 0 && ov.ref.Internal == statusPending)) {
          init.outPort.send(<Object>['io_err', err]);
          break;
        }

        final int waitRes = _waitForMultipleObjects(2, waitHandles, 0, INFINITE);
        if (waitRes != WAIT_OBJECT_0) {
          CancelIoEx(init.pipeHandle, ov);
          _getOverlappedResult(init.pipeHandle, ov, bytesReadPtr, 1);
          break;
        }

        final int ovOk =
            _getOverlappedResult(init.pipeHandle, ov, bytesReadPtr, 1);
        final int ovErr = ovOk == 0 ? _getLastError() : 0;
        if (ovOk == 0) {
          if (ovErr == ERROR_BROKEN_PIPE ||
              ovErr == ERROR_NO_DATA ||
              ovErr == ERROR_HANDLE_EOF ||
              ovErr == ERROR_OPERATION_ABORTED) {
            break;
          }
          init.outPort.send(<Object>['io_err', ovErr]);
          break;
        }
        transferred = bytesReadPtr.value;
      }

      if (transferred == 0) {
        break;
      }

      final Uint8List chunk = Uint8List.fromList(buf.asTypedList(transferred));
      try {
        final List<Uint8List> frames = decoder.addChunk(chunk);
        for (final Uint8List frame in frames) {
          init.outPort.send(
            TransferableTypedData.fromList(<Uint8List>[frame]),
          );
        }
      } on IpcFramingException catch (fe) {
        init.outPort.send(<Object?>[
          'frame_err',
          fe.code.value,
          fe.message,
          fe.declaredLength,
        ]);
        break;
      }
    }
  } finally {
    calloc.free(waitHandles);
    calloc.free(bytesReadPtr);
    calloc.free(ov);
    calloc.free(buf);
    if (readEvent != 0) {
      CloseHandle(readEvent);
    }
    init.outPort.send(null);
  }
}

void _writerIsolateMain(_WriterInit init) {
  final ReceivePort inbox = ReceivePort();
  init.bootPort.send(inbox.sendPort);

  final int writeEvent = CreateEvent(nullptr, 1, 0, nullptr);
  final Pointer<OVERLAPPED> ov = calloc<OVERLAPPED>();
  final Pointer<Uint32> writtenPtr = calloc<Uint32>();
  final Pointer<IntPtr> waitHandles = calloc<IntPtr>(2);
  waitHandles[0] = writeEvent;
  waitHandles[1] = init.closeEventHandle;

  inbox.listen((dynamic msg) {
    if (msg == null) {
      inbox.close();
      return;
    }
    final Uint8List data = msg is TransferableTypedData
        ? msg.materialize().asUint8List()
        : (msg as Uint8List);

    final Pointer<Uint8> nativeBuf = calloc<Uint8>(data.length);
    try {
      nativeBuf.asTypedList(data.length).setAll(0, data);
      int offset = 0;
      while (offset < data.length) {
        ResetEvent(writeEvent);
        ov.ref.Internal = 0;
        ov.ref.InternalHigh = 0;
        ov.ref.Offset = 0;
        ov.ref.OffsetHigh = 0;
        ov.ref.hEvent = writeEvent;
        writtenPtr.value = 0;

        final Pointer<Uint8> slicePtr = Pointer<Uint8>.fromAddress(
          nativeBuf.address + offset,
        );
        final int ok = _writeFile(
          init.pipeHandle,
          slicePtr,
          data.length - offset,
          writtenPtr,
          ov,
        );
        final int err = ok == 0 ? _getLastError() : 0;

        int written = 0;
        if (ok != 0) {
          written = writtenPtr.value;
        } else {
          if (err == ERROR_OPERATION_ABORTED) {
            inbox.close();
            return;
          }
          const int statusPending = 0x103;
          if (err != ERROR_IO_PENDING &&
              !(err == 0 && ov.ref.Internal == statusPending)) {
            init.donePort.send(<Object>['err', err, 'WriteFile failed']);
            inbox.close();
            return;
          }
          final int waitRes =
              _waitForMultipleObjects(2, waitHandles, 0, INFINITE);
          if (waitRes != WAIT_OBJECT_0) {
            CancelIoEx(init.pipeHandle, ov);
            _getOverlappedResult(init.pipeHandle, ov, writtenPtr, 1);
            inbox.close();
            return;
          }
          final int ovOk =
              _getOverlappedResult(init.pipeHandle, ov, writtenPtr, 1);
          final int ovErr = ovOk == 0 ? _getLastError() : 0;
          if (ovOk == 0) {
            if (ovErr != ERROR_OPERATION_ABORTED) {
              init.donePort
                  .send(<Object>['err', ovErr, 'GetOverlappedResult failed']);
            }
            inbox.close();
            return;
          }
          written = writtenPtr.value;
        }

        if (written <= 0) {
          init.donePort.send(<Object>['err', 0, 'zero bytes written']);
          inbox.close();
          return;
        }
        offset += written;
      }
    } finally {
      calloc.free(nativeBuf);
    }
  }, onDone: () {
    calloc.free(waitHandles);
    calloc.free(writtenPtr);
    calloc.free(ov);
    if (writeEvent != 0) {
      CloseHandle(writeEvent);
    }
    init.donePort.send('done');
  });
}
