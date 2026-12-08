//go:build windows

package diag

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

type fakeZapretHooks struct{}

func (fakeZapretHooks) StartForMode(context.Context, enginev1.ConnectionMode, *patcher.PatchResult) error {
	return nil
}

func (fakeZapretHooks) Stop(context.Context) error { return nil }

func (fakeZapretHooks) Status(context.Context) *enginev1.ZapretStatus {
	return &enginev1.ZapretStatus{Installed: true}
}

func setupLeakTestActor(t *testing.T) (*orchestrator.Actor, string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "gungnir.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	ss, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}
	vault, err := store.NewVault(st)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	fake := libxray.NewFakeAdapter()
	parser := subscription.NewParser(fake)
	parsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID:        "sub-diag-leak",
		StatusCode:            200,
		Headers:               http.Header{"Profile-Title": {"LeakDiagSub"}},
		Body:                  []byte(`[{"remarks":"DE-1","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"11111111-1111-4111-8111-111111111111"}]}]}}]}]`),
		FallbackServerNowUnix: 1795608000,
	})
	if err != nil {
		t.Fatalf("parser.Parse: %v", err)
	}
	if err := ss.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-diag-leak",
		Title:        "LeakDiagSub",
		URLSecretRef: "sub:sub-diag-leak",
		XHWID:        "WIN-11223344-5566=7788-ABCDEF12",
	}, parsed); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(orchestrator.NewInProcRunner(fake)),
		orchestrator.WithZapretHooks(fakeZapretHooks{}),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(context.Context, orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10, ExitIP: "198.51.100.99", CountryCode: "DE"}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	t.Cleanup(func() { _ = actor.Close() })

	return actor, parsed.Entries[0].EntryID
}

func waitActorState(t *testing.T, actor *orchestrator.Actor, want enginev1.ConnectionState) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st, err := actor.Status(context.Background())
		if err == nil && st.GetState() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	st, _ := actor.Status(context.Background())
	t.Fatalf("timed out waiting for state %v, got %+v", want, st)
}

func TestDefaultCheckLeaksHonestStatuses(t *testing.T) {
	ctx := context.Background()

	t.Run("block_passed_when_probe_blocked", func(t *testing.T) {
		actor, entryID := setupLeakTestActor(t)
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitActorState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED)

		runner := NewRunner(RunnerConfig{
			Actor: actor,
			IPv6LeakProber: IPv6LeakProberFunc(func(context.Context) (IPv6LeakProbeResult, error) {
				return IPv6LeakProbeResult{IPv6Reachable: false}, nil
			}),
		})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_PASSED {
			t.Fatalf("expected PASSED when IPv6 blocked, got %+v", outcome)
		}
	})

	t.Run("block_fails_when_ipv6_reachable", func(t *testing.T) {
		actor, entryID := setupLeakTestActor(t)
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitActorState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED)

		runner := NewRunner(RunnerConfig{
			Actor: actor,
			IPv6LeakProber: IPv6LeakProberFunc(func(context.Context) (IPv6LeakProbeResult, error) {
				return IPv6LeakProbeResult{
					IPv6Reachable: true,
					Detail:        "tcp6 dial succeeded",
				}, nil
			}),
		})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_FAILED {
			t.Fatalf("expected FAILED when IPv6 reachable, got %+v", outcome)
		}
		if !strings.Contains(outcome.Detail, "IPv6 leak detected") {
			t.Fatalf("expected leak diagnostic detail, got %q", outcome.Detail)
		}
	})

	t.Run("block_warns_when_only_aaaa_resolves", func(t *testing.T) {
		actor, entryID := setupLeakTestActor(t)
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitActorState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED)

		runner := NewRunner(RunnerConfig{
			Actor: actor,
			IPv6LeakProber: IPv6LeakProberFunc(func(context.Context) (IPv6LeakProbeResult, error) {
				return IPv6LeakProbeResult{
					IPv6Reachable: false,
					ResolvedAAAA:  []string{"2001:db8::1"},
				}, nil
			}),
		})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_WARNING {
			t.Fatalf("expected WARNING when AAAA resolves under BLOCK, got %+v", outcome)
		}
	})

	t.Run("block_warns_when_vpn_idle", func(t *testing.T) {
		actor, _ := setupLeakTestActor(t)
		runner := NewRunner(RunnerConfig{Actor: actor})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_WARNING {
			t.Fatalf("expected WARNING when VPN tunnel is not active, got %+v", outcome)
		}
	})

	t.Run("direct_warns", func(t *testing.T) {
		actor, entryID := setupLeakTestActor(t)
		s := orchestrator.DefaultSettings()
		s.Ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_DIRECT
		if _, _, err := actor.SetSettings(ctx, s); err != nil {
			t.Fatalf("SetSettings(DIRECT): %v", err)
		}
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{EntryId: entryID}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		waitActorState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED)

		runner := NewRunner(RunnerConfig{Actor: actor})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_WARNING {
			t.Fatalf("expected WARNING for IPV6_POLICY_DIRECT, got %+v", outcome)
		}
		if !strings.Contains(outcome.Detail, "DIRECT") {
			t.Fatalf("expected DIRECT in detail, got %q", outcome.Detail)
		}
	})

	t.Run("zapret_mode_warns", func(t *testing.T) {
		actor, _ := setupLeakTestActor(t)
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
			Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
		}); err != nil {
			t.Fatalf("Connect(ZAPRET): %v", err)
		}
		waitActorState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED)

		runner := NewRunner(RunnerConfig{Actor: actor})
		defer runner.Close()

		outcome := runner.defaultCheckLeaks(ctx)
		if outcome.Status != enginev1.StepStatus_STEP_STATUS_WARNING {
			t.Fatalf("expected WARNING for CONNECTION_MODE_ZAPRET, got %+v", outcome)
		}
		if !strings.Contains(outcome.Detail, "Zapret") {
			t.Fatalf("expected Zapret explanation in detail, got %q", outcome.Detail)
		}
	})
}
