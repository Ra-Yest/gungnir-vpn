package orchestrator_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"google.golang.org/protobuf/encoding/protowire"
)

const testObservatoryLeastPingPoolConfig = `{
  "remarks": "🇪🇺 Observatory LeastPing Pool",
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
        "strategy": {"type": "leastPing"}
      }
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000031"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000032"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000033"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000034"}]}]}},
    {"tag": "other-nonselector", "protocol": "vless", "settings": {"vnext": [{"address": "other.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000035"}]}]}}
  ]
}`

const testObservatoryLeastLoadPoolConfig = `{
  "remarks": "🇪🇺 Observatory LeastLoad Pool",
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
        "tag": "load-pool",
        "selector": ["node-"],
        "strategy": {"type": "leastLoad"}
      }
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000041"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000042"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000043"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000044"}]}]}}
  ]
}`

const testRandomStrategyPoolConfig = `{
  "remarks": "🇪🇺 Random Strategy Pool",
  "routing": {
    "balancers": [
      {
        "tag": "rand-pool",
        "selector": ["node-"],
        "strategy": {"type": "random"}
      }
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000051"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000052"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000053"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000054"}]}]}}
  ]
}`

func waitForActiveTag(t *testing.T, actor *orchestrator.Actor, wantTag string, timeout time.Duration) *enginev1.EngineStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := actor.Status(context.Background())
		if err == nil && st.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED && st.GetActiveOutboundTag() == wantTag {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	st, err := actor.Status(context.Background())
	t.Fatalf("timed out waiting for ConnectedVerified tag=%q: status=%+v err=%v", wantTag, st, err)
	return nil
}

func waitForGetInfoCalls(t *testing.T, routing *fakeRoutingClient, minCalls int, timeout time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		routing.mu.Lock()
		n := routing.getInfoCalls
		routing.mu.Unlock()
		if n >= minCalls {
			return n
		}
		time.Sleep(5 * time.Millisecond)
	}
	routing.mu.Lock()
	n := routing.getInfoCalls
	routing.mu.Unlock()
	t.Fatalf("timed out waiting for GetBalancerInfo calls >= %d (got %d)", minCalls, n)
	return n
}

func TestHotStandby_PrefersFreshPrincipleTargetsWithoutRouteChangeOrPingBatch(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
	poolID := ids[0]

	var pollStage atomic.Int32
	routing := &fakeRoutingClient{
		getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
			if pollStage.Add(1) == 1 {
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-2"}}, nil
			}
			return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-3"}}, nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 15 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// Connect unpinned on the pool ("obs-pool") -> background control cycle must poll GetBalancerInfo.
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId: poolID,
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
	pingsBeforeStandby := countCalls(fake.Calls(), "pingBatch")

	// Wait for poll #3 to start (with stable node-3 from poll #2), proving poll #2 finished publishing node-3.
	waitForGetInfoCalls(t, routing, 3, 2*time.Second)

	// Background standby must NOT mutate routes or call PingBatch while tunnel is running.
	if ovs := routing.snapshotOverrides(); len(ovs) != 0 {
		t.Fatalf("expected no OverrideBalancerTarget during background standby polling, got %+v", ovs)
	}
	if pings := countCalls(fake.Calls(), "pingBatch"); pings != pingsBeforeStandby {
		t.Fatalf("expected zero PingBatch calls while core is running, got %d -> %d", pingsBeforeStandby, pings)
	}

	// Degrade active node-1 -> failover must prefer fresh standby node-3 over deterministic candidates[0] (node-2).
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("HandleWatchdogSignal: %v", err)
	}
	waitForActiveTag(t, actor, "node-3", 2*time.Second)
	if pings := countCalls(fake.Calls(), "pingBatch"); pings != pingsBeforeStandby {
		t.Fatalf("expected zero PingBatch calls after standby failover, got %d -> %d", pingsBeforeStandby, pings)
	}
}

func TestHotStandby_RealSemantics_MultiTargetLeastLoad_And_UnrankedRandomFallback(t *testing.T) {
	t.Run("leastLoad_multi_target_skips_current_and_quarantined", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastLoadPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		routing.setDrift("node-1", "node-1", "node-4", "node-3")

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   poolID,
			TargetTag: "node-1",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)

		// Degrade node-1 -> quarantined; multi-target PrincipleTargets ["node-1","node-4","node-3"] picks node-4.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift 1: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-4", 2*time.Second)

		// Now on node-4 with node-1 quarantined; leastLoad reports ["node-1","node-4","node-3"].
		// Skips quarantined node-1 and current node-4 -> picks node-3 (instead of candidates[0] = node-2).
		routing.setDrift("node-4", "node-1", "node-4", "node-3")
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift 2: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-4",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-4: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("random_strategy_ignores_unranked_targets_and_uses_fallback_order", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testRandomStrategyPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		// Real Xray random strategy returns all selector tags in arbitrary order.
		routing.setDrift("node-1", "node-4", "node-3", "node-2", "node-1")

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
			EntryId:   poolID,
			TargetTag: "node-1",
		}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		// Must ignore unranked random targets and fall back to deterministic candidates[0] ("node-2").
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_ExcludesCurrentQuarantineAndWrongSelector_FallsBackToPreviousChoice(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
	poolID := ids[0]

	routing := &fakeRoutingClient{}
	// Includes current (node-1), balancer tag (obs-pool), non-matching selector (other-nonselector), and unknown tag.
	routing.setDrift("node-1", "obs-pool", "other-nonselector", "ghost-node", "node-1")

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 20 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		EntryId:   poolID,
		TargetTag: "node-1",
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForActiveTag(t, actor, "node-1", 2*time.Second)

	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade node-1: %v", err)
	}
	// None of the PrincipleTargets are eligible -> falls back to candidates[0] = "node-2".
	waitForActiveTag(t, actor, "node-2", 2*time.Second)
}

