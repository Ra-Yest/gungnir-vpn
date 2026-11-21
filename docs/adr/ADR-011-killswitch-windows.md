# ADR-011: Kill-Switch на Windows (Level 0 в v1, Level 1 в v1.1)

- **Статус:** Proposed (L0 in v1, L1 in v1.1)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-011 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Уровень 0 (входит в v1 MVP):** встроенный в Xray флаг `autoSystemWfpBlockLeak: ["dns", "misconfigtun"]`. Закрывает DNS и IPv6-утечки во время работы `xray.exe`, но снимается при падении ядра. Поэтому в v1 UI отображает честный статус **«VPN включён»** (не «Защищено»).
2. **Уровень 1 (v1.1):** постоянные (persistent) WFP-фильтры под управлением `GungnirVpnDaemon` (собственные provider/sublayer GUID): блокировка исходящего трафика с высокоприоритетными permit-фильтрами для TUN (`utun10`), loopback, LAN и IP активных VPN-узлов. Стандартные правила Windows Firewall не применяются.
3. **Аварийное снятие (v1.1 + `net.reset` в v1):** при падении ядра с активным L1 клиент переходит в `Attention{KILLSWITCH_ACTIVE}` с кнопками «Переподключить» и «Выключить защиту»; в v1 команда `net.reset` демона уже умеет очищать зависшие маршруты, адаптер и WFP-фильтры. Прототип WFP проверяется в `S-04` (шаг 0.12).
