package orchestrator_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"google.golang.org/protobuf/encoding/protowire"
)

const testPoolConfig = `{
  "remarks": "🇪🇺 Auto Pool | WI-FI/LTE",
  "routing": {
    "balancers": [
      {"tag": "auto-pool", "selector": ["wifi-de", "lte-de"]}
    ]
  },
  "outbounds": [
    {
      "tag": "wifi-de",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "wifi-de.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000011"}]}]}
    },
    {
      "tag": "lte-de",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "lte-de.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000012"}]}]}
    }
  ]
}`

const testFourNodePoolConfig = `{
  "remarks": "🇪🇺 Multi Pool",
  "routing": {
    "balancers": [
      {"tag": "multi-pool", "selector": ["node-1", "node-2", "node-3", "node-4"]}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000021"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000022"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000023"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000024"}]}]}}
  ]
}`

type overrideCall struct {
	BalancerTag string
	Target      string
}

type fakeRoutingClient struct {
	mu               sync.Mutex
	info             *orchestrator.BalancerInfo
	getInfoErr       error
	overrideErr      error
	addRuleErr       error
	overrideHook     func(ctx context.Context, balancerTag, target string) error
	overrideCalls    []overrideCall
	getInfoCalls     int
	addRuleCalls     int
	lastAddRuleCount int
	lastShouldAppend bool
}

func (f *fakeRoutingClient) GetBalancerInfo(_ context.Context, _ int, balancerTag string) (*orchestrator.BalancerInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getInfoCalls++
	if f.getInfoErr != nil {
		return nil, f.getInfoErr
	}
	if f.info == nil {
		return &orchestrator.BalancerInfo{Tag: balancerTag}, nil
	}
	cp := *f.info
	cp.PrincipleTargets = append([]string(nil), f.info.PrincipleTargets...)
	return &cp, nil
}

func (f *fakeRoutingClient) OverrideBalancerTarget(ctx context.Context, _ int, balancerTag, target string) error {
	f.mu.Lock()
	hook := f.overrideHook
	f.overrideCalls = append(f.overrideCalls, overrideCall{BalancerTag: balancerTag, Target: target})
	err := f.overrideErr
	f.mu.Unlock()
	if hook != nil {
		if hErr := hook(ctx, balancerTag, target); hErr != nil {
			return hErr
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	if f.info == nil {
		f.info = &orchestrator.BalancerInfo{Tag: balancerTag}
	}
	f.info.OverrideTarget = target
	return nil
}

func (f *fakeRoutingClient) AddRule(_ context.Context, _ int, rules []map[string]any, shouldAppend bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addRuleCalls++
	f.lastAddRuleCount = len(rules)
	f.lastShouldAppend = shouldAppend
	return f.addRuleErr
}

func (f *fakeRoutingClient) TestRoute(_ context.Context, _ int, _ *enginev1.TestRouteRequest) (string, error) {
	return "", nil
}

func (f *fakeRoutingClient) snapshotOverrides() []overrideCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]overrideCall(nil), f.overrideCalls...)
}

func (f *fakeRoutingClient) setDrift(overrideTarget string, principleTargets ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.info == nil {
		f.info = &orchestrator.BalancerInfo{}
	}
	f.info.OverrideTarget = overrideTarget
	f.info.PrincipleTargets = append([]string(nil), principleTargets...)
}

func seedSubscriptionBodies(t *testing.T, ss *store.SubscriptionStore, adapter libxray.Adapter, configs ...string) []string {
	t.Helper()
	body := "[" + strings.Join(configs, ",") + "]"
	parser := subscription.NewParser(adapter)
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID:        "sub-1",
		StatusCode:            200,
		Headers:               http.Header{"Profile-Title": {"FailoverSub"}},
		Body:                  []byte(body),
		FallbackServerNowUnix: 1795608000,
	})
	if err != nil {
		t.Fatalf("parse seed: %v", err)
	}
	err = ss.SaveSubscription(context.Background(), store.StoredSubscription{
		ID:           "sub-1",
		URLSecretRef: "sub:sub-1",
		XHWID:        "WIN-11223344-5566=7788-ABCDEF12",
	}, parsed)
	if err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}
	ids := make([]string, len(parsed.Entries))
	for i, e := range parsed.Entries {
		ids[i] = e.EntryID
	}
	return ids
}

