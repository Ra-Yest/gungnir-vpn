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
	"sync"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/zapret"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func buildCustomZip(t *testing.T, entries map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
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

func TestDaemonZapretDynamicCatalogSyncAcrossDiskChangesInstallUpdateRollback(t *testing.T) {
	v1Zip, v1SHA := buildCustomZip(t, map[string]string{
		"bin/winws.exe":                "MZ-v1",
		"general.bat":                  "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake\r\n",
		"general (ALT).bat":            "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake,fakedsplit\r\n",
		"general (MGTS).bat":           "@echo off\r\nstart \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake,multisplit\r\n",
		"lists/list-general.txt":       "youtube.com\n",
		"lists/list-exclude.txt":       "localhost\n",
		"lists/ipset-all.txt":          "198.51.100.0/24\n",
		"lists/ipset-exclude.txt":      "127.0.0.0/8\n",
		"lists/list-general-user.txt":  "",
		"lists/list-exclude-user.txt":  "",
		"lists/ipset-exclude-user.txt": "",
	})
	v2Zip, v2SHA := buildCustomZip(t, map[string]string{
		"bin/winws2.exe":               "MZ-v2",
		"lua/blobs.lua":                "-- blobs\n",
		"lua/zapret-lib.lua":           "-- lib\n",
		"lua/zapret-antidpi.lua":       "-- antidpi\n",
		"general.bat":                  "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443,%GameFilterTCP% --wf-udp-out=443,%GameFilterUDP% --lua-init=@\"%LUA%blobs.lua\" --name=\"Domain TLS\" --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --payload=tls_client_hello --lua-desync=multisplit:pos=1\r\n",
		"general (ALT).bat":            "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443,%GameFilterTCP% --wf-udp-out=443,%GameFilterUDP% --lua-init=@\"%LUA%blobs.lua\" --name=\"Domain TLS\" --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --payload=tls_client_hello --lua-desync=fakedsplit\r\n",
		"general (ALT14).bat":          "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443,%GameFilterTCP% --wf-udp-out=443,%GameFilterUDP% --lua-init=@\"%LUA%blobs.lua\" --name=\"Domain TLS\" --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --payload=tls_client_hello --lua-desync=multidisorder:pos=1,midsld\r\n",
		"lists/list-general.txt":       "youtube.com\n",
		"lists/list-exclude.txt":       "localhost\n",
		"lists/ipset-all.txt":          "198.51.100.0/24\n",
		"lists/ipset-exclude.txt":      "127.0.0.0/8\n",
		"lists/list-general-user.txt":  "",
		"lists/list-exclude-user.txt":  "",
		"lists/ipset-exclude-user.txt": "",
	})

	var (
		mu        sync.Mutex
		activeVer = "v1.10.4"
		activeZip = v1Zip
		activeSHA = v1SHA
	)
	pkgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		payload := activeZip
		mu.Unlock()
		_, _ = w.Write(payload)
	}))
	defer pkgSrv.Close()

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	zapretDir := filepath.Join(tmp, "zapret")
	pipeName := uniqueDaemonTestPipeName("dyn-zapret")

	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:                    pipeName,
		DataDir:                     filepath.Join(tmp, "data"),
		ExportDir:                   filepath.Join(tmp, "exports"),
		XrayBinPath:                 xrayPath,
		ZapretDir:                   zapretDir,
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
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}

	conn := startDaemonAndDial(t, d, pipeName)

	call := func(reqID string, req *enginev1.EngineRequest) *enginev1.EngineEnvelope {
		if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body:      &enginev1.EngineEnvelope_Request{Request: req},
		}); err != nil {
			t.Fatalf("WriteEnvelope(%s): %v", reqID, err)
		}
		resp, err := readResponseFor(conn, reqID)
		if err != nil {
			t.Fatalf("readResponseFor(%s): %v", reqID, err)
		}
		return resp
	}

	// 1. Empty ZapretDir: status has 0 strategies, ActiveStrategyId="", Validator rejects SetZapretConfig.
	stEmpty := call("req-st-empty", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetZapretStatus{GetZapretStatus: &enginev1.GetZapretStatusRequest{}},
	}).GetResponse().GetGetZapretStatus().GetStatus()
	if stEmpty.GetInstalled() || len(stEmpty.GetStrategies()) != 0 || stEmpty.GetActiveStrategyId() != "" {
		t.Fatalf("unexpected empty ZapretStatus: %+v", stEmpty)
	}
	errEmpty := call("req-cfg-empty", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-alt"},
		},
	}).GetResponse().GetError()
	if errEmpty == nil || errEmpty.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT when catalog empty, got %+v", errEmpty)
	}

	// 2. Write .bat directly on disk while daemon is running; Validator MUST sync before validating SetZapretConfig.
	if err := os.MkdirAll(filepath.Join(zapretDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	_ = os.WriteFile(filepath.Join(zapretDir, "bin", "winws2.exe"), []byte("MZ-v2"), 0o755)
	_ = os.WriteFile(filepath.Join(zapretDir, "general.bat"), []byte("@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443 --wf-udp-out=443 --name=\"TLS\" --filter-tcp=80,443 --payload=tls_client_hello --lua-desync=multisplit:pos=1\r\n"), 0o644)
	_ = os.WriteFile(filepath.Join(zapretDir, "general (ALT14).bat"), []byte("@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443 --wf-udp-out=443 --name=\"TLS\" --filter-tcp=80,443 --payload=tls_client_hello --lua-desync=fakedsplit\r\n"), 0o644)

	cfgDisk := call("req-cfg-disk-alt14", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{
				StrategyId:     "general-alt14",
				GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL,
				IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
			},
		},
	})
	if cfgDisk.GetResponse().GetError() != nil || cfgDisk.GetResponse().GetSetZapretConfig().GetStatus().GetActiveStrategyId() != "general-alt14" {
		t.Fatalf("expected dynamic disk sync to accept general-alt14, got %+v", cfgDisk)
	}

	// Delete general (ALT14).bat on disk: Validator immediately rejects general-alt14 and status falls back to general.
	if err := os.Remove(filepath.Join(zapretDir, "general (ALT14).bat")); err != nil {
		t.Fatalf("remove ALT14 bat: %v", err)
	}
	errRemoved := call("req-cfg-disk-removed", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-alt14"},
		},
	}).GetResponse().GetError()
	if errRemoved == nil || errRemoved.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected deleted strategy general-alt14 to be rejected by Validator, got %+v", errRemoved)
	}
	stAfterDel := call("req-st-after-del", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetZapretStatus{GetZapretStatus: &enginev1.GetZapretStatusRequest{}},
	}).GetResponse().GetGetZapretStatus().GetStatus()
	if stAfterDel.GetActiveStrategyId() != "general" ||
		stAfterDel.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL ||
		stAfterDel.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("expected fallback to general preserving modes, got %+v", stAfterDel)
	}

	// 3. Install v1 (with general-mgts) and select general-mgts.
	inst1 := call("req-inst-v1", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_InstallOrUpdateZapret{InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{Force: true}},
	}).GetResponse().GetInstallOrUpdateZapret().GetStatus()
	if !inst1.GetInstalled() || inst1.GetVersion() != "v1.10.4" {
		t.Fatalf("unexpected v1 install status: %+v", inst1)
	}
	cfgMgts := call("req-cfg-mgts", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-mgts"},
		},
	})
	if cfgMgts.GetResponse().GetError() != nil || cfgMgts.GetResponse().GetSetZapretConfig().GetStatus().GetActiveStrategyId() != "general-mgts" {
		t.Fatalf("expected general-mgts accepted in v1, got %+v", cfgMgts)
	}

	// 4. Update to v2 (removes general-mgts, adds general-alt14): ActiveStrategyId reconciles to general-alt, modes preserved.
	mu.Lock()
	activeVer = "2.0.0"
	activeZip = v2Zip
	activeSHA = v2SHA
	mu.Unlock()
	upd2 := call("req-upd-v2", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_InstallOrUpdateZapret{InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretRequest{}},
	}).GetResponse().GetInstallOrUpdateZapret().GetStatus()
	if upd2.GetActiveStrategyId() != "general-alt" ||
		upd2.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL ||
		upd2.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("expected ActiveStrategyId fallback to general-alt preserving modes on v2 update, got %+v", upd2)
	}
	var v2IDs []string
	for _, s := range upd2.GetStrategies() {
		v2IDs = append(v2IDs, s.GetId())
	}
	if !slices.Equal(v2IDs, []string{"general", "general-alt", "general-alt14"}) {
		t.Fatalf("unexpected v2 strategy list: %v", v2IDs)
	}
	if errMgts := call("req-v2-mgts-bad", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-mgts"},
		},
	}).GetResponse().GetError(); errMgts == nil {
		t.Fatal("expected v2 validator to reject removed general-mgts")
	}
	if okAlt14 := call("req-v2-alt14-ok", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-alt14"},
		},
	}); okAlt14.GetResponse().GetError() != nil {
		t.Fatalf("expected v2 validator to accept general-alt14, got %+v", okAlt14)
	}

	// 5. Rollback to v1: ActiveStrategyId falls back from general-alt14 to general-alt, validator restores general-mgts & rejects general-alt14.
	rb := call("req-rb-v1", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_RollbackZapret{RollbackZapret: &enginev1.RollbackZapretRequest{}},
	}).GetResponse().GetRollbackZapret().GetStatus()
	if rb.GetVersion() != "v1.10.4" || rb.GetActiveStrategyId() != "general-alt" ||
		rb.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL ||
		rb.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("unexpected rollback status: %+v", rb)
	}
	if errAlt14 := call("req-rb-alt14-bad", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-alt14"},
		},
	}).GetResponse().GetError(); errAlt14 == nil {
		t.Fatal("expected rollback validator to reject general-alt14")
	}
	if okMgts := call("req-rb-mgts-ok", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigRequest{StrategyId: "general-mgts"},
		},
	}); okMgts.GetResponse().GetError() != nil {
		t.Fatalf("expected rollback validator to accept general-mgts, got %+v", okMgts)
	}
}
