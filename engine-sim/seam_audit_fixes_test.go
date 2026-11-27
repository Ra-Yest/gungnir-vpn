package enginesim_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
)

func sendSimReq(t *testing.T, sim *enginesim.Simulator, reqID string, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	t.Helper()
	env := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: reqID,
		Body:      &enginev1.EngineEnvelope_Request{Request: req},
	})
	if env.GetRequestId() != reqID {
		t.Fatalf("request_id=%q, want %q", env.GetRequestId(), reqID)
	}
	return env.GetResponse()
}

func TestDisconnectFromFaultAndAttentionUsesTR24AndAllowsReconnect(t *testing.T) {
	for _, tc := range []struct {
		name     string
		scenario string
		terminal orchestrator.State
	}{
		{name: "fault", scenario: "core-crash", terminal: orchestrator.StateFault},
		{name: "attention", scenario: "expired", terminal: orchestrator.StateAttention},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc, err := enginesim.LoadScenario(tc.scenario)
			if err != nil {
				t.Fatalf("LoadScenario(%s): %v", tc.scenario, err)
			}
			sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
			if err != nil {
				t.Fatalf("NewSimulator: %v", err)
			}
			defer sim.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			resp := sendSimReq(t, sim, "conn-1", &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
			})
			if resp.GetError() != nil {
				t.Fatalf("Connect error: %+v", resp.GetError())
			}
			if err := sim.WaitForState(ctx, tc.terminal); err != nil {
				t.Fatalf("WaitForState(%s): %v", tc.terminal, err)
			}

			discResp := sendSimReq(t, sim, "disc-1", &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
			})
			if discResp.GetError() != nil {
				t.Fatalf("Disconnect from %s returned error: %+v", tc.terminal, discResp.GetError())
			}
			status := discResp.GetDisconnect().GetStatus()
			if status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
				t.Fatalf("Disconnect from %s state=%v, want IDLE", tc.terminal, status.GetState())
			}
			if status.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
				t.Fatalf("Disconnect from %s reason=%v, want UNSPECIFIED", tc.terminal, status.GetReasonCode())
			}

			tlResp := sendSimReq(t, sim, "tl-1", &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetTimeline{GetTimeline: &enginev1.GetTimelineRequest{Limit: 1}},
			})
			entries := tlResp.GetGetTimeline().GetEntries()
			if len(entries) == 0 || entries[0].GetTransitionId() != "TR-24" {
				t.Fatalf("expected latest timeline entry TR-24, got %+v", entries)
			}

			// Subsequent Connect from Idle must succeed.
			reconn := sendSimReq(t, sim, "conn-2", &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
			})
			if reconn.GetError() != nil {
				t.Fatalf("Connect after terminal Disconnect failed: %+v", reconn.GetError())
			}
		})
	}
}

func TestResetErrorAllowsIdleAndTerminalButRejectsActiveStates(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario(happy-path): %v", err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	defer sim.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 1. Idempotent in Idle.
	idleReset := sendSimReq(t, sim, "reset-idle", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetError{ResetError: &enginev1.ResetErrorRequest{}},
	})
	if idleReset.GetError() != nil {
		t.Fatalf("ResetError in Idle failed: %+v", idleReset.GetError())
	}
	if idleReset.GetResetError().GetStatus().GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("expected IDLE status, got %+v", idleReset.GetResetError())
	}

	// 2. Rejected in active ConnectedVerified state.
	_ = sendSimReq(t, sim, "conn-active", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified): %v", err)
	}
	activeReset := sendSimReq(t, sim, "reset-active", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetError{ResetError: &enginev1.ResetErrorRequest{}},
	})
	rpcErr := activeReset.GetError()
	if rpcErr == nil || rpcErr.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected ERROR_CODE_INVALID_ARGUMENT for ResetError in ConnectedVerified, got %+v", activeReset)
	}
	if got := sim.Status().GetState(); got != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("state changed after rejected ResetError: got %v, want CONNECTED_VERIFIED", got)
	}

	// 3. Rejected in Degraded state as well.
	degradedSc := &enginesim.Scenario{
		Name:         "stay-degraded",
		InitialState: string(orchestrator.StateIdle),
		ConnectSteps: []enginesim.ScenarioStep{
			{
				TransitionID: "TR-01",
				From:         string(orchestrator.StateIdle),
				Event:        string(orchestrator.EventConnect),
				To:           string(orchestrator.StateStarting),
				Guard:        enginesim.ScenarioGuard{HasLastGood: true},
			},
			{
				TransitionID: "TR-04",
				From:         string(orchestrator.StateStarting),
				Event:        string(orchestrator.EventCoreStarted),
				To:           string(orchestrator.StateConnectedUnverified),
			},
			{
				TransitionID: "TR-06",
				From:         string(orchestrator.StateConnectedUnverified),
				Event:        string(orchestrator.EventChannelDegraded),
				To:           string(orchestrator.StateDegraded),
				ReasonCode:   "REASON_CODE_DEAD_PIPE",
			},
		},
	}
	degSim, err := enginesim.NewSimulator(degradedSc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator(degraded): %v", err)
	}
	defer degSim.Close()

	_ = sendSimReq(t, degSim, "deg-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	if err := degSim.WaitForState(ctx, orchestrator.StateDegraded); err != nil {
		t.Fatalf("WaitForState(Degraded): %v", err)
	}
	degReset := sendSimReq(t, degSim, "reset-deg", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetError{ResetError: &enginev1.ResetErrorRequest{}},
	})
	if degErr := degReset.GetError(); degErr == nil || degErr.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected ERROR_CODE_INVALID_ARGUMENT for ResetError in Degraded, got %+v", degReset)
	}
}