func TestAdaptiveQuarantineLadderAndNetChangedReset(t *testing.T) {
	now := time.Unix(1795608000, 0)
	qt := orchestrator.NewQuarantineTracker(orchestrator.DefaultTimers().QuarantineBackoff)

	// Progresses 2m -> 10m -> 60m -> 60m on repeated failures.
	d1, u1, s1 := qt.Quarantine("node:e1:wifi-de", now)
	if d1 != 2*time.Minute || s1 != 1 || !qt.IsQuarantined("node:e1:wifi-de", now.Add(time.Minute)) {
		t.Fatalf("strike 1 mismatch: dur=%v strikes=%d", d1, s1)
	}
	// Expiry clears active status while preserving strike ladder.
	expired := qt.ClearExpired(u1)
	if len(expired) != 1 || expired[0] != "node:e1:wifi-de" {
		t.Fatalf("expected expiry for node:e1:wifi-de, got %v", expired)
	}
	if qt.IsQuarantined("node:e1:wifi-de", u1) {
		t.Fatal("expected quarantine inactive at expiry timestamp")
	}

	d2, u2, s2 := qt.Quarantine("node:e1:wifi-de", u1.Add(time.Second))
	if d2 != 10*time.Minute || s2 != 2 {
		t.Fatalf("strike 2 expected 10m, got dur=%v strikes=%d", d2, s2)
	}
	_ = qt.ClearExpired(u2)

	d3, u3, s3 := qt.Quarantine("node:e1:wifi-de", u2.Add(time.Second))
	if d3 != 60*time.Minute || s3 != 3 {
		t.Fatalf("strike 3 expected 60m, got dur=%v strikes=%d", d3, s3)
	}
	d4, _, s4 := qt.Quarantine("node:e1:wifi-de", u3.Add(time.Second))
	if d4 != 60*time.Minute || s4 != 4 {
		t.Fatalf("strike 4 expected capped 60m, got dur=%v strikes=%d", d4, s4)
	}

	// NetChanged resets ladder cleanly back to 2m.
	qt.ResetAll()
	if qt.IsQuarantined("node:e1:wifi-de", u3) || qt.Strikes("node:e1:wifi-de") != 0 {
		t.Fatal("expected ResetAll to clear quarantine and strike ladder")
	}
	dReset, _, sReset := qt.Quarantine("node:e1:wifi-de", u3.Add(2*time.Second))
	if dReset != 2*time.Minute || sReset != 1 {
		t.Fatalf("expected 2m after reset, got dur=%v strikes=%d", dReset, sReset)
	}
}

func TestFlapGuardMinIntervalAnd3In2MinWindow(t *testing.T) {
	t0 := time.Unix(1795608000, 0)
	fg := orchestrator.NewFlapGuard(20*time.Second, 3, 120*time.Second)

	if w := fg.WaitUntilAllowed(t0); w != 0 {
		t.Fatalf("expected 0 wait initially, got %v", w)
	}
	fg.RecordSwitch(t0)
	if w := fg.WaitUntilAllowed(t0.Add(5 * time.Second)); w != 15*time.Second {
		t.Fatalf("expected 15s wait at +5s, got %v", w)
	}
	if fg.IsTripped(t0.Add(20 * time.Second)) {
		t.Fatal("should not trip after 1 switch")
	}

	fg.RecordSwitch(t0.Add(20 * time.Second))
	fg.RecordSwitch(t0.Add(40 * time.Second))
	if !fg.IsTripped(t0.Add(60 * time.Second)) {
		t.Fatal("expected flap-guard to trip after 3 switches within 2 minutes")
	}

	// Old switches outside the 120s window expire cleanly.
	if fg.IsTripped(t0.Add(161 * time.Second)) {
		t.Fatal("expected flap-guard to clear once old switches fall out of 2m window")
	}
}

