package rpc_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"google.golang.org/protobuf/proto"
)

const rpcTestSubBody = `[{"remarks":"🇩🇪 Germany #1 | WI-FI","outbounds":[{"tag":"proxy-de","protocol":"vless","settings":{"vnext":[{"address":"de.example.invalid","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}],"streamSettings":{"network":"tcp","security":"reality","realitySettings":{"serverName":"cdn.example.invalid","publicKey":"MASKED_PARAM_01_ABCDEF"}}}]`

func newTestServer(t *testing.T, bus *rpc.EventBus) (*rpc.Server, *orchestrator.Actor, *libxray.FakeAdapter) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	fake := libxray.NewFakeAdapter()
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	t.Cleanup(func() { _ = actor.Close() })

	var opts []rpc.ServerOption
	opts = append(opts, rpc.WithLibXray(fake))
	if bus != nil {
		opts = append(opts, rpc.WithEventBus(bus))
	}
	srv := rpc.NewServer(actor, opts...)
	t.Cleanup(srv.Close)
	return srv, actor, fake
}

func TestRpcWireNegativeContract(t *testing.T) {
	wd, _ := os.Getwd()
	fixPath := filepath.Clean(filepath.Join(wd, "..", "..", "testdata", "contracts", "rpc_wire_negative.json"))
	rawFix, err := os.ReadFile(fixPath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fix struct {
		Transport struct {
			MaxMessageBytes uint32 `json:"max_message_bytes"`
		} `json:"transport"`
	}
	if err := json.Unmarshal(rawFix, &fix); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if rpc.MaxFrameBytes != fix.Transport.MaxMessageBytes {
		t.Fatalf("MaxFrameBytes=%d, want %d", rpc.MaxFrameBytes, fix.Transport.MaxMessageBytes)
	}

	srv, _, _ := newTestServer(t, nil)

	// 1. NEG-REQ-ID-PRESERVED
	respEnv := srv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-42-abc",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{}, // missing method oneof
		},
	})
	if respEnv.GetRequestId() != "req-42-abc" {
		t.Fatalf("expected request_id req-42-abc preserved, got %q", respEnv.GetRequestId())
	}
	if respEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT, got %v", respEnv.GetResponse().GetError().GetCode())
	}

	// 2. NEG-FRAME-TOO-LARGE (262145 bytes) rejected BEFORE allocation
	var oversized bytes.Buffer
	var lenHdr [4]byte
	binary.BigEndian.PutUint32(lenHdr[:], rpc.MaxFrameBytes+1)
	oversized.Write(lenHdr[:])
	if _, err := rpc.ReadFrame(&oversized); !errors.Is(err, rpc.ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge for 262145 bytes, got %v", err)
	}

	// 3. NEG-FRAME-ZERO-LENGTH
	var zeroBuf bytes.Buffer
	zeroBuf.Write([]byte{0, 0, 0, 0})
	if _, err := rpc.ReadFrame(&zeroBuf); !errors.Is(err, rpc.ErrEmptyFrame) {
		t.Fatalf("expected ErrEmptyFrame for 0-byte frame, got %v", err)
	}

	// 4. NEG-EVENT-BUFFER-OVERFLOW-SEQ-GAP
	bus := rpc.NewEventBus(4, time.Now)
	sub, _, _ := bus.Subscribe(0, 4)
	defer bus.Unsubscribe(sub)

	for i := 1; i <= 12; i++ {
		bus.Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_TimelineEvent{
				TimelineEvent: &enginev1.TimelineEvent{Entry: &enginev1.TimelineEntry{Summary: "ev"}},
			},
		})
	}
	// Drain first 4 buffered events
	for i := 1; i <= 4; i++ {
		ev, ok := sub.TryNext()
		if !ok || ev.GetSeq() != uint64(i) {
			t.Fatalf("expected initial buffered seq %d, got ok=%v seq=%d", i, ok, ev.GetSeq())
		}
	}
	// Publish event 13 after draining -> must deliver EventGap + seq 13
	bus.Publish(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_TimelineEvent{
			TimelineEvent: &enginev1.TimelineEvent{Entry: &enginev1.TimelineEntry{Summary: "ev13"}},
		},
	})
	gapEv, ok := sub.TryNext()
	if !ok || gapEv.GetGap() == nil {
		t.Fatalf("expected EventGap on overflow, got ok=%v ev=%+v", ok, gapEv)
	}
	if gapEv.GetGap().GetExpectedSeq() != 5 || gapEv.GetGap().GetActualSeq() != 13 || gapEv.GetGap().GetDroppedCount() != 8 {
		t.Fatalf("unexpected EventGap payload: %+v", gapEv.GetGap())
	}
	ev13, ok := sub.TryNext()
	if !ok || ev13.GetSeq() != 13 {
		t.Fatalf("expected seq 13 after gap, got ok=%v seq=%d", ok, ev13.GetSeq())
	}

	// 5. NEG-UNKNOWN-ENUM-FALLBACK
	unknownEnv := &enginev1.EngineEnvelope{
		RequestId: "req-enum",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{
					Connect: &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode(99)},
				},
			},
		},
	}
	rawUnknown, _ := proto.Marshal(unknownEnv)
	if _, err := srv.HandleBytes(context.Background(), rawUnknown); err != nil {
		t.Fatalf("unknown enum HandleBytes panicked/failed: %v", err)
	}

	// 6. NEG-FORBID-RAW-JSON-AND-SECRETS
	subHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
		w.Header().Set("Profile-Title", "SecretCheck")
		_, _ = w.Write([]byte(rpcTestSubBody))
	}))
	defer subHTTP.Close()

	addEnv := srv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-add-secret",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_AddSubscription{
					AddSubscription: &enginev1.AddSubscriptionRequest{Url: subHTTP.URL + "?token=secret-token-xyz"},
				},
			},
		},
	})
	snapEnv := srv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-snap-secret",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetSnapshot{
					GetSnapshot: &enginev1.GetSnapshotRequest{IncludeServers: true, IncludeTimeline: true},
				},
			},
		},
	})
	for _, env := range []*enginev1.EngineEnvelope{addEnv, snapEnv} {
		js, err := rpc.FormatProtoJSON(env)
		if err != nil {
			t.Fatalf("FormatProtoJSON: %v", err)
		}
		for _, forbidden := range []string{"raw_json", "rawJson", "secret-token-xyz", "MASKED_PARAM_01_", "00000000-0000-4000-8000-000000000002"} {
			if strings.Contains(js, forbidden) {
				t.Fatalf("IPC payload leaked forbidden substring %q: %s", forbidden, js)
			}
		}
	}
}

