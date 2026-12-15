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
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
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
	getInfoHook      func(ctx context.Context, balancerTag string) (*orchestrator.BalancerInfo, error)
	overrideHook     func(ctx context.Context, balancerTag, target string) error
	overrideCalls    []overrideCall
	getInfoCalls     int
	addRuleCalls     int
	lastAddRuleCount int
	lastShouldAppend bool
}

func (f *fakeRoutingClient) GetBalancerInfo(ctx context.Context, _ int, balancerTag string) (*orchestrator.BalancerInfo, error) {
	f.mu.Lock()
	hook := f.getInfoHook
	f.getInfoCalls++
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx, balancerTag)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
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

	// Re-pin by degrading lte-de -> wifi-de, then verify NetChanged clears override without modifying provider balancer costs.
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

	// NetChanged to CELLULAR -> clears quarantine and resets override without modifying provider balancer costs.
	runCountBeforeNetChange := countCalls(fake.Calls(), "runXray")
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Cellular",
		Fingerprint: cellFP,
	}); err != nil {
		t.Fatalf("ReportNetChanged cellular: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if countCalls(fake.Calls(), "runXray") != runCountBeforeNetChange {
		t.Fatalf("expected NetChanged not to restart running core for balancer cost rewrite, got runXray %d -> %d", runCountBeforeNetChange, countCalls(fake.Calls(), "runXray"))
	}

	// Switch back to WIFI -> also keeps running core and preserves provider balancer config.
	wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Wi-Fi",
		Fingerprint: wifiFP,
	}); err != nil {
		t.Fatalf("ReportNetChanged wifi: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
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
			ov = protowire.AppendTag(ov, 2, protowire.BytesType)
			ov = protowire.AppendString(ov, "wifi-de")
			var pt []byte
			pt = protowire.AppendTag(pt, 1, protowire.BytesType)
			pt = protowire.AppendString(pt, "lte-de")
			pt = protowire.AppendTag(pt, 1, protowire.BytesType)
			pt = protowire.AppendString(pt, "wifi-de")
			var bm []byte
			bm = protowire.AppendTag(bm, 5, protowire.BytesType)
			bm = protowire.AppendBytes(bm, ov)
			bm = protowire.AppendTag(bm, 6, protowire.BytesType)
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
	routing.setDrift("", "wifi-de")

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
	routing.setDrift("", "lte-de")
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
	runner := orchestrator.NewInProcRunner(adapter)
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
		orchestrator.WithCoreRunner(runner),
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

	// Verify TestXray IS enforced before runner.Start when ReportNetChanged resumes from Offline (core stopped).
	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: lteWifiPoolID}); err != nil {
		t.Fatalf("Connect lteWifiPool: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalNetDown,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		Detail:     "offline 3s debounce",
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal net down: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)
	_ = runner.Stop(context.Background())

	testCallsBefore := adapter.getTestCalls()
	runCallsBefore := countCalls(baseFake.Calls(), "runXray")
	adapter.setFailTest("lte-de.example.invalid", errors.New("CONFIG_INVALID: testXray rejected net swap config"))
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged with TestXray error: %v", err)
	}
	if adapter.getTestCalls() <= testCallsBefore {
		t.Fatal("expected ReportNetChanged from Offline to call TestXray before starting core")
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

type recordingWatchdogHooks struct {
	mu         sync.Mutex
	starts     []orchestrator.WatchdogStartParams
	stops      int
	netChanges []time.Duration
	startErr   error
	startHook  func(orchestrator.WatchdogStartParams) error
}

func (r *recordingWatchdogHooks) OnTunnelStarted(_ context.Context, params orchestrator.WatchdogStartParams) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.startHook != nil {
		if err := r.startHook(params); err != nil {
			return err
		}
	}
	if r.startErr != nil {
		return r.startErr
	}
	r.starts = append(r.starts, params)
	return nil
}

func (r *recordingWatchdogHooks) OnTunnelStopped() {
	r.mu.Lock()
	r.stops++
	r.mu.Unlock()
}

func (r *recordingWatchdogHooks) OnNetChanged(softStart time.Duration) {
	r.mu.Lock()
	r.netChanges = append(r.netChanges, softStart)
	r.mu.Unlock()
}

func (r *recordingWatchdogHooks) snapshotStarts() []orchestrator.WatchdogStartParams {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]orchestrator.WatchdogStartParams(nil), r.starts...)
}

func TestPoolTagsAndSyncResetOnExpiryAndNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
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
	wdHooks := &recordingWatchdogHooks{}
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
		orchestrator.WithWatchdogHooks(wdHooks),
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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	starts := wdHooks.snapshotStarts()
	if len(starts) != 1 || starts[0].OutboundTag != "auto-pool" || !slices.Equal(starts[0].PoolTags, []string{"wifi-de", "lte-de"}) {
		t.Fatalf("expected initial PoolTags=[wifi-de lte-de] for auto-pool, got %+v", starts)
	}

	// Degrade wifi-de -> pin lte-de (Watchdog must watch lte-de without PoolTags, SQLite active_outbound_tag=lte-de).
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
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
	starts = wdHooks.snapshotStarts()
	if len(starts) != 2 || starts[1].OutboundTag != "lte-de" || len(starts[1].PoolTags) != 0 {
		t.Fatalf("expected pinned lte-de watchdog without PoolTags, got %+v", starts)
	}

	// Expiry must synchronously reset Xray override, Watchdog (auto-pool + PoolTags), FSM, and SQLite.
	advanceClock(3 * time.Minute)
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift expiry: %v", err)
	}
	stAfterExp, _ := actor.Status(context.Background())
	srvAfterExp, _ := ss.GetServer(context.Background(), poolID)
	starts = wdHooks.snapshotStarts()
	if stAfterExp.GetActiveOutboundTag() != "auto-pool" || srvAfterExp.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("expected FSM and SQLite reset to auto-pool on expiry, got fsm=%q db=%q", stAfterExp.GetActiveOutboundTag(), srvAfterExp.ActiveOutboundTag)
	}
	if len(starts) != 3 || starts[2].OutboundTag != "auto-pool" || !slices.Equal(starts[2].PoolTags, []string{"wifi-de", "lte-de"}) {
		t.Fatalf("expected watchdog restarted with PoolTags on expiry, got %+v", starts)
	}

	// Pin wifi-de via lte-de degradation, then NetChanged must reset Xray/Watchdog/FSM/SQLite synchronously.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "lte-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal lte-de: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	stAfterNet := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	srvAfterNet, _ := ss.GetServer(context.Background(), poolID)
	starts = wdHooks.snapshotStarts()
	if stAfterNet.GetActiveOutboundTag() != "auto-pool" || srvAfterNet.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("expected FSM and SQLite reset to auto-pool on NetChanged, got fsm=%q db=%q", stAfterNet.GetActiveOutboundTag(), srvAfterNet.ActiveOutboundTag)
	}
	if len(starts) != 5 || starts[4].OutboundTag != "auto-pool" || !slices.Equal(starts[4].PoolTags, []string{"wifi-de", "lte-de"}) {
		t.Fatalf("expected watchdog restarted with PoolTags on NetChanged, got %+v", starts)
	}
}

func TestWatchdogAdapterPassesPoolTagsAndStartErrorNotIgnored(t *testing.T) {
	var expvarOutbounds any = map[string]watchdog.TrafficCounters{
		"wifi-de": {Uplink: 100, Downlink: 200},
		"lte-de":  {Uplink: 300, Downlink: 400},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"stats": map[string]any{"outbound": expvarOutbounds}})
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	mPort, _ := strconv.Atoi(u.Port())

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()
	wa := orchestrator.NewWatchdogAdapter(wd)
	if err := wa.OnTunnelStarted(context.Background(), orchestrator.WatchdogStartParams{
		EntryID:     "e1",
		OutboundTag: "auto-pool",
		PoolTags:    []string{"wifi-de", "lte-de"},
		Ports:       patcher.AllocatedPorts{ProbePort: 19002, MetricsPort: mPort},
	}); err != nil {
		t.Fatalf("WatchdogAdapter.OnTunnelStarted: %v", err)
	}
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("expected Watchdog.Step to poll PoolTags via WatchdogAdapter, got %v", err)
	}

	// Start error on WatchdogHooks must NOT be ignored by Actor.
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigB)
	badHooks := &recordingWatchdogHooks{startErr: errors.New("watchdog: no statistics endpoint")}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithWatchdogHooks(badHooks),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("expected Fault when watchdog start fails, got %+v", faultSt)
	}
}

func TestOverrideReappliedAfterSettingsRestartAndRollback(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.ApplyingRollbackTimeout = 50 * time.Millisecond
	timers.Phase2VerifyTimeout = 200 * time.Millisecond

	var failApplyPhase2 atomic.Bool
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if p.IsAfterApply && failApplyPhase2.Load() {
				return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// SetSettings MTU change restarts Xray -> must re-apply OverrideBalancerTarget("auto-pool", "lte-de").
	beforeApply := len(routing.snapshotOverrides())
	s1 := orchestrator.DefaultSettings()
	s1.Mtu = 1400
	if _, hot, err := actor.SetSettings(context.Background(), s1); err != nil || !hot {
		t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	ovs := routing.snapshotOverrides()
	if len(ovs) <= beforeApply || ovs[len(ovs)-1] != (overrideCall{BalancerTag: "auto-pool", Target: "lte-de"}) {
		t.Fatalf("expected override re-applied to lte-de after SetSettings core restart, got %+v", ovs)
	}

	// Rollback after failed SetSettings restarts Xray -> must also re-apply OverrideBalancerTarget("auto-pool", "lte-de").
	failApplyPhase2.Store(true)
	beforeRollback := len(ovs)
	s2 := orchestrator.DefaultSettings()
	s2.Mtu = 1380
	if _, hot, err := actor.SetSettings(context.Background(), s2); err != nil || !hot {
		t.Fatalf("SetSettings rollback case: hot=%v err=%v", hot, err)
	}
	rolled := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if rolled.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
		t.Fatalf("expected ROLLBACK_APPLIED, got %+v", rolled)
	}
	ovs = routing.snapshotOverrides()
	if len(ovs) <= beforeRollback || ovs[len(ovs)-1] != (overrideCall{BalancerTag: "auto-pool", Target: "lte-de"}) {
		t.Fatalf("expected override re-applied to lte-de after rollback core restart, got %+v", ovs)
	}
}

func TestBrokenManualCandidateSkippedAndFailoverLoadErrorDoesNotHang(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	// Add a broken manual entry (missing Vault secret) and a valid manual entry.
	broken, err := actorManualSeed(t, ss, vault, "vless://11111111-1111-4111-8111-111111111111@broken.example.invalid:443?type=tcp#Broken", true)
	if err != nil {
		t.Fatalf("seed broken manual: %v", err)
	}
	valid, err := actorManualSeed(t, ss, vault, "vless://22222222-2222-4222-8222-222222222222@valid.example.invalid:443?type=tcp#Valid", false)
	if err != nil {
		t.Fatalf("seed valid manual: %v", err)
	}

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{}); err != nil {
		t.Fatalf("Connect with one broken manual server must succeed on valid server, got: %v", err)
	}
	cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if cur.GetActiveEntryId() != valid || cur.GetActiveEntryId() == broken {
		t.Fatalf("expected valid server %s, got %s", valid, cur.GetActiveEntryId())
	}

	// Delete valid server's secret so loadCandidateServers fails during failover -> must transition to Fault, not hang in Failover.
	_ = vault.DeleteSecret(context.Background(), "manual_server:"+valid)
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    valid,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("expected Fault instead of hanging in Failover, got %+v", faultSt)
	}
}

func actorManualSeed(t *testing.T, ss *store.SubscriptionStore, vault *store.Vault, uri string, deleteSecret bool) (string, error) {
	t.Helper()
	entry, err := subscription.ParseVLESSLink(uri, "")
	if err != nil {
		return "", err
	}
	ref := "manual_server:" + entry.EntryID
	if !deleteSecret {
		if err := vault.PutSecret(context.Background(), ref, []byte(uri)); err != nil {
			return "", err
		}
	}
	if err := ss.SaveManualServer(context.Background(), entry, ref); err != nil {
		return "", err
	}
	return entry.EntryID, nil
}

// R1: Ambiguous GetBalancerInfo (multiple PrincipleTargets or RPC error with multi-node srv.Nodes)
// must NOT quarantine the first PrincipleTarget or srv.Nodes[0] without proof of failure.
func TestR1_AmbiguousPoolDegradationDoesNotQuarantineUnprovenNode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		getInfoErr error
	}{
		{name: "multiple_principle_targets"},
		{name: "get_balancer_info_error", getInfoErr: errors.New("rpc unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
			poolID := ids[0]

			routing := &fakeRoutingClient{getInfoErr: tc.getInfoErr}
			routing.setDrift("", "wifi-de", "lte-de")

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 5 * time.Second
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

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:       watchdog.SignalDegraded,
				EntryID:    poolID,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("HandleWatchdogSignal: %v", err)
			}

			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				s, _ := actor.Status(context.Background())
				if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-de" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			cur, _ := actor.Status(context.Background())
			if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || cur.GetActiveOutboundTag() != "wifi-de" {
				t.Fatalf("expected wifi-de NOT quarantined on ambiguous signal (switch to wifi-de, not lte-de); got %+v", cur)
			}
		})
	}
}

const testPoolWithFallbackOutsideSelector = `{
  "remarks": "🇪🇺 Fallback Pool",
  "routing": {
    "balancers": [
      {"tag": "auto-pool", "selector": ["wifi-"], "fallbackTag": "fallback-us"}
    ]
  },
  "outbounds": [
    {
      "tag": "wifi-de",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "wifi-de.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000011"}]}]}
    },
    {
      "tag": "wifi-nl",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "wifi-nl.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000012"}]}]}
    },
    {
      "tag": "fallback-us",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "fallback-us.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000013"}]}]}
    }
  ]
}`

// R2 & R3:
// R2: pickLiveNodeCandidate must NOT select nodes outside the active balancer's selector (e.g. fallback-us).
// R3: poolTagsForTarget MUST include proxy fallbackTag outside selector so Watchdog monitors its traffic & stall.
func TestR2R3_SelectorOnlyOverrideAndFallbackTagIncludedInPoolTags(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolWithFallbackOutsideSelector, testVlessConfigB)
	poolID, backupID := ids[0], ids[1]

	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}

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
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 14}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// R3: Watchdog PoolTags must include both selector matches ("wifi-de", "wifi-nl") AND proxy fallbackTag ("fallback-us").
	starts := wdHooks.snapshotStarts()
	if len(starts) == 0 {
		t.Fatal("expected OnTunnelStarted call")
	}
	wantPool := []string{"wifi-de", "wifi-nl", "fallback-us"}
	if !slices.Equal(starts[0].PoolTags, wantPool) {
		t.Fatalf("expected PoolTags=%v (including proxy fallbackTag), got %v", wantPool, starts[0].PoolTags)
	}

	// Degrade wifi-de -> switches to wifi-nl.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade wifi-de: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-nl" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s, _ := actor.Status(context.Background()); s.GetActiveOutboundTag() != "wifi-nl" {
		t.Fatalf("expected switch to wifi-nl, got %+v", s)
	}

	// R2: Degrade wifi-nl -> fallback-us is outside selector ["wifi-"], so actor must escalate to backupID
	// and NEVER call OverrideBalancerTarget("auto-pool", "fallback-us").
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-nl",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade wifi-nl: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveEntryId() == backupID {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	finalSt, _ := actor.Status(context.Background())
	if finalSt.GetActiveEntryId() != backupID {
		t.Fatalf("expected entry failover to %s instead of overriding outside selector, got %+v", backupID, finalSt)
	}
	for _, ov := range routing.snapshotOverrides() {
		if ov.Target == "fallback-us" {
			t.Fatalf("must NOT OverrideBalancerTarget to fallback-us outside selector, got %+v", routing.snapshotOverrides())
		}
	}
}

// R4: Connect with TargetTag on a balancer entry must apply OverrideBalancerTarget on the pool;
// if OverrideBalancerTarget fails, Watchdog must monitor the whole pool instead of monitoring the single node unpinned.
func TestR4_ConnectWithNodeTargetTagAppliesOverrideOrFallsBackToPoolMonitoring(t *testing.T) {
	t.Run("override_succeeds_on_connect", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		routing := &fakeRoutingClient{}
		wdHooks := &recordingWatchdogHooks{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   ids[0],
			TargetTag: "wifi-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if cur.GetActiveOutboundTag() != "wifi-de" {
			t.Fatalf("expected active tag wifi-de, got %q", cur.GetActiveOutboundTag())
		}
		ovs := routing.snapshotOverrides()
		if len(ovs) == 0 || ovs[0] != (overrideCall{BalancerTag: "auto-pool", Target: "wifi-de"}) {
			t.Fatalf("expected OverrideBalancerTarget(auto-pool, wifi-de) during Connect, got %+v", ovs)
		}
		starts := wdHooks.snapshotStarts()
		if len(starts) != 1 || starts[0].OutboundTag != "wifi-de" || len(starts[0].PoolTags) != 0 {
			t.Fatalf("expected single-node watchdog monitoring on pinned wifi-de, got %+v", starts)
		}
	})

	t.Run("override_fails_falls_back_to_pool_monitoring", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		routing := &fakeRoutingClient{overrideErr: errors.New("override rpc failed")}
		wdHooks := &recordingWatchdogHooks{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   ids[0],
			TargetTag: "wifi-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if cur.GetActiveOutboundTag() != "auto-pool" {
			t.Fatalf("expected fallback active tag auto-pool when override fails, got %q", cur.GetActiveOutboundTag())
		}
		starts := wdHooks.snapshotStarts()
		if len(starts) != 1 || starts[0].OutboundTag != "auto-pool" || !slices.Equal(starts[0].PoolTags, []string{"wifi-de", "lte-de"}) {
			t.Fatalf("expected Watchdog pool monitoring with PoolTags=[wifi-de lte-de] when override fails, got %+v", starts)
		}
	})
}

// R5: ReportNetChanged must NOT ignore OverrideBalancerTarget(..., "") errors or switch FSM/SQLite/Watchdog
// onto the pool while Xray remains pinned on a node.
func TestR5_NetChangedOverrideClearFailureDoesNotDesyncFSMAndSQLite(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	adapter := &switchFailAdapter{Adapter: baseFake}
	runner := orchestrator.NewInProcRunner(adapter)
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	timers.Phase2VerifyTimeout = 100 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   poolID,
		TargetTag: "lte-de",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Force OverrideBalancerTarget("", "") to fail AND prevent replacement core restart via TestXray error.
	routing.mu.Lock()
	routing.overrideErr = errors.New("clear override failed")
	routing.mu.Unlock()
	adapter.setFailTest("", errors.New("CONFIG_INVALID: testXray blocked replacement"))

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	_ = actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})

	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("expected Fault when clear override and core replacement both fail, got %+v", faultSt)
	}
	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if srvDB.ActiveOutboundTag != "lte-de" {
		t.Fatalf("SQLite active_outbound_tag must NOT flip to auto-pool when clear override fails, got %q", srvDB.ActiveOutboundTag)
	}
	for _, s := range wdHooks.snapshotStarts() {
		if s.OutboundTag == "auto-pool" {
			t.Fatalf("Watchdog must NOT switch to auto-pool while old core stays pinned: %+v", s)
		}
	}
}

// R6: Watchdog start error during NetChanged or Rollback must retry Watchdog start before Phase 2
// and NEVER allow ConnectedVerified without active Watchdog monitoring.
func TestR6_WatchdogFailureInNetChangedAndRollbackNeverVerifiesWithoutMonitoring(t *testing.T) {
	t.Run("net_changed_watchdog_always_fails_reaches_fault", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testFourNodePoolConfig)

		var failWD atomic.Bool
		wdHooks := &recordingWatchdogHooks{
			startHook: func(_ orchestrator.WatchdogStartParams) error {
				if failWD.Load() {
					return errors.New("watchdog start unavailable")
				}
				return nil
			},
		}
		timers := orchestrator.DefaultTimers()
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

		if err := actor.ReportNetworkLost(context.Background()); err != nil {
			t.Fatalf("ReportNetworkLost: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)

		failWD.Store(true)
		wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
		_ = actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Wi-Fi", Fingerprint: wifiFP})

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault instead of Verified without Watchdog monitoring, got %+v", faultSt)
		}
	})

	t.Run("rollback_watchdog_transient_fail_retries_start_before_verified", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

		var failNextStart atomic.Bool
		var attempts atomic.Int32
		wdHooks := &recordingWatchdogHooks{
			startHook: func(_ orchestrator.WatchdogStartParams) error {
				n := attempts.Add(1)
				// Start #1: initial Connect (ok); #2: Applying restart (ok); #3: Rollback start (fail once); #4: retry in beginPhase2 (ok).
				if n == 3 && failNextStart.Load() {
					return errors.New("transient watchdog start failure")
				}
				return nil
			},
		}
		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 50 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply {
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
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

		failNextStart.Store(true)
		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}

		rolled := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if rolled.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			t.Fatalf("expected ROLLBACK_APPLIED, got %+v", rolled)
		}
		if got := attempts.Load(); got < 4 {
			t.Fatalf("expected Watchdog OnTunnelStarted to be retried after rollback failure, got %d attempts", got)
		}
	})
}

// R7: Stale Watchdog signals from a prior SessionID for the same EntryID must be ignored.
func TestR7_StaleWatchdogSessionIDSignalsIgnoredOnSameEntry(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
	entryA := ids[0]

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect 1: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	sess1 := wd.ActiveSessionID()
	if sess1 == 0 {
		t.Fatal("expected non-zero Watchdog session ID on first connect")
	}

	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect 2: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	sess2 := wd.ActiveSessionID()
	if sess2 <= sess1 {
		t.Fatalf("expected new Watchdog session ID > %d, got %d", sess1, sess2)
	}

	// Inject stale SignalDegraded and SignalNetDown from sess1 on the SAME entryA.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		SessionID:   sess1,
		EntryID:     entryA,
		OutboundTag: "proxy",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("stale SignalDegraded: %v", err)
	}
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:      watchdog.SignalNetDown,
		SessionID: sess1,
		EntryID:   entryA,
	}); err != nil {
		t.Fatalf("stale SignalNetDown: %v", err)
	}

	cur, _ := actor.Status(context.Background())
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("stale session %d signals must not disrupt session %d; got %+v", sess1, sess2, cur)
	}
}

// R8: CheckBalancerDrift must apply post-reset state/DB/Watchdog/drift-timer synchronously via a.ctx
// even if caller ctx expires right after OverrideBalancerTarget("", "") succeeds.
func TestR8_CheckBalancerDriftSyncsAfterResetEvenIfCallerCtxExpires(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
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

	driftCtx, cancelDrift := context.WithCancel(context.Background())
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "" {
				// Simulate caller ctx expiring right as OverrideBalancerTarget("", "") returns nil.
				cancelDrift()
			}
			return nil
		},
	}
	wdHooks := &recordingWatchdogHooks{}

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
		orchestrator.WithWatchdogHooks(wdHooks),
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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	advanceClock(3 * time.Minute)
	if err := actor.CheckBalancerDrift(driftCtx); err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}

	// Immediately after CheckBalancerDrift returns (without relying on a.do async execution), SQLite and Watchdog must already be synced.
	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if srvDB.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("expected SQLite active_outbound_tag=auto-pool immediately after CheckBalancerDrift, got %q", srvDB.ActiveOutboundTag)
	}
	starts := wdHooks.snapshotStarts()
	last := starts[len(starts)-1]
	if last.OutboundTag != "auto-pool" || !slices.Equal(last.PoolTags, []string{"wifi-de", "lte-de"}) {
		t.Fatalf("expected Watchdog restarted on auto-pool immediately after CheckBalancerDrift, got %+v", last)
	}
}

// R9: Watchdog start error in onCoreStarted must NOT be classified as DEAD_PIPE or quarantine healthy nodes/servers.
func TestR9_WatchdogStartFailureDoesNotReportDeadPipeOrQuarantineHealthyServers(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)

	badHooks := &recordingWatchdogHooks{startErr: errors.New("watchdog: no statistics endpoint")}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdogHooks(badHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("watchdog start failure must NOT be labeled DEAD_PIPE, got %+v", faultSt)
	}

	for _, id := range ids {
		srv, gErr := ss.GetServer(context.Background(), id)
		if gErr != nil {
			t.Fatalf("GetServer(%s): %v", id, gErr)
		}
		if srv.QuarantineUntilUnix != 0 {
			t.Fatalf("healthy server %s must NOT be quarantined on watchdog start failure, got until=%d", id, srv.QuarantineUntilUnix)
		}
	}
	tl, _ := actor.Timeline(context.Background(), 50, 0)
	for _, e := range tl {
		if e.GetTransitionId() == "TR-06" || e.GetTransitionId() == "TR-09" {
			t.Fatalf("watchdog start failure must NOT go through Degraded/Quarantine, saw %s in timeline", e.GetTransitionId())
		}
	}
}

