package enginesim_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
)

func fsmFixtureBytes(t *testing.T) []byte {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	path := filepath.Clean(filepath.Join(wd, "..", ".contracts", "fixtures", "fsm_transitions_v3_5.json"))
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fsm fixture %s: %v", path, err)
	}
	return b
}

func TestAllNineCanonicalScenariosLoadAndValidateAgainstFSMFixture(t *testing.T) {
	fixBytes := fsmFixtureBytes(t)
	scenarios, err := enginesim.LoadAllScenarios()
	if err != nil {
		t.Fatalf("LoadAllScenarios: %v", err)
	}
	if len(scenarios) != 9 {
		t.Fatalf("expected 9 canonical scenarios, got %d", len(scenarios))
	}

	seen := make(map[string]bool, len(scenarios))
	for _, sc := range scenarios {
		seen[sc.Name] = true
		if err := enginesim.ValidateScenarioAgainstFixture(sc, fixBytes); err != nil {
			t.Fatalf("scenario %q failed FSM fixture validation: %v", sc.Name, err)
		}
	}
	for _, expected := range enginesim.CanonicalScenarioNames {
		if !seen[expected] {
			t.Fatalf("missing canonical scenario %q", expected)
		}
	}
}

func TestScenarioValidationRejectsIllegalAndForbiddenTransitions(t *testing.T) {
	fixBytes := fsmFixtureBytes(t)

	negCases := []struct {
		name string
		sc   *enginesim.Scenario
	}{
		{
			name: "forbidden_idle_to_connected_verified",
			sc: &enginesim.Scenario{
				Name:         "bad-direct",
				InitialState: string(orchestrator.StateIdle),
				ConnectSteps: []enginesim.ScenarioStep{
					{
						From:  string(orchestrator.StateIdle),
						Event: string(orchestrator.EventPhase2Passed),
						To:    string(orchestrator.StateConnectedVerified),
					},
				},
			},
		},
		{
			name: "forbidden_attention_to_starting",
			sc: &enginesim.Scenario{
				Name:         "bad-attention",
				InitialState: string(orchestrator.StateIdle),
				ConnectSteps: []enginesim.ScenarioStep{
					{
						TransitionID: "TR-20",
						From:         string(orchestrator.StateIdle),
						Event:        string(orchestrator.EventAttentionRequired),
						To:           string(orchestrator.StateAttention),
						ReasonCode:   "REASON_CODE_SUB_EXPIRED",
					},
					{
						From:  string(orchestrator.StateAttention),
						Event: string(orchestrator.EventConnect),
						To:    string(orchestrator.StateStarting),
					},
				},
			},
		},
		{
			name: "unknown_initial_state",
			sc: &enginesim.Scenario{
				Name:         "bad-init",
				InitialState: "NonExistentState",
				ConnectSteps: []enginesim.ScenarioStep{
					{From: "Idle", Event: "Connect", To: "Probing"},
				},
			},
		},
	}

	for _, tc := range negCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := enginesim.ValidateScenarioAgainstFixture(tc.sc, fixBytes); err == nil {
				t.Fatalf("expected scenario %q to be rejected", tc.name)
			}
		})
	}

	if _, err := enginesim.LoadScenario("non-existent-scenario-name"); err == nil {
		t.Fatal("expected LoadScenario to fail on unknown scenario name")
	}

	badYAMLPath := filepath.Join(t.TempDir(), "malformed.yaml")
	if err := os.WriteFile(badYAMLPath, []byte("name: broken\nunknown_field: 123\n"), 0o600); err != nil {
		t.Fatalf("write malformed yaml: %v", err)
	}
	if _, err := enginesim.LoadScenario(badYAMLPath); err == nil {
		t.Fatal("expected LoadScenario to reject unknown YAML fields")
	}
}
