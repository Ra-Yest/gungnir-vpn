import 'package:fixnum/fixnum.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

const int _secondsPerHour = 3600;
const int _secondsPerDay = 86400;
const int _renewWindowSeconds = 3 * _secondsPerDay;

/// Evaluates subscription expiry strictly from server timestamps (`serverNowUnix`
/// vs `expireUnix`) and [pb.SubscriptionInfo.isExpired], ignoring local clock
/// and NEVER treating `daysRemaining == 0` as expired (`C-SUB-EXPIRY-VAL`).
bool isSubscriptionExpired(pb.SubscriptionInfo sub) {
  if (sub.expireUnix > Int64.ZERO && sub.serverNowUnix > Int64.ZERO) {
    return sub.serverNowUnix >= sub.expireUnix;
  }
  return sub.isExpired;
}

/// Returns `true` when traffic is unlimited (`totalBytes <= 0` or `isUnlimited`).
bool isSubscriptionUnlimited(pb.SubscriptionInfo sub) {
  return sub.isUnlimited || sub.totalBytes <= Int64.ZERO;
}

/// Returns clamped `[0, 100]` usage percentage (`0` when unlimited).
int subscriptionUsagePercent(pb.SubscriptionInfo sub) {
  if (isSubscriptionUnlimited(sub)) {
    return 0;
  }
  if (sub.usagePercent > 0) {
    return sub.usagePercent.clamp(0, 100);
  }
  final Int64 used = sub.uploadBytes + sub.downloadBytes;
  if (used <= Int64.ZERO || sub.totalBytes <= Int64.ZERO) {
    return 0;
  }
  return ((used.toDouble() * 100.0) ~/ sub.totalBytes.toDouble()).clamp(0, 100);
}

/// Returns `true` when non-unlimited traffic quota is exhausted.
bool isSubscriptionQuotaExceeded(pb.SubscriptionInfo sub) {
  if (isSubscriptionUnlimited(sub)) {
    return false;
  }
  if (sub.isQuotaExceeded) {
    return true;
  }
  final Int64 used = sub.uploadBytes + sub.downloadBytes;
  return sub.totalBytes > Int64.ZERO && used >= sub.totalBytes;
}

bool _isWithinRenewWindow(pb.SubscriptionInfo sub) {
  if (sub.expireUnix <= Int64.ZERO || sub.serverNowUnix <= Int64.ZERO) {
    return false;
  }
  final Int64 remaining = sub.expireUnix - sub.serverNowUnix;
  return remaining <= Int64(_renewWindowSeconds);
}

/// Returns whether the Renew CTA should be displayed for [sub].
bool shouldShowSubscriptionRenew(pb.SubscriptionInfo sub) {
  if (sub.showRenewButton) {
    return true;
  }
  if (sub.expireButtonLink.trim().isEmpty) {
    return false;
  }
  return isSubscriptionExpired(sub) ||
      isSubscriptionQuotaExceeded(sub) ||
      _isWithinRenewWindow(sub);
}

/// Clones and normalizes [sub] according to `C-SUB-EXPIRY-VAL`:
/// - Uses `serverNowUnix` vs `expireUnix` (never local clock).
/// - Keeps `isExpired = false` when `0 < expireUnix - serverNowUnix < 86400`.
/// - Computes `hoursRemaining` as remainder hours within the day `(secs % 86400) ~/ 3600`.
/// - Keeps `isUnlimited = true`, `isQuotaExceeded = false`, `usagePercent = 0`
///   when `totalBytes == 0`.
pb.SubscriptionInfo normalizeSubscriptionInfo(pb.SubscriptionInfo sub) {
  final pb.SubscriptionInfo copy = sub.deepCopy();

  final bool unlimited = copy.isUnlimited || copy.totalBytes <= Int64.ZERO;
  copy.isUnlimited = unlimited;

  if (unlimited) {
    copy.isQuotaExceeded = false;
    copy.usagePercent = 0;
  } else {
    final Int64 used = copy.uploadBytes + copy.downloadBytes;
    if (copy.usagePercent == 0 && copy.totalBytes > Int64.ZERO && used > 0) {
      copy.usagePercent =
          ((used.toDouble() * 100.0) ~/ copy.totalBytes.toDouble())
              .clamp(0, 100);
    } else {
      copy.usagePercent = copy.usagePercent.clamp(0, 100);
    }
    copy.isQuotaExceeded =
        copy.isQuotaExceeded || (copy.totalBytes > Int64.ZERO && used >= copy.totalBytes);
  }

  if (copy.expireUnix > Int64.ZERO && copy.serverNowUnix > Int64.ZERO) {
    final Int64 diff = copy.expireUnix - copy.serverNowUnix;
    if (diff <= Int64.ZERO) {
      copy.isExpired = true;
      copy.remainingSeconds = Int64.ZERO;
      copy.daysRemaining = 0;
      copy.hoursRemaining = 0;
    } else {
      copy.isExpired = false;
      copy.remainingSeconds = diff;
      final int secs = diff.toInt();
      copy.daysRemaining = secs ~/ _secondsPerDay;
      copy.hoursRemaining = (secs % _secondsPerDay) ~/ _secondsPerHour;
    }
  }

  copy.showRenewButton = shouldShowSubscriptionRenew(copy);

  return copy;
}
