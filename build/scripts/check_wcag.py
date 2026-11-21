"""WCAG 2.1 contrast checker for Flutter design tokens (TDD §6.3, Step 0.23)."""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
TOKENS_FILE = REPO_ROOT / "app" / "lib" / "core" / "theme" / "tokens.dart"

# Reference token table from TDD v3.4 §6.3
REFERENCE_TOKENS: dict[str, dict[str, str]] = {
    "dark": {
        "bg": "#0D1117",
        "surface": "#151B23",
        "surfaceHi": "#1C2430",
        "text": "#E6EDF3",
        "textDim": "#8B98A9",
        "accent": "#22C79A",
        "accentFill": "#22C79A",
        "accentFillText": "#0D1117",
        "accentText": "#22C79A",
        "warn": "#F5B83D",
        "warnText": "#F5B83D",
        "danger": "#F26D6D",
        "dangerText": "#F26D6D",
        "info": "#5AA2FF",
    },
    "light": {
        "bg": "#F6F8FA",
        "surface": "#FFFFFF",
        "surfaceHi": "#EEF2F6",
        "text": "#14202B",
        "textDim": "#5B6877",
        "accent": "#0E9F7A",
        "accentFill": "#0A7A5E",
        "accentFillText": "#FFFFFF",
        "accentText": "#0A7A5E",
        "warn": "#B7791F",
        "warnText": "#8A5A00",
        "danger": "#D64545",
        "dangerText": "#C53030",
        "info": "#2563C9",
    },
}

REQUIRED_PAIRS: list[tuple[str, str, float]] = [
    ("text", "bg", 4.5),
    ("text", "surface", 4.5),
    ("text", "surfaceHi", 4.5),
    ("textDim", "bg", 4.5),
    ("textDim", "surface", 4.5),
    ("textDim", "surfaceHi", 4.5),
    ("accentText", "bg", 4.5),
    ("accentText", "surface", 4.5),
    ("accentFillText", "accentFill", 4.5),
    ("warnText", "bg", 4.5),
    ("warnText", "surface", 4.5),
    ("dangerText", "bg", 4.5),
    ("dangerText", "surface", 4.5),
    ("info", "bg", 4.5),
    ("info", "surface", 4.5),
    ("accent", "bg", 3.0),
    ("accent", "surface", 3.0),
    ("warn", "bg", 3.0),
    ("warn", "surface", 3.0),
    ("danger", "bg", 3.0),
    ("danger", "surface", 3.0),
]

DART_COLOR_RE = re.compile(r"(\w+)\s*:\s*Color\(\s*0x[fF]{2}([0-9a-fA-F]{6})\s*\)")


def _channel_linear(value_8bit: int) -> float:
    s = value_8bit / 255.0
    return s / 12.92 if s <= 0.03928 else ((s + 0.055) / 1.055) ** 2.4


def relative_luminance(hex_rgb: str) -> float:
    clean = hex_rgb.lstrip("#")
    r = _channel_linear(int(clean[0:2], 16))
    g = _channel_linear(int(clean[2:4], 16))
    b = _channel_linear(int(clean[4:6], 16))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def contrast_ratio(fg: str, bg: str) -> float:
    l1 = relative_luminance(fg)
    l2 = relative_luminance(bg)
    lighter, darker = (l1, l2) if l1 >= l2 else (l2, l1)
    return (lighter + 0.05) / (darker + 0.05)


def extract_dart_themes(path: Path) -> dict[str, dict[str, str]]:
    text = path.read_text(encoding="utf-8")
    extracted: dict[str, dict[str, str]] = {"dark": {}, "light": {}}
    current_theme: str | None = None
    for line in text.splitlines():
        lower = line.lower()
        if "dark" in lower and ("static const" in lower or "final" in lower) and "(" in lower:
            current_theme = "dark"
        elif "light" in lower and ("static const" in lower or "final" in lower) and "(" in lower:
            current_theme = "light"
        if current_theme is None:
            continue
        for match in DART_COLOR_RE.finditer(line):
            extracted[current_theme][match.group(1)] = f"#{match.group(2).upper()}"
    return extracted


def verify_palette(source_label: str, themes: dict[str, dict[str, str]]) -> list[str]:
    failures: list[str] = []
    for theme_name in ("dark", "light"):
        palette = themes.get(theme_name, {})
        for fg_key, bg_key, minimum in REQUIRED_PAIRS:
            fg = palette.get(fg_key)
            bg = palette.get(bg_key)
            if not fg or not bg:
                failures.append(f"[{source_label}:{theme_name}] missing token(s) for pair ({fg_key}, {bg_key})")
                continue
            ratio = contrast_ratio(fg, bg)
            if ratio < minimum:
                failures.append(
                    f"[{source_label}:{theme_name}] {fg_key}({fg}) on {bg_key}({bg}) = "
                    f"{ratio:.2f}:1 < required {minimum:.1f}:1"
                )
    return failures


def main() -> int:
    if TOKENS_FILE.exists():
        extracted = extract_dart_themes(TOKENS_FILE)
        if extracted["dark"] and extracted["light"]:
            failures = verify_palette("tokens.dart", extracted)
            if failures:
                print("[FAIL] WCAG contrast check failed on app/lib/core/theme/tokens.dart:", file=sys.stderr)
                for item in failures:
                    print(f"  - {item}", file=sys.stderr)
                return 1
            print(f"[OK] WCAG contrast passed for tokens.dart ({len(REQUIRED_PAIRS) * 2} pairs).")
            return 0

    failures = verify_palette("TDD-reference", REFERENCE_TOKENS)
    if failures:
        print("[FAIL] WCAG reference check failed:", file=sys.stderr)
        for item in failures:
            print(f"  - {item}", file=sys.stderr)
        return 1
    print(
        f"[OK] WCAG contrast passed on TDD reference tokens ({len(REQUIRED_PAIRS) * 2} pairs; "
        "app/lib/core/theme/tokens.dart will be verified automatically once created in T-07a)."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
