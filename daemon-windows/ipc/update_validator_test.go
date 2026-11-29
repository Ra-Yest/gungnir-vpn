//go:build windows

package ipc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/update"
)

func TestValidatorAndPipeServerCheckUpdateRPC(t *testing.T) {
	v := NewValidator(nil)
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-val-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CheckUpdate{
					CheckUpdate: &enginev1.CheckUpdateRequest{IncludePrerelease: true},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected valid CheckUpdate envelope to pass, got %+v", errEnv)
	}

	errNil := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-val-nil",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CheckUpdate{CheckUpdate: nil},
			},
		},
	})
	if errNil == nil || errNil.GetRequestId() != "req-val-nil" || errNil.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT preserving request_id for nil CheckUpdate, got %+v", errNil)
	}

	sum := sha256.Sum256([]byte("installer-v1.3.0"))
	goodSHA := hex.EncodeToString(sum[:])

	var mode atomic.Value
	mode.Store("newer")

	var baseURL string
	metaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode.Load().(string) {
		case "newer":
			_, _ = fmt.Fprintf(w, `{"version":"1.3.0","changelog":"IPC update","download_url":"%s/setup.exe","sha256":%q}`, baseURL, goodSHA)
		case "uptodate":
			_, _ = fmt.Fprintf(w, `{"version":"1.0.0","changelog":"Same","download_url":"%s/setup.exe","sha256":%q}`, baseURL, goodSHA)
		case "malformed":
			_, _ = w.Write([]byte(`{not-json`))
		case "bad-sha":
			_, _ = fmt.Fprintf(w, `{"version":"1.3.0","changelog":"Bad","download_url":"%s/setup.exe","sha256":"deadbeef"}`, baseURL)
		}
	}))
	defer metaSrv.Close()
	baseURL = metaSrv.URL

	checker, err := update.NewChecker(update.CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           metaSrv.URL,
		HTTPClient:            metaSrv.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("update.NewChecker: %v", err)
	}

	rpcSrv := rpc.NewServer(nil, rpc.WithUpdateChecker(checker))
	defer rpcSrv.Close()

	pipeName := fmt.Sprintf(`\\.\pipe\gungnir-ipc-upd-%d-%d`, os.Getpid(), time.Now().UnixNano())
	srv, err := NewPipeServer(PipeServerConfig{
		PipeName:  pipeName,
		RPCServer: rpcSrv,
		Validator: v,
		PeerPolicy: PeerPolicy{
			RequireInteractiveSession: true,
			AllowSameOwnerSessionZero: true,
		},
	})
	if err != nil {
		t.Fatalf("NewPipeServer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.Serve(ctx)
	}()
	defer func() {
		cancel()
		_ = srv.Close()
		<-serveDone
	}()

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	conn, err := DialPipe(dialCtx, pipeName)
	if err != nil {
		t.Fatalf("DialPipe: %v", err)
	}
	defer func() { _ = conn.Close() }()

	roundTrip := func(reqID string) *enginev1.EngineEnvelope {
		if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_CheckUpdate{
						CheckUpdate: &enginev1.CheckUpdateRequest{},
					},
				},
			},
		}); err != nil {
			t.Fatalf("WriteEnvelope(%s): %v", reqID, err)
		}
		resp, err := rpc.ReadEnvelope(conn)
		if err != nil {
			t.Fatalf("ReadEnvelope(%s): %v", reqID, err)
		}
		if resp.GetRequestId() != reqID {
			t.Fatalf("request_id mismatch: got %q, want %q", resp.GetRequestId(), reqID)
		}
		return resp
	}

	// Newer release.
	r1 := roundTrip("ipc-upd-1")
	if !r1.GetResponse().GetCheckUpdate().GetUpdateAvailable() || r1.GetResponse().GetCheckUpdate().GetLatestVersion() != "1.3.0" {
		t.Fatalf("expected newer release 1.3.0, got %+v", r1.GetResponse())
	}

	// Up-to-date no-op.
	mode.Store("uptodate")
	r2 := roundTrip("ipc-upd-2")
	if r2.GetResponse().GetError() != nil || r2.GetResponse().GetCheckUpdate().GetUpdateAvailable() {
		t.Fatalf("expected up-to-date no-op, got %+v", r2.GetResponse())
	}

	// Malformed JSON.
	mode.Store("malformed")
	r3 := roundTrip("ipc-upd-3")
	if r3.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on malformed JSON, got %+v", r3.GetResponse())
	}

	// SHA-256 verification failure.
	mode.Store("bad-sha")
	r4 := roundTrip("ipc-upd-4")
	if r4.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on invalid SHA-256, got %+v", r4.GetResponse())
	}
}