func TestWatchdogSignalsWiredIntoActor_Stall16KB_OverrideHold_Drift_Expiry_And_NetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
	poolEntryID := ids[0]

	var mu sync.Mutex
	now := time.Unix(1795608000, 0)
	clockFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advanceClock := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 10 * time.Millisecond
	timers.BackoffMax = 50 * time.Millisecond
	timers.MinSwitchInterval = 10 * time.Millisecond
	timers.BalancerDriftCheckInterval = 15 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(clockFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 18, ExitIP: "198.51.100.10", CountryCode: "DE"}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId:   poolEntryID,
		TargetTag: "wifi-de",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Stale signal for an unrelated entry must be ignored.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    "non-existent-entry",
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("stale HandleWatchdogSignal: %v", err)
	}
	stCur, _ := actor.Status(context.Background())
	if stCur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("stale signal should not degrade active tunnel; got %v", stCur.GetState())
	}

	// Real NODE_STALL_16KB on active wifi-de -> TR-06 -> quarantine wifi-de -> TR-07 OverrideBalancerTarget("auto-pool","lte-de") -> TR-08 -> ConnectedVerified.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolEntryID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		Detail:      "16 KiB stall confirmed",
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal stall: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	afterSwitch, _ := actor.Status(context.Background())
	if afterSwitch.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || afterSwitch.GetActiveOutboundTag() != "lte-de" {
		t.Fatalf("expected ConnectedVerified on lte-de after stall switch, got state=%v tag=%q", afterSwitch.GetState(), afterSwitch.GetActiveOutboundTag())
	}

	// Simulate burstObservatory drift onto quarantined wifi-de; CheckBalancerDrift must re-apply lte-de.
	routing.setDrift("wifi-de", "wifi-de", "lte-de")
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift (drift): %v", err)
	}
	overrides := routing.snapshotOverrides()
	if len(overrides) < 2 || overrides[len(overrides)-1] != (overrideCall{BalancerTag: "auto-pool", Target: "lte-de"}) {
		t.Fatalf("expected OverrideBalancerTarget re-applied to lte-de on drift, got %+v", overrides)
	}

	// Advance clock past 2m quarantine expiry; CheckBalancerDrift must explicitly clear override with empty target "".
	advanceClock(3 * time.Minute)
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift (expiry): %v", err)
	}
	overrides = routing.snapshotOverrides()
	last := overrides[len(overrides)-1]
	if last.BalancerTag != "auto-pool" || last.Target != "" {
		t.Fatalf("expected OverrideBalancerTarget cleared with empty target on expiry, got %+v", overrides)
	}

	// Re-pin by degrading lte-de -> wifi-de, then verify NetChanged clears override + updates lte/wifi costs!
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolEntryID,
		OutboundTag: "lte-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		Detail:      "dead pipe on lte-de",
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal dead pipe: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// NetChanged to CELLULAR -> clears quarantine, updates lte-*=0.25 vs wifi-*=1e18 in config, resets override.
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Cellular",
		Fingerprint: cellFP,
	}); err != nil {
		t.Fatalf("ReportNetChanged cellular: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	runCfg := fake.LastRunConfig()
	var parsedCfg map[string]any
	if err := json.Unmarshal([]byte(runCfg), &parsedCfg); err != nil {
		t.Fatalf("unmarshal LastRunConfig: %v", err)
	}
	balancers := parsedCfg["routing"].(map[string]any)["balancers"].([]any)
	costs := balancers[0].(map[string]any)["strategy"].(map[string]any)["settings"].(map[string]any)["costs"].([]any)
	costMap := map[string]float64{}
	for _, c := range costs {
		cm := c.(map[string]any)
		costMap[cm["match"].(string)] = cm["value"].(float64)
	}
	if costMap["lte-"] != 0.25 || costMap["wifi-"] != 1e18 {
		t.Fatalf("expected CELLULAR costs lte-=0.25 wifi-=1e18, got %+v", costMap)
	}

	// Switch back to WIFI -> updates wifi-*=0.25 vs lte-*=1e18.
	wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Wi-Fi",
		Fingerprint: wifiFP,
	}); err != nil {
		t.Fatalf("ReportNetChanged wifi: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := json.Unmarshal([]byte(fake.LastRunConfig()), &parsedCfg); err != nil {
		t.Fatalf("unmarshal wifi LastRunConfig: %v", err)
	}
	balancers = parsedCfg["routing"].(map[string]any)["balancers"].([]any)
	costs = balancers[0].(map[string]any)["strategy"].(map[string]any)["settings"].(map[string]any)["costs"].([]any)
	for _, c := range costs {
		cm := c.(map[string]any)
		costMap[cm["match"].(string)] = cm["value"].(float64)
	}
	if costMap["wifi-"] != 0.25 || costMap["lte-"] != 1e18 {
		t.Fatalf("expected WIFI costs wifi-=0.25 lte-=1e18, got %+v", costMap)
	}
}

func TestWatchdogSignalNetDownTransitionsToOfflineAndResumesOnNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	sigCh := make(chan watchdog.Signal, 8)
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdogSignals(sigCh),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	sigCh <- watchdog.Signal{
		Kind:       watchdog.SignalNetDown,
		EntryID:    ids[0],
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		Detail:     "direct internet down",
	}
	off := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)
	if off.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NET_DOWN {
		t.Fatalf("expected NET_DOWN reason in Offline, got %v", off.GetReasonCode())
	}
}

func TestFlapGuardEscalationAndMultiEntryFailover(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testFourNodePoolConfig, testVlessConfigB)
	poolID, backupID := ids[0], ids[1]

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 15 * time.Millisecond
	timers.FlapGuardSwitches = 3
	timers.FlapGuardWindow = 60 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Trigger 3 node switches within flap-guard window (node-1 -> node-2 -> node-3 -> node-4),
	// verifying >= 15ms interval between switches, then 4th degradation escalates to backupID!
	var switchTimes []time.Time
	for i := 0; i < 3; i++ {
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:       watchdog.SignalDegraded,
			EntryID:    poolID,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade %d: %v", i, err)
		}
		wantTag := "node-" + strconv.Itoa(i+2)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			cur, _ := actor.Status(context.Background())
			if cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && cur.GetActiveOutboundTag() == wantTag {
				switchTimes = append(switchTimes, time.Now())
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if len(switchTimes) != i+1 {
			cur, _ := actor.Status(context.Background())
			t.Fatalf("timed out waiting for switch #%d to %s; cur=%+v", i+1, wantTag, cur)
		}
	}
	for i := 1; i < len(switchTimes); i++ {
		if dt := switchTimes[i].Sub(switchTimes[i-1]); dt < 10*time.Millisecond {
			t.Fatalf("flap-guard min interval violated between switch %d and %d: %v", i-1, i, dt)
		}
	}

	// 4th degradation after 3 switches in window MUST escalate via Quarantine -> Failover -> Starting(backupID)!
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    poolID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade 4 (flap escalation): %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := actor.Status(context.Background())
		if cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && cur.GetActiveEntryId() == backupID {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	finalSt, _ := actor.Status(context.Background())
	if finalSt.GetActiveEntryId() != backupID || finalSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected failover to backup entry %s, got %+v", backupID, finalSt)
	}

	// Verify poolID has quarantine_until_unix persisted in SQLite, and TR-09/TR-10/TR-11 appear in timeline.
	srvPool, err := ss.GetServer(context.Background(), poolID)
	if err != nil || srvPool.QuarantineUntilUnix <= 0 {
		t.Fatalf("expected quarantine_until_unix persisted for %s, got %+v err=%v", poolID, srvPool, err)
	}
	tl, _ := actor.Timeline(context.Background(), 50, 0)
	var sawTR09, sawTR10, sawTR11 bool
	for _, e := range tl {
		switch e.GetTransitionId() {
		case "TR-09":
			sawTR09 = true
		case "TR-10":
			sawTR10 = true
		case "TR-11":
			sawTR11 = true
		}
	}
	if !sawTR09 || !sawTR10 || !sawTR11 {
		t.Fatalf("expected TR-09, TR-10, TR-11 in timeline, got TR09=%v TR10=%v TR11=%v", sawTR09, sawTR10, sawTR11)
	}
}

