# Repository Agent Instructions (AGENTS.md)

> Static prompt prefix (Layer 1) read by every pipeline role.
> Keep concise, factual, and free of timestamps or ephemeral task notes so provider prompt caching stays warm.
> **Current delivery phase:** Windows v1.0 (`engine`, `api`, `engine-sim`, `vpnctl`, `daemon-windows`, Flutter `app` for Windows). Android (`12a`–`12c`, `13`) is deferred to the next phase — keep interfaces platform-agnostic, do not write Android-specific code in this phase.

## 1. Project Stack & Architecture (TDD v3.5)

- **Core Engine & Daemon:** Go (`engine/`, `engine-sim/`, `daemon-windows/`), SQLite via `modernc.org/sqlite` (pure Go, no cgo), `libXray v26.11.9` (`apiVersion: 3`), `Flowseal/zapret-discord-youtube v1.10.4` (downloaded separately by daemon, never bundled in installer).
- **IPC Contract:** Protobuf v3 (`api/engine.proto`) with standard `protoc-gen-go` + `protoc-gen-dart` codegen; binary 4-byte big-endian length-prefixed framing on Windows Named Pipe (`\\.\pipe\gungnir-vpn-engine`); `protojson` for logs and `vpnctl status --json`.
- **Desktop UI:** Flutter (Windows) with `flutter_riverpod`, `protobuf`, `go_router`, `window_manager`, `tray_manager`, `local_notifier`, `win32` (`FILE_FLAG_OVERLAPPED` pure-Dart isolate, no C++ runner plugin), `intl` (`ru` ARB, Dark theme v1.0).
- **Directory Layout:**
  - `api/` — `engine.proto`, `reasons.yaml`, `gen/{go,dart,l10n}` (Yellow Zone)
  - `engine/` — Go core: `subscription`, `patcher`, `orchestrator`, `watchdog`, `netwatch`, `store`, `update`, `rpc`, `libxray`
  - `engine-sim/` — Go simulator (9 YAML scenarios) & `vpnctl` CLI over Protobuf pipe
  - `daemon-windows/` — privileged Windows service, Named Pipe ACL, Job Object, `ProcRunner`, `zapret`, `recovery`, `diag`, `discord`
  - `app/` — Flutter UI (`lib/{core,data,domain,state,ui}`, `test/`)
  - `build/` — `versions.json`, honest verification scripts (`build/scripts/`), Windows installer (`build/installer/`)
  - `.contracts/fixtures/` — frozen cross-seam contract fixtures (Red Zone)
  - `testdata/fixtures/` — frozen anonymized subscription fixtures (Red Zone)

## 2. Deterministic Verification Commands

Run the exact non-interactive commands relevant to your task before reporting completion:

```powershell
# Codegen & sync check
make gen
python build/scripts/check_gen.py

# Secret leak & WCAG contrast checks
python build/scripts/check_secrets.py
python build/scripts/check_wcag.py

# Go vet & tests
go vet ./...
go test -race ./...

# Flutter analyze & tests
flutter analyze
flutter test
```

## 3. CLI Generators First (No Manual Boilerplate)

- Always generate Go/Dart Protobuf bindings and `reasons.ru.json` via `make gen` (`protoc-gen-go`, `protoc-gen-dart`) — never hand-edit generated files under `api/gen/**`, `*.pb.go`, `*.pb*.dart`, `app_localizations*.dart`, or lockfiles.
- Generate `docs/state-machine.mmd` from the declarative Go FSM transition table in `engine/orchestrator` — never hand-edit it.

## 4. Repository Access Zones (Enforced Automatically by Diff Guard)

- **RED ZONE (Strictly Forbidden — Instant Rollback):**
  - Pipeline & runtime state: `.pipeline/**`, `pipeline.yaml`
  - Agent rules & specs: `AGENTS.md`, `.agents/**`, `docs/specs/**`, `docs/adr/**`
  - Frozen fixtures & contracts: `.contracts/fixtures/**`, `testdata/fixtures/**`
  - Secrets & env files: `.env*`, `**/.env*`
  - **Existing tests:** Modifying (`M`), deleting (`D`), or renaming (`R`) any existing test file is strictly forbidden. Adding (`A`) new test files inside `allowed_paths` is required.
- **YELLOW ZONE (Shared — Triggers Strict Master Review):**
  - `api/**`, `Makefile`, `go.work`, `**/go.mod`, `**/go.sum`, `app/pubspec.yaml`, `app/lib/core/theme/tokens.dart`, `app/lib/core/router/**`, `build/scripts/**`, `build/versions.json`.
  - Never hack around missing shared contracts or manifests — escalate with `STATUS: NEEDS_ARCH_CHANGE`.
- **GREEN ZONE (Allowed):**
  - Paths explicitly listed in the task's `allowed_paths`, within Diff Guard limits.

## 5. Mandatory TDD v3.5 Engineering Rules (Section 11)

