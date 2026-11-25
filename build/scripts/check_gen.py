#!/usr/bin/env python3
"""Honest verification gate for Protobuf and reasons catalog codegen."""

from __future__ import annotations

import argparse
import hashlib
import shutil
import subprocess
import sys
from pathlib import Path

CANONICAL_GEN_FILES: tuple[str, ...] = (
    "api/gen/go/engine/v1/engine.pb.go",
    "api/gen/dart/lib/engine/v1/engine.pb.dart",
    "api/gen/l10n/reasons.ru.json",
    "api/gen/dart/assets/reasons.ru.json",
)


def sha256_file(path: Path) -> str:
    """Return the hex SHA-256 digest of a file."""
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(65536), b""):
            digest.update(chunk)
    return digest.hexdigest()


def snapshot_gen_tree(gen_root: Path) -> dict[str, str]:
    """Snapshot relative POSIX paths to SHA-256 digests under api/gen, ignoring .dart_tool."""
    snapshot: dict[str, str] = {}
    if not gen_root.is_dir():
        return snapshot

    for item in sorted(gen_root.rglob("*")):
        if not item.is_file():
            continue
        rel = item.relative_to(gen_root)
        if ".dart_tool" in rel.parts:
            continue
        snapshot[rel.as_posix()] = sha256_file(item)
    return snapshot


def verify_canonical_outputs(root: Path) -> list[str]:
    """Return error messages for any missing or empty canonical generated files."""
    errors: list[str] = []
    for rel_path in CANONICAL_GEN_FILES:
        target = root / rel_path
        if not target.is_file():
            errors.append(f"missing generated file: {rel_path}")
        elif target.stat().st_size == 0:
            errors.append(f"empty generated file: {rel_path}")
    return errors


def resolve_command(cmd: list[str]) -> list[str] | None:
    """Resolve the executable in a command list via PATH if needed."""
    exe = cmd[0]
    exe_path = Path(exe)
    if exe_path.is_file():
        return cmd
    resolved = shutil.which(exe)
    if resolved is None:
        return None
    return [resolved, *cmd[1:]]


def run_check_gen(root: Path, gen_cmd: list[str] | None = None) -> int:
    """Validate canonical outputs, run codegen, and verify zero snapshot drift."""
    gen_root = root / "api" / "gen"
    if not gen_root.is_dir():
        print(f"ERROR: generated directory missing: {gen_root}", file=sys.stderr)
        return 1

    pre_errors = verify_canonical_outputs(root)
    if pre_errors:
        for err in pre_errors:
            print(f"ERROR: {err}", file=sys.stderr)
        return 1

    pre_snapshot = snapshot_gen_tree(gen_root)

    raw_cmd = gen_cmd if gen_cmd else ["make", "gen"]
    resolved_cmd = resolve_command(raw_cmd)
    if resolved_cmd is None:
        print(f"ERROR: codegen command not found: {raw_cmd[0]}", file=sys.stderr)
        return 1

    proc = subprocess.run(resolved_cmd, cwd=root, check=False)
    if proc.returncode != 0:
        print(
            f"ERROR: codegen command failed with exit code {proc.returncode}: {' '.join(raw_cmd)}",
            file=sys.stderr,
        )
        return proc.returncode

    post_errors = verify_canonical_outputs(root)
    if post_errors:
        for err in post_errors:
            print(f"ERROR: post-gen {err}", file=sys.stderr)
        return 1

    post_snapshot = snapshot_gen_tree(gen_root)
    added = sorted(set(post_snapshot) - set(pre_snapshot))
    removed = sorted(set(pre_snapshot) - set(post_snapshot))
    modified = sorted(
        k for k in (set(pre_snapshot) & set(post_snapshot)) if pre_snapshot[k] != post_snapshot[k]
    )

    if added or removed or modified:
        print("ERROR: codegen drift detected under api/gen/:", file=sys.stderr)
        for path in added:
            print(f"  + added: {path}", file=sys.stderr)
        for path in removed:
            print(f"  - removed: {path}", file=sys.stderr)
        for path in modified:
            print(f"  ~ modified: {path}", file=sys.stderr)
        return 1

    print(f"OK: {len(CANONICAL_GEN_FILES)} canonical outputs verified; {len(post_snapshot)} files in sync.")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify generated code matches committed api/gen artifacts.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    parser.add_argument(
        "--gen-cmd",
        nargs="+",
        default=None,
        help="Override codegen command (defaults to 'make gen').",
    )
    args = parser.parse_args(argv)
    return run_check_gen(args.root.resolve(), args.gen_cmd)


if __name__ == "__main__":
    sys.exit(main())
