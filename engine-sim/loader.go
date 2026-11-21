package enginesim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
	"gopkg.in/yaml.v3"
)

// RequiredScenarioNames lists the 9 deterministic scenarios mandated by TDD §9.3.
var RequiredScenarioNames = []string{
	"core-crash", "expired", "happy-path",
	"hwid-limit", "offline-flap", "quota-90",
	"rollback-applying", "stall-16kb", "stub-subscription",
}

// Scenario describes a deterministic timeline of IPC events for engine-sim.
type Scenario struct {
	SchemaVersion int             `yaml:"schema_version"`
	Name          string          `yaml:"name"`
	Description   string          `yaml:"description"`
	Initial       ScenarioInitial `yaml:"initial"`
	Steps         []ScenarioStep  `yaml:"steps"`
}

// ScenarioInitial defines the starting snapshot, subscriptions, and settings of a scenario.
type ScenarioInitial struct {
	State                rpc.ConnectionState `yaml:"state" json:"state"`
	Mode                 rpc.OperationMode   `yaml:"mode" json:"mode"`
	ReasonCode           *string             `yaml:"reason_code" json:"reasonCode,omitempty"`
	ReasonDetail         *string             `yaml:"reason_detail" json:"reasonDetail,omitempty"`
	ActiveSubscriptionID *string             `yaml:"active_subscription_id" json:"activeSubscriptionId,omitempty"`
	ActiveEntryID        *string             `yaml:"active_entry_id" json:"activeEntryId,omitempty"`
	ActiveNodeTag        *string             `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	NetworkFingerprint   *string             `yaml:"network_fingerprint" json:"networkFingerprint,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	Speed                *YAMLSpeed          `yaml:"speed" json:"speed,omitempty"`
	HWIDInfo             *YAMLHwidDeviceInfo `yaml:"hwid_info" json:"hwidInfo,omitempty"`
	AlwaysOn             bool                `yaml:"always_on" json:"alwaysOn,omitempty"`
	Lockdown             bool                `yaml:"lockdown" json:"lockdown,omitempty"`
	Subscriptions        []YAMLSubscription  `yaml:"subscriptions" json:"-"`
	Settings             *YAMLSettings       `yaml:"settings" json:"-"`
}

// ScenarioStep defines a single timestamped IPC event in a scenario.
type ScenarioStep struct {
	TMs           int64              `yaml:"t_ms"`
	Event         rpc.EventType      `yaml:"event"`
	StateChanged  *YAMLStateChanged  `yaml:"state_changed"`
	Speed         *YAMLSpeed         `yaml:"speed"`
	Announce      *YAMLAnnounceEvent `yaml:"announce"`
	UserInfo      *YAMLUserInfoEvent `yaml:"user_info"`
	NetChanged    *YAMLNetChanged    `yaml:"net_changed"`
	TimelineEvent *YAMLTimelineEvent `yaml:"timeline_event"`
}

type YAMLExitGeo struct {
	ExitIP         string `yaml:"exit_ip" json:"exitIp,omitempty"`
	CountryCode    string `yaml:"country_code" json:"countryCode,omitempty"`
	DNSResolver    string `yaml:"dns_resolver" json:"dnsResolver,omitempty"`
	PreviousExitIP string `yaml:"previous_exit_ip" json:"previousExitIp,omitempty"`
	UpdatedAtUnix  int64  `yaml:"updated_at_unix" json:"updatedAtUnix,omitempty"`
}

type YAMLHwidDeviceInfo struct {
	DeviceModel       string `yaml:"device_model" json:"deviceModel"`
	DeviceOS          string `yaml:"device_os" json:"deviceOs"`
	MaskedHWID        string `yaml:"masked_hwid" json:"maskedHwid"`
	HWIDLimit         *int64 `yaml:"hwid_limit" json:"hwidLimit,omitempty"`
	MaxDevicesReached bool   `yaml:"max_devices_reached" json:"maxDevicesReached,omitempty"`
}

