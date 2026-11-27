package watchdog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestWatchdog_VerifyPhase2_StaleEpochDoesNotEmitAfterStopOrRestart(t *testing.T) {
	t.Run("stop_session_suppresses_stale_verify_phase2", func(t *testing.T) {
		for _, passed := range []bool{false, true} {
			started := make(chan struct{})
			release := make(chan struct{})

			var mu sync.Mutex
			var cbSignals []Signal

			wd := New(Config{
				Clock: NewSyntheticClock(time.Time{}),
				Prober: &stubProber{
					verifyFn: func(_ context.Context, _ Phase2Target) Phase2Result {
						close(started)
						<-release
						if passed {
							return Phase2Result{Passed: true, LatencyMs: 12, Detail: "ok"}
						}
						return Phase2Result{
							Passed:     false,
							ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
							Detail:     "stale failure",
						}
					},
					locationFn: func(_ context.Context, _ ProbeEndpoint, _ string) (GeoResult, error) {
						<-release
						return GeoResult{ExitIP: "1.2.3.4", CountryCode: "DE"}, nil
					},
				},
				OnSignal: func(s Signal) {
					mu.Lock()
					cbSignals = append(cbSignals, s)
					mu.Unlock()
				},
			})

			if err := wd.StartSession(context.Background(), SessionConfig{
				EntryID:     "entry-1",
				OutboundTag: "proxy-1",
				Ports:       patcher.AllocatedPorts{ProbePort: 19101},
				DisableLoop: true,
			}); err != nil {
				t.Fatalf("StartSession: %v", err)
			}

			done := make(chan Phase2Result, 1)
			go func() {
				done <- wd.VerifyPhase2(context.Background(), Phase2Target{
					EntryID:  "entry-1",
					Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19101},
				})
			}()

			<-started
			wd.StopSession()
			close(release)
			<-done
			wd.WaitAsyncGeo()

			select {
			case sig := <-wd.Signals():
				t.Fatalf("unexpected signal after StopSession (passed=%v): %+v", passed, sig)
			default:
			}

			mu.Lock()
			gotLen := len(cbSignals)
			mu.Unlock()
			if gotLen != 0 {
				t.Fatalf("expected 0 callback signals after StopSession (passed=%v), got %+v", passed, cbSignals)
			}
			_ = wd.Close()
		}
	})

	t.Run("restart_session_increments_session_id_and_suppresses_old_epoch", func(t *testing.T) {
		staleStarted := make(chan struct{})
		releaseStale := make(chan struct{})

		wd := New(Config{
			Clock: NewSyntheticClock(time.Time{}),
			Prober: &stubProber{
				verifyFn: func(_ context.Context, target Phase2Target) Phase2Result {
					if target.EntryID == "entry-epoch-1" {
						close(staleStarted)
						<-releaseStale
						return Phase2Result{
							Passed:     false,
							ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
							Detail:     "stale epoch 1 failure",
						}
					}
					return Phase2Result{
						Passed:    true,
						LatencyMs: 18,
						Detail:    "epoch 2 ok",
					}
				},
				locationFn: func(_ context.Context, _ ProbeEndpoint, _ string) (GeoResult, error) {
					return GeoResult{}, errors.New("no geo in test")
				},
			},
		})
		defer func() { _ = wd.Close() }()

		// Epoch 1.
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:     "entry-epoch-1",
			OutboundTag: "proxy-1",
			Ports:       patcher.AllocatedPorts{ProbePort: 19102},
			DisableLoop: true,
		}); err != nil {
			t.Fatalf("StartSession epoch 1: %v", err)
		}

		staleDone := make(chan Phase2Result, 1)
		go func() {
			staleDone <- wd.VerifyPhase2(context.Background(), Phase2Target{
				EntryID:  "entry-epoch-1",
				Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19102},
			})
		}()

		<-staleStarted

		// Tunnel restart -> Epoch 2.
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:     "entry-epoch-2",
			OutboundTag: "proxy-2",
			Ports:       patcher.AllocatedPorts{ProbePort: 19103},
			DisableLoop: true,
		}); err != nil {
			t.Fatalf("StartSession epoch 2: %v", err)
		}

		// Fresh VerifyPhase2 in epoch 2 emits SessionID == 2.
		res2 := wd.VerifyPhase2(context.Background(), Phase2Target{
			EntryID:  "entry-epoch-2",
			Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: 19103},
		})
		wd.WaitAsyncGeo()
		if !res2.Passed {
			t.Fatalf("expected epoch 2 VerifyPhase2 to pass, got %+v", res2)
		}

		select {
		case sig := <-wd.Signals():
			if sig.Kind != SignalPhase2Verified || sig.SessionID != 2 || sig.EntryID != "entry-epoch-2" {
				t.Fatalf("unexpected epoch 2 signal: %+v", sig)
			}
		default:
			t.Fatal("expected SignalPhase2Verified from epoch 2")
		}

		// Unblock stale epoch 1 VerifyPhase2: it must NOT emit SignalDegraded into epoch 2.
		close(releaseStale)
		<-staleDone
		wd.WaitAsyncGeo()

		select {
		case sig := <-wd.Signals():
			t.Fatalf("stale epoch 1 emitted signal into epoch 2: %+v", sig)
		default:
		}
	})

	t.Run("step_signals_carry_monotonic_session_id", func(t *testing.T) {
		clk := NewSyntheticClock(time.Time{})
		stats := &scriptedStats{
			snaps: []CounterSnapshot{
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 1024, Downlink: 2048}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 0, Downlink: 0}},
				{ActiveTag: "proxy", Active: TrafficCounters{Uplink: 2048, Downlink: 4096}},
			},
		}
		wd := New(Config{Clock: clk})
		defer func() { _ = wd.Close() }()

		drainSignals := func() []Signal {
			var out []Signal
			for {
				select {
				case s := <-wd.Signals():
					out = append(out, s)
				default:
					return out
				}
			}
		}

		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-s1",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19104},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession 1: %v", err)
		}
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("Step 1 baseline: %v", err)
		}
		clk.Advance(1 * time.Second)
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("Step 1 speed: %v", err)
		}
		sigs1 := drainSignals()
		if len(sigs1) == 0 {
			t.Fatal("expected signals in session 1")
		}
		for _, s := range sigs1 {
			if s.SessionID != 1 {
				t.Fatalf("expected SessionID=1 for session 1 signal, got %+v", s)
			}
		}

		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-s2",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19105},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession 2: %v", err)
		}
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("Step 2 baseline: %v", err)
		}
		clk.Advance(1 * time.Second)
		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("Step 2 speed: %v", err)
		}
		sigs2 := drainSignals()
		if len(sigs2) == 0 {
			t.Fatal("expected signals in session 2")
		}
		for _, s := range sigs2 {
			if s.SessionID != 2 {
				t.Fatalf("expected SessionID=2 for session 2 signal, got %+v", s)
			}
		}
	})
}
