import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

/// Immutable fixed-capacity ring buffer of non-negative throughput samples
/// (in bytes per second), ordered from oldest to newest.
@immutable
class SpeedRingBuffer {
  const SpeedRingBuffer._({
    required List<int> samples,
    required this.capacity,
  }) : _samples = samples;

  /// Creates an empty [SpeedRingBuffer] with the given [capacity].
  factory SpeedRingBuffer.empty({int capacity = defaultCapacity}) {
    if (capacity <= 0) {
      throw ArgumentError.value(capacity, 'capacity', 'Must be positive');
    }
    return SpeedRingBuffer._(samples: const <int>[], capacity: capacity);
  }

  /// Creates a [SpeedRingBuffer] from [samples], retaining at most the newest
  /// [capacity] entries and clamping negative values to `0`.
  factory SpeedRingBuffer.fromSamples(
    Iterable<int> samples, {
    int capacity = defaultCapacity,
  }) {
    if (capacity <= 0) {
      throw ArgumentError.value(capacity, 'capacity', 'Must be positive');
    }
    final List<int> sanitized = samples
        .map((int value) => math.max(0, value))
        .toList(growable: false);
    final int start =
        sanitized.length > capacity ? sanitized.length - capacity : 0;
    return SpeedRingBuffer._(
      samples: List<int>.unmodifiable(sanitized.sublist(start)),
      capacity: capacity,
    );
  }

  /// Default 60-second rolling window capacity (at <= 1 Hz telemetry rate).
  static const int defaultCapacity = 60;

  final List<int> _samples;

  /// Maximum number of samples retained by this ring buffer.
  final int capacity;

  /// Unmodifiable chronological view of buffered samples (oldest -> newest).
  List<int> get samples => _samples;

  int get length => _samples.length;
  bool get isEmpty => _samples.isEmpty;
  bool get isNotEmpty => _samples.isNotEmpty;

  /// Latest buffered sample, or `0` when empty.
  int get latest => _samples.isEmpty ? 0 : _samples.last;

  /// Maximum sample in the buffer, or `0` when empty.
  int get maxSample {
    int peak = 0;
    for (final int value in _samples) {
      if (value > peak) {
        peak = value;
      }
    }
    return peak;
  }

  /// Returns a new [SpeedRingBuffer] with [bytesPerSec] appended at the tail,
  /// evicting the oldest entry if the buffer is already at [capacity].
  SpeedRingBuffer push(int bytesPerSec) {
    final int safeValue = math.max(0, bytesPerSec);
    final int keepCount =
        _samples.length >= capacity ? capacity - 1 : _samples.length;
    final int start = _samples.length - keepCount;
    final List<int> next = List<int>.unmodifiable(<int>[
      ..._samples.sublist(start),
      safeValue,
    ]);
    return SpeedRingBuffer._(samples: next, capacity: capacity);
  }

  /// Returns an empty [SpeedRingBuffer] preserving [capacity].
  SpeedRingBuffer clear() {
    if (_samples.isEmpty) {
      return this;
    }
    return SpeedRingBuffer._(samples: const <int>[], capacity: capacity);
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is SpeedRingBuffer &&
            other.capacity == capacity &&
            listEquals(other._samples, _samples));
  }

  @override
  int get hashCode => Object.hash(capacity, Object.hashAll(_samples));
}

/// Rolling 60-sample speed history for VPN (`down + up`) and Direct (`down`)
/// throughput sparklines.
@immutable
class SpeedHistory {
  const SpeedHistory({
    SpeedRingBuffer? vpn,
    SpeedRingBuffer? direct,
  })  : vpn = vpn ?? _emptyBuffer,
        direct = direct ?? _emptyBuffer;

  static const SpeedRingBuffer _emptyBuffer = SpeedRingBuffer._(
    samples: <int>[],
    capacity: SpeedRingBuffer.defaultCapacity,
  );

  /// Empty speed history constant.
  static const SpeedHistory empty = SpeedHistory();

  /// Combined VPN throughput (`vpnDownBps + vpnUpBps`) samples.
  final SpeedRingBuffer vpn;

  /// Direct download throughput (`directDownBps`) samples.
  final SpeedRingBuffer direct;

  List<int> get vpnSamples => vpn.samples;
  List<int> get directSamples => direct.samples;
  bool get isEmpty => vpn.isEmpty && direct.isEmpty;

  /// Records a single telemetry [event] into both ring buffers.
  SpeedHistory recordEvent(pb.SpeedEvent event) {
    final int vpnDown = math.max(0, event.vpnDownBps.toInt());
    final int vpnUp = math.max(0, event.vpnUpBps.toInt());
    final int directDown = math.max(0, event.directDownBps.toInt());
    return SpeedHistory(
      vpn: vpn.push(vpnDown + vpnUp),
      direct: direct.push(directDown),
    );
  }

  /// Clears both buffers so stale tails do not bleed into future sessions.
  SpeedHistory cleared() {
    if (isEmpty) {
      return this;
    }
    return SpeedHistory(
      vpn: vpn.clear(),
      direct: direct.clear(),
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other is SpeedHistory && other.vpn == vpn && other.direct == direct);
  }

  @override
  int get hashCode => Object.hash(vpn, direct);
}
