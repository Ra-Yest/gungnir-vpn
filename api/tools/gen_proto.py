#!/usr/bin/env python3
"""Run protoc to generate Go and Dart Protobuf bindings under api/gen/."""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path


def _build_env() -> dict[str, str]:
    env = dict(os.environ)
    if os.name != "nt":
        return env

    extra_dirs: list[str] = []
    local_app_data = Path(env.get("LOCALAPPDATA", ""))
    user_profile = Path(env.get("USERPROFILE", ""))

    if local_app_data.is_dir():
        pub_bin = local_app_data / "Pub" / "Cache" / "bin"
        if pub_bin.is_dir():
            extra_dirs.append(str(pub_bin))
        winget_pkgs = local_app_data / "Microsoft" / "WinGet" / "Packages"
        if winget_pkgs.is_dir():
            for bin_dir in sorted(winget_pkgs.glob("Google.Protobuf_*/bin")):
                if bin_dir.is_dir():
                    extra_dirs.append(str(bin_dir))

    if user_profile.is_dir():
        go_bin = user_profile / "go" / "bin"
        if go_bin.is_dir():
            extra_dirs.append(str(go_bin))

    current_path = env.get("PATH", "")
    parts = [p for p in current_path.split(os.pathsep) if p]
    for candidate in extra_dirs:
        if candidate not in parts:
            parts.append(candidate)
    env["PATH"] = os.pathsep.join(parts)
    return env


def main() -> int:
    root = Path(__file__).resolve().parents[2]
    go_out = root / "api" / "gen" / "go" / "engine" / "v1"
    dart_out = root / "api" / "gen" / "dart" / "lib" / "engine" / "v1"
    go_out.mkdir(parents=True, exist_ok=True)
    dart_out.mkdir(parents=True, exist_ok=True)

    env = _build_env()
    protoc = shutil.which("protoc", path=env.get("PATH"))
    if not protoc:
        print("ERROR: protoc not found in PATH", file=sys.stderr)
        return 1

    for plugin in ("protoc-gen-go", "protoc-gen-dart"):
        if not shutil.which(plugin, path=env.get("PATH")):
            print(f"ERROR: {plugin} not found in PATH", file=sys.stderr)
            return 1

    cmd = [
        protoc,
        "-I",
        "api",
        f"--go_out={go_out.relative_to(root).as_posix()}",
        "--go_opt=paths=source_relative",
        f"--dart_out={dart_out.relative_to(root).as_posix()}",
        "api/engine.proto",
    ]
    proc = subprocess.run(cmd, cwd=root, env=env, check=False)
    return proc.returncode


if __name__ == "__main__":
    sys.exit(main())
