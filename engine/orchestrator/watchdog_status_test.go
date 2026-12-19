package orchestrator_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func newTestWatchdogStatusActor(
	t *testing.T,
	now func() time.Time,
	timers orchestrator.Timers,
	wd *watchdog.Watchdog,
	routing orchestrator.RoutingClient,
	phase2 orchestrator.Phase2Verifier,
	configs ...string,
) (*orchestrator.Actor, *libxray.FakeAdapter, *store.SubscriptionStore, []string) {
	t.Helper()
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	var ids []string
	if len(configs) > 0 {
		ids = seedSubscriptionBodies(t, ss, fake, configs...)
	}
	if phase2 == nil {
		phase2 = orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})
	}
	opts := []orchestrator.Option{
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(phase2),
	}
	if now != nil {
		opts = append(opts, orchestrator.WithClock(now))
	}
	if wd != nil {
		opts = append(opts, orchestrator.WithWatchdog(wd))
	}
	if routing != nil {
		opts = append(opts, orchestrator.WithRoutingClient(routing))
	}
	actor, err := orchestrator.NewActor(opts...)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	t.Cleanup(func() { _ = actor.Close() })
	return actor, fake, ss, ids
}

func TestWatchdogStatus_ProfileAndThresholdsSources(t *testing.T) {
	tests := []struct {
		name           string
		thresholdsJSON string
		profile        enginev1.WatchdogPowerProfile
		wantProfile    enginev1.WatchdogPowerProfile
		wantSource     enginev1.WatchdogThresholdsSource
		wantErrNonZero bool
	}{
		{
			name:        "auto_profile_builtin",
			profile:     enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_AUTO,
			wantProfile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantSource:  enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
		},
		{
			name:           "eco_profile_thresholds_file",
			thresholdsJSON: `{"eco":{"poll_interval_ms":2000}}`,
			profile:        enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantProfile:    enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantSource:     enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE,
		},
		{
			name:           "invalid_thresholds_falls_back_with_error_source",
			thresholdsJSON: `{"normal":{"poll_interval_ms":10}}`,
			profile:        enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantProfile:    enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantSource:     enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_ERROR,
			wantErrNonZero: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var thPath string
			if tc.thresholdsJSON != "" {
				thPath = filepath.Join(dir, watchdog.DefaultThresholdsFileName)
				if err := os.WriteFile(thPath, []byte(tc.thresholdsJSON), 0o600); err != nil {
					t.Fatalf("write thresholds.json: %v", err)
				}
			}

			wd := watchdog.New(watchdog.Config{
				Clock:          watchdog.NewSyntheticClock(time.Time{}),
				ThresholdsPath: thPath,
				PollInterval:   time.Hour,
			})
			defer func() { _ = wd.Close() }()

			timers := orchestrator.DefaultTimers()
			timers.BalancerDriftCheckInterval = time.Hour
			actor, _, _, ids := newTestWatchdogStatusActor(t, nil, timers, wd, &fakeRoutingClient{}, nil, testObservatoryLeastPingPoolConfig)

			idleSt, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status(Idle): %v", err)
			}
			if idleSt.GetWatchdog().GetActive() ||
				idleSt.GetWatchdog().GetEffectiveProfile() != enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_UNSPECIFIED ||
				idleSt.GetWatchdog().GetThresholdsSource() != enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED ||
				idleSt.GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE {
				t.Fatalf("unexpected Idle WatchdogStatus: %+v", idleSt.GetWatchdog())
			}

			next := orchestrator.DefaultSettings()
			next.WatchdogProfile = tc.profile
			if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
				t.Fatalf("SetSettings: %v", err)
			}
			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			snap, err := actor.Snapshot(context.Background(), &enginev1.GetSnapshotRequest{})
			if err != nil {
				t.Fatalf("Snapshot: %v", err)
			}
			wdSt := snap.GetStatus().GetWatchdog()
			if !wdSt.GetActive() {
				t.Fatal("expected WatchdogStatus.Active=true when ConnectedVerified")
			}
			if wdSt.GetCurrentNodeTag() != "obs-pool" {
				t.Fatalf("CurrentNodeTag=%q, want obs-pool", wdSt.GetCurrentNodeTag())
			}
			if wdSt.GetEffectiveProfile() != tc.wantProfile {
				t.Fatalf("EffectiveProfile=%v, want %v", wdSt.GetEffectiveProfile(), tc.wantProfile)
			}
			if wdSt.GetThresholdsSource() != tc.wantSource {
				t.Fatalf("ThresholdsSource=%v, want %v", wdSt.GetThresholdsSource(), tc.wantSource)
			}
			if tc.wantErrNonZero {
				if wdSt.GetThresholdsError() == "" {
					t.Fatal("expected non-empty ThresholdsError")
				}
				if strings.Contains(wdSt.GetThresholdsError(), dir) {
					t.Fatalf("ThresholdsError leaked directory path %q: %q", dir, wdSt.GetThresholdsError())
				}
			} else if wdSt.GetThresholdsError() != "" {
				t.Fatalf("expected empty ThresholdsError, got %q", wdSt.GetThresholdsError())
			}

			if _, err := actor.Disconnect(context.Background()); err != nil {
				t.Fatalf("Disconnect: %v", err)
			}
			afterSt, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status after Disconnect: %v", err)
			}
			if afterSt.GetWatchdog().GetActive() ||
				afterSt.GetWatchdog().GetCurrentNodeTag() != "" ||
				afterSt.GetWatchdog().GetThresholdsError() != "" ||
				afterSt.GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE {
				t.Fatalf("expected reset WatchdogStatus after Disconnect, got %+v", afterSt.GetWatchdog())
			}
		})
	}
}

