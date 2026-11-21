# ADR-002: Модель подписки, Age-расшифровка, Happ и хранилище

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-002 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **SQLite без CGO:** `modernc.org/sqlite`, режим WAL, версионированные миграции, доступ только из `engine/store`.
2. **Age-препроцессор (`decodeSubscriptionText`):** все входные подписки пропускаются через `share.DecodeSubscriptionText(text, secretKey)` (`libXray v26.11.9`, до 16 МиБ в памяти, ключи `AGE-SECRET-KEY-1...` и `AGE-SECRET-KEY-PQ-1...`) без потери `routing`/`dns`/`balancers`. Незашифрованный текст возвращается как есть.
3. **Разбор форматов:** расшифрованный JSON-массив полных конфигов Xray разбирает собственный Go-парсер; `convertShareLinksToXrayJson` используется только для `vless://` URI и base64-списков.
4. **Классификация `ServerEntry`:** `stub` (`0.0.0.0`, порт `1`, нулевой UUID или эвристика `remarks`), `pool` (`routing.balancers`), `single`. Провайдерские правила маршрутизации дедуплицируются по хэшу в памяти и SQLite.
5. **Метаданные Happ (HTTP-заголовки + `#`-строки в теле):** `Profile-Title` (≤ 25), `Profile-Update-Interval`, `Subscription-Userinfo` (`total=0` → `∞`; дни рассчитываются по заголовку `Date` ответа панели, не по локальным часам), `Announce` (≤ 200, plain/`base64:`), `sub-expire` + `sub-expire-button-link`, `subscription-always-hwid-enable`, `per-app-proxy-mode`/`list`, `subscription-autoconnect`/`type`, `no-limit-xhttp-enabled`, `Support-Url`, `Profile-Web-Page-Url`. Все внешние ссылки валидируются строго на схему `https://`.
6. **HWID и HTTP 404 (Remnawave v3.0+):** `X-HWID` строго по `/^[a-zA-Z0-9=-]{10,64}$/`. При **HTTP 404** парсер обязан сначала проверить заголовки `x-hwid-active`, `x-hwid-not-supported`, `x-hwid-limit`, `x-hwid-max-devices-reached` и перевести в `Attention{HWID_LIMIT}` / `Attention{SUB_STUB}` вместо `SUB_FETCH_FAIL`.
