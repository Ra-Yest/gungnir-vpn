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
}