func TestHotApplyingViaAddRuleWithoutCoreRestartAndFallback(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
	routing := &fakeRoutingClient{}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 14}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	runCountBefore := countCalls(fake.Calls(), "runXray")

	// Rules-only change uses RoutingService.AddRule(shouldAppend=false) WITHOUT restarting core!
	next := orchestrator.DefaultSettings()
	next.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:hot-applied.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
	}
	if _, hotApplied, err := actor.SetSettings(context.Background(), next); err != nil || !hotApplied {
		t.Fatalf("SetSettings rules hot apply failed: hot=%v err=%v", hotApplied, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if routing.addRuleCalls != 1 || routing.lastShouldAppend || routing.lastAddRuleCount < 2 {
		t.Fatalf("expected 1 AddRule(shouldAppend=false) call, got calls=%d append=%v count=%d", routing.addRuleCalls, routing.lastShouldAppend, routing.lastAddRuleCount)
	}
	if countCalls(fake.Calls(), "runXray") != runCountBefore {
		t.Fatalf("expected zero core restarts during AddRule hot apply, got runXray calls %d -> %d", runCountBefore, countCalls(fake.Calls(), "runXray"))
	}

	// TestRoute immediately reflects the newly hot-applied rule!
	tr, err := actor.TestRoute(context.Background(), &enginev1.TestRouteRequest{Domain: "sub.hot-applied.example"})
	if err != nil || tr.GetViaVpn() || tr.GetOutboundTag() != "direct" {
		t.Fatalf("expected hot-applied direct route, got %+v err=%v", tr, err)
	}

	// If AddRule fails, SetSettings falls back cleanly to fast core restart.
	routing.addRuleErr = errors.New("unavailable")
	next2 := orchestrator.DefaultSettings()
	next2.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:restarted.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
	}
	if _, hotApplied, err := actor.SetSettings(context.Background(), next2); err != nil || !hotApplied {
		t.Fatalf("SetSettings fallback failed: hot=%v err=%v", hotApplied, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if countCalls(fake.Calls(), "runXray") <= runCountBefore {
		t.Fatal("expected core restart fallback when AddRule returns error")
	}
}

func TestGRPCRoutingClientH2CRoundTripAndNegative(t *testing.T) {
	var (
		mu             sync.Mutex
		gotOverride    overrideCall
		gotAddRuleLen  int
		gotAppend      bool
		gotTestDomain  string
		forceGRPCError bool
	)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if len(body) < 5 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		payload := body[5:]

		mu.Lock()
		errMode := forceGRPCError
		mu.Unlock()
		if errMode {
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "13")
			w.Header().Set("Grpc-Message", "internal router error")
			w.WriteHeader(http.StatusOK)
			return
		}

		var respPayload []byte
		switch r.URL.Path {
		case "/xray.app.router.command.RoutingService/GetBalancerInfo":
			// BalancerMsg{Override: {Target: "wifi-de"}, PrincipleTarget: {Tag: ["lte-de", "wifi-de"]}}
			var ov []byte
			ov = protowire.AppendTag(ov, 1, protowire.BytesType)
			ov = protowire.AppendString(ov, "wifi-de")
			var pt []byte
			pt = protowire.AppendTag(pt, 1, protowire.BytesType)
			pt = protowire.AppendString(pt, "lte-de")
			pt = protowire.AppendTag(pt, 1, protowire.BytesType)
			pt = protowire.AppendString(pt, "wifi-de")
			var bm []byte
			bm = protowire.AppendTag(bm, 1, protowire.BytesType)
			bm = protowire.AppendBytes(bm, ov)
			bm = protowire.AppendTag(bm, 2, protowire.BytesType)
			bm = protowire.AppendBytes(bm, pt)
			respPayload = protowire.AppendTag(respPayload, 1, protowire.BytesType)
			respPayload = protowire.AppendBytes(respPayload, bm)

		case "/xray.app.router.command.RoutingService/OverrideBalancerTarget":
			var bTag, target string
			b := payload
			for len(b) > 0 {
				num, typ, n := protowire.ConsumeTag(b)
				if n < 0 {
					break
				}
				b = b[n:]
				if typ == protowire.BytesType {
					s, m := protowire.ConsumeString(b)
					b = b[m:]
					if num == 1 {
						bTag = s
					} else if num == 2 {
						target = s
					}
				}
			}
			mu.Lock()
			gotOverride = overrideCall{BalancerTag: bTag, Target: target}
			mu.Unlock()

		case "/xray.app.router.command.RoutingService/AddRule":
			mu.Lock()
			gotAddRuleLen = len(payload)
			gotAppend = false
			b := payload
			for len(b) > 0 {
				num, typ, n := protowire.ConsumeTag(b)
				if n < 0 {
					break
				}
				b = b[n:]
				if num == 2 && typ == protowire.VarintType {
					v, m := protowire.ConsumeVarint(b)
					b = b[m:]
					gotAppend = v != 0
				} else {
					m := protowire.ConsumeFieldValue(num, typ, b)
					b = b[m:]
				}
			}
			mu.Unlock()

		case "/xray.app.router.command.RoutingService/TestRoute":
			mu.Lock()
			gotTestDomain = string(payload)
			mu.Unlock()
			respPayload = protowire.AppendTag(respPayload, 11, protowire.BytesType)
			respPayload = protowire.AppendString(respPayload, "direct")
		}

		frame := make([]byte, 5+len(respPayload))
		binary.BigEndian.PutUint32(frame[1:5], uint32(len(respPayload)))
		copy(frame[5:], respPayload)
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Grpc-Status", "0")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(frame)
	}))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv.Config.Protocols = protocols
	srv.Start()
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	client := orchestrator.NewGRPCRoutingClient(nil)

	info, err := client.GetBalancerInfo(context.Background(), port, "auto-pool")
	if err != nil {
		t.Fatalf("GetBalancerInfo: %v", err)
	}
	if info.OverrideTarget != "wifi-de" || len(info.PrincipleTargets) != 2 {
		t.Fatalf("unexpected BalancerInfo: %+v", info)
	}

	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "lte-de"); err != nil {
		t.Fatalf("OverrideBalancerTarget pin: %v", err)
	}
	if gotOverride != (overrideCall{BalancerTag: "auto-pool", Target: "lte-de"}) {
		t.Fatalf("expected override pin, got %+v", gotOverride)
	}

	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", ""); err != nil {
		t.Fatalf("OverrideBalancerTarget clear: %v", err)
	}
	if gotOverride != (overrideCall{BalancerTag: "auto-pool", Target: ""}) {
		t.Fatalf("expected override clear, got %+v", gotOverride)
	}

	err = client.AddRule(context.Background(), port, []map[string]any{
		{"inboundTag": []any{"api"}, "outboundTag": "api"},
		{"domain": []any{"domain:example.ru"}, "outboundTag": "direct"},
	}, false)
	if err != nil || gotAddRuleLen == 0 || gotAppend {
		t.Fatalf("AddRule failed: err=%v len=%d append=%v", err, gotAddRuleLen, gotAppend)
	}

	outTag, err := client.TestRoute(context.Background(), port, &enginev1.TestRouteRequest{Domain: "example.ru", Port: 443})
	if err != nil || outTag != "direct" || !strings.Contains(gotTestDomain, "example.ru") {
		t.Fatalf("TestRoute failed: tag=%q err=%v", outTag, err)
	}

	// Negative cases: gRPC status != 0 and invalid port/tag
	mu.Lock()
	forceGRPCError = true
	mu.Unlock()
	if _, err := client.GetBalancerInfo(context.Background(), port, "auto-pool"); err == nil {
		t.Fatal("expected error when Grpc-Status != 0")
	}
	if _, err := client.GetBalancerInfo(context.Background(), 0, "auto-pool"); err == nil {
		t.Fatal("expected error for invalid port 0")
	}
	if err := client.OverrideBalancerTarget(context.Background(), port, "", "lte-de"); err == nil {
		t.Fatal("expected error for empty balancerTag")
	}
}

