package orchestrator_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestFailoverStopsInFaultAfterSinglePassWithoutInfiniteLoop(t *testing.T) {
	cases := []struct {
		name        string
		serverCount int
		wantMaxTry  int
	}{
		{name: "small_subscription_4_servers_tries_all_once", serverCount: 4, wantMaxTry: 4},
		{name: "large_subscription_12_servers_capped_at_8", serverCount: 12, wantMaxTry: 8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()

			var configs []string
			for i := 0; i < tc.serverCount; i++ {
				configs = append(configs, fmt.Sprintf(
					`{"remarks":"DE-%d","outbounds":[{"tag":"proxy-%d","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.%d","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
					i+1, i+1, i+10,
				))
			}
			_ = seedSubscriptionBodies(t, ss, fake, configs...)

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

			var triedEntries []string
			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 20 * time.Millisecond
			timers.BalancerDriftCheckInterval = 10 * time.Millisecond
			timers.Phase2VerifyTimeout = 500 * time.Millisecond

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithTimers(timers),
				orchestrator.WithClock(clockFn),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					mu.Lock()
					triedEntries = append(triedEntries, params.EntryID)
					mu.Unlock()
					// Simulate clock passing > 2m quarantine during a long pass to confirm
					// ClearExpired does NOT restart the loop mid-pass.
					advanceClock(40 * time.Second)
					return orchestrator.Phase2Outcome{
						Passed:     false,
						ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
						Detail:     "simulated phase 2 timeout",
					}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
				Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}

			faultStatus := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 5*time.Second)
			if faultStatus.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT {
				t.Fatalf("expected Fault reason NODE_TIMEOUT, got %v", faultStatus.GetReasonCode())
			}

			mu.Lock()
			tried := append([]string(nil), triedEntries...)
			mu.Unlock()

			if len(tried) != tc.wantMaxTry {
				t.Fatalf("expected %d distinct attempts before Fault, got %d (%v)", tc.wantMaxTry, len(tried), tried)
			}
			seen := make(map[string]bool, len(tried))
			for _, id := range tried {
				if seen[id] {
					t.Fatalf("server %s tried more than once in single failover pass: %v", id, tried)
				}
				seen[id] = true
			}

			// Advance past 2m quarantine and wait to verify no background retries occur once in Fault.
			advanceClock(5 * time.Minute)
			time.Sleep(100 * time.Millisecond)

			mu.Lock()
			afterCount := len(triedEntries)
			mu.Unlock()
			if afterCount != tc.wantMaxTry {
				t.Fatalf("expected zero retries after entering Fault, count changed %d -> %d", tc.wantMaxTry, afterCount)
			}
			if fake.GetXrayState() != libxray.StateStopped {
				t.Fatalf("expected Xray stopped in Fault, got %v", fake.GetXrayState())
			}
		})
	}
}
