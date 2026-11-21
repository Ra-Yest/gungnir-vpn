"""Verify Android 15+ 16 KiB ELF LOAD segment alignment across all .so libraries in AAR/APK."""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
ALLOWED_ALIGNS = {"0x4000", "0x10000"}
LOAD_RE = re.compile(r"^\s*LOAD\s+.*?(0x[0-9a-fA-F]+)\s*$")


def find_llvm_readelf() -> str | None:
    direct = shutil.which("llvm-readelf")
    if direct:
        return direct
    candidates: list[Path] = []
    ndk_home = os.environ.get("ANDROID_NDK_HOME")
    if ndk_home:
        candidates.append(Path(ndk_home))
    android_home = os.environ.get("ANDROID_HOME") or os.environ.get("ANDROID_SDK_ROOT")
    if android_home:
        ndk_root = Path(android_home) / "ndk"
        if ndk_root.is_dir():
            candidates.extend(sorted(ndk_root.iterdir(), reverse=True))
    for ndk_dir in candidates:
        for found in ndk_dir.rglob("llvm-readelf*"):
            if found.is_file() and found.name in ("llvm-readelf", "llvm-readelf.exe"):
                return str(found)
    return None


def check_so_file(readelf: str, so_path: Path, label: str) -> list[str]:
    proc = subprocess.run(
        [readelf, "-l", str(so_path)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        stdin=subprocess.DEVNULL,
    )
    if proc.returncode != 0:
        return [f"{label}: llvm-readelf failed ({proc.stderr.strip()})"]

    errors: list[str] = []
    load_count = 0
    for line in proc.stdout.splitlines():
        match = LOAD_RE.match(line)
        if not match:
            continue
        load_count += 1
        align = match.group(1).lower()
        if align not in ALLOWED_ALIGNS:
            errors.append(f"{label}: LOAD segment has Align={align} (expected 0x4000 or 0x10000)")
    if load_count == 0:
        errors.append(f"{label}: no LOAD segments found")
    return errors


def discover_archives(args: list[str]) -> list[Path]:
    if args:
        return [Path(a).resolve() for a in args]
    found: list[Path] = []
    for search_root in (REPO_ROOT / "dist", REPO_ROOT / "android", REPO_ROOT / "app" / "build"):
        if not search_root.exists():
            continue
        for ext in ("*.aar", "*.apk"):
            found.extend(sorted(search_root.rglob(ext)))
    return found


def main() -> int:
    archives = discover_archives(sys.argv[1:])
    if not archives:
        print("[OK] No Android .aar/.apk archives built yet (skipping 16 KiB ELF check).")
        return 0

    readelf = find_llvm_readelf()
    if not readelf:
        print("[FAIL] llvm-readelf not found in PATH or ANDROID_NDK_HOME.", file=sys.stderr)
        return 1

    violations: list[str] = []
    checked_sos = 0

    with tempfile.TemporaryDirectory(prefix="elf16k_") as tmp_dir_str:
        tmp_dir = Path(tmp_dir_str)
        for archive in archives:
            with zipfile.ZipFile(archive, "r") as zf:
                for name in zf.namelist():
                    if not name.endswith(".so"):
                        continue
                    if "/armeabi-v7a/" in name or "/x86/" in name:
                        continue
                    extracted = tmp_dir / Path(name).name
                    extracted.write_bytes(zf.read(name))
                    checked_sos += 1
                    violations.extend(check_so_file(readelf, extracted, f"{archive.name}:{name}"))

    if violations:
        print(f"[FAIL] 16 KiB ELF alignment violations ({len(violations)}):", file=sys.stderr)
        for item in violations:
            print(f"  - {item}", file=sys.stderr)
        return 1

    print(f"[OK] Verified 16 KiB ELF alignment across {checked_sos} native library(ies) in {len(archives)} archive(s).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
