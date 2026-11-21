# ADR-009: Android-специфика (`app.gungnir.vpn`, Android 9–16)

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-009 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Минимальный SDK:** `minSdk = 28` (Android 9+), `LIBXRAY_ANDROID_API=28`, AGP 8.5.1+, NDK r28+ (локально r29).
2. **Изоляция `:vpn` и автономность:** `VpnService` + единый Go AAR работают в процессе `:vpn`. Плитка Quick Settings (`TileService`), уведомление и Always-on VPN запускают `:vpn` автономно без Flutter UI: при `onStartCommand(null)` сессия восстанавливается из `EncryptedSharedPreferences`.
3. **Foreground Service на Android 14–16 (`specialUse`):**
   - `foregroundServiceType="systemExempted"` **запрещён** (`SecurityException` на API 34+).
   - В `AndroidManifest.xml`: `FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_SPECIAL_USE`, `android:permission="android.permission.BIND_VPN_SERVICE"`, `android:foregroundServiceType="specialUse"`, `<property android:name="android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE" android:value="vpn" />`.
   - В Kotlin при `SDK_INT >= 34`: `startForeground(..., ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)` внутри `try/catch` в первые 5 с.
4. **Адаптивный лимит памяти и 16 КБ:** `GOMAXPROCS` (`2–4`), `debug.SetMemoryLimit(96 MiB)` базово, автоматическое повышение до `150 MiB` при транспорте `xhttp` или заголовке Happ `no-limit-xhttp-enabled: 1` (`no-limit-enabled: 1`). Проверка 16 КБ ELF выполняется на всех `.so` в AAR и APK.
5. **IPv6, петля сокетов и порядок запуска:** в `VpnService.Builder` добавляются `fd00::/64` и маршрут `::/0`; защита сокетов через protect-контроллер libXray + `addDisallowedApplication("app.gungnir.vpn")`; строгий порядок `setDNS` → `runXray` → `stopXray` → `resetDNS`.
6. **Per-app & Always-on:** системные `addAllowedApplication`/`addDisallowedApplication` (включая пресет провайдера `per-app-proxy-list`); чтение `isAlwaysOn` / `isLockdownEnabled` (API 29+); `onRevoke` → `Attention{REVOKED_BY_SYSTEM}`. MTU `1400` vs `1500` на LTE уточняется в `S-05`.
