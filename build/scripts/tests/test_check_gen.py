"""Unit tests for build/scripts/check_gen.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import check_gen  # noqa: E402


def write_canonical_files(root: Path) -> None:
    for rel in check_gen.CANONICAL_GEN_FILES:
        p = root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(f"// generated {rel}\n", encoding="utf-8")


class CheckGenTests(unittest.TestCase):
    def test_missing_gen_dir_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(check_gen.run_check_gen(root, [sys.executable, "-c", "pass"]), 1)

    def test_missing_canonical_file_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            (root / check_gen.CANONICAL_GEN_FILES[1]).unlink()
            self.assertEqual(check_gen.run_check_gen(root, [sys.executable, "-c", "pass"]), 1)

    def test_empty_canonical_file_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            (root / check_gen.CANONICAL_GEN_FILES[2]).write_text("", encoding="utf-8")
            self.assertEqual(check_gen.run_check_gen(root, [sys.executable, "-c", "pass"]), 1)

    def test_passing_ignores_dart_tool_changes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            gen_cmd = [
                sys.executable,
                "-c",
                (
                    "from pathlib import Path; "
                    "p = Path('api/gen/dart/.dart_tool/package_config.json'); "
                    "p.parent.mkdir(parents=True, exist_ok=True); "
                    "p.write_text('{\"configVersion\": 2}')"
                ),
            ]
            self.assertEqual(check_gen.run_check_gen(root, gen_cmd), 0)

    def test_modified_file_drift_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            gen_cmd = [
                sys.executable,
                "-c",
                "from pathlib import Path; Path('api/gen/l10n/reasons.ru.json').write_text('{\"changed\": true}')",
            ]
            self.assertEqual(check_gen.run_check_gen(root, gen_cmd), 1)

    def test_added_file_drift_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            gen_cmd = [
                sys.executable,
                "-c",
                "from pathlib import Path; Path('api/gen/go/engine/v1/extra.pb.go').write_text('package v1')",
            ]
            self.assertEqual(check_gen.run_check_gen(root, gen_cmd), 1)

    def test_deleted_file_drift_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            extra = root / "api/gen/go/engine/v1/stale.pb.go"
            extra.write_text("package v1", encoding="utf-8")
            gen_cmd = [
                sys.executable,
                "-c",
                "from pathlib import Path; Path('api/gen/go/engine/v1/stale.pb.go').unlink()",
            ]
            self.assertEqual(check_gen.run_check_gen(root, gen_cmd), 1)

    def test_failing_gen_command_returns_nonzero(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            self.assertNotEqual(
                check_gen.run_check_gen(root, [sys.executable, "-c", "import sys; sys.exit(2)"]),
                0,
            )

    def test_missing_executable_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_canonical_files(root)
            self.assertEqual(check_gen.run_check_gen(root, ["definitely_nonexistent_make_cmd_xyz"]), 1)


if __name__ == "__main__":
    unittest.main()
