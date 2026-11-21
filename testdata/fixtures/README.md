# Маскированные золотые фикстуры (`testdata/fixtures/`)

> Эта директория защищена политикой `red_protected` — автономные воркеры не имеют права редактировать эталонные фикстуры.

## Синтетический стартовый набор (8 фикстур по TDD §8.3)
1. `01-pool-balancer.json` — `pool` с `routing.balancers`, `burstObservatory`, весами `lte-*`/`wifi-*`, `10808`/`10809`, `dnsLog: true`, `policy.levels`.
2. `02-single-xhttp-finalmask.json` — `single` с `xhttpSettings`, `finalmask.tcp` (`lengths`/`delays`/`maxSplit`), `mux`, `sockopt`.
3. `03-single-grpc-dialerproxy.json` — `single` с `grpcSettings`, `dialerProxy` и отсутствующей секцией `routing` (проверка Правила 0).
4. `04-stub-provider.json` — три вида `stub` (`0.0.0.0:1`, нулевой UUID, текст `remarks`).
5. `05-happ-hash-headers.txt` — `#`-заголовки Happ (`base64:` announce, `sub-expire-button-link`, `always-hwid`, `per-app-proxy-list`, `no-limit-xhttp-enabled`) + дублирующиеся правила.
6. `06-age-x25519-envelope.json` — контейнер Age X25519 для тестов `decodeSubscriptionText`.
7. `07-age-mlkem768-envelope.json` — контейнер постквантового Age ML-KEM-768 + X25519.
8. `08-http-404-hwid-limit.json` — ответ HTTP 404 Remnawave v3.0+ с заголовками `x-hwid-*` и `Date`.

## Добавление реальных подписок (безопасно, локально)
Прогоните реальный файл подписки через локальный санитайзер перед копированием сюда:
```powershell
python build/scripts/mask_fixtures.py --input path\to\raw_sub.json --output testdata\fixtures\09-real-masked.json
```
