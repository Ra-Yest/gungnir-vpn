package orchestrator_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator/runnertest"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

const testVlessConfigA = `{"remarks":"🇩🇪 Germany #1 | WI-FI","outbounds":[{"tag":"proxy-de","protocol":"vless","settings":{"vnext":[{"address":"de.example.invalid","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`
const testVlessConfigB = `{"remarks":"🇫🇮 Finland #2 | WI-FI","outbounds":[{"tag":"proxy-fi","protocol":"vless","settings":{"vnext":[{"address":"fi.example.invalid","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`

func TestInProcRunnerContract(t *testing.T) {
	runnertest.RunCoreRunnerContractTests(t, runnertest.Harness{
		NewRunner: func(_ *testing.T) orchestrator.CoreRunner {
			return orchestrator.NewInProcRunner(libxray.NewFakeAdapter())
		},
		ValidConfig: func(_ *testing.T, errorFilePath string) orchestrator.CoreStartConfig {
			return orchestrator.CoreStartConfig{
				ConfigJSON:    testVlessConfigA,
				ErrorFilePath: errorFilePath,
			}
		},
		TriggerCrash: func(_ *testing.T, runner orchestrator.CoreRunner, _ string, errorMsg string) {
			runner.(*orchestrator.InProcRunner).SimulateCrash(1, errorMsg)
		},
	})
}

func openTestActorStore(t *testing.T) (*store.Store, *store.SubscriptionStore, *store.Vault) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ss, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}
	v, err := store.NewVault(st)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	return st, ss, v
}

func seedTwoServers(t *testing.T, ss *store.SubscriptionStore, adapter libxray.Adapter) (string, string) {
	t.Helper()
	body := "[" + testVlessConfigA + "," + testVlessConfigB + "]"
	parser := subscription.NewParser(adapter)
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID:        "sub-1",
		StatusCode:            200,
		Headers:               http.Header{"Profile-Title": {"TestSub"}},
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
	return parsed.Entries[0].EntryID, parsed.Entries[1].EntryID
}

func waitForState(t *testing.T, actor *orchestrator.Actor, want enginev1.ConnectionState, timeout time.Duration) *enginev1.EngineStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := actor.Status(context.Background())
		if err == nil && st.GetState() == want {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	st, _ := actor.Status(context.Background())
	t.Fatalf("timed out waiting for state %v; current=%v", want, st.GetState())
	return nil
}

func TestActorInstantConnectTR01TrimmedTestXrayAndPersistence(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	const netFP = "wifi:1234567890ab"
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryA,
		NetFingerprint: netFP,
		LatencyMs:      42,
		VerifiedAtUnix: 1795600000,
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}

	probe := staticNetProbe{snap: netwatch.NetworkSnapshot{
		IfName:          "Wi-Fi",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		GatewayIPs:      []string{"192.168.1.1"},
		DNSServers:      []string{"192.168.1.1"},
		HasConnectivity: true,
	}}
	_, fp, err := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe}).Current(context.Background())
	if err != nil {
		t.Fatalf("Current netwatch: %v", err)
	}
	// Seed last_good for actual computed fingerprint too.
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryA,
		NetFingerprint: fp.FingerprintID,
		LatencyMs:      37,
		VerifiedAtUnix: 1795601000,
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache fp: %v", err)
	}

	obs := netwatch.NewObserver(netwatch.ObserverConfig{Probe: probe})
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithNetwatch(obs),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{
				Passed:      true,
				ExitIP:      "95.0.0.42",
				CountryCode: "DE",
				LatencyMs:   35,
				FirstByteAt: time.Now(),
			}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()
	_ = actor.RecordUIFirstFrame(context.Background(), time.Now())

	status, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	})
	if err != nil {
		t.Fatalf("Connect TR-01: %v", err)
	}
	if status.GetActiveEntryId() != entryA {
		t.Fatalf("expected active entry %s, got %s", entryA, status.GetActiveEntryId())
	}

	verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verified.GetExitIp() != "95.0.0.42" || verified.GetExitCountryCode() != "DE" {
		t.Fatalf("expected exit geo DE/95.0.0.42, got %+v", verified)
	}

	// Verify TR-01 did NOT call pingBatch and DID call trimmed testXray without api/metrics/tun.
	for _, c := range fake.Calls() {
		if c == "pingBatch" {
			t.Fatal("TR-01 Instant Connect must bypass Probing / pingBatch")
		}
	}
	trimmedCfg := fake.LastTestConfig()
	if trimmedCfg == "" || strings.Contains(trimmedCfg, `"metrics"`) || strings.Contains(trimmedCfg, `"api"`) || strings.Contains(trimmedCfg, `"utun10"`) {
		t.Fatalf("expected trimmed testXray without api/metrics/tun, got: %s", trimmedCfg)
	}

	// Verify timing markers & SQLite geo_cache persistence.
	timings, _ := actor.SessionTimings(context.Background())
	if timings.TUIFirstFrame.IsZero() || timings.TCoreSpawn.IsZero() || timings.TCoreReady.IsZero() || timings.TFirstByte.IsZero() || timings.TVerified.IsZero() {
		t.Fatalf("expected session phase timing markers populated: %+v", timings)
	}
	srv, err := ss.GetServer(context.Background(), entryA)
	if err != nil || srv.GeoCache == nil || srv.GeoCache.ExitIP != "95.0.0.42" {
		t.Fatalf("expected geo_cache persisted in SQLite, got %+v err=%v", srv, err)
	}

	if _, err := actor.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
}