// R10: Delayed OverrideBalancerTarget error from a canceled Applying worker must NOT stop the shared runner after rollback.
func TestR10_DelayedCanceledOverrideErrorDoesNotStopRunnerAfterRollback(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(fake)
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var blockOverride atomic.Bool
	overrideStarted := make(chan struct{}, 1)
	overrideReturned := make(chan struct{}, 1)
	releaseOverride := make(chan struct{})

	routing := &fakeRoutingClient{
		overrideHook: func(ctx context.Context, _ string, target string) error {
			if target == "wifi-de" && blockOverride.CompareAndSwap(true, false) {
				select {
				case overrideStarted <- struct{}{}:
				default:
				}
				<-ctx.Done()
				<-releaseOverride
				select {
				case overrideReturned <- struct{}{}:
				default:
				}
				return errors.New("late override failure after cancel")
			}
			return nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.ApplyingRollbackTimeout = 40 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	blockOverride.Store(true)
	next := orchestrator.DefaultSettings()
	next.Mtu = 1400
	if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
		t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
	}

	select {
	case <-overrideStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Applying worker OverrideBalancerTarget")
	}

	// Wait for 15s rollback timeout to complete and restore ConnectedVerified on the shared runner.
	rolled := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if rolled.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
		t.Fatalf("expected ROLLBACK_APPLIED, got %+v", rolled)
	}

	// Unblock the stale Applying worker so it returns an error; it must NOT stop the restored runner!
	close(releaseOverride)
	select {
	case <-overrideReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale override hook to return")
	}

	cur, _ := actor.Status(context.Background())
	if !runner.IsRunning() {
		t.Fatal("stale canceled OverrideBalancerTarget error stopped the shared runner after rollback")
	}
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected ConnectedVerified to remain intact after stale override error, got %+v", cur)
	}
}

// R12: After Disconnect with an active node pin, a fresh Connect without TargetTag selects the pool
// AND synchronizes SQLite servers.active_outbound_tag back to the pool tag.
func TestR12_DisconnectAfterPinSyncsSQLiteActiveTagOnReconnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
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
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect 1: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Pin lte-de via degradation.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade wifi-de: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	srvPinned, err := ss.GetServer(context.Background(), poolID)
	if err != nil || srvPinned.ActiveOutboundTag != "lte-de" {
		t.Fatalf("expected SQLite active_outbound_tag=lte-de while pinned, got %q err=%v", srvPinned.ActiveOutboundTag, err)
	}

	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}

	// Reconnect without TargetTag -> must select auto-pool AND update SQLite active_outbound_tag=auto-pool.
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect 2: %v", err)
	}
	reconnected := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	srvAfter, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer after reconnect: %v", err)
	}
	if reconnected.GetActiveOutboundTag() != "auto-pool" || srvAfter.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("expected FSM and SQLite active tag reset to auto-pool after disconnect+reconnect, got fsm=%q db=%q",
			reconnected.GetActiveOutboundTag(), srvAfter.ActiveOutboundTag)
	}
}

// R1: One PrincipleTarget A alongside a distinct proxy fallbackTag B is ambiguous and must NOT quarantine A.
func TestR1_SinglePrincipleTargetWithProxyFallbackDoesNotQuarantine(t *testing.T) {
	const oneSelectorWithFallback = `{
  "remarks": "🇪🇺 Single Selector + Proxy Fallback",
  "routing": {
    "balancers": [
      {"tag": "auto-pool", "selector": ["wifi-"], "fallbackTag": "fallback-us"}
    ]
  },
  "outbounds": [
    {
      "tag": "wifi-de",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "wifi-de.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000011"}]}]}
    },
    {
      "tag": "fallback-us",
      "protocol": "vless",
      "settings": {"vnext": [{"address": "fallback-us.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000013"}]}]}
    }
  ]
}`
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, oneSelectorWithFallback, testVlessConfigB)
	poolID, backupID := ids[0], ids[1]

	routing := &fakeRoutingClient{}
	routing.setDrift("", "wifi-de")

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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalDegraded,
		EntryID:    poolID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "wifi-de" {
			break
		}
		if s.GetActiveEntryId() == backupID {
			t.Fatalf("wifi-de was wrongly quarantined on ambiguous PrincipleTarget + proxy fallback, causing failover to %s", backupID)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cur, _ := actor.Status(context.Background())
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || cur.GetActiveEntryId() != poolID || cur.GetActiveOutboundTag() != "wifi-de" {
		t.Fatalf("expected poolID pinned to unquarantined wifi-de, got %+v", cur)
	}
}

// R2 & R4: Connect with TargetTag equal to a balancer fallbackTag outside selector must NOT send
// OverrideBalancerTarget, and must monitor and persist the pool ("auto-pool").
func TestR2_ConnectTargetTagOutsideSelectorDoesNotOverrideFirstPool(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolWithFallbackOutsideSelector)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   poolID,
		TargetTag: "fallback-us",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if cur.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("expected active tag auto-pool for unoverridden fallback outside selector, got %q", cur.GetActiveOutboundTag())
	}
	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if srvDB.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("expected SQLite active_outbound_tag=auto-pool, got %q", srvDB.ActiveOutboundTag)
	}
	if ovs := routing.snapshotOverrides(); len(ovs) != 0 {
		t.Fatalf("must NOT call OverrideBalancerTarget when TargetTag is outside selector, got %+v", ovs)
	}
	starts := wdHooks.snapshotStarts()
	wantPool := []string{"wifi-de", "wifi-nl", "fallback-us"}
	if len(starts) != 1 || starts[0].OutboundTag != "auto-pool" || !slices.Equal(starts[0].PoolTags, wantPool) {
		t.Fatalf("expected pool Watchdog monitoring auto-pool with %v, got %+v", wantPool, starts)
	}
}

// R8: Drift timer must NOT be lost when the first callActor in CheckBalancerDrift times out (actor busy > 2s).
func TestR8_DriftTimerNotLostWhenFirstCallActorTimesOut(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var mu sync.Mutex
	now := time.Unix(1795608000, 0)
	var blockClock atomic.Bool
	clockEntered := make(chan struct{}, 1)
	releaseClock := make(chan struct{})
	clockFn := func() time.Time {
		if blockClock.CompareAndSwap(true, false) {
			select {
			case clockEntered <- struct{}{}:
			default:
			}
			<-releaseClock
		}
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
	timers.BalancerDriftCheckInterval = 25 * time.Millisecond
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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Block the actor loop inside SetSettings's now() call so CheckBalancerDrift's first callActor times out.
	blockClock.Store(true)
	setDone := make(chan error, 1)
	go func() {
		next := orchestrator.DefaultSettings()
		next.MinimizeToTray = false
		_, _, sErr := actor.SetSettings(context.Background(), next)
		setDone <- sErr
	}()
	select {
	case <-clockEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for actor loop to block in clockFn")
	}

	shortCtx, cancelShort := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelShort()
	if err := actor.CheckBalancerDrift(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		close(releaseClock)
		t.Fatalf("expected context.DeadlineExceeded from CheckBalancerDrift while actor busy, got %v", err)
	}

	// Advance past 2m quarantine expiry and unblock actor; drift timer MUST still fire automatically and clear override!
	advanceClock(3 * time.Minute)
	close(releaseClock)
	if err := <-setDone; err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetActiveOutboundTag() == "auto-pool" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	finalSt, _ := actor.Status(context.Background())
	if finalSt.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("drift timer was lost after first callActor timeout; activeTag=%q", finalSt.GetActiveOutboundTag())
	}
}

// R9: Watchdog start error after override, core-switch restart, or quarantine expiry
// must retry / reach Fault like Connect without DEAD_PIPE or node/entry quarantine.
func TestR9_WatchdogStartErrorAfterOverrideRestartAndExpiry(t *testing.T) {
	t.Run("after_override_transient_recovers_and_persistent_faults", func(t *testing.T) {
		for _, persistent := range []bool{false, true} {
			name := "transient"
			if persistent {
				name = "persistent"
			}
			t.Run(name, func(t *testing.T) {
				st, ss, vault := openTestActorStore(t)
				fake := libxray.NewFakeAdapter()
				ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
				poolID := ids[0]

				var starts atomic.Int32
				wdHooks := &recordingWatchdogHooks{
					startHook: func(_ orchestrator.WatchdogStartParams) error {
						n := starts.Add(1)
						if n >= 2 && (persistent || n == 2) {
							return errors.New("watchdog start unavailable")
						}
						return nil
					},
				}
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
					orchestrator.WithWatchdogHooks(wdHooks),
					orchestrator.WithTimers(timers),
					orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
						return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
					})),
				)
				if err != nil {
					t.Fatalf("NewActor: %v", err)
				}
				defer func() { _ = actor.Close() }()

				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
					t.Fatalf("Connect: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

				if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
					Kind:        watchdog.SignalDegraded,
					EntryID:     poolID,
					OutboundTag: "wifi-de",
					ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
				}); err != nil {
					t.Fatalf("SignalDegraded: %v", err)
				}

				if persistent {
					faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
					if faultSt.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
						t.Fatalf("watchdog start failure after override must NOT emit DEAD_PIPE, got %+v", faultSt)
					}
					for _, id := range ids {
						srv, _ := ss.GetServer(context.Background(), id)
						if srv.QuarantineUntilUnix != 0 {
							t.Fatalf("healthy server %s must NOT be quarantined, got %d", id, srv.QuarantineUntilUnix)
						}
					}
					tl, _ := actor.Timeline(context.Background(), 50, 0)
					for _, e := range tl {
						if e.GetTransitionId() == "TR-09" {
							t.Fatalf("watchdog start failure after override must NOT enter Quarantine (TR-09)")
						}
					}
				} else {
					verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
					if verSt.GetActiveOutboundTag() != "lte-de" {
						t.Fatalf("expected transient watchdog recovery on lte-de, got %+v", verSt)
					}
				}
			})
		}
	})

	t.Run("after_restart_core_for_node_switch", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
		poolID := ids[0]

		var ovCalls atomic.Int32
		routing := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _ string, _ string) error {
				if ovCalls.Add(1) == 1 {
					return errors.New("live override unavailable")
				}
				return nil
			},
		}
		var wdStarts atomic.Int32
		wdHooks := &recordingWatchdogHooks{
			startHook: func(_ orchestrator.WatchdogStartParams) error {
				if wdStarts.Add(1) >= 2 {
					return errors.New("watchdog start unavailable")
				}
				return nil
			},
		}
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
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
			t.Fatalf("watchdog start failure after core restart must NOT emit DEAD_PIPE, got %+v", faultSt)
		}
		for _, id := range ids {
			srv, _ := ss.GetServer(context.Background(), id)
			if srv.QuarantineUntilUnix != 0 {
				t.Fatalf("healthy server %s must NOT be quarantined, got %d", id, srv.QuarantineUntilUnix)
			}
		}
	})

	t.Run("after_quarantine_expiry", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
		poolID := ids[0]

		var mu sync.Mutex
		now := time.Unix(1795608000, 0)
		clockFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}

		var failWD atomic.Bool
		wdHooks := &recordingWatchdogHooks{
			startHook: func(_ orchestrator.WatchdogStartParams) error {
				if failWD.Load() {
					return errors.New("watchdog restart unavailable")
				}
				return nil
			},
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
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(clockFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s, _ := actor.Status(context.Background())
			if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		failWD.Store(true)
		mu.Lock()
		now = now.Add(3 * time.Minute)
		mu.Unlock()
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
			t.Fatalf("watchdog start failure on expiry must NOT emit DEAD_PIPE, got %+v", faultSt)
		}
		for _, id := range ids {
			srv, _ := ss.GetServer(context.Background(), id)
			if srv.QuarantineUntilUnix != 0 {
				t.Fatalf("healthy server %s must NOT be quarantined, got %d", id, srv.QuarantineUntilUnix)
			}
		}
	})
}

// R10: Stale delayed OverrideBalancerTarget callback from restartCoreForNodeSwitch
// must NOT stop the new generation's runner.
func TestR10_DelayedCanceledOverrideInRestartCoreForNodeSwitchDoesNotStopNewRunner(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(fake)
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var ovCalls atomic.Int32
	overrideBlocked := make(chan struct{}, 1)
	overrideReturned := make(chan struct{}, 1)
	releaseOverride := make(chan struct{})
	routing := &fakeRoutingClient{
		overrideHook: func(ctx context.Context, _ string, target string) error {
			n := ovCalls.Add(1)
			if n == 1 && target == "lte-de" {
				// Fail live override to force restartCoreForNodeSwitch.
				return errors.New("live override failed")
			}
			if n == 2 && target == "lte-de" {
				// Inside restartCoreForNodeSwitch: block until canceled, then return late.
				select {
				case overrideBlocked <- struct{}{}:
				default:
				}
				<-ctx.Done()
				<-releaseOverride
				select {
				case overrideReturned <- struct{}{}:
				default:
				}
				return errors.New("late canceled override error")
			}
			return nil
		},
	}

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
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}

	select {
	case <-overrideBlocked:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for restartCoreForNodeSwitch OverrideBalancerTarget")
	}

	// Cancel restartCoreForNodeSwitch via NetChanged and bring up the new runner/session.
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Release stale callback: it MUST NOT stop the active runner!
	close(releaseOverride)
	select {
	case <-overrideReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale override callback to return")
	}

	cur, _ := actor.Status(context.Background())
	if !runner.IsRunning() {
		t.Fatal("stale callback from restartCoreForNodeSwitch stopped the new runner")
	}
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected ConnectedVerified intact, got %+v", cur)
	}
}

// R13: Core switch restart and Apply/Rollback preserve the active second pool instead of resetting to BalancerTags[0].
func TestR13_RestartAndRollbackPreserveSecondPool(t *testing.T) {
	const twoPoolsConfig = `{
  "remarks": "🇪🇺 Two Pools",
  "routing": {
    "balancers": [
      {"tag": "pool-1", "selector": ["n1-"]},
      {"tag": "pool-2", "selector": ["n2-"]}
    ]
  },
  "outbounds": [
    {"tag": "n1-a", "protocol": "vless", "settings": {"vnext": [{"address": "n1a.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000031"}]}]}},
    {"tag": "n2-a", "protocol": "vless", "settings": {"vnext": [{"address": "n2a.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000032"}]}]}},
    {"tag": "n2-b", "protocol": "vless", "settings": {"vnext": [{"address": "n2b.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000033"}]}]}}
  ]
}`
	t.Run("rollback_preserves_second_pool", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, twoPoolsConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 40 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply {
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "pool-2"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}
		rolled := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if rolled.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			t.Fatalf("expected ROLLBACK_APPLIED, got %+v", rolled)
		}
		if rolled.GetActiveOutboundTag() != "pool-2" {
			t.Fatalf("expected rollback to preserve pool-2, got %q", rolled.GetActiveOutboundTag())
		}

		// Subsequent degradation in pool-2 must switch within pool-2, NOT pool-1.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "n2-a",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s, _ := actor.Status(context.Background())
			if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "n2-b" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		for _, ov := range routing.snapshotOverrides() {
			if ov.BalancerTag == "pool-1" {
				t.Fatalf("must NOT touch pool-1 after rollback on pool-2, got %+v", routing.snapshotOverrides())
			}
		}
	})

	t.Run("restartCoreForNodeSwitch_preserves_second_pool", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, twoPoolsConfig)
		poolID := ids[0]

		var ovCalls atomic.Int32
		routing := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _ string, _ string) error {
				if ovCalls.Add(1) == 1 {
					return errors.New("live override failed")
				}
				return nil
			},
		}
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
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "pool-2"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "n2-a",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s, _ := actor.Status(context.Background())
			if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "n2-b" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		ovs := routing.snapshotOverrides()
		if len(ovs) < 2 {
			t.Fatalf("expected override attempts on pool-2, got %+v", ovs)
		}
		for _, ov := range ovs {
			if ov.BalancerTag != "pool-2" {
				t.Fatalf("expected restartCoreForNodeSwitch to use pool-2, got %+v", ovs)
			}
		}
	})
}

type stopFailRunner struct {
	orchestrator.CoreRunner
	mu      sync.Mutex
	failErr error
}

func (r *stopFailRunner) Stop(ctx context.Context) error {
	r.mu.Lock()
	err := r.failErr
	r.mu.Unlock()
	if err != nil {
		return err
	}
	return r.CoreRunner.Stop(ctx)
}

func (r *stopFailRunner) setFailStop(err error) {
	r.mu.Lock()
	r.failErr = err
	r.mu.Unlock()
}

// R14: After clear override error in ReportNetChanged, Stop() failure must prevent TestXray().
func TestR14_NetChangedStopErrorPreventsTestXray(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	adapter := &switchFailAdapter{Adapter: baseFake}
	runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	timers.Phase2VerifyTimeout = 100 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() {
		runner.setFailStop(nil)
		_ = actor.Close()
	}()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "lte-de"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	routing.mu.Lock()
	routing.overrideErr = errors.New("clear override failed")
	routing.mu.Unlock()
	runner.setFailStop(errors.New("stop failed"))
	testCallsBefore := adapter.getTestCalls()

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	_ = actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})

	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("expected Fault when Stop fails before TestXray, got %+v", faultSt)
	}
	if adapter.getTestCalls() != testCallsBefore {
		t.Fatalf("TestXray must NOT be called when runner.Stop fails; before=%d after=%d", testCallsBefore, adapter.getTestCalls())
	}
}

// R15: Canceling caller ctx while ReportNetChanged is queued in cmdCh must NOT leave StateSwitching without clear/finish.
func TestR15_QueuedNetChangedCallerCancelDoesNotLeaveSwitching(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testFourNodePoolConfig)
	poolID := ids[0]

	var blockClock atomic.Bool
	clockEntered := make(chan struct{}, 1)
	releaseClock := make(chan struct{})
	clockFn := func() time.Time {
		if blockClock.CompareAndSwap(true, false) {
			select {
			case clockEntered <- struct{}{}:
			default:
			}
			<-releaseClock
		}
		return time.Unix(1795608000, 0)
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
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

	// Block the actor loop inside SetSettings so ReportNetChanged sits queued in cmdCh.
	blockClock.Store(true)
	setDone := make(chan error, 1)
	go func() {
		next := orchestrator.DefaultSettings()
		next.MinimizeToTray = false
		_, _, sErr := actor.SetSettings(context.Background(), next)
		setDone <- sErr
	}()
	select {
	case <-clockEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for actor loop to block in clockFn")
	}

	netCtx, cancelNet := context.WithCancel(context.Background())
	netDone := make(chan error, 1)
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	go func() {
		netDone <- actor.ReportNetChanged(netCtx, netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()
	time.Sleep(25 * time.Millisecond)

	// Cancel ctx while ReportNetChanged is queued in cmdCh, then unblock actor loop.
	cancelNet()
	if err := <-netDone; !errors.Is(err, context.Canceled) {
		close(releaseClock)
		t.Fatalf("expected context.Canceled from queued ReportNetChanged, got %v", err)
	}
	close(releaseClock)
	if err := <-setDone; err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	recovered := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if recovered.GetActiveOutboundTag() != "multi-pool" {
		t.Fatalf("expected queued NetChanged clear/finish to reset to multi-pool, got %q", recovered.GetActiveOutboundTag())
	}
}

// R16: Expiry and NetChanged after clear must handle SQLite active_outbound_tag write errors and retry without false success.
func TestR16_ActiveTagSQLiteWriteErrorOnExpiryAndNetChanged(t *testing.T) {
	const installTriggerSQL = `
		CREATE TRIGGER fail_active_tag_update
		BEFORE UPDATE OF active_outbound_tag ON servers
		BEGIN
			SELECT RAISE(ABORT, 'simulated sqlite active_outbound_tag failure');
		END;`
	const dropTriggerSQL = `DROP TRIGGER IF EXISTS fail_active_tag_update;`

	t.Run("expiry_retries_without_false_success", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var mu sync.Mutex
		now := time.Unix(1795608000, 0)
		clockFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 25 * time.Millisecond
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

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s, _ := actor.Status(context.Background())
			if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		mu.Lock()
		now = now.Add(3 * time.Minute)
		mu.Unlock()

		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift to return SQLite write error instead of false success")
		}
		srvMid, _ := ss.GetServer(context.Background(), poolID)
		if srvMid.ActiveOutboundTag != "lte-de" {
			t.Fatalf("expected SQLite active_outbound_tag to remain lte-de on failed write, got %q", srvMid.ActiveOutboundTag)
		}

		// Remove the SQLite failure; drift timer must still be armed and retry automatically.
		if _, err := st.DB().Exec(dropTriggerSQL); err != nil {
			t.Fatalf("drop trigger: %v", err)
		}
		deadline = time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			srvAfter, _ := ss.GetServer(context.Background(), poolID)
			cur, _ := actor.Status(context.Background())
			if srvAfter.ActiveOutboundTag == "auto-pool" && cur.GetActiveOutboundTag() == "auto-pool" {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		srvAfter, _ := ss.GetServer(context.Background(), poolID)
		cur, _ := actor.Status(context.Background())
		t.Fatalf("expected drift timer retry to sync active_outbound_tag=auto-pool; db=%q fsm=%q", srvAfter.ActiveOutboundTag, cur.GetActiveOutboundTag())
	})

	t.Run("net_changed_persistent_db_error_faults_no_false_success", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2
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

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "lte-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err == nil {
			t.Fatal("expected ReportNetChanged to fail when active_outbound_tag SQLite write fails")
		}
		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault on persistent active_outbound_tag DB failure, got %+v", faultSt)
		}
	})

	t.Run("net_changed_transient_db_error_retries_and_succeeds", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "" {
					time.AfterFunc(15*time.Millisecond, func() {
						_, _ = st.DB().Exec(dropTriggerSQL)
					})
				}
				return nil
			},
		}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 8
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

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "lte-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("expected transient DB write failure to recover on retry, got %v", err)
		}
		verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		srvAfter, _ := ss.GetServer(context.Background(), poolID)
		if verSt.GetActiveOutboundTag() != "auto-pool" || srvAfter.ActiveOutboundTag != "auto-pool" {
			t.Fatalf("expected FSM and SQLite synced to auto-pool after retry, got fsm=%q db=%q", verSt.GetActiveOutboundTag(), srvAfter.ActiveOutboundTag)
		}
	})
}

// R18 (+ R10 with Watchdog): When NetChanged interrupts restartCoreForNodeSwitch between runner.Start
// and publishing activePatch, Watchdog and coreExited must still be active on the post-NetChanged session,
// and late canceled OverrideBalancerTarget must not stop the active runner.
func TestR10_R18_NetChangedInterruptsRestartWithWatchdogAndCoreExited(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(fake)
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	var ovCalls atomic.Int32
	overrideBlocked := make(chan struct{}, 1)
	overrideReturned := make(chan struct{}, 1)
	releaseOverride := make(chan struct{})
	routing := &fakeRoutingClient{
		overrideHook: func(ctx context.Context, _ string, target string) error {
			n := ovCalls.Add(1)
			if n == 1 && target == "lte-de" {
				return errors.New("live override failed")
			}
			if n == 2 && target == "lte-de" {
				select {
				case overrideBlocked <- struct{}{}:
				default:
				}
				<-ctx.Done()
				<-releaseOverride
				select {
				case overrideReturned <- struct{}{}:
				default:
				}
				return errors.New("late canceled override error")
			}
			return nil
		},
	}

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
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}

	select {
	case <-overrideBlocked:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for restartCoreForNodeSwitch OverrideBalancerTarget")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verSt.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("expected active tag auto-pool after NetChanged, got %q", verSt.GetActiveOutboundTag())
	}

	close(releaseOverride)
	select {
	case <-overrideReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale override callback to return")
	}
	_, _ = actor.Status(context.Background())

	if !runner.IsRunning() {
		t.Fatal("runner stopped by late canceled callback")
	}
	if wd.ActiveSessionID() == 0 {
		t.Fatal("R18: expected active Watchdog session after NetChanged interrupted restart before activePatch publication")
	}

	// Verify coreExited is wired on the post-NetChanged runner via explicit state transition event.
	degradedSeen := make(chan struct{}, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			select {
			case degradedSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	runner.SimulateCrash(1, "simulated core crash after NetChanged")
	select {
	case <-degradedSeen:
	case <-time.After(2 * time.Second):
		cur, _ := actor.Status(context.Background())
		t.Fatalf("R18: expected coreExited to trigger exit handling after SimulateCrash, still in %+v", cur)
	}
}

// R19: After clear in NetChanged succeeds, actor generation must be checked inside the actor
// BEFORE writing SQLite active_outbound_tag so stale NetChanged cannot overwrite a newer session's pin.
func TestR19_NetChangedClearChecksGenerationBeforeSQLiteWrite(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var interceptClear atomic.Bool
	clearEntered := make(chan struct{}, 1)
	releaseClear := make(chan struct{})
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "" && interceptClear.CompareAndSwap(true, false) {
				select {
				case clearEntered <- struct{}{}:
				default:
				}
				<-releaseClear
			}
			return nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "lte-de"}); err != nil {
		t.Fatalf("Connect 1: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	interceptClear.Store(true)
	netDone := make(chan error, 1)
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	go func() {
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case <-clearEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for NetChanged clear")
	}

	// Advance generation via Disconnect + Connect(wifi-de) while NetChanged clear is paused.
	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
		t.Fatalf("Connect 2: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Unblock stale NetChanged clear: it must check generation before SQLite write and NOT overwrite wifi-de.
	close(releaseClear)
	if err := <-netDone; err != nil {
		t.Fatalf("stale NetChanged returned unexpected error: %v", err)
	}
	_, _ = actor.Status(context.Background())

	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if srvDB.ActiveOutboundTag != "wifi-de" {
		t.Fatalf("R19: stale NetChanged overwrote SQLite active_outbound_tag; want wifi-de, got %q", srvDB.ActiveOutboundTag)
	}
}

// R20: Slow GetBalancerInfo returning drift after NetChanged must NOT issue a stale OverrideBalancerTarget.
func TestR20_SlowGetBalancerInfoDoesNotOverrideAfterNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var blockGetInfo atomic.Bool
	getInfoEntered := make(chan struct{}, 1)
	releaseGetInfo := make(chan struct{})
	routing := &fakeRoutingClient{
		getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
			if blockGetInfo.CompareAndSwap(true, false) {
				select {
				case getInfoEntered <- struct{}{}:
				default:
				}
				<-releaseGetInfo
				// Report drift (e.g. empty override target while old snapshot was pinned).
				return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: ""}, nil
			}
			return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "wifi-de"}, nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	blockGetInfo.Store(true)
	driftDone := make(chan error, 1)
	go func() {
		driftDone <- actor.CheckBalancerDrift(context.Background())
	}()

	select {
	case <-getInfoEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for GetBalancerInfo")
	}

	// NetChanged runs while GetBalancerInfo is in flight, clearing the override on the same running core.
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		close(releaseGetInfo)
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Unblock slow GetBalancerInfo; CheckBalancerDrift must NOT send stale OverrideBalancerTarget(..., "wifi-de").
	close(releaseGetInfo)
	if err := <-driftDone; err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}

	ovs := routing.snapshotOverrides()
	clearIdx := -1
	for i, ov := range ovs {
		if ov.Target == "" {
			clearIdx = i
		}
	}
	if clearIdx < 0 {
		t.Fatalf("expected NetChanged clear override call, got %+v", ovs)
	}
	for i := clearIdx + 1; i < len(ovs); i++ {
		if ovs[i].Target != "" {
			t.Fatalf("R20: stale drift OverrideBalancerTarget %+v called after NetChanged clear; all=%+v", ovs[i], ovs)
		}
	}
}

