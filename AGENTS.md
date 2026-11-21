# Gungnir VPN — Repository Agent Instructions (AGENTS.md)

> Layer 1 static prompt prefix (kept concise and static for Prompt Caching).
> Full specs live in `docs/specs/TDD-v3.4.md`, `docs/specs/TDD-v3.4-delta.md`, `docs/adr/`, and `docs/screens/`.

## 1. Identity, Targets & Stack
- **Product:** `Gungnir VPN` · Android `app.gungnir.vpn` (`minSdk = 28`, `LIBXRAY_ANDROID_API=28`) · Windows `10 1809+` (Inno Setup)
- **Windows Service & Pipe:** `GungnirVpnDaemon` · `\\.\pipe\gungnir-vpn-engine` · Deep links: `gungnir://`, `happ://`, `v2raytun://`
- **Go Modules:** `github.com/Ra-Yest/gungnir-vpn/{engine,engine-sim,daemon-windows}` · SQLite: `modernc.org/sqlite` (no CGO)
- **UI:** Flutter + Dart (`flutter_riverpod`, `freezed`, `go_router`, pure-Dart overlapped pipe via `win32`/`dart_ipc`)
- **Pinned Upstreams (`build/versions.json`):** `XTLS/libXray v26.11.9` (`apiVersion: 3`) · `Flowseal/zapret-discord-youtube v1.10.4`

## 2. Repository Layout
- `api/` — `engine.schema.json`, `reasons.yaml`, `thresholds.json`, `gen/` (Yellow Zone)
- `engine/` — Go core: `libxray`, `subscription`, `patcher`, `orchestrator`, `watchdog`, `netwatch`, `store`, `geo`, `update`, `rpc`
- `engine-sim/` — Go IPC simulator (`scenarios/*.yaml`) + `vpnctl` CLI
- `daemon-windows/` — Windows LocalSystem service, pipe ACL, `procrunner`, `zapret`, `wfp`, `diagnostics`
- `android/` — Kotlin `:vpn` process (`VpnService` `specialUse`, AIDL, Quick Settings) + `gomobile` 3-fn bridge
- `app/` — Flutter UI (`lib/{core,data,domain,state,ui}`, `test/fonts/`)
- `build/` — Build scripts (`scripts/*.py`, `libxray/`, `signing/`, `installer/`, `versions.json`)
- `testdata/` — Masked fixtures (`fixtures/` Red Zone), metric traces (`traces/`), presets (`presets/`)
- `docs/` — `specs/` & `adr/` (Red Zone), `screens/`, `spike-results.md`, `state-machine.mmd`

## 3. Verification & Codegen Commands (Non-Interactive)
- Codegen + sync check: `python build/scripts/gen.py` · `python build/scripts/check_gen.py`
- Go checks: `python build/scripts/gate_go.py` (targeted: `go test -count=1 ./engine/<pkg>/...`)
- Flutter checks: `python build/scripts/gate_flutter.py` (targeted: `flutter test test/<path>`)
- WCAG contrast: `python build/scripts/check_wcag.py`
- Secret leak check: `python build/scripts/check_secrets.py`
- Android 16KB ELF check: `python build/scripts/check_elf16k.py`
- Never hand-edit generated files in `api/gen/`, `*.freezed.dart`, `*.g.dart`, `app_localizations*.dart`.

