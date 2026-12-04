package orchestrator_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func seedCustomPriorityServers(t *testing.T, ss *store.SubscriptionStore, adapter libxray.Adapter) []string {
	t.Helper()
	// Seed 5 entries in order:
	// 0: non-fav WI-FI, unpinged (-1)
	// 1: non-fav, pingable (30ms)
	// 2: favorite, unpinged (-1)
	// 3: favorite, pingable (120ms)
	// 4: non-fav other, unpinged (-1)
	bodies := []string{
		`{"remarks":"🇩🇪 Unpinged-Wifi-0 | WI-FI","outbounds":[{"tag":"proxy-0","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.10","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
		`{"remarks":"🇫🇮 Pingable-Fast-1 | LTE","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.11","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
		`{"remarks":"🇳🇱 Fav-Unpinged-2 | LTE","outbounds":[{"tag":"proxy-2","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.12","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
		`{"remarks":"🇪🇪 Fav-Pingable-3 | WI-FI","outbounds":[{"tag":"proxy-3","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.13","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
		`{"remarks":"🇨🇦 Unpinged-Other-4 | LTE","outbounds":[{"tag":"proxy-4","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.14","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
	}
	ids := seedSubscriptionBodies(t, ss, adapter, bodies...)
	ctx := context.Background()
	if err := ss.SetFavorite(ctx, ids[2], true); err != nil {
		t.Fatalf("SetFavorite(2): %v", err)
	}
	if err := ss.SetFavorite(ctx, ids[3], true); err != nil {
		t.Fatalf("SetFavorite(3): %v", err)
	}
	return ids
}

func TestFailoverPriority_FavoritesThenPingableThenUnpingable(t *testing.T) {
	cases := []struct {
		name           string
		passEntryIndex int // -1 means all fail
		wantOrder      []int
		wantFinalState enginev1.ConnectionState
		wantFinalIndex int
	}{
		{
			name:           "all_fail_checks_fav_pingable_then_fav_unpinged_then_pingable_then_unpingable",
			passEntryIndex: -1,
			wantOrder:      []int{0, 3, 2, 1, 4},
			wantFinalState: enginev1.ConnectionState_CONNECTION_STATE_FAULT,
			wantFinalIndex: -1,
		},
		{
			name:           "stays_on_working_favorite_without_checking_remaining",
			passEntryIndex: 2,
			wantOrder:      []int{0, 3, 2},
			wantFinalState: enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
			wantFinalIndex: 2,
		},
		{
			name:           "falls_back_to_pingable_if_favorites_fail",
			passEntryIndex: 1,
			wantOrder:      []int{0, 3, 2, 1},
			wantFinalState: enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
			wantFinalIndex: 1,
		},
		{
			name:           "falls_back_to_unpingable_if_favorites_and_pingable_fail",
			passEntryIndex: 4,
			wantOrder:      []int{0, 3, 2, 1, 4},
			wantFinalState: enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
			wantFinalIndex: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			ids := seedCustomPriorityServers(t, ss, fake)
			ctx := context.Background()

			// Set cached latencies: 0=-1, 1=30ms, 2=-1, 3=120ms, 4=-1.
			latencies := []int{0: -1, 1: 30, 2: -1, 3: 120, 4: -1}
			for idx, lat := range latencies {
				if _, err := st.DB().Exec(`UPDATE servers SET latency_ms = ? WHERE entry_id = ?`, lat, ids[idx]); err != nil {
					t.Fatalf("seed latency %d: %v", idx, err)
				}
			}

			var mu sync.Mutex
			var tried []string
			timers := orchestrator.DefaultTimers()
			timers.BackoffInitial = 5 * time.Millisecond
			timers.BackoffMax = 15 * time.Millisecond
			timers.MinSwitchInterval = 1 * time.Millisecond
			timers.Phase2VerifyTimeout = time.Second

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault),
				orchestrator.WithLibXray(fake),
				orchestrator.WithTimers(timers),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, params orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					mu.Lock()
					tried = append(tried, params.EntryID)
					mu.Unlock()
					if tc.passEntryIndex >= 0 && params.EntryID == ids[tc.passEntryIndex] {
						return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 25}
					}
					return orchestrator.Phase2Outcome{
						Passed:     false,
						ReasonCode: enginev1.ReasonCode_REASON_CODE_DEAD_PIPE,
						Detail:     "simulated phase 2 failure",
					}
				})),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			// Connect explicitly starting on ids[0] (non-fav WI-FI), which fails Phase 2 and triggers failover.
			if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
				Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				EntryId: ids[0],
			}); err != nil {
				t.Fatalf("Connect: %v", err)
			}

			status := waitForState(t, actor, tc.wantFinalState, 4*time.Second)
			if tc.wantFinalIndex >= 0 && status.GetActiveEntryId() != ids[tc.wantFinalIndex] {
				t.Fatalf("expected active entry %s (idx %d), got %s", ids[tc.wantFinalIndex], tc.wantFinalIndex, status.GetActiveEntryId())
			}

			mu.Lock()
			gotTried := append([]string(nil), tried...)
			mu.Unlock()

			wantIDs := make([]string, len(tc.wantOrder))
			for i, idx := range tc.wantOrder {
				wantIDs[i] = ids[idx]
			}
			if fmt.Sprint(gotTried) != fmt.Sprint(wantIDs) {
				t.Fatalf("failover order mismatch: got %v, want %v", gotTried, wantIDs)
			}
		})
	}
}

func TestProbingPrefersWorkingFavoriteOverFasterNonFavoriteAndTriesUnpingedFallback(t *testing.T) {
	t.Run("prefers_pingable_favorite_over_faster_non_favorite", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()

		bodies := []string{
			`{"remarks":"🇩🇪 Fast-NonFav","outbounds":[{"tag":"proxy-fast","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.30","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
			`{"remarks":"🇫🇮 Fav-Slower","outbounds":[{"tag":"proxy-fav","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.31","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
		}
		parser := subscription.NewParser(fake)
		parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
			SubscriptionID:        "sub-probe-fav",
			StatusCode:            200,
			Headers:               http.Header{"Profile-Title": {"TestFavProbe"}},
			Body:                  []byte("[" + bodies[0] + "," + bodies[1] + "]"),
			FallbackServerNowUnix: 1795608000,
		})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if err := ss.SaveSubscription(context.Background(), store.StoredSubscription{
			ID:           "sub-probe-fav",
			URLSecretRef: "sub:sub-probe-fav",
			XHWID:        "WIN-11223344-5566=7788-ABCDEF12",
		}, parsed); err != nil {
			t.Fatalf("SaveSubscription: %v", err)
		}
		nonFavID := parsed.Entries[0].EntryID
		favID := parsed.Entries[1].EntryID
		if err := ss.SetFavorite(context.Background(), favID, true); err != nil {
			t.Fatalf("SetFavorite: %v", err)
		}

		// PingBatch returns 95ms for fav (index 0 after sort) and 20ms for non-fav (index 1).
		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			if len(req.Configs) != 2 {
				t.Fatalf("expected 2 probe configs, got %d", len(req.Configs))
			}
			return []libxray.PingResult{
				{Success: true, DelayMs: 95, Code: 204},
				{Success: true, DelayMs: 20, Code: 204},
			}, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 40}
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

		status := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
		if status.GetActiveEntryId() != favID {
			t.Fatalf("expected Probing to stay on favorite %s over non-favorite %s, got %s", favID, nonFavID, status.GetActiveEntryId())
		}
	})

	t.Run("still_connects_even_when_all_servers_fail_ping", func(t *testing.T) {
		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		entryA, _ := seedTwoServers(t, ss, fake)

		fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
			out := make([]libxray.PingResult, len(req.Configs))
			for i := range req.Configs {
				out[i] = libxray.PingResult{Success: false, DelayMs: -1, Code: 10000, Error: "ping blocked"}
			}
			return out, nil
		}

		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 55}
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

		status := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
		if status.GetActiveEntryId() != entryA {
			t.Fatalf("expected fallback connect to %s when all pings fail, got %s", entryA, status.GetActiveEntryId())
		}
	})
}
