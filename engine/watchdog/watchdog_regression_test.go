package watchdog

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"google.golang.org/protobuf/encoding/protowire"
)

func TestDetector_Stall16KB_NonConsecutiveSamplesResetHysteresis(t *testing.T) {
	det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)

	// Baseline at t=0.
	det.EvaluateSample(0, CounterSnapshot{ActiveTag: "proxy"})
	// Initial handshake downloads 16 KiB at t=1s, uplink 1 KiB.
	det.EvaluateSample(1*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 1024, Downlink: 16384},
	})
	// Uplink climbs > 1 KiB over the next 9s with zero downlink -> first 16 KiB stall match at t=10s.
	dec1 := det.EvaluateSample(10*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 3072, Downlink: 16384},
	})
	if dec1.Action != ActionNone || dec1.Confirmations != 1 {
		t.Fatalf("expected 1/2 pending stall confirmation at t=10s, got action=%s conf=%d detail=%q", dec1.Action, dec1.Confirmations, dec1.Detail)
	}

	// Uplink pauses for 10s (still zero downlink): at t=20s, winUp == 0 <= 1024, so stall window does NOT match.
	decQuiet := det.EvaluateSample(20*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 3072, Downlink: 16384},
	})
	if decQuiet.Action != ActionNone {
		t.Fatalf("expected ActionNone during quiet poll, got %s", decQuiet.Action)
	}

	// New unrelated uplink burst at t=29s (epochAge=29s < 60s, epochDown=16384):
	// MUST restart hysteresis at 1/2, not fire on a non-consecutive confirmation.
	dec2 := det.EvaluateSample(29*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 5120, Downlink: 16384},
	})
	if dec2.Action != ActionNone || dec2.Confirmations != 1 {
		t.Fatalf("non-consecutive stall sample must reset hysteresis to 1/2, got action=%s conf=%d reason=%v", dec2.Action, dec2.Confirmations, dec2.ReasonCode)
	}

	// Immediately consecutive matching sample at t=30s -> confirms 2/2 and emits NODE_STALL_16KB.
	dec3 := det.EvaluateSample(30*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 7168, Downlink: 16384},
	})
	if dec3.Action != ActionEmitDegraded || dec3.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || dec3.Confirmations != 2 {
		t.Fatalf("expected consecutive 2/2 NODE_STALL_16KB, got action=%s reason=%v conf=%d", dec3.Action, dec3.ReasonCode, dec3.Confirmations)
	}
}

func TestDetector_IdleCanaryPreservesDeadPipeConfirmationsAcrossQuietTicks(t *testing.T) {
	det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)
	det.EvaluateSample(0, CounterSnapshot{ActiveTag: "proxy"})

	// First idle canary at t=45s fails HEAD while direct internet is alive -> 1/2 dead-pipe.
	c1 := det.EvaluateSample(45*time.Second, CounterSnapshot{ActiveTag: "proxy"})
	if c1.Action != ActionProbeCanary {
		t.Fatalf("expected canary probe at t=45s, got %s", c1.Action)
	}
	p1 := det.RecordProbeOutcome(45*time.Second, false, true)
	if p1.Action != ActionNone || p1.Confirmations != 1 {
		t.Fatalf("expected 1/2 dead-pipe confirmation, got action=%s conf=%d", p1.Action, p1.Confirmations)
	}

	// Intermediate quiet ticks must NOT wipe deadPipeConfirmations.
	for sec := int64(50); sec < 90; sec += 10 {
		q := det.EvaluateSample(time.Duration(sec)*time.Second, CounterSnapshot{ActiveTag: "proxy"})
		if q.Action != ActionNone {
			t.Fatalf("expected ActionNone at t=%ds, got %s", sec, q.Action)
		}
	}

	// Second idle canary at t=90s fails HEAD -> 2/2 DEAD_PIPE.
	c2 := det.EvaluateSample(90*time.Second, CounterSnapshot{ActiveTag: "proxy"})
	if c2.Action != ActionProbeCanary {
		t.Fatalf("expected canary probe at t=90s, got %s", c2.Action)
	}
	p2 := det.RecordProbeOutcome(90*time.Second, false, true)
	if p2.Action != ActionEmitDegraded || p2.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("expected 2/2 DEAD_PIPE after quiet ticks, got action=%s reason=%v", p2.Action, p2.ReasonCode)
	}
}

func TestDetector_CounterReset_ResetsEpochAndConfirmations(t *testing.T) {
	det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)
	det.EvaluateSample(0, CounterSnapshot{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 1000, Downlink: 50000}})
	det.EvaluateSample(70*time.Second, CounterSnapshot{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 5000, Downlink: 50000}})

	// Accumulate a 1/2 dead-pipe confirmation on the old epoch (at t=70s > 60s).
	p1 := det.RecordProbeOutcome(70*time.Second, false, true)
	if p1.Confirmations != 1 {
		t.Fatalf("expected 1/2 dead-pipe confirmation before reset, got %d", p1.Confirmations)
	}

	// Simulate Xray core restart: counters drop below previous values at t=80s.
	resetDec := det.EvaluateSample(80*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 0, Downlink: 0},
	})
	if resetDec.EpochAge != 0 {
		t.Fatalf("expected EpochAge=0 on counter reset, got %s", resetDec.EpochAge)
	}

	// Stale deadPipeConfirmations must have been cleared by counter reset.
	pAfterReset := det.RecordProbeOutcome(80*time.Second, false, true)
	if pAfterReset.Action != ActionNone || pAfterReset.Confirmations != 1 {
		t.Fatalf("expected cleared confirmations (1/2) after counter reset, got action=%s conf=%d", pAfterReset.Action, pAfterReset.Confirmations)
	}

	// Verify 16 KiB stall detection works on the new epoch (epochAge < 60s even though now > 80s).
	det.EvaluateSample(81*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 1024, Downlink: 16384},
	})
	s1 := det.EvaluateSample(90*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 3072, Downlink: 16384},
	})
	if s1.Action != ActionNone || s1.Confirmations != 1 {
		t.Fatalf("expected 1/2 stall on new epoch after counter reset, got action=%s conf=%d detail=%q", s1.Action, s1.Confirmations, s1.Detail)
	}
	s2 := det.EvaluateSample(91*time.Second, CounterSnapshot{
		ActiveTag: "proxy",
		Active:    TrafficCounters{Uplink: 5120, Downlink: 16384},
	})
	if s2.Action != ActionEmitDegraded || s2.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected 2/2 NODE_STALL_16KB on new epoch after counter reset, got action=%s reason=%v", s2.Action, s2.ReasonCode)
	}
}