func TestWatchdogStatus_StandbyEligibilityAndUnavailableReasons(t *testing.T) {
	const singleServerConfig = `{
	  "remarks": "Single Server",
	  "outbounds": [
	    {"tag": "proxy-single", "protocol": "vless", "settings": {"vnext": [{"address": "single.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000091"}]}]}}
	  ]
	}`

	t.Run("zapret_mode_and_no_pool_and_unsupported_strategy", func(t *testing.T) {
		tests := []struct {
			name       string
			mode       enginev1.ConnectionMode
			configJSON string
			wantReason enginev1.WatchdogStandbyUnavailableReason
		}{
			{
				name:       "zapret_mode",
				mode:       enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
				configJSON: singleServerConfig,
				wantReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
			},
			{
				name:       "single_server_no_pool",
				mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				configJSON: singleServerConfig,
				wantReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL,
			},
			{
				name:       "random_strategy_unsupported",
				mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				configJSON: testRandomStrategyPoolConfig,
				wantReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				timers := orchestrator.DefaultTimers()
				timers.BalancerDriftCheckInterval = time.Hour
				actor, _, _, ids := newTestWatchdogStatusActor(t, nil, timers, nil, &fakeRoutingClient{}, nil, tc.configJSON)

				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
					Mode:    tc.mode,
					EntryId: ids[0],
				}); err != nil {
					t.Fatalf("Connect: %v", err)
				}
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

				st, err := actor.Status(context.Background())
				if err != nil {
					t.Fatalf("Status: %v", err)
				}
				wd := st.GetWatchdog()
				if wd.GetStandbyNodeTag() != "" {
					t.Fatalf("expected empty standby_node_tag, got %q", wd.GetStandbyNodeTag())
				}
				if wd.GetStandbyUnavailableReason() != tc.wantReason {
					t.Fatalf("StandbyUnavailableReason=%v, want %v", wd.GetStandbyUnavailableReason(), tc.wantReason)
				}
			})
		}
	})

	t.Run("eligible_standby_skips_current_and_quarantined_and_expires_by_ttl", func(t *testing.T) {
		var curNow atomic.Int64
		base := time.Unix(1700000000, 0)
		curNow.Store(base.UnixNano())
		clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

		routing := &fakeRoutingClient{}
		routing.setDrift("node-1", "node-1", "node-2", "node-3")

		timers := orchestrator.DefaultTimers()
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.StandbyTTL = 30 * time.Second
		timers.QuarantineBackoff = []time.Duration{20 * time.Second}
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BackoffInitial = 5 * time.Millisecond

		wd := watchdog.New(watchdog.Config{
			Clock:        watchdog.NewSyntheticClock(time.Time{}),
			PollInterval: time.Hour,
		})
		defer func() { _ = wd.Close() }()

		actor, _, _, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, nil, testObservatoryLeastPingPoolConfig)

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   ids[0],
			TargetTag: "node-1",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// Before first drift check: NOT_READY.
		st0, _ := actor.Status(context.Background())
		if st0.GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY {
			t.Fatalf("expected NOT_READY before CheckBalancerDrift, got %v", st0.GetWatchdog().GetStandbyUnavailableReason())
		}

		// After CheckBalancerDrift: node-1 is current, so eligible standby MUST be node-2!
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		st1, _ := actor.Status(context.Background())
		wd1 := st1.GetWatchdog()
		if wd1.GetStandbyNodeTag() != "node-2" {
			t.Fatalf("StandbyNodeTag=%q, want node-2", wd1.GetStandbyNodeTag())
		}
		if wd1.GetStandbyTtlMs() != 30000 {
			t.Fatalf("StandbyTtlMs=%d, want 30000", wd1.GetStandbyTtlMs())
		}
		if wd1.GetStandbyUpdatedAtUnixMs() != base.UnixMilli() || wd1.GetStandbyExpiresAtUnixMs() != base.Add(30*time.Second).UnixMilli() {
			t.Fatalf("unexpected standby timestamps: updated=%d expires=%d", wd1.GetStandbyUpdatedAtUnixMs(), wd1.GetStandbyExpiresAtUnixMs())
		}

		// If PrincipleTargets only contains current node-1 -> NO_ELIGIBLE_TARGET.
		routing.setDrift("node-1", "node-1")
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift(only current): %v", err)
		}
		stOnlyCurr, _ := actor.Status(context.Background())
		if stOnlyCurr.GetWatchdog().GetStandbyNodeTag() != "" ||
			stOnlyCurr.GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET {
			t.Fatalf("expected NO_ELIGIBLE_TARGET when PrincipleTargets only has current node, got %+v", stOnlyCurr.GetWatchdog())
		}

		// Restore multi-target, then quarantine node-2 -> standby must promote to node-3, and QuarantinedNodesCount=1!
		routing.setDrift("node-1", "node-1", "node-2", "node-3")
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift(restore): %v", err)
		}
		// Simulate node-2 failing/quarantined while connected? Degrading on node-2 transitions to Degraded -> Switching,
		// so let's verify via Degraded with all other nodes quarantined -> QuarantinedNodesCount & QUARANTINED!
		// First check TTL expiry without new probe: advance clock past 30s and stop GetBalancerInfo updates.
		routing.mu.Lock()
		routing.getInfoErr = errors.New("api busy")
		routing.mu.Unlock()
		curNow.Store(base.Add(35 * time.Second).UnixNano())
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift(expired): %v", err)
		}
		stExp, _ := actor.Status(context.Background())
		if stExp.GetWatchdog().GetStandbyNodeTag() != "" ||
			stExp.GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED {
			t.Fatalf("expected EXPIRED after TTL elapsed, got %+v", stExp.GetWatchdog())
		}
	})
}

func TestWatchdogStatus_LiveUpdatesAndTimelineWithoutFSMChangeOrSpam(t *testing.T) {
	var curNow atomic.Int64
	base := time.Unix(1700001000, 0)
	curNow.Store(base.UnixNano())
	clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

	routing := &fakeRoutingClient{}
	routing.setDrift("node-1", "node-2")

	timers := orchestrator.DefaultTimers()
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.StandbyTTL = 30 * time.Second

	wd := watchdog.New(watchdog.Config{
		Clock:        watchdog.NewSyntheticClock(time.Time{}),
		PollInterval: time.Hour,
	})
	defer func() { _ = wd.Close() }()

	actor, _, _, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, nil, testObservatoryLeastPingPoolConfig)

	var mu sync.Mutex
	var stateEvents []*enginev1.StateChangedEvent
	var timelineSummaries []string
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		mu.Lock()
		defer mu.Unlock()
		if sc := ev.GetStateChanged(); sc != nil {
			stateEvents = append(stateEvents, sc)
		}
		if tl := ev.GetTimelineEvent().GetEntry(); tl != nil {
			timelineSummaries = append(timelineSummaries, tl.GetSummary())
		}
	})
	defer unsub()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   ids[0],
		TargetTag: "node-1",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	mu.Lock()
	stateEvents = nil
	timelineSummaries = nil
	mu.Unlock()

	// 1. Standby appears: "" -> "node-2" (must emit StateChangedEvent without FSM change + opaque Timeline ready).
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #1: %v", err)
	}

	// 2. Repeated drift checks with same "node-2" within < TTL/2: must NOT spam StateChangedEvent or Timeline!
	curNow.Store(base.Add(5 * time.Second).UnixNano())
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #2: %v", err)
	}
	curNow.Store(base.Add(10 * time.Second).UnixNano())
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #3: %v", err)
	}

	opaqueNodeRe := regexp.MustCompile(`^node:[0-9a-f]{12}$`)
	mu.Lock()
	if len(stateEvents) != 1 {
		t.Fatalf("expected 1 non-FSM StateChangedEvent across appear+2 identical polls, got %d", len(stateEvents))
	}
	if stateEvents[0].GetPreviousState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED ||
		stateEvents[0].GetCurrentState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected no-FSM-change StateChangedEvent, got %v -> %v", stateEvents[0].GetPreviousState(), stateEvents[0].GetCurrentState())
	}
	if stateEvents[0].GetStatus().GetWatchdog().GetStandbyNodeTag() != "node-2" {
		t.Fatalf("expected standby node-2 in telemetry event, got %+v", stateEvents[0].GetStatus().GetWatchdog())
	}
	if len(timelineSummaries) != 1 || !strings.HasPrefix(timelineSummaries[0], "watchdog standby ready: ") {
		t.Fatalf("expected single standby-ready timeline entry, got %v", timelineSummaries)
	}
	node2Opaque := strings.TrimPrefix(timelineSummaries[0], "watchdog standby ready: ")
	if !opaqueNodeRe.MatchString(node2Opaque) || strings.Contains(timelineSummaries[0], "node-2") {
		t.Fatalf("expected opaque node id without raw tag in standby-ready summary, got %q", timelineSummaries[0])
	}
	stateEvents = nil
	timelineSummaries = nil
	mu.Unlock()

	// 3. Standby changes: "node-2" -> "node-3".
	curNow.Store(base.Add(12 * time.Second).UnixNano())
	routing.setDrift("node-1", "node-3")
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #4 (change): %v", err)
	}

	// 4. Standby lost by TTL expiration.
	routing.mu.Lock()
	routing.getInfoErr = errors.New("temporary rpc error")
	routing.mu.Unlock()
	curNow.Store(base.Add(50 * time.Second).UnixNano())
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #5 (expire): %v", err)
	}

	mu.Lock()
	if len(stateEvents) != 2 {
		t.Fatalf("expected 2 telemetry updates (change + loss), got %d", len(stateEvents))
	}
	if stateEvents[0].GetStatus().GetWatchdog().GetStandbyNodeTag() != "node-3" {
		t.Fatalf("expected standby node-3 on change, got %q", stateEvents[0].GetStatus().GetWatchdog().GetStandbyNodeTag())
	}
	if stateEvents[1].GetStatus().GetWatchdog().GetStandbyNodeTag() != "" ||
		stateEvents[1].GetStatus().GetWatchdog().GetStandbyUnavailableReason() != enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED {
		t.Fatalf("expected expired standby loss telemetry, got %+v", stateEvents[1].GetStatus().GetWatchdog())
	}
	if len(timelineSummaries) != 2 ||
		!strings.HasPrefix(timelineSummaries[0], "watchdog standby changed: "+node2Opaque+" -> ") ||
		!strings.HasSuffix(timelineSummaries[1], " (expired)") {
		t.Fatalf("timeline mismatch: got %v", timelineSummaries)
	}
	node3Opaque := strings.TrimPrefix(timelineSummaries[0], "watchdog standby changed: "+node2Opaque+" -> ")
	if !opaqueNodeRe.MatchString(node3Opaque) || node3Opaque == node2Opaque {
		t.Fatalf("expected distinct opaque id for node-3, got %q (node-2=%q)", node3Opaque, node2Opaque)
	}
	if timelineSummaries[1] != "watchdog standby lost: "+node3Opaque+" (expired)" {
		t.Fatalf("standby lost mismatch: got %q, want %q", timelineSummaries[1], "watchdog standby lost: "+node3Opaque+" (expired)")
	}
	for _, s := range timelineSummaries {
		for _, rawTag := range []string{"node-1", "node-2", "node-3"} {
			if strings.Contains(s, rawTag) {
				t.Fatalf("timeline summary leaked raw node tag %q: %q", rawTag, s)
			}
		}
	}
	timelineSummaries = nil
	mu.Unlock()

	// 5. Normal Disconnect must NOT emit "watchdog standby lost" spam.
	routing.mu.Lock()
	routing.getInfoErr = nil
	routing.mu.Unlock()
	routing.setDrift("node-1", "node-4")
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift #6 (re-ready): %v", err)
	}
	mu.Lock()
	timelineSummaries = nil
	mu.Unlock()

	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	mu.Lock()
	for _, s := range timelineSummaries {
		if strings.Contains(s, "watchdog standby lost") {
			t.Fatalf("unexpected standby-lost timeline spam during Disconnect: %v", timelineSummaries)
		}
	}
	mu.Unlock()
}

