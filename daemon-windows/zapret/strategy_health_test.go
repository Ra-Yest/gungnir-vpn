//go:build windows

package zapret

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

type healthTestHarness struct {
	mgr       *Manager
	bus       *rpc.EventBus
	dir       string
	nowAtomic *atomic.Int64
}

func newHealthTestHarness(
	t *testing.T,
	extraCfg func(*Config),
	prober StrategyProber,
) *healthTestHarness {
	t.Helper()
	t.Setenv("GO_WANT_WINWS_HELPER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeBatFilesToDir(t, dir, sampleV1BatFiles())

	var curNow atomic.Int64
	curNow.Store(time.Unix(1700000000, 0).UnixNano())
	clockFn := func() time.Time { return time.Unix(0, curNow.Load()) }

	bus := rpc.NewEventBus(128, clockFn)
	cfg := Config{
		DataDir:        filepath.Join(dir, "data"),
		ZapretDir:      dir,
		ExecutablePath: exe,
		Bus:            bus,
		Now:            clockFn,
		ArgsBuilder: func(string, string, enginev1.ZapretGameFilterMode, enginev1.ZapretIpsetMode) ([]string, error) {
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
		StrategyProber: prober,
	}
	if extraCfg != nil {
		extraCfg(&cfg)
	}
	m, err := NewManager(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return &healthTestHarness{
		mgr:       m,
		bus:       bus,
		dir:       dir,
		nowAtomic: &curNow,
	}
}

func waitAutoProbeDone(t *testing.T, sub *rpc.Subscriber, opID string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if ev, ok := sub.TryNext(); ok {
			if sp := ev.GetStepProgress(); sp != nil && sp.GetOperationId() == opID && sp.GetFinished() {
				return
			}
			continue
		}
		select {
		case <-sub.Notify():
		case <-deadline:
			t.Fatalf("timed out waiting for auto-probe %s", opID)
		}
	}
}

// Start with only the current strategy passing, then exercise live checks
// independently of the initial full probe.
func (h *healthTestHarness) startHealthy(t *testing.T) {
	t.Helper()
	m := h.mgr
	live := m.cfg.StrategyProber
	current := m.Status(context.Background()).GetActiveStrategyId()
	m.cfg.StrategyProber = func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
		return StrategyProbeResult{Passed: id == current}, nil
	}
	if err := m.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatal(err)
	}
	m.probeWG.Wait()
	m.cfg.StrategyProber = live
}

func TestResumeInterruptedPreparation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed bool
	}{{"sleep", false}, {"offline_network_changed", true}} {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{})
			var calls atomic.Int32
			h := newHealthTestHarness(t, nil, func(ctx context.Context, _ string, _ []string) (StrategyProbeResult, error) {
				if calls.Add(1) == 1 {
					close(entered)
					<-ctx.Done()
					return StrategyProbeResult{}, ctx.Err()
				}
				return StrategyProbeResult{Passed: true}, nil
			})
			m := h.mgr
			if err := m.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("preparation did not start")
			}
			m.PauseWatchdog()
			if tc.changed {
				m.NotifyNetChanged()
			}
			m.ResumeWatchdog()
			m.ResumeWatchdog()
			m.probeWG.Wait()
			if calls.Load() != int32(1+len(m.catalog.ordered)) || len(m.WatchdogStatus(time.Time{}).GetReserves()) == 0 {
				t.Fatalf("expected one complete retry, calls=%d", calls.Load())
			}
		})
	}
}

func TestAutoReserveRefresh(t *testing.T) {
	for _, tc := range []struct {
		name          string
		pause, manual bool
	}{
		{"healthy_ttl", false, false},
		{"paused_ttl", true, false},
		{"manual_ttl", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			h := newHealthTestHarness(t, nil, func(context.Context, string, []string) (StrategyProbeResult, error) {
				calls.Add(1)
				return StrategyProbeResult{Passed: true}, nil
			})
			m := h.mgr
			if err := m.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			m.probeWG.Wait()
			full := calls.Swap(0)
			m.mu.Lock()
			m.state.ManualMode = tc.manual
			m.mu.Unlock()
			if tc.pause {
				m.PauseWatchdog()
			}
			h.nowAtomic.Add(int64(m.effectiveReserveTTL()))
			want := full + 1
			if tc.pause {
				m.ResumeWatchdog()
				want = full
			} else {
				m.CheckStrategy()
			}
			if tc.manual {
				want = 1
			}
			m.probeWG.Wait()
			m.CheckStrategy()
			m.probeWG.Wait()
			if got := calls.Load(); got != want+1 {
				t.Fatalf("calls=%d, want %d", got, want+1)
			}
		})
	}
}

func TestLiveStrategyHealth(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	var winner string
	var blocked chan struct{}

	h := newHealthTestHarness(t, nil, func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
		mu.Lock()
		calls = append(calls, id)
		b := blocked
		w := winner
		mu.Unlock()
		if b != nil {
			close(b)
			<-ctx.Done()
			return StrategyProbeResult{}, ctx.Err()
		}
		return StrategyProbeResult{Passed: id == w}, nil
	})
	m := h.mgr
	ctx := context.Background()

	h.startHealthy(t)
	pid := m.LastPID()
	winner = m.Status(ctx).GetActiveStrategyId()
	m.CheckStrategy()
	m.probeWG.Wait()
	if len(calls) != 1 || calls[0] != winner || m.LastPID() != pid || !m.IsRunning() {
		t.Fatalf("healthy strategy interrupted: calls=%v pid=%d", calls, m.LastPID())
	}

	ids := m.AllowedStrategyIDs()
	for _, id := range ids {
		if id != winner {
			winner = id
			break
		}
	}
	m.CheckStrategy()
	m.probeWG.Wait()
	// 1 healthy + 2 confirmation failures on old active + (len(ids)-1) non-quarantined fallback probes.
	if len(calls) != 2+len(ids) || calls[1] != calls[0] || calls[2] != calls[0] || m.Status(ctx).GetActiveStrategyId() != winner || !m.IsRunning() {
		t.Fatalf("expected confirmed failure, quarantine skip, and restart: calls=%v winner=%s active=%s", calls, winner, m.Status(ctx).GetActiveStrategyId())
	}
	wd := m.WatchdogStatus(time.Time{})
	if wd.GetQuarantinedCount() != 1 || wd.GetQuarantined()[0].GetStrategyId() != calls[0] {
		t.Fatalf("expected failed strategy %q quarantined, got %+v", calls[0], wd.GetQuarantined())
	}

	mu.Lock()
	blocked = make(chan struct{})
	bCh := blocked
	mu.Unlock()
	m.CheckStrategy()
	select {
	case <-bCh:
	case <-time.After(3 * time.Second):
		t.Fatal("missing live check")
	}
	m.CheckStrategy()
	if err := m.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	m.CheckStrategy()
	m.probeWG.Wait()
	if len(calls) != 3+len(ids) || m.IsRunning() {
		t.Fatalf("duplicate or stale check after stop: %v", calls)
	}
}

