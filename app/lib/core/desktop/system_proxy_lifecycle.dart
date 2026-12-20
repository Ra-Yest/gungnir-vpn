import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'system_proxy_manager.dart';

enum ProxyOutcome { inactive, applied, failed }

final proxyOutcomeProvider = StateProvider<ProxyOutcome>(
  (ref) => ProxyOutcome.inactive,
);

/// One owner for the UI process. Never trust a previous pipe's handshake.
class SystemProxyLifecycle {
  SystemProxyLifecycle(this._create);

  final SystemProxyManager Function() _create;
  SystemProxyManager? _manager;
  bool _needsRestore = false;
  bool _closed = false;

  void recover() {
    if (_closed || _manager != null) return;
    try {
      _manager = _create()..recover();
    } catch (_) {
      // Fail closed; retry recovery before applying a later status.
    }
  }

  ProxyOutcome sync(String peerVersion, String address, bool allowLan) {
    if (_closed) return ProxyOutcome.inactive;
    if (peerVersion.isEmpty || peerVersion.toLowerCase().contains('sim')) {
      return _restore();
    }
    recover();
    if (_manager == null) return ProxyOutcome.failed;
    try {
      if (address.isEmpty) {
        return _restore();
      }
      // Only the manager can deduplicate against live registry values.
      // Even a refused attempt needs restore on disconnect to end the block.
      _needsRestore = true;
      if (!_manager!.apply(address, allowLanAccess: allowLan)) {
        return ProxyOutcome.failed;
      }
    } catch (_) {
      // A malformed endpoint or denied registry write must not leave the old proxy active.
      _restore();
      return ProxyOutcome.failed;
    }
    return ProxyOutcome.applied;
  }

  ProxyOutcome _restore() {
    if (!_needsRestore) return ProxyOutcome.inactive;
    try {
      _manager!.restore();
      _needsRestore = false;
      return ProxyOutcome.inactive;
    } catch (_) {
      // Keep restore pending for the next disconnect.
      return ProxyOutcome.failed;
    }
  }

  void close() {
    _closed = true;
    _restore();
  }
}