func TestRpcSpeedThrottlingAndRegisterHandlerExtension(t *testing.T) {
	now := time.Unix(1795608000, 0)
	bus := rpc.NewEventBus(16, func() time.Time { return now })
	srv, _, _ := newTestServer(t, bus)

	sub, _, _ := bus.Subscribe(0, 16)
	defer bus.Unsubscribe(sub)

	// Publish 3 speed events within 500ms -> only 1st emitted!
	s1 := srv.PublishEvent(&enginev1.EngineEvent{Payload: &enginev1.EngineEvent_Speed{Speed: &enginev1.SpeedEvent{VpnDownBps: 100}}})
	now = now.Add(300 * time.Millisecond)
	s2 := srv.PublishEvent(&enginev1.EngineEvent{Payload: &enginev1.EngineEvent_Speed{Speed: &enginev1.SpeedEvent{VpnDownBps: 200}}})
	now = now.Add(800 * time.Millisecond) // total +1100ms >= 1s -> allowed!
	s3 := srv.PublishEvent(&enginev1.EngineEvent{Payload: &enginev1.EngineEvent_Speed{Speed: &enginev1.SpeedEvent{VpnDownBps: 300}}})

	if s1 != 1 || s2 != 1 || s3 != 2 {
		t.Fatalf("expected Speed <=1Hz throttling seq (1,1,2), got (%d,%d,%d)", s1, s2, s3)
	}

	// RegisterHandler hook allows T-08 / T-20 to add methods cleanly
	srv.RegisterHandler(rpc.MethodCheckUpdate, func(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_CheckUpdate{
				CheckUpdate: &enginev1.CheckUpdateResponse{UpdateAvailable: true, LatestVersion: "1.0.1"},
			},
		}
	})
	res := srv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-ext-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CheckUpdate{CheckUpdate: &enginev1.CheckUpdateRequest{}},
			},
		},
	})
	if res.GetRequestId() != "req-ext-1" || !res.GetResponse().GetCheckUpdate().GetUpdateAvailable() {
		t.Fatalf("RegisterHandler extension failed: %+v", res)
	}
}