// R21: Double OverrideBalancerTarget failure (in switchToNode + after restartCoreForNodeSwitch)
// must NOT report false ConnectedVerified on the unpinned pool or return to a quarantined node.
func TestR21_DoubleOverrideFailureAfterRestartFailsOverWithoutReturningToQuarantinedNode(t *testing.T) {
	t.Run("with_backup_entry_fails_over_to_backup", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
		poolID, backupID := ids[0], ids[1]

		routing := &fakeRoutingClient{}
		wdHooks := &recordingWatchdogHooks{}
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
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// Force all subsequent OverrideBalancerTarget calls to fail (both live switch and post-restart).
		routing.mu.Lock()
		routing.overrideErr = errors.New("override rpc failed")
		routing.mu.Unlock()
		startsBefore := len(wdHooks.snapshotStarts())

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}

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
			t.Fatalf("R21: expected failover to backup %s without false success on poolID, got %+v", backupID, finalSt)
		}
		for _, s := range wdHooks.snapshotStarts()[startsBefore:] {
			if s.EntryID == poolID && s.OutboundTag == "auto-pool" {
				t.Fatalf("R21: Watchdog must NOT start on unpinned auto-pool after double override failure: %+v", s)
			}
		}
	})

	t.Run("single_entry_reaches_fault", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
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
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		routing.mu.Lock()
		routing.overrideErr = errors.New("override rpc failed")
		routing.mu.Unlock()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 3*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R21: expected Fault on double override failure with single pool entry, got %+v", faultSt)
		}
	})
}

// R14: Stop timeout/error must prevent TestXray across node switch, entry failover, start retry, and rollback.
func TestR14_StopErrorPreventsTestXrayAcrossNodeSwitchFailoverRetryAndRollback(t *testing.T) {
	t.Run("node_switch_stop_error_prevents_testxray", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig, testVlessConfigB)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		routing.mu.Lock()
		routing.overrideErr = errors.New("live override failed")
		routing.mu.Unlock()
		runner.setFailStop(context.DeadlineExceeded)
		testBefore := adapter.getTestCalls()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault when Stop times out on node switch, got %+v", faultSt)
		}
		if adapter.getTestCalls() != testBefore {
			t.Fatalf("TestXray must NOT be called when Stop times out on node switch/failover; before=%d after=%d", testBefore, adapter.getTestCalls())
		}
	})

	t.Run("entry_failover_stop_error_prevents_testxray", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA, testVlessConfigB)
		entryA := ids[0]

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		runner.setFailStop(context.DeadlineExceeded)
		testBefore := adapter.getTestCalls()
		if err := actor.ReportChannelDegraded(context.Background(), enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, "dead"); err != nil {
			t.Fatalf("ReportChannelDegraded: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault when Stop times out on entry failover, got %+v", faultSt)
		}
		if adapter.getTestCalls() != testBefore {
			t.Fatalf("TestXray must NOT be called on failover Stop error; before=%d after=%d", testBefore, adapter.getTestCalls())
		}
	})

	t.Run("start_retry_stop_error_prevents_next_testxray", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 200 * time.Millisecond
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
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// During SetSettings live apply, Stop succeeds initially, attempt 0 Start succeeds,
		// reapply OverrideBalancerTarget fails, and then retry Stop fails -> must NOT call TestXray again!
		routing.mu.Lock()
		routing.overrideHook = func(_ context.Context, _ string, _ string) error {
			runner.setFailStop(context.DeadlineExceeded)
			return errors.New("reapply override failed")
		}
		routing.mu.Unlock()
		testBefore := adapter.getTestCalls()

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
			t.Fatalf("SetSettings: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault when Stop fails on retry/rollback, got %+v", faultSt)
		}
		if got := adapter.getTestCalls() - testBefore; got != 1 {
			t.Fatalf("expected only 1 TestXray (before Stop failure), got %d extra calls", got)
		}
	})

	t.Run("rollback_stop_error_prevents_testxray", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 40 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		var testCallsAtRollback atomic.Int32
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply {
					runner.setFailStop(context.DeadlineExceeded)
					testCallsAtRollback.Store(int32(adapter.getTestCalls()))
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
			t.Fatalf("SetSettings: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault when Stop fails in rollback, got %+v", faultSt)
		}
		if got := adapter.getTestCalls(); int32(got) != testCallsAtRollback.Load() {
			t.Fatalf("TestXray must NOT be called during rollback after Stop failure; atVerify=%d final=%d", testCallsAtRollback.Load(), got)
		}
	})
}

// R16: Permanent SQLite errors on CheckBalancerDrift clear and pin writes must bound retries and reach Fault.
func TestR16_PersistentClearAndPinSQLiteWriteErrorsFault(t *testing.T) {
	const installTriggerSQL = `
		CREATE TRIGGER fail_active_tag_update
		BEFORE UPDATE OF active_outbound_tag ON servers
		BEGIN
			SELECT RAISE(ABORT, 'simulated sqlite active_outbound_tag failure');
		END;`
	const dropTriggerSQL = `DROP TRIGGER IF EXISTS fail_active_tag_update;`

	t.Run("expiry_clear_persistent_db_error_bounds_retries_and_faults", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var mu sync.Mutex
		now := time.Unix(1795608000, 0)
		clockFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 15 * time.Millisecond
		timers.ConsecutiveStartFailuresForFault = 3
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

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s, _ := actor.Status(context.Background())
			if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		mu.Lock()
		now = now.Add(3 * time.Minute)
		mu.Unlock()

		// Bounded drift retries on persistent SQLite failure must transition to Fault instead of looping forever.
		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault after bounded SQLite clear retries, got %+v", faultSt)
		}
	})

	t.Run("switch_to_node_pin_db_error_retries_and_faults_on_permanent", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.ConsecutiveStartFailuresForFault = 2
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

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault on permanent SQLite pin write failure, got %+v", faultSt)
		}
		_, _ = st.DB().Exec(dropTriggerSQL)
	})

	t.Run("connect_pin_db_error_faults", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2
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

		if _, err := st.DB().Exec(installTriggerSQL); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
			t.Fatalf("Connect (Probing): %v", err)
		}
		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault on permanent Connect pin DB failure, got %+v", faultSt)
		}
	})
}

type preparePauseAdapter struct {
	libxray.Adapter
	mu          sync.Mutex
	portCalls   int
	blockOn     int
	enteredCh   chan struct{}
	releaseCh   chan struct{}
	returnedCh  chan struct{}
	enteredOne  sync.Once
	returnedOne sync.Once
}

func (a *preparePauseAdapter) GetFreePorts(count int, exclude []int) ([]int, error) {
	a.mu.Lock()
	a.portCalls++
	c := a.portCalls
	target := a.blockOn
	a.mu.Unlock()
	if c == target {
		a.enteredOne.Do(func() { close(a.enteredCh) })
		<-a.releaseCh
		if a.returnedCh != nil {
			defer a.returnedOne.Do(func() { close(a.returnedCh) })
		}
	}
	return a.Adapter.GetFreePorts(count, exclude)
}

type deadBeforeExitRunner struct {
	orchestrator.CoreRunner
	forceDead atomic.Bool
}

func (r *deadBeforeExitRunner) IsRunning() bool {
	if r.forceDead.Load() {
		return false
	}
	return r.CoreRunner.IsRunning()
}

func (r *deadBeforeExitRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	r.forceDead.Store(false)
	return r.CoreRunner.Start(ctx, cfg)
}

// R10: Delayed Stop after preparePatchedConfig in launchStartWorker and restartCoreForNodeSwitch
// must be serialized with generation and NOT kill a newer generation's runner.
func TestR10_DelayedStopAfterPrepareDoesNotKillNewRunner(t *testing.T) {
	t.Run("launchStartWorker_after_prepare", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &preparePauseAdapter{
			Adapter:    baseFake,
			blockOn:    2, // 1: Connect prepare; 2: SetSettings launchStartWorker prepare.
			enteredCh:  make(chan struct{}),
			releaseCh:  make(chan struct{}),
			returnedCh: make(chan struct{}),
		}
		runner := orchestrator.NewInProcRunner(adapter)
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 2 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-adapter.releaseCh:
			default:
				close(adapter.releaseCh)
			}
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
			t.Fatalf("SetSettings: %v", err)
		}

		select {
		case <-adapter.enteredCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for SetSettings preparePatchedConfig")
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		close(adapter.releaseCh)
		select {
		case <-adapter.returnedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for unblocked SetSettings prepare")
		}
		_, _ = actor.Status(context.Background())

		if !runner.IsRunning() {
			t.Fatal("R10: delayed Stop after launchStartWorker prepare killed the new NetChanged runner")
		}
	})

	t.Run("restartCoreForNodeSwitch_after_prepare", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &preparePauseAdapter{
			Adapter:    baseFake,
			blockOn:    2, // 1: Connect prepare; 2: restartCoreForNodeSwitch prepare.
			enteredCh:  make(chan struct{}),
			releaseCh:  make(chan struct{}),
			returnedCh: make(chan struct{}),
		}
		runner := orchestrator.NewInProcRunner(adapter)
		ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig)
		poolID := ids[0]

		var ovCalls atomic.Int32
		routing := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _, _ string) error {
				if ovCalls.Add(1) == 1 {
					return errors.New("live override failed")
				}
				return nil
			},
		}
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
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-adapter.releaseCh:
			default:
				close(adapter.releaseCh)
			}
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}

		select {
		case <-adapter.enteredCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for restartCoreForNodeSwitch preparePatchedConfig")
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		close(adapter.releaseCh)
		select {
		case <-adapter.returnedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for unblocked restartCoreForNodeSwitch prepare")
		}
		_, _ = actor.Status(context.Background())

		if !runner.IsRunning() {
			t.Fatal("R10: delayed Stop after restartCoreForNodeSwitch prepare killed the active runner")
		}
	})
}

// R18: executeEntryFailover must clear activePatch/coreExited before switching activeEntryID
// so NetChanged during backup startup does not reuse stale patch/APIPort from the failed entry.
func TestR18_EntryFailoverClearsActivePatchBeforeNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig, testVlessConfigB)
	poolID, backupID := ids[0], ids[1]

	adapter := &blockingTestXrayAdapter{
		Adapter:     baseFake,
		blockOnCall: 2, // 1: poolID Connect; 2: backupID failover launchStartWorker.
		startedCh:   make(chan struct{}),
		cancelledCh: make(chan struct{}),
	}
	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}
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
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	// Trip flap-guard quickly via 2 single-node failures or force failover: quarantine both nodes in poolID.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded wifi-de: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := actor.Status(context.Background())
		if cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && cur.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "lte-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded lte-de: %v", err)
	}

	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for backup entry TestXray in failover")
	}

	overridesBefore := len(routing.snapshotOverrides())
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	select {
	case <-adapter.cancelledCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected failover TestXray to be canceled by NetChanged")
	}

	verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verSt.GetActiveEntryId() != backupID {
		t.Fatalf("R18: expected ConnectedVerified on backup %s after NetChanged, got %+v", backupID, verSt)
	}
	for _, ov := range routing.snapshotOverrides()[overridesBefore:] {
		if ov.Target == "" {
			t.Fatalf("R18: NetChanged saw stale pool activePatch after entry failover and issued OverrideBalancerTarget clear: %+v", ov)
		}
	}
}

// R20: CheckBalancerDrift started in a new generation while in StateSwitching
// must NOT issue OverrideBalancerTarget during NetChanged.
func TestR20_NoDriftOverrideInSwitchingEvenStartedInNewGen(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var interceptClear atomic.Bool
	clearDone := make(chan struct{}, 1)
	releaseClear := make(chan struct{})
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "" && interceptClear.CompareAndSwap(true, false) {
				select {
				case clearDone <- struct{}{}:
				default:
				}
				<-releaseClear
			}
			return nil
		},
		getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
			return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: ""}, nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	interceptClear.Store(true)
	netDone := make(chan error, 1)
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	go func() {
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case <-clearDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for NetChanged clear")
	}

	// Actor is now in StateSwitching in the NEW generation; CheckBalancerDrift must NOT override.
	driftDone := make(chan error, 1)
	go func() {
		driftDone <- actor.CheckBalancerDrift(context.Background())
	}()
	select {
	case err := <-driftDone:
		if err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(releaseClear)
		t.Fatal("CheckBalancerDrift hung while NetChanged clear was paused")
	}

	close(releaseClear)
	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	ovs := routing.snapshotOverrides()
	clearIdx := -1
	for i, ov := range ovs {
		if ov.Target == "" {
			clearIdx = i
		}
	}
	if clearIdx < 0 {
		t.Fatalf("expected clear override call, got %+v", ovs)
	}
	for i := clearIdx + 1; i < len(ovs); i++ {
		if ovs[i].Target != "" {
			t.Fatalf("R20: drift check started in StateSwitching issued OverrideBalancerTarget %+v; all=%+v", ovs[i], ovs)
		}
	}
}

// R16: After successful OverrideBalancerTarget(..., "") clear in CheckBalancerDrift,
// SQLite retries must NOT repeat the clear RPC.
func TestR16_ClearSQLiteRetryDoesNotRepeatClearRPC(t *testing.T) {
	const installTriggerSQL = `
		CREATE TRIGGER fail_active_tag_update
		BEFORE UPDATE OF active_outbound_tag ON servers
		BEGIN
			SELECT RAISE(ABORT, 'simulated sqlite active_outbound_tag failure');
		END;`
	const dropTriggerSQL = `DROP TRIGGER IF EXISTS fail_active_tag_update;`

	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var mu sync.Mutex
	now := time.Unix(1795608000, 0)
	clockFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.ConsecutiveStartFailuresForFault = 3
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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := actor.Status(context.Background())
		if s.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && s.GetActiveOutboundTag() == "lte-de" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if _, err := st.DB().Exec(installTriggerSQL); err != nil {
		t.Fatalf("install trigger: %v", err)
	}
	mu.Lock()
	now = now.Add(3 * time.Minute)
	mu.Unlock()

	if err := actor.CheckBalancerDrift(context.Background()); err == nil {
		t.Fatal("expected 1st CheckBalancerDrift SQLite error")
	}
	if err := actor.CheckBalancerDrift(context.Background()); err == nil {
		t.Fatal("expected 2nd CheckBalancerDrift SQLite error")
	}
	if _, err := st.DB().Exec(dropTriggerSQL); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("expected 3rd CheckBalancerDrift to succeed after DB recovery, got %v", err)
	}

	clearCount := 0
	for _, ov := range routing.snapshotOverrides() {
		if ov.Target == "" {
			clearCount++
		}
	}
	if clearCount != 1 {
		t.Fatalf("R16: expected exactly 1 OverrideBalancerTarget clear RPC across SQLite retries, got %d (%+v)", clearCount, routing.snapshotOverrides())
	}
	srvAfter, _ := ss.GetServer(context.Background(), poolID)
	cur, _ := actor.Status(context.Background())
	if srvAfter.ActiveOutboundTag != "auto-pool" || cur.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("expected synced auto-pool, got db=%q fsm=%q", srvAfter.ActiveOutboundTag, cur.GetActiveOutboundTag())
	}
}

// R21: Double OverrideBalancerTarget failure must fail node switch even on ambiguous DEAD_PIPE
// without any active node quarantine.
func TestR21_DoubleOverrideFailureOnAmbiguousDeadPipeWithoutQuarantine(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
	poolID, backupID := ids[0], ids[1]

	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}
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
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	routing.mu.Lock()
	routing.overrideErr = errors.New("override rpc failed")
	routing.mu.Unlock()
	startsBefore := len(wdHooks.snapshotStarts())

	if err := actor.ReportChannelDegraded(context.Background(), enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, "ambiguous dead pipe"); err != nil {
		t.Fatalf("ReportChannelDegraded: %v", err)
	}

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
		t.Fatalf("R21: expected failover to backup %s on ambiguous DEAD_PIPE double override failure, got %+v", backupID, finalSt)
	}
	for _, s := range wdHooks.snapshotStarts()[startsBefore:] {
		if s.EntryID == poolID && s.OutboundTag == "auto-pool" {
			t.Fatalf("R21: Watchdog must NOT start on unpinned auto-pool after double override failure: %+v", s)
		}
	}
}

// R22: NetChanged canceling the first in-flight pin (even while wasOverridden=false)
// must handle OverrideBalancerTarget(..., "") clear error by replacing the core.
func TestR22_NetChangedCancelingFirstPinHandlesClearError(t *testing.T) {
	const installTriggerSQL = `
		CREATE TRIGGER fail_active_tag_update
		BEFORE UPDATE OF active_outbound_tag ON servers
		BEGIN
			SELECT RAISE(ABORT, 'pause persistActiveTagForGen');
		END;`
	const dropTriggerSQL = `DROP TRIGGER IF EXISTS fail_active_tag_update;`

	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	firstPinDone := make(chan struct{}, 1)
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "" {
				_, _ = st.DB().Exec(dropTriggerSQL)
				return errors.New("clear override failed")
			}
			select {
			case firstPinDone <- struct{}{}:
			default:
			}
			return nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.ConsecutiveStartFailuresForFault = 8
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Install trigger so switchToNode pauses in persistActiveTagForGen AFTER OverrideBalancerTarget(lte-de) succeeds
	// and BEFORE cur.overrideActive becomes true (so wasOverridden is still false when NetChanged arrives).
	if _, err := st.DB().Exec(installTriggerSQL); err != nil {
		t.Fatalf("install trigger: %v", err)
	}

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}

	select {
	case <-firstPinDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first pin OverrideBalancerTarget")
	}

	runsBefore := countCalls(fake.Calls(), "runXray")
	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if countCalls(fake.Calls(), "runXray") <= runsBefore {
		t.Fatalf("R22: expected NetChanged to replace core on clear error when canceling first pin (wasOverridden=false), runsBefore=%d after=%d", runsBefore, countCalls(fake.Calls(), "runXray"))
	}
}

// R23: NetChanged during StateStarting fallback without activeBalancerTag set must resolve
// the pool tag from srv/patchRes for Watchdog and SQLite.
func TestR23_NetChangedDuringStartingResolvesPoolForWatchdogAndSQLite(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig)
	poolID := ids[0]

	adapter := &blockingTestXrayAdapter{
		Adapter:     baseFake,
		blockOnCall: 1, // block initial Connect's launchStartWorker in TestXray while in StateStarting.
		startedCh:   make(chan struct{}),
		cancelledCh: make(chan struct{}),
	}
	wdHooks := &recordingWatchdogHooks{}
	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "wifi-de"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for StateStarting TestXray")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if verSt.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("R23: expected ActiveOutboundTag=auto-pool, got %q", verSt.GetActiveOutboundTag())
	}
	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if srvDB.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R23: expected SQLite active_outbound_tag=auto-pool, got %q", srvDB.ActiveOutboundTag)
	}
	starts := wdHooks.snapshotStarts()
	if len(starts) == 0 || starts[len(starts)-1].OutboundTag != "auto-pool" || !slices.Equal(starts[len(starts)-1].PoolTags, []string{"wifi-de", "lte-de"}) {
		t.Fatalf("R23: expected Watchdog started with OutboundTag=auto-pool and PoolTags=[wifi-de lte-de], got %+v", starts)
	}
}

// R24: NetChanged during instant lastGood Connect must resolve pendingConnectResp
// after the replacement core starts.
func TestR24_NetChangedDuringInstantLastGoodConnectResolvesPendingConnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)
	entryID := ids[0]

	probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
		IfName:          "Wi-Fi",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		HasConnectivity: true,
	}}
	obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
	_, wifiFP, err := obs.Current(context.Background())
	if err != nil {
		t.Fatalf("Current netwatch: %v", err)
	}
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryID,
		NetFingerprint: wifiFP.FingerprintID,
		LatencyMs:      15,
		VerifiedAtUnix: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}

	adapter := &blockingTestXrayAdapter{
		Adapter:     baseFake,
		blockOnCall: 1,
		startedCh:   make(chan struct{}),
		cancelledCh: make(chan struct{}),
	}

	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithNetwatch(obs),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	connectErrCh := make(chan error, 1)
	go func() {
		_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID})
		connectErrCh <- cErr
	}()

	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for instant lastGood Connect TestXray")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	select {
	case cErr := <-connectErrCh:
		if cErr != nil {
			t.Fatalf("R24: expected instant Connect to resolve nil after NetChanged replacement launch, got %v", cErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("R24: Connect hung forever after NetChanged replaced instant lastGood launch")
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
}

// R25: When core dies before coreExited is processed and NetChanged restarts it,
// Watchdog must be stopped and restarted on the new activePatch/ports.
func TestR25_NetChangedAfterDeadRunnerBeforeCoreExitedRestartsWatchdog(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := &deadBeforeExitRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	wdHooks := &recordingWatchdogHooks{}
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	startsBefore := wdHooks.snapshotStarts()
	if len(startsBefore) != 1 {
		t.Fatalf("expected 1 initial watchdog start, got %d", len(startsBefore))
	}

	// Simulate core process dying before coreExited is delivered to the actor loop.
	_ = runner.CoreRunner.Stop(context.Background())
	runner.forceDead.Store(true)
	actor.InvalidatePrewarm()

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	wdHooks.mu.Lock()
	stops := wdHooks.stops
	wdHooks.mu.Unlock()
	if stops != 1 {
		t.Fatalf("R25: expected old Watchdog session to be stopped before restart, got stops=%d", stops)
	}
	startsAfter := wdHooks.snapshotStarts()
	if len(startsAfter) != 2 {
		t.Fatalf("R25: expected Watchdog to be recreated on replacement process, got %d starts: %+v", len(startsAfter), startsAfter)
	}
	if startsAfter[1].Ports.ProbePort == startsAfter[0].Ports.ProbePort {
		t.Fatalf("R25: expected new Watchdog start with fresh Ports, got same ProbePort=%d", startsAfter[1].Ports.ProbePort)
	}
}

type blockingStartRunner struct {
	orchestrator.CoreRunner
	blockOnCall int32
	calls       atomic.Int32
	startedCh   chan struct{}
	releaseCh   chan struct{}
	startErrs   sync.Mutex
	errs        []error
}

func (r *blockingStartRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	n := r.calls.Add(1)
	if n == r.blockOnCall {
		close(r.startedCh)
		<-r.releaseCh
		err := r.CoreRunner.Start(context.Background(), cfg)
		r.startErrs.Lock()
		r.errs = append(r.errs, err)
		r.startErrs.Unlock()
		return err
	}
	err := r.CoreRunner.Start(ctx, cfg)
	r.startErrs.Lock()
	r.errs = append(r.errs, err)
	r.startErrs.Unlock()
	return err
}

func (r *blockingStartRunner) snapshotErrors() []error {
	r.startErrs.Lock()
	defer r.startErrs.Unlock()
	return append([]error(nil), r.errs...)
}

type zapretPatchRecordingHooks struct {
	mu       sync.Mutex
	patches  []*patcher.PatchResult
	modes    []enginev1.ConnectionMode
	stops    int
	failOn   int
	failFrom int
}

func (z *zapretPatchRecordingHooks) StartForMode(_ context.Context, mode enginev1.ConnectionMode, patch *patcher.PatchResult) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.modes = append(z.modes, mode)
	z.patches = append(z.patches, patch)
	if (z.failOn > 0 && len(z.modes) == z.failOn) || (z.failFrom > 0 && len(z.modes) >= z.failFrom) {
		return errors.New("zapret StartForMode failed")
	}
	return nil
}

func (z *zapretPatchRecordingHooks) Stop(_ context.Context) error {
	z.mu.Lock()
	z.stops++
	z.mu.Unlock()
	return nil
}

func (z *zapretPatchRecordingHooks) Status(_ context.Context) *enginev1.ZapretStatus {
	z.mu.Lock()
	defer z.mu.Unlock()
	return &enginev1.ZapretStatus{Installed: true, Running: len(z.modes) > z.stops}
}

