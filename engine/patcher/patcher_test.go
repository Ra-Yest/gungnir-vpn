package patcher

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/quick"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func sampleProviderConfigJSON() []byte {
	cfg := map[string]any{
		"meta":    map[string]any{"serverDescription": "Provider NL #1"},
		"remarks": "🇳🇱 Netherlands | WI-FI",
		"log":     map[string]any{"loglevel": "debug", "dnsLog": true},
		"policy": map[string]any{
			"levels": map[string]any{
				"0": map[string]any{"handshake": 4, "connIdle": 100},
			},
		},
		"inbounds": []any{
			map[string]any{"tag": "socks-in", "listen": "127.0.0.1", "port": 10808, "protocol": "socks"},
			map[string]any{"tag": "http-in", "listen": "127.0.0.1", "port": 10809, "protocol": "http"},
		},
		"dns": map[string]any{
			"hosts": map[string]any{
				"dns.google": "8.8.8.8",
			},
			"servers": []any{
				"localhost",
				"https://dns.google/dns-query",
				"https://bare-doh.example.invalid/dns-query",
				"1.1.1.1",
			},
		},
		"outbounds": []any{
			map[string]any{
				"tag":      "wifi-nl-1",
				"protocol": "vless",
				"mux":      map[string]any{"enabled": true, "concurrency": 8},
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "203.0.113.10",
							"port":    443,
							"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}},
						},
					},
				},
				"streamSettings": map[string]any{
					"network":  "xhttp",
					"security": "reality",
					"xhttpSettings": map[string]any{
						"path": "/api/v2/sync",
						"mode": "stream-one",
						"downloadSettings": map[string]any{
							"address": "cdn.example.invalid",
							"port":    443,
						},
					},
					"realitySettings": map[string]any{
						"serverName":  "nl.example.invalid",
						"fingerprint": "firefox",
						"publicKey":   "test-pbk-value",
					},
					"finalmask": map[string]any{
						"tcp": []any{
							map[string]any{
								"type": "fragment",
								"settings": map[string]any{
									"packets":  "tlshello",
									"length":   "10-20",
									"delay":    "1-2",
									"maxSplit": "10",
								},
							},
						},
					},
					"sockopt": map[string]any{
						"tcpFastOpen": true,
					},
				},
			},
			map[string]any{
				"tag":      "lte-nl-2",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "node-2.example.invalid",
							"port":    2053,
							"users":   []any{map[string]any{"id": "22222222-2222-4222-8222-222222222222", "encryption": "none"}},
						},
					},
				},
				"streamSettings": map[string]any{
					"network":  "grpc",
					"security": "reality",
					"grpcSettings": map[string]any{
						"serviceName": "api-grpc-1",
						"multiMode":   true,
					},
					"realitySettings": map[string]any{
						"serverName": "grpc.example.invalid",
					},
					"sockopt": map[string]any{
						"dialerProxy": "wifi-nl-1",
					},
				},
			},
			map[string]any{
				"tag":      "direct",
				"protocol": "freedom",
			},
		},
		"routing": map[string]any{
			"domainStrategy": "IPIfNonMatch",
			"balancers": []any{
				map[string]any{
					"tag":         "auto-pool",
					"selector":    []any{"wifi-", "lte-"},
					"fallbackTag": "wifi-nl-1",
				},
			},
			"rules": []any{
				map[string]any{
					"type":        "field",
					"domain":      []any{"domain:provider-direct.example.invalid"},
					"outboundTag": "direct",
				},
				map[string]any{
					"type":        "field",
					"network":     "tcp,udp",
					"balancerTag": "auto-pool",
				},
			},
		},
	}
	b, _ := json.Marshal(cfg)
	return b
}

