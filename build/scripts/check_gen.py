"""Verify api/ contracts and generated artifacts are in sync without failing on dirty working trees."""

from __future__ import annotations

import hashlib
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
GEN_DIR = REPO_ROOT / "api" / "gen"


def snapshot_dir(root: Path) -> dict[str, str]:
    if not root.exists():
        return {}
    result: dict[str, str] = {}
    for path in sorted(root.rglob("*")):
        if path.is_file():
            rel = path.relative_to(root).as_posix()
            result[rel] = hashlib.sha256(path.read_bytes()).hexdigest()
    return result


def main() -> int:
    before = snapshot_dir(GEN_DIR)
    proc = subprocess.run(
        [sys.executable, str(REPO_ROOT / "build" / "scripts" / "gen.py")],
        cwd=str(REPO_ROOT),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if proc.stdout:
        print(proc.stdout.strip())
    if proc.stderr:
        print(proc.stderr.strip(), file=sys.stderr)
    if proc.returncode != 0:
        return proc.returncode

    after = snapshot_dir(GEN_DIR)
    if before != after:
        added = sorted(set(after) - set(before))
        removed = sorted(set(before) - set(after))
        changed = sorted(k for k in (set(before) & set(after)) if before[k] != after[k])
        print("[FAIL] Generated files in api/gen/ were out of sync with api/ sources:", file=sys.stderr)
        for item in added:
            print(f"  + {item}", file=sys.stderr)
        for item in removed:
            print(f"  - {item}", file=sys.stderr)
        for item in changed:
            print(f"  ~ {item}", file=sys.stderr)
        print("Run `python build/scripts/gen.py` and keep generated outputs up to date.", file=sys.stderr)
        return 1

    print(f"[OK] api/gen/ is deterministic and in sync ({len(after)} generated files).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
