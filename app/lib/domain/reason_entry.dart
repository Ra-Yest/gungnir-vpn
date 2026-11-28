import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

/// Severity rendering target for a reason entry per TDD v3.5 section 6.6.
enum ReasonSeverity {
  inlineNotice,
  reasonCard,
}

/// Immutable localized entry parsed from `reasons.ru.json`.
@immutable
class ReasonEntry {
  const ReasonEntry({
    required this.code,
    required this.title,
    required this.hint,
    required this.action,
    required this.severity,
    this.isFallback = false,
  });

  final String code;
  final String title;
  final String hint;
  final String action;
  final ReasonSeverity severity;
  final bool isFallback;

  /// Returns `true` when this non-fallback entry renders as a non-critical
  /// `InlineNotice` rather than a `ReasonCard`.
  bool get isInlineNotice =>
      !isFallback && severity == ReasonSeverity.inlineNotice;

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is ReasonEntry &&
            other.code == code &&
            other.title == title &&
            other.hint == hint &&
            other.action == action &&
            other.severity == severity &&
            other.isFallback == isFallback);
  }

  @override
  int get hashCode =>
      Object.hash(code, title, hint, action, severity, isFallback);
}

const Map<pb.ReasonCode, String> _reasonCodeToKeyMap = <pb.ReasonCode, String>{
  pb.ReasonCode.REASON_CODE_UNSPECIFIED: 'UNSPECIFIED',
  pb.ReasonCode.REASON_CODE_NET_DOWN: 'NET_DOWN',
  pb.ReasonCode.REASON_CODE_NODE_STALL_16KB: 'NODE_STALL_16KB',
  pb.ReasonCode.REASON_CODE_DEAD_PIPE: 'DEAD_PIPE',
  pb.ReasonCode.REASON_CODE_NODE_TIMEOUT: 'NODE_TIMEOUT',
  pb.ReasonCode.REASON_CODE_DNS_FAIL: 'DNS_FAIL',
  pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL: 'SUB_FETCH_FAIL',
  pb.ReasonCode.REASON_CODE_SUB_EXPIRED: 'SUB_EXPIRED',
  pb.ReasonCode.REASON_CODE_SUB_QUOTA: 'SUB_QUOTA',
  pb.ReasonCode.REASON_CODE_SUB_STUB: 'SUB_STUB',
  pb.ReasonCode.REASON_CODE_HWID_LIMIT: 'HWID_LIMIT',
  pb.ReasonCode.REASON_CODE_CONFIG_INVALID: 'CONFIG_INVALID',
  pb.ReasonCode.REASON_CODE_CORE_CRASH: 'CORE_CRASH',
  pb.ReasonCode.REASON_CODE_TUN_FAIL: 'TUN_FAIL',
  pb.ReasonCode.REASON_CODE_WINTUN_MISSING: 'WINTUN_MISSING',
  pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED: 'PERM_VPN_DENIED',
  pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM: 'REVOKED_BY_SYSTEM',
  pb.ReasonCode.REASON_CODE_KILLSWITCH_ACTIVE: 'KILLSWITCH_ACTIVE',
  pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED: 'ROLLBACK_APPLIED',
};

final Map<String, pb.ReasonCode> _reasonKeyToCodeMap = <String, pb.ReasonCode>{
  for (final MapEntry<pb.ReasonCode, String> entry
      in _reasonCodeToKeyMap.entries)
    entry.value: entry.key,
};

/// Maps a protobuf [pb.ReasonCode] to its canonical `reasons.ru.json` key
/// without relying on `ProtobufEnum.name` (safe under `-Dprotobuf.omit_enum_names=true`).
String reasonCodeToKey(pb.ReasonCode code) {
  return _reasonCodeToKeyMap[code] ?? 'UNSPECIFIED';
}

/// Maps a `reasons.ru.json` string key back to [pb.ReasonCode], degrading to
/// [pb.ReasonCode.REASON_CODE_UNSPECIFIED] for unknown codes.
pb.ReasonCode reasonKeyToCode(String key) {
  final String normalized = key.trim().toUpperCase();
  if (normalized.isEmpty || normalized == 'UNSPECIFIED') {
    return pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  }
  final String canonical = normalized.startsWith('REASON_CODE_')
      ? normalized.substring('REASON_CODE_'.length)
      : normalized;
  return _reasonKeyToCodeMap[canonical] ?? pb.ReasonCode.REASON_CODE_UNSPECIFIED;
}
