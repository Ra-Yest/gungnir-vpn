import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';

import 'package:ffi/ffi.dart';
import 'package:win32/win32.dart' show GetLastError;

/// Canonical Windows Service name for `gungnir-daemon.exe`
/// (must match `daemon-windows/service/service_windows.go` and `gungnir-vpn.iss`).
const String kDefaultDaemonServiceName = 'GungnirVPNDaemon';

/// Categorized failure reasons when restarting the Windows service via SCM.
enum ServiceRestartFailureKind {
  unsupportedPlatform,
  notInstalled,
  accessDenied,
  stopTimeout,
  startTimeout,
  scmError,
}

/// Exception thrown when restarting `GungnirVPNDaemon` via Windows SCM fails.
class ServiceRestartException implements Exception {
  const ServiceRestartException({
    required this.kind,
    required this.message,
    this.win32ErrorCode,
    this.operation,
  });

  final ServiceRestartFailureKind kind;
  final String message;
  final int? win32ErrorCode;
  final String? operation;

  @override
  String toString() =>
      'ServiceRestartException(kind=${kind.name}, op=$operation, err=$win32ErrorCode): $message';
}

typedef _OpenSCManagerWNative = IntPtr Function(
  Pointer<Utf16> lpMachineName,
  Pointer<Utf16> lpDatabaseName,
  Uint32 dwDesiredAccess,
);
typedef _OpenSCManagerWDart = int Function(
  Pointer<Utf16> lpMachineName,
  Pointer<Utf16> lpDatabaseName,
  int dwDesiredAccess,
);

typedef _OpenServiceWNative = IntPtr Function(
  IntPtr hSCManager,
  Pointer<Utf16> lpServiceName,
  Uint32 dwDesiredAccess,
);
typedef _OpenServiceWDart = int Function(
  int hSCManager,
  Pointer<Utf16> lpServiceName,
  int dwDesiredAccess,
);

typedef _ControlServiceNative = Int32 Function(
  IntPtr hService,
  Uint32 dwControl,
  Pointer<Uint32> lpServiceStatus,
);
typedef _ControlServiceDart = int Function(
  int hService,
  int dwControl,
  Pointer<Uint32> lpServiceStatus,
);

typedef _QueryServiceStatusNative = Int32 Function(
  IntPtr hService,
  Pointer<Uint32> lpServiceStatus,
);
typedef _QueryServiceStatusDart = int Function(
  int hService,
  Pointer<Uint32> lpServiceStatus,
);

typedef _StartServiceWNative = Int32 Function(
  IntPtr hService,
  Uint32 dwNumServiceArgs,
  Pointer<Pointer<Utf16>> lpServiceArgVectors,
);
typedef _StartServiceWDart = int Function(
  int hService,
  int dwNumServiceArgs,
  Pointer<Pointer<Utf16>> lpServiceArgVectors,
);

typedef _CloseServiceHandleNative = Int32 Function(IntPtr hSCObject);
typedef _CloseServiceHandleDart = int Function(int hSCObject);

const int _scManagerConnect = 0x0001;
const int _serviceQueryStatus = 0x0004;
const int _serviceStart = 0x0010;
const int _serviceStop = 0x0020;

const int _serviceControlStop = 0x00000001;

const int _serviceStopped = 0x00000001;
const int _serviceStopPending = 0x00000003;
const int _serviceRunning = 0x00000004;

const int _errAccessDenied = 5;
const int _errServiceAlreadyRunning = 1056;
const int _errServiceDoesNotExist = 1060;
const int _errServiceNotActive = 1062;

/// Restarts the `GungnirVPNDaemon` Windows service through Windows Service
/// Control Manager (SCM) without UAC elevation, relying on the SDDL
/// configured by the installer (`IU`/`BU` granted `RPWPCCLCSWLOCRRC`).
class WindowsServiceRestarter {
  WindowsServiceRestarter._();

  /// Stops and starts [serviceName] via Win32 SCM in a background isolate.
  ///
  /// Throws [ServiceRestartException] if the service is not installed (e.g.
  /// dev `--console` runs), access is denied, or stop/start times out.
  static Future<void> restartService({
    String serviceName = kDefaultDaemonServiceName,
    Duration stopTimeout = const Duration(seconds: 20),
    Duration startTimeout = const Duration(seconds: 20),
  }) {
    if (!Platform.isWindows) {
      return Future<void>.error(
        const ServiceRestartException(
          kind: ServiceRestartFailureKind.unsupportedPlatform,
          message: 'Windows SCM restart is only supported on Windows',
        ),
      );
    }

    final int stopMs = stopTimeout.inMilliseconds;
    final int startMs = startTimeout.inMilliseconds;
    return Isolate.run(
      () => _restartServiceSync(
        serviceName: serviceName,
        stopTimeoutMs: stopMs,
        startTimeoutMs: startMs,
      ),
    );
  }
}

