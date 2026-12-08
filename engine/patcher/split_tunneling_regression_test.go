package patcher

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestTunDNSAboveUserAndProcessRules(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	p := New(fake)
	raw := sampleProviderConfigJSON()

	for _, tc := range []struct {
		name   string
		policy enginev1.Ipv6Policy
		wantAt int
	}{
		{name: "ipv6_block", policy: enginev1.Ipv6Policy_IPV6_POLICY_BLOCK, wantAt: 2},
		{name: "ipv6_direct", policy: enginev1.Ipv6Policy_IPV6_POLICY_DIRECT, wantAt: 1},
		{name: "ipv6_route_via_tun", policy: enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN, wantAt: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := p.Patch(raw, PatchOptions{
				Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				Ipv6Policy: tc.policy,
				Rules: &enginev1.RulesConfig{
					AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
					AppRules:  []string{"chrome.exe"},
					DomainRules: []*enginev1.DomainRule{
						{Pattern: "domain:direct.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
					},
				},
			})
			if err != nil {
				t.Fatalf("Patch failed: %v", err)
			}
			rules := res.Config["routing"].(map[string]any)["rules"].([]any)
			if !isAPIGuardRule(rules[0].(map[string]any)) {
				t.Fatalf("rules[0] is not API Guard: %#v", rules[0])
			}
			if !isTunDNSRule(rules[tc.wantAt].(map[string]any), DefaultDNSOutTag) {
				t.Fatalf("expected tun:53 -> dns-out at rules[%d], got %#v", tc.wantAt, rules[tc.wantAt])
			}
			if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
				t.Fatalf("TestXray rejected trimmed config: %v", err)
			}
		})
	}
}