func TestZapretAutoProbeFormsUpTo3RankedReserves(t *testing.T) {
	type outcomeSpec struct {
		passed    bool
		score     int
		latencyMs int64
	}
	tests := []struct {
		name           string
		outcomes       map[string]outcomeSpec
		wantActive     string
		wantReserves   []string
		wantUnavail    enginev1.ZapretReserveUnavailableReason
	}{
		{
			name:         "zero_passing",
			outcomes:     map[string]outcomeSpec{},
			wantActive:   DefaultStrategyID,
			wantReserves: nil,
			wantUnavail:  enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY,
		},
		{
			name: "one_passing_no_reserves",
			outcomes: map[string]outcomeSpec{
				"general-alt2": {passed: true, score: 100, latencyMs: 25},
			},
			wantActive:   "general-alt2",
			wantReserves: nil,
			wantUnavail:  enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY,
		},
		{
			name: "two_passing_one_reserve",
			outcomes: map[string]outcomeSpec{
				"general":      {passed: true, score: 80, latencyMs: 40},
				"general-alt2": {passed: true, score: 100, latencyMs: 20},
			},
			wantActive:   "general-alt2",
			wantReserves: []string{"general"},
		},
		{
			name: "five_passing_capped_at_three_ranked_reserves",
			outcomes: map[string]outcomeSpec{
				"general":               {passed: true, score: 70, latencyMs: 30},
				"general-alt":           {passed: true, score: 90, latencyMs: 50},
				"general-alt2":          {passed: true, score: 100, latencyMs: 25},
				"general-alt13":         {passed: true, score: 90, latencyMs: 15},
				"general-fake-tls-auto": {passed: true, score: 85, latencyMs: 10},
			},
			wantActive:   "general-alt2",
			wantReserves: []string{"general-alt13", "general-alt", "general-fake-tls-auto"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.ReserveTTL = 45 * time.Minute
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if out, ok := tc.outcomes[id]; ok {
					return StrategyProbeResult{Passed: out.passed, Score: out.score, LatencyMs: out.latencyMs}, nil
				}
				return StrategyProbeResult{Passed: false, LatencyMs: 90}, nil
			})
			sub, _, _ := h.bus.Subscribe(0, 64)
			defer h.bus.Unsubscribe(sub)

			ctx := context.Background()
			if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			resp, err := h.mgr.StartAutoProbe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			waitAutoProbeDone(t, sub, resp.GetOperationId())
			h.mgr.probeWG.Wait()

			wd := h.mgr.WatchdogStatus(time.Time{})
			if wd.GetActiveStrategyId() != tc.wantActive {
				t.Fatalf("ActiveStrategyId=%q, want %q", wd.GetActiveStrategyId(), tc.wantActive)
			}
			var gotReserves []string
			for _, r := range wd.GetReserves() {
				gotReserves = append(gotReserves, r.GetStrategyId())
			}
			if !slices.Equal(gotReserves, tc.wantReserves) {
				t.Fatalf("Reserves=%v, want %v", gotReserves, tc.wantReserves)
			}
			if wd.GetReserveTtlMs() != (45 * time.Minute).Milliseconds() {
				t.Fatalf("ReserveTtlMs=%d, want %d", wd.GetReserveTtlMs(), (45 * time.Minute).Milliseconds())
			}
			if wd.GetLastAutoProbeAtUnixMs() <= 0 {
				t.Fatal("expected LastAutoProbeAtUnixMs > 0")
			}
			if len(tc.wantReserves) == 0 && wd.GetReserveUnavailableReason() != tc.wantUnavail {
				t.Fatalf("ReserveUnavailableReason=%v, want %v", wd.GetReserveUnavailableReason(), tc.wantUnavail)
			}
		})
	}
}

func TestZapretStartupReserves(t *testing.T) {
	for _, tc := range []struct {
		name         string
		alternatives bool
		fromManual   bool
	}{
		{"healthy alternatives", true, false},
		{"only current passes", false, false},
		{"manual to auto", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			h := newHealthTestHarness(t, nil, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				calls.Add(1)
				return StrategyProbeResult{Passed: tc.alternatives || id == "general", Score: 100}, nil
			})
			ctx := context.Background()
			setMode := func(mode enginev1.ZapretSelectionMode) {
				t.Helper()
				if _, err := h.mgr.SetConfig(ctx, &enginev1.SetZapretConfigRequest{StrategyId: "general", SelectionMode: mode}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.fromManual {
				setMode(enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL)
			}
			if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			if tc.fromManual {
				h.mgr.probeWG.Wait()
				if calls.Load() != 0 {
					t.Fatal("unexpected probe in manual mode")
				}
				setMode(enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO)
			}
			h.mgr.probeWG.Wait()
			wd := h.mgr.WatchdogStatus(time.Time{})
			if calls.Load() < 2 || (len(wd.GetReserves()) > 0) != tc.alternatives || !h.mgr.IsRunning() {
				t.Fatalf("startup calls=%d reserves=%d running=%v", calls.Load(), len(wd.GetReserves()), h.mgr.IsRunning())
			}
			before := calls.Load()
			setMode(enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO)
			h.mgr.probeWG.Wait()
			if calls.Load() != before {
				t.Fatal("unchanged AUTO repeated startup probe")
			}
			pid := h.mgr.LastPID()
			h.mgr.CheckStrategy()
			h.mgr.probeWG.Wait()
			if calls.Load() != before+1 || h.mgr.LastPID() != pid {
				t.Fatal("healthy check repeated startup probe")
			}
		})
	}
}

func TestCancelledReserveCommit(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(*Manager)
	}{{"pause", (*Manager).PauseWatchdog}, {"stop", (*Manager).stopMonitoring}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHealthTestHarness(t, nil, nil)
			m := h.mgr
			h.startHealthy(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			m.activeStop = cancel
			ids := m.AllowedStrategyIDs()
			passed := []probedCandidate{{id: ids[1]}, {id: ids[0]}}
			entered, release := make(chan struct{}), make(chan struct{})
			now := m.cfg.Now
			var armed atomic.Bool
			armed.Store(true)
			m.cfg.Now = func() time.Time {
				if armed.Swap(false) {
					close(entered)
					<-release
				}
				return now()
			}
			result := make(chan bool, 1)
			go func() {
				result <- m.commitProbeResults(ctx, m.catalog, m.netEpoch.Load(), m.configGen.Load(), passed, false, ids[0])
			}()
			<-entered
			tc.stop(m)
			close(release)
			if <-result || ctx.Err() == nil {
				t.Fatal("cancelled preparation committed")
			}
		})
	}
}

