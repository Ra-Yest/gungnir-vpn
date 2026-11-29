import 'dart:ffi';
import 'dart:io';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';
import 'package:win32/win32.dart';

/// Registry path for per-user Windows logon autostart (`HKCU\...\Run`).
const String kWindowsRunRegistrySubKey =
    r'Software\Microsoft\Windows\CurrentVersion\Run';

/// Registry value name used by Gungnir VPN UI.
const String kAutostartRegistryValueName = 'GungnirVPN';

/// Formats a safe, quoted Windows `Run` registry command string.
///
/// Throws [ArgumentError] when [executablePath] is empty or contains invalid
/// control characters.
String buildAutostartCommand(
  String executablePath, {
  bool minimized = true,
}) {
  final String trimmed = executablePath.trim();
  if (trimmed.isEmpty) {
    throw ArgumentError.value(
      executablePath,
      'executablePath',
      'Executable path must not be empty',
    );
  }
  if (trimmed.contains('\x00') ||
      trimmed.contains('\n') ||
      trimmed.contains('\r')) {
    throw ArgumentError.value(
      executablePath,
      'executablePath',
      'Executable path contains invalid control characters',
    );
  }
  final String unquoted =
      trimmed.startsWith('"') && trimmed.endsWith('"') && trimmed.length >= 2
          ? trimmed.substring(1, trimmed.length - 1)
          : trimmed;
  if (unquoted.trim().isEmpty || unquoted.contains('"')) {
    throw ArgumentError.value(
      executablePath,
      'executablePath',
      'Executable path must not be empty or contain embedded quotes',
    );
  }
  return minimized ? '"$unquoted" --minimized' : '"$unquoted"';
}

/// Decodes a UTF-16 registry buffer of [byteLength] bytes without reading past
/// the allocated length and stopping at the first NUL code unit if present.
String decodeUtf16RegistryBuffer(Pointer<Uint8> buf, int byteLength) {
  if (byteLength <= 1) {
    return '';
  }
  final int maxCodeUnits = byteLength ~/ 2;
  final Uint16List units = buf.cast<Uint16>().asTypedList(maxCodeUnits);
  int length = 0;
  while (length < maxCodeUnits && units[length] != 0) {
    length++;
  }
  return buf.cast<Utf16>().toDartString(length: length);
}

/// Abstract persistence backend for `HKCU\...\Run` entries.
abstract class AutostartRegistryBackend {
  Future<String?> readValue();

  Future<void> writeValue(String command);

  Future<void> deleteValue();
}

/// Production Win32 Registry backend writing to
/// `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run`.
class Win32AutostartRegistryBackend implements AutostartRegistryBackend {
  const Win32AutostartRegistryBackend({
    this.subKey = kWindowsRunRegistrySubKey,
    this.valueName = kAutostartRegistryValueName,
  });

  final String subKey;
  final String valueName;

  @override
  Future<String?> readValue() async {
    final Pointer<HKEY> phKey = calloc<HKEY>();
    final Pointer<Utf16> subKeyPtr = subKey.toNativeUtf16();
    final Pointer<Utf16> valueNamePtr = valueName.toNativeUtf16();
    final Pointer<DWORD> typePtr = calloc<DWORD>();
    final Pointer<DWORD> sizePtr = calloc<DWORD>();
    try {
      final int openStatus = RegOpenKeyEx(
        HKEY_CURRENT_USER,
        subKeyPtr,
        0,
        KEY_QUERY_VALUE,
        phKey,
      );
      if (openStatus != ERROR_SUCCESS) {
        return null;
      }
      final int hKey = phKey.value;
      try {
        final int probeStatus = RegQueryValueEx(
          hKey,
          valueNamePtr,
          nullptr,
          typePtr,
          nullptr,
          sizePtr,
        );
        if (probeStatus != ERROR_SUCCESS || sizePtr.value == 0) {
          return null;
        }
        final int byteLen = sizePtr.value;
        // Allocate 2 extra zero-initialized bytes so the buffer is always
        // UTF-16 NUL-terminated even when the registry value lacks a trailing NUL.
        final Pointer<Uint8> buf = calloc<Uint8>(byteLen + 2);
        try {
          sizePtr.value = byteLen;
          final int readStatus = RegQueryValueEx(
            hKey,
            valueNamePtr,
            nullptr,
            typePtr,
            buf,
            sizePtr,
          );
          if (readStatus != ERROR_SUCCESS) {
            return null;
          }
          if (typePtr.value != REG_SZ && typePtr.value != REG_EXPAND_SZ) {
            return null;
          }
          final int actualBytes =
              sizePtr.value < byteLen ? sizePtr.value : byteLen;
          return decodeUtf16RegistryBuffer(buf, actualBytes);
        } finally {
          calloc.free(buf);
        }
      } finally {
        RegCloseKey(hKey);
      }
    } finally {
      calloc.free(sizePtr);
      calloc.free(typePtr);
      calloc.free(valueNamePtr);
      calloc.free(subKeyPtr);
      calloc.free(phKey);
    }
  }

