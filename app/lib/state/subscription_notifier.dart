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
    this.lastReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED,
    this.hasLoadedSnapshot = false,
    this.isLoading = false,
    this.errorMessage,
  });

  final pb.SubscriptionInfo? subscription;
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
            other.lastReasonCode == lastReasonCode &&
            other.hasLoadedSnapshot == hasLoadedSnapshot &&
            other.isLoading == isLoading &&
            other.errorMessage == errorMessage);
  }

  @override
  int get hashCode => Object.hash(
        subscription,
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
    if (!snap.hasSubscription() || snap.subscription.id.trim().isEmpty) {
      state = state.copyWith(
        clearSubscription: true,
        hasLoadedSnapshot: true,
        isLoading: false,
        clearErrorMessage: true,
      );
      return;
    }
    state = state.copyWith(
      subscription: normalizeSubscriptionInfo(snap.subscription),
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
        ref.read(serversProvider.notifier).applyServerList(resp.servers);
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
        subscription: sub,
        lastReasonCode: reason,
        isLoading: false,
      );
      if (resp.servers.isNotEmpty ||
          reason == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        ref.read(serversProvider.notifier).applyServerList(resp.servers);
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
        state = state.copyWith(
          clearSubscription: true,
          lastReasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
          isLoading: false,
        );
        ref.read(serversProvider.notifier).applyServerList(
              const <pb.ServerSummary>[],
              activeEntryId: '',
              lastGoodEntryId: '',
            );
      } else {
        state = state.copyWith(isLoading: false);
      }
      return resp.deleted;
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
