package orchestrator_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

type blockingTestXrayAdapter struct {
	libxray.Adapter
	mu             sync.Mutex
	calls          int
	blockOnCall    int
	startedCh      chan struct{}
	cancelledCh    chan struct{}
	blockOnce      sync.Once
	cancelledOnce  sync.Once
}

func (b *blockingTestXrayAdapter) TestXray(ctx context.Context, cfgJSON string) error {
	b.mu.Lock()
	b.calls++
	callNum := b.calls
	blockTarget := b.blockOnCall
	b.mu.Unlock()

	if callNum == blockTarget {
		b.blockOnce.Do(func() { close(b.startedCh) })
		select {
		case <-ctx.Done():
			b.cancelledOnce.Do(func() { close(b.cancelledCh) })
			return ctx.Err()
		case <-time.After(3 * time.Second):
			return errors.New("timed out waiting for opCancel")
		}
	}
	return b.Adapter.TestXray(ctx, cfgJSON)
}

type recordingCoreRunner struct {
	inner     orchestrator.CoreRunner
	mu        sync.Mutex
	events    []string
	startCnt  int
	stopCnt   int
	emitOnStop bool
	exitCh    chan orchestrator.CoreExitInfo
}

func (r *recordingCoreRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	if err := r.inner.Start(ctx, cfg); err != nil {
		return err
	}
	r.mu.Lock()
	r.startCnt++
	r.events = append(r.events, "core_start")
	r.exitCh = make(chan orchestrator.CoreExitInfo, 1)
	r.mu.Unlock()
	return nil
}

func (r *recordingCoreRunner) Stop(ctx context.Context) error {
	r.mu.Lock()
	r.stopCnt++
	r.events = append(r.events, "core_stop")
	ch := r.exitCh
	emit := r.emitOnStop
	r.mu.Unlock()

	err := r.inner.Stop(ctx)
	if emit && ch != nil {
		select {
		case ch <- orchestrator.CoreExitInfo{
			ExitCode:   0,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
			Detail:     "process exited on stop",
		}:
		default:
		}
	}
	return err
}

func (r *recordingCoreRunner) IsRunning() bool {
	return r.inner.IsRunning()
}

func (r *recordingCoreRunner) Exited() <-chan orchestrator.CoreExitInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.emitOnStop && r.exitCh != nil {
		return r.exitCh
	}
	return r.inner.Exited()
}

func (r *recordingCoreRunner) starts() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.startCnt
}

type orderWatchdogHooks struct {
	mu     *sync.Mutex
	events *[]string
}

func (w *orderWatchdogHooks) OnTunnelStarted(_ context.Context, _ orchestrator.WatchdogStartParams) error {
	w.mu.Lock()
	*w.events = append(*w.events, "wd_started")
	w.mu.Unlock()
	return nil
}

func (w *orderWatchdogHooks) OnTunnelStopped() {
	w.mu.Lock()
	*w.events = append(*w.events, "wd_stopped")
	w.mu.Unlock()
}

func (w *orderWatchdogHooks) OnNetChanged(_ time.Duration) {
	w.mu.Lock()
	*w.events = append(*w.events, "wd_net_changed")
	w.mu.Unlock()
}

