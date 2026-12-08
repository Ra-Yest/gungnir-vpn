package patcher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestDNSTagAndRoutingPriorityAboveAllBypassRules(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	p := New(fake)

	// Provider sets custom dns.tag and even includes a leaking dns-in -> direct rule.
	raw := []byte(`{
		"dns": {
			"tag": "provider-dns",
			"servers": ["1.1.1.1"]
		},
		"outbounds": [
			{
				"tag": "proxy-1",
				"protocol": "vless",
				"settings": {
					"vnext": [{
						"address": "198.51.100.10",
						"port": 443,
						"users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}]
					}]
				},
				"streamSettings": {"network": "tcp", "security": "tls"}
			},
			{"tag": "direct", "protocol": "freedom"}
		],
		"routing": {
			"rules": [
				{"type": "field", "inboundTag": ["dns-in"], "outboundTag": "direct"},
				{"type": "field", "domain": ["domain:provider-direct.example"], "outboundTag": "direct"}
			]
		}
	}`)

	opts := PatchOptions{
		Mode:          enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		HybridDomains: []string{"youtube.com"},
		FixedPorts:    &AllocatedPorts{ProbePort: 44011, MetricsPort: 44012, APIPort: 44013},
		ProbeAuth:     &ProbeAuth{Username: "u", Password: "p"},
		Rules: &enginev1.RulesConfig{
			DirectRuPresetEnabled: true,
			Mode:                  enginev1.RulesMode_RULES_MODE_USE_PROVIDER,
			AppPolicy:             enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
			AppRules:              []string{"chrome.exe"},
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:user-direct.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
			},
		},
	}

	res, err := p.Patch(raw, opts)
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	if err := ValidateFullConfig(res.Config); err != nil {
		t.Fatalf("ValidateFullConfig failed: %v", err)
	}
	if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
		t.Fatalf("TestXray failed: %v", err)
	}

	dnsMap := res.Config["dns"].(map[string]any)
	if dnsMap["tag"] != DefaultDNSInTag {
		t.Fatalf("dns.tag = %v, want %q", dnsMap["tag"], DefaultDNSInTag)
	}

	rules := res.Config["routing"].(map[string]any)["rules"].([]any)
	idxTunDNS, idxDNSIn, idxUserDirect, idxHybrid, idxRuDoH, idxDirectRu, idxProvider := -1, -1, -1, -1, -1, -1, -1
	dnsInCount := 0
	for i, item := range rules {
		r := item.(map[string]any)
		doms := extractStringOrSlice(r["domain"])
		switch {
		case isTunDNSRule(r, DefaultDNSOutTag):
			idxTunDNS = i
		case isDNSInRule(r):
			dnsInCount++
			if idxDNSIn == -1 {
				idxDNSIn = i
			}
			if r["outboundTag"] != "proxy-1" {
				t.Fatalf("dns-in rule must target proxy-1, got %#v", r)
			}
		case len(doms) == 1 && doms[0] == "domain:user-direct.example":
			idxUserDirect = i
		case len(doms) == 1 && doms[0] == "domain:youtube.com":
			idxHybrid = i
		case len(doms) == 6 && doms[0] == "domain:dns.yandex.ru":
			idxRuDoH = i
			if r["outboundTag"] != "proxy-1" {
				t.Fatalf("Russian DoH/DoT rule must target proxy-1, got %#v", r)
			}
		case len(doms) == 3 && doms[0] == "domain:ru":
			idxDirectRu = i
		case len(doms) == 1 && doms[0] == "domain:provider-direct.example":
			idxProvider = i
		}
	}

	if dnsInCount != 1 {
		t.Fatalf("expected exactly 1 dns-in rule (leaking provider dns-in rule must be stripped), got %d", dnsInCount)
	}
	if idxDNSIn != idxTunDNS+1 {
		t.Fatalf("expected dns-in rule immediately after tunDNSRule (%d), got %d", idxTunDNS+1, idxDNSIn)
	}
	if !(0 < idxTunDNS && idxTunDNS < idxDNSIn && idxDNSIn < idxUserDirect && idxUserDirect < idxHybrid && idxHybrid < idxRuDoH && idxRuDoH < idxDirectRu && idxDirectRu < idxProvider) {
		t.Fatalf("rule ordering violated: tunDNS=%d dnsIn=%d userDirect=%d hybrid=%d ruDoH=%d directRu=%d provider=%d",
			idxTunDNS, idxDNSIn, idxUserDirect, idxHybrid, idxRuDoH, idxDirectRu, idxProvider)
	}

	// Idempotency check.
	res2, err := p.Patch(res.ConfigJSON, opts)
	if err != nil {
		t.Fatalf("re-Patch failed: %v", err)
	}
	if string(res.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatalf("patch is not idempotent:\n1: %s\n2: %s", res.ConfigJSON, res2.ConfigJSON)
	}

	verifyWithRealXray(t, "dns-tag-priority.json", res.ConfigJSON)
}

