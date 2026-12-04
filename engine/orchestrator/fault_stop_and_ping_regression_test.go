package orchestrator_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestVerifyingToFaultStopsCoreAndZapretAndAllowsRetryAndPing(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)
	runner := newExternalProcStubRunner()
	zapret := &recordingZapretHooks{}

	var failVerify atomic.Bool
	timers := orchestrator.DefaultTimers()
	timers.ConsecutiveStartFailuresForFault = 3
	timers.Phase2VerifyTimeout = 2 * time.Second

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithZapretHooks(zapret),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			if failVerify.Load() {
				return orchestrator.Phase2Outcome{
					Passed:     false,
					ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
					Detail:     "phase 2 failed (0/3 passed)",
				}
			}
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 18}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	ctx := context.Background()
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		EntryId: entryA,
	}); err != nil {
		t.Fatalf("Connect(HYBRID): %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
	if !runner.IsRunning() {
		t.Fatal("expected core runner to be running after ConnectedVerified")
	}

	// Trigger NetChanged (TR-18 -> Switching -> TR-19 -> Verifying) while Phase 2 fails.
	failVerify.Store(true)
	if err := actor.ReportNetChanged(ctx, netwatch.NetChangedEvent{
		Fingerprint: netwatch.Fingerprint{
			FingerprintID: "wifi:fault-test-fp",
			Transport:     enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		},
	}); err != nil {
		t.Fatalf("ReportNetChanged: %v", err)
	}

	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 3*time.Second)

	if runner.IsRunning() {
		t.Fatal("expected CoreRunner to be stopped when TR-21 transitions Verifying -> Fault")
	}
	zapret.mu.Lock()
	stopsAfterFault := zapret.stopCount
	zapret.mu.Unlock()
	if stopsAfterFault == 0 {
		t.Fatal("expected ZapretHooks.Stop to be called when entering Fault in Hybrid mode")
	}

	// PingServers must work from Fault without ErrXrayRunning.
	pingResp, err := actor.PingServers(ctx, &enginev1.PingServersRequest{EntryIds: []string{entryA}})
	if err != nil {
		t.Fatalf("PingServers in Fault failed: %v", err)
	}
	if pingResp.GetTotal() != 1 {
		t.Fatalf("expected PingServers total=1, got %d", pingResp.GetTotal())
	}

	// User clicks Retry (ResetError + Connect): must succeed without ErrCoreAlreadyRunning.
	failVerify.Store(false)
	if _, err := actor.ResetError(ctx); err != nil {
		t.Fatalf("ResetError: %v", err)
	}
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		EntryId: entryA,
	}); err != nil {
		t.Fatalf("Connect after ResetError failed: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
}

func TestResetErrorStopsLeakedRunnerAndAllowsPingAndConnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)
	runner := newExternalProcStubRunner()
	zapret := &recordingZapretHooks{}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithZapretHooks(zapret),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	ctx := context.Background()
	// Simulate an unexpected leaked runner while FSM is Idle (or recovered into Idle).
	runner.running.Store(true)

	if _, err := actor.ResetError(ctx); err != nil {
		t.Fatalf("ResetError from Idle: %v", err)
	}
	if runner.IsRunning() {
		t.Fatal("expected ResetError to stop leaked CoreRunner")
	}

	if _, err := actor.PingServers(ctx, &enginev1.PingServersRequest{EntryIds: []string{entryA}}); err != nil {
		t.Fatalf("PingServers after ResetError failed: %v", err)
	}

	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId: entryA,
	}); err != nil {
		t.Fatalf("Connect after ResetError failed: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
}

func TestPingServersContinuesAfterTransientBatchErrorAndHandlesEmptyProbeConfigs(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	var items []string
	for i := 0; i < 7; i++ {
		items = append(items, fmt.Sprintf(
			`{"remarks":"🇩🇪 Node-%d | WI-FI","outbounds":[{"tag":"proxy-%d","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.%d","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
			i+1, i+1, i+20,
		))
	}
	ids := seedSubscriptionBodies(t, ss, fake, items...)

	var batchCalls atomic.Int32
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		n := batchCalls.Add(1)
		if n == 1 {
			return nil, errors.New("transient batch error")
		}
		out := make([]libxray.PingResult, len(req.Configs))
		for i := range req.Configs {
			out[i] = libxray.PingResult{Success: true, DelayMs: 44, Code: 204}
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
	defer func() { _ = actor.Close() }()

	doneCh := make(chan *enginev1.PingProgressEvent, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if pp := ev.GetPingProgress(); pp != nil && pp.GetFinished() {
			select {
			case doneCh <- pp:
			default:
			}
		}
	})
	defer unsub()

	resp, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{AllServers: true})
	if err != nil {
		t.Fatalf("PingServers: %v", err)
	}
	if resp.GetTotal() != 7 {
		t.Fatalf("expected total=7, got %d", resp.GetTotal())
	}

	select {
	case ev := <-doneCh:
		if !ev.GetFinished() || ev.GetCancelled() {
			t.Fatalf("expected finished=true cancelled=false, got %+v", ev)
		}
		if ev.GetCompleted() != 7 || ev.GetTotal() != 7 {
			t.Fatalf("expected 7/7 completed, got %d/%d", ev.GetCompleted(), ev.GetTotal())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for PingServers completion")
	}

	// Second batch (servers 5..6) must still have been probed and persisted.
	for _, idx := range []int{5, 6} {
		srv, err := ss.GetServer(context.Background(), ids[idx])
		if err != nil {
			t.Fatalf("GetServer(%d): %v", idx, err)
		}
		if srv.LatencyMs != 44 {
			t.Fatalf("expected batch 2 server[%d] latency=44, got %d", idx, srv.LatencyMs)
		}
	}

	// Corrupt raw_json so BuildProbeConfig fails for a single target -> returns Total=0 without hanging.
	if _, err := st.DB().Exec(`UPDATE servers SET raw_json = '{}' WHERE entry_id = ?`, ids[0]); err != nil {
		t.Fatalf("corrupt raw_json: %v", err)
	}
	badResp, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{EntryIds: []string{ids[0]}})
	if err != nil {
		t.Fatalf("PingServers with invalid probeConfig: %v", err)
	}
	if badResp.GetTotal() != 0 {
		t.Fatalf("expected Total=0 when no valid probeConfigs exist, got %d", badResp.GetTotal())
	}
}

func TestLaunchProbingWorkerEmitsCancelledEventOnDisconnect(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	_, _ = seedTwoServers(t, ss, fake)

	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})
	fake.PingBatchFn = func(ctx context.Context, _ libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		close(probeStarted)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-releaseProbe:
			return nil, context.Canceled
		}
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
		close(releaseProbe)
		_ = actor.Close()
	}()

	cancelledCh := make(chan *enginev1.PingProgressEvent, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if pp := ev.GetPingProgress(); pp != nil && pp.GetFinished() && pp.GetCancelled() {
			select {
			case cancelledCh <- pp:
			default:
			}
		}
	})
	defer unsub()

	ctx := context.Background()
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	select {
	case <-probeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for probing PingBatch")
	}

	if _, err := actor.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect during Probing: %v", err)
	}

	select {
	case ev := <-cancelledCh:
		if !ev.GetFinished() || !ev.GetCancelled() {
			t.Fatalf("expected finished+cancelled PingProgressEvent, got %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancelled PingProgressEvent during Probing abort")
	}
}