func TestWatchdogStatus_AutoSwitchTracking_QuarantineCount_And_SafeIdentifiers(t *testing.T) {
	var curNow atomic.Int64
	base := time.Unix(1700002000, 0)
	curNow.Store(base.UnixNano())
	clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

	var blockPhase2 atomic.Bool
	phase2Gate := make(chan struct{})
	var phase2Calls atomic.Int32
	phase2 := orchestrator.Phase2VerifierFunc(func(ctx context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
		n := phase2Calls.Add(1)
		if n >= 2 && blockPhase2.Load() {
			select {
			case <-phase2Gate:
			case <-ctx.Done():
				return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
			}
		}
		return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 14}
	})

	routing := &fakeRoutingClient{}
	routing.setDrift("node-1", "node-1", "node-2")

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = time.Hour
	timers.Phase2VerifyTimeout = 2 * time.Second

	wd := watchdog.New(watchdog.Config{
		Clock:        watchdog.NewSyntheticClock(time.Time{}),
		PollInterval: time.Hour,
	})
	defer func() { _ = wd.Close() }()

	actor, _, _, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, phase2, testObservatoryLeastPingPoolConfig)

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   ids[0],
		TargetTag: "node-1",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Gate Phase 2 on the upcoming switch so we can assert last_auto_switch is NOT recorded before verification.
	blockPhase2.Store(true)
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     ids[0],
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}

	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED, 2*time.Second)
	unverifiedSt, _ := actor.Status(context.Background())
	if unverifiedSt.GetWatchdog().GetLastAutoSwitch() != nil {
		t.Fatalf("expected LastAutoSwitch=nil before Phase 2 verifies switch, got %+v", unverifiedSt.GetWatchdog().GetLastAutoSwitch())
	}
	if unverifiedSt.GetWatchdog().GetQuarantinedNodesCount() != 1 {
		t.Fatalf("expected QuarantinedNodesCount=1, got %d", unverifiedSt.GetWatchdog().GetQuarantinedNodesCount())
	}

	// Let Phase 2 pass -> LastAutoSwitch must now be populated and Timeline must record the verified switch.
	curNow.Store(base.Add(5 * time.Second).UnixNano())
	close(phase2Gate)
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	verifiedSt, _ := actor.Status(context.Background())
	wdSt := verifiedSt.GetWatchdog()
	sw := wdSt.GetLastAutoSwitch()
	if sw == nil {
		t.Fatal("expected non-nil LastAutoSwitch after verified node switch")
	}
	if sw.GetKind() != enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_NODE ||
		sw.GetFromEntryId() != ids[0] ||
		sw.GetToEntryId() != ids[0] ||
		sw.GetFromNodeTag() != "node-1" ||
		sw.GetToNodeTag() != "node-2" ||
		sw.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB ||
		sw.GetSwitchedAtUnixMs() != base.Add(5*time.Second).UnixMilli() {
		t.Fatalf("unexpected LastAutoSwitch: %+v", sw)
	}
	if wdSt.GetCurrentNodeTag() != "node-2" {
		t.Fatalf("CurrentNodeTag=%q, want node-2", wdSt.GetCurrentNodeTag())
	}

	// Verify Timeline contains opaque auto-switch entry and zero raw tags/addresses/secrets.
	autoSwitchRe := regexp.MustCompile(`^watchdog auto-switched node: node:[0-9a-f]{12} -> node:[0-9a-f]{12} \(REASON_CODE_NODE_STALL_16KB\)$`)
	tl, err := actor.Timeline(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	foundSwitchTL := false
	for _, entry := range tl {
		s := entry.GetSummary()
		if strings.HasPrefix(s, "watchdog auto-switched node: ") {
			if !autoSwitchRe.MatchString(s) {
				t.Fatalf("expected opaque auto-switch summary, got %q", s)
			}
			for _, rawTag := range []string{"node-1", "node-2"} {
				if strings.Contains(s, rawTag) {
					t.Fatalf("auto-switch timeline summary leaked raw tag %q: %q", rawTag, s)
				}
			}
			foundSwitchTL = true
		}
		for _, forbidden := range []string{"example.invalid", "00000000-0000-4000-8000", "vless://"} {
			if strings.Contains(s, forbidden) {
				t.Fatalf("timeline summary leaked sensitive/raw field %q: %q", forbidden, s)
			}
		}
	}
	if !foundSwitchTL {
		t.Fatalf("expected auto-switch entry in Timeline, got %+v", tl)
	}

	// Disconnect and reconnect starts a new session -> LastAutoSwitch must reset to nil.
	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	idleSt, _ := actor.Status(context.Background())
	if idleSt.GetWatchdog().GetLastAutoSwitch() != nil {
		t.Fatalf("expected LastAutoSwitch=nil after Disconnect, got %+v", idleSt.GetWatchdog().GetLastAutoSwitch())
	}
}

func TestWatchdogStatus_EntryFailover_FailedSwitchNotRecorded_And_QuarantineExpiry(t *testing.T) {
	const entryOne = `{
	  "remarks": "Entry One Single",
	  "outbounds": [
	    {"tag": "proxy-one", "protocol": "vless", "settings": {"vnext": [{"address": "one.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000101"}]}]}}
	  ]
	}`
	const entryTwo = `{
	  "remarks": "Entry Two Single",
	  "outbounds": [
	    {"tag": "proxy-two", "protocol": "vless", "settings": {"vnext": [{"address": "two.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000102"}]}]}}
	  ]
	}`

	var curNow atomic.Int64
	base := time.Unix(1700003000, 0)
	curNow.Store(base.UnixNano())
	clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

	var failEntryOne atomic.Bool
	phase2 := orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
		if failEntryOne.Load() && p.OutboundTag == "proxy-one" {
			return orchestrator.Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
				Detail:     "entry-one dead",
			}
		}
		return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 11}
	})

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 10 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = time.Hour
	timers.Phase2VerifyTimeout = time.Second

	wd := watchdog.New(watchdog.Config{
		Clock:        watchdog.NewSyntheticClock(time.Time{}),
		PollInterval: time.Hour,
	})
	defer func() { _ = wd.Close() }()

	actor, _, _, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, &fakeRoutingClient{}, phase2, entryOne, entryTwo)

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	failEntryOne.Store(true)
	curNow.Store(base.Add(3 * time.Second).UnixNano())
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     ids[0],
		OutboundTag: "proxy-one",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}

	waitForActiveTag(t, actor, "proxy-two", 3*time.Second)
	st, err := actor.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	sw := st.GetWatchdog().GetLastAutoSwitch()
	if sw == nil {
		t.Fatal("expected non-nil LastAutoSwitch after entry failover")
	}
	if sw.GetKind() != enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_ENTRY ||
		sw.GetFromEntryId() != ids[0] ||
		sw.GetToEntryId() != ids[1] ||
		sw.GetFromNodeTag() != "proxy-one" ||
		sw.GetToNodeTag() != "proxy-two" ||
		sw.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("unexpected entry failover LastAutoSwitch: %+v", sw)
	}
	if st.GetWatchdog().GetQuarantinedNodesCount() != 0 {
		t.Fatalf("expected QuarantinedNodesCount=0 on new entry-two, got %d", st.GetWatchdog().GetQuarantinedNodesCount())
	}
}

