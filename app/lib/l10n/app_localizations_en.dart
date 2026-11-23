// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get appTitle => 'Gungnir VPN';

  @override
  String get statusConnected => 'VPN connected';

  @override
  String get statusDisconnected => 'VPN disconnected';

  @override
  String get statusConnecting => 'Connecting...';

  @override
  String get statusDisconnecting => 'Disconnecting...';

  @override
  String get statusReconnecting => 'Reconnecting...';

  @override
  String get statusApplying => 'Applying configuration...';

  @override
  String get statusDegraded => 'Connection degraded';

  @override
  String get statusAttention => 'Attention required';

  @override
  String get statusFault => 'Connection fault';

  @override
  String daysRemaining(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count days remaining',
      one: '1 day remaining',
      zero: 'Subscription expired',
    );
    return '$_temp0';
  }

  @override
  String serversCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count servers',
      one: '1 server',
      zero: 'No servers',
    );
    return '$_temp0';
  }

  @override
  String devicesCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count devices',
      one: '1 device',
      zero: 'No devices',
    );
    return '$_temp0';
  }

  @override
  String latencyMs(int ms) {
    return '$ms ms';
  }

  @override
  String get streamerModeMasked => 'Hidden in Streamer Mode';

  @override
  String get streamerModeToggle => 'Toggle Streamer Mode';

  @override
  String get actionConnect => 'Connect';

  @override
  String get actionDisconnect => 'Disconnect';

  @override
  String get actionCancel => 'Cancel';

  @override
  String get actionRetry => 'Retry';

  @override
  String get actionRenew => 'Renew';

  @override
  String get actionDetails => 'Details';

  @override
  String get actionSettings => 'Settings';

  @override
  String get actionServers => 'Servers';

  @override
  String get actionRules => 'Rules';

  @override
  String get actionDiagnostics => 'Diagnostics';

  @override
  String get actionCopy => 'Copy';

  @override
  String get actionClose => 'Close';

  @override
  String get actionOpenCabinet => 'Open account';

  @override
  String get actionChooseServer => 'Choose server';

  @override
  String get actionSwitchServer => 'Switch server';

  @override
  String get actionReconnect => 'Reconnect';

  @override
  String get actionGrantPermission => 'Grant permission';

  @override
  String get actionShowDetails => 'Show details';

  @override
  String get actionReinstall => 'Reinstall';

  @override
  String get actionSendReport => 'Send report';

  @override
  String get actionOpenDnsSettings => 'Open DNS settings';

  @override
  String get actionContactSupport => 'Contact support';

  @override
  String get actionDisableKillswitch => 'Disable Kill-Switch';

  @override
  String get navHome => 'Home';

  @override
  String get navServers => 'Servers';

  @override
  String get navRules => 'Rules';

  @override
  String get navZapret => 'Zapret';

  @override
  String get navDiagnostics => 'Diagnostics';

  @override
  String get navSettings => 'Settings';

  @override
  String get subscriptionProfile => 'Subscription';

  @override
  String get usageTraffic => 'Traffic';

  @override
  String get speedDownload => 'Download';

  @override
  String get speedUpload => 'Upload';

  @override
  String get reasonNetDownTitle => 'No internet connection';

  @override
  String get reasonNetDownHint => 'Check your Wi-Fi or mobile data connection';

  @override
  String get reasonNodeStall16kbTitle => 'ISP is dropping the connection';

  @override
  String get reasonNodeStall16kbHint =>
      'Known throttling pattern detected. Switching to another server';

  @override
  String get reasonDeadPipeTitle => 'No response from server';

  @override
  String get reasonDeadPipeHint =>
      'The server accepts requests but returns no data';

  @override
  String get reasonNodeTimeoutTitle => 'Server timed out';

  @override
  String get reasonNodeTimeoutHint => 'Trying the next available server';

  @override
  String get reasonDnsFailTitle => 'Cannot resolve server address';

  @override
  String get reasonDnsFailHint =>
      'Your ISP DNS may be intercepted or unavailable';

  @override
  String get reasonSubFetchFailTitle => 'Subscription update failed';

  @override
  String get reasonSubFetchFailHint => 'Using the previously saved copy';

  @override
  String get reasonSubExpiredTitle => 'Subscription expired';

  @override
  String get reasonSubExpiredHint => 'Renew it in your provider account';

  @override
  String get reasonSubQuotaTitle => 'Traffic quota reached';

  @override
  String get reasonSubQuotaHint =>
      'Your subscription data limit has been used up';

  @override
  String get reasonSubStubTitle => 'Subscription is not supported here';

  @override
  String get reasonSubStubHint =>
      'Provider returned a restricted entry. HWID or provider approval may be required';

  @override
  String get reasonHwidLimitTitle => 'Device limit reached';

  @override
  String get reasonHwidLimitHint =>
      'Free up a device slot in your provider account (device details below)';

  @override
  String get reasonConfigInvalidTitle => 'Configuration rejected';

  @override
  String get reasonConfigInvalidHint =>
      'The subscription arrived in an unexpected format';

  @override
  String get reasonCoreCrashTitle => 'VPN core stopped unexpectedly';

  @override
  String get reasonCoreCrashHint => 'See details in the diagnostic report';

  @override
  String get reasonTunFailTitle => 'Failed to create tunnel';

  @override
  String get reasonTunFailHint => 'Check service permissions and tunnel driver';

  @override
  String get reasonWintunMissingTitle => 'Tunnel driver missing';

  @override
  String get reasonWintunMissingHint =>
      'Reinstall Gungnir VPN to restore wintun.dll';

  @override
  String get reasonPermVpnDeniedTitle => 'VPN permission denied';

  @override
  String get reasonPermVpnDeniedHint =>
      'Gungnir VPN requires system VPN permission to connect';

  @override
  String get reasonRevokedBySystemTitle => 'Another app took over VPN';

  @override
  String get reasonRevokedBySystemHint =>
      'Android allows only one active VPN at a time';

  @override
  String get reasonKillswitchActiveTitle => 'Internet blocked by Kill-Switch';

  @override
  String get reasonKillswitchActiveHint =>
      'The core stopped while kill-switch protection is active';

  @override
  String get reasonRollbackAppliedTitle => 'Restored previous configuration';

  @override
  String get reasonRollbackAppliedHint =>
      'The new settings did not verify within 15 seconds';
}
