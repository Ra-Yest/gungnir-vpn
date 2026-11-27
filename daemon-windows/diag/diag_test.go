//go:build windows

package diag

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
)

func TestRunSelfTestPositiveAndNegativeCases(t *testing.T) {
	binDir := t.TempDir()
	xrayPath := filepath.Join(binDir, "xray.exe")
	wintunPath := filepath.Join(binDir, "wintun.dll")

	// Missing both xray.exe and wintun.dll -> fails.
	repMissing := RunSelfTest(context.Background(), SelfTestConfig{XrayBinPath: xrayPath})
	if repMissing.OK || repMissing.XrayBinaryOK || repMissing.WintunDLLOK {
		t.Fatalf("expected SelfTest failure when binaries missing, got %+v", repMissing)
	}

	// Create xray.exe without co-located wintun.dll -> wintun_dll fails.
	if err := os.WriteFile(xrayPath, []byte("MZ-dummy-xray"), 0o755); err != nil {
		t.Fatalf("write xray.exe: %v", err)
	}
	repNoWintun := RunSelfTest(context.Background(), SelfTestConfig{XrayBinPath: xrayPath})
	if repNoWintun.OK || !repNoWintun.XrayBinaryOK || repNoWintun.WintunDLLOK {
		t.Fatalf("expected SelfTest failure when wintun.dll missing, got %+v", repNoWintun)
	}

	// Place wintun.dll in a different directory -> fails co-location check.
	otherWintun := filepath.Join(t.TempDir(), "wintun.dll")
	if err := os.WriteFile(otherWintun, []byte("MZ-dummy-wintun"), 0o644); err != nil {
		t.Fatalf("write other wintun.dll: %v", err)
	}
	repWrongDir := RunSelfTest(context.Background(), SelfTestConfig{
		XrayBinPath:   xrayPath,
		WintunDLLPath: otherWintun,
	})
	if repWrongDir.OK || repWrongDir.WintunDLLOK {
		t.Fatalf("expected SelfTest failure when wintun.dll is not beside xray.exe, got %+v", repWrongDir)
	}

	// Place co-located wintun.dll -> passes all 3 checks including loopback ports.
	if err := os.WriteFile(wintunPath, []byte("MZ-dummy-wintun"), 0o644); err != nil {
		t.Fatalf("write wintun.dll: %v", err)
	}
	repOK := RunSelfTest(context.Background(), SelfTestConfig{XrayBinPath: xrayPath})
	if !repOK.OK || !repOK.XrayBinaryOK || !repOK.WintunDLLOK || !repOK.LoopbackPortsOK {
		t.Fatalf("expected SelfTest OK, got %+v", repOK)
	}
	if len(repOK.AllocatedPorts) != 3 {
		t.Fatalf("expected 3 allocated loopback ports, got %v", repOK.AllocatedPorts)
	}
}

