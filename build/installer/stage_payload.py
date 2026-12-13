#!/usr/bin/env python3
"""Windows v1.0 installer validation and payload staging helpers (ADR-007)."""

from __future__ import annotations

import argparse
import re
import shutil
import sys
from pathlib import Path

FORBIDDEN_PAYLOAD_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(r"(^|[\\/])winws\.exe$", re.IGNORECASE),
    re.compile(r"(^|[\\/])windivert[^\\/]*\.(?:dll|sys)$", re.IGNORECASE),
)

REQUIRED_SERVICE_NAME = "GungnirVPNDaemon"


def _resolve_iss_defines(text: str) -> tuple[dict[str, str], str]:
    """Expand Inno Setup #define directives in non-comment lines."""
    defines: dict[str, str] = {}
    out_lines: list[str] = []
    define_re = re.compile(r'^\s*#define\s+([A-Za-z0-9_]+)\s+"([^"]*)"\s*$')

    for raw_line in text.splitlines():
        stripped = raw_line.strip()
        if stripped.startswith(";"):
            continue
        match = define_re.match(raw_line)
        if match:
            defines[match.group(1)] = match.group(2)
        expanded = raw_line
        for key, val in defines.items():
            expanded = expanded.replace(f"{{#{key}}}", val)
        out_lines.append(expanded)

    return defines, "\n".join(out_lines)


def _split_sections(expanded_text: str) -> dict[str, list[str]]:
    sections: dict[str, list[str]] = {}
    current = ""
    section_re = re.compile(r"^\s*\[([A-Za-z0-9_]+)\]\s*$")
    for line in expanded_text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith(";") or stripped.startswith("#"):
            continue
        m = section_re.match(stripped)
        if m:
            current = m.group(1).lower()
            sections.setdefault(current, [])
            continue
        if current:
            sections[current].append(stripped)
    return sections


def _parse_kv_entry(line: str) -> dict[str, str]:
    fields: dict[str, str] = {}
    for part in line.split(";"):
        if ":" not in part:
            continue
        key, val = part.split(":", 1)
        fields[key.strip().lower()] = val.strip().strip('"')
    return fields