func TestHotStandby_RejectsStaleResponsesAfterNetChangedSessionNodeStopAndTTL(t *testing.T) {
	t.Run("stale_inflight_after_NetChanged", func(t *testing.T) {
		runNetChanged := func(t *testing.T, triggerNetChanged bool) {
			t.Helper()
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			poolID := ids[0]

			var blockGet atomic.Bool
			getEntered := make(chan struct{}, 1)
			releaseGet := make(chan struct{})
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if blockGet.CompareAndSwap(true, false) {
						select {
						case getEntered <- struct{}{}:
						default:
						}
						<-releaseGet
						return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-1", PrincipleTargets: []string{"node-4"}}, nil
					}
					return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-1", PrincipleTargets: []string{}}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForActiveTag(t, actor, "node-1", 2*time.Second)

			blockGet.Store(true)
			driftDone := make(chan error, 1)
			go func() { driftDone <- actor.CheckBalancerDrift(context.Background()) }()
			<-getEntered

			if triggerNetChanged {
				cellFP := netwatch.ComputeFingerprint(netwatch.FingerprintInput{Transport: enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR})
				if err := actor.ReportNetChanged(context.Background(), netwatch.NetChangedEvent{IfName: "Cell", Fingerprint: cellFP}); err != nil {
					close(releaseGet)
					t.Fatalf("ReportNetChanged: %v", err)
				}
				waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
			}

			close(releaseGet)
			if err := <-driftDone; err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			wantTag := "node-4"
			if triggerNetChanged {
				wantTag = "node-2"
			}
			waitForActiveTag(t, actor, wantTag, 2*time.Second)
		}

		t.Run("positive_control_without_NetChanged_uses_node4", func(t *testing.T) {
			runNetChanged(t, false)
		})
		t.Run("rejects_stale_after_NetChanged_falls_back_to_node2", func(t *testing.T) {
			runNetChanged(t, true)
		})
	})

	t.Run("stale_inflight_after_session_change", func(t *testing.T) {
		runSessionChange := func(t *testing.T, reconnect bool) {
			t.Helper()
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			poolID := ids[0]

			var blockGet atomic.Bool
			getEntered := make(chan struct{}, 1)
			releaseGet := make(chan struct{})
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if blockGet.CompareAndSwap(true, false) {
						select {
						case getEntered <- struct{}{}:
						default:
						}
						<-releaseGet
						return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-1", PrincipleTargets: []string{"node-4"}}, nil
					}
					return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-1"}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
				t.Fatalf("Connect 1: %v", err)
			}
			waitForActiveTag(t, actor, "node-1", 2*time.Second)

			blockGet.Store(true)
			driftDone := make(chan error, 1)
			go func() { driftDone <- actor.CheckBalancerDrift(context.Background()) }()
			<-getEntered

			if reconnect {
				if _, err := actor.Disconnect(context.Background()); err != nil {
					close(releaseGet)
					t.Fatalf("Disconnect: %v", err)
				}
				if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
					close(releaseGet)
					t.Fatalf("Connect 2: %v", err)
				}
				waitForActiveTag(t, actor, "node-1", 2*time.Second)
			}

			close(releaseGet)
			if err := <-driftDone; err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			wantTag := "node-4"
			if reconnect {
				wantTag = "node-2"
			}
			waitForActiveTag(t, actor, wantTag, 2*time.Second)
		}

		t.Run("positive_control_same_session_uses_node4", func(t *testing.T) {
			runSessionChange(t, false)
		})
		t.Run("rejects_stale_after_session_change_falls_back_to_node2", func(t *testing.T) {
			runSessionChange(t, true)
		})
	})

	t.Run("stale_inflight_after_node_switch", func(t *testing.T) {
		runNodeSwitch := func(t *testing.T, switchBeforeRelease bool) {
			t.Helper()
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			poolID := ids[0]

			var blockGet atomic.Bool
			getEntered := make(chan struct{}, 1)
			releaseGet := make(chan struct{})
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if blockGet.CompareAndSwap(true, false) {
						select {
						case getEntered <- struct{}{}:
						default:
						}
						<-releaseGet
						return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-1", PrincipleTargets: []string{"node-4"}}, nil
					}
					return &orchestrator.BalancerInfo{Tag: balancerTag, OverrideTarget: "node-2"}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Second
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForActiveTag(t, actor, "node-1", 2*time.Second)

			blockGet.Store(true)
			driftDone := make(chan error, 1)
			go func() { driftDone <- actor.CheckBalancerDrift(context.Background()) }()
			<-getEntered

			if switchBeforeRelease {
				// Switch node-1 -> node-2 while old GetBalancerInfo is in flight.
				if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
					Kind:        watchdog.SignalDegraded,
					EntryID:     poolID,
					OutboundTag: "node-1",
					ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
				}); err != nil {
					close(releaseGet)
					t.Fatalf("degrade node-1: %v", err)
				}
				waitForActiveTag(t, actor, "node-2", 2*time.Second)
			}

			close(releaseGet)
			if err := <-driftDone; err != nil {
				t.Fatalf("CheckBalancerDrift: %v", err)
			}

			degradeTag := "node-1"
			wantTag := "node-4"
			if switchBeforeRelease {
				degradeTag = "node-2"
				wantTag = "node-3"
			}
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: degradeTag,
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade %s: %v", degradeTag, err)
			}
			waitForActiveTag(t, actor, wantTag, 2*time.Second)
		}

		t.Run("positive_control_without_node_switch_uses_node4", func(t *testing.T) {
			runNodeSwitch(t, false)
		})
		t.Run("rejects_stale_after_node_switch_falls_back_to_node3", func(t *testing.T) {
			runNodeSwitch(t, true)
		})
	})

	t.Run("stops_polling_after_stop_and_offline", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		routing.setDrift("", "node-4")

		timers := orchestrator.DefaultTimers()
		timers.BalancerDriftCheckInterval = 20 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
		waitForGetInfoCalls(t, routing, 1, 2*time.Second)

		if err := actor.ReportNetworkLost(context.Background()); err != nil {
			t.Fatalf("ReportNetworkLost: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_OFFLINE, 2*time.Second)

		routing.mu.Lock()
		callsAtOffline := routing.getInfoCalls
		routing.mu.Unlock()
		time.Sleep(80 * time.Millisecond)
		routing.mu.Lock()
		callsAfterOffline := routing.getInfoCalls
		routing.mu.Unlock()
		if callsAfterOffline != callsAtOffline {
			t.Fatalf("expected no standby GetBalancerInfo polling in Offline: %d -> %d", callsAtOffline, callsAfterOffline)
		}

		// Disconnect -> Idle -> must also stay quiet.
		if _, err := actor.Disconnect(context.Background()); err != nil {
			t.Fatalf("Disconnect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)
		time.Sleep(60 * time.Millisecond)
		routing.mu.Lock()
		callsAfterStop := routing.getInfoCalls
		routing.mu.Unlock()
		if callsAfterStop != callsAfterOffline {
			t.Fatalf("expected no standby GetBalancerInfo polling in Idle: %d -> %d", callsAfterOffline, callsAfterStop)
		}
	})

	t.Run("late_inflight_after_stop_does_not_rearm_polling", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var blockGet atomic.Bool
		getEntered := make(chan struct{}, 1)
		releaseGet := make(chan struct{})
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if blockGet.CompareAndSwap(true, false) {
					select {
					case getEntered <- struct{}{}:
					default:
					}
					<-releaseGet
				}
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-4"}}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BalancerDriftCheckInterval = 20 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		blockGet.Store(true)
		driftDone := make(chan error, 1)
		go func() { driftDone <- actor.CheckBalancerDrift(context.Background()) }()
		<-getEntered

		if _, err := actor.Disconnect(context.Background()); err != nil {
			close(releaseGet)
			t.Fatalf("Disconnect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 2*time.Second)

		close(releaseGet)
		if err := <-driftDone; err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		routing.mu.Lock()
		callsAtStop := routing.getInfoCalls
		routing.mu.Unlock()
		time.Sleep(60 * time.Millisecond)
		routing.mu.Lock()
		callsAfter := routing.getInfoCalls
		routing.mu.Unlock()
		if callsAfter != callsAtStop {
			t.Fatalf("expected late GetBalancerInfo after stop not to re-arm polling: %d -> %d", callsAtStop, callsAfter)
		}
	})

	t.Run("expires_standby_after_TTL", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var mu sync.Mutex
		now := time.Unix(1795608000, 0)
		clockFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}
		advanceClock := func(d time.Duration) {
			mu.Lock()
			now = now.Add(d)
			mu.Unlock()
		}

		routing := &fakeRoutingClient{}
		routing.setDrift("node-1", "node-4")

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.StandbyTTL = 30 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(clockFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		// Advance past 30s TTL without refreshing standby.
		advanceClock(31 * time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		// Expired standby node-4 must be ignored -> falls back to candidates[0] = "node-2".
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_LoadLimiting_SingleFlight_And_EcoVsNormal(t *testing.T) {
	t.Run("single_flight_prevents_concurrent_getInfo_pileup", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var inFlight atomic.Int32
		var maxInFlight atomic.Int32
		firstEntered := make(chan struct{}, 1)
		releaseFirst := make(chan struct{})
		var blockOnce sync.Once

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				cur := inFlight.Add(1)
				for {
					prev := maxInFlight.Load()
					if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
						break
					}
				}
				defer inFlight.Add(-1)
				blockOnce.Do(func() {
					close(firstEntered)
					<-releaseFirst
				})
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-3"}}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BalancerDriftCheckInterval = 10 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		<-firstEntered
		time.Sleep(50 * time.Millisecond) // Multiple 10ms intervals elapse while first RPC is blocked.
		routing.mu.Lock()
		callsWhileBlocked := routing.getInfoCalls
		routing.mu.Unlock()
		close(releaseFirst)

		if callsWhileBlocked != 1 || maxInFlight.Load() > 1 {
			t.Fatalf("expected single-flight GetBalancerInfo (callsWhileBlocked=%d maxInFlight=%d)", callsWhileBlocked, maxInFlight.Load())
		}
	})

	t.Run("eco_profile_scales_polling_load_and_preserves_standby", func(t *testing.T) {
		measureCalls := func(profile enginev1.WatchdogPowerProfile) int {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			poolID := ids[0]

			routing := &fakeRoutingClient{}
			routing.setDrift("", "node-3")

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.BalancerDriftCheckInterval = 20 * time.Millisecond
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			settings := orchestrator.DefaultSettings()
			settings.WatchdogProfile = profile
			if _, _, err := actor.SetSettings(context.Background(), settings); err != nil {
				t.Fatalf("SetSettings: %v", err)
			}

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

			time.Sleep(250 * time.Millisecond)
			routing.mu.Lock()
			calls := routing.getInfoCalls
			routing.mu.Unlock()

			// Wait for the next poll to start so at least one completed cycle published node-3.
			nextCall := calls + 1
			if nextCall < 2 {
				nextCall = 2
			}
			waitForGetInfoCalls(t, routing, nextCall, 2*time.Second)
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			waitForActiveTag(t, actor, "node-3", 2*time.Second)
			return calls
		}

		normalCalls := measureCalls(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL)
		ecoCalls := measureCalls(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO)
		if normalCalls < 3 {
			t.Fatalf("expected >= 3 normal standby polls in 250ms, got %d", normalCalls)
		}
		if ecoCalls >= normalCalls {
			t.Fatalf("expected eco profile to poll less frequently than normal (normal=%d eco=%d)", normalCalls, ecoCalls)
		}
	})

	t.Run("skips_background_getInfo_for_single_node_entry", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testVlessConfigA)

		routing := &fakeRoutingClient{}
		timers := orchestrator.DefaultTimers()
		timers.BalancerDriftCheckInterval = 15 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: ids[0]}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
		time.Sleep(60 * time.Millisecond)

		routing.mu.Lock()
		calls := routing.getInfoCalls
		routing.mu.Unlock()
		if calls != 0 {
			t.Fatalf("expected zero GetBalancerInfo calls for single-node entry, got %d", calls)
		}
	})
}

func TestHotStandby_StoreReadErrorRetriesAndRecoversWithoutReconnect(t *testing.T) {
	t.Run("initial_arm_store_error_recovers_without_reconnect", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		routing := &fakeRoutingClient{}
		routing.setDrift("", "node-3")

		var breakStoreOnce sync.Once
		storeBroken := make(chan struct{})

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 15 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				breakStoreOnce.Do(func() {
					if _, execErr := st.DB().Exec(`ALTER TABLE geo_cache RENAME TO geo_cache_bak`); execErr != nil {
						t.Errorf("rename geo_cache: %v", execErr)
					}
					close(storeBroken)
				})
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
		<-storeBroken

		// Allow several retry ticks while store is failing; GetBalancerInfo must not be called.
		time.Sleep(60 * time.Millisecond)
		routing.mu.Lock()
		callsWhileBroken := routing.getInfoCalls
		routing.mu.Unlock()
		if callsWhileBroken != 0 {
			t.Fatalf("expected zero GetBalancerInfo calls while store read fails, got %d", callsWhileBroken)
		}

		// Restore SQLite readability without reconnecting; bounded retry must recover polling automatically.
		if _, err := st.DB().Exec(`ALTER TABLE geo_cache_bak RENAME TO geo_cache`); err != nil {
			t.Fatalf("restore geo_cache: %v", err)
		}
		waitForGetInfoCalls(t, routing, 2, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("rearm_store_error_recovers_without_reconnect", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var pollStage atomic.Int32
		storeBroken := make(chan struct{})
		var breakOnce sync.Once
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				stage := pollStage.Add(1)
				if stage == 1 {
					return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-2"}}, nil
				}
				if stage == 2 {
					breakOnce.Do(func() {
						if _, execErr := st.DB().Exec(`ALTER TABLE geo_cache RENAME TO geo_cache_bak`); execErr != nil {
							t.Errorf("rename geo_cache: %v", execErr)
						}
						close(storeBroken)
					})
					return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-2"}}, nil
				}
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-3"}}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 15 * time.Millisecond
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
		<-storeBroken

		time.Sleep(60 * time.Millisecond)
		routing.mu.Lock()
		callsWhileBroken := routing.getInfoCalls
		routing.mu.Unlock()
		if callsWhileBroken != 2 {
			t.Fatalf("expected polling to pause at 2 calls while store read fails, got %d", callsWhileBroken)
		}

		if _, err := st.DB().Exec(`ALTER TABLE geo_cache_bak RENAME TO geo_cache`); err != nil {
			t.Fatalf("restore geo_cache: %v", err)
		}
		// Poll #3 publishes node-3; waiting for poll #4 start ensures poll #3 finished publishing.
		waitForGetInfoCalls(t, routing, 4, 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})
}

func TestHotStandby_RejectsOutOfOrderConcurrentResponses(t *testing.T) {
	runCase := func(t *testing.T, staleTargets []string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var callSeq atomic.Int32
		firstEntered := make(chan struct{})
		releaseFirst := make(chan struct{})
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if callSeq.Add(1) == 1 {
					close(firstEntered)
					<-releaseFirst
					return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: staleTargets}, nil
				}
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-3"}}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		firstDone := make(chan error, 1)
		go func() {
			firstDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-firstEntered

		// Newer concurrent poll completes first and publishes node-3.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			close(releaseFirst)
			t.Fatalf("second CheckBalancerDrift: %v", err)
		}

		// Older poll completes afterwards; must NOT overwrite or erase node-3.
		close(releaseFirst)
		if err := <-firstDone; err != nil {
			t.Fatalf("first CheckBalancerDrift: %v", err)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	}

	t.Run("older_nonempty_response_cannot_overwrite_newer_response", func(t *testing.T) {
		runCase(t, []string{"node-4"})
	})

	t.Run("older_empty_response_cannot_erase_newer_response", func(t *testing.T) {
		runCase(t, nil)
	})
}

func TestHotStandby_ChecksResponseAgeAtPublishAndPreservesFetchTimestamp(t *testing.T) {
	setupDelayedPublish := func(t *testing.T, postFetchAdvance time.Duration, cancelPollBeforePublish bool) (*orchestrator.Actor, string, func(time.Duration), error) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var mu sync.Mutex
		now := time.Unix(1795608000, 0)
		var blockNextClock atomic.Bool
		var notifyNextClock atomic.Bool
		clockBlocked := make(chan struct{}, 1)
		releaseClock := make(chan struct{})
		fetchClockRecorded := make(chan struct{}, 1)

		clockFn := func() time.Time {
			if blockNextClock.CompareAndSwap(true, false) {
				select {
				case clockBlocked <- struct{}{}:
				default:
				}
				<-releaseClock
			}
			mu.Lock()
			cur := now
			mu.Unlock()
			if notifyNextClock.CompareAndSwap(true, false) {
				select {
				case fetchClockRecorded <- struct{}{}:
				default:
				}
			}
			return cur
		}
		advanceClock := func(d time.Duration) {
			mu.Lock()
			now = now.Add(d)
			mu.Unlock()
		}

		var actorRef *orchestrator.Actor
		setDone := make(chan error, 1)
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				// Hold the actor loop inside SetSettings before CheckBalancerDrift records fetch time and tries to publish.
				blockNextClock.Store(true)
				go func() {
					next := orchestrator.DefaultSettings()
					next.MinimizeToTray = false
					_, _, sErr := actorRef.SetSettings(context.Background(), next)
					setDone <- sErr
				}()
				<-clockBlocked
				notifyNextClock.Store(true)
				return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-4"}}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.StandbyTTL = 30 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(clockFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		actorRef = actor
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		pollCtx, cancelPoll := context.WithCancel(context.Background())
		defer cancelPoll()

		driftDone := make(chan error, 1)
		go func() {
			driftDone <- actor.CheckBalancerDrift(pollCtx)
		}()

		<-fetchClockRecorded
		if postFetchAdvance > 0 {
			advanceClock(postFetchAdvance)
		}
		if cancelPollBeforePublish {
			cancelPoll()
		}
		close(releaseClock)

		if err := <-setDone; err != nil {
			t.Fatalf("SetSettings: %v", err)
		}
		driftErr := <-driftDone
		return actor, poolID, advanceClock, driftErr
	}

	t.Run("rejects_response_aged_past_TTL_between_fetch_and_publish", func(t *testing.T) {
		actor, poolID, _, driftErr := setupDelayedPublish(t, 31*time.Second, false)
		if driftErr != nil {
			t.Fatalf("CheckBalancerDrift: %v", driftErr)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		// Aged-out node-4 must be rejected -> falls back to deterministic candidates[0] = node-2.
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("partial_delay_between_fetch_and_publish_consumes_TTL_from_fetch_time", func(t *testing.T) {
		actor, poolID, advanceClock, driftErr := setupDelayedPublish(t, 20*time.Second, false)
		if driftErr != nil {
			t.Fatalf("CheckBalancerDrift: %v", driftErr)
		}
		// Advance +11s after publish (31s since fetch, only 11s since publish): TTL must already be expired.
		advanceClock(11 * time.Second)
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("rejects_response_when_poll_context_expires_before_publish", func(t *testing.T) {
		actor, poolID, _, driftErr := setupDelayedPublish(t, 0, true)
		if !errors.Is(driftErr, context.Canceled) {
			t.Fatalf("expected context.Canceled from CheckBalancerDrift, got %v", driftErr)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_ChecksTTLDuringCandidateSelection(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
	poolID := ids[0]

	var mu sync.Mutex
	curNow := time.Unix(1795608000, 0)
	var watchSelectionCalls atomic.Bool
	var selectionCalls atomic.Int32
	clockFn := func() time.Time {
		if watchSelectionCalls.Load() && selectionCalls.Add(1) == 2 {
			mu.Lock()
			curNow = curNow.Add(200 * time.Millisecond)
			cur := curNow
			mu.Unlock()
			return cur
		}
		mu.Lock()
		cur := curNow
		mu.Unlock()
		return cur
	}
	advanceClock := func(d time.Duration) {
		mu.Lock()
		curNow = curNow.Add(d)
		mu.Unlock()
	}

	routing := &fakeRoutingClient{
		getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
			return &orchestrator.BalancerInfo{Tag: balancerTag, PrincipleTargets: []string{"node-4"}}, nil
		},
	}

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 80 * time.Millisecond
	timers.BackoffMax = 120 * time.Millisecond
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.BalancerDriftCheckInterval = 10 * time.Second
	timers.StandbyTTL = 30 * time.Second
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithClock(clockFn),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("CheckBalancerDrift: %v", err)
	}

	// Age standby to 29.9s (fresh on entry to handleFailoverTick, then crosses 30s TTL during candidate selection).
	advanceClock(29*time.Second + 900*time.Millisecond)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		t.Fatalf("degrade node-1: %v", err)
	}
	watchSelectionCalls.Store(true)

	// Expired node-4 must be rejected during pickStandbyCandidate -> falls back to candidates[0] (node-2).
	waitForActiveTag(t, actor, "node-2", 2*time.Second)
	if got := selectionCalls.Load(); got < 2 {
		t.Fatalf("expected at least 2 clock reads during selection, got %d", got)
	}
}

func TestHotStandby_InvalidatesCacheAndPollsOnClearOverrideBeforeSQLitePersist(t *testing.T) {
	setupPinnedPool := func(t *testing.T, routing *fakeRoutingClient) (*orchestrator.Actor, *store.Store, string, func(time.Duration)) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}
		advanceClock := func(d time.Duration) {
			nowMu.Lock()
			curNow = curNow.Add(d)
			nowMu.Unlock()
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)

		return actor, st, poolID, advanceClock
	}

	t.Run("failover_between_failed_persist_and_retry_ignores_cached_late_and_new_polls", func(t *testing.T) {
		var blockNextInfo atomic.Bool
		lateEntered := make(chan struct{})
		releaseLate := make(chan struct{})
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if blockNextInfo.CompareAndSwap(true, false) {
					close(lateEntered)
					<-releaseLate
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-2",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
		}
		actor, st, poolID, advanceClock := setupPinnedPool(t, routing)

		// 1. Seed standby cache with node-3 while pinned on node-2.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed standby CheckBalancerDrift: %v", err)
		}

		// 2. Start an in-flight poll before override clear and pause it in GetBalancerInfo.
		blockNextInfo.Store(true)
		lateDone := make(chan error, 1)
		go func() {
			lateDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-lateEntered

		// 3. Fail the next 2 active_outbound_tag writes to obs-pool so clearOverrideRPCDone stays pending across retry.
		if _, err := st.DB().Exec(`
			CREATE TABLE standby_clear_attempts (cnt INTEGER NOT NULL);
			INSERT INTO standby_clear_attempts (cnt) VALUES (0);
			CREATE TRIGGER fail_obs_pool_persist_twice
			BEFORE UPDATE OF active_outbound_tag ON servers
			WHEN NEW.active_outbound_tag = 'obs-pool'
			BEGIN
				UPDATE standby_clear_attempts SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM standby_clear_attempts) <= 2 THEN RAISE(FAIL, 'transient sqlite error')
				END;
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		// 4. Quarantine expires -> OverrideBalancerTarget("") succeeds, clearOverrideRPCDone=true, SQLite fails.
		advanceClock(30 * time.Second)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			close(releaseLate)
			t.Fatal("expected SQLite persist error on clear override")
		}
		ovsAfterClear := len(routing.snapshotOverrides())

		// 5. Late in-flight poll completes after clearOverrideRPCDone=true; must NOT republish node-3.
		close(releaseLate)
		if err := <-lateDone; err != nil {
			t.Fatalf("late CheckBalancerDrift: %v", err)
		}

		// 6. New CheckBalancerDrift while write still awaits retry must retry persist without polling/publishing standby.
		routing.mu.Lock()
		infoCallsBeforeRetry := routing.getInfoCalls
		routing.mu.Unlock()
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected second SQLite persist error while awaiting retry")
		}
		routing.mu.Lock()
		infoCallsAfterRetry := routing.getInfoCalls
		routing.mu.Unlock()
		if infoCallsAfterRetry != infoCallsBeforeRetry {
			t.Fatalf("expected no GetBalancerInfo poll while clearOverrideRPCDone awaits SQLite retry, got %d -> %d", infoCallsBeforeRetry, infoCallsAfterRetry)
		}
		if got := len(routing.snapshotOverrides()); got != ovsAfterClear {
			t.Fatalf("expected no extra OverrideBalancerTarget during SQLite retry, got %d -> %d", ovsAfterClear, got)
		}

		// 7. Failover between failed persist and retry must fall back to node-1, NOT cached/stale node-3.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:       watchdog.SignalDegraded,
			EntryID:    poolID,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade between failed persist and retry: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)
	})

	t.Run("late_poll_rejected_after_retry_succeeds", func(t *testing.T) {
		var blockNextInfo atomic.Bool
		lateEntered := make(chan struct{})
		releaseLate := make(chan struct{})
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if blockNextInfo.CompareAndSwap(true, false) {
					close(lateEntered)
					<-releaseLate
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
		}
		actor, st, poolID, advanceClock := setupPinnedPool(t, routing)

		// 1. Start in-flight poll before override clear and pause it in GetBalancerInfo.
		blockNextInfo.Store(true)
		lateDone := make(chan error, 1)
		go func() {
			lateDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-lateEntered

		// 2. Fail active_outbound_tag write to obs-pool once so first clear leaves clearOverrideRPCDone=true.
		if _, err := st.DB().Exec(`
			CREATE TABLE standby_clear_once (cnt INTEGER NOT NULL);
			INSERT INTO standby_clear_once (cnt) VALUES (0);
			CREATE TRIGGER fail_obs_pool_persist_once
			BEFORE UPDATE OF active_outbound_tag ON servers
			WHEN NEW.active_outbound_tag = 'obs-pool'
			BEGIN
				UPDATE standby_clear_once SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM standby_clear_once) = 1 THEN RAISE(FAIL, 'transient sqlite error')
				END;
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		// 3. Quarantine expires -> RPC clears override, SQLite fails once.
		advanceClock(30 * time.Second)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			close(releaseLate)
			t.Fatal("expected SQLite persist error on first clear")
		}

		// 4. Retry CheckBalancerDrift succeeds in SQLite and restores activeTag=obs-pool.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			close(releaseLate)
			t.Fatalf("retry CheckBalancerDrift: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		// 5. Release stale pre-clear poll -> must be rejected even after retry succeeded (falls back to node-2, not node-3).
		close(releaseLate)
		if err := <-lateDone; err != nil {
			t.Fatalf("late CheckBalancerDrift: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("fresh_poll_after_retry_succeeds_populates_standby", func(t *testing.T) {
		var allowNode4 atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				target := "node-3"
				if allowNode4.Load() {
					target = "node-4"
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					PrincipleTargets: []string{target},
				}, nil
			},
		}
		actor, st, poolID, advanceClock := setupPinnedPool(t, routing)

		if _, err := st.DB().Exec(`
			CREATE TABLE standby_clear_refresh (cnt INTEGER NOT NULL);
			INSERT INTO standby_clear_refresh (cnt) VALUES (0);
			CREATE TRIGGER fail_obs_pool_persist_refresh_once
			BEFORE UPDATE OF active_outbound_tag ON servers
			WHEN NEW.active_outbound_tag = 'obs-pool'
			BEGIN
				UPDATE standby_clear_refresh SET cnt = cnt + 1;
				SELECT CASE
					WHEN (SELECT cnt FROM standby_clear_refresh) = 1 THEN RAISE(FAIL, 'transient sqlite error')
				END;
			END;`); err != nil {
			t.Fatalf("install trigger: %v", err)
		}

		advanceClock(30 * time.Second)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected SQLite persist error on first clear")
		}
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("retry CheckBalancerDrift: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		allowNode4.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("fresh post-retry CheckBalancerDrift: %v", err)
		}
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-4", 2*time.Second)
	})
}

func TestHotStandby_ClearOverrideRace_DegradationCancelAndSessionChange(t *testing.T) {
	setup := func(t *testing.T, routing *fakeRoutingClient, minSwitch time.Duration) (*orchestrator.Actor, string, func(time.Duration)) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}
		advanceClock := func(d time.Duration) {
			nowMu.Lock()
			curNow = curNow.Add(d)
			nowMu.Unlock()
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = minSwitch
		timers.BackoffMax = max(minSwitch, 20*time.Millisecond)
		timers.MinSwitchInterval = minSwitch
		timers.QuarantineBackoff = []time.Duration{10 * time.Second}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)

		return actor, poolID, advanceClock
	}

	t.Run("degradation_during_blocked_clear_override_ignores_cached_inflight_and_parallel_polls", func(t *testing.T) {
		var blockNextInfo atomic.Bool
		lateEntered := make(chan struct{})
		releaseLate := make(chan struct{})

		var blockClear atomic.Bool
		clearEntered := make(chan struct{})
		releaseClear := make(chan struct{})

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if blockNextInfo.CompareAndSwap(true, false) {
					close(lateEntered)
					<-releaseLate
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-2",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "" && blockClear.CompareAndSwap(true, false) {
					close(clearEntered)
					<-releaseClear
				}
				return nil
			},
		}
		actor, poolID, advanceClock := setup(t, routing, 5*time.Millisecond)

		// 1. Seed standby cache with node-3 while pinned on node-2.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed standby CheckBalancerDrift: %v", err)
		}

		// 2. Start an in-flight GetBalancerInfo poll and pause it before override clear starts.
		blockNextInfo.Store(true)
		lateDone := make(chan error, 1)
		go func() {
			lateDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-lateEntered

		// 3. Quarantine expires -> start OverrideBalancerTarget("") and block in overrideHook.
		advanceClock(30 * time.Second)
		blockClear.Store(true)
		clearDone := make(chan error, 1)
		go func() {
			clearDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-clearEntered

		// 4. Release the in-flight poll while clear is blocked; it must NOT republish node-3.
		close(releaseLate)
		if err := <-lateDone; err != nil {
			close(releaseClear)
			t.Fatalf("late CheckBalancerDrift: %v", err)
		}

		// 5. Parallel CheckBalancerDrift while clear RPC is blocked must NOT hang on routingMu or poll.
		routing.mu.Lock()
		infoBefore := routing.getInfoCalls
		routing.mu.Unlock()
		parallelDone := make(chan error, 1)
		go func() {
			parallelDone <- actor.CheckBalancerDrift(context.Background())
		}()
		select {
		case err := <-parallelDone:
			if err != nil {
				close(releaseClear)
				t.Fatalf("parallel CheckBalancerDrift: %v", err)
			}
		case <-time.After(500 * time.Millisecond):
			close(releaseClear)
			t.Fatal("parallel CheckBalancerDrift hung while clear override RPC was blocked")
		}
		routing.mu.Lock()
		infoAfter := routing.getInfoCalls
		routing.mu.Unlock()
		if infoAfter != infoBefore {
			close(releaseClear)
			t.Fatalf("expected no GetBalancerInfo while clear override is in flight, got %d -> %d", infoBefore, infoAfter)
		}

		// 6. Degrade node-2 while clear RPC is blocked; failover must pick node-1, NOT standby node-3.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-2",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			close(releaseClear)
			t.Fatalf("degrade node-2: %v", err)
		}
		// Allow failover tick to enter StateSwitching and block on routingMu waiting for clear RPC.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			st, _ := actor.Status(context.Background())
			if st.GetState() == enginev1.ConnectionState_CONNECTION_STATE_SWITCHING {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}

		close(releaseClear)
		if err := <-clearDone; err != nil {
			t.Fatalf("clear CheckBalancerDrift: %v", err)
		}

		waitForActiveTag(t, actor, "node-1", 2*time.Second)
	})

	t.Run("clear_finishes_in_degraded_before_failover_tick_and_does_not_repin_or_use_standby", func(t *testing.T) {
		runCase := func(t *testing.T, runClear bool) {
			t.Helper()
			var blockClear atomic.Bool
			clearEntered := make(chan struct{})
			releaseClear := make(chan struct{})
			var repinnedQuarantined atomic.Bool

			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					overrideTarget := "node-2"
					if clearEnteredClosed(clearEntered) {
						overrideTarget = ""
					}
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   overrideTarget,
						PrincipleTargets: []string{"node-3"},
					}, nil
				},
				overrideHook: func(_ context.Context, _ string, target string) error {
					if target == "" && blockClear.CompareAndSwap(true, false) {
						close(clearEntered)
						<-releaseClear
					}
					if target == "node-2" && !clearEnteredClosed(clearEntered) {
						return nil
					}
					if target == "node-2" && clearEnteredClosed(clearEntered) {
						repinnedQuarantined.Store(true)
					}
					return nil
				},
			}
			actor, poolID, advanceClock := setup(t, routing, 200*time.Millisecond)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("seed standby: %v", err)
			}

			advanceClock(30 * time.Second)
			var clearDone chan error
			if runClear {
				blockClear.Store(true)
				clearDone = make(chan error, 1)
				go func() {
					clearDone <- actor.CheckBalancerDrift(context.Background())
				}()
				<-clearEntered
			}

			// Degrade node-2 while clear RPC is blocked (or directly in positive control); failoverTimer is 200ms away.
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-2",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				if runClear {
					close(releaseClear)
				}
				t.Fatalf("degrade node-2: %v", err)
			}

			if runClear {
				// Clear RPC finishes BEFORE failover tick fires.
				close(releaseClear)
				if err := <-clearDone; err != nil {
					t.Fatalf("clear CheckBalancerDrift: %v", err)
				}

				// A drift check while still in StateDegraded must NOT re-pin quarantined node-2 or republish node-3.
				if err := actor.CheckBalancerDrift(context.Background()); err != nil {
					t.Fatalf("follow-up CheckBalancerDrift in degraded: %v", err)
				}
				if repinnedQuarantined.Load() {
					t.Fatal("unexpected re-pin of quarantined node-2 after OverrideBalancerTarget(\"\") succeeded")
				}
				waitForActiveTag(t, actor, "node-1", 2*time.Second)
				return
			}

			waitForActiveTag(t, actor, "node-3", 2*time.Second)
		}

		t.Run("positive_control_without_clear_uses_seeded_node3", func(t *testing.T) {
			runCase(t, false)
		})
		t.Run("clear_invalidates_seeded_standby_and_falls_back_to_node1", func(t *testing.T) {
			runCase(t, true)
		})
	})

	t.Run("cleanup_on_rpc_error_cancel_and_session_change", func(t *testing.T) {
		var failNextClear atomic.Bool
		var blockNextClear atomic.Bool
		clearEntered := make(chan struct{})
		releaseClear := make(chan struct{})
		var allowNode4 atomic.Bool

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				target := "node-3"
				if allowNode4.Load() {
					target = "node-4"
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					PrincipleTargets: []string{target},
				}, nil
			},
			overrideHook: func(ctx context.Context, _ string, target string) error {
				if target == "" {
					if failNextClear.CompareAndSwap(true, false) {
						return errors.New("transient clear error")
					}
					if blockNextClear.CompareAndSwap(true, false) {
						close(clearEntered)
						<-releaseClear
						return ctx.Err()
					}
				}
				return nil
			},
		}
		actor, poolID, advanceClock := setup(t, routing, 5*time.Millisecond)

		// 1. Fail clear RPC -> token must be cleaned up so retry succeeds and fresh standby updates.
		advanceClock(30 * time.Second)
		failNextClear.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift to return OverrideBalancerTarget(\"\") error")
		}
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("retry CheckBalancerDrift after error: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		// 2. Pin node-2 again, start clear RPC that blocks, then change session via Disconnect + Connect.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("re-degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)

		advanceClock(30 * time.Second)
		blockNextClear.Store(true)
		canceledCtx, cancelFn := context.WithCancel(context.Background())
		staleClearDone := make(chan error, 1)
		go func() {
			staleClearDone <- actor.CheckBalancerDrift(canceledCtx)
		}()
		<-clearEntered
		cancelFn()

		if _, err := actor.Disconnect(context.Background()); err != nil {
			close(releaseClear)
			t.Fatalf("Disconnect: %v", err)
		}
		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			close(releaseClear)
			t.Fatalf("reconnect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		// New session must NOT be stuck by old clearOverrideToken; fresh standby node-4 must work.
		allowNode4.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			close(releaseClear)
			t.Fatalf("new session CheckBalancerDrift: %v", err)
		}

		close(releaseClear)
		_ = <-staleClearDone

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("new session degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-4", 2*time.Second)
	})
}

func clearEnteredClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestHotStandby_DriftRepairFailure_ExcludesActualTargetUntilConfirmed(t *testing.T) {
	const testNode3BeforeNode2PoolConfig = `{
  "remarks": "🇪🇺 Observatory Pool node-3 before node-2",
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
        "strategy": {"type": "leastPing"}
      }
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000071"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000073"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000072"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000074"}]}]}}
  ]
}`

	setupPinnedNode1 := func(t *testing.T, routing *fakeRoutingClient) (*orchestrator.Actor, string, func(time.Duration)) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testNode3BeforeNode2PoolConfig)
		poolID := ids[0]

		var nowMu sync.Mutex
		curNow := time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curNow
		}
		advanceClock := func(d time.Duration) {
			nowMu.Lock()
			curNow = curNow.Add(d)
			nowMu.Unlock()
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithClock(nowFn),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		// Degrade node-4 so actor pins node-1 (first candidate in outbounds).
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-4",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		}); err != nil {
			t.Fatalf("degrade node-4: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)

		return actor, poolID, advanceClock
	}

	t.Run("repair_failure_invalidates_prior_standby_and_excludes_drifted_target_on_failover", func(t *testing.T) {
		var simulateDrift atomic.Bool
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if simulateDrift.Load() {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-3",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("override repair failed")
				}
				return nil
			},
		}
		actor, poolID, advanceClock := setupPinnedNode1(t, routing)

		// 1. Seed previously saved standby recommendation = node-3 while pinned cleanly on node-1.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed standby CheckBalancerDrift: %v", err)
		}

		// 2. Xray drifts to node-3 and drift repair OverrideBalancerTarget("node-1") fails with ctx alive.
		simulateDrift.Store(true)
		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift to return OverrideBalancerTarget repair error")
		}

		// 3. Degrade logical node-1 -> failover MUST exclude actual drifted node-3 and pick node-2.
		advanceClock(1 * time.Second)
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("blocked_repair_ignores_older_parallel_poll_and_recovers_only_after_confirmed_repair", func(t *testing.T) {
		var blockOlderPoll atomic.Bool
		olderEntered := make(chan struct{})
		releaseOlder := make(chan struct{})

		var simulateDrift atomic.Bool
		var blockRepair atomic.Bool
		repairEntered := make(chan struct{})
		releaseRepair := make(chan struct{})
		var repairErrMu sync.Mutex
		var repairErr error = errors.New("repair rpc failed")
		var confirmCleanNode2 atomic.Bool

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if blockOlderPoll.CompareAndSwap(true, false) {
					close(olderEntered)
					<-releaseOlder
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				if confirmCleanNode2.Load() {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-2"},
					}, nil
				}
				if simulateDrift.Load() {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-3",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && blockRepair.CompareAndSwap(true, false) {
					close(repairEntered)
					<-releaseRepair
					repairErrMu.Lock()
					err := repairErr
					repairErrMu.Unlock()
					return err
				}
				return nil
			},
		}
		actor, poolID, advanceClock := setupPinnedNode1(t, routing)

		// 1. Start older poll (seq=1) returning non-drifted node-3 and pause it before drift is detected.
		blockOlderPoll.Store(true)
		olderDone := make(chan error, 1)
		go func() {
			olderDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-olderEntered

		// 2. Newer check (seq=2) detects drift to node-3 and blocks in OverrideBalancerTarget("node-1").
		simulateDrift.Store(true)
		blockRepair.Store(true)
		driftDone := make(chan error, 1)
		go func() {
			driftDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-repairEntered

		// 3. Release older poll (seq=1) while repair is blocked; it must NOT clear drift or publish node-3.
		close(releaseOlder)
		if err := <-olderDone; err != nil {
			close(releaseRepair)
			t.Fatalf("older CheckBalancerDrift: %v", err)
		}

		// 4. Parallel CheckBalancerDrift while repair is blocked must NOT hang on routingMu.
		parallelDone := make(chan error, 1)
		go func() {
			parallelDone <- actor.CheckBalancerDrift(context.Background())
		}()
		select {
		case err := <-parallelDone:
			if err != nil {
				close(releaseRepair)
				t.Fatalf("parallel CheckBalancerDrift during repair: %v", err)
			}
		case <-time.After(500 * time.Millisecond):
			close(releaseRepair)
			t.Fatal("parallel CheckBalancerDrift hung while drift repair RPC was blocked")
		}

		// 5. Fail repair RPC -> drift exclusion remains active until repair is confirmed.
		close(releaseRepair)
		if err := <-driftDone; err == nil {
			t.Fatal("expected blocked repair CheckBalancerDrift to fail")
		}

		// 6. Confirm repair with a fresh check returning OverrideTarget=node-1 and PrincipleTargets=[node-2].
		confirmCleanNode2.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("confirm repair CheckBalancerDrift: %v", err)
		}

		// 7. Degrade node-1 -> picks confirmed standby node-2.
		advanceClock(1 * time.Second)
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

const testNode3BeforeNode2PoolConfig = `{
  "remarks": "🇪🇺 Observatory Pool node-3 before node-2",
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
        "strategy": {"type": "leastPing"}
      }
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000081"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000083"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000082"}]}]}},
    {"tag": "node-4", "protocol": "vless", "settings": {"vnext": [{"address": "n4.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000084"}]}]}}
  ]
}`

func setupPinnedNode1PoolActor(t *testing.T, poolCfg string, routing orchestrator.RoutingClient, adapter libxray.Adapter, backoff time.Duration) (*orchestrator.Actor, string) {
	t.Helper()
	st, ss, vault := openTestActorStore(t)
	if adapter == nil {
		adapter = libxray.NewFakeAdapter()
	}
	ids := seedSubscriptionBodies(t, ss, adapter, poolCfg)
	poolID := ids[0]

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = backoff
	timers.BackoffMax = max(backoff, 20*time.Millisecond)
	timers.MinSwitchInterval = 5 * time.Millisecond
	timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
	timers.BalancerDriftCheckInterval = 1 * time.Hour
	timers.StandbyTTL = 5 * time.Hour
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithRoutingClient(routing),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	t.Cleanup(func() { _ = actor.Close() })

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-4",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
	}); err != nil {
		t.Fatalf("degrade node-4: %v", err)
	}
	waitForActiveTag(t, actor, "node-1", 2*time.Second)
	return actor, poolID
}

