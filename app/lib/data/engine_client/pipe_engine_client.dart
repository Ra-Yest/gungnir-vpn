import 'dart:async';
import 'dart:math' as math;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/app_version.dart';
import 'engine_client.dart';
import 'ipc_framing.dart';
import 'win32_overlapped_pipe.dart';
import 'windows_service_restarter.dart';

typedef ServiceRestartFn = Future<void> Function();

/// Pure-Dart Protobuf IPC client speaking 4-byte BE length-prefixed framing
/// over a Windows Named Pipe (`FILE_FLAG_OVERLAPPED` in background isolates).
class PipeEngineClient implements EngineClient {
  PipeEngineClient({
    this.pipeName = kDefaultPipeName,
    IpcPipeTransportFactory? transportFactory,
    ServiceRestartFn? serviceRestarter,
    this.rpcTimeout = const Duration(seconds: 15),
    this.reconnectRetryDelay = const Duration(milliseconds: 200),
    this.reconnectMaxAttempts = 15,
    String Function()? requestIdGenerator,
  })  : _transportFactory =
            transportFactory ?? Win32OverlappedPipeTransport.connect,
        _serviceRestarter = serviceRestarter,
        _requestIdGenerator = requestIdGenerator;

  final String pipeName;
  final IpcPipeTransportFactory _transportFactory;
  final ServiceRestartFn? _serviceRestarter;
  final Duration rpcTimeout;
  final Duration reconnectRetryDelay;
  final int reconnectMaxAttempts;
  final String Function()? _requestIdGenerator;

  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();
  final StreamController<pb.GetSnapshotResponse> _resyncController =
      StreamController<pb.GetSnapshotResponse>.broadcast();
  final StreamController<EngineRpcException> _protocolErrorController =
      StreamController<EngineRpcException>.broadcast();
  final StreamController<bool> _connectionStateController =
      StreamController<bool>.broadcast();

  final Map<String, Completer<pb.EngineResponse>> _pending =
      <String, Completer<pb.EngineResponse>>{};

  IpcPipeTransport? _transport;
  StreamSubscription<Uint8List>? _incomingSub;
  bool _disposed = false;
  int _requestCounter = 0;

  int _lastSeq = 0;
  bool _hasSeenSeq = false;
  bool _awaitingSnapshotSeqReset = false;
  bool _eventReceivedOnTransport = false;
  bool _resyncPending = false;
  Future<void>? _resyncInFlight;
  Future<pb.HelloResponse>? _connectInFlight;
  Future<void>? _restartInFlight;
  int _gapResyncCount = 0;
  bool _lastEmittedConnected = false;

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  @override
  Stream<pb.GetSnapshotResponse> get resyncSnapshots =>
      _resyncController.stream;

  /// Broadcast stream of uncorrelated/framing protocol errors observed on the wire.
  Stream<EngineRpcException> get protocolErrors =>
      _protocolErrorController.stream;

  /// Broadcast stream of IPC pipe transport connectivity transitions.
  Stream<bool> get connectionStates => _connectionStateController.stream;

  String _peerVersion = '';
  String get peerVersion => _peerVersion;

  // Unlike the display status, an endpoint must never be inherited from
  // a previous pipe or reconstructed from a partial FSM event.
  final _proxyUpdates = StreamController<void>.broadcast();
  Stream<void> get proxyUpdates => _proxyUpdates.stream;
  int _statusSeq = 0;
  String? _proxyAddress;
  String? get proxyAddress => _proxyAddress;

  void _recordProxy(pb.EngineStatus? status) {
    _proxyAddress = switch (status?.state) {
      pb.ConnectionState.CONNECTION_STATE_IDLE ||
      pb.ConnectionState.CONNECTION_STATE_STOPPING ||
      pb.ConnectionState.CONNECTION_STATE_OFFLINE ||
      pb.ConnectionState.CONNECTION_STATE_FAULT => '',
      _ => status?.systemProxyAddress,
    };
    if (!_proxyUpdates.isClosed) _proxyUpdates.add(null);
  }

  void _emitConnectionState(bool connected) {
    if (!connected) {
      _peerVersion = '';
      _proxyAddress = null;
    }
    if (_lastEmittedConnected == connected ||
        _connectionStateController.isClosed) {
      return;
    }
    _lastEmittedConnected = connected;
    _connectionStateController.add(connected);
  }