func TestDNSInAndRuDoHRulesUseBalancerTarget(t *testing.T) {
	p := New(libxray.NewFakeAdapter())
	raw := []byte(`{
		"outbounds": [
			{
				"tag": "wifi-nl-1",
				"protocol": "vless",
				"settings": {
					"vnext": [{
						"address": "203.0.113.10",
						"port": 443,
						"users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}]
					}]
				},
				"streamSettings": {"network": "tcp", "security": "tls"}
			},
			{"tag": "direct", "protocol": "freedom"}
		],
		"burstObservatory": {
			"subjectSelector": ["wifi-"],
			"pingConfig": {
				"destination": "https://connectivitycheck.gstatic.com/generate_204",
				"interval": "15m",
				"sampling": 5,
				"timeout": "5s"
			}
		},
		"routing": {
			"balancers": [
				{
					"tag": "auto-pool",
					"selector": ["wifi-"],
					"fallbackTag": "wifi-nl-1",
					"strategy": {"type": "leastLoad"}
				}
			],
			"rules": [
				{"type": "field", "network": "tcp,udp", "balancerTag": "auto-pool"}
			]
		}
	}`)

	res, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			DirectRuPresetEnabled: true,
		},
	})
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	if err := ValidateFullConfig(res.Config); err != nil {
		t.Fatalf("ValidateFullConfig failed: %v", err)
	}

	rules := res.Config["routing"].(map[string]any)["rules"].([]any)
	var sawDNSInBal, sawRuDoHBal bool
	idxRuDoH, idxDirectRu := -1, -1
	for i, item := range rules {
		r := item.(map[string]any)
		if isDNSInRule(r) {
			if r["balancerTag"] != "auto-pool" || r["outboundTag"] != nil {
				t.Fatalf("expected dns-in rule to use balancerTag=auto-pool, got %#v", r)
			}
			sawDNSInBal = true
		}
		doms := extractStringOrSlice(r["domain"])
		if len(doms) == 6 && doms[0] == "domain:dns.yandex.ru" {
			idxRuDoH = i
			if r["balancerTag"] != "auto-pool" || r["outboundTag"] != nil {
				t.Fatalf("expected Russian DoH/DoT rule to use balancerTag=auto-pool, got %#v", r)
			}
			want := []string{
				"domain:dns.yandex.ru",
				"domain:common.dot.dns.yandex.ru",
				"domain:dns.yandex.net",
				"domain:safe.dns.yandex.ru",
				"domain:family.dns.yandex.ru",
				"domain:dns.comss.one",
			}
			if !reflect.DeepEqual(doms, want) {
				t.Fatalf("Russian DoH/DoT domain list = %v, want %v", doms, want)
			}
			sawRuDoHBal = true
		}
		if len(doms) == 3 && doms[0] == "domain:ru" {
			idxDirectRu = i
		}
	}
	if !sawDNSInBal || !sawRuDoHBal || !(idxRuDoH >= 0 && idxRuDoH < idxDirectRu) {
		t.Fatalf("missing balancer rules or wrong order: dnsIn=%v ruDoH=%v idxRuDoH=%d idxDirectRu=%d",
			sawDNSInBal, sawRuDoHBal, idxRuDoH, idxDirectRu)
	}
	verifyWithRealXray(t, "balancer-dns-in-ru-doh.json", res.ConfigJSON)
}