func TestHotStandby_OutOfOrderDriftResponses(t *testing.T) {
	t.Run("older_drifted_response_cannot_clear_newer_clean_standby_or_repeat_rpc", func(t *testing.T) {
		var callSeq atomic.Int32
		olderEntered := make(chan struct{})
		releaseOlder := make(chan struct{})
		var repairCalls atomic.Int32

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if callSeq.Add(1) == 1 {
					close(olderEntered)
					<-releaseOlder
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-4",
						PrincipleTargets: []string{"node-4"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && callSeq.Load() >= 2 {
					repairCalls.Add(1)
				}
				return nil
			},
		}
		actor, poolID := setupPinnedNode1PoolActor(t, testObservatoryLeastPingPoolConfig, routing, nil, 5*time.Millisecond)

		olderDone := make(chan error, 1)
		go func() {
			olderDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-olderEntered

		// Newer request #2 confirms node-1 and caches standby node-3.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			close(releaseOlder)
			t.Fatalf("newer CheckBalancerDrift: %v", err)
		}

		// Older request #1 returns drifted node-4 afterwards -> must be ignored before cache clear and RPC.
		close(releaseOlder)
		if err := <-olderDone; err != nil {
			t.Fatalf("older CheckBalancerDrift: %v", err)
		}
		if got := repairCalls.Load(); got != 0 {
			t.Fatalf("expected zero OverrideBalancerTarget repair RPCs from stale drifted response, got %d", got)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("older_drifted_response_cannot_overwrite_newer_drifted_targets_after_repair_failure", func(t *testing.T) {
		var callSeq atomic.Int32
		olderEntered := make(chan struct{})
		releaseOlder := make(chan struct{})
		var repairAttempts atomic.Int32

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if callSeq.Add(1) == 1 {
					close(olderEntered)
					<-releaseOlder
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-4",
						PrincipleTargets: []string{"node-4"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-3",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && callSeq.Load() >= 1 {
					repairAttempts.Add(1)
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupPinnedNode1PoolActor(t, testNode3BeforeNode2PoolConfig, routing, nil, 5*time.Millisecond)
		attemptsBefore := repairAttempts.Load()

		olderDone := make(chan error, 1)
		go func() {
			olderDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-olderEntered

		// Newer request #2 observes drift to node-3 and fails repair -> driftedTargets = {node-3}.
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			close(releaseOlder)
			t.Fatal("expected newer CheckBalancerDrift repair RPC to fail")
		}
		attemptsAfterNewer := repairAttempts.Load()
		if attemptsAfterNewer != attemptsBefore+1 {
			close(releaseOlder)
			t.Fatalf("expected exactly 1 repair attempt for newer drift, got %d -> %d", attemptsBefore, attemptsAfterNewer)
		}

		// Older request #1 returns drift to node-4 afterwards -> must NOT replace driftedTargets {node-3} or repeat RPC.
		close(releaseOlder)
		if err := <-olderDone; err != nil {
			t.Fatalf("older CheckBalancerDrift: %v", err)
		}
		if got := repairAttempts.Load(); got != attemptsAfterNewer {
			t.Fatalf("expected no second repair RPC from stale drifted response, got %d -> %d", attemptsAfterNewer, got)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		// Must keep excluding newer drifted node-3 and select node-2.
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_DelayedDriftResponseInDegradedWithoutRPC(t *testing.T) {
	var stage atomic.Int32
	pollEntered := make(chan struct{})
	releasePoll := make(chan struct{})
	var repairRPCs atomic.Int32

	routing := &fakeRoutingClient{
		getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
			if stage.Add(1) == 1 {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-3"},
				}, nil
			}
			close(pollEntered)
			<-releasePoll
			return &orchestrator.BalancerInfo{
				Tag:              balancerTag,
				OverrideTarget:   "node-3",
				PrincipleTargets: []string{"node-3"},
			}, nil
		},
		overrideHook: func(_ context.Context, _ string, target string) error {
			if target == "node-1" && stage.Load() >= 2 {
				repairRPCs.Add(1)
			}
			return nil
		},
	}
	actor, poolID := setupPinnedNode1PoolActor(t, testNode3BeforeNode2PoolConfig, routing, nil, 150*time.Millisecond)

	// 1. Seed standby node-3 while cleanly pinned on node-1.
	if err := actor.CheckBalancerDrift(context.Background()); err != nil {
		t.Fatalf("seed CheckBalancerDrift: %v", err)
	}

	// 2. Start poll #2 and pause it before SignalDegraded arrives.
	pollDone := make(chan error, 1)
	go func() {
		pollDone <- actor.CheckBalancerDrift(context.Background())
	}()
	<-pollEntered

	// 3. Degrade node-1 -> StateDegraded with 150ms failover timer.
	if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
		Kind:        watchdog.SignalDegraded,
		EntryID:     poolID,
		OutboundTag: "node-1",
		ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
	}); err != nil {
		close(releasePoll)
		t.Fatalf("degrade node-1: %v", err)
	}

	// 4. Release delayed drifted response in StateDegraded BEFORE failover tick:
	//    must invalidate standby node-3 and exclude drifted node-3 without calling OverrideBalancerTarget.
	close(releasePoll)
	if err := <-pollDone; err != nil {
		t.Fatalf("delayed CheckBalancerDrift: %v", err)
	}
	if got := repairRPCs.Load(); got != 0 {
		t.Fatalf("expected zero repair RPCs in StateDegraded, got %d", got)
	}

	waitForActiveTag(t, actor, "node-2", 2*time.Second)
}

func TestHotStandby_AmbiguousDriftPrincipleTargetsKeepsFallback(t *testing.T) {
	t.Run("full_list_with_repair_rpc_error_falls_back_to_node2", func(t *testing.T) {
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-1", "node-2", "node-3", "node-4"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupPinnedNode1PoolActor(t, testObservatoryLeastPingPoolConfig, routing, nil, 5*time.Millisecond)

		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift to return repair RPC error")
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("unambiguous_single_principle_target_with_repair_error_still_excluded", func(t *testing.T) {
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupPinnedNode1PoolActor(t, testNode3BeforeNode2PoolConfig, routing, nil, 5*time.Millisecond)

		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift to return repair RPC error")
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_AutoPoolUnexpectedOverrideExcludedWithoutPollingRPC(t *testing.T) {
	setupAutoPool := func(t *testing.T, routing *fakeRoutingClient, backoff time.Duration) (*orchestrator.Actor, string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = backoff
		timers.BackoffMax = max(backoff, 20*time.Millisecond)
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
		return actor, poolID
	}

	t.Run("excludes_unexpected_override_and_picks_second_standby_without_polling_rpc", func(t *testing.T) {
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-3",
					PrincipleTargets: []string{"node-3", "node-4"},
				}, nil
			},
		}
		actor, poolID := setupAutoPool(t, routing, 5*time.Millisecond)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}
		if ovs := routing.snapshotOverrides(); len(ovs) != 0 {
			t.Fatalf("expected zero OverrideBalancerTarget RPCs during auto-pool polling, got %+v", ovs)
		}

		// Watchdog degrades node-1 -> currentTag is obs-pool, so node-3 must be excluded and node-4 selected.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-4", 2*time.Second)
	})

	t.Run("delayed_response_in_degraded_excludes_unexpected_override_from_fallback_without_rpc", func(t *testing.T) {
		pollEntered := make(chan struct{})
		releasePoll := make(chan struct{})
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				close(pollEntered)
				<-releasePoll
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-2",
					PrincipleTargets: []string{"node-2"},
				}, nil
			},
		}
		actor, poolID := setupAutoPool(t, routing, 150*time.Millisecond)

		pollDone := make(chan error, 1)
		go func() {
			pollDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-pollEntered

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			close(releasePoll)
			t.Fatalf("degrade node-1: %v", err)
		}

		close(releasePoll)
		if err := <-pollDone; err != nil {
			t.Fatalf("delayed CheckBalancerDrift: %v", err)
		}
		if ovs := routing.snapshotOverrides(); len(ovs) != 0 {
			t.Fatalf("expected zero OverrideBalancerTarget RPCs before failover tick, got %+v", ovs)
		}

		// node-2 is confirmed active OverrideTarget -> fallback must skip node-2 and choose node-3.
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("clears_unexpected_override_exclusion_when_later_poll_reports_empty_override", func(t *testing.T) {
		var stage atomic.Int32
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-3",
						PrincipleTargets: []string{"node-3", "node-4"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-3", "node-4"},
				}, nil
			},
		}
		actor, poolID := setupAutoPool(t, routing, 5*time.Millisecond)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift 1: %v", err)
		}
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift 2: %v", err)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})
}

type fixedAPIPortAdapter struct {
	*libxray.FakeAdapter
	apiPort int
}

func (a *fixedAPIPortAdapter) GetFreePorts(count int, excludePorts []int) ([]int, error) {
	ports, err := a.FakeAdapter.GetFreePorts(count, excludePorts)
	if err != nil {
		return nil, err
	}
	if len(ports) >= 3 && a.apiPort > 0 {
		ports[2] = a.apiPort
	}
	return ports, nil
}

func TestHotStandby_RealGRPCRoutingClientRejectsForeignBalancerTag(t *testing.T) {
	encodeBalancerResp := func(tag, overrideTarget string, principleTargets []string) []byte {
		var bm []byte
		if tag != "" {
			bm = protowire.AppendTag(bm, 1, protowire.BytesType)
			bm = protowire.AppendString(bm, tag)
		}
		if overrideTarget != "" {
			var ov []byte
			ov = protowire.AppendTag(ov, 2, protowire.BytesType)
			ov = protowire.AppendString(ov, overrideTarget)
			bm = protowire.AppendTag(bm, 5, protowire.BytesType)
			bm = protowire.AppendBytes(bm, ov)
		}
		if len(principleTargets) > 0 {
			var pt []byte
			for _, target := range principleTargets {
				pt = protowire.AppendTag(pt, 1, protowire.BytesType)
				pt = protowire.AppendString(pt, target)
			}
			bm = protowire.AppendTag(bm, 6, protowire.BytesType)
			bm = protowire.AppendBytes(bm, pt)
		}
		var resp []byte
		resp = protowire.AppendTag(resp, 1, protowire.BytesType)
		resp = protowire.AppendBytes(resp, bm)
		return resp
	}

	runForeignTagScenario := func(t *testing.T, withExistingDrift bool) {
		t.Helper()
		var (
			mu            sync.Mutex
			respTag       = "obs-pool"
			respOverride  = "node-1"
			respTargets   = []string{"node-3"}
			failOverride  bool
			getInfoCalls  int
			overrideCalls []string
		)

		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if len(body) < 5 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			payload := body[5:]

			var respPayload []byte
			switch r.URL.Path {
			case "/xray.app.router.command.RoutingService/GetBalancerInfo":
				mu.Lock()
				getInfoCalls++
				tag, ov, pts := respTag, respOverride, append([]string(nil), respTargets...)
				mu.Unlock()
				respPayload = encodeBalancerResp(tag, ov, pts)

			case "/xray.app.router.command.RoutingService/OverrideBalancerTarget":
				var target string
				b := payload
				for len(b) > 0 {
					num, typ, n := protowire.ConsumeTag(b)
					if n < 0 {
						break
					}
					b = b[n:]
					if typ == protowire.BytesType {
						s, m := protowire.ConsumeString(b)
						b = b[m:]
						if num == 2 {
							target = s
						}
					} else {
						m := protowire.ConsumeFieldValue(num, typ, b)
						b = b[m:]
					}
				}
				mu.Lock()
				overrideCalls = append(overrideCalls, target)
				shouldFail := failOverride
				mu.Unlock()
				if shouldFail {
					w.Header().Set("Content-Type", "application/grpc")
					w.Header().Set("Grpc-Status", "13")
					w.Header().Set("Grpc-Message", "simulated override failure")
					w.WriteHeader(http.StatusOK)
					return
				}
			}

			frame := make([]byte, 5+len(respPayload))
			binary.BigEndian.PutUint32(frame[1:5], uint32(len(respPayload)))
			copy(frame[5:], respPayload)
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(frame)
		}))
		protocols := new(http.Protocols)
		protocols.SetUnencryptedHTTP2(true)
		srv.Config.Protocols = protocols
		srv.Start()
		defer srv.Close()

		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())

		adapter := &fixedAPIPortAdapter{FakeAdapter: libxray.NewFakeAdapter(), apiPort: port}
		client := orchestrator.NewGRPCRoutingClient(nil)
		poolCfg := testObservatoryLeastPingPoolConfig
		if withExistingDrift {
			poolCfg = testNode3BeforeNode2PoolConfig
		}
		actor, poolID := setupPinnedNode1PoolActor(t, poolCfg, client, adapter, 5*time.Millisecond)

		if withExistingDrift {
			// Seed failed drift repair on obs-pool -> driftedTargets={node-3}.
			mu.Lock()
			respTag = "obs-pool"
			respOverride = "node-3"
			respTargets = []string{"node-3"}
			failOverride = true
			mu.Unlock()
			if err := actor.CheckBalancerDrift(context.Background()); err == nil {
				t.Fatal("expected initial drift repair on obs-pool to fail")
			}

			// Foreign balancer response with matching override must be rejected by GRPCRoutingClient:85
			// without clearing driftedTargets or issuing OverrideBalancerTarget.
			mu.Lock()
			respTag = "foreign-pool"
			respOverride = "node-1"
			respTargets = []string{"node-3"}
			failOverride = false
			mu.Unlock()
			if _, err := client.GetBalancerInfo(context.Background(), port, "obs-pool"); err == nil {
				t.Fatal("expected GRPCRoutingClient.GetBalancerInfo to reject foreign balancer tag")
			}
			mu.Lock()
			infoBefore := getInfoCalls
			overridesBefore := len(overrideCalls)
			mu.Unlock()
			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("CheckBalancerDrift on foreign tag error: %v", err)
			}
			mu.Lock()
			infoAfter := getInfoCalls
			overridesAfter := len(overrideCalls)
			mu.Unlock()
			if infoAfter != infoBefore+1 {
				t.Fatalf("expected CheckBalancerDrift to call GetBalancerInfo once, got %d -> %d", infoBefore, infoAfter)
			}
			if overridesAfter != overridesBefore {
				t.Fatalf("expected zero OverrideBalancerTarget RPCs on foreign tag, got %d -> %d", overridesBefore, overridesAfter)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			// Must preserve driftedTargets={node-3} and select node-2.
			waitForActiveTag(t, actor, "node-2", 2*time.Second)
			return
		}

		// Seed standby node-3 on matching obs-pool.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed standby CheckBalancerDrift: %v", err)
		}

		// Foreign balancer response with different override must be rejected by GRPCRoutingClient:85
		// without clearing standby cache or issuing OverrideBalancerTarget.
		mu.Lock()
		respTag = "foreign-pool"
		respOverride = "node-4"
		respTargets = []string{"node-4"}
		mu.Unlock()
		if _, err := client.GetBalancerInfo(context.Background(), port, "obs-pool"); err == nil {
			t.Fatal("expected GRPCRoutingClient.GetBalancerInfo to reject foreign balancer tag")
		}
		mu.Lock()
		infoBefore := getInfoCalls
		overridesBefore := len(overrideCalls)
		mu.Unlock()
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift on foreign tag error: %v", err)
		}
		mu.Lock()
		infoAfter := getInfoCalls
		overridesAfter := len(overrideCalls)
		mu.Unlock()
		if infoAfter != infoBefore+1 {
			t.Fatalf("expected CheckBalancerDrift to call GetBalancerInfo once, got %d -> %d", infoBefore, infoAfter)
		}
		if overridesAfter != overridesBefore {
			t.Fatalf("expected zero OverrideBalancerTarget RPCs on foreign tag, got %d -> %d", overridesBefore, overridesAfter)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		// Must preserve cached standby node-3.
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	}

	t.Run("foreign_tag_with_other_override_preserves_standby_and_skips_rpc", func(t *testing.T) {
		runForeignTagScenario(t, false)
	})
	t.Run("foreign_tag_with_matching_override_preserves_drifted_targets", func(t *testing.T) {
		runForeignTagScenario(t, true)
	})
}

