# TDD v3.4 Delta — Утверждённые уточнения и архитектурные правки

*Статус: Approved · Связан с неизменяемым оригиналом [TDD-v3.4.md](TDD-v3.4.md).*
*Этот файл защищён политикой `red_protected` (`docs/specs/**`) и имеет приоритет при разрешении открытых вопросов из раздела 12 TDD v3.4.*

---

## 1. Зафиксированные идентификаторы и границы платформ

| Параметр | Утверждённое значение |
| --- | --- |
| Публичное название приложения | `Gungnir VPN` |
| Android `applicationId` | `app.gungnir.vpn` |
| Go module paths | `github.com/Ra-Yest/gungnir-vpn/engine`, `github.com/Ra-Yest/gungnir-vpn/engine-sim`, `github.com/Ra-Yest/gungnir-vpn/daemon-windows` |
| Windows-служба (LocalSystem) | `GungnirVpnDaemon` |
| Windows Named Pipe | `\\.\pipe\gungnir-vpn-engine` |
| Схемы deep link | `gungnir://` (собственная), `happ://`, `v2raytun://` |
| Минимальная версия Windows | **Windows 10 1809+** |
| Минимальная версия Android | **Android 9+ (`minSdk = 28`, `LIBXRAY_ANDROID_API=28`)** — убирает legacy-ветки Android 6–8 (pre-Oreo каналы уведомлений, отсутствие `TileService`, старый ELF-линкер) |
| Установщик Windows (Задача 17) | **Inno Setup** (`.iss`) |
| Фиксированные апстримы | `XTLS/libXray v26.11.9` (`apiVersion: 3`), `Flowseal/zapret-discord-youtube v1.10.4` |
| Справочник Flowseal Zapret | Локальный релиз Flowseal v1.10.4 используется строго read-only; бинарники `winws.exe`, `WinDivert.dll`, `WinDivert64.sys` никогда не коммитятся в репозиторий (ADR-007) |

---

## 2. Уточнения охвата MVP и архитектуры

1. **Минимальный `vpnctl` закреплён в MVP (Задача 6):**
   - Устранено противоречие между разделом 7 (где `vpnctl` помечен v1.1) и Задачей 6 раздела 10.2.
   - В MVP (Задача 6) реализуется минимальный `vpnctl` поверх JSON-RPC pipe (`connect`, `disconnect`, `status --json`, `servers`) для детерминированной приёмки `engine-sim`, Windows-демона и автономной отладки. Расширенные скрипты автоматизации остаются на v1.1.
2. **Изоляция `libXray v26.11.9` за Go-интерфейсом `engine/libxray.Adapter`:**
   - Вводится интерфейс ровно из 12 канонических методов раздела 5.1 TDD (`getFreePorts`, `decodeSubscriptionText`, `convertShareLinksToXrayJson`, `convertXrayJsonToShareLinks`, `generateAgeKeyPair`, `countGeoData`, `pingBatch`, `testXray`, `runXray`, `stopXray`, `xrayVersion`, `getXrayState`).
   - Реальная привязка к `XTLS/libXray v26.11.9` изолируется за тегом сборки `//go:build libxray`, а быстрые unit-тесты `go test ./...` используют детерминированный `FakeAdapter`.
3. **Разделение пиксельных golden-тестов Windows vs Linux CI:**
   - Пиксельные golden-скриншоты Flutter помечаются тегом `golden-linux` и сверяются на Linux-раннерах CI (детерминированный рендеринг шрифтов из `app/test/fonts/`).
   - Локальные гейты на Windows выполняют `flutter analyze`, unit/widget/semantics/WCAG-тесты и структурную проверку всех состояний `Home` поверх `SimEngineClient` (`flutter test --exclude-tags=golden-linux`).

---

## 3. Утверждённые продуктовые и безопасностные усиления (v1 MVP)

1. **Безопасный ACL Windows Named Pipe при старте службы до входа пользователя (ADR-005):**
   - Поскольку служба `GungnirVpnDaemon` (`LocalSystem`) может стартовать при загрузке ОС до логина пользователя, pipe создаётся с ACL для `LocalSystem` + `Authenticated Users` (или активной консольной сессии через `WTSGetActiveConsoleSessionId`).
   - При каждом подключении демон проверяет PID клиента (`GetNamedPipeClientProcessId`), принадлежность интерактивной сессии (session ID ≠ 0) и выдаёт сессионный токен на этапе `hello`.