func TestLocalPlusSchemesRewrittenAndLocalhostNeverRetained(t *testing.T) {
	p := New(libxray.NewFakeAdapter())

	// Mix of +local schemes (IP-based, hosts-mapped, object form, and unmapped/localhost).
	raw := []byte(`{
		"dns": {
			"hosts": {
				"dns.google": "8.8.8.8"
			},
			"servers": [
				"localhost",
				"https+local://1.1.1.1/dns-query",
				"https+local://dns.google/dns-query",
				"https+local://bare-unmapped.example/dns-query",
				"tcp+local://8.8.8.8",
				{"address": "quic+local://94.140.14.14", "port": 853},
				{"address": "tcp+local://127.0.0.1"}
			]
		},
		"outbounds": [
			{
				"tag": "proxy-1",
				"protocol": "vless",
				"settings": {
					"vnext": [{
						"address": "198.51.100.10",
						"port": 443,
						"users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}]
					}]
				},
				"streamSettings": {"network": "tcp", "security": "tls"}
			}
		]
	}`)

	opts := PatchOptions{
		Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		FixedPorts: &AllocatedPorts{ProbePort: 44111, MetricsPort: 44112, APIPort: 44113},
		ProbeAuth:  &ProbeAuth{Username: "u", Password: "p"},
	}

	res, err := p.Patch(raw, opts)
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	if res.RequireSystemDNSFallback {
		t.Fatalf("expected RequireSystemDNSFallback=false")
	}

	if strings.Contains(string(res.ConfigJSON), "+local://") {
		t.Fatalf("patched config must not contain +local:// schemes: %s", res.ConfigJSON)
	}
	if strings.Contains(string(res.ConfigJSON), `"localhost"`) {
		t.Fatalf("patched config must never contain localhost in dns.servers: %s", res.ConfigJSON)
	}

	servers := res.Config["dns"].(map[string]any)["servers"].([]any)
	want := []any{
		"https://1.1.1.1/dns-query",
		"https://dns.google/dns-query",
		"tcp://8.8.8.8",
		map[string]any{"address": "quic://94.140.14.14", "port": float64(853)},
	}
	if !reflect.DeepEqual(servers, want) {
		t.Fatalf("sanitized servers = %#v, want %#v", servers, want)
	}

	// Idempotency.
	res2, err := p.Patch(res.ConfigJSON, opts)
	if err != nil {
		t.Fatalf("re-Patch failed: %v", err)
	}
	if string(res.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatalf("+local rewrite patch is not idempotent")
	}

	verifyWithRealXray(t, "local-schemes-rewritten.json", res.ConfigJSON)

	// Case 2: Only localhost + unmapped +local DoH -> replaced by safe fallbackIP respecting Ipv6Policy.
	onlyLocalhost := []byte(`{
		"dns": {
			"servers": ["localhost", "https+local://bare.example.invalid/dns-query"]
		},
		"outbounds": [
			{
				"tag": "proxy-1",
				"protocol": "vless",
				"settings": {
					"vnext": [{
						"address": "198.51.100.10",
						"port": 443,
						"users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}]
					}]
				}
			}
		]
	}`)
	resFB, err := p.Patch(onlyLocalhost, PatchOptions{
		Mode:         enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		BootstrapDNS: "8.8.4.4",
		Ipv6Policy:   enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
		FixedPorts:   opts.FixedPorts,
		ProbeAuth:    opts.ProbeAuth,
	})
	if err != nil {
		t.Fatalf("Patch(onlyLocalhost) failed: %v", err)
	}
	if resFB.RequireSystemDNSFallback {
		t.Fatalf("expected RequireSystemDNSFallback=false")
	}
	gotFB := extractStringOrSlice(resFB.Config["dns"].(map[string]any)["servers"])
	if !reflect.DeepEqual(gotFB, []string{"8.8.4.4"}) {
		t.Fatalf("expected fallback to [8.8.4.4], got %v", gotFB)
	}
}

