import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:local_notifier/local_notifier.dart';

import '../../domain/subscription_helpers.dart';
import '../../l10n/app_localizations.dart';

/// Minimum interval between consecutive node auto-switch toast notifications
/// per TDD v3.5 §6.5.9 (`<= 1 per 5 minutes`).
const Duration kAutoSwitchToastCooldown = Duration(minutes: 5);

/// Abstraction over `local_notifier` for deterministic testing.
abstract class ToastPlatformAdapter {
  Future<void> setup({required String appName});

  Future<void> show({
    required String title,
    required String body,
    String? identifier,
  });
}

/// Production [ToastPlatformAdapter] backed by [LocalNotifier.instance].
class LocalNotifierToastAdapter implements ToastPlatformAdapter {
  LocalNotifierToastAdapter([LocalNotifier? instance])
      : _notifier = instance ?? LocalNotifier.instance;

  final LocalNotifier _notifier;
  bool _initialized = false;

  @override
  Future<void> setup({required String appName}) async {
    if (_initialized) {
      return;
    }
    await _notifier.setup(appName: appName);
    _initialized = true;
  }

  @override
  Future<void> show({
    required String title,
    required String body,
    String? identifier,
  }) async {
    if (!_initialized) {
      return;
    }
    final LocalNotification notification = LocalNotification(
      identifier: identifier,
      title: title,
      body: body,
    );
    await notification.show();
  }
}

/// Rate-limited Windows toast dispatcher honoring `C-SUB-EXPIRY-VAL` and
/// TDD v3.5 §6.5.9:
/// - Auto-switch node notifications throttled to `<= 1 per 5 minutes`
/// - Subscription expiry warnings at `<= 3d` and `<= 1d` (never firing an
///   expired toast when `0 < expire - server_now < 86400`)
/// - 90% traffic quota warning (strictly skipping `isUnlimited` / `total == 0`)
/// - Update ready notification
class DesktopToastNotifier {
  DesktopToastNotifier({
    ToastPlatformAdapter? adapter,
    required AppLocalizations l10n,
    DateTime Function()? clock,
  })  : _adapter = adapter ?? LocalNotifierToastAdapter(),
        _l10n = l10n,
        _clock = clock ?? DateTime.now;

  final ToastPlatformAdapter _adapter;
  final AppLocalizations _l10n;
  final DateTime Function() _clock;

  DateTime? _lastAutoSwitchToastAt;
  final Set<String> _sentExpiryKeys = <String>{};
  final Set<String> _sentQuotaKeys = <String>{};
  final Set<String> _sentUpdateVersions = <String>{};

  Future<void> initialize() async {
    await _adapter.setup(appName: _l10n.appTitle);
  }

  /// Sends a node auto-switch toast if [serverLabel] is non-empty and the
  /// 5-minute cooldown has elapsed. Returns `true` when emitted.
  Future<bool> notifyAutoSwitch(String serverLabel) async {
    final String clean = serverLabel.trim();
    if (clean.isEmpty) {
      return false;
    }
    final DateTime now = _clock();
    final DateTime? last = _lastAutoSwitchToastAt;
    if (last != null && now.difference(last) < kAutoSwitchToastCooldown) {
      return false;
    }
    _lastAutoSwitchToastAt = now;
    await _adapter.show(
      title: _l10n.toastNodeSwitchedTitle,
      body: _l10n.toastNodeSwitchedBody(clean),
    );
    return true;
  }

  /// Evaluates [rawSubscription] against `C-SUB-EXPIRY-VAL` rules and emits
  /// 3d/1d expiry or 90% quota warnings at most once per window.
  Future<void> evaluateSubscription(pb.SubscriptionInfo? rawSubscription) async {
    if (rawSubscription == null) {
      return;
    }
    final pb.SubscriptionInfo sub = normalizeSubscriptionInfo(rawSubscription);

    await _evaluateExpiry(sub);
    await _evaluateQuota(sub);
  }

  Future<void> _evaluateExpiry(pb.SubscriptionInfo sub) async {
    if (sub.expireUnix <= Int64.ZERO || sub.serverNowUnix <= Int64.ZERO) {
      return;
    }
    // Strictly rely on server timestamps (C-SUB-EXPIRY-VAL).
    // When expired (expireUnix <= serverNowUnix), do not emit an "expiring in
    // 3d/1d" warning toast; FSM Attention{SUB_EXPIRED} handles expired state.
    if (isSubscriptionExpired(sub)) {
      return;
    }
    final int remainingSeconds = (sub.expireUnix - sub.serverNowUnix).toInt();
    if (remainingSeconds <= 0) {
      return;
    }

    const int oneDaySeconds = 86400;
    const int threeDaysSeconds = 3 * oneDaySeconds;

    if (remainingSeconds <= oneDaySeconds) {
      final String key = '${sub.id}:${sub.expireUnix}:1d';
      if (_sentExpiryKeys.add(key)) {
        final String body = remainingSeconds < oneDaySeconds
            ? _l10n.toastSubExpiringLessThanDayBody
            : _l10n.toastSubExpiringDaysBody(1);
        await _adapter.show(
          title: _l10n.toastSubExpiringTitle,
          body: body,
        );
      }
      return;
    }

    if (remainingSeconds <= threeDaysSeconds) {
      final String key = '${sub.id}:${sub.expireUnix}:3d';
      if (_sentExpiryKeys.add(key)) {
        final int days = sub.daysRemaining >= 1
            ? sub.daysRemaining
            : ((remainingSeconds + oneDaySeconds - 1) ~/ oneDaySeconds);
        await _adapter.show(
          title: _l10n.toastSubExpiringTitle,
          body: _l10n.toastSubExpiringDaysBody(days),
        );
      }
    }
  }

  Future<void> _evaluateQuota(pb.SubscriptionInfo sub) async {
    // C-SUB-EXPIRY-VAL [VAL-3]: never fire 90% quota toast when unlimited or
    // total == 0.
    if (isSubscriptionUnlimited(sub)) {
      return;
    }
    final int pct = subscriptionUsagePercent(sub);
    if (pct < 90) {
      return;
    }
    final String key = '${sub.id}:${sub.totalBytes}:90';
    if (_sentQuotaKeys.add(key)) {
      await _adapter.show(
        title: _l10n.toastQuota90Title(pct),
        body: _l10n.toastQuota90Body,
      );
    }
  }

  /// Emits an update-ready toast once per [pb.CheckUpdateResponse.latestVersion].
  Future<bool> notifyUpdateAvailable(pb.CheckUpdateResponse? update) async {
    if (update == null || !update.updateAvailable) {
      return false;
    }
    final String version = update.latestVersion.trim();
    if (version.isEmpty || !_sentUpdateVersions.add(version)) {
      return false;
    }
    await _adapter.show(
      title: _l10n.toastUpdateReadyTitle,
      body: _l10n.toastUpdateReadyBody(version),
    );
    return true;
  }
}
