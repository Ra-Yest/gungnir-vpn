import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import 'providers.dart';

pb.Settings _defaultSettingsProto() {
  return pb.Settings(
    defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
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

/// Immutable application settings state.
@immutable
class SettingsState {
  SettingsState({
    pb.Settings? settings,
    this.isLoading = false,
    this.isSaving = false,
    this.lastHotApplied = false,
    this.errorMessage,
  }) : settings = settings ?? _defaultSettingsProto();

  final pb.Settings settings;
  final bool isLoading;
  final bool isSaving;
  final bool lastHotApplied;
  final String? errorMessage;

  SettingsState copyWith({
    pb.Settings? settings,
    bool? isLoading,
    bool? isSaving,
    bool? lastHotApplied,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return SettingsState(
      settings: settings ?? this.settings,
      isLoading: isLoading ?? this.isLoading,
      isSaving: isSaving ?? this.isSaving,
      lastHotApplied: lastHotApplied ?? this.lastHotApplied,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is SettingsState &&
            other.settings == settings &&
            other.isLoading == isLoading &&
            other.isSaving == isSaving &&
            other.lastHotApplied == lastHotApplied &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode =>
      Object.hash(settings, isLoading, isSaving, lastHotApplied, errorMessage);
}

/// Manages `GetSettings` / `SetSettings` persistence, rollback sync, and
/// snapshot sync.
class SettingsNotifier extends Notifier<SettingsState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;
  bool _disposed = false;
  int _mutationEpoch = 0;
  bool _rollbackReloadInFlight = false;
  bool _rollbackReloadQueued = false;

  @override
  SettingsState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();
    _disposed = false;
    _mutationEpoch++;
    _rollbackReloadInFlight = false;
    _rollbackReloadQueued = false;

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _disposed = true;
      _mutationEpoch++;
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return SettingsState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() != pb.EngineEvent_Payload.stateChanged) {
      return;
    }
    final pb.StateChangedEvent sc = event.stateChanged;
    final pb.ConnectionState currentState = sc.hasStatus()
        ? safeConnectionState(sc.status.state)
        : safeConnectionState(sc.currentState);
    final pb.ReasonCode reason = sc.hasStatus() &&
            sc.status.reasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED
        ? safeReasonCode(sc.status.reasonCode)
        : safeReasonCode(sc.reasonCode);

    final bool isRollback =
        currentState == pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
            reason == pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED;
    if (!isRollback) {
      return;
    }

    final pb.ConnectionMode rolledBackMode = sc.hasStatus()
        ? safeConnectionMode(sc.status.mode)
        : pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED;
    if (rolledBackMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED &&
        state.settings.defaultMode != rolledBackMode) {
      final pb.Settings synced = state.settings.deepCopy()
        ..defaultMode = rolledBackMode;
      state = state.copyWith(
        settings: synced,
        lastHotApplied: false,
      );
    }

    unawaited(_reloadAfterRollback());
  }

  Future<void> _reloadAfterRollback() async {
    if (_rollbackReloadInFlight) {
      _rollbackReloadQueued = true;
      return;
    }
    _rollbackReloadInFlight = true;
    try {
      do {
        _rollbackReloadQueued = false;
        final int startEpoch = _mutationEpoch;
        final EngineClient client = ref.read(engineClientProvider);
        final pb.GetSettingsResponse resp = await client.getSettings();
        if (_disposed || startEpoch != _mutationEpoch) {
          return;
        }
        state = state.copyWith(
          settings: resp.settings.deepCopy(),
          isLoading: false,
          lastHotApplied: false,
          clearErrorMessage: true,
        );
      } while (_rollbackReloadQueued && !_disposed);
    } catch (_) {
      // Non-fatal: rolled-back status.mode was already synced immediately.
    } finally {
      _rollbackReloadInFlight = false;
    }
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    if (!snap.hasSettings() && !snap.hasStatus()) {
      return;
    }
    _mutationEpoch++;
    final bool statusIsRollback = snap.hasStatus() &&
        (safeConnectionState(snap.status.state) ==
                pb.ConnectionState.CONNECTION_STATE_ROLLBACK ||
            safeReasonCode(snap.status.reasonCode) ==
                pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED);
    final pb.ConnectionMode rollbackMode = statusIsRollback
        ? safeConnectionMode(snap.status.mode)
        : pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED;

    if (snap.hasSettings()) {
      final pb.Settings next = snap.settings.deepCopy();
      if (rollbackMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED) {
        next.defaultMode = rollbackMode;
      }
      state = state.copyWith(
        settings: next,
        isLoading: false,
        lastHotApplied: statusIsRollback ? false : state.lastHotApplied,
        clearErrorMessage: true,
      );
      return;
    }

    if (rollbackMode != pb.ConnectionMode.CONNECTION_MODE_UNSPECIFIED &&
        state.settings.defaultMode != rollbackMode) {
      state = state.copyWith(
        settings: state.settings.deepCopy()..defaultMode = rollbackMode,
        isLoading: false,
        lastHotApplied: false,
        clearErrorMessage: true,
      );
    }
  }

  Future<pb.Settings> load() async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_mutationEpoch;
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.GetSettingsResponse resp = await client.getSettings();
      if (!_disposed && epoch == _mutationEpoch) {
        state = state.copyWith(
          settings: resp.settings.deepCopy(),
          isLoading: false,
        );
      }
      return resp.settings;
    } catch (err) {
      if (!_disposed) {
        state = state.copyWith(isLoading: false, errorMessage: err.toString());
      }
      rethrow;
    }
  }

  Future<bool> save(pb.Settings next) async {
    final EngineClient client = ref.read(engineClientProvider);
    final int epoch = ++_mutationEpoch;
    state = state.copyWith(isSaving: true, clearErrorMessage: true);
    try {
      final pb.SetSettingsResponse resp = await client.setSettings(next);
      if (!_disposed && epoch == _mutationEpoch) {
        state = state.copyWith(
          settings: resp.settings.deepCopy(),
          isSaving: false,
          lastHotApplied: resp.hotApplied,
        );
      }
      return resp.hotApplied;
    } catch (err) {
      if (!_disposed) {
        state = state.copyWith(isSaving: false, errorMessage: err.toString());
      }
      rethrow;
    }
  }

  Future<bool> updateMode(pb.ConnectionMode mode) async {
    final pb.Settings next = state.settings.deepCopy()..defaultMode = mode;
    return save(next);
  }

  Future<bool> updateSettings(
    pb.Settings Function(pb.Settings current) transform,
  ) async {
    final pb.Settings next = transform(state.settings.deepCopy());
    return save(next);
  }
}

