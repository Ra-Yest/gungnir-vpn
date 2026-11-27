package orchestrator_test

import (
	"context"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

type recordingZapretHooks struct {
	mu         sync.Mutex
	startModes []enginev1.ConnectionMode
	stopCount  int
}

func (z *recordingZapretHooks) StartForMode(_ context.Context, mode enginev1.ConnectionMode, _ *patcher.PatchResult) error {
	z.mu.Lock()
	z.startModes = append(z.startModes, mode)
	z.mu.Unlock()
	return nil
}

func (z *recordingZapretHooks) Stop(_ context.Context) error {
	z.mu.Lock()
	z.stopCount++
	z.mu.Unlock()
	return nil
}

func (z *recordingZapretHooks) Status(_ context.Context) *enginev1.ZapretStatus {
	z.mu.Lock()
	defer z.mu.Unlock()
	return &enginev1.ZapretStatus{
		Installed: true,
		Running:   len(z.startModes) > z.stopCount,
	}
}

type scriptedWatchdogStats struct {
	mu   sync.Mutex
	snap watchdog.CounterSnapshot
}

func (s *scriptedWatchdogStats) Set(tag string, up, down uint64) {
	s.mu.Lock()
	s.snap = watchdog.CounterSnapshot{
		ActiveTag: tag,
		Active:    watchdog.TrafficCounters{Uplink: up, Downlink: down},
		Backend:   watchdog.StatsBackendExpvar,
	}
	s.mu.Unlock()
}

func (s *scriptedWatchdogStats) PollOutbound(_ context.Context, activeTag, _ string) (watchdog.CounterSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.snap
	if snap.ActiveTag == "" {
		snap.ActiveTag = activeTag
	}
	return snap, nil
}

type actorWatchdogBridge struct {
	wd           *watchdog.Watchdog
	stats        watchdog.StatsSource
	disableLoop  bool
	verifyStubFn func(ctx context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome

	mu         sync.Mutex
	events     []string
	starts     []orchestrator.WatchdogStartParams
	stops      int
	netChanges []time.Duration
	phase2Seen []orchestrator.Phase2Params
}

func (b *actorWatchdogBridge) OnTunnelStarted(ctx context.Context, params orchestrator.WatchdogStartParams) error {
	b.mu.Lock()
	b.events = append(b.events, "started")
	b.starts = append(b.starts, params)
	b.mu.Unlock()

	return b.wd.StartSession(ctx, watchdog.SessionConfig{
		EntryID:       params.EntryID,
		OutboundTag:   params.OutboundTag,
		Ports:         params.Ports,
		ProbeAuth:     params.ProbeAuth,
		Profile:       params.Profile,
		SoftStart:     params.SoftStart,
		StatsOverride: b.stats,
		DisableLoop:   b.disableLoop,
	})
}

func (b *actorWatchdogBridge) OnTunnelStopped() {
	b.mu.Lock()
	b.events = append(b.events, "stopped")
	b.stops++
	b.mu.Unlock()
	b.wd.StopSession()
}

func (b *actorWatchdogBridge) OnNetChanged(softStart time.Duration) {
	b.mu.Lock()
	b.events = append(b.events, "net_changed")
	b.netChanges = append(b.netChanges, softStart)
	b.mu.Unlock()
	b.wd.NotifyNetChanged(softStart)
}

func (b *actorWatchdogBridge) Verify(ctx context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome {
	b.mu.Lock()
	b.phase2Seen = append(b.phase2Seen, params)
	fn := b.verifyStubFn
	b.mu.Unlock()

	if fn != nil {
		return fn(ctx, params)
	}
	res := b.wd.VerifyPhase2(ctx, watchdog.Phase2Target{
		EntryID:  params.EntryID,
		Endpoint: watchdog.ProbeEndpoint{Host: "127.0.0.1", Port: params.ProbePort, Auth: params.ProbeAuth},
		Profile:  params.Profile,
		Timeout:  params.Timeout,
	})
	return orchestrator.Phase2Outcome{
		Passed:      res.Passed,
		ReasonCode:  res.ReasonCode,
		Detail:      res.Detail,
		ExitIP:      res.ExitIP,
		CountryCode: res.CountryCode,
		LatencyMs:   res.LatencyMs,
		FirstByteAt: res.FirstByteAt,
	}
}

func (b *actorWatchdogBridge) snapshot() ([]string, []orchestrator.WatchdogStartParams, []time.Duration, []orchestrator.Phase2Params) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.events...),
		append([]orchestrator.WatchdogStartParams(nil), b.starts...),
		append([]time.Duration(nil), b.netChanges...),
		append([]orchestrator.Phase2Params(nil), b.phase2Seen...)
}

func TestActorHandlePhase2Result_ConfigInvalidMapsToDegradedNotStuck(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID,
				Detail:     "invalid probe-inbound port",
			}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId: entryA,
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	degraded := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_DEGRADED, 2*time.Second)
	if degraded.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("expected disallowed CONFIG_INVALID mapped to DEAD_PIPE on TR-06, got %v", degraded.GetReasonCode())
	}

	tl, err := actor.Timeline(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	var sawTR06 bool
	for _, e := range tl {
		if e.GetTransitionId() == "TR-06" &&
			e.GetFromState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED &&
			e.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			sawTR06 = true
			break
		}
	}
	if !sawTR06 {
		t.Fatalf("expected TR-06 ConnectedUnverified -> Degraded in timeline, got %+v", tl)
	}
}

