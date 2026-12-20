import 'dart:async';
import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../core/app_version.dart';
import '../../domain/subscription_helpers.dart';
import 'engine_client.dart';
import 'ipc_framing.dart';

/// Canonical TDD v3.5 section 9.3 simulator scenarios.
enum SimScenario {
  happyPath,
  stall16kb,
  stubSubscription,
  hwidLimit,
  quota90,
  offlineFlap,
  coreCrash,
  expired,
  rollbackApplying,
}

/// Pure-Dart in-memory [EngineClient] implementing all 32 RPCs from
/// `api/engine.proto` and all 9 simulator scenarios for deterministic UI and
/// state testing.
class SimEngineClient implements EngineClient {
  SimEngineClient({
    SimScenario scenario = SimScenario.happyPath,
    this.stepDelay = Duration.zero,
  }) {
    loadScenario(scenario);
  }

  final Duration stepDelay;

  final StreamController<pb.EngineEvent> _eventsController =
      StreamController<pb.EngineEvent>.broadcast();
  final StreamController<pb.GetSnapshotResponse> _resyncController =
      StreamController<pb.GetSnapshotResponse>.broadcast();

  late SimScenario _scenario;
  late pb.EngineStatus _status;
  late pb.SubscriptionInfo _subscription;
  List<pb.SubscriptionInfo> _subscriptions = <pb.SubscriptionInfo>[];
  final Map<String, String> _subscriptionUrls = <String, String>{};
  final Map<String, String> _manualUris = <String, String>{};
  late List<pb.ServerSummary> _servers;
  late pb.Settings _settings;
  late pb.ZapretStatus _zapret;
  late List<String> _zapretUserList;
  final List<pb.TimelineEntry> _timeline = <pb.TimelineEntry>[];

  int _seq = 0;
  int _timelineSeq = 0;
  int _opCounter = 0;
  bool _disposed = false;
  bool _pingCancelled = false;
  String? _activePingOpId;
  pb.WatchdogAutoSwitch? _pendingAutoSwitch;
  pb.WatchdogAutoSwitch? _lastAutoSwitch;
  int _quarantinedNodesCount = 0;
  bool _zapretManualMode = false;
  List<pb.ZapretReserveStrategy> _zapretReserves = <pb.ZapretReserveStrategy>[];
  static const int _zapretReserveTtlMs = 2 * 60 * 60 * 1000;
  int _zapretReserveUpdatedMs = 0;
  pb.ZapretReserveUnavailableReason _zapretReserveReason =
      pb.ZapretReserveUnavailableReason
          .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY;
  int _zapretLastAutoProbeMs = 0;
  int _zapretLastHealthMs = 0;
  bool _zapretLastHealthPassed = false;
  List<pb.ZapretQuarantinedStrategy> _zapretQuarantined =
      <pb.ZapretQuarantinedStrategy>[];
  pb.ZapretSwitchRecord? _zapretLastSwitch;
  final List<pb.ZapretSwitchRecord> _zapretHistory = <pb.ZapretSwitchRecord>[];
  String _zapretLastReason = '';
  bool _stepCancelled = false;
  String? _activeStepOpId;
  int _connectGen = 0;
  int _restartCount = 0;

  /// Configurable delay for [restartDaemon] in tests.
  Duration restartDelay = Duration.zero;

  /// Optional error to throw from [restartDaemon] in tests.
  Object? restartError;

  /// Number of times [restartDaemon] has been invoked.
  int get restartCount => _restartCount;

  @override
  Stream<pb.EngineEvent> get events => _eventsController.stream;

  @override
  Stream<pb.GetSnapshotResponse> get resyncSnapshots =>
      _resyncController.stream;

  SimScenario get scenario => _scenario;

