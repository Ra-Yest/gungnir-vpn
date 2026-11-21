# ADR-003: Недеструктивный патчер конфигов Xray (Правило 0 + Правила 1–16)

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-003 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
Патчер клонирует `rawJson` как произвольное JSON-дерево (`map[string]any`) без жёстких Go-структур и применяет правила:
- **Правило 0 (API Guard — Xray #5573, КРИТИЧНО):** если `routing` или `routing.rules` отсутствуют, инициализировать `routing: {"domainStrategy": "AsIs", "rules": []}`. Всегда вставлять `{"type": "field", "inboundTag": ["api"], "outboundTag": "api"}` на `routing.rules[0]` строго ДО любых `process`, пользовательских, режимных и провайдерских правил.
- **1. `inbounds`:** удалить провайдерские (`10808`/`10809`), добавить `tun` и `probe` со случайными портами (один вызов `getFreePorts` с `excludePorts` для `probe`, `metrics`, `api`) и сессионными учётными данными.
- **2. Очистка корня:** удалить `meta` и `remarks`.
- **3. `log`:** принудительно `loglevel: "warning"`, `dnsLog: false`.
- **4. `policy`:** глубокое слияние — включить `system.stats*`, сохранив `levels` провайдера.
- **5. `metrics` / `stats`:** `metrics.listen` на случайном `127.0.0.1:<port>` + `stats: {}`.
- **6–7. Теги и порядок `outbounds`:** теги и порядок не менять (первый outbound = маршрут по умолчанию; не вставлять `direct` первым).
- **8. Транспорт и DNS:** сохранить `mux`, `sockopt`, `finalmask` (`lengths`/`delays`/`maxSplit`), `xhttpSettings`, `grpcSettings`; на Windows добавить `sockopt.domainStrategy: "UseIP"` на исходящих прокси.
- **9, 14. Приоритет `routing.rules`:** `api` (Правило 0) → пользователь (`process`/домены) → режим → провайдер (отключаем переключателем «Только мои правила»).
- **10. TUN:** фиксированное `name: "utun10"`, `mtu: 1500` (на Android сверить `1400` в `S-05`), `gateway` (с `dns` внутри), `autoSystemRoutingTable`, `autoOutboundsInterface`, на Windows `autoSystemWfpBlockLeak: ["dns", "misconfigtun"]`.
- **11–12. Валидация:** защитный тест на отсутствие `downloadSettings` без `address` (#5997); `testXray` запускается только при остановленном ядре и только на урезанной копии без `tun`, `api`, `metrics`.
- **13. gRPC `api`:** `{"tag": "api", "listen": "127.0.0.1:<random>", "services": ["RoutingService", "StatsService", "HandlerService"]}`.
- **15–16. Инварианты (property-тесты):** `rules[0]` = API Guard, замкнутость всех ссылок тегов (`outboundTag`/`balancerTag`/`fallbackTag`/`dialerProxy`), первый outbound ≠ `blackhole`/`stub`, идемпотентность `patch(patch(x)) == patch(x)`.