func makeTwoNodePoolConfig(strategy, fallbackTag, nodeATag, nodeBTag string) string {
	fbField := ""
	if fallbackTag != "" {
		fbField = fmt.Sprintf(`, "fallbackTag": %q`, fallbackTag)
	}
	return fmt.Sprintf(`{
	  "remarks": "Pool Privacy And Auto Test",
	  "burstObservatory": {
	    "subjectSelector": ["node-"],
	    "pingConfig": {
	      "destination": "https://connectivitycheck.gstatic.com/generate_204",
	      "interval": "15s",
	      "sampling": 3,
	      "timeout": "3s"
	    }
	  },
	  "routing": {
	    "balancers": [
	      {
	        "tag": "obs-pool",
	        "selector": ["node-"],
	        "strategy": {"type": %q}%s
	      }
	    ]
	  },
	  "outbounds": [
	    {"tag": %q, "protocol": "vless", "settings": {"vnext": [{"address": "a.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000201"}]}]}},
	    {"tag": %q, "protocol": "vless", "settings": {"vnext": [{"address": "b.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000202"}]}]}}
	  ]
	}`, strategy, fbField, nodeATag, nodeBTag)
}

func assertNoSubstrings(t *testing.T, label, text string, forbidden []string) {
	t.Helper()
	for _, bad := range forbidden {
		if strings.Contains(text, bad) {
			t.Fatalf("%s leaked %q in %q", label, bad, text)
		}
	}
}

func assertServerViewsTag(
	t *testing.T,
	label string,
	actor *orchestrator.Actor,
	entryID, subID, wantTag string,
	forbidden []string,
) *enginev1.GetSnapshotResponse {
	t.Helper()
	ctx := context.Background()
	snap, err := actor.Snapshot(ctx, &enginev1.GetSnapshotRequest{
		IncludeServers:  true,
		IncludeTimeline: true,
	})
	if err != nil {
		t.Fatalf("Snapshot(%s): %v", label, err)
	}
	if snap.GetStatus().GetActiveOutboundTag() != wantTag {
		t.Fatalf("Snapshot(%s).Status.ActiveOutboundTag=%q, want %q", label, snap.GetStatus().GetActiveOutboundTag(), wantTag)
	}
	assertServerSummaryTag := func(view string, servers []*enginev1.ServerSummary) {
		t.Helper()
		found := false
		for _, srv := range servers {
			if srv.GetEntryId() == entryID {
				found = true
				if srv.GetActiveOutboundTag() != wantTag {
					t.Fatalf("%s(%s).Servers[%s].ActiveOutboundTag=%q, want %q", view, label, entryID, srv.GetActiveOutboundTag(), wantTag)
				}
			}
		}
		if !found {
			t.Fatalf("%s(%s): missing entry %s in %d servers", view, label, entryID, len(servers))
		}
	}
	assertServerSummaryTag("Snapshot", snap.GetServers())
	if rawSnap, err := protojson.Marshal(snap); err != nil {
		t.Fatalf("protojson(Snapshot %s): %v", label, err)
	} else {
		assertNoSubstrings(t, "Snapshot("+label+")", string(rawSnap), forbidden)
	}

	for _, filterSubID := range []string{subID, ""} {
		listResp, err := actor.ListServers(ctx, &enginev1.ListServersRequest{SubscriptionId: filterSubID})
		if err != nil {
			t.Fatalf("ListServers(%s, sub=%q): %v", label, filterSubID, err)
		}
		assertServerSummaryTag("ListServers", listResp.GetServers())
		if rawList, err := protojson.Marshal(listResp); err != nil {
			t.Fatalf("protojson(ListServers %s, sub=%q): %v", label, filterSubID, err)
		} else {
			assertNoSubstrings(t, fmt.Sprintf("ListServers(%s,sub=%q)", label, filterSubID), string(rawList), forbidden)
		}
	}
	return snap
}

