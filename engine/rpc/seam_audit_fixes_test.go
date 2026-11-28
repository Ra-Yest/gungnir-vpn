package rpc_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestRpcDirectPlain404AndInputValidation(t *testing.T) {
	var return404 atomic.Bool
	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", "Wed, 25 Nov 2026 12:00:00 GMT")
		if return404.Load() {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("Not Found"))
			return
		}
		w.Header().Set("Profile-Title", "RpcSeamSub")
		_, _ = w.Write([]byte(rpcTestSubBody))
	}))
	defer subSrv.Close()

	srv, _, _ := newTestServer(t, nil)
	ctx := context.Background()

	// Seed valid subscription, then flip server to plain HTTP 404 without x-hwid-*.
	addEnv := srv.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "req-seed-200",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_AddSubscription{
					AddSubscription: &enginev1.AddSubscriptionRequest{Url: subSrv.URL},
				},
			},
		},
	})
	addRes := addEnv.GetResponse().GetAddSubscription()
	if addRes == nil || len(addRes.GetServers()) != 1 {
		t.Fatalf("expected seeded AddSubscription, got %+v", addEnv.GetResponse())
	}
	subID := addRes.GetSubscription().GetId()

	return404.Store(true)
	refEnv := srv.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "req-plain-404",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_RefreshSubscription{
					RefreshSubscription: &enginev1.RefreshSubscriptionRequest{SubscriptionId: subID, Force: true},
				},
			},
		},
	})
	if refEnv.GetRequestId() != "req-plain-404" {
		t.Fatalf("request_id mismatch: %q", refEnv.GetRequestId())
	}
	if refEnv.GetResponse().GetError() != nil {
		t.Fatalf("plain 404 must not return RpcError INTERNAL, got %+v", refEnv.GetResponse().GetError())
	}
	refRes := refEnv.GetResponse().GetRefreshSubscription()
	if refRes == nil || refRes.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL {
		t.Fatalf("expected REASON_CODE_SUB_FETCH_FAIL, got %+v", refRes)
	}
	if refRes.GetSubscription().GetHwid().GetLastHttpStatus() != http.StatusNotFound {
		t.Fatalf("expected last_http_status=404, got %d", refRes.GetSubscription().GetHwid().GetLastHttpStatus())
	}

	// Direct rpc.Server validation cases must preserve request_id and return INVALID_ARGUMENT.
	badMTU := orchestrator.DefaultSettings()
	badMTU.Mtu = 9001
	badDNS := orchestrator.DefaultSettings()
	badDNS.BootstrapDns = "--bad-flag"

	cases := []struct {
		reqID string
		req   *enginev1.EngineRequest
	}{
		{
			reqID: "req-empty-sub-url",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_AddSubscription{
					AddSubscription: &enginev1.AddSubscriptionRequest{Url: ""},
				},
			},
		},
		{
			reqID: "req-empty-select-entry",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SelectServer{
					SelectServer: &enginev1.SelectServerRequest{EntryId: ""},
				},
			},
		},
		{
			reqID: "req-empty-fav-entry",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ToggleFavorite{
					ToggleFavorite: &enginev1.ToggleFavoriteRequest{EntryId: ""},
				},
			},
		},
		{
			reqID: "req-nil-settings",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{Settings: nil},
				},
			},
		},
		{
			reqID: "req-bad-mtu",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{Settings: badMTU},
				},
			},
		},
		{
			reqID: "req-bad-dns",
			req: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{Settings: badDNS},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.reqID, func(t *testing.T) {
			respEnv := srv.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: tc.reqID,
				Body:      &enginev1.EngineEnvelope_Request{Request: tc.req},
			})
			if respEnv.GetRequestId() != tc.reqID {
				t.Fatalf("request_id mismatch: got %q, want %q", respEnv.GetRequestId(), tc.reqID)
			}
			rpcErr := respEnv.GetResponse().GetError()
			if rpcErr == nil || rpcErr.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
				t.Fatalf("expected ERROR_CODE_INVALID_ARGUMENT, got %+v", respEnv.GetResponse())
			}
		})
	}
}