type stubProber struct {
	verifyFn   func(ctx context.Context, target Phase2Target) Phase2Result
	headFn     func(ctx context.Context, ep ProbeEndpoint, headURL string) error
	locationFn func(ctx context.Context, ep ProbeEndpoint, locationURL string) (GeoResult, error)
}

func (s *stubProber) VerifyPhase2(ctx context.Context, target Phase2Target) Phase2Result {
	if s.verifyFn != nil {
		return s.verifyFn(ctx, target)
	}
	return Phase2Result{Passed: true}
}

func (s *stubProber) ProbeHead(ctx context.Context, ep ProbeEndpoint, headURL string) error {
	if s.headFn != nil {
		return s.headFn(ctx, ep, headURL)
	}
	return nil
}

func (s *stubProber) FetchLocation(ctx context.Context, ep ProbeEndpoint, locationURL string) (GeoResult, error) {
	if s.locationFn != nil {
		return s.locationFn(ctx, ep, locationURL)
	}
	return GeoResult{}, nil
}

type scriptedStats struct {
	snaps []CounterSnapshot
	idx   int
}

func (s *scriptedStats) PollOutbound(_ context.Context, activeTag, _ string) (CounterSnapshot, error) {
	if s.idx >= len(s.snaps) {
		return CounterSnapshot{ActiveTag: activeTag}, nil
	}
	snap := s.snaps[s.idx]
	s.idx++
	return snap, nil
}

func TestWatchdog_Step_CanceledContextDuringProbes_NoSpuriousNetDown(t *testing.T) {
	t.Run("canceled_during_head_probe", func(t *testing.T) {
		clk := NewSyntheticClock(time.Time{})
		var directCalled atomic.Int32
		var cancelStep context.CancelFunc

		wd := New(Config{
			Clock: clk,
			Prober: &stubProber{
				headFn: func(ctx context.Context, _ ProbeEndpoint, _ string) error {
					cancelStep()
					return ctx.Err()
				},
			},
			DirectProber: DirectProberFunc(func(ctx context.Context) (bool, error) {
				directCalled.Add(1)
				return false, ctx.Err()
			}),
		})
		defer func() { _ = wd.Close() }()

		stats := &scriptedStats{
			snaps: []CounterSnapshot{
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 4096, Downlink: 0}},
			},
		}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-cancel-head",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19001},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}

		// Baseline at t=0.
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("baseline Step: %v", err)
		}
		clk.Advance(10 * time.Second)

		stepCtx, cancel := context.WithCancel(context.Background())
		cancelStep = cancel
		_, err := wd.Step(stepCtx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled from Step, got %v", err)
		}
		if directCalled.Load() != 0 {
			t.Fatalf("DirectProber should not be called after ctx canceled during ProbeHead")
		}
		drainAndAssertNoFailureSignals(t, wd)
	})

	t.Run("canceled_during_direct_probe", func(t *testing.T) {
		clk := NewSyntheticClock(time.Time{})
		var cancelStep context.CancelFunc

		wd := New(Config{
			Clock: clk,
			Prober: &stubProber{
				headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
					return errors.New("head failed")
				},
			},
			DirectProber: DirectProberFunc(func(ctx context.Context) (bool, error) {
				cancelStep()
				return false, ctx.Err()
			}),
		})
		defer func() { _ = wd.Close() }()

		stats := &scriptedStats{
			snaps: []CounterSnapshot{
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 4096, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 8192, Downlink: 0}},
			},
		}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-cancel-direct",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19002},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}

		// Baseline at t=0.
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("baseline Step: %v", err)
		}

		// Two consecutive canceled probes must never accumulate into NET_DOWN.
		for range 2 {
			clk.Advance(10 * time.Second)
			stepCtx, cancel := context.WithCancel(context.Background())
			cancelStep = cancel
			_, err := wd.Step(stepCtx)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled from Step, got %v", err)
			}
		}
		drainAndAssertNoFailureSignals(t, wd)
	})
}

func drainAndAssertNoFailureSignals(t *testing.T, wd *Watchdog) {
	t.Helper()
	for {
		select {
		case sig := <-wd.Signals():
			if sig.Kind == SignalNetDown || sig.Kind == SignalDegraded {
				t.Fatalf("unexpected failure signal emitted on canceled context: %+v", sig)
			}
		default:
			return
		}
	}
}

