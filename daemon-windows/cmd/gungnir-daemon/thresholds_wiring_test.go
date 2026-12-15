//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"golang.org/x/sys/windows"
)

type daemonTestStatsSource struct {
	polls    atomic.Int64
	notifyAt int64
	notifyCh chan struct{}
	up       atomic.Uint64
	down     atomic.Uint64
}

func (s *daemonTestStatsSource) PollOutbound(_ context.Context, activeTag, _ string) (watchdog.CounterSnapshot, error) {
	n := s.polls.Add(1)
	if s.notifyAt > 0 && n == s.notifyAt && s.notifyCh != nil {
		close(s.notifyCh)
	}
	return watchdog.CounterSnapshot{
		ActiveTag: activeTag,
		Active: watchdog.TrafficCounters{
			Uplink:   s.up.Load(),
			Downlink: s.down.Load(),
		},
		Backend: watchdog.StatsBackendExpvar,
	}, nil
}

func newTestDaemonForThresholds(t *testing.T, dataDir string) *Daemon {
	t.Helper()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	d, err := NewDaemon(context.Background(), DaemonConfig{
		PipeName:        uniqueDaemonTestPipeName("thresh"),
		DataDir:         dataDir,
		ExportDir:       filepath.Join(tmp, "exports"),
		XrayBinPath:     xrayPath,
		ZapretDir:       filepath.Join(tmp, "zapret"),
		RecoveryRunner:  &mockCmdRunner{},
		InterfaceExists: func(context.Context, string) (bool, error) { return false, nil },
	})
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}
	t.Cleanup(func() {
		_ = d.shutdownSubsystems(context.Background())
	})
	return d
}

func TestDaemon_WatchdogReadsDataDirThresholdsOnStartSession(t *testing.T) {
	dataDir := t.TempDir()
	thPath := filepath.Join(dataDir, watchdog.DefaultThresholdsFileName)

	// Custom normal profile: fast 100ms poll, 1000ms window, 1 confirmation, custom [500, 1000] stall bytes.
	if err := os.WriteFile(thPath, []byte(`{
		"normal": {
			"poll_interval_ms": 100,
			"no_downlink_window_ms": 1000,
			"soft_start_window_ms": 2000,
			"min_uplink_bytes": 100,
			"stall_min_bytes": 500,
			"stall_max_bytes": 1000,
			"stall_max_epoch_age_ms": 10000,
			"confirmations_required": 1,
			"soft_start_confirmations": 2,
			"net_changed_soft_start_ms": 2000
		}
	}`), 0o600); err != nil {
		t.Fatalf("write thresholds.json: %v", err)
	}

	d := newTestDaemonForThresholds(t, dataDir)

	// 1. Verify custom detector decision synchronously via Step with DisableLoop=true
	//    (avoids competing with actor's bridgeWatchdog goroutine on d.wd.Signals()).
	stepStats := &daemonTestStatsSource{}
	if err := d.wd.StartSession(context.Background(), watchdog.SessionConfig{
		EntryID:       "entry-daemon-th-step",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19301, MetricsPort: 1},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: stepStats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(step): %v", err)
	}

	stepStats.up.Store(0)
	stepStats.down.Store(0)
	if dec, err := d.wd.Step(context.Background()); err != nil || dec.Action != watchdog.ActionNone {
		t.Fatalf("baseline Step: dec=%+v err=%v", dec, err)
	}

	time.Sleep(80 * time.Millisecond)
	stepStats.down.Store(800)
	stepStats.up.Store(50)
	if dec, err := d.wd.Step(context.Background()); err != nil || dec.Action != watchdog.ActionNone {
		t.Fatalf("warmup Step: dec=%+v err=%v", dec, err)
	}

	// Wait past custom 1000ms window and supply uplink delta > 100B with 800B downlink in [500, 1000].
	time.Sleep(1100 * time.Millisecond)
	stepStats.up.Store(300)
	dec, err := d.wd.Step(context.Background())
	if err != nil {
		t.Fatalf("stall Step: %v", err)
	}
	if dec.Action != watchdog.ActionEmitDegraded || dec.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected custom NODE_STALL_16KB from DataDir/thresholds.json, got %+v", dec)
	}
	d.wd.StopSession()

	// 2. Verify custom 100ms poll_interval_ms separately via live loop poll count.
	pollStats := &daemonTestStatsSource{
		notifyAt: 4,
		notifyCh: make(chan struct{}),
	}
	if err := d.wd.StartSession(context.Background(), watchdog.SessionConfig{
		EntryID:       "entry-daemon-th-poll",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19301, MetricsPort: 1},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: pollStats,
	}); err != nil {
		t.Fatalf("StartSession(poll): %v", err)
	}
	select {
	case <-pollStats.notifyCh:
	case <-time.After(800 * time.Millisecond):
		t.Fatalf("expected >=4 polls under 800ms with poll_interval_ms=100, got %d", pollStats.polls.Load())
	}
	d.wd.StopSession()

	// 3. Replace with invalid file (bad eco section): whole-file fallback must restore 1000ms poll interval and 9s/2conf.
	if err := os.WriteFile(thPath, []byte(`{
		"normal": {"poll_interval_ms": 100, "no_downlink_window_ms": 1000, "confirmations_required": 1},
		"eco": {"poll_interval_ms": "not-an-int"}
	}`), 0o600); err != nil {
		t.Fatalf("rewrite invalid thresholds.json: %v", err)
	}

	fallbackStats := &daemonTestStatsSource{}
	if err := d.wd.StartSession(context.Background(), watchdog.SessionConfig{
		EntryID:       "entry-daemon-fallback",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19301, MetricsPort: 1},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: fallbackStats,
	}); err != nil {
		t.Fatalf("StartSession(fallback): %v", err)
	}
	time.Sleep(350 * time.Millisecond)
	d.wd.StopSession()

	if polls := fallbackStats.polls.Load(); polls > 2 {
		t.Fatalf("expected default 1000ms poll interval fallback (<=2 polls in 350ms), got %d polls", polls)
	}
}

