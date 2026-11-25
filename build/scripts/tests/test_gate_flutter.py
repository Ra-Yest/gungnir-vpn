"""Unit tests for build/scripts/gate_flutter.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import gate_flutter  # noqa: E402


class GateFlutterTests(unittest.TestCase):
    def test_missing_app_dir_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(gate_flutter.run_gate_flutter(Path(tmp)), 1)

    def test_missing_pubspec_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            self.assertEqual(gate_flutter.run_gate_flutter(root), 1)

    def test_empty_pubspec_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            (root / "app/pubspec.yaml").write_text("", encoding="utf-8")
            self.assertEqual(gate_flutter.run_gate_flutter(root), 1)

    def test_missing_flutter_binary_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            (root / "app/pubspec.yaml").write_text("name: gungnir_app\n", encoding="utf-8")
            with mock.patch("gate_flutter.shutil.which", return_value=None):
                self.assertEqual(gate_flutter.run_gate_flutter(root), 1)

    def test_analyze_failure_returns_nonzero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            (root / "app/pubspec.yaml").write_text("name: gungnir_app\n", encoding="utf-8")
            with mock.patch("gate_flutter.subprocess.run", return_value=SimpleNamespace(returncode=1)) as run_mock:
                rc = gate_flutter.run_gate_flutter(root, flutter_bin="flutter")
            self.assertEqual(rc, 1)
            self.assertEqual(run_mock.call_count, 1)
            self.assertEqual(run_mock.call_args.kwargs["cwd"], root / "app")

    def test_test_failure_returns_nonzero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            (root / "app/pubspec.yaml").write_text("name: gungnir_app\n", encoding="utf-8")
            side_effects = [SimpleNamespace(returncode=0), SimpleNamespace(returncode=2)]
            with mock.patch("gate_flutter.subprocess.run", side_effect=side_effects) as run_mock:
                rc = gate_flutter.run_gate_flutter(root, flutter_bin="flutter")
            self.assertEqual(rc, 2)
            self.assertEqual(run_mock.call_count, 2)

    def test_passing_analyze_and_test_returns_zero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "app").mkdir()
            (root / "app/pubspec.yaml").write_text("name: gungnir_app\n", encoding="utf-8")
            with mock.patch("gate_flutter.subprocess.run", return_value=SimpleNamespace(returncode=0)) as run_mock:
                rc = gate_flutter.run_gate_flutter(root, flutter_bin="flutter")
            self.assertEqual(rc, 0)
            self.assertEqual(
                [call.args[0] for call in run_mock.call_args_list],
                [["flutter", "analyze"], ["flutter", "test"]],
            )
            for call in run_mock.call_args_list:
                self.assertEqual(call.kwargs["cwd"], root / "app")


if __name__ == "__main__":
    unittest.main()