func TestPatchRulesZeroThroughSixteen(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	p := New(fake)

	zapretDir := t.TempDir()
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}
	baseContent := "# Flowseal base\nyoutube.com\ndiscord.gg\n*.googlevideo.com\n"
	userContent := "# User custom\nmy-custom-site.org # inline comment\nyoutube.com\n"
	if err := os.WriteFile(filepath.Join(zapretDir, filepath.FromSlash(FlowsealListGeneralRelPath)), []byte(baseContent), 0o644); err != nil {
		t.Fatalf("write base list: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapretDir, filepath.FromSlash(FlowsealListGeneralUserRelPath)), []byte(userContent), 0o644); err != nil {
		t.Fatalf("write user list: %v", err)
	}

	raw := sampleProviderConfigJSON()
	rawCopy := append([]byte(nil), raw...)

	opts := PatchOptions{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir: zapretDir,
		Rules: &enginev1.RulesConfig{
			Mode:      enginev1.RulesMode_RULES_MODE_USE_PROVIDER,
			AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
			AppRules:  []string{"steam.exe", "obs64.exe"},
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:user-direct.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
				{Pattern: "domain:user-proxy.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
				{Pattern: "domain:user-block.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
			},
		},
	}

	res, err := p.Patch(raw, opts)
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}

	// Non-destructive input check.
	if string(raw) != string(rawCopy) {
		t.Fatalf("raw input bytes mutated")
	}

	// Single getFreePorts call (Rule 1).
	calls := fake.Calls()
	if len(calls) != 1 || calls[0] != "getFreePorts" {
		t.Fatalf("expected single getFreePorts call, got %v", calls)
	}
	for _, port := range []int{res.Ports.ProbePort, res.Ports.MetricsPort, res.Ports.APIPort} {
		if port == libxray.ReservedPortSOCKS || port == libxray.ReservedPortHTTP || port <= 0 {
			t.Fatalf("invalid allocated port: %d", port)
		}
	}

	// Rule 2: meta & remarks stripped from root.
	if _, exists := res.Config["meta"]; exists {
		t.Fatalf("meta was not stripped")
	}
	if _, exists := res.Config["remarks"]; exists {
		t.Fatalf("remarks was not stripped")
	}

	// Rule 3: loglevel="warning", dnsLog=false.
	logMap := res.Config["log"].(map[string]any)
	if logMap["loglevel"] != "warning" || logMap["dnsLog"] != false {
		t.Fatalf("unexpected log config: %#v", logMap)
	}

	// Rule 4: policy deep-merged preserving provider levels.
	policy := res.Config["policy"].(map[string]any)
	levels := policy["levels"].(map[string]any)
	lvl0 := levels["0"].(map[string]any)
	if intVal(lvl0, "handshake") != 4 || intVal(lvl0, "connIdle") != 100 {
		t.Fatalf("provider policy.levels not preserved: %#v", lvl0)
	}
	sys := policy["system"].(map[string]any)
	for _, k := range []string{"statsInboundUplink", "statsInboundDownlink", "statsOutboundUplink", "statsOutboundDownlink"} {
		if sys[k] != true {
			t.Fatalf("policy.system.%s != true", k)
		}
	}

	// Rule 5 & 13: metrics, stats, api.
	if _, ok := res.Config["stats"].(map[string]any); !ok {
		t.Fatalf("stats section missing")
	}
	metrics := res.Config["metrics"].(map[string]any)
	if !strings.HasPrefix(strVal(metrics, "listen"), "127.0.0.1:") {
		t.Fatalf("metrics.listen not loopback: %v", metrics["listen"])
	}
	api := res.Config["api"].(map[string]any)
	if strVal(api, "tag") != "api" || !strings.HasPrefix(strVal(api, "listen"), "127.0.0.1:") {
		t.Fatalf("unexpected api section: %#v", api)
	}

	// Rule 1 & Rule 10: inbounds contain tun (sibling gateway/dns, utun10, WFP) + probe, zero 10808/10809.
	inbounds := res.Config["inbounds"].([]any)
	if len(inbounds) != 2 {
		t.Fatalf("expected 2 inbounds (tun, probe), got %d", len(inbounds))
	}
	tun := inbounds[0].(map[string]any)
	tunSettings := tun["settings"].(map[string]any)
	if tunSettings["name"] != "utun10" {
		t.Fatalf("tun.settings.name = %v, want utun10", tunSettings["name"])
	}
	gateways := extractStringOrSlice(tunSettings["gateway"])
	dnsList := extractStringOrSlice(tunSettings["dns"])
	if !reflect.DeepEqual(gateways, []string{DefaultTunGateway}) || !reflect.DeepEqual(dnsList, []string{DefaultTunDNS}) {
		t.Fatalf("unexpected sibling gateway/dns: %v / %v", tunSettings["gateway"], tunSettings["dns"])
	}
	wfp := extractStringOrSlice(tunSettings["autoSystemWfpBlockLeak"])
	if !reflect.DeepEqual(wfp, []string{"dns", "misconfigtun"}) {
		t.Fatalf("unexpected autoSystemWfpBlockLeak: %v", wfp)
	}

	// Rule 6, 7, 8: outbounds order & tags preserved, finalmask/xhttp/grpc/mux intact, sockopt.domainStrategy="UseIPv4" (default BLOCK policy).
	outbounds := res.Config["outbounds"].([]any)
	if len(outbounds) < 3 {
		t.Fatalf("expected at least 3 outbounds, got %d", len(outbounds))
	}
	ob0 := outbounds[0].(map[string]any)
	ob1 := outbounds[1].(map[string]any)
	ob2 := outbounds[2].(map[string]any)
	if ob0["tag"] != "wifi-nl-1" || ob1["tag"] != "lte-nl-2" || ob2["tag"] != "direct" {
		t.Fatalf("outbound order/tags changed: %v, %v, %v", ob0["tag"], ob1["tag"], ob2["tag"])
	}
	ss0 := ob0["streamSettings"].(map[string]any)
	if _, hasFM := ss0["finalmask"]; !hasFM {
		t.Fatalf("finalmask was lost on outbound 0")
	}
	if _, hasXHTTP := ss0["xhttpSettings"]; !hasXHTTP {
		t.Fatalf("xhttpSettings was lost on outbound 0")
	}
	so0 := ss0["sockopt"].(map[string]any)
	if so0["domainStrategy"] != "UseIPv4" || so0["tcpFastOpen"] != true {
		t.Fatalf("sockopt not properly patched on outbound 0: %#v", so0)
	}
	so1 := ob1["streamSettings"].(map[string]any)["sockopt"].(map[string]any)
	if so1["domainStrategy"] != "UseIPv4" || so1["dialerProxy"] != "wifi-nl-1" {
		t.Fatalf("sockopt not properly patched on outbound 1: %#v", so1)
	}

	// Rule 8 DNS sanitization: localhost & bare DoH removed, hosts-backed DoH & 1.1.1.1 kept, fallback=false.
	if res.RequireSystemDNSFallback {
		t.Fatalf("expected RequireSystemDNSFallback=false when safe servers remain")
	}
	dnsServers := extractStringOrSlice(res.Config["dns"].(map[string]any)["servers"])
	expectedServers := []string{"https://dns.google/dns-query", "1.1.1.1"}
	if !reflect.DeepEqual(dnsServers, expectedServers) {
		t.Fatalf("dns.servers = %v, want %v", dnsServers, expectedServers)
	}

	// Rule 0 -> TUN DNS 53 -> User Domain Rules (Rule 14) -> Hybrid (Rule 9) -> User Process Rules -> Provider Rules.
	rules := res.Config["routing"].(map[string]any)["rules"].([]any)
	if !isAPIGuardRule(rules[0].(map[string]any)) {
		t.Fatalf("routing.rules[0] is not Rule 0 API Guard: %#v", rules[0])
	}
	// Verify ordering: Rule 0 -> tun dns 53 -> user direct -> hybrid direct -> user process -> provider rules.
	idxUserDirect, idxUserProc, idxTunDNS, idxHybrid, idxProvider := -1, -1, -1, -1, -1
	for i, item := range rules {
		r := item.(map[string]any)
		domains := extractStringOrSlice(r["domain"])
		procs := extractStringOrSlice(r["process"])
		if len(domains) == 1 && domains[0] == "domain:user-direct.example" {
			idxUserDirect = i
		}
		if len(procs) == 2 && procs[0] == "steam.exe" {
			idxUserProc = i
		}
		if isTunDNSRule(r, "dns-out") {
			idxTunDNS = i
		}
		if len(domains) == 4 && domains[0] == "domain:youtube.com" && domains[3] == "domain:my-custom-site.org" {
			idxHybrid = i
		}
		if len(domains) == 1 && domains[0] == "domain:provider-direct.example.invalid" {
			idxProvider = i
		}
	}
	if !(0 < idxTunDNS && idxTunDNS < idxUserDirect && idxUserDirect < idxHybrid && idxHybrid < idxUserProc && idxUserProc < idxProvider) {
		t.Fatalf("routing rule priority violated: tunDNS=%d userDirect=%d hybrid=%d userProc=%d provider=%d",
			idxTunDNS, idxUserDirect, idxHybrid, idxUserProc, idxProvider)
	}

	// Verify base Flowseal list was NEVER modified ([HYB-1]).
	gotBase, err := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(FlowsealListGeneralRelPath)))
	if err != nil || string(gotBase) != baseContent {
		t.Fatalf("base Flowseal list was modified or unreadable")
	}

	// Rule 12: Trimmed testXray copy removes tun, api, metrics AND rules referencing api/tun.
	if _, hasAPI := res.TrimmedTestConfig["api"]; hasAPI {
		t.Fatalf("trimmed config still contains api")
	}
	if _, hasMetrics := res.TrimmedTestConfig["metrics"]; hasMetrics {
		t.Fatalf("trimmed config still contains metrics")
	}
	for _, item := range res.TrimmedTestConfig["inbounds"].([]any) {
		inb := item.(map[string]any)
		if inb["protocol"] == "tun" || inb["tag"] == "tun" {
			t.Fatalf("trimmed config still contains tun inbound")
		}
	}
	for _, item := range res.TrimmedTestConfig["routing"].(map[string]any)["rules"].([]any) {
		r := item.(map[string]any)
		if ruleReferencesAPIOrTun(r) {
			t.Fatalf("trimmed config still contains rule referencing api/tun: %#v", r)
		}
	}
	// Verify trimmed config passes libxray.TestXray cleanly.
	if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
		t.Fatalf("libxray.TestXray rejected trimmed config: %v", err)
	}

	// ADR-004: probeConfig contains strictly outbounds + dialerProxy, zero routing/dns/policy.
	if res.ProbeConfig == nil || res.ProbeConfig.Hash == "" {
		t.Fatalf("missing probeConfig or hash")
	}
	if len(res.ProbeConfig.Config) != 1 {
		t.Fatalf("probeConfig must only have 'outbounds' key, got keys: %v", res.ProbeConfig.Config)
	}
	for _, forbidden := range []string{"routing", "dns", "policy", "inbounds", "api", "metrics", "stats"} {
		if _, exists := res.ProbeConfig.Config[forbidden]; exists {
			t.Fatalf("probeConfig must not contain %q", forbidden)
		}
	}
	// Verify targeted probeConfig puts target at outbounds[0] and includes dialerProxy dependency ("lte-nl-2" -> "wifi-nl-1").
	targetedProbe, err := BuildProbeConfig(raw, "lte-nl-2")
	if err != nil {
		t.Fatalf("BuildProbeConfig(lte-nl-2) failed: %v", err)
	}
	probeObs := targetedProbe.Config["outbounds"].([]any)
	if len(probeObs) != 2 {
		t.Fatalf("expected 2 outbounds (lte-nl-2 + wifi-nl-1) in dialerProxy probe chain, got %d", len(probeObs))
	}
	if probeObs[0].(map[string]any)["tag"] != "lte-nl-2" || probeObs[1].(map[string]any)["tag"] != "wifi-nl-1" {
		t.Fatalf("targeted probeConfig must place target at outbounds[0] followed by dialerProxy dependency, got [%v, %v]",
			probeObs[0].(map[string]any)["tag"], probeObs[1].(map[string]any)["tag"])
	}
	if _, err := fake.PingBatch(context.Background(), libxray.PingBatchRequest{
		Configs: []string{string(targetedProbe.JSON)},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: 5 * time.Second,
	}); err != nil {
		t.Fatalf("libxray.PingBatch rejected probeConfig: %v", err)
	}
}

