package enginesim

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"gopkg.in/yaml.v3"
)

//go:embed scenarios/*.yaml
var embeddedScenarios embed.FS

// CanonicalScenarioNames lists all 9 TDD v3.5 section 9.3 scenarios.
var CanonicalScenarioNames = []string{
	"happy-path",
	"stall-16kb",
	"stub-subscription",
	"hwid-limit",
	"quota-90",
	"offline-flap",
	"core-crash",
	"expired",
	"rollback-applying",
}

// Scenario defines a declarative YAML replay script for engine-sim.
type Scenario struct {
	Name            string                `yaml:"name"`
	Description     string                `yaml:"description"`
	InitialState    string                `yaml:"initial_state"`
	Mode            string                `yaml:"mode"`
	Subscription    ScenarioSubscription  `yaml:"subscription"`
	Servers         []ScenarioServer      `yaml:"servers"`
	Zapret          ScenarioZapret        `yaml:"zapret"`
	ConnectSteps    []ScenarioStep        `yaml:"connect_steps"`
	DisconnectSteps []ScenarioStep        `yaml:"disconnect_steps"`
	ApplySteps      []ScenarioStep        `yaml:"apply_steps"`
	ResetSteps      []ScenarioStep        `yaml:"reset_steps"`
}

// ScenarioSubscription configures SubscriptionInfo in a scenario.
type ScenarioSubscription struct {
	ID                  string       `yaml:"id"`
	Title               string       `yaml:"title"`
	UploadBytes         uint64       `yaml:"upload_bytes"`
	DownloadBytes       uint64       `yaml:"download_bytes"`
	TotalBytes          uint64       `yaml:"total_bytes"`
	ExpireUnix          int64        `yaml:"expire_unix"`
	ServerNowUnix       int64        `yaml:"server_now_unix"`
	IsExpired           bool         `yaml:"is_expired"`
	RemainingSeconds    int64        `yaml:"remaining_seconds"`
	DaysRemaining       int32        `yaml:"days_remaining"`
	HoursRemaining      int32        `yaml:"hours_remaining"`
	IsUnlimited         bool         `yaml:"is_unlimited"`
	IsQuotaExceeded     bool         `yaml:"is_quota_exceeded"`
	UsagePercent        uint32       `yaml:"usage_percent"`
	ShowRenewButton     bool         `yaml:"show_renew_button"`
	ExpireButtonLink    string       `yaml:"expire_button_link"`
	ProfileWebPageURL   string       `yaml:"profile_web_page_url"`
	SupportURL          string       `yaml:"support_url"`
	UpdateIntervalHours uint32       `yaml:"update_interval_hours"`
	AnnounceText        string       `yaml:"announce_text"`
	AnnounceSHA256      string       `yaml:"announce_sha256"`
	AnnounceURL         string       `yaml:"announce_url"`
	AlwaysHwidEnabled   bool         `yaml:"always_hwid_enabled"`
	AutoconnectEnabled  bool         `yaml:"autoconnect_enabled"`
	AutoconnectType     string       `yaml:"autoconnect_type"`
	NoLimitXHTTP        bool         `yaml:"no_limit_xhttp"`
	LastUpdatedUnix     int64        `yaml:"last_updated_unix"`
	IsStub              bool         `yaml:"is_stub"`
	Hwid                ScenarioHwid `yaml:"hwid"`
}

// ScenarioHwid configures HwidInfo in a scenario.
type ScenarioHwid struct {
	MaskedHwid           string `yaml:"masked_hwid"`
	DeviceModel          string `yaml:"device_model"`
	DeviceOS             string `yaml:"device_os"`
	HwidActive           bool   `yaml:"hwid_active"`
	HwidLimit            uint32 `yaml:"hwid_limit"`
	HwidMaxDevicesReached bool  `yaml:"hwid_max_devices_reached"`
	HwidNotSupported     bool   `yaml:"hwid_not_supported"`
	LastHTTPStatus       uint32 `yaml:"last_http_status"`
}