func TestWatchdog_Close_CancelsInFlightAsyncLocationPromptly(t *testing.T) {
	locStarted := make(chan struct{})
	locCanceled := make(chan error, 1)

	wd := New(Config{
		Clock: NewSyntheticClock(time.Time{}),
		Prober: &stubProber{
			verifyFn: func(_ context.Context, _ Phase2Target) Phase2Result {
				return Phase2Result{Passed: true, Detail: "ok"}
			},
			locationFn: func(ctx context.Context, _ ProbeEndpoint, _ string) (GeoResult, error) {
				close(locStarted)
				<-ctx.Done()
				locCanceled <- ctx.Err()
				return GeoResult{}, ctx.Err()
			},
		},
	})

	res := wd.VerifyPhase2(context.Background(), Phase2Target{
		EntryID: "entry-close-geo",
		Endpoint: ProbeEndpoint{
			Host: "127.0.0.1",
			Port: 19003,
		},
	})
	if !res.Passed {
		t.Fatalf("expected Phase2 to pass")
	}

	select {
	case <-locStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async FetchLocation to start")
	}

	start := time.Now()
	if err := wd.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed > 1*time.Second {
		t.Fatalf("Watchdog.Close blocked for %s waiting on stalled locationUrl", elapsed)
	}

	select {
	case err := <-locCanceled:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected FetchLocation ctx to be canceled, got %v", err)
		}
	default:
		t.Fatal("FetchLocation did not observe cancellation")
	}

	// Idempotent Close and VerifyPhase2 after Close must not panic or hang.
	if err := wd.Close(); err != nil {
		t.Fatalf("second Close returned error: %v", err)
	}
	_ = wd.VerifyPhase2(context.Background(), Phase2Target{
		EntryID:  "entry-after-close",
		Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19003},
	})
}

func TestGRPCStatsClient_MalformedHighBitFrameLength_NoPanic(t *testing.T) {
	payloads := [][]byte{
		{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x01},
		{0x00, 0x80, 0x00, 0x00, 0x00, 0x01},
	}

	for _, raw := range payloads {
		frame := raw
		protocols := new(http.Protocols)
		protocols.SetUnencryptedHTTP2(true)
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(frame)
		}))
		srv.Config.Protocols = protocols
		srv.Start()

		client := NewGRPCStatsClient(0, nil)
		client.BaseURL = srv.URL
		_, err := client.PollOutbound(context.Background(), "proxy", "direct")
		srv.Close()

		if err == nil {
			t.Fatalf("expected error for malformed high-bit gRPC frame %x, got nil", frame)
		}
	}
}

type trackingStatsSource struct {
	polls      atomic.Int64
	afterMark  atomic.Int64
	mark       *atomic.Bool
	notifyAt   int64
	notifyCh   chan struct{}
	notifyOnce sync.Once
}

func (s *trackingStatsSource) PollOutbound(_ context.Context, activeTag, _ string) (CounterSnapshot, error) {
	n := s.polls.Add(1)
	if s.mark != nil && s.mark.Load() {
		s.afterMark.Add(1)
	}
	if s.notifyCh != nil && s.notifyAt > 0 && n >= s.notifyAt {
		s.notifyOnce.Do(func() { close(s.notifyCh) })
	}
	return CounterSnapshot{
		ActiveTag: activeTag,
		Active:    TrafficCounters{Uplink: 100, Downlink: 200},
	}, nil
}

func TestWatchdog_ConcurrentStartSession_StopsOldLoopAndPreventsCrossPolling(t *testing.T) {
	wd := New(Config{
		Clock:        NewRealClock(),
		PollInterval: 2 * time.Millisecond,
	})
	defer func() { _ = wd.Close() }()

	var finalStarted atomic.Bool
	const workers = 16
	const iters = 3
	sources := make([]*trackingStatsSource, workers*iters)
	for i := range sources {
		sources[i] = &trackingStatsSource{mark: &finalStarted}
	}

	var wg sync.WaitGroup
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				src := sources[gid*iters+i]
				_ = wd.StartSession(context.Background(), SessionConfig{
					EntryID:       "entry-race",
					OutboundTag:   "node-old",
					Ports:         patcher.AllocatedPorts{ProbePort: 19002},
					StatsOverride: src,
					PollInterval:  2 * time.Millisecond,
				})
				if i%2 == 1 {
					wd.StopSession()
				}
			}
		}(g)
	}
	wg.Wait()

	finalSrc := &trackingStatsSource{
		notifyAt: 5,
		notifyCh: make(chan struct{}),
	}
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-final",
		OutboundTag:   "node-final",
		Ports:         patcher.AllocatedPorts{ProbePort: 19002},
		StatsOverride: finalSrc,
		PollInterval:  2 * time.Millisecond,
	}); err != nil {
		t.Fatalf("final StartSession: %v", err)
	}
	finalStarted.Store(true)

	select {
	case <-finalSrc.notifyCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected final session to poll >= 5 times, got %d", finalSrc.polls.Load())
	}
	for idx, src := range sources {
		if got := src.afterMark.Load(); got != 0 {
			t.Fatalf("old session[%d] loop continued polling %d times after final StartSession returned", idx, got)
		}
	}
}

