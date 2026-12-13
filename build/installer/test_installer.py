#!/usr/bin/env python3
"""Unit tests asserting Windows v1.0 installer invariants (ADR-007)."""

from __future__ import annotations

import re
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

            bad_taskkill = Path(tmp) / "bad_taskkill.iss"
            bad_taskkill.write_text(
                base + '\nprocedure BadKill(); begin Exec(\'taskkill\', \'/IM gungnir_vpn.exe\', \'\', SW_HIDE, ewWaitUntilTerminated, rc); end;\n',
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_taskkill)
            self.assertTrue(any("taskkill" in e for e in errs), errs)

            bad_no_ui_exit = Path(tmp) / "bad_no_ui_exit.iss"
            bad_no_ui_exit.write_text(
                base.replace("GungnirVPN.Runner.Exit.v1", "RemovedExitMsg"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_ui_exit)
            self.assertTrue(any("GungnirVPN.Runner.Exit.v1" in e for e in errs), errs)

            bad_no_path_check = Path(tmp) / "bad_no_path_check.iss"
            bad_no_path_check.write_text(
                base.replace("QueryFullProcessImageNameW", "IgnoredPathCheck"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_path_check)
            self.assertTrue(any("QueryFullProcessImageNameW" in e for e in errs), errs)

            bad_no_running_verify = Path(tmp) / "bad_no_running_verify.iss"
            bad_no_running_verify.write_text(
                base.replace("4  RUNNING", "SKIP_VERIFY"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_running_verify)
            self.assertTrue(any("4  RUNNING" in e for e in errs), errs)

            bad_no_uninstall_cleanup = Path(tmp) / "bad_no_uninstall_cleanup.iss"
            bad_no_uninstall_cleanup.write_text(
                base.replace("CurUninstallStepChanged", "DisabledUninstallHook"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_uninstall_cleanup)
            self.assertTrue(any("CurUninstallStepChanged" in e for e in errs), errs)

            bad_unchecked_config = Path(tmp) / "bad_unchecked_config.iss"
            bad_unchecked_config.write_text(
                base.replace(
                    "[UninstallRun]",
                    'Filename: "{sys}\\sc.exe"; Parameters: "config {#MyServiceName} binPath= ""\\"{app}\\{#MyDaemonExeName}\\""""; Flags: runhidden waituntilterminated\n\n[UninstallRun]',
                ),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_unchecked_config)
            self.assertTrue(any("unchecked sc.exe config" in e for e in errs), errs)

            bad_ungated_start = Path(tmp) / "bad_ungated_start.iss"
            ungated_start_text = base.replace(
                'Filename: "{sys}\\sc.exe"; Parameters: "start {#MyServiceName}"; Flags: runhidden waituntilterminated; StatusMsg: "Starting {#MyServiceDisplayName}..."; Check: ShouldStartDaemonService',
                'Filename: "{sys}\\sc.exe"; Parameters: "start {#MyServiceName}"; Flags: runhidden waituntilterminated; StatusMsg: "Starting {#MyServiceDisplayName}..."',
            )
            self.assertNotEqual(ungated_start_text, base)
            bad_ungated_start.write_text(ungated_start_text, encoding="utf-8")
            errs = stage_payload.validate_installer_script(bad_ungated_start)
            self.assertTrue(any("sc.exe start" in e for e in errs), errs)

            bad_no_config_verify = Path(tmp) / "bad_no_config_verify.iss"
            bad_no_config_verify.write_text(
                base.replace("ConfiguredServiceMatchesPath", "SkippedPathVerify"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_config_verify)
            self.assertTrue(any("ConfiguredServiceMatchesPath" in e for e in errs), errs)

            bad_no_pid_path_verify = Path(tmp) / "bad_no_pid_path_verify.iss"
            bad_no_pid_path_verify.write_text(
                base.replace("QueryServiceStatusEx", "SkippedStatusEx"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_pid_path_verify)
            self.assertTrue(any("QueryServiceStatusEx" in e for e in errs), errs)

            bad_no_custom_exit_code = Path(tmp) / "bad_no_custom_exit_code.iss"
            bad_no_custom_exit_code.write_text(
                base.replace("function GetCustomSetupExitCode", "function RemovedExitCode"),
                encoding="utf-8",
            )
            errs = stage_payload.validate_installer_script(bad_no_custom_exit_code)
            self.assertTrue(any("GetCustomSetupExitCode" in e for e in errs), errs)

    def _strip_pascal_comments(self, pascal_code: str) -> str:
        no_brace = re.sub(r"\{[^}]*\}", " ", pascal_code)
        return re.sub(r"//[^\r\n]*", "", no_brace)

    def _extract_pascal_routine(self, text: str, name: str) -> str:
        match = re.search(
            rf"(?im)^\s*(?:procedure|function)\s+{re.escape(name)}\b",
            text,
        )
        self.assertIsNotNone(match, f"missing Pascal routine: {name}")
        assert match is not None
        tail = text[match.start():]
        next_routine = re.search(
            r"(?im)^\s*(?:procedure|function)\s+[A-Za-z0-9_]+\b",
            tail[len(match.group(0)):],
        )
        if next_routine is None:
            return tail
        return tail[: len(match.group(0)) + next_routine.start()]

    def _extract_if_block(self, routine_body: str, condition_substring: str) -> str:
        idx = routine_body.find(condition_substring)
        self.assertNotEqual(idx, -1, f"missing condition {condition_substring!r}")
        begin_match = re.search(r"\bbegin\b", routine_body[idx:], re.IGNORECASE)
        self.assertIsNotNone(begin_match, f"missing 'begin' after {condition_substring!r}")
        assert begin_match is not None
        pos = idx + begin_match.end()
        depth = 1
        token_re = re.compile(r"\b(begin|end)\b", re.IGNORECASE)
        for tok in token_re.finditer(routine_body, pos):
            word = tok.group(1).lower()
            if word == "begin":
                depth += 1
            elif word == "end":
                depth -= 1
                if depth == 0:
                    return routine_body[idx : tok.end()]
        self.fail(f"unterminated begin/end block for {condition_substring!r}")
        return ""

    def _validate_failure_flag_branches(self, text: str) -> list[str]:
        errors: list[str] = []
        try:
            verify_proc = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "VerifyAndEnsureDaemonRunning")
            )
        except AssertionError as exc:
            return [str(exc)]

        for cond, label in (
            ("if (not QueryServiceExists(QueryCode)) or (QueryCode = 1060) then", "missing-service branch"),
            ("if not ConfiguredServiceMatchesPath(DaemonPath, ActualBinPath) then", "path-mismatch branch"),
            ("if not RunningStable then", "start-timeout branch"),
        ):
            try:
                block = self._extract_if_block(verify_proc, cond)
            except AssertionError as exc:
                errors.append(str(exc))
                continue
            if not re.search(r"\bDaemonVerificationFailed\s*:=\s*True\s*;", block):
                errors.append(f"{label} does not set DaemonVerificationFailed := True")
        return errors

    def _validate_silent_nonzero_exit_contract(self, text: str) -> list[str]:
        errors = self._validate_failure_flag_branches(text)
        try:
            exit_fn = self._extract_pascal_routine(text, "GetCustomSetupExitCode")
        except AssertionError as exc:
            return errors + [str(exc)]
        if not re.search(
            r"if\s+DaemonVerificationFailed\s+then\s+Result\s*:=\s*[1-9]\d*",
            exit_fn,
            re.IGNORECASE | re.DOTALL,
        ):
            errors.append("GetCustomSetupExitCode must return non-zero when DaemonVerificationFailed is True")
        if not re.search(
            r"if\s+UiStopFailed\s+then\s+Result\s*:=\s*[1-9]\d*",
            exit_fn,
            re.IGNORECASE | re.DOTALL,
        ):
            errors.append("GetCustomSetupExitCode must return non-zero when UiStopFailed is True")
        return errors

    def _validate_ui_launch_blocked_contract(self, text: str) -> list[str]:
        errors = self._validate_failure_flag_branches(text)
        _, expanded = stage_payload._resolve_iss_defines(text)
        sections = stage_payload._split_sections(expanded)
        run_entries = [stage_payload._parse_kv_entry(line) for line in sections.get("run", [])]
        ui_entries = [e for e in run_entries if "gungnir_vpn.exe" in e.get("filename", "").lower()]
        if not ui_entries:
            errors.append("[Run] missing gungnir_vpn.exe launch entry")
        else:
            for entry in ui_entries:
                if entry.get("check", "").lower() != "shouldlaunchuiafterinstall":
                    errors.append("[Run] gungnir_vpn.exe launch must set Check: ShouldLaunchUiAfterInstall")

        try:
            launch_fn = self._extract_pascal_routine(text, "ShouldLaunchUiAfterInstall")
        except AssertionError as exc:
            return errors + [str(exc)]
        if not re.search(r"Result\s*:=\s*not\s+DaemonVerificationFailed\s*;", launch_fn, re.IGNORECASE):
            errors.append("ShouldLaunchUiAfterInstall must return not DaemonVerificationFailed")
        if not re.search(r"if\s+UiStopFailed\s+then\s+Result\s*:=\s*False\s*;", launch_fn, re.IGNORECASE | re.DOTALL):
            errors.append("ShouldLaunchUiAfterInstall must block launch when UiStopFailed is True")

        try:
            step_proc = self._extract_pascal_routine(text, "CurStepChanged")
        except AssertionError as exc:
            return errors + [str(exc)]
        if "VerifyAndEnsureDaemonRunning" not in step_proc or "ssPostInstall" not in step_proc:
            errors.append("CurStepChanged(ssPostInstall) must run VerifyAndEnsureDaemonRunning")
        return errors

    def _validate_multi_dir_ui_stop_contract(self, text: str) -> list[str]:
        errors: list[str] = []
        try:
            init_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "InitializeSetup")
            )
            prev_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "GetTrustedPreviousInstallDir")
            )
            stop_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "StopRunningUI")
            )
            close_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "CloseMatchedUiWindows")
            )
        except AssertionError as exc:
            return [str(exc)]

        if "GetTrustedPreviousInstallDir" not in init_fn:
            errors.append("InitializeSetup must capture GetTrustedPreviousInstallDir before HKLM overwrite")
        if "PreviousInstallDirCaptured" not in prev_fn or "SavedPreviousInstallDir" not in prev_fn:
            errors.append("GetTrustedPreviousInstallDir must cache SavedPreviousInstallDir before HKLM overwrite")
        if "HKLM64" not in prev_fn and "HKEY_LOCAL_MACHINE" not in prev_fn:
            errors.append("GetTrustedPreviousInstallDir must read only trusted HKLM registry")
        for untrusted in ("HKCU", "HKEY_CURRENT_USER", "HKA"):
            if re.search(rf"\b{untrusted}\b", prev_fn, re.IGNORECASE):
                errors.append(f"GetTrustedPreviousInstallDir must not read untrusted hive {untrusted}")
        if "GetTrustedPreviousInstallDir" not in stop_fn:
            errors.append("StopRunningUI must include previous install directory from GetTrustedPreviousInstallDir")
        if "MatchesTargetExePath" not in close_fn:
            errors.append("CloseMatchedUiWindows must match against all target exe paths")
        if not re.search(r"for\s+I\s*:=\s*0\s+to\s+GetArrayLength\(TargetExePaths\).*WaitForFileUnlock\(TargetExePaths\[I\]", stop_fn, re.DOTALL):
            errors.append("StopRunningUI must WaitForFileUnlock for every target UI path")
        return errors

    def _validate_upgrade_ui_lock_and_stop_pending_contract(self, text: str) -> list[str]:
        errors: list[str] = []
        try:
            prepare_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "PrepareToInstall")
            )
            acquire_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "AcquireUiInstallLock")
            )
            stop_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "StopRunningUI")
            )
            step_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "CurStepChanged")
            )
            drain_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "DrainWaitingUiAfterLockRelease")
            )
            launch_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "ShouldLaunchUiAfterInstall")
            )
            deinit_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "DeinitializeSetup")
            )
        except AssertionError as exc:
            return [str(exc)]

        stop1_idx = prepare_fn.find("StopRunningUI(")
        lock_idx = prepare_fn.find("AcquireUiInstallLock(")
        svc_idx = prepare_fn.find("StopExistingService(")
        stop2_idx = prepare_fn.find("StopRunningUI(", svc_idx) if svc_idx != -1 else -1

        if stop1_idx == -1 or lock_idx == -1 or svc_idx == -1:
            errors.append("PrepareToInstall must call StopRunningUI, AcquireUiInstallLock, and StopExistingService")
        else:
            if not (stop1_idx < lock_idx < svc_idx):
                errors.append("PrepareToInstall must acquire UI install lock after initial StopRunningUI and before StopExistingService")
            if stop2_idx == -1:
                errors.append("PrepareToInstall must re-run StopRunningUI after StopExistingService for legacy UI restarts during STOP_PENDING")

        if "CreateMutexW" not in acquire_fn or "UI_SINGLE_INSTANCE_MUTEX_NAME" not in acquire_fn:
            errors.append("AcquireUiInstallLock must acquire UI_SINGLE_INSTANCE_MUTEX_NAME via CreateMutexW")
        if "StopRunningUI(" not in acquire_fn:
            errors.append("AcquireUiInstallLock must close racing UI instances via StopRunningUI")

        unlock_match = re.search(r"WaitForFileUnlock\(TargetExePaths\[I\],\s*(\d+)\)", stop_fn)
        if not unlock_match or int(unlock_match.group(1)) < 9000:
            errors.append("StopRunningUI WaitForFileUnlock timeout must exceed SingleInstanceGuard 8000ms timeout")

        if "StopRunningUI(" not in step_fn:
            errors.append("CurStepChanged(ssPostInstall) must re-check StopRunningUI")
        if not re.search(r"if\s+not\s+StopRunningUI\(.*\)\s+then.*UiStopFailed\s*:=\s*True", step_fn, re.IGNORECASE | re.DOTALL):
            errors.append("CurStepChanged(ssPostInstall) must set UiStopFailed := True on StopRunningUI error")

        if "StopRunningUI(" not in drain_fn or "OpenMutexW" not in drain_fn or "ERROR_FILE_NOT_FOUND" not in drain_fn:
            errors.append("DrainWaitingUiAfterLockRelease must stop waiting UI and verify mutex removal")

        pre_launch_stop_idx = launch_fn.find("StopRunningUI(")
        release_idx = launch_fn.find("ReleaseUiInstallLock(")
        drain_idx = launch_fn.find("DrainWaitingUiAfterLockRelease(")
        if pre_launch_stop_idx == -1:
            errors.append("ShouldLaunchUiAfterInstall must re-run StopRunningUI before launching new UI")
        if release_idx == -1:
            errors.append("ShouldLaunchUiAfterInstall must call ReleaseUiInstallLock")
        if pre_launch_stop_idx != -1 and release_idx != -1 and pre_launch_stop_idx > release_idx:
            errors.append("ShouldLaunchUiAfterInstall must call StopRunningUI before ReleaseUiInstallLock")
        if drain_idx == -1 or (release_idx != -1 and drain_idx < release_idx):
            errors.append("ShouldLaunchUiAfterInstall must call DrainWaitingUiAfterLockRelease after ReleaseUiInstallLock")
        if not re.search(r"UiStopFailed\s*:=\s*True\s*;\s*Result\s*:=\s*False\s*;", launch_fn, re.IGNORECASE | re.DOTALL):
            errors.append("ShouldLaunchUiAfterInstall must set UiStopFailed := True and Result := False on UI stop failure")

        if "ReleaseUiInstallLock(" not in deinit_fn:
            errors.append("DeinitializeSetup must release UI install lock")
        if "DrainWaitingUiAfterLockRelease(" not in deinit_fn:
            errors.append("DeinitializeSetup must drain waiting UI if PostInstallReached with held lock")
        return errors

    def test_iss_enforces_config_verification_pid_path_and_nonzero_exit_code(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertIn("function ConfigureDaemonService(): Boolean;", text)
        self.assertIn("function ConfiguredServiceMatchesPath(", text)
        self.assertIn("function IsServiceRunningExpectedBinary(", text)
        self.assertIn("function GetCustomSetupExitCode: Integer;", text)
        self.assertIn("Check: ShouldContinueServiceSetup", text)
        self.assertIn("Result := 1", text)

    def test_iss_returns_nonzero_silent_exit_code_on_missing_service_and_start_timeout(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_silent_nonzero_exit_contract(text), [])

        # Removing DaemonVerificationFailed := True from missing-service branch must be caught.
        mutated_missing = text.replace(
            "    DaemonVerificationFailed := True;\n    DetailMsg := 'Service {#MyServiceDisplayName}",
            "    DetailMsg := 'Service {#MyServiceDisplayName}",
        )
        self.assertNotEqual(mutated_missing, text)
        errs_missing = self._validate_silent_nonzero_exit_contract(mutated_missing)
        self.assertTrue(any("missing-service" in e for e in errs_missing), errs_missing)

        # Removing DaemonVerificationFailed := True from start-timeout branch must be caught.
        mutated_timeout = text.replace(
            "    DaemonVerificationFailed := True;\n    SelfTestCode := -1;",
            "    SelfTestCode := -1;",
        )
        self.assertNotEqual(mutated_timeout, text)
        errs_timeout = self._validate_silent_nonzero_exit_contract(mutated_timeout)
        self.assertTrue(any("start-timeout" in e for e in errs_timeout), errs_timeout)

        # Returning 0 when DaemonVerificationFailed is True must be caught.
        mutated_exit = text.replace("if DaemonVerificationFailed then\n    Result := 1", "if DaemonVerificationFailed then\n    Result := 0")
        self.assertNotEqual(mutated_exit, text)
        errs_exit = self._validate_silent_nonzero_exit_contract(mutated_exit)
        self.assertTrue(any("GetCustomSetupExitCode" in e for e in errs_exit), errs_exit)

    def test_iss_blocks_ui_launch_on_missing_service_and_start_timeout(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_ui_launch_blocked_contract(text), [])

        # Removing Check: ShouldLaunchUiAfterInstall from [Run] must be caught.
        mutated_run = text.replace("; Check: ShouldLaunchUiAfterInstall", "")
        self.assertNotEqual(mutated_run, text)
        errs_run = self._validate_ui_launch_blocked_contract(mutated_run)
        self.assertTrue(any("ShouldLaunchUiAfterInstall" in e for e in errs_run), errs_run)

        # Forcing ShouldLaunchUiAfterInstall to True must be caught.
        mutated_fn = text.replace("Result := not DaemonVerificationFailed;", "Result := True;")
        self.assertNotEqual(mutated_fn, text)
        errs_fn = self._validate_ui_launch_blocked_contract(mutated_fn)
        self.assertTrue(any("ShouldLaunchUiAfterInstall" in e for e in errs_fn), errs_fn)

        # Deleting flag assignment in missing-service or start-timeout branch must be caught.
        mutated_missing = text.replace(
            "    DaemonVerificationFailed := True;\n    DetailMsg := 'Service {#MyServiceDisplayName}",
            "    DetailMsg := 'Service {#MyServiceDisplayName}",
        )
        self.assertTrue(any("missing-service" in e for e in self._validate_ui_launch_blocked_contract(mutated_missing)))

        mutated_timeout = text.replace(
            "    DaemonVerificationFailed := True;\n    SelfTestCode := -1;",
            "    SelfTestCode := -1;",
        )
        self.assertTrue(any("start-timeout" in e for e in self._validate_ui_launch_blocked_contract(mutated_timeout)))

    def test_iss_stops_ui_from_both_current_and_trusted_previous_dir(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_multi_dir_ui_stop_contract(text), [])

        mutated_hkcu = text.replace("RegQueryStringValue(HKLM64,", "RegQueryStringValue(HKCU,")
        self.assertNotEqual(mutated_hkcu, text)
        errs_hkcu = self._validate_multi_dir_ui_stop_contract(mutated_hkcu)
        self.assertTrue(any("HKCU" in e or "HKLM" in e for e in errs_hkcu), errs_hkcu)

        mutated_no_prev = text.replace("PrevInstallDir := GetTrustedPreviousInstallDir();", "PrevInstallDir := '';")
        self.assertNotEqual(mutated_no_prev, text)
        errs_no_prev = self._validate_multi_dir_ui_stop_contract(mutated_no_prev)
        self.assertTrue(any("GetTrustedPreviousInstallDir" in e for e in errs_no_prev), errs_no_prev)

    def test_iss_blocks_ui_restart_during_stop_pending_and_rechecks_legacy_ui(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_upgrade_ui_lock_and_stop_pending_contract(text), [])
        self.assertIn("UI_SINGLE_INSTANCE_MUTEX_NAME = 'Local\\GungnirVPN.UI.SingleInstance.Mutex';", text)

        mutated_no_lock = text.replace("  if not AcquireUiInstallLock(ErrMsg) then\n", "  if False then\n")
        self.assertNotEqual(mutated_no_lock, text)
        errs_no_lock = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_no_lock)
        self.assertTrue(any("AcquireUiInstallLock" in e for e in errs_no_lock), errs_no_lock)

        mutated_no_post_stop = text.replace(
            "  if not StopExistingService(ErrMsg) then\n"
            "  begin\n"
            "    ReleaseUiInstallLock();\n"
            "    Result := ErrMsg;\n"
            "    Exit;\n"
            "  end;\n"
            "  { Re-check both A and B after service stop (accounts for legacy UI builds without mutex lock during STOP_PENDING). }\n"
            "  if not StopRunningUI(ErrMsg) then",
            "  if not StopExistingService(ErrMsg) then\n"
            "  begin\n"
            "    ReleaseUiInstallLock();\n"
            "    Result := ErrMsg;\n"
            "    Exit;\n"
            "  end;\n"
            "  if False then",
        )
        self.assertNotEqual(mutated_no_post_stop, text)
        errs_no_post_stop = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_no_post_stop)
        self.assertTrue(any("after StopExistingService" in e for e in errs_no_post_stop), errs_no_post_stop)

        mutated_no_pre_launch_stop = text.replace(
            "    { Close any legacy UI from A or B before releasing the mutex for B. }\n"
            "    if not StopRunningUI(ErrMsg) then\n"
            "    begin\n"
            "      UiStopFailed := True;\n"
            "      Result := False;\n"
            "      Log('Pre-launch UI stop error: ' + ErrMsg);\n"
            "      SuppressibleMsgBox(ErrMsg, mbCriticalError, MB_OK, IDOK);\n"
            "      ReleaseUiInstallLock();\n"
            "      Exit;\n"
            "    end;",
            "    Log('skipped');",
        )
        self.assertNotEqual(mutated_no_pre_launch_stop, text)
        errs_pre_launch = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_no_pre_launch_stop)
        self.assertTrue(any("ShouldLaunchUiAfterInstall" in e for e in errs_pre_launch), errs_pre_launch)

        mutated_no_release = text.replace(
            "  HadInstallLock := UiInstallMutex <> 0;\n  ReleaseUiInstallLock();",
            "  HadInstallLock := False;",
        )
        self.assertNotEqual(mutated_no_release, text)
        errs_no_release = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_no_release)
        self.assertTrue(any("UI install lock" in e for e in errs_no_release), errs_no_release)

    def test_iss_preserves_previous_dir_a_through_hklm_overwrite_and_blocks_b_on_stop_error(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_multi_dir_ui_stop_contract(text), [])
        self.assertEqual(self._validate_upgrade_ui_lock_and_stop_pending_contract(text), [])
        self.assertEqual(self._validate_silent_nonzero_exit_contract(text), [])

        mutated_no_cache = text.replace("  if PreviousInstallDirCaptured then", "  if False then")
        self.assertNotEqual(mutated_no_cache, text)
        mutated_no_cache = mutated_no_cache.replace("PreviousInstallDirCaptured", "RemovedCacheFlag")
        errs_cache = self._validate_multi_dir_ui_stop_contract(mutated_no_cache)
        self.assertTrue(any("SavedPreviousInstallDir" in e for e in errs_cache), errs_cache)

        mutated_no_init_capture = text.replace(
            "  GetTrustedPreviousInstallDir();\n  Result := True;",
            "  Result := True;",
        )
        self.assertNotEqual(mutated_no_init_capture, text)
        errs_init = self._validate_multi_dir_ui_stop_contract(mutated_no_init_capture)
        self.assertTrue(any("InitializeSetup" in e for e in errs_init), errs_init)

        mutated_post_warn_only = text.replace(
            "    if not StopRunningUI(ErrMsg) then\n"
            "    begin\n"
            "      UiStopFailed := True;\n"
            "      Log('Post-install UI stop error: ' + ErrMsg);\n"
            "      if not DaemonVerificationFailed then\n"
            "        SuppressibleMsgBox(ErrMsg, mbCriticalError, MB_OK, IDOK);\n"
            "    end;",
            "    if not StopRunningUI(ErrMsg) then\n      Log('Post-install UI stop warning: ' + ErrMsg);",
        )
        self.assertNotEqual(mutated_post_warn_only, text)
        errs_post = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_post_warn_only)
        self.assertTrue(any("ssPostInstall" in e for e in errs_post), errs_post)

        mutated_no_drain = text.replace(
            "    if not DrainWaitingUiAfterLockRelease(ErrMsg) then",
            "    if False then",
        )
        self.assertNotEqual(mutated_no_drain, text)
        errs_drain = self._validate_upgrade_ui_lock_and_stop_pending_contract(mutated_no_drain)
        self.assertTrue(any("DrainWaitingUiAfterLockRelease" in e for e in errs_drain), errs_drain)

        mutated_zero_exit_on_ui_fail = text.replace(
            "  else if UiStopFailed then\n    Result := 1;",
            "  else if UiStopFailed then\n    Result := 0;",
        )
        self.assertNotEqual(mutated_zero_exit_on_ui_fail, text)
        errs_exit = self._validate_silent_nonzero_exit_contract(mutated_zero_exit_on_ui_fail)
        self.assertTrue(any("UiStopFailed" in e for e in errs_exit), errs_exit)

    def test_upgrade_model_hklm_a_to_b_with_waiting_old_ui_and_close_failure(self) -> None:
        dir_a = r"C:\Program Files\Gungnir VPN"
        dir_b = r"D:\Apps\Gungnir VPN"
        exe_a = dir_a + r"\gungnir_vpn.exe"
        exe_b = dir_b + r"\gungnir_vpn.exe"

        class UpgradeModel:
            def __init__(self, *, cache_prev_dir: bool = True) -> None:
                # Simulated HKLM64\...\Uninstall\GungnirVPN_is1 (no real registry access).
                self.hklm_uninstall = {
                    "Inno Setup: App Path": dir_a,
                    "InstallLocation": dir_a,
                }
                self.app_dir = dir_b
                self.cache_prev_dir = cache_prev_dir
                self.saved_prev_dir: str | None = None
                self.ui_mutex_owner: str | None = None
                self.running_windows: list[dict[str, object]] = []
                self.waiting_ui: list[dict[str, object]] = []
                self.stopped_paths: list[str] = []
                self.daemon_failed = False
                self.ui_stop_failed = False
                self.launched_b = False

            def get_trusted_previous_install_dir(self) -> str:
                if self.cache_prev_dir and self.saved_prev_dir is not None:
                    return self.saved_prev_dir
                val = self.hklm_uninstall.get("Inno Setup: App Path") or self.hklm_uninstall.get("InstallLocation", "")
                if self.cache_prev_dir and self.saved_prev_dir is None:
                    self.saved_prev_dir = val
                return val

            def stop_running_ui(self) -> bool:
                targets = {exe_b.lower()}
                prev_dir = self.get_trusted_previous_install_dir()
                if prev_dir:
                    targets.add((prev_dir + r"\gungnir_vpn.exe").lower())

                remaining: list[dict[str, object]] = []
                for proc in self.running_windows:
                    path = str(proc["exe"]).lower()
                    if path in targets:
                        if not bool(proc.get("closable", True)):
                            remaining.append(proc)
                            self.running_windows = remaining + [
                                p for p in self.running_windows if p is not proc and p not in remaining
                            ]
                            return False
                        self.stopped_paths.append(str(proc["exe"]))
                        if self.ui_mutex_owner == proc["name"]:
                            self.release_ui_mutex()
                    else:
                        remaining.append(proc)
                self.running_windows = remaining
                return True

            def release_ui_mutex(self) -> None:
                self.ui_mutex_owner = None
                if self.waiting_ui:
                    waiter = self.waiting_ui.pop(0)
                    self.ui_mutex_owner = str(waiter["name"])
                    self.running_windows.append(waiter)

            def run_upgrade(
                self,
                *,
                post_install_ui: dict[str, object] | None = None,
                waiting_old_ui: dict[str, object] | None = None,
            ) -> tuple[bool, int]:
                self.get_trusted_previous_install_dir()  # InitializeSetup
                if not self.stop_running_ui():  # PrepareToInstall
                    return False, 1
                self.ui_mutex_owner = "installer"

                if waiting_old_ui is not None:
                    # Old UI A launched mid-install; blocks on mutex with no window yet.
                    self.waiting_ui.append(waiting_old_ui)

                # [Files] + HKLM uninstall overwrite from A to B.
                self.hklm_uninstall["Inno Setup: App Path"] = self.app_dir
                self.hklm_uninstall["InstallLocation"] = self.app_dir

                if post_install_ui is not None:
                    self.running_windows.append(post_install_ui)

                # CurStepChanged(ssPostInstall): service verification + StopRunningUI.
                if not self.stop_running_ui():
                    self.ui_stop_failed = True

                # ShouldLaunchUiAfterInstall
                should_launch = (not self.daemon_failed) and (not self.ui_stop_failed)
                if should_launch:
                    if not self.stop_running_ui():
                        self.ui_stop_failed = True
                        self.release_ui_mutex()
                        should_launch = False
                    else:
                        self.release_ui_mutex()
                        drained = False
                        for _ in range(10):
                            if not self.stop_running_ui():
                                self.ui_stop_failed = True
                                break
                            if self.ui_mutex_owner is None:
                                drained = True
                                break
                        if not drained:
                            self.ui_stop_failed = True
                            should_launch = False
                else:
                    self.release_ui_mutex()

                if should_launch and self.ui_mutex_owner is None:
                    self.launched_b = True
                exit_code = 1 if (self.daemon_failed or self.ui_stop_failed) else 0
                return self.launched_b, exit_code

        # 1. Fixed flow: HKLM overwritten A->B, UI A restarts during service check AND waiting A wakes on mutex release.
        fixed = UpgradeModel(cache_prev_dir=True)
        fixed.running_windows.append({"name": "old_a_initial", "exe": exe_a, "closable": True})
        launched, rc = fixed.run_upgrade(
            post_install_ui={"name": "old_a_during_service_check", "exe": exe_a, "closable": True},
            waiting_old_ui={"name": "old_a_waiting_mutex", "exe": exe_a, "closable": True},
        )
        self.assertTrue(launched)
        self.assertEqual(rc, 0)
        self.assertEqual(fixed.hklm_uninstall["InstallLocation"], dir_b)
        self.assertEqual(
            fixed.stopped_paths,
            [exe_a, exe_a, exe_a],
        )

        # 2. Regression check: without caching A before HKLM overwrite, post-overwrite StopRunningUI misses waiting A.
        unfixed = UpgradeModel(cache_prev_dir=False)
        launched_reg, rc_reg = unfixed.run_upgrade(
            waiting_old_ui={"name": "old_a_waiting_mutex", "exe": exe_a, "closable": True},
        )
        self.assertFalse(launched_reg)
        self.assertEqual(rc_reg, 1)
        self.assertEqual(unfixed.ui_mutex_owner, "old_a_waiting_mutex")

        # 3. Close failure during ssPostInstall (service verification phase) blocks launch of B and returns error.
        post_fail = UpgradeModel(cache_prev_dir=True)
        launched_pf, rc_pf = post_fail.run_upgrade(
            post_install_ui={"name": "stuck_a", "exe": exe_a, "closable": False},
        )
        self.assertFalse(launched_pf)
        self.assertEqual(rc_pf, 1)

        # 4. Close failure during mutex-release drain blocks launch of B and returns error.
        drain_fail = UpgradeModel(cache_prev_dir=True)
        launched_df, rc_df = drain_fail.run_upgrade(
            waiting_old_ui={"name": "stuck_waiter_a", "exe": exe_a, "closable": False},
        )
        self.assertFalse(launched_df)
        self.assertEqual(rc_df, 1)

    def test_iss_runner_control_contract_matches_cpp_header(self) -> None:
        iss_text = ISS_PATH.read_text(encoding="utf-8")
        runner_header = (
            INSTALLER_DIR.parents[1] / "app" / "windows" / "runner" / "single_instance.h"
        ).read_text(encoding="utf-8")

        for token in (
            "GungnirVPN.Runner.ControlWindow",
            "GungnirVPN.Runner.Exit.v1",
        ):
            self.assertIn(token, iss_text)
            self.assertIn(token, runner_header)
        self.assertIn(r"Local\GungnirVPN.UI.SingleInstance.Mutex", iss_text)
        self.assertIn(r"Local\\GungnirVPN.UI.SingleInstance.Mutex", runner_header)
        self.assertIn("RUNNER_CMD_EXIT = 2;", iss_text)
        self.assertIn("kCmdExit = 2;", runner_header)

    def _validate_daemon_self_test_contract(self, text: str) -> list[str]:
        errors: list[str] = []
        _, expanded = stage_payload._resolve_iss_defines(text)
        sections = stage_payload._split_sections(expanded)
        run_entries = [stage_payload._parse_kv_entry(line) for line in sections.get("run", [])]

        for entry in run_entries:
            params = entry.get("parameters", "").lower()
            fn = entry.get("filename", "").lower()
            if "--self-test" in params or "--self-test" in fn:
                errors.append("[Run] must not invoke --self-test directly because [Run] ignores exit codes")

        start_entries = [
            e
            for e in run_entries
            if "sc.exe" in e.get("filename", "").lower()
            and re.search(r"(?:^|\s)start\s+gungnirvpndaemon(?:\s|$)", e.get("parameters", "").lower())
        ]
        if not start_entries:
            errors.append("[Run] missing sc.exe start GungnirVPNDaemon entry")
        else:
            for entry in start_entries:
                if entry.get("check", "").lower() != "shouldstartdaemonservice":
                    errors.append("[Run] sc.exe start GungnirVPNDaemon must use Check: ShouldStartDaemonService")

        try:
            gate_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "ShouldStartDaemonService")
            )
            self_test_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "VerifyDaemonSelfTest")
            )
            verify_fn = self._strip_pascal_comments(
                self._extract_pascal_routine(text, "VerifyAndEnsureDaemonRunning")
            )
        except AssertionError as exc:
            return errors + [str(exc)]

        if "ShouldContinueServiceSetup" not in gate_fn or "VerifyDaemonSelfTest" not in gate_fn:
            errors.append("ShouldStartDaemonService must check ShouldContinueServiceSetup and VerifyDaemonSelfTest")

        if "if DaemonVerificationFailed then" not in self_test_fn:
            errors.append("VerifyDaemonSelfTest must bail out immediately when DaemonVerificationFailed is True")
        if "--self-test --xray-bin" not in self_test_fn or "Exec(" not in self_test_fn:
            errors.append("VerifyDaemonSelfTest must execute daemon --self-test via Exec")

        try:
            exec_block = self._extract_if_block(self_test_fn, "if not Exec(")
        except AssertionError as exc:
            errors.append(str(exc))
            exec_block = ""
        if exec_block:
            if not re.search(r"\bDaemonVerificationFailed\s*:=\s*True\s*;", exec_block):
                errors.append("VerifyDaemonSelfTest Exec-failure branch must set DaemonVerificationFailed := True")
            if not re.search(r"\bDaemonFailureMessage\s*:=\s*'", exec_block) or "Log(DaemonFailureMessage)" not in exec_block:
                errors.append("VerifyDaemonSelfTest Exec-failure branch must record and log diagnostic DaemonFailureMessage")

        try:
            code_block = self._extract_if_block(self_test_fn, "if SelfTestCode <> 0 then")
        except AssertionError as exc:
            errors.append(str(exc))
            code_block = ""
        if code_block:
            if not re.search(r"\bDaemonVerificationFailed\s*:=\s*True\s*;", code_block):
                errors.append("VerifyDaemonSelfTest non-zero exit-code branch must set DaemonVerificationFailed := True")
            if (
                not re.search(r"\bDaemonFailureMessage\s*:=", code_block)
                or "IntToStr(SelfTestCode)" not in code_block
                or "Log(DaemonFailureMessage)" not in code_block
            ):
                errors.append("VerifyDaemonSelfTest non-zero exit-code branch must log diagnostic DaemonFailureMessage with exit code")

        try:
            early_guard = self._extract_if_block(verify_fn, "if DaemonVerificationFailed then")
        except AssertionError as exc:
            errors.append(str(exc))
            early_guard = ""
        if early_guard:
            if "SuppressibleMsgBox(DaemonFailureMessage" not in early_guard or "Log(DaemonFailureMessage)" not in early_guard:
                errors.append("VerifyAndEnsureDaemonRunning early DaemonVerificationFailed guard must log and display DaemonFailureMessage")
            if not re.search(r"\bExit\s*;", early_guard):
                errors.append("VerifyAndEnsureDaemonRunning must Exit immediately when DaemonVerificationFailed is True")
            guard_pos = verify_fn.find("if DaemonVerificationFailed then")
            loop_pos = verify_fn.find("for Attempts := 1 to 80 do")
            if loop_pos != -1 and guard_pos > loop_pos:
                errors.append("VerifyAndEnsureDaemonRunning DaemonVerificationFailed guard must precede retry loop")

        errors.extend(self._validate_ui_launch_blocked_contract(text))
        errors.extend(self._validate_silent_nonzero_exit_contract(text))
        return errors

    def test_iss_verifies_daemon_self_test_before_service_start_and_handles_failures(self) -> None:
        text = ISS_PATH.read_text(encoding="utf-8")
        self.assertEqual(self._validate_daemon_self_test_contract(text), [])

        # 1. Re-introducing an unchecked [Run] --self-test entry must be caught.
        mutated_run_selftest = text.replace(
            '; Verify xray.exe, wintun.dll co-location, and loopback ports before starting the service',
            'Filename: "{app}\\{#MyDaemonExeName}"; Parameters: "--self-test --xray-bin ""{app}\\bin\\xray.exe"""; Flags: runhidden waituntilterminated; Check: ShouldContinueServiceSetup',
        )
        self.assertNotEqual(mutated_run_selftest, text)
        self.assertTrue(
            any("[Run]" in e and "--self-test" in e for e in self._validate_daemon_self_test_contract(mutated_run_selftest)),
        )

        # 2. Bypassing VerifyDaemonSelfTest in ShouldStartDaemonService must be caught.
        mutated_gate = text.replace(
            "Result := ShouldContinueServiceSetup() and VerifyDaemonSelfTest();",
            "Result := ShouldContinueServiceSetup();",
        )
        self.assertNotEqual(mutated_gate, text)
        self.assertTrue(
            any("ShouldStartDaemonService" in e for e in self._validate_daemon_self_test_contract(mutated_gate)),
        )

        # 3. Ignoring Exec failure or non-zero exit code in VerifyDaemonSelfTest must be caught.
        mutated_exec_flag = text.replace(
            "  begin\n    DaemonVerificationFailed := True;\n    DaemonFailureMessage :=\n      'Failed to execute",
            "  begin\n    DaemonFailureMessage :=\n      'Failed to execute",
        )
        if mutated_exec_flag == text:
            mutated_exec_flag = text.replace(
                "  begin\r\n    DaemonVerificationFailed := True;\r\n    DaemonFailureMessage :=\r\n      'Failed to execute",
                "  begin\r\n    DaemonFailureMessage :=\r\n      'Failed to execute",
            )
        self.assertNotEqual(mutated_exec_flag, text)
        self.assertTrue(
            any("Exec-failure" in e for e in self._validate_daemon_self_test_contract(mutated_exec_flag)),
        )

        mutated_code_flag = text.replace(
            "  if SelfTestCode <> 0 then\n  begin\n    DaemonVerificationFailed := True;",
            "  if SelfTestCode <> 0 then\n  begin",
        )
        if mutated_code_flag == text:
            mutated_code_flag = text.replace(
                "  if SelfTestCode <> 0 then\r\n  begin\r\n    DaemonVerificationFailed := True;",
                "  if SelfTestCode <> 0 then\r\n  begin",
            )
        self.assertNotEqual(mutated_code_flag, text)
        self.assertTrue(
            any("non-zero exit-code" in e for e in self._validate_daemon_self_test_contract(mutated_code_flag)),
        )

        # 4. Dropping diagnostics in self-test failure must be caught.
        mutated_diag = text.replace("Log(DaemonFailureMessage);", "Log('ignored');")
        self.assertNotEqual(mutated_diag, text)
        self.assertTrue(
            any("DaemonFailureMessage" in e for e in self._validate_daemon_self_test_contract(mutated_diag)),
        )

        # 5. Removing early Exit guard in VerifyAndEnsureDaemonRunning (which would allow retries/false success) must be caught.
        mutated_no_early_exit = text.replace(
            "    SuppressibleMsgBox(DaemonFailureMessage, mbCriticalError, MB_OK, IDOK);\n    Exit;",
            "    SuppressibleMsgBox(DaemonFailureMessage, mbCriticalError, MB_OK, IDOK);",
        )
        if mutated_no_early_exit == text:
            mutated_no_early_exit = text.replace(
                "    SuppressibleMsgBox(DaemonFailureMessage, mbCriticalError, MB_OK, IDOK);\r\n    Exit;",
                "    SuppressibleMsgBox(DaemonFailureMessage, mbCriticalError, MB_OK, IDOK);",
            )
        self.assertNotEqual(mutated_no_early_exit, text)
        self.assertTrue(
            any("Exit" in e for e in self._validate_daemon_self_test_contract(mutated_no_early_exit)),
        )

    def test_daemon_self_test_model_blocks_start_retries_ui_and_returns_nonzero(self) -> None:
        class InstallerDaemonModel:
            def __init__(self, *, exec_ok: bool, self_test_code: int) -> None:
                self.exec_ok = exec_ok
                self.self_test_code = self_test_code
                self.daemon_verification_failed = False
                self.daemon_failure_message = ""
                self.service_start_calls = 0
                self.verify_retry_iterations = 0
                self.running_stable = False
                self.ui_launched = False
                self.logs: list[str] = []
                self.msgboxes: list[str] = []

            def verify_daemon_self_test(self) -> bool:
                if self.daemon_verification_failed:
                    return False
                if not self.exec_ok:
                    self.daemon_verification_failed = True
                    self.daemon_failure_message = "Failed to execute Gungnir VPN Daemon environment self-test"
                    self.logs.append(self.daemon_failure_message)
                    return False
                if self.self_test_code != 0:
                    self.daemon_verification_failed = True
                    self.daemon_failure_message = f"Gungnir VPN Daemon environment self-test failed (--self-test exit code {self.self_test_code})"
                    self.logs.append(self.daemon_failure_message)
                    return False
                return True

            def run_install(self) -> int:
                # [Run] sc.exe start gated by ShouldStartDaemonService
                if (not self.daemon_verification_failed) and self.verify_daemon_self_test():
                    self.service_start_calls += 1

                # CurStepChanged(ssPostInstall) -> VerifyAndEnsureDaemonRunning
                if self.daemon_verification_failed:
                    self.logs.append(self.daemon_failure_message)
                    self.msgboxes.append(self.daemon_failure_message)
                else:
                    for _ in range(80):
                        self.verify_retry_iterations += 1
                        if self.service_start_calls > 0:
                            self.running_stable = True
                            break

                # ShouldLaunchUiAfterInstall
                if not self.daemon_verification_failed:
                    self.ui_launched = True

                # GetCustomSetupExitCode
                return 1 if self.daemon_verification_failed else 0

        exec_fail = InstallerDaemonModel(exec_ok=False, self_test_code=-1)
        self.assertEqual(exec_fail.run_install(), 1)
        self.assertTrue(exec_fail.daemon_verification_failed)
        self.assertEqual(exec_fail.service_start_calls, 0)
        self.assertEqual(exec_fail.verify_retry_iterations, 0)
        self.assertFalse(exec_fail.running_stable)
        self.assertFalse(exec_fail.ui_launched)
        self.assertTrue(exec_fail.msgboxes and "Failed to execute" in exec_fail.msgboxes[0])

        code_fail = InstallerDaemonModel(exec_ok=True, self_test_code=1)
        self.assertEqual(code_fail.run_install(), 1)
        self.assertTrue(code_fail.daemon_verification_failed)
        self.assertEqual(code_fail.service_start_calls, 0)
        self.assertEqual(code_fail.verify_retry_iterations, 0)
        self.assertFalse(code_fail.running_stable)
        self.assertFalse(code_fail.ui_launched)
        self.assertTrue(code_fail.msgboxes and "--self-test exit code 1" in code_fail.msgboxes[0])

        ok = InstallerDaemonModel(exec_ok=True, self_test_code=0)
        self.assertEqual(ok.run_install(), 0)
        self.assertFalse(ok.daemon_verification_failed)
        self.assertEqual(ok.service_start_calls, 1)
        self.assertEqual(ok.verify_retry_iterations, 1)
        self.assertTrue(ok.running_stable)
        self.assertTrue(ok.ui_launched)
        self.assertEqual(ok.msgboxes, [])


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
