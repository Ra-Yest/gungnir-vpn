import 'package:flutter/foundation.dart';

/// Supported subscription import schemes on Windows v1.0.
const Set<String> kSupportedImportSchemes = <String>{
  'https',
  'http',
  'happ',
  'v2raytun',
};

/// Result of parsing a user-provided URL or deep link (`happ://`, `v2raytun://`).
@immutable
class SubscriptionImportInput {
  const SubscriptionImportInput({
    required this.resolvedUrl,
    required this.originalInput,
    required this.scheme,
    required this.isDeepLink,
  });

  final String resolvedUrl;
  final String originalInput;
  final String scheme;
  final bool isDeepLink;
}

/// Parses a subscription link or deep link (`https://`, `http://`, `happ://`,
/// `v2raytun://`). Returns `null` when [raw] is empty or invalid.
SubscriptionImportInput? parseSubscriptionImportInput(String raw) {
  final String trimmed = raw.trim();
  if (trimmed.isEmpty || trimmed.contains(RegExp(r'\s'))) {
    return null;
  }

  final Uri? uri = Uri.tryParse(trimmed);
  if (uri == null || uri.scheme.isEmpty) {
    return null;
  }

  final String scheme = uri.scheme.toLowerCase();
  if (!kSupportedImportSchemes.contains(scheme)) {
    return null;
  }

  if (scheme == 'http' || scheme == 'https') {
    if (uri.host.trim().isEmpty) {
      return null;
    }
    return SubscriptionImportInput(
      resolvedUrl: trimmed,
      originalInput: trimmed,
      scheme: scheme,
      isDeepLink: false,
    );
  }

  // Deep links: extract embedded subscription URL if provided via ?url=... or path.
  final String? queryUrl = uri.queryParameters['url'] ??
      uri.queryParameters['link'] ??
      uri.queryParameters['sub'];
  if (queryUrl != null && queryUrl.trim().isNotEmpty) {
    final Uri? nested = Uri.tryParse(queryUrl.trim());
    if (nested != null &&
        (nested.scheme == 'https' || nested.scheme == 'http') &&
        nested.host.trim().isNotEmpty) {
      return SubscriptionImportInput(
        resolvedUrl: queryUrl.trim(),
        originalInput: trimmed,
        scheme: scheme,
        isDeepLink: true,
      );
    }
  }

  // Check path-embedded URL such as happ://add/https://example.com/sub
  final int httpIdx = trimmed.indexOf('https://');
  final int plainHttpIdx = httpIdx >= 0 ? httpIdx : trimmed.indexOf('http://');
  if (plainHttpIdx > 0) {
    final String candidate = trimmed.substring(plainHttpIdx);
    final Uri? nested = Uri.tryParse(candidate);
    if (nested != null && nested.host.trim().isNotEmpty) {
      return SubscriptionImportInput(
        resolvedUrl: candidate,
        originalInput: trimmed,
        scheme: scheme,
        isDeepLink: true,
      );
    }
  }

  if (uri.host.trim().isEmpty && uri.path.trim().isEmpty) {
    return null;
  }

  return SubscriptionImportInput(
    resolvedUrl: trimmed,
    originalInput: trimmed,
    scheme: scheme,
    isDeepLink: true,
  );
}