2. **Строгая валидация URL и путей из внешних заголовков Happ (ADR-002 / ADR-005):**
   - Все URL из заголовков подписки (`sub-expire-button-link`, `Support-Url`, `Profile-Web-Page-Url`, смена URL подписки) перед открытием через `url_launcher` проходят строгую проверку схемы: разрешён **только `https://`** (запрещены `file://`, `javascript:`, `cmd:`, `ms-msdt:`, UNC-пути).
   - Элементы `per-app-proxy-list` на Windows проходят строгую валидацию схемы (запрет path traversal `..`, произвольных CLI-аргументов и небезопасных символов).
3. **Независимость Фазы 2 проверки канала от геолокации (`locationUrl`) (ADR-004):**
   - Загрузка проверочного блока 64 КиБ (16 КиБ в `saver`) и асинхронный `GET locationUrl` (≤ 64 КиБ) строго развязаны.
   - Ошибка сети, таймаут или HTTP `429` от `locationUrl` **никогда** не препятствуют переходу в `Connected{verified: true}`; используется список из 2–3 резервных эндпоинтов с circuit-breaker (приоритет у `locationUrl` провайдера).
4. **Снижение ложных срабатываний Паттерна 1 «16 КБ» на интерактивном трафике (ADR-004):**
   - Мгновенный триггер `NODE_STALL_16KB` без повторной проверки срабатывает при обрыве контролируемой загрузки Фазы 2 на `14–22 КиБ`.
   - При срабатывании Паттерна 1 по живым счётчикам `/debug/vars` (`epoch < 60с`, `14–22 КиБ`, 9 с без `downlink` при `uplink > 1 КиБ`) перед переводом в `Degraded` выполняется быстрая контрольная HTTP HEAD-проба через активный узел (защита от ложных переключений на SSH/чатах).
5. **Проверка выравнивания 16 КБ ELF для ВСЕХ `.so` в итоговом APK (ADR-007 / ADR-009):**
   - Скрипт `build/scripts/check_elf16k.py` проверяет `llvm-readelf -l` (`Align` = `0x4000` / `0x10000` для сегментов `LOAD`) не только для Go AAR (`libgojni.so`), но и для всех нативных библиотек (`lib/arm64-v8a/*.so`, включая Flutter engine и `mobile_scanner`) внутри собранного APK.
6. **Инициализация отсутствующей секции `routing` перед Правилом 0 в `engine/patcher` (ADR-003):**
   - Если входной конфиг (например, после `convertShareLinksToXrayJson`) не содержит объекта `routing` или массива `routing.rules`, патчер обязан создать `routing: {"domainStrategy": "AsIs", "rules": []}` и только затем вставить Правило 0 (`inboundTag: ["api"] -> outboundTag: "api"`) на индекс `0`. Инвариант покрывается property-тестом.
7. **Локальный санитайзер реальных фикстур (`build/scripts/mask_fixtures.py`):**
   - Для безопасного пополнения `testdata/fixtures/` реальными подписками предоставляется локальный CLI-скрипт маскировки секретов (UUID, `pbk`, `sid`, Age-ключи, хосты/IP, токены, `X-HWID`) с обязательной пост-проверкой через `check_secrets.py`.
8. **Токен `dangerText` для прохождения WCAG AA на светлой теме (шаг 0.23):**
   - Автоматический расчёт `build/scripts/check_wcag.py` выявил, что `danger` из TDD §6.3 (`#D64545` на светлой теме) даёт контраст `4.38:1` на `surface` (`#FFFFFF`) и `4.11:1` на `bg` (`#F6F8FA`) — достаточно для графики/иконок (`>= 3.0:1`), но ниже `4.5:1` для мелкого текста (`LatencyChip`, подписи ошибок).
   - По аналогии с парами `accent`/`accentText` и `warn`/`warnText` в `tokens.dart` вводится **`dangerText`** (`Dark: #F26D6D`, `Light: #C53030`, контраст `5.47:1` на `surface` и `5.14:1` на `bg`), а `danger` (`#F26D6D` / `#D64545`) используется для колец и иконок (`>= 3.0:1`).

---

## 4. Зафиксированные улучшения на v1.1

1. **Управление конфликтами deep links (`gungnir://` vs `happ://` / `v2raytun://`):** настройка регистрации системных URI-обработчиков с приоритетом собственной схемы `gungnir://`, чтобы не конфликтовать с параллельно установленными клиентами Happ или v2RayTun.
2. **Кнопка «Записать 60с трассу Watchdog» на экране «Проверка»:** локальная запись и автоматическая анонимизация трассы `/debug/vars` в формат `testdata/traces/` для калибровки профилей `api/thresholds.json` под новых операторов связи.
