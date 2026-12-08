import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';

import 'package:ffi/ffi.dart';
import 'package:win32/win32.dart';

/// Injectable file picker and I/O abstraction for settings backup export/import
/// so widget tests never open native Windows file dialogs.
abstract class BackupFilePicker {
  /// Opens a save dialog for `.json` backup export, returning the selected path
  /// or `null` when the user cancels.
  Future<String?> pickSaveJsonPath({
    String suggestedFileName = 'gungnir-settings-backup.json',
    String dialogTitle = 'Сохранить резервную копию настроек',
  });

  /// Opens a file selection dialog for `.json` backup import, returning the
  /// selected path or `null` when the user cancels.
  Future<String?> pickOpenJsonPath({
    String dialogTitle = 'Выбрать файл резервной копии',
  });

  /// Returns the size of [path] in bytes before reading it into memory.
  Future<int> getFileSize(String path);

  /// Reads raw bytes from [path].
  Future<List<int>> readFileBytes(String path);

  /// Writes raw [bytes] to [path].
  Future<void> writeFileBytes(String path, List<int> bytes);
}

/// Production Windows file picker backed by `GetSaveFileNameW` /
/// `GetOpenFileNameW` from `package:win32` (`comdlg32.dll`).
class Win32BackupFilePicker implements BackupFilePicker {
  const Win32BackupFilePicker();

  static const int _maxPathUnits = 4096;
  static const String _jsonFilter =
      'JSON (*.json)\u0000*.json\u0000Все файлы (*.*)\u0000*.*\u0000';

  static int _commDlgExtendedError() {
    final DynamicLibrary comdlg32 = DynamicLibrary.open('comdlg32.dll');
    final int Function() fn =
        comdlg32.lookupFunction<Uint32 Function(), int Function()>(
      'CommDlgExtendedError',
    );
    return fn();
  }

  @override
  Future<String?> pickSaveJsonPath({
    String suggestedFileName = 'gungnir-settings-backup.json',
    String dialogTitle = 'Сохранить резервную копию настроек',
  }) async {
    if (!Platform.isWindows) {
      throw UnsupportedError('Win32BackupFilePicker is supported on Windows');
    }
    final int ownerHwnd = GetForegroundWindow();
    return Isolate.run<String?>(
      () => _runWin32FileDialog(
        isSave: true,
        ownerHwnd: ownerHwnd,
        suggestedFileName: suggestedFileName,
        dialogTitle: dialogTitle,
      ),
    );
  }

  @override
  Future<String?> pickOpenJsonPath({
    String dialogTitle = 'Выбрать файл резервной копии',
  }) async {
    if (!Platform.isWindows) {
      throw UnsupportedError('Win32BackupFilePicker is supported on Windows');
    }
    final int ownerHwnd = GetForegroundWindow();
    return Isolate.run<String?>(
      () => _runWin32FileDialog(
        isSave: false,
        ownerHwnd: ownerHwnd,
        suggestedFileName: '',
        dialogTitle: dialogTitle,
      ),
    );
  }

  @override
  Future<int> getFileSize(String path) => File(path).length();

  @override
  Future<List<int>> readFileBytes(String path) => File(path).readAsBytes();

  @override
  Future<void> writeFileBytes(String path, List<int> bytes) async {
    await File(path).writeAsBytes(bytes, flush: true);
  }

  static String? _runWin32FileDialog({
    required bool isSave,
    required int ownerHwnd,
    required String suggestedFileName,
    required String dialogTitle,
  }) {
    return using<String?>((Arena arena) {
      final Pointer<Uint16> fileBuffer = arena<Uint16>(_maxPathUnits);
      if (suggestedFileName.isNotEmpty) {
        final List<int> units = suggestedFileName.codeUnits;
        final int copyLen =
            units.length < _maxPathUnits - 1 ? units.length : _maxPathUnits - 1;
        fileBuffer.asTypedList(_maxPathUnits).setRange(0, copyLen, units);
        fileBuffer[copyLen] = 0;
      }

      final Pointer<OPENFILENAME> ofn = arena<OPENFILENAME>();
      ofn.ref
        ..lStructSize = sizeOf<OPENFILENAME>()
        ..hwndOwner = ownerHwnd
        ..lpstrFilter = _jsonFilter.toNativeUtf16(allocator: arena)
        ..nFilterIndex = 1
        ..lpstrFile = fileBuffer.cast<Utf16>()
        ..nMaxFile = _maxPathUnits
        ..lpstrTitle = dialogTitle.toNativeUtf16(allocator: arena)
        ..lpstrDefExt = 'json'.toNativeUtf16(allocator: arena)
        ..Flags = isSave
            ? (OFN_EXPLORER |
                OFN_PATHMUSTEXIST |
                OFN_OVERWRITEPROMPT |
                OFN_NOCHANGEDIR)
            : (OFN_EXPLORER |
                OFN_PATHMUSTEXIST |
                OFN_FILEMUSTEXIST |
                OFN_NOCHANGEDIR);

      final int ok = isSave ? GetSaveFileName(ofn) : GetOpenFileName(ofn);
      if (ok != 0) {
        final String selected = fileBuffer.cast<Utf16>().toDartString().trim();
        return selected.isEmpty ? null : selected;
      }

      final int errCode = _commDlgExtendedError();
      if (errCode == 0) {
        // User cancelled or closed the dialog.
        return null;
      }
      throw StateError(
        'Win32 file dialog failed (CommDlgExtendedError=0x${errCode.toRadixString(16)})',
      );
    });
  }
}
