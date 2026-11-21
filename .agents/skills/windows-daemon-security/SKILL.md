---
name: windows-daemon-security
description: Enforces zero-trust Windows daemon security, LocalSystem service SDDL, overlapped pure-Dart named pipe, WFP/Wintun cleanup, and Flowseal Zapret v1.10.4 user-list isolation.
---

# Windows Daemon, Named Pipe & Zapret Security

Use this skill whenever touching `daemon-windows/`, `app/lib/data/engine_client/`, or `build/installer/`.

## Target & Security Model
- **Minimum OS:** Windows 10 1809+. Service name: `GungnirVpnDaemon` (`LocalSystem`, `%ProgramFiles%`).
- **Named Pipe:** `\\.\pipe\gungnir-vpn-engine` (JSON-RPC 2.0 line-delimited, max 256 KiB).
- **Pipe ACL & Session Check:** Create pipe with ACL for `LocalSystem` + `Authenticated Users` (or active console session SID), verify client PID (`GetNamedPipeClientProcessId`) belongs to an interactive session (`sessionId != 0`), and issue a session token on `hello`.
- **Overlapped Pure-Dart Client:** Windows concurrent `ReadFile`/`WriteFile` require `FILE_FLAG_OVERLAPPED` + `OVERLAPPED` in a background Dart isolate (`win32` / `dart_ipc`) — no C++ runner plugin.
- **Zero-Trust IPC:** Validate every incoming RPC message against `api/engine.schema.json`. UI NEVER sends raw CLI flags or arbitrary executable/output paths. `diagnostics.export` is created and masked exclusively by the daemon.
- **External URLs & Paths:** Allow only `https://` for Happ links (`sub-expire-button-link`, `Support-Url`, `Profile-Web-Page-Url`). Sanitize Windows `per-app-proxy-list` entries against path traversal.
- **Flowseal Zapret v1.10.4:** Never commit `winws.exe` or `WinDivert*` to git. Select strategies strictly by signed manifest `id`. Write generated exclusions/domains ONLY to `lists/ipset-exclude-user.txt`, `lists/list-exclude-user.txt`, and `lists/list-general-user.txt`. Support 3-mode RTMP-safe `GameFilter` (`1024-1934,1936-65535`) and 4-branch Discord cache cleanup.
- **AFK Test Safety:** Gate privileged tests (WFP, Wintun, SCM service install) behind `//go:build windows && integration` so `go test ./...` runs cleanly without UAC.
