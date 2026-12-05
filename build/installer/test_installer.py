#!/usr/bin/env python3
"""Unit tests asserting Windows v1.0 installer invariants (ADR-007)."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

INSTALLER_DIR = Path(__file__).resolve().parent
if str(INSTALLER_DIR) not in sys.path:
    sys.path.insert(0, str(INSTALLER_DIR))

import make_release_assets  # noqa: E402
import stage_payload  # noqa: E402

ISS_PATH = INSTALLER_DIR / "gungnir-vpn.iss"


class InstallerScriptTests(unittest.TestCase):
    def test_canonical_iss_passes_all_adr007_invariants(self) -> None:
        errors = stage_payload.validate_installer_script(ISS_PATH)
        self.assertEqual(errors, [], f"unexpected installer validation errors: {errors}")

    def test_iss_contains_no_hardcoded_uuids_and_targets_program_files(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertIn("{autopf}\\Gungnir VPN", text)
        self.assertIn("PrivilegesRequired=admin", text)
        self.assertIn("RPWPCCLCSWLOCRRC;;;IU", text)
        self.assertIn("RPWPCCLCSWLOCRRC;;;BU", text)
        self.assertIn('DestDir: "{app}\\bin"', text)
        self.assertIn("runasoriginaluser", text)
        self.assertIn("PrepareToInstall", text)

    def test_rejects_wintun_in_wrong_dir_or_winws_bundled(self) -> None:
        base = ISS_PATH.read_text(encoding="utf-8")

        with tempfile.TemporaryDirectory() as tmp:
            bad_wintun = Path(tmp) / "bad_wintun.iss"
            bad_wintun.write_text(
                base.replace('wintun.dll"; DestDir: "{app}\\bin"', 'wintun.dll"; DestDir: "{app}"'),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_wintun)
            self.assertTrue(any("wintun.dll DestDir" in e for e in errs), errs)

            bad_winws = Path(tmp) / "bad_winws.iss"
            bad_winws.write_text(
                base.replace("[Icons]", 'Source: "winws.exe"; DestDir: "{app}\\zapret"\n\n[Icons]'),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_winws)
            self.assertTrue(any("forbidden DPI bypass binary" in e for e in errs), errs)

            bad_sddl = Path(tmp) / "bad_sddl.iss"
            bad_sddl.write_text(
                base.replace("RPWPCCLCSWLOCRRC;;;IU", "CCLCSWLOCRRC;;;IU"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_sddl)
            self.assertTrue(any("RP (start) and WP (stop)" in e for e in errs), errs)

            bad_dir = Path(tmp) / "bad_dir.iss"
            bad_dir.write_text(
                base.replace("{autopf}\\Gungnir VPN", "{localappdata}\\Gungnir VPN"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_dir)
            self.assertTrue(any("%ProgramFiles%" in e for e in errs), errs)

            bad_elevation = Path(tmp) / "bad_elevation.iss"
            bad_elevation.write_text(
                base.replace(" skipifsilent runasoriginaluser", " skipifsilent"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_elevation)
            self.assertTrue(any("runasoriginaluser" in e for e in errs), errs)

            bad_upgrade_stop = Path(tmp) / "bad_upgrade_stop.iss"
            bad_upgrade_stop.write_text(
                base.split("[Code]", 1)[0],
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_upgrade_stop)
            self.assertTrue(any("PrepareToInstall" in e for e in errs), errs)


class InstallerPayloadStagingTests(unittest.TestCase):
    def _create_valid_inputs(self, root: Path) -> tuple[Path, Path, Path, Path]:
        app_dir = root / "app_release"
        app_dir.mkdir(parents=True, exist_ok=True)
        (app_dir / "gungnir_vpn.exe").write_bytes(b"MZ-app")
        (app_dir / "flutter_windows.dll").write_bytes(b"MZ-flutter")

        src_bin = root / "src_bin"
        src_bin.mkdir(parents=True, exist_ok=True)
        daemon_exe = src_bin / "gungnir-daemon.exe"
        xray_exe = src_bin / "xray.exe"
        wintun_dll = src_bin / "wintun.dll"
        daemon_exe.write_bytes(b"MZ-daemon")
        xray_exe.write_bytes(b"MZ-xray")
        wintun_dll.write_bytes(b"MZ-wintun")
        return app_dir, daemon_exe, xray_exe, wintun_dll

    def test_stage_payload_co_locates_wintun_and_is_idempotent(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            app_dir, daemon_exe, xray_exe, wintun_dll = self._create_valid_inputs(root)
            out_dir = root / "staged"

            # Repeat staging into the same directory succeeds idempotently.
            for _ in range(2):
                staged = stage_payload.stage_installer_payload(app_dir, daemon_exe, xray_exe, wintun_dll, out_dir)
                self.assertEqual(stage_payload.verify_staged_payload(staged), [])
                self.assertTrue((staged / "bin" / "xray.exe").is_file())
                self.assertTrue((staged / "bin" / "wintun.dll").is_file())
                self.assertEqual(stage_payload.find_forbidden_binaries(staged), [])

    def test_rejects_windivert_or_winws_in_payload(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            app_dir, daemon_exe, xray_exe, wintun_dll = self._create_valid_inputs(root)
            (app_dir / "WinDivert64.sys").write_bytes(b"MZ-windivert")

            with self.assertRaises(ValueError):
                stage_payload.stage_installer_payload(app_dir, daemon_exe, xray_exe, wintun_dll, root / "staged")

    def test_rejects_missing_wintun_next_to_xray(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            app_dir, daemon_exe, xray_exe, wintun_dll = self._create_valid_inputs(root)
            out_dir = root / "staged"
            stage_payload.stage_installer_payload(app_dir, daemon_exe, xray_exe, wintun_dll, out_dir)
            (out_dir / "bin" / "wintun.dll").unlink()

            errs = stage_payload.verify_staged_payload(out_dir)
            self.assertTrue(any("wintun.dll" in e for e in errs), errs)

    def test_generate_release_assets_writes_companion_and_sums(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            dist_dir = Path(tmp) / "dist"
            dist_dir.mkdir(parents=True, exist_ok=True)
            installer = dist_dir / "GungnirVPN-Setup-1.0.0.exe"
            installer.write_bytes(b"MZ-test-installer-payload")

            companion, sums, digest = make_release_assets.generate_release_assets(installer)
            self.assertEqual(len(digest), 64)
            expected_line = f"{digest}  GungnirVPN-Setup-1.0.0.exe\n"
            self.assertEqual(companion.name, "GungnirVPN-Setup-1.0.0.exe.sha256")
            self.assertEqual(companion.read_text(encoding="utf-8"), expected_line)
            self.assertEqual(sums.name, "SHA256SUMS.txt")
            self.assertEqual(sums.read_text(encoding="utf-8"), expected_line)


if __name__ == "__main__":
    unittest.main()