// R18: NetChanged must wait for runnerMu of an in-flight Start before checking IsRunning and deciding restart.
func TestR18_NetChangedWaitsForInFlightStartRunnerMu(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
	entryID := ids[0]

	runner := &blockingStartRunner{
		CoreRunner:  orchestrator.NewInProcRunner(fake),
		blockOnCall: 1,
		startedCh:   make(chan struct{}),
		releaseCh:   make(chan struct{}),
	}

	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	select {
	case <-runner.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight Start to acquire runnerMu")
	}

	switchingSeen := make(chan struct{}, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
			select {
			case switchingSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case <-switchingSeen:
	case <-time.After(2 * time.Second):
		close(runner.releaseCh)
		t.Fatal("timed out waiting for actor to enter StateSwitching")
	}
	close(runner.releaseCh)

	select {
	case err := <-netDone:
		if err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ReportNetChanged")
	}

	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	for i, sErr := range runner.snapshotErrors() {
		if sErr != nil {
			t.Fatalf("R18: unexpected CoreRunner.Start error[%d]: %v", i, sErr)
		}
	}
	if runner.calls.Load() != 2 {
		t.Fatalf("R18: expected 2 Start calls (initial + clean replacement), got %d", runner.calls.Load())
	}
}

// R22: overrideInFlight must survive Offline, Suspend, and Watchdog SignalNetDown until NetChanged clears or replaces core.
func TestR22_OverrideInFlightPreservedAcrossOfflineSuspendAndNetDown(t *testing.T) {
	const installTriggerSQL = `
		CREATE TRIGGER fail_active_tag_update
		BEFORE UPDATE OF active_outbound_tag ON servers
		BEGIN
			SELECT RAISE(ABORT, 'pause persistActiveTagForGen');
		END;`
	const dropTriggerSQL = `DROP TRIGGER IF EXISTS fail_active_tag_update;`

	for _, tc := range []struct {
		name  string
		pause func(t *testing.T, actor *orchestrator.Actor, poolID string)
	}{
		{
			name: "offline",
			pause: func(t *testing.T, actor *orchestrator.Actor, _ string) {
				if err := actor.ReportNetworkLost(context.Background()); err != nil {
					t.Fatalf("ReportNetworkLost: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)
			},
		},
		{
			name: "suspend",
			pause: func(t *testing.T, actor *orchestrator.Actor, _ string) {
				if err := actor.ReportOsSuspend(context.Background()); err != nil {
					t.Fatalf("ReportOsSuspend: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)
			},
		},
		{
			name: "net_down",
			pause: func(t *testing.T, actor *orchestrator.Actor, poolID string) {
				if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
					Kind:       watchdog.SignalNetDown,
					EntryID:    poolID,
					ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
				}); err != nil {
					t.Fatalf("SignalNetDown: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
			poolID := ids[0]

			firstPinDone := make(chan struct{}, 1)
			routing := &fakeRoutingClient{
				overrideHook: func(_ context.Context, _ string, target string) error {
					if target == "" {
						_, _ = st.DB().Exec(dropTriggerSQL)
						return errors.New("clear override failed")
					}
					select {
					case firstPinDone <- struct{}{}:
					default:
					}
					return nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.ConsecutiveStartFailuresForFault = 8
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if _, err := st.DB().Exec(installTriggerSQL); err != nil {
				t.Fatalf("install trigger: %v", err)
			}
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "wifi-de",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("SignalDegraded: %v", err)
			}
			select {
			case <-firstPinDone:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for first pin OverrideBalancerTarget")
			}

			tc.pause(t, actor, poolID)

			runsBefore := countCalls(fake.Calls(), "runXray")
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
			if countCalls(fake.Calls(), "runXray") <= runsBefore {
				t.Fatalf("R22(%s): expected core replacement when clear failed after overrideInFlight, runsBefore=%d after=%d", tc.name, runsBefore, countCalls(fake.Calls(), "runXray"))
			}
		})
	}
}

// R24: When NetChanged replaces instant Connect and Watchdog fails initially then succeeds on retry,
// pendingConnectResp must still resolve nil instead of hanging.
func TestR24_NetChangedWatchdogRetryResolvesPendingInstantConnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)
	entryID := ids[0]

	probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
		IfName:          "Wi-Fi",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		HasConnectivity: true,
	}}
	obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
	_, wifiFP, err := obs.Current(context.Background())
	if err != nil {
		t.Fatalf("Current netwatch: %v", err)
	}
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryID,
		NetFingerprint: wifiFP.FingerprintID,
		LatencyMs:      15,
		VerifiedAtUnix: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}

	adapter := &blockingTestXrayAdapter{
		Adapter:     baseFake,
		blockOnCall: 1,
		startedCh:   make(chan struct{}),
		cancelledCh: make(chan struct{}),
	}

	var wdAttempts atomic.Int32
	wdHooks := &recordingWatchdogHooks{
		startHook: func(_ orchestrator.WatchdogStartParams) error {
			if wdAttempts.Add(1) == 1 {
				return errors.New("transient watchdog start error")
			}
			return nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithNetwatch(obs),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	connectErrCh := make(chan error, 1)
	go func() {
		_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID})
		connectErrCh <- cErr
	}()

	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for instant Connect TestXray")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	select {
	case cErr := <-connectErrCh:
		if cErr != nil {
			t.Fatalf("R24: expected instant Connect to resolve nil after Watchdog retry, got %v", cErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("R24: Connect hung forever after Watchdog retry")
	}
	if wdAttempts.Load() < 2 {
		t.Fatalf("R24: expected Watchdog start retry, got %d attempt(s)", wdAttempts.Load())
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
}

// R14: Stop error in onCoreStarted after Watchdog or SQLite failure must abort retries immediately.
func TestR14_OnCoreStartedStopErrorAbortsRetryAfterWatchdogOrSQLiteFailure(t *testing.T) {
	t.Run("watchdog_failure_stop_error", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)

		wdHooks := &recordingWatchdogHooks{startErr: errors.New("watchdog failed")}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 3

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		runner.setFailStop(errors.New("stop timeout"))
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
			t.Fatalf("Connect: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault, got %+v", faultSt)
		}
		if got := adapter.getTestCalls(); got != 1 {
			t.Fatalf("R14: expected only 1 TestXray (no retry after Stop error), got %d", got)
		}
	})

	t.Run("sqlite_failure_stop_error", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		adapter := &switchFailAdapter{Adapter: baseFake}
		runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(adapter)}
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)

		if _, err := st.DB().Exec(`
			CREATE TRIGGER fail_active_tag_on_start
			BEFORE UPDATE OF active_outbound_tag ON servers
			BEGIN
				SELECT RAISE(ABORT, 'sqlite active_outbound_tag write failed');
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 3

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			runner.setFailStop(nil)
			_ = actor.Close()
		}()

		runner.setFailStop(errors.New("stop timeout"))
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
			t.Fatalf("Connect: %v", err)
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("expected Fault, got %+v", faultSt)
		}
		if got := adapter.getTestCalls(); got != 1 {
			t.Fatalf("R14: expected only 1 TestXray (no retry after Stop error), got %d", got)
		}
	})
}

// R26: When OverrideBalancerTarget response is lost on Connect or Rollback, confirm via GetBalancerInfo,
// clear if unknown, or replace core — never fall back to a false pool state.
func TestR26_LostOverrideResponseOnConnectAndRollbackAvoidsFalsePool(t *testing.T) {
	t.Run("connect_lost_override_confirmed_via_get_balancer_info", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		routing := &fakeRoutingClient{}
		routing.overrideHook = func(_ context.Context, balancerTag, target string) error {
			routing.setDrift(target)
			return errors.New("lost override response")
		}
		wdHooks := &recordingWatchdogHooks{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   ids[0],
			TargetTag: "wifi-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if cur.GetActiveOutboundTag() != "wifi-de" {
			t.Fatalf("R26: expected confirmed pinned wifi-de instead of false pool, got %q", cur.GetActiveOutboundTag())
		}
		starts := wdHooks.snapshotStarts()
		if len(starts) != 1 || starts[0].OutboundTag != "wifi-de" {
			t.Fatalf("R26: expected Watchdog on wifi-de, got %+v", starts)
		}
	})

	t.Run("connect_lost_override_unconfirmed_and_unclearable_replaces_core", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		routing := &fakeRoutingClient{
			overrideErr: errors.New("lost override response"),
			getInfoErr:  errors.New("getInfo unavailable"),
		}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   ids[0],
			TargetTag: "wifi-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R26: expected Fault instead of false pool when override & clear both fail, got %+v", faultSt)
		}
		if countCalls(fake.Calls(), "stopXray") < 2 {
			t.Fatalf("R26: expected core replacement stopXray calls, calls=%v", fake.Calls())
		}
	})

	t.Run("rollback_lost_override_confirmed_and_unclearable_replaced", func(t *testing.T) {
		for _, confirm := range []bool{true, false} {
			name := "replace_unclearable"
			if confirm {
				name = "confirm_applied"
			}
			t.Run(name, func(t *testing.T) {
				st, ss, vault := openTestActorStore(t)
				fake := libxray.NewFakeAdapter()
				ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
				var failApplyPhase2 atomic.Bool
				var simulateLostRollback atomic.Bool

				routing := &fakeRoutingClient{}
				routing.overrideHook = func(_ context.Context, _ string, target string) error {
					if simulateLostRollback.Load() {
						if confirm && target == "wifi-de" {
							routing.setDrift("wifi-de")
						}
						return errors.New("lost rollback override response")
					}
					return nil
				}
				routing.getInfoHook = func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if !simulateLostRollback.Load() {
						return &orchestrator.BalancerInfo{Tag: balancerTag}, nil
					}
					if confirm {
						return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "wifi-de"}, nil
					}
					return nil, errors.New("getInfo failed")
				}

				timers := orchestrator.DefaultTimers()
				timers.ApplyingRollbackTimeout = 80 * time.Millisecond
				timers.Phase2VerifyTimeout = 500 * time.Millisecond

				actor, err := orchestrator.NewActor(
					orchestrator.WithStore(st),
					orchestrator.WithSubscriptionStore(ss),
					orchestrator.WithVault(vault),
					orchestrator.WithLibXray(fake),
					orchestrator.WithRoutingClient(routing),
					orchestrator.WithTimers(timers),
					orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome {
						if params.IsAfterApply && failApplyPhase2.Load() {
							return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE}
						}
						return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
					})),
				)
				if err != nil {
					t.Fatalf("NewActor: %v", err)
				}
				defer func() { _ = actor.Close() }()

				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
					EntryId:   ids[0],
					TargetTag: "wifi-de",
				}); err != nil {
					t.Fatalf("Connect: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

				failApplyPhase2.Store(true)
				simulateLostRollback.Store(true)
				runsBefore := countCalls(fake.Calls(), "runXray")

				next := orchestrator.DefaultSettings()
				next.Mtu = 1380
				if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
					t.Fatalf("SetSettings: %v", err)
				}

				rolled := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
				if rolled.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
					t.Fatalf("expected ROLLBACK_APPLIED, got %+v", rolled)
				}
				if confirm {
					if rolled.GetActiveOutboundTag() != "wifi-de" {
						t.Fatalf("R26: expected confirmed wifi-de after rollback, got %q", rolled.GetActiveOutboundTag())
					}
				} else {
					if rolled.GetActiveOutboundTag() != "auto-pool" {
						t.Fatalf("R26: expected auto-pool after unpinned rollback core replacement, got %q", rolled.GetActiveOutboundTag())
					}
					if countCalls(fake.Calls(), "runXray") < runsBefore+3 {
						t.Fatalf("R26: expected extra core replacement runXray during rollback, runsBefore=%d after=%d", runsBefore, countCalls(fake.Calls(), "runXray"))
					}
				}
			})
		}
	})
}

// R27: NetChanged core replacement in HYBRID mode must restore ZapretHooks.StartForMode with the new patch and handle failure.
func TestR27_NetChangedHybridReplacementRestoresStartForModeAndHandlesFailure(t *testing.T) {
	t.Run("complete_net_changed_replacement_calls_start_for_mode_and_handles_failure", func(t *testing.T) {
		for _, failZapret := range []bool{false, true} {
			subName := "success"
			if failZapret {
				subName = "zapret_error_to_fault"
			}
			t.Run(subName, func(t *testing.T) {
				st, ss, vault := openTestActorStore(t)
				fake := libxray.NewFakeAdapter()
				ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
				routing := &fakeRoutingClient{}
				routing.overrideHook = func(_ context.Context, _ string, target string) error {
					if target == "" {
						return errors.New("clear override failed")
					}
					return nil
				}
				zapret := &zapretPatchRecordingHooks{}
				if failZapret {
					zapret.failOn = 2
				}

				timers := orchestrator.DefaultTimers()
				timers.BackoffInitial = 5 * time.Millisecond
				timers.BackoffMax = 20 * time.Millisecond
				timers.MinSwitchInterval = 5 * time.Millisecond
				timers.ConsecutiveStartFailuresForFault = 2
				timers.Phase2VerifyTimeout = 500 * time.Millisecond

				actor, err := orchestrator.NewActor(
					orchestrator.WithStore(st),
					orchestrator.WithSubscriptionStore(ss),
					orchestrator.WithVault(vault),
					orchestrator.WithLibXray(fake),
					orchestrator.WithRoutingClient(routing),
					orchestrator.WithZapretHooks(zapret),
					orchestrator.WithTimers(timers),
					orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
						return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
					})),
				)
				if err != nil {
					t.Fatalf("NewActor: %v", err)
				}
				defer func() { _ = actor.Close() }()

				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
					Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
					EntryId:   ids[0],
					TargetTag: "wifi-de",
				}); err != nil {
					t.Fatalf("Connect: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

				actor.InvalidatePrewarm()
				cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
				_ = actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})

				if failZapret {
					faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
					if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
						t.Fatalf("R27: expected Fault when Zapret StartForMode fails on NetChanged replacement, got %+v", faultSt)
					}
				} else {
					waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
					zapret.mu.Lock()
					defer zapret.mu.Unlock()
					if len(zapret.patches) != 2 || zapret.patches[1] == nil || zapret.patches[1] == zapret.patches[0] {
						t.Fatalf("R27: expected StartForMode(HYBRID) called with fresh replacement patch, got %+v", zapret.patches)
					}
					if zapret.modes[1] != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
						t.Fatalf("R27: expected HYBRID mode, got %v", zapret.modes[1])
					}
				}
			})
		}
	})

	t.Run("start_net_changed_restart_hybrid_calls_start_for_mode_and_handles_failure", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)
		adapter := &blockingTestXrayAdapter{
			Adapter:     baseFake,
			blockOnCall: 1,
			startedCh:   make(chan struct{}),
			cancelledCh: make(chan struct{}),
		}
		zapret := &zapretPatchRecordingHooks{failOn: 1}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithZapretHooks(zapret),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		wifiFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Wi-Fi", Fingerprint: wifiFP}); err != nil {
			t.Fatalf("initial ReportNetChanged: %v", err)
		}
		if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
			EntryID:        ids[0],
			NetFingerprint: wifiFP.FingerprintID,
			LatencyMs:      15,
			VerifiedAtUnix: time.Now().Unix(),
		}); err != nil {
			t.Fatalf("UpsertLastGoodCache: %v", err)
		}

		connectErrCh := make(chan error, 1)
		go func() {
			_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
				EntryId: ids[0],
			})
			connectErrCh <- cErr
		}()

		select {
		case <-adapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateStarting TestXray")
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		_ = actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R27: expected Fault when HYBRID StartForMode fails in startNetChangedLocked, got %+v", faultSt)
		}
		select {
		case cErr := <-connectErrCh:
			if cErr == nil || !strings.Contains(cErr.Error(), "zapret StartForMode failed") {
				t.Fatalf("R27: expected HYBRID StartForMode error from pending Connect, got %v", cErr)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("R27: Connect hung")
		}
		zapret.mu.Lock()
		defer zapret.mu.Unlock()
		if len(zapret.patches) != 1 || zapret.patches[0] == nil || zapret.modes[0] != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
			t.Fatalf("R27: expected StartForMode(HYBRID, non-nil patch), got modes=%v patches=%v", zapret.modes, zapret.patches)
		}
	})
}

// R12: Disconnect must retry writing the pool tag on SQLite failure up to the limit and return an error if all retries fail.
func TestR12_DisconnectRetriesPoolTagPersistAndFailsAtLimit(t *testing.T) {
	t.Run("transient_sqlite_error_succeeds_on_retry", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]
		routing := &fakeRoutingClient{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   poolID,
			TargetTag: "lte-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if _, err := st.DB().Exec(`
			CREATE TABLE update_attempts (cnt INTEGER NOT NULL);
			INSERT INTO update_attempts (cnt) VALUES (0);
			CREATE TRIGGER fail_first_pool_reset
			BEFORE UPDATE OF active_outbound_tag ON servers
			BEGIN
				UPDATE update_attempts SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM update_attempts) <= 2 THEN RAISE(FAIL, 'transient sqlite busy')
				END;
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		stResp, err := actor.Disconnect(context.Background())
		if err != nil {
			t.Fatalf("R12: expected Disconnect to succeed after SQLite retry, got %v", err)
		}
		if stResp.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R12: expected Idle after retry success, got %+v", stResp)
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM update_attempts`).Scan(&attempts); err != nil {
			t.Fatalf("query update_attempts: %v", err)
		}
		if attempts != 3 {
			t.Fatalf("R34: expected exactly 3 active_outbound_tag update attempts (2 transient failures + 1 success), got %d", attempts)
		}
		srvDB, err := ss.GetServer(context.Background(), poolID)
		if err != nil || srvDB.ActiveOutboundTag != "auto-pool" {
			t.Fatalf("R12: expected auto-pool in SQLite after retry, got %q err=%v", srvDB.ActiveOutboundTag, err)
		}
	})

	t.Run("persistent_sqlite_error_respects_limit_and_returns_error", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]
		routing := &fakeRoutingClient{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   poolID,
			TargetTag: "lte-de",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if _, err := st.DB().Exec(`
			CREATE TABLE update_attempts (cnt INTEGER NOT NULL);
			INSERT INTO update_attempts (cnt) VALUES (0);
			CREATE TRIGGER fail_all_pool_resets
			BEFORE UPDATE OF active_outbound_tag ON servers
			BEGIN
				UPDATE update_attempts SET cnt = cnt + 1;
				SELECT RAISE(FAIL, 'persistent sqlite error');
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		stResp, err := actor.Disconnect(context.Background())
		if err == nil {
			t.Fatalf("R12: expected Disconnect error when SQLite pool reset fails past retry limit, got status=%+v", stResp)
		}
		if stResp.GetState() == enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R12: must NOT transition to Idle when SQLite pool reset failed, got %+v", stResp)
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM update_attempts`).Scan(&attempts); err != nil {
			t.Fatalf("query update_attempts: %v", err)
		}
		if attempts != 3 {
			t.Fatalf("R34: expected exactly 3 active_outbound_tag update attempts up to retry limit, got %d", attempts)
		}
	})
}

// R28: Stop error during Disconnect must keep FSM out of Idle and reject PingServers (no PingBatch).
func TestR28_DisconnectStopErrorStaysNonIdleAndBlocksPingBatch(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	var pingBatchCalls atomic.Int32
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		pingBatchCalls.Add(1)
		out := make([]libxray.PingResult, len(req.Configs))
		for i := range out {
			out[i] = libxray.PingResult{Success: true, DelayMs: 20, Code: 204}
		}
		return out, nil
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() {
		runner.setFailStop(nil)
		_ = actor.Close()
	}()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	runner.setFailStop(errors.New("stop timeout"))
	discSt, err := actor.Disconnect(context.Background())
	if err == nil {
		t.Fatalf("R28: expected Disconnect to return Stop error, got nil (status=%+v)", discSt)
	}
	if discSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
		t.Fatalf("R28: expected state Stopping (not Idle) on Stop error, got %+v", discSt)
	}

	beforePing := pingBatchCalls.Load()
	if _, pingErr := actor.PingServers(context.Background(), &enginev1.PingServersRequest{AllServers: true}); !errors.Is(pingErr, libxray.ErrXrayRunning) {
		t.Fatalf("R28: expected ErrXrayRunning from PingServers while stuck in Stopping, got %v", pingErr)
	}
	if got := pingBatchCalls.Load() - beforePing; got != 0 {
		t.Fatalf("R28: expected 0 PingBatch calls during PingServers, got %d", got)
	}
}

// R10: Stale onCoreStarted/restartCoreForNodeSwitch callback in Suspended/Offline must NOT stop a newer replacement core.
func TestR10_StaleLaunchCallbackInSuspendedPreservesReplacedCore(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
	entryID := ids[0]

	runner := orchestrator.NewInProcRunner(fake)
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstPosted := make(chan struct{})
	var beforeOnce, afterOnce sync.Once
	actor.SetCoreStartedPostHooksForTest(
		func(_ uint64) {
			beforeOnce.Do(func() {
				close(firstStarted)
				<-releaseFirst
			})
		},
		func(_ uint64) {
			afterOnce.Do(func() {
				close(firstPosted)
			})
		},
	)

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first core Start before onCoreStarted post")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.ReportOsSuspend(context.Background()); err != nil {
		t.Fatalf("ReportOsSuspend: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

	close(releaseFirst)
	select {
	case <-firstPosted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale onCoreStarted to be queued")
	}
	curSt, err := actor.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if curSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED {
		t.Fatalf("R10: expected Suspended after stale onCoreStarted, got %+v", curSt)
	}
	if !runner.IsRunning() || fake.GetXrayState() != libxray.StateRunning {
		t.Fatalf("R10: expected replacement core preserved in Suspended, runnerRunning=%v xrayState=%v", runner.IsRunning(), fake.GetXrayState())
	}
}

// R14: InProcRunner must preserve unconfirmed stop state so IsRunning remains true when StopXray fails.
func TestR14_InProcRunnerFailedStopPreservesIsRunning(t *testing.T) {
	fake := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(fake)

	if err := runner.Start(context.Background(), orchestrator.CoreStartConfig{ConfigJSON: `{"inbounds":[],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !runner.IsRunning() {
		t.Fatal("expected IsRunning == true after Start")
	}

	fake.StopXrayErr = errors.New("stop failed")
	if err := runner.Stop(context.Background()); err == nil {
		t.Fatal("expected Stop to return StopXrayErr")
	}
	if !runner.IsRunning() {
		t.Fatal("R14: expected IsRunning == true after failed Stop while adapter is still StateRunning")
	}
	if err := runner.Start(context.Background(), orchestrator.CoreStartConfig{ConfigJSON: `{"inbounds":[],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`}); !errors.Is(err, orchestrator.ErrCoreAlreadyRunning) {
		t.Fatalf("R14: expected ErrCoreAlreadyRunning while stop unconfirmed, got %v", err)
	}

	fake.StopXrayErr = nil
	if err := runner.Stop(context.Background()); err != nil {
		t.Fatalf("retry Stop: %v", err)
	}
	if runner.IsRunning() {
		t.Fatal("expected IsRunning == false after successful Stop")
	}
}

// R26: GRPCRoutingClient must reject HTTP 200 without body/Grpc-Status and GetBalancerInfo without balancer field.
func TestR26_GRPCRoutingClientRejectsIncompleteHTTP200AndMissingBalancer(t *testing.T) {
	var mode atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 0:
			// HTTP 200 with empty body and no Grpc-Status.
			w.WriteHeader(http.StatusOK)
		case 1:
			// HTTP 200 with Grpc-Status: 0 but empty body (no gRPC frame).
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
		case 2:
			// Valid 5-byte empty GetBalancerInfoResponse frame (missing field 1 balancer).
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, 5))
		case 3:
			// First empty frame followed by an extra trailing frame (multiple unary messages).
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, 10))
		case 4:
			// First empty frame followed by an incomplete/corrupted trailing tail.
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte{0, 0, 0, 0, 0, 0, 0, 1})
		}
	}))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv.Config.Protocols = protocols
	srv.Start()
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	client := orchestrator.NewGRPCRoutingClient(nil)

	mode.Store(0)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err == nil {
		t.Fatal("R26: expected OverrideBalancerTarget error on HTTP 200 with empty body and no Grpc-Status")
	}
	if _, err := client.GetBalancerInfo(context.Background(), port, "auto-pool"); err == nil {
		t.Fatal("R26: expected GetBalancerInfo error on HTTP 200 with empty body and no Grpc-Status")
	}

	mode.Store(1)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err == nil {
		t.Fatal("R26: expected OverrideBalancerTarget error on HTTP 200 with empty body")
	}

	mode.Store(2)
	if _, err := client.GetBalancerInfo(context.Background(), port, "auto-pool"); err == nil {
		t.Fatal("R26: expected GetBalancerInfo error when GetBalancerInfoResponse lacks balancer field")
	}

	mode.Store(3)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err == nil {
		t.Fatal("R26: expected OverrideBalancerTarget error on extra trailing gRPC frame")
	}
	if _, err := client.GetBalancerInfo(context.Background(), port, "auto-pool"); err == nil {
		t.Fatal("R26: expected GetBalancerInfo error on extra trailing gRPC frame")
	}

	mode.Store(4)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err == nil {
		t.Fatal("R26: expected OverrideBalancerTarget error on incomplete trailing tail")
	}
	if _, err := client.GetBalancerInfo(context.Background(), port, "auto-pool"); err == nil {
		t.Fatal("R26: expected GetBalancerInfo error on incomplete trailing tail")
	}
}

// R50: OverrideBalancerTarget and AddRule must validate the protobuf payload of Empty responses
// (rejecting corrupted wire bytes like 0xff while skipping valid unknown fields).
func TestR50_OverrideBalancerTargetEmptyResponseProtobufValidation(t *testing.T) {
	var mode atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Grpc-Status", "0")
		w.WriteHeader(http.StatusOK)

		var payload []byte
		switch mode.Load() {
		case 0:
			// Single 1-byte frame containing truncated/corrupted varint tag 0xff.
			payload = []byte{0xff}
		case 1:
			// Valid unknown protobuf field (field 99, varint 1) inside Empty response.
			payload = protowire.AppendTag(payload, 99, protowire.VarintType)
			payload = protowire.AppendVarint(payload, 1)
		}
		frame := make([]byte, 5+len(payload))
		binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
		copy(frame[5:], payload)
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

	mode.Store(0)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err == nil {
		t.Fatal("R50: expected OverrideBalancerTarget error on corrupted protobuf payload 0xff")
	}
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", ""); err == nil {
		t.Fatal("R50: expected clear OverrideBalancerTarget error on corrupted protobuf payload 0xff")
	}
	if err := client.AddRule(context.Background(), port, nil, false); err == nil {
		t.Fatal("R50: expected AddRule error on corrupted protobuf payload 0xff")
	}

	mode.Store(1)
	if err := client.OverrideBalancerTarget(context.Background(), port, "auto-pool", "wifi-de"); err != nil {
		t.Fatalf("R50: expected OverrideBalancerTarget to skip valid unknown protobuf field, got %v", err)
	}
}