func TestSetConfigReservesAfterRestart(t *testing.T) {
	const (
		auto   = enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO
		manual = enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL
		full   = enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL
		all    = enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL
	)
	for _, tc := range []struct {
		name     string
		mode     enginev1.ZapretSelectionMode
		filter   enginev1.ZapretGameFilterMode
		ipset    enginev1.ZapretIpsetMode
		reprobe  bool
		reserved bool
	}{
		{"auto filter", auto, full, 0, true, true},
		{"paused filter", auto, full, 0, true, true},
		{"network retry", auto, 0, 0, true, true},
		{"auto empty", auto, 0, all, true, false},
		{"implicit auto ipset", 0, 0, all, true, true},
		{"manual", manual, full, 0, false, false},
		{"existing reserves", auto, 0, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var compete atomic.Bool
			var m *Manager
			started, resume := make(chan struct{}), make(chan struct{})
			var onlyID string
			h := newHealthTestHarness(t, nil, func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if compete.Swap(false) {
					m.CheckStrategy()
					if tc.mode == auto {
						close(started)
						select {
						case <-resume:
						case <-ctx.Done():
							return StrategyProbeResult{}, ctx.Err()
						}
					}
				}
				calls.Add(1)
				return StrategyProbeResult{Passed: onlyID == "" || id == onlyID, Score: 100}, nil
			})
			ctx := context.Background()
			m = h.mgr
			if err := m.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			m.probeWG.Wait()
			if len(m.WatchdogStatus(time.Time{}).GetReserves()) == 0 {
				t.Fatal("missing startup reserves")
			}
			batch := calls.Swap(0)
			compete.Store(tc.reprobe)
			req := &enginev1.SetZapretConfigRequest{
				StrategyId: m.Status(ctx).GetActiveStrategyId(), SelectionMode: tc.mode,
				GameFilterMode: tc.filter, IpsetMode: tc.ipset,
			}
			if !tc.reserved {
				onlyID = req.StrategyId
			}
			apply := func() {
				t.Helper()
				if _, err := m.SetConfig(ctx, req); err != nil {
					t.Fatal(err)
				}
			}
			switch tc.name {
			case "network retry":
				m.NotifyNetChanged()
			case "paused filter":
				m.PauseWatchdog()
				apply()
				if !compete.Load() || !m.IsRunning() {
					t.Fatal("unexpected probe or stopped winws during pause")
				}
				m.ResumeWatchdog()
			default:
				apply()
			}
			if tc.reprobe && tc.mode == auto {
				select {
				case <-started:
					apply()
				case <-time.After(5 * time.Second):
					t.Fatal("probe did not start")
				}
				close(resume)
				m.probeWG.Wait()
				apply()
			}
			m.probeWG.Wait()
			var want int32
			if tc.reprobe {
				want = batch
			}
			n := len(m.WatchdogStatus(time.Time{}).GetReserves())
			if calls.Load() != want || (n > 0) != tc.reserved || !m.IsRunning() {
				t.Fatalf("calls=%d want=%d reserves=%d running=%v", calls.Load(), want, n, m.IsRunning())
			}
		})
	}
}

func TestZapretWatchdogConfirmationAndHealthyNoInterrupt(t *testing.T) {
	var mu sync.Mutex
	var probeSeq []bool
	var calls []string
	var maxConcurrent atomic.Int32
	var inFlight atomic.Int32

	h := newHealthTestHarness(t, func(cfg *Config) {
		cfg.ReserveTTL = 10 * time.Minute
		cfg.HealthConfirmations = 2
	}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
		cur := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		mu.Lock()
		calls = append(calls, id)
		var pass bool
		if len(probeSeq) > 0 {
			pass = probeSeq[0]
			probeSeq = probeSeq[1:]
		} else {
			pass = true
		}
		mu.Unlock()
		return StrategyProbeResult{Passed: pass, Score: 100, LatencyMs: 12}, nil
	})
	h.startHealthy(t)
	pid := h.mgr.LastPID()

	// 1. Transient single failure followed by pass on confirmation probe -> healthy session NOT interrupted.
	mu.Lock()
	probeSeq = []bool{false, true}
	calls = nil
	mu.Unlock()

	h.mgr.CheckStrategy()
	h.mgr.probeWG.Wait()

	if h.mgr.LastPID() != pid || !h.mgr.IsRunning() {
		t.Fatalf("transient glitch interrupted healthy winws: pid=%d want=%d running=%v", h.mgr.LastPID(), pid, h.mgr.IsRunning())
	}
	if wd := h.mgr.WatchdogStatus(time.Time{}); !wd.GetLastHealthCheckPassed() || wd.GetQuarantinedCount() != 0 {
		t.Fatalf("expected healthy confirmation with 0 quarantines, got %+v", wd)
	}

	// 2. Even when reserves are empty/expired, a healthy session must NEVER be interrupted for background replenishment.
	h.nowAtomic.Store(time.Unix(1700000000, 0).Add(1 * time.Hour).UnixNano())
	mu.Lock()
	probeSeq = []bool{true}
	calls = nil
	mu.Unlock()

	h.mgr.CheckStrategy()
	h.mgr.probeWG.Wait()
	if len(calls) != 1 || h.mgr.LastPID() != pid {
		t.Fatalf("healthy session interrupted for background replenishment: calls=%v pid=%d", calls, h.mgr.LastPID())
	}
	if maxConcurrent.Load() != 1 {
		t.Fatalf("expected strictly sequential probes (no parallel winws), maxConcurrent=%d", maxConcurrent.Load())
	}
}

func TestZapretWatchdogReserveReprobeAndFallback(t *testing.T) {
	tests := []struct {
		name               string
		advanceBeforeCheck time.Duration
		passing            map[string]bool
		wantActive         string
		wantProbedOrder    []string
		wantQuarantined    []string
		wantSwitchKind     enginev1.ZapretWatchdogEventKind
		wantMinReserves    int
	}{
		{
			name: "reserve_1_passes_reprobe_no_full_probe",
			passing: map[string]bool{
				"general":      false,
				"general-alt2": true,
			},
			wantActive:      "general-alt2",
			wantProbedOrder: []string{"general", "general", "general-alt2"},
			wantQuarantined: []string{"general"},
			wantSwitchKind:  enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
			wantMinReserves: 2,
		},
		{
			name: "reserve_1_fails_quarantined_reserve_2_passes_reprobe",
			passing: map[string]bool{
				"general":       false,
				"general-alt2":  false,
				"general-alt13": true,
			},
			wantActive:      "general-alt13",
			wantProbedOrder: []string{"general", "general", "general-alt2", "general-alt13"},
			wantQuarantined: []string{"general", "general-alt2"},
			wantSwitchKind:  enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
			wantMinReserves: 1,
		},
		{
			name: "all_reserves_fail_triggers_full_probe_skipping_quarantined",
			passing: map[string]bool{
				"general":               false,
				"general-alt2":          false,
				"general-alt13":         false,
				"general-fake-tls-auto": false,
				"general-alt":           true,
			},
			wantActive:      "general-alt",
			wantProbedOrder: []string{"general", "general", "general-alt2", "general-alt13", "general-fake-tls-auto", "general-alt"},
			wantQuarantined: []string{"general", "general-alt13", "general-alt2", "general-fake-tls-auto"},
			wantSwitchKind:  enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
			wantMinReserves: 0,
		},
		{
			name:               "expired_reserves_skip_to_full_probe_and_replenish",
			advanceBeforeCheck: 35 * time.Minute,
			passing: map[string]bool{
				"general":               false,
				"general-alt":           true,
				"general-alt2":          true,
				"general-alt13":         true,
				"general-fake-tls-auto": true,
			},
			wantActive:      "general-alt",
			wantQuarantined: []string{"general"},
			wantSwitchKind:  enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
			wantMinReserves: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var calls []string
			phaseInitial := true

			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.ReserveTTL = 30 * time.Minute
				cfg.HealthConfirmations = 2
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				mu.Lock()
				defer mu.Unlock()
				if phaseInitial {
					scores := map[string]int{
						"general":               100,
						"general-alt2":          90,
						"general-alt13":         80,
						"general-fake-tls-auto": 70,
						"general-alt":           10,
					}
					return StrategyProbeResult{Passed: true, Score: scores[id], LatencyMs: 15}, nil
				}
				calls = append(calls, id)
				return StrategyProbeResult{Passed: tc.passing[id], Score: 50, LatencyMs: 20}, nil
			})
			sub, _, _ := h.bus.Subscribe(0, 64)
			defer h.bus.Unsubscribe(sub)

			ctx := context.Background()
			if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			resp, err := h.mgr.StartAutoProbe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			waitAutoProbeDone(t, sub, resp.GetOperationId())
			h.mgr.probeWG.Wait()

			if wd := h.mgr.WatchdogStatus(time.Time{}); wd.GetActiveStrategyId() != "general" || len(wd.GetReserves()) != 3 {
				t.Fatalf("expected initial active=general and 3 reserves, got %+v", wd)
			}

			mu.Lock()
			phaseInitial = false
			calls = nil
			mu.Unlock()

			if tc.advanceBeforeCheck > 0 {
				h.nowAtomic.Store(time.Unix(0, h.nowAtomic.Load()).Add(tc.advanceBeforeCheck).UnixNano())
			}

			h.mgr.CheckStrategy()
			h.mgr.probeWG.Wait()

			wd := h.mgr.WatchdogStatus(time.Time{})
			if wd.GetActiveStrategyId() != tc.wantActive {
				t.Fatalf("ActiveStrategyId=%q, want %q (calls=%v)", wd.GetActiveStrategyId(), tc.wantActive, calls)
			}
			if tc.wantProbedOrder != nil && !slices.Equal(calls, tc.wantProbedOrder) {
				t.Fatalf("probe order=%v, want %v", calls, tc.wantProbedOrder)
			}
			var gotQuar []string
			for _, q := range wd.GetQuarantined() {
				gotQuar = append(gotQuar, q.GetStrategyId())
			}
			if !slices.Equal(gotQuar, tc.wantQuarantined) {
				t.Fatalf("quarantined=%v, want %v", gotQuar, tc.wantQuarantined)
			}
			if wd.GetLastSwitch() == nil || wd.GetLastSwitch().GetKind() != tc.wantSwitchKind {
				t.Fatalf("LastSwitch=%+v, want kind %v", wd.GetLastSwitch(), tc.wantSwitchKind)
			}
			if len(wd.GetReserves()) < tc.wantMinReserves {
				t.Fatalf("reserves len=%d, want >= %d", len(wd.GetReserves()), tc.wantMinReserves)
			}
		})
	}
}

