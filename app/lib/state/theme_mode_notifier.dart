import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'providers.dart';

/// Persistence contract for the local Flutter UI [ThemeMode] preference.
abstract class ThemeModeStore {
  Future<ThemeMode?> load();

  Future<void> save(ThemeMode mode);
}

/// In-memory [ThemeModeStore] used as the safe default in unit/widget tests.
class InMemoryThemeModeStore implements ThemeModeStore {
  InMemoryThemeModeStore([this._value]);

  ThemeMode? _value;

  ThemeMode? get current => _value;

  @override
  Future<ThemeMode?> load() async => _value;

  @override
  Future<void> save(ThemeMode mode) async {
    _value = mode;
  }
}

/// JSON file store for [ThemeMode] under `%LOCALAPPDATA%\GungnirVPN\theme_mode.json`.
class FileThemeModeStore implements ThemeModeStore {
  FileThemeModeStore({File? file}) : _fileOverride = file;

  static const String _jsonKey = 'themeMode';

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
    return File(
      '$baseDir${Platform.pathSeparator}GungnirVPN'
      '${Platform.pathSeparator}theme_mode.json',
    );
  }

  static String encodeThemeMode(ThemeMode mode) {
    switch (mode) {
      case ThemeMode.system:
        return 'system';
      case ThemeMode.light:
        return 'light';
      case ThemeMode.dark:
        return 'dark';
    }
  }

  static ThemeMode? decodeThemeMode(Object? raw) {
    if (raw is! String) {
      return null;
    }
    switch (raw.trim().toLowerCase()) {
      case 'system':
        return ThemeMode.system;
      case 'light':
        return ThemeMode.light;
      case 'dark':
        return ThemeMode.dark;
      default:
        return null;
    }
  }

  @override
  Future<ThemeMode?> load() async {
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
      return decodeThemeMode(decoded[_jsonKey]);
    } catch (_) {
      return null;
    }
  }

  @override
  Future<void> save(ThemeMode mode) async {
    final File file = resolveFile();
    await file.parent.create(recursive: true);
    await file.writeAsString(
      jsonEncode(<String, dynamic>{_jsonKey: encodeThemeMode(mode)}),
    );
  }
}

/// Manages the active Flutter UI [ThemeMode] (`system` / `dark` / `light`).
///
/// Defaults to [ThemeMode.dark] to preserve v1.0 expectations and golden tests
/// until a user explicitly chooses another mode or a persisted preference is
/// loaded via [load].
class ThemeModeNotifier extends Notifier<ThemeMode> {
  @override
  ThemeMode build() => ThemeMode.dark;

  /// Loads any previously persisted [ThemeMode] from [themeModeStoreProvider].
  Future<ThemeMode> load() async {
    try {
      final ThemeMode? saved = await ref.read(themeModeStoreProvider).load();
      if (saved != null && state != saved) {
        state = saved;
      }
    } catch (_) {
      // Non-fatal: keep default Dark theme if storage cannot be read.
    }
    return state;
  }

  /// Updates the active [ThemeMode] and persists it locally.
  Future<void> setThemeMode(ThemeMode mode) async {
    if (state != mode) {
      state = mode;
    }
    try {
      await ref.read(themeModeStoreProvider).save(mode);
    } catch (_) {
      // Non-fatal: UI still reflects the chosen theme for the current session.
    }
  }
}
