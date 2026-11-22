package patcher

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
	"pgregory.net/rapid"
)

func genSafeTag(prefix string) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		n := rapid.IntRange(1, 9999).Draw(t, "tag_num")
		return fmt.Sprintf("%s-%d", prefix, n)
	})
}

func genProxyOutbound(t *rapid.T, tag string, dialerProxy string) map[string]any {
	proto := rapid.SampledFrom([]string{"vless", "vmess", "trojan"}).Draw(t, "proto")
	network := rapid.SampledFrom([]string{"tcp", "xhttp", "grpc", "ws"}).Draw(t, "network")
	port := rapid.IntRange(443, 65000).Draw(t, "port")
	addr := fmt.Sprintf("node-%d.example.invalid", rapid.IntRange(1, 99).Draw(t, "host_idx"))
	uuid := fmt.Sprintf("11111111-2222-4000-8000-%012d", rapid.IntRange(1, 999999).Draw(t, "uuid_idx"))

	sockopt := map[string]any{
		"tcpFastOpen": rapid.Bool().Draw(t, "tfo"),
		"mark":        float64(rapid.IntRange(1, 255).Draw(t, "mark")),
	}
	if dialerProxy != "" {
		sockopt["dialerProxy"] = dialerProxy
	}

	stream := map[string]any{
		"network":  network,
		"security": "reality",
		"sockopt":  sockopt,
	}

	switch network {
	case "xhttp":
		xhttp := map[string]any{
			"host": "cdn.example.invalid",
			"path": "/xhttp-path",
			"mode": rapid.SampledFrom([]string{"auto", "stream-one", "packet-up"}).Draw(t, "xhttp_mode"),
		}
		if rapid.Bool().Draw(t, "has_download_settings") {
			xhttp["downloadSettings"] = map[string]any{
				"address": "dl.example.invalid",
				"port":    443,
				"network": "xhttp",
			}
		}
		stream["xhttpSettings"] = xhttp
	case "grpc":
		stream["grpcSettings"] = map[string]any{
			"serviceName": "grpc-svc",
			"multiMode":   rapid.Bool().Draw(t, "grpc_multimode"),
		}
	}

	if rapid.Bool().Draw(t, "has_finalmask") {
		stream["finalmask"] = map[string]any{
			"tcp": []any{
				map[string]any{
					"type": "fragment",
					"settings": map[string]any{
						"packets":  "tlshello",
						"lengths":  []any{"10-20", "30-40"},
						"delays":   []any{"5-10", "15-20"},
						"maxSplit": "2-4",
					},
				},
			},
		}
	}

	ob := map[string]any{
		"tag":      tag,
		"protocol": proto,
		"settings": map[string]any{
			"vnext": []any{
				map[string]any{
					"address": addr,
					"port":    float64(port),
					"users": []any{
						map[string]any{
							"id":         uuid,
							"encryption": "none",
						},
					},
				},
			},
		},
		"streamSettings": stream,
	}

	if rapid.Bool().Draw(t, "has_mux") {
		ob["mux"] = map[string]any{
			"enabled":     rapid.Bool().Draw(t, "mux_enabled"),
			"concurrency": float64(rapid.SampledFrom([]int{-1, 4, 8}).Draw(t, "mux_concurrency")),
		}
	}

	return ob
}

type propertyOutboundPlan struct {
	tag     string
	isProxy bool
	proto   string
	hasMask bool
}