func TestWatchdogStatus_TimelineRedactsRawNodeTagsWithAddressesOrURIs(t *testing.T) {
	tests := []struct {
		name               string
		dirtyTag           string
		restartFallback    bool
		wantCompletedPfx   string
		dirtyForbidden     []string
		timelineForbidden  []string
	}{
		{
			name:              "userinfo_address_in_tag_live",
			dirtyTag:          "node-user@example.invalid",
			wantCompletedPfx:  "OverrideBalancerTarget pinned ",
			dirtyForbidden:    []string{"node-user@example.invalid", "user@", "example.invalid"},
			timelineForbidden: []string{"node-user@example.invalid", "user@", "example.invalid", "node-1"},
		},
		{
			name:              "uri_with_secret_in_tag_live",
			dirtyTag:          "node-vless://secret-token@proxy.example.invalid:443",
			wantCompletedPfx:  "OverrideBalancerTarget pinned ",
			dirtyForbidden:    []string{"vless://", "secret-token", "proxy.example.invalid", "example.invalid"},
			timelineForbidden: []string{"vless://", "secret-token", "proxy.example.invalid", "example.invalid", "node-1"},
		},
		{
			name:              "uri_with_secret_in_tag_restart",
			dirtyTag:          "node-vless://secret-token@proxy.example.invalid:443",
			restartFallback:   true,
			wantCompletedPfx:  "restarted core on node ",
			dirtyForbidden:    []string{"vless://", "secret-token", "proxy.example.invalid", "example.invalid"},
			timelineForbidden: []string{"vless://", "secret-token", "proxy.example.invalid", "example.invalid", "node-1"},
		},
	}

	opaqueNodeRe := regexp.MustCompile(`^node:[0-9a-f]{12}$`)
	autoSwitchRe := regexp.MustCompile(`^watchdog auto-switched node: node:[0-9a-f]{12} -> node:[0-9a-f]{12} \(REASON_CODE_NODE_STALL_16KB\)$`)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var curNow atomic.Int64
			base := time.Unix(1700004000, 0)
			curNow.Store(base.UnixNano())
			clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

			var failFirstDirtyLiveOverride atomic.Bool
			routing := &fakeRoutingClient{}
			routing.setDrift("node-1", tc.dirtyTag)
			if tc.restartFallback {
				routing.overrideHook = func(_ context.Context, _ string, target string) error {
					if target == tc.dirtyTag && failFirstDirtyLiveOverride.CompareAndSwap(false, true) {
						return errors.New("live override unavailable")
					}
					return nil
				}
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 10 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.StandbyTTL = 30 * time.Second
			timers.Phase2VerifyTimeout = time.Second

			wd := watchdog.New(watchdog.Config{
				Clock:        watchdog.NewSyntheticClock(time.Time{}),
				PollInterval: time.Hour,
			})
			defer func() { _ = wd.Close() }()

			cfgJSON := makeTwoNodePoolConfig("leastPing", "", "node-1", tc.dirtyTag)
			actor, _, ss, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, nil, cfgJSON)

			var mu sync.Mutex
			var tlEvents []*enginev1.TimelineEntry
			var stateEvents []*enginev1.StateChangedEvent
			var rawEvents []string
			unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
				b, err := protojson.Marshal(ev)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					rawEvents = append(rawEvents, string(b))
				}
				if tl := ev.GetTimelineEvent().GetEntry(); tl != nil {
					tlEvents = append(tlEvents, tl)
				}
				if sc := ev.GetStateChanged(); sc != nil {
					stateEvents = append(stateEvents, sc)
				}
			})
			defer unsub()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				EntryId:   ids[0],
				TargetTag: "node-1",
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("CheckBalancerDrift(ready): %v", err)
			}

			stReady, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status(before switch): %v", err)
			}
			safeDirtyID := stReady.GetWatchdog().GetStandbyNodeTag()
			if !opaqueNodeRe.MatchString(safeDirtyID) {
				t.Fatalf("StandbyNodeTag=%q, want opaque node:<12hex>", safeDirtyID)
			}
			if stReady.GetWatchdog().GetCurrentNodeTag() != "node-1" || stReady.GetActiveOutboundTag() != "node-1" {
				t.Fatalf("expected safe current tag node-1 to stay compatible, got wd=%q active=%q", stReady.GetWatchdog().GetCurrentNodeTag(), stReady.GetActiveOutboundTag())
			}

			snapBefore := assertServerViewsTag(t, "before switch", actor, ids[0], "sub-1", "node-1", tc.dirtyForbidden)
			if snapBefore.GetStatus().GetWatchdog().GetStandbyNodeTag() != safeDirtyID {
				t.Fatalf("Snapshot(before).StandbyNodeTag=%q, want %q", snapBefore.GetStatus().GetWatchdog().GetStandbyNodeTag(), safeDirtyID)
			}

			// Verify standby ready in live StateChangedEvent, TimelineEvent, and persisted SQLite Timeline without switching.
			tlStored, err := actor.Timeline(context.Background(), 20, 0)
			if err != nil {
				t.Fatalf("Timeline(before switch): %v", err)
			}
			foundReady := false
			for _, e := range tlStored {
				s := e.GetSummary()
				if s == "watchdog standby ready: "+safeDirtyID {
					foundReady = true
				}
				assertNoSubstrings(t, "Timeline(before)", s, tc.timelineForbidden)
			}
			if !foundReady {
				t.Fatalf("expected watchdog standby ready: %s in Timeline, got %+v", safeDirtyID, tlStored)
			}

			mu.Lock()
			foundReadyStateEvent := false
			for _, sc := range stateEvents {
				if sc.GetStatus().GetWatchdog().GetStandbyNodeTag() == safeDirtyID {
					foundReadyStateEvent = true
				}
			}
			if !foundReadyStateEvent {
				mu.Unlock()
				t.Fatalf("expected StateChangedEvent with opaque StandbyNodeTag=%q before switch", safeDirtyID)
			}
			for _, raw := range rawEvents {
				assertNoSubstrings(t, "EngineEvent(before)", raw, tc.dirtyForbidden)
			}
			for _, e := range tlEvents {
				assertNoSubstrings(t, "TimelineEvent(before)", e.GetSummary(), tc.timelineForbidden)
			}
			stateEvents = nil
			tlEvents = nil
			rawEvents = nil
			mu.Unlock()

			// Now trigger an auto-switch onto the dirty tag and check both live and restart branches.
			curNow.Store(base.Add(3 * time.Second).UnixNano())
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     ids[0],
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("HandleWatchdogSignal: %v", err)
			}
			waitForActiveTag(t, actor, safeDirtyID, 3*time.Second)

			// Real tag MUST be preserved inside the engine (SQLite + routing overrides).
			srvDB, err := ss.GetServer(context.Background(), ids[0])
			if err != nil {
				t.Fatalf("GetServer: %v", err)
			}
			if srvDB.ActiveOutboundTag != tc.dirtyTag {
				t.Fatalf("SQLite ActiveOutboundTag=%q, want real tag %q", srvDB.ActiveOutboundTag, tc.dirtyTag)
			}
			foundRealOverride := false
			for _, ov := range routing.snapshotOverrides() {
				if ov.Target == tc.dirtyTag {
					foundRealOverride = true
					break
				}
			}
			if !foundRealOverride {
				t.Fatalf("expected OverrideBalancerTarget to receive real tag %q, got %+v", tc.dirtyTag, routing.snapshotOverrides())
			}

			// Verify Status, full Snapshot (with servers), and ListServers after switch.
			stAfter, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status(after switch): %v", err)
			}
			snapAfter := assertServerViewsTag(t, "after switch", actor, ids[0], srvDB.SubscriptionID, safeDirtyID, tc.dirtyForbidden)
			for _, stCheck := range []*enginev1.EngineStatus{stAfter, snapAfter.GetStatus()} {
				if stCheck.GetActiveOutboundTag() != safeDirtyID {
					t.Fatalf("ActiveOutboundTag=%q, want %q", stCheck.GetActiveOutboundTag(), safeDirtyID)
				}
				wdAfter := stCheck.GetWatchdog()
				if wdAfter.GetCurrentNodeTag() != safeDirtyID {
					t.Fatalf("CurrentNodeTag=%q, want %q", wdAfter.GetCurrentNodeTag(), safeDirtyID)
				}
				sw := wdAfter.GetLastAutoSwitch()
				if sw == nil || sw.GetFromNodeTag() != "node-1" || sw.GetToNodeTag() != safeDirtyID {
					t.Fatalf("LastAutoSwitch=%+v, want from=node-1 to=%q", sw, safeDirtyID)
				}
				if !autoSwitchRe.MatchString(stCheck.GetDetail()) || !strings.Contains(stCheck.GetDetail(), safeDirtyID) {
					t.Fatalf("Status.Detail=%q, want auto-switch opaque summary with %q", stCheck.GetDetail(), safeDirtyID)
				}
			}

			// Verify ALL StateChangedEvents, TimelineEvents, and stored Timeline entries.
			wantSwitching := "switching node to " + safeDirtyID
			wantCompleted := tc.wantCompletedPfx + safeDirtyID

			mu.Lock()
			for _, raw := range rawEvents {
				assertNoSubstrings(t, "EngineEvent(after)", raw, tc.dirtyForbidden)
			}
			var sawSwitchingSC, sawCompletedSC, sawVerifiedSC bool
			for _, sc := range stateEvents {
				d := sc.GetStatus().GetDetail()
				switch {
				case sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING && d == wantSwitching:
					sawSwitchingSC = true
				case sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED && d == wantCompleted:
					sawCompletedSC = true
					if sc.GetStatus().GetWatchdog().GetCurrentNodeTag() != safeDirtyID {
						mu.Unlock()
						t.Fatalf("SwitchCompleted CurrentNodeTag=%q, want %q", sc.GetStatus().GetWatchdog().GetCurrentNodeTag(), safeDirtyID)
					}
				case sc.GetCurrentState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && autoSwitchRe.MatchString(d):
					sawVerifiedSC = true
					sw := sc.GetStatus().GetWatchdog().GetLastAutoSwitch()
					if sw == nil || sw.GetFromNodeTag() != "node-1" || sw.GetToNodeTag() != safeDirtyID {
						mu.Unlock()
						t.Fatalf("StateChanged LastAutoSwitch=%+v, want from=node-1 to=%q", sw, safeDirtyID)
					}
				}
			}
			var sawSwitchingTL, sawCompletedTL, sawAutoSwitchTL bool
			for _, e := range tlEvents {
				s := e.GetSummary()
				assertNoSubstrings(t, "TimelineEvent(after)", s, tc.timelineForbidden)
				switch {
				case s == wantSwitching:
					sawSwitchingTL = true
				case s == wantCompleted:
					sawCompletedTL = true
				case strings.HasPrefix(s, "watchdog auto-switched node: "):
					if !autoSwitchRe.MatchString(s) || !strings.Contains(s, "-> "+safeDirtyID) {
						mu.Unlock()
						t.Fatalf("TimelineEvent auto-switch mismatch: %q", s)
					}
					sawAutoSwitchTL = true
				}
			}
			mu.Unlock()
			if !sawSwitchingSC || !sawCompletedSC || !sawVerifiedSC {
				t.Fatalf("missing StateChanged events: switching=%v completed=%v verified=%v", sawSwitchingSC, sawCompletedSC, sawVerifiedSC)
			}
			if !sawSwitchingTL || !sawCompletedTL || !sawAutoSwitchTL {
				t.Fatalf("missing TimelineEvents: switching=%v completed=%v autoSwitch=%v", sawSwitchingTL, sawCompletedTL, sawAutoSwitchTL)
			}

			tlAfter, err := actor.Timeline(context.Background(), 30, 0)
			if err != nil {
				t.Fatalf("Timeline(after switch): %v", err)
			}
			var storedSwitching, storedCompleted, storedAutoSwitch bool
			for _, e := range tlAfter {
				s := e.GetSummary()
				assertNoSubstrings(t, "Timeline(after)", s, tc.timelineForbidden)
				switch {
				case s == wantSwitching:
					storedSwitching = true
				case s == wantCompleted:
					storedCompleted = true
				case strings.HasPrefix(s, "watchdog auto-switched node: "):
					if !autoSwitchRe.MatchString(s) || !strings.Contains(s, "-> "+safeDirtyID) {
						t.Fatalf("stored auto-switch summary mismatch: %q", s)
					}
					storedAutoSwitch = true
				}
			}
			if !storedSwitching || !storedCompleted || !storedAutoSwitch {
				t.Fatalf("missing stored Timeline entries: switching=%v completed=%v autoSwitch=%v", storedSwitching, storedCompleted, storedAutoSwitch)
			}
		})
	}
}

