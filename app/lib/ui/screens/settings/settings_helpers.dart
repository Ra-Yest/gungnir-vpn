const int kMinTunnelMtu = 576;
const int kMaxTunnelMtu = 9000;
const List<int> kAutoUpdateIntervalChoices = <int>[6, 12, 24, 48];
const String kAppVersionDisplay = '1.0.0';

const String _shellMetaChars = '|&;<>\$"\'`';

/// Parses and validates MTU input within `[576, 9000]`. Returns `null` if invalid.
int? parseValidMtu(String raw) {
  final int? parsed = int.tryParse(raw.trim());
  if (parsed == null || parsed < kMinTunnelMtu || parsed > kMaxTunnelMtu) {
    return null;
  }
  return parsed;
}

/// Validates `bootstrap_dns` matching `daemon-windows/ipc/validator.go`:
/// empty string is valid (clears override), otherwise must be a valid IPv4/IPv6
/// address or an `https://` / `tls://` URI with a non-empty host.
bool isValidBootstrapDns(String raw) {
  final String trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return true;
  }
  for (final int codeUnit in trimmed.codeUnits) {
    if (codeUnit < 0x20 || codeUnit == 0x7F) {
      return false;
    }
  }
  if (trimmed.startsWith('-') || trimmed.contains('--')) {
    return false;
  }
  for (int i = 0; i < _shellMetaChars.length; i++) {
    if (trimmed.contains(_shellMetaChars[i])) {
      return false;
    }
  }
  try {
    Uri.parseIPv4Address(trimmed);
    return true;
  } on FormatException {
    // Check IPv6 or URI.
  }
  try {
    Uri.parseIPv6Address(trimmed);
    return true;
  } on FormatException {
    // Check URI.
  }
  final Uri? uri = Uri.tryParse(trimmed);
  if (uri == null) {
    return false;
  }
  final String scheme = uri.scheme.toLowerCase();
  return (scheme == 'https' || scheme == 'tls') && uri.host.isNotEmpty;
}
