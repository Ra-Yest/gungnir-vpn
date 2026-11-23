import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_ru.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'l10n/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
      : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations? of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations);
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
    delegate,
    GlobalMaterialLocalizations.delegate,
    GlobalCupertinoLocalizations.delegate,
    GlobalWidgetsLocalizations.delegate,
  ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('ru')
  ];

  /// Application title
  ///
  /// In en, this message translates to:
  /// **'Gungnir VPN'**
  String get appTitle;

  /// Status text when VPN is actively connected
  ///
  /// In en, this message translates to:
  /// **'VPN connected'**
  String get statusConnected;

  /// Status text when VPN is idle/disconnected
  ///
  /// In en, this message translates to:
  /// **'VPN disconnected'**
  String get statusDisconnected;

  /// Status text when VPN is establishing connection
  ///
  /// In en, this message translates to:
  /// **'Connecting...'**
  String get statusConnecting;

  /// Status text when VPN is shutting down
  ///
  /// In en, this message translates to:
  /// **'Disconnecting...'**
  String get statusDisconnecting;

  /// Status text when VPN is reconnecting
  ///
  /// In en, this message translates to:
  /// **'Reconnecting...'**
  String get statusReconnecting;

  /// Status text when new configuration is being applied
  ///
  /// In en, this message translates to:
  /// **'Applying configuration...'**
  String get statusApplying;

  /// Status text when connection quality is degraded
  ///
  /// In en, this message translates to:
  /// **'Connection degraded'**
  String get statusDegraded;

  /// Status text when an action is required from user
  ///
  /// In en, this message translates to:
  /// **'Attention required'**
  String get statusAttention;

  /// Status text when a fault occurred
  ///
  /// In en, this message translates to:
  /// **'Connection fault'**
  String get statusFault;

  /// Days remaining until subscription expires
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{Subscription expired} =1{1 day remaining} other{{count} days remaining}}'**
  String daysRemaining(int count);

  /// Count of available VPN servers
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{No servers} =1{1 server} other{{count} servers}}'**
  String serversCount(int count);

  /// Count of connected devices for HWID limit
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{No devices} =1{1 device} other{{count} devices}}'**
  String devicesCount(int count);

  /// Ping latency display
  ///
  /// In en, this message translates to:
  /// **'{ms} ms'**
  String latencyMs(int ms);

  /// Masking text for IP in Streamer Mode
  ///
  /// In en, this message translates to:
  /// **'Hidden in Streamer Mode'**
  String get streamerModeMasked;

  /// Tooltip/label for streamer mode toggle
  ///
  /// In en, this message translates to:
  /// **'Toggle Streamer Mode'**
  String get streamerModeToggle;

  /// Connect button label
  ///
  /// In en, this message translates to:
  /// **'Connect'**
  String get actionConnect;

  /// Disconnect button label
  ///
  /// In en, this message translates to:
  /// **'Disconnect'**
  String get actionDisconnect;

  /// Cancel button label
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get actionCancel;

  /// Retry button label
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get actionRetry;

  /// Renew subscription button label
  ///
  /// In en, this message translates to:
  /// **'Renew'**
  String get actionRenew;

  /// Details button label
  ///
  /// In en, this message translates to:
  /// **'Details'**
  String get actionDetails;

  /// Settings button label
  ///
  /// In en, this message translates to:
  /// **'Settings'**
  String get actionSettings;

  /// Servers button label
  ///
  /// In en, this message translates to:
  /// **'Servers'**
  String get actionServers;

  /// Rules button label
  ///
  /// In en, this message translates to:
  /// **'Rules'**
  String get actionRules;

  /// Diagnostics button label
  ///
  /// In en, this message translates to:
  /// **'Diagnostics'**
  String get actionDiagnostics;

  /// Copy button label
  ///
  /// In en, this message translates to:
  /// **'Copy'**
  String get actionCopy;

  /// Close button label
  ///
  /// In en, this message translates to:
  /// **'Close'**
  String get actionClose;

  /// Open account button label
  ///
  /// In en, this message translates to:
  /// **'Open account'**
  String get actionOpenCabinet;

  /// Choose server button label
  ///
  /// In en, this message translates to:
  /// **'Choose server'**
  String get actionChooseServer;

  /// Switch server button label
  ///
  /// In en, this message translates to:
  /// **'Switch server'**
  String get actionSwitchServer;

  /// Reconnect button label
  ///
  /// In en, this message translates to:
  /// **'Reconnect'**
  String get actionReconnect;

  /// Grant VPN permission button label
  ///
  /// In en, this message translates to:
  /// **'Grant permission'**
  String get actionGrantPermission;

  /// Show details button label
  ///
  /// In en, this message translates to:
  /// **'Show details'**
  String get actionShowDetails;

  /// Reinstall application button label
  ///
  /// In en, this message translates to:
  /// **'Reinstall'**
  String get actionReinstall;

  /// Send diagnostics report button label
  ///
  /// In en, this message translates to:
  /// **'Send report'**
  String get actionSendReport;

  /// Open DNS settings button label
  ///
  /// In en, this message translates to:
  /// **'Open DNS settings'**
  String get actionOpenDnsSettings;

  /// Contact support button label
  ///
  /// In en, this message translates to:
  /// **'Contact support'**
  String get actionContactSupport;

  /// Disable Kill-Switch button label
  ///
  /// In en, this message translates to:
  /// **'Disable Kill-Switch'**
  String get actionDisableKillswitch;

  /// Home navigation label
  ///
  /// In en, this message translates to:
  /// **'Home'**
  String get navHome;

  /// Servers navigation label
  ///
  /// In en, this message translates to:
  /// **'Servers'**
  String get navServers;

  /// Rules navigation label
  ///
  /// In en, this message translates to:
  /// **'Rules'**
  String get navRules;

  /// Zapret navigation label
  ///
  /// In en, this message translates to:
  /// **'Zapret'**
  String get navZapret;

  /// Diagnostics navigation label
  ///
  /// In en, this message translates to:
  /// **'Diagnostics'**
  String get navDiagnostics;

  /// Settings navigation label
  ///
  /// In en, this message translates to:
  /// **'Settings'**
  String get navSettings;

  /// Subscription profile header label
  ///
  /// In en, this message translates to:
  /// **'Subscription'**
  String get subscriptionProfile;

  /// Traffic usage label
  ///
  /// In en, this message translates to:
  /// **'Traffic'**
  String get usageTraffic;

  /// Download speed label
  ///
  /// In en, this message translates to:
  /// **'Download'**
  String get speedDownload;

  /// Upload speed label
  ///
  /// In en, this message translates to:
  /// **'Upload'**
  String get speedUpload;

  /// Title for NET_DOWN reason
  ///
  /// In en, this message translates to:
  /// **'No internet connection'**
  String get reasonNetDownTitle;

  /// Hint for NET_DOWN reason
  ///
  /// In en, this message translates to:
  /// **'Check your Wi-Fi or mobile data connection'**
  String get reasonNetDownHint;

  /// Title for NODE_STALL_16KB reason
  ///
  /// In en, this message translates to:
  /// **'ISP is dropping the connection'**
  String get reasonNodeStall16kbTitle;

  /// Hint for NODE_STALL_16KB reason
  ///
  /// In en, this message translates to:
  /// **'Known throttling pattern detected. Switching to another server'**
  String get reasonNodeStall16kbHint;

  /// Title for DEAD_PIPE reason
  ///
  /// In en, this message translates to:
  /// **'No response from server'**
  String get reasonDeadPipeTitle;

  /// Hint for DEAD_PIPE reason
  ///
  /// In en, this message translates to:
  /// **'The server accepts requests but returns no data'**
  String get reasonDeadPipeHint;

  /// Title for NODE_TIMEOUT reason
  ///
  /// In en, this message translates to:
  /// **'Server timed out'**
  String get reasonNodeTimeoutTitle;

  /// Hint for NODE_TIMEOUT reason
  ///
  /// In en, this message translates to:
  /// **'Trying the next available server'**
  String get reasonNodeTimeoutHint;

  /// Title for DNS_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Cannot resolve server address'**
  String get reasonDnsFailTitle;

  /// Hint for DNS_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Your ISP DNS may be intercepted or unavailable'**
  String get reasonDnsFailHint;

  /// Title for SUB_FETCH_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Subscription update failed'**
  String get reasonSubFetchFailTitle;

  /// Hint for SUB_FETCH_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Using the previously saved copy'**
  String get reasonSubFetchFailHint;

  /// Title for SUB_EXPIRED reason
  ///
  /// In en, this message translates to:
  /// **'Subscription expired'**
  String get reasonSubExpiredTitle;

  /// Hint for SUB_EXPIRED reason
  ///
  /// In en, this message translates to:
  /// **'Renew it in your provider account'**
  String get reasonSubExpiredHint;

  /// Title for SUB_QUOTA reason
  ///
  /// In en, this message translates to:
  /// **'Traffic quota reached'**
  String get reasonSubQuotaTitle;

  /// Hint for SUB_QUOTA reason
  ///
  /// In en, this message translates to:
  /// **'Your subscription data limit has been used up'**
  String get reasonSubQuotaHint;

  /// Title for SUB_STUB reason
  ///
  /// In en, this message translates to:
  /// **'Subscription is not supported here'**
  String get reasonSubStubTitle;

  /// Hint for SUB_STUB reason
  ///
  /// In en, this message translates to:
  /// **'Provider returned a restricted entry. HWID or provider approval may be required'**
  String get reasonSubStubHint;

  /// Title for HWID_LIMIT reason
  ///
  /// In en, this message translates to:
  /// **'Device limit reached'**
  String get reasonHwidLimitTitle;

  /// Hint for HWID_LIMIT reason
  ///
  /// In en, this message translates to:
  /// **'Free up a device slot in your provider account (device details below)'**
  String get reasonHwidLimitHint;

  /// Title for CONFIG_INVALID reason
  ///
  /// In en, this message translates to:
  /// **'Configuration rejected'**
  String get reasonConfigInvalidTitle;

  /// Hint for CONFIG_INVALID reason
  ///
  /// In en, this message translates to:
  /// **'The subscription arrived in an unexpected format'**
  String get reasonConfigInvalidHint;

  /// Title for CORE_CRASH reason
  ///
  /// In en, this message translates to:
  /// **'VPN core stopped unexpectedly'**
  String get reasonCoreCrashTitle;

  /// Hint for CORE_CRASH reason
  ///
  /// In en, this message translates to:
  /// **'See details in the diagnostic report'**
  String get reasonCoreCrashHint;

  /// Title for TUN_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Failed to create tunnel'**
  String get reasonTunFailTitle;

  /// Hint for TUN_FAIL reason
  ///
  /// In en, this message translates to:
  /// **'Check service permissions and tunnel driver'**
  String get reasonTunFailHint;

  /// Title for WINTUN_MISSING reason
  ///
  /// In en, this message translates to:
  /// **'Tunnel driver missing'**
  String get reasonWintunMissingTitle;

  /// Hint for WINTUN_MISSING reason
  ///
  /// In en, this message translates to:
  /// **'Reinstall Gungnir VPN to restore wintun.dll'**
  String get reasonWintunMissingHint;

  /// Title for PERM_VPN_DENIED reason
  ///
  /// In en, this message translates to:
  /// **'VPN permission denied'**
  String get reasonPermVpnDeniedTitle;

  /// Hint for PERM_VPN_DENIED reason
  ///
  /// In en, this message translates to:
  /// **'Gungnir VPN requires system VPN permission to connect'**
  String get reasonPermVpnDeniedHint;

  /// Title for REVOKED_BY_SYSTEM reason
  ///
  /// In en, this message translates to:
  /// **'Another app took over VPN'**
  String get reasonRevokedBySystemTitle;

  /// Hint for REVOKED_BY_SYSTEM reason
  ///
  /// In en, this message translates to:
  /// **'Android allows only one active VPN at a time'**
  String get reasonRevokedBySystemHint;

  /// Title for KILLSWITCH_ACTIVE reason
  ///
  /// In en, this message translates to:
  /// **'Internet blocked by Kill-Switch'**
  String get reasonKillswitchActiveTitle;

  /// Hint for KILLSWITCH_ACTIVE reason
  ///
  /// In en, this message translates to:
  /// **'The core stopped while kill-switch protection is active'**
  String get reasonKillswitchActiveHint;

  /// Title for ROLLBACK_APPLIED reason
  ///
  /// In en, this message translates to:
  /// **'Restored previous configuration'**
  String get reasonRollbackAppliedTitle;

  /// Hint for ROLLBACK_APPLIED reason
  ///
  /// In en, this message translates to:
  /// **'The new settings did not verify within 15 seconds'**
  String get reasonRollbackAppliedHint;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'ru'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
    case 'ru':
      return AppLocalizationsRu();
  }

  throw FlutterError(
      'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
      'an issue with the localizations generation tool. Please file an issue '
      'on GitHub with a reproducible sample app and the gen-l10n configuration '
      'that was used.');
}