func TestDiagnosticsSixStepSequenceAndCancellation(t *testing.T) {
	bus := rpc.NewEventBus(64, time.Now)
	sub, _, _ := bus.Subscribe(0, 64)
	defer bus.Unsubscribe(sub)

	runner := NewRunner(RunnerConfig{
		Bus: bus,
		Probes: StepProbes{
			CheckNetwork: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "net ok"}
			},
			CheckDNS: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "dns ok"}
			},
			CheckSubscription: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "sub ok"}
			},
			CheckServer: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "srv ok"}
			},
			CheckTunnel: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "tun ok"}
			},
			CheckLeaks: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "leaks ok"}
			},
		},
	})
	defer runner.Close()

	resp := runner.HandleStartDiagnostics(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_StartDiagnostics{
			StartDiagnostics: &enginev1.StartDiagnosticsRequest{},
		},
	})
	sd := resp.GetStartDiagnostics()
	if sd == nil || sd.GetTotalSteps() != 6 || sd.GetOperationId() == "" {
		t.Fatalf("unexpected StartDiagnostics response: %+v", resp)
	}

	var finishedIDs []string
	deadline := time.After(3 * time.Second)
	for {
		ev, ok := sub.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetStatus() == enginev1.StepStatus_STEP_STATUS_PASSED {
				finishedIDs = append(finishedIDs, sp.GetStepId())
			}
			if sp != nil && sp.GetFinished() {
				break
			}
			continue
		}
		select {
		case <-sub.Notify():
		case <-deadline:
			t.Fatalf("timed out waiting for 6-step diagnostics events; got %v", finishedIDs)
		}
	}

	wantOrder := []string{"network", "dns", "subscription", "server", "tunnel", "leaks"}
	if strings.Join(finishedIDs, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("expected step order %v, got %v", wantOrder, finishedIDs)
	}

	// Cancellation test: block on step 2 until CancelStepOperation is called.
	step2Started := make(chan struct{})
	sub2, _, _ := bus.Subscribe(0, 64)
	defer bus.Unsubscribe(sub2)

	cancelRunner := NewRunner(RunnerConfig{
		Bus: bus,
		Probes: StepProbes{
			CheckNetwork: func(context.Context) StepOutcome {
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "net ok"}
			},
			CheckDNS: func(ctx context.Context) StepOutcome {
				close(step2Started)
				<-ctx.Done()
				return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_CANCELLED}
			},
		},
	})
	defer cancelRunner.Close()

	startResp, err := cancelRunner.StartDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("StartDiagnostics(cancel): %v", err)
	}
	<-step2Started

	cancelResp := cancelRunner.HandleCancelStepOperation(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_CancelStepOperation{
			CancelStepOperation: &enginev1.CancelStepOperationRequest{
				OperationId: startResp.GetOperationId(),
			},
		},
	})
	if !cancelResp.GetCancelStepOperation().GetCancelled() {
		t.Fatalf("expected Cancelled=true, got %+v", cancelResp)
	}

	// Unknown operation_id returns Cancelled=false (negative test).
	unknownCancel, err := cancelRunner.CancelStepOperation(context.Background(), "diag-unknown-999")
	if err != nil || unknownCancel.GetCancelled() {
		t.Fatalf("expected Cancelled=false for unknown op, got %+v err=%v", unknownCancel, err)
	}

	var sawCancelled bool
	deadline2 := time.After(3 * time.Second)
	for !sawCancelled {
		ev, ok := sub2.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetOperationId() == startResp.GetOperationId() && sp.GetCancelled() && sp.GetFinished() {
				sawCancelled = true
			}
			continue
		}
		select {
		case <-sub2.Notify():
		case <-deadline2:
			t.Fatal("timed out waiting for cancelled StepProgressEvent")
		}
	}
}

