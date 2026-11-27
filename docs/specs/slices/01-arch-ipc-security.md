Source: docs/specs/tdd_v3_5_vpn_dpi_bypass.md
Included sections: ADR-001, ADR-005, ADR-006, 5.1, 5.2, 9.1–9.3

### ADR-001: Архитектура процессов

**Status:** Proposed · **Deciders:** автор проекта

**Context.** На Windows требуются привилегии для TUN и WinDivert, живучесть VPN при закрытии окна приложения и защита от зависших дочерних процессов. На Android требуется один Go-рантайм на процесс ✅ и соблюдение ограничений Android 14–16.

**Decision.** Весь «мозг» клиента (подписки, патчер, автомат состояний, Watchdog, сетевой монитор, SQLite-хранилище) реализуется один раз на Go в модуле `engine`.

- **Единый интерфейс запуска ядра (`CoreRunner`):** оркестратор работает через абстракцию `CoreRunner` с двумя реализациями — `ProcRunner` (Windows: дочерний `xray.exe`) и `InProcRunner` (Android: вызов `runXray` в процессе), покрытыми общим набором контрактных тестов (старт, стоп, аварийное завершение, разбор `-error-file`) 🔶.
- **Акторная модель оркестратора:** одна горутина владеет состоянием автомата; события от `netwatch`, Watchdog, команд IPC и таймеров поступают через единый канал без мьютексов вокруг состояния 🔶. Таблица переходов описывается декларативными данными, из которых генерируется Mermaid-диаграмма в `docs/`.
- **Windows:** `engine` и libXray работают в привилегированной службе-демоне (установка в `%ProgramFiles%`). Непривилегированный Flutter-UI общается с демоном по named pipe (Protobuf поверх length-prefixed framing, см. ADR-006).
  - Ядро Xray запускается дочерним процессом `bin/xray.exe` ✅ (рядом лежит `wintun.dll` ✅) командой `xray run -config <json> [-set-dns=true|false] [-dns <IP:port> -interface <имя>] [-error-file <путь>]` ✅.
  - Флаг `-set-dns=false` (обязательно через `=`, PR #171 ✅) передаётся только после успешной санитизации секции `dns` провайдера (ADR-003); если санитизация невозможна, демон делает fallback на `-set-dns=true`. Файл для `-error-file` создаётся демоном заранее от своего аккаунта ✅.
  - **Управление жизненным циклом дочерних процессов (`Job Object`):** служба создаёт Windows Job Object с флагом `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` и привязывает к нему запускаемые `xray.exe` и `winws.exe`, а также обрабатывает событие `SERVICE_CONTROL_PRESHUTDOWN` 🔶. При аварийном завершении или перезапуске службы ОС гарантированно завершает дочерние процессы, не оставляя сирот, блокирующих Wintun/WinDivert.
- **Android:** `engine` и libXray компилируются одним вызовом `gomobile bind` в единый AAR ✅ с использованием Android NDK r28+, AGP 8.5.1+, переменной `LIBXRAY_ANDROID_API` (`23` или `28`) и флагами выравнивания страниц памяти 16 КБ (`CGO_LDFLAGS="-O2 -s -w -Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"`) ✅. На границе `gomobile` экспортируются только 3 функции с примитивными типами: `Call(req []byte) []byte`, `SetListener(EventListener)` (передаёт `[]byte`), `Shutdown()` (callback из горутины в Kotlin сразу перебрасывается в главный `Handler`/`Looper`) 🔶. Тонкий Kotlin-слой с `VpnService` работает в отдельном процессе `:vpn`, а Flutter UI в основном процессе взаимодействует с ним через platform channels и bound `Service` + `Messenger`/AIDL (ADR-006). Дескриптор TUN передаётся в корень конфига через `env` (`xray.tun.fd`) ✅.
- **Flutter:** отвечает исключительно за отображение и пользовательский ввод; прямой вызов FFI и изолятов под Xray запрещён.

**Trade-off Analysis.** Использование Go + Dart окупается единой реализацией бизнес-логики и общими тестами на обе ОС. Lifecycle-lock libXray (`pingBatch` и `testXray` отклоняются при активном `runXray` ✅) на Windows при необходимости обходится отдельным короткоживущим процессом `xray.exe` для проб.

**Consequences.** Для сборки AAR требуются `python3`, `git`, `go`, Android NDK r28+, `protoc` (`protoc-gen-go`, `protoc-gen-dart`), на Windows дополнительно `gcc` и `g++` в `PATH` ✅.

### ADR-005: Безопасность, разделение привилегий и приватность

**Status:** Proposed

**Decision.**

- **Разделение привилегий (Windows):** UI запускается от обычного пользователя, а служба-демон — от `LocalSystem` в `%ProgramFiles%`. Любой ввод от непривилегированного UI считается недоверенным 🔶:
  1. Демон строго валидирует все входящие Protobuf-сообщения по контракту `engine.proto`.
  2. UI **никогда** не передаёт демону сырые аргументы командной строки или произвольные пути исполняемых файлов; выбор стратегии Zapret передаётся только по `id` из манифеста Flowseal.
  3. Экспорт диагностики (`diagnostics.export`) формируется и записывается на диск исключительно демоном и передаётся в UI по pipe.
  4. Загрузка и установка пакета Zapret выполняется только демоном после проверки SHA-256.
- **Хранение секретов:** UUID, ключи и токен подписки шифруются средствами ОС — DPAPI на Windows и Keystore / `EncryptedSharedPreferences` на Android. В локальной БД SQLite хранятся только ссылки на секреты.
- **Маскировка и Streamer Mode:** все секреты (UUID, `pbk`, URL/токены подписки) принудительно маскируются в логах и `diagnostics.export`. В UI предусмотрен **Streamer Mode** (скрытие октетов выходного IP вида `95.•••.•••.•••` по клику на IP или через «Приватность») 🔶.
- **IPC на Windows (Named Pipe ACL):** поскольку служба `LocalSystem` стартует до входа пользователя в систему, named pipe создаётся с ACL, разрешающим доступ группе `INTERACTIVE` (`S-1-5-4`) / локальной группе `Users`, в сочетании с проверкой владельца и сессии подключающегося процесса (и/или сессионного токена) 🔶.
- **Сетевая изоляция:** все локальные порты (`probe`, `metrics`, `api`) биндятся только на `127.0.0.1` на случайных портах и закрываются при остановке ядра.
- **IPv6:** на Windows при активном `misconfigtun` и маршруте только `0.0.0.0/0` IPv6 блокируется ядром без утечек ✅; на Android IPv6 закрывается маршрутом `::/0` в TUN (ADR-009).
- **Честность и приватность:** клиент не маскируется под сторонние приложения, уважает `subscription-always-hwid-enable`, не отправляет телеметрию по умолчанию и отображает в v1 честный статус **«VPN включён»** («Защищено» — только при активном Kill-switch уровня 1 в v1.1) 🔶.

### ADR-006: IPC-контракт между UI и engine (Protobuf)

**Status:** Proposed

**Decision.**

- **Единый источник истины (`api/engine.proto`):** все запросы, ответы, события и модели данных описываются в `api/engine.proto` (Protobuf v3). Код для Go (`protoc-gen-go`) и Dart (`protoc-gen-dart`) генерируется стандартным `protoc` без самописных генераторов 🔶. Изменения схемы допускаются только аддитивно; в CI действует проверка `make gen && git diff --exit-code`.
- **Формат на проводе и читаемые логи:** по каналам IPC передаются бинарные Protobuf-сообщения (на Windows — с 4-байтовым big-endian префиксом длины сообщения), а для логов отладки и `vpnctl status --json` те же структуры сериализуются встроенным `protojson` (в Go) / `toProto3Json` (в Dart) 🔶.
- **Транспорт на Windows:** named pipe `\\.\pipe\<app>-engine`. Поскольку конкурентные `ReadFile`/`WriteFile` на одном хэндле в Windows требуют асинхронного режима ✅, мост на стороне Flutter реализуется на **чистом Dart** (`package:dart_ipc` или фоновый изолят поверх `package:win32` с `FILE_FLAG_OVERLAPPED` и структурой `OVERLAPPED`) без отдельного C++-плагина в Windows-runner ✅.
- **Транспорт на Android:** Flutter UI работает в основном процессе, а `VpnService` и Go `engine` — в процессе `:vpn`. Взаимодействие идёт через bound `Service` + `Messenger`/AIDL между процессами, где Kotlin-слой прозрачно пересылает `byte[]` Protobuf-сообщений.
- **Handshake и feature-flags:** первым вызовом UI отправляет `Hello` и получает `{protocol, engineVersion, xrayVersion, features[]}`. При несовместимости версий протокола показывается экран «Обновите приложение».
- **Снимок и поток событий:** при подключении/переподключении UI запрашивает `GetSnapshot`, после чего подписывается на поток событий с монотонным `seq`. Пропуск `seq` инициирует повторный `GetSnapshot`.
- **Ограничения трафика IPC:** в UI передаются только компактные view-модели; сырой `rawJson` провайдера через IPC не передаётся никогда. Максимальный размер одного IPC-сообщения — 256 КиБ. События `Speed` троттлятся до $\le 1\text{ Гц}$.

### 5.1 Контракт libXray (`v26.11.9`, ✅ по исходному коду `XTLS/libXray`)

- **API и методы:** `apiVersion: 3`, лимит конверта 16 МиБ. Доступно ровно **12 методов**: `getFreePorts`, `decodeSubscriptionText` (используется начиная с v1.1), `convertShareLinksToXrayJson`, `convertXrayJsonToShareLinks`, `generateAgeKeyPair`, `countGeoData`, `pingBatch`, `testXray`, `runXray`, `stopXray`, `xrayVersion`, `getXrayState`. Методов `metrics`, `SetTunFd` и `queryStats` не существует.
- **Вызов и дескрипторы:** конфигурация передаётся JSON-строкой; дескриптор TUN на Android передаётся в `env` (`xray.tun.fd`). Способ вызова из Go (`Invoke` vs прямые Go-пакеты libXray) фиксируется Neon в Итерации 0.
- **Lifecycle-lock:** вызовы `testXray` и `pingBatch` отклоняются при запущенном `runXray`.
- **`pingBatch`:** принимает `{configs ($\le 5$ probeConfig), url, timeout}` и возвращает `{success, delay, error}` (`locationUrl` удалён в `v26.11.9` ✅). Коды `10000` и `11000` означают отказ.

### 5.2 Интерфейс Engine (`api/engine.proto`)

Детальная спецификация сообщений и RPC-методов проектируется Neon в `api/engine.proto` (Задача 1) на основе экранов раздела 6.5 и задач 10.2. Обязательные группы команд:

- **Жизненный цикл и состояние:** `Hello`, `GetSnapshot`, `Connect(mode)`, `Disconnect`, поток событий `Event` с `seq` (`StateChanged`, `Speed`, `Announce`, `UserInfo`, `NetChanged`, `TimelineEvent`).
- **Подписка и серверы:** добавление, обновление, удаление подписки, список серверов, выбор сервера, избранное, запуск/отмена пинга. В модели `Subscription` обязательны поля Happ: `expireButtonLink`, `alwaysHwidEnabled`, `providerAppMode`, `providerAppList[]`, `autoconnectEnabled`, `autoconnectType`, `noLimitXhttp`.
- **Настройки и правила:** `GetSettings`, `SetSettings`, `ResetHwid`, `TestRoute` («Почему так?»).
- **Zapret (Windows):** список стратегий, выбор стратегии по `id`, автоподбор/отмена, обновление/откат пакета, `ClearDiscordCache`.
- **Диагностика и обновления:** запуск/отмена проверки «Что-то не так?», `GetTimeline`, `ResetNetwork`, `ExportDiagnostics`, проверка релиза на GitHub Releases.

### 9.1 Структура репозитория

    api/                     engine.proto, reasons.yaml, gen/ (Go + Dart)
    engine/                  Go: subscription, patcher, orchestrator, watchdog, netwatch, store, geo, update, rpc
    engine-sim/              Go: тот же Protobuf RPC, сценарии вместо VPN (scenarios/*.yaml)
    daemon-windows/          служба, named pipe, Job Object, xray.exe, SDDL, net.reset, discord cache cleaner
    android/                 Kotlin: VpnService (specialUse) в :vpn, AIDL, плитка, уведомление; AAR из build/
    app/                     Flutter: lib/{core,data,domain,state,ui}, test/fonts/
    build/                   сборка libXray v26.11.9 и AAR (16 КБ), установщик Windows
    testdata/                фикстуры (маскированные), трассы метрик, presets/
    docs/                    spike-results.md, adr/, screens/, state-machine.mmd
    AGENTS.md

### 9.2 Архитектура Flutter-приложения

- **Слои:** `data/engine_client` (интерфейс `EngineClient` и 3 реализации: `PipeEngineClient` на чистом Dart с `FILE_FLAG_OVERLAPPED`, `AndroidEngineClient`, `SimEngineClient`) → `domain` (сгенерированные Protobuf-модели) → `state` (Riverpod: `connectionProvider`, `serversProvider`, `subscriptionProvider`, `settingsProvider`, `rulesProvider`) → `ui`.
- **Зависимости-кандидаты:** `flutter_riverpod`, `protobuf`, `go_router`, `window_manager`, `tray_manager`, `local_notifier`, `dart_ipc` / `win32`, `mobile_scanner`, `app_links`.
- **Окно Windows:** закрытие окна скрывает его в трей (`windowManager.hide()`); левый клик по трею показывает/скрывает окно; «Выход» завершает UI без остановки фоновой службы; автозапуск UI через `HKCU`.

### 9.3 Симулятор `engine-sim`

Отдельный Go-бинарник с тем же Protobuf IPC (`api/engine.proto`), проигрывающий YAML-сценарии (`happy-path`, `stall-16kb`, `stub-subscription`, `hwid-limit`, `quota-90`, `offline-flap`, `core-crash`, `expired`, `rollback-applying`). UI-задачи принимаются после прогона и снятия скриншотов на `engine-sim`.
