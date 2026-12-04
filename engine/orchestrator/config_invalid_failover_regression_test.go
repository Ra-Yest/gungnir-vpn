package orchestrator_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestAutoConnectFailoversOnConfigInvalidToWorkingServer(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	// Entry 0 has a dead balancer selector ("missing-*") -> Patch returns CONFIG_INVALID.
	// Entry 1 is a valid VLESS config.
	deadBalancerCfg := `{"remarks":"Broken Pool","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}],"routing":{"balancers":[{"tag":"DeadPool","selector":["missing-"]}],"rules":[{"type":"field","network":"tcp","balancerTag":"DeadPool"}]}}`
	ids := seedSubscriptionBodies(t, ss, fake, deadBalancerCfg, testVlessConfigA)
	brokenID, validID := ids[0], ids[1]

	timers := orchestrator.DefaultTimers()
	timers.BackoffInitial = 5 * time.Millisecond
	timers.BackoffMax = 15 * time.Millisecond
	timers.Phase2VerifyTimeout = 500 * time.Millisecond

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithTimers(timers),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(_ context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 18}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// Auto-connect (empty EntryId) starts on brokenID (because BuildProbeConfig succeeds on outbounds),
	// hits CONFIG_INVALID in Starting, quarantines brokenID, and fails over to validID.
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	}); err != nil {
		t.Fatalf("auto Connect: %v", err)
	}

	status := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
	if status.GetActiveEntryId() != validID {
		t.Fatalf("ActiveEntryId = %q, want %q after CONFIG_INVALID auto-failover", status.GetActiveEntryId(), validID)
	}

	servers, err := ss.ListServers(context.Background(), "sub-test", false, "")
	if err != nil {
		t.Fatalf("ListServers: %v", err)
	}
	for _, s := range servers {
		if s.EntryID == brokenID && s.QuarantineUntilUnix <= 0 {
			t.Fatalf("expected broken entry %s to be quarantined in SQLite", brokenID)
		}
	}
}

func TestExplicitConnectOnConfigInvalidGoesToFault(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	deadBalancerCfg := `{"remarks":"Broken Pool","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}],"routing":{"balancers":[{"tag":"DeadPool","selector":["missing-"]}],"rules":[{"type":"field","network":"tcp","balancerTag":"DeadPool"}]}}`
	ids := seedSubscriptionBodies(t, ss, fake, deadBalancerCfg, testVlessConfigA)
	brokenID := ids[0]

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

	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		EntryId: brokenID,
	}); err != nil {
		t.Fatalf("explicit Connect: %v", err)
	}

	status := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_FAULT, 3*time.Second)
	if status.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_CONFIG_INVALID", status.GetReasonCode())
	}
}

func TestStubFallbackIncludesHiddifyAndV2rayNGAndLogsFormatError(t *testing.T) {
	ctx := context.Background()
	stubBody := base64.StdEncoding.EncodeToString([]byte(
		"vless://00000000-0000-4000-8000-000000000000@0.0.0.0:1?encryption=none#Скачайте рекомендуемое приложение\n",
	))

	var mu sync.Mutex
	var seenUAs []string
	var returnClash bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		mu.Lock()
		seenUAs = append(seenUAs, ua)
		clash := returnClash
		mu.Unlock()

		if clash {
			_, _ = w.Write([]byte("mixed-port: 7890\nproxies:\n  - name: DE\n    type: vless\n"))
			return
		}
		w.Header().Set("Date", "Fri, 04 Dec 2026 19:00:00 GMT")
		if ua == "v2rayNG/1.9" {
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
	if len(resp.GetServers()) != 1 {
		t.Fatalf("expected 1 server after v2rayNG/1.9 fallback, got %d", len(resp.GetServers()))
	}

	mu.Lock()
	gotUAs := append([]string(nil), seenUAs...)
	returnClash = true
	mu.Unlock()

	wantUAs := []string{"GungnirVPN/1.0", "Happ/3.0", "v2rayN/7.0", "HiddifyNext/2.0", "v2rayNG/1.9"}
	if len(gotUAs) != len(wantUAs) {
		t.Fatalf("seen UAs = %v, want %v", gotUAs, wantUAs)
	}
	for i := range wantUAs {
		if gotUAs[i] != wantUAs[i] {
			t.Fatalf("UA[%d] = %q, want %q (full=%v)", i, gotUAs[i], wantUAs[i], gotUAs)
		}
	}

	// Clash YAML response records diagnostic timeline entry.
	if _, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{SubscriptionId: resp.GetSubscription().GetId()}); err == nil {
		t.Fatal("expected error when Clash YAML returned")
	}
	tl, err := actor.Timeline(ctx, 10, 0)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	foundClashLog := false
	for _, entry := range tl {
		if strings.Contains(strings.ToLower(entry.GetSummary()), "clash") {
			foundClashLog = true
			break
		}
	}
	if !foundClashLog {
		t.Fatalf("expected Clash YAML diagnostic summary in timeline, got %+v", tl)
	}
}