type switchFailAdapter struct {
	libxray.Adapter
	mu          sync.Mutex
	failTestFor string
	testErr     error
	testCalls   int
}

func (a *switchFailAdapter) TestXray(ctx context.Context, configJSON string) error {
	a.mu.Lock()
	a.testCalls++
	target := a.failTestFor
	err := a.testErr
	a.mu.Unlock()
	if err != nil && (target == "" || strings.Contains(configJSON, target)) {
		return err
	}
	return a.Adapter.TestXray(ctx, configJSON)
}

func (a *switchFailAdapter) setFailTest(contains string, err error) {
	a.mu.Lock()
	a.failTestFor = contains
	a.testErr = err
	a.mu.Unlock()
}

func (a *switchFailAdapter) getTestCalls() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.testCalls
}

type switchFailRunner struct {
	mu      sync.Mutex
	inner   orchestrator.CoreRunner
	failFor string
	failErr error
}

func (r *switchFailRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	r.mu.Lock()
	target := r.failFor
	err := r.failErr
	r.mu.Unlock()
	if err != nil && (target == "" || strings.Contains(cfg.ConfigJSON, target)) {
		return err
	}
	return r.inner.Start(ctx, cfg)
}

func (r *switchFailRunner) Stop(ctx context.Context) error {
	return r.inner.Stop(ctx)
}