  /// Resets internal simulator state to [scenario].
  void loadScenario(SimScenario scenario) {
    _scenario = scenario;
    _connectGen++;
    _timeline.clear();
    _timelineSeq = 0;
    _zapretUserList = <String>['youtube.com', 'discord.com'];
    _zapretManualMode = false;
    _zapretReserves = <pb.ZapretReserveStrategy>[];
    _zapretReserveUpdatedMs = 0;
    _zapretReserveReason = pb.ZapretReserveUnavailableReason
        .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY;
    _zapretLastAutoProbeMs = 0;
    _zapretLastHealthMs = 0;
    _zapretLastHealthPassed = false;
    _zapretQuarantined = <pb.ZapretQuarantinedStrategy>[];
    _zapretLastSwitch = null;
    _zapretHistory.clear();
    _zapretLastReason = '';
    _settings = _defaultSettings();

    _zapret = pb.ZapretStatus(
      installed: true,
      version: 'v1.10.4',
      previousVersion: 'v1.10.3',
      rollbackAvailable: true,
      running: false,
      activeStrategyId: 'general_alt',
      gameFilterMode: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
      ipsetMode: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
      strategies: <pb.ZapretStrategy>[
        pb.ZapretStrategy(
          id: 'general_alt',
          displayName: 'General ALT',
          description: 'Recommended balanced DPI bypass',
          recommended: true,
        ),
        pb.ZapretStrategy(
          id: 'general_mgts',
          displayName: 'General MGTS',
          description: 'Profile for strict ISP filtering',
          recommended: false,
        ),
      ],
    );

    _status = pb.EngineStatus(
      state: pb.ConnectionState.CONNECTION_STATE_IDLE,
      mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
      reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      activeEntryId: 'entry-de-01',
      activeOutboundTag: 'proxy-de-1',
      network: pb.NetworkFingerprint(
        fingerprintId: 'fp-sim-wifi-01',
        transport: pb.NetworkTransportType.NETWORK_TRANSPORT_TYPE_WIFI,
        interfaceName: 'Wi-Fi',
        ssidHint: 'SimNet',
        countryCode: 'RU',
        asn: 'AS64512',
      ),
      detail: 'Simulator ready (${scenario.name})',
    );

    switch (scenario) {
      case SimScenario.stubSubscription:
        _subscription = normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-stub',
            title: 'Provider Notice',
            isStub: true,
            supportUrl: 'https://panel.example.invalid/support',
            lastUpdatedUnix: Int64(1795608000),
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-9a8b****EF90',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidNotSupported: true,
              lastHttpStatus: 404,
            ),
          ),
        );
        _servers = <pb.ServerSummary>[
          pb.ServerSummary(
            entryId: 'entry-stub-01',
            subscriptionId: 'sub-stub',
            remarks: 'App not supported',
            description: 'Provider returned stub entry',
            serverClass: pb.ServerClass.SERVER_CLASS_STUB,
            nodeCount: 1,
          ),
        ];
        _status.activeEntryId = 'entry-stub-01';
        _status.activeOutboundTag = '';
        break;

      case SimScenario.hwidLimit:
        _subscription = normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-hwid',
            title: 'Gungnir Primary',
            profileWebPageUrl: 'https://panel.example.invalid/devices',
            supportUrl: 'https://panel.example.invalid/support',
            lastUpdatedUnix: Int64(1795608000),
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-9a8b****EF90',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidActive: true,
              hwidLimit: 3,
              hwidMaxDevicesReached: true,
              lastHttpStatus: 404,
            ),
          ),
        );
        _servers = _defaultServers('sub-hwid');
        break;

      case SimScenario.expired:
        _subscription = normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-expired',
            title: 'Gungnir Expired',
            uploadBytes: Int64(1073741824),
            downloadBytes: Int64(2147483648),
            totalBytes: Int64(10737418240),
            expireUnix: Int64(1795521600),
            serverNowUnix: Int64(1795608000),
            isExpired: true,
            showRenewButton: true,
            expireButtonLink: 'https://panel.example.invalid/renew',
            profileWebPageUrl: 'https://panel.example.invalid/profile',
            lastUpdatedUnix: Int64(1795608000),
            hwid: _defaultHwid(),
          ),
        );
        _servers = _defaultServers('sub-expired');
        break;

      case SimScenario.quota90:
        _subscription = normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-quota90',
            title: 'Gungnir 10GB Plan',
            uploadBytes: Int64(2147483648),
            downloadBytes: Int64(7516192768),
            totalBytes: Int64(10737418240),
            expireUnix: Int64(1796817600),
            serverNowUnix: Int64(1795608000),
            usagePercent: 90,
            showRenewButton: true,
            expireButtonLink: 'https://panel.example.invalid/renew',
            lastUpdatedUnix: Int64(1795608000),
            hwid: _defaultHwid(),
          ),
        );
        _servers = _defaultServers('sub-quota90');
        break;

      case SimScenario.happyPath:
      case SimScenario.stall16kb:
      case SimScenario.offlineFlap:
      case SimScenario.coreCrash:
      case SimScenario.rollbackApplying:
        _subscription = normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-primary',
            title: 'Gungnir Primary',
            uploadBytes: Int64(536870912),
            downloadBytes: Int64(2147483648),
            totalBytes: Int64(10737418240),
            expireUnix: Int64(1798200000),
            serverNowUnix: Int64(1795608000),
            usagePercent: 25,
            profileWebPageUrl: 'https://panel.example.invalid/profile',
            supportUrl: 'https://panel.example.invalid/support',
            updateIntervalHours: 12,
            lastUpdatedUnix: Int64(1795608000),
            hwid: _defaultHwid(),
          ),
        );
        _servers = _defaultServers('sub-primary');
        break;
    }
    _subscriptions = _subscription.id.isEmpty
        ? <pb.SubscriptionInfo>[]
        : <pb.SubscriptionInfo>[_subscription];
    _subscriptionUrls.clear();
    _manualUris.clear();
    _pendingAutoSwitch = null;
    _lastAutoSwitch = null;
    _quarantinedNodesCount = 0;
    _syncWatchdogStatus();
  }

  /// Replaces the simulator subscription (useful for `<24h` / `total=0` tests).
  void setSubscriptionForTest(pb.SubscriptionInfo sub) {
    _subscription = normalizeSubscriptionInfo(sub);
    _subscriptions = _subscription.id.isEmpty
        ? <pb.SubscriptionInfo>[]
        : <pb.SubscriptionInfo>[_subscription];
    _emitEvent(
      pb.EngineEvent(
        userInfo: pb.UserInfoEvent(subscription: _subscription.deepCopy()),
      ),
    );
  }

  /// Simulates an event buffer overflow (`EventGap`) and triggers a resync snapshot.
  Future<void> simulateEventGap({int droppedCount = 8}) async {
    final int expected = _seq + 1;
    final int actual = expected + droppedCount;
    _seq = actual - 1;
    _emitEvent(
      pb.EngineEvent(
        gap: pb.EventGap(
          expectedSeq: Int64(expected),
          actualSeq: Int64(actual),
          droppedCount: Int64(droppedCount),
        ),
      ),
    );
    final pb.GetSnapshotResponse snap = await getSnapshot();
    if (!_resyncController.isClosed) {
      _resyncController.add(snap);
    }
  }

  static pb.HwidInfo _defaultHwid() {
    return pb.HwidInfo(
      maskedHwid: 'WIN-9a8b****EF90',
      deviceModel: 'Desktop',
      deviceOs: 'Windows 11',
      hwidActive: true,
      hwidLimit: 5,
      lastHttpStatus: 200,
    );
  }

  static List<pb.ServerSummary> _defaultServers(String subId) {
    return <pb.ServerSummary>[
      pb.ServerSummary(
        entryId: 'entry-de-01',
        subscriptionId: subId,
        remarks: 'DE Frankfurt #1',
        description: 'Low-latency Wire/Reality',
        countryCode: 'DE',
        serverClass: pb.ServerClass.SERVER_CLASS_POOL,
        isFavorite: true,
        isLastUsed: true,
        latencyMs: 42,
        exitIp: '198.51.100.10',
        geoCountryCode: 'DE',
        nodeCount: 3,
        activeOutboundTag: 'proxy-de-1',
      ),
      pb.ServerSummary(
        entryId: 'entry-fi-02',
        subscriptionId: subId,
        remarks: 'FI Helsinki #2',
        description: 'Nordic fallback',
        countryCode: 'FI',
        serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
        latencyMs: 58,
        exitIp: '198.51.100.20',
        geoCountryCode: 'FI',
        nodeCount: 1,
        activeOutboundTag: 'proxy-fi-1',
      ),
      pb.ServerSummary(
        entryId: 'entry-nl-03',
        subscriptionId: subId,
        remarks: 'NL Amsterdam #3',
        description: 'High throughput',
        countryCode: 'NL',
        serverClass: pb.ServerClass.SERVER_CLASS_POOL,
        latencyMs: 64,
        exitIp: '198.51.100.30',
        geoCountryCode: 'NL',
        nodeCount: 2,
        activeOutboundTag: 'proxy-nl-1',
      ),
    ];
  }

  void _applySettings(pb.Settings settings) {
    if (settings.transportMode == pb.TransportMode.TRANSPORT_MODE_UNSPECIFIED) {
      settings.transportMode = pb.TransportMode.TRANSPORT_MODE_TUN;
    }
    _settings = settings;
    _updateProxyAddress();
  }

  void _updateProxyAddress() {
    final bool connected =
        _status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
            _status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED;
    if (connected &&
        _status.mode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET &&
        _settings.transportMode == pb.TransportMode.TRANSPORT_MODE_SYSTEM_PROXY) {
      _status.systemProxyAddress = '127.0.0.1:18080';
    } else {
      _status.clearSystemProxyAddress();
    }
  }

  static pb.Settings _defaultSettings() {
    return pb.Settings(
      defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
      transportMode: pb.TransportMode.TRANSPORT_MODE_TUN,
      minimizeToTray: true,
      globalHotkey: 'Ctrl+Alt+V',
      watchdogProfile: pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_AUTO,
      ipv6Policy: pb.Ipv6Policy.IPV6_POLICY_BLOCK,
      autoUpdateIntervalHours: 12,
      mtu: 1420,
      rules: pb.RulesConfig(
        mode: pb.RulesMode.RULES_MODE_USE_PROVIDER,
        appPolicy: pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
        directRuPresetEnabled: true,
      ),
    );
  }

  void _emitEvent(pb.EngineEvent event) {
    if (_disposed || _eventsController.isClosed) {
      return;
    }
    _seq++;
    event.seq = Int64(_seq);
    if (event.timestampUnixMs == Int64.ZERO) {
      event.timestampUnixMs = Int64(DateTime.now().millisecondsSinceEpoch);
    }
    _eventsController.add(event);
  }

  void _transition(
    pb.ConnectionState target, {
    required String transitionId,
    pb.ReasonCode reason = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    String detail = '',
    String? exitIp,
    String? exitCountry,
    String? previousExitIp,
    int? latencyMs,
    int? probeCompleted,
    int? probeTotal,
    String? outboundTag,
  }) {
    final pb.ConnectionState prev = _status.state;
    final String prevEntryId = _status.activeEntryId;
    final String prevOutboundTag = _status.activeOutboundTag;
    _status.state = target;
    _updateProxyAddress();
    _status.reasonCode = reason;
    if (detail.isNotEmpty) {
      _status.detail = detail;
    }
    if (exitIp != null) {
      _status.exitIp = exitIp;
    }
    if (exitCountry != null) {
      _status.exitCountryCode = exitCountry;
    }
    if (previousExitIp != null) {
      _status.previousExitIp = previousExitIp;
    }
    if (latencyMs != null) {
      _status.activeLatencyMs = latencyMs;
    }
    if (probeCompleted != null) {
      _status.probeCompleted = probeCompleted;
    }
    if (probeTotal != null) {
      _status.probeTotal = probeTotal;
    }
    if (outboundTag != null) {
      _status.activeOutboundTag = outboundTag;
    }
    if (target == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED &&
        _status.connectedSinceUnix == Int64.ZERO) {
      _status.connectedSinceUnix =
          Int64(DateTime.now().millisecondsSinceEpoch ~/ 1000);
    } else if (target == pb.ConnectionState.CONNECTION_STATE_IDLE) {
      _status.connectedSinceUnix = Int64.ZERO;
      _status.probeCompleted = 0;
      _status.probeTotal = 0;
      _pendingAutoSwitch = null;
      _lastAutoSwitch = null;
      _quarantinedNodesCount = 0;
    }

    if (target == pb.ConnectionState.CONNECTION_STATE_DEGRADED) {
      _quarantinedNodesCount = 1;
    } else if (target == pb.ConnectionState.CONNECTION_STATE_SWITCHING) {
      if (transitionId == 'TR-07') {
        _pendingAutoSwitch = pb.WatchdogAutoSwitch(
          kind: pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_NODE,
          fromEntryId: prevEntryId,
          toEntryId: _status.activeEntryId,
          fromNodeTag: prevOutboundTag,
          toNodeTag: _status.activeOutboundTag,
          reasonCode: reason,
        );
      } else {
        _pendingAutoSwitch = null;
      }
    } else if (target == pb.ConnectionState.CONNECTION_STATE_FAILOVER) {
      _pendingAutoSwitch = pb.WatchdogAutoSwitch(
        kind: pb.WatchdogAutoSwitchKind.WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
        fromEntryId: prevEntryId,
        toEntryId: _status.activeEntryId,
        fromNodeTag: prevOutboundTag,
        toNodeTag: _status.activeOutboundTag,
        reasonCode: reason,
      );
    } else if (target == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
        target == pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
        target == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        target == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      _pendingAutoSwitch = null;
    } else if (target ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED &&
        _pendingAutoSwitch != null) {
      _pendingAutoSwitch!
        ..toEntryId = _status.activeEntryId
        ..toNodeTag = _status.activeOutboundTag
        ..switchedAtUnixMs = Int64(DateTime.now().millisecondsSinceEpoch);
      _lastAutoSwitch = _pendingAutoSwitch!.deepCopy();
      _pendingAutoSwitch = null;
    }
    _syncWatchdogStatus();

    _timelineSeq++;
    final pb.TimelineEntry tl = pb.TimelineEntry(
      id: Int64(_timelineSeq),
      timestampUnixMs: Int64(DateTime.now().millisecondsSinceEpoch),
      fromState: prev,
      toState: target,
      reasonCode: reason,
      transitionId: transitionId,
      summary: detail,
    );
    _timeline.insert(0, tl);
    if (_timeline.length > 256) {
      _timeline.removeRange(256, _timeline.length);
    }

    _emitEvent(
      pb.EngineEvent(
        stateChanged: pb.StateChangedEvent(
          previousState: prev,
          currentState: target,
          reasonCode: reason,
          transitionId: transitionId,
          status: _status.deepCopy(),
        ),
      ),
    );
    _emitEvent(
      pb.EngineEvent(
        timelineEvent: pb.TimelineEvent(entry: tl.deepCopy()),
      ),
    );
  }

  pb.ZapretWatchdogStatus? _buildZapretWatchdogStatus(bool active) {
    if (_status.mode != pb.ConnectionMode.CONNECTION_MODE_ZAPRET &&
        _status.mode != pb.ConnectionMode.CONNECTION_MODE_HYBRID) {
      return null;
    }
    final int nowMs = DateTime.now().millisecondsSinceEpoch;
    final List<pb.ZapretReserveStrategy> reserves = <pb.ZapretReserveStrategy>[];
    bool hadExpired = false;
    for (final pb.ZapretReserveStrategy r in _zapretReserves) {
      if (r.expiresAtUnixMs > Int64.ZERO && nowMs >= r.expiresAtUnixMs.toInt()) {
        hadExpired = true;
        continue;
      }
      reserves.add(r.deepCopy());
    }
    final int expiresAtMs = reserves.isNotEmpty
        ? reserves.first.expiresAtUnixMs.toInt()
        : (_zapretReserveUpdatedMs > 0
            ? _zapretReserveUpdatedMs + _zapretReserveTtlMs
            : 0);

    pb.ZapretReserveUnavailableReason unavailReason =
        pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED;
    if (reserves.isEmpty) {
      if (!active) {
        unavailReason = pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE;
      } else if (_zapretManualMode) {
        unavailReason = pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE;
      } else if (hadExpired) {
        unavailReason = pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED;
      } else if (_zapretReserveReason !=
          pb.ZapretReserveUnavailableReason
              .ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED) {
        unavailReason = _zapretReserveReason;
      } else {
        unavailReason = pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY;
      }
    }

    final List<pb.ZapretQuarantinedStrategy> quars =
        <pb.ZapretQuarantinedStrategy>[];
    for (final pb.ZapretQuarantinedStrategy q in _zapretQuarantined) {
      if (q.untilUnixMs.toInt() > nowMs) {
        quars.add(q.deepCopy());
      }
    }

    final int intervalMs = _settings.watchdogProfile ==
            pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO
        ? 120000
        : 45000;

    return pb.ZapretWatchdogStatus(
      active: active,
      activeStrategyId: _zapret.activeStrategyId,
      manualMode: _zapretManualMode,
      reserves: reserves,
      reserveTtlMs: Int64(_zapretReserveTtlMs),
      reserveUpdatedAtUnixMs: Int64(_zapretReserveUpdatedMs),
      reserveExpiresAtUnixMs: Int64(expiresAtMs),
      reserveUnavailableReason: unavailReason,
      lastHealthCheckUnixMs: Int64(_zapretLastHealthMs),
      lastHealthCheckPassed: _zapretLastHealthPassed,
      lastAutoProbeAtUnixMs: Int64(_zapretLastAutoProbeMs),
      nextHealthCheckUnixMs: active ? Int64(nowMs + intervalMs) : Int64.ZERO,
      quarantinedCount: quars.length,
      quarantined: quars,
      lastSwitch: _zapretLastSwitch?.deepCopy(),
      history: _zapretHistory.map((pb.ZapretSwitchRecord e) => e.deepCopy()),
      lastReason: _zapretLastReason,
    );
  }

  void _appendZapretHistory(
    pb.ZapretWatchdogEventKind kind,
    String fromId,
    String toId,
    String reason, {
    int latencyMs = 0,
  }) {
    final pb.ZapretSwitchRecord rec = pb.ZapretSwitchRecord(
      timestampUnixMs: Int64(DateTime.now().millisecondsSinceEpoch),
      kind: kind,
      fromStrategyId: fromId,
      toStrategyId: toId,
      reason: reason,
      latencyMs: Int64(latencyMs),
    );
    _zapretHistory.add(rec);
    if (_zapretHistory.length > 16) {
      _zapretHistory.removeRange(0, _zapretHistory.length - 16);
    }
    if (reason.isNotEmpty) {
      _zapretLastReason = reason;
    }
    if (kind ==
            pb.ZapretWatchdogEventKind
                .ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED ||
        kind ==
            pb.ZapretWatchdogEventKind
                .ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED ||
        kind ==
            pb.ZapretWatchdogEventKind
                .ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED) {
      _zapretLastSwitch = rec.deepCopy();
    }
  }

  void _commitSimZapretAutoProbe(List<(String, String)> steps) {
    if (steps.isEmpty) {
      return;
    }
    final int nowMs = DateTime.now().millisecondsSinceEpoch;
    final int expiresMs = nowMs + _zapretReserveTtlMs;
    final String prevStrat = _zapret.activeStrategyId;
    final String bestId = steps.first.$1;
    _zapret.activeStrategyId = bestId;
    _zapretManualMode = false;
    _zapretQuarantined = <pb.ZapretQuarantinedStrategy>[];
    _zapretLastAutoProbeMs = nowMs;
    _zapretLastHealthMs = nowMs;
    _zapretLastHealthPassed = true;
    _zapretReserveUpdatedMs = nowMs;

    final List<pb.ZapretReserveStrategy> reserves = <pb.ZapretReserveStrategy>[];
    for (int i = 1; i < steps.length; i++) {
      final String id = steps[i].$1;
      if (id == bestId) {
        continue;
      }
      reserves.add(
        pb.ZapretReserveStrategy(
          strategyId: id,
          score: 90 - (i - 1) * 5,
          latencyMs: Int64(20 + (i - 1) * 5),
          verifiedAtUnixMs: Int64(nowMs),
          expiresAtUnixMs: Int64(expiresMs),
        ),
      );
      if (reserves.length >= 3) {
        break;
      }
    }
    _zapretReserves = reserves;
    _zapretReserveReason = reserves.isNotEmpty
        ? pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED
        : pb.ZapretReserveUnavailableReason
            .ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY;
    _appendZapretHistory(
      pb.ZapretWatchdogEventKind
          .ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
      prevStrat,
      bestId,
      'auto_probe_selected',
      latencyMs: 15,
    );
    _syncWatchdogStatus();
  }

  void _syncWatchdogStatus() {
    final pb.ConnectionState s = _status.state;
    final bool active =
        s == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
            s == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
            s == pb.ConnectionState.CONNECTION_STATE_DEGRADED ||
            s == pb.ConnectionState.CONNECTION_STATE_APPLYING ||
            s == pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
            s == pb.ConnectionState.CONNECTION_STATE_VERIFYING ||
            s == pb.ConnectionState.CONNECTION_STATE_SWITCHING;
    final pb.ZapretWatchdogStatus? zapretWd =
        _buildZapretWatchdogStatus(active);

    if (_status.mode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET) {
      _status.watchdog = pb.WatchdogStatus(
        standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
        zapret: zapretWd,
      );
      return;
    }
    if (!active) {
      _status.watchdog = pb.WatchdogStatus(
        standbyUnavailableReason: pb.WatchdogStandbyUnavailableReason
            .WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
        zapret: zapretWd,
      );
      return;
    }
    final pb.WatchdogPowerProfile effProfile = _settings.watchdogProfile ==
            pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO
        ? pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO
        : pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_NORMAL;
    final pb.WatchdogStatus wd = pb.WatchdogStatus(
      active: true,
      currentNodeTag: _status.activeOutboundTag,
      effectiveProfile: effProfile,
      thresholdsSource:
          pb.WatchdogThresholdsSource.WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
      quarantinedNodesCount: _quarantinedNodesCount,
      zapret: zapretWd,
    );
    if (_lastAutoSwitch != null) {
      wd.lastAutoSwitch = _lastAutoSwitch!.deepCopy();
    }
    pb.ServerSummary? activeSrv;
    for (final pb.ServerSummary srv in _servers) {
      if (srv.entryId == _status.activeEntryId) {
        activeSrv = srv;
        break;
      }
    }
    if (activeSrv == null ||
        activeSrv.serverClass != pb.ServerClass.SERVER_CLASS_POOL ||
        activeSrv.nodeCount <= 1) {
      wd.standbyUnavailableReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL;
    } else if (s == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED &&
        _quarantinedNodesCount == 0) {
      final int ttlMs =
          effProfile == pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO
              ? 45000
              : 30000;
      final int nowMs = DateTime.now().millisecondsSinceEpoch;
      final String standbyTag =
          _status.activeOutboundTag == 'proxy-de-2' ? 'proxy-de-3' : 'proxy-de-2';
      wd
        ..standbyNodeTag = standbyTag
        ..standbyTtlMs = Int64(ttlMs)
        ..standbyUpdatedAtUnixMs = Int64(nowMs)
        ..standbyExpiresAtUnixMs = Int64(nowMs + ttlMs);
    } else if (_quarantinedNodesCount > 0 && activeSrv.nodeCount <= 2) {
      wd.standbyUnavailableReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED;
    } else {
      wd.standbyUnavailableReason = pb.WatchdogStandbyUnavailableReason
          .WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY;
    }
    _status.watchdog = wd;
  }

  Future<void> _pause() async {
    if (stepDelay > Duration.zero) {
      await Future<void>.delayed(stepDelay);
    } else {
      await Future<void>.microtask(() {});
    }
  }

  @override
  Future<pb.HelloResponse> hello(pb.HelloRequest request) async {
    final bool compatible = request.protocolVersion == 0 ||
        request.protocolVersion == kIpcProtocolVersion;
    return pb.HelloResponse(
      protocolVersion: kIpcProtocolVersion,
      compatible: compatible,
      engineVersion: '$kAppVersion-sim',
      xrayVersion: '26.11.9-sim',
      libxrayVersion: 'v26.11.9',
      features: const <String>[
        'protobuf-v3',
        'events-seq-gap',
        'prewarm-cache',
        'hwid-404',
        'rollback-15s',
      ],
    );
  }

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    return pb.GetSnapshotResponse(
      currentSeq: Int64(_seq),
      status: _status.deepCopy(),
      subscription: _subscription.deepCopy(),
      subscriptions: _subscriptions
          .map((pb.SubscriptionInfo sub) =>
              sub.deepCopy()..isActive = sub.id == _subscription.id)
          .toList(),
      activeSubscriptionId: _subscription.id,
      servers: includeServers
          ? _servers.map((pb.ServerSummary s) => s.deepCopy()).toList()
          : const <pb.ServerSummary>[],
      settings: _settings.deepCopy(),
      zapret: _zapret.deepCopy(),
      recentTimeline: includeTimeline
          ? _timeline
              .take(50)
              .map((pb.TimelineEntry e) => e.deepCopy())
              .toList()
          : const <pb.TimelineEntry>[],
    );
  }

  @override
  Future<pb.ConnectResponse> connect(pb.ConnectRequest request) async {
    if (_status.state == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        _status.state == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message:
            'must call ResetError before Connect from ${_status.state.name}',
      );
    }
    if (_status.state != pb.ConnectionState.CONNECTION_STATE_IDLE) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'cannot Connect from ${_status.state.name}',
      );
    }

    if (request.mode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
      _status.mode = request.mode;
    }
    if (request.entryId.trim().isNotEmpty) {
      _status.activeEntryId = request.entryId.trim();
    }
    if (request.targetTag.trim().isNotEmpty) {
      _status.activeOutboundTag = request.targetTag.trim();
    }

    final int gen = ++_connectGen;
    switch (_scenario) {
      case SimScenario.hwidLimit:
        _transition(
          pb.ConnectionState.CONNECTION_STATE_ATTENTION,
          transitionId: 'TR-20',
          reason: pb.ReasonCode.REASON_CODE_HWID_LIMIT,
          detail: 'Device limit reached on panel',
        );
        return pb.ConnectResponse(status: _status.deepCopy());

      case SimScenario.stubSubscription:
        _transition(
          pb.ConnectionState.CONNECTION_STATE_ATTENTION,
          transitionId: 'TR-20',
          reason: pb.ReasonCode.REASON_CODE_SUB_STUB,
          detail: 'Subscription contains only stub entries',
        );
        return pb.ConnectResponse(status: _status.deepCopy());

      case SimScenario.expired:
        _transition(
          pb.ConnectionState.CONNECTION_STATE_ATTENTION,
          transitionId: 'TR-20',
          reason: pb.ReasonCode.REASON_CODE_SUB_EXPIRED,
          detail: 'Subscription expired per HTTP Date header',
        );
        return pb.ConnectResponse(status: _status.deepCopy());

      case SimScenario.coreCrash:
        _transition(
          pb.ConnectionState.CONNECTION_STATE_STARTING,
          transitionId: 'TR-01',
          detail: 'Attempting core launch',
        );
        unawaited(_replayCoreCrash(gen));
        return pb.ConnectResponse(status: _status.deepCopy());

      case SimScenario.happyPath:
      case SimScenario.quota90:
      case SimScenario.stall16kb:
      case SimScenario.offlineFlap:
      case SimScenario.rollbackApplying:
        _transition(
          pb.ConnectionState.CONNECTION_STATE_PROBING,
          transitionId: 'TR-02',
          probeCompleted: 1,
          probeTotal: _servers.length,
          detail: 'Probing ${_servers.length} servers',
        );
        unawaited(_replayHappyOrRecovery(gen));
        return pb.ConnectResponse(status: _status.deepCopy());
    }
  }

  Future<void> _replayCoreCrash(int gen) async {
    await _pause();
    if (_disposed || gen != _connectGen) {
      return;
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_FAULT,
      transitionId: 'TR-21',
      reason: pb.ReasonCode.REASON_CODE_CORE_CRASH,
      detail: 'xray.exe exited 3 times consecutively',
    );
  }

  Future<void> _replayHappyOrRecovery(int gen) async {
    await _pause();
    if (_disposed || gen != _connectGen) {
      return;
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_STARTING,
      transitionId: 'TR-03',
      probeCompleted: _servers.length,
      probeTotal: _servers.length,
      latencyMs: 42,
      detail: 'Starting tunnel',
    );

    await _pause();
    if (_disposed || gen != _connectGen) {
      return;
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
      transitionId: 'TR-04',
      detail: 'Running Phase 2 verification via probe-inbound',
    );

    await _pause();
    if (_disposed || gen != _connectGen) {
      return;
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
      transitionId: 'TR-05',
      exitIp: '198.51.100.10',
      exitCountry: 'DE',
      latencyMs: 42,
      detail: 'Tunnel verified',
    );
    _emitEvent(
      pb.EngineEvent(
        speed: pb.SpeedEvent(
          vpnDownBps: Int64(12500000),
          vpnUpBps: Int64(3200000),
          directDownBps: Int64(850000),
          directUpBps: Int64(120000),
          vpnTotalRxBytes: Int64(65536),
          vpnTotalTxBytes: Int64(16384),
        ),
      ),
    );

    if (_scenario == SimScenario.stall16kb) {
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_DEGRADED,
        transitionId: 'TR-06',
        reason: pb.ReasonCode.REASON_CODE_NODE_STALL_16KB,
        detail: 'Detected 16 KiB stall on proxy-de-1',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_SWITCHING,
        transitionId: 'TR-07',
        reason: pb.ReasonCode.REASON_CODE_NODE_STALL_16KB,
        previousExitIp: '198.51.100.10',
        outboundTag: 'proxy-de-2',
        detail: 'Switching to proxy-de-2',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED,
        transitionId: 'TR-08',
        detail: 'Verifying switched node proxy-de-2',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        transitionId: 'TR-05',
        exitIp: '198.51.100.11',
        exitCountry: 'DE',
        previousExitIp: '198.51.100.10',
        latencyMs: 49,
        detail: 'Recovered after 16 KiB stall',
      );
    } else if (_scenario == SimScenario.offlineFlap) {
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_OFFLINE,
        transitionId: 'TR-16',
        reason: pb.ReasonCode.REASON_CODE_NET_DOWN,
        detail: 'Network lost for 3s',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_SWITCHING,
        transitionId: 'TR-18',
        detail: 'Network restored, clearing OverrideBalancerTarget',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_VERIFYING,
        transitionId: 'TR-19',
        detail: 'Verifying tunnel after network change',
      );
      await _pause();
      if (_disposed || gen != _connectGen) {
        return;
      }
      _transition(
        pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
        transitionId: 'TR-05',
        exitIp: '198.51.100.10',
        exitCountry: 'DE',
        latencyMs: 38,
        detail: 'Recovered after network flap',
      );
    }
  }

  @override
  Future<pb.DisconnectResponse> disconnect() async {
    _connectGen++;
    if (_status.state == pb.ConnectionState.CONNECTION_STATE_IDLE ||
        _status.state == pb.ConnectionState.CONNECTION_STATE_STOPPING) {
      return pb.DisconnectResponse(status: _status.deepCopy());
    }
    if (_status.state == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        _status.state == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      _transition(
        pb.ConnectionState.CONNECTION_STATE_IDLE,
        transitionId: 'TR-24',
        detail: 'Disconnect cleared terminal state',
      );
      return pb.DisconnectResponse(status: _status.deepCopy());
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_STOPPING,
      transitionId: 'TR-22',
      detail: 'Stopping core',
    );
    _transition(
      pb.ConnectionState.CONNECTION_STATE_IDLE,
      transitionId: 'TR-23',
      detail: 'Disconnected',
    );
    return pb.DisconnectResponse(status: _status.deepCopy());
  }

  @override
  Future<pb.ResetErrorResponse> resetError() async {
    _connectGen++;
    if (_status.state == pb.ConnectionState.CONNECTION_STATE_IDLE) {
      return pb.ResetErrorResponse(status: _status.deepCopy());
    }
    if (_status.state != pb.ConnectionState.CONNECTION_STATE_ATTENTION &&
        _status.state != pb.ConnectionState.CONNECTION_STATE_FAULT) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'cannot ResetError from ${_status.state.name}',
      );
    }
    _transition(
      pb.ConnectionState.CONNECTION_STATE_IDLE,
      transitionId: 'TR-24',
      detail: 'Cleared error state',
    );
    return pb.ResetErrorResponse(status: _status.deepCopy());
  }

  @override
  Future<pb.SubscribeEventsResponse> subscribeEvents(
      {Int64? lastSeenSeq}) async {
    final int seen = lastSeenSeq?.toInt() ?? 0;
    return pb.SubscribeEventsResponse(
      currentSeq: Int64(_seq),
      snapshotRequired: seen > 0 && seen != _seq,
    );
  }

  @override
  Future<pb.AddSubscriptionResponse> addSubscription(
    pb.AddSubscriptionRequest request,
  ) async {
    if (request.url.trim().isEmpty) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'subscription url is required',
        reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );
    }
    final String id =
        'sub-sim-${request.url.hashCode.toUnsigned(32).toRadixString(16)}';
    final pb.SubscriptionInfo? existing =
        _subscriptions.where((pb.SubscriptionInfo s) => s.id == id).firstOrNull;
    _subscription = existing ?? (_subscription.deepCopy()..id = id);
    if (request.titleOverride.trim().isNotEmpty) {
      _subscription.title = request.titleOverride.trim();
    } else if (_subscription.title.isEmpty) {
      _subscription.title = request.url;
    }
    if (existing == null) _subscriptions.add(_subscription);
    _subscriptionUrls[id] = request.url;
    _subscription.lastUpdatedUnix =
        Int64(DateTime.now().millisecondsSinceEpoch ~/ 1000);
    _subscription = normalizeSubscriptionInfo(_subscription);
    _subscriptions = _subscriptions
        .map((pb.SubscriptionInfo s) => s.id == id ? _subscription : s)
        .toList();
    _emitEvent(
      pb.EngineEvent(
        userInfo: pb.UserInfoEvent(subscription: _subscription.deepCopy()),
      ),
    );
    return pb.AddSubscriptionResponse(
      subscription: _subscription.deepCopy(),
      servers: _servers.map((pb.ServerSummary s) => s.deepCopy()).toList(),
      reasonCode: _status.reasonCode,
    );
  }

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    if (request.subscriptionId.isNotEmpty) {
      final pb.SubscriptionInfo? target = _subscriptions
          .where((pb.SubscriptionInfo s) => s.id == request.subscriptionId)
          .firstOrNull;
      if (target == null) {
        throw const EngineRpcException(
            code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
            message: 'subscription not found');
      }
      _subscription = target;
    }
    _subscription.lastUpdatedUnix =
        Int64(DateTime.now().millisecondsSinceEpoch ~/ 1000);
    _subscription = normalizeSubscriptionInfo(_subscription);
    _emitEvent(
      pb.EngineEvent(
        userInfo: pb.UserInfoEvent(subscription: _subscription.deepCopy()),
      ),
    );
    return pb.RefreshSubscriptionResponse(
      subscription: _subscription.deepCopy(),
      servers: _servers.map((pb.ServerSummary s) => s.deepCopy()).toList(),
      reasonCode: _status.reasonCode,
    );
  }

  @override
  Future<pb.DeleteSubscriptionResponse> deleteSubscription(
    String subscriptionId,
  ) async {
    if (subscriptionId.trim().isEmpty) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'subscription_id is required',
      );
    }
    if (!_subscriptions
        .any((pb.SubscriptionInfo s) => s.id == subscriptionId.trim())) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
        message: 'subscription not found: $subscriptionId',
      );
    }
    _subscriptions
        .removeWhere((pb.SubscriptionInfo s) => s.id == subscriptionId);
    _subscriptionUrls.remove(subscriptionId);
    _servers.removeWhere(
        (pb.ServerSummary s) => s.subscriptionId == subscriptionId);
    if (_subscription.id == subscriptionId) {
      _subscription =
          _subscriptions.isEmpty ? pb.SubscriptionInfo() : _subscriptions.first;
    }
    return pb.DeleteSubscriptionResponse(deleted: true);
  }

  @override
  Future<pb.SetActiveSubscriptionResponse> setActiveSubscription(
      String subscriptionId) async {
    final pb.SubscriptionInfo? target = _subscriptions
        .where((pb.SubscriptionInfo s) => s.id == subscriptionId)
        .firstOrNull;
    if (target == null) {
      throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
          message: 'subscription not found');
    }
    _subscription = target;
    return pb.SetActiveSubscriptionResponse(
        activeSubscriptionId: subscriptionId);
  }

  @override
  Future<pb.AddManualServerResponse> addManualServer(String uri,
      {String name = ''}) async {
    final Uri? parsed = Uri.tryParse(uri);
    final bool validUuid = parsed != null &&
        RegExp(r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$')
            .hasMatch(parsed.userInfo);
    if (parsed == null ||
        parsed.scheme != 'vless' ||
        !validUuid ||
        parsed.host.isEmpty ||
        parsed.port < 1 ||
        parsed.port > 65535 ||
        !<String>{'none', 'tls', 'reality'}
            .contains(parsed.queryParameters['security'] ?? 'none') ||
        (parsed.queryParameters['security'] == 'reality' &&
            (parsed.queryParameters['pbk'] ?? '').isEmpty) ||
        !<String>{'tcp', 'raw', 'ws', 'grpc', 'xhttp'}
            .contains(parsed.queryParameters['type'] ?? 'tcp')) {
      throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'Неверная ссылка vless://');
    }
    final String id =
        'manual-sim-${uri.hashCode.toUnsigned(32).toRadixString(16)}';
    final pb.ServerSummary server = pb.ServerSummary(
        entryId: id,
        subscriptionId: 'manual',
        remarks: name.trim().isNotEmpty
            ? name.trim()
            : (parsed.fragment.isNotEmpty ? parsed.fragment : parsed.host),
        serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
        nodeCount: 1,
        activeOutboundTag: 'proxy',
        isManual: true);
    _servers.removeWhere((pb.ServerSummary s) => s.entryId == id);
    _servers.add(server);
    _manualUris[id] = uri;
    return pb.AddManualServerResponse(server: server.deepCopy());
  }

  @override
  Future<pb.DeleteManualServerResponse> deleteManualServer(
      String serverId) async {
    if (!_manualUris.containsKey(serverId)) {
      throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
          message: 'manual server not found');
    }
    _manualUris.remove(serverId);
    _servers.removeWhere((pb.ServerSummary s) => s.entryId == serverId);
    if (_status.activeEntryId == serverId) _status.activeEntryId = '';
    return pb.DeleteManualServerResponse(deleted: true);
  }

  @override
  Future<pb.ExportSettingsBackupResponse> exportSettingsBackup(
      {bool includeSecrets = false}) async {
    final Map<String, Object?> data = <String, Object?>{
      'schema_version': 1,
      'settings': _settings.toProto3Json(),
      'favorites': _servers
          .where((pb.ServerSummary s) => s.isFavorite)
          .map((pb.ServerSummary s) => s.entryId)
          .toList(),
      'zapret': <String, Object?>{
        'strategy_id': _zapret.activeStrategyId,
        'game_filter_mode': _zapret.gameFilterMode.value,
        'ipset_mode': _zapret.ipsetMode.value,
      }
    };
    if (includeSecrets) {
      data['subscriptions'] = _subscriptionUrls.entries
          .map((MapEntry<String, String> e) => <String, String>{
                'title': _subscriptions
                    .firstWhere((pb.SubscriptionInfo s) => s.id == e.key)
                    .title,
                'url': e.value
              })
          .toList();
      data['manual_servers'] = _manualUris.entries
          .map((MapEntry<String, String> e) => <String, String>{
                'name': _servers
                    .firstWhere((pb.ServerSummary s) => s.entryId == e.key)
                    .remarks,
                'uri': e.value
              })
          .toList();
    }
    return pb.ExportSettingsBackupResponse(
        payload: utf8.encode(jsonEncode(data)));
  }

  @override
  Future<pb.ImportSettingsBackupResponse> importSettingsBackup(
      List<int> payload) async {
    if (payload.length >= 256 * 1024) {
      throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'Backup too large');
    }
    try {
      final Object? decoded = jsonDecode(utf8.decode(payload));
      if (decoded is! Map<String, dynamic> ||
          decoded['schema_version'] != 1 ||
          decoded['settings'] is! Map ||
          decoded['favorites'] is! List ||
          decoded['zapret'] is! Map) {
        throw const FormatException();
      }
      final pb.Settings restoredSettings = pb.Settings()
        ..mergeFromProto3Json(decoded['settings']);
      final List<dynamic> subscriptions = decoded['subscriptions'] is List
          ? decoded['subscriptions'] as List<dynamic>
          : <dynamic>[];
      final List<dynamic> manuals = decoded['manual_servers'] is List
          ? decoded['manual_servers'] as List<dynamic>
          : <dynamic>[];
      for (final dynamic item in subscriptions) {
        if (item is! Map ||
            item['url'] is! String ||
            !Uri.parse(item['url'] as String).hasAuthority) {
          throw const FormatException();
        }
      }
      for (final dynamic item in manuals) {
        if (item is! Map ||
            item['uri'] is! String ||
            Uri.tryParse(item['uri'] as String)?.scheme != 'vless') {
          throw const FormatException();
        }
      }
      _applySettings(restoredSettings);
      for (final dynamic item in subscriptions) {
        await addSubscription(pb.AddSubscriptionRequest(
            url: item['url'] as String,
            titleOverride:
                item['title'] is String ? item['title'] as String : ''));
      }
      for (final dynamic item in manuals) {
        await addManualServer(item['uri'] as String,
            name: item['name'] is String ? item['name'] as String : '');
      }
      final Set<String> favorites =
          (decoded['favorites'] as List<dynamic>).whereType<String>().toSet();
      for (final pb.ServerSummary server in _servers) {
        server.isFavorite = favorites.contains(server.entryId);
      }
      final Map<dynamic, dynamic> zapret =
          decoded['zapret'] as Map<dynamic, dynamic>;
      if (zapret['strategy_id'] is String) {
        _zapret.activeStrategyId = zapret['strategy_id'] as String;
      }
      return pb.ImportSettingsBackupResponse(
          subscriptionsImported: subscriptions.length,
          manualServersImported: manuals.length);
    } catch (_) {
      throw const EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'Invalid backup JSON');
    }
  }

  @override
  Future<pb.ListServersResponse> listServers(
      pb.ListServersRequest request) async {
    final String subFilter = request.subscriptionId.trim();
    final String query = request.query.trim().toLowerCase();
    String lastGoodId = '';
    final List<pb.ServerSummary> filtered = <pb.ServerSummary>[];

    for (final pb.ServerSummary srv in _servers) {
      if (srv.isLastUsed && lastGoodId.isEmpty) {
        lastGoodId = srv.entryId;
      }
      if (subFilter.isNotEmpty && srv.subscriptionId != subFilter) {
        continue;
      }
      if (request.favoritesOnly && !srv.isFavorite) {
        continue;
      }
      if (query.isNotEmpty) {
        final String hay =
            '${srv.remarks} ${srv.description} ${srv.countryCode}'
                .toLowerCase();
        if (!hay.contains(query)) {
          continue;
        }
      }
      filtered.add(srv.deepCopy());
    }

    return pb.ListServersResponse(
      servers: filtered,
      activeEntryId: _status.activeEntryId,
      lastGoodEntryId: lastGoodId,
    );
  }

  @override
  Future<pb.SelectServerResponse> selectServer(
    pb.SelectServerRequest request,
  ) async {
    final String id = request.entryId.trim();
    if (id.isEmpty) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'entry_id is required',
      );
    }
    pb.ServerSummary? match;
    for (final pb.ServerSummary srv in _servers) {
      if (srv.entryId == id) {
        match = srv;
        break;
      }
    }
    if (match == null) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
        message: 'server not found: $id',
      );
    }
    for (final pb.ServerSummary srv in _servers) {
      srv.isLastUsed = srv.entryId == id;
    }
    _status.activeEntryId = id;
    _status.activeOutboundTag = match.activeOutboundTag;
    if (request.reconnectIfActive && match.exitIp.isNotEmpty) {
      _status.exitIp = match.exitIp;
      _status.exitCountryCode = match.countryCode;
      _status.activeLatencyMs = match.latencyMs;
    }
    return pb.SelectServerResponse(
      activeEntryId: id,
      status: _status.deepCopy(),
    );
  }

  @override
  Future<pb.ToggleFavoriteResponse> toggleFavorite(
    pb.ToggleFavoriteRequest request,
  ) async {
    final String id = request.entryId.trim();
    for (final pb.ServerSummary srv in _servers) {
      if (srv.entryId == id) {
        srv.isFavorite = request.isFavorite;
        return pb.ToggleFavoriteResponse(
          entryId: id,
          isFavorite: srv.isFavorite,
        );
      }
    }
    throw EngineRpcException(
      code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
      message: 'server not found: $id',
    );
  }

  @override
  Future<pb.PingServersResponse> pingServers(
    pb.PingServersRequest request,
  ) async {
    final String opId = 'ping-${++_opCounter}';
    _activePingOpId = opId;
    _pingCancelled = false;

    final List<pb.ServerSummary> targets = <pb.ServerSummary>[];
    if (request.allServers || request.entryIds.isEmpty) {
      for (final pb.ServerSummary srv in _servers) {
        if (srv.serverClass != pb.ServerClass.SERVER_CLASS_STUB) {
          targets.add(srv);
        }
      }
    } else {
      final Set<String> wanted = request.entryIds.toSet();
      for (final pb.ServerSummary srv in _servers) {
        if (wanted.contains(srv.entryId)) {
          targets.add(srv);
        }
      }
    }

    final int total = targets.length;
    unawaited(() async {
      for (int i = 0; i < targets.length; i++) {
        await _pause();
        if (_disposed) {
          return;
        }
        if (_pingCancelled && _activePingOpId == opId) {
          _emitEvent(
            pb.EngineEvent(
              pingProgress: pb.PingProgressEvent(
                operationId: opId,
                completed: i,
                total: total,
                finished: true,
                cancelled: true,
              ),
            ),
          );
          return;
        }
        final pb.ServerSummary srv = targets[i];
        final int lat = srv.latencyMs > 0 ? srv.latencyMs : 45;
        _emitEvent(
          pb.EngineEvent(
            pingProgress: pb.PingProgressEvent(
              operationId: opId,
              entryId: srv.entryId,
              latencyMs: lat,
              success: true,
              completed: i + 1,
              total: total,
              finished: i + 1 == targets.length,
            ),
          ),
        );
      }
    }());

    return pb.PingServersResponse(operationId: opId, total: total);
  }

  @override
  Future<pb.CancelPingResponse> cancelPing(String operationId) async {
    if (_activePingOpId != null &&
        (operationId.isEmpty || operationId == _activePingOpId)) {
      _pingCancelled = true;
      return pb.CancelPingResponse(cancelled: true);
    }
    return pb.CancelPingResponse(cancelled: false);
  }

  @override
  Future<pb.GetSettingsResponse> getSettings() async {
    return pb.GetSettingsResponse(settings: _settings.deepCopy());
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    if (settings.mtu != 0 && (settings.mtu < 576 || settings.mtu > 9000)) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'invalid mtu ${settings.mtu}',
      );
    }
    final pb.Settings prev = _settings.deepCopy();
    final pb.Settings next = settings.deepCopy();
    if (next.mtu == 0) {
      next.mtu = 1420;
    }
    _applySettings(next);

    final bool liveChanged = prev.defaultMode != next.defaultMode ||
        prev.mtu != next.mtu ||
        prev.ipv6Policy != next.ipv6Policy ||
        prev.bootstrapDns != next.bootstrapDns ||
        prev.rules != next.rules;

    final bool isActive = _status.state ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED ||
        _status.state ==
            pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED ||
        _status.state == pb.ConnectionState.CONNECTION_STATE_DEGRADED;

    bool hotApplied = false;
    if (liveChanged && isActive) {
      hotApplied = true;
      _transition(
        pb.ConnectionState.CONNECTION_STATE_APPLYING,
        transitionId: 'TR-12',
        detail: 'Applying live settings change',
      );
      if (_scenario == SimScenario.rollbackApplying) {
        _applySettings(prev);
        _transition(
          pb.ConnectionState.CONNECTION_STATE_VERIFYING,
          transitionId: 'TR-13',
          detail: 'Verifying changed settings',
        );
        _transition(
          pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
          transitionId: 'TR-14',
          reason: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
          detail: '15s verification timed out; rolling back',
        );
        _transition(
          pb.ConnectionState.CONNECTION_STATE_VERIFYING,
          transitionId: 'TR-15',
          reason: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
          detail: 'Restored previous working config',
        );
        _transition(
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-05',
          reason: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
          detail: 'Verified previous working config after rollback',
        );
      } else {
        _transition(
          pb.ConnectionState.CONNECTION_STATE_VERIFYING,
          transitionId: 'TR-13',
          detail: 'Verifying changed settings',
        );
        _transition(
          pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
          transitionId: 'TR-05',
          detail: 'Settings verified',
        );
      }
    }

    if (!liveChanged && prev.watchdogProfile != next.watchdogProfile) {
      _syncWatchdogStatus();
    }

    return pb.SetSettingsResponse(
      settings: _settings.deepCopy(),
      hotApplied: hotApplied,
    );
  }

  @override
  Future<pb.ResetHwidResponse> resetHwid(pb.ResetHwidRequest request) async {
    if (!request.confirmed) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'reset_hwid confirmation required',
      );
    }
    if (_subscription.alwaysHwidEnabled) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_PERMISSION_DENIED,
        message: 'subscription enforces always_hwid_enabled',
        reasonCode: pb.ReasonCode.REASON_CODE_HWID_LIMIT,
      );
    }
    final pb.HwidInfo hwid = _subscription.hwid.deepCopy();
    hwid.maskedHwid = 'WIN-1111****9999';
    hwid.hwidMaxDevicesReached = false;
    _subscription.hwid = hwid;
    return pb.ResetHwidResponse(hwid: hwid.deepCopy());
  }

  @override
  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request) async {
    if (request.domain.trim().isEmpty &&
        request.ip.trim().isEmpty &&
        request.processName.trim().isEmpty &&
        request.protocol.trim().isEmpty &&
        request.port == 0) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'at least one route criterion is required',
      );
    }
    if (_status.mode == pb.ConnectionMode.CONNECTION_MODE_ZAPRET) {
      return pb.TestRouteResponse(
        outboundTag: 'direct',
        matchedRule: 'mode:zapret',
        explanation: 'Zapret mode routes directly without VPN tunnel',
        viaVpn: false,
      );
    }
    final String domain = request.domain.trim().toLowerCase();
    for (final pb.DomainRule dr in _settings.rules.domainRules) {
      final String pat = dr.pattern.trim().toLowerCase();
      if (pat.isNotEmpty && (domain == pat || domain.endsWith('.$pat'))) {
        final bool viaVpn =
            dr.action == pb.DomainRuleAction.DOMAIN_RULE_ACTION_PROXY;
        return pb.TestRouteResponse(
          outboundTag: viaVpn
              ? (_status.activeOutboundTag.isEmpty
                  ? 'proxy'
                  : _status.activeOutboundTag)
              : (dr.action == pb.DomainRuleAction.DOMAIN_RULE_ACTION_BLOCK
                  ? 'block'
                  : 'direct'),
          matchedRule: 'domain:$pat',
          explanation: 'Matched user domain rule $pat',
          viaVpn: viaVpn,
        );
      }
    }
    if (_settings.rules.directRuPresetEnabled &&
        (domain.endsWith('.ru') || domain.endsWith('.xn--p1ai'))) {
      return pb.TestRouteResponse(
        outboundTag: 'direct',
        matchedRule: 'domain:ru-preset',
        explanation: 'Matched Russian direct preset',
        viaVpn: false,
      );
    }
    final String tag =
        _status.activeOutboundTag.isEmpty ? 'proxy' : _status.activeOutboundTag;
    return pb.TestRouteResponse(
      outboundTag: tag,
      matchedRule: 'default',
      explanation: 'Routed through active VPN outbound',
      viaVpn: true,
    );
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    return pb.GetZapretStatusResponse(status: _zapret.deepCopy());
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) async {
    final String stratId = request.strategyId.trim();
    if (stratId.isEmpty ||
        stratId.startsWith('-') ||
        stratId.contains('..') ||
        stratId.contains('/') ||
        stratId.contains(r'\') ||
        stratId.contains(' ')) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'invalid strategy_id "$stratId"',
      );
    }
    final bool known =
        _zapret.strategies.any((pb.ZapretStrategy s) => s.id == stratId);
    if (!known) {
      throw EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'unknown zapret strategy_id "$stratId"',
      );
    }
    final String prevStrat = _zapret.activeStrategyId;
    final pb.ZapretGameFilterMode prevGf = _zapret.gameFilterMode;
    final pb.ZapretIpsetMode prevIm = _zapret.ipsetMode;
    _zapret.activeStrategyId = stratId;
    if (request.gameFilterMode !=
        pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_UNSPECIFIED) {
      _zapret.gameFilterMode = request.gameFilterMode;
    }
    if (request.ipsetMode != pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_UNSPECIFIED) {
      _zapret.ipsetMode = request.ipsetMode;
    }
    switch (request.selectionMode) {
      case pb.ZapretSelectionMode.ZAPRET_SELECTION_MODE_MANUAL:
        _zapretManualMode = true;
      case pb.ZapretSelectionMode.ZAPRET_SELECTION_MODE_AUTO:
        _zapretManualMode = false;
      default:
        if (stratId != prevStrat ||
            (_zapret.gameFilterMode == prevGf && _zapret.ipsetMode == prevIm)) {
          _zapretManualMode = true;
        }
    }
    if (_zapret.gameFilterMode != prevGf || _zapret.ipsetMode != prevIm) {
      _zapretReserves = <pb.ZapretReserveStrategy>[];
      _zapretReserveUpdatedMs = 0;
      _zapretReserveReason = pb.ZapretReserveUnavailableReason
          .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY;
    } else if (stratId != prevStrat) {
      _zapretReserves = _zapretReserves
          .where((pb.ZapretReserveStrategy r) => r.strategyId != stratId)
          .toList();
    }
    _appendZapretHistory(
      pb.ZapretWatchdogEventKind.ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED,
      prevStrat,
      stratId,
      'manual_set_config',
    );
    _syncWatchdogStatus();
    return pb.SetZapretConfigResponse(status: _zapret.deepCopy());
  }

  @override
  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  }) async {
    _zapret.installed = true;
    _zapret.version = 'v1.10.4';
    return pb.InstallOrUpdateZapretResponse(
      operationId: 'zapret-install-${++_opCounter}',
      status: _zapret.deepCopy(),
    );
  }

  @override
  Future<pb.RollbackZapretResponse> rollbackZapret() async {
    if (!_zapret.rollbackAvailable || _zapret.previousVersion.isEmpty) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
        message: 'no previous zapret version available',
      );
    }
    final String prev = _zapret.previousVersion;
    _zapret.previousVersion = _zapret.version;
    _zapret.version = prev;
    _zapret.rollbackAvailable = false;
    return pb.RollbackZapretResponse(status: _zapret.deepCopy());
  }

  @override
  Future<pb.ReadZapretUserListResponse> readZapretUserList() async {
    return pb.ReadZapretUserListResponse(
      lines: List<String>.from(_zapretUserList),
      rawText: _zapretUserList.join('\n'),
    );
  }

  @override
  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  ) async {
    final List<String> cleaned = <String>[];
    for (final String line in lines) {
      final String trimmed = line.trim();
      if (trimmed.isEmpty) {
        continue;
      }
      if (trimmed.startsWith('-') ||
          trimmed.contains('..') ||
          trimmed.contains('|') ||
          trimmed.contains('&') ||
          trimmed.contains(';')) {
        throw EngineRpcException(
          code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          message: 'invalid user list line: $trimmed',
        );
      }
      cleaned.add(trimmed);
    }
    _zapretUserList = cleaned;
    _zapretReserves = <pb.ZapretReserveStrategy>[];
    _zapretReserveUpdatedMs = 0;
    _zapretReserveReason = pb.ZapretReserveUnavailableReason
        .ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY;
    _syncWatchdogStatus();
    return pb.WriteZapretUserListResponse(lineCount: cleaned.length);
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() async {
    final List<(String, String)> steps = _zapret.strategies.isNotEmpty
        ? _zapret.strategies
            .map(
              (pb.ZapretStrategy s) => (
                s.id,
                s.displayName.isNotEmpty ? s.displayName : s.id,
              ),
            )
            .toList()
        : const <(String, String)>[
            ('general_alt', 'General ALT'),
            ('general_mgts', 'General MGTS'),
          ];
    final String opId = _startStepOp(
      pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
      steps,
    );
    return pb.StartZapretAutoProbeResponse(
      operationId: opId,
      totalSteps: steps.length,
    );
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    if (_activeStepOpId != null &&
        (operationId.isEmpty || operationId == _activeStepOpId)) {
      _stepCancelled = true;
      return pb.CancelStepOperationResponse(cancelled: true);
    }
    return pb.CancelStepOperationResponse(cancelled: false);
  }

  @override
  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() async {
    return pb.ClearDiscordCacheResponse(
      clearedBranches: const <String>[
        'discord',
        'discordptb',
        'discordcanary',
        'discorddevelopment',
      ],
      freedBytes: Int64(1048576),
    );
  }

  @override
  Future<pb.StartDiagnosticsResponse> startDiagnostics() async {
    const List<(String, String)> steps = <(String, String)>[
      ('network', 'Сеть'),
      ('dns', 'DNS'),
      ('subscription', 'Подписка'),
      ('server', 'Сервер'),
      ('tunnel', 'Туннель'),
      ('leaks', 'Утечки'),
    ];
    final String opId = _startStepOp(
      pb.StepTaskKind.STEP_TASK_KIND_DIAGNOSTICS,
      steps,
    );
    return pb.StartDiagnosticsResponse(
      operationId: opId,
      totalSteps: steps.length,
    );
  }

  String _startStepOp(
    pb.StepTaskKind kind,
    List<(String, String)> steps,
  ) {
    final String opId = 'step-${++_opCounter}';
    _activeStepOpId = opId;
    _stepCancelled = false;

    unawaited(() async {
      for (int i = 0; i < steps.length; i++) {
        await _pause();
        if (_disposed) {
          return;
        }
        final (String id, String title) = steps[i];
        if (_stepCancelled && _activeStepOpId == opId) {
          _emitEvent(
            pb.EngineEvent(
              stepProgress: pb.StepProgressEvent(
                operationId: opId,
                taskKind: kind,
                stepIndex: i + 1,
                totalSteps: steps.length,
                stepId: id,
                title: title,
                status: pb.StepStatus.STEP_STATUS_CANCELLED,
                finished: true,
                cancelled: true,
              ),
            ),
          );
          return;
        }
        final bool isLast = i + 1 == steps.length;
        if (isLast &&
            kind == pb.StepTaskKind.STEP_TASK_KIND_ZAPRET_AUTO_PROBE) {
          _commitSimZapretAutoProbe(steps);
        }
        _emitEvent(
          pb.EngineEvent(
            stepProgress: pb.StepProgressEvent(
              operationId: opId,
              taskKind: kind,
              stepIndex: i + 1,
              totalSteps: steps.length,
              stepId: id,
              title: title,
              status: pb.StepStatus.STEP_STATUS_PASSED,
              elapsedMs: Int64(15),
              finished: isLast,
            ),
          ),
        );
      }
    }());

    return opId;
  }

  @override
  Future<pb.GetTimelineResponse> getTimeline({
    int limit = 50,
    Int64? beforeId,
  }) async {
    final Int64 before = beforeId ?? Int64.ZERO;
    final List<pb.TimelineEntry> out = <pb.TimelineEntry>[];
    for (final pb.TimelineEntry e in _timeline) {
      if (before > Int64.ZERO && e.id >= before) {
        continue;
      }
      out.add(e.deepCopy());
      if (out.length >= limit) {
        break;
      }
    }
    return pb.GetTimelineResponse(entries: out);
  }

  @override
  Future<pb.ResetNetworkResponse> resetNetwork({bool confirmed = true}) async {
    if (!confirmed) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        message: 'reset_network confirmation required',
      );
    }
    return pb.ResetNetworkResponse(
      succeeded: true,
      summary: 'Simulated network stack reset complete',
    );
  }

  @override
  Future<pb.ExportDiagnosticsResponse> exportDiagnostics({
    bool includeLogs = true,
  }) async {
    return pb.ExportDiagnosticsResponse(
      outputPath: r'C:\ProgramData\GungnirVPN\diag\gungnir-sim-diag.zip',
      sizeBytes: Int64(4096),
      secretsMasked: true,
    );
  }

  @override
  Future<pb.CheckUpdateResponse> checkUpdate({
    bool includePrerelease = false,
  }) async {
    return pb.CheckUpdateResponse(
      updateAvailable: false,
      currentVersion: kAppVersion,
      latestVersion: kAppVersion,
      changelog: '',
      downloadUrl: '',
      sha256: '',
      publishedAtUnix: Int64(1795608000),
    );
  }

  @override
  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  }) async {
    throw const EngineRpcException(
      code: pb.ErrorCode.ERROR_CODE_NOT_FOUND,
      message: 'В симуляторе нет доступных обновлений.',
    );
  }

  @override
  Future<void> restartDaemon() async {
    if (_disposed) {
      throw StateError('SimEngineClient has been disposed');
    }
    _restartCount++;
    if (restartDelay > Duration.zero) {
      await Future<void>.delayed(restartDelay);
    }
    if (restartError != null) {
      throw restartError!;
    }
    if (_disposed) {
      return;
    }

    _connectGen++;
    final pb.ConnectionState currentState = safeConnectionState(_status.state);
    if (currentState != pb.ConnectionState.CONNECTION_STATE_IDLE) {
      _transition(
        pb.ConnectionState.CONNECTION_STATE_STOPPING,
        transitionId: 'T-SERVICE-RESTART-STOP',
        detail: 'Перезапуск службы…',
      );
      _status.activeEntryId = '';
      _transition(
        pb.ConnectionState.CONNECTION_STATE_IDLE,
        transitionId: 'T-SERVICE-RESTART-IDLE',
        detail: 'Служба GungnirVPNDaemon перезапущена',
        exitIp: '',
        exitCountry: '',
        outboundTag: '',
      );
    } else {
      _transition(
        pb.ConnectionState.CONNECTION_STATE_IDLE,
        transitionId: 'T-SERVICE-RESTART-IDLE',
        detail: 'Служба GungnirVPNDaemon перезапущена',
      );
    }
    if (!_resyncController.isClosed) {
      _resyncController.add(await getSnapshot());
    }
  }

  @override
  Future<void> dispose() async {
    if (_disposed) {
      return;
    }
    _disposed = true;
    _connectGen++;
    await _eventsController.close();
    await _resyncController.close();
  }
}