void _restartServiceSync({
  required String serviceName,
  required int stopTimeoutMs,
  required int startTimeoutMs,
}) {
  final DynamicLibrary advapi32 = DynamicLibrary.open('advapi32.dll');

  final _OpenSCManagerWDart openSCManager =
      advapi32.lookupFunction<_OpenSCManagerWNative, _OpenSCManagerWDart>(
    'OpenSCManagerW',
  );
  final _OpenServiceWDart openService =
      advapi32.lookupFunction<_OpenServiceWNative, _OpenServiceWDart>(
    'OpenServiceW',
  );
  final _ControlServiceDart controlService =
      advapi32.lookupFunction<_ControlServiceNative, _ControlServiceDart>(
    'ControlService',
  );
  final _QueryServiceStatusDart queryServiceStatus =
      advapi32.lookupFunction<_QueryServiceStatusNative, _QueryServiceStatusDart>(
    'QueryServiceStatus',
  );
  final _StartServiceWDart startService =
      advapi32.lookupFunction<_StartServiceWNative, _StartServiceWDart>(
    'StartServiceW',
  );
  final _CloseServiceHandleDart closeServiceHandle =
      advapi32.lookupFunction<_CloseServiceHandleNative, _CloseServiceHandleDart>(
    'CloseServiceHandle',
  );

  final Pointer<Utf16> serviceNamePtr = serviceName.toNativeUtf16();
  // SERVICE_STATUS consists of 7 DWORDs (28 bytes).
  final Pointer<Uint32> statusBuf = calloc<Uint32>(7);
  int scmHandle = 0;
  int svcHandle = 0;

  try {
    scmHandle = openSCManager(nullptr, nullptr, _scManagerConnect);
    if (scmHandle == 0) {
      final int err = GetLastError();
      throw _mapWin32Error('OpenSCManager', err);
    }

    svcHandle = openService(
      scmHandle,
      serviceNamePtr,
      _serviceStart | _serviceStop | _serviceQueryStatus,
    );
    if (svcHandle == 0) {
      final int err = GetLastError();
      throw _mapWin32Error('OpenService($serviceName)', err);
    }

    if (queryServiceStatus(svcHandle, statusBuf) == 0) {
      throw _mapWin32Error('QueryServiceStatus', GetLastError());
    }

    int currentState = statusBuf[1];
    if (currentState != _serviceStopped) {
      if (currentState != _serviceStopPending) {
        if (controlService(svcHandle, _serviceControlStop, statusBuf) == 0) {
          final int err = GetLastError();
          if (err != _errServiceNotActive) {
            throw _mapWin32Error('ControlService(STOP)', err);
          }
        }
      }

      final Stopwatch stopWatch = Stopwatch()..start();
      while (true) {
        if (queryServiceStatus(svcHandle, statusBuf) == 0) {
          throw _mapWin32Error('QueryServiceStatus', GetLastError());
        }
        currentState = statusBuf[1];
        if (currentState == _serviceStopped) {
          break;
        }
        if (stopWatch.elapsedMilliseconds >= stopTimeoutMs) {
          throw ServiceRestartException(
            kind: ServiceRestartFailureKind.stopTimeout,
            operation: 'WaitForServiceStopped',
            message:
                'Service $serviceName did not stop within ${stopTimeoutMs}ms (state=$currentState)',
          );
        }
        sleep(const Duration(milliseconds: 150));
      }
    }

    if (startService(svcHandle, 0, nullptr) == 0) {
      final int err = GetLastError();
      if (err != _errServiceAlreadyRunning) {
        throw _mapWin32Error('StartService', err);
      }
    }

    final Stopwatch startWatch = Stopwatch()..start();
    while (true) {
      if (queryServiceStatus(svcHandle, statusBuf) == 0) {
        throw _mapWin32Error('QueryServiceStatus', GetLastError());
      }
      currentState = statusBuf[1];
      if (currentState == _serviceRunning) {
        break;
      }
      if (currentState == _serviceStopped) {
        final int exitCode = statusBuf[3];
        throw ServiceRestartException(
          kind: ServiceRestartFailureKind.scmError,
          operation: 'StartService',
          win32ErrorCode: exitCode,
          message:
              'Service $serviceName stopped immediately after start (exitCode=$exitCode)',
        );
      }
      if (startWatch.elapsedMilliseconds >= startTimeoutMs) {
        throw ServiceRestartException(
          kind: ServiceRestartFailureKind.startTimeout,
          operation: 'WaitForServiceRunning',
          message:
              'Service $serviceName did not reach RUNNING within ${startTimeoutMs}ms (state=$currentState)',
        );
      }
      sleep(const Duration(milliseconds: 150));
    }
  } finally {
    if (svcHandle != 0) {
      closeServiceHandle(svcHandle);
    }
    if (scmHandle != 0) {
      closeServiceHandle(scmHandle);
    }
    calloc.free(statusBuf);
    calloc.free(serviceNamePtr);
  }
}

ServiceRestartException _mapWin32Error(String operation, int errorCode) {
  if (errorCode == _errServiceDoesNotExist) {
    return ServiceRestartException(
      kind: ServiceRestartFailureKind.notInstalled,
      operation: operation,
      win32ErrorCode: errorCode,
      message: 'Windows service $kDefaultDaemonServiceName is not installed',
    );
  }
  if (errorCode == _errAccessDenied) {
    return ServiceRestartException(
      kind: ServiceRestartFailureKind.accessDenied,
      operation: operation,
      win32ErrorCode: errorCode,
      message: 'Access denied while calling $operation',
    );
  }
  return ServiceRestartException(
    kind: ServiceRestartFailureKind.scmError,
    operation: operation,
    win32ErrorCode: errorCode,
    message: '$operation failed with Win32 error $errorCode',
  );
}
