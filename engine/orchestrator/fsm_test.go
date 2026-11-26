package orchestrator_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

type fsmContractFixture struct {
	MermaidOutputPath string   `json:"mermaid_output_path"`
	States            []string `json:"states"`
	ActiveStates      []string `json:"active_states"`
	Timers            struct {
		Phase2VerifyTimeoutSeconds       int   `json:"phase2_verify_timeout_seconds"`
		ApplyingRollbackTimeoutSeconds   int   `json:"applying_rollback_timeout_seconds"`
		OfflineDebounceSeconds           int   `json:"offline_debounce_seconds"`
		NetChangedSoftStartSeconds       int   `json:"net_changed_soft_start_seconds"`
		QuarantineBackoffMinutes         []int `json:"quarantine_backoff_minutes"`
		MinSwitchIntervalSeconds         int   `json:"min_switch_interval_seconds"`
		FlapGuardSwitches                int   `json:"flap_guard_switches"`
		FlapGuardWindowSeconds           int   `json:"flap_guard_window_seconds"`
		ConsecutiveStartFailuresForFault int   `json:"consecutive_start_failures_for_fault"`
	} `json:"timers"`
	Transitions []struct {
		ID     string   `json:"id"`
		From   []string `json:"from"`
		Event  string   `json:"event"`
		Guard  string   `json:"guard"`
		To     string   `json:"to"`
		Action string   `json:"action"`
	} `json:"transitions"`
	ForbiddenTransitions []struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Reason string `json:"reason"`
	} `json:"forbidden_transitions"`
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestFSMMatchesContractFixture1To1(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".contracts", "fixtures", "fsm_transitions_v3_5.json"))
	if err != nil {
		t.Fatalf("read fsm fixture: %v", err)
	}
	var fix fsmContractFixture
	if err := json.Unmarshal(raw, &fix); err != nil {
		t.Fatalf("unmarshal fsm fixture: %v", err)
	}

	if len(orchestrator.AllStates) != len(fix.States) {
		t.Fatalf("state count mismatch: got %d, want %d", len(orchestrator.AllStates), len(fix.States))
	}
	for i, s := range fix.States {
		if string(orchestrator.AllStates[i]) != s {
			t.Fatalf("state[%d] = %q, want %q", i, orchestrator.AllStates[i], s)
		}
		p := orchestrator.AllStates[i].ToProto()
		if p == enginev1.ConnectionState_CONNECTION_STATE_UNSPECIFIED {
			t.Fatalf("state %q mapped to UNSPECIFIED", s)
		}
		if back := orchestrator.StateFromProto(p); back != orchestrator.AllStates[i] {
			t.Fatalf("StateFromProto(%v) = %q, want %q", p, back, orchestrator.AllStates[i])
		}
	}
	if back := orchestrator.StateFromProto(enginev1.ConnectionState(99)); back != "" {
		t.Fatalf("expected empty fallback for unknown enum 99, got %q", back)
	}

	if len(orchestrator.ActiveStates) != len(fix.ActiveStates) {
		t.Fatalf("active states count mismatch: got %d, want %d", len(orchestrator.ActiveStates), len(fix.ActiveStates))
	}
	for i, s := range fix.ActiveStates {
		if string(orchestrator.ActiveStates[i]) != s {
			t.Fatalf("active[%d] = %q, want %q", i, orchestrator.ActiveStates[i], s)
		}
	}

	timers := orchestrator.DefaultTimers()
	if timers.Phase2VerifyTimeout != time.Duration(fix.Timers.Phase2VerifyTimeoutSeconds)*time.Second ||
		timers.ApplyingRollbackTimeout != time.Duration(fix.Timers.ApplyingRollbackTimeoutSeconds)*time.Second ||
		timers.OfflineDebounce != time.Duration(fix.Timers.OfflineDebounceSeconds)*time.Second ||
		timers.NetChangedSoftStart != time.Duration(fix.Timers.NetChangedSoftStartSeconds)*time.Second ||
		timers.MinSwitchInterval != time.Duration(fix.Timers.MinSwitchIntervalSeconds)*time.Second ||
		timers.FlapGuardSwitches != fix.Timers.FlapGuardSwitches ||
		timers.FlapGuardWindow != time.Duration(fix.Timers.FlapGuardWindowSeconds)*time.Second ||
		timers.ConsecutiveStartFailuresForFault != fix.Timers.ConsecutiveStartFailuresForFault {
		t.Fatalf("timers mismatch vs fixture: %+v", timers)
	}
	for i, mins := range fix.Timers.QuarantineBackoffMinutes {
		if timers.QuarantineBackoff[i] != time.Duration(mins)*time.Minute {
			t.Fatalf("quarantine backoff[%d] = %v, want %dm", i, timers.QuarantineBackoff[i], mins)
		}
	}

	if len(orchestrator.Transitions) != len(fix.Transitions) {
		t.Fatalf("transitions count = %d, want %d", len(orchestrator.Transitions), len(fix.Transitions))
	}
	for i, ft := range fix.Transitions {
		got := orchestrator.Transitions[i]
		if got.ID != ft.ID || string(got.Event) != ft.Event || got.Guard != ft.Guard || string(got.To) != ft.To {
			t.Fatalf("transition %d mismatch: got=%+v want=%+v", i, got, ft)
		}
		gotFrom := make([]string, len(got.From))
		for j, fs := range got.From {
			gotFrom[j] = string(fs)
		}
		if !slices.Equal(gotFrom, ft.From) {
			t.Fatalf("transition %s from = %v, want %v", ft.ID, gotFrom, ft.From)
		}
	}

	if len(orchestrator.ForbiddenTransitions) != len(fix.ForbiddenTransitions) {
		t.Fatalf("forbidden transitions count = %d, want %d", len(orchestrator.ForbiddenTransitions), len(fix.ForbiddenTransitions))
	}
	for i, fb := range fix.ForbiddenTransitions {
		got := orchestrator.ForbiddenTransitions[i]
		if string(got.From) != fb.From || string(got.To) != fb.To {
			t.Fatalf("forbidden[%d] = %+v, want %+v", i, got, fb)
		}
		if err := orchestrator.ValidateDirectTransition(got.From, got.To); err == nil {
			t.Fatalf("expected forbidden transition %s -> %s to fail", got.From, got.To)
		}
	}
}

