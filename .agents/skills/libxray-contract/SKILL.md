---
name: libxray-contract
description: Enforces the strict XTLS/libXray v26.11.9 (apiVersion 3) 12-method contract, lifecycle-lock, Rule 0 API Guard (Xray #5573), Age decoding, and Windows/Android core invocation rules.
---

# libXray v26.11.9 & Patcher Contract

Use this skill whenever touching `engine/libxray/`, `engine/subscription/`, `engine/patcher/`, `engine/watchdog/`, or `build/libxray/`.

## Exact 12 Methods (`apiVersion: 3`, 16 MiB envelope)
`getFreePorts`, `decodeSubscriptionText`, `convertShareLinksToXrayJson`, `convertXrayJsonToShareLinks`, `generateAgeKeyPair`, `countGeoData`, `pingBatch`, `testXray`, `runXray`, `stopXray`, `xrayVersion`, `getXrayState`.
- Non-existent methods (NEVER call): `metrics`, `SetTunFd`, `queryStats`.
- Always route calls through `engine/libxray.Adapter`; isolate real `XTLS/libXray` behind `//go:build libxray`.

## Mandatory Invariants
1. **Age Preprocessor:** Pass every raw subscription body through `decodeSubscriptionText` (handles X25519 + ML-KEM-768+X25519 in memory up to 16 MiB without losing `routing`, `dns`, or `balancers`). Parse decrypted JSON arrays with our own Go parser; use `convertShareLinksToXrayJson` only for URI/base64 lists.
2. **Lifecycle-Lock:** `testXray` and `pingBatch` fail while `runXray` is active. Run `testXray` ONLY on a trimmed copy stripped of `tun`, `api`, and `metrics`.
3. **pingBatch:** Removed `locationUrl`/`locationJson` in `v26.11.9`. Send batches of <= 5 lightweight `probeConfig` (`outbounds` + `dialerProxy` only); treat codes `10000` and `11000` as failure.
4. **Rule 0 (API Guard — Xray #5573):** Initialize `routing: {"domainStrategy": "AsIs", "rules": []}` if absent, then insert `{"type":"field","inboundTag":["api"],"outboundTag":"api"}` at `routing.rules[0]` BEFORE any `process`, user, mode, or provider rules.
5. **Ports & DNS:** Request `probe`, `metrics`, and `api` ports in one `getFreePorts` call with `excludePorts`, bind to `127.0.0.1` only. Use `settings.name: "utun10"`, `sockopt.domainStrategy: "UseIP"` on Windows, and invoke `xray.exe` with `-set-dns=false` (with `=`) and pre-created `-error-file`.
