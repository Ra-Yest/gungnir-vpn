---
name: build-gungnir
description: >-
  Пайплайн сборки, кодогенерации, упаковки и проверки Gungnir VPN (Windows).
  Использовать при сборке gungnir-daemon, Flutter Windows UI, симулятора
  engine-sim / vpnctl, установщика Inno Setup, кодогенерации api/ (proto и
  reasons), релизной сборке, бампе версии или прогоне проверочных гейтов.
---

# Сборка и проверка Gungnir VPN (Windows)

Компактный справочник проверенных команд сборки и гейтов. Все команды запускаются из корня репозитория `D:\gungnir-vpn` в **Windows PowerShell** (разделитель `;`, не `&&`).

## 1. Окружение и зависимости

- **Корень репозитория:** `D:\gungnir-vpn` (`go.work` объединяет модули `api`, `engine`, `engine-sim`, `daemon-windows`).
- **Инструменты:**
  - **Go** (с поддержкой `-race` для `gate_go.py`).
  - **Python 3** (`python` в `PATH`, только stdlib — внешние pip-пакеты не требуются).
  - **Flutter SDK** (`flutter` в `PATH`, Windows desktop toolchain).
  - **Inno Setup 6** (`iscc` в `PATH`) — только для сборки установщика.
  - **`protoc`, `protoc-gen-go`, `protoc-gen-dart`** — только при правках `api/engine.proto` (`gen_proto.py` также автоматически дописывает в `PATH` каталоги `%USERPROFILE%\go\bin`, `%LOCALAPPDATA%\Pub\Cache\bin` и WinGet `Google.Protobuf_*\bin`).
- **Целевые версии внешних ядер (`build/versions.json`):** `libXray` / `xrayCore` `v26.11.9` (`apiVersion: 3`), `zapret` `v1.10.4` (`bundledInInstaller: false`).

## 2. Матрица: что поменялось → что пересобрать и проверить

| Что изменилось | Что пересобрать / запустить | Обязательные гейты |
| :--- | :--- | :--- |
| `api/engine.proto` | `gen_proto.py` | `check_gen.py`, `gate_go.py`, `gate_flutter.py` |
| `api/reasons.yaml` | `gen_reasons.py` | `check_gen.py`, `test_gen_reasons.py`, `gate_flutter.py` |
| `engine/`, `daemon-windows/` | `go -C daemon-windows build ...` + `--self-test` | `gate_go.py`, `check_secrets.py` |
| `engine-sim/` | `go -C engine-sim run ...` (или `build`) | `gate_go.py` |
| `app/` (Flutter UI / `tokens.dart` / l10n) | `flutter run -d windows` / `flutter build windows --release` | `check_wcag.py`, `gate_flutter.py`, `check_secrets.py` |
| `build/installer/` | `stage_payload.py` + `iscc build/installer/gungnir-vpn.iss` | `test_installer.py`, `check_secrets.py` |
| `build/scripts/` | — | `unittest discover -s build/scripts/tests -v` |
| Релиз / бамп версии | Полный пайплайн установщика (раздел 3.5) | Все гейты (раздел 4) |

## 3. Команды сборки по целям

### 3.1 Кодогенерация `api/`

```powershell
python api/tools/gen_proto.py      # api/engine.proto -> api/gen/go/ и api/gen/dart/
python api/tools/gen_reasons.py    # api/reasons.yaml -> api/gen/l10n/reasons.ru.json и api/gen/dart/assets/reasons.ru.json
```

### 3.2 `daemon-windows` (`gungnir-daemon.exe`)

```powershell
go -C daemon-windows build -o ..\build\gungnir-daemon.exe .\cmd\gungnir-daemon
.\build\gungnir-daemon.exe --version
.\build\gungnir-daemon.exe --self-test
.\build\gungnir-daemon.exe --self-test --xray-bin .\bin\xray.exe
# Foreground-режим (от имени администратора для TUN/Wintun):
.\build\gungnir-daemon.exe --console --xray-bin .\bin\xray.exe
```

Дополнительные флаги `gungnir-daemon.exe`: `--pipe`, `--data-dir`.

### 3.3 `engine-sim` + `vpnctl`

```powershell
# Терминал 1 — симулятор Named Pipe (флаги: --pipe, --scenario, --step-scale, --auto-replay):
go -C engine-sim run .\cmd\engine-sim --scenario happy-path

# Терминал 2 — CLI-клиент:
go -C engine-sim run .\cmd\vpnctl status --json
go -C engine-sim run .\cmd\vpnctl connect
```

Сборка отдельных бинарников (при необходимости):
```powershell
go -C engine-sim build -o ..\build\engine-sim.exe .\cmd\engine-sim
go -C engine-sim build -o ..\build\vpnctl.exe .\cmd\vpnctl
```

### 3.4 Flutter Windows UI (`app/`)

```powershell
# Debug с реальным Named Pipe демона:
Push-Location app; flutter run -d windows; Pop-Location

# Debug со встроенным симулятором (без демона):
Push-Location app; flutter run -d windows --dart-define=GUNGNIR_USE_SIM=true; Pop-Location

# Release-сборка (вывод: app\build\windows\x64\runner\Release\):
Push-Location app; flutter build windows --release; Pop-Location
```

