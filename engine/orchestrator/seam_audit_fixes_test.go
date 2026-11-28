package orchestrator_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestActorSubscriptionSeamEntityFixes(t *testing.T) {
	ctx := context.Background()

	t.Run("plain_404_returns_SUB_FETCH_FAIL_preserves_cache_and_updates_last_http_status", func(t *testing.T) {
		var return404 atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
			if return404.Load() {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("Not Found"))
				return
			}
			// Intentionally omit Profile-Title to verify titleOverride preservation too.
			_, _ = w.Write([]byte("[" + testVlessConfigA + "]"))
		}))
		defer srv.Close()

		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithDeviceMetadata("Windows", "11", "Gungnir-Workstation"),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		var userInfoEvents []*enginev1.SubscriptionInfo
		var mu sync.Mutex
		unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
			if ui := ev.GetUserInfo(); ui != nil && ui.GetSubscription() != nil {
				mu.Lock()
				userInfoEvents = append(userInfoEvents, ui.GetSubscription())
				mu.Unlock()
			}
		})
		defer unsub()

		addResp, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{
			Url:           srv.URL + "/sub",
			TitleOverride: "Custom User Title",
		})
		if err != nil {
			t.Fatalf("AddSubscription: %v", err)
		}
		if addResp.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			t.Fatalf("expected UNSPECIFIED reason on 200, got %v", addResp.GetReasonCode())
		}
		if addResp.GetSubscription().GetTitle() != "Custom User Title" {
			t.Fatalf("expected titleOverride preserved, got %q", addResp.GetSubscription().GetTitle())
		}
		if addResp.GetSubscription().GetHwid().GetDeviceModel() != "Gungnir-Workstation" ||
			addResp.GetSubscription().GetHwid().GetDeviceOs() != "Windows" {
			t.Fatalf("expected HwidInfo device metadata populated, got %+v", addResp.GetSubscription().GetHwid())
		}
		if len(addResp.GetServers()) != 1 {
			t.Fatalf("expected 1 server, got %d", len(addResp.GetServers()))
		}
		entryID := addResp.GetServers()[0].GetEntryId()
		subID := addResp.GetSubscription().GetId()

		// Plain HTTP 404 without x-hwid-* headers -> SUB_FETCH_FAIL with err == nil.
		return404.Store(true)
		refResp, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{
			SubscriptionId: subID,
			Force:          true,
		})
		if err != nil {
			t.Fatalf("RefreshSubscription on plain 404 must not return error, got %v", err)
		}
		if refResp.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL {
			t.Fatalf("expected REASON_CODE_SUB_FETCH_FAIL on plain 404, got %v", refResp.GetReasonCode())
		}
		if refResp.GetSubscription().GetHwid().GetLastHttpStatus() != http.StatusNotFound {
			t.Fatalf("expected last_http_status=404, got %d", refResp.GetSubscription().GetHwid().GetLastHttpStatus())
		}
		if refResp.GetSubscription().GetTitle() != "Custom User Title" {
			t.Fatalf("expected title preserved on 404, got %q", refResp.GetSubscription().GetTitle())
		}

		// Cached server must remain intact.
		if _, err := ss.GetServer(ctx, entryID); err != nil {
			t.Fatalf("expected cached server %s preserved on 404, got %v", entryID, err)
		}

		// Refresh 200 without Profile-Title preserves titleOverride and populates Snapshot/ResetHwid/UserInfoEvent.
		return404.Store(false)
		refOK, err := actor.RefreshSubscription(ctx, &enginev1.RefreshSubscriptionRequest{
			SubscriptionId: subID,
			Force:          true,
		})
		if err != nil {
			t.Fatalf("RefreshSubscription 200: %v", err)
		}
		if refOK.GetSubscription().GetTitle() != "Custom User Title" {
			t.Fatalf("expected titleOverride preserved on 200 refresh, got %q", refOK.GetSubscription().GetTitle())
		}
		snap, err := actor.Snapshot(ctx, &enginev1.GetSnapshotRequest{IncludeServers: true})
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		if snap.GetSubscription().GetHwid().GetDeviceModel() != "Gungnir-Workstation" ||
			snap.GetSubscription().GetHwid().GetDeviceOs() != "Windows" {
			t.Fatalf("Snapshot missing HwidInfo device metadata: %+v", snap.GetSubscription().GetHwid())
		}
		resetResp, err := actor.ResetHwid(ctx, &enginev1.ResetHwidRequest{SubscriptionId: subID, Confirmed: true})
		if err != nil {
			t.Fatalf("ResetHwid: %v", err)
		}
		if resetResp.GetHwid().GetDeviceModel() != "Gungnir-Workstation" ||
			resetResp.GetHwid().GetDeviceOs() != "Windows" {
			t.Fatalf("ResetHwid missing HwidInfo device metadata: %+v", resetResp.GetHwid())
		}

		mu.Lock()
		uiCount := len(userInfoEvents)
		var lastUI *enginev1.SubscriptionInfo
		if uiCount > 0 {
			lastUI = userInfoEvents[uiCount-1]
		}
		mu.Unlock()
		if uiCount == 0 || lastUI.GetHwid().GetDeviceModel() != "Gungnir-Workstation" {
			t.Fatalf("UserInfoEvent missing device metadata: count=%d last=%+v", uiCount, lastUI)
		}
	})

	t.Run("IsAttention_updates_activeSubID_and_session_state", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
			if r.URL.Path == "/hwid-404" {
				w.Header().Set("x-hwid-active", "true")
				w.Header().Set("x-hwid-limit", "3")
				w.Header().Set("x-hwid-max-devices-reached", "true")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Max devices reached"}`))
				return
			}
			_, _ = w.Write([]byte(`[{"remarks":"Приложение не поддерживается","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"0.0.0.0","port":1,"users":[{"id":"00000000-0000-0000-0000-000000000000"}]}]}}]}]`))
		}))
		defer srv.Close()

		st, ss, vault := openTestActorStore(t)
		fake := libxray.NewFakeAdapter()
		actor, err := orchestrator.NewActor(
			orchestrator.WithStore(st),
			orchestrator.WithSubscriptionStore(ss),
			orchestrator.WithVault(vault),
			orchestrator.WithLibXray(fake),
			orchestrator.WithDeviceMetadata("Windows", "11", "Device-X"),
		)
		if err != nil {
			t.Fatalf("NewActor: %v", err)
		}
		defer func() { _ = actor.Close() }()

		r1, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{
			Url:           srv.URL + "/hwid-404",
			TitleOverride: "BlockedSub",
		})
		if err != nil {
			t.Fatalf("AddSubscription 404: %v", err)
		}
		if r1.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
			t.Fatalf("expected HWID_LIMIT, got %v", r1.GetReasonCode())
		}

		var activeSubID string
		if err := st.DB().QueryRowContext(ctx, `SELECT active_subscription_id FROM session_state WHERE id = 1`).Scan(&activeSubID); err != nil {
			t.Fatalf("query session_state: %v", err)
		}
		if activeSubID != r1.GetSubscription().GetId() {
			t.Fatalf("expected active_subscription_id=%q, got %q", r1.GetSubscription().GetId(), activeSubID)
		}

		// ResetError -> add a second stub-only subscription -> activeSubID switches to the second subscription.
		if _, err := actor.ResetError(ctx); err != nil {
			t.Fatalf("ResetError: %v", err)
		}
		r2, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{
			Url:           srv.URL + "/stub-200",
			TitleOverride: "StubSub",
		})
		if err != nil {
			t.Fatalf("AddSubscription stub: %v", err)
		}
		if r2.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
			t.Fatalf("expected SUB_STUB, got %v", r2.GetReasonCode())
		}
		snap, err := actor.Snapshot(ctx, &enginev1.GetSnapshotRequest{})
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		if snap.GetSubscription().GetId() != r2.GetSubscription().GetId() {
			t.Fatalf("expected Snapshot subscription=%q, got %q", r2.GetSubscription().GetId(), snap.GetSubscription().GetId())
		}
	})
}