  bool get isConnected => _transport != null && !_transport!.isClosed;

  int get lastSeq => _lastSeq;

  @visibleForTesting
  int get gapResyncCount => _gapResyncCount;

  /// Opens the Named Pipe transport, performs the `Hello` protocol handshake,
  /// and optionally subscribes to monotonic server events.
  ///
  /// Concurrent RPCs issued while [connectPipe] is in flight await this
  /// handshake before checking transport availability.
  Future<pb.HelloResponse> connectPipe({
    bool subscribeToEvents = true,
    String clientName = 'gungnir-flutter',
    String clientVersion = kAppVersion,
  }) async {
    if (_disposed) {
      throw StateError('PipeEngineClient has been disposed');
    }
    final Future<pb.HelloResponse>? inFlight = _connectInFlight;
    if (inFlight != null) {
      return inFlight;
    }
    if (isConnected) {
      return hello(
        pb.HelloRequest(
          protocolVersion: kIpcProtocolVersion,
          clientName: clientName,
          clientVersion: clientVersion,
        ),
      );
    }

    final Future<pb.HelloResponse> task = _performConnectPipe(
      subscribeToEvents: subscribeToEvents,
      clientName: clientName,
      clientVersion: clientVersion,
    );
    _connectInFlight = task;
    try {
      return await task;
    } finally {
      if (identical(_connectInFlight, task)) {
        _connectInFlight = null;
      }
    }
  }

  Future<pb.HelloResponse> _performConnectPipe({
    required bool subscribeToEvents,
    required String clientName,
    required String clientVersion,
  }) async {
    await _incomingSub?.cancel();
    _incomingSub = null;
    final IpcPipeTransport transport = await _transportFactory(pipeName);
    if (_disposed) {
      await transport.close();
      throw StateError('PipeEngineClient has been disposed');
    }
    _transport = transport;
    _statusSeq = 0; // A restarted service can start numbering from zero.
    _awaitingSnapshotSeqReset = true;
    _eventReceivedOnTransport = false;
    _incomingSub = transport.incomingFrames.listen(
      _handleIncomingFrame,
      onError: _handleTransportError,
      onDone: _handleTransportDone,
    );

    final pb.HelloResponse helloResp = await _helloInternal(
      pb.HelloRequest(
        protocolVersion: kIpcProtocolVersion,
        clientName: clientName,
        clientVersion: clientVersion,
      ),
      waitForConnect: false,
    );
    if (!helloResp.compatible) {
      await _closeTransport();
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message:
            'Incompatible engine protocol version ${helloResp.protocolVersion}',
      );
    }

