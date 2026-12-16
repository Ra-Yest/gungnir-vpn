// Package orchestrator implements the single-goroutine v3.5 FSM actor,
// declarative transition table, Mermaid diagram generator, hash-keyed
// prewarming cache, and CoreRunner lifecycle abstraction.
package orchestrator

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

// State represents a canonical TDD v3.5 Section 4.2 FSM state.
type State string

const (
	StateIdle                State = "Idle"
	StateProbing             State = "Probing"
	StateStarting            State = "Starting"
	StateConnectedUnverified State = "ConnectedUnverified"
	StateConnectedVerified   State = "ConnectedVerified"
	StateApplying            State = "Applying"
	StateRollback            State = "Rollback"
	StateVerifying           State = "Verifying"
	StateDegraded            State = "Degraded"
	StateSwitching           State = "Switching"
	StateQuarantine          State = "Quarantine"
	StateFailover            State = "Failover"
	StateOffline             State = "Offline"
	StateSuspended           State = "Suspended"
	StateAttention           State = "Attention"
	StateFault               State = "Fault"
	StateStopping            State = "Stopping"
	stateWildcard            State = "*"
)

// AllStates lists all 17 canonical v3.5 states in specification order.
var AllStates = []State{
	StateIdle,
	StateProbing,
	StateStarting,
	StateConnectedUnverified,
	StateConnectedVerified,
	StateApplying,
	StateRollback,
	StateVerifying,
	StateDegraded,
	StateSwitching,
	StateQuarantine,
	StateFailover,
	StateOffline,
	StateSuspended,
	StateAttention,
	StateFault,
	StateStopping,
}

// ActiveStates lists the 13 active connection states matching fsm_transitions_v3_5.json.
var ActiveStates = []State{
	StateProbing,
	StateStarting,
	StateConnectedUnverified,
	StateConnectedVerified,
	StateApplying,
	StateRollback,
	StateVerifying,
	StateDegraded,
	StateSwitching,
	StateQuarantine,
	StateFailover,
	StateOffline,
	StateSuspended,
}

// IsActiveState reports whether s is one of the 13 active states.
func IsActiveState(s State) bool {
	return slices.Contains(ActiveStates, s)
}

// ToProto converts a canonical State to the Protobuf ConnectionState enum.
func (s State) ToProto() enginev1.ConnectionState {
	switch s {
	case StateIdle:
		return enginev1.ConnectionState_CONNECTION_STATE_IDLE
	case StateProbing:
		return enginev1.ConnectionState_CONNECTION_STATE_PROBING
	case StateStarting:
		return enginev1.ConnectionState_CONNECTION_STATE_STARTING
	case StateConnectedUnverified:
		return enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED
	case StateConnectedVerified:
		return enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED
	case StateApplying:
		return enginev1.ConnectionState_CONNECTION_STATE_APPLYING
	case StateRollback:
		return enginev1.ConnectionState_CONNECTION_STATE_ROLLBACK
	case StateVerifying:
		return enginev1.ConnectionState_CONNECTION_STATE_VERIFYING
	case StateDegraded:
		return enginev1.ConnectionState_CONNECTION_STATE_DEGRADED
	case StateSwitching:
		return enginev1.ConnectionState_CONNECTION_STATE_SWITCHING
	case StateQuarantine:
		return enginev1.ConnectionState_CONNECTION_STATE_QUARANTINE
	case StateFailover:
		return enginev1.ConnectionState_CONNECTION_STATE_FAILOVER
	case StateOffline:
		return enginev1.ConnectionState_CONNECTION_STATE_OFFLINE
	case StateSuspended:
		return enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED
	case StateAttention:
		return enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
	case StateFault:
		return enginev1.ConnectionState_CONNECTION_STATE_FAULT
	case StateStopping:
		return enginev1.ConnectionState_CONNECTION_STATE_STOPPING
	default:
		return enginev1.ConnectionState_CONNECTION_STATE_UNSPECIFIED
	}
}