func TestHotStandby_OutOfOrderPublishWithTransientStoreReadFailure(t *testing.T) {
	runCase := func(t *testing.T, seedPrior bool, newerTargets []string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
		poolID := ids[0]

		var callSeq atomic.Int32
		olderEntered := make(chan struct{})
		releaseOlder := make(chan struct{})
		var breakOnce sync.Once

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				seq := callSeq.Add(1)
				if seedPrior && seq == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-4"},
					}, nil
				}
				olderSeq := int32(1)
				newerSeq := int32(2)
				if seedPrior {
					olderSeq = 2
					newerSeq = 3
				}
				if seq == olderSeq {
					close(olderEntered)
					<-releaseOlder
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-4"},
					}, nil
				}
				if seq == newerSeq {
					breakOnce.Do(func() {
						if _, execErr := st.DB().Exec(`ALTER TABLE geo_cache RENAME TO geo_cache_bak`); execErr != nil {
							t.Errorf("rename geo_cache: %v", execErr)
						}
					})
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: newerTargets,
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: nil,
				}, nil
			},
		}

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

		// Degrade node-2 to pin node-1; remaining candidates are [node-3, node-4] so candidates[0] is node-3.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-2",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-2: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)

		if seedPrior {
			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("seed CheckBalancerDrift: %v", err)
			}
		}

		// Start older poll #1 and pause it before poll #2 runs.
		olderDone := make(chan error, 1)
		go func() {
			olderDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-olderEntered

		// Newer poll #2 confirms pin and fails SQLite read during publish step.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			close(releaseOlder)
			t.Fatalf("newer CheckBalancerDrift: %v", err)
		}

		// Restore SQLite before releasing older poll #1 (which carries stale node-4).
		if _, err := st.DB().Exec(`ALTER TABLE geo_cache_bak RENAME TO geo_cache`); err != nil {
			close(releaseOlder)
			t.Fatalf("restore geo_cache: %v", err)
		}

		close(releaseOlder)
		if err := <-olderDone; err != nil {
			t.Fatalf("older CheckBalancerDrift: %v", err)
		}

		// Degrading node-1 must NOT use stale node-4; must fall back to candidates[0] = node-3.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	}

	t.Run("older_nonempty_rejected_after_newer_empty_publish_fails_sqlite", func(t *testing.T) {
		runCase(t, true, nil)
	})
	t.Run("older_nonempty_rejected_after_newer_nonempty_publish_fails_sqlite", func(t *testing.T) {
		runCase(t, true, []string{"node-3"})
	})

	t.Run("transient_store_failure_revokes_old_and_preserves_fresh_order", func(t *testing.T) {
		runOrderCase := func(t *testing.T, newerTargets []string, wantTag string) {
			t.Helper()
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastLoadPoolConfig)
			poolID := ids[0]

			var callSeq atomic.Int32
			var breakOnce sync.Once
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if callSeq.Add(1) == 1 {
						return &orchestrator.BalancerInfo{
							Tag:              balancerTag,
							OverrideTarget:   "node-1",
							PrincipleTargets: []string{"node-4", "node-2", "node-3"},
						}, nil
					}
					breakOnce.Do(func() {
						if _, execErr := st.DB().Exec(`ALTER TABLE geo_cache RENAME TO geo_cache_bak`); execErr != nil {
							t.Errorf("rename geo_cache: %v", execErr)
						}
					})
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: newerTargets,
					}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
			timers.BalancerDriftCheckInterval = 1 * time.Hour
			timers.StandbyTTL = 5 * time.Hour
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
				t.Fatalf("Connect TargetTag=node-1: %v", err)
			}
			waitForActiveTag(t, actor, "node-1", 2*time.Second)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("seed CheckBalancerDrift: %v", err)
			}
			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("update CheckBalancerDrift during store failure: %v", err)
			}
			if _, err := st.DB().Exec(`ALTER TABLE geo_cache_bak RENAME TO geo_cache`); err != nil {
				t.Fatalf("restore geo_cache: %v", err)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			waitForActiveTag(t, actor, wantTag, 2*time.Second)
		}

		t.Run("reorders_surviving_targets_and_drops_revoked_node4", func(t *testing.T) {
			runOrderCase(t, []string{"node-3", "node-2"}, "node-3")
		})
		t.Run("clears_cached_ranking_on_empty_response", func(t *testing.T) {
			runOrderCase(t, nil, "node-2")
		})
	})
}

