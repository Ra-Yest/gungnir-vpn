package patcher

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func loadFixtureObject(t *testing.T, name string, index int) map[string]any {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "fixtures", name)
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var arr []map[string]any
	if err := json.Unmarshal(rawBytes, &arr); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	if index < 0 || index >= len(arr) {
		t.Fatalf("fixture %s index %d out of range (%d)", name, index, len(arr))
	}
	return arr[index]
}

func TestAllocatePorts_SingleCallAndExclusions(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	var calls int
	var gotCount int
	var gotExclude []int

	fake.GetFreePortsFn = func(count int, excludePorts []int) ([]int, error) {
		calls++
		gotCount = count
		gotExclude = append([]int(nil), excludePorts...)
		if count == 3 {
			return []int{21001, 21002, 21003}, nil
		}
		return []int{21001, 21002, 21003, 21004}, nil
	}

	ports, err := AllocatePorts(fake, []int{30001, 10808, 30002}, false)
	if err != nil {
		t.Fatalf("AllocatePorts failed: %v", err)
	}
	if calls != 1 || gotCount != 3 {
		t.Fatalf("expected 1 call with count=3, got calls=%d count=%d", calls, gotCount)
	}
	for _, mustExclude := range []int{10808, 10809, 30001, 30002} {
		if !slices.Contains(gotExclude, mustExclude) {
			t.Fatalf("expected excludePorts %v to contain %d", gotExclude, mustExclude)
		}
	}
	if ports.Probe != 21001 || ports.Metrics != 21002 || ports.API != 21003 || ports.SystemProxy != 0 {
		t.Fatalf("unexpected ports: %+v", ports)
	}

	calls = 0
	sysPorts, err := AllocatePorts(fake, nil, true)
	if err != nil {
		t.Fatalf("AllocatePorts with sysProxy failed: %v", err)
	}
	if calls != 1 || gotCount != 4 {
		t.Fatalf("expected 1 call with count=4, got calls=%d count=%d", calls, gotCount)
	}
	if sysPorts.SystemProxy != 21004 {
		t.Fatalf("expected systemProxy=21004, got %+v", sysPorts)
	}
}

func TestAllocatePorts_RejectsReservedExcludedAndDuplicates(t *testing.T) {
	cases := []struct {
		name         string
		exclude      []int
		needSysProxy bool
		ret          []int
	}{
		{name: "returns 10808", ret: []int{10808, 20001, 20002}},
		{name: "returns 10809", ret: []int{20001, 10809, 20002}},
		{name: "returns caller excluded", exclude: []int{25000}, ret: []int{20001, 25000, 20002}},
		{name: "duplicate port", ret: []int{20001, 20001, 20002}},
		{name: "too few ports", needSysProxy: true, ret: []int{20001, 20002, 20003}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := libxray.NewFakeAdapter()
			fake.GetFreePortsFn = func(int, []int) ([]int, error) {
				return tc.ret, nil
			}
			_, err := AllocatePorts(fake, tc.exclude, tc.needSysProxy)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected ConfigInvalidError, got %v", err)
			}
		})
	}
}

