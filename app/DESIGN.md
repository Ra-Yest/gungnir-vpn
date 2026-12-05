# DESIGN.md — Flutter UI (Windows v1.0)

Краткая выжимка правил UI для `app/`.

## 1. Источники истины и запреты

- **Токены:** единственный источник — `app/lib/core/theme/tokens.dart` (`AppTokens` и `AppPalette.of(context)`).
- **Тексты:** единственный источник — `app/lib/l10n/app_ru.arb` (локаль `ru`, ICU plural, генерация в `app/lib/l10n/app_localizations*.dart`). Коды причин: `reasons.ru.json` из `api/`.
- **Запрещено:** захардкоженные `Color(...)`, «магические» отступы/радиусы, сырые пользовательские строки в виджетах и любые `BoxShadow` (использовать плоскую высоту: `AppTokens.noShadows` + контур `1 px` `outline`).

## 2. Токены Dark-темы (`tokens.dart`)

| Токен | Hex | Назначение |
| --- | --- | --- |
| `bg` | `#0D1117` | Основной фон экрана |
| `surface` | `#151B23` | Карточки и панели |
| `surfaceHi` | `#1C2430` | Hover / pressed / приподнятая поверхность |
| `outline` | `#2A3441` | Контур карточек и разделители (`outlineWidth = 1.0`) |
| `text` | `#E6EDF3` | Основной текст |
| `textDim` | `#8B98A9` | Вторичный текст и подписи |
| `accent` / `accentFill` / `accentText` | `#22C79A` | Активный VPN, заливка акцентных кнопок (с текстом `bg`), акцентный текст |
| `warn` / `warnText` | `#F5B83D` | Предупреждение / `Degraded` |
| `danger` | `#F26D6D` | Ошибка / `Attention` / `Fault` |
| `info` | `#5AA2FF` | Информационный акцент |

- **Сетка 4 px:** `space4`, `space8`, `space12`, `space16`, `space24`, `space32`.
- **Радиусы:** карточки `16` (`radiusCard`), шиты/диалоги `24` (`radiusSheet`), пилюли/чипы `9999` (`radiusFull`).
- **Типографика:** системный стек (`Segoe UI Variable`, `Segoe UI`, `Roboto`, `sans-serif`). Для скорости, пинга и квоты обязательно применять `AppTokens.tabularFigures(style)` (`FontFeature.tabularFigures()`).
- **Анимации:** `durationFast` (150 мс), `durationMedium` (250 мс), `durationSlow` (400 мс), `curveDefault` (`Curves.easeOutCubic`), всегда через `AppTokens.resolveMotionDuration(context, ...)`.

## 3. Экраны, адаптивность и компоненты

- **Главная (до сгиба — строго 5 элементов):** статус подключения, `ConnectOrb`, чип текущего сервера (`NodeChip`), переключатель режима (`VPN` / `Zapret` / `Гибрид`), строка скорости/метрик.
- **Окно и брейкпоинт Windows:** по умолчанию `420×760`, минимум `380×640`, минимальный тач-таргет `48 px`. При ширине `>= 900 px` (`wideBreakpoint`) включается широкий режим с боковой навигацией (`navRailWidth = 88`) и сплит-панелью (`wideSplitPanelWidth = 360`).
- **`ConnectOrb`:** отрисовка через `RepaintBoundary` + `CustomPainter` + обёртка `Semantics` для скринридеров; при `disableAnimations` анимация отключается.
- **Streamer Mode:** скрытие октетов выходного IP (`95.•••.•••.•••`) по клику на IP в статусе или через настройки приватности.

## 4. Проверки UI

- **WCAG 2.1 (>= 4.5:1):** `python build/scripts/check_wcag.py` и `flutter test test/theme/tokens_theme_test.dart` (в `app/`).
- **Golden-тесты (масштабы текста `1.0` и `1.3`):** `flutter test test/components/components_golden_test.dart` (обновление эталонов при осознанной правке UI: `--update-goldens`).
