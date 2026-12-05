# AGENTS.md — Gungnir VPN

Короткий справочник по репозиторию, проверкам и инвариантам. Полная спецификация: `docs/tdd_v3_5_vpn_dpi_bypass.md` (с учётом фактических отклонений ниже).

## 1. Карта репозитория и скоуп

- **Текущий скоуп:** Windows v1.0 реализован полностью (`engine` + `daemon-windows` + Flutter UI + установщик). Android-слоя (`:vpn`, Kotlin, AAR) пока нет.
- `api/` — `engine.proto`, кодогенерация Go/Dart (`api/tools/gen_proto.py`, `gen_reasons.py`), сгенерированный код и `reasons.ru.json`.
- `engine/` — Go-ядро: `libxray`, `netwatch`, `orchestrator`, `patcher`, `rpc`, `store`, `subscription`, `update`, `watchdog`.
- `engine-sim/` — симулятор Named Pipe по сценариям (`cmd/engine-sim`) и CLI-клиент `vpnctl` (`cmd/vpnctl`).
- `daemon-windows/` — привилегированная служба Windows (`cmd/gungnir-daemon`), `ipc`, `runner`, `service`, `zapret`, `diag`, `discord`, `recovery`.
- `app/` — Flutter Windows UI (Riverpod, GoRouter, токены в `app/lib/core/theme/tokens.dart`, локализация `app/lib/l10n/app_ru.arb`). См. `app/DESIGN.md`.
- `build/` — `versions.json`, CI-гейты (`build/scripts/`), Inno Setup установщик (`build/installer/`).
- `testdata/` — контрактные фикстуры (`contracts/`), образцы подписок (`fixtures/`), трассы Watchdog (`traces/`).
- `docs/` — `tdd_v3_5_vpn_dpi_bypass.md` и `state-machine.mmd`.

## 2. Команды проверки на Windows

Запускать из корня `D:\gungnir-vpn` (в PowerShell использовать `;`, не `&&`):

```powershell
# Кодогенерация api/ (аналог make gen)
python api/tools/gen_proto.py
python api/tools/gen_reasons.py

# Статические гейты (аналог make check-gen / check-secrets / check-wcag)
python build/scripts/check_gen.py
python build/scripts/check_secrets.py
python build/scripts/check_wcag.py

# Python unittest для всех скриптов (аналог make test-scripts)
python -m unittest discover -s build/scripts/tests -v
python -m unittest build/installer/test_installer.py api/tools/test_gen_reasons.py -v

# Go: go vet + go test -race по api, engine, engine-sim, daemon-windows (аналог make test-go)
python build/scripts/gate_go.py

# Flutter: flutter analyze + flutter test в app/ (аналог make test-flutter)
python build/scripts/gate_flutter.py
```

При наличии `make` полный прогон всех проверок: `make check`. Подробный скилл по сборке, упаковке и проверке: `.agents/skills/build-gungnir/SKILL.md`.

## 3. Жёсткие архитектурные инварианты

