package watchdog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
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
