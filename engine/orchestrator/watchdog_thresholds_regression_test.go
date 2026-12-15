package orchestrator_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

type expvarMetricsAdapter struct {
	*libxray.FakeAdapter
	metricsPort int
}

func (a *expvarMetricsAdapter) GetFreePorts(count int, excludePorts []int) ([]int, error) {
	if count == 3 && a.metricsPort > 0 {
		ex := append([]int(nil), excludePorts...)
		ex = append(ex, a.metricsPort)
		ports, err := a.FakeAdapter.GetFreePorts(3, ex)
		if err != nil {
			return nil, err
		}
		ports[1] = a.metricsPort
		return ports, nil
	}
	return a.FakeAdapter.GetFreePorts(count, excludePorts)
}

func TestActorWatchdog_NetChangedSoftStartUsesProfileAndPreservesOverrides(t *testing.T) {
	runBoundaryCheck := func(
		t *testing.T,
		profile enginev1.WatchdogPowerProfile,
		detOverride watchdog.DetectorConfig,
		extraOpts []orchestrator.Option,
		expectDuration time.Duration,
	) {
		t.Helper()

		dir := t.TempDir()
		thPath := filepath.Join(dir, watchdog.DefaultThresholdsFileName)
		if err := os.WriteFile(thPath, []byte(`{
			"normal": { "net_changed_soft_start_ms": 30000 },
			"eco": { "net_changed_soft_start_ms": 20000 }
		}`), 0o600); err != nil {
			t.Fatalf("write thresholds.json: %v", err)
		}

		var up, down atomic.Uint64
		var polls atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			polls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"stats": map[string]any{
					"outbound": map[string]any{
						"proxy-de": watchdog.TrafficCounters{
							Uplink:   up.Load(),
							Downlink: down.Load(),
						},
					},
				},
			})
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		mPort, _ := strconv.Atoi(u.Port())

		st, ss, vault := openTestActorStore(t)
		fake := &expvarMetricsAdapter{
			FakeAdapter: libxray.NewFakeAdapter(),
			metricsPort: mPort,
		}
		entryA, _ := seedTwoServers(t, ss, fake.FakeAdapter)

		clk := watchdog.NewSyntheticClock(time.Time{})
		wd := watchdog.New(watchdog.Config{
			Clock:          clk,
			ThresholdsPath: thPath,
			PollInterval:   time.Hour,
			DetectorConfig: detOverride,
		})
		defer func() { _ = wd.Close() }()

		opts := []orchestrator.Option{
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithWatchdog(wd),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
			})),
		}
		opts = append(opts, extraOpts...)

		actor, err := orchestrator.NewActor(opts...)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		next := orchestrator.DefaultSettings()
		next.WatchdogProfile = profile
		if _, _, err := actor.SetSettings(context.Background(), next); err != nil {
			t.Fatalf("SetSettings: %v", err)
		}

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		if err := actor.ReportOsSuspend(context.Background()); err != nil {
			t.Fatalf("ReportOsSuspend: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

		polls.Store(0)
		up.Store(0)
		down.Store(0)

		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
			IfName:      "Ethernet",
			Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
		}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// Let runSessionLoop complete its single immediate startup poll before driving clock synchronously.
		deadline := time.Now().Add(1500 * time.Millisecond)
		for polls.Load() < 1 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}

		if _, err := wd.Step(context.Background()); err != nil {
			t.Fatalf("baseline Step after NetChanged: %v", err)
		}

		// Just before expectDuration: soft-start MUST still be active.
		clk.Advance(expectDuration - time.Second)
		up.Store(1024)
		down.Store(16384)
		decBefore, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("Step before boundary (%s): %v", expectDuration-time.Second, err)
		}
		if !decBefore.InSoftStart {
			t.Fatalf("expected InSoftStart=true at +%s (want boundary %s), got %+v", expectDuration-time.Second, expectDuration, decBefore)
		}

		// Exactly at expectDuration: soft-start MUST expire.
		clk.Advance(time.Second)
		up.Store(2048)
		decAt, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("Step at boundary (%s): %v", expectDuration, err)
		}
		if decAt.InSoftStart {
			t.Fatalf("expected InSoftStart=false at +%s (boundary %s), got %+v", expectDuration, expectDuration, decAt)
		}
	}

	t.Run("eco_profile_20s_boundary_via_actor", func(t *testing.T) {
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			nil,
			20*time.Second,
		)
	})

	t.Run("explicit_actor_timers_override_wins_over_profile", func(t *testing.T) {
		tm := orchestrator.DefaultTimers()
		tm.Phase2VerifyTimeout = 200 * time.Millisecond
		tm.NetChangedSoftStart = 12 * time.Second
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			[]orchestrator.Option{orchestrator.WithTimers(tm)},
			12*time.Second,
		)
	})

	t.Run("explicit_actor_timers_30s_override_wins_over_eco_20s", func(t *testing.T) {
		tm := orchestrator.DefaultTimers()
		tm.Phase2VerifyTimeout = 200 * time.Millisecond
		tm.NetChangedSoftStart = 30 * time.Second
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			[]orchestrator.Option{orchestrator.WithTimers(tm)},
			30*time.Second,
		)
	})

	t.Run("with_timers_zero_net_changed_inherits_eco_20s", func(t *testing.T) {
		tm := orchestrator.DefaultTimers()
		tm.Phase2VerifyTimeout = 200 * time.Millisecond
		tm.NetChangedSoftStart = 0
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			[]orchestrator.Option{orchestrator.WithTimers(tm)},
			20*time.Second,
		)
	})

	t.Run("explicit_with_net_changed_soft_start_30s_wins_over_eco_20s", func(t *testing.T) {
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			[]orchestrator.Option{orchestrator.WithNetChangedSoftStart(30 * time.Second)},
			30*time.Second,
		)
	})

	t.Run("with_net_changed_soft_start_zero_clears_explicit_timers_to_inherit_eco_20s", func(t *testing.T) {
		tm := orchestrator.DefaultTimers()
		tm.NetChangedSoftStart = 30 * time.Second
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{},
			[]orchestrator.Option{
				orchestrator.WithTimers(tm),
				orchestrator.WithNetChangedSoftStart(0),
			},
			20*time.Second,
		)
	})

	t.Run("explicit_watchdog_detector_config_override_wins_over_profile", func(t *testing.T) {
		runBoundaryCheck(
			t,
			enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			watchdog.DetectorConfig{NetChangedSoftStart: 25 * time.Second},
			nil,
			25*time.Second,
		)
	})
}
