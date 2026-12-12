//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/zapret"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func buildDaemonZapretZip(t *testing.T, marker string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entries := map[string]string{
		"bin/winws.exe":                "MZ-winws-" + marker,
		"general.bat":                  "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake,multisplit\r\n",
		"general (ALT).bat":            "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake,fakedsplit\r\n",
		"general (ALT13).bat":          "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake,hostfakesplit\r\n",
		"lists/list-general.txt":       "youtube.com\ndiscord.com\n",
		"lists/list-exclude.txt":       "localhost\n",
		"lists/ipset-all.txt":          "198.51.100.0/24\n",
		"lists/ipset-exclude.txt":      "127.0.0.0/8\n",
		"lists/list-general-user.txt":  "",
		"lists/list-exclude-user.txt":  "",
		"lists/ipset-exclude-user.txt": "",
	}
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip.Create(%s): %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip.Write(%s): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip.Close: %v", err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func TestDaemonZapretPipeRPCsAndAutoProbeCancel(t *testing.T) {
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

	pipeName := uniqueDaemonTestPipeName("t18a")
	step2Entered := make(chan struct{})
	var step2Once sync.Once

	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:                    pipeName,
		DataDir:                     filepath.Join(tmp, "data"),
		ExportDir:                   filepath.Join(tmp, "exports"),
		XrayBinPath:                 xrayPath,
		ZapretDir:                   filepath.Join(tmp, "zapret"),
		RecoveryRunner:              &mockCmdRunner{},
		InterfaceExists:             func(context.Context, string) (bool, error) { return false, nil },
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
		ZapretStrategyProber: func(ctx context.Context, strategyID string, _ []string) (zapret.StrategyProbeResult, error) {
			if strategyID == "general" {
				return zapret.StrategyProbeResult{Passed: false, LatencyMs: 10}, nil
			}
			step2Once.Do(func() { close(step2Entered) })
			<-ctx.Done()
			return zapret.StrategyProbeResult{Passed: false}, ctx.Err()
		},
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}

	conn := startDaemonAndDial(t, d, pipeName)

	// Subscribe to events.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-sub-z1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SubscribeEvents{
					SubscribeEvents: &enginev1.SubscribeEventsRequest{LastSeenSeq: 0},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(SubscribeEvents): %v", err)
	}
	if _, err := readResponseFor(conn, "req-sub-z1"); err != nil {
		t.Fatalf("SubscribeEvents resp: %v", err)
	}

	// 1. Install v1.10.4 via RPC.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-install-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_InstallOrUpdateZapret{
					InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{Force: false},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(InstallOrUpdateZapret): %v", err)
	}
	inst1, err := readResponseFor(conn, "req-z-install-1")
	if err != nil {
		t.Fatalf("readResponseFor(install 1): %v", err)
	}
	if !inst1.GetResponse().GetInstallOrUpdateZapret().GetStatus().GetInstalled() {
		t.Fatalf("expected Installed=true, got %+v", inst1)
	}

	// 2. Write & Read user list via RPC (and reject invalid traversal input preserving request_id).
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-write-bad",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{`..\..\Windows\System32\cmd.exe`},
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(bad user list): %v", err)
	}
	badWrite, err := readResponseFor(conn, "req-z-write-bad")
	if err != nil || badWrite.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for traversal in user list, got %+v err=%v", badWrite, err)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-write-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{"custom-yt.example", "192.0.2.0/24"},
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(WriteZapretUserList): %v", err)
	}
	okWrite, err := readResponseFor(conn, "req-z-write-ok")
	if err != nil || okWrite.GetResponse().GetWriteZapretUserList().GetLineCount() != 2 {
		t.Fatalf("unexpected WriteZapretUserList resp: %+v err=%v", okWrite, err)
	}

	// 3. SetZapretConfig with ALT13 & RTMP-safe GameFilter, plus negative raw CLI rejection.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-cfg-bad",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetZapretConfig{
					SetZapretConfig: &enginev1.SetZapretConfigRequest{
						StrategyId: "--dpi-desync=fake",
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(SetZapretConfig bad): %v", err)
	}
	badCfg, err := readResponseFor(conn, "req-z-cfg-bad")
	if err != nil || badCfg.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for raw CLI flag, got %+v err=%v", badCfg, err)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-cfg-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetZapretConfig{
					SetZapretConfig: &enginev1.SetZapretConfigRequest{
						StrategyId:     "general-alt13",
						GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
						IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
					},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(SetZapretConfig ok): %v", err)
	}
	okCfg, err := readResponseFor(conn, "req-z-cfg-ok")
	if err != nil || okCfg.GetResponse().GetSetZapretConfig().GetStatus().GetActiveStrategyId() != "general-alt13" {
		t.Fatalf("unexpected SetZapretConfig resp: %+v err=%v", okCfg, err)
	}

	// 4. Update to v1.10.5 and Rollback back to v1.10.4, preserving user list.
	mu.Lock()
	activeVer = "v1.10.5"
	activeZip = zipV2
	activeSHA = shaV2
	mu.Unlock()

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-update-2",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_InstallOrUpdateZapret{
					InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{Force: false},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(update v1.10.5): %v", err)
	}
	updResp, err := readResponseFor(conn, "req-z-update-2")
	if err != nil || updResp.GetResponse().GetInstallOrUpdateZapret().GetStatus().GetVersion() != "v1.10.5" {
		t.Fatalf("unexpected update resp: %+v err=%v", updResp, err)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-rb",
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
	rbResp, err := readResponseFor(conn, "req-z-rb")
	if err != nil || rbResp.GetResponse().GetRollbackZapret().GetStatus().GetVersion() != "v1.10.4" {
		t.Fatalf("unexpected RollbackZapret resp: %+v err=%v", rbResp, err)
	}

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-read-list",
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
	rlResp, err := readResponseFor(conn, "req-z-read-list")
	if err != nil || !slices.Contains(rlResp.GetResponse().GetReadZapretUserList().GetLines(), "custom-yt.example") {
		t.Fatalf("user list not preserved after update+rollback: %+v err=%v", rlResp, err)
	}

	// 5. Verify GetSnapshot includes wired ZapretStatus.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-snap",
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
	snapResp, err := readResponseFor(conn, "req-z-snap")
	if err != nil {
		t.Fatalf("GetSnapshot resp: %v", err)
	}
	snapZap := snapResp.GetResponse().GetGetSnapshot().GetZapret()
	if snapZap == nil || !snapZap.GetInstalled() || snapZap.GetActiveStrategyId() != "general-alt13" {
		t.Fatalf("unexpected ZapretStatus in GetSnapshot: %+v", snapZap)
	}

	// 6. StartZapretAutoProbe -> CancelStepOperation over pipe -> observe cancelled StepProgressEvent.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-probe-start",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_StartZapretAutoProbe{
					StartZapretAutoProbe: &enginev1.StartZapretAutoProbeRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(StartZapretAutoProbe): %v", err)
	}
	probeStartResp, err := readResponseFor(conn, "req-z-probe-start")
	if err != nil {
		t.Fatalf("StartZapretAutoProbe resp: %v", err)
	}
	opID := probeStartResp.GetResponse().GetStartZapretAutoProbe().GetOperationId()
	if !strings.HasPrefix(opID, "zapret-probe-") {
		t.Fatalf("unexpected auto-probe operation_id %q", opID)
	}

	<-step2Entered
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-z-probe-cancel",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CancelStepOperation{
					CancelStepOperation: &enginev1.CancelStepOperationRequest{OperationId: opID},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(CancelStepOperation): %v", err)
	}

	var gotCancelResp, gotCancelEvent bool
	for i := 0; i < 64 && !(gotCancelResp && gotCancelEvent); i++ {
		env, rErr := rpc.ReadEnvelope(conn)
		if rErr != nil {
			t.Fatalf("ReadEnvelope(probe cancel loop): %v", rErr)
		}
		if env.GetRequestId() == "req-z-probe-cancel" && env.GetResponse().GetCancelStepOperation().GetCancelled() {
			gotCancelResp = true
		}
		if sp := env.GetEvent().GetStepProgress(); sp != nil &&
			sp.GetOperationId() == opID &&
			sp.GetTaskKind() == enginev1.StepTaskKind_STEP_TASK_KIND_ZAPRET_AUTO_PROBE &&
			sp.GetCancelled() &&
			sp.GetFinished() {
			gotCancelEvent = true
		}
	}
	if !gotCancelResp || !gotCancelEvent {
		t.Fatalf("expected CancelStepOperation=true and cancelled StepProgressEvent, got resp=%v ev=%v", gotCancelResp, gotCancelEvent)
	}
}
