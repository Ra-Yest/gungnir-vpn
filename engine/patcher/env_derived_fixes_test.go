package patcher

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

func TestBuildProbeConfig_StripsLogFromFixture01(t *testing.T) {
	raw := loadFixtureObject(t, "01-pool-balancer.json", 0)
	if logCfg := asMap(raw["log"]); logCfg == nil || logCfg["dnsLog"] != true {
		t.Fatalf("expected fixture 01 to have log.dnsLog=true, got %+v", raw["log"])
	}

	probe, err := BuildProbeConfig(raw, "wifi-fi-01")
	if err != nil {
		t.Fatalf("BuildProbeConfig failed: %v", err)
	}
	if _, hasLog := probe["log"]; hasLog {
		t.Fatalf("probeConfig must strip log section, got %+v", probe["log"])
	}
	if len(probe) != 1 {
		t.Fatalf("expected probeConfig to contain only outbounds, got %+v", probe)
	}
	outbounds := asSlice(probe["outbounds"])
	if len(outbounds) != 1 || asString(asMap(outbounds[0])["tag"]) != "wifi-fi-01" {
		t.Fatalf("unexpected probe outbounds: %+v", outbounds)
	}

	// Also verify untrusted log.access / log.error paths are stripped.
	withLogPaths := map[string]any{
		"log": map[string]any{
			"loglevel": "debug",
			"dnsLog":   true,
			"access":   "/tmp/untrusted-access.log",
			"error":    "/tmp/untrusted-error.log",
		},
		"outbounds": []any{
			map[string]any{"tag": "node-1", "protocol": "vless"},
		},
	}
	probe2, err := BuildProbeConfig(withLogPaths, "node-1")
	if err != nil {
		t.Fatalf("BuildProbeConfig failed: %v", err)
	}
	if _, hasLog := probe2["log"]; hasLog {
		t.Fatalf("probeConfig must not retain provider log paths: %+v", probe2["log"])
	}
}

func TestBuildTestXrayCopy_RejectsNonObjectInboundsAndRules(t *testing.T) {
	cases := []struct {
		name      string
		cfg       map[string]any
		wantInMsg string
	}{
		{
			name: "non-object inbound element",
			cfg: map[string]any{
				"inbounds": []any{
					map[string]any{"tag": "probe-in", "protocol": "socks"},
					"bad-inbound",
				},
			},
			wantInMsg: "inbounds[1] must be an object",
		},
		{
			name: "nil inbound element",
			cfg: map[string]any{
				"inbounds": []any{nil},
			},
			wantInMsg: "inbounds[0] must be an object",
		},
		{
			name: "non-object routing rule element",
			cfg: map[string]any{
				"routing": map[string]any{
					"rules": []any{
						map[string]any{"type": "field", "outboundTag": "direct"},
						42,
					},
				},
			},
			wantInMsg: "routing.rules[1] must be an object",
		},
		{
			name: "nil routing rule element",
			cfg: map[string]any{
				"routing": map[string]any{
					"rules": []any{nil},
				},
			},
			wantInMsg: "routing.rules[0] must be an object",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildTestXrayCopy(tc.cfg)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected ConfigInvalidError, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantInMsg) {
				t.Fatalf("expected error containing %q, got %v", tc.wantInMsg, err)
			}

			fake := libxray.NewFakeAdapter()
			called := false
			fake.TestXrayFn = func(string) error {
				called = true
				return nil
			}
			err = RunTestXray(fake, tc.cfg)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected RunTestXray ConfigInvalidError, got %v", err)
			}
			if called {
				t.Fatal("adapter.TestXray must not be called when BuildTestXrayCopy rejects malformed entries")
			}
		})
	}
}

func TestDeepCloneValue_TypedNilSliceAnyPreservesNull(t *testing.T) {
	var typedNil []any
	cloned := DeepCloneValue(typedNil)
	if cloned != nil {
		t.Fatalf("expected nil for typed-nil []any, got %#v", cloned)
	}

	parent := map[string]any{
		"nilAny":      ([]any)(nil),
		"emptyAny":    []any{},
		"nilStr":      ([]string)(nil),
		"nilMapSlice": ([]map[string]any)(nil),
	}
	clonedMap := DeepCloneMap(parent)
	raw, err := json.Marshal(clonedMap)
	if err != nil {
		t.Fatalf("marshal cloned map: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal cloned map: %v", err)
	}
	if decoded["nilAny"] != nil {
		t.Fatalf("expected nilAny to serialize as null, got %#v", decoded["nilAny"])
	}
	emptySlice, ok := decoded["emptyAny"].([]any)
	if !ok || len(emptySlice) != 0 {
		t.Fatalf("expected emptyAny to remain [], got %#v", decoded["emptyAny"])
	}
	if decoded["nilStr"] != nil || decoded["nilMapSlice"] != nil {
		t.Fatalf("expected nilStr and nilMapSlice to serialize as null, got %#v", decoded)
	}
}

func TestAsSlice_And_BuildTestXrayCopy_StringSliceInboundTag(t *testing.T) {
	if got := asSlice(([]string)(nil)); got != nil {
		t.Fatalf("expected nil for typed-nil []string, got %#v", got)
	}
	if got := asSlice([]string{}); got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty []any for empty []string, got %#v", got)
	}
	got := asSlice([]string{"api", "tun-in"})
	if len(got) != 2 || got[0] != "api" || got[1] != "tun-in" {
		t.Fatalf("unexpected asSlice([]string) result: %#v", got)
	}

	// Verify isAPIRoutingRule and BuildTestXrayCopy strip Go-constructed rules
	// whose inboundTag is []string{"api"} even when outboundTag != "api".
	patched := map[string]any{
		"routing": map[string]any{
			"rules": []any{
				map[string]any{
					"type":        "field",
					"inboundTag":  []string{"api"},
					"outboundTag": "direct",
				},
				map[string]any{
					"type":        "field",
					"inboundTag":  []string{"tun-in"},
					"outboundTag": "direct",
				},
			},
		},
	}

	trimmed, err := BuildTestXrayCopy(patched)
	if err != nil {
		t.Fatalf("BuildTestXrayCopy failed: %v", err)
	}
	rules := asSlice(asMap(trimmed["routing"])["rules"])
	if len(rules) != 1 {
		t.Fatalf("expected api rule with []string inboundTag stripped leaving 1 rule, got %d (%+v)", len(rules), rules)
	}
	if tags := asSlice(asMap(rules[0])["inboundTag"]); len(tags) != 1 || tags[0] != "tun-in" {
		t.Fatalf("expected remaining rule to be tun-in rule, got %+v", rules[0])
	}
}
