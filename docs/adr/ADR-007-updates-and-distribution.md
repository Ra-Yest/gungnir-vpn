# ADR-007: Обновления, подпись и дистрибуция

- **Статус:** Approved (TDD v3.4 + Delta)
- **Источники:** [TDD-v3.4.md](../specs/TDD-v3.4.md) §3 ADR-007 · [TDD-v3.4-delta.md](../specs/TDD-v3.4-delta.md)

## Решение
1. **Защищённый манифест (`manifest.json`):** версии компонентов (UI, `GungnirVpnDaemon`, `xray.exe`+`wintun.dll`, геоданные, Flowseal Zapret `v1.10.4+`, `thresholds.json`), SHA-256 всех артефактов, минимальная совместимая версия протокола, монотонный `sequence` (защита от downgrade), `expiresAt` и подпись **ed25519** с резервным публичным ключом.
2. **Атомарная установка и откат:** скачивание во временный каталог → проверка SHA-256, `sequence`, `expiresAt`, ed25519 → атомарная подмена (с сохранением `lists/*-user.txt` для Zapret) → самотест → автооткат при провале.
3. **Windows (Inno Setup, Windows 10 1809+):** установщик ставит бинарники в `%ProgramFiles%\Gungnir VPN`, регистрирует `GungnirVpnDaemon`, настраивает SDDL-права запуска/остановки для обычного пользователя (однократный UAC), кладёт `wintun.dll` рядом с `xray.exe`, подписывается Authenticode.
4. **Zapret как необязательный компонент:** основной дистрибутив **не содержит** `winws.exe` и `WinDivert*` (антивирусные ложные срабатывания). Скачивается по явному согласию с changelog, SHA-256, снятием `Zone.Identifier` и сохранением предыдущей версии для отката.
5. **Android (`app.gungnir.vpn`, `minSdk = 28`):** раздельные APK по ABI (`arm64-v8a` основной, `x86_64` для эмуляторов), 16 КБ выравнивание ELF (NDK r28+, AGP 8.5.1+, `LIBXRAY_ANDROID_API=28`, `CGO_LDFLAGS`), проверяемое `llvm-readelf -l` по **всем** `.so` в AAR и APK. Дистрибуция v1 — APK через GitHub Releases.
6. **Геоданные:** менеджер подключается только при наличии ссылок `geosite:`/`geoip:` в боевых фикстурах (итог `S-01`).