func TestVerifyingFromApplying_SignalNetDownThenNetChanged_RetriesToFaultWithoutRollbackOrHang(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	wdSigCh := make(chan watchdog.Signal, 4)
	var afterApplyStarted atomic.Bool
	var afterNetSwapAttempts atomic.Int32

	timers := orchestrator.DefaultTimers()
	timers.ApplyingRollbackTimeout = 150 * time.Millisecond
	timers.Phase2VerifyTimeout = 200 * time.Millisecond
	timers.ConsecutiveStartFailuresForFault = 3

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithWatchdogSignals(wdSigCh),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if p.IsAfterApply {
				afterApplyStarted.Store(true)
				return orchestrator.Phase2Outcome{
					Passed:     false,
					ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
					Detail:     "apply verification failing",
				}
			}
			if p.IsAfterNetSwap {
				afterNetSwapAttempts.Add(1)
				return orchestrator.Phase2Outcome{
					Passed:     false,
					ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
					Detail:     "post-netswap phase 2 failed",
				}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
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

	next := orchestrator.DefaultSettings()
	next.Mtu = 1400
	if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
		t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_VERIFYING, 2*time.Second)

	// Wait until the post-apply Phase 2 check has run once (still in Verifying with fromApplying=true).
	deadline := time.Now().Add(2 * time.Second)
	for !afterApplyStarted.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !afterApplyStarted.Load() {
		t.Fatal("expected post-apply Phase 2 verification to start")
	}

	// SignalNetDown (TR-16) must clear fromApplying and stop rollbackTimer.
	wdSigCh <- watchdog.Signal{Kind: watchdog.SignalNetDown, EntryID: entryA, Detail: "net down during verifying"}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)

	// NetChanged (TR-18 -> TR-19 -> Verifying): failing Phase 2 must retry and reach Fault (TR-21), never hang or trigger TR-14.
	if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
		IfName:      "Ethernet",
		Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
	}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	fault := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 2*time.Second)
	if fault.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT {
		t.Fatalf("expected Fault reason NODE_TIMEOUT, got %v", fault.GetReasonCode())
	}
	if got := afterNetSwapAttempts.Load(); got != 3 {
		t.Fatalf("expected 3 Phase 2 retry attempts before Fault, got %d", got)
	}

	tl, err := actor.Timeline(context.Background(), 30, 0)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	for _, entry := range tl {
		if entry.GetTransitionId() == "TR-14" || entry.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_ROLLBACK {
			t.Fatalf("unexpected TR-14 Rollback after Offline -> NetChanged: %+v", entry)
		}
	}
}

func TestNetChangedDuringApplyingAndVerifyingFromApplying_CancelsRollbackTimerAndOpCancel(t *testing.T) {
	t.Run("during_Applying_cancels_opCancel_and_rollbackTimer", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		baseFake := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, baseFake)

		blockingAdapter := &blockingTestXrayAdapter{
			Adapter:     baseFake,
			blockOnCall: 2, // 1st call: initial Connect; 2nd call: SetSettings Applying worker.
			startedCh:   make(chan struct{}),
			cancelledCh: make(chan struct{}),
		}

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 80 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(blockingAdapter),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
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

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}

		select {
		case <-blockingAdapter.startedCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Applying launchStartWorker TestXray")
		}

		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
			IfName:      "Ethernet",
			Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
		}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}

		select {
		case <-blockingAdapter.cancelledCh:
		case <-time.After(2 * time.Second):
			t.Fatal("expected opCancel to cancel in-flight Applying worker on ReportNetChanged")
		}

		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

		// Wait past ApplyingRollbackTimeout to confirm rollbackTimer was stopped.
		time.Sleep(120 * time.Millisecond)
		cur, err := actor.Status(context.Background())
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
			t.Fatalf("expected ConnectedVerified after rollback window, got %v", cur.GetState())
		}
		if cur.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			t.Fatalf("expected REASON_CODE_UNSPECIFIED, got %v", cur.GetReasonCode())
		}
	})

	t.Run("during_Verifying_fromApplying_cancels_phase2Cancel_and_rollbackTimer", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, fake)

		verifyStarted := make(chan struct{})
		verifyCancelled := make(chan struct{})
		var startOnce, cancelOnce sync.Once

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 80 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(ctx context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply {
					startOnce.Do(func() { close(verifyStarted) })
					<-ctx.Done()
					cancelOnce.Do(func() { close(verifyCancelled) })
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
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

		next := orchestrator.DefaultSettings()
		next.Mtu = 1400
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}

		select {
		case <-verifyStarted:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Verifying(fromApplying=true) Phase 2")
		}

		if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{
			IfName:      "Ethernet",
			Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
		}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}

		select {
		case <-verifyCancelled:
		case <-time.After(2 * time.Second):
			t.Fatal("expected phase2Cancel to cancel in-flight Verifying probe on ReportNetChanged")
		}

		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		time.Sleep(120 * time.Millisecond)

		tl, err := actor.Timeline(context.Background(), 30, 0)
		if err != nil {
			t.Fatalf("Timeline: %v", err)
		}
		for _, entry := range tl {
			if entry.GetTransitionId() == "TR-14" || entry.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_ROLLBACK {
				t.Fatalf("unexpected TR-14 Rollback after ReportNetChanged: %+v", entry)
			}
		}
	})
}

