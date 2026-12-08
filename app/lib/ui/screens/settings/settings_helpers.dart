import '../../../core/app_version.dart';
import '../../../domain/input_validation.dart';

const int kMinTunnelMtu = 576;
const int kMaxTunnelMtu = 9000;
const List<int> kAutoUpdateIntervalChoices = <int>[6, 12, 24, 48];
const String kAppVersionDisplay = kAppVersion;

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
  if (hasControlChars(trimmed) ||
      hasRawCliFlags(trimmed) ||
      hasShellMetaChars(trimmed)) {
    return false;
  }
  if (isValidIpAddress(trimmed)) {
    return true;
  }
  final Uri? uri = Uri.tryParse(trimmed);
  if (uri == null) {
    return false;
  }
  final String scheme = uri.scheme.toLowerCase();
  return (scheme == 'https' || scheme == 'tls') && uri.host.isNotEmpty;
}
