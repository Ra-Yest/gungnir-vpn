"""Unit tests for build/scripts/check_secrets.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import check_secrets  # noqa: E402


class CheckSecretsTests(unittest.TestCase):
    def test_empty_root_fails_no_skip_to_green(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(check_secrets.run_check_secrets(Path(tmp)), 1)

    def test_missing_explicit_target_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(
                check_secrets.run_check_secrets(Path(tmp), [Path("does_not_exist.txt")]),
                1,
            )

    def test_clean_sources_and_excluded_fixtures_pass(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "engine").mkdir()
            (root / "engine/main.go").write_text(
                'package main\nconst nilID = "00000000-0000-0000-0000-000000000000"\n'
                'const masked = "pbk=MASKED_PARAM_01_000000"\n',
                encoding="utf-8",
            )
            (root / ".contracts/fixtures").mkdir(parents=True)
            (root / ".contracts/fixtures/sub.json").write_text(
                '{"uuid": "123e4567-e89b-12d3-a456-426614174000"}',
                encoding="utf-8",
            )
            (root / "testdata/fixtures").mkdir(parents=True)
            (root / "testdata/fixtures/raw.txt").write_text(
                "vless://123e4567-e89b-12d3-a456-426614174000@example.invalid:443?pbk=REALKEY123&sid=abcd1234",
                encoding="utf-8",
            )
            (root / "engine/sub_test.go").write_text(
                'package main\nconst sample = "vless://123e4567-e89b-12d3-a456-426614174000@host:443"',
                encoding="utf-8",
            )
            (root / "app/test").mkdir(parents=True)
            (root / "app/test/widget_test.dart").write_text(
                'final id = "123e4567-e89b-12d3-a456-426614174000";',
                encoding="utf-8",
            )
            self.assertEqual(check_secrets.run_check_secrets(root), 0)

    def test_detects_uuid_leak(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "diag.log").write_text("user=123e4567-e89b-12d3-a456-426614174000\n", encoding="utf-8")
            self.assertEqual(check_secrets.run_check_secrets(root), 1)

    def test_detects_pbk_and_sid_leaks(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "config.txt").write_text("security=reality&pbk=AbCdEfGh123456&sid=deadbeef\n", encoding="utf-8")
            self.assertEqual(check_secrets.run_check_secrets(root), 1)

    def test_detects_vless_credentials_and_tokens(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "export.txt").write_text(
                "vless://alice-secret@vpn.example.com:443\nAuthorization: Bearer supersecret_token_12345\n",
                encoding="utf-8",
            )
            self.assertEqual(check_secrets.run_check_secrets(root), 1)


if __name__ == "__main__":
    unittest.main()
