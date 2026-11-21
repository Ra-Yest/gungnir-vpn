# Android Layer (`app.gungnir.vpn`)

- Target platform: **Android 9+ (`minSdk = 28`, `LIBXRAY_ANDROID_API=28`)**, AGP `8.5.1+`, NDK `r28+` (local NDK r29).
- Process `:vpn` hosts `VpnService` (`foregroundServiceType="specialUse"`, `PROPERTY_SPECIAL_USE_FGS_SUBTYPE="vpn"`) and the single Go `gomobile` AAR (`engine` + `libXray v26.11.9`).
- `gomobile` boundary exports strictly 3 functions: `Call(json string) string`, `SetListener(EventListener)`, `Shutdown()`.
- Implemented across tasks `T-12a`, `T-12b`, `T-12c`, and `T-13`.
