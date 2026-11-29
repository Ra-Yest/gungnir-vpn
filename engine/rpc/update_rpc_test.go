package rpc_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/update"
)

func TestRpcCheckUpdateHandlerLifecycleAndErrors(t *testing.T) {
	installerBytes := []byte("MZ-gungnir-setup-1.2.0")
	sum := sha256.Sum256(installerBytes)
	validSHA := hex.EncodeToString(sum[:])

	var scenario atomic.Value
	scenario.Store("newer")

	var baseURL string
	srvHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json":
			switch scenario.Load().(string) {
			case "newer":
				_, _ = fmt.Fprintf(w, `{
					"version": "1.2.0",
					"changelog": "Performance improvements",
					"download_url": "%s/setup.exe",
					"sha256": %q,
					"published_at_unix": 1796000000
				}`, baseURL, validSHA)
			case "uptodate":
				_, _ = fmt.Fprintf(w, `{
					"version": %q,
					"changelog": "Current release",
					"download_url": "%s/setup.exe",
					"sha256": %q
				}`, rpc.EngineVersion, baseURL, validSHA)
			case "malformed":
				_, _ = w.Write([]byte(`{"version": "1.2.0", broken`))
			case "bad-sha":
				_, _ = fmt.Fprintf(w, `{
					"version": "1.2.0",
					"changelog": "Bad hash",
					"download_url": "%s/setup.exe",
					"sha256": "not-a-valid-sha256"
				}`, baseURL)
			}
		case "/setup.exe":
			_, _ = w.Write([]byte("tampered-installer-payload"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvHTTP.Close()
	baseURL = srvHTTP.URL

	checker, err := update.NewChecker(update.CheckerConfig{
		CurrentVersion:        rpc.EngineVersion,
		MetadataURL:           srvHTTP.URL + "/latest.json",
		HTTPClient:            srvHTTP.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("update.NewChecker: %v", err)
	}

	rpcSrv := rpc.NewServer(nil, rpc.WithUpdateChecker(checker))
	defer rpcSrv.Close()

	sendCheck := func(reqID string) *enginev1.EngineEnvelope {
		return rpcSrv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_CheckUpdate{
						CheckUpdate: &enginev1.CheckUpdateRequest{},
					},
				},
			},
		})
	}

	// 1. Newer release detection.
	respNew := sendCheck("req-upd-newer")
	if respNew.GetRequestId() != "req-upd-newer" {
		t.Fatalf("request_id mismatch: %q", respNew.GetRequestId())
	}
	if respNew.GetResponse().GetError() != nil {
		t.Fatalf("unexpected RPC error on newer release: %+v", respNew.GetResponse().GetError())
	}
	cu := respNew.GetResponse().GetCheckUpdate()
	if cu == nil || !cu.GetUpdateAvailable() || cu.GetLatestVersion() != "1.2.0" || cu.GetSha256() != validSHA {
		t.Fatalf("unexpected newer CheckUpdateResponse: %+v", cu)
	}

	// Verify DownloadAndVerify rejects tampered installer bytes even when metadata SHA was valid.
	if _, err := checker.DownloadAndVerify(context.Background(), update.ReleaseMetadata{
		Version:     cu.GetLatestVersion(),
		DownloadURL: cu.GetDownloadUrl(),
		SHA256:      cu.GetSha256(),
	}, t.TempDir()); err == nil {
		t.Fatal("expected DownloadAndVerify to fail on tampered installer bytes")
	}

	// 2. Up-to-date no-op (repeat-call idempotent).
	scenario.Store("uptodate")
	for i := 0; i < 2; i++ {
		reqID := fmt.Sprintf("req-upd-same-%d", i)
		respSame := sendCheck(reqID)
		if respSame.GetRequestId() != reqID {
			t.Fatalf("request_id mismatch: %q", respSame.GetRequestId())
		}
		cuSame := respSame.GetResponse().GetCheckUpdate()
		if cuSame == nil || cuSame.GetUpdateAvailable() || cuSame.GetCurrentVersion() != rpc.EngineVersion {
			t.Fatalf("expected up-to-date no-op, got %+v", respSame.GetResponse())
		}
	}

	// 3. Malformed JSON returns RpcError while preserving exact request_id.
	scenario.Store("malformed")
	respBadJSON := sendCheck("req-upd-malformed")
	if respBadJSON.GetRequestId() != "req-upd-malformed" {
		t.Fatalf("request_id mismatch: %q", respBadJSON.GetRequestId())
	}
	if respBadJSON.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on malformed JSON, got %+v", respBadJSON.GetResponse())
	}

	// 4. SHA-256 verification failure in metadata returns RpcError while preserving request_id.
	scenario.Store("bad-sha")
	respBadSHA := sendCheck("req-upd-bad-sha")
	if respBadSHA.GetRequestId() != "req-upd-bad-sha" {
		t.Fatalf("request_id mismatch: %q", respBadSHA.GetRequestId())
	}
	if respBadSHA.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on invalid SHA-256 metadata, got %+v", respBadSHA.GetResponse())
	}

	// 5. Nil CheckUpdate body returns INVALID_ARGUMENT preserving request_id.
	respNil := rpcSrv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-upd-nil",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CheckUpdate{CheckUpdate: nil},
			},
		},
	})
	if respNil.GetRequestId() != "req-upd-nil" || respNil.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for nil CheckUpdate, got %+v", respNil)
	}
}
