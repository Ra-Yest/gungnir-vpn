import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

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

  static AppLocalizations of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations)!;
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
  static const List<Locale> supportedLocales = <Locale>[Locale('ru')];

  /// Application title
  ///
  /// In ru, this message translates to:
  /// **'Gungnir VPN'**
  String get appTitle;

  /// Navigation label for Home screen
  ///
  /// In ru, this message translates to:
  /// **'Главная'**
  String get navHome;

  /// Navigation label for Servers screen
  ///
  /// In ru, this message translates to:
  /// **'Серверы'**
  String get navServers;

  /// Navigation label for Rules screen
  ///
  /// In ru, this message translates to:
  /// **'Правила'**
  String get navRules;

  /// Navigation label for Zapret screen (Windows)
  ///
  /// In ru, this message translates to:
  /// **'Zapret'**
  String get navZapret;

  /// Navigation label for Diagnostics and Timeline screen
  ///
  /// In ru, this message translates to:
  /// **'Проверка'**
  String get navDiagnostics;

  /// Navigation label for Settings screen
  ///
  /// In ru, this message translates to:
  /// **'Настройки'**
  String get navSettings;

  /// Primary CTA button label when VPN is idle
  ///
  /// In ru, this message translates to:
  /// **'Подключить'**
  String get actionConnect;

  /// Primary CTA button label when VPN is active
  ///
  /// In ru, this message translates to:
  /// **'Отключить'**
  String get actionDisconnect;

  /// Cancel action button label
  ///
  /// In ru, this message translates to:
  /// **'Отмена'**
  String get actionCancel;

  /// Retry action button label
  ///
  /// In ru, this message translates to:
  /// **'Повторить'**
  String get actionRetry;

  /// Confirm action button label
  ///
  /// In ru, this message translates to:
  /// **'Подтвердить'**
  String get actionConfirm;

  /// Close action button label
  ///
  /// In ru, this message translates to:
  /// **'Закрыть'**
  String get actionClose;

  /// Show details action label
  ///
  /// In ru, this message translates to:
  /// **'Подробнее'**
  String get actionDetails;

  /// Renew subscription button label
  ///
  /// In ru, this message translates to:
  /// **'Продлить'**
  String get actionRenew;

  /// Refresh subscription or data button label
  ///
  /// In ru, this message translates to:
  /// **'Обновить'**
  String get actionRefresh;

  /// Status title when tunnel is verified
  ///
  /// In ru, this message translates to:
  /// **'VPN включён'**
  String get statusVpnOn;

  /// Status title when VPN is idle
  ///
  /// In ru, this message translates to:
  /// **'VPN выключен'**
  String get statusVpnOff;

  /// Status title while starting tunnel
  ///
  /// In ru, this message translates to:
  /// **'Подключаюсь…'**
  String get statusConnecting;

  /// Status title before Phase 2 channel check finishes
  ///
  /// In ru, this message translates to:
  /// **'Подключено'**
  String get statusConnectedUnverified;

  /// Subtitle while Phase 2 channel verification runs
  ///
  /// In ru, this message translates to:
  /// **'Проверяю канал…'**
  String get statusCheckingChannel;

  /// Status title while applying new configuration
  ///
  /// In ru, this message translates to:
  /// **'Применяю настройки…'**
  String get statusApplying;

  /// Status title when connection is degraded
  ///
  /// In ru, this message translates to:
  /// **'Связь нестабильна'**
  String get statusDegraded;

  /// Status title while switching server
  ///
  /// In ru, this message translates to:
  /// **'Меняю сервер'**
  String get statusSwitching;

  /// Status title when device is offline
  ///
  /// In ru, this message translates to:
  /// **'Нет сети'**
  String get statusOffline;

  /// Status title when system is suspended
  ///
  /// In ru, this message translates to:
  /// **'Пауза'**
  String get statusSuspended;

  /// Status title while stopping tunnel
  ///
  /// In ru, this message translates to:
  /// **'Отключаюсь…'**
  String get statusStopping;

  /// Status title on core fault
  ///
  /// In ru, this message translates to:
  /// **'Не удалось запустить'**
  String get statusFault;

  /// Tray menu item to show main window
  ///
  /// In ru, this message translates to:
  /// **'Открыть окно'**
  String get trayShowWindow;

  /// Tray menu item to exit UI while keeping service running
  ///
  /// In ru, this message translates to:
  /// **'Выход из UI'**
  String get trayExitUi;

  /// Fallback placeholder text for an unconfigured route
  ///
  /// In ru, this message translates to:
  /// **'Раздел «{route}» скоро появится'**
  String routePlaceholder(String route);

  /// Russian pluralized remaining subscription days
  ///
  /// In ru, this message translates to:
  /// **'{count, plural, =0{Истекает сегодня} one{Остался {count} день} few{Осталось {count} дня} many{Осталось {count} дней} other{Осталось {count} дней}}'**
  String daysRemaining(int count);

  /// Russian pluralized server count
  ///
  /// In ru, this message translates to:
  /// **'{count, plural, =0{Нет серверов} one{{count} сервер} few{{count} сервера} many{{count} серверов} other{{count} серверов}}'**
  String serversCount(int count);

  /// Russian pluralized failover probe progress
  ///
  /// In ru, this message translates to:
  /// **'{checked, plural, one{Проверен {checked} из {total}} few{Проверено {checked} из {total}} many{Проверено {checked} из {total}} other{Проверено {checked} из {total}}}'**
  String failoverProgress(int checked, int total);

  /// Russian pluralized seconds count
  ///
  /// In ru, this message translates to:
  /// **'{count, plural, one{{count} секунда} few{{count} секунды} many{{count} секунд} other{{count} секунд}}'**
  String secondsCount(int count);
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
      <String>['ru'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'ru':
      return AppLocalizationsRu();
  }

  throw FlutterError(
      'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
      'an issue with the localizations generation tool. Please file an issue '
      'on GitHub with a reproducible sample app and the gen-l10n configuration '
      'that was used.');
}
