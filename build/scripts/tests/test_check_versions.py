"""Unit tests for build/scripts/check_versions.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
REPO_ROOT = SCRIPTS_DIR.parent.parent
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import check_versions  # noqa: E402


def write_synced_tree(root: Path, version: str = "1.1.1") -> None:
    files: dict[str, str] = {
        "app/pubspec.yaml": f"name: gungnir_vpn\nversion: {version}+4\n",
        "app/lib/core/app_version.dart": f"const String kAppVersion = '{version}';\n",
        "build/installer/gungnir-vpn.iss": f'#define MyAppVersion "{version}"\n',
        "daemon-windows/cmd/gungnir-daemon/main.go": f'const daemonVersion = "{version}"\n',
        "engine/rpc/server.go": f'const (\n\tProtocolVersion uint32 = 1\n\tEngineVersion          = "{version}"\n)\n',
        "engine/update/checker.go": f'const (\n\tdefaultCurrentVersion = "{version}"\n)\n',
        "engine-sim/simulator.go": f'const (\n\tsimEngineVersion = "{version}-sim"\n)\n',
    }
    for rel, content in files.items():
        target = root / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content, encoding="utf-8")


class CheckVersionsTests(unittest.TestCase):
    def test_repo_versions_are_in_sync(self) -> None:
        expected, errors = check_versions.find_version_mismatches(REPO_ROOT)
        self.assertEqual(errors, [], f"Repo version drift detected: {errors}")
        self.assertEqual(expected, "1.2.0")

    def test_synced_temp_tree_passes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_synced_tree(root, "2.3.4")
            self.assertEqual(check_versions.run_check_versions(root), 0)

    def test_each_target_drift_fails(self) -> None:
        for target in check_versions.VERSION_TARGETS:
            with self.subTest(target=target.rel_path):
                with tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    write_synced_tree(root, "1.1.1")
                    target_path = root / target.rel_path
                    target_path.write_text(
                        target_path.read_text(encoding="utf-8").replace("1.1.1", "1.0.0"),
                        encoding="utf-8",
                    )
                    self.assertEqual(check_versions.run_check_versions(root), 1)

    def test_missing_target_file_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_synced_tree(root, "1.1.1")
            (root / "engine/rpc/server.go").unlink()
            self.assertEqual(check_versions.run_check_versions(root), 1)

    def test_missing_or_invalid_pubspec_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_synced_tree(root, "1.1.1")
            (root / "app/pubspec.yaml").write_text("name: gungnir_vpn\n", encoding="utf-8")
            self.assertEqual(check_versions.run_check_versions(root), 1)


if __name__ == "__main__":
    unittest.main()
