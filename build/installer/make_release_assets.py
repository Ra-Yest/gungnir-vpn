#!/usr/bin/env python3
"""Generate SHA-256 checksum assets for compiled Gungnir VPN Windows installers."""

from __future__ import annotations

import argparse
import hashlib
import sys
from pathlib import Path

try:
    from build.installer.stage_payload import _resolve_iss_defines
except ImportError:  # pragma: no cover
    from stage_payload import _resolve_iss_defines


def compute_sha256(file_path: Path) -> str:
    """Return lowercase hex SHA-256 digest of file_path."""
    h = hashlib.sha256()
    with file_path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest().lower()


def resolve_default_installer_path(repo_root: Path) -> Path:
    """Resolve expected installer path from MyAppVersion in gungnir-vpn.iss."""
    iss_path = repo_root / "build" / "installer" / "gungnir-vpn.iss"
    defines, _ = _resolve_iss_defines(iss_path.read_text(encoding="utf-8"))
    version = defines.get("MyAppVersion", "").strip()
    if not version:
        raise ValueError(f"MyAppVersion not found in {iss_path}")
    return repo_root / "build" / "installer" / "dist" / f"GungnirVPN-Setup-{version}.exe"


def generate_release_assets(installer_path: Path) -> tuple[Path, Path, str]:
    """Write <installer>.sha256 and SHA256SUMS.txt alongside installer_path."""
    if not installer_path.is_file():
        raise FileNotFoundError(f"installer not found: {installer_path}")

    digest = compute_sha256(installer_path)
    line = f"{digest}  {installer_path.name}\n"

    companion_path = installer_path.with_name(f"{installer_path.name}.sha256")
    sums_path = installer_path.parent / "SHA256SUMS.txt"

    companion_path.write_text(line, encoding="utf-8", newline="\n")
    sums_path.write_text(line, encoding="utf-8", newline="\n")
    return companion_path, sums_path, digest


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Compute SHA-256 and generate release checksum files for Gungnir VPN installer.",
    )
    parser.add_argument(
        "installer",
        nargs="?",
        type=Path,
        help="Path to compiled GungnirVPN-Setup-<version>.exe (defaults to version from gungnir-vpn.iss).",
    )
    args = parser.parse_args(argv)

    repo_root = Path(__file__).resolve().parents[2]
    installer_path = args.installer or resolve_default_installer_path(repo_root)
    companion_path, sums_path, digest = generate_release_assets(installer_path)
    print(f"SHA256={digest}")
    print(f"Generated: {companion_path}")
    print(f"Generated: {sums_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