func TestOnlySelectedOrderWithDirectRuHybridAndMissingPrimaryTarget(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	p := New(fake)
	raw := sampleProviderConfigJSON()

	t.Run("hybrid_and_direct_ru_above_process_and_catch_all", func(t *testing.T) {
		res, err := p.Patch(raw, PatchOptions{
			Mode:          enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			HybridDomains: []string{"youtube.com"},
			HybridIPs:     []string{"192.0.2.0/24"},
			Rules: &enginev1.RulesConfig{
				DirectRuPresetEnabled: true,
				AppPolicy:             enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED,
				AppRules:              []string{`C:\Program Files\Google\Chrome\Application\chrome.exe`},
				DomainRules: []*enginev1.DomainRule{
					{Pattern: "domain:force-vpn.ru", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
				},
			},
		})
		if err != nil {
			t.Fatalf("Patch failed: %v", err)
		}

		rules := res.Config["routing"].(map[string]any)["rules"].([]any)
		var idxTunDNS, idxUserProxy, idxHybridDom, idxHybridIP, idxDirectRu, idxProc, idxCatchAll int = -1, -1, -1, -1, -1, -1, -1
		for i, item := range rules {
			r := item.(map[string]any)
			doms := extractStringOrSlice(r["domain"])
			ips := extractStringOrSlice(r["ip"])
			procs := extractStringOrSlice(r["process"])
			switch {
			case isTunDNSRule(r, DefaultDNSOutTag):
				idxTunDNS = i
			case len(doms) == 1 && doms[0] == "domain:force-vpn.ru":
				idxUserProxy = i
			case len(doms) == 1 && doms[0] == "domain:youtube.com":
				idxHybridDom = i
			case len(ips) == 1 && ips[0] == "192.0.2.0/24":
				idxHybridIP = i
			case len(doms) == 3 && doms[0] == "domain:ru":
				idxDirectRu = i
			case len(procs) == 1 && procs[0] == "C:/Program Files/Google/Chrome/Application/chrome.exe":
				idxProc = i
			case r["outboundTag"] == DefaultDirectTag && hasStringInSlice(r["inboundTag"], DefaultTunTag) && r["port"] == nil:
				idxCatchAll = i
			}
		}

		if !(0 < idxTunDNS && idxTunDNS < idxUserProxy && idxUserProxy < idxHybridDom &&
			idxHybridDom < idxHybridIP && idxHybridIP < idxDirectRu && idxDirectRu < idxProc && idxProc < idxCatchAll) {
			t.Fatalf("ONLY_SELECTED priority violated: tunDNS=%d userProxy=%d hybridDom=%d hybridIP=%d directRu=%d proc=%d catchAll=%d",
				idxTunDNS, idxUserProxy, idxHybridDom, idxHybridIP, idxDirectRu, idxProc, idxCatchAll)
		}

		// Idempotency check.
		res2, err := p.Patch(res.ConfigJSON, PatchOptions{
			Mode:          enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			HybridDomains: []string{"youtube.com"},
			HybridIPs:     []string{"192.0.2.0/24"},
			FixedPorts:    &res.Ports,
			ProbeAuth:     &res.ProbeAuth,
			Rules: &enginev1.RulesConfig{
				DirectRuPresetEnabled: true,
				AppPolicy:             enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED,
				AppRules:              []string{`C:\Program Files\Google\Chrome\Application\chrome.exe`},
				DomainRules: []*enginev1.DomainRule{
					{Pattern: "domain:force-vpn.ru", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
				},
			},
		})
		if err != nil {
			t.Fatalf("re-Patch failed: %v", err)
		}
		if string(res.ConfigJSON) != string(res2.ConfigJSON) {
			t.Fatal("ONLY_SELECTED patch is not idempotent")
		}
	})

	t.Run("empty_primary_target_skips_catch_all_direct", func(t *testing.T) {
		noTagCfg := map[string]any{
			"outbounds": []any{
				map[string]any{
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
		noTagRaw, _ := json.Marshal(noTagCfg)
		res, err := p.Patch(noTagRaw, PatchOptions{
			Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Rules: &enginev1.RulesConfig{
				AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED,
				AppRules:  []string{"chrome.exe"},
			},
		})
		if err != nil {
			t.Fatalf("Patch with empty primaryTarget failed: %v", err)
		}
		for _, item := range res.Config["routing"].(map[string]any)["rules"].([]any) {
			r := item.(map[string]any)
			if _, hasProc := r["process"]; hasProc {
				t.Fatalf("unexpected process rule when primaryTarget is empty: %#v", r)
			}
			if r["outboundTag"] == DefaultDirectTag && hasStringInSlice(r["inboundTag"], DefaultTunTag) && r["port"] == nil {
				t.Fatalf("unexpected catch-all tun -> direct bypass when primaryTarget is empty: %#v", r)
			}
		}
	})
}

func TestUserRulesSplitIPCIDRFromDomainsAndNormalizeProcessPaths(t *testing.T) {
	p := New(libxray.NewFakeAdapter())
	raw := sampleProviderConfigJSON()

	res, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			Mode:      enginev1.RulesMode_RULES_MODE_ONLY_USER,
			AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
			AppRules: []string{
				`C:\Program Files\Steam\steam.exe`,
				`C:\Program Files\Steam\STEAM.EXE`,
				`C:\Games\Launcher`,
				`C:\Games\AlreadySlash\`,
				`D:/Custom/Tools`,
				`discord.exe`,
			},
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:direct.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
				{Pattern: "10.20.0.0/16", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
				{Pattern: "1.1.1.1", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
				{Pattern: "domain:vpn.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
				{Pattern: "2001:db8::/32", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
				{Pattern: "full:ads.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
			},
		},
	})
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}

	rules := res.Config["routing"].(map[string]any)["rules"].([]any)
	var gotDirectDom, gotDirectIP, gotProxyDom, gotProxyIP, gotBlockDom, gotBlockIP, gotProcs []string
	for _, item := range rules {
		r := item.(map[string]any)
		if _, hasDom := r["domain"]; hasDom {
			if _, hasIP := r["ip"]; hasIP {
				t.Fatalf("user rule must never combine domain and ip in one rule: %#v", r)
			}
		}
		if procs := extractStringOrSlice(r["process"]); len(procs) > 0 {
			gotProcs = procs
		}
		doms := extractStringOrSlice(r["domain"])
		ips := extractStringOrSlice(r["ip"])
		switch {
		case r["outboundTag"] == DefaultDirectTag:
			if len(doms) > 0 {
				gotDirectDom = append(gotDirectDom, doms...)
			}
			if len(ips) > 0 {
				gotDirectIP = append(gotDirectIP, ips...)
			}
		case r["balancerTag"] == "auto-pool":
			if len(doms) > 0 {
				gotProxyDom = append(gotProxyDom, doms...)
			}
			if len(ips) > 0 {
				gotProxyIP = append(gotProxyIP, ips...)
			}
		case r["outboundTag"] == DefaultBlockTag:
			if len(doms) > 0 {
				gotBlockDom = append(gotBlockDom, doms...)
			}
			if len(ips) > 0 && !(len(ips) == 1 && ips[0] == "::/0") {
				gotBlockIP = append(gotBlockIP, ips...)
			}
		}
	}

	if !reflect.DeepEqual(gotDirectDom, []string{"domain:direct.example"}) || !reflect.DeepEqual(gotDirectIP, []string{"10.20.0.0/16"}) {
		t.Fatalf("direct split mismatch: dom=%v ip=%v", gotDirectDom, gotDirectIP)
	}
	if !reflect.DeepEqual(gotProxyDom, []string{"domain:vpn.example"}) || !reflect.DeepEqual(gotProxyIP, []string{"1.1.1.1"}) {
		t.Fatalf("proxy split mismatch: dom=%v ip=%v", gotProxyDom, gotProxyIP)
	}
	if !reflect.DeepEqual(gotBlockDom, []string{"full:ads.example"}) || !reflect.DeepEqual(gotBlockIP, []string{"2001:db8::/32"}) {
		t.Fatalf("block split mismatch: dom=%v ip=%v", gotBlockDom, gotBlockIP)
	}

	wantProcs := []string{
		"C:/Program Files/Steam/steam.exe",
		"C:/Program Files/Steam/STEAM.EXE",
		"C:/Games/Launcher/",
		"C:/Games/AlreadySlash/",
		"D:/Custom/Tools/",
		"discord.exe",
	}
	if !reflect.DeepEqual(gotProcs, wantProcs) {
		t.Fatalf("normalized process rules = %v, want %v", gotProcs, wantProcs)
	}
}
