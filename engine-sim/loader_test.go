package enginesim

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestLoadAllRequiredScenarios(t *testing.T) {
	dir := filepath.Join("scenarios")
	loaded, err := LoadAllScenarios(dir)
	if err != nil {
		t.Fatalf("LoadAllScenarios(%q): %v", dir, err)
	}
	if len(loaded) != len(RequiredScenarioNames) {
		t.Fatalf("expected %d scenarios, got %d (%v)", len(RequiredScenarioNames), len(loaded), SortedScenarioNames(loaded))
	}

	for _, name := range RequiredScenarioNames {
		sc, ok := loaded[name]
		if !ok {
			t.Fatalf("missing required scenario %q", name)
		}
		assertScenarioContract(t, sc)
	}
}

func assertScenarioContract(t *testing.T, sc *Scenario) {
	t.Helper()

	if !sc.Initial.State.IsValid() || !sc.Initial.Mode.IsValid() {
		t.Fatalf("%s: invalid initial state=%q or mode=%q", sc.Name, sc.Initial.State, sc.Initial.Mode)
	}
	snap := sc.InitialSnapshot()
	if snap.Seq != 0 || snap.State != sc.Initial.State || snap.Mode != sc.Initial.Mode {
		t.Fatalf("%s: unexpected initial snapshot %+v", sc.Name, snap)
	}
	if settings := sc.InitialSettings(); !settings.Mode.IsValid() || !settings.Theme.IsValid() {
		t.Fatalf("%s: invalid initial settings %+v", sc.Name, settings)
	}

	curState := sc.Initial.State
	var prevTMs int64
	for i := range sc.Steps {
		step := &sc.Steps[i]
		if step.TMs < 0 {
			t.Fatalf("%s: step[%d] negative t_ms=%d", sc.Name, i, step.TMs)
		}
		if i > 0 && step.TMs < prevTMs {
			t.Fatalf("%s: step[%d] non-monotonic t_ms=%d < %d", sc.Name, i, step.TMs, prevTMs)
		}
		prevTMs = step.TMs

		if !step.Event.IsValid() {
			t.Fatalf("%s: step[%d] invalid event %q", sc.Name, i, step.Event)
		}
		if step.Event == rpc.EventTypeStateChanged {
			scEv := step.StateChanged
			if !scEv.State.IsValid() || !scEv.PreviousState.IsValid() {
				t.Fatalf("%s: step[%d] invalid state transition %q -> %q", sc.Name, i, scEv.PreviousState, scEv.State)
			}
			if scEv.PreviousState != curState {
				t.Fatalf("%s: step[%d] previous_state=%q != current=%q", sc.Name, i, scEv.PreviousState, curState)
			}
			if scEv.ReasonCode != nil && !rpc.IsValidReasonCode(rpc.ReasonCode(*scEv.ReasonCode)) {
				t.Fatalf("%s: step[%d] invalid reason_code %q", sc.Name, i, *scEv.ReasonCode)
			}
			curState = scEv.State
		}
		if step.Event == rpc.EventTypeTimelineEvent {
			tl := step.TimelineEvent
			if !tl.FromState.IsValid() || !tl.ToState.IsValid() || !rpc.IsValidReasonCode(rpc.ReasonCode(tl.ReasonCode)) {
				t.Fatalf("%s: step[%d] invalid timeline_event %+v", sc.Name, i, tl)
			}
		}

		env, raw, err := step.ToEnvelope(int64(i + 1))
		if err != nil {
			t.Fatalf("%s: step[%d].ToEnvelope: %v", sc.Name, i, err)
		}
		if env.Seq != int64(i+1) || env.Type != step.Event {
			t.Fatalf("%s: step[%d] envelope mismatch: %+v", sc.Name, i, env)
		}
		if err := rpc.CheckNoForbiddenFields(raw); err != nil {
			t.Fatalf("%s: step[%d] forbidden field: %v", sc.Name, i, err)
		}
	}
}

