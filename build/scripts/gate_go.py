"""Non-interactive Go quality gate (go vet + go test) across all Go modules in the monorepo."""

from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
MODULE_DIRS = ("engine", "engine-sim", "daemon-windows")


def run_cmd(cmd: list[str], cwd: Path) -> int:
    print(f"[go-gate] ({cwd.name}) {' '.join(cmd)}")
    proc = subprocess.run(cmd, cwd=str(cwd), stdin=subprocess.DEVNULL)
    return proc.returncode


def main() -> int:
    go_bin = shutil.which("go")
    if go_bin is None:
        print("[FAIL] 'go' executable not found in PATH.", file=sys.stderr)
        return 1

    checked = 0
    for rel in MODULE_DIRS:
        mod_dir = REPO_ROOT / rel
        if not (mod_dir / "go.mod").exists():
            continue
        checked += 1
        if run_cmd([go_bin, "vet", "./..."], mod_dir) != 0:
            return 1
        if run_cmd([go_bin, "test", "-count=1", "./..."], mod_dir) != 0:
            return 1

    if checked == 0:
        print("[OK] No Go modules found yet.")
    else:
        print(f"[OK] Go vet and tests passed across {checked} module(s).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
