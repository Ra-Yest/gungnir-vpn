# ADR-008: Сеть, смена интерфейса, Happy Eyeballs и сон ОС

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-008 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Отпечаток сети вместо SSID:** `transport(Wi-Fi|Cellular|Ethernet)` + `hash(gatewayIP + dnsServers)` + страна/ASN из последнего кэша геолокации (на Android работает без разрешения на геолокацию). SSID на Windows используется лишь как необязательная подсказка в UI.
2. **Windows `netwatch`:** подписка на `NotifyIpInterfaceChange` и `NotifyRouteChange2` → `NetChanged{ifName, dns[], fingerprint, epoch}` с дебаунсом **3 с**. Благодаря `-set-dns=false` (PR #171) смена одних только DNS на том же интерфейсе не перезапускает `xray.exe`. При смене физ. интерфейса / отпечатка сети — быстрое переключение + сброс карантина + мягкий режим Watchdog на 30 с.
3. **Сон и пробуждение ОС:** `PowerBroadcast` переводит FSM в `Suspended`; при выходе из сна генерируется `NetChanged` с проверкой канала.
4. **DNS-кэширование:** `sockopt.domainStrategy: "UseIP"` на исходящих прокси-соединениях на Windows. Опция «Закрепить последний рабочий IP узла» (выкл. по умолчанию; подменяет `address` только при наличии `serverName`).
5. **Android `netwatch` и энергия:** `registerDefaultNetworkCallback` → `setUnderlyingNetworks` + проверка канала. При `SCREEN_OFF`: остановка обновления скорости в уведомлении, замедление опроса `/debug/vars` до 30 с, обновление подписок через `WorkManager` (`CONNECTED`, не `BATTERY_LOW`).
6. **Happy Eyeballs для загрузки подписки:**
   - При `Connected{verified: true}` — сначала через активный VPN-туннель (с fallback напрямую).
   - При выключенном VPN — прямой запрос + через **800 мс** параллельный запрос через встроенный Go DoH-резолвер (прямой IP в URL); принимается первый успешный ответ.
   - Поддержка `If-None-Match` / `If-Modified-Since`, джиттер ±10% к `Profile-Update-Interval`, stale-while-revalidate.