// StateFromProto converts a Protobuf ConnectionState enum to State, degrading unknown values safely.
func StateFromProto(cs enginev1.ConnectionState) State {
	switch cs {
	case enginev1.ConnectionState_CONNECTION_STATE_IDLE:
		return StateIdle
	case enginev1.ConnectionState_CONNECTION_STATE_PROBING:
		return StateProbing
	case enginev1.ConnectionState_CONNECTION_STATE_STARTING:
		return StateStarting
	case enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED:
		return StateConnectedUnverified
	case enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED:
		return StateConnectedVerified
	case enginev1.ConnectionState_CONNECTION_STATE_APPLYING:
		return StateApplying
	case enginev1.ConnectionState_CONNECTION_STATE_ROLLBACK:
		return StateRollback
	case enginev1.ConnectionState_CONNECTION_STATE_VERIFYING:
		return StateVerifying
	case enginev1.ConnectionState_CONNECTION_STATE_DEGRADED:
		return StateDegraded
	case enginev1.ConnectionState_CONNECTION_STATE_SWITCHING:
		return StateSwitching
	case enginev1.ConnectionState_CONNECTION_STATE_QUARANTINE:
		return StateQuarantine
	case enginev1.ConnectionState_CONNECTION_STATE_FAILOVER:
		return StateFailover
	case enginev1.ConnectionState_CONNECTION_STATE_OFFLINE:
		return StateOffline
	case enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED:
		return StateSuspended
	case enginev1.ConnectionState_CONNECTION_STATE_ATTENTION:
		return StateAttention
	case enginev1.ConnectionState_CONNECTION_STATE_FAULT:
		return StateFault
	case enginev1.ConnectionState_CONNECTION_STATE_STOPPING:
		return StateStopping
	default:
		return ""
	}
}

// Event identifies a canonical FSM input event.
type Event string

const (
	EventConnect              Event = "Connect"
	EventCandidateSelected    Event = "CandidateSelected"
	EventCoreStarted          Event = "CoreStarted"
	EventPhase2Passed         Event = "Phase2Passed"
	EventChannelDegraded      Event = "ChannelDegraded"
	EventSwitchNode           Event = "SwitchNode"
	EventSwitchCompleted      Event = "SwitchCompleted"
	EventNoLiveCandidates     Event = "NoLiveCandidates"
	EventInitiateFailover     Event = "InitiateFailover"
	EventApplySettings        Event = "ApplySettings"
	EventApplySubmitted       Event = "ApplySubmitted"
	EventApplyTimeout15s      Event = "ApplyTimeout15s"
	EventRollbackRestored     Event = "RollbackRestored"
	EventNetworkLost3s        Event = "NetworkLost3s"
	EventOsSuspend            Event = "OsSuspend"
	EventNetChanged           Event = "NetChanged"
	EventNetSwitchReady       Event = "NetSwitchReady"
	EventAttentionRequired    Event = "AttentionRequired"
	EventCoreStartFailed      Event = "CoreStartFailed"
	EventDisconnect           Event = "Disconnect"
	EventCoreStopped          Event = "CoreStopped"
	EventUserResetOrReconnect Event = "UserResetOrReconnect"
)

// Timers holds all canonical v3.5 FSM and Watchdog timer parameters.
type Timers struct {
	Phase2VerifyTimeout              time.Duration
	ApplyingRollbackTimeout          time.Duration
	OfflineDebounce                  time.Duration
	NetChangedSoftStart              time.Duration
	QuarantineBackoff                []time.Duration
	MinSwitchInterval                time.Duration
	FlapGuardSwitches                int
	FlapGuardWindow                  time.Duration
	ConsecutiveStartFailuresForFault int
	BalancerDriftCheckInterval       time.Duration
	StandbyTTL                       time.Duration
	BackoffInitial                   time.Duration
	BackoffMax                       time.Duration
}

// DefaultTimers returns the canonical TDD v3.5 timer values from fsm_transitions_v3_5.json.
func DefaultTimers() Timers {
	return Timers{
		Phase2VerifyTimeout:     6 * time.Second,
		ApplyingRollbackTimeout: 15 * time.Second,
		OfflineDebounce:         3 * time.Second,
		NetChangedSoftStart:     30 * time.Second,
		QuarantineBackoff: []time.Duration{
			2 * time.Minute,
			10 * time.Minute,
			60 * time.Minute,
		},
		MinSwitchInterval:                20 * time.Second,
		FlapGuardSwitches:                3,
		FlapGuardWindow:                  120 * time.Second,
		ConsecutiveStartFailuresForFault: 3,
		BalancerDriftCheckInterval:       5 * time.Second,
		StandbyTTL:                       30 * time.Second,
		BackoffInitial:                   100 * time.Millisecond,
		BackoffMax:                       30 * time.Second,
	}
}

// GuardContext provides the runtime predicates evaluated by FSM guards.
type GuardContext struct {
	HasLastGood         bool
	HasLiveCandidate    bool
	LiveConfigChanged   bool
	FromApplying        bool
	DegradeReason       enginev1.ReasonCode
	AttentionReason     enginev1.ReasonCode
	ConsecutiveFailures int
	FaultThreshold      int
}

