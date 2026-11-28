import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import 'providers.dart';

/// Immutable server list, selection, filter, and batch ping state.
@immutable
class ServersState {
  const ServersState({
    this.servers = const <pb.ServerSummary>[],
    this.activeEntryId = '',
    this.lastGoodEntryId = '',
    this.favoritesOnly = false,
    this.searchQuery = '',
    this.isLoading = false,
    this.isPinging = false,
    this.activePingOperationId,
    this.pingCompleted = 0,
    this.pingTotal = 0,
    this.errorMessage,
  });

  final List<pb.ServerSummary> servers;
  final String activeEntryId;
  final String lastGoodEntryId;
  final bool favoritesOnly;
  final String searchQuery;
  final bool isLoading;
  final bool isPinging;
  final String? activePingOperationId;
  final int pingCompleted;
  final int pingTotal;
  final String? errorMessage;

  /// Client-side filtered view matching [favoritesOnly] and [searchQuery].
  List<pb.ServerSummary> get filteredServers {
    final String q = searchQuery.trim().toLowerCase();
    return servers.where((pb.ServerSummary srv) {
      if (favoritesOnly && !srv.isFavorite) {
        return false;
      }
      if (q.isNotEmpty) {
        final String hay =
            '${srv.remarks} ${srv.description} ${srv.countryCode}'.toLowerCase();
        if (!hay.contains(q)) {
          return false;
        }
      }
      return true;
    }).toList(growable: false);
  }

  ServersState copyWith({
    List<pb.ServerSummary>? servers,
    String? activeEntryId,
    String? lastGoodEntryId,
    bool? favoritesOnly,
    String? searchQuery,
    bool? isLoading,
    bool? isPinging,
    String? activePingOperationId,
    bool clearActivePingOperationId = false,
    int? pingCompleted,
    int? pingTotal,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return ServersState(
      servers: servers ?? this.servers,
      activeEntryId: activeEntryId ?? this.activeEntryId,
      lastGoodEntryId: lastGoodEntryId ?? this.lastGoodEntryId,
      favoritesOnly: favoritesOnly ?? this.favoritesOnly,
      searchQuery: searchQuery ?? this.searchQuery,
      isLoading: isLoading ?? this.isLoading,
      isPinging: isPinging ?? this.isPinging,
      activePingOperationId: clearActivePingOperationId
          ? null
          : (activePingOperationId ?? this.activePingOperationId),
      pingCompleted: pingCompleted ?? this.pingCompleted,
      pingTotal: pingTotal ?? this.pingTotal,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is ServersState &&
            listEquals(other.servers, servers) &&
            other.activeEntryId == activeEntryId &&
            other.lastGoodEntryId == lastGoodEntryId &&
            other.favoritesOnly == favoritesOnly &&
            other.searchQuery == searchQuery &&
            other.isLoading == isLoading &&
            other.isPinging == isPinging &&
            other.activePingOperationId == activePingOperationId &&
            other.pingCompleted == pingCompleted &&
            other.pingTotal == pingTotal &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode => Object.hash(
        Object.hashAll(servers),
        activeEntryId,
        lastGoodEntryId,
        favoritesOnly,
        searchQuery,
        isLoading,
        isPinging,
        activePingOperationId,
        pingCompleted,
        pingTotal,
        errorMessage,
      );
}

/// Manages server listing, selection, favorites, and ping progress.
class ServersNotifier extends Notifier<ServersState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;

  @override
  ServersState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return const ServersState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() != pb.EngineEvent_Payload.pingProgress) {
      return;
    }
    final pb.PingProgressEvent ping = event.pingProgress;
    final List<pb.ServerSummary> updatedServers = state.servers
        .map((pb.ServerSummary srv) {
          if (srv.entryId == ping.entryId && ping.success) {
            return srv.deepCopy()..latencyMs = ping.latencyMs;
          }
          return srv;
        })
        .toList(growable: false);

    state = state.copyWith(
      servers: updatedServers,
      isPinging: !ping.finished && !ping.cancelled,
      activePingOperationId:
          ping.finished || ping.cancelled ? null : ping.operationId,
      clearActivePingOperationId: ping.finished || ping.cancelled,
      pingCompleted: ping.completed,
      pingTotal: ping.total,
    );
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    String lastGood = state.lastGoodEntryId;
    for (final pb.ServerSummary srv in snap.servers) {
      if (srv.isLastUsed) {
        lastGood = srv.entryId;
        break;
      }
    }
    state = state.copyWith(
      servers: snap.servers.map((pb.ServerSummary s) => s.deepCopy()).toList(),
      activeEntryId: snap.hasStatus()
          ? snap.status.activeEntryId
          : state.activeEntryId,
      lastGoodEntryId: lastGood,
      isLoading: false,
      clearErrorMessage: true,
    );
  }