func TestRpcServeConnFullFlowAndHwidPolicy(t *testing.T) {
	var alwaysHwid atomic.Bool
	alwaysHwid.Store(true)

	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hwid-404" {
			w.Header().Set("x-hwid-active", "true")
			w.Header().Set("x-hwid-limit", "2")
			w.Header().Set("x-hwid-max-devices-reached", "true")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
		w.Header().Set("Profile-Title", "FullFlow")
		if alwaysHwid.Load() {
			w.Header().Set("subscription-always-hwid-enable", "1")
		} else {
			w.Header().Set("subscription-always-hwid-enable", "0")
		}
		_, _ = w.Write([]byte(rpcTestSubBody))
	}))
	defer subSrv.Close()

	srv, _, _ := newTestServer(t, nil)
	cConn, sConn := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.ServeConn(ctx, sConn)
	}()

	call := func(reqID string, req *enginev1.EngineRequest) *enginev1.EngineEnvelope {
		t.Helper()
		if err := rpc.WriteEnvelope(cConn, &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body:      &enginev1.EngineEnvelope_Request{Request: req},
		}); err != nil {
			t.Fatalf("WriteEnvelope(%s): %v", reqID, err)
		}
		for {
			env, err := rpc.ReadEnvelope(cConn)
			if err != nil {
				t.Fatalf("ReadEnvelope(%s): %v", reqID, err)
			}
			if env.GetEvent() != nil {
				continue
			}
			if env.GetRequestId() != reqID {
				t.Fatalf("request_id mismatch: got %q, want %q", env.GetRequestId(), reqID)
			}
			return env
		}
	}

	// Hello
	hello := call("r-hello", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Hello{
			Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion, ClientName: "test"},
		},
	}).GetResponse().GetHello()
	if !hello.GetCompatible() || len(hello.GetFeatures()) == 0 {
		t.Fatalf("unexpected Hello response: %+v", hello)
	}

	// SubscribeEvents
	subEv := call("r-subev", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SubscribeEvents{SubscribeEvents: &enginev1.SubscribeEventsRequest{}},
	}).GetResponse().GetSubscribeEvents()
	if subEv.GetSnapshotRequired() {
		t.Fatal("expected SnapshotRequired == false on initial subscribe")
	}

	// AddSubscription (always_hwid_enabled = true)
	addRes := call("r-add", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_AddSubscription{
			AddSubscription: &enginev1.AddSubscriptionRequest{Url: subSrv.URL},
		},
	}).GetResponse().GetAddSubscription()
	if len(addRes.GetServers()) != 1 || !addRes.GetSubscription().GetAlwaysHwidEnabled() {
		t.Fatalf("unexpected AddSubscription: %+v", addRes)
	}
	subID := addRes.GetSubscription().GetId()
	entryID := addRes.GetServers()[0].GetEntryId()

	// ResetHwid MUST be rejected when always_hwid_enabled == true
	resetDenied := call("r-hwid-deny", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetHwid{
			ResetHwid: &enginev1.ResetHwidRequest{SubscriptionId: subID, Confirmed: true},
		},
	}).GetResponse().GetError()
	if resetDenied == nil || resetDenied.GetCode() != enginev1.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("expected PERMISSION_DENIED when always_hwid_enabled=true, got %+v", resetDenied)
	}

	// Refresh with always_hwid_enabled=0 -> ResetHwid succeeds (and requires confirmed=true)
	alwaysHwid.Store(false)
	_ = call("r-refresh", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_RefreshSubscription{
			RefreshSubscription: &enginev1.RefreshSubscriptionRequest{SubscriptionId: subID, Force: true},
		},
	})
	resetUnconfirmed := call("r-hwid-unconf", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetHwid{
			ResetHwid: &enginev1.ResetHwidRequest{SubscriptionId: subID, Confirmed: false},
		},
	}).GetResponse().GetError()
	if resetUnconfirmed == nil || resetUnconfirmed.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for unconfirmed ResetHwid, got %+v", resetUnconfirmed)
	}
	resetOK := call("r-hwid-ok", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetHwid{
			ResetHwid: &enginev1.ResetHwidRequest{SubscriptionId: subID, Confirmed: true},
		},
	}).GetResponse().GetResetHwid()
	if resetOK.GetHwid().GetMaskedHwid() == "" {
		t.Fatal("expected non-empty masked_hwid after ResetHwid")
	}

	// ToggleFavorite, ListServers, SelectServer, PingServers, TestRoute, Connect, Disconnect, GetTimeline
	_ = call("r-fav", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ToggleFavorite{ToggleFavorite: &enginev1.ToggleFavoriteRequest{EntryId: entryID, IsFavorite: true}},
	})
	listRes := call("r-list", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ListServers{ListServers: &enginev1.ListServersRequest{FavoritesOnly: true}},
	}).GetResponse().GetListServers()
	if len(listRes.GetServers()) != 1 || !listRes.GetServers()[0].GetIsFavorite() {
		t.Fatalf("expected 1 favorite server, got %+v", listRes)
	}

	_ = call("r-sel", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SelectServer{SelectServer: &enginev1.SelectServerRequest{EntryId: entryID}},
	})
	pingRes := call("r-ping", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_PingServers{PingServers: &enginev1.PingServersRequest{AllServers: true}},
	}).GetResponse().GetPingServers()
	if pingRes.GetTotal() != 1 {
		t.Fatalf("expected ping total 1, got %d", pingRes.GetTotal())
	}
	_ = call("r-cancel-ping", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_CancelPing{CancelPing: &enginev1.CancelPingRequest{OperationId: pingRes.GetOperationId()}},
	})

	// SetSettings with RU preset + TestRoute
	settings := orchestrator.DefaultSettings()
	settings.Rules.DirectRuPresetEnabled = true
	_ = call("r-set-settings", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{SetSettings: &enginev1.SetSettingsRequest{Settings: settings}},
	})
	tr := call("r-test-route", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{TestRoute: &enginev1.TestRouteRequest{Domain: "gosuslugi.ru"}},
	}).GetResponse().GetTestRoute()
	if tr.GetViaVpn() {
		t.Fatalf("expected .ru domain direct when direct_ru_preset_enabled=true, got %+v", tr)
	}

	// Connect + Disconnect + GetTimeline
	_ = call("r-conn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{EntryId: entryID}},
	})
	time.Sleep(40 * time.Millisecond)
	_ = call("r-disc", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
	})
	tl := call("r-tl", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetTimeline{GetTimeline: &enginev1.GetTimelineRequest{Limit: 20}},
	}).GetResponse().GetGetTimeline()
	if len(tl.GetEntries()) == 0 {
		t.Fatal("expected non-empty timeline after Connect/Disconnect")
	}

	// HTTP 404 x-hwid-* maps to Attention{HWID_LIMIT}
	hwid404 := call("r-404", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_AddSubscription{AddSubscription: &enginev1.AddSubscriptionRequest{Url: subSrv.URL + "/hwid-404"}},
	}).GetResponse().GetAddSubscription()
	if hwid404.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("expected HWID_LIMIT from 404 x-hwid-*, got %v", hwid404.GetReasonCode())
	}

	// Clean EOF closes ServeConn without error
	_ = cConn.Close()
	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("ServeConn exited with unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ServeConn to exit on client close")
	}
}

