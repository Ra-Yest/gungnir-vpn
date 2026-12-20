// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Russian (`ru`).
class AppLocalizationsRu extends AppLocalizations {
  AppLocalizationsRu([String locale = 'ru']) : super(locale);

  @override
  String get appTitle => 'Gungnir VPN';

  @override
  String get navHome => 'Главная';

  @override
  String get navServers => 'Серверы';

  @override
  String get navRules => 'Правила';

  @override
  String get navZapret => 'Zapret';

  @override
  String get navDiagnostics => 'Проверка';

  @override
  String get navSettings => 'Настройки';

  @override
  String get actionConnect => 'Подключить';

  @override
  String get actionDisconnect => 'Отключить';

  @override
  String get actionCancel => 'Отмена';

  @override
  String get actionRetry => 'Повторить';

  @override
  String get actionConfirm => 'Подтвердить';

  @override
  String get actionClose => 'Закрыть';

  @override
  String get actionDetails => 'Подробнее';

  @override
  String get actionRenew => 'Продлить';

  @override
  String get actionRefresh => 'Обновить';

  @override
  String get actionAddSubscription => 'Добавить подписку';

  @override
  String get statusVpnOn => 'VPN включён';

  @override
  String get statusVpnOff => 'VPN выключен';

  @override
  String get statusConnecting => 'Подключаюсь…';

  @override
  String get statusConnectedUnverified => 'Подключено';

  @override
  String get statusCheckingChannel => 'Проверяю канал…';

  @override
  String get statusApplying => 'Применяю настройки…';

  @override
  String get statusDegraded => 'Связь нестабильна';

  @override
  String get statusSwitching => 'Меняю сервер';

  @override
  String get statusOffline => 'Нет сети';

  @override
  String get statusSuspended => 'Пауза';

  @override
  String get statusStopping => 'Отключаюсь…';

  @override
  String get statusFault => 'Не удалось запустить';

  @override
  String get trayShowWindow => 'Открыть окно';

  @override
  String get trayExitUi => 'Выход из UI';

  @override
  String routePlaceholder(String route) {
    return 'Раздел «$route» скоро появится';
  }

