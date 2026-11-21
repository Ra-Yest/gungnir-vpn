# Результаты Итерации 0 (Spike & Environment Verification)

*Синхронизировано с разделом 10.1 [TDD-v3.4.md](specs/TDD-v3.4.md) и [TDD-v3.4-delta.md](specs/TDD-v3.4-delta.md).*

## 1. Предзаполненные подтверждённые факты (✅ по апстрим-источникам)

| Шаг | Область | Зафиксированное решение |
| --- | --- | --- |
| **0.1, 0.3, 0.17** | `XTLS/libXray v26.11.9` | Зафиксирован релиз `v26.11.9` (`Xray-core v26.11.9`, `apiVersion: 3`, лимит конверта 16 МиБ). Ровно **12 методов** в `Invoke`, включая `decodeSubscriptionText` (Age X25519 и постквантовый ML-KEM-768+X25519 в памяти без потери `routing`/`dns`/`balancers`). Поля `locationUrl`/`locationJson` удалены из `pingBatch` → вынесены в Фазу 2 `engine/watchdog`. |
| **0.2** | `Remnawave v3.0+` | Валидный `X-HWID` строго соответствует `/^[a-zA-Z0-9=-]{10,64}$/`. При включённом HWID-лимите и отсутствии/невалидности HWID панель возвращает **HTTP 404** с заголовками `x-hwid-active`, `x-hwid-not-supported`, `x-hwid-limit`, `x-hwid-max-devices-reached`. |
| **0.5** | `Xray-core` PR #6334 | `finalmask.tcp` (`"type": "fragment"`) поддерживает `packets` (`"tlshello"`, `"1-3"`), диапазоны `length`/`delay`, пофрагментные массивы `lengths`/`delays` и `maxSplit`. Патчер сохраняет структуру без разрушения. |
| **0.8** | `Flowseal Zapret v1.10.4` | Пользовательские исключения пишутся строго в `lists/ipset-exclude-user.txt` (IP узлов + подсети TUN) и `lists/list-exclude-user.txt` (SNI узлов), пользовательские домены — в `lists/list-general-user.txt`. Поддержаны `ALT13`, `FAKE TLS AUTO`, RTMP-безопасный `%GameFilterTCP%` (`1024-1934,1936-65535`) и очистка кэша 4 веток Discord. |
| **0.9** | Windows Named Pipe | Конкурентные `ReadFile`/`WriteFile` требуют `FILE_FLAG_OVERLAPPED` + `OVERLAPPED`; реализуется на чистом Dart (`win32` / `dart_ipc` в отдельном изоляте) без C++-плагина. |
| **0.10, 0.20** | `Xray` #6413, `libXray` #171 | Ошибка потери интерфейса `#6412` исправлена в PR #6413 (`3263ae9`). `xray.exe` поддерживает `-set-dns=false` (обязательно через `=`). Фиксированное имя Wintun `"utun10"` позволяет переиспользовать адаптер. |
| **0.11, 0.14** | `Xray` #5573 & `RoutingService` | Доступны `OverrideBalancerTarget`, `GetBalancerInfo`, `TestRoute`, `AddRule`. Для предотвращения паники `index out of range` (`#5573`) Правило 0 (`inboundTag: ["api"] -> outboundTag: "api"`) всегда ставится на `routing.rules[0]` строго до любых `process`-правил. |
| **0.13** | Android 14–16 FGS и 16 КБ | Запрещён `systemExempted` (`SecurityException` на API 34+); строго `foregroundServiceType="specialUse"` + `PROPERTY_SPECIAL_USE_FGS_SUBTYPE="vpn"`. Сборка 16 КБ: `minSdk = 28`, `LIBXRAY_ANDROID_API=28`, NDK r28+, AGP 8.5.1+, `CGO_LDFLAGS="-O2 -s -w -Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"`. |
| **0.16** | `Happ` метаданные | Поддерживаются HTTP-заголовки и `#`-строки в теле, `base64:` в `Announce`, `sub-expire` + `sub-expire-button-link`, `subscription-always-hwid-enable`, `per-app-proxy-mode`/`list`, `subscription-autoconnect`/`type`, `no-limit-xhttp-enabled`. |

---

## 2. Локальное сборочное окружение (проверено перед Фазой 2)

- **OS:** Windows 11 (`NT 10.0.26200.0`), Visual Studio Community 2022 (`17.14`, workload `NativeDesktop`)
- **Go:** `1.27.4` (`windows/amd64`), `gomobile`, `gobind`, `gopls v0.24.0`
- **Flutter / Dart:** `Flutter 3.50.1` (stable), `Dart 3.14.0`
- **Java / Android:** `OpenJDK 17.0.21`, `ANDROID_HOME=D:\Android\Sdk` (`android-35`, `android-36`, `build-tools 35.0.0`), `ANDROID_NDK_HOME=D:\Android\Sdk\ndk\29.0.14206865` (`llvm-readelf.exe` присутствует)
- **C/C++ & Build:** `gcc`/`g++ 15.2.0` (MSYS2 UCRT64), `mingw32-make 4.4.1`, `cmake`, `ninja`, `Python 3.12.11` / `3.14.8`
- **Inno Setup (`iscc`):** требуется установить к Задаче 17 (`T-17`)

---

## 3. Оставшиеся локальные шаги Итерации 0 (вынесены в `.pipeline/tasks.spike.json`)

| ID | Шаги TDD | Статус | Что зафиксировать после прогона |
| --- | --- | --- | --- |
| `S-01` | `0.1`, `0.4`, `0.15` | Ожидает | Хэши `libXray v26.11.9` в `engine/go.mod`, результат `testXray` (урезанная копия) на 8 фикстурах, наличие ссылок `geosite:`/`geoip:` (нужен ли `engine/geo` в v1). |
| `S-02` | `0.6`, `0.7`, `0.18` | Ожидает | Структура `/debug/vars` (`stats.outbound`, `observatory`), выбор механизма проб при активном TUN (gRPC `HandlerService` vs короткий `xray.exe` + привязка к физ. интерфейсу). |
| `S-03` | `0.2`, `0.19` | Ожидает (с живой панелью) | Подтверждение HTTP 404 + `x-hwid-*` и формата заголовка `Date` / `expire` на боевой подписке провайдера (секреты не сохранять; фикстуры прогонять через `build/scripts/mask_fixtures.py`). |
| `S-04` | `0.12`, `0.14` | Ожидает | Поведение `process`-правил Xray для UWP и Electron на Windows 10 1809+/11 и прототип постоянных WFP-фильтров (задел под v1.1). |
| `S-05` | `0.13`, `0.21`, `0.22` | Ожидает | Проверка `llvm-readelf -l` на собранном 16 КБ AAR, тест 3-функционной границы `gomobile` на пересоздании Activity, стабильность «Отпечатка сети» без Location permission и замер MTU `1400` vs `1500` на LTE. |
| `0.23` | Автогейт WCAG | Автоматизирован | Проверяется скриптом `build/scripts/check_wcag.py` сразу после создания `app/lib/core/theme/tokens.dart` (Задача `T-07a`). |
