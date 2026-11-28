import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../home/home.dart';

/// Threshold above which non-stub servers are grouped by country (`TDD §6.5.2`).
const int kCountryGroupingThreshold = 8;

/// Maximum number of entries displayed in the "Recent" section.
const int kMaxRecentServers = 4;

/// A country group of regular servers.
@immutable
class CountryServerGroup {
  const CountryServerGroup({
    required this.countryCode,
    required this.flag,
    required this.servers,
  });

  final String countryCode;
  final String flag;
  final List<pb.ServerSummary> servers;
}

/// Organized sections for the Servers screen (`TDD §6.5.2`).
@immutable
class ServersViewSections {
  const ServersViewSections({
    required this.pinnedPools,
    required this.recentServers,
    required this.countryGroups,
    required this.regularServers,
    required this.stubServers,
    required this.useCountryGrouping,
  });

  final List<pb.ServerSummary> pinnedPools;
  final List<pb.ServerSummary> recentServers;
  final List<CountryServerGroup> countryGroups;
  final List<pb.ServerSummary> regularServers;
  final List<pb.ServerSummary> stubServers;
  final bool useCountryGrouping;

  bool get hasAnyVisible =>
      pinnedPools.isNotEmpty ||
      recentServers.isNotEmpty ||
      countryGroups.isNotEmpty ||
      regularServers.isNotEmpty ||
      stubServers.isNotEmpty;
}

/// Resolves the effective ISO alpha-2 country code for a server entry.
String resolveServerCountryCode(pb.ServerSummary server) {
  if (server.geoCountryCode.trim().isNotEmpty) {
    return server.geoCountryCode.trim().toUpperCase();
  }
  return server.countryCode.trim().toUpperCase();
}

/// Splits [filteredServers] into pinned Auto pools, Recent servers,
/// country-grouped (> 8 non-stub entries) or flat regular servers, and
/// collapsed stub entries.
ServersViewSections buildServersViewSections({
  required List<pb.ServerSummary> filteredServers,
  required String activeEntryId,
  required String lastGoodEntryId,
  List<String> recentEntryIds = const <String>[],
}) {
  final List<pb.ServerSummary> pinnedPools = <pb.ServerSummary>[];
  final List<pb.ServerSummary> regularServers = <pb.ServerSummary>[];
  final List<pb.ServerSummary> stubServers = <pb.ServerSummary>[];

  for (final pb.ServerSummary srv in filteredServers) {
    switch (srv.serverClass) {
      case pb.ServerClass.SERVER_CLASS_POOL:
        pinnedPools.add(srv);
        break;
      case pb.ServerClass.SERVER_CLASS_STUB:
        stubServers.add(srv);
        break;
      case pb.ServerClass.SERVER_CLASS_SINGLE:
      case pb.ServerClass.SERVER_CLASS_UNSPECIFIED:
      default:
        regularServers.add(srv);
        break;
    }
  }

  final Map<String, pb.ServerSummary> nonStubById = <String, pb.ServerSummary>{
    for (final pb.ServerSummary srv in pinnedPools) srv.entryId: srv,
    for (final pb.ServerSummary srv in regularServers) srv.entryId: srv,
  };

  final List<pb.ServerSummary> recentServers = <pb.ServerSummary>[];
  final Set<String> seenRecent = <String>{};

  void addRecentIfPresent(String entryId) {
    if (entryId.isEmpty || seenRecent.contains(entryId)) {
      return;
    }
    final pb.ServerSummary? match = nonStubById[entryId];
    if (match != null && recentServers.length < kMaxRecentServers) {
      seenRecent.add(entryId);
      recentServers.add(match);
    }
  }

  for (final String id in recentEntryIds) {
    addRecentIfPresent(id);
  }
  addRecentIfPresent(activeEntryId);
  addRecentIfPresent(lastGoodEntryId);
  for (final pb.ServerSummary srv in filteredServers) {
    if (srv.isLastUsed && srv.serverClass != pb.ServerClass.SERVER_CLASS_STUB) {
      addRecentIfPresent(srv.entryId);
    }
  }

  final int nonStubCount = pinnedPools.length + regularServers.length;
  final bool useCountryGrouping = nonStubCount > kCountryGroupingThreshold;

  final List<CountryServerGroup> countryGroups = <CountryServerGroup>[];
  if (useCountryGrouping && regularServers.isNotEmpty) {
    final Map<String, List<pb.ServerSummary>> grouped =
        <String, List<pb.ServerSummary>>{};
    for (final pb.ServerSummary srv in regularServers) {
      final String code = resolveServerCountryCode(srv);
      grouped.putIfAbsent(code, () => <pb.ServerSummary>[]).add(srv);
    }

    final List<String> sortedCodes = grouped.keys.toList()
      ..sort((String a, String b) {
        if (a.isEmpty && b.isEmpty) return 0;
        if (a.isEmpty) return 1;
        if (b.isEmpty) return -1;
        return a.compareTo(b);
      });

    for (final String code in sortedCodes) {
      countryGroups.add(
        CountryServerGroup(
          countryCode: code,
          flag: countryCodeToFlag(code),
          servers: List<pb.ServerSummary>.unmodifiable(grouped[code]!),
        ),
      );
    }
  }

  return ServersViewSections(
    pinnedPools: List<pb.ServerSummary>.unmodifiable(pinnedPools),
    recentServers: List<pb.ServerSummary>.unmodifiable(recentServers),
    countryGroups: List<CountryServerGroup>.unmodifiable(countryGroups),
    regularServers: List<pb.ServerSummary>.unmodifiable(regularServers),
    stubServers: List<pb.ServerSummary>.unmodifiable(stubServers),
    useCountryGrouping: useCountryGrouping,
  );
}

/// Formats a network tag (`wifi`, `lte`, `ethernet`) into a compact label.
String formatNetworkTagLabel(String rawTag) {
  final String lower = rawTag.trim().toLowerCase();
  switch (lower) {
    case 'wifi':
    case 'wi-fi':
      return 'Wi-Fi';
    case 'lte':
    case 'cellular':
      return 'LTE';
    case 'ethernet':
    case 'lan':
      return 'Ethernet';
    default:
      return rawTag.trim().toUpperCase();
  }
}

/// Formats active [pb.NetworkFingerprint] without leaking sensitive details.
String formatNetworkFingerprintSummary(pb.NetworkFingerprint network) {
  final String transportLabel;
  switch (network.transport) {
    case pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_WIFI:
      transportLabel = 'Wi-Fi';
      break;
    case pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_CELLULAR:
      transportLabel = 'LTE';
      break;
    case pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_ETHERNET:
      transportLabel = 'Ethernet';
      break;
    case pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_OTHER:
    case pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_UNSPECIFIED:
    default:
      transportLabel = '';
      break;
  }

  final String iface = network.interfaceName.trim();
  if (transportLabel.isNotEmpty &&
      iface.isNotEmpty &&
      iface.toLowerCase() != transportLabel.toLowerCase()) {
    return '$transportLabel · $iface';
  }
  if (iface.isNotEmpty) {
    return iface;
  }
  if (transportLabel.isNotEmpty) {
    return transportLabel;
  }
  return network.fingerprintId.trim();
}