1. **Core/UI isolation:** Xray and Go `engine` are NEVER invoked from the Flutter UI process; all interaction goes strictly over length-prefixed Protobuf IPC (Windows pure-Dart overlapped pipe).
2. **UI tokens & contrast:** No hardcoded colors, spacing, or strings outside `tokens.dart`, ARB (`app_ru.arb`), and `reasons.ru.json`; all text/surface pairs pass WCAG (`>= 4.5:1` normal, `>= 3.0:1` large/icon); all data flows through `EngineClient`.
3. **Protobuf sync & IPC limits:** Never transmit `rawJson` or plaintext secrets over IPC; enforce 256 KiB max frame size; every `api/engine.proto` edit runs `make gen` cleanly; print Protobuf logs with `protojson`.
4. **Strict `libXray v26.11.9` API:** Use only the 12 documented methods (`getFreePorts`, `decodeSubscriptionText`, `convertShareLinksToXrayJson`, `convertXrayJsonToShareLinks`, `generateAgeKeyPair`, `countGeoData`, `pingBatch`, `testXray`, `runXray`, `stopXray`, `xrayVersion`, `getXrayState`). Never call non-existent methods (`metrics`, `SetTunFd`, `queryStats`).
5. **Lifecycle-lock & trimmed `testXray`:** Never call `testXray` or `pingBatch` while `runXray` is active; run `testXray` ONLY on a trimmed config copy with `tun`, `api`, `metrics` **and routing rules referencing them** removed, while validating link integrity on the full config.
6. **Non-destructive patcher & TUN schema:** Clone arbitrary JSON trees, preserve `outbounds` order and tags; keep `tun.settings.dns` and `tun.settings.gateway` as **sibling** fields (`dns` IP inside `gateway` subnet); sanitize `dns` before `-set-dns=false` (else set `requireSystemDnsFallback=true` → `-set-dns=true`).
7. **Phase 2 via `probe`-inbound:** Both 64/16 KiB verification download and GET `locationUrl` MUST route through the local Xray `probe`-inbound.
8. **Ephemeral ports & Windows Job Object:** Allocate all local ports via `getFreePorts` with `excludePorts` (never `10808`/`10809`); always attach spawned `xray.exe` and `winws.exe` to a Windows Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` and handle `SERVICE_CONTROL_PRESHUTDOWN`.
9. **Balancer override & SQLite single source:** Hold `OverrideBalancerTarget` against `burstObservatory` drift and **clear** it (empty target) on quarantine expiry or `NetChanged`. SQLite in `engine/store` is the single source of truth for session, favorites, and caches. *(Android `:vpn` `setDNS→runXray→stopXray→resetDNS` applies in the deferred Android phase.)*
10. **Zero-trust daemon:** Validate every Protobuf request from UI; UI NEVER sends raw CLI arguments or arbitrary executable paths; Zapret strategies are selected strictly by manifest `id`; `ExportDiagnostics` is written exclusively by the daemon with mandatory secret masking; Named Pipe uses ACL `INTERACTIVE` (`S-1-5-4`)/`Users` + peer owner/session check.
11. **Strict HWID & Remnawave HTTP 404:** `X-HWID` MUST match `/^[a-zA-Z0-9=-]{10,64}$/`; on HTTP 404 the parser MUST inspect `x-hwid-*` headers before returning `SUB_FETCH_FAIL` (`HWID_LIMIT` / `SUB_STUB` → `Attention`).
12. **Flowseal Zapret hygiene:** Write dynamic exclusions only to `lists/ipset-exclude-user.txt`, `lists/list-exclude-user.txt`, and `lists/list-general-user.txt`, leaving base Flowseal files untouched; never bundle `winws.exe`/WinDivert in the main installer. *(Android 14–16 `specialUse` & 16 KiB ELF checks apply in the deferred Android phase.)*
13. **Small PR discipline & UI goldens:** Keep diffs cohesive and minimal; UI screen tasks include golden tests covering at least `Idle`, `Connected`, `Degraded`, and `Attention`.

## 6. Postmortem v1 Anti-Patterns (Strictly Prohibited)

1. **No `DELETE + INSERT` on servers table:** Never wipe `servers` rows before re-inserting on subscription refresh (triggers `ON DELETE CASCADE` and destroys `favorite`, `last_good_cache`, `geo_cache`). Always use deterministic `entryId` + transactional `INSERT ... ON CONFLICT(entry_id) DO UPDATE` with targeted deletion only for genuinely removed entries.
2. **No unused / dead codegen:** Every generated artifact (`api/gen/go/**`, `api/gen/dart/**`, `api/gen/l10n/reasons.ru.json`) MUST be imported and exercised in production runtime code (`engine/`, `daemon-windows/`, `app/lib/data/engine_client/`). Do not hand-write parallel DTOs or hardcode reason text.
3. **No fake skip-to-green gates:** Verification scripts in `build/scripts/` MUST exit non-zero when target files are missing, empty, or failing — never return exit code `0` with a "skipped" message.
4. **No `<24h` false expiry bug:** Always compute expiry from the HTTP `Date` header (ignoring skewed device clocks). When `0 < expire - server_now < 86400`, `is_expired` MUST be `false`; UI MUST check `is_expired`, NEVER `days_remaining <= 0`.
5. **No corrupted RPC envelopes or silent event drops:** Error responses MUST echo the caller's exact `request_id` (never `"error"` or `""`); event buffer overflow MUST expose a `seq` gap (`EventGap`) so clients call `GetSnapshot`.

## 7. Mandatory Operational Rules

1. **Never touch `.pipeline/`:** Do not read, create, or edit state/control/report files inside `.pipeline/`.
2. **Never run `git commit`, `git push`, `git reset`, or switch branches:** The orchestrator owns all Git operations.
3. **No placeholders or shortcuts:** Never leave `TODO`, `FIXME`, `NotImplementedError`, empty stubs, or `// ... existing code`.
