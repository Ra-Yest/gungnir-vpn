import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../data/engine_client/engine_client.dart';
import '../domain/subscription_helpers.dart';
import 'providers.dart';

/// Immutable subscription & HWID state obeying `C-SUB-EXPIRY-VAL`.
@immutable
class SubscriptionState {
  const SubscriptionState({
    this.subscription,
    this.subscriptions = const <pb.SubscriptionInfo>[],
    this.activeSubscriptionId = '',
    this.lastReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    this.hasLoadedSnapshot = false,
    this.isLoading = false,
    this.errorMessage,
  });

  final pb.SubscriptionInfo? subscription;
  final List<pb.SubscriptionInfo> subscriptions;
  final String activeSubscriptionId;
  final pb.ReasonCode lastReasonCode;
  final bool hasLoadedSnapshot;
  final bool isLoading;
  final String? errorMessage;

  bool get hasActiveSubscription {
    final pb.SubscriptionInfo? sub = subscription;
    return sub != null && sub.id.trim().isNotEmpty;
  }

  bool get isExpired {
    final pb.SubscriptionInfo? sub = subscription;
    if (sub == null) {
      return false;
    }
    return isSubscriptionExpired(sub);
  }

  bool get isUnlimited {
    final pb.SubscriptionInfo? sub = subscription;
    if (sub == null) {
      return false;
    }
    return isSubscriptionUnlimited(sub);
  }

  int get usagePercent {
    final pb.SubscriptionInfo? sub = subscription;
    if (sub == null) {
      return 0;
    }
    return subscriptionUsagePercent(sub);
  }

  bool get showRenewButton {
    final pb.SubscriptionInfo? sub = subscription;
    if (sub == null) {
      return false;
    }
    return shouldShowSubscriptionRenew(sub);
  }

