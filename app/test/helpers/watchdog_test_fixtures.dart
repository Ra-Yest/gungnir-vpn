import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/ipc_framing.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/win32_overlapped_pipe.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

ReasonsRepository loadWatchdogTestReasonsRepo() {
  final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
  return ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
}

pb.WatchdogStatus makeReadyWatchdog({
  String currentNode = 'proxy-de-1',
  String standbyNode = 'proxy-de-2',
  required DateTime now,
  int ttlMs = 30000,
  int ageMs = 0,
  pb.WatchdogPowerProfile profile =
      pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_NORMAL,
  pb.WatchdogThresholdsSource source =
      pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
  String thresholdsError = '',
  int quarantinedCount = 0,
  pb.WatchdogAutoSwitch? lastAutoSwitch,
}) {
  final int updatedMs = now.millisecondsSinceEpoch - ageMs;
  return pb.WatchdogStatus(
    active: true,
    currentNodeTag: currentNode,
    effectiveProfile: profile,
    thresholdsSource: source,
    thresholdsError: thresholdsError,
    standbyNodeTag: standbyNode,
    standbyTtlMs: Int64(ttlMs),
    standbyUpdatedAtUnixMs: Int64(updatedMs),
    standbyExpiresAtUnixMs: Int64(updatedMs + ttlMs),
    quarantinedNodesCount: quarantinedCount,
    lastAutoSwitch: lastAutoSwitch,
  );
}

pb.EngineStatus makeEngineStatus({
  pb.ConnectionState state =
      pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
  pb.ConnectionMode mode = pb.ConnectionMode.CONNECTION_MODE_VPN,
  String activeEntryId = 'entry-de-01',
  String activeOutboundTag = 'proxy-de-1',
  String exitIp = '198.51.100.10',
  String exitCountryCode = 'DE',
  int latencyMs = 42,
  pb.WatchdogStatus? watchdog,
}) {
  return pb.EngineStatus(
    state: state,
    mode: mode,
    activeEntryId: activeEntryId,
    activeOutboundTag: activeOutboundTag,
    exitIp: exitIp,
    exitCountryCode: exitCountryCode,
    activeLatencyMs: latencyMs,
    watchdog: watchdog,
  );
}

/// Simulator fixture mimicking an older daemon protocol that does not emit
/// `EngineStatus.watchdog` in snapshots, RPC responses, or events.
class LegacyDaemonSimClient extends SimEngineClient {
  LegacyDaemonSimClient({
    super.scenario = SimScenario.happyPath,
    super.stepDelay = Duration.zero,
  });

  static pb.EngineStatus _stripWatchdog(pb.EngineStatus status) {
    return status.deepCopy()..clearWatchdog();
  }

  static pb.GetSnapshotResponse _stripSnapshot(pb.GetSnapshotResponse snap) {
    final pb.GetSnapshotResponse copy = snap.deepCopy();
    if (copy.hasStatus()) {
      copy.status = _stripWatchdog(copy.status);
    }
    return copy;
  }

  static pb.EngineEvent _stripEvent(pb.EngineEvent event) {
    if (!event.hasStateChanged() || !event.stateChanged.hasStatus()) {
      return event;
    }
    final pb.EngineEvent copy = event.deepCopy();
    copy.stateChanged.status = _stripWatchdog(copy.stateChanged.status);
    return copy;
  }

  @override
  Stream<pb.EngineEvent> get events => super.events.map(_stripEvent);

  @override
  Stream<pb.GetSnapshotResponse> get resyncSnapshots =>
      super.resyncSnapshots.map(_stripSnapshot);

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    return _stripSnapshot(
      await super.getSnapshot(
        includeServers: includeServers,
        includeTimeline: includeTimeline,
      ),
    );
  }

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) async {
    final pb.ConnectResponse resp = await super.connect(request);
    if (resp.hasStatus()) {
      resp.status = _stripWatchdog(resp.status);
    }
    return resp;
  }

  @override
  Future<pb.DisconnectResponse> disconnect() async {
    final pb.DisconnectResponse resp = await super.disconnect();
    if (resp.hasStatus()) {
      resp.status = _stripWatchdog(resp.status);
    }
    return resp;
  }

  @override
  Future<pb.ResetErrorResponse> resetError() async {
    final pb.ResetErrorResponse resp = await super.resetError();
    if (resp.hasStatus()) {
      resp.status = _stripWatchdog(resp.status);
    }
    return resp;
  }

  @override
  Future<pb.SelectServerResponse> selectServer(
    pb.SelectServerRequest request,
  ) async {
    final pb.SelectServerResponse resp = await super.selectServer(request);
    if (resp.hasStatus()) {
      resp.status = _stripWatchdog(resp.status);
    }
    return resp;
  }
}

class WatchdogTestSimClient extends SimEngineClient {
  WatchdogTestSimClient({
    super.scenario = SimScenario.happyPath,
    super.stepDelay = Duration.zero,
    List<pb.TimelineEntry>? customTimeline,
  }) : _customTimeline = customTimeline ?? const <pb.TimelineEntry>[];

  final List<pb.TimelineEntry> _customTimeline;
  final StreamController<pb.EngineEvent> _mergedEvents =
      StreamController<pb.EngineEvent>.broadcast();
  StreamSubscription<pb.EngineEvent>? _superSub;

