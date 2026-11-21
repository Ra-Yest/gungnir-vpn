"""Non-interactive Flutter quality gate (flutter analyze + flutter test excluding golden-linux)."""

from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
APP_DIR = REPO_ROOT / "app"


def run_cmd(cmd: list[str], cwd: Path) -> int:
    print(f"[flutter-gate] {' '.join(cmd)}")
    proc = subprocess.run(cmd, cwd=str(cwd), stdin=subprocess.DEVNULL)
    return proc.returncode


def main() -> int:
    if not (APP_DIR / "pubspec.yaml").exists():
        print("[OK] Flutter app/pubspec.yaml not initialized yet (skipping until T-07a).")
        return 0

    flutter_bin = shutil.which("flutter")
    if flutter_bin is None:
        print("[FAIL] 'flutter' executable not found in PATH.", file=sys.stderr)
        return 1

    if run_cmd([flutter_bin, "analyze", "--no-fatal-infos"], APP_DIR) != 0:
        return 1

    test_dir = APP_DIR / "test"
    has_tests = test_dir.exists() and any(test_dir.rglob("*_test.dart"))
    if has_tests:
        if run_cmd([flutter_bin, "test", "--exclude-tags=golden-linux"], APP_DIR) != 0:
            return 1
    else:
        print("[flutter-gate] No *_test.dart files found yet.")

    print("[OK] Flutter analyze and tests passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