  @override
  String daysRemaining(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Осталось $count дней',
      many: 'Осталось $count дней',
      few: 'Осталось $count дня',
      one: 'Остался $count день',
      zero: 'Истекает сегодня',
    );
    return '$_temp0';
  }

  @override
  String serversCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count серверов',
      many: '$count серверов',
      few: '$count сервера',
      one: '$count сервер',
      zero: 'Нет серверов',
    );
    return '$_temp0';
  }

  @override
  String failoverProgress(int checked, int total) {
    String _temp0 = intl.Intl.pluralLogic(
      checked,
      locale: localeName,
      other: 'Проверено $checked из $total',
      many: 'Проверено $checked из $total',
      few: 'Проверено $checked из $total',
      one: 'Проверен $checked из $total',
    );
    return '$_temp0';
  }

  @override
  String secondsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count секунд',
      many: '$count секунд',
      few: '$count секунды',
      one: '$count секунда',
    );
    return '$_temp0';
  }

  @override
  String get orbActionToggle => 'Переключить VPN';

  @override
  String get orbActionSelectServer => 'Выбрать сервер';

  @override
  String orbStateLabel(String state) {
    return 'Состояние VPN: $state';
  }

  @override
  String get geoAttributionNote => 'по данным геолокации';

  @override
  String get streamerModeOnLabel =>
      'Режим стримера включён, нажмите чтобы показать IP';

  @override
  String get streamerModeOffLabel => 'Нажмите чтобы скрыть IP (режим стримера)';

  @override
  String leakExitPoint(String location) {
    return 'Выход: $location';
  }

  @override
  String leakPreviousIp(String ip) {
    return 'раньше $ip';
  }

  @override
  String leakDnsResolver(String dns) {
    return 'DNS-резолвер: $dns';
  }

  @override
  String get leakCardTitle => 'Проверка точки выхода';

  @override
  String get leakUnverified => 'Проверка канала выполняется…';

  @override
  String get nodeChipSelectHint => 'Открыть список серверов';

  @override
  String get nodeAutoLabel => 'Авто';

  @override
  String latencyMs(int ms) {
    return '$ms мс';
  }

  @override
  String get latencyUnavailable => '—';

  @override
  String get speedVpnLabel => 'VPN';

  @override
  String get speedDirectLabel => 'Direct';

  @override
  String speedBps(String value) {
    return '$value Б/с';
  }

  @override
  String speedKbps(String value) {
    return '$value КБ/с';
  }

  @override
  String speedMbps(String value) {
    return '$value МБ/с';
  }

  @override
  String speedGbps(String value) {
    return '$value ГБ/с';
  }

  @override
  String get speedDownloadLabel => 'Загрузка';

  @override
  String get speedUploadLabel => 'Отдача';

  @override
  String get subscriptionLabel => 'Подписка';

  @override
  String get subscriptionExpired => 'Подписка закончилась';

  @override
  String get subscriptionLessThanDay => '< 1 дн.';

  @override
  String subscriptionLessThanDayWithHours(int hours) {
    return '< 1 дн. ($hours ч)';
  }

  @override
  String get subscriptionUnlimitedSymbol => '∞';

  @override
  String get subscriptionUnlimitedLabel => 'Безлимит (∞)';

  @override
  String dataBytes(String value) {
    return '$value Б';
  }

  @override
  String dataKilobytes(String value) {
    return '$value КБ';
  }

  @override
  String dataMegabytes(String value) {
    return '$value МБ';
  }

  @override
  String dataGigabytes(String value) {
    return '$value ГБ';
  }

  @override
  String dataTerabytes(String value) {
    return '$value ТБ';
  }

  @override
  String get announceTitle => 'Объявление провайдера';

  @override
  String get announceDismissTooltip => 'Скрыть объявление';

  @override
  String get noticeDismissTooltip => 'Скрыть уведомление';

  @override
  String get deviceDetailsHeading => 'Данные устройства';

  @override
  String get deviceModelLabel => 'Модель';

  @override
  String get deviceOsLabel => 'Система';

  @override
  String get deviceHwidLabel => 'HWID';

  @override
  String get copyHwidLabel => 'Копировать HWID';

  @override
  String get hwidCopiedNotice => 'HWID скопирован';

  @override
  String get timelineEmpty => 'Событий пока нет';

  @override
  String stepDurationMs(int ms) {
    return '$ms мс';
  }

  @override
  String stepDurationSec(String seconds) {
    return '$seconds с';
  }

  @override
  String get stepStatusPending => 'Ожидание';

  @override
  String get stepStatusRunning => 'Выполняется';

  @override
  String get stepStatusPassed => 'Готово';

  @override
  String get stepStatusWarning => 'Предупреждение';

  @override
  String get stepStatusFailed => 'Ошибка';

  @override
  String get stepStatusCancelled => 'Отменено';

  @override
  String stepElapsedTotal(String duration) {
    return 'Время: $duration';
  }

  @override
  String get statusProbing => 'Выбираю сервер…';

  @override
  String get statusProbingSubtitle => 'Проверяю доступность серверов…';

  @override
  String get statusStartingSubtitle => 'Запускаю туннель';

  @override
  String get statusApplyingSubtitle => 'Проверяю соединение';

  @override
  String get statusRollback => 'Откат настроек…';

  @override
  String get statusRollbackSubtitle => 'Возвращаю прошлую конфигурацию';

  @override
  String get statusVerifying => 'Проверяю соединение…';

  @override
  String get statusDegradedSubtitle => 'Переключаюсь на другой сервер…';

  @override
  String statusSwitchingFromTo(String fromServer, String toServer) {
    return 'Был $fromServer, будет $toServer';
  }

  @override
  String get statusSwitchingSubtitle => 'Переключаюсь на новый сервер…';

  @override
  String get statusFailoverSearch => 'Ищу рабочий сервер';

  @override
  String get statusQuarantineSubtitle => 'Подбираю запасной маршрут…';

  @override
  String get statusOfflineSubtitle => 'Подключусь, когда сеть появится';

  @override
  String get statusSuspendedSubtitle => 'Компьютер спал, восстанавливаю';

  @override
  String statusFaultSubtitle(String reason) {
    return '$reason · Показать детали';
  }

  @override
  String homeLastServer(String server) {
    return 'Последний сервер: $server';
  }

  @override
  String get homeNoServerSelected => 'Сервер не выбран';

  @override
  String get modeVpn => 'VPN';

  @override
  String get modeZapret => 'Zapret';

  @override
  String get modeHybrid => 'Гибрид';

  @override
  String get modeSwitcherLabel => 'Режим работы';

  @override
  String get homeDefaultProfile => 'Мой провайдер';

  @override
  String get homeNoSubscription => 'Подписка не добавлена';

  @override
  String get homeAddSubscriptionBannerSubtitle =>
      'Добавьте ссылку подписки, чтобы загрузить серверы и подключиться';

  @override
  String get homeProfileChipTooltip => 'Информация о подписке';

  @override
  String get homeSettingsTooltip => 'Открыть настройки';

  @override
  String get homeVpnSpeedLabel => 'Скорость VPN';

  @override
  String get homeShortcutRules => 'Правила';

  @override
  String get homeShortcutCheck => 'Проверка';

  @override
  String get homeServersPanelEmpty =>
      'Серверы появятся после загрузки подписки';

  @override
  String get homeServersOpenAll => 'Все серверы';

  @override
  String get homeSubscriptionSheetTitle => 'Подписка';

  @override
  String homeLastUpdatedLabel(String date) {
    return 'Обновлено: $date';
  }

  @override
  String get homeOpenCabinet => 'Кабинет';

  @override
  String get homeOpenSupport => 'Поддержка';

  @override
  String homeErrorPrefix(String message) {
    return 'Ошибка: $message';
  }

  @override
  String get homeDetailsDialogTitle => 'Подробности';

  @override
  String homeUrlCopiedNotice(String url) {
    return 'Ссылка скопирована: $url';
  }

  @override
  String get serversSearchHint => 'Поиск по названию или стране';

  @override
  String get serversFilterAll => 'Все';

  @override
  String get serversFilterFavorites => 'Избранные';

  @override
  String get serversPinnedAutoSection => 'Автовыбор';

  @override
  String get serversRecentSection => 'Недавние';

  @override
  String get serversAllSection => 'Все серверы';

  @override
  String serversStubSection(int count) {
    return 'Заглушки провайдера ($count)';
  }

  @override
  String get serversEmptyTitle => 'Нет серверов';

  @override
  String get serversEmptySubtitle =>
      'Добавьте или обновите подписку, чтобы загрузить список серверов';

  @override
  String get serversSearchEmptyTitle => 'Ничего не найдено';

  @override
  String get serversSearchEmptySubtitle =>
      'Попробуйте изменить запрос или сбросить фильтр избранного';

  @override
  String get serversResetFilters => 'Сбросить фильтры';

  @override
  String get serversPingAll => 'Проверить пинг';

  @override
  String serversPingProgress(int completed, int total) {
    return 'Проверка пинга: $completed из $total';
  }

  @override
  String get serversPingActiveTunnelHint => 'Пинг через активный туннель';

  @override
  String serversPingCachedHint(String network) {
    return 'Кэш пинга · $network';
  }

  @override
  String get serversAddFavoriteTooltip => 'Добавить в избранное';

  @override
  String get serversRemoveFavoriteTooltip => 'Убрать из избранного';

  @override
  String serversNodeCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count узлов',
      many: '$count узлов',
      few: '$count узла',
      one: '$count узел',
    );
    return '$_temp0';
  }

  @override
  String get serversCountryOther => 'Другие';

  @override
  String get serversStubBadge => 'Заглушка';

  @override
  String get subscriptionTrafficLabel => 'Трафик';

  @override
  String get subscriptionDeleteButton => 'Удалить';

  @override
  String get subscriptionChangeButton => 'Добавить / сменить подписку';

  @override
  String get subscriptionDeleteConfirmTitle => 'Удалить подписку?';

  @override
  String get subscriptionDeleteConfirmMessage =>
      'Профиль и список серверов этой подписки будут удалены с устройства.';

  @override
  String get subscriptionDeleteConfirmWarning =>
      'После удаления потребуется повторно импортировать ссылку подписки.';

  @override
  String get subscriptionDeviceSectionTitle => 'Устройство (HWID)';

  @override
  String get subscriptionHwidStatusActive => 'Активен';

  @override
  String get subscriptionHwidStatusInactive => 'Не активен';

  @override
  String get subscriptionHwidStatusLimitReached => 'Достигнут лимит устройств';

  @override
  String get subscriptionHwidStatusNotSupported =>
      'Не поддерживается провайдером';

  @override
  String subscriptionHwidLimitValue(int limit) {
    return 'Лимит: $limit устр.';
  }

  @override
  String get subscriptionHwidAlwaysEnabledNote =>
      'Провайдер требует обязательный HWID для этой подписки';

  @override
  String get subscriptionResetHwidButton => 'Сбросить HWID';

  @override
  String get subscriptionResetHwidTitle => 'Сбросить HWID?';

  @override
  String get subscriptionResetHwidMessage =>
      'Для этого устройства будет сгенерирован новый идентификатор X-HWID.';

  @override
  String get subscriptionResetHwidWarning =>
      'В Remnawave новый X-HWID займёт новый слот устройства, а не освободит старый.';

  @override
  String get subscriptionValidUntil => 'Действует бессрочно';

  @override
  String get onboardingTitle => 'Настройка Gungnir VPN';

  @override
  String get onboardingStepImport => '1. Подписка';

  @override
  String get onboardingStepProfile => '2. Профиль';

  @override
  String get onboardingStepTrust => '3. Доверие';

  @override
  String get onboardingStepConnect => '4. Запуск';

  @override
  String get onboardingImportHeading => 'Добавьте подписку';

  @override
  String get onboardingImportSubtitle =>
      'Вставьте ссылку https://, happ:// или v2raytun:// из буфера обмена или введите вручную.';

  @override
  String get onboardingUrlLabel => 'Ссылка подписки или deep link';

  @override
  String get onboardingUrlHint => 'https://example.com/sub/... или happ://...';

  @override
  String get onboardingPasteClipboard => 'Вставить';

  @override
  String get onboardingClipboardDetected => 'Найдена ссылка в буфере обмена';

  @override
  String get onboardingClipboardUse => 'Использовать';

  @override
  String get onboardingSubmitUrl => 'Загрузить профиль';

  @override
  String get onboardingInvalidUrlError =>
      'Введите корректную ссылку подписки (https://, http://, happ:// или v2raytun://)';

  @override
  String get onboardingLoadingProfile => 'Загружаем профиль и серверы…';

  @override
  String get onboardingProfileReadyTitle => 'Профиль загружен';

  @override
  String get onboardingContinue => 'Продолжить';

  @override
  String get onboardingBack => 'Назад';

  @override
  String get onboardingTrustTitle => 'Что с вашими данными';

  @override
  String get onboardingTrustLocalTitle => 'Локальное хранение секретов';

  @override
  String get onboardingTrustLocalBody =>
      'Ссылка подписки и ключи шифруются на вашем ПК через Windows DPAPI и не передаются сторонним серверам.';

  @override
  String get onboardingTrustGeoTitle => 'Проверка точки выхода';

  @override
  String get onboardingTrustGeoBody =>
      'После запуска выполняется короткий запрос через туннель для показа страны и IP выхода. В режиме стримера IP скрывается.';

  @override
  String get onboardingTrustLogsTitle => 'Приватность логов и отчётов';

  @override
  String get onboardingTrustLogsBody =>
      'Отправка отчётов о сбоях выключена по умолчанию, а токены и ключи автоматически маскируются.';

  @override
  String get onboardingTrustServiceTitle => 'Работа в фоне и трее';

  @override
  String get onboardingTrustServiceBody =>
      'Служба Windows управляет туннелем независимо от окна: закрытие окна сворачивает приложение в системный трей.';

  @override
  String get onboardingFirstConnectTitle => 'Первый запуск';

  @override
  String get onboardingFirstConnectSubtitle =>
      'Нажмите «Подключиться», чтобы проверить маршрут и точку выхода.';

  @override
  String get onboardingTrayHint =>
      'Совет: при закрытии окна VPN продолжит работать в системном трее Windows.';

  @override
  String get onboardingFinishButton => 'Перейти на Главную';

  @override
  String get onboardingRetryOffline => 'Проверить снова';

  @override
  String get onboardingSkipToHome => 'Пропустить';

  @override
  String get rulesTabApps => 'Приложения';

  @override
  String get rulesTabSites => 'Сайты';

  @override
  String get rulesTabMode => 'Режим';

  @override
  String get rulesAppPolicyTitle => 'Политика для приложений';

  @override
  String get rulesAppPolicyAllViaVpn => 'Все через VPN';

  @override
  String get rulesAppPolicyAllExceptSelected => 'Все, кроме выбранных';

  @override
  String get rulesAppPolicyOnlySelected => 'Только выбранные';

  @override
  String get rulesAppSearchHint => 'Поиск по приложениям и пресетам';

  @override
  String get rulesAppInputLabel => 'Файл .exe или путь к директории';

  @override
  String get rulesAppInputHint =>
      'Например: discord.exe или C:\\Program Files\\App';

  @override
  String get rulesAppPickExe => 'Выбрать .exe';

  @override
  String get rulesAppPickDirectory => 'Выбрать папку';

  @override
  String get rulesAppAddButton => 'Добавить';

  @override
  String get rulesAppInvalidPath =>
      'Укажите имя .exe или путь к папке без управляющих символов и ..';

  @override
  String get rulesAppAllViaVpnHint =>
      'При политике «Все через VPN» список исключений сохранён, но не применяется.';

  @override
  String get rulesPresetsTitle => 'Пресеты';

  @override
  String get rulesPresetProvider => 'Настройки провайдера';

  @override
  String rulesPresetProviderSubtitle(int count) {
    return 'Список приложений из подписки (per-app-proxy-list): $count';
  }

  @override
  String get rulesPresetProviderEmpty =>
      'Провайдер не передал список приложений (per-app-proxy-list)';

  @override
  String get rulesPresetBanks => 'Банки';

  @override
  String get rulesPresetMessengers => 'Мессенджеры';

  @override
  String get rulesPresetRu => 'РФ напрямую';

  @override
  String rulesAppListTitle(int count) {
    return 'Правила приложений ($count)';
  }

  @override
  String get rulesAppEmptyTitle => 'Нет правил для приложений';

  @override
  String get rulesAppEmptySubtitle =>
      'Добавьте .exe, путь к папке или примените пресет выше';

  @override
  String get rulesRemoveTooltip => 'Удалить правило';

  @override
  String get rulesPickDialogTitleExe => 'Путь к .exe';

  @override
  String get rulesPickDialogTitleDir => 'Путь к директории приложения';

  @override
  String get rulesRuPresetTitle => 'Российские сервисы напрямую';

  @override
  String get rulesRuPresetSubtitle =>
      'Домены .ru, .su и .рф направляются в обход VPN';

  @override
  String get rulesDomainInputLabel => 'Домен или CIDR';

  @override
  String get rulesDomainInputHint => 'example.com или 192.168.0.0/16';

  @override
  String get rulesDomainActionDirect => 'Напрямую';

  @override
  String get rulesDomainActionProxy => 'Через VPN';

  @override
  String get rulesDomainActionBlock => 'Блок';

  @override
  String get rulesDomainAddButton => 'Добавить правило';

  @override
  String get rulesDomainPasteClipboard => 'Импорт из буфера';

  @override
  String get rulesDomainInvalid =>
      'Введите корректный домен или IPv4/IPv6 CIDR';

  @override
  String get rulesDomainClipboardEmpty =>
      'В буфере обмена не найдено корректных доменов или CIDR';

  @override
  String rulesDomainImportedCount(int count) {
    return 'Импортировано правил: $count';
  }

  @override
  String rulesDomainListTitle(int count) {
    return 'Правила сайтов ($count)';
  }

  @override
  String get rulesDomainEmptyTitle => 'Нет пользовательских правил сайтов';

  @override
  String get rulesDomainEmptySubtitle =>
      'Добавьте домен вручную или импортируйте список из буфера обмена';

  @override
  String get rulesModeTitle => 'Режим правил маршрутизации';

  @override
  String get rulesModeUseProvider => 'Использовать правила провайдера';

  @override
  String get rulesModeUseProviderSubtitle =>
      'Сначала срабатывают ваши правила (после Правила 0), затем правила режима и подписки';

  @override
  String get rulesModeOnlyUser => 'Только мои правила';

  @override
  String get rulesModeOnlyUserSubtitle =>
      'Отключает правила маршрутизации провайдера из подписки';

  @override
  String get rulesTestRouteTitle => 'Почему так?';

  @override
  String get rulesTestRouteSubtitle =>
      'Проверьте итоговый маршрут с учётом Правила 0, пользовательских правил и режима';

  @override
  String get rulesTestRouteDomainLabel => 'Домен';

  @override
  String get rulesTestRouteIpLabel => 'IP-адрес';

  @override
  String get rulesTestRouteProcessLabel => 'Процесс (.exe)';

  @override
  String get rulesTestRoutePortLabel => 'Порт';

  @override
  String get rulesTestRouteProtocolLabel => 'Протокол';

  @override
  String get rulesTestRouteButton => 'Проверить маршрут';

  @override
  String get rulesTestRouteInputRequired =>
      'Укажите домен, IP, процесс, порт или протокол для проверки';

  @override
  String get rulesTestRouteInvalidPort =>
      'Порт должен быть числом от 1 до 65535';

  @override
  String get rulesTestRouteViaVpn => 'Через VPN';

  @override
  String get rulesTestRouteDirect => 'Напрямую';

  @override
  String get rulesTestRouteBlocked => 'Заблокировано';

  @override
  String rulesTestRouteOutboundLabel(String tag) {
    return 'Outbound: $tag';
  }

  @override
  String rulesTestRouteMatchedLabel(String rule) {
    return 'Правило: $rule';
  }

  @override
  String get rulesHotAppliedNotice => 'Изменения применены без перезапуска';

  @override
  String get settingsSectionGeneral => 'Общие';

  @override
  String get settingsAutoconnectBoot => 'Автоподключение при запуске Windows';

  @override
  String get settingsAutoconnectLaunch =>
      'Автоподключение при старте приложения';

  @override
  String get settingsMinimizeToTray => 'Сворачивать в трей при закрытии окна';

  @override
  String get settingsGlobalHotkey => 'Глобальный хоткей';

  @override
  String get settingsGlobalHotkeyHint => 'Ctrl+Alt+V';

  @override
  String get settingsApplyButton => 'Применить';

  @override
  String get settingsSectionConnection => 'Подключение';

  @override
  String get settingsTransport => 'Режим подключения';

  @override
  String get transportTun => 'TUN';

  @override
  String get transportProxy => 'Системный прокси';

  @override
  String get transportProxyFailed => 'Не удалось настроить системный прокси';

  @override
  String get settingsTransportHint =>
      'Системный прокси работает только в приложениях, которые учитывают настройки Windows. UDP и правила для отдельных приложений недоступны.';

  @override
  String get settingsWatchdogProfile => 'Профиль энергосбережения Watchdog';

  @override
  String get settingsWatchdogAuto => 'Авто';

  @override
  String get settingsWatchdogNormal => 'Обычный';

  @override
  String get settingsWatchdogEco => 'Экономный';

  @override
  String get settingsIpv6Policy => 'Политика IPv6';

  @override
  String get settingsIpv6Block => 'Блокировать';

  @override
  String get settingsIpv6RouteViaTun => 'Через туннель';

  @override
  String get settingsIpv6Direct => 'Напрямую';

  @override
  String get settingsAllowLan => 'Разрешить доступ к LAN';

  @override
  String get settingsSectionSubscriptions => 'Подписки';

  @override
  String get settingsUpdateInterval => 'Интервал автообновления';

  @override
  String settingsUpdateIntervalHours(int hours) {
    return 'Каждые $hours ч';
  }

  @override
  String get settingsHwidLockedNote =>
      'Сброс HWID заблокирован политикой подписки (subscription-always-hwid-enable)';

  @override
  String get settingsNoSubscriptionHwid =>
      'Добавьте подписку для просмотра и сброса X-HWID';

  @override
  String get settingsAddSubscriptionWizard =>
      'Добавить подписку / Мастер настройки';

  @override
  String get settingsSectionUpdates => 'Обновления';

  @override
  String get settingsCheckAppUpdates => 'Проверить обновления приложения';

  @override
  String settingsAppUpToDate(String version) {
    return 'Установлена актуальная версия ($version)';
  }

  @override
  String settingsAppUpdateAvailable(String version) {
    return 'Доступна новая версия: $version';
  }

  @override
  String get settingsDownloadAndInstallUpdate => 'Скачать и установить';

  @override
  String get settingsDownloadingUpdate => 'Скачивание и проверка...';

  @override
  String get settingsUpdateIntegrityError =>
      'Ошибка проверки целостности (SHA-256): скачанный файл удалён.';

  @override
  String get settingsZapretPackageTitle => 'Пакет Zapret';

  @override
  String settingsZapretVersion(String version) {
    return 'Версия: $version';
  }

  @override
  String get settingsZapretNotInstalled => 'Не установлен';

  @override
  String get settingsZapretUpdateButton => 'Обновить Zapret';

  @override
  String get settingsZapretRollbackButton => 'Откатить Zapret';

  @override
  String get settingsSectionAdvanced => 'Для опытных';

  @override
  String get settingsAdvancedSubtitle =>
      'MTU, bootstrap DNS, закрепление IP узла';

  @override
  String get settingsMtuLabel => 'MTU туннеля (576–9000)';

  @override
  String get settingsMtuInvalid =>
      'MTU должен быть целым числом от 576 до 9000';

  @override
  String get settingsBootstrapDnsLabel => 'Bootstrap DNS';

  @override
  String get settingsBootstrapDnsHint =>
      '1.1.1.1 или https://dns.example/dns-query';

  @override
  String get settingsBootstrapDnsInvalid =>
      'Укажите IP-адрес или https:// / tls:// URL';

  @override
  String get settingsPinLastWorkingIp => 'Закрепить последний рабочий IP узлов';

  @override
  String get settingsPinLastWorkingIpSubtitle =>
      'Подменяет address на последний рабочий IP при наличии serverName';

  @override
  String get settingsSectionPrivacy => 'Приватность';

  @override
  String get settingsStreamerMode => 'Streamer Mode';

  @override
  String get settingsStreamerModeSubtitle =>
      'Скрывает IP-адрес выхода на Главной, в Серверах и проверке утечек';

  @override
  String get settingsCrashReports => 'Отправка отчётов о сбоях';

  @override
  String get settingsCrashReportsSubtitle => 'По умолчанию выключена';

  @override
  String get settingsLogMaskingTitle => 'Маскировка секретов в логах';

  @override
  String get settingsLogMaskingAlwaysOn => 'Всегда включена';

  @override
  String get settingsLocationUrlNote =>
      'Определение страны и IP выхода (locationUrl) выполняется через туннель (probe-inbound) без передачи ваших ключей и подписки.';

  @override
  String get settingsSectionAbout => 'О программе';

  @override
  String settingsAppVersionLabel(String version) {
    return 'Приложение: $version';
  }

  @override
  String settingsEngineVersionLabel(String version) {
    return 'Engine: $version';
  }

  @override
  String settingsXrayVersionLabel(String version) {
    return 'Xray: $version';
  }

  @override
  String settingsLibxrayVersionLabel(String version) {
    return 'libXray: $version';
  }

  @override
  String get settingsVersionUnknown => '—';

  @override
  String get settingsLicensesButton => 'Лицензии открытого ПО';

  @override
  String get zapretScreenTitle => 'Zapret';

  @override
  String get zapretScreenSubtitle =>
      'Обход DPI для YouTube и Discord на Windows (Flowseal v1.10.4+)';

  @override
  String get zapretConsentTitle => 'Установка пакета Zapret';

  @override
  String get zapretConsentBody =>
      'Бинарные файлы Flowseal/zapret-discord-youtube (winws.exe, WinDivert) загружаются отдельно от установщика и проверяются по SHA-256.';

  @override
  String get zapretDefenderNote =>
      'Защитник Windows может ложно реагировать на драйвер WinDivert — при необходимости добавьте папку Zapret в исключения.';

  @override
  String get zapretInstallButton => 'Установить Zapret';

  @override
  String get zapretUpdateButton => 'Обновить пакет';

  @override
  String get zapretRollbackButton => 'Откатить версию';

  @override
  String get zapretRollbackConfirmTitle => 'Откатить версию Zapret?';

  @override
  String zapretRollbackConfirmMessage(String version) {
    return 'Будет восстановлена предыдущая версия пакета Zapret ($version).';
  }

  @override
  String get zapretStatusRunning => 'Служба Zapret активна';

  @override
  String get zapretStatusStopped => 'Служба Zapret остановлена';

  @override
  String zapretPreviousVersion(String version) {
    return 'Предыдущая: $version';
  }

  @override
  String get zapretAutoProbeTitle => 'Автоподбор стратегии';

  @override
  String get zapretAutoProbeSubtitle =>
      'Поочерёдно проверяет доступные стратегии обхода DPI и выбирает рабочую.';

  @override
  String get zapretAutoProbeButton => 'Подобрать автоматически';

  @override
  String get zapretAutoProbeRunning => 'Идёт подбор стратегии…';

  @override
  String get zapretStrategyTitle => 'Активная стратегия';

  @override
  String get zapretStrategySubtitle =>
      'Выбор стратегии передаётся демону строго по идентификатору манифеста.';

  @override
  String get zapretStrategyRecommended => 'Рекомендуемая';

  @override
  String get zapretStrategyEmpty =>
      'Список стратегий пуст. Установите или обновите пакет Zapret.';

  @override
  String get zapretGameFilterTitle => 'Игровой фильтр (GameFilter)';

  @override
  String get zapretGameFilterSubtitle =>
      'Диапазон TCP-портов, обрабатываемых winws.exe.';

  @override
  String get zapretGameFilterOff => 'Выключен';

  @override
  String get zapretGameFilterRtmpSafe =>
      'Игры без поломки стримов (без RTMP 1935: 1024-1934, 1936-65535)';

  @override
  String get zapretGameFilterFull => 'Полный диапазон (1024-65535)';

  @override
  String get zapretGameFilterWebRtcWarning =>
      'Внимание: полный диапазон может вызывать утечку реального IP через WebRTC и конфликтовать со стримингом в OBS (порт 1935).';

  @override
  String get zapretIpsetTitle => 'Режим ipset';

  @override
  String get zapretIpsetSubtitle =>
      'Определяет, для каких IP-адресов применяется обход DPI.';

  @override
  String get zapretIpsetAll => 'Все IP';

  @override
  String get zapretIpsetList => 'Только по списку';

  @override
  String get zapretIpsetOff => 'Выключен';

  @override
  String get zapretUserListTitle => 'Пользовательский список доменов';

  @override
  String get zapretUserListSubtitle =>
      'Файл lists/list-general-user.txt (по одному домену на строку). Используется также в режиме «Гибрид».';

  @override
  String get zapretUserListHint => 'youtube.com\ndiscord.com';

  @override
  String get zapretUserListSaveButton => 'Сохранить список';

  @override
  String zapretUserListSavedNotice(int count) {
    return 'Список сохранён (строк: $count)';
  }

  @override
  String get zapretDiscordTitle => 'Восстановление Discord';

  @override
  String get zapretDiscordSubtitle =>
      'Очищает кэш всех 4 веток Discord (Stable, PTB, Canary, Development) для устранения зависания обновлений и голоса.';

  @override
  String get zapretDiscordClearButton => 'Починить Discord (очистить кэш)';

  @override
  String zapretDiscordClearedResult(String branches, String size) {
    return 'Очищено веток: $branches · освобождено $size';
  }

  @override
  String get zapretDiscordBranchNone => 'кэш уже пуст';

  @override
  String get zapretErrorTitle => 'Ошибка Zapret';

  @override
  String get trayServersSubmenu => 'Серверы';

  @override
  String get trayModeSubmenu => 'Режим';

  @override
  String get trayExitUiKeepService => 'Выход из UI (служба продолжит работать)';

  @override
  String trayTooltipServerSpeed(String status, String server, String speed) {
    return '$status · $server · ↓$speed';
  }

  @override
  String trayTooltipServer(String status, String server) {
    return '$status · $server';
  }

  @override
  String get toastNodeSwitchedTitle => 'Сервер переключён';

  @override
  String toastNodeSwitchedBody(String server) {
    return 'Новый активный узел: $server';
  }

  @override
  String get toastSubExpiringTitle => 'Подписка скоро истекает';

  @override
  String toastSubExpiringDaysBody(int days) {
    String _temp0 = intl.Intl.pluralLogic(
      days,
      locale: localeName,
      other: 'Осталось $days дней. Продлите подписку.',
      many: 'Осталось $days дней. Продлите подписку.',
      few: 'Осталось $days дня. Продлите подписку.',
      one: 'Остался $days день. Продлите подписку.',
    );
    return '$_temp0';
  }

  @override
  String get toastSubExpiringLessThanDayBody =>
      'Осталось меньше дня. Продлите подписку.';

  @override
  String toastQuota90Title(int percent) {
    return 'Использовано $percent% трафика';
  }

  @override
  String get toastQuota90Body => 'Приближается лимит трафика по подписке.';

  @override
  String get toastUpdateReadyTitle => 'Доступно обновление';

  @override
  String toastUpdateReadyBody(String version) {
    return 'Доступна новая версия $version.';
  }

  @override
  String get checkScreenTitle => 'Проверка и диагностика';

  @override
  String get checkScreenSubtitle =>
      'Проверка утечек, 6-шаговая диагностика, сброс сети и журнал переходов';

  @override
  String get checkTabDiagnostics => 'Диагностика';

  @override
  String get checkTabTimeline => 'Журнал';

  @override
  String get checkSomethingWrongTitle => 'Что-то не так?';

  @override
  String get checkSomethingWrongSubtitle =>
      'Пошагово проверяет сеть, DNS, подписку, сервер, туннель и утечки.';

  @override
  String get checkStartDiagnosticsButton => 'Запустить проверку';

  @override
  String get checkDiagnosticsRunning => 'Выполняется диагностика…';

  @override
  String get checkResetNetworkTitle => 'Сброс сетевого стека';

  @override
  String get checkResetNetworkSubtitle =>
      'Восстанавливает системные настройки DNS, маршруты и адаптеры Windows после сбоя.';

  @override
  String get checkResetNetworkButton => 'Сбросить сеть';

  @override
  String get checkResetNetworkConfirmTitle => 'Сбросить сетевые настройки?';

  @override
  String get checkResetNetworkConfirmMessage =>
      'Служба очистит кэш DNS, сбросит маршруты туннеля и перезапустит сетевые параметры.';

  @override
  String get checkResetNetworkConfirmWarning =>
      'Текущее VPN-соединение может кратковременно прерваться.';

  @override
  String checkResetNetworkResultSuccess(String summary) {
    return 'Сеть сброшена: $summary';
  }

  @override
  String checkResetNetworkResultFailed(String summary) {
    return 'Не удалось сбросить сеть: $summary';
  }

  @override
  String get checkExportTitle => 'Экспорт диагностики и логи';

  @override
  String get checkExportSubtitle =>
      'Архив формируется службой с принудительной маскировкой токенов, UUID и ключей.';

  @override
  String get checkExportIncludeLogs =>
      'Включить маскированные логи ядра и службы';

  @override
  String get checkExportButton => 'Экспортировать диагностику';

  @override
  String checkExportPathLabel(String path) {
    return 'Файл: $path';
  }

  @override
  String checkExportSizeLabel(String size) {
    return 'Размер: $size';
  }

  @override
  String get checkExportSecretsMasked => 'Секреты замаскированы';

  @override
  String checkDaemonLogPathLabel(String path) {
    return 'Логи службы: $path';
  }

  @override
  String checkExportDirLabel(String path) {
    return 'Папка экспорта: $path';
  }

  @override
  String get checkLogViewerTitle => 'Маскированный журнал диагностики';

  @override
  String get checkLogViewerCopyButton => 'Копировать сводку';

  @override
  String get checkLogViewerCopiedNotice => 'Маскированная сводка скопирована';

  @override
  String get checkTimelineLoadMore => 'Загрузить ещё';

  @override
  String checkTimelineTransitionLabel(String fromState, String toState) {
    return '$fromState → $toState';
  }

  @override
  String get checkErrorTitle => 'Ошибка диагностики';

  @override
  String get checkStateQuarantine => 'Карантин';

  @override
  String get checkStateFailover => 'Резервный маршрут';

  @override
  String get checkStateAttention => 'Требуется внимание';

  @override
  String get checkRestartServiceButton => 'Перезапустить службу';

  @override
  String get checkRestartServiceRunning => 'Перезапускаем службу…';

  @override
  String get checkRestartServiceConfirmTitle => 'Перезапустить службу?';

  @override
  String get checkRestartServiceConfirmMessage =>
      'Служба Gungnir VPN будет остановлена и запущена заново через диспетчер служб Windows.';

  @override
  String get checkRestartServiceConfirmWarning =>
      'Активное VPN-соединение кратковременно прервётся.';

  @override
  String get checkRestartServiceResultSuccessTitle => 'Служба перезапущена';

  @override
  String get checkRestartServiceResultSuccessHint =>
      'Подключение к службе и актуальное состояние восстановлены.';

  @override
  String get checkRestartServiceResultFailedTitle =>
      'Не удалось перезапустить службу';

  @override
  String get checkRestartServiceErrorNotInstalled =>
      'Служба GungnirVPNDaemon не установлена в системе (возможно, демон запущен в консольном режиме --console).';

  @override
  String get checkRestartServiceErrorAccessDenied =>
      'Недостаточно прав для перезапуска службы GungnirVPNDaemon.';

  @override
  String get checkRestartServiceErrorStopTimeout =>
      'Служба не остановилась в отведённое время.';

  @override
  String get checkRestartServiceErrorStartTimeout =>
      'Служба не запустилась в отведённое время.';

  @override
  String checkRestartServiceErrorGeneric(String detail) {
    return 'Ошибка при перезапуске службы: $detail';
  }

  @override
  String get trayRestartService => 'Перезапустить службу';

  @override
  String get flyoutExpandTooltip => 'Открыть полностью';

  @override
  String get flyoutQuickServersTitle => 'Быстрый выбор';

  @override
  String get flyoutFavoritesTitle => 'Избранные';

  @override
  String get flyoutBadgeOnline => 'В сети';

  @override
  String get flyoutBadgeConnecting => 'Запуск';

  @override
  String get flyoutBadgeDegraded => 'Нестабильно';

  @override
  String get flyoutBadgeAttention => 'Внимание';

  @override
  String get flyoutBadgeFault => 'Сбой';

  @override
  String get flyoutBadgeOffline => 'Офлайн';

  @override
  String get flyoutBadgeOff => 'Выключен';

  @override
  String get settingsThemeTitle => 'Тема оформления';

  @override
  String get settingsThemeSystem => 'Системная';

  @override
  String get settingsThemeDark => 'Тёмная';

  @override
  String get settingsThemeLight => 'Светлая';

  @override
  String get subscriptionsActive => 'Активная';

  @override
  String get subscriptionsAddUrl => 'Добавить подписку';

  @override
  String get subscriptionsUrlHint => 'Ссылка на подписку';

  @override
  String get subscriptionsPaste => 'Вставить';

  @override
  String get subscriptionsSwitch => 'Сделать активной';

  @override
  String get manualServerAdd => 'Добавить сервер (vless://)';

  @override
  String get manualServerBadge => 'Ручной';

  @override
  String get manualServerUrlHint => 'Ссылка vless://';

  @override
  String get manualServerNameHint => 'Название (необязательно)';

  @override
  String get manualServerDelete => 'Удалить ручной сервер';

  @override
  String get manualServerDeleteMessage =>
      'Удалить этот сервер из списка и избранного?';

  @override
  String get subscriptionDeleteOneMessage =>
      'Удалить выбранную подписку и её серверы?';

  @override
  String get settingsSectionBackup => 'Резервная копия';

  @override
  String get settingsBackupIncludeSecretsTitle =>
      'Включить ссылки подписок и ручные серверы';

  @override
  String get settingsBackupIncludeSecretsWarning =>
      'Файл будет содержать секретные ссылки. Храните его в надёжном месте.';

  @override
  String get settingsBackupExportButton => 'Экспортировать настройки';

  @override
  String get settingsBackupImportButton => 'Импортировать настройки';

  @override
  String get settingsBackupExportSuccess =>
      'Резервная копия настроек сохранена.';

  @override
  String settingsBackupImportSuccess(int subscriptions, int manualServers) {
    return 'Резервная копия применена (подписок: $subscriptions, ручных серверов: $manualServers).';
  }

  @override
  String get settingsBackupImportConfirmTitle =>
      'Импортировать резервную копию?';

  @override
  String get settingsBackupImportConfirmButton => 'Импортировать';

  @override
  String get settingsBackupImportConfirmWarning =>
      'Текущие настройки, правила и список избранного будут перезаписаны данными из файла.';

  @override
  String settingsBackupPreviewSchema(int version) {
    return 'Версия схемы: $version';
  }

  @override
  String settingsBackupPreviewSettings(String status) {
    return 'Настройки: $status';
  }

  @override
  String settingsBackupPreviewRules(String status) {
    return 'Правила маршрутизации: $status';
  }

  @override
  String settingsBackupPreviewFavorites(int count) {
    return 'Избранных серверов: $count';
  }

  @override
  String settingsBackupPreviewSubscriptions(int count) {
    return 'Подписок: $count';
  }

  @override
  String settingsBackupPreviewManualServers(int count) {
    return 'Ручных серверов: $count';
  }

  @override
  String get settingsBackupPreviewIncluded => 'включены';

  @override
  String get settingsBackupPreviewNotIncluded => 'не заданы';

  @override
  String get settingsBackupErrorTooLarge =>
      'Файл слишком большой (максимум 256 КиБ).';

  @override
  String get settingsBackupErrorEmpty => 'Файл резервной копии пуст.';

  @override
  String get settingsBackupErrorInvalidJson =>
      'Файл повреждён или не является корректным JSON резервной копии.';

  @override
  String get settingsBackupErrorUnsupportedSchema =>
      'Неподдерживаемая версия схемы резервной копии.';

  @override
  String get settingsBackupErrorInvalidFormat =>
      'Неверный формат резервной копии настроек.';

  @override
  String settingsBackupErrorSaveFailed(String message) {
    return 'Не удалось сохранить резервную копию: $message';
  }

  @override
  String settingsBackupErrorImportFailed(String message) {
    return 'Не удалось импортировать резервную копию: $message';
  }

  @override
  String get watchdogCardTitle => 'Watchdog и горячий резерв';

  @override
  String get wdStrategy => 'Активная стратегия';

  @override
  String get wdManual => 'Ручной выбор';

  @override
  String get wdAuto => 'Автоподбор';

  @override
  String get wdCheck => 'Последняя проверка';

  @override
  String get wdNext => 'Следующая проверка';

  @override
  String get wdPass => 'Успешно';

  @override
  String get wdFail => 'Сбой проверки';

  @override
  String get wdEmpty => 'Нет резервных стратегий';

  @override
  String get wdProbing => 'Идёт подбор';

  @override
  String get wdHistory => 'История событий';

  @override
  String get wdReason => 'Последняя причина';

  @override
  String get wdUntil => 'До';

  @override
  String get wdVerified => 'Проверено';

  @override
  String get wdStrikes => 'Сбоев';

  @override
  String get wdMs => 'мс';

  @override
  String get wdSelected => 'Выбрано автоматически';

  @override
  String get wdActivated => 'Резерв активирован';

  @override
  String get wdRejected => 'Резерв отклонён';

  @override
  String get wdFallback => 'Полный перебор стратегий';

  @override
  String get wdIsolated => 'В карантине';

  @override
  String get wdReset => 'Смена сети';

  @override
  String get wdCancelled => 'Подбор отменён';

  @override
  String get watchdogStandbyLabel => 'Горячий резерв';

  @override
  String get watchdogStatusActive => 'Активен';

  @override
  String get watchdogStatusInactive => 'Неактивен';

  @override
  String get watchdogStatusIpcLost => 'Нет связи со службой';

  @override
  String get watchdogStatusOldDaemon => 'Нет данных от службы';

  @override
  String get watchdogStatusOldDaemonHint =>
      'Служба не передаёт телеметрию Watchdog (возможно, используется устаревшая версия).';

  @override
  String get watchdogStandbyReasonInactive => 'Watchdog неактивен';

  @override
  String get watchdogStandbyReasonZapretMode =>
      'Не используется в режиме Zapret';

  @override
  String get watchdogStandbyReasonNoPool => 'Нет пула серверов';

  @override
  String get watchdogStandbyReasonUnsupportedStrategy =>
      'Стратегия не поддерживается';

  @override
  String get watchdogStandbyReasonRoutingUnavailable =>
      'Маршрутизация недоступна';

  @override
  String get watchdogStandbyReasonNotReady => 'Подготавливается';

  @override
  String get watchdogStandbyReasonExpired => 'Резерв устарел';

  @override
  String get watchdogStandbyReasonOverrideClearing => 'Сброс ручного выбора';

  @override
  String get watchdogStandbyReasonQuarantined => 'Кандидаты в карантине';

  @override
  String get watchdogStandbyReasonNoEligibleTarget => 'Нет подходящего узла';

  @override
  String get watchdogHiddenNode => 'Скрытый узел';

  @override
  String watchdogHiddenNodeWithId(String id) {
    return 'Скрытый узел ($id)';
  }

  @override
  String get watchdogUnknownTarget => 'неизвестно';

  @override
  String get watchdogFieldActivity => 'Активность';

  @override
  String get watchdogFieldProfile => 'Профиль';

  @override
  String get watchdogFieldThresholdsSource => 'Источник настроек';

  @override
  String get watchdogFieldThresholdsError => 'Ошибка настроек';

  @override
  String get watchdogFieldCurrentNode => 'Текущий узел';

  @override
  String get watchdogFieldStandby => 'Резерв';

  @override
  String get watchdogFieldStaleness => 'Давность';

  @override
  String get watchdogFieldQuarantine => 'Карантин';

  @override
  String get watchdogFieldLastAutoSwitch => 'Последнее автопереключение';

  @override
  String get watchdogThresholdsBuiltin => 'Встроенные пороги';

  @override
  String get watchdogThresholdsFile => 'Файл thresholds.json';

  @override
  String get watchdogThresholdsError => 'Ошибка файла порогов';

  @override
  String get watchdogStalenessJustNow => 'только что';

  @override
  String watchdogStalenessSecondsAgo(int seconds) {
    return '$seconds с назад';
  }

  @override
  String watchdogStalenessMinutesAgo(int minutes) {
    return '$minutes мин назад';
  }

  @override
  String watchdogStalenessMinutesSecondsAgo(int minutes, int seconds) {
    return '$minutes мин $seconds с назад';
  }

  @override
  String watchdogStalenessHoursAgo(int hours) {
    return '$hours ч назад';
  }

  @override
  String watchdogStalenessWithTtl(String age, String ttl) {
    return '$age (TTL $ttl)';
  }

  @override
  String watchdogStalenessExpired(String age) {
    return '$age (истёк TTL)';
  }

  @override
  String watchdogTtlSeconds(int seconds) {
    return '$seconds с';
  }

  @override
  String watchdogQuarantineCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count узлов',
      many: '$count узлов',
      few: '$count узла',
      one: '$count узел',
      zero: 'Нет (0)',
    );
    return '$_temp0';
  }

  @override
  String get watchdogAutoSwitchNone => 'Не было';

  @override
  String watchdogAutoSwitchNode(String from, String to) {
    return 'Узел: $from → $to';
  }

  @override
  String watchdogAutoSwitchEntry(String from, String to) {
    return 'Сервер: $from → $to';
  }

  @override
  String watchdogAutoSwitchTarget(String from, String to) {
    return '$from → $to';
  }

  @override
  String watchdogAutoSwitchWithTime(String switchText, String time) {
    return '$switchText · $time';
  }

  @override
  String get watchdogTimelineStandbyReadyTitle => 'Watchdog: резерв готов';

  @override
  String watchdogTimelineStandbyReadySummary(String node) {
    return 'Подготовлен резервный узел: $node';
  }

  @override
  String get watchdogTimelineStandbyChangedTitle => 'Watchdog: резерв обновлён';

  @override
  String watchdogTimelineStandbyChangedSummary(String from, String to) {
    return 'Резервный узел изменён: $from → $to';
  }

  @override
  String get watchdogTimelineStandbyLostTitle => 'Watchdog: резерв недоступен';

  @override
  String watchdogTimelineStandbyLostSummary(String node) {
    return 'Резервный узел снят: $node';
  }

  @override
  String watchdogTimelineStandbyLostWithReasonSummary(
      String node, String reason) {
    return 'Резервный узел снят: $node ($reason)';
  }

  @override
  String get watchdogTimelineAutoSwitchNodeTitle =>
      'Watchdog: автопереключение узла';

  @override
  String watchdogTimelineAutoSwitchNodeSummary(String from, String to) {
    return 'Автопереключение узла: $from → $to';
  }

  @override
  String get watchdogTimelineAutoSwitchServerTitle =>
      'Watchdog: автопереключение сервера';

  @override
  String watchdogTimelineAutoSwitchServerSummary(String from, String to) {
    return 'Автопереключение сервера: $from → $to';
  }

  @override
  String get watchdogTimelineNetworkDownTitle => 'Watchdog: потеря сети';

  @override
  String get watchdogTimelineNetworkDownSummary =>
      'Watchdog подтвердил потерю сетевого подключения';

  @override
  String get watchdogTimelineStartFailedTitle => 'Watchdog: ошибка запуска';

  @override
  String watchdogTimelineStartFailedSummary(String detail) {
    return 'Не удалось запустить Watchdog: $detail';
  }
}