// ScenarioServer configures a ServerSummary entry in a scenario.
type ScenarioServer struct {
	EntryID             string   `yaml:"entry_id"`
	SubscriptionID      string   `yaml:"subscription_id"`
	Remarks             string   `yaml:"remarks"`
	Description         string   `yaml:"description"`
	CountryCode         string   `yaml:"country_code"`
	ServerClass         string   `yaml:"server_class"`
	NetworkTags         []string `yaml:"network_tags"`
	IsFavorite          bool     `yaml:"is_favorite"`
	IsLastUsed          bool     `yaml:"is_last_used"`
	LatencyMs           int32    `yaml:"latency_ms"`
	PingCachedAtUnix    int64    `yaml:"ping_cached_at_unix"`
	ExitIP              string   `yaml:"exit_ip"`
	GeoCountryCode      string   `yaml:"geo_country_code"`
	QuarantineUntilUnix int64    `yaml:"quarantine_until_unix"`
	NodeCount           uint32   `yaml:"node_count"`
	ActiveOutboundTag   string   `yaml:"active_outbound_tag"`
}

// ScenarioZapret configures ZapretStatus in a scenario.
type ScenarioZapret struct {
	Installed         bool                   `yaml:"installed"`
	Version           string                 `yaml:"version"`
	PreviousVersion   string                 `yaml:"previous_version"`
	RollbackAvailable bool                   `yaml:"rollback_available"`
	Running           bool                   `yaml:"running"`
	ActiveStrategyID  string                 `yaml:"active_strategy_id"`
	GameFilterMode    string                 `yaml:"game_filter_mode"`
	IpsetMode         string                 `yaml:"ipset_mode"`
	LastError         string                 `yaml:"last_error"`
	Strategies        []ScenarioZapretStrat  `yaml:"strategies"`
}

// ScenarioZapretStrat defines an allowlisted Zapret strategy entry.
type ScenarioZapretStrat struct {
	ID          string `yaml:"id"`
	DisplayName string `yaml:"display_name"`
	Description string `yaml:"description"`
	Recommended bool   `yaml:"recommended"`
}

// ScenarioGuard supplies predicate inputs for FSM transition validation.
type ScenarioGuard struct {
	HasLastGood         bool `yaml:"has_last_good"`
	HasLiveCandidate    bool `yaml:"has_live_candidate"`
	LiveConfigChanged   bool `yaml:"live_config_changed"`
	FromApplying        bool `yaml:"from_applying"`
	ConsecutiveFailures int  `yaml:"consecutive_failures"`
}

// ScenarioSpeed defines an optional SpeedEvent payload emitted on a step.
type ScenarioSpeed struct {
	VpnDownBps      uint64 `yaml:"vpn_down_bps"`
	VpnUpBps        uint64 `yaml:"vpn_up_bps"`
	DirectDownBps   uint64 `yaml:"direct_down_bps"`
	DirectUpBps     uint64 `yaml:"direct_up_bps"`
	VpnTotalRxBytes uint64 `yaml:"vpn_total_rx_bytes"`
	VpnTotalTxBytes uint64 `yaml:"vpn_total_tx_bytes"`
}

// ScenarioStep defines one FSM transition step during scenario replay.
type ScenarioStep struct {
	TransitionID      string         `yaml:"transition_id"`
	From              string         `yaml:"from"`
	Event             string         `yaml:"event"`
	To                string         `yaml:"to"`
	ReasonCode        string         `yaml:"reason_code"`
	DelayMs           int            `yaml:"delay_ms"`
	Guard             ScenarioGuard  `yaml:"guard"`
	ActiveEntryID     string         `yaml:"active_entry_id"`
	ActiveOutboundTag string         `yaml:"active_outbound_tag"`
	ExitIP            string         `yaml:"exit_ip"`
	ExitCountryCode   string         `yaml:"exit_country_code"`
	PreviousExitIP    string         `yaml:"previous_exit_ip"`
	ActiveLatencyMs   int32          `yaml:"active_latency_ms"`
	ProbeCompleted    uint32         `yaml:"probe_completed"`
	ProbeTotal        uint32         `yaml:"probe_total"`
	Detail            string         `yaml:"detail"`
	Speed             *ScenarioSpeed `yaml:"speed"`
}