// R12: SelectServer(B, ReconnectIfActive: true) from pinned pool A to single server B must reset A's tag and keep B's tag intact.
func TestR12_SelectServerPoolToSingleReconnectPreservesTags(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig, testVlessConfigB)
	poolID, singleID := ids[0], ids[1]

	adapter := &switchFailAdapter{
		Adapter:     baseFake,
		failTestFor: "fi.example.invalid",
		testErr:     errors.New("config invalid for B"),
	}
	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 1

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   poolID,
		TargetTag: "lte-de",
	}); err != nil {
		t.Fatalf("Connect pool A: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	singleBefore, err := ss.GetServer(context.Background(), singleID)
	if err != nil {
		t.Fatalf("GetServer B: %v", err)
	}
	wantSingleTag := singleBefore.ActiveOutboundTag

	_, _ = actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{
		EntryId:           singleID,
		ReconnectIfActive: true,
	})
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)

	poolAfter, err := ss.GetServer(context.Background(), poolID)
	if err != nil {
		t.Fatalf("GetServer A after reconnect: %v", err)
	}
	if poolAfter.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R12: expected pool A active_outbound_tag reset to auto-pool, got %q", poolAfter.ActiveOutboundTag)
	}
	singleAfter, err := ss.GetServer(context.Background(), singleID)
	if err != nil {
		t.Fatalf("GetServer B after reconnect: %v", err)
	}
	if singleAfter.ActiveOutboundTag != wantSingleTag {
		t.Fatalf("R12: expected single server B active_outbound_tag=%q preserved, got %q", wantSingleTag, singleAfter.ActiveOutboundTag)
	}
}

// R28: ResetError must verify core stop before resetting terminal state, and Connect without lastGood must block probing on unconfirmed stop.
func TestR28_ResetErrorChecksStopAndBlocksConnectProbingOnUnconfirmedStop(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := &stopFailRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	var pingCalls atomic.Int32
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		pingCalls.Add(1)
		out := make([]libxray.PingResult, len(req.Configs))
		for i := range out {
			out[i] = libxray.PingResult{Success: true, DelayMs: 10, Code: 204}
		}
		return out, nil
	}

	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 1
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, Detail: "phase2 fail"}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() {
		runner.setFailStop(nil)
		_ = actor.Close()
	}()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	runner.setFailStop(errors.New("stop failed"))
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)

	resetSt, resetErr := actor.ResetError(context.Background())
	if resetErr == nil {
		t.Fatal("R28: expected ResetError to fail while core stop fails")
	}
	if resetSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("R28: expected state to remain Fault when ResetError stop fails, got %+v", resetSt)
	}

	runner.setFailStop(nil)
	resetSt, resetErr = actor.ResetError(context.Background())
	if resetErr != nil || resetSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("R28: expected ResetError to transition to Idle once stop succeeds, got state=%+v err=%v", resetSt, resetErr)
	}

	// Simulate leaked running adapter in Idle with failing Stop: Connect without lastGood must NOT probe.
	if err := fake.RunXray(context.Background(), `{"outbounds":[{"tag":"direct","protocol":"freedom"}]}`, nil); err != nil {
		t.Fatalf("RunXray leak: %v", err)
	}
	fake.StopXrayErr = errors.New("still running")
	defer func() {
		fake.StopXrayErr = nil
		_ = fake.StopXray()
	}()

	beforePing := pingCalls.Load()
	cSt, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{})
	if cErr == nil {
		t.Fatalf("R28: expected Connect without lastGood to fail when core stop is unconfirmed, got %+v", cSt)
	}
	if cSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("R28: expected Idle state when Connect probing blocked, got %+v", cSt)
	}
	if pingCalls.Load() != beforePing {
		t.Fatalf("R28: expected 0 PingBatch calls on unconfirmed stop, got %d", pingCalls.Load()-beforePing)
	}
}

// R29: Delayed SignalNetDown from previous NetEpoch must not revert recovered tunnel to Offline.
func TestR29_DelayedSignalNetDownFromOldEpochIgnoredAfterNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	oldSess := wd.ActiveSessionID()
	oldEpoch := wd.ActiveNetEpoch()
	if oldSess == 0 || oldEpoch == 0 {
		t.Fatalf("expected non-zero watchdog session=%d epoch=%d", oldSess, oldEpoch)
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalNetDown,
		SessionID:  oldSess,
		NetEpoch:   oldEpoch,
		EntryID:    ids[0],
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		Detail:     "delayed old epoch net down",
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}

	cur, _ := actor.Status(context.Background())
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("R29: expected delayed SignalNetDown from old epoch ignored, got %+v", cur)
	}
}

// R30: WithWatchdog must count a single Phase 2 failure once (not twice) in Verifying and ignore stale VerifyPhase2 from prior NetEpoch.
func TestR30_WithWatchdogSingleFailureCountAndStaleNetEpochVerify(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	var verifyCalls atomic.Int32
	wd := watchdog.New(watchdog.Config{
		Clock: watchdog.NewSyntheticClock(time.Time{}),
		Prober: &stubWatchdogProber{
			verifyFn: func(_ context.Context, _ watchdog.Phase2Target) watchdog.Phase2Result {
				call := verifyCalls.Add(1)
				if call == 2 {
					return watchdog.Phase2Result{
						Passed:     false,
						ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
						Detail:     "first verifying failure",
					}
				}
				return watchdog.Phase2Result{Passed: true, LatencyMs: 12}
			},
		},
	})
	defer func() { _ = wd.Close() }()

	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 2
	timers.Phase2VerifyTimeout = time.Second

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithTimers(timers),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	ver := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if ver.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("R30: expected single Phase2 failure in Verifying not to double-increment fault threshold, got %+v", ver)
	}
	if verifyCalls.Load() != 3 {
		t.Fatalf("R30: expected 3 Phase2 attempts (1 connect + 1 fail in Verifying + 1 pass), got %d", verifyCalls.Load())
	}
}

type stubWatchdogProber struct {
	verifyFn func(ctx context.Context, target watchdog.Phase2Target) watchdog.Phase2Result
}

func (s *stubWatchdogProber) VerifyPhase2(ctx context.Context, target watchdog.Phase2Target) watchdog.Phase2Result {
	if s.verifyFn != nil {
		return s.verifyFn(ctx, target)
	}
	return watchdog.Phase2Result{Passed: true, LatencyMs: 10}
}

func (s *stubWatchdogProber) ProbeHead(_ context.Context, _ watchdog.ProbeEndpoint, _ string) error {
	return nil
}

func (s *stubWatchdogProber) FetchLocation(_ context.Context, _ watchdog.ProbeEndpoint, _ string) (watchdog.GeoResult, error) {
	return watchdog.GeoResult{}, errors.New("not configured")
}

// R31: Rollback in ZAPRET and HYBRID modes must handle Zapret StartForMode errors before publishing restoration.
func TestR31_RollbackZapretFailureTransitionsToFaultAndStopsPartialCore(t *testing.T) {
	for _, mode := range []enginev1.ConnectionMode{
		enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
		enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
	} {
		t.Run(mode.String(), func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			runner := orchestrator.NewInProcRunner(fake)
			ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

			zapret := &zapretPatchRecordingHooks{failOn: 3} // 1: initial, 2: apply, 3: rollback
			if mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
				// ZAPRET-only has activePatch == nil so Verifying passes immediately; fail apply (2) and rollback (3).
				zapret = &zapretPatchRecordingHooks{failFrom: 2}
			}
			var failApply atomic.Bool
			timers := orchestrator.DefaultTimers()
			timers.ApplyingRollbackTimeout = 60 * time.Millisecond
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithCoreRunner(runner),
				orchestrator.WithZapretHooks(zapret),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					if p.IsAfterApply && failApply.Load() {
						return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
					}
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode:    mode,
				EntryId: ids[0],
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			failApply.Store(true)
			next := orchestrator.DefaultSettings()
			next.DefaultMode = mode
			next.Mtu = 1380
			if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
				t.Fatalf("SetSettings: %v", err)
			}

			faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
			if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
				t.Fatalf("R31: expected Fault on rollback StartForMode failure, got %+v", faultSt)
			}
			if runner.IsRunning() || fake.GetXrayState() != libxray.StateStopped {
				t.Fatalf("R31: expected Xray stopped after rollback Zapret failure, running=%v state=%v", runner.IsRunning(), fake.GetXrayState())
			}
			tl, _ := actor.Timeline(context.Background(), 30, 0)
			for _, e := range tl {
				if e.GetSummary() == "restored previous working config" {
					t.Fatalf("R31: rollback must NOT publish restoration summary before handling StartForMode error: %+v", e)
				}
			}
		})
	}
}

type nonCancellableBlockingTestXrayAdapter struct {
	libxray.Adapter
	mu        sync.Mutex
	calls     int
	startedCh chan struct{}
	releaseCh chan struct{}
	once      sync.Once
}

func (a *nonCancellableBlockingTestXrayAdapter) TestXray(ctx context.Context, configJSON string) error {
	a.mu.Lock()
	a.calls++
	n := a.calls
	a.mu.Unlock()
	if n == 1 {
		a.once.Do(func() { close(a.startedCh) })
		<-a.releaseCh
		return errors.New("slow old test finished")
	}
	return a.Adapter.TestXray(ctx, configJSON)
}

func (a *nonCancellableBlockingTestXrayAdapter) callCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls
}

// R32: Blocking TestXray that does not immediately react to cancellation must serialize with NetChanged's TestXray/Start.
func TestR32_NonCancellableBlockingTestXraySerializesWithNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)

	adapter := &nonCancellableBlockingTestXrayAdapter{
		Adapter:   baseFake,
		startedCh: make(chan struct{}),
		releaseCh: make(chan struct{}),
	}
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for blocking TestXray")
	}

	switchingSeen := make(chan struct{}, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
			select {
			case switchingSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	netChangedDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netChangedDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case <-switchingSeen:
	case <-time.After(2 * time.Second):
		close(adapter.releaseCh)
		t.Fatal("timed out waiting for actor to enter StateSwitching")
	}
	if got := adapter.callCount(); got != 1 {
		close(adapter.releaseCh)
		t.Fatalf("R32: NetChanged entered TestXray while old TestXray was still blocked; calls=%d", got)
	}
	if baseFake.GetXrayState() != libxray.StateStopped {
		close(adapter.releaseCh)
		t.Fatalf("R32: RunXray started while old TestXray was still blocked")
	}

	close(adapter.releaseCh)
	select {
	case err := <-netChangedDone:
		if err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ReportNetChanged hung after TestXray unblocked")
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
}

// R33: HYBRID restartCoreForNodeSwitch must invoke Zapret StartForMode with the new patchRes and handle failure before EventSwitchCompleted.
func TestR33_HybridRestartCoreForNodeSwitchRestoresZapretAndHandlesFailure(t *testing.T) {
	for _, failZapret := range []bool{false, true} {
		name := "success"
		if failZapret {
			name = "zapret_failure"
		}
		t.Run(name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)

			var overrideCalls atomic.Int32
			routing := &fakeRoutingClient{
				overrideHook: func(_ context.Context, _, _ string) error {
					if overrideCalls.Add(1) == 1 {
						return errors.New("override failed; force restartCoreForNodeSwitch")
					}
					return nil
				},
			}
			zapret := &zapretPatchRecordingHooks{}
			if failZapret {
				zapret.failOn = 2
			}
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
				orchestrator.WithZapretHooks(zapret),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
				EntryId: ids[0],
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     ids[0],
				OutboundTag: "wifi-de",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("SignalDegraded: %v", err)
			}

			if failZapret {
				faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
				if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
					t.Fatalf("R33: expected Fault when HYBRID StartForMode fails in restartCoreForNodeSwitch, got %+v", faultSt)
				}
				tl, _ := actor.Timeline(context.Background(), 40, 0)
				for _, e := range tl {
					if strings.HasPrefix(e.GetSummary(), "restarted core on node ") {
						t.Fatalf("R33: must NOT emit successful node switch timeline on Zapret failure: %+v", e)
					}
				}
			} else {
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					cur, _ := actor.Status(context.Background())
					if cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && cur.GetActiveOutboundTag() == "lte-de" {
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
				cur, _ := actor.Status(context.Background())
				if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || cur.GetActiveOutboundTag() != "lte-de" {
					t.Fatalf("R33: expected ConnectedVerified on lte-de, got %+v", cur)
				}
				zapret.mu.Lock()
				defer zapret.mu.Unlock()
				if len(zapret.patches) != 2 || zapret.patches[1] == nil || zapret.patches[1] == zapret.patches[0] || zapret.modes[1] != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
					t.Fatalf("R33: expected StartForMode(HYBRID) called with new patchRes on node switch restart, got modes=%v patches=%v", zapret.modes, zapret.patches)
				}
			}
		})
	}
}

type strictExitedRunner struct {
	orchestrator.CoreRunner
	startCalls     atomic.Int32
	stopCalls      atomic.Int32
	exitedCalls    atomic.Int32
	exited1Entered chan struct{}
	releaseExited1 chan struct{}
}

func (r *strictExitedRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	if err := r.CoreRunner.Start(ctx, cfg); err != nil {
		return err
	}
	r.startCalls.Add(1)
	return nil
}

func (r *strictExitedRunner) Stop(ctx context.Context) error {
	r.stopCalls.Add(1)
	return r.CoreRunner.Stop(ctx)
}

func (r *strictExitedRunner) Exited() <-chan orchestrator.CoreExitInfo {
	n := r.exitedCalls.Add(1)
	ch := r.CoreRunner.Exited()
	if n == 1 && r.exited1Entered != nil {
		close(r.exited1Entered)
		<-r.releaseExited1
	}
	return ch
}

// R10/R49: launchStartWorker must capture Exited() under runnerMu together with Start()
// so a replacement process cannot replace launch 1 before its Exited() channel is captured.
func TestR10_StaleWorkerUsesCapturedExitChannelNotReplacement(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	baseRunner := orchestrator.NewInProcRunner(fake)
	exited1Entered := make(chan struct{})
	releaseExited1 := make(chan struct{})
	runner := &strictExitedRunner{
		CoreRunner:     baseRunner,
		exited1Entered: exited1Entered,
		releaseExited1: releaseExited1,
	}
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseExited1) })

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	connectDone := make(chan error, 1)
	go func() {
		_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "lte-de"})
		connectDone <- cErr
	}()

	select {
	case <-exited1Entered:
	case <-time.After(2 * time.Second):
		t.Fatal("R49: timed out waiting for first Exited() right after Start()")
	}
	if runner.startCalls.Load() != 1 {
		t.Fatalf("R49: expected exactly 1 Start() before first Exited() returns, got %d", runner.startCalls.Load())
	}

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case err := <-netDone:
		t.Fatalf("R49: ReportNetChanged completed replacement before first Exited() channel was captured (err=%v)", err)
	case <-time.After(40 * time.Millisecond):
	}
	if runner.startCalls.Load() != 1 || runner.stopCalls.Load() != 0 {
		t.Fatalf("R49: process replacement ran while first Exited() barrier was held (starts=%d stops=%d)", runner.startCalls.Load(), runner.stopCalls.Load())
	}

	releaseOnce.Do(func() { close(releaseExited1) })

	if err := <-connectDone; err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	_, _ = actor.Status(context.Background())

	if gotEx, gotSt := runner.exitedCalls.Load(), runner.startCalls.Load(); gotEx > gotSt {
		t.Fatalf("R10: Exited() called %d times for %d Start() calls (read outside startRunnerUnlocked)", gotEx, gotSt)
	}

	degradedSeen := make(chan struct{}, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			select {
			case degradedSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	baseRunner.SimulateCrash(1, "post-netchange crash")
	select {
	case <-degradedSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("R10: replacement runner crash was not delivered to actor")
	}
}

// R16: After clear RPC succeeds and SQLite write transiently fails, AddRule failure fallback
// must reset clearOverrideRPCDone, not re-apply the cleared pin, and persist pool tag cleanly.
func TestR16_ClearedOverrideNotReappliedOnAddRuleFallbackAndNextDrift(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var nowMu sync.Mutex
	curNow := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curNow
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.QuarantineBackoff = []time.Duration{10 * time.Second}
	timers.BalancerDriftCheckInterval = 1 * time.Hour
	timers.ApplyingRollbackTimeout = 2 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(nowFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	lteVerified := make(chan struct{}, 1)
	unsubLte := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil &&
			sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED &&
			sc.GetStatus().GetActiveOutboundTag() == "lte-de" {
			select {
			case lteVerified <- struct{}{}:
			default:
			}
		}
	})
	defer unsubLte()

	// Trigger node switch wifi-de -> lte-de so overrideActive=true, userPinnedOverride=false.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}
	select {
	case <-lteVerified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for switch to lte-de")
	}

	// Fail the next active_outbound_tag write to auto-pool once so clearOverrideRPCDone=true stays set.
	if _, err := st.DB().Exec(`
		CREATE TABLE r16_attempts (cnt INTEGER NOT NULL);
		INSERT INTO r16_attempts (cnt) VALUES (0);
		CREATE TRIGGER fail_pool_persist_once
		BEFORE UPDATE OF active_outbound_tag ON servers
		WHEN NEW.active_outbound_tag = 'auto-pool'
		BEGIN
			UPDATE r16_attempts SET cnt = cnt + 1;
			SELECT CASE
				WHEN (SELECT cnt FROM r16_attempts) = 1 THEN RAISE(FAIL, 'transient sqlite error')
			END;
		END;`); err != nil {
		t.Fatalf("install trigger: %v", err)
	}

	nowMu.Lock()
	curNow = curNow.Add(30 * time.Second)
	nowMu.Unlock()

	if err := actor.CheckBalancerDrift(context.Background()); err == nil {
		t.Fatal("expected transient SQLite error on first CheckBalancerDrift clear persist")
	}

	ovCountAfterClear := len(routing.snapshotOverrides())
	routing.mu.Lock()
	routing.addRuleErr = errors.New("AddRule unsupported")
	routing.mu.Unlock()

	next := orchestrator.DefaultSettings()
	next.Rules = &enginev1.RulesConfig{
		DomainRules: []*enginev1.DomainRule{{Pattern: "example.com", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
	}
	if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
		t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
	}
	verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verified.GetActiveOutboundTag() != "auto-pool" {
		t.Fatalf("R16: expected auto-pool after AddRule fallback restart, got %q", verified.GetActiveOutboundTag())
	}

	ovs := routing.snapshotOverrides()
	for i := ovCountAfterClear; i < len(ovs); i++ {
		if ovs[i].Target == "lte-de" {
			t.Fatalf("R16: must NOT reapply already-cleared pin lte-de on AddRule fallback restart: %+v", ovs[ovCountAfterClear:])
		}
	}

	srvDB, err := ss.GetServer(context.Background(), poolID)
	if err != nil || srvDB.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R16: expected SQLite active_outbound_tag=auto-pool, got %q err=%v", srvDB.ActiveOutboundTag, err)
	}

	// Subsequent drift check must be a clean no-op without stale clearOverrideRPCDone.
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("R16: follow-up CheckBalancerDrift: %v", err)
	}
	if len(routing.snapshotOverrides()) != len(ovs) {
		t.Fatalf("R16: expected no extra OverrideBalancerTarget on follow-up drift, got %+v", routing.snapshotOverrides())
	}
}

// R27: Delay between stopRunnerIfLaunchID and Zapret Stop in cleanupUnownedLaunch
// must not stop a newer HYBRID Zapret instance started by NetChanged.
func TestR27_CleanupUnownedLaunchDelayBetweenStopsPreservesNewHybridZapret(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(fake)
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	var blockOv atomic.Bool
	blockOv.Store(true)
	ovEntered := make(chan struct{}, 1)
	ovRelease := make(chan struct{})
	ovReturned := make(chan struct{}, 1)
	routing := &fakeRoutingClient{
		overrideHook: func(ctx context.Context, _ string, target string) error {
			if target == "lte-de" && blockOv.CompareAndSwap(true, false) {
				select {
				case ovEntered <- struct{}{}:
				default:
				}
				<-ctx.Done()
				<-ovRelease
				select {
				case ovReturned <- struct{}{}:
				default:
				}
				return errors.New("canceled")
			}
			return nil
		},
	}
	zapret := &zapretPatchRecordingHooks{}
	timers := orchestrator.DefaultTimers()
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithZapretHooks(zapret),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	betweenStops := make(chan struct{})
	releaseZapretStop := make(chan struct{})
	cleanupDone := make(chan struct{})
	var betweenOnce sync.Once
	var cleanupOnce sync.Once
	actor.SetBetweenCleanupStopsHookForTest(func(launchID uint64) {
		if launchID == 1 {
			betweenOnce.Do(func() {
				close(betweenStops)
				<-releaseZapretStop
			})
		}
	})
	actor.SetAfterCleanupUnownedHookForTest(func(launchID uint64) {
		if launchID == 1 {
			cleanupOnce.Do(func() {
				close(cleanupDone)
			})
		}
	})

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		EntryId:   poolID,
		TargetTag: "lte-de",
	}); err != nil {
		t.Fatalf("Connect(HYBRID): %v", err)
	}
	select {
	case <-ovEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial HYBRID OverrideBalancerTarget")
	}

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	close(ovRelease)
	select {
	case <-ovReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for canceled OverrideBalancerTarget to return")
	}
	select {
	case <-betweenStops:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pause between runner Stop and zapret Stop")
	}

	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	zapret.mu.Lock()
	stopsBefore := zapret.stops
	modesBefore := len(zapret.modes)
	zapret.mu.Unlock()
	if modesBefore < 2 {
		t.Fatalf("expected NetChanged to start replacement HYBRID Zapret, modes=%d", modesBefore)
	}

	close(releaseZapretStop)
	select {
	case <-cleanupDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cleanupUnownedLaunch to finish")
	}
	_, _ = actor.Status(context.Background())

	zapret.mu.Lock()
	stopsAfter := zapret.stops
	zapret.mu.Unlock()
	if stopsAfter != stopsBefore {
		t.Fatalf("R27: stale cleanup stopped replacement HYBRID Zapret (stops before=%d after=%d)", stopsBefore, stopsAfter)
	}
}

// R12: SelectServer(B, ReconnectIfActive=false) while pool A is running must keep A as session owner
// for Watchdog signals, CheckBalancerDrift, and NetChanged without corrupting B's SQLite tag.
func TestR12_SelectServerWithoutReconnectPreservesSessionOwnerAcrossWatchdogDriftAndNetChanged(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
	poolA, singleB := ids[0], ids[1]

	bBefore, err := ss.GetServer(context.Background(), singleB)
	if err != nil {
		t.Fatalf("GetServer B: %v", err)
	}
	wantBTag := bBefore.ActiveOutboundTag

	var nowMu sync.Mutex
	curNow := time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curNow
	}

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.QuarantineBackoff = []time.Duration{10 * time.Second}
	timers.BalancerDriftCheckInterval = 1 * time.Hour
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(nowFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolA}); err != nil {
		t.Fatalf("Connect pool A: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	lteVerified := make(chan struct{}, 2)
	unsubLte := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil &&
			sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED &&
			sc.GetStatus().GetActiveOutboundTag() == "lte-de" {
			select {
			case lteVerified <- struct{}{}:
			default:
			}
		}
	})
	defer unsubLte()

	// Switch node wifi-de -> lte-de on pool A.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolA,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}
	select {
	case <-lteVerified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first switch to lte-de")
	}

	if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{
		EntryId:           singleB,
		ReconnectIfActive: false,
	}); err != nil {
		t.Fatalf("SelectServer(B, ReconnectIfActive=false): %v", err)
	}

	// Watchdog signal naming running pool A must NOT be dropped.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalGeoUpdated,
		EntryID:     poolA,
		ExitIP:      "203.0.113.42",
		CountryCode: "NL",
	}); err != nil {
		t.Fatalf("SignalGeoUpdated for A: %v", err)
	}
	stAfterGeo, _ := actor.Status(context.Background())
	if stAfterGeo.GetExitIp() != "203.0.113.42" {
		t.Fatalf("R12: expected SignalGeoUpdated for A accepted after SelectServer(B), got exit_ip=%q", stAfterGeo.GetExitIp())
	}

	// Drift expiry on A must write auto-pool to A and leave B's tag untouched.
	nowMu.Lock()
	curNow = curNow.Add(30 * time.Second)
	nowMu.Unlock()
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}
	aAfterDrift, _ := ss.GetServer(context.Background(), poolA)
	bAfterDrift, _ := ss.GetServer(context.Background(), singleB)
	if aAfterDrift.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R12: expected drift to write auto-pool to A, got %q", aAfterDrift.ActiveOutboundTag)
	}
	if bAfterDrift.ActiveOutboundTag != wantBTag {
		t.Fatalf("R12: expected drift to preserve B tag %q, got %q", wantBTag, bAfterDrift.ActiveOutboundTag)
	}

	// Now degrade A again to pin lte-de while B is still selected, then ReportNetChanged.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolA,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded 2: %v", err)
	}
	select {
	case <-lteVerified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second switch to lte-de")
	}

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	aAfterNet, _ := ss.GetServer(context.Background(), poolA)
	bAfterNet, _ := ss.GetServer(context.Background(), singleB)
	if aAfterNet.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R12: expected NetChanged to reset A tag to auto-pool, got %q", aAfterNet.ActiveOutboundTag)
	}
	if bAfterNet.ActiveOutboundTag != wantBTag {
		t.Fatalf("R12: expected NetChanged to preserve B tag %q, got %q", wantBTag, bAfterNet.ActiveOutboundTag)
	}
}