def validate_installer_script(iss_path: Path) -> list[str]:
    """Validate Windows v1.0 Inno Setup invariants and return any violations."""
    if not iss_path.is_file():
        return [f"installer script not found: {iss_path}"]
    text = iss_path.read_text(encoding="utf-8")
    if not text.strip():
        return [f"installer script is empty: {iss_path}"]

    _, expanded = _resolve_iss_defines(text)
    sections = _split_sections(expanded)
    errors: list[str] = []

    setup_lines = sections.get("setup", [])
    setup_kv: dict[str, str] = {}
    for line in setup_lines:
        if "=" in line:
            k, v = line.split("=", 1)
            setup_kv[k.strip().lower()] = v.strip()

    default_dir = setup_kv.get("defaultdirname", "")
    if not any(tok in default_dir.lower() for tok in ("{autopf}", "{commonpf}", "{pf}", "%programfiles%")):
        errors.append(f"DefaultDirName must target %ProgramFiles% ({{autopf}}/{{commonpf}}), got {default_dir!r}")

    if setup_kv.get("privilegesrequired", "").lower() != "admin":
        errors.append("PrivilegesRequired=admin is required for single UAC elevation at install")

    if "x64compatible" not in setup_kv.get("architecturesinstallin64bitmode", "").lower():
        errors.append("ArchitecturesInstallIn64BitMode must enable 64-bit %ProgramFiles% placement")

    # Inspect [Files] entries.
    files_entries = [_parse_kv_entry(line) for line in sections.get("files", [])]
    xray_destdir: str | None = None
    wintun_destdir: str | None = None
    has_daemon = False

    for entry in files_entries:
        src = entry.get("source", "")
        dst = entry.get("destdir", "")
        src_norm = src.replace("/", "\\").lower()
        dst_norm = dst.replace("/", "\\").lower()

        if "winws.exe" in src_norm or "windivert" in src_norm:
            errors.append(f"forbidden DPI bypass binary in [Files] Source: {src!r}")
        if src_norm.endswith("\\xray.exe") or src_norm == "xray.exe":
            xray_destdir = dst_norm
        if src_norm.endswith("\\wintun.dll") or src_norm == "wintun.dll":
            wintun_destdir = dst_norm
        if "gungnir-daemon.exe" in src_norm:
            has_daemon = True

    if not has_daemon:
        errors.append("[Files] must package gungnir-daemon.exe")
    if xray_destdir is None:
        errors.append("[Files] must package xray.exe")
    if wintun_destdir is None:
        errors.append("[Files] must package wintun.dll")
    if xray_destdir is not None and wintun_destdir is not None and xray_destdir != wintun_destdir:
        errors.append(f"wintun.dll DestDir ({wintun_destdir}) must match xray.exe DestDir ({xray_destdir})")

    # Inspect [Run] for service creation, SDDL start/stop permissions for standard users (IU/BU),
    # and unprivileged UI post-install launch (runasoriginaluser).
    run_entries = [_parse_kv_entry(line) for line in sections.get("run", [])]
    has_sc_create = False
    has_sc_sdset = False
    has_ui_launch = False
    for entry in run_entries:
        fn = entry.get("filename", "").lower()
        params = entry.get("parameters", "")
        params_lower = params.lower()
        flags_tokens = entry.get("flags", "").lower().split()
        if "sc.exe" in fn or "sc.exe" in params_lower:
            if "create" in params_lower and REQUIRED_SERVICE_NAME.lower() in params_lower:
                has_sc_create = True
            if "sdset" in params_lower and REQUIRED_SERVICE_NAME.lower() in params_lower:
                has_sc_sdset = True
            if (
                re.search(rf"(?:^|\s)config\s+{re.escape(REQUIRED_SERVICE_NAME.lower())}(?:\s|$)", params_lower)
                and "check" not in entry
            ):
                errors.append(
                    f"[Run] must not invoke unchecked sc.exe config for {REQUIRED_SERVICE_NAME}; "
                    "verify exit code in [Code]"
                )
            if (
                re.search(rf"(?:^|\s)start\s+{re.escape(REQUIRED_SERVICE_NAME.lower())}(?:\s|$)", params_lower)
                and "check" not in entry
            ):
                errors.append(
                    f"[Run] sc.exe start for {REQUIRED_SERVICE_NAME} must be gated by a Check function"
                )
        if "gungnir_vpn.exe" in fn:
            has_ui_launch = True
            if "runasoriginaluser" not in flags_tokens:
                errors.append("[Run] UI launch entry for gungnir_vpn.exe must include flag runasoriginaluser")

    if not has_ui_launch:
        errors.append("[Run] must include post-install UI launch entry for gungnir_vpn.exe with runasoriginaluser")

    run_text = "\n".join(sections.get("run", []))
    if not has_sc_create:
        errors.append(f"[Run] must register Windows service {REQUIRED_SERVICE_NAME}")
    if not has_sc_sdset:
        errors.append(f"[Run] must configure SDDL permissions via sc.exe sdset for {REQUIRED_SERVICE_NAME}")

    # Ensure existing UI and service are stopped cleanly BEFORE [Files] overwrites binaries during upgrades,
    # and verify daemon start + uninstall cleanup without killing unrelated processes.
    code_text = "\n".join(sections.get("code", [])).lower()
    has_prepare_stop = (
        "function preparetoinstall" in code_text
        and "stop" in code_text
        and REQUIRED_SERVICE_NAME.lower() in code_text
    )
    has_before_install_stop = (
        any("beforeinstall" in entry for entry in files_entries)
        and "stop" in code_text
        and REQUIRED_SERVICE_NAME.lower() in code_text
    )
    if not (has_prepare_stop or has_before_install_stop):
        errors.append(
            f"[Code] must stop existing {REQUIRED_SERVICE_NAME} before [Files] installation (e.g. PrepareToInstall)"
        )

    if "taskkill" in code_text or "taskkill" in run_text.lower():
        errors.append("[Code]/[Run] must not use blind taskkill; only path-verified UI processes may be closed")

    if "stoprunningui" not in code_text or "gungnirvpn.runner.exit.v1" not in code_text:
        errors.append(
            "[Code] must terminate tray-hidden UI via GungnirVPN.Runner.Exit.v1 / StopRunningUI before replacing files"
        )
    if "queryfullprocessimagenamew" not in code_text:
        errors.append(
            "[Code] must verify executable image path via QueryFullProcessImageNameW before signaling/closing UI"
        )
    if "1  stopped" not in code_text or "waitforfileunlock" not in code_text:
        errors.append(
            "[Code] must wait for service '1  STOPPED' state and file lock release before replacing binaries"
        )
    if "4  running" not in code_text or "verifyandensuredaemonrunning" not in code_text:
        errors.append(
            "[Code] must verify updated daemon reaches '4  RUNNING' state after installation"
        )
    if "configuredaemonservice" not in code_text or "configuredservicematchespath" not in code_text:
        errors.append(
            "[Code] must run and verify sc.exe config exit code and ImagePath (ConfigureDaemonService/ConfiguredServiceMatchesPath)"
        )
    if "queryservicestatusex" not in code_text or "isservicerunningexpectedbinary" not in code_text:
        errors.append(
            "[Code] must verify running service PID image path via QueryServiceStatusEx/IsServiceRunningExpectedBinary"
        )
    if "function getcustomsetupexitcode" not in code_text or "daemonverificationfailed" not in code_text:
        errors.append(
            "[Code] must implement GetCustomSetupExitCode returning non-zero when DaemonVerificationFailed"
        )
    if "curuninstallstepchanged" not in code_text or "usuninstall" not in code_text:
        errors.append(
            "[Code] must stop running UI and service during uninstall (CurUninstallStepChanged/usUninstall)"
        )

    sddl_match = re.search(r"D:P?\([^\"'\r\n]+\)", run_text)
    if not sddl_match:
        errors.append("[Run] missing SDDL DACL string in sc.exe sdset command")
    else:
        sddl = sddl_match.group(0)
        for ace_target in ("IU", "BU"):
            ace_re = re.compile(rf"\(A;;([^;]*);;;{ace_target}\)")
            ace = ace_re.search(sddl)
            if not ace:
                errors.append(f"service SDDL missing ACE for standard user group {ace_target}")
                continue
            rights = ace.group(1)
            if "RP" not in rights or "WP" not in rights:
                errors.append(f"service SDDL ACE for {ace_target} must grant RP (start) and WP (stop), got {rights!r}")
        for admin_target in ("SY", "BA"):
            if not re.search(rf"\(A;;GA;;;{admin_target}\)", sddl):
                errors.append(f"service SDDL must grant GA to {admin_target}")

    # Inspect [UninstallRun] for clean service stop + delete.
    uninstall_text = "\n".join(sections.get("uninstallrun", [])).lower()
    if f"stop {REQUIRED_SERVICE_NAME.lower()}" not in uninstall_text or f"delete {REQUIRED_SERVICE_NAME.lower()}" not in uninstall_text:
        errors.append(f"[UninstallRun] must stop and delete {REQUIRED_SERVICE_NAME}")

    return errors