// R17: 16 KiB epochDown received on node A must NOT prove a 16 KiB stall on node B
// when only node B has uplink in the window; Detector must bind bytes per-node or fall back to HEAD probe.
func TestDetector_R17_Pool16KBOnNodeA_DoesNotTriggerStallOnNodeBWithUplink(t *testing.T) {
	t.Run("node_a_16kb_does_not_stall_node_b", func(t *testing.T) {
		det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)

		// Baseline at t=0.
		det.EvaluateSample(0, CounterSnapshot{
			ActiveTag: "pool",
			Nodes: map[string]TrafficCounters{
				"a": {},
				"b": {},
			},
		})

		// At t=1s: node A receives 16 KiB downlink; node B is untouched.
		det.EvaluateSample(1*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 512, Downlink: 16384},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 512, Downlink: 16384},
				"b": {},
			},
		})

		// At t=10s and t=11s: node A is idle, while node B sends >1 KiB uplink with 0 downlink of its own.
		// Pool epochDown is 16384 (from A), but B's epochDown is 0 -> MUST run HEAD probe, NOT emit 16KB stall on B.
		for _, sec := range []time.Duration{10 * time.Second, 11 * time.Second} {
			upB := uint64(4096)
			if sec == 11*time.Second {
				upB = 8192
			}
			dec := det.EvaluateSample(sec, CounterSnapshot{
				ActiveTag: "pool",
				Active:    TrafficCounters{Uplink: 512 + upB, Downlink: 16384},
				Nodes: map[string]TrafficCounters{
					"a": {Uplink: 512, Downlink: 16384},
					"b": {Uplink: upB, Downlink: 0},
				},
			})
			if dec.Action == ActionEmitDegraded || dec.ReasonCode == enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
				t.Fatalf("at %s: 16 KiB epochDown on node A must NOT trigger 16KB stall on node B; got %+v", sec, dec)
			}
			if dec.Action != ActionProbeDeadPipe || dec.NodeTag != "b" {
				t.Fatalf("at %s: expected ActionProbeDeadPipe attributed to node b, got %+v", sec, dec)
			}
		}
	})

	t.Run("node_b_own_16kb_still_triggers_stall_even_if_node_a_had_prior_traffic", func(t *testing.T) {
		det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)

		det.EvaluateSample(0, CounterSnapshot{
			ActiveTag: "pool",
			Nodes: map[string]TrafficCounters{
				"a": {},
				"b": {},
			},
		})

		// Node A had 100 KiB normal traffic; node B received 16 KiB handshake downlink.
		det.EvaluateSample(1*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 2048, Downlink: 116384},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 1024, Downlink: 100000},
				"b": {Uplink: 1024, Downlink: 16384},
			},
		})

		dec1 := det.EvaluateSample(10*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 5120, Downlink: 116384},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 1024, Downlink: 100000},
				"b": {Uplink: 4096, Downlink: 16384},
			},
		})
		if dec1.Action != ActionNone || dec1.Confirmations != 1 || dec1.NodeTag != "b" {
			t.Fatalf("expected 1/2 pending 16KB stall on node b, got %+v", dec1)
		}

		dec2 := det.EvaluateSample(11*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 9216, Downlink: 116384},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 1024, Downlink: 100000},
				"b": {Uplink: 8192, Downlink: 16384},
			},
		})
		if dec2.Action != ActionEmitDegraded || dec2.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || dec2.NodeTag != "b" {
			t.Fatalf("expected confirmed 16KB stall on node b, got %+v", dec2)
		}
	})
}

func TestDetector_R17_NodeSwitchAtoB_ResetsStallAndDeadPipeConfirmations(t *testing.T) {
	t.Run("stall_confirmations_reset_on_a_to_b", func(t *testing.T) {
		det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)
		det.EvaluateSample(0, CounterSnapshot{
			ActiveTag: "pool",
			Nodes:     map[string]TrafficCounters{"a": {}, "b": {}},
		})
		det.EvaluateSample(1*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 1024, Downlink: 32768},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 512, Downlink: 16384},
				"b": {Uplink: 512, Downlink: 16384},
			},
		})
		det.EvaluateSample(2*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 4608, Downlink: 32768},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 16384},
				"b": {Uplink: 512, Downlink: 16384},
			},
		})

		// t=10s: ref=t=1s -> only A grew -> 1/2 pending 16KB stall on A.
		d1 := det.EvaluateSample(10*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 4608, Downlink: 32768},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 16384},
				"b": {Uplink: 512, Downlink: 16384},
			},
		})
		if d1.Action != ActionNone || d1.Confirmations != 1 || d1.NodeTag != "a" {
			t.Fatalf("expected 1/2 stall on a, got %+v", d1)
		}

		// t=11s: ref=t=2s -> only B grew -> MUST reset streak and report 1/2 on B, NOT 2/2 EmitDegraded!
		d2 := det.EvaluateSample(11*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 8192, Downlink: 32768},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 16384},
				"b": {Uplink: 4096, Downlink: 16384},
			},
		})
		if d2.Action != ActionNone || d2.Confirmations != 1 || d2.NodeTag != "b" {
			t.Fatalf("expected reset to 1/2 stall on b, got %+v", d2)
		}

		// t=12s: ref=t=2s -> B still sole sender -> now 2/2 stall confirmed on B.
		d3 := det.EvaluateSample(12*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 12288, Downlink: 32768},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 16384},
				"b": {Uplink: 8192, Downlink: 16384},
			},
		})
		if d3.Action != ActionEmitDegraded || d3.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || d3.NodeTag != "b" {
			t.Fatalf("expected 2/2 stall on b, got %+v", d3)
		}
	})

	t.Run("dead_pipe_confirmations_reset_on_a_to_b", func(t *testing.T) {
		det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)
		det.EvaluateSample(0, CounterSnapshot{
			ActiveTag: "pool",
			Nodes:     map[string]TrafficCounters{"a": {}, "b": {}},
		})
		det.EvaluateSample(1*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 1024, Downlink: 131072},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 512, Downlink: 65536},
				"b": {Uplink: 512, Downlink: 65536},
			},
		})

		// t=10s: only A grew -> dead-pipe probe on A -> 1/2.
		s1 := det.EvaluateSample(10*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 4608, Downlink: 131072},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 65536},
				"b": {Uplink: 512, Downlink: 65536},
			},
		})
		if s1.Action != ActionProbeDeadPipe || s1.NodeTag != "a" {
			t.Fatalf("expected ActionProbeDeadPipe on a, got %+v", s1)
		}
		p1 := det.RecordProbeOutcome(10*time.Second, false, true)
		if p1.Action != ActionNone || p1.Confirmations != 1 || p1.NodeTag != "a" {
			t.Fatalf("expected 1/2 dead-pipe on a, got %+v", p1)
		}

		// t=20s: ref=t=10s -> only B grew -> MUST reset streak and report 1/2 on B, NOT 2/2 DEAD_PIPE!
		s2 := det.EvaluateSample(20*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 8192, Downlink: 131072},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 65536},
				"b": {Uplink: 4096, Downlink: 65536},
			},
		})
		if s2.Action != ActionProbeDeadPipe || s2.NodeTag != "b" {
			t.Fatalf("expected ActionProbeDeadPipe on b, got %+v", s2)
		}
		p2 := det.RecordProbeOutcome(20*time.Second, false, true)
		if p2.Action != ActionNone || p2.Confirmations != 1 || p2.NodeTag != "b" {
			t.Fatalf("expected reset to 1/2 dead-pipe on b, got %+v", p2)
		}

		// t=21s: B fails a 2nd probe -> 2/2 DEAD_PIPE confirmed on B.
		s3 := det.EvaluateSample(21*time.Second, CounterSnapshot{
			ActiveTag: "pool",
			Active:    TrafficCounters{Uplink: 12288, Downlink: 131072},
			Nodes: map[string]TrafficCounters{
				"a": {Uplink: 4096, Downlink: 65536},
				"b": {Uplink: 8192, Downlink: 65536},
			},
		})
		if s3.Action != ActionProbeDeadPipe || s3.NodeTag != "b" {
			t.Fatalf("expected 2nd ActionProbeDeadPipe on b, got %+v", s3)
		}
		p3 := det.RecordProbeOutcome(21*time.Second, false, true)
		if p3.Action != ActionEmitDegraded || p3.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE || p3.Confirmations != 2 || p3.NodeTag != "b" {
			t.Fatalf("expected 2/2 DEAD_PIPE on b, got %+v", p3)
		}
	})
}

