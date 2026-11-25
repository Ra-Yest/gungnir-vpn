#!/usr/bin/env python3
"""Go workspace verification gate across all gungnir-vpn Go modules."""

from __future__ import annotations

import argparse
import shutil
import subprocess
import sys
from pathlib import Path

WORKSPACE_MODULES: tuple[str, ...] = (
    "api",
    "engine",
    "engine-sim",
    "daemon-windows",
)


def run_gate_go(root: Path, go_bin: str | None = None) -> int:
    """Validate go.work and module go.mod files, then run go vet and go test -race per module."""
    go_work = root / "go.work"
    if not go_work.is_file() or go_work.stat().st_size == 0:
        print(f"ERROR: missing or empty go.work at {go_work}", file=sys.stderr)
        return 1

    for module in WORKSPACE_MODULES:
        go_mod = root / module / "go.mod"
        if not go_mod.is_file() or go_mod.stat().st_size == 0:
            print(f"ERROR: missing or empty go.mod for module '{module}': {go_mod}", file=sys.stderr)
            return 1

    go_exe = go_bin or shutil.which("go")
    if not go_exe:
        print("ERROR: 'go' executable not found on PATH.", file=sys.stderr)
        return 1

    for module in WORKSPACE_MODULES:
        pattern = f"./{module}/..."
        for cmd in ([go_exe, "vet", pattern], [go_exe, "test", "-race", pattern]):
            proc = subprocess.run(cmd, cwd=root, check=False)
            if proc.returncode != 0:
                print(
                    f"ERROR: command failed ({proc.returncode}): {' '.join(cmd)}",
                    file=sys.stderr,
                )
                return proc.returncode

    print(f"OK: go vet and go test -race passed for modules: {', '.join(WORKSPACE_MODULES)}.")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Run go vet and go test -race across workspace modules.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    args = parser.parse_args(argv)
    return run_gate_go(args.root.resolve())


if __name__ == "__main__":
    sys.exit(main())
