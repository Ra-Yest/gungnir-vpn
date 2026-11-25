"""Unit tests for build/scripts/gate_go.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import gate_go  # noqa: E402


def create_minimal_go_workspace(root: Path, with_packages: bool = True, failing_test: bool = False) -> None:
    (root / "go.work").write_text(
        "go 1.24\n\nuse (\n\t./api\n\t./daemon-windows\n\t./engine\n\t./engine-sim\n)\n",
        encoding="utf-8",
    )
    for mod in gate_go.WORKSPACE_MODULES:
        mod_dir = root / mod
        mod_dir.mkdir(parents=True, exist_ok=True)
        (mod_dir / "go.mod").write_text(f"module example.com/{mod}\n\ngo 1.24\n", encoding="utf-8")
        if with_packages:
            pkg_name = mod.replace("-", "_")
            (mod_dir / "stub.go").write_text(f"package {pkg_name}\n\nfunc Value() int {{ return 1 }}\n", encoding="utf-8")
            if failing_test and mod == "engine":
                (mod_dir / "stub_test.go").write_text(
                    f'package {pkg_name}\n\nimport "testing"\n\nfunc TestFail(t *testing.T) {{ t.Fatal("boom") }}\n',
                    encoding="utf-8",
                )
            else:
                (mod_dir / "stub_test.go").write_text(
                    f'package {pkg_name}\n\nimport "testing"\n\nfunc TestOk(t *testing.T) {{ if Value() != 1 {{ t.Fatal("bad") }} }}\n',
                    encoding="utf-8",
                )


class GateGoTests(unittest.TestCase):
    def test_missing_go_work_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(gate_go.run_gate_go(Path(tmp)), 1)

    def test_missing_module_go_mod_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            create_minimal_go_workspace(root)
            (root / "engine" / "go.mod").unlink()
            self.assertEqual(gate_go.run_gate_go(root), 1)

    def test_missing_go_binary_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            create_minimal_go_workspace(root)
            with mock.patch("gate_go.shutil.which", return_value=None):
                self.assertEqual(gate_go.run_gate_go(root), 1)

    def test_no_packages_fails_no_skip_to_green(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            create_minimal_go_workspace(root, with_packages=False)
            self.assertNotEqual(gate_go.run_gate_go(root), 0)

    def test_failing_go_test_returns_nonzero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            create_minimal_go_workspace(root, with_packages=True, failing_test=True)
            self.assertNotEqual(gate_go.run_gate_go(root), 0)

    def test_passing_workspace_returns_zero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            create_minimal_go_workspace(root, with_packages=True, failing_test=False)
            self.assertEqual(gate_go.run_gate_go(root), 0)


if __name__ == "__main__":
    unittest.main()