/// Immutable routing rules & `TestRoute` ("Почему так?") state.
@immutable
class RulesState {
  RulesState({
    pb.RulesConfig? rules,
    this.lastRouteTest,
    this.isTestingRoute = false,
    this.isSaving = false,
    this.errorMessage,
  }) : rules = rules ??
            pb.RulesConfig(
              mode: pb.RulesMode.RULES_MODE_USE_PROVIDER,
              appPolicy: pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
              directRuPresetEnabled: true,
            );

  final pb.RulesConfig rules;
  final pb.TestRouteResponse? lastRouteTest;
  final bool isTestingRoute;
  final bool isSaving;
  final String? errorMessage;

  RulesState copyWith({
    pb.RulesConfig? rules,
    pb.TestRouteResponse? lastRouteTest,
    bool clearLastRouteTest = false,
    bool? isTestingRoute,
    bool? isSaving,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return RulesState(
      rules: rules ?? this.rules,
      lastRouteTest:
          clearLastRouteTest ? null : (lastRouteTest ?? this.lastRouteTest),
      isTestingRoute: isTestingRoute ?? this.isTestingRoute,
      isSaving: isSaving ?? this.isSaving,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is RulesState &&
            other.rules == rules &&
            other.lastRouteTest == lastRouteTest &&
            other.isTestingRoute == isTestingRoute &&
            other.isSaving == isSaving &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode =>
      Object.hash(rules, lastRouteTest, isTestingRoute, isSaving, errorMessage);
}

/// Manages app/domain routing rules (synced with [settingsProvider]) and
/// `TestRoute` queries.
class RulesNotifier extends Notifier<RulesState> {
  pb.TestRouteResponse? _cachedRouteTest;

  @override
  RulesState build() {
    final pb.RulesConfig currentRules = ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.rules),
    );
    return RulesState(
      rules: currentRules.deepCopy(),
      lastRouteTest: _cachedRouteTest,
    );
  }

  Future<bool> setRules(pb.RulesConfig next) async {
    state = state.copyWith(isSaving: true, clearErrorMessage: true);
    try {
      final bool hotApplied =
          await ref.read(settingsProvider.notifier).updateSettings(
                (pb.Settings current) => current..rules = next.deepCopy(),
              );
      state = state.copyWith(rules: next.deepCopy(), isSaving: false);
      return hotApplied;
    } catch (err) {
      state = state.copyWith(isSaving: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<bool> setRulesMode(pb.RulesMode mode) =>
      setRules(state.rules.deepCopy()..mode = mode);

  Future<bool> setAppPolicy(pb.AppRoutingPolicy policy) =>
      setRules(state.rules.deepCopy()..appPolicy = policy);

  Future<bool> setAppRules(List<String> apps) {
    final pb.RulesConfig next = state.rules.deepCopy()
      ..appRules.clear()
      ..appRules.addAll(apps);
    return setRules(next);
  }

  Future<bool> setDomainRules(List<pb.DomainRule> domainRules) {
    final pb.RulesConfig next = state.rules.deepCopy()
      ..domainRules.clear()
      ..domainRules.addAll(domainRules);
    return setRules(next);
  }

  Future<bool> setDirectRuPreset(bool enabled) =>
      setRules(state.rules.deepCopy()..directRuPresetEnabled = enabled);

  Future<bool> setDirectAntidpi(bool enabled) =>
      setRules(state.rules.deepCopy()..directAntidpiEnabled = enabled);

  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isTestingRoute: true, clearErrorMessage: true);
    try {
      final pb.TestRouteResponse resp = await client.testRoute(request);
      _cachedRouteTest = resp;
      state = state.copyWith(
        lastRouteTest: resp,
        isTestingRoute: false,
      );
      return resp;
    } catch (err) {
      state = state.copyWith(
        isTestingRoute: false,
        errorMessage: err.toString(),
      );
      rethrow;
    }
  }
}

/// Manages global Streamer Mode state backed by [settingsProvider].
class StreamerModeNotifier extends Notifier<bool> {
  @override
  bool build() {
    return ref.watch(
      settingsProvider.select((SettingsState s) => s.settings.streamerMode),
    );
  }

  Future<void> setEnabled(bool enabled) async {
    state = enabled;
    await ref.read(settingsProvider.notifier).updateSettings(
          (pb.Settings current) => current..streamerMode = enabled,
        );
  }

  Future<void> toggle() => setEnabled(!state);
}