func (r *switchFailRunner) IsRunning() bool {
	return r.inner.IsRunning()
}

func (r *switchFailRunner) Exited() <-chan orchestrator.CoreExitInfo {
	return r.inner.Exited()
}

func (r *switchFailRunner) setFailStart(contains string, err error) {
	r.mu.Lock()
	r.failFor = contains
	r.failErr = err
	r.mu.Unlock()
}

func TestNodeSwitchFailureRecoversViaValidFSMPathFromSwitching(t *testing.T) {
	cases := []struct {
		name     string
		failMode string // "testxray" or "start"
	}{
		{name: "override_fail_then_testxray_fail", failMode: "testxray"},
		{name: "override_fail_then_start_fail", failMode: "start"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			baseFake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig, testVlessConfigB)
			poolID, backupID := ids[0], ids[1]

			adapter := &switchFailAdapter{Adapter: baseFake}
			runner := &switchFailRunner{inner: orchestrator.NewInProcRunner(adapter)}
			routing := &fakeRoutingClient{}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(adapter),
				orchestrator.WithCoreRunner(runner),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			// Force OverrideBalancerTarget to fail AND force restartCoreForNodeSwitch to fail for poolID.
			routing.mu.Lock()
			routing.overrideErr = errors.New("override rpc unavailable")
			routing.mu.Unlock()
			if tc.failMode == "testxray" {
				adapter.setFailTest("lte-de.example.invalid", errors.New("CONFIG_INVALID: testXray rejected node switch"))
			} else {
				runner.setFailStart("lte-de.example.invalid", errors.New("start failed during node switch"))
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "wifi-de",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("HandleWatchdogSignal: %v", err)
			}

			// Must NOT deadlock in StateSwitching; must transition through Switching -> ConnectedUnverified -> Degraded -> Quarantine -> Failover -> Starting(backupID) -> ConnectedVerified.
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				cur, _ := actor.Status(context.Background())
				if cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && cur.GetActiveEntryId() == backupID {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			finalSt, _ := actor.Status(context.Background())
			if finalSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || finalSt.GetActiveEntryId() != backupID {
				t.Fatalf("expected recovery to ConnectedVerified on backup %s, got %+v", backupID, finalSt)
			}

			tl, _ := actor.Timeline(context.Background(), 50, 0)
			var sawTR07, sawTR08, sawTR06, sawTR09, sawTR10, sawTR11 bool
			for _, e := range tl {
				switch e.GetTransitionId() {
				case "TR-07":
					sawTR07 = true
				case "TR-08":
					sawTR08 = true
				case "TR-06":
					sawTR06 = true
				case "TR-09":
					sawTR09 = true
				case "TR-10":
					sawTR10 = true
				case "TR-11":
					sawTR11 = true
				}
			}
			if !sawTR07 || !sawTR08 || !sawTR06 || !sawTR09 || !sawTR10 || !sawTR11 {
				t.Fatalf("expected valid FSM recovery path TR-07/TR-08/TR-06/TR-09/TR-10/TR-11, got TR07=%v TR08=%v TR06=%v TR09=%v TR10=%v TR11=%v",
					sawTR07, sawTR08, sawTR06, sawTR09, sawTR10, sawTR11)
			}
		})
	}
}