func TestApplyEnvironment_WindowsTUNAndPreservation(t *testing.T) {
	cfg := loadFixtureObject(t, "02-single-xhttp-finalmask.json", 0)
	ports := AllocatedPorts{Probe: 21001, Metrics: 21002, API: 21003}
	creds := ProbeCredentials{Username: "u-test", Password: "p-secret"}
	opts := Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{
			DirectAntiDPI: true,
		},
	}

	tags, err := ApplyEnvironment(cfg, opts, ports, creds)
	if err != nil {
		t.Fatalf("ApplyEnvironment failed: %v", err)
	}
	if tags.Direct != "direct" || tags.Block != "block" || tags.DNS != "dns-out" || tags.DirectAntiDPI != "direct-antidpi" {
		t.Fatalf("unexpected utility tags: %+v", tags)
	}

	// Rule 2: meta & remarks removed.
	if _, exists := cfg["meta"]; exists {
		t.Fatal("expected meta to be deleted")
	}
	if _, exists := cfg["remarks"]; exists {
		t.Fatal("expected remarks to be deleted")
	}

	// Rule 3: log settings forced.
	logCfg := asMap(cfg["log"])
	if logCfg["loglevel"] != "warning" || logCfg["dnsLog"] != false {
		t.Fatalf("unexpected log config: %+v", logCfg)
	}

	// Rule 5 & 13: metrics, stats, api on 127.0.0.1.
	metricsCfg := asMap(cfg["metrics"])
	if metricsCfg["tag"] != "metrics" || metricsCfg["listen"] != "127.0.0.1:21002" {
		t.Fatalf("unexpected metrics config: %+v", metricsCfg)
	}
	if statsCfg := asMap(cfg["stats"]); statsCfg == nil {
		t.Fatal("expected stats map")
	}
	apiCfg := asMap(cfg["api"])
	if apiCfg["tag"] != "api" || apiCfg["listen"] != "127.0.0.1:21003" {
		t.Fatalf("unexpected api config: %+v", apiCfg)
	}
	if services := asSlice(apiCfg["services"]); len(services) != 3 {
		t.Fatalf("unexpected api services: %+v", apiCfg["services"])
	}

	// Rule 1 & 10: provider inbounds stripped, tun-in + probe-in configured.
	inbounds := asSlice(cfg["inbounds"])
	if len(inbounds) != 2 {
		t.Fatalf("expected 2 inbounds, got %d", len(inbounds))
	}
	tunIn := asMap(inbounds[0])
	if tunIn["tag"] != "tun-in" || tunIn["protocol"] != "tun" {
		t.Fatalf("unexpected tun inbound: %+v", tunIn)
	}
	tunSettings := asMap(tunIn["settings"])
	if tunSettings["name"] != "utun10" || tunSettings["mtu"] != int64(1500) {
		t.Fatalf("unexpected tun name/mtu: %+v", tunSettings)
	}
	if tunSettings["autoSystemRoutingTable"] != true || tunSettings["autoOutboundsInterface"] != "auto" {
		t.Fatalf("unexpected tun routing/interface: %+v", tunSettings)
	}
	if gw := asMap(tunSettings["gateway"]); gw == nil || len(asSlice(gw["dns"])) == 0 {
		t.Fatalf("expected gateway.dns in tun settings: %+v", tunSettings["gateway"])
	}
	if wfp := asSlice(tunSettings["autoSystemWfpBlockLeak"]); !slices.Contains(wfp, any("dns")) || !slices.Contains(wfp, any("misconfigtun")) {
		t.Fatalf("unexpected autoSystemWfpBlockLeak: %+v", wfp)
	}

	probeIn := asMap(inbounds[1])
	if probeIn["tag"] != "probe-in" || probeIn["listen"] != "127.0.0.1" || probeIn["port"] != 21001 || probeIn["protocol"] != "socks" {
		t.Fatalf("unexpected probe inbound: %+v", probeIn)
	}
	probeSettings := asMap(probeIn["settings"])
	accounts := asSlice(probeSettings["accounts"])
	if probeSettings["auth"] != "password" || len(accounts) != 1 || asMap(accounts[0])["user"] != "u-test" || asMap(accounts[0])["pass"] != "p-secret" {
		t.Fatalf("unexpected probe auth: %+v", probeSettings)
	}

	// Rules 6-8: outbounds order, mux, xhttpSettings, finalmask, sockopt preserved + UseIP injected.
	outbounds := asSlice(cfg["outbounds"])
	expectedOrder := []string{"proxy-de-xhttp", "direct", "block", "dns-out", "direct-antidpi"}
	if len(outbounds) != len(expectedOrder) {
		t.Fatalf("expected %d outbounds, got %d", len(expectedOrder), len(outbounds))
	}
	for i, wantTag := range expectedOrder {
		if gotTag := asString(asMap(outbounds[i])["tag"]); gotTag != wantTag {
			t.Fatalf("outbounds[%d]: want tag %q, got %q", i, wantTag, gotTag)
		}
	}

	proxyOb := asMap(outbounds[0])
	if asMap(proxyOb["mux"])["concurrency"] != float64(-1) {
		t.Fatalf("expected mux preserved, got %+v", proxyOb["mux"])
	}
	stream := asMap(proxyOb["streamSettings"])
	if asMap(stream["xhttpSettings"])["path"] != "/xhttp-stream" {
		t.Fatalf("expected xhttpSettings preserved, got %+v", stream["xhttpSettings"])
	}
	sockopt := asMap(stream["sockopt"])
	if sockopt["tcpFastOpen"] != true || sockopt["mark"] != float64(255) || sockopt["domainStrategy"] != "UseIP" {
		t.Fatalf("expected sockopt keys preserved + domainStrategy=UseIP, got %+v", sockopt)
	}
	tcpMasks := asSlice(asMap(stream["finalmask"])["tcp"])
	if len(tcpMasks) != 1 {
		t.Fatalf("expected finalmask preserved, got %+v", stream["finalmask"])
	}
	maskSettings := asMap(asMap(tcpMasks[0])["settings"])
	if len(asSlice(maskSettings["lengths"])) != 2 || len(asSlice(maskSettings["delays"])) != 2 || maskSettings["maxSplit"] != "2-4" {
		t.Fatalf("expected finalmask lengths/delays/maxSplit preserved, got %+v", maskSettings)
	}
}