// LoadScenario loads a scenario from a file path or canonical scenario name.
func LoadScenario(nameOrPath string) (*Scenario, error) {
	trimmed := strings.TrimSpace(nameOrPath)
	if trimmed == "" {
		return nil, errors.New("engine-sim: scenario name or path is required")
	}

	candidates := []string{trimmed}
	if !strings.HasSuffix(strings.ToLower(trimmed), ".yaml") && !strings.HasSuffix(strings.ToLower(trimmed), ".yml") {
		candidates = append(candidates,
			filepath.Join("scenarios", trimmed+".yaml"),
			filepath.Join("engine-sim", "scenarios", trimmed+".yaml"),
		)
	}

	var data []byte
	var readErr error
	for _, path := range candidates {
		if b, err := os.ReadFile(path); err == nil {
			data = b
			break
		} else {
			readErr = err
		}
	}

	if data == nil {
		embedName := strings.TrimSuffix(filepath.Base(trimmed), filepath.Ext(trimmed))
		if b, err := embeddedScenarios.ReadFile("scenarios/" + embedName + ".yaml"); err == nil {
			data = b
		} else if readErr != nil {
			return nil, fmt.Errorf("engine-sim: load scenario %q: %w", nameOrPath, readErr)
		} else {
			return nil, fmt.Errorf("engine-sim: load scenario %q: %w", nameOrPath, err)
		}
	}

	var sc Scenario
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&sc); err != nil {
		return nil, fmt.Errorf("engine-sim: parse scenario %q: %w", nameOrPath, err)
	}
	if strings.TrimSpace(sc.Name) == "" {
		sc.Name = strings.TrimSuffix(filepath.Base(trimmed), filepath.Ext(trimmed))
	}
	if err := ValidateScenarioFSM(&sc); err != nil {
		return nil, err
	}
	return &sc, nil
}