## 4. Mandatory Engineering Rules (TDD Section 11 + Delta)
1. **UI/Core Isolation:** Never invoke Xray or Go `engine` from Flutter UI. Communicate strictly via Windows overlapped named pipe (pure Dart isolate) or Android `:vpn` bound service.
2. **UI Tokens & WCAG:** No hardcoded colors, spacing, radii, or user strings outside `app/lib/core/theme/tokens.dart` and ARB (`ru`/`en`). All text/surface pairs must pass WCAG (`>= 4.5:1` / `>= 3.0:1`). UI reads data strictly via `EngineClient` (`SimEngineClient` in tests).
3. **IPC Limits & Schema Sync:** Never transmit raw provider `rawJson` over IPC. Max IPC message size is 256 KiB. Any edit in `api/` requires running `python build/scripts/gen.py`.
4. **Strict `libXray v26.11.9` Contract:** Use ONLY the 12 methods (`getFreePorts`, `decodeSubscriptionText`, `convertShareLinksToXrayJson`, `convertXrayJsonToShareLinks`, `generateAgeKeyPair`, `countGeoData`, `pingBatch`, `testXray`, `runXray`, `stopXray`, `xrayVersion`, `getXrayState`) behind `engine/libxray.Adapter`. Never call non-existent `metrics`, `SetTunFd`, or `queryStats`. Never pass removed `locationUrl` to `pingBatch`.
5. **Lifecycle-Lock & Trimmed `testXray`:** Never call `testXray` or `pingBatch` while `runXray` is active. Run `testXray` only on a trimmed copy without `tun`, `api`, and `metrics`; run `pingBatch` only on lightweight `probeConfig` batches (<= 5).
6. **Non-Destructive Patcher & Age Preprocessor:** Clone provider JSON as generic maps/trees (no rigid structs), preserve `outbounds` order and all tags. Pre-process all subscriptions with `decodeSubscriptionText` (Age X25519/ML-KEM-768 in memory <= 16 MiB); parse JSON arrays with our Go parser; use `convertShareLinksToXrayJson` only for URI/base64 lists.
7. **Ephemeral Loopback Ports:** Request `probe`, `metrics`, and `api` ports in one `getFreePorts` call with `excludePorts`, bind strictly to `127.0.0.1`, close on stop. Never hardcode `10808`/`10809`.
8. **Data Over Code:** Routing mode rules come from data matrices; error reasons and copy live strictly in `api/reasons.yaml` and ARB; Watchdog profiles live in `api/thresholds.json`.
9. **Seamless Switching & Android Order:** Switch `pool` nodes via gRPC `OverrideBalancerTarget` and guard quarantine against `burstObservatory` drift via `GetBalancerInfo` (restart is fallback only). Android strictly follows `setDNS -> runXray -> stopXray -> resetDNS`.
10. **Traceability, Security & No ICMP:** Log every FSM transition with reason code; mask secrets (UUID, `pbk`, Age keys, tokens) in logs and exports; measure latency via HTTP/TCP/TLS through node (never ICMP); never masquerade as third-party VPN clients.
11. **Zero-Trust Windows Daemon:** Validate every IPC payload against `api/engine.schema.json`. UI never sends raw CLI args or arbitrary paths; Zapret strategies select by signed manifest `id` only; daemon writes `diagnostics.export`. Validate `https://` scheme for external Happ URLs and enforce session/token verification on named pipe.
12. **Feature-Gates for Hypotheses:** Guard every `⚠️` item behind feature flags driven by `docs/spike-results.md` and core version.
13. **Small PRs & Visual Verification:** Keep changes scoped (<= 5 source files/task); tag pixel-sensitive Flutter goldens `golden-linux` for Linux CI while verifying widget/semantics/WCAG on `SimEngineClient` locally.
14. **Async Phase 2 Geolocation & Two-Phase Watchdog:** Run `locationUrl` GET (<= 64 KiB) asynchronously in Phase 2 decoupled from channel verification (429/failure never blocks `Connected{verified:true}`). Confirm live-counter stalls via quick HEAD probe before switching.
15. **Xray #5573 API Guard (Rule 0):** `engine/patcher` MUST initialize `routing` if absent and ALWAYS place `{"type":"field","inboundTag":["api"],"outboundTag":"api"}` at `routing.rules[0]`, strictly before any `process` or user/mode rules.
16. **Remnawave v3.0+ HWID & HTTP 404:** Generate `X-HWID` matching `/^[a-zA-Z0-9=-]{10,64}$/`. Inspect `x-hwid-*` headers even on HTTP `404` before returning `SUB_FETCH_FAIL`.
17. **Flowseal Zapret v1.10.4 User Lists:** Write generated exclusions/domains ONLY to `lists/ipset-exclude-user.txt`, `lists/list-exclude-user.txt`, and `lists/list-general-user.txt`. Never bundle `winws.exe` or `WinDivert*` in git.
18. **Android 14–16 Compliance:** Never use `foregroundServiceType="systemExempted"`. Use `specialUse` + `PROPERTY_SPECIAL_USE_FGS_SUBTYPE="vpn"`, `minSdk = 28`, NDK r28+, AGP 8.5.1+, 16 KiB ELF alignment (`max-page-size=16384`) verified across all APK `.so` files, and adaptive `debug.SetMemoryLimit` (`96 MiB <-> 150 MiB` on `xhttp`).

## 5. Pipeline Zones & Operational Rules
- **RED ZONE (Instant Rollback):** `.pipeline/**`, `pipeline.yaml`, `.env*`, `.agents/**`, `AGENTS.md`, `docs/specs/**`, `docs/adr/**`, `testdata/fixtures/**`.
- **Existing Tests Immutable:** Never modify (`M`), delete (`D`), or rename (`R`) existing test files (`*_test.go`, `app/test/**/*_test.dart`, `android/**/src/test/**`). Always add (`A`) **new** feature-scoped test files (`<pkg>_<feature>_test.go`) inside `allowed_paths`.
- **YELLOW ZONE (Triggers Master Review):** `api/**`, `Makefile`, `go.work`, `**/go.mod`, `app/pubspec.yaml`, `app/lib/core/theme/tokens.dart`, `app/lib/core/router/**`, `android/build.gradle*`, `android/vpn/AndroidManifest.xml`, `build/scripts/**`. Escalate via `STATUS: NEEDS_ARCH_CHANGE` instead of hacking shared layers.
- **No `.pipeline/` Access & No Git Commits:** Never read/edit `.pipeline/` or run `git commit`/`git reset`. Output reports via structured stdout blocks (`BEGIN_REPORT`, `BEGIN_PROGRESS`, `STATUS: DONE`).
- **No Placeholders:** Zero `TODO`, `FIXME`, `NotImplementedError`, empty stubs, or omitted code. Avoid starting comments with `// stub` or `# stub` (write `// provider stub entry` instead to avoid PlaceholderGuard false triggers).