func TestZapretWatchdogCancellationNetChangeAndManualMode(t *testing.T) {
	t.Run("manual_mode_prevents_auto_switch_and_autoprobe_restores_auto", func(t *testing.T) {
		var mu sync.Mutex
		passMap := map[string]bool{"general-alt2": false, "general": true}
		h := newHealthTestHarness(t, nil, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
			mu.Lock()
			defer mu.Unlock()
			return StrategyProbeResult{Passed: passMap[id], Score: 100, LatencyMs: 10}, nil
		})
		ctx := context.Background()
		if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := h.mgr.SetConfig(ctx, &enginev1.SetZapretConfigRequest{
			StrategyId:     "general-alt2",
			GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
			IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
		}); err != nil {
			t.Fatal(err)
		}
		pid := h.mgr.LastPID()

		h.mgr.CheckStrategy()
		h.mgr.probeWG.Wait()

		wd := h.mgr.WatchdogStatus(time.Time{})
		if !wd.GetManualMode() || wd.GetActiveStrategyId() != "general-alt2" || h.mgr.LastPID() != pid {
			t.Fatalf("manual mode must not auto-switch or restart winws: %+v pid=%d/%d", wd, h.mgr.LastPID(), pid)
		}
		if wd.GetLastHealthCheckPassed() || wd.GetLastHealthCheckUnixMs() <= 0 {
			t.Fatalf("expected failed health check telemetry in manual mode, got %+v", wd)
		}
		if wd.GetReserveUnavailableReason() != enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE {
			t.Fatalf("expected MANUAL_MODE reserve reason, got %v", wd.GetReserveUnavailableReason())
		}

		// StartAutoProbe restores auto mode.
		sub, _, _ := h.bus.Subscribe(0, 64)
		defer h.bus.Unsubscribe(sub)
		resp, err := h.mgr.StartAutoProbe(ctx)
		if err != nil {
			t.Fatal(err)
		}
		waitAutoProbeDone(t, sub, resp.GetOperationId())
		wdAfter := h.mgr.WatchdogStatus(time.Time{})
		if wdAfter.GetManualMode() || wdAfter.GetActiveStrategyId() != "general" {
			t.Fatalf("expected auto mode and active=general after StartAutoProbe, got %+v", wdAfter)
		}
	})

	t.Run("net_changed_cancels_inflight_and_resets_quarantine_and_reserves", func(t *testing.T) {
		entered := make(chan struct{})
		var once sync.Once
		var changed atomic.Bool
		h := newHealthTestHarness(t, nil, func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
			if changed.Load() {
				return StrategyProbeResult{Passed: true}, nil
			}
			if id == DefaultStrategyID {
				return StrategyProbeResult{Passed: false}, nil
			}
			once.Do(func() { close(entered) })
			<-ctx.Done()
			return StrategyProbeResult{}, ctx.Err()
		})
		h.startHealthy(t)
		h.mgr.CheckStrategy()
		<-entered

		changed.Store(true)
		h.mgr.NotifyNetChanged()
		h.mgr.probeWG.Wait()

		wd := h.mgr.WatchdogStatus(time.Time{})
		if wd.GetQuarantinedCount() != 0 || len(wd.GetReserves()) == 0 {
			t.Fatalf("expected cleared quarantine and new reserves, got %+v", wd)
		}
		if !h.mgr.IsRunning() {
			t.Fatal("expected winws restored while monitoring remains active after NetChanged")
		}
	})

	t.Run("cancel_during_fallback_preserves_state_and_restores_winws", func(t *testing.T) {
		entered := make(chan struct{})
		var once sync.Once
		h := newHealthTestHarness(t, nil, func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
			if id == DefaultStrategyID {
				return StrategyProbeResult{Passed: false}, nil
			}
			once.Do(func() { close(entered) })
			<-ctx.Done()
			return StrategyProbeResult{}, ctx.Err()
		})
		ctx := context.Background()
		h.startHealthy(t)
		h.mgr.CheckStrategy()
		<-entered

		res, err := h.mgr.CancelAutoProbe(ctx, "")
		if err != nil || !res.GetCancelled() {
			t.Fatalf("expected CancelAutoProbe=true, got %+v err=%v", res, err)
		}
		h.mgr.probeWG.Wait()

		wd := h.mgr.WatchdogStatus(time.Time{})
		if wd.GetActiveStrategyId() != DefaultStrategyID {
			t.Fatalf("expected active strategy %q preserved on cancel, got %q", DefaultStrategyID, wd.GetActiveStrategyId())
		}
		if !h.mgr.IsRunning() {
			t.Fatal("expected winws restored after user cancel while monitoring")
		}
	})
}

