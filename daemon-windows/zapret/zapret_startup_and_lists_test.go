//go:build windows

package zapret

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

func TestHelperWinwsCrashExit(t *testing.T) {
	if os.Getenv("GO_WANT_WINWS_CRASH_HELPER") != "1" {
		return
	}
	fmt.Fprintln(os.Stderr, "hostlists load failed. this is fatal.")
	os.Exit(1)
}

func TestStartForModeDetectsImmediateWinwsCrashAndPersistsLastError(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV2BatFiles())

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	job, err := runner.NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	t.Setenv("GO_WANT_WINWS_CRASH_HELPER", "1")
	mgr, err := NewManager(Config{
		DataDir:            filepath.Join(tmp, "data"),
		ZapretDir:          zapretDir,
		ExecutablePath:     exe,
		Job:                job,
		StartupGracePeriod: 600 * time.Millisecond,
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			if _, bErr := BuildWinwsArgs(nil, dir, strat, gf, im); bErr != nil {
				return nil, bErr
			}
			return []string{"-test.run=^TestHelperWinwsCrashExit$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	for _, mode := range []enginev1.ConnectionMode{
		enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
		enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
	} {
		err := mgr.StartForMode(context.Background(), mode, nil)
		if err == nil {
			t.Fatalf("expected StartForMode(%s) to fail on immediate winws crash", mode)
		}
		if !strings.Contains(err.Error(), "hostlists load failed") {
			t.Fatalf("expected stderr diagnostic in StartForMode(%s) error, got %v", mode, err)
		}
		if mgr.IsRunning() {
			t.Fatalf("expected IsRunning() == false after crash in mode %s", mode)
		}

		rawState, rErr := os.ReadFile(mgr.stateFilePath())
		if rErr != nil {
			t.Fatalf("read zapret_state.json: %v", rErr)
		}
		var st persistedState
		if jErr := json.Unmarshal(rawState, &st); jErr != nil {
			t.Fatalf("unmarshal zapret_state.json: %v", jErr)
		}
		if !strings.Contains(st.LastError, "hostlists load failed") {
			t.Fatalf("expected persisted LastError to contain crash detail, got %q", st.LastError)
		}
	}
}

func TestAutoProbeFailsFastOnWinwsStartupCrashWithoutCallingDirectProber(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV2BatFiles())

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	bus := rpc.NewEventBus(128, time.Now)
	sub, _, _ := bus.Subscribe(0, 128)
	defer bus.Unsubscribe(sub)

	var directProbeCalls int
	t.Setenv("GO_WANT_WINWS_CRASH_HELPER", "1")
	mgr, err := NewManager(Config{
		DataDir:            filepath.Join(tmp, "data"),
		ZapretDir:          zapretDir,
		ExecutablePath:     exe,
		Bus:                bus,
		StartupGracePeriod: 600 * time.Millisecond,
		DirectProber: watchdog.DirectProberFunc(func(context.Context) (bool, error) {
			directProbeCalls++
			return true, nil
		}),
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			if _, bErr := BuildWinwsArgs(nil, dir, strat, gf, im); bErr != nil {
				return nil, bErr
			}
			return []string{"-test.run=^TestHelperWinwsCrashExit$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	genSpec, ok := mgr.catalog.Lookup("general")
	if !ok {
		t.Fatal("missing general strategy from sampleV2BatFiles")
	}
	cat := NewStrategyCatalog([]StrategySpec{genSpec})
	mgr.mu.Lock()
	mgr.catalog = cat
	mgr.mu.Unlock()

	resp, err := mgr.StartAutoProbe(context.Background())
	if err != nil {
		t.Fatalf("StartAutoProbe: %v", err)
	}

	deadline := time.After(5 * time.Second)
	var terminal *enginev1.StepProgressEvent
	for terminal == nil {
		ev, ok := sub.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetOperationId() == resp.GetOperationId() && sp.GetFinished() {
				terminal = sp
				break
			}
			continue
		}
		select {
		case <-sub.Notify():
		case <-deadline:
			t.Fatal("timed out waiting for auto-probe step completion")
		}
	}

	if terminal.GetStatus() != enginev1.StepStatus_STEP_STATUS_FAILED {
		t.Fatalf("expected STEP_STATUS_FAILED on crashed winws, got %v", terminal.GetStatus())
	}
	if !strings.Contains(terminal.GetDetail(), "hostlists load failed") {
		t.Fatalf("expected crash stderr detail in step event, got %q", terminal.GetDetail())
	}
	if directProbeCalls != 0 {
		t.Fatalf("DirectProber must not run when winws crashed on startup (calls=%d)", directProbeCalls)
	}

	for _, rel := range patcher.FlowsealWritableUserListRelPaths {
		if _, err := os.Stat(filepath.Join(zapretDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected auto-probe to ensure %s exists: %v", rel, err)
		}
	}
}

func TestBuildWinwsArgsIncludesListGoogleWhenPresentInV1AndV2(t *testing.T) {
	for _, tc := range []struct {
		name    string
		binRel  string
		wantArg string
	}{
		{name: "winws1", binRel: WinwsRelPath, wantArg: "--dpi-desync="},
		{name: "winws2", binRel: Winws2RelPath, wantArg: "--lua-desync="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zapDir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
				t.Fatalf("mkdir bin: %v", err)
			}
			if err := os.MkdirAll(filepath.Join(zapDir, "lists"), 0o755); err != nil {
				t.Fatalf("mkdir lists: %v", err)
			}
			if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(tc.binRel)), []byte("MZ"), 0o755); err != nil {
				t.Fatalf("write binary: %v", err)
			}
			if tc.binRel == WinwsRelPath {
				writeBatFilesToDir(t, zapDir, sampleV1BatFiles())
			} else {
				writeBatFilesToDir(t, zapDir, sampleV2BatFiles())
			}

			googlePath := filepath.Join(zapDir, filepath.FromSlash(patcher.FlowsealListGoogleRelPath))
			argsWithout, err := BuildWinwsArgs(nil, zapDir, "general-alt",
				enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
				enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
			)
			if err != nil {
				t.Fatalf("BuildWinwsArgs(without list-google): %v", err)
			}
			if slices.Contains(argsWithout, "--hostlist="+googlePath) {
				t.Fatalf("did not expect list-google.txt before file exists: %v", argsWithout)
			}

			if err := os.WriteFile(googlePath, []byte("youtube.com\n"), 0o644); err != nil {
				t.Fatalf("write list-google.txt: %v", err)
			}
			argsWith, err := BuildWinwsArgs(nil, zapDir, "general-alt",
				enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
				enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
			)
			if err != nil {
				t.Fatalf("BuildWinwsArgs(with list-google): %v", err)
			}
			if !slices.Contains(argsWith, "--hostlist="+googlePath) {
				t.Fatalf("expected --hostlist=%s in args: %v", googlePath, argsWith)
			}
			if !strings.Contains(strings.Join(argsWith, " "), tc.wantArg) {
				t.Fatalf("expected %s in args: %v", tc.wantArg, argsWith)
			}
		})
	}
}
