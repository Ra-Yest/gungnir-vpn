package patcher

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"testing/quick"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func ipv6TestProviderConfig(servers []any) []byte {
	cfg := map[string]any{
		"dns": map[string]any{
			"queryStrategy": "UseIP",
			"servers":       servers,
		},
		"outbounds": []any{
			map[string]any{
				"tag":      "proxy-1",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.10",
							"port":    443,
							"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"}},
						},
					},
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "tls",
				},
			},
			map[string]any{
				"tag":      "direct",
				"protocol": "freedom",
				"settings": map[string]any{
					"domainStrategy": "UseIP",
				},
			},
		},
		"routing": map[string]any{
			"rules": []any{
				map[string]any{
					"type":        "field",
					"domain":      []any{"domain:provider-direct.example"},
					"outboundTag": "direct",
				},
			},
		},
	}
	b, _ := json.Marshal(cfg)
	return b
}

func TestPatchIpv6PoliciesBlockDirectAndRouteViaTun(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	p := New(fake)
	fixed := &AllocatedPorts{ProbePort: 42011, MetricsPort: 42012, APIPort: 42013}
	auth := &ProbeAuth{Username: "u", Password: "p"}

	rawMixed := ipv6TestProviderConfig([]any{
		"2606:4700:4700::1111",
		"https://[2001:4860:4860::8888]/dns-query",
		map[string]any{"address": "2001:4860:4860::8844"},
		"1.1.1.1",
		"8.8.8.8",
	})

	t.Run("block_default_and_explicit", func(t *testing.T) {
		for _, pol := range []enginev1.Ipv6Policy{
			enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED,
			enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
		} {
			res, err := p.Patch(rawMixed, PatchOptions{
				Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				Ipv6Policy: pol,
				FixedPorts: fixed,
				ProbeAuth:  auth,
			})
			if err != nil {
				t.Fatalf("Patch(%v) failed: %v", pol, err)
			}
			if err := ValidateFullConfig(res.Config); err != nil {
				t.Fatalf("ValidateFullConfig(%v) failed: %v", pol, err)
			}
			if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
				t.Fatalf("TestXray(%v) failed: %v", pol, err)
			}

			obs := res.Config["outbounds"].([]any)
			firstOb := obs[0].(map[string]any)
			if firstOb["protocol"] == "blackhole" || firstOb["protocol"] == "freedom" {
				t.Fatalf("first outbound must stay proxy, got %v", firstOb["protocol"])
			}
			if firstOb["streamSettings"].(map[string]any)["sockopt"].(map[string]any)["domainStrategy"] != "UseIPv4" {
				t.Fatalf("proxy sockopt.domainStrategy != UseIPv4: %#v", firstOb)
			}
			freedomOb := obs[1].(map[string]any)
			if freedomOb["settings"].(map[string]any)["domainStrategy"] != "UseIPv4" {
				t.Fatalf("freedom settings.domainStrategy != UseIPv4: %#v", freedomOb)
			}
			if freedomOb["streamSettings"].(map[string]any)["sockopt"].(map[string]any)["domainStrategy"] != "UseIPv4" {
				t.Fatalf("freedom sockopt.domainStrategy != UseIPv4: %#v", freedomOb)
			}

			lastOb := obs[len(obs)-1].(map[string]any)
			if lastOb["protocol"] != "blackhole" {
				t.Fatalf("expected blackhole appended at end of outbounds, got %#v", obs)
			}
			blockTag := lastOb["tag"].(string)

			rules := res.Config["routing"].(map[string]any)["rules"].([]any)
			if !isAPIGuardRule(rules[0].(map[string]any)) {
				t.Fatalf("routing.rules[0] is not API Guard: %#v", rules[0])
			}
			ipv6RuleIdx := -1
			tunDNSIdx := -1
			for i, item := range rules {
				r := item.(map[string]any)
				if isIPv6BlockRule(r, blockTag) {
					ipv6RuleIdx = i
				}
				if isTunDNSRule(r, DefaultDNSOutTag) {
					tunDNSIdx = i
				}
			}
			if ipv6RuleIdx <= 0 || tunDNSIdx <= 0 {
				t.Fatalf("expected ipv6 block rule (>0) and tun dns rule (>0), got ipv6=%d tunDNS=%d", ipv6RuleIdx, tunDNSIdx)
			}

			dnsMap := res.Config["dns"].(map[string]any)
			if dnsMap["queryStrategy"] != "UseIPv4" {
				t.Fatalf("dns.queryStrategy = %v, want UseIPv4", dnsMap["queryStrategy"])
			}
			gotServers := extractStringOrSlice(dnsMap["servers"])
			if !reflect.DeepEqual(gotServers, []string{"1.1.1.1", "8.8.8.8"}) {
				t.Fatalf("expected IPv6 DNS servers stripped, got %v", gotServers)
			}

			tunSettings := res.Config["inbounds"].([]any)[0].(map[string]any)["settings"].(map[string]any)
			if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemRoutingTable"]), []string{"0.0.0.0/0"}) {
				t.Fatalf("unexpected BLOCK autoSystemRoutingTable: %v", tunSettings["autoSystemRoutingTable"])
			}
			if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemWfpBlockLeak"]), []string{"dns", "misconfigtun"}) {
				t.Fatalf("unexpected BLOCK autoSystemWfpBlockLeak: %v", tunSettings["autoSystemWfpBlockLeak"])
			}

			// Idempotency: patch(patch(x)) == patch(x).
			res2, err := p.Patch(res.ConfigJSON, PatchOptions{
				Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				Ipv6Policy: pol,
				FixedPorts: fixed,
				ProbeAuth:  auth,
			})
			if err != nil {
				t.Fatalf("re-Patch(%v) failed: %v", pol, err)
			}
			if string(res.ConfigJSON) != string(res2.ConfigJSON) {
				t.Fatalf("BLOCK patch is not idempotent:\n1: %s\n2: %s", res.ConfigJSON, res2.ConfigJSON)
			}
		}
	})

	t.Run("block_ipv6_only_dns_falls_back_to_ipv4", func(t *testing.T) {
		rawV6DNS := ipv6TestProviderConfig([]any{
			"2606:4700:4700::1111",
			"[2001:4860:4860::8888]:53",
			"https://[2606:4700:4700::1001]/dns-query",
		})
		res, err := p.Patch(rawV6DNS, PatchOptions{
			Mode:         enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy:   enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
			BootstrapDNS: "2001:4860:4860::8888", // IPv6 bootstrap must also fall back to IPv4 under BLOCK
			FixedPorts:   fixed,
			ProbeAuth:    auth,
		})
		if err != nil {
			t.Fatalf("Patch failed: %v", err)
		}
		if res.RequireSystemDNSFallback {
			t.Fatalf("expected RequireSystemDNSFallback=false when IPv6-only servers fall back to IPv4")
		}
		gotServers := extractStringOrSlice(res.Config["dns"].(map[string]any)["servers"])
		if !reflect.DeepEqual(gotServers, []string{defaultBootstrapDNS}) {
			t.Fatalf("expected IPv4 fallback %q, got %v", defaultBootstrapDNS, gotServers)
		}
	})

	t.Run("direct_policy", func(t *testing.T) {
		res, err := p.Patch(rawMixed, PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy: enginev1.Ipv6Policy_IPV6_POLICY_DIRECT,
			FixedPorts: fixed,
			ProbeAuth:  auth,
		})
		if err != nil {
			t.Fatalf("Patch(DIRECT) failed: %v", err)
		}
		if err := ValidateFullConfig(res.Config); err != nil {
			t.Fatalf("ValidateFullConfig(DIRECT) failed: %v", err)
		}
		if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
			t.Fatalf("TestXray(DIRECT) failed: %v", err)
		}

		obs := res.Config["outbounds"].([]any)
		if obs[0].(map[string]any)["streamSettings"].(map[string]any)["sockopt"].(map[string]any)["domainStrategy"] != "UseIP" {
			t.Fatalf("DIRECT proxy sockopt.domainStrategy != UseIP")
		}
		if obs[1].(map[string]any)["settings"].(map[string]any)["domainStrategy"] != "UseIP" {
			t.Fatalf("DIRECT freedom settings.domainStrategy != UseIP")
		}
		for _, item := range res.Config["routing"].(map[string]any)["rules"].([]any) {
			r := item.(map[string]any)
			if ips := extractStringOrSlice(r["ip"]); len(ips) == 1 && ips[0] == "::/0" {
				t.Fatalf("DIRECT policy must not emit ::/0 block rule: %#v", r)
			}
		}

		dnsMap := res.Config["dns"].(map[string]any)
		if dnsMap["queryStrategy"] != "UseIP" {
			t.Fatalf("DIRECT dns.queryStrategy = %v, want UseIP", dnsMap["queryStrategy"])
		}
		if len(dnsMap["servers"].([]any)) != 5 {
			t.Fatalf("DIRECT policy must preserve IPv6 DNS servers, got %#v", dnsMap["servers"])
		}

		tunSettings := res.Config["inbounds"].([]any)[0].(map[string]any)["settings"].(map[string]any)
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemWfpBlockLeak"]), []string{"dns"}) {
			t.Fatalf("DIRECT autoSystemWfpBlockLeak = %v, want [dns]", tunSettings["autoSystemWfpBlockLeak"])
		}
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemRoutingTable"]), []string{"0.0.0.0/0"}) {
			t.Fatalf("DIRECT autoSystemRoutingTable = %v, want [0.0.0.0/0]", tunSettings["autoSystemRoutingTable"])
		}

		res2, err := p.Patch(res.ConfigJSON, PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy: enginev1.Ipv6Policy_IPV6_POLICY_DIRECT,
			FixedPorts: fixed,
			ProbeAuth:  auth,
		})
		if err != nil {
			t.Fatalf("re-Patch(DIRECT) failed: %v", err)
		}
		if string(res.ConfigJSON) != string(res2.ConfigJSON) {
			t.Fatalf("DIRECT patch is not idempotent")
		}
	})

	t.Run("route_via_tun_policy", func(t *testing.T) {
		res, err := p.Patch(rawMixed, PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy: enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN,
			FixedPorts: fixed,
			ProbeAuth:  auth,
		})
		if err != nil {
			t.Fatalf("Patch(ROUTE_VIA_TUN) failed: %v", err)
		}
		if err := ValidateFullConfig(res.Config); err != nil {
			t.Fatalf("ValidateFullConfig(ROUTE_VIA_TUN) failed: %v", err)
		}
		if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
			t.Fatalf("TestXray(ROUTE_VIA_TUN) failed: %v", err)
		}

		obs := res.Config["outbounds"].([]any)
		if obs[0].(map[string]any)["streamSettings"].(map[string]any)["sockopt"].(map[string]any)["domainStrategy"] != "UseIP" {
			t.Fatalf("ROUTE_VIA_TUN proxy sockopt.domainStrategy != UseIP")
		}
		if obs[1].(map[string]any)["settings"].(map[string]any)["domainStrategy"] != "UseIP" {
			t.Fatalf("ROUTE_VIA_TUN freedom settings.domainStrategy != UseIP")
		}
		for _, item := range res.Config["routing"].(map[string]any)["rules"].([]any) {
			r := item.(map[string]any)
			if ips := extractStringOrSlice(r["ip"]); len(ips) == 1 && ips[0] == "::/0" {
				t.Fatalf("ROUTE_VIA_TUN policy must not emit ::/0 block rule: %#v", r)
			}
		}

		dnsMap := res.Config["dns"].(map[string]any)
		if dnsMap["queryStrategy"] != "UseIP" {
			t.Fatalf("ROUTE_VIA_TUN dns.queryStrategy = %v, want UseIP", dnsMap["queryStrategy"])
		}
		if len(dnsMap["servers"].([]any)) != 5 {
			t.Fatalf("ROUTE_VIA_TUN policy must preserve IPv6 DNS servers, got %#v", dnsMap["servers"])
		}

		tunSettings := res.Config["inbounds"].([]any)[0].(map[string]any)["settings"].(map[string]any)
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["gateway"]), []string{DefaultTunGateway, DefaultTunGatewayV6}) {
			t.Fatalf("ROUTE_VIA_TUN gateway = %v", tunSettings["gateway"])
		}
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["dns"]), []string{DefaultTunDNS, DefaultTunDNSV6}) {
			t.Fatalf("ROUTE_VIA_TUN dns = %v", tunSettings["dns"])
		}
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemRoutingTable"]), []string{"0.0.0.0/0", "::/0"}) {
			t.Fatalf("ROUTE_VIA_TUN autoSystemRoutingTable = %v", tunSettings["autoSystemRoutingTable"])
		}
		if !reflect.DeepEqual(extractStringOrSlice(tunSettings["autoSystemWfpBlockLeak"]), []string{"dns", "misconfigtun"}) {
			t.Fatalf("ROUTE_VIA_TUN autoSystemWfpBlockLeak = %v", tunSettings["autoSystemWfpBlockLeak"])
		}

		if runtime.GOOS == "windows" {
			xrayPath := filepath.Clean(filepath.Join("..", "..", "bin", "xray.exe"))
			if _, statErr := os.Stat(xrayPath); statErr == nil {
				cfgPath := filepath.Join(t.TempDir(), "route-via-tun.json")
				if writeErr := os.WriteFile(cfgPath, res.ConfigJSON, 0o600); writeErr != nil {
					t.Fatalf("write config: %v", writeErr)
				}
				cmd := exec.Command(xrayPath, "run", "-test", "-config", cfgPath)
				if out, runErr := cmd.CombinedOutput(); runErr != nil {
					t.Fatalf("xray.exe run -test rejected ROUTE_VIA_TUN config: %v\n%s", runErr, string(out))
				}
			}
		}

		res2, err := p.Patch(res.ConfigJSON, PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy: enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN,
			FixedPorts: fixed,
			ProbeAuth:  auth,
		})
		if err != nil {
			t.Fatalf("re-Patch(ROUTE_VIA_TUN) failed: %v", err)
		}
		if string(res.ConfigJSON) != string(res2.ConfigJSON) {
			t.Fatalf("ROUTE_VIA_TUN patch is not idempotent")
		}
	})
}