  @override
  Future<void> writeValue(String command) async {
    final Pointer<HKEY> phKey = calloc<HKEY>();
    final Pointer<DWORD> dispositionPtr = calloc<DWORD>();
    final Pointer<Utf16> subKeyPtr = subKey.toNativeUtf16();
    final Pointer<Utf16> valueNamePtr = valueName.toNativeUtf16();
    final Pointer<Utf16> dataPtr = command.toNativeUtf16();
    try {
      final int createStatus = RegCreateKeyEx(
        HKEY_CURRENT_USER,
        subKeyPtr,
        0,
        nullptr,
        REG_OPTION_NON_VOLATILE,
        KEY_SET_VALUE,
        nullptr,
        phKey,
        dispositionPtr,
      );
      if (createStatus != ERROR_SUCCESS) {
        throw WindowsException(HRESULT_FROM_WIN32(createStatus));
      }
      final int hKey = phKey.value;
      try {
        final int byteLen = (command.length + 1) * 2;
        final int setStatus = RegSetValueEx(
          hKey,
          valueNamePtr,
          0,
          REG_SZ,
          dataPtr.cast<Uint8>(),
          byteLen,
        );
        if (setStatus != ERROR_SUCCESS) {
          throw WindowsException(HRESULT_FROM_WIN32(setStatus));
        }
      } finally {
        RegCloseKey(hKey);
      }
    } finally {
      calloc.free(dataPtr);
      calloc.free(valueNamePtr);
      calloc.free(subKeyPtr);
      calloc.free(dispositionPtr);
      calloc.free(phKey);
    }
  }

  @override
  Future<void> deleteValue() async {
    final Pointer<HKEY> phKey = calloc<HKEY>();
    final Pointer<Utf16> subKeyPtr = subKey.toNativeUtf16();
    final Pointer<Utf16> valueNamePtr = valueName.toNativeUtf16();
    try {
      final int openStatus = RegOpenKeyEx(
        HKEY_CURRENT_USER,
        subKeyPtr,
        0,
        KEY_SET_VALUE,
        phKey,
      );
      if (openStatus == ERROR_FILE_NOT_FOUND) {
        return;
      }
      if (openStatus != ERROR_SUCCESS) {
        throw WindowsException(HRESULT_FROM_WIN32(openStatus));
      }
      final int hKey = phKey.value;
      try {
        final int delStatus = RegDeleteValue(hKey, valueNamePtr);
        if (delStatus != ERROR_SUCCESS && delStatus != ERROR_FILE_NOT_FOUND) {
          throw WindowsException(HRESULT_FROM_WIN32(delStatus));
        }
      } finally {
        RegCloseKey(hKey);
      }
    } finally {
      calloc.free(valueNamePtr);
      calloc.free(subKeyPtr);
      calloc.free(phKey);
    }
  }
}

/// Idempotent HKCU Windows autostart helper.
class AutostartHelper {
  AutostartHelper({AutostartRegistryBackend? backend})
      : _backend = backend ?? const Win32AutostartRegistryBackend();

  final AutostartRegistryBackend _backend;

  Future<bool> isEnabled() async {
    final String? value = await _backend.readValue();
    return value != null && value.trim().isNotEmpty;
  }

  Future<void> enable({
    String? executablePath,
    bool minimized = true,
  }) async {
    final String exe = executablePath ?? Platform.resolvedExecutable;
    final String desired = buildAutostartCommand(exe, minimized: minimized);
    final String? existing = await _backend.readValue();
    if (existing == desired) {
      return;
    }
    await _backend.writeValue(desired);
  }

  Future<void> disable() async {
    final String? existing = await _backend.readValue();
    if (existing == null) {
      return;
    }
    await _backend.deleteValue();
  }

  Future<void> setEnabled(
    bool enabled, {
    String? executablePath,
    bool minimized = true,
  }) async {
    if (enabled) {
      await enable(executablePath: executablePath, minimized: minimized);
    } else {
      await disable();
    }
  }
}