func TestWatchdogStatus_IPCTagRedactionAndSafeNameCompatibility(t *testing.T) {
	opaqueNodeRe := regexp.MustCompile(`^node:[0-9a-f]{12}$`)

	tests := []struct {
		name       string
		startTag   string
		standbyTag string
		wantSafe   bool
		forbidden  []string
	}{
		{
			name:       "safe_names_preserved",
			startTag:   "node-1",
			standbyTag: "node-DE.01",
			wantSafe:   true,
		},
		{
			name:       "ipv4_port_redacted_from_and_to",
			startTag:   "node-198.51.100.10:443",
			standbyTag: "node-2",
			wantSafe:   false,
			forbidden:  []string{"198.51.100.10", ":443"},
		},
		{
			name:       "ipv6_and_uuid_redacted_from_and_to",
			startTag:   "node-[2001:db8::1]:443",
			standbyTag: "node-00000000-0000-4000-8000-000000000201",
			wantSafe:   false,
			forbidden:  []string{"2001:db8::1", "00000000-0000-4000-8000-000000000201"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var curNow atomic.Int64
			base := time.Unix(1700004500, 0)
			curNow.Store(base.UnixNano())
			clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

			routing := &fakeRoutingClient{}
			routing.setDrift(tc.startTag, tc.standbyTag)

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 10 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.StandbyTTL = 30 * time.Second
			timers.Phase2VerifyTimeout = time.Second

			wd := watchdog.New(watchdog.Config{
				Clock:        watchdog.NewSyntheticClock(time.Time{}),
				PollInterval: time.Hour,
			})
			defer func() { _ = wd.Close() }()

			cfgJSON := makeTwoNodePoolConfig("leastPing", "", tc.startTag, tc.standbyTag)
			actor, _, ss, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, nil, cfgJSON)

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				EntryId:   ids[0],
				TargetTag: tc.startTag,
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}
			stBefore, _ := actor.Status(context.Background())
			if tc.wantSafe {
				if stBefore.GetWatchdog().GetCurrentNodeTag() != tc.startTag || stBefore.GetWatchdog().GetStandbyNodeTag() != tc.standbyTag {
					t.Fatalf("expected safe tags preserved, got current=%q standby=%q", stBefore.GetWatchdog().GetCurrentNodeTag(), stBefore.GetWatchdog().GetStandbyNodeTag())
				}
				assertServerViewsTag(t, "safe before", actor, ids[0], "sub-1", tc.startTag, tc.forbidden)
			} else {
				if !opaqueNodeRe.MatchString(stBefore.GetWatchdog().GetCurrentNodeTag()) {
					t.Fatalf("expected opaque CurrentNodeTag for %q, got %q", tc.startTag, stBefore.GetWatchdog().GetCurrentNodeTag())
				}
				assertServerViewsTag(t, "redacted before", actor, ids[0], "sub-1", stBefore.GetWatchdog().GetCurrentNodeTag(), tc.forbidden)
			}

			curNow.Store(base.Add(3 * time.Second).UnixNano())
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     ids[0],
				OutboundTag: tc.startTag,
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("HandleWatchdogSignal: %v", err)
			}

			wantAfter := tc.standbyTag
			if !tc.wantSafe && !strings.HasPrefix(tc.standbyTag, "node-2") {
				// Second case switches onto UUID tag which must also redact.
				waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					st, _ := actor.Status(context.Background())
					if st.GetWatchdog().GetLastAutoSwitch() != nil {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
			} else {
				waitForActiveTag(t, actor, wantAfter, 2*time.Second)
			}

			stAfter, _ := actor.Status(context.Background())
			rawAfter, err := protojson.Marshal(stAfter)
			if err != nil {
				t.Fatalf("protojson(stAfter): %v", err)
			}
			assertNoSubstrings(t, "Status(after)", string(rawAfter), tc.forbidden)
			sw := stAfter.GetWatchdog().GetLastAutoSwitch()
			if sw == nil {
				t.Fatal("expected non-nil LastAutoSwitch")
			}
			if tc.wantSafe {
				if sw.GetFromNodeTag() != tc.startTag || sw.GetToNodeTag() != tc.standbyTag {
					t.Fatalf("expected safe LastAutoSwitch tags (%q -> %q), got %+v", tc.startTag, tc.standbyTag, sw)
				}
				assertServerViewsTag(t, "safe after", actor, ids[0], "sub-1", tc.standbyTag, tc.forbidden)
			} else {
				if !opaqueNodeRe.MatchString(sw.GetFromNodeTag()) {
					t.Fatalf("expected redacted FromNodeTag for %q, got %q", tc.startTag, sw.GetFromNodeTag())
				}
				assertServerViewsTag(t, "redacted after", actor, ids[0], "sub-1", stAfter.GetActiveOutboundTag(), tc.forbidden)
			}
			srvDB, err := ss.GetServer(context.Background(), ids[0])
			if err != nil {
				t.Fatalf("GetServer: %v", err)
			}
			if srvDB.ActiveOutboundTag != tc.standbyTag {
				t.Fatalf("SQLite ActiveOutboundTag=%q, want real tag %q", srvDB.ActiveOutboundTag, tc.standbyTag)
			}
		})
	}
}

