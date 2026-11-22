package patcher

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestApplyRouting_InitializesMissingRoutingAndPlacesRule0First(t *testing.T) {
	// Fixture 03 has no routing section at all.
	cfg := loadFixtureObject(t, "03-single-grpc-dialerproxy.json", 0)
	if _, hasRouting := cfg["routing"]; hasRouting {
		t.Fatal("expected fixture 03 to have no routing section initially")
	}

	ports := AllocatedPorts{Probe: 21101, Metrics: 21102, API: 21103}
	creds := ProbeCredentials{Username: "u-r0", Password: "p-r0"}
	opts := Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{
			Mode:             rpc.OperationModeVPN,
			PerAppMode:       rpc.PerAppProxyModeBypass,
			PerAppList:       []string{"discord.exe"},
			AllowLAN:         true,
			RUServicesDirect: true,
			IPv6Policy:       rpc.Ipv6PolicyBlock,
			UseProviderRules: true,
		},
	}

	tags, err := ApplyEnvironment(cfg, opts, ports, creds)
	if err != nil {
		t.Fatalf("ApplyEnvironment failed: %v", err)
	}
	if err := ApplyRouting(cfg, opts, tags); err != nil {
		t.Fatalf("ApplyRouting failed: %v", err)
	}

	routing := asMap(cfg["routing"])
	if routing == nil {
		t.Fatal("expected routing object to be initialized")
	}
	if routing["domainStrategy"] != "AsIs" {
		t.Fatalf("expected default domainStrategy=AsIs, got %v", routing["domainStrategy"])
	}

	rules := asSlice(routing["rules"])
	if len(rules) < 3 {
		t.Fatalf("expected at least 3 rules, got %d", len(rules))
	}

	// Rule 0 must be at index 0 and have no process field.
	rule0 := asMap(rules[0])
	if !isStrictAPIGuardRule(rule0, APITag) {
		t.Fatalf("expected routing.rules[0] to be strict API Guard, got %+v", rule0)
	}
	if _, hasProcess := rule0["process"]; hasProcess {
		t.Fatalf("Rule 0 must not contain process field: %+v", rule0)
	}

	// Rule 10 TUN DNS port-53 redirect must precede user/process rules.
	rule1 := asMap(rules[1])
	if rule1["outboundTag"] != tags.DNS || rule1["port"] != "53" || !isSingleStringSlice(asSlice(rule1["inboundTag"]), TunInboundTag) {
		t.Fatalf("expected rules[1] to be TUN port-53 DNS redirect, got %+v", rule1)
	}

	// Process rule must appear strictly after Rule 0.
	foundProcess := false
	for i := 1; i < len(rules); i++ {
		if len(asSlice(asMap(rules[i])["process"])) > 0 {
			foundProcess = true
			break
		}
	}
	if !foundProcess {
		t.Fatalf("expected Windows process rule after Rule 0, got %+v", rules)
	}

	if err := ValidatePatched(cfg); err != nil {
		t.Fatalf("ValidatePatched failed: %v", err)
	}
}

