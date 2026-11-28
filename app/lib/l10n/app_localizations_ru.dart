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
}
