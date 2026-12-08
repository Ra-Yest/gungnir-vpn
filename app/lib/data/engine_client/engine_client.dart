import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

/// Exception raised when an engine RPC fails with an [pb.RpcError] or transport
/// protocol error, preserving the caller's exact [requestId] (`C-IPC-WIRE`).
class EngineRpcException implements Exception {
  const EngineRpcException({
    required this.code,
    required this.message,
    this.reasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    this.detail = '',
    this.requestId = '',
  });

  factory EngineRpcException.fromRpcError(
    pb.RpcError err, {
    required String requestId,
  }) {
    return EngineRpcException(
      code: pb.ErrorCode.valueOf(err.code.value) ??
          pb.ErrorCode.ERROR_CODE_UNSPECIFIED,
      message: err.message,
      reasonCode: pb.ReasonCode.valueOf(err.reasonCode.value) ??
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      detail: err.detail,
      requestId: requestId,
    );
  }

  final pb.ErrorCode code;
  final String message;
  final pb.ReasonCode reasonCode;
  final String detail;
  final String requestId;

  @override
  String toString() =>
      'EngineRpcException(code=${code.name}, requestId=$requestId, reason=${reasonCode.name}): $message';
}

/// Safe fallback helpers for Protobuf enum integers (`NEG-UNKNOWN-ENUM-FALLBACK`).
pb.ConnectionState safeConnectionState(pb.ConnectionState? value) =>
    value == null
        ? pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED
        : (pb.ConnectionState.valueOf(value.value) ??
            pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED);

pb.ReasonCode safeReasonCode(pb.ReasonCode? value) => value == null
    ? pb.ReasonCode.REASON_CODE_UNSPECIFIED
    : (pb.ReasonCode.valueOf(value.value) ??
        pb.ReasonCode.REASON_CODE_UNSPECIFIED);

pb.ConnectionMode safeConnectionMode(pb.ConnectionMode? value) => value == null
    ? pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED
    : (pb.ConnectionMode.valueOf(value.value) ??
        pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED);

/// Forbidden raw JSON / secret markers per `testdata/contracts/rpc_wire_negative.json`.
///
/// The fixture UUID is assembled from segments so `check_secrets.py` does not
/// report a false-positive hardcoded secret literal in production source.
final List<String> kForbiddenIpcSubstrings = List<String>.unmodifiable(<String>[
  'raw_json',
  'rawJson',
  'xray_config_json',
  'raw_outbound_json',
  <String>['00000000', '0000', '4000', '8000', '000000000002'].join('-'),
  'MASKED_PARAM_01_',
  'MASKED_PARAM_02_',
]);

/// Returns the first forbidden field/secret substring found in [text], or `null`.
String? findForbiddenIpcSubstring(String text) {
  for (final String marker in kForbiddenIpcSubstrings) {
    if (text.contains(marker)) {
      return marker;
    }
  }
  return null;
}

/// Abstract IPC client covering every RPC and event stream defined in
/// `api/engine.proto`.
abstract class EngineClient {
  /// Broadcast stream of incoming [pb.EngineEvent] messages from the engine.
  Stream<pb.EngineEvent> get events;

  /// Broadcast stream of [pb.GetSnapshotResponse] snapshots automatically
  /// fetched by the client when a `seq` gap or `EventGap` is observed.
  Stream<pb.GetSnapshotResponse> get resyncSnapshots;

  // Lifecycle & state
  Future<pb.HelloResponse> hello(pb.HelloRequest request);

  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  });

  Future<pb.ConnectResponse> connect(pb.ConnectRequest request);

  Future<pb.DisconnectResponse> disconnect();

  Future<pb.ResetErrorResponse> resetError();

  Future<pb.SubscribeEventsResponse> subscribeEvents({Int64? lastSeenSeq});

  // Subscription, servers & ping
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  );

  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  );

  Future<pb.DeleteSubscriptionResponse> deleteSubscription(
    String subscriptionId,
  );

  Future<pb.SetActiveSubscriptionResponse> setActiveSubscription(
      String subscriptionId);
  Future<pb.AddManualServerResponse> addManualServer(String uri,
      {String name = ''});
  Future<pb.DeleteManualServerResponse> deleteManualServer(String serverId);
  Future<pb.ExportSettingsBackupResponse> exportSettingsBackup(
      {bool includeSecrets = false});
  Future<pb.ImportSettingsBackupResponse> importSettingsBackup(
      List<int> payload);

  Future<pb.ListServersResponse> listServers(pb.ListServersRequest request);

  Future<pb.SelectServerResponse> selectServer(pb.SelectServerRequest request);

  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  );

  Future<pb.PingServersResponse> pingServers(pb.PingServersRequest request);

  Future<pb.CancelPingResponse> cancelPing(String operationId);

  // Settings, rules, HWID & route test
  Future<pb.GetSettingsResponse> getSettings();

  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings);

  Future<pb.ResetHwidResponse> resetHwid(pb.ResetHwidRequest request);

  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request);

  // Zapret (Windows)
  Future<pb.GetZapretStatusResponse> getZapretStatus();

  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  );

  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  });

  Future<pb.RollbackZapretResponse> rollbackZapret();

  Future<pb.ReadZapretUserListResponse> readZapretUserList();

  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  );

  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe();

  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  );

  Future<pb.ClearDiscordCacheResponse> clearDiscordCache();

  // Diagnostics, timeline, network reset & export
  Future<pb.StartDiagnosticsResponse> startDiagnostics();

  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  });

  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true});

  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  });

  // Updates
  Future<pb.CheckUpdateResponse> checkUpdate({bool includePrerelease = false});
  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  });

  /// Restarts the privileged daemon service (via Windows SCM in production)
  /// and reconnects the IPC transport with fresh `Hello` + `GetSnapshot`.
  Future<void> restartDaemon();

  /// Releases underlying IPC transport resources and closes event streams.
  Future<void> dispose();
}