  pb.GetSnapshotResponse? overrideSnapshot;
  Object? nextDisconnectError;

  @override
  Stream<pb.EngineEvent> get events {
    _superSub ??= super.events.listen(_mergedEvents.add);
    return _mergedEvents.stream;
  }

  void emitRawEvent(pb.EngineEvent event) {
    if (!_mergedEvents.isClosed) {
      _mergedEvents.add(event);
    }
  }

  void emitStatusWithoutFsmChange(pb.EngineStatus status, {int seq = 100}) {
    emitRawEvent(
      pb.EngineEvent(
        seq: Int64(seq),
        stateChanged: pb.StateChangedEvent(
          previousState: status.state,
          currentState: status.state,
          reasonCode: status.reasonCode,
          status: status,
        ),
      ),
    );
  }

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    if (overrideSnapshot != null) {
      return overrideSnapshot!.deepCopy();
    }
    return super.getSnapshot(
      includeServers: includeServers,
      includeTimeline: includeTimeline,
    );
  }

  @override
  Future<pb.DisconnectResponse> disconnect() async {
    if (nextDisconnectError != null) {
      final Object err = nextDisconnectError!;
      nextDisconnectError = null;
      throw err;
    }
    return super.disconnect();
  }

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) async {
    if (_customTimeline.isNotEmpty) {
      return pb.GetTimelineResponse(
        entries: _customTimeline
            .take(limit)
            .map((pb.TimelineEntry e) => e.deepCopy())
            .toList(growable: false),
      );
    }
    return super.getTimeline(limit: limit, beforeId: beforeId);
  }

  @override
  Future<void> dispose() async {
    await _superSub?.cancel();
    await _mergedEvents.close();
    await super.dispose();
  }
}

class FakeWatchdogPipeTransport implements IpcPipeTransport {
  FakeWatchdogPipeTransport(this.snapshot);

  final pb.GetSnapshotResponse snapshot;
  final StreamController<Uint8List> _incoming =
      StreamController<Uint8List>.broadcast();
  bool _closed = false;

  @override
  Stream<Uint8List> get incomingFrames => _incoming.stream;

  @override
  bool get isClosed => _closed;

  Future<void> simulateDrop() async {
    await close();
  }

  @override
  Future<void> sendFrame(Uint8List payload) async {
    if (_closed) {
      throw StateError('pipe closed');
    }
    encodeIpcFrame(payload);
    final pb.EngineEnvelope env = pb.EngineEnvelope.fromBuffer(payload);
    final pb.EngineRequest req = env.request;

    late final pb.EngineResponse resp;
    switch (req.whichMethod()) {
      case pb.EngineRequest_Method.hello:
        resp = pb.EngineResponse(
          hello: pb.HelloResponse(
            protocolVersion: 1,
            compatible: true,
            engineVersion: '1.2.0-test',
          ),
        );
        break;
      case pb.EngineRequest_Method.subscribeEvents:
        resp = pb.EngineResponse(
          subscribeEvents: pb.SubscribeEventsResponse(
            currentSeq: snapshot.currentSeq,
            snapshotRequired: false,
          ),
        );
        break;
      case pb.EngineRequest_Method.getSnapshot:
        resp = pb.EngineResponse(getSnapshot: snapshot.deepCopy());
        break;
      case pb.EngineRequest_Method.getTimeline:
        resp = pb.EngineResponse(
          getTimeline: pb.GetTimelineResponse(entries: snapshot.recentTimeline),
        );
        break;
      default:
        resp = pb.EngineResponse(
          error: pb.RpcError(
            code: pb.ErrorCode.ERROR_CODE_UNKNOWN_METHOD,
            message: 'unhandled',
          ),
        );
        break;
    }

    final pb.EngineEnvelope reply = pb.EngineEnvelope(
      requestId: env.requestId,
      response: resp,
    );
    scheduleMicrotask(() {
      if (!_closed && !_incoming.isClosed) {
        _incoming.add(Uint8List.fromList(reply.writeToBuffer()));
      }
    });
  }

  @override
  Future<void> close() async {
    _closed = true;
    if (!_incoming.isClosed) {
      await _incoming.close();
    }
  }
}

Future<ProviderContainer> pumpWatchdogTestHarness(
  WidgetTester tester, {
  required Widget child,
  required ReasonsRepository reasonsRepo,
  SimEngineClient? simClient,
  PipeEngineClient? pipeClient,
  DateTime Function()? clock,
  Size viewportSize = const Size(420, 760),
  double textScale = 1.0,
  bool streamerMode = false,
}) async {
  tester.view.physicalSize = viewportSize;
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final effectiveClient = simClient ?? pipeClient!;
  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(effectiveClient),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
      if (clock != null) clockProvider.overrideWithValue(clock),
    ],
  );
  addTearDown(effectiveClient.dispose);
  addTearDown(container.dispose);

  await tester.runAsync(() => container.read(reasonsCatalogProvider.future));
  if (streamerMode) {
    await tester.runAsync(
      () => container.read(streamerModeProvider.notifier).setEnabled(true),
    );
  }

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MediaQuery(
        data: MediaQueryData(
          size: viewportSize,
          textScaler: TextScaler.linear(textScale),
          disableAnimations: true,
        ),
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: AppTheme.dark(),
          locale: const Locale('ru'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          home: Scaffold(
            backgroundColor: AppTokens.bg,
            body: child,
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return container;
}