type YAMLSpeed struct {
	VPNDownBps    int64 `yaml:"vpn_down_bps" json:"vpnDownBps"`
	VPNUpBps      int64 `yaml:"vpn_up_bps" json:"vpnUpBps"`
	DirectDownBps int64 `yaml:"direct_down_bps" json:"directDownBps"`
	DirectUpBps   int64 `yaml:"direct_up_bps" json:"directUpBps"`
	TimestampUnix int64 `yaml:"timestamp_unix" json:"timestampUnix"`
}

type YAMLServerEntry struct {
	ID                   string              `yaml:"id" json:"id"`
	SubscriptionID       string              `yaml:"subscription_id" json:"subscriptionId"`
	Kind                 rpc.ServerEntryKind `yaml:"kind" json:"kind"`
	Remarks              string              `yaml:"remarks" json:"remarks"`
	Description          string              `yaml:"description" json:"description,omitempty"`
	CountryFlag          string              `yaml:"country_flag" json:"countryFlag,omitempty"`
	CountryCode          string              `yaml:"country_code" json:"countryCode,omitempty"`
	Protocol             string              `yaml:"protocol" json:"protocol,omitempty"`
	Transport            string              `yaml:"transport" json:"transport,omitempty"`
	LatencyMs            *int64              `yaml:"latency_ms" json:"latencyMs,omitempty"`
	LatencyUpdatedAtUnix *int64              `yaml:"latency_updated_at_unix" json:"latencyUpdatedAtUnix,omitempty"`
	NetworkTags          []string            `yaml:"network_tags" json:"networkTags,omitempty"`
	Favorite             bool                `yaml:"favorite" json:"favorite,omitempty"`
	LastUsedAtUnix       *int64              `yaml:"last_used_at_unix" json:"lastUsedAtUnix,omitempty"`
	ActiveNodeTag        string              `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	StubReason           string              `yaml:"stub_reason" json:"stubReason,omitempty"`
}

type YAMLUserInfo struct {
	UploadBytes    int64  `yaml:"upload_bytes" json:"uploadBytes,omitempty"`
	DownloadBytes  int64  `yaml:"download_bytes" json:"downloadBytes,omitempty"`
	TotalBytes     int64  `yaml:"total_bytes" json:"totalBytes,omitempty"`
	ExpireUnix     int64  `yaml:"expire_unix" json:"expireUnix,omitempty"`
	DaysRemaining  *int64 `yaml:"days_remaining" json:"daysRemaining,omitempty"`
	ServerDateUnix *int64 `yaml:"server_date_unix" json:"serverDateUnix,omitempty"`
}

type YAMLSubscription struct {
	ID                  string              `yaml:"id" json:"id"`
	Title               string              `yaml:"title" json:"title"`
	UpdateIntervalHours int64               `yaml:"update_interval_hours" json:"updateIntervalHours,omitempty"`
	LastUpdatedAtUnix   *int64              `yaml:"last_updated_at_unix" json:"lastUpdatedAtUnix,omitempty"`
	UserInfo            *YAMLUserInfo       `yaml:"user_info" json:"userInfo,omitempty"`
	Announce            string              `yaml:"announce" json:"announce,omitempty"`
	AnnounceHash        string              `yaml:"announce_hash" json:"announceHash,omitempty"`
	SubExpireEnabled    bool                `yaml:"sub_expire_enabled" json:"subExpireEnabled,omitempty"`
	ExpireButtonLink    string              `yaml:"expire_button_link" json:"expireButtonLink,omitempty"`
	SupportURL          string              `yaml:"support_url" json:"supportUrl,omitempty"`
	ProfileWebPageURL   string              `yaml:"profile_web_page_url" json:"profileWebPageUrl,omitempty"`
	AlwaysHWIDEnabled   bool                `yaml:"always_hwid_enabled" json:"alwaysHwidEnabled,omitempty"`
	ProviderAppMode     rpc.PerAppProxyMode `yaml:"provider_app_mode" json:"providerAppMode,omitempty"`
	ProviderAppList     []string            `yaml:"provider_app_list" json:"providerAppList,omitempty"`
	AutoconnectEnabled  bool                `yaml:"autoconnect_enabled" json:"autoconnectEnabled,omitempty"`
	AutoconnectType     rpc.AutoconnectType `yaml:"autoconnect_type" json:"autoconnectType,omitempty"`
	NoLimitXHTTP        bool                `yaml:"no_limit_xhttp" json:"noLimitXhttp,omitempty"`
	RoutingEnabled      *bool               `yaml:"routing_enabled" json:"routingEnabled"`
	ColorProfile        string              `yaml:"color_profile" json:"colorProfile,omitempty"`
	ProviderID          string              `yaml:"provider_id" json:"providerId,omitempty"`
	Entries             []YAMLServerEntry   `yaml:"entries" json:"entries"`
}

type YAMLDomainRule struct {
	Pattern string               `yaml:"pattern" json:"pattern"`
	Action  rpc.DomainRuleAction `yaml:"action" json:"action"`
}

type YAMLSettings struct {
	Language                    *string              `yaml:"language" json:"language,omitempty"`
	Theme                       *rpc.ThemeMode       `yaml:"theme" json:"theme,omitempty"`
	Mode                        *rpc.OperationMode   `yaml:"mode" json:"mode,omitempty"`
	Autoconnect                 *bool                `yaml:"autoconnect" json:"autoconnect,omitempty"`
	MinimizeToTray              *bool                `yaml:"minimize_to_tray" json:"minimizeToTray,omitempty"`
	GlobalHotkey                *string              `yaml:"global_hotkey" json:"globalHotkey,omitempty"`
	WatchdogProfile             *rpc.WatchdogProfile `yaml:"watchdog_profile" json:"watchdogProfile,omitempty"`
	IPv6Policy                  *rpc.Ipv6Policy      `yaml:"ipv6_policy" json:"ipv6Policy,omitempty"`
	SystemProxyOnly             *bool                `yaml:"system_proxy_only" json:"systemProxyOnly,omitempty"`
	AllowLAN                    *bool                `yaml:"allow_lan" json:"allowLan,omitempty"`
	UseProviderRules            *bool                `yaml:"use_provider_rules" json:"useProviderRules,omitempty"`
	RUServicesDirect            *bool                `yaml:"ru_services_direct" json:"ruServicesDirect,omitempty"`
	DirectAntiDPI               *bool                `yaml:"direct_anti_dpi" json:"directAntiDpi,omitempty"`
	PerAppMode                  *rpc.PerAppProxyMode `yaml:"per_app_mode" json:"perAppMode,omitempty"`
	PerAppList                  []string             `yaml:"per_app_list" json:"perAppList,omitempty"`
	DomainRules                 []YAMLDomainRule     `yaml:"domain_rules" json:"domainRules,omitempty"`
	ZapretStrategyID            *string              `yaml:"zapret_strategy_id" json:"zapretStrategyId,omitempty"`
	GameFilter                  *rpc.GameFilterMode  `yaml:"game_filter" json:"gameFilter,omitempty"`
	IPSetMode                   *rpc.IpSetMode       `yaml:"ip_set_mode" json:"ipSetMode,omitempty"`
	ZapretUserDomains           []string             `yaml:"zapret_user_domains" json:"zapretUserDomains,omitempty"`
	MTU                         *int64               `yaml:"mtu" json:"mtu,omitempty"`
	BootstrapDNS                *string              `yaml:"bootstrap_dns" json:"bootstrapDns,omitempty"`
	PinNodeIP                   *bool                `yaml:"pin_node_ip" json:"pinNodeIp,omitempty"`
	UpdateIntervalOverrideHours *int64               `yaml:"update_interval_override_hours" json:"updateIntervalOverrideHours,omitempty"`
	UpdateChannel               *rpc.UpdateChannel   `yaml:"update_channel" json:"updateChannel,omitempty"`
	StreamerMode                *bool                `yaml:"streamer_mode" json:"streamerMode,omitempty"`
	CrashReportsEnabled         *bool                `yaml:"crash_reports_enabled" json:"crashReportsEnabled,omitempty"`
	KillSwitchEnabled           *bool                `yaml:"kill_switch_enabled" json:"killSwitchEnabled,omitempty"`
}

type YAMLStateChanged struct {
	State                rpc.ConnectionState `yaml:"state" json:"state"`
	PreviousState        rpc.ConnectionState `yaml:"previous_state" json:"previousState,omitempty"`
	Mode                 rpc.OperationMode   `yaml:"mode" json:"mode"`
	ReasonCode           *string             `yaml:"reason_code" json:"reasonCode,omitempty"`
	ReasonDetail         *string             `yaml:"reason_detail" json:"reasonDetail,omitempty"`
	ActiveSubscriptionID *string             `yaml:"active_subscription_id" json:"activeSubscriptionId,omitempty"`
	ActiveEntryID        *string             `yaml:"active_entry_id" json:"activeEntryId,omitempty"`
	ActiveNodeTag        *string             `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	HWIDInfo             *YAMLHwidDeviceInfo `yaml:"hwid_info" json:"hwidInfo,omitempty"`
}