func TestDNSSanitizationFallbackAndIdempotency(t *testing.T) {
	p := New(libxray.NewFakeAdapter())

	// Case 1: Only localhost and bare DoH/DoT without dns.hosts -> never keep "localhost",
	// replace with safe fallbackIP, and set RequireSystemDNSFallback = false because bin/xray.exe
	// does not support -set-dns=true.
	cfgOnlyBareDoH := map[string]any{
		"dns": map[string]any{
			"servers": []any{
				"localhost",
				"https://doh.provider.invalid/dns-query",
				map[string]any{"address": "tls://dot.provider.invalid"},
			},
		},
		"outbounds": []any{
			map[string]any{
				"tag":      "proxy-0",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{map[string]any{"address": "198.51.100.1", "port": 443, "users": []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111"}}}},
				},
			},
		},
	}
	raw, _ := json.Marshal(cfgOnlyBareDoH)
	fixed := &AllocatedPorts{ProbePort: 24001, MetricsPort: 24002, APIPort: 24003}
	auth := &ProbeAuth{Username: "u", Password: "p"}
	opts := PatchOptions{FixedPorts: fixed, ProbeAuth: auth}

	res1, err := p.Patch(raw, opts)
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	if res1.RequireSystemDNSFallback {
		t.Fatalf("expected RequireSystemDNSFallback=false when unsafe servers are replaced with safe fallback")
	}
	dnsMap := res1.Config["dns"].(map[string]any)
	if dnsMap["tag"] != DefaultDNSInTag {
		t.Fatalf("expected dns.tag=%q, got %v", DefaultDNSInTag, dnsMap["tag"])
	}
	gotServers := extractStringOrSlice(dnsMap["servers"])
	if !reflect.DeepEqual(gotServers, []string{defaultBootstrapDNS}) {
		t.Fatalf("expected localhost/bare DoH to fall back to [%q], got %v", defaultBootstrapDNS, gotServers)
	}

	// Re-patch must be strictly idempotent.
	res2, err := p.Patch(res1.ConfigJSON, opts)
	if err != nil {
		t.Fatalf("second Patch failed: %v", err)
	}
	if res2.RequireSystemDNSFallback {
		t.Fatalf("expected RequireSystemDNSFallback=false on second Patch")
	}
	if string(res1.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatalf("fallback DNS config not idempotent:\n1: %s\n2: %s", res1.ConfigJSON, res2.ConfigJSON)
	}
}

func TestValidationNegativeCases(t *testing.T) {
	p := New(libxray.NewFakeAdapter())

	tests := []struct {
		name         string
		cfg          map[string]any
		opts         PatchOptions
		validateOnly bool
	}{
		{
			name: "blackhole_first_outbound",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{"tag": "block", "protocol": "blackhole"},
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
			},
		},
		{
			name: "stub_zero_address_first_outbound",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{
						"tag":      "proxy",
						"protocol": "vless",
						"settings": map[string]any{
							"vnext": []any{map[string]any{"address": "0.0.0.0", "port": 1, "users": []any{map[string]any{"id": nilUUID}}}},
						},
					},
				},
			},
		},
		{
			name:         "dangling_outbound_tag_in_rule",
			validateOnly: true,
			cfg: map[string]any{
				"api": map[string]any{"tag": "api"},
				"inbounds": []any{
					map[string]any{
						"tag": "tun", "protocol": "tun",
						"settings": map[string]any{"name": DefaultTunName, "gateway": []any{DefaultTunGateway}, "dns": []any{DefaultTunDNS}},
					},
				},
				"outbounds": []any{
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
				"routing": map[string]any{
					"rules": []any{
						map[string]any{"type": "field", "inboundTag": []any{"api"}, "outboundTag": "api"},
						map[string]any{"type": "field", "domain": []any{"domain:example.com"}, "outboundTag": "nonexistent"},
					},
				},
			},
		},
		{
			name:         "dangling_balancer_tag_in_rule",
			validateOnly: true,
			cfg: map[string]any{
				"api": map[string]any{"tag": "api"},
				"inbounds": []any{
					map[string]any{
						"tag": "tun", "protocol": "tun",
						"settings": map[string]any{"name": DefaultTunName, "gateway": []any{DefaultTunGateway}, "dns": []any{DefaultTunDNS}},
					},
				},
				"outbounds": []any{
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
				"routing": map[string]any{
					"rules": []any{
						map[string]any{"type": "field", "inboundTag": []any{"api"}, "outboundTag": "api"},
						map[string]any{"type": "field", "network": "tcp", "balancerTag": "missing-bal"},
					},
				},
			},
		},
		{
			name:         "dangling_fallback_tag_in_balancer",
			validateOnly: true,
			cfg: map[string]any{
				"api": map[string]any{"tag": "api"},
				"inbounds": []any{
					map[string]any{
						"tag": "tun", "protocol": "tun",
						"settings": map[string]any{"name": DefaultTunName, "gateway": []any{DefaultTunGateway}, "dns": []any{DefaultTunDNS}},
					},
				},
				"outbounds": []any{
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
				"routing": map[string]any{
					"balancers": []any{
						map[string]any{"tag": "pool", "selector": []any{"proxy"}, "fallbackTag": "ghost"},
					},
					"rules": []any{
						map[string]any{"type": "field", "inboundTag": []any{"api"}, "outboundTag": "api"},
					},
				},
			},
		},
		{
			name: "dead_balancer_with_dangling_fallback",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
				"routing": map[string]any{
					"balancers": []any{
						map[string]any{"tag": "pool", "selector": []any{"missing-node"}, "fallbackTag": "ghost"},
					},
				},
			},
		},
		{
			name: "no_proxy_outbounds",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{"tag": "direct", "protocol": "freedom"},
				},
			},
		},
		{
			name: "dangling_dialer_proxy",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{
						"tag":      "proxy",
						"protocol": "vless",
						"streamSettings": map[string]any{
							"sockopt": map[string]any{"dialerProxy": "missing-hop"},
						},
					},
				},
			},
		},
		{
			name: "download_settings_missing_address_issue_5997",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{
						"tag":      "proxy",
						"protocol": "vless",
						"streamSettings": map[string]any{
							"network": "xhttp",
							"xhttpSettings": map[string]any{
								"path":             "/sync",
								"downloadSettings": map[string]any{"port": 443},
							},
						},
					},
				},
			},
		},
		{
			name: "tun_dns_outside_gateway_subnet",
			cfg: map[string]any{
				"outbounds": []any{
					map[string]any{"tag": "proxy", "protocol": "vless"},
				},
			},
			opts: PatchOptions{
				TunGateway: "172.19.0.1/30",
				TunDNS:     "10.0.0.53",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.validateOnly {
				err = ValidateFullConfig(tc.cfg)
			} else {
				raw, _ := json.Marshal(tc.cfg)
				_, err = p.Patch(raw, tc.opts)
			}
			if err == nil {
				t.Fatalf("expected CONFIG_INVALID error, got nil")
			}
			if !errors.Is(err, ErrConfigInvalid) {
				t.Fatalf("expected ErrConfigInvalid, got: %v", err)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.ReasonCode() != enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID {
				t.Fatalf("expected ValidationError with REASON_CODE_CONFIG_INVALID, got %T (%v)", err, err)
			}
		})
	}

	// Malformed JSON negative test.
	if _, err := p.Patch([]byte("{not-json"), PatchOptions{}); !errors.Is(err, ErrConfigInvalid) {
		t.Fatalf("expected ErrConfigInvalid on malformed JSON, got %v", err)
	}
}