func genRandomizedConfig(t *rapid.T) (map[string]any, []string, map[string]map[string]any) {
	primaryTag := genSafeTag("primary").Draw(t, "primary_tag")

	// Build extra outbounds, intentionally including colliding utility tag names.
	extraCount := rapid.IntRange(0, 6).Draw(t, "extra_count")
	collisionPool := []string{
		"direct",
		"block",
		"dns-out",
		"direct-antidpi",
		"gungnir-direct-antidpi",
		"gungnir-direct",
		"gungnir-direct-antidpi-1",
	}

	usedTags := map[string]bool{primaryTag: true}
	proxyTags := []string{primaryTag}
	allTags := []string{primaryTag}
	outbounds := make([]any, 0, 1+extraCount)

	// Decide tags first so dialerProxy chains remain strictly acyclic (forward references only).
	plans := []propertyOutboundPlan{{tag: primaryTag, isProxy: true}}
	if rapid.Bool().Draw(t, "force_antidpi_double_collision") {
		for _, forcedTag := range []string{DefaultDirectAntiDPITag, "gungnir-" + DefaultDirectAntiDPITag} {
			usedTags[forcedTag] = true
			allTags = append(allTags, forcedTag)
			plans = append(plans, propertyOutboundPlan{tag: forcedTag, proto: "freedom"})
		}
	}
	for i := 0; i < extraCount; i++ {
		var tag string
		if rapid.Bool().Draw(t, fmt.Sprintf("use_collision_%d", i)) {
			candidate := rapid.SampledFrom(collisionPool).Draw(t, fmt.Sprintf("col_tag_%d", i))
			if !usedTags[candidate] {
				tag = candidate
			}
		}
		if tag == "" {
			for {
				candidate := fmt.Sprintf("node-%d-%d", i, rapid.IntRange(1, 9999).Draw(t, fmt.Sprintf("node_num_%d", i)))
				if !usedTags[candidate] {
					tag = candidate
					break
				}
			}
		}
		usedTags[tag] = true
		allTags = append(allTags, tag)

		kind := rapid.SampledFrom([]string{"proxy", "freedom_plain", "freedom_mask", "blackhole", "dns"}).Draw(t, fmt.Sprintf("kind_%d", i))
		switch kind {
		case "proxy":
			plans = append(plans, propertyOutboundPlan{tag: tag, isProxy: true})
			proxyTags = append(proxyTags, tag)
		case "freedom_plain":
			plans = append(plans, propertyOutboundPlan{tag: tag, proto: "freedom"})
		case "freedom_mask":
			plans = append(plans, propertyOutboundPlan{tag: tag, proto: "freedom", hasMask: true})
		case "blackhole":
			plans = append(plans, propertyOutboundPlan{tag: tag, proto: "blackhole"})
		case "dns":
			plans = append(plans, propertyOutboundPlan{tag: tag, proto: "dns"})
		}
	}

	origTransportByTag := make(map[string]map[string]any, len(plans))
	for idx, p := range plans {
		if p.isProxy {
			dialer := ""
			// Only point to a strictly later unique outbound so dialerProxy chains cannot cycle.
			if idx+1 < len(plans) && rapid.Bool().Draw(t, fmt.Sprintf("has_dialer_%d", idx)) {
				nextIdx := rapid.IntRange(idx+1, len(plans)-1).Draw(t, fmt.Sprintf("dialer_target_%d", idx))
				dialer = plans[nextIdx].tag
			}
			ob := genProxyOutbound(t, p.tag, dialer)
			outbounds = append(outbounds, ob)
			origTransportByTag[p.tag] = DeepCloneMap(ob)
			continue
		}
		ob := map[string]any{
			"tag":      p.tag,
			"protocol": p.proto,
		}
		if p.hasMask {
			ob["streamSettings"] = map[string]any{
				"finalmask": map[string]any{
					"tcp": []any{
						map[string]any{"type": "fragment", "settings": map[string]any{"packets": "tlshello"}},
					},
				},
			}
		}
		outbounds = append(outbounds, ob)
		origTransportByTag[p.tag] = DeepCloneMap(ob)
	}

	cfg := map[string]any{
		"remarks": "Property Test Server",
		"meta":    map[string]any{"serverDescription": "generated"},
		"log": map[string]any{
			"loglevel": "debug",
			"dnsLog":   true,
			"access":   "/tmp/untrusted.log",
		},
		"inbounds": []any{
			map[string]any{"tag": "socks-in", "listen": "0.0.0.0", "port": float64(10808), "protocol": "socks"},
			map[string]any{"tag": "http-in", "listen": "127.0.0.1", "port": float64(10809), "protocol": "http"},
		},
		"policy": map[string]any{
			"levels": map[string]any{
				"0": map[string]any{"handshake": float64(4), "connIdle": float64(120)},
			},
		},
		"outbounds": outbounds,
	}

	if rapid.Bool().Draw(t, "has_observatory") {
		sel := []any{rapid.SampledFrom(allTags).Draw(t, "obs_sel")}
		cfg["burstObservatory"] = map[string]any{
			"subjectSelector": sel,
		}
	}

	if rapid.Bool().Draw(t, "has_routing") {
		routing := map[string]any{
			"domainStrategy": rapid.SampledFrom([]string{"AsIs", "IPIfNonMatch", "IPOnDemand"}).Draw(t, "dom_strat"),
		}
		var balancerTag string
		if len(proxyTags) > 0 && rapid.Bool().Draw(t, "has_balancer") {
			balancerTag = "pool-bal"
			routing["balancers"] = []any{
				map[string]any{
					"tag":         balancerTag,
					"selector":    []any{proxyTags[0]},
					"fallbackTag": proxyTags[0],
				},
			}
		}
		if rapid.Bool().Draw(t, "has_provider_rules") {
			rules := make([]any, 0, 3)
			rules = append(rules, map[string]any{
				"type":        "field",
				"domain":      []any{"domain:provider-rule.example"},
				"outboundTag": rapid.SampledFrom(allTags).Draw(t, "rule_out"),
			})
			if rapid.Bool().Draw(t, "has_provider_process_rule") {
				rules = append(rules, map[string]any{
					"type":        "field",
					"process":     []any{"provider-app.exe"},
					"outboundTag": rapid.SampledFrom(allTags).Draw(t, "proc_rule_out"),
				})
			}
			if balancerTag != "" {
				rules = append(rules, map[string]any{
					"type":        "field",
					"network":     "tcp,udp",
					"balancerTag": balancerTag,
				})
			}
			routing["rules"] = rules
		}
		cfg["routing"] = routing
	}

	return cfg, plansTags(plans), origTransportByTag
}