func TestProbeHoldsOwnershipUntilRestartCompletes(t *testing.T) {
	tests := []struct {
		name         string
		secondAction string
	}{
		{name: "stop_waits_for_final_restart", secondAction: "stop"},
		{name: "second_autoprobe_waits_for_final_restart", secondAction: "autoprobe"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var blockRestart atomic.Bool
			var secondProbeStarted atomic.Bool
			inRestart := make(chan struct{})
			releaseRestart := make(chan struct{})
			var restartOnce sync.Once
			var probeRound atomic.Int32

			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.StopOnFirstPass = true
				cfg.ArgsBuilder = func(_, strat string, _ enginev1.ZapretGameFilterMode, _ enginev1.ZapretIpsetMode) ([]string, error) {
					if blockRestart.Load() && strat == "general" {
						restartOnce.Do(func() { close(inRestart) })
						<-releaseRestart
					}
					return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
				}
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if probeRound.Load() >= 2 {
					secondProbeStarted.Store(true)
				}
				return StrategyProbeResult{Passed: id == "general", Score: 100, LatencyMs: 5}, nil
			})

			ctx := context.Background()
			h.startHealthy(t)
			blockRestart.Store(true)
			probeRound.Store(1)
			if _, err := h.mgr.StartAutoProbe(ctx); err != nil {
				t.Fatal(err)
			}

			select {
			case <-inRestart:
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for final restart ArgsBuilder barrier")
			}

			actionDone := make(chan error, 1)
			go func() {
				if tc.secondAction == "stop" {
					actionDone <- h.mgr.Stop(ctx)
					return
				}
				probeRound.Store(2)
				_, err := h.mgr.StartAutoProbe(ctx)
				actionDone <- err
			}()

			// While final restart is blocked inside ArgsBuilder, Stop/StartAutoProbe must NOT return or start probing.
			select {
			case err := <-actionDone:
				close(releaseRestart)
				t.Fatalf("%s returned before final restart finished: err=%v", tc.secondAction, err)
			case <-time.After(100 * time.Millisecond):
			}
			if tc.secondAction == "autoprobe" && secondProbeStarted.Load() {
				close(releaseRestart)
				t.Fatal("second auto-probe started while first probe was still restoring winws")
			}

			close(releaseRestart)
			select {
			case err := <-actionDone:
				if err != nil {
					t.Fatalf("%s failed: %v", tc.secondAction, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("timed out waiting for %s to finish", tc.secondAction)
			}
			h.mgr.probeWG.Wait()

			if tc.secondAction == "stop" && h.mgr.IsRunning() {
				t.Fatal("winws still running after Stop returned")
			}
		})
	}
}

func TestManualSetConfigOverridesExplicitAutoProbe(t *testing.T) {
	enteredLast := make(chan struct{})
	var lastOnce sync.Once
	var totalStrats atomic.Int32
	var seen atomic.Int32

	h := newHealthTestHarness(t, nil, func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
		n := seen.Add(1)
		if n >= totalStrats.Load() {
			lastOnce.Do(func() { close(enteredLast) })
			<-ctx.Done()
			return StrategyProbeResult{Passed: id == "general", Score: 100, LatencyMs: 1}, ctx.Err()
		}
		return StrategyProbeResult{Passed: id == "general", Score: 100, LatencyMs: 5}, nil
	})
	totalStrats.Store(int32(len(h.mgr.AllowedStrategyIDs())))

	ctx := context.Background()
	if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.mgr.StartAutoProbe(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-enteredLast:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for last auto-probe step")
	}

	st, err := h.mgr.SetConfig(ctx, &enginev1.SetZapretConfigRequest{
		StrategyId:    "general-alt13",
		SelectionMode: enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL,
	})
	if err != nil {
		t.Fatalf("SetConfig(MANUAL): %v", err)
	}
	if st.GetActiveStrategyId() != "general-alt13" {
		t.Fatalf("SetConfig ActiveStrategyId=%q, want general-alt13", st.GetActiveStrategyId())
	}
	h.mgr.probeWG.Wait()

	wd := h.mgr.WatchdogStatus(time.Time{})
	if wd.GetActiveStrategyId() != "general-alt13" || !wd.GetManualMode() {
		t.Fatalf("manual selection overwritten by stale auto-probe: %+v", wd)
	}
	if !h.mgr.IsRunning() {
		t.Fatal("expected winws running with manual strategy")
	}
}

func TestReserveLaunchFailureFallsBackToNextReserveAndFullProbe(t *testing.T) {
	tests := []struct {
		name           string
		failLaunchIDs  map[string]bool
		passingCheck   map[string]bool
		wantActive     string
		wantSwitchKind enginev1.ZapretWatchdogEventKind
		wantRejected   []string
	}{
		{
			name:          "first_reserve_fails_startup_grace_second_reserve_activates",
			failLaunchIDs: map[string]bool{"general-alt2": true},
			passingCheck: map[string]bool{
				"general":       false,
				"general-alt2":  true,
				"general-alt13": true,
			},
			wantActive:     "general-alt13",
			wantSwitchKind: enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
			wantRejected:   []string{"general-alt2"},
		},
		{
			name:          "all_reserves_fail_launch_falls_back_to_full_probe",
			failLaunchIDs: map[string]bool{"general-alt2": true, "general-alt13": true, "general-fake-tls-auto": true},
			passingCheck: map[string]bool{
				"general":               false,
				"general-alt2":          true,
				"general-alt13":         true,
				"general-fake-tls-auto": true,
				"general-alt":           true,
			},
			wantActive:     "general-alt",
			wantSwitchKind: enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
			wantRejected:   []string{"general-alt2", "general-alt13", "general-fake-tls-auto"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var phaseInitial atomic.Bool
			phaseInitial.Store(true)

			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.ReserveTTL = 30 * time.Minute
				cfg.HealthConfirmations = 2
				cfg.ArgsBuilder = func(_, strat string, _ enginev1.ZapretGameFilterMode, _ enginev1.ZapretIpsetMode) ([]string, error) {
					if !phaseInitial.Load() && tc.failLaunchIDs[strat] {
						// Causes helper binary to exit immediately during startup grace period.
						return []string{"-invalid-flag-for-startup-grace-test"}, nil
					}
					return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
				}
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if phaseInitial.Load() {
					scores := map[string]int{
						"general":               100,
						"general-alt2":          90,
						"general-alt13":         80,
						"general-fake-tls-auto": 70,
						"general-alt":           10,
					}
					return StrategyProbeResult{Passed: true, Score: scores[id], LatencyMs: 10}, nil
				}
				return StrategyProbeResult{Passed: tc.passingCheck[id], Score: 50, LatencyMs: 15}, nil
			})

			sub, _, _ := h.bus.Subscribe(0, 64)
			defer h.bus.Unsubscribe(sub)

			ctx := context.Background()
			if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			resp, err := h.mgr.StartAutoProbe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			waitAutoProbeDone(t, sub, resp.GetOperationId())
			h.mgr.probeWG.Wait()

			phaseInitial.Store(false)
			h.mgr.CheckStrategy()
			h.mgr.probeWG.Wait()

			wd := h.mgr.WatchdogStatus(time.Time{})
			if wd.GetActiveStrategyId() != tc.wantActive {
				t.Fatalf("ActiveStrategyId=%q, want %q (history=%+v)", wd.GetActiveStrategyId(), tc.wantActive, wd.GetHistory())
			}
			if !h.mgr.IsRunning() {
				t.Fatal("expected winws running after activating working fallback")
			}
			if wd.GetLastSwitch() == nil || wd.GetLastSwitch().GetKind() != tc.wantSwitchKind {
				t.Fatalf("LastSwitch=%+v, want kind %v", wd.GetLastSwitch(), tc.wantSwitchKind)
			}
			var gotRejected []string
			for _, rec := range wd.GetHistory() {
				if rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED &&
					rec.GetReason() == "reserve_launch_failed" {
					gotRejected = append(gotRejected, rec.GetToStrategyId())
				}
			}
			if !slices.Equal(gotRejected, tc.wantRejected) {
				t.Fatalf("rejected reserves=%v, want %v (history=%+v)", gotRejected, tc.wantRejected, wd.GetHistory())
			}
		})
	}
}