func TestExportDiagnosticsMasksAllSecretsAndIncludesSessionTimings(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "gungnir.db")
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}
	vault, err := store.NewVault(st)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	// Populate secrets in vault & log ring to verify mandatory masking.
	const (
		secretUUID     = "123e4567-e89b-12d3-a456-426614174099"
		secretPBK      = "SuperSecretPublicKey987654"
		secretSID      = "deadbeef1234"
		secretSubURL   = "https://panel.example.invalid/sub/super-secret-sub-token-xyz123"
		secretBearer   = "Bearer very_secret_jwt_token_value_123"
		secretGitHub   = "ghp_1234567890abcdefghijklmnopqr"
		secretHWID     = "WIN-secret99-hwid1234-ABCD"
		secretVlessURI = "vless://" + secretUUID + "@edge.example.invalid:443?security=reality&pbk=" + secretPBK + "&sid=" + secretSID + "#SecretNode"
	)

	if err := vault.PutSecret(ctx, "sub:test-sub", []byte(secretSubURL)); err != nil {
		t.Fatalf("vault.PutSecret: %v", err)
	}

	fakeAdapter := libxray.NewFakeAdapter()
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(subStore),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fakeAdapter),
	)
	if err != nil {
		t.Fatalf("orchestrator.NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if err := actor.RecordUIFirstFrame(ctx, time.Now().Add(-500*time.Millisecond)); err != nil {
		t.Fatalf("RecordUIFirstFrame: %v", err)
	}

	logRing := NewLogRing(32)
	logRing.Add("fetching subscription url=" + secretSubURL + " X-HWID=" + secretHWID)
	logRing.Add("share link parsed: " + secretVlessURI)
	logRing.Add("Authorization: " + secretBearer + " token=" + secretGitHub)
	logRing.Add("-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQ==\n-----END PRIVATE KEY-----")

	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-test"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	exportDir := filepath.Join(tmp, "exports")
	runner := NewRunner(RunnerConfig{
		Actor:       actor,
		Store:       st,
		SubStore:    subStore,
		Vault:       vault,
		Adapter:     fakeAdapter,
		XrayBinPath: xrayPath,
		ExportDir:   exportDir,
		LogBuffer:   logRing,
	})
	defer runner.Close()

	// Export twice to verify idempotency.
	var firstPath string
	for i := 0; i < 2; i++ {
		resp := runner.HandleExportDiagnostics(ctx, &enginev1.EngineRequest{
			Method: &enginev1.EngineRequest_ExportDiagnostics{
				ExportDiagnostics: &enginev1.ExportDiagnosticsRequest{IncludeLogs: true},
			},
		})
		exp := resp.GetExportDiagnostics()
		if exp == nil || !exp.GetSecretsMasked() || exp.GetOutputPath() == "" || exp.GetSizeBytes() == 0 {
			t.Fatalf("iter %d: unexpected ExportDiagnosticsResponse: %+v", i, resp)
		}
		firstPath = exp.GetOutputPath()
	}

	rawReport, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatalf("read exported report: %v", err)
	}
	reportStr := string(rawReport)

	// Verify all 6 SessionTiming markers exist in exported JSON.
	var parsed map[string]any
	if err := json.Unmarshal(rawReport, &parsed); err != nil {
		t.Fatalf("unmarshal exported report JSON: %v", err)
	}
	timings, ok := parsed["session_timings"].(map[string]any)
	if !ok {
		t.Fatalf("missing session_timings in exported report: %s", reportStr)
	}
	for _, key := range []string{
		"t_ui_first_frame",
		"t_core_spawn",
		"t_core_ready",
		"t_first_byte",
		"t_verified",
		"t_switch_done",
	} {
		if _, exists := timings[key]; !exists {
			t.Fatalf("missing timing marker %q in session_timings: %+v", key, timings)
		}
	}
	if timings["t_ui_first_frame"] == "" {
		t.Fatalf("expected populated t_ui_first_frame, got %+v", timings)
	}

	// Verify zero secret substrings remain in exported report.
	forbidden := []string{
		secretUUID,
		secretPBK,
		secretSID,
		secretSubURL,
		"super-secret-sub-token-xyz123",
		"very_secret_jwt_token_value_123",
		secretGitHub,
		secretHWID,
		"MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQ==",
	}
	for _, secret := range forbidden {
		if strings.Contains(reportStr, secret) {
			t.Fatalf("exported report leaked secret substring %q!\nReport:\n%s", secret, reportStr)
		}
	}

	if rule, leaked := HasPotentialSecretLeak(reportStr); leaked {
		t.Fatalf("HasPotentialSecretLeak flagged rule %q in exported report", rule)
	}

	// Also verify directly against build/scripts/check_secrets.py!
	checkScript := filepath.Join("..", "..", "build", "scripts", "check_secrets.py")
	if _, statErr := os.Stat(checkScript); statErr == nil {
		cmd := exec.Command("python", checkScript, firstPath)
		out, pyErr := cmd.CombinedOutput()
		if pyErr != nil {
			t.Fatalf("check_secrets.py failed on exported report (%v): %s", pyErr, string(out))
		}
	}
}

type fakeDirectProber struct {
	ok  bool
	err error
}

func (f fakeDirectProber) ProbeDirectInternet(context.Context) (bool, error) {
	return f.ok, f.err
}