func TestPoolDegradationWithoutTargetTagInitiallyAndAfterNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
	poolEntryID := ids[0]

	var mu sync.Mutex
	now := time.Unix(1795608000, 0)
	clockFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	routing := &fakeRoutingClient{}
	routing.setDrift("", "wifi-de", "lte-de")

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 100 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(clockFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 16}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// Connect WITHOUT TargetTag -> activeTag is "auto-pool", pinnedNodeTag is "".
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId: poolEntryID,
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	initSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if initSt.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("expected initial balancer active tag auto-pool, got %q", initSt.GetActiveOutboundTag())
	}

	// Degrade WITHOUT OutboundTag in signal: must resolve "wifi-de" from GetBalancerInfo, NOT quarantine "auto-pool",
	// and switch to "lte-de".
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    poolEntryID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	afterSwitch, _ := actor.Status(context.Background())
	if afterSwitch.GetActiveOutboundTag() != "lte-de" {
		t.Fatalf("expected switch to lte-de after default pool degradation, got %+v", afterSwitch)
	}

	// CheckBalancerDrift must NOT clear override prematurely (wifi-de is in qTags) and must re-apply lte-de on drift.
	routing.setDrift("wifi-de", "wifi-de", "lte-de")
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}
	overrides := routing.snapshotOverrides()
	if len(overrides) == 0 || overrides[len(overrides)-1] != (overrideCall{BalancerTag: "auto-pool", Target: "lte-de"}) {
		t.Fatalf("expected OverrideBalancerTarget held at lte-de (not cleared), got %+v", overrides)
	}

	// NetChanged to CELLULAR clears override and sets activeTag back to auto-pool (pinnedNodeTag == "").
	routing.setDrift("", "lte-de", "wifi-de")
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	postNet := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if postNet.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("expected active tag auto-pool after NetChanged, got %q", postNet.GetActiveOutboundTag())
	}

	// Degrade again after NetChanged without TargetTag -> resolves "lte-de" and switches to "wifi-de".
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    poolEntryID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal post-NetChanged: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	finalSt, _ := actor.Status(context.Background())
	if finalSt.GetActiveOutboundTag() != "wifi-de" {
		t.Fatalf("expected switch to wifi-de after post-NetChanged pool degradation, got %+v", finalSt)
	}
}

func TestNetChangedWithoutRestartClearsOverrideBeforePhase2AndEnforcesTestXray(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	// testFourNodePoolConfig has no lte-*/wifi-* tags, so ReportNetChanged keeps the running core (restarted == false).
	ids := seedSubscriptionBodies(t, ss, baseFake, testFourNodePoolConfig, testPoolConfig)
	fourPoolID, lteWifiPoolID := ids[0], ids[1]

	adapter := &switchFailAdapter{Adapter: baseFake}
	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	var (
		mu                   sync.Mutex
		overrideClearedFirst bool
		checkingNetSwap      bool
	)
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			mu.Lock()
			check := checkingNetSwap && p.IsAfterNetSwap
			mu.Unlock()
			if check {
				ovs := routing.snapshotOverrides()
				if len(ovs) > 0 && ovs[len(ovs)-1] == (overrideCall{BalancerTag: "multi-pool", Target: ""}) {
					mu.Lock()
					overrideClearedFirst = true
					mu.Unlock()
				}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: fourPoolID, TargetTag: "node-1"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Pin node-2 via degradation so overrideActive == true.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    fourPoolID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "node-2" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	runCountBefore := countCalls(baseFake.Calls(), "runXray")
	mu.Lock()
	checkingNetSwap = true
	mu.Unlock()

	wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Wi-Fi", Fingerprint: wifiFP}); err != nil {
		t.Fatalf("ReportNetChanged (restarted=false): %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if countCalls(baseFake.Calls(), "runXray") != runCountBefore {
		t.Fatalf("expected restarted == false for non-lte/wifi pool, got runXray %d -> %d", runCountBefore, countCalls(baseFake.Calls(), "runXray"))
	}
	mu.Lock()
	clearedFirst := overrideClearedFirst
	checkingNetSwap = false
	mu.Unlock()
	if !clearedFirst {
		t.Fatalf("expected OverrideBalancerTarget(multi-pool, \"\") to complete BEFORE beginPhase2, got overrides=%+v", routing.snapshotOverrides())
	}

	// Verify TestXray IS enforced before runner.Start during cost-update restart in ReportNetChanged.
	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: lteWifiPoolID}); err != nil {
		t.Fatalf("Connect lteWifiPool: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	testCallsBefore := adapter.getTestCalls()
	runCallsBefore := countCalls(baseFake.Calls(), "runXray")
	adapter.setFailTest("lte-de.example.invalid", errors.New("CONFIG_INVALID: testXray rejected net swap config"))
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged with TestXray error: %v", err)
	}
	if adapter.getTestCalls() <= testCallsBefore {
		t.Fatal("expected ReportNetChanged to call TestXray before restarting core with updated costs")
	}
	if countCalls(baseFake.Calls(), "runXray") != runCallsBefore {
		t.Fatalf("expected runner.Start NOT to be called when TestXray fails during ReportNetChanged")
	}
	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("actor must NOT reach ConnectedVerified when TestXray fails and core is stopped")
	}
}