func TestHybridListsContractAndExclusions(t *testing.T) {
	// [HYB-1] Verify writable vs read-only base list guards.
	for _, rel := range FlowsealWritableUserListRelPaths {
		if !IsWritableFlowsealList(rel) {
			t.Fatalf("expected %q to be writable", rel)
		}
		if IsBaseFlowsealList(rel) {
			t.Fatalf("expected %q NOT to be base list", rel)
		}
	}
	for _, rel := range FlowsealReadOnlyBaseListRelPaths {
		if IsWritableFlowsealList(rel) {
			t.Fatalf("base list %q must NOT be writable", rel)
		}
		if !IsBaseFlowsealList(rel) {
			t.Fatalf("expected %q to be base list", rel)
		}
	}
	// Windows backslash normalization check.
	if !IsWritableFlowsealList(`lists\ipset-exclude-user.txt`) {
		t.Fatalf("backslash path should normalize to writable user list")
	}

	// [HYB-2] Line filtering & exclusion extraction.
	ips, domains, err := ExtractHybridExclusions(sampleProviderConfigJSON(), DefaultTunGateway)
	if err != nil {
		t.Fatalf("ExtractHybridExclusions failed: %v", err)
	}
	expectedIPs := []string{"172.19.0.0/30", "203.0.113.10"}
	if !reflect.DeepEqual(ips, expectedIPs) {
		t.Fatalf("ipExclusions = %v, want %v", ips, expectedIPs)
	}
	expectedDomains := []string{"nl.example.invalid", "node-2.example.invalid", "grpc.example.invalid"}
	if !reflect.DeepEqual(domains, expectedDomains) {
		t.Fatalf("domainExclusions = %v, want %v", domains, expectedDomains)
	}
}