func TestHotStandby_AmbiguousDriftProxyFallbackKeepsFallback(t *testing.T) {
	const twoNodeFallbackNode1PoolConfig = `{
  "remarks": "🇪🇺 Two-Node Proxy Fallback Pool",
  "burstObservatory": {
    "subjectSelector": ["node-"],
    "pingConfig": {"destination": "https://connectivitycheck.gstatic.com/generate_204", "interval": "15s", "sampling": 3, "timeout": "3s"}
  },
  "routing": {
    "balancers": [
      {"tag": "obs-pool", "selector": ["node-"], "fallbackTag": "node-1", "strategy": {"type": "leastPing"}}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000091"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000092"}]}]}}
  ]
}`
	const threeNodeFallbackNode2PoolConfig = `{
  "remarks": "🇪🇺 Three-Node Proxy Fallback Node2 Pool",
  "burstObservatory": {
    "subjectSelector": ["node-"],
    "pingConfig": {"destination": "https://connectivitycheck.gstatic.com/generate_204", "interval": "15s", "sampling": 3, "timeout": "3s"}
  },
  "routing": {
    "balancers": [
      {"tag": "obs-pool", "selector": ["node-"], "fallbackTag": "node-2", "strategy": {"type": "leastPing"}}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000093"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000095"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000094"}]}]}}
  ]
}`
	const threeNodeFallbackNode3PoolConfig = `{
  "remarks": "🇪🇺 Three-Node Proxy Fallback Pool",
  "burstObservatory": {
    "subjectSelector": ["node-"],
    "pingConfig": {"destination": "https://connectivitycheck.gstatic.com/generate_204", "interval": "15s", "sampling": 3, "timeout": "3s"}
  },
  "routing": {
    "balancers": [
      {"tag": "obs-pool", "selector": ["node-"], "fallbackTag": "node-3", "strategy": {"type": "leastPing"}}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000093"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000095"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000094"}]}]}}
  ]
}`

	setupUserPinnedNode1 := func(t *testing.T, poolCfg string, routing orchestrator.RoutingClient) (*orchestrator.Actor, string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, poolCfg)
		poolID := ids[0]

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
			t.Fatalf("Connect TargetTag=node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-1", 2*time.Second)
		return actor, poolID
	}

	t.Run("distinct_proxy_fallback_node1_with_repair_error_keeps_node2_instead_of_exhausting_pool", func(t *testing.T) {
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-2"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupUserPinnedNode1(t, twoNodeFallbackNode1PoolConfig, routing)

		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift repair RPC to fail")
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("distinct_proxy_fallback_node2_with_repair_error_keeps_node3", func(t *testing.T) {
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupUserPinnedNode1(t, threeNodeFallbackNode2PoolConfig, routing)

		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift repair RPC to fail")
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("matching_proxy_fallback_node3_with_repair_error_still_excludes_node3", func(t *testing.T) {
		var failRepair atomic.Bool
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "",
					PrincipleTargets: []string{"node-3"},
				}, nil
			},
			overrideHook: func(_ context.Context, _ string, target string) error {
				if target == "node-1" && failRepair.Load() {
					return errors.New("repair rpc failed")
				}
				return nil
			},
		}
		actor, poolID := setupUserPinnedNode1(t, threeNodeFallbackNode3PoolConfig, routing)

		failRepair.Store(true)
		if err := actor.CheckBalancerDrift(context.Background()); err == nil {
			t.Fatal("expected CheckBalancerDrift repair RPC to fail")
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade node-1: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_DegradedAutoPoolObservationOrder(t *testing.T) {
	const twoNodePoolConfig = `{
  "remarks": "🇪🇺 Two-Node Observatory Pool",
  "burstObservatory": {
    "subjectSelector": ["node-"],
    "pingConfig": {"destination": "https://connectivitycheck.gstatic.com/generate_204", "interval": "15s", "sampling": 3, "timeout": "3s"}
  },
  "routing": {
    "balancers": [
      {"tag": "obs-pool", "selector": ["node-"], "strategy": {"type": "leastPing"}}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000101"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000102"}]}]}}
  ]
}`
	const threeNodePoolConfig = `{
  "remarks": "🇪🇺 Three-Node Observatory Pool",
  "burstObservatory": {
    "subjectSelector": ["node-"],
    "pingConfig": {"destination": "https://connectivitycheck.gstatic.com/generate_204", "interval": "15s", "sampling": 3, "timeout": "3s"}
  },
  "routing": {
    "balancers": [
      {"tag": "obs-pool", "selector": ["node-"], "strategy": {"type": "leastPing"}}
    ]
  },
  "outbounds": [
    {"tag": "node-1", "protocol": "vless", "settings": {"vnext": [{"address": "n1.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000103"}]}]}},
    {"tag": "node-2", "protocol": "vless", "settings": {"vnext": [{"address": "n2.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000104"}]}]}},
    {"tag": "node-3", "protocol": "vless", "settings": {"vnext": [{"address": "n3.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000105"}]}]}}
  ]
}`

	setupAutoPoolWithClock := func(t *testing.T, poolCfg string, routing orchestrator.RoutingClient, backoff time.Duration, clockFn func() time.Time) (*orchestrator.Actor, string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, poolCfg)
		poolID := ids[0]

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = backoff
		timers.BackoffMax = max(backoff, 20*time.Millisecond)
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
		timers.BalancerDriftCheckInterval = 1 * time.Hour
		timers.StandbyTTL = 5 * time.Hour
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		opts := []orchestrator.Option{
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		}
		if clockFn != nil {
			opts = append(opts, orchestrator.WithClock(clockFn))
		}
		actor, err := orchestrator.NewActor(opts...)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "obs-pool", 2*time.Second)
		return actor, poolID
	}
	setupAutoPool := func(t *testing.T, poolCfg string, routing orchestrator.RoutingClient, backoff time.Duration) (*orchestrator.Actor, string) {
		return setupAutoPoolWithClock(t, poolCfg, routing, backoff, nil)
	}

	t.Run("background_poll_then_degraded_query_updates_exclusion_in_two_node_pool", func(t *testing.T) {
		var stage atomic.Int32
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-2"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-1"},
				}, nil
			},
		}
		actor, poolID := setupAutoPool(t, twoNodePoolConfig, routing, 5*time.Millisecond)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}

		// Degrade with pool tag: fresh GetBalancerInfo shows override=node-1 -> must quarantine node-1
		// and clear stale exclusion for node-2 instead of exhausting the two-node pool.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "obs-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade obs-pool: %v", err)
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("degraded_query_then_delayed_background_poll_rejects_stale_exclusion_in_two_node_pool", func(t *testing.T) {
		var stage atomic.Int32
		pollEntered := make(chan struct{})
		releasePoll := make(chan struct{})
		var watchPostClock atomic.Bool
		var postClockCount atomic.Int32
		degradedPostEntered := make(chan struct{})
		var postOnce sync.Once
		var clockMu sync.Mutex
		curNow := time.Unix(1795608000, 0)
		clockFn := func() time.Time {
			if watchPostClock.Load() && postClockCount.Add(1) >= 2 {
				postOnce.Do(func() { close(degradedPostEntered) })
			}
			clockMu.Lock()
			cur := curNow
			clockMu.Unlock()
			return cur
		}

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					close(pollEntered)
					<-releasePoll
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-2"},
					}, nil
				}
				watchPostClock.Store(true)
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-1"},
				}, nil
			},
		}
		actor, poolID := setupAutoPoolWithClock(t, twoNodePoolConfig, routing, 300*time.Millisecond, clockFn)

		pollDone := make(chan error, 1)
		go func() {
			pollDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-pollEntered

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "obs-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			close(releasePoll)
			t.Fatalf("degrade obs-pool: %v", err)
		}
		<-degradedPostEntered
		// Status runs on the actor goroutine strictly after the posted degraded callback finishes.
		st, err := actor.Status(context.Background())
		if err != nil {
			close(releasePoll)
			t.Fatalf("Status before releasePoll: %v", err)
		}
		if st.GetState() != enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			close(releasePoll)
			t.Fatalf("expected StateDegraded before releasing stale poll, got %v", st.GetState())
		}

		close(releasePoll)
		if err := <-pollDone; err != nil {
			t.Fatalf("delayed CheckBalancerDrift: %v", err)
		}
		stAfter, err := actor.Status(context.Background())
		if err != nil {
			t.Fatalf("Status after releasePoll: %v", err)
		}
		if stAfter.GetState() != enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			t.Fatalf("expected StateDegraded when stale poll completed (must not reject only via generation change), got %v", stAfter.GetState())
		}
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("degraded_query_clears_stale_standby_cache_and_exclusion_in_three_node_pool", func(t *testing.T) {
		var stage atomic.Int32
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: nil,
				}, nil
			},
		}
		actor, poolID := setupAutoPool(t, threeNodePoolConfig, routing, 5*time.Millisecond)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "obs-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade obs-pool: %v", err)
		}
		// Must clear stale node-2 exclusion and stale node-3 standby cache -> picks candidates[0] = node-2.
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})

	t.Run("failed_degraded_query_preserves_existing_exclusion", func(t *testing.T) {
		var stage atomic.Int32
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-3"},
					}, nil
				}
				return nil, errors.New("degraded getInfo failed")
			},
		}
		actor, poolID := setupAutoPool(t, threeNodePoolConfig, routing, 5*time.Millisecond)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("CheckBalancerDrift: %v", err)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "obs-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade obs-pool: %v", err)
		}
		// Failed degraded GetBalancerInfo must keep existing exclusion (node-2) and standby (node-3).
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})
}