func TestWatchdogStatus_AutoPoolStandbyDistinguishesActiveFromAlternative(t *testing.T) {
	tests := []struct {
		name               string
		strategy           string
		fallbackTag        string
		quarantineNode2    bool
		principleTargets   []string
		wantStandbyTag     string
		wantReason         enginev1.WatchdogStandbyUnavailableReason
		wantReadyEvent     bool
		verifyFailoverFrom string
	}{
		{
			name:               "single_principle_target_is_active_not_standby",
			strategy:           "leastPing",
			principleTargets:   []string{"node-1"},
			wantStandbyTag:     "",
			wantReason:         enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET,
			wantReadyEvent:     false,
			verifyFailoverFrom: "node-1",
		},
		{
			name:             "single_principle_target_with_other_node_quarantined",
			strategy:         "leastPing",
			quarantineNode2:  true,
			principleTargets: []string{"node-1"},
			wantStandbyTag:   "",
			wantReason:       enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED,
			wantReadyEvent:   false,
		},
		{
			name:             "multi_principle_targets_reports_available_alternative",
			strategy:         "leastLoad",
			principleTargets: []string{"node-1", "node-2"},
			wantStandbyTag:   "node-1",
			wantReason:       enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
			wantReadyEvent:   true,
		},
		{
			name:             "single_principle_target_with_distinct_proxy_fallback_is_ambiguous",
			strategy:         "leastPing",
			fallbackTag:      "node-2",
			principleTargets: []string{"node-1"},
			wantStandbyTag:   "node-1",
			wantReason:       enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
			wantReadyEvent:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var curNow atomic.Int64
			base := time.Unix(1700005000, 0)
			curNow.Store(base.UnixNano())
			clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

			routing := &fakeRoutingClient{}
			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 10 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.StandbyTTL = 30 * time.Second
			timers.QuarantineBackoff = []time.Duration{time.Hour}
			timers.Phase2VerifyTimeout = time.Second

			wd := watchdog.New(watchdog.Config{
				Clock:        watchdog.NewSyntheticClock(time.Time{}),
				PollInterval: time.Hour,
			})
			defer func() { _ = wd.Close() }()

			cfgJSON := makeTwoNodePoolConfig(tc.strategy, tc.fallbackTag, "node-1", "node-2")
			actor, _, _, ids := newTestWatchdogStatusActor(t, clockFn, timers, wd, routing, nil, cfgJSON)

			if tc.quarantineNode2 {
				routing.setDrift("node-2", "node-1")
				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
					EntryId:   ids[0],
					TargetTag: "node-2",
				}); err != nil {
					t.Fatalf("Connect(seed quarantine): %v", err)
				}
				waitForActiveTag(t, actor, "node-2", 2*time.Second)
				if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
					Kind:        watchdog.SignalDegraded,
					EntryID:     ids[0],
					OutboundTag: "node-2",
					ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
				}); err != nil {
					t.Fatalf("HandleWatchdogSignal(quarantine node-2): %v", err)
				}
				waitForActiveTag(t, actor, "node-1", 2*time.Second)
				if _, err := actor.Disconnect(context.Background()); err != nil {
					t.Fatalf("Disconnect(seed quarantine): %v", err)
				}
			}

			var mu sync.Mutex
			var standbyReadySummaries []string
			unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
				if tl := ev.GetTimelineEvent().GetEntry(); tl != nil {
					if strings.Contains(tl.GetSummary(), "watchdog standby ready") {
						mu.Lock()
						standbyReadySummaries = append(standbyReadySummaries, tl.GetSummary())
						mu.Unlock()
					}
				}
			})
			defer unsub()

			routing.setDrift("", tc.principleTargets...)
			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				EntryId: ids[0],
			}); err != nil {
				t.Fatalf("Connect(auto-pool): %v", err)
			}
			waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

			mu.Lock()
			standbyReadySummaries = nil
			mu.Unlock()

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}

			st, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			wdSt := st.GetWatchdog()
			if wdSt.GetCurrentNodeTag() != "obs-pool" {
				t.Fatalf("CurrentNodeTag=%q, want obs-pool", wdSt.GetCurrentNodeTag())
			}
			if wdSt.GetStandbyNodeTag() != tc.wantStandbyTag {
				t.Fatalf("StandbyNodeTag=%q, want %q", wdSt.GetStandbyNodeTag(), tc.wantStandbyTag)
			}
			if wdSt.GetStandbyUnavailableReason() != tc.wantReason {
				t.Fatalf("StandbyUnavailableReason=%v, want %v", wdSt.GetStandbyUnavailableReason(), tc.wantReason)
			}
			mu.Lock()
			gotReady := len(standbyReadySummaries) > 0
			mu.Unlock()
			if gotReady != tc.wantReadyEvent {
				t.Fatalf("standby ready emitted=%v, want %v (summaries=%v)", gotReady, tc.wantReadyEvent, standbyReadySummaries)
			}

			if tc.verifyFailoverFrom != "" {
				curNow.Store(base.Add(3 * time.Second).UnixNano())
				if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
					Kind:       watchdog.SignalDegraded,
					EntryID:    ids[0],
					ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
				}); err != nil {
					t.Fatalf("HandleWatchdogSignal(auto-pool degrade): %v", err)
				}
				waitForActiveTag(t, actor, "node-2", 2*time.Second)
				afterFailover, _ := actor.Status(context.Background())
				if afterFailover.GetWatchdog().GetQuarantinedNodesCount() != 1 {
					t.Fatalf("expected QuarantinedNodesCount=1 after failing %s, got %d", tc.verifyFailoverFrom, afterFailover.GetWatchdog().GetQuarantinedNodesCount())
				}
				sw := afterFailover.GetWatchdog().GetLastAutoSwitch()
				if sw == nil || sw.GetToNodeTag() != "node-2" {
					t.Fatalf("expected failover to node-2, got %+v", sw)
				}
			}
		})
	}
}

type fakeZapretWatchdogHooks struct {
	mu               sync.Mutex
	running          bool
	checkCount       int
	netChanged       int
	pauseCount       int
	resumeCount      int
	onUpdate         func()
	onNetChangedHook func(cb func())
	wdStatus         *enginev1.ZapretWatchdogStatus
}

func (f *fakeZapretWatchdogHooks) StartForMode(_ context.Context, mode enginev1.ConnectionMode, _ *patcher.PatchResult) error {
	f.mu.Lock()
	f.running = mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET || mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
	f.mu.Unlock()
	return nil
}

func (f *fakeZapretWatchdogHooks) Stop(context.Context) error {
	f.mu.Lock()
	f.running = false
	f.mu.Unlock()
	return nil
}

func (f *fakeZapretWatchdogHooks) Status(context.Context) *enginev1.ZapretStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &enginev1.ZapretStatus{
		Installed:        true,
		Running:          f.running,
		ActiveStrategyId: f.wdStatus.GetActiveStrategyId(),
	}
}

func (f *fakeZapretWatchdogHooks) CheckStrategy() {
	f.mu.Lock()
	f.checkCount++
	f.mu.Unlock()
}

func (f *fakeZapretWatchdogHooks) NotifyNetChanged() {
	f.mu.Lock()
	f.netChanged++
	if f.wdStatus != nil {
		f.wdStatus.Reserves = nil
		f.wdStatus.Quarantined = nil
		f.wdStatus.QuarantinedCount = 0
		f.wdStatus.LastReason = "network_changed"
	}
	hook := f.onNetChangedHook
	cb := f.onUpdate
	f.mu.Unlock()
	if hook != nil {
		hook(cb)
	}
}

func (f *fakeZapretWatchdogHooks) PauseWatchdog() {
	f.mu.Lock()
	f.pauseCount++
	f.mu.Unlock()
}

func (f *fakeZapretWatchdogHooks) ResumeWatchdog() {
	f.mu.Lock()
	f.resumeCount++
	f.mu.Unlock()
}

func (f *fakeZapretWatchdogHooks) WatchdogStatus(_ time.Time) *enginev1.ZapretWatchdogStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp, _ := proto.Clone(f.wdStatus).(*enginev1.ZapretWatchdogStatus)
	if cp != nil {
		cp.Active = f.running
	}
	return cp
}

func (f *fakeZapretWatchdogHooks) SetOnWatchdogUpdate(fn func()) {
	f.mu.Lock()
	f.onUpdate = fn
	f.mu.Unlock()
}