func TestActorNoLastGoodProbingTR02BatchesAndStreamSort(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	_, entryB := seedTwoServers(t, ss, fake)

	var batchCount atomic.Int32
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		batchCount.Add(1)
		if len(req.Configs) > libxray.MaxPingBatchConfigs {
			return nil, errors.New("batch exceeded 5")
		}
		// Make entryB (index 1) significantly faster than entryA (index 0).
		return []libxray.PingResult{
			{Success: true, DelayMs: 180},
			{Success: true, DelayMs: 22},
		}, nil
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
	defer func() { _ = actor.Close() }()

	status, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	})
	if err != nil {
		t.Fatalf("Connect TR-02: %v", err)
	}
	if status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_PROBING {
		t.Fatalf("expected initial TR-02 state PROBING, got %v", status.GetState())
	}

	verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
	if verified.GetActiveEntryId() != entryB {
		t.Fatalf("expected fastest probed candidate %s, got %s", entryB, verified.GetActiveEntryId())
	}
	if batchCount.Load() == 0 {
		t.Fatal("expected pingBatch to be invoked during TR-02 Probing")
	}
}

func TestActorApplyingRollback15sAndRecovery(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryA,
		NetFingerprint: "other:0000",
		LatencyMs:      30,
		VerifiedAtUnix: 1795600000,
	}); err != nil {
		t.Fatalf("seed lastGood: %v", err)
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
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if p.IsAfterApply {
				return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT, Detail: "new MTU unreachable"}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 25}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Applying -> Verifying fails Phase 2 until 15s (60ms in test) Rollback restores previous settings!
	newSettings := orchestrator.DefaultSettings()
	newSettings.Mtu = 1400
	if _, hotApplied, err := actor.SetSettings(context.Background(), newSettings); err != nil || !hotApplied {
		t.Fatalf("SetSettings live apply failed: hot=%v err=%v", hotApplied, err)
	}

	stAfter := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if stAfter.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
		t.Fatalf("expected ROLLBACK_APPLIED reason after rollback, got %v", stAfter.GetReasonCode())
	}
	savedSettings, _ := actor.GetSettings(context.Background())
	if savedSettings.GetMtu() != 1500 {
		t.Fatalf("expected MTU rolled back to 1500, got %d", savedSettings.GetMtu())
	}
	// Verify TR-14 and TR-15 are recorded in timeline
	tl, err := actor.Timeline(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	var sawTR14, sawTR15 bool
	for _, e := range tl {
		if e.GetTransitionId() == "TR-14" {
			sawTR14 = true
		}
		if e.GetTransitionId() == "TR-15" {
			sawTR15 = true
		}
	}
	if !sawTR14 || !sawTR15 {
		t.Fatalf("expected TR-14 and TR-15 in timeline, got sawTR14=%v sawTR15=%v", sawTR14, sawTR15)
	}
}