func TestPropertyIpv6PolicyIdempotencyAndInvariants(t *testing.T) {
	p := New(libxray.NewFakeAdapter())
	policies := []enginev1.Ipv6Policy{
		enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
		enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN,
		enginev1.Ipv6Policy_IPV6_POLICY_DIRECT,
	}

	prop := func(policyIdx uint8, hasFreedom bool, hasBlackhole bool, ipv6OnlyDNS bool) bool {
		pol := policies[int(policyIdx)%len(policies)]
		outbounds := []any{
			map[string]any{
				"tag":      "proxy-a",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.1",
							"port":    443,
							"users":   []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111"}},
						},
					},
				},
			},
		}
		if hasFreedom {
			outbounds = append(outbounds, map[string]any{"tag": "direct", "protocol": "freedom"})
		}
		if hasBlackhole {
			outbounds = append(outbounds, map[string]any{"tag": "block", "protocol": "blackhole"})
		}
		servers := []any{"2606:4700:4700::1111"}
		if !ipv6OnlyDNS {
			servers = append(servers, "1.1.1.1")
		}
		raw, err := json.Marshal(map[string]any{
			"outbounds": outbounds,
			"dns":       map[string]any{"servers": servers},
		})
		if err != nil {
			return false
		}

		fixed := &AllocatedPorts{ProbePort: 43011, MetricsPort: 43012, APIPort: 43013}
		auth := &ProbeAuth{Username: "u", Password: "p"}
		opts := PatchOptions{
			Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Ipv6Policy: pol,
			FixedPorts: fixed,
			ProbeAuth:  auth,
		}
		res1, err := p.Patch(raw, opts)
		if err != nil {
			return false
		}
		if err := ValidateFullConfig(res1.Config); err != nil {
			return false
		}
		res2, err := p.Patch(res1.ConfigJSON, opts)
		if err != nil {
			return false
		}
		if string(res1.ConfigJSON) != string(res2.ConfigJSON) {
			return false
		}
		gotObs := res1.Config["outbounds"].([]any)
		if gotObs[0].(map[string]any)["tag"] != "proxy-a" {
			return false
		}
		rules := res1.Config["routing"].(map[string]any)["rules"].([]any)
		return len(rules) > 0 && isAPIGuardRule(rules[0].(map[string]any))
	}

	if err := quick.Check(prop, &quick.Config{MaxCount: 60}); err != nil {
		t.Fatalf("IPv6 policy property test failed: %v", err)
	}
}