func TestPauseAndResumeWatchdogAbortsLiveCheck(t *testing.T) {
	entered := make(chan struct{})
	var once sync.Once
	var probeCalls atomic.Int32

	h := newHealthTestHarness(t, func(cfg *Config) {
		cfg.HealthConfirmations = 2
	}, func(ctx context.Context, _ string, _ []string) (StrategyProbeResult, error) {
		probeCalls.Add(1)
		once.Do(func() { close(entered) })
		<-ctx.Done()
		return StrategyProbeResult{Passed: false}, ctx.Err()
	})

	h.startHealthy(t)
	pid := h.mgr.LastPID()
	h.mgr.CheckStrategy()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for live check")
	}

	h.mgr.PauseWatchdog()
	h.mgr.probeWG.Wait()

	// While paused, CheckStrategy is a no-op and active winws was not interrupted or quarantined.
	h.mgr.CheckStrategy()
	h.mgr.probeWG.Wait()
	wd := h.mgr.WatchdogStatus(time.Time{})
	if wd.GetActive() || wd.GetQuarantinedCount() != 0 || !h.mgr.IsRunning() || h.mgr.LastPID() != pid || probeCalls.Load() != 1 {
		t.Fatalf("unexpected state while paused: wd=%+v running=%v pid=%d/%d calls=%d", wd, h.mgr.IsRunning(), h.mgr.LastPID(), pid, probeCalls.Load())
	}

	// Resume re-enables monitoring cleanly.
	h.mgr.ResumeWatchdog()
	if !h.mgr.WatchdogStatus(time.Time{}).GetActive() {
		t.Fatal("expected watchdog active after ResumeWatchdog")
	}
}

func seedActiveWithReserves(
	t *testing.T,
	h *healthTestHarness,
	phaseInitial *atomic.Bool,
) string {
	t.Helper()
	phaseInitial.Store(true)
	sub, _, _ := h.bus.Subscribe(0, 64)
	defer h.bus.Unsubscribe(sub)

	ctx := context.Background()
	if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatal(err)
	}
	resp, err := h.mgr.StartAutoProbe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waitAutoProbeDone(t, sub, resp.GetOperationId())
	h.mgr.probeWG.Wait()
	phaseInitial.Store(false)

	active := h.mgr.WatchdogStatus(time.Time{}).GetActiveStrategyId()
	if active == "" {
		t.Fatal("expected active strategy after initial probe")
	}
	return active
}

func TestReserveCancelDuringLaunch(t *testing.T) {
	tests := []struct {
		name           string
		blockInBuilder bool
		grace          time.Duration
		wantNoLaunchB  bool
	}{
		{
			name:           "cancel_during_args_builder",
			blockInBuilder: true,
			grace:          0,
			wantNoLaunchB:  true,
		},
		{
			name:           "cancel_during_startup_grace",
			blockInBuilder: false,
			grace:          1500 * time.Millisecond,
			wantNoLaunchB:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var phaseInitial atomic.Bool
			var enteredLaunchB atomic.Bool
			launchBReady := make(chan struct{})
			releaseLaunchB := make(chan struct{})
			var launchBOnce sync.Once
			var launchCountB atomic.Int32
			var seenProbeB atomic.Bool

			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.ReserveTTL = 30 * time.Minute
				cfg.HealthConfirmations = 2
				cfg.StartupGracePeriod = 0
				cfg.ArgsBuilder = func(_, strat string, _ enginev1.ZapretGameFilterMode, _ enginev1.ZapretIpsetMode) ([]string, error) {
					if !phaseInitial.Load() && strat == "general-alt2" && seenProbeB.Load() {
						launchCountB.Add(1)
						launchBOnce.Do(func() {
							enteredLaunchB.Store(true)
							close(launchBReady)
						})
						if tc.blockInBuilder {
							<-releaseLaunchB
						}
					}
					return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
				}
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if phaseInitial.Load() {
					scores := map[string]int{
						"general":       100,
						"general-alt2":  90,
						"general-alt13": 80,
					}
					return StrategyProbeResult{Passed: scores[id] > 0, Score: scores[id], LatencyMs: 10}, nil
				}
				if id == "general-alt2" {
					seenProbeB.Store(true)
					return StrategyProbeResult{Passed: true, Score: 90, LatencyMs: 10}, nil
				}
				return StrategyProbeResult{Passed: false, LatencyMs: 10}, nil
			})

			activeA := seedActiveWithReserves(t, h, &phaseInitial)
			if activeA != "general" {
				t.Fatalf("activeA=%q, want general", activeA)
			}
			epochBefore := h.mgr.netEpoch.Load()
			genBefore := h.mgr.configGen.Load()
			if tc.grace > 0 {
				h.mgr.cfg.StartupGracePeriod = tc.grace
			}

			h.mgr.CheckStrategy()
			select {
			case <-launchBReady:
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for reserve B permanent launch")
			}

			if !tc.blockInBuilder {
				deadline := time.Now().Add(2 * time.Second)
				for !h.mgr.IsRunning() && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
				if !h.mgr.IsRunning() {
					t.Fatal("expected reserve B to enter startup grace running state")
				}
			}

			cancelDone := make(chan *enginev1.CancelStepOperationResponse, 1)
			cancelErr := make(chan error, 1)
			go func() {
				res, err := h.mgr.CancelAutoProbe(context.Background(), "")
				cancelErr <- err
				cancelDone <- res
			}()

			if tc.blockInBuilder {
				// Wait briefly so CancelAutoProbe invokes stop() before releasing the builder barrier.
				time.Sleep(80 * time.Millisecond)
				close(releaseLaunchB)
			}

			select {
			case err := <-cancelErr:
				if err != nil {
					t.Fatalf("CancelAutoProbe error: %v", err)
				}
				res := <-cancelDone
				if !res.GetCancelled() {
					t.Fatal("expected CancelAutoProbe Cancelled=true")
				}
			case <-time.After(4 * time.Second):
				if tc.blockInBuilder && !enteredLaunchB.Load() {
					close(releaseLaunchB)
				}
				t.Fatal("timed out waiting for CancelAutoProbe")
			}
			h.mgr.probeWG.Wait()

			if !h.mgr.IsRunning() {
				t.Fatal("expected previous strategy A restored and running after probe cancel")
			}
			if h.mgr.netEpoch.Load() != epochBefore || h.mgr.configGen.Load() != genBefore {
				t.Fatalf("cancel changed epoch/gen: epoch=%d->%d gen=%d->%d", epochBefore, h.mgr.netEpoch.Load(), genBefore, h.mgr.configGen.Load())
			}
			wd := h.mgr.WatchdogStatus(time.Time{})
			if !wd.GetActive() {
				t.Fatal("expected monitoring to stay active after CancelAutoProbe")
			}
			if wd.GetActiveStrategyId() != activeA {
				t.Fatalf("ActiveStrategyId=%q, want %q (history=%+v)", wd.GetActiveStrategyId(), activeA, wd.GetHistory())
			}
			for _, rec := range wd.GetHistory() {
				if rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED {
					t.Fatalf("unexpected RESERVE_ACTIVATED after cancel: %+v", rec)
				}
				if rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED && rec.GetToStrategyId() == "general-alt2" {
					t.Fatalf("reserve B falsely rejected after cancel: %+v", rec)
				}
			}
			var gotReserves []string
			for _, r := range wd.GetReserves() {
				gotReserves = append(gotReserves, r.GetStrategyId())
			}
			if !slices.Contains(gotReserves, "general-alt2") {
				t.Fatalf("expected reserve B preserved after cancel, got %v", gotReserves)
			}
			if wd.GetQuarantinedCount() != 1 || wd.GetQuarantined()[0].GetStrategyId() != activeA {
				t.Fatalf("expected only %q quarantined, got %+v", activeA, wd.GetQuarantined())
			}
			if tc.wantNoLaunchB && launchCountB.Load() != 1 {
				t.Fatalf("expected single blocked ArgsBuilder call for B, got %d", launchCountB.Load())
			}
		})
	}
}