func TestActorZapretMode_WithWatchdogPhase2VerifierReachesVerified(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	zapretHooks := &recordingZapretHooks{}

	wd := watchdog.New(watchdog.Config{Clock: watchdog.NewSyntheticClock(time.Time{})})
	defer func() { _ = wd.Close() }()

	bridge := &actorWatchdogBridge{wd: wd, disableLoop: true}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithZapretHooks(zapretHooks),
		orchestrator.WithWatchdogHooks(bridge),
		orchestrator.WithPhase2Verifier(bridge),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	status, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
	})
	if err != nil {
		t.Fatalf("Connect ZAPRET: %v", err)
	}
	if status.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		t.Fatalf("expected ZAPRET mode, got %v", status.GetMode())
	}

	verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verified.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		t.Fatalf("expected verified ZAPRET mode, got %v", verified.GetMode())
	}

	// Watchdog.VerifyPhase2 must NOT have been called with ProbePort == 0.
	_, _, _, seen := bridge.snapshot()
	if len(seen) != 0 {
		t.Fatalf("expected probe-inbound Phase2Verifier to be bypassed in ZAPRET mode, got %+v", seen)
	}
	select {
	case sig := <-wd.Signals():
		t.Fatalf("unexpected Watchdog signal in ZAPRET mode: %+v", sig)
	default:
	}

	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)

	zapretHooks.mu.Lock()
	starts := len(zapretHooks.startModes)
	stops := zapretHooks.stopCount
	zapretHooks.mu.Unlock()
	if starts != 1 || stops != 1 {
		t.Fatalf("expected zapret start=1 stop=1, got start=%d stop=%d", starts, stops)
	}
}

func TestActorWatchdogIntegration_TR15RollbackRestoresSessionAndPolling(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	clk := watchdog.NewSyntheticClock(time.Time{})
	stats := &scriptedWatchdogStats{}
	stats.Set("proxy-de", 1024, 65536)

	wd := watchdog.New(watchdog.Config{Clock: clk})
	defer func() { _ = wd.Close() }()

	bridge := &actorWatchdogBridge{
		wd:          wd,
		stats:       stats,
		disableLoop: true,
		verifyStubFn: func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if p.IsAfterApply {
				return orchestrator.Phase2Outcome{
					Passed:     false,
					ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
					Detail:     "new MTU unreachable",
				}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 24}
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.ApplyingRollbackTimeout = 60 * time.Millisecond
	timers.Phase2VerifyTimeout = 200 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithWatchdogHooks(bridge),
		orchestrator.WithPhase2Verifier(bridge),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	newSettings := orchestrator.DefaultSettings()
	newSettings.Mtu = 1400
	if _, hotApplied, err := actor.SetSettings(context.Background(), newSettings); err != nil || !hotApplied {
		t.Fatalf("SetSettings live apply failed: hot=%v err=%v", hotApplied, err)
	}

	after := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if after.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
		t.Fatalf("expected ROLLBACK_APPLIED, got %v", after.GetReasonCode())
	}

	events, starts, _, seen := bridge.snapshot()
	if len(starts) != 3 {
		t.Fatalf("expected 3 OnTunnelStarted calls (initial + Applying + TR-15 rollback), got %d (%v)", len(starts), events)
	}
	restored := starts[2]
	if restored.Ports.ProbePort <= 0 || restored.Ports.MetricsPort <= 0 || restored.ProbeAuth.Username == "" {
		t.Fatalf("expected restored WatchdogStartParams with valid ports & ProbeAuth, got %+v", restored)
	}
	for i, p := range seen {
		if p.IsAfterNetSwap {
			t.Fatalf("phase2[%d] unexpectedly had IsAfterNetSwap=true during rollback flow", i)
		}
	}

	// Verify Watchdog session was restored and polling works.
	clk.Advance(1 * time.Second)
	dec, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("expected Watchdog.Step to succeed on restored TR-15 session, got err=%v", err)
	}
	if dec.Action != watchdog.ActionNone {
		t.Fatalf("expected healthy ActionNone after TR-15 rollback, got %+v", dec)
	}
}

