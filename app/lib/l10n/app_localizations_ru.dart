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
  String get statusConnected => 'VPN включён';

  @override
  String get statusDisconnected => 'VPN выключен';

  @override
  String get statusConnecting => 'Подключение...';

  @override
  String get statusDisconnecting => 'Отключение...';

  @override
  String get statusReconnecting => 'Переподключение...';

  @override
  String get statusApplying => 'Применение настройки...';

  @override
  String get statusDegraded => 'Связь ухудшилась';

  @override
  String get statusAttention => 'Требуется внимание';

  @override
  String get statusFault => 'Сбой подключения';

  @override
  String daysRemaining(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Осталось $count дней',
      many: 'Осталось $count дней',
      few: 'Осталось $count дня',
      one: 'Остался $count день',
      zero: 'Срок истёк',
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
  String devicesCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count устройств',
      many: '$count устройств',
      few: '$count устройства',
      one: '$count устройство',
      zero: 'Нет устройств',
    );
    return '$_temp0';
  }

  @override
  String latencyMs(int ms) {
    return '$ms мс';
  }

  @override
  String get streamerModeMasked => 'Скрыто в режиме стримера';

  @override
  String get streamerModeToggle => 'Режим стримера';

  @override
  String get actionConnect => 'Подключить';

  @override
  String get actionDisconnect => 'Отключить';

  @override
  String get actionCancel => 'Отмена';

  @override
  String get actionRetry => 'Повторить';

  @override
  String get actionRenew => 'Продлить';

  @override
  String get actionDetails => 'Подробнее';

  @override
  String get actionSettings => 'Настройки';

  @override
  String get actionServers => 'Серверы';

  @override
  String get actionRules => 'Правила';

  @override
  String get actionDiagnostics => 'Проверка';

  @override
  String get actionCopy => 'Копировать';

  @override
  String get actionClose => 'Закрыть';

  @override
  String get actionOpenCabinet => 'Открыть кабинет';

  @override
  String get actionChooseServer => 'Выбрать сервер';

  @override
  String get actionSwitchServer => 'Сменить сервер';

  @override
  String get actionReconnect => 'Переподключить';

  @override
  String get actionGrantPermission => 'Запросить снова';

  @override
  String get actionShowDetails => 'Показать детали';

  @override
  String get actionReinstall => 'Переустановить';

  @override
  String get actionSendReport => 'Отправить отчёт';

  @override
  String get actionOpenDnsSettings => 'Открыть настройки DNS';

  @override
  String get actionContactSupport => 'Написать в поддержку';

  @override
  String get actionDisableKillswitch => 'Выключить';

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
  String get subscriptionProfile => 'Подписка';

  @override
  String get usageTraffic => 'Трафик';

  @override
  String get speedDownload => 'Входящая';

  @override
  String get speedUpload => 'Исходящая';

  @override
  String get reasonNetDownTitle => 'Нет сети';

  @override
  String get reasonNetDownHint => 'Проверьте Wi-Fi или мобильный интернет';

  @override
  String get reasonNodeStall16kbTitle => 'Провайдер обрывает соединение';

  @override
  String get reasonNodeStall16kbHint =>
      'Это известный приём блокировки. Переключаю на другой сервер';

  @override
  String get reasonDeadPipeTitle => 'Данные не идут';

  @override
  String get reasonDeadPipeHint =>
      'Сервер принимает запросы, но не отдаёт ответ';

  @override
  String get reasonNodeTimeoutTitle => 'Сервер не отвечает';

  @override
  String get reasonNodeTimeoutHint => 'Пробую следующий';

  @override
  String get reasonDnsFailTitle => 'Не находит адрес сервера';

  @override
  String get reasonDnsFailHint => 'Возможно, DNS провайдера подменён';

  @override
  String get reasonSubFetchFailTitle => 'Не удалось обновить подписку';

  @override
  String get reasonSubFetchFailHint => 'Используется сохранённая копия';

  @override
  String get reasonSubExpiredTitle => 'Подписка закончилась';

  @override
  String get reasonSubExpiredHint => 'Продлите её в кабинете';

  @override
  String get reasonSubQuotaTitle => 'Трафик исчерпан';

  @override
  String get reasonSubQuotaHint => 'Лимит подписки достигнут';

  @override
  String get reasonSubStubTitle => 'Подписка не поддерживает это приложение';

  @override
  String get reasonSubStubHint =>
      'Провайдер вернул заглушку. Возможно, нужен HWID или другой клиент';

  @override
  String get reasonHwidLimitTitle => 'Достигнут лимит устройств';

  @override
  String get reasonHwidLimitHint =>
      'Освободите слот в кабинете (данные устройства указаны ниже)';

  @override
  String get reasonConfigInvalidTitle => 'Конфигурация не принята';

  @override
  String get reasonConfigInvalidHint => 'Подписка пришла в неожиданном формате';

  @override
  String get reasonCoreCrashTitle => 'Ядро остановилось';

  @override
  String get reasonCoreCrashHint => 'Подробности в отчёте';

  @override
  String get reasonTunFailTitle => 'Не удалось создать туннель';

  @override
  String get reasonTunFailHint => 'Проверьте права и драйвер';

  @override
  String get reasonWintunMissingTitle => 'Не найден драйвер туннеля';

  @override
  String get reasonWintunMissingHint => 'Переустановите приложение';

  @override
  String get reasonPermVpnDeniedTitle => 'Нет разрешения на VPN';

  @override
  String get reasonPermVpnDeniedHint => 'Без него приложение не может работать';

  @override
  String get reasonRevokedBySystemTitle => 'Другое приложение перехватило VPN';

  @override
  String get reasonRevokedBySystemHint => 'Android разрешает только один VPN';

  @override
  String get reasonKillswitchActiveTitle => 'Интернет заблокирован защитой';

  @override
  String get reasonKillswitchActiveHint =>
      'Ядро остановилось, kill-switch держит блок';

  @override
  String get reasonRollbackAppliedTitle => 'Вернул прошлую настройку';

  @override
  String get reasonRollbackAppliedHint => 'Новая не заработала за 15 с';
}
