#!/usr/bin/env python3
"""WCAG 2.1 contrast verifier for Flutter design tokens in tokens.dart."""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

SURFACE_TOKENS: tuple[str, ...] = ("bg", "surface", "surfaceHi")
NORMAL_TEXT_TOKENS: tuple[str, ...] = ("text", "textDim", "accentText", "danger", "info")
ICON_LARGE_TOKENS: tuple[str, ...] = ("accent", "warn", "danger", "info")

MIN_NORMAL_CONTRAST = 4.5
MIN_LARGE_CONTRAST = 3.0

COLOR_DECL_RE = re.compile(
    r"\b([A-Za-z_][A-Za-z0-9_]*)\s*(?:=|:)\s*(?:const\s+)?(?:ui\.)?Color\(\s*0[xX]([0-9a-fA-F]{8})\s*\)"
)


def strip_dart_comments(source: str) -> str:
    """Remove // line comments and /* */ block comments from Dart source."""
    no_block = re.sub(r"/\*.*?\*/", "", source, flags=re.DOTALL)
    return re.sub(r"//[^\n]*", "", no_block)


def parse_tokens(source: str) -> dict[str, str]:
    """Extract token name -> 8-digit hex ARGB color mappings from tokens.dart."""
    cleaned = strip_dart_comments(source)
    tokens: dict[str, str] = {}
    for match in COLOR_DECL_RE.finditer(cleaned):
        tokens[match.group(1)] = match.group(2).upper()
    return tokens


def relative_luminance(argb_hex: str) -> float:
    """Compute WCAG 2.1 relative luminance for an opaque 8-digit ARGB hex string."""
    alpha = int(argb_hex[0:2], 16)
    if alpha != 255:
        raise ValueError(f"color 0x{argb_hex} must be fully opaque (0xFF......)")
    channels = [int(argb_hex[i : i + 2], 16) / 255.0 for i in (2, 4, 6)]
    linear = [c / 12.92 if c <= 0.03928 else ((c + 0.055) / 1.055) ** 2.4 for c in channels]
    return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]


def contrast_ratio(c1: str, c2: str) -> float:
    """Compute WCAG 2.1 contrast ratio between two opaque ARGB hex colors."""
    l1 = relative_luminance(c1)
    l2 = relative_luminance(c2)
    lighter = max(l1, l2)
    darker = min(l1, l2)
    return (lighter + 0.05) / (darker + 0.05)


def run_check_wcag(tokens_path: Path) -> int:
    """Parse tokens.dart and verify WCAG contrast ratios across all required pairs."""
    if not tokens_path.is_file():
        print(f"ERROR: tokens file missing: {tokens_path}", file=sys.stderr)
        return 1

    content = tokens_path.read_text(encoding="utf-8")
    if not content.strip():
        print(f"ERROR: tokens file is empty: {tokens_path}", file=sys.stderr)
        return 1

    tokens = parse_tokens(content)
    if not tokens:
        print(f"ERROR: no Color(...) tokens found in {tokens_path}", file=sys.stderr)
        return 1

    missing: list[str] = []
    for name in (*SURFACE_TOKENS, *NORMAL_TEXT_TOKENS, "accent", "accentFill"):
        if name not in tokens:
            missing.append(name)
    if "warnText" not in tokens and "warn" not in tokens:
        missing.append("warnText|warn")

    if missing:
        print(f"ERROR: missing required color tokens in {tokens_path}: {', '.join(missing)}", file=sys.stderr)
        return 1

    pairs: list[tuple[str, str, float]] = []
    normal_text = list(NORMAL_TEXT_TOKENS)
    if "warnText" in tokens:
        normal_text.append("warnText")
    else:
        normal_text.append("warn")

    for fg in normal_text:
        for bg in SURFACE_TOKENS:
            pairs.append((fg, bg, MIN_NORMAL_CONTRAST))

    pairs.append(("bg", "accentFill", MIN_NORMAL_CONTRAST))

    for fg in ICON_LARGE_TOKENS:
        if fg in tokens:
            for bg in SURFACE_TOKENS:
                pairs.append((fg, bg, MIN_LARGE_CONTRAST))

    failures: list[str] = []
    for fg, bg, threshold in pairs:
        try:
            ratio = contrast_ratio(tokens[fg], tokens[bg])
        except ValueError as exc:
            failures.append(f"{fg} on {bg}: {exc}")
            continue
        if ratio < threshold:
            failures.append(f"{fg} (#{tokens[fg][2:]}) on {bg} (#{tokens[bg][2:]}): {ratio:.2f}:1 < {threshold:.1f}:1")

    if failures:
        print(f"ERROR: {len(failures)} WCAG contrast check(s) failed:", file=sys.stderr)
        for failure in failures:
            print(f"  {failure}", file=sys.stderr)
        return 1

    print(f"OK: {len(pairs)} WCAG contrast pair(s) passed in {tokens_path}.")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify WCAG color contrast in tokens.dart.")
    parser.add_argument(
        "--root",
        type=Path,
        default=Path(__file__).resolve().parents[2],
        help="Repository root directory.",
    )
    parser.add_argument(
        "--tokens",
        type=Path,
        default=None,
        help="Explicit path to tokens.dart.",
    )
    args = parser.parse_args(argv)
    tokens_path = args.tokens.resolve() if args.tokens else (args.root.resolve() / "app/lib/core/theme/tokens.dart")
    return run_check_wcag(tokens_path)


if __name__ == "__main__":
    sys.exit(main())