func TestScenarioExpectedOutcomes(t *testing.T) {
	loaded, err := LoadAllScenarios("scenarios")
	if err != nil {
		t.Fatalf("LoadAllScenarios: %v", err)
	}

	finalState := func(name string) (rpc.ConnectionState, string) {
		sc := loaded[name]
		st, reason := sc.Initial.State, ""
		for _, step := range sc.Steps {
			if step.StateChanged != nil {
				st = step.StateChanged.State
				reason = ""
				if step.StateChanged.ReasonCode != nil {
					reason = *step.StateChanged.ReasonCode
				}
			}
		}
		return st, reason
	}

	cases := []struct {
		name      string
		wantState rpc.ConnectionState
		wantCode  string
	}{
		{"happy-path", rpc.ConnectionStateConnectedVerified, ""},
		{"stall-16kb", rpc.ConnectionStateConnectedVerified, ""},
		{"stub-subscription", rpc.ConnectionStateAttention, string(rpc.ReasonSubStub)},
		{"hwid-limit", rpc.ConnectionStateAttention, string(rpc.ReasonHwidLimit)},
		{"quota-90", rpc.ConnectionStateAttention, string(rpc.ReasonSubQuota)},
		{"offline-flap", rpc.ConnectionStateConnectedVerified, ""},
		{"core-crash", rpc.ConnectionStateFault, string(rpc.ReasonCoreCrash)},
		{"expired", rpc.ConnectionStateAttention, string(rpc.ReasonSubExpired)},
		{"rollback-applying", rpc.ConnectionStateConnectedVerified, string(rpc.ReasonRollbackApplied)},
	}
	for _, tc := range cases {
		gotState, gotCode := finalState(tc.name)
		if gotState != tc.wantState || gotCode != tc.wantCode {
			t.Fatalf("%s: final=(%q,%q), want=(%q,%q)", tc.name, gotState, gotCode, tc.wantState, tc.wantCode)
		}
	}

	var sawQuota90 bool
	for _, step := range loaded["quota-90"].Steps {
		if step.UserInfo != nil && step.UserInfo.UserInfo.TotalBytes > 0 {
			used := step.UserInfo.UserInfo.UploadBytes + step.UserInfo.UserInfo.DownloadBytes
			if used*100 >= step.UserInfo.UserInfo.TotalBytes*90 && used < step.UserInfo.UserInfo.TotalBytes {
				sawQuota90 = true
			}
		}
	}
	if !sawQuota90 {
		t.Fatal("quota-90 scenario did not emit a 90% usage UserInfo event prior to exhaustion")
	}

	var sawStallDegraded bool
	for _, step := range loaded["stall-16kb"].Steps {
		if step.StateChanged != nil && step.StateChanged.State == rpc.ConnectionStateDegraded &&
			step.StateChanged.ReasonCode != nil && *step.StateChanged.ReasonCode == string(rpc.ReasonNodeStall16kb) {
			sawStallDegraded = true
		}
	}
	if !sawStallDegraded {
		t.Fatal("stall-16kb scenario did not transition through Degraded{NODE_STALL_16KB}")
	}
}

func TestParseScenarioRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "invalid_initial_state",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: BogusState\n  mode: vpn\nsteps:\n  - t_ms: 0\n    event: Speed\n    speed: {vpn_down_bps: 10, vpn_up_bps: 5, timestamp_unix: 1}\n",
			wantErr: "invalid state",
		},
		{
			name:    "invalid_step_state",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\nsteps:\n  - t_ms: 0\n    event: StateChanged\n    state_changed: {state: NotAState, previous_state: Idle, mode: vpn}\n",
			wantErr: "invalid state",
		},
		{
			name:    "invalid_reason_code",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\nsteps:\n  - t_ms: 0\n    event: StateChanged\n    state_changed: {state: Attention, previous_state: Idle, mode: vpn, reason_code: NOT_REAL}\n",
			wantErr: "unknown reason_code",
		},
		{
			name:    "invalid_timeline_reason_code",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\nsteps:\n  - t_ms: 0\n    event: TimelineEvent\n    timeline_event: {id: e1, timestamp_unix: 1, from_state: Idle, to_state: Fault, reason_code: UNKNOWN}\n",
			wantErr: "invalid timeline_event.reason_code",
		},
		{
			name:    "non_monotonic_timestamps",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\nsteps:\n  - t_ms: 500\n    event: StateChanged\n    state_changed: {state: Starting, previous_state: Idle, mode: vpn}\n  - t_ms: 400\n    event: StateChanged\n    state_changed: {state: ConnectedUnverified, previous_state: Starting, mode: vpn}\n",
			wantErr: "non-monotonic",
		},
		{
			name:    "broken_state_ordering",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\nsteps:\n  - t_ms: 0\n    event: StateChanged\n    state_changed: {state: Starting, previous_state: Probing, mode: vpn}\n",
			wantErr: "state transition ordering mismatch",
		},
		{
			name:    "unknown_yaml_field",
			yaml:    "schema_version: 1\nname: bad\ndescription: d\ninitial:\n  state: Idle\n  mode: vpn\n  rawJson: \"{}\"\nsteps:\n  - t_ms: 0\n    event: Speed\n    speed: {vpn_down_bps: 10, vpn_up_bps: 5, timestamp_unix: 1}\n",
			wantErr: "decode YAML",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseScenario([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestParseScenarioRejectsOversizedInitialPayloads(t *testing.T) {
	oversized := strings.Repeat("a", rpc.MaxMessageBytes+1024)
	speedStep := "steps:\n  - t_ms: 0\n    event: Speed\n    speed: {vpn_down_bps: 10, vpn_up_bps: 5, timestamp_unix: 1}\n"

	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "oversized_initial_snapshot",
			yaml: fmt.Sprintf("schema_version: 1\nname: big_snap\ndescription: oversized\ninitial:\n  state: Idle\n  mode: vpn\n  reason_detail: %q\n%s", oversized, speedStep),
		},
		{
			name: "oversized_initial_subscription",
			yaml: fmt.Sprintf("schema_version: 1\nname: big_sub\ndescription: oversized\ninitial:\n  state: Idle\n  mode: vpn\n  subscriptions:\n    - id: sub-1\n      title: BigSub\n      entries:\n        - {id: e1, subscription_id: sub-1, kind: single, remarks: %q}\n%s", oversized, speedStep),
		},
		{
			name: "oversized_initial_settings",
			yaml: fmt.Sprintf("schema_version: 1\nname: big_cfg\ndescription: oversized\ninitial:\n  state: Idle\n  mode: vpn\n  settings: {zapret_strategy_id: %q}\n%s", oversized, speedStep),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseScenario([]byte(tc.yaml)); !errors.Is(err, rpc.ErrMessageTooLarge) {
				t.Fatalf("expected rpc.ErrMessageTooLarge, got %v", err)
			}
		})
	}
}
