//go:build windows

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/ipc"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/zapret"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestDaemonSeamAuditT18aPrewarmInvalidationAndOversizedUserListRPC(t *testing.T) {
	zipV1, shaV1 := buildDaemonZapretZip(t, "v1.10.4")
	zipV2, shaV2 := buildDaemonZapretZip(t, "v1.10.5")

	var (
		mu        sync.Mutex
		activeVer = "v1.10.4"
		activeZip = zipV1
		activeSHA = shaV1
	)
	pkgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		data := activeZip
		mu.Unlock()
		_, _ = w.Write(data)
	}))
	defer pkgSrv.Close()

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	zapretDir := filepath.Join(tmp, "zapret")
	pipeName := fmt.Sprintf(`\\.\pipe\gungnir-daemon-audit-%d-%d`, os.Getpid(), time.Now().UnixNano())

	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:                    pipeName,
		DataDir:                     filepath.Join(tmp, "data"),
		ExportDir:                   filepath.Join(tmp, "exports"),
		XrayBinPath:                 xrayPath,
		ZapretDir:                   zapretDir,
		ZapretHTTPClient:            pkgSrv.Client(),
		ZapretAllowInsecureTestURLs: true,
		ZapretReleaseResolver: func(context.Context) (zapret.ReleaseAsset, error) {
			mu.Lock()
			defer mu.Unlock()
			return zapret.ReleaseAsset{
				Version:     activeVer,
				DownloadURL: pkgSrv.URL + "/zapret.zip",
				SHA256:      activeSHA,
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}

	runCtx, runCancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- d.svcHandler.Run(runCtx, true)
	}()
	defer func() {
		runCancel()
		<-runDone
	}()

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	var conn ioReadWriteCloser
	for {
		c, derr := ipc.DialPipe(dialCtx, pipeName)
		if derr == nil {
			conn = c
			break
		}
		if dialCtx.Err() != nil {
			t.Fatalf("DialPipe(%s): %v", pipeName, derr)
		}
		time.Sleep(15 * time.Millisecond)
	}
	defer func() { _ = conn.Close() }()

	seedPrewarm := func(key string) {
		d.Actor().PrewarmCache().Put(&orchestrator.PrewarmedArtifact{
			Key:     key,
			EntryID: "srv-1",
		})
		if d.Actor().PrewarmCache().Len() == 0 {
			t.Fatal("failed to seed PrewarmCache")
		}
	}

	// 1. InstallOrUpdateZapret MUST invalidate PrewarmCache.
	seedPrewarm("seed-install")
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-inst-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_InstallOrUpdateZapret{
					InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(InstallOrUpdateZapret): %v", err)
	}
	if resp, err := readResponseFor(conn, "req-audit-inst-1"); err != nil || resp.GetResponse().GetError() != nil {
		t.Fatalf("InstallOrUpdateZapret failed: %+v err=%v", resp, err)
	}
	if got := d.Actor().PrewarmCache().Len(); got != 0 {
		t.Fatalf("expected PrewarmCache cleared after InstallOrUpdateZapret, got %d", got)
	}

	// 2. WriteZapretUserList MUST invalidate PrewarmCache.
	seedPrewarm("seed-write-list")
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-write-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{"xn--p1ai", "192.0.2.0/24"},
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(WriteZapretUserList): %v", err)
	}
	if resp, err := readResponseFor(conn, "req-audit-write-ok"); err != nil || resp.GetResponse().GetError() != nil {
		t.Fatalf("WriteZapretUserList failed: %+v err=%v", resp, err)
	}
	if got := d.Actor().PrewarmCache().Len(); got != 0 {
		t.Fatalf("expected PrewarmCache cleared after WriteZapretUserList, got %d", got)
	}

	// 3. Update to v1.10.5 then RollbackZapret MUST invalidate PrewarmCache.
	mu.Lock()
	activeVer = "v1.10.5"
	activeZip = zipV2
	activeSHA = shaV2
	mu.Unlock()
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-upd-2",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_InstallOrUpdateZapret{
					InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(update): %v", err)
	}
	if _, err := readResponseFor(conn, "req-audit-upd-2"); err != nil {
		t.Fatalf("update resp: %v", err)
	}

	seedPrewarm("seed-rollback")
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-rb",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_RollbackZapret{
					RollbackZapret: &enginev1.RollbackZapretRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(RollbackZapret): %v", err)
	}
	if resp, err := readResponseFor(conn, "req-audit-rb"); err != nil || resp.GetResponse().GetError() != nil {
		t.Fatalf("RollbackZapret failed: %+v err=%v", resp, err)
	}
	if got := d.Actor().PrewarmCache().Len(); got != 0 {
		t.Fatalf("expected PrewarmCache cleared after RollbackZapret, got %d", got)
	}

	// 4. WIRE-1: Oversized list on disk must return RpcError without breaking the Named Pipe.
	userListPath := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath))
	if err := os.WriteFile(userListPath, []byte(strings.Repeat("a.b\n", (zapret.MaxUserListBytes/4)+50)), 0o644); err != nil {
		t.Fatalf("write oversized disk list: %v", err)
	}
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-read-oversized",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_ReadZapretUserList{
					ReadZapretUserList: &enginev1.ReadZapretUserListRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(ReadZapretUserList): %v", err)
	}
	oversizedResp, err := readResponseFor(conn, "req-audit-read-oversized")
	if err != nil || oversizedResp.GetResponse().GetError() == nil {
		t.Fatalf("expected RpcError for oversized ReadZapretUserList over pipe, got %+v err=%v", oversizedResp, err)
	}

	// Pipe must remain healthy for subsequent RPCs.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-audit-snap-after",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetSnapshot{
					GetSnapshot: &enginev1.GetSnapshotRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(GetSnapshot): %v", err)
	}
	if snapResp, err := readResponseFor(conn, "req-audit-snap-after"); err != nil || snapResp.GetResponse().GetGetSnapshot() == nil {
		t.Fatalf("expected healthy GetSnapshot after oversized ReadZapretUserList error, got %+v err=%v", snapResp, err)
	}
}
