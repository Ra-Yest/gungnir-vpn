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


def extract_light_tokens(tokens: dict[str, str]) -> dict[str, str]:
    """Extract Light palette tokens (`lightBg` -> `bg`, etc.) from parsed tokens."""
    light: dict[str, str] = {}
    for name, value in tokens.items():
        if name.startswith("light") and len(name) > 5 and name[5].isupper():
            canonical = name[5].lower() + name[6:]
            light[canonical] = value
    return light


def _verify_palette(
    palette_name: str,
    tokens: dict[str, str],
    token_prefix: str = "",
) -> tuple[int, list[str], list[str]]:
    """Verify required tokens and WCAG contrast pairs for a single palette.

    Returns `(pairs_checked, missing_tokens, contrast_failures)`.
    """
    def display_name(canonical: str) -> str:
        if not token_prefix:
            return canonical
        return f"{token_prefix}{canonical[0].upper()}{canonical[1:]}"

    missing: list[str] = []
    for name in (*SURFACE_TOKENS, *NORMAL_TEXT_TOKENS, "accent", "accentFill"):
        if name not in tokens:
            missing.append(display_name(name))
    if "warnText" not in tokens and "warn" not in tokens:
        missing.append(f"{display_name('warnText')}|{display_name('warn')}")

    if missing:
        return 0, missing, []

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
        fg_label = display_name(fg)
        bg_label = display_name(bg)
        try:
            ratio = contrast_ratio(tokens[fg], tokens[bg])
        except ValueError as exc:
            failures.append(f"[{palette_name}] {fg_label} on {bg_label}: {exc}")
            continue
        if ratio < threshold:
            failures.append(
                f"[{palette_name}] {fg_label} (#{tokens[fg][2:]}) on "
                f"{bg_label} (#{tokens[bg][2:]}): {ratio:.2f}:1 < {threshold:.1f}:1"
            )

    return len(pairs), [], failures


def run_check_wcag(tokens_path: Path) -> int:
    """Parse tokens.dart and verify WCAG contrast ratios across Dark and Light palettes."""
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

    palettes: list[tuple[str, dict[str, str], str]] = [("dark", tokens, "")]
    light_tokens = extract_light_tokens(tokens)
    if light_tokens:
        palettes.append(("light", light_tokens, "light"))

    total_pairs = 0
    all_missing: list[str] = []
    all_failures: list[str] = []
    checked_names: list[str] = []

    for palette_name, palette_tokens, prefix in palettes:
        checked_names.append(palette_name)
        count, missing, failures = _verify_palette(palette_name, palette_tokens, token_prefix=prefix)
        total_pairs += count
        all_missing.extend(missing)
        all_failures.extend(failures)

    if all_missing:
        print(f"ERROR: missing required color tokens in {tokens_path}: {', '.join(all_missing)}", file=sys.stderr)
        return 1

    if all_failures:
        print(f"ERROR: {len(all_failures)} WCAG contrast check(s) failed:", file=sys.stderr)
        for failure in all_failures:
            print(f"  {failure}", file=sys.stderr)
        return 1

    palette_summary = "+".join(checked_names)
    print(f"OK: {total_pairs} WCAG contrast pair(s) passed ({palette_summary}) in {tokens_path}.")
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