// R29: NotifyNetChanged must discard any in-flight HEAD/direct probe outcome from the previous network epoch.
func TestR29_NotifyNetChangedDiscardsInFlightHeadAndDirectProbe(t *testing.T) {
	t.Run("net_changed_during_head_skips_direct_and_discards_head", func(t *testing.T) {
		clk := NewSyntheticClock(time.Time{})
		var directCalls atomic.Int32
		var wd *Watchdog

		wd = New(Config{
			Clock: clk,
			Prober: &stubProber{
				headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
					wd.NotifyNetChanged(30 * time.Second)
					return errors.New("old network head failed")
				},
			},
			DirectProber: DirectProberFunc(func(_ context.Context) (bool, error) {
				directCalls.Add(1)
				return false, errors.New("old network direct failed")
			}),
		})
		defer func() { _ = wd.Close() }()

		stats := &scriptedStats{
			snaps: []CounterSnapshot{
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 4096, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 8192, Downlink: 0}},
			},
		}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-r29-head",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19011},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("baseline Step: %v", err)
		}

		// Accumulate 1/2 dead-pipe confirmation before NetChanged.
		clk.Advance(10 * time.Second)
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("Step with NotifyNetChanged during ProbeHead: %v", err)
		}
		if dec.Action != ActionNone || dec.Confirmations != 0 {
			t.Fatalf("R29: expected discarded stale probe outcome (ActionNone, conf=0), got %+v", dec)
		}
		if directCalls.Load() != 0 {
			t.Fatalf("R29: expected ProbeDirectInternet skipped after NotifyNetChanged during ProbeHead, got %d", directCalls.Load())
		}
		drainAndAssertNoFailureSignals(t, wd)
	})

	t.Run("net_changed_during_direct_discards_probe_outcome", func(t *testing.T) {
		clk := NewSyntheticClock(time.Time{})
		var wd *Watchdog

		wd = New(Config{
			Clock: clk,
			Prober: &stubProber{
				headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
					return errors.New("old network head failed")
				},
			},
			DirectProber: DirectProberFunc(func(_ context.Context) (bool, error) {
				wd.NotifyNetChanged(30 * time.Second)
				return false, errors.New("old network direct failed")
			}),
		})
		defer func() { _ = wd.Close() }()

		stats := &scriptedStats{
			snaps: []CounterSnapshot{
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 4096, Downlink: 0}},
			},
		}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-r29-direct",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19012},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("baseline Step: %v", err)
		}

		clk.Advance(10 * time.Second)
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("Step with NotifyNetChanged during ProbeDirectInternet: %v", err)
		}
		if dec.Action != ActionNone || dec.Confirmations != 0 {
			t.Fatalf("R29: expected discarded stale direct outcome (ActionNone, conf=0), got %+v", dec)
		}
		drainAndAssertNoFailureSignals(t, wd)
	})
}

// R29: Signals emitted by Watchdog carry the session's NetEpoch so consumers can reject delayed signals after NotifyNetChanged.
func TestR29_SignalCarriesNetEpochAcrossNotifyNetChanged(t *testing.T) {
	clk := NewSyntheticClock(time.Time{})
	wd := New(Config{
		Clock: clk,
		Prober: &stubProber{
			headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
				return errors.New("head failed")
			},
		},
		DirectProber: DirectProberFunc(func(_ context.Context) (bool, error) {
			return false, errors.New("direct failed")
		}),
	})
	defer func() { _ = wd.Close() }()

	stats := &scriptedStats{
		snaps: []CounterSnapshot{
			{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
			{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 4096, Downlink: 0}},
			{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 8192, Downlink: 0}},
		},
	}
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-r29-epoch",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19013},
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	initialEpoch := wd.ActiveNetEpoch()
	if initialEpoch == 0 {
		t.Fatal("expected non-zero initial ActiveNetEpoch")
	}

	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("baseline Step: %v", err)
	}
	clk.Advance(10 * time.Second)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("probe 1 Step: %v", err)
	}
	clk.Advance(10 * time.Second)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("probe 2 Step: %v", err)
	}

	var gotNetDown *Signal
	for {
		select {
		case s := <-wd.Signals():
			if s.Kind == SignalNetDown {
				cp := s
				gotNetDown = &cp
			}
		default:
			goto checked
		}
	}
checked:
	if gotNetDown == nil || gotNetDown.NetEpoch != initialEpoch {
		t.Fatalf("R29: expected SignalNetDown with NetEpoch=%d, got %+v", initialEpoch, gotNetDown)
	}
	wd.NotifyNetChanged(30 * time.Second)
	if wd.ActiveNetEpoch() <= initialEpoch {
		t.Fatalf("R29: expected ActiveNetEpoch incremented on NotifyNetChanged, got %d <= %d", wd.ActiveNetEpoch(), initialEpoch)
	}
}