func TestPatchRealSubscriptionFixtureEntries(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "testdata", "fixtures", "real-sub-01-b64.txt")
	body, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read real fixture: %v", err)
	}
	fake := libxray.NewFakeAdapter()
	subParser := subscription.NewParser(fake)
	parsed, err := subParser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-real-01",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{},
		Body:           body,
	})
	if err != nil {
		t.Fatalf("parse real fixture: %v", err)
	}
	if len(parsed.Entries) != 36 {
		t.Fatalf("expected 36 entries, got %d", len(parsed.Entries))
	}

	p := New(fake)
	for i, entry := range parsed.Entries {
		res, err := p.Patch(entry.RawJSON, PatchOptions{
			Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		})
		if err != nil {
			t.Fatalf("Patch entry[%d] (%s) failed: %v", i, entry.Remarks, err)
		}
		if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
			t.Fatalf("TestXray entry[%d] failed: %v", i, err)
		}
		// Idempotency check on every real fixture entry.
		res2, err := p.Patch(res.ConfigJSON, PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			FixedPorts: &res.Ports,
			ProbeAuth:  &res.ProbeAuth,
		})
		if err != nil {
			t.Fatalf("re-Patch entry[%d] failed: %v", i, err)
		}
		if string(res.ConfigJSON) != string(res2.ConfigJSON) {
			t.Fatalf("entry[%d] patch is not idempotent", i)
		}
	}
}

