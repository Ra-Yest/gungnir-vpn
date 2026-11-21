# Build Pipelines (`libXray v26.11.9`, Signing, Inno Setup Installer)

- `build/versions.json` — pinned upstream versions and build flags.
- `build/scripts/` — deterministic cross-platform Python scripts for codegen and quality gates.
- `build/libxray/` — scripts for building `xray.exe` (Windows) and 16 KiB-aligned Android AAR (`S-01` / `T-12a`).
- `build/signing/` — `ed25519` signing and `manifest.json` generation (`T-17`).
- `build/installer/` — Inno Setup (`.iss`) Windows installer script for `%ProgramFiles%\Gungnir VPN` (`T-17`).
