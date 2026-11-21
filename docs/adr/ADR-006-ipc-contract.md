# ADR-006: IPC-контракт между UI и Go `engine`

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-006 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Единый источник истины:** `api/engine.schema.json` + `api/reasons.yaml`. Кодогенерация Go и Dart (`freezed`, `reasons.*.json`) проверяется гейтом `check_gen.py` (и `make gen && git diff --exit-code` в CI). Изменения схемы строго аддитивны.
2. **Транспорт Windows:** построчный JSON-RPC 2.0 поверх `\\.\pipe\gungnir-vpn-engine`. Клиент во Flutter (`PipeEngineClient`) реализуется на **чистом Dart** в фоновом изоляте (`win32` / `dart_ipc` с `FILE_FLAG_OVERLAPPED` + `OVERLAPPED`), без C++-плагина в Windows-runner.
3. **Транспорт Android:** Flutter UI в основном процессе ↔ `:vpn` (`VpnService` + Go `engine`) через bound `Service` + `Messenger`/AIDL; Kotlin прозрачно пересылает JSON-строки.
4. **Handshake & Feature-Flags:** первый вызов `hello` возвращает `{protocol, engineVersion, xrayVersion, features[], sessionToken}`. Несовместимый `protocol` открывает экран «Обновите приложение».
5. **Snapshot & `seq`:** при подключении/переподключении UI запрашивает `state.snapshot`, затем подписывается на события с монотонным `seq`; пропуск `seq` инициирует повторный `state.snapshot`.
6. **Лимиты и троттлинг:** `rawJson` никогда не передаётся через IPC; лимит одного сообщения — **256 КиБ**. События `Speed` троттлятся до 1 Гц (скаляры); 60 точек спарклайна запрашиваются методом `speed.sparkline` только при видимой `SpeedTile`.
7. **Симулятор и CLI:** `engine-sim` (9 YAML-сценариев) и минимальный `vpnctl` (MVP, Задача 6) работают поверх того же IPC-контракта.