func TestReserveUserListRestartSerialization(t *testing.T) {
	var phaseInitial atomic.Bool
	var seenProbeB atomic.Bool
	var seenProbeC atomic.Bool
	launchBReady := make(chan struct{})
	var launchBOnce sync.Once

	h := newHealthTestHarness(t, func(cfg *Config) {
		cfg.ReserveTTL = 30 * time.Minute
		cfg.HealthConfirmations = 2
		cfg.ArgsBuilder = func(_, strat string, _ enginev1.ZapretGameFilterMode, _ enginev1.ZapretIpsetMode) ([]string, error) {
			if !phaseInitial.Load() && strat == "general-alt2" && seenProbeB.Load() {
				launchBOnce.Do(func() { close(launchBReady) })
			}
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		}
	}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
		if phaseInitial.Load() {
			scores := map[string]int{
				"general":       100,
				"general-alt2":  90,
				"general-alt13": 80,
			}
			return StrategyProbeResult{Passed: scores[id] > 0, Score: scores[id], LatencyMs: 10}, nil
		}
		switch id {
		case "general-alt2":
			seenProbeB.Store(true)
			return StrategyProbeResult{Passed: true, Score: 90, LatencyMs: 10}, nil
		case "general-alt13":
			seenProbeC.Store(true)
			return StrategyProbeResult{Passed: true, Score: 80, LatencyMs: 10}, nil
		default:
			return StrategyProbeResult{Passed: false, LatencyMs: 10}, nil
		}
	})

	activeA := seedActiveWithReserves(t, h, &phaseInitial)
	if activeA != "general" {
		t.Fatalf("activeA=%q, want general", activeA)
	}
	// Hold reserve B in startup grace long enough for WriteUserList to interrupt it.
	h.mgr.cfg.StartupGracePeriod = 1500 * time.Millisecond

	h.mgr.CheckStrategy()
	select {
	case <-launchBReady:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for reserve B launch")
	}
	deadline := time.Now().Add(2 * time.Second)
	for !h.mgr.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !h.mgr.IsRunning() {
		t.Fatal("expected reserve B running in startup grace")
	}

	ctx := context.Background()
	if _, err := h.mgr.WriteUserList(ctx, []string{"race-safe.example"}); err != nil {
		t.Fatalf("WriteUserList: %v", err)
	}
	h.mgr.probeWG.Wait()

	if seenProbeC.Load() {
		t.Fatal("watchdog probed reserve C concurrently after WriteUserList interrupted reserve B")
	}
	if !h.mgr.IsRunning() {
		t.Fatal("expected winws running with strategy A after WriteUserList")
	}
	wd := h.mgr.WatchdogStatus(time.Time{})
	if wd.GetActiveStrategyId() != activeA {
		t.Fatalf("ActiveStrategyId=%q, want %q (history=%+v)", wd.GetActiveStrategyId(), activeA, wd.GetHistory())
	}
	if len(wd.GetReserves()) != 0 {
		t.Fatalf("expected reserves invalidated by WriteUserList, got %+v", wd.GetReserves())
	}
	for _, rec := range wd.GetHistory() {
		if rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED ||
			rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED {
			t.Fatalf("unexpected reserve event after WriteUserList cancel: %+v", rec)
		}
	}
	lines, _, err := ReadUserList(h.dir)
	if err != nil || !slices.Equal(lines, []string{"race-safe.example"}) {
		t.Fatalf("ReadUserList=(%v, %v), want [race-safe.example]", lines, err)
	}
	// Candidate override must never silently succeed while another winws is already running.
	if err := h.mgr.startWinwsForStrategy(ctx, "general-alt13", nil); err == nil {
		t.Fatal("expected startWinwsForStrategy with candidate override to fail when winws is already running")
	}
}

func TestReserveCatalogRestartSerialization(t *testing.T) {
	tests := []struct {
		name        string
		isRollback  bool
		wantVersion string
	}{
		{name: "rollback_cancels_reserve_loop", isRollback: true, wantVersion: "1.10.4"},
		{name: "install_or_update_cancels_reserve_loop", isRollback: false, wantVersion: "1.10.5"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			zipV1, shaV1 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.4"))
			zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.5"))
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1.zip":
					_, _ = w.Write(zipV1)
				case "/v2.zip":
					_, _ = w.Write(zipV2)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)

			var activeVer atomic.Value
			activeVer.Store(ReleaseAsset{Version: "1.10.4", DownloadURL: srv.URL + "/v1.zip", SHA256: shaV1})

			var phaseInitial atomic.Bool
			var seenProbeB atomic.Bool
			var seenProbeC atomic.Bool
			launchBReady := make(chan struct{})
			var launchBOnce sync.Once

			root := t.TempDir()
			dataDir := filepath.Join(root, "data")
			zapDir := filepath.Join(root, "zapret")
			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.DataDir = dataDir
				cfg.ZapretDir = zapDir
				cfg.AllowInsecureTestURLs = true
				cfg.ReserveTTL = 30 * time.Minute
				cfg.HealthConfirmations = 2
				cfg.ReleaseResolver = func(context.Context) (ReleaseAsset, error) {
					return activeVer.Load().(ReleaseAsset), nil
				}
				cfg.ArgsBuilder = func(_, strat string, _ enginev1.ZapretGameFilterMode, _ enginev1.ZapretIpsetMode) ([]string, error) {
					if !phaseInitial.Load() && strat == "general-alt2" && seenProbeB.Load() {
						launchBOnce.Do(func() { close(launchBReady) })
					}
					return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
				}
			}, func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				if phaseInitial.Load() {
					scores := map[string]int{
						"general":       100,
						"general-alt2":  90,
						"general-alt13": 80,
					}
					return StrategyProbeResult{Passed: scores[id] > 0, Score: scores[id], LatencyMs: 10}, nil
				}
				switch id {
				case "general-alt2":
					seenProbeB.Store(true)
					return StrategyProbeResult{Passed: true, Score: 90, LatencyMs: 10}, nil
				case "general-alt13":
					seenProbeC.Store(true)
					return StrategyProbeResult{Passed: true, Score: 80, LatencyMs: 10}, nil
				default:
					return StrategyProbeResult{Passed: false, LatencyMs: 10}, nil
				}
			})

			ctx := context.Background()
			if _, err := h.mgr.InstallOrUpdate(ctx, InstallOptions{ConsentGranted: true}); err != nil {
				t.Fatalf("install v1: %v", err)
			}
			activeVer.Store(ReleaseAsset{Version: "1.10.5", DownloadURL: srv.URL + "/v2.zip", SHA256: shaV2})
			if tc.isRollback {
				if _, err := h.mgr.InstallOrUpdate(ctx, InstallOptions{ConsentGranted: true}); err != nil {
					t.Fatalf("install v2: %v", err)
				}
			}

			activeA := seedActiveWithReserves(t, h, &phaseInitial)
			if activeA != "general" {
				t.Fatalf("activeA=%q, want general", activeA)
			}
			h.mgr.cfg.StartupGracePeriod = 1500 * time.Millisecond

			h.mgr.CheckStrategy()
			select {
			case <-launchBReady:
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for reserve B launch")
			}
			deadline := time.Now().Add(2 * time.Second)
			for !h.mgr.IsRunning() && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if !h.mgr.IsRunning() {
				t.Fatal("expected reserve B running in startup grace")
			}

			var st *enginev1.ZapretStatus
			var err error
			if tc.isRollback {
				st, err = h.mgr.Rollback(ctx)
			} else {
				st, err = h.mgr.InstallOrUpdate(ctx, InstallOptions{ConsentGranted: true})
			}
			if err != nil {
				t.Fatalf("catalog restart (%s): %v", tc.name, err)
			}
			h.mgr.probeWG.Wait()

			if st.GetVersion() != tc.wantVersion {
				t.Fatalf("version=%q, want %q", st.GetVersion(), tc.wantVersion)
			}
			if seenProbeC.Load() {
				t.Fatalf("watchdog probed reserve C concurrently after %s interrupted reserve B", tc.name)
			}
			if !h.mgr.IsRunning() {
				t.Fatalf("expected winws running with strategy A after %s", tc.name)
			}
			wd := h.mgr.WatchdogStatus(time.Time{})
			if wd.GetActiveStrategyId() != activeA {
				t.Fatalf("ActiveStrategyId=%q, want %q (history=%+v)", wd.GetActiveStrategyId(), activeA, wd.GetHistory())
			}
			if len(wd.GetReserves()) != 0 {
				t.Fatalf("expected reserves invalidated by %s, got %+v", tc.name, wd.GetReserves())
			}
			for _, rec := range wd.GetHistory() {
				if rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED ||
					rec.GetKind() == enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED {
					t.Fatalf("unexpected reserve event after %s cancel: %+v", tc.name, rec)
				}
			}
		})
	}
}