func plansTags(plans []propertyOutboundPlan) []string {
	out := make([]string, len(plans))
	for i, p := range plans {
		out[i] = p.tag
	}
	return out
}

func genOptions(t *rapid.T, fixedPorts *AllocatedPorts, fixedCreds *ProbeCredentials) Options {
	platform := rapid.SampledFrom([]Platform{PlatformWindows, PlatformAndroid}).Draw(t, "platform")
	mode := rapid.SampledFrom([]rpc.OperationMode{rpc.OperationModeVPN, rpc.OperationModeHybrid}).Draw(t, "mode")
	sysProxy := false
	if platform == PlatformWindows {
		sysProxy = rapid.Bool().Draw(t, "sys_proxy_only")
	}
	perAppMode := rapid.SampledFrom([]rpc.PerAppProxyMode{
		rpc.PerAppProxyModeOff,
		rpc.PerAppProxyModeOn,
		rpc.PerAppProxyModeBypass,
	}).Draw(t, "per_app_mode")

	var perAppList []string
	if perAppMode != rpc.PerAppProxyModeOff && rapid.Bool().Draw(t, "has_per_app_list") {
		perAppList = []string{"steam.exe", `C:\Games\Launcher\`}
	}

	var domainRules []rpc.DomainRule
	if rapid.Bool().Draw(t, "has_domain_rules") {
		domainRules = []rpc.DomainRule{
			{Pattern: "direct.example", Action: rpc.DomainRuleActionDirect},
			{Pattern: "proxy.example", Action: rpc.DomainRuleActionProxy},
			{Pattern: "block.example", Action: rpc.DomainRuleActionBlock},
		}
	}

	var portsPtr *AllocatedPorts
	if fixedPorts != nil {
		p := *fixedPorts
		if !sysProxy {
			p.SystemProxy = 0
		}
		portsPtr = &p
	}

	return Options{
		Platform:         platform,
		Mode:             mode,
		TunFD:            rapid.IntRange(10, 500).Draw(t, "tun_fd"),
		AndroidInterface: "wlan0",
		Ports:            portsPtr,
		ProbeAuth:        fixedCreds,
		Settings: rpc.Settings{
			Mode:              mode,
			SystemProxyOnly:   sysProxy,
			PerAppMode:        perAppMode,
			PerAppList:        perAppList,
			DomainRules:       domainRules,
			IPv6Policy:        rapid.SampledFrom([]rpc.Ipv6Policy{rpc.Ipv6PolicyBlock, rpc.Ipv6PolicyAllow, rpc.Ipv6PolicyTun}).Draw(t, "ipv6"),
			DirectAntiDPI:     rapid.Bool().Draw(t, "direct_antidpi"),
			AllowLAN:          rapid.Bool().Draw(t, "allow_lan"),
			RUServicesDirect:  rapid.Bool().Draw(t, "ru_direct"),
			UseProviderRules:  rapid.Bool().Draw(t, "use_provider_rules"),
			ZapretUserDomains: []string{"custom-dpi.example"},
		},
	}
}

func assertListenLoopbackNoForbiddenPort(t *rapid.T, field, listen string) {
	t.Helper()
	host, portStr, err := net.SplitHostPort(listen)
	if err != nil {
		t.Fatalf("%s invalid host:port %q: %v", field, listen, err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("%s must bind to 127.0.0.1, got %q", field, host)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		t.Fatalf("%s invalid port %q", field, portStr)
	}
	if port == ReservedPortSocks || port == ReservedPortHTTP {
		t.Fatalf("%s used forbidden port %d", field, port)
	}
}

func assertTransportPreserved(t *rapid.T, orig, patched map[string]any, expectUseIP bool) {
	t.Helper()
	if asString(orig["tag"]) != asString(patched["tag"]) {
		t.Fatalf("outbound tag changed: %q -> %q", orig["tag"], patched["tag"])
	}
	if origMux, ok := orig["mux"]; ok {
		eq, err := CanonicalEqual(origMux, patched["mux"])
		if err != nil || !eq {
			t.Fatalf("mux not preserved (err=%v): orig=%+v patched=%+v", err, origMux, patched["mux"])
		}
	}

	origStream := asMap(orig["streamSettings"])
	if origStream == nil {
		return
	}
	patchedStream := asMap(patched["streamSettings"])
	if patchedStream == nil {
		t.Fatalf("streamSettings disappeared on %q", orig["tag"])
	}

	for _, key := range []string{"finalmask", "xhttpSettings", "grpcSettings"} {
		if v, exists := origStream[key]; exists {
			eq, err := CanonicalEqual(v, patchedStream[key])
			if err != nil || !eq {
				t.Fatalf("%s not preserved on %q (err=%v)", key, orig["tag"], err)
			}
		}
	}

	if origSock := asMap(origStream["sockopt"]); origSock != nil {
		patchedSock := asMap(patchedStream["sockopt"])
		if patchedSock == nil {
			t.Fatalf("sockopt disappeared on %q", orig["tag"])
		}
		for k, v := range origSock {
			if expectUseIP && k == "domainStrategy" {
				continue
			}
			eq, err := CanonicalEqual(v, patchedSock[k])
			if err != nil || !eq {
				t.Fatalf("sockopt.%s not preserved on %q (err=%v)", k, orig["tag"], err)
			}
		}
		if expectUseIP && patchedSock["domainStrategy"] != "UseIP" {
			t.Fatalf("expected sockopt.domainStrategy=UseIP on %q, got %+v", orig["tag"], patchedSock)
		}
	}
}

func TestProperty_PatchInvariants_Rapid(t *testing.T) {
	fixedPorts := AllocatedPorts{
		Probe:       28101,
		Metrics:     28102,
		API:         28103,
		SystemProxy: 28104,
	}
	fixedCreds := ProbeCredentials{
		Username: "rapid-user",
		Password: "rapid-password",
	}

	rapid.Check(t, func(t *rapid.T) {
		raw, expectedTags, origByTag := genRandomizedConfig(t)
		rawSnapshot := DeepCloneMap(raw)
		opts := genOptions(t, &fixedPorts, &fixedCreds)

		res1, err := Patch(raw, nil, opts)
		if err != nil {
			t.Fatalf("first Patch failed: %v", err)
		}

		// (c) Input must never be mutated.
		unchanged, err := CanonicalEqual(rawSnapshot, raw)
		if err != nil || !unchanged {
			t.Fatalf("Patch mutated input raw map (err=%v)", err)
		}

		// (b) Strict idempotency: patch(patch(x)) == patch(x).
		res2, err := Patch(res1.Config, nil, opts)
		if err != nil {
			t.Fatalf("second Patch failed: %v", err)
		}
		eqCfg, err := CanonicalEqual(res1.Config, res2.Config)
		if err != nil || !eqCfg {
			b1, _ := CanonicalJSON(res1.Config)
			b2, _ := CanonicalJSON(res2.Config)
			t.Fatalf("Patch not idempotent (err=%v):\nfirst:  %s\nsecond: %s", err, b1, b2)
		}
		eqTest, err := CanonicalEqual(res1.TestXrayConfig, res2.TestXrayConfig)
		if err != nil || !eqTest {
			t.Fatalf("TestXrayConfig not idempotent (err=%v)", err)
		}

		// (a) Rule 0 API Guard at routing.rules[0] ahead of every process rule.
		rules := asSlice(asMap(res1.Config["routing"])["rules"])
		if len(rules) == 0 || !isStrictAPIGuardRule(asMap(rules[0]), APITag) {
			t.Fatalf("routing.rules[0] must be strict API Guard, got %+v", rules)
		}
		for i, item := range rules {
			r := asMap(item)
			if i == 0 && len(asSlice(r["process"])) > 0 {
				t.Fatalf("process rule at index 0 ahead of API Guard: %+v", r)
			}
			// (f) In PerAppProxyModeOn, no rule routes probe-in to direct or hijacks probe-in.
			if opts.Settings.PerAppMode == rpc.PerAppProxyModeOn {
				for _, inTag := range asSlice(r["inboundTag"]) {
					if strings.EqualFold(strings.TrimSpace(asString(inTag)), ProbeInboundTag) {
						t.Fatalf("probe-in matched in routing.rules[%d] under PerAppProxyModeOn: %+v", i, r)
					}
				}
				if isUnscopedDirectCatchAll(r, res1.UtilityTags.Direct) {
					t.Fatalf("unscoped catch-all rule in routing.rules[%d] routes probe-in to direct under PerAppProxyModeOn: %+v", i, r)
				}
			}
		}
		if opts.Platform == PlatformWindows && opts.Settings.PerAppMode == rpc.PerAppProxyModeOn {
			wantUserIn := TunInboundTag
			if opts.Settings.SystemProxyOnly {
				wantUserIn = SystemProxyInboundTag
			}
			foundCatchAll := false
			for _, item := range rules {
				r := asMap(item)
				if hasExactKeys(r, "type", "inboundTag", "outboundTag") &&
					asString(r["outboundTag"]) == res1.UtilityTags.Direct &&
					isSingleStringSlice(asSlice(r["inboundTag"]), wantUserIn) {
					foundCatchAll = true
					break
				}
			}
			if !foundCatchAll {
				t.Fatalf("expected PerAppProxyModeOn catch-all scoped to %q, rules=%+v", wantUserIn, rules)
			}
		}

		// (c) Outbounds order, tags, mux, sockopt, finalmask, xhttpSettings, grpcSettings preserved.
		patchedOutbounds := asSlice(res1.Config["outbounds"])
		if len(patchedOutbounds) < len(expectedTags) {
			t.Fatalf("patched outbounds shorter than input: %d < %d", len(patchedOutbounds), len(expectedTags))
		}
		useIP := opts.Platform == PlatformWindows && !opts.Settings.SystemProxyOnly
		for i, wantTag := range expectedTags {
			gotOb := asMap(patchedOutbounds[i])
			origOb := origByTag[wantTag]
			assertTransportPreserved(t, origOb, gotOb, useIP && isProxyOutbound(origOb))
		}

		// (d) ValidatePatched passes and BuildTestXrayCopy strips tun, api, metrics.
		if err := ValidatePatched(res1.Config); err != nil {
			t.Fatalf("ValidatePatched failed: %v", err)
		}
		probeCfg, err := BuildProbeConfig(res1.Config, expectedTags[0])
		if err != nil {
			t.Fatalf("BuildProbeConfig(%q) failed: %v", expectedTags[0], err)
		}
		if len(probeCfg) != 1 || len(asSlice(probeCfg["outbounds"])) == 0 {
			t.Fatalf("invalid probeCfg for %q: %+v", expectedTags[0], probeCfg)
		}
		if _, hasAPI := res1.TestXrayConfig["api"]; hasAPI {
			t.Fatal("TestXrayConfig must not contain api")
		}
		if _, hasMetrics := res1.TestXrayConfig["metrics"]; hasMetrics {
			t.Fatal("TestXrayConfig must not contain metrics")
		}
		if envMap := asMap(res1.TestXrayConfig["env"]); envMap != nil {
			if _, hasTunFD := envMap["xray.tun.fd"]; hasTunFD {
				t.Fatal("TestXrayConfig must not contain env[xray.tun.fd]")
			}
		}
		for _, item := range asSlice(res1.TestXrayConfig["inbounds"]) {
			if isTunInbound(asMap(item)) {
				t.Fatalf("TestXrayConfig must not contain tun inbound: %+v", item)
			}
		}
		if testRouting := asMap(res1.TestXrayConfig["routing"]); testRouting != nil {
			for idx, item := range asSlice(testRouting["rules"]) {
				if isAPIRoutingRule(asMap(item)) {
					t.Fatalf("TestXrayConfig must not contain API routing rule at index %d: %+v", idx, item)
				}
			}
		}

		// (e) No 10808/10809 and strict 127.0.0.1 listeners.
		assertListenLoopbackNoForbiddenPort(t, "api.listen", asString(asMap(res1.Config["api"])["listen"]))
		assertListenLoopbackNoForbiddenPort(t, "metrics.listen", asString(asMap(res1.Config["metrics"])["listen"]))
		for i, item := range asSlice(res1.Config["inbounds"]) {
			inb := asMap(item)
			if isTunInbound(inb) {
				continue
			}
			if asString(inb["listen"]) != "127.0.0.1" {
				t.Fatalf("inbounds[%d] must listen on 127.0.0.1, got %+v", i, inb)
			}
			p, ok := extractPortValue(inb["port"])
			if !ok || p == ReservedPortSocks || p == ReservedPortHTTP || p <= 0 {
				t.Fatalf("inbounds[%d] invalid/forbidden port: %+v", i, inb)
			}
		}
	})
}

func TestProperty_DynamicPortAllocationAndRunTestXray_Rapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw, _, _ := genRandomizedConfig(t)
		opts := genOptions(t, nil, nil)
		fake := libxray.NewFakeAdapter()

		res, err := Patch(raw, fake, opts)
		if err != nil {
			t.Fatalf("Patch with FakeAdapter port allocation failed: %v", err)
		}
		if res.Ports.Probe == ReservedPortSocks || res.Ports.Probe == ReservedPortHTTP ||
			res.Ports.Metrics == ReservedPortSocks || res.Ports.Metrics == ReservedPortHTTP ||
			res.Ports.API == ReservedPortSocks || res.Ports.API == ReservedPortHTTP ||
			res.Ports.SystemProxy == ReservedPortSocks || res.Ports.SystemProxy == ReservedPortHTTP {
			t.Fatalf("allocated forbidden port 10808/10809: %+v", res.Ports)
		}
		assertListenLoopbackNoForbiddenPort(t, "api.listen", asString(asMap(res.Config["api"])["listen"]))
		assertListenLoopbackNoForbiddenPort(t, "metrics.listen", asString(asMap(res.Config["metrics"])["listen"]))
		if err := RunTestXray(fake, res.Config); err != nil {
			t.Fatalf("RunTestXray failed: %v", err)
		}
		fake.Running = true
		if err := RunTestXray(fake, res.Config); !errors.Is(err, ErrLifecycleLocked) {
			t.Fatalf("expected ErrLifecycleLocked, got %v", err)
		}
	})
}