func TestApplyEnvironment_PolicyMergeAndGrpcPreservation(t *testing.T) {
	cfg1 := loadFixtureObject(t, "01-pool-balancer.json", 0)
	ports := AllocatedPorts{Probe: 21011, Metrics: 21012, API: 21013}
	creds := ProbeCredentials{Username: "u1", Password: "p1"}

	if _, err := ApplyEnvironment(cfg1, Options{Platform: PlatformWindows}, ports, creds); err != nil {
		t.Fatalf("ApplyEnvironment fixture 01 failed: %v", err)
	}
	policyCfg := asMap(cfg1["policy"])
	levels := asMap(policyCfg["levels"])
	level0 := asMap(levels["0"])
	if level0["handshake"] != float64(4) || level0["connIdle"] != float64(100) {
		t.Fatalf("expected policy.levels.0 preserved, got %+v", levels)
	}
	sysPolicy := asMap(policyCfg["system"])
	for _, key := range []string{"statsInboundUplink", "statsInboundDownlink", "statsOutboundUplink", "statsOutboundDownlink"} {
		if sysPolicy[key] != true {
			t.Fatalf("expected policy.system.%s=true, got %+v", key, sysPolicy)
		}
	}

	cfg3 := loadFixtureObject(t, "03-single-grpc-dialerproxy.json", 0)
	if _, err := ApplyEnvironment(cfg3, Options{Platform: PlatformWindows}, ports, creds); err != nil {
		t.Fatalf("ApplyEnvironment fixture 03 failed: %v", err)
	}
	obs := asSlice(cfg3["outbounds"])
	exitOb := asMap(obs[0])
	stream := asMap(exitOb["streamSettings"])
	if asMap(stream["grpcSettings"])["serviceName"] != "tunnel-grpc" {
		t.Fatalf("expected grpcSettings preserved, got %+v", stream["grpcSettings"])
	}
	sockopt := asMap(stream["sockopt"])
	if sockopt["dialerProxy"] != "relay-se-01" || sockopt["domainStrategy"] != "UseIP" {
		t.Fatalf("expected dialerProxy preserved + UseIP, got %+v", sockopt)
	}
}