// TransitionSpec declares a single FSM transition rule matching fsm_transitions_v3_5.json.
type TransitionSpec struct {
	ID     string
	From   []State
	Event  Event
	Guard  string
	To     State
	Action string
	check  func(from State, ctx GuardContext) bool
}

// ForbiddenTransition declares a transition that is explicitly forbidden by the v3.5 contract.
type ForbiddenTransition struct {
	From   State
	To     State
	Reason string
}

// ForbiddenTransitions lists the explicitly forbidden transitions from fsm_transitions_v3_5.json.
var ForbiddenTransitions = []ForbiddenTransition{
	{
		From:   StateIdle,
		To:     StateConnectedVerified,
		Reason: "Must pass through Starting and ConnectedUnverified (Phase 2 verification)",
	},
	{
		From:   StateAttention,
		To:     StateStarting,
		Reason: "Attention stops automatic retries; must return via explicit user action",
	},
	{
		From:   StateConnectedVerified,
		To:     StateFault,
		Reason: "Live channel degradation goes through Degraded/Switching, not immediate Fault",
	},
}

// Transitions is the canonical declarative FSM transition table (TR-01 .. TR-24).
var Transitions = []TransitionSpec{
	{
		ID:     "TR-01",
		From:   []State{StateIdle},
		Event:  EventConnect,
		Guard:  "has_last_good",
		To:     StateStarting,
		Action: "Load prewarmed patch, run trimmed testXray, start core and Zapret per mode",
		check:  func(_ State, ctx GuardContext) bool { return ctx.HasLastGood },
	},
	{
		ID:     "TR-02",
		From:   []State{StateIdle},
		Event:  EventConnect,
		Guard:  "no_last_good",
		To:     StateProbing,
		Action: "Run pingBatch in batches <= 5 probeConfig (core stopped) with streaming sort",
		check:  func(_ State, ctx GuardContext) bool { return !ctx.HasLastGood },
	},
	{
		ID:     "TR-03",
		From:   []State{StateProbing},
		Event:  EventCandidateSelected,
		To:     StateStarting,
		Action: "Prepare patched config and start core",
	},
	{
		ID:     "TR-04",
		From:   []State{StateStarting},
		Event:  EventCoreStarted,
		To:     StateConnectedUnverified,
		Action: "Launch Phase 2 probe (64/16 KiB) and async GET locationUrl via local probe-inbound",
	},
	{
		ID:     "TR-05",
		From:   []State{StateConnectedUnverified, StateVerifying},
		Event:  EventPhase2Passed,
		To:     StateConnectedVerified,
		Action: "Persist lastGood and {exitIp, countryCode} in SQLite; poll /debug/vars",
	},
	{
		ID:     "TR-06",
		From:   []State{StateConnectedUnverified, StateConnectedVerified},
		Event:  EventChannelDegraded,
		Guard:  "stall_16kb_or_confirmed_dead_pipe_or_probe_failed",
		To:     StateDegraded,
		Action: "Select next candidate, place current node into adaptive quarantine (2 -> 10 -> 60 min)",
		check:  func(_ State, ctx GuardContext) bool { return isDegradeReasonAllowed(ctx.DegradeReason) },
	},
	{
		ID:     "TR-07",
		From:   []State{StateDegraded},
		Event:  EventSwitchNode,
		Guard:  "has_live_candidate",
		To:     StateSwitching,
		Action: "Apply OverrideBalancerTarget or restart core, reset epoch, pin target tag",
		check:  func(_ State, ctx GuardContext) bool { return ctx.HasLiveCandidate },
	},
	{
		ID:     "TR-08",
		From:   []State{StateSwitching},
		Event:  EventSwitchCompleted,
		To:     StateConnectedUnverified,
		Action: "Launch Phase 2 verification probe for new node",
	},
	{
		ID:     "TR-09",
		From:   []State{StateDegraded},
		Event:  EventNoLiveCandidates,
		To:     StateQuarantine,
		Action: "Mark entry exhausted and prepare Failover",
	},
	{
		ID:     "TR-10",
		From:   []State{StateQuarantine},
		Event:  EventInitiateFailover,
		To:     StateFailover,
		Action: "Switch to another subscription entry or backup transport",
	},
	{
		ID:     "TR-11",
		From:   []State{StateFailover},
		Event:  EventCandidateSelected,
		To:     StateStarting,
		Action: "Start failover entry",
	},
	{
		ID:     "TR-12",
		From:   []State{StateConnectedVerified, StateConnectedUnverified, StateDegraded},
		Event:  EventApplySettings,
		Guard:  "live_rules_mode_or_mtu_change",
		To:     StateApplying,
		Action: "Apply via RoutingService.AddRule or fast core restart",
		check:  func(_ State, ctx GuardContext) bool { return ctx.LiveConfigChanged },
	},
	{
		ID:     "TR-13",
		From:   []State{StateApplying},
		Event:  EventApplySubmitted,
		To:     StateVerifying,
		Action: "Start 15s connectivity verification window",
	},
	{
		ID:     "TR-14",
		From:   []State{StateApplying, StateVerifying},
		Event:  EventApplyTimeout15s,
		Guard:  "from_applying",
		To:     StateRollback,
		Action: "Restore previous working config and emit ROLLBACK_APPLIED",
		check:  func(from State, ctx GuardContext) bool { return from == StateApplying || ctx.FromApplying },
	},
	{
		ID:     "TR-15",
		From:   []State{StateRollback},
		Event:  EventRollbackRestored,
		To:     StateVerifying,
		Action: "Verify restored working config",
	},
	{
		ID:     "TR-16",
		From:   []State{stateWildcard},
		Event:  EventNetworkLost3s,
		Guard:  "not_idle_and_not_stopping",
		To:     StateOffline,
		Action: "Pause connection attempts and wait for NetChanged",
		check:  func(from State, _ GuardContext) bool { return from != StateIdle && from != StateStopping },
	},
	{
		ID:     "TR-17",
		From:   []State{stateWildcard},
		Event:  EventOsSuspend,
		Guard:  "not_idle",
		To:     StateSuspended,
		Action: "Pause watchdog; emit NetChanged on OS resume",
		check:  func(from State, _ GuardContext) bool { return from != StateIdle },
	},
	{
		ID:     "TR-18",
		From:   []State{stateWildcard},
		Event:  EventNetChanged,
		Guard:  "active_or_offline_or_suspended",
		To:     StateSwitching,
		Action: "Clear quarantine and reset OverrideBalancerTarget (empty target), enable 30s soft start",
		check: func(from State, _ GuardContext) bool {
			return IsActiveState(from) || from == StateOffline || from == StateSuspended
		},
	},
	{
		ID:     "TR-19",
		From:   []State{StateSwitching},
		Event:  EventNetSwitchReady,
		To:     StateVerifying,
		Action: "Verify tunnel after network transition",
	},
	{
		ID:     "TR-20",
		From:   []State{stateWildcard},
		Event:  EventAttentionRequired,
		Guard:  "reason_in(SUB_STUB,HWID_LIMIT,SUB_EXPIRED,SUB_QUOTA,PERM_VPN_DENIED,REVOKED_BY_SYSTEM)",
		To:     StateAttention,
		Action: "Stop retry loop, display reason card and targeted user action",
		check:  func(_ State, ctx GuardContext) bool { return IsAttentionReason(ctx.AttentionReason) },
	},
	{
		ID:     "TR-21",
		From:   []State{StateStarting, StateVerifying},
		Event:  EventCoreStartFailed,
		Guard:  "consecutive_failures >= 3",
		To:     StateFault,
		Action: "Read -error-file, show fault reason and ExportDiagnostics CTA",
		check: func(_ State, ctx GuardContext) bool {
			threshold := ctx.FaultThreshold
			if threshold <= 0 {
				threshold = DefaultTimers().ConsecutiveStartFailuresForFault
			}
			return ctx.ConsecutiveFailures >= threshold
		},
	},
	{
		ID:     "TR-22",
		From:   slices.Clone(ActiveStates),
		Event:  EventDisconnect,
		To:     StateStopping,
		Action: "Stop core and Zapret, close api/metrics loopback ports",
	},
	{
		ID:     "TR-23",
		From:   []State{StateStopping},
		Event:  EventCoreStopped,
		To:     StateIdle,
		Action: "Transition to clean Idle state",
	},
	{
		ID:     "TR-24",
		From:   []State{StateAttention, StateFault},
		Event:  EventUserResetOrReconnect,
		To:     StateIdle,
		Action: "Clear terminal state upon explicit user action",
	},
}

