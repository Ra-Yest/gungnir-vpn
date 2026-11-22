package enginesim

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// Validate checks schema version, initial snapshot/subscriptions/settings, monotonic timings,
// FSM transition ordering, reason codes, and IPC encoding guards.
func (s *Scenario) Validate() error {
	if s.SchemaVersion != 1 {
		return fmt.Errorf("scenario: unsupported schema_version %d (want 1)", s.SchemaVersion)
	}
	if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.Description) == "" {
		return errors.New("scenario: name and description must not be empty")
	}
	if err := s.validateInitial(); err != nil {
		return err
	}
	if len(s.Steps) == 0 {
		return errors.New("scenario: steps must not be empty")
	}

	curState := s.Initial.State
	var prevTMs int64
	for i := range s.Steps {
		step := &s.Steps[i]
		if step.TMs < 0 {
			return fmt.Errorf("step[%d]: t_ms=%d must be >= 0", i, step.TMs)
		}
		if i > 0 && step.TMs < prevTMs {
			return fmt.Errorf("step[%d]: non-monotonic t_ms=%d < prev=%d", i, step.TMs, prevTMs)
		}
		prevTMs = step.TMs
		if err := validateStep(i, step, &curState); err != nil {
			return err
		}
	}

	snap, err := s.buildInitialSnapshot()
	if err := validateIPC("snapshot", snap, err); err != nil {
		return err
	}
	subs, err := s.buildInitialSubscriptions()
	if err := validateIPC("subscriptions", subs, err); err != nil {
		return err
	}
	cfg, err := s.buildInitialSettings()
	return validateIPC("settings", cfg, err)
}

func validateIPC(name string, v any, buildErr error) error {
	if buildErr != nil {
		return fmt.Errorf("scenario: initial %s fails IPC guard: %w", name, buildErr)
	}
	if _, err := rpc.MarshalMessage(v); err != nil {
		return fmt.Errorf("scenario: initial %s fails IPC guard: %w", name, err)
	}
	return nil
}

func (s *Scenario) validateInitial() error {
	if err := validateStateAndMode("initial", s.Initial.State, s.Initial.Mode); err != nil {
		return err
	}
	if err := validateReasonForState("initial", s.Initial.State, s.Initial.ReasonCode); err != nil {
		return err
	}
	if s.Initial.Speed != nil {
		if err := validateSpeed("initial.speed", s.Initial.Speed); err != nil {
			return err
		}
	}

	subIDs := make(map[string]struct{}, len(s.Initial.Subscriptions))
	for i, sub := range s.Initial.Subscriptions {
		if err := validateSubscription(i, sub); err != nil {
			return err
		}
		if _, dup := subIDs[sub.ID]; dup {
			return fmt.Errorf("initial.subscriptions[%d]: duplicate subscription id %q", i, sub.ID)
		}
		subIDs[sub.ID] = struct{}{}
	}
	if s.Initial.Settings != nil {
		return validateSettings(s.Initial.Settings)
	}
	return nil
}

