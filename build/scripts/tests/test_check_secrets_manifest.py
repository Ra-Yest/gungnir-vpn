"""Unit tests for Windows application manifest allowlisting in check_secrets.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import check_secrets  # noqa: E402


class CheckSecretsManifestTests(unittest.TestCase):
    def test_allows_standard_windows_supported_os_guids_in_manifest(self) -> None:
        manifest_xml = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1F676C76-80E1-4239-95BB-83D0F6D0DA78}"/>
      <supportedOS Id="{4a2f28e3-53b9-4441-ba9c-d69d4a4a6e38}"/>
      <supportedOS Id="{35138b9a-5d96-4fbd-8e2d-a2440225f93a}"/>
      <supportedOS Id="{e2011457-1546-43c5-a5fe-008deee3d3f0}"/>
    </application>
  </compatibility>
</assembly>
"""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            manifest = root / "app/windows/runner/runner.exe.manifest"
            manifest.parent.mkdir(parents=True)
            manifest.write_text(manifest_xml, encoding="utf-8")
            self.assertEqual(check_secrets.run_check_secrets(root), 0)

    def test_rejects_unknown_uuid_in_manifest(self) -> None:
        manifest_xml = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{123e4567-e89b-12d3-a456-426614174000}"/>
    </application>
  </compatibility>
</assembly>
"""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            manifest = root / "app/windows/runner/runner.exe.manifest"
            manifest.parent.mkdir(parents=True)
            manifest.write_text(manifest_xml, encoding="utf-8")
            self.assertEqual(check_secrets.run_check_secrets(root), 1)

    def test_rejects_other_secrets_in_manifest(self) -> None:
        manifest_xml = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <!-- vless://alice-secret@vpn.example.com:443 -->
</assembly>
"""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            manifest = root / "app/windows/runner/runner.exe.manifest"
            manifest.parent.mkdir(parents=True)
            manifest.write_text(manifest_xml, encoding="utf-8")
            self.assertEqual(check_secrets.run_check_secrets(root), 1)

    def test_rejects_windows_os_guid_outside_manifest(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "diag.log").write_text(
                "user=8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a\n",
                encoding="utf-8",
            )
            self.assertEqual(check_secrets.run_check_secrets(root), 1)


if __name__ == "__main__":
    unittest.main()
