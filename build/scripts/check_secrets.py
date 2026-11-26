#!/usr/bin/env python3
"""Secret leak scanner for source files, configs, and diagnostic exports."""

from __future__ import annotations

import argparse
import re
import sys
import uuid
from pathlib import Path

EXCLUDED_DIR_NAMES: frozenset[str] = frozenset(
    {
        ".git",
        ".pipeline",
        ".dart_tool",
        "__pycache__",
        ".venv",
        "venv",
        ".pytest_cache",
        ".mypy_cache",
        ".ruff_cache",
    }
)

EXCLUDED_REL_PREFIXES: tuple[tuple[str, ...], ...] = (
    (".contracts", "fixtures"),
    ("testdata", "fixtures"),
    ("app", "build"),
    ("android", "build"),
    ("dist",),
)

BINARY_EXTENSIONS: frozenset[str] = frozenset(
    {
        ".png",
        ".jpg",
        ".jpeg",
        ".gif",
        ".ico",
        ".webp",
        ".exe",
        ".dll",
        ".sys",
        ".so",
        ".dylib",
        ".aar",
        ".apk",
        ".aab",
        ".zip",
        ".tar",
        ".gz",
        ".xz",
        ".7z",
        ".db",
        ".sqlite",
        ".woff",
        ".woff2",
        ".ttf",
        ".otf",
    }
)

NIL_UUID = "00000000-0000-0000-0000-000000000000"

# Standard public Microsoft Windows application manifest <supportedOS> GUIDs
# (constructed from dashless hex so check_secrets.py does not self-flag on its own source).
WINDOWS_MANIFEST_SUPPORTED_OS_GUIDS: frozenset[str] = frozenset(
    str(uuid.UUID(compact))
    for compact in (
        "8e0f7a12bfb34fe8b9a548fd50a15a9a",  # Windows 10 and Windows 11
        "1f676c7680e1423995bb83d0f6d0da78",  # Windows 8.1
        "4a2f28e353b94441ba9cd69d4a4a6e38",  # Windows 8
        "35138b9a5d964fbd8e2da2440225f93a",  # Windows 7
        "e2011457154643c5a5fe008deee3d3f0",  # Windows Vista
    )
)

SECRET_RULES: tuple[tuple[str, re.Pattern[str]], ...] = (
    (
        "uuid",
        re.compile(r"\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b"),
    ),
    (
        "reality_param",
        re.compile(r"(?<![A-Za-z0-9_])(pbk|sid)=([A-Za-z0-9_-]{4,})"),
    ),
    (
        "proxy_uri_credentials",
        re.compile(r"(?:vless|vmess|trojan|ss)://(?!MASKED|REDACTED|\*\*\*)[^\s\"'`<>]+@[^\s\"'`<>]+"),
    ),
    (
        "bearer_token",
        re.compile(r"(?i)authorization\s*[:=]\s*bearer\s+[A-Za-z0-9._-]{12,}"),
    ),
    (
        "provider_token",
        re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b"),
    ),
    (
        "secret_assignment",
        re.compile(
            r"(?i)\b(?:access_token|auth_token|api_token|secret_key|private_key|x-api-key)\b"
            r"\s*[:=]\s*[\"']?(?!MASKED|REDACTED|\*\*\*|<)[A-Za-z0-9+/=_-]{16,}[\"']?"
        ),
    ),
    (
        "private_key_block",
        re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH |AGE )?PRIVATE KEY-----"),
    ),
)


def is_excluded(rel_path: Path) -> bool:
    """Return True if rel_path belongs to excluded fixtures, build outputs, or test files."""
    parts = rel_path.parts
    if any(part in EXCLUDED_DIR_NAMES for part in parts):
        return True
    for prefix in EXCLUDED_REL_PREFIXES:
        if len(parts) >= len(prefix) and parts[: len(prefix)] == prefix:
            return True
    if any(part in {"test", "tests"} for part in parts[:-1]):
        return True

    name = rel_path.name
    if (
        name.endswith("_test.go")
        or name.endswith("_test.dart")
        or name.endswith("_test.py")
        or (name.startswith("test_") and name.endswith(".py"))
    ):
        return True
    return False


