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
            '${srv.remarks} ${srv.description} ${srv.countryCode}'
                .toLowerCase();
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
  final Set<String> _ignoredPingOpIds = <String>{};
  final Set<String> _completedPingOpIds = <String>{};
  final Map<String, pb.PingProgressEvent> _earlyPingByOpId =
      <String, pb.PingProgressEvent>{};
  int _pingEpoch = 0;
  bool _startingPing = false;

  @override
  ServersState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();
    _ignoredPingOpIds.clear();
    _completedPingOpIds.clear();
    _earlyPingByOpId.clear();
    _pingEpoch = 0;
    _startingPing = false;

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
    final List<pb.ServerSummary> updatedServers =
        state.servers.map((pb.ServerSummary srv) {
      if (srv.entryId == ping.entryId && ping.success) {
        return srv.deepCopy()..latencyMs = ping.latencyMs;
      }
      return srv;
    }).toList(growable: false);

    // Connect-time probing (`connect-probe-*`) updates cached latencies above,
    // but must not hijack the Servers screen's manual batch-ping state.
    if (ping.operationId.startsWith('connect-probe-')) {
      state = state.copyWith(servers: updatedServers);
      return;
    }

    if (ping.operationId.isNotEmpty &&
        _ignoredPingOpIds.contains(ping.operationId)) {
      state = state.copyWith(servers: updatedServers);
      return;
    }

    final String? activeOpId = state.activePingOperationId;
    if (!_startingPing &&
        activeOpId != null &&
        activeOpId.isNotEmpty &&
        ping.operationId.isNotEmpty &&
        ping.operationId != activeOpId) {
      state = state.copyWith(servers: updatedServers);
      return;
    }

    final bool isTerminal = ping.finished || ping.cancelled;
    if (ping.operationId.isNotEmpty) {
      _earlyPingByOpId[ping.operationId] = ping.deepCopy();
      if (isTerminal) {
        _completedPingOpIds.add(ping.operationId);
      }
    }

    if (_startingPing) {
      state = state.copyWith(servers: updatedServers);
      return;
    }

    state = state.copyWith(
      servers: updatedServers,
      isPinging: !isTerminal,
      activePingOperationId: isTerminal ? null : ping.operationId,
      clearActivePingOperationId: isTerminal,
      pingCompleted: ping.completed,
      pingTotal: ping.total > 0 ? ping.total : state.pingTotal,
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
      activeEntryId:
          snap.hasStatus() ? snap.status.activeEntryId : state.activeEntryId,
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
    final List<pb.ServerSummary> updated =
        state.servers.map((pb.ServerSummary srv) {
      return srv.deepCopy()..isLastUsed = (srv.entryId == resp.activeEntryId);
    }).toList(growable: false);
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
    final List<pb.ServerSummary> updated =
        state.servers.map((pb.ServerSummary srv) {
      if (srv.entryId == resp.entryId) {
        return srv.deepCopy()..isFavorite = resp.isFavorite;
      }
      return srv;
    }).toList(growable: false);
    state = state.copyWith(servers: updated);
  }

  Future<pb.ServerSummary> addManualServer(String uri,
      {String name = ''}) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.AddManualServerResponse resp =
          await client.addManualServer(uri, name: name);
      final pb.ServerSummary server = resp.server.deepCopy();
      state = state.copyWith(servers: <pb.ServerSummary>[
        ...state.servers
            .where((pb.ServerSummary s) => s.entryId != server.entryId),
        server
      ], isLoading: false);
      return server;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<bool> deleteManualServer(String id) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.DeleteManualServerResponse resp =
          await client.deleteManualServer(id);
      if (resp.deleted) {
        state = state.copyWith(
            servers: state.servers
                .where((pb.ServerSummary s) => s.entryId != id)
                .toList(),
            activeEntryId: state.activeEntryId == id ? '' : state.activeEntryId,
            isLoading: false);
      }
      return resp.deleted;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.PingServersResponse> pingServers({
    List<String> entryIds = const <String>[],
    bool allServers = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_pingEpoch;
    final String? prevOpId = state.activePingOperationId;
    if (prevOpId != null && prevOpId.isNotEmpty) {
      _ignoredPingOpIds.add(prevOpId);
    }
    _completedPingOpIds.clear();
    _earlyPingByOpId.clear();
    _startingPing = true;
    state = state.copyWith(
      isPinging: true,
      clearActivePingOperationId: true,
      pingCompleted: 0,
      pingTotal: 0,
      clearErrorMessage: true,
    );

    try {
      final pb.PingServersResponse resp = await client.pingServers(
        pb.PingServersRequest(entryIds: entryIds, allServers: allServers),
      );
      if (_pingEpoch != epoch) {
        return resp;
      }
      _startingPing = false;
      if (resp.operationId.isNotEmpty) {
        _ignoredPingOpIds.remove(resp.operationId);
      }
      final pb.PingProgressEvent? early = resp.operationId.isNotEmpty
          ? _earlyPingByOpId.remove(resp.operationId)
          : null;
      final bool alreadyCompleted = resp.total <= 0 ||
          (resp.operationId.isNotEmpty &&
              _completedPingOpIds.contains(resp.operationId)) ||
          (early != null && (early.finished || early.cancelled));
      state = state.copyWith(
        isPinging: !alreadyCompleted,
        activePingOperationId: alreadyCompleted ? null : resp.operationId,
        clearActivePingOperationId: alreadyCompleted,
        pingCompleted: early?.completed ?? 0,
        pingTotal:
            (early != null && early.total > 0) ? early.total : resp.total,
        clearErrorMessage: true,
      );
      return resp;
    } catch (err) {
      if (_pingEpoch == epoch) {
        _startingPing = false;
        final String msg = err is EngineRpcException && err.message.isNotEmpty
            ? err.message
            : err.toString();
        state = state.copyWith(
          isPinging: false,
          clearActivePingOperationId: true,
          errorMessage: msg,
        );
      }
      rethrow;
    }
  }

  Future<bool> cancelPing() async {
    final String? opId = state.activePingOperationId;
    if (opId == null || opId.isEmpty) {
      return false;
    }
    final EngineClient client = ref.read(engineClientProvider);
    final pb.CancelPingResponse resp = await client.cancelPing(opId);
    if (resp.cancelled) {
      _ignoredPingOpIds.add(opId);
      _completedPingOpIds.add(opId);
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