    if (subscribeToEvents) {
      final pb.SubscribeEventsResponse subResp = await _subscribeEventsInternal(
        lastSeenSeq: Int64(_lastSeq),
        waitForConnect: false,
      );
      if (subResp.snapshotRequired) {
        await _triggerGapResync();
      }
    }
    _peerVersion = helloResp.engineVersion;
    _emitConnectionState(true);
    return helloResp;
  }

  Future<void> _closeTransport() async {
    final StreamSubscription<Uint8List>? sub = _incomingSub;
    _incomingSub = null;
    if (sub != null) {
      await sub.cancel();
    }
    final IpcPipeTransport? transport = _transport;
    _transport = null;
    if (transport != null) {
      await transport.close();
    }
    _emitConnectionState(false);
    _failPendingRequests(
      const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'IPC pipe transport closed',
      ),
    );
  }

  void _failPendingRequests(EngineRpcException error) {
    if (_pending.isEmpty) {
      return;
    }
    final List<MapEntry<String, Completer<pb.EngineResponse>>> entries =
        _pending.entries.toList(growable: false);
    _pending.clear();
    for (final MapEntry<String, Completer<pb.EngineResponse>> entry
        in entries) {
      if (!entry.value.isCompleted) {
        entry.value.completeError(
          EngineRpcException(
            code: error.code,
            message: error.message,
            reasonCode: error.reasonCode,
            detail: error.detail,
            requestId: entry.key,
          ),
        );
      }
    }
  }

  void _handleIncomingFrame(Uint8List frameBytes) {
    if (frameBytes.isEmpty || frameBytes.length > kMaxIpcFrameBytes) {
      _handleTransportError(
        IpcFramingException(
          frameBytes.isEmpty
              ? pb.ErrorCode.ERROR_CODE_EMPTY_FRAME
              : pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE,
          'invalid incoming frame length ${frameBytes.length}',
          declaredLength: frameBytes.length,
        ),
      );
      return;
    }

    final pb.EngineEnvelope env;
    try {
      env = pb.EngineEnvelope.fromBuffer(frameBytes);
    } catch (err) {
      final EngineRpcException rpcErr = EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'malformed protobuf envelope: $err',
      );
      if (!_protocolErrorController.isClosed) {
        _protocolErrorController.add(rpcErr);
      }
      return;
    }

    switch (env.whichBody()) {
      case pb.EngineEnvelope_Body.response:
        final String reqId = env.requestId;
        final Completer<pb.EngineResponse>? completer =
            reqId.isEmpty ? null : _pending.remove(reqId);
        if (completer == null) {
          final pb.EngineResponse resp = env.response;
          final EngineRpcException orphan =
              resp.whichResult() == pb.EngineResponse_Result.error
                  ? EngineRpcException.fromRpcError(
                      resp.error,
                      requestId: reqId,
                    )
                  : EngineRpcException(
                      code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                      message: 'unmatched response request_id "$reqId"',
                      requestId: reqId,
                    );
          if (!_protocolErrorController.isClosed) {
            _protocolErrorController.add(orphan);
          }
          if (orphan.code == pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE ||
              orphan.code == pb.ErrorCode.ERROR_CODE_EMPTY_FRAME) {
            _failPendingRequests(orphan);
          }
          return;
        }
        if (!completer.isCompleted) {
          final r = env.response;
          if (r.getSnapshot.hasStatus()) {
            final snap = r.getSnapshot;
            final seq = snap.currentSeq.toInt();
            if (seq < _statusSeq) {
              // Keep unrelated snapshot data, but don't roll back the UI.
              snap.clearStatus();
            } else {
              _statusSeq = seq;
              _recordProxy(snap.status);
            }
          } else if (r.connect.hasStatus()) {
            _recordProxy(r.connect.status);
          } else if (r.disconnect.hasStatus()) {
            _recordProxy(r.disconnect.status);
          } else if (r.resetError.hasStatus()) {
            _recordProxy(r.resetError.status);
          }
          completer.complete(r);
        }
        break;

      case pb.EngineEnvelope_Body.event:
        _handleIncomingEvent(env.event);
        break;

      case pb.EngineEnvelope_Body.request:
      case pb.EngineEnvelope_Body.notSet:
        break;
    }
  }

  void _handleIncomingEvent(pb.EngineEvent event) {
    final int seq = event.seq.toInt();
    final bool hasGapPayload =
        event.whichPayload() == pb.EngineEvent_Payload.gap;
    final bool hasSeqJump = _hasSeenSeq && seq > (_lastSeq + 1);

    if (seq > 0) {
      _eventReceivedOnTransport = true;
      _hasSeenSeq = true;
      if (seq > _lastSeq) {
        _lastSeq = seq;
      }
    }

    if (event.hasStateChanged()) {
      if (seq > 0 && seq < _statusSeq) return;
      if (seq > 0) _statusSeq = seq;
      final change = event.stateChanged;
      if (change.hasStatus()) {
        _recordProxy(change.status);
      } else if (change.currentState != pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED &&
          change.currentState != pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED &&
          change.currentState != pb.ConnectionState.CONNECTION_STATE_DEGRADED) {
        _recordProxy(null);
      }
    }
    if (!_eventsController.isClosed) {
      _eventsController.add(event);
    }

    if (hasGapPayload || hasSeqJump) {
      unawaited(_triggerGapResync());
    }
  }

  Future<void> _triggerGapResync() {
    if (_resyncInFlight != null) {
      _resyncPending = true;
      return _resyncInFlight!;
    }
    if (_disposed || !isConnected) {
      return Future<void>.value();
    }
    final Future<void> task = () async {
      try {
        do {
          _resyncPending = false;
          if (_disposed || !isConnected) {
            break;
          }
          _gapResyncCount++;
          try {
            final pb.GetSnapshotResponse snap = await _getSnapshotInternal(
              includeServers: true,
              includeTimeline: true,
              waitForConnect: false,
            );
            if (!_resyncController.isClosed) {
              _resyncController.add(snap);
            }
          } catch (_) {
            // Transport may have closed while resync was pending.
            break;
          }
        } while (_resyncPending && !_disposed && isConnected);
      } finally {
        _resyncPending = false;
        _resyncInFlight = null;
      }
    }();
    _resyncInFlight = task;
    return task;
  }

  void _handleTransportError(Object error) {
    final EngineRpcException rpcErr;
    if (error is IpcFramingException) {
      rpcErr = EngineRpcException(
        code: error.code,
        message: error.message,
      );
    } else {
      rpcErr = EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: error.toString(),
      );
    }
    if (!_protocolErrorController.isClosed) {
      _protocolErrorController.add(rpcErr);
    }
    if (rpcErr.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE || !isConnected) {
      _emitConnectionState(false);
    }
    _failPendingRequests(rpcErr);
  }

  void _handleTransportDone() {
    _transport = null;
    _emitConnectionState(false);
    _failPendingRequests(
      const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'IPC pipe disconnected',
      ),
    );
  }

  String _nextRequestId() {
    if (_requestIdGenerator != null) {
      return _requestIdGenerator();
    }
    _requestCounter++;
    return 'req-$_requestCounter';
  }

  /// Sends [request] over the pipe and returns the raw [pb.EngineResponse],
  /// throwing [EngineRpcException] with exact `requestId` on RPC error.
  @visibleForTesting
  Future<pb.EngineResponse> sendRawRequest(
    pb.EngineRequest request, {
    String? requestId,
  }) {
    return _sendRawRequest(request, requestId: requestId);
  }

  Future<pb.EngineResponse> _sendRawRequest(
    pb.EngineRequest request, {
    String? requestId,
    bool waitForConnect = true,
  }) async {
    if (_disposed) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'PipeEngineClient disposed',
      );
    }
    final Future<pb.HelloResponse>? connectFuture =
        waitForConnect ? _connectInFlight : null;
    if (connectFuture != null) {
      try {
        await connectFuture;
      } catch (_) {
        // Fall through to connection check below so callers get a consistent
        // EngineRpcException(ERROR_CODE_UNAVAILABLE).
      }
      if (_disposed) {
        throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
          message: 'PipeEngineClient disposed',
        );
      }
    }
    final IpcPipeTransport? transport = _transport;
    if (transport == null || transport.isClosed) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'IPC pipe is not connected',
      );
    }

    final String id = (requestId != null && requestId.isNotEmpty)
        ? requestId
        : _nextRequestId();
    final Completer<pb.EngineResponse> completer =
        Completer<pb.EngineResponse>();
    _pending[id] = completer;

    final pb.EngineEnvelope env = pb.EngineEnvelope(
      requestId: id,
      request: request,
    );
    final Uint8List wire = Uint8List.fromList(env.writeToBuffer());

    try {
      await transport.sendFrame(wire);
    } catch (err) {
      _pending.remove(id);
      if (err is IpcFramingException) {
        throw EngineRpcException(
          code: err.code,
          message: err.message,
          requestId: id,
        );
      }
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: err.toString(),
        requestId: id,
      );
    }

    final pb.EngineResponse resp = await completer.future.timeout(
      rpcTimeout,
      onTimeout: () {
        _pending.remove(id);
        throw EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_TIMEOUT,
          message: 'RPC request timed out after ${rpcTimeout.inMilliseconds}ms',
          requestId: id,
        );
      },
    );

    if (resp.whichResult() == pb.EngineResponse_Result.error) {
      throw EngineRpcException.fromRpcError(resp.error, requestId: id);
    }
    return resp;
  }

  Future<T> _call<T>(
    pb.EngineRequest request,
    T Function(pb.EngineResponse resp) extract, {
    String? requestId,
    bool waitForConnect = true,
  }) async {
    final pb.EngineResponse resp = await _sendRawRequest(
      request,
      requestId: requestId,
      waitForConnect: waitForConnect,
    );
    return extract(resp);
  }

  @override
  Future<pb.HelloResponse> hello(pb.HelloRequest request) {
    return _helloInternal(request, waitForConnect: true);
  }

  Future<pb.HelloResponse> _helloInternal(
    pb.HelloRequest request, {
    required bool waitForConnect,
  }) {
    return _call(
      pb.EngineRequest(hello: request),
      (pb.EngineResponse r) => r.hello,
      waitForConnect: waitForConnect,
    );
  }

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) {
    return _getSnapshotInternal(
      includeServers: includeServers,
      includeTimeline: includeTimeline,
      waitForConnect: true,
    );
  }

  Future<pb.GetSnapshotResponse> _getSnapshotInternal({
    required bool includeServers,
    required bool includeTimeline,
    required bool waitForConnect,
  }) async {
    final pb.GetSnapshotResponse snap = await _call(
      pb.EngineRequest(
        getSnapshot: pb.GetSnapshotRequest(
          includeServers: includeServers,
          includeTimeline: includeTimeline,
        ),
      ),
      (pb.EngineResponse r) => r.getSnapshot,
      waitForConnect: waitForConnect,
    );
    final int snapSeq = snap.currentSeq.toInt();
    if (_awaitingSnapshotSeqReset && !_eventReceivedOnTransport) {
      _awaitingSnapshotSeqReset = false;
      _hasSeenSeq = true;
      _lastSeq = snapSeq;
    } else {
      _awaitingSnapshotSeqReset = false;
      if (snapSeq > 0) {
        _hasSeenSeq = true;
        _lastSeq = math.max(_lastSeq, snapSeq);
      }
    }
    return snap;
  }

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) {
    return _call(
      pb.EngineRequest(connect: request),
      (pb.EngineResponse r) => r.connect,
    );
  }

  @override
  Future<pb.DisconnectResponse> disconnect() {
    return _call(
      pb.EngineRequest(disconnect: pb.DisconnectRequest()),
      (pb.EngineResponse r) => r.disconnect,
    );
  }

  @override
  Future<pb.ResetErrorResponse> resetError() {
    return _call(
      pb.EngineRequest(resetError: pb.ResetErrorRequest()),
      (pb.EngineResponse r) => r.resetError,
    );
  }

  @override
  Future<pb.SubscribeEventsResponse> subscribeEvents({
    Int64? lastSeenSeq,
  }) {
    return _subscribeEventsInternal(
      lastSeenSeq: lastSeenSeq,
      waitForConnect: true,
    );
  }

  Future<pb.SubscribeEventsResponse> _subscribeEventsInternal({
    Int64? lastSeenSeq,
    required bool waitForConnect,
  }) async {
    final pb.SubscribeEventsResponse resp = await _call(
      pb.EngineRequest(
        subscribeEvents: pb.SubscribeEventsRequest(
          lastSeenSeq: lastSeenSeq ?? Int64(_lastSeq),
        ),
      ),
      (pb.EngineResponse r) => r.subscribeEvents,
      waitForConnect: waitForConnect,
    );
    final int curSeq = resp.currentSeq.toInt();
    _hasSeenSeq = true;
    if (resp.snapshotRequired || curSeq < _lastSeq) {
      _lastSeq = curSeq;
    } else if (curSeq > _lastSeq) {
      _lastSeq = curSeq;
    }
    _awaitingSnapshotSeqReset = resp.snapshotRequired;
    return resp;
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) {
    return _call(
      pb.EngineRequest(addSubscription: request),
      (pb.EngineResponse r) => r.addSubscription,
    );
  }

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) {
    return _call(
      pb.EngineRequest(refreshSubscription: request),
      (pb.EngineResponse r) => r.refreshSubscription,
    );
  }

  @override
  Future<pb.DeleteSubscriptionResponse> deleteSubscription(
    String subscriptionId,
  ) {
    return _call(
      pb.EngineRequest(
        deleteSubscription: pb.DeleteSubscriptionRequest(
          subscriptionId: subscriptionId,
        ),
      ),
      (pb.EngineResponse r) => r.deleteSubscription,
    );
  }

  @override
  Future<pb.SetActiveSubscriptionResponse> setActiveSubscription(
          String subscriptionId) =>
      _call(
          pb.EngineRequest(
              setActiveSubscription: pb.SetActiveSubscriptionRequest(
                  subscriptionId: subscriptionId)),
          (pb.EngineResponse r) => r.setActiveSubscription);

  @override
  Future<pb.AddManualServerResponse> addManualServer(String uri,
          {String name = ''}) =>
      _call(
          pb.EngineRequest(
              addManualServer: pb.AddManualServerRequest(uri: uri, name: name)),
          (pb.EngineResponse r) => r.addManualServer);

  @override
  Future<pb.DeleteManualServerResponse> deleteManualServer(String serverId) =>
      _call(
          pb.EngineRequest(
              deleteManualServer:
                  pb.DeleteManualServerRequest(serverId: serverId)),
          (pb.EngineResponse r) => r.deleteManualServer);

  @override
  Future<pb.ExportSettingsBackupResponse> exportSettingsBackup(
          {bool includeSecrets = false}) =>
      _call(
          pb.EngineRequest(
              exportSettingsBackup: pb.ExportSettingsBackupRequest(
                  includeSecrets: includeSecrets)),
          (pb.EngineResponse r) => r.exportSettingsBackup);

  @override
  Future<pb.ImportSettingsBackupResponse> importSettingsBackup(
          List<int> payload) =>
      _call(
          pb.EngineRequest(
              importSettingsBackup:
                  pb.ImportSettingsBackupRequest(payload: payload)),
          (pb.EngineResponse r) => r.importSettingsBackup);

  @override
  Future<pb.ListServersResponse> listServers(pb.ListServersRequest request) {
    return _call(
      pb.EngineRequest(listServers: request),
      (pb.EngineResponse r) => r.listServers,
    );
  }

  @override
  Future<pb.SelectServerResponse> selectServer(
    pb.SelectServerRequest request,
  ) {
    return _call(
      pb.EngineRequest(selectServer: request),
      (pb.EngineResponse r) => r.selectServer,
    );
  }

  @override
  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  ) {
    return _call(
      pb.EngineRequest(toggleFavorite: request),
      (pb.EngineResponse r) => r.toggleFavorite,
    );
  }

  @override
  Future<pb.PingServersResponse> pingServers(pb.PingServersRequest request) {
    return _call(
      pb.EngineRequest(pingServers: request),
      (pb.EngineResponse r) => r.pingServers,
    );
  }

  @override
  Future<pb.CancelPingResponse> cancelPing(String operationId) {
    return _call(
      pb.EngineRequest(
        cancelPing: pb.CancelPingRequest(operationId: operationId),
      ),
      (pb.EngineResponse r) => r.cancelPing,
    );
  }

  @override
  Future<pb.GetSettingsResponse> getSettings() {
    return _call(
      pb.EngineRequest(getSettings: pb.GetSettingsRequest()),
      (pb.EngineResponse r) => r.getSettings,
    );
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) {
    return _call(
      pb.EngineRequest(setSettings: pb.SetSettingsRequest(settings: settings)),
      (pb.EngineResponse r) => r.setSettings,
    );
  }

  @override
  Future<pb.ResetHwidResponse> resetHwid(pb.ResetHwidRequest request) {
    return _call(
      pb.EngineRequest(resetHwid: request),
      (pb.EngineResponse r) => r.resetHwid,
    );
  }

  @override
  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request) {
    return _call(
      pb.EngineRequest(testRoute: request),
      (pb.EngineResponse r) => r.testRoute,
    );
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() {
    return _call(
      pb.EngineRequest(getZapretStatus: pb.GetZapretStatusRequest()),
      (pb.EngineResponse r) => r.getZapretStatus,
    );
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) {
    return _call(
      pb.EngineRequest(setZapretConfig: request),
      (pb.EngineResponse r) => r.setZapretConfig,
    );
  }

  @override
  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  }) {
    return _call(
      pb.EngineRequest(
        installOrUpdateZapret: pb.InstallOrUpdateZapretRequest(force: force),
      ),
      (pb.EngineResponse r) => r.installOrUpdateZapret,
    );
  }

  @override
  Future<pb.RollbackZapretResponse> rollbackZapret() {
    return _call(
      pb.EngineRequest(rollbackZapret: pb.RollbackZapretRequest()),
      (pb.EngineResponse r) => r.rollbackZapret,
    );
  }

  @override
  Future<pb.ReadZapretUserListResponse> readZapretUserList() {
    return _call(
      pb.EngineRequest(readZapretUserList: pb.ReadZapretUserListRequest()),
      (pb.EngineResponse r) => r.readZapretUserList,
    );
  }

  @override
  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  ) {
    return _call(
      pb.EngineRequest(
        writeZapretUserList: pb.WriteZapretUserListRequest(lines: lines),
      ),
      (pb.EngineResponse r) => r.writeZapretUserList,
    );
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() {
    return _call(
      pb.EngineRequest(startZapretAutoProbe: pb.StartZapretAutoProbeRequest()),
      (pb.EngineResponse r) => r.startZapretAutoProbe,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) {
    return _call(
      pb.EngineRequest(
        cancelStepOperation: pb.CancelStepOperationRequest(
          operationId: operationId,
        ),
      ),
      (pb.EngineResponse r) => r.cancelStepOperation,
    );
  }

  @override
  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() {
    return _call(
      pb.EngineRequest(clearDiscordCache: pb.ClearDiscordCacheRequest()),
      (pb.EngineResponse r) => r.clearDiscordCache,
    );
  }

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() {
    return _call(
      pb.EngineRequest(startDiagnostics: pb.StartDiagnosticsRequest()),
      (pb.EngineResponse r) => r.startDiagnostics,
    );
  }

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) {
    return _call(
      pb.EngineRequest(
        getTimeline: pb.GetTimelineRequest(
          limit: limit,
          beforeId: beforeId ?? Int64.ZERO,
        ),
      ),
      (pb.EngineResponse r) => r.getTimeline,
    );
  }

  @override
  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true}) {
    return _call(
      pb.EngineRequest(
        resetNetwork: pb.ResetNetworkRequest(confirmed: confirmed),
      ),
      (pb.EngineResponse r) => r.resetNetwork,
    );
  }

  @override
  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  }) {
    return _call(
      pb.EngineRequest(
        exportDiagnostics: pb.ExportDiagnosticsRequest(
          includeLogs: includeLogs,
        ),
      ),
      (pb.EngineResponse r) => r.exportDiagnostics,
    );
  }

  @override
  Future<pb.CheckUpdateResponse> checkUpdate({bool includePrerelease = false}) {
    return _call(
      pb.EngineRequest(
        checkUpdate: pb.CheckUpdateRequest(
          includePrerelease: includePrerelease,
        ),
      ),
      (pb.EngineResponse r) => r.checkUpdate,
    );
  }

  @override
  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  }) {
    return _call(
      pb.EngineRequest(
        downloadUpdate: pb.DownloadUpdateRequest(
          includePrerelease: includePrerelease,
        ),
      ),
      (pb.EngineResponse r) => r.downloadUpdate,
    );
  }

  @override
  Future<void> restartDaemon() {
    if (_disposed) {
      throw StateError('PipeEngineClient has been disposed');
    }
    final Future<void>? inFlight = _restartInFlight;
    if (inFlight != null) {
      return inFlight;
    }
    final Future<void> task = _performRestartDaemon();
    _restartInFlight = task;
    return task.whenComplete(() {
      if (identical(_restartInFlight, task)) {
        _restartInFlight = null;
      }
    });
  }

  Future<void> _performRestartDaemon() async {
    await _closeTransport();
    _lastSeq = 0;
    _hasSeenSeq = false;
    _awaitingSnapshotSeqReset = true;
    _eventReceivedOnTransport = false;

    final ServiceRestartFn restarter =
        _serviceRestarter ?? () => WindowsServiceRestarter.restartService();
    await restarter();

    if (_disposed) {
      throw StateError('PipeEngineClient has been disposed');
    }

    final int resyncCountBefore = _gapResyncCount;
    final int maxAttempts = math.max(1, reconnectMaxAttempts);
    Object? lastError;
    bool connected = false;
    for (int attempt = 0; attempt < maxAttempts; attempt++) {
      if (_disposed) {
        throw StateError('PipeEngineClient has been disposed');
      }
      try {
        await connectPipe(subscribeToEvents: true);
        connected = true;
        break;
      } catch (err) {
        lastError = err;
        await _closeTransport();
        if (attempt + 1 < maxAttempts && reconnectRetryDelay > Duration.zero) {
          await Future<void>.delayed(reconnectRetryDelay);
        }
      }
    }
    if (!connected) {
      if (lastError is Exception) {
        throw lastError;
      }
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'Failed to reconnect to daemon pipe after restart: $lastError',
      );
    }

    if (_gapResyncCount == resyncCountBefore && !_disposed) {
      final pb.GetSnapshotResponse snap = await getSnapshot(
        includeServers: true,
        includeTimeline: true,
      );
      if (!_resyncController.isClosed) {
        _resyncController.add(snap);
      }
    }
  }

  @override
  Future<void> dispose() async {
    if (_disposed) {
      return;
    }
    _disposed = true;
    await _closeTransport();
    await _proxyUpdates.close();
    await _eventsController.close();
    await _resyncController.close();
    await _protocolErrorController.close();
    await _connectionStateController.close();
  }
}