func TestActorOfflineSuspendNetChangedAttentionAndFault3Failures(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	timers := orchestrator.DefaultTimers()
	timers.OfflineDebounce = 40 * time.Millisecond
	timers.Phase2VerifyTimeout = 200 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Offline after debounce
	if err := actor.NotifyRawNetworkDown(context.Background()); err != nil {
		t.Fatalf("NotifyRawNetworkDown: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)

	// OsSuspend -> Suspended, then NetChanged -> Switching -> Verifying -> ConnectedVerified
	if err := actor.ReportOsSuspend(context.Background()); err != nil {
		t.Fatalf("ReportOsSuspend: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_SUSPENDED, 2*time.Second)

	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Ethernet",
		Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
	}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// Attention stops retries and forbids direct Connect without ResetError
	if err := actor.ReportAttention(context.Background(), enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, "max devices"); err != nil {
		t.Fatalf("ReportAttention: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_ATTENTION, 2*time.Second)
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{}); !errors.Is(err, orchestrator.ErrForbiddenTransition) {
		t.Fatalf("expected forbidden transition from Attention to Starting, got %v", err)
	}
	if _, err := actor.ResetError(context.Background()); err != nil {
		t.Fatalf("ResetError: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)

	// Fault after 3 consecutive start failures
	fake.TestXrayErr = errors.New("create tun utun10: Access is denied")
	if err := ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryA,
		NetFingerprint: "ethernet:e3b0c44298fc1c149afbf4c8",
		LatencyMs:      10,
		VerifiedAtUnix: 1795600000,
	}); err != nil {
		t.Fatalf("seed lastGood: %v", err)
	}
	// Query actual fingerprint from actor status
	curStatus, _ := actor.Status(context.Background())
	_ = ss.UpsertLastGoodCache(context.Background(), store.LastGoodEntry{
		EntryID:        entryA,
		NetFingerprint: curStatus.GetNetwork().GetFingerprintId(),
		LatencyMs:      10,
		VerifiedAtUnix: 1795600000,
	})

	_, _ = actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA})
	faultSt := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if faultSt.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_TUN_FAIL {
		t.Fatalf("expected TUN_FAIL after 3 failures, got %v", faultSt.GetReasonCode())
	}
}

func TestActorPrewarmOnSubscriptionRefreshIdempotent(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
		w.Header().Set("Profile-Title", "PrewarmSub")
		_, _ = w.Write([]byte("[" + testVlessConfigA + "," + testVlessConfigB + "]"))
	}))
	defer srv.Close()

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	res1, err := actor.AddSubscription(context.Background(), &enginev1.AddSubscriptionRequest{Url: srv.URL})
	if err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if len(res1.GetServers()) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(res1.GetServers()))
	}
	if actor.PrewarmCache().Len() != 2 {
		t.Fatalf("expected 2 prewarmed entries, got %d", actor.PrewarmCache().Len())
	}

	// Idempotent repeat refresh preserves cache count and favorite flags.
	if err := actor.ToggleFavorite(context.Background(), res1.GetServers()[0].GetEntryId(), true); err != nil {
		t.Fatalf("ToggleFavorite: %v", err)
	}
	res2, err := actor.RefreshSubscription(context.Background(), &enginev1.RefreshSubscriptionRequest{SubscriptionId: res1.GetSubscription().GetId()})
	if err != nil {
		t.Fatalf("RefreshSubscription: %v", err)
	}
	if actor.PrewarmCache().Len() != 2 {
		t.Fatalf("expected prewarm cache idempotent at 2, got %d", actor.PrewarmCache().Len())
	}
	if !res2.GetServers()[0].GetIsFavorite() {
		t.Fatal("expected favorite preserved across RefreshSubscription")
	}
}

type staticNetProbe struct {
	snap netwatch.NetworkSnapshot
}

func (p staticNetProbe) Snapshot(_ context.Context) (netwatch.NetworkSnapshot, error) {
	return p.snap, nil
}

type failCountdownAdapter struct {
	*libxray.FakeAdapter
	failTestXray atomic.Int32
}

func (a *failCountdownAdapter) TestXray(ctx context.Context, configJSON string) error {
	if a.failTestXray.Load() > 0 {
		a.failTestXray.Add(-1)
		return errors.New("simulated testXray failure on new settings")
	}
	return a.FakeAdapter.TestXray(ctx, configJSON)
}

type blockingApplyRunner struct {
	*orchestrator.InProcRunner
	blockStart   atomic.Bool
	startEntered chan struct{}
	enteredOnce  sync.Once
	releaseCh    chan struct{}
	once         sync.Once
}

func (r *blockingApplyRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	if r.blockStart.Load() {
		r.enteredOnce.Do(func() { close(r.startEntered) })
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-r.releaseCh:
		}
	}
	return r.InProcRunner.Start(ctx, cfg)
}