// R30: VerifyPhase2 must not emit SignalPhase2Verified/SignalDegraded after NotifyNetChanged or ctx cancellation.
func TestR30_VerifyPhase2RespectsNetEpochAndCancellation(t *testing.T) {
	t.Run("notify_net_changed_suppresses_stale_verify_phase2_signal", func(t *testing.T) {
		for _, passed := range []bool{false, true} {
			started := make(chan struct{})
			release := make(chan struct{})
			wd := New(Config{
				Clock: NewSyntheticClock(time.Time{}),
				Prober: &stubProber{
					verifyFn: func(_ context.Context, _ Phase2Target) Phase2Result {
						close(started)
						<-release
						if passed {
							return Phase2Result{Passed: true, LatencyMs: 12, Detail: "ok"}
						}
						return Phase2Result{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, Detail: "fail"}
					},
					locationFn: func(ctx context.Context, _ ProbeEndpoint, _ string) (GeoResult, error) {
						select {
						case <-release:
						case <-ctx.Done():
							return GeoResult{}, ctx.Err()
						}
						return GeoResult{ExitIP: "1.2.3.4", CountryCode: "DE"}, nil
					},
				},
			})
			if err := wd.StartSession(context.Background(), SessionConfig{
				EntryID:     "entry-r30-net",
				OutboundTag: "proxy",
				Ports:       patcher.AllocatedPorts{ProbePort: 19014},
				DisableLoop: true,
			}); err != nil {
				t.Fatalf("StartSession: %v", err)
			}

			done := make(chan Phase2Result, 1)
			go func() {
				done <- wd.VerifyPhase2(context.Background(), Phase2Target{
					EntryID:  "entry-r30-net",
					Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19014},
				})
			}()

			<-started
			wd.NotifyNetChanged(30 * time.Second)
			close(release)
			<-done
			wd.WaitAsyncGeo()

			select {
			case sig := <-wd.Signals():
				t.Fatalf("R30: unexpected signal after NotifyNetChanged (passed=%v): %+v", passed, sig)
			default:
			}
			_ = wd.Close()
		}
	})

	t.Run("cancelled_verify_phase2_ctx_suppresses_signal", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		wd := New(Config{
			Clock: NewSyntheticClock(time.Time{}),
			Prober: &stubProber{
				verifyFn: func(_ context.Context, _ Phase2Target) Phase2Result {
					cancel()
					return Phase2Result{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, Detail: "canceled"}
				},
				locationFn: func(_ context.Context, _ ProbeEndpoint, _ string) (GeoResult, error) {
					return GeoResult{}, errors.New("skip")
				},
			},
		})
		defer func() { _ = wd.Close() }()

		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:     "entry-r30-cancel",
			OutboundTag: "proxy",
			Ports:       patcher.AllocatedPorts{ProbePort: 19015},
			DisableLoop: true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		_ = wd.VerifyPhase2(ctx, Phase2Target{
			EntryID:  "entry-r30-cancel",
			Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19015},
		})
		wd.WaitAsyncGeo()

		select {
		case sig := <-wd.Signals():
			t.Fatalf("R30: unexpected signal when VerifyPhase2 ctx was cancelled: %+v", sig)
		default:
		}
	})
}