func TestPropertyIdempotencyOrderAndZeroReservedPorts(t *testing.T) {
	p := New(libxray.NewFakeAdapter())

	prop := func(seed uint8, numProxies uint8, useHybrid bool, onlyUser bool, addUnsafeDNS bool, addReservedInbounds bool) bool {
		n := int(numProxies%4) + 1
		outbounds := make([]any, 0, n+1)
		expectedTags := make([]string, 0, n)
		for i := 0; i < n; i++ {
			tag := "node-" + string(rune('a'+i))
			expectedTags = append(expectedTags, tag)
			ob := map[string]any{
				"tag":      tag,
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100." + string(rune('1'+i)),
							"port":    443 + i,
							"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111"}},
						},
					},
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
				},
			}
			outbounds = append(outbounds, ob)
		}

		cfg := map[string]any{
			"meta":      map[string]any{"seed": int(seed)},
			"remarks":   "test-node",
			"outbounds": outbounds,
		}
		if addReservedInbounds {
			cfg["inbounds"] = []any{
				map[string]any{"tag": "socks", "port": 10808, "protocol": "socks"},
				map[string]any{"tag": "http", "port": 10809, "protocol": "http"},
			}
		}
		if addUnsafeDNS {
			cfg["dns"] = map[string]any{
				"servers": []any{"localhost", "1.1.1.1"},
			}
		}

		mode := enginev1.ConnectionMode_CONNECTION_MODE_VPN
		var hybridDomains []string
		if useHybrid {
			mode = enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
			hybridDomains = []string{"youtube.com", "discord.gg"}
		}
		rulesMode := enginev1.RulesMode_RULES_MODE_USE_PROVIDER
		if onlyUser {
			rulesMode = enginev1.RulesMode_RULES_MODE_ONLY_USER
		}
		opts := PatchOptions{
			Mode:          mode,
			HybridDomains: hybridDomains,
			Rules: &enginev1.RulesConfig{
				Mode: rulesMode,
				DomainRules: []*enginev1.DomainRule{
					{Pattern: "domain:custom.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
				},
			},
		}

		raw, err := json.Marshal(cfg)
		if err != nil {
			return false
		}
		res1, err := p.Patch(raw, opts)
		if err != nil {
			return false
		}
		// 1. Outbounds order preserved for all provider proxy outbounds.
		gotObs := res1.Config["outbounds"].([]any)
		for i, wantTag := range expectedTags {
			if gotObs[i].(map[string]any)["tag"] != wantTag {
				return false
			}
		}
		// 2. Zero 10808/10809 leaks in serialized JSON.
		s1 := string(res1.ConfigJSON)
		if strings.Contains(s1, "10808") || strings.Contains(s1, "10809") {
			return false
		}
		// 3. Idempotency with fresh ephemeral ports (normalized via StripEphemeralFields).
		res2, err := p.Patch(res1.ConfigJSON, opts)
		if err != nil {
			return false
		}
		norm1, _ := json.Marshal(StripEphemeralFields(res1.Config))
		norm2, _ := json.Marshal(StripEphemeralFields(res2.Config))
		if string(norm1) != string(norm2) {
			return false
		}
		// 4. Exact byte-for-byte idempotency when ports & auth are fixed.
		fixedOpts := opts
		fixedOpts.FixedPorts = &res1.Ports
		fixedOpts.ProbeAuth = &res1.ProbeAuth
		res3, err := p.Patch(res1.ConfigJSON, fixedOpts)
		if err != nil {
			return false
		}
		return string(res1.ConfigJSON) == string(res3.ConfigJSON)
	}

	if err := quick.Check(prop, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatalf("property check failed: %v", err)
	}
}