func validateSubscription(idx int, sub YAMLSubscription) error {
	scope := fmt.Sprintf("initial.subscriptions[%d]", idx)
	if strings.TrimSpace(sub.ID) == "" {
		return fmt.Errorf("%s: id must not be empty", scope)
	}
	if strings.TrimSpace(sub.Title) == "" || utf8.RuneCountInString(sub.Title) > 25 {
		return fmt.Errorf("%s: title %q must be 1..25 chars", scope, sub.Title)
	}
	if utf8.RuneCountInString(sub.Announce) > 200 {
		return fmt.Errorf("%s: announce exceeds 200 chars", scope)
	}
	if sub.ProviderAppMode != "" && !sub.ProviderAppMode.IsValid() {
		return fmt.Errorf("%s: invalid provider_app_mode %q", scope, sub.ProviderAppMode)
	}
	if sub.AutoconnectType != "" && !sub.AutoconnectType.IsValid() {
		return fmt.Errorf("%s: invalid autoconnect_type %q", scope, sub.AutoconnectType)
	}
	for _, rawURL := range []string{sub.ExpireButtonLink, sub.SupportURL, sub.ProfileWebPageURL} {
		if rawURL != "" {
			if err := rpc.ValidateExternalHTTPSURL(rawURL); err != nil {
				return fmt.Errorf("%s: %w", scope, err)
			}
		}
	}
	if sub.UserInfo != nil && !isValidUserInfo(*sub.UserInfo) {
		return fmt.Errorf("%s: user_info counters must be >= 0", scope)
	}
	for j, entry := range sub.Entries {
		if strings.TrimSpace(entry.ID) == "" || strings.TrimSpace(entry.Remarks) == "" {
			return fmt.Errorf("%s.entries[%d]: id and remarks must not be empty", scope, j)
		}
		if entry.SubscriptionID != sub.ID {
			return fmt.Errorf("%s.entries[%d]: subscription_id %q != %q", scope, j, entry.SubscriptionID, sub.ID)
		}
		if !entry.Kind.IsValid() {
			return fmt.Errorf("%s.entries[%d]: invalid kind %q", scope, j, entry.Kind)
		}
	}
	return nil
}

func validateSettings(cfg *YAMLSettings) error {
	for _, err := range []error{
		checkOptEnum("theme", cfg.Theme),
		checkOptEnum("mode", cfg.Mode),
		checkOptEnum("watchdog_profile", cfg.WatchdogProfile),
		checkOptEnum("ipv6_policy", cfg.IPv6Policy),
		checkOptEnum("per_app_mode", cfg.PerAppMode),
		checkOptEnum("game_filter", cfg.GameFilter),
		checkOptEnum("ip_set_mode", cfg.IPSetMode),
		checkOptEnum("update_channel", cfg.UpdateChannel),
	} {
		if err != nil {
			return err
		}
	}
	if cfg.MTU != nil && (*cfg.MTU < 1280 || *cfg.MTU > 1500) {
		return fmt.Errorf("initial.settings: mtu=%d out of range [1280,1500]", *cfg.MTU)
	}
	for i, rule := range cfg.DomainRules {
		if strings.TrimSpace(rule.Pattern) == "" || len(rule.Pattern) > 253 || !rule.Action.IsValid() {
			return fmt.Errorf("initial.settings.domain_rules[%d]: invalid rule %+v", i, rule)
		}
	}
	return nil
}

func checkOptEnum[T interface{ IsValid() bool }](field string, v *T) error {
	if v != nil && !(*v).IsValid() {
		return fmt.Errorf("initial.settings: invalid %s %v", field, *v)
	}
	return nil
}

func validateStep(idx int, step *ScenarioStep, curState *rpc.ConnectionState) error {
	if !step.Event.IsValid() {
		return fmt.Errorf("step[%d]: invalid event type %q", idx, step.Event)
	}
	if countPayloads(step) != 1 {
		return fmt.Errorf("step[%d]: event %q must provide exactly one matching payload block", idx, step.Event)
	}

	switch step.Event {
	case rpc.EventTypeStateChanged:
		if err := validateStateChangedStep(idx, step.StateChanged, curState); err != nil {
			return err
		}

	case rpc.EventTypeSpeed:
		if step.Speed == nil {
			return fmt.Errorf("step[%d]: missing speed payload", idx)
		}
		if err := validateSpeed(fmt.Sprintf("step[%d].speed", idx), step.Speed); err != nil {
			return err
		}

	case rpc.EventTypeAnnounce:
		a := step.Announce
		if a == nil || strings.TrimSpace(a.SubscriptionID) == "" || strings.TrimSpace(a.AnnounceHash) == "" ||
			strings.TrimSpace(a.Announce) == "" || utf8.RuneCountInString(a.Announce) > 200 {
			return fmt.Errorf("step[%d]: invalid announce payload", idx)
		}

	case rpc.EventTypeUserInfo:
		u := step.UserInfo
		if u == nil || strings.TrimSpace(u.SubscriptionID) == "" || !isValidUserInfo(u.UserInfo) {
			return fmt.Errorf("step[%d]: invalid user_info payload", idx)
		}

	case rpc.EventTypeNetChanged:
		n := step.NetChanged
		if n == nil || !n.Transport.IsValid() || n.Epoch < 0 {
			return fmt.Errorf("step[%d]: invalid net_changed payload", idx)
		}

	case rpc.EventTypeTimelineEvent:
		tl := step.TimelineEvent
		if tl == nil || strings.TrimSpace(tl.ID) == "" || !tl.FromState.IsValid() || !tl.ToState.IsValid() {
			return fmt.Errorf("step[%d]: invalid timeline_event fields", idx)
		}
		if !rpc.IsValidReasonCode(rpc.ReasonCode(tl.ReasonCode)) {
			return fmt.Errorf("step[%d]: invalid timeline_event.reason_code %q", idx, tl.ReasonCode)
		}
	}

	if _, _, err := step.ToEnvelope(int64(idx + 1)); err != nil {
		return fmt.Errorf("step[%d]: %w", idx, err)
	}
	return nil
}