func TestDefaultCheckNetworkFailsWhenDirectProberReturnsFalse(t *testing.T) {
	runner := NewRunner(RunnerConfig{
		DirectProber: fakeDirectProber{ok: false, err: nil},
	})
	defer runner.Close()

	outcome := runner.defaultCheckNetwork(context.Background())
	if outcome.Status != enginev1.StepStatus_STEP_STATUS_FAILED {
		t.Fatalf("expected STEP_STATUS_FAILED when DirectProber returns (false, nil), got %+v", outcome)
	}
	if outcome.ReasonCode != enginev1.ReasonCode_REASON_CODE_NET_DOWN {
		t.Fatalf("expected REASON_CODE_NET_DOWN, got %+v", outcome)
	}

	okRunner := NewRunner(RunnerConfig{
		DirectProber: fakeDirectProber{ok: true, err: nil},
	})
	defer okRunner.Close()
	okOutcome := okRunner.defaultCheckNetwork(context.Background())
	if okOutcome.Status != enginev1.StepStatus_STEP_STATUS_PASSED {
		t.Fatalf("expected STEP_STATUS_PASSED when DirectProber returns (true, nil), got %+v", okOutcome)
	}
}

func TestStartDiagnosticsUniqueOpIDsAndConcurrentRestartClose(t *testing.T) {
	fixedTime := time.Unix(1700000000, 123456)
	bus := rpc.NewEventBus(128, func() time.Time { return fixedTime })

	step1Entered := make(chan struct{})
	var once sync.Once
	releaseBlock := make(chan struct{})

	runner := NewRunner(RunnerConfig{
		Bus: bus,
		Now: func() time.Time { return fixedTime },
		Probes: StepProbes{
			CheckNetwork: func(ctx context.Context) StepOutcome {
				once.Do(func() { close(step1Entered) })
				select {
				case <-ctx.Done():
					return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_CANCELLED}
				case <-releaseBlock:
					return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"}
				}
			},
			CheckDNS:          func(context.Context) StepOutcome { return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED} },
			CheckSubscription: func(context.Context) StepOutcome { return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED} },
			CheckServer:       func(context.Context) StepOutcome { return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED} },
			CheckTunnel:       func(context.Context) StepOutcome { return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED} },
			CheckLeaks:        func(context.Context) StepOutcome { return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED} },
		},
	})

	resp1, err := runner.StartDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("first StartDiagnostics: %v", err)
	}
	<-step1Entered

	// Second StartDiagnostics under identical clock must cancel first cleanly and emit a unique opID.
	close(releaseBlock)
	resp2, err := runner.StartDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("second StartDiagnostics: %v", err)
	}
	if resp1.GetOperationId() == resp2.GetOperationId() {
		t.Fatalf("expected unique operation_id under fixed clock, got duplicate %q", resp1.GetOperationId())
	}

	// Concurrent StartDiagnostics and Close must not race or spawn after Close.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = runner.StartDiagnostics(context.Background())
		}()
	}
	runner.Close()
	wg.Wait()

	if _, err := runner.StartDiagnostics(context.Background()); err == nil {
		t.Fatal("expected StartDiagnostics after Close to return error")
	}
}