func TestActorWatchdogIntegration_TR16TR17ToTR18NetChangedResumesSessionAndSoftStart(t *testing.T) {
	cases := []struct {
		name      string
		dropState func(t *testing.T, actor *orchestrator.Actor)
		wantState enginev1.ConnectionState
	}{
		{
			name: "TR-16_Offline_to_TR-18_NetChanged",
			dropState: func(t *testing.T, actor *orchestrator.Actor) {
				t.Helper()
				if err := actor.ReportNetworkLost(context.Background()); err != nil {
					t.Fatalf("ReportNetworkLost: %v", err)
				}
			},
			wantState: enginev1.ConnectionState_CONNECTION_STATE_OFFLINE,
		},
		{
			name: "TR-17_Suspended_to_TR-18_NetChanged",
			dropState: func(t *testing.T, actor *orchestrator.Actor) {
				t.Helper()
				if err := actor.ReportOsSuspend(context.Background()); err != nil {
					t.Fatalf("ReportOsSuspend: %v", err)
				}
			},
			wantState: enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			entryA, _ := seedTwoServers(t, ss, fake)

			clk := watchdog.NewSyntheticClock(time.Time{})
			stats := &scriptedWatchdogStats{}
			stats.Set("proxy-de", 0, 0)

			wd := watchdog.New(watchdog.Config{Clock: clk})
			defer func() { _ = wd.Close() }()

			bridge := &actorWatchdogBridge{
				wd:          wd,
				stats:       stats,
				disableLoop: true,
				verifyStubFn: func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 20}
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.NetChangedSoftStart = 30 * time.Second
			timers.Phase2VerifyTimeout = 200 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithTimers(timers),
				orchestrator.WithWatchdogHooks(bridge),
				orchestrator.WithPhase2Verifier(bridge),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			// Enter Offline (TR-16) or Suspended (TR-17), which calls Watchdog.OnTunnelStopped().
			tc.dropState(t, actor)
			waitForState(t, actor, tc.wantState, 2*time.Second)

			if _, err := wd.Step(context.Background()); err == nil {
				t.Fatal("expected Watchdog.Step to fail while stopped in Offline/Suspended")
			}

			// Recover via TR-18 NetChanged -> TR-19 Verifying -> ConnectedVerified.
			if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
				IfName:      "Ethernet",
				Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
			}); err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			events, starts, netChanges, seen := bridge.snapshot()
			if len(starts) != 2 || len(netChanges) != 1 {
				t.Fatalf("expected 2 OnTunnelStarted and 1 OnNetChanged, got events=%v", events)
			}
			// Verify exact order: started -> stopped -> started -> net_changed.
			wantOrder := []string{"started", "stopped", "started", "net_changed"}
			if len(events) != len(wantOrder) {
				t.Fatalf("unexpected hook sequence: got %v, want %v", events, wantOrder)
			}
			for i := range wantOrder {
				if events[i] != wantOrder[i] {
					t.Fatalf("hook[%d] = %q, want %q (all=%v)", i, events[i], wantOrder[i], events)
				}
			}
			if netChanges[0] != 30*time.Second {
				t.Fatalf("expected OnNetChanged(30s), got %v", netChanges[0])
			}

			// Verify Phase2Params.IsAfterNetSwap == false on initial Connect, true on ReportNetChanged.
			if len(seen) != 2 || seen[0].IsAfterNetSwap || !seen[1].IsAfterNetSwap {
				t.Fatalf("expected IsAfterNetSwap=[false, true], got %+v", seen)
			}

			// Verify Watchdog session resumed AND 30s soft-start is active (not a no-op!).
			if _, err := wd.Step(context.Background()); err != nil {
				t.Fatalf("baseline Step after TR-18 recovery failed: %v", err)
			}
			clk.Advance(1 * time.Second)
			stats.Set("proxy-de", 2048, 16384)
			if _, err := wd.Step(context.Background()); err != nil {
				t.Fatalf("Step 1s after TR-18 failed: %v", err)
			}
			clk.Advance(10 * time.Second)
			stats.Set("proxy-de", 6144, 16384)
			decSoft, err := wd.Step(context.Background())
			if err != nil {
				t.Fatalf("Step 11s after TR-18 failed: %v", err)
			}
			if !decSoft.InSoftStart || decSoft.Action != watchdog.ActionNone {
				t.Fatalf("expected 30s soft-start active after TR-18 recovery, got %+v", decSoft)
			}

			// Past 30s soft-start window, stall detection resumes normally.
			clk.Advance(21 * time.Second) // t = 32s
			stats.Set("proxy-de", 12288, 16384)
			dec1, err := wd.Step(context.Background())
			if err != nil {
				t.Fatalf("Step 32s failed: %v", err)
			}
			if dec1.InSoftStart || dec1.Confirmations != 1 {
				t.Fatalf("expected soft-start expired and 1/2 stall confirmation at 32s, got %+v", dec1)
			}
		})
	}
}
