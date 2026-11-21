---
name: android-16kb-vpn
description: Guides Android 9+ (minSdk 28) :vpn process architecture, Android 14-16 specialUse FGS, gomobile 3-function boundary, adaptive memory limit, and 16 KiB ELF alignment checks.
---

# Android `:vpn` Service, `gomobile` & 16 KiB Page Alignment

Use this skill whenever touching `android/` or `build/libxray/`.

## Hard Platform Constraints
- **Application ID & SDK:** `app.gungnir.vpn`, `minSdk = 28` (Android 9+), `LIBXRAY_ANDROID_API=28`, AGP `>= 8.5.1`, NDK `>= r28` (local NDK r29).
- **Android 14–16 FGS (`specialUse`):** NEVER use `foregroundServiceType="systemExempted"`. Declare `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_SPECIAL_USE`, set `android:permission="android.permission.BIND_VPN_SERVICE"` and `android:foregroundServiceType="specialUse"`, include `<property android:name="android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE" android:value="vpn" />`, and pass `ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE` in `startForeground()` within 5s on API >= 34 inside `try/catch`.
- **16 KiB ELF Alignment:** Compile Go AAR with `CGO_LDFLAGS="-O2 -s -w -Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"`. Verify EVERY `.so` inside both the AAR and final `arm64-v8a` APK (`python build/scripts/check_elf16k.py`) has `LOAD` alignment `0x4000` or `0x10000`.
- **Process Isolation & Autonomy:** Run `VpnService` + Go `engine` in `:vpn` process (single Go runtime in one AAR). Quick Settings tile, notification, and Always-on VPN start `:vpn` autonomously without Flutter UI (`onStartCommand(null)` restores last session from `EncryptedSharedPreferences`).
- **3-Function `gomobile` Boundary:** Export ONLY `Call(json string) string`, `SetListener(EventListener)`, `Shutdown()`. Dispatch Go callbacks onto the Kotlin main `Handler`/`Looper`. Bridge Flutter UI <-> `:vpn` via bound `Service` + `Messenger`/AIDL.
- **Lifecycle & Memory:** Strict order `setDNS -> runXray -> stopXray -> resetDNS`; pass TUN fd via `env` (`xray.tun.fd`); route IPv6 `fd00::/64` + `::/0`; protect sockets + `addDisallowedApplication("app.gungnir.vpn")`; set `GOMAXPROCS` (`2-4`) and adaptive `debug.SetMemoryLimit` (`96 MiB`, raised to `150 MiB` on `xhttp` or `no-limit-xhttp-enabled`). Pause speed updates in notification on `SCREEN_OFF`.