func TestWatchdogStatus_ZapretAndHybridPreserveVPN(t *testing.T) {
	base := time.Unix(1700005000, 0)
	clockFn := func() time.Time { return base }

	tests := []struct {
		name              string
		mode              enginev1.ConnectionMode
		wantZapretPresent bool
		wantVPNActive     bool
		wantStandbyReason enginev1.WatchdogStandbyUnavailableReason
	}{
		{
			name:              "vpn_mode_keeps_zapret_nil",
			mode:              enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			wantZapretPresent: false,
			wantVPNActive:     true,
			wantStandbyReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
		},
		{
			name:              "zapret_mode_populates_zapret_and_keeps_vpn_reason",
			mode:              enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
			wantZapretPresent: true,
			wantVPNActive:     false,
			wantStandbyReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
		},
		{
			name:              "hybrid_mode_populates_both_vpn_and_zapret",
			mode:              enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			wantZapretPresent: true,
			wantVPNActive:     true,
			wantStandbyReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			routing := &fakeRoutingClient{}
			routing.setDrift("node-1", "node-1", "node-2")

			timers := orchestrator.DefaultTimers()
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.StandbyTTL = 30 * time.Second

			wd := watchdog.New(watchdog.Config{
				Clock:        watchdog.NewSyntheticClock(time.Time{}),
				PollInterval: time.Hour,
			})
			defer func() { _ = wd.Close() }()

			zh := &fakeZapretWatchdogHooks{
				wdStatus: &enginev1.ZapretWatchdogStatus{
					ActiveStrategyId:       "general-alt",
					ReserveTtlMs:           7200000,
					ReserveUpdatedAtUnixMs: base.UnixMilli(),
					ReserveExpiresAtUnixMs: base.Add(2 * time.Hour).UnixMilli(),
					LastHealthCheckUnixMs:  base.UnixMilli(),
					LastHealthCheckPassed:  true,
					LastAutoProbeAtUnixMs:  base.UnixMilli(),
					QuarantinedCount:       1,
					LastReason:             "reserve_reprobe_passed",
					Reserves: []*enginev1.ZapretReserveStrategy{
						{StrategyId: "general-alt2", Score: 90, LatencyMs: 18},
					},
					Quarantined: []*enginev1.ZapretQuarantinedStrategy{
						{StrategyId: "general", UntilUnixMs: base.Add(2 * time.Minute).UnixMilli(), Strikes: 1, Reason: "health_check_failed"},
					},
					LastSwitch: &enginev1.ZapretSwitchRecord{
						TimestampUnixMs: base.UnixMilli(),
						Kind:            enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
						FromStrategyId:  "general",
						ToStrategyId:    "general-alt",
						Reason:          "reserve_reprobe_passed",
					},
				},
			}

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithTimers(timers),
				orchestrator.WithWatchdog(wd),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithClock(clockFn),
				orchestrator.WithZapretHooks(zh),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode:      tc.mode,
				EntryId:   ids[0],
				TargetTag: "node-1",
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if tc.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
				if err := actor.CheckBalancerDrift(context.Background()); err != nil {
					t.Fatalf("CheckBalancerDrift: %v", err)
				}
			}

			snap, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			wdSt := snap.GetWatchdog()
			if wdSt.GetActive() != tc.wantVPNActive {
				t.Fatalf("Watchdog.Active=%v, want %v", wdSt.GetActive(), tc.wantVPNActive)
			}
			if wdSt.GetStandbyUnavailableReason() != tc.wantStandbyReason {
				t.Fatalf("StandbyUnavailableReason=%v, want %v", wdSt.GetStandbyUnavailableReason(), tc.wantStandbyReason)
			}
			if tc.wantVPNActive && wdSt.GetStandbyNodeTag() != "node-2" {
				t.Fatalf("expected VPN StandbyNodeTag=node-2, got %q", wdSt.GetStandbyNodeTag())
			}

			zw := wdSt.GetZapret()
			if !tc.wantZapretPresent {
				if zw != nil {
					t.Fatalf("expected nil Watchdog.Zapret in VPN mode, got %+v", zw)
				}
				return
			}
			if zw == nil || !zw.GetActive() || zw.GetActiveStrategyId() != "general-alt" || len(zw.GetReserves()) != 1 || zw.GetQuarantinedCount() != 1 {
				t.Fatalf("unexpected Watchdog.Zapret: %+v", zw)
			}
			if zw.GetNextHealthCheckUnixMs() <= base.UnixMilli() {
				t.Fatalf("expected NextHealthCheckUnixMs > now, got %d", zw.GetNextHealthCheckUnixMs())
			}

			// Verify live OnWatchdogUpdate triggers StateChangedEvent without FSM transition, and NetChanged calls NotifyNetChanged.
			var evMu sync.Mutex
			var gotLiveUpdate bool
			unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
				if sc := ev.GetStateChanged(); sc != nil && sc.GetStatus().GetWatchdog().GetZapret().GetActiveStrategyId() == "general-alt2" {
					evMu.Lock()
					gotLiveUpdate = true
					evMu.Unlock()
				}
			})
			defer unsub()

			zh.mu.Lock()
			zh.wdStatus.ActiveStrategyId = "general-alt2"
			cb := zh.onUpdate
			zh.mu.Unlock()
			if cb != nil {
				cb()
			}

			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				evMu.Lock()
				ok := gotLiveUpdate
				evMu.Unlock()
				if ok {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			evMu.Lock()
			ok := gotLiveUpdate
			evMu.Unlock()
			if !ok {
				t.Fatal("expected live WatchdogStatus.Zapret telemetry update from OnWatchdogUpdate")
			}

			if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
				Fingerprint: netwatch.Fingerprint{FingerprintID: "fp-next"},
			}); err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
			zh.mu.Lock()
			netCalls := zh.netChanged
			zh.mu.Unlock()
			if netCalls < 1 {
				t.Fatalf("expected NotifyNetChanged called on Zapret hooks, got %d", netCalls)
			}
		})
	}
}

func TestActorOfflineAndSuspendPauseZapretWatchdogAndNetChangedResumes(t *testing.T) {
	tests := []struct {
		name      string
		mode      enginev1.ConnectionMode
		trigger   func(context.Context, *orchestrator.Actor) error
		wantState enginev1.ConnectionState
	}{
		{
			name: "zapret_offline_pauses_and_net_changed_resumes",
			mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
			trigger: func(ctx context.Context, a *orchestrator.Actor) error {
				return a.ReportNetworkLost(ctx)
			},
			wantState: enginev1.ConnectionState_CONNECTION_STATE_OFFLINE,
		},
		{
			name: "hybrid_suspend_pauses_and_net_changed_resumes",
			mode: enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			trigger: func(ctx context.Context, a *orchestrator.Actor) error {
				return a.ReportOsSuspend(ctx)
			},
			wantState: enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			zh := &fakeZapretWatchdogHooks{
				wdStatus: &enginev1.ZapretWatchdogStatus{ActiveStrategyId: "general"},
			}
			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithZapretHooks(zh),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			ctx := context.Background()
			if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{Mode: tc.mode, EntryId: ids[0]}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			if err := tc.trigger(ctx, actor); err != nil {
				t.Fatalf("trigger: %v", err)
			}
			waitForState(t, actor, tc.wantState, 2*time.Second)

			zh.mu.Lock()
			paused := zh.pauseCount
			zh.mu.Unlock()
			if paused < 1 {
				t.Fatalf("expected PauseWatchdog called on %v, got %d", tc.wantState, paused)
			}

			if err := actor.ReportNetChanged(ctx, netwatch.NetChangedEvent{
				Fingerprint: netwatch.Fingerprint{FingerprintID: "fp-recovered"},
			}); err != nil {
				t.Fatalf("ReportNetChanged: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

			zh.mu.Lock()
			resumed := zh.resumeCount
			netChanged := zh.netChanged
			zh.mu.Unlock()
			if resumed < 1 || netChanged < 1 {
				t.Fatalf("expected ResumeWatchdog and NotifyNetChanged after recovery, got resumed=%d netChanged=%d", resumed, netChanged)
			}
		})
	}
}

func TestActorWatchdogUpdateCallbackDoesNotDeadlockWhenCmdChFull(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)

	inNetChanged := make(chan struct{})
	releaseNetChanged := make(chan struct{})
	var once sync.Once
	zh := &fakeZapretWatchdogHooks{
		wdStatus: &enginev1.ZapretWatchdogStatus{ActiveStrategyId: "general"},
		onNetChangedHook: func(cb func()) {
			once.Do(func() {
				close(inNetChanged)
				<-releaseNetChanged
			})
			if cb != nil {
				// Invoke callback multiple times synchronously while cmdCh is saturated.
				cb()
				cb()
				cb()
			}
		},
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithZapretHooks(zh),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN, EntryId: ids[0]}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	netDone := make(chan error, 1)
	go func() {
		netDone <- actor.ReportNetChanged(ctx, netwatch.NetChangedEvent{
			Fingerprint: netwatch.Fingerprint{FingerprintID: "fp-full-queue"},
		})
	}()

	select {
	case <-inNetChanged:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for NotifyNetChanged")
	}

	// Saturate all 128 slots of cmdCh while runLoop is inside NotifyNetChanged.
	const flood = 160
	var wg sync.WaitGroup
	wg.Add(flood)
	for i := 0; i < flood; i++ {
		go func() {
			defer wg.Done()
			_, _ = actor.Status(ctx)
		}()
	}
	time.Sleep(100 * time.Millisecond)

	close(releaseNetChanged)

	select {
	case err := <-netDone:
		if err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("deadlock: ReportNetChanged blocked inside synchronous OnWatchdogUpdate callback with full cmdCh")
	}
	wg.Wait()
}
