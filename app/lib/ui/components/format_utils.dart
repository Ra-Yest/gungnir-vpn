import '../../l10n/app_localizations.dart';

/// Masks an IPv4 or IPv6 address for Streamer Mode (`95.•••.•••.•••`).
String maskIpAddress(String ip) {
  final String trimmed = ip.trim();
  if (trimmed.isEmpty) {
    return '•••.•••.•••.•••';
  }
  if (trimmed.contains('.')) {
    final List<String> parts = trimmed.split('.');
    if (parts.length == 4 && parts[0].isNotEmpty) {
      return '${parts[0]}.•••.•••.•••';
    }
  }
  if (trimmed.contains(':')) {
    final List<String> parts = trimmed.split(':');
    final String first = parts.firstWhere(
      (String segment) => segment.isNotEmpty,
      orElse: () => '',
    );
    if (first.isNotEmpty) {
      return '$first:••••:••••';
    }
  }
  return '•••.•••.•••.•••';
}

/// Formats throughput in bytes/second using localized units.
String formatSpeed(int bytesPerSec, AppLocalizations l10n) {
  final int safe = bytesPerSec < 0 ? 0 : bytesPerSec;
  if (safe < 1024) {
    return l10n.speedBps(safe.toString());
  }
  if (safe < 1024 * 1024) {
    return l10n.speedKbps((safe / 1024).toStringAsFixed(1));
  }
  if (safe < 1024 * 1024 * 1024) {
    return l10n.speedMbps((safe / (1024 * 1024)).toStringAsFixed(1));
  }
  return l10n.speedGbps((safe / (1024 * 1024 * 1024)).toStringAsFixed(2));
}

/// Formats byte counts into localized human-readable storage units.
String formatBytes(int bytes, AppLocalizations l10n) {
  final int safe = bytes < 0 ? 0 : bytes;
  const int kb = 1024;
  const int mb = 1024 * 1024;
  const int gb = 1024 * 1024 * 1024;
  const int tb = 1024 * 1024 * 1024 * 1024;

  if (safe < kb) {
    return l10n.dataBytes(safe.toString());
  }
  if (safe < mb) {
    return l10n.dataKilobytes((safe / kb).toStringAsFixed(0));
  }
  if (safe < gb) {
    return l10n.dataMegabytes((safe / mb).toStringAsFixed(1));
  }
  if (safe < tb) {
    return l10n.dataGigabytes((safe / gb).toStringAsFixed(1));
  }
  return l10n.dataTerabytes((safe / tb).toStringAsFixed(2));
}