  SubscriptionState copyWith({
    pb.SubscriptionInfo? subscription,
    List<pb.SubscriptionInfo>? subscriptions,
    String? activeSubscriptionId,
    bool clearSubscription = false,
    pb.ReasonCode? lastReasonCode,
    bool? hasLoadedSnapshot,
    bool? isLoading,
    String? errorMessage,
    bool clearErrorMessage = false,
  }) {
    return SubscriptionState(
      subscription:
          clearSubscription ? null : (subscription ?? this.subscription),
      subscriptions: subscriptions ?? this.subscriptions,
      activeSubscriptionId: activeSubscriptionId ?? this.activeSubscriptionId,
      lastReasonCode: lastReasonCode ?? this.lastReasonCode,
      hasLoadedSnapshot: hasLoadedSnapshot ?? this.hasLoadedSnapshot,
      isLoading: isLoading ?? this.isLoading,
      errorMessage:
          clearErrorMessage ? null : (errorMessage ?? this.errorMessage),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is SubscriptionState &&
            other.subscription == subscription &&
            listEquals(other.subscriptions, subscriptions) &&
            other.activeSubscriptionId == activeSubscriptionId &&
            other.lastReasonCode == lastReasonCode &&
            other.hasLoadedSnapshot == hasLoadedSnapshot &&
            other.isLoading == isLoading &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode => Object.hash(
        subscription,
        Object.hashAll(subscriptions),
        activeSubscriptionId,
        lastReasonCode,
        hasLoadedSnapshot,
        isLoading,
        errorMessage,
      );
}

/// Manages subscription CRUD, refresh, HWID reset, and expiry normalization.
class SubscriptionNotifier extends Notifier<SubscriptionState> {
  StreamSubscription<pb.EngineEvent>? _eventsSub;
  StreamSubscription<pb.GetSnapshotResponse>? _resyncSub;

  @override
  SubscriptionState build() {
    final EngineClient client = ref.watch(engineClientProvider);
    _eventsSub?.cancel();
    _resyncSub?.cancel();

    _eventsSub = client.events.listen(_handleEvent);
    _resyncSub = client.resyncSnapshots.listen(applySnapshot);

    ref.onDispose(() {
      _eventsSub?.cancel();
      _resyncSub?.cancel();
    });

    return const SubscriptionState();
  }

  void _handleEvent(pb.EngineEvent event) {
    if (event.whichPayload() == pb.EngineEvent_Payload.userInfo &&
        event.userInfo.hasSubscription()) {
      state = state.copyWith(
        subscription: normalizeSubscriptionInfo(event.userInfo.subscription),
        clearErrorMessage: true,
      );
    }
  }

  void applySnapshot(pb.GetSnapshotResponse snap) {
    final List<pb.SubscriptionInfo> all = snap.subscriptions.isNotEmpty
        ? snap.subscriptions
            .map(normalizeSubscriptionInfo)
            .toList(growable: false)
        : (snap.hasSubscription() && snap.subscription.id.isNotEmpty
            ? <pb.SubscriptionInfo>[
                normalizeSubscriptionInfo(snap.subscription)
              ]
            : <pb.SubscriptionInfo>[]);
    final String activeId = snap.activeSubscriptionId.isNotEmpty
        ? snap.activeSubscriptionId
        : (snap.hasSubscription() ? snap.subscription.id : '');
    if (!snap.hasSubscription() || snap.subscription.id.trim().isEmpty) {
      state = state.copyWith(
        clearSubscription: true,
        subscriptions: all,
        activeSubscriptionId: activeId,
        hasLoadedSnapshot: true,
        isLoading: false,
        clearErrorMessage: true,
      );
      return;
    }
    state = state.copyWith(
      subscription: normalizeSubscriptionInfo(snap.subscription),
      subscriptions: all,
      activeSubscriptionId: activeId,
      hasLoadedSnapshot: true,
      isLoading: false,
      clearErrorMessage: true,
    );
  }

  void dismissInlineNotice() {
    if (state.lastReasonCode == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
      return;
    }
    state = state.copyWith(
      lastReasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    );
  }

  Future<pb.AddSubscriptionResponse> addSubscription(
    String url, {
    String titleOverride = '',
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final String prevSubId = state.subscription?.id ?? '';
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.AddSubscriptionResponse resp = await client.addSubscription(
        pb.AddSubscriptionRequest(url: url, titleOverride: titleOverride),
      );
      final pb.ReasonCode reason = safeReasonCode(resp.reasonCode);
      final pb.SubscriptionInfo? sub = resp.hasSubscription()
          ? normalizeSubscriptionInfo(resp.subscription)
          : null;
      state = state.copyWith(
        subscription: sub,
        subscriptions: sub == null
            ? state.subscriptions
            : <pb.SubscriptionInfo>[
                ...state.subscriptions
                    .where((pb.SubscriptionInfo s) => s.id != sub.id),
                sub
              ],
        activeSubscriptionId: sub?.id ?? state.activeSubscriptionId,
        lastReasonCode: reason,
        isLoading: false,
      );
      final bool isUpdatingSameSub =
          prevSubId.isNotEmpty && (sub == null || sub.id == prevSubId);
      final bool shouldPreserveServers = resp.servers.isEmpty &&
          (reason == pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL ||
              (isUpdatingSameSub &&
                  reason != pb.ReasonCode.REASON_CODE_UNSPECIFIED));
      if (!shouldPreserveServers) {
        final List<pb.ServerSummary> manual = ref
            .read(serversProvider)
            .servers
            .where((pb.ServerSummary s) => s.isManual)
            .toList();
        ref
            .read(serversProvider.notifier)
            .applyServerList(<pb.ServerSummary>[...resp.servers, ...manual]);
      }
      return resp;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.RefreshSubscriptionResponse> refresh({
    String? subscriptionId,
    bool force = false,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final String id = subscriptionId ?? state.subscription?.id ?? '';
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.RefreshSubscriptionResponse resp =
          await client.refreshSubscription(
        pb.RefreshSubscriptionRequest(subscriptionId: id, force: force),
      );
      final pb.ReasonCode reason = safeReasonCode(resp.reasonCode);
      final pb.SubscriptionInfo? sub = resp.hasSubscription()
          ? normalizeSubscriptionInfo(resp.subscription)
          : state.subscription;
      state = state.copyWith(
        subscription: id == state.activeSubscriptionId ||
                state.activeSubscriptionId.isEmpty
            ? sub
            : state.subscription,
        subscriptions: sub == null
            ? state.subscriptions
            : state.subscriptions
                .map((pb.SubscriptionInfo s) => s.id == sub.id ? sub : s)
                .toList(),
        lastReasonCode: reason,
        isLoading: false,
      );
      if ((id == state.activeSubscriptionId ||
              state.activeSubscriptionId.isEmpty) &&
          (resp.servers.isNotEmpty ||
              reason == pb.ReasonCode.REASON_CODE_UNSPECIFIED)) {
        final List<pb.ServerSummary> manual = ref
            .read(serversProvider)
            .servers
            .where((pb.ServerSummary s) => s.isManual)
            .toList();
        ref
            .read(serversProvider.notifier)
            .applyServerList(<pb.ServerSummary>[...resp.servers, ...manual]);
      }
      return resp;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<bool> deleteSubscription({String? subscriptionId}) async {
    final EngineClient client = ref.read(engineClientProvider);
    final String id = subscriptionId ?? state.subscription?.id ?? '';
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      final pb.DeleteSubscriptionResponse resp =
          await client.deleteSubscription(id);
      if (resp.deleted) {
        final pb.GetSnapshotResponse snap = await client.getSnapshot();
        applySnapshot(snap);
        ref.read(serversProvider.notifier).applySnapshot(snap);
      } else {
        state = state.copyWith(isLoading: false);
      }
      return resp.deleted;
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<void> setActiveSubscription(String id) async {
    final EngineClient client = ref.read(engineClientProvider);
    state = state.copyWith(isLoading: true, clearErrorMessage: true);
    try {
      await client.setActiveSubscription(id);
      final pb.GetSnapshotResponse snap = await client.getSnapshot();
      applySnapshot(snap);
      ref.read(serversProvider.notifier).applySnapshot(snap);
    } catch (err) {
      state = state.copyWith(isLoading: false, errorMessage: err.toString());
      rethrow;
    }
  }

  Future<pb.HwidInfo> resetHwid({
    String? subscriptionId,
    bool confirmed = true,
  }) async {
    final EngineClient client = ref.read(engineClientProvider);
    final String id = subscriptionId ?? state.subscription?.id ?? '';
    final pb.ResetHwidResponse resp = await client.resetHwid(
      pb.ResetHwidRequest(subscriptionId: id, confirmed: confirmed),
    );
    final pb.SubscriptionInfo? current = state.subscription;
    if (current != null) {
      final pb.SubscriptionInfo updated = current.deepCopy()
        ..hwid = resp.hwid.deepCopy();
      state = state.copyWith(subscription: normalizeSubscriptionInfo(updated));
    }
    return resp.hwid;
  }
}