### 3.5 Полная сборка установщика (Inno Setup 6)

1. Собрать Flutter UI в release и демон:
```powershell
Push-Location app; flutter build windows --release; Pop-Location
go -C daemon-windows build -o ..\build\gungnir-daemon.exe .\cmd\gungnir-daemon
```

2. Подготовить staging-каталог `build\installer\dist\staging\` и провалидировать `.iss`:
   - `python build/installer/stage_payload.py` (CLI) валидирует `build/installer/gungnir-vpn.iss`.
   - Для наполнения `build\installer\dist\staging\` требуются `gungnir-daemon.exe`, `bin\xray.exe` и `bin\wintun.dll` (можно вызвать `stage_installer_payload(...)` из `build/installer/stage_payload.py`):
```powershell
python -c "from pathlib import Path; from build.installer.stage_payload import stage_installer_payload; stage_installer_payload(Path('app/build/windows/x64/runner/Release'), Path('build/gungnir-daemon.exe'), Path('bin/xray.exe'), Path('bin/wintun.dll'), Path('build/installer/dist/staging'))"
python build/installer/stage_payload.py
```

3. Скомпилировать установщик:
```powershell
iscc build/installer/gungnir-vpn.iss
```

- **Итоговый артефакт:** `build\installer\dist\GungnirVPN-Setup-<MyAppVersion>.exe` (например, `build\installer\dist\GungnirVPN-Setup-1.0.0.exe`).
- **Инвариант ADR-007:** `winws.exe` и `WinDivert*.{dll,sys}` строго запрещены в установщике (исключаются `.iss` и проверяются `stage_payload.py`).

## 4. Обязательные гейты после сборки

При наличии `make` полный прогон всех проверок: `make check`. Без `make` (PowerShell):

```powershell
# Статические гейты (codegen drift, секреты, контраст WCAG):
python build/scripts/check_gen.py
python build/scripts/check_secrets.py
python build/scripts/check_wcag.py

# Python unittest для скриптов, установщика и генератора reasons:
python -m unittest discover -s build/scripts/tests -v
python -m unittest build/installer/test_installer.py api/tools/test_gen_reasons.py -v

# Go (go vet + go test -race по api, engine, engine-sim, daemon-windows):
python build/scripts/gate_go.py

# Flutter (flutter analyze + flutter test в app/):
python build/scripts/gate_flutter.py
```

## 5. Чек-лист бампа версии

При изменении версии обновить **все 5 мест** синхронно:

1. `app/pubspec.yaml` — `version: X.Y.Z+N`
2. `build/installer/gungnir-vpn.iss` — `#define MyAppVersion "X.Y.Z"`
3. `daemon-windows/cmd/gungnir-daemon/main.go` — `const daemonVersion = "X.Y.Z"`
4. `engine/update/checker.go` — `defaultCurrentVersion = "X.Y.Z"`
5. `engine-sim/simulator.go` — `simEngineVersion = "X.Y.Z-sim"`

## 6. Частые грабли и решения

- **Блокировка `gungnir-daemon.exe` при пересборке или замене бинарника:** запущенная Windows-служба `GungnirVPNDaemon` держит дескриптор файла.
  - Решение: остановить службу перед заменой (`sc.exe stop GungnirVPNDaemon`) или завершить foreground-процесс `gungnir-daemon.exe`. (Сам установщик останавливает службу автоматически в `PrepareToInstall`.)
- **Ошибка `--self-test` или стейджинга из-за отсутствия `bin/xray.exe` / `bin/wintun.dll`:** бинарники ядра и Wintun не коммитятся в git (`.gitignore`).
  - Решение: положить `xray.exe` (`v26.11.9`) и `wintun.dll` рядом в `bin\` (или передать путь через `--xray-bin`); в установщике оба файла обязаны лежать в одном каталоге `{app}\bin`.
- **Падение `stage_payload.py` / `test_installer.py` на `winws.exe` или `WinDivert*`:** запрещено включать DPI-bypass бинарники в сборку/установщик.
  - Решение: удалить `winws.exe` и `WinDivert*` из `app/build/` и `build/installer/dist/staging/`.
- **Падение `check_gen.py` (дрейф `api/gen/`):** `api/engine.proto` или `api/reasons.yaml` правились без перегенерации.
  - Решение: запустить `python api/tools/gen_proto.py` и `python api/tools/gen_reasons.py`, затем повторно `python build/scripts/check_gen.py`.
- **`protoc` / `protoc-gen-go` / `protoc-gen-dart` не найдены:** убедиться, что плагины установлены и доступны в `PATH` (или в `%USERPROFILE%\go\bin` и `%LOCALAPPDATA%\Pub\Cache\bin`).
- **Ошибка синтаксиса `&&` в Windows PowerShell 5.1:** использовать `;` (и при необходимости проверять `$LASTEXITCODE`).