type YAMLAnnounceEvent struct {
	SubscriptionID string `yaml:"subscription_id" json:"subscriptionId"`
	Announce       string `yaml:"announce" json:"announce"`
	AnnounceHash   string `yaml:"announce_hash" json:"announceHash"`
}

type YAMLUserInfoEvent struct {
	SubscriptionID string       `yaml:"subscription_id" json:"subscriptionId"`
	UserInfo       YAMLUserInfo `yaml:"user_info" json:"userInfo"`
}

type YAMLNetChanged struct {
	InterfaceName string               `yaml:"interface_name" json:"interfaceName"`
	Transport     rpc.NetworkTransport `yaml:"transport" json:"transport"`
	DNSServers    []string             `yaml:"dns_servers" json:"dnsServers"`
	Fingerprint   string               `yaml:"fingerprint" json:"fingerprint"`
	Epoch         int64                `yaml:"epoch" json:"epoch"`
	Online        bool                 `yaml:"online" json:"online"`
}

type YAMLTimelineEvent struct {
	ID            string              `yaml:"id" json:"id"`
	TimestampUnix int64               `yaml:"timestamp_unix" json:"timestampUnix"`
	FromState     rpc.ConnectionState `yaml:"from_state" json:"fromState"`
	ToState       rpc.ConnectionState `yaml:"to_state" json:"toState"`
	ReasonCode    string              `yaml:"reason_code" json:"reasonCode"`
	Details       string              `yaml:"details" json:"details,omitempty"`
}