// R29: Stale SignalNetDown from previous NetEpoch delivered while NetChanged clear is blocked
// in StateSwitching must be ignored instead of halting the new generation into Offline.
func TestR29_OldEpochSignalNetDownIgnoredWhileClearBlockedInSwitching(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	var blockClear atomic.Bool
	clearEntered := make(chan struct{}, 1)
	releaseClear := make(chan struct{})
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "" && blockClear.CompareAndSwap(true, false) {
				select {
				case clearEntered <- struct{}{}:
				default:
				}
				<-releaseClear
			}
			return nil
		},
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	oldSess := wd.ActiveSessionID()
	oldEpoch := wd.ActiveNetEpoch()
	blockClear.Store(true)

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	select {
	case <-clearEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for NetChanged clear in StateSwitching")
	}

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:       watchdog.SignalNetDown,
		SessionID:  oldSess,
		NetEpoch:   oldEpoch,
		EntryID:    poolID,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		Detail:     "stale net down during switching clear",
	}); err != nil {
		close(releaseClear)
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}

	close(releaseClear)
	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	cur := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("R29: expected ConnectedVerified, got %+v", cur)
	}
}

// R30: Phase 2 timeout in Verifying must close the attempt, cancel Verify's context,
// and ignore any late Verify outcome arriving before the 15ms retry begins.
func TestR30_Phase2TimeoutClosesAttemptCancelsCtxAndIgnoresLateVerify(t *testing.T) {
	for _, latePassed := range []bool{false, true} {
		name := "late_fail_does_not_fault"
		if latePassed {
			name = "late_pass_does_not_verify"
		}
		t.Run(name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

			timers := orchestrator.DefaultTimers()
			timers.ConsecutiveStartFailuresForFault = 2
			timers.Phase2VerifyTimeout = 25 * time.Millisecond

			var calls atomic.Int32
			call1Done := make(chan struct{})
			call2Started := make(chan struct{})
			var actor *orchestrator.Actor
			var err error
			actor, err = orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(ctx context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					if !p.IsAfterNetSwap {
						return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
					}
					n := calls.Add(1)
					if n == 1 {
						<-ctx.Done()
						defer close(call1Done)
						if latePassed {
							return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
						}
						return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, Detail: "late after deadline"}
					}
					close(call2Started)
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}

			select {
			case <-call1Done:
			case <-time.After(2 * time.Second):
				t.Fatal("R30: expected attempt 1 Verify ctx cancelled on Phase2VerifyTimeout")
			}

			// Drain actor after late attempt 1 result and verify state is still Verifying before attempt 2.
			midSt, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			if midSt.GetState() == enginev1.ConnectionState_CONNECTION_STATE_FAULT {
				t.Fatalf("R30: late Verify failure after timeout double-counted to Fault: %+v", midSt)
			}

			select {
			case <-call2Started:
			case <-time.After(2 * time.Second):
				t.Fatal("R30: expected retry attempt 2 to start")
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		})
	}
}

// R35: NetChanged during StateProbing must resume candidate selection over the current Connect target
// instead of launching a stale previous activeEntryID or failing on empty activeEntryID.
func TestR35_NetChangedDuringProbingResumesTargetCandidates(t *testing.T) {
	t.Run("explicit_B_with_previous_A", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		var pingCalls atomic.Int32
		ping1Entered := make(chan struct{})
		ping1Release := make(chan struct{})
		fake.PingBatchFn = func(ctx context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			if pingCalls.Add(1) == 1 {
				close(ping1Entered)
				select {
				case <-ctx.Done():
				case <-ping1Release:
				}
				return nil, ctx.Err()
			}
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		// Leave previous activeEntryID = entryA in Idle without lastGood.
		if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-ping1Entered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Probing PingBatch")
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		close(ping1Release)

		verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if verified.GetActiveEntryId() != entryB {
			t.Fatalf("R35: expected Connect(B) resumed to verify %q, got %q", entryB, verified.GetActiveEntryId())
		}
	})

	t.Run("empty_activeEntryID", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)

		var pingCalls atomic.Int32
		ping1Entered := make(chan struct{})
		fake.PingBatchFn = func(ctx context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			if pingCalls.Add(1) == 1 {
				close(ping1Entered)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 12, Code: 204}
			}
			return out, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{}); err != nil {
			t.Fatalf("Connect(auto): %v", err)
		}
		select {
		case <-ping1Entered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for auto Connect Probing PingBatch")
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}

		verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if !slices.Contains(ids, verified.GetActiveEntryId()) {
			t.Fatalf("R35: expected verified server from candidates %v, got %q", ids, verified.GetActiveEntryId())
		}
	})
}

type nonCancellablePingRunner struct {
	orchestrator.CoreRunner
	startCalls atomic.Int32
}

func (r *nonCancellablePingRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	r.startCalls.Add(1)
	return r.CoreRunner.Start(ctx, cfg)
}

// R36: Blocking PingBatch in PingServers must serialize with Connect's runnerMu Start.
func TestR36_PingServersBlockingPingBatchSerializesWithConnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB, testVlessConfigA, testVlessConfigB, testVlessConfigA, testVlessConfigB)

	probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
		IfName:          "Wi-Fi",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		HasConnectivity: true,
	}}
	obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
	_, fp, err := obs.Current(context.Background())
	if err != nil {
		t.Fatalf("Current netwatch: %v", err)
	}
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        ids[0],
		NetFingerprint: fp.FingerprintID,
		LatencyMs:      10,
		VerifiedAtUnix: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}

	var pingCalls atomic.Int32
	pingEntered := make(chan struct{})
	pingRelease := make(chan struct{})
	pingExited := make(chan struct{})
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		if pingCalls.Add(1) == 1 {
			close(pingEntered)
			<-pingRelease
			defer close(pingExited)
		}
		out := make([]libxray.PingResult, len(req.Configs))
		for i := range out {
			out[i] = libxray.PingResult{Success: true, DelayMs: 10, Code: 204}
		}
		return out, nil
	}
	runner := &nonCancellablePingRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithNetwatch(obs),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	cancelledSeen := make(chan struct{}, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if pp := ev.GetPingProgress(); pp != nil && pp.GetCancelled() {
			select {
			case cancelledSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	if _, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{AllServers: true}); err != nil {
		t.Fatalf("PingServers: %v", err)
	}
	select {
	case <-pingEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for blocking PingBatch")
	}

	startingSeen := make(chan struct{}, 1)
	unsubStart := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_STARTING {
			select {
			case startingSeen <- struct{}{}:
			default:
			}
		}
	})
	defer unsubStart()

	connectDone := make(chan error, 1)
	go func() {
		_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]})
		connectDone <- cErr
	}()

	select {
	case <-startingSeen:
	case <-time.After(2 * time.Second):
		close(pingRelease)
		t.Fatal("timed out waiting for Connect to enter StateStarting")
	}
	// While PingBatch still holds runnerMu, Start must not have executed.
	if runner.startCalls.Load() != 0 {
		close(pingRelease)
		t.Fatalf("R36: CoreRunner.Start ran (%d times) while PingBatch was in progress", runner.startCalls.Load())
	}

	close(pingRelease)
	<-pingExited
	if err := <-connectDone; err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	select {
	case <-cancelledSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("R36: expected PingServers to emit Cancelled=true after Connect started")
	}
	if pingCalls.Load() != 1 {
		t.Fatalf("R36: expected second PingBatch suppressed after Connect, got %d calls", pingCalls.Load())
	}
}

type blockingZapretModeHooks struct {
	mu        sync.Mutex
	calls     int
	blockCall int
	startedCh chan struct{}
	releaseCh chan struct{}
	failFrom  int
	modes     []enginev1.ConnectionMode
	stops     int
	once      sync.Once
}

func (z *blockingZapretModeHooks) StartForMode(ctx context.Context, mode enginev1.ConnectionMode, _ *patcher.PatchResult) error {
	z.mu.Lock()
	z.calls++
	n := z.calls
	z.modes = append(z.modes, mode)
	failFrom := z.failFrom
	blockCall := z.blockCall
	if blockCall <= 0 {
		blockCall = 1
	}
	z.mu.Unlock()
	if n == blockCall && z.startedCh != nil {
		z.once.Do(func() { close(z.startedCh) })
		<-ctx.Done()
		<-z.releaseCh
		return ctx.Err()
	}
	if failFrom > 0 && n >= failFrom {
		return errors.New("zapret start failed")
	}
	return nil
}

func (z *blockingZapretModeHooks) Stop(_ context.Context) error {
	z.mu.Lock()
	z.stops++
	z.mu.Unlock()
	return nil
}

func (z *blockingZapretModeHooks) Status(_ context.Context) *enginev1.ZapretStatus {
	z.mu.Lock()
	defer z.mu.Unlock()
	return &enginev1.ZapretStatus{Installed: true, Running: len(z.modes) > z.stops}
}

// R37: Interrupting VPN->ZAPRET SetSettings with NetChanged must ensure Zapret starts
// (or fails to Fault) instead of falsely reaching ConnectedVerified with Zapret stopped.
func TestR37_InterruptedVPNToZapretApplyVerifiesZapretBeforeConnectedVerified(t *testing.T) {
	for _, failAfterNetChanged := range []bool{false, true} {
		name := "zapret_starts_after_net_changed"
		if failAfterNetChanged {
			name = "zapret_failure_after_net_changed_faults"
		}
		t.Run(name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

			z := &blockingZapretModeHooks{
				startedCh: make(chan struct{}),
				releaseCh: make(chan struct{}),
			}
			if failAfterNetChanged {
				z.failFrom = 2
			}
			timers := orchestrator.DefaultTimers()
			timers.ConsecutiveStartFailuresForFault = 1
			timers.ApplyingRollbackTimeout = 2 * time.Second
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithZapretHooks(z),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() {
				select {
				case <-z.releaseCh:
				default:
					close(z.releaseCh)
				}
				_ = actor.Close()
			}()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				EntryId: ids[0],
			}); err != nil {
				t.Fatalf("Connect(VPN): %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			next := orchestrator.DefaultSettings()
			next.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
			if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
				t.Fatalf("SetSettings(ZAPRET): hot=%v err=%v", hot, err)
			}
			select {
			case <-z.startedCh:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for initial ZAPRET StartForMode")
			}

			netDone := make(chan error, 1)
			go func() {
				cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
				netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
			}()

			close(z.releaseCh)
			if err := <-netDone; err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}

			if failAfterNetChanged {
				faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
				if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
					t.Fatalf("R37: expected Fault when Zapret fails after interrupted VPN->ZAPRET apply, got %+v", faultSt)
				}
			} else {
				verSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
				if verSt.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
					t.Fatalf("R37: expected ZAPRET mode Verified, got %+v", verSt)
				}
				z.mu.Lock()
				calls := z.calls
				z.mu.Unlock()
				if calls < 2 {
					t.Fatalf("R37: expected Zapret StartForMode retried after interrupted apply, got %d calls", calls)
				}
			}
		})
	}
}

// R37: Interrupting HYBRID->ZAPRET SetSettings with NetChanged when ConsecutiveStartFailuresForFault=3
// and Zapret retry fails must not treat the old HYBRID zapretOwnerID as an active ZAPRET instance.
func TestR37_InterruptedHybridToZapretThreshold3FaultsOnRetryError(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	z := &blockingZapretModeHooks{
		blockCall: 2,
		failFrom:  3,
		startedCh: make(chan struct{}),
		releaseCh: make(chan struct{}),
	}
	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 3
	timers.ApplyingRollbackTimeout = 2 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithZapretHooks(z),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() {
		select {
		case <-z.releaseCh:
		default:
			close(z.releaseCh)
		}
		_ = actor.Close()
	}()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		EntryId: ids[0],
	}); err != nil {
		t.Fatalf("Connect(HYBRID): %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	var verifiedZapret atomic.Bool
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil &&
			sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED &&
			sc.GetStatus().GetMode() == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			verifiedZapret.Store(true)
		}
	})
	defer unsub()

	next := orchestrator.DefaultSettings()
	next.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
	if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
		t.Fatalf("SetSettings(ZAPRET): hot=%v err=%v", hot, err)
	}
	select {
	case <-z.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for HYBRID->ZAPRET StartForMode call #2")
	}

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	close(z.releaseCh)
	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("R37: expected Fault after 3 failed Phase 2 attempts, got %+v", faultSt)
	}
	if verifiedZapret.Load() {
		t.Fatal("R37: falsely reached ConnectedVerified in ZAPRET mode using stale HYBRID zapretOwnerID")
	}
}

// R12: SelectServer(B, ReconnectIfActive=false) while pool A is active must preserve A as session owner
// across double OverrideBalancerTarget failure in restartCoreForNodeSwitch so A is quarantined and failover picks B.
func TestR12_SelectServerWithoutReconnectDoubleOverrideFailureFailsOverToB(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig, testVlessConfigB)
	poolA, singleB := ids[0], ids[1]

	wantBTag := "proxy-fi"

	routing := &fakeRoutingClient{}
	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.QuarantineBackoff = []time.Duration{10 * time.Second}
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolA}); err != nil {
		t.Fatalf("Connect pool A: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{
		EntryId:           singleB,
		ReconnectIfActive: false,
	}); err != nil {
		t.Fatalf("SelectServer(B, ReconnectIfActive=false): %v", err)
	}

	bVerified := make(chan *enginev1.EngineStatus, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil &&
			sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED &&
			sc.GetStatus().GetActiveEntryId() == singleB {
			select {
			case bVerified <- sc.GetStatus():
			default:
			}
		}
	})
	defer unsub()

	routing.mu.Lock()
	routing.overrideErr = errors.New("override failed twice")
	routing.mu.Unlock()

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolA,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}

	select {
	case stB := <-bVerified:
		if stB.GetActiveOutboundTag() != wantBTag {
			t.Fatalf("R12: expected B outbound tag %q, got %q", wantBTag, stB.GetActiveOutboundTag())
		}
	case <-time.After(2 * time.Second):
		cur, _ := actor.Status(context.Background())
		t.Fatalf("R12: timed out waiting for failover to B after double override failure on A (status=%+v)", cur)
	}

	aDB, _ := ss.GetServer(context.Background(), poolA)
	bDB, _ := ss.GetServer(context.Background(), singleB)
	if aDB.QuarantineUntilUnix == 0 {
		t.Fatal("R12: expected pool A quarantined in SQLite after double override failure")
	}
	if bDB.QuarantineUntilUnix != 0 {
		t.Fatalf("R12: single B must not be quarantined when pool A failed over, got %d", bDB.QuarantineUntilUnix)
	}
}

type blockingAddRuleRouting struct {
	*fakeRoutingClient
	addEntered     chan struct{}
	releaseAddRule chan struct{}
	addOnce        sync.Once
}

func (r *blockingAddRuleRouting) AddRule(ctx context.Context, apiPort int, rules []map[string]any, shouldAppend bool) error {
	if r.addEntered != nil {
		r.addOnce.Do(func() { close(r.addEntered) })
	}
	if r.releaseAddRule != nil {
		<-r.releaseAddRule
	}
	return r.fakeRoutingClient.AddRule(ctx, apiPort, rules, shouldAppend)
}