func TestFirstBlockRuleSkipsHotAddRuleAndRestartsCore(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
	routing := &fakeRoutingClient{}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 14}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	runBefore := countCalls(fake.Calls(), "runXray")

	// Adding the FIRST block rule creates a new "block" blackhole outbound, so AddRule MUST NOT be used.
	nextBlock := orchestrator.DefaultSettings()
	nextBlock.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:blocked.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
	}
	if _, hotApplied, err := actor.SetSettings(context.Background(), nextBlock); err != nil || !hotApplied {
		t.Fatalf("SetSettings first block rule failed: hot=%v err=%v", hotApplied, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if routing.addRuleCalls != 0 {
		t.Fatalf("expected AddRule NOT to be called when adding first block outbound, got %d calls", routing.addRuleCalls)
	}
	if countCalls(fake.Calls(), "runXray") <= runBefore {
		t.Fatal("expected fast core restart when adding first block outbound")
	}

	tr, err := actor.TestRoute(context.Background(), &enginev1.TestRouteRequest{Domain: "ads.blocked.example"})
	if err != nil || tr.GetViaVpn() || tr.GetOutboundTag() != "block" {
		t.Fatalf("expected block route after restart, got %+v err=%v", tr, err)
	}

	// Adding a SECOND block rule preserves the outbound set ("block" already exists) and DOES hot-apply via AddRule!
	runBeforeSecond := countCalls(fake.Calls(), "runXray")
	nextSecondBlock := orchestrator.DefaultSettings()
	nextSecondBlock.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:blocked.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
		{Pattern: "domain:blocked2.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
	}
	if _, hotApplied, err := actor.SetSettings(context.Background(), nextSecondBlock); err != nil || !hotApplied {
		t.Fatalf("SetSettings second block rule failed: hot=%v err=%v", hotApplied, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if routing.addRuleCalls != 1 {
		t.Fatalf("expected 1 AddRule call when block outbound already exists, got %d", routing.addRuleCalls)
	}
	if countCalls(fake.Calls(), "runXray") != runBeforeSecond {
		t.Fatalf("expected zero core restarts on second block rule hot apply, got %d -> %d", runBeforeSecond, countCalls(fake.Calls(), "runXray"))
	}
}

func TestStaleSignalDegradedForNonActivePoolNodeIgnoredWhenPinned(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolEntryID := ids[0]

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId:   poolEntryID,
		TargetTag: "wifi-de",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Switch and pin onto lte-de.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolEntryID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal wifi-de: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	pinnedSt, _ := actor.Status(context.Background())
	if pinnedSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || pinnedSt.GetActiveOutboundTag() != "lte-de" {
		t.Fatalf("expected ConnectedVerified pinned on lte-de, got %+v", pinnedSt)
	}

	// Late/stale SignalDegraded naming wifi-de MUST be ignored while active/pinned on lte-de.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolEntryID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal stale wifi-de: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	afterStale, _ := actor.Status(context.Background())
	if afterStale.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || afterStale.GetActiveOutboundTag() != "lte-de" {
		t.Fatalf("stale wifi-de signal must not degrade pinned lte-de session, got %+v", afterStale)
	}
}

func TestReportNetChangedCallerCancelDoesNotStrandInSwitching(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testFourNodePoolConfig)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Pin node-2 so ReportNetChanged enters res.needClearOverride == true.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    poolID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "node-2" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	netCtx, cancelNet := context.WithCancel(context.Background())
	routing.mu.Lock()
	routing.overrideHook = func(c context.Context, _ string, target string) error {
		if target == "" {
			cancelNet()
			<-c.Done()
			return c.Err()
		}
		return nil
	}
	routing.mu.Unlock()

	wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
	err = actor.ReportNetChanged(netCtx, netwatch.NetChangedEvent{IfName: "Wi-Fi", Fingerprint: wifiFP})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from ReportNetChanged, got %v", err)
	}

	// FSM MUST NOT remain stuck in StateSwitching; TR-19 -> Verifying -> ConnectedVerified must complete.
	recovered := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if recovered.GetActiveOutboundTag() != "multi-pool" {
		t.Fatalf("expected active tag reset to multi-pool, got %q", recovered.GetActiveOutboundTag())
	}
}

func TestCheckBalancerDriftDoesNotClearEarlyWithSiblingQuarantine(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testFourNodePoolConfig)
	poolID := ids[0]

	var mu sync.Mutex
	now := time.Unix(1795608000, 0)
	clockFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advanceClock := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(clockFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Quarantine node-1 at t=0 (expires at t=2m), switching to node-2.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade node-1: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "node-2" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Advance 1m and quarantine node-2 at t=1m (expires at t=3m), switching to node-3.
	advanceClock(1 * time.Minute)
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-2",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade node-2: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "node-3" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// At t=2m10s, node-1 expired, but node-2 is still quarantined until t=3m -> override MUST NOT clear!
	advanceClock(70 * time.Second)
	routing.setDrift("node-2", "node-2", "node-3")
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift at t=2m10s: %v", err)
	}
	overrides := routing.snapshotOverrides()
	if len(overrides) == 0 || overrides[len(overrides)-1] != (overrideCall{BalancerTag: "multi-pool", Target: "node-3"}) {
		t.Fatalf("expected override held at node-3 while sibling node-2 remains quarantined, got %+v", overrides)
	}

	// At t=3m10s, node-2 has also expired -> override MUST now clear with empty target "".
	advanceClock(1 * time.Minute)
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift at t=3m10s: %v", err)
	}
	overrides = routing.snapshotOverrides()
	last := overrides[len(overrides)-1]
	if last.BalancerTag != "multi-pool" || last.Target != "" {
		t.Fatalf("expected override cleared once all entry nodes expired, got %+v", overrides)
	}
}

func countCalls(calls []string, name string) int {
	n := 0
	for _, c := range calls {
		if c == name {
			n++
		}
	}
	return n
}