func TestActorApplyingRollbackOnStartAndValidationFailure(t *testing.T) {
	t.Run("testXray_failure_triggers_TR14_rollback_immediately", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := &failCountdownAdapter{FakeAdapter: libxray.NewFakeAdapter()}
		entryA, _ := seedTwoServers(t, ss, fake)

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 15 * time.Second
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// Fail the 3 launchStartWorker TestXray attempts for the new MTU; restored config succeeds.
		fake.failTestXray.Store(3)
		newSettings := orchestrator.DefaultSettings()
		newSettings.Mtu = 1400
		if _, hotApplied, err := actor.SetSettings(context.Background(), newSettings); err != nil || !hotApplied {
			t.Fatalf("SetSettings live apply failed: hot=%v err=%v", hotApplied, err)
		}

		stAfter := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if stAfter.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			t.Fatalf("expected ROLLBACK_APPLIED after Applying failure, got %v", stAfter.GetReasonCode())
		}
		saved, _ := actor.GetSettings(context.Background())
		if saved.GetMtu() != 1500 {
			t.Fatalf("expected MTU rolled back to 1500, got %d", saved.GetMtu())
		}

		tl, err := actor.Timeline(context.Background(), 20, 0)
		if err != nil {
			t.Fatalf("Timeline: %v", err)
		}
		var sawApplyingToRollback bool
		for _, e := range tl {
			if e.GetTransitionId() == "TR-14" && e.GetFromState() == enginev1.ConnectionState_CONNECTION_STATE_APPLYING {
				sawApplyingToRollback = true
				break
			}
		}
		if !sawApplyingToRollback {
			t.Fatalf("expected TR-14 from Applying -> Rollback in timeline, got %+v", tl)
		}
	})

	t.Run("rollback_timer_fires_while_still_in_Applying", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, fake)
		runner := &blockingApplyRunner{
			InProcRunner: orchestrator.NewInProcRunner(fake),
			startEntered: make(chan struct{}),
			releaseCh:    make(chan struct{}),
		}
		defer runner.once.Do(func() { close(runner.releaseCh) })

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 60 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		runner.blockStart.Store(true)
		newSettings := orchestrator.DefaultSettings()
		newSettings.Mtu = 1400
		if _, hotApplied, err := actor.SetSettings(context.Background(), newSettings); err != nil || !hotApplied {
			t.Fatalf("SetSettings live apply failed: hot=%v err=%v", hotApplied, err)
		}
		select {
		case <-runner.startEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for apply Start to be entered")
		}
		runner.blockStart.Store(false)

		stAfter := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if stAfter.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			t.Fatalf("expected ROLLBACK_APPLIED after Applying timer expiry, got %v", stAfter.GetReasonCode())
		}
		saved, _ := actor.GetSettings(context.Background())
		if saved.GetMtu() != 1500 {
			t.Fatalf("expected MTU rolled back to 1500, got %d", saved.GetMtu())
		}
	})
}

func TestActorMethodsDoNotDeadlockOnCloseOrCancel(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}

	// Cancelled context must return promptly without blocking.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := actor.ReportChannelDegraded(canceledCtx, enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, "cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if _, _, err := actor.SetSettings(canceledCtx, orchestrator.DefaultSettings()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from SetSettings, got %v", err)
	}

	// Closed actor must return ErrActorClosed promptly on every actor RPC method.
	if err := actor.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx := context.Background()
		for _, err := range []error{
			actor.ReportChannelDegraded(ctx, enginev1.ReasonCode_REASON_CODE_DEAD_PIPE, "closed"),
			actor.ReportNetworkLost(ctx),
			actor.ReportOsSuspend(ctx),
			actor.ReportNetChanged(ctx, netwatch.NetChangedEvent{}),
			actor.ReportAttention(ctx, enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, "closed"),
		} {
			if !errors.Is(err, orchestrator.ErrActorClosed) {
				t.Errorf("expected ErrActorClosed, got %v", err)
			}
		}
		if _, _, err := actor.SetSettings(ctx, orchestrator.DefaultSettings()); !errors.Is(err, orchestrator.ErrActorClosed) {
			t.Errorf("SetSettings expected ErrActorClosed, got %v", err)
		}
		if _, err := actor.SelectServer(ctx, &enginev1.SelectServerRequest{EntryId: entryA}); !errors.Is(err, orchestrator.ErrActorClosed) {
			t.Errorf("SelectServer expected ErrActorClosed, got %v", err)
		}
		if _, err := actor.CancelPing(ctx, "op-1"); !errors.Is(err, orchestrator.ErrActorClosed) {
			t.Errorf("CancelPing expected ErrActorClosed, got %v", err)
		}
		if _, err := actor.TestRoute(ctx, &enginev1.TestRouteRequest{Domain: "example.com"}); !errors.Is(err, orchestrator.ErrActorClosed) {
			t.Errorf("TestRoute expected ErrActorClosed, got %v", err)
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("actor methods deadlocked after Actor.Close()")
	}
}
