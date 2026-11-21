# ADR-001: Архитектура процессов (Windows → Android)

- **Статус:** Approved (TDD v3.4 + Delta)
- **Приоритет источников:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-001 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Единый Go-мозг (`engine/`):** подписки, патчер, однопоточный актор FSM v3.4, Watchdog, `netwatch`, SQLite-хранилище и JSON-RPC роутер реализуются один раз на Go (`github.com/Ra-Yest/gungnir-vpn/engine`).
2. **Абстракция `CoreRunner`:** единый контракт запуска ядра с двумя реализациями — `ProcRunner` (Windows: дочерний `xray.exe`) и `InProcRunner` (Android: `runXray` в процессе `:vpn`), покрытыми общими контрактными тестами.
3. **Изоляция `libXray v26.11.9`:** все 12 методов вынесены за интерфейс `engine/libxray.Adapter`; реальная библиотека подключается тегом `//go:build libxray`, а быстрые unit-тесты работают на `FakeAdapter`.
4. **Windows (10 1809+):** привилегированная служба `GungnirVpnDaemon` (`LocalSystem`, `%ProgramFiles%`) запускает `xray.exe run -config <json> -set-dns=false -error-file <path>` (рядом `wintun.dll`), предсоздавая файл `-error-file`. UI — непривилегированный Flutter, общение по named pipe `\\.\pipe\gungnir-vpn-engine`.
5. **Android (9+, `minSdk = 28`, `LIBXRAY_ANDROID_API=28`):** `engine` + `libXray` собираются одним `gomobile bind` в AAR (NDK r28+, AGP 8.5.1+, 16 КБ `CGO_LDFLAGS`) с границей из 3 функций: `Call(json string) string`, `SetListener(EventListener)`, `Shutdown()`. Работает в процессе `:vpn`; TUN fd передаётся через `env` (`xray.tun.fd`).
6. **Flutter UI:** только отображение и ввод; прямой FFI и вызов ядра запрещены.