func TestApplyEnvironment_AndroidAndSystemProxyOnly(t *testing.T) {
	mtu := int64(1400)
	cfgAndroid := loadFixtureObject(t, "03-single-grpc-dialerproxy.json", 0)
	ports := AllocatedPorts{Probe: 22001, Metrics: 22002, API: 22003}
	creds := ProbeCredentials{Username: "ua", Password: "pa"}

	_, err := ApplyEnvironment(cfgAndroid, Options{
		Platform:         PlatformAndroid,
		TunFD:            77,
		AndroidInterface: "wlan0",
		Settings:         rpc.Settings{MTU: &mtu},
	}, ports, creds)
	if err != nil {
		t.Fatalf("ApplyEnvironment android failed: %v", err)
	}

	envMap := asMap(cfgAndroid["env"])
	if envMap["xray.tun.fd"] != "77" {
		t.Fatalf("expected env[xray.tun.fd]='77', got %+v", envMap)
	}
	tunSettings := asMap(asMap(asSlice(cfgAndroid["inbounds"])[0])["settings"])
	if tunSettings["mtu"] != int64(1400) || tunSettings["autoOutboundsInterface"] != "wlan0" {
		t.Fatalf("unexpected android tun settings: %+v", tunSettings)
	}
	if _, hasWFP := tunSettings["autoSystemWfpBlockLeak"]; hasWFP {
		t.Fatal("did not expect autoSystemWfpBlockLeak on Android")
	}

	// SystemProxyOnly mode: 127.0.0.1 system-proxy-in + probe-in, no tun-in.
	cfgSysProxy := loadFixtureObject(t, "03-single-grpc-dialerproxy.json", 0)
	sysPorts := AllocatedPorts{Probe: 23001, Metrics: 23002, API: 23003, SystemProxy: 23004}
	_, err = ApplyEnvironment(cfgSysProxy, Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{SystemProxyOnly: true},
	}, sysPorts, creds)
	if err != nil {
		t.Fatalf("ApplyEnvironment systemProxyOnly failed: %v", err)
	}
	inbounds := asSlice(cfgSysProxy["inbounds"])
	if len(inbounds) != 2 {
		t.Fatalf("expected 2 inbounds in SystemProxyOnly mode, got %d", len(inbounds))
	}
	sysIn := asMap(inbounds[0])
	if sysIn["tag"] != SystemProxyInboundTag || sysIn["listen"] != "127.0.0.1" || sysIn["port"] != 23004 {
		t.Fatalf("unexpected system-proxy inbound: %+v", sysIn)
	}
	for _, item := range inbounds {
		if asString(asMap(item)["protocol"]) == "tun" {
			t.Fatal("did not expect tun inbound in SystemProxyOnly mode")
		}
	}
}

func TestApplyEnvironment_CollisionSafeUtilityTagsAndIdempotency(t *testing.T) {
	cfg := map[string]any{
		"outbounds": []any{
			map[string]any{"tag": "proxy-1", "protocol": "vless"},
			// Colliding provider outbounds occupying default and gungnir-prefixed tags:
			map[string]any{"tag": "direct", "protocol": "vless"},
			map[string]any{"tag": "gungnir-direct", "protocol": "blackhole"},
			map[string]any{"tag": "direct-antidpi", "protocol": "freedom"}, // plain freedom, no finalmask!
			map[string]any{"tag": "gungnir-direct-antidpi", "protocol": "blackhole"},
		},
	}

	ports := AllocatedPorts{Probe: 24001, Metrics: 24002, API: 24003}
	creds := ProbeCredentials{Username: "u-idem", Password: "p-idem"}
	opts := Options{
		Platform: PlatformWindows,
		Settings: rpc.Settings{DirectAntiDPI: true},
	}

	tags1, err := ApplyEnvironment(cfg, opts, ports, creds)
	if err != nil {
		t.Fatalf("first ApplyEnvironment failed: %v", err)
	}
	if tags1.Direct != "gungnir-direct-1" {
		t.Fatalf("expected Direct='gungnir-direct-1', got %q", tags1.Direct)
	}
	if tags1.Block != "block" {
		t.Fatalf("expected Block='block', got %q", tags1.Block)
	}
	if tags1.DNS != "dns-out" {
		t.Fatalf("expected DNS='dns-out', got %q", tags1.DNS)
	}
	if tags1.DirectAntiDPI != "gungnir-direct-antidpi-1" {
		t.Fatalf("expected DirectAntiDPI='gungnir-direct-antidpi-1', got %q", tags1.DirectAntiDPI)
	}

	snapshot1 := DeepCloneMap(cfg)

	tags2, err := ApplyEnvironment(cfg, opts, ports, creds)
	if err != nil {
		t.Fatalf("second ApplyEnvironment failed: %v", err)
	}
	if tags2 != tags1 {
		t.Fatalf("expected identical tags on second pass: %+v vs %+v", tags2, tags1)
	}

	equal, err := CanonicalEqual(snapshot1, cfg)
	if err != nil {
		t.Fatalf("CanonicalEqual failed: %v", err)
	}
	if !equal {
		b1, _ := CanonicalJSON(snapshot1)
		b2, _ := CanonicalJSON(cfg)
		t.Fatalf("expected idempotent ApplyEnvironment:\nfirst:  %s\nsecond: %s", b1, b2)
	}
}