func TestFSMEvaluateAllTransitionsGuardsAndNegatives(t *testing.T) {
	ctxLastGood := orchestrator.GuardContext{HasLastGood: true}
	ctxNoLastGood := orchestrator.GuardContext{HasLastGood: false}

	// TR-01 & TR-02
	tr1, err := orchestrator.EvaluateTransition(orchestrator.StateIdle, orchestrator.EventConnect, ctxLastGood)
	if err != nil || tr1.TransitionID != "TR-01" || tr1.To != orchestrator.StateStarting {
		t.Fatalf("TR-01 failed: tr=%+v err=%v", tr1, err)
	}
	tr2, err := orchestrator.EvaluateTransition(orchestrator.StateIdle, orchestrator.EventConnect, ctxNoLastGood)
	if err != nil || tr2.TransitionID != "TR-02" || tr2.To != orchestrator.StateProbing {
		t.Fatalf("TR-02 failed: tr=%+v err=%v", tr2, err)
	}

	// TR-03..TR-15
	cases := []struct {
		id   string
		from orchestrator.State
		ev   orchestrator.Event
		gctx orchestrator.GuardContext
		to   orchestrator.State
	}{
		{"TR-03", orchestrator.StateProbing, orchestrator.EventCandidateSelected, orchestrator.GuardContext{}, orchestrator.StateStarting},
		{"TR-04", orchestrator.StateStarting, orchestrator.EventCoreStarted, orchestrator.GuardContext{}, orchestrator.StateConnectedUnverified},
		{"TR-05", orchestrator.StateConnectedUnverified, orchestrator.EventPhase2Passed, orchestrator.GuardContext{}, orchestrator.StateConnectedVerified},
		{"TR-05", orchestrator.StateVerifying, orchestrator.EventPhase2Passed, orchestrator.GuardContext{}, orchestrator.StateConnectedVerified},
		{"TR-06", orchestrator.StateConnectedVerified, orchestrator.EventChannelDegraded, orchestrator.GuardContext{DegradeReason: enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB}, orchestrator.StateDegraded},
		{"TR-07", orchestrator.StateDegraded, orchestrator.EventSwitchNode, orchestrator.GuardContext{HasLiveCandidate: true}, orchestrator.StateSwitching},
		{"TR-08", orchestrator.StateSwitching, orchestrator.EventSwitchCompleted, orchestrator.GuardContext{}, orchestrator.StateConnectedUnverified},
		{"TR-09", orchestrator.StateDegraded, orchestrator.EventNoLiveCandidates, orchestrator.GuardContext{}, orchestrator.StateQuarantine},
		{"TR-10", orchestrator.StateQuarantine, orchestrator.EventInitiateFailover, orchestrator.GuardContext{}, orchestrator.StateFailover},
		{"TR-11", orchestrator.StateFailover, orchestrator.EventCandidateSelected, orchestrator.GuardContext{}, orchestrator.StateStarting},
		{"TR-12", orchestrator.StateConnectedVerified, orchestrator.EventApplySettings, orchestrator.GuardContext{LiveConfigChanged: true}, orchestrator.StateApplying},
		{"TR-13", orchestrator.StateApplying, orchestrator.EventApplySubmitted, orchestrator.GuardContext{}, orchestrator.StateVerifying},
		{"TR-14", orchestrator.StateVerifying, orchestrator.EventApplyTimeout15s, orchestrator.GuardContext{FromApplying: true}, orchestrator.StateRollback},
		{"TR-15", orchestrator.StateRollback, orchestrator.EventRollbackRestored, orchestrator.GuardContext{}, orchestrator.StateVerifying},
		{"TR-16", orchestrator.StateConnectedVerified, orchestrator.EventNetworkLost3s, orchestrator.GuardContext{}, orchestrator.StateOffline},
		{"TR-17", orchestrator.StateConnectedVerified, orchestrator.EventOsSuspend, orchestrator.GuardContext{}, orchestrator.StateSuspended},
		{"TR-18", orchestrator.StateOffline, orchestrator.EventNetChanged, orchestrator.GuardContext{}, orchestrator.StateSwitching},
		{"TR-19", orchestrator.StateSwitching, orchestrator.EventNetSwitchReady, orchestrator.GuardContext{}, orchestrator.StateVerifying},
		{"TR-20", orchestrator.StateIdle, orchestrator.EventAttentionRequired, orchestrator.GuardContext{AttentionReason: enginev1.ReasonCode_REASON_CODE_HWID_LIMIT}, orchestrator.StateAttention},
		{"TR-21", orchestrator.StateStarting, orchestrator.EventCoreStartFailed, orchestrator.GuardContext{ConsecutiveFailures: 3}, orchestrator.StateFault},
		{"TR-22", orchestrator.StateConnectedVerified, orchestrator.EventDisconnect, orchestrator.GuardContext{}, orchestrator.StateStopping},
		{"TR-23", orchestrator.StateStopping, orchestrator.EventCoreStopped, orchestrator.GuardContext{}, orchestrator.StateIdle},
		{"TR-24", orchestrator.StateAttention, orchestrator.EventUserResetOrReconnect, orchestrator.GuardContext{}, orchestrator.StateIdle},
	}
	for _, tc := range cases {
		res, err := orchestrator.EvaluateTransition(tc.from, tc.ev, tc.gctx)
		if err != nil || res.TransitionID != tc.id || res.To != tc.to {
			t.Fatalf("%s (%s + %s): got res=%+v err=%v, want to=%s", tc.id, tc.from, tc.ev, res, err, tc.to)
		}
	}

	// Negative guard checks
	if _, err := orchestrator.EvaluateTransition(orchestrator.StateVerifying, orchestrator.EventApplyTimeout15s, orchestrator.GuardContext{FromApplying: false}); err == nil {
		t.Fatal("expected TR-14 to reject ApplyTimeout15s when FromApplying == false")
	}
	if _, err := orchestrator.EvaluateTransition(orchestrator.StateStarting, orchestrator.EventCoreStartFailed, orchestrator.GuardContext{ConsecutiveFailures: 2}); err == nil {
		t.Fatal("expected TR-21 to reject CoreStartFailed when ConsecutiveFailures == 2")
	}
	if _, err := orchestrator.EvaluateTransition(orchestrator.StateIdle, orchestrator.EventNetworkLost3s, orchestrator.GuardContext{}); err == nil {
		t.Fatal("expected TR-16 to reject NetworkLost3s from Idle")
	}
	if _, err := orchestrator.EvaluateTransition(orchestrator.StateStopping, orchestrator.EventNetworkLost3s, orchestrator.GuardContext{}); err == nil {
		t.Fatal("expected TR-16 to reject NetworkLost3s from Stopping")
	}
	if _, err := orchestrator.EvaluateTransition(orchestrator.StateIdle, orchestrator.EventAttentionRequired, orchestrator.GuardContext{AttentionReason: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL}); err == nil {
		t.Fatal("expected TR-20 to reject non-Attention reason SUB_FETCH_FAIL")
	}
	if _, err := orchestrator.EvaluateTransition(orchestrator.State("Unknown"), orchestrator.EventConnect, orchestrator.GuardContext{}); err == nil {
		t.Fatal("expected unknown source state to fail")
	}
}

func TestMermaidDeterministicAndMatchesDocsFile(t *testing.T) {
	m1 := orchestrator.GenerateMermaid()
	m2 := orchestrator.GenerateMermaid()
	if m1 == "" || m1 != m2 {
		t.Fatal("GenerateMermaid must be non-empty and deterministic")
	}

	root := repoRoot(t)
	mmdPath := filepath.Join(root, "docs", "state-machine.mmd")
	disk, err := os.ReadFile(mmdPath)
	if err != nil {
		t.Fatalf("read %s: %v", mmdPath, err)
	}
	if string(disk) != m1 {
		t.Fatalf("docs/state-machine.mmd is out of sync with GenerateMermaid(); regenerate it via orchestrator.WriteMermaid")
	}
}
