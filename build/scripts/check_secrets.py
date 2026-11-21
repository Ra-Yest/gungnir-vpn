"""Static secret-leak scanner for source code, masked fixtures, traces, and diagnostic exports."""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]

SKIP_DIRS = {
    ".git",
    ".pipeline",
    ".dart_tool",
    ".gradle",
    "__pycache__",
    "node_modules",
    "dist",
    "build",
}
ALLOWED_ROOT_DIRS = {"build"}
TEXT_SUFFIXES = {
    ".go",
    ".dart",
    ".kt",
    ".java",
    ".xml",
    ".yaml",
    ".yml",
    ".json",
    ".txt",
    ".md",
    ".py",
    ".iss",
    ".gradle",
    ".kts",
    ".arb",
    ".log",
    ".conf",
}

UUID_RE = re.compile(r"\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b")
SAFE_UUID_RE = re.compile(
    r"^(?:00000000-0000-(?:0000|4000)-(?:0000|8000)-00000000[0-9a-fA-F]{4}|11111111-1111-4111-8111-111111111111)$"
)
AGE_KEY_RE = re.compile(r"AGE-SECRET-KEY-(?:PQ-)?1[A-Z0-9]{16,}")
SAFE_AGE_MARKER = "MASKED"
PBK_RE = re.compile(r'(?:"(?:publicKey|privateKey|pbk)"\s*:\s*"|[?&]pbk=)([A-Za-z0-9_-]{32,})')
TOKEN_URL_RE = re.compile(r"https?://(?!panel\.example\.invalid|example\.com|example\.invalid|github\.com|antigravity\.google)[^\s\"']+/sub/[A-Za-z0-9_-]{12,}")


def should_scan(path: Path) -> bool:
    rel = path.relative_to(REPO_ROOT)
    parts = rel.parts
    if not parts:
        return False
    for idx, part in enumerate(parts[:-1]):
        if part in SKIP_DIRS:
            if idx == 0 and part in ALLOWED_ROOT_DIRS:
                continue
            return False
    return path.suffix.lower() in TEXT_SUFFIXES


def scan_file(path: Path) -> list[str]:
    violations: list[str] = []
    try:
        rel = path.relative_to(REPO_ROOT).as_posix()
    except ValueError:
        rel = str(path)
    text = path.read_text(encoding="utf-8", errors="replace")

    for line_no, line in enumerate(text.splitlines(), start=1):
        for match in UUID_RE.finditer(line):
            val = match.group(0)
            if not SAFE_UUID_RE.match(val):
                violations.append(f"{rel}:{line_no} potential unmasked UUID: {val}")

        for match in AGE_KEY_RE.finditer(line):
            val = match.group(0)
            if SAFE_AGE_MARKER not in val:
                violations.append(f"{rel}:{line_no} potential unmasked Age secret key")

        for match in PBK_RE.finditer(line):
            val = match.group(1)
            if not val.startswith("MASKED_"):
                violations.append(f"{rel}:{line_no} potential unmasked Reality public/private key")

        if TOKEN_URL_RE.search(line):
            violations.append(f"{rel}:{line_no} potential live subscription token URL")

    return violations


def main() -> int:
    targets = [Path(arg).resolve() for arg in sys.argv[1:]] if len(sys.argv) > 1 else [REPO_ROOT]
    all_violations: list[str] = []
    scanned = 0

    for target in targets:
        if target.is_file():
            scanned += 1
            all_violations.extend(scan_file(target))
        elif target.is_dir():
            for path in sorted(target.rglob("*")):
                if path.is_file() and should_scan(path):
                    scanned += 1
                    all_violations.extend(scan_file(path))

    if all_violations:
        print(f"[FAIL] Secret leak guard detected {len(all_violations)} violation(s):", file=sys.stderr)
        for v in all_violations[:50]:
            print(f"  - {v}", file=sys.stderr)
        return 1

    print(f"[OK] Secret leak guard clean across {scanned} text files.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