func loadForbiddenIPCSubstringsFromFixture(t *testing.T) []string {
	t.Helper()
	fixturePath := filepath.Join("..", "..", ".contracts", "fixtures", "rpc_wire_negative.json")
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixturePath, err)
	}
	var doc struct {
		NegativeCases []struct {
			ID         string   `json:"id"`
			Forbidden  []string `json:"forbidden_secret_substrings_in_ipc_or_logs"`
		} `json:"negative_cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", fixturePath, err)
	}
	for _, nc := range doc.NegativeCases {
		if nc.ID == "NEG-FORBID-RAW-JSON-AND-SECRETS" && len(nc.Forbidden) > 0 {
			return nc.Forbidden
		}
	}
	t.Fatalf("NEG-FORBID-RAW-JSON-AND-SECRETS missing in %s", fixturePath)
	return nil
}

func TestMaskSecretsAndExportRejectForbiddenContractSubstrings(t *testing.T) {
	forbiddenSubstrings := loadForbiddenIPCSubstringsFromFixture(t)

	// 1. Redacting real pbk/sid values must never emit any forbidden contract substring.
	realInputs := []string{
		"step detail: vless://123e4567-e89b-12d3-a456-426614174099@edge.example.invalid:443?pbk=RealPublicKey998877&sid=aabbccdd1122",
		`{"publicKey":"RealPublicKey998877","shortId":"aabbccdd1122","pbk":"RealPBK","sid":"deadbeef"}`,
	}
	for _, in := range realInputs {
		masked := MaskSecrets(in)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(masked, bad) {
				t.Fatalf("MaskSecrets(%q) emitted forbidden contract substring %q in %q", in, bad, masked)
			}
		}
		if rule, leaked := HasPotentialSecretLeak(masked); leaked {
			t.Fatalf("HasPotentialSecretLeak flagged masked output (%s): %q", rule, masked)
		}
	}

	// 2. Fixture-style secrets (00000000-0000-4000-8000-000000000002, MASKED_PARAM_01_*, MASKED_PARAM_02_*)
	// must be flagged by HasPotentialSecretLeak and completely redacted by MaskSecrets.
	fixtureInputs := []string{
		"vless://00000000-0000-4000-8000-000000000002@de.example.invalid:443?security=reality&pbk=MASKED_PARAM_01_ABCDEF&sid=MASKED_PARAM_02_123456",
		`{"publicKey":"MASKED_PARAM_01_ABCDEF","shortId":"MASKED_PARAM_02_123456"}`,
		"access_token=MASKED_PARAM_01_SECRETKEY",
		"standalone log token MASKED_PARAM_01_XYZ and MASKED_PARAM_02_",
	}
	for _, in := range fixtureInputs {
		if _, leaked := HasPotentialSecretLeak(in); !leaked {
			t.Fatalf("expected HasPotentialSecretLeak to flag fixture secret input %q", in)
		}
		masked := MaskSecrets(in)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(masked, bad) {
				t.Fatalf("MaskSecrets(%q) left forbidden contract substring %q in %q", in, bad, masked)
			}
		}
		if rule, leaked := HasPotentialSecretLeak(masked); leaked {
			t.Fatalf("HasPotentialSecretLeak still flagged masked fixture output (%s): %q", rule, masked)
		}
	}

	// 3. ExportDiagnostics must never emit any forbidden contract substring when logs contain real or fixture secrets.
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-test"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	logRing := NewLogRing(16)
	logRing.Add("real: pbk=RealPublicKey998877 sid=aabbccdd1122")
	logRing.Add("fixture: vless://00000000-0000-4000-8000-000000000002@de.example.invalid:443?pbk=MASKED_PARAM_01_ABCDEF&sid=MASKED_PARAM_02_123456")
	logRing.Add("standalone: MASKED_PARAM_01_RAW MASKED_PARAM_02_")

	runner := NewRunner(RunnerConfig{
		XrayBinPath: xrayPath,
		ExportDir:   filepath.Join(tmp, "exports"),
		LogBuffer:   logRing,
	})
	defer runner.Close()

	resp, err := runner.ExportDiagnostics(context.Background(), &enginev1.ExportDiagnosticsRequest{IncludeLogs: true})
	if err != nil {
		t.Fatalf("ExportDiagnostics: %v", err)
	}
	reportBytes, err := os.ReadFile(resp.GetOutputPath())
	if err != nil {
		t.Fatalf("read exported diagnostics: %v", err)
	}
	reportStr := string(reportBytes)
	for _, bad := range forbiddenSubstrings {
		if strings.Contains(reportStr, bad) {
			t.Fatalf("ExportDiagnostics emitted forbidden contract substring %q:\n%s", bad, reportStr)
		}
	}
	if rule, leaked := HasPotentialSecretLeak(reportStr); leaked {
		t.Fatalf("HasPotentialSecretLeak flagged exported diagnostics (%s)", rule)
	}

	checkScript := filepath.Join("..", "..", "build", "scripts", "check_secrets.py")
	if _, statErr := os.Stat(checkScript); statErr == nil {
		cmd := exec.Command("python", checkScript, resp.GetOutputPath())
		out, pyErr := cmd.CombinedOutput()
		if pyErr != nil {
			t.Fatalf("check_secrets.py failed on exported diagnostics (%v): %s", pyErr, string(out))
		}
	}
}
