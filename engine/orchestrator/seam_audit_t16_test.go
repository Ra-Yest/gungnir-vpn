package orchestrator_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestActorSubscriptionRecoveryFromAttentionClearsStateAndAllowsConnect(t *testing.T) {
	ctx := context.Background()

	t.Run("AddSubscription_404_HWID_LIMIT_then_AddSubscription_200_clears_Attention_and_Connect_succeeds", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
			if r.URL.Path == "/hwid-404" {
				w.Header().Set("x-hwid-active", "true")
				w.Header().Set("x-hwid-limit", "3")
				w.Header().Set("x-hwid-max-devices-reached", "true")
				w.Header().Set("Profile-Web-Page-Url", "https://panel.example.invalid/cabinet")
				w.Header().Set("Support-Url", "https://t.me/support_example")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Max devices reached"}`))
				return
			}
			w.Header().Set("Profile-Title", "Working Sub")
			_, _ = w.Write([]byte("[" + testVlessConfigA + "]"))
		}))
		defer srv.Close()

		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		runner := orchestrator.NewInProcRunner(fake)
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithCoreRunner(runner),
			orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
				return orchestrator.Phase2Outcome{Passed: true, ExitIP: "198.51.100.77", CountryCode: "DE", LatencyMs: 25}
			})),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		// 1. AddSubscription with 404 HWID_LIMIT -> StateAttention.
		resp1, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{
			Url: srv.URL + "/hwid-404",
		})
		if err != nil {
			t.Fatalf("AddSubscription 404: %v", err)
		}
		if resp1.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
			t.Fatalf("expected HWID_LIMIT, got %v", resp1.GetReasonCode())
		}
		if st1, err := actor.Status(ctx); err != nil || st1.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
			t.Fatalf("expected StateAttention, got state=%v err=%v", st1.GetState(), err)
		}

		// Connect must be rejected while in Attention.
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN}); !errors.Is(err, orchestrator.ErrForbiddenTransition) {
			t.Fatalf("expected ErrForbiddenTransition from Attention, got %v", err)
		}

		// 2. AddSubscription with valid 200 -> recovers Attention -> Idle.
		resp2, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{
			Url: srv.URL + "/valid-200",
		})
		if err != nil {
			t.Fatalf("AddSubscription 200: %v", err)
		}
		if resp2.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			t.Fatalf("expected REASON_CODE_UNSPECIFIED, got %v", resp2.GetReasonCode())
		}
		st2, err := actor.Status(ctx)
		if err != nil {
			t.Fatalf("Status after 200: %v", err)
		}
		if st2.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("expected StateIdle after valid 200 import, got %v (reason=%v)", st2.GetState(), st2.GetReasonCode())
		}

		// 3. Connect succeeds immediately without manual ResetError.
		if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN}); err != nil {
			t.Fatalf("Connect after recovery: %v", err)
		}
		waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
	})

	t.Run("RefreshSubscription_recovers_from_Attention_on_valid_200_and_preserves_Attention_on_expired_200", func(t *testing.T) {
		var mode atomic.Int32 // 0 = 404 HWID_LIMIT, 1 = 200 expired, 2 = 200 working
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
			switch mode.Load() {
			case 0:
				w.Header().Set("x-hwid-active", "true")
				w.Header().Set("x-hwid-limit", "2")
				w.Header().Set("x-hwid-max-devices-reached", "true")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"limit"}`))
			case 1:
				// HTTP 200, but expired subscription (expire < Date).
				w.Header().Set("Subscription-Userinfo", "upload=0; download=0; total=1048576; expire=1700000000")
				_, _ = w.Write([]byte("[" + testVlessConfigA + "]"))
			default:
				w.Header().Set("Subscription-Userinfo", "upload=0; download=0; total=1048576; expire=1900000000")
				_, _ = w.Write([]byte("[" + testVlessConfigA + "]"))
			}
		}))
		defer srv.Close()

		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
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

		addResp, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{Url: srv.URL + "/sub"})
		if err != nil {
			t.Fatalf("AddSubscription: %v", err)
		}
		subID := addResp.GetSubscription().GetId()

		// 200 expired must NOT clear StateAttention.
		mode.Store(1)
		if _, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{SubscriptionId: subID, Force: true}); err != nil {
			t.Fatalf("RefreshSubscription expired: %v", err)
		}
		if cur, err := actor.Status(ctx); err != nil || cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
			t.Fatalf("expected StateAttention preserved on expired 200, got %v (err=%v)", cur.GetState(), err)
		}

		// 200 working MUST clear StateAttention -> StateIdle.
		mode.Store(2)
		if _, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{SubscriptionId: subID, Force: true}); err != nil {
			t.Fatalf("RefreshSubscription working: %v", err)
		}
		if cur, err := actor.Status(ctx); err != nil || cur.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
			t.Fatalf("expected StateIdle after working 200 refresh, got %v (err=%v)", cur.GetState(), err)
		}
	})
}