def is_masked_value(rule_name: str, match: re.Match[str], path: Path | None = None) -> bool:
    """Return True for explicitly masked placeholders, nil UUID, or public Windows manifest OS GUIDs."""
    text = match.group(0)
    if rule_name == "uuid":
        lowered = text.lower()
        if lowered == NIL_UUID:
            return True
        if path is not None and path.suffix.lower() == ".manifest" and lowered in WINDOWS_MANIFEST_SUPPORTED_OS_GUIDS:
            return True
    if rule_name == "reality_param":
        val = match.group(2)
        if val.startswith(("MASKED_", "REDACTED", "***")):
            return True
    return False


def scan_file(path: Path, display_path: str) -> list[str]:
    """Scan a single UTF-8 text file and return formatted findings."""
    if path.suffix.lower() in BINARY_EXTENSIONS:
        return []
    try:
        content = path.read_text(encoding="utf-8")
    except (UnicodeDecodeError, OSError):
        return []

    findings: list[str] = []
    for line_no, line in enumerate(content.splitlines(), start=1):
        for rule_name, pattern in SECRET_RULES:
            for match in pattern.finditer(line):
                if is_masked_value(rule_name, match, path):
                    continue
                findings.append(f"{display_path}:{line_no}: [{rule_name}] potential secret leak")
    return findings


def collect_files(root: Path, targets: list[Path]) -> tuple[list[Path], list[str]]:
    """Collect scannable files under targets, returning missing path errors if any."""
    errors: list[str] = []
    files: list[Path] = []

    if not targets:
        if not root.is_dir():
            return [], [f"root directory does not exist: {root}"]
        scan_roots = [root]
    else:
        scan_roots = []
        for t in targets:
            resolved = t if t.is_absolute() else (root / t)
            if not resolved.exists():
                errors.append(f"target path does not exist: {t}")
            else:
                scan_roots.append(resolved)

    if errors:
        return [], errors

    for entry in scan_roots:
        if entry.is_file():
            try:
                rel = entry.relative_to(root)
            except ValueError:
                rel = Path(entry.name)
            if not is_excluded(rel):
                files.append(entry)
            continue

        for item in sorted(entry.rglob("*")):
            if not item.is_file():
                continue
            try:
                rel = item.relative_to(root)
            except ValueError:
                rel = item.relative_to(entry)
            if is_excluded(rel):
                continue
            if item.suffix.lower() in BINARY_EXTENSIONS:
                continue
            files.append(item)

    return files, []


def run_check_secrets(root: Path, targets: list[Path] | None = None) -> int:
    """Scan target files for secret leaks and return non-zero on failure or empty scope."""
    files, errors = collect_files(root, targets or [])
    if errors:
        for err in errors:
            print(f"ERROR: {err}", file=sys.stderr)
        return 1
    if not files:
        print("ERROR: no scannable files found.", file=sys.stderr)
        return 1

    all_findings: list[str] = []
    for file_path in files:
        try:
            display = file_path.relative_to(root).as_posix()
        except ValueError:
            display = str(file_path)
        all_findings.extend(scan_file(file_path, display))

    if all_findings:
        print(f"ERROR: detected {len(all_findings)} potential secret leak(s):", file=sys.stderr)
        for finding in all_findings:
            print(f"  {finding}", file=sys.stderr)
        return 1

    print(f"OK: scanned {len(files)} file(s), 0 secret leaks detected.")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Scan repository or diagnostic files for secret leaks.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    parser.add_argument(
        "paths",
        nargs="*",
        type=Path,
        help="Optional explicit files or directories to scan.",
    )
    args = parser.parse_args(argv)
    return run_check_secrets(args.root.resolve(), args.paths)


if __name__ == "__main__":
    sys.exit(main())
