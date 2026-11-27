//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/diag"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/discord"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/ipc"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/recovery"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

type mockCmdRunner struct {
	mu    sync.Mutex
	calls []string
}

func (m *mockCmdRunner) Run(_ context.Context, name string, args ...string) (recovery.CommandResult, error) {
	m.mu.Lock()
	m.calls = append(m.calls, name+" "+strings.Join(args, " "))
	m.mu.Unlock()
	return recovery.CommandResult{}, nil
}

func TestDaemonPipeOperationalRPCsEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	appData := filepath.Join(tmp, "appdata")
	for _, br := range discord.AllBranches {
		cdir := filepath.Join(appData, br, "Cache")
		_ = os.MkdirAll(cdir, 0o755)
		_ = os.WriteFile(filepath.Join(cdir, "f_001"), []byte("cached-bytes"), 0o600)
		_ = os.WriteFile(filepath.Join(appData, br, "settings.json"), []byte(`{"ok":true}`), 0o600)
	}

	pipeName := fmt.Sprintf(`\\.\pipe\gungnir-daemon-t11-%d-%d`, os.Getpid(), time.Now().UnixNano())
	cmdRunner := &mockCmdRunner{}

	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:           pipeName,
		DataDir:            filepath.Join(tmp, "data"),
		ExportDir:          filepath.Join(tmp, "exports"),
		XrayBinPath:        xrayPath,
		DiscordAppDataDirs: []string{appData},
		RecoveryRunner:     cmdRunner,
		InterfaceExists:    func(context.Context, string) (bool, error) { return false, nil },
		DiagProbes: diag.StepProbes{
			CheckNetwork:      func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
			CheckDNS:          func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
			CheckSubscription: func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
			CheckServer:       func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
			CheckTunnel:       func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
			CheckLeaks:        func(context.Context) diag.StepOutcome { return diag.StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_PASSED, Detail: "ok"} },
		},
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}

	runCtx, runCancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- d.svcHandler.Run(runCtx, true)
	}()
	defer func() {
		runCancel()
		<-runDone
	}()

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	var conn ioReadWriteCloser
	for {
		c, derr := ipc.DialPipe(dialCtx, pipeName)
		if derr == nil {
			conn = c
			break
		}
		if dialCtx.Err() != nil {
			t.Fatalf("DialPipe(%s): %v", pipeName, derr)
		}
		time.Sleep(15 * time.Millisecond)
	}
	defer func() { _ = conn.Close() }()

	// 1. SubscribeEvents -> StartDiagnostics -> receive 6 StepProgressEvents.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-sub-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SubscribeEvents{
					SubscribeEvents: &enginev1.SubscribeEventsRequest{LastSeenSeq: 0},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(SubscribeEvents): %v", err)
	}
	if _, err := rpc.ReadEnvelope(conn); err != nil {
		t.Fatalf("ReadEnvelope(SubscribeEvents): %v", err)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-diag-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_StartDiagnostics{
					StartDiagnostics: &enginev1.StartDiagnosticsRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(StartDiagnostics): %v", err)
	}

	var gotDiagResp bool
	var passedSteps []string
	for !(gotDiagResp && len(passedSteps) == 6) {
		env, rerr := rpc.ReadEnvelope(conn)
		if rerr != nil {
			t.Fatalf("ReadEnvelope(diag loop): %v", rerr)
		}
		if env.GetRequestId() == "req-diag-1" && env.GetResponse().GetStartDiagnostics() != nil {
			gotDiagResp = true
			if env.GetResponse().GetStartDiagnostics().GetTotalSteps() != 6 {
				t.Fatalf("expected 6 steps, got %d", env.GetResponse().GetStartDiagnostics().GetTotalSteps())
			}
		}
		if sp := env.GetEvent().GetStepProgress(); sp != nil && sp.GetStatus() == enginev1.StepStatus_STEP_STATUS_PASSED {
			passedSteps = append(passedSteps, sp.GetStepId())
		}
	}

	// 2. ResetNetwork (negative unconfirmed + positive confirmed).
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-rn-bad",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ResetNetwork{
					ResetNetwork: &enginev1.ResetNetworkRequest{Confirmed: false},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(ResetNetwork bad): %v", err)
	}
	rnBad, err := readResponseFor(conn, "req-rn-bad")
	if err != nil {
		t.Fatalf("readResponseFor(req-rn-bad): %v", err)
	}
	if rnBad.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for unconfirmed ResetNetwork, got %+v", rnBad)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-rn-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ResetNetwork{
					ResetNetwork: &enginev1.ResetNetworkRequest{Confirmed: true},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(ResetNetwork ok): %v", err)
	}
	rnOK, err := readResponseFor(conn, "req-rn-ok")
	if err != nil || !rnOK.GetResponse().GetResetNetwork().GetSucceeded() {
		t.Fatalf("expected ResetNetwork succeeded, got resp=%+v err=%v", rnOK, err)
	}

	// 3. ClearDiscordCache across all 4 branches.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-discord-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ClearDiscordCache{
					ClearDiscordCache: &enginev1.ClearDiscordCacheRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(ClearDiscordCache): %v", err)
	}
	dcResp, err := readResponseFor(conn, "req-discord-1")
	if err != nil || len(dcResp.GetResponse().GetClearDiscordCache().GetClearedBranches()) != 4 {
		t.Fatalf("expected 4 cleared Discord branches, got %+v err=%v", dcResp, err)
	}

	// 4. ExportDiagnostics with secret log line -> verify masked JSON output.
	d.LogRing().Add("debug uuid=123e4567-e89b-12d3-a456-426614174011 pbk=AbCdEfGh99999")
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-export-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ExportDiagnostics{
					ExportDiagnostics: &enginev1.ExportDiagnosticsRequest{IncludeLogs: true},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(ExportDiagnostics): %v", err)
	}
	expResp, err := readResponseFor(conn, "req-export-1")
	if err != nil {
		t.Fatalf("readResponseFor(ExportDiagnostics): %v", err)
	}
	exp := expResp.GetResponse().GetExportDiagnostics()
	if exp == nil || !exp.GetSecretsMasked() {
		t.Fatalf("unexpected ExportDiagnosticsResponse: %+v", expResp)
	}
	data, err := os.ReadFile(exp.GetOutputPath())
	if err != nil {
		t.Fatalf("read exported diagnostics file: %v", err)
	}
	if strings.Contains(string(data), "123e4567-e89b-12d3-a456-426614174011") || strings.Contains(string(data), "AbCdEfGh99999") {
		t.Fatalf("exported diagnostics leaked secrets: %s", string(data))
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("unmarshal exported diagnostics JSON: %v", err)
	}
}

type ioReadWriteCloser interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Close() error
}

func readResponseFor(conn ioReadWriteCloser, reqID string) (*enginev1.EngineEnvelope, error) {
	for i := 0; i < 64; i++ {
		env, err := rpc.ReadEnvelope(conn)
		if err != nil {
			return nil, err
		}
		if env.GetRequestId() == reqID && env.GetResponse() != nil {
			return env, nil
		}
	}
	return nil, fmt.Errorf("response for %q not received", reqID)
}