func TestNormalizeBootstrapDNSForPolicyAndSanitizeDoHDoT(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		policy enginev1.Ipv6Policy
		want   string
	}{
		{"empty", "", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, defaultBootstrapDNS},
		{"ipv4", "9.9.9.9", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, "9.9.9.9"},
		{"ipv6_blocked", "2606:4700:4700::1111", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, defaultBootstrapDNS},
		{"ipv6_direct", "2606:4700:4700::1111", enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, "2606:4700:4700::1111"},
		{"https_ipv4", "https://1.1.1.1/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, "https://1.1.1.1/dns-query"},
		{"tls_ipv4", "tls://8.8.8.8", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, "tls://8.8.8.8"},
		{"https_ipv6_blocked", "https://[2606:4700:4700::1111]/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, defaultBootstrapDNS},
		{"https_ipv6_tun", "https://[2606:4700:4700::1111]/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN, "https://[2606:4700:4700::1111]/dns-query"},
		{"tls_ipv6_blocked", "tls://[2001:4860:4860::8888]:853", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, defaultBootstrapDNS},
		{"tls_ipv6_direct", "tls://[2001:4860:4860::8888]:853", enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, "tls://[2001:4860:4860::8888]:853"},
		{"https_domain", "https://dns.google/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, "https://dns.google/dns-query"},
		{"tls_domain", "TLS://dns.quad9.net", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, "tls://dns.quad9.net"},
		{"https_localhost", "https://localhost/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, defaultBootstrapDNS},
		{"https_loopback", "https://127.0.0.1/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, defaultBootstrapDNS},
		{"https_local_rejected", "https+local://1.1.1.1/dns-query", enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, defaultBootstrapDNS},
		{"invalid_string", "not-a-dns", enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, defaultBootstrapDNS},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeBootstrapDNSForPolicy(tc.input, tc.policy); got != tc.want {
				t.Fatalf("normalizeBootstrapDNSForPolicy(%q, %v) = %q, want %q", tc.input, tc.policy, got, tc.want)
			}
		})
	}

	// Verify Patch preserves https:// and tls:// BootstrapDNS in dns.servers, adds safe
	// bootstrap resolution when domain-based, stays idempotent, and passes xray.exe run -test.
	p := New(libxray.NewFakeAdapter())
	noDNSCfg := []byte(`{
		"outbounds": [{
			"tag": "proxy-1",
			"protocol": "vless",
			"settings": {
				"vnext": [{
					"address": "198.51.100.10",
					"port": 443,
					"users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}]
				}]
			},
			"streamSettings": {"network": "tcp", "security": "tls"}
		}]
	}`)
	fixed := &AllocatedPorts{ProbePort: 44211, MetricsPort: 44212, APIPort: 44213}
	auth := &ProbeAuth{Username: "u", Password: "p"}

	for _, tc := range []struct {
		name         string
		bootstrapDNS string
		policy       enginev1.Ipv6Policy
		wantServers  []any
	}{
		{
			name:         "https_ip_bootstrap",
			bootstrapDNS: "https://1.1.1.1/dns-query",
			policy:       enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			wantServers:  []any{"https://1.1.1.1/dns-query"},
		},
		{
			name:         "tls_ip_bootstrap",
			bootstrapDNS: "tls://8.8.8.8",
			policy:       enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			wantServers:  []any{"tls://8.8.8.8"},
		},
		{
			name:         "https_domain_bootstrap_gets_ip_bootstrapper",
			bootstrapDNS: "https://dns.google/dns-query",
			policy:       enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			wantServers: []any{
				"https://dns.google/dns-query",
				map[string]any{"address": defaultBootstrapDNS, "domains": []any{"full:dns.google"}},
			},
		},
		{
			name:         "tls_domain_bootstrap_gets_ip_bootstrapper",
			bootstrapDNS: "tls://dns.quad9.net",
			policy:       enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			wantServers: []any{
				"tls://dns.quad9.net",
				map[string]any{"address": defaultBootstrapDNS, "domains": []any{"full:dns.quad9.net"}},
			},
		},
		{
			name:         "https_ipv6_bootstrap_blocked_under_block_policy",
			bootstrapDNS: "https://[2606:4700:4700::1111]/dns-query",
			policy:       enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			wantServers:  []any{defaultBootstrapDNS},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := PatchOptions{
				Mode:         enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				BootstrapDNS: tc.bootstrapDNS,
				Ipv6Policy:   tc.policy,
				FixedPorts:   fixed,
				ProbeAuth:    auth,
			}
			res1, err := p.Patch(noDNSCfg, opts)
			if err != nil {
				t.Fatalf("Patch failed: %v", err)
			}
			if err := ValidateFullConfig(res1.Config); err != nil {
				t.Fatalf("ValidateFullConfig failed: %v", err)
			}
			gotServers := res1.Config["dns"].(map[string]any)["servers"].([]any)
			if !reflect.DeepEqual(gotServers, tc.wantServers) {
				t.Fatalf("dns.servers = %#v, want %#v", gotServers, tc.wantServers)
			}

			res2, err := p.Patch(res1.ConfigJSON, opts)
			if err != nil {
				t.Fatalf("re-Patch failed: %v", err)
			}
			if string(res1.ConfigJSON) != string(res2.ConfigJSON) {
				t.Fatalf("bootstrap DNS patch is not idempotent:\n1: %s\n2: %s", res1.ConfigJSON, res2.ConfigJSON)
			}

			verifyWithRealXray(t, tc.name+".json", res1.ConfigJSON)
		})
	}
}

func verifyWithRealXray(t *testing.T, filename string, cfgJSON []byte) {
	t.Helper()
	if runtime.GOOS != "windows" {
		return
	}
	for _, rel := range []string{
		filepath.Join("..", "..", "bin", "xray.exe"),
		filepath.Join("..", "..", "build", "installer", "dist", "staging", "bin", "xray.exe"),
	} {
		xrayPath := filepath.Clean(rel)
		if _, err := os.Stat(xrayPath); err == nil {
			cfgPath := filepath.Join(t.TempDir(), filename)
			if writeErr := os.WriteFile(cfgPath, cfgJSON, 0o600); writeErr != nil {
				t.Fatalf("write config for xray -test: %v", writeErr)
			}
			cmd := exec.Command(xrayPath, "run", "-test", "-config", cfgPath)
			if out, runErr := cmd.CombinedOutput(); runErr != nil {
				t.Fatalf("%s run -test rejected patched config: %v\noutput:\n%s\nconfig:\n%s",
					xrayPath, runErr, string(out), string(cfgJSON))
			}
			return
		}
	}
}