func TestSetSettingsHotAppliedAccuracyAndRollbackSettingsRestore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Empty apply_steps (happy-path) must NOT report hot_applied=true.
	happySc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario(happy-path): %v", err)
	}
	happySim, err := enginesim.NewSimulator(happySc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator(happy-path): %v", err)
	}
	defer happySim.Close()

	_ = sendSimReq(t, happySim, "h-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	if err := happySim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified): %v", err)
	}
	hSet := sendSimReq(t, happySim, "h-set", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: &enginev1.Settings{Mtu: 1380}},
		},
	})
	if hSet.GetError() != nil {
		t.Fatalf("SetSettings error: %+v", hSet.GetError())
	}
	if hSet.GetSetSettings().GetHotApplied() {
		t.Fatal("expected hot_applied=false when scenario has no apply_steps")
	}

	// 2. Degraded with empty apply_steps must also report hot_applied=false.
	degEmptySc := &enginesim.Scenario{
		Name:         "degraded-no-apply",
		InitialState: string(orchestrator.StateIdle),
		ConnectSteps: []enginesim.ScenarioStep{
			{
				TransitionID: "TR-01",
				From:         string(orchestrator.StateIdle),
				Event:        string(orchestrator.EventConnect),
				To:           string(orchestrator.StateStarting),
				Guard:        enginesim.ScenarioGuard{HasLastGood: true},
			},
			{
				TransitionID: "TR-04",
				From:         string(orchestrator.StateStarting),
				Event:        string(orchestrator.EventCoreStarted),
				To:           string(orchestrator.StateConnectedUnverified),
			},
			{
				TransitionID: "TR-06",
				From:         string(orchestrator.StateConnectedUnverified),
				Event:        string(orchestrator.EventChannelDegraded),
				To:           string(orchestrator.StateDegraded),
				ReasonCode:   "REASON_CODE_NODE_TIMEOUT",
			},
		},
	}
	degEmptySim, err := enginesim.NewSimulator(degEmptySc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator(degraded-no-apply): %v", err)
	}
	defer degEmptySim.Close()
	_ = sendSimReq(t, degEmptySim, "de-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	if err := degEmptySim.WaitForState(ctx, orchestrator.StateDegraded); err != nil {
		t.Fatalf("WaitForState(Degraded): %v", err)
	}
	deSet := sendSimReq(t, degEmptySim, "de-set", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: &enginev1.Settings{Mtu: 1350}},
		},
	})
	if deSet.GetSetSettings().GetHotApplied() {
		t.Fatal("expected hot_applied=false in Degraded without apply_steps")
	}

	// 3. rollback-applying: SetSettings triggers TR-12..TR-15 and TR-14 restores prevWorkingSettings.
	rbSc, err := enginesim.LoadScenario("rollback-applying")
	if err != nil {
		t.Fatalf("LoadScenario(rollback-applying): %v", err)
	}
	rbSim, err := enginesim.NewSimulator(rbSc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator(rollback-applying): %v", err)
	}
	defer rbSim.Close()

	sub, _, _ := rbSim.Bus().Subscribe(0, 64)
	defer rbSim.Bus().Unsubscribe(sub)

	// Set a distinct working MTU while Idle so we verify exact restoration after TR-14.
	preSet := sendSimReq(t, rbSim, "rb-pre", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: &enginev1.Settings{Mtu: 1460}},
		},
	})
	if preSet.GetSetSettings().GetHotApplied() {
		t.Fatal("expected hot_applied=false in Idle")
	}

	_ = sendSimReq(t, rbSim, "rb-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	// Wait until connect_steps finishes its full sequence (including its TR-14 rollback -> ConnectedVerified).
	sawConnectRollback := false
	for !sawConnectRollback {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for rollback-applying connect_steps: %v", ctx.Err())
		case <-sub.Notify():
			for {
				ev, ok := sub.TryNext()
				if !ok {
					break
				}
				if scEv := ev.GetStateChanged(); scEv != nil &&
					scEv.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED &&
					scEv.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
					sawConnectRollback = true
				}
			}
		}
	}

	liveSet := sendSimReq(t, rbSim, "rb-apply", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: &enginev1.Settings{Mtu: 1280}},
		},
	})
	if liveSet.GetError() != nil {
		t.Fatalf("live SetSettings error: %+v", liveSet.GetError())
	}
	if !liveSet.GetSetSettings().GetHotApplied() {
		t.Fatal("expected hot_applied=true when TR-12 executed")
	}
	if err := rbSim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified after rollback): %v", err)
	}

	gotSettings := sendSimReq(t, rbSim, "rb-get", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetSettings{GetSettings: &enginev1.GetSettingsRequest{}},
	}).GetGetSettings().GetSettings()
	if gotSettings.GetMtu() != 1460 {
		t.Fatalf("expected s.settings.mtu restored to 1460 after TR-14 rollback, got %d", gotSettings.GetMtu())
	}

	// 4. Successful ApplySteps without TR-14 retains the new settings.
	okApplySc := &enginesim.Scenario{
		Name:         "apply-success",
		InitialState: string(orchestrator.StateIdle),
		ConnectSteps: []enginesim.ScenarioStep{
			{
				TransitionID: "TR-01",
				From:         string(orchestrator.StateIdle),
				Event:        string(orchestrator.EventConnect),
				To:           string(orchestrator.StateStarting),
				Guard:        enginesim.ScenarioGuard{HasLastGood: true},
			},
			{
				TransitionID: "TR-04",
				From:         string(orchestrator.StateStarting),
				Event:        string(orchestrator.EventCoreStarted),
				To:           string(orchestrator.StateConnectedUnverified),
			},
			{
				TransitionID: "TR-05",
				From:         string(orchestrator.StateConnectedUnverified),
				Event:        string(orchestrator.EventPhase2Passed),
				To:           string(orchestrator.StateConnectedVerified),
			},
		},
		ApplySteps: []enginesim.ScenarioStep{
			{
				TransitionID: "TR-12",
				From:         string(orchestrator.StateConnectedVerified),
				Event:        string(orchestrator.EventApplySettings),
				To:           string(orchestrator.StateApplying),
				Guard:        enginesim.ScenarioGuard{LiveConfigChanged: true},
			},
			{
				TransitionID: "TR-13",
				From:         string(orchestrator.StateApplying),
				Event:        string(orchestrator.EventApplySubmitted),
				To:           string(orchestrator.StateVerifying),
			},
			{
				TransitionID: "TR-05",
				From:         string(orchestrator.StateVerifying),
				Event:        string(orchestrator.EventPhase2Passed),
				To:           string(orchestrator.StateConnectedVerified),
			},
		},
	}
	okSim, err := enginesim.NewSimulator(okApplySc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator(apply-success): %v", err)
	}
	defer okSim.Close()
	_ = sendSimReq(t, okSim, "ok-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
	})
	if err := okSim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified): %v", err)
	}
	okSet := sendSimReq(t, okSim, "ok-set", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: &enginev1.Settings{Mtu: 1360}},
		},
	})
	if !okSet.GetSetSettings().GetHotApplied() {
		t.Fatal("expected hot_applied=true for apply-success")
	}
	if err := okSim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified after apply): %v", err)
	}
	kept := sendSimReq(t, okSim, "ok-get", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetSettings{GetSettings: &enginev1.GetSettingsRequest{}},
	}).GetGetSettings().GetSettings()
	if kept.GetMtu() != 1360 {
		t.Fatalf("expected mtu=1360 kept when no rollback occurred, got %d", kept.GetMtu())
	}
}

func TestScenarioLoaderRejectsInvalidReasonCode(t *testing.T) {
	badYAML := `name: invalid-reason
initial_state: Idle
connect_steps:
  - transition_id: TR-01
    from: Idle
    event: Connect
    to: Starting
    guard:
      has_last_good: true
    reason_code: REASON_CODE_TYPO_DOES_NOT_EXIST
`
	path := filepath.Join(t.TempDir(), "invalid-reason.yaml")
	if err := os.WriteFile(path, []byte(badYAML), 0o600); err != nil {
		t.Fatalf("write invalid-reason yaml: %v", err)
	}
	_, err := enginesim.LoadScenario(path)
	if err == nil {
		t.Fatal("expected LoadScenario to reject unknown reason_code")
	}
	if !strings.Contains(err.Error(), "unknown reason_code") {
		t.Fatalf("expected error mentioning unknown reason_code, got %v", err)
	}
}
