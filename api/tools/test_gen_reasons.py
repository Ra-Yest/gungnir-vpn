#!/usr/bin/env python3
"""Unit tests for api/tools/gen_reasons.py."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

TOOLS_DIR = Path(__file__).resolve().parent
if str(TOOLS_DIR) not in sys.path:
    sys.path.insert(0, str(TOOLS_DIR))

import gen_reasons  # noqa: E402


class GenReasonsTests(unittest.TestCase):
    def test_idempotent_generation_on_repo(self) -> None:
        root = TOOLS_DIR.parents[1]
        gen_reasons.generate_reasons(root)
        l10n_path = root / "api" / "gen" / "l10n" / "reasons.ru.json"
        dart_path = root / "api" / "gen" / "dart" / "assets" / "reasons.ru.json"
        first = l10n_path.read_text(encoding="utf-8")
        gen_reasons.generate_reasons(root)
        second = l10n_path.read_text(encoding="utf-8")
        self.assertEqual(first, second)
        self.assertEqual(first, dart_path.read_text(encoding="utf-8"))
        data = json.loads(first)
        self.assertEqual(len(data["reasons"]), 18)
        self.assertEqual(data["reasons"]["SUB_FETCH_FAIL"]["severity"], "InlineNotice")
        self.assertEqual(data["reasons"]["ROLLBACK_APPLIED"]["severity"], "InlineNotice")
        self.assertEqual(data["reasons"]["HWID_LIMIT"]["severity"], "ReasonCard")

    def test_negative_invalid_severity_rejected(self) -> None:
        bad_yaml = """schemaVersion: 1
locale: ru
reasons:
  - code: NET_DOWN
    title: "Нет сети"
    hint: "Проверьте интернет"
    action: ""
    severity: UnknownSeverity
"""
        with self.assertRaises(ValueError):
            gen_reasons.build_reasons_payload(gen_reasons.parse_reasons_yaml(bad_yaml))

    def test_negative_missing_code_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "api").mkdir(parents=True)
            (root / "api" / "reasons.yaml").write_text(
                'schemaVersion: 1\nlocale: ru\nreasons:\n  - code: NET_DOWN\n    title: "x"\n    hint: "y"\n    action: ""\n    severity: ReasonCard\n',
                encoding="utf-8",
            )
            with self.assertRaises(ValueError):
                gen_reasons.generate_reasons(root)


if __name__ == "__main__":
    unittest.main()