// IsAttentionReason reports whether code is one of the 6 canonical Attention reasons.
func IsAttentionReason(code enginev1.ReasonCode) bool {
	switch code {
	case enginev1.ReasonCode_REASON_CODE_SUB_STUB,
		enginev1.ReasonCode_REASON_CODE_HWID_LIMIT,
		enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED,
		enginev1.ReasonCode_REASON_CODE_SUB_QUOTA,
		enginev1.ReasonCode_REASON_CODE_PERM_VPN_DENIED,
		enginev1.ReasonCode_REASON_CODE_REVOKED_BY_SYSTEM:
		return true
	default:
		return false
	}
}

func isDegradeReasonAllowed(code enginev1.ReasonCode) bool {
	switch code {
	case enginev1.ReasonCode_REASON_CODE_UNSPECIFIED,
		enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
		enginev1.ReasonCode_REASON_CODE_DNS_FAIL:
		return true
	default:
		return false
	}
}

var (
	ErrInvalidTransition   = errors.New("orchestrator: invalid FSM transition")
	ErrForbiddenTransition = errors.New("orchestrator: forbidden FSM transition")
)

// TransitionResult captures an accepted FSM transition.
type TransitionResult struct {
	TransitionID string
	From         State
	To           State
	Event        Event
	Guard        string
	Action       string
}