def find_forbidden_binaries(root: Path) -> list[Path]:
    """Return any winws.exe or WinDivert files anywhere under root."""
    hits: list[Path] = []
    if not root.exists():
        return hits
    for item in sorted(root.rglob("*")):
        if not item.is_file():
            continue
        rel = item.relative_to(root).as_posix()
        for pat in FORBIDDEN_PAYLOAD_PATTERNS:
            if pat.search(rel):
                hits.append(item)
                break
    return hits


def verify_staged_payload(staged_dir: Path) -> list[str]:
    """Verify staged installer directory meets ADR-007 layout and exclusion rules."""
    errors: list[str] = []
    if not staged_dir.is_dir():
        return [f"staged directory missing: {staged_dir}"]

    forbidden = find_forbidden_binaries(staged_dir)
    for bad in forbidden:
        errors.append(f"forbidden DPI bypass binary present in payload: {bad.relative_to(staged_dir)}")

    required = [
        staged_dir / "gungnir_vpn.exe",
        staged_dir / "gungnir-daemon.exe",
        staged_dir / "bin" / "xray.exe",
        staged_dir / "bin" / "wintun.dll",
    ]
    for path in required:
        if not path.is_file() or path.stat().st_size == 0:
            errors.append(f"missing or empty required binary: {path.relative_to(staged_dir)}")
    return errors


def stage_installer_payload(
    app_build_dir: Path,
    daemon_exe: Path,
    xray_exe: Path,
    wintun_dll: Path,
    output_dir: Path,
) -> Path:
    """Copy verified binaries into output_dir, rejecting any winws.exe/WinDivert payloads."""
    if not app_build_dir.is_dir():
        raise FileNotFoundError(f"app build directory does not exist: {app_build_dir}")
    forbidden_src = find_forbidden_binaries(app_build_dir)
    if forbidden_src:
        raise ValueError(f"refusing to stage forbidden WinDivert/winws binary: {forbidden_src[0]}")

    for name, src in (("daemon", daemon_exe), ("xray.exe", xray_exe), ("wintun.dll", wintun_dll)):
        if not src.is_file() or src.stat().st_size == 0:
            raise FileNotFoundError(f"missing or empty {name}: {src}")
        for pat in FORBIDDEN_PAYLOAD_PATTERNS:
            if pat.search(src.name):
                raise ValueError(f"refusing to stage forbidden binary: {src.name}")

    if output_dir.exists():
        shutil.rmtree(output_dir)
    shutil.copytree(app_build_dir, output_dir)

    shutil.copy2(daemon_exe, output_dir / "gungnir-daemon.exe")
    bin_dir = output_dir / "bin"
    bin_dir.mkdir(parents=True, exist_ok=True)
    shutil.copy2(xray_exe, bin_dir / "xray.exe")
    shutil.copy2(wintun_dll, bin_dir / "wintun.dll")

    errs = verify_staged_payload(output_dir)
    if errs:
        raise ValueError("; ".join(errs))
    return output_dir


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate Gungnir VPN Inno Setup installer script.")
    parser.add_argument(
        "--iss",
        type=Path,
        default=Path(__file__).resolve().parent / "gungnir-vpn.iss",
        help="Path to gungnir-vpn.iss",
    )
    args = parser.parse_args(argv)
    errs = validate_installer_script(args.iss)
    if errs:
        for e in errs:
            print(f"ERROR: {e}", file=sys.stderr)
        return 1
    print(f"OK: validated installer script {args.iss}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