func TestAppPolicyOnlySelectedWhitespaceRulesNoBypass(t *testing.T) {
	p := New(libxray.NewFakeAdapter())
	cfg := map[string]any{
		"outbounds": []any{
			map[string]any{
				"tag":      "proxy-0",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{map[string]any{
						"address": "198.51.100.10",
						"port":    443,
						"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111"}},
					}},
				},
			},
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal cfg: %v", err)
	}

	// Negative/edge case: whitespace-only AppRules under ONLY_SELECTED must NOT emit
	// a catch-all tun -> direct bypass rule.
	resBlank, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED,
			AppRules:  []string{"", "   ", "\t\n"},
		},
	})
	if err != nil {
		t.Fatalf("Patch with whitespace AppRules failed: %v", err)
	}
	for _, item := range resBlank.Config["routing"].(map[string]any)["rules"].([]any) {
		r := item.(map[string]any)
		if _, hasProcess := r["process"]; hasProcess {
			t.Fatalf("unexpected process rule for whitespace-only AppRules: %#v", r)
		}
		if r["outboundTag"] == DefaultDirectTag && hasStringInSlice(r["inboundTag"], DefaultTunTag) {
			if _, hasPort := r["port"]; !hasPort {
				t.Fatalf("whitespace-only AppRules emitted catch-all tun -> direct VPN bypass rule: %#v", r)
			}
		}
	}

	// Positive case: mixed whitespace + valid app name emits trimmed process rule AND catch-all tun -> direct.
	resValid, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED,
			AppRules:  []string{"  ", " chrome.exe \t"},
		},
	})
	if err != nil {
		t.Fatalf("Patch with valid AppRules failed: %v", err)
	}
	var sawProcess, sawCatchAllDirect bool
	for _, item := range resValid.Config["routing"].(map[string]any)["rules"].([]any) {
		r := item.(map[string]any)
		if procs, ok := r["process"].([]any); ok && len(procs) == 1 && procs[0] == "chrome.exe" && r["outboundTag"] == "proxy-0" {
			sawProcess = true
		}
		if r["outboundTag"] == DefaultDirectTag && hasStringInSlice(r["inboundTag"], DefaultTunTag) {
			if _, hasPort := r["port"]; !hasPort {
				sawCatchAllDirect = true
			}
		}
	}
	if !sawProcess || !sawCatchAllDirect {
		t.Fatalf("expected both trimmed process rule and catch-all tun -> direct rule (sawProcess=%v, sawCatchAllDirect=%v)", sawProcess, sawCatchAllDirect)
	}
}