// R42: GRPCStatsClient.getStat must require Grpc-Status: 0, a single frame with exact body length,
// and matching Stat.name while allowing valid proto3 zero values.
func TestR42_GRPCGetStatsRejectsMissingStatusExtraFrameAndWrongName(t *testing.T) {
	encodeStatFrame := func(name string, value int64, includeName, includeValue bool) []byte {
		var stat []byte
		if includeName {
			stat = protowire.AppendTag(stat, 1, protowire.BytesType)
			stat = protowire.AppendString(stat, name)
		}
		if includeValue {
			stat = protowire.AppendTag(stat, 2, protowire.VarintType)
			stat = protowire.AppendVarint(stat, uint64(value))
		}
		var resp []byte
		resp = protowire.AppendTag(resp, 1, protowire.BytesType)
		resp = protowire.AppendBytes(resp, stat)
		frame := make([]byte, 5+len(resp))
		binary.BigEndian.PutUint32(frame[1:5], uint32(len(resp)))
		copy(frame[5:], resp)
		return frame
	}

	var mode atomic.Int32
	h2cProtocols := new(http.Protocols)
	h2cProtocols.SetUnencryptedHTTP2(true)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{
		Protocols: h2cProtocols,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			msgLen := int(binary.BigEndian.Uint32(raw[1:5]))
			reqName := decodeTestGetStatsName(raw[5 : 5+msgLen])
			w.Header().Set("Content-Type", "application/grpc")
			switch mode.Load() {
			case 0:
				// Missing Grpc-Status header/trailer.
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(encodeStatFrame(reqName, 123, true, true))
			case 1:
				// Extra trailing frame after valid frame.
				w.Header().Set("Grpc-Status", "0")
				w.WriteHeader(http.StatusOK)
				f := encodeStatFrame(reqName, 123, true, true)
				_, _ = w.Write(append(f, make([]byte, 5)...))
			case 2:
				// Mismatched Stat.name.
				w.Header().Set("Grpc-Status", "0")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(encodeStatFrame("outbound>>>other>>>traffic>>>uplink", 999, true, true))
			case 3:
				// Missing Stat.name.
				w.Header().Set("Grpc-Status", "0")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(encodeStatFrame("", 999, false, true))
			case 4:
				// Valid proto3 zero value (Stat.value omitted, matching Stat.name present).
				w.Header().Set("Grpc-Status", "0")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(encodeStatFrame(reqName, 0, true, false))
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	client := NewGRPCStatsClient(ln.Addr().(*net.TCPAddr).Port, nil)
	for tcMode, desc := range map[int32]string{
		0: "missing Grpc-Status",
		1: "extra trailing frame",
		2: "mismatched Stat.name",
		3: "missing Stat.name",
	} {
		mode.Store(tcMode)
		if _, err := client.PollOutbound(context.Background(), "proxy-de", "direct"); err == nil {
			t.Fatalf("R42: expected PollOutbound error for %s", desc)
		}
	}

	mode.Store(4)
	snap, err := client.PollOutbound(context.Background(), "proxy-de", "direct")
	if err != nil {
		t.Fatalf("R42: expected valid proto3 zero value to succeed, got %v", err)
	}
	if snap.Active.Uplink != 0 || snap.Active.Downlink != 0 {
		t.Fatalf("R42: expected zero counters, got %+v", snap.Active)
	}
}

type funcStats struct {
	fn func(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error)
}

func (f *funcStats) PollOutbound(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error) {
	return f.fn(ctx, activeTag, directTag)
}

// R44: If NotifyNetChanged fires during a slow PollOutbound, the stale pre-change
// snapshot must be discarded before EvaluateSample instead of entering the new epoch.
func TestR44_StalePollAcrossNotifyNetChangedDiscarded(t *testing.T) {
	clk := NewSyntheticClock(time.Time{})
	var wd *Watchdog

	pollStarted := make(chan struct{})
	pollRelease := make(chan struct{})
	var pollIdx atomic.Int32

	wd = New(Config{
		Clock: clk,
		Prober: &stubProber{
			headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
				return nil
			},
		},
	})
	defer func() { _ = wd.Close() }()

	stats := &funcStats{
		fn: func(_ context.Context, activeTag, _ string) (CounterSnapshot, error) {
			idx := pollIdx.Add(1)
			switch idx {
			case 1:
				return CounterSnapshot{ActiveTag: activeTag, Active: TrafficCounters{Uplink: 0, Downlink: 0}}, nil
			case 2:
				return CounterSnapshot{ActiveTag: activeTag, Active: TrafficCounters{Uplink: 1024, Downlink: 16384}}, nil
			case 3:
				close(pollStarted)
				<-pollRelease
				return CounterSnapshot{ActiveTag: activeTag, Active: TrafficCounters{Uplink: 4096, Downlink: 16384}}, nil
			default:
				return CounterSnapshot{ActiveTag: activeTag, Active: TrafficCounters{Uplink: 8192, Downlink: 16384}}, nil
			}
		},
	}

	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-r44",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19016},
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	// Capture initial baseline at t=0 and 16 KiB handshake downlink at t=1s.
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("baseline Step: %v", err)
	}
	clk.Advance(1 * time.Second)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("handshake Step: %v", err)
	}

	// Advance past SoftStartWindow (15s) so the stale poll would match a 16 KiB stall window.
	clk.Advance(15 * time.Second)
	stepDone := make(chan Decision, 1)
	go func() {
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Errorf("stale Step error: %v", err)
		}
		stepDone <- dec
	}()

	<-pollStarted
	wd.NotifyNetChanged(30 * time.Second)
	close(pollRelease)

	staleDec := <-stepDone
	if staleDec.Action != ActionNone || staleDec.Confirmations != 0 {
		t.Fatalf("R44: expected stale poll discarded (ActionNone, conf=0), got %+v", staleDec)
	}
	drainAndAssertNoFailureSignals(t, wd)

	// Next fresh poll on the new epoch must start at 1/3 confirmation, not 2/3.
	clk.Advance(1 * time.Second)
	freshDec, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("fresh Step: %v", err)
	}
	if freshDec.Action != ActionNone || freshDec.Confirmations != 1 {
		t.Fatalf("R44: expected fresh sample to start at 1/3 confirmation, got %+v", freshDec)
	}
}

// R45: Overlapping Step calls must not let an earlier blocked ProbeHead consume
// or misattribute a later Step's pendingProbeNodeTag.
func TestR45_OverlappingStepsDoNotCorruptPendingProbeNode(t *testing.T) {
	clk := NewSyntheticClock(time.Time{})

	headAStarted := make(chan struct{})
	headARelease := make(chan struct{})
	headBStarted := make(chan struct{})
	headBRelease := make(chan struct{})
	var headCalls atomic.Int32
	var directCalls atomic.Int32

	wd := New(Config{
		Clock: clk,
		Prober: &stubProber{
			headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
				call := headCalls.Add(1)
				if call == 1 {
					close(headAStarted)
					<-headARelease
					return errors.New("head A failed")
				}
				if call == 2 {
					close(headBStarted)
					<-headBRelease
					return errors.New("head B failed")
				}
				return errors.New("head failed")
			},
		},
		DirectProber: DirectProberFunc(func(_ context.Context) (bool, error) {
			directCalls.Add(1)
			return true, nil
		}),
	})
	defer func() { _ = wd.Close() }()

	stats := &scriptedStats{
		snaps: []CounterSnapshot{
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 0, Downlink: 32768},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 0, Downlink: 16384},
					"node-b": {Uplink: 0, Downlink: 16384},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 4096, Downlink: 32768},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 4096, Downlink: 16384},
					"node-b": {Uplink: 0, Downlink: 16384},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 8192, Downlink: 32768},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 4096, Downlink: 16384},
					"node-b": {Uplink: 4096, Downlink: 16384},
				},
			},
		},
	}

	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-r45",
		OutboundTag:   "bal-main",
		PoolTags:      []string{"node-a", "node-b"},
		Ports:         patcher.AllocatedPorts{ProbePort: 19017},
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	// Baseline at t=0 (epochDown=32768 > 16384 so subsequent stalls trigger dead-pipe probe).
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("baseline Step: %v", err)
	}

	// Step 1 triggers ActionProbeDeadPipe for node-a and blocks in ProbeHead.
	clk.Advance(10 * time.Second)
	dec1Ch := make(chan Decision, 1)
	go func() {
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Errorf("Step 1 error: %v", err)
		}
		dec1Ch <- dec
	}()
	<-headAStarted

	// Step 2 overlaps while Step 1 is blocked in ProbeHead and triggers ActionProbeDeadPipe for node-b.
	clk.Advance(10 * time.Second)
	dec2Ch := make(chan Decision, 1)
	go func() {
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Errorf("Step 2 error: %v", err)
		}
		dec2Ch <- dec
	}()
	<-headBStarted

	// Release Step 1 first while Step 2 is still probing node-b: Step 1 must discard its stale probe
	// without touching directProber or consuming node-b's pending probe tag.
	close(headARelease)
	dec1 := <-dec1Ch
	if dec1.Action != ActionNone || dec1.Confirmations != 0 {
		t.Fatalf("R45: expected superseded Step 1 discarded (ActionNone, conf=0), got %+v", dec1)
	}
	if directCalls.Load() != 0 {
		t.Fatalf("R45: superseded Step 1 must not call DirectProber, got %d", directCalls.Load())
	}

	// Release Step 2: must attribute the 1/2 dead-pipe confirmation cleanly to node-b.
	close(headBRelease)
	dec2 := <-dec2Ch
	if dec2.Action != ActionNone || dec2.Confirmations != 1 || dec2.NodeTag != "node-b" {
		t.Fatalf("R45: expected Step 2 to record 1/2 for node-b, got %+v", dec2)
	}
	if directCalls.Load() != 1 {
		t.Fatalf("R45: expected exactly 1 DirectProber call for Step 2, got %d", directCalls.Load())
	}
	drainAndAssertNoFailureSignals(t, wd)
}

