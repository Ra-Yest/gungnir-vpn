const String _shellMetaChars = '|&;<>\$"\'`';

/// Returns `true` when [value] contains ASCII control characters (`< 0x20` or `0x7F`).
bool hasControlChars(String value) {
  for (final int codeUnit in value.codeUnits) {
    if (codeUnit < 0x20 || codeUnit == 0x7F) {
      return true;
    }
  }
  return false;
}

/// Returns `true` when [value] starts with `-` (after trimming) or contains
/// whitespace followed by `-` (` -` or `\t-`), matching `containsRawCLIFlags`
/// in `daemon-windows/ipc/validator.go` while allowing Punycode (`xn--...`).
bool hasRawCliFlags(String value) {
  final String trimmed = value.trim();
  if (trimmed.startsWith('-')) {
    return true;
  }
  return value.contains(' -') || value.contains('\t-');
}

/// Returns `true` when [value] contains any shell metacharacter disallowed by
/// `daemon-windows/ipc/validator.go`.
bool hasShellMetaChars(String value) {
  for (int i = 0; i < _shellMetaChars.length; i++) {
    if (value.contains(_shellMetaChars[i])) {
      return true;
    }
  }
  return false;
}

/// Returns `true` when [value] parses as a valid IPv4 address.
bool isValidIpv4Address(String value) {
  try {
    Uri.parseIPv4Address(value);
    return true;
  } on FormatException {
    return false;
  }
}

/// Returns `true` when [value] parses as a valid IPv6 address.
bool isValidIpv6Address(String value) {
  try {
    Uri.parseIPv6Address(value);
    return true;
  } on FormatException {
    return false;
  }
}

/// Returns `true` when [value] parses as a valid IPv4 or IPv6 address.
bool isValidIpAddress(String value) {
  return isValidIpv4Address(value) || isValidIpv6Address(value);
}
