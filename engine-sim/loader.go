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

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
	"gopkg.in/yaml.v3"
)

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
