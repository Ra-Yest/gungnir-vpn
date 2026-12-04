package rpc_test

import (
	"context"
	"net"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestServeStreamDoesNotHeadOfLineBlockOnSlowHandler(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)

	slowStarted := make(chan struct{})
	releaseSlow := make(chan struct{})
	srv.RegisterHandler(rpc.MethodExportDiagnostics, func(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
		close(slowStarted)
		select {
		case <-releaseSlow:
		case <-ctx.Done():
			return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_CANCELLED, ctx.Err().Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_ExportDiagnostics{
				ExportDiagnostics: &enginev1.ExportDiagnosticsResponse{
					OutputPath:    "ok.json",
					SecretsMasked: true,
				},
			},
		}
	})

	serverConn, clientConn := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.ServeConn(ctx, serverConn)
	}()
	defer func() {
		_ = clientConn.Close()
		cancel()
		<-serveDone
	}()

	// 1. Send slow ExportDiagnostics request first.
	if err := rpc.WriteEnvelope(clientConn, &enginev1.EngineEnvelope{
		RequestId: "req-slow-export",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ExportDiagnostics{
					ExportDiagnostics: &enginev1.ExportDiagnosticsRequest{IncludeLogs: true},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(slow): %v", err)
	}

	select {
	case <-slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slow handler to start")
	}

	// 2. While slow request is blocked, send fast Hello on the SAME pipe.
	if err := rpc.WriteEnvelope(clientConn, &enginev1.EngineEnvelope{
		RequestId: "req-fast-hello",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(fast): %v", err)
	}

	fastEnv, err := rpc.ReadEnvelope(clientConn)
	if err != nil {
		t.Fatalf("ReadEnvelope(fast): %v", err)
	}
	if fastEnv.GetRequestId() != "req-fast-hello" || fastEnv.GetResponse().GetHello() == nil {
		t.Fatalf("expected fast Hello response before slow handler finishes, got %+v", fastEnv)
	}

	// 3. Unblock slow request and verify its response arrives with exact request_id.
	close(releaseSlow)
	slowEnv, err := rpc.ReadEnvelope(clientConn)
	if err != nil {
		t.Fatalf("ReadEnvelope(slow): %v", err)
	}
	if slowEnv.GetRequestId() != "req-slow-export" || slowEnv.GetResponse().GetExportDiagnostics().GetOutputPath() != "ok.json" {
		t.Fatalf("unexpected slow response: %+v", slowEnv)
	}
}