// LoadAllScenarios loads and validates all 9 canonical TDD v3.5 scenarios.
func LoadAllScenarios() ([]*Scenario, error) {
	out := make([]*Scenario, 0, len(CanonicalScenarioNames))
	for _, name := range CanonicalScenarioNames {
		sc, err := LoadScenario(name)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, nil
}

// ValidateScenarioFSM validates every step sequence in sc against the canonical
// Go FSM transition table and forbidden transitions.
func ValidateScenarioFSM(sc *Scenario) error {
	if sc == nil {
		return errors.New("engine-sim: nil scenario")
	}
	if strings.TrimSpace(sc.Name) == "" {
		return errors.New("engine-sim: scenario name is required")
	}
	initState := orchestrator.State(strings.TrimSpace(sc.InitialState))
	if !slices.Contains(orchestrator.AllStates, initState) {
		return fmt.Errorf("engine-sim: scenario %q has unknown initial_state %q", sc.Name, sc.InitialState)
	}
	if len(sc.ConnectSteps) == 0 {
		return fmt.Errorf("engine-sim: scenario %q must define at least one connect_step", sc.Name)
	}

	endState, err := validateStepChain(sc.Name, "connect_steps", initState, sc.ConnectSteps)
	if err != nil {
		return err
	}

	if len(sc.ApplySteps) > 0 {
		if _, err := validateStepChain(sc.Name, "apply_steps", orchestrator.StateConnectedVerified, sc.ApplySteps); err != nil {
			return err
		}
	}

	if len(sc.DisconnectSteps) > 0 {
		discStart := endState
		if !orchestrator.IsActiveState(discStart) {
			discStart = orchestrator.StateConnectedVerified
		}
		finalDisc, err := validateStepChain(sc.Name, "disconnect_steps", discStart, sc.DisconnectSteps)
		if err != nil {
			return err
		}
		if finalDisc != orchestrator.StateIdle {
			return fmt.Errorf("engine-sim: scenario %q disconnect_steps must end in Idle, got %s", sc.Name, finalDisc)
		}
	}

	if len(sc.ResetSteps) > 0 {
		resetStart := endState
		if resetStart != orchestrator.StateAttention && resetStart != orchestrator.StateFault {
			resetStart = orchestrator.StateAttention
		}
		finalReset, err := validateStepChain(sc.Name, "reset_steps", resetStart, sc.ResetSteps)
		if err != nil {
			return err
		}
		if finalReset != orchestrator.StateIdle {
			return fmt.Errorf("engine-sim: scenario %q reset_steps must end in Idle, got %s", sc.Name, finalReset)
		}
	}

	return nil
}

func validateStepChain(scenarioName, chainName string, startState orchestrator.State, steps []ScenarioStep) (orchestrator.State, error) {
	cur := startState
	fromApplying := cur == orchestrator.StateApplying
	for i, step := range steps {
		fromDeclared := strings.TrimSpace(step.From)
		if fromDeclared != "" && fromDeclared != "*" && orchestrator.State(fromDeclared) != cur {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: expected current state %s, step declares from=%q", scenarioName, chainName, i, cur, step.From)
		}
		target := orchestrator.State(strings.TrimSpace(step.To))
		if !slices.Contains(orchestrator.AllStates, target) {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: unknown target state %q", scenarioName, chainName, i, step.To)
		}

		reason, err := parseReasonCode(step.ReasonCode)
		if err != nil {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: %w", scenarioName, chainName, i, err)
		}
		gctx := orchestrator.GuardContext{
			HasLastGood:         step.Guard.HasLastGood,
			HasLiveCandidate:    step.Guard.HasLiveCandidate,
			LiveConfigChanged:   step.Guard.LiveConfigChanged,
			FromApplying:        step.Guard.FromApplying || fromApplying,
			ConsecutiveFailures: step.Guard.ConsecutiveFailures,
		}
		switch orchestrator.Event(step.Event) {
		case orchestrator.EventChannelDegraded:
			gctx.DegradeReason = reason
		case orchestrator.EventAttentionRequired:
			gctx.AttentionReason = reason
		}

		res, err := orchestrator.EvaluateTransition(cur, orchestrator.Event(step.Event), gctx)
		if err != nil {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d] (%s + %s -> %s): %w", scenarioName, chainName, i, cur, step.Event, target, err)
		}
		if res.To != target {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: FSM produced %s, step declares %s", scenarioName, chainName, i, res.To, target)
		}
		if step.TransitionID != "" && res.TransitionID != step.TransitionID {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: FSM matched %s, step declares %s", scenarioName, chainName, i, res.TransitionID, step.TransitionID)
		}
		if err := orchestrator.ValidateDirectTransition(cur, target); err != nil {
			return "", fmt.Errorf("engine-sim: scenario %q %s[%d]: %w", scenarioName, chainName, i, err)
		}

		if target == orchestrator.StateApplying {
			fromApplying = true
		} else if target == orchestrator.StateConnectedVerified || target == orchestrator.StateIdle || target == orchestrator.StateFault || target == orchestrator.StateAttention {
			fromApplying = false
		}
		cur = target
	}
	return cur, nil
}

type fsmFixtureDoc struct {
	States      []string `json:"states"`
	Transitions []struct {
		ID    string   `json:"id"`
		From  []string `json:"from"`
		Event string   `json:"event"`
		Guard string   `json:"guard"`
		To    string   `json:"to"`
	} `json:"transitions"`
	ForbiddenTransitions []struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Reason string `json:"reason"`
	} `json:"forbidden_transitions"`
}