func TestConnectedVerifiedClearsDegradeReasonAndPreservesRollbackApplied(t *testing.T) {
	t.Run("degraded_node_switch_recovery_clears_reason_code", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.MinSwitchInterval = 10 * time.Millisecond
		timers.BackoffInitial = 10 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 18}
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

		if err := actor.ReportChannelDegraded(context.Background(), enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB, "16kb stall"); err != nil {
			t.Fatalf("ReportChannelDegraded: %v", err)
		}

		// Wait until TR-07 -> TR-08 -> TR-05 completes back to ConnectedVerified.
		deadline := time.Now().Add(2 * time.Second)
		var verifiedAfterSwitch *enginev1.EngineStatus
		for time.Now().Before(deadline) {
			if len(routing.snapshotOverrides()) > 0 {
				cur, sErr := actor.Status(context.Background())
				if sErr == nil && cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
					verifiedAfterSwitch = cur
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		if verifiedAfterSwitch == nil {
			t.Fatal("timed out waiting for node switch recovery to ConnectedVerified")
		}
		if verifiedAfterSwitch.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			t.Fatalf("expected ReasonCode UNSPECIFIED in ConnectedVerified after recovery, got %v", verifiedAfterSwitch.GetReasonCode())
		}
	})

	t.Run("tr15_rollback_preserves_rollback_applied_reason_code", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, fake)

		timers := orchestrator.DefaultTimers()
		timers.ApplyingRollbackTimeout = 50 * time.Millisecond
		timers.Phase2VerifyTimeout = 200 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, p orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if p.IsAfterApply {
					return orchestrator.Phase2Outcome{Passed: false, ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 20}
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

		next := orchestrator.DefaultSettings()
		next.Mtu = 1380
		if _, hot, err := actor.SetSettings(context.Background(), next); err != nil || !hot {
			t.Fatalf("SetSettings: hot=%v err=%v", hot, err)
		}

		verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		if verified.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			t.Fatalf("expected REASON_CODE_ROLLBACK_APPLIED preserved after TR-15, got %v", verified.GetReasonCode())
		}
	})
}

func TestAttentionStopsOfflineSuspendAndNetChangedFromRestartingXray(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)
	runner := &recordingCoreRunner{inner: orchestrator.NewInProcRunner(fake)}

	timers := orchestrator.DefaultTimers()
	timers.OfflineDebounce = 30 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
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

	if err := actor.ReportAttention(context.Background(), enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, "hwid limit reached"); err != nil {
		t.Fatalf("ReportAttention: %v", err)
	}
	attn := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_ATTENTION, 2*time.Second)
	if attn.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("expected HWID_LIMIT, got %v", attn.GetReasonCode())
	}

	startsAtAttention := runner.starts()
	netEv := netwatch.NetChangedEvent{
		IfName:      "Ethernet",
		Fingerprint: netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET}),
	}

	if err := actor.ReportNetworkLost(context.Background()); err != nil {
		t.Fatalf("ReportNetworkLost in Attention: %v", err)
	}
	if err := actor.ReportNetChanged(context.Background(), netEv); err != nil {
		t.Fatalf("ReportNetChanged after ReportNetworkLost: %v", err)
	}

	if err := actor.ReportOsSuspend(context.Background()); err != nil {
		t.Fatalf("ReportOsSuspend in Attention: %v", err)
	}
	if err := actor.ReportNetChanged(context.Background(), netEv); err != nil {
		t.Fatalf("ReportNetChanged after ReportOsSuspend: %v", err)
	}

	if err := actor.NotifyRawNetworkDown(context.Background()); err != nil {
		t.Fatalf("NotifyRawNetworkDown in Attention: %v", err)
	}
	time.Sleep(60 * time.Millisecond)

	cur, err := actor.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION || cur.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("expected state to remain Attention(HWID_LIMIT), got %v (%v)", cur.GetState(), cur.GetReasonCode())
	}
	if runner.starts() != startsAtAttention || fake.GetXrayState() != libxray.StateStopped {
		t.Fatalf("expected Xray not to restart in Attention; starts=%d (was %d), xrayState=%v", runner.starts(), startsAtAttention, fake.GetXrayState())
	}
}