func TestResumeWatchdogWaitsForSlotOwner(t *testing.T) {
	tests := []struct {
		name           string
		slotAction     func(*Manager)
		interrupt      func(*Manager)
		wantRunning    bool
		wantMonitoring bool
		wantPaused     bool
		wantStrategy   string
	}{
		{
			name: "manual_set_config_restores_selected_strategy",
			slotAction: func(m *Manager) {
				m.mu.Lock()
				m.state.ActiveStrategyID = "general-alt2"
				m.state.ManualMode = true
				m.configGen.Add(1)
				m.mu.Unlock()
			},
			wantRunning:    true,
			wantMonitoring: true,
			wantPaused:     false,
			wantStrategy:   "general-alt2",
		},
		{
			name: "write_user_list_restores_active_strategy",
			slotAction: func(m *Manager) {
				m.mu.Lock()
				m.configGen.Add(1)
				m.mu.Unlock()
			},
			wantRunning:    true,
			wantMonitoring: true,
			wantPaused:     false,
		},
		{
			name: "stop_while_waiting_does_not_start_winws",
			slotAction: func(m *Manager) {
				m.mu.Lock()
				m.state.ActiveStrategyID = "general-alt2"
				m.state.ManualMode = true
				m.configGen.Add(1)
				m.mu.Unlock()
			},
			interrupt: func(m *Manager) {
				_ = m.Stop(context.Background())
			},
			wantRunning:    false,
			wantMonitoring: false,
			wantPaused:     false,
			wantStrategy:   "general-alt2",
		},
		{
			name: "pause_while_waiting_does_not_start_winws",
			slotAction: func(m *Manager) {
				m.mu.Lock()
				m.configGen.Add(1)
				m.mu.Unlock()
			},
			interrupt: func(m *Manager) {
				m.PauseWatchdog()
			},
			wantRunning:    false,
			wantMonitoring: false,
			wantPaused:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHealthTestHarness(t, func(cfg *Config) {
				cfg.StartupGracePeriod = 0
			}, func(ctx context.Context, _ string, _ []string) (StrategyProbeResult, error) {
				<-ctx.Done()
				return StrategyProbeResult{Passed: false}, ctx.Err()
			})

			ctx := context.Background()
			if err := h.mgr.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
				t.Fatal(err)
			}
			wantStrategy := tc.wantStrategy
			if wantStrategy == "" {
				wantStrategy = h.mgr.WatchdogStatus(time.Time{}).GetActiveStrategyId()
			}
			// Simulate Hybrid pause that interrupted fallback after stopping A (running=false, paused=true).
			h.mgr.PauseWatchdog()
			if err := h.mgr.stopProcess(ctx); err != nil {
				t.Fatal(err)
			}
			h.mgr.NotifyNetChanged()
			h.mgr.cfg.StrategyProber = func(_ context.Context, id string, _ []string) (StrategyProbeResult, error) {
				return StrategyProbeResult{Passed: id == wantStrategy}, nil
			}

			// Hold the probe slot as SetConfig/WriteUserList would when wasRunning=false.
			releaseSlot, err := h.mgr.cancelAndClaimProbeSlot(ctx, true)
			if err != nil {
				t.Fatalf("cancelAndClaimProbeSlot: %v", err)
			}

			resumed := make(chan struct{})
			go func() {
				defer close(resumed)
				h.mgr.ResumeWatchdog()
			}()

			select {
			case <-resumed:
			case <-time.After(time.Second):
				releaseSlot()
				t.Fatal("ResumeWatchdog blocked the actor on the occupied slot")
			}
			waitFlag := func(wantPaused, wantMonitoring bool) {
				t.Helper()
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) {
					h.mgr.probeMu.Lock()
					gotPaused, gotMonitoring := h.mgr.pausedMonitoring, h.mgr.monitoring
					h.mgr.probeMu.Unlock()
					if gotPaused == wantPaused && gotMonitoring == wantMonitoring {
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
				t.Fatalf("timed out waiting for paused=%v monitoring=%v", wantPaused, wantMonitoring)
			}
			waitFlag(false, true)

			var interrupted chan struct{}
			if tc.interrupt != nil {
				interrupted = make(chan struct{})
				go func() {
					defer close(interrupted)
					tc.interrupt(h.mgr)
				}()
				waitFlag(tc.wantPaused, tc.wantMonitoring)
			}

			// Mutate state like the slot owner does when running=false, then release without starting winws.
			tc.slotAction(h.mgr)
			updated := make(chan struct{}, 1)
			h.mgr.SetOnWatchdogUpdate(func() {
				select {
				case updated <- struct{}{}:
				default:
				}
			})
			releaseSlot()

			select {
			case <-updated:
			case <-time.After(4 * time.Second):
				t.Fatal("missing watchdog update after slot release")
			}
			if interrupted != nil {
				select {
				case <-interrupted:
				case <-time.After(4 * time.Second):
					t.Fatal("interrupt call deadlocked waiting for slot release")
				}
			}

			h.mgr.probeMu.Lock()
			gotPaused, gotMonitoring := h.mgr.pausedMonitoring, h.mgr.monitoring
			h.mgr.probeMu.Unlock()
			h.mgr.probeWG.Wait()
			if h.mgr.IsRunning() != tc.wantRunning {
				t.Fatalf("IsRunning=%v, want %v", h.mgr.IsRunning(), tc.wantRunning)
			}
			if gotMonitoring != tc.wantMonitoring || gotPaused != tc.wantPaused {
				t.Fatalf("monitoring=%v paused=%v, want monitoring=%v paused=%v", gotMonitoring, gotPaused, tc.wantMonitoring, tc.wantPaused)
			}
			if got := h.mgr.WatchdogStatus(time.Time{}).GetActiveStrategyId(); got != wantStrategy {
				t.Fatalf("ActiveStrategyId=%q, want %q", got, wantStrategy)
			}
		})
	}
}