// ValidateScenarioAgainstFixture cross-checks every transition in sc directly
// against the raw JSON of .contracts/fixtures/fsm_transitions_v3_5.json.
func ValidateScenarioAgainstFixture(sc *Scenario, fixtureJSON []byte) error {
	if err := ValidateScenarioFSM(sc); err != nil {
		return err
	}
	var fix fsmFixtureDoc
	if err := json.Unmarshal(fixtureJSON, &fix); err != nil {
		return fmt.Errorf("engine-sim: parse fsm fixture: %w", err)
	}

	checkChain := func(chainName string, start orchestrator.State, steps []ScenarioStep) error {
		cur := string(start)
		for i, step := range steps {
			if !slices.Contains(fix.States, cur) {
				return fmt.Errorf("scenario %q %s[%d]: state %q not in fixture", sc.Name, chainName, i, cur)
			}
			if !slices.Contains(fix.States, step.To) {
				return fmt.Errorf("scenario %q %s[%d]: target %q not in fixture", sc.Name, chainName, i, step.To)
			}
			for _, fb := range fix.ForbiddenTransitions {
				if fb.From == cur && fb.To == step.To {
					return fmt.Errorf("scenario %q %s[%d]: forbidden transition %s -> %s (%s)", sc.Name, chainName, i, cur, step.To, fb.Reason)
				}
			}
			matched := false
			for _, tr := range fix.Transitions {
				if tr.Event != step.Event || tr.To != step.To {
					continue
				}
				if step.TransitionID != "" && tr.ID != step.TransitionID {
					continue
				}
				if slices.Contains(tr.From, "*") || slices.Contains(tr.From, cur) {
					matched = true
					break
				}
			}
			if !matched {
				return fmt.Errorf("scenario %q %s[%d]: no fixture transition for (%s, %s -> %s, id=%s)", sc.Name, chainName, i, cur, step.Event, step.To, step.TransitionID)
			}
			cur = step.To
		}
		return nil
	}

	initState := orchestrator.State(strings.TrimSpace(sc.InitialState))
	if err := checkChain("connect_steps", initState, sc.ConnectSteps); err != nil {
		return err
	}
	endState := orchestrator.State(sc.ConnectSteps[len(sc.ConnectSteps)-1].To)
	if len(sc.ApplySteps) > 0 {
		if err := checkChain("apply_steps", orchestrator.StateConnectedVerified, sc.ApplySteps); err != nil {
			return err
		}
	}
	if len(sc.DisconnectSteps) > 0 {
		discStart := endState
		if !orchestrator.IsActiveState(discStart) {
			discStart = orchestrator.StateConnectedVerified
		}
		if err := checkChain("disconnect_steps", discStart, sc.DisconnectSteps); err != nil {
			return err
		}
	}
	if len(sc.ResetSteps) > 0 {
		resetStart := endState
		if resetStart != orchestrator.StateAttention && resetStart != orchestrator.StateFault {
			resetStart = orchestrator.StateAttention
		}
		if err := checkChain("reset_steps", resetStart, sc.ResetSteps); err != nil {
			return err
		}
	}
	return nil
}

func parseConnectionMode(raw string) enginev1.ConnectionMode {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if v, ok := enginev1.ConnectionMode_value[key]; ok {
		return enginev1.ConnectionMode(v)
	}
	switch key {
	case "VPN":
		return enginev1.ConnectionMode_CONNECTION_MODE_VPN
	case "ZAPRET":
		return enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
	case "HYBRID":
		return enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
	default:
		return enginev1.ConnectionMode_CONNECTION_MODE_VPN
	}
}

func parseReasonCode(raw string) (enginev1.ReasonCode, error) {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if key == "" {
		return enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, nil
	}
	if v, ok := enginev1.ReasonCode_value[key]; ok {
		return enginev1.ReasonCode(v), nil
	}
	if v, ok := enginev1.ReasonCode_value["REASON_CODE_"+key]; ok {
		return enginev1.ReasonCode(v), nil
	}
	return enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, fmt.Errorf("unknown reason_code %q", raw)
}

func parseServerClass(raw string) enginev1.ServerClass {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if v, ok := enginev1.ServerClass_value[key]; ok {
		return enginev1.ServerClass(v)
	}
	if v, ok := enginev1.ServerClass_value["SERVER_CLASS_"+key]; ok {
		return enginev1.ServerClass(v)
	}
	return enginev1.ServerClass_SERVER_CLASS_SINGLE
}

func parseGameFilterMode(raw string) enginev1.ZapretGameFilterMode {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if v, ok := enginev1.ZapretGameFilterMode_value[key]; ok {
		return enginev1.ZapretGameFilterMode(v)
	}
	return enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE
}

func parseIpsetMode(raw string) enginev1.ZapretIpsetMode {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if v, ok := enginev1.ZapretIpsetMode_value[key]; ok {
		return enginev1.ZapretIpsetMode(v)
	}
	return enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST
}