func TestOfflineAndSuspendedStopDriftAndFailoverTimers(t *testing.T) {
	cases := []struct {
		name      string
		trigger   func(t *testing.T, actor *orchestrator.Actor)
		wantState enginev1.ConnectionState
	}{
		{
			name: "ReportNetworkLost_Offline",
			trigger: func(t *testing.T, actor *orchestrator.Actor) {
				t.Helper()
				if err := actor.ReportNetworkLost(context.Background()); err != nil {
					t.Fatalf("ReportNetworkLost: %v", err)
				}
			},
			wantState: enginev1.ConnectionState_CONNECTION_STATE_OFFLINE,
		},
		{
			name: "ReportOsSuspend_Suspended",
			trigger: func(t *testing.T, actor *orchestrator.Actor) {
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
			ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
			poolID := ids[0]

			routing := &fakeRoutingClient{}
			timers := orchestrator.DefaultTimers()
			timers.BalancerDriftCheckInterval = 50 * time.Millisecond
			timers.BackoffInitial = 80 * time.Millisecond
			timers.MinSwitchInterval = 200 * time.Millisecond
			timers.Phase2VerifyTimeout = 200 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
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

			// Degraded resolves the active pool node via GetBalancerInfo and arms both failoverTimer and driftTimer.
			if err := actor.ReportChannelDegraded(context.Background(), enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB, "stall"); err != nil {
				t.Fatalf("ReportChannelDegraded: %v", err)
			}
			waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_DEGRADED, 2*time.Second)
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				routing.mu.Lock()
				calls := routing.getInfoCalls
				routing.mu.Unlock()
				if calls >= 1 {
					break
				}
				time.Sleep(2 * time.Millisecond)
			}
			// Allow the post-GetBalancerInfo actor callback to arm driftTimer/failoverTimer before triggering Offline/Suspended.
			time.Sleep(10 * time.Millisecond)

			tc.trigger(t, actor)
			waitForState(t, actor, tc.wantState, 2*time.Second)

			routing.mu.Lock()
			infoCallsAtStop := routing.getInfoCalls
			overrideCallsAtStop := len(routing.overrideCalls)
			routing.mu.Unlock()

			// Wait well past BalancerDriftCheckInterval (50ms) and BackoffInitial (80ms).
			time.Sleep(150 * time.Millisecond)

			cur, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			if cur.GetState() != tc.wantState {
				t.Fatalf("expected to stay in %v with stopped timers, got %v", tc.wantState, cur.GetState())
			}
			routing.mu.Lock()
			infoCallsAfter := routing.getInfoCalls
			overrideCallsAfter := len(routing.overrideCalls)
			routing.mu.Unlock()
			if infoCallsAfter != infoCallsAtStop || overrideCallsAfter != overrideCallsAtStop {
				t.Fatalf("expected CheckBalancerDrift and switch failoverTimer not to run in %v, got getInfoCalls=%d->%d overrideCalls=%d->%d",
					tc.wantState, infoCallsAtStop, infoCallsAfter, overrideCallsAtStop, overrideCallsAfter)
			}
		})
	}
}

func TestRestartCoreForNodeSwitch_StopsWatchdogSynchronouslyBeforeRunnerStop(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testPoolConfig)
	poolID := ids[0]

	runner := &recordingCoreRunner{
		inner:      orchestrator.NewInProcRunner(fake),
		emitOnStop: true,
	}
	wdHooks := &orderWatchdogHooks{
		mu:     &runner.mu,
		events: &runner.events,
	}
	var overrideCalls atomic.Int32
	routing := &fakeRoutingClient{
		overrideHook: func(_ context.Context, _, _ string) error {
			if overrideCalls.Add(1) == 1 {
				return errors.New("override unsupported; fallback to restartCoreForNodeSwitch")
			}
			return nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.MinSwitchInterval = 10 * time.Millisecond
	timers.BackoffInitial = 10 * time.Millisecond
	timers.Phase2VerifyTimeout = 200 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithWatchdogHooks(wdHooks),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 15}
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

	if err := actor.ReportChannelDegraded(context.Background(), enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB, "stall"); err != nil {
		t.Fatalf("ReportChannelDegraded: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runner.mu.Lock()
		starts := runner.startCnt
		runner.mu.Unlock()
		cur, sErr := actor.Status(context.Background())
		if starts >= 2 && sErr == nil && cur.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	cur, err := actor.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected ConnectedVerified after restartCoreForNodeSwitch, got %v (%v)", cur.GetState(), cur.GetDetail())
	}

	runner.mu.Lock()
	events := append([]string(nil), runner.events...)
	runner.mu.Unlock()

	want := []string{"core_start", "wd_started", "wd_stopped", "core_stop", "core_start", "wd_started"}
	if len(events) != len(want) {
		t.Fatalf("unexpected lifecycle order: got %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("event[%d] = %q, want %q (all=%v)", i, events[i], want[i], events)
		}
	}
}