func TestR45_OverlappingHeadProbeAAndStallBDiscardsStaleProbe(t *testing.T) {
	clk := NewSyntheticClock(time.Time{})
	headAStarted := make(chan struct{})
	headARelease := make(chan struct{})
	var headCalls atomic.Int32
	var directCalls atomic.Int32

	wd := New(Config{
		Clock: clk,
		Prober: &stubProber{
			headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
				if headCalls.Add(1) == 1 {
					close(headAStarted)
					<-headARelease
				}
				return nil
			},
		},
		DirectProber: DirectProberFunc(func(_ context.Context) (bool, error) {
			directCalls.Add(1)
			return true, nil
		}),
	})
	defer func() { _ = wd.Close() }()

	stats := &scriptedStats{
		snaps: []CounterSnapshot{
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 0, Downlink: 0},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 0, Downlink: 0},
					"node-b": {Uplink: 0, Downlink: 0},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 2048, Downlink: 49152},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 1024, Downlink: 32768},
					"node-b": {Uplink: 1024, Downlink: 16384},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 6144, Downlink: 49152},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 5120, Downlink: 32768},
					"node-b": {Uplink: 1024, Downlink: 16384},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 10240, Downlink: 49152},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 5120, Downlink: 32768},
					"node-b": {Uplink: 5120, Downlink: 16384},
				},
			},
			{
				ActiveTag: "bal-main",
				Active:    TrafficCounters{Uplink: 14336, Downlink: 49152},
				Nodes: map[string]TrafficCounters{
					"node-a": {Uplink: 5120, Downlink: 32768},
					"node-b": {Uplink: 9216, Downlink: 16384},
				},
			},
		},
	}

	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-r45-stall",
		OutboundTag:   "bal-main",
		PoolTags:      []string{"node-a", "node-b"},
		Ports:         patcher.AllocatedPorts{ProbePort: 19018},
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	// Baseline at t=0 and initial traffic at t=2s (node-b reaches 16 KiB, node-a reaches 32 KiB).
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("baseline Step: %v", err)
	}
	clk.Advance(2 * time.Second)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("traffic Step: %v", err)
	}

	// Step 1 at t=12s: node-a triggers ActionProbeDeadPipe (32 KiB > 22 KiB) and blocks in ProbeHead.
	clk.Advance(10 * time.Second)
	dec1Ch := make(chan Decision, 1)
	go func() {
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Errorf("Step 1 error: %v", err)
		}
		dec1Ch <- dec
	}()
	<-headAStarted

	// Step 2 at t=22s: while node-a HEAD is still blocked, node-b hits 16 KiB stall (1/2) without downlink change.
	clk.Advance(10 * time.Second)
	dec2, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("Step 2 error: %v", err)
	}
	if dec2.Action != ActionNone || dec2.Confirmations != 1 || dec2.NodeTag != "node-b" {
		t.Fatalf("R45: expected Step 2 stall 1/2 for node-b, got %+v", dec2)
	}

	// Late HEAD result from node-a (headOK=true) must be discarded and must not reset node-b's stall streak.
	close(headARelease)
	dec1 := <-dec1Ch
	if dec1.Action != ActionNone || dec1.Confirmations != 0 {
		t.Fatalf("R45: expected stale HEAD probe for node-a discarded, got %+v", dec1)
	}

	// Step 3 at t=32s: second stall sample for node-b must confirm 2/2 and emit NODE_STALL_16KB.
	clk.Advance(10 * time.Second)
	dec3, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("Step 3 error: %v", err)
	}
	if dec3.Action != ActionEmitDegraded || dec3.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || dec3.NodeTag != "node-b" || dec3.Confirmations != 2 {
		t.Fatalf("R45: expected confirmed 2/2 NODE_STALL_16KB for node-b, got %+v", dec3)
	}
	if directCalls.Load() != 0 {
		t.Fatalf("R45: expected 0 DirectProber calls, got %d", directCalls.Load())
	}

	var sig Signal
	deadline := time.After(2 * time.Second)
	for {
		select {
		case s := <-wd.Signals():
			if s.Kind == SignalSpeed {
				continue
			}
			sig = s
		case <-deadline:
			t.Fatal("R45: timed out waiting for SignalDegraded")
		}
		break
	}
	if sig.Kind != SignalDegraded || sig.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || sig.OutboundTag != "node-b" {
		t.Fatalf("R45: expected SignalDegraded(NODE_STALL_16KB, node-b), got %+v", sig)
	}
}
