//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/ipc"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/service"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/update"
)

var testPipeSeq atomic.Uint64

func uniqueDaemonTestPipeName(prefix string) string {
	return fmt.Sprintf(`\\.\pipe\gungnir-daemon-%s-%d-%d-%d`, prefix, os.Getpid(), time.Now().UnixNano(), testPipeSeq.Add(1))
}

func startDaemonAndDial(t *testing.T, d *Daemon, pipeName string) ioReadWriteCloser {
	t.Helper()
	runCtx, runCancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- d.svcHandler.Run(runCtx, true)
	}()

	readyCtx, readyCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer readyCancel()
	select {
	case <-d.Ready():
	case err := <-runDone:
		runCancel()
		t.Fatalf("daemon exited before ready: %v", err)
	case <-readyCtx.Done():
		runCancel()
		<-runDone
		t.Fatalf("timed out waiting for daemon readiness on %s", pipeName)
	}

	t.Cleanup(func() {
		runCancel()
		if err := <-runDone; err != nil {
			t.Errorf("daemon Run shutdown error: %v", err)
		}
	})

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	conn, err := ipc.DialPipe(dialCtx, pipeName)
	if err != nil {
		t.Fatalf("DialPipe(%s): %v", pipeName, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestDaemonUpdateCheckPipeRPCAndVerification(t *testing.T) {
	installerPayload := []byte("MZ-gungnir-installer-2.0.0")
	sum := sha256.Sum256(installerPayload)
	goodSHA := hex.EncodeToString(sum[:])

	var mode atomic.Value
	mode.Store("newer")

	var baseURL string
	metaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			switch mode.Load().(string) {
			case "newer":
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v2.0.0",
					"body": "Major v2 release",
					"published_at": "2026-12-01T00:00:00Z",
					"assets": [
						{"name": "GungnirVPN-Setup-2.0.0.exe", "browser_download_url": "%s/GungnirVPN-Setup-2.0.0.exe", "digest": "sha256:%s"}
					]
				}`, baseURL, goodSHA)
			case "uptodate":
				_, _ = fmt.Fprintf(w, `{"version":"%s","changelog":"Current","download_url":"%s/GungnirVPN-Setup-2.0.0.exe","sha256":%q}`, daemonVersion, baseURL, goodSHA)
			case "malformed":
				_, _ = w.Write([]byte(`[{"tag_name":`))
			case "bad-sha":
				_, _ = fmt.Fprintf(w, `{"version":"2.0.0","changelog":"Corrupt sha","download_url":"%s/GungnirVPN-Setup-2.0.0.exe","sha256":"bad-digest"}`, baseURL)
			}
		case "/GungnirVPN-Setup-2.0.0.exe":
			_, _ = w.Write([]byte("wrong-installer-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer metaSrv.Close()
	baseURL = metaSrv.URL

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	// Negative test: NewDaemon rejects insecure http UpdateMetadataURL when AllowInsecureTestURLs is false.
	if _, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:          fmt.Sprintf(`\\.\pipe\gungnir-daemon-badurl-%d`, os.Getpid()),
		DataDir:           filepath.Join(tmp, "badurl-data"),
		XrayBinPath:       xrayPath,
		UpdateMetadataURL: "http://example.invalid/latest.json",
	}); !errors.Is(err, update.ErrInsecureURL) {
		t.Fatalf("expected update.ErrInsecureURL, got %v", err)
	}

	pipeName := uniqueDaemonTestPipeName("t20")
	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:                    pipeName,
		DataDir:                     filepath.Join(tmp, "data"),
		ExportDir:                   filepath.Join(tmp, "exports"),
		XrayBinPath:                 xrayPath,
		RecoveryRunner:              &mockCmdRunner{},
		InterfaceExists:             func(context.Context, string) (bool, error) { return false, nil },
		UpdateMetadataURL:           metaSrv.URL + "/releases/latest",
		UpdateHTTPClient:            metaSrv.Client(),
		UpdateAllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}

	conn := startDaemonAndDial(t, d, pipeName)

	// 0. Hello returns daemonVersion rather than stale hardcoded engine version.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "daemon-hello-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{
						ProtocolVersion: rpc.ProtocolVersion,
						ClientName:      "daemon-test",
						ClientVersion:   daemonVersion,
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(Hello): %v", err)
	}
	helloEnv, err := rpc.ReadEnvelope(conn)
	if err != nil {
		t.Fatalf("ReadEnvelope(Hello): %v", err)
	}
	if helloEnv.GetRequestId() != "daemon-hello-1" {
		t.Fatalf("Hello request_id mismatch: got %q", helloEnv.GetRequestId())
	}
	if got := helloEnv.GetResponse().GetHello().GetEngineVersion(); got != daemonVersion {
		t.Fatalf("Hello EngineVersion=%q, want daemonVersion %q", got, daemonVersion)
	}

	callUpdate := func(reqID string) *enginev1.EngineEnvelope {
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

	// 1. Newer release detection.
	rNew := callUpdate("daemon-upd-newer")
	cu := rNew.GetResponse().GetCheckUpdate()
	if cu == nil || !cu.GetUpdateAvailable() || cu.GetLatestVersion() != "2.0.0" || cu.GetSha256() != goodSHA || cu.GetChangelog() != "Major v2 release" {
		t.Fatalf("unexpected newer CheckUpdate response: %+v", rNew.GetResponse())
	}

	// Verify daemon's underlying UpdateChecker rejects tampered installer payload SHA-256.
	checker, ok := d.UpdateChecker().(*update.Checker)
	if !ok {
		t.Fatalf("expected *update.Checker, got %T", d.UpdateChecker())
	}
	if _, err := checker.DownloadAndVerify(context.Background(), update.ReleaseMetadata{
		Version:     cu.GetLatestVersion(),
		DownloadURL: cu.GetDownloadUrl(),
		SHA256:      cu.GetSha256(),
	}, filepath.Join(tmp, "dl")); !errors.Is(err, update.ErrSHA256Mismatch) {
		t.Fatalf("expected ErrSHA256Mismatch on tampered download, got %v", err)
	}

	// 2. Up-to-date no-op (repeat-call idempotency).
	mode.Store("uptodate")
	for i := 0; i < 2; i++ {
		rSame := callUpdate(fmt.Sprintf("daemon-upd-same-%d", i))
		cuSame := rSame.GetResponse().GetCheckUpdate()
		if cuSame == nil || cuSame.GetUpdateAvailable() || cuSame.GetCurrentVersion() != daemonVersion {
			t.Fatalf("expected up-to-date no-op, got %+v", rSame.GetResponse())
		}
	}

	// 3. Malformed JSON.
	mode.Store("malformed")
	rBadJSON := callUpdate("daemon-upd-malformed")
	if rBadJSON.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on malformed JSON, got %+v", rBadJSON.GetResponse())
	}

	// 4. SHA-256 verification failure in metadata.
	mode.Store("bad-sha")
	rBadSHA := callUpdate("daemon-upd-badsha")
	if rBadSHA.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError on invalid SHA-256 metadata, got %+v", rBadSHA.GetResponse())
	}

	// 5. Verify installer service SDDL with standard-user start/stop rights parses cleanly via Win32.
	if _, err := service.ParseServiceSDDL("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;RPWPCCLCSWLOCRRC;;;IU)(A;;RPWPCCLCSWLOCRRC;;;BU)"); err != nil {
		t.Fatalf("ParseServiceSDDL(installer SDDL): %v", err)
	}
}