type failAfterWritesRWC struct {
	io.ReadWriteCloser
	allowWrites atomic.Int32
}

func (f *failAfterWritesRWC) Write(p []byte) (int, error) {
	if f.allowWrites.Add(-1) < 0 {
		return 0, errors.New("simulated write failure")
	}
	return f.ReadWriteCloser.Write(p)
}

func TestRpcServeConnConcurrentEventsTeardownAndWriteError(t *testing.T) {
	t.Run("teardown_during_event_burst", func(t *testing.T) {
		bus := rpc.NewEventBus(128, time.Now)
		srv, _, _ := newTestServer(t, bus)

		cConn, sConn := net.Pipe()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		serveErr := make(chan error, 1)
		go func() {
			serveErr <- srv.ServeConn(ctx, sConn)
		}()

		if err := rpc.WriteEnvelope(cConn, &enginev1.EngineEnvelope{
			RequestId: "r-sub",
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SubscribeEvents{
						SubscribeEvents: &enginev1.SubscribeEventsRequest{},
					},
				},
			},
		}); err != nil {
			t.Fatalf("WriteEnvelope: %v", err)
		}
		if _, err := rpc.ReadEnvelope(cConn); err != nil {
			t.Fatalf("ReadEnvelope: %v", err)
		}

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				srv.PublishEvent(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_TimelineEvent{
						TimelineEvent: &enginev1.TimelineEvent{
							Entry: &enginev1.TimelineEntry{Summary: "burst"},
						},
					},
				})
				time.Sleep(100 * time.Microsecond)
			}
		}()

		// Drain a few events, then tear down client connection mid-stream.
		for i := 0; i < 5; i++ {
			if _, err := rpc.ReadEnvelope(cConn); err != nil {
				break
			}
		}
		_ = cConn.Close()
		cancel()

		select {
		case <-serveErr:
		case <-time.After(3 * time.Second):
			t.Fatal("ServeConn deadlocked during concurrent event burst teardown")
		}
		wg.Wait()
	})

	t.Run("write_error_unblocks_full_event_stream", func(t *testing.T) {
		bus := rpc.NewEventBus(256, time.Now)
		srv, _, _ := newTestServer(t, bus)

		cConn, sConn := net.Pipe()
		defer func() { _ = cConn.Close() }()

		wrapped := &failAfterWritesRWC{ReadWriteCloser: sConn}
		// WriteEnvelope sends 2 Write calls per frame (4-byte header + payload).
		// Allow SubscribeEvents response (2 writes), then fail all subsequent writes.
		wrapped.allowWrites.Store(2)

		serveErr := make(chan error, 1)
		go func() {
			serveErr <- srv.ServeConn(context.Background(), wrapped)
		}()

		if err := rpc.WriteEnvelope(cConn, &enginev1.EngineEnvelope{
			RequestId: "r-sub-werr",
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SubscribeEvents{
						SubscribeEvents: &enginev1.SubscribeEventsRequest{},
					},
				},
			},
		}); err != nil {
			t.Fatalf("WriteEnvelope: %v", err)
		}
		if _, err := rpc.ReadEnvelope(cConn); err != nil {
			t.Fatalf("ReadEnvelope: %v", err)
		}

		// Publish more events than writeCh capacity (64) to trigger WriteEnvelope failure
		// and verify startSub + ServeConn do not deadlock on a full writeCh.
		for i := 0; i < 200; i++ {
			srv.PublishEvent(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_TimelineEvent{
					TimelineEvent: &enginev1.TimelineEvent{
						Entry: &enginev1.TimelineEntry{Summary: "overflow-write-err"},
					},
				},
			})
		}

		select {
		case err := <-serveErr:
			if err == nil {
				t.Fatal("expected non-nil error after write failure")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("ServeConn deadlocked after writer failure with full writeCh")
		}
	})
}

