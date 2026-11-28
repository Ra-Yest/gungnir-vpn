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

/// Maps a protobuf [pb.ReasonCode] to its canonical `reasons.ru.json` key.
String reasonCodeToKey(pb.ReasonCode code) {
  if (code == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
    return 'UNSPECIFIED';
  }
  const String prefix = 'REASON_CODE_';
  final String name = code.name;
  if (name.startsWith(prefix)) {
    return name.substring(prefix.length);
  }
  return name.isEmpty ? 'UNSPECIFIED' : name;
}

/// Maps a `reasons.ru.json` string key back to [pb.ReasonCode], degrading to
/// [pb.ReasonCode.REASON_CODE_UNSPECIFIED] for unknown codes.
pb.ReasonCode reasonKeyToCode(String key) {
  final String normalized = key.trim().toUpperCase();
  if (normalized.isEmpty || normalized == 'UNSPECIFIED') {
    return pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  }
  final String enumName = normalized.startsWith('REASON_CODE_')
      ? normalized
      : 'REASON_CODE_$normalized';
  for (final pb.ReasonCode candidate in pb.ReasonCode.values) {
    if (candidate.name == enumName) {
      return candidate;
    }
  }
  return pb.ReasonCode.REASON_CODE_UNSPECIFIED;
}