func isDaemonSymlinkPrivilegeError(err error) bool {
	var errno syscall.Errno
	return errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) || (errors.As(err, &errno) && errno == 1314)
}

func TestDaemon_SymlinkPrivilegeErrorHelper(t *testing.T) {
	if !isDaemonSymlinkPrivilegeError(&os.LinkError{Op: "symlink", Old: "a", New: "b", Err: syscall.Errno(1314)}) {
		t.Fatal("expected ERROR_PRIVILEGE_NOT_HELD (1314) to be recognized")
	}
	if isDaemonSymlinkPrivilegeError(&os.LinkError{Op: "symlink", Old: "a", New: "b", Err: os.ErrExist}) {
		t.Fatal("expected non-privilege error not to be treated as ERROR_PRIVILEGE_NOT_HELD")
	}
}

func TestDaemon_WatchdogRejectsSymlinkThresholdsFile(t *testing.T) {
	outsideDir := t.TempDir()
	outsidePath := filepath.Join(outsideDir, "outside.json")
	if err := os.WriteFile(outsidePath, []byte(`{
		"normal": {"poll_interval_ms": 100}
	}`), 0o600); err != nil {
		t.Fatalf("write external thresholds.json: %v", err)
	}

	dataDir := t.TempDir()
	linkPath := filepath.Join(dataDir, watchdog.DefaultThresholdsFileName)
	if err := os.Symlink(outsidePath, linkPath); err != nil {
		if isDaemonSymlinkPrivilegeError(err) {
			t.Skipf("skipping symlink test: Windows SeCreateSymbolicLinkPrivilege not held (%v)", err)
		}
		t.Fatalf("os.Symlink: %v", err)
	}

	d := newTestDaemonForThresholds(t, dataDir)
	stats := &daemonTestStatsSource{}
	if err := d.wd.StartSession(context.Background(), watchdog.SessionConfig{
		EntryID:       "entry-daemon-symlink",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19302, MetricsPort: 1},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: stats,
	}); err != nil {
		t.Fatalf("StartSession(symlink): %v", err)
	}
	time.Sleep(350 * time.Millisecond)
	d.wd.StopSession()

	if polls := stats.polls.Load(); polls > 2 {
		t.Fatalf("expected symlinked thresholds.json to be rejected with 1000ms fallback (<=2 polls in 350ms), got %d polls", polls)
	}
}
