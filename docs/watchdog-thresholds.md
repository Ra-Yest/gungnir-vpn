# Внешние профили Watchdog (`thresholds.json`)

Внешний файл конфигурации позволяет переопределять интервалы и пороги детектора Watchdog для профилей **`normal`** и **`eco`** без пересборки демона.

## Путь к файлу

Файл размещается в каталоге данных Windows-демона (`DaemonConfig.DataDir`):

- По умолчанию: `%ProgramData%\Gungnir VPN\thresholds.json`
- При запуске с флагом `--data-dir <DIR>`: `<DIR>\thresholds.json`

Если файл отсутствует, это не считается ошибкой — используются встроенные значения по умолчанию.

## Момент чтения и применение

- Файл читается **при каждом старте сессии Watchdog** (`Watchdog.StartSession`), то есть при подключении, перезапуске туннеля и переключении узла.
- Перезапуск службы `gungnir-daemon` не требуется: изменения в `thresholds.json` вступают в силу на следующем старте сессии.
- Выбор профиля:
  - `WATCHDOG_POWER_PROFILE_ECO` → секция `"eco"`;
  - `WATCHDOG_POWER_PROFILE_NORMAL`, `WATCHDOG_POWER_PROFILE_AUTO`, `WATCHDOG_POWER_PROFILE_UNSPECIFIED` → секция `"normal"`.
- Приоритет настроек: встроенные значения по умолчанию < `thresholds.json` < программные/тестовые overrides (`watchdog.Config.DetectorConfig`, `watchdog.Config.PollInterval`, `watchdog.SessionConfig.PollInterval`).
- Примечание: загрузка Фазы 2 (`VerifyPhase2`: 64 КиБ / 16 КиБ) и параметры фонового горячего резерва `pool` в `engine/orchestrator` (период `BalancerDriftCheckInterval` с масштабированием `3×` для профиля `"eco"` и `StandbyTTL`) этим файлом не управляются.

## Пример `thresholds.json`

Поддерживаются **частичные настройки**: можно указать только `"normal"`, только `"eco"` или любое подмножество полей (неуказанные поля берутся из значений по умолчанию для соответствующего профиля).

```json
{
  "normal": {
    "poll_interval_ms": 1000,
    "no_downlink_window_ms": 9000,
    "soft_start_window_ms": 15000,
    "min_uplink_bytes": 1024,
    "stall_min_bytes": 14336,
    "stall_max_bytes": 22528,
    "stall_max_epoch_age_ms": 60000,
    "confirmations_required": 2,
    "soft_start_confirmations": 3,
    "canary_interval_ms": 45000,
    "net_changed_soft_start_ms": 30000
  },
  "eco": {
    "poll_interval_ms": 3000,
    "no_downlink_window_ms": 9000,
    "soft_start_window_ms": 15000,
    "min_uplink_bytes": 1024,
    "stall_min_bytes": 14336,
    "stall_max_bytes": 22528,
    "stall_max_epoch_age_ms": 60000,
    "confirmations_required": 2,
    "soft_start_confirmations": 3,
    "canary_interval_ms": 120000,
    "net_changed_soft_start_ms": 30000
  }
}
```

## Поля, единицы измерения и диапазоны

Все значения должны быть целыми числами JSON (без кавычек, дробной части, экспоненциальной записи и `null`).

| Поле | Единицы | По умолчанию (`normal` / `eco`) | Допустимый диапазон | Назначение |
| --- | --- | --- | --- | --- |
| `poll_interval_ms` | мс | `1000` / `3000` | `100..60000` | Период опроса счётчиков трафика в фоновом цикле сессии |
| `no_downlink_window_ms` | мс | `9000` | `1000..120000` | Окно без входящего трафика при наличии исходящего в штатном режиме |
| `soft_start_window_ms` | мс | `15000` | `1000..180000` | Окно без входящего трафика в режиме мягкого старта после `NetChanged` |
| `min_uplink_bytes` | байты | `1024` | `1..10485760` | Порог прироста `uplink` в окне: для запуска проверки зависания 16 КБ или двухфазной HEAD-пробы прирост должен строго превышать заданное число байт (`uplink > min_uplink_bytes`) |
| `stall_min_bytes` | байты | `14336` | `1..1048576` | Нижняя граница накопленного `downlink` для паттерна «Занавес 16 КБ» |
| `stall_max_bytes` | байты | `22528` | `1..1048576` | Верхняя граница накопленного `downlink` для паттерна «Занавес 16 КБ» |
| `stall_max_epoch_age_ms` | мс | `60000` | `1000..600000` | Максимальный возраст эпохи узла для счётчикового детектора 16 КБ |
| `confirmations_required` | шт. | `2` | `1..20` | Количество подряд идущих подтверждений в штатном режиме |
| `soft_start_confirmations` | шт. | `3` | `1..20` | Количество подтверждений в режиме мягкого старта после `NetChanged` |
| `canary_interval_ms` | мс | `45000` / `120000` | `5000..600000` | Интервал idle-only canary HEAD-пробы при отсутствии трафика |
| `net_changed_soft_start_ms` | мс | `30000` | `1000..180000` | Длительность мягкого старта при `NotifyNetChanged(0)` |

## Ограничения, взаимосвязи и безопасный fallback

- **Лимит размера:** файл должен быть обычным файлом (не каталогом) размером не более **64 КиБ (`65536` байт)** (`MaxThresholdsFileBytes`).
- **Строгая проверка схемы:**
  - корневой JSON обязан быть одним объектом (`{ ... }`) без хвостовых токенов и комментариев;
  - допускаются только ключи верхнего уровня `"normal"` и `"eco"`, внутри — только поля из таблицы выше;
  - дублирующиеся ключи, неизвестные поля, `null`, строки, булевы числа и нецелые числа отклоняются.
- **Взаимосвязи внутри каждого профиля** (проверяются после объединения частичных настроек со значениями по умолчанию):
  1. `stall_min_bytes <= stall_max_bytes`
  2. `soft_start_window_ms >= no_downlink_window_ms`
  3. `soft_start_confirmations >= confirmations_required`
  4. `stall_max_epoch_age_ms > (ceil(no_downlink_window_ms / poll_interval_ms) + confirmations_required) * poll_interval_ms` и `stall_max_epoch_age_ms > (ceil(soft_start_window_ms / poll_interval_ms) + soft_start_confirmations) * poll_interval_ms` (строгая граница возраста эпохи с учётом захвата baseline на `t = 0`, первого приёма на `t = poll_interval_ms`, сетки опроса и всех обязательных подтверждений в штатном и soft-start режимах)
  5. `no_downlink_window_ms >= poll_interval_ms`
  6. `canary_interval_ms > poll_interval_ms`
  7. `net_changed_soft_start_ms >= soft_start_window_ms`
- **Безопасный fallback целиком:** при любой ошибке чтения/размера/типа/диапазона/взаимосвязи даже в одном из профилей весь файл `thresholds.json` отклоняется целиком (в лог пишется предупреждение), а сессия запускается со встроенными значениями по умолчанию.