func validateStateChangedStep(idx int, sc *YAMLStateChanged, curState *rpc.ConnectionState) error {
	scope := fmt.Sprintf("step[%d]", idx)
	if sc == nil {
		return fmt.Errorf("%s: missing state_changed payload", scope)
	}
	if err := validateStateAndMode(scope, sc.State, sc.Mode); err != nil {
		return err
	}
	if !sc.PreviousState.IsValid() {
		return fmt.Errorf("%s: invalid previous_state %q", scope, sc.PreviousState)
	}
	if sc.PreviousState != *curState {
		return fmt.Errorf("%s: state transition ordering mismatch: previous_state=%q != current=%q", scope, sc.PreviousState, *curState)
	}
	if err := validateReasonForState(scope, sc.State, sc.ReasonCode); err != nil {
		return err
	}
	*curState = sc.State
	return nil
}

func validateStateAndMode(scope string, state rpc.ConnectionState, mode rpc.OperationMode) error {
	if !state.IsValid() {
		return fmt.Errorf("%s: invalid state %q", scope, state)
	}
	if !mode.IsValid() {
		return fmt.Errorf("%s: invalid mode %q", scope, mode)
	}
	return nil
}

func validateReasonForState(scope string, state rpc.ConnectionState, reasonCode *string) error {
	if err := validateOptionalReason(scope, reasonCode); err != nil {
		return err
	}
	if (state == rpc.ConnectionStateAttention || state == rpc.ConnectionStateFault) && reasonCode == nil {
		return fmt.Errorf("%s: state %q requires reason_code", scope, state)
	}
	return nil
}

func isValidUserInfo(u YAMLUserInfo) bool {
	return u.UploadBytes >= 0 && u.DownloadBytes >= 0 && u.TotalBytes >= 0 && u.ExpireUnix >= 0
}

func countPayloads(step *ScenarioStep) int {
	n := 0
	for _, set := range []bool{
		step.StateChanged != nil, step.Speed != nil, step.Announce != nil,
		step.UserInfo != nil, step.NetChanged != nil, step.TimelineEvent != nil,
	} {
		if set {
			n++
		}
	}
	return n
}

func validateOptionalReason(scope string, code *string) error {
	if code == nil {
		return nil
	}
	if strings.TrimSpace(*code) == "" {
		return fmt.Errorf("%s: reason_code must not be blank when present", scope)
	}
	if !rpc.IsValidReasonCode(rpc.ReasonCode(*code)) {
		return fmt.Errorf("%s: unknown reason_code %q", scope, *code)
	}
	return nil
}

func validateSpeed(scope string, s *YAMLSpeed) error {
	for _, v := range []int64{s.VPNDownBps, s.VPNUpBps, s.DirectDownBps, s.DirectUpBps} {
		if v < 0 {
			return fmt.Errorf("%s: speed rate %d must be >= 0", scope, v)
		}
	}
	return nil
}