// EvaluateTransition evaluates the declarative Transitions table for (from, event, ctx)
// and enforces ForbiddenTransitions.
func EvaluateTransition(from State, event Event, ctx GuardContext) (TransitionResult, error) {
	if !slices.Contains(AllStates, from) {
		return TransitionResult{}, fmt.Errorf("%w: unknown source state %q", ErrInvalidTransition, from)
	}

	var matchedEvent bool
	for _, tr := range Transitions {
		if tr.Event != event {
			continue
		}
		if !matchesFromState(tr.From, from) {
			continue
		}
		matchedEvent = true
		if tr.check != nil && !tr.check(from, ctx) {
			continue
		}
		if reason, forbidden := isForbiddenTransition(from, tr.To); forbidden {
			return TransitionResult{}, fmt.Errorf("%w: %s -> %s (%s)", ErrForbiddenTransition, from, tr.To, reason)
		}
		return TransitionResult{
			TransitionID: tr.ID,
			From:         from,
			To:           tr.To,
			Event:        event,
			Guard:        tr.Guard,
			Action:       tr.Action,
		}, nil
	}

	if matchedEvent {
		return TransitionResult{}, fmt.Errorf("%w: guard rejected %s on %s", ErrInvalidTransition, event, from)
	}
	return TransitionResult{}, fmt.Errorf("%w: no transition for (%s, %s)", ErrInvalidTransition, from, event)
}

// ValidateDirectTransition verifies whether a direct state change from -> to is permitted
// by at least one declarative rule and is not in ForbiddenTransitions.
func ValidateDirectTransition(from, to State) error {
	if reason, forbidden := isForbiddenTransition(from, to); forbidden {
		return fmt.Errorf("%w: %s -> %s (%s)", ErrForbiddenTransition, from, to, reason)
	}
	for _, tr := range Transitions {
		if tr.To == to && matchesFromState(tr.From, from) {
			return nil
		}
	}
	return fmt.Errorf("%w: no declared transition from %s to %s", ErrInvalidTransition, from, to)
}

func matchesFromState(fromList []State, current State) bool {
	for _, candidate := range fromList {
		if candidate == stateWildcard || candidate == current {
			return true
		}
	}
	return false
}

func isForbiddenTransition(from, to State) (string, bool) {
	for _, fb := range ForbiddenTransitions {
		if fb.From == from && fb.To == to {
			return fb.Reason, true
		}
	}
	return "", false
}

// GenerateMermaid deterministically generates a Mermaid stateDiagram-v2 document
// from the declarative Transitions table in this file.
func GenerateMermaid() string {
	var b strings.Builder
	b.WriteString("%% Code generated from engine/orchestrator/fsm.go; DO NOT EDIT.\n")
	b.WriteString("stateDiagram-v2\n")
	b.WriteString("    [*] --> Idle\n")
	b.WriteString("    state \"Any Active/Non-Idle State\" as Any\n\n")

	for _, tr := range Transitions {
		label := fmt.Sprintf("%s %s", tr.ID, tr.Event)
		if tr.Guard != "" {
			label += fmt.Sprintf(" [%s]", tr.Guard)
		}
		for _, from := range tr.From {
			src := string(from)
			if from == stateWildcard {
				src = "Any"
			}
			fmt.Fprintf(&b, "    %s --> %s : %s\n", src, tr.To, label)
		}
	}

	b.WriteString("\n    %% Explicit Forbidden Transitions:\n")
	for _, fb := range ForbiddenTransitions {
		fmt.Fprintf(&b, "    %%%% FORBIDDEN: %s --> %s (%s)\n", fb.From, fb.To, fb.Reason)
	}
	return b.String()
}

// WriteMermaid writes GenerateMermaid() to outputPath, creating parent directories if needed.
func WriteMermaid(outputPath string) error {
	dir := filepath.Dir(outputPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("orchestrator: create mermaid dir: %w", err)
		}
	}
	return os.WriteFile(outputPath, []byte(GenerateMermaid()), 0o644)
}
