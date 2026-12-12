//go:build windows

package zapret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"google.golang.org/protobuf/proto"
)

func TestUserListSizeLimitWithin256KiBFrame(t *testing.T) {
	zapDir := filepath.Join(t.TempDir(), "zapret")

	// Build a valid list just under MaxUserListBytes (~80 KiB) and verify it fits inside MaxFrameBytes.
	var okLines []string
	total := 0
	for i := 0; total < 80*1024; i++ {
		line := fmt.Sprintf("host-%05d.example.com", i)
		okLines = append(okLines, line)
		total += len(line) + 1
	}
	count, err := WriteUserList(zapDir, okLines)
	if err != nil {
		t.Fatalf("WriteUserList(80 KiB): %v", err)
	}
	if int(count) != len(okLines) {
		t.Fatalf("LineCount=%d, want %d", count, len(okLines))
	}

	gotLines, gotRaw, err := ReadUserList(zapDir)
	if err != nil {
		t.Fatalf("ReadUserList(80 KiB): %v", err)
	}
	wireEnv, err := proto.Marshal(&enginev1.EngineEnvelope{
		RequestId: "req-ok-80k",
		Body: &enginev1.EngineEnvelope_Response{
			Response: &enginev1.EngineResponse{
				Result: &enginev1.EngineResponse_ReadZapretUserList{
					ReadZapretUserList: &enginev1.ReadZapretUserListResponse{
						Lines:   gotLines,
						RawText: gotRaw,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("proto.Marshal: %v", err)
	}
	if uint32(len(wireEnv)) >= rpc.MaxFrameBytes {
		t.Fatalf("expected 80 KiB ReadZapretUserListResponse frame (%d) < MaxFrameBytes (%d)", len(wireEnv), rpc.MaxFrameBytes)
	}

	// Exceeding MaxUserListBytes on WriteUserList MUST fail with ErrUserListTooLarge
	// and map to ERROR_CODE_INVALID_ARGUMENT.
	var tooBig []string
	for sum := 0; sum <= MaxUserListBytes; {
		line := fmt.Sprintf("oversized-%05d.example.com", len(tooBig))
		tooBig = append(tooBig, line)
		sum += len(line) + 1
	}
	if _, err := WriteUserList(zapDir, tooBig); !errors.Is(err, ErrUserListTooLarge) {
		t.Fatalf("expected ErrUserListTooLarge on oversized WriteUserList, got %v", err)
	}
	mgr, err := NewManager(Config{
		DataDir:   filepath.Join(t.TempDir(), "data"),
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	writeResp := mgr.HandleWriteZapretUserList(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_WriteZapretUserList{
			WriteZapretUserList: &enginev1.WriteZapretUserListRequest{Lines: tooBig},
		},
	})
	if writeResp.GetError() == nil || writeResp.GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected ERROR_CODE_INVALID_ARGUMENT for oversized WriteZapretUserList, got %+v", writeResp)
	}

	// Oversized file on disk MUST return ErrUserListTooLarge from ReadUserList and RpcError from handler.
	listPath := filepath.Join(zapDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath))
	if err := os.WriteFile(listPath, []byte(strings.Repeat("a.b\n", (MaxUserListBytes/4)+100)), 0o644); err != nil {
		t.Fatalf("write oversized disk list: %v", err)
	}
	if _, _, err := ReadUserList(zapDir); !errors.Is(err, ErrUserListTooLarge) {
		t.Fatalf("expected ErrUserListTooLarge on oversized disk file, got %v", err)
	}
	readResp := mgr.HandleReadZapretUserList(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ReadZapretUserList{
			ReadZapretUserList: &enginev1.ReadZapretUserListRequest{},
		},
	})
	if readResp.GetError() == nil {
		t.Fatalf("expected RpcError when reading oversized list from disk, got %+v", readResp)
	}

	// Even a <96 KiB file made solely of blank lines whose repeated strings exceed frame budget must be caught.
	if err := os.WriteFile(listPath, []byte(strings.Repeat("\n", MaxUserListBytes-100)), 0o644); err != nil {
		t.Fatalf("write newline-heavy disk list: %v", err)
	}
	if _, _, err := ReadUserList(zapDir); !errors.Is(err, ErrUserListTooLarge) {
		t.Fatalf("expected ErrUserListTooLarge for frame-exceeding blank lines, got %v", err)
	}
}

func TestAutoProbeCommitsActiveStrategyBeforeTerminalFinishedEvent(t *testing.T) {
	bus := rpc.NewEventBus(128, time.Now)
	sub, _, _ := bus.Subscribe(0, 128)
	defer bus.Unsubscribe(sub)

	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	batFiles := sampleV2BatFiles()
	batFiles["general (ALT7).bat"] = batFiles["general (ALT2).bat"]
	writeBatFilesToDir(t, zapretDir, batFiles)
	mgr, err := NewManager(Config{
		DataDir:         filepath.Join(tmp, "data"),
		ZapretDir:       zapretDir,
		Bus:             bus,
		StopOnFirstPass: true,
		StrategyProber: func(_ context.Context, strategyID string, _ []string) (StrategyProbeResult, error) {
			if strategyID == "general-alt7" {
				return StrategyProbeResult{Passed: true, LatencyMs: 11}, nil
			}
			return StrategyProbeResult{Passed: false, LatencyMs: 30}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	if initial := mgr.Status(context.Background()).GetActiveStrategyId(); initial != DefaultStrategyID {
		t.Fatalf("expected initial strategy %q, got %q", DefaultStrategyID, initial)
	}

	resp, err := mgr.StartAutoProbe(context.Background())
	if err != nil {
		t.Fatalf("StartAutoProbe: %v", err)
	}

	deadline := time.After(5 * time.Second)
	for {
		ev, ok := sub.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetOperationId() == resp.GetOperationId() && sp.GetFinished() {
				// Immediately query GetZapretStatus upon receiving finished=true without sleeping.
				stResp := mgr.HandleGetZapretStatus(context.Background(), &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_GetZapretStatus{
						GetZapretStatus: &enginev1.GetZapretStatusRequest{},
					},
				})
				gotID := stResp.GetGetZapretStatus().GetStatus().GetActiveStrategyId()
				if gotID != "general-alt7" {
					t.Fatalf("ActiveStrategyId not committed before StepProgressEvent(finished=true): got %q, want %q", gotID, "general-alt7")
				}
				// Verify persisted state on disk is already committed as well.
				rawState, rErr := os.ReadFile(mgr.stateFilePath())
				if rErr != nil {
					t.Fatalf("read zapret_state.json: %v", rErr)
				}
				var persisted persistedState
				if jErr := json.Unmarshal(rawState, &persisted); jErr != nil {
					t.Fatalf("unmarshal zapret_state.json: %v", jErr)
				}
				if persisted.ActiveStrategyID != "general-alt7" {
					t.Fatalf("zapret_state.json ActiveStrategyID=%q, want %q", persisted.ActiveStrategyID, "general-alt7")
				}
				return
			}
			continue
		}
		select {
		case <-sub.Notify():
		case <-deadline:
			t.Fatal("timed out waiting for finished StepProgressEvent")
		}
	}
}

func TestUserListPunycodeXrayPrefixRejectionAndPatcherConsistency(t *testing.T) {
	zapDir := filepath.Join(t.TempDir(), "zapret")
	listsDir := filepath.Join(zapDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(patcher.FlowsealListGeneralRelPath)), []byte("youtube.com\n"), 0o644); err != nil {
		t.Fatalf("write base list: %v", err)
	}

	// Valid inputs: punycode labels/domains, regular domains, IPv4, IPv4 CIDR, IPv6 CIDR, comments.
	validLines := []string{
		"# Punycode and Hybrid entries",
		"xn--p1ai",
		"sub.xn--d1acpjx3f.xn--p1ai",
		"discord.com",
		"198.51.100.7",
		"192.0.2.0/24",
		"2001:db8::/32",
	}
	n, err := WriteUserList(zapDir, validLines)
	if err != nil {
		t.Fatalf("WriteUserList(valid punycode + CIDR): %v", err)
	}
	if n != uint32(len(validLines)) {
		t.Fatalf("LineCount=%d, want %d", n, len(validLines))
	}

	// Negative inputs: CLI flags and Xray-only prefixes MUST be rejected.
	invalidLines := []string{
		"--dpi-desync=fake",
		"example.com --flag",
		"domain:youtube.com",
		"full:discord.com",
		"regexp:.*\\.ru",
		"geosite:category-gov-ru",
		"DOMAIN:upper.example",
	}
	for _, bad := range invalidLines {
		if _, err := ValidateAndSanitizeUserListLines([]string{bad}); !errors.Is(err, ErrInvalidUserListLine) {
			t.Fatalf("expected ErrInvalidUserListLine for %q, got %v", bad, err)
		}
	}

	// Verify consistency between daemon-windows/zapret and engine/patcher Hybrid direct-routing.
	rawCfg := `{
		"outbounds": [
			{
				"tag": "proxy-0",
				"protocol": "vless",
				"settings": {
					"vnext": [{"address": "203.0.113.1", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000009"}]}]
				}
			}
		]
	}`
	p := patcher.New(libxray.NewFakeAdapter())
	patched, err := p.Patch([]byte(rawCfg), patcher.PatchOptions{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("patcher.Patch(HYBRID): %v", err)
	}

	rules := patched.Config["routing"].(map[string]any)["rules"].([]any)
	var directDomains []string
	var directIPs []string
	for _, item := range rules {
		r := item.(map[string]any)
		if r["outboundTag"] != patcher.DefaultDirectTag {
			continue
		}
		if doms, ok := r["domain"].([]any); ok {
			for _, d := range doms {
				directDomains = append(directDomains, d.(string))
			}
		}
		if ips, ok := r["ip"].([]any); ok {
			for _, ip := range ips {
				directIPs = append(directIPs, ip.(string))
			}
		}
	}
	for _, wantDom := range []string{"domain:youtube.com", "domain:xn--p1ai", "domain:sub.xn--d1acpjx3f.xn--p1ai", "domain:discord.com"} {
		if !slices.Contains(directDomains, wantDom) {
			t.Fatalf("Hybrid direct domains missing %q: %v", wantDom, directDomains)
		}
	}
	for _, wantIP := range []string{"198.51.100.7", "192.0.2.0/24", "2001:db8::/32"} {
		if !slices.Contains(directIPs, wantIP) {
			t.Fatalf("Hybrid direct IPs missing %q: %v", wantIP, directIPs)
		}
	}
}

func TestWriteUserListRestartsRunningWinwsPreservingStrategyAndGameFilter(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws.exe"), []byte("MZ-dummy"), 0o755); err != nil {
		t.Fatalf("write dummy winws.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV1BatFiles())

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	job, err := runner.NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	t.Setenv("GO_WANT_WINWS_HELPER", "1")
	var builtArgs [][]string
	mgr, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data"),
		ZapretDir:      zapretDir,
		ExecutablePath: exe,
		Job:            job,
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			realArgs, bErr := BuildWinwsArgs(nil, dir, strat, gf, im)
			if bErr != nil {
				return nil, bErr
			}
			builtArgs = append(builtArgs, realArgs)
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
		StrategyId:     "general-alt13",
		GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
	}); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}

	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatalf("StartForMode(ZAPRET): %v", err)
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws to be running before WriteUserList")
	}
	pidBefore := mgr.LastPID()

	res, err := mgr.WriteUserList(context.Background(), []string{"live-reloaded.example", "198.51.100.0/24"})
	if err != nil {
		t.Fatalf("WriteUserList while running: %v", err)
	}
	if res.GetLineCount() != 2 {
		t.Fatalf("LineCount=%d, want 2", res.GetLineCount())
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws to remain running after WriteUserList restart")
	}
	pidAfter := mgr.LastPID()
	if pidAfter <= 0 || pidAfter == pidBefore {
		t.Fatalf("expected winws PID to change on live WriteUserList restart (before=%d, after=%d)", pidBefore, pidAfter)
	}

	st := mgr.Status(context.Background())
	if st.GetActiveStrategyId() != "general-alt13" ||
		st.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE {
		t.Fatalf("strategy/GameFilter changed after WriteUserList restart: %+v", st)
	}
	if len(builtArgs) < 2 {
		t.Fatalf("expected ArgsBuilder called on restart, got %d calls", len(builtArgs))
	}
	lastBuilt := strings.Join(builtArgs[len(builtArgs)-1], " ")
	if !strings.Contains(lastBuilt, GameFilterRTMPSafeRange) || !strings.Contains(lastBuilt, "--dpi-desync=fake,hostfakesplit") {
		t.Fatalf("restarted winws args did not preserve strategy/GameFilter: %s", lastBuilt)
	}
}