  void applyServerList(
    List<pb.ServerSummary> servers, {
    String? activeEntryId,
    String? lastGoodEntryId,
  }) {
    state = state.copyWith(
      servers: servers.map((pb.ServerSummary s) => s.deepCopy()).toList(),
      activeEntryId: activeEntryId,
      lastGoodEntryId: lastGoodEntryId,
      isLoading: false,
      clearErrorMessage: true,
    );
  }

  Future<pb.ListServersResponse> load({
    String subscriptionId = '',
    bool? favoritesOnly,
    String? query,
    bool preserveClientFilters = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final bool reqFav =
        preserveClientFilters ? false : (favoritesOnly ?? state.favoritesOnly);
    final String reqQuery =
        preserveClientFilters ? '' : (query ?? state.searchQuery);
    state = state.copyWith(
      isLoading: true,
      favoritesOnly: preserveClientFilters ? state.favoritesOnly : reqFav,
      searchQuery: preserveClientFilters ? state.searchQuery : reqQuery,
      clearErrorMessage: true,
    );
    try {
      final pb.ListServersResponse resp = await client.listServers(
        pb.ListServersRequest(
          subscriptionId: subscriptionId,
          favoritesOnly: reqFav,
          query: reqQuery,
        ),
      );
      applyServerList(
        resp.servers,
        activeEntryId: resp.activeEntryId,
        lastGoodEntryId: resp.lastGoodEntryId,
      );
      return resp;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.SelectServerResponse> selectServer(
    String entryId, {
    bool reconnectIfActive = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.SelectServerResponse resp = await client.selectServer(
      pb.SelectServerRequest(
        entryId: entryId,
        reconnectIfActive: reconnectIfActive,
      ),
    );
    final List<pb.ServerSummary> updated = state.servers
        .map((pb.ServerSummary srv) {
          return srv.deepCopy()..isLastUsed = (srv.entryId == resp.activeEntryId);
        })
        .toList(growable: false);
    state = state.copyWith(
      servers: updated,
      activeEntryId: resp.activeEntryId,
      lastGoodEntryId: resp.activeEntryId,
    );
    return resp;
  }

  Future<void> toggleFavorite(String entryId, bool isFavorite) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.ToggleFavoriteResponse resp = await client.toggleFavorite(
      pb.ToggleFavoriteRequest(entryId: entryId, isFavorite: isFavorite),
    );
    final List<pb.ServerSummary> updated = state.servers
        .map((pb.ServerSummary srv) {
          if (srv.entryId == resp.entryId) {
            return srv.deepCopy()..isFavorite = resp.isFavorite;
          }
          return srv;
        })
        .toList(growable: false);
    state = state.copyWith(servers: updated);
  }

  Future<pb.PingServersResponse> pingServers({
    List<String> entryIds = const <String>[],
    bool allServers = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final pb.PingServersResponse resp = await client.pingServers(
      pb.PingServersRequest(entryIds: entryIds, allServers: allServers),
    );
    state = state.copyWith(
      isPinging: resp.total > 0,
      activePingOperationId: resp.operationId,
      pingCompleted: 0,
      pingTotal: resp.total,
    );
    return resp;
  }

  Future<bool> cancelPing() async {
    final String? opId = state.activePingOperationId;
    if (opId == null || opId.isEmpty) {
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CancelPingResponse resp = await client.cancelPing(opId);
    if (resp.cancelled) {
      state = state.copyWith(
        isPinging: false,
        clearActivePingOperationId: true,
      );
    }
    return resp.cancelled;
  }

  void setSearchQuery(String query) {
    state = state.copyWith(searchQuery: query);
  }

  void setFavoritesOnly(bool value) {
    state = state.copyWith(favoritesOnly: value);
  }
}