func TestBuildTestXrayCopy_And_RunTestXray_LifecycleLock(t *testing.T) {
	patched := loadFixtureObject(t, "01-pool-balancer.json", 0)
	ports := AllocatedPorts{Probe: 25001, Metrics: 25002, API: 25003}
	creds := ProbeCredentials{Username: "u", Password: "p"}
	if _, err := ApplyEnvironment(patched, Options{
		Platform: PlatformAndroid,
		TunFD:    99,
	}, ports, creds); err != nil {
		t.Fatalf("ApplyEnvironment failed: %v", err)
	}

	// Prepend Rule 0 API Guard to test stripping.
	routing := asMap(patched["routing"])
	rules := asSlice(routing["rules"])
	routing["rules"] = append([]any{
		map[string]any{
			"type":        "field",
			"inboundTag":  []any{"api"},
			"outboundTag": "api",
		},
	}, rules...)
	asMap(patched["env"])["custom.flag"] = "keep"

	beforeClone := DeepCloneMap(patched)

	trimmed, err := BuildTestXrayCopy(patched)
	if err != nil {
		t.Fatalf("BuildTestXrayCopy failed: %v", err)
	}

	// Original patched map must not be mutated.
	unchanged, err := CanonicalEqual(beforeClone, patched)
	if err != nil || !unchanged {
		t.Fatalf("BuildTestXrayCopy mutated input (err=%v)", err)
	}

	if _, hasAPI := trimmed["api"]; hasAPI {
		t.Fatal("expected api stripped from trimmed copy")
	}
	if _, hasMetrics := trimmed["metrics"]; hasMetrics {
		t.Fatal("expected metrics stripped from trimmed copy")
	}
	envMap := asMap(trimmed["env"])
	if _, hasTunFD := envMap["xray.tun.fd"]; hasTunFD {
		t.Fatal("expected env[xray.tun.fd] stripped")
	}
	if envMap["custom.flag"] != "keep" {
		t.Fatalf("expected unrelated env key preserved, got %+v", envMap)
	}
	for _, inb := range asSlice(trimmed["inbounds"]) {
		if asString(asMap(inb)["protocol"]) == "tun" {
			t.Fatal("expected tun inbound stripped from trimmed copy")
		}
	}
	for _, r := range asSlice(asMap(trimmed["routing"])["rules"]) {
		if isAPIRoutingRule(asMap(r)) {
			t.Fatalf("expected api routing rule stripped, found %+v", r)
		}
	}

	// RunTestXray lifecycle lock when running == true.
	fake := libxray.NewFakeAdapter()
	fake.Running = true
	testCalled := false
	fake.TestXrayFn = func(string) error {
		testCalled = true
		return nil
	}
	if err := RunTestXray(fake, patched); !errors.Is(err, ErrLifecycleLocked) {
		t.Fatalf("expected ErrLifecycleLocked when xray running, got %v", err)
	}
	if testCalled {
		t.Fatal("TestXray must not be called while xray is running")
	}

	// RunTestXray succeeds when running == false and sends trimmed JSON.
	fake.Running = false
	var sentJSON string
	fake.TestXrayFn = func(trimmedJSON string) error {
		sentJSON = trimmedJSON
		return nil
	}
	if err := RunTestXray(fake, patched); err != nil {
		t.Fatalf("RunTestXray failed when stopped: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(sentJSON), &parsed); err != nil {
		t.Fatalf("unmarshal sent testXray JSON: %v", err)
	}
	if _, hasAPI := parsed["api"]; hasAPI {
		t.Fatal("sent testXray JSON must not contain api")
	}

	// RunTestXray maps adapter.TestXray failure to ConfigInvalidError.
	fake.TestXrayFn = func(string) error {
		return errors.New("bad config")
	}
	err = RunTestXray(fake, patched)
	if !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError on TestXray failure, got %v", err)
	}
}