// R16: When drift clear completes before SetSettings (with transient SQLite error) or during Applying,
// AddRule success + Phase 2 rollback must not re-apply the cleared pin and must persist auto-pool in SQLite.
func TestR16_ClearedOverrideRollbackAfterAddRuleSuccessPersistsPool(t *testing.T) {
	t.Run("clear_before_SetSettings_with_transient_db_err", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}

		var failApplyPhase2 atomic.Bool
		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.ApplyingRollbackTimeout = 40 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply && failApplyPhase2.Load() {
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT, Detail: "apply phase2 failed"}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		lteVerified := make(chan struct{}, 1)
		rollbackVerified := make(chan *enginev1.EngineStatus, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
				if sc.GetStatus().GetActiveOutboundTag() == "lte-de" {
					select {
					case lteVerified <- struct{}{}:
					default:
					}
				}
				if sc.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
					select {
					case rollbackVerified <- sc.GetStatus():
					default:
					}
				}
			}
		})
		defer unsub()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		select {
		case <-lteVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for switch to lte-de")
		}

		if _, err := st.DB().Exec(`
			CREATE TABLE r16_rb_attempts (cnt INTEGER NOT NULL);
			INSERT INTO r16_rb_attempts (cnt) VALUES (0);
			CREATE TRIGGER fail_pool_rb_once
			BEFORE UPDATE OF active_outbound_tag ON servers
			WHEN NEW.active_outbound_tag = 'auto-pool'
			BEGIN
				UPDATE r16_rb_attempts SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM r16_rb_attempts) = 1 THEN RAISE(FAIL, 'transient sqlite error')
				END;
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		nowMu.Lock()
		curNow = curNow.Add(30 * time.Second)
		nowMu.Unlock()
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected transient SQLite error on first CheckBalancerDrift clear persist")
		}

		ovCountAfterClear := len(routing.snapshotOverrides())
		failApplyPhase2.Store(true)

		next := orchestrator.DefaultSettings()
		next.Rules = &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{{Pattern: "example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
		}
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}

		select {
		case stRb := <-rollbackVerified:
			if stRb.GetActiveOutboundTag() != "auto-pool" {
				t.Fatalf("R16: expected auto-pool after rollback, got %q", stRb.GetActiveOutboundTag())
			}
		case <-time.After(2 * time.Second):
			cur, _ := actor.Status(context.Background())
			t.Fatalf("R16: timed out waiting for rollback ConnectedVerified (status=%+v)", cur)
		}

		ovs := routing.snapshotOverrides()
		for i := ovCountAfterClear; i < len(ovs); i++ {
			if ovs[i].Target == "lte-de" {
				t.Fatalf("R16: rollback re-applied cleared pin lte-de: %+v", ovs[ovCountAfterClear:])
			}
		}
		srvDB, err := ss.GetServer(context.Background(), poolID)
		if err != nil || srvDB.ActiveOutboundTag != "auto-pool" {
			t.Fatalf("R16: expected SQLite active_outbound_tag=auto-pool after rollback, got %q err=%v", srvDB.ActiveOutboundTag, err)
		}
	})

	t.Run("clear_completes_during_Applying_before_rollback", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}

		clearEntered := make(chan struct{})
		releaseClear := make(chan struct{})
		var clearOnce sync.Once
		baseRouting := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "" {
					clearOnce.Do(func() { close(clearEntered) })
					<-releaseClear
				}
				return nil
			},
		}
		routing := &blockingAddRuleRouting{
			fakeRoutingClient: baseRouting,
			addEntered:        make(chan struct{}),
			releaseAddRule:    make(chan struct{}),
		}

		var failApplyPhase2 atomic.Bool
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.ApplyingRollbackTimeout = 60 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply && failApplyPhase2.Load() {
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT, Detail: "apply phase2 failed"}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-releaseClear:
			default:
				close(releaseClear)
			}
			select {
			case <-routing.releaseAddRule:
			default:
				close(routing.releaseAddRule)
			}
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		lteVerified := make(chan struct{}, 1)
		rollbackVerified := make(chan *enginev1.EngineStatus, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
				if sc.GetStatus().GetActiveOutboundTag() == "lte-de" {
					select {
					case lteVerified <- struct{}{}:
					default:
					}
				}
				if sc.GetReasonCode() == enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
					select {
					case rollbackVerified <- sc.GetStatus():
					default:
					}
				}
			}
		})
		defer unsub()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		select {
		case <-lteVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for switch to lte-de")
		}

		// Start drift clear and block it in OverrideBalancerTarget("", "").
		nowMu.Lock()
		curNow = curNow.Add(30 * time.Second)
		nowMu.Unlock()
		driftErrCh := make(chan error, 1)
		go func() {
			driftErrCh <- actor.CheckBalancerDrift(context.Background())
		}()
		<-clearEntered

		// Enter Applying via SetSettings and block AddRule while clear completes in StateApplying.
		failApplyPhase2.Store(true)
		next := orchestrator.DefaultSettings()
		next.Rules = &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{{Pattern: "example.net", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
		}
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}
		<-routing.addEntered

		// Complete drift clear while actor is in StateApplying.
		close(releaseClear)
		if err := <-driftErrCh; err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		ovCountAfterClear := len(baseRouting.snapshotOverrides())

		// Allow AddRule to succeed -> Verifying -> ApplyTimeout15s rollback.
		close(routing.releaseAddRule)
		select {
		case stRb := <-rollbackVerified:
			if stRb.GetActiveOutboundTag() != "auto-pool" {
				t.Fatalf("R16: expected auto-pool after rollback, got %q", stRb.GetActiveOutboundTag())
			}
		case <-time.After(2 * time.Second):
			cur, _ := actor.Status(context.Background())
			t.Fatalf("R16: timed out waiting for rollback ConnectedVerified (status=%+v)", cur)
		}

		ovs := baseRouting.snapshotOverrides()
		for i := ovCountAfterClear; i < len(ovs); i++ {
			if ovs[i].Target == "lte-de" {
				t.Fatalf("R16: rollback re-applied cleared pin lte-de after clear in Applying: %+v", ovs[ovCountAfterClear:])
			}
		}
		srvDB, err := ss.GetServer(context.Background(), poolID)
		if err != nil || srvDB.ActiveOutboundTag != "auto-pool" {
			t.Fatalf("R16: expected SQLite active_outbound_tag=auto-pool after rollback, got %q err=%v", srvDB.ActiveOutboundTag, err)
		}
	})

	t.Run("clear_completes_after_AddRule_and_Phase2_reach_Verified", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}

		clearEntered := make(chan struct{})
		releaseClear := make(chan struct{})
		var clearOnce sync.Once
		routing := &fakeRoutingClient{
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "" {
					clearOnce.Do(func() { close(clearEntered) })
					<-releaseClear
				}
				return nil
			},
		}

		wdHooks := &recordingWatchdogHooks{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.ApplyingRollbackTimeout = 2 * time.Second
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		applyVerified := make(chan struct{}, 1)
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-releaseClear:
			default:
				close(releaseClear)
			}
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		lteVerified := make(chan struct{}, 1)
		var watchApply atomic.Bool
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
				if sc.GetStatus().GetActiveOutboundTag() == "lte-de" && !watchApply.Load() {
					select {
					case lteVerified <- struct{}{}:
					default:
					}
				}
				if watchApply.Load() {
					select {
					case applyVerified <- struct{}{}:
					default:
					}
				}
			}
		})
		defer unsub()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		select {
		case <-lteVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for switch to lte-de")
		}

		// Start drift clear and block in OverrideBalancerTarget("", "") before SetSettings.
		nowMu.Lock()
		curNow = curNow.Add(30 * time.Second)
		nowMu.Unlock()
		driftErrCh := make(chan error, 1)
		go func() {
			driftErrCh <- actor.CheckBalancerDrift(context.Background())
		}()
		select {
		case <-clearEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for clear OverrideBalancerTarget")
		}

		// Hot-apply rules via AddRule and wait until Phase 2 reaches ConnectedVerified while clear RPC is still in flight.
		watchApply.Store(true)
		next := orchestrator.DefaultSettings()
		next.Rules = &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{{Pattern: "example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
		}
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings hot rules: hot=%v err=%v", hot, err)
		}
		select {
		case <-applyVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for hot apply ConnectedVerified")
		}

		wdStartsBeforeClear := len(wdHooks.snapshotStarts())
		close(releaseClear)
		select {
		case err := <-driftErrCh:
			if err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for CheckBalancerDrift completion")
		}

		srvDB, err := ss.GetServer(context.Background(), poolID)
		if err != nil || srvDB.ActiveOutboundTag != "auto-pool" {
			t.Fatalf("R16: expected SQLite active_outbound_tag=auto-pool after delayed clear in Verified, got %q err=%v", srvDB.ActiveOutboundTag, err)
		}
		curSt, err := actor.Status(context.Background())
		if err != nil || curSt.GetActiveOutboundTag() != "auto-pool" {
			t.Fatalf("R16: expected status active_outbound_tag=auto-pool, got %+v err=%v", curSt, err)
		}
		wdStarts := wdHooks.snapshotStarts()
		if len(wdStarts) <= wdStartsBeforeClear || wdStarts[len(wdStarts)-1].OutboundTag != "auto-pool" {
			t.Fatalf("R16: expected Watchdog restarted on auto-pool after delayed clear, got %+v", wdStarts)
		}

		// A subsequent settings restart (MTU change) must NOT re-apply the cleared pin lte-de.
		ovCountBeforeRestart := len(routing.snapshotOverrides())
		watchApply.Store(false)
		drainCh := func(ch chan struct{}) {
			for {
				select {
				case <-ch:
				default:
					return
				}
			}
		}
		drainCh(applyVerified)
		watchApply.Store(true)
		mtuNext := orchestrator.DefaultSettings()
		mtuNext.Rules = next.Rules
		mtuNext.Mtu = 1400
		if _, hot, err := actor.SetSettings(context.Background(), mtuNext); err != nil || !hot {
			t.Fatalf("SetSettings MTU restart: hot=%v err=%v", hot, err)
		}
		select {
		case <-applyVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for MTU restart ConnectedVerified")
		}
		ovs := routing.snapshotOverrides()
		for i := ovCountBeforeRestart; i < len(ovs); i++ {
			if ovs[i].Target == "lte-de" {
				t.Fatalf("R16: subsequent settings restart re-applied cleared pin lte-de: %+v", ovs[ovCountBeforeRestart:])
			}
		}
		afterRestart, _ := actor.Status(context.Background())
		if afterRestart.GetActiveOutboundTag() != "auto-pool" {
			t.Fatalf("R16: expected auto-pool after subsequent settings restart, got %q", afterRestart.GetActiveOutboundTag())
		}
	})
}

// R30: When the actor is blocked until both Verify's cmdCh callback and phase2C timer are ready,
// an expired Passed=true result from Verify must be converted to timeout rather than verifying the tunnel.
func TestR30_BlockedActorSimultaneousCmdChAndPhase2CRejectsExpiredPass(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 1
	timers.Phase2VerifyTimeout = 25 * time.Millisecond

	verifyEntered := make(chan struct{})
	verifyReturned := make(chan struct{})
	var verifiedAfterNetSwap atomic.Bool

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(ctx context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if !p.IsAfterNetSwap {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			}
			close(verifyEntered)
			<-ctx.Done()
			time.Sleep(5 * time.Millisecond)
			defer close(verifyReturned)
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
			verifiedAfterNetSwap.Store(true)
		}
	})
	defer unsub()

	cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	select {
	case <-verifyEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Verify after NetChanged")
	}

	actorEntered := make(chan struct{})
	actorGate := make(chan struct{})
	blockDone := make(chan error, 1)
	go func() {
		blockDone <- actor.BlockActorForTest(context.Background(), actorEntered, actorGate)
	}()
	select {
	case <-actorEntered:
	case <-time.After(2 * time.Second):
		close(actorGate)
		t.Fatal("timed out waiting for actor loop to block")
	}

	select {
	case <-verifyReturned:
	case <-time.After(2 * time.Second):
		close(actorGate)
		t.Fatal("timed out waiting for expired Verify to post callback")
	}
	// Ensure phase2C timer has also fired while Verify's cmdCh callback is queued.
	time.Sleep(35 * time.Millisecond)
	close(actorGate)
	if bErr := <-blockDone; bErr != nil {
		t.Fatalf("BlockActorForTest: %v", bErr)
	}

	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT {
		t.Fatalf("R30: expected NODE_TIMEOUT Fault, got %+v", faultSt)
	}
	if verifiedAfterNetSwap.Load() {
		t.Fatal("R30: expired Verify Passed=true was accepted despite simultaneous cmdCh/phase2C readiness")
	}
}

type blockingTestXrayCallAdapter struct {
	libxray.Adapter
	mu        sync.Mutex
	calls     int
	blockCall int
	startedCh chan struct{}
	releaseCh chan struct{}
	once      sync.Once
}

func (a *blockingTestXrayCallAdapter) TestXray(ctx context.Context, configJSON string) error {
	a.mu.Lock()
	a.calls++
	n := a.calls
	a.mu.Unlock()
	if n == a.blockCall && a.startedCh != nil {
		a.once.Do(func() { close(a.startedCh) })
		<-ctx.Done()
		<-a.releaseCh
		return ctx.Err()
	}
	return a.Adapter.TestXray(ctx, configJSON)
}

// R43: Interrupting restartCoreForNodeSwitch on pool A after SelectServer(singleB, false)
// must restart A (the operation owner) with A's pool tag and never write A's pool tag into B.
func TestR43_NetChangedDuringNodeSwitchAfterSelectServerUsesOwnerNotSingleB(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	baseFake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, baseFake, testPoolConfig, testVlessConfigB)
	poolA, singleB := ids[0], ids[1]

	bBefore, err := ss.GetServer(context.Background(), singleB)
	if err != nil {
		t.Fatalf("GetServer B: %v", err)
	}
	wantBTag := bBefore.ActiveOutboundTag

	adapter := &blockingTestXrayCallAdapter{
		Adapter:   baseFake,
		blockCall: 2,
		startedCh: make(chan struct{}),
		releaseCh: make(chan struct{}),
	}
	routing := &fakeRoutingClient{}
	wdHooks := &recordingWatchdogHooks{}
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
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() {
		select {
		case <-adapter.releaseCh:
		default:
			close(adapter.releaseCh)
		}
		_ = actor.Close()
	}()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolA}); err != nil {
		t.Fatalf("Connect pool A: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{
		EntryId:           singleB,
		ReconnectIfActive: false,
	}); err != nil {
		t.Fatalf("SelectServer(B, false): %v", err)
	}

	routing.mu.Lock()
	routing.overrideErr = errors.New("force restartCoreForNodeSwitch")
	routing.mu.Unlock()

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolA,
		OutboundTag: "wifi-de",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("SignalDegraded: %v", err)
	}

	select {
	case <-adapter.startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for restartCoreForNodeSwitch TestXray")
	}

	netDone := make(chan error, 1)
	go func() {
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
	}()

	close(adapter.releaseCh)
	if err := <-netDone; err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	aDB, _ := ss.GetServer(context.Background(), poolA)
	bDB, _ := ss.GetServer(context.Background(), singleB)
	if aDB.ActiveOutboundTag != "auto-pool" {
		t.Fatalf("R43: expected pool A tag auto-pool, got %q", aDB.ActiveOutboundTag)
	}
	if bDB.ActiveOutboundTag != wantBTag {
		t.Fatalf("R43: single B SQLite tag was corrupted to %q (want %q)", bDB.ActiveOutboundTag, wantBTag)
	}
	starts := wdHooks.snapshotStarts()
	if len(starts) == 0 {
		t.Fatal("expected watchdog start after NetChanged")
	}
	lastWD := starts[len(starts)-1]
	if lastWD.EntryID != poolA || lastWD.OutboundTag != "auto-pool" {
		t.Fatalf("R43: expected watchdog monitoring pool A / auto-pool, got entry=%q outbound=%q", lastWD.EntryID, lastWD.OutboundTag)
	}
}

// R46: Even when PingBatch ignores context cancellation and returns err == nil,
// both probeAndSelectBestCandidate (Connect Probing) and PingServers must check cancellation
// after PingBatch returns before writing SQLite latency or emitting non-cancelled Finished.
func TestR46_BlockedSingleBatchPingIgnoresCancelDoesNotPersistOrEmitFinished(t *testing.T) {
	t.Run("connect_probing_interrupted_by_NetChanged", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)

		var calls atomic.Int32
		ping1Entered := make(chan struct{})
		ping1Release := make(chan struct{})
		ping1Returned := make(chan struct{})
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			n := calls.Add(1)
			out := make([]libxray.PingResult, len(req.Configs))
			if n == 1 {
				close(ping1Entered)
				<-ping1Release
				defer close(ping1Returned)
				for i := range out {
					out[i] = libxray.PingResult{Success: true, DelayMs: 42, Code: 204}
				}
				return out, nil
			}
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 99, Code: 204}
			}
			return out, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-ping1Release:
			default:
				close(ping1Release)
			}
			_ = actor.Close()
		}()

		var staleFinished atomic.Bool
		switchingSeen := make(chan struct{}, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingSeen <- struct{}{}:
				default:
				}
			}
			if pp := ev.GetPingProgress(); pp != nil && strings.HasPrefix(pp.GetOperationId(), "connect-probe-") && pp.GetFinished() && !pp.GetCancelled() {
				staleFinished.Store(true)
			}
		})
		defer unsub()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		<-ping1Entered

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingSeen:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Switching before releasing blocked PingBatch")
		}
		close(ping1Release)
		<-ping1Returned
		if err := <-netDone; err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}

		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if staleFinished.Load() {
			t.Fatal("R46: cancelled Connect Probing emitted non-cancelled Finished=true after PingBatch")
		}
		for _, id := range ids {
			srv, _ := ss.GetServer(context.Background(), id)
			if srv.LatencyMs == 42 {
				t.Fatalf("R46: cancelled Connect Probing wrote stale latency 42ms to SQLite for %s", id)
			}
		}
	})

	t.Run("ping_servers_interrupted_by_CancelPing", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

		pingEntered := make(chan struct{})
		pingRelease := make(chan struct{})
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			close(pingEntered)
			<-pingRelease
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 33, Code: 204}
			}
			return out, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-pingRelease:
			default:
				close(pingRelease)
			}
			_ = actor.Close()
		}()

		finishedEv := make(chan *enginev1.PingProgressEvent, 4)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if pp := ev.GetPingProgress(); pp != nil && pp.GetFinished() {
				finishedEv <- pp
			}
		})
		defer unsub()

		resp, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{AllServers: true})
		if err != nil {
			t.Fatalf("PingServers: %v", err)
		}
		<-pingEntered

		ok, err := actor.CancelPing(context.Background(), resp.GetOperationId())
		if err != nil || !ok {
			t.Fatalf("CancelPing: ok=%v err=%v", ok, err)
		}
		close(pingRelease)

		select {
		case pp := <-finishedEv:
			if !pp.GetCancelled() {
				t.Fatalf("R46: expected Cancelled=true PingProgressEvent, got %+v", pp)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for cancelled PingProgressEvent")
		}
		srv, _ := ss.GetServer(context.Background(), ids[0])
		if srv.LatencyMs == 33 {
			t.Fatal("R46: cancelled PingServers persisted latency 33ms to SQLite despite CancelPing")
		}
	})
}

type recordingWatchdogAdapter struct {
	inner  *orchestrator.WatchdogAdapter
	mu     sync.Mutex
	starts []orchestrator.WatchdogStartParams
}

func (r *recordingWatchdogAdapter) OnTunnelStarted(ctx context.Context, params orchestrator.WatchdogStartParams) error {
	r.mu.Lock()
	r.starts = append(r.starts, params)
	r.mu.Unlock()
	return r.inner.OnTunnelStarted(ctx, params)
}

func (r *recordingWatchdogAdapter) OnTunnelStopped() {
	r.inner.OnTunnelStopped()
}

func (r *recordingWatchdogAdapter) OnNetChanged(softStart time.Duration) {
	r.inner.OnNetChanged(softStart)
}

func (r *recordingWatchdogAdapter) snapshotStarts() []orchestrator.WatchdogStartParams {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]orchestrator.WatchdogStartParams(nil), r.starts...)
}

// R47: NetChanged interrupting Connect(B) in Probing or Starting must persist B for app restart,
// unless a subsequent SelectServer(C, false) changed the user's selected entry.
func TestR47_NetChangedDuringConnectPersistsSelectionForRestartAndRespectsSelectServer(t *testing.T) {
	t.Run("interrupted_in_Probing_persists_B_for_restart", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		pingEntered := make(chan struct{})
		pingRelease := make(chan struct{})
		var pingOnce sync.Once
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			pingOnce.Do(func() {
				close(pingEntered)
				<-pingRelease
			})
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		actor1, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor 1: %v", err)
		}
		defer func() {
			select {
			case <-pingRelease:
			default:
				close(pingRelease)
			}
			_ = actor1.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor1.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor1.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		if _, err := actor1.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-pingEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for PingBatch entry")
		}

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor1.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching before releasing PingBatch")
		}
		close(pingRelease)
		select {
		case err := <-netDone:
			if err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportNetChanged")
		}
		ver := waitForState(t, actor1, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if ver.GetActiveEntryId() != entryB {
			t.Fatalf("R47: expected active_entry_id=%s, got %s", entryB, ver.GetActiveEntryId())
		}
		_ = actor1.Close()

		actor2, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(libxray.NewFakeAdapter()),
		)
		if err != nil {
			t.Fatalf("NewActor 2: %v", err)
		}
		defer func() { _ = actor2.Close() }()
		st2, _ := actor2.Status(context.Background())
		if st2.GetActiveEntryId() != entryB {
			t.Fatalf("R47: expected restored active_entry_id=%s after restart, got %s", entryB, st2.GetActiveEntryId())
		}
	})

	t.Run("interrupted_in_Starting_persists_B_for_restart", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
			IfName:          "Wi-Fi",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			HasConnectivity: true,
		}}
		obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
		_, fp, err := obs.Current(context.Background())
		if err != nil {
			t.Fatalf("Current: %v", err)
		}
		if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
			EntryID:        entryB,
			NetFingerprint: fp.FingerprintID,
			LatencyMs:      10,
			VerifiedAtUnix: time.Now().Unix(),
		}); err != nil {
			t.Fatalf("UpsertLastGoodCache: %v", err)
		}

		adapter := &blockingTestXrayCallAdapter{
			Adapter:   baseFake,
			blockCall: 1,
			startedCh: make(chan struct{}),
			releaseCh: make(chan struct{}),
		}
		actor1, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithNetwatch(obs),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor 1: %v", err)
		}
		defer func() {
			select {
			case <-adapter.releaseCh:
			default:
				close(adapter.releaseCh)
			}
			_ = actor1.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor1.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor1.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		connectDone := make(chan error, 1)
		go func() {
			_, cErr := actor1.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB})
			connectDone <- cErr
		}()
		select {
		case <-adapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for TestXray entry")
		}

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor1.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching before releasing TestXray")
		}
		close(adapter.releaseCh)
		select {
		case <-connectDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Connect completion")
		}
		select {
		case err := <-netDone:
			if err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportNetChanged")
		}
		ver := waitForState(t, actor1, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if ver.GetActiveEntryId() != entryB {
			t.Fatalf("R47: expected active_entry_id=%s, got %s", entryB, ver.GetActiveEntryId())
		}
		_ = actor1.Close()

		actor2, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(libxray.NewFakeAdapter()),
		)
		if err != nil {
			t.Fatalf("NewActor 2: %v", err)
		}
		defer func() { _ = actor2.Close() }()
		st2, _ := actor2.Status(context.Background())
		if st2.GetActiveEntryId() != entryB {
			t.Fatalf("R47: expected restored active_entry_id=%s after restart, got %s", entryB, st2.GetActiveEntryId())
		}
	})

	t.Run("interrupted_in_Probing_with_SelectServer_C_preserves_C", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB, testPoolConfig)
		entryB, entryC := ids[1], ids[2]

		ping1Entered := make(chan struct{})
		ping1Release := make(chan struct{})
		ping2Entered := make(chan struct{})
		ping2Release := make(chan struct{})
		var pingCalls atomic.Int32
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			n := pingCalls.Add(1)
			if n == 1 {
				close(ping1Entered)
				<-ping1Release
			} else if n == 2 {
				close(ping2Entered)
				<-ping2Release
			}
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		wd := watchdog.New(watchdog.Config{
			Clock:        watchdog.NewSyntheticClock(time.Time{}),
			PollInterval: time.Hour,
		})
		defer func() { _ = wd.Close() }()
		wdRec := &recordingWatchdogAdapter{inner: orchestrator.NewWatchdogAdapter(wd)}

		actor1, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithWatchdog(wd),
			orchestrator.WithWatchdogHooks(wdRec),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor 1: %v", err)
		}
		defer func() {
			select {
			case <-ping1Release:
			default:
				close(ping1Release)
			}
			select {
			case <-ping2Release:
			default:
				close(ping2Release)
			}
			_ = actor1.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor1.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor1.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-ping1Entered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for first PingBatch entry")
		}

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor1.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching before releasing PingBatch 1")
		}
		close(ping1Release)
		select {
		case <-ping2Entered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for second PingBatch entry")
		}

		if _, err := actor1.SelectServer(context.Background(), &enginev1.SelectServerRequest{
			EntryId:           entryC,
			ReconnectIfActive: false,
		}); err != nil {
			t.Fatalf("SelectServer(C): %v", err)
		}
		close(ping2Release)
		select {
		case err := <-netDone:
			if err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportNetChanged")
		}
		ver := waitForState(t, actor1, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if ver.GetActiveEntryId() != entryC {
			t.Fatalf("R47: expected active_entry_id=%s after SelectServer(C), got %s", entryC, ver.GetActiveEntryId())
		}
		if ver.GetActiveOutboundTag() != "proxy-fi" {
			t.Fatalf("R47: expected active_outbound_tag=proxy-fi for running core B, got %q", ver.GetActiveOutboundTag())
		}
		if wd.ActiveSessionID() == 0 {
			t.Fatal("R47: expected real Watchdog session to remain active")
		}
		wdStarts := wdRec.snapshotStarts()
		if len(wdStarts) == 0 {
			t.Fatal("R47: expected Watchdog OnTunnelStarted call")
		}
		lastWD := wdStarts[len(wdStarts)-1]
		if lastWD.EntryID != entryB || lastWD.OutboundTag != "proxy-fi" || lastWD.Ports.ProbePort <= 0 {
			t.Fatalf("R47: unexpected Watchdog start params: got %+v (want EntryID=%s OutboundTag=proxy-fi ProbePort>0)", lastWD, entryB)
		}
		_ = actor1.Close()

		actor2, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(libxray.NewFakeAdapter()),
		)
		if err != nil {
			t.Fatalf("NewActor 2: %v", err)
		}
		defer func() { _ = actor2.Close() }()
		st2, _ := actor2.Status(context.Background())
		if st2.GetActiveEntryId() != entryC {
			t.Fatalf("R47: expected restored active_entry_id=%s after restart, got %s", entryC, st2.GetActiveEntryId())
		}
	})
}

// R51: For an active HYBRID session when settings.DefaultMode is VPN, changing only Rules
// must pass HYBRID (not VPN) to launchApplyRulesWorker and AddRule fallback restart.
func TestR51_HybridSessionWithDefaultModeVPNKeepsHybridOnRulesApplyAddRuleFailure(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

	routing := &fakeRoutingClient{}
	zapret := &zapretPatchRecordingHooks{}
	timers := orchestrator.DefaultTimers()
	timers.ApplyingRollbackTimeout = 2 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithZapretHooks(zapret),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	initSettings := orchestrator.DefaultSettings()
	initSettings.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	if _, _, err := actor.SetSettings(context.Background(), initSettings); err != nil {
		t.Fatalf("SetSettings(DefaultMode=VPN): %v", err)
	}

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		EntryId: ids[0],
	}); err != nil {
		t.Fatalf("Connect(HYBRID): %v", err)
	}
	st1 := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if st1.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		t.Fatalf("expected HYBRID mode after Connect, got %v", st1.GetMode())
	}

	routing.mu.Lock()
	routing.addRuleErr = errors.New("AddRule rejected")
	routing.mu.Unlock()

	rulesOnly := orchestrator.DefaultSettings()
	rulesOnly.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	rulesOnly.Rules = &enginev1.RulesConfig{
		DomainRules: []*enginev1.DomainRule{{Pattern: "example.com", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
	}
	if _, hot, err := actor.SetSettings(context.Background(), rulesOnly); err != nil || !hot {
		t.Fatalf("SetSettings(rules only): hot=%v err=%v", hot, err)
	}

	st2 := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if st2.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		t.Fatalf("R51: expected session to stay HYBRID after AddRule fallback restart, got %v", st2.GetMode())
	}
	zapret.mu.Lock()
	modes := append([]enginev1.ConnectionMode(nil), zapret.modes...)
	zapret.mu.Unlock()
	if len(modes) < 2 || modes[len(modes)-1] != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		t.Fatalf("R51: expected Zapret restarted in HYBRID mode, modes=%v", modes)
	}
}

type stopFailTestRunner struct {
	orchestrator.CoreRunner
	startCalls atomic.Int32
	mu         sync.Mutex
	stopErr    error
}

func (r *stopFailTestRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	if err := r.CoreRunner.Start(ctx, cfg); err != nil {
		return err
	}
	r.startCalls.Add(1)
	return nil
}

func (r *stopFailTestRunner) Stop(ctx context.Context) error {
	r.mu.Lock()
	err := r.stopErr
	r.mu.Unlock()
	if err != nil {
		return err
	}
	return r.CoreRunner.Stop(ctx)
}

// R52: ReportOsSuspend during Disconnect (in Stopping async SQLite retry or after a Stop error)
// must preserve disconnectPending so subsequent resume NetChanged completes disconnect instead of restarting core.
func TestR52_DisconnectPendingAcrossSuspendAndResumeDoesNotRestartCore(t *testing.T) {
	t.Run("during_async_sqlite_retry", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		runner := &stopFailTestRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

		if _, err := st.DB().Exec(`
			CREATE TABLE r52_flag (fail INTEGER NOT NULL);
			INSERT INTO r52_flag (fail) VALUES (1);
			CREATE TRIGGER r52_fail_reset
			BEFORE UPDATE OF active_outbound_tag ON servers
			WHEN NEW.active_outbound_tag = 'auto-pool' AND (SELECT fail FROM r52_flag) = 1
			BEGIN
				SELECT RAISE(FAIL, 'transient sqlite error during disconnect');
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		discErrCh := make(chan error, 1)
		go func() {
			_, dErr := actor.Disconnect(context.Background())
			discErrCh <- dErr
		}()
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_STOPPING, 2*time.Second)

		startsBefore := runner.startCalls.Load()
		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		select {
		case dErr := <-discErrCh:
			if !errors.Is(dErr, context.Canceled) {
				t.Fatalf("expected Disconnect canceled on suspend, got %v", dErr)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Disconnect retry to exit after suspend")
		}

		if _, err := st.DB().Exec(`UPDATE r52_flag SET fail = 0`); err != nil {
			t.Fatalf("clear trigger: %v", err)
		}

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged on resume: %v", err)
		}

		idleSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
		if idleSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R52: expected Idle after resume, got %+v", idleSt)
		}
		if runner.startCalls.Load() != startsBefore {
			t.Fatalf("R52: core restarted on resume despite pending disconnect (before=%d after=%d)", startsBefore, runner.startCalls.Load())
		}
	})

	t.Run("after_stop_error", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		runner := &stopFailTestRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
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

		runner.mu.Lock()
		runner.stopErr = errors.New("stop failed")
		runner.mu.Unlock()

		if _, err := actor.Disconnect(context.Background()); err == nil {
			t.Fatal("expected Disconnect to fail when Stop fails")
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_STOPPING, 2*time.Second)

		startsBefore := runner.startCalls.Load()
		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		runner.mu.Lock()
		runner.stopErr = nil
		runner.mu.Unlock()

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged on resume: %v", err)
		}

		idleSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
		if idleSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R52: expected Idle after resume following Stop error, got %+v", idleSt)
		}
		if runner.startCalls.Load() != startsBefore {
			t.Fatalf("R52: core restarted on resume after Stop error (before=%d after=%d)", startsBefore, runner.startCalls.Load())
		}
	})
}

// R56: persistStartedSelection errors (saveSessionState / markLastUsedServer) must be retried with
// bounded attempts and generation checks; persistent session_state errors must Fault instead of verifying.
func TestR56_PersistStartedSelectionRetryAndFaultOnSessionStateFailure(t *testing.T) {
	t.Run("transient_session_state_error_retries_and_persists_B", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		pingEntered := make(chan struct{})
		pingRelease := make(chan struct{})
		var pingOnce sync.Once
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			pingOnce.Do(func() {
				close(pingEntered)
				<-pingRelease
			})
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 3

		actor1, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor 1: %v", err)
		}
		defer func() {
			select {
			case <-pingRelease:
			default:
				close(pingRelease)
			}
			_ = actor1.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor1.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor1.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		if _, err := actor1.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-pingEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for PingBatch entry")
		}

		// Fail saveSessionState for entryB twice (while UPDATE servers.active_outbound_tag succeeds).
		if _, err := st.DB().Exec(`
			CREATE TABLE r56_attempts (cnt INTEGER NOT NULL, target_id TEXT NOT NULL);
			INSERT INTO r56_attempts (cnt, target_id) VALUES (0, ?);
			CREATE TRIGGER r56_fail_session_twice
			BEFORE UPDATE OF active_entry_id ON session_state
			WHEN NEW.active_entry_id = (SELECT target_id FROM r56_attempts)
			BEGIN
				UPDATE r56_attempts SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM r56_attempts) <= 2 THEN RAISE(FAIL, 'transient session_state error')
				END;
			END;`, entryB); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor1.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching")
		}
		close(pingRelease)

		select {
		case err := <-netDone:
			if err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportNetChanged")
		}

		ver := waitForState(t, actor1, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if ver.GetActiveEntryId() != entryB {
			t.Fatalf("R56: expected active_entry_id=%s, got %s", entryB, ver.GetActiveEntryId())
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM r56_attempts`).Scan(&attempts); err != nil || attempts != 3 {
			t.Fatalf("R56: expected 3 session_state write attempts (2 failures + 1 retry success), got %d err=%v", attempts, err)
		}
		_ = actor1.Close()

		actor2, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(libxray.NewFakeAdapter()),
		)
		if err != nil {
			t.Fatalf("NewActor 2: %v", err)
		}
		defer func() { _ = actor2.Close() }()
		st2, _ := actor2.Status(context.Background())
		if st2.GetActiveEntryId() != entryB {
			t.Fatalf("R56: expected restored active_entry_id=%s after restart, got %s", entryB, st2.GetActiveEntryId())
		}
	})

	t.Run("persistent_session_state_error_transitions_to_Fault", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		pingEntered := make(chan struct{})
		pingRelease := make(chan struct{})
		var pingOnce sync.Once
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			pingOnce.Do(func() {
				close(pingEntered)
				<-pingRelease
			})
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-pingRelease:
			default:
				close(pingRelease)
			}
			_ = actor.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-pingEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for PingBatch entry")
		}

		// Fail saveSessionState persistently for entryB while UPDATE servers.active_outbound_tag succeeds.
		if _, err := st.DB().Exec(`
			CREATE TABLE r56_perm_attempts (cnt INTEGER NOT NULL, target_id TEXT NOT NULL);
			INSERT INTO r56_perm_attempts (cnt, target_id) VALUES (0, ?);
			CREATE TRIGGER r56_fail_session_always
			BEFORE UPDATE OF active_entry_id ON session_state
			WHEN NEW.active_entry_id = (SELECT target_id FROM r56_perm_attempts)
			BEGIN
				UPDATE r56_perm_attempts SET cnt = cnt + 1;
				SELECT RAISE(FAIL, 'persistent session_state error');
			END;`, entryB); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		netDone := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			netDone <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching")
		}
		close(pingRelease)

		select {
		case err := <-netDone:
			if err == nil {
				t.Fatal("R56: expected ReportNetChanged error on persistent session_state write failure")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportNetChanged failure")
		}

		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R56: expected StateFault, got %+v", faultSt)
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM r56_perm_attempts`).Scan(&attempts); err != nil || attempts != 3 {
			// Initial attempt in callActor + 2 retries in persistStartedSelectionForGen (limit=2).
			t.Fatalf("R56: expected 3 session_state write attempts (1 initial + 2 retries), got %d err=%v", attempts, err)
		}
	})

	t.Run("stale_generation_during_session_state_retry_exits_cleanly", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		pingEntered := make(chan struct{})
		pingRelease := make(chan struct{})
		var pingOnce sync.Once
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			pingOnce.Do(func() {
				close(pingEntered)
				<-pingRelease
			})
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range out {
				out[i] = libxray.PingResult{Success: true, DelayMs: 15, Code: 204}
			}
			return out, nil
		}

		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 3

		var watchSaveAttempt atomic.Bool
		saveAttemptedCh := make(chan struct{}, 1)
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(func() time.Time {
				if watchSaveAttempt.Load() {
					select {
					case saveAttemptedCh <- struct{}{}:
					default:
					}
				}
				return time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
			}),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-pingRelease:
			default:
				close(pingRelease)
			}
			_ = actor.Close()
		}()

		switchingCh := make(chan struct{}, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				select {
				case switchingCh <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB}); err != nil {
			t.Fatalf("Connect(B): %v", err)
		}
		select {
		case <-pingEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for PingBatch entry")
		}

		if _, err := st.DB().Exec(`
			CREATE TABLE r56_gen_attempts (cnt INTEGER NOT NULL, target_id TEXT NOT NULL);
			INSERT INTO r56_gen_attempts (cnt, target_id) VALUES (0, ?);
			CREATE TRIGGER r56_fail_session_gen
			BEFORE UPDATE OF active_entry_id ON session_state
			WHEN NEW.active_entry_id = (SELECT target_id FROM r56_gen_attempts)
			BEGIN
				UPDATE r56_gen_attempts SET cnt = cnt + 1;
				SELECT RAISE(FAIL, 'blocked session_state');
			END;`, entryB); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		net1Done := make(chan error, 1)
		go func() {
			cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
			net1Done <- actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP})
		}()
		select {
		case <-switchingCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateSwitching")
		}
		watchSaveAttempt.Store(true)
		close(pingRelease)

		select {
		case <-saveAttemptedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for persistStartedSelection attempt")
		}

		// Bump generation while persistStartedSelectionForGen is retrying.
		if _, err := actor.Disconnect(context.Background()); err != nil {
			t.Fatalf("Disconnect: %v", err)
		}
		select {
		case err := <-net1Done:
			if err != nil {
				t.Fatalf("R56: stale generation retry must exit cleanly with nil, got %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for stale ReportNetChanged exit")
		}
		idleSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
		if idleSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R56: expected Idle after Disconnect during retry, got %+v", idleSt)
		}
	})
}

