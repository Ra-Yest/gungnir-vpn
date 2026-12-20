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

  /// Action button label to add a subscription via onboarding wizard
  ///
  /// In ru, this message translates to:
  /// **'Добавить подписку'**
  String get actionAddSubscription;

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

  /// Semantic custom action on ConnectOrb to toggle VPN
  ///
  /// In ru, this message translates to:
  /// **'Переключить VPN'**
  String get orbActionToggle;

  /// Semantic custom action on ConnectOrb to pick a server
  ///
  /// In ru, this message translates to:
  /// **'Выбрать сервер'**
  String get orbActionSelectServer;

  /// Semantic label announcing ConnectOrb state
  ///
  /// In ru, this message translates to:
  /// **'Состояние VPN: {state}'**
  String orbStateLabel(String state);

  /// Attribution note for geo-IP country and IP
  ///
  /// In ru, this message translates to:
  /// **'по данным геолокации'**
  String get geoAttributionNote;

  /// Semantic label for IP toggle when Streamer Mode is active
  ///
  /// In ru, this message translates to:
  /// **'Режим стримера включён, нажмите чтобы показать IP'**
  String get streamerModeOnLabel;

  /// Semantic label for IP toggle when Streamer Mode is off
  ///
  /// In ru, this message translates to:
  /// **'Нажмите чтобы скрыть IP (режим стримера)'**
  String get streamerModeOffLabel;

  /// Exit point summary line in LeakCard
  ///
  /// In ru, this message translates to:
  /// **'Выход: {location}'**
  String leakExitPoint(String location);

  /// Previous IP segment in LeakCard
  ///
  /// In ru, this message translates to:
  /// **'раньше {ip}'**
  String leakPreviousIp(String ip);

  /// DNS resolver line in LeakCard
  ///
  /// In ru, this message translates to:
  /// **'DNS-резолвер: {dns}'**
  String leakDnsResolver(String dns);

  /// Header title in LeakCard
  ///
  /// In ru, this message translates to:
  /// **'Проверка точки выхода'**
  String get leakCardTitle;

  /// Shown in LeakCard before Phase 2 finishes
  ///
  /// In ru, this message translates to:
  /// **'Проверка канала выполняется…'**
  String get leakUnverified;

  /// Semantic hint on NodeChip
  ///
  /// In ru, this message translates to:
  /// **'Открыть список серверов'**
  String get nodeChipSelectHint;

  /// Auto pool server label
  ///
  /// In ru, this message translates to:
  /// **'Авто'**
  String get nodeAutoLabel;

  /// Latency value in milliseconds
  ///
  /// In ru, this message translates to:
  /// **'{ms} мс'**
  String latencyMs(int ms);

  /// Placeholder when latency is unavailable
  ///
  /// In ru, this message translates to:
  /// **'—'**
  String get latencyUnavailable;

  /// Label for VPN traffic speed tile
  ///
  /// In ru, this message translates to:
  /// **'VPN'**
  String get speedVpnLabel;

  /// Label for Direct traffic speed tile
  ///
  /// In ru, this message translates to:
  /// **'Direct'**
  String get speedDirectLabel;

  /// Speed in bytes per second
  ///
  /// In ru, this message translates to:
  /// **'{value} Б/с'**
  String speedBps(String value);

  /// Speed in kilobytes per second
  ///
  /// In ru, this message translates to:
  /// **'{value} КБ/с'**
  String speedKbps(String value);

  /// Speed in megabytes per second
  ///
  /// In ru, this message translates to:
  /// **'{value} МБ/с'**
  String speedMbps(String value);

  /// Speed in gigabytes per second
  ///
  /// In ru, this message translates to:
  /// **'{value} ГБ/с'**
  String speedGbps(String value);

  /// Semantic label for download speed
  ///
  /// In ru, this message translates to:
  /// **'Загрузка'**
  String get speedDownloadLabel;

  /// Semantic label for upload speed
  ///
  /// In ru, this message translates to:
  /// **'Отдача'**
  String get speedUploadLabel;

  /// Section label in UsageBar
  ///
  /// In ru, this message translates to:
  /// **'Подписка'**
  String get subscriptionLabel;

  /// Label when subscription is expired
  ///
  /// In ru, this message translates to:
  /// **'Подписка закончилась'**
  String get subscriptionExpired;

  /// Label when <24h remain and subscription is not expired
  ///
  /// In ru, this message translates to:
  /// **'< 1 дн.'**
  String get subscriptionLessThanDay;

  /// Label when <24h remain with remaining hours
  ///
  /// In ru, this message translates to:
  /// **'< 1 дн. ({hours} ч)'**
  String subscriptionLessThanDayWithHours(int hours);

  /// Infinity symbol for unlimited traffic quota
  ///
  /// In ru, this message translates to:
  /// **'∞'**
  String get subscriptionUnlimitedSymbol;

  /// Semantic label for unlimited traffic quota
  ///
  /// In ru, this message translates to:
  /// **'Безлимит (∞)'**
  String get subscriptionUnlimitedLabel;

  /// Traffic volume in bytes
  ///
  /// In ru, this message translates to:
  /// **'{value} Б'**
  String dataBytes(String value);

  /// Traffic volume in kilobytes
  ///
  /// In ru, this message translates to:
  /// **'{value} КБ'**
  String dataKilobytes(String value);

  /// Traffic volume in megabytes
  ///
  /// In ru, this message translates to:
  /// **'{value} МБ'**
  String dataMegabytes(String value);

  /// Traffic volume in gigabytes
  ///
  /// In ru, this message translates to:
  /// **'{value} ГБ'**
  String dataGigabytes(String value);

  /// Traffic volume in terabytes
  ///
  /// In ru, this message translates to:
  /// **'{value} ТБ'**
  String dataTerabytes(String value);

  /// Heading for AnnounceBanner
  ///
  /// In ru, this message translates to:
  /// **'Объявление провайдера'**
  String get announceTitle;

  /// Dismiss button tooltip on AnnounceBanner
  ///
  /// In ru, this message translates to:
  /// **'Скрыть объявление'**
  String get announceDismissTooltip;

  /// Dismiss button tooltip on InlineNotice
  ///
  /// In ru, this message translates to:
  /// **'Скрыть уведомление'**
  String get noticeDismissTooltip;

  /// Section title for HWID device info in ReasonCard
  ///
  /// In ru, this message translates to:
  /// **'Данные устройства'**
  String get deviceDetailsHeading;

  /// Device model label in ReasonCard
  ///
  /// In ru, this message translates to:
  /// **'Модель'**
  String get deviceModelLabel;

  /// Device OS label in ReasonCard
  ///
  /// In ru, this message translates to:
  /// **'Система'**
  String get deviceOsLabel;

  /// HWID label in ReasonCard
  ///
  /// In ru, this message translates to:
  /// **'HWID'**
  String get deviceHwidLabel;

  /// Copy HWID button label in ReasonCard
  ///
  /// In ru, this message translates to:
  /// **'Копировать HWID'**
  String get copyHwidLabel;

  /// Confirmation text after copying masked HWID
  ///
  /// In ru, this message translates to:
  /// **'HWID скопирован'**
  String get hwidCopiedNotice;

  /// Fallback message when Timeline has no events
  ///
  /// In ru, this message translates to:
  /// **'Событий пока нет'**
  String get timelineEmpty;

  /// Step duration in milliseconds
  ///
  /// In ru, this message translates to:
  /// **'{ms} мс'**
  String stepDurationMs(int ms);

  /// Step duration in seconds
  ///
  /// In ru, this message translates to:
  /// **'{seconds} с'**
  String stepDurationSec(String seconds);

  /// StepList status pending
  ///
  /// In ru, this message translates to:
  /// **'Ожидание'**
  String get stepStatusPending;

  /// StepList status running
  ///
  /// In ru, this message translates to:
  /// **'Выполняется'**
  String get stepStatusRunning;

  /// StepList status passed
  ///
  /// In ru, this message translates to:
  /// **'Готово'**
  String get stepStatusPassed;

  /// StepList status warning
  ///
  /// In ru, this message translates to:
  /// **'Предупреждение'**
  String get stepStatusWarning;

  /// StepList status failed
  ///
  /// In ru, this message translates to:
  /// **'Ошибка'**
  String get stepStatusFailed;

  /// StepList status cancelled
  ///
  /// In ru, this message translates to:
  /// **'Отменено'**
  String get stepStatusCancelled;

  /// Total elapsed label in StepList
  ///
  /// In ru, this message translates to:
  /// **'Время: {duration}'**
  String stepElapsedTotal(String duration);

  /// Status title while probing servers before connect
  ///
  /// In ru, this message translates to:
  /// **'Выбираю сервер…'**
  String get statusProbing;

  /// Subtitle while probing servers without progress count
  ///
  /// In ru, this message translates to:
  /// **'Проверяю доступность серверов…'**
  String get statusProbingSubtitle;

  /// Subtitle while core is starting
  ///
  /// In ru, this message translates to:
  /// **'Запускаю туннель'**
  String get statusStartingSubtitle;

  /// Subtitle while applying live settings
  ///
  /// In ru, this message translates to:
  /// **'Проверяю соединение'**
  String get statusApplyingSubtitle;

  /// Status title while rolling back settings after 15s timeout
  ///
  /// In ru, this message translates to:
  /// **'Откат настроек…'**
  String get statusRollback;

  /// Subtitle while rolling back settings
  ///
  /// In ru, this message translates to:
  /// **'Возвращаю прошлую конфигурацию'**
  String get statusRollbackSubtitle;

  /// Status title while verifying restored or switched tunnel
  ///
  /// In ru, this message translates to:
  /// **'Проверяю соединение…'**
  String get statusVerifying;

  /// Subtitle when connection is degraded
  ///
  /// In ru, this message translates to:
  /// **'Переключаюсь на другой сервер…'**
  String get statusDegradedSubtitle;

  /// Subtitle showing previous and next server during switch
  ///
  /// In ru, this message translates to:
  /// **'Был {fromServer}, будет {toServer}'**
  String statusSwitchingFromTo(String fromServer, String toServer);

  /// Fallback subtitle while switching server
  ///
  /// In ru, this message translates to:
  /// **'Переключаюсь на новый сервер…'**
  String get statusSwitchingSubtitle;

  /// Status title during Quarantine or Failover search
  ///
  /// In ru, this message translates to:
  /// **'Ищу рабочий сервер'**
  String get statusFailoverSearch;

  /// Subtitle during Quarantine without probe totals
  ///
  /// In ru, this message translates to:
  /// **'Подбираю запасной маршрут…'**
  String get statusQuarantineSubtitle;

  /// Subtitle when device is offline
  ///
  /// In ru, this message translates to:
  /// **'Подключусь, когда сеть появится'**
  String get statusOfflineSubtitle;

  /// Subtitle when OS resumed from sleep
  ///
  /// In ru, this message translates to:
  /// **'Компьютер спал, восстанавливаю'**
  String get statusSuspendedSubtitle;

  /// Subtitle in Fault state
  ///
  /// In ru, this message translates to:
  /// **'{reason} · Показать детали'**
  String statusFaultSubtitle(String reason);

  /// Subtitle in Idle state showing the last used server
  ///
  /// In ru, this message translates to:
  /// **'Последний сервер: {server}'**
  String homeLastServer(String server);

  /// Label shown in NodeChip when no server is selected
  ///
  /// In ru, this message translates to:
  /// **'Сервер не выбран'**
  String get homeNoServerSelected;

  /// VPN connection mode label
  ///
  /// In ru, this message translates to:
  /// **'VPN'**
  String get modeVpn;

  /// Zapret connection mode label
  ///
  /// In ru, this message translates to:
  /// **'Zapret'**
  String get modeZapret;

  /// Hybrid connection mode label
  ///
  /// In ru, this message translates to:
  /// **'Гибрид'**
  String get modeHybrid;

  /// Semantic label for Windows connection mode switcher
  ///
  /// In ru, this message translates to:
  /// **'Режим работы'**
  String get modeSwitcherLabel;

  /// Default profile chip label before subscription loads
  ///
  /// In ru, this message translates to:
  /// **'Мой провайдер'**
  String get homeDefaultProfile;

  /// Subtitle when no subscription is configured
  ///
  /// In ru, this message translates to:
  /// **'Подписка не добавлена'**
  String get homeNoSubscription;

  /// Banner subtitle on HomeScreen when no active subscription exists
  ///
  /// In ru, this message translates to:
  /// **'Добавьте ссылку подписки, чтобы загрузить серверы и подключиться'**
  String get homeAddSubscriptionBannerSubtitle;

  /// Tooltip for profile selector chip
  ///
  /// In ru, this message translates to:
  /// **'Информация о подписке'**
  String get homeProfileChipTooltip;

  /// Tooltip for settings icon button on Home
  ///
  /// In ru, this message translates to:
  /// **'Открыть настройки'**
  String get homeSettingsTooltip;

  /// Semantic label for compact single-line VPN speed
  ///
  /// In ru, this message translates to:
  /// **'Скорость VPN'**
  String get homeVpnSpeedLabel;

  /// Shortcut button label for Rules screen
  ///
  /// In ru, this message translates to:
  /// **'Правила'**
  String get homeShortcutRules;

  /// Shortcut button label for Diagnostics check screen
  ///
  /// In ru, this message translates to:
  /// **'Проверка'**
  String get homeShortcutCheck;

  /// Empty state subtitle in wide split Servers panel
  ///
  /// In ru, this message translates to:
  /// **'Серверы появятся после загрузки подписки'**
  String get homeServersPanelEmpty;

  /// Button label to open full Servers screen from split panel
  ///
  /// In ru, this message translates to:
  /// **'Все серверы'**
  String get homeServersOpenAll;

  /// Title of subscription details bottom sheet
  ///
  /// In ru, this message translates to:
  /// **'Подписка'**
  String get homeSubscriptionSheetTitle;

  /// Last subscription update timestamp
  ///
  /// In ru, this message translates to:
  /// **'Обновлено: {date}'**
  String homeLastUpdatedLabel(String date);

  /// Open provider web cabinet button
  ///
  /// In ru, this message translates to:
  /// **'Кабинет'**
  String get homeOpenCabinet;

  /// Open provider support link button
  ///
  /// In ru, this message translates to:
  /// **'Поддержка'**
  String get homeOpenSupport;

  /// Generic inline error prefix
  ///
  /// In ru, this message translates to:
  /// **'Ошибка: {message}'**
  String homeErrorPrefix(String message);

  /// Title for details dialog on Home screen
  ///
  /// In ru, this message translates to:
  /// **'Подробности'**
  String get homeDetailsDialogTitle;

  /// Notice when external URL is copied to clipboard
  ///
  /// In ru, this message translates to:
  /// **'Ссылка скопирована: {url}'**
  String homeUrlCopiedNotice(String url);

  /// Hint text for server search input
  ///
  /// In ru, this message translates to:
  /// **'Поиск по названию или стране'**
  String get serversSearchHint;

  /// Filter chip label showing all servers
  ///
  /// In ru, this message translates to:
  /// **'Все'**
  String get serversFilterAll;

  /// Filter chip label showing favorite servers only
  ///
  /// In ru, this message translates to:
  /// **'Избранные'**
  String get serversFilterFavorites;

  /// Section header for pinned Auto pool card
  ///
  /// In ru, this message translates to:
  /// **'Автовыбор'**
  String get serversPinnedAutoSection;

  /// Section header for recently used servers
  ///
  /// In ru, this message translates to:
  /// **'Недавние'**
  String get serversRecentSection;

  /// Section header for server list when ungrouped
  ///
  /// In ru, this message translates to:
  /// **'Все серверы'**
  String get serversAllSection;

  /// Collapsible section header for stub entries
  ///
  /// In ru, this message translates to:
  /// **'Заглушки провайдера ({count})'**
  String serversStubSection(int count);

  /// Title when server list is empty
  ///
  /// In ru, this message translates to:
  /// **'Нет серверов'**
  String get serversEmptyTitle;

  /// Subtitle when server list is empty
  ///
  /// In ru, this message translates to:
  /// **'Добавьте или обновите подписку, чтобы загрузить список серверов'**
  String get serversEmptySubtitle;

  /// Title when search or favorites filter matches zero servers
  ///
  /// In ru, this message translates to:
  /// **'Ничего не найдено'**
  String get serversSearchEmptyTitle;

  /// Subtitle when search or favorites filter matches zero servers
  ///
  /// In ru, this message translates to:
  /// **'Попробуйте изменить запрос или сбросить фильтр избранного'**
  String get serversSearchEmptySubtitle;

  /// Action button to clear search and favorites filter
  ///
  /// In ru, this message translates to:
  /// **'Сбросить фильтры'**
  String get serversResetFilters;

  /// Button label to start batch ping for servers
  ///
  /// In ru, this message translates to:
  /// **'Проверить пинг'**
  String get serversPingAll;

  /// Progress text during batch ping
  ///
  /// In ru, this message translates to:
  /// **'Проверка пинга: {completed} из {total}'**
  String serversPingProgress(int completed, int total);

  /// Indicator explaining ping runs while tunnel is active
  ///
  /// In ru, this message translates to:
  /// **'Пинг через активный туннель'**
  String get serversPingActiveTunnelHint;

  /// Badge showing active network fingerprint for cached pings
  ///
  /// In ru, this message translates to:
  /// **'Кэш пинга · {network}'**
  String serversPingCachedHint(String network);

  /// Tooltip for adding server to favorites
  ///
  /// In ru, this message translates to:
  /// **'Добавить в избранное'**
  String get serversAddFavoriteTooltip;

  /// Tooltip for removing server from favorites
  ///
  /// In ru, this message translates to:
  /// **'Убрать из избранного'**
  String get serversRemoveFavoriteTooltip;

  /// Node count label on pool cards
  ///
  /// In ru, this message translates to:
  /// **'{count, plural, one{{count} узел} few{{count} узла} many{{count} узлов} other{{count} узлов}}'**
  String serversNodeCount(int count);

  /// Fallback country group name when country code is empty
  ///
  /// In ru, this message translates to:
  /// **'Другие'**
  String get serversCountryOther;

  /// Badge label for provider stub entry
  ///
  /// In ru, this message translates to:
  /// **'Заглушка'**
  String get serversStubBadge;

  /// Label for traffic ring in subscription sheet
  ///
  /// In ru, this message translates to:
  /// **'Трафик'**
  String get subscriptionTrafficLabel;

  /// Delete subscription button label
  ///
  /// In ru, this message translates to:
  /// **'Удалить'**
  String get subscriptionDeleteButton;

  /// Button label inside SubscriptionSheet to add or replace subscription via onboarding
  ///
  /// In ru, this message translates to:
  /// **'Добавить / сменить подписку'**
  String get subscriptionChangeButton;

  /// Confirmation title before deleting subscription
  ///
  /// In ru, this message translates to:
  /// **'Удалить подписку?'**
  String get subscriptionDeleteConfirmTitle;

  /// Confirmation message before deleting subscription
  ///
  /// In ru, this message translates to:
  /// **'Профиль и список серверов этой подписки будут удалены с устройства.'**
  String get subscriptionDeleteConfirmMessage;

  /// Warning text in ConfirmSheet when deleting subscription
  ///
  /// In ru, this message translates to:
  /// **'После удаления потребуется повторно импортировать ссылку подписки.'**
  String get subscriptionDeleteConfirmWarning;

  /// Section title for HWID info in subscription sheet
  ///
  /// In ru, this message translates to:
  /// **'Устройство (HWID)'**
  String get subscriptionDeviceSectionTitle;

  /// HWID status badge when active
  ///
  /// In ru, this message translates to:
  /// **'Активен'**
  String get subscriptionHwidStatusActive;

  /// HWID status badge when inactive
  ///
  /// In ru, this message translates to:
  /// **'Не активен'**
  String get subscriptionHwidStatusInactive;

  /// HWID status badge when device limit reached
  ///
  /// In ru, this message translates to:
  /// **'Достигнут лимит устройств'**
  String get subscriptionHwidStatusLimitReached;

  /// HWID status badge when provider returned not supported
  ///
  /// In ru, this message translates to:
  /// **'Не поддерживается провайдером'**
  String get subscriptionHwidStatusNotSupported;

  /// HWID device limit count label
  ///
  /// In ru, this message translates to:
  /// **'Лимит: {limit} устр.'**
  String subscriptionHwidLimitValue(int limit);

  /// Note shown when provider enforces always-HWID
  ///
  /// In ru, this message translates to:
  /// **'Провайдер требует обязательный HWID для этой подписки'**
  String get subscriptionHwidAlwaysEnabledNote;

  /// Reset HWID button label
  ///
  /// In ru, this message translates to:
  /// **'Сбросить HWID'**
  String get subscriptionResetHwidButton;

  /// Confirmation title before resetting HWID
  ///
  /// In ru, this message translates to:
  /// **'Сбросить HWID?'**
  String get subscriptionResetHwidTitle;

  /// Confirmation message before resetting HWID
  ///
  /// In ru, this message translates to:
  /// **'Для этого устройства будет сгенерирован новый идентификатор X-HWID.'**
  String get subscriptionResetHwidMessage;

  /// Remnawave slot warning in ConfirmSheet for HWID reset
  ///
  /// In ru, this message translates to:
  /// **'В Remnawave новый X-HWID займёт новый слот устройства, а не освободит старый.'**
  String get subscriptionResetHwidWarning;

  /// Label when subscription has no expiration date
  ///
  /// In ru, this message translates to:
  /// **'Действует бессрочно'**
  String get subscriptionValidUntil;

  /// Top title on Windows onboarding flow
  ///
  /// In ru, this message translates to:
  /// **'Настройка Gungnir VPN'**
  String get onboardingTitle;

  /// Step 1 label in onboarding
  ///
  /// In ru, this message translates to:
  /// **'1. Подписка'**
  String get onboardingStepImport;

  /// Step 2 label in onboarding
  ///
  /// In ru, this message translates to:
  /// **'2. Профиль'**
  String get onboardingStepProfile;

  /// Step 3 label in onboarding
  ///
  /// In ru, this message translates to:
  /// **'3. Доверие'**
  String get onboardingStepTrust;

  /// Step 4 label in onboarding
  ///
  /// In ru, this message translates to:
  /// **'4. Запуск'**
  String get onboardingStepConnect;

  /// Heading for onboarding import step
  ///
  /// In ru, this message translates to:
  /// **'Добавьте подписку'**
  String get onboardingImportHeading;

  /// Subtitle for onboarding import step
  ///
  /// In ru, this message translates to:
  /// **'Вставьте ссылку https://, happ:// или v2raytun:// из буфера обмена или введите вручную.'**
  String get onboardingImportSubtitle;

  /// Text field label for subscription URL in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Ссылка подписки или deep link'**
  String get onboardingUrlLabel;

  /// Text field placeholder for subscription URL in onboarding
  ///
  /// In ru, this message translates to:
  /// **'https://example.com/sub/... или happ://...'**
  String get onboardingUrlHint;

  /// Button to paste URL from clipboard
  ///
  /// In ru, this message translates to:
  /// **'Вставить'**
  String get onboardingPasteClipboard;

  /// Banner title when clipboard contains a subscription URL
  ///
  /// In ru, this message translates to:
  /// **'Найдена ссылка в буфере обмена'**
  String get onboardingClipboardDetected;

  /// Action button on clipboard detection banner
  ///
  /// In ru, this message translates to:
  /// **'Использовать'**
  String get onboardingClipboardUse;

  /// Primary submit button to import subscription URL
  ///
  /// In ru, this message translates to:
  /// **'Загрузить профиль'**
  String get onboardingSubmitUrl;

  /// Validation error for malformed subscription URL
  ///
  /// In ru, this message translates to:
  /// **'Введите корректную ссылку подписки (https://, http://, happ:// или v2raytun://)'**
  String get onboardingInvalidUrlError;

  /// Loading label while importing subscription
  ///
  /// In ru, this message translates to:
  /// **'Загружаем профиль и серверы…'**
  String get onboardingLoadingProfile;

  /// Title when subscription profile is loaded in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Профиль загружен'**
  String get onboardingProfileReadyTitle;

  /// Continue button in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Продолжить'**
  String get onboardingContinue;

  /// Back button in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Назад'**
  String get onboardingBack;

  /// Trust card title in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Что с вашими данными'**
  String get onboardingTrustTitle;

  /// Trust card item 1 title
  ///
  /// In ru, this message translates to:
  /// **'Локальное хранение секретов'**
  String get onboardingTrustLocalTitle;

  /// Trust card item 1 body
  ///
  /// In ru, this message translates to:
  /// **'Ссылка подписки и ключи шифруются на вашем ПК через Windows DPAPI и не передаются сторонним серверам.'**
  String get onboardingTrustLocalBody;

  /// Trust card item 2 title
  ///
  /// In ru, this message translates to:
  /// **'Проверка точки выхода'**
  String get onboardingTrustGeoTitle;

  /// Trust card item 2 body
  ///
  /// In ru, this message translates to:
  /// **'После запуска выполняется короткий запрос через туннель для показа страны и IP выхода. В режиме стримера IP скрывается.'**
  String get onboardingTrustGeoBody;

  /// Trust card item 3 title
  ///
  /// In ru, this message translates to:
  /// **'Приватность логов и отчётов'**
  String get onboardingTrustLogsTitle;

  /// Trust card item 3 body
  ///
  /// In ru, this message translates to:
  /// **'Отправка отчётов о сбоях выключена по умолчанию, а токены и ключи автоматически маскируются.'**
  String get onboardingTrustLogsBody;

  /// Trust card item 4 title
  ///
  /// In ru, this message translates to:
  /// **'Работа в фоне и трее'**
  String get onboardingTrustServiceTitle;

  /// Trust card item 4 body
  ///
  /// In ru, this message translates to:
  /// **'Служба Windows управляет туннелем независимо от окна: закрытие окна сворачивает приложение в системный трей.'**
  String get onboardingTrustServiceBody;

  /// Heading for final onboarding step
  ///
  /// In ru, this message translates to:
  /// **'Первый запуск'**
  String get onboardingFirstConnectTitle;

  /// Subtitle for final onboarding step
  ///
  /// In ru, this message translates to:
  /// **'Нажмите «Подключиться», чтобы проверить маршрут и точку выхода.'**
  String get onboardingFirstConnectSubtitle;

  /// Windows tray hint shown after first connect
  ///
  /// In ru, this message translates to:
  /// **'Совет: при закрытии окна VPN продолжит работать в системном трее Windows.'**
  String get onboardingTrayHint;

  /// Finish onboarding button
  ///
  /// In ru, this message translates to:
  /// **'Перейти на Главную'**
  String get onboardingFinishButton;

  /// Retry button on offline EmptyState in onboarding
  ///
  /// In ru, this message translates to:
  /// **'Проверить снова'**
  String get onboardingRetryOffline;

  /// Skip onboarding button
  ///
  /// In ru, this message translates to:
  /// **'Пропустить'**
  String get onboardingSkipToHome;

  /// Apps tab label on Rules screen
  ///
  /// In ru, this message translates to:
  /// **'Приложения'**
  String get rulesTabApps;

  /// Sites tab label on Rules screen
  ///
  /// In ru, this message translates to:
  /// **'Сайты'**
  String get rulesTabSites;

  /// Mode tab label on Rules screen
  ///
  /// In ru, this message translates to:
  /// **'Режим'**
  String get rulesTabMode;

  /// Heading for app routing policy selector
  ///
  /// In ru, this message translates to:
  /// **'Политика для приложений'**
  String get rulesAppPolicyTitle;

  /// App routing policy option: all apps via VPN
  ///
  /// In ru, this message translates to:
  /// **'Все через VPN'**
  String get rulesAppPolicyAllViaVpn;

  /// App routing policy option: selected apps bypass VPN
  ///
  /// In ru, this message translates to:
  /// **'Все, кроме выбранных'**
  String get rulesAppPolicyAllExceptSelected;

  /// App routing policy option: only selected apps via VPN
  ///
  /// In ru, this message translates to:
  /// **'Только выбранные'**
  String get rulesAppPolicyOnlySelected;

  /// Search field hint on Rules Apps tab
  ///
  /// In ru, this message translates to:
  /// **'Поиск по приложениям и пресетам'**
  String get rulesAppSearchHint;

  /// Text field label for adding Windows .exe or directory rule
  ///
  /// In ru, this message translates to:
  /// **'Файл .exe или путь к директории'**
  String get rulesAppInputLabel;

  /// Text field placeholder for Windows .exe or directory rule
  ///
  /// In ru, this message translates to:
  /// **'Например: discord.exe или C:\\Program Files\\App'**
  String get rulesAppInputHint;

  /// Button label to pick a Windows executable
  ///
  /// In ru, this message translates to:
  /// **'Выбрать .exe'**
  String get rulesAppPickExe;

  /// Button label to pick a Windows application directory
  ///
  /// In ru, this message translates to:
  /// **'Выбрать папку'**
  String get rulesAppPickDirectory;

  /// Add app rule button label
  ///
  /// In ru, this message translates to:
  /// **'Добавить'**
  String get rulesAppAddButton;

  /// Validation error for malformed app rule path
  ///
  /// In ru, this message translates to:
  /// **'Укажите имя .exe или путь к папке без управляющих символов и ..'**
  String get rulesAppInvalidPath;

  /// Informational hint when app rules exist under ALL_VIA_VPN policy
  ///
  /// In ru, this message translates to:
  /// **'При политике «Все через VPN» список исключений сохранён, но не применяется.'**
  String get rulesAppAllViaVpnHint;

  /// Presets section heading on Rules Apps tab
  ///
  /// In ru, this message translates to:
  /// **'Пресеты'**
  String get rulesPresetsTitle;

  /// Provider per-app-proxy-list preset title
  ///
  /// In ru, this message translates to:
  /// **'Настройки провайдера'**
  String get rulesPresetProvider;

  /// Subtitle showing provider app preset item count
  ///
  /// In ru, this message translates to:
  /// **'Список приложений из подписки (per-app-proxy-list): {count}'**
  String rulesPresetProviderSubtitle(int count);

  /// Subtitle when subscription has no provider app list
  ///
  /// In ru, this message translates to:
  /// **'Провайдер не передал список приложений (per-app-proxy-list)'**
  String get rulesPresetProviderEmpty;

  /// Preset button label for banking apps
  ///
  /// In ru, this message translates to:
  /// **'Банки'**
  String get rulesPresetBanks;

  /// Preset button label for messenger apps
  ///
  /// In ru, this message translates to:
  /// **'Мессенджеры'**
  String get rulesPresetMessengers;

  /// Preset button label for Russian apps
  ///
  /// In ru, this message translates to:
  /// **'РФ напрямую'**
  String get rulesPresetRu;

  /// Heading for configured app rules list
  ///
  /// In ru, this message translates to:
  /// **'Правила приложений ({count})'**
  String rulesAppListTitle(int count);

  /// Empty state title when no app rules are configured
  ///
  /// In ru, this message translates to:
  /// **'Нет правил для приложений'**
  String get rulesAppEmptyTitle;

  /// Empty state subtitle when no app rules are configured
  ///
  /// In ru, this message translates to:
  /// **'Добавьте .exe, путь к папке или примените пресет выше'**
  String get rulesAppEmptySubtitle;

  /// Tooltip for deleting a routing rule
  ///
  /// In ru, this message translates to:
  /// **'Удалить правило'**
  String get rulesRemoveTooltip;

  /// Dialog title when entering an .exe path
  ///
  /// In ru, this message translates to:
  /// **'Путь к .exe'**
  String get rulesPickDialogTitleExe;

  /// Dialog title when entering an application directory path
  ///
  /// In ru, this message translates to:
  /// **'Путь к директории приложения'**
  String get rulesPickDialogTitleDir;

  /// Toggle title for Russian domains direct preset
  ///
  /// In ru, this message translates to:
  /// **'Российские сервисы напрямую'**
  String get rulesRuPresetTitle;

  /// Toggle subtitle for Russian domains direct preset
  ///
  /// In ru, this message translates to:
  /// **'Домены .ru, .su и .рф направляются в обход VPN'**
  String get rulesRuPresetSubtitle;

  /// Label for domain/CIDR rule text field
  ///
  /// In ru, this message translates to:
  /// **'Домен или CIDR'**
  String get rulesDomainInputLabel;

  /// Hint for domain/CIDR rule text field
  ///
  /// In ru, this message translates to:
  /// **'example.com или 192.168.0.0/16'**
  String get rulesDomainInputHint;

  /// Domain rule action label: direct
  ///
  /// In ru, this message translates to:
  /// **'Напрямую'**
  String get rulesDomainActionDirect;

  /// Domain rule action label: proxy/VPN
  ///
  /// In ru, this message translates to:
  /// **'Через VPN'**
  String get rulesDomainActionProxy;

  /// Domain rule action label: block
  ///
  /// In ru, this message translates to:
  /// **'Блок'**
  String get rulesDomainActionBlock;

  /// Button label to add a domain rule
  ///
  /// In ru, this message translates to:
  /// **'Добавить правило'**
  String get rulesDomainAddButton;

  /// Button label to import domain rules from clipboard
  ///
  /// In ru, this message translates to:
  /// **'Импорт из буфера'**
  String get rulesDomainPasteClipboard;

  /// Validation error for malformed domain or CIDR rule
  ///
  /// In ru, this message translates to:
  /// **'Введите корректный домен или IPv4/IPv6 CIDR'**
  String get rulesDomainInvalid;

  /// Notice when clipboard contains no valid domain rules
  ///
  /// In ru, this message translates to:
  /// **'В буфере обмена не найдено корректных доменов или CIDR'**
  String get rulesDomainClipboardEmpty;

  /// Snackbar message after importing domain rules from clipboard
  ///
  /// In ru, this message translates to:
  /// **'Импортировано правил: {count}'**
  String rulesDomainImportedCount(int count);

  /// Heading for configured domain rules list
  ///
  /// In ru, this message translates to:
  /// **'Правила сайтов ({count})'**
  String rulesDomainListTitle(int count);

  /// Empty state title when no domain rules exist
  ///
  /// In ru, this message translates to:
  /// **'Нет пользовательских правил сайтов'**
  String get rulesDomainEmptyTitle;

  /// Empty state subtitle when no domain rules exist
  ///
  /// In ru, this message translates to:
  /// **'Добавьте домен вручную или импортируйте список из буфера обмена'**
  String get rulesDomainEmptySubtitle;

  /// Heading for Rules mode selector
  ///
  /// In ru, this message translates to:
  /// **'Режим правил маршрутизации'**
  String get rulesModeTitle;

  /// RulesMode option: use provider rules after user rules
  ///
  /// In ru, this message translates to:
  /// **'Использовать правила провайдера'**
  String get rulesModeUseProvider;

  /// Subtitle for USE_PROVIDER rules mode
  ///
  /// In ru, this message translates to:
  /// **'Сначала срабатывают ваши правила (после Правила 0), затем правила режима и подписки'**
  String get rulesModeUseProviderSubtitle;

  /// RulesMode option: disable provider rules
  ///
  /// In ru, this message translates to:
  /// **'Только мои правила'**
  String get rulesModeOnlyUser;

  /// Subtitle for ONLY_USER rules mode
  ///
  /// In ru, this message translates to:
  /// **'Отключает правила маршрутизации провайдера из подписки'**
  String get rulesModeOnlyUserSubtitle;

  /// Heading for TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Почему так?'**
  String get rulesTestRouteTitle;

  /// Subtitle explaining TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Проверьте итоговый маршрут с учётом Правила 0, пользовательских правил и режима'**
  String get rulesTestRouteSubtitle;

  /// Domain input label in TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Домен'**
  String get rulesTestRouteDomainLabel;

  /// IP input label in TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'IP-адрес'**
  String get rulesTestRouteIpLabel;

  /// Process input label in TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Процесс (.exe)'**
  String get rulesTestRouteProcessLabel;

  /// Port input label in TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Порт'**
  String get rulesTestRoutePortLabel;

  /// Protocol input label in TestRoute inspector
  ///
  /// In ru, this message translates to:
  /// **'Протокол'**
  String get rulesTestRouteProtocolLabel;

  /// Submit button for TestRoute query
  ///
  /// In ru, this message translates to:
  /// **'Проверить маршрут'**
  String get rulesTestRouteButton;

  /// Validation message when TestRoute form is empty
  ///
  /// In ru, this message translates to:
  /// **'Укажите домен, IP, процесс, порт или протокол для проверки'**
  String get rulesTestRouteInputRequired;

  /// Validation message when TestRoute port is out of range
  ///
  /// In ru, this message translates to:
  /// **'Порт должен быть числом от 1 до 65535'**
  String get rulesTestRouteInvalidPort;

  /// Badge text when TestRoute routes via VPN
  ///
  /// In ru, this message translates to:
  /// **'Через VPN'**
  String get rulesTestRouteViaVpn;

  /// Badge text when TestRoute routes directly
  ///
  /// In ru, this message translates to:
  /// **'Напрямую'**
  String get rulesTestRouteDirect;

  /// Badge text when TestRoute blocks traffic
  ///
  /// In ru, this message translates to:
  /// **'Заблокировано'**
  String get rulesTestRouteBlocked;

  /// Matched outbound tag in TestRoute result
  ///
  /// In ru, this message translates to:
  /// **'Outbound: {tag}'**
  String rulesTestRouteOutboundLabel(String tag);

  /// Matched rule identifier in TestRoute result
  ///
  /// In ru, this message translates to:
  /// **'Правило: {rule}'**
  String rulesTestRouteMatchedLabel(String rule);

  /// Notice when SetSettings hot-applied live configuration
  ///
  /// In ru, this message translates to:
  /// **'Изменения применены без перезапуска'**
  String get rulesHotAppliedNotice;

  /// Settings section heading: General
  ///
  /// In ru, this message translates to:
  /// **'Общие'**
  String get settingsSectionGeneral;

  /// Setting toggle for OS boot autoconnect
  ///
  /// In ru, this message translates to:
  /// **'Автоподключение при запуске Windows'**
  String get settingsAutoconnectBoot;

  /// Setting toggle for app launch autoconnect
  ///
  /// In ru, this message translates to:
  /// **'Автоподключение при старте приложения'**
  String get settingsAutoconnectLaunch;

  /// Setting toggle for hiding window to system tray
  ///
  /// In ru, this message translates to:
  /// **'Сворачивать в трей при закрытии окна'**
  String get settingsMinimizeToTray;

  /// Setting label for global shortcut hotkey
  ///
  /// In ru, this message translates to:
  /// **'Глобальный хоткей'**
  String get settingsGlobalHotkey;

  /// Placeholder for global hotkey input
  ///
  /// In ru, this message translates to:
  /// **'Ctrl+Alt+V'**
  String get settingsGlobalHotkeyHint;

  /// Apply settings button label
  ///
  /// In ru, this message translates to:
  /// **'Применить'**
  String get settingsApplyButton;

  /// Settings section heading: Connection
  ///
  /// In ru, this message translates to:
  /// **'Подключение'**
  String get settingsSectionConnection;

  /// No description provided for @settingsTransport.
  ///
  /// In ru, this message translates to:
  /// **'Режим подключения'**
  String get settingsTransport;

  /// No description provided for @transportTun.
  ///
  /// In ru, this message translates to:
  /// **'TUN'**
  String get transportTun;

  /// No description provided for @transportProxy.
  ///
  /// In ru, this message translates to:
  /// **'Системный прокси'**
  String get transportProxy;

  /// No description provided for @transportProxyFailed.
  ///
  /// In ru, this message translates to:
  /// **'Не удалось настроить системный прокси'**
  String get transportProxyFailed;

  /// No description provided for @settingsTransportHint.
  ///
  /// In ru, this message translates to:
  /// **'Системный прокси работает только в приложениях, которые учитывают настройки Windows. UDP и правила для отдельных приложений недоступны.'**
  String get settingsTransportHint;

  /// Watchdog power profile selector label
  ///
  /// In ru, this message translates to:
  /// **'Профиль энергосбережения Watchdog'**
  String get settingsWatchdogProfile;

  /// Watchdog power profile: Auto
  ///
  /// In ru, this message translates to:
  /// **'Авто'**
  String get settingsWatchdogAuto;

  /// Watchdog power profile: Normal
  ///
  /// In ru, this message translates to:
  /// **'Обычный'**
  String get settingsWatchdogNormal;

  /// Watchdog power profile: Eco
  ///
  /// In ru, this message translates to:
  /// **'Экономный'**
  String get settingsWatchdogEco;

  /// IPv6 policy selector label
  ///
  /// In ru, this message translates to:
  /// **'Политика IPv6'**
  String get settingsIpv6Policy;

  /// IPv6 policy: block
  ///
  /// In ru, this message translates to:
  /// **'Блокировать'**
  String get settingsIpv6Block;

  /// IPv6 policy: route via TUN
  ///
  /// In ru, this message translates to:
  /// **'Через туннель'**
  String get settingsIpv6RouteViaTun;

  /// IPv6 policy: direct
  ///
  /// In ru, this message translates to:
  /// **'Напрямую'**
  String get settingsIpv6Direct;

  /// Allow local network access toggle label
  ///
  /// In ru, this message translates to:
  /// **'Разрешить доступ к LAN'**
  String get settingsAllowLan;

  /// Settings section heading: Subscriptions
  ///
  /// In ru, this message translates to:
  /// **'Подписки'**
  String get settingsSectionSubscriptions;

  /// Subscription auto-update interval override label
  ///
  /// In ru, this message translates to:
  /// **'Интервал автообновления'**
  String get settingsUpdateInterval;

  /// Interval option in hours
  ///
  /// In ru, this message translates to:
  /// **'Каждые {hours} ч'**
  String settingsUpdateIntervalHours(int hours);

  /// Explanation shown when always_hwid_enabled locks HWID reset
  ///
  /// In ru, this message translates to:
  /// **'Сброс HWID заблокирован политикой подписки (subscription-always-hwid-enable)'**
  String get settingsHwidLockedNote;

  /// Placeholder when no subscription is loaded in HWID section
  ///
  /// In ru, this message translates to:
  /// **'Добавьте подписку для просмотра и сброса X-HWID'**
  String get settingsNoSubscriptionHwid;

  /// Button label in Settings Subscriptions section to open onboarding wizard
  ///
  /// In ru, this message translates to:
  /// **'Добавить подписку / Мастер настройки'**
  String get settingsAddSubscriptionWizard;

  /// Settings section heading: Updates
  ///
  /// In ru, this message translates to:
  /// **'Обновления'**
  String get settingsSectionUpdates;

  /// Button to check GitHub Releases for app updates
  ///
  /// In ru, this message translates to:
  /// **'Проверить обновления приложения'**
  String get settingsCheckAppUpdates;

  /// Shown when no newer app version is available
  ///
  /// In ru, this message translates to:
  /// **'Установлена актуальная версия ({version})'**
  String settingsAppUpToDate(String version);

  /// Shown when a newer app release is available
  ///
  /// In ru, this message translates to:
  /// **'Доступна новая версия: {version}'**
  String settingsAppUpdateAvailable(String version);

  /// Button label to download, verify SHA-256, and launch the installer
  ///
  /// In ru, this message translates to:
  /// **'Скачать и установить'**
  String get settingsDownloadAndInstallUpdate;

  /// Button label while update installer is downloading and verifying
  ///
  /// In ru, this message translates to:
  /// **'Скачивание и проверка...'**
  String get settingsDownloadingUpdate;

  /// Shown when downloaded update installer fails SHA-256 verification
  ///
  /// In ru, this message translates to:
  /// **'Ошибка проверки целостности (SHA-256): скачанный файл удалён.'**
  String get settingsUpdateIntegrityError;

  /// Zapret package status heading in Updates section
  ///
  /// In ru, this message translates to:
  /// **'Пакет Zapret'**
  String get settingsZapretPackageTitle;

  /// Zapret installed version label
  ///
  /// In ru, this message translates to:
  /// **'Версия: {version}'**
  String settingsZapretVersion(String version);

  /// Shown when Zapret is not yet installed
  ///
  /// In ru, this message translates to:
  /// **'Не установлен'**
  String get settingsZapretNotInstalled;

  /// Button to install or update Zapret package
  ///
  /// In ru, this message translates to:
  /// **'Обновить Zapret'**
  String get settingsZapretUpdateButton;

  /// Button to rollback Zapret package to previous version
  ///
  /// In ru, this message translates to:
  /// **'Откатить Zapret'**
  String get settingsZapretRollbackButton;

  /// Collapsible Advanced settings section title
  ///
  /// In ru, this message translates to:
  /// **'Для опытных'**
  String get settingsSectionAdvanced;

  /// Collapsible Advanced settings section subtitle
  ///
  /// In ru, this message translates to:
  /// **'MTU, bootstrap DNS, закрепление IP узла'**
  String get settingsAdvancedSubtitle;

  /// MTU text field label
  ///
  /// In ru, this message translates to:
  /// **'MTU туннеля (576–9000)'**
  String get settingsMtuLabel;

  /// Validation error for invalid MTU
  ///
  /// In ru, this message translates to:
  /// **'MTU должен быть целым числом от 576 до 9000'**
  String get settingsMtuInvalid;

  /// Bootstrap DNS text field label
  ///
  /// In ru, this message translates to:
  /// **'Bootstrap DNS'**
  String get settingsBootstrapDnsLabel;

  /// Bootstrap DNS text field hint
  ///
  /// In ru, this message translates to:
  /// **'1.1.1.1 или https://dns.example/dns-query'**
  String get settingsBootstrapDnsHint;

  /// Validation error for invalid bootstrap DNS
  ///
  /// In ru, this message translates to:
  /// **'Укажите IP-адрес или https:// / tls:// URL'**
  String get settingsBootstrapDnsInvalid;

  /// Toggle label for pinning last working node IP
  ///
  /// In ru, this message translates to:
  /// **'Закрепить последний рабочий IP узлов'**
  String get settingsPinLastWorkingIp;

  /// Toggle subtitle for pinning last working node IP
  ///
  /// In ru, this message translates to:
  /// **'Подменяет address на последний рабочий IP при наличии serverName'**
  String get settingsPinLastWorkingIpSubtitle;

  /// Settings section heading: Privacy
  ///
  /// In ru, this message translates to:
  /// **'Приватность'**
  String get settingsSectionPrivacy;

  /// Streamer Mode toggle label
  ///
  /// In ru, this message translates to:
  /// **'Streamer Mode'**
  String get settingsStreamerMode;

  /// Streamer Mode toggle subtitle
  ///
  /// In ru, this message translates to:
  /// **'Скрывает IP-адрес выхода на Главной, в Серверах и проверке утечек'**
  String get settingsStreamerModeSubtitle;

  /// Crash reports toggle label
  ///
  /// In ru, this message translates to:
  /// **'Отправка отчётов о сбоях'**
  String get settingsCrashReports;

  /// Crash reports toggle subtitle
  ///
  /// In ru, this message translates to:
  /// **'По умолчанию выключена'**
  String get settingsCrashReportsSubtitle;

  /// Read-only privacy status row for log secret masking
  ///
  /// In ru, this message translates to:
  /// **'Маскировка секретов в логах'**
  String get settingsLogMaskingTitle;

  /// Value showing log secret masking is always enabled
  ///
  /// In ru, this message translates to:
  /// **'Всегда включена'**
  String get settingsLogMaskingAlwaysOn;

  /// Privacy explanation for locationUrl verification
  ///
  /// In ru, this message translates to:
  /// **'Определение страны и IP выхода (locationUrl) выполняется через туннель (probe-inbound) без передачи ваших ключей и подписки.'**
  String get settingsLocationUrlNote;

  /// Settings section heading: About
  ///
  /// In ru, this message translates to:
  /// **'О программе'**
  String get settingsSectionAbout;

  /// App version line in About section
  ///
  /// In ru, this message translates to:
  /// **'Приложение: {version}'**
  String settingsAppVersionLabel(String version);

  /// Engine version line in About section
  ///
  /// In ru, this message translates to:
  /// **'Engine: {version}'**
  String settingsEngineVersionLabel(String version);

  /// Xray version line in About section
  ///
  /// In ru, this message translates to:
  /// **'Xray: {version}'**
  String settingsXrayVersionLabel(String version);

  /// libXray version line in About section
  ///
  /// In ru, this message translates to:
  /// **'libXray: {version}'**
  String settingsLibxrayVersionLabel(String version);

  /// Fallback when engine/xray version is not loaded yet
  ///
  /// In ru, this message translates to:
  /// **'—'**
  String get settingsVersionUnknown;

  /// Open-source licenses button label
  ///
  /// In ru, this message translates to:
  /// **'Лицензии открытого ПО'**
  String get settingsLicensesButton;

  /// Zapret screen title
  ///
  /// In ru, this message translates to:
  /// **'Zapret'**
  String get zapretScreenTitle;

  /// Zapret screen subtitle
  ///
  /// In ru, this message translates to:
  /// **'Обход DPI для YouTube и Discord на Windows (Flowseal v1.10.4+)'**
  String get zapretScreenSubtitle;

  /// Consent card title when Zapret is not installed or updating
  ///
  /// In ru, this message translates to:
  /// **'Установка пакета Zapret'**
  String get zapretConsentTitle;

  /// Consent card explanation for separate Zapret download
  ///
  /// In ru, this message translates to:
  /// **'Бинарные файлы Flowseal/zapret-discord-youtube (winws.exe, WinDivert) загружаются отдельно от установщика и проверяются по SHA-256.'**
  String get zapretConsentBody;

  /// Windows Defender false-positive note for WinDivert
  ///
  /// In ru, this message translates to:
  /// **'Защитник Windows может ложно реагировать на драйвер WinDivert — при необходимости добавьте папку Zapret в исключения.'**
  String get zapretDefenderNote;

  /// Button to install Zapret package
  ///
  /// In ru, this message translates to:
  /// **'Установить Zapret'**
  String get zapretInstallButton;

  /// Button to update Zapret package
  ///
  /// In ru, this message translates to:
  /// **'Обновить пакет'**
  String get zapretUpdateButton;

  /// Button to atomically rollback Zapret package
  ///
  /// In ru, this message translates to:
  /// **'Откатить версию'**
  String get zapretRollbackButton;

  /// ConfirmSheet title for Zapret rollback
  ///
  /// In ru, this message translates to:
  /// **'Откатить версию Zapret?'**
  String get zapretRollbackConfirmTitle;

  /// ConfirmSheet message for Zapret rollback
  ///
  /// In ru, this message translates to:
  /// **'Будет восстановлена предыдущая версия пакета Zapret ({version}).'**
  String zapretRollbackConfirmMessage(String version);

  /// Status chip when winws.exe is running
  ///
  /// In ru, this message translates to:
  /// **'Служба Zapret активна'**
  String get zapretStatusRunning;

  /// Status chip when winws.exe is stopped
  ///
  /// In ru, this message translates to:
  /// **'Служба Zapret остановлена'**
  String get zapretStatusStopped;

  /// Previous Zapret version label
  ///
  /// In ru, this message translates to:
  /// **'Предыдущая: {version}'**
  String zapretPreviousVersion(String version);

  /// Section title for Zapret auto-probe
  ///
  /// In ru, this message translates to:
  /// **'Автоподбор стратегии'**
  String get zapretAutoProbeTitle;

  /// Section subtitle for Zapret auto-probe
  ///
  /// In ru, this message translates to:
  /// **'Поочерёдно проверяет доступные стратегии обхода DPI и выбирает рабочую.'**
  String get zapretAutoProbeSubtitle;

  /// Button to start Zapret strategy auto-probe
  ///
  /// In ru, this message translates to:
  /// **'Подобрать автоматически'**
  String get zapretAutoProbeButton;

  /// Label shown while Zapret auto-probe is running
  ///
  /// In ru, this message translates to:
  /// **'Идёт подбор стратегии…'**
  String get zapretAutoProbeRunning;

  /// Section title for Zapret strategy selector
  ///
  /// In ru, this message translates to:
  /// **'Активная стратегия'**
  String get zapretStrategyTitle;

  /// Section subtitle for Zapret strategy selector
  ///
  /// In ru, this message translates to:
  /// **'Выбор стратегии передаётся демону строго по идентификатору манифеста.'**
  String get zapretStrategySubtitle;

  /// Badge for recommended Zapret strategy
  ///
  /// In ru, this message translates to:
  /// **'Рекомендуемая'**
  String get zapretStrategyRecommended;

  /// Empty state for Zapret strategy list
  ///
  /// In ru, this message translates to:
  /// **'Список стратегий пуст. Установите или обновите пакет Zapret.'**
  String get zapretStrategyEmpty;

  /// Section title for Zapret GameFilter mode picker
  ///
  /// In ru, this message translates to:
  /// **'Игровой фильтр (GameFilter)'**
  String get zapretGameFilterTitle;

  /// Section subtitle for Zapret GameFilter mode picker
  ///
  /// In ru, this message translates to:
  /// **'Диапазон TCP-портов, обрабатываемых winws.exe.'**
  String get zapretGameFilterSubtitle;

  /// GameFilter off mode
  ///
  /// In ru, this message translates to:
  /// **'Выключен'**
  String get zapretGameFilterOff;

  /// GameFilter RTMP-safe mode
  ///
  /// In ru, this message translates to:
  /// **'Игры без поломки стримов (без RTMP 1935: 1024-1934, 1936-65535)'**
  String get zapretGameFilterRtmpSafe;

  /// GameFilter full port range mode
  ///
  /// In ru, this message translates to:
  /// **'Полный диапазон (1024-65535)'**
  String get zapretGameFilterFull;

  /// WebRTC IP leak and RTMP/OBS warning for Full GameFilter mode
  ///
  /// In ru, this message translates to:
  /// **'Внимание: полный диапазон может вызывать утечку реального IP через WebRTC и конфликтовать со стримингом в OBS (порт 1935).'**
  String get zapretGameFilterWebRtcWarning;

  /// Section title for Zapret ipset mode toggle
  ///
  /// In ru, this message translates to:
  /// **'Режим ipset'**
  String get zapretIpsetTitle;

  /// Section subtitle for Zapret ipset mode toggle
  ///
  /// In ru, this message translates to:
  /// **'Определяет, для каких IP-адресов применяется обход DPI.'**
  String get zapretIpsetSubtitle;

  /// Zapret ipset mode: all IPs
  ///
  /// In ru, this message translates to:
  /// **'Все IP'**
  String get zapretIpsetAll;

  /// Zapret ipset mode: list only
  ///
  /// In ru, this message translates to:
  /// **'Только по списку'**
  String get zapretIpsetList;

  /// Zapret ipset mode: off
  ///
  /// In ru, this message translates to:
  /// **'Выключен'**
  String get zapretIpsetOff;

  /// Section title for lists/list-general-user.txt editor
  ///
  /// In ru, this message translates to:
  /// **'Пользовательский список доменов'**
  String get zapretUserListTitle;

  /// Section subtitle for lists/list-general-user.txt editor
  ///
  /// In ru, this message translates to:
  /// **'Файл lists/list-general-user.txt (по одному домену на строку). Используется также в режиме «Гибрид».'**
  String get zapretUserListSubtitle;

  /// Placeholder hint for list-general-user.txt editor
  ///
  /// In ru, this message translates to:
  /// **'youtube.com\ndiscord.com'**
  String get zapretUserListHint;

  /// Save button for list-general-user.txt editor
  ///
  /// In ru, this message translates to:
  /// **'Сохранить список'**
  String get zapretUserListSaveButton;

  /// Snackbar notice after saving list-general-user.txt
  ///
  /// In ru, this message translates to:
  /// **'Список сохранён (строк: {count})'**
  String zapretUserListSavedNotice(int count);

  /// Section title for ClearDiscordCache
  ///
  /// In ru, this message translates to:
  /// **'Восстановление Discord'**
  String get zapretDiscordTitle;

  /// Section subtitle for ClearDiscordCache
  ///
  /// In ru, this message translates to:
  /// **'Очищает кэш всех 4 веток Discord (Stable, PTB, Canary, Development) для устранения зависания обновлений и голоса.'**
  String get zapretDiscordSubtitle;

  /// Button to clear Discord cache across all 4 branches
  ///
  /// In ru, this message translates to:
  /// **'Починить Discord (очистить кэш)'**
  String get zapretDiscordClearButton;

  /// Result summary after ClearDiscordCache
  ///
  /// In ru, this message translates to:
  /// **'Очищено веток: {branches} · освобождено {size}'**
  String zapretDiscordClearedResult(String branches, String size);

  /// Shown when no Discord cache branches had files to remove
  ///
  /// In ru, this message translates to:
  /// **'кэш уже пуст'**
  String get zapretDiscordBranchNone;

  /// Title for Zapret error InlineNotice
  ///
  /// In ru, this message translates to:
  /// **'Ошибка Zapret'**
  String get zapretErrorTitle;

  /// Tray context menu submenu label for top-5 servers + Auto
  ///
  /// In ru, this message translates to:
  /// **'Серверы'**
  String get trayServersSubmenu;

  /// Tray context menu submenu label for connection mode
  ///
  /// In ru, this message translates to:
  /// **'Режим'**
  String get trayModeSubmenu;

  /// Tray menu item to exit UI while keeping the Windows VPN service running
  ///
  /// In ru, this message translates to:
  /// **'Выход из UI (служба продолжит работать)'**
  String get trayExitUiKeepService;

  /// Tray icon tooltip with status, active server, and download speed
  ///
  /// In ru, this message translates to:
  /// **'{status} · {server} · ↓{speed}'**
  String trayTooltipServerSpeed(String status, String server, String speed);

  /// Tray icon tooltip with status and server
  ///
  /// In ru, this message translates to:
  /// **'{status} · {server}'**
  String trayTooltipServer(String status, String server);

  /// Toast notification title when Watchdog auto-switches node
  ///
  /// In ru, this message translates to:
  /// **'Сервер переключён'**
  String get toastNodeSwitchedTitle;

  /// Toast notification body when Watchdog auto-switches node
  ///
  /// In ru, this message translates to:
  /// **'Новый активный узел: {server}'**
  String toastNodeSwitchedBody(String server);

  /// Toast notification title for 3d/1d subscription expiry warning
  ///
  /// In ru, this message translates to:
  /// **'Подписка скоро истекает'**
  String get toastSubExpiringTitle;

  /// Toast notification body when 1-3 days remain on subscription
  ///
  /// In ru, this message translates to:
  /// **'{days, plural, one{Остался {days} день. Продлите подписку.} few{Осталось {days} дня. Продлите подписку.} many{Осталось {days} дней. Продлите подписку.} other{Осталось {days} дней. Продлите подписку.}}'**
  String toastSubExpiringDaysBody(int days);

  /// Toast notification body when <24h remain on subscription (still not expired)
  ///
  /// In ru, this message translates to:
  /// **'Осталось меньше дня. Продлите подписку.'**
  String get toastSubExpiringLessThanDayBody;

  /// Toast notification title when subscription usage reaches 90%
  ///
  /// In ru, this message translates to:
  /// **'Использовано {percent}% трафика'**
  String toastQuota90Title(int percent);

  /// Toast notification body when subscription usage reaches 90%
  ///
  /// In ru, this message translates to:
  /// **'Приближается лимит трафика по подписке.'**
  String get toastQuota90Body;

  /// Toast notification title when an app update is available
  ///
  /// In ru, this message translates to:
  /// **'Доступно обновление'**
  String get toastUpdateReadyTitle;

  /// Toast notification body when an app update is available
  ///
  /// In ru, this message translates to:
  /// **'Доступна новая версия {version}.'**
  String toastUpdateReadyBody(String version);

  /// Top title on Check/Diagnostics screen
  ///
  /// In ru, this message translates to:
  /// **'Проверка и диагностика'**
  String get checkScreenTitle;

  /// Subtitle on Check/Diagnostics screen
  ///
  /// In ru, this message translates to:
  /// **'Проверка утечек, 6-шаговая диагностика, сброс сети и журнал переходов'**
  String get checkScreenSubtitle;

  /// Diagnostics tab label on Check screen
  ///
  /// In ru, this message translates to:
  /// **'Диагностика'**
  String get checkTabDiagnostics;

  /// Timeline tab label on Check screen
  ///
  /// In ru, this message translates to:
  /// **'Журнал'**
  String get checkTabTimeline;

  /// Section title for 6-step diagnostics runner
  ///
  /// In ru, this message translates to:
  /// **'Что-то не так?'**
  String get checkSomethingWrongTitle;

  /// Section subtitle for 6-step diagnostics runner
  ///
  /// In ru, this message translates to:
  /// **'Пошагово проверяет сеть, DNS, подписку, сервер, туннель и утечки.'**
  String get checkSomethingWrongSubtitle;

  /// Button label to start 6-step diagnostics
  ///
  /// In ru, this message translates to:
  /// **'Запустить проверку'**
  String get checkStartDiagnosticsButton;

  /// Label shown while 6-step diagnostics is running
  ///
  /// In ru, this message translates to:
  /// **'Выполняется диагностика…'**
  String get checkDiagnosticsRunning;

  /// Section title for ResetNetwork action
  ///
  /// In ru, this message translates to:
  /// **'Сброс сетевого стека'**
  String get checkResetNetworkTitle;

  /// Section subtitle for ResetNetwork action
  ///
  /// In ru, this message translates to:
  /// **'Восстанавливает системные настройки DNS, маршруты и адаптеры Windows после сбоя.'**
  String get checkResetNetworkSubtitle;

  /// Button label to open ResetNetwork confirmation sheet
  ///
  /// In ru, this message translates to:
  /// **'Сбросить сеть'**
  String get checkResetNetworkButton;

  /// ConfirmSheet title before ResetNetwork
  ///
  /// In ru, this message translates to:
  /// **'Сбросить сетевые настройки?'**
  String get checkResetNetworkConfirmTitle;

  /// ConfirmSheet message before ResetNetwork
  ///
  /// In ru, this message translates to:
  /// **'Служба очистит кэш DNS, сбросит маршруты туннеля и перезапустит сетевые параметры.'**
  String get checkResetNetworkConfirmMessage;

  /// ConfirmSheet warning before ResetNetwork
  ///
  /// In ru, this message translates to:
  /// **'Текущее VPN-соединение может кратковременно прерваться.'**
  String get checkResetNetworkConfirmWarning;

  /// Success result text after ResetNetwork
  ///
  /// In ru, this message translates to:
  /// **'Сеть сброшена: {summary}'**
  String checkResetNetworkResultSuccess(String summary);

  /// Failure result text after ResetNetwork
  ///
  /// In ru, this message translates to:
  /// **'Не удалось сбросить сеть: {summary}'**
  String checkResetNetworkResultFailed(String summary);

  /// Section title for ExportDiagnostics and masked log viewer
  ///
  /// In ru, this message translates to:
  /// **'Экспорт диагностики и логи'**
  String get checkExportTitle;

  /// Section subtitle for ExportDiagnostics
  ///
  /// In ru, this message translates to:
  /// **'Архив формируется службой с принудительной маскировкой токенов, UUID и ключей.'**
  String get checkExportSubtitle;

  /// Checkbox/switch label for includeLogs in ExportDiagnostics
  ///
  /// In ru, this message translates to:
  /// **'Включить маскированные логи ядра и службы'**
  String get checkExportIncludeLogs;

  /// Button label to trigger daemon-side ExportDiagnostics
  ///
  /// In ru, this message translates to:
  /// **'Экспортировать диагностику'**
  String get checkExportButton;

  /// Output path label after ExportDiagnostics
  ///
  /// In ru, this message translates to:
  /// **'Файл: {path}'**
  String checkExportPathLabel(String path);

  /// Archive size label after ExportDiagnostics
  ///
  /// In ru, this message translates to:
  /// **'Размер: {size}'**
  String checkExportSizeLabel(String size);

  /// Badge confirming secrets are masked in diagnostics export
  ///
  /// In ru, this message translates to:
  /// **'Секреты замаскированы'**
  String get checkExportSecretsMasked;

  /// Path to persistent masked daemon log file
  ///
  /// In ru, this message translates to:
  /// **'Логи службы: {path}'**
  String checkDaemonLogPathLabel(String path);

  /// Default directory where diagnostics bundles are saved
  ///
  /// In ru, this message translates to:
  /// **'Папка экспорта: {path}'**
  String checkExportDirLabel(String path);

  /// Heading for masked log viewer panel
  ///
  /// In ru, this message translates to:
  /// **'Маскированный журнал диагностики'**
  String get checkLogViewerTitle;

  /// Button to copy masked log summary to clipboard
  ///
  /// In ru, this message translates to:
  /// **'Копировать сводку'**
  String get checkLogViewerCopyButton;

  /// Snackbar notice after copying masked log summary
  ///
  /// In ru, this message translates to:
  /// **'Маскированная сводка скопирована'**
  String get checkLogViewerCopiedNotice;

  /// Button to load older timeline entries
  ///
  /// In ru, this message translates to:
  /// **'Загрузить ещё'**
  String get checkTimelineLoadMore;

  /// Fallback transition title when transitionId is empty
  ///
  /// In ru, this message translates to:
  /// **'{fromState} → {toState}'**
  String checkTimelineTransitionLabel(String fromState, String toState);

  /// Title for error InlineNotice on Check screen
  ///
  /// In ru, this message translates to:
  /// **'Ошибка диагностики'**
  String get checkErrorTitle;

  /// Localized FSM Quarantine state label in Timeline
  ///
  /// In ru, this message translates to:
  /// **'Карантин'**
  String get checkStateQuarantine;

  /// Localized FSM Failover state label in Timeline
  ///
  /// In ru, this message translates to:
  /// **'Резервный маршрут'**
  String get checkStateFailover;

  /// Localized FSM Attention state label in Timeline
  ///
  /// In ru, this message translates to:
  /// **'Требуется внимание'**
  String get checkStateAttention;

  /// Button label to restart the Windows daemon service
  ///
  /// In ru, this message translates to:
  /// **'Перезапустить службу'**
  String get checkRestartServiceButton;

  /// Button label while Windows daemon service is restarting
  ///
  /// In ru, this message translates to:
  /// **'Перезапускаем службу…'**
  String get checkRestartServiceRunning;

  /// ConfirmSheet title before restarting the Windows daemon service
  ///
  /// In ru, this message translates to:
  /// **'Перезапустить службу?'**
  String get checkRestartServiceConfirmTitle;

  /// ConfirmSheet message before restarting the Windows daemon service
  ///
  /// In ru, this message translates to:
  /// **'Служба Gungnir VPN будет остановлена и запущена заново через диспетчер служб Windows.'**
  String get checkRestartServiceConfirmMessage;

  /// ConfirmSheet warning before restarting the Windows daemon service
  ///
  /// In ru, this message translates to:
  /// **'Активное VPN-соединение кратковременно прервётся.'**
  String get checkRestartServiceConfirmWarning;

  /// InlineNotice title when service restart and IPC reconnect succeed
  ///
  /// In ru, this message translates to:
  /// **'Служба перезапущена'**
  String get checkRestartServiceResultSuccessTitle;

  /// InlineNotice hint when service restart and IPC reconnect succeed
  ///
  /// In ru, this message translates to:
  /// **'Подключение к службе и актуальное состояние восстановлены.'**
  String get checkRestartServiceResultSuccessHint;

  /// InlineNotice title when service restart fails
  ///
  /// In ru, this message translates to:
  /// **'Не удалось перезапустить службу'**
  String get checkRestartServiceResultFailedTitle;

  /// Error message when GungnirVPNDaemon Windows service is not installed
  ///
  /// In ru, this message translates to:
  /// **'Служба GungnirVPNDaemon не установлена в системе (возможно, демон запущен в консольном режиме --console).'**
  String get checkRestartServiceErrorNotInstalled;

  /// Error message when caller lacks permissions to restart GungnirVPNDaemon
  ///
  /// In ru, this message translates to:
  /// **'Недостаточно прав для перезапуска службы GungnirVPNDaemon.'**
  String get checkRestartServiceErrorAccessDenied;

  /// Error message when GungnirVPNDaemon stop times out
  ///
  /// In ru, this message translates to:
  /// **'Служба не остановилась в отведённое время.'**
  String get checkRestartServiceErrorStopTimeout;

  /// Error message when GungnirVPNDaemon start times out
  ///
  /// In ru, this message translates to:
  /// **'Служба не запустилась в отведённое время.'**
  String get checkRestartServiceErrorStartTimeout;

  /// Fallback error message when service restart fails
  ///
  /// In ru, this message translates to:
  /// **'Ошибка при перезапуске службы: {detail}'**
  String checkRestartServiceErrorGeneric(String detail);

  /// Tray context menu item to restart the Windows daemon service
  ///
  /// In ru, this message translates to:
  /// **'Перезапустить службу'**
  String get trayRestartService;

  /// Tooltip for expand button in the tray flyout header
  ///
  /// In ru, this message translates to:
  /// **'Открыть полностью'**
  String get flyoutExpandTooltip;

  /// Section title above the quick server list in the tray flyout
  ///
  /// In ru, this message translates to:
  /// **'Быстрый выбор'**
  String get flyoutQuickServersTitle;

  /// Section title above the favorite servers list in the tray flyout
  ///
  /// In ru, this message translates to:
  /// **'Избранные'**
  String get flyoutFavoritesTitle;

  /// Short status badge in tray flyout when tunnel is connected
  ///
  /// In ru, this message translates to:
  /// **'В сети'**
  String get flyoutBadgeOnline;

  /// Short status badge in tray flyout during connect or switch
  ///
  /// In ru, this message translates to:
  /// **'Запуск'**
  String get flyoutBadgeConnecting;

  /// Short status badge in tray flyout when connection is degraded
  ///
  /// In ru, this message translates to:
  /// **'Нестабильно'**
  String get flyoutBadgeDegraded;

  /// Short status badge in tray flyout for Attention state
  ///
  /// In ru, this message translates to:
  /// **'Внимание'**
  String get flyoutBadgeAttention;

  /// Short status badge in tray flyout for Fault state
  ///
  /// In ru, this message translates to:
  /// **'Сбой'**
  String get flyoutBadgeFault;

  /// Short status badge in tray flyout when offline or suspended
  ///
  /// In ru, this message translates to:
  /// **'Офлайн'**
  String get flyoutBadgeOffline;

  /// Short status badge in tray flyout when VPN is idle
  ///
  /// In ru, this message translates to:
  /// **'Выключен'**
  String get flyoutBadgeOff;

  /// Theme mode selector label in Settings -> General
  ///
  /// In ru, this message translates to:
  /// **'Тема оформления'**
  String get settingsThemeTitle;

  /// System theme mode option in Settings -> General
  ///
  /// In ru, this message translates to:
  /// **'Системная'**
  String get settingsThemeSystem;

  /// Dark theme mode option in Settings -> General
  ///
  /// In ru, this message translates to:
  /// **'Тёмная'**
  String get settingsThemeDark;

  /// Light theme mode option in Settings -> General
  ///
  /// In ru, this message translates to:
  /// **'Светлая'**
  String get settingsThemeLight;

  /// No description provided for @subscriptionsActive.
  ///
  /// In ru, this message translates to:
  /// **'Активная'**
  String get subscriptionsActive;

  /// No description provided for @subscriptionsAddUrl.
  ///
  /// In ru, this message translates to:
  /// **'Добавить подписку'**
  String get subscriptionsAddUrl;

  /// No description provided for @subscriptionsUrlHint.
  ///
  /// In ru, this message translates to:
  /// **'Ссылка на подписку'**
  String get subscriptionsUrlHint;

  /// No description provided for @subscriptionsPaste.
  ///
  /// In ru, this message translates to:
  /// **'Вставить'**
  String get subscriptionsPaste;

  /// No description provided for @subscriptionsSwitch.
  ///
  /// In ru, this message translates to:
  /// **'Сделать активной'**
  String get subscriptionsSwitch;

  /// No description provided for @manualServerAdd.
  ///
  /// In ru, this message translates to:
  /// **'Добавить сервер (vless://)'**
  String get manualServerAdd;

  /// No description provided for @manualServerBadge.
  ///
  /// In ru, this message translates to:
  /// **'Ручной'**
  String get manualServerBadge;

  /// No description provided for @manualServerUrlHint.
  ///
  /// In ru, this message translates to:
  /// **'Ссылка vless://'**
  String get manualServerUrlHint;

  /// No description provided for @manualServerNameHint.
  ///
  /// In ru, this message translates to:
  /// **'Название (необязательно)'**
  String get manualServerNameHint;

  /// No description provided for @manualServerDelete.
  ///
  /// In ru, this message translates to:
  /// **'Удалить ручной сервер'**
  String get manualServerDelete;

  /// No description provided for @manualServerDeleteMessage.
  ///
  /// In ru, this message translates to:
  /// **'Удалить этот сервер из списка и избранного?'**
  String get manualServerDeleteMessage;

  /// No description provided for @subscriptionDeleteOneMessage.
  ///
  /// In ru, this message translates to:
  /// **'Удалить выбранную подписку и её серверы?'**
  String get subscriptionDeleteOneMessage;

  /// Section title for settings backup export and import in Settings
  ///
  /// In ru, this message translates to:
  /// **'Резервная копия'**
  String get settingsSectionBackup;

  /// Switch label to include secret subscription URLs and manual server URIs in exported backup
  ///
  /// In ru, this message translates to:
  /// **'Включить ссылки подписок и ручные серверы'**
  String get settingsBackupIncludeSecretsTitle;

  /// Warning caption below the include secrets toggle for backup export
  ///
  /// In ru, this message translates to:
  /// **'Файл будет содержать секретные ссылки. Храните его в надёжном месте.'**
  String get settingsBackupIncludeSecretsWarning;

  /// Button label to export settings backup JSON
  ///
  /// In ru, this message translates to:
  /// **'Экспортировать настройки'**
  String get settingsBackupExportButton;

  /// Button label to import settings backup JSON
  ///
  /// In ru, this message translates to:
  /// **'Импортировать настройки'**
  String get settingsBackupImportButton;

  /// Success message after exporting settings backup
  ///
  /// In ru, this message translates to:
  /// **'Резервная копия настроек сохранена.'**
  String get settingsBackupExportSuccess;

  /// Success message after importing settings backup
  ///
  /// In ru, this message translates to:
  /// **'Резервная копия применена (подписок: {subscriptions}, ручных серверов: {manualServers}).'**
  String settingsBackupImportSuccess(int subscriptions, int manualServers);

  /// ConfirmSheet title before importing a validated settings backup
  ///
  /// In ru, this message translates to:
  /// **'Импортировать резервную копию?'**
  String get settingsBackupImportConfirmTitle;

  /// ConfirmSheet primary action label for settings backup import
  ///
  /// In ru, this message translates to:
  /// **'Импортировать'**
  String get settingsBackupImportConfirmButton;

  /// ConfirmSheet warning text before importing settings backup
  ///
  /// In ru, this message translates to:
  /// **'Текущие настройки, правила и список избранного будут перезаписаны данными из файла.'**
  String get settingsBackupImportConfirmWarning;

  /// Backup preview line showing schema version
  ///
  /// In ru, this message translates to:
  /// **'Версия схемы: {version}'**
  String settingsBackupPreviewSchema(int version);

  /// Backup preview line showing settings presence
  ///
  /// In ru, this message translates to:
  /// **'Настройки: {status}'**
  String settingsBackupPreviewSettings(String status);

  /// Backup preview line showing routing rules presence
  ///
  /// In ru, this message translates to:
  /// **'Правила маршрутизации: {status}'**
  String settingsBackupPreviewRules(String status);

  /// Backup preview line showing favorite servers count
  ///
  /// In ru, this message translates to:
  /// **'Избранных серверов: {count}'**
  String settingsBackupPreviewFavorites(int count);

  /// Backup preview line showing subscriptions count
  ///
  /// In ru, this message translates to:
  /// **'Подписок: {count}'**
  String settingsBackupPreviewSubscriptions(int count);

  /// Backup preview line showing manual servers count
  ///
  /// In ru, this message translates to:
  /// **'Ручных серверов: {count}'**
  String settingsBackupPreviewManualServers(int count);

  /// Status text when backup section is present
  ///
  /// In ru, this message translates to:
  /// **'включены'**
  String get settingsBackupPreviewIncluded;

  /// Status text when optional backup section is absent
  ///
  /// In ru, this message translates to:
  /// **'не заданы'**
  String get settingsBackupPreviewNotIncluded;

  /// Error shown when selected backup JSON exceeds 256 KiB
  ///
  /// In ru, this message translates to:
  /// **'Файл слишком большой (максимум 256 КиБ).'**
  String get settingsBackupErrorTooLarge;

  /// Error shown when selected backup JSON is empty
  ///
  /// In ru, this message translates to:
  /// **'Файл резервной копии пуст.'**
  String get settingsBackupErrorEmpty;

  /// Error shown when selected backup file is not valid UTF-8 or JSON
  ///
  /// In ru, this message translates to:
  /// **'Файл повреждён или не является корректным JSON резервной копии.'**
  String get settingsBackupErrorInvalidJson;

  /// Error shown when backup schema_version is unsupported
  ///
  /// In ru, this message translates to:
  /// **'Неподдерживаемая версия схемы резервной копии.'**
  String get settingsBackupErrorUnsupportedSchema;

  /// Error shown when backup JSON structure does not match schema
  ///
  /// In ru, this message translates to:
  /// **'Неверный формат резервной копии настроек.'**
  String get settingsBackupErrorInvalidFormat;

  /// Error shown when exporting or saving settings backup fails
  ///
  /// In ru, this message translates to:
  /// **'Не удалось сохранить резервную копию: {message}'**
  String settingsBackupErrorSaveFailed(String message);

  /// Error shown when importing settings backup fails
  ///
  /// In ru, this message translates to:
  /// **'Не удалось импортировать резервную копию: {message}'**
  String settingsBackupErrorImportFailed(String message);

  /// Diagnostics Watchdog telemetry card title
  ///
  /// In ru, this message translates to:
  /// **'Watchdog и горячий резерв'**
  String get watchdogCardTitle;

  /// No description provided for @wdStrategy.
  ///
  /// In ru, this message translates to:
  /// **'Активная стратегия'**
  String get wdStrategy;

  /// No description provided for @wdManual.
  ///
  /// In ru, this message translates to:
  /// **'Ручной выбор'**
  String get wdManual;

  /// No description provided for @wdAuto.
  ///
  /// In ru, this message translates to:
  /// **'Автоподбор'**
  String get wdAuto;

  /// No description provided for @wdCheck.
  ///
  /// In ru, this message translates to:
  /// **'Последняя проверка'**
  String get wdCheck;

  /// No description provided for @wdNext.
  ///
  /// In ru, this message translates to:
  /// **'Следующая проверка'**
  String get wdNext;

  /// No description provided for @wdPass.
  ///
  /// In ru, this message translates to:
  /// **'Успешно'**
  String get wdPass;

  /// No description provided for @wdFail.
  ///
  /// In ru, this message translates to:
  /// **'Сбой проверки'**
  String get wdFail;

  /// No description provided for @wdEmpty.
  ///
  /// In ru, this message translates to:
  /// **'Нет резервных стратегий'**
  String get wdEmpty;

  /// No description provided for @wdProbing.
  ///
  /// In ru, this message translates to:
  /// **'Идёт подбор'**
  String get wdProbing;

  /// No description provided for @wdHistory.
  ///
  /// In ru, this message translates to:
  /// **'История событий'**
  String get wdHistory;

  /// No description provided for @wdReason.
  ///
  /// In ru, this message translates to:
  /// **'Последняя причина'**
  String get wdReason;

  /// No description provided for @wdUntil.
  ///
  /// In ru, this message translates to:
  /// **'До'**
  String get wdUntil;

  /// No description provided for @wdVerified.
  ///
  /// In ru, this message translates to:
  /// **'Проверено'**
  String get wdVerified;

  /// No description provided for @wdStrikes.
  ///
  /// In ru, this message translates to:
  /// **'Сбоев'**
  String get wdStrikes;

  /// No description provided for @wdMs.
  ///
  /// In ru, this message translates to:
  /// **'мс'**
  String get wdMs;

  /// No description provided for @wdSelected.
  ///
  /// In ru, this message translates to:
  /// **'Выбрано автоматически'**
  String get wdSelected;

  /// No description provided for @wdActivated.
  ///
  /// In ru, this message translates to:
  /// **'Резерв активирован'**
  String get wdActivated;

  /// No description provided for @wdRejected.
  ///
  /// In ru, this message translates to:
  /// **'Резерв отклонён'**
  String get wdRejected;

  /// No description provided for @wdFallback.
  ///
  /// In ru, this message translates to:
  /// **'Полный перебор стратегий'**
  String get wdFallback;

  /// No description provided for @wdIsolated.
  ///
  /// In ru, this message translates to:
  /// **'В карантине'**
  String get wdIsolated;

  /// No description provided for @wdReset.
  ///
  /// In ru, this message translates to:
  /// **'Смена сети'**
  String get wdReset;

  /// No description provided for @wdCancelled.
  ///
  /// In ru, this message translates to:
  /// **'Подбор отменён'**
  String get wdCancelled;

  /// Compact standby label on Home screen
  ///
  /// In ru, this message translates to:
  /// **'Горячий резерв'**
  String get watchdogStandbyLabel;

  /// Watchdog activity state when monitoring is active
  ///
  /// In ru, this message translates to:
  /// **'Активен'**
  String get watchdogStatusActive;

  /// Watchdog activity state when monitoring is inactive
  ///
  /// In ru, this message translates to:
  /// **'Неактивен'**
  String get watchdogStatusInactive;

  /// Watchdog status when IPC connection to daemon is lost
  ///
  /// In ru, this message translates to:
  /// **'Нет связи со службой'**
  String get watchdogStatusIpcLost;

  /// Watchdog status when connected daemon does not expose EngineStatus.watchdog
  ///
  /// In ru, this message translates to:
  /// **'Нет данных от службы'**
  String get watchdogStatusOldDaemon;

  /// Hint in Diagnostics Watchdog card when daemon does not send EngineStatus.watchdog
  ///
  /// In ru, this message translates to:
  /// **'Служба не передаёт телеметрию Watchdog (возможно, используется устаревшая версия).'**
  String get watchdogStatusOldDaemonHint;

  /// Standby unavailable reason: inactive
  ///
  /// In ru, this message translates to:
  /// **'Watchdog неактивен'**
  String get watchdogStandbyReasonInactive;

  /// Standby unavailable reason: Zapret mode
  ///
  /// In ru, this message translates to:
  /// **'Не используется в режиме Zapret'**
  String get watchdogStandbyReasonZapretMode;

  /// Standby unavailable reason: no pool
  ///
  /// In ru, this message translates to:
  /// **'Нет пула серверов'**
  String get watchdogStandbyReasonNoPool;

  /// Standby unavailable reason: unsupported strategy (random)
  ///
  /// In ru, this message translates to:
  /// **'Стратегия не поддерживается'**
  String get watchdogStandbyReasonUnsupportedStrategy;

  /// Standby unavailable reason: routing unavailable
  ///
  /// In ru, this message translates to:
  /// **'Маршрутизация недоступна'**
  String get watchdogStandbyReasonRoutingUnavailable;

  /// Standby unavailable reason: not ready yet
  ///
  /// In ru, this message translates to:
  /// **'Подготавливается'**
  String get watchdogStandbyReasonNotReady;

  /// Standby unavailable reason: TTL expired
  ///
  /// In ru, this message translates to:
  /// **'Резерв устарел'**
  String get watchdogStandbyReasonExpired;

  /// Standby unavailable reason: override clearing
  ///
  /// In ru, this message translates to:
  /// **'Сброс ручного выбора'**
  String get watchdogStandbyReasonOverrideClearing;

  /// Standby unavailable reason: candidate nodes quarantined
  ///
  /// In ru, this message translates to:
  /// **'Кандидаты в карантине'**
  String get watchdogStandbyReasonQuarantined;

  /// Standby unavailable reason: no eligible target
  ///
  /// In ru, this message translates to:
  /// **'Нет подходящего узла'**
  String get watchdogStandbyReasonNoEligibleTarget;

  /// Display label for a redacted node tag without revealing details
  ///
  /// In ru, this message translates to:
  /// **'Скрытый узел'**
  String get watchdogHiddenNode;

  /// Display label for an opaque node:<12hex> identifier
  ///
  /// In ru, this message translates to:
  /// **'Скрытый узел ({id})'**
  String watchdogHiddenNodeWithId(String id);

  /// Fallback target label when node or server id is unknown
  ///
  /// In ru, this message translates to:
  /// **'неизвестно'**
  String get watchdogUnknownTarget;

  /// Diagnostics Watchdog card row label for activity
  ///
  /// In ru, this message translates to:
  /// **'Активность'**
  String get watchdogFieldActivity;

  /// Diagnostics Watchdog card row label for effective profile
  ///
  /// In ru, this message translates to:
  /// **'Профиль'**
  String get watchdogFieldProfile;

  /// Diagnostics Watchdog card row label for thresholds source
  ///
  /// In ru, this message translates to:
  /// **'Источник настроек'**
  String get watchdogFieldThresholdsSource;

  /// Diagnostics Watchdog card row label for thresholds error
  ///
  /// In ru, this message translates to:
  /// **'Ошибка настроек'**
  String get watchdogFieldThresholdsError;

  /// Diagnostics Watchdog card row label for current node
  ///
  /// In ru, this message translates to:
  /// **'Текущий узел'**
  String get watchdogFieldCurrentNode;

  /// Diagnostics Watchdog card row label for hot standby
  ///
  /// In ru, this message translates to:
  /// **'Резерв'**
  String get watchdogFieldStandby;

  /// Diagnostics Watchdog card row label for standby observation age
  ///
  /// In ru, this message translates to:
  /// **'Давность'**
  String get watchdogFieldStaleness;

  /// Diagnostics Watchdog card row label for quarantined nodes count
  ///
  /// In ru, this message translates to:
  /// **'Карантин'**
  String get watchdogFieldQuarantine;

  /// Diagnostics Watchdog card row label for last auto-switch
  ///
  /// In ru, this message translates to:
  /// **'Последнее автопереключение'**
  String get watchdogFieldLastAutoSwitch;

  /// Thresholds source: builtin defaults
  ///
  /// In ru, this message translates to:
  /// **'Встроенные пороги'**
  String get watchdogThresholdsBuiltin;

  /// Thresholds source: external thresholds.json file
  ///
  /// In ru, this message translates to:
  /// **'Файл thresholds.json'**
  String get watchdogThresholdsFile;

  /// Thresholds source: error loading thresholds.json
  ///
  /// In ru, this message translates to:
  /// **'Ошибка файла порогов'**
  String get watchdogThresholdsError;

  /// Staleness label when standby observation is under 1 second old
  ///
  /// In ru, this message translates to:
  /// **'только что'**
  String get watchdogStalenessJustNow;

  /// Staleness label in seconds ago
  ///
  /// In ru, this message translates to:
  /// **'{seconds} с назад'**
  String watchdogStalenessSecondsAgo(int seconds);

  /// Staleness label in minutes ago
  ///
  /// In ru, this message translates to:
  /// **'{minutes} мин назад'**
  String watchdogStalenessMinutesAgo(int minutes);

  /// Staleness label in minutes and seconds ago
  ///
  /// In ru, this message translates to:
  /// **'{minutes} мин {seconds} с назад'**
  String watchdogStalenessMinutesSecondsAgo(int minutes, int seconds);

  /// Staleness label in hours ago
  ///
  /// In ru, this message translates to:
  /// **'{hours} ч назад'**
  String watchdogStalenessHoursAgo(int hours);

  /// Staleness with TTL duration
  ///
  /// In ru, this message translates to:
  /// **'{age} (TTL {ttl})'**
  String watchdogStalenessWithTtl(String age, String ttl);

  /// Staleness label when standby TTL has expired
  ///
  /// In ru, this message translates to:
  /// **'{age} (истёк TTL)'**
  String watchdogStalenessExpired(String age);

  /// TTL duration in seconds
  ///
  /// In ru, this message translates to:
  /// **'{seconds} с'**
  String watchdogTtlSeconds(int seconds);

  /// Russian pluralized quarantined nodes count in Watchdog card
  ///
  /// In ru, this message translates to:
  /// **'{count, plural, =0{Нет (0)} one{{count} узел} few{{count} узла} many{{count} узлов} other{{count} узлов}}'**
  String watchdogQuarantineCount(int count);

  /// Value when no Watchdog auto-switch has occurred
  ///
  /// In ru, this message translates to:
  /// **'Не было'**
  String get watchdogAutoSwitchNone;

  /// Auto-switch summary for intra-pool node switch
  ///
  /// In ru, this message translates to:
  /// **'Узел: {from} → {to}'**
  String watchdogAutoSwitchNode(String from, String to);

  /// Auto-switch summary for server entry failover
  ///
  /// In ru, this message translates to:
  /// **'Сервер: {from} → {to}'**
  String watchdogAutoSwitchEntry(String from, String to);

  /// Generic auto-switch transition arrow
  ///
  /// In ru, this message translates to:
  /// **'{from} → {to}'**
  String watchdogAutoSwitchTarget(String from, String to);

  /// Auto-switch description combined with timestamp or age
  ///
  /// In ru, this message translates to:
  /// **'{switchText} · {time}'**
  String watchdogAutoSwitchWithTime(String switchText, String time);

  /// Timeline item title when Watchdog standby becomes ready
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: резерв готов'**
  String get watchdogTimelineStandbyReadyTitle;

  /// Timeline summary when Watchdog standby becomes ready
  ///
  /// In ru, this message translates to:
  /// **'Подготовлен резервный узел: {node}'**
  String watchdogTimelineStandbyReadySummary(String node);

  /// Timeline item title when Watchdog standby changes
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: резерв обновлён'**
  String get watchdogTimelineStandbyChangedTitle;

  /// Timeline summary when Watchdog standby changes
  ///
  /// In ru, this message translates to:
  /// **'Резервный узел изменён: {from} → {to}'**
  String watchdogTimelineStandbyChangedSummary(String from, String to);

  /// Timeline item title when Watchdog standby is lost
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: резерв недоступен'**
  String get watchdogTimelineStandbyLostTitle;

  /// Timeline summary when Watchdog standby is lost without reason
  ///
  /// In ru, this message translates to:
  /// **'Резервный узел снят: {node}'**
  String watchdogTimelineStandbyLostSummary(String node);

  /// Timeline summary when Watchdog standby is lost with reason
  ///
  /// In ru, this message translates to:
  /// **'Резервный узел снят: {node} ({reason})'**
  String watchdogTimelineStandbyLostWithReasonSummary(
      String node, String reason);

  /// Timeline item title when Watchdog auto-switches node
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: автопереключение узла'**
  String get watchdogTimelineAutoSwitchNodeTitle;

  /// Timeline summary when Watchdog auto-switches node
  ///
  /// In ru, this message translates to:
  /// **'Автопереключение узла: {from} → {to}'**
  String watchdogTimelineAutoSwitchNodeSummary(String from, String to);

  /// Timeline item title when Watchdog auto-switches server
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: автопереключение сервера'**
  String get watchdogTimelineAutoSwitchServerTitle;

  /// Timeline summary when Watchdog auto-switches server
  ///
  /// In ru, this message translates to:
  /// **'Автопереключение сервера: {from} → {to}'**
  String watchdogTimelineAutoSwitchServerSummary(String from, String to);

  /// Timeline item title when Watchdog confirms network down
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: потеря сети'**
  String get watchdogTimelineNetworkDownTitle;

  /// Timeline summary when Watchdog confirms network down
  ///
  /// In ru, this message translates to:
  /// **'Watchdog подтвердил потерю сетевого подключения'**
  String get watchdogTimelineNetworkDownSummary;

  /// Timeline item title when Watchdog start fails
  ///
  /// In ru, this message translates to:
  /// **'Watchdog: ошибка запуска'**
  String get watchdogTimelineStartFailedTitle;

  /// Timeline summary when Watchdog start fails
  ///
  /// In ru, this message translates to:
  /// **'Не удалось запустить Watchdog: {detail}'**
  String watchdogTimelineStartFailedSummary(String detail);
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
