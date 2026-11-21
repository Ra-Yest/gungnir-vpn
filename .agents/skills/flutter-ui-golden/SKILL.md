---
name: flutter-ui-golden
description: Guides Flutter UI development for Gungnir VPN using tokens.dart, WCAG contrast checks, ARB l10n, EngineClient/SimEngineClient isolation, and Windows vs Linux golden test rules.
---

# Flutter UI, Design Tokens & Visual Verification

Use this skill whenever touching `app/` or `engine-sim/scenarios/`.

## Core UI Rules
1. **Strict Isolation:** Never invoke Xray, Go, or FFI for VPN logic inside Flutter UI. Use `EngineClient` (`PipeEngineClient`, `AndroidEngineClient`, `SimEngineClient`).
2. **Tokens & Strings Only:** All colors, spacing (`4,8,12,16,24,32`), radii (`16`, `24`, circle), and durations (`150/250/400ms`, `easeOutCubic`) MUST come from `app/lib/core/theme/tokens.dart`. No `BoxShadow`. All copy from ARB (`ru`/`en`) with ICU `plural` and `FontFeature.tabularFigures()` for speed/ping.
3. **Honest Copy:** Show `VPN включён` in v1 (never `Защищено` without Kill-switch L1), label exit country/IP as geolocation-based, support Streamer Mode masking (`95.•••.•••.•••`), never expose raw `outbound`/`TUN`/`epoch` on primary screens.
4. **Home Above the Fold:** Keep strictly 5 elements above the fold on mobile (`640-700 dp`): profile chip, `ConnectOrb`, `StatusHeader`, `NodeChip`, single-line VPN speed.
5. **Performance & A11y:** Wrap `ConnectOrb` and sparkline in `RepaintBoundary`; pause `ConnectOrb` breathing after 10s and when lifecycle != resumed; request `speed.sparkline` only while `SpeedTile` is visible; 48x48 dp hit targets, `Semantics` (`liveRegion`, `customActions`), `reduceMotion`, scale 1.0 and 1.3.
6. **Testing & Goldens:** Run `python build/scripts/check_wcag.py` and `python build/scripts/gate_flutter.py`. Tag pixel-sensitive golden screenshot tests `golden-linux` (verified on Linux CI with `app/test/fonts/`). Always add new test files (`*_test.dart`) rather than modifying existing ones.