func TestBuildProbeConfig_TransitiveDialerProxyChainAndErrors(t *testing.T) {
	raw := map[string]any{
		"remarks": "test",
		"meta":    map[string]any{"x": 1},
		"routing": map[string]any{"rules": []any{map[string]any{"type": "field"}}},
		"dns":     map[string]any{"servers": []any{"1.1.1.1"}},
		"policy":  map[string]any{"levels": map[string]any{}},
		"inbounds": []any{
			map[string]any{"tag": "tun-in", "protocol": "tun"},
		},
		"api":     map[string]any{"tag": "api"},
		"metrics": map[string]any{"tag": "metrics"},
		"outbounds": []any{
			map[string]any{"tag": "unrelated", "protocol": "vless"},
			map[string]any{
				"tag":      "hop-entry",
				"protocol": "vless",
			},
			map[string]any{
				"tag":      "hop-mid",
				"protocol": "vless",
				"streamSettings": map[string]any{
					"sockopt": map[string]any{"dialerProxy": "hop-entry"},
				},
			},
			map[string]any{
				"tag":      "exit-node",
				"protocol": "vless",
				"streamSettings": map[string]any{
					"sockopt": map[string]any{"dialerProxy": "hop-mid"},
				},
			},
		},
	}

	probe, err := BuildProbeConfig(raw, "exit-node")
	if err != nil {
		t.Fatalf("BuildProbeConfig failed: %v", err)
	}
	for _, forbidden := range []string{"routing", "dns", "policy", "inbounds", "api", "metrics", "meta", "remarks"} {
		if _, exists := probe[forbidden]; exists {
			t.Fatalf("probeConfig must strip %q", forbidden)
		}
	}
	outbounds := asSlice(probe["outbounds"])
	wantTags := []string{"exit-node", "hop-mid", "hop-entry"}
	if len(outbounds) != len(wantTags) {
		t.Fatalf("expected %d outbounds in probe chain, got %d", len(wantTags), len(outbounds))
	}
	for i, want := range wantTags {
		if got := asString(asMap(outbounds[i])["tag"]); got != want {
			t.Fatalf("probe outbounds[%d]: want %q, got %q", i, want, got)
		}
	}

	// Missing target.
	if _, err := BuildProbeConfig(raw, "nonexistent"); !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError for missing target, got %v", err)
	}

	// Circular dialerProxy chain.
	cyclic := map[string]any{
		"outbounds": []any{
			map[string]any{
				"tag":      "a",
				"protocol": "vless",
				"streamSettings": map[string]any{
					"sockopt": map[string]any{"dialerProxy": "b"},
				},
			},
			map[string]any{
				"tag":      "b",
				"protocol": "vless",
				"streamSettings": map[string]any{
					"sockopt": map[string]any{"dialerProxy": "a"},
				},
			},
		},
	}
	if _, err := BuildProbeConfig(cyclic, "a"); !IsConfigInvalid(err) {
		t.Fatalf("expected ConfigInvalidError for circular dialerProxy, got %v", err)
	}
}