func TestRpcHelloEngineVersion(t *testing.T) {
	srvDefault, _, _ := newTestServer(t, nil)
	defaultResp := srvDefault.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-hello-default",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion, ClientName: "test"},
				},
			},
		},
	})
	if got := defaultResp.GetResponse().GetHello().GetEngineVersion(); got != rpc.EngineVersion {
		t.Fatalf("default Hello EngineVersion=%q, want %q", got, rpc.EngineVersion)
	}

	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()
	fake := libxray.NewFakeAdapter()
	actor, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithLibXray(fake))
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	srvCustom := rpc.NewServer(actor, rpc.WithLibXray(fake), rpc.WithEngineVersion("2.3.4-daemon"))
	defer srvCustom.Close()
	customResp := srvCustom.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-hello-custom",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion, ClientName: "test"},
				},
			},
		},
	})
	if got := customResp.GetResponse().GetHello().GetEngineVersion(); got != "2.3.4-daemon" {
		t.Fatalf("custom Hello EngineVersion=%q, want %q", got, "2.3.4-daemon")
	}

	srvBlank := rpc.NewServer(actor, rpc.WithLibXray(fake), rpc.WithEngineVersion("   "))
	defer srvBlank.Close()
	blankResp := srvBlank.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-hello-blank",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion, ClientName: "test"},
				},
			},
		},
	})
	if got := blankResp.GetResponse().GetHello().GetEngineVersion(); got != rpc.EngineVersion {
		t.Fatalf("blank override Hello EngineVersion=%q, want %q", got, rpc.EngineVersion)
	}
}
