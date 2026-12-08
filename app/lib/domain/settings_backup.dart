import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

/// Maximum permitted backup JSON file size on the client (`256 KiB`).
const int kMaxSettingsBackupBytes = 256 * 1024;

/// Supported backup schema version matching `engine/backup/backup.go`.
const int kSupportedSettingsBackupSchemaVersion = 1;

/// Categorized client-side backup validation errors (never embedding secrets).
enum BackupParseErrorKind {
  empty,
  tooLarge,
  invalidUtf8,
  invalidJson,
  unsupportedSchema,
  invalidFormat,
}

/// Exception thrown when a settings backup file fails client-side validation
/// before invoking `ImportSettingsBackup` IPC.
class BackupParseException implements Exception {
  const BackupParseException(this.kind);

  final BackupParseErrorKind kind;

  @override
  String toString() => 'BackupParseException(${kind.name})';
}

/// Safe, secret-free preview metadata extracted from a validated backup JSON.
@immutable
class SettingsBackupPreview {
  const SettingsBackupPreview({
    required this.schemaVersion,
    required this.hasSettings,
    required this.hasRules,
    required this.favoritesCount,
    required this.hasZapret,
    required this.subscriptionsCount,
    required this.manualServersCount,
  });

  final int schemaVersion;
  final bool hasSettings;
  final bool hasRules;
  final int favoritesCount;
  final bool hasZapret;
  final int subscriptionsCount;
  final int manualServersCount;

  bool get hasFavorites => favoritesCount > 0;
}

const Set<String> _kAllowedTopLevelKeys = <String>{
  'schema_version',
  'settings',
  'favorites',
  'zapret',
  'subscriptions',
  'manual_servers',
};

/// Validates [bytes] (and optional [reportedSizeBytes]) against the backup
/// schema (`schema_version == 1`, `<= 256 KiB`) and extracts a secret-free
/// [SettingsBackupPreview].
SettingsBackupPreview parseSettingsBackupPreview(
  List<int> bytes, {
  int? reportedSizeBytes,
}) {
  final int effectiveSize = reportedSizeBytes ?? bytes.length;
  if (effectiveSize > kMaxSettingsBackupBytes ||
      bytes.length > kMaxSettingsBackupBytes) {
    throw const BackupParseException(BackupParseErrorKind.tooLarge);
  }
  if (bytes.isEmpty) {
    throw const BackupParseException(BackupParseErrorKind.empty);
  }

  final String text;
  try {
    text = utf8.decode(bytes);
  } on FormatException {
    throw const BackupParseException(BackupParseErrorKind.invalidUtf8);
  }

  final Object? decoded;
  try {
    decoded = jsonDecode(text);
  } on FormatException {
    throw const BackupParseException(BackupParseErrorKind.invalidJson);
  }

  if (decoded is! Map<String, dynamic>) {
    throw const BackupParseException(BackupParseErrorKind.invalidJson);
  }

  for (final String key in decoded.keys) {
    if (!_kAllowedTopLevelKeys.contains(key)) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
  }

  final Object? rawSchema = decoded['schema_version'];
  if (rawSchema is! int) {
    throw const BackupParseException(BackupParseErrorKind.invalidFormat);
  }
  if (rawSchema != kSupportedSettingsBackupSchemaVersion) {
    throw const BackupParseException(BackupParseErrorKind.unsupportedSchema);
  }

  final Object? rawSettings = decoded['settings'];
  final Object? rawFavorites = decoded['favorites'];
  final Object? rawZapret = decoded['zapret'];
  if (rawSettings is! Map<String, dynamic> ||
      rawFavorites is! List<dynamic> ||
      rawZapret is! Map<String, dynamic>) {
    throw const BackupParseException(BackupParseErrorKind.invalidFormat);
  }

  try {
    final pb.Settings parsed = pb.Settings();
    parsed.mergeFromProto3Json(rawSettings, ignoreUnknownFields: false);
  } catch (_) {
    throw const BackupParseException(BackupParseErrorKind.invalidFormat);
  }

  for (final Object? fav in rawFavorites) {
    if (fav is! String || fav.trim().isEmpty) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
  }

  final List<dynamic> subscriptions;
  final Object? rawSubscriptions = decoded['subscriptions'];
  if (rawSubscriptions == null) {
    subscriptions = const <dynamic>[];
  } else if (rawSubscriptions is List<dynamic>) {
    subscriptions = rawSubscriptions;
  } else {
    throw const BackupParseException(BackupParseErrorKind.invalidFormat);
  }

  for (final Object? item in subscriptions) {
    if (item is! Map<String, dynamic>) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
    final Object? rawUrl = item['url'];
    final Object? rawTitle = item['title'];
    if (rawUrl is! String ||
        rawUrl.trim().isEmpty ||
        (rawTitle != null && rawTitle is! String)) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
    final Uri? uri = Uri.tryParse(rawUrl.trim());
    final String scheme = uri?.scheme.toLowerCase() ?? '';
    if (uri == null ||
        uri.host.isEmpty ||
        (scheme != 'http' && scheme != 'https')) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
  }

  final List<dynamic> manualServers;
  final Object? rawManuals = decoded['manual_servers'];
  if (rawManuals == null) {
    manualServers = const <dynamic>[];
  } else if (rawManuals is List<dynamic>) {
    manualServers = rawManuals;
  } else {
    throw const BackupParseException(BackupParseErrorKind.invalidFormat);
  }

  for (final Object? item in manualServers) {
    if (item is! Map<String, dynamic>) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
    final Object? rawUri = item['uri'];
    final Object? rawName = item['name'];
    if (rawUri is! String ||
        rawUri.trim().isEmpty ||
        (rawName != null && rawName is! String)) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
    final Uri? uri = Uri.tryParse(rawUri.trim());
    if (uri == null ||
        uri.scheme.toLowerCase() != 'vless' ||
        uri.host.isEmpty) {
      throw const BackupParseException(BackupParseErrorKind.invalidFormat);
    }
  }

  final bool hasRules = rawSettings['rules'] is Map;
  final String zapretStrategyId =
      rawZapret['strategy_id'] is String ? rawZapret['strategy_id'] as String : '';

  return SettingsBackupPreview(
    schemaVersion: rawSchema,
    hasSettings: true,
    hasRules: hasRules,
    favoritesCount: rawFavorites.length,
    hasZapret: zapretStrategyId.trim().isNotEmpty,
    subscriptionsCount: subscriptions.length,
    manualServersCount: manualServers.length,
  );
}