// ParseScenario strictly decodes YAML scenario bytes and validates all contract invariants.
func ParseScenario(data []byte) (*Scenario, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("scenario: empty YAML document")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var sc Scenario
	if err := dec.Decode(&sc); err != nil {
		return nil, fmt.Errorf("scenario: decode YAML: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("scenario: unexpected trailing YAML document")
	}
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	return &sc, nil
}

// LoadScenarioFile reads, parses, and validates a scenario YAML file from disk.
func LoadScenarioFile(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("scenario: read %q: %w", path, err)
	}
	sc, err := ParseScenario(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	expectedName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if sc.Name != expectedName {
		return nil, fmt.Errorf("%s: scenario name %q must match file stem %q", filepath.Base(path), sc.Name, expectedName)
	}
	return sc, nil
}

// LoadAllScenarios loads and validates every *.yaml scenario in dir.
func LoadAllScenarios(dir string) (map[string]*Scenario, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("scenario: read dir %q: %w", dir, err)
	}
	out := make(map[string]*Scenario)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		sc, err := LoadScenarioFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		out[sc.Name] = sc
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("scenario: no YAML scenarios found in %q", dir)
	}
	return out, nil
}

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
	if !s.Initial.State.IsValid() {
		return fmt.Errorf("initial: invalid state %q", s.Initial.State)
	}
	if !s.Initial.Mode.IsValid() {
		return fmt.Errorf("initial: invalid mode %q", s.Initial.Mode)
	}
	if err := validateOptionalReason("initial", s.Initial.ReasonCode); err != nil {
		return err
	}
	if (s.Initial.State == rpc.ConnectionStateAttention || s.Initial.State == rpc.ConnectionStateFault) && s.Initial.ReasonCode == nil {
		return fmt.Errorf("initial: state %q requires reason_code", s.Initial.State)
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
	if sub.UserInfo != nil && (sub.UserInfo.UploadBytes < 0 || sub.UserInfo.DownloadBytes < 0 || sub.UserInfo.TotalBytes < 0 || sub.UserInfo.ExpireUnix < 0) {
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
		sc := step.StateChanged
		if sc == nil {
			return fmt.Errorf("step[%d]: missing state_changed payload", idx)
		}
		if !sc.State.IsValid() {
			return fmt.Errorf("step[%d]: invalid state %q", idx, sc.State)
		}
		if !sc.Mode.IsValid() {
			return fmt.Errorf("step[%d]: invalid mode %q", idx, sc.Mode)
		}
		if !sc.PreviousState.IsValid() {
			return fmt.Errorf("step[%d]: invalid previous_state %q", idx, sc.PreviousState)
		}
		if sc.PreviousState != *curState {
			return fmt.Errorf("step[%d]: state transition ordering mismatch: previous_state=%q != current=%q", idx, sc.PreviousState, *curState)
		}
		if err := validateOptionalReason(fmt.Sprintf("step[%d]", idx), sc.ReasonCode); err != nil {
			return err
		}
		if (sc.State == rpc.ConnectionStateAttention || sc.State == rpc.ConnectionStateFault) && sc.ReasonCode == nil {
			return fmt.Errorf("step[%d]: state %q requires reason_code", idx, sc.State)
		}
		*curState = sc.State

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
		if u == nil || strings.TrimSpace(u.SubscriptionID) == "" ||
			u.UserInfo.UploadBytes < 0 || u.UserInfo.DownloadBytes < 0 || u.UserInfo.TotalBytes < 0 || u.UserInfo.ExpireUnix < 0 {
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

func convertToRPC[T any](src any) (T, error) {
	var dst T
	data, err := json.Marshal(src)
	if err != nil {
		return dst, err
	}
	if err := rpc.DecodeStrict(data, &dst); err != nil {
		return dst, err
	}
	return dst, nil
}

func convertPtr[T any, P any](ptr *P, name string) (T, error) {
	var zero T
	if ptr == nil {
		return zero, fmt.Errorf("missing %s payload", name)
	}
	return convertToRPC[T](ptr)
}

// ToEnvelope converts a ScenarioStep into a validated rpc.EventEnvelope and serialized JSON bytes.
func (s *ScenarioStep) ToEnvelope(seq int64) (rpc.EventEnvelope, []byte, error) {
	var payload any
	var err error
	switch s.Event {
	case rpc.EventTypeStateChanged:
		payload, err = convertPtr[rpc.StateChangedEvent](s.StateChanged, "state_changed")
	case rpc.EventTypeSpeed:
		payload, err = convertPtr[rpc.SpeedEvent](s.Speed, "speed")
	case rpc.EventTypeAnnounce:
		payload, err = convertPtr[rpc.AnnounceEvent](s.Announce, "announce")
	case rpc.EventTypeUserInfo:
		payload, err = convertPtr[rpc.UserInfoEvent](s.UserInfo, "user_info")
	case rpc.EventTypeNetChanged:
		if s.NetChanged == nil {
			return rpc.EventEnvelope{}, nil, errors.New("missing net_changed payload")
		}
		cp := *s.NetChanged
		if cp.DNSServers == nil {
			cp.DNSServers = []string{}
		}
		payload, err = convertToRPC[rpc.NetChangedEvent](cp)
	case rpc.EventTypeTimelineEvent:
		payload, err = convertPtr[rpc.TimelineEvent](s.TimelineEvent, "timeline_event")
	default:
		return rpc.EventEnvelope{}, nil, fmt.Errorf("unknown event type %q", s.Event)
	}
	if err != nil {
		return rpc.EventEnvelope{}, nil, err
	}
	raw, err := rpc.EncodeEvent(seq, s.Event, payload)
	if err != nil {
		return rpc.EventEnvelope{}, nil, err
	}
	env, err := rpc.ParseEvent(raw)
	if err != nil {
		return rpc.EventEnvelope{}, nil, err
	}
	return env, raw, nil
}

func (s *Scenario) buildInitialSnapshot() (rpc.StateSnapshot, error) {
	snap, err := convertToRPC[rpc.StateSnapshot](s.Initial)
	if err != nil {
		return rpc.StateSnapshot{}, err
	}
	snap.Seq = 0
	return snap, nil
}

// InitialSnapshot builds the initial rpc.StateSnapshot for seq=0.
func (s *Scenario) InitialSnapshot() rpc.StateSnapshot {
	snap, err := s.buildInitialSnapshot()
	if err != nil {
		return rpc.StateSnapshot{}
	}
	return snap
}

func (s *Scenario) buildInitialSubscriptions() ([]rpc.Subscription, error) {
	subs := make([]rpc.Subscription, len(s.Initial.Subscriptions))
	for i, sub := range s.Initial.Subscriptions {
		if sub.RoutingEnabled == nil {
			t := true
			sub.RoutingEnabled = &t
		}
		if sub.Entries == nil {
			sub.Entries = []YAMLServerEntry{}
		}
		converted, err := convertToRPC[rpc.Subscription](sub)
		if err != nil {
			return nil, fmt.Errorf("initial.subscriptions[%d]: %w", i, err)
		}
		subs[i] = converted
	}
	return subs, nil
}

// InitialSubscriptions converts scenario subscriptions into rpc.Subscription values.
func (s *Scenario) InitialSubscriptions() []rpc.Subscription {
	subs, err := s.buildInitialSubscriptions()
	if err != nil {
		return nil
	}
	return subs
}

// DefaultSettings returns default settings matching api/engine.schema.json defaults.
func DefaultSettings() rpc.Settings {
	return rpc.Settings{
		Language: "ru", Theme: rpc.ThemeModeDark, Mode: rpc.OperationModeVPN,
		MinimizeToTray: true, GlobalHotkey: "Ctrl+Alt+V", WatchdogProfile: rpc.WatchdogProfileAuto,
		IPv6Policy: rpc.Ipv6PolicyBlock, AllowLAN: true, UseProviderRules: true,
		PerAppMode: rpc.PerAppProxyModeOff, GameFilter: rpc.GameFilterModeOff,
		IPSetMode: rpc.IpSetModeList, UpdateChannel: rpc.UpdateChannelStable,
	}
}

func (s *Scenario) buildInitialSettings() (rpc.Settings, error) {
	out := DefaultSettings()
	out.Mode = s.Initial.Mode
	if s.Initial.Settings != nil {
		data, err := json.Marshal(s.Initial.Settings)
		if err != nil {
			return rpc.Settings{}, err
		}
		if err := rpc.DecodeStrict(data, &out); err != nil {
			return rpc.Settings{}, err
		}
	}
	return out, nil
}

// InitialSettings returns DefaultSettings overlaid with any scenario-specific settings.
func (s *Scenario) InitialSettings() rpc.Settings {
	out, err := s.buildInitialSettings()
	if err != nil {
		return DefaultSettings()
	}
	return out
}

// SortedScenarioNames returns deterministic sorted scenario keys.
func SortedScenarioNames(m map[string]*Scenario) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