func TestApplyRouting_PerAppModeOnScopedToUserInboundNeverHijacksProbe(t *testing.T) {
	cases := []struct {
		name            string
		systemProxyOnly bool
		wantInbound     string
	}{
		{
			name:            "TUN mode scopes perAppCatchAll to tun-in",
			systemProxyOnly: false,
			wantInbound:     TunInboundTag,
		},
		{
			name:            "SystemProxyOnly mode scopes perAppCatchAll to system-proxy-in",
			systemProxyOnly: true,
			wantInbound:     SystemProxyInboundTag,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadFixtureObject(t, "01-pool-balancer.json", 0)
			ports := AllocatedPorts{Probe: 21201, Metrics: 21202, API: 21203, SystemProxy: 21204}
			creds := ProbeCredentials{Username: "u-pa", Password: "p-pa"}
			opts := Options{
				Platform: PlatformWindows,
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeVPN,
					SystemProxyOnly:  tc.systemProxyOnly,
					PerAppMode:       rpc.PerAppProxyModeOn,
					PerAppList:       []string{`C:\Games\Steam\`, "firefox.exe"},
					UseProviderRules: true,
				},
			}

			tags, err := ApplyEnvironment(cfg, opts, ports, creds)
			if err != nil {
				t.Fatalf("ApplyEnvironment failed: %v", err)
			}
			if err := ApplyRouting(cfg, opts, tags); err != nil {
				t.Fatalf("ApplyRouting failed: %v", err)
			}

			rules := asSlice(asMap(cfg["routing"])["rules"])
			var processRule, catchAllRule map[string]any
			for _, item := range rules {
				r := asMap(item)
				if len(asSlice(r["process"])) > 0 {
					processRule = r
					continue
				}
				if hasExactKeys(r, "type", "inboundTag", "outboundTag") && r["outboundTag"] == tags.Direct {
					catchAllRule = r
				}
			}

			if processRule == nil {
				t.Fatal("expected process rule for PerAppProxyModeOn")
			}
			if !isSingleStringSlice(asSlice(processRule["inboundTag"]), tc.wantInbound) {
				t.Fatalf("process rule must be scoped to %q, got %+v", tc.wantInbound, processRule)
			}
			// Fixture 01 has balancer auto-pool.
			if processRule["balancerTag"] != "auto-pool" {
				t.Fatalf("expected process rule to target balancer auto-pool, got %+v", processRule)
			}

			if catchAllRule == nil {
				t.Fatal("expected perAppCatchAll rule for PerAppProxyModeOn")
			}
			inTags := asSlice(catchAllRule["inboundTag"])
			if !isSingleStringSlice(inTags, tc.wantInbound) {
				t.Fatalf("perAppCatchAll must be strictly scoped to %q, got %+v", tc.wantInbound, catchAllRule)
			}
			for _, item := range rules {
				r := asMap(item)
				for _, tag := range asSlice(r["inboundTag"]) {
					if asString(tag) == ProbeInboundTag {
						t.Fatalf("probe-in must never be matched/hijacked in routing rules, found %+v", r)
					}
				}
			}

			if err := ValidatePatched(cfg); err != nil {
				t.Fatalf("ValidatePatched failed: %v", err)
			}
		})
	}
}

func TestApplyRouting_RejectsUnsafePerAppListEntries(t *testing.T) {
	unsafeEntries := []string{
		"",
		"   ",
		"../evil.exe",
		`C:\Games\..\Windows\cmd.exe`,
		`\\fileserver\share\app.exe`,
		"//fileserver/share/app.exe",
		"--cli-flag",
		"app.exe;calc.exe",
		"app.exe && whoami",
		"app.exe|cat",
		"app.exe\x00",
		"C:\\dir\\file.exe:ads",
	}

	for _, entry := range unsafeEntries {
		cfg := loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0)
		opts := Options{
			Platform: PlatformWindows,
			Settings: rpc.Settings{
				Mode:       rpc.OperationModeVPN,
				PerAppMode: rpc.PerAppProxyModeBypass,
				PerAppList: []string{entry},
			},
		}
		err := ApplyRouting(cfg, opts, UtilityTags{Direct: "direct", Block: "block", DNS: "dns-out"})
		if !IsConfigInvalid(err) {
			t.Fatalf("expected ConfigInvalidError for unsafe perAppList entry %q, got %v", entry, err)
		}
	}
}

func TestApplyRouting_ModeMatrixAndProviderRulesToggle(t *testing.T) {
	// 1. Windows Hybrid mode emits Zapret domains + ZapretUserDomains from declarative matrix.
	cfgWin := loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0)
	optsWin := Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{
			Mode:              rpc.OperationModeHybrid,
			ZapretUserDomains: []string{"custom-dpi.example"},
			UseProviderRules:  false,
			AllowLAN:          true,
			IPv6Policy:        rpc.Ipv6PolicyBlock,
		},
	}
	resWin, err := Patch(cfgWin, libxray.NewFakeAdapter(), optsWin)
	if err != nil {
		t.Fatalf("Patch Windows Hybrid failed: %v", err)
	}
	winRules := asSlice(asMap(resWin.Config["routing"])["rules"])
	foundZapretDomain := false
	for _, item := range winRules {
		r := asMap(item)
		// Provider rule 192.168.0.0/16 must be omitted when UseProviderRules is false.
		if ips := asSlice(r["ip"]); len(ips) == 1 && asString(ips[0]) == "192.168.0.0/16" {
			t.Fatalf("provider rule must be omitted when UseProviderRules=false, found %+v", r)
		}
		for _, d := range asSlice(r["domain"]) {
			if asString(d) == "domain:custom-dpi.example" && r["outboundTag"] == resWin.UtilityTags.Direct {
				foundZapretDomain = true
			}
		}
	}
	if !foundZapretDomain {
		t.Fatalf("expected Hybrid Zapret domain rule in Windows routing.rules: %+v", winRules)
	}

	// 2. Android DirectAntiDPI routes direct rules (user + RUServicesDirect + provider direct) to DirectAntiDPI tag.
	cfgAnd := loadFixtureObject(t, "01-pool-balancer.json", 0)
	optsAnd := Options{
		Platform:          PlatformAndroid,
		TunFD:             42,
		AndroidInterface:  "wlan0",
		RUServicesDomains: []string{"gosuslugi.ru", "sberbank.ru"},
		Settings: rpc.Settings{
			Mode:             rpc.OperationModeHybrid,
			DirectAntiDPI:    true,
			RUServicesDirect: true,
			UseProviderRules: true,
			DomainRules: []rpc.DomainRule{
				{Pattern: "example.ru", Action: rpc.DomainRuleActionDirect},
				{Pattern: "ads.example", Action: rpc.DomainRuleActionBlock},
			},
		},
	}
	resAnd, err := Patch(cfgAnd, libxray.NewFakeAdapter(), optsAnd)
	if err != nil {
		t.Fatalf("Patch Android Hybrid DirectAntiDPI failed: %v", err)
	}
	if resAnd.UtilityTags.DirectAntiDPI == "" {
		t.Fatal("expected DirectAntiDPI tag allocated on Android")
	}

	andRules := asSlice(asMap(resAnd.Config["routing"])["rules"])
	var sawUserDirectAnti, sawRUAnti, sawBlock bool
	for _, item := range andRules {
		r := asMap(item)
		domains := asSlice(r["domain"])
		if len(domains) == 1 && asString(domains[0]) == "domain:example.ru" && r["outboundTag"] == resAnd.UtilityTags.DirectAntiDPI {
			sawUserDirectAnti = true
		}
		if slices.Contains(domains, any("domain:sberbank.ru")) && r["outboundTag"] == resAnd.UtilityTags.DirectAntiDPI {
			sawRUAnti = true
		}
		if len(domains) == 1 && asString(domains[0]) == "domain:ads.example" && r["outboundTag"] == resAnd.UtilityTags.Block {
			sawBlock = true
		}
	}
	if !sawUserDirectAnti || !sawRUAnti || !sawBlock {
		t.Fatalf("expected Android DirectAntiDPI and Block rules (user=%v ru=%v block=%v), rules=%+v", sawUserDirectAnti, sawRUAnti, sawBlock, andRules)
	}

	// 3. Zapret-only mode does not run Xray.
	if _, err := Patch(loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0), libxray.NewFakeAdapter(), Options{
		Platform: PlatformWindows,
		Mode:     rpc.OperationModeZapret,
	}); !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError for zapret-only mode, got %v", err)
	}
}

func TestValidatePatched_RejectsAllContractAndSecurityViolations(t *testing.T) {
	basePatched := func(t *testing.T) map[string]any {
		t.Helper()
		raw := loadFixtureObject(t, "01-pool-balancer.json", 0)
		res, err := Patch(raw, libxray.NewFakeAdapter(), Options{
			Platform: PlatformWindows,
			Ports:    &AllocatedPorts{Probe: 24101, Metrics: 24102, API: 24103},
			ProbeAuth: &ProbeCredentials{
				Username: "u-val",
				Password: "p-val",
			},
			Settings: rpc.Settings{
				Mode:             rpc.OperationModeVPN,
				UseProviderRules: true,
			},
		})
		if err != nil {
			t.Fatalf("base Patch failed: %v", err)
		}
		return res.Config
	}

	cases := []struct {
		name   string
		mutate func(cfg map[string]any)
	}{
		{
			name: "rules[0] is not API Guard",
			mutate: func(cfg map[string]any) {
				r := asMap(cfg["routing"])
				rules := asSlice(r["rules"])
				r["rules"] = append([]any{map[string]any{"type": "field", "domain": []any{"domain:a.com"}, "outboundTag": "direct"}}, rules...)
			},
		},
		{
			name: "process rule before API Guard",
			mutate: func(cfg map[string]any) {
				r := asMap(cfg["routing"])
				rules := asSlice(r["rules"])
				r["rules"] = append([]any{map[string]any{"type": "field", "process": []any{"evil.exe"}, "outboundTag": "direct"}}, rules...)
			},
		},
		{
			name: "dialerProxy references apiTag",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				ob["streamSettings"] = map[string]any{
					"sockopt": map[string]any{"dialerProxy": APITag},
				}
			},
		},
		{
			name: "dialerProxy references unknown outbound",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				ob["streamSettings"] = map[string]any{
					"sockopt": map[string]any{"dialerProxy": "missing-relay"},
				}
			},
		},
		{
			name: "balancer fallbackTag references apiTag",
			mutate: func(cfg map[string]any) {
				bal := asMap(asSlice(asMap(cfg["routing"])["balancers"])[0])
				bal["fallbackTag"] = APITag
			},
		},
		{
			name: "balancer selector references apiTag",
			mutate: func(cfg map[string]any) {
				bal := asMap(asSlice(asMap(cfg["routing"])["balancers"])[0])
				bal["selector"] = []any{APITag}
			},
		},
		{
			name: "balancer selector references unknown tag",
			mutate: func(cfg map[string]any) {
				bal := asMap(asSlice(asMap(cfg["routing"])["balancers"])[0])
				bal["selector"] = []any{"nonexistent-node"}
			},
		},
		{
			name: "burstObservatory subjectSelector references apiTag",
			mutate: func(cfg map[string]any) {
				obs := asMap(cfg["burstObservatory"])
				obs["subjectSelector"] = []any{APITag}
			},
		},
		{
			name: "observatory subjectSelector references unknown tag",
			mutate: func(cfg map[string]any) {
				cfg["observatory"] = map[string]any{
					"subjectSelector": []any{"ghost-node"},
				}
			},
		},
		{
			name: "routing rule references unknown outboundTag",
			mutate: func(cfg map[string]any) {
				r := asMap(cfg["routing"])
				rules := asSlice(r["rules"])
				r["rules"] = append(rules, map[string]any{"type": "field", "domain": []any{"domain:x.com"}, "outboundTag": "missing-out"})
			},
		},
		{
			name: "routing rule references unknown balancerTag",
			mutate: func(cfg map[string]any) {
				r := asMap(cfg["routing"])
				rules := asSlice(r["rules"])
				r["rules"] = append(rules, map[string]any{"type": "field", "network": "tcp", "balancerTag": "missing-bal"})
			},
		},
		{
			name: "outbounds[0] is blackhole",
			mutate: func(cfg map[string]any) {
				obs := asSlice(cfg["outbounds"])
				asMap(obs[0])["protocol"] = "blackhole"
			},
		},
		{
			name: "outbounds[0] is 0.0.0.0:1 stub",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				vnext := asMap(asSlice(asMap(ob["settings"])["vnext"])[0])
				vnext["address"] = "0.0.0.0"
				vnext["port"] = 1
			},
		},
		{
			name: "outbounds[0] has zero UUID stub",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				vnext := asMap(asSlice(asMap(ob["settings"])["vnext"])[0])
				user := asMap(asSlice(vnext["users"])[0])
				user["id"] = stubZeroUUID
			},
		},
		{
			name: "downloadSettings missing address (Xray #5997)",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				stream := asMap(ob["streamSettings"])
				stream["xhttpSettings"] = map[string]any{
					"path": "/xhttp",
					"downloadSettings": map[string]any{
						"port":    443,
						"network": "xhttp",
					},
				}
			},
		},
		{
			name: "downloadSettings sockopt.dialerProxy references apiTag",
			mutate: func(cfg map[string]any) {
				ob := asMap(asSlice(cfg["outbounds"])[0])
				stream := asMap(ob["streamSettings"])
				stream["downloadSettings"] = map[string]any{
					"address": "cdn.example.invalid",
					"sockopt": map[string]any{
						"dialerProxy": APITag,
					},
				}
			},
		},
		{
			name: "inbound uses forbidden port 10808",
			mutate: func(cfg map[string]any) {
				probe := asMap(asSlice(cfg["inbounds"])[1])
				probe["port"] = 10808
			},
		},
		{
			name: "inbound binds non-loopback 0.0.0.0",
			mutate: func(cfg map[string]any) {
				probe := asMap(asSlice(cfg["inbounds"])[1])
				probe["listen"] = "0.0.0.0"
			},
		},
		{
			name: "api binds non-loopback",
			mutate: func(cfg map[string]any) {
				asMap(cfg["api"])["listen"] = "0.0.0.0:24103"
			},
		},
		{
			name: "metrics uses forbidden port 10809",
			mutate: func(cfg map[string]any) {
				asMap(cfg["metrics"])["listen"] = "127.0.0.1:10809"
			},
		},
		{
			name: "rules[0] API Guard has extra domain matcher",
			mutate: func(cfg map[string]any) {
				rule0 := asMap(asSlice(asMap(cfg["routing"])["rules"])[0])
				rule0["domain"] = []any{"domain:example.com"}
			},
		},
		{
			name: "rules[0] API Guard has extra ip matcher",
			mutate: func(cfg map[string]any) {
				rule0 := asMap(asSlice(asMap(cfg["routing"])["rules"])[0])
				rule0["ip"] = []any{"127.0.0.1/32"}
			},
		},
		{
			name: "rules[0] API Guard has non-slice process matcher",
			mutate: func(cfg map[string]any) {
				rule0 := asMap(asSlice(asMap(cfg["routing"])["rules"])[0])
				rule0["process"] = "evil.exe"
			},
		},
		{
			name: "rules[0] API Guard has empty process slice",
			mutate: func(cfg map[string]any) {
				rule0 := asMap(asSlice(asMap(cfg["routing"])["rules"])[0])
				rule0["process"] = []any{}
			},
		},
		{
			name: "non-TUN inbound spoofs tun-in tag on 0.0.0.0",
			mutate: func(cfg map[string]any) {
				inbs := asSlice(cfg["inbounds"])
				inbs[0] = map[string]any{
					"tag":      TunInboundTag,
					"protocol": "socks",
					"listen":   "0.0.0.0",
					"port":     8080,
				}
			},
		},
		{
			name: "non-TUN inbound spoofs tun-in tag with string port 10808",
			mutate: func(cfg map[string]any) {
				inbs := asSlice(cfg["inbounds"])
				inbs[0] = map[string]any{
					"tag":      TunInboundTag,
					"protocol": "socks",
					"listen":   "127.0.0.1",
					"port":     "10808",
				}
			},
		},
		{
			name: "TUN inbound sets listen address",
			mutate: func(cfg map[string]any) {
				tun := asMap(asSlice(cfg["inbounds"])[0])
				tun["listen"] = "0.0.0.0"
			},
		},
		{
			name: "TUN inbound sets numeric port",
			mutate: func(cfg map[string]any) {
				tun := asMap(asSlice(cfg["inbounds"])[0])
				tun["port"] = 8080
			},
		},
		{
			name: "TUN inbound sets string port",
			mutate: func(cfg map[string]any) {
				tun := asMap(asSlice(cfg["inbounds"])[0])
				tun["port"] = "10808"
			},
		},
		{
			name: "outbound tag collides with apiTag exact",
			mutate: func(cfg map[string]any) {
				obs := asSlice(cfg["outbounds"])
				asMap(obs[1])["tag"] = APITag
			},
		},
		{
			name: "outbound tag collides with apiTag case-insensitive",
			mutate: func(cfg map[string]any) {
				obs := asSlice(cfg["outbounds"])
				asMap(obs[1])["tag"] = "API"
			},
		},
		{
			name: "balancer tag collides with apiTag exact",
			mutate: func(cfg map[string]any) {
				bal := asMap(asSlice(asMap(cfg["routing"])["balancers"])[0])
				bal["tag"] = APITag
			},
		},
		{
			name: "balancer tag collides with apiTag case-insensitive",
			mutate: func(cfg map[string]any) {
				bal := asMap(asSlice(asMap(cfg["routing"])["balancers"])[0])
				bal["tag"] = "API"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := basePatched(t)
			tc.mutate(cfg)
			err := ValidatePatched(cfg)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected ConfigInvalidError for %s, got %v", tc.name, err)
			}
			var ciErr *ConfigInvalidError
			if ok := jsonErrorAs(err, &ciErr); !ok || ciErr.Reason() != rpc.ReasonConfigInvalid {
				t.Fatalf("expected ReasonConfigInvalid, got %v", err)
			}
		})
	}
}

func jsonErrorAs(err error, target **ConfigInvalidError) bool {
	if err == nil {
		return false
	}
	ci, ok := err.(*ConfigInvalidError)
	if ok {
		*target = ci
	}
	return ok
}

func TestPatch_DoesNotMutateInputAndRejectsStubFixture04(t *testing.T) {
	// Input immutability on fixture 01.
	raw := loadFixtureObject(t, "01-pool-balancer.json", 0)
	before := DeepCloneMap(raw)

	opts := Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{
			Mode:             rpc.OperationModeVPN,
			UseProviderRules: true,
			AllowLAN:         true,
		},
	}
	res, err := Patch(raw, libxray.NewFakeAdapter(), opts)
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	unchanged, err := CanonicalEqual(before, raw)
	if err != nil || !unchanged {
		t.Fatalf("Patch mutated caller input map (err=%v)", err)
	}
	if _, hasAPI := res.TestXrayConfig["api"]; hasAPI {
		t.Fatal("TestXrayConfig must strip api")
	}

	// Stub fixture 04 entries 0 (0.0.0.0:1) and 1 (zero UUID) must be rejected by Patch.
	for _, idx := range []int{0, 1} {
		stubCfg := loadFixtureObject(t, "04-stub-provider.json", idx)
		if _, err := Patch(stubCfg, libxray.NewFakeAdapter(), opts); !IsConfigInvalid(err) {
			t.Fatalf("expected Patch to reject stub fixture 04[%d] with ConfigInvalidError, got %v", idx, err)
		}
	}
}

func TestPatch_And_PatchJSON_IdempotencyWithCollidingAntiDPITags(t *testing.T) {
	cfg := map[string]any{
		"remarks": "Collision + Idempotency",
		"meta":    map[string]any{"note": "strip me"},
		"inbounds": []any{
			map[string]any{"tag": "socks-in", "listen": "127.0.0.1", "port": 10808, "protocol": "socks"},
			map[string]any{"tag": "http-in", "listen": "127.0.0.1", "port": 10809, "protocol": "http"},
		},
		"outbounds": []any{
			map[string]any{
				"tag":      "proxy-main",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "203.0.113.40",
							"port":    443,
							"users":   []any{map[string]any{"id": "00000000-0000-4000-8000-000000000040"}},
						},
					},
				},
			},
			// Occupy both direct-antidpi and gungnir-direct-antidpi with incompatible protocols.
			map[string]any{"tag": "direct-antidpi", "protocol": "freedom"},
			map[string]any{"tag": "gungnir-direct-antidpi", "protocol": "blackhole"},
		},
		"routing": map[string]any{
			"domainStrategy": "IPIfNonMatch",
			"rules": []any{
				map[string]any{"type": "field", "domain": []any{"domain:provider.example"}, "outboundTag": "direct"},
			},
		},
	}

	rawBytes, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal raw config: %v", err)
	}

	opts := Options{
		Platform: PlatformAndroid,
		TunFD:    55,
		Ports:    &AllocatedPorts{Probe: 25101, Metrics: 25102, API: 25103},
		ProbeAuth: &ProbeCredentials{
			Username: "det-user",
			Password: "det-password",
		},
		RUServicesDomains: []string{"gosuslugi.ru", "nalog.gov.ru"},
		Settings: rpc.Settings{
			Mode:             rpc.OperationModeHybrid,
			DirectAntiDPI:    true,
			RUServicesDirect: true,
			AllowLAN:         true,
			IPv6Policy:       rpc.Ipv6PolicyBlock,
			UseProviderRules: true,
			DomainRules: []rpc.DomainRule{
				{Pattern: "bank.ru", Action: rpc.DomainRuleActionDirect},
				{Pattern: "blocked.example", Action: rpc.DomainRuleActionBlock},
			},
		},
	}

	res1, err := PatchJSON(rawBytes, nil, opts)
	if err != nil {
		t.Fatalf("first PatchJSON failed: %v", err)
	}
	if res1.UtilityTags.DirectAntiDPI != "gungnir-direct-antidpi-1" {
		t.Fatalf("expected collision-safe DirectAntiDPI='gungnir-direct-antidpi-1', got %q", res1.UtilityTags.DirectAntiDPI)
	}

	// Second pass over res1.Config must produce identical JSON tree.
	res2, err := Patch(res1.Config, nil, opts)
	if err != nil {
		t.Fatalf("second Patch failed: %v", err)
	}

	eqCfg, err := CanonicalEqual(res1.Config, res2.Config)
	if err != nil || !eqCfg {
		b1, _ := CanonicalJSON(res1.Config)
		b2, _ := CanonicalJSON(res2.Config)
		t.Fatalf("Patch is not idempotent (err=%v):\nfirst:  %s\nsecond: %s", err, b1, b2)
	}
	eqTest, err := CanonicalEqual(res1.TestXrayConfig, res2.TestXrayConfig)
	if err != nil || !eqTest {
		t.Fatalf("TestXrayConfig is not idempotent (err=%v)", err)
	}

	// Verify no non-Xray keys leaked into routing.rules.
	for i, item := range asSlice(asMap(res1.Config["routing"])["rules"]) {
		r := asMap(item)
		for k := range r {
			if strings.HasPrefix(k, "_") || strings.HasPrefix(k, "gungnir") {
				t.Fatalf("routing.rules[%d] contains non-Xray key %q", i, k)
			}
		}
	}
}

func TestPatch_PropertyInvariantsAcrossRandomizedSettings(t *testing.T) {
	fixtures := []string{
		"01-pool-balancer.json",
		"02-single-xhttp-finalmask.json",
		"03-single-grpc-dialerproxy.json",
	}
	rng := rand.New(rand.NewSource(20261122))

	for iter := 0; iter < 30; iter++ {
		fixtureName := fixtures[iter%len(fixtures)]
		raw := loadFixtureObject(t, fixtureName, 0)

		platform := PlatformWindows
		if rng.Intn(2) == 0 {
			platform = PlatformAndroid
		}
		mode := rpc.OperationModeVPN
		if rng.Intn(2) == 0 {
			mode = rpc.OperationModeHybrid
		}
		sysProxy := platform == PlatformWindows && rng.Intn(2) == 0
		perAppModes := []rpc.PerAppProxyMode{rpc.PerAppProxyModeOff, rpc.PerAppProxyModeBypass, rpc.PerAppProxyModeOn}
		perAppMode := perAppModes[rng.Intn(len(perAppModes))]
		ipv6Policies := []rpc.Ipv6Policy{rpc.Ipv6PolicyBlock, rpc.Ipv6PolicyAllow, rpc.Ipv6PolicyTun}

		ports := AllocatedPorts{
			Probe:   26000 + iter*4 + 1,
			Metrics: 26000 + iter*4 + 2,
			API:     26000 + iter*4 + 3,
		}
		if sysProxy {
			ports.SystemProxy = 26000 + iter*4 + 4
		}

		opts := Options{
			Platform:         platform,
			Mode:             mode,
			TunFD:            100 + iter,
			AndroidInterface: "rmnet0",
			Ports:            &ports,
			ProbeAuth: &ProbeCredentials{
				Username: "prop-user",
				Password: "prop-pass",
			},
			Settings: rpc.Settings{
				Mode:             mode,
				SystemProxyOnly:  sysProxy,
				AllowLAN:         rng.Intn(2) == 0,
				UseProviderRules: rng.Intn(2) == 0,
				RUServicesDirect: rng.Intn(2) == 0,
				DirectAntiDPI:    rng.Intn(2) == 0,
				IPv6Policy:       ipv6Policies[rng.Intn(len(ipv6Policies))],
				PerAppMode:       perAppMode,
				PerAppList:       []string{"steam.exe", `C:\Apps\Browser\`},
				DomainRules: []rpc.DomainRule{
					{Pattern: "direct.example", Action: rpc.DomainRuleActionDirect},
					{Pattern: "proxy.example", Action: rpc.DomainRuleActionProxy},
				},
			},
		}

		res1, err := Patch(raw, nil, opts)
		if err != nil {
			t.Fatalf("iter %d (%s): Patch failed: %v", iter, fixtureName, err)
		}
		res2, err := Patch(res1.Config, nil, opts)
		if err != nil {
			t.Fatalf("iter %d (%s): second Patch failed: %v", iter, fixtureName, err)
		}

		// Property 1: Idempotency Patch(Patch(x)) == Patch(x).
		eq, err := CanonicalEqual(res1.Config, res2.Config)
		if err != nil || !eq {
			t.Fatalf("iter %d (%s): idempotency violated (err=%v)", iter, fixtureName, err)
		}

		// Property 2: Rule 0 API Guard strictly at rules[0] before any process rules.
		rules := asSlice(asMap(res1.Config["routing"])["rules"])
		if len(rules) == 0 || !isStrictAPIGuardRule(asMap(rules[0]), APITag) {
			t.Fatalf("iter %d (%s): rules[0] is not API Guard", iter, fixtureName)
		}

		// Property 3: Preserve provider outbounds order at the front.
		rawObs := asSlice(raw["outbounds"])
		patchedObs := asSlice(res1.Config["outbounds"])
		if len(patchedObs) < len(rawObs) {
			t.Fatalf("iter %d: outbounds shrank", iter)
		}
		for i, rawOb := range rawObs {
			wantTag := asString(asMap(rawOb)["tag"])
			gotTag := asString(asMap(patchedObs[i])["tag"])
			if wantTag != gotTag {
				t.Fatalf("iter %d: outbounds[%d] tag order changed: want %q, got %q", iter, i, wantTag, gotTag)
			}
		}

		// Property 4: RunTestXray succeeds on patched config using FakeAdapter.
		fake := libxray.NewFakeAdapter()
		if err := RunTestXray(fake, res1.Config); err != nil {
			t.Fatalf("iter %d: RunTestXray failed: %v", iter, err)
		}
	}
}

func TestPatchJSON_RejectsInvalidInputsAndReadsFixturesCleanly(t *testing.T) {
	for _, bad := range []string{"", "   ", "[]", `"str"`, `{bad json}`} {
		if _, err := PatchJSON([]byte(bad), libxray.NewFakeAdapter(), Options{}); !IsConfigInvalid(err) {
			t.Fatalf("expected ConfigInvalidError for %q, got %v", bad, err)
		}
	}

	path := filepath.Join("..", "..", "testdata", "fixtures", "02-single-xhttp-finalmask.json")
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture 02: %v", err)
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(rawBytes, &arr); err != nil || len(arr) == 0 {
		t.Fatalf("unmarshal fixture 02 array: %v", err)
	}
	res, err := PatchJSON(arr[0], libxray.NewFakeAdapter(), Options{Platform: PlatformWindows})
	if err != nil {
		t.Fatalf("PatchJSON fixture 02 failed: %v", err)
	}
	if len(asSlice(res.Config["outbounds"])) < 2 {
		t.Fatalf("unexpected outbounds count: %+v", res.Config["outbounds"])
	}
}

func TestNormalizeXrayDomainPattern_CaseAndWhitespace(t *testing.T) {
	validCases := []struct {
		raw  string
		want string
	}{
		{raw: "DOMAIN:example.com", want: "domain:example.com"},
		{raw: "FULL:Example.COM", want: "full:Example.COM"},
		{raw: "REGEXP:^a\\.b$", want: "regexp:^a\\.b$"},
		{raw: "regexp:foo bar", want: "regexp:foo bar"},
		{raw: "GEOSITE:category-ads", want: "geosite:category-ads"},
		{raw: "EXT:geosite.dat:ads", want: "ext:geosite.dat:ads"},
		{raw: "plain.example", want: "domain:plain.example"},
	}

	for _, tc := range validCases {
		got, err := normalizeXrayDomainPattern(tc.raw)
		if err != nil {
			t.Fatalf("normalizeXrayDomainPattern(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("normalizeXrayDomainPattern(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"DOMAIN:",
		"full:   ",
		"regexp:",
		"domain: example.com",
		"full:example.com extra",
		"geosite: cn",
		"ext: file.dat:tag",
		"bad domain.com",
	}

	for _, raw := range invalidCases {
		if got, err := normalizeXrayDomainPattern(raw); err == nil {
			t.Fatalf("normalizeXrayDomainPattern(%q) expected error, got %q", raw, got)
		}
	}

	cfg := loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0)
	err := ApplyRouting(cfg, Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{
			Mode: rpc.OperationModeVPN,
			DomainRules: []rpc.DomainRule{
				{Pattern: "domain: example.com", Action: rpc.DomainRuleActionDirect},
			},
		},
	}, UtilityTags{})
	if !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError for whitespace domain rule, got %v", err)
	}
}

func TestPatch_ZapretModeRejectsBeforeGetFreePorts(t *testing.T) {
	getFreePortsCalled := false
	fake := libxray.NewFakeAdapter()
	fake.GetFreePortsFn = func(count int, excludePorts []int) ([]int, error) {
		getFreePortsCalled = true
		return []int{27001, 27002, 27003}, nil
	}

	raw := loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0)
	_, err := Patch(raw, fake, Options{
		Platform: PlatformWindows,
		Mode:     rpc.OperationModeZapret,
	})
	if !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError for Zapret mode, got %v", err)
	}
	if getFreePortsCalled {
		t.Fatal("GetFreePorts must not be called for non-Xray Zapret mode")
	}

	// Also when adapter is nil, Zapret mode must fail with unsupported mode error rather than missing-adapter error.
	_, errNil := Patch(raw, nil, Options{
		Platform: PlatformAndroid,
		Mode:     rpc.OperationModeZapret,
	})
	if !IsConfigInvalid(errNil) {
		t.Fatalf("expected ConfigInvalidError for Zapret mode with nil adapter, got %v", errNil)
	}
	if !strings.Contains(errNil.Error(), "zapret") {
		t.Fatalf("expected error to mention unsupported zapret mode, got %v", errNil)
	}
}