1. **Protobuf IPC (`api/engine.proto`):** единственный источник истины; изменения схемы строго аддитивные (проверяется `check_gen.py`). По Named Pipe идёт бинарный Protobuf с 4-байтовым big-endian префиксом длины, лимит кадра **256 КиБ**. Запрещено передавать `rawJson` и открытые секреты по IPC. В логах и `vpnctl --json` используется `protojson` / `toProto3Json`.
2. **FSM и диаграмма состояний:** актор в `engine/orchestrator/fsm.go` — единственный владелец состояния (17 `ConnectionState`, 18 `ReasonCode`). Файл `docs/state-machine.mmd` обязан оставаться строго в **LF** и синхронным с `engine/orchestrator/fsm.go`.
3. **Контрактные фикстуры:** эталонные контракты лежат в `testdata/contracts/` (FSM, негативный RPC wire, подписки, HWID 404). Новые/изменённые инварианты фиксируются тестами по этим фикстурам.
4. **Строго 12 методов `libXray v26.11.9` (`apiVersion: 3`):** в `engine/libxray/adapter.go` объявлены и используются только 12 документированных методов (`GetFreePorts`, `DecodeSubscriptionText`, `ConvertShareLinksToXrayJson`, `ConvertXrayJsonToShareLinks`, `GenerateAgeKeyPair`, `CountGeoData`, `PingBatch`, `TestXray`, `RunXray`, `StopXray`, `XrayVersion`, `GetXrayState`). Несуществующие методы (`metrics`, `SetTunFd`, `queryStats`) запрещено объявлять или вызывать.
5. **Lifecycle-lock и урезанная копия `testXray`:** `testXray` и `pingBatch` (пачки ≤ 5 `probeConfig`, коды `10000`/`11000` = отказ) допускаются только при остановленном ядре (`StateStopped`). `testXray` вызывается исключительно на урезанной копии конфига (без `tun`, `api`, `metrics` и ссылающихся на них правил маршрутизации).
6. **Недеструктивный патчер (`engine/patcher/`):**
   - **Правило 0 (API Guard):** при включённом `api` первым правилом `routing.rules[0]` вставляется `{"inboundTag":["api"],"outboundTag":"api"}` (приоритет: `api` → пользователь → режим → провайдер).
   - **TUN:** `dns` и `gateway` — строго **соседние (sibling)** ключи в `tun.settings`, IP из `dns` входит в подсеть `gateway`.
   - **Санитизация и валидация:** очистка небезопасных провайдерских `dns` (`localhost`/голые DoH без `dns.hosts`, иначе fallback `-set-dns=true`) и висячих провайдерских ссылок; проверка ссылок выполняется на **полном** конфиге; патчер идемпотентен.
   - **Порты:** `probe`, `metrics`, `api` выделяются через `getFreePorts` с `excludePorts` (исключая `10808`/`10809`) и биндятся только на `127.0.0.1`.
7. **Zero-trust Windows-демон (`daemon-windows/`):**
   - Валидация всех входящих RPC-сообщений (`daemon-windows/ipc/validator.go`).
   - UI никогда не передаёт сырые CLI-аргументы или пути; стратегии Zapret выбираются только по `id` из allowlist.
   - Дочерние процессы (`xray.exe`, `winws*.exe`) привязаны к Windows **Job Object** с `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`.
   - Named Pipe создаётся с ACL для `INTERACTIVE` (`S-1-5-4`) / `Users` + проверкой владельца/сессии клиента.
8. **Границы ядра и лимиты:** лимит конверта `libXray` — 16 MiB (`MaxEnvelopeBytes`). Вся бизнес-логика и доступ к SQLite живут в `engine/`; Flutter UI отвечает только за отображение и ввод (прямой FFI и запуск Xray из UI запрещены).

## 4. Фактические отклонения от TDD v3.5 (не откатывать!)

- **Вырезана логика `wifi`/`lte`:** `network_tags` и `ApplyNetworkBalancerCosts` удалены; в `api/engine.proto` поле 7 (`network_tags`) оставлено в `reserved`, колонка в SQLite удалена миграцией.
- **Zero-CGO на Windows:** `engine/libxray/adapter.go` (`NativeAdapter`) реализован на чистом Go без CGO-линка с libXray; ядро запускается как внешний процесс `bin/xray.exe` (`ProcRunner`).
- **Нет пакета `engine/geo`:** отдельный пакет `engine/geo` не создавался.
- **Zapret Flowseal v2:** поддержка расширена до Flowseal v2 (`winws2.exe` + Lua desync) поверх v1.
- **Парсер подписок и failover:** парсер изолирует битые элементы/URI без падения всей подписки; fallback `User-Agent` — статический список без кэша в SQLite; при `CONFIG_INVALID` в автоподключении выполняется карантин узла + failover; добавлена диагностика форматов Clash YAML / Sing-box.

## 5. Известные дубли (синхронизировать при правках)

- **Симулятор RPC:** `engine-sim/simulator.go` ↔ `app/lib/data/engine_client/sim_engine_client.dart`.
- **Allowlist стратегий Zapret:** `daemon-windows/ipc/validator.go` ↔ `daemon-windows/zapret/manifest.go`.
- **Версия `1.0.0` (4 файла):** `app/pubspec.yaml`, `build/installer/gungnir-vpn.iss`, `daemon-windows/cmd/gungnir-daemon/main.go`, `engine/update/checker.go` (плюс `1.0.0-sim` в `engine-sim/simulator.go`).
- **Репозиторий обновлений:** `DefaultRepo` (`gungnir-vpn/gungnir-vpn`) в `engine/update/checker.go`.
