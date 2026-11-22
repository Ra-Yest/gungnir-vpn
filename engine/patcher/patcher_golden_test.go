package patcher

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func loadFixtureArray(t *testing.T, name string) []json.RawMessage {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "fixtures", name)
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(rawBytes, &arr); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return arr
}

func goldenPlatforms(t *testing.T) []struct {
	name string
	opts Options
} {
	t.Helper()
	mtu1400 := int64(1400)
	return []struct {
		name string
		opts Options
	}{
		{
			name: "windows-tun-perapp-on",
			opts: Options{
				Platform: PlatformWindows,
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeVPN,
					PerAppMode:       rpc.PerAppProxyModeOn,
					PerAppList:       []string{"firefox.exe", `C:\Apps\Browser\`},
					AllowLAN:         true,
					UseProviderRules: true,
					IPv6Policy:       rpc.Ipv6PolicyBlock,
				},
			},
		},
		{
			name: "windows-tun-perapp-bypass",
			opts: Options{
				Platform: PlatformWindows,
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeHybrid,
					PerAppMode:       rpc.PerAppProxyModeBypass,
					PerAppList:       []string{"discord.exe"},
					AllowLAN:         true,
					UseProviderRules: true,
					IPv6Policy:       rpc.Ipv6PolicyBlock,
				},
			},
		},
		{
			name: "windows-system-proxy-perapp-on",
			opts: Options{
				Platform: PlatformWindows,
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeVPN,
					SystemProxyOnly:  true,
					PerAppMode:       rpc.PerAppProxyModeOn,
					PerAppList:       []string{"firefox.exe"},
					UseProviderRules: true,
					IPv6Policy:       rpc.Ipv6PolicyAllow,
				},
			},
		},
		{
			name: "windows-system-proxy-perapp-bypass",
			opts: Options{
				Platform: PlatformWindows,
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeHybrid,
					SystemProxyOnly:  true,
					PerAppMode:       rpc.PerAppProxyModeBypass,
					PerAppList:       []string{"discord.exe"},
					UseProviderRules: true,
					IPv6Policy:       rpc.Ipv6PolicyAllow,
				},
			},
		},
		{
			name: "android-tun-direct-antidpi",
			opts: Options{
				Platform:         PlatformAndroid,
				TunFD:            64,
				AndroidInterface: "wlan0",
				Settings: rpc.Settings{
					Mode:             rpc.OperationModeVPN,
					DirectAntiDPI:    true,
					RUServicesDirect: true,
					UseProviderRules: true,
					MTU:              &mtu1400,
					IPv6Policy:       rpc.Ipv6PolicyTun,
				},
			},
		},
	}
}

func assertTrimmedConfigStripped(t *testing.T, cfg map[string]any, label string) {
	t.Helper()
	if _, ok := cfg["api"]; ok {
		t.Fatalf("%s must strip api", label)
	}
	if _, ok := cfg["metrics"]; ok {
		t.Fatalf("%s must strip metrics", label)
	}
	if envMap := asMap(cfg["env"]); envMap != nil {
		if _, ok := envMap["xray.tun.fd"]; ok {
			t.Fatalf("%s must strip env[xray.tun.fd]", label)
		}
	}
	for _, rawInb := range asSlice(cfg["inbounds"]) {
		inb := asMap(rawInb)
		if isTunInbound(inb) {
			t.Fatalf("%s must strip tun inbound, found %+v", label, inb)
		}
	}
	if routing := asMap(cfg["routing"]); routing != nil {
		for _, rawRule := range asSlice(routing["rules"]) {
			if isAPIRoutingRule(asMap(rawRule)) {
				t.Fatalf("%s must strip api routing rule, found %+v", label, rawRule)
			}
		}
	}
}

func assertTrimmedAndTestXray(t *testing.T, patched map[string]any) {
	t.Helper()
	trimmed, err := BuildTestXrayCopy(patched)
	if err != nil {
		t.Fatalf("BuildTestXrayCopy failed: %v", err)
	}
	assertTrimmedConfigStripped(t, trimmed, "BuildTestXrayCopy")

	validatorFake := libxray.NewFakeAdapter()
	fake := libxray.NewFakeAdapter()
	var sent string
	fake.TestXrayFn = func(s string) error {
		sent = s
		return validatorFake.TestXray(s)
	}
	if err := RunTestXray(fake, patched); err != nil {
		t.Fatalf("RunTestXray failed: %v", err)
	}
	if sent == "" {
		t.Fatal("expected TestXray to receive trimmed JSON")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(sent), &parsed); err != nil {
		t.Fatalf("unmarshal TestXray payload failed: %v", err)
	}
	assertTrimmedConfigStripped(t, parsed, "TestXray payload")
	eq, err := CanonicalEqual(trimmed, parsed)
	if err != nil || !eq {
		t.Fatalf("TestXray payload mismatch with BuildTestXrayCopy (err=%v): sent=%s", err, sent)
	}

	fake.Running = true
	if err := RunTestXray(fake, patched); !errors.Is(err, ErrLifecycleLocked) {
		t.Fatalf("expected ErrLifecycleLocked when xray running, got %v", err)
	}
}

func findInbound(inbounds []any, tag string) map[string]any {
	for _, item := range inbounds {
		inb := asMap(item)
		if inb != nil && asString(inb["tag"]) == tag {
			return inb
		}
	}
	return nil
}

func findOutbound(outbounds []any, tag string) map[string]any {
	for _, item := range outbounds {
		ob := asMap(item)
		if ob != nil && asString(ob["tag"]) == tag {
			return ob
		}
	}
	return nil
}

func sliceContainsAllStrings(raw []any, want ...string) bool {
	if len(raw) < len(want) {
		return false
	}
	present := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		present[asString(item)] = struct{}{}
	}
	for _, w := range want {
		if _, ok := present[w]; !ok {
			return false
		}
	}
	return true
}

func stringSlicesEqual(raw []any, want []string) bool {
	if len(raw) != len(want) {
		return false
	}
	for i, w := range want {
		if asString(raw[i]) != w {
			return false
		}
	}
	return true
}

func isUnscopedDirectCatchAll(rule map[string]any, directTag string) bool {
	if rule == nil || strings.TrimSpace(asString(rule["outboundTag"])) != directTag {
		return false
	}
	if len(asSlice(rule["inboundTag"])) > 0 ||
		len(asSlice(rule["domain"])) > 0 ||
		len(asSlice(rule["ip"])) > 0 ||
		len(asSlice(rule["process"])) > 0 {
		return false
	}
	if p, ok := extractPortValue(rule["port"]); ok && p > 0 {
		return false
	}
	return strings.TrimSpace(asString(rule["port"])) == ""
}

func assertPlatformPatchedOutput(t *testing.T, opts Options, res *PatchResult) {
	t.Helper()
	if err := ValidatePatched(res.Config); err != nil {
		t.Fatalf("ValidatePatched failed: %v", err)
	}

	inbounds := asSlice(res.Config["inbounds"])
	outbounds := asSlice(res.Config["outbounds"])
	routing := asMap(res.Config["routing"])
	rules := asSlice(routing["rules"])
	envMap := asMap(res.Config["env"])

	if len(rules) == 0 || !isStrictAPIGuardRule(asMap(rules[0]), APITag) {
		t.Fatalf("expected rules[0] API Guard, got %+v", rules)
	}

	probeInb := findInbound(inbounds, ProbeInboundTag)
	if probeInb == nil || asString(probeInb["listen"]) != "127.0.0.1" || asString(probeInb["protocol"]) != "socks" {
		t.Fatalf("expected loopback socks probe-in inbound, got %+v", probeInb)
	}
	if p, ok := extractPortValue(probeInb["port"]); !ok || int(p) != res.Ports.Probe {
		t.Fatalf("expected probe-in port %d, got %+v", res.Ports.Probe, probeInb["port"])
	}

	// Verify TUN vs SystemProxyOnly inbounds, env, DNS rule, and proxy sockopt.domainStrategy.
	hasTunDNSRule := false
	for i := 1; i < len(rules); i++ {
		r := asMap(rules[i])
		if isSingleStringSlice(asSlice(r["inboundTag"]), TunInboundTag) &&
			asString(r["port"]) == "53" &&
			asString(r["outboundTag"]) == res.UtilityTags.DNS {
			hasTunDNSRule = true
			break
		}
	}

	expectUseIP := opts.Platform == PlatformWindows && !opts.Settings.SystemProxyOnly
	for _, item := range outbounds {
		ob := asMap(item)
		if !isProxyOutbound(ob) {
			continue
		}
		ds := asString(asMap(asMap(ob["streamSettings"])["sockopt"])["domainStrategy"])
		if expectUseIP && ds != "UseIP" {
			t.Fatalf("expected sockopt.domainStrategy=UseIP on %q for Windows TUN, got %q", ob["tag"], ds)
		}
		if !expectUseIP && ds == "UseIP" {
			t.Fatalf("did not expect forced sockopt.domainStrategy=UseIP on %q, got %q", ob["tag"], ds)
		}
	}

	if opts.Settings.SystemProxyOnly {
		if tunInb := findInbound(inbounds, TunInboundTag); tunInb != nil {
			t.Fatalf("SystemProxyOnly must not emit tun-in: %+v", tunInb)
		}
		sysInb := findInbound(inbounds, SystemProxyInboundTag)
		if sysInb == nil || asString(sysInb["protocol"]) != "http" || asString(sysInb["listen"]) != "127.0.0.1" {
			t.Fatalf("SystemProxyOnly must emit 127.0.0.1 http system-proxy-in, got %+v", sysInb)
		}
		if p, ok := extractPortValue(sysInb["port"]); !ok || p <= 0 || int(p) != res.Ports.SystemProxy {
			t.Fatalf("expected system-proxy-in port %d, got %+v", res.Ports.SystemProxy, sysInb["port"])
		}
		if hasTunDNSRule {
			t.Fatalf("SystemProxyOnly must not emit TUN port-53 DNS redirect rule, rules=%+v", rules)
		}
		if envMap != nil {
			if _, hasTunFD := envMap["xray.tun.fd"]; hasTunFD {
				t.Fatalf("SystemProxyOnly must not set env[xray.tun.fd], env=%+v", envMap)
			}
		}
	} else {
		if sysInb := findInbound(inbounds, SystemProxyInboundTag); sysInb != nil {
			t.Fatalf("TUN mode must not emit system-proxy-in: %+v", sysInb)
		}
		tunInb := findInbound(inbounds, TunInboundTag)
		if tunInb == nil || asString(tunInb["protocol"]) != "tun" {
			t.Fatalf("TUN mode must emit tun-in, got %+v", tunInb)
		}
		if !hasTunDNSRule {
			t.Fatalf("TUN mode must emit TUN port-53 DNS redirect rule after Rule 0, rules=%+v", rules)
		}
		tunSettings := asMap(tunInb["settings"])
		if tunSettings == nil || asString(tunSettings["name"]) != DefaultTUNName {
			t.Fatalf("expected tun-in name=%q, got %+v", DefaultTUNName, tunSettings)
		}
		if tunSettings["autoSystemRoutingTable"] != true {
			t.Fatalf("expected autoSystemRoutingTable=true, got %+v", tunSettings)
		}
		wantMTU := DefaultTUNMTU
		if opts.Settings.MTU != nil && *opts.Settings.MTU > 0 {
			wantMTU = *opts.Settings.MTU
		}
		if gotMTU, ok := extractPortValue(tunSettings["mtu"]); !ok || gotMTU != wantMTU {
			t.Fatalf("expected tun mtu=%d, got %+v", wantMTU, tunSettings["mtu"])
		}
		gw := asMap(tunSettings["gateway"])
		if gw == nil || asString(gw["ipv4"]) != "172.19.0.1/30" || !stringSlicesEqual(asSlice(gw["dns"]), []string{"172.19.0.2"}) {
			t.Fatalf("unexpected tun gateway: %+v", gw)
		}
		if opts.Settings.IPv6Policy == rpc.Ipv6PolicyTun {
			if asString(gw["ipv6"]) != "fd00::1/64" {
				t.Fatalf("expected gateway.ipv6=fd00::1/64 for Ipv6PolicyTun, got %+v", gw)
			}
		} else if _, hasIPv6 := gw["ipv6"]; hasIPv6 {
			t.Fatalf("unexpected gateway.ipv6 for policy %q: %+v", opts.Settings.IPv6Policy, gw)
		}

		switch opts.Platform {
		case PlatformWindows:
			if asString(tunSettings["autoOutboundsInterface"]) != "auto" {
				t.Fatalf("expected Windows autoOutboundsInterface=auto, got %+v", tunSettings["autoOutboundsInterface"])
			}
			if !stringSlicesEqual(asSlice(tunSettings["autoSystemWfpBlockLeak"]), []string{"dns", "misconfigtun"}) {
				t.Fatalf("expected Windows autoSystemWfpBlockLeak=[dns misconfigtun], got %+v", tunSettings["autoSystemWfpBlockLeak"])
			}
			if envMap != nil {
				if _, hasTunFD := envMap["xray.tun.fd"]; hasTunFD {
					t.Fatalf("Windows TUN must not set env[xray.tun.fd], env=%+v", envMap)
				}
			}
		case PlatformAndroid:
			if opts.AndroidInterface != "" && asString(tunSettings["autoOutboundsInterface"]) != opts.AndroidInterface {
				t.Fatalf("expected Android autoOutboundsInterface=%q, got %+v", opts.AndroidInterface, tunSettings["autoOutboundsInterface"])
			}
			if _, hasWfp := tunSettings["autoSystemWfpBlockLeak"]; hasWfp {
				t.Fatalf("Android TUN must not set autoSystemWfpBlockLeak, got %+v", tunSettings)
			}
			if opts.TunFD > 0 {
				if envMap == nil || asString(envMap["xray.tun.fd"]) != strconv.Itoa(opts.TunFD) {
					t.Fatalf("expected env[xray.tun.fd]=%d, got %+v", opts.TunFD, envMap)
				}
			}
		}
	}

	// Verify Windows Per-App & Hybrid Zapret rules.
	if opts.Platform == PlatformWindows {
		wantUserIn := TunInboundTag
		if opts.Settings.SystemProxyOnly {
			wantUserIn = SystemProxyInboundTag
		}
		wantTarget, err := resolveActiveProxyTarget(res.Config)
		if err != nil {
			t.Fatalf("resolveActiveProxyTarget failed: %v", err)
		}

		switch opts.Settings.PerAppMode {
		case rpc.PerAppProxyModeOn:
			procIdx := -1
			catchIdx := -1
			for i := 1; i < len(rules); i++ {
				r := asMap(rules[i])
				if slices.Contains(asSlice(r["inboundTag"]), any(ProbeInboundTag)) {
					t.Fatalf("probe-in must never be targeted in routing rules: %+v", r)
				}
				if isUnscopedDirectCatchAll(r, res.UtilityTags.Direct) {
					t.Fatalf("unscoped catch-all direct rule in PerAppProxyModeOn hijacks probe-in: %+v", r)
				}
				if procIdx == -1 &&
					isSingleStringSlice(asSlice(r["inboundTag"]), wantUserIn) &&
					stringSlicesEqual(asSlice(r["process"]), opts.Settings.PerAppList) &&
					asString(r[wantTarget.field]) == wantTarget.tag {
					procIdx = i
				}
				if hasExactKeys(r, "type", "inboundTag", "outboundTag") &&
					isSingleStringSlice(asSlice(r["inboundTag"]), wantUserIn) &&
					asString(r["outboundTag"]) == res.UtilityTags.Direct {
					catchIdx = i
				}
			}
			if procIdx <= 0 {
				t.Fatalf("expected Windows PerAppProxyModeOn process rule (%s=%q) after Rule 0, rules=%+v", wantTarget.field, wantTarget.tag, rules)
			}
			if catchIdx <= procIdx {
				t.Fatalf("expected inboundTag-scoped direct catch-all after process rule (procIdx=%d, catchIdx=%d), rules=%+v", procIdx, catchIdx, rules)
			}
		case rpc.PerAppProxyModeBypass:
			foundBypass := false
			for i := 1; i < len(rules); i++ {
				r := asMap(rules[i])
				if isSingleStringSlice(asSlice(r["inboundTag"]), wantUserIn) &&
					stringSlicesEqual(asSlice(r["process"]), opts.Settings.PerAppList) &&
					asString(r["outboundTag"]) == res.UtilityTags.Direct {
					foundBypass = true
					break
				}
			}
			if !foundBypass {
				t.Fatalf("expected Windows PerAppProxyModeBypass rule for %v -> %q after Rule 0, rules=%+v", opts.Settings.PerAppList, res.UtilityTags.Direct, rules)
			}
		}

		if opts.Settings.Mode == rpc.OperationModeHybrid {
			foundHybrid := false
			for i := 1; i < len(rules); i++ {
				r := asMap(rules[i])
				if asString(r["outboundTag"]) == res.UtilityTags.Direct &&
					sliceContainsAllStrings(asSlice(r["domain"]), "domain:youtube.com", "domain:discord.com", "domain:googlevideo.com") {
					foundHybrid = true
					break
				}
			}
			if !foundHybrid {
				t.Fatalf("expected Windows Hybrid Zapret domain direct rule after Rule 0, rules=%+v", rules)
			}
		}
	}

	// Verify Android DirectAntiDPI outbound and direct domain routing.
	if opts.Platform == PlatformAndroid && opts.Settings.DirectAntiDPI {
		if res.UtilityTags.DirectAntiDPI == "" {
			t.Fatal("expected DirectAntiDPI utility tag allocated on Android")
		}
		antiDPIOb := findOutbound(outbounds, res.UtilityTags.DirectAntiDPI)
		if antiDPIOb == nil || !isAntiDPIFreedomOutbound(antiDPIOb) {
			t.Fatalf("expected freedom+finalmask outbound %q, got %+v", res.UtilityTags.DirectAntiDPI, antiDPIOb)
		}
		if opts.Settings.RUServicesDirect {
			foundRU := false
			for i := 1; i < len(rules); i++ {
				r := asMap(rules[i])
				if asString(r["outboundTag"]) == res.UtilityTags.DirectAntiDPI &&
					sliceContainsAllStrings(asSlice(r["domain"]), "domain:gosuslugi.ru", "domain:sberbank.ru", "domain:vk.com") {
					foundRU = true
					break
				}
			}
			if !foundRU {
				t.Fatalf("expected RUServicesDirect rule routed via %q, rules=%+v", res.UtilityTags.DirectAntiDPI, rules)
			}
		}
	}
}

func TestGolden_Fixture01_PoolBalancer(t *testing.T) {
	rawItems := loadFixtureArray(t, "01-pool-balancer.json")
	if len(rawItems) == 0 {
		t.Fatal("fixture 01 is empty")
	}

	for _, tc := range goldenPlatforms(t) {
		t.Run(tc.name, func(t *testing.T) {
			fake := libxray.NewFakeAdapter()
			res, err := PatchJSON(rawItems[0], fake, tc.opts)
			if err != nil {
				t.Fatalf("PatchJSON failed: %v", err)
			}

			if _, hasMeta := res.Config["meta"]; hasMeta {
				t.Fatal("expected meta stripped")
			}
			if _, hasRemarks := res.Config["remarks"]; hasRemarks {
				t.Fatal("expected remarks stripped")
			}
			logCfg := asMap(res.Config["log"])
			if logCfg["loglevel"] != "warning" || logCfg["dnsLog"] != false {
				t.Fatalf("expected loglevel=warning, dnsLog=false, got %+v", logCfg)
			}

			// Policy levels preserved + stats enabled.
			policy := asMap(res.Config["policy"])
			level0 := asMap(asMap(policy["levels"])["0"])
			if level0["handshake"] != float64(4) || level0["connIdle"] != float64(100) {
				t.Fatalf("expected policy.levels.0 preserved, got %+v", level0)
			}
			if asMap(policy["system"])["statsInboundUplink"] != true {
				t.Fatalf("expected policy.system stats enabled, got %+v", policy["system"])
			}

			// Balancer & burstObservatory preserved.
			routing := asMap(res.Config["routing"])
			balancers := asSlice(routing["balancers"])
			if len(balancers) != 1 || asString(asMap(balancers[0])["tag"]) != "auto-pool" {
				t.Fatalf("expected auto-pool balancer preserved, got %+v", balancers)
			}
			obs := asMap(res.Config["burstObservatory"])
			if obs == nil || len(asSlice(obs["subjectSelector"])) != 2 {
				t.Fatalf("expected burstObservatory preserved, got %+v", obs)
			}

			// Fixed 10808/10809 inbounds removed.
			for _, item := range asSlice(res.Config["inbounds"]) {
				inb := asMap(item)
				if p, ok := extractPortValue(inb["port"]); ok && (p == 10808 || p == 10809) {
					t.Fatalf("forbidden port %d remained in inbounds: %+v", p, inb)
				}
			}

			// Rule 0 ahead of process rules.
			rules := asSlice(routing["rules"])
			if !isStrictAPIGuardRule(asMap(rules[0]), APITag) {
				t.Fatalf("expected rules[0] API Guard, got %+v", rules[0])
			}

			assertPlatformPatchedOutput(t, tc.opts, res)
			if tc.opts.Platform == PlatformAndroid && tc.opts.Settings.DirectAntiDPI {
				foundRewrittenProviderRule := false
				for _, item := range rules {
					r := asMap(item)
					if stringSlicesEqual(asSlice(r["domain"]), []string{"domain:gosuslugi.ru"}) {
						if asString(r["outboundTag"]) != res.UtilityTags.DirectAntiDPI {
							t.Fatalf("expected fixture 01 domain:gosuslugi.ru routed to %q, got %+v", res.UtilityTags.DirectAntiDPI, r)
						}
						foundRewrittenProviderRule = true
					}
				}
				if !foundRewrittenProviderRule {
					t.Fatalf("expected rewritten fixture 01 domain:gosuslugi.ru rule -> %q, rules=%+v", res.UtilityTags.DirectAntiDPI, rules)
				}
			}

			assertTrimmedAndTestXray(t, res.Config)

			for _, nodeTag := range []string{"wifi-fi-01", "lte-fi-02"} {
				probe, err := BuildProbeConfig(res.Config, nodeTag)
				if err != nil {
					t.Fatalf("BuildProbeConfig(%s) failed: %v", nodeTag, err)
				}
				if len(probe) != 1 {
					t.Fatalf("expected probeConfig to contain only outbounds, got %+v", probe)
				}
				probeObs := asSlice(probe["outbounds"])
				if len(probeObs) != 1 || asString(asMap(probeObs[0])["tag"]) != nodeTag {
					t.Fatalf("unexpected probe outbounds for %s: %+v", nodeTag, probeObs)
				}
			}
		})
	}
}

func TestGolden_Fixture02_SingleXHTTPFinalmask(t *testing.T) {
	rawItems := loadFixtureArray(t, "02-single-xhttp-finalmask.json")
	if len(rawItems) == 0 {
		t.Fatal("fixture 02 is empty")
	}

	for _, tc := range goldenPlatforms(t) {
		t.Run(tc.name, func(t *testing.T) {
			fake := libxray.NewFakeAdapter()
			res, err := PatchJSON(rawItems[0], fake, tc.opts)
			if err != nil {
				t.Fatalf("PatchJSON failed: %v", err)
			}

			obs := asSlice(res.Config["outbounds"])
			proxyOb := asMap(obs[0])
			if asString(proxyOb["tag"]) != "proxy-de-xhttp" {
				t.Fatalf("expected outbounds[0]=proxy-de-xhttp, got %+v", proxyOb["tag"])
			}
			mux := asMap(proxyOb["mux"])
			if mux["enabled"] != false || mux["concurrency"] != float64(-1) {
				t.Fatalf("expected mux preserved, got %+v", mux)
			}
			stream := asMap(proxyOb["streamSettings"])
			if asMap(stream["xhttpSettings"])["path"] != "/xhttp-stream" {
				t.Fatalf("expected xhttpSettings preserved, got %+v", stream["xhttpSettings"])
			}
			sockopt := asMap(stream["sockopt"])
			if sockopt["tcpFastOpen"] != true || sockopt["mark"] != float64(255) {
				t.Fatalf("expected sockopt preserved, got %+v", sockopt)
			}
			if tc.opts.Platform == PlatformWindows && !tc.opts.Settings.SystemProxyOnly {
				if sockopt["domainStrategy"] != "UseIP" {
					t.Fatalf("expected UseIP on Windows TUN, got %+v", sockopt)
				}
			}
			tcpMask := asMap(asSlice(asMap(stream["finalmask"])["tcp"])[0])
			maskSettings := asMap(tcpMask["settings"])
			if len(asSlice(maskSettings["lengths"])) != 2 || len(asSlice(maskSettings["delays"])) != 2 || maskSettings["maxSplit"] != "2-4" {
				t.Fatalf("expected finalmask lengths/delays/maxSplit preserved, got %+v", maskSettings)
			}

			assertPlatformPatchedOutput(t, tc.opts, res)
			assertTrimmedAndTestXray(t, res.Config)

			probe, err := BuildProbeConfig(res.Config, "proxy-de-xhttp")
			if err != nil {
				t.Fatalf("BuildProbeConfig failed: %v", err)
			}
			if len(asSlice(probe["outbounds"])) != 1 {
				t.Fatalf("expected 1 outbound in probeConfig, got %+v", probe["outbounds"])
			}
		})
	}
}

func TestGolden_Fixture03_SingleGRPCDialerProxy(t *testing.T) {
	rawItems := loadFixtureArray(t, "03-single-grpc-dialerproxy.json")
	if len(rawItems) == 0 {
		t.Fatal("fixture 03 is empty")
	}

	for _, tc := range goldenPlatforms(t) {
		t.Run(tc.name, func(t *testing.T) {
			fake := libxray.NewFakeAdapter()
			res, err := PatchJSON(rawItems[0], fake, tc.opts)
			if err != nil {
				t.Fatalf("PatchJSON failed: %v", err)
			}

			routing := asMap(res.Config["routing"])
			if routing == nil || routing["domainStrategy"] != "AsIs" {
				t.Fatalf("expected missing routing initialized with domainStrategy=AsIs, got %+v", routing)
			}
			rules := asSlice(routing["rules"])
			if len(rules) == 0 || !isStrictAPIGuardRule(asMap(rules[0]), APITag) {
				t.Fatalf("expected Rule 0 API Guard initialized, got %+v", rules)
			}

			exitOb := asMap(asSlice(res.Config["outbounds"])[0])
			stream := asMap(exitOb["streamSettings"])
			grpc := asMap(stream["grpcSettings"])
			if grpc["serviceName"] != "tunnel-grpc" || grpc["multiMode"] != true {
				t.Fatalf("expected grpcSettings preserved, got %+v", grpc)
			}
			if asMap(stream["sockopt"])["dialerProxy"] != "relay-se-01" {
				t.Fatalf("expected dialerProxy preserved, got %+v", stream["sockopt"])
			}

			assertPlatformPatchedOutput(t, tc.opts, res)
			assertTrimmedAndTestXray(t, res.Config)

			probe, err := BuildProbeConfig(res.Config, "exit-nl-grpc")
			if err != nil {
				t.Fatalf("BuildProbeConfig failed: %v", err)
			}
			chain := asSlice(probe["outbounds"])
			if len(chain) != 2 || asString(asMap(chain[0])["tag"]) != "exit-nl-grpc" || asString(asMap(chain[1])["tag"]) != "relay-se-01" {
				t.Fatalf("expected 2-hop probe chain [exit-nl-grpc, relay-se-01], got %+v", chain)
			}
		})
	}
}

func TestGolden_Fixture04_StubProviderAllRejected(t *testing.T) {
	rawItems := loadFixtureArray(t, "04-stub-provider.json")
	if len(rawItems) != 3 {
		t.Fatalf("expected 3 entries in fixture 04, got %d", len(rawItems))
	}

	for i, rawJSON := range rawItems {
		fake := libxray.NewFakeAdapter()
		_, err := PatchJSON(rawJSON, fake, Options{Platform: PlatformWindows})
		if !IsConfigInvalid(err) {
			t.Fatalf("fixture 04[%d]: expected ConfigInvalidError from PatchJSON, got %v", i, err)
		}
		var ciErr *ConfigInvalidError
		if !errors.As(err, &ciErr) || ciErr.Reason() != rpc.ReasonConfigInvalid {
			t.Fatalf("fixture 04[%d]: expected reason %q, got %v", i, rpc.ReasonConfigInvalid, err)
		}

		var rawMap map[string]any
		if unmarshalErr := json.Unmarshal(rawJSON, &rawMap); unmarshalErr != nil {
			t.Fatalf("fixture 04[%d]: unmarshal failed: %v", i, unmarshalErr)
		}
		if _, err := Patch(rawMap, fake, Options{Platform: PlatformAndroid, TunFD: 12}); !IsConfigInvalid(err) {
			t.Fatalf("fixture 04[%d]: expected ConfigInvalidError from Patch, got %v", i, err)
		}
	}
}

func TestGolden_RealSub01_ShareLinksDecoded(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "fixtures", "real-sub-01-b64.txt")
	b64Bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read real-sub-01-b64.txt: %v", err)
	}

	fake := libxray.NewFakeAdapter()
	decodedJSON, err := fake.ConvertShareLinksToXrayJSON(string(b64Bytes))
	if err != nil {
		t.Fatalf("ConvertShareLinksToXrayJSON failed: %v", err)
	}

	var decodedMap map[string]any
	if err := json.Unmarshal([]byte(decodedJSON), &decodedMap); err != nil {
		t.Fatalf("unmarshal decoded share-link json: %v", err)
	}
	rawOutbounds := asSlice(decodedMap["outbounds"])
	if len(rawOutbounds) < 20 {
		t.Fatalf("expected >= 20 decoded outbounds from real-sub-01-b64.txt, got %d", len(rawOutbounds))
	}

	for _, tc := range goldenPlatforms(t) {
		t.Run(tc.name, func(t *testing.T) {
			res, err := PatchJSON([]byte(decodedJSON), fake, tc.opts)
			if err != nil {
				t.Fatalf("PatchJSON(real-sub-01) failed: %v", err)
			}
			if err := ValidatePatched(res.Config); err != nil {
				t.Fatalf("ValidatePatched failed: %v", err)
			}

			patchedOutbounds := asSlice(res.Config["outbounds"])
			if len(patchedOutbounds) < len(rawOutbounds) {
				t.Fatalf("expected patched outbounds >= %d, got %d", len(rawOutbounds), len(patchedOutbounds))
			}
			for i, rawOb := range rawOutbounds {
				wantTag := asString(asMap(rawOb)["tag"])
				gotTag := asString(asMap(patchedOutbounds[i])["tag"])
				if wantTag != gotTag {
					t.Fatalf("outbound[%d] tag order mismatch: want %q, got %q", i, wantTag, gotTag)
				}
			}

			assertPlatformPatchedOutput(t, tc.opts, res)
			assertTrimmedAndTestXray(t, res.Config)

			firstTag := asString(asMap(rawOutbounds[0])["tag"])
			probe, err := BuildProbeConfig(res.Config, firstTag)
			if err != nil {
				t.Fatalf("BuildProbeConfig(%q) failed: %v", firstTag, err)
			}
			if len(asSlice(probe["outbounds"])) != 1 {
				t.Fatalf("expected 1 outbound in probeConfig for %q, got %+v", firstTag, probe["outbounds"])
			}

			if tc.opts.Platform == PlatformWindows && tc.opts.Settings.PerAppMode == rpc.PerAppProxyModeOn {
				rules := asSlice(asMap(res.Config["routing"])["rules"])
				for _, item := range rules {
					r := asMap(item)
					if slices.Contains(asSlice(r["inboundTag"]), any(ProbeInboundTag)) {
						t.Fatalf("probe-in must never be targeted in routing rules: %+v", r)
					}
				}
			}
			if tc.opts.Platform == PlatformAndroid && tc.opts.Settings.DirectAntiDPI {
				if !strings.Contains(res.UtilityTags.DirectAntiDPI, DefaultDirectAntiDPITag) {
					t.Fatalf("expected DirectAntiDPI tag allocated on Android, got %q", res.UtilityTags.DirectAntiDPI)
				}
			}
		})
	}
}
