package orchestrator_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestStubFallbackUserAgentRecoversSubscription(t *testing.T) {
	ctx := context.Background()
	stubBody := base64.StdEncoding.EncodeToString([]byte(
		"vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#Скачайте рекомендуемое приложение NightVPN\n",
	))

	var mu sync.Mutex
	var seenUAs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		mu.Lock()
		seenUAs = append(seenUAs, ua)
		mu.Unlock()

		w.Header().Set("Date", "Fri, 04 Dec 2026 19:00:00 GMT")
		w.Header().Set("Profile-Title", "NightVPN")
		if ua == "Happ/3.0" {
			w.Header().Set("X-Hwid-Active", "true")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("[" + testVlessConfigA + "]"))
			return
		}
		_, _ = w.Write([]byte(stubBody))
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

	resp, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{Url: srv.URL + "/sub"})
	if err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if resp.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_UNSPECIFIED", resp.GetReasonCode())
	}
	if len(resp.GetServers()) != 1 {
		t.Fatalf("expected 1 real server after Happ/3.0 fallback, got %d", len(resp.GetServers()))
	}
	if resp.GetServers()[0].GetServerClass() == enginev1.ServerClass_SERVER_CLASS_STUB {
		t.Fatalf("expected non-stub server, got %+v", resp.GetServers()[0])
	}
	if !resp.GetSubscription().GetHwid().GetHwidActive() {
		t.Fatalf("expected HwidActive=true from Happ/3.0 response, got %+v", resp.GetSubscription().GetHwid())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seenUAs) != 2 || seenUAs[0] != "GungnirVPN/1.0" || seenUAs[1] != "Happ/3.0" {
		t.Fatalf("unexpected User-Agent sequence: %v", seenUAs)
	}
}

func TestRefreshStubWhileConnectedPreservesTunnelAndCachedServers(t *testing.T) {
	ctx := context.Background()
	stubBody := base64.StdEncoding.EncodeToString([]byte(
		"vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#Скачайте рекомендуемое приложение NightVPN\n",
	))

	var returnStub atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", "Fri, 04 Dec 2026 19:00:00 GMT")
		w.Header().Set("Profile-Title", "NightVPN")
		if returnStub.Load() {
			_, _ = w.Write([]byte(stubBody))
			return
		}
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
			return orchestrator.Phase2Outcome{Passed: true, ExitIP: "198.51.100.88", CountryCode: "DE", LatencyMs: 25}
		})),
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

	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)

	returnStub.Store(true)
	refResp, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{
		SubscriptionId: subID,
		Force:          true,
	})
	if err != nil {
		t.Fatalf("RefreshSubscription: %v", err)
	}
	if refResp.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_SUB_STUB", refResp.GetReasonCode())
	}

	status, err := actor.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
		t.Fatalf("expected active ConnectedVerified tunnel preserved on stub refresh, got state=%v reason=%v",
			status.GetState(), status.GetReasonCode())
	}

	servers, err := ss.ListServers(ctx, subID, false, "")
	if err != nil {
		t.Fatalf("ListServers: %v", err)
	}
	if len(servers) != 1 || servers[0].Class == subscription.ClassStub {
		t.Fatalf("expected real cached server preserved after stub refresh, got %+v", servers)
	}
}
