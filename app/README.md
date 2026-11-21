# Flutter Application (`Gungnir VPN`)

- Presentation-only UI layer for Windows 10 1809+ and Android 9+ (`app.gungnir.vpn`).
- Strictly isolated from Xray and Go `engine`: communicates only through `EngineClient` (`PipeEngineClient` pure-Dart overlapped pipe on Windows, `AndroidEngineClient` bound service on Android, `SimEngineClient` for tests).
- Design tokens live in `lib/core/theme/tokens.dart`, localizations in ARB (`ru`/`en`), deterministic CI golden fonts in `test/fonts/`.
- Scaffolded and implemented starting from task `T-07a`.