func TestPingServersAbortsBetweenBatchesWhenProcRunnerStartsWithoutClobberingLatency(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	// Seed 7 servers (> MaxPingBatchConfigs=5) so PingServers executes 2 batches.
	var items []string
	for i := 0; i < 7; i++ {
		items = append(items, fmt.Sprintf(
			`{"remarks":"🇩🇪 Node-%d | WI-FI","outbounds":[{"tag":"proxy-%d","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.%d","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`,
			i+1, i+1, i+10,
		))
	}
	ids := seedSubscriptionBodies(t, ss, fake, items...)

	// Pre-seed cached positive latencies on all 7 servers.
	for i, id := range ids {
		if _, err := st.DB().Exec(`UPDATE servers SET latency_ms = ? WHERE entry_id = ?`, 50+i, id); err != nil {
			t.Fatalf("seed latency: %v", err)
		}
	}

	runner := newExternalProcStubRunner()
	var batchCalls atomic.Int32
	firstBatchDone := make(chan struct{})
	fake.PingBatchFn = func(_ context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		n := batchCalls.Add(1)
		out := make([]libxray.PingResult, len(req.Configs))
		for i := range req.Configs {
			out[i] = libxray.PingResult{Success: true, DelayMs: 25 + int64(i)}
		}
		if n == 1 {
			// Simulate external ProcRunner becoming active before batch 2 starts.
			runner.running.Store(true)
			close(firstBatchDone)
		}
		return out, nil
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	cancelledCh := make(chan *enginev1.PingProgressEvent, 1)
	unsub := actor.AddListener(func(ev *enginev1.EngineEvent) {
		if pp := ev.GetPingProgress(); pp != nil && pp.GetCancelled() {
			select {
			case cancelledCh <- pp:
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
		t.Fatalf("expected Total=7, got %d", resp.GetTotal())
	}

	select {
	case <-firstBatchDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first batch")
	}
	select {
	case ev := <-cancelledCh:
		if !ev.GetFinished() || !ev.GetCancelled() {
			t.Fatalf("expected finished+cancelled PingProgressEvent, got %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for PingServers cancellation on ProcRunner start")
	}

	if got := batchCalls.Load(); got != 1 {
		t.Fatalf("expected PingBatch to stop after batch 1, got %d calls", got)
	}

	// Remaining servers 5 and 6 must retain their pre-existing cached latency instead of -1.
	for _, idx := range []int{5, 6} {
		srv, err := ss.GetServer(context.Background(), ids[idx])
		if err != nil {
			t.Fatalf("GetServer(%d): %v", idx, err)
		}
		want := int32(50 + idx)
		if srv.LatencyMs != want {
			t.Fatalf("server[%d] latency overwritten! got %d, want %d", idx, srv.LatencyMs, want)
		}
	}

	// Also verify PingBatch returning ErrXrayRunning directly preserves cached latencies.
	runner.running.Store(false)
	var errBatchCalls atomic.Int32
	fake.PingBatchFn = func(_ context.Context, _ libxray.PingBatchRequest) ([]libxray.PingResult, error) {
		errBatchCalls.Add(1)
		return nil, libxray.ErrXrayRunning
	}
	if _, err := actor.PingServers(context.Background(), &enginev1.PingServersRequest{EntryIds: []string{ids[5], ids[6]}}); err != nil {
		t.Fatalf("PingServers 2: %v", err)
	}
	select {
	case <-cancelledCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancellation on ErrXrayRunning")
	}
	for _, idx := range []int{5, 6} {
		srv, _ := ss.GetServer(context.Background(), ids[idx])
		want := int32(50 + idx)
		if srv.LatencyMs != want {
			t.Fatalf("server[%d] latency overwritten after ErrXrayRunning! got %d, want %d", idx, srv.LatencyMs, want)
		}
	}
}

func TestInProcRunnerConcurrentStartStopConsistencyUnderRace(t *testing.T) {
	adapter := libxray.NewFakeAdapter()
	runner := orchestrator.NewInProcRunner(adapter)
	cfg := orchestrator.CoreStartConfig{ConfigJSON: testVlessConfigA}

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				if (id+i)%2 == 0 {
					_ = runner.Start(context.Background(), cfg)
				} else {
					_ = runner.Stop(context.Background())
				}
				_ = runner.IsRunning()
			}
		}(g)
	}
	wg.Wait()

	if err := runner.Stop(context.Background()); err != nil {
		t.Fatalf("final Stop: %v", err)
	}
	if runner.IsRunning() {
		t.Fatal("runner must not report running after final Stop")
	}
	if adapter.GetXrayState() != libxray.StateStopped {
		t.Fatalf("adapter must be StateStopped after final Stop, got %v", adapter.GetXrayState())
	}
	if err := runner.Start(context.Background(), cfg); err != nil {
		t.Fatalf("Start after concurrent Start/Stop must succeed cleanly, got %v", err)
	}
	_ = runner.Stop(context.Background())
}

func TestActorDirectInputValidationErrors(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(libxray.NewFakeAdapter()),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	ctx := context.Background()
	if _, err := actor.AddSubscription(ctx, &enginev1.AddSubscriptionRequest{Url: "   "}); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("AddSubscription empty url: expected ErrInvalidArgument, got %v", err)
	}
	if _, err := actor.SelectServer(ctx, &enginev1.SelectServerRequest{EntryId: "  "}); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("SelectServer empty entry_id: expected ErrInvalidArgument, got %v", err)
	}
	if err := actor.ToggleFavorite(ctx, "", true); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("ToggleFavorite empty entry_id: expected ErrInvalidArgument, got %v", err)
	}
	if _, _, err := actor.SetSettings(ctx, nil); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("SetSettings nil: expected ErrInvalidArgument, got %v", err)
	}
	badMTU := orchestrator.DefaultSettings()
	badMTU.Mtu = 100
	if _, _, err := actor.SetSettings(ctx, badMTU); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("SetSettings bad MTU: expected ErrInvalidArgument, got %v", err)
	}
	badDNS := orchestrator.DefaultSettings()
	badDNS.BootstrapDns = "not-an-ip-or-url"
	if _, _, err := actor.SetSettings(ctx, badDNS); !errors.Is(err, orchestrator.ErrInvalidArgument) {
		t.Fatalf("SetSettings bad bootstrap_dns: expected ErrInvalidArgument, got %v", err)
	}
}
