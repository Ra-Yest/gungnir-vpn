#!/usr/bin/env python3
"""Flutter verification gate running flutter analyze and flutter test in app/."""

from __future__ import annotations

import argparse
import shutil
import subprocess
import sys
from pathlib import Path


def run_gate_flutter(root: Path, flutter_bin: str | None = None) -> int:
    """Verify app/pubspec.yaml exists and run flutter analyze + flutter test."""
    app_dir = root / "app"
    pubspec = app_dir / "pubspec.yaml"
    if not app_dir.is_dir():
        print(f"ERROR: Flutter app directory missing: {app_dir}", file=sys.stderr)
        return 1
    if not pubspec.is_file() or pubspec.stat().st_size == 0:
        print(f"ERROR: missing or empty pubspec.yaml: {pubspec}", file=sys.stderr)
        return 1

    flutter_exe = flutter_bin or shutil.which("flutter")
    if not flutter_exe:
        print("ERROR: 'flutter' executable not found on PATH.", file=sys.stderr)
        return 1

    for subcmd in ("analyze", "test"):
        cmd = [flutter_exe, subcmd]
        proc = subprocess.run(cmd, cwd=app_dir, check=False)
        if proc.returncode != 0:
            print(
                f"ERROR: flutter {subcmd} failed with exit code {proc.returncode}",
                file=sys.stderr,
            )
            return proc.returncode

    print(f"OK: flutter analyze and flutter test passed in {app_dir}.")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Run flutter analyze and flutter test inside app/.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    args = parser.parse_args(argv)
    return run_gate_flutter(args.root.resolve())


if __name__ == "__main__":
    sys.exit(main())