// R16: When in StateApplying and AddRule fails in the same generation, a late clear from the old process
// (arriving between Stop/Start while runnerMu may be held, or after the new pinned process starts)
// must not reset SQLite or Watchdog for the new pin.
func TestR16_LateClearAfterAddRuleFailureSameGenDoesNotResetNewPin(t *testing.T) {
	runCase := func(t *testing.T, finishClearBetweenStopAndStart bool) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}

		clearEntered := make(chan struct{})
		releaseClear := make(chan struct{})
		var clearOnce sync.Once
		baseRouting := &fakeRoutingClient{
			addRuleErr: errors.New("addrule rejected"),
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "" {
					clearOnce.Do(func() { close(clearEntered) })
					<-releaseClear
				}
				return nil
			},
		}
		routing := &blockingAddRuleRouting{
			fakeRoutingClient: baseRouting,
			addEntered:        make(chan struct{}),
			releaseAddRule:    make(chan struct{}),
		}

		var runner orchestrator.CoreRunner
		var blkRunner *blockingStartRunner
		if finishClearBetweenStopAndStart {
			blkRunner = &blockingStartRunner{
				CoreRunner:  orchestrator.NewInProcRunner(fake),
				blockOnCall: 2,
				startedCh:   make(chan struct{}),
				releaseCh:   make(chan struct{}),
			}
			runner = blkRunner
		} else {
			runner = orchestrator.NewInProcRunner(fake)
		}

		wdHooks := &recordingWatchdogHooks{}
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.ApplyingRollbackTimeout = 5 * time.Second
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithWatchdogHooks(wdHooks),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-releaseClear:
			default:
				close(releaseClear)
			}
			select {
			case <-routing.releaseAddRule:
			default:
				close(routing.releaseAddRule)
			}
			if blkRunner != nil {
				select {
				case <-blkRunner.releaseCh:
				default:
					close(blkRunner.releaseCh)
				}
			}
			_ = actor.Close()
		}()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		lteVerified := make(chan struct{}, 1)
		applyVerified := make(chan struct{}, 1)
		var watchApply atomic.Bool
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
				if sc.GetStatus().GetActiveOutboundTag() == "lte-de" && !watchApply.Load() {
					select {
					case lteVerified <- struct{}{}:
					default:
					}
				}
				if watchApply.Load() {
					select {
					case applyVerified <- struct{}{}:
					default:
					}
				}
			}
		})
		defer unsub()

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "wifi-de",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("SignalDegraded: %v", err)
		}
		select {
		case <-lteVerified:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for switch to lte-de")
		}

		// Enter StateApplying (gen = G+1) and block AddRule.
		nowMu.Lock()
		curNow = curNow.Add(30 * time.Second)
		nowMu.Unlock()
		watchApply.Store(true)
		next := orchestrator.DefaultSettings()
		next.Rules = &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{{Pattern: "example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}},
		}
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}
		select {
		case <-routing.addEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for AddRule entry")
		}

		// Start CheckBalancerDrift in the SAME gen while StateApplying is waiting on AddRule.
		driftErrCh := make(chan error, 1)
		go func() {
			driftErrCh <- actor.CheckBalancerDrift(context.Background())
		}()
		select {
		case <-clearEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for drift clear RPC entry")
		}

		// Reject AddRule -> fallback stops old launchID=1 and launches new core in the SAME gen.
		close(routing.releaseAddRule)

		if finishClearBetweenStopAndStart {
			select {
			case <-blkRunner.startedCh:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for replacement Start to hold runnerMu")
			}
			// Late clear finishes while Start of launchID=2 is blocked between Stop and Start.
			close(releaseClear)
			select {
			case err := <-driftErrCh:
				if err != nil {
					t.Fatalf("CheckBalancerDrift: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("R16: late CheckBalancerDrift hung or deadlocked on runnerMu between Stop/Start")
			}
			close(blkRunner.releaseCh)
			select {
			case <-applyVerified:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for replacement ConnectedVerified")
			}
		} else {
			select {
			case <-applyVerified:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for replacement ConnectedVerified")
			}
			wdStartsBeforeClear := len(wdHooks.snapshotStarts())
			close(releaseClear)
			select {
			case err := <-driftErrCh:
				if err != nil {
					t.Fatalf("CheckBalancerDrift: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for late CheckBalancerDrift")
			}
			wdStartsAfterClear := wdHooks.snapshotStarts()
			if len(wdStartsAfterClear) != wdStartsBeforeClear {
				t.Fatalf("R16: late clear restarted Watchdog on new process: %+v", wdStartsAfterClear)
			}
		}

		curSt, err := actor.Status(context.Background())
		if err != nil || curSt.GetActiveOutboundTag() != "lte-de" {
			t.Fatalf("R16: expected active_outbound_tag=lte-de preserved, got %+v err=%v", curSt, err)
		}
		srvDB, err := ss.GetServer(context.Background(), poolID)
		if err != nil || srvDB.ActiveOutboundTag != "lte-de" {
			t.Fatalf("R16: expected SQLite active_outbound_tag=lte-de preserved, got %q err=%v", srvDB.ActiveOutboundTag, err)
		}
		wdStarts := wdHooks.snapshotStarts()
		if len(wdStarts) == 0 || wdStarts[len(wdStarts)-1].OutboundTag != "lte-de" {
			t.Fatalf("R16: expected latest Watchdog session on lte-de, got %+v", wdStarts)
		}
	}

	t.Run("between_stop_and_start", func(t *testing.T) {
		runCase(t, true)
	})
	t.Run("after_new_process_started", func(t *testing.T) {
		runCase(t, false)
	})
}

// R56: In StateStarting, NetChanged with successful servers.active_outbound_tag UPDATE
// and failure only on session_state must still run async retry via hasAsyncWork().
func TestR56_StateStartingNetChangedSessionStateOnlyFailure(t *testing.T) {
	setupStarting := func(t *testing.T) (*store.Store, *store.SubscriptionStore, *orchestrator.Actor, *blockingTestXrayAdapter, string, netwatch.Fingerprint) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA, testVlessConfigB)
		entryA, entryB := ids[0], ids[1]

		probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
			IfName:          "Wi-Fi",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			HasConnectivity: true,
		}}
		obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
		_, wifiFP, err := obs.Current(context.Background())
		if err != nil {
			t.Fatalf("Current netwatch: %v", err)
		}
		if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
			EntryID:        entryB,
			NetFingerprint: wifiFP.FingerprintID,
			LatencyMs:      15,
			VerifiedAtUnix: time.Now().Unix(),
		}); err != nil {
			t.Fatalf("UpsertLastGoodCache: %v", err)
		}

		adapter := &blockingTestXrayAdapter{
			Adapter:     baseFake,
			blockOnCall: 1,
			startedCh:   make(chan struct{}),
			cancelledCh: make(chan struct{}),
		}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 2
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithNetwatch(obs),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		if _, err := actor.SelectServer(context.Background(), &enginev1.SelectServerRequest{EntryId: entryA}); err != nil {
			t.Fatalf("SelectServer(A): %v", err)
		}
		return st, ss, actor, adapter, entryB, netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
	}

	t.Run("transient_session_state_failure_retries_and_persists", func(t *testing.T) {
		st, _, actor1, adapter, entryB, cellFP := setupStarting(t)
		defer func() { _ = actor1.Close() }()

		connectErrCh := make(chan error, 1)
		go func() {
			_, cErr := actor1.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB})
			connectErrCh <- cErr
		}()
		select {
		case <-adapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateStarting TestXray")
		}

		if _, err := st.DB().Exec(`
			CREATE TABLE r56_start_attempts (cnt INTEGER NOT NULL, target_id TEXT NOT NULL);
			INSERT INTO r56_start_attempts (cnt, target_id) VALUES (0, ?);
			CREATE TRIGGER r56_start_fail_session_once
			BEFORE UPDATE OF active_entry_id ON session_state
			WHEN NEW.active_entry_id = (SELECT target_id FROM r56_start_attempts)
			BEGIN
				UPDATE r56_start_attempts SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM r56_start_attempts) = 1 THEN RAISE(FAIL, 'transient session_state error')
				END;
			END;`, entryB); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		if err := actor1.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		select {
		case cErr := <-connectErrCh:
			if cErr != nil {
				t.Fatalf("Connect: %v", cErr)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for pending Connect")
		}

		ver := waitForState(t, actor1, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if ver.GetActiveEntryId() != entryB {
			t.Fatalf("R56: expected active_entry_id=%s, got %s", entryB, ver.GetActiveEntryId())
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM r56_start_attempts`).Scan(&attempts); err != nil || attempts != 2 {
			t.Fatalf("R56: expected 2 session_state attempts (1 failure + 1 retry), got %d err=%v", attempts, err)
		}
		_ = actor1.Close()

		actor2, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithLibXray(libxray.NewFakeAdapter()),
		)
		if err != nil {
			t.Fatalf("NewActor 2: %v", err)
		}
		defer func() { _ = actor2.Close() }()
		st2, _ := actor2.Status(context.Background())
		if st2.GetActiveEntryId() != entryB {
			t.Fatalf("R56: expected restored active_entry_id=%s, got %s", entryB, st2.GetActiveEntryId())
		}
	})

	t.Run("persistent_session_state_failure_faults", func(t *testing.T) {
		st, _, actor, adapter, entryB, cellFP := setupStarting(t)
		defer func() { _ = actor.Close() }()

		connectErrCh := make(chan error, 1)
		go func() {
			_, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryB})
			connectErrCh <- cErr
		}()
		select {
		case <-adapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for StateStarting TestXray")
		}

		if _, err := st.DB().Exec(`
			CREATE TABLE r56_start_perm (cnt INTEGER NOT NULL, target_id TEXT NOT NULL);
			INSERT INTO r56_start_perm (cnt, target_id) VALUES (0, ?);
			CREATE TRIGGER r56_start_fail_session_always
			BEFORE UPDATE OF active_entry_id ON session_state
			WHEN NEW.active_entry_id = (SELECT target_id FROM r56_start_perm)
			BEGIN
				UPDATE r56_start_perm SET cnt = cnt + 1;
				SELECT RAISE(FAIL, 'persistent session_state error');
			END;`, entryB); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err == nil {
			t.Fatal("R56: expected ReportNetChanged error on persistent session_state failure in Starting")
		}
		select {
		case cErr := <-connectErrCh:
			if cErr == nil {
				t.Fatal("R56: expected Connect error on persistent session_state failure")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for pending Connect error")
		}
		faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
		if faultSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R56: expected Fault, got %+v", faultSt)
		}
		var attempts int
		if err := st.DB().QueryRow(`SELECT cnt FROM r56_start_perm`).Scan(&attempts); err != nil || attempts != 3 {
			t.Fatalf("R56: expected 3 session_state attempts (1 initial + 2 retries), got %d err=%v", attempts, err)
		}
	})
}

type stopFailZapretHooks struct {
	mu      sync.Mutex
	modes   []enginev1.ConnectionMode
	stops   int
	running bool
	stopErr error
}

func (z *stopFailZapretHooks) StartForMode(_ context.Context, mode enginev1.ConnectionMode, _ *patcher.PatchResult) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.modes = append(z.modes, mode)
	z.running = true
	return nil
}

func (z *stopFailZapretHooks) Stop(_ context.Context) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.stops++
	if z.stopErr != nil {
		return z.stopErr
	}
	z.running = false
	return nil
}

func (z *stopFailZapretHooks) Status(_ context.Context) *enginev1.ZapretStatus {
	z.mu.Lock()
	defer z.mu.Unlock()
	return &enginev1.ZapretStatus{Installed: true, Running: z.running}
}

func (z *stopFailZapretHooks) setStopErr(err error) {
	z.mu.Lock()
	z.stopErr = err
	z.mu.Unlock()
}

func (z *stopFailZapretHooks) startCount() int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return len(z.modes)
}

// R58: Unconfirmed Zapret Stop must be preserved, return error from Disconnect and resume,
// and allow retrying Disconnect to Idle in both ZAPRET and HYBRID modes.
func TestR58_ZapretUnconfirmedStopPreservedAndRetryDisconnect(t *testing.T) {
	t.Run("zapret_retry_disconnect", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		zapret := &stopFailZapretHooks{}
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithZapretHooks(zapret),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET}); err != nil {
			t.Fatalf("Connect(ZAPRET): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		zapret.setStopErr(errors.New("zapret stop failed"))
		if st1, err := actor.Disconnect(context.Background()); err == nil || st1.GetState() != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
			t.Fatalf("R58: expected Stopping + error on Zapret Stop failure, got state=%v err=%v", st1.GetState(), err)
		}
		if !zapret.Status(context.Background()).GetRunning() {
			t.Fatal("expected Zapret still running")
		}
		if st2, err := actor.Disconnect(context.Background()); err == nil || st2.GetState() != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
			t.Fatalf("R58: expected repeated Disconnect to remain Stopping on Stop error, got state=%v err=%v", st2.GetState(), err)
		}

		zapret.setStopErr(nil)
		st3, err := actor.Disconnect(context.Background())
		if err != nil {
			t.Fatalf("R58: retry Disconnect after Stop recovery failed: %v", err)
		}
		if st3.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE || zapret.Status(context.Background()).GetRunning() {
			t.Fatalf("R58: expected Idle and Zapret stopped after retry Disconnect, got %+v running=%v", st3, zapret.Status(context.Background()).GetRunning())
		}
	})

	t.Run("zapret_suspend_resume_then_retry_disconnect", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		zapret := &stopFailZapretHooks{}
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithZapretHooks(zapret),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET}); err != nil {
			t.Fatalf("Connect(ZAPRET): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		zapret.setStopErr(errors.New("zapret stop blocked"))
		if _, err := actor.Disconnect(context.Background()); err == nil {
			t.Fatal("expected Disconnect error")
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_STOPPING, 2*time.Second)

		startsBefore := zapret.startCount()
		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err == nil {
			t.Fatal("R58: expected ReportNetChanged error when Zapret Stop fails on resume")
		}
		curSt, _ := actor.Status(context.Background())
		if curSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
			t.Fatalf("R58: expected Stopping after failed resume Stop, got %+v", curSt)
		}
		if zapret.startCount() != startsBefore {
			t.Fatalf("R58: Zapret restarted on resume despite pending disconnect (before=%d after=%d)", startsBefore, zapret.startCount())
		}

		zapret.setStopErr(nil)
		stFinal, err := actor.Disconnect(context.Background())
		if err != nil || stFinal.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("R58: expected Idle on retry Disconnect after failed resume, got state=%v err=%v", stFinal.GetState(), err)
		}
	})

	t.Run("hybrid_retry_disconnect_and_resume", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		runner := &stopFailTestRunner{CoreRunner: orchestrator.NewInProcRunner(fake)}
		zapret := &stopFailZapretHooks{}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithZapretHooks(zapret),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			EntryId: ids[0],
		}); err != nil {
			t.Fatalf("Connect(HYBRID): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		zapret.setStopErr(errors.New("hybrid zapret stop failed"))
		if st1, err := actor.Disconnect(context.Background()); err == nil || st1.GetState() != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
			t.Fatalf("R58: expected Stopping + error in HYBRID Disconnect, got state=%v err=%v", st1.GetState(), err)
		}
		if runner.IsRunning() {
			t.Fatal("expected Xray runner stopped even though Zapret Stop failed")
		}

		startsBefore := runner.startCalls.Load()
		zapretStartsBefore := zapret.startCount()
		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err == nil {
			t.Fatal("R58: expected ReportNetChanged error when HYBRID Zapret Stop fails on resume")
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_STOPPING, 2*time.Second)
		if runner.startCalls.Load() != startsBefore || zapret.startCount() != zapretStartsBefore {
			t.Fatalf("R58: HYBRID restarted core/zapret on resume despite pending disconnect")
		}

		zapret.setStopErr(nil)
		stFinal, err := actor.Disconnect(context.Background())
		if err != nil || stFinal.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE || zapret.Status(context.Background()).GetRunning() {
			t.Fatalf("R58: expected Idle and Zapret stopped in HYBRID retry Disconnect, got %+v err=%v", stFinal, err)
		}
	})

	t.Run("zapret_suspend_resume_completes_when_stop_recovers", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		zapret := &stopFailZapretHooks{}
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithZapretHooks(zapret),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET}); err != nil {
			t.Fatalf("Connect(ZAPRET): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		zapret.setStopErr(errors.New("zapret stop transient error"))
		if _, err := actor.Disconnect(context.Background()); err == nil {
			t.Fatal("expected Disconnect error")
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_STOPPING, 2*time.Second)

		startsBefore := zapret.startCount()
		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		zapret.setStopErr(nil)
		cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
			t.Fatalf("R58: expected ReportNetChanged resume to finish disconnect, got %v", err)
		}
		idleSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
		if idleSt.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE || zapret.Status(context.Background()).GetRunning() {
			t.Fatalf("R58: expected Idle and Zapret stopped after resume, got %+v", idleSt)
		}
		if zapret.startCount() != startsBefore {
			t.Fatalf("R58: Zapret restarted on resume despite pending disconnect")
		}
	})

	t.Run("fault_and_attention_disconnect_preserve_unconfirmed_zapret_stop", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		zapret := &stopFailZapretHooks{}
		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 1
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithZapretHooks(zapret),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT, Detail: "fail verify"}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		zapret.setStopErr(errors.New("zapret stuck"))
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			EntryId: ids[0],
		}); err != nil {
			t.Fatalf("Connect(HYBRID): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)

		if st1, err := actor.Disconnect(context.Background()); err == nil || st1.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
			t.Fatalf("R58: expected Fault + error on Disconnect with unconfirmed Zapret stop, got state=%v err=%v", st1.GetState(), err)
		}
		zapret.setStopErr(nil)
		st2, err := actor.Disconnect(context.Background())
		if err != nil || st2.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE || zapret.Status(context.Background()).GetRunning() {
			t.Fatalf("R58: expected Idle after Zapret Stop recovered in Fault Disconnect, got %+v err=%v", st2, err)
		}

		// Also verify Attention state in ZAPRET mode preserves unconfirmed Zapret stop.
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET}); err != nil {
			t.Fatalf("Connect(ZAPRET): %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		zapret.setStopErr(errors.New("zapret stuck on attention"))
		if err := actor.ReportAttention(context.Background(), enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, "hwid"); err != nil {
			t.Fatalf("ReportAttention: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_ATTENTION, 2*time.Second)
		if st3, err := actor.Disconnect(context.Background()); err == nil || st3.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
			t.Fatalf("R58: expected Attention + error on Disconnect with unconfirmed Zapret stop, got state=%v err=%v", st3.GetState(), err)
		}
		zapret.setStopErr(nil)
		st4, err := actor.Disconnect(context.Background())
		if err != nil || st4.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE || zapret.Status(context.Background()).GetRunning() {
			t.Fatalf("R58: expected Idle after Zapret Stop recovered in Attention Disconnect, got %+v err=%v", st4, err)
		}
	})
}

// R60: ReportAttention (TR-20) while Start is blocked must resolve pendingConnectResp instead of hanging Connect.
func TestR60_ReportAttentionWithBlockedStartResolvesPendingConnect(t *testing.T) {
	t.Run("blocked_testxray", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, baseFake, testVlessConfigA)
		entryID := ids[0]

		probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
			IfName:          "Wi-Fi",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			HasConnectivity: true,
		}}
		obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
		_, wifiFP, err := obs.Current(context.Background())
		if err != nil {
			t.Fatalf("Current netwatch: %v", err)
		}
		if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
			EntryID:        entryID,
			NetFingerprint: wifiFP.FingerprintID,
			LatencyMs:      15,
			VerifiedAtUnix: time.Now().Unix(),
		}); err != nil {
			t.Fatalf("UpsertLastGoodCache: %v", err)
		}

		adapter := &blockingTestXrayAdapter{
			Adapter:     baseFake,
			blockOnCall: 1,
			startedCh:   make(chan struct{}),
			cancelledCh: make(chan struct{}),
		}
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithNetwatch(obs),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		type connectResult struct {
			status *enginev1.EngineStatus
			err    error
		}
		connCh := make(chan connectResult, 1)
		go func() {
			s, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID})
			connCh <- connectResult{status: s, err: cErr}
		}()

		select {
		case <-adapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for blocked TestXray")
		}

		if err := actor.ReportAttention(context.Background(), enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, "hwid limit reached"); err != nil {
			t.Fatalf("ReportAttention: %v", err)
		}

		select {
		case res := <-connCh:
			if res.err != nil {
				t.Fatalf("R60: expected Connect to resolve without error on Attention, got %v", res.err)
			}
			if res.status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION ||
				res.status.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
				t.Fatalf("R60: expected Attention(HWID_LIMIT), got %+v", res.status)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("R60: pendingConnectResp hung after ReportAttention")
		}
	})

	t.Run("blocked_runner_start", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)
		entryID := ids[0]

		probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
			IfName:          "Wi-Fi",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			HasConnectivity: true,
		}}
		obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
		_, wifiFP, err := obs.Current(context.Background())
		if err != nil {
			t.Fatalf("Current netwatch: %v", err)
		}
		if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
			EntryID:        entryID,
			NetFingerprint: wifiFP.FingerprintID,
			LatencyMs:      15,
			VerifiedAtUnix: time.Now().Unix(),
		}); err != nil {
			t.Fatalf("UpsertLastGoodCache: %v", err)
		}

		runner := &blockingStartRunner{
			CoreRunner:  orchestrator.NewInProcRunner(fake),
			blockOnCall: 1,
			startedCh:   make(chan struct{}),
			releaseCh:   make(chan struct{}),
		}
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithNetwatch(obs),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() {
			select {
			case <-runner.releaseCh:
			default:
				close(runner.releaseCh)
			}
			_ = actor.Close()
		}()

		attnSeen := make(chan struct{}, 1)
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if sc := ev.GetStateChanged(); sc != nil && sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
				select {
				case attnSeen <- struct{}{}:
				default:
				}
			}
		})
		defer unsub()

		type connectResult struct {
			status *enginev1.EngineStatus
			err    error
		}
		connCh := make(chan connectResult, 1)
		go func() {
			s, cErr := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryID})
			connCh <- connectResult{status: s, err: cErr}
		}()

		select {
		case <-runner.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for blocked runner.Start")
		}

		attnErrCh := make(chan error, 1)
		go func() {
			attnErrCh <- actor.ReportAttention(context.Background(), enginev1.ReasonCode_REASON_CODE_REVOKED_BY_SYSTEM, "revoked")
		}()
		select {
		case <-attnSeen:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Attention transition")
		}

		select {
		case res := <-connCh:
			if res.err != nil {
				t.Fatalf("R60: expected Connect to resolve without error on Attention, got %v", res.err)
			}
			if res.status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION ||
				res.status.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_REVOKED_BY_SYSTEM {
				t.Fatalf("R60: expected Attention(REVOKED_BY_SYSTEM), got %+v", res.status)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("R60: pendingConnectResp hung after ReportAttention with blocked Start")
		}

		close(runner.releaseCh)

		select {
		case err := <-attnErrCh:
			if err != nil {
				t.Fatalf("ReportAttention: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ReportAttention completion")
		}
		if runner.IsRunning() {
			t.Fatal("R60: expected runner stopped after ReportAttention")
		}
		stAfter, err := actor.Status(context.Background())
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if stAfter.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION ||
			stAfter.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_REVOKED_BY_SYSTEM {
			t.Fatalf("R60: expected Attention(REVOKED_BY_SYSTEM) after late start cleanup, got %+v", stAfter)
		}
	})
}
