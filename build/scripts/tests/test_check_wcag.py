"""Unit tests for build/scripts/check_wcag.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import check_wcag  # noqa: E402

VALID_TOKENS_DART = """
import 'dart:ui';

class AppTokens {
  static const Color bg = Color(0xFF0D1117);
  static const Color surface = Color(0xFF151B23);
  static const Color surfaceHi = Color(0xFF1C2430);
  static const Color outline = Color(0xFF2A3441);
  static const Color text = Color(0xFFE6EDF3);
  static const Color textDim = Color(0xFF8B98A9);
  static const Color accent = Color(0xFF22C79A);
  static const Color accentFill = Color(0xFF22C79A);
  static const Color accentText = Color(0xFF22C79A);
  static const Color warn = Color(0xFFF5B83D);
  static const Color warnText = Color(0xFFF5B83D);
  static const Color danger = Color(0xFFF26D6D);
  static const Color info = Color(0xFF5AA2FF);
}
"""


class CheckWcagTests(unittest.TestCase):
    def test_missing_tokens_file_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(check_wcag.run_check_wcag(Path(tmp) / "tokens.dart"), 1)

    def test_empty_tokens_file_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            p.write_text("   \n", encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 1)

    def test_valid_tdd_v35_tokens_pass(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            p.write_text(VALID_TOKENS_DART, encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 0)

    def test_low_contrast_normal_text_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            bad = VALID_TOKENS_DART.replace("0xFF8B98A9", "0xFF2A3441")
            p.write_text(bad, encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 1)

    def test_low_contrast_accent_fill_button_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            bad = VALID_TOKENS_DART.replace("accentFill = Color(0xFF22C79A)", "accentFill = Color(0xFF151B23)")
            p.write_text(bad, encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 1)

    def test_missing_required_token_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            bad = VALID_TOKENS_DART.replace("static const Color surfaceHi = Color(0xFF1C2430);\n", "")
            p.write_text(bad, encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 1)

    def test_non_opaque_color_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "tokens.dart"
            bad = VALID_TOKENS_DART.replace("0xFFE6EDF3", "0x80E6EDF3")
            p.write_text(bad, encoding="utf-8")
            self.assertEqual(check_wcag.run_check_wcag(p), 1)


if __name__ == "__main__":
    unittest.main()
