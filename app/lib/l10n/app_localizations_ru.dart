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
}
