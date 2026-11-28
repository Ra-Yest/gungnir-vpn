import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../domain/input_validation.dart';

/// Built-in Windows application presets (process names / paths per ADR-010).
const List<String> kPresetBankApps = <String>[
  'SberBank.exe',
  'TBank.exe',
  'AlfaBank.exe',
  'VTB.exe',
];

const List<String> kPresetMessengerApps = <String>[
  'Telegram.exe',
  'Discord.exe',
  'WhatsApp.exe',
  'Viber.exe',
];

const List<String> kPresetRuApps = <String>[
  'YandexBrowser.exe',
  'VKMessenger.exe',
  'MailRuAgent.exe',
  'Kinopoisk.exe',
];

/// Returns `true` when [raw] has no control characters, path traversal (`..`),
/// leading `-`, or shell metacharacters, matching `daemon-windows/ipc/validator.go`.
bool isValidWindowsAppRule(String raw) {
  final String trimmed = raw.trim();
  if (trimmed.isEmpty ||
      hasControlChars(trimmed) ||
      trimmed.startsWith('-') ||
      trimmed.contains('..') ||
      hasShellMetaChars(trimmed)) {
    return false;
  }
  return true;
}

/// Validates a domain pattern or IPv4/IPv6 CIDR matching
/// `daemon-windows/ipc/validator.go`.
bool isValidDomainOrCidrRule(String raw) {
  final String trimmed = raw.trim();
  if (trimmed.isEmpty ||
      hasControlChars(trimmed) ||
      trimmed.contains(' ') ||
      trimmed.contains('\t') ||
      trimmed.contains('..') ||
      trimmed.contains(r'\') ||
      trimmed.startsWith('-') ||
      trimmed.contains('--') ||
      hasShellMetaChars(trimmed)) {
    return false;
  }
  if (trimmed.contains('/')) {
    return _isValidCidr(trimmed);
  }
  return true;
}

bool _isValidCidr(String token) {
  final List<String> parts = token.split('/');
  if (parts.length != 2) {
    return false;
  }
  final String addr = parts[0];
  final int? prefix = int.tryParse(parts[1]);
  if (prefix == null || prefix < 0) {
    return false;
  }
  if (isValidIpv4Address(addr)) {
    return prefix <= 32;
  }
  if (isValidIpv6Address(addr)) {
    return prefix <= 128;
  }
  return false;
}

/// Merges [additions] into [existing] preserving order and skipping
/// case-insensitive duplicates.
List<String> mergeUniqueAppRules(
  List<String> existing,
  Iterable<String> additions,
) {
  final List<String> out = <String>[];
  final Set<String> seen = <String>{};
  for (final String item in existing) {
    final String trimmed = item.trim();
    if (trimmed.isEmpty) {
      continue;
    }
    if (seen.add(trimmed.toLowerCase())) {
      out.add(trimmed);
    }
  }
  for (final String item in additions) {
    final String trimmed = item.trim();
    if (!isValidWindowsAppRule(trimmed)) {
      continue;
    }
    if (seen.add(trimmed.toLowerCase())) {
      out.add(trimmed);
    }
  }
  return out;
}

/// Parses domain or CIDR rules from raw clipboard text (newline, comma,
/// semicolon, or whitespace separated), ignoring `#` comment lines and invalid
/// entries.
List<pb.DomainRule> parseClipboardDomainRules(
  String raw, {
  pb.DomainRuleAction action = pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT,
}) {
  final List<pb.DomainRule> out = <pb.DomainRule>[];
  final Set<String> seen = <String>{};
  for (final String line in raw.replaceAll('\r\n', '\n').split('\n')) {
    final String lineTrimmed = line.trim();
    if (lineTrimmed.isEmpty || lineTrimmed.startsWith('#')) {
      continue;
    }
    final List<String> tokens = lineTrimmed.split(RegExp(r'[\s,;]+'));
    for (final String token in tokens) {
      final String clean = token.trim();
      if (!isValidDomainOrCidrRule(clean)) {
        continue;
      }
      if (seen.add(clean.toLowerCase())) {
        out.add(pb.DomainRule(pattern: clean, action: action));
      }
    }
  }
  return out;
}

/// Merges [additions] into [existing] domain rules, deduplicating by lowercase
/// pattern.
List<pb.DomainRule> mergeUniqueDomainRules(
  List<pb.DomainRule> existing,
  Iterable<pb.DomainRule> additions,
) {
  final List<pb.DomainRule> out = <pb.DomainRule>[];
  final Set<String> seen = <String>{};
  for (final pb.DomainRule rule in existing) {
    final String pattern = rule.pattern.trim();
    if (pattern.isEmpty) {
      continue;
    }
    if (seen.add(pattern.toLowerCase())) {
      out.add(rule.deepCopy());
    }
  }
  for (final pb.DomainRule rule in additions) {
    final String pattern = rule.pattern.trim();
    if (!isValidDomainOrCidrRule(pattern)) {
      continue;
    }
    if (seen.add(pattern.toLowerCase())) {
      out.add(
        pb.DomainRule(
          pattern: pattern,
          action: rule.action == pb.DomainRuleAction.DOMAIN_RULE_ACTION_UNSPECIFIED
              ? pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT
              : rule.action,
        ),
      );
    }
  }
  return out;
}