func TestHotStandby_DegradedPoolTagAppliesFreshRankingAndTTL(t *testing.T) {
	setupLeastLoadPool := func(t *testing.T, routing orchestrator.RoutingClient, clockFn func() time.Time) (*orchestrator.Actor, string) {
		t.Helper()
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastLoadPoolConfig)
		poolID := ids[0]

		timers := orchestrator.DefaultTimers()
		timers.BackoffInitial = 5 * time.Millisecond
		timers.BackoffMax = 20 * time.Millisecond
		timers.MinSwitchInterval = 5 * time.Millisecond
		timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
		timers.BalancerDriftCheckInterval = 10 * time.Second
		timers.StandbyTTL = 30 * time.Second
		timers.Phase2VerifyTimeout = 500 * time.Millisecond

		opts := []orchestrator.Option{
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithRoutingClient(routing),
			orchestrator.WithTimers(timers),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
			})),
		}
		if clockFn != nil {
			opts = append(opts, orchestrator.WithClock(clockFn))
		}
		actor, err := orchestrator.NewActor(opts...)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		t.Cleanup(func() { _ = actor.Close() })

		if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitForActiveTag(t, actor, "load-pool", 2*time.Second)
		return actor, poolID
	}

	t.Run("reorders_existing_standby_on_pool_tag_degradation", func(t *testing.T) {
		var stage atomic.Int32
		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						PrincipleTargets: []string{"node-2", "node-3"},
					}, nil
				}
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-3", "node-2"},
				}, nil
			},
		}
		actor, poolID := setupLeastLoadPool(t, routing, nil)

		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed CheckBalancerDrift: %v", err)
		}

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "load-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			t.Fatalf("degrade load-pool: %v", err)
		}
		waitForActiveTag(t, actor, "node-3", 2*time.Second)
	})

	t.Run("applies_fresh_ranking_when_prior_cache_empty_or_expired", func(t *testing.T) {
		runCase := func(t *testing.T, seedExpired bool) {
			t.Helper()
			var clockMu sync.Mutex
			curNow := time.Unix(1795608000, 0)
			clockFn := func() time.Time {
				clockMu.Lock()
				cur := curNow
				clockMu.Unlock()
				return cur
			}
			advanceClock := func(d time.Duration) {
				clockMu.Lock()
				curNow = curNow.Add(d)
				clockMu.Unlock()
			}

			var stage atomic.Int32
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if seedExpired && stage.Add(1) == 1 {
						return &orchestrator.BalancerInfo{
							Tag:              balancerTag,
							PrincipleTargets: []string{"node-2", "node-3"},
						}, nil
					}
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-3", "node-2"},
					}, nil
				},
			}
			actor, poolID := setupLeastLoadPool(t, routing, clockFn)

			if seedExpired {
				if err := actor.CheckBalancerDrift(context.Background()); err != nil {
					t.Fatalf("seed CheckBalancerDrift: %v", err)
				}
				advanceClock(31 * time.Second)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "load-pool",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade load-pool: %v", err)
			}
			waitForActiveTag(t, actor, "node-3", 2*time.Second)
		}

		t.Run("empty_prior_cache", func(t *testing.T) {
			runCase(t, false)
		})
		t.Run("expired_prior_cache", func(t *testing.T) {
			runCase(t, true)
		})
	})

	t.Run("rejects_degraded_ranking_aged_past_TTL_before_actor_apply", func(t *testing.T) {
		var clockMu sync.Mutex
		curNow := time.Unix(1795608000, 0)
		var watchFetchClock atomic.Bool
		fetchRecorded := make(chan struct{})
		releaseAfterAdvance := make(chan struct{})
		var fetchOnce sync.Once

		clockFn := func() time.Time {
			clockMu.Lock()
			cur := curNow
			clockMu.Unlock()
			if watchFetchClock.CompareAndSwap(true, false) {
				fetchOnce.Do(func() { close(fetchRecorded) })
				<-releaseAfterAdvance
				return cur
			}
			return cur
		}
		advanceClock := func(d time.Duration) {
			clockMu.Lock()
			curNow = curNow.Add(d)
			clockMu.Unlock()
		}

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				watchFetchClock.Store(true)
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: []string{"node-4", "node-3"},
				}, nil
			},
		}
		actor, poolID := setupLeastLoadPool(t, routing, clockFn)

		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "load-pool",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			close(releaseAfterAdvance)
			t.Fatalf("degrade load-pool: %v", err)
		}

		<-fetchRecorded
		advanceClock(31 * time.Second)
		close(releaseAfterAdvance)

		// Aged-out degraded ranking [node-4, node-3] must be rejected -> falls back to candidates[0] = node-2.
		waitForActiveTag(t, actor, "node-2", 2*time.Second)
	})
}

