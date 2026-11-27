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
)

type externalProcStubRunner struct {
	mu      sync.Mutex
	running atomic.Bool
	exitCh  chan orchestrator.CoreExitInfo
}

func newExternalProcStubRunner() *externalProcStubRunner {
	return &externalProcStubRunner{
		exitCh: make(chan orchestrator.CoreExitInfo, 1),
	}
}

func (r *externalProcStubRunner) Start(_ context.Context, _ orchestrator.CoreStartConfig) error {
	r.mu.Lock()
	r.exitCh = make(chan orchestrator.CoreExitInfo, 1)
	r.running.Store(true)
	r.mu.Unlock()
	return nil
}

func (r *externalProcStubRunner) Stop(_ context.Context) error {
	r.running.Store(false)
	return nil
}

func (r *externalProcStubRunner) IsRunning() bool {
	return r.running.Load()
}

func (r *externalProcStubRunner) Exited() <-chan orchestrator.CoreExitInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exitCh
}

func (r *externalProcStubRunner) crash(reason enginev1.ReasonCode, detail string) {
	r.mu.Lock()
	ch := r.exitCh
	r.running.Store(false)
	r.mu.Unlock()
	select {
	case ch <- orchestrator.CoreExitInfo{
		Err:        errors.New(detail),
		ExitCode:   1,
		ReasonCode: reason,
		Detail:     detail,
	}:
	default:
	}
}

func TestPingServersLifecycleLockWithActiveCoreRunner(t *testing.T) {
	st, ss, v := openTestActorStore(t)
	adapter := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, adapter)

	runner := newExternalProcStubRunner()
	// Simulate an external ProcRunner running while libxray.Adapter stays StateStopped.
	runner.running.Store(true)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(v),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithCoreRunner(runner),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if adapter.GetXrayState() != libxray.StateStopped {
		t.Fatalf("expected adapter state StateStopped, got %v", adapter.GetXrayState())
	}

	_, err = actor.PingServers(context.Background(), &enginev1.PingServersRequest{
		EntryIds: []string{entryA},
	})
	if !errors.Is(err, libxray.ErrXrayRunning) {
		t.Fatalf("expected libxray.ErrXrayRunning when external runner.IsRunning() == true, got %v", err)
	}

	// Once runner stops and FSM is Idle, PingServers succeeds.
	runner.running.Store(false)
	resp, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{
		EntryIds: []string{entryA},
	})
	if err != nil {
		t.Fatalf("expected PingServers to succeed when stopped and Idle, got %v", err)
	}
	if resp.GetTotal() != 1 {
		t.Fatalf("expected Total=1, got %d", resp.GetTotal())
	}
}

func TestHandleCoreExitedPreservesReasonCodeInVerifyingAndDegraded(t *testing.T) {
	t.Run("VerifyingPreservesErrorFileReasonOnTR21", func(t *testing.T) {
		st, ss, v := openTestActorStore(t)
		adapter := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, adapter)

		runner := newExternalProcStubRunner()
		var verifyCalls atomic.Int32
		verifyingEntered := make(chan struct{}, 1)
		releaseVerify := make(chan struct{})

		timers := orchestrator.DefaultTimers()
		timers.ConsecutiveStartFailuresForFault = 3
		timers.Phase2VerifyTimeout = 2 * time.Second

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(v),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(ctx context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				if params.IsAfterNetSwap {
					if verifyCalls.Add(1) == 1 {
						select {
						case verifyingEntered <- struct{}{}:
						default:
						}
						select {
						case <-releaseVerify:
						case <-ctx.Done():
						}
					}
					return orchestrator.Phase2Outcome{
						Passed:     false,
						ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
						Detail:     "probe failed after crash",
					}
				}
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		ctx := context.Background()
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
			Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			EntryId: entryA,
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)

		// Move into StateVerifying via NetChanged.
		if err := actor.ReportNetChanged(ctx, netwatch.NetChangedEvent{
			Fingerprint: netwatch.Fingerprint{
				FingerprintID: "fp-verifying-crash",
				Transport:     enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			},
		}); err != nil {
			t.Fatalf("ReportNetChanged: %v", err)
		}
		select {
		case <-verifyingEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for Verifying phase 2")
		}

		// Crash core while in StateVerifying with WINTUN_MISSING from -error-file,
		// then unblock phase 2 retries so consecutiveStartFailures reaches 3 -> TR-21.
		runner.crash(enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING, "wintun.dll missing")
		time.Sleep(30 * time.Millisecond)
		close(releaseVerify)

		faultStatus := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 3*time.Second)
		if faultStatus.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING {
			t.Fatalf("expected Fault to preserve REASON_CODE_WINTUN_MISSING, got %v (detail=%q)",
				faultStatus.GetReasonCode(), faultStatus.GetDetail())
		}
	})

	t.Run("ConnectedVerifiedPreservesAllowedDegradeReasonOnCoreExit", func(t *testing.T) {
		st, ss, v := openTestActorStore(t)
		adapter := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, adapter)

		runner := newExternalProcStubRunner()
		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Second

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(v),
			orchestrator.WithLibXray(adapter),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		ctx := context.Background()
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
			Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			EntryId: entryA,
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)

		runner.crash(enginev1.ReasonCode_REASON_CODE_DNS_FAIL, "dns init failed")
		degradedStatus := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_DEGRADED, 3*time.Second)
		if degradedStatus.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_DNS_FAIL {
			t.Fatalf("expected Degraded to preserve REASON_CODE_DNS_FAIL, got %v", degradedStatus.GetReasonCode())
		}
	})
}