func TestAuxiliaryOutboundTagCollisionsAndIdempotency(t *testing.T) {
	p := New(libxray.NewFakeAdapter())
	// Provider proxy outbounds intentionally occupy DefaultDirectTag ("direct"),
	// DefaultDNSOutTag ("dns-out"), and DefaultBlockTag ("block").
	cfg := map[string]any{
		"outbounds": []any{
			map[string]any{
				"tag":      DefaultDirectTag,
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{map[string]any{
						"address": "198.51.100.21",
						"port":    443,
						"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111"}},
					}},
				},
			},
			map[string]any{
				"tag":      DefaultDNSOutTag,
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{map[string]any{
						"address": "198.51.100.22",
						"port":    443,
						"users":   []any{map[string]any{"id": "22222222-2222-4222-8222-222222222222"}},
					}},
				},
			},
			map[string]any{
				"tag":      DefaultBlockTag,
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{map[string]any{
						"address": "198.51.100.23",
						"port":    443,
						"users":   []any{map[string]any{"id": "33333333-3333-4333-8333-333333333333"}},
					}},
				},
			},
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal cfg: %v", err)
	}

	opts := PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:direct.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
				{Pattern: "domain:ads.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
			},
		},
	}

	res1, err := p.Patch(raw, opts)
	if err != nil {
		t.Fatalf("Patch with colliding outbound tags failed: %v", err)
	}

	obs := res1.Config["outbounds"].([]any)
	if len(obs) != 6 {
		t.Fatalf("expected 6 outbounds (3 provider vless + 3 non-colliding synthetic), got %d", len(obs))
	}
	// Original provider outbounds order and tags must remain intact at indices 0..2.
	wantProviderTags := []string{DefaultDirectTag, DefaultDNSOutTag, DefaultBlockTag}
	for i, wantTag := range wantProviderTags {
		ob := obs[i].(map[string]any)
		if ob["tag"] != wantTag || ob["protocol"] != "vless" {
			t.Fatalf("outbounds[%d] corrupted: got tag=%v protocol=%v", i, ob["tag"], ob["protocol"])
		}
	}

	// Synthetic outbounds must have non-colliding tags and proper protocols.
	protoByTag := make(map[string]string, len(obs))
	for _, item := range obs {
		ob := item.(map[string]any)
		protoByTag[ob["tag"].(string)] = ob["protocol"].(string)
	}
	wantDirectTag := DefaultDirectTag + "-gungnir"
	wantDNSTag := DefaultDNSOutTag + "-gungnir"
	wantBlockTag := DefaultBlockTag + "-gungnir"
	if protoByTag[wantDirectTag] != "freedom" {
		t.Fatalf("expected %q to be freedom, got %q", wantDirectTag, protoByTag[wantDirectTag])
	}
	if protoByTag[wantDNSTag] != "dns" {
		t.Fatalf("expected %q to be dns, got %q", wantDNSTag, protoByTag[wantDNSTag])
	}
	if protoByTag[wantBlockTag] != "blackhole" {
		t.Fatalf("expected %q to be blackhole, got %q", wantBlockTag, protoByTag[wantBlockTag])
	}

	// Verify routing rules target the synthetic non-colliding tags, not the vless proxies.
	var sawDirectRule, sawBlockRule, sawDNSRule bool
	for _, item := range res1.Config["routing"].(map[string]any)["rules"].([]any) {
		r := item.(map[string]any)
		if hasStringInSlice(r["domain"], "domain:direct.example") && r["outboundTag"] == wantDirectTag {
			sawDirectRule = true
		}
		if hasStringInSlice(r["domain"], "domain:ads.example") && r["outboundTag"] == wantBlockTag {
			sawBlockRule = true
		}
		if r["port"] == "53" && hasStringInSlice(r["inboundTag"], DefaultTunTag) && r["outboundTag"] == wantDNSTag {
			sawDNSRule = true
		}
	}
	if !sawDirectRule || !sawBlockRule || !sawDNSRule {
		t.Fatalf("routing rules did not use non-colliding synthetic tags (direct=%v, block=%v, dns=%v)",
			sawDirectRule, sawBlockRule, sawDNSRule)
	}

	// Verify idempotency: patch(patch(x)) == patch(x) with fixed ports & auth.
	fixedOpts := opts
	fixedOpts.FixedPorts = &res1.Ports
	fixedOpts.ProbeAuth = &res1.ProbeAuth
	res2, err := p.Patch(res1.ConfigJSON, fixedOpts)
	if err != nil {
		t.Fatalf("second Patch with colliding outbound tags failed: %v", err)
	}
	if string(res1.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatalf("colliding outbound tag patching is not idempotent")
	}
}

func hasStringInSlice(raw any, target string) bool {
	items, ok := raw.([]any)
	if !ok {
		return false
	}
	for _, it := range items {
		if s, ok := it.(string); ok && s == target {
			return true
		}
	}
	return false
}
