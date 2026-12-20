// This is a generated file - do not edit.
//
// Generated from engine.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'engine.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'engine.pbenum.dart';

enum EngineEnvelope_Body { request, response, event, notSet }

/// EngineEnvelope is the single top-level wire message sent over Named Pipe IPC.
/// Error responses MUST echo the caller's exact request_id and never emit empty
/// strings or hardcoded placeholders like "error".
class EngineEnvelope extends $pb.GeneratedMessage {
  factory EngineEnvelope({
    $core.String? requestId,
    EngineRequest? request,
    EngineResponse? response,
    EngineEvent? event,
  }) {
    final result = EngineEnvelope._();
    if (requestId != null) result.requestId = requestId;
    if (request != null) result.request = request;
    if (response != null) result.response = response;
    if (event != null) result.event = event;
    return result;
  }

  EngineEnvelope._();

  factory EngineEnvelope.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineEnvelope()..mergeFromBuffer(data, registry);
  factory EngineEnvelope.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineEnvelope()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EngineEnvelope_Body>
      _EngineEnvelope_BodyByTag = {
    2: EngineEnvelope_Body.request,
    3: EngineEnvelope_Body.response,
    4: EngineEnvelope_Body.event,
    0: EngineEnvelope_Body.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineEnvelope',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EngineEnvelope.$_createMessage)
    ..oo(0, [2, 3, 4])
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOM<EngineRequest>(2, _omitFieldNames ? '' : 'request',
        subBuilder: EngineRequest.$_createMessage)
    ..aOM<EngineResponse>(3, _omitFieldNames ? '' : 'response',
        subBuilder: EngineResponse.$_createMessage)
    ..aOM<EngineEvent>(4, _omitFieldNames ? '' : 'event',
        subBuilder: EngineEvent.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineEnvelope clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineEnvelope copyWith(void Function(EngineEnvelope) updates) =>
      super.copyWith((message) => updates(message as EngineEnvelope))
          as EngineEnvelope;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineEnvelope() / EngineEnvelope.new instead')
  static EngineEnvelope create() => EngineEnvelope._();
  static $pb.GeneratedMessage $_createMessage() => EngineEnvelope._();
  @$core.override
  EngineEnvelope createEmptyInstance() => EngineEnvelope._();
  @$core.pragma('dart2js:noInline')
  static EngineEnvelope getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineEnvelope>(
          EngineEnvelope.$_createMessage);
  static EngineEnvelope? _defaultInstance;

  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  EngineEnvelope_Body whichBody() =>
      _EngineEnvelope_BodyByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  void clearBody() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  EngineRequest get request => $_getN(1);
  @$pb.TagNumber(2)
  set request(EngineRequest value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasRequest() => $_has(1);
  @$pb.TagNumber(2)
  void clearRequest() => $_clearField(2);
  @$pb.TagNumber(2)
  EngineRequest ensureRequest() => $_ensure(1);

  @$pb.TagNumber(3)
  EngineResponse get response => $_getN(2);
  @$pb.TagNumber(3)
  set response(EngineResponse value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasResponse() => $_has(2);
  @$pb.TagNumber(3)
  void clearResponse() => $_clearField(3);
  @$pb.TagNumber(3)
  EngineResponse ensureResponse() => $_ensure(2);

  @$pb.TagNumber(4)
  EngineEvent get event => $_getN(3);
  @$pb.TagNumber(4)
  set event(EngineEvent value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasEvent() => $_has(3);
  @$pb.TagNumber(4)
  void clearEvent() => $_clearField(4);
  @$pb.TagNumber(4)
  EngineEvent ensureEvent() => $_ensure(3);
}

class RpcError extends $pb.GeneratedMessage {
  factory RpcError({
    ErrorCode? code,
    $core.String? message,
    ReasonCode? reasonCode,
    $core.String? detail,
  }) {
    final result = RpcError._();
    if (code != null) result.code = code;
    if (message != null) result.message = message;
    if (reasonCode != null) result.reasonCode = reasonCode;
    if (detail != null) result.detail = detail;
    return result;
  }

  RpcError._();

  factory RpcError.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RpcError()..mergeFromBuffer(data, registry);
  factory RpcError.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RpcError()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RpcError',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RpcError.$_createMessage)
    ..aE<ErrorCode>(1, _omitFieldNames ? '' : 'code',
        enumValues: ErrorCode.values)
    ..aOS(2, _omitFieldNames ? '' : 'message')
    ..aE<ReasonCode>(3, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..aOS(4, _omitFieldNames ? '' : 'detail')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RpcError clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RpcError copyWith(void Function(RpcError) updates) =>
      super.copyWith((message) => updates(message as RpcError)) as RpcError;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RpcError() / RpcError.new instead')
  static RpcError create() => RpcError._();
  static $pb.GeneratedMessage $_createMessage() => RpcError._();
  @$core.override
  RpcError createEmptyInstance() => RpcError._();
  @$core.pragma('dart2js:noInline')
  static RpcError getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RpcError>(RpcError.$_createMessage);
  static RpcError? _defaultInstance;

  @$pb.TagNumber(1)
  ErrorCode get code => $_getN(0);
  @$pb.TagNumber(1)
  set code(ErrorCode value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get message => $_getSZ(1);
  @$pb.TagNumber(2)
  set message($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMessage() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessage() => $_clearField(2);

  @$pb.TagNumber(3)
  ReasonCode get reasonCode => $_getN(2);
  @$pb.TagNumber(3)
  set reasonCode(ReasonCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReasonCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearReasonCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get detail => $_getSZ(3);
  @$pb.TagNumber(4)
  set detail($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDetail() => $_has(3);
  @$pb.TagNumber(4)
  void clearDetail() => $_clearField(4);
}

enum EngineRequest_Method {
  hello,
  getSnapshot,
  connect,
  disconnect,
  resetError,
  subscribeEvents,
  addSubscription,
  refreshSubscription,
  deleteSubscription,
  listServers,
  selectServer,
  toggleFavorite,
  pingServers,
  cancelPing,
  setActiveSubscription,
  addManualServer,
  getSettings,
  setSettings,
  resetHwid,
  testRoute,
  deleteManualServer,
  exportSettingsBackup,
  importSettingsBackup,
  getZapretStatus,
  setZapretConfig,
  installOrUpdateZapret,
  rollbackZapret,
  readZapretUserList,
  writeZapretUserList,
  startZapretAutoProbe,
  cancelStepOperation,
  clearDiscordCache,
  startDiagnostics,
  getTimeline,
  resetNetwork,
  exportDiagnostics,
  checkUpdate,
  downloadUpdate,
  notSet
}

class EngineRequest extends $pb.GeneratedMessage {
  factory EngineRequest({
    HelloRequest? hello,
    GetSnapshotRequest? getSnapshot,
    ConnectRequest? connect,
    DisconnectRequest? disconnect,
    ResetErrorRequest? resetError,
    SubscribeEventsRequest? subscribeEvents,
    AddSubscriptionRequest? addSubscription,
    RefreshSubscriptionRequest? refreshSubscription,
    DeleteSubscriptionRequest? deleteSubscription,
    ListServersRequest? listServers,
    SelectServerRequest? selectServer,
    ToggleFavoriteRequest? toggleFavorite,
    PingServersRequest? pingServers,
    CancelPingRequest? cancelPing,
    SetActiveSubscriptionRequest? setActiveSubscription,
    AddManualServerRequest? addManualServer,
    GetSettingsRequest? getSettings,
    SetSettingsRequest? setSettings,
    ResetHwidRequest? resetHwid,
    TestRouteRequest? testRoute,
    DeleteManualServerRequest? deleteManualServer,
    ExportSettingsBackupRequest? exportSettingsBackup,
    ImportSettingsBackupRequest? importSettingsBackup,
    GetZapretStatusRequest? getZapretStatus,
    SetZapretConfigRequest? setZapretConfig,
    InstallOrUpdateZapretRequest? installOrUpdateZapret,
    RollbackZapretRequest? rollbackZapret,
    ReadZapretUserListRequest? readZapretUserList,
    WriteZapretUserListRequest? writeZapretUserList,
    StartZapretAutoProbeRequest? startZapretAutoProbe,
    CancelStepOperationRequest? cancelStepOperation,
    ClearDiscordCacheRequest? clearDiscordCache,
    StartDiagnosticsRequest? startDiagnostics,
    GetTimelineRequest? getTimeline,
    ResetNetworkRequest? resetNetwork,
    ExportDiagnosticsRequest? exportDiagnostics,
    CheckUpdateRequest? checkUpdate,
    DownloadUpdateRequest? downloadUpdate,
  }) {
    final result = EngineRequest._();
    if (hello != null) result.hello = hello;
    if (getSnapshot != null) result.getSnapshot = getSnapshot;
    if (connect != null) result.connect = connect;
    if (disconnect != null) result.disconnect = disconnect;
    if (resetError != null) result.resetError = resetError;
    if (subscribeEvents != null) result.subscribeEvents = subscribeEvents;
    if (addSubscription != null) result.addSubscription = addSubscription;
    if (refreshSubscription != null)
      result.refreshSubscription = refreshSubscription;
    if (deleteSubscription != null)
      result.deleteSubscription = deleteSubscription;
    if (listServers != null) result.listServers = listServers;
    if (selectServer != null) result.selectServer = selectServer;
    if (toggleFavorite != null) result.toggleFavorite = toggleFavorite;
    if (pingServers != null) result.pingServers = pingServers;
    if (cancelPing != null) result.cancelPing = cancelPing;
    if (setActiveSubscription != null)
      result.setActiveSubscription = setActiveSubscription;
    if (addManualServer != null) result.addManualServer = addManualServer;
    if (getSettings != null) result.getSettings = getSettings;
    if (setSettings != null) result.setSettings = setSettings;
    if (resetHwid != null) result.resetHwid = resetHwid;
    if (testRoute != null) result.testRoute = testRoute;
    if (deleteManualServer != null)
      result.deleteManualServer = deleteManualServer;
    if (exportSettingsBackup != null)
      result.exportSettingsBackup = exportSettingsBackup;
    if (importSettingsBackup != null)
      result.importSettingsBackup = importSettingsBackup;
    if (getZapretStatus != null) result.getZapretStatus = getZapretStatus;
    if (setZapretConfig != null) result.setZapretConfig = setZapretConfig;
    if (installOrUpdateZapret != null)
      result.installOrUpdateZapret = installOrUpdateZapret;
    if (rollbackZapret != null) result.rollbackZapret = rollbackZapret;
    if (readZapretUserList != null)
      result.readZapretUserList = readZapretUserList;
    if (writeZapretUserList != null)
      result.writeZapretUserList = writeZapretUserList;
    if (startZapretAutoProbe != null)
      result.startZapretAutoProbe = startZapretAutoProbe;
    if (cancelStepOperation != null)
      result.cancelStepOperation = cancelStepOperation;
    if (clearDiscordCache != null) result.clearDiscordCache = clearDiscordCache;
    if (startDiagnostics != null) result.startDiagnostics = startDiagnostics;
    if (getTimeline != null) result.getTimeline = getTimeline;
    if (resetNetwork != null) result.resetNetwork = resetNetwork;
    if (exportDiagnostics != null) result.exportDiagnostics = exportDiagnostics;
    if (checkUpdate != null) result.checkUpdate = checkUpdate;
    if (downloadUpdate != null) result.downloadUpdate = downloadUpdate;
    return result;
  }

  EngineRequest._();

  factory EngineRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineRequest()..mergeFromBuffer(data, registry);
  factory EngineRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineRequest()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EngineRequest_Method>
      _EngineRequest_MethodByTag = {
    1: EngineRequest_Method.hello,
    2: EngineRequest_Method.getSnapshot,
    3: EngineRequest_Method.connect,
    4: EngineRequest_Method.disconnect,
    5: EngineRequest_Method.resetError,
    6: EngineRequest_Method.subscribeEvents,
    10: EngineRequest_Method.addSubscription,
    11: EngineRequest_Method.refreshSubscription,
    12: EngineRequest_Method.deleteSubscription,
    13: EngineRequest_Method.listServers,
    14: EngineRequest_Method.selectServer,
    15: EngineRequest_Method.toggleFavorite,
    16: EngineRequest_Method.pingServers,
    17: EngineRequest_Method.cancelPing,
    18: EngineRequest_Method.setActiveSubscription,
    19: EngineRequest_Method.addManualServer,
    20: EngineRequest_Method.getSettings,
    21: EngineRequest_Method.setSettings,
    22: EngineRequest_Method.resetHwid,
    23: EngineRequest_Method.testRoute,
    24: EngineRequest_Method.deleteManualServer,
    25: EngineRequest_Method.exportSettingsBackup,
    26: EngineRequest_Method.importSettingsBackup,
    30: EngineRequest_Method.getZapretStatus,
    31: EngineRequest_Method.setZapretConfig,
    32: EngineRequest_Method.installOrUpdateZapret,
    33: EngineRequest_Method.rollbackZapret,
    34: EngineRequest_Method.readZapretUserList,
    35: EngineRequest_Method.writeZapretUserList,
    36: EngineRequest_Method.startZapretAutoProbe,
    37: EngineRequest_Method.cancelStepOperation,
    38: EngineRequest_Method.clearDiscordCache,
    40: EngineRequest_Method.startDiagnostics,
    41: EngineRequest_Method.getTimeline,
    42: EngineRequest_Method.resetNetwork,
    43: EngineRequest_Method.exportDiagnostics,
    50: EngineRequest_Method.checkUpdate,
    51: EngineRequest_Method.downloadUpdate,
    0: EngineRequest_Method.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EngineRequest.$_createMessage)
    ..oo(0, [
      1,
      2,
      3,
      4,
      5,
      6,
      10,
      11,
      12,
      13,
      14,
      15,
      16,
      17,
      18,
      19,
      20,
      21,
      22,
      23,
      24,
      25,
      26,
      30,
      31,
      32,
      33,
      34,
      35,
      36,
      37,
      38,
      40,
      41,
      42,
      43,
      50,
      51
    ])
    ..aOM<HelloRequest>(1, _omitFieldNames ? '' : 'hello',
        subBuilder: HelloRequest.$_createMessage)
    ..aOM<GetSnapshotRequest>(2, _omitFieldNames ? '' : 'getSnapshot',
        subBuilder: GetSnapshotRequest.$_createMessage)
    ..aOM<ConnectRequest>(3, _omitFieldNames ? '' : 'connect',
        subBuilder: ConnectRequest.$_createMessage)
    ..aOM<DisconnectRequest>(4, _omitFieldNames ? '' : 'disconnect',
        subBuilder: DisconnectRequest.$_createMessage)
    ..aOM<ResetErrorRequest>(5, _omitFieldNames ? '' : 'resetError',
        subBuilder: ResetErrorRequest.$_createMessage)
    ..aOM<SubscribeEventsRequest>(6, _omitFieldNames ? '' : 'subscribeEvents',
        subBuilder: SubscribeEventsRequest.$_createMessage)
    ..aOM<AddSubscriptionRequest>(10, _omitFieldNames ? '' : 'addSubscription',
        subBuilder: AddSubscriptionRequest.$_createMessage)
    ..aOM<RefreshSubscriptionRequest>(
        11, _omitFieldNames ? '' : 'refreshSubscription',
        subBuilder: RefreshSubscriptionRequest.$_createMessage)
    ..aOM<DeleteSubscriptionRequest>(
        12, _omitFieldNames ? '' : 'deleteSubscription',
        subBuilder: DeleteSubscriptionRequest.$_createMessage)
    ..aOM<ListServersRequest>(13, _omitFieldNames ? '' : 'listServers',
        subBuilder: ListServersRequest.$_createMessage)
    ..aOM<SelectServerRequest>(14, _omitFieldNames ? '' : 'selectServer',
        subBuilder: SelectServerRequest.$_createMessage)
    ..aOM<ToggleFavoriteRequest>(15, _omitFieldNames ? '' : 'toggleFavorite',
        subBuilder: ToggleFavoriteRequest.$_createMessage)
    ..aOM<PingServersRequest>(16, _omitFieldNames ? '' : 'pingServers',
        subBuilder: PingServersRequest.$_createMessage)
    ..aOM<CancelPingRequest>(17, _omitFieldNames ? '' : 'cancelPing',
        subBuilder: CancelPingRequest.$_createMessage)
    ..aOM<SetActiveSubscriptionRequest>(
        18, _omitFieldNames ? '' : 'setActiveSubscription',
        subBuilder: SetActiveSubscriptionRequest.$_createMessage)
    ..aOM<AddManualServerRequest>(19, _omitFieldNames ? '' : 'addManualServer',
        subBuilder: AddManualServerRequest.$_createMessage)
    ..aOM<GetSettingsRequest>(20, _omitFieldNames ? '' : 'getSettings',
        subBuilder: GetSettingsRequest.$_createMessage)
    ..aOM<SetSettingsRequest>(21, _omitFieldNames ? '' : 'setSettings',
        subBuilder: SetSettingsRequest.$_createMessage)
    ..aOM<ResetHwidRequest>(22, _omitFieldNames ? '' : 'resetHwid',
        subBuilder: ResetHwidRequest.$_createMessage)
    ..aOM<TestRouteRequest>(23, _omitFieldNames ? '' : 'testRoute',
        subBuilder: TestRouteRequest.$_createMessage)
    ..aOM<DeleteManualServerRequest>(
        24, _omitFieldNames ? '' : 'deleteManualServer',
        subBuilder: DeleteManualServerRequest.$_createMessage)
    ..aOM<ExportSettingsBackupRequest>(
        25, _omitFieldNames ? '' : 'exportSettingsBackup',
        subBuilder: ExportSettingsBackupRequest.$_createMessage)
    ..aOM<ImportSettingsBackupRequest>(
        26, _omitFieldNames ? '' : 'importSettingsBackup',
        subBuilder: ImportSettingsBackupRequest.$_createMessage)
    ..aOM<GetZapretStatusRequest>(30, _omitFieldNames ? '' : 'getZapretStatus',
        subBuilder: GetZapretStatusRequest.$_createMessage)
    ..aOM<SetZapretConfigRequest>(31, _omitFieldNames ? '' : 'setZapretConfig',
        subBuilder: SetZapretConfigRequest.$_createMessage)
    ..aOM<InstallOrUpdateZapretRequest>(
        32, _omitFieldNames ? '' : 'installOrUpdateZapret',
        subBuilder: InstallOrUpdateZapretRequest.$_createMessage)
    ..aOM<RollbackZapretRequest>(33, _omitFieldNames ? '' : 'rollbackZapret',
        subBuilder: RollbackZapretRequest.$_createMessage)
    ..aOM<ReadZapretUserListRequest>(
        34, _omitFieldNames ? '' : 'readZapretUserList',
        subBuilder: ReadZapretUserListRequest.$_createMessage)
    ..aOM<WriteZapretUserListRequest>(
        35, _omitFieldNames ? '' : 'writeZapretUserList',
        subBuilder: WriteZapretUserListRequest.$_createMessage)
    ..aOM<StartZapretAutoProbeRequest>(
        36, _omitFieldNames ? '' : 'startZapretAutoProbe',
        subBuilder: StartZapretAutoProbeRequest.$_createMessage)
    ..aOM<CancelStepOperationRequest>(
        37, _omitFieldNames ? '' : 'cancelStepOperation',
        subBuilder: CancelStepOperationRequest.$_createMessage)
    ..aOM<ClearDiscordCacheRequest>(
        38, _omitFieldNames ? '' : 'clearDiscordCache',
        subBuilder: ClearDiscordCacheRequest.$_createMessage)
    ..aOM<StartDiagnosticsRequest>(
        40, _omitFieldNames ? '' : 'startDiagnostics',
        subBuilder: StartDiagnosticsRequest.$_createMessage)
    ..aOM<GetTimelineRequest>(41, _omitFieldNames ? '' : 'getTimeline',
        subBuilder: GetTimelineRequest.$_createMessage)
    ..aOM<ResetNetworkRequest>(42, _omitFieldNames ? '' : 'resetNetwork',
        subBuilder: ResetNetworkRequest.$_createMessage)
    ..aOM<ExportDiagnosticsRequest>(
        43, _omitFieldNames ? '' : 'exportDiagnostics',
        subBuilder: ExportDiagnosticsRequest.$_createMessage)
    ..aOM<CheckUpdateRequest>(50, _omitFieldNames ? '' : 'checkUpdate',
        subBuilder: CheckUpdateRequest.$_createMessage)
    ..aOM<DownloadUpdateRequest>(51, _omitFieldNames ? '' : 'downloadUpdate',
        subBuilder: DownloadUpdateRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineRequest copyWith(void Function(EngineRequest) updates) =>
      super.copyWith((message) => updates(message as EngineRequest))
          as EngineRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineRequest() / EngineRequest.new instead')
  static EngineRequest create() => EngineRequest._();
  static $pb.GeneratedMessage $_createMessage() => EngineRequest._();
  @$core.override
  EngineRequest createEmptyInstance() => EngineRequest._();
  @$core.pragma('dart2js:noInline')
  static EngineRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineRequest>(
          EngineRequest.$_createMessage);
  static EngineRequest? _defaultInstance;

  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(50)
  @$pb.TagNumber(51)
  EngineRequest_Method whichMethod() =>
      _EngineRequest_MethodByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(50)
  @$pb.TagNumber(51)
  void clearMethod() => $_clearField($_whichOneof(0));

  /// Lifecycle & state
  @$pb.TagNumber(1)
  HelloRequest get hello => $_getN(0);
  @$pb.TagNumber(1)
  set hello(HelloRequest value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasHello() => $_has(0);
  @$pb.TagNumber(1)
  void clearHello() => $_clearField(1);
  @$pb.TagNumber(1)
  HelloRequest ensureHello() => $_ensure(0);

  @$pb.TagNumber(2)
  GetSnapshotRequest get getSnapshot => $_getN(1);
  @$pb.TagNumber(2)
  set getSnapshot(GetSnapshotRequest value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasGetSnapshot() => $_has(1);
  @$pb.TagNumber(2)
  void clearGetSnapshot() => $_clearField(2);
  @$pb.TagNumber(2)
  GetSnapshotRequest ensureGetSnapshot() => $_ensure(1);

  @$pb.TagNumber(3)
  ConnectRequest get connect => $_getN(2);
  @$pb.TagNumber(3)
  set connect(ConnectRequest value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasConnect() => $_has(2);
  @$pb.TagNumber(3)
  void clearConnect() => $_clearField(3);
  @$pb.TagNumber(3)
  ConnectRequest ensureConnect() => $_ensure(2);

  @$pb.TagNumber(4)
  DisconnectRequest get disconnect => $_getN(3);
  @$pb.TagNumber(4)
  set disconnect(DisconnectRequest value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasDisconnect() => $_has(3);
  @$pb.TagNumber(4)
  void clearDisconnect() => $_clearField(4);
  @$pb.TagNumber(4)
  DisconnectRequest ensureDisconnect() => $_ensure(3);

  @$pb.TagNumber(5)
  ResetErrorRequest get resetError => $_getN(4);
  @$pb.TagNumber(5)
  set resetError(ResetErrorRequest value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasResetError() => $_has(4);
  @$pb.TagNumber(5)
  void clearResetError() => $_clearField(5);
  @$pb.TagNumber(5)
  ResetErrorRequest ensureResetError() => $_ensure(4);

  @$pb.TagNumber(6)
  SubscribeEventsRequest get subscribeEvents => $_getN(5);
  @$pb.TagNumber(6)
  set subscribeEvents(SubscribeEventsRequest value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasSubscribeEvents() => $_has(5);
  @$pb.TagNumber(6)
  void clearSubscribeEvents() => $_clearField(6);
  @$pb.TagNumber(6)
  SubscribeEventsRequest ensureSubscribeEvents() => $_ensure(5);

  /// Subscription, servers & ping
  @$pb.TagNumber(10)
  AddSubscriptionRequest get addSubscription => $_getN(6);
  @$pb.TagNumber(10)
  set addSubscription(AddSubscriptionRequest value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasAddSubscription() => $_has(6);
  @$pb.TagNumber(10)
  void clearAddSubscription() => $_clearField(10);
  @$pb.TagNumber(10)
  AddSubscriptionRequest ensureAddSubscription() => $_ensure(6);

  @$pb.TagNumber(11)
  RefreshSubscriptionRequest get refreshSubscription => $_getN(7);
  @$pb.TagNumber(11)
  set refreshSubscription(RefreshSubscriptionRequest value) =>
      $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasRefreshSubscription() => $_has(7);
  @$pb.TagNumber(11)
  void clearRefreshSubscription() => $_clearField(11);
  @$pb.TagNumber(11)
  RefreshSubscriptionRequest ensureRefreshSubscription() => $_ensure(7);

  @$pb.TagNumber(12)
  DeleteSubscriptionRequest get deleteSubscription => $_getN(8);
  @$pb.TagNumber(12)
  set deleteSubscription(DeleteSubscriptionRequest value) =>
      $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasDeleteSubscription() => $_has(8);
  @$pb.TagNumber(12)
  void clearDeleteSubscription() => $_clearField(12);
  @$pb.TagNumber(12)
  DeleteSubscriptionRequest ensureDeleteSubscription() => $_ensure(8);

  @$pb.TagNumber(13)
  ListServersRequest get listServers => $_getN(9);
  @$pb.TagNumber(13)
  set listServers(ListServersRequest value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasListServers() => $_has(9);
  @$pb.TagNumber(13)
  void clearListServers() => $_clearField(13);
  @$pb.TagNumber(13)
  ListServersRequest ensureListServers() => $_ensure(9);

  @$pb.TagNumber(14)
  SelectServerRequest get selectServer => $_getN(10);
  @$pb.TagNumber(14)
  set selectServer(SelectServerRequest value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasSelectServer() => $_has(10);
  @$pb.TagNumber(14)
  void clearSelectServer() => $_clearField(14);
  @$pb.TagNumber(14)
  SelectServerRequest ensureSelectServer() => $_ensure(10);

  @$pb.TagNumber(15)
  ToggleFavoriteRequest get toggleFavorite => $_getN(11);
  @$pb.TagNumber(15)
  set toggleFavorite(ToggleFavoriteRequest value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasToggleFavorite() => $_has(11);
  @$pb.TagNumber(15)
  void clearToggleFavorite() => $_clearField(15);
  @$pb.TagNumber(15)
  ToggleFavoriteRequest ensureToggleFavorite() => $_ensure(11);

  @$pb.TagNumber(16)
  PingServersRequest get pingServers => $_getN(12);
  @$pb.TagNumber(16)
  set pingServers(PingServersRequest value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasPingServers() => $_has(12);
  @$pb.TagNumber(16)
  void clearPingServers() => $_clearField(16);
  @$pb.TagNumber(16)
  PingServersRequest ensurePingServers() => $_ensure(12);

  @$pb.TagNumber(17)
  CancelPingRequest get cancelPing => $_getN(13);
  @$pb.TagNumber(17)
  set cancelPing(CancelPingRequest value) => $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasCancelPing() => $_has(13);
  @$pb.TagNumber(17)
  void clearCancelPing() => $_clearField(17);
  @$pb.TagNumber(17)
  CancelPingRequest ensureCancelPing() => $_ensure(13);

  @$pb.TagNumber(18)
  SetActiveSubscriptionRequest get setActiveSubscription => $_getN(14);
  @$pb.TagNumber(18)
  set setActiveSubscription(SetActiveSubscriptionRequest value) =>
      $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasSetActiveSubscription() => $_has(14);
  @$pb.TagNumber(18)
  void clearSetActiveSubscription() => $_clearField(18);
  @$pb.TagNumber(18)
  SetActiveSubscriptionRequest ensureSetActiveSubscription() => $_ensure(14);

  @$pb.TagNumber(19)
  AddManualServerRequest get addManualServer => $_getN(15);
  @$pb.TagNumber(19)
  set addManualServer(AddManualServerRequest value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasAddManualServer() => $_has(15);
  @$pb.TagNumber(19)
  void clearAddManualServer() => $_clearField(19);
  @$pb.TagNumber(19)
  AddManualServerRequest ensureAddManualServer() => $_ensure(15);

  /// Settings, rules, HWID & route test
  @$pb.TagNumber(20)
  GetSettingsRequest get getSettings => $_getN(16);
  @$pb.TagNumber(20)
  set getSettings(GetSettingsRequest value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasGetSettings() => $_has(16);
  @$pb.TagNumber(20)
  void clearGetSettings() => $_clearField(20);
  @$pb.TagNumber(20)
  GetSettingsRequest ensureGetSettings() => $_ensure(16);

  @$pb.TagNumber(21)
  SetSettingsRequest get setSettings => $_getN(17);
  @$pb.TagNumber(21)
  set setSettings(SetSettingsRequest value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasSetSettings() => $_has(17);
  @$pb.TagNumber(21)
  void clearSetSettings() => $_clearField(21);
  @$pb.TagNumber(21)
  SetSettingsRequest ensureSetSettings() => $_ensure(17);

  @$pb.TagNumber(22)
  ResetHwidRequest get resetHwid => $_getN(18);
  @$pb.TagNumber(22)
  set resetHwid(ResetHwidRequest value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasResetHwid() => $_has(18);
  @$pb.TagNumber(22)
  void clearResetHwid() => $_clearField(22);
  @$pb.TagNumber(22)
  ResetHwidRequest ensureResetHwid() => $_ensure(18);

  @$pb.TagNumber(23)
  TestRouteRequest get testRoute => $_getN(19);
  @$pb.TagNumber(23)
  set testRoute(TestRouteRequest value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasTestRoute() => $_has(19);
  @$pb.TagNumber(23)
  void clearTestRoute() => $_clearField(23);
  @$pb.TagNumber(23)
  TestRouteRequest ensureTestRoute() => $_ensure(19);

  @$pb.TagNumber(24)
  DeleteManualServerRequest get deleteManualServer => $_getN(20);
  @$pb.TagNumber(24)
  set deleteManualServer(DeleteManualServerRequest value) =>
      $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasDeleteManualServer() => $_has(20);
  @$pb.TagNumber(24)
  void clearDeleteManualServer() => $_clearField(24);
  @$pb.TagNumber(24)
  DeleteManualServerRequest ensureDeleteManualServer() => $_ensure(20);

  @$pb.TagNumber(25)
  ExportSettingsBackupRequest get exportSettingsBackup => $_getN(21);
  @$pb.TagNumber(25)
  set exportSettingsBackup(ExportSettingsBackupRequest value) =>
      $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasExportSettingsBackup() => $_has(21);
  @$pb.TagNumber(25)
  void clearExportSettingsBackup() => $_clearField(25);
  @$pb.TagNumber(25)
  ExportSettingsBackupRequest ensureExportSettingsBackup() => $_ensure(21);

  @$pb.TagNumber(26)
  ImportSettingsBackupRequest get importSettingsBackup => $_getN(22);
  @$pb.TagNumber(26)
  set importSettingsBackup(ImportSettingsBackupRequest value) =>
      $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasImportSettingsBackup() => $_has(22);
  @$pb.TagNumber(26)
  void clearImportSettingsBackup() => $_clearField(26);
  @$pb.TagNumber(26)
  ImportSettingsBackupRequest ensureImportSettingsBackup() => $_ensure(22);

  /// Zapret (Windows)
  @$pb.TagNumber(30)
  GetZapretStatusRequest get getZapretStatus => $_getN(23);
  @$pb.TagNumber(30)
  set getZapretStatus(GetZapretStatusRequest value) => $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasGetZapretStatus() => $_has(23);
  @$pb.TagNumber(30)
  void clearGetZapretStatus() => $_clearField(30);
  @$pb.TagNumber(30)
  GetZapretStatusRequest ensureGetZapretStatus() => $_ensure(23);

  @$pb.TagNumber(31)
  SetZapretConfigRequest get setZapretConfig => $_getN(24);
  @$pb.TagNumber(31)
  set setZapretConfig(SetZapretConfigRequest value) => $_setField(31, value);
  @$pb.TagNumber(31)
  $core.bool hasSetZapretConfig() => $_has(24);
  @$pb.TagNumber(31)
  void clearSetZapretConfig() => $_clearField(31);
  @$pb.TagNumber(31)
  SetZapretConfigRequest ensureSetZapretConfig() => $_ensure(24);

  @$pb.TagNumber(32)
  InstallOrUpdateZapretRequest get installOrUpdateZapret => $_getN(25);
  @$pb.TagNumber(32)
  set installOrUpdateZapret(InstallOrUpdateZapretRequest value) =>
      $_setField(32, value);
  @$pb.TagNumber(32)
  $core.bool hasInstallOrUpdateZapret() => $_has(25);
  @$pb.TagNumber(32)
  void clearInstallOrUpdateZapret() => $_clearField(32);
  @$pb.TagNumber(32)
  InstallOrUpdateZapretRequest ensureInstallOrUpdateZapret() => $_ensure(25);

  @$pb.TagNumber(33)
  RollbackZapretRequest get rollbackZapret => $_getN(26);
  @$pb.TagNumber(33)
  set rollbackZapret(RollbackZapretRequest value) => $_setField(33, value);
  @$pb.TagNumber(33)
  $core.bool hasRollbackZapret() => $_has(26);
  @$pb.TagNumber(33)
  void clearRollbackZapret() => $_clearField(33);
  @$pb.TagNumber(33)
  RollbackZapretRequest ensureRollbackZapret() => $_ensure(26);

  @$pb.TagNumber(34)
  ReadZapretUserListRequest get readZapretUserList => $_getN(27);
  @$pb.TagNumber(34)
  set readZapretUserList(ReadZapretUserListRequest value) =>
      $_setField(34, value);
  @$pb.TagNumber(34)
  $core.bool hasReadZapretUserList() => $_has(27);
  @$pb.TagNumber(34)
  void clearReadZapretUserList() => $_clearField(34);
  @$pb.TagNumber(34)
  ReadZapretUserListRequest ensureReadZapretUserList() => $_ensure(27);

  @$pb.TagNumber(35)
  WriteZapretUserListRequest get writeZapretUserList => $_getN(28);
  @$pb.TagNumber(35)
  set writeZapretUserList(WriteZapretUserListRequest value) =>
      $_setField(35, value);
  @$pb.TagNumber(35)
  $core.bool hasWriteZapretUserList() => $_has(28);
  @$pb.TagNumber(35)
  void clearWriteZapretUserList() => $_clearField(35);
  @$pb.TagNumber(35)
  WriteZapretUserListRequest ensureWriteZapretUserList() => $_ensure(28);

  @$pb.TagNumber(36)
  StartZapretAutoProbeRequest get startZapretAutoProbe => $_getN(29);
  @$pb.TagNumber(36)
  set startZapretAutoProbe(StartZapretAutoProbeRequest value) =>
      $_setField(36, value);
  @$pb.TagNumber(36)
  $core.bool hasStartZapretAutoProbe() => $_has(29);
  @$pb.TagNumber(36)
  void clearStartZapretAutoProbe() => $_clearField(36);
  @$pb.TagNumber(36)
  StartZapretAutoProbeRequest ensureStartZapretAutoProbe() => $_ensure(29);

  @$pb.TagNumber(37)
  CancelStepOperationRequest get cancelStepOperation => $_getN(30);
  @$pb.TagNumber(37)
  set cancelStepOperation(CancelStepOperationRequest value) =>
      $_setField(37, value);
  @$pb.TagNumber(37)
  $core.bool hasCancelStepOperation() => $_has(30);
  @$pb.TagNumber(37)
  void clearCancelStepOperation() => $_clearField(37);
  @$pb.TagNumber(37)
  CancelStepOperationRequest ensureCancelStepOperation() => $_ensure(30);

  @$pb.TagNumber(38)
  ClearDiscordCacheRequest get clearDiscordCache => $_getN(31);
  @$pb.TagNumber(38)
  set clearDiscordCache(ClearDiscordCacheRequest value) =>
      $_setField(38, value);
  @$pb.TagNumber(38)
  $core.bool hasClearDiscordCache() => $_has(31);
  @$pb.TagNumber(38)
  void clearClearDiscordCache() => $_clearField(38);
  @$pb.TagNumber(38)
  ClearDiscordCacheRequest ensureClearDiscordCache() => $_ensure(31);

  /// Diagnostics, timeline, network reset & export
  @$pb.TagNumber(40)
  StartDiagnosticsRequest get startDiagnostics => $_getN(32);
  @$pb.TagNumber(40)
  set startDiagnostics(StartDiagnosticsRequest value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasStartDiagnostics() => $_has(32);
  @$pb.TagNumber(40)
  void clearStartDiagnostics() => $_clearField(40);
  @$pb.TagNumber(40)
  StartDiagnosticsRequest ensureStartDiagnostics() => $_ensure(32);

  @$pb.TagNumber(41)
  GetTimelineRequest get getTimeline => $_getN(33);
  @$pb.TagNumber(41)
  set getTimeline(GetTimelineRequest value) => $_setField(41, value);
  @$pb.TagNumber(41)
  $core.bool hasGetTimeline() => $_has(33);
  @$pb.TagNumber(41)
  void clearGetTimeline() => $_clearField(41);
  @$pb.TagNumber(41)
  GetTimelineRequest ensureGetTimeline() => $_ensure(33);

  @$pb.TagNumber(42)
  ResetNetworkRequest get resetNetwork => $_getN(34);
  @$pb.TagNumber(42)
  set resetNetwork(ResetNetworkRequest value) => $_setField(42, value);
  @$pb.TagNumber(42)
  $core.bool hasResetNetwork() => $_has(34);
  @$pb.TagNumber(42)
  void clearResetNetwork() => $_clearField(42);
  @$pb.TagNumber(42)
  ResetNetworkRequest ensureResetNetwork() => $_ensure(34);

  @$pb.TagNumber(43)
  ExportDiagnosticsRequest get exportDiagnostics => $_getN(35);
  @$pb.TagNumber(43)
  set exportDiagnostics(ExportDiagnosticsRequest value) =>
      $_setField(43, value);
  @$pb.TagNumber(43)
  $core.bool hasExportDiagnostics() => $_has(35);
  @$pb.TagNumber(43)
  void clearExportDiagnostics() => $_clearField(43);
  @$pb.TagNumber(43)
  ExportDiagnosticsRequest ensureExportDiagnostics() => $_ensure(35);

  /// Updates
  @$pb.TagNumber(50)
  CheckUpdateRequest get checkUpdate => $_getN(36);
  @$pb.TagNumber(50)
  set checkUpdate(CheckUpdateRequest value) => $_setField(50, value);
  @$pb.TagNumber(50)
  $core.bool hasCheckUpdate() => $_has(36);
  @$pb.TagNumber(50)
  void clearCheckUpdate() => $_clearField(50);
  @$pb.TagNumber(50)
  CheckUpdateRequest ensureCheckUpdate() => $_ensure(36);

  @$pb.TagNumber(51)
  DownloadUpdateRequest get downloadUpdate => $_getN(37);
  @$pb.TagNumber(51)
  set downloadUpdate(DownloadUpdateRequest value) => $_setField(51, value);
  @$pb.TagNumber(51)
  $core.bool hasDownloadUpdate() => $_has(37);
  @$pb.TagNumber(51)
  void clearDownloadUpdate() => $_clearField(51);
  @$pb.TagNumber(51)
  DownloadUpdateRequest ensureDownloadUpdate() => $_ensure(37);
}

enum EngineResponse_Result {
  error,
  hello,
  getSnapshot,
  connect,
  disconnect,
  resetError,
  subscribeEvents,
  addSubscription,
  refreshSubscription,
  deleteSubscription,
  listServers,
  selectServer,
  toggleFavorite,
  pingServers,
  cancelPing,
  setActiveSubscription,
  addManualServer,
  getSettings,
  setSettings,
  resetHwid,
  testRoute,
  deleteManualServer,
  exportSettingsBackup,
  importSettingsBackup,
  getZapretStatus,
  setZapretConfig,
  installOrUpdateZapret,
  rollbackZapret,
  readZapretUserList,
  writeZapretUserList,
  startZapretAutoProbe,
  cancelStepOperation,
  clearDiscordCache,
  startDiagnostics,
  getTimeline,
  resetNetwork,
  exportDiagnostics,
  checkUpdate,
  downloadUpdate,
  notSet
}

class EngineResponse extends $pb.GeneratedMessage {
  factory EngineResponse({
    RpcError? error,
    HelloResponse? hello,
    GetSnapshotResponse? getSnapshot,
    ConnectResponse? connect,
    DisconnectResponse? disconnect,
    ResetErrorResponse? resetError,
    SubscribeEventsResponse? subscribeEvents,
    AddSubscriptionResponse? addSubscription,
    RefreshSubscriptionResponse? refreshSubscription,
    DeleteSubscriptionResponse? deleteSubscription,
    ListServersResponse? listServers,
    SelectServerResponse? selectServer,
    ToggleFavoriteResponse? toggleFavorite,
    PingServersResponse? pingServers,
    CancelPingResponse? cancelPing,
    SetActiveSubscriptionResponse? setActiveSubscription,
    AddManualServerResponse? addManualServer,
    GetSettingsResponse? getSettings,
    SetSettingsResponse? setSettings,
    ResetHwidResponse? resetHwid,
    TestRouteResponse? testRoute,
    DeleteManualServerResponse? deleteManualServer,
    ExportSettingsBackupResponse? exportSettingsBackup,
    ImportSettingsBackupResponse? importSettingsBackup,
    GetZapretStatusResponse? getZapretStatus,
    SetZapretConfigResponse? setZapretConfig,
    InstallOrUpdateZapretResponse? installOrUpdateZapret,
    RollbackZapretResponse? rollbackZapret,
    ReadZapretUserListResponse? readZapretUserList,
    WriteZapretUserListResponse? writeZapretUserList,
    StartZapretAutoProbeResponse? startZapretAutoProbe,
    CancelStepOperationResponse? cancelStepOperation,
    ClearDiscordCacheResponse? clearDiscordCache,
    StartDiagnosticsResponse? startDiagnostics,
    GetTimelineResponse? getTimeline,
    ResetNetworkResponse? resetNetwork,
    ExportDiagnosticsResponse? exportDiagnostics,
    CheckUpdateResponse? checkUpdate,
    DownloadUpdateResponse? downloadUpdate,
  }) {
    final result = EngineResponse._();
    if (error != null) result.error = error;
    if (hello != null) result.hello = hello;
    if (getSnapshot != null) result.getSnapshot = getSnapshot;
    if (connect != null) result.connect = connect;
    if (disconnect != null) result.disconnect = disconnect;
    if (resetError != null) result.resetError = resetError;
    if (subscribeEvents != null) result.subscribeEvents = subscribeEvents;
    if (addSubscription != null) result.addSubscription = addSubscription;
    if (refreshSubscription != null)
      result.refreshSubscription = refreshSubscription;
    if (deleteSubscription != null)
      result.deleteSubscription = deleteSubscription;
    if (listServers != null) result.listServers = listServers;
    if (selectServer != null) result.selectServer = selectServer;
    if (toggleFavorite != null) result.toggleFavorite = toggleFavorite;
    if (pingServers != null) result.pingServers = pingServers;
    if (cancelPing != null) result.cancelPing = cancelPing;
    if (setActiveSubscription != null)
      result.setActiveSubscription = setActiveSubscription;
    if (addManualServer != null) result.addManualServer = addManualServer;
    if (getSettings != null) result.getSettings = getSettings;
    if (setSettings != null) result.setSettings = setSettings;
    if (resetHwid != null) result.resetHwid = resetHwid;
    if (testRoute != null) result.testRoute = testRoute;
    if (deleteManualServer != null)
      result.deleteManualServer = deleteManualServer;
    if (exportSettingsBackup != null)
      result.exportSettingsBackup = exportSettingsBackup;
    if (importSettingsBackup != null)
      result.importSettingsBackup = importSettingsBackup;
    if (getZapretStatus != null) result.getZapretStatus = getZapretStatus;
    if (setZapretConfig != null) result.setZapretConfig = setZapretConfig;
    if (installOrUpdateZapret != null)
      result.installOrUpdateZapret = installOrUpdateZapret;
    if (rollbackZapret != null) result.rollbackZapret = rollbackZapret;
    if (readZapretUserList != null)
      result.readZapretUserList = readZapretUserList;
    if (writeZapretUserList != null)
      result.writeZapretUserList = writeZapretUserList;
    if (startZapretAutoProbe != null)
      result.startZapretAutoProbe = startZapretAutoProbe;
    if (cancelStepOperation != null)
      result.cancelStepOperation = cancelStepOperation;
    if (clearDiscordCache != null) result.clearDiscordCache = clearDiscordCache;
    if (startDiagnostics != null) result.startDiagnostics = startDiagnostics;
    if (getTimeline != null) result.getTimeline = getTimeline;
    if (resetNetwork != null) result.resetNetwork = resetNetwork;
    if (exportDiagnostics != null) result.exportDiagnostics = exportDiagnostics;
    if (checkUpdate != null) result.checkUpdate = checkUpdate;
    if (downloadUpdate != null) result.downloadUpdate = downloadUpdate;
    return result;
  }

  EngineResponse._();

  factory EngineResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineResponse()..mergeFromBuffer(data, registry);
  factory EngineResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineResponse()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EngineResponse_Result>
      _EngineResponse_ResultByTag = {
    1: EngineResponse_Result.error,
    2: EngineResponse_Result.hello,
    3: EngineResponse_Result.getSnapshot,
    4: EngineResponse_Result.connect,
    5: EngineResponse_Result.disconnect,
    6: EngineResponse_Result.resetError,
    7: EngineResponse_Result.subscribeEvents,
    10: EngineResponse_Result.addSubscription,
    11: EngineResponse_Result.refreshSubscription,
    12: EngineResponse_Result.deleteSubscription,
    13: EngineResponse_Result.listServers,
    14: EngineResponse_Result.selectServer,
    15: EngineResponse_Result.toggleFavorite,
    16: EngineResponse_Result.pingServers,
    17: EngineResponse_Result.cancelPing,
    18: EngineResponse_Result.setActiveSubscription,
    19: EngineResponse_Result.addManualServer,
    20: EngineResponse_Result.getSettings,
    21: EngineResponse_Result.setSettings,
    22: EngineResponse_Result.resetHwid,
    23: EngineResponse_Result.testRoute,
    24: EngineResponse_Result.deleteManualServer,
    25: EngineResponse_Result.exportSettingsBackup,
    26: EngineResponse_Result.importSettingsBackup,
    30: EngineResponse_Result.getZapretStatus,
    31: EngineResponse_Result.setZapretConfig,
    32: EngineResponse_Result.installOrUpdateZapret,
    33: EngineResponse_Result.rollbackZapret,
    34: EngineResponse_Result.readZapretUserList,
    35: EngineResponse_Result.writeZapretUserList,
    36: EngineResponse_Result.startZapretAutoProbe,
    37: EngineResponse_Result.cancelStepOperation,
    38: EngineResponse_Result.clearDiscordCache,
    40: EngineResponse_Result.startDiagnostics,
    41: EngineResponse_Result.getTimeline,
    42: EngineResponse_Result.resetNetwork,
    43: EngineResponse_Result.exportDiagnostics,
    50: EngineResponse_Result.checkUpdate,
    51: EngineResponse_Result.downloadUpdate,
    0: EngineResponse_Result.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EngineResponse.$_createMessage)
    ..oo(0, [
      1,
      2,
      3,
      4,
      5,
      6,
      7,
      10,
      11,
      12,
      13,
      14,
      15,
      16,
      17,
      18,
      19,
      20,
      21,
      22,
      23,
      24,
      25,
      26,
      30,
      31,
      32,
      33,
      34,
      35,
      36,
      37,
      38,
      40,
      41,
      42,
      43,
      50,
      51
    ])
    ..aOM<RpcError>(1, _omitFieldNames ? '' : 'error',
        subBuilder: RpcError.$_createMessage)
    ..aOM<HelloResponse>(2, _omitFieldNames ? '' : 'hello',
        subBuilder: HelloResponse.$_createMessage)
    ..aOM<GetSnapshotResponse>(3, _omitFieldNames ? '' : 'getSnapshot',
        subBuilder: GetSnapshotResponse.$_createMessage)
    ..aOM<ConnectResponse>(4, _omitFieldNames ? '' : 'connect',
        subBuilder: ConnectResponse.$_createMessage)
    ..aOM<DisconnectResponse>(5, _omitFieldNames ? '' : 'disconnect',
        subBuilder: DisconnectResponse.$_createMessage)
    ..aOM<ResetErrorResponse>(6, _omitFieldNames ? '' : 'resetError',
        subBuilder: ResetErrorResponse.$_createMessage)
    ..aOM<SubscribeEventsResponse>(7, _omitFieldNames ? '' : 'subscribeEvents',
        subBuilder: SubscribeEventsResponse.$_createMessage)
    ..aOM<AddSubscriptionResponse>(10, _omitFieldNames ? '' : 'addSubscription',
        subBuilder: AddSubscriptionResponse.$_createMessage)
    ..aOM<RefreshSubscriptionResponse>(
        11, _omitFieldNames ? '' : 'refreshSubscription',
        subBuilder: RefreshSubscriptionResponse.$_createMessage)
    ..aOM<DeleteSubscriptionResponse>(
        12, _omitFieldNames ? '' : 'deleteSubscription',
        subBuilder: DeleteSubscriptionResponse.$_createMessage)
    ..aOM<ListServersResponse>(13, _omitFieldNames ? '' : 'listServers',
        subBuilder: ListServersResponse.$_createMessage)
    ..aOM<SelectServerResponse>(14, _omitFieldNames ? '' : 'selectServer',
        subBuilder: SelectServerResponse.$_createMessage)
    ..aOM<ToggleFavoriteResponse>(15, _omitFieldNames ? '' : 'toggleFavorite',
        subBuilder: ToggleFavoriteResponse.$_createMessage)
    ..aOM<PingServersResponse>(16, _omitFieldNames ? '' : 'pingServers',
        subBuilder: PingServersResponse.$_createMessage)
    ..aOM<CancelPingResponse>(17, _omitFieldNames ? '' : 'cancelPing',
        subBuilder: CancelPingResponse.$_createMessage)
    ..aOM<SetActiveSubscriptionResponse>(
        18, _omitFieldNames ? '' : 'setActiveSubscription',
        subBuilder: SetActiveSubscriptionResponse.$_createMessage)
    ..aOM<AddManualServerResponse>(19, _omitFieldNames ? '' : 'addManualServer',
        subBuilder: AddManualServerResponse.$_createMessage)
    ..aOM<GetSettingsResponse>(20, _omitFieldNames ? '' : 'getSettings',
        subBuilder: GetSettingsResponse.$_createMessage)
    ..aOM<SetSettingsResponse>(21, _omitFieldNames ? '' : 'setSettings',
        subBuilder: SetSettingsResponse.$_createMessage)
    ..aOM<ResetHwidResponse>(22, _omitFieldNames ? '' : 'resetHwid',
        subBuilder: ResetHwidResponse.$_createMessage)
    ..aOM<TestRouteResponse>(23, _omitFieldNames ? '' : 'testRoute',
        subBuilder: TestRouteResponse.$_createMessage)
    ..aOM<DeleteManualServerResponse>(
        24, _omitFieldNames ? '' : 'deleteManualServer',
        subBuilder: DeleteManualServerResponse.$_createMessage)
    ..aOM<ExportSettingsBackupResponse>(
        25, _omitFieldNames ? '' : 'exportSettingsBackup',
        subBuilder: ExportSettingsBackupResponse.$_createMessage)
    ..aOM<ImportSettingsBackupResponse>(
        26, _omitFieldNames ? '' : 'importSettingsBackup',
        subBuilder: ImportSettingsBackupResponse.$_createMessage)
    ..aOM<GetZapretStatusResponse>(30, _omitFieldNames ? '' : 'getZapretStatus',
        subBuilder: GetZapretStatusResponse.$_createMessage)
    ..aOM<SetZapretConfigResponse>(31, _omitFieldNames ? '' : 'setZapretConfig',
        subBuilder: SetZapretConfigResponse.$_createMessage)
    ..aOM<InstallOrUpdateZapretResponse>(
        32, _omitFieldNames ? '' : 'installOrUpdateZapret',
        subBuilder: InstallOrUpdateZapretResponse.$_createMessage)
    ..aOM<RollbackZapretResponse>(33, _omitFieldNames ? '' : 'rollbackZapret',
        subBuilder: RollbackZapretResponse.$_createMessage)
    ..aOM<ReadZapretUserListResponse>(
        34, _omitFieldNames ? '' : 'readZapretUserList',
        subBuilder: ReadZapretUserListResponse.$_createMessage)
    ..aOM<WriteZapretUserListResponse>(
        35, _omitFieldNames ? '' : 'writeZapretUserList',
        subBuilder: WriteZapretUserListResponse.$_createMessage)
    ..aOM<StartZapretAutoProbeResponse>(
        36, _omitFieldNames ? '' : 'startZapretAutoProbe',
        subBuilder: StartZapretAutoProbeResponse.$_createMessage)
    ..aOM<CancelStepOperationResponse>(
        37, _omitFieldNames ? '' : 'cancelStepOperation',
        subBuilder: CancelStepOperationResponse.$_createMessage)
    ..aOM<ClearDiscordCacheResponse>(
        38, _omitFieldNames ? '' : 'clearDiscordCache',
        subBuilder: ClearDiscordCacheResponse.$_createMessage)
    ..aOM<StartDiagnosticsResponse>(
        40, _omitFieldNames ? '' : 'startDiagnostics',
        subBuilder: StartDiagnosticsResponse.$_createMessage)
    ..aOM<GetTimelineResponse>(41, _omitFieldNames ? '' : 'getTimeline',
        subBuilder: GetTimelineResponse.$_createMessage)
    ..aOM<ResetNetworkResponse>(42, _omitFieldNames ? '' : 'resetNetwork',
        subBuilder: ResetNetworkResponse.$_createMessage)
    ..aOM<ExportDiagnosticsResponse>(
        43, _omitFieldNames ? '' : 'exportDiagnostics',
        subBuilder: ExportDiagnosticsResponse.$_createMessage)
    ..aOM<CheckUpdateResponse>(50, _omitFieldNames ? '' : 'checkUpdate',
        subBuilder: CheckUpdateResponse.$_createMessage)
    ..aOM<DownloadUpdateResponse>(51, _omitFieldNames ? '' : 'downloadUpdate',
        subBuilder: DownloadUpdateResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineResponse copyWith(void Function(EngineResponse) updates) =>
      super.copyWith((message) => updates(message as EngineResponse))
          as EngineResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineResponse() / EngineResponse.new instead')
  static EngineResponse create() => EngineResponse._();
  static $pb.GeneratedMessage $_createMessage() => EngineResponse._();
  @$core.override
  EngineResponse createEmptyInstance() => EngineResponse._();
  @$core.pragma('dart2js:noInline')
  static EngineResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineResponse>(
          EngineResponse.$_createMessage);
  static EngineResponse? _defaultInstance;

  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(50)
  @$pb.TagNumber(51)
  EngineResponse_Result whichResult() =>
      _EngineResponse_ResultByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(50)
  @$pb.TagNumber(51)
  void clearResult() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  RpcError get error => $_getN(0);
  @$pb.TagNumber(1)
  set error(RpcError value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasError() => $_has(0);
  @$pb.TagNumber(1)
  void clearError() => $_clearField(1);
  @$pb.TagNumber(1)
  RpcError ensureError() => $_ensure(0);

  /// Lifecycle & state
  @$pb.TagNumber(2)
  HelloResponse get hello => $_getN(1);
  @$pb.TagNumber(2)
  set hello(HelloResponse value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasHello() => $_has(1);
  @$pb.TagNumber(2)
  void clearHello() => $_clearField(2);
  @$pb.TagNumber(2)
  HelloResponse ensureHello() => $_ensure(1);

  @$pb.TagNumber(3)
  GetSnapshotResponse get getSnapshot => $_getN(2);
  @$pb.TagNumber(3)
  set getSnapshot(GetSnapshotResponse value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasGetSnapshot() => $_has(2);
  @$pb.TagNumber(3)
  void clearGetSnapshot() => $_clearField(3);
  @$pb.TagNumber(3)
  GetSnapshotResponse ensureGetSnapshot() => $_ensure(2);

  @$pb.TagNumber(4)
  ConnectResponse get connect => $_getN(3);
  @$pb.TagNumber(4)
  set connect(ConnectResponse value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasConnect() => $_has(3);
  @$pb.TagNumber(4)
  void clearConnect() => $_clearField(4);
  @$pb.TagNumber(4)
  ConnectResponse ensureConnect() => $_ensure(3);

  @$pb.TagNumber(5)
  DisconnectResponse get disconnect => $_getN(4);
  @$pb.TagNumber(5)
  set disconnect(DisconnectResponse value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasDisconnect() => $_has(4);
  @$pb.TagNumber(5)
  void clearDisconnect() => $_clearField(5);
  @$pb.TagNumber(5)
  DisconnectResponse ensureDisconnect() => $_ensure(4);

  @$pb.TagNumber(6)
  ResetErrorResponse get resetError => $_getN(5);
  @$pb.TagNumber(6)
  set resetError(ResetErrorResponse value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasResetError() => $_has(5);
  @$pb.TagNumber(6)
  void clearResetError() => $_clearField(6);
  @$pb.TagNumber(6)
  ResetErrorResponse ensureResetError() => $_ensure(5);

  @$pb.TagNumber(7)
  SubscribeEventsResponse get subscribeEvents => $_getN(6);
  @$pb.TagNumber(7)
  set subscribeEvents(SubscribeEventsResponse value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasSubscribeEvents() => $_has(6);
  @$pb.TagNumber(7)
  void clearSubscribeEvents() => $_clearField(7);
  @$pb.TagNumber(7)
  SubscribeEventsResponse ensureSubscribeEvents() => $_ensure(6);

  /// Subscription, servers & ping
  @$pb.TagNumber(10)
  AddSubscriptionResponse get addSubscription => $_getN(7);
  @$pb.TagNumber(10)
  set addSubscription(AddSubscriptionResponse value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasAddSubscription() => $_has(7);
  @$pb.TagNumber(10)
  void clearAddSubscription() => $_clearField(10);
  @$pb.TagNumber(10)
  AddSubscriptionResponse ensureAddSubscription() => $_ensure(7);

  @$pb.TagNumber(11)
  RefreshSubscriptionResponse get refreshSubscription => $_getN(8);
  @$pb.TagNumber(11)
  set refreshSubscription(RefreshSubscriptionResponse value) =>
      $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasRefreshSubscription() => $_has(8);
  @$pb.TagNumber(11)
  void clearRefreshSubscription() => $_clearField(11);
  @$pb.TagNumber(11)
  RefreshSubscriptionResponse ensureRefreshSubscription() => $_ensure(8);

  @$pb.TagNumber(12)
  DeleteSubscriptionResponse get deleteSubscription => $_getN(9);
  @$pb.TagNumber(12)
  set deleteSubscription(DeleteSubscriptionResponse value) =>
      $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasDeleteSubscription() => $_has(9);
  @$pb.TagNumber(12)
  void clearDeleteSubscription() => $_clearField(12);
  @$pb.TagNumber(12)
  DeleteSubscriptionResponse ensureDeleteSubscription() => $_ensure(9);

  @$pb.TagNumber(13)
  ListServersResponse get listServers => $_getN(10);
  @$pb.TagNumber(13)
  set listServers(ListServersResponse value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasListServers() => $_has(10);
  @$pb.TagNumber(13)
  void clearListServers() => $_clearField(13);
  @$pb.TagNumber(13)
  ListServersResponse ensureListServers() => $_ensure(10);

  @$pb.TagNumber(14)
  SelectServerResponse get selectServer => $_getN(11);
  @$pb.TagNumber(14)
  set selectServer(SelectServerResponse value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasSelectServer() => $_has(11);
  @$pb.TagNumber(14)
  void clearSelectServer() => $_clearField(14);
  @$pb.TagNumber(14)
  SelectServerResponse ensureSelectServer() => $_ensure(11);

  @$pb.TagNumber(15)
  ToggleFavoriteResponse get toggleFavorite => $_getN(12);
  @$pb.TagNumber(15)
  set toggleFavorite(ToggleFavoriteResponse value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasToggleFavorite() => $_has(12);
  @$pb.TagNumber(15)
  void clearToggleFavorite() => $_clearField(15);
  @$pb.TagNumber(15)
  ToggleFavoriteResponse ensureToggleFavorite() => $_ensure(12);

  @$pb.TagNumber(16)
  PingServersResponse get pingServers => $_getN(13);
  @$pb.TagNumber(16)
  set pingServers(PingServersResponse value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasPingServers() => $_has(13);
  @$pb.TagNumber(16)
  void clearPingServers() => $_clearField(16);
  @$pb.TagNumber(16)
  PingServersResponse ensurePingServers() => $_ensure(13);

  @$pb.TagNumber(17)
  CancelPingResponse get cancelPing => $_getN(14);
  @$pb.TagNumber(17)
  set cancelPing(CancelPingResponse value) => $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasCancelPing() => $_has(14);
  @$pb.TagNumber(17)
  void clearCancelPing() => $_clearField(17);
  @$pb.TagNumber(17)
  CancelPingResponse ensureCancelPing() => $_ensure(14);

  @$pb.TagNumber(18)
  SetActiveSubscriptionResponse get setActiveSubscription => $_getN(15);
  @$pb.TagNumber(18)
  set setActiveSubscription(SetActiveSubscriptionResponse value) =>
      $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasSetActiveSubscription() => $_has(15);
  @$pb.TagNumber(18)
  void clearSetActiveSubscription() => $_clearField(18);
  @$pb.TagNumber(18)
  SetActiveSubscriptionResponse ensureSetActiveSubscription() => $_ensure(15);

  @$pb.TagNumber(19)
  AddManualServerResponse get addManualServer => $_getN(16);
  @$pb.TagNumber(19)
  set addManualServer(AddManualServerResponse value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasAddManualServer() => $_has(16);
  @$pb.TagNumber(19)
  void clearAddManualServer() => $_clearField(19);
  @$pb.TagNumber(19)
  AddManualServerResponse ensureAddManualServer() => $_ensure(16);

  /// Settings, rules, HWID & route test
  @$pb.TagNumber(20)
  GetSettingsResponse get getSettings => $_getN(17);
  @$pb.TagNumber(20)
  set getSettings(GetSettingsResponse value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasGetSettings() => $_has(17);
  @$pb.TagNumber(20)
  void clearGetSettings() => $_clearField(20);
  @$pb.TagNumber(20)
  GetSettingsResponse ensureGetSettings() => $_ensure(17);

  @$pb.TagNumber(21)
  SetSettingsResponse get setSettings => $_getN(18);
  @$pb.TagNumber(21)
  set setSettings(SetSettingsResponse value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasSetSettings() => $_has(18);
  @$pb.TagNumber(21)
  void clearSetSettings() => $_clearField(21);
  @$pb.TagNumber(21)
  SetSettingsResponse ensureSetSettings() => $_ensure(18);

  @$pb.TagNumber(22)
  ResetHwidResponse get resetHwid => $_getN(19);
  @$pb.TagNumber(22)
  set resetHwid(ResetHwidResponse value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasResetHwid() => $_has(19);
  @$pb.TagNumber(22)
  void clearResetHwid() => $_clearField(22);
  @$pb.TagNumber(22)
  ResetHwidResponse ensureResetHwid() => $_ensure(19);

  @$pb.TagNumber(23)
  TestRouteResponse get testRoute => $_getN(20);
  @$pb.TagNumber(23)
  set testRoute(TestRouteResponse value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasTestRoute() => $_has(20);
  @$pb.TagNumber(23)
  void clearTestRoute() => $_clearField(23);
  @$pb.TagNumber(23)
  TestRouteResponse ensureTestRoute() => $_ensure(20);

  @$pb.TagNumber(24)
  DeleteManualServerResponse get deleteManualServer => $_getN(21);
  @$pb.TagNumber(24)
  set deleteManualServer(DeleteManualServerResponse value) =>
      $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasDeleteManualServer() => $_has(21);
  @$pb.TagNumber(24)
  void clearDeleteManualServer() => $_clearField(24);
  @$pb.TagNumber(24)
  DeleteManualServerResponse ensureDeleteManualServer() => $_ensure(21);

  @$pb.TagNumber(25)
  ExportSettingsBackupResponse get exportSettingsBackup => $_getN(22);
  @$pb.TagNumber(25)
  set exportSettingsBackup(ExportSettingsBackupResponse value) =>
      $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasExportSettingsBackup() => $_has(22);
  @$pb.TagNumber(25)
  void clearExportSettingsBackup() => $_clearField(25);
  @$pb.TagNumber(25)
  ExportSettingsBackupResponse ensureExportSettingsBackup() => $_ensure(22);

  @$pb.TagNumber(26)
  ImportSettingsBackupResponse get importSettingsBackup => $_getN(23);
  @$pb.TagNumber(26)
  set importSettingsBackup(ImportSettingsBackupResponse value) =>
      $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasImportSettingsBackup() => $_has(23);
  @$pb.TagNumber(26)
  void clearImportSettingsBackup() => $_clearField(26);
  @$pb.TagNumber(26)
  ImportSettingsBackupResponse ensureImportSettingsBackup() => $_ensure(23);

  /// Zapret (Windows)
  @$pb.TagNumber(30)
  GetZapretStatusResponse get getZapretStatus => $_getN(24);
  @$pb.TagNumber(30)
  set getZapretStatus(GetZapretStatusResponse value) => $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasGetZapretStatus() => $_has(24);
  @$pb.TagNumber(30)
  void clearGetZapretStatus() => $_clearField(30);
  @$pb.TagNumber(30)
  GetZapretStatusResponse ensureGetZapretStatus() => $_ensure(24);

  @$pb.TagNumber(31)
  SetZapretConfigResponse get setZapretConfig => $_getN(25);
  @$pb.TagNumber(31)
  set setZapretConfig(SetZapretConfigResponse value) => $_setField(31, value);
  @$pb.TagNumber(31)
  $core.bool hasSetZapretConfig() => $_has(25);
  @$pb.TagNumber(31)
  void clearSetZapretConfig() => $_clearField(31);
  @$pb.TagNumber(31)
  SetZapretConfigResponse ensureSetZapretConfig() => $_ensure(25);

  @$pb.TagNumber(32)
  InstallOrUpdateZapretResponse get installOrUpdateZapret => $_getN(26);
  @$pb.TagNumber(32)
  set installOrUpdateZapret(InstallOrUpdateZapretResponse value) =>
      $_setField(32, value);
  @$pb.TagNumber(32)
  $core.bool hasInstallOrUpdateZapret() => $_has(26);
  @$pb.TagNumber(32)
  void clearInstallOrUpdateZapret() => $_clearField(32);
  @$pb.TagNumber(32)
  InstallOrUpdateZapretResponse ensureInstallOrUpdateZapret() => $_ensure(26);

  @$pb.TagNumber(33)
  RollbackZapretResponse get rollbackZapret => $_getN(27);
  @$pb.TagNumber(33)
  set rollbackZapret(RollbackZapretResponse value) => $_setField(33, value);
  @$pb.TagNumber(33)
  $core.bool hasRollbackZapret() => $_has(27);
  @$pb.TagNumber(33)
  void clearRollbackZapret() => $_clearField(33);
  @$pb.TagNumber(33)
  RollbackZapretResponse ensureRollbackZapret() => $_ensure(27);

  @$pb.TagNumber(34)
  ReadZapretUserListResponse get readZapretUserList => $_getN(28);
  @$pb.TagNumber(34)
  set readZapretUserList(ReadZapretUserListResponse value) =>
      $_setField(34, value);
  @$pb.TagNumber(34)
  $core.bool hasReadZapretUserList() => $_has(28);
  @$pb.TagNumber(34)
  void clearReadZapretUserList() => $_clearField(34);
  @$pb.TagNumber(34)
  ReadZapretUserListResponse ensureReadZapretUserList() => $_ensure(28);

  @$pb.TagNumber(35)
  WriteZapretUserListResponse get writeZapretUserList => $_getN(29);
  @$pb.TagNumber(35)
  set writeZapretUserList(WriteZapretUserListResponse value) =>
      $_setField(35, value);
  @$pb.TagNumber(35)
  $core.bool hasWriteZapretUserList() => $_has(29);
  @$pb.TagNumber(35)
  void clearWriteZapretUserList() => $_clearField(35);
  @$pb.TagNumber(35)
  WriteZapretUserListResponse ensureWriteZapretUserList() => $_ensure(29);

  @$pb.TagNumber(36)
  StartZapretAutoProbeResponse get startZapretAutoProbe => $_getN(30);
  @$pb.TagNumber(36)
  set startZapretAutoProbe(StartZapretAutoProbeResponse value) =>
      $_setField(36, value);
  @$pb.TagNumber(36)
  $core.bool hasStartZapretAutoProbe() => $_has(30);
  @$pb.TagNumber(36)
  void clearStartZapretAutoProbe() => $_clearField(36);
  @$pb.TagNumber(36)
  StartZapretAutoProbeResponse ensureStartZapretAutoProbe() => $_ensure(30);

  @$pb.TagNumber(37)
  CancelStepOperationResponse get cancelStepOperation => $_getN(31);
  @$pb.TagNumber(37)
  set cancelStepOperation(CancelStepOperationResponse value) =>
      $_setField(37, value);
  @$pb.TagNumber(37)
  $core.bool hasCancelStepOperation() => $_has(31);
  @$pb.TagNumber(37)
  void clearCancelStepOperation() => $_clearField(37);
  @$pb.TagNumber(37)
  CancelStepOperationResponse ensureCancelStepOperation() => $_ensure(31);

  @$pb.TagNumber(38)
  ClearDiscordCacheResponse get clearDiscordCache => $_getN(32);
  @$pb.TagNumber(38)
  set clearDiscordCache(ClearDiscordCacheResponse value) =>
      $_setField(38, value);
  @$pb.TagNumber(38)
  $core.bool hasClearDiscordCache() => $_has(32);
  @$pb.TagNumber(38)
  void clearClearDiscordCache() => $_clearField(38);
  @$pb.TagNumber(38)
  ClearDiscordCacheResponse ensureClearDiscordCache() => $_ensure(32);

  /// Diagnostics, timeline, network reset & export
  @$pb.TagNumber(40)
  StartDiagnosticsResponse get startDiagnostics => $_getN(33);
  @$pb.TagNumber(40)
  set startDiagnostics(StartDiagnosticsResponse value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasStartDiagnostics() => $_has(33);
  @$pb.TagNumber(40)
  void clearStartDiagnostics() => $_clearField(40);
  @$pb.TagNumber(40)
  StartDiagnosticsResponse ensureStartDiagnostics() => $_ensure(33);

  @$pb.TagNumber(41)
  GetTimelineResponse get getTimeline => $_getN(34);
  @$pb.TagNumber(41)
  set getTimeline(GetTimelineResponse value) => $_setField(41, value);
  @$pb.TagNumber(41)
  $core.bool hasGetTimeline() => $_has(34);
  @$pb.TagNumber(41)
  void clearGetTimeline() => $_clearField(41);
  @$pb.TagNumber(41)
  GetTimelineResponse ensureGetTimeline() => $_ensure(34);

  @$pb.TagNumber(42)
  ResetNetworkResponse get resetNetwork => $_getN(35);
  @$pb.TagNumber(42)
  set resetNetwork(ResetNetworkResponse value) => $_setField(42, value);
  @$pb.TagNumber(42)
  $core.bool hasResetNetwork() => $_has(35);
  @$pb.TagNumber(42)
  void clearResetNetwork() => $_clearField(42);
  @$pb.TagNumber(42)
  ResetNetworkResponse ensureResetNetwork() => $_ensure(35);

  @$pb.TagNumber(43)
  ExportDiagnosticsResponse get exportDiagnostics => $_getN(36);
  @$pb.TagNumber(43)
  set exportDiagnostics(ExportDiagnosticsResponse value) =>
      $_setField(43, value);
  @$pb.TagNumber(43)
  $core.bool hasExportDiagnostics() => $_has(36);
  @$pb.TagNumber(43)
  void clearExportDiagnostics() => $_clearField(43);
  @$pb.TagNumber(43)
  ExportDiagnosticsResponse ensureExportDiagnostics() => $_ensure(36);

  /// Updates
  @$pb.TagNumber(50)
  CheckUpdateResponse get checkUpdate => $_getN(37);
  @$pb.TagNumber(50)
  set checkUpdate(CheckUpdateResponse value) => $_setField(50, value);
  @$pb.TagNumber(50)
  $core.bool hasCheckUpdate() => $_has(37);
  @$pb.TagNumber(50)
  void clearCheckUpdate() => $_clearField(50);
  @$pb.TagNumber(50)
  CheckUpdateResponse ensureCheckUpdate() => $_ensure(37);

  @$pb.TagNumber(51)
  DownloadUpdateResponse get downloadUpdate => $_getN(38);
  @$pb.TagNumber(51)
  set downloadUpdate(DownloadUpdateResponse value) => $_setField(51, value);
  @$pb.TagNumber(51)
  $core.bool hasDownloadUpdate() => $_has(38);
  @$pb.TagNumber(51)
  void clearDownloadUpdate() => $_clearField(51);
  @$pb.TagNumber(51)
  DownloadUpdateResponse ensureDownloadUpdate() => $_ensure(38);
}

class NetworkFingerprint extends $pb.GeneratedMessage {
  factory NetworkFingerprint({
    $core.String? fingerprintId,
    NetworkTransportType? transport,
    $core.String? interfaceName,
    $core.String? ssidHint,
    $core.String? countryCode,
    $core.String? asn,
  }) {
    final result = NetworkFingerprint._();
    if (fingerprintId != null) result.fingerprintId = fingerprintId;
    if (transport != null) result.transport = transport;
    if (interfaceName != null) result.interfaceName = interfaceName;
    if (ssidHint != null) result.ssidHint = ssidHint;
    if (countryCode != null) result.countryCode = countryCode;
    if (asn != null) result.asn = asn;
    return result;
  }

  NetworkFingerprint._();

  factory NetworkFingerprint.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetworkFingerprint()..mergeFromBuffer(data, registry);
  factory NetworkFingerprint.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetworkFingerprint()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NetworkFingerprint',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: NetworkFingerprint.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'fingerprintId')
    ..aE<NetworkTransportType>(2, _omitFieldNames ? '' : 'transport',
        enumValues: NetworkTransportType.values)
    ..aOS(3, _omitFieldNames ? '' : 'interfaceName')
    ..aOS(4, _omitFieldNames ? '' : 'ssidHint')
    ..aOS(5, _omitFieldNames ? '' : 'countryCode')
    ..aOS(6, _omitFieldNames ? '' : 'asn')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetworkFingerprint clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetworkFingerprint copyWith(void Function(NetworkFingerprint) updates) =>
      super.copyWith((message) => updates(message as NetworkFingerprint))
          as NetworkFingerprint;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use NetworkFingerprint() / NetworkFingerprint.new instead')
  static NetworkFingerprint create() => NetworkFingerprint._();
  static $pb.GeneratedMessage $_createMessage() => NetworkFingerprint._();
  @$core.override
  NetworkFingerprint createEmptyInstance() => NetworkFingerprint._();
  @$core.pragma('dart2js:noInline')
  static NetworkFingerprint getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<NetworkFingerprint>(
          NetworkFingerprint.$_createMessage);
  static NetworkFingerprint? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get fingerprintId => $_getSZ(0);
  @$pb.TagNumber(1)
  set fingerprintId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFingerprintId() => $_has(0);
  @$pb.TagNumber(1)
  void clearFingerprintId() => $_clearField(1);

  @$pb.TagNumber(2)
  NetworkTransportType get transport => $_getN(1);
  @$pb.TagNumber(2)
  set transport(NetworkTransportType value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasTransport() => $_has(1);
  @$pb.TagNumber(2)
  void clearTransport() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get interfaceName => $_getSZ(2);
  @$pb.TagNumber(3)
  set interfaceName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasInterfaceName() => $_has(2);
  @$pb.TagNumber(3)
  void clearInterfaceName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get ssidHint => $_getSZ(3);
  @$pb.TagNumber(4)
  set ssidHint($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSsidHint() => $_has(3);
  @$pb.TagNumber(4)
  void clearSsidHint() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get countryCode => $_getSZ(4);
  @$pb.TagNumber(5)
  set countryCode($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCountryCode() => $_has(4);
  @$pb.TagNumber(5)
  void clearCountryCode() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get asn => $_getSZ(5);
  @$pb.TagNumber(6)
  set asn($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAsn() => $_has(5);
  @$pb.TagNumber(6)
  void clearAsn() => $_clearField(6);
}

class WatchdogAutoSwitch extends $pb.GeneratedMessage {
  factory WatchdogAutoSwitch({
    $fixnum.Int64? switchedAtUnixMs,
    WatchdogAutoSwitchKind? kind,
    $core.String? fromEntryId,
    $core.String? toEntryId,
    $core.String? fromNodeTag,
    $core.String? toNodeTag,
    ReasonCode? reasonCode,
  }) {
    final result = WatchdogAutoSwitch._();
    if (switchedAtUnixMs != null) result.switchedAtUnixMs = switchedAtUnixMs;
    if (kind != null) result.kind = kind;
    if (fromEntryId != null) result.fromEntryId = fromEntryId;
    if (toEntryId != null) result.toEntryId = toEntryId;
    if (fromNodeTag != null) result.fromNodeTag = fromNodeTag;
    if (toNodeTag != null) result.toNodeTag = toNodeTag;
    if (reasonCode != null) result.reasonCode = reasonCode;
    return result;
  }

  WatchdogAutoSwitch._();

  factory WatchdogAutoSwitch.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WatchdogAutoSwitch()..mergeFromBuffer(data, registry);
  factory WatchdogAutoSwitch.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WatchdogAutoSwitch()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'WatchdogAutoSwitch',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: WatchdogAutoSwitch.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'switchedAtUnixMs')
    ..aE<WatchdogAutoSwitchKind>(2, _omitFieldNames ? '' : 'kind',
        enumValues: WatchdogAutoSwitchKind.values)
    ..aOS(3, _omitFieldNames ? '' : 'fromEntryId')
    ..aOS(4, _omitFieldNames ? '' : 'toEntryId')
    ..aOS(5, _omitFieldNames ? '' : 'fromNodeTag')
    ..aOS(6, _omitFieldNames ? '' : 'toNodeTag')
    ..aE<ReasonCode>(7, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WatchdogAutoSwitch clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WatchdogAutoSwitch copyWith(void Function(WatchdogAutoSwitch) updates) =>
      super.copyWith((message) => updates(message as WatchdogAutoSwitch))
          as WatchdogAutoSwitch;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use WatchdogAutoSwitch() / WatchdogAutoSwitch.new instead')
  static WatchdogAutoSwitch create() => WatchdogAutoSwitch._();
  static $pb.GeneratedMessage $_createMessage() => WatchdogAutoSwitch._();
  @$core.override
  WatchdogAutoSwitch createEmptyInstance() => WatchdogAutoSwitch._();
  @$core.pragma('dart2js:noInline')
  static WatchdogAutoSwitch getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<WatchdogAutoSwitch>(
          WatchdogAutoSwitch.$_createMessage);
  static WatchdogAutoSwitch? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get switchedAtUnixMs => $_getI64(0);
  @$pb.TagNumber(1)
  set switchedAtUnixMs($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSwitchedAtUnixMs() => $_has(0);
  @$pb.TagNumber(1)
  void clearSwitchedAtUnixMs() => $_clearField(1);

  @$pb.TagNumber(2)
  WatchdogAutoSwitchKind get kind => $_getN(1);
  @$pb.TagNumber(2)
  set kind(WatchdogAutoSwitchKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get fromEntryId => $_getSZ(2);
  @$pb.TagNumber(3)
  set fromEntryId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasFromEntryId() => $_has(2);
  @$pb.TagNumber(3)
  void clearFromEntryId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get toEntryId => $_getSZ(3);
  @$pb.TagNumber(4)
  set toEntryId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasToEntryId() => $_has(3);
  @$pb.TagNumber(4)
  void clearToEntryId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get fromNodeTag => $_getSZ(4);
  @$pb.TagNumber(5)
  set fromNodeTag($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasFromNodeTag() => $_has(4);
  @$pb.TagNumber(5)
  void clearFromNodeTag() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get toNodeTag => $_getSZ(5);
  @$pb.TagNumber(6)
  set toNodeTag($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasToNodeTag() => $_has(5);
  @$pb.TagNumber(6)
  void clearToNodeTag() => $_clearField(6);

  @$pb.TagNumber(7)
  ReasonCode get reasonCode => $_getN(6);
  @$pb.TagNumber(7)
  set reasonCode(ReasonCode value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasReasonCode() => $_has(6);
  @$pb.TagNumber(7)
  void clearReasonCode() => $_clearField(7);
}

class ZapretReserveStrategy extends $pb.GeneratedMessage {
  factory ZapretReserveStrategy({
    $core.String? strategyId,
    $core.int? score,
    $fixnum.Int64? latencyMs,
    $fixnum.Int64? verifiedAtUnixMs,
    $fixnum.Int64? expiresAtUnixMs,
  }) {
    final result = ZapretReserveStrategy._();
    if (strategyId != null) result.strategyId = strategyId;
    if (score != null) result.score = score;
    if (latencyMs != null) result.latencyMs = latencyMs;
    if (verifiedAtUnixMs != null) result.verifiedAtUnixMs = verifiedAtUnixMs;
    if (expiresAtUnixMs != null) result.expiresAtUnixMs = expiresAtUnixMs;
    return result;
  }

  ZapretReserveStrategy._();

  factory ZapretReserveStrategy.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretReserveStrategy()..mergeFromBuffer(data, registry);
  factory ZapretReserveStrategy.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretReserveStrategy()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretReserveStrategy',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretReserveStrategy.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'strategyId')
    ..aI(2, _omitFieldNames ? '' : 'score')
    ..aInt64(3, _omitFieldNames ? '' : 'latencyMs')
    ..aInt64(4, _omitFieldNames ? '' : 'verifiedAtUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'expiresAtUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretReserveStrategy clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretReserveStrategy copyWith(
          void Function(ZapretReserveStrategy) updates) =>
      super.copyWith((message) => updates(message as ZapretReserveStrategy))
          as ZapretReserveStrategy;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ZapretReserveStrategy() / ZapretReserveStrategy.new instead')
  static ZapretReserveStrategy create() => ZapretReserveStrategy._();
  static $pb.GeneratedMessage $_createMessage() => ZapretReserveStrategy._();
  @$core.override
  ZapretReserveStrategy createEmptyInstance() => ZapretReserveStrategy._();
  @$core.pragma('dart2js:noInline')
  static ZapretReserveStrategy getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ZapretReserveStrategy>(
          ZapretReserveStrategy.$_createMessage);
  static ZapretReserveStrategy? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get strategyId => $_getSZ(0);
  @$pb.TagNumber(1)
  set strategyId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStrategyId() => $_has(0);
  @$pb.TagNumber(1)
  void clearStrategyId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get score => $_getIZ(1);
  @$pb.TagNumber(2)
  set score($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasScore() => $_has(1);
  @$pb.TagNumber(2)
  void clearScore() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get latencyMs => $_getI64(2);
  @$pb.TagNumber(3)
  set latencyMs($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLatencyMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearLatencyMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get verifiedAtUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set verifiedAtUnixMs($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasVerifiedAtUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearVerifiedAtUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get expiresAtUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set expiresAtUnixMs($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasExpiresAtUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpiresAtUnixMs() => $_clearField(5);
}

class ZapretQuarantinedStrategy extends $pb.GeneratedMessage {
  factory ZapretQuarantinedStrategy({
    $core.String? strategyId,
    $fixnum.Int64? untilUnixMs,
    $core.int? strikes,
    $core.String? reason,
  }) {
    final result = ZapretQuarantinedStrategy._();
    if (strategyId != null) result.strategyId = strategyId;
    if (untilUnixMs != null) result.untilUnixMs = untilUnixMs;
    if (strikes != null) result.strikes = strikes;
    if (reason != null) result.reason = reason;
    return result;
  }

  ZapretQuarantinedStrategy._();

  factory ZapretQuarantinedStrategy.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretQuarantinedStrategy()..mergeFromBuffer(data, registry);
  factory ZapretQuarantinedStrategy.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretQuarantinedStrategy()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretQuarantinedStrategy',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretQuarantinedStrategy.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'strategyId')
    ..aInt64(2, _omitFieldNames ? '' : 'untilUnixMs')
    ..aI(3, _omitFieldNames ? '' : 'strikes', fieldType: $pb.PbFieldType.OU3)
    ..aOS(4, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretQuarantinedStrategy clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretQuarantinedStrategy copyWith(
          void Function(ZapretQuarantinedStrategy) updates) =>
      super.copyWith((message) => updates(message as ZapretQuarantinedStrategy))
          as ZapretQuarantinedStrategy;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ZapretQuarantinedStrategy() / ZapretQuarantinedStrategy.new instead')
  static ZapretQuarantinedStrategy create() => ZapretQuarantinedStrategy._();
  static $pb.GeneratedMessage $_createMessage() =>
      ZapretQuarantinedStrategy._();
  @$core.override
  ZapretQuarantinedStrategy createEmptyInstance() =>
      ZapretQuarantinedStrategy._();
  @$core.pragma('dart2js:noInline')
  static ZapretQuarantinedStrategy getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ZapretQuarantinedStrategy>(
          ZapretQuarantinedStrategy.$_createMessage);
  static ZapretQuarantinedStrategy? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get strategyId => $_getSZ(0);
  @$pb.TagNumber(1)
  set strategyId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStrategyId() => $_has(0);
  @$pb.TagNumber(1)
  void clearStrategyId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get untilUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set untilUnixMs($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUntilUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearUntilUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get strikes => $_getIZ(2);
  @$pb.TagNumber(3)
  set strikes($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStrikes() => $_has(2);
  @$pb.TagNumber(3)
  void clearStrikes() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get reason => $_getSZ(3);
  @$pb.TagNumber(4)
  set reason($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasReason() => $_has(3);
  @$pb.TagNumber(4)
  void clearReason() => $_clearField(4);
}

class ZapretSwitchRecord extends $pb.GeneratedMessage {
  factory ZapretSwitchRecord({
    $fixnum.Int64? timestampUnixMs,
    ZapretWatchdogEventKind? kind,
    $core.String? fromStrategyId,
    $core.String? toStrategyId,
    $core.String? reason,
    $fixnum.Int64? latencyMs,
  }) {
    final result = ZapretSwitchRecord._();
    if (timestampUnixMs != null) result.timestampUnixMs = timestampUnixMs;
    if (kind != null) result.kind = kind;
    if (fromStrategyId != null) result.fromStrategyId = fromStrategyId;
    if (toStrategyId != null) result.toStrategyId = toStrategyId;
    if (reason != null) result.reason = reason;
    if (latencyMs != null) result.latencyMs = latencyMs;
    return result;
  }

  ZapretSwitchRecord._();

  factory ZapretSwitchRecord.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretSwitchRecord()..mergeFromBuffer(data, registry);
  factory ZapretSwitchRecord.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretSwitchRecord()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretSwitchRecord',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretSwitchRecord.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'timestampUnixMs')
    ..aE<ZapretWatchdogEventKind>(2, _omitFieldNames ? '' : 'kind',
        enumValues: ZapretWatchdogEventKind.values)
    ..aOS(3, _omitFieldNames ? '' : 'fromStrategyId')
    ..aOS(4, _omitFieldNames ? '' : 'toStrategyId')
    ..aOS(5, _omitFieldNames ? '' : 'reason')
    ..aInt64(6, _omitFieldNames ? '' : 'latencyMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretSwitchRecord clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretSwitchRecord copyWith(void Function(ZapretSwitchRecord) updates) =>
      super.copyWith((message) => updates(message as ZapretSwitchRecord))
          as ZapretSwitchRecord;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ZapretSwitchRecord() / ZapretSwitchRecord.new instead')
  static ZapretSwitchRecord create() => ZapretSwitchRecord._();
  static $pb.GeneratedMessage $_createMessage() => ZapretSwitchRecord._();
  @$core.override
  ZapretSwitchRecord createEmptyInstance() => ZapretSwitchRecord._();
  @$core.pragma('dart2js:noInline')
  static ZapretSwitchRecord getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ZapretSwitchRecord>(
          ZapretSwitchRecord.$_createMessage);
  static ZapretSwitchRecord? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get timestampUnixMs => $_getI64(0);
  @$pb.TagNumber(1)
  set timestampUnixMs($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTimestampUnixMs() => $_has(0);
  @$pb.TagNumber(1)
  void clearTimestampUnixMs() => $_clearField(1);

  @$pb.TagNumber(2)
  ZapretWatchdogEventKind get kind => $_getN(1);
  @$pb.TagNumber(2)
  set kind(ZapretWatchdogEventKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get fromStrategyId => $_getSZ(2);
  @$pb.TagNumber(3)
  set fromStrategyId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasFromStrategyId() => $_has(2);
  @$pb.TagNumber(3)
  void clearFromStrategyId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get toStrategyId => $_getSZ(3);
  @$pb.TagNumber(4)
  set toStrategyId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasToStrategyId() => $_has(3);
  @$pb.TagNumber(4)
  void clearToStrategyId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get reason => $_getSZ(4);
  @$pb.TagNumber(5)
  set reason($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasReason() => $_has(4);
  @$pb.TagNumber(5)
  void clearReason() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get latencyMs => $_getI64(5);
  @$pb.TagNumber(6)
  set latencyMs($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasLatencyMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearLatencyMs() => $_clearField(6);
}

class ZapretWatchdogStatus extends $pb.GeneratedMessage {
  factory ZapretWatchdogStatus({
    $core.bool? active,
    $core.String? activeStrategyId,
    $core.bool? manualMode,
    $core.Iterable<ZapretReserveStrategy>? reserves,
    $fixnum.Int64? reserveTtlMs,
    $fixnum.Int64? reserveUpdatedAtUnixMs,
    $fixnum.Int64? reserveExpiresAtUnixMs,
    ZapretReserveUnavailableReason? reserveUnavailableReason,
    $fixnum.Int64? lastHealthCheckUnixMs,
    $core.bool? lastHealthCheckPassed,
    $fixnum.Int64? lastAutoProbeAtUnixMs,
    $fixnum.Int64? nextHealthCheckUnixMs,
    $core.int? quarantinedCount,
    $core.Iterable<ZapretQuarantinedStrategy>? quarantined,
    ZapretSwitchRecord? lastSwitch,
    $core.Iterable<ZapretSwitchRecord>? history,
    $core.String? lastReason,
  }) {
    final result = ZapretWatchdogStatus._();
    if (active != null) result.active = active;
    if (activeStrategyId != null) result.activeStrategyId = activeStrategyId;
    if (manualMode != null) result.manualMode = manualMode;
    if (reserves != null) result.reserves.addAll(reserves);
    if (reserveTtlMs != null) result.reserveTtlMs = reserveTtlMs;
    if (reserveUpdatedAtUnixMs != null)
      result.reserveUpdatedAtUnixMs = reserveUpdatedAtUnixMs;
    if (reserveExpiresAtUnixMs != null)
      result.reserveExpiresAtUnixMs = reserveExpiresAtUnixMs;
    if (reserveUnavailableReason != null)
      result.reserveUnavailableReason = reserveUnavailableReason;
    if (lastHealthCheckUnixMs != null)
      result.lastHealthCheckUnixMs = lastHealthCheckUnixMs;
    if (lastHealthCheckPassed != null)
      result.lastHealthCheckPassed = lastHealthCheckPassed;
    if (lastAutoProbeAtUnixMs != null)
      result.lastAutoProbeAtUnixMs = lastAutoProbeAtUnixMs;
    if (nextHealthCheckUnixMs != null)
      result.nextHealthCheckUnixMs = nextHealthCheckUnixMs;
    if (quarantinedCount != null) result.quarantinedCount = quarantinedCount;
    if (quarantined != null) result.quarantined.addAll(quarantined);
    if (lastSwitch != null) result.lastSwitch = lastSwitch;
    if (history != null) result.history.addAll(history);
    if (lastReason != null) result.lastReason = lastReason;
    return result;
  }

  ZapretWatchdogStatus._();

  factory ZapretWatchdogStatus.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretWatchdogStatus()..mergeFromBuffer(data, registry);
  factory ZapretWatchdogStatus.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretWatchdogStatus()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretWatchdogStatus',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretWatchdogStatus.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'active')
    ..aOS(2, _omitFieldNames ? '' : 'activeStrategyId')
    ..aOB(3, _omitFieldNames ? '' : 'manualMode')
    ..pPM<ZapretReserveStrategy>(4, _omitFieldNames ? '' : 'reserves',
        subBuilder: ZapretReserveStrategy.$_createMessage)
    ..aInt64(5, _omitFieldNames ? '' : 'reserveTtlMs')
    ..aInt64(6, _omitFieldNames ? '' : 'reserveUpdatedAtUnixMs')
    ..aInt64(7, _omitFieldNames ? '' : 'reserveExpiresAtUnixMs')
    ..aE<ZapretReserveUnavailableReason>(
        8, _omitFieldNames ? '' : 'reserveUnavailableReason',
        enumValues: ZapretReserveUnavailableReason.values)
    ..aInt64(9, _omitFieldNames ? '' : 'lastHealthCheckUnixMs')
    ..aOB(10, _omitFieldNames ? '' : 'lastHealthCheckPassed')
    ..aInt64(11, _omitFieldNames ? '' : 'lastAutoProbeAtUnixMs')
    ..aInt64(12, _omitFieldNames ? '' : 'nextHealthCheckUnixMs')
    ..aI(13, _omitFieldNames ? '' : 'quarantinedCount',
        fieldType: $pb.PbFieldType.OU3)
    ..pPM<ZapretQuarantinedStrategy>(14, _omitFieldNames ? '' : 'quarantined',
        subBuilder: ZapretQuarantinedStrategy.$_createMessage)
    ..aOM<ZapretSwitchRecord>(15, _omitFieldNames ? '' : 'lastSwitch',
        subBuilder: ZapretSwitchRecord.$_createMessage)
    ..pPM<ZapretSwitchRecord>(16, _omitFieldNames ? '' : 'history',
        subBuilder: ZapretSwitchRecord.$_createMessage)
    ..aOS(17, _omitFieldNames ? '' : 'lastReason')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretWatchdogStatus clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretWatchdogStatus copyWith(void Function(ZapretWatchdogStatus) updates) =>
      super.copyWith((message) => updates(message as ZapretWatchdogStatus))
          as ZapretWatchdogStatus;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ZapretWatchdogStatus() / ZapretWatchdogStatus.new instead')
  static ZapretWatchdogStatus create() => ZapretWatchdogStatus._();
  static $pb.GeneratedMessage $_createMessage() => ZapretWatchdogStatus._();
  @$core.override
  ZapretWatchdogStatus createEmptyInstance() => ZapretWatchdogStatus._();
  @$core.pragma('dart2js:noInline')
  static ZapretWatchdogStatus getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ZapretWatchdogStatus>(
          ZapretWatchdogStatus.$_createMessage);
  static ZapretWatchdogStatus? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get active => $_getBF(0);
  @$pb.TagNumber(1)
  set active($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasActive() => $_has(0);
  @$pb.TagNumber(1)
  void clearActive() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get activeStrategyId => $_getSZ(1);
  @$pb.TagNumber(2)
  set activeStrategyId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasActiveStrategyId() => $_has(1);
  @$pb.TagNumber(2)
  void clearActiveStrategyId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get manualMode => $_getBF(2);
  @$pb.TagNumber(3)
  set manualMode($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasManualMode() => $_has(2);
  @$pb.TagNumber(3)
  void clearManualMode() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<ZapretReserveStrategy> get reserves => $_getList(3);

  @$pb.TagNumber(5)
  $fixnum.Int64 get reserveTtlMs => $_getI64(4);
  @$pb.TagNumber(5)
  set reserveTtlMs($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasReserveTtlMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearReserveTtlMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get reserveUpdatedAtUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set reserveUpdatedAtUnixMs($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasReserveUpdatedAtUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearReserveUpdatedAtUnixMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get reserveExpiresAtUnixMs => $_getI64(6);
  @$pb.TagNumber(7)
  set reserveExpiresAtUnixMs($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasReserveExpiresAtUnixMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearReserveExpiresAtUnixMs() => $_clearField(7);

  @$pb.TagNumber(8)
  ZapretReserveUnavailableReason get reserveUnavailableReason => $_getN(7);
  @$pb.TagNumber(8)
  set reserveUnavailableReason(ZapretReserveUnavailableReason value) =>
      $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasReserveUnavailableReason() => $_has(7);
  @$pb.TagNumber(8)
  void clearReserveUnavailableReason() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get lastHealthCheckUnixMs => $_getI64(8);
  @$pb.TagNumber(9)
  set lastHealthCheckUnixMs($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasLastHealthCheckUnixMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearLastHealthCheckUnixMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get lastHealthCheckPassed => $_getBF(9);
  @$pb.TagNumber(10)
  set lastHealthCheckPassed($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasLastHealthCheckPassed() => $_has(9);
  @$pb.TagNumber(10)
  void clearLastHealthCheckPassed() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get lastAutoProbeAtUnixMs => $_getI64(10);
  @$pb.TagNumber(11)
  set lastAutoProbeAtUnixMs($fixnum.Int64 value) => $_setInt64(10, value);
  @$pb.TagNumber(11)
  $core.bool hasLastAutoProbeAtUnixMs() => $_has(10);
  @$pb.TagNumber(11)
  void clearLastAutoProbeAtUnixMs() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get nextHealthCheckUnixMs => $_getI64(11);
  @$pb.TagNumber(12)
  set nextHealthCheckUnixMs($fixnum.Int64 value) => $_setInt64(11, value);
  @$pb.TagNumber(12)
  $core.bool hasNextHealthCheckUnixMs() => $_has(11);
  @$pb.TagNumber(12)
  void clearNextHealthCheckUnixMs() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get quarantinedCount => $_getIZ(12);
  @$pb.TagNumber(13)
  set quarantinedCount($core.int value) => $_setUnsignedInt32(12, value);
  @$pb.TagNumber(13)
  $core.bool hasQuarantinedCount() => $_has(12);
  @$pb.TagNumber(13)
  void clearQuarantinedCount() => $_clearField(13);

  @$pb.TagNumber(14)
  $pb.PbList<ZapretQuarantinedStrategy> get quarantined => $_getList(13);

  @$pb.TagNumber(15)
  ZapretSwitchRecord get lastSwitch => $_getN(14);
  @$pb.TagNumber(15)
  set lastSwitch(ZapretSwitchRecord value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasLastSwitch() => $_has(14);
  @$pb.TagNumber(15)
  void clearLastSwitch() => $_clearField(15);
  @$pb.TagNumber(15)
  ZapretSwitchRecord ensureLastSwitch() => $_ensure(14);

  @$pb.TagNumber(16)
  $pb.PbList<ZapretSwitchRecord> get history => $_getList(15);

  @$pb.TagNumber(17)
  $core.String get lastReason => $_getSZ(16);
  @$pb.TagNumber(17)
  set lastReason($core.String value) => $_setString(16, value);
  @$pb.TagNumber(17)
  $core.bool hasLastReason() => $_has(16);
  @$pb.TagNumber(17)
  void clearLastReason() => $_clearField(17);
}

class WatchdogStatus extends $pb.GeneratedMessage {
  factory WatchdogStatus({
    $core.bool? active,
    $core.String? currentNodeTag,
    WatchdogPowerProfile? effectiveProfile,
    WatchdogThresholdsSource? thresholdsSource,
    $core.String? thresholdsError,
    $core.String? standbyNodeTag,
    $fixnum.Int64? standbyTtlMs,
    $fixnum.Int64? standbyUpdatedAtUnixMs,
    $fixnum.Int64? standbyExpiresAtUnixMs,
    WatchdogStandbyUnavailableReason? standbyUnavailableReason,
    $core.int? quarantinedNodesCount,
    WatchdogAutoSwitch? lastAutoSwitch,
    ZapretWatchdogStatus? zapret,
  }) {
    final result = WatchdogStatus._();
    if (active != null) result.active = active;
    if (currentNodeTag != null) result.currentNodeTag = currentNodeTag;
    if (effectiveProfile != null) result.effectiveProfile = effectiveProfile;
    if (thresholdsSource != null) result.thresholdsSource = thresholdsSource;
    if (thresholdsError != null) result.thresholdsError = thresholdsError;
    if (standbyNodeTag != null) result.standbyNodeTag = standbyNodeTag;
    if (standbyTtlMs != null) result.standbyTtlMs = standbyTtlMs;
    if (standbyUpdatedAtUnixMs != null)
      result.standbyUpdatedAtUnixMs = standbyUpdatedAtUnixMs;
    if (standbyExpiresAtUnixMs != null)
      result.standbyExpiresAtUnixMs = standbyExpiresAtUnixMs;
    if (standbyUnavailableReason != null)
      result.standbyUnavailableReason = standbyUnavailableReason;
    if (quarantinedNodesCount != null)
      result.quarantinedNodesCount = quarantinedNodesCount;
    if (lastAutoSwitch != null) result.lastAutoSwitch = lastAutoSwitch;
    if (zapret != null) result.zapret = zapret;
    return result;
  }

  WatchdogStatus._();

  factory WatchdogStatus.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WatchdogStatus()..mergeFromBuffer(data, registry);
  factory WatchdogStatus.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WatchdogStatus()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'WatchdogStatus',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: WatchdogStatus.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'active')
    ..aOS(2, _omitFieldNames ? '' : 'currentNodeTag')
    ..aE<WatchdogPowerProfile>(3, _omitFieldNames ? '' : 'effectiveProfile',
        enumValues: WatchdogPowerProfile.values)
    ..aE<WatchdogThresholdsSource>(4, _omitFieldNames ? '' : 'thresholdsSource',
        enumValues: WatchdogThresholdsSource.values)
    ..aOS(5, _omitFieldNames ? '' : 'thresholdsError')
    ..aOS(6, _omitFieldNames ? '' : 'standbyNodeTag')
    ..aInt64(7, _omitFieldNames ? '' : 'standbyTtlMs')
    ..aInt64(8, _omitFieldNames ? '' : 'standbyUpdatedAtUnixMs')
    ..aInt64(9, _omitFieldNames ? '' : 'standbyExpiresAtUnixMs')
    ..aE<WatchdogStandbyUnavailableReason>(
        10, _omitFieldNames ? '' : 'standbyUnavailableReason',
        enumValues: WatchdogStandbyUnavailableReason.values)
    ..aI(11, _omitFieldNames ? '' : 'quarantinedNodesCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<WatchdogAutoSwitch>(12, _omitFieldNames ? '' : 'lastAutoSwitch',
        subBuilder: WatchdogAutoSwitch.$_createMessage)
    ..aOM<ZapretWatchdogStatus>(13, _omitFieldNames ? '' : 'zapret',
        subBuilder: ZapretWatchdogStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WatchdogStatus clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WatchdogStatus copyWith(void Function(WatchdogStatus) updates) =>
      super.copyWith((message) => updates(message as WatchdogStatus))
          as WatchdogStatus;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use WatchdogStatus() / WatchdogStatus.new instead')
  static WatchdogStatus create() => WatchdogStatus._();
  static $pb.GeneratedMessage $_createMessage() => WatchdogStatus._();
  @$core.override
  WatchdogStatus createEmptyInstance() => WatchdogStatus._();
  @$core.pragma('dart2js:noInline')
  static WatchdogStatus getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<WatchdogStatus>(
          WatchdogStatus.$_createMessage);
  static WatchdogStatus? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get active => $_getBF(0);
  @$pb.TagNumber(1)
  set active($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasActive() => $_has(0);
  @$pb.TagNumber(1)
  void clearActive() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get currentNodeTag => $_getSZ(1);
  @$pb.TagNumber(2)
  set currentNodeTag($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCurrentNodeTag() => $_has(1);
  @$pb.TagNumber(2)
  void clearCurrentNodeTag() => $_clearField(2);

  @$pb.TagNumber(3)
  WatchdogPowerProfile get effectiveProfile => $_getN(2);
  @$pb.TagNumber(3)
  set effectiveProfile(WatchdogPowerProfile value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasEffectiveProfile() => $_has(2);
  @$pb.TagNumber(3)
  void clearEffectiveProfile() => $_clearField(3);

  @$pb.TagNumber(4)
  WatchdogThresholdsSource get thresholdsSource => $_getN(3);
  @$pb.TagNumber(4)
  set thresholdsSource(WatchdogThresholdsSource value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasThresholdsSource() => $_has(3);
  @$pb.TagNumber(4)
  void clearThresholdsSource() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get thresholdsError => $_getSZ(4);
  @$pb.TagNumber(5)
  set thresholdsError($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasThresholdsError() => $_has(4);
  @$pb.TagNumber(5)
  void clearThresholdsError() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get standbyNodeTag => $_getSZ(5);
  @$pb.TagNumber(6)
  set standbyNodeTag($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStandbyNodeTag() => $_has(5);
  @$pb.TagNumber(6)
  void clearStandbyNodeTag() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get standbyTtlMs => $_getI64(6);
  @$pb.TagNumber(7)
  set standbyTtlMs($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasStandbyTtlMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearStandbyTtlMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get standbyUpdatedAtUnixMs => $_getI64(7);
  @$pb.TagNumber(8)
  set standbyUpdatedAtUnixMs($fixnum.Int64 value) => $_setInt64(7, value);
  @$pb.TagNumber(8)
  $core.bool hasStandbyUpdatedAtUnixMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearStandbyUpdatedAtUnixMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get standbyExpiresAtUnixMs => $_getI64(8);
  @$pb.TagNumber(9)
  set standbyExpiresAtUnixMs($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasStandbyExpiresAtUnixMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearStandbyExpiresAtUnixMs() => $_clearField(9);

  @$pb.TagNumber(10)
  WatchdogStandbyUnavailableReason get standbyUnavailableReason => $_getN(9);
  @$pb.TagNumber(10)
  set standbyUnavailableReason(WatchdogStandbyUnavailableReason value) =>
      $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasStandbyUnavailableReason() => $_has(9);
  @$pb.TagNumber(10)
  void clearStandbyUnavailableReason() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get quarantinedNodesCount => $_getIZ(10);
  @$pb.TagNumber(11)
  set quarantinedNodesCount($core.int value) => $_setUnsignedInt32(10, value);
  @$pb.TagNumber(11)
  $core.bool hasQuarantinedNodesCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearQuarantinedNodesCount() => $_clearField(11);

  @$pb.TagNumber(12)
  WatchdogAutoSwitch get lastAutoSwitch => $_getN(11);
  @$pb.TagNumber(12)
  set lastAutoSwitch(WatchdogAutoSwitch value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasLastAutoSwitch() => $_has(11);
  @$pb.TagNumber(12)
  void clearLastAutoSwitch() => $_clearField(12);
  @$pb.TagNumber(12)
  WatchdogAutoSwitch ensureLastAutoSwitch() => $_ensure(11);

  @$pb.TagNumber(13)
  ZapretWatchdogStatus get zapret => $_getN(12);
  @$pb.TagNumber(13)
  set zapret(ZapretWatchdogStatus value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasZapret() => $_has(12);
  @$pb.TagNumber(13)
  void clearZapret() => $_clearField(13);
  @$pb.TagNumber(13)
  ZapretWatchdogStatus ensureZapret() => $_ensure(12);
}

class EngineStatus extends $pb.GeneratedMessage {
  factory EngineStatus({
    ConnectionState? state,
    ConnectionMode? mode,
    ReasonCode? reasonCode,
    $core.String? activeEntryId,
    $core.String? activeOutboundTag,
    $core.String? exitIp,
    $core.String? exitCountryCode,
    $core.String? previousExitIp,
    $core.int? activeLatencyMs,
    $fixnum.Int64? connectedSinceUnix,
    NetworkFingerprint? network,
    $core.int? probeCompleted,
    $core.int? probeTotal,
    $core.String? detail,
    WatchdogStatus? watchdog,
    $core.String? systemProxyAddress,
  }) {
    final result = EngineStatus._();
    if (state != null) result.state = state;
    if (mode != null) result.mode = mode;
    if (reasonCode != null) result.reasonCode = reasonCode;
    if (activeEntryId != null) result.activeEntryId = activeEntryId;
    if (activeOutboundTag != null) result.activeOutboundTag = activeOutboundTag;
    if (exitIp != null) result.exitIp = exitIp;
    if (exitCountryCode != null) result.exitCountryCode = exitCountryCode;
    if (previousExitIp != null) result.previousExitIp = previousExitIp;
    if (activeLatencyMs != null) result.activeLatencyMs = activeLatencyMs;
    if (connectedSinceUnix != null)
      result.connectedSinceUnix = connectedSinceUnix;
    if (network != null) result.network = network;
    if (probeCompleted != null) result.probeCompleted = probeCompleted;
    if (probeTotal != null) result.probeTotal = probeTotal;
    if (detail != null) result.detail = detail;
    if (watchdog != null) result.watchdog = watchdog;
    if (systemProxyAddress != null)
      result.systemProxyAddress = systemProxyAddress;
    return result;
  }

  EngineStatus._();

  factory EngineStatus.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineStatus()..mergeFromBuffer(data, registry);
  factory EngineStatus.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineStatus()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineStatus',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EngineStatus.$_createMessage)
    ..aE<ConnectionState>(1, _omitFieldNames ? '' : 'state',
        enumValues: ConnectionState.values)
    ..aE<ConnectionMode>(2, _omitFieldNames ? '' : 'mode',
        enumValues: ConnectionMode.values)
    ..aE<ReasonCode>(3, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..aOS(4, _omitFieldNames ? '' : 'activeEntryId')
    ..aOS(5, _omitFieldNames ? '' : 'activeOutboundTag')
    ..aOS(6, _omitFieldNames ? '' : 'exitIp')
    ..aOS(7, _omitFieldNames ? '' : 'exitCountryCode')
    ..aOS(8, _omitFieldNames ? '' : 'previousExitIp')
    ..aI(9, _omitFieldNames ? '' : 'activeLatencyMs')
    ..aInt64(10, _omitFieldNames ? '' : 'connectedSinceUnix')
    ..aOM<NetworkFingerprint>(11, _omitFieldNames ? '' : 'network',
        subBuilder: NetworkFingerprint.$_createMessage)
    ..aI(12, _omitFieldNames ? '' : 'probeCompleted',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(13, _omitFieldNames ? '' : 'probeTotal',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(14, _omitFieldNames ? '' : 'detail')
    ..aOM<WatchdogStatus>(15, _omitFieldNames ? '' : 'watchdog',
        subBuilder: WatchdogStatus.$_createMessage)
    ..aOS(16, _omitFieldNames ? '' : 'systemProxyAddress')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineStatus clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineStatus copyWith(void Function(EngineStatus) updates) =>
      super.copyWith((message) => updates(message as EngineStatus))
          as EngineStatus;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineStatus() / EngineStatus.new instead')
  static EngineStatus create() => EngineStatus._();
  static $pb.GeneratedMessage $_createMessage() => EngineStatus._();
  @$core.override
  EngineStatus createEmptyInstance() => EngineStatus._();
  @$core.pragma('dart2js:noInline')
  static EngineStatus getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineStatus>(
          EngineStatus.$_createMessage);
  static EngineStatus? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(ConnectionState value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  ConnectionMode get mode => $_getN(1);
  @$pb.TagNumber(2)
  set mode(ConnectionMode value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearMode() => $_clearField(2);

  @$pb.TagNumber(3)
  ReasonCode get reasonCode => $_getN(2);
  @$pb.TagNumber(3)
  set reasonCode(ReasonCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReasonCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearReasonCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get activeEntryId => $_getSZ(3);
  @$pb.TagNumber(4)
  set activeEntryId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasActiveEntryId() => $_has(3);
  @$pb.TagNumber(4)
  void clearActiveEntryId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get activeOutboundTag => $_getSZ(4);
  @$pb.TagNumber(5)
  set activeOutboundTag($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasActiveOutboundTag() => $_has(4);
  @$pb.TagNumber(5)
  void clearActiveOutboundTag() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get exitIp => $_getSZ(5);
  @$pb.TagNumber(6)
  set exitIp($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExitIp() => $_has(5);
  @$pb.TagNumber(6)
  void clearExitIp() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get exitCountryCode => $_getSZ(6);
  @$pb.TagNumber(7)
  set exitCountryCode($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasExitCountryCode() => $_has(6);
  @$pb.TagNumber(7)
  void clearExitCountryCode() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get previousExitIp => $_getSZ(7);
  @$pb.TagNumber(8)
  set previousExitIp($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasPreviousExitIp() => $_has(7);
  @$pb.TagNumber(8)
  void clearPreviousExitIp() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get activeLatencyMs => $_getIZ(8);
  @$pb.TagNumber(9)
  set activeLatencyMs($core.int value) => $_setSignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasActiveLatencyMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearActiveLatencyMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get connectedSinceUnix => $_getI64(9);
  @$pb.TagNumber(10)
  set connectedSinceUnix($fixnum.Int64 value) => $_setInt64(9, value);
  @$pb.TagNumber(10)
  $core.bool hasConnectedSinceUnix() => $_has(9);
  @$pb.TagNumber(10)
  void clearConnectedSinceUnix() => $_clearField(10);

  @$pb.TagNumber(11)
  NetworkFingerprint get network => $_getN(10);
  @$pb.TagNumber(11)
  set network(NetworkFingerprint value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasNetwork() => $_has(10);
  @$pb.TagNumber(11)
  void clearNetwork() => $_clearField(11);
  @$pb.TagNumber(11)
  NetworkFingerprint ensureNetwork() => $_ensure(10);

  @$pb.TagNumber(12)
  $core.int get probeCompleted => $_getIZ(11);
  @$pb.TagNumber(12)
  set probeCompleted($core.int value) => $_setUnsignedInt32(11, value);
  @$pb.TagNumber(12)
  $core.bool hasProbeCompleted() => $_has(11);
  @$pb.TagNumber(12)
  void clearProbeCompleted() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get probeTotal => $_getIZ(12);
  @$pb.TagNumber(13)
  set probeTotal($core.int value) => $_setUnsignedInt32(12, value);
  @$pb.TagNumber(13)
  $core.bool hasProbeTotal() => $_has(12);
  @$pb.TagNumber(13)
  void clearProbeTotal() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get detail => $_getSZ(13);
  @$pb.TagNumber(14)
  set detail($core.String value) => $_setString(13, value);
  @$pb.TagNumber(14)
  $core.bool hasDetail() => $_has(13);
  @$pb.TagNumber(14)
  void clearDetail() => $_clearField(14);

  @$pb.TagNumber(15)
  WatchdogStatus get watchdog => $_getN(14);
  @$pb.TagNumber(15)
  set watchdog(WatchdogStatus value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasWatchdog() => $_has(14);
  @$pb.TagNumber(15)
  void clearWatchdog() => $_clearField(15);
  @$pb.TagNumber(15)
  WatchdogStatus ensureWatchdog() => $_ensure(14);

  @$pb.TagNumber(16)
  $core.String get systemProxyAddress => $_getSZ(15);
  @$pb.TagNumber(16)
  set systemProxyAddress($core.String value) => $_setString(15, value);
  @$pb.TagNumber(16)
  $core.bool hasSystemProxyAddress() => $_has(15);
  @$pb.TagNumber(16)
  void clearSystemProxyAddress() => $_clearField(16);
}

class HwidInfo extends $pb.GeneratedMessage {
  factory HwidInfo({
    $core.String? maskedHwid,
    $core.String? deviceModel,
    $core.String? deviceOs,
    $core.bool? hwidActive,
    $core.int? hwidLimit,
    $core.bool? hwidMaxDevicesReached,
    $core.bool? hwidNotSupported,
    $core.int? lastHttpStatus,
  }) {
    final result = HwidInfo._();
    if (maskedHwid != null) result.maskedHwid = maskedHwid;
    if (deviceModel != null) result.deviceModel = deviceModel;
    if (deviceOs != null) result.deviceOs = deviceOs;
    if (hwidActive != null) result.hwidActive = hwidActive;
    if (hwidLimit != null) result.hwidLimit = hwidLimit;
    if (hwidMaxDevicesReached != null)
      result.hwidMaxDevicesReached = hwidMaxDevicesReached;
    if (hwidNotSupported != null) result.hwidNotSupported = hwidNotSupported;
    if (lastHttpStatus != null) result.lastHttpStatus = lastHttpStatus;
    return result;
  }

  HwidInfo._();

  factory HwidInfo.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HwidInfo()..mergeFromBuffer(data, registry);
  factory HwidInfo.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HwidInfo()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HwidInfo',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: HwidInfo.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'maskedHwid')
    ..aOS(2, _omitFieldNames ? '' : 'deviceModel')
    ..aOS(3, _omitFieldNames ? '' : 'deviceOs')
    ..aOB(4, _omitFieldNames ? '' : 'hwidActive')
    ..aI(5, _omitFieldNames ? '' : 'hwidLimit', fieldType: $pb.PbFieldType.OU3)
    ..aOB(6, _omitFieldNames ? '' : 'hwidMaxDevicesReached')
    ..aOB(7, _omitFieldNames ? '' : 'hwidNotSupported')
    ..aI(8, _omitFieldNames ? '' : 'lastHttpStatus',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HwidInfo clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HwidInfo copyWith(void Function(HwidInfo) updates) =>
      super.copyWith((message) => updates(message as HwidInfo)) as HwidInfo;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use HwidInfo() / HwidInfo.new instead')
  static HwidInfo create() => HwidInfo._();
  static $pb.GeneratedMessage $_createMessage() => HwidInfo._();
  @$core.override
  HwidInfo createEmptyInstance() => HwidInfo._();
  @$core.pragma('dart2js:noInline')
  static HwidInfo getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HwidInfo>(HwidInfo.$_createMessage);
  static HwidInfo? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get maskedHwid => $_getSZ(0);
  @$pb.TagNumber(1)
  set maskedHwid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasMaskedHwid() => $_has(0);
  @$pb.TagNumber(1)
  void clearMaskedHwid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceModel => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceModel($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceModel() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceModel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get deviceOs => $_getSZ(2);
  @$pb.TagNumber(3)
  set deviceOs($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDeviceOs() => $_has(2);
  @$pb.TagNumber(3)
  void clearDeviceOs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get hwidActive => $_getBF(3);
  @$pb.TagNumber(4)
  set hwidActive($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasHwidActive() => $_has(3);
  @$pb.TagNumber(4)
  void clearHwidActive() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get hwidLimit => $_getIZ(4);
  @$pb.TagNumber(5)
  set hwidLimit($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasHwidLimit() => $_has(4);
  @$pb.TagNumber(5)
  void clearHwidLimit() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get hwidMaxDevicesReached => $_getBF(5);
  @$pb.TagNumber(6)
  set hwidMaxDevicesReached($core.bool value) => $_setBool(5, value);
  @$pb.TagNumber(6)
  $core.bool hasHwidMaxDevicesReached() => $_has(5);
  @$pb.TagNumber(6)
  void clearHwidMaxDevicesReached() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get hwidNotSupported => $_getBF(6);
  @$pb.TagNumber(7)
  set hwidNotSupported($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(7)
  $core.bool hasHwidNotSupported() => $_has(6);
  @$pb.TagNumber(7)
  void clearHwidNotSupported() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get lastHttpStatus => $_getIZ(7);
  @$pb.TagNumber(8)
  set lastHttpStatus($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasLastHttpStatus() => $_has(7);
  @$pb.TagNumber(8)
  void clearLastHttpStatus() => $_clearField(8);
}

class SubscriptionInfo extends $pb.GeneratedMessage {
  factory SubscriptionInfo({
    $core.String? id,
    $core.String? title,
    $fixnum.Int64? uploadBytes,
    $fixnum.Int64? downloadBytes,
    $fixnum.Int64? totalBytes,
    $fixnum.Int64? expireUnix,
    $fixnum.Int64? serverNowUnix,
    $core.bool? isExpired,
    $fixnum.Int64? remainingSeconds,
    $core.int? daysRemaining,
    $core.int? hoursRemaining,
    $core.bool? isUnlimited,
    $core.bool? isQuotaExceeded,
    $core.int? usagePercent,
    $core.bool? showRenewButton,
    $core.String? expireButtonLink,
    $core.String? profileWebPageUrl,
    $core.String? supportUrl,
    $core.int? updateIntervalHours,
    $core.String? announceText,
    $core.String? announceSha256,
    $core.String? announceUrl,
    $core.bool? alwaysHwidEnabled,
    AppRoutingPolicy? providerAppMode,
    $core.Iterable<$core.String>? providerAppList,
    $core.bool? autoconnectEnabled,
    $core.String? autoconnectType,
    $core.bool? noLimitXhttp,
    HwidInfo? hwid,
    $fixnum.Int64? lastUpdatedUnix,
    $core.bool? isStub,
    $core.bool? isActive,
    $core.String? maskedUrl,
  }) {
    final result = SubscriptionInfo._();
    if (id != null) result.id = id;
    if (title != null) result.title = title;
    if (uploadBytes != null) result.uploadBytes = uploadBytes;
    if (downloadBytes != null) result.downloadBytes = downloadBytes;
    if (totalBytes != null) result.totalBytes = totalBytes;
    if (expireUnix != null) result.expireUnix = expireUnix;
    if (serverNowUnix != null) result.serverNowUnix = serverNowUnix;
    if (isExpired != null) result.isExpired = isExpired;
    if (remainingSeconds != null) result.remainingSeconds = remainingSeconds;
    if (daysRemaining != null) result.daysRemaining = daysRemaining;
    if (hoursRemaining != null) result.hoursRemaining = hoursRemaining;
    if (isUnlimited != null) result.isUnlimited = isUnlimited;
    if (isQuotaExceeded != null) result.isQuotaExceeded = isQuotaExceeded;
    if (usagePercent != null) result.usagePercent = usagePercent;
    if (showRenewButton != null) result.showRenewButton = showRenewButton;
    if (expireButtonLink != null) result.expireButtonLink = expireButtonLink;
    if (profileWebPageUrl != null) result.profileWebPageUrl = profileWebPageUrl;
    if (supportUrl != null) result.supportUrl = supportUrl;
    if (updateIntervalHours != null)
      result.updateIntervalHours = updateIntervalHours;
    if (announceText != null) result.announceText = announceText;
    if (announceSha256 != null) result.announceSha256 = announceSha256;
    if (announceUrl != null) result.announceUrl = announceUrl;
    if (alwaysHwidEnabled != null) result.alwaysHwidEnabled = alwaysHwidEnabled;
    if (providerAppMode != null) result.providerAppMode = providerAppMode;
    if (providerAppList != null) result.providerAppList.addAll(providerAppList);
    if (autoconnectEnabled != null)
      result.autoconnectEnabled = autoconnectEnabled;
    if (autoconnectType != null) result.autoconnectType = autoconnectType;
    if (noLimitXhttp != null) result.noLimitXhttp = noLimitXhttp;
    if (hwid != null) result.hwid = hwid;
    if (lastUpdatedUnix != null) result.lastUpdatedUnix = lastUpdatedUnix;
    if (isStub != null) result.isStub = isStub;
    if (isActive != null) result.isActive = isActive;
    if (maskedUrl != null) result.maskedUrl = maskedUrl;
    return result;
  }

  SubscriptionInfo._();

  factory SubscriptionInfo.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscriptionInfo()..mergeFromBuffer(data, registry);
  factory SubscriptionInfo.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscriptionInfo()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubscriptionInfo',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SubscriptionInfo.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'title')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'uploadBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'downloadBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'totalBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(6, _omitFieldNames ? '' : 'expireUnix')
    ..aInt64(7, _omitFieldNames ? '' : 'serverNowUnix')
    ..aOB(8, _omitFieldNames ? '' : 'isExpired')
    ..aInt64(9, _omitFieldNames ? '' : 'remainingSeconds')
    ..aI(10, _omitFieldNames ? '' : 'daysRemaining')
    ..aI(11, _omitFieldNames ? '' : 'hoursRemaining')
    ..aOB(12, _omitFieldNames ? '' : 'isUnlimited')
    ..aOB(13, _omitFieldNames ? '' : 'isQuotaExceeded')
    ..aI(14, _omitFieldNames ? '' : 'usagePercent',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(15, _omitFieldNames ? '' : 'showRenewButton')
    ..aOS(16, _omitFieldNames ? '' : 'expireButtonLink')
    ..aOS(17, _omitFieldNames ? '' : 'profileWebPageUrl')
    ..aOS(18, _omitFieldNames ? '' : 'supportUrl')
    ..aI(19, _omitFieldNames ? '' : 'updateIntervalHours',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(20, _omitFieldNames ? '' : 'announceText')
    ..aOS(21, _omitFieldNames ? '' : 'announceSha256')
    ..aOS(22, _omitFieldNames ? '' : 'announceUrl')
    ..aOB(23, _omitFieldNames ? '' : 'alwaysHwidEnabled')
    ..aE<AppRoutingPolicy>(24, _omitFieldNames ? '' : 'providerAppMode',
        enumValues: AppRoutingPolicy.values)
    ..pPS(25, _omitFieldNames ? '' : 'providerAppList')
    ..aOB(26, _omitFieldNames ? '' : 'autoconnectEnabled')
    ..aOS(27, _omitFieldNames ? '' : 'autoconnectType')
    ..aOB(28, _omitFieldNames ? '' : 'noLimitXhttp')
    ..aOM<HwidInfo>(29, _omitFieldNames ? '' : 'hwid',
        subBuilder: HwidInfo.$_createMessage)
    ..aInt64(30, _omitFieldNames ? '' : 'lastUpdatedUnix')
    ..aOB(31, _omitFieldNames ? '' : 'isStub')
    ..aOB(32, _omitFieldNames ? '' : 'isActive')
    ..aOS(33, _omitFieldNames ? '' : 'maskedUrl')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscriptionInfo clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscriptionInfo copyWith(void Function(SubscriptionInfo) updates) =>
      super.copyWith((message) => updates(message as SubscriptionInfo))
          as SubscriptionInfo;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SubscriptionInfo() / SubscriptionInfo.new instead')
  static SubscriptionInfo create() => SubscriptionInfo._();
  static $pb.GeneratedMessage $_createMessage() => SubscriptionInfo._();
  @$core.override
  SubscriptionInfo createEmptyInstance() => SubscriptionInfo._();
  @$core.pragma('dart2js:noInline')
  static SubscriptionInfo getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SubscriptionInfo>(
          SubscriptionInfo.$_createMessage);
  static SubscriptionInfo? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get title => $_getSZ(1);
  @$pb.TagNumber(2)
  set title($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTitle() => $_has(1);
  @$pb.TagNumber(2)
  void clearTitle() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get uploadBytes => $_getI64(2);
  @$pb.TagNumber(3)
  set uploadBytes($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasUploadBytes() => $_has(2);
  @$pb.TagNumber(3)
  void clearUploadBytes() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get downloadBytes => $_getI64(3);
  @$pb.TagNumber(4)
  set downloadBytes($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDownloadBytes() => $_has(3);
  @$pb.TagNumber(4)
  void clearDownloadBytes() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get totalBytes => $_getI64(4);
  @$pb.TagNumber(5)
  set totalBytes($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasTotalBytes() => $_has(4);
  @$pb.TagNumber(5)
  void clearTotalBytes() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get expireUnix => $_getI64(5);
  @$pb.TagNumber(6)
  set expireUnix($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExpireUnix() => $_has(5);
  @$pb.TagNumber(6)
  void clearExpireUnix() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get serverNowUnix => $_getI64(6);
  @$pb.TagNumber(7)
  set serverNowUnix($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasServerNowUnix() => $_has(6);
  @$pb.TagNumber(7)
  void clearServerNowUnix() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get isExpired => $_getBF(7);
  @$pb.TagNumber(8)
  set isExpired($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasIsExpired() => $_has(7);
  @$pb.TagNumber(8)
  void clearIsExpired() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get remainingSeconds => $_getI64(8);
  @$pb.TagNumber(9)
  set remainingSeconds($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasRemainingSeconds() => $_has(8);
  @$pb.TagNumber(9)
  void clearRemainingSeconds() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get daysRemaining => $_getIZ(9);
  @$pb.TagNumber(10)
  set daysRemaining($core.int value) => $_setSignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasDaysRemaining() => $_has(9);
  @$pb.TagNumber(10)
  void clearDaysRemaining() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get hoursRemaining => $_getIZ(10);
  @$pb.TagNumber(11)
  set hoursRemaining($core.int value) => $_setSignedInt32(10, value);
  @$pb.TagNumber(11)
  $core.bool hasHoursRemaining() => $_has(10);
  @$pb.TagNumber(11)
  void clearHoursRemaining() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get isUnlimited => $_getBF(11);
  @$pb.TagNumber(12)
  set isUnlimited($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasIsUnlimited() => $_has(11);
  @$pb.TagNumber(12)
  void clearIsUnlimited() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.bool get isQuotaExceeded => $_getBF(12);
  @$pb.TagNumber(13)
  set isQuotaExceeded($core.bool value) => $_setBool(12, value);
  @$pb.TagNumber(13)
  $core.bool hasIsQuotaExceeded() => $_has(12);
  @$pb.TagNumber(13)
  void clearIsQuotaExceeded() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.int get usagePercent => $_getIZ(13);
  @$pb.TagNumber(14)
  set usagePercent($core.int value) => $_setUnsignedInt32(13, value);
  @$pb.TagNumber(14)
  $core.bool hasUsagePercent() => $_has(13);
  @$pb.TagNumber(14)
  void clearUsagePercent() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get showRenewButton => $_getBF(14);
  @$pb.TagNumber(15)
  set showRenewButton($core.bool value) => $_setBool(14, value);
  @$pb.TagNumber(15)
  $core.bool hasShowRenewButton() => $_has(14);
  @$pb.TagNumber(15)
  void clearShowRenewButton() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get expireButtonLink => $_getSZ(15);
  @$pb.TagNumber(16)
  set expireButtonLink($core.String value) => $_setString(15, value);
  @$pb.TagNumber(16)
  $core.bool hasExpireButtonLink() => $_has(15);
  @$pb.TagNumber(16)
  void clearExpireButtonLink() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.String get profileWebPageUrl => $_getSZ(16);
  @$pb.TagNumber(17)
  set profileWebPageUrl($core.String value) => $_setString(16, value);
  @$pb.TagNumber(17)
  $core.bool hasProfileWebPageUrl() => $_has(16);
  @$pb.TagNumber(17)
  void clearProfileWebPageUrl() => $_clearField(17);

  @$pb.TagNumber(18)
  $core.String get supportUrl => $_getSZ(17);
  @$pb.TagNumber(18)
  set supportUrl($core.String value) => $_setString(17, value);
  @$pb.TagNumber(18)
  $core.bool hasSupportUrl() => $_has(17);
  @$pb.TagNumber(18)
  void clearSupportUrl() => $_clearField(18);

  @$pb.TagNumber(19)
  $core.int get updateIntervalHours => $_getIZ(18);
  @$pb.TagNumber(19)
  set updateIntervalHours($core.int value) => $_setUnsignedInt32(18, value);
  @$pb.TagNumber(19)
  $core.bool hasUpdateIntervalHours() => $_has(18);
  @$pb.TagNumber(19)
  void clearUpdateIntervalHours() => $_clearField(19);

  @$pb.TagNumber(20)
  $core.String get announceText => $_getSZ(19);
  @$pb.TagNumber(20)
  set announceText($core.String value) => $_setString(19, value);
  @$pb.TagNumber(20)
  $core.bool hasAnnounceText() => $_has(19);
  @$pb.TagNumber(20)
  void clearAnnounceText() => $_clearField(20);

  @$pb.TagNumber(21)
  $core.String get announceSha256 => $_getSZ(20);
  @$pb.TagNumber(21)
  set announceSha256($core.String value) => $_setString(20, value);
  @$pb.TagNumber(21)
  $core.bool hasAnnounceSha256() => $_has(20);
  @$pb.TagNumber(21)
  void clearAnnounceSha256() => $_clearField(21);

  @$pb.TagNumber(22)
  $core.String get announceUrl => $_getSZ(21);
  @$pb.TagNumber(22)
  set announceUrl($core.String value) => $_setString(21, value);
  @$pb.TagNumber(22)
  $core.bool hasAnnounceUrl() => $_has(21);
  @$pb.TagNumber(22)
  void clearAnnounceUrl() => $_clearField(22);

  /// Happ metadata
  @$pb.TagNumber(23)
  $core.bool get alwaysHwidEnabled => $_getBF(22);
  @$pb.TagNumber(23)
  set alwaysHwidEnabled($core.bool value) => $_setBool(22, value);
  @$pb.TagNumber(23)
  $core.bool hasAlwaysHwidEnabled() => $_has(22);
  @$pb.TagNumber(23)
  void clearAlwaysHwidEnabled() => $_clearField(23);

  @$pb.TagNumber(24)
  AppRoutingPolicy get providerAppMode => $_getN(23);
  @$pb.TagNumber(24)
  set providerAppMode(AppRoutingPolicy value) => $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasProviderAppMode() => $_has(23);
  @$pb.TagNumber(24)
  void clearProviderAppMode() => $_clearField(24);

  @$pb.TagNumber(25)
  $pb.PbList<$core.String> get providerAppList => $_getList(24);

  @$pb.TagNumber(26)
  $core.bool get autoconnectEnabled => $_getBF(25);
  @$pb.TagNumber(26)
  set autoconnectEnabled($core.bool value) => $_setBool(25, value);
  @$pb.TagNumber(26)
  $core.bool hasAutoconnectEnabled() => $_has(25);
  @$pb.TagNumber(26)
  void clearAutoconnectEnabled() => $_clearField(26);

  @$pb.TagNumber(27)
  $core.String get autoconnectType => $_getSZ(26);
  @$pb.TagNumber(27)
  set autoconnectType($core.String value) => $_setString(26, value);
  @$pb.TagNumber(27)
  $core.bool hasAutoconnectType() => $_has(26);
  @$pb.TagNumber(27)
  void clearAutoconnectType() => $_clearField(27);

  @$pb.TagNumber(28)
  $core.bool get noLimitXhttp => $_getBF(27);
  @$pb.TagNumber(28)
  set noLimitXhttp($core.bool value) => $_setBool(27, value);
  @$pb.TagNumber(28)
  $core.bool hasNoLimitXhttp() => $_has(27);
  @$pb.TagNumber(28)
  void clearNoLimitXhttp() => $_clearField(28);

  /// HWID & HTTP 404 metadata
  @$pb.TagNumber(29)
  HwidInfo get hwid => $_getN(28);
  @$pb.TagNumber(29)
  set hwid(HwidInfo value) => $_setField(29, value);
  @$pb.TagNumber(29)
  $core.bool hasHwid() => $_has(28);
  @$pb.TagNumber(29)
  void clearHwid() => $_clearField(29);
  @$pb.TagNumber(29)
  HwidInfo ensureHwid() => $_ensure(28);

  @$pb.TagNumber(30)
  $fixnum.Int64 get lastUpdatedUnix => $_getI64(29);
  @$pb.TagNumber(30)
  set lastUpdatedUnix($fixnum.Int64 value) => $_setInt64(29, value);
  @$pb.TagNumber(30)
  $core.bool hasLastUpdatedUnix() => $_has(29);
  @$pb.TagNumber(30)
  void clearLastUpdatedUnix() => $_clearField(30);

  @$pb.TagNumber(31)
  $core.bool get isStub => $_getBF(30);
  @$pb.TagNumber(31)
  set isStub($core.bool value) => $_setBool(30, value);
  @$pb.TagNumber(31)
  $core.bool hasIsStub() => $_has(30);
  @$pb.TagNumber(31)
  void clearIsStub() => $_clearField(31);

  @$pb.TagNumber(32)
  $core.bool get isActive => $_getBF(31);
  @$pb.TagNumber(32)
  set isActive($core.bool value) => $_setBool(31, value);
  @$pb.TagNumber(32)
  $core.bool hasIsActive() => $_has(31);
  @$pb.TagNumber(32)
  void clearIsActive() => $_clearField(32);

  @$pb.TagNumber(33)
  $core.String get maskedUrl => $_getSZ(32);
  @$pb.TagNumber(33)
  set maskedUrl($core.String value) => $_setString(32, value);
  @$pb.TagNumber(33)
  $core.bool hasMaskedUrl() => $_has(32);
  @$pb.TagNumber(33)
  void clearMaskedUrl() => $_clearField(33);
}

class ServerSummary extends $pb.GeneratedMessage {
  factory ServerSummary({
    $core.String? entryId,
    $core.String? subscriptionId,
    $core.String? remarks,
    $core.String? description,
    $core.String? countryCode,
    ServerClass? serverClass,
    $core.bool? isFavorite,
    $core.bool? isLastUsed,
    $core.int? latencyMs,
    $fixnum.Int64? pingCachedAtUnix,
    $core.String? exitIp,
    $core.String? geoCountryCode,
    $fixnum.Int64? quarantineUntilUnix,
    $core.int? nodeCount,
    $core.String? activeOutboundTag,
    $core.bool? isManual,
  }) {
    final result = ServerSummary._();
    if (entryId != null) result.entryId = entryId;
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    if (remarks != null) result.remarks = remarks;
    if (description != null) result.description = description;
    if (countryCode != null) result.countryCode = countryCode;
    if (serverClass != null) result.serverClass = serverClass;
    if (isFavorite != null) result.isFavorite = isFavorite;
    if (isLastUsed != null) result.isLastUsed = isLastUsed;
    if (latencyMs != null) result.latencyMs = latencyMs;
    if (pingCachedAtUnix != null) result.pingCachedAtUnix = pingCachedAtUnix;
    if (exitIp != null) result.exitIp = exitIp;
    if (geoCountryCode != null) result.geoCountryCode = geoCountryCode;
    if (quarantineUntilUnix != null)
      result.quarantineUntilUnix = quarantineUntilUnix;
    if (nodeCount != null) result.nodeCount = nodeCount;
    if (activeOutboundTag != null) result.activeOutboundTag = activeOutboundTag;
    if (isManual != null) result.isManual = isManual;
    return result;
  }

  ServerSummary._();

  factory ServerSummary.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ServerSummary()..mergeFromBuffer(data, registry);
  factory ServerSummary.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ServerSummary()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ServerSummary',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ServerSummary.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'entryId')
    ..aOS(2, _omitFieldNames ? '' : 'subscriptionId')
    ..aOS(3, _omitFieldNames ? '' : 'remarks')
    ..aOS(4, _omitFieldNames ? '' : 'description')
    ..aOS(5, _omitFieldNames ? '' : 'countryCode')
    ..aE<ServerClass>(6, _omitFieldNames ? '' : 'serverClass',
        enumValues: ServerClass.values)
    ..aOB(8, _omitFieldNames ? '' : 'isFavorite')
    ..aOB(9, _omitFieldNames ? '' : 'isLastUsed')
    ..aI(10, _omitFieldNames ? '' : 'latencyMs')
    ..aInt64(11, _omitFieldNames ? '' : 'pingCachedAtUnix')
    ..aOS(12, _omitFieldNames ? '' : 'exitIp')
    ..aOS(13, _omitFieldNames ? '' : 'geoCountryCode')
    ..aInt64(14, _omitFieldNames ? '' : 'quarantineUntilUnix')
    ..aI(15, _omitFieldNames ? '' : 'nodeCount', fieldType: $pb.PbFieldType.OU3)
    ..aOS(16, _omitFieldNames ? '' : 'activeOutboundTag')
    ..aOB(17, _omitFieldNames ? '' : 'isManual')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ServerSummary clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ServerSummary copyWith(void Function(ServerSummary) updates) =>
      super.copyWith((message) => updates(message as ServerSummary))
          as ServerSummary;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ServerSummary() / ServerSummary.new instead')
  static ServerSummary create() => ServerSummary._();
  static $pb.GeneratedMessage $_createMessage() => ServerSummary._();
  @$core.override
  ServerSummary createEmptyInstance() => ServerSummary._();
  @$core.pragma('dart2js:noInline')
  static ServerSummary getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ServerSummary>(
          ServerSummary.$_createMessage);
  static ServerSummary? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get entryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set entryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEntryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEntryId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get subscriptionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set subscriptionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSubscriptionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSubscriptionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get remarks => $_getSZ(2);
  @$pb.TagNumber(3)
  set remarks($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRemarks() => $_has(2);
  @$pb.TagNumber(3)
  void clearRemarks() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get description => $_getSZ(3);
  @$pb.TagNumber(4)
  set description($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDescription() => $_has(3);
  @$pb.TagNumber(4)
  void clearDescription() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get countryCode => $_getSZ(4);
  @$pb.TagNumber(5)
  set countryCode($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCountryCode() => $_has(4);
  @$pb.TagNumber(5)
  void clearCountryCode() => $_clearField(5);

  @$pb.TagNumber(6)
  ServerClass get serverClass => $_getN(5);
  @$pb.TagNumber(6)
  set serverClass(ServerClass value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasServerClass() => $_has(5);
  @$pb.TagNumber(6)
  void clearServerClass() => $_clearField(6);

  @$pb.TagNumber(8)
  $core.bool get isFavorite => $_getBF(6);
  @$pb.TagNumber(8)
  set isFavorite($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(8)
  $core.bool hasIsFavorite() => $_has(6);
  @$pb.TagNumber(8)
  void clearIsFavorite() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get isLastUsed => $_getBF(7);
  @$pb.TagNumber(9)
  set isLastUsed($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(9)
  $core.bool hasIsLastUsed() => $_has(7);
  @$pb.TagNumber(9)
  void clearIsLastUsed() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get latencyMs => $_getIZ(8);
  @$pb.TagNumber(10)
  set latencyMs($core.int value) => $_setSignedInt32(8, value);
  @$pb.TagNumber(10)
  $core.bool hasLatencyMs() => $_has(8);
  @$pb.TagNumber(10)
  void clearLatencyMs() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get pingCachedAtUnix => $_getI64(9);
  @$pb.TagNumber(11)
  set pingCachedAtUnix($fixnum.Int64 value) => $_setInt64(9, value);
  @$pb.TagNumber(11)
  $core.bool hasPingCachedAtUnix() => $_has(9);
  @$pb.TagNumber(11)
  void clearPingCachedAtUnix() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get exitIp => $_getSZ(10);
  @$pb.TagNumber(12)
  set exitIp($core.String value) => $_setString(10, value);
  @$pb.TagNumber(12)
  $core.bool hasExitIp() => $_has(10);
  @$pb.TagNumber(12)
  void clearExitIp() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get geoCountryCode => $_getSZ(11);
  @$pb.TagNumber(13)
  set geoCountryCode($core.String value) => $_setString(11, value);
  @$pb.TagNumber(13)
  $core.bool hasGeoCountryCode() => $_has(11);
  @$pb.TagNumber(13)
  void clearGeoCountryCode() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get quarantineUntilUnix => $_getI64(12);
  @$pb.TagNumber(14)
  set quarantineUntilUnix($fixnum.Int64 value) => $_setInt64(12, value);
  @$pb.TagNumber(14)
  $core.bool hasQuarantineUntilUnix() => $_has(12);
  @$pb.TagNumber(14)
  void clearQuarantineUntilUnix() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.int get nodeCount => $_getIZ(13);
  @$pb.TagNumber(15)
  set nodeCount($core.int value) => $_setUnsignedInt32(13, value);
  @$pb.TagNumber(15)
  $core.bool hasNodeCount() => $_has(13);
  @$pb.TagNumber(15)
  void clearNodeCount() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get activeOutboundTag => $_getSZ(14);
  @$pb.TagNumber(16)
  set activeOutboundTag($core.String value) => $_setString(14, value);
  @$pb.TagNumber(16)
  $core.bool hasActiveOutboundTag() => $_has(14);
  @$pb.TagNumber(16)
  void clearActiveOutboundTag() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.bool get isManual => $_getBF(15);
  @$pb.TagNumber(17)
  set isManual($core.bool value) => $_setBool(15, value);
  @$pb.TagNumber(17)
  $core.bool hasIsManual() => $_has(15);
  @$pb.TagNumber(17)
  void clearIsManual() => $_clearField(17);
}

class DomainRule extends $pb.GeneratedMessage {
  factory DomainRule({
    $core.String? pattern,
    DomainRuleAction? action,
  }) {
    final result = DomainRule._();
    if (pattern != null) result.pattern = pattern;
    if (action != null) result.action = action;
    return result;
  }

  DomainRule._();

  factory DomainRule.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DomainRule()..mergeFromBuffer(data, registry);
  factory DomainRule.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DomainRule()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DomainRule',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DomainRule.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'pattern')
    ..aE<DomainRuleAction>(2, _omitFieldNames ? '' : 'action',
        enumValues: DomainRuleAction.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DomainRule clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DomainRule copyWith(void Function(DomainRule) updates) =>
      super.copyWith((message) => updates(message as DomainRule)) as DomainRule;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DomainRule() / DomainRule.new instead')
  static DomainRule create() => DomainRule._();
  static $pb.GeneratedMessage $_createMessage() => DomainRule._();
  @$core.override
  DomainRule createEmptyInstance() => DomainRule._();
  @$core.pragma('dart2js:noInline')
  static DomainRule getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DomainRule>(DomainRule.$_createMessage);
  static DomainRule? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get pattern => $_getSZ(0);
  @$pb.TagNumber(1)
  set pattern($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPattern() => $_has(0);
  @$pb.TagNumber(1)
  void clearPattern() => $_clearField(1);

  @$pb.TagNumber(2)
  DomainRuleAction get action => $_getN(1);
  @$pb.TagNumber(2)
  set action(DomainRuleAction value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasAction() => $_has(1);
  @$pb.TagNumber(2)
  void clearAction() => $_clearField(2);
}

class RulesConfig extends $pb.GeneratedMessage {
  factory RulesConfig({
    RulesMode? mode,
    AppRoutingPolicy? appPolicy,
    $core.Iterable<$core.String>? appRules,
    $core.bool? useProviderAppPreset,
    $core.Iterable<DomainRule>? domainRules,
    $core.bool? directRuPresetEnabled,
    $core.bool? directAntidpiEnabled,
  }) {
    final result = RulesConfig._();
    if (mode != null) result.mode = mode;
    if (appPolicy != null) result.appPolicy = appPolicy;
    if (appRules != null) result.appRules.addAll(appRules);
    if (useProviderAppPreset != null)
      result.useProviderAppPreset = useProviderAppPreset;
    if (domainRules != null) result.domainRules.addAll(domainRules);
    if (directRuPresetEnabled != null)
      result.directRuPresetEnabled = directRuPresetEnabled;
    if (directAntidpiEnabled != null)
      result.directAntidpiEnabled = directAntidpiEnabled;
    return result;
  }

  RulesConfig._();

  factory RulesConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RulesConfig()..mergeFromBuffer(data, registry);
  factory RulesConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RulesConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RulesConfig',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RulesConfig.$_createMessage)
    ..aE<RulesMode>(1, _omitFieldNames ? '' : 'mode',
        enumValues: RulesMode.values)
    ..aE<AppRoutingPolicy>(2, _omitFieldNames ? '' : 'appPolicy',
        enumValues: AppRoutingPolicy.values)
    ..pPS(3, _omitFieldNames ? '' : 'appRules')
    ..aOB(4, _omitFieldNames ? '' : 'useProviderAppPreset')
    ..pPM<DomainRule>(5, _omitFieldNames ? '' : 'domainRules',
        subBuilder: DomainRule.$_createMessage)
    ..aOB(6, _omitFieldNames ? '' : 'directRuPresetEnabled')
    ..aOB(7, _omitFieldNames ? '' : 'directAntidpiEnabled')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RulesConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RulesConfig copyWith(void Function(RulesConfig) updates) =>
      super.copyWith((message) => updates(message as RulesConfig))
          as RulesConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RulesConfig() / RulesConfig.new instead')
  static RulesConfig create() => RulesConfig._();
  static $pb.GeneratedMessage $_createMessage() => RulesConfig._();
  @$core.override
  RulesConfig createEmptyInstance() => RulesConfig._();
  @$core.pragma('dart2js:noInline')
  static RulesConfig getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RulesConfig>(
          RulesConfig.$_createMessage);
  static RulesConfig? _defaultInstance;

  @$pb.TagNumber(1)
  RulesMode get mode => $_getN(0);
  @$pb.TagNumber(1)
  set mode(RulesMode value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMode() => $_has(0);
  @$pb.TagNumber(1)
  void clearMode() => $_clearField(1);

  @$pb.TagNumber(2)
  AppRoutingPolicy get appPolicy => $_getN(1);
  @$pb.TagNumber(2)
  set appPolicy(AppRoutingPolicy value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasAppPolicy() => $_has(1);
  @$pb.TagNumber(2)
  void clearAppPolicy() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get appRules => $_getList(2);

  @$pb.TagNumber(4)
  $core.bool get useProviderAppPreset => $_getBF(3);
  @$pb.TagNumber(4)
  set useProviderAppPreset($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasUseProviderAppPreset() => $_has(3);
  @$pb.TagNumber(4)
  void clearUseProviderAppPreset() => $_clearField(4);

  @$pb.TagNumber(5)
  $pb.PbList<DomainRule> get domainRules => $_getList(4);

  @$pb.TagNumber(6)
  $core.bool get directRuPresetEnabled => $_getBF(5);
  @$pb.TagNumber(6)
  set directRuPresetEnabled($core.bool value) => $_setBool(5, value);
  @$pb.TagNumber(6)
  $core.bool hasDirectRuPresetEnabled() => $_has(5);
  @$pb.TagNumber(6)
  void clearDirectRuPresetEnabled() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get directAntidpiEnabled => $_getBF(6);
  @$pb.TagNumber(7)
  set directAntidpiEnabled($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(7)
  $core.bool hasDirectAntidpiEnabled() => $_has(6);
  @$pb.TagNumber(7)
  void clearDirectAntidpiEnabled() => $_clearField(7);
}

class Settings extends $pb.GeneratedMessage {
  factory Settings({
    ConnectionMode? defaultMode,
    $core.bool? autoconnectOnOsBoot,
    $core.bool? autoconnectOnAppLaunch,
    $core.bool? minimizeToTray,
    $core.String? globalHotkey,
    WatchdogPowerProfile? watchdogProfile,
    Ipv6Policy? ipv6Policy,
    $core.bool? allowLanAccess,
    $core.int? autoUpdateIntervalHours,
    $core.bool? streamerMode,
    $core.bool? crashReportsEnabled,
    $core.int? mtu,
    $core.String? bootstrapDns,
    $core.bool? pinLastWorkingIp,
    RulesConfig? rules,
    TransportMode? transportMode,
  }) {
    final result = Settings._();
    if (defaultMode != null) result.defaultMode = defaultMode;
    if (autoconnectOnOsBoot != null)
      result.autoconnectOnOsBoot = autoconnectOnOsBoot;
    if (autoconnectOnAppLaunch != null)
      result.autoconnectOnAppLaunch = autoconnectOnAppLaunch;
    if (minimizeToTray != null) result.minimizeToTray = minimizeToTray;
    if (globalHotkey != null) result.globalHotkey = globalHotkey;
    if (watchdogProfile != null) result.watchdogProfile = watchdogProfile;
    if (ipv6Policy != null) result.ipv6Policy = ipv6Policy;
    if (allowLanAccess != null) result.allowLanAccess = allowLanAccess;
    if (autoUpdateIntervalHours != null)
      result.autoUpdateIntervalHours = autoUpdateIntervalHours;
    if (streamerMode != null) result.streamerMode = streamerMode;
    if (crashReportsEnabled != null)
      result.crashReportsEnabled = crashReportsEnabled;
    if (mtu != null) result.mtu = mtu;
    if (bootstrapDns != null) result.bootstrapDns = bootstrapDns;
    if (pinLastWorkingIp != null) result.pinLastWorkingIp = pinLastWorkingIp;
    if (rules != null) result.rules = rules;
    if (transportMode != null) result.transportMode = transportMode;
    return result;
  }

  Settings._();

  factory Settings.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Settings()..mergeFromBuffer(data, registry);
  factory Settings.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Settings()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Settings',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: Settings.$_createMessage)
    ..aE<ConnectionMode>(1, _omitFieldNames ? '' : 'defaultMode',
        enumValues: ConnectionMode.values)
    ..aOB(2, _omitFieldNames ? '' : 'autoconnectOnOsBoot')
    ..aOB(3, _omitFieldNames ? '' : 'autoconnectOnAppLaunch')
    ..aOB(4, _omitFieldNames ? '' : 'minimizeToTray')
    ..aOS(5, _omitFieldNames ? '' : 'globalHotkey')
    ..aE<WatchdogPowerProfile>(6, _omitFieldNames ? '' : 'watchdogProfile',
        enumValues: WatchdogPowerProfile.values)
    ..aE<Ipv6Policy>(7, _omitFieldNames ? '' : 'ipv6Policy',
        enumValues: Ipv6Policy.values)
    ..aOB(8, _omitFieldNames ? '' : 'allowLanAccess')
    ..aI(9, _omitFieldNames ? '' : 'autoUpdateIntervalHours',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(10, _omitFieldNames ? '' : 'streamerMode')
    ..aOB(11, _omitFieldNames ? '' : 'crashReportsEnabled')
    ..aI(12, _omitFieldNames ? '' : 'mtu', fieldType: $pb.PbFieldType.OU3)
    ..aOS(13, _omitFieldNames ? '' : 'bootstrapDns')
    ..aOB(14, _omitFieldNames ? '' : 'pinLastWorkingIp')
    ..aOM<RulesConfig>(15, _omitFieldNames ? '' : 'rules',
        subBuilder: RulesConfig.$_createMessage)
    ..aE<TransportMode>(16, _omitFieldNames ? '' : 'transportMode',
        enumValues: TransportMode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Settings clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Settings copyWith(void Function(Settings) updates) =>
      super.copyWith((message) => updates(message as Settings)) as Settings;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Settings() / Settings.new instead')
  static Settings create() => Settings._();
  static $pb.GeneratedMessage $_createMessage() => Settings._();
  @$core.override
  Settings createEmptyInstance() => Settings._();
  @$core.pragma('dart2js:noInline')
  static Settings getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Settings>(Settings.$_createMessage);
  static Settings? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionMode get defaultMode => $_getN(0);
  @$pb.TagNumber(1)
  set defaultMode(ConnectionMode value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDefaultMode() => $_has(0);
  @$pb.TagNumber(1)
  void clearDefaultMode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get autoconnectOnOsBoot => $_getBF(1);
  @$pb.TagNumber(2)
  set autoconnectOnOsBoot($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAutoconnectOnOsBoot() => $_has(1);
  @$pb.TagNumber(2)
  void clearAutoconnectOnOsBoot() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get autoconnectOnAppLaunch => $_getBF(2);
  @$pb.TagNumber(3)
  set autoconnectOnAppLaunch($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAutoconnectOnAppLaunch() => $_has(2);
  @$pb.TagNumber(3)
  void clearAutoconnectOnAppLaunch() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get minimizeToTray => $_getBF(3);
  @$pb.TagNumber(4)
  set minimizeToTray($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMinimizeToTray() => $_has(3);
  @$pb.TagNumber(4)
  void clearMinimizeToTray() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get globalHotkey => $_getSZ(4);
  @$pb.TagNumber(5)
  set globalHotkey($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasGlobalHotkey() => $_has(4);
  @$pb.TagNumber(5)
  void clearGlobalHotkey() => $_clearField(5);

  @$pb.TagNumber(6)
  WatchdogPowerProfile get watchdogProfile => $_getN(5);
  @$pb.TagNumber(6)
  set watchdogProfile(WatchdogPowerProfile value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasWatchdogProfile() => $_has(5);
  @$pb.TagNumber(6)
  void clearWatchdogProfile() => $_clearField(6);

  @$pb.TagNumber(7)
  Ipv6Policy get ipv6Policy => $_getN(6);
  @$pb.TagNumber(7)
  set ipv6Policy(Ipv6Policy value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasIpv6Policy() => $_has(6);
  @$pb.TagNumber(7)
  void clearIpv6Policy() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get allowLanAccess => $_getBF(7);
  @$pb.TagNumber(8)
  set allowLanAccess($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasAllowLanAccess() => $_has(7);
  @$pb.TagNumber(8)
  void clearAllowLanAccess() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get autoUpdateIntervalHours => $_getIZ(8);
  @$pb.TagNumber(9)
  set autoUpdateIntervalHours($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasAutoUpdateIntervalHours() => $_has(8);
  @$pb.TagNumber(9)
  void clearAutoUpdateIntervalHours() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get streamerMode => $_getBF(9);
  @$pb.TagNumber(10)
  set streamerMode($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasStreamerMode() => $_has(9);
  @$pb.TagNumber(10)
  void clearStreamerMode() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get crashReportsEnabled => $_getBF(10);
  @$pb.TagNumber(11)
  set crashReportsEnabled($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasCrashReportsEnabled() => $_has(10);
  @$pb.TagNumber(11)
  void clearCrashReportsEnabled() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.int get mtu => $_getIZ(11);
  @$pb.TagNumber(12)
  set mtu($core.int value) => $_setUnsignedInt32(11, value);
  @$pb.TagNumber(12)
  $core.bool hasMtu() => $_has(11);
  @$pb.TagNumber(12)
  void clearMtu() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get bootstrapDns => $_getSZ(12);
  @$pb.TagNumber(13)
  set bootstrapDns($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasBootstrapDns() => $_has(12);
  @$pb.TagNumber(13)
  void clearBootstrapDns() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.bool get pinLastWorkingIp => $_getBF(13);
  @$pb.TagNumber(14)
  set pinLastWorkingIp($core.bool value) => $_setBool(13, value);
  @$pb.TagNumber(14)
  $core.bool hasPinLastWorkingIp() => $_has(13);
  @$pb.TagNumber(14)
  void clearPinLastWorkingIp() => $_clearField(14);

  @$pb.TagNumber(15)
  RulesConfig get rules => $_getN(14);
  @$pb.TagNumber(15)
  set rules(RulesConfig value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasRules() => $_has(14);
  @$pb.TagNumber(15)
  void clearRules() => $_clearField(15);
  @$pb.TagNumber(15)
  RulesConfig ensureRules() => $_ensure(14);

  @$pb.TagNumber(16)
  TransportMode get transportMode => $_getN(15);
  @$pb.TagNumber(16)
  set transportMode(TransportMode value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasTransportMode() => $_has(15);
  @$pb.TagNumber(16)
  void clearTransportMode() => $_clearField(16);
}

class ZapretStrategy extends $pb.GeneratedMessage {
  factory ZapretStrategy({
    $core.String? id,
    $core.String? displayName,
    $core.String? description,
    $core.bool? recommended,
  }) {
    final result = ZapretStrategy._();
    if (id != null) result.id = id;
    if (displayName != null) result.displayName = displayName;
    if (description != null) result.description = description;
    if (recommended != null) result.recommended = recommended;
    return result;
  }

  ZapretStrategy._();

  factory ZapretStrategy.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretStrategy()..mergeFromBuffer(data, registry);
  factory ZapretStrategy.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretStrategy()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretStrategy',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretStrategy.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'displayName')
    ..aOS(3, _omitFieldNames ? '' : 'description')
    ..aOB(4, _omitFieldNames ? '' : 'recommended')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretStrategy clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretStrategy copyWith(void Function(ZapretStrategy) updates) =>
      super.copyWith((message) => updates(message as ZapretStrategy))
          as ZapretStrategy;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ZapretStrategy() / ZapretStrategy.new instead')
  static ZapretStrategy create() => ZapretStrategy._();
  static $pb.GeneratedMessage $_createMessage() => ZapretStrategy._();
  @$core.override
  ZapretStrategy createEmptyInstance() => ZapretStrategy._();
  @$core.pragma('dart2js:noInline')
  static ZapretStrategy getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ZapretStrategy>(
          ZapretStrategy.$_createMessage);
  static ZapretStrategy? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get displayName => $_getSZ(1);
  @$pb.TagNumber(2)
  set displayName($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDisplayName() => $_has(1);
  @$pb.TagNumber(2)
  void clearDisplayName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get description => $_getSZ(2);
  @$pb.TagNumber(3)
  set description($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDescription() => $_has(2);
  @$pb.TagNumber(3)
  void clearDescription() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get recommended => $_getBF(3);
  @$pb.TagNumber(4)
  set recommended($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasRecommended() => $_has(3);
  @$pb.TagNumber(4)
  void clearRecommended() => $_clearField(4);
}

class ZapretStatus extends $pb.GeneratedMessage {
  factory ZapretStatus({
    $core.bool? installed,
    $core.String? version,
    $core.String? previousVersion,
    $core.bool? rollbackAvailable,
    $core.bool? running,
    $core.String? activeStrategyId,
    $core.Iterable<ZapretStrategy>? strategies,
    ZapretGameFilterMode? gameFilterMode,
    ZapretIpsetMode? ipsetMode,
    $core.String? lastError,
  }) {
    final result = ZapretStatus._();
    if (installed != null) result.installed = installed;
    if (version != null) result.version = version;
    if (previousVersion != null) result.previousVersion = previousVersion;
    if (rollbackAvailable != null) result.rollbackAvailable = rollbackAvailable;
    if (running != null) result.running = running;
    if (activeStrategyId != null) result.activeStrategyId = activeStrategyId;
    if (strategies != null) result.strategies.addAll(strategies);
    if (gameFilterMode != null) result.gameFilterMode = gameFilterMode;
    if (ipsetMode != null) result.ipsetMode = ipsetMode;
    if (lastError != null) result.lastError = lastError;
    return result;
  }

  ZapretStatus._();

  factory ZapretStatus.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretStatus()..mergeFromBuffer(data, registry);
  factory ZapretStatus.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ZapretStatus()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ZapretStatus',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ZapretStatus.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'installed')
    ..aOS(2, _omitFieldNames ? '' : 'version')
    ..aOS(3, _omitFieldNames ? '' : 'previousVersion')
    ..aOB(4, _omitFieldNames ? '' : 'rollbackAvailable')
    ..aOB(5, _omitFieldNames ? '' : 'running')
    ..aOS(6, _omitFieldNames ? '' : 'activeStrategyId')
    ..pPM<ZapretStrategy>(7, _omitFieldNames ? '' : 'strategies',
        subBuilder: ZapretStrategy.$_createMessage)
    ..aE<ZapretGameFilterMode>(8, _omitFieldNames ? '' : 'gameFilterMode',
        enumValues: ZapretGameFilterMode.values)
    ..aE<ZapretIpsetMode>(9, _omitFieldNames ? '' : 'ipsetMode',
        enumValues: ZapretIpsetMode.values)
    ..aOS(10, _omitFieldNames ? '' : 'lastError')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretStatus clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ZapretStatus copyWith(void Function(ZapretStatus) updates) =>
      super.copyWith((message) => updates(message as ZapretStatus))
          as ZapretStatus;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ZapretStatus() / ZapretStatus.new instead')
  static ZapretStatus create() => ZapretStatus._();
  static $pb.GeneratedMessage $_createMessage() => ZapretStatus._();
  @$core.override
  ZapretStatus createEmptyInstance() => ZapretStatus._();
  @$core.pragma('dart2js:noInline')
  static ZapretStatus getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ZapretStatus>(
          ZapretStatus.$_createMessage);
  static ZapretStatus? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get installed => $_getBF(0);
  @$pb.TagNumber(1)
  set installed($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasInstalled() => $_has(0);
  @$pb.TagNumber(1)
  void clearInstalled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get version => $_getSZ(1);
  @$pb.TagNumber(2)
  set version($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersion() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get previousVersion => $_getSZ(2);
  @$pb.TagNumber(3)
  set previousVersion($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPreviousVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearPreviousVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get rollbackAvailable => $_getBF(3);
  @$pb.TagNumber(4)
  set rollbackAvailable($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasRollbackAvailable() => $_has(3);
  @$pb.TagNumber(4)
  void clearRollbackAvailable() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get running => $_getBF(4);
  @$pb.TagNumber(5)
  set running($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasRunning() => $_has(4);
  @$pb.TagNumber(5)
  void clearRunning() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get activeStrategyId => $_getSZ(5);
  @$pb.TagNumber(6)
  set activeStrategyId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasActiveStrategyId() => $_has(5);
  @$pb.TagNumber(6)
  void clearActiveStrategyId() => $_clearField(6);

  @$pb.TagNumber(7)
  $pb.PbList<ZapretStrategy> get strategies => $_getList(6);

  @$pb.TagNumber(8)
  ZapretGameFilterMode get gameFilterMode => $_getN(7);
  @$pb.TagNumber(8)
  set gameFilterMode(ZapretGameFilterMode value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasGameFilterMode() => $_has(7);
  @$pb.TagNumber(8)
  void clearGameFilterMode() => $_clearField(8);

  @$pb.TagNumber(9)
  ZapretIpsetMode get ipsetMode => $_getN(8);
  @$pb.TagNumber(9)
  set ipsetMode(ZapretIpsetMode value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasIpsetMode() => $_has(8);
  @$pb.TagNumber(9)
  void clearIpsetMode() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get lastError => $_getSZ(9);
  @$pb.TagNumber(10)
  set lastError($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasLastError() => $_has(9);
  @$pb.TagNumber(10)
  void clearLastError() => $_clearField(10);
}

class TimelineEntry extends $pb.GeneratedMessage {
  factory TimelineEntry({
    $fixnum.Int64? id,
    $fixnum.Int64? timestampUnixMs,
    ConnectionState? fromState,
    ConnectionState? toState,
    ReasonCode? reasonCode,
    $core.String? transitionId,
    $core.String? summary,
  }) {
    final result = TimelineEntry._();
    if (id != null) result.id = id;
    if (timestampUnixMs != null) result.timestampUnixMs = timestampUnixMs;
    if (fromState != null) result.fromState = fromState;
    if (toState != null) result.toState = toState;
    if (reasonCode != null) result.reasonCode = reasonCode;
    if (transitionId != null) result.transitionId = transitionId;
    if (summary != null) result.summary = summary;
    return result;
  }

  TimelineEntry._();

  factory TimelineEntry.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TimelineEntry()..mergeFromBuffer(data, registry);
  factory TimelineEntry.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TimelineEntry()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TimelineEntry',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: TimelineEntry.$_createMessage)
    ..a<$fixnum.Int64>(1, _omitFieldNames ? '' : 'id', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(2, _omitFieldNames ? '' : 'timestampUnixMs')
    ..aE<ConnectionState>(3, _omitFieldNames ? '' : 'fromState',
        enumValues: ConnectionState.values)
    ..aE<ConnectionState>(4, _omitFieldNames ? '' : 'toState',
        enumValues: ConnectionState.values)
    ..aE<ReasonCode>(5, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..aOS(6, _omitFieldNames ? '' : 'transitionId')
    ..aOS(7, _omitFieldNames ? '' : 'summary')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TimelineEntry clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TimelineEntry copyWith(void Function(TimelineEntry) updates) =>
      super.copyWith((message) => updates(message as TimelineEntry))
          as TimelineEntry;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TimelineEntry() / TimelineEntry.new instead')
  static TimelineEntry create() => TimelineEntry._();
  static $pb.GeneratedMessage $_createMessage() => TimelineEntry._();
  @$core.override
  TimelineEntry createEmptyInstance() => TimelineEntry._();
  @$core.pragma('dart2js:noInline')
  static TimelineEntry getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TimelineEntry>(
          TimelineEntry.$_createMessage);
  static TimelineEntry? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get id => $_getI64(0);
  @$pb.TagNumber(1)
  set id($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get timestampUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set timestampUnixMs($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTimestampUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearTimestampUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionState get fromState => $_getN(2);
  @$pb.TagNumber(3)
  set fromState(ConnectionState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasFromState() => $_has(2);
  @$pb.TagNumber(3)
  void clearFromState() => $_clearField(3);

  @$pb.TagNumber(4)
  ConnectionState get toState => $_getN(3);
  @$pb.TagNumber(4)
  set toState(ConnectionState value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasToState() => $_has(3);
  @$pb.TagNumber(4)
  void clearToState() => $_clearField(4);

  @$pb.TagNumber(5)
  ReasonCode get reasonCode => $_getN(4);
  @$pb.TagNumber(5)
  set reasonCode(ReasonCode value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasReasonCode() => $_has(4);
  @$pb.TagNumber(5)
  void clearReasonCode() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get transitionId => $_getSZ(5);
  @$pb.TagNumber(6)
  set transitionId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasTransitionId() => $_has(5);
  @$pb.TagNumber(6)
  void clearTransitionId() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get summary => $_getSZ(6);
  @$pb.TagNumber(7)
  set summary($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasSummary() => $_has(6);
  @$pb.TagNumber(7)
  void clearSummary() => $_clearField(7);
}

class HelloRequest extends $pb.GeneratedMessage {
  factory HelloRequest({
    $core.int? protocolVersion,
    $core.String? clientName,
    $core.String? clientVersion,
  }) {
    final result = HelloRequest._();
    if (protocolVersion != null) result.protocolVersion = protocolVersion;
    if (clientName != null) result.clientName = clientName;
    if (clientVersion != null) result.clientVersion = clientVersion;
    return result;
  }

  HelloRequest._();

  factory HelloRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HelloRequest()..mergeFromBuffer(data, registry);
  factory HelloRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HelloRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HelloRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: HelloRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'protocolVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'clientName')
    ..aOS(3, _omitFieldNames ? '' : 'clientVersion')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HelloRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HelloRequest copyWith(void Function(HelloRequest) updates) =>
      super.copyWith((message) => updates(message as HelloRequest))
          as HelloRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use HelloRequest() / HelloRequest.new instead')
  static HelloRequest create() => HelloRequest._();
  static $pb.GeneratedMessage $_createMessage() => HelloRequest._();
  @$core.override
  HelloRequest createEmptyInstance() => HelloRequest._();
  @$core.pragma('dart2js:noInline')
  static HelloRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<HelloRequest>(
          HelloRequest.$_createMessage);
  static HelloRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get clientName => $_getSZ(1);
  @$pb.TagNumber(2)
  set clientName($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasClientName() => $_has(1);
  @$pb.TagNumber(2)
  void clearClientName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get clientVersion => $_getSZ(2);
  @$pb.TagNumber(3)
  set clientVersion($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasClientVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientVersion() => $_clearField(3);
}

class HelloResponse extends $pb.GeneratedMessage {
  factory HelloResponse({
    $core.int? protocolVersion,
    $core.bool? compatible,
    $core.String? engineVersion,
    $core.String? xrayVersion,
    $core.String? libxrayVersion,
    $core.Iterable<$core.String>? features,
  }) {
    final result = HelloResponse._();
    if (protocolVersion != null) result.protocolVersion = protocolVersion;
    if (compatible != null) result.compatible = compatible;
    if (engineVersion != null) result.engineVersion = engineVersion;
    if (xrayVersion != null) result.xrayVersion = xrayVersion;
    if (libxrayVersion != null) result.libxrayVersion = libxrayVersion;
    if (features != null) result.features.addAll(features);
    return result;
  }

  HelloResponse._();

  factory HelloResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HelloResponse()..mergeFromBuffer(data, registry);
  factory HelloResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HelloResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HelloResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: HelloResponse.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'protocolVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2, _omitFieldNames ? '' : 'compatible')
    ..aOS(3, _omitFieldNames ? '' : 'engineVersion')
    ..aOS(4, _omitFieldNames ? '' : 'xrayVersion')
    ..aOS(5, _omitFieldNames ? '' : 'libxrayVersion')
    ..pPS(6, _omitFieldNames ? '' : 'features')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HelloResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HelloResponse copyWith(void Function(HelloResponse) updates) =>
      super.copyWith((message) => updates(message as HelloResponse))
          as HelloResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use HelloResponse() / HelloResponse.new instead')
  static HelloResponse create() => HelloResponse._();
  static $pb.GeneratedMessage $_createMessage() => HelloResponse._();
  @$core.override
  HelloResponse createEmptyInstance() => HelloResponse._();
  @$core.pragma('dart2js:noInline')
  static HelloResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<HelloResponse>(
          HelloResponse.$_createMessage);
  static HelloResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get compatible => $_getBF(1);
  @$pb.TagNumber(2)
  set compatible($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCompatible() => $_has(1);
  @$pb.TagNumber(2)
  void clearCompatible() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get engineVersion => $_getSZ(2);
  @$pb.TagNumber(3)
  set engineVersion($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEngineVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearEngineVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get xrayVersion => $_getSZ(3);
  @$pb.TagNumber(4)
  set xrayVersion($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasXrayVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearXrayVersion() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get libxrayVersion => $_getSZ(4);
  @$pb.TagNumber(5)
  set libxrayVersion($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasLibxrayVersion() => $_has(4);
  @$pb.TagNumber(5)
  void clearLibxrayVersion() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<$core.String> get features => $_getList(5);
}

class GetSnapshotRequest extends $pb.GeneratedMessage {
  factory GetSnapshotRequest({
    $core.bool? includeServers,
    $core.bool? includeTimeline,
  }) {
    final result = GetSnapshotRequest._();
    if (includeServers != null) result.includeServers = includeServers;
    if (includeTimeline != null) result.includeTimeline = includeTimeline;
    return result;
  }

  GetSnapshotRequest._();

  factory GetSnapshotRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSnapshotRequest()..mergeFromBuffer(data, registry);
  factory GetSnapshotRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSnapshotRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSnapshotRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetSnapshotRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'includeServers')
    ..aOB(2, _omitFieldNames ? '' : 'includeTimeline')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSnapshotRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSnapshotRequest copyWith(void Function(GetSnapshotRequest) updates) =>
      super.copyWith((message) => updates(message as GetSnapshotRequest))
          as GetSnapshotRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetSnapshotRequest() / GetSnapshotRequest.new instead')
  static GetSnapshotRequest create() => GetSnapshotRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetSnapshotRequest._();
  @$core.override
  GetSnapshotRequest createEmptyInstance() => GetSnapshotRequest._();
  @$core.pragma('dart2js:noInline')
  static GetSnapshotRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSnapshotRequest>(
          GetSnapshotRequest.$_createMessage);
  static GetSnapshotRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get includeServers => $_getBF(0);
  @$pb.TagNumber(1)
  set includeServers($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasIncludeServers() => $_has(0);
  @$pb.TagNumber(1)
  void clearIncludeServers() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get includeTimeline => $_getBF(1);
  @$pb.TagNumber(2)
  set includeTimeline($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasIncludeTimeline() => $_has(1);
  @$pb.TagNumber(2)
  void clearIncludeTimeline() => $_clearField(2);
}

class GetSnapshotResponse extends $pb.GeneratedMessage {
  factory GetSnapshotResponse({
    $fixnum.Int64? currentSeq,
    EngineStatus? status,
    SubscriptionInfo? subscription,
    $core.Iterable<ServerSummary>? servers,
    Settings? settings,
    ZapretStatus? zapret,
    $core.Iterable<TimelineEntry>? recentTimeline,
    $core.Iterable<SubscriptionInfo>? subscriptions,
    $core.String? activeSubscriptionId,
  }) {
    final result = GetSnapshotResponse._();
    if (currentSeq != null) result.currentSeq = currentSeq;
    if (status != null) result.status = status;
    if (subscription != null) result.subscription = subscription;
    if (servers != null) result.servers.addAll(servers);
    if (settings != null) result.settings = settings;
    if (zapret != null) result.zapret = zapret;
    if (recentTimeline != null) result.recentTimeline.addAll(recentTimeline);
    if (subscriptions != null) result.subscriptions.addAll(subscriptions);
    if (activeSubscriptionId != null)
      result.activeSubscriptionId = activeSubscriptionId;
    return result;
  }

  GetSnapshotResponse._();

  factory GetSnapshotResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSnapshotResponse()..mergeFromBuffer(data, registry);
  factory GetSnapshotResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSnapshotResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSnapshotResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetSnapshotResponse.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'currentSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<EngineStatus>(2, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..aOM<SubscriptionInfo>(3, _omitFieldNames ? '' : 'subscription',
        subBuilder: SubscriptionInfo.$_createMessage)
    ..pPM<ServerSummary>(4, _omitFieldNames ? '' : 'servers',
        subBuilder: ServerSummary.$_createMessage)
    ..aOM<Settings>(5, _omitFieldNames ? '' : 'settings',
        subBuilder: Settings.$_createMessage)
    ..aOM<ZapretStatus>(6, _omitFieldNames ? '' : 'zapret',
        subBuilder: ZapretStatus.$_createMessage)
    ..pPM<TimelineEntry>(7, _omitFieldNames ? '' : 'recentTimeline',
        subBuilder: TimelineEntry.$_createMessage)
    ..pPM<SubscriptionInfo>(8, _omitFieldNames ? '' : 'subscriptions',
        subBuilder: SubscriptionInfo.$_createMessage)
    ..aOS(9, _omitFieldNames ? '' : 'activeSubscriptionId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSnapshotResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSnapshotResponse copyWith(void Function(GetSnapshotResponse) updates) =>
      super.copyWith((message) => updates(message as GetSnapshotResponse))
          as GetSnapshotResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use GetSnapshotResponse() / GetSnapshotResponse.new instead')
  static GetSnapshotResponse create() => GetSnapshotResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetSnapshotResponse._();
  @$core.override
  GetSnapshotResponse createEmptyInstance() => GetSnapshotResponse._();
  @$core.pragma('dart2js:noInline')
  static GetSnapshotResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSnapshotResponse>(
          GetSnapshotResponse.$_createMessage);
  static GetSnapshotResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get currentSeq => $_getI64(0);
  @$pb.TagNumber(1)
  set currentSeq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCurrentSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrentSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  EngineStatus get status => $_getN(1);
  @$pb.TagNumber(2)
  set status(EngineStatus value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasStatus() => $_has(1);
  @$pb.TagNumber(2)
  void clearStatus() => $_clearField(2);
  @$pb.TagNumber(2)
  EngineStatus ensureStatus() => $_ensure(1);

  @$pb.TagNumber(3)
  SubscriptionInfo get subscription => $_getN(2);
  @$pb.TagNumber(3)
  set subscription(SubscriptionInfo value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasSubscription() => $_has(2);
  @$pb.TagNumber(3)
  void clearSubscription() => $_clearField(3);
  @$pb.TagNumber(3)
  SubscriptionInfo ensureSubscription() => $_ensure(2);

  @$pb.TagNumber(4)
  $pb.PbList<ServerSummary> get servers => $_getList(3);

  @$pb.TagNumber(5)
  Settings get settings => $_getN(4);
  @$pb.TagNumber(5)
  set settings(Settings value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasSettings() => $_has(4);
  @$pb.TagNumber(5)
  void clearSettings() => $_clearField(5);
  @$pb.TagNumber(5)
  Settings ensureSettings() => $_ensure(4);

  @$pb.TagNumber(6)
  ZapretStatus get zapret => $_getN(5);
  @$pb.TagNumber(6)
  set zapret(ZapretStatus value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasZapret() => $_has(5);
  @$pb.TagNumber(6)
  void clearZapret() => $_clearField(6);
  @$pb.TagNumber(6)
  ZapretStatus ensureZapret() => $_ensure(5);

  @$pb.TagNumber(7)
  $pb.PbList<TimelineEntry> get recentTimeline => $_getList(6);

  @$pb.TagNumber(8)
  $pb.PbList<SubscriptionInfo> get subscriptions => $_getList(7);

  @$pb.TagNumber(9)
  $core.String get activeSubscriptionId => $_getSZ(8);
  @$pb.TagNumber(9)
  set activeSubscriptionId($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasActiveSubscriptionId() => $_has(8);
  @$pb.TagNumber(9)
  void clearActiveSubscriptionId() => $_clearField(9);
}

class ConnectRequest extends $pb.GeneratedMessage {
  factory ConnectRequest({
    ConnectionMode? mode,
    $core.String? entryId,
    $core.String? targetTag,
  }) {
    final result = ConnectRequest._();
    if (mode != null) result.mode = mode;
    if (entryId != null) result.entryId = entryId;
    if (targetTag != null) result.targetTag = targetTag;
    return result;
  }

  ConnectRequest._();

  factory ConnectRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectRequest()..mergeFromBuffer(data, registry);
  factory ConnectRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ConnectRequest.$_createMessage)
    ..aE<ConnectionMode>(1, _omitFieldNames ? '' : 'mode',
        enumValues: ConnectionMode.values)
    ..aOS(2, _omitFieldNames ? '' : 'entryId')
    ..aOS(3, _omitFieldNames ? '' : 'targetTag')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectRequest copyWith(void Function(ConnectRequest) updates) =>
      super.copyWith((message) => updates(message as ConnectRequest))
          as ConnectRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConnectRequest() / ConnectRequest.new instead')
  static ConnectRequest create() => ConnectRequest._();
  static $pb.GeneratedMessage $_createMessage() => ConnectRequest._();
  @$core.override
  ConnectRequest createEmptyInstance() => ConnectRequest._();
  @$core.pragma('dart2js:noInline')
  static ConnectRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ConnectRequest>(
          ConnectRequest.$_createMessage);
  static ConnectRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionMode get mode => $_getN(0);
  @$pb.TagNumber(1)
  set mode(ConnectionMode value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMode() => $_has(0);
  @$pb.TagNumber(1)
  void clearMode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get entryId => $_getSZ(1);
  @$pb.TagNumber(2)
  set entryId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEntryId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEntryId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get targetTag => $_getSZ(2);
  @$pb.TagNumber(3)
  set targetTag($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasTargetTag() => $_has(2);
  @$pb.TagNumber(3)
  void clearTargetTag() => $_clearField(3);
}

class ConnectResponse extends $pb.GeneratedMessage {
  factory ConnectResponse({
    EngineStatus? status,
  }) {
    final result = ConnectResponse._();
    if (status != null) result.status = status;
    return result;
  }

  ConnectResponse._();

  factory ConnectResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectResponse()..mergeFromBuffer(data, registry);
  factory ConnectResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ConnectResponse.$_createMessage)
    ..aOM<EngineStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectResponse copyWith(void Function(ConnectResponse) updates) =>
      super.copyWith((message) => updates(message as ConnectResponse))
          as ConnectResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConnectResponse() / ConnectResponse.new instead')
  static ConnectResponse create() => ConnectResponse._();
  static $pb.GeneratedMessage $_createMessage() => ConnectResponse._();
  @$core.override
  ConnectResponse createEmptyInstance() => ConnectResponse._();
  @$core.pragma('dart2js:noInline')
  static ConnectResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ConnectResponse>(
          ConnectResponse.$_createMessage);
  static ConnectResponse? _defaultInstance;

  @$pb.TagNumber(1)
  EngineStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(EngineStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  EngineStatus ensureStatus() => $_ensure(0);
}

class DisconnectRequest extends $pb.GeneratedMessage {
  factory DisconnectRequest() => DisconnectRequest._();

  DisconnectRequest._();

  factory DisconnectRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DisconnectRequest()..mergeFromBuffer(data, registry);
  factory DisconnectRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DisconnectRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DisconnectRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DisconnectRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DisconnectRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DisconnectRequest copyWith(void Function(DisconnectRequest) updates) =>
      super.copyWith((message) => updates(message as DisconnectRequest))
          as DisconnectRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DisconnectRequest() / DisconnectRequest.new instead')
  static DisconnectRequest create() => DisconnectRequest._();
  static $pb.GeneratedMessage $_createMessage() => DisconnectRequest._();
  @$core.override
  DisconnectRequest createEmptyInstance() => DisconnectRequest._();
  @$core.pragma('dart2js:noInline')
  static DisconnectRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DisconnectRequest>(
          DisconnectRequest.$_createMessage);
  static DisconnectRequest? _defaultInstance;
}

class DisconnectResponse extends $pb.GeneratedMessage {
  factory DisconnectResponse({
    EngineStatus? status,
  }) {
    final result = DisconnectResponse._();
    if (status != null) result.status = status;
    return result;
  }

  DisconnectResponse._();

  factory DisconnectResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DisconnectResponse()..mergeFromBuffer(data, registry);
  factory DisconnectResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DisconnectResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DisconnectResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DisconnectResponse.$_createMessage)
    ..aOM<EngineStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DisconnectResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DisconnectResponse copyWith(void Function(DisconnectResponse) updates) =>
      super.copyWith((message) => updates(message as DisconnectResponse))
          as DisconnectResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DisconnectResponse() / DisconnectResponse.new instead')
  static DisconnectResponse create() => DisconnectResponse._();
  static $pb.GeneratedMessage $_createMessage() => DisconnectResponse._();
  @$core.override
  DisconnectResponse createEmptyInstance() => DisconnectResponse._();
  @$core.pragma('dart2js:noInline')
  static DisconnectResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DisconnectResponse>(
          DisconnectResponse.$_createMessage);
  static DisconnectResponse? _defaultInstance;

  @$pb.TagNumber(1)
  EngineStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(EngineStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  EngineStatus ensureStatus() => $_ensure(0);
}

class ResetErrorRequest extends $pb.GeneratedMessage {
  factory ResetErrorRequest() => ResetErrorRequest._();

  ResetErrorRequest._();

  factory ResetErrorRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetErrorRequest()..mergeFromBuffer(data, registry);
  factory ResetErrorRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetErrorRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetErrorRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetErrorRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetErrorRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetErrorRequest copyWith(void Function(ResetErrorRequest) updates) =>
      super.copyWith((message) => updates(message as ResetErrorRequest))
          as ResetErrorRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ResetErrorRequest() / ResetErrorRequest.new instead')
  static ResetErrorRequest create() => ResetErrorRequest._();
  static $pb.GeneratedMessage $_createMessage() => ResetErrorRequest._();
  @$core.override
  ResetErrorRequest createEmptyInstance() => ResetErrorRequest._();
  @$core.pragma('dart2js:noInline')
  static ResetErrorRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ResetErrorRequest>(
          ResetErrorRequest.$_createMessage);
  static ResetErrorRequest? _defaultInstance;
}

class ResetErrorResponse extends $pb.GeneratedMessage {
  factory ResetErrorResponse({
    EngineStatus? status,
  }) {
    final result = ResetErrorResponse._();
    if (status != null) result.status = status;
    return result;
  }

  ResetErrorResponse._();

  factory ResetErrorResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetErrorResponse()..mergeFromBuffer(data, registry);
  factory ResetErrorResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetErrorResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetErrorResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetErrorResponse.$_createMessage)
    ..aOM<EngineStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetErrorResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetErrorResponse copyWith(void Function(ResetErrorResponse) updates) =>
      super.copyWith((message) => updates(message as ResetErrorResponse))
          as ResetErrorResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ResetErrorResponse() / ResetErrorResponse.new instead')
  static ResetErrorResponse create() => ResetErrorResponse._();
  static $pb.GeneratedMessage $_createMessage() => ResetErrorResponse._();
  @$core.override
  ResetErrorResponse createEmptyInstance() => ResetErrorResponse._();
  @$core.pragma('dart2js:noInline')
  static ResetErrorResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResetErrorResponse>(
          ResetErrorResponse.$_createMessage);
  static ResetErrorResponse? _defaultInstance;

  @$pb.TagNumber(1)
  EngineStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(EngineStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  EngineStatus ensureStatus() => $_ensure(0);
}

class SubscribeEventsRequest extends $pb.GeneratedMessage {
  factory SubscribeEventsRequest({
    $fixnum.Int64? lastSeenSeq,
  }) {
    final result = SubscribeEventsRequest._();
    if (lastSeenSeq != null) result.lastSeenSeq = lastSeenSeq;
    return result;
  }

  SubscribeEventsRequest._();

  factory SubscribeEventsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscribeEventsRequest()..mergeFromBuffer(data, registry);
  factory SubscribeEventsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscribeEventsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubscribeEventsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SubscribeEventsRequest.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'lastSeenSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscribeEventsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscribeEventsRequest copyWith(
          void Function(SubscribeEventsRequest) updates) =>
      super.copyWith((message) => updates(message as SubscribeEventsRequest))
          as SubscribeEventsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SubscribeEventsRequest() / SubscribeEventsRequest.new instead')
  static SubscribeEventsRequest create() => SubscribeEventsRequest._();
  static $pb.GeneratedMessage $_createMessage() => SubscribeEventsRequest._();
  @$core.override
  SubscribeEventsRequest createEmptyInstance() => SubscribeEventsRequest._();
  @$core.pragma('dart2js:noInline')
  static SubscribeEventsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubscribeEventsRequest>(
          SubscribeEventsRequest.$_createMessage);
  static SubscribeEventsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get lastSeenSeq => $_getI64(0);
  @$pb.TagNumber(1)
  set lastSeenSeq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasLastSeenSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearLastSeenSeq() => $_clearField(1);
}

class SubscribeEventsResponse extends $pb.GeneratedMessage {
  factory SubscribeEventsResponse({
    $fixnum.Int64? currentSeq,
    $core.bool? snapshotRequired,
  }) {
    final result = SubscribeEventsResponse._();
    if (currentSeq != null) result.currentSeq = currentSeq;
    if (snapshotRequired != null) result.snapshotRequired = snapshotRequired;
    return result;
  }

  SubscribeEventsResponse._();

  factory SubscribeEventsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscribeEventsResponse()..mergeFromBuffer(data, registry);
  factory SubscribeEventsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubscribeEventsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubscribeEventsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SubscribeEventsResponse.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'currentSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2, _omitFieldNames ? '' : 'snapshotRequired')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscribeEventsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubscribeEventsResponse copyWith(
          void Function(SubscribeEventsResponse) updates) =>
      super.copyWith((message) => updates(message as SubscribeEventsResponse))
          as SubscribeEventsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SubscribeEventsResponse() / SubscribeEventsResponse.new instead')
  static SubscribeEventsResponse create() => SubscribeEventsResponse._();
  static $pb.GeneratedMessage $_createMessage() => SubscribeEventsResponse._();
  @$core.override
  SubscribeEventsResponse createEmptyInstance() => SubscribeEventsResponse._();
  @$core.pragma('dart2js:noInline')
  static SubscribeEventsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubscribeEventsResponse>(
          SubscribeEventsResponse.$_createMessage);
  static SubscribeEventsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get currentSeq => $_getI64(0);
  @$pb.TagNumber(1)
  set currentSeq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCurrentSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrentSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get snapshotRequired => $_getBF(1);
  @$pb.TagNumber(2)
  set snapshotRequired($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSnapshotRequired() => $_has(1);
  @$pb.TagNumber(2)
  void clearSnapshotRequired() => $_clearField(2);
}

enum EngineEvent_Payload {
  gap,
  stateChanged,
  speed,
  announce,
  userInfo,
  netChanged,
  timelineEvent,
  stepProgress,
  pingProgress,
  notSet
}

class EngineEvent extends $pb.GeneratedMessage {
  factory EngineEvent({
    $fixnum.Int64? seq,
    $fixnum.Int64? timestampUnixMs,
    EventGap? gap,
    StateChangedEvent? stateChanged,
    SpeedEvent? speed,
    AnnounceEvent? announce,
    UserInfoEvent? userInfo,
    NetChangedEvent? netChanged,
    TimelineEvent? timelineEvent,
    StepProgressEvent? stepProgress,
    PingProgressEvent? pingProgress,
  }) {
    final result = EngineEvent._();
    if (seq != null) result.seq = seq;
    if (timestampUnixMs != null) result.timestampUnixMs = timestampUnixMs;
    if (gap != null) result.gap = gap;
    if (stateChanged != null) result.stateChanged = stateChanged;
    if (speed != null) result.speed = speed;
    if (announce != null) result.announce = announce;
    if (userInfo != null) result.userInfo = userInfo;
    if (netChanged != null) result.netChanged = netChanged;
    if (timelineEvent != null) result.timelineEvent = timelineEvent;
    if (stepProgress != null) result.stepProgress = stepProgress;
    if (pingProgress != null) result.pingProgress = pingProgress;
    return result;
  }

  EngineEvent._();

  factory EngineEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineEvent()..mergeFromBuffer(data, registry);
  factory EngineEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineEvent()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EngineEvent_Payload>
      _EngineEvent_PayloadByTag = {
    3: EngineEvent_Payload.gap,
    4: EngineEvent_Payload.stateChanged,
    5: EngineEvent_Payload.speed,
    6: EngineEvent_Payload.announce,
    7: EngineEvent_Payload.userInfo,
    8: EngineEvent_Payload.netChanged,
    9: EngineEvent_Payload.timelineEvent,
    10: EngineEvent_Payload.stepProgress,
    11: EngineEvent_Payload.pingProgress,
    0: EngineEvent_Payload.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EngineEvent.$_createMessage)
    ..oo(0, [3, 4, 5, 6, 7, 8, 9, 10, 11])
    ..a<$fixnum.Int64>(1, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(2, _omitFieldNames ? '' : 'timestampUnixMs')
    ..aOM<EventGap>(3, _omitFieldNames ? '' : 'gap',
        subBuilder: EventGap.$_createMessage)
    ..aOM<StateChangedEvent>(4, _omitFieldNames ? '' : 'stateChanged',
        subBuilder: StateChangedEvent.$_createMessage)
    ..aOM<SpeedEvent>(5, _omitFieldNames ? '' : 'speed',
        subBuilder: SpeedEvent.$_createMessage)
    ..aOM<AnnounceEvent>(6, _omitFieldNames ? '' : 'announce',
        subBuilder: AnnounceEvent.$_createMessage)
    ..aOM<UserInfoEvent>(7, _omitFieldNames ? '' : 'userInfo',
        subBuilder: UserInfoEvent.$_createMessage)
    ..aOM<NetChangedEvent>(8, _omitFieldNames ? '' : 'netChanged',
        subBuilder: NetChangedEvent.$_createMessage)
    ..aOM<TimelineEvent>(9, _omitFieldNames ? '' : 'timelineEvent',
        subBuilder: TimelineEvent.$_createMessage)
    ..aOM<StepProgressEvent>(10, _omitFieldNames ? '' : 'stepProgress',
        subBuilder: StepProgressEvent.$_createMessage)
    ..aOM<PingProgressEvent>(11, _omitFieldNames ? '' : 'pingProgress',
        subBuilder: PingProgressEvent.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineEvent copyWith(void Function(EngineEvent) updates) =>
      super.copyWith((message) => updates(message as EngineEvent))
          as EngineEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineEvent() / EngineEvent.new instead')
  static EngineEvent create() => EngineEvent._();
  static $pb.GeneratedMessage $_createMessage() => EngineEvent._();
  @$core.override
  EngineEvent createEmptyInstance() => EngineEvent._();
  @$core.pragma('dart2js:noInline')
  static EngineEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineEvent>(
          EngineEvent.$_createMessage);
  static EngineEvent? _defaultInstance;

  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  @$pb.TagNumber(8)
  @$pb.TagNumber(9)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  EngineEvent_Payload whichPayload() =>
      _EngineEvent_PayloadByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  @$pb.TagNumber(8)
  @$pb.TagNumber(9)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  void clearPayload() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $fixnum.Int64 get seq => $_getI64(0);
  @$pb.TagNumber(1)
  set seq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get timestampUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set timestampUnixMs($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTimestampUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearTimestampUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  EventGap get gap => $_getN(2);
  @$pb.TagNumber(3)
  set gap(EventGap value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasGap() => $_has(2);
  @$pb.TagNumber(3)
  void clearGap() => $_clearField(3);
  @$pb.TagNumber(3)
  EventGap ensureGap() => $_ensure(2);

  @$pb.TagNumber(4)
  StateChangedEvent get stateChanged => $_getN(3);
  @$pb.TagNumber(4)
  set stateChanged(StateChangedEvent value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasStateChanged() => $_has(3);
  @$pb.TagNumber(4)
  void clearStateChanged() => $_clearField(4);
  @$pb.TagNumber(4)
  StateChangedEvent ensureStateChanged() => $_ensure(3);

  @$pb.TagNumber(5)
  SpeedEvent get speed => $_getN(4);
  @$pb.TagNumber(5)
  set speed(SpeedEvent value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasSpeed() => $_has(4);
  @$pb.TagNumber(5)
  void clearSpeed() => $_clearField(5);
  @$pb.TagNumber(5)
  SpeedEvent ensureSpeed() => $_ensure(4);

  @$pb.TagNumber(6)
  AnnounceEvent get announce => $_getN(5);
  @$pb.TagNumber(6)
  set announce(AnnounceEvent value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasAnnounce() => $_has(5);
  @$pb.TagNumber(6)
  void clearAnnounce() => $_clearField(6);
  @$pb.TagNumber(6)
  AnnounceEvent ensureAnnounce() => $_ensure(5);

  @$pb.TagNumber(7)
  UserInfoEvent get userInfo => $_getN(6);
  @$pb.TagNumber(7)
  set userInfo(UserInfoEvent value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasUserInfo() => $_has(6);
  @$pb.TagNumber(7)
  void clearUserInfo() => $_clearField(7);
  @$pb.TagNumber(7)
  UserInfoEvent ensureUserInfo() => $_ensure(6);

  @$pb.TagNumber(8)
  NetChangedEvent get netChanged => $_getN(7);
  @$pb.TagNumber(8)
  set netChanged(NetChangedEvent value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasNetChanged() => $_has(7);
  @$pb.TagNumber(8)
  void clearNetChanged() => $_clearField(8);
  @$pb.TagNumber(8)
  NetChangedEvent ensureNetChanged() => $_ensure(7);

  @$pb.TagNumber(9)
  TimelineEvent get timelineEvent => $_getN(8);
  @$pb.TagNumber(9)
  set timelineEvent(TimelineEvent value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasTimelineEvent() => $_has(8);
  @$pb.TagNumber(9)
  void clearTimelineEvent() => $_clearField(9);
  @$pb.TagNumber(9)
  TimelineEvent ensureTimelineEvent() => $_ensure(8);

  @$pb.TagNumber(10)
  StepProgressEvent get stepProgress => $_getN(9);
  @$pb.TagNumber(10)
  set stepProgress(StepProgressEvent value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasStepProgress() => $_has(9);
  @$pb.TagNumber(10)
  void clearStepProgress() => $_clearField(10);
  @$pb.TagNumber(10)
  StepProgressEvent ensureStepProgress() => $_ensure(9);

  @$pb.TagNumber(11)
  PingProgressEvent get pingProgress => $_getN(10);
  @$pb.TagNumber(11)
  set pingProgress(PingProgressEvent value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasPingProgress() => $_has(10);
  @$pb.TagNumber(11)
  void clearPingProgress() => $_clearField(11);
  @$pb.TagNumber(11)
  PingProgressEvent ensurePingProgress() => $_ensure(10);
}

class EventGap extends $pb.GeneratedMessage {
  factory EventGap({
    $fixnum.Int64? expectedSeq,
    $fixnum.Int64? actualSeq,
    $fixnum.Int64? droppedCount,
  }) {
    final result = EventGap._();
    if (expectedSeq != null) result.expectedSeq = expectedSeq;
    if (actualSeq != null) result.actualSeq = actualSeq;
    if (droppedCount != null) result.droppedCount = droppedCount;
    return result;
  }

  EventGap._();

  factory EventGap.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventGap()..mergeFromBuffer(data, registry);
  factory EventGap.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventGap()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EventGap',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: EventGap.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'expectedSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'actualSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'droppedCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventGap clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventGap copyWith(void Function(EventGap) updates) =>
      super.copyWith((message) => updates(message as EventGap)) as EventGap;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EventGap() / EventGap.new instead')
  static EventGap create() => EventGap._();
  static $pb.GeneratedMessage $_createMessage() => EventGap._();
  @$core.override
  EventGap createEmptyInstance() => EventGap._();
  @$core.pragma('dart2js:noInline')
  static EventGap getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EventGap>(EventGap.$_createMessage);
  static EventGap? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get expectedSeq => $_getI64(0);
  @$pb.TagNumber(1)
  set expectedSeq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasExpectedSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get actualSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set actualSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasActualSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearActualSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get droppedCount => $_getI64(2);
  @$pb.TagNumber(3)
  set droppedCount($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDroppedCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearDroppedCount() => $_clearField(3);
}

class StateChangedEvent extends $pb.GeneratedMessage {
  factory StateChangedEvent({
    ConnectionState? previousState,
    ConnectionState? currentState,
    ReasonCode? reasonCode,
    $core.String? transitionId,
    EngineStatus? status,
  }) {
    final result = StateChangedEvent._();
    if (previousState != null) result.previousState = previousState;
    if (currentState != null) result.currentState = currentState;
    if (reasonCode != null) result.reasonCode = reasonCode;
    if (transitionId != null) result.transitionId = transitionId;
    if (status != null) result.status = status;
    return result;
  }

  StateChangedEvent._();

  factory StateChangedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StateChangedEvent()..mergeFromBuffer(data, registry);
  factory StateChangedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StateChangedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StateChangedEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StateChangedEvent.$_createMessage)
    ..aE<ConnectionState>(1, _omitFieldNames ? '' : 'previousState',
        enumValues: ConnectionState.values)
    ..aE<ConnectionState>(2, _omitFieldNames ? '' : 'currentState',
        enumValues: ConnectionState.values)
    ..aE<ReasonCode>(3, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..aOS(4, _omitFieldNames ? '' : 'transitionId')
    ..aOM<EngineStatus>(5, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StateChangedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StateChangedEvent copyWith(void Function(StateChangedEvent) updates) =>
      super.copyWith((message) => updates(message as StateChangedEvent))
          as StateChangedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use StateChangedEvent() / StateChangedEvent.new instead')
  static StateChangedEvent create() => StateChangedEvent._();
  static $pb.GeneratedMessage $_createMessage() => StateChangedEvent._();
  @$core.override
  StateChangedEvent createEmptyInstance() => StateChangedEvent._();
  @$core.pragma('dart2js:noInline')
  static StateChangedEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<StateChangedEvent>(
          StateChangedEvent.$_createMessage);
  static StateChangedEvent? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionState get previousState => $_getN(0);
  @$pb.TagNumber(1)
  set previousState(ConnectionState value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasPreviousState() => $_has(0);
  @$pb.TagNumber(1)
  void clearPreviousState() => $_clearField(1);

  @$pb.TagNumber(2)
  ConnectionState get currentState => $_getN(1);
  @$pb.TagNumber(2)
  set currentState(ConnectionState value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasCurrentState() => $_has(1);
  @$pb.TagNumber(2)
  void clearCurrentState() => $_clearField(2);

  @$pb.TagNumber(3)
  ReasonCode get reasonCode => $_getN(2);
  @$pb.TagNumber(3)
  set reasonCode(ReasonCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReasonCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearReasonCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get transitionId => $_getSZ(3);
  @$pb.TagNumber(4)
  set transitionId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTransitionId() => $_has(3);
  @$pb.TagNumber(4)
  void clearTransitionId() => $_clearField(4);

  @$pb.TagNumber(5)
  EngineStatus get status => $_getN(4);
  @$pb.TagNumber(5)
  set status(EngineStatus value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasStatus() => $_has(4);
  @$pb.TagNumber(5)
  void clearStatus() => $_clearField(5);
  @$pb.TagNumber(5)
  EngineStatus ensureStatus() => $_ensure(4);
}

class SpeedEvent extends $pb.GeneratedMessage {
  factory SpeedEvent({
    $fixnum.Int64? vpnDownBps,
    $fixnum.Int64? vpnUpBps,
    $fixnum.Int64? directDownBps,
    $fixnum.Int64? directUpBps,
    $fixnum.Int64? vpnTotalRxBytes,
    $fixnum.Int64? vpnTotalTxBytes,
  }) {
    final result = SpeedEvent._();
    if (vpnDownBps != null) result.vpnDownBps = vpnDownBps;
    if (vpnUpBps != null) result.vpnUpBps = vpnUpBps;
    if (directDownBps != null) result.directDownBps = directDownBps;
    if (directUpBps != null) result.directUpBps = directUpBps;
    if (vpnTotalRxBytes != null) result.vpnTotalRxBytes = vpnTotalRxBytes;
    if (vpnTotalTxBytes != null) result.vpnTotalTxBytes = vpnTotalTxBytes;
    return result;
  }

  SpeedEvent._();

  factory SpeedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SpeedEvent()..mergeFromBuffer(data, registry);
  factory SpeedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SpeedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SpeedEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SpeedEvent.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'vpnDownBps', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'vpnUpBps', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'directDownBps', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'directUpBps', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'vpnTotalRxBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'vpnTotalTxBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SpeedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SpeedEvent copyWith(void Function(SpeedEvent) updates) =>
      super.copyWith((message) => updates(message as SpeedEvent)) as SpeedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SpeedEvent() / SpeedEvent.new instead')
  static SpeedEvent create() => SpeedEvent._();
  static $pb.GeneratedMessage $_createMessage() => SpeedEvent._();
  @$core.override
  SpeedEvent createEmptyInstance() => SpeedEvent._();
  @$core.pragma('dart2js:noInline')
  static SpeedEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SpeedEvent>(SpeedEvent.$_createMessage);
  static SpeedEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get vpnDownBps => $_getI64(0);
  @$pb.TagNumber(1)
  set vpnDownBps($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasVpnDownBps() => $_has(0);
  @$pb.TagNumber(1)
  void clearVpnDownBps() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get vpnUpBps => $_getI64(1);
  @$pb.TagNumber(2)
  set vpnUpBps($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasVpnUpBps() => $_has(1);
  @$pb.TagNumber(2)
  void clearVpnUpBps() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get directDownBps => $_getI64(2);
  @$pb.TagNumber(3)
  set directDownBps($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDirectDownBps() => $_has(2);
  @$pb.TagNumber(3)
  void clearDirectDownBps() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get directUpBps => $_getI64(3);
  @$pb.TagNumber(4)
  set directUpBps($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDirectUpBps() => $_has(3);
  @$pb.TagNumber(4)
  void clearDirectUpBps() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get vpnTotalRxBytes => $_getI64(4);
  @$pb.TagNumber(5)
  set vpnTotalRxBytes($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasVpnTotalRxBytes() => $_has(4);
  @$pb.TagNumber(5)
  void clearVpnTotalRxBytes() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get vpnTotalTxBytes => $_getI64(5);
  @$pb.TagNumber(6)
  set vpnTotalTxBytes($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasVpnTotalTxBytes() => $_has(5);
  @$pb.TagNumber(6)
  void clearVpnTotalTxBytes() => $_clearField(6);
}

class AnnounceEvent extends $pb.GeneratedMessage {
  factory AnnounceEvent({
    $core.String? text,
    $core.String? sha256Hash,
    $core.String? url,
  }) {
    final result = AnnounceEvent._();
    if (text != null) result.text = text;
    if (sha256Hash != null) result.sha256Hash = sha256Hash;
    if (url != null) result.url = url;
    return result;
  }

  AnnounceEvent._();

  factory AnnounceEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AnnounceEvent()..mergeFromBuffer(data, registry);
  factory AnnounceEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AnnounceEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AnnounceEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: AnnounceEvent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'text')
    ..aOS(2, _omitFieldNames ? '' : 'sha256Hash')
    ..aOS(3, _omitFieldNames ? '' : 'url')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AnnounceEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AnnounceEvent copyWith(void Function(AnnounceEvent) updates) =>
      super.copyWith((message) => updates(message as AnnounceEvent))
          as AnnounceEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AnnounceEvent() / AnnounceEvent.new instead')
  static AnnounceEvent create() => AnnounceEvent._();
  static $pb.GeneratedMessage $_createMessage() => AnnounceEvent._();
  @$core.override
  AnnounceEvent createEmptyInstance() => AnnounceEvent._();
  @$core.pragma('dart2js:noInline')
  static AnnounceEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AnnounceEvent>(
          AnnounceEvent.$_createMessage);
  static AnnounceEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get text => $_getSZ(0);
  @$pb.TagNumber(1)
  set text($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasText() => $_has(0);
  @$pb.TagNumber(1)
  void clearText() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sha256Hash => $_getSZ(1);
  @$pb.TagNumber(2)
  set sha256Hash($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSha256Hash() => $_has(1);
  @$pb.TagNumber(2)
  void clearSha256Hash() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get url => $_getSZ(2);
  @$pb.TagNumber(3)
  set url($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearUrl() => $_clearField(3);
}

class UserInfoEvent extends $pb.GeneratedMessage {
  factory UserInfoEvent({
    SubscriptionInfo? subscription,
  }) {
    final result = UserInfoEvent._();
    if (subscription != null) result.subscription = subscription;
    return result;
  }

  UserInfoEvent._();

  factory UserInfoEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UserInfoEvent()..mergeFromBuffer(data, registry);
  factory UserInfoEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UserInfoEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UserInfoEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: UserInfoEvent.$_createMessage)
    ..aOM<SubscriptionInfo>(1, _omitFieldNames ? '' : 'subscription',
        subBuilder: SubscriptionInfo.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UserInfoEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UserInfoEvent copyWith(void Function(UserInfoEvent) updates) =>
      super.copyWith((message) => updates(message as UserInfoEvent))
          as UserInfoEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UserInfoEvent() / UserInfoEvent.new instead')
  static UserInfoEvent create() => UserInfoEvent._();
  static $pb.GeneratedMessage $_createMessage() => UserInfoEvent._();
  @$core.override
  UserInfoEvent createEmptyInstance() => UserInfoEvent._();
  @$core.pragma('dart2js:noInline')
  static UserInfoEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UserInfoEvent>(
          UserInfoEvent.$_createMessage);
  static UserInfoEvent? _defaultInstance;

  @$pb.TagNumber(1)
  SubscriptionInfo get subscription => $_getN(0);
  @$pb.TagNumber(1)
  set subscription(SubscriptionInfo value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscription() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscription() => $_clearField(1);
  @$pb.TagNumber(1)
  SubscriptionInfo ensureSubscription() => $_ensure(0);
}

class NetChangedEvent extends $pb.GeneratedMessage {
  factory NetChangedEvent({
    NetworkFingerprint? network,
  }) {
    final result = NetChangedEvent._();
    if (network != null) result.network = network;
    return result;
  }

  NetChangedEvent._();

  factory NetChangedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetChangedEvent()..mergeFromBuffer(data, registry);
  factory NetChangedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetChangedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NetChangedEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: NetChangedEvent.$_createMessage)
    ..aOM<NetworkFingerprint>(1, _omitFieldNames ? '' : 'network',
        subBuilder: NetworkFingerprint.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetChangedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetChangedEvent copyWith(void Function(NetChangedEvent) updates) =>
      super.copyWith((message) => updates(message as NetChangedEvent))
          as NetChangedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use NetChangedEvent() / NetChangedEvent.new instead')
  static NetChangedEvent create() => NetChangedEvent._();
  static $pb.GeneratedMessage $_createMessage() => NetChangedEvent._();
  @$core.override
  NetChangedEvent createEmptyInstance() => NetChangedEvent._();
  @$core.pragma('dart2js:noInline')
  static NetChangedEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<NetChangedEvent>(
          NetChangedEvent.$_createMessage);
  static NetChangedEvent? _defaultInstance;

  @$pb.TagNumber(1)
  NetworkFingerprint get network => $_getN(0);
  @$pb.TagNumber(1)
  set network(NetworkFingerprint value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasNetwork() => $_has(0);
  @$pb.TagNumber(1)
  void clearNetwork() => $_clearField(1);
  @$pb.TagNumber(1)
  NetworkFingerprint ensureNetwork() => $_ensure(0);
}

class TimelineEvent extends $pb.GeneratedMessage {
  factory TimelineEvent({
    TimelineEntry? entry,
  }) {
    final result = TimelineEvent._();
    if (entry != null) result.entry = entry;
    return result;
  }

  TimelineEvent._();

  factory TimelineEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TimelineEvent()..mergeFromBuffer(data, registry);
  factory TimelineEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TimelineEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TimelineEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: TimelineEvent.$_createMessage)
    ..aOM<TimelineEntry>(1, _omitFieldNames ? '' : 'entry',
        subBuilder: TimelineEntry.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TimelineEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TimelineEvent copyWith(void Function(TimelineEvent) updates) =>
      super.copyWith((message) => updates(message as TimelineEvent))
          as TimelineEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TimelineEvent() / TimelineEvent.new instead')
  static TimelineEvent create() => TimelineEvent._();
  static $pb.GeneratedMessage $_createMessage() => TimelineEvent._();
  @$core.override
  TimelineEvent createEmptyInstance() => TimelineEvent._();
  @$core.pragma('dart2js:noInline')
  static TimelineEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TimelineEvent>(
          TimelineEvent.$_createMessage);
  static TimelineEvent? _defaultInstance;

  @$pb.TagNumber(1)
  TimelineEntry get entry => $_getN(0);
  @$pb.TagNumber(1)
  set entry(TimelineEntry value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasEntry() => $_has(0);
  @$pb.TagNumber(1)
  void clearEntry() => $_clearField(1);
  @$pb.TagNumber(1)
  TimelineEntry ensureEntry() => $_ensure(0);
}

class StepProgressEvent extends $pb.GeneratedMessage {
  factory StepProgressEvent({
    $core.String? operationId,
    StepTaskKind? taskKind,
    $core.int? stepIndex,
    $core.int? totalSteps,
    $core.String? stepId,
    $core.String? title,
    StepStatus? status,
    $core.String? detail,
    $fixnum.Int64? elapsedMs,
    $core.bool? finished,
    $core.bool? cancelled,
    ReasonCode? reasonCode,
  }) {
    final result = StepProgressEvent._();
    if (operationId != null) result.operationId = operationId;
    if (taskKind != null) result.taskKind = taskKind;
    if (stepIndex != null) result.stepIndex = stepIndex;
    if (totalSteps != null) result.totalSteps = totalSteps;
    if (stepId != null) result.stepId = stepId;
    if (title != null) result.title = title;
    if (status != null) result.status = status;
    if (detail != null) result.detail = detail;
    if (elapsedMs != null) result.elapsedMs = elapsedMs;
    if (finished != null) result.finished = finished;
    if (cancelled != null) result.cancelled = cancelled;
    if (reasonCode != null) result.reasonCode = reasonCode;
    return result;
  }

  StepProgressEvent._();

  factory StepProgressEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StepProgressEvent()..mergeFromBuffer(data, registry);
  factory StepProgressEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StepProgressEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StepProgressEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StepProgressEvent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aE<StepTaskKind>(2, _omitFieldNames ? '' : 'taskKind',
        enumValues: StepTaskKind.values)
    ..aI(3, _omitFieldNames ? '' : 'stepIndex', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'totalSteps', fieldType: $pb.PbFieldType.OU3)
    ..aOS(5, _omitFieldNames ? '' : 'stepId')
    ..aOS(6, _omitFieldNames ? '' : 'title')
    ..aE<StepStatus>(7, _omitFieldNames ? '' : 'status',
        enumValues: StepStatus.values)
    ..aOS(8, _omitFieldNames ? '' : 'detail')
    ..aInt64(9, _omitFieldNames ? '' : 'elapsedMs')
    ..aOB(10, _omitFieldNames ? '' : 'finished')
    ..aOB(11, _omitFieldNames ? '' : 'cancelled')
    ..aE<ReasonCode>(12, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StepProgressEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StepProgressEvent copyWith(void Function(StepProgressEvent) updates) =>
      super.copyWith((message) => updates(message as StepProgressEvent))
          as StepProgressEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use StepProgressEvent() / StepProgressEvent.new instead')
  static StepProgressEvent create() => StepProgressEvent._();
  static $pb.GeneratedMessage $_createMessage() => StepProgressEvent._();
  @$core.override
  StepProgressEvent createEmptyInstance() => StepProgressEvent._();
  @$core.pragma('dart2js:noInline')
  static StepProgressEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<StepProgressEvent>(
          StepProgressEvent.$_createMessage);
  static StepProgressEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  StepTaskKind get taskKind => $_getN(1);
  @$pb.TagNumber(2)
  set taskKind(StepTaskKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasTaskKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearTaskKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get stepIndex => $_getIZ(2);
  @$pb.TagNumber(3)
  set stepIndex($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStepIndex() => $_has(2);
  @$pb.TagNumber(3)
  void clearStepIndex() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get totalSteps => $_getIZ(3);
  @$pb.TagNumber(4)
  set totalSteps($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTotalSteps() => $_has(3);
  @$pb.TagNumber(4)
  void clearTotalSteps() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get stepId => $_getSZ(4);
  @$pb.TagNumber(5)
  set stepId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasStepId() => $_has(4);
  @$pb.TagNumber(5)
  void clearStepId() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get title => $_getSZ(5);
  @$pb.TagNumber(6)
  set title($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasTitle() => $_has(5);
  @$pb.TagNumber(6)
  void clearTitle() => $_clearField(6);

  @$pb.TagNumber(7)
  StepStatus get status => $_getN(6);
  @$pb.TagNumber(7)
  set status(StepStatus value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasStatus() => $_has(6);
  @$pb.TagNumber(7)
  void clearStatus() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get detail => $_getSZ(7);
  @$pb.TagNumber(8)
  set detail($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasDetail() => $_has(7);
  @$pb.TagNumber(8)
  void clearDetail() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get elapsedMs => $_getI64(8);
  @$pb.TagNumber(9)
  set elapsedMs($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasElapsedMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearElapsedMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get finished => $_getBF(9);
  @$pb.TagNumber(10)
  set finished($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasFinished() => $_has(9);
  @$pb.TagNumber(10)
  void clearFinished() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get cancelled => $_getBF(10);
  @$pb.TagNumber(11)
  set cancelled($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasCancelled() => $_has(10);
  @$pb.TagNumber(11)
  void clearCancelled() => $_clearField(11);

  @$pb.TagNumber(12)
  ReasonCode get reasonCode => $_getN(11);
  @$pb.TagNumber(12)
  set reasonCode(ReasonCode value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasReasonCode() => $_has(11);
  @$pb.TagNumber(12)
  void clearReasonCode() => $_clearField(12);
}

class PingProgressEvent extends $pb.GeneratedMessage {
  factory PingProgressEvent({
    $core.String? operationId,
    $core.String? entryId,
    $core.int? latencyMs,
    $core.bool? success,
    $core.int? completed,
    $core.int? total,
    $core.bool? finished,
    $core.bool? cancelled,
  }) {
    final result = PingProgressEvent._();
    if (operationId != null) result.operationId = operationId;
    if (entryId != null) result.entryId = entryId;
    if (latencyMs != null) result.latencyMs = latencyMs;
    if (success != null) result.success = success;
    if (completed != null) result.completed = completed;
    if (total != null) result.total = total;
    if (finished != null) result.finished = finished;
    if (cancelled != null) result.cancelled = cancelled;
    return result;
  }

  PingProgressEvent._();

  factory PingProgressEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingProgressEvent()..mergeFromBuffer(data, registry);
  factory PingProgressEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingProgressEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PingProgressEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: PingProgressEvent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aOS(2, _omitFieldNames ? '' : 'entryId')
    ..aI(3, _omitFieldNames ? '' : 'latencyMs')
    ..aOB(4, _omitFieldNames ? '' : 'success')
    ..aI(5, _omitFieldNames ? '' : 'completed', fieldType: $pb.PbFieldType.OU3)
    ..aI(6, _omitFieldNames ? '' : 'total', fieldType: $pb.PbFieldType.OU3)
    ..aOB(7, _omitFieldNames ? '' : 'finished')
    ..aOB(8, _omitFieldNames ? '' : 'cancelled')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingProgressEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingProgressEvent copyWith(void Function(PingProgressEvent) updates) =>
      super.copyWith((message) => updates(message as PingProgressEvent))
          as PingProgressEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PingProgressEvent() / PingProgressEvent.new instead')
  static PingProgressEvent create() => PingProgressEvent._();
  static $pb.GeneratedMessage $_createMessage() => PingProgressEvent._();
  @$core.override
  PingProgressEvent createEmptyInstance() => PingProgressEvent._();
  @$core.pragma('dart2js:noInline')
  static PingProgressEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PingProgressEvent>(
          PingProgressEvent.$_createMessage);
  static PingProgressEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get entryId => $_getSZ(1);
  @$pb.TagNumber(2)
  set entryId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEntryId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEntryId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get latencyMs => $_getIZ(2);
  @$pb.TagNumber(3)
  set latencyMs($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLatencyMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearLatencyMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get success => $_getBF(3);
  @$pb.TagNumber(4)
  set success($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSuccess() => $_has(3);
  @$pb.TagNumber(4)
  void clearSuccess() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get completed => $_getIZ(4);
  @$pb.TagNumber(5)
  set completed($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCompleted() => $_has(4);
  @$pb.TagNumber(5)
  void clearCompleted() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get total => $_getIZ(5);
  @$pb.TagNumber(6)
  set total($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasTotal() => $_has(5);
  @$pb.TagNumber(6)
  void clearTotal() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get finished => $_getBF(6);
  @$pb.TagNumber(7)
  set finished($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(7)
  $core.bool hasFinished() => $_has(6);
  @$pb.TagNumber(7)
  void clearFinished() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get cancelled => $_getBF(7);
  @$pb.TagNumber(8)
  set cancelled($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasCancelled() => $_has(7);
  @$pb.TagNumber(8)
  void clearCancelled() => $_clearField(8);
}

class AddSubscriptionRequest extends $pb.GeneratedMessage {
  factory AddSubscriptionRequest({
    $core.String? url,
    $core.String? titleOverride,
  }) {
    final result = AddSubscriptionRequest._();
    if (url != null) result.url = url;
    if (titleOverride != null) result.titleOverride = titleOverride;
    return result;
  }

  AddSubscriptionRequest._();

  factory AddSubscriptionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddSubscriptionRequest()..mergeFromBuffer(data, registry);
  factory AddSubscriptionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddSubscriptionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddSubscriptionRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: AddSubscriptionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..aOS(2, _omitFieldNames ? '' : 'titleOverride')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddSubscriptionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddSubscriptionRequest copyWith(
          void Function(AddSubscriptionRequest) updates) =>
      super.copyWith((message) => updates(message as AddSubscriptionRequest))
          as AddSubscriptionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AddSubscriptionRequest() / AddSubscriptionRequest.new instead')
  static AddSubscriptionRequest create() => AddSubscriptionRequest._();
  static $pb.GeneratedMessage $_createMessage() => AddSubscriptionRequest._();
  @$core.override
  AddSubscriptionRequest createEmptyInstance() => AddSubscriptionRequest._();
  @$core.pragma('dart2js:noInline')
  static AddSubscriptionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AddSubscriptionRequest>(
          AddSubscriptionRequest.$_createMessage);
  static AddSubscriptionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get titleOverride => $_getSZ(1);
  @$pb.TagNumber(2)
  set titleOverride($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTitleOverride() => $_has(1);
  @$pb.TagNumber(2)
  void clearTitleOverride() => $_clearField(2);
}

class AddSubscriptionResponse extends $pb.GeneratedMessage {
  factory AddSubscriptionResponse({
    SubscriptionInfo? subscription,
    $core.Iterable<ServerSummary>? servers,
    ReasonCode? reasonCode,
  }) {
    final result = AddSubscriptionResponse._();
    if (subscription != null) result.subscription = subscription;
    if (servers != null) result.servers.addAll(servers);
    if (reasonCode != null) result.reasonCode = reasonCode;
    return result;
  }

  AddSubscriptionResponse._();

  factory AddSubscriptionResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddSubscriptionResponse()..mergeFromBuffer(data, registry);
  factory AddSubscriptionResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddSubscriptionResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddSubscriptionResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: AddSubscriptionResponse.$_createMessage)
    ..aOM<SubscriptionInfo>(1, _omitFieldNames ? '' : 'subscription',
        subBuilder: SubscriptionInfo.$_createMessage)
    ..pPM<ServerSummary>(2, _omitFieldNames ? '' : 'servers',
        subBuilder: ServerSummary.$_createMessage)
    ..aE<ReasonCode>(3, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddSubscriptionResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddSubscriptionResponse copyWith(
          void Function(AddSubscriptionResponse) updates) =>
      super.copyWith((message) => updates(message as AddSubscriptionResponse))
          as AddSubscriptionResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AddSubscriptionResponse() / AddSubscriptionResponse.new instead')
  static AddSubscriptionResponse create() => AddSubscriptionResponse._();
  static $pb.GeneratedMessage $_createMessage() => AddSubscriptionResponse._();
  @$core.override
  AddSubscriptionResponse createEmptyInstance() => AddSubscriptionResponse._();
  @$core.pragma('dart2js:noInline')
  static AddSubscriptionResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AddSubscriptionResponse>(
          AddSubscriptionResponse.$_createMessage);
  static AddSubscriptionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  SubscriptionInfo get subscription => $_getN(0);
  @$pb.TagNumber(1)
  set subscription(SubscriptionInfo value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscription() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscription() => $_clearField(1);
  @$pb.TagNumber(1)
  SubscriptionInfo ensureSubscription() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<ServerSummary> get servers => $_getList(1);

  @$pb.TagNumber(3)
  ReasonCode get reasonCode => $_getN(2);
  @$pb.TagNumber(3)
  set reasonCode(ReasonCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReasonCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearReasonCode() => $_clearField(3);
}

class RefreshSubscriptionRequest extends $pb.GeneratedMessage {
  factory RefreshSubscriptionRequest({
    $core.String? subscriptionId,
    $core.bool? force,
  }) {
    final result = RefreshSubscriptionRequest._();
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    if (force != null) result.force = force;
    return result;
  }

  RefreshSubscriptionRequest._();

  factory RefreshSubscriptionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshSubscriptionRequest()..mergeFromBuffer(data, registry);
  factory RefreshSubscriptionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshSubscriptionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshSubscriptionRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RefreshSubscriptionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subscriptionId')
    ..aOB(2, _omitFieldNames ? '' : 'force')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshSubscriptionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshSubscriptionRequest copyWith(
          void Function(RefreshSubscriptionRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshSubscriptionRequest))
          as RefreshSubscriptionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshSubscriptionRequest() / RefreshSubscriptionRequest.new instead')
  static RefreshSubscriptionRequest create() => RefreshSubscriptionRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshSubscriptionRequest._();
  @$core.override
  RefreshSubscriptionRequest createEmptyInstance() =>
      RefreshSubscriptionRequest._();
  @$core.pragma('dart2js:noInline')
  static RefreshSubscriptionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshSubscriptionRequest>(
          RefreshSubscriptionRequest.$_createMessage);
  static RefreshSubscriptionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set subscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get force => $_getBF(1);
  @$pb.TagNumber(2)
  set force($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasForce() => $_has(1);
  @$pb.TagNumber(2)
  void clearForce() => $_clearField(2);
}

class RefreshSubscriptionResponse extends $pb.GeneratedMessage {
  factory RefreshSubscriptionResponse({
    SubscriptionInfo? subscription,
    $core.Iterable<ServerSummary>? servers,
    ReasonCode? reasonCode,
  }) {
    final result = RefreshSubscriptionResponse._();
    if (subscription != null) result.subscription = subscription;
    if (servers != null) result.servers.addAll(servers);
    if (reasonCode != null) result.reasonCode = reasonCode;
    return result;
  }

  RefreshSubscriptionResponse._();

  factory RefreshSubscriptionResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshSubscriptionResponse()..mergeFromBuffer(data, registry);
  factory RefreshSubscriptionResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshSubscriptionResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshSubscriptionResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RefreshSubscriptionResponse.$_createMessage)
    ..aOM<SubscriptionInfo>(1, _omitFieldNames ? '' : 'subscription',
        subBuilder: SubscriptionInfo.$_createMessage)
    ..pPM<ServerSummary>(2, _omitFieldNames ? '' : 'servers',
        subBuilder: ServerSummary.$_createMessage)
    ..aE<ReasonCode>(3, _omitFieldNames ? '' : 'reasonCode',
        enumValues: ReasonCode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshSubscriptionResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshSubscriptionResponse copyWith(
          void Function(RefreshSubscriptionResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshSubscriptionResponse))
          as RefreshSubscriptionResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshSubscriptionResponse() / RefreshSubscriptionResponse.new instead')
  static RefreshSubscriptionResponse create() =>
      RefreshSubscriptionResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshSubscriptionResponse._();
  @$core.override
  RefreshSubscriptionResponse createEmptyInstance() =>
      RefreshSubscriptionResponse._();
  @$core.pragma('dart2js:noInline')
  static RefreshSubscriptionResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshSubscriptionResponse>(
          RefreshSubscriptionResponse.$_createMessage);
  static RefreshSubscriptionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  SubscriptionInfo get subscription => $_getN(0);
  @$pb.TagNumber(1)
  set subscription(SubscriptionInfo value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscription() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscription() => $_clearField(1);
  @$pb.TagNumber(1)
  SubscriptionInfo ensureSubscription() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<ServerSummary> get servers => $_getList(1);

  @$pb.TagNumber(3)
  ReasonCode get reasonCode => $_getN(2);
  @$pb.TagNumber(3)
  set reasonCode(ReasonCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReasonCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearReasonCode() => $_clearField(3);
}

class DeleteSubscriptionRequest extends $pb.GeneratedMessage {
  factory DeleteSubscriptionRequest({
    $core.String? subscriptionId,
  }) {
    final result = DeleteSubscriptionRequest._();
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    return result;
  }

  DeleteSubscriptionRequest._();

  factory DeleteSubscriptionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteSubscriptionRequest()..mergeFromBuffer(data, registry);
  factory DeleteSubscriptionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteSubscriptionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteSubscriptionRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DeleteSubscriptionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subscriptionId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteSubscriptionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteSubscriptionRequest copyWith(
          void Function(DeleteSubscriptionRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteSubscriptionRequest))
          as DeleteSubscriptionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteSubscriptionRequest() / DeleteSubscriptionRequest.new instead')
  static DeleteSubscriptionRequest create() => DeleteSubscriptionRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      DeleteSubscriptionRequest._();
  @$core.override
  DeleteSubscriptionRequest createEmptyInstance() =>
      DeleteSubscriptionRequest._();
  @$core.pragma('dart2js:noInline')
  static DeleteSubscriptionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteSubscriptionRequest>(
          DeleteSubscriptionRequest.$_createMessage);
  static DeleteSubscriptionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set subscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionId() => $_clearField(1);
}

class DeleteSubscriptionResponse extends $pb.GeneratedMessage {
  factory DeleteSubscriptionResponse({
    $core.bool? deleted,
  }) {
    final result = DeleteSubscriptionResponse._();
    if (deleted != null) result.deleted = deleted;
    return result;
  }

  DeleteSubscriptionResponse._();

  factory DeleteSubscriptionResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteSubscriptionResponse()..mergeFromBuffer(data, registry);
  factory DeleteSubscriptionResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteSubscriptionResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteSubscriptionResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DeleteSubscriptionResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'deleted')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteSubscriptionResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteSubscriptionResponse copyWith(
          void Function(DeleteSubscriptionResponse) updates) =>
      super.copyWith(
              (message) => updates(message as DeleteSubscriptionResponse))
          as DeleteSubscriptionResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteSubscriptionResponse() / DeleteSubscriptionResponse.new instead')
  static DeleteSubscriptionResponse create() => DeleteSubscriptionResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      DeleteSubscriptionResponse._();
  @$core.override
  DeleteSubscriptionResponse createEmptyInstance() =>
      DeleteSubscriptionResponse._();
  @$core.pragma('dart2js:noInline')
  static DeleteSubscriptionResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteSubscriptionResponse>(
          DeleteSubscriptionResponse.$_createMessage);
  static DeleteSubscriptionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get deleted => $_getBF(0);
  @$pb.TagNumber(1)
  set deleted($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeleted() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeleted() => $_clearField(1);
}

class SetActiveSubscriptionRequest extends $pb.GeneratedMessage {
  factory SetActiveSubscriptionRequest({
    $core.String? subscriptionId,
  }) {
    final result = SetActiveSubscriptionRequest._();
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    return result;
  }

  SetActiveSubscriptionRequest._();

  factory SetActiveSubscriptionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetActiveSubscriptionRequest()..mergeFromBuffer(data, registry);
  factory SetActiveSubscriptionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetActiveSubscriptionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetActiveSubscriptionRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetActiveSubscriptionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subscriptionId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetActiveSubscriptionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetActiveSubscriptionRequest copyWith(
          void Function(SetActiveSubscriptionRequest) updates) =>
      super.copyWith(
              (message) => updates(message as SetActiveSubscriptionRequest))
          as SetActiveSubscriptionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetActiveSubscriptionRequest() / SetActiveSubscriptionRequest.new instead')
  static SetActiveSubscriptionRequest create() =>
      SetActiveSubscriptionRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SetActiveSubscriptionRequest._();
  @$core.override
  SetActiveSubscriptionRequest createEmptyInstance() =>
      SetActiveSubscriptionRequest._();
  @$core.pragma('dart2js:noInline')
  static SetActiveSubscriptionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetActiveSubscriptionRequest>(
          SetActiveSubscriptionRequest.$_createMessage);
  static SetActiveSubscriptionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set subscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionId() => $_clearField(1);
}

class SetActiveSubscriptionResponse extends $pb.GeneratedMessage {
  factory SetActiveSubscriptionResponse({
    $core.String? activeSubscriptionId,
  }) {
    final result = SetActiveSubscriptionResponse._();
    if (activeSubscriptionId != null)
      result.activeSubscriptionId = activeSubscriptionId;
    return result;
  }

  SetActiveSubscriptionResponse._();

  factory SetActiveSubscriptionResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetActiveSubscriptionResponse()..mergeFromBuffer(data, registry);
  factory SetActiveSubscriptionResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetActiveSubscriptionResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetActiveSubscriptionResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetActiveSubscriptionResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'activeSubscriptionId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetActiveSubscriptionResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetActiveSubscriptionResponse copyWith(
          void Function(SetActiveSubscriptionResponse) updates) =>
      super.copyWith(
              (message) => updates(message as SetActiveSubscriptionResponse))
          as SetActiveSubscriptionResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetActiveSubscriptionResponse() / SetActiveSubscriptionResponse.new instead')
  static SetActiveSubscriptionResponse create() =>
      SetActiveSubscriptionResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      SetActiveSubscriptionResponse._();
  @$core.override
  SetActiveSubscriptionResponse createEmptyInstance() =>
      SetActiveSubscriptionResponse._();
  @$core.pragma('dart2js:noInline')
  static SetActiveSubscriptionResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetActiveSubscriptionResponse>(
          SetActiveSubscriptionResponse.$_createMessage);
  static SetActiveSubscriptionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get activeSubscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set activeSubscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasActiveSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearActiveSubscriptionId() => $_clearField(1);
}

class AddManualServerRequest extends $pb.GeneratedMessage {
  factory AddManualServerRequest({
    $core.String? uri,
    $core.String? name,
  }) {
    final result = AddManualServerRequest._();
    if (uri != null) result.uri = uri;
    if (name != null) result.name = name;
    return result;
  }

  AddManualServerRequest._();

  factory AddManualServerRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddManualServerRequest()..mergeFromBuffer(data, registry);
  factory AddManualServerRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddManualServerRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddManualServerRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: AddManualServerRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uri')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddManualServerRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddManualServerRequest copyWith(
          void Function(AddManualServerRequest) updates) =>
      super.copyWith((message) => updates(message as AddManualServerRequest))
          as AddManualServerRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AddManualServerRequest() / AddManualServerRequest.new instead')
  static AddManualServerRequest create() => AddManualServerRequest._();
  static $pb.GeneratedMessage $_createMessage() => AddManualServerRequest._();
  @$core.override
  AddManualServerRequest createEmptyInstance() => AddManualServerRequest._();
  @$core.pragma('dart2js:noInline')
  static AddManualServerRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AddManualServerRequest>(
          AddManualServerRequest.$_createMessage);
  static AddManualServerRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uri => $_getSZ(0);
  @$pb.TagNumber(1)
  set uri($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUri() => $_has(0);
  @$pb.TagNumber(1)
  void clearUri() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);
}

class AddManualServerResponse extends $pb.GeneratedMessage {
  factory AddManualServerResponse({
    ServerSummary? server,
  }) {
    final result = AddManualServerResponse._();
    if (server != null) result.server = server;
    return result;
  }

  AddManualServerResponse._();

  factory AddManualServerResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddManualServerResponse()..mergeFromBuffer(data, registry);
  factory AddManualServerResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddManualServerResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddManualServerResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: AddManualServerResponse.$_createMessage)
    ..aOM<ServerSummary>(1, _omitFieldNames ? '' : 'server',
        subBuilder: ServerSummary.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddManualServerResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddManualServerResponse copyWith(
          void Function(AddManualServerResponse) updates) =>
      super.copyWith((message) => updates(message as AddManualServerResponse))
          as AddManualServerResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AddManualServerResponse() / AddManualServerResponse.new instead')
  static AddManualServerResponse create() => AddManualServerResponse._();
  static $pb.GeneratedMessage $_createMessage() => AddManualServerResponse._();
  @$core.override
  AddManualServerResponse createEmptyInstance() => AddManualServerResponse._();
  @$core.pragma('dart2js:noInline')
  static AddManualServerResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AddManualServerResponse>(
          AddManualServerResponse.$_createMessage);
  static AddManualServerResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ServerSummary get server => $_getN(0);
  @$pb.TagNumber(1)
  set server(ServerSummary value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasServer() => $_has(0);
  @$pb.TagNumber(1)
  void clearServer() => $_clearField(1);
  @$pb.TagNumber(1)
  ServerSummary ensureServer() => $_ensure(0);
}

class DeleteManualServerRequest extends $pb.GeneratedMessage {
  factory DeleteManualServerRequest({
    $core.String? serverId,
  }) {
    final result = DeleteManualServerRequest._();
    if (serverId != null) result.serverId = serverId;
    return result;
  }

  DeleteManualServerRequest._();

  factory DeleteManualServerRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteManualServerRequest()..mergeFromBuffer(data, registry);
  factory DeleteManualServerRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteManualServerRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteManualServerRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DeleteManualServerRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'serverId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteManualServerRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteManualServerRequest copyWith(
          void Function(DeleteManualServerRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteManualServerRequest))
          as DeleteManualServerRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteManualServerRequest() / DeleteManualServerRequest.new instead')
  static DeleteManualServerRequest create() => DeleteManualServerRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      DeleteManualServerRequest._();
  @$core.override
  DeleteManualServerRequest createEmptyInstance() =>
      DeleteManualServerRequest._();
  @$core.pragma('dart2js:noInline')
  static DeleteManualServerRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteManualServerRequest>(
          DeleteManualServerRequest.$_createMessage);
  static DeleteManualServerRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get serverId => $_getSZ(0);
  @$pb.TagNumber(1)
  set serverId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasServerId() => $_has(0);
  @$pb.TagNumber(1)
  void clearServerId() => $_clearField(1);
}

class DeleteManualServerResponse extends $pb.GeneratedMessage {
  factory DeleteManualServerResponse({
    $core.bool? deleted,
  }) {
    final result = DeleteManualServerResponse._();
    if (deleted != null) result.deleted = deleted;
    return result;
  }

  DeleteManualServerResponse._();

  factory DeleteManualServerResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteManualServerResponse()..mergeFromBuffer(data, registry);
  factory DeleteManualServerResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteManualServerResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteManualServerResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DeleteManualServerResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'deleted')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteManualServerResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteManualServerResponse copyWith(
          void Function(DeleteManualServerResponse) updates) =>
      super.copyWith(
              (message) => updates(message as DeleteManualServerResponse))
          as DeleteManualServerResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteManualServerResponse() / DeleteManualServerResponse.new instead')
  static DeleteManualServerResponse create() => DeleteManualServerResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      DeleteManualServerResponse._();
  @$core.override
  DeleteManualServerResponse createEmptyInstance() =>
      DeleteManualServerResponse._();
  @$core.pragma('dart2js:noInline')
  static DeleteManualServerResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteManualServerResponse>(
          DeleteManualServerResponse.$_createMessage);
  static DeleteManualServerResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get deleted => $_getBF(0);
  @$pb.TagNumber(1)
  set deleted($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeleted() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeleted() => $_clearField(1);
}

class ExportSettingsBackupRequest extends $pb.GeneratedMessage {
  factory ExportSettingsBackupRequest({
    $core.bool? includeSecrets,
  }) {
    final result = ExportSettingsBackupRequest._();
    if (includeSecrets != null) result.includeSecrets = includeSecrets;
    return result;
  }

  ExportSettingsBackupRequest._();

  factory ExportSettingsBackupRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportSettingsBackupRequest()..mergeFromBuffer(data, registry);
  factory ExportSettingsBackupRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportSettingsBackupRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportSettingsBackupRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ExportSettingsBackupRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'includeSecrets')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportSettingsBackupRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportSettingsBackupRequest copyWith(
          void Function(ExportSettingsBackupRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ExportSettingsBackupRequest))
          as ExportSettingsBackupRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ExportSettingsBackupRequest() / ExportSettingsBackupRequest.new instead')
  static ExportSettingsBackupRequest create() =>
      ExportSettingsBackupRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ExportSettingsBackupRequest._();
  @$core.override
  ExportSettingsBackupRequest createEmptyInstance() =>
      ExportSettingsBackupRequest._();
  @$core.pragma('dart2js:noInline')
  static ExportSettingsBackupRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportSettingsBackupRequest>(
          ExportSettingsBackupRequest.$_createMessage);
  static ExportSettingsBackupRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get includeSecrets => $_getBF(0);
  @$pb.TagNumber(1)
  set includeSecrets($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasIncludeSecrets() => $_has(0);
  @$pb.TagNumber(1)
  void clearIncludeSecrets() => $_clearField(1);
}

class ExportSettingsBackupResponse extends $pb.GeneratedMessage {
  factory ExportSettingsBackupResponse({
    $core.List<$core.int>? payload,
  }) {
    final result = ExportSettingsBackupResponse._();
    if (payload != null) result.payload = payload;
    return result;
  }

  ExportSettingsBackupResponse._();

  factory ExportSettingsBackupResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportSettingsBackupResponse()..mergeFromBuffer(data, registry);
  factory ExportSettingsBackupResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportSettingsBackupResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportSettingsBackupResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ExportSettingsBackupResponse.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportSettingsBackupResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportSettingsBackupResponse copyWith(
          void Function(ExportSettingsBackupResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ExportSettingsBackupResponse))
          as ExportSettingsBackupResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ExportSettingsBackupResponse() / ExportSettingsBackupResponse.new instead')
  static ExportSettingsBackupResponse create() =>
      ExportSettingsBackupResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ExportSettingsBackupResponse._();
  @$core.override
  ExportSettingsBackupResponse createEmptyInstance() =>
      ExportSettingsBackupResponse._();
  @$core.pragma('dart2js:noInline')
  static ExportSettingsBackupResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportSettingsBackupResponse>(
          ExportSettingsBackupResponse.$_createMessage);
  static ExportSettingsBackupResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get payload => $_getN(0);
  @$pb.TagNumber(1)
  set payload($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPayload() => $_has(0);
  @$pb.TagNumber(1)
  void clearPayload() => $_clearField(1);
}

class ImportSettingsBackupRequest extends $pb.GeneratedMessage {
  factory ImportSettingsBackupRequest({
    $core.List<$core.int>? payload,
  }) {
    final result = ImportSettingsBackupRequest._();
    if (payload != null) result.payload = payload;
    return result;
  }

  ImportSettingsBackupRequest._();

  factory ImportSettingsBackupRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportSettingsBackupRequest()..mergeFromBuffer(data, registry);
  factory ImportSettingsBackupRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportSettingsBackupRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportSettingsBackupRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ImportSettingsBackupRequest.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportSettingsBackupRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportSettingsBackupRequest copyWith(
          void Function(ImportSettingsBackupRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ImportSettingsBackupRequest))
          as ImportSettingsBackupRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ImportSettingsBackupRequest() / ImportSettingsBackupRequest.new instead')
  static ImportSettingsBackupRequest create() =>
      ImportSettingsBackupRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ImportSettingsBackupRequest._();
  @$core.override
  ImportSettingsBackupRequest createEmptyInstance() =>
      ImportSettingsBackupRequest._();
  @$core.pragma('dart2js:noInline')
  static ImportSettingsBackupRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportSettingsBackupRequest>(
          ImportSettingsBackupRequest.$_createMessage);
  static ImportSettingsBackupRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get payload => $_getN(0);
  @$pb.TagNumber(1)
  set payload($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPayload() => $_has(0);
  @$pb.TagNumber(1)
  void clearPayload() => $_clearField(1);
}

class ImportSettingsBackupResponse extends $pb.GeneratedMessage {
  factory ImportSettingsBackupResponse({
    $core.int? subscriptionsImported,
    $core.int? manualServersImported,
  }) {
    final result = ImportSettingsBackupResponse._();
    if (subscriptionsImported != null)
      result.subscriptionsImported = subscriptionsImported;
    if (manualServersImported != null)
      result.manualServersImported = manualServersImported;
    return result;
  }

  ImportSettingsBackupResponse._();

  factory ImportSettingsBackupResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportSettingsBackupResponse()..mergeFromBuffer(data, registry);
  factory ImportSettingsBackupResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportSettingsBackupResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportSettingsBackupResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ImportSettingsBackupResponse.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'subscriptionsImported',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2, _omitFieldNames ? '' : 'manualServersImported',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportSettingsBackupResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportSettingsBackupResponse copyWith(
          void Function(ImportSettingsBackupResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ImportSettingsBackupResponse))
          as ImportSettingsBackupResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ImportSettingsBackupResponse() / ImportSettingsBackupResponse.new instead')
  static ImportSettingsBackupResponse create() =>
      ImportSettingsBackupResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ImportSettingsBackupResponse._();
  @$core.override
  ImportSettingsBackupResponse createEmptyInstance() =>
      ImportSettingsBackupResponse._();
  @$core.pragma('dart2js:noInline')
  static ImportSettingsBackupResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportSettingsBackupResponse>(
          ImportSettingsBackupResponse.$_createMessage);
  static ImportSettingsBackupResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get subscriptionsImported => $_getIZ(0);
  @$pb.TagNumber(1)
  set subscriptionsImported($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionsImported() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionsImported() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get manualServersImported => $_getIZ(1);
  @$pb.TagNumber(2)
  set manualServersImported($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasManualServersImported() => $_has(1);
  @$pb.TagNumber(2)
  void clearManualServersImported() => $_clearField(2);
}

class ListServersRequest extends $pb.GeneratedMessage {
  factory ListServersRequest({
    $core.String? subscriptionId,
    $core.bool? favoritesOnly,
    $core.String? query,
  }) {
    final result = ListServersRequest._();
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    if (favoritesOnly != null) result.favoritesOnly = favoritesOnly;
    if (query != null) result.query = query;
    return result;
  }

  ListServersRequest._();

  factory ListServersRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListServersRequest()..mergeFromBuffer(data, registry);
  factory ListServersRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListServersRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListServersRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ListServersRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subscriptionId')
    ..aOB(2, _omitFieldNames ? '' : 'favoritesOnly')
    ..aOS(3, _omitFieldNames ? '' : 'query')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListServersRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListServersRequest copyWith(void Function(ListServersRequest) updates) =>
      super.copyWith((message) => updates(message as ListServersRequest))
          as ListServersRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ListServersRequest() / ListServersRequest.new instead')
  static ListServersRequest create() => ListServersRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListServersRequest._();
  @$core.override
  ListServersRequest createEmptyInstance() => ListServersRequest._();
  @$core.pragma('dart2js:noInline')
  static ListServersRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListServersRequest>(
          ListServersRequest.$_createMessage);
  static ListServersRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set subscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get favoritesOnly => $_getBF(1);
  @$pb.TagNumber(2)
  set favoritesOnly($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFavoritesOnly() => $_has(1);
  @$pb.TagNumber(2)
  void clearFavoritesOnly() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get query => $_getSZ(2);
  @$pb.TagNumber(3)
  set query($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasQuery() => $_has(2);
  @$pb.TagNumber(3)
  void clearQuery() => $_clearField(3);
}

class ListServersResponse extends $pb.GeneratedMessage {
  factory ListServersResponse({
    $core.Iterable<ServerSummary>? servers,
    $core.String? activeEntryId,
    $core.String? lastGoodEntryId,
  }) {
    final result = ListServersResponse._();
    if (servers != null) result.servers.addAll(servers);
    if (activeEntryId != null) result.activeEntryId = activeEntryId;
    if (lastGoodEntryId != null) result.lastGoodEntryId = lastGoodEntryId;
    return result;
  }

  ListServersResponse._();

  factory ListServersResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListServersResponse()..mergeFromBuffer(data, registry);
  factory ListServersResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListServersResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListServersResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ListServersResponse.$_createMessage)
    ..pPM<ServerSummary>(1, _omitFieldNames ? '' : 'servers',
        subBuilder: ServerSummary.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'activeEntryId')
    ..aOS(3, _omitFieldNames ? '' : 'lastGoodEntryId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListServersResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListServersResponse copyWith(void Function(ListServersResponse) updates) =>
      super.copyWith((message) => updates(message as ListServersResponse))
          as ListServersResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ListServersResponse() / ListServersResponse.new instead')
  static ListServersResponse create() => ListServersResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListServersResponse._();
  @$core.override
  ListServersResponse createEmptyInstance() => ListServersResponse._();
  @$core.pragma('dart2js:noInline')
  static ListServersResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListServersResponse>(
          ListServersResponse.$_createMessage);
  static ListServersResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<ServerSummary> get servers => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get activeEntryId => $_getSZ(1);
  @$pb.TagNumber(2)
  set activeEntryId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasActiveEntryId() => $_has(1);
  @$pb.TagNumber(2)
  void clearActiveEntryId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get lastGoodEntryId => $_getSZ(2);
  @$pb.TagNumber(3)
  set lastGoodEntryId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLastGoodEntryId() => $_has(2);
  @$pb.TagNumber(3)
  void clearLastGoodEntryId() => $_clearField(3);
}

class SelectServerRequest extends $pb.GeneratedMessage {
  factory SelectServerRequest({
    $core.String? entryId,
    $core.bool? reconnectIfActive,
  }) {
    final result = SelectServerRequest._();
    if (entryId != null) result.entryId = entryId;
    if (reconnectIfActive != null) result.reconnectIfActive = reconnectIfActive;
    return result;
  }

  SelectServerRequest._();

  factory SelectServerRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelectServerRequest()..mergeFromBuffer(data, registry);
  factory SelectServerRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelectServerRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelectServerRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SelectServerRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'entryId')
    ..aOB(2, _omitFieldNames ? '' : 'reconnectIfActive')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelectServerRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelectServerRequest copyWith(void Function(SelectServerRequest) updates) =>
      super.copyWith((message) => updates(message as SelectServerRequest))
          as SelectServerRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SelectServerRequest() / SelectServerRequest.new instead')
  static SelectServerRequest create() => SelectServerRequest._();
  static $pb.GeneratedMessage $_createMessage() => SelectServerRequest._();
  @$core.override
  SelectServerRequest createEmptyInstance() => SelectServerRequest._();
  @$core.pragma('dart2js:noInline')
  static SelectServerRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelectServerRequest>(
          SelectServerRequest.$_createMessage);
  static SelectServerRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get entryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set entryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEntryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEntryId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get reconnectIfActive => $_getBF(1);
  @$pb.TagNumber(2)
  set reconnectIfActive($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReconnectIfActive() => $_has(1);
  @$pb.TagNumber(2)
  void clearReconnectIfActive() => $_clearField(2);
}

class SelectServerResponse extends $pb.GeneratedMessage {
  factory SelectServerResponse({
    $core.String? activeEntryId,
    EngineStatus? status,
  }) {
    final result = SelectServerResponse._();
    if (activeEntryId != null) result.activeEntryId = activeEntryId;
    if (status != null) result.status = status;
    return result;
  }

  SelectServerResponse._();

  factory SelectServerResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelectServerResponse()..mergeFromBuffer(data, registry);
  factory SelectServerResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelectServerResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelectServerResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SelectServerResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'activeEntryId')
    ..aOM<EngineStatus>(2, _omitFieldNames ? '' : 'status',
        subBuilder: EngineStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelectServerResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelectServerResponse copyWith(void Function(SelectServerResponse) updates) =>
      super.copyWith((message) => updates(message as SelectServerResponse))
          as SelectServerResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SelectServerResponse() / SelectServerResponse.new instead')
  static SelectServerResponse create() => SelectServerResponse._();
  static $pb.GeneratedMessage $_createMessage() => SelectServerResponse._();
  @$core.override
  SelectServerResponse createEmptyInstance() => SelectServerResponse._();
  @$core.pragma('dart2js:noInline')
  static SelectServerResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelectServerResponse>(
          SelectServerResponse.$_createMessage);
  static SelectServerResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get activeEntryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set activeEntryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasActiveEntryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearActiveEntryId() => $_clearField(1);

  @$pb.TagNumber(2)
  EngineStatus get status => $_getN(1);
  @$pb.TagNumber(2)
  set status(EngineStatus value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasStatus() => $_has(1);
  @$pb.TagNumber(2)
  void clearStatus() => $_clearField(2);
  @$pb.TagNumber(2)
  EngineStatus ensureStatus() => $_ensure(1);
}

class ToggleFavoriteRequest extends $pb.GeneratedMessage {
  factory ToggleFavoriteRequest({
    $core.String? entryId,
    $core.bool? isFavorite,
  }) {
    final result = ToggleFavoriteRequest._();
    if (entryId != null) result.entryId = entryId;
    if (isFavorite != null) result.isFavorite = isFavorite;
    return result;
  }

  ToggleFavoriteRequest._();

  factory ToggleFavoriteRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ToggleFavoriteRequest()..mergeFromBuffer(data, registry);
  factory ToggleFavoriteRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ToggleFavoriteRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ToggleFavoriteRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ToggleFavoriteRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'entryId')
    ..aOB(2, _omitFieldNames ? '' : 'isFavorite')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ToggleFavoriteRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ToggleFavoriteRequest copyWith(
          void Function(ToggleFavoriteRequest) updates) =>
      super.copyWith((message) => updates(message as ToggleFavoriteRequest))
          as ToggleFavoriteRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ToggleFavoriteRequest() / ToggleFavoriteRequest.new instead')
  static ToggleFavoriteRequest create() => ToggleFavoriteRequest._();
  static $pb.GeneratedMessage $_createMessage() => ToggleFavoriteRequest._();
  @$core.override
  ToggleFavoriteRequest createEmptyInstance() => ToggleFavoriteRequest._();
  @$core.pragma('dart2js:noInline')
  static ToggleFavoriteRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ToggleFavoriteRequest>(
          ToggleFavoriteRequest.$_createMessage);
  static ToggleFavoriteRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get entryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set entryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEntryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEntryId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get isFavorite => $_getBF(1);
  @$pb.TagNumber(2)
  set isFavorite($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasIsFavorite() => $_has(1);
  @$pb.TagNumber(2)
  void clearIsFavorite() => $_clearField(2);
}

class ToggleFavoriteResponse extends $pb.GeneratedMessage {
  factory ToggleFavoriteResponse({
    $core.String? entryId,
    $core.bool? isFavorite,
  }) {
    final result = ToggleFavoriteResponse._();
    if (entryId != null) result.entryId = entryId;
    if (isFavorite != null) result.isFavorite = isFavorite;
    return result;
  }

  ToggleFavoriteResponse._();

  factory ToggleFavoriteResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ToggleFavoriteResponse()..mergeFromBuffer(data, registry);
  factory ToggleFavoriteResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ToggleFavoriteResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ToggleFavoriteResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ToggleFavoriteResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'entryId')
    ..aOB(2, _omitFieldNames ? '' : 'isFavorite')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ToggleFavoriteResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ToggleFavoriteResponse copyWith(
          void Function(ToggleFavoriteResponse) updates) =>
      super.copyWith((message) => updates(message as ToggleFavoriteResponse))
          as ToggleFavoriteResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ToggleFavoriteResponse() / ToggleFavoriteResponse.new instead')
  static ToggleFavoriteResponse create() => ToggleFavoriteResponse._();
  static $pb.GeneratedMessage $_createMessage() => ToggleFavoriteResponse._();
  @$core.override
  ToggleFavoriteResponse createEmptyInstance() => ToggleFavoriteResponse._();
  @$core.pragma('dart2js:noInline')
  static ToggleFavoriteResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ToggleFavoriteResponse>(
          ToggleFavoriteResponse.$_createMessage);
  static ToggleFavoriteResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get entryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set entryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEntryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEntryId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get isFavorite => $_getBF(1);
  @$pb.TagNumber(2)
  set isFavorite($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasIsFavorite() => $_has(1);
  @$pb.TagNumber(2)
  void clearIsFavorite() => $_clearField(2);
}

class PingServersRequest extends $pb.GeneratedMessage {
  factory PingServersRequest({
    $core.Iterable<$core.String>? entryIds,
    $core.bool? allServers,
  }) {
    final result = PingServersRequest._();
    if (entryIds != null) result.entryIds.addAll(entryIds);
    if (allServers != null) result.allServers = allServers;
    return result;
  }

  PingServersRequest._();

  factory PingServersRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingServersRequest()..mergeFromBuffer(data, registry);
  factory PingServersRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingServersRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PingServersRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: PingServersRequest.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'entryIds')
    ..aOB(2, _omitFieldNames ? '' : 'allServers')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingServersRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingServersRequest copyWith(void Function(PingServersRequest) updates) =>
      super.copyWith((message) => updates(message as PingServersRequest))
          as PingServersRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PingServersRequest() / PingServersRequest.new instead')
  static PingServersRequest create() => PingServersRequest._();
  static $pb.GeneratedMessage $_createMessage() => PingServersRequest._();
  @$core.override
  PingServersRequest createEmptyInstance() => PingServersRequest._();
  @$core.pragma('dart2js:noInline')
  static PingServersRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PingServersRequest>(
          PingServersRequest.$_createMessage);
  static PingServersRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get entryIds => $_getList(0);

  @$pb.TagNumber(2)
  $core.bool get allServers => $_getBF(1);
  @$pb.TagNumber(2)
  set allServers($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAllServers() => $_has(1);
  @$pb.TagNumber(2)
  void clearAllServers() => $_clearField(2);
}

class PingServersResponse extends $pb.GeneratedMessage {
  factory PingServersResponse({
    $core.String? operationId,
    $core.int? total,
  }) {
    final result = PingServersResponse._();
    if (operationId != null) result.operationId = operationId;
    if (total != null) result.total = total;
    return result;
  }

  PingServersResponse._();

  factory PingServersResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingServersResponse()..mergeFromBuffer(data, registry);
  factory PingServersResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingServersResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PingServersResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: PingServersResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aI(2, _omitFieldNames ? '' : 'total', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingServersResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingServersResponse copyWith(void Function(PingServersResponse) updates) =>
      super.copyWith((message) => updates(message as PingServersResponse))
          as PingServersResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use PingServersResponse() / PingServersResponse.new instead')
  static PingServersResponse create() => PingServersResponse._();
  static $pb.GeneratedMessage $_createMessage() => PingServersResponse._();
  @$core.override
  PingServersResponse createEmptyInstance() => PingServersResponse._();
  @$core.pragma('dart2js:noInline')
  static PingServersResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PingServersResponse>(
          PingServersResponse.$_createMessage);
  static PingServersResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get total => $_getIZ(1);
  @$pb.TagNumber(2)
  set total($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTotal() => $_has(1);
  @$pb.TagNumber(2)
  void clearTotal() => $_clearField(2);
}

class CancelPingRequest extends $pb.GeneratedMessage {
  factory CancelPingRequest({
    $core.String? operationId,
  }) {
    final result = CancelPingRequest._();
    if (operationId != null) result.operationId = operationId;
    return result;
  }

  CancelPingRequest._();

  factory CancelPingRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelPingRequest()..mergeFromBuffer(data, registry);
  factory CancelPingRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelPingRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelPingRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CancelPingRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelPingRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelPingRequest copyWith(void Function(CancelPingRequest) updates) =>
      super.copyWith((message) => updates(message as CancelPingRequest))
          as CancelPingRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CancelPingRequest() / CancelPingRequest.new instead')
  static CancelPingRequest create() => CancelPingRequest._();
  static $pb.GeneratedMessage $_createMessage() => CancelPingRequest._();
  @$core.override
  CancelPingRequest createEmptyInstance() => CancelPingRequest._();
  @$core.pragma('dart2js:noInline')
  static CancelPingRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CancelPingRequest>(
          CancelPingRequest.$_createMessage);
  static CancelPingRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);
}

class CancelPingResponse extends $pb.GeneratedMessage {
  factory CancelPingResponse({
    $core.bool? cancelled,
  }) {
    final result = CancelPingResponse._();
    if (cancelled != null) result.cancelled = cancelled;
    return result;
  }

  CancelPingResponse._();

  factory CancelPingResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelPingResponse()..mergeFromBuffer(data, registry);
  factory CancelPingResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelPingResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelPingResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CancelPingResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'cancelled')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelPingResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelPingResponse copyWith(void Function(CancelPingResponse) updates) =>
      super.copyWith((message) => updates(message as CancelPingResponse))
          as CancelPingResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CancelPingResponse() / CancelPingResponse.new instead')
  static CancelPingResponse create() => CancelPingResponse._();
  static $pb.GeneratedMessage $_createMessage() => CancelPingResponse._();
  @$core.override
  CancelPingResponse createEmptyInstance() => CancelPingResponse._();
  @$core.pragma('dart2js:noInline')
  static CancelPingResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelPingResponse>(
          CancelPingResponse.$_createMessage);
  static CancelPingResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get cancelled => $_getBF(0);
  @$pb.TagNumber(1)
  set cancelled($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCancelled() => $_has(0);
  @$pb.TagNumber(1)
  void clearCancelled() => $_clearField(1);
}

class GetSettingsRequest extends $pb.GeneratedMessage {
  factory GetSettingsRequest() => GetSettingsRequest._();

  GetSettingsRequest._();

  factory GetSettingsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSettingsRequest()..mergeFromBuffer(data, registry);
  factory GetSettingsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSettingsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSettingsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetSettingsRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSettingsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSettingsRequest copyWith(void Function(GetSettingsRequest) updates) =>
      super.copyWith((message) => updates(message as GetSettingsRequest))
          as GetSettingsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetSettingsRequest() / GetSettingsRequest.new instead')
  static GetSettingsRequest create() => GetSettingsRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetSettingsRequest._();
  @$core.override
  GetSettingsRequest createEmptyInstance() => GetSettingsRequest._();
  @$core.pragma('dart2js:noInline')
  static GetSettingsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSettingsRequest>(
          GetSettingsRequest.$_createMessage);
  static GetSettingsRequest? _defaultInstance;
}

class GetSettingsResponse extends $pb.GeneratedMessage {
  factory GetSettingsResponse({
    Settings? settings,
  }) {
    final result = GetSettingsResponse._();
    if (settings != null) result.settings = settings;
    return result;
  }

  GetSettingsResponse._();

  factory GetSettingsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSettingsResponse()..mergeFromBuffer(data, registry);
  factory GetSettingsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSettingsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSettingsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetSettingsResponse.$_createMessage)
    ..aOM<Settings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: Settings.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSettingsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSettingsResponse copyWith(void Function(GetSettingsResponse) updates) =>
      super.copyWith((message) => updates(message as GetSettingsResponse))
          as GetSettingsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use GetSettingsResponse() / GetSettingsResponse.new instead')
  static GetSettingsResponse create() => GetSettingsResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetSettingsResponse._();
  @$core.override
  GetSettingsResponse createEmptyInstance() => GetSettingsResponse._();
  @$core.pragma('dart2js:noInline')
  static GetSettingsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSettingsResponse>(
          GetSettingsResponse.$_createMessage);
  static GetSettingsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Settings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(Settings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  Settings ensureSettings() => $_ensure(0);
}

class SetSettingsRequest extends $pb.GeneratedMessage {
  factory SetSettingsRequest({
    Settings? settings,
  }) {
    final result = SetSettingsRequest._();
    if (settings != null) result.settings = settings;
    return result;
  }

  SetSettingsRequest._();

  factory SetSettingsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetSettingsRequest()..mergeFromBuffer(data, registry);
  factory SetSettingsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetSettingsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetSettingsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetSettingsRequest.$_createMessage)
    ..aOM<Settings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: Settings.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetSettingsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetSettingsRequest copyWith(void Function(SetSettingsRequest) updates) =>
      super.copyWith((message) => updates(message as SetSettingsRequest))
          as SetSettingsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetSettingsRequest() / SetSettingsRequest.new instead')
  static SetSettingsRequest create() => SetSettingsRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetSettingsRequest._();
  @$core.override
  SetSettingsRequest createEmptyInstance() => SetSettingsRequest._();
  @$core.pragma('dart2js:noInline')
  static SetSettingsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetSettingsRequest>(
          SetSettingsRequest.$_createMessage);
  static SetSettingsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  Settings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(Settings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  Settings ensureSettings() => $_ensure(0);
}

class SetSettingsResponse extends $pb.GeneratedMessage {
  factory SetSettingsResponse({
    Settings? settings,
    $core.bool? hotApplied,
  }) {
    final result = SetSettingsResponse._();
    if (settings != null) result.settings = settings;
    if (hotApplied != null) result.hotApplied = hotApplied;
    return result;
  }

  SetSettingsResponse._();

  factory SetSettingsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetSettingsResponse()..mergeFromBuffer(data, registry);
  factory SetSettingsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetSettingsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetSettingsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetSettingsResponse.$_createMessage)
    ..aOM<Settings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: Settings.$_createMessage)
    ..aOB(2, _omitFieldNames ? '' : 'hotApplied')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetSettingsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetSettingsResponse copyWith(void Function(SetSettingsResponse) updates) =>
      super.copyWith((message) => updates(message as SetSettingsResponse))
          as SetSettingsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SetSettingsResponse() / SetSettingsResponse.new instead')
  static SetSettingsResponse create() => SetSettingsResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetSettingsResponse._();
  @$core.override
  SetSettingsResponse createEmptyInstance() => SetSettingsResponse._();
  @$core.pragma('dart2js:noInline')
  static SetSettingsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetSettingsResponse>(
          SetSettingsResponse.$_createMessage);
  static SetSettingsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Settings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(Settings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  Settings ensureSettings() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.bool get hotApplied => $_getBF(1);
  @$pb.TagNumber(2)
  set hotApplied($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasHotApplied() => $_has(1);
  @$pb.TagNumber(2)
  void clearHotApplied() => $_clearField(2);
}

class ResetHwidRequest extends $pb.GeneratedMessage {
  factory ResetHwidRequest({
    $core.String? subscriptionId,
    $core.bool? confirmed,
  }) {
    final result = ResetHwidRequest._();
    if (subscriptionId != null) result.subscriptionId = subscriptionId;
    if (confirmed != null) result.confirmed = confirmed;
    return result;
  }

  ResetHwidRequest._();

  factory ResetHwidRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetHwidRequest()..mergeFromBuffer(data, registry);
  factory ResetHwidRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetHwidRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetHwidRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetHwidRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subscriptionId')
    ..aOB(2, _omitFieldNames ? '' : 'confirmed')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetHwidRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetHwidRequest copyWith(void Function(ResetHwidRequest) updates) =>
      super.copyWith((message) => updates(message as ResetHwidRequest))
          as ResetHwidRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ResetHwidRequest() / ResetHwidRequest.new instead')
  static ResetHwidRequest create() => ResetHwidRequest._();
  static $pb.GeneratedMessage $_createMessage() => ResetHwidRequest._();
  @$core.override
  ResetHwidRequest createEmptyInstance() => ResetHwidRequest._();
  @$core.pragma('dart2js:noInline')
  static ResetHwidRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ResetHwidRequest>(
          ResetHwidRequest.$_createMessage);
  static ResetHwidRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subscriptionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set subscriptionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubscriptionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubscriptionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get confirmed => $_getBF(1);
  @$pb.TagNumber(2)
  set confirmed($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasConfirmed() => $_has(1);
  @$pb.TagNumber(2)
  void clearConfirmed() => $_clearField(2);
}

class ResetHwidResponse extends $pb.GeneratedMessage {
  factory ResetHwidResponse({
    HwidInfo? hwid,
  }) {
    final result = ResetHwidResponse._();
    if (hwid != null) result.hwid = hwid;
    return result;
  }

  ResetHwidResponse._();

  factory ResetHwidResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetHwidResponse()..mergeFromBuffer(data, registry);
  factory ResetHwidResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetHwidResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetHwidResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetHwidResponse.$_createMessage)
    ..aOM<HwidInfo>(1, _omitFieldNames ? '' : 'hwid',
        subBuilder: HwidInfo.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetHwidResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetHwidResponse copyWith(void Function(ResetHwidResponse) updates) =>
      super.copyWith((message) => updates(message as ResetHwidResponse))
          as ResetHwidResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ResetHwidResponse() / ResetHwidResponse.new instead')
  static ResetHwidResponse create() => ResetHwidResponse._();
  static $pb.GeneratedMessage $_createMessage() => ResetHwidResponse._();
  @$core.override
  ResetHwidResponse createEmptyInstance() => ResetHwidResponse._();
  @$core.pragma('dart2js:noInline')
  static ResetHwidResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ResetHwidResponse>(
          ResetHwidResponse.$_createMessage);
  static ResetHwidResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HwidInfo get hwid => $_getN(0);
  @$pb.TagNumber(1)
  set hwid(HwidInfo value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasHwid() => $_has(0);
  @$pb.TagNumber(1)
  void clearHwid() => $_clearField(1);
  @$pb.TagNumber(1)
  HwidInfo ensureHwid() => $_ensure(0);
}

class TestRouteRequest extends $pb.GeneratedMessage {
  factory TestRouteRequest({
    $core.String? domain,
    $core.String? ip,
    $core.String? processName,
    $core.int? port,
    $core.String? protocol,
  }) {
    final result = TestRouteRequest._();
    if (domain != null) result.domain = domain;
    if (ip != null) result.ip = ip;
    if (processName != null) result.processName = processName;
    if (port != null) result.port = port;
    if (protocol != null) result.protocol = protocol;
    return result;
  }

  TestRouteRequest._();

  factory TestRouteRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TestRouteRequest()..mergeFromBuffer(data, registry);
  factory TestRouteRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TestRouteRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TestRouteRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: TestRouteRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'domain')
    ..aOS(2, _omitFieldNames ? '' : 'ip')
    ..aOS(3, _omitFieldNames ? '' : 'processName')
    ..aI(4, _omitFieldNames ? '' : 'port', fieldType: $pb.PbFieldType.OU3)
    ..aOS(5, _omitFieldNames ? '' : 'protocol')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TestRouteRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TestRouteRequest copyWith(void Function(TestRouteRequest) updates) =>
      super.copyWith((message) => updates(message as TestRouteRequest))
          as TestRouteRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TestRouteRequest() / TestRouteRequest.new instead')
  static TestRouteRequest create() => TestRouteRequest._();
  static $pb.GeneratedMessage $_createMessage() => TestRouteRequest._();
  @$core.override
  TestRouteRequest createEmptyInstance() => TestRouteRequest._();
  @$core.pragma('dart2js:noInline')
  static TestRouteRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TestRouteRequest>(
          TestRouteRequest.$_createMessage);
  static TestRouteRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get domain => $_getSZ(0);
  @$pb.TagNumber(1)
  set domain($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDomain() => $_has(0);
  @$pb.TagNumber(1)
  void clearDomain() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get ip => $_getSZ(1);
  @$pb.TagNumber(2)
  set ip($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasIp() => $_has(1);
  @$pb.TagNumber(2)
  void clearIp() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get processName => $_getSZ(2);
  @$pb.TagNumber(3)
  set processName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasProcessName() => $_has(2);
  @$pb.TagNumber(3)
  void clearProcessName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get port => $_getIZ(3);
  @$pb.TagNumber(4)
  set port($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasPort() => $_has(3);
  @$pb.TagNumber(4)
  void clearPort() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get protocol => $_getSZ(4);
  @$pb.TagNumber(5)
  set protocol($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasProtocol() => $_has(4);
  @$pb.TagNumber(5)
  void clearProtocol() => $_clearField(5);
}

class TestRouteResponse extends $pb.GeneratedMessage {
  factory TestRouteResponse({
    $core.String? outboundTag,
    $core.String? matchedRule,
    $core.String? explanation,
    $core.bool? viaVpn,
  }) {
    final result = TestRouteResponse._();
    if (outboundTag != null) result.outboundTag = outboundTag;
    if (matchedRule != null) result.matchedRule = matchedRule;
    if (explanation != null) result.explanation = explanation;
    if (viaVpn != null) result.viaVpn = viaVpn;
    return result;
  }

  TestRouteResponse._();

  factory TestRouteResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TestRouteResponse()..mergeFromBuffer(data, registry);
  factory TestRouteResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TestRouteResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TestRouteResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: TestRouteResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'outboundTag')
    ..aOS(2, _omitFieldNames ? '' : 'matchedRule')
    ..aOS(3, _omitFieldNames ? '' : 'explanation')
    ..aOB(4, _omitFieldNames ? '' : 'viaVpn')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TestRouteResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TestRouteResponse copyWith(void Function(TestRouteResponse) updates) =>
      super.copyWith((message) => updates(message as TestRouteResponse))
          as TestRouteResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TestRouteResponse() / TestRouteResponse.new instead')
  static TestRouteResponse create() => TestRouteResponse._();
  static $pb.GeneratedMessage $_createMessage() => TestRouteResponse._();
  @$core.override
  TestRouteResponse createEmptyInstance() => TestRouteResponse._();
  @$core.pragma('dart2js:noInline')
  static TestRouteResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TestRouteResponse>(
          TestRouteResponse.$_createMessage);
  static TestRouteResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get outboundTag => $_getSZ(0);
  @$pb.TagNumber(1)
  set outboundTag($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOutboundTag() => $_has(0);
  @$pb.TagNumber(1)
  void clearOutboundTag() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get matchedRule => $_getSZ(1);
  @$pb.TagNumber(2)
  set matchedRule($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMatchedRule() => $_has(1);
  @$pb.TagNumber(2)
  void clearMatchedRule() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get explanation => $_getSZ(2);
  @$pb.TagNumber(3)
  set explanation($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasExplanation() => $_has(2);
  @$pb.TagNumber(3)
  void clearExplanation() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get viaVpn => $_getBF(3);
  @$pb.TagNumber(4)
  set viaVpn($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasViaVpn() => $_has(3);
  @$pb.TagNumber(4)
  void clearViaVpn() => $_clearField(4);
}

class GetZapretStatusRequest extends $pb.GeneratedMessage {
  factory GetZapretStatusRequest() => GetZapretStatusRequest._();

  GetZapretStatusRequest._();

  factory GetZapretStatusRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetZapretStatusRequest()..mergeFromBuffer(data, registry);
  factory GetZapretStatusRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetZapretStatusRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetZapretStatusRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetZapretStatusRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetZapretStatusRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetZapretStatusRequest copyWith(
          void Function(GetZapretStatusRequest) updates) =>
      super.copyWith((message) => updates(message as GetZapretStatusRequest))
          as GetZapretStatusRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetZapretStatusRequest() / GetZapretStatusRequest.new instead')
  static GetZapretStatusRequest create() => GetZapretStatusRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetZapretStatusRequest._();
  @$core.override
  GetZapretStatusRequest createEmptyInstance() => GetZapretStatusRequest._();
  @$core.pragma('dart2js:noInline')
  static GetZapretStatusRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetZapretStatusRequest>(
          GetZapretStatusRequest.$_createMessage);
  static GetZapretStatusRequest? _defaultInstance;
}

class GetZapretStatusResponse extends $pb.GeneratedMessage {
  factory GetZapretStatusResponse({
    ZapretStatus? status,
  }) {
    final result = GetZapretStatusResponse._();
    if (status != null) result.status = status;
    return result;
  }

  GetZapretStatusResponse._();

  factory GetZapretStatusResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetZapretStatusResponse()..mergeFromBuffer(data, registry);
  factory GetZapretStatusResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetZapretStatusResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetZapretStatusResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetZapretStatusResponse.$_createMessage)
    ..aOM<ZapretStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: ZapretStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetZapretStatusResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetZapretStatusResponse copyWith(
          void Function(GetZapretStatusResponse) updates) =>
      super.copyWith((message) => updates(message as GetZapretStatusResponse))
          as GetZapretStatusResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetZapretStatusResponse() / GetZapretStatusResponse.new instead')
  static GetZapretStatusResponse create() => GetZapretStatusResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetZapretStatusResponse._();
  @$core.override
  GetZapretStatusResponse createEmptyInstance() => GetZapretStatusResponse._();
  @$core.pragma('dart2js:noInline')
  static GetZapretStatusResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetZapretStatusResponse>(
          GetZapretStatusResponse.$_createMessage);
  static GetZapretStatusResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ZapretStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(ZapretStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  ZapretStatus ensureStatus() => $_ensure(0);
}

class SetZapretConfigRequest extends $pb.GeneratedMessage {
  factory SetZapretConfigRequest({
    $core.String? strategyId,
    ZapretGameFilterMode? gameFilterMode,
    ZapretIpsetMode? ipsetMode,
    ZapretSelectionMode? selectionMode,
  }) {
    final result = SetZapretConfigRequest._();
    if (strategyId != null) result.strategyId = strategyId;
    if (gameFilterMode != null) result.gameFilterMode = gameFilterMode;
    if (ipsetMode != null) result.ipsetMode = ipsetMode;
    if (selectionMode != null) result.selectionMode = selectionMode;
    return result;
  }

  SetZapretConfigRequest._();

  factory SetZapretConfigRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetZapretConfigRequest()..mergeFromBuffer(data, registry);
  factory SetZapretConfigRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetZapretConfigRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetZapretConfigRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetZapretConfigRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'strategyId')
    ..aE<ZapretGameFilterMode>(2, _omitFieldNames ? '' : 'gameFilterMode',
        enumValues: ZapretGameFilterMode.values)
    ..aE<ZapretIpsetMode>(3, _omitFieldNames ? '' : 'ipsetMode',
        enumValues: ZapretIpsetMode.values)
    ..aE<ZapretSelectionMode>(4, _omitFieldNames ? '' : 'selectionMode',
        enumValues: ZapretSelectionMode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetZapretConfigRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetZapretConfigRequest copyWith(
          void Function(SetZapretConfigRequest) updates) =>
      super.copyWith((message) => updates(message as SetZapretConfigRequest))
          as SetZapretConfigRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetZapretConfigRequest() / SetZapretConfigRequest.new instead')
  static SetZapretConfigRequest create() => SetZapretConfigRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetZapretConfigRequest._();
  @$core.override
  SetZapretConfigRequest createEmptyInstance() => SetZapretConfigRequest._();
  @$core.pragma('dart2js:noInline')
  static SetZapretConfigRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetZapretConfigRequest>(
          SetZapretConfigRequest.$_createMessage);
  static SetZapretConfigRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get strategyId => $_getSZ(0);
  @$pb.TagNumber(1)
  set strategyId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStrategyId() => $_has(0);
  @$pb.TagNumber(1)
  void clearStrategyId() => $_clearField(1);

  @$pb.TagNumber(2)
  ZapretGameFilterMode get gameFilterMode => $_getN(1);
  @$pb.TagNumber(2)
  set gameFilterMode(ZapretGameFilterMode value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasGameFilterMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearGameFilterMode() => $_clearField(2);

  @$pb.TagNumber(3)
  ZapretIpsetMode get ipsetMode => $_getN(2);
  @$pb.TagNumber(3)
  set ipsetMode(ZapretIpsetMode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasIpsetMode() => $_has(2);
  @$pb.TagNumber(3)
  void clearIpsetMode() => $_clearField(3);

  @$pb.TagNumber(4)
  ZapretSelectionMode get selectionMode => $_getN(3);
  @$pb.TagNumber(4)
  set selectionMode(ZapretSelectionMode value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasSelectionMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearSelectionMode() => $_clearField(4);
}

class SetZapretConfigResponse extends $pb.GeneratedMessage {
  factory SetZapretConfigResponse({
    ZapretStatus? status,
  }) {
    final result = SetZapretConfigResponse._();
    if (status != null) result.status = status;
    return result;
  }

  SetZapretConfigResponse._();

  factory SetZapretConfigResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetZapretConfigResponse()..mergeFromBuffer(data, registry);
  factory SetZapretConfigResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetZapretConfigResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetZapretConfigResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: SetZapretConfigResponse.$_createMessage)
    ..aOM<ZapretStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: ZapretStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetZapretConfigResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetZapretConfigResponse copyWith(
          void Function(SetZapretConfigResponse) updates) =>
      super.copyWith((message) => updates(message as SetZapretConfigResponse))
          as SetZapretConfigResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetZapretConfigResponse() / SetZapretConfigResponse.new instead')
  static SetZapretConfigResponse create() => SetZapretConfigResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetZapretConfigResponse._();
  @$core.override
  SetZapretConfigResponse createEmptyInstance() => SetZapretConfigResponse._();
  @$core.pragma('dart2js:noInline')
  static SetZapretConfigResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetZapretConfigResponse>(
          SetZapretConfigResponse.$_createMessage);
  static SetZapretConfigResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ZapretStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(ZapretStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  ZapretStatus ensureStatus() => $_ensure(0);
}

class InstallOrUpdateZapretRequest extends $pb.GeneratedMessage {
  factory InstallOrUpdateZapretRequest({
    $core.bool? force,
  }) {
    final result = InstallOrUpdateZapretRequest._();
    if (force != null) result.force = force;
    return result;
  }

  InstallOrUpdateZapretRequest._();

  factory InstallOrUpdateZapretRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InstallOrUpdateZapretRequest()..mergeFromBuffer(data, registry);
  factory InstallOrUpdateZapretRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InstallOrUpdateZapretRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'InstallOrUpdateZapretRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: InstallOrUpdateZapretRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'force')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InstallOrUpdateZapretRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InstallOrUpdateZapretRequest copyWith(
          void Function(InstallOrUpdateZapretRequest) updates) =>
      super.copyWith(
              (message) => updates(message as InstallOrUpdateZapretRequest))
          as InstallOrUpdateZapretRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use InstallOrUpdateZapretRequest() / InstallOrUpdateZapretRequest.new instead')
  static InstallOrUpdateZapretRequest create() =>
      InstallOrUpdateZapretRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      InstallOrUpdateZapretRequest._();
  @$core.override
  InstallOrUpdateZapretRequest createEmptyInstance() =>
      InstallOrUpdateZapretRequest._();
  @$core.pragma('dart2js:noInline')
  static InstallOrUpdateZapretRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<InstallOrUpdateZapretRequest>(
          InstallOrUpdateZapretRequest.$_createMessage);
  static InstallOrUpdateZapretRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get force => $_getBF(0);
  @$pb.TagNumber(1)
  set force($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasForce() => $_has(0);
  @$pb.TagNumber(1)
  void clearForce() => $_clearField(1);
}

class InstallOrUpdateZapretResponse extends $pb.GeneratedMessage {
  factory InstallOrUpdateZapretResponse({
    $core.String? operationId,
    ZapretStatus? status,
  }) {
    final result = InstallOrUpdateZapretResponse._();
    if (operationId != null) result.operationId = operationId;
    if (status != null) result.status = status;
    return result;
  }

  InstallOrUpdateZapretResponse._();

  factory InstallOrUpdateZapretResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InstallOrUpdateZapretResponse()..mergeFromBuffer(data, registry);
  factory InstallOrUpdateZapretResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InstallOrUpdateZapretResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'InstallOrUpdateZapretResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: InstallOrUpdateZapretResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aOM<ZapretStatus>(2, _omitFieldNames ? '' : 'status',
        subBuilder: ZapretStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InstallOrUpdateZapretResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InstallOrUpdateZapretResponse copyWith(
          void Function(InstallOrUpdateZapretResponse) updates) =>
      super.copyWith(
              (message) => updates(message as InstallOrUpdateZapretResponse))
          as InstallOrUpdateZapretResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use InstallOrUpdateZapretResponse() / InstallOrUpdateZapretResponse.new instead')
  static InstallOrUpdateZapretResponse create() =>
      InstallOrUpdateZapretResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      InstallOrUpdateZapretResponse._();
  @$core.override
  InstallOrUpdateZapretResponse createEmptyInstance() =>
      InstallOrUpdateZapretResponse._();
  @$core.pragma('dart2js:noInline')
  static InstallOrUpdateZapretResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<InstallOrUpdateZapretResponse>(
          InstallOrUpdateZapretResponse.$_createMessage);
  static InstallOrUpdateZapretResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  ZapretStatus get status => $_getN(1);
  @$pb.TagNumber(2)
  set status(ZapretStatus value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasStatus() => $_has(1);
  @$pb.TagNumber(2)
  void clearStatus() => $_clearField(2);
  @$pb.TagNumber(2)
  ZapretStatus ensureStatus() => $_ensure(1);
}

class RollbackZapretRequest extends $pb.GeneratedMessage {
  factory RollbackZapretRequest() => RollbackZapretRequest._();

  RollbackZapretRequest._();

  factory RollbackZapretRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RollbackZapretRequest()..mergeFromBuffer(data, registry);
  factory RollbackZapretRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RollbackZapretRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RollbackZapretRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RollbackZapretRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RollbackZapretRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RollbackZapretRequest copyWith(
          void Function(RollbackZapretRequest) updates) =>
      super.copyWith((message) => updates(message as RollbackZapretRequest))
          as RollbackZapretRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RollbackZapretRequest() / RollbackZapretRequest.new instead')
  static RollbackZapretRequest create() => RollbackZapretRequest._();
  static $pb.GeneratedMessage $_createMessage() => RollbackZapretRequest._();
  @$core.override
  RollbackZapretRequest createEmptyInstance() => RollbackZapretRequest._();
  @$core.pragma('dart2js:noInline')
  static RollbackZapretRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RollbackZapretRequest>(
          RollbackZapretRequest.$_createMessage);
  static RollbackZapretRequest? _defaultInstance;
}

class RollbackZapretResponse extends $pb.GeneratedMessage {
  factory RollbackZapretResponse({
    ZapretStatus? status,
  }) {
    final result = RollbackZapretResponse._();
    if (status != null) result.status = status;
    return result;
  }

  RollbackZapretResponse._();

  factory RollbackZapretResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RollbackZapretResponse()..mergeFromBuffer(data, registry);
  factory RollbackZapretResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RollbackZapretResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RollbackZapretResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: RollbackZapretResponse.$_createMessage)
    ..aOM<ZapretStatus>(1, _omitFieldNames ? '' : 'status',
        subBuilder: ZapretStatus.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RollbackZapretResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RollbackZapretResponse copyWith(
          void Function(RollbackZapretResponse) updates) =>
      super.copyWith((message) => updates(message as RollbackZapretResponse))
          as RollbackZapretResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RollbackZapretResponse() / RollbackZapretResponse.new instead')
  static RollbackZapretResponse create() => RollbackZapretResponse._();
  static $pb.GeneratedMessage $_createMessage() => RollbackZapretResponse._();
  @$core.override
  RollbackZapretResponse createEmptyInstance() => RollbackZapretResponse._();
  @$core.pragma('dart2js:noInline')
  static RollbackZapretResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RollbackZapretResponse>(
          RollbackZapretResponse.$_createMessage);
  static RollbackZapretResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ZapretStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(ZapretStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);
  @$pb.TagNumber(1)
  ZapretStatus ensureStatus() => $_ensure(0);
}

class ReadZapretUserListRequest extends $pb.GeneratedMessage {
  factory ReadZapretUserListRequest() => ReadZapretUserListRequest._();

  ReadZapretUserListRequest._();

  factory ReadZapretUserListRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReadZapretUserListRequest()..mergeFromBuffer(data, registry);
  factory ReadZapretUserListRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReadZapretUserListRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReadZapretUserListRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ReadZapretUserListRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReadZapretUserListRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReadZapretUserListRequest copyWith(
          void Function(ReadZapretUserListRequest) updates) =>
      super.copyWith((message) => updates(message as ReadZapretUserListRequest))
          as ReadZapretUserListRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ReadZapretUserListRequest() / ReadZapretUserListRequest.new instead')
  static ReadZapretUserListRequest create() => ReadZapretUserListRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ReadZapretUserListRequest._();
  @$core.override
  ReadZapretUserListRequest createEmptyInstance() =>
      ReadZapretUserListRequest._();
  @$core.pragma('dart2js:noInline')
  static ReadZapretUserListRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReadZapretUserListRequest>(
          ReadZapretUserListRequest.$_createMessage);
  static ReadZapretUserListRequest? _defaultInstance;
}

class ReadZapretUserListResponse extends $pb.GeneratedMessage {
  factory ReadZapretUserListResponse({
    $core.Iterable<$core.String>? lines,
    $core.String? rawText,
  }) {
    final result = ReadZapretUserListResponse._();
    if (lines != null) result.lines.addAll(lines);
    if (rawText != null) result.rawText = rawText;
    return result;
  }

  ReadZapretUserListResponse._();

  factory ReadZapretUserListResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReadZapretUserListResponse()..mergeFromBuffer(data, registry);
  factory ReadZapretUserListResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReadZapretUserListResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReadZapretUserListResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ReadZapretUserListResponse.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'lines')
    ..aOS(2, _omitFieldNames ? '' : 'rawText')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReadZapretUserListResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReadZapretUserListResponse copyWith(
          void Function(ReadZapretUserListResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ReadZapretUserListResponse))
          as ReadZapretUserListResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ReadZapretUserListResponse() / ReadZapretUserListResponse.new instead')
  static ReadZapretUserListResponse create() => ReadZapretUserListResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ReadZapretUserListResponse._();
  @$core.override
  ReadZapretUserListResponse createEmptyInstance() =>
      ReadZapretUserListResponse._();
  @$core.pragma('dart2js:noInline')
  static ReadZapretUserListResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReadZapretUserListResponse>(
          ReadZapretUserListResponse.$_createMessage);
  static ReadZapretUserListResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get lines => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get rawText => $_getSZ(1);
  @$pb.TagNumber(2)
  set rawText($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasRawText() => $_has(1);
  @$pb.TagNumber(2)
  void clearRawText() => $_clearField(2);
}

class WriteZapretUserListRequest extends $pb.GeneratedMessage {
  factory WriteZapretUserListRequest({
    $core.Iterable<$core.String>? lines,
  }) {
    final result = WriteZapretUserListRequest._();
    if (lines != null) result.lines.addAll(lines);
    return result;
  }

  WriteZapretUserListRequest._();

  factory WriteZapretUserListRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WriteZapretUserListRequest()..mergeFromBuffer(data, registry);
  factory WriteZapretUserListRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WriteZapretUserListRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'WriteZapretUserListRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: WriteZapretUserListRequest.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'lines')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WriteZapretUserListRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WriteZapretUserListRequest copyWith(
          void Function(WriteZapretUserListRequest) updates) =>
      super.copyWith(
              (message) => updates(message as WriteZapretUserListRequest))
          as WriteZapretUserListRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use WriteZapretUserListRequest() / WriteZapretUserListRequest.new instead')
  static WriteZapretUserListRequest create() => WriteZapretUserListRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      WriteZapretUserListRequest._();
  @$core.override
  WriteZapretUserListRequest createEmptyInstance() =>
      WriteZapretUserListRequest._();
  @$core.pragma('dart2js:noInline')
  static WriteZapretUserListRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<WriteZapretUserListRequest>(
          WriteZapretUserListRequest.$_createMessage);
  static WriteZapretUserListRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get lines => $_getList(0);
}

class WriteZapretUserListResponse extends $pb.GeneratedMessage {
  factory WriteZapretUserListResponse({
    $core.int? lineCount,
  }) {
    final result = WriteZapretUserListResponse._();
    if (lineCount != null) result.lineCount = lineCount;
    return result;
  }

  WriteZapretUserListResponse._();

  factory WriteZapretUserListResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WriteZapretUserListResponse()..mergeFromBuffer(data, registry);
  factory WriteZapretUserListResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      WriteZapretUserListResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'WriteZapretUserListResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: WriteZapretUserListResponse.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'lineCount', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WriteZapretUserListResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  WriteZapretUserListResponse copyWith(
          void Function(WriteZapretUserListResponse) updates) =>
      super.copyWith(
              (message) => updates(message as WriteZapretUserListResponse))
          as WriteZapretUserListResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use WriteZapretUserListResponse() / WriteZapretUserListResponse.new instead')
  static WriteZapretUserListResponse create() =>
      WriteZapretUserListResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      WriteZapretUserListResponse._();
  @$core.override
  WriteZapretUserListResponse createEmptyInstance() =>
      WriteZapretUserListResponse._();
  @$core.pragma('dart2js:noInline')
  static WriteZapretUserListResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<WriteZapretUserListResponse>(
          WriteZapretUserListResponse.$_createMessage);
  static WriteZapretUserListResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get lineCount => $_getIZ(0);
  @$pb.TagNumber(1)
  set lineCount($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasLineCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearLineCount() => $_clearField(1);
}

class StartZapretAutoProbeRequest extends $pb.GeneratedMessage {
  factory StartZapretAutoProbeRequest() => StartZapretAutoProbeRequest._();

  StartZapretAutoProbeRequest._();

  factory StartZapretAutoProbeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartZapretAutoProbeRequest()..mergeFromBuffer(data, registry);
  factory StartZapretAutoProbeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartZapretAutoProbeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartZapretAutoProbeRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StartZapretAutoProbeRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartZapretAutoProbeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartZapretAutoProbeRequest copyWith(
          void Function(StartZapretAutoProbeRequest) updates) =>
      super.copyWith(
              (message) => updates(message as StartZapretAutoProbeRequest))
          as StartZapretAutoProbeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StartZapretAutoProbeRequest() / StartZapretAutoProbeRequest.new instead')
  static StartZapretAutoProbeRequest create() =>
      StartZapretAutoProbeRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      StartZapretAutoProbeRequest._();
  @$core.override
  StartZapretAutoProbeRequest createEmptyInstance() =>
      StartZapretAutoProbeRequest._();
  @$core.pragma('dart2js:noInline')
  static StartZapretAutoProbeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartZapretAutoProbeRequest>(
          StartZapretAutoProbeRequest.$_createMessage);
  static StartZapretAutoProbeRequest? _defaultInstance;
}

class StartZapretAutoProbeResponse extends $pb.GeneratedMessage {
  factory StartZapretAutoProbeResponse({
    $core.String? operationId,
    $core.int? totalSteps,
  }) {
    final result = StartZapretAutoProbeResponse._();
    if (operationId != null) result.operationId = operationId;
    if (totalSteps != null) result.totalSteps = totalSteps;
    return result;
  }

  StartZapretAutoProbeResponse._();

  factory StartZapretAutoProbeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartZapretAutoProbeResponse()..mergeFromBuffer(data, registry);
  factory StartZapretAutoProbeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartZapretAutoProbeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartZapretAutoProbeResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StartZapretAutoProbeResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aI(2, _omitFieldNames ? '' : 'totalSteps', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartZapretAutoProbeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartZapretAutoProbeResponse copyWith(
          void Function(StartZapretAutoProbeResponse) updates) =>
      super.copyWith(
              (message) => updates(message as StartZapretAutoProbeResponse))
          as StartZapretAutoProbeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StartZapretAutoProbeResponse() / StartZapretAutoProbeResponse.new instead')
  static StartZapretAutoProbeResponse create() =>
      StartZapretAutoProbeResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      StartZapretAutoProbeResponse._();
  @$core.override
  StartZapretAutoProbeResponse createEmptyInstance() =>
      StartZapretAutoProbeResponse._();
  @$core.pragma('dart2js:noInline')
  static StartZapretAutoProbeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartZapretAutoProbeResponse>(
          StartZapretAutoProbeResponse.$_createMessage);
  static StartZapretAutoProbeResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get totalSteps => $_getIZ(1);
  @$pb.TagNumber(2)
  set totalSteps($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTotalSteps() => $_has(1);
  @$pb.TagNumber(2)
  void clearTotalSteps() => $_clearField(2);
}

class CancelStepOperationRequest extends $pb.GeneratedMessage {
  factory CancelStepOperationRequest({
    $core.String? operationId,
  }) {
    final result = CancelStepOperationRequest._();
    if (operationId != null) result.operationId = operationId;
    return result;
  }

  CancelStepOperationRequest._();

  factory CancelStepOperationRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelStepOperationRequest()..mergeFromBuffer(data, registry);
  factory CancelStepOperationRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelStepOperationRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelStepOperationRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CancelStepOperationRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelStepOperationRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelStepOperationRequest copyWith(
          void Function(CancelStepOperationRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CancelStepOperationRequest))
          as CancelStepOperationRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CancelStepOperationRequest() / CancelStepOperationRequest.new instead')
  static CancelStepOperationRequest create() => CancelStepOperationRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CancelStepOperationRequest._();
  @$core.override
  CancelStepOperationRequest createEmptyInstance() =>
      CancelStepOperationRequest._();
  @$core.pragma('dart2js:noInline')
  static CancelStepOperationRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelStepOperationRequest>(
          CancelStepOperationRequest.$_createMessage);
  static CancelStepOperationRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);
}

class CancelStepOperationResponse extends $pb.GeneratedMessage {
  factory CancelStepOperationResponse({
    $core.bool? cancelled,
  }) {
    final result = CancelStepOperationResponse._();
    if (cancelled != null) result.cancelled = cancelled;
    return result;
  }

  CancelStepOperationResponse._();

  factory CancelStepOperationResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelStepOperationResponse()..mergeFromBuffer(data, registry);
  factory CancelStepOperationResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelStepOperationResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelStepOperationResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CancelStepOperationResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'cancelled')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelStepOperationResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelStepOperationResponse copyWith(
          void Function(CancelStepOperationResponse) updates) =>
      super.copyWith(
              (message) => updates(message as CancelStepOperationResponse))
          as CancelStepOperationResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CancelStepOperationResponse() / CancelStepOperationResponse.new instead')
  static CancelStepOperationResponse create() =>
      CancelStepOperationResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      CancelStepOperationResponse._();
  @$core.override
  CancelStepOperationResponse createEmptyInstance() =>
      CancelStepOperationResponse._();
  @$core.pragma('dart2js:noInline')
  static CancelStepOperationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelStepOperationResponse>(
          CancelStepOperationResponse.$_createMessage);
  static CancelStepOperationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get cancelled => $_getBF(0);
  @$pb.TagNumber(1)
  set cancelled($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCancelled() => $_has(0);
  @$pb.TagNumber(1)
  void clearCancelled() => $_clearField(1);
}

class ClearDiscordCacheRequest extends $pb.GeneratedMessage {
  factory ClearDiscordCacheRequest() => ClearDiscordCacheRequest._();

  ClearDiscordCacheRequest._();

  factory ClearDiscordCacheRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearDiscordCacheRequest()..mergeFromBuffer(data, registry);
  factory ClearDiscordCacheRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearDiscordCacheRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearDiscordCacheRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ClearDiscordCacheRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearDiscordCacheRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearDiscordCacheRequest copyWith(
          void Function(ClearDiscordCacheRequest) updates) =>
      super.copyWith((message) => updates(message as ClearDiscordCacheRequest))
          as ClearDiscordCacheRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClearDiscordCacheRequest() / ClearDiscordCacheRequest.new instead')
  static ClearDiscordCacheRequest create() => ClearDiscordCacheRequest._();
  static $pb.GeneratedMessage $_createMessage() => ClearDiscordCacheRequest._();
  @$core.override
  ClearDiscordCacheRequest createEmptyInstance() =>
      ClearDiscordCacheRequest._();
  @$core.pragma('dart2js:noInline')
  static ClearDiscordCacheRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClearDiscordCacheRequest>(
          ClearDiscordCacheRequest.$_createMessage);
  static ClearDiscordCacheRequest? _defaultInstance;
}

class ClearDiscordCacheResponse extends $pb.GeneratedMessage {
  factory ClearDiscordCacheResponse({
    $core.Iterable<$core.String>? clearedBranches,
    $fixnum.Int64? freedBytes,
  }) {
    final result = ClearDiscordCacheResponse._();
    if (clearedBranches != null) result.clearedBranches.addAll(clearedBranches);
    if (freedBytes != null) result.freedBytes = freedBytes;
    return result;
  }

  ClearDiscordCacheResponse._();

  factory ClearDiscordCacheResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearDiscordCacheResponse()..mergeFromBuffer(data, registry);
  factory ClearDiscordCacheResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearDiscordCacheResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearDiscordCacheResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ClearDiscordCacheResponse.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'clearedBranches')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'freedBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearDiscordCacheResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearDiscordCacheResponse copyWith(
          void Function(ClearDiscordCacheResponse) updates) =>
      super.copyWith((message) => updates(message as ClearDiscordCacheResponse))
          as ClearDiscordCacheResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClearDiscordCacheResponse() / ClearDiscordCacheResponse.new instead')
  static ClearDiscordCacheResponse create() => ClearDiscordCacheResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClearDiscordCacheResponse._();
  @$core.override
  ClearDiscordCacheResponse createEmptyInstance() =>
      ClearDiscordCacheResponse._();
  @$core.pragma('dart2js:noInline')
  static ClearDiscordCacheResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClearDiscordCacheResponse>(
          ClearDiscordCacheResponse.$_createMessage);
  static ClearDiscordCacheResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get clearedBranches => $_getList(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get freedBytes => $_getI64(1);
  @$pb.TagNumber(2)
  set freedBytes($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFreedBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearFreedBytes() => $_clearField(2);
}

class StartDiagnosticsRequest extends $pb.GeneratedMessage {
  factory StartDiagnosticsRequest() => StartDiagnosticsRequest._();

  StartDiagnosticsRequest._();

  factory StartDiagnosticsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartDiagnosticsRequest()..mergeFromBuffer(data, registry);
  factory StartDiagnosticsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartDiagnosticsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartDiagnosticsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StartDiagnosticsRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartDiagnosticsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartDiagnosticsRequest copyWith(
          void Function(StartDiagnosticsRequest) updates) =>
      super.copyWith((message) => updates(message as StartDiagnosticsRequest))
          as StartDiagnosticsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StartDiagnosticsRequest() / StartDiagnosticsRequest.new instead')
  static StartDiagnosticsRequest create() => StartDiagnosticsRequest._();
  static $pb.GeneratedMessage $_createMessage() => StartDiagnosticsRequest._();
  @$core.override
  StartDiagnosticsRequest createEmptyInstance() => StartDiagnosticsRequest._();
  @$core.pragma('dart2js:noInline')
  static StartDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartDiagnosticsRequest>(
          StartDiagnosticsRequest.$_createMessage);
  static StartDiagnosticsRequest? _defaultInstance;
}

class StartDiagnosticsResponse extends $pb.GeneratedMessage {
  factory StartDiagnosticsResponse({
    $core.String? operationId,
    $core.int? totalSteps,
  }) {
    final result = StartDiagnosticsResponse._();
    if (operationId != null) result.operationId = operationId;
    if (totalSteps != null) result.totalSteps = totalSteps;
    return result;
  }

  StartDiagnosticsResponse._();

  factory StartDiagnosticsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartDiagnosticsResponse()..mergeFromBuffer(data, registry);
  factory StartDiagnosticsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StartDiagnosticsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartDiagnosticsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: StartDiagnosticsResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'operationId')
    ..aI(2, _omitFieldNames ? '' : 'totalSteps', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartDiagnosticsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StartDiagnosticsResponse copyWith(
          void Function(StartDiagnosticsResponse) updates) =>
      super.copyWith((message) => updates(message as StartDiagnosticsResponse))
          as StartDiagnosticsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StartDiagnosticsResponse() / StartDiagnosticsResponse.new instead')
  static StartDiagnosticsResponse create() => StartDiagnosticsResponse._();
  static $pb.GeneratedMessage $_createMessage() => StartDiagnosticsResponse._();
  @$core.override
  StartDiagnosticsResponse createEmptyInstance() =>
      StartDiagnosticsResponse._();
  @$core.pragma('dart2js:noInline')
  static StartDiagnosticsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartDiagnosticsResponse>(
          StartDiagnosticsResponse.$_createMessage);
  static StartDiagnosticsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get operationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set operationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get totalSteps => $_getIZ(1);
  @$pb.TagNumber(2)
  set totalSteps($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTotalSteps() => $_has(1);
  @$pb.TagNumber(2)
  void clearTotalSteps() => $_clearField(2);
}

class GetTimelineRequest extends $pb.GeneratedMessage {
  factory GetTimelineRequest({
    $core.int? limit,
    $fixnum.Int64? beforeId,
  }) {
    final result = GetTimelineRequest._();
    if (limit != null) result.limit = limit;
    if (beforeId != null) result.beforeId = beforeId;
    return result;
  }

  GetTimelineRequest._();

  factory GetTimelineRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetTimelineRequest()..mergeFromBuffer(data, registry);
  factory GetTimelineRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetTimelineRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetTimelineRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetTimelineRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'beforeId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetTimelineRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetTimelineRequest copyWith(void Function(GetTimelineRequest) updates) =>
      super.copyWith((message) => updates(message as GetTimelineRequest))
          as GetTimelineRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetTimelineRequest() / GetTimelineRequest.new instead')
  static GetTimelineRequest create() => GetTimelineRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetTimelineRequest._();
  @$core.override
  GetTimelineRequest createEmptyInstance() => GetTimelineRequest._();
  @$core.pragma('dart2js:noInline')
  static GetTimelineRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetTimelineRequest>(
          GetTimelineRequest.$_createMessage);
  static GetTimelineRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get limit => $_getIZ(0);
  @$pb.TagNumber(1)
  set limit($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasLimit() => $_has(0);
  @$pb.TagNumber(1)
  void clearLimit() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get beforeId => $_getI64(1);
  @$pb.TagNumber(2)
  set beforeId($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasBeforeId() => $_has(1);
  @$pb.TagNumber(2)
  void clearBeforeId() => $_clearField(2);
}

class GetTimelineResponse extends $pb.GeneratedMessage {
  factory GetTimelineResponse({
    $core.Iterable<TimelineEntry>? entries,
  }) {
    final result = GetTimelineResponse._();
    if (entries != null) result.entries.addAll(entries);
    return result;
  }

  GetTimelineResponse._();

  factory GetTimelineResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetTimelineResponse()..mergeFromBuffer(data, registry);
  factory GetTimelineResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetTimelineResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetTimelineResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: GetTimelineResponse.$_createMessage)
    ..pPM<TimelineEntry>(1, _omitFieldNames ? '' : 'entries',
        subBuilder: TimelineEntry.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetTimelineResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetTimelineResponse copyWith(void Function(GetTimelineResponse) updates) =>
      super.copyWith((message) => updates(message as GetTimelineResponse))
          as GetTimelineResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use GetTimelineResponse() / GetTimelineResponse.new instead')
  static GetTimelineResponse create() => GetTimelineResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetTimelineResponse._();
  @$core.override
  GetTimelineResponse createEmptyInstance() => GetTimelineResponse._();
  @$core.pragma('dart2js:noInline')
  static GetTimelineResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetTimelineResponse>(
          GetTimelineResponse.$_createMessage);
  static GetTimelineResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<TimelineEntry> get entries => $_getList(0);
}

class ResetNetworkRequest extends $pb.GeneratedMessage {
  factory ResetNetworkRequest({
    $core.bool? confirmed,
  }) {
    final result = ResetNetworkRequest._();
    if (confirmed != null) result.confirmed = confirmed;
    return result;
  }

  ResetNetworkRequest._();

  factory ResetNetworkRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetNetworkRequest()..mergeFromBuffer(data, registry);
  factory ResetNetworkRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetNetworkRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetNetworkRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetNetworkRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'confirmed')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetNetworkRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetNetworkRequest copyWith(void Function(ResetNetworkRequest) updates) =>
      super.copyWith((message) => updates(message as ResetNetworkRequest))
          as ResetNetworkRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ResetNetworkRequest() / ResetNetworkRequest.new instead')
  static ResetNetworkRequest create() => ResetNetworkRequest._();
  static $pb.GeneratedMessage $_createMessage() => ResetNetworkRequest._();
  @$core.override
  ResetNetworkRequest createEmptyInstance() => ResetNetworkRequest._();
  @$core.pragma('dart2js:noInline')
  static ResetNetworkRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResetNetworkRequest>(
          ResetNetworkRequest.$_createMessage);
  static ResetNetworkRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get confirmed => $_getBF(0);
  @$pb.TagNumber(1)
  set confirmed($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasConfirmed() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfirmed() => $_clearField(1);
}

class ResetNetworkResponse extends $pb.GeneratedMessage {
  factory ResetNetworkResponse({
    $core.bool? succeeded,
    $core.String? summary,
  }) {
    final result = ResetNetworkResponse._();
    if (succeeded != null) result.succeeded = succeeded;
    if (summary != null) result.summary = summary;
    return result;
  }

  ResetNetworkResponse._();

  factory ResetNetworkResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetNetworkResponse()..mergeFromBuffer(data, registry);
  factory ResetNetworkResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResetNetworkResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResetNetworkResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ResetNetworkResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'succeeded')
    ..aOS(2, _omitFieldNames ? '' : 'summary')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetNetworkResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResetNetworkResponse copyWith(void Function(ResetNetworkResponse) updates) =>
      super.copyWith((message) => updates(message as ResetNetworkResponse))
          as ResetNetworkResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ResetNetworkResponse() / ResetNetworkResponse.new instead')
  static ResetNetworkResponse create() => ResetNetworkResponse._();
  static $pb.GeneratedMessage $_createMessage() => ResetNetworkResponse._();
  @$core.override
  ResetNetworkResponse createEmptyInstance() => ResetNetworkResponse._();
  @$core.pragma('dart2js:noInline')
  static ResetNetworkResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResetNetworkResponse>(
          ResetNetworkResponse.$_createMessage);
  static ResetNetworkResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get succeeded => $_getBF(0);
  @$pb.TagNumber(1)
  set succeeded($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSucceeded() => $_has(0);
  @$pb.TagNumber(1)
  void clearSucceeded() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get summary => $_getSZ(1);
  @$pb.TagNumber(2)
  set summary($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSummary() => $_has(1);
  @$pb.TagNumber(2)
  void clearSummary() => $_clearField(2);
}

class ExportDiagnosticsRequest extends $pb.GeneratedMessage {
  factory ExportDiagnosticsRequest({
    $core.bool? includeLogs,
  }) {
    final result = ExportDiagnosticsRequest._();
    if (includeLogs != null) result.includeLogs = includeLogs;
    return result;
  }

  ExportDiagnosticsRequest._();

  factory ExportDiagnosticsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportDiagnosticsRequest()..mergeFromBuffer(data, registry);
  factory ExportDiagnosticsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportDiagnosticsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportDiagnosticsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ExportDiagnosticsRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'includeLogs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportDiagnosticsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportDiagnosticsRequest copyWith(
          void Function(ExportDiagnosticsRequest) updates) =>
      super.copyWith((message) => updates(message as ExportDiagnosticsRequest))
          as ExportDiagnosticsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ExportDiagnosticsRequest() / ExportDiagnosticsRequest.new instead')
  static ExportDiagnosticsRequest create() => ExportDiagnosticsRequest._();
  static $pb.GeneratedMessage $_createMessage() => ExportDiagnosticsRequest._();
  @$core.override
  ExportDiagnosticsRequest createEmptyInstance() =>
      ExportDiagnosticsRequest._();
  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportDiagnosticsRequest>(
          ExportDiagnosticsRequest.$_createMessage);
  static ExportDiagnosticsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get includeLogs => $_getBF(0);
  @$pb.TagNumber(1)
  set includeLogs($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasIncludeLogs() => $_has(0);
  @$pb.TagNumber(1)
  void clearIncludeLogs() => $_clearField(1);
}

class ExportDiagnosticsResponse extends $pb.GeneratedMessage {
  factory ExportDiagnosticsResponse({
    $core.String? outputPath,
    $fixnum.Int64? sizeBytes,
    $core.bool? secretsMasked,
  }) {
    final result = ExportDiagnosticsResponse._();
    if (outputPath != null) result.outputPath = outputPath;
    if (sizeBytes != null) result.sizeBytes = sizeBytes;
    if (secretsMasked != null) result.secretsMasked = secretsMasked;
    return result;
  }

  ExportDiagnosticsResponse._();

  factory ExportDiagnosticsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportDiagnosticsResponse()..mergeFromBuffer(data, registry);
  factory ExportDiagnosticsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExportDiagnosticsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportDiagnosticsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: ExportDiagnosticsResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'outputPath')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'secretsMasked')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportDiagnosticsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExportDiagnosticsResponse copyWith(
          void Function(ExportDiagnosticsResponse) updates) =>
      super.copyWith((message) => updates(message as ExportDiagnosticsResponse))
          as ExportDiagnosticsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ExportDiagnosticsResponse() / ExportDiagnosticsResponse.new instead')
  static ExportDiagnosticsResponse create() => ExportDiagnosticsResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ExportDiagnosticsResponse._();
  @$core.override
  ExportDiagnosticsResponse createEmptyInstance() =>
      ExportDiagnosticsResponse._();
  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportDiagnosticsResponse>(
          ExportDiagnosticsResponse.$_createMessage);
  static ExportDiagnosticsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get outputPath => $_getSZ(0);
  @$pb.TagNumber(1)
  set outputPath($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOutputPath() => $_has(0);
  @$pb.TagNumber(1)
  void clearOutputPath() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sizeBytes => $_getI64(1);
  @$pb.TagNumber(2)
  set sizeBytes($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSizeBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearSizeBytes() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get secretsMasked => $_getBF(2);
  @$pb.TagNumber(3)
  set secretsMasked($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSecretsMasked() => $_has(2);
  @$pb.TagNumber(3)
  void clearSecretsMasked() => $_clearField(3);
}

class CheckUpdateRequest extends $pb.GeneratedMessage {
  factory CheckUpdateRequest({
    $core.bool? includePrerelease,
  }) {
    final result = CheckUpdateRequest._();
    if (includePrerelease != null) result.includePrerelease = includePrerelease;
    return result;
  }

  CheckUpdateRequest._();

  factory CheckUpdateRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CheckUpdateRequest()..mergeFromBuffer(data, registry);
  factory CheckUpdateRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CheckUpdateRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CheckUpdateRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CheckUpdateRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'includePrerelease')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CheckUpdateRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CheckUpdateRequest copyWith(void Function(CheckUpdateRequest) updates) =>
      super.copyWith((message) => updates(message as CheckUpdateRequest))
          as CheckUpdateRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CheckUpdateRequest() / CheckUpdateRequest.new instead')
  static CheckUpdateRequest create() => CheckUpdateRequest._();
  static $pb.GeneratedMessage $_createMessage() => CheckUpdateRequest._();
  @$core.override
  CheckUpdateRequest createEmptyInstance() => CheckUpdateRequest._();
  @$core.pragma('dart2js:noInline')
  static CheckUpdateRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CheckUpdateRequest>(
          CheckUpdateRequest.$_createMessage);
  static CheckUpdateRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get includePrerelease => $_getBF(0);
  @$pb.TagNumber(1)
  set includePrerelease($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasIncludePrerelease() => $_has(0);
  @$pb.TagNumber(1)
  void clearIncludePrerelease() => $_clearField(1);
}

class CheckUpdateResponse extends $pb.GeneratedMessage {
  factory CheckUpdateResponse({
    $core.bool? updateAvailable,
    $core.String? currentVersion,
    $core.String? latestVersion,
    $core.String? changelog,
    $core.String? downloadUrl,
    $core.String? sha256,
    $fixnum.Int64? publishedAtUnix,
  }) {
    final result = CheckUpdateResponse._();
    if (updateAvailable != null) result.updateAvailable = updateAvailable;
    if (currentVersion != null) result.currentVersion = currentVersion;
    if (latestVersion != null) result.latestVersion = latestVersion;
    if (changelog != null) result.changelog = changelog;
    if (downloadUrl != null) result.downloadUrl = downloadUrl;
    if (sha256 != null) result.sha256 = sha256;
    if (publishedAtUnix != null) result.publishedAtUnix = publishedAtUnix;
    return result;
  }

  CheckUpdateResponse._();

  factory CheckUpdateResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CheckUpdateResponse()..mergeFromBuffer(data, registry);
  factory CheckUpdateResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CheckUpdateResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CheckUpdateResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: CheckUpdateResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'updateAvailable')
    ..aOS(2, _omitFieldNames ? '' : 'currentVersion')
    ..aOS(3, _omitFieldNames ? '' : 'latestVersion')
    ..aOS(4, _omitFieldNames ? '' : 'changelog')
    ..aOS(5, _omitFieldNames ? '' : 'downloadUrl')
    ..aOS(6, _omitFieldNames ? '' : 'sha256')
    ..aInt64(7, _omitFieldNames ? '' : 'publishedAtUnix')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CheckUpdateResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CheckUpdateResponse copyWith(void Function(CheckUpdateResponse) updates) =>
      super.copyWith((message) => updates(message as CheckUpdateResponse))
          as CheckUpdateResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use CheckUpdateResponse() / CheckUpdateResponse.new instead')
  static CheckUpdateResponse create() => CheckUpdateResponse._();
  static $pb.GeneratedMessage $_createMessage() => CheckUpdateResponse._();
  @$core.override
  CheckUpdateResponse createEmptyInstance() => CheckUpdateResponse._();
  @$core.pragma('dart2js:noInline')
  static CheckUpdateResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CheckUpdateResponse>(
          CheckUpdateResponse.$_createMessage);
  static CheckUpdateResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get updateAvailable => $_getBF(0);
  @$pb.TagNumber(1)
  set updateAvailable($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUpdateAvailable() => $_has(0);
  @$pb.TagNumber(1)
  void clearUpdateAvailable() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get currentVersion => $_getSZ(1);
  @$pb.TagNumber(2)
  set currentVersion($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCurrentVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearCurrentVersion() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get latestVersion => $_getSZ(2);
  @$pb.TagNumber(3)
  set latestVersion($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLatestVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearLatestVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get changelog => $_getSZ(3);
  @$pb.TagNumber(4)
  set changelog($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasChangelog() => $_has(3);
  @$pb.TagNumber(4)
  void clearChangelog() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get downloadUrl => $_getSZ(4);
  @$pb.TagNumber(5)
  set downloadUrl($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasDownloadUrl() => $_has(4);
  @$pb.TagNumber(5)
  void clearDownloadUrl() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get sha256 => $_getSZ(5);
  @$pb.TagNumber(6)
  set sha256($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasSha256() => $_has(5);
  @$pb.TagNumber(6)
  void clearSha256() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get publishedAtUnix => $_getI64(6);
  @$pb.TagNumber(7)
  set publishedAtUnix($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasPublishedAtUnix() => $_has(6);
  @$pb.TagNumber(7)
  void clearPublishedAtUnix() => $_clearField(7);
}

class DownloadUpdateRequest extends $pb.GeneratedMessage {
  factory DownloadUpdateRequest({
    $core.bool? includePrerelease,
  }) {
    final result = DownloadUpdateRequest._();
    if (includePrerelease != null) result.includePrerelease = includePrerelease;
    return result;
  }

  DownloadUpdateRequest._();

  factory DownloadUpdateRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownloadUpdateRequest()..mergeFromBuffer(data, registry);
  factory DownloadUpdateRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownloadUpdateRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DownloadUpdateRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DownloadUpdateRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'includePrerelease')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownloadUpdateRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownloadUpdateRequest copyWith(
          void Function(DownloadUpdateRequest) updates) =>
      super.copyWith((message) => updates(message as DownloadUpdateRequest))
          as DownloadUpdateRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DownloadUpdateRequest() / DownloadUpdateRequest.new instead')
  static DownloadUpdateRequest create() => DownloadUpdateRequest._();
  static $pb.GeneratedMessage $_createMessage() => DownloadUpdateRequest._();
  @$core.override
  DownloadUpdateRequest createEmptyInstance() => DownloadUpdateRequest._();
  @$core.pragma('dart2js:noInline')
  static DownloadUpdateRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DownloadUpdateRequest>(
          DownloadUpdateRequest.$_createMessage);
  static DownloadUpdateRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get includePrerelease => $_getBF(0);
  @$pb.TagNumber(1)
  set includePrerelease($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasIncludePrerelease() => $_has(0);
  @$pb.TagNumber(1)
  void clearIncludePrerelease() => $_clearField(1);
}

class DownloadUpdateResponse extends $pb.GeneratedMessage {
  factory DownloadUpdateResponse({
    $core.String? installerPath,
    $core.String? version,
    $core.String? sha256,
  }) {
    final result = DownloadUpdateResponse._();
    if (installerPath != null) result.installerPath = installerPath;
    if (version != null) result.version = version;
    if (sha256 != null) result.sha256 = sha256;
    return result;
  }

  DownloadUpdateResponse._();

  factory DownloadUpdateResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownloadUpdateResponse()..mergeFromBuffer(data, registry);
  factory DownloadUpdateResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownloadUpdateResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DownloadUpdateResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'gungnir.engine.v1'),
      createEmptyInstance: DownloadUpdateResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'installerPath')
    ..aOS(2, _omitFieldNames ? '' : 'version')
    ..aOS(3, _omitFieldNames ? '' : 'sha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownloadUpdateResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownloadUpdateResponse copyWith(
          void Function(DownloadUpdateResponse) updates) =>
      super.copyWith((message) => updates(message as DownloadUpdateResponse))
          as DownloadUpdateResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DownloadUpdateResponse() / DownloadUpdateResponse.new instead')
  static DownloadUpdateResponse create() => DownloadUpdateResponse._();
  static $pb.GeneratedMessage $_createMessage() => DownloadUpdateResponse._();
  @$core.override
  DownloadUpdateResponse createEmptyInstance() => DownloadUpdateResponse._();
  @$core.pragma('dart2js:noInline')
  static DownloadUpdateResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DownloadUpdateResponse>(
          DownloadUpdateResponse.$_createMessage);
  static DownloadUpdateResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get installerPath => $_getSZ(0);
  @$pb.TagNumber(1)
  set installerPath($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasInstallerPath() => $_has(0);
  @$pb.TagNumber(1)
  void clearInstallerPath() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get version => $_getSZ(1);
  @$pb.TagNumber(2)
  set version($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersion() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get sha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set sha256($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearSha256() => $_clearField(3);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
