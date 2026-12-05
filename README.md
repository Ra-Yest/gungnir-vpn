# Gungnir VPN (Windows v1.0)

Шпаргалка команд на Windows (PowerShell, из `D:\gungnir-vpn`). Архитектура: `AGENTS.md`, UI: `app/DESIGN.md`.

## `daemon-windows`
```powershell
go -C daemon-windows build -o ..\build\gungnir-daemon.exe .\cmd\gungnir-daemon
.\build\gungnir-daemon.exe --self-test
.\build\gungnir-daemon.exe --console --xray-bin .\bin\xray.exe   # от имени администратора
```

## Flutter UI
```powershell
Push-Location app; flutter run -d windows; Pop-Location                                  # реальный pipe
Push-Location app; flutter run -d windows --dart-define=GUNGNIR_USE_SIM=true; Pop-Location # встроенный симулятор
```

## `engine-sim` + `vpnctl`
```powershell
go -C engine-sim run .\cmd\engine-sim --scenario happy-path   # терминал 1
go -C engine-sim run .\cmd\vpnctl status --json               # терминал 2
go -C engine-sim run .\cmd\vpnctl connect
```

## Установщик (Inno Setup 6)
```powershell
Push-Location app; flutter build windows --release; Pop-Location
go -C daemon-windows build -o ..\build\gungnir-daemon.exe .\cmd\gungnir-daemon
python build/installer/stage_payload.py
iscc build/installer/gungnir-vpn.iss
```

## Тесты и гейты
```powershell
python build/scripts/check_gen.py; python build/scripts/check_secrets.py; python build/scripts/check_wcag.py
python -m unittest discover -s build/scripts/tests -v
python -m unittest build/installer/test_installer.py api/tools/test_gen_reasons.py -v
python build/scripts/gate_go.py; python build/scripts/gate_flutter.py
```
