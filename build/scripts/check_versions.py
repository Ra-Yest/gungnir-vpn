#!/usr/bin/env python3
"""Verify all synchronized app and engine version constants match app/pubspec.yaml."""

from __future__ import annotations

import argparse
import re
import sys
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class VersionTarget:
    """Regex-backed version target relative to the repository root."""

    rel_path: str
    pattern: re.Pattern[str]
    suffix: str = ""


PUBSPEC_REL_PATH = "app/pubspec.yaml"
PUBSPEC_VERSION_RE = re.compile(
    r"(?m)^\s*version:\s*([0-9]+\.[0-9]+\.[0-9]+)(?:\+[0-9]+)?\s*$"
)

VERSION_TARGETS: tuple[VersionTarget, ...] = (
    VersionTarget(
        rel_path="app/lib/core/app_version.dart",
        pattern=re.compile(r"""(?m)^\s*const\s+String\s+kAppVersion\s*=\s*['"]([^'"]+)['"]\s*;"""),
    ),
    VersionTarget(
        rel_path="build/installer/gungnir-vpn.iss",
        pattern=re.compile(r"""(?m)^\s*#define\s+MyAppVersion\s+"([^"]+)"\s*$"""),
    ),
    VersionTarget(
        rel_path="daemon-windows/cmd/gungnir-daemon/main.go",
        pattern=re.compile(r"""(?m)^\s*const\s+daemonVersion\s*=\s*"([^"]+)"\s*$"""),
    ),
    VersionTarget(
        rel_path="engine/rpc/server.go",
        pattern=re.compile(r"""(?m)^\s*EngineVersion\s*=\s*"([^"]+)"\s*$"""),
    ),
    VersionTarget(
        rel_path="engine/update/checker.go",
        pattern=re.compile(r"""(?m)^\s*defaultCurrentVersion\s*=\s*"([^"]+)"\s*$"""),
    ),
    VersionTarget(
        rel_path="engine-sim/simulator.go",
        pattern=re.compile(r"""(?m)^\s*simEngineVersion\s*=\s*"([^"]+)"\s*$"""),
        suffix="-sim",
    ),
)


def read_pubspec_version(root: Path) -> str:
    """Read the canonical X.Y.Z version from app/pubspec.yaml."""
    pubspec_path = root / PUBSPEC_REL_PATH
    if not pubspec_path.is_file():
        raise FileNotFoundError(f"missing canonical pubspec: {PUBSPEC_REL_PATH}")
    text = pubspec_path.read_text(encoding="utf-8")
    match = PUBSPEC_VERSION_RE.search(text)
    if match is None:
        raise ValueError(f"cannot parse 'version: X.Y.Z[+N]' from {PUBSPEC_REL_PATH}")
    return match.group(1)


def find_version_mismatches(root: Path) -> tuple[str | None, list[str]]:
    """Return `(expected_version, errors)` across all synchronized version files."""
    try:
        expected_base = read_pubspec_version(root)
    except (FileNotFoundError, ValueError) as exc:
        return None, [str(exc)]

    errors: list[str] = []
    for target in VERSION_TARGETS:
        target_path = root / target.rel_path
        if not target_path.is_file():
            errors.append(f"missing version target file: {target.rel_path}")
            continue
        content = target_path.read_text(encoding="utf-8")
        match = target.pattern.search(content)
        if match is None:
            errors.append(f"version pattern not found in {target.rel_path}")
            continue
        actual = match.group(1)
        expected = f"{expected_base}{target.suffix}"
        if actual != expected:
            errors.append(
                f"version mismatch in {target.rel_path}: found {actual!r}, expected {expected!r}"
            )
    return expected_base, errors


def run_check_versions(root: Path) -> int:
    """Validate that all version targets match app/pubspec.yaml."""
    expected_base, errors = find_version_mismatches(root)
    if errors:
        for err in errors:
            print(f"ERROR: {err}", file=sys.stderr)
        return 1
    print(
        f"OK: {len(VERSION_TARGETS)} version targets match {PUBSPEC_REL_PATH} ({expected_base})."
    )
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Verify synchronized app/engine/installer versions match app/pubspec.yaml."
    )
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    args = parser.parse_args(argv)
    return run_check_versions(args.root.resolve())


if __name__ == "__main__":
    sys.exit(main())
