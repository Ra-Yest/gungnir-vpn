import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../domain/reason_entry.dart';

/// Package asset path for the Russian reasons catalog bundled in `gungnir_api`.
const String kReasonsAssetPath = 'packages/gungnir_api/assets/reasons.ru.json';

/// All 18 canonical reason code keys from TDD v3.5 section 6.6.
const List<String> kCanonicalReasonKeys = <String>[
  'NET_DOWN',
  'NODE_STALL_16KB',
  'DEAD_PIPE',
  'NODE_TIMEOUT',
  'DNS_FAIL',
  'SUB_FETCH_FAIL',
  'SUB_EXPIRED',
  'SUB_QUOTA',
  'SUB_STUB',
  'HWID_LIMIT',
  'CONFIG_INVALID',
  'CORE_CRASH',
  'TUN_FAIL',
  'WINTUN_MISSING',
  'PERM_VPN_DENIED',
  'REVOKED_BY_SYSTEM',
  'KILLSWITCH_ACTIVE',
  'ROLLBACK_APPLIED',
];

/// Loads and resolves localized reason copy from `gungnir_api`'s packaged
/// `assets/reasons.ru.json` asset (`C-REASONS-ART`).
class ReasonsRepository {
  ReasonsRepository({
    AssetBundle? assetBundle,
    String assetPath = kReasonsAssetPath,
  })  : _assetBundle = assetBundle ?? rootBundle,
        _assetPath = assetPath;

  final AssetBundle _assetBundle;
  final String _assetPath;

  Map<String, ReasonEntry> _entries = const <String, ReasonEntry>{};
  bool _loaded = false;

  static const ReasonEntry _fallbackEntry = ReasonEntry(
    code: 'UNSPECIFIED',
    title: 'Неизвестное состояние',
    hint: 'Проверьте соединение или откройте журнал событий',
    action: '',
    severity: ReasonSeverity.reasonCard,
    isFallback: true,
  );

  bool get isLoaded => _loaded;

  Map<String, ReasonEntry> get entries =>
      Map<String, ReasonEntry>.unmodifiable(_entries);

  /// Returns true when all 18 canonical reason keys are loaded.
  bool get hasAllCanonicalCodes =>
      kCanonicalReasonKeys.every(_entries.containsKey);

  /// Loads `reasons.ru.json` once (idempotent).
  Future<void> load() async {
    if (_loaded) {
      return;
    }
    final String raw = await _assetBundle.loadString(_assetPath);
    loadFromJsonString(raw);
  }

  /// Parses [jsonStr] directly (useful for synchronous or unit-test loading).
  void loadFromJsonString(String jsonStr) {
    final dynamic decoded = jsonDecode(jsonStr);
    if (decoded is! Map<String, dynamic>) {
      throw const FormatException('reasons catalog root must be a JSON object');
    }
    final dynamic rawReasons = decoded['reasons'];
    if (rawReasons is! Map<String, dynamic>) {
      throw const FormatException('reasons catalog missing "reasons" map');
    }

    final Map<String, ReasonEntry> parsed = <String, ReasonEntry>{};
    for (final MapEntry<String, dynamic> kv in rawReasons.entries) {
      final dynamic value = kv.value;
      if (value is! Map<String, dynamic>) {
        continue;
      }
      final String code = (value['code'] as String? ?? kv.key).trim();
      final String title = (value['title'] as String? ?? '').trim();
      final String hint = (value['hint'] as String? ?? '').trim();
      final String action = (value['action'] as String? ?? '').trim();
      final String sevRaw = (value['severity'] as String? ?? '').trim();
      final ReasonSeverity severity = sevRaw == 'InlineNotice'
          ? ReasonSeverity.inlineNotice
          : ReasonSeverity.reasonCard;

      if (code.isEmpty || title.isEmpty) {
        continue;
      }
      parsed[code] = ReasonEntry(
        code: code,
        title: title,
        hint: hint,
        action: action,
        severity: severity,
      );
    }

    _entries = parsed;
    _loaded = true;
  }

  /// Resolves a [pb.ReasonCode] to its localized [ReasonEntry], degrading
  /// safely for `REASON_CODE_UNSPECIFIED` or unknown enum values.
  ReasonEntry resolve(pb.ReasonCode code) {
    final String key = reasonCodeToKey(code);
    return _entries[key] ??
        ReasonEntry(
          code: key,
          title: _fallbackEntry.title,
          hint: _fallbackEntry.hint,
          action: _fallbackEntry.action,
          severity: _fallbackEntry.severity,
          isFallback: true,
        );
  }

  /// Resolves an arbitrary integer wire value safely without throwing.
  ReasonEntry resolveRawInt(int rawEnumValue) {
    final pb.ReasonCode code = pb.ReasonCode.valueOf(rawEnumValue) ??
        pb.ReasonCode.REASON_CODE_UNSPECIFIED;
    return resolve(code);
  }

  /// Resolves by string key (e.g. `'HWID_LIMIT'`), returning `null` if absent.
  ReasonEntry? resolveByKey(String key) => _entries[key.trim().toUpperCase()];

  /// Returns `true` when the catalog is loaded and [code] maps to a
  /// non-fallback `InlineNotice` reason entry.
  bool isInlineNoticeReason(pb.ReasonCode code) {
    if (code == pb.ReasonCode.REASON_CODE_UNSPECIFIED || !_loaded) {
      return false;
    }
    return resolve(code).isInlineNotice;
  }
}