func TestHotStandby_DelayedStandbyRevocationAndRefreshInDegraded(t *testing.T) {
	runCase := func(t *testing.T, delayedTargets []string, wantTag string) {
		t.Helper()
		var stage atomic.Int32
		pollEntered := make(chan struct{})
		releasePoll := make(chan struct{})

		routing := &fakeRoutingClient{
			getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
				if stage.Add(1) == 1 {
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: []string{"node-4"},
					}, nil
				}
				close(pollEntered)
				<-releasePoll
				return &orchestrator.BalancerInfo{
					Tag:              balancerTag,
					OverrideTarget:   "node-1",
					PrincipleTargets: delayedTargets,
				}, nil
			},
		}
		actor, poolID := setupPinnedNode1PoolActor(t, testObservatoryLeastPingPoolConfig, routing, nil, 300*time.Millisecond)

		// 1. Seed standby node-4 while cleanly pinned on node-1 in ConnectedVerified.
		if err := actor.CheckBalancerDrift(context.Background()); err != nil {
			t.Fatalf("seed CheckBalancerDrift: %v", err)
		}

		// 2. Start poll #2 in ConnectedVerified and pause it before SignalDegraded arrives.
		pollDone := make(chan error, 1)
		go func() {
			pollDone <- actor.CheckBalancerDrift(context.Background())
		}()
		<-pollEntered

		// 3. Degrade node-1 -> StateDegraded with 300ms failover timer.
		if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
			Kind:        watchdog.SignalDegraded,
			EntryID:     poolID,
			OutboundTag: "node-1",
			ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
		}); err != nil {
			close(releasePoll)
			t.Fatalf("degrade node-1: %v", err)
		}
		st, err := actor.Status(context.Background())
		if err != nil {
			close(releasePoll)
			t.Fatalf("Status before releasePoll: %v", err)
		}
		if st.GetState() != enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			close(releasePoll)
			t.Fatalf("expected StateDegraded before releasing poll, got %v", st.GetState())
		}

		// 4. Release poll #2 while still in StateDegraded before failover tick.
		close(releasePoll)
		if err := <-pollDone; err != nil {
			t.Fatalf("delayed CheckBalancerDrift: %v", err)
		}
		stAfter, err := actor.Status(context.Background())
		if err != nil {
			t.Fatalf("Status after releasePoll: %v", err)
		}
		if stAfter.GetState() != enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
			t.Fatalf("expected StateDegraded after delayed poll completed, got %v", stAfter.GetState())
		}

		waitForActiveTag(t, actor, wantTag, 2*time.Second)
	}

	t.Run("revokes_cached_standby_on_delayed_empty_response_in_degraded", func(t *testing.T) {
		runCase(t, nil, "node-2")
	})
	t.Run("refreshes_cached_standby_on_delayed_nonempty_response_in_degraded", func(t *testing.T) {
		runCase(t, []string{"node-3"}, "node-3")
	})
}

func TestHotStandby_FirstStoreReadErrorRevokesStaleStandby(t *testing.T) {
	cases := []struct {
		name        string
		poolCfg     string
		seedTargets []string
		nextTargets []string
		wantTag     string
	}{
		{
			name:        "empty_response_revokes_cached_node4",
			poolCfg:     testObservatoryLeastPingPoolConfig,
			seedTargets: []string{"node-4"},
			nextTargets: nil,
			wantTag:     "node-2",
		},
		{
			name:        "disjoint_response_revokes_cached_node4",
			poolCfg:     testObservatoryLeastPingPoolConfig,
			seedTargets: []string{"node-4"},
			nextTargets: []string{"node-3"},
			wantTag:     "node-2",
		},
		{
			name:        "partial_overlap_revokes_node4_and_preserves_surviving_node2",
			poolCfg:     testNode3BeforeNode2PoolConfig,
			seedTargets: []string{"node-4", "node-2"},
			nextTargets: []string{"node-3", "node-2"},
			wantTag:     "node-2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, tc.poolCfg)
			poolID := ids[0]

			var stage atomic.Int32
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					targets := tc.seedTargets
					if stage.Add(1) >= 2 {
						targets = tc.nextTargets
					}
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-1",
						PrincipleTargets: targets,
					}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
			timers.BalancerDriftCheckInterval = 1 * time.Hour
			timers.StandbyTTL = 5 * time.Hour
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID, TargetTag: "node-1"}); err != nil {
				t.Fatalf("Connect TargetTag=node-1: %v", err)
			}
			waitForActiveTag(t, actor, "node-1", 2*time.Second)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("seed CheckBalancerDrift: %v", err)
			}

			// Break SQLite BEFORE CheckBalancerDrift so the first GetServer fails and wantStandby=false.
			if _, err := st.DB().Exec(`ALTER TABLE geo_cache RENAME TO geo_cache_bak`); err != nil {
				t.Fatalf("rename geo_cache: %v", err)
			}
			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("CheckBalancerDrift during store failure: %v", err)
			}
			if _, err := st.DB().Exec(`ALTER TABLE geo_cache_bak RENAME TO geo_cache`); err != nil {
				t.Fatalf("restore geo_cache: %v", err)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			waitForActiveTag(t, actor, tc.wantTag, 2*time.Second)
		})
	}
}

func TestHotStandby_DegradedPinnedPollRefreshesStandbyWithoutRepin(t *testing.T) {
	cases := []struct {
		name           string
		overrideTarget string
		targets        []string
		wantTag        string
	}{
		{
			name:           "matching_override_with_quarantined_pinned_refreshes_node4_without_repin",
			overrideTarget: "node-2",
			targets:        []string{"node-4"},
			wantTag:        "node-4",
		},
		{
			name:           "actual_override_drift_in_degraded_excludes_target_without_repin",
			overrideTarget: "node-3",
			targets:        []string{"node-3"},
			wantTag:        "node-4",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, testObservatoryLeastPingPoolConfig)
			poolID := ids[0]

			var degradedArmed atomic.Bool
			var postSignalPolls atomic.Int32
			var repinInDegraded atomic.Int32
			postSignalPollDone := make(chan struct{})
			var pollDoneOnce sync.Once

			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if degradedArmed.Load() {
						postSignalPolls.Add(1)
						defer pollDoneOnce.Do(func() { close(postSignalPollDone) })
						return &orchestrator.BalancerInfo{
							Tag:              balancerTag,
							OverrideTarget:   tc.overrideTarget,
							PrincipleTargets: tc.targets,
						}, nil
					}
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   "node-2",
						PrincipleTargets: []string{"node-3"},
					}, nil
				},
				overrideHook: func(_ context.Context, _ string, target string) error {
					if degradedArmed.Load() && target == "node-2" {
						repinInDegraded.Add(1)
					}
					return nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 240 * time.Millisecond
			timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
			timers.BalancerDriftCheckInterval = 35 * time.Millisecond
			timers.StandbyTTL = 5 * time.Hour
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: poolID}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			waitForActiveTag(t, actor, "obs-pool", 2*time.Second)

			// Switch node-1 -> node-2 (pinned node-2, FlapGuard records switch timestamp).
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			waitForActiveTag(t, actor, "node-2", 2*time.Second)

			// Degrade node-2 immediately while ~240ms of MinSwitchInterval remains, then arm
			// observation so the 35ms driftTimer starts its poll strictly inside StateDegraded.
			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-2",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-2: %v", err)
			}
			degradedArmed.Store(true)

			select {
			case <-postSignalPollDone:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for post-signal drift poll in StateDegraded")
			}

			stMid, err := actor.Status(context.Background())
			if err != nil {
				t.Fatalf("Status after post-signal poll: %v", err)
			}
			if stMid.GetState() != enginev1.ConnectionState_CONNECTION_STATE_DEGRADED {
				t.Fatalf("expected StateDegraded when post-signal poll finished, got %v", stMid.GetState())
			}

			waitForActiveTag(t, actor, tc.wantTag, 2*time.Second)
			if got := postSignalPolls.Load(); got == 0 {
				t.Fatal("expected at least one poll started after SignalDegraded")
			}
			if got := repinInDegraded.Load(); got != 0 {
				t.Fatalf("expected zero OverrideBalancerTarget re-pins of quarantined node-2 in StateDegraded, got %d", got)
			}
		})
	}
}

func TestHotStandby_CancelDuringSecondGetServerRevokesStaleStandby(t *testing.T) {
	cases := []struct {
		name           string
		poolCfg        string
		targetTag      string
		seedOverride   string
		seedTargets    []string
		secondOverride string
		secondTargets  []string
		wantTag        string
	}{
		{
			name:           "pinned_empty_response_revokes_node4_on_cancel",
			poolCfg:        testObservatoryLeastPingPoolConfig,
			targetTag:      "node-1",
			seedOverride:   "node-1",
			seedTargets:    []string{"node-4"},
			secondOverride: "node-1",
			secondTargets:  nil,
			wantTag:        "node-2",
		},
		{
			name:           "pinned_disjoint_response_revokes_node4_without_publishing_node3_on_cancel",
			poolCfg:        testObservatoryLeastPingPoolConfig,
			targetTag:      "node-1",
			seedOverride:   "node-1",
			seedTargets:    []string{"node-4"},
			secondOverride: "node-1",
			secondTargets:  []string{"node-3"},
			wantTag:        "node-2",
		},
		{
			name:           "pinned_partial_overlap_revokes_node4_and_keeps_node2_on_cancel",
			poolCfg:        testNode3BeforeNode2PoolConfig,
			targetTag:      "node-1",
			seedOverride:   "node-1",
			seedTargets:    []string{"node-4", "node-2"},
			secondOverride: "node-1",
			secondTargets:  []string{"node-3", "node-2"},
			wantTag:        "node-2",
		},
		{
			name:           "auto_pool_empty_response_revokes_node4_when_clearing_unexpected_override_on_cancel",
			poolCfg:        testObservatoryLeastPingPoolConfig,
			targetTag:      "",
			seedOverride:   "node-3",
			seedTargets:    []string{"node-4"},
			secondOverride: "",
			secondTargets:  nil,
			wantTag:        "node-2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedSubscriptionBodies(t, ss, fake, tc.poolCfg)
			poolID := ids[0]

			opCtx, cancelOp := context.WithCancel(context.Background())
			defer cancelOp()

			var armCancel atomic.Bool
			var inSecondObs atomic.Bool
			var postInfoNowCalls atomic.Int32
			curNow := time.Unix(1795608000, 0)
			clockFn := func() time.Time {
				// Call 1: standbyFetchedAt; Call 2: pre-GetServer TTL check; Call 3: post-GetServer TTL check.
				if inSecondObs.Load() && postInfoNowCalls.Add(1) == 3 {
					inSecondObs.Store(false)
					cancelOp()
				}
				return curNow
			}

			var stage atomic.Int32
			routing := &fakeRoutingClient{
				getInfoHook: func(_ context.Context, balancerTag string) (*orchestrator.BalancerInfo, error) {
					if stage.Add(1) == 1 {
						return &orchestrator.BalancerInfo{
							Tag:              balancerTag,
							OverrideTarget:   tc.seedOverride,
							PrincipleTargets: tc.seedTargets,
						}, nil
					}
					if armCancel.CompareAndSwap(true, false) {
						inSecondObs.Store(true)
					}
					return &orchestrator.BalancerInfo{
						Tag:              balancerTag,
						OverrideTarget:   tc.secondOverride,
						PrincipleTargets: tc.secondTargets,
					}, nil
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.MinSwitchInterval = 5 * time.Millisecond
			timers.QuarantineBackoff = []time.Duration{5 * time.Minute}
			timers.BalancerDriftCheckInterval = 1 * time.Hour
			timers.StandbyTTL = 5 * time.Hour
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithRoutingClient(routing),
				orchestrator.WithTimers(timers),
				orchestrator.WithClock(clockFn),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				EntryId:   poolID,
				TargetTag: tc.targetTag,
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			initialTag := "obs-pool"
			if tc.targetTag != "" {
				initialTag = tc.targetTag
			}
			waitForActiveTag(t, actor, initialTag, 2*time.Second)

			if err := actor.CheckBalancerDrift(context.Background()); err != nil {
				t.Fatalf("seed CheckBalancerDrift: %v", err)
			}

			armCancel.Store(true)
			if err := actor.CheckBalancerDrift(opCtx); !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled from CheckBalancerDrift when cancelled during second GetServer, got %v", err)
			}

			if err := actor.HandleWatchdogSignal(context.Background(), watchdog.Signal{
				Kind:        watchdog.SignalDegraded,
				EntryID:     poolID,
				OutboundTag: "node-1",
				ReasonCode:  enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
			}); err != nil {
				t.Fatalf("degrade node-1: %v", err)
			}
			waitForActiveTag(t, actor, tc.wantTag, 2*time.Second)
		})
	}
}
